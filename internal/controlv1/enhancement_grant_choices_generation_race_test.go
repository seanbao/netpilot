package controlv1

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

// This is a trusted-port/real SQLite fixture, not an Android/native receipt.
// Use the real validated closed-observation path and Flush; never edit a
// private generation counter, native publication, configuration, or clock.
func flushGrantChoicesTelemetryForTest(t *testing.T, f *enhancementControlFixture, id string) (*model.RuntimeConfig, *model.RuntimeConfig) {
	t.Helper()
	ctx := context.Background()
	before, err := f.svc.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	publication := f.reader.catalog.Publication
	until := f.reader.graph.ValidUntilUnixMS
	provenance := modelRuntimeObservationProvenanceForTest(t,
		runtimeEvidenceProvenanceForTest(t, f.svc, f.profile, pb.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR), f.profile)
	provenance.TunnelArtifact.ConfigSHA256 = strings.TrimPrefix(publication.ArtifactSHA256, "sha256:")
	provenance.TunnelArtifact.SourceStateVersion = before.StateVersion
	at := time.Now().Unix()
	result, err := f.svc.ReportRuntimeObservationsWithEvidence(ctx, model.ReportRuntimeObservationRequest{
		ProfileID: f.profile, Provenance: provenance, EvidenceBatchID: id,
		Observations: []model.RuntimeObservation{{ID: id, ProfileID: f.profile, State: "closed", Network: "tcp",
			Host: "telemetry.example", Destination: "192.0.2.5:443", Outbound: "DIRECT", OutboundType: "direct",
			Chain: []string{"DIRECT"}, UploadBytes: 7, DownloadBytes: 11, CreatedAt: at - 1, ObservedAt: at, ClosedAt: at,
			Suspect: true, Reason: "trusted fixture retained close"}},
	})
	if err != nil || result == nil || result.AcceptedCount != 1 || result.IgnoredCount != 0 || result.DuplicateCount != 0 {
		t.Fatal("real telemetry report did not accept one new retained close", result, err)
	}
	if err := f.svc.Flush(ctx); err != nil {
		t.Fatal("real SQLite telemetry flush", err)
	}
	after, err := f.svc.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil || after.StateVersion.Lineage != before.StateVersion.Lineage || after.StateVersion.Generation <= before.StateVersion.Generation ||
		after.ConfigurationRevision != before.ConfigurationRevision || !reflect.DeepEqual(after.Profile, before.Profile) ||
		f.reader.catalog.Publication != publication || f.reader.graph.ValidUntilUnixMS != until {
		t.Fatal("fixture changed config/native/TTL instead of only committing telemetry", before, after, err)
	}
	found := false
	for _, observation := range after.Observations {
		found = found || observation.ID == id && observation.State == "closed" && observation.Suspect
	}
	if !found {
		t.Fatal("flush did not expose the real retained observation")
	}
	return before, after
}

func TestEnhancementGrantChoicesColdFlushDurableTelemetryRequiresFreshCallerCAS(t *testing.T) {
	f := newEnhancementControlFixtureWithAdmission(t, true, false)
	q := proto.Clone(f.choicesRequest).(*pb.ReadEnhancementGrantChoicesRequest)
	q.Kind, q.Limit = pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_GROUP, 1
	beforeRequest := proto.Clone(q)
	publication, deadline := f.reader.catalog.Publication, f.reader.graph.ValidUntilUnixMS
	reads, flushes := f.reader.catalogReads, 0
	var after *model.RuntimeConfig
	f.e.BeforeScopedEnhancementCatalogAdmission = func(context.Context, *appservice.Service) error {
		flushes++
		if flushes == 1 {
			_, after = flushGrantChoicesTelemetryForTest(t, f, "choices-cold-flush")
		}
		return nil
	}
	envelope := coreReadEnvelopeForTest(time.Now(), "choices-cold-telemetry", &pb.ExecuteRequest{
		Operation: &pb.ExecuteRequest_ReadEnhancementGrantChoices{ReadEnhancementGrantChoices: q},
	})
	response := executeEnvelopeForTest(t, f.e, envelope)
	if response.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_CONFLICT || len(response.GetError().GetFieldViolations()) != 1 ||
		response.GetError().GetFieldViolations()[0].GetField() != "read_enhancement_grant_choices.catalog_admission.state_version" ||
		response.GetExecute() != nil || flushes != 1 || f.reader.catalogReads != reads || !proto.Equal(q, beforeRequest) {
		t.Fatal("cold flush upgraded caller CAS or read native catalog before rejecting stale generation", response)
	}
	if after == nil || after.ConfigurationRevision != q.ExpectedConfigurationRevision || f.reader.catalog.Publication != publication ||
		f.reader.graph.ValidUntilUnixMS != deadline {
		t.Fatal("conflict was not the fixed-config/native telemetry-generation case")
	}
	// The caller explicitly refreshes only the source version. No internal
	// request rebasing, extra retry, permission inference, Preview, or Confirm.
	q.ExpectedStateVersion, _ = stateVersionMessage(after.StateVersion)
	envelope = coreReadEnvelopeForTest(time.Now(), "choices-cold-fresh", &pb.ExecuteRequest{
		Operation: &pb.ExecuteRequest_ReadEnhancementGrantChoices{ReadEnhancementGrantChoices: q},
	})
	current := executeEnvelopeForTest(t, f.e, envelope)
	choices := current.GetExecute().GetReadEnhancementGrantChoices()
	if current.GetError() != nil || choices == nil || len(choices.Groups) != 1 || choices.Groups[0].Name != "AUTO" ||
		flushes != 2 || f.reader.catalogReads != reads+1 || f.reader.catalog.Publication != publication || f.reader.graph.ValidUntilUnixMS != deadline || len(f.read(t).Slots) != 0 {
		t.Fatal("explicit fresh caller version failed or choices minted/renewed consent", current)
	}
	t.Logf("cold_flush: old_generation=%d new_generation=%d config_unchanged=true native_publication_unchanged=true first_field=read_enhancement_grant_choices.catalog_admission.state_version first_code=CONFLICT explicit_fresh_choices=true",
		beforeRequest.(*pb.ReadEnhancementGrantChoicesRequest).ExpectedStateVersion.Generation, after.StateVersion.Generation)
}

func TestEnhancementGrantChoicesBetweenReadLocksDurableTelemetryRequiresFreshCallerCAS(t *testing.T) {
	f := newEnhancementControlFixture(t, true)
	q := proto.Clone(f.choicesRequest).(*pb.ReadEnhancementGrantChoicesRequest)
	q.ExpectedStateVersion = proto.Clone(f.choices.SourceStateVersion).(*pb.StateVersion)
	q.Kind, q.Limit = pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_GROUP, 1
	version, err := modelStateVersion(q.ExpectedStateVersion)
	if err != nil {
		t.Fatal(err)
	}
	publication, deadline := f.reader.catalog.Publication, f.reader.graph.ValidUntilUnixMS
	admitted, found, err := f.svc.ReadEnhancementGrantCatalogReference(context.Background(), appservice.RuntimeCatalogAdmissionRequest{
		ProfileID: q.ProfileId, ExpectedStateVersion: version, ExpectedConfigurationRevision: q.ExpectedConfigurationRevision,
		ExpectedOwnerEpoch: q.ExpectedOwnerEpoch, ExpectedArtifactSHA256: q.ExpectedArtifactSha256, NowUnixMS: time.Now().UnixMilli(),
	})
	if err != nil || !found {
		t.Fatal("retained catalog reference could not linearize before external writer", admitted, found, err)
	}
	graphReads := f.reader.graphReads
	_, after := flushGrantChoicesTelemetryForTest(t, f, "choices-between-locks")
	// This is a deterministic permitted interleaving of the two production
	// service calls in OP157; it does not claim a scheduler-level Executor race.
	_, err = f.svc.ReadEnhancementGroupChoices(context.Background(), appservice.EnhancementGroupChoicesRequest{
		ProfileID: q.ProfileId, ExpectedStateVersion: admitted.SourceStateVersion, ExpectedConfigurationRevision: q.ExpectedConfigurationRevision,
		CatalogIdentitySHA256: admitted.Catalog.IdentitySHA256, Limit: 1,
	})
	if !errors.Is(err, appservice.ErrEnhancementGrantReview) || f.reader.graphReads != graphReads {
		t.Fatal("between-lock committed generation was silently adopted or read native child before CAS", err)
	}
	mapped := enhancementGrantExecutionError(err, "read_enhancement_grant_choices")
	var conflict executionError
	if !errors.As(mapped, &conflict) || conflict.code != pb.ErrorCode_ERROR_CODE_CONFLICT || conflict.field != "read_enhancement_grant_choices.choices.state_version" ||
		f.reader.catalog.Publication != publication || f.reader.graph.ValidUntilUnixMS != deadline {
		t.Fatal("between-lock branch did not preserve original field/CAS/native/TTL", mapped)
	}
	q.ExpectedStateVersion, _ = stateVersionMessage(after.StateVersion)
	current := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "choices-between-fresh", &pb.ExecuteRequest{
		Operation: &pb.ExecuteRequest_ReadEnhancementGrantChoices{ReadEnhancementGrantChoices: q},
	}))
	if current.GetError() != nil || len(current.GetExecute().GetReadEnhancementGrantChoices().GetGroups()) != 1 ||
		f.reader.catalog.Publication != publication || f.reader.graph.ValidUntilUnixMS != deadline || len(f.read(t).Slots) != 0 {
		t.Fatal("explicit fresh caller version failed after external telemetry", current)
	}
	t.Logf("between_locks: catalog_generation=%d new_generation=%d config_unchanged=true native_publication_unchanged=true mapped_field=read_enhancement_grant_choices.choices.state_version code=CONFLICT explicit_fresh_choices=true",
		admitted.SourceStateVersion.Generation, after.StateVersion.Generation)
}

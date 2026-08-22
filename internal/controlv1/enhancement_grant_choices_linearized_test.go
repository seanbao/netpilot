package controlv1

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

// All reader methods retain the original trusted DTO fixture and native
// validation; only the existing catalog-validation call gets a test barrier.
type linearizedGrantChoicesReader struct {
	*targetGrantControlReader
	onValidate func()
}

func (r *linearizedGrantChoicesReader) ValidateRuntimeRouteCatalog(ctx context.Context, id string, publication appservice.RuntimeCatalogPublication) error {
	if r.onValidate != nil {
		r.onValidate()
	}
	return r.targetGrantControlReader.ValidateRuntimeRouteCatalog(ctx, id, publication)
}

func linearizedGrantChoicesFixture(t *testing.T, kind appservice.EnhancementGrantChoiceKind) (*enhancementControlFixture, *linearizedGrantChoicesReader, appservice.EnhancementGrantChoiceProjectionRequest) {
	t.Helper()
	f, target, identity := newTargetGrantControlFixture(t)
	r := &linearizedGrantChoicesReader{targetGrantControlReader: target}
	config, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	source := appservice.RuntimeCatalogAdmissionRequest{ProfileID: f.profile, ExpectedStateVersion: config.StateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedArtifactSHA256: r.catalog.Publication.ArtifactSHA256,
		ExpectedOwnerEpoch: r.catalog.Publication.OwnerEpoch, NowUnixMS: time.Now().UnixMilli()}
	admitted, err := f.svc.AdmitRuntimeRouteCatalog(context.Background(), source, r)
	if err != nil {
		t.Fatal("install exact trusted test reader before the measured read", err)
	}
	source.ExpectedStateVersion = admitted.SourceStateVersion
	f.e.RuntimeCatalogReader = r
	req := appservice.EnhancementGrantChoiceProjectionRequest{Source: source, Kind: kind, Limit: 3}
	if kind == appservice.EnhancementGrantChoiceTarget {
		value, err := modelRuntimeTargetIdentity(identity)
		if err != nil {
			t.Fatal(err)
		}
		req.Target = &value
	}
	return f, r, req
}

func linearizedTelemetryRequest(t *testing.T, f *enhancementControlFixture, id string) model.ReportRuntimeObservationRequest {
	t.Helper()
	config, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	provenance := modelRuntimeObservationProvenanceForTest(t,
		runtimeEvidenceProvenanceForTest(t, f.svc, f.profile, pb.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR), f.profile)
	provenance.TunnelArtifact.ConfigSHA256 = strings.TrimPrefix(f.reader.catalog.Publication.ArtifactSHA256, "sha256:")
	provenance.TunnelArtifact.SourceStateVersion = config.StateVersion
	at := time.Now().Unix()
	return model.ReportRuntimeObservationRequest{ProfileID: f.profile, Provenance: provenance, EvidenceBatchID: id,
		Observations: []model.RuntimeObservation{{ID: id, ProfileID: f.profile, State: "closed", Network: "tcp",
			Host: "atomic.example", Destination: "192.0.2.6:443", Outbound: "DIRECT", OutboundType: "direct", Chain: []string{"DIRECT"},
			UploadBytes: 7, DownloadBytes: 11, CreatedAt: at - 1, ObservedAt: at, ClosedAt: at, Suspect: true, Reason: "retained telemetry barrier"}}}
}

func legacyGrantChoiceProjection(ctx context.Context, svc *appservice.Service, req appservice.EnhancementGrantChoiceProjectionRequest, writerDone <-chan error) (appservice.EnhancementGrantChoiceProjection, bool, error) {
	var result appservice.EnhancementGrantChoiceProjection
	admitted, found, err := svc.ReadEnhancementGrantCatalogReference(ctx, req.Source)
	if err != nil || !found {
		return result, found, err
	}
	// Deterministically schedule the real telemetry writer into the old gap.
	if err := <-writerDone; err != nil {
		return result, false, err
	}
	page := appservice.EnhancementRuleChoicesRequest{ProfileID: req.Source.ProfileID, ExpectedStateVersion: admitted.SourceStateVersion,
		ExpectedConfigurationRevision: req.Source.ExpectedConfigurationRevision, CatalogIdentitySHA256: admitted.Catalog.IdentitySHA256,
		Offset: req.Offset, Limit: req.Limit}
	result.Catalog = admitted
	switch req.Kind {
	case appservice.EnhancementGrantChoiceGroup:
		value, err := svc.ReadEnhancementGroupChoices(ctx, page)
		result.Group = &value
		return result, true, err
	case appservice.EnhancementGrantChoiceRule:
		value, err := svc.ReadEnhancementRuleChoices(ctx, page)
		result.Rule = &value
		return result, true, err
	default:
		value, err := svc.ReadEnhancementTargetChoices(ctx, appservice.EnhancementTargetChoicesRequest{
			ProfileID: page.ProfileID, ExpectedStateVersion: page.ExpectedStateVersion, ExpectedConfigurationRevision: page.ExpectedConfigurationRevision,
			CatalogIdentitySHA256: page.CatalogIdentitySHA256, Offset: page.Offset, Limit: page.Limit, Target: req.Target})
		result.Target = &value
		return result, true, err
	}
}

func TestEnhancementGrantChoiceProjectionTelemetryBarrier(t *testing.T) {
	for _, kind := range []appservice.EnhancementGrantChoiceKind{appservice.EnhancementGrantChoiceGroup, appservice.EnhancementGrantChoiceRule, appservice.EnhancementGrantChoiceTarget} {
		t.Run(string(kind), func(t *testing.T) {
			f, reader, req := linearizedGrantChoicesFixture(t, kind)
			before, err := f.svc.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
			if err != nil {
				t.Fatal(err)
			}
			publication, deadline := reader.catalog.Publication, reader.graph.ValidUntilUnixMS
			telemetry := linearizedTelemetryRequest(t, f, "atomic-choices-"+string(kind))
			started := make(chan struct{})
			committed := make(chan struct{})
			done := make(chan error, 1)
			var start sync.Once
			validationCalls, committedDuringProjection := 0, false
			reader.onValidate = func() {
				validationCalls++
				start.Do(func() {
					go func() {
						close(started)
						result, err := f.svc.ReportRuntimeObservationsWithEvidence(context.Background(), telemetry)
						if err == nil && (result == nil || result.AcceptedCount != 1 || result.IgnoredCount != 0 || result.DuplicateCount != 0) {
							err = fmt.Errorf("real telemetry writer did not accept one retained close")
						}
						if err == nil {
							err = f.svc.Flush(context.Background())
						}
						close(committed)
						done <- err
					}()
					<-started
				})
				if validationCalls >= 2 {
					select {
					case <-committed:
						committedDuringProjection = true
					default:
					}
				}
			}
			var projection appservice.EnhancementGrantChoiceProjection
			var found bool
			if os.Getenv("NETPILOT_GRANT_CHOICES_READ_PATH") == "decomposed" {
				projection, found, err = legacyGrantChoiceProjection(t.Context(), f.svc, req, done)
			} else {
				projection, found, err = f.svc.ReadEnhancementGrantChoiceProjection(t.Context(), req)
				// The writer cannot commit through the held Core read lock; finish
				// it after the snapshot returns, without a sleep or timing race.
				select {
				case writerErr := <-done:
					if writerErr != nil {
						t.Fatal(writerErr)
					}
				case <-time.After(5 * time.Second):
					t.Fatal("real telemetry writer did not finish after read lock release")
				}
			}
			if err != nil || !found || projection.Catalog.SourceStateVersion != before.StateVersion {
				t.Fatal("one retained read reported the old two-lock telemetry conflict", found, projection.Catalog.SourceStateVersion, err)
			}
			if validationCalls < 2 || committedDuringProjection {
				t.Fatal("writer committed inside the retained reference/projection read", validationCalls, committedDuringProjection)
			}
			switch kind {
			case appservice.EnhancementGrantChoiceGroup:
				if projection.Group == nil || len(projection.Group.Choices) != 1 || projection.Group.SourceStateVersion != before.StateVersion {
					t.Fatal("group snapshot lost original coherent version")
				}
			case appservice.EnhancementGrantChoiceRule:
				if projection.Rule == nil || len(projection.Rule.Choices) != 3 || projection.Rule.SourceStateVersion != before.StateVersion {
					t.Fatal("rule snapshot lost original coherent version")
				}
			case appservice.EnhancementGrantChoiceTarget:
				if projection.Target == nil || len(projection.Target.Choices) != 1 || projection.Target.SourceStateVersion != before.StateVersion {
					t.Fatal("target snapshot lost original coherent version")
				}
			}
			after, err := f.svc.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
			if err != nil || after.StateVersion.Generation <= before.StateVersion.Generation || after.ConfigurationRevision != before.ConfigurationRevision ||
				!reflect.DeepEqual(before.Profile, after.Profile) || reader.catalog.Publication != publication || reader.graph.ValidUntilUnixMS != deadline || len(f.read(t).Slots) != 0 {
				t.Fatal("actual writer changed authority/TTL instead of only global evidence generation", err)
			}
			// A caller arriving after that commit with the old version STILL
			// fails; atomic projection is not semantic rebasing of stale input.
			if _, found, err := f.svc.ReadEnhancementGrantChoiceProjection(t.Context(), req); err == nil || found {
				t.Fatal("truly prior-stale caller was silently adopted")
			}
			t.Logf("kind=%s original_generation=%d after_writer_generation=%d same_config_native_TTL=true projection_current_at_original_linearization=true prior_stale_rejected=true", kind, before.StateVersion.Generation, after.StateVersion.Generation)
		})
	}
}

func TestEnhancementGrantChoiceProjectionNativeChangeAndConfigurationABAReject(t *testing.T) {
	for _, kind := range []appservice.EnhancementGrantChoiceKind{appservice.EnhancementGrantChoiceGroup, appservice.EnhancementGrantChoiceRule, appservice.EnhancementGrantChoiceTarget} {
		t.Run(string(kind)+"/native", func(t *testing.T) {
			f, reader, req := linearizedGrantChoicesFixture(t, kind)
			calls := 0
			reader.onValidate = func() {
				calls++
				if calls == 2 {
					reader.catalog.Publication.NativeEpoch++
				}
			}
			if _, found, err := f.svc.ReadEnhancementGrantChoiceProjection(t.Context(), req); err == nil || found {
				t.Fatal("actual native publication change survived original source validation")
			}
		})
		t.Run(string(kind)+"/configuration_ABA", func(t *testing.T) {
			f, _, req := linearizedGrantChoicesFixture(t, kind)
			before, err := f.svc.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
			if err != nil {
				t.Fatal(err)
			}
			content := strings.Replace(runtimeExecutorProfile, "  - MATCH,AUTO", "  - DOMAIN,direct.example,DIRECT\n  - DOMAIN,reject.example,REJECT\n  - MATCH,AUTO", 1)
			originalHash := before.Profile.ContentSHA256
			changed, err := f.svc.SaveProfile(t.Context(), model.ImportProfileRequest{ProfileID: &f.profile, ExpectedProfileContentSHA256: &originalHash,
				SourceName: "enhancement-control.yaml", Content: content + "\n# configuration ABA intermediate bytes\n"})
			if err != nil {
				t.Fatal(err)
			}
			changedHash := changed.ContentSHA256
			if _, err := f.svc.SaveProfile(t.Context(), model.ImportProfileRequest{ProfileID: &f.profile, ExpectedProfileContentSHA256: &changedHash,
				SourceName: "enhancement-control.yaml", Content: content}); err != nil {
				t.Fatal(err)
			}
			after, err := f.svc.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
			if err != nil || after.ConfigurationRevision != before.ConfigurationRevision || after.StateVersion.Generation <= before.StateVersion.Generation {
				t.Fatal("fixture did not perform a real same-content configuration ABA", before, after, err)
			}
			if _, found, err := f.svc.ReadEnhancementGrantChoiceProjection(t.Context(), req); err == nil || found {
				t.Fatal("configuration ABA revived the old caller version")
			}
		})
	}
}

func TestEnhancementGrantChoiceProjectionExecutorAllKindsUsesRetainedResult(t *testing.T) {
	for _, kind := range []appservice.EnhancementGrantChoiceKind{appservice.EnhancementGrantChoiceGroup, appservice.EnhancementGrantChoiceRule, appservice.EnhancementGrantChoiceTarget} {
		t.Run(string(kind), func(t *testing.T) {
			f, _, req := linearizedGrantChoicesFixture(t, kind)
			q := proto.Clone(f.choicesRequest).(*pb.ReadEnhancementGrantChoicesRequest)
			q.ExpectedStateVersion, _ = stateVersionMessage(req.Source.ExpectedStateVersion)
			if kind == appservice.EnhancementGrantChoiceGroup {
				q.Kind = pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_GROUP
			} else if kind == appservice.EnhancementGrantChoiceTarget {
				q.Kind = pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_TARGET
				q.Target = runtimeTargetIdentityMessage(*req.Target)
			}
			r := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "atomic-choices-"+string(kind), &pb.ExecuteRequest{
				Operation: &pb.ExecuteRequest_ReadEnhancementGrantChoices{ReadEnhancementGrantChoices: q},
			}))
			if r.GetError() != nil || r.GetExecute().GetReadEnhancementGrantChoices() == nil {
				t.Fatal("Executor did not consume retained atomic projection", r)
			}
		})
	}
}

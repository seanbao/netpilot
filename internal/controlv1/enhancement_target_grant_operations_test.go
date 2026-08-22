package controlv1

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"google.golang.org/protobuf/proto"
)

// Deterministic trusted native-port DTOs plus real binary/Core transactions.
// This is not a native matching/socket/Android proof; those have separate gates.
type targetGrantControlReader struct {
	*enhancementControlReader
	target appservice.RuntimeEnhancementTargetCapture
	valid  bool
	reads  int
}

func (r *targetGrantControlReader) RuntimeEnhancementTargetReviewSupported() bool { return r.valid }
func (r *targetGrantControlReader) ReadRuntimeEnhancementTargetCapture(ctx context.Context, q appservice.RuntimeEnhancementTargetCaptureRequest) (appservice.RuntimeEnhancementTargetCapture, error) {
	r.reads++
	if ctx.Err() != nil || !r.valid || q.CatalogCaptureID != r.target.CatalogCaptureID || q.EnhancementCaptureID != r.target.EnhancementCaptureID || q.Publication != r.target.Publication || q.ObservationReference != r.target.ObservationReference || q.Target != r.target.Target.Identity {
		return appservice.RuntimeEnhancementTargetCapture{}, appservice.ErrRuntimeCatalogSource
	}
	return r.target, nil
}
func (r *targetGrantControlReader) ValidateRuntimeEnhancementTargetCapture(ctx context.Context, q appservice.RuntimeEnhancementTargetCapture) error {
	if ctx.Err() != nil || !r.valid || !reflect.DeepEqual(q, r.target) {
		return appservice.ErrRuntimeCatalogSource
	}
	return nil
}
func (r *targetGrantControlReader) ReadRuntimeEnhancementTargetChoices(ctx context.Context, q appservice.RuntimeEnhancementTargetChoicesCaptureRequest) ([]appservice.RuntimeEnhancementTargetCapture, error) {
	if ctx.Err() != nil || !r.valid || q.CatalogCaptureID != r.target.CatalogCaptureID || q.EnhancementCaptureID != r.target.EnhancementCaptureID || q.Publication != r.target.Publication {
		return nil, appservice.ErrRuntimeCatalogSource
	}
	if q.Target != nil && *q.Target != r.target.Target.Identity {
		return nil, nil
	}
	return []appservice.RuntimeEnhancementTargetCapture{r.target}, nil
}
func newTargetGrantControlFixture(t *testing.T) (*enhancementControlFixture, *targetGrantControlReader, *pb.RuntimeTargetIdentity) {
	t.Helper()
	f := newEnhancementControlFixture(t, true)
	id := routing.TargetIdentity{Kind: routing.TargetDomain, Value: "cache.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
	r := &targetGrantControlReader{enhancementControlReader: f.reader, valid: true}
	// A newly retained actual native read slot must be admitted as that exact
	// trusted reader, rather than borrowing the already-admitted older facade.
	r.catalog.CaptureID = strings.Repeat("3", 32)
	r.graph.CatalogCaptureID = r.catalog.CaptureID
	r.graph.CaptureID = strings.Repeat("4", 32)
	r.target = appservice.RuntimeEnhancementTargetCapture{SchemaVersion: 1, Complete: true, CaptureID: "target-child-1", CatalogCaptureID: f.reader.catalog.CaptureID,
		EnhancementCaptureID: f.reader.graph.CaptureID, Publication: f.reader.catalog.Publication, ObservationReference: "actual-port-match-1",
		IssuedAtUnixMS: f.reader.graph.IssuedAtUnixMS, ValidUntilUnixMS: f.reader.graph.ValidUntilUnixMS,
		Target: routing.TargetDescriptor{Identity: id, Source: routing.TargetSourceExplicit, Confidence: routing.TargetConfidenceObserved}, DNSContextID: "actual-port-dns", Rule: f.reader.catalog.Rules[2]}
	r.target.Rule.Dependencies = append([]routing.RouteCatalogDependency{}, r.target.Rule.Dependencies...)
	f.e.RuntimeCatalogReader = r
	config, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	// Re-admit the same actual source through the richer trusted reader, not a
	// caller-supplied capture. The prior fixture admitted only the rule facet.
	admitted, err := f.svc.AdmitRuntimeRouteCatalog(context.Background(), appservice.RuntimeCatalogAdmissionRequest{ProfileID: f.profile,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedOwnerEpoch: r.catalog.Publication.OwnerEpoch, ExpectedArtifactSHA256: r.catalog.Publication.ArtifactSHA256, NowUnixMS: time.Now().UnixMilli()}, r)
	if err != nil {
		t.Fatal(err)
	}
	f.choices.SourceStateVersion, err = stateVersionMessage(admitted.SourceStateVersion)
	if err != nil {
		t.Fatal(err)
	}
	f.choices.CatalogIdentitySha256 = admitted.Catalog.IdentitySHA256
	f.choicesRequest.ExpectedStateVersion = proto.Clone(f.choices.SourceStateVersion).(*pb.StateVersion)
	return f, r, runtimeTargetIdentityMessage(id)
}
func TestEnhancementTargetControlBinaryActualRefConfirmQueryAndExactRevoke(t *testing.T) {
	f, r, target := newTargetGrantControlFixture(t)
	choicesReq := proto.Clone(f.choicesRequest).(*pb.ReadEnhancementGrantChoicesRequest)
	choicesReq.Kind = pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_TARGET
	choicesReq.Target = target
	read := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "target-native-choices", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadEnhancementGrantChoices{ReadEnhancementGrantChoices: choicesReq}}))
	choices := read.GetExecute().GetReadEnhancementGrantChoices()
	if read.GetError() != nil || choices == nil || !choices.TargetReviewSupported || len(choices.Targets) != 1 || len(choices.Groups) != 0 || len(choices.Rules) != 0 || !contentSHA256Pattern.MatchString(choices.ChoicesRevision) || choices.Targets[0].Rule.RuleIndex != r.target.Rule.RuleIndex || choices.Targets[0].ObservationRef != r.target.ObservationReference {
		t.Fatal("actual match choices lost source or invented a rule", read)
	}
	previewReq := f.previewRequest(false)
	previewReq.Scope = &pb.PreviewEnhancementGrantRequest_Target{Target: &pb.EnhancementGrantTargetReference{ObservationRef: r.target.ObservationReference, Target: target}}
	review := f.preview(t, previewReq)
	if review.Scope.GetTarget() == nil || review.Scope.GetTarget().Rule.RuleFingerprint != r.target.Rule.RuleFingerprint || review.Scope.GetTarget().Port != 443 {
		t.Fatal("target review not joined to actual occurrence", review)
	}
	confirm := enhancementControlConfirm(t, review, 899401)
	commit := executeEnvelopeForTest(t, f.e, confirm)
	result := commit.GetExecute().GetConfirmEnhancementGrant()
	if commit.GetError() != nil || result == nil || result.Result.DesiredState != "active" {
		t.Fatal("normal TARGET command did not commit", commit)
	}
	query := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "target-consent-query", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_QueryMutation{QueryMutation: &pb.QueryMutationRequest{Ref: confirm.MutationRef}}})).GetExecute().GetQueryMutation()
	if query == nil || !proto.Equal(query.EnhancementGrant, result.Result) {
		t.Fatal("target lost reference-only journal receipt", query)
	}
	if _, err := f.issue(t, result.Result.RecordId); err != nil {
		t.Fatal("normal TARGET could not bind its exact retained source", err)
	}
	slots := f.read(t)
	for _, slot := range slots.Slots {
		if slot.Record.RecordId != result.Result.RecordId {
			continue
		}
		revoke := enhancementControlMutation(t, &pb.RevokeEnhancementGrantRequest{ProfileId: f.profile, RecordId: result.Result.RecordId,
			ExpectedRecordRevision: result.Result.Revision, ExpectedRecordSha256: result.Result.RecordSha256, ExpectedSlotRevision: slot.SlotRevision, ExpectedCollectionRevision: slots.CollectionRevision}, pb.Operation_OPERATION_REVOKE_ENHANCEMENT_GRANT, 899402)
		out := executeEnvelopeForTest(t, f.e, revoke)
		if out.GetError() != nil || out.GetExecute().GetRevokeEnhancementGrant().Result.DesiredState != "revoked" {
			t.Fatal("exact target revoke failed", out)
		}
		if _, err := f.issue(t, result.Result.RecordId); err == nil {
			t.Fatal("revoked TARGET retained execution permission")
		}
		return
	}
	t.Fatal("committed exact target record missing")
}
func TestEnhancementTargetControlRejectsWrongRefTargetAndUnfencedChoiceBeforeConfirm(t *testing.T) {
	f, r, target := newTargetGrantControlFixture(t)
	for i, q := range []*pb.PreviewEnhancementGrantRequest{
		{ProfileId: f.profile, ExpectedStateVersion: f.choices.SourceStateVersion, ExpectedConfigurationRevision: f.choices.ConfigurationRevision, CatalogIdentitySha256: f.choices.CatalogIdentitySha256, Permissions: f.previewRequest(false).Permissions, Scope: &pb.PreviewEnhancementGrantRequest_Target{Target: &pb.EnhancementGrantTargetReference{ObservationRef: "caller-invented", Target: target}}},
		{ProfileId: f.profile, ExpectedStateVersion: f.choices.SourceStateVersion, ExpectedConfigurationRevision: f.choices.ConfigurationRevision, CatalogIdentitySha256: f.choices.CatalogIdentitySha256, Permissions: f.previewRequest(false).Permissions, Scope: &pb.PreviewEnhancementGrantRequest_Target{Target: &pb.EnhancementGrantTargetReference{ObservationRef: r.target.ObservationReference, Target: &pb.RuntimeTargetIdentity{Kind: "domain", Value: target.Value, Port: 8443, Protocol: "tcp", Family: "any"}}}},
	} {
		out := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "target-invalid", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewEnhancementGrant{PreviewEnhancementGrant: q}}))
		if out.GetError() == nil || len(f.read(t).Slots) != 0 {
			t.Fatalf("bad target intent %d gained review or permission", i)
		}
	}
	q := proto.Clone(f.choicesRequest).(*pb.ReadEnhancementGrantChoicesRequest)
	q.Kind = pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_TARGET
	q.Offset = 1
	for _, bad := range []*pb.ReadEnhancementGrantChoicesRequest{q, {ProfileId: f.profile, Target: target, Kind: pb.EnhancementGrantChoiceKind_ENHANCEMENT_GRANT_CHOICE_KIND_GROUP, Limit: 1, ExpectedConfigurationRevision: "sha256:" + strings.Repeat("a", 64)}} {
		out := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "target-choice-invalid", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadEnhancementGrantChoices{ReadEnhancementGrantChoices: bad}}))
		if out.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Fatal("unfenced or foreign-kind target filter accepted", out)
		}
	}
}

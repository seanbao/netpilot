package appservice

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// This adapter keeps the persistent inspection source and a current enhancement
// source on the SAME public Core owner. Test ports supply native facts; public
// Preview/Confirm and opaque execution/learner constructors supply authority.
// It proves Core custody/receipts, not actual native actors or Android routing.
type currentScopedLegacyNativeReader struct {
	*persistentCatalogFixture
	enhancement *enhancementExecutionTestReader
}

func (r *currentScopedLegacyNativeReader) ReadRuntimeEnhancementCapture(ctx context.Context, id string, pub RuntimeCatalogPublication) (RuntimeEnhancementCapture, error) {
	return r.enhancement.ReadRuntimeEnhancementCapture(ctx, id, pub)
}
func (r *currentScopedLegacyNativeReader) ValidateRuntimeEnhancementCapture(ctx context.Context, id, catalog string, pub RuntimeCatalogPublication) error {
	return r.enhancement.ValidateRuntimeEnhancementCapture(ctx, id, catalog, pub)
}
func (r *currentScopedLegacyNativeReader) ValidateRuntimeEnhancementCaptureBinding(ctx context.Context, capture RuntimeEnhancementCapture) error {
	return r.enhancement.ValidateRuntimeEnhancementCaptureBinding(ctx, capture)
}
func (r *currentScopedLegacyNativeReader) ValidateRuntimeEnhancementExecutionSource(ctx context.Context, ref RuntimeEnhancementExecutionSourceReference) error {
	return r.enhancement.ValidateRuntimeEnhancementExecutionSource(ctx, ref)
}

type currentScopedLegacyCoexistence struct {
	f          temporaryTargetAuthorityFixture
	request    RuntimeTemporaryTargetRouteContextRequest
	port       *temporaryScopedTestPort
	collection *RuntimeEnhancementExecutionCollection
	learner    *RuntimeEnhancementTargetLearner
	query      RuntimeEnhancementTargetQuery
	lease      *RuntimeEnhancementExecutionLease
}

func currentScopedLegacyCoexistenceFixture(t *testing.T) currentScopedLegacyCoexistence {
	t.Helper()
	f, inspection, _ := persistentProjectionFixture(t)
	now := time.Now()
	for i := range f.catalog.capture.Rules {
		row := &f.catalog.capture.Rules[i]
		row.BindingOrdinal, row.RuleDescriptorKnown = uint32(i), true
		row.RuleKind, row.RuleValue = "Domain", []string{"a.example", "b.example", "c.example", ""}[i]
		if i == 3 {
			row.RuleKind = "Match"
		}
	}
	h := "sha256:" + strings.Repeat("a", 64)
	base := &enhancementReviewTestReader{runtimeCatalogTestReader: f.catalog, graphValid: true,
		graph: RuntimeEnhancementCapture{SchemaVersion: 1, CaptureID: "current-scoped-coexistence-capture", CatalogCaptureID: f.catalog.capture.CaptureID,
			Publication: f.catalog.capture.Publication, IssuedAtUnixMS: now.Add(-time.Second).UnixMilli(), ValidUntilUnixMS: now.Add(29 * time.Second).UnixMilli(),
			ObjectCount: 2, Complete: true, SemanticSHA256: h, Roots: []RuntimeEnhancementRoot{{Name: "AUTO", ObjectID: "n0"}},
			Objects: []RuntimeEnhancementObject{{ObjectID: "n0", Name: "AUTO", Kind: "Selector", IsGroup: true, Complete: true,
				SemanticSHA256: h, MemberSetSHA256: h, SelectionMode: "selector", RawSelected: "DIRECT", EffectiveMembers: []string{"n1"}, Providers: []RuntimeEnhancementProvider{}},
				{ObjectID: "n1", Name: "DIRECT", Kind: "Direct", Complete: true, Direction: "direct", SemanticSHA256: h}}}}
	enhancementRuntimeTestIDs(base)
	execution := &enhancementExecutionTestReader{enhancementRuntimeTestReader: &enhancementRuntimeTestReader{enhancementReviewTestReader: base}}
	reader := &currentScopedLegacyNativeReader{persistentCatalogFixture: inspection, enhancement: execution}
	config := runtimeConfigForMutationTest(t, f.svc, f.request.ProfileID)
	admitted, err := f.svc.AdmitRuntimeRouteCatalog(context.Background(), RuntimeCatalogAdmissionRequest{ProfileID: config.ProfileID,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedOwnerEpoch: base.capture.Publication.OwnerEpoch, ExpectedArtifactSHA256: base.capture.Publication.ArtifactSHA256, NowUnixMS: now.UnixMilli()}, reader)
	if err != nil {
		t.Fatal("same owner actual source admission", err)
	}
	yes, no := true, false
	review, err := f.svc.PreviewEnhancementGroupGrant(context.Background(), EnhancementGroupGrantReviewRequest{ProfileID: config.ProfileID,
		ExpectedStateVersion: admitted.SourceStateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: admitted.Catalog.IdentitySHA256, GroupName: "AUTO", Permissions: EnhancementGrantPermissionIntent{
			WithinOriginalGroup: &yes, OtherGroupNames: []string{}, DirectToProxy: &no, ProxyToDirect: &no, ActiveProbe: &no, Hedge: &no}})
	if err != nil {
		t.Fatal("same owner public explicit group review", err)
	}
	confirm := mutationRequestForTest(t, now, 918001, CoreMutationConfirmEnhancementGrant,
		confirmEnhancementGrantMutationPayload{ProfileID: config.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256,
			ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
	confirmed, err := f.svc.ExecuteCoreMutation(context.Background(), confirm)
	if err != nil || confirmed.State != MutationStateCommitted || confirmed.EnhancementGrant == nil {
		t.Fatal("same owner public explicit consent", confirmed, err)
	}
	collection := enhancementCollectionPrepare(t, f.svc, config.ProfileID, time.Now)
	if len(collection.Leases()) != 1 || !collection.Current() {
		t.Fatal("unique current opaque grant missing")
	}
	learner, err := f.svc.PrepareRuntimeEnhancementTargetLearning(context.Background(), collection)
	if err != nil {
		t.Fatal(err)
	}
	target := routing.TargetIdentity{Kind: routing.TargetDomain, Value: "a.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
	grant := confirmed.EnhancementGrant
	ref := RuntimeTemporaryTargetScopedContextReference{ExpectedStateVersion: f.svc.stateStore().versionLocked(), CatalogIdentitySHA256: admitted.Catalog.IdentitySHA256,
		ObservationReference: "current-coexistence-observed-original", Target: target, GrantRecordID: grant.RecordID,
		GrantRecordRevision: grant.Revision, GrantRecordSHA256: grant.RecordSHA256, GrantSlotRevision: grant.SlotRevision}
	at := time.Now().UnixMilli()
	branch := RuntimeTemporaryTargetScopedCandidate{CandidateReference: "current-coexistence-prepared-original", Direction: "direct", RootName: "AUTO",
		RootRuntimeIdentity: base.graph.Objects[0].RuntimeIdentity, LeafName: "DIRECT", NativeChain: RuntimeEnhancementTargetNativeChainMetadata{
			AdapterChain: []string{"AUTO", "DIRECT"}, Generations: []RuntimeEnhancementNativeChainGeneration{{ObjectIdentity: base.graph.Objects[0].RuntimeIdentity, ChildIdentity: base.graph.Objects[1].RuntimeIdentity, Generation: 1}}}}
	port := &temporaryScopedTestPort{current: true, facts: RuntimeTemporaryTargetScopedPreparedFacts{SchemaVersion: 1,
		CaptureReference: "current-coexistence-prepared-source", ObservationReference: ref.ObservationReference,
		Target: routing.TargetDescriptor{Identity: target, Source: routing.TargetSourceExplicit, Confidence: routing.TargetConfidenceObserved}, Rule: base.capture.Rules[0],
		Publication: base.graph.Publication, CatalogCaptureID: base.graph.CatalogCaptureID, EnhancementCaptureID: base.graph.CaptureID,
		NetworkContextID: "current-coexistence-network", DNSContextID: "current-coexistence-dns", IssuedAtUnixMS: at, ValidUntilUnixMS: base.graph.ValidUntilUnixMS,
		OriginalObservedAtUnixMS: at - 3, ObservationValidUntilUnixMS: at - 3 + 30000, OriginalCandidateReference: branch.CandidateReference, OriginalDirection: "direct",
		Candidates: []RuntimeTemporaryTargetScopedCandidate{branch}, Observation: RuntimeTemporaryTargetScopedObservation{AttemptReference: "current-coexistence-settled-source",
			StartedAtUnixMS: at - 2, SettledAtUnixMS: at - 1, DialOutcome: "failed", OriginalDestinationIP: "183.2.172.177", DestinationIP: "183.2.172.177"}}}
	q := RuntimeEnhancementTargetQuery{Target: port.facts.Target, DNSContextID: port.facts.DNSContextID, RuleSpace: base.capture.Rules[2].RuleSpace,
		RuleFingerprint: base.capture.Rules[2].RuleFingerprint, OriginalAdapter: "AUTO", BindingOrdinal: 2,
		OriginalCandidateIdentity: "current-native-direct", Candidates: []routing.ScopedNativeRankCandidate{{Identity: "current-native-direct", Direction: "direct"}}}
	q.Target.Identity.Value = "c.example"
	f.planReq.CatalogIdentitySHA256 = admitted.Catalog.IdentitySHA256
	f.now = time.Now().UnixMilli()
	return currentScopedLegacyCoexistence{f: f, request: RuntimeTemporaryTargetRouteContextRequest{ProfileID: config.ProfileID,
		ExpectedConfigurationRevision: config.ConfigurationRevision, Scoped: &ref}, port: port, collection: collection, learner: learner, query: q, lease: collection.Leases()[0]}
}

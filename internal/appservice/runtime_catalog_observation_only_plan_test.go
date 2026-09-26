package appservice

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// These are trusted-port Core fixtures, not native/device execution evidence.
// Retained ordinary diagnostics must not create learning or routing authority.
func TestRuntimeCatalogOriginalSnapshotPreservesObservationOnlyHistory(t *testing.T) {
	svc, request, reader, admission := runtimeCatalogTestFixture(t)
	_, witness, observedAt := newOrdinaryObservationFixture(t, nil)
	config := runtimeConfigForMutationTest(t, svc, request.ProfileID)
	witness.source.Profile = routing.ProfileIdentity{ID: config.ProfileID, ContentSHA256: config.Profile.ContentSHA256}
	witness.source.ConfigurationRevision = config.ConfigurationRevision
	witness.source.Publication.ArtifactSHA256 = reader.capture.Publication.ArtifactSHA256
	witness.facts.Event.OriginalIP = "203.0.113.1"
	witness.facts.Event.DestinationIP = "203.0.113.1"
	clearedWitness := *witness
	clearedWitness.facts = cloneOrdinaryFacts(witness.facts)
	clearedWitness.facts.Event.AttemptID = "original-native:cleared"
	clearedWitness.facts.Event.Host = "cleared.example"
	report, err := svc.ReportRuntimeOrdinaryTargetObservations(t.Context(),
		[]RuntimeOrdinaryTargetObservationWitness{witness, &clearedWitness}, time.UnixMilli(observedAt))
	if err != nil || report.AcceptedCount != 2 {
		t.Fatalf("retain public ordinary observation rows: %+v, %v", report, err)
	}
	target, err := runtimeTargetDescriptor(clearedWitness.facts.Event)
	if err != nil {
		t.Fatal(err)
	}
	page, err := svc.ListRuntimeTargetEvidencePage(t.Context(), RuntimeTargetPageRequest{
		First: &RuntimeTargetPageFirst{ProfileID: request.ProfileID, Target: &target.Identity},
	}, time.UnixMilli(observedAt))
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("read exact ordinary clear source: %+v, %v", page, err)
	}
	_, err = svc.ClearRuntimeTargetEvidence(t.Context(), RuntimeTargetClearRequest{
		ObservationOnly: true, ProfileID: request.ProfileID,
		ExpectedConfigurationRevision: page.ConfigurationRevision, ExpectedStateVersion: page.SourceStateVersion,
		ExpectedObservationSourceSHA256: page.Items[0].ObservationSourceSHA256,
		Target:                          target.Identity, NowUnixMS: observedAt,
	})
	if err != nil {
		t.Fatalf("commit ordinary clear barrier: %v", err)
	}
	store := svc.stateStore()
	before := cloneRuntimeTargetLearning(store.state.RuntimeTargetLearning)
	if before == nil || !before.ObservationOnly || before.Snapshot != nil || before.CatalogIdentitySHA256 != "" ||
		len(before.RecentEvents) != 1 || len(before.OrdinaryClearBarriers) != 1 ||
		len(before.ObservedBindings) != 0 || len(before.TransferDecisions) != 0 ||
		len(store.runtimeTargetIssued) != 0 || len(store.runtimeCatalogIssued) != 0 || len(store.state.EnhancementGrants.Slots) != 0 {
		t.Fatal("fixture did not retain only inert ordinary diagnostics and a clear barrier")
	}
	// Re-admit actual current trusted catalog facts with a fresh committed CAS.
	// The old ordinary source/owner is diagnostic history, never catalog evidence.
	config = runtimeConfigForMutationTest(t, svc, request.ProfileID)
	admission.ExpectedStateVersion = config.StateVersion
	admission.ExpectedConfigurationRevision = config.ConfigurationRevision
	admission.NowUnixMS = observedAt + 1
	accepted, err := svc.AdmitRuntimeRouteCatalog(t.Context(), admission, reader)
	if err != nil {
		t.Fatalf("fresh independent catalog admission: %v", err)
	}
	request.ExpectedStateVersion = accepted.SourceStateVersion
	request.CatalogIdentitySHA256 = accepted.Catalog.IdentitySHA256
	request.NowUnixMS = observedAt + 1
	result, err := svc.BuildRuntimeCatalogRoutePlans(t.Context(), request)
	if err != nil {
		t.Fatalf("fresh catalog original snapshot blocked by retained ordinary diagnostics: %v", err)
	}
	assertNoScopeGrantCatalog(t, result)
	if result.CatalogIdentitySHA256 != accepted.Catalog.IdentitySHA256 || !result.BaselineSnapshot.DefaultEntryAbsent {
		t.Fatal("original-only snapshot borrowed an old catalog or global default route")
	}
	encoded, err := routing.CanonicalRoutePlanSnapshotBytes(result.BaselineSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := routing.ParseCanonicalRoutePlanSnapshot(encoded); err != nil {
		t.Fatalf("current original-only snapshot is not valid canonical native input: %v", err)
	}
	request.NowUnixMS++
	replayed, err := svc.BuildRuntimeCatalogRoutePlans(t.Context(), request)
	if err != nil {
		t.Fatalf("repeat current original-only snapshot: %v", err)
	}
	replayedBytes, err := routing.CanonicalRoutePlanSnapshotBytes(replayed.BaselineSnapshot)
	if err != nil || !bytes.Equal(encoded, replayedBytes) {
		t.Fatal("same-source read changed still-valid snapshot bytes or renewed its deadline", err)
	}
	validTicket := store.runtimeCatalogIssued[len(store.runtimeCatalogIssued)-1]
	for name, corrupt := range map[string]func(*runtimeCatalogIssued){
		"ordinary_epoch": func(ticket *runtimeCatalogIssued) {
			ticket.Result.LearningScope.Epoch = before.ScopeEpoch
		},
		"embedded_hot_plan": func(ticket *runtimeCatalogIssued) {
			ticket.Result.BaselineSnapshot.CatalogExecution.TargetPlans = []routing.RouteCatalogTargetPlan{{}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			bad := validTicket
			bad.Result = cloneRuntimeCatalogPlans(validTicket.Result)
			corrupt(&bad)
			store.runtimeCatalogIssued = append(store.runtimeCatalogIssued, bad)
			request.NowUnixMS++
			current, err := svc.BuildRuntimeCatalogRoutePlans(t.Context(), request)
			if err != nil {
				t.Fatal(err)
			}
			currentBytes, err := routing.CanonicalRoutePlanSnapshotBytes(current.BaselineSnapshot)
			if err != nil || !bytes.Equal(encoded, currentBytes) || current.LearningScope.Epoch == before.ScopeEpoch {
				t.Fatal("current planning reused an ordinary scope or cached hot payload", err)
			}
		})
	}
	if !reflect.DeepEqual(before, store.state.RuntimeTargetLearning) || len(store.state.EnhancementGrants.Slots) != 0 {
		t.Fatal("planning changed ordinary rows, immutable source, clear barriers, marker, scope, or grants")
	}
}

func TestRuntimeCatalogObservationOnlyHistoryKeepsCurrentScopedRankAndRevocation(t *testing.T) {
	svc, reviewRequest, reader, _ := enhancementTargetReviewFixture(t, nil)
	before, observedAt := runtimeCatalogSeedOrdinaryHistory(t, svc, reviewRequest.ProfileID, reader.capture.Publication)
	withoutGrant, err := svc.PrepareRuntimeEnhancementExecutionCollection(t.Context(), enhancementCollectionRequest(t, svc, reviewRequest.ProfileID))
	if err != nil || withoutGrant == nil || !withoutGrant.Current() || len(withoutGrant.Leases()) != 0 {
		t.Fatal("ordinary diagnostics created an execution lease without public consent", err)
	}
	config := runtimeConfigForMutationTest(t, svc, reviewRequest.ProfileID)
	reviewRequest.ExpectedStateVersion = config.StateVersion
	reviewRequest.ExpectedConfigurationRevision = config.ConfigurationRevision
	review, err := svc.PreviewEnhancementTargetGrant(t.Context(), reviewRequest)
	if err != nil {
		t.Fatalf("fresh public target review: %v", err)
	}
	confirm := mutationRequestForTest(t, time.Now(), 994801, CoreMutationConfirmEnhancementGrant,
		confirmEnhancementGrantMutationPayload{ProfileID: reviewRequest.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256,
			ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
	confirmed, err := svc.ExecuteCoreMutation(t.Context(), confirm)
	if err != nil || confirmed == nil || confirmed.State != MutationStateCommitted || confirmed.EnhancementGrant == nil {
		t.Fatalf("fresh public target confirmation: %+v, %v", confirmed, err)
	}
	clock := &atomic.Int64{}
	clock.Store(max(time.Now().UnixMilli()+5, observedAt+1))
	cohortClock := func() time.Time { return time.UnixMilli(clock.Load()) }
	request := enhancementCollectionRequest(t, svc, reviewRequest.ProfileID)
	planRequest := RuntimeCatalogPlanRequest{ProfileID: request.ProfileID, ExpectedStateVersion: request.ExpectedStateVersion,
		CatalogIdentitySHA256: request.CatalogIdentitySHA256, NetworkContext: request.NetworkContext, NowUnixMS: clock.Load()}
	baseline, err := svc.BuildRuntimeCatalogRoutePlans(t.Context(), planRequest)
	if err != nil {
		t.Fatalf("original snapshot before legitimate scoped planning: %v", err)
	}
	assertNoScopeGrantCatalog(t, baseline)
	collection := enhancementCollectionPrepare(t, svc, reviewRequest.ProfileID, cohortClock)
	if len(collection.Leases()) != 1 || collection.Leases()[0].Binding().Scope.Kind != "target" {
		t.Fatal("independent current target consent was lost after the ordinary snapshot build")
	}
	lease := collection.Leases()[0]
	learner, err := svc.PrepareRuntimeEnhancementTargetLearning(t.Context(), collection)
	if err != nil || !learner.Current() {
		t.Fatalf("current scoped learner after ordinary snapshot: %v", err)
	}
	query := RuntimeEnhancementTargetQuery{Target: reader.capture.Target, DNSContextID: reader.capture.DNSContextID,
		RuleSpace: reader.capture.Rule.RuleSpace, RuleFingerprint: reader.capture.Rule.RuleFingerprint, BindingOrdinal: reader.capture.Rule.BindingOrdinal,
		OriginalAdapter: reader.capture.Rule.OriginalAdapter, Candidates: []routing.ScopedNativeRankCandidate{
			{Identity: "native-original", Direction: "proxy"}, {Identity: "native-allowed-alternate", Direction: "proxy"}}}
	if _, usable := learner.Read(lease, query, clock.Load()); usable {
		t.Fatal("old ordinary rows became scoped target health")
	}
	for index := 0; index < 2; index++ {
		enhancementLearningIngest(t, learner, lease, query, clock,
			"current-scoped:failure:"+string(rune('a'+index)), query.Candidates[0].Identity, "adapter_error", "connection_refused")
	}
	health, usable := learner.Read(lease, query, clock.Load())
	if !usable {
		t.Fatal("new independently admitted scoped outcomes were blocked by ordinary history")
	}
	planning := collection.Planning()
	ranker, err := routing.PrepareScopedNativeRank(planning.Profile, planning.Generation, planning.Behavior, query.Candidates)
	if err != nil {
		t.Fatal(err)
	}
	match, err := routing.RoutePlanTargetMatchKey(query.Target.Identity)
	if err != nil {
		t.Fatal(err)
	}
	input := routing.ScopedNativeRankInput{NowUnixMS: clock.Load(), ValidUntilUnixMS: lease.Binding().ValidUntilUnixMS,
		Network: planning.Network, MatchKey: match, Health: health.Health,
		HealthObservedAtUnixMS: health.ObservedAtUnixMS, HealthValidUntilUnixMS: health.ValidUntilUnixMS}
	decision, err := ranker.Rank(input)
	if err != nil || len(decision.OrderedCandidateIdentities) == 0 || decision.OrderedCandidateIdentities[0] != query.Candidates[1].Identity {
		t.Fatalf("existing shared Rank lost the independently authorized alternate: %+v, %v", decision, err)
	}
	other := query
	other.Target.Identity.Value = "b.example"
	other.BindingOrdinal = 1
	other.OriginalAdapter = "DIRECT"
	if _, usable := learner.Read(lease, other, clock.Load()); usable {
		t.Fatal("target consent widened to the unrelated original DIRECT rule")
	}
	hard := input
	hard.Network.IPv6Available = false
	hard.RequireIPv6 = true
	hard.Health = nil
	hard.HealthObservedAtUnixMS = 0
	hard.HealthValidUntilUnixMS = 0
	// An admitted proxy can carry an IPv6 destination over an IPv4 underlay.
	// Cold eligibility is not verified capability at its remote endpoint.
	proxyFamily, err := ranker.Rank(hard)
	if err != nil || len(proxyFamily.OrderedCandidateIdentities) != len(query.Candidates) || proxyFamily.Plan.ConfidenceBPS != 0 {
		t.Fatalf("IPv4 proxy transport lost cold eligibility or fabricated endpoint evidence: %+v, %v", proxyFamily, err)
	}
	directRanker, err := routing.PrepareScopedNativeRank(planning.Profile, planning.Generation, planning.Behavior,
		[]routing.ScopedNativeRankCandidate{{Identity: "native-direct", Direction: "direct"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := directRanker.Rank(hard); !errors.Is(err, routing.ErrNoEligiblePath) {
		t.Fatalf("DIRECT-only scope escaped the unavailable destination address family: %v", err)
	}
	hard.Network.IPv4Available = false
	if _, err := ranker.Rank(hard); !errors.Is(err, routing.ErrNoEligiblePath) {
		t.Fatalf("scoped proxy plan was issued without either physical transport family: %v", err)
	}
	if !reflect.DeepEqual(before, svc.stateStore().state.RuntimeTargetLearning) {
		t.Fatal("fresh scoped learning or Rank changed the legacy observation object")
	}
	grants, err := svc.ReadEnhancementGrants(t.Context(), reviewRequest.ProfileID)
	if err != nil {
		t.Fatal(err)
	}
	record := svc.stateStore().state.EnhancementGrants.Slots[0].Record
	revoke := mutationRequestForTest(t, time.Now(), 994802, CoreMutationRevokeEnhancementGrant,
		revokeEnhancementGrantMutationPayload{ProfileID: reviewRequest.ProfileID, RecordID: record.ID,
			ExpectedRecordRevision: record.Revision, ExpectedRecordSHA256: record.IdentitySHA256,
			ExpectedCollectionRevision: grants.CollectionRevision, ExpectedSlotRevision: confirmed.EnhancementGrant.SlotRevision})
	ended, err := svc.ExecuteCoreMutation(t.Context(), revoke)
	if err != nil || ended == nil || ended.State != MutationStateCommitted || collection.Current() || learner.Current() {
		t.Fatalf("public revocation left a scoped execution/learning capability current: %+v, %v", ended, err)
	}
	// The public mutation uses wall time. Observe its commit before preparing
	// the next cohort with the test's manually advanced observation clock.
	clock.Store(max(clock.Load(), time.Now().UnixMilli()))
	afterRevoke := enhancementCollectionPrepare(t, svc, reviewRequest.ProfileID, cohortClock)
	if len(afterRevoke.Leases()) != 0 {
		t.Fatal("ordinary history or cached scoped health revived a revoked grant")
	}
	if !reflect.DeepEqual(before, svc.stateStore().state.RuntimeTargetLearning) {
		t.Fatal("public scoped revocation changed ordinary rows or their original source")
	}
}

func TestRuntimeCatalogObservationOnlyHistoryRetainsCurrentAuthorityFences(t *testing.T) {
	svc, request, reader, _ := runtimeCatalogTestFixture(t)
	oldVersion := request.ExpectedStateVersion
	before, observedAt := runtimeCatalogSeedOrdinaryHistory(t, svc, request.ProfileID, reader.capture.Publication)
	request.ExpectedStateVersion = runtimeConfigForMutationTest(t, svc, request.ProfileID).StateVersion
	request.NowUnixMS = observedAt + 1
	bad := request
	bad.ExpectedStateVersion = oldVersion
	if _, err := svc.BuildRuntimeCatalogRoutePlans(t.Context(), bad); !errors.Is(err, ErrRuntimeCatalogFence) {
		t.Fatalf("old caller state bypassed the current catalog fence: %v", err)
	}
	bad = request
	bad.CatalogIdentitySHA256 = "sha256:" + strings.Repeat("0", 64)
	if _, err := svc.BuildRuntimeCatalogRoutePlans(t.Context(), bad); !errors.Is(err, ErrRuntimeCatalogFence) {
		t.Fatalf("old/unknown catalog identity bypassed current references: %v", err)
	}
	reader.valid = false
	if _, err := svc.BuildRuntimeCatalogRoutePlans(t.Context(), request); !errors.Is(err, ErrRuntimeCatalogSource) {
		t.Fatalf("retired native source became usable through ordinary history: %v", err)
	}
	reader.valid = true
	if _, err := svc.BuildRuntimeCatalogRoutePlans(t.Context(), request); !errors.Is(err, ErrRuntimeCatalogFence) {
		t.Fatalf("restored labels revived a retired accepted catalog without fresh admission: %v", err)
	}
	if !reflect.DeepEqual(before, svc.stateStore().state.RuntimeTargetLearning) {
		t.Fatal("rejected old state/catalog/source changed retained diagnostic history")
	}
}

func runtimeCatalogSeedOrdinaryHistory(t *testing.T, svc *Service, profileID string, publication RuntimeCatalogPublication) (*runtimeTargetLearningState, int64) {
	t.Helper()
	_, witness, observedAt := newOrdinaryObservationFixture(t, nil)
	config := runtimeConfigForMutationTest(t, svc, profileID)
	witness.source.Profile = routing.ProfileIdentity{ID: config.ProfileID, ContentSHA256: config.Profile.ContentSHA256}
	witness.source.ConfigurationRevision = config.ConfigurationRevision
	witness.source.Publication.ArtifactSHA256 = publication.ArtifactSHA256
	witness.facts.Event.OriginalIP = "203.0.113.1"
	witness.facts.Event.DestinationIP = "203.0.113.1"
	result, err := svc.ReportRuntimeOrdinaryTargetObservations(t.Context(),
		[]RuntimeOrdinaryTargetObservationWitness{witness}, time.UnixMilli(observedAt))
	if err != nil || result.AcceptedCount != 1 {
		t.Fatalf("retain inert public ordinary observation: %+v, %v", result, err)
	}
	before := cloneRuntimeTargetLearning(svc.stateStore().state.RuntimeTargetLearning)
	if before == nil || !before.ObservationOnly || before.Snapshot != nil || before.CatalogIdentitySHA256 != "" ||
		len(before.RecentEvents) != 1 || len(before.ObservedBindings) != 0 || len(before.TransferDecisions) != 0 {
		t.Fatal("ordinary fixture acquired legacy scope or executable learning")
	}
	return before, observedAt
}

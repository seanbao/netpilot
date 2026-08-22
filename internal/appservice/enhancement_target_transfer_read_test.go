package appservice

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Trusted-port controls over the normal public consent/opaque collection and
// actual authenticated window constructor. Real native queue/socket/budget
// custody is tested separately by the Native owner, not claimed by these mocks.
type scopedTransferCurrentTestReader struct {
	*enhancementExecutionTestReader
	clock   func() int64
	request RuntimeEnhancementTargetTransferCurrentRequest
	read    func(context.Context, RuntimeEnhancementTargetTransferCurrentRequest) (RuntimeEnhancementTargetTransferCurrentObservation, error)
}

func (r *scopedTransferCurrentTestReader) ReadRuntimeEnhancementTargetTransferCurrent(ctx context.Context, q RuntimeEnhancementTargetTransferCurrentRequest) (RuntimeEnhancementTargetTransferCurrentObservation, error) {
	r.request = q
	if r.read != nil {
		return r.read(ctx, q)
	}
	return RuntimeEnhancementTargetTransferCurrentObservation{ObservedAtUnixMS: r.clock()}, nil
}

func scopedTransferReadForTest(t *testing.T, svc *Service, lease *RuntimeEnhancementExecutionLease, now int64) RuntimeEnhancementTargetCacheEntry {
	t.Helper()
	read, err := svc.ReadRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, NowUnixMS: now})
	if err != nil || len(read.Entries) != 1 {
		t.Fatalf("scoped source read: %+v %v", read, err)
	}
	return read.Entries[0]
}

func TestScopedTransferReadDetachedHistoryComparisonIdentityAndNoAuthority(t *testing.T) {
	svc, l, lease, q, _, clock := enhancementLearningFixture(t)
	scopedTransferThree(t, l, lease, q, clock, "read-baseline", q.Candidates[0].Identity, nil, 64<<10)
	health, _ := l.Read(lease, q, clock.Load())
	if health.Trial == nil {
		t.Fatal("normal qualified baseline did not issue original trial")
	}
	trialMetadata := health.Trial.Metadata()
	first := scopedTransferReadForTest(t, svc, lease, clock.Load())
	if first.Transfer == nil || first.Transfer.State != "trial_issued" || first.Transfer.Trial == nil || first.Transfer.Trial.IdentitySHA256 != trialMetadata.IdentitySHA256 ||
		first.Transfer.Trial.MaxNewConnections != trialMetadata.MaxNewConnections || first.Transfer.Trial.MaxConcurrentConnections != trialMetadata.MaxConcurrentConnections ||
		first.Transfer.Trial.DialTimeoutMS != trialMetadata.DialTimeoutMS || !first.Transfer.HistoricalOnly || first.Transfer.Current.SourceCurrent != nil || first.Transfer.Current.Trial != nil {
		t.Fatal("historical issued ceiling became current allowance or incorrect original metadata", first.Transfer)
	}
	scopedTransferThree(t, l, lease, q, clock, "read-candidate", q.Candidates[1].Identity, health.Trial, 512<<10)
	health, _ = l.Read(lease, q, clock.Load())
	beforeRaw := cloneRuntimeEnhancementTargetCacheState(svc.stateStore().state.RuntimeScopedTargetCache)
	beforeVersion := svc.stateStore().versionLocked()
	row := scopedTransferReadForTest(t, svc, lease, clock.Load())
	if row.Transfer.State != "comparison_ready" || row.Transfer.ComparisonIdentitySHA256 == "" || row.Transfer.ComparisonIdentitySHA256 != health.ComparisonIdentitySHA256 ||
		row.Source.RecordSHA256 != lease.Binding().RecordSHA256 || row.Source.BindingOrdinal != q.BindingOrdinal || row.Source.RuleSpace != q.RuleSpace ||
		row.Source.OriginalAdapter != q.OriginalAdapter || len(row.PathCandidates) != 2 || len(row.Transfer.Paths) != 2 {
		t.Fatal("comparison/source/opaque branch mapping is not the actual scoped source", row)
	}
	for _, p := range row.Transfer.Paths {
		if p.IdentityKind != "scoped_branch" || p.CandidateIdentity == "" || strings.HasPrefix(p.CandidateIdentity, "native-") {
			t.Fatal("hash leaked as a native node label", p)
		}
	}
	clock.Add(1)
	second := scopedTransferReadForTest(t, svc, lease, clock.Load())
	if row.Transfer.ComparisonIdentitySHA256 != second.Transfer.ComparisonIdentitySHA256 || row.Transfer.Trial.ValidUntilUnixMS != second.Transfer.Trial.ValidUntilUnixMS ||
		!reflect.DeepEqual(beforeRaw, svc.stateStore().state.RuntimeScopedTargetCache) || beforeVersion != svc.stateStore().versionLocked() {
		t.Fatal("time-only read changed comparison/source/rawCAS/version/TTL")
	}
	row.Transfer.Paths[0].AdapterChain[0] = "caller-mutated"
	row.PathCandidates[0].CandidateIdentity = "caller-forged"
	if again := scopedTransferReadForTest(t, svc, lease, clock.Load()); again.Transfer.Paths[0].AdapterChain[0] == "caller-mutated" || again.PathCandidates[0].CandidateIdentity == "caller-forged" {
		t.Fatal("read aliases stored facts")
	}
	if _, err := json.Marshal(RuntimeEnhancementTargetTransferCurrentRequest{Trial: health.Trial}); err == nil {
		t.Fatal("current request exported an opaque trial capability")
	}
}

func TestScopedTransferReadNativeCurrentAndExactOriginalBudgetAreOptionalDetached(t *testing.T) {
	svc, l, lease, q, base, clock := enhancementLearningFixture(t)
	scopedTransferThree(t, l, lease, q, clock, "current-baseline", q.Candidates[0].Identity, nil, 64<<10)
	h, _ := l.Read(lease, q, clock.Load())
	reader := &scopedTransferCurrentTestReader{enhancementExecutionTestReader: base, clock: clock.Load}
	// The richer trusted port is admitted publicly; no private execution lease
	// is seeded or reconstructed when its read capability is attached.
	config := runtimeConfigForMutationTest(t, svc, lease.Binding().ProfileID)
	pub := base.runtimeCatalogTestReader.capture.Publication
	if _, err := svc.AdmitRuntimeRouteCatalog(context.Background(), RuntimeCatalogAdmissionRequest{ProfileID: config.ProfileID, ExpectedStateVersion: config.StateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: pub.OwnerEpoch, ExpectedArtifactSHA256: pub.ArtifactSHA256, NowUnixMS: clock.Load()}, reader); err != nil {
		t.Fatal(err)
	}
	unknown := scopedTransferReadForTest(t, svc, lease, clock.Load())
	if unknown.Transfer.Current.SourceCurrent != nil || unknown.Transfer.Current.Trial != nil {
		t.Fatal("unavailable source invented 0 or current execution")
	}
	used, active, remaining, retired, yes := uint32(1), uint32(1), uint32(2), false, true
	reader.read = func(_ context.Context, r RuntimeEnhancementTargetTransferCurrentRequest) (RuntimeEnhancementTargetTransferCurrentObservation, error) {
		if r.Trial != h.Trial || r.TrialIdentitySHA256 != h.Trial.Metadata().IdentitySHA256 || r.Target != q.Target.Identity || r.Publication != pub {
			t.Fatal("read did not carry exact original trial/source custody", r)
		}
		return RuntimeEnhancementTargetTransferCurrentObservation{SourceCurrent: &yes, ObservedAtUnixMS: clock.Load(), Trial: &RuntimeEnhancementTrialBudgetObservation{
			IdentitySHA256: r.TrialIdentitySHA256, ObservedAtUnixMS: clock.Load(), UsedConnections: &used, ActiveConnections: &active, RemainingConnections: &remaining, Retired: &retired}}, nil
	}
	before := cloneRuntimeEnhancementTargetCacheState(svc.stateStore().state.RuntimeScopedTargetCache)
	row := scopedTransferReadForTest(t, svc, lease, clock.Load())
	if row.Transfer.Current.Trial == nil || *row.Transfer.Current.Trial.RemainingConnections != 2 || row.Transfer.Current.PermissionCurrent == nil || !*row.Transfer.Current.PermissionCurrent ||
		row.Transfer.Current.ReceiptCustodyCurrent == nil || !*row.Transfer.Current.ReceiptCustodyCurrent {
		t.Fatal("actual exact budget read lost known facets", row.Transfer.Current)
	}
	used, active, remaining = 3, 0, 0
	if *row.Transfer.Current.Trial.UsedConnections != 1 || *row.Transfer.Current.Trial.ActiveConnections != 1 || *row.Transfer.Current.Trial.RemainingConnections != 2 {
		t.Fatal("native mutable pointers escaped detached read")
	}
	if !reflect.DeepEqual(before, svc.stateStore().state.RuntimeScopedTargetCache) {
		t.Fatal("budget read mutated original credit/CAS")
	}
	reader.read = func(_ context.Context, r RuntimeEnhancementTargetTransferCurrentRequest) (RuntimeEnhancementTargetTransferCurrentObservation, error) {
		return RuntimeEnhancementTargetTransferCurrentObservation{SourceCurrent: &yes, ObservedAtUnixMS: clock.Load(), Trial: &RuntimeEnhancementTrialBudgetObservation{IdentitySHA256: "sha256:" + strings.Repeat("f", 64), ObservedAtUnixMS: clock.Load(), RemainingConnections: &remaining}}, nil
	}
	if forged := scopedTransferReadForTest(t, svc, lease, clock.Load()); forged.Transfer.Current.Trial != nil {
		t.Fatal("unrelated trial budget borrowed current custody")
	}
}

func TestScopedTransferReadActualAdoptionDifferentFromRankAndBoundedStages(t *testing.T) {
	svc, l, lease, q, _, clock := enhancementLearningFixture(t)
	for i := 0; i < 20; i++ {
		now := clock.Add(1)
		f := RuntimeEnhancementTargetOutcome{Query: q, CandidateIdentity: q.Candidates[1].Identity, AttemptID: "real-return-" + string(rune('a'+i)), Kind: "adapter_return", StartedAtUnixMS: now, ObservedAtUnixMS: now,
			Selection: &RuntimeEnhancementTargetSelectionFacts{RankBasis: string(routing.RoutePlanReasonOriginalPreferred), ActualAttemptLane: "ordered_prebusiness_fallback", SelectedCandidateIdentity: q.Candidates[0].Identity}}
		got, err := l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: lease, current: true, facts: f}})
		if err != nil || got.Accepted != 1 {
			t.Fatal(got, err)
		}
	}
	row := scopedTransferReadForTest(t, svc, lease, clock.Load())
	if row.Transfer.State != "no_qualified_samples" || len(row.Transfer.Adoptions) != 16 || row.Transfer.ComparisonIdentitySHA256 != "" {
		t.Fatal("adapter-only returns fabricated comparison or unbounded history", row.Transfer)
	}
	for _, use := range row.Transfer.Adoptions {
		if use.CandidateIdentity == use.Selection.SelectedCandidateIdentity || use.Stage != "adapter_return" || use.Selection.ComparisonIdentitySHA256 != "" {
			t.Fatal("fallback actor was mislabeled Rank winner/comparison/application success", use)
		}
	}
	stored := cloneRuntimeEnhancementTargetCacheState(svc.stateStore().state.RuntimeScopedTargetCache)
	encoded, _ := json.Marshal(stored)
	var raw runtimeEnhancementTargetCacheState
	if json.Unmarshal(encoded, &raw) != nil {
		t.Fatal("new adoption history did not preserve typed raw roundtrip")
	}
	loaded := newRuntimeEnhancementTargetLearningStore(&raw)
	for _, entry := range loaded.view.Load().entries {
		if entry.nativeAuthenticated || entry.transferAuthenticated || entry.trial != nil {
			t.Fatal("serialized adoption history recreated native authority")
		}
	}
	if err := validateScopedAdoptions(stored.Entries[0]); err != nil {
		t.Fatal(err)
	}
	bad := stored.Entries[0]
	bad.Adoptions = cloneScopedAdoptions(bad.Adoptions)
	bad.Adoptions[0].Selection.ComparisonIdentitySHA256 = "sha256:" + strings.Repeat("a", 64)
	if validateScopedAdoptions(bad) == nil {
		t.Fatal("fallback serialized metadata claimed comparison adoption")
	}
}

func TestScopedTransferReadWithdrawalsAndExpiredSourceDoNotMintTrial(t *testing.T) {
	svc, l, lease, q, _, clock := enhancementLearningFixture(t)
	scopedTransferThree(t, l, lease, q, clock, "stop-read-base", q.Candidates[0].Identity, nil, 64<<10)
	h, _ := l.Read(lease, q, clock.Load())
	now := clock.Add(1)
	result, err := l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: lease, current: true, facts: RuntimeEnhancementTargetOutcome{
		Query: q, CandidateIdentity: q.Candidates[1].Identity, AttemptID: "real-dial-stop", Kind: "adapter_error", ErrorKind: "dial_timeout", StartedAtUnixMS: now, ObservedAtUnixMS: now, Trial: h.Trial,
		Selection: &RuntimeEnhancementTargetSelectionFacts{RankBasis: string(routing.RoutePlanReasonTransferTrial), ActualAttemptLane: "trial_candidate", SelectedCandidateIdentity: q.Candidates[0].Identity, TrialIdentitySHA256: h.Trial.Metadata().IdentitySHA256}}}})
	if err != nil || result.Accepted != 1 {
		t.Fatal(result, err)
	}
	before := cloneRuntimeEnhancementTargetCacheState(svc.stateStore().state.RuntimeScopedTargetCache)
	row := scopedTransferReadForTest(t, svc, lease, clock.Load())
	if row.Transfer.State != "trial_stopped" || row.Transfer.Withdrawal == nil || row.Transfer.Withdrawal.ReasonCode != "dial_timeout" || row.Transfer.ComparisonIdentitySHA256 != "" ||
		row.Transfer.Trial.ValidUntilUnixMS != h.Trial.Metadata().ValidUntilUnixMS || h.Trial.Current() {
		t.Fatal("read revived stopped trial/preference or lost truthful withdrawal", row.Transfer)
	}
	if len(row.Transfer.Adoptions) != 1 || row.Transfer.Adoptions[0].AttemptID != row.Transfer.Withdrawal.AttemptID || row.Transfer.Adoptions[0].Stage != "adapter_error" ||
		row.Transfer.Adoptions[0].Selection.ActualAttemptLane != "trial_candidate" || row.Transfer.Adoptions[0].CandidateIdentity == row.Transfer.Adoptions[0].Selection.SelectedCandidateIdentity {
		t.Fatal("own-budget stop lost original actual attempt/selection metadata or mislabeled target failure", row.Transfer.Adoptions)
	}
	clock.Add(1)
	scopedTransferReadForTest(t, svc, lease, clock.Load())
	if !reflect.DeepEqual(before, svc.stateStore().state.RuntimeScopedTargetCache) {
		t.Fatal("withdrawal read wrote state")
	}
	// Isolated historical projector still expresses original expiry without
	// depending on a fabricated legacy lease, scope epoch or target hot plan.
	expired := scopedTransferReadEvidence(before.Entries[0], before.Entries[0].Transfer.Decision.ValidUntilUnixMS)
	if expired.State != "expired" || expired.ComparisonIdentitySHA256 != "" {
		t.Fatal("expired historical cohort remained comparable")
	}
}

func TestScopedTransferReadRealDecisiveSQLiteFailureSeparatesPermissionAndUnavailableTrial(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, _, oldLease, q, base, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	reader := &scopedTransferCurrentTestReader{enhancementExecutionTestReader: base, clock: clock.Load}
	config := runtimeConfigForMutationTest(t, svc, oldLease.Binding().ProfileID)
	pub := base.runtimeCatalogTestReader.capture.Publication
	if _, err := svc.AdmitRuntimeRouteCatalog(context.Background(), RuntimeCatalogAdmissionRequest{ProfileID: config.ProfileID, ExpectedStateVersion: config.StateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: pub.OwnerEpoch, ExpectedArtifactSHA256: pub.ArtifactSHA256, NowUnixMS: clock.Load()}, reader); err != nil {
		t.Fatal(err)
	}
	c := enhancementCollectionPrepare(t, svc, config.ProfileID, func() time.Time { return time.UnixMilli(clock.Load()) })
	l, err := svc.PrepareRuntimeEnhancementTargetLearning(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	lease := c.Leases()[0]
	scopedTransferThree(t, l, lease, q, clock, "fail-read-real-baseline", q.Candidates[0].Identity, nil, 64<<10)
	h, _ := l.Read(lease, q, clock.Load())
	if h.Trial == nil {
		t.Fatal("missing genuinely issued Core trial")
	}
	yes, used, active, remaining, retired := true, uint32(0), uint32(0), uint32(3), false
	reader.read = func(_ context.Context, r RuntimeEnhancementTargetTransferCurrentRequest) (RuntimeEnhancementTargetTransferCurrentObservation, error) {
		if r.Trial != h.Trial {
			t.Fatal("getter did not carry original trial pointer")
		}
		return RuntimeEnhancementTargetTransferCurrentObservation{SourceCurrent: &yes, ObservedAtUnixMS: clock.Load(), Trial: &RuntimeEnhancementTrialBudgetObservation{
			IdentitySHA256: r.TrialIdentitySHA256, ObservedAtUnixMS: clock.Load(), UsedConnections: &used, ActiveConnections: &active, RemainingConnections: &remaining, Retired: &retired}}, nil
	}
	beforeRead := scopedTransferReadForTest(t, svc, lease, clock.Load())
	if beforeRead.Transfer.Current.Trial == nil || *beforeRead.Transfer.Current.Trial.RemainingConnections != 3 {
		t.Fatal("positive original registry control absent")
	}
	f := scopedTransferOpened(t, l, lease, q, clock, "fail-read-real-stop-window", q.Candidates[1].Identity, h.Trial)
	for seq := int64(1); seq <= 2; seq++ {
		scopedTransferWindow(t, l, f, clock, seq, 4*time.Second, 1)
	}
	facts := scopedTransferNextFacts(f, clock, 3, 4*time.Second, 1)
	w := &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}
	before := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	db := store.runtimeHistory.(*sqliteRuntimeHistoryStore).db
	if _, err := db.Exec("CREATE TRIGGER fail_f8_read_decision BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT,'decisive read fixture failed'); END"); err != nil {
		t.Fatal(err)
	}
	result, err := l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w})
	if err == nil || result.Accepted != 0 || h.Trial.Current() || !reflect.DeepEqual(before, store.state.RuntimeScopedTargetCache) {
		t.Fatal("real SQLite decisive failure did not preserve raw ledger and suspend execution", result, err)
	}
	failedRead := scopedTransferReadForTest(t, svc, lease, clock.Load())
	current := failedRead.Transfer.Current
	if failedRead.Transfer.State != "trial_issued" || current.SourceCurrent == nil || !*current.SourceCurrent || current.PermissionCurrent == nil || !*current.PermissionCurrent ||
		current.ReceiptCustodyCurrent == nil || *current.ReceiptCustodyCurrent || current.Trial != nil || remaining != 3 || retired {
		t.Fatal("failed decisive save either forged revoked permission/zero registry or falsely published executable old allowance", failedRead.Transfer, current)
	}
	if _, err := db.Exec("DROP TRIGGER fail_f8_read_decision"); err != nil {
		t.Fatal(err)
	}
	result, err = l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w})
	if err != nil || result.Accepted != 1 {
		t.Fatal("same original pending fact did not commit after failure removal", result, err)
	}
	committed := scopedTransferReadForTest(t, svc, lease, clock.Load())
	if committed.Transfer.State != "trial_stopped" || committed.Transfer.Current.Trial != nil || h.Trial.Current() || remaining != 3 || retired {
		t.Fatal("durable stop revived native allowance or forged registry retirement", committed.Transfer)
	}
}

func TestScopedTransferReadDifferentActualSamplesBecomeIncomparableWithoutFirstLabel(t *testing.T) {
	svc, l, lease, q, _, clock := enhancementLearningFixture(t)
	for i, address := range []string{"8.8.8.8", "9.9.9.9", "8.8.8.8"} {
		now := clock.Add(10)
		query := q
		query.OriginalCandidateIdentity = q.Candidates[0].Identity
		// Actual facts are fixed before the real opaque admission constructor;
		// never edit an admitted stream or its retained source/observation.
		w := &scopedTransferTestAdmission{lease: lease, live: true, facts: RuntimeEnhancementTargetOutcome{Query: query, CandidateIdentity: q.Candidates[0].Identity,
			AttemptID: "mixed-native-sample-" + string(rune('a'+i)), Kind: "transport_opened", StartedAtUnixMS: now - 5, ObservedAtUnixMS: now,
			StartedUnixNS: now * 1_000_000, ObservedUnixNS: now * 1_000_000, AdapterChain: []string{"actual-leaf", "AUTO"}, RequestedAddress: address}}
		flow, err := l.AdmitEstablishedFlow(w)
		if err != nil {
			t.Fatal(err)
		}
		for seq := int64(1); seq <= 3; seq++ {
			scopedTransferWindow(t, l, flow, clock, seq, time.Second, 64<<10)
		}
	}
	row := scopedTransferReadForTest(t, svc, lease, clock.Load())
	if row.Transfer == nil || row.Transfer.State != "incomparable" || len(row.Transfer.Paths) != 1 {
		t.Fatal("mixed actual sample projection lost incomparable state", row.Transfer)
	}
	p := row.Transfer.Paths[0]
	if p.ConsistentIdentity || len(p.AdapterChain) != 0 || p.RequestedAddress != "" || p.DestinationIsFakeIP || p.CandidateIdentity != q.Candidates[0].Identity || p.SampleCount != 3 {
		t.Fatal("mixed cohort presented first sample as current native identity", p)
	}
}

func TestScopedTransferReadAdoptionStageOrderAndComparisonBasisAreRealFacts(t *testing.T) {
	selection := RuntimeEnhancementTargetSelectionFacts{RankBasis: string(routing.RoutePlanReasonOriginalPreferred), ActualAttemptLane: "rank_selected", SelectedCandidateIdentity: "actual-selected"}
	first := RuntimeEnhancementTargetOutcome{AttemptID: "same-original-attempt", CandidateIdentity: "actual-selected", Kind: "transport_opened", ObservedAtUnixMS: 1000, Selection: &selection}
	values := scopedTransferAdoptions(nil, first)
	for _, stage := range []string{"adapter_return", "adapter_error"} {
		late := first
		late.Kind = stage
		if got := scopedTransferAdoptions(values, late); !reflect.DeepEqual(values, got) {
			t.Fatal("same-time zero-byte late callback regressed opened stage", stage, got)
		}
	}
	progress := first
	progress.Kind = "transport_progress"
	progress.ObservedAtUnixMS++
	values = scopedTransferAdoptions(values, progress)
	closed := progress
	closed.Kind = "transport_closed"
	closed.ObservedAtUnixMS++
	values = scopedTransferAdoptions(values, closed)
	late := progress
	late.ObservedAtUnixMS = closed.ObservedAtUnixMS + 1
	if got := scopedTransferAdoptions(values, late); !reflect.DeepEqual(values, got) {
		t.Fatal("closed actual callback allowed a later nonterminal regression")
	}
	errorFacts := first
	errorFacts.Kind = "adapter_error"
	errValues := scopedTransferAdoptions(nil, errorFacts)
	if got := scopedTransferAdoptions(errValues, first); !reflect.DeepEqual(errValues, got) {
		t.Fatal("terminal pre-business error revived the same native attempt")
	}
	selection.ComparisonIdentitySHA256 = "sha256:" + strings.Repeat("a", 64)
	if validScopedSelection(selection) {
		t.Fatal("non-transfer Rank reason claimed comparison adoption")
	}
	selection.RankBasis = string(routing.RoutePlanReasonTargetTransfer)
	if !validScopedSelection(selection) {
		t.Fatal("real transfer Rank reason lost actual comparison reference")
	}
	selection.RankBasis = string(routing.RoutePlanReasonTransferBaselineRetained)
	if !validScopedSelection(selection) {
		t.Fatal("retained baseline Rank reason lost actual comparison reference")
	}
	retained := first
	retained.Selection = &selection
	adoptions := scopedTransferAdoptions(nil, retained)
	if len(adoptions) != 1 || adoptions[0].Selection.ComparisonIdentitySHA256 != selection.ComparisonIdentitySHA256 ||
		adoptions[0].Selection.RankBasis != selection.RankBasis {
		t.Fatal("retained comparison adoption lost its actual selection basis", adoptions)
	}
	retained.CandidateIdentity = "different-actual-candidate"
	if got := scopedTransferAdoptions(nil, retained); len(got) != 0 {
		t.Fatal("retained comparison reference adopted a different actual candidate", got)
	}
	selection.ComparisonIdentitySHA256 = ""
	if !validScopedSelection(selection) {
		t.Fatal("retained baseline Rank reason required invented comparison identity")
	}
}

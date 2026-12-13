package appservice

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Independent Core trusted-port controls, not Native socket/quota proof. Only
// public Confirm/catalog admission and the opaque collection/flow constructors
// create authority. Budgets below model independently returned Native facts;
// their IDs/pointers must be joined to the actual Core-issued trial, never a
// desired candidate, serialized record, or hand-built private trial.
// Eight-candidate/21-connection positive execution, actual Native reservations
// and genuine source readmission beyond this fixture's ~29s lease remain
// separate unverified gates; the ninth-candidate control is not their proof.
type scopedFairRoundBudget struct {
	trial                   *RuntimeEnhancementTransferTrial
	used, active, remaining uint32
	retired                 bool
	unknown                 bool
}

type scopedFairRoundFixture struct {
	svc     *Service
	learner *RuntimeEnhancementTargetLearner
	lease   *RuntimeEnhancementExecutionLease
	query   RuntimeEnhancementTargetQuery
	clock   *atomic.Int64
	chains  map[string]*scopedChainTestCustody
	budgets map[string]*scopedFairRoundBudget
	reader  *scopedTransferCurrentTestReader
}

func newScopedFairRoundFixture(t *testing.T, store *stateStore) scopedFairRoundFixture {
	t.Helper()
	svc, _, originalLease, query, base, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	reader := &scopedTransferCurrentTestReader{enhancementExecutionTestReader: base, clock: clock.Load}
	config := runtimeConfigForMutationTest(t, svc, originalLease.Binding().ProfileID)
	pub := base.runtimeCatalogTestReader.capture.Publication
	if _, err := svc.AdmitRuntimeRouteCatalog(t.Context(), RuntimeCatalogAdmissionRequest{
		ProfileID: config.ProfileID, ExpectedStateVersion: config.StateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: pub.OwnerEpoch,
		ExpectedArtifactSHA256: pub.ArtifactSHA256, NowUnixMS: clock.Load(),
	}, reader); err != nil {
		t.Fatal("public richer current-reader admission before data", err)
	}
	collection := enhancementCollectionPrepare(t, svc, config.ProfileID, func() time.Time { return time.UnixMilli(clock.Load()) })
	learner, err := svc.PrepareRuntimeEnhancementTargetLearning(t.Context(), collection)
	if err != nil || len(collection.Leases()) != 1 {
		t.Fatal("ordinary public scoped collection/learner", err)
	}
	query.Candidates = append(query.Candidates, routing.ScopedNativeRankCandidate{Identity: "actual-root/actual-third", Direction: "proxy"})
	query.OriginalCandidateIdentity = query.Candidates[0].Identity
	f := scopedFairRoundFixture{svc: svc, learner: learner, lease: collection.Leases()[0], query: query,
		clock: clock, reader: reader, chains: map[string]*scopedChainTestCustody{}, budgets: map[string]*scopedFairRoundBudget{}}
	for _, candidate := range query.Candidates {
		f.chains[candidate.Identity] = scopedChainCustodyForTest(candidate.Identity, 1)
	}
	reader.read = func(_ context.Context, request RuntimeEnhancementTargetTransferCurrentRequest) (RuntimeEnhancementTargetTransferCurrentObservation, error) {
		if request.ProfileID != config.ProfileID || request.Publication != pub || request.Target != query.Target.Identity ||
			request.RecordID != f.lease.Binding().RecordID || request.DNSContextID != query.DNSContextID {
			t.Fatal("independent read escaped exact original scoped source", request)
		}
		yes := true
		result := RuntimeEnhancementTargetTransferCurrentObservation{SourceCurrent: &yes, ObservedAtUnixMS: clock.Load(),
			SampleChains: scopedPageTrustedTestObservations(request.SampleChains)}
		budget := f.budgets[request.TrialIdentitySHA256]
		if budget == nil || budget.unknown {
			return result, nil // Missing budget is unknown, not an exhausted allowance.
		}
		if request.Trial != budget.trial || request.TrialIdentitySHA256 != budget.trial.Metadata().IdentitySHA256 {
			t.Fatal("new round borrowed a different native budget/opaque pointer", request)
		}
		result.Trial = &RuntimeEnhancementTrialBudgetObservation{IdentitySHA256: request.TrialIdentitySHA256,
			ObservedAtUnixMS: clock.Load(), UsedConnections: &budget.used, ActiveConnections: &budget.active,
			RemainingConnections: &budget.remaining, Retired: &budget.retired}
		return result, nil
	}
	return f
}

func (f scopedFairRoundFixture) entry(t *testing.T) runtimeEnhancementTargetLearningEntry {
	t.Helper()
	view := f.learner.private.cache.view.Load()
	if view == nil || len(view.entries) != 1 {
		t.Fatal("expected one exact current scoped cohort")
	}
	for _, entry := range view.entries {
		return entry
	}
	panic("unreachable")
}

func (f scopedFairRoundFixture) budget(t *testing.T, trial *RuntimeEnhancementTransferTrial) *scopedFairRoundBudget {
	t.Helper()
	if trial == nil || !trial.Current() {
		t.Fatal("budget fixture requires an actual current Core-issued trial")
	}
	metadata := trial.Metadata()
	if metadata.MaxNewConnections != 3 || metadata.MaxConcurrentConnections != 1 || metadata.DialTimeoutMS != 1000 {
		t.Fatal("fair round changed original 3/1 bounded allowance", metadata)
	}
	budget := &scopedFairRoundBudget{trial: trial, remaining: 3}
	f.budgets[metadata.IdentitySHA256] = budget
	return budget
}

func (f scopedFairRoundFixture) firstComparison(t *testing.T) (*RuntimeEnhancementTransferTrial, *RuntimeEnhancementTargetFlow) {
	t.Helper()
	base := f.query.Candidates[0].Identity
	scopedChainThreeForTest(t, f.learner, f.lease, f.query, f.clock, "fair-original-", base, nil, f.chains[base], 64<<10)
	health, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
	if !ok || health.Trial == nil {
		t.Fatal("qualified original baseline did not issue finite first trial")
	}
	trial := health.Trial
	budget := f.budget(t, trial)
	candidate := trial.Metadata().CandidateIdentity // Never prescribe a wanted winner.
	if candidate == base || f.chains[candidate] == nil {
		t.Fatal("Core issued outside the actual reviewed candidate set", candidate)
	}
	var last *RuntimeEnhancementTargetFlow
	for i := 0; i < 3; i++ {
		budget.used, budget.active, budget.remaining = uint32(i+1), 1, uint32(2-i)
		last = scopedChainOpenedForTest(t, f.learner, f.lease, f.query, f.clock,
			"fair-first-"+string(rune('a'+i)), candidate, trial, f.chains[candidate])
		for sequence := int64(1); sequence <= 3; sequence++ {
			scopedTransferWindow(t, f.learner, last, f.clock, sequence, time.Second, 512<<10)
		}
		if i != 2 {
			budget.active = 0
		}
	}
	health, ok = f.learner.Read(f.lease, f.query, f.clock.Load())
	if !ok || health.TransferComparison == nil || health.TransferComparison.BaselineSamples != 3 || health.TransferComparison.CandidateSamples != 3 ||
		f.entry(t).trial != trial || len(f.entry(t).transfer.CompletedRounds) != 0 {
		t.Fatal("3+3 comparison must remain first round while final native flow is active", health)
	}
	return trial, last
}

func TestScopedFairRoundSettlementUnknownReadAndImmutableCompletedHistory(t *testing.T) {
	f := newScopedFairRoundFixture(t, nil)
	first, flow := f.firstComparison(t)
	firstMetadata := first.Metadata()
	budget := f.budgets[firstMetadata.IdentitySHA256]
	original := cloneScopedTransferState(f.entry(t).transfer)
	if original.ExplorationSchemaVersion != 2 || len(original.Decision.Samples) != 6 || original.Decision.BaselineTrialIdentitySHA256 != "" {
		t.Fatal("fresh cohort lacks exact original immutable 3+3 baseline", original)
	}
	page, err := f.svc.ListRuntimeEnhancementTargetCachePage(t.Context(), RuntimeEnhancementTargetCachePageRequest{
		First: &RuntimeEnhancementTargetCachePageFirst{ProfileID: f.lease.Binding().ProfileID, PageSize: 2},
	}, time.UnixMilli(f.clock.Load()))
	if err != nil || len(page.Read.Entries) != 1 || page.Read.Entries[0].Transfer.Current.Trial == nil {
		t.Fatal("public frozen page lost actual independent first budget", err)
	}
	pageBefore, _ := json.Marshal(page)
	rawBefore := cloneRuntimeEnhancementTargetCacheState(f.svc.stateStore().state.RuntimeScopedTargetCache)
	versionBefore := f.svc.stateStore().versionLocked()
	for i := 0; i < 3; i++ {
		f.learner.Read(f.lease, f.query, f.clock.Load())
		scopedTransferReadForTest(t, f.svc, f.lease, f.clock.Load())
	}
	if f.entry(t).trial != first || !reflect.DeepEqual(original, f.entry(t).transfer) ||
		!reflect.DeepEqual(rawBefore, f.svc.stateStore().state.RuntimeScopedTargetCache) || versionBefore != f.svc.stateStore().versionLocked() {
		t.Fatal("read progressed/refilled/renewed the fair ledger")
	}
	// A real accepted progress event still cannot advance with active=1.
	scopedTransferWindow(t, f.learner, flow, f.clock, 4, time.Second, 512<<10)
	if f.entry(t).trial != first || len(f.entry(t).transfer.CompletedRounds) != 0 {
		t.Fatal("active native trial stream advanced a new allowance")
	}
	budget.active, budget.unknown = 0, true
	scopedTransferWindow(t, f.learner, flow, f.clock, 5, time.Second, 512<<10)
	if f.entry(t).trial != first || len(f.entry(t).transfer.CompletedRounds) != 0 {
		t.Fatal("unknown native budget became exhausted zero")
	}
	budget.unknown = false // Exact original pointer, used=3, active=0, remaining=0.
	scopedTransferWindow(t, f.learner, flow, f.clock, 6, time.Second, 512<<10)
	entry := f.entry(t)
	if entry.trial == nil || entry.trial == first || !entry.trial.Current() || first.Current() || first.Metadata() != firstMetadata ||
		len(entry.transfer.CompletedRounds) != 1 || len(entry.transfer.CompletedRounds[0].Decision.Samples) != 6 {
		t.Fatal("settled exact original round failed bounded new issuance or altered old metadata")
	}
	second := entry.trial
	secondMetadata := second.Metadata()
	f.budget(t, second)
	if secondMetadata.CandidateIdentity == firstMetadata.CandidateIdentity || secondMetadata.CandidateIdentity == f.query.Candidates[0].Identity ||
		secondMetadata.ValidUntilUnixMS != min(secondMetadata.IssuedAtUnixMS+defaultTransferTrialTTLMS, original.ExplorationUntilUnixMS) ||
		entry.transfer.Decision.CreatedUnixMS != original.Decision.CreatedUnixMS || entry.transfer.Decision.ValidUntilUnixMS != original.Decision.ValidUntilUnixMS ||
		entry.transfer.Decision.RelearnAfterUnixMS != original.Decision.RelearnAfterUnixMS ||
		entry.transfer.Decision.BaselineTrialIdentitySHA256 != entry.transfer.CompletedRounds[0].Decision.Trial.IdentitySHA256 {
		t.Fatal("new round renewed aggregate TTL, repeated a candidate or lost incumbent's original trial marker")
	}
	archived := cloneScopedTransferState(entry.transfer).CompletedRounds
	if !flow.Current() {
		t.Fatal("new round revoked the original already-established Core observation")
	}
	scopedTransferWindow(t, f.learner, flow, f.clock, 7, time.Second, 512<<10)
	if !reflect.DeepEqual(archived, f.entry(t).transfer.CompletedRounds) || f.entry(t).trial != second || first.Metadata() != firstMetadata {
		t.Fatal("old established progress rewrote completed history or refilled the active round")
	}
	pageAfter, _ := json.Marshal(page)
	if string(pageAfter) != string(pageBefore) || *page.Read.Entries[0].Transfer.Current.Trial.ActiveConnections != 1 ||
		page.Read.Entries[0].Transfer.Trial.IdentitySHA256 != firstMetadata.IdentitySHA256 {
		t.Fatal("new issuance upgraded an already-captured page or borrowed new budget")
	}
}

func TestScopedFairRoundOriginalExpiryAndRestartCannotRefill(t *testing.T) {
	directory := t.TempDir()
	store, err := newFileStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	f := newScopedFairRoundFixture(t, store)
	first, _ := f.firstComparison(t)
	metadata := first.Metadata()
	before := cloneScopedTransferState(f.entry(t).transfer)
	f.budgets[metadata.IdentitySHA256].active = 0
	f.clock.Store(metadata.ValidUntilUnixMS)
	for i := 0; i < 3; i++ {
		health, _ := f.learner.Read(f.lease, f.query, f.clock.Load())
		if health.Trial != nil || first.Current() || first.Metadata() != metadata || !reflect.DeepEqual(before, f.entry(t).transfer) {
			t.Fatal("reading after the original trial expired refilled a round")
		}
	}
	if err := f.svc.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	raw := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	if err := f.svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	svc := newServiceWithStore(reopened)
	defer svc.Close()
	if !reflect.DeepEqual(raw, reopened.state.RuntimeScopedTargetCache) || len(reopened.enhancementGrantCommitted) != 0 || first.Current() {
		t.Fatal("restart lost original ledger history or revived source/old allowance")
	}
	// Opening storage alone does not prepare a learner. The production raw
	// constructor below is explicitly inert; it cannot reacquire source/consent.
	inert := newRuntimeEnhancementTargetLearningStore(reopened.state.RuntimeScopedTargetCache)
	for _, entry := range inert.view.Load().entries {
		if entry.trial != nil || entry.nativeAuthenticated || entry.transferAuthenticated {
			t.Fatal("serialized ledger restored execution/normal learning authority")
		}
	}
}

func TestScopedFairRoundLegacyHistoryAndOriginalDNSLimit(t *testing.T) {
	f := newScopedFairRoundFixture(t, nil)
	until := f.clock.Load() + 27_000
	f.query.Target.DNSValidUntilUnixMS = until
	second := scopedFairRoundSecondIssued(t, f)
	produced := cloneStateFile(f.svc.stateStore().state)
	entry := produced.RuntimeScopedTargetCache.Entries[0]
	first := entry.Transfer.CompletedRounds[0].Decision.Trial
	if entry.Transfer.ExplorationUntilUnixMS != until || first.ValidUntilUnixMS != until ||
		second.Metadata().ValidUntilUnixMS != until || first.IssuedAtUnixMS >= second.Metadata().IssuedAtUnixMS {
		t.Fatal("successive candidates did not respect the initial DNS limit")
	}
	// This is exactly the historical wire shape. Its two token identities
	// already bind the same original expiry. Loading history cannot issue one.
	entry.Transfer.ExplorationSchemaVersion = 1
	entry.Transfer.ExplorationUntilUnixMS = 0
	if err := validateRuntimeEnhancementTargetCacheState(&produced); err != nil {
		t.Fatal("valid legacy shared-deadline history rejected", err)
	}
	raw := newRuntimeEnhancementTargetLearningStore(produced.RuntimeScopedTargetCache)
	for _, restored := range raw.view.Load().entries {
		if restored.trial != nil || restored.transferAuthenticated || restored.nativeAuthenticated || !reflect.DeepEqual(restored.transfer, entry.Transfer) {
			t.Fatal("legacy load changed the original ledger or restored allocation authority")
		}
	}
	f.query.Target.DNSValidUntilUnixMS = until + 60_000
	f.clock.Store(until)
	health, _ := f.learner.Read(f.lease, f.query, f.clock.Load())
	if health.Trial != nil || second.Current() || f.entry(t).transfer.ExplorationUntilUnixMS != until {
		t.Fatal("later clock or DNS lifetime renewed the original trial")
	}
}

func TestScopedFairRoundConcurrentSettlementIssuesOnce(t *testing.T) {
	f := newScopedFairRoundFixture(t, nil)
	first, flow := f.firstComparison(t)
	metadata := first.Metadata()
	f.budgets[metadata.IdentitySHA256].active = 0
	facts := scopedTransferNextFacts(flow, f.clock, 4, time.Second, 512<<10)
	facts.Kind = "transport_closed"
	facts.Windows[0].Terminal = true
	w := &enhancementLearningTestWitness{lease: f.lease, current: true, facts: facts}
	type result struct {
		count RuntimeEnhancementTargetIngestResult
		err   error
	}
	begin := make(chan struct{})
	results := make(chan result, 2)
	for i := 0; i < cap(results); i++ {
		go func() {
			<-begin
			count, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
			results <- result{count, err}
		}()
	}
	close(begin)
	accepted := 0
	for i := 0; i < cap(results); i++ {
		r := <-results
		if r.err != nil && !errors.Is(r.err, context.DeadlineExceeded) {
			t.Fatal(r.err)
		}
		accepted += r.count.Accepted
	}
	e := f.entry(t)
	if accepted != 1 || !flow.TerminalSettled() || e.trial == nil || e.trial == first || !e.trial.Current() ||
		first.Current() || first.Metadata() != metadata || len(e.transfer.CompletedRounds) != 1 ||
		e.transfer.CompletedRounds[0].OpaqueIdentitySHA256 != metadata.IdentitySHA256 {
		t.Fatal("concurrent terminal delivery lost or duplicated the next round", accepted)
	}
}

func TestScopedFairRoundNineCandidateInputCannotAllocate(t *testing.T) {
	f := newScopedFairRoundFixture(t, nil)
	query := f.query
	for i := len(query.Candidates); i < 9; i++ {
		query.Candidates = append(query.Candidates, routing.ScopedNativeRankCandidate{Identity: "actual-root/bounded-" + string(rune('a'+i)), Direction: "proxy"})
	}
	now := f.clock.Add(1)
	base := query.Candidates[0].Identity
	witness := &scopedTransferTestAdmission{lease: f.lease, live: true, facts: RuntimeEnhancementTargetOutcome{Query: query,
		CandidateIdentity: base, AttemptID: "fair-nine-candidates", Kind: "transport_opened", StartedAtUnixMS: now, ObservedAtUnixMS: now,
		StartedUnixNS: now * 1_000_000, ObservedUnixNS: now * 1_000_000, NativeChain: f.chains[base], AdapterChain: f.chains[base].Metadata().AdapterChain,
		RequestedAddress: "203.0.113.20"}}
	flow, err := f.learner.AdmitEstablishedFlow(witness)
	view := f.learner.private.cache.view.Load()
	if err == nil || flow != nil || view != nil && len(view.entries) != 0 {
		t.Fatal("ninth candidate escaped original eight-branch bound", err)
	}
}

func scopedFairRoundSecondIssued(t *testing.T, f scopedFairRoundFixture) *RuntimeEnhancementTransferTrial {
	t.Helper()
	first, flow := f.firstComparison(t)
	f.budgets[first.Metadata().IdentitySHA256].active = 0
	scopedTransferWindow(t, f.learner, flow, f.clock, 4, time.Second, 512<<10)
	entry := f.entry(t)
	if entry.trial == nil || entry.trial == first || !entry.trial.Current() || len(entry.transfer.CompletedRounds) != 1 {
		t.Fatal("actual settled source did not produce the second round")
	}
	return entry.trial
}

func TestScopedFairRoundCopiedPersistedLedgerCorruptionIsRejected(t *testing.T) {
	f := newScopedFairRoundFixture(t, nil)
	second := scopedFairRoundSecondIssued(t, f)
	produced := cloneStateFile(f.svc.stateStore().state)
	if len(produced.RuntimeScopedTargetCache.Entries) != 1 || validateRuntimeEnhancementTargetCacheState(&produced) != nil ||
		produced.RuntimeScopedTargetCache.Entries[0].Transfer.OpaqueIdentitySHA256 != second.Metadata().IdentitySHA256 {
		t.Fatal("positive source is not the actual valid persisted second round")
	}
	for _, scenario := range []struct {
		name    string
		corrupt func(*runtimeScopedTransferState)
	}{
		{"duplicate_candidate", func(v *runtimeScopedTransferState) {
			v.Decision.Trial.Candidate = v.CompletedRounds[0].Decision.Trial.Candidate
		}},
		{"extend_issued_trial", func(v *runtimeScopedTransferState) { v.Decision.Trial.ValidUntilUnixMS++ }},
		{"exploration_outlives_decision", func(v *runtimeScopedTransferState) { v.ExplorationUntilUnixMS = v.Decision.ValidUntilUnixMS + 1 }},
		{"trial_outlives_exploration", func(v *runtimeScopedTransferState) { v.ExplorationUntilUnixMS = v.Decision.Trial.ValidUntilUnixMS - 1 }},
		{"legacy_trial_past_original_deadline", func(v *runtimeScopedTransferState) {
			v.ExplorationSchemaVersion = 1
			v.ExplorationUntilUnixMS = 0
		}},
		{"wrong_incumbent_trial_marker", func(v *runtimeScopedTransferState) {
			v.Decision.BaselineTrialIdentitySHA256 = "sha256:" + strings.Repeat("f", 64)
		}},
		{"copied_baseline_bytes_changed", func(v *runtimeScopedTransferState) {
			for i := range v.Decision.Samples {
				if v.Decision.Samples[i].Path == *v.Decision.Baseline {
					v.Decision.Samples[i].DownloadBytes++
					return
				}
			}
			t.Fatal("actual issued round has no copied incumbent sample")
		}},
		{"unknown_exploration_schema", func(v *runtimeScopedTransferState) { v.ExplorationSchemaVersion = 3 }},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			copy := cloneStateFile(produced)
			scenario.corrupt(copy.RuntimeScopedTargetCache.Entries[0].Transfer)
			if validateRuntimeEnhancementTargetCacheState(&copy) == nil {
				t.Fatal("copied persisted ledger corruption was accepted")
			}
			if !reflect.DeepEqual(produced.RuntimeScopedTargetCache, f.svc.stateStore().state.RuntimeScopedTargetCache) ||
				f.entry(t).trial != second || !second.Current() {
				t.Fatal("negative detached input altered original bytes or executable custody")
			}
		})
	}
}

func TestScopedFairRoundSQLiteIssuanceFailureKeepsExactTerminalRetryable(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := newScopedFairRoundFixture(t, store)
	first, flow := f.firstComparison(t)
	metadata := first.Metadata()
	budget := f.budgets[metadata.IdentitySHA256]
	budget.active = 0
	facts := scopedTransferNextFacts(flow, f.clock, 4, time.Second, 512<<10)
	facts.Kind = "transport_closed"
	facts.Windows[0].Terminal = true
	witness := &enhancementLearningTestWitness{lease: f.lease, current: true, facts: facts}
	rawBefore := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	ledgerBefore := cloneScopedTransferState(f.entry(t).transfer)
	progressBefore := flow.private.stream.Progress
	versionBefore := store.versionLocked()
	db := store.coreState.history.db
	if _, err := db.Exec("CREATE TRIGGER fail_fair_round_issuance BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT,'controlled fair round issuance failure'); END"); err != nil {
		t.Fatal(err)
	}
	result, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	if err == nil || result.Accepted != 0 || !reflect.DeepEqual(rawBefore, store.state.RuntimeScopedTargetCache) ||
		!reflect.DeepEqual(ledgerBefore, f.entry(t).transfer) || !reflect.DeepEqual(progressBefore, flow.private.stream.Progress) ||
		f.entry(t).trial != first || first.Metadata() != metadata || flow.TerminalSettled() || versionBefore != store.versionLocked() ||
		budget.used != 3 || budget.active != 0 || budget.remaining != 0 {
		t.Fatal("failed SQLite issuance published/refilled a round, advanced terminal cursor or changed original metadata", result, err)
	}
	if _, err := db.Exec("DROP TRIGGER fail_fair_round_issuance"); err != nil {
		t.Fatal(err)
	}
	// Repairing the DB and reading do not replay an observation or issue credit.
	for i := 0; i < 2; i++ {
		f.learner.Read(f.lease, f.query, f.clock.Load())
		scopedTransferReadForTest(t, f.svc, f.lease, f.clock.Load())
	}
	if f.entry(t).trial != first || !reflect.DeepEqual(rawBefore, store.state.RuntimeScopedTargetCache) ||
		!reflect.DeepEqual(ledgerBefore, f.entry(t).transfer) || flow.TerminalSettled() {
		t.Fatal("pure read repaired failed issuance or acknowledged the failed terminal")
	}
	// Retry precisely the same private source pointer/facts/time/bytes. No new
	// business flow, attempt, candidate override, clock renewal or source capture.
	result, err = f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	entry := f.entry(t)
	if err != nil || result.Accepted != 1 || result.Ignored != 0 || entry.trial == nil || entry.trial == first ||
		len(entry.transfer.CompletedRounds) != 1 || !flow.TerminalSettled() || first.Metadata() != metadata ||
		entry.trial.Metadata().ValidUntilUnixMS != min(entry.trial.Metadata().IssuedAtUnixMS+defaultTransferTrialTTLMS, ledgerBefore.ExplorationUntilUnixMS) || budget.used != 3 || budget.remaining != 0 {
		t.Fatal("same accepted source terminal could not commit new round without refilling old allowance", result, err)
	}
}

func TestScopedFairRoundSourcePermissionAndBudgetMismatchCannotAdvance(t *testing.T) {
	for _, scenario := range []string{"source_false", "permission_revoked", "budget_wrong_identity", "budget_not_drained", "budget_retired"} {
		t.Run(scenario, func(t *testing.T) {
			f := newScopedFairRoundFixture(t, nil)
			first, flow := f.firstComparison(t)
			metadata := first.Metadata()
			budget := f.budgets[metadata.IdentitySHA256]
			budget.active = 0
			baseRead := f.reader.read
			switch scenario {
			case "source_false", "budget_wrong_identity":
				f.reader.read = func(ctx context.Context, request RuntimeEnhancementTargetTransferCurrentRequest) (RuntimeEnhancementTargetTransferCurrentObservation, error) {
					result, err := baseRead(ctx, request)
					if scenario == "source_false" {
						no := false
						result.SourceCurrent = &no
					} else if result.Trial != nil {
						result.Trial.IdentitySHA256 = "sha256:" + strings.Repeat("f", 64)
					}
					return result, err
				}
			case "budget_not_drained":
				budget.used, budget.remaining = 2, 1
			case "budget_retired":
				budget.retired = true
			case "permission_revoked":
				grants, err := f.svc.ReadEnhancementGrants(t.Context(), f.lease.Binding().ProfileID)
				if err != nil || len(grants.Slots) != 1 || grants.Slots[0].Record == nil {
					t.Fatal("public current grant read", err)
				}
				record := grants.Slots[0].Record
				request := mutationRequestForTest(t, time.Now(), 968901, CoreMutationRevokeEnhancementGrant, revokeEnhancementGrantMutationPayload{
					ProfileID: grants.ProfileID, RecordID: record.ID, ExpectedRecordRevision: record.Revision, ExpectedRecordSHA256: record.IdentitySHA256,
					ExpectedCollectionRevision: grants.CollectionRevision, ExpectedSlotRevision: f.lease.Binding().SlotRevision,
				})
				outcome, err := f.svc.ExecuteCoreMutation(t.Context(), request)
				if err != nil || outcome.State != MutationStateCommitted || f.lease.Current() {
					t.Fatal("independent public revoke did not remove source permission", outcome, err)
				}
			}
			ledgerBefore := cloneScopedTransferState(f.entry(t).transfer)
			facts := scopedTransferNextFacts(flow, f.clock, 4, time.Second, 512<<10)
			result, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: f.lease, current: true, facts: facts}})
			if err != nil {
				t.Fatal("bounded exact observation processing", result, err)
			}
			entry := f.entry(t)
			if entry.trial != first || len(entry.transfer.CompletedRounds) != 0 || first.Metadata() != metadata ||
				entry.transfer.Decision.CreatedUnixMS != ledgerBefore.Decision.CreatedUnixMS || entry.transfer.Decision.ValidUntilUnixMS != ledgerBefore.Decision.ValidUntilUnixMS ||
				entry.transfer.Decision.BaselineTrialIdentitySHA256 != ledgerBefore.Decision.BaselineTrialIdentitySHA256 {
				t.Fatal("invalid source/permission/native budget progressed a new round or renewed original ledger", result)
			}
			if scenario == "permission_revoked" && (result.Accepted != 0 || first.Current()) {
				t.Fatal("revoked source accepted new evidence or restored the old trial", result)
			}
		})
	}
}

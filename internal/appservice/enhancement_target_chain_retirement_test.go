package appservice

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// These controls use normal public Preview/Confirm/collection and authentic
// Core flow constructors with a trusted Native-port mock. Only real Native
// socket tests can prove the original strong refs and actual auto algorithm.
type scopedChainTestCustody struct {
	metadata RuntimeEnhancementTargetNativeChainMetadata
	current  atomic.Bool
}

func (c *scopedChainTestCustody) NativeCurrent() bool { return c != nil && c.current.Load() }
func (c *scopedChainTestCustody) Metadata() RuntimeEnhancementTargetNativeChainMetadata {
	return cloneScopedNativeChainMetadata(c.metadata)
}
func (*scopedChainTestCustody) MarshalJSON() ([]byte, error) {
	return nil, ErrRuntimeEnhancementTargetLearning
}
func (*scopedChainTestCustody) UnmarshalJSON([]byte) error {
	return ErrRuntimeEnhancementTargetLearning
}

type scopedChainTestRetirementWitness struct {
	lease     *RuntimeEnhancementExecutionLease
	facts     RuntimeEnhancementTargetChainRetirement
	original  RuntimeEnhancementTargetNativeChainCustody
	current   atomic.Bool
	calls     atomic.Int64
	onCurrent func(int64)
}

func (w *scopedChainTestRetirementWitness) Current() bool {
	if w == nil {
		return false
	}
	n := w.calls.Add(1)
	if w.onCurrent != nil {
		w.onCurrent(n)
	}
	return w.current.Load()
}
func (w *scopedChainTestRetirementWitness) Lease() *RuntimeEnhancementExecutionLease { return w.lease }
func (w *scopedChainTestRetirementWitness) OriginalChainCustody() RuntimeEnhancementTargetNativeChainCustody {
	return w.original
}
func (w *scopedChainTestRetirementWitness) Facts() RuntimeEnhancementTargetChainRetirement {
	f := w.facts
	f.ObservedChain, f.ObservedGenerations = slices.Clone(f.ObservedChain), slices.Clone(f.ObservedGenerations)
	return f
}

func scopedChainCustodyForTest(candidate string, generation uint64) *scopedChainTestCustody {
	c := &scopedChainTestCustody{metadata: RuntimeEnhancementTargetNativeChainMetadata{AdapterChain: []string{candidate, "AUTO"},
		Generations: []RuntimeEnhancementNativeChainGeneration{{ObjectIdentity: "retained-root-object", ChildIdentity: "retained-child-" + candidate, Generation: generation},
			{ObjectIdentity: "retained-nested-object", ChildIdentity: "retained-nested-child", Generation: 4}}}}
	c.current.Store(true)
	return c
}
func scopedChainOpenedForTest(t *testing.T, l *RuntimeEnhancementTargetLearner, lease *RuntimeEnhancementExecutionLease, q RuntimeEnhancementTargetQuery,
	clock *atomic.Int64, id, candidate string, trial *RuntimeEnhancementTransferTrial, chain *scopedChainTestCustody) *RuntimeEnhancementTargetFlow {
	t.Helper()
	now := clock.Add(10)
	q.OriginalCandidateIdentity = q.Candidates[0].Identity
	w := &scopedTransferTestAdmission{lease: lease, live: true, facts: RuntimeEnhancementTargetOutcome{Query: q, CandidateIdentity: candidate,
		AttemptID: id, Kind: "transport_opened", StartedAtUnixMS: now - 5, ObservedAtUnixMS: now,
		StartedUnixNS: now * 1_000_000, ObservedUnixNS: now * 1_000_000, AdapterChain: chain.Metadata().AdapterChain,
		RequestedAddress: "203.0.113.20", Trial: trial, NativeChain: chain}}
	f, err := l.AdmitEstablishedFlow(w)
	if err != nil {
		t.Fatal("normal authenticated original native chain could not enter flow", err)
	}
	return f
}
func scopedChainThreeForTest(t *testing.T, l *RuntimeEnhancementTargetLearner, lease *RuntimeEnhancementExecutionLease, q RuntimeEnhancementTargetQuery,
	clock *atomic.Int64, id, candidate string, trial *RuntimeEnhancementTransferTrial, chain *scopedChainTestCustody, down int64) []*RuntimeEnhancementTargetFlow {
	t.Helper()
	var flows []*RuntimeEnhancementTargetFlow
	for i := 0; i < 3; i++ {
		f := scopedChainOpenedForTest(t, l, lease, q, clock, id+string(rune('a'+i)), candidate, trial, chain)
		for seq := int64(1); seq <= 3; seq++ {
			scopedTransferWindow(t, l, f, clock, seq, time.Second, down)
		}
		flows = append(flows, f)
	}
	return flows
}
func scopedChainRetirementForTest(lease *RuntimeEnhancementExecutionLease, guard *RuntimeEnhancementTransferChainGuard, candidate, id string, observedAt int64) *scopedChainTestRetirementWitness {
	original := guard.NativeChain(candidate)
	metadata := original.Metadata()
	// Same displayed child and chain with an advanced nested generation is a
	// genuine ABA control at the trusted source port, not a fake target failure.
	metadata.Generations[1].Generation += 2
	w := &scopedChainTestRetirementWitness{lease: lease, original: original,
		facts: RuntimeEnhancementTargetChainRetirement{Guard: guard, CandidateIdentity: candidate, AttemptID: id, Kind: "unwrap",
			ObservedAtUnixMS: observedAt, ObservedChain: metadata.AdapterChain, ObservedGenerations: metadata.Generations}}
	w.current.Store(true)
	return w
}

func TestScopedChainRetirementExactTargetDurableACKAndEstablishedBodyCustody(t *testing.T) {
	svc, l, lease, q, _, clock := enhancementLearningFixture(t)
	baseline, candidate := q.Candidates[0].Identity, q.Candidates[1].Identity
	baseChain, candidateChain := scopedChainCustodyForTest(baseline, 1), scopedChainCustodyForTest(candidate, 1)
	active := scopedChainOpenedForTest(t, l, lease, q, clock, "native-active-original-body", baseline, nil, baseChain)
	scopedChainThreeForTest(t, l, lease, q, clock, "native-chain-baseline", baseline, nil, baseChain, 64<<10)
	h, ok := l.Read(lease, q, clock.Load())
	if !ok || h.Trial == nil || h.ChainGuard == nil || h.ChainGuard.NativeChain(baseline) != baseChain {
		t.Fatal("qualified actual original chain lost opaque narrowing custody", h)
	}
	trial, originalTrial := h.Trial, h.Trial.Metadata()
	scopedChainThreeForTest(t, l, lease, q, clock, "native-chain-candidate", candidate, trial, candidateChain, 512<<10)
	h, ok = l.Read(lease, q, clock.Load())
	if !ok || h.TransferComparison == nil || h.ChainGuard == nil || h.ComparisonIdentitySHA256 == "" {
		t.Fatal("normal positive comparison absent", h)
	}
	guard := h.ChainGuard
	metadata := guard.Metadata()
	metadata.Paths[0].NativeChain.Generations[0].Generation = 999
	if guard.Metadata().Paths[0].NativeChain.Generations[0].Generation == 999 {
		t.Fatal("caller aliases original generation proof")
	}
	if _, err := json.Marshal(guard); err == nil || (&RuntimeEnhancementTransferChainGuard{}).NativeChain(candidate) != nil {
		t.Fatal("guard reconstructed/serialized")
	}
	beforeVersion, beforeRaw := svc.stateStore().versionLocked(), cloneRuntimeEnhancementTargetCacheState(svc.stateStore().state.RuntimeScopedTargetCache)
	for i := 0; i < 5; i++ {
		clock.Add(1)
		if _, ok := l.Read(lease, q, clock.Load()); !ok {
			t.Fatal("normal reread lost qualification")
		}
	}
	if beforeVersion != svc.stateStore().versionLocked() || !reflect.DeepEqual(beforeRaw, svc.stateStore().state.RuntimeScopedTargetCache) || trial.Metadata() != originalTrial {
		t.Fatal("guard reads wrote/renewed quota or original TTL")
	}
	other := q
	other.Target.Identity.Port = 8443
	scopedTransferThree(t, l, lease, other, clock, "independent-target", baseline, nil, 64<<10)
	otherKey, _ := l.private.key(lease, other, clock.Load())
	otherBefore := l.private.cache.view.Load().entries[otherKey]
	w := scopedChainRetirementForTest(lease, guard, candidate, "actual-generation-aba", clock.Add(1))
	candidateChain.current.Store(false)
	result, err := l.RetireTransferChains(context.Background(), []RuntimeEnhancementTargetChainRetirementWitness{w})
	if err != nil || result.Accepted != 1 || len(result.Settled) != 1 || !result.Settled[0] || trial.Current() {
		t.Fatal("real withdrawal did not durably ACK original trial", result, err)
	}
	key, _ := l.private.key(lease, q, clock.Load())
	entry := l.private.cache.view.Load().entries[key]
	if len(entry.transfer.ChainRetirements) != 1 || !reflect.DeepEqual(otherBefore, l.private.cache.view.Load().entries[otherKey]) || trial.Metadata() != originalTrial ||
		entry.transfer.Decision.ValidUntilUnixMS != guard.Metadata().ValidUntilUnixMS {
		t.Fatal("withdrawal widened target/renewed original limits")
	}
	after, ok := l.Read(lease, q, clock.Load())
	if ok && (after.TransferComparison != nil || after.Trial != nil || after.TransferTrialPreference != nil || slices.ContainsFunc(after.Health, func(h routing.ScopedNativeRankHealth) bool { return h.Identity == candidate })) {
		t.Fatal("withdrawn chain republished old advantage", after)
	}
	read, err := svc.ReadRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, Target: &q.Target.Identity, NowUnixMS: clock.Load()})
	if err != nil || len(read.Entries) != 1 || read.Entries[0].Transfer.State != "incomparable" || read.Entries[0].Transfer.Withdrawal.ReasonCode != "actual_path_changed" ||
		read.Entries[0].Transfer.Withdrawal.AttemptID != w.facts.AttemptID || read.Entries[0].Transfer.ComparisonIdentitySHA256 != "" {
		t.Fatal("durable exact withdrawal is not projected", read, err)
	}
	if !active.Current() {
		t.Fatal("chain retirement closed/retired established original body")
	}
	// This window belongs to the original long-lived connection. Its wall and
	// monotonic interval spans the intervening flows rather than rewinding time.
	scopedTransferWindow(t, l, active, clock, 1, time.Duration(clock.Load()-active.private.facts.ObservedAtUnixMS+1000)*time.Millisecond, 1024)
	if !active.Current() || active.TerminalSettled() || trial.Current() {
		t.Fatal("ordinary progress closed body or restored trial credit")
	}
	version := svc.stateStore().versionLocked()
	duplicate, err := l.RetireTransferChains(context.Background(), []RuntimeEnhancementTargetChainRetirementWitness{w})
	if err != nil || !duplicate.Settled[0] || version != svc.stateStore().versionLocked() {
		t.Fatal("exact retry rewrote facts or lost durable ACK", duplicate, err)
	}
}

func TestScopedChainRetirementSQLiteFailureKeepsOriginalFactAndRAMDenialForRetry(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, l, lease, q, _, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	baseline := q.Candidates[0].Identity
	chain := scopedChainCustodyForTest(baseline, 3)
	scopedChainThreeForTest(t, l, lease, q, clock, "sqlite-chain-baseline", baseline, nil, chain, 64<<10)
	h, ok := l.Read(lease, q, clock.Load())
	if !ok || h.Trial == nil || h.ChainGuard == nil {
		t.Fatal("positive real trial/custody missing")
	}
	w := scopedChainRetirementForTest(lease, h.ChainGuard, baseline, "pending-actual-chain-change", clock.Add(1))
	before, trial := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache), h.Trial.Metadata()
	db := store.runtimeHistory.(*sqliteRuntimeHistoryStore).db
	if _, err := db.Exec("CREATE TRIGGER fail_scoped_chain BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT,'chain withdrawal failed'); END"); err != nil {
		t.Fatal(err)
	}
	result, err := l.RetireTransferChains(context.Background(), []RuntimeEnhancementTargetChainRetirementWitness{w})
	if err == nil || result.Accepted != 0 || result.Settled[0] || h.Trial.Current() || !reflect.DeepEqual(before, store.state.RuntimeScopedTargetCache) {
		t.Fatal("SQL failure discarded fact or retained executable old allowance", result, err)
	}
	if failed, ok := l.Read(lease, q, clock.Load()); ok && (failed.TransferComparison != nil || failed.TransferCollectionPreference != nil || failed.Trial != nil || len(failed.Health) != 0) {
		t.Fatal("rollback republished old path qualification", failed)
	}
	if _, err := db.Exec("DROP TRIGGER fail_scoped_chain"); err != nil {
		t.Fatal(err)
	}
	result, err = l.RetireTransferChains(context.Background(), []RuntimeEnhancementTargetChainRetirementWitness{w})
	if err != nil || result.Accepted != 1 || !result.Settled[0] || h.Trial.Current() || h.Trial.Metadata() != trial {
		t.Fatal("original queued fact could not settle without new credit", result, err)
	}
	if err := validateRuntimeEnhancementTargetCacheState(&store.state); err != nil {
		t.Fatal("new raw history invalid", err)
	}
	loaded := newRuntimeEnhancementTargetLearningStore(store.state.RuntimeScopedTargetCache)
	for _, entry := range loaded.view.Load().entries {
		if entry.nativeAuthenticated || entry.transferAuthenticated || entry.trial != nil || entry.chainFence != nil || len(entry.chainCaptures) != 0 || len(entry.transfer.ChainRetirements) != 1 {
			t.Fatal("raw reload minted source/chain/credit")
		}
	}
}

func TestScopedChainRetirementWrongCustodyGenerationSourceAndMixedACKFailClosed(t *testing.T) {
	svc, l, lease, q, reader, clock := enhancementLearningFixture(t)
	baseline := q.Candidates[0].Identity
	chain := scopedChainCustodyForTest(baseline, 7)
	scopedChainThreeForTest(t, l, lease, q, clock, "negative-chain-baseline", baseline, nil, chain, 64<<10)
	h, _ := l.Read(lease, q, clock.Load())
	guard := h.ChainGuard
	before := cloneRuntimeEnhancementTargetCacheState(svc.stateStore().state.RuntimeScopedTargetCache)
	tests := []struct {
		name   string
		mutate func(*scopedChainTestRetirementWitness)
	}{
		{"literal_guard", func(w *scopedChainTestRetirementWitness) { w.facts.Guard = &RuntimeEnhancementTransferChainGuard{} }},
		{"foreign_private_custody", func(w *scopedChainTestRetirementWitness) { w.original = scopedChainCustodyForTest(baseline, 7) }},
		{"no_generation_change", func(w *scopedChainTestRetirementWitness) { w.facts.ObservedGenerations = chain.Metadata().Generations }},
		{"generation_regression", func(w *scopedChainTestRetirementWitness) { w.facts.ObservedGenerations[0].Generation = 6 }},
		{"child_changed_without_generation", func(w *scopedChainTestRetirementWitness) {
			w.facts.ObservedGenerations[0].ChildIdentity = "new-child-with-old-generation"
		}},
		{"different_candidate", func(w *scopedChainTestRetirementWitness) { w.facts.CandidateIdentity = q.Candidates[1].Identity }},
		{"future_time", func(w *scopedChainTestRetirementWitness) { w.facts.ObservedAtUnixMS = clock.Load() + 1 }},
		{"native_source_unknown", func(w *scopedChainTestRetirementWitness) { w.current.Store(false) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := scopedChainRetirementForTest(lease, guard, baseline, tc.name, clock.Load())
			tc.mutate(w)
			result, err := l.RetireTransferChains(context.Background(), []RuntimeEnhancementTargetChainRetirementWitness{w})
			if err != nil || result.Accepted != 0 || result.Ignored != 1 || result.Settled[0] || !h.Trial.Current() || !reflect.DeepEqual(before, svc.stateStore().state.RuntimeScopedTargetCache) {
				t.Fatal("non-authentic restriction became raw ACK/denied healthy credit", result, err)
			}
		})
	}
	reader.sourceErr = context.DeadlineExceeded
	busy := scopedChainRetirementForTest(lease, guard, baseline, "pure-source-busy", clock.Load())
	if result, err := l.RetireTransferChains(context.Background(), []RuntimeEnhancementTargetChainRetirementWitness{busy}); err != nil || result.Settled[0] || !reflect.DeepEqual(before, svc.stateStore().state.RuntimeScopedTargetCache) {
		t.Fatal("source busy became target withdrawal", result, err)
	}
	reader.sourceErr = nil
	if !h.Trial.Current() {
		t.Fatal("contention permanently retired otherwise valid source")
	}
	bad, good := scopedChainRetirementForTest(lease, guard, baseline, "wrong-custody", clock.Load()), scopedChainRetirementForTest(lease, guard, baseline, "genuine-row", clock.Load())
	bad.original = scopedChainCustodyForTest(baseline, 7)
	result, err := l.RetireTransferChains(context.Background(), []RuntimeEnhancementTargetChainRetirementWitness{bad, good})
	if err != nil || result.Accepted != 1 || result.Ignored != 1 || result.Settled[0] || !result.Settled[1] {
		t.Fatal("mixed accepted count ACKed wrong row", result, err)
	}
}

func TestScopedChainRetirementFinalSourceLossIsDurableHistoryWithoutACKOrABARecovery(t *testing.T) {
	svc, l, lease, q, reader, clock := enhancementLearningFixture(t)
	baseline := q.Candidates[0].Identity
	chain := scopedChainCustodyForTest(baseline, 2)
	scopedChainThreeForTest(t, l, lease, q, clock, "final-source-baseline", baseline, nil, chain, 64<<10)
	h, _ := l.Read(lease, q, clock.Load())
	w := scopedChainRetirementForTest(lease, h.ChainGuard, baseline, "final-actual-native-change", clock.Add(1))
	w.onCurrent = func(n int64) {
		if n == 4 {
			reader.sourceErr = ErrRuntimeCatalogSource
		}
	}
	result, err := l.RetireTransferChains(context.Background(), []RuntimeEnhancementTargetChainRetirementWitness{w})
	if err != nil || result.Settled[0] || h.Trial.Current() {
		t.Fatal("final source loss ACKed/restored execution", result, err)
	}
	key, _ := l.private.key(lease, q, clock.Load())
	if len(l.private.cache.view.Load().entries[key].transfer.ChainRetirements) != 1 || len(svc.stateStore().state.RuntimeScopedTargetCache.Entries[0].Transfer.ChainRetirements) != 1 {
		t.Fatal("durable withdrawal lost on final source failure")
	}
	reader.sourceErr, w.onCurrent = nil, nil
	result, err = l.RetireTransferChains(context.Background(), []RuntimeEnhancementTargetChainRetirementWitness{w})
	if err != nil || result.Settled[0] || lease.ObservationCurrent() || h.Trial.Current() {
		t.Fatal("source ABA revived original custody/ACK", result, err)
	}
}

func TestScopedChainGenerationABAInFreshOrdinaryQualifiedStreamRetiresOriginalCohort(t *testing.T) {
	_, l, lease, q, _, clock := enhancementLearningFixture(t)
	baseline := q.Candidates[0].Identity
	original := scopedChainCustodyForTest(baseline, 1)
	scopedChainThreeForTest(t, l, lease, q, clock, "before-ordinary-aba", baseline, nil, original, 64<<10)
	h, _ := l.Read(lease, q, clock.Load())
	if h.ChainGuard == nil || h.Trial == nil {
		t.Fatal("original qualified chain not available")
	}
	newChain := scopedChainCustodyForTest(baseline, 3)
	original.current.Store(false)
	f := scopedChainOpenedForTest(t, l, lease, q, clock, "genuine-new-generation-same-chain", baseline, nil, newChain)
	for seq := int64(1); seq <= 3; seq++ {
		scopedTransferWindow(t, l, f, clock, seq, time.Second, 64<<10)
	}
	entry := l.private.cache.view.Load().entries[f.private.key]
	if len(entry.transfer.ChainRetirements) != 1 || h.Trial.Current() || entry.transfer.ChainRetirements[0].OriginalGenerations[0].Generation != 1 ||
		entry.transfer.ChainRetirements[0].ObservedGenerations[0].Generation != 3 || !slices.Equal(entry.transfer.ChainRetirements[0].OriginalChain, entry.transfer.ChainRetirements[0].ObservedChain) {
		t.Fatal("ordinary ABA hid actual changed source generation", entry.transfer)
	}
	if after, ok := l.Read(lease, q, clock.Load()); ok && (after.Trial != nil || after.TransferTrialPreference != nil || after.TransferComparison != nil) {
		t.Fatal("new ordinary samples replenished old trial", after)
	}
}

func TestScopedChainNamesWithoutPrivateGenerationCustodyCannotCreateNarrowingGuard(t *testing.T) {
	_, l, lease, q, _, clock := enhancementLearningFixture(t)
	scopedTransferThree(t, l, lease, q, clock, "names-only-baseline", q.Candidates[0].Identity, nil, 64<<10)
	h, _ := l.Read(lease, q, clock.Load())
	if h.Trial == nil || h.ChainGuard != nil {
		t.Fatal("display names minted private native-chain custody", h)
	}
	if _, err := json.Marshal(&RuntimeEnhancementTransferChainGuard{}); err == nil {
		t.Fatal("literal guard serialized")
	}
}

func TestScopedChainInstalledUncertainOriginalReceiptSettlesOnlyAfterRepairWithoutCustody(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, l, lease, q, _, clock := enhancementLearningFixtureWithStore(t, store)
	history := store.runtimeHistory.(*sqliteRuntimeHistoryStore)
	originalPath := history.path
	t.Cleanup(func() { history.path = originalPath; _ = svc.Close() })
	baseline := q.Candidates[0].Identity
	chain := scopedChainCustodyForTest(baseline, 1)
	scopedChainThreeForTest(t, l, lease, q, clock, "uncertain-chain-baseline", baseline, nil, chain, 64<<10)
	h, _ := l.Read(lease, q, clock.Load())
	w := scopedChainRetirementForTest(lease, h.ChainGuard, baseline, "original-installed-withdrawal", clock.Add(1))
	w.onCurrent = func(n int64) {
		if n == 3 {
			history.path = filepath.Join(t.TempDir(), "absent-chain-post-commit-stat")
		}
	}
	result, err := l.RetireTransferChains(context.Background(), []RuntimeEnhancementTargetChainRetirementWitness{w})
	history.path, w.onCurrent = originalPath, nil
	if err == nil || !persistenceWasInstalled(err) || !store.durabilityUncertain || result.Settled[0] {
		t.Fatal("actual installed-uncertain commit not exercised", result, err)
	}
	for _, entry := range l.private.cache.view.Load().entries {
		if entry.nativeAuthenticated || entry.transferAuthenticated || entry.trial != nil || entry.chainFence != nil || len(entry.chainCaptures) != 0 || len(entry.transfer.ChainRetirements) != 1 {
			t.Fatal("uncertain installed receipt kept execution custody")
		}
	}
	// Repair the actual journal before any execution/source check consumes the
	// uncertain source. This proves a raw ACK, not permission recovery.
	if err := svc.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	version, raw := store.versionLocked(), cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	result, err = l.RetireTransferChains(context.Background(), []RuntimeEnhancementTargetChainRetirementWitness{w})
	if err != nil || !result.Settled[0] || h.Trial.Current() || version != store.versionLocked() || !reflect.DeepEqual(raw, store.state.RuntimeScopedTargetCache) {
		t.Fatal("exact durable receipt either lost ACK or revived/reissued credit", result, err)
	}
	for _, entry := range l.private.cache.view.Load().entries {
		if entry.nativeAuthenticated || entry.transferAuthenticated || entry.trial != nil || entry.chainFence != nil || len(entry.chainCaptures) != 0 {
			t.Fatal("raw ACK reconstructed private provenance")
		}
	}
	if _, ok := l.Read(lease, q, clock.Load()); ok {
		t.Fatal("durability repair/ACK warmed old advantage")
	}
}

func TestScopedChainFinalChangedRowCannotACKOriginalDurableFact(t *testing.T) {
	svc, l, lease, q, _, clock := enhancementLearningFixture(t)
	baseline := q.Candidates[0].Identity
	chain := scopedChainCustodyForTest(baseline, 1)
	scopedChainThreeForTest(t, l, lease, q, clock, "immutable-row-baseline", baseline, nil, chain, 64<<10)
	h, _ := l.Read(lease, q, clock.Load())
	w := scopedChainRetirementForTest(lease, h.ChainGuard, baseline, "original-durable-row", clock.Add(1))
	w.onCurrent = func(n int64) {
		if n == 4 {
			w.facts.AttemptID = "different-row-after-commit"
		}
	}
	result, err := l.RetireTransferChains(context.Background(), []RuntimeEnhancementTargetChainRetirementWitness{w})
	if err != nil || result.Settled[0] || h.Trial.Current() {
		t.Fatal("mutated final row ACKed another original fact", result, err)
	}
	raw := svc.stateStore().state.RuntimeScopedTargetCache.Entries[0].Transfer.ChainRetirements
	if len(raw) != 1 || raw[0].AttemptID != "original-durable-row" {
		t.Fatal("source row aliases durable history", raw)
	}
}

func TestScopedChainCurrentReadRejectsStaleGenerationAllowanceAndKeepsActualRetiredBudget(t *testing.T) {
	svc, _, oldLease, q, base, clock := enhancementLearningFixture(t)
	reader := &scopedTransferCurrentTestReader{enhancementExecutionTestReader: base, clock: clock.Load}
	config := runtimeConfigForMutationTest(t, svc, oldLease.Binding().ProfileID)
	pub := base.runtimeCatalogTestReader.capture.Publication
	if _, err := svc.AdmitRuntimeRouteCatalog(context.Background(), RuntimeCatalogAdmissionRequest{ProfileID: config.ProfileID, ExpectedStateVersion: config.StateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: pub.OwnerEpoch, ExpectedArtifactSHA256: pub.ArtifactSHA256, NowUnixMS: clock.Load()}, reader); err != nil {
		t.Fatal(err)
	}
	collection := enhancementCollectionPrepare(t, svc, config.ProfileID, func() time.Time { return time.UnixMilli(clock.Load()) })
	l, err := svc.PrepareRuntimeEnhancementTargetLearning(context.Background(), collection)
	if err != nil {
		t.Fatal(err)
	}
	lease, baseline := collection.Leases()[0], q.Candidates[0].Identity
	chain := scopedChainCustodyForTest(baseline, 1)
	scopedChainThreeForTest(t, l, lease, q, clock, "readonly-chain-baseline", baseline, nil, chain, 64<<10)
	h, _ := l.Read(lease, q, clock.Load())
	yes, retired, used, active, remaining := true, false, uint32(0), uint32(0), uint32(3)
	reader.read = func(_ context.Context, request RuntimeEnhancementTargetTransferCurrentRequest) (RuntimeEnhancementTargetTransferCurrentObservation, error) {
		if request.Trial != h.Trial {
			t.Fatal("readonly native port did not keep original private trial")
		}
		return RuntimeEnhancementTargetTransferCurrentObservation{SourceCurrent: &yes, ObservedAtUnixMS: clock.Load(), Trial: &RuntimeEnhancementTrialBudgetObservation{
			IdentitySHA256: request.TrialIdentitySHA256, ObservedAtUnixMS: clock.Load(), UsedConnections: &used, ActiveConnections: &active, RemainingConnections: &remaining, Retired: &retired},
			SampleChains: scopedPageTrustedTestObservations(request.SampleChains)}, nil
	}
	raw, version, coreClock, trial := cloneRuntimeEnhancementTargetCacheState(svc.stateStore().state.RuntimeScopedTargetCache), svc.stateStore().versionLocked(), svc.stateStore().enhancementRuntimeClockUnixMS, h.Trial.Metadata()
	before := scopedTransferReadForTest(t, svc, lease, clock.Load())
	if before.Transfer.Current.ReceiptCustodyCurrent == nil || !*before.Transfer.Current.ReceiptCustodyCurrent || before.Transfer.Current.Trial == nil || *before.Transfer.Current.Trial.RemainingConnections != 3 {
		t.Fatal("positive exact custody/budget missing", before.Transfer.Current)
	}
	chain.current.Store(false)
	after := scopedTransferReadForTest(t, svc, lease, clock.Load())
	if after.Transfer.Current.SourceCurrent == nil || !*after.Transfer.Current.SourceCurrent || after.Transfer.Current.PermissionCurrent == nil || !*after.Transfer.Current.PermissionCurrent ||
		after.Transfer.Current.ReceiptCustodyCurrent == nil || *after.Transfer.Current.ReceiptCustodyCurrent || after.Transfer.Current.Trial != nil || remaining != 3 || retired {
		t.Fatal("stale generation either forged revoked rights/zero registry or claimed executable allowance", after.Transfer.Current)
	}
	if !reflect.DeepEqual(raw, svc.stateStore().state.RuntimeScopedTargetCache) || version != svc.stateStore().versionLocked() || coreClock != svc.stateStore().enhancementRuntimeClockUnixMS || trial != h.Trial.Metadata() {
		t.Fatal("pure source read wrote/clocked/renewed anything")
	}
	w := scopedChainRetirementForTest(lease, h.ChainGuard, baseline, "current-real-generation-change", clock.Add(1))
	result, err := l.RetireTransferChains(context.Background(), []RuntimeEnhancementTargetChainRetirementWitness{w})
	if err != nil || !result.Settled[0] {
		t.Fatal("actual raw withdrawal failed", result, err)
	}
	retired, used, remaining = true, 1, 0
	actual := scopedTransferReadForTest(t, svc, lease, clock.Load())
	if actual.Transfer.Current.Trial == nil || !*actual.Transfer.Current.Trial.Retired || *actual.Transfer.Current.Trial.UsedConnections != 1 || *actual.Transfer.Current.Trial.RemainingConnections != 0 ||
		actual.Transfer.Current.ReceiptCustodyCurrent == nil || *actual.Transfer.Current.ReceiptCustodyCurrent || actual.Transfer.Trial.MaxNewConnections != 3 {
		t.Fatal("actual retired original registry lost truthful history/ceiling separation", actual.Transfer.Current)
	}
}

func TestScopedChainNewActualCaptureSamePublicationCannotRestoreRetiredCreditOrLateACK(t *testing.T) {
	svc, l, lease, q, reader, clock := enhancementLearningFixture(t)
	baseline := q.Candidates[0].Identity
	chain := scopedChainCustodyForTest(baseline, 1)
	scopedChainThreeForTest(t, l, lease, q, clock, "same-owner-original-baseline", baseline, nil, chain, 64<<10)
	h, _ := l.Read(lease, q, clock.Load())
	trial, guard := h.Trial.Metadata(), h.ChainGuard
	w := scopedChainRetirementForTest(lease, guard, baseline, "same-owner-generation-change", clock.Add(1))
	chain.current.Store(false)
	result, err := l.RetireTransferChains(context.Background(), []RuntimeEnhancementTargetChainRetirementWitness{w})
	if err != nil || !result.Settled[0] {
		t.Fatal("original current scoped withdrawal failed", result, err)
	}
	originalBinding := lease.Binding()
	raw := cloneRuntimeEnhancementTargetCacheState(svc.stateStore().state.RuntimeScopedTargetCache)
	reader.runtimeCatalogTestReader.capture.CaptureID = strings.Repeat("7", 32)
	reader.graph.CatalogCaptureID, reader.graph.CaptureID = reader.runtimeCatalogTestReader.capture.CaptureID, strings.Repeat("8", 32)
	if lease.Current() {
		t.Fatal("old allocation capture remained current")
	}
	config := runtimeConfigForMutationTest(t, svc, originalBinding.ProfileID)
	pub := reader.runtimeCatalogTestReader.capture.Publication
	if _, err := svc.AdmitRuntimeRouteCatalog(context.Background(), RuntimeCatalogAdmissionRequest{ProfileID: config.ProfileID, ExpectedStateVersion: config.StateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: pub.OwnerEpoch, ExpectedArtifactSHA256: pub.ArtifactSHA256, NowUnixMS: clock.Load()}, reader); err != nil {
		t.Fatal(err)
	}
	nextCollection := enhancementCollectionPrepare(t, svc, config.ProfileID, func() time.Time { return time.UnixMilli(clock.Load()) })
	next, err := svc.PrepareRuntimeEnhancementTargetLearning(context.Background(), nextCollection)
	if err != nil {
		t.Fatal(err)
	}
	nextLease := nextCollection.Leases()[0]
	if nextLease.Binding().RecordID != originalBinding.RecordID || nextLease.Binding().ValidUntilUnixMS != originalBinding.ValidUntilUnixMS || !reflect.DeepEqual(raw, svc.stateStore().state.RuntimeScopedTargetCache) {
		t.Fatal("fresh actual read slot changed source/old decision lifetime")
	}
	newChain := scopedChainCustodyForTest(baseline, 3)
	f := scopedChainOpenedForTest(t, next, nextLease, q, clock, "fresh-ordinary-after-capture", baseline, nil, newChain)
	for seq := int64(1); seq <= 3; seq++ {
		scopedTransferWindow(t, next, f, clock, seq, time.Second, 512<<10)
	}
	if after, ok := next.Read(nextLease, q, clock.Load()); ok && (after.Trial != nil || after.TransferComparison != nil || after.TransferTrialPreference != nil) {
		t.Fatal("new capture/ordinary stream restored original credit", after)
	}
	key, _ := next.private.key(nextLease, q, clock.Load())
	entry := next.private.cache.view.Load().entries[key]
	if entry.transfer.OpaqueIdentitySHA256 != trial.IdentitySHA256 || entry.transfer.Decision.Trial.ValidUntilUnixMS != trial.ValidUntilUnixMS || len(entry.transfer.ChainRetirements) != 1 || h.Trial.Current() {
		t.Fatal("new capture registered replacement credit or removed original withdrawal")
	}
	clock.Store(guard.Metadata().ValidUntilUnixMS + 1)
	version := svc.stateStore().versionLocked()
	late, err := next.RetireTransferChains(context.Background(), []RuntimeEnhancementTargetChainRetirementWitness{w})
	if err != nil || late.Accepted != 0 || late.Settled[0] || version != svc.stateStore().versionLocked() || h.Trial.Current() {
		t.Fatal("original deadline late receipt renewed history/authority", late, err)
	}
}

package appservice

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// These use the normal public Core Confirm/collection constructor and trusted
// native-port witnesses. Actual native actor/socket proof is a separate gate.
type scopedTransferTestAdmission struct {
	groupChanged bool
	lease        *RuntimeEnhancementExecutionLease
	facts        RuntimeEnhancementTargetOutcome
	live         bool
}

func (w *scopedTransferTestAdmission) AutomaticGroupCurrent() func(context.Context) bool {
	return func(ctx context.Context) bool { return ctx.Err() == nil && !w.groupChanged }
}
func (w *scopedTransferTestAdmission) NativeCurrent() bool                      { return w != nil && w.live }
func (w *scopedTransferTestAdmission) Lease() *RuntimeEnhancementExecutionLease { return w.lease }
func (w *scopedTransferTestAdmission) Facts() RuntimeEnhancementTargetOutcome {
	return cloneScopedTransferFacts(w.facts)
}
func (r *enhancementExecutionTestReader) ValidateRuntimeEnhancementObservationSource(ctx context.Context, ref RuntimeEnhancementExecutionSourceReference) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if r.sourceErr != nil {
		return r.sourceErr
	}
	if !r.valid || !r.graphValid || ref.Publication != r.graph.Publication {
		return ErrRuntimeCatalogSource
	}
	return nil
}

func scopedTransferOpened(t *testing.T, l *RuntimeEnhancementTargetLearner, lease *RuntimeEnhancementExecutionLease, q RuntimeEnhancementTargetQuery, clock *atomic.Int64, id, candidate string, trial *RuntimeEnhancementTransferTrial) *RuntimeEnhancementTargetFlow {
	t.Helper()
	now := clock.Add(10)
	if q.OriginalCandidateIdentity == "" {
		q.OriginalCandidateIdentity = q.Candidates[0].Identity
	}
	w := &scopedTransferTestAdmission{lease: lease, live: true, facts: RuntimeEnhancementTargetOutcome{Query: q, CandidateIdentity: candidate, AttemptID: id, Kind: "transport_opened", StartedAtUnixMS: now - 5,
		ObservedAtUnixMS: now, StartedUnixNS: now * 1_000_000, ObservedUnixNS: now * 1_000_000, AdapterChain: []string{candidate, "AUTO"}, RequestedAddress: "203.0.113.20", Trial: trial}}
	f, e := l.AdmitEstablishedFlow(w)
	if e != nil || f == nil {
		t.Fatalf("actual opened custody rejected: %v", e)
	}
	return f
}
func scopedProgressWindowFacts(f *RuntimeEnhancementTargetFlow, clock *atomic.Int64, seq int64, elapsed time.Duration, down int64) RuntimeEnhancementTargetOutcome {
	p := f.private
	start := p.facts.StartedUnixNS
	up, download := int64(0), int64(0)
	if p.stream.Last != nil {
		last := p.stream.Last.Transfer.Windows[len(p.stream.Last.Transfer.Windows)-1]
		start = last.ObservedUnixNS
		up, download = last.UploadEndBytes, last.DownloadEndBytes
	}
	observed := start + int64(elapsed)
	clock.Store(observed / 1_000_000)
	facts := cloneScopedTransferFacts(p.facts)
	facts.Flow = f
	facts.Kind = "transport_progress"
	facts.ObservedUnixNS = observed
	facts.ObservedAtUnixMS = observed / 1_000_000
	facts.Windows = []RuntimeEnhancementTransferWindow{{Sequence: seq, StartedUnixNS: start, ObservedUnixNS: observed, ElapsedNS: int64(elapsed), UploadStartBytes: up, UploadEndBytes: up + 100, DownloadStartBytes: download, DownloadEndBytes: download + down}}
	return facts
}

func scopedTransferWindow(t *testing.T, l *RuntimeEnhancementTargetLearner, f *RuntimeEnhancementTargetFlow, clock *atomic.Int64, seq int64, elapsed time.Duration, down int64) RuntimeEnhancementTargetOutcome {
	t.Helper()
	facts := scopedProgressWindowFacts(f, clock, seq, elapsed, down)
	w := &enhancementLearningTestWitness{lease: f.private.lease, current: true, facts: facts}
	before := scopedTransferIngestDiagnosticForTest(f)
	ingestStarted := time.Now()
	result, e := l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w})
	ingestElapsed := time.Since(ingestStarted)
	if e != nil || result.Accepted != 1 {
		after := scopedTransferIngestDiagnosticForTest(f)
		t.Fatalf("real scoped window seq %d (ingest elapsed %s, budget %s, logical now %d, source until %d): %+v %v; diagnostic before=%+v after=%+v",
			seq, ingestElapsed, runtimeEnhancementCollectionBudget, clock.Load(), f.private.lease.Binding().ValidUntilUnixMS, result, e, before, after)
	}
	return facts
}

// These snapshots perform only existing atomic RAM reads and DB.Stats, never
// SQL, Current/refresh calls, or source/fence validation. A version advance with
// postpersist_flow_withdraw identifies a committed batch rejected at a final
// fence; DB pool waits do not measure SQLite execution or fsync duration.
type scopedTransferIngestDiagnostic struct {
	AuthorityAvailable         bool
	CommittedVersion           model.StateVersion
	DurabilityUncertain        bool
	RAMViewAvailable           bool
	RAMObservedAtUnixMS        int64
	RAMEntryPresent            bool
	NativeAuthenticationOrigin string
	SQLiteStatsAvailable       bool
	SQLiteStats                sql.DBStats
}

func scopedTransferIngestDiagnosticForTest(f *RuntimeEnhancementTargetFlow) scopedTransferIngestDiagnostic {
	var diagnostic scopedTransferIngestDiagnostic
	p := f.private
	store := p.learner.collection.private.store
	if head, available := readRuntimeEnhancementAuthority(store); available {
		diagnostic.AuthorityAvailable = true
		diagnostic.CommittedVersion = head.version
		diagnostic.DurabilityUncertain = head.durabilityUncertain
	}
	if view := p.learner.cache.view.Load(); view != nil {
		diagnostic.RAMViewAvailable = true
		diagnostic.RAMObservedAtUnixMS = view.observedAt
		entry, present := view.entries[p.key]
		diagnostic.RAMEntryPresent = present
		diagnostic.NativeAuthenticationOrigin = entry.nativeAuthenticationOrigin
	}
	if store.coreState != nil && store.coreState.history != nil && store.coreState.history.db != nil {
		diagnostic.SQLiteStatsAvailable = true
		diagnostic.SQLiteStats = store.coreState.history.db.Stats()
	}
	return diagnostic
}

func scopedTransferThree(t *testing.T, l *RuntimeEnhancementTargetLearner, lease *RuntimeEnhancementExecutionLease, q RuntimeEnhancementTargetQuery, clock *atomic.Int64, prefix, candidate string, trial *RuntimeEnhancementTransferTrial, down int64) []*RuntimeEnhancementTargetFlow {
	t.Helper()
	var flows []*RuntimeEnhancementTargetFlow
	for i := 0; i < 3; i++ {
		f := scopedTransferOpened(t, l, lease, q, clock, prefix+string(rune('a'+i)), candidate, trial)
		for seq := int64(1); seq <= 3; seq++ {
			scopedTransferWindow(t, l, f, clock, seq, time.Second, down)
		}
		flows = append(flows, f)
	}
	return flows
}

func TestScopedTransferAutomaticGroupGenerationsIsolateOldFlowsAndABA(t *testing.T) {
	_, learner, lease, a, _, clock := enhancementLearningFixture(t)
	legacy := a
	enhancementLearningIngest(t, learner, lease, legacy, clock, "unversioned", legacy.Candidates[0].Identity, "two_way", "")
	legacyKey, _ := learner.private.key(lease, legacy, clock.Load())
	legacyJSON, err := json.Marshal(legacyKey)
	if err != nil || strings.Contains(string(legacyJSON), "AutomaticGroupSHA256") {
		t.Fatal("optional group version changed historical keys")
	}
	a.AutomaticGroupSHA256 = "sha256:" + strings.Repeat("a", 64)
	shared := a.Candidates[0].Identity
	flows := scopedTransferThree(t, learner, lease, a, clock, "a-baseline-", shared, nil, 64<<10)
	oldTrial := learner.private.cache.view.Load().entries[flows[0].private.key].trial
	if oldTrial == nil || !oldTrial.Current() {
		t.Fatal("first generation never acquired its own trial")
	}
	held := scopedTransferOpened(t, learner, lease, a, clock, "late-from-a", shared, nil)
	for _, f := range append(flows, held) {
		f.private.native.(*scopedTransferTestAdmission).groupChanged = true
	}
	if oldTrial.Current() {
		t.Fatal("old allowance remained current after the native root changed")
	}
	b := a
	b.AutomaticGroupSHA256 = "sha256:" + strings.Repeat("b", 64)
	b.Candidates = slices.Clone(a.Candidates)
	b.Candidates[1].Identity = "actual-root/actual-new-member"
	if h, ok := learner.Read(lease, b, clock.Load()); ok {
		t.Fatal("changed candidate set borrowed old evidence", h)
	}
	enhancementLearningIngest(t, learner, lease, b, clock, "from-b", shared, "two_way", "")
	bKey, _ := learner.private.key(lease, b, clock.Load())
	before := learner.private.cache.view.Load().entries[bKey].snapshot
	terminal := scopedTerminalFacts(held, time.Duration(clock.Load()-held.private.facts.ObservedAtUnixMS+2)*time.Millisecond)
	clock.Store(terminal.ObservedAtUnixMS)
	w := &enhancementLearningTestWitness{lease: lease, current: true, facts: terminal}
	r, err := learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
	if err != nil || r.Accepted != 1 || !held.TerminalSettled() {
		t.Fatal("late original terminal failed to settle", r, err)
	}
	if !reflect.DeepEqual(learner.private.cache.view.Load().entries[bKey].snapshot, before) {
		t.Fatal("late completion on the shared path contaminated new group evidence")
	}
	if h, ok := learner.Read(lease, b, clock.Load()); !ok || len(h.Health) != 1 || h.Trial != nil || h.TransferComparison != nil {
		t.Fatal("new group lost independent health", h, ok)
	}
	returned := a
	returned.AutomaticGroupSHA256 = "sha256:" + strings.Repeat("c", 64)
	if h, ok := learner.Read(lease, returned, clock.Load()); ok {
		t.Fatal("A -> B -> A revived original authority", h)
	}
	enhancementLearningIngest(t, learner, lease, returned, clock, "a-returned", shared, "two_way", "")
	if h, ok := learner.Read(lease, returned, clock.Load()); !ok || len(h.Health) != 1 || h.Trial != nil || h.TransferComparison != nil || oldTrial.Current() {
		t.Fatal("returned member did not learn independently", h, ok)
	}
	stored := runtimeEnhancementTargetCacheStateFromView(learner.private.cache.view.Load())
	reloaded := newRuntimeEnhancementTargetLearningStore(stored).view.Load()
	if len(stored.Entries) != 4 || len(reloaded.entries) != 4 || reloaded.entries[legacyKey].snapshot.Scope != learner.private.cache.view.Load().entries[legacyKey].snapshot.Scope {
		t.Fatal("generational history lost during reload")
	}
	for _, entry := range reloaded.entries {
		if entry.trial != nil || entry.nativeAuthenticated || entry.automaticGroupCurrent != nil {
			t.Fatal("raw group history restored live authority")
		}
	}
}

func TestScopedTransferPublicConfirmIssuesOpaqueThreeCreditTrialAndSingleRankComparison(t *testing.T) {
	_, l, lease, q, _, clock := enhancementLearningFixture(t)
	baseline := q.Candidates[0].Identity
	candidate := q.Candidates[1].Identity
	scopedTransferThree(t, l, lease, q, clock, "baseline", baseline, nil, 64<<10)
	h, ok := l.Read(lease, q, clock.Load())
	if !ok || h.Trial == nil || h.TransferTrialPreference == nil {
		t.Fatalf("qualified actual baseline did not issue trial: %+v %v", h, ok)
	}
	tTrial := h.Trial
	m := tTrial.Metadata()
	if !tTrial.Current() || m.BaselineIdentity != baseline || m.CandidateIdentity != candidate || m.MaxNewConnections != 3 || m.MaxConcurrentConnections != 1 || m.DialTimeoutMS != 1000 {
		t.Fatal("opaque trial changed actual Core-owned budgets", m)
	}
	if _, e := json.Marshal(tTrial); e == nil || (&RuntimeEnhancementTransferTrial{}).Current() {
		t.Fatal("trial reconstructed/serialized")
	}
	scopedTransferThree(t, l, lease, q, clock, "candidate", candidate, tTrial, 512<<10)
	h, ok = l.Read(lease, q, clock.Load())
	if !ok || h.TransferComparison == nil || h.TransferComparison.BaselineSamples != 3 || h.TransferComparison.CandidateSamples != 3 {
		t.Fatalf("three independently admitted candidate streams lost comparison: %+v %v", h, ok)
	}
	ranker, e := routing.PrepareScopedNativeRank(l.private.profile, l.private.generation, l.private.collection.Planning().Behavior, q.Candidates)
	if e != nil {
		t.Fatal(e)
	}
	ranked, e := ranker.Rank(routing.ScopedNativeRankInput{NowUnixMS: clock.Load(), ValidUntilUnixMS: lease.Binding().ValidUntilUnixMS, Network: l.private.network, MatchKey: h.TransferComparison.MatchKey, Health: h.Health,
		HealthObservedAtUnixMS: h.ObservedAtUnixMS, HealthValidUntilUnixMS: h.ValidUntilUnixMS, TransferComparison: h.TransferComparison})
	if e != nil || ranked.OrderedCandidateIdentities[0] != candidate {
		t.Fatal("same single Rank did not reuse exact target comparison", ranked, e)
	}
	key, _ := l.private.key(lease, q, clock.Load())
	entry := l.private.cache.view.Load().entries[key]
	if entry.transfer == nil || entry.transfer.Decision.Trial.IssuedAtUnixMS != m.IssuedAtUnixMS || entry.transfer.Decision.Trial.ValidUntilUnixMS != m.ValidUntilUnixMS {
		t.Fatal("comparison renewed trial deadline")
	}
}

func TestScopedTransferEstablishedObservationSurvivesCaptureOnlyWithoutNewExecution(t *testing.T) {
	svc, l, lease, q, reader, clock := enhancementLearningFixture(t)
	f := scopedTransferOpened(t, l, lease, q, clock, "capture-before", q.Candidates[0].Identity, nil)
	positiveUntil := f.private.positiveUntil
	original := lease.Binding()
	clock.Store(original.ValidUntilUnixMS + 1000)
	if lease.Current() || !lease.ObservationCurrent() || !f.Current() {
		t.Fatal("capture expiry conflated established observation with execution")
	}
	if _, e := l.AdmitEstablishedFlow(f.private.native); e == nil {
		t.Fatal("expired capture admitted another flow")
	}
	// Wall and monotonic elapsed describe the actual observed full interval,
	// not an inferred speed or a renewed metadata window.
	scopedTransferWindow(t, l, f, clock, 1, 31*time.Second, 512<<10)
	scopedTransferWindow(t, l, f, clock, 2, time.Second, 512<<10)
	scopedTransferWindow(t, l, f, clock, 3, time.Second, 512<<10)
	if lease.Current() || !reflect.DeepEqual(lease.Binding(), original) {
		t.Fatal("passive established progress renewed execution metadata")
	}
	if len(l.private.cache.view.Load().entries) != 1 {
		t.Fatal("established actual progress lost durable raw identity")
	}
	entry := l.private.cache.view.Load().entries[f.private.key]
	if entry.transfer == nil || len(entry.transfer.Decision.Samples) != 1 || entry.trial != nil {
		t.Fatal("late established qualified sample lost identity or renewed executable trial")
	}
	found := false
	for _, record := range entry.snapshot.Records {
		if record.Key.Level == routing.TargetEvidenceBidirectional && record.Summary.State == routing.TargetEvidenceAvailable {
			found = true
			if record.Summary.ValidUntilUnixMS != positiveUntil {
				t.Fatal("authenticated old-socket health was clipped to the expired allocation permit or renewed", record)
			}
		}
	}
	if !found || f.private.positiveUntil != positiveUntil || f.private.stream.Admission.ValidUntilUnixMS != positiveUntil {
		t.Fatal("capture expiry erased positive bytes or moved the original admitted flow window")
	}
	fresh, freshLease := reissuePassiveLearningCaptureForTest(t, svc, original.ProfileID, reader, clock)
	health, ok := fresh.Read(freshLease, q, clock.Load())
	if !ok || len(health.Health) != 1 || health.Health[0].Health.State != routing.PathHealthHealthy || health.ValidUntilUnixMS != positiveUntil || lease.Current() {
		t.Fatal("new current cohort could not use original established bytes without reviving old execution", health)
	}
}

func TestScopedTransferForwardPublicationKeepsFlowAndTrialUntilRevoked(t *testing.T) {
	_, learner, lease, q, _, clock := enhancementLearningFixture(t)
	flows := scopedTransferThree(t, learner, lease, q, clock, "concurrent-baseline", q.Candidates[0].Identity, nil, 64<<10)
	health, ok := learner.Read(lease, q, clock.Load())
	if !ok || health.Trial == nil || !health.Trial.Current() {
		t.Fatal("missing genuine trial")
	}
	flow, trial := flows[0], health.Trial
	originalTrial := trial.Metadata()
	originalDeadline := flow.private.positiveUntil
	// Publish after the checked reader has sampled its time, before it can
	// use that value. Revocations in that same interval must still win.
	check := func(clockFn *func() time.Time, trigger int, current func() bool, clear bool) {
		t.Helper()
		previous := *clockFn
		defer func() { *clockFn = previous }()
		calls := 0
		*clockFn = func() time.Time {
			sampled := previous()
			calls++
			if calls == trigger {
				next := *learner.private.cache.view.Load()
				next.observedAt = clock.Add(1)
				if clear {
					next.discardThrough = next.observedAt
					next.entries = nil
				}
				learner.private.cache.view.Store(&next)
			}
			return sampled
		}
		if live := current(); calls != trigger || live == clear {
			t.Fatal("incorrect transfer custody after publication", calls, live, clear)
		}
	}
	check(&learner.private.clock, 1, flow.Current, false)
	// The observation lease samples twice before the trial's own clock.
	check(&lease.private.clock, 3, trial.Current, false)
	if trial.Metadata() != originalTrial || flow.private.positiveUntil != originalDeadline {
		t.Fatal("publication renewed a trial or passive flow")
	}
	check(&lease.private.clock, 3, trial.Current, true)
	if flow.Current() {
		t.Fatal("cleared transfer evidence survived")
	}
}

func TestScopedTransferDNSExpiredTrialStopsOnlyAndDoesNotRenewBaselineOrHealthyFacts(t *testing.T) {
	_, l, lease, q, _, clock := enhancementLearningFixture(t)
	scopedTransferThree(t, l, lease, q, clock, "slow-baseline", q.Candidates[0].Identity, nil, 64<<10)
	h, _ := l.Read(lease, q, clock.Load())
	if h.Trial == nil {
		t.Fatal("missing issued trial")
	}
	q.Target.DNSValidUntilUnixMS = clock.Load() + 1500
	f := scopedTransferOpened(t, l, lease, q, clock, "early-stalled", q.Candidates[1].Identity, h.Trial)
	key := f.private.key
	before := l.private.cache.view.Load().entries[key].snapshot
	for seq := int64(1); seq <= 3; seq++ {
		scopedTransferWindow(t, l, f, clock, seq, 4*time.Second, 1)
	}
	e := l.private.cache.view.Load().entries[key]
	if e.transfer.Decision.TrialStoppedBy == nil || h.Trial.Current() || !reflect.DeepEqual(before, e.snapshot) {
		t.Fatal("expired DNS either failed stop or produced positive evidence", e.transfer)
	}
	if e.transfer.Decision.Trial.ValidUntilUnixMS != h.Trial.Metadata().ValidUntilUnixMS {
		t.Fatal("stop renewed trial")
	}
}

func TestScopedTransferWindowReplayAndNormalIdleDoNotCreateSampleOrStop(t *testing.T) {
	_, l, lease, q, _, clock := enhancementLearningFixture(t)
	f := scopedTransferOpened(t, l, lease, q, clock, "idle", q.Candidates[0].Identity, nil)
	facts := scopedTransferWindow(t, l, f, clock, 1, time.Second, 0)
	before := runtimeEnhancementTargetCacheStateFromView(l.private.cache.view.Load())
	r, e := l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: lease, current: true, facts: facts}})
	if e != nil || r.Accepted != 0 || r.Ignored != 1 || !reflect.DeepEqual(before, runtimeEnhancementTargetCacheStateFromView(l.private.cache.view.Load())) {
		t.Fatal("replay counted a stream twice", r, e)
	}
	key := f.private.key
	entry := l.private.cache.view.Load().entries[key]
	if entry.transfer != nil {
		t.Fatal("short/idle transport became qualified rate comparison")
	}
	if _, e := json.Marshal(f); e == nil || (&RuntimeEnhancementTargetFlow{}).Current() {
		t.Fatal("flow reconstructed/serialized")
	}
}

func TestScopedActiveDownloadPreservesNewDialFailuresForOtherTabs(t *testing.T) {
	f := newSelectionFixture(t)
	primary := f.query.Candidates[0].Identity
	download := scopedTransferOpened(t, f.learner, f.lease, f.query, f.clock, "ongoing-video", primary, nil)
	for seq := int64(1); seq <= 3; seq++ {
		scopedTransferWindow(t, f.learner, download, f.clock, seq, time.Second, 64<<10)
	}
	health, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
	if !ok || len(health.Health) != 1 || health.Health[0].Health.EvidenceCount != 1 {
		t.Fatal("one active socket counted as multiple successful connections", health)
	}
	f.sample(t, 0, "tab-one-refused", "adapter_error", 1)
	f.sample(t, 0, "tab-two-refused", "adapter_error", 1)
	before, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
	if !ok || len(before.Health) != 1 || before.Health[0].Health.State != routing.PathHealthUnhealthy {
		t.Fatal("two refused dials did not open the circuit", before)
	}

	const windows = routing.MaxTargetEvidencePerEntry + 4
	for seq := int64(4); seq <= windows; seq++ {
		scopedTransferWindow(t, f.learner, download, f.clock, seq, time.Second, 64<<10)
	}
	plan, _ := f.prepare(t)
	if plan.OrderedCandidateIdentities[0] != f.query.Candidates[1].Identity {
		t.Fatal("progress on one old socket reopened the refused route for a new tab", plan)
	}
	after, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
	if !ok || len(after.Health) != 1 || after.Health[0].Health.CircuitOpenUntilUnixMS != before.Health[0].Health.CircuitOpenUntilUnixMS {
		t.Fatal("progress moved the original failure deadline", before, after)
	}
	if p := download.private.stream.Progress; p.Windows != windows || p.DownloadBytes != windows*(64<<10) {
		t.Fatal("flow progress lost independent transfer windows", p)
	}
}

func TestScopedManyOldTabsCannotEvictNewDialCooldown(t *testing.T) {
	for _, count := range []int{1, routing.MaxTargetEvidencePerEntry + 3} {
		t.Run(fmt.Sprintf("%d-tabs", count), func(t *testing.T) { checkOldTabsAndDelayedNewDial(t, count) })
	}
}

func checkOldTabsAndDelayedNewDial(t *testing.T, count int) {
	t.Helper()
	f := newSelectionFixture(t)
	f.query.Candidates[0].Direction = "direct"
	primary := f.query.Candidates[0].Identity
	var tabs []*RuntimeEnhancementTargetFlow
	f.sample(t, 0, "new-tab-refused-one", "adapter_error", 1)
	for i := 0; i < count; i++ {
		tabs = append(tabs, scopedTransferOpened(t, f.learner, f.lease, f.query, f.clock, fmt.Sprintf("old-tab-%d", i), primary, nil))
	}
	f.sample(t, 0, "new-tab-refused-two", "adapter_error", 1)
	before, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
	if !ok || len(before.Health) != 1 || before.Health[0].Health.State != routing.PathHealthUnhealthy {
		t.Fatal("fresh refusal streak missing", before)
	}
	recoveredAt := f.clock.Load() + 10
	closedAt := recoveredAt + 2000
	f.clock.Store(closedAt)
	var lastTerminal RuntimeEnhancementTargetOutcome
	for _, tab := range tabs {
		end := scopedTransferRetainedTailForTest(tab, 2)
		last := &end.Windows[len(end.Windows)-1]
		last.ObservedUnixNS = closedAt * 1_000_000
		last.ElapsedNS = last.ObservedUnixNS - last.StartedUnixNS
		end.ObservedUnixNS, end.ObservedAtUnixMS = last.ObservedUnixNS, closedAt
		result, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{
			&enhancementLearningTestWitness{lease: f.lease, current: true, facts: end},
		})
		if err != nil || result.Accepted != 1 || !tab.TerminalSettled() {
			t.Fatal("old socket's terminal accounting did not settle", end.AttemptID, result, err)
		}
		lastTerminal = end
	}
	plan, _ := f.prepare(t)
	if plan.OrderedCandidateIdentities[0] != f.query.Candidates[1].Identity {
		t.Fatal("old tabs closing evicted fresh refusals and reopened the failed route")
	}
	after, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
	if !ok || len(after.Health) != 1 || before.Health[0].Health.CircuitOpenUntilUnixMS != after.Health[0].Health.CircuitOpenUntilUnixMS {
		t.Fatal("old tabs shortened the cooldown", after)
	}
	replay := &enhancementLearningTestWitness{lease: f.lease, current: true, facts: lastTerminal}
	if got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{replay}); err != nil || got.Ignored != 1 || got.Accepted != 0 {
		t.Fatal("settled terminal was accepted twice", got, err)
	}
	// A real, independently timed new DIRECT dial can settle late. The
	// older sockets' same-ms closes must not advance the pair replay floor.
	recovery := &connectTimingTestWitness{valid: true, elapsed: time.Millisecond, enhancementLearningTestWitness: &enhancementLearningTestWitness{
		lease: f.lease, current: true, facts: RuntimeEnhancementTargetOutcome{Query: f.query, CandidateIdentity: primary, AttemptID: "new-dial-connected",
			Kind: "target_tcp_connected", StartedAtUnixMS: recoveredAt - 1, ObservedAtUnixMS: recoveredAt},
	}}
	if got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{recovery}); err != nil || got.Accepted != 1 {
		t.Fatal("independent new connection lost to the old sockets' replay watermark", got, err)
	}
	recovered, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
	plan, _ = f.prepare(t)
	if !ok || len(recovered.Health) != 1 || recovered.Health[0].Health.State != routing.PathHealthHealthy ||
		recovered.Health[0].Health.CircuitOpenUntilUnixMS != 0 || plan.OrderedCandidateIdentities[0] != primary {
		t.Fatal("confirmed new dial did not restore the original line", recovered, plan)
	}
}

func TestScopedTransferDialBudgetFailureRetiresTrialAndRetainsBaseline(t *testing.T) {
	_, l, lease, q, _, clock := enhancementLearningFixture(t)
	scopedTransferThree(t, l, lease, q, clock, "dial-baseline", q.Candidates[0].Identity, nil, 64<<10)
	h, _ := l.Read(lease, q, clock.Load())
	if h.Trial == nil {
		t.Fatal("missing issued trial")
	}
	now := clock.Add(10)
	w := &enhancementLearningTestWitness{lease: lease, current: true, facts: RuntimeEnhancementTargetOutcome{Query: q, AttemptID: "actual-owned-budget-timeout", CandidateIdentity: q.Candidates[1].Identity, Trial: h.Trial, Kind: "adapter_error", ErrorKind: "dial_timeout", StartedAtUnixMS: now - 5, ObservedAtUnixMS: now, ElapsedMS: 5}}
	r, e := l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w})
	if e != nil || r.Accepted != 1 || h.Trial.Current() {
		t.Fatal("own dial budget did not stop remaining allowance", r, e)
	}
	after, ok := l.Read(lease, q, clock.Load())
	if !ok || after.Trial != nil || after.TransferCollectionPreference == nil || !after.TransferCollectionPreference.TrialEnded {
		t.Fatal("ended trial did not retain actual baseline", after)
	}
	for _, row := range after.Health {
		if row.Identity == q.Candidates[1].Identity && row.Health.State == routing.PathHealthDegraded && row.Health.ConsecutiveFailures == 1 {
			return
		}
	}
	t.Fatal("missing single target failure for the timed-out trial", after.Health)
}

type testResponseTimeoutWitness struct {
	*enhancementLearningTestWitness
	wait  time.Duration
	valid bool
}

func (w *testResponseTimeoutWitness) TargetTCPResponseTimeout() (time.Duration, bool) {
	return w.wait, w.valid
}

func TestScopedTransferZeroDownloadRequiresTerminalCumulativeWindow(t *testing.T) {
	for _, tc := range []struct {
		name                        string
		wait                        time.Duration
		valid, closeFailed, failure bool
	}{
		{"one_way", 0, false, false, false},
		{"invalid", 5 * time.Second, false, false, false},
		{"short", 4999 * time.Millisecond, true, false, false},
		{"longer_than_stream", 6 * time.Second, true, false, false},
		{"close_failed", 5 * time.Second, true, true, false},
		{"socket_timeout", 5 * time.Second, true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, l, lease, q, _, clock := enhancementLearningFixture(t)
			f := scopedTransferOpened(t, l, lease, q, clock, "one-way", q.Candidates[0].Identity, nil)
			scopedTransferWindow(t, l, f, clock, 1, 5*time.Second, 0)
			if health, ok := l.Read(lease, q, clock.Load()); ok && len(health.Health) > 0 {
				t.Fatal("ongoing upload was demoted", health)
			}
			facts := scopedTransferNextFacts(f, clock, 2, time.Millisecond, 0)
			facts.Kind = "transport_closed"
			facts.Windows[0].Terminal = true
			facts.Windows[0].UploadEndBytes = facts.Windows[0].UploadStartBytes
			facts.UploadBytes, facts.CloseFailed = uint64(facts.Windows[0].UploadEndBytes), tc.closeFailed
			w := &testResponseTimeoutWitness{&enhancementLearningTestWitness{lease: lease, current: true, facts: facts}, tc.wait, tc.valid}
			r, err := l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w})
			if err != nil || r.Accepted != 1 {
				t.Fatal(r, err)
			}
			entry := l.private.cache.view.Load().entries[f.private.key]
			for _, record := range entry.snapshot.Records {
				for _, event := range record.Events {
					if event.AttemptID != "one-way:2" {
						continue
					}
					if tc.failure {
						if event.Outcome != routing.TargetEvidenceFailure || event.FailureCode != routing.TargetFailureTCPResponseTimeout || event.ConfidenceBPS != 8500 {
							t.Fatal(event)
						}
					} else if event.Outcome != routing.TargetEvidenceUnknown {
						t.Fatal(event)
					}
					return
				}
			}
			t.Fatal("missing terminal window receipt")
		})
	}
}

func TestEnhancementTargetCacheCountsExactTargetsAcrossDistinctRawSources(t *testing.T) {
	svc, l, lease, q, _, clock := enhancementLearningFixture(t)
	for i, dns := range []string{"actual-dns-a", "actual-dns-b"} {
		changed := q
		changed.DNSContextID = dns
		enhancementLearningIngest(t, l, lease, changed, clock, string(rune('a'+i)), changed.Candidates[0].Identity, "two_way", "")
	}
	q2 := q
	q2.Target.Identity.Value = "other.example"
	enhancementLearningIngest(t, l, lease, q2, clock, "other", q2.Candidates[1].Identity, "two_way", "")
	cleared, e := svc.ClearRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, Target: &q.Target.Identity, NowUnixMS: clock.Load()})
	if e != nil || cleared.AffectedTargets != 1 {
		t.Fatal("raw records inflated affected target count", cleared, e)
	}
	read, e := svc.ReadRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, Target: &q2.Target.Identity, NowUnixMS: clock.Load()})
	if e != nil || !slices.Equal(read.SavedTargets, []routing.TargetIdentity{q.Target.Identity}) {
		t.Fatal("read filter manufactured undo scope", read.SavedTargets, e)
	}
	restored, e := svc.RestoreRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, SnapshotID: cleared.SnapshotID, NowUnixMS: clock.Add(10)})
	if e != nil || restored.AffectedTargets != 1 {
		t.Fatal("restore inflated exact target count", restored, e)
	}
	clearAll := mutationRequestForTest(t, time.UnixMilli(clock.Add(10)), 864201, CoreMutationClearEnhancementTargetCache, ClearRuntimeEnhancementTargetCacheMutationRequest{
		All: &struct{}{}, ProfileID: lease.Binding().ProfileID, ExpectedCacheRevision: runtimeEnhancementTargetCacheRevision(svc.stateStore().state.RuntimeScopedTargetCache)})
	out, e := svc.executeCoreMutationAt(context.Background(), clearAll, time.UnixMilli(clock.Load()))
	if e != nil || out.State != MutationStateCommitted {
		t.Fatal("real journal all-target clear failed", out, e)
	}
	receipt, e := DecodeRuntimeEnhancementTargetCacheMutationResult(out.Result)
	if e != nil || receipt.AffectedTargets != 2 {
		t.Fatal("journal counted raw sources instead of exact targets", receipt, e)
	}
	actualState := cloneStateFile(svc.stateStore().state)
	if e := validateRuntimeEnhancementTargetCacheState(&actualState); e != nil {
		t.Fatal("genuine saved snapshot invalid", e)
	}
	corrupt := cloneStateFile(actualState)
	corrupt.RuntimeScopedTargetCache.Saved.ProfileID = "another-profile"
	if e := validateRuntimeEnhancementTargetCacheState(&corrupt); e == nil {
		t.Fatal("corrupt foreign-profile snapshot scope accepted")
	}
	allRead, e := svc.ReadRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, Target: &q.Target.Identity, NowUnixMS: clock.Load()})
	if e != nil || len(allRead.SavedTargets) != 2 || !slices.Contains(allRead.SavedTargets, q.Target.Identity) || !slices.Contains(allRead.SavedTargets, q2.Target.Identity) {
		t.Fatal("filtered genuine read narrowed actual whole-profile undo scope", allRead.SavedTargets, e)
	}
	undo := mutationRequestForTest(t, time.UnixMilli(clock.Add(10)), 864202, CoreMutationRestoreEnhancementTargetCache, RestoreRuntimeEnhancementTargetCacheMutationRequest{
		ProfileID: lease.Binding().ProfileID, ExpectedCacheRevision: allRead.CacheRevision, SnapshotID: receipt.SnapshotID})
	out, e = svc.executeCoreMutationAt(context.Background(), undo, time.UnixMilli(clock.Load()))
	if e != nil || out.State != MutationStateCommitted {
		t.Fatal("real journal two-target restore failed", out, e)
	}
	receipt, e = DecodeRuntimeEnhancementTargetCacheMutationResult(out.Result)
	if e != nil || receipt.AffectedTargets != 2 {
		t.Fatal("real journal restore inflated exact targets", receipt, e)
	}
	beforeRead := runtimeEnhancementTargetCacheRevision(svc.stateStore().state.RuntimeScopedTargetCache)
	var lastDeadline int64
	for _, entry := range svc.stateStore().state.RuntimeScopedTargetCache.Entries {
		lastDeadline = max(lastDeadline, scopedCacheEntryUntil(entry))
	}
	late, e := svc.ReadRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, NowUnixMS: lastDeadline})
	if e != nil || len(late.Entries) != 0 || late.SavedSnapshotID != "" || len(late.SavedTargets) != 0 || late.CacheRevision != beforeRead {
		t.Fatal("time-dependent actual projection renewed raw CAS or exposed expired undo", late, e)
	}
}

func TestScopedTransferOriginalIssuanceAndStopPersistInertAcrossActualSQLiteRestart(t *testing.T) {
	dir := t.TempDir()
	store, e := newFileStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	svc, l, lease, q, _, clock := enhancementLearningFixtureWithStore(t, store)
	scopedTransferThree(t, l, lease, q, clock, "durable-baseline", q.Candidates[0].Identity, nil, 64<<10)
	h, _ := l.Read(lease, q, clock.Load())
	if h.Trial == nil {
		t.Fatal("missing real normal-confirm issued trial")
	}
	m := h.Trial.Metadata()
	now := clock.Add(10)
	w := &enhancementLearningTestWitness{lease: lease, current: true, facts: RuntimeEnhancementTargetOutcome{Query: q, AttemptID: "durable-own-budget", CandidateIdentity: q.Candidates[1].Identity, Trial: h.Trial, Kind: "adapter_error", ErrorKind: "dial_timeout", StartedAtUnixMS: now - 5, ObservedAtUnixMS: now, ElapsedMS: 5}}
	if r, e := l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w}); e != nil || r.Accepted != 1 {
		t.Fatal(r, e)
	}
	before := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	if e := svc.Close(); e != nil {
		t.Fatal(e)
	}
	fresh, e := newFileStore(dir)
	if e != nil {
		t.Fatal("real SQLite failed scoped trial reload", e)
	}
	freshSvc := newServiceWithStore(fresh)
	t.Cleanup(func() { _ = freshSvc.Close() })
	if !reflect.DeepEqual(before, fresh.state.RuntimeScopedTargetCache) || len(fresh.enhancementGrantCommitted) != 0 || h.Trial.Current() {
		t.Fatal("restart changed original trial/stop/deadline or resurrected private authority")
	}
	inert := newRuntimeEnhancementTargetLearningStore(fresh.state.RuntimeScopedTargetCache)
	for _, row := range inert.view.Load().entries {
		if row.nativeAuthenticated || row.transferAuthenticated || row.trial != nil || row.transfer == nil || row.transfer.Decision.Trial.ValidUntilUnixMS != m.ValidUntilUnixMS || row.transfer.OpaqueIdentitySHA256 != m.IdentitySHA256 || row.transfer.DialStoppedAtUnixMS == 0 {
			t.Fatal("loaded ledger lost original tombstone or minted capability")
		}
	}
}

func TestScopedTransferNativeSourceABAAndGrantRevokeRetireObservationIndependently(t *testing.T) {
	_, l, lease, q, reader, clock := enhancementLearningFixture(t)
	f := scopedTransferOpened(t, l, lease, q, clock, "source-aba", q.Candidates[0].Identity, nil)
	reader.sourceErr = ErrRuntimeCatalogSource
	if f.Current() || lease.ObservationCurrent() {
		t.Fatal("changed actual source retained observation")
	}
	reader.sourceErr = nil
	if f.Current() || lease.ObservationCurrent() {
		t.Fatal("A-B-A source revived old transport custody")
	}
}

func TestScopedTransferLaterNonOverlappingCandidateSegmentWithdrawsOriginalAdvantage(t *testing.T) {
	_, l, lease, q, _, clock := enhancementLearningFixture(t)
	scopedTransferThree(t, l, lease, q, clock, "late-baseline", q.Candidates[0].Identity, nil, 64<<10)
	h, _ := l.Read(lease, q, clock.Load())
	if h.Trial == nil {
		t.Fatal("missing finite trial")
	}
	flows := scopedTransferThree(t, l, lease, q, clock, "early-fast", q.Candidates[1].Identity, h.Trial, 512<<10)
	f := flows[2]
	for seq := int64(4); seq <= 12; seq++ {
		scopedTransferWindow(t, l, f, clock, seq, time.Second, 16<<10)
	}
	entry := l.private.cache.view.Load().entries[f.private.key]
	if entry.transfer.Decision.CohortInvalidatedBy == nil || h.Trial.Current() {
		t.Fatal("late genuinely non-overlapping slow segment preserved old optimistic cohort")
	}
	after, ok := l.Read(lease, q, clock.Load())
	if !ok || after.TransferComparison != nil || after.Trial != nil || after.TransferCollectionPreference == nil {
		t.Fatal("withdrawal left speed comparison/old allowance active", after)
	}
}

func TestScopedTransferOrdinaryTelemetryAndActualSameSourceCatalogRenewalPreserveEstablishedCustody(t *testing.T) {
	svc, l, lease, q, reader, clock := enhancementLearningFixture(t)
	f := scopedTransferOpened(t, l, lease, q, clock, "before-real-renewal", q.Candidates[0].Identity, nil)
	scopedTransferWindow(t, l, f, clock, 1, time.Second, 128<<10)
	before := lease.Binding()
	generation := svc.stateStore().versionLocked().Generation
	_, e := reportRuntimeObservationsWithEvidenceForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{ProfileID: before.ProfileID,
		Observations: []model.RuntimeObservation{{ID: "ordinary-telemetry", State: "closed", Network: "tcp", Host: "diagnostic.example", Destination: "192.0.2.80:443", Outbound: "AUTO", CreatedAt: clock.Load() / 1000, ObservedAt: clock.Load() / 1000, ClosedAt: clock.Load() / 1000, Suspect: true, Reason: "test diagnostic"}}})
	if e != nil || svc.stateStore().versionLocked().Generation <= generation || !f.Current() {
		t.Fatal("ordinary telemetry revoked established source", e, "generations", generation, svc.stateStore().versionLocked().Generation, "flow", f.Current(), "observation", lease.ObservationCurrent())
	}
	clock.Store(before.ValidUntilUnixMS + 1000)
	reader.fresh = cloneEnhancementReviewCapture(reader.graph)
	reader.fresh.CaptureID = strings.Repeat("7", 32)
	reader.fresh.IssuedAtUnixMS = clock.Load() - 1
	reader.fresh.ValidUntilUnixMS = clock.Load() + 29000
	reader.readError = ErrRuntimeCatalogSource
	config := runtimeConfigForMutationTest(t, svc, before.ProfileID)
	req := RuntimeCatalogAdmissionRequest{ProfileID: before.ProfileID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedOwnerEpoch: before.Publication.OwnerEpoch, ExpectedArtifactSHA256: before.Publication.ArtifactSHA256, NowUnixMS: clock.Load()}
	if _, e := svc.AdmitRuntimeRouteCatalog(context.Background(), req, reader); e != nil {
		t.Fatal("actual same-source catalog read failed", e)
	}
	fresh := enhancementCollectionPrepare(t, svc, before.ProfileID, func() time.Time { return time.UnixMilli(clock.Load()) })
	freshLearner, e := svc.PrepareRuntimeEnhancementTargetLearning(context.Background(), fresh)
	if e != nil || fresh.Binding().CaptureID == before.CaptureID || lease.Current() || !lease.ObservationCurrent() || !f.Current() {
		t.Fatal("ordinary current-source recapture killed old admitted flow or revived old execution", e)
	}
	// The normal new learner can process an exact previously admitted flow;
	// no source, duration or DNS deadline comes from the new capture.
	scopedTransferWindow(t, freshLearner, f, clock, 2, 31*time.Second, 256<<10)
	if !f.Current() || lease.Current() || !reflect.DeepEqual(lease.Binding(), before) {
		t.Fatal("actual old-socket observation changed original lease")
	}
	health, ok := freshLearner.Read(fresh.Leases()[0], q, clock.Load())
	if !ok || len(health.Health) != 1 || health.Health[0].Health.State != routing.PathHealthHealthy || health.ValidUntilUnixMS != f.private.positiveUntil {
		t.Fatal("actual same-source reissue lost authenticated long-flow health", health)
	}
}

func scopedTransferNextFacts(f *RuntimeEnhancementTargetFlow, clock *atomic.Int64, seq int64, elapsed time.Duration, down int64) RuntimeEnhancementTargetOutcome {
	last := f.private.stream.Last.Transfer.Windows[len(f.private.stream.Last.Transfer.Windows)-1]
	observed := last.ObservedUnixNS + int64(elapsed)
	clock.Store(observed / 1_000_000)
	facts := cloneScopedTransferFacts(f.private.facts)
	facts.Kind = "transport_progress"
	facts.Flow = f
	facts.ObservedAtUnixMS = observed / 1_000_000
	facts.ObservedUnixNS = observed
	facts.Windows = []RuntimeEnhancementTransferWindow{{Sequence: seq, StartedUnixNS: last.ObservedUnixNS, ObservedUnixNS: observed, ElapsedNS: int64(elapsed),
		UploadStartBytes: last.UploadEndBytes, UploadEndBytes: last.UploadEndBytes + 100, DownloadStartBytes: last.DownloadEndBytes, DownloadEndBytes: last.DownloadEndBytes + down}}
	return facts
}

func TestScopedTransferActualSQLiteFailedStopKeepsSameNativeWindowRetryableAndOldCreditSuspended(t *testing.T) {
	store, e := newFileStore(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	svc, l, lease, q, _, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	scopedTransferThree(t, l, lease, q, clock, "retry-baseline", q.Candidates[0].Identity, nil, 64<<10)
	h, _ := l.Read(lease, q, clock.Load())
	if h.Trial == nil {
		t.Fatal("missing actual Core-issued trial")
	}
	m := h.Trial.Metadata()
	f := scopedTransferOpened(t, l, lease, q, clock, "real-stop-window", q.Candidates[1].Identity, h.Trial)
	for seq := int64(1); seq <= 2; seq++ {
		scopedTransferWindow(t, l, f, clock, seq, 4*time.Second, 1)
	}
	facts := scopedTransferNextFacts(f, clock, 3, 4*time.Second, 1)
	w := &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}
	before := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	beforeProgress := f.private.stream.Progress
	db := store.runtimeHistory.(*sqliteRuntimeHistoryStore).db
	if _, e := db.Exec("CREATE TRIGGER fail_scoped_trial_stop BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT,'scoped trial stop write failed'); END"); e != nil {
		t.Fatal(e)
	}
	r, e := l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w})
	if e == nil || r.Accepted != 0 || !reflect.DeepEqual(before, store.state.RuntimeScopedTargetCache) || !reflect.DeepEqual(beforeProgress, f.private.stream.Progress) ||
		f.private.stream.Last.Transfer.Windows[len(f.private.stream.Last.Transfer.Windows)-1].Sequence != 2 || h.Trial.Current() {
		t.Fatal("failed actual SQLite write advanced cursor, changed durable ledger or left old credit active", r, e)
	}
	read, ok := l.Read(lease, q, clock.Load())
	if !ok || read.Trial != nil || read.TransferComparison != nil || read.TransferCollectionPreference == nil || !read.TransferCollectionPreference.TrialEnded {
		t.Fatal("failed decisive write still published old trial/comparison", read)
	}
	if _, e := db.Exec("DROP TRIGGER fail_scoped_trial_stop"); e != nil {
		t.Fatal(e)
	}
	r, e = l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w})
	entry := l.private.cache.view.Load().entries[f.private.key]
	if e != nil || r.Accepted != 1 || r.Ignored != 0 || entry.transfer.Decision.TrialStoppedBy == nil || f.private.stream.Progress.Windows != 3 || h.Trial.Current() || h.Trial.Metadata() != m {
		t.Fatal("same opaque native window could not durably retire original allowance without renewal", r, e)
	}
}

func TestScopedTransferCancelledOrLostFinalFenceNeverAdvancesNativeWindowCursor(t *testing.T) {
	for _, when := range []string{"cancel_before_write", "native_fence_after_write"} {
		t.Run(when, func(t *testing.T) {
			svc, l, lease, q, _, clock := enhancementLearningFixture(t)
			f := scopedTransferOpened(t, l, lease, q, clock, "bounded-final-fence", q.Candidates[0].Identity, nil)
			scopedTransferWindow(t, l, f, clock, 1, time.Second, 128<<10)
			facts := scopedTransferNextFacts(f, clock, 2, time.Second, 128<<10)
			beforeProgress := f.private.stream.Progress
			before := cloneRuntimeEnhancementTargetCacheState(svc.stateStore().state.RuntimeScopedTargetCache)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls := 0
			w := &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}
			w.onCurrent = func() {
				calls++
				if when == "cancel_before_write" && calls == 3 {
					cancel()
				}
				if when == "native_fence_after_write" && calls == 4 {
					w.current = false
				}
			}
			if r, e := l.Ingest(ctx, []RuntimeEnhancementTargetOutcomeWitness{w}); e == nil || r.Accepted != 0 || !reflect.DeepEqual(beforeProgress, f.private.stream.Progress) {
				t.Fatal("uncommitted/final-fence-lost fact advanced original stream", r, e, calls)
			}
			if when == "cancel_before_write" && !reflect.DeepEqual(before, svc.stateStore().state.RuntimeScopedTargetCache) {
				t.Fatal("cancelled before writer changed durable cache")
			}
			if when == "native_fence_after_write" {
				for _, entry := range l.private.cache.view.Load().entries {
					if entry.nativeAuthenticated || entry.transferAuthenticated || entry.trial != nil {
						t.Fatal("lost final native fence published authenticated stale view")
					}
				}
			}
			w.onCurrent = nil
			w.current = true
			if r, e := l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w}); e != nil || r.Accepted != 1 || f.private.stream.Progress.Windows != 2 {
				t.Fatal("same intact original event could not retry after bounded observation failure", r, e)
			}
		})
	}
}

func TestScopedTransferCompletedPassiveHealthSurvivesDistinctActiveFinalFenceLoss(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, l, lease, q, _, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	a := scopedTransferOpened(t, l, lease, q, clock, "completed-passive-A", q.Candidates[1].Identity, nil)
	scopedTransferWindow(t, l, a, clock, 1, time.Second, 32<<10)
	terminal := scopedTransferNextFacts(a, clock, 2, 10*time.Millisecond, 1024)
	terminal.Kind = "transport_closed"
	terminal.Windows[0].Terminal = true
	if result, err := l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{
		&enhancementLearningTestWitness{lease: lease, current: true, facts: terminal},
	}); err != nil || result.Accepted != 1 || !a.TerminalSettled() {
		t.Fatal("original A terminal did not acquire durable settlement", result, err)
	}
	key, valid := l.private.key(lease, q, clock.Load())
	completed := l.private.cache.view.Load().entries[key]
	if _, usable := l.Read(lease, q, clock.Load()); !valid || !usable || !completed.nativeAuthenticated {
		t.Fatal("completed A did not establish original passive health")
	}
	b := scopedTransferOpened(t, l, lease, q, clock, "distinct-active-B", q.Candidates[0].Identity, nil)
	scopedTransferWindow(t, l, b, clock, 1, time.Second, 64<<10)
	facts := scopedTransferNextFacts(b, clock, 2, time.Second, 128<<10)
	beforeProgress := b.private.stream.Progress
	binding := lease.Binding()
	w := &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}
	postPersistObserved := false
	w.onCurrent = func() {
		// The unique B:2 event does not exist until the actual SQLite write.
		for _, entry := range store.state.RuntimeScopedTargetCache.Entries {
			if entry.Key != key {
				continue
			}
			for _, record := range entry.Snapshot.Records {
				for _, event := range record.Events {
					if event.AttemptID == "distinct-active-B:2" && event.RequestID == "distinct-active-B" &&
						event.ObservedAtUnixMS == facts.ObservedAtUnixMS {
						postPersistObserved = true
						w.current = false
					}
				}
			}
		}
	}
	result, err := l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w})
	if !postPersistObserved || err != ErrRuntimeEnhancementTargetLearning || result.Accepted != 0 ||
		!reflect.DeepEqual(beforeProgress, b.private.stream.Progress) || b.TerminalSettled() {
		t.Fatal("lost B final fence acquired runtime cursor or terminal credit", result, err)
	}
	if !lease.Current() || !l.Current() || !reflect.DeepEqual(binding, lease.Binding()) {
		t.Fatal("B receipt loss changed independent source or authorization")
	}
	health, usable := l.Read(lease, q, clock.Load())
	if !usable {
		t.Fatal("distinct active B erased completed A passive availability")
	}
	if health.Trial != nil || health.TransferComparison != nil || health.TransferCollectionPreference != nil {
		t.Fatal("lost B final fence revived running transfer authority", health)
	}
	current := l.private.cache.view.Load().entries[key]
	if current.transferAuthenticated || current.trial != nil {
		t.Fatal("completed passive checkpoint carried active B transfer custody")
	}
	if !reflect.DeepEqual(completed.snapshot.Records, current.snapshot.Records) {
		t.Fatal("completed A passive events changed or admitted active B windows")
	}

	t.Run("typed_nonflow_failure_then_original_terminal_retry", func(t *testing.T) {
		store, err := newFileStore(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		svc, learner, lease, query, _, clock := enhancementLearningFixtureWithStore(t, store)
		t.Cleanup(func() { _ = svc.Close() })
		binding := lease.Binding()
		failedFacts := enhancementNonFlowSettlementFacts(lease, query, clock.Add(10), "completed-typed-failure-A")
		originalFailure := cloneScopedTransferFacts(failedFacts)
		failed := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{
			lease: lease, current: true, facts: failedFacts,
		}}
		if result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{failed}); err != nil || result.Accepted != 1 || failed.acknowledgements != 1 {
			t.Fatal("original typed A did not acquire exact durable ACK", result, err, failed.acknowledgements)
		}
		key, valid := learner.private.key(lease, query, clock.Load())
		completed := learner.private.cache.view.Load().entries[key]
		if !valid || !completed.nativeAuthenticated || completed.completedPassive == nil {
			t.Fatal("typed A did not seal its authenticated passive failure")
		}
		originalEvents := completed.snapshot.Records
		originalAdoptions := cloneScopedAdoptions(completed.adoptions)
		_, originalUsable := learner.Read(lease, query, clock.Load())
		if len(originalEvents) != 1 || len(originalEvents[0].Events) != 1 || len(originalAdoptions) != 1 ||
			originalEvents[0].Events[0].Outcome != routing.TargetEvidenceFailure || originalAdoptions[0].Stage != "adapter_error" {
			t.Fatal("typed A fixture did not retain exactly its original failure event/adoption")
		}
		assertOriginalFailure := func(stage string) {
			t.Helper()
			entry := learner.private.cache.view.Load().entries[key]
			if entry.completedPassive == nil {
				t.Fatalf("%s lost the exact private A checkpoint", stage)
			}
			for name, adoptions := range map[string][]RuntimeEnhancementTargetTransferAdoption{
				"live": entry.adoptions, "sealed": entry.completedPassive.adoptions,
			} {
				if count := len(slices.DeleteFunc(cloneScopedAdoptions(adoptions), func(a RuntimeEnhancementTargetTransferAdoption) bool {
					return !reflect.DeepEqual(a, originalAdoptions[0])
				})); count != 1 {
					t.Errorf("%s %s lost or changed exact typed A adoption: %d", stage, name, count)
				}
			}
			for name, snapshot := range map[string]routing.TargetEvidenceSnapshot{"live": entry.snapshot, "sealed": entry.completedPassive.snapshot} {
				count := 0
				for _, record := range snapshot.Records {
					for _, event := range record.Events {
						if event == originalEvents[0].Events[0] {
							count++
						}
					}
				}
				if count != 1 {
					t.Errorf("%s %s lost or changed exact typed A event: %d", stage, name, count)
				}
			}
			if events, adoptions := enhancementNonFlowRetainedCounts(store, failedFacts.AttemptID); events != 1 || adoptions != 1 {
				t.Errorf("%s durable A event/adoption changed: %d/%d", stage, events, adoptions)
			}
			row := scopedTransferReadForTest(t, svc, lease, clock.Load())
			if row.Transfer == nil || !slices.ContainsFunc(row.Transfer.Adoptions, func(a RuntimeEnhancementTargetTransferAdoption) bool {
				return reflect.DeepEqual(a, originalAdoptions[0])
			}) {
				t.Errorf("%s public read lost exact durable typed A adoption", stage)
			}
			if failed.acknowledgements != 1 || !reflect.DeepEqual(originalFailure, failed.facts) || !reflect.DeepEqual(binding, lease.Binding()) {
				t.Errorf("%s renewed or changed original A custody, facts, source or deadline", stage)
			}
		}
		assertOriginalFailure("after_original_A_ACK")

		// B uses the separate existing flow constructor. Its final receipt loses
		// Current only after its exact terminal event has really reached SQLite.
		b := scopedTransferOpened(t, learner, lease, query, clock, "distinct-terminal-B", query.Candidates[1].Identity, nil)
		scopedTransferWindow(t, learner, b, clock, 1, time.Second, 64<<10)
		terminal := scopedTransferNextFacts(b, clock, 2, time.Second, 1024)
		terminal.Kind, terminal.Windows[0].Terminal = "transport_closed", true
		originalTerminal := cloneScopedTransferFacts(terminal)
		beforeProgress := b.private.stream.Progress
		witness := &enhancementLearningTestWitness{lease: lease, current: true, facts: terminal}
		postPersistObserved := false
		witness.onCurrent = func() {
			for _, stored := range store.state.RuntimeScopedTargetCache.Entries {
				for _, record := range stored.Snapshot.Records {
					for _, event := range record.Events {
						if stored.Key == key && event.RequestID == terminal.AttemptID && event.AttemptID == terminal.AttemptID+":2" && event.ObservedAtUnixMS == terminal.ObservedAtUnixMS {
							postPersistObserved, witness.current = true, false
						}
					}
				}
			}
		}
		if result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness}); !postPersistObserved || err != ErrRuntimeEnhancementTargetLearning || result.Accepted != 0 ||
			!reflect.DeepEqual(beforeProgress, b.private.stream.Progress) || b.TerminalSettled() {
			t.Fatal("withdrawn original B gained cursor/terminal credit", result, err)
		}
		assertOriginalFailure("after_B_postpersist_withdrawal")
		entry := learner.private.cache.view.Load().entries[key]
		if !entry.nativeAuthenticated || entry.transferAuthenticated || entry.trial != nil || !reflect.DeepEqual(originalEvents, entry.snapshot.Records) {
			t.Fatal("B withdrawal changed A passive health or authenticated uncommitted B windows")
		}
		if health, usable := learner.Read(lease, query, clock.Load()); usable != originalUsable || health.Trial != nil || health.TransferComparison != nil || health.TransferCollectionPreference != nil {
			t.Fatal("B withdrawal changed A passive usability or supplied running transfer credit", health, usable, originalUsable)
		}

		// The SAME receipt retries within its original source window. No new
		// actor, callback, expiry, payload or native permission is manufactured.
		witness.onCurrent, witness.current = nil, true
		if result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness}); err != nil || result.Accepted != 1 ||
			!b.TerminalSettled() || b.private.stream.Progress.Windows != 2 || !reflect.DeepEqual(originalTerminal, witness.facts) || !lease.Current() || !learner.Current() {
			t.Fatal("same original B did not settle within its unchanged source window", result, err)
		}
		assertOriginalFailure("after_same_original_B_terminal_retry")
	})
}

func TestScopedTransferCompletedCheckpointExcludesConcurrentActiveWindowsAfterFinalFenceLoss(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, learner, lease, query, _, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	a := scopedTransferOpened(t, learner, lease, query, clock, "sealed-A", query.Candidates[1].Identity, nil)
	scopedTransferWindow(t, learner, a, clock, 1, time.Second, 32<<10)
	c := scopedTransferOpened(t, learner, lease, query, clock, "concurrent-active-C", query.Candidates[0].Identity, nil)
	scopedTransferWindow(t, learner, c, clock, 1, time.Second, 64<<10)
	if a.private.key != c.private.key || !c.Current() {
		t.Fatal("fixture did not admit concurrent same-key C")
	}
	// A closes after C:1; elapsed keeps the shared native clock monotonic.
	terminal := scopedTransferNextFacts(a, clock, 2, 2*time.Second, 1024)
	terminal.Kind = "transport_closed"
	terminal.Windows[0].Terminal = true
	if result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{
		&enhancementLearningTestWitness{lease: lease, current: true, facts: terminal},
	}); err != nil || result.Accepted != 1 || !a.TerminalSettled() || !c.Current() {
		t.Fatal("A terminal did not seal while C remained active", result, err)
	}
	facts := scopedTransferNextFacts(c, clock, 2, time.Second, 128<<10)
	before := cloneScopedTransferStream(&c.private.stream)
	binding := lease.Binding()
	witness := &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}
	postPersistObserved := false
	witness.onCurrent = func() {
		for _, entry := range store.state.RuntimeScopedTargetCache.Entries {
			if entry.Key != c.private.key {
				continue
			}
			for _, record := range entry.Snapshot.Records {
				for _, event := range record.Events {
					if event.AttemptID == "concurrent-active-C:2" && event.RequestID == "concurrent-active-C" && event.ObservedAtUnixMS == facts.ObservedAtUnixMS {
						postPersistObserved = true
						witness.current = false
					}
				}
			}
		}
	}
	result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	if !postPersistObserved || err != ErrRuntimeEnhancementTargetLearning || result.Accepted != 0 ||
		!reflect.DeepEqual(before, &c.private.stream) || c.TerminalSettled() {
		t.Fatal("late C:2 acquired window cursor/settlement credit", result, err)
	}
	if !lease.Current() || !learner.Current() || !reflect.DeepEqual(binding, lease.Binding()) {
		t.Fatal("only C witness loss changed source or permission")
	}
	health, usable := learner.Read(lease, query, clock.Load())
	if !usable || len(health.Health) != 1 || health.Health[0].Identity != query.Candidates[1].Identity ||
		health.Trial != nil || health.TransferComparison != nil || health.TransferCollectionPreference != nil {
		t.Fatal("completed A unavailable or active C became usable transfer health", health)
	}
	entry := learner.private.cache.view.Load().entries[a.private.key]
	if entry.transferAuthenticated || entry.trial != nil {
		t.Fatal("sealed A checkpoint retained concurrent C transfer custody")
	}
	eventsA := 0
	for _, record := range entry.snapshot.Records {
		for _, event := range record.Events {
			if event.RequestID != "sealed-A" || event.AttemptID != "sealed-A" && !strings.HasPrefix(event.AttemptID, "sealed-A:") {
				t.Fatal("A terminal checkpoint authenticated an unclosed concurrent stream", event.AttemptID)
			}
			if event.Key.Level == routing.TargetEvidenceBidirectional {
				eventsA++
			}
		}
	}
	if eventsA != 2 {
		t.Fatal("completed A events were changed or lost", eventsA)
	}
}

func TestScopedTransferNewTerminalCheckpointCannotAuthenticateReloadedRawHistory(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, learner, lease, query, _, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	a := scopedTransferOpened(t, learner, lease, query, clock, "raw-history-A", query.Candidates[1].Identity, nil)
	scopedTransferWindow(t, learner, a, clock, 1, time.Second, 32<<10)
	terminalA := scopedTransferNextFacts(a, clock, 2, 10*time.Millisecond, 1024)
	terminalA.Kind, terminalA.Windows[0].Terminal = "transport_closed", true
	if result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{
		&enhancementLearningTestWitness{lease: lease, current: true, facts: terminalA},
	}); err != nil || result.Accepted != 1 || !a.TerminalSettled() {
		t.Fatal("original A did not acquire exact terminal ACK", result, err)
	}
	key := a.private.key
	if learner.private.cache.view.Load().entries[key].completedPassive == nil {
		t.Fatal("original A did not seal its private checkpoint")
	}
	// This is the production raw loader, not a manually toggled auth bit.
	loaded := newRuntimeEnhancementTargetLearningStore(store.state.RuntimeScopedTargetCache).view.Load()
	learner.private.cache.view.Store(loaded)
	if entry := loaded.entries[key]; entry.nativeAuthenticated || entry.completedPassive != nil {
		t.Fatal("raw loading reconstructed original A private custody")
	}
	binding := lease.Binding()
	d := scopedTransferOpened(t, learner, lease, query, clock, "fresh-terminal-D", query.Candidates[0].Identity, nil)
	scopedTransferWindow(t, learner, d, clock, 1, time.Second, 64<<10)
	terminalD := scopedTransferNextFacts(d, clock, 2, 10*time.Millisecond, 1024)
	terminalD.Kind, terminalD.Windows[0].Terminal = "transport_closed", true
	if result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{
		&enhancementLearningTestWitness{lease: lease, current: true, facts: terminalD},
	}); err != nil || result.Accepted != 1 || !d.TerminalSettled() || d.private.key != key {
		t.Fatal("fresh same-key D did not acquire terminal ACK", result, err)
	}
	entry := learner.private.cache.view.Load().entries[key]
	if entry.completedPassive == nil || !lease.Current() || !learner.Current() || !reflect.DeepEqual(binding, lease.Binding()) {
		t.Fatal("fresh D checkpoint missing or independent source changed")
	}
	dEvents := 0
	for _, record := range entry.completedPassive.snapshot.Records {
		for _, event := range record.Events {
			if event.RequestID != "fresh-terminal-D" || event.AttemptID != "fresh-terminal-D" && !strings.HasPrefix(event.AttemptID, "fresh-terminal-D:") {
				t.Fatal("fresh D sealed unowned reloaded raw A history", event.AttemptID)
			}
			if event.Key.Level == routing.TargetEvidenceBidirectional {
				dEvents++
			}
		}
	}
	if dEvents != 2 {
		t.Fatal("D exact completed passive windows missing", dEvents)
	}
	retained := map[string]bool{}
	for _, raw := range store.state.RuntimeScopedTargetCache.Entries {
		for _, record := range raw.Snapshot.Records {
			for _, event := range record.Events {
				retained[event.RequestID] = true
			}
		}
	}
	if !retained["raw-history-A"] || !retained["fresh-terminal-D"] {
		t.Fatal("private sealing erased durable A/D diagnostics", retained)
	}
}

func TestScopedTransferWithdrawnFlowCannotReviveEvictedCompletedEvents(t *testing.T) {
	_, learner, lease, query, _, clock := enhancementLearningFixture(t)
	a := scopedTransferOpened(t, learner, lease, query, clock, "evicted-completed-A", query.Candidates[1].Identity, nil)
	scopedTransferWindow(t, learner, a, clock, 1, time.Second, 32<<10)
	terminal := scopedTransferNextFacts(a, clock, 2, 10*time.Millisecond, 1024)
	terminal.Kind, terminal.Windows[0].Terminal = "transport_closed", true
	if result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{
		&enhancementLearningTestWitness{lease: lease, current: true, facts: terminal},
	}); err != nil || result.Accepted != 1 || !a.TerminalSettled() {
		t.Fatal("actual original A terminal missing", result, err)
	}
	previous := learner.private.cache.view.Load()
	key := a.private.key
	if previous.entries[key].completedPassive == nil {
		t.Fatal("original private checkpoint missing")
	}
	// Storage-neutral retention boundary model: keep the same key/lease while
	// the next bounded ledger has evicted all A events. This is not Native proof.
	next := *previous
	next.entries = make(map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry, len(previous.entries))
	for k, entry := range previous.entries {
		next.entries[k] = entry
	}
	entry := next.entries[key]
	entry.snapshot.Records = nil
	next.entries[key] = entry
	withdrawn := scopedIngestWithdrawnView(previous, &next, map[runtimeEnhancementLearningKey]struct{}{key: {}})
	learner.private.cache.view.Store(withdrawn)
	if entry := withdrawn.entries[key]; entry.nativeAuthenticated || entry.completedPassive != nil || len(entry.snapshot.Records) != 0 {
		t.Fatal("same-key withdrawal revived evicted completed A facts")
	}
	if _, usable := learner.Read(lease, query, clock.Load()); usable {
		t.Fatal("evicted A became usable health")
	}
}

func TestScopedTransferMixedBatchPublishesOnlyWitnessesWithFinalNativeCustody(t *testing.T) {
	_, l, lease, q, _, clock := enhancementLearningFixture(t)
	f := scopedTransferOpened(t, l, lease, q, clock, "same-batch-stream", q.Candidates[0].Identity, nil)
	scopedTransferWindow(t, l, f, clock, 1, time.Second, 128<<10)
	second := scopedTransferNextFacts(f, clock, 2, time.Second, 128<<10)
	third := cloneScopedTransferFacts(second)
	last := second.Windows[0]
	third.Windows = []RuntimeEnhancementTransferWindow{{Sequence: 3, StartedUnixNS: last.ObservedUnixNS, ObservedUnixNS: last.ObservedUnixNS + int64(time.Second), ElapsedNS: int64(time.Second),
		UploadStartBytes: last.UploadEndBytes, UploadEndBytes: last.UploadEndBytes + 100, DownloadStartBytes: last.DownloadEndBytes, DownloadEndBytes: last.DownloadEndBytes + 128<<10}}
	third.ObservedUnixNS = third.Windows[0].ObservedUnixNS
	third.ObservedAtUnixMS = third.ObservedUnixNS / 1_000_000
	clock.Store(third.ObservedAtUnixMS)
	w1 := &enhancementLearningTestWitness{lease: lease, current: true, facts: second}
	w2 := &enhancementLearningTestWitness{lease: lease, current: true, facts: third}
	calls := 0
	w2.onCurrent = func() {
		calls++
		if calls == 2 {
			w2.current = false
		}
	}
	r, e := l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w1, w2})
	if e != nil || r.Accepted != 1 || r.Ignored != 1 || f.private.stream.Progress.Windows != 2 || f.private.stream.Last.Transfer.Windows[len(f.private.stream.Last.Transfer.Windows)-1].Sequence != 2 {
		t.Fatal("rejected same-flow witness contaminated accepted staging", r, e)
	}
	entry := l.private.cache.view.Load().entries[f.private.key]
	if entry.transfer != nil {
		t.Fatal("ignored third window qualified a durable transfer sample")
	}
	w2.onCurrent = nil
	w2.current = true
	r, e = l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w2})
	if e != nil || r.Accepted != 1 || f.private.stream.Progress.Windows != 3 || l.private.cache.view.Load().entries[f.private.key].transfer == nil {
		t.Fatal("rejected native third window was not independently retryable", r, e)
	}
}

func TestScopedTransferCancellationAfterVerifiedStopSuspendsOnlyOriginalAllowanceAndRetriesExactFact(t *testing.T) {
	_, l, lease, q, _, clock := enhancementLearningFixture(t)
	scopedTransferThree(t, l, lease, q, clock, "cancel-stop-baseline", q.Candidates[0].Identity, nil, 64<<10)
	h, _ := l.Read(lease, q, clock.Load())
	if h.Trial == nil {
		t.Fatal("missing genuine trial")
	}
	m := h.Trial.Metadata()
	f := scopedTransferOpened(t, l, lease, q, clock, "cancel-verified-stop", q.Candidates[1].Identity, h.Trial)
	for seq := int64(1); seq <= 2; seq++ {
		scopedTransferWindow(t, l, f, clock, seq, 4*time.Second, 1)
	}
	facts := scopedTransferNextFacts(f, clock, 3, 4*time.Second, 1)
	before := runtimeEnhancementTargetCacheStateFromView(l.private.cache.view.Load())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w := &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}
	calls := 0
	w.onCurrent = func() {
		calls++
		if calls == 2 {
			cancel()
		}
	}
	if r, e := l.Ingest(ctx, []RuntimeEnhancementTargetOutcomeWitness{w}); e == nil || r.Accepted != 0 || h.Trial.Current() || h.Trial.Metadata() != m ||
		!f.Current() || f.private.stream.Progress.Windows != 2 || !reflect.DeepEqual(before, runtimeEnhancementTargetCacheStateFromView(l.private.cache.view.Load())) {
		t.Fatal("verified stop cancellation left old credit active, rewrote ledger, or revoked existing body", r, e)
	}
	w.onCurrent = nil
	if r, e := l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w}); e != nil || r.Accepted != 1 || l.private.cache.view.Load().entries[f.private.key].transfer.Decision.TrialStoppedBy == nil || h.Trial.Metadata() != m {
		t.Fatal("cancelled verified observation could not retry exactoriginalstop without renewal", r, e)
	}
}

// This fixture exercises the Core trusted port. Its immutable windows model
// native observations; it does not establish native socket or device evidence.
func scopedTransferRetainedTailForTest(flow *RuntimeEnhancementTargetFlow, count int) RuntimeEnhancementTargetOutcome {
	facts := cloneScopedTransferFacts(flow.private.facts)
	facts.Flow, facts.Kind = flow, "transport_closed"
	start, up, down := facts.StartedUnixNS, int64(0), int64(0)
	for i := 0; i < count; i++ {
		elapsed, uploaded, downloaded := int64(time.Second), int64(100), int64(64<<10)
		if i == count-1 {
			elapsed, uploaded, downloaded = int64(10*time.Millisecond), 0, 0
		}
		facts.Windows = append(facts.Windows, RuntimeEnhancementTransferWindow{Sequence: int64(i + 1), StartedUnixNS: start, ObservedUnixNS: start + elapsed, ElapsedNS: elapsed,
			UploadStartBytes: up, UploadEndBytes: up + uploaded, DownloadStartBytes: down, DownloadEndBytes: down + downloaded, Terminal: i == count-1})
		start, up, down = start+elapsed, up+uploaded, down+downloaded
	}
	facts.ObservedUnixNS, facts.ObservedAtUnixMS = start, start/1_000_000
	return facts
}

func TestScopedTransferDownloadFinishingBeforeIdleCloseRetainsMeasuredRate(t *testing.T) {
	_, learner, lease, query, _, clock := enhancementLearningFixture(t)
	flow := scopedTransferOpened(t, learner, lease, query, clock, "idle-keepalive", query.Candidates[0].Identity, nil)
	terminal := scopedTransferRetainedTailForTest(flow, 4)
	last := &terminal.Windows[3]
	last.ElapsedNS = int64(10 * time.Second)
	last.ObservedUnixNS = last.StartedUnixNS + last.ElapsedNS
	terminal.ObservedUnixNS, terminal.ObservedAtUnixMS = last.ObservedUnixNS, last.ObservedUnixNS/1_000_000
	clock.Store(terminal.ObservedAtUnixMS)
	got, err := learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{
		&enhancementLearningTestWitness{lease: lease, current: true, facts: terminal},
	})
	if err != nil || got.Accepted != 1 || !flow.TerminalSettled() {
		t.Fatal("terminal tail not settled", got, err)
	}
	entry := learner.private.cache.view.Load().entries[flow.private.key]
	if entry.transfer == nil || len(entry.transfer.Decision.Samples) != 1 {
		t.Fatal("a zero-byte keepalive interval discarded the preceding measured download")
	}
	sample := entry.transfer.Decision.Samples[0]
	if sample.Windows != 3 || sample.DownloadBytes != 3*(64<<10) || sample.ElapsedNS != int64(3*time.Second) ||
		sample.ObservedUnixNS != last.StartedUnixNS || flow.private.stream.Progress.IdleElapsedNS != last.ElapsedNS {
		t.Fatal("idle time entered the rate or changed its observation timestamp", sample, flow.private.stream.Progress)
	}
}

func TestScopedTransferTrustedTerminalTailRecoversOnlyRealLostWindowsOnce(t *testing.T) {
	for _, tc := range []struct {
		name    string
		before  [][]int
		missing bool
	}{
		{"all_progress_lost", nil, false},
		{"prefix_lost", [][]int{{2}}, true},
		{"middle_lost", [][]int{{0}, {2}}, true},
		{"last_progress_lost", [][]int{{0, 1}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, learner, lease, query, _, clock := enhancementLearningFixture(t)
			flow := scopedTransferOpened(t, learner, lease, query, clock, tc.name, query.Candidates[0].Identity, nil)
			terminal := scopedTransferRetainedTailForTest(flow, 4)
			binding, deadline := lease.Binding(), flow.private.positiveUntil
			ingest := func(facts RuntimeEnhancementTargetOutcome) RuntimeEnhancementTargetIngestResult {
				t.Helper()
				clock.Store(facts.ObservedAtUnixMS)
				result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: lease, current: true, facts: facts}})
				if err != nil || result.Accepted != 1 {
					t.Fatalf("trusted window carrier rejected: %+v %v", result, err)
				}
				return result
			}
			for _, indices := range tc.before {
				facts := cloneScopedTransferFacts(terminal)
				facts.Kind, facts.Windows = "transport_progress", nil
				for _, index := range indices {
					facts.Windows = append(facts.Windows, terminal.Windows[index])
				}
				facts.ObservedUnixNS = facts.Windows[len(facts.Windows)-1].ObservedUnixNS
				facts.ObservedAtUnixMS = facts.ObservedUnixNS / 1_000_000
				ingest(facts)
			}
			ingest(terminal)
			stream := &flow.private.stream
			entry := learner.private.cache.view.Load().entries[flow.private.key]
			if !flow.TerminalSettled() || flow.Current() || !reflect.DeepEqual(stream.Last.Transfer.Windows, terminal.Windows) ||
				stream.Progress.Windows != 4 || stream.Progress.DownloadBytes != 3*(64<<10) || stream.Progress.UploadBytes != 300 ||
				stream.Progress.ElapsedNS != int64(3*time.Second+10*time.Millisecond) || stream.Progress.FirstObservedUnixNS != terminal.Windows[0].StartedUnixNS ||
				stream.Progress.LastObservedUnixNS != terminal.ObservedUnixNS || stream.Progress.MissingWindows != tc.missing || !stream.Progress.Terminal {
				t.Fatal("terminal merge lost/duplicated a real window, inferred a gap, or missed durable ACK", stream.Progress)
			}
			if entry.transfer == nil || len(entry.transfer.Decision.Samples) != 1 || entry.transfer.Decision.Samples[0].Windows != 3 || entry.transfer.Decision.Samples[0].ElapsedNS != int64(3*time.Second) {
				t.Fatal("three real full windows did not qualify exactly once, or short terminal became a full window", entry.transfer)
			}
			before, version := cloneScopedTransferState(entry.transfer), svc.stateStore().versionLocked()
			originalHealth, err := json.Marshal(entry.snapshot)
			if err != nil {
				t.Fatal(err)
			}
			for _, record := range entry.snapshot.Records {
				for _, event := range record.Events {
					if event.ValidUntilUnixMS != deadline || event.ObservedAtUnixMS > terminal.ObservedAtUnixMS {
						t.Fatal("EOF reset the original positive flow deadline or observation time", event)
					}
				}
			}
			result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: lease, current: true, facts: terminal}})
			if err != nil || result.Accepted != 0 || result.Ignored != 1 || svc.stateStore().versionLocked() != version || !reflect.DeepEqual(before, learner.private.cache.view.Load().entries[flow.private.key].transfer) ||
				!reflect.DeepEqual(binding, lease.Binding()) || flow.private.positiveUntil != deadline {
				t.Fatal("duplicate terminal changed sample/credit/deadline or failed to retain original ACK", result, err)
			}
			finalHealth, _ := json.Marshal(learner.private.cache.view.Load().entries[flow.private.key].snapshot)
			if !slices.Equal(originalHealth, finalHealth) {
				t.Fatal("terminal replay changed original health events or renewed their deadlines")
			}
		})
	}
}

func TestScopedTransferTrustedTerminalTailKeepsRealGapsAndIdleWindows(t *testing.T) {
	for _, gap := range []bool{true, false} {
		name := "idle"
		if gap {
			name = "gap"
		}
		t.Run(name, func(t *testing.T) {
			_, learner, lease, query, _, clock := enhancementLearningFixture(t)
			flow := scopedTransferOpened(t, learner, lease, query, clock, "real-"+name, query.Candidates[0].Identity, nil)
			terminal := scopedTransferRetainedTailForTest(flow, 5)
			if !gap {
				// One real idle interval interrupts the continuous active suffix.
				for i := 1; i < len(terminal.Windows); i++ {
					terminal.Windows[i].UploadEndBytes -= 100
					terminal.Windows[i].DownloadEndBytes -= 64 << 10
					if i > 1 {
						terminal.Windows[i].UploadStartBytes -= 100
						terminal.Windows[i].DownloadStartBytes -= 64 << 10
					}
				}
			}
			first := cloneScopedTransferFacts(terminal)
			first.Kind, first.Windows = "transport_progress", slices.Clone(terminal.Windows[:1])
			first.ObservedUnixNS, first.ObservedAtUnixMS = first.Windows[0].ObservedUnixNS, first.Windows[0].ObservedUnixNS/1_000_000
			clock.Store(first.ObservedAtUnixMS)
			if result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: lease, current: true, facts: first}}); err != nil || result.Accepted != 1 {
				t.Fatal(result, err)
			}
			if gap {
				// Native did not retain sequence 2. Its terminal tail starts at 3.
				terminal.Windows = slices.Clone(terminal.Windows[2:])
			}
			clock.Store(terminal.ObservedAtUnixMS)
			if result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: lease, current: true, facts: terminal}}); err != nil || result.Accepted != 1 || !flow.TerminalSettled() {
				t.Fatal("valid nonqualifying terminal lost durable ACK", result, err)
			}
			stream := &flow.private.stream
			if _, qualified := qualifyRuntimeTransferSample(stream); qualified {
				t.Fatal("missing or idle interval was turned into continuous throughput")
			}
			if gap && (stream.Progress.Windows != 4 || !stream.Progress.MissingWindows || stream.Last.Transfer.Windows[1].Sequence != 3) ||
				!gap && (stream.Progress.Windows != 5 || stream.Progress.IdleWindows != 2 || stream.Progress.IdleElapsedNS != int64(time.Second+10*time.Millisecond)) {
				t.Fatal("real gap/idle history was lost or synthesized", stream.Progress)
			}
			if entry := learner.private.cache.view.Load().entries[flow.private.key]; entry.transfer != nil && len(entry.transfer.Decision.Samples) != 0 {
				t.Fatal("nonqualifying real terminal created a sample")
			}
		})
	}
}

func TestScopedTransferTrustedTerminalTailRejectsConflictOldAndUnclosedBackfill(t *testing.T) {
	_, learner, lease, query, _, clock := enhancementLearningFixture(t)
	flow := scopedTransferOpened(t, learner, lease, query, clock, "conflicting-tail", query.Candidates[0].Identity, nil)
	terminal := scopedTransferRetainedTailForTest(flow, 4)
	initial := cloneScopedTransferFacts(terminal)
	initial.Kind, initial.Windows = "transport_progress", slices.Clone(terminal.Windows[2:3])
	clock.Store(terminal.ObservedAtUnixMS)
	var stream runtimeTargetTransferStream
	first := cloneScopedTransferFacts(initial)
	first.Windows = slices.Clone(terminal.Windows[:1])
	if !observeScopedTransfer(flow.private, &stream, first, clock.Load()) || !observeScopedTransfer(flow.private, &stream, initial, clock.Load()) {
		t.Fatal("original trusted first/third windows rejected")
	}
	for name, change := range map[string]func(*RuntimeEnhancementTargetOutcome){
		"changed_overlap_elapsed": func(f *RuntimeEnhancementTargetOutcome) { f.Windows[2].ElapsedNS++ },
		"changed_overlap_time": func(f *RuntimeEnhancementTargetOutcome) {
			f.Windows[2].StartedUnixNS++
			f.Windows[1].ObservedUnixNS++
		},
		"changed_overlap_bytes": func(f *RuntimeEnhancementTargetOutcome) {
			f.Windows[2].DownloadStartBytes++
			f.Windows[1].DownloadEndBytes++
		},
		"not_terminal": func(f *RuntimeEnhancementTargetOutcome) {
			f.Kind, f.Windows[3].Terminal = "transport_progress", false
		},
		"old_carrier": func(f *RuntimeEnhancementTargetOutcome) {
			f.Kind, f.Windows = "transport_progress", slices.Clone(f.Windows[:2])
		},
		"same_last_sequence": func(f *RuntimeEnhancementTargetOutcome) {
			f.Kind, f.Windows = "transport_progress", slices.Clone(f.Windows[:3])
		},
		"different_flow":    func(f *RuntimeEnhancementTargetOutcome) { f.AttemptID += "-other" },
		"different_address": func(f *RuntimeEnhancementTargetOutcome) { f.RequestedAddress = "198.51.100.99" },
		"outside_original_deadline": func(f *RuntimeEnhancementTargetOutcome) {
			f.Windows[3].ObservedUnixNS = flow.private.positiveUntil * 1_000_000
		},
	} {
		t.Run(name, func(t *testing.T) {
			facts := cloneScopedTransferFacts(terminal)
			change(&facts)
			before := cloneScopedTransferStream(&stream)
			if observeScopedTransfer(flow.private, &stream, facts, max(clock.Load(), flow.private.positiveUntil)) || !reflect.DeepEqual(before, &stream) {
				t.Fatal("conflicting/old/unclosed/out-of-scope carrier changed stream")
			}
		})
	}
	if !observeScopedTransfer(flow.private, &stream, terminal, clock.Load()) || stream.Progress.Windows != 4 {
		t.Fatal("rejected carriers poisoned the unchanged real terminal tail")
	}
}

func TestScopedTransferTrustedTerminalTailRetainsEightWithoutRecountOrFalseGap(t *testing.T) {
	_, learner, lease, query, _, clock := enhancementLearningFixture(t)
	flow := scopedTransferOpened(t, learner, lease, query, clock, "bounded-real-tail", query.Candidates[0].Identity, nil)
	terminal := scopedTransferRetainedTailForTest(flow, 12)
	clock.Store(terminal.ObservedAtUnixMS)
	var stream runtimeTargetTransferStream
	for i := 0; i < 11; i++ {
		facts := cloneScopedTransferFacts(terminal)
		facts.Kind, facts.Windows = "transport_progress", slices.Clone(terminal.Windows[i:i+1])
		if !observeScopedTransfer(flow.private, &stream, facts, clock.Load()) {
			t.Fatalf("real progress %d rejected", i+1)
		}
	}
	terminal.Windows = slices.Clone(terminal.Windows[4:])
	if !observeScopedTransfer(flow.private, &stream, terminal, clock.Load()) || len(stream.Last.Transfer.Windows) != model.MaxRuntimeTransferWindows ||
		stream.Last.Transfer.Windows[0].Sequence != 5 || stream.Progress.Windows != 12 || stream.Progress.DownloadBytes != 11*(64<<10) || stream.Progress.MissingWindows ||
		stream.Progress.FirstObservedUnixNS != flow.private.facts.StartedUnixNS || stream.Progress.LastObservedUnixNS != terminal.ObservedUnixNS {
		t.Fatal("retention recounted old bytes, lost original first window, invented gap or exceeded eight", stream.Progress)
	}
	before := cloneScopedTransferStream(&stream)
	if observeScopedTransfer(flow.private, &stream, terminal, clock.Load()) || !reflect.DeepEqual(before, &stream) {
		t.Fatal("same bounded terminal counted old observations twice")
	}
}

func TestScopedTransferTrustedTerminalRecoveryNeverRefillsOriginalTrial(t *testing.T) {
	svc, learner, lease, query, _, clock := enhancementLearningFixture(t)
	var terminals []RuntimeEnhancementTargetOutcome
	for i := 0; i < 3; i++ {
		flow := scopedTransferOpened(t, learner, lease, query, clock, "tail-credit-"+string(rune('a'+i)), query.Candidates[0].Identity, nil)
		terminal := scopedTransferRetainedTailForTest(flow, 4)
		clock.Store(terminal.ObservedAtUnixMS)
		result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: lease, current: true, facts: terminal}})
		if err != nil || result.Accepted != 1 || !flow.TerminalSettled() {
			t.Fatal("independent original real-tail shape did not settle", result, err)
		}
		terminals = append(terminals, terminal)
	}
	health, ok := learner.Read(lease, query, clock.Load())
	if !ok || health.Trial == nil || health.TransferTrialPreference == nil || health.Trial.Metadata().MaxNewConnections != 3 {
		t.Fatal("three distinct terminal-recovered streams did not issue original finite allowance", health)
	}
	metadata, version := health.Trial.Metadata(), svc.stateStore().versionLocked()
	for _, terminal := range terminals {
		result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: lease, current: true, facts: terminal}})
		if err != nil || result.Accepted != 0 || result.Ignored != 1 {
			t.Fatal("old terminal replay was admitted", result, err)
		}
	}
	again, ok := learner.Read(lease, query, clock.Load())
	if !ok || again.Trial != health.Trial || again.Trial.Metadata() != metadata || svc.stateStore().versionLocked() != version ||
		len(learner.private.cache.view.Load().entries[terminals[0].Flow.private.key].transfer.Decision.Samples) != 3 {
		t.Fatal("duplicate old recovered windows refilled/reissued trial or counted samples again", again)
	}
}

func TestScopedTransferCompactedHealthCannotBlockARealTerminal(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, l, lease, q, _, clock := enhancementLearningFixtureWithStore(t, store)
	defer svc.Close()
	makeClose := func(i int) *enhancementLearningTestWitness {
		f := scopedTransferOpened(t, l, lease, q, clock, fmt.Sprintf("closing-%03d", i), q.Candidates[0].Identity, nil)
		x := scopedTransferRetainedTailForTest(f, 1)
		x.UploadBytes, x.DownloadBytes = 392, 1200
		x.Windows[0].UploadEndBytes, x.Windows[0].DownloadEndBytes = 392, 1200
		clock.Store(x.ObservedAtUnixMS + 1)
		return &enhancementLearningTestWitness{lease: lease, current: true, facts: x}
	}
	old := makeClose(0)
	key := old.facts.Flow.private.key
	newer := make([]RuntimeEnhancementTargetOutcomeWitness, 24)
	for i := range newer {
		newer[i] = makeClose(i + 1)
	}
	if got, err := l.IngestPending(t.Context(), newer); err != nil || got.Accepted != len(newer) {
		t.Fatal(got, err)
	}
	snapshot := cloneScopedCacheEvidence(l.private.cache.view.Load().entries[key].snapshot)
	if !slices.ContainsFunc(snapshot.Records, func(r routing.TargetEvidenceRecord) bool {
		return r.Key.Level == routing.TargetEvidenceBidirectional && r.DiscardThroughUnixMS >= old.facts.ObservedAtUnixMS
	}) {
		t.Fatal("fixture did not advance the exact path's health watermark")
	}
	events := []RuntimeEnhancementTargetOutcomeWitness{old}
	invalid := cloneScopedTransferFacts(old.facts)
	invalid.CandidateIdentity = "unrelated"
	if got, err := l.IngestPending(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: lease, current: true, facts: invalid}}); err != nil || got.Accepted != 0 || old.facts.Flow.TerminalSettled() {
		t.Fatal("invalid receipt was settled", got, err)
	}
	prior := learningCounts.compactedHealth.Load()
	if got, err := l.IngestPending(t.Context(), events); err != nil || got.Accepted != 1 || !old.facts.Flow.TerminalSettled() || learningCounts.compactedHealth.Load() <= prior {
		t.Fatal("late terminal was held for a permanently discarded health event", got, err)
	}
	if !reflect.DeepEqual(l.private.cache.view.Load().entries[key].snapshot, snapshot) {
		t.Fatal("late receipt modified newer health or its watermark")
	}
	if got, err := l.IngestPending(t.Context(), events); err != nil || got.Accepted != 0 {
		t.Fatal("replayed a settled receipt", got, err)
	}
	successor := makeClose(99)
	if got, err := l.IngestPending(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{successor}); err != nil || got.Accepted != 1 || !successor.facts.Flow.TerminalSettled() {
		t.Fatal("new receipt starved", got, err)
	}
}

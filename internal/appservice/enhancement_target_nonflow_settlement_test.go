package appservice

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

// Existing public Core consent and trusted-port witness controls only. These
// tests do NOT supply an actual Native actor/socket and are not phone proof.
type enhancementNonFlowSettlementWitness struct {
	*enhancementLearningTestWitness
	acknowledgements int
	onAcknowledge    func()
}

func (w *enhancementNonFlowSettlementWitness) AcknowledgeCommittedTargetObservation() {
	w.acknowledgements++
	if w.onAcknowledge != nil {
		w.onAcknowledge()
	}
}

func enhancementNonFlowSettlementFacts(lease *RuntimeEnhancementExecutionLease, q RuntimeEnhancementTargetQuery, now int64, id string) RuntimeEnhancementTargetOutcome {
	return RuntimeEnhancementTargetOutcome{Query: q, CandidateIdentity: q.Candidates[0].Identity, AttemptID: id, Kind: "adapter_error", ErrorKind: "proxy_connect_rejected",
		StartedAtUnixMS: now - 5, ObservedAtUnixMS: now, ElapsedMS: 5, Selection: &RuntimeEnhancementTargetSelectionFacts{RankBasis: "original_rule_preferred", ActualAttemptLane: "rank_selected", SelectedCandidateIdentity: q.Candidates[0].Identity}}
}

func enhancementNonFlowRetainedCounts(store *stateStore, id string) (events, adoptions int) {
	if store.state.RuntimeScopedTargetCache == nil {
		return
	}
	for _, entry := range store.state.RuntimeScopedTargetCache.Entries {
		for _, record := range entry.Snapshot.Records {
			for _, event := range record.Events {
				if event.AttemptID == id && event.RequestID == id && event.FailureCode == "proxy_connect_rejected" {
					events++
				}
			}
		}
		for _, adoption := range entry.Adoptions {
			if adoption.AttemptID == id && adoption.Stage == "adapter_error" && adoption.Selection.ActualAttemptLane == "rank_selected" {
				adoptions++
			}
		}
	}
	return
}

func TestEnhancementNonFlowSettlementACKRequiresExactDurableEventAndAdoption(t *testing.T) {
	svc, learner, lease, q, _, clock := enhancementLearningFixture(t)
	now := clock.Add(10)
	facts := enhancementNonFlowSettlementFacts(lease, q, now, "nonflow-accepted-original")
	w := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}}
	w.onAcknowledge = func() {
		events, adoptions := enhancementNonFlowRetainedCounts(svc.stateStore(), facts.AttemptID)
		if events != 1 || adoptions != 1 {
			t.Fatal("ACK preceded exact durable event/adoption", events, adoptions)
		}
	}
	result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w})
	if err != nil || result.Accepted != 1 || result.Ignored != 0 {
		t.Fatal("normal confirmed Core non-flow fact not accepted", result, err)
	}
	events, adoptions := enhancementNonFlowRetainedCounts(svc.stateStore(), facts.AttemptID)
	if events != 1 || adoptions != 1 || w.acknowledgements != 1 {
		t.Fatal("exact durable original non-flow receipt lacks one post-commit ACK", events, adoptions, w.acknowledgements)
	}
	for _, entry := range svc.stateStore().state.RuntimeScopedTargetCache.Entries {
		for _, adoption := range entry.Adoptions {
			if adoption.AttemptID == facts.AttemptID &&
				(adoption.CandidateIdentity != facts.CandidateIdentity || adoption.Selection != *facts.Selection || adoption.ObservedAtUnixMS != facts.ObservedAtUnixMS || adoption.UploadBytes != 0 || adoption.DownloadBytes != 0) {
				t.Fatal("durable ACK changed original exact failed-attempt adoption")
			}
		}
	}
}

func TestEnhancementNonFlowSettlementIgnoredCurrentFalseCannotACK(t *testing.T) {
	svc, learner, lease, q, _, clock := enhancementLearningFixture(t)
	facts := enhancementNonFlowSettlementFacts(lease, q, clock.Add(10), "nonflow-current-false")
	w := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: false, facts: facts}}
	result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w})
	events, adoptions := enhancementNonFlowRetainedCounts(svc.stateStore(), facts.AttemptID)
	if err != nil || result.Accepted != 0 || result.Ignored != 1 || w.acknowledgements != 0 || events != 0 || adoptions != 0 {
		t.Fatal("ignored original witness gained durable ACK", result, err, w.acknowledgements, events, adoptions)
	}
}

func TestEnhancementNonFlowSettlementCancelledOrFinalWithdrawnCannotACK(t *testing.T) {
	for _, mode := range []string{"cancelled", "final-current-withdrawn", "pre-commit-current-withdrawn"} {
		t.Run(mode, func(t *testing.T) {
			svc, learner, lease, q, _, clock := enhancementLearningFixture(t)
			facts := enhancementNonFlowSettlementFacts(lease, q, clock.Add(10), "nonflow-no-ack-"+mode)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			w := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}}
			calls := 0
			w.onCurrent = func() {
				calls++
				if mode == "pre-commit-current-withdrawn" && calls == 3 {
					w.current = false
				}
				if calls == 2 {
					if mode == "cancelled" {
						cancel()
					} else if mode == "final-current-withdrawn" {
						w.current = false
					}
				}
			}
			result, err := learner.Ingest(ctx, []RuntimeEnhancementTargetOutcomeWitness{w})
			if mode == "cancelled" && err == nil {
				t.Fatal("cancelled original batch reported success")
			}
			events, adoptions := enhancementNonFlowRetainedCounts(svc.stateStore(), facts.AttemptID)
			if result.Accepted != 0 || w.acknowledgements != 0 || events != 0 || adoptions != 0 {
				t.Fatal("cancelled/withdrawn original fact gained ACK or durable event", result, err, w.acknowledgements, events, adoptions)
			}
		})
	}
}

func TestEnhancementNonFlowSettlementSQLiteFailureCannotACKAndExactRetryCan(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, learner, lease, q, _, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	facts := enhancementNonFlowSettlementFacts(lease, q, clock.Add(10), "nonflow-real-sqlite-retry")
	w := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}}
	before, version := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache), store.versionLocked()
	db := store.runtimeHistory.(*sqliteRuntimeHistoryStore).db
	if _, err := db.Exec("CREATE TRIGGER fail_nonflow_settlement BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT,'nonflow settlement write failed'); END"); err != nil {
		t.Fatal(err)
	}
	result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w})
	if err == nil || result.Accepted != 0 || w.acknowledgements != 0 || store.versionLocked() != version || !reflect.DeepEqual(before, store.state.RuntimeScopedTargetCache) {
		t.Fatal("failed actual SQLite write ACKed or published partial non-flow facts", result, err, w.acknowledgements)
	}
	if _, err := db.Exec("DROP TRIGGER fail_nonflow_settlement"); err != nil {
		t.Fatal(err)
	}
	result, err = learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w})
	events, adoptions := enhancementNonFlowRetainedCounts(store, facts.AttemptID)
	if err != nil || result.Accepted != 1 || w.acknowledgements != 1 || events != 1 || adoptions != 1 {
		t.Fatal("same original SQL receipt failed to commit and ACK once", result, err, w.acknowledgements, events, adoptions)
	}
}

func TestEnhancementNonFlowSettlementExactDuplicateACKDoesNotGrowEvidence(t *testing.T) {
	svc, learner, lease, q, _, clock := enhancementLearningFixture(t)
	facts := enhancementNonFlowSettlementFacts(lease, q, clock.Add(10), "nonflow-original-duplicate")
	first := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}}
	if result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{first}); err != nil || result.Accepted != 1 {
		t.Fatal(result, err)
	}
	duplicate := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}}
	version := svc.stateStore().versionLocked()
	result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{duplicate})
	events, adoptions := enhancementNonFlowRetainedCounts(svc.stateStore(), facts.AttemptID)
	if err != nil || events != 1 || adoptions != 1 || first.acknowledgements != 1 || duplicate.acknowledgements != 1 || svc.stateStore().versionLocked() != version {
		t.Fatal("exact durable duplicate lacked ACK or inflated original evidence", result, err, events, adoptions, first.acknowledgements, duplicate.acknowledgements)
	}
	if facts.Selection.RankBasis != string(routing.RoutePlanReasonOriginalPreferred) {
		t.Fatal("fixture changed original failure provenance")
	}
}

func TestEnhancementNonFlowSettlementBoundedTruncationCannotACKUnretainedRows(t *testing.T) {
	svc, learner, lease, q, _, clock := enhancementLearningFixture(t)
	now := clock.Add(100)
	rows := make([]RuntimeEnhancementTargetOutcomeWitness, 0, 32)
	witnesses := make([]*enhancementNonFlowSettlementWitness, 0, 32)
	for i := 0; i < 32; i++ {
		facts := enhancementNonFlowSettlementFacts(lease, q, now-int64(31-i), fmt.Sprintf("nonflow-bounded-%d", i))
		w := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}}
		rows, witnesses = append(rows, w), append(witnesses, w)
	}
	result, err := learner.Ingest(context.Background(), rows)
	if err != nil || result.Accepted != 32 {
		t.Fatal("legitimate bounded input batch", result, err)
	}
	acknowledged, unretained := 0, 0
	for _, w := range witnesses {
		events, adoptions := enhancementNonFlowRetainedCounts(svc.stateStore(), w.facts.AttemptID)
		if events == 1 && adoptions == 1 {
			if w.acknowledgements != 1 {
				t.Fatal("exact retained bounded row lacked ACK")
			}
			acknowledged++
		} else {
			if w.acknowledgements != 0 {
				t.Fatal("accepted count ACKed a pruned event or adoption")
			}
			unretained++
		}
	}
	if acknowledged == 0 || unretained == 0 {
		t.Fatal("fixture did not exercise both retained and bounded-out facts", acknowledged, unretained)
	}
}

func TestEnhancementNonFlowSettlementPostCommitWithdrawalKeepsRawHistoryWithoutACK(t *testing.T) {
	svc, learner, lease, q, _, clock := enhancementLearningFixture(t)
	facts := enhancementNonFlowSettlementFacts(lease, q, clock.Add(10), "nonflow-postcommit-withdrawn")
	w := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}}
	calls := 0
	w.onCurrent = func() {
		calls++
		if calls == 4 {
			w.current = false
		}
	}
	result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w})
	events, adoptions := enhancementNonFlowRetainedCounts(svc.stateStore(), facts.AttemptID)
	if err == nil || result.Accepted != 0 || events != 1 || adoptions != 1 || w.acknowledgements != 0 {
		t.Fatal("post-commit source loss became ACK or erased original raw history", result, err, events, adoptions, w.acknowledgements)
	}
	for _, entry := range learner.private.cache.view.Load().entries {
		if entry.nativeAuthenticated {
			t.Fatal("uncertain/source-withdrawn history remained positive")
		}
	}
}

func TestEnhancementNonFlowSettlementSameCarrierRetryReauthenticatesExactInertFacts(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, learner, lease, query, _, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	now := clock.Add(10)
	facts := enhancementNonFlowSettlementFacts(lease, query, now, "nonflow-same-carrier-postpersist")
	originalFacts := cloneScopedTransferFacts(facts)
	key, valid := learner.private.key(lease, query, now)
	if !valid {
		t.Fatal("original public grant did not authorize the target key")
	}
	witness := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{
		lease: lease, current: true, facts: facts,
	}}
	postPersistObserved := false
	witness.onCurrent = func() {
		// This exact raw event/adoption is absent before the original commit.
		// Withdraw only when an original post-persist Current sees both; no
		// call-count oracle, sleep, replacement carrier or production hook.
		events, adoptions := enhancementNonFlowRetainedCounts(store, facts.AttemptID)
		if events == 1 && adoptions == 1 {
			postPersistObserved = true
			witness.current = false
		}
	}
	result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	events, adoptions := enhancementNonFlowRetainedCounts(store, facts.AttemptID)
	if !postPersistObserved || err != ErrRuntimeEnhancementTargetLearning || result.Accepted != 0 ||
		events != 1 || adoptions != 1 || witness.acknowledgements != 0 || store.durabilityUncertain {
		t.Fatal("post-persist temporary withdrawal did not retain inert exact facts without ACK", result, err, events, adoptions, witness.acknowledgements)
	}
	view := learner.private.cache.view.Load()
	entry, found := view.entries[key]
	if !found || entry.nativeAuthenticated || entry.transferAuthenticated || entry.trial != nil || !lease.Current() || !learner.Current() {
		t.Fatal("withdrawal minted health/trial or changed the independently current source")
	}
	rawBefore := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	if rawBefore == nil || len(rawBefore.Entries) != 1 || rawBefore.Entries[0].Key != key {
		t.Fatal("first commit did not retain exactly the original target history")
	}
	originalBinding := lease.Binding()

	// The same sealed carrier becomes current again within its ORIGINAL window.
	// Its facts, identity, observation/start times and producer expiry stay fixed.
	witness.onCurrent = nil
	witness.current = true
	retryNow := clock.Add(10)
	if retryNow >= originalBinding.ValidUntilUnixMS {
		t.Fatal("test retry escaped the original source deadline")
	}
	_, err = learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	events, adoptions = enhancementNonFlowRetainedCounts(store, facts.AttemptID)
	if err != nil || events != 1 || adoptions != 1 || witness.acknowledgements != 1 || store.durabilityUncertain {
		t.Fatal("same current carrier retry did not settle exactly one original raw fact", err, events, adoptions, witness.acknowledgements)
	}
	if !reflect.DeepEqual(originalFacts, witness.facts) || !reflect.DeepEqual(originalBinding, lease.Binding()) || !lease.Current() || !learner.Current() {
		t.Fatal("retry changed the sealed original facts or independently current permission")
	}
	rawAfter := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	if rawAfter == nil || len(rawAfter.Entries) != 1 {
		t.Fatal("same-carrier retry created unrelated history")
	}
	before, after := rawBefore.Entries[0], rawAfter.Entries[0]
	if before.Key != after.Key || !reflect.DeepEqual(before.Candidates, after.Candidates) ||
		!reflect.DeepEqual(before.Snapshot.Scope, after.Snapshot.Scope) || before.Snapshot.ScopeEpoch != after.Snapshot.ScopeEpoch ||
		!reflect.DeepEqual(before.Snapshot.Paths, after.Snapshot.Paths) || !reflect.DeepEqual(before.Snapshot.Records, after.Snapshot.Records) ||
		!reflect.DeepEqual(before.Adoptions, after.Adoptions) || !reflect.DeepEqual(rawBefore.Barriers, rawAfter.Barriers) ||
		!reflect.DeepEqual(rawBefore.Saved, rawAfter.Saved) || rawBefore.DiscardThroughUnixMS != rawAfter.DiscardThroughUnixMS {
		t.Fatal("retry renewed or changed original raw contents, producer times, expiry or isolation")
	}
	entry, found = learner.private.cache.view.Load().entries[key]
	if !found || !entry.nativeAuthenticated || entry.transferAuthenticated || entry.trial != nil || len(entry.chainCaptures) != 0 {
		t.Fatal("same current original carrier did not restore dial authentication without reviving transfer custody")
	}
	reason := ""
	learner.readWithReason(lease, query, retryNow, &reason)
	if reason == "native_unauthenticated" || reason == "entry_missing" {
		t.Fatal("settled same-carrier raw fact remained unauthenticated", reason)
	}
}

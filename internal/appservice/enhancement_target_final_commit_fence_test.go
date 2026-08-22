package appservice

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Native terminal delivery is asynchronous and may retry an unacknowledged
// carrier after a control-lane budget expires. Match that contract without
// relaxing either the real budget or the original source/evidence deadlines.
func scopedTransferSettleOriginalTerminalForTest(t *testing.T, learner *RuntimeEnhancementTargetLearner,
	flow *RuntimeEnhancementTargetFlow, witness *enhancementLearningTestWitness) {
	t.Helper()
	originalFacts := cloneScopedTransferFacts(witness.Facts())
	originalStream := cloneScopedTransferStream(&flow.private.stream)
	originalBinding := witness.Lease().Binding()
	originalDeadline, originalNative, originalTrial := flow.private.positiveUntil, flow.private.native, flow.private.trial
	for attempt := 0; attempt < 3; attempt++ {
		before := scopedTransferIngestDiagnosticForTest(flow)
		started := time.Now()
		result, err := learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{witness})
		elapsed := time.Since(started)
		if err == nil && result.Accepted == 1 && result.Ignored == 0 && flow.TerminalSettled() {
			return
		}
		// A generic unavailable label, fast contention, native loss or changed
		// facts is never retry permission. The original wall-time budget must
		// actually be exhausted and every original carrier fence must survive.
		retryable := elapsed >= runtimeEnhancementCollectionBudget &&
			(err == ErrRuntimeEnhancementTargetLearning || errors.Is(err, context.DeadlineExceeded)) &&
			result == (RuntimeEnhancementTargetIngestResult{}) && !flow.TerminalSettled() &&
			reflect.DeepEqual(originalFacts, witness.Facts()) && reflect.DeepEqual(originalStream, &flow.private.stream) &&
			reflect.DeepEqual(originalBinding, witness.Lease().Binding()) && witness.Lease() == flow.private.lease &&
			flow.private.positiveUntil == originalDeadline && flow.private.native == originalNative && flow.private.trial == originalTrial &&
			witness.Current() && flow.Current() && witness.Lease().Current() && learner.Current()
		if !retryable || attempt == 2 {
			t.Fatalf("original terminal did not settle (attempt %d, elapsed %s, budget %s, logical now %d, original deadline %d): %+v %v; diagnostic before=%+v after=%+v",
				attempt+1, elapsed, runtimeEnhancementCollectionBudget, learner.private.clock().UnixMilli(), originalDeadline,
				result, err, before, scopedTransferIngestDiagnosticForTest(flow))
		}
		t.Logf("original terminal exceeded %s control budget; retrying exact unacknowledged carrier without advancing clock or deadline", runtimeEnhancementCollectionBudget)
	}
}

func TestScopedTransferOriginalTerminalRetriesOnlyExhaustedIngestBudget(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, learner, lease, query, _, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	flow := scopedTransferOpened(t, learner, lease, query, clock, "original-terminal-budget", query.Candidates[0].Identity, nil)
	for seq := int64(1); seq <= 2; seq++ {
		scopedTransferWindow(t, learner, flow, clock, seq, time.Second, 64<<10)
	}
	facts := scopedTransferNextFacts(flow, clock, 3, time.Second, 64<<10)
	facts.Kind, facts.Windows[0].Terminal = "transport_closed", true
	witness := &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}
	originalBinding, originalDeadline := lease.Binding(), flow.private.positiveUntil
	commits := 0
	store.coreState.gcClock = func() time.Time {
		commits++
		if commits == 1 {
			// Deterministic slow first SQLite transaction, beyond the unchanged
			// production Ingest budget. Subsequent delivery uses the same fact.
			time.Sleep(runtimeEnhancementCollectionBudget + time.Millisecond)
		}
		return time.Now()
	}
	scopedTransferSettleOriginalTerminalForTest(t, learner, flow, witness)
	store.coreState.gcClock = nil
	entry := learner.private.cache.view.Load().entries[flow.private.key]
	if commits != 2 || !reflect.DeepEqual(facts, witness.Facts()) || clock.Load() != facts.ObservedAtUnixMS ||
		!reflect.DeepEqual(originalBinding, lease.Binding()) || originalDeadline != flow.private.positiveUntil ||
		entry.transfer == nil || len(entry.transfer.Decision.Samples) != 1 || flow.private.stream.Progress.Windows != 3 {
		t.Fatal("budget retry changed delivery, evidence or logical time", commits, witness.Facts(), clock.Load())
	}
}

// The qualification certificate is a second actual SQLite transaction after
// raw diagnostics. It cannot acknowledge the native terminal using only the
// live-source check that preceded that transaction.
func TestScopedTransferQualificationCommitRequiresFinalNativeAndContextFence(t *testing.T) {
	for _, loss := range []string{"cancelled", "native_witness_lost"} {
		t.Run(loss, func(t *testing.T) {
			svc, learner, lease, query, _, clock, _ := enhancementQualifiedFixture(t)
			t.Cleanup(func() { _ = svc.Close() })
			store := svc.stateStore()
			flow := scopedTransferOpened(t, learner, lease, query, clock, "qualification-final-"+loss, query.Candidates[0].Identity, nil)
			for seq := int64(1); seq <= 2; seq++ {
				scopedTransferWindow(t, learner, flow, clock, seq, time.Second, 64<<10)
			}
			facts := scopedTransferNextFacts(flow, clock, 3, time.Second, 64<<10)
			facts.Kind, facts.Windows[0].Terminal = "transport_closed", true
			witness := &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}
			beforeStream, beforeDeadline := cloneScopedTransferStream(&flow.private.stream), flow.private.positiveUntil
			beforeVersion := store.versionLocked()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			commits := 0
			store.coreState.gcClock = func() time.Time {
				commits++
				if commits == 2 {
					if loss == "cancelled" {
						cancel()
					} else {
						witness.current = false
					}
				}
				return time.Now()
			}
			result, err := learner.Ingest(ctx, []RuntimeEnhancementTargetOutcomeWitness{witness})
			store.coreState.gcClock = nil
			if commits != 2 || store.versionLocked().Generation != beforeVersion.Generation+2 {
				t.Fatal("did not exercise two actual committed SQLite transactions", commits, store.versionLocked(), beforeVersion)
			}
			if err == nil || result.Accepted != 0 || flow.TerminalSettled() || !reflect.DeepEqual(beforeStream, &flow.private.stream) {
				t.Fatal("qualification write acknowledged a terminal after cancellation/native loss", result, err, flow.TerminalSettled())
			}
			// Retry the same native carrier and bytes, with no clock, cursor,
			// source or expiry renewal. A historical certificate is not an ACK.
			witness.current = true
			result, err = learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{witness})
			if err != nil || result.Accepted != 1 || !flow.TerminalSettled() ||
				!reflect.DeepEqual(facts, witness.Facts()) || flow.private.positiveUntil != beforeDeadline {
				t.Fatal("exact original terminal lost retryability or changed its deadline", result, err)
			}
		})
	}
}

func TestScopedTransferCommittedQualificationAfterLostACKRemainsHistoricalOnReopen(t *testing.T) {
	for _, loss := range []string{"cancelled", "native_witness_lost"} {
		t.Run(loss, func(t *testing.T) {
			svc, learner, lease, query, reader, clock, dir := enhancementQualifiedFixture(t)
			t.Cleanup(func() { _ = svc.Close() })
			store := svc.stateStore()
			flow := scopedTransferOpened(t, learner, lease, query, clock, "qualification-reopen-"+loss, query.Candidates[0].Identity, nil)
			for seq := int64(1); seq <= 2; seq++ {
				scopedTransferWindow(t, learner, flow, clock, seq, time.Second, 64<<10)
			}
			facts := scopedTransferNextFacts(flow, clock, 3, time.Second, 64<<10)
			facts.Kind, facts.Windows[0].Terminal = "transport_closed", true
			witness := &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			commits := 0
			store.coreState.gcClock = func() time.Time {
				commits++
				if commits == 2 {
					if loss == "cancelled" {
						cancel()
					} else {
						witness.current = false
					}
				}
				return time.Now()
			}
			got, err := learner.Ingest(ctx, []RuntimeEnhancementTargetOutcomeWitness{witness})
			store.coreState.gcClock = nil
			if commits != 2 || err == nil || got.Accepted != 0 || flow.TerminalSettled() {
				t.Fatal("lost post-qualification ACK fence was not exercised", commits, got, err)
			}
			original := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
			if len(original.Entries) != 1 || original.Entries[0].PassiveQualification == nil {
				t.Fatal("successful historical qualification commit was not retained")
			}
			profile := lease.Binding().ProfileID
			if err := svc.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := newFileStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			fresh := newServiceWithStore(reopened)
			t.Cleanup(func() { _ = fresh.Close() })
			if !reflect.DeepEqual(original, reopened.state.RuntimeScopedTargetCache) || flow.TerminalSettled() || flow.Current() || lease.Current() {
				t.Fatal("reopen rewrote history or revived the original unacknowledged carrier")
			}
			raw := newRuntimeEnhancementTargetLearningStore(reopened.state.RuntimeScopedTargetCache).view.Load()
			for _, entry := range raw.entries {
				if entry.nativeAuthenticated || entry.transferAuthenticated || entry.trial != nil || entry.completedPassive != nil || entry.nativeAuthenticationOrigin != nativeAuthenticationRawLoad {
					t.Fatal("disk history restored process-local authentication/custody")
				}
			}
			now := time.UnixMilli(clock.Load() + 1000)
			enhancementResumeAdmit(t, fresh, profile, reader, now)
			request := enhancementCollectionRequest(t, fresh, profile)
			request.NetworkContext.StableUnderlaySHA256 = "sha256:" + strings.Repeat("4", 64)
			collection, err := fresh.prepareRuntimeEnhancementExecutionCollection(t.Context(), request, func() time.Time { return now })
			if err != nil || len(collection.Leases()) != 1 || !collection.Leases()[0].private.anchor.ResumedConsent {
				t.Fatal("fresh original consent was not independently revalidated", err)
			}
			current, err := fresh.PrepareRuntimeEnhancementTargetLearning(t.Context(), collection)
			if err != nil {
				t.Fatal(err)
			}
			query.Candidates[0].Identity = "fresh/" + query.Candidates[0].Identity
			query.Candidates[1].Identity = "fresh/" + query.Candidates[1].Identity
			// A new native process has a new local DNS label. Only the fresh
			// trusted underlay proof may establish the same real DNS/network.
			query.DNSContextID = "fresh-native-dns-context"
			health, ok := current.Read(collection.Leases()[0], query, now.UnixMilli())
			if !ok || len(health.Health) == 0 || health.Trial != nil || health.TransferComparison != nil || health.TransferTrialPreference != nil ||
				health.ValidUntilUnixMS > flow.private.positiveUntil {
				t.Fatal("fresh stable-source projection lost historical health or restored custody/deadlines", health, ok)
			}
			if _, ok := current.Read(lease, query, now.UnixMilli()); ok {
				t.Fatal("original closed-store lease borrowed fresh source authority")
			}
			for _, change := range []string{"target", "candidate_semantics", "provider_proof"} {
				changed := query
				changed.Candidates = append([]routing.ScopedNativeRankCandidate(nil), query.Candidates...)
				switch change {
				case "target":
					changed.Target.Identity.Value = "another.example"
				case "candidate_semantics":
					changed.Candidates[0].SemanticSHA256 = "sha256:" + strings.Repeat("9", 64)
				case "provider_proof":
					changed.RuleProviderSemanticSHA256 = "sha256:" + strings.Repeat("9", 64)
				}
				if _, ok := current.Read(collection.Leases()[0], changed, now.UnixMilli()); ok {
					t.Fatal("historical qualification crossed a fresh identity boundary", change)
				}
			}
			for _, underlay := range []string{"", "sha256:" + strings.Repeat("9", 64)} {
				request.NetworkContext.StableUnderlaySHA256 = underlay
				other, err := fresh.prepareRuntimeEnhancementExecutionCollection(t.Context(), request, func() time.Time { return now })
				if err != nil || len(other.Leases()) != 1 {
					t.Fatal(err)
				}
				otherLearner, err := fresh.PrepareRuntimeEnhancementTargetLearning(t.Context(), other)
				if err != nil {
					t.Fatal(err)
				}
				if _, ok := otherLearner.Read(other.Leases()[0], query, now.UnixMilli()); ok {
					t.Fatal("missing/changed stable underlay warmed historical facts")
				}
			}
			if !reflect.DeepEqual(original, reopened.state.RuntimeScopedTargetCache) || flow.TerminalSettled() {
				t.Fatal("fresh historical projection rewrote original records or forged an ACK")
			}
		})
	}
}

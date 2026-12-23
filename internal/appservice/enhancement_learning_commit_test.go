package appservice

import (
	"context"
	"reflect"
	"testing"
	"time"
)

// Like a mobile terminal, this witness has an independent native source
// that can retire without a grant edit or a different Core generation.
type learningCloseWitness struct {
	*enhancementLearningTestWitness
	until   int64
	retired bool
}

func (w *learningCloseWitness) TerminalObservationRetryUntilUnixMS() int64 { return w.until }
func (w *learningCloseWitness) TerminalObservationPending() bool {
	return !w.retired && time.Now().UnixMilli() < w.until
}
func (w *learningCloseWitness) Current() bool {
	return w.enhancementLearningTestWitness.Current() && w.TerminalObservationPending()
}

func TestLearningLastPublicationFence(t *testing.T) {
	for _, mode := range []string{"steady", "cancel", "authorityABA", "networkHandoff"} {
		t.Run(mode, func(t *testing.T) {
			svc, learner, lease, q, _, clock, _ := enhancementQualifiedFixture(t)
			defer svc.Close()
			store := svc.stateStore()
			flow := scopedTransferOpened(t, learner, lease, q, clock, "native:final-receipt", q.Candidates[0].Identity, nil)
			for seq := int64(1); seq <= 2; seq++ {
				scopedTransferWindow(t, learner, flow, clock, seq, time.Second, 64<<10)
			}
			facts := scopedTransferNextFacts(flow, clock, 3, time.Second, 64<<10)
			facts.Kind, facts.Windows[0].Terminal = "transport_closed", true
			w := &learningCloseWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}, until: time.Now().Add(runtimeEnhancementCollectionBudget).UnixMilli()}
			before := cloneScopedTransferStream(&flow.private.stream)
			ctx, cancel := context.WithTimeout(t.Context(), runtimeEnhancementCollectionBudget)
			defer cancel()
			// Trigger loss after both real SQLite writes and their source checks.
			// Checking for an optional speed prior consults the clock but does not
			// issue a third transaction with this single completed sample.
			commits := 0
			store.coreState.gcClock = func() time.Time { commits++; return time.Now() }
			armed, observed := false, false
			w.onCurrent = func() {
				if commits == 2 {
					armed = true
				}
			}
			orig := learner.private.clock
			learner.private.clock = func() time.Time {
				if armed && !observed {
					observed = true
					switch mode {
					case "cancel":
						cancel()
					case "authorityABA":
						store.mu.Lock()
						guard := beginRuntimeEnhancementAuthorityMutationLocked(store)
						endRuntimeEnhancementAuthorityMutationLocked(store, guard)
						store.mu.Unlock()
					case "networkHandoff":
						w.retired = true
					}
				}
				return orig()
			}
			result, err := learner.IngestPending(ctx, []RuntimeEnhancementTargetOutcomeWitness{w})
			learner.private.clock = orig
			store.coreState.gcClock = nil
			if commits != 2 || !observed {
				t.Fatal("missing the optional prior boundary", commits, observed)
			}
			if mode == "steady" {
				if result.Accepted != 1 || err != nil || !flow.TerminalSettled() {
					t.Fatal("lost current close", result, err)
				}
				return
			}
			if err == nil || result.Accepted != 0 || flow.TerminalSettled() || !reflect.DeepEqual(before, &flow.private.stream) {
				t.Fatal("late loss published a cursor", result, err)
			}
			if len(store.state.RuntimeScopedTargetCache.Entries) != 1 || store.state.RuntimeScopedTargetCache.Entries[0].PassiveQualification == nil {
				t.Fatal("withdrawal erased historical proof")
			}
		})
	}
}

func TestLearningWriterBoundedByEarliestClose(t *testing.T) {
	svc, _, _, _, _, _ := enhancementLearningFixture(t)
	defer svc.Close()
	store := svc.stateStore()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	ctx, spent := ShareLearningWriterBackoff(ctx, 50*time.Millisecond)
	writer := newLearningWriter(ctx, store, true)
	early := time.Now().Add(8 * time.Millisecond).UnixMilli()
	for _, until := range []int64{early + 1000, early, early + 500, 0} {
		writer.observeClose(&learningCloseWitness{until: until})
	}
	if writer.closeUntil != early {
		t.Fatal("renewed a terminal deadline")
	}
	store.mu.Lock()
	err := writer.lock(store)
	store.mu.Unlock()
	if err != ErrRuntimeEnhancementObservationPending || !writer.closeExpired() || ctx.Err() != nil {
		t.Fatal("wrong deadline or cancellation", err, ctx.Err())
	}
	if err := writer.lock(store); err != ErrRuntimeEnhancementObservationPending {
		t.Fatal("idle writer accepted an expired close", err)
	}
	if spent() > 25*time.Millisecond || !store.mu.TryLock() {
		t.Fatal("leaked queue token or replenished retry")
	}
	store.mu.Unlock()
}

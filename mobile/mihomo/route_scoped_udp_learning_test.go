package mihomo

import (
	"context"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
)

// This decorator deliberately overrides the ordinary check and chain. The
// promoted private receipt method must not attest this different receiver.
type scopedDecoratedUDPReceipt struct{ *ScopedEnhancementUDPOutcome }

func (*scopedDecoratedUDPReceipt) Current() bool { return true }
func (w *scopedDecoratedUDPReceipt) Facts() appservice.RuntimeEnhancementTargetOutcome {
	f := w.ScopedEnhancementUDPOutcome.Facts()
	if f.Kind == "datagram_bidirectional" {
		f.AdapterChain = []string{"replacement"}
	}
	return f
}

func TestScopedUDPLearningBoundedProofRequiresOriginalAndCurrent(t *testing.T) {
	a := scopedUDPSettlementStart(t, 50403)
	original := a.releaseReply(t)
	matched := scopedUDPSettlementDrainExact(t, original)
	rows := DrainScopedEnhancementUDPObservations(64)
	if len(rows) != 1 || rows[0].Facts().Kind != "adapter_error" {
		t.Fatalf("expected concrete failed primary, got %d rows", len(rows))
	}
	failed := rows[0].(*ScopedEnhancementUDPOutcome)
	owners := []*ScopedEnhancementUDPOutcome{matched, failed}
	for _, w := range owners {
		kind, until := w.Facts().Kind, w.TerminalObservationRetryUntilUnixMS()
		operations.Lock()
		if _, ok := w.TargetDatagramProofForLearning(context.Background(), w, kind); ok {
			operations.Unlock()
			t.Fatal("ordinary check accepted a busy source", kind)
		}
		expired, cancel := context.WithTimeout(t.Context(), 3*time.Millisecond)
		_, ok := w.TargetDatagramProofForLearning(expired, w, kind)
		err := expired.Err()
		cancel()
		operations.Unlock()
		if ok || err != context.DeadlineExceeded || w.settled.Load() {
			t.Fatal("bounded check bypassed original deadline", kind, ok, err)
		}
		ctx, stop := context.WithTimeout(t.Context(), 25*time.Millisecond)
		operations.Lock()
		released := make(chan struct{})
		time.AfterFunc(time.Millisecond, func() { operations.Unlock(); close(released) })
		proof, ok := w.TargetDatagramProofForLearning(ctx, w, kind)
		<-released
		stop()
		if !ok || w.TerminalObservationRetryUntilUnixMS() != until || w.settled.Load() || w == matched && proof != scopedUDPExchange(original.Facts()) {
			t.Fatal("busy proof did not resume with its original facts and deadline", kind)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	decorated := []appservice.RuntimeEnhancementTargetOutcomeWitness{&scopedDecoratedUDPReceipt{matched}, &scopedDecoratedUDPReceipt{failed}}
	for _, parent := range []context.Context{ctx, context.Background()} {
		if result, err := a.learner.Ingest(parent, decorated); err != nil || result.Accepted != 0 || result.Ignored != 2 || matched.settled.Load() || failed.settled.Load() {
			t.Fatal("promoted proof admitted or settled a decorated receipt", result, err)
		}
	}
	if result, err := a.learner.Ingest(ctx, []appservice.RuntimeEnhancementTargetOutcomeWitness{matched, failed}); err != nil || result.Accepted != 2 || result.Ignored != 0 || !matched.settled.Load() || !failed.settled.Load() {
		t.Fatal("original private proofs failed after temporary contention", result, err)
	}
	scopedUDPActualRevoke(t, a.f, matched.Lease())
	for _, w := range owners {
		if _, valid := w.TargetDatagramProofForLearning(ctx, w, w.Facts().Kind); valid {
			t.Fatal("revoked grant retained proof", w.Facts().Kind)
		}
	}
	if a.origin.requests.Load() != 1 || a.relay.associations.Load() != 1 {
		t.Fatal("receipt verification repeated a datagram")
	}
}

func TestScopedUDPLearningBusyDrainRetainsOriginalForBackoff(t *testing.T) {
	a := scopedUDPSettlementStart(t, 50404)
	original := a.releaseReply(t)
	operations.Lock()
	rows := DrainScopedEnhancementUDPObservations(64)
	pending := ScopedEnhancementUDPObservationPending()
	operations.Unlock()
	if len(rows) != 0 || !pending {
		t.Fatal("busy drain lost original UDP observations", len(rows), pending)
	}
	scopedTCPOutcomeQueue.mu.Lock()
	hint := ScopedEnhancementUDPObservationPending()
	scopedTCPOutcomeQueue.mu.Unlock()
	if !hint {
		t.Fatal("busy queue was mistaken for an empty queue")
	}
	w := scopedUDPSettlementDrainExact(t, original)
	if w.native != original || w.TerminalObservationRetryUntilUnixMS() != original.Facts().ObservedAtUnixMS+500 || a.origin.requests.Load() != 1 {
		t.Fatal("the retry recreated or extended the original receipt")
	}
	DrainScopedEnhancementUDPObservations(64)
}

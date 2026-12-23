package appservice

import (
	"context"
	"testing"
	"time"
)

// A source that is busy on every one-shot check allows us to distinguish
// initial proof, pre/post-write checks, duplicate ACK and budget exhaustion.
type datagramBoundedTestWitness struct {
	*scopedDatagramTestWitness
	proofs, immediate int
	block             bool
}

func (w *datagramBoundedTestWitness) Current() bool { return false }
func (w *datagramBoundedTestWitness) CurrentForLearning(ctx context.Context, owner RuntimeEnhancementTargetOutcomeWitness) bool {
	deadline, bounded := ctx.Deadline()
	return owner == w && w.current && bounded && time.Until(deadline) <= runtimeEnhancementExecutionCheckBudget && ctx.Err() == nil
}
func (w *datagramBoundedTestWitness) TargetDatagramProofForLearning(ctx context.Context, owner RuntimeEnhancementTargetOutcomeWitness, kind string) (RuntimeEnhancementTargetDatagramExchange, bool) {
	if _, ok := ctx.Deadline(); !ok {
		w.immediate++
		return w.exchange, false
	}
	if !w.CurrentForLearning(ctx, owner) || kind != w.facts.Kind {
		return w.exchange, false
	}
	w.proofs++
	if w.block {
		<-ctx.Done()
	}
	return w.exchange, true
}

func TestScopedDatagramLearningAllExactChecksUseSharedBudget(t *testing.T) {
	f, source := scopedDatagramTest(t, false)
	w := &datagramBoundedTestWitness{scopedDatagramTestWitness: source}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	rows := []RuntimeEnhancementTargetOutcomeWitness{w}
	if r, err := f.learner.Ingest(ctx, rows); err != nil || r.Accepted != 1 || w.ack == nil || *w.ack != w.exchange || w.proofs < 3 || w.immediate != 0 {
		t.Fatal("an exact proof bypassed the bounded source check", r, err, w.proofs, w.immediate)
	}
	source.ack = nil
	before := w.proofs
	if r, err := f.learner.Ingest(ctx, rows); err != nil || r.Ignored != 1 || w.ack == nil || w.proofs-before < 2 || w.immediate != 0 {
		t.Fatal("durable duplicate did not repeat the original exact proof", r, err, w.proofs, w.immediate)
	}

	// Force one wait to consume the allowance. A late true result cannot
	// settle the original or grant another row a fresh waiting window.
	receipt := scopedDatagramReceipt{facts: cloneScopedTransferFacts(w.facts), exact: w.exchange}
	checks := newLearningSourceChecks(ctx)
	checks.left = 3 * time.Millisecond
	w.block = true
	if receipt.current(&checks, w) {
		t.Fatal("late exact proof was accepted")
	}
	w.block = false
	before = w.proofs
	if receipt.current(&checks, w) || w.proofs != before || w.immediate != 1 {
		t.Fatal("exact proof renewed a spent batch budget")
	}
	cancel()
	if receipt.current(&checks, w) || w.proofs != before || w.immediate != 1 {
		t.Fatal("cancelled batch called its source again")
	}
}

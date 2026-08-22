package netpilot

import (
	"context"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
)

// Orchestration negative model only: no Native actor, grant, lease, flow or
// positive Current exists. The ACK scalar models an eventual durable receipt;
// it cannot authorize traffic or prove the physical 6081 failure's root cause.
type scopedControllerNonFlowSettlementModel struct {
	acknowledged bool
}

func (*scopedControllerNonFlowSettlementModel) Current() bool { return false }
func (*scopedControllerNonFlowSettlementModel) Lease() *appservice.RuntimeEnhancementExecutionLease {
	return nil
}
func (*scopedControllerNonFlowSettlementModel) Facts() appservice.RuntimeEnhancementTargetOutcome {
	return appservice.RuntimeEnhancementTargetOutcome{Kind: "adapter_error"}
}
func (w *scopedControllerNonFlowSettlementModel) TargetObservationPending() bool {
	return !w.acknowledged
}

func TestScopedControllerNonFlowNilIngestWithoutACKKeepsExactOriginalRowAndBudget(t *testing.T) {
	c, service, _, _, _, _ := scopedControllerFixture(t)
	learner := &appservice.RuntimeEnhancementTargetLearner{}
	c.learner, c.service = learner, service
	w := &scopedControllerNonFlowSettlementModel{}
	drains, ingests := 0, 0
	var originalUntil time.Time
	c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return true }
	c.ports.drain = func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
		drains++
		if drains == 1 {
			return []appservice.RuntimeEnhancementTargetOutcomeWitness{w}
		}
		return nil
	}
	c.ports.ingest = func(_ context.Context, actual *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		ingests++
		if actual != learner || len(rows) != 1 || rows[0] != w || rows[0].Current() || rows[0].Lease() != nil || rows[0].Facts().Flow != nil {
			t.Fatal("non-authorizing model row or exact original learner was replaced")
		}
		if ingests == 2 {
			if c.pendingUntil != originalUntil {
				t.Fatal("unsettled original receipt gained a rebased retry budget")
			}
			w.acknowledged = true // Simulated durable ACK only, never authority.
		}
		return nil
	}
	if err := c.flush(context.Background(), service); err == nil || len(c.pending) != 1 || c.pending[0] != w || c.pendingLearner != learner || ingests != 1 {
		t.Fatal("nil ingestion without a per-row ACK discarded original non-flow receipt", err, len(c.pending), ingests)
	}
	originalUntil = c.pendingUntil
	if originalUntil.IsZero() || !w.TargetObservationPending() {
		t.Fatal("original retry budget or pending settlement missing")
	}
	if err := c.flush(context.Background(), service); err != nil || ingests != 2 || drains != 1 || len(c.pending) != 0 || w.TargetObservationPending() {
		t.Fatal("simulated exact durable ACK failed to clear only its original receipt", err, ingests, drains, len(c.pending))
	}
}

func TestScopedControllerNonFlowExpiredOriginalBudgetDropsWithoutAnotherIngest(t *testing.T) {
	c, service, _, _, _, _ := scopedControllerFixture(t)
	learner := &appservice.RuntimeEnhancementTargetLearner{}
	w := &scopedControllerNonFlowSettlementModel{}
	c.learner, c.service = learner, service
	c.pending, c.pendingLearner = []appservice.RuntimeEnhancementTargetOutcomeWitness{w}, learner
	c.pendingUntil = time.Now().Add(-time.Millisecond)
	ingests := 0
	c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return true }
	c.ports.drain = func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness { return nil }
	c.ports.ingest = func(context.Context, *appservice.RuntimeEnhancementTargetLearner, []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		ingests++
		return nil
	}
	if err := c.flush(context.Background(), service); err != nil || ingests != 0 || len(c.pending) != 0 || w.acknowledged {
		t.Fatal("expired original non-flow receipt was ingested, ACKed or retained", err, ingests, len(c.pending))
	}
}

func TestScopedControllerNonFlowNewLearnerCannotReceiveOldPendingReceipt(t *testing.T) {
	c, service, _, _, _, _ := scopedControllerFixture(t)
	old, current := &appservice.RuntimeEnhancementTargetLearner{}, &appservice.RuntimeEnhancementTargetLearner{}
	w := &scopedControllerNonFlowSettlementModel{}
	c.learner, c.service = current, service
	c.pending, c.pendingLearner, c.pendingUntil = []appservice.RuntimeEnhancementTargetOutcomeWitness{w}, old, time.Now().Add(time.Second)
	ingests := 0
	c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return true }
	c.ports.drain = func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness { return nil }
	c.ports.ingest = func(context.Context, *appservice.RuntimeEnhancementTargetLearner, []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		ingests++
		return nil
	}
	if err := c.flush(context.Background(), service); err != nil || ingests != 0 || len(c.pending) != 0 || w.acknowledged {
		t.Fatal("old non-flow receipt transferred to a new learner or gained synthetic ACK", err, ingests, len(c.pending))
	}
}

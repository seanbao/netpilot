package netpilot

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

// Exercise the worker's own panic boundary, not only the caller-context flush
// entry point. A failed control port must not strand its mutex or invent a new
// learner/deadline for the original opaque receipt.
func TestScopedControllerOwnedFlushPanicPreservesCustodyAndReleasesLane(t *testing.T) {
	c, service, _, _, _, _ := scopedControllerFixture(t)
	owned := &native.ScopedEnhancementExecutionCollection{}
	core := &appservice.RuntimeEnhancementExecutionCollection{}
	learner := &appservice.RuntimeEnhancementTargetLearner{}
	witness := &scopedControllerTestOutcome{}
	until := time.Now().Add(scopedEnhancementPendingRetryBudget)
	c.owned, c.ownedCore, c.learner, c.service = owned, core, learner, service
	c.pending = []appservice.RuntimeEnhancementTargetOutcomeWitness{witness}
	c.pendingLearner, c.pendingUntil = learner, until
	c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return true }
	ingests, drains := 0, 0
	c.ports.drain = func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
		drains++
		return nil
	}
	c.ports.ingest = func(context.Context, *appservice.RuntimeEnhancementTargetLearner, []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		ingests++
		panic("controlled worker ingest failure")
	}
	if err := c.flushOwned(); !errors.Is(err, native.ErrScopedEnhancementUnavailable) || errors.Is(err, appservice.ErrRuntimeEnhancementControlBusy) ||
		c.owned != owned || c.ownedCore != core || c.learner != learner || c.service != service ||
		c.pendingLearner != learner || !reflect.DeepEqual(c.pending, []appservice.RuntimeEnhancementTargetOutcomeWitness{witness}) ||
		c.pendingUntil != until || ingests != 1 || drains != 0 {
		t.Fatal("worker panic escaped or changed original custody/deadline", err, ingests, drains)
	}
	c.ports.ingest = func(ctx context.Context, got *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		ingests++
		if ctx.Err() != nil || got != learner || len(rows) != 1 || rows[0] != witness {
			t.Fatal("fresh owned flush changed exact original receipt or learner")
		}
		return nil
	}
	if err := c.flushOwned(); err != nil || ingests != 2 || drains != 0 || c.pending != nil || c.pendingLearner != nil || !c.pendingUntil.IsZero() ||
		c.owned != owned || c.ownedCore != core || c.learner != learner || c.service != service {
		t.Fatal("panic stranded the controller lane or lost its original bounded receipt", err, ingests, drains)
	}
}

//go:build netpilot_native_composition

package netpilot

import (
	"fmt"
	"sync"
	"testing"

	"github.com/seanbao/netpilot/internal/appservice"
)

func TestTemporaryRetirementOrchestrationHoldsAllThreeActualControllerMutexes(t *testing.T) {
	err := retirementTemporaryWithControllerLanes(func() error {
		for _, lane := range []struct {
			name string
			mu   *sync.Mutex
		}{
			{"global", &productionScopedEnhancements.mu},
			{"temporary", &productionTemporaryTargets.mu},
			{"persistent", &productionPersistentRepairs.mu},
		} {
			if lane.mu.TryLock() {
				lane.mu.Unlock()
				return fmt.Errorf("orchestration omitted actual %s lane", lane.name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestTemporaryRetirementOrchestrationBusyIsUnknownNeverEmpty(t *testing.T) {
	for _, rows := range [][]appservice.RuntimeTemporaryTargetScopedUseWitness{nil, {nil}} {
		if deadlines, err := retirementTemporaryOriginalTerminalDeadlines(rows, true); err == nil || deadlines != nil {
			t.Fatal("busy terminal snapshot was accepted as empty or known", deadlines, err)
		}
	}
	if deadlines, err := retirementTemporaryOriginalTerminalDeadlines(nil, false); err != nil || len(deadlines) != 0 {
		t.Fatal("known empty snapshot was not distinguished from busy", deadlines, err)
	}
	if _, err := retirementTemporaryOriginalTerminalDeadlines([]appservice.RuntimeTemporaryTargetScopedUseWitness{nil}, false); err == nil {
		t.Fatal("missing original terminal was accepted as known")
	}
}

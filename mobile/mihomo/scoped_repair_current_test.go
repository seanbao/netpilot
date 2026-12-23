package mihomo

import (
	"github.com/seanbao/netpilot/internal/appservice"
	"testing"
)

type repairStatusProbe appservice.RuntimeScopedCurrentStatus

func (r repairStatusProbe) CurrentReadStatus() appservice.RuntimeScopedCurrentStatus {
	return appservice.RuntimeScopedCurrentStatus(r)
}
func TestRepairMembershipReadDoesNotTurnContentionIntoAbsence(t *testing.T) {
	ready := repairStatusProbe(appservice.RuntimeScopedCurrentReady)
	gone := repairStatusProbe(appservice.RuntimeScopedCurrentUnavailable)
	busy := repairStatusProbe(appservice.RuntimeScopedCurrentStoreBusy)
	for _, in := range [][]repairStatusProbe{{ready, busy, gone}, {busy}, {gone, ready, busy}} {
		if got, err := currentRepairLeases(in); err != appservice.ErrRuntimeEnhancementControlBusy || got != nil {
			t.Fatal("partial witness", got, err)
		}
	}
	if got, err := currentRepairLeases([]repairStatusProbe{gone, ready}); err != nil || len(got) != 1 || got[0] != ready {
		t.Fatal("unchanged member lost", got, err)
	}
	if got, err := currentRepairLeases([]repairStatusProbe{ready, 255}); err == nil || got != nil {
		t.Fatal("unknown read status accepted")
	}
}

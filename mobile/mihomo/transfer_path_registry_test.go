package mihomo

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestTransferPathRegistryRetirementSurvivesConcurrentRepublishAndABA(t *testing.T) {
	r := &nativeTransferTrialRegistry{}
	now := time.Now()
	g := routing.RouteTransferPathGuard{CohortIdentitySHA256: "cohort", BindingIdentitySHA256: "binding", CreatedAtUnixMS: now.UnixMilli(), ValidUntilUnixMS: now.Add(time.Minute).UnixMilli()}
	b, err := r.registerGuard(g, now)
	if err != nil || !b.live(now) {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); b.retire(routing.BoundPathRef{}, []string{"node-b", "AUTO"}, "unwrap") }()
	}
	wg.Wait()
	first := b.fence.retired.Load()
	for _, identity := range []string{"new-candidate-sample", "node-a-again", "original-guard"} {
		g.IdentitySHA256 = identity // descriptor revisions cannot refresh cohort identity
		again, err := r.registerGuard(g, now.Add(time.Second))
		if err != nil || again.fence != b.fence || again.live(now.Add(time.Second)) || again.fence.retired.Load() != first {
			t.Fatal("cohort revived", err)
		}
	}
	g.ValidUntilUnixMS++
	if _, err := r.registerGuard(g, now.Add(time.Second)); err == nil {
		t.Fatal("republish extended original lifetime")
	}
	if b.live(now.Add(time.Minute)) {
		t.Fatal("expired guard became live")
	}
}

func TestTransferPathRegistryCapacityAndClockNeverEvictLiveCohorts(t *testing.T) {
	r := &nativeTransferTrialRegistry{}
	now := time.Now()
	g := routing.RouteTransferPathGuard{CreatedAtUnixMS: now.UnixMilli() - 100, ValidUntilUnixMS: now.Add(time.Minute).UnixMilli()}
	for i := 0; i < maxNativeTransferTrialBudgets; i++ {
		g.CohortIdentitySHA256 = fmt.Sprint(i)
		if b, err := r.registerGuard(g, now); err != nil || b == nil {
			t.Fatal(err)
		}
	}
	g.CohortIdentitySHA256 = "overflow"
	if b, err := r.registerGuard(g, now); err != nil || b != nil {
		t.Fatal("capacity evicted live cohort", err)
	}
	if b, err := r.registerGuard(g, now.Add(-time.Millisecond)); err != nil || b != nil {
		t.Fatal("clock regression granted guard", err)
	}
}

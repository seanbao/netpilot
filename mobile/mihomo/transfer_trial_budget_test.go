package mihomo

import (
	"fmt"
	"sync"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func trialBudgetFixture() routing.RouteTransferTrial {
	return routing.RouteTransferTrial{SchemaVersion: 1, IdentitySHA256: "trial-fixture", IssuedAtUnixMS: 1000, ValidUntilUnixMS: 10_000, MaxNewConnections: 3, MaxConcurrentConnections: 1, DialTimeoutMS: 500}
}

func TestTransferTrialBudgetRepublishAndDuplicateCloseNeverRefill(t *testing.T) {
	r := &nativeTransferTrialRegistry{}
	trial := trialBudgetFixture()
	b, err := r.register(trial, 1000)
	if err != nil || b == nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		now := int64(1001 + i*10)
		release, ok := b.reserve(now)
		if !ok {
			t.Fatal("missing finite credit")
		}
		if _, ok := b.reserve(now + 1); ok {
			t.Fatal("parallel cap exceeded")
		}
		copy, err := r.register(trial, now+2)
		if err != nil || copy != b {
			t.Fatal("republish replaced counter")
		}
		release()
		release()
		if b.active != 0 || b.used != uint32(i+1) {
			t.Fatal("close refilled total credit or decremented twice")
		}
	}
	if _, ok := b.reserve(1040); ok {
		t.Fatal("total budget exceeded")
	}
	trial.MaxNewConnections++
	if _, err := r.register(trial, 1041); err == nil {
		t.Fatal("same identity changed budget")
	}
}

func TestTransferTrialBudgetConcurrentAdmissionExpiryAndClockRegression(t *testing.T) {
	r := &nativeTransferTrialRegistry{}
	trial := trialBudgetFixture()
	trial.MaxConcurrentConnections = 2
	b, _ := r.register(trial, 1000)
	releases := make(chan func(), 64)
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if release, ok := b.reserve(1001); ok {
				releases <- release
			}
		}()
	}
	wg.Wait()
	close(releases)
	if len(releases) != 2 {
		t.Fatal("concurrent cap not atomic", len(releases))
	}
	for release := range releases {
		release()
	}
	if _, ok := b.reserve(1000); ok {
		t.Fatal("clock regression admitted old lease")
	}
	if _, ok := b.reserve(10_000); ok {
		t.Fatal("expired trial admitted")
	}
	if _, ok := b.reserve(1002); ok {
		t.Fatal("observed expiry was undone by clock rollback")
	}
	if b.used != 2 {
		t.Fatal("denied observation consumed a connection")
	}
}

func TestTransferTrialBudgetCapacityCannotEvictUnexpiredCredit(t *testing.T) {
	r := &nativeTransferTrialRegistry{}
	trial := trialBudgetFixture()
	for i := 0; i < maxNativeTransferTrialBudgets; i++ {
		trial.IdentitySHA256 = fmt.Sprint(i)
		if b, err := r.register(trial, 1000); err != nil || b == nil {
			t.Fatal("capacity before limit", err)
		}
	}
	trial.IdentitySHA256 = "over-capacity"
	if b, err := r.register(trial, 1000); err != nil || b != nil {
		t.Fatal("capacity did not preserve baseline", err)
	}
}

func TestTransferTrialBudgetSharedAcrossCatalogAndScopedSelection(t *testing.T) {
	r := &nativeTransferTrialRegistry{scopedEntries: make(map[string]*scopedEnhancementTransferTrialBudget)}
	// A scoped trial owns the last slot, including while the old catalog's
	// entries wait for their original expiry.
	scoped := &scopedEnhancementTransferTrialBudget{}
	scoped.metadata.ValidUntilUnixMS = 20_000
	r.scopedEntries["scoped"] = scoped
	trial := trialBudgetFixture()
	for i := 1; i < maxNativeTransferTrialBudgets; i++ {
		trial.IdentitySHA256 = fmt.Sprint(i)
		if b, err := r.register(trial, 1000); err != nil || b == nil {
			t.Fatal("missing catalog slot", i, err)
		}
	}
	catalog := r.entries[trial.IdentitySHA256]
	if b, err := r.register(trial, 1000); err != nil || b != catalog {
		t.Fatal("republish must retain the existing account at capacity")
	}
	trial.IdentitySHA256 = "extra"
	if b, err := r.register(trial, 1000); err != nil || b != nil {
		t.Error("catalog registration exceeded the shared owner budget", err)
	}
	release, ok := catalog.reserve(1001)
	if !ok {
		t.Fatal("catalog reservation denied")
	}
	// No new catalog publication follows. A scoped selection alone must be
	// able to reclaim expired catalog slots, without interrupting the stream.
	r.mu.Lock()
	room := r.makeTrialRoomLocked(trial.ValidUntilUnixMS)
	r.mu.Unlock()
	if !room || len(r.entries) != 1 || r.entries[catalog.trial.IdentitySHA256] != catalog ||
		r.scopedEntries["scoped"] != scoped || catalog.active != 1 {
		t.Errorf("expired idle catalog slots not reclaimed independently, room=%t catalog=%d", room, len(r.entries))
	}
	release()
}

func TestTransferTrialFailureRetirementSurvivesRepublishWithoutClosingStreams(t *testing.T) {
	r := &nativeTransferTrialRegistry{}
	trial := trialBudgetFixture()
	b, err := r.register(trial, 1000)
	if err != nil || b == nil {
		t.Fatal(err)
	}
	release, ok := b.reserve(1001)
	if !ok {
		t.Fatal("initial allowance missing")
	}
	b.retire()
	b.retire()
	if b.used != 1 || b.active != 1 {
		t.Fatal("retirement closed a stream or changed consumed allowance")
	}
	release()
	release()
	republished, err := r.register(trial, 1002)
	if err != nil || republished != b {
		t.Fatal("republish replaced retired budget", err)
	}
	if _, ok := republished.reserve(1003); ok || b.used != 1 || b.active != 0 {
		t.Fatal("failed exploration consumed another user flow")
	}
	// Other targets/trials retain their independent allowance.
	other := trial
	other.IdentitySHA256 = "independent-target"
	independent, err := r.register(other, 1004)
	if err != nil || independent == nil {
		t.Fatal(err)
	}
	if release, ok := independent.reserve(1005); !ok {
		t.Fatal("trial retirement disabled unrelated targets")
	} else {
		release()
	}
	if _, ok := b.reserve(trial.ValidUntilUnixMS); ok {
		t.Fatal("expiry revived a retired descriptor")
	}
}

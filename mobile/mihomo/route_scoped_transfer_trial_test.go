package mihomo

import (
	"strconv"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
)

func TestScopedTrialSettlementRetainedAcrossTargetPreparation(t *testing.T) {
	l := newScopedTransferNativeLab(t)
	for range 3 {
		l.download(t)
	}
	trial := l.health(t).Trial
	if trial == nil || !trial.Current() {
		t.Fatal("three real downloads did not issue a current trial")
	}
	session := installedScopedEnhancements.Load().sessions[0]
	r := session.owner.transferTrials
	now := time.Now().UnixMilli()
	other := l.query.Target.Identity
	other.Value = "other.example"
	previous := &scopedEnhancementTransferTrialBudget{target: other, used: 1,
		metadata: appservice.RuntimeEnhancementTransferTrialMetadata{IdentitySHA256: "previous", ValidUntilUnixMS: now - 1, ExplorationUntilUnixMS: now + 30_000}}
	r.mu.Lock()
	if r.scopedEntries == nil {
		r.scopedEntries = make(map[string]*scopedEnhancementTransferTrialBudget)
	}
	r.scopedEntries["previous"] = previous
	r.mu.Unlock()
	admission := prepareScopedEnhancementTransferTrial(session, trial, l.query.Target.Identity)
	if admission == nil || admission.budget == previous {
		t.Fatal("could not prepare a distinct current target")
	}
	release, ok := admission.Reserve()
	if !ok {
		t.Fatal("new target could not use its own allowance")
	}
	release()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.scopedEntries["previous"] != previous || previous.used != 1 || previous.active != 0 || admission.budget.used != 1 {
		t.Fatal("new target erased or changed the previous target's closed account")
	}
	if !r.makeTrialRoomLocked(previous.metadata.ExplorationUntilUnixMS) || r.scopedEntries["previous"] != nil {
		t.Fatal("settlement evidence survived its original exploration deadline")
	}
}

func TestScopedTrialSettlementPressurePreservesLiveAccounts(t *testing.T) {
	const now int64 = 2000
	r := &nativeTransferTrialRegistry{scopedEntries: make(map[string]*scopedEnhancementTransferTrialBudget)}
	for i := range maxNativeTransferTrialBudgets {
		r.scopedEntries[strconv.Itoa(i)] = &scopedEnhancementTransferTrialBudget{metadata: appservice.RuntimeEnhancementTransferTrialMetadata{ValidUntilUnixMS: now + 1}}
	}
	active := r.scopedEntries["0"]
	active.metadata.ValidUntilUnixMS, active.active = now-1, 1
	if r.makeTrialRoomLocked(now) {
		t.Fatal("capacity pressure admitted a trial using an active or unexpired slot")
	}
	for i, deadline := range []int64{now + 20, now + 10} {
		b := r.scopedEntries[strconv.Itoa(i+1)]
		b.used, b.metadata.ValidUntilUnixMS, b.metadata.ExplorationUntilUnixMS = 1, now, deadline
	}
	if !r.makeTrialRoomLocked(now) || r.scopedEntries["2"] != nil || r.scopedEntries["1"] == nil ||
		r.scopedEntries["0"] != active || len(r.scopedEntries) != maxNativeTransferTrialBudgets-1 {
		t.Fatal("pressure must reclaim only the closed account whose exploration ends first")
	}
}

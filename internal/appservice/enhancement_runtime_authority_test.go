package appservice

import (
	"context"
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestRuntimeEnhancementAuthorityGenuineIssuedCohortSurvivesUnrelatedReadLockAndKnownRollback(t *testing.T) {
	svc, q, _, now := enhancementExecutionFixture(t, nil)
	enhancementRuntimeTestConfirm(t, svc, q, now, 862801)
	current := now.Add(3 * time.Millisecond)
	cohort := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return current })
	lease := cohort.Leases()[0]
	store := svc.stateStore()
	store.mu.Lock()
	if !cohort.Current() || !lease.Current() {
		store.mu.Unlock()
		t.Fatal("genuine current authority still depends on unrelated Core lock")
	}
	guard := beginRuntimeEnhancementAuthorityMutationLocked(store)
	if cohort.Current() || lease.Current() || cohort.private.retired.Load() || lease.private.retired.Load() {
		store.mu.Unlock()
		t.Fatal("pending authority mutation granted or retired exact opaque custody")
	}
	endRuntimeEnhancementAuthorityMutationLocked(store, guard)
	store.mu.Unlock()
	if !cohort.Current() || !lease.Current() {
		t.Fatal("known rollback did not preserve genuine committed custody")
	}
	if _, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: q.ProfileID}); err != nil {
		t.Fatal(err)
	}
}

func TestRuntimeEnhancementAuthorityGenuineConcurrentAfterSampleFloorAdvanceDoesNotPoison(t *testing.T) {
	svc, q, reader, now := enhancementExecutionFixture(t, nil)
	enhancementRuntimeTestConfirm(t, svc, q, now, 862802)
	current := now.Add(3 * time.Millisecond)
	cohort := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return current })
	store := svc.stateStore()
	epoch := store.runtimeAuthority.clockEpoch.Load()
	calls := reader.sourceCalls.Load()
	reader.onSource = func(context.Context) {
		runtimeEnhancementAuthorityRaiseClock(store.runtimeAuthority, current.Add(time.Millisecond).UnixMilli())
	}
	if !cohort.Current() || cohort.private.retired.Load() || store.runtimeAuthority.clockEpoch.Load() != epoch || reader.sourceCalls.Load() != calls+1 {
		t.Fatal("a valid concurrent floor advance after sampling poisoned original cohort")
	}
}

func TestRuntimeEnhancementAuthorityUncertaintyRepairRequiresNewActualReviewAndConfirm(t *testing.T) {
	svc, q, _, now := enhancementExecutionFixture(t, nil)
	_, first := enhancementRuntimeTestConfirm(t, svc, q, now, 862803)
	current := now.Add(3 * time.Millisecond)
	old := enhancementExecutionIssue(t, svc, q, first.EnhancementGrant.RecordID, func() time.Time { return current })
	store := svc.stateStore()
	store.mu.Lock()
	store.durabilityUncertain = true
	publishRuntimeEnhancementAuthorityLocked(store)
	store.mu.Unlock()
	if old.Current() {
		t.Fatal("installed uncertainty preserved old allocated permission")
	}
	store.mu.Lock()
	store.durabilityUncertain = false
	publishRuntimeEnhancementAuthorityLocked(store)
	store.mu.Unlock()
	if old.Current() || len(store.enhancementGrantCommitted) != 0 {
		t.Fatal("repair revived old scope without explicit review")
	}
	q.ExpectedStateVersion = store.versionLocked()
	_, fresh := enhancementRuntimeTestConfirm(t, svc, q, now.Add(5*time.Millisecond), 862804)
	current = now.Add(7 * time.Millisecond)
	newLease := enhancementExecutionIssue(t, svc, q, fresh.EnhancementGrant.RecordID, func() time.Time { return current })
	if !newLease.Current() || old.Current() || fresh.EnhancementGrant.RecordID == first.EnhancementGrant.RecordID {
		t.Fatal("new real explicit review failed or resurrected old opaque custody")
	}
}

func TestRuntimeEnhancementAuthorityCallbackPublishedGenerationRollbackRejectsOriginalFloor(t *testing.T) {
	for _, kind := range []string{"lease", "cohort"} {
		t.Run(kind, func(t *testing.T) {
			svc, q, reader, now := enhancementExecutionFixture(t, nil)
			enhancementRuntimeTestConfirm(t, svc, q, now, 862805)
			current := now.Add(3 * time.Millisecond)
			cohort := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return current })
			lease := cohort.Leases()[0]
			store := svc.stateStore()
			calls := reader.sourceCalls.Load()
			reader.onSource = func(context.Context) {
				store.mu.Lock()
				store.version.Generation--
				publishRuntimeEnhancementAuthorityLocked(store)
				store.mu.Unlock()
			}
			var accepted bool
			if kind == "lease" {
				accepted = lease.Current()
			} else {
				accepted = cohort.Current()
			}
			if accepted || reader.sourceCalls.Load() != calls+1 {
				t.Fatal("published callback generation rollback retained old authority or repeated native validator", kind, accepted)
			}
			reader.onSource = nil
			if kind == "lease" && !lease.private.retired.Load() || kind == "cohort" && !cohort.private.retired.Load() {
				t.Fatal("actual observed rollback failed to permanently retire exact custody")
			}
		})
	}
}

func TestRuntimeEnhancementAuthorityPendingRollbackAndTelemetryPublication(t *testing.T) {
	store := newMemoryStore()
	store.mu.Lock()
	publishRuntimeEnhancementAuthorityLocked(store)
	original, _ := readRuntimeEnhancementAuthority(store)
	guard := beginRuntimeEnhancementAuthorityMutationLocked(store)
	if _, ok := readRuntimeEnhancementAuthority(store); ok {
		t.Fatal("pending mutation exposed authority")
	}
	nested := beginRuntimeEnhancementAuthorityMutationLocked(store)
	endRuntimeEnhancementAuthorityMutationLocked(store, nested)
	if _, ok := readRuntimeEnhancementAuthority(store); ok {
		t.Fatal("nested end reopened outer mutation")
	}
	endRuntimeEnhancementAuthorityMutationLocked(store, guard)
	restored, ok := readRuntimeEnhancementAuthority(store)
	if !ok || !runtimeEnhancementAuthorityFactsEqual(original, restored) {
		t.Fatal("known rollback changed exact authority")
	}
	store.version.Generation++
	publishRuntimeEnhancementAuthorityLocked(store)
	telemetry, ok := readRuntimeEnhancementAuthority(store)
	store.mu.Unlock()
	if !ok || telemetry.version.Generation != original.version.Generation+1 || !runtimeEnhancementAuthorityFactsEqual(original, telemetry) {
		t.Fatal("telemetry generation changed permission facts")
	}
}

func TestRuntimeEnhancementAuthorityCandidateUsesRAMNotPendingTelemetryBaseline(t *testing.T) {
	store := newMemoryStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	publishRuntimeEnhancementAuthorityLocked(store)
	baseline := cloneStateFile(store.state)
	store.runtimeSavePending = true
	store.runtimeSaveBaseline = &baseline
	store.state.EnhancementGrants = cloneEnhancementGrants(store.state.EnhancementGrants)
	store.state.EnhancementGrants.Epoch++
	guard := beginRuntimeEnhancementAuthorityCandidateMutationLocked(store)
	if guard.authority == nil {
		t.Fatal("candidate revoke/config hidden by pending telemetry baseline")
	}
	if _, ok := readRuntimeEnhancementAuthority(store); ok {
		t.Fatal("candidate authority mutation not fenced")
	}
	store.state = baseline
	store.runtimeSavePending = false
	store.runtimeSaveBaseline = nil
	endRuntimeEnhancementAuthorityMutationLocked(store, guard)
	if _, ok := readRuntimeEnhancementAuthority(store); !ok {
		t.Fatal("rolled back candidate remained unavailable")
	}
}

func TestRuntimeEnhancementAuthorityUncertaintyWithdrawsAnchorsAndCannotRevive(t *testing.T) {
	store := newMemoryStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	store.enhancementGrantCommitted = map[string]enhancementGrantCommittedAnchor{"negative-model": {RecordID: "negative-model"}}
	publishRuntimeEnhancementAuthorityLocked(store)
	store.durabilityUncertain = true
	publishRuntimeEnhancementAuthorityLocked(store)
	if len(store.enhancementGrantCommitted) != 0 {
		t.Fatal("installed uncertainty kept process-local anchors")
	}
	store.durabilityUncertain = false
	publishRuntimeEnhancementAuthorityLocked(store)
	head, ok := readRuntimeEnhancementAuthority(store)
	if !ok || len(head.anchors) != 0 {
		t.Fatal("repair reconstructed old authority without explicit review")
	}
}

func TestRuntimeEnhancementAuthorityClockPoisonEpochAndExhaustion(t *testing.T) {
	store := newMemoryStore()
	store.mu.Lock()
	publishRuntimeEnhancementAuthorityLocked(store)
	before, _ := readRuntimeEnhancementAuthority(store)
	store.mu.Unlock()
	poisonRuntimeEnhancementAuthorityClock(store)
	if _, ok := readRuntimeEnhancementAuthority(store); ok {
		t.Fatal("poisoned old head still available")
	}
	store.mu.Lock()
	reconcileRuntimeEnhancementAuthorityPoisonLocked(store)
	publishRuntimeEnhancementAuthorityLocked(store)
	after, ok := readRuntimeEnhancementAuthority(store)
	store.mu.Unlock()
	if !ok || after.clockEpoch == before.clockEpoch || len(after.anchors) != 0 {
		t.Fatal("poison epoch failed to permanently withdraw old custody")
	}
	store.runtimeAuthority.clockEpoch.Store(math.MaxUint64)
	poisonRuntimeEnhancementAuthorityClock(store)
	store.mu.Lock()
	publishRuntimeEnhancementAuthorityLocked(store)
	store.mu.Unlock()
	if _, ok := readRuntimeEnhancementAuthority(store); ok || !store.runtimeAuthority.exhausted.Load() {
		t.Fatal("exhausted poison resurrected authority")
	}
}

func TestRuntimeEnhancementAuthorityBoundedConcurrentFloorsDoNotFalsePoison(t *testing.T) {
	a := newRuntimeEnhancementAuthority()
	var done sync.WaitGroup
	for worker := 0; worker < 16; worker++ {
		done.Add(1)
		go func(index int) {
			defer done.Done()
			for sample := int64(1); sample < 256; sample++ {
				_ = runtimeEnhancementAuthorityRaiseClock(a, sample+int64(index))
			}
		}(worker)
	}
	done.Wait()
	if a.clockEpoch.Load() != 1 || a.clockFloor.Load() < 255 {
		t.Fatal("legitimate concurrent floor advance poisoned incarnation", a.clockEpoch.Load(), a.clockFloor.Load())
	}
	var generation atomic.Uint64
	generation.Store(12)
	if !runtimeEnhancementRaiseGeneration(&generation, 11) || generation.Load() != 12 {
		t.Fatal("older valid concurrent sample regressed or denied atomic generation")
	}
}

func TestRuntimeEnhancementAuthorityDesiredActiveWithoutAnchorIsInert(t *testing.T) {
	store := newMemoryStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	store.state.EnhancementGrants.Slots = []model.EnhancementGrantSlot{{State: model.EnhancementGrantActive, Record: &model.EnhancementGrantRecord{ID: "negative-desired"}}}
	publishRuntimeEnhancementAuthorityLocked(store)
	head, ok := readRuntimeEnhancementAuthority(store)
	if !ok || len(head.anchors) != 0 || len(head.slots) != 0 {
		t.Fatal("desired or restored active record minted opaque committed custody")
	}
}

func TestRuntimeEnhancementAuthorityLegacyControlSampleIgnoresLaterHotFloorButPoisonsTrueRollback(t *testing.T) {
	svc, q, _, now := enhancementExecutionFixture(t, nil)
	enhancementRuntimeTestConfirm(t, svc, q, now, 862806)
	current := now.Add(3 * time.Millisecond)
	cohort := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return current })
	lease := cohort.Leases()[0]
	store := svc.stateStore()
	epoch := store.runtimeAuthority.clockEpoch.Load()
	store.mu.Lock()
	sampled := current
	runtimeEnhancementAuthorityRaiseClock(store.runtimeAuthority, current.Add(time.Millisecond).UnixMilli())
	if !runtimeEnhancementExecutionCoreCurrentLocked(lease.private, sampled) || store.runtimeAuthority.clockEpoch.Load() != epoch {
		store.mu.Unlock()
		t.Fatal("later concurrent hot floor falsely poisoned already sampled legacy control")
	}
	store.enhancementRuntimeClockUnixMS = current.Add(2 * time.Millisecond).UnixMilli()
	if runtimeEnhancementExecutionCoreCurrentLocked(lease.private, sampled) || len(store.enhancementGrantCommitted) != 0 || store.runtimeAuthority.clockEpoch.Load() == epoch {
		store.mu.Unlock()
		t.Fatal("true locked clock rollback did not withdraw published custody")
	}
	head, available := readRuntimeEnhancementAuthority(store)
	if available && len(head.anchors) != 0 {
		store.mu.Unlock()
		t.Fatal("legacy rollback left authoritative stale published anchors")
	}
	store.mu.Unlock()
	current = current.Add(3 * time.Millisecond)
	if lease.Current() || cohort.Current() {
		t.Fatal("legacy rollback revived old incarnation after time moved forward")
	}
}

func TestRuntimeEnhancementAuthorityTypedEvidenceUncertaintyPreservesConsentNotCurrentHealth(t *testing.T) {
	svc, q, reader, now := enhancementExecutionFixture(t, nil)
	enhancementRuntimeTestConfirm(t, svc, q, now, 862807)
	current := now.Add(3 * time.Millisecond)
	cohort := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return current })
	lease := cohort.Leases()[0]
	store := svc.stateStore()
	calls := reader.sourceCalls.Load()
	store.mu.Lock()
	scope := beginRuntimeEnhancementAuthorityRuntimeEvidenceMutationLocked(store)
	store.durabilityUncertain = true
	publishRuntimeEnhancementAuthorityLocked(store)
	endRuntimeEnhancementAuthorityRuntimeEvidenceMutationLocked(store, scope)
	store.mu.Unlock()
	if cohort.Current() || lease.Current() || cohort.private.retired.Load() || lease.private.retired.Load() || reader.sourceCalls.Load() != calls || len(store.enhancementGrantCommitted) != 1 {
		t.Fatal("known raw evidence uncertainty granted execution or revoked explicit consent")
	}
	store.mu.Lock()
	store.durabilityUncertain = false
	publishRuntimeEnhancementAuthorityLocked(store)
	store.mu.Unlock()
	if !cohort.Current() || !lease.Current() {
		t.Fatal("repair of unchanged raw evidence authority lost still reviewed native consent")
	}
}

func TestRuntimeEnhancementAuthorityTypedEvidenceCannotHideMixedGrantMutation(t *testing.T) {
	store := newMemoryStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	store.enhancementGrantCommitted = map[string]enhancementGrantCommittedAnchor{"negative-mixed": {RecordID: "negative-mixed"}}
	publishRuntimeEnhancementAuthorityLocked(store)
	scope := beginRuntimeEnhancementAuthorityRuntimeEvidenceMutationLocked(store)
	store.state.EnhancementGrants = cloneEnhancementGrants(store.state.EnhancementGrants)
	store.state.EnhancementGrants.Epoch++
	store.durabilityUncertain = true
	publishRuntimeEnhancementAuthorityLocked(store)
	endRuntimeEnhancementAuthorityRuntimeEvidenceMutationLocked(store, scope)
	if len(store.enhancementGrantCommitted) != 0 || store.runtimeAuthority.runtimeOnlyUncertainty {
		t.Fatal("typed raw evidence scope exempted an actual permission delta")
	}
}

func TestRuntimeEnhancementAuthorityControlClockSampleSealsBeforeNativeTime(t *testing.T) {
	store := newMemoryStore()
	store.enhancementRuntimeClockUnixMS = 100
	calls := 0
	epoch := store.runtimeAuthority.clockEpoch.Load()
	sample := sampleRuntimeEnhancementControlClockLocked(store, func() time.Time {
		calls++
		runtimeEnhancementAuthorityRaiseClock(store.runtimeAuthority, 300)
		return time.UnixMilli(200)
	})
	if calls != 1 || sample.floor != 100 || sample.epoch != epoch || sample.at.UnixMilli() != 200 {
		t.Fatal("control clock stamp not captured before its single original sample", sample, calls)
	}
}

func TestRuntimeEnhancementAuthorityEvidenceClassRequiresExactCatalogAndOriginalKnownEpisode(t *testing.T) {
	store := newMemoryStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	first := &runtimeCatalogAccepted{}
	second := &runtimeCatalogAccepted{}
	left := &runtimeEnhancementAuthorityHead{catalog: first}
	right := &runtimeEnhancementAuthorityHead{catalog: second}
	if runtimeEnhancementAuthorityEvidenceFactsEqual(left, right) {
		t.Fatal("equal catalog DTO replaced exact original native publication pointer")
	}
	store.durabilityUncertain = true
	publishRuntimeEnhancementAuthorityLocked(store)
	scope := beginRuntimeEnhancementAuthorityRuntimeEvidenceMutationLocked(store)
	publishRuntimeEnhancementAuthorityLocked(store)
	endRuntimeEnhancementAuthorityRuntimeEvidenceMutationLocked(store, scope)
	if store.runtimeAuthority.runtimeOnlyUncertainty {
		t.Fatal("later typed evidence write reclassified unknown installed uncertainty")
	}
}

func TestRuntimeEnhancementAuthorityEqualCatalogDTOReplacementClosesCandidateFence(t *testing.T) {
	store := newMemoryStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	store.runtimeCatalogAccepted = &runtimeCatalogAccepted{}
	publishRuntimeEnhancementAuthorityLocked(store)
	copyCatalog := *store.runtimeCatalogAccepted
	store.runtimeCatalogAccepted = &copyCatalog
	guard := beginRuntimeEnhancementAuthorityCandidateMutationLocked(store)
	if guard.authority == nil {
		t.Fatal("equal catalog display facts hid exact native publication replacement")
	}
	if _, ok := readRuntimeEnhancementAuthority(store); ok {
		t.Fatal("catalog replacement candidate remained allocating before commit")
	}
	endRuntimeEnhancementAuthorityMutationLocked(store, guard)
}

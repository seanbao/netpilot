package appservice

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestEnhancementTargetCacheClearRestoreRetainsOriginalWindowAndBlocksLateReceipt(t *testing.T) {
	svc, l, lease, q, _, clock := enhancementLearningFixture(t)
	enhancementLearningIngest(t, l, lease, q, clock, "native:original", q.Candidates[1].Identity, "two_way", "")
	before, ok := l.Read(lease, q, clock.Load())
	if !ok {
		t.Fatal("real confirmed scoped cache not hot")
	}
	read, err := svc.ReadRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, NowUnixMS: clock.Load()})
	if err != nil || len(read.Entries) != 1 {
		t.Fatal(read, err)
	}
	clock.Add(10)
	req := RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, Target: &q.Target.Identity, NowUnixMS: clock.Load()}
	cleared, err := svc.ClearRuntimeEnhancementTargetCache(context.Background(), req)
	if err != nil || cleared.AffectedTargets != 1 || cleared.SnapshotID == "" {
		t.Fatal(cleared, err)
	}
	if _, ok := l.Read(lease, q, clock.Load()); ok {
		t.Fatal("clear did not remove actual current learned selection")
	}
	old := &enhancementLearningTestWitness{lease: lease, current: true, facts: RuntimeEnhancementTargetOutcome{Query: q, CandidateIdentity: q.Candidates[1].Identity, AttemptID: "native:late-original", Kind: "transport_closed", StartedAtUnixMS: req.NowUnixMS - 1, ObservedAtUnixMS: req.NowUnixMS + 1, UploadBytes: 7, DownloadBytes: 11}}
	clock.Add(10)
	got, err := l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{old})
	if err != nil || got.Accepted != 0 || got.Ignored != 1 {
		t.Fatal("old in-flight receipt crossed durable clear barrier", got, err)
	}
	req.NowUnixMS, req.SnapshotID = clock.Load(), cleared.SnapshotID
	restored, err := svc.RestoreRuntimeEnhancementTargetCache(context.Background(), req)
	if err != nil || restored.AffectedTargets != 1 {
		t.Fatal(restored, err)
	}
	after, ok := l.Read(lease, q, clock.Load())
	if !ok || after.ValidUntilUnixMS != before.ValidUntilUnixMS || after.Health[0].Health.LastObservedUnixMS != before.Health[0].Health.LastObservedUnixMS {
		t.Fatal("restore lost actual private source custody or renewed original sample", before, after)
	}
	clock.Store(before.ValidUntilUnixMS)
	if _, ok := l.Read(lease, q, clock.Load()); ok {
		t.Fatal("restored sample outlived original expiry")
	}
	if _, err := svc.RestoreRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: req.ProfileID, SnapshotID: req.SnapshotID, NowUnixMS: clock.Load()}); err == nil {
		t.Fatal("expired raw snapshot could be restored")
	}
}

// Real Core issuance/Ingest and trusted-port phase receipts; not Native I/O or phone proof.
func TestEnhancementTargetCacheTargetClearUndoPreservesOtherPrivateResponseStartCustody(t *testing.T) {
	t.Run("direct", func(t *testing.T) { testTargetClearUndoPrivatePriors(t, false) })
	t.Run("sqlite_journal", func(t *testing.T) { testTargetClearUndoPrivatePriors(t, true) })
}

func testTargetClearUndoPrivatePriors(t *testing.T, journalled bool) {
	var store *stateStore
	if journalled {
		var err error
		store, err = newFileStore(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
	}
	svc, learner, lease, a, _, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	enhancementLearningIngest(t, learner, lease, a, clock, "cache-private-A", a.Candidates[1].Identity, "two_way", "")
	b := a
	b.Target.Identity.Value = "private-prior-b.example"
	b.OriginalCandidateIdentity = b.Candidates[0].Identity
	candidate := b.Candidates[0].Identity
	chain := scopedChainCustodyForTest(candidate, 1)
	now := clock.Add(20)
	setupFacts := RuntimeEnhancementTargetOutcome{Query: b, CandidateIdentity: candidate, AttemptID: "cache-private-B-setup", Kind: "adapter_return",
		StartedAtUnixMS: now - 15, ObservedAtUnixMS: now, ElapsedMS: 15, NativeChain: chain}
	setup := &proxySetupTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: setupFacts}, valid: true,
		timing: RuntimeEnhancementProxySetupTiming{AttemptID: setupFacts.AttemptID, CandidateIdentity: candidate, Protocol: "socks5_connect",
			RequestedAddress: "private-prior-b.example:443", StartedAtUnixMS: now - 10, FinishedAtUnixMS: now, Elapsed: 10 * time.Millisecond}}
	if result, err := learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{setup}); err != nil || result.Accepted != 1 {
		t.Fatal("actual B setup phase receipt rejected", result, err)
	}
	flow := scopedChainOpenedForTest(t, learner, lease, b, clock, "cache-private-B-response", candidate, nil, chain)
	facts := responseStartFirstFacts(flow, 42*time.Millisecond)
	clock.Store(facts.ObservedAtUnixMS)
	response := &responseStartTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}, valid: true,
		timing: RuntimeEnhancementResponseStartTiming{AttemptID: facts.AttemptID, CandidateIdentity: candidate,
			StartedAtUnixMS: flow.private.facts.ObservedAtUnixMS, FinishedAtUnixMS: facts.ObservedAtUnixMS, Elapsed: 42 * time.Millisecond}}
	if result, err := learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{response}); err != nil || result.Accepted != 1 {
		t.Fatal("actual B response-start receipt rejected", result, err)
	}
	key, valid := learner.private.key(lease, b, clock.Load())
	prior := learner.private.cache.view.Load().entries[key]
	health, usable := learner.Read(lease, b, clock.Load())
	if !valid || !usable || len(prior.responseStarts) != 1 || len(prior.proxySetups) != 1 {
		t.Fatal("B lacks original private priors/custody", usable, len(prior.responseStarts), len(prior.proxySetups), len(prior.chainCaptures))
	}
	req := RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, Target: &a.Target.Identity, NowUnixMS: clock.Load()}
	var cleared RuntimeEnhancementTargetCacheMutationResult
	var err error
	if journalled {
		read, e := svc.ReadRuntimeEnhancementTargetCache(t.Context(), req)
		if e != nil {
			t.Fatal(e)
		}
		command := mutationRequestForTest(t, time.UnixMilli(clock.Load()), 863180, CoreMutationClearEnhancementTargetCache,
			map[string]any{"profile_id": req.ProfileID, "expected_cache_revision": read.CacheRevision, "target": map[string]any{
				"family": req.Target.Family, "kind": req.Target.Kind, "port": req.Target.Port, "protocol": req.Target.Protocol, "value": req.Target.Value}})
		out, e := svc.executeCoreMutationAt(t.Context(), command, time.UnixMilli(clock.Load()))
		if e != nil || out.State != MutationStateCommitted {
			t.Fatal("SQLite journal A clear", out, e)
		}
		receipt, e := DecodeRuntimeEnhancementTargetCacheMutationResult(out.Result)
		if e != nil {
			t.Fatal(e)
		}
		cleared = RuntimeEnhancementTargetCacheMutationResult{SnapshotID: receipt.SnapshotID, AffectedTargets: receipt.AffectedTargets}
	} else {
		cleared, err = svc.ClearRuntimeEnhancementTargetCache(t.Context(), req)
	}
	if err != nil || cleared.AffectedTargets != 1 {
		t.Fatal("exact A clear", cleared, err)
	}
	if !reflect.DeepEqual(prior, learner.private.cache.view.Load().entries[key]) {
		t.Fatal("A clear changed B private priors/fences/original times")
	}
	req.SnapshotID = cleared.SnapshotID
	if journalled {
		read, e := svc.ReadRuntimeEnhancementTargetCache(t.Context(), req)
		if e != nil {
			t.Fatal(e)
		}
		command := mutationRequestForTest(t, time.UnixMilli(clock.Load()), 863181, CoreMutationRestoreEnhancementTargetCache,
			RestoreRuntimeEnhancementTargetCacheMutationRequest{ProfileID: req.ProfileID, SnapshotID: req.SnapshotID, ExpectedCacheRevision: read.CacheRevision})
		out, e := svc.executeCoreMutationAt(t.Context(), command, time.UnixMilli(clock.Load()))
		if e != nil || out.State != MutationStateCommitted {
			t.Fatal("SQLite journal A undo", out, e)
		}
		receipt, e := DecodeRuntimeEnhancementTargetCacheMutationResult(out.Result)
		if e != nil || receipt.AffectedTargets != 1 {
			t.Fatal("journal undo receipt", receipt, e)
		}
	} else {
		if restored, e := svc.RestoreRuntimeEnhancementTargetCache(t.Context(), req); e != nil || restored.AffectedTargets != 1 {
			t.Fatal("exact A undo", restored, e)
		}
	}
	current, usable := learner.Read(lease, b, clock.Load())
	if !usable || !reflect.DeepEqual(prior, learner.private.cache.view.Load().entries[key]) || !reflect.DeepEqual(health, current) {
		t.Fatal("A undo changed B actual private read or original validity", usable, current)
	}
	encoded, err := json.Marshal(svc.stateStore().state.RuntimeScopedTargetCache)
	if err != nil {
		t.Fatal(err)
	}
	var raw runtimeEnhancementTargetCacheState
	if err := json.Unmarshal(encoded, &raw); err != nil {
		t.Fatal(err)
	}
	loaded := newRuntimeEnhancementTargetLearningStore(&raw).view.Load()
	for _, entry := range loaded.entries {
		if entry.nativeAuthenticated || entry.transferAuthenticated || len(entry.responseStarts) != 0 || len(entry.proxySetups) != 0 || len(entry.chainCaptures) != 0 || entry.chainFence != nil || entry.comparisonFence != nil || entry.trial != nil {
			t.Fatal("raw JSON reconstructed private priors/fences/current custody")
		}
	}
}

func TestEnhancementTargetCacheTargetClearLeavesOtherTargetAndSerializedRowsInert(t *testing.T) {
	svc, l, lease, q, _, clock := enhancementLearningFixture(t)
	enhancementLearningIngest(t, l, lease, q, clock, "native:a", q.Candidates[1].Identity, "two_way", "")
	b := q
	b.Target.Identity.Value = "other.example"
	enhancementLearningIngest(t, l, lease, b, clock, "native:b", b.Candidates[1].Identity, "two_way", "")
	clock.Add(10)
	_, err := svc.ClearRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, Target: &q.Target.Identity, NowUnixMS: clock.Load()})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := l.Read(lease, b, clock.Load()); !ok {
		t.Fatal("target-only clear removed unrelated target")
	}
	state := cloneRuntimeEnhancementTargetCacheState(svc.stateStore().state.RuntimeScopedTargetCache)
	encoded, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	var restored runtimeEnhancementTargetCacheState
	if json.Unmarshal(encoded, &restored) != nil {
		t.Fatal("raw cache failed typed roundtrip")
	}
	loaded := newRuntimeEnhancementTargetLearningStore(&restored)
	for _, entry := range loaded.view.Load().entries {
		if entry.nativeAuthenticated {
			t.Fatal("JSON reconstructed native authenticated health")
		}
	}
	oldCache := l.private.cache
	l.private.cache = loaded
	if _, ok := l.Read(lease, b, clock.Load()); ok {
		t.Fatal("even current live lease activated imported/loaded raw JSON")
	}
	l.private.cache = oldCache
	if !reflect.DeepEqual(state.Barriers, restored.Barriers) {
		t.Fatal("clear barriers were not persisted")
	}
}

func TestEnhancementTargetCacheValidationRejectsMalformedRecordsWithoutPanic(t *testing.T) {
	svc, l, lease, q, _, clock := enhancementLearningFixture(t)
	enhancementLearningIngest(t, l, lease, q, clock, "native:a", q.Candidates[1].Identity, "two_way", "")
	state := cloneStateFile(svc.stateStore().state)
	state.RuntimeScopedTargetCache.Entries[0].Snapshot.Leases = nil
	if err := validateRuntimeEnhancementTargetCacheState(&state); err == nil {
		t.Fatal("malformed persisted lease record accepted")
	}
	state = cloneStateFile(svc.stateStore().state)
	state.RuntimeScopedTargetCache.Barriers = []runtimeEnhancementTargetClearBarrier{{ProfileID: lease.Binding().ProfileID, Target: routing.TargetIdentity{}, ClearedAtUnixMS: clock.Load() + 1}}
	if err := validateRuntimeEnhancementTargetCacheState(&state); err == nil {
		t.Fatal("future clear barrier accepted")
	}
}

func TestEnhancementTargetCacheSQLiteRestartPreservesRawUndoBarrierNotAuthority(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, l, lease, q, _, clock := enhancementLearningFixtureWithStore(t, store)
	enhancementLearningIngest(t, l, lease, q, clock, "native:durable", q.Candidates[1].Identity, "two_way", "")
	health, ok := l.Read(lease, q, clock.Load())
	if !ok {
		t.Fatal("actual current confirmed cache missing before SQLite close")
	}
	clock.Add(10)
	req := RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, NowUnixMS: clock.Load()}
	cleared, err := svc.ClearRuntimeEnhancementTargetCache(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	want := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	if loaded, err := store.coreState.Load(); err != nil || !reflect.DeepEqual(want, loaded.state.RuntimeScopedTargetCache) {
		t.Fatal("current saved SQLite scoped projection is not loadable", err)
	}
	if err := svc.Close(); err != nil || l.Current() || lease.Current() {
		t.Fatal("closing SQLite owner retained live authority", err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	fresh := newServiceWithStore(reopened)
	t.Cleanup(func() { _ = fresh.Close() })
	if !reflect.DeepEqual(want, reopened.state.RuntimeScopedTargetCache) || len(reopened.enhancementGrantCommitted) != 0 {
		t.Fatal("restart lost original raw snapshot/barrier or rebuilt private confirmation")
	}
	req.NowUnixMS, req.SnapshotID = clock.Add(10), cleared.SnapshotID
	restored, err := fresh.RestoreRuntimeEnhancementTargetCache(context.Background(), req)
	if err != nil || restored.AffectedTargets != 1 {
		t.Fatal("restart could not restore bounded inert raw history", restored, err)
	}
	read, err := fresh.ReadRuntimeEnhancementTargetCache(context.Background(), req)
	if err != nil || len(read.Entries) != 1 || read.Entries[0].ValidUntilUnixMS != health.ValidUntilUnixMS {
		t.Fatal("raw restore renewed sample or lost durable diagnostic evidence", read, err)
	}
	for _, entry := range reopened.scopedEnhancementLearning.view.Load().entries {
		if entry.nativeAuthenticated {
			t.Fatal("SQLite restart or restore recreated private native custody")
		}
	}
	if !reflect.DeepEqual(want.Barriers, reopened.state.RuntimeScopedTargetCache.Barriers) {
		t.Fatal("restore removed durable late-outcome barrier")
	}
	clock.Store(health.ValidUntilUnixMS)
	req.NowUnixMS = clock.Load()
	read, err = fresh.ReadRuntimeEnhancementTargetCache(context.Background(), req)
	if err != nil || len(read.Entries) != 0 || read.SavedSnapshotID != "" {
		t.Fatal("restart extended original sample or undo window", read, err)
	}
}

func TestEnhancementTargetCacheUndoCannotOverwriteNewFailureCooling(t *testing.T) {
	svc, l, lease, q, _, clock := enhancementLearningFixture(t)
	enhancementLearningIngest(t, l, lease, q, clock, "native:old-success", q.Candidates[0].Identity, "two_way", "")
	clock.Add(10)
	req := RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, NowUnixMS: clock.Load()}
	cleared, err := svc.ClearRuntimeEnhancementTargetCache(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	enhancementLearningIngest(t, l, lease, q, clock, "native:new-refused1", q.Candidates[0].Identity, "adapter_error", "connection_refused")
	enhancementLearningIngest(t, l, lease, q, clock, "native:new-refused2", q.Candidates[0].Identity, "adapter_error", "connection_refused")
	req.NowUnixMS, req.SnapshotID = clock.Add(10), cleared.SnapshotID
	restored, err := svc.RestoreRuntimeEnhancementTargetCache(context.Background(), req)
	if err != nil || restored.AffectedTargets != 0 {
		t.Fatal("undo replaced newer target evidence", restored, err)
	}
	health, ok := l.Read(lease, q, clock.Load())
	if !ok || len(health.Health) != 1 || health.Health[0].Health.State != routing.PathHealthUnhealthy {
		t.Fatal("old success cleared current hard failure cooling", health)
	}
}

func TestEnhancementTargetCacheReadReturnsFreshMixedDeadlineSummaryWithoutMutation(t *testing.T) {
	svc, _, lease, query, clock := enhancementLearningMixedDeadlineCoolingFixture(t)
	before := cloneStateFile(svc.stateStore().state)
	version := svc.stateStore().versionLocked()
	read, err := svc.ReadRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, Target: &query.Target.Identity, NowUnixMS: clock.Load()})
	if err != nil || len(read.Entries) != 1 {
		t.Fatal("current diagnostic cache read failed", read, err)
	}
	if read.CacheRevision != runtimeEnhancementTargetCacheRevision(before.RuntimeScopedTargetCache) || read.SourceStateVersion != version {
		t.Fatal("read silently updated the caller's cache or Core CAS", read)
	}
	found := false
	for _, record := range read.Entries[0].Evidence.Records {
		if record.Key.Level == routing.TargetEvidenceDial {
			found = true
			if len(record.Events) != 2 || record.Summary.State != routing.TargetEvidenceCooling || record.Summary.UnknownCount != 0 || record.Summary.FailureCount != 2 || record.Summary.CooldownUntilUnixMS <= clock.Load() || record.Summary.ValidUntilUnixMS != record.Summary.CooldownUntilUnixMS {
				t.Fatal("diagnostic read retained expired unknown or lost current hard cooldown", record)
			}
		}
	}
	if !found || !reflect.DeepEqual(before, svc.stateStore().state) || version != svc.stateStore().versionLocked() {
		t.Fatal("fresh diagnostic summary changed original stored facts or permission authority")
	}
}

func TestEnhancementTargetCacheEmptyClearPersistsBarrierAndProfileDeletionRetiresOnlyOwnHistory(t *testing.T) {
	svc, l, lease, q, _, clock := enhancementLearningFixture(t)
	clock.Add(10)
	req := RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, NowUnixMS: clock.Load()}
	cleared, err := svc.ClearRuntimeEnhancementTargetCache(context.Background(), req)
	if err != nil || cleared.AffectedTargets != 0 || len(svc.stateStore().state.RuntimeScopedTargetCache.Barriers) != 1 {
		t.Fatal("empty clear failed to fence pending old receipt", cleared, err)
	}
	enhancementLearningIngest(t, l, lease, q, clock, "native:after-clear", q.Candidates[0].Identity, "two_way", "")
	state := cloneStateFile(svc.stateStore().state)
	delete(state.Profiles, req.ProfileID)
	invalidateRuntimeEnhancementTargetDeletedProfiles(&state)
	if len(state.RuntimeScopedTargetCache.Entries) != 0 || len(state.RuntimeScopedTargetCache.Barriers) != 0 || state.RuntimeScopedTargetCache.Saved != nil || validateRuntimeEnhancementTargetCacheState(&state) != nil {
		t.Fatal("profile deletion retained orphaned cache authority/history")
	}
}

func TestEnhancementTargetCacheInstalledUncertainIngestCannotKeepOldAuthenticatedViewAfterRepair(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, learner, lease, query, _, clock := enhancementLearningFixtureWithStore(t, store)
	history := store.runtimeHistory.(*sqliteRuntimeHistoryStore)
	actualPath := history.path
	t.Cleanup(func() { history.path = actualPath; _ = svc.Close() })
	enhancementLearningIngest(t, learner, lease, query, clock, "native:before-uncertain", query.Candidates[0].Identity, "two_way", "")
	if _, ok := learner.Read(lease, query, clock.Load()); !ok {
		t.Fatal("actual confirmed hot native source missing")
	}
	now := clock.Add(10)
	witness := &enhancementLearningTestWitness{lease: lease, current: true, facts: RuntimeEnhancementTargetOutcome{Query: query, CandidateIdentity: query.Candidates[0].Identity, AttemptID: "native:uncertain-ingest", Kind: "adapter_error", ErrorKind: "connection_refused", StartedAtUnixMS: now - 5, ObservedAtUnixMS: now}}
	calls := 0
	witness.onCurrent = func() {
		calls++
		if calls == 2 {
			// Real SQLite COMMIT succeeds; the following capacity-stat check
			// fails against a deliberately absent test-only validation path.
			history.path = filepath.Join(t.TempDir(), "missing-ingest-post-commit-stat")
		}
	}
	_, err = learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	history.path = actualPath
	if err == nil || !persistenceWasInstalled(err) || !store.durabilityUncertain {
		t.Fatal("actual installed-uncertain raw ingest boundary not exercised", err)
	}
	for _, entry := range store.scopedEnhancementLearning.view.Load().entries {
		if entry.nativeAuthenticated {
			t.Fatal("installed error left prior private health active")
		}
		if entry.nativeAuthenticationOrigin != nativeAuthenticationUncertainPersist {
			t.Fatal("installed uncertainty diagnostic lost its actual publication origin")
		}
	}
	// Deliberately repair before anyone reads Current() during uncertainty.
	if err := svc.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, ok := learner.Read(lease, query, clock.Load()); ok {
		t.Fatal("repair silently revived old authenticated view after new uncertain facts")
	}
	enhancementLearningIngest(t, learner, lease, query, clock, "native:new-after-repair", query.Candidates[1].Identity, "two_way", "")
	if _, ok := learner.Read(lease, query, clock.Load()); !ok {
		t.Fatal("fresh actual current native outcome could not establish new custody after repair")
	}
}

func TestTargetClearBarrierCompactionAfter257DistinctClears(t *testing.T) {
	svc, l, lease, q, _, clock := enhancementLearningFixture(t)
	flow := scopedTransferOpened(t, l, lease, q, clock, "before-clear", q.Candidates[0].Identity, nil)
	at := clock.Add(10)
	req := RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, Target: &q.Target.Identity, NowUnixMS: at}
	if _, err := svc.ClearRuntimeEnhancementTargetCache(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 256; i++ {
		target := q.Target.Identity
		target.Value = fmt.Sprintf("target-%d.example", i)
		req.Target = &target
		if _, err := svc.ClearRuntimeEnhancementTargetCache(t.Context(), req); err != nil {
			t.Fatalf("clear %d: %v", i+1, err)
		}
	}
	now := clock.Add(1)
	w := &enhancementLearningTestWitness{lease: lease, current: true, facts: RuntimeEnhancementTargetOutcome{Query: q, CandidateIdentity: q.Candidates[1].Identity, AttemptID: "native:late", Kind: "transport_closed", StartedAtUnixMS: at - 1, ObservedAtUnixMS: now, UploadBytes: 7, DownloadBytes: 11}}
	if got, err := l.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w}); err != nil || got.Ignored != 1 || got.Accepted != 0 {
		t.Fatal(got, err)
	}
	req.NowUnixMS = clock.Add(maxEnhancementCaptureLifetimeMS + 1)
	if _, err := svc.ClearRuntimeEnhancementTargetCache(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	barriers := svc.stateStore().state.RuntimeScopedTargetCache.Barriers
	if len(barriers) != 2 || !barriers[0].blocks(flow.private.key, flow.private.facts.StartedAtUnixMS) || flow.Current() {
		t.Fatalf("established flow lost its cutoff after the capture window: %+v", barriers)
	}
	req.NowUnixMS = flow.private.positiveUntil + 1
	clock.Store(req.NowUnixMS)
	if _, err := svc.ClearRuntimeEnhancementTargetCache(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	if n := len(svc.stateStore().state.RuntimeScopedTargetCache.Barriers); n != 1 {
		t.Fatalf("%d barriers after the original flow expired", n)
	}
}

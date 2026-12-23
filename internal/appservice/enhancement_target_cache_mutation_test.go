package appservice

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestEnhancementTargetCacheJournalClearRestoreReplayAndSQLiteLoadRemainAtomic(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, learner, lease, query, _, clock := enhancementLearningFixtureWithStore(t, store)
	enhancementLearningIngest(t, learner, lease, query, clock, "native:journal-positive", query.Candidates[1].Identity, "two_way", "")
	// A journal undo restores the debit, never a live opportunity or an
	// unconfirmed single-send observation.
	cache := learner.private.cache
	debit := &runtimeShortExplorationBudget{StartedUnixMS: clock.Load(), Reserved: []uint16{0, 1}, Rechecks: 2}
	seed := cache.view.Load()
	for k, e := range seed.entries {
		e.shortBudget = debit
		e.shortOffer = &runtimeShortExplorationOffer{issued: clock.Load(), until: clock.Load() + 50_000}
		e.quiet = &scopedQuietHistory{attempt: "single-send"}
		seed.entries[k] = e
	}
	hot, ok := learner.Read(lease, query, clock.Load())
	if !ok {
		t.Fatal("actual scoped current fixture missing")
	}
	read, err := svc.ReadRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, NowUnixMS: clock.Load()})
	if err != nil {
		t.Fatal(err)
	}
	clock.Add(10)
	clear := mutationRequestForTest(t, time.UnixMilli(clock.Load()), 863001, CoreMutationClearEnhancementTargetCache, ClearRuntimeEnhancementTargetCacheMutationRequest{All: &struct{}{}, ExpectedCacheRevision: read.CacheRevision, ProfileID: lease.Binding().ProfileID})
	out, err := svc.executeCoreMutationAt(context.Background(), clear, time.UnixMilli(clock.Load()))
	if err != nil || out.State != MutationStateCommitted {
		t.Fatal("journal clear failed", out, err)
	}
	receipt, err := DecodeRuntimeEnhancementTargetCacheMutationResult(out.Result)
	if err != nil || receipt.AffectedTargets != 1 || receipt.SnapshotID == "" || receipt.ProfileID != lease.Binding().ProfileID {
		t.Fatal("committed clear compact receipt invalid", receipt, err)
	}
	if _, ok := learner.Read(lease, query, clock.Load()); ok {
		t.Fatal("journal terminal clear did not atomically retire current hot view")
	}
	before := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	clock.Add(10)
	replay, err := svc.executeCoreMutationAt(context.Background(), clear, time.UnixMilli(clock.Load()))
	if err != nil || !replay.Replayed || !reflect.DeepEqual(before, store.state.RuntimeScopedTargetCache) {
		t.Fatal("clear terminal replay changed original snapshot/barrier", replay, err)
	}
	read, err = svc.ReadRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: receipt.ProfileID, NowUnixMS: clock.Load()})
	if err != nil || read.SavedSnapshotID != receipt.SnapshotID {
		t.Fatal(read, err)
	}
	restore := mutationRequestForTest(t, time.UnixMilli(clock.Load()), 863002, CoreMutationRestoreEnhancementTargetCache, RestoreRuntimeEnhancementTargetCacheMutationRequest{ExpectedCacheRevision: read.CacheRevision, ProfileID: receipt.ProfileID, SnapshotID: receipt.SnapshotID})
	out, err = svc.executeCoreMutationAt(context.Background(), restore, time.UnixMilli(clock.Load()))
	if err != nil || out.State != MutationStateCommitted {
		t.Fatal("journal restore failed", out, err)
	}
	for _, entry := range cache.view.Load().entries {
		if !reflect.DeepEqual(entry.shortBudget, debit) || entry.shortOffer != nil || entry.quiet != nil {
			t.Fatal("journal undo lost the debit or revived private comparison evidence")
		}
	}
	after, ok := learner.Read(lease, query, clock.Load())
	if !ok || after.ValidUntilUnixMS != hot.ValidUntilUnixMS || after.ObservedAtUnixMS != hot.ObservedAtUnixMS {
		t.Fatal("same-process restore lost private receipt custody or extended original sample", after)
	}
	invalid := store.state
	invalid.RuntimeScopedTargetCache = cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	if len(invalid.RuntimeScopedTargetCache.Entries) != 1 || invalid.RuntimeScopedTargetCache.Entries[0].ShortBudget == nil {
		t.Fatal("missing persisted trial allowance")
	}
	invalid.RuntimeScopedTargetCache.Entries[0].ShortBudget.Rechecks = shortReviewRoundLimit + 1
	if validateRuntimeEnhancementTargetCacheState(&invalid) == nil {
		t.Fatal("overspent comparison allowance was accepted on reload")
	}
	before = cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	replay, err = svc.executeCoreMutationAt(context.Background(), restore, time.UnixMilli(clock.Add(10)))
	if err != nil || !replay.Replayed || !reflect.DeepEqual(before, store.state.RuntimeScopedTargetCache) {
		t.Fatal("restore replay renewed sample", replay, err)
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal("journal/cache receipt failed actual SQLite reload", err)
	}
	fresh := newServiceWithStore(reopened)
	t.Cleanup(func() { _ = fresh.Close() })
	queryOutcome, err := fresh.QueryCoreMutation(context.Background(), CoreMutationQueryRequest{LogicalID: clear.LogicalID})
	if err != nil || queryOutcome.State != MutationStateCommitted {
		t.Fatal("reopened normal Query lost current typed compact receipt", queryOutcome, err)
	}
	if _, err := DecodeRuntimeEnhancementTargetCacheMutationResult(queryOutcome.Result); err != nil || len(reopened.enhancementGrantCommitted) != 0 {
		t.Fatal("restart corrupt receipt or revived private confirmation", err)
	}
}

func TestEnhancementTargetCacheJournalSQLiteFailureDoesNotPublishPartialClearAndRetryCommits(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, learner, lease, query, _, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	enhancementLearningIngest(t, learner, lease, query, clock, "native:disk-positive", query.Candidates[1].Identity, "two_way", "")
	before := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	db := store.runtimeHistory.(*sqliteRuntimeHistoryStore).db
	if _, err := db.Exec("CREATE TRIGGER fail_scoped_cache_clear BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT,'scoped cache disk failure'); END"); err != nil {
		t.Fatal(err)
	}
	request := mutationRequestForTest(t, time.UnixMilli(clock.Load()), 863020, CoreMutationClearEnhancementTargetCache, ClearRuntimeEnhancementTargetCacheMutationRequest{All: &struct{}{}, ExpectedCacheRevision: runtimeEnhancementTargetCacheRevision(before), ProfileID: lease.Binding().ProfileID})
	out, err := svc.executeCoreMutationAt(context.Background(), request, time.UnixMilli(clock.Load()))
	if err != nil || out.State != MutationStateReserved || out.ErrorCode != "persistence_failed" || !reflect.DeepEqual(before, store.state.RuntimeScopedTargetCache) || store.scopedEnhancementCacheMutation != nil {
		t.Fatal("failed SQLite transaction published partial cache/journal effect or leaked writer", out, err)
	}
	if _, ok := learner.Read(lease, query, clock.Load()); !ok {
		t.Fatal("rolled-back clear retired untouched actual native health")
	}
	if _, err := db.Exec("DROP TRIGGER fail_scoped_cache_clear"); err != nil {
		t.Fatal(err)
	}
	out, err = svc.executeCoreMutationAt(context.Background(), request, time.UnixMilli(clock.Add(10)))
	if err != nil || out.State != MutationStateCommitted {
		t.Fatal("ordinary same logical request could not retry rejected SQLite write", out, err)
	}
	if _, ok := learner.Read(lease, query, clock.Load()); ok {
		t.Fatal("successful retried clear did not retire old native view")
	}
}

func TestEnhancementTargetCacheJournalExpiryRejectsWithoutRetiringOrRenewingRawSample(t *testing.T) {
	svc, learner, lease, query, _, clock := enhancementLearningFixture(t)
	enhancementLearningIngest(t, learner, lease, query, clock, "native:expiry-positive", query.Candidates[1].Identity, "two_way", "")
	before := cloneRuntimeEnhancementTargetCacheState(svc.stateStore().state.RuntimeScopedTargetCache)
	now := time.UnixMilli(clock.Load())
	request := mutationRequestWithTimesForTest(t, now.Add(-time.Minute), now.Add(time.Millisecond), 863030, CoreMutationClearEnhancementTargetCache, ClearRuntimeEnhancementTargetCacheMutationRequest{All: &struct{}{}, ExpectedCacheRevision: runtimeEnhancementTargetCacheRevision(before), ProfileID: lease.Binding().ProfileID})
	out, err := svc.executeCoreMutationAt(context.Background(), request, now.Add(time.Millisecond))
	if err != nil || out.State != MutationStateExpired || !out.Terminal || !reflect.DeepEqual(before, svc.stateStore().state.RuntimeScopedTargetCache) {
		t.Fatal("expired ordinary command mutated or renewed cache", out, err)
	}
	if _, ok := learner.Read(lease, query, clock.Load()); !ok {
		t.Fatal("expired command retired independent current actual cache")
	}
}

func TestEnhancementTargetCacheJournalInstalledUncertainRestoreKeepsRawButDropsPrivateHealth(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, learner, lease, query, _, clock := enhancementLearningFixtureWithStore(t, store)
	history := store.runtimeHistory.(*sqliteRuntimeHistoryStore)
	actualPath := history.path
	t.Cleanup(func() { history.path = actualPath; _ = svc.Close() })
	enhancementLearningIngest(t, learner, lease, query, clock, "native:uncertain-positive", query.Candidates[1].Identity, "two_way", "")
	hot, ok := learner.Read(lease, query, clock.Load())
	if !ok {
		t.Fatal("actual scoped fixture missing before uncertain boundary")
	}
	cleared, err := svc.ClearRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, NowUnixMS: clock.Add(10)})
	if err != nil {
		t.Fatal(err)
	}
	request := mutationRequestForTest(t, time.UnixMilli(clock.Load()), 863040, CoreMutationRestoreEnhancementTargetCache, RestoreRuntimeEnhancementTargetCacheMutationRequest{ExpectedCacheRevision: runtimeEnhancementTargetCacheRevision(store.state.RuntimeScopedTargetCache), ProfileID: lease.Binding().ProfileID, SnapshotID: cleared.SnapshotID})
	calls := 0
	out, err := svc.executeCoreMutationWithClock(context.Background(), request, func() time.Time {
		calls++
		if calls == 4 {
			// Inject a post-COMMIT database-stat failure, not a rollback or fake
			// permission. The real SQLite connection keeps its original DB.
			history.path = filepath.Join(t.TempDir(), "missing-post-commit-stat")
		}
		return time.UnixMilli(clock.Load())
	})
	history.path = actualPath
	if err != nil || out.State != MutationStateCommitted || !out.DurabilityUncertain || len(store.state.RuntimeScopedTargetCache.Entries) != 1 || !store.durabilityUncertain || store.scopedEnhancementCacheMutation != nil {
		t.Fatal("installed uncertain SQLite outcome lost atomic history or leaked cache writer", out, err)
	}
	for _, entry := range store.scopedEnhancementLearning.view.Load().entries {
		if entry.nativeAuthenticated || scopedCacheEntryUntil(runtimeEnhancementTargetCacheStoredEntry{Snapshot: entry.snapshot}) != hot.ValidUntilUnixMS {
			t.Fatal("uncertain restore recreated authenticated success or renewed original sample")
		}
	}
	if len(store.scopedEnhancementLearning.savedAuthenticated) != 0 {
		t.Fatal("uncertain installed restore retained undo native custody")
	}
	if err := svc.Flush(context.Background()); err != nil {
		t.Fatal("ordinary durability reconciliation failed", err)
	}
	if _, ok := learner.Read(lease, query, clock.Load()); ok {
		t.Fatal("durability reconciliation promoted raw history back to executable health")
	}
}

func TestEnhancementTargetCacheJournalRejectsMissingScopeForeignJSONAndStaleCAS(t *testing.T) {
	svc, learner, lease, query, _, clock := enhancementLearningFixture(t)
	enhancementLearningIngest(t, learner, lease, query, clock, "native:cas1", query.Candidates[0].Identity, "two_way", "")
	profile := lease.Binding().ProfileID
	revision := runtimeEnhancementTargetCacheRevision(svc.stateStore().state.RuntimeScopedTargetCache)
	for _, p := range []ClearRuntimeEnhancementTargetCacheMutationRequest{
		{ExpectedCacheRevision: revision, ProfileID: profile},
		{All: &struct{}{}, Target: &query.Target.Identity, ExpectedCacheRevision: revision, ProfileID: profile},
	} {
		raw, _ := json.Marshal(p)
		if _, _, _, err := canonicalRuntimeEnhancementTargetCacheMutationPayload(CoreMutationClearEnhancementTargetCache, raw); err == nil {
			t.Fatal("Go journal accepted missing/ambiguous explicit clear scope")
		}
	}
	raw := []byte(`{"all":{},"expected_cache_revision":"` + revision + `","facts":[],"profile_id":"` + profile + `"}`)
	if _, _, _, err := canonicalRuntimeEnhancementTargetCacheMutationPayload(CoreMutationClearEnhancementTargetCache, raw); err == nil {
		t.Fatal("JSON evidence entered current scoped cache command")
	}
	enhancementLearningIngest(t, learner, lease, query, clock, "native:cas2", query.Candidates[1].Identity, "two_way", "")
	before := cloneRuntimeEnhancementTargetCacheState(svc.stateStore().state.RuntimeScopedTargetCache)
	request := mutationRequestForTest(t, time.UnixMilli(clock.Load()), 863010, CoreMutationClearEnhancementTargetCache, ClearRuntimeEnhancementTargetCacheMutationRequest{All: &struct{}{}, ExpectedCacheRevision: revision, ProfileID: profile})
	out, err := svc.executeCoreMutationAt(context.Background(), request, time.UnixMilli(clock.Load()))
	if err != nil || out.State != MutationStateRejectedTerminal || !reflect.DeepEqual(before, svc.stateStore().state.RuntimeScopedTargetCache) {
		t.Fatal("stale CAS overwrote newer genuine native facts", out, err)
	}
	if _, ok := learner.Read(lease, query, clock.Load()); !ok || svc.stateStore().scopedEnhancementCacheMutation != nil {
		t.Fatal("rejected journal retired current cache or leaked writer")
	}
}

func TestEnhancementTargetCacheJournalExactTargetLexicalCommandPreservesOtherActualHistory(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, learner, lease, query, _, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	other := query
	other.Target.Identity.Value = "independent.example"
	enhancementLearningIngest(t, learner, lease, query, clock, "native:clear-one", query.Candidates[0].Identity, "two_way", "")
	enhancementLearningIngest(t, learner, lease, other, clock, "native:retain-other", other.Candidates[1].Identity, "two_way", "")
	original, originalOK := learner.Read(lease, query, clock.Load())
	independent, independentOK := learner.Read(lease, other, clock.Load())
	if !originalOK || !independentOK {
		t.Fatal("normal confirmed genuine trusted-port history was not hot")
	}
	profile := lease.Binding().ProfileID
	read, err := svc.ReadRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: profile, NowUnixMS: clock.Load()})
	if err != nil || len(read.Entries) != 2 {
		t.Fatal(read, err)
	}
	// Generic protobuf and Android canonicalization recursively encode lexical
	// map keys. Do not use TargetIdentity's unrelated persisted struct order.
	target := query.Target.Identity
	payload := map[string]any{"expected_cache_revision": read.CacheRevision, "profile_id": profile, "target": map[string]any{
		"family": target.Family, "kind": target.Kind, "port": target.Port, "protocol": target.Protocol, "value": target.Value,
	}}
	request := mutationRequestForTest(t, time.UnixMilli(clock.Add(10)), 863020, CoreMutationClearEnhancementTargetCache, payload)
	canonical, _, err := canonicalCoreMutationPayload(request.Operation, request.Payload)
	if err != nil || !bytesContain(canonical, []byte(`"target":{"family":"any","kind":"domain","port":443,"protocol":"tcp","value":"same.example"}`)) {
		t.Fatal("normal typed command differs from lexical cross-language target identity", string(canonical), err)
	}
	originalProfile := cloneStoredProfile(store.state.Profiles[profile])
	grantState := cloneStateFile(store.state).EnhancementGrants
	outcome, err := svc.executeCoreMutationAt(context.Background(), request, time.UnixMilli(clock.Load()))
	if err != nil || outcome.State != MutationStateCommitted {
		t.Fatal("normal lexical exact-target journal command was rejected", outcome, err)
	}
	receipt, err := DecodeRuntimeEnhancementTargetCacheMutationResult(outcome.Result)
	if err != nil || receipt.ProfileID != profile || receipt.AffectedTargets != 1 || receipt.SnapshotID == "" {
		t.Fatal("exact-target compact receipt is not accurate", receipt, err)
	}
	if _, ok := learner.Read(lease, query, clock.Load()); ok {
		t.Fatal("exact target command did not clear current original target history")
	}
	remaining, ok := learner.Read(lease, other, clock.Load())
	if !ok || !reflect.DeepEqual(remaining, independent) {
		t.Fatal("exact-target clear broadened scope or changed independent original sample", independent, remaining)
	}
	cache := store.state.RuntimeScopedTargetCache
	if cache.Saved == nil || len(cache.Saved.Entries) != 1 || cache.Saved.Entries[0].Key.Target != target || len(cache.Barriers) != 1 || cache.Barriers[0].Target != target || !reflect.DeepEqual(store.state.Profiles[profile], originalProfile) || !reflect.DeepEqual(store.state.EnhancementGrants, grantState) {
		t.Fatal("target clear rewrote consent/configuration or saved an all-target undo")
	}
	before := cloneRuntimeEnhancementTargetCacheState(cache)
	replayed, err := svc.executeCoreMutationAt(context.Background(), request, time.UnixMilli(clock.Add(10)))
	if err != nil || !replayed.Replayed || !reflect.DeepEqual(outcome.Result, replayed.Result) || !reflect.DeepEqual(before, store.state.RuntimeScopedTargetCache) {
		t.Fatal("target clear terminal replay changed exact receipt or raw sample window", replayed, err)
	}
	queried, err := svc.QueryCoreMutation(context.Background(), CoreMutationQueryRequest{LogicalID: request.LogicalID})
	if err != nil || queried.State != MutationStateCommitted || !reflect.DeepEqual(queried.Result, outcome.Result) {
		t.Fatal("target clear query lost compact exact journal outcome", queried, err)
	}
	read, err = svc.ReadRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: profile, NowUnixMS: clock.Load()})
	if err != nil || len(read.Entries) != 1 || read.Entries[0].Target != other.Target.Identity {
		t.Fatal("exact target read did not retain only the independent target", read, err)
	}
	restore := mutationRequestForTest(t, time.UnixMilli(clock.Load()), 863021, CoreMutationRestoreEnhancementTargetCache, RestoreRuntimeEnhancementTargetCacheMutationRequest{ExpectedCacheRevision: read.CacheRevision, ProfileID: profile, SnapshotID: receipt.SnapshotID})
	outcome, err = svc.executeCoreMutationAt(context.Background(), restore, time.UnixMilli(clock.Load()))
	after, ok := learner.Read(lease, query, clock.Load())
	if err != nil || outcome.State != MutationStateCommitted || !ok || !reflect.DeepEqual(after, original) {
		t.Fatal("exact target undo did not preserve actual source custody and original sample deadlines", after, outcome, err)
	}
}

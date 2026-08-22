package appservice

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"testing"
)

// These exercise the existing persistence boundary over trusted-port Core
// fixtures. Saved rows are raw history, never native sockets or capabilities.
type savedCloneTestFixture struct {
	store *stateStore
	cache *runtimeEnhancementTargetLearningStore
	view  *runtimeEnhancementTargetLearningView
}

func newSavedCloneTestFixture(t *testing.T, sqlite, transfer bool) savedCloneTestFixture {
	t.Helper()
	var store *stateStore
	if sqlite {
		var err error
		store, err = newFileStore(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
	} else {
		store = newMemoryStore()
	}
	svc, learner, lease, query, _, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	if transfer {
		scopedTransferThree(t, learner, lease, query, clock, "saved-clone-baseline", query.Candidates[0].Identity, nil, 64<<10)
	} else {
		enhancementLearningIngest(t, learner, lease, query, clock, "saved-clone-original", query.Candidates[0].Identity, "two_way", "")
	}
	cleared, err := svc.ClearRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{
		ProfileID: lease.Binding().ProfileID, NowUnixMS: clock.Add(10),
	})
	state := store.state.RuntimeScopedTargetCache
	if err != nil || cleared.AffectedTargets != 1 || state == nil || state.Saved == nil {
		t.Fatal("original clear did not produce a saved raw snapshot", cleared, err)
	}
	return savedCloneTestFixture{store: store, cache: learner.private.cache, view: learner.private.cache.view.Load()}
}

func TestEnhancementTargetSavedCloneMatchesOriginalPersistenceSelection(t *testing.T) {
	for _, name := range []string{"previous_nil", "saved_nil", "saved_entries_nil", "saved_entries_empty", "saved_populated", "override_nil", "override_non_nil", "override_first_only"} {
		t.Run(name, func(t *testing.T) {
			f := newSavedCloneTestFixture(t, false, false)
			previous := cloneRuntimeEnhancementTargetCacheState(f.store.state.RuntimeScopedTargetCache)
			var override []*runtimeEnhancementTargetCacheSaved
			switch name {
			case "previous_nil":
				previous = nil
			case "saved_nil":
				previous.Saved = nil
			case "saved_entries_nil":
				previous.Saved.Entries = nil
			case "saved_entries_empty":
				previous.Saved.Entries = []runtimeEnhancementTargetCacheStoredEntry{}
			case "override_nil":
				override = []*runtimeEnhancementTargetCacheSaved{nil}
			case "override_non_nil", "override_first_only":
				first := cloneRuntimeEnhancementTargetCacheState(previous).Saved
				first.ID = "sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
				override = []*runtimeEnhancementTargetCacheSaved{first}
				if name == "override_first_only" {
					override = append(override, &runtimeEnhancementTargetCacheSaved{ID: "ignored-second-override"})
				}
			}
			f.store.state.RuntimeScopedTargetCache = previous
			// The reference is the pre-optimization value contract. Persistence
			// itself is exercised below, rather than a second copy of its branch.
			want := runtimeEnhancementTargetCacheStateFromView(f.view)
			if previous != nil {
				want.Saved = cloneRuntimeEnhancementTargetCacheState(previous).Saved
			}
			if len(override) != 0 {
				want.Saved = override[0]
			}
			version := f.store.versionLocked()
			if err := persistRuntimeEnhancementTargetLearningView(context.Background(), f.store, f.cache, f.view, override...); err != nil {
				t.Fatal("persist original Saved selection", err)
			}
			got := f.store.state.RuntimeScopedTargetCache
			gotJSON, gotErr := json.Marshal(got)
			wantJSON, wantErr := json.Marshal(want)
			if gotErr != nil || wantErr != nil || !reflect.DeepEqual(got, want) || !bytes.Equal(gotJSON, wantJSON) {
				t.Fatal("Saved selection changed persisted values or nil/empty representation", gotErr, wantErr)
			}
			if f.store.versionLocked().Generation != version.Generation+1 || f.cache.view.Load() != f.view {
				t.Fatal("raw persistence changed version advancement or published private RAM")
			}
			if len(override) != 0 {
				if got.Saved != override[0] {
					t.Fatal("override lost the original direct first-pointer semantics")
				}
			} else if previous != nil && previous.Saved != nil && got.Saved == previous.Saved {
				t.Fatal("normal Saved retention borrowed the previous mutable snapshot")
			}
		})
	}
}

func mutateSavedCloneNestedForTest(t *testing.T, saved *runtimeEnhancementTargetCacheSaved) {
	t.Helper()
	if saved == nil || len(saved.Entries) != 1 {
		t.Fatal("nested Saved fixture missing")
	}
	entry := &saved.Entries[0]
	if len(entry.Candidates) == 0 || len(entry.Snapshot.Records) == 0 || len(entry.Snapshot.Records[0].Events) == 0 ||
		entry.Transfer == nil || len(entry.Transfer.Decision.Samples) == 0 || len(entry.Transfer.Decision.Samples[0].AdapterChain) == 0 ||
		entry.Transfer.Decision.Baseline == nil || entry.Transfer.Decision.Trial == nil {
		t.Fatal("nested Saved fixture lacks actual candidate, event, sample or trial metadata")
	}
	saved.ID += "-mutated"
	entry.Candidates[0].Identity += "-mutated"
	entry.Snapshot.Records[0].Events[0].AttemptID += "-mutated"
	entry.Transfer.Decision.Samples[0].AdapterChain[0] += "-mutated"
	entry.Transfer.Decision.Baseline.ProfileID += "-mutated"
	entry.Transfer.Decision.Trial.ValidUntilUnixMS++
}

func TestEnhancementTargetSavedCloneOwnsNestedRawDataIndependently(t *testing.T) {
	f := newSavedCloneTestFixture(t, false, true)
	original := f.store.state.RuntimeScopedTargetCache.Saved
	rollback := cloneStateFile(f.store.state)
	want := cloneRuntimeEnhancementTargetCacheState(f.store.state.RuntimeScopedTargetCache).Saved
	if err := persistRuntimeEnhancementTargetLearningView(context.Background(), f.store, f.cache, f.view); err != nil {
		t.Fatal(err)
	}
	candidate := f.store.state.RuntimeScopedTargetCache.Saved
	// Keep service cleanup on valid raw state even if an alias assertion fails.
	defer func() { f.store.state.RuntimeScopedTargetCache.Saved = want }()
	if candidate == original || candidate == rollback.RuntimeScopedTargetCache.Saved {
		t.Fatal("candidate borrowed previous or rollback Saved pointer")
	}
	mutateSavedCloneNestedForTest(t, original)
	if !reflect.DeepEqual(candidate, want) || !reflect.DeepEqual(rollback.RuntimeScopedTargetCache.Saved, want) {
		t.Fatal("mutating previous nested data changed candidate or rollback")
	}
	originalMutated := cloneRuntimeEnhancementTargetCacheState(&runtimeEnhancementTargetCacheState{Saved: original}).Saved
	mutateSavedCloneNestedForTest(t, candidate)
	if !reflect.DeepEqual(original, originalMutated) || !reflect.DeepEqual(rollback.RuntimeScopedTargetCache.Saved, want) {
		t.Fatal("mutating candidate nested data changed previous or rollback")
	}
}

func TestEnhancementTargetSavedCloneValidationRollbackKeepsIndependentSnapshot(t *testing.T) {
	f := newSavedCloneTestFixture(t, false, false)
	original := f.store.state.RuntimeScopedTargetCache.Saved
	before, version := cloneStateFile(f.store.state), f.store.versionLocked()
	invalid := *f.view
	invalid.observedAt = 0
	if err := persistRuntimeEnhancementTargetLearningView(context.Background(), f.store, f.cache, &invalid); err != ErrRuntimeEnhancementTargetLearning {
		t.Fatal("invalid candidate did not take the original validation rollback", err)
	}
	if !reflect.DeepEqual(before, f.store.state) || version != f.store.versionLocked() || f.cache.view.Load() != f.view {
		t.Fatal("validation failure changed prior state, version or private view")
	}
	restored := f.store.state.RuntimeScopedTargetCache.Saved
	if restored == original {
		t.Fatal("rollback borrowed the original Saved pointer")
	}
	original.Entries[0].Candidates[0].Identity += "-detached-mutation"
	if !reflect.DeepEqual(restored, before.RuntimeScopedTargetCache.Saved) {
		t.Fatal("rollback Saved retained a nested alias to previous state")
	}
}

func TestEnhancementTargetSavedCloneSQLiteRollbackKeepsIndependentSnapshot(t *testing.T) {
	f := newSavedCloneTestFixture(t, true, false)
	original := f.store.state.RuntimeScopedTargetCache.Saved
	before, version := cloneStateFile(f.store.state), f.store.versionLocked()
	db := f.store.runtimeHistory.(*sqliteRuntimeHistoryStore).db
	if _, err := db.Exec("CREATE TRIGGER fail_saved_clone BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT,'saved clone rollback'); END"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("DROP TRIGGER IF EXISTS fail_saved_clone") })
	next := *f.view
	next.observedAt++
	err := persistRuntimeEnhancementTargetLearningView(context.Background(), f.store, f.cache, &next)
	if err == nil || persistenceWasInstalled(err) || !reflect.DeepEqual(before, f.store.state) || version != f.store.versionLocked() || f.cache.view.Load() != f.view {
		t.Fatal("actual SQLite rollback changed Saved, version or private view", err)
	}
	restored := f.store.state.RuntimeScopedTargetCache.Saved
	if restored == original {
		t.Fatal("SQLite rollback borrowed the original Saved pointer")
	}
	original.Entries[0].Candidates[0].Identity += "-detached-mutation"
	if !reflect.DeepEqual(restored, before.RuntimeScopedTargetCache.Saved) {
		t.Fatal("SQLite rollback Saved retained a nested alias to previous state")
	}
	if _, err := db.Exec("DROP TRIGGER fail_saved_clone"); err != nil {
		t.Fatal(err)
	}
	loaded, err := f.store.coreState.Load()
	if err != nil || !reflect.DeepEqual(before.RuntimeScopedTargetCache, loaded.state.RuntimeScopedTargetCache) {
		t.Fatal("failed candidate changed the actual durable Saved snapshot", err)
	}
}

func TestEnhancementTargetSavedCloneRawHistoryDoesNotRestoreAuthority(t *testing.T) {
	f := newSavedCloneTestFixture(t, false, true)
	want := cloneRuntimeEnhancementTargetCacheState(f.store.state.RuntimeScopedTargetCache).Saved
	if err := persistRuntimeEnhancementTargetLearningView(context.Background(), f.store, f.cache, f.view); err != nil {
		t.Fatal(err)
	}
	raw := cloneRuntimeEnhancementTargetCacheState(f.store.state.RuntimeScopedTargetCache)
	if !reflect.DeepEqual(raw.Saved, want) {
		t.Fatal("retaining Saved changed its raw metadata or original expiry")
	}
	// Copying saved facts into the raw active projection cannot reconstruct the
	// separate process-local savedAuthenticated map or any private capability.
	raw.Entries = raw.Saved.Entries
	loaded := newRuntimeEnhancementTargetLearningStore(raw)
	if len(loaded.view.Load().entries) != 1 || len(loaded.savedAuthenticated) != 0 {
		t.Fatal("raw load lost the original entry or fabricated saved custody")
	}
	for _, entry := range loaded.view.Load().entries {
		if entry.nativeAuthenticated || entry.transferAuthenticated || entry.trial != nil || entry.completedPassive != nil ||
			entry.chainFence != nil || entry.comparisonFence != nil || len(entry.chainCaptures) != 0 || entry.nativeAuthenticationOrigin != nativeAuthenticationRawLoad {
			t.Fatal("Saved JSON reconstructed private authentication or allowance")
		}
		if entry.transfer == nil || entry.transfer.Decision.Trial == nil || !reflect.DeepEqual(entry.transfer, want.Entries[0].Transfer) ||
			entry.transfer.Decision.Trial.ValidUntilUnixMS != want.Entries[0].Transfer.Decision.Trial.ValidUntilUnixMS {
			t.Fatal("inert load lost the original raw trial issuance or changed its deadline")
		}
	}
}

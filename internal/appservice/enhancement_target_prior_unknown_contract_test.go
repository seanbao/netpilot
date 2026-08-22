package appservice

import (
	"testing"
)

// Negative read-model contract, not executable/native authority. The Core
// finalizer must not keep a known-false historical label after removing the
// only known-false facets. Android's existing validator correctly rejects it.
func TestScopedCacheUnknownAuthorityKeepsPriorStateAndFacetsConsistent(t *testing.T) {
	svc, learner, lease, query, _, clock := enhancementLearningFixture(t)
	enhancementLearningIngest(t, learner, lease, query, clock, "prior-state-contract", query.Candidates[0].Identity, "two_way", "")
	store := svc.stateStore()
	request := RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, NowUnixMS: clock.Load()}
	store.mu.Lock()
	snapshot := captureScopedCacheReadSnapshotLocked(store, request)
	store.mu.Unlock()
	for _, expired := range []bool{false, true} {
		no := false
		until := clock.Load() + 1000
		if expired {
			until = clock.Load()
		}
		result := RuntimeEnhancementTargetCacheReadResult{Entries: []RuntimeEnhancementTargetCacheEntry{{
			SetupPriors: []RuntimeEnhancementProxySetupPrior{{State: "historical", SourceCurrent: &no,
				PermissionCurrent: &no, EligibleForRank: &no, ValidUntilUnixMS: until}},
			ResponseStartPriors: []RuntimeEnhancementResponseStartPrior{{State: "historical", SourceCurrent: &no,
				PermissionCurrent: &no, EligibleForRank: &no, ValidUntilUnixMS: until}},
		}}}
		// Hold the ordinary read's final authority mutex to exercise its real
		// unknown-facet downgrade, never grant a fake positive Current witness.
		store.mu.Lock()
		finalizeScopedCacheReadSnapshot(store, snapshot, request, &result)
		store.mu.Unlock()
		want := "observed_only"
		if expired {
			want = "historical" // Expiry independently supports this label.
		}
		setup, response := result.Entries[0].SetupPriors[0], result.Entries[0].ResponseStartPriors[0]
		if setup.State != want || response.State != want || setup.SourceCurrent != nil || setup.PermissionCurrent != nil ||
			response.SourceCurrent != nil || response.PermissionCurrent != nil || setup.EligibleForRank == nil || *setup.EligibleForRank ||
			response.EligibleForRank == nil || *response.EligibleForRank || setup.ValidUntilUnixMS != until || response.ValidUntilUnixMS != until {
			t.Fatal("unknown authority contradicts prior state or changes deadline", expired, setup, response)
		}
	}
}

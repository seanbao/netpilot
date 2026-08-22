package appservice

import (
	"context"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

// Trusted-port Core concurrency controls, not Native socket provenance proof.
// The separate Mobile test uses genuine Native actors and cold terminal I/O.
func TestScopedCacheUnlockedReadFinalAuthorityChangesNeverRetainPositiveFacets(t *testing.T) {
	for _, change := range []string{"stable", "revoke", "catalog", "configuration", "closed", "uncertain", "live-view", "busy", "clear", "collection-epoch", "slot-epoch", "anchor", "comparison-withdraw", "trial-suspended"} {
		t.Run(change, func(t *testing.T) {
			svc, l, lease, q, base, clock := enhancementLearningFixture(t)
			scopedTransferThree(t, l, lease, q, clock, "unlocked-baseline", q.Candidates[0].Identity, nil, 64<<10)
			reader := &scopedTransferCurrentTestReader{enhancementExecutionTestReader: base, clock: clock.Load}
			config := runtimeConfigForMutationTest(t, svc, lease.Binding().ProfileID)
			pub := base.runtimeCatalogTestReader.capture.Publication
			if _, err := svc.AdmitRuntimeRouteCatalog(context.Background(), RuntimeCatalogAdmissionRequest{ProfileID: config.ProfileID, ExpectedStateVersion: config.StateVersion,
				ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: pub.OwnerEpoch, ExpectedArtifactSHA256: pub.ArtifactSHA256, NowUnixMS: clock.Load()}, reader); err != nil {
				t.Fatal(err)
			}
			store := svc.stateStore()
			beforeVersion := store.versionLocked()
			beforeRevision := runtimeEnhancementTargetCacheRevision(store.state.RuntimeScopedTargetCache)
			entered, release := make(chan struct{}), make(chan struct{})
			var calls atomic.Int32
			reader.read = func(ctx context.Context, _ RuntimeEnhancementTargetTransferCurrentRequest) (RuntimeEnhancementTargetTransferCurrentObservation, error) {
				calls.Add(1)
				close(entered)
				select {
				case <-release:
				case <-ctx.Done():
					return RuntimeEnhancementTargetTransferCurrentObservation{}, ctx.Err()
				}
				yes := true
				return RuntimeEnhancementTargetTransferCurrentObservation{SourceCurrent: &yes, ObservedAtUnixMS: clock.Load()}, nil
			}
			done := make(chan struct{})
			var result RuntimeEnhancementTargetCacheReadResult
			var err error
			go func() {
				result, err = svc.ReadRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, NowUnixMS: clock.Load()})
				close(done)
			}()
			select {
			case <-entered:
			case <-time.After(time.Second):
				close(release)
				t.Fatal("read facet not entered")
			}
			// The real query must release Core.mu before entering its trusted read
			// facet. All modeled state changes below remain under the real mutex.
			if !store.mu.TryLock() {
				close(release)
				t.Fatal("native read still owns Core.mu")
			}
			switch change {
			case "revoke":
				store.enhancementGrantCommitted = nil
			case "catalog":
				store.runtimeCatalogAccepted = nil
			case "configuration":
				profile := store.state.Profiles[lease.Binding().ProfileID]
				profile.ContentRef.ContentSHA256 = "sha256:changed"
				store.state.Profiles[lease.Binding().ProfileID] = profile
			case "closed":
				store.lifecycle = stateLifecycleClosed
			case "uncertain":
				store.durabilityUncertain = true
			case "live-view":
				old := store.scopedEnhancementLearning.view.Load()
				next := *old
				store.scopedEnhancementLearning.view.Store(&next)
			case "collection-epoch":
				store.state.EnhancementGrants.Epoch++
			case "slot-epoch":
				for i := range store.state.EnhancementGrants.Slots {
					if store.state.EnhancementGrants.Slots[i].Record != nil && store.state.EnhancementGrants.Slots[i].Record.ID == lease.Binding().RecordID {
						store.state.EnhancementGrants.Slots[i].Revision++
					}
				}
			case "anchor":
				anchor := store.enhancementGrantCommitted[lease.Binding().RecordID]
				anchor.TerminalValidated = anchor.TerminalValidated.Add(time.Nanosecond)
				store.enhancementGrantCommitted[lease.Binding().RecordID] = anchor
			case "comparison-withdraw":
				for _, entry := range store.scopedEnhancementLearning.view.Load().entries {
					if entry.comparisonFence != nil {
						entry.comparisonFence.withdraw()
					}
				}
			case "trial-suspended":
				for _, entry := range store.scopedEnhancementLearning.view.Load().entries {
					if entry.trial != nil && entry.trial.private != nil {
						entry.trial.private.suspended.Store(true)
					}
				}
			}
			if change != "busy" {
				store.mu.Unlock()
			}
			if change == "clear" {
				if _, err := svc.ClearRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, NowUnixMS: clock.Load()}); err != nil {
					close(release)
					t.Fatal("real clear during paused native read", err)
				}
			}
			close(release)
			select {
			case <-done:
			case <-time.After(time.Second):
				if change == "busy" {
					store.mu.Unlock()
				}
				t.Fatal("final current facets blocked on Core.mu")
			}
			if change == "busy" {
				store.mu.Unlock()
			}
			if err != nil || calls.Load() != 1 || result.SourceStateVersion != beforeVersion || result.CacheRevision != beforeRevision || len(result.Entries) != 1 {
				t.Fatal("query lost original snapshot/call count", err, calls.Load(), result)
			}
			row := result.Entries[0]
			if change == "stable" {
				if row.Transfer == nil || row.Transfer.Current == nil || row.Transfer.Current.SourceCurrent == nil || !*row.Transfer.Current.SourceCurrent || row.Transfer.Current.PermissionCurrent == nil || !*row.Transfer.Current.PermissionCurrent {
					t.Fatal("unchanged genuine Core permission/source lost positive control", row.Transfer)
				}
				return
			}
			if change == "comparison-withdraw" || change == "trial-suspended" {
				if row.Transfer == nil || row.Transfer.Current == nil || row.Transfer.Current.SourceCurrent == nil || !*row.Transfer.Current.SourceCurrent || row.Transfer.Current.PermissionCurrent == nil || !*row.Transfer.Current.PermissionCurrent || row.Transfer.Current.ReceiptCustodyCurrent == nil || *row.Transfer.Current.ReceiptCustodyCurrent || row.Transfer.Current.Trial != nil {
					t.Fatal("transfer withdrawal conflated source/permission or retained custody", row.Transfer)
				}
				return
			}
			if row.Transfer == nil || row.Transfer.Current == nil || row.Transfer.Current.SourceCurrent != nil || row.Transfer.Current.PermissionCurrent != nil || row.Transfer.Current.ReceiptCustodyCurrent != nil || row.Transfer.Current.Trial != nil {
				t.Fatal("changed authority retained stale positive facet", change, row.Transfer)
			}
			for _, prior := range row.SetupPriors {
				if prior.SourceCurrent != nil || prior.PermissionCurrent != nil || prior.EligibleForRank != nil && *prior.EligibleForRank {
					t.Fatal("setup prior retained stale authority", prior)
				}
			}
			for _, prior := range row.ResponseStartPriors {
				if prior.SourceCurrent != nil || prior.PermissionCurrent != nil || prior.EligibleForRank != nil && *prior.EligibleForRank {
					t.Fatal("response prior retained stale authority", prior)
				}
			}
		})
	}
}

func TestScopedCacheProfileDeletionCopyOnWritePreservesCapturedHistory(t *testing.T) {
	svc, l, lease, q, _, clock := enhancementLearningFixture(t)
	enhancementLearningIngest(t, l, lease, q, clock, "cow-actual-core-test", q.Candidates[1].Identity, "two_way", "")
	store := svc.stateStore()
	captured := store.state.RuntimeScopedTargetCache
	before := cloneRuntimeEnhancementTargetCacheState(captured)
	invalidateRuntimeEnhancementTargetDeletedProfiles(&store.state)
	if store.state.RuntimeScopedTargetCache != captured {
		t.Fatal("no-op invalidation replaced exact cache publication")
	}
	delete(store.state.Profiles, lease.Binding().ProfileID)
	invalidateRuntimeEnhancementTargetDeletedProfiles(&store.state)
	if store.state.RuntimeScopedTargetCache == captured || len(store.state.RuntimeScopedTargetCache.Entries) != 0 || !reflect.DeepEqual(captured, before) {
		t.Fatal("profile deletion mutated captured cache history")
	}
}

// A final-stage negative projection model: already computed prior booleans
// cannot survive a known shared candidate-chain withdrawal. These fabricated
// DTO positives are not a native receipt or a product acceptance claim.
func TestScopedCacheFinalKnownCandidateWithdrawalScrubsPriorsNotPermission(t *testing.T) {
	svc, l, lease, q, _, clock := enhancementLearningFixture(t)
	enhancementLearningIngest(t, l, lease, q, clock, "final-prior-negative", q.Candidates[0].Identity, "two_way", "")
	store := svc.stateStore()
	view := store.scopedEnhancementLearning.view.Load()
	next := *view
	next.entries = make(map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry, len(view.entries))
	for key, entry := range view.entries {
		entry.chainFence = &runtimeScopedTransferChainFence{}
		next.entries[key] = entry
	}
	store.scopedEnhancementLearning.view.Store(&next)
	req := RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, NowUnixMS: clock.Load()}
	store.mu.Lock()
	snapshot := captureScopedCacheReadSnapshotLocked(store, req)
	store.mu.Unlock()
	for key := range snapshot.entries {
		snapshot.rowKeys = append(snapshot.rowKeys, key)
	}
	yes := true
	result := RuntimeEnhancementTargetCacheReadResult{Entries: []RuntimeEnhancementTargetCacheEntry{{RecordID: lease.Binding().RecordID, Target: q.Target.Identity,
		SetupPriors:         []RuntimeEnhancementProxySetupPrior{{CandidateIdentity: q.Candidates[0].Identity, SourceCurrent: &yes, PermissionCurrent: &yes, EligibleForRank: &yes, State: "waiting_prior_current"}},
		ResponseStartPriors: []RuntimeEnhancementResponseStartPrior{{CandidateIdentity: q.Candidates[0].Identity, SourceCurrent: &yes, PermissionCurrent: &yes, EligibleForRank: &yes, State: "waiting_prior_current"}},
	}}}
	for _, captured := range snapshot.entries {
		for index, candidate := range captured.live.candidates {
			if candidate.Identity == q.Candidates[0].Identity {
				captured.live.chainFence.retired.Store(1 << uint(index))
			}
		}
	}
	finalizeScopedCacheReadSnapshot(store, snapshot, req, &result)
	setup, response := result.Entries[0].SetupPriors[0], result.Entries[0].ResponseStartPriors[0]
	if setup.SourceCurrent == nil || *setup.SourceCurrent || setup.PermissionCurrent == nil || !*setup.PermissionCurrent || setup.EligibleForRank == nil || *setup.EligibleForRank || setup.State != "historical" || response.SourceCurrent == nil || *response.SourceCurrent || response.PermissionCurrent == nil || !*response.PermissionCurrent || response.EligibleForRank == nil || *response.EligibleForRank || response.State != "historical" {
		t.Fatal("candidate withdrawal conflated permission or retained eligible prior", setup, response)
	}
}

func TestScopedCacheFinalWithdrawalKeepsOnlyKnownRetiredObservedBudget(t *testing.T) {
	for _, kind := range []string{"known-retired", "known-live", "unknown-retirement", "no-budget"} {
		t.Run(kind, func(t *testing.T) {
			svc, l, lease, q, _, clock := enhancementLearningFixture(t)
			enhancementLearningIngest(t, l, lease, q, clock, "final-retired-negative", q.Candidates[0].Identity, "two_way", "")
			store := svc.stateStore()
			view := store.scopedEnhancementLearning.view.Load()
			next := *view
			next.entries = make(map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry, len(view.entries))
			for key, entry := range view.entries {
				entry.chainFence = &runtimeScopedTransferChainFence{}
				next.entries[key] = entry
			}
			store.scopedEnhancementLearning.view.Store(&next)
			req := RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, NowUnixMS: clock.Load()}
			store.mu.Lock()
			snapshot := captureScopedCacheReadSnapshotLocked(store, req)
			store.mu.Unlock()
			for key, captured := range snapshot.entries {
				snapshot.rowKeys = append(snapshot.rowKeys, key)
				captured.live.chainFence.retired.Store(1)
			}
			yes, retired := true, kind == "known-retired"
			used, remaining := uint32(1), uint32(0)
			budget := &RuntimeEnhancementTrialBudgetObservation{IdentitySHA256: "sha256:observed-negative-budget", Retired: &retired, UsedConnections: &used, RemainingConnections: &remaining}
			if kind == "unknown-retirement" {
				budget.Retired = nil
			}
			if kind == "no-budget" {
				budget = nil
			}
			result := RuntimeEnhancementTargetCacheReadResult{Entries: []RuntimeEnhancementTargetCacheEntry{{RecordID: lease.Binding().RecordID, Target: q.Target.Identity,
				Transfer: &RuntimeEnhancementTargetTransferEvidence{Current: &RuntimeEnhancementTargetTransferCurrent{SourceCurrent: &yes, PermissionCurrent: &yes, ReceiptCustodyCurrent: &yes, Trial: budget}},
			}}}
			finalizeScopedCacheReadSnapshot(store, snapshot, req, &result)
			current := result.Entries[0].Transfer.Current
			if current.ReceiptCustodyCurrent == nil || *current.ReceiptCustodyCurrent || current.PermissionCurrent == nil || !*current.PermissionCurrent {
				t.Fatal("retired projection restored custody or revoked independent permission", current)
			}
			if kind == "known-retired" {
				if current.Trial != budget || current.Trial.Retired == nil || !*current.Trial.Retired || *current.Trial.UsedConnections != 1 || *current.Trial.RemainingConnections != 0 {
					t.Fatal("truthful already-retired budget changed", current.Trial)
				}
			} else if current.Trial != nil {
				t.Fatal("withdrawal retained live or unknown executable credit", current.Trial)
			}
		})
	}
}

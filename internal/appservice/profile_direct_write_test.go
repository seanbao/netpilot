package appservice

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

// renameProfileDirectForTest preserves the pre-journal direct-write behavior
// for low-level state-store tests. Production callers must execute rename
// through ExecuteCoreMutation so the durable receipt and catalog-owner CAS
// remain authoritative.
func (s *Service) renameProfileDirectForTest(
	ctx context.Context,
	req model.RenameProfileRequest,
) (*model.ProfileRecord, error) {
	_ = ctx
	profileID := strings.TrimSpace(req.ProfileID)
	if profileID == "" {
		return nil, fmt.Errorf("profile_id is required")
	}
	sourceName, err := normalizeProfileSourceName(req.SourceName, "")
	if err != nil {
		return nil, fmt.Errorf("rename profile: %w", err)
	}
	store := s.stateStore()
	store.mu.Lock()
	stored, ok := store.state.Profiles[profileID]
	if !ok {
		store.mu.Unlock()
		return nil, fmt.Errorf("profile %q not found", profileID)
	}
	if stored.Profile == nil {
		store.mu.Unlock()
		return nil, fmt.Errorf("profile %q is invalid", profileID)
	}
	stored = cloneStoredProfile(stored)
	err = store.mutateAndSaveLocked(func() {
		stored.Profile.SourceName = sourceName
		stored.UpdatedAt = time.Now().Unix()
		store.state.Profiles[profileID] = stored
	})
	active := profileID == store.state.LastProfileID
	store.mu.Unlock()
	if err != nil {
		return nil, err
	}
	record := profileRecordFromStored(stored, active)
	return &record, nil
}

// deleteProfileDirectForTest is intentionally available only in test builds.
// Production delete requests must pass through ExecuteCoreMutation.
func (s *Service) deleteProfileDirectForTest(
	ctx context.Context,
	req model.ProfileIDRequest,
) (*model.ProfileList, error) {
	_ = ctx
	profileID := strings.TrimSpace(req.ProfileID)
	if profileID == "" {
		return nil, fmt.Errorf("profile_id is required")
	}
	store := s.stateStore()
	store.mu.Lock()
	if _, ok := store.state.Profiles[profileID]; !ok {
		store.mu.Unlock()
		return nil, fmt.Errorf("profile %q not found", profileID)
	}
	err := store.mutateAndSaveLocked(func() {
		delete(store.state.Profiles, profileID)
		delete(store.state.RuntimePolicy, profileID)
		delete(store.state.RoutingPolicy, profileID)
		delete(store.state.RuleOverlays, profileID)
		delete(store.state.DecisionCache, profileID)
		delete(store.state.Observations, profileID)
		delete(store.state.MetricSamples, profileID)
		delete(store.state.MetricSampleRetentionSaturated, profileID)
		delete(store.state.RuntimeChanges, profileID)
		delete(store.state.RuntimeChangeRetentionSaturated, profileID)
		delete(store.state.RuntimeChangeSequence, profileID)
		if store.state.LastProfileID == profileID {
			store.state.LastProfileID = mostRecentProfileID(store.state.Profiles)
		}
	})
	if err != nil {
		if snapshotWasReplaced(err) {
			delete(store.liveObservations, profileID)
		}
		store.mu.Unlock()
		return nil, err
	}
	delete(store.liveObservations, profileID)
	list := listProfilesLocked(store)
	store.mu.Unlock()
	return list, nil
}

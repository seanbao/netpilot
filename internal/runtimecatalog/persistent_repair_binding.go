package runtimecatalog

import (
	"context"
	"encoding/json"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

func (r *nativeRuntimeCatalogReader) ReadRuntimePersistentRepairBinding(ctx context.Context, captureID string, publication appservice.RuntimeCatalogPublication, profileID, configurationRevision string) (string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.port.PersistentRepairBinding == nil {
		return "", appservice.ErrRuntimeCatalogSource
	}
	if err := r.validateLocked(ctx, captureID, publication); err != nil {
		return "", err
	}
	binding, err := r.port.PersistentRepairBinding(captureID, profileID, configurationRevision)
	if err != nil {
		return "", err
	}
	if err := r.validateLocked(ctx, captureID, publication); err != nil {
		return "", err
	}
	return binding, nil
}

func (r *nativeRuntimeCatalogReader) ReadRuntimePersistentRepairInspection(ctx context.Context, captureID string, publication appservice.RuntimeCatalogPublication, profileID, configurationRevision string) (*rulerepair.Snapshot, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.port.PersistentRepairInspection == nil {
		return nil, appservice.ErrRuntimeCatalogSource
	}
	if err := r.validateLocked(ctx, captureID, publication); err != nil {
		return nil, err
	}
	raw, err := r.port.PersistentRepairInspection(captureID, profileID, configurationRevision)
	if err != nil {
		return nil, err
	}
	var input rulerepair.SnapshotInput
	if err := decodeNativeCatalogJSON(raw, rulerepair.MaxPersistentRepairSourceBytes, &input); err != nil {
		return nil, err
	}
	b, err := json.Marshal(input)
	if err != nil || string(b) != raw || input.ProfileID != profileID || input.ConfigurationRevision != configurationRevision || input.ArtifactSHA256 != publication.ArtifactSHA256 {
		return nil, appservice.ErrRuntimeCatalogSource
	}
	s, err := rulerepair.FreezeSnapshot(input)
	if err != nil {
		return nil, err
	}
	if err := r.validateLocked(ctx, captureID, publication); err != nil {
		return nil, err
	}
	return s, nil
}

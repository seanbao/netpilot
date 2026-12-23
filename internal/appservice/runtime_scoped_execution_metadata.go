package appservice

import (
	"context"
	"reflect"
	"time"
)

// Refresh only the actual admitted reader's bounded native metadata. This
// trusted composition hook issues no consent, execution lease or business I/O.
// Generic failed reads keep their existing semantics; this explicit lane is
// called only after the owned collection's native renewal check.
func (s *Service) RefreshRuntimeScopedExecutionMetadata(ctx context.Context, profile, catalogID string, publication RuntimeCatalogPublication) error {
	return s.refreshRuntimeScopedExecutionMetadata(ctx, profile, catalogID, publication, time.Now)
}

func (s *Service) refreshRuntimeScopedExecutionMetadata(ctx context.Context, profile, catalogID string, publication RuntimeCatalogPublication, clock func() time.Time) error {
	if s == nil || ctx == nil || clock == nil || !runtimeCatalogBoundedText(profile, 128) || !runtimeCatalogBoundedText(catalogID, 256) {
		return ErrRuntimeTemporaryTargetRouteSource
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	store := s.stateStore()
	store.mu.Lock()
	if err := store.ensureWritableLocked(); err != nil {
		store.mu.Unlock()
		return err
	}
	started := sampleRuntimeEnhancementControlClockLocked(store, clock)
	accepted := store.runtimeCatalogAccepted
	version := store.versionLocked()
	config, err := runtimeBindingConfigLocked(store, profile, started.at.UnixMilli())
	if err != nil || store.durabilityUncertain || accepted == nil || accepted.Reader == nil ||
		started.at.UnixMilli() <= 0 || started.at.UnixMilli() < started.floor ||
		accepted.CaptureID != catalogID || accepted.Publication != publication ||
		accepted.Catalog.Source.Profile.ID != profile || config.ConfigurationRevision != accepted.Catalog.Source.ConfigurationRevision ||
		config.Profile.ContentSHA256 != accepted.Catalog.Source.Profile.ContentSHA256 {
		store.mu.Unlock()
		return ErrRuntimeTemporaryTargetRouteSource
	}
	source := accepted.Reader
	refresher, refreshes := source.(RuntimeEnhancementCaptureRefresher)
	exact, validates := source.(RuntimeEnhancementCaptureBindingValidator)
	// The exact reader instance is part of custody. Never substitute a new
	// label-equal reader or adopt a detached capture after a concurrent change.
	if !refreshes || !validates || !reflect.TypeOf(source).Comparable() ||
		reflect.ValueOf(source).Kind() == reflect.Ptr && reflect.ValueOf(source).IsNil() {
		store.mu.Unlock()
		return ErrRuntimeTemporaryTargetRouteSource
	}
	configuration, content := config.ConfigurationRevision, config.Profile.ContentSHA256
	store.mu.Unlock()

	if err := source.ValidateRuntimeRouteCatalog(ctx, catalogID, publication); err != nil {
		return err
	}
	capture, err := refresher.RefreshRuntimeEnhancementCapture(ctx, catalogID, publication)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	finished := clock()
	if finished.Before(started.at) || capture.SchemaVersion != 1 || !capture.Complete ||
		!runtimeCatalogBoundedText(capture.CaptureID, 256) || capture.CatalogCaptureID != catalogID || capture.Publication != publication ||
		capture.IssuedAtUnixMS < started.at.UnixMilli() || capture.IssuedAtUnixMS > finished.UnixMilli() ||
		capture.ValidUntilUnixMS <= finished.UnixMilli() || capture.ValidUntilUnixMS-capture.IssuedAtUnixMS > 30_000 {
		return ErrRuntimeTemporaryTargetRouteSource
	}
	if err := exact.ValidateRuntimeEnhancementCaptureBinding(ctx, capture); err != nil {
		return err
	}
	if err := source.ValidateRuntimeRouteCatalog(ctx, catalogID, publication); err != nil {
		return err
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	if err := store.ensureWritableLocked(); err != nil {
		return err
	}
	now := clock()
	current, err := runtimeBindingConfigLocked(store, profile, now.UnixMilli())
	if err != nil || ctx.Err() != nil || store.durabilityUncertain || now.Before(finished) || now.UnixMilli() >= capture.ValidUntilUnixMS ||
		now.UnixMilli() < runtimeEnhancementAuthorityClockFloorLocked(store) ||
		runtimeEnhancementAuthorityClockEpochLocked(store) != started.epoch || store.versionLocked().Lineage != version.Lineage ||
		store.versionLocked().Generation < version.Generation ||
		store.runtimeCatalogAccepted != accepted || accepted.Reader != source || accepted.CaptureID != catalogID || accepted.Publication != publication ||
		current.ConfigurationRevision != configuration || current.Profile.ContentSHA256 != content {
		return ErrRuntimeTemporaryTargetRouteSource
	}
	// Both checks are real native-bound validations, not equality between
	// public labels. No Core mutation or replacement catalog is published here.
	if err := exact.ValidateRuntimeEnhancementCaptureBinding(ctx, capture); err != nil {
		return err
	}
	return source.ValidateRuntimeRouteCatalog(ctx, catalogID, publication)
}

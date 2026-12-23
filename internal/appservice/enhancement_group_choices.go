package appservice

import (
	"context"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

// Group choices are display references from the exact retained native source.
// Reading them does not issue a review, consent anchor or execution lease.
type EnhancementGroupChoicesRequest = EnhancementRuleChoicesRequest

type EnhancementGroupChoicesResult struct {
	ProfileID             string
	SourceStateVersion    model.StateVersion
	ConfigurationRevision string
	CatalogIdentitySHA256 string
	TotalGroups           uint32
	NextOffset            uint32
	Choices               []EnhancementGrantOriginalGroup
}

func readRuntimeEnhancementChoicesCapture(ctx context.Context, reader RuntimeEnhancementCaptureReader, accepted *runtimeCatalogAccepted, firstPage bool) (RuntimeEnhancementCapture, error) {
	if fresh, ok := reader.(RuntimeEnhancementChoicesCaptureReader); firstPage && ok {
		return fresh.ReadRuntimeEnhancementChoicesCapture(ctx, accepted.CaptureID, accepted.Publication)
	}
	return reader.ReadRuntimeEnhancementCapture(ctx, accepted.CaptureID, accepted.Publication)
}

// ReadEnhancementGrantCatalogReference reuses a valid retained catalog without
// replacing its private identity (and thereby invalidating live scoped leases).
// found=false means genuinely no retained catalog; source validation failure
// is an error, not permission to readmit a label-equal source in this call.
func (s *Service) ReadEnhancementGrantCatalogReference(ctx context.Context, req RuntimeCatalogAdmissionRequest) (RuntimeCatalogAdmissionResult, bool, error) {
	var zero RuntimeCatalogAdmissionResult
	if err := ctx.Err(); err != nil {
		return zero, false, err
	}
	if req.ExpectedStateVersion.ValidateCommitted() != nil || !runtimeCatalogBoundedText(req.ProfileID, 256) ||
		!validConfigurationRevision(req.ExpectedConfigurationRevision) || !validConfigurationRevision(req.ExpectedArtifactSHA256) || req.ExpectedOwnerEpoch == "" {
		return zero, false, ErrRuntimeCatalogFence
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	return readEnhancementGrantCatalogReferenceLocked(ctx, store, req)
}

func readEnhancementGrantCatalogReferenceLocked(ctx context.Context, store *stateStore, req RuntimeCatalogAdmissionRequest) (RuntimeCatalogAdmissionResult, bool, error) {
	var zero RuntimeCatalogAdmissionResult
	if store.versionLocked() != req.ExpectedStateVersion {
		return zero, false, withEnhancementGrantReadRejection(ErrRuntimeCatalogFence, "catalog_reference.state_version")
	}
	config, err := runtimeBindingConfigLocked(store, req.ProfileID, time.Now().UnixMilli())
	if err != nil || config.ConfigurationRevision != req.ExpectedConfigurationRevision {
		return zero, false, withEnhancementGrantReadRejection(ErrRuntimeCatalogFence, "catalog_reference.configuration")
	}
	if store.runtimeCatalogAccepted == nil {
		return zero, false, nil
	}
	accepted := store.runtimeCatalogAccepted
	if accepted.Publication.OwnerEpoch != req.ExpectedOwnerEpoch {
		return zero, false, withEnhancementGrantReadRejection(ErrRuntimeCatalogFence, "catalog_reference.owner")
	}
	if accepted.Publication.ArtifactSHA256 != req.ExpectedArtifactSHA256 {
		return zero, false, withEnhancementGrantReadRejection(ErrRuntimeCatalogFence, "catalog_reference.artifact")
	}
	current, err := runtimeCatalogCurrentLocked(ctx, store, config, accepted.Catalog.IdentitySHA256)
	if err != nil {
		return zero, false, withEnhancementGrantReadRejection(err, "catalog_reference.source")
	}
	if err := ctx.Err(); err != nil {
		return zero, false, err
	}
	return RuntimeCatalogAdmissionResult{Catalog: cloneRuntimeCatalog(current.Catalog), SourceStateVersion: store.versionLocked()}, true, nil
}

func (s *Service) ReadEnhancementGroupChoices(ctx context.Context, req EnhancementGroupChoicesRequest) (EnhancementGroupChoicesResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var zero EnhancementGroupChoicesResult
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if !runtimeCatalogBoundedText(req.ProfileID, 256) || req.ExpectedStateVersion.ValidateCommitted() != nil ||
		!validConfigurationRevision(req.ExpectedConfigurationRevision) || !validConfigurationRevision(req.CatalogIdentitySHA256) ||
		req.Limit < 1 || req.Limit > 128 || req.Offset > 8192 {
		return zero, ErrEnhancementGrantReview
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	return readEnhancementGroupChoicesLocked(ctx, store, req)
}

func readEnhancementGroupChoicesLocked(ctx context.Context, store *stateStore, req EnhancementGroupChoicesRequest) (EnhancementGroupChoicesResult, error) {
	var zero EnhancementGroupChoicesResult
	if store.versionLocked() != req.ExpectedStateVersion {
		return zero, withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "choices.state_version")
	}
	config, err := runtimeBindingConfigLocked(store, req.ProfileID, time.Now().UnixMilli())
	if err != nil || config.ConfigurationRevision != req.ExpectedConfigurationRevision {
		return zero, withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "choices.configuration")
	}
	accepted, err := runtimeCatalogCurrentLocked(ctx, store, config, req.CatalogIdentitySHA256)
	if err != nil {
		return zero, withEnhancementGrantReadRejection(err, "choices.catalog")
	}
	reader, ok := accepted.Reader.(RuntimeEnhancementCaptureReader)
	if !ok {
		return zero, ErrEnhancementGrantReview
	}
	capture, err := readRuntimeEnhancementChoicesCapture(ctx, reader, accepted, req.Offset == 0)
	if err != nil {
		return zero, withEnhancementGrantReadRejection(err, "choices.native_source")
	}
	now := time.Now().UnixMilli()
	if capture.SchemaVersion != 1 || !capture.Complete || capture.CaptureID == "" || capture.CatalogCaptureID != accepted.CaptureID {
		return zero, withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "choices.capture_shape")
	}
	if capture.Publication != accepted.Publication {
		return zero, withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "choices.capture_publication")
	}
	if capture.ObjectCount == 0 || capture.ObjectCount > 8192 || int(capture.ObjectCount) != len(capture.Objects) || len(capture.Roots) > 8192 {
		return zero, withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "choices.capture_shape")
	}
	if capture.IssuedAtUnixMS <= 0 || capture.ValidUntilUnixMS <= capture.IssuedAtUnixMS ||
		capture.ValidUntilUnixMS-capture.IssuedAtUnixMS > 30_000 || now < capture.IssuedAtUnixMS {
		return zero, withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "choices.capture_clock")
	}
	if now >= capture.ValidUntilUnixMS {
		return zero, withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "choices.capture_expired")
	}
	listed := map[string]bool{}
	if profile := enhancementReviewProfile(store.state, req.ProfileID); profile != nil {
		for _, group := range profile.ProxyGroups {
			listed[group.Name] = true
		}
	}
	choices := []EnhancementGrantOriginalGroup{}
	seen := make(map[string]bool, len(capture.Roots))
	for _, root := range capture.Roots {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if seen[root.Name] || !runtimeCatalogBoundedText(root.Name, 256) {
			return zero, withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "choices.group_binding")
		}
		seen[root.Name] = true
		if !listed[root.Name] {
			continue
		}
		group, groupErr := enhancementReviewListedGroup(capture, root.Name)
		if groupErr == nil {
			choices = append(choices, enhancementOriginalGroup(root.Name, group))
		}
	}
	if int(req.Offset) > len(choices) {
		return zero, withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "choices.page_offset")
	}
	end := min(int(req.Offset)+int(req.Limit), len(choices))
	result := EnhancementGroupChoicesResult{ProfileID: req.ProfileID, SourceStateVersion: store.versionLocked(),
		ConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: req.CatalogIdentitySHA256,
		TotalGroups: uint32(len(choices)), NextOffset: uint32(end), Choices: append([]EnhancementGrantOriginalGroup{}, choices[int(req.Offset):end]...)}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if err := reader.ValidateRuntimeEnhancementCapture(ctx, capture.CaptureID, accepted.CaptureID, accepted.Publication); err != nil {
		return zero, withEnhancementGrantReadRejection(err, "choices.native_validation")
	}
	if err := accepted.Reader.ValidateRuntimeRouteCatalog(ctx, accepted.CaptureID, accepted.Publication); err != nil {
		return zero, withEnhancementGrantReadRejection(err, "choices.parent_validation")
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	return result, nil
}

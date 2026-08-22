package appservice

import (
	"context"
	"reflect"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// Follow OP133's real retained-source/plan/canonical read path. Renewal cannot
// admit a new catalog, manufacture a successful OP133 Result or install a
// caller's detached snapshot. The returned input is used only by Core's normal
// whole-cohort issuance and Native's exact replacement CAS.
func (s *Service) ReadRuntimeScopedEnhancementRenewalPlans(ctx context.Context, binding RuntimeEnhancementExecutionCollectionBinding, prior RuntimeEnhancementExecutionCollectionRequest) (RuntimeEnhancementExecutionCollectionRequest, error) {
	return s.readRuntimeScopedEnhancementRenewalPlans(ctx, binding, prior, time.Now)
}

func (s *Service) readRuntimeScopedEnhancementRenewalPlans(ctx context.Context, binding RuntimeEnhancementExecutionCollectionBinding, prior RuntimeEnhancementExecutionCollectionRequest, clock func() time.Time) (RuntimeEnhancementExecutionCollectionRequest, error) {
	var zero RuntimeEnhancementExecutionCollectionRequest
	if s == nil || ctx == nil || clock == nil || binding.SourceStateVersion.ValidateCommitted() != nil || prior.NetworkContext == nil || prior.ProfileID != binding.ProfileID ||
		prior.ExpectedConfigurationRevision != binding.ConfigurationRevision || prior.CatalogIdentitySHA256 != binding.CatalogIdentitySHA256 ||
		prior.ExpectedStateVersion.ValidateCommitted() != nil || prior.ExpectedStateVersion.Lineage != binding.SourceStateVersion.Lineage ||
		prior.ExpectedStateVersion.Generation > binding.SourceStateVersion.Generation {
		return zero, ErrRuntimeCatalogFence
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	network := *prior.NetworkContext
	store := s.stateStore()
	store.mu.Lock()
	started := sampleRuntimeEnhancementControlClockLocked(store, clock)
	accepted := store.runtimeCatalogAccepted
	if err := store.ensureWritableLocked(); err != nil {
		store.mu.Unlock()
		return zero, err
	}
	if store.durabilityUncertain || accepted == nil || accepted.Reader == nil ||
		accepted.CaptureID != binding.CatalogCaptureID || accepted.Publication != binding.Publication ||
		started.at.UnixMilli() < started.floor || started.at.UnixMilli() < binding.IssuedAtUnixMS || started.at.UnixMilli() >= binding.ValidUntilUnixMS ||
		!reflect.TypeOf(accepted.Reader).Comparable() || reflect.ValueOf(accepted.Reader).Kind() == reflect.Ptr && reflect.ValueOf(accepted.Reader).IsNil() {
		store.mu.Unlock()
		return zero, ErrRuntimeCatalogSource
	}
	reader := accepted.Reader
	store.mu.Unlock()
	config, err := s.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: binding.ProfileID, IncludeHealthEvidence: true})
	if err != nil {
		return zero, err
	}
	if config == nil || config.Profile == nil || config.ProfileID != binding.ProfileID || config.Profile.ContentSHA256 != binding.ProfileContentSHA256 ||
		config.ConfigurationRevision != binding.ConfigurationRevision || config.StateVersion.Lineage != binding.SourceStateVersion.Lineage ||
		config.StateVersion.Generation < binding.SourceStateVersion.Generation {
		return zero, ErrRuntimeCatalogFence
	}
	now := clock()
	admitted, retained, err := s.ReadRuntimeCatalogSnapshotReference(ctx, RuntimeCatalogAdmissionRequest{
		ProfileID: binding.ProfileID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedArtifactSHA256: binding.Publication.ArtifactSHA256, NowUnixMS: now.UnixMilli()})
	if err != nil {
		return zero, err
	}
	source := admitted.Catalog.Source
	if retained == nil || admitted.Catalog.IdentitySHA256 != binding.CatalogIdentitySHA256 ||
		source.Profile.ID != binding.ProfileID || source.Profile.ContentSHA256 != binding.ProfileContentSHA256 || source.ConfigurationRevision != binding.ConfigurationRevision ||
		source.OwnerEpoch != binding.Publication.OwnerEpoch || source.ArtifactSHA256 != binding.Publication.ArtifactSHA256 || source.NativeEpoch != binding.Publication.NativeEpoch ||
		source.RuleRevision != binding.Publication.RuleRevision || source.ProxyRevision != binding.Publication.ProxyRevision {
		return zero, ErrRuntimeCatalogSource
	}
	issued, err := s.BuildRuntimeCatalogRoutePlans(ctx, RuntimeCatalogPlanRequest{ProfileID: binding.ProfileID,
		ExpectedStateVersion: admitted.SourceStateVersion, CatalogIdentitySHA256: admitted.Catalog.IdentitySHA256, NetworkContext: &network, NowUnixMS: now.UnixMilli()})
	if err != nil {
		return zero, err
	}
	snapshot := issued.BaselineSnapshot
	if issued.ProfileID != binding.ProfileID || issued.CatalogIdentitySHA256 != binding.CatalogIdentitySHA256 ||
		issued.SourceStateVersion.ValidateCommitted() != nil || issued.SourceStateVersion.Lineage != config.StateVersion.Lineage ||
		issued.SourceStateVersion.Generation < config.StateVersion.Generation || issued.SourceStateVersion.Generation-config.StateVersion.Generation > 2 ||
		snapshot.Generation != issued.SourceStateVersion.Generation || !snapshot.DefaultEntryAbsent || snapshot.CatalogExecution == nil ||
		snapshot.CatalogExecution.CatalogIdentitySHA256 != binding.CatalogIdentitySHA256 ||
		(issued.SourceStateVersion != config.StateVersion && (snapshot.LearningScope == nil || snapshot.LearningScope.Scope.ConfigurationRevision != config.ConfigurationRevision)) {
		return zero, ErrRuntimeCatalogFence
	}
	canonical, err := routing.CanonicalRoutePlanSnapshotBytes(snapshot)
	if err != nil {
		return zero, err
	}
	parsed, err := routing.ParseCanonicalRoutePlanSnapshot(canonical)
	if err != nil || !reflect.DeepEqual(parsed, snapshot) {
		return zero, ErrRuntimeCatalogFence
	}
	if err := retained.Validate(ctx, issued.SourceStateVersion); err != nil {
		return zero, err
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	finished := sampleRuntimeEnhancementControlClockLocked(store, clock)
	if err := store.ensureWritableLocked(); err != nil {
		return zero, err
	}
	current, err := runtimeTargetConfigLocked(store, binding.ProfileID, finished.at.UnixMilli())
	if ctx.Err() != nil || store.durabilityUncertain || store.runtimeCatalogAccepted != accepted || accepted.Reader != reader ||
		accepted.CaptureID != binding.CatalogCaptureID || accepted.Publication != binding.Publication ||
		accepted.Catalog.IdentitySHA256 != binding.CatalogIdentitySHA256 || accepted.Catalog.Source != source ||
		err != nil || current == nil || current.Profile == nil || current.ConfigurationRevision != binding.ConfigurationRevision || current.Profile.ContentSHA256 != binding.ProfileContentSHA256 ||
		finished.epoch != started.epoch || finished.at.Before(started.at) || finished.at.UnixMilli() < finished.floor ||
		finished.at.UnixMilli() >= binding.ValidUntilUnixMS || store.versionLocked() != issued.SourceStateVersion {
		return zero, ErrRuntimeCatalogFence
	}
	return RuntimeEnhancementExecutionCollectionRequest{ProfileID: binding.ProfileID, ExpectedStateVersion: issued.SourceStateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: issued.CatalogIdentitySHA256, NetworkContext: &network}, nil
}

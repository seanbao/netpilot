package appservice

import (
	"context"
	"encoding/json"
	"reflect"
	"time"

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
	if s == nil || ctx == nil {
		return zero, ErrRuntimeCatalogFence
	}
	store := s.stateStore()
	if err := store.mu.lockContext(ctx); err != nil {
		return zero, err
	}
	defer store.mu.Unlock()
	return s.renewalPlansLocked(ctx, store, binding, prior, clock)
}

// PrepareRuntimeScopedEnhancementRenewal joins the retained plan and its
// successor collection in a single versioned operation. The slow metadata
// refresh is already complete. A telemetry commit may finish before or after
// this read, but cannot slip between planning and the exact issuance CAS.
// The caller must still replace the original installed native token.
func (s *Service) PrepareRuntimeScopedEnhancementRenewal(parent context.Context, original *RuntimeEnhancementExecutionCollection, prior RuntimeEnhancementExecutionCollectionRequest) (RuntimeEnhancementExecutionCollectionRequest, *RuntimeEnhancementExecutionCollection, error) {
	var zero RuntimeEnhancementExecutionCollectionRequest
	if s == nil || parent == nil || original == nil || original.private == nil || prior.NetworkContext == nil {
		return zero, nil, ErrRuntimeCatalogFence
	}
	ctx, cancel := context.WithTimeout(parent, runtimeEnhancementCollectionBudget)
	defer cancel()
	previous := original.private
	network := *prior.NetworkContext
	prior.NetworkContext = &network
	store := s.stateStore()
	// A network change is a new admission, never an automatic renewal.
	// Reject it before the plan builder can record any new learning scope.
	if previous.store != store || network != previous.networkInput {
		return zero, nil, ErrRuntimeCatalogFence
	}
	if err := store.mu.lockContext(ctx); err != nil {
		return zero, nil, err
	}
	defer store.mu.Unlock()
	if err := store.ensureWritableLocked(); err != nil {
		return zero, nil, err
	}
	if previous.catalog != store.runtimeCatalogAccepted || !original.Current() {
		return zero, nil, ErrRuntimeEnhancementExecution
	}
	req, err := s.renewalPlansLocked(ctx, store, previous.binding, prior, time.Now)
	if err != nil {
		return zero, nil, err
	}
	next, err := issueExecutionCollectionLocked(ctx, store, req, network, time.Now)
	if err != nil {
		return zero, nil, err
	}
	if next.private.catalog != previous.catalog || next.private.binding.CollectionRevision != previous.binding.CollectionRevision ||
		next.private.binding.CaptureID == previous.binding.CaptureID || next.private.binding.IssuedAtUnixMS <= previous.binding.IssuedAtUnixMS ||
		next.private.planning.Network != previous.planning.Network || !original.Current() || ctx.Err() != nil {
		return zero, nil, ErrRuntimeEnhancementExecution
	}
	return req, next, nil
}

func (s *Service) renewalPlansLocked(ctx context.Context, store *stateStore, binding RuntimeEnhancementExecutionCollectionBinding, prior RuntimeEnhancementExecutionCollectionRequest, clock func() time.Time) (RuntimeEnhancementExecutionCollectionRequest, error) {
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
	started := sampleRuntimeEnhancementControlClockLocked(store, clock)
	accepted := store.runtimeCatalogAccepted
	if err := store.ensureWritableLocked(); err != nil {
		return zero, err
	}
	if store.durabilityUncertain || accepted == nil || accepted.Reader == nil ||
		accepted.CaptureID != binding.CatalogCaptureID || accepted.Publication != binding.Publication ||
		started.at.UnixMilli() < started.floor || started.at.UnixMilli() < binding.IssuedAtUnixMS || started.at.UnixMilli() >= binding.ValidUntilUnixMS ||
		!reflect.TypeOf(accepted.Reader).Comparable() || reflect.ValueOf(accepted.Reader).Kind() == reflect.Ptr && reflect.ValueOf(accepted.Reader).IsNil() {
		return zero, ErrRuntimeCatalogSource
	}
	reader := accepted.Reader
	config, err := runtimeBindingConfigLocked(store, binding.ProfileID, started.at.UnixMilli())
	if err != nil {
		return zero, err
	}
	if config == nil || config.Profile == nil || config.ProfileID != binding.ProfileID || config.Profile.ContentSHA256 != binding.ProfileContentSHA256 ||
		config.ConfigurationRevision != binding.ConfigurationRevision || config.StateVersion.Lineage != binding.SourceStateVersion.Lineage ||
		config.StateVersion.Generation < binding.SourceStateVersion.Generation {
		return zero, ErrRuntimeCatalogFence
	}
	now := clock()
	// The plan builder checks the actual trusted reader before using the
	// retained catalog. There is no detached catalog to clone or re-admit.
	source := accepted.Catalog.Source
	if accepted.Catalog.IdentitySHA256 != binding.CatalogIdentitySHA256 ||
		source.Profile.ID != binding.ProfileID || source.Profile.ContentSHA256 != binding.ProfileContentSHA256 || source.ConfigurationRevision != binding.ConfigurationRevision ||
		source.OwnerEpoch != binding.Publication.OwnerEpoch || source.ArtifactSHA256 != binding.Publication.ArtifactSHA256 || source.NativeEpoch != binding.Publication.NativeEpoch ||
		source.RuleRevision != binding.Publication.RuleRevision || source.ProxyRevision != binding.Publication.ProxyRevision {
		return zero, ErrRuntimeCatalogSource
	}
	issued, err := s.buildRuntimeCatalogRoutePlansLocked(ctx, store, RuntimeCatalogPlanRequest{ProfileID: binding.ProfileID,
		ExpectedStateVersion: config.StateVersion, CatalogIdentitySHA256: binding.CatalogIdentitySHA256, NetworkContext: &network, NowUnixMS: now.UnixMilli()}, true)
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
	// The bytes just came from the canonical encoder above, with shape,
	// content hash and capacity already verified. Check the typed round
	// trip for information loss. External bytes still go through the full
	// canonical parser at every trust boundary.
	var parsed routing.RoutePlanSnapshot
	if err := json.Unmarshal(canonical, &parsed); err != nil || !reflect.DeepEqual(parsed, snapshot) {
		return zero, ErrRuntimeCatalogFence
	}
	if store.runtimeCatalogAccepted != accepted || accepted.Reader != reader || accepted.CaptureID != binding.CatalogCaptureID ||
		accepted.Publication != binding.Publication || store.versionLocked() != issued.SourceStateVersion {
		return zero, ErrRuntimeCatalogFence
	}
	if _, err := runtimeCatalogCurrentLocked(ctx, store, config, binding.CatalogIdentitySHA256); err != nil {
		return zero, err
	}
	finished := sampleRuntimeEnhancementControlClockLocked(store, clock)
	if err := store.ensureWritableLocked(); err != nil {
		return zero, err
	}
	current, err := runtimeBindingConfigLocked(store, binding.ProfileID, finished.at.UnixMilli())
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

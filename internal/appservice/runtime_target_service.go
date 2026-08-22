package appservice

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func runtimeTargetConfigLocked(store *stateStore, profileID string, now int64) (*model.RuntimeConfig, error) {
	if now <= 0 {
		return nil, routing.ErrTargetEvidenceClock
	}
	request := model.ListRuntimeConfigRequest{ProfileID: profileID, IncludeHealthEvidence: true}
	frozen, err := captureRuntimeConfigSnapshotAtLocked(store, request, time.UnixMilli(now))
	if err != nil {
		return nil, err
	}
	return projectRuntimeConfigSnapshot(frozen, request), nil
}

func runtimeTargetScopeFromPlan(config *model.RuntimeConfig, plan routing.RoutePlanSnapshot) routing.TargetEvidenceScope {
	return routing.TargetEvidenceScope{Profile: plan.ProfileIdentity, ConfigurationRevision: config.ConfigurationRevision,
		PolicySHA256: plan.PolicySHA256, PathGraphSHA256: plan.GraphSHA256, NetworkContextID: plan.NetworkContextID,
		DNSContextID: routing.RoutePlanDNSContextID(plan.NetworkContextID, plan.DNSEpoch)}
}

// BuildTargetAwareRuntimeRoutePlanSnapshot initializes a new learning scope in
// one committed transaction when needed. Issuing an unchanged plan is a read:
// its ticket and exact payload are memoized outside the durable business state.
func (s *Service) BuildTargetAwareRuntimeRoutePlanSnapshot(ctx context.Context, req RuntimeTargetPlanRequest) (RuntimeRoutePlanSnapshotResult, error) {
	if err := ctx.Err(); err != nil {
		return RuntimeRoutePlanSnapshotResult{}, err
	}
	if req.NetworkContext == nil || !validConfigurationRevision(req.ArtifactSHA256) {
		return RuntimeRoutePlanSnapshotResult{}, routing.ErrTargetEvidenceFence
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if !runtimeTargetVersionMatches(req.ExpectedStateVersion, store.versionLocked()) {
		return RuntimeRoutePlanSnapshotResult{}, routing.ErrTargetEvidenceFence
	}
	if err := runtimeTargetClockLocked(store, req.NowUnixMS); err != nil {
		return RuntimeRoutePlanSnapshotResult{}, err
	}
	config, err := runtimeTargetConfigLocked(store, req.ProfileID, req.NowUnixMS)
	if err != nil {
		return RuntimeRoutePlanSnapshotResult{}, err
	}
	if learning := runtimeTargetCommittedLearning(store); learning != nil && learning.ObservationOnly {
		return RuntimeRoutePlanSnapshotResult{}, routing.ErrTargetEvidenceFence
	}
	if learning := runtimeTargetCommittedLearning(store); learning != nil && learning.CatalogIdentitySHA256 != "" {
		// The legacy MATCH publisher cannot replace an all-rules learning scope.
		// Production composition must call the catalog publisher for this owner.
		return RuntimeRoutePlanSnapshotResult{}, ErrRuntimeCatalogFence
	}
	request := model.RuntimePathPlanRequest{RuntimeConfig: config, NetworkContext: req.NetworkContext, NowUnixMS: req.NowUnixMS}
	base, err := BuildRuntimeRoutePlanSnapshot(request)
	if err != nil {
		return RuntimeRoutePlanSnapshotResult{}, err
	}
	if !config.RuntimePolicy.Enabled {
		return base, nil
	}
	scope := runtimeTargetScopeFromPlan(config, base.Snapshot)
	learning := runtimeTargetCommittedLearning(store)
	if learning != nil && learning.Snapshot != nil && req.NowUnixMS < learning.Snapshot.ObservedAtUnixMS {
		return RuntimeRoutePlanSnapshotResult{}, routing.ErrTargetEvidenceClock
	}
	if learning == nil || learning.Snapshot == nil || learning.Snapshot.Scope != scope {
		epoch := uint64(1)
		if learning != nil {
			if learning.ScopeEpoch == math.MaxUint64 {
				return RuntimeRoutePlanSnapshotResult{}, routing.ErrTargetEvidenceFence
			}
			epoch = learning.ScopeEpoch + 1
		}
		paths := []routing.BoundPathRef{}
		seen := map[routing.BoundPathRef]bool{}
		for _, entry := range append([]routing.RoutePlanSnapshotEntry{base.Snapshot.DefaultEntry}, base.Snapshot.Entries...) {
			for _, path := range entry.Scope.Candidates {
				if !seen[path] {
					seen[path] = true
					paths = append(paths, path)
				}
			}
		}
		snapshot, err := routing.NewTargetEvidenceSnapshot(scope, epoch, paths, routing.DefaultTargetEvidenceLimits(), req.NowUnixMS)
		if err != nil {
			return RuntimeRoutePlanSnapshotResult{}, err
		}
		if err := store.mutateAndSaveLocked(func() {
			store.state.RuntimeTargetLearning = &runtimeTargetLearningState{SchemaVersion: runtimeTargetStateSchema, ScopeEpoch: epoch, Snapshot: &snapshot}
		}); err != nil {
			return RuntimeRoutePlanSnapshotResult{}, err
		}
		config, err = runtimeTargetConfigLocked(store, config.ProfileID, req.NowUnixMS)
		if err != nil {
			return RuntimeRoutePlanSnapshotResult{}, err
		}
		request.RuntimeConfig = config
		learning = runtimeTargetCommittedLearning(store)
	}
	// Same frozen input + still-valid evidence means identical bytes. In
	// particular, read-time clock movement must not renew policy TTL every poll.
	for i := len(store.runtimeTargetIssued) - 1; i >= 0; i-- {
		issued := store.runtimeTargetIssued[i]
		if issued.Result.SourceStateVersion == config.StateVersion && issued.ArtifactSHA256 == req.ArtifactSHA256 &&
			issued.Result.Snapshot.LearningScope != nil && issued.Result.Snapshot.LearningScope.Scope == scope &&
			issued.Result.Snapshot.LearningScope.Epoch == learning.ScopeEpoch && req.NowUnixMS >= issued.IssuedAtUnixMS && req.NowUnixMS < issued.ValidUntilUnixMS {
			return cloneRuntimeTargetPlanResult(issued.Result), nil
		}
	}
	result, err := BuildTargetAwareRuntimeRoutePlanSnapshot(request, *learning.Snapshot)
	if err != nil {
		return RuntimeRoutePlanSnapshotResult{}, err
	}
	deadline := result.Snapshot.DefaultEntry.Plan.ValidUntilUnixMS
	for _, entry := range result.Snapshot.Entries {
		if entry.Plan.ValidUntilUnixMS < deadline {
			deadline = entry.Plan.ValidUntilUnixMS
		}
	}
	// Tickets survive plan expiry only for bounded, already-started feedback.
	retained := store.runtimeTargetIssued[:0]
	for _, ticket := range store.runtimeTargetIssued {
		if ticket.ValidUntilUnixMS > req.NowUnixMS-300_000 {
			retained = append(retained, ticket)
		}
	}
	store.runtimeTargetIssued = append(retained, runtimeTargetIssuedSnapshot{Result: cloneRuntimeTargetPlanResult(result), ArtifactSHA256: req.ArtifactSHA256, IssuedAtUnixMS: req.NowUnixMS, ValidUntilUnixMS: deadline})
	if len(store.runtimeTargetIssued) > runtimeTargetIssuedLimit {
		store.runtimeTargetIssued = store.runtimeTargetIssued[len(store.runtimeTargetIssued)-runtimeTargetIssuedLimit:]
	}
	return result, nil
}

func cloneRuntimeTargetPlanResult(result RuntimeRoutePlanSnapshotResult) RuntimeRoutePlanSnapshotResult {
	result.CanonicalPayload = append([]byte(nil), result.CanonicalPayload...)
	// Canonical decode retains no aliases into the issuance capability.
	result.Snapshot = routing.RoutePlanSnapshot{}
	if err := json.Unmarshal(result.CanonicalPayload, &result.Snapshot); err != nil {
		panic(err)
	}
	return result
}

func runtimeTargetCurrentLocked(ctx context.Context, store *stateStore, profileID string, network *model.RuntimeNetworkContextObservation, now int64) (*model.RuntimeConfig, *runtimeTargetLearningState, error) {
	if err := runtimeTargetClockLocked(store, now); err != nil {
		return nil, nil, err
	}
	config, err := runtimeTargetConfigLocked(store, profileID, now)
	if err != nil {
		return nil, nil, err
	}
	learning := runtimeTargetCommittedLearning(store)
	if network == nil || learning == nil || learning.ObservationOnly || learning.Snapshot == nil || !config.RuntimePolicy.Enabled {
		return nil, nil, routing.ErrTargetEvidenceFence
	}
	if learning.CatalogIdentitySHA256 != "" && (store.runtimeCatalogAccepted == nil ||
		store.runtimeCatalogAccepted.Catalog.IdentitySHA256 != learning.CatalogIdentitySHA256) {
		return nil, nil, routing.ErrTargetEvidenceFence
	}
	if learning.CatalogIdentitySHA256 != "" {
		if _, err := runtimeCatalogCurrentLocked(ctx, store, config, learning.CatalogIdentitySHA256); err != nil {
			return nil, nil, routing.ErrTargetEvidenceFence
		}
	}
	scope := learning.Snapshot.Scope
	context, err := runtimeRankNetworkContext(config, scope.PolicySHA256, network)
	if err != nil || scope.Profile.ID != config.ProfileID || scope.Profile.ContentSHA256 != config.Profile.ContentSHA256 ||
		scope.ConfigurationRevision != config.ConfigurationRevision || scope.NetworkContextID != context.OpaqueID ||
		scope.DNSContextID != routing.RoutePlanDNSContextID(context.OpaqueID, context.DNSEpoch) {
		return nil, nil, routing.ErrTargetEvidenceFence
	}
	if now < learning.Snapshot.ObservedAtUnixMS {
		return nil, nil, routing.ErrTargetEvidenceClock
	}
	return config, cloneRuntimeTargetLearning(learning), nil
}

func (s *Service) ReadRuntimeTargetEvidence(ctx context.Context, req RuntimeTargetReadRequest) (RuntimeTargetReadResult, error) {
	if err := ctx.Err(); err != nil {
		return RuntimeTargetReadResult{}, err
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if learning := runtimeTargetCommittedLearning(store); learning != nil && learning.ObservationOnly {
		config, err := runtimeTargetConfigLocked(store, req.ProfileID, req.NowUnixMS)
		if err != nil {
			return RuntimeTargetReadResult{}, err
		}
		return ordinaryRuntimeTargetReadResult(config, cloneRuntimeTargetLearning(learning), req.NowUnixMS), nil
	}
	config, learning, err := runtimeTargetCurrentLocked(ctx, store, req.ProfileID, req.NetworkContext, req.NowUnixMS)
	if err != nil {
		return RuntimeTargetReadResult{}, err
	}
	return runtimeTargetReadResult(config, learning, req.NowUnixMS)
}

func runtimeTargetReadResult(config *model.RuntimeConfig, learning *runtimeTargetLearningState, now int64) (RuntimeTargetReadResult, error) {
	view, err := routing.ReduceTargetEvidence(routing.ReduceTargetEvidenceInput{Previous: *learning.Snapshot, Scope: learning.Snapshot.Scope, ScopeEpoch: learning.ScopeEpoch, NowUnixMS: now})
	if err != nil {
		return RuntimeTargetReadResult{}, err
	}
	scopeID, err := routing.TargetEvidenceScopeSHA256(view.Scope)
	if err != nil {
		return RuntimeTargetReadResult{}, err
	}
	return RuntimeTargetReadResult{SourceStateVersion: config.StateVersion, ConfigurationRevision: config.ConfigurationRevision,
		ScopeIdentitySHA256: scopeID, ScopeEpoch: learning.ScopeEpoch, Learning: &view, RecentEvents: learning.RecentEvents}, nil
}

func (s *Service) ClearRuntimeTargetEvidence(ctx context.Context, req RuntimeTargetClearRequest) (RuntimeTargetReadResult, error) {
	if err := ctx.Err(); err != nil {
		return RuntimeTargetReadResult{}, err
	}
	if err := routing.ValidateTargetIdentity(req.Target); err != nil {
		return RuntimeTargetReadResult{}, err
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if req.ObservationOnly {
		return clearOrdinaryRuntimeTargetLocked(ctx, store, req)
	}
	if req.ExpectedObservationSourceSHA256 != "" {
		return RuntimeTargetReadResult{}, routing.ErrTargetEvidenceFence
	}
	config, learning, err := runtimeTargetCurrentLocked(ctx, store, req.ProfileID, req.NetworkContext, req.NowUnixMS)
	if err != nil {
		return RuntimeTargetReadResult{}, err
	}
	if req.ExpectedConfigurationRevision != config.ConfigurationRevision || req.ExpectedScopeEpoch != learning.ScopeEpoch ||
		req.ExpectedTargetEpoch != runtimeTargetLeaseEpoch(*learning.Snapshot, req.Target) {
		return RuntimeTargetReadResult{}, routing.ErrTargetEvidenceFence
	}
	if req.ExpectedTargetEpoch == 0 {
		return runtimeTargetReadResult(config, learning, req.NowUnixMS)
	}
	snapshot, _, err := routing.ClearTargetEvidence(*learning.Snapshot, req.Target, req.NowUnixMS)
	if err != nil {
		return RuntimeTargetReadResult{}, err
	}
	floor, err := runtimeTargetNextSourceGeneration(store)
	if err != nil {
		return RuntimeTargetReadResult{}, err
	}
	learning.Snapshot = &snapshot
	runtimeCatalogForgetTarget(learning, req.Target)
	updated := false
	for i := range learning.TargetColdFloors {
		if learning.TargetColdFloors[i].Target == req.Target {
			learning.TargetColdFloors[i].MinimumGeneration = floor
			updated = true
		}
	}
	if !updated {
		learning.TargetColdFloors = append(learning.TargetColdFloors, runtimeTargetColdFloor{Target: req.Target, MinimumGeneration: floor})
	}
	// Clearing target history includes its bounded raw diagnostics, while all
	// other targets and their in-flight source tickets stay intact.
	kept := learning.RecentEvents[:0]
	for _, event := range learning.RecentEvents {
		if event.OrdinaryObservation != nil {
			kept = append(kept, event)
			continue
		}
		descriptor, err := runtimeTargetDescriptor(event)
		if err != nil || descriptor.Identity != req.Target {
			kept = append(kept, event)
		}
	}
	learning.RecentEvents = kept
	if err := store.mutateAndSaveLocked(func() { store.state.RuntimeTargetLearning = learning }); err != nil {
		return RuntimeTargetReadResult{}, err
	}
	config.StateVersion = store.versionLocked()
	return runtimeTargetReadResult(config, learning, req.NowUnixMS)
}

func runtimeTargetNextSourceGeneration(store *stateStore) (uint64, error) {
	maximum := store.versionLocked().Generation
	for _, ticket := range store.runtimeTargetIssued {
		if ticket.Result.Snapshot.Generation > maximum {
			maximum = ticket.Result.Snapshot.Generation
		}
	}
	for _, ticket := range store.runtimeCatalogIssued {
		if ticket.Result.SourceStateVersion.Generation > maximum {
			maximum = ticket.Result.SourceStateVersion.Generation
		}
	}
	if maximum == math.MaxUint64 {
		return 0, fmt.Errorf("runtime target source generation exhausted")
	}
	return maximum + 1, nil
}

// A read does not write business state, but this process must still reject a
// later wall-clock rollback that could revive a previously expired plan.
func runtimeTargetClockLocked(store *stateStore, now int64) error {
	if now <= 0 || now < store.runtimeTargetClockUnixMS {
		return routing.ErrTargetEvidenceClock
	}
	store.runtimeTargetClockUnixMS = now
	return nil
}

package appservice

import (
	"context"
	"errors"
	"math"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// BuildRuntimeCatalogRoutePlans issues ordinary-rule cold decisions and only
// the hot rule/target pairs previously admitted from actual execution receipts.
// Native catalog capture, graph and permissions are joined in this Core lane;
// caller hashes never create issuance authority.
func (s *Service) BuildRuntimeCatalogRoutePlans(ctx context.Context, req RuntimeCatalogPlanRequest) (RuntimeCatalogPlanResult, error) {
	if err := ctx.Err(); err != nil {
		return RuntimeCatalogPlanResult{}, err
	}
	if req.ExpectedStateVersion.ValidateCommitted() != nil || req.NetworkContext == nil {
		return RuntimeCatalogPlanResult{}, ErrRuntimeCatalogFence
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	return s.buildRuntimeCatalogRoutePlansLocked(ctx, store, req, true)
}

func (s *Service) buildRuntimeCatalogRoutePlansLocked(ctx context.Context, store *stateStore, req RuntimeCatalogPlanRequest, mayIssueTransferTrial bool) (RuntimeCatalogPlanResult, error) {
	if req.ExpectedStateVersion != store.versionLocked() {
		return RuntimeCatalogPlanResult{}, ErrRuntimeCatalogFence
	}
	if err := runtimeTargetClockLocked(store, req.NowUnixMS); err != nil {
		return RuntimeCatalogPlanResult{}, err
	}
	config, static, err := runtimeBindingInputsLocked(store, req.ProfileID, req.NowUnixMS)
	if err != nil {
		return RuntimeCatalogPlanResult{}, err
	}
	accepted, err := runtimeCatalogCurrentLocked(ctx, store, config, req.CatalogIdentitySHA256)
	if err != nil {
		return RuntimeCatalogPlanResult{}, err
	}
	compiled, err := static.compiled()
	if err != nil {
		return RuntimeCatalogPlanResult{}, err
	}
	graph, policy, policyID, graphID := compiled.graph, compiled.policy, compiled.policyID, compiled.graphID
	automaticState := runtimeAutomaticRoutingState()
	automaticRouting := automaticState.GrantsAutomaticRouting()
	network, err := runtimeRankNetworkContext(config, policyID, req.NetworkContext)
	if err != nil {
		return RuntimeCatalogPlanResult{}, err
	}
	exclusions, err := runtimeCatalogExclusions(config, accepted.Catalog)
	if err != nil {
		return RuntimeCatalogPlanResult{}, err
	}
	if err := reconcileRuntimeTemporaryTargetProjectionLocked(store, routing.RouteColdTemplateContext{Graph: graph, Policy: policy,
		Catalog: accepted.Catalog, Network: network, NowUnixMS: req.NowUnixMS}, exclusions); err != nil {
		return RuntimeCatalogPlanResult{}, err
	}
	if err := reconcileRuntimePersistentRepairProjectionLocked(ctx, store, routing.RouteColdTemplateContext{Graph: graph, Policy: policy, Catalog: accepted.Catalog, Network: network, NowUnixMS: req.NowUnixMS}, exclusions, accepted); err != nil {
		return RuntimeCatalogPlanResult{}, err
	}
	config, err = runtimeBindingConfigLocked(store, req.ProfileID, req.NowUnixMS)
	if err != nil {
		return RuntimeCatalogPlanResult{}, err
	}
	scope := routing.TargetEvidenceScope{Profile: graph.ProfileIdentity, ConfigurationRevision: config.ConfigurationRevision,
		PolicySHA256: policyID, PathGraphSHA256: graphID, NetworkContextID: network.OpaqueID,
		DNSContextID: routing.RoutePlanDNSContextID(network.OpaqueID, network.DNSEpoch)}
	learning := runtimeTargetCommittedLearning(store)
	observationOnly := learning != nil && learning.ObservationOnly
	if observationOnly {
		// Ordinary rows and clear barriers remain immutable diagnostics. Current
		// catalog/network facts supply an empty local view, never those old rows.
		learning, err = runtimeCatalogObservationPlanningView(scope, accepted.Catalog.IdentitySHA256,
			policy, config.StateVersion.Generation, req.NowUnixMS)
		if err != nil {
			return RuntimeCatalogPlanResult{}, err
		}
	} else if learning == nil || learning.Snapshot == nil || learning.Snapshot.Scope != scope || learning.CatalogIdentitySHA256 != accepted.Catalog.IdentitySHA256 {
		epoch := uint64(1)
		if learning != nil {
			if learning.ScopeEpoch == math.MaxUint64 {
				return RuntimeCatalogPlanResult{}, ErrRuntimeCatalogFence
			}
			epoch = learning.ScopeEpoch + 1
		}
		snapshot, err := routing.NewTargetEvidenceSnapshot(scope, epoch, policy.AllowedPaths, routing.DefaultTargetEvidenceLimits(), req.NowUnixMS)
		if err != nil {
			return RuntimeCatalogPlanResult{}, err
		}
		if err := store.mutateAndSaveLocked(func() {
			store.state.RuntimeTargetLearning = &runtimeTargetLearningState{SchemaVersion: runtimeTargetStateSchema,
				ScopeEpoch: epoch, Snapshot: &snapshot, CatalogIdentitySHA256: accepted.Catalog.IdentitySHA256}
		}); err != nil {
			return RuntimeCatalogPlanResult{}, err
		}
		config, err = runtimeBindingConfigLocked(store, req.ProfileID, req.NowUnixMS)
		if err != nil {
			return RuntimeCatalogPlanResult{}, err
		}
		learning = runtimeTargetCommittedLearning(store)
		store.runtimeTargetIssued = nil
		store.runtimeCatalogIssued = nil
	}
	// A report may have retained native windows while its durable cohort update
	// failed. Retry that bounded write before returning an old cached plan;
	// otherwise a known path-identity change could keep authorizing stale Rank
	// evidence. A failed write must not produce a fresh execution capability.
	if !observationOnly {
		if err := commitRuntimeTransferSamplesLocked(store, req.NowUnixMS); err != nil {
			return RuntimeCatalogPlanResult{}, err
		}
		if err := commitRuntimeTransferPathRetirementsLocked(ctx, store, accepted, req.NowUnixMS); err != nil {
			return RuntimeCatalogPlanResult{}, err
		}
	}
	if config.StateVersion != store.versionLocked() {
		config, err = runtimeBindingConfigLocked(store, req.ProfileID, req.NowUnixMS)
		if err != nil {
			return RuntimeCatalogPlanResult{}, err
		}
		if observationOnly {
			learning, err = runtimeCatalogObservationPlanningView(scope, accepted.Catalog.IdentitySHA256,
				policy, config.StateVersion.Generation, req.NowUnixMS)
			if err != nil {
				return RuntimeCatalogPlanResult{}, err
			}
		} else {
			learning = runtimeTargetCommittedLearning(store)
		}
	}
	for i := len(store.runtimeCatalogIssued) - 1; i >= 0; i-- {
		ticket := store.runtimeCatalogIssued[i]
		if observationOnly {
			execution := ticket.Result.BaselineSnapshot.CatalogExecution
			if len(ticket.Result.TargetPlans) != 0 || len(ticket.HotPrimaryAvailable) != 0 || execution == nil ||
				len(execution.TargetPlans) != 0 || !ticket.Result.BaselineSnapshot.DefaultEntryAbsent ||
				execution.CatalogIdentitySHA256 != accepted.Catalog.IdentitySHA256 || execution.Source != accepted.Catalog.Source {
				continue
			}
		}
		if ticket.Result.SourceStateVersion == config.StateVersion && ticket.Result.CatalogIdentitySHA256 == accepted.Catalog.IdentitySHA256 &&
			ticket.Result.BaselineSnapshot.CatalogExecution != nil &&
			ticket.Result.BaselineSnapshot.CatalogExecution.AutomaticRoutingState == automaticState &&
			ticket.Result.LearningScope.Scope == scope && ticket.Result.LearningScope.Epoch == learning.ScopeEpoch &&
			req.NowUnixMS >= ticket.IssuedAtUnixMS && req.NowUnixMS < routing.RoutePlanSnapshotRefreshDeadline(ticket.Result.BaselineSnapshot) {
			return cloneRuntimeCatalogPlans(ticket.Result), nil
		}
	}
	ls, err := routing.NewRoutePlanLearningScope(scope, learning.ScopeEpoch)
	if err != nil {
		return RuntimeCatalogPlanResult{}, err
	}
	templateContext := routing.RouteColdTemplateContext{Graph: graph, Policy: policy, Catalog: accepted.Catalog,
		Network: network, LearningScope: *ls, NowUnixMS: req.NowUnixMS}
	if config.ConfigurationRevision != static.configurationRevision || config.Profile.ContentSHA256 != graph.ProfileIdentity.ContentSHA256 {
		return RuntimeCatalogPlanResult{}, ErrRuntimeCatalogFence
	}
	if err := runtimeCatalogPlanEvidenceLocked(store, config); err != nil {
		return RuntimeCatalogPlanResult{}, err
	}
	health, err := runtimeCatalogPathHealthSnapshot(policy, network, accepted.Catalog.Source, config.MetricSamples, req.NowUnixMS)
	if err != nil {
		return RuntimeCatalogPlanResult{}, err
	}
	prepared, err := routing.PrepareRankContext(graph, policy)
	if err != nil {
		return RuntimeCatalogPlanResult{}, err
	}
	result := RuntimeCatalogPlanResult{ProfileID: config.ProfileID, SourceStateVersion: config.StateVersion,
		CatalogIdentitySHA256: accepted.Catalog.IdentitySHA256, Catalog: cloneRuntimeCatalog(accepted.Catalog),
		LearningScope: *ls, ExcludedBindings: exclusions, Templates: []routing.RouteColdTemplate{}, TargetPlans: []RuntimeCatalogTargetPlan{}}
	seen := make(map[routing.BoundPathRef]bool)
	coldPlans := make(map[string]routing.RoutePlan)
	hotPrimaryAvailable := make(map[string]bool)
	deadline := req.NowUnixMS + int64(policy.PlanTTLSeconds)*1000
	for _, row := range accepted.Catalog.Rules {
		if !runtimeCatalogBindable(row) || runtimeCatalogExcluded(exclusions, row.RuleSpace, row.RuleIndex, row.RuleFingerprint) || seen[*row.OriginalPath] {
			continue
		}
		original := *row.OriginalPath
		seen[original] = true
		if len(seen) > routing.MaxRouteColdTemplates {
			return RuntimeCatalogPlanResult{}, ErrRuntimeCatalogCapacity
		}
		flow := routing.FlowContext{MatchKey: routing.RouteMatchKey{Kind: routing.RouteMatchKindColdOriginal}}
		coldHealth := health
		if !automaticRouting {
			// Observation retains the native outlet even when old health says it
			// is bad. Health is not permission to leave an imported rule. Use the
			// same Rank with a singleton boundary, so no hedge/fallback is issued.
			flow.AllowedPaths = []routing.BoundPathRef{original}
			coldHealth = routing.PathHealthSnapshot{ContextID: network.OpaqueID}
		}
		plan, err := routing.Rank(routing.RankInput{Prepared: prepared, Network: network, Health: coldHealth,
			ColdOriginalPath: &original, Flow: flow,
			NowUnixMS: req.NowUnixMS, PlanGeneration: config.StateVersion.Generation})
		if errors.Is(err, routing.ErrNoEligiblePath) {
			continue
		}
		if err != nil {
			return RuntimeCatalogPlanResult{}, err
		}
		originalEligible := plan.Primary == original
		reason := routing.RouteColdOriginalUnavailable
		if originalEligible {
			reason = routing.RouteColdOriginalPreferred
		}
		template, err := routing.BuildRouteColdTemplate(routing.RouteColdTemplateBuildInput{Context: templateContext,
			OriginalPath: original, OriginalEligible: originalEligible, OrderedCandidates: plan.OrderedCandidates, Secondary: plan.Secondary,
			HedgeDelayMS: plan.HedgeDelayMS, Generation: plan.Generation, ValidUntilUnixMS: plan.ValidUntilUnixMS, ReasonCode: reason})
		if err != nil {
			return RuntimeCatalogPlanResult{}, err
		}
		result.Templates = append(result.Templates, template)
		coldPlans[template.IdentitySHA256] = plan
		if template.ValidUntilUnixMS < deadline {
			deadline = template.ValidUntilUnixMS
		}
	}
	view, err := routing.ReduceTargetEvidence(routing.ReduceTargetEvidenceInput{Previous: *learning.Snapshot, Scope: scope,
		ScopeEpoch: learning.ScopeEpoch, NowUnixMS: req.NowUnixMS})
	if err != nil {
		return RuntimeCatalogPlanResult{}, err
	}
	for _, binding := range runtimeCatalogPruneBindings(learning, view) {
		if !automaticRouting {
			// Retain the durable facts/decisions, but do not publish an old hot
			// choice, transfer guard or trial as an execution capability.
			continue
		}
		if binding.RuleIndex == nil || runtimeCatalogExcluded(exclusions, binding.RuleSpace, *binding.RuleIndex, binding.RuleFingerprint) {
			continue
		}
		template, ok := runtimeCatalogTemplateForOriginal(result.Templates, binding.OriginalPath)
		if !ok {
			continue
		}
		constraint, err := runtimeCatalogConstraint(templateContext, binding.RuleSpace, *binding.RuleIndex, binding.RuleFingerprint, binding.OriginalPath)
		if err != nil {
			return RuntimeCatalogPlanResult{}, err
		}
		if err := routing.ValidateRouteObservedBinding(routing.RouteObservedBindingValidationInput{Context: templateContext, Template: template,
			Constraint: constraint, Binding: binding, TargetLease: routing.RoutePlanTargetBinding{Identity: binding.TargetIdentity, Epoch: binding.TargetEpoch}}); err != nil {
			return RuntimeCatalogPlanResult{}, err
		}
		candidateScope, err := routing.BuildCandidateScope(graph, policy, constraint)
		if err != nil {
			return RuntimeCatalogPlanResult{}, err
		}
		match, err := routing.RoutePlanTargetMatchKey(binding.TargetIdentity)
		if err != nil {
			return RuntimeCatalogPlanResult{}, err
		}
		comparison := runtimeTransferComparison(learning, binding, req.NowUnixMS)
		trialPreference := runtimeTransferPendingPreference(learning, binding, req.NowUnixMS)
		collectionPreference := runtimeTransferCollectionPreference(learning, binding, req.NowUnixMS)
		paused := runtimeCommittedTransferControl(store, config.ProfileID, binding.TargetIdentity).Paused
		previous := runtimeCatalogPreviousHotPlan(store, binding, view, req.NowUnixMS)
		if paused {
			comparison = nil
			trialPreference = nil
			collectionPreference = nil
		}
		previous = runtimeCatalogPreviousPlanForComparison(comparison, previous)
		plan, err := routing.Rank(routing.RankInput{Prepared: prepared, Network: network,
			TransferComparison:           comparison,
			TransferTrialPreference:      trialPreference,
			TransferCollectionPreference: collectionPreference,
			Health:                       runtimeTargetRankHealth(health, view, binding.TargetIdentity, req.NowUnixMS),
			PreviousRoutePlan:            previous,
			Flow: routing.FlowContext{MatchKey: match, AllowedPaths: candidateScope.Candidates,
				RequireIPv4: binding.TargetIdentity.Family == routing.TargetFamilyIPv4, RequireIPv6: binding.TargetIdentity.Family == routing.TargetFamilyIPv6},
			NowUnixMS: req.NowUnixMS, PlanGeneration: config.StateVersion.Generation})
		if errors.Is(err, routing.ErrNoEligiblePath) {
			continue
		}
		if err != nil {
			return RuntimeCatalogPlanResult{}, err
		}
		targetPlan := RuntimeCatalogTargetPlan{Binding: binding, Constraint: constraint, Scope: candidateScope, Plan: plan}
		if !paused {
			attachDefaultRuntimeTransferTrial(learning, &targetPlan, req.NowUnixMS)
			attachRuntimeTransferPathGuard(learning, &targetPlan, req.NowUnixMS)
		}
		targetPlan.PlanIdentitySHA256, err = RuntimeCatalogTargetPlanSHA256(targetPlan)
		if err != nil {
			return RuntimeCatalogPlanResult{}, err
		}
		result.TargetPlans = append(result.TargetPlans, targetPlan)
		bindingKey, err := routing.RouteObservedBindingSHA256(binding)
		if err != nil {
			return RuntimeCatalogPlanResult{}, err
		}
		hotPrimaryAvailable[bindingKey] = runtimeCatalogPathAvailable(view, binding.TargetIdentity, plan.Primary, req.NowUnixMS)
		// Target evidence expires independently. Native falls back to the
		// still-authorized original-rule template until Core republishes;
		// one target must not revoke every other rule during that interval.
	}
	if automaticRouting && mayIssueTransferTrial && policy.Weights.Throughput > 0 {
		// Compact decisions advance the same committed version carried by the
		// plan. Rebuild once under this lock rather than publishing changed bytes
		// with the previous generation or writing on each raw transfer window.
		changed, err := issueDefaultRuntimeTransferTrialsLocked(store, result.TargetPlans, req.NowUnixMS)
		if err != nil {
			return RuntimeCatalogPlanResult{}, err
		}
		if changed {
			req.ExpectedStateVersion = store.versionLocked()
			return s.buildRuntimeCatalogRoutePlansLocked(ctx, store, req, false)
		}
	}
	// Original native rules remain the catalog authority. Independent fixed
	// predicates are not fabricated original-rule fingerprints or Rank inputs.
	overlays := []routing.RoutePlanSnapshotEntry{}
	if v := store.state.RuntimePersistentRepairs; v != nil {
		for _, item := range v.Records {
			if item.State == RuntimePersistentRepairEnabled && item.Record.Reviewed.ProfileID == req.ProfileID {
				if req.NowUnixMS > math.MaxInt64-routing.MaxPersistentTargetExecutionMS {
					return RuntimeCatalogPlanResult{}, routing.ErrPersistentTargetRoute
				}
				deadline = min(deadline, req.NowUnixMS+routing.MaxPersistentTargetExecutionMS)
				break
			}
		}
	}
	temporary, err := buildRuntimeTemporaryTargetProjectionLocked(store, templateContext, deadline)
	if err != nil {
		return RuntimeCatalogPlanResult{}, err
	}
	persistent, err := buildRuntimePersistentRepairProjectionLocked(store, templateContext, deadline)
	if err != nil {
		return RuntimeCatalogPlanResult{}, err
	}
	fixed, err := buildRuntimeFixedRouteOperations(config, graph, accepted.Catalog, network, deadline)
	if err != nil {
		return RuntimeCatalogPlanResult{}, err
	}
	result.BaselineSnapshot, err = routing.BuildRouteCatalogOnlySnapshot(routing.RoutePlanSnapshotBuildInput{Graph: graph, Policy: policy,
		Network: network, Generation: config.StateVersion.Generation, LearningScope: ls, Entries: overlays}, accepted.Catalog,
		routing.RouteCatalogExecution{CatalogIdentitySHA256: result.CatalogIdentitySHA256, Source: accepted.Catalog.Source,
			AutomaticRoutingState: automaticState,
			FixedRouteOperations:  fixed,
			Templates:             result.Templates, ExcludedBindings: result.ExcludedBindings, TargetPlans: result.TargetPlans, TemporaryTargetRoutes: temporary, PersistentTargetRoutes: persistent,
			EnforcementMode: policy.EnforcementMode, ValidUntilUnixMS: deadline})
	if err != nil {
		return RuntimeCatalogPlanResult{}, err
	}
	if _, err := runtimeCatalogCurrentLocked(ctx, store, config, result.CatalogIdentitySHA256); err != nil {
		return RuntimeCatalogPlanResult{}, err
	}
	if err := rememberRuntimeTemporaryTargetIssuanceLocked(store, result.BaselineSnapshot, req.NowUnixMS); err != nil {
		return RuntimeCatalogPlanResult{}, err
	}
	if err := rememberRuntimePersistentRepairIssuanceLocked(ctx, store, result.BaselineSnapshot, req.NowUnixMS); err != nil {
		return RuntimeCatalogPlanResult{}, err
	}
	retained := store.runtimeCatalogIssued[:0]
	for _, ticket := range store.runtimeCatalogIssued {
		if ticket.ValidUntilUnixMS > req.NowUnixMS-300_000 {
			retained = append(retained, ticket)
		}
	}
	store.runtimeCatalogIssued = append(retained, runtimeCatalogIssued{Result: cloneRuntimeCatalogPlans(result), Context: templateContext,
		IssuedAtUnixMS: req.NowUnixMS, ValidUntilUnixMS: deadline, ColdPlans: coldPlans, HotPrimaryAvailable: hotPrimaryAvailable})
	if len(store.runtimeCatalogIssued) > runtimeTargetIssuedLimit {
		store.runtimeCatalogIssued = store.runtimeCatalogIssued[len(store.runtimeCatalogIssued)-runtimeTargetIssuedLimit:]
	}
	return result, nil
}

// This process-local empty view is fenced by the current accepted source, not
// by the ordinary diagnostic epoch. Keeping its epoch stable for one committed
// version lets cold-only cache hits retain identical bytes until expiry. Scoped
// grant learners and their separate stores/factories are not changed here.
func runtimeCatalogObservationPlanningView(scope routing.TargetEvidenceScope, catalogID string, policy routing.CanonicalPolicySpec, generation uint64, now int64) (*runtimeTargetLearningState, error) {
	snapshot, err := routing.NewTargetEvidenceSnapshot(scope, generation, policy.AllowedPaths, routing.DefaultTargetEvidenceLimits(), now)
	if err != nil {
		return nil, err
	}
	return &runtimeTargetLearningState{SchemaVersion: runtimeTargetStateSchema, ScopeEpoch: generation,
		Snapshot: &snapshot, CatalogIdentitySHA256: catalogID}, nil
}

// Expiry, withdrawal or pause removes comparison-derived hysteresis as well
// as the current preference. A retained baseline is not permanent route state.
func runtimeCatalogPreviousPlanForComparison(comparison *routing.TargetTransferComparison, previous *routing.RoutePlan) *routing.RoutePlan {
	if comparison == nil && previous != nil && (previous.ReasonCode == routing.RoutePlanReasonTargetTransfer || previous.ReasonCode == routing.RoutePlanReasonTransferBaselineRetained) {
		return nil
	}
	return previous
}

func RuntimeCatalogTargetPlanSHA256(plan RuntimeCatalogTargetPlan) (string, error) {
	if _, err := routing.CanonicalRoutePlanBytes(plan.Plan); err != nil {
		return "", err
	}
	if _, err := routing.CanonicalRouteObservedBindingBytes(plan.Binding); err != nil {
		return "", err
	}
	if _, err := routing.CanonicalRuleConstraintBytes(plan.Constraint); err != nil {
		return "", err
	}
	return routing.RouteCatalogTargetPlanIdentitySHA256(plan)
}

func runtimeCatalogExclusions(config *model.RuntimeConfig, catalog routing.RouteCatalog) ([]RuntimeCatalogExcludedBinding, error) {
	// Fixed operation predicates can overlap any original rule. A coincident
	// synthetic fingerprint does not remove that original rule's authority.
	return []RuntimeCatalogExcludedBinding{}, nil
}

func runtimeCatalogExcluded(exclusions []RuntimeCatalogExcludedBinding, space string, index uint32, fingerprint string) bool {
	for _, exclusion := range exclusions {
		if exclusion.RuleSpace == space && exclusion.RuleIndex == index && exclusion.RuleFingerprint == fingerprint {
			return true
		}
	}
	return false
}

func runtimeCatalogBindable(row routing.RouteCatalogRule) bool {
	if row.OriginalPath == nil || row.Disabled || row.Disposition != routing.RouteCatalogRoute {
		return false
	}
	for _, dependency := range row.Dependencies {
		if !dependency.Available {
			return false
		}
	}
	return true
}

func runtimeCatalogTemplateForOriginal(templates []routing.RouteColdTemplate, original routing.BoundPathRef) (routing.RouteColdTemplate, bool) {
	for _, template := range templates {
		if template.OriginalPath == original {
			return template, true
		}
	}
	return routing.RouteColdTemplate{}, false
}

func runtimeCatalogConstraint(ctx routing.RouteColdTemplateContext, space string, index uint32, fingerprint string, original routing.BoundPathRef) (routing.RuleConstraint, error) {
	for _, row := range ctx.Catalog.Rules {
		if row.RuleSpace == space && row.RuleIndex == index && row.RuleFingerprint == fingerprint && runtimeCatalogBindable(row) && *row.OriginalPath == original {
			return routing.ResolveRuleConstraint(routing.RuleConstraintResolutionInput{Graph: ctx.Graph, Policy: ctx.Policy,
				Evidence: routing.RuleResolutionEvidence{Kind: row.ResolutionKind, OriginalPath: original, MatchedRuleFingerprint: fingerprint}})
		}
	}
	return routing.RuleConstraint{}, ErrRuntimeCatalogFence
}

// The diagnostic rows and the execution snapshot are independently
// mutable copies, even when the input shared the same backing storage.
func cloneRuntimeCatalogPlans(value RuntimeCatalogPlanResult) RuntimeCatalogPlanResult {
	value.Catalog = routing.CloneRouteCatalog(value.Catalog)
	value.BaselineSnapshot = routing.ClonePublishedRoutePlanSnapshot(value.BaselineSnapshot)
	rows := routing.CloneRouteCatalogExecution(routing.RouteCatalogExecution{
		Templates: value.Templates, ExcludedBindings: value.ExcludedBindings, TargetPlans: value.TargetPlans,
	})
	value.Templates, value.ExcludedBindings, value.TargetPlans = rows.Templates, rows.ExcludedBindings, rows.TargetPlans
	return value
}

// Hysteresis may compare only equally scoped target dial evidence. A previous
// decision supported by a global probe/unknown prior cannot suppress newly
// observed target availability; a failed or expired prior path cannot stick.
func runtimeCatalogPreviousHotPlan(store *stateStore, binding routing.RouteObservedBinding, view routing.TargetEvidenceSnapshot, now int64) *routing.RoutePlan {
	key, err := routing.RouteObservedBindingSHA256(binding)
	if err != nil {
		return nil
	}
	for i := len(store.runtimeCatalogIssued) - 1; i >= 0; i-- {
		ticket := store.runtimeCatalogIssued[i]
		if !ticket.HotPrimaryAvailable[key] {
			continue
		}
		for _, hot := range ticket.Result.TargetPlans {
			other, err := routing.RouteObservedBindingSHA256(hot.Binding)
			if err == nil && other == key && hot.Plan.ValidUntilUnixMS > now && runtimeCatalogPathAvailable(view, binding.TargetIdentity, hot.Plan.Primary, now) {
				plan := hot.Plan
				return &plan
			}
		}
	}
	return nil
}

func runtimeCatalogPathAvailable(view routing.TargetEvidenceSnapshot, target routing.TargetIdentity, path routing.BoundPathRef, now int64) bool {
	for _, record := range view.Records {
		if record.Key.Target == target && record.Key.Path == path && record.Key.Level == runtimeTargetAvailabilityLevel(target) && record.Key.VerificationID == "" &&
			record.Summary.State == routing.TargetEvidenceAvailable && record.Summary.ValidUntilUnixMS > now && record.Summary.LastObservedUnixMS <= now {
			return true
		}
	}
	return false
}

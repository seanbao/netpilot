package appservice

import "github.com/seanbao/netpilot/internal/routing"

// Reconcile before the plan cache lookup. A source/network change retires the
// directive durably; returning to the old network cannot resurrect it. Learning
// clear/refresh is deliberately absent from these authority comparisons.
func reconcileRuntimeTemporaryTargetProjectionLocked(store *stateStore, ctx routing.RouteColdTemplateContext, exclusions []RuntimeCatalogExcludedBinding) error {
	if err := runtimeTemporaryTargetClockLocked(store, ctx.NowUnixMS); err != nil {
		return err
	}
	value := cloneRuntimeTemporaryTargetRoutes(store.state.RuntimeTemporaryTargetRoutes)
	if value == nil {
		return nil
	}
	changed := false
	for i, stored := range value.Records {
		if stored.State != RuntimeTemporaryTargetActive {
			continue
		}
		// Scoped directives have no legacy graph/policy authority. Their own
		// grant/actual-chain preparation and installation lane must consume them.
		if stored.Scoped != nil {
			continue
		}
		record := stored.Record
		terminal := ""
		if record.ExpiresAtUnixMS <= ctx.NowUnixMS {
			terminal = RuntimeTemporaryTargetExpired
		} else if record.Authority.Source.Profile.ID == ctx.Graph.ProfileIdentity.ID {
			binding := record.Authority.Rule
			constraint, err := runtimeCatalogConstraint(ctx, binding.RuleSpace, binding.RuleIndex, binding.RuleFingerprint, binding.OriginalPath)
			current := routing.TemporaryTargetRouteContext{Graph: ctx.Graph, Policy: ctx.Policy, Catalog: ctx.Catalog, Network: ctx.Network, Constraint: constraint, NowUnixMS: ctx.NowUnixMS}
			if err != nil || runtimeCatalogExcluded(exclusions, binding.RuleSpace, binding.RuleIndex, binding.RuleFingerprint) ||
				routing.ValidateTemporaryTargetRouteRecord(current, record) != nil {
				terminal = RuntimeTemporaryTargetInvalidated
			}
		}
		if terminal != "" {
			if err := terminateRuntimeTemporaryTargetRecord(value, i, terminal, ctx.NowUnixMS); err != nil {
				return err
			}
			changed = true
		}
	}
	if !changed {
		return nil
	}
	pruneRuntimeTemporaryTargetHistory(value)
	return store.mutateAndSaveLocked(func() { store.state.RuntimeTemporaryTargetRoutes = value })
}

func buildRuntimeTemporaryTargetProjectionLocked(store *stateStore, ctx routing.RouteColdTemplateContext, deadline int64) (*routing.TemporaryTargetRouteCollection, error) {
	input := routing.TemporaryTargetRouteCollectionInput{Epoch: 1, Source: ctx.Catalog.Source, CatalogIdentitySHA256: ctx.Catalog.IdentitySHA256,
		Network: ctx.Network, Entries: []routing.TemporaryTargetRouteExecution{}}
	if value := store.state.RuntimeTemporaryTargetRoutes; value != nil {
		input.Epoch = value.Epoch
		// Legacy desired records have no current explicit scoped grant. Keep
		// them for immutable history and exact offline revocation, but never
		// restore permission by projecting their old graph/policy metadata.
		// Scoped records execute only through their independent opaque lease
		// and actual-native installation lane, not this legacy collection.
	}
	collection, err := routing.BuildTemporaryTargetRouteCollection(input)
	if err != nil {
		return nil, err
	}
	return &collection, nil
}

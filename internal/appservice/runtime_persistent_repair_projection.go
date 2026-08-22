package appservice

import (
	"context"
	"math"
	"slices"

	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

func runtimePersistentRepairExecutionContext(ctx routing.RouteColdTemplateContext, record rulerepair.PersistentRepairRecord) (routing.TemporaryTargetRouteContext, routing.TemporaryTargetRouteAuthority, routing.BoundPathRef, error) {
	var zero routing.TemporaryTargetRouteContext
	for _, row := range ctx.Catalog.Rules {
		if row.RuleSpace != "main" || int(row.RuleIndex) != record.Reviewed.OriginalRuleIndex || row.RuleFingerprint != record.Reviewed.OriginalRuleFingerprint ||
			row.OriginalPath == nil || row.ResolutionKind != routing.RuleResolutionConcreteRule || !runtimeCatalogBindable(row) {
			continue
		}
		constraint, err := runtimeCatalogConstraint(ctx, row.RuleSpace, row.RuleIndex, row.RuleFingerprint, *row.OriginalPath)
		if err != nil || constraint.Class != routing.RuleConstraintAdaptive {
			return zero, routing.TemporaryTargetRouteAuthority{}, routing.BoundPathRef{}, routing.ErrPersistentTargetRoute
		}
		current := routing.TemporaryTargetRouteContext{Graph: ctx.Graph, Policy: ctx.Policy, Catalog: ctx.Catalog, Network: ctx.Network, Constraint: constraint, NowUnixMS: ctx.NowUnixMS}
		authority, err := routing.BuildTemporaryTargetRouteAuthority(current, routing.TemporaryTargetRuleBinding{RuleSpace: row.RuleSpace, RuleIndex: row.RuleIndex, RuleIndexKnown: true, RuleFingerprint: row.RuleFingerprint, ResolutionKind: row.ResolutionKind, OriginalPath: *row.OriginalPath})
		if err != nil {
			return zero, authority, routing.BoundPathRef{}, err
		}
		for _, path := range constraint.AllowedPaths {
			name := path.Name
			if path.Type == routing.PathTypeDirect {
				name = "DIRECT"
			}
			if name == record.Reviewed.Path && !slices.Contains(constraint.ForbiddenPaths, path) && !slices.Contains(ctx.Policy.ForbiddenPaths, path) {
				return current, authority, path, nil
			}
		}
	}
	return zero, routing.TemporaryTargetRouteAuthority{}, routing.BoundPathRef{}, routing.ErrPersistentTargetRoute
}

// Runs before the plan-cache lookup. Equal-content rule-provider replacement
// under the same native owner retires the durable rule, so ABA cannot revive
// it. A new owner may bind identical original content after an ordinary restart.
func reconcileRuntimePersistentRepairProjectionLocked(ctx context.Context, store *stateStore, current routing.RouteColdTemplateContext, excluded []RuntimeCatalogExcludedBinding, accepted *runtimeCatalogAccepted) error {
	if err := runtimePersistentRepairClockLocked(store, current.NowUnixMS); err != nil {
		return err
	}
	v := cloneRuntimePersistentRepairs(store.state.RuntimePersistentRepairs)
	if v == nil {
		return nil
	}
	changed := false
	binding := ""
	for i, item := range v.Records {
		if item.Scoped != nil {
			continue
		}
		// Old reviewed data is preserved, but lacks the current separately
		// confirmed typed root/member and direction authorization. Its current
		// production projection cannot manufacture that authority from PathRef.
		if item.Record.Reviewed.ProfileID == current.Graph.ProfileIdentity.ID && (item.State == RuntimePersistentRepairEnabled || item.State == RuntimePersistentRepairDisabled) {
			if err := transitionRuntimePersistentRepair(v, i, RuntimePersistentRepairNeedsReview, current.NowUnixMS); err != nil {
				return err
			}
			changed = true
			continue
		}
		r := item.Record
		if (item.State != RuntimePersistentRepairEnabled && item.State != RuntimePersistentRepairDisabled) || r.Reviewed.ProfileID != current.Graph.ProfileIdentity.ID {
			continue
		}
		_, _, _, permissionErr := runtimePersistentRepairExecutionContext(current, r)
		retire := permissionErr != nil || r.Reviewed.ConfigurationRevision != current.Catalog.Source.ConfigurationRevision ||
			runtimeCatalogExcluded(excluded, "main", uint32(r.Reviewed.OriginalRuleIndex), r.Reviewed.OriginalRuleFingerprint) || item.NativeBinding == nil ||
			item.NativeBinding.OwnerEpoch == current.Catalog.Source.OwnerEpoch && item.NativeBinding.RuleRevision != current.Catalog.Source.RuleRevision
		if !retire {
			if binding == "" {
				reader, ok := accepted.Reader.(RuntimePersistentRepairBindingReader)
				if !ok {
					return ErrRuntimeCatalogSource
				}
				var err error
				binding, err = reader.ReadRuntimePersistentRepairBinding(ctx, accepted.CaptureID, accepted.Publication, current.Graph.ProfileIdentity.ID, current.Catalog.Source.ConfigurationRevision)
				if err != nil {
					return err
				}
				if !validConfigurationRevision(binding) {
					return ErrRuntimeCatalogSource
				}
			}
			retire = binding != r.Reviewed.SourceBindingSHA256
		}
		if retire {
			if err := transitionRuntimePersistentRepair(v, i, RuntimePersistentRepairNeedsReview, current.NowUnixMS); err != nil {
				return err
			}
			changed = true
		} else if item.NativeBinding.OwnerEpoch != current.Catalog.Source.OwnerEpoch {
			v.Records[i].NativeBinding = &RuntimePersistentRepairNativeBinding{OwnerEpoch: current.Catalog.Source.OwnerEpoch, RuleRevision: current.Catalog.Source.RuleRevision}
			changed = true
		}
	}
	if !changed {
		return nil
	}
	pruneRuntimePersistentRepairHistory(v)
	return store.mutateAndSaveLocked(func() { store.state.RuntimePersistentRepairs = v })
}

func buildRuntimePersistentRepairProjectionLocked(store *stateStore, ctx routing.RouteColdTemplateContext, deadline int64) (*routing.PersistentTargetRouteCollection, error) {
	if ctx.NowUnixMS > math.MaxInt64-routing.MaxPersistentTargetExecutionMS {
		return nil, routing.ErrPersistentTargetRoute
	}
	collection := routing.PersistentTargetRouteCollection{Epoch: 1, Source: ctx.Catalog.Source, CatalogIdentitySHA256: ctx.Catalog.IdentitySHA256, Network: ctx.Network, Entries: []routing.PersistentTargetRouteExecution{}}
	if v := store.state.RuntimePersistentRepairs; v != nil {
		collection.Epoch = v.Epoch
	}
	// This legacy wire can carry revocation/epoch metadata only. Current
	// execution comes exclusively from the independent opaque scoped factory.
	out, err := routing.BuildPersistentTargetRouteCollection(collection)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

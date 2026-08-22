package appservice

import (
	"reflect"
	"slices"

	"github.com/seanbao/netpilot/internal/routing"
)

func attachRuntimeTransferPathGuard(value *runtimeTargetLearningState, plan *RuntimeCatalogTargetPlan, now int64) {
	for _, item := range value.TransferDecisions {
		if item.Trial == nil || item.Baseline == nil || item.ReviewInvalidatedBy != nil || item.PathInvalidatedBy != nil ||
			!reflect.DeepEqual(item.Binding, plan.Binding) || now < item.CreatedUnixMS || now >= item.ValidUntilUnixMS {
			continue
		}
		// A pending trial can influence baseline hysteresis without a completed
		// comparison. Both that preference and its finite trial need the fence.
		if plan.TransferTrial == nil && plan.Plan.ReasonCode != routing.RoutePlanReasonTargetTransfer && plan.Plan.ReasonCode != routing.RoutePlanReasonTransferBaselineRetained && runtimeTransferPendingPreference(value, plan.Binding, now) == nil &&
			!((item.TrialStoppedBy != nil || item.CohortInvalidatedBy != nil) && runtimeTransferCollectionPreference(value, plan.Binding, now) != nil) {
			return
		}
		binding, err := routing.RouteObservedBindingSHA256(item.Binding)
		if err != nil {
			return
		}
		g := &routing.RouteTransferPathGuard{SchemaVersion: 1, CohortIdentitySHA256: item.Trial.IdentitySHA256,
			BindingIdentitySHA256: binding, CreatedAtUnixMS: item.CreatedUnixMS, ValidUntilUnixMS: item.ValidUntilUnixMS}
		for _, path := range []routing.BoundPathRef{*item.Baseline, item.Trial.Candidate} {
			var chain []string
			for _, sample := range item.Samples {
				if sample.Path != path {
					continue
				}
				if chain != nil && !slices.Equal(chain, sample.AdapterChain) {
					return
				}
				chain = sample.AdapterChain
			}
			if chain != nil {
				g.Paths = append(g.Paths, routing.RouteTransferPathChain{Path: path, AdapterChain: slices.Clone(chain)})
			}
		}
		g.IdentitySHA256 = routing.RouteTransferPathGuardSHA256(*g)
		plan.TransferPathGuard = g
		return
	}
}

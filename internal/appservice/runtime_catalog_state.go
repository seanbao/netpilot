package appservice

import (
	"fmt"

	"github.com/seanbao/netpilot/internal/routing"
)

func validateRuntimeCatalogObservedState(learning *runtimeTargetLearningState) error {
	if len(learning.ObservedBindings) == 0 {
		return nil
	}
	if learning.Snapshot == nil || !validConfigurationRevision(learning.CatalogIdentitySHA256) {
		return ErrRuntimeCatalogFence
	}
	scopeID, err := routing.TargetEvidenceScopeSHA256(learning.Snapshot.Scope)
	if err != nil {
		return err
	}
	seen := make(map[string]bool, len(learning.ObservedBindings))
	for _, binding := range learning.ObservedBindings {
		key, err := routing.RouteObservedBindingSHA256(binding)
		if err != nil || seen[key] || binding.RuleIndex == nil || binding.CatalogIdentitySHA256 != learning.CatalogIdentitySHA256 ||
			binding.ScopeIdentitySHA256 != scopeID || binding.ScopeEpoch != learning.ScopeEpoch ||
			binding.TargetEpoch != runtimeTargetLeaseEpoch(*learning.Snapshot, binding.TargetIdentity) ||
			binding.OriginalPath.ProfileID != learning.Snapshot.Scope.Profile.ID || binding.OriginalPath.ProfileContentSHA256 != learning.Snapshot.Scope.Profile.ContentSHA256 {
			return fmt.Errorf("%w: persisted observed binding differs", ErrRuntimeCatalogFence)
		}
		seen[key] = true
	}
	return nil
}

func runtimeCatalogForgetTarget(learning *runtimeTargetLearningState, target routing.TargetIdentity) {
	decisions := learning.TransferDecisions[:0]
	for _, decision := range learning.TransferDecisions {
		if decision.Binding.TargetIdentity != target {
			decisions = append(decisions, decision)
		}
	}
	learning.TransferDecisions = decisions
	kept := learning.ObservedBindings[:0]
	for _, binding := range learning.ObservedBindings {
		if binding.TargetIdentity != target {
			kept = append(kept, binding)
		}
	}
	learning.ObservedBindings = kept
}

func runtimeCatalogPruneBindings(learning *runtimeTargetLearningState, snapshot routing.TargetEvidenceSnapshot) []routing.RouteObservedBinding {
	var kept []routing.RouteObservedBinding
	for _, binding := range learning.ObservedBindings {
		if binding.CatalogIdentitySHA256 == learning.CatalogIdentitySHA256 && binding.ScopeEpoch == learning.ScopeEpoch &&
			binding.TargetEpoch == runtimeTargetLeaseEpoch(snapshot, binding.TargetIdentity) {
			kept = append(kept, binding)
		}
	}
	return kept
}

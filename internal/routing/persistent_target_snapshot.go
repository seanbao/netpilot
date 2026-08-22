package routing

import "slices"

func validateCatalogPersistentTargetRoutes(snapshot RoutePlanSnapshot, excluded map[string]bool) error {
	execution := snapshot.CatalogExecution
	collection := execution.PersistentTargetRoutes
	if collection == nil {
		return nil
	}
	if _, err := CanonicalPersistentTargetRouteCollectionBytes(*collection); err != nil {
		return err
	}
	network := collection.Network
	if collection.Source != execution.Source || collection.CatalogIdentitySHA256 != execution.CatalogIdentitySHA256 || network.OpaqueID != snapshot.NetworkContextID ||
		network.Generation != snapshot.NetworkGeneration || network.DNSEpoch != snapshot.DNSEpoch || network.AndroidNetworkGeneration != snapshot.AndroidNetworkGeneration ||
		network.PolicySHA256 != snapshot.PolicySHA256 || len(collection.Entries) > 0 && execution.EnforcementMode != RouteEnforcementEnforce {
		return ErrPersistentTargetRoute
	}
	for _, entry := range collection.Entries {
		a, b := entry.Authority, entry.Authority.Rule
		if excluded[routeCatalogExecutionRowKey(b.RuleSpace, b.RuleIndex, b.RuleFingerprint, routeCatalogPathAdapter(b.OriginalPath))] ||
			a.GraphSHA256 != snapshot.GraphSHA256 || a.GraphGeneration != snapshot.GraphGeneration || a.PolicySHA256 != snapshot.PolicySHA256 || entry.ValidUntilUnixMS > execution.ValidUntilUnixMS {
			return ErrPersistentTargetRoute
		}
	}
	return nil
}

func validatePersistentTargetSnapshotPolicy(graph PathGraph, policy CanonicalPolicySpec, network NetworkContext, collection *PersistentTargetRouteCollection) error {
	if collection == nil {
		return nil
	}
	if collection.Network != network || len(collection.Entries) > 0 && policy.EnforcementMode != RouteEnforcementEnforce {
		return ErrPersistentTargetRoute
	}
	for _, entry := range collection.Entries {
		b := entry.Authority.Rule
		constraint, err := ResolveRuleConstraint(RuleConstraintResolutionInput{Graph: graph, Policy: policy, Evidence: RuleResolutionEvidence{Kind: b.ResolutionKind, OriginalPath: b.OriginalPath, MatchedRuleFingerprint: b.RuleFingerprint}})
		if err != nil || constraint.Class != RuleConstraintAdaptive {
			return ErrPersistentTargetRoute
		}
		digest, err := routeCatalogDigest("netpilot/temporary-target-constraint/v1", constraint)
		if err != nil || digest != entry.Authority.ConstraintSHA256 || !slices.Contains(constraint.AllowedPaths, entry.SelectedPath) ||
			slices.Contains(constraint.ForbiddenPaths, entry.SelectedPath) || slices.Contains(policy.ForbiddenPaths, entry.SelectedPath) {
			return ErrPersistentTargetRoute
		}
	}
	return nil
}

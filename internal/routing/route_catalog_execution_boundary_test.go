package routing

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

// Build the transport projection from two independently admitted actual
// target/rule pairs and the shared Rank path, not hand-authored plan fields.
func catalogExecutionObservedFixture(t testing.TB, modes ...RouteEnforcementMode) (RoutePlanSnapshotBuildInput, RouteCatalog, RouteCatalogExecution) {
	t.Helper()
	cold, _ := routeColdFixture(t)
	if len(modes) > 0 {
		policy := cold.Context.Policy
		policy.EnforcementMode = modes[0]
		cold.Context = routeColdContext(t, cold.Context.Graph, policy, cold.Context.Catalog)
	}
	ctx := cold.Context
	input := RoutePlanSnapshotBuildInput{Graph: ctx.Graph, Policy: ctx.Policy, Network: ctx.Network,
		LearningScope: &ctx.LearningScope, Generation: cold.Generation, Entries: []RoutePlanSnapshotEntry{}}
	execution := RouteCatalogExecution{CatalogIdentitySHA256: ctx.Catalog.IdentitySHA256, Source: ctx.Catalog.Source,
		EnforcementMode: ctx.Policy.EnforcementMode, ValidUntilUnixMS: cold.ValidUntilUnixMS,
		Templates: []RouteColdTemplate{}, ExcludedBindings: []RouteCatalogExcludedBinding{}, TargetPlans: []RouteCatalogTargetPlan{}}
	prepared, err := PrepareRankContext(ctx.Graph, ctx.Policy)
	if err != nil {
		t.Fatal(err)
	}
	for index, host := range []string{"first.example", "second.example"} {
		row := ctx.Catalog.Rules[index]
		cold.OriginalPath = *row.OriginalPath
		cold.OrderedCandidates = []BoundPathRef{cold.OriginalPath}
		for _, path := range ctx.Policy.PreferenceOrder {
			if path != cold.OriginalPath {
				cold.OrderedCandidates = append(cold.OrderedCandidates, path)
			}
		}
		template, err := BuildRouteColdTemplate(cold)
		if err != nil {
			t.Fatal(err)
		}
		constraint, err := ResolveRuleConstraint(RuleConstraintResolutionInput{Graph: ctx.Graph, Policy: ctx.Policy,
			Evidence: RuleResolutionEvidence{Kind: row.ResolutionKind, MatchedRuleFingerprint: row.RuleFingerprint, OriginalPath: *row.OriginalPath}})
		if err != nil {
			t.Fatal(err)
		}
		scope, err := BuildCandidateScope(ctx.Graph, ctx.Policy, constraint)
		if err != nil {
			t.Fatal(err)
		}
		target := TargetIdentity{Kind: TargetDomain, Value: host, Port: 443, Protocol: TargetTCP, Family: TargetFamilyAny}
		rowIndex := row.RuleIndex
		binding := RouteObservedBinding{CatalogIdentitySHA256: ctx.Catalog.IdentitySHA256, RuleSpace: row.RuleSpace, RuleIndex: &rowIndex,
			RuleFingerprint: row.RuleFingerprint, OriginalPath: *row.OriginalPath, ScopeIdentitySHA256: ctx.LearningScope.IdentitySHA256,
			ScopeEpoch: ctx.LearningScope.Epoch, TargetIdentity: target, TargetEpoch: uint64(index + 10)}
		if err := ValidateRouteObservedBinding(RouteObservedBindingValidationInput{Context: ctx, Template: template, Constraint: constraint, Binding: binding,
			TargetLease: RoutePlanTargetBinding{Identity: target, Epoch: binding.TargetEpoch}}); err != nil {
			t.Fatal(err)
		}
		match, err := RoutePlanTargetMatchKey(target)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := Rank(RankInput{Prepared: prepared, Flow: FlowContext{MatchKey: match, AllowedPaths: scope.Candidates, ForbiddenPaths: constraint.ForbiddenPaths},
			Network: ctx.Network, Health: unknownRankHealth(ctx.Network.OpaqueID), PlanGeneration: cold.Generation, NowUnixMS: ctx.NowUnixMS})
		if err != nil {
			t.Fatal(err)
		}
		if plan.ValidUntilUnixMS < execution.ValidUntilUnixMS {
			execution.ValidUntilUnixMS = plan.ValidUntilUnixMS
		}
		hot := RouteCatalogTargetPlan{Binding: binding, Constraint: constraint, Scope: scope, Plan: plan}
		hot.PlanIdentitySHA256, err = RouteCatalogTargetPlanIdentitySHA256(hot)
		if err != nil {
			t.Fatal(err)
		}
		execution.Templates = append(execution.Templates, template)
		execution.TargetPlans = append(execution.TargetPlans, hot)
	}
	// A separately selected native SUB-RULE remains outside ordinary templates.
	row := ctx.Catalog.Rules[len(ctx.Catalog.Rules)-1]
	execution.ExcludedBindings = append(execution.ExcludedBindings, RouteCatalogExcludedBinding{RuleSpace: row.RuleSpace, RuleIndex: row.RuleIndex, RuleFingerprint: row.RuleFingerprint, ActualAdapter: row.ActualAdapter, ReasonCode: "selected_rule"})
	return input, ctx.Catalog, execution
}

func TestCatalogExecutionPublishesOnlyObservedPairsAndOwnsCanonicalProjection(t *testing.T) {
	input, catalog, execution := catalogExecutionObservedFixture(t)
	snapshot, err := BuildRouteCatalogOnlySnapshot(input, catalog, execution)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateRoutePlanSnapshot(input.Graph, input.Policy, input.Network, snapshot); err != nil {
		t.Fatal(err)
	}
	wire, err := CanonicalRoutePlanSnapshotBytes(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseCanonicalRoutePlanSnapshot(wire)
	if err != nil || !reflect.DeepEqual(parsed, snapshot) {
		t.Fatalf("snapshot round trip: %v", err)
	}
	if RoutePlanSnapshotPlanCount(parsed) != 4 || parsed.SourcePlanCount != 4 || len(parsed.CatalogExecution.TargetPlans) != 2 || len(parsed.CatalogExecution.ExcludedBindings) != 1 || !parsed.DefaultEntryAbsent {
		t.Fatal("catalog expanded actual pairs or counted an exclusion as an executable plan")
	}
	execution.Templates[0], execution.Templates[1] = execution.Templates[1], execution.Templates[0]
	execution.TargetPlans[0], execution.TargetPlans[1] = execution.TargetPlans[1], execution.TargetPlans[0]
	reordered, err := BuildRouteCatalogOnlySnapshot(input, catalog, execution)
	if err != nil {
		t.Fatal(err)
	}
	reorderedWire, err := CanonicalRoutePlanSnapshotBytes(reordered)
	if err != nil || !bytes.Equal(wire, reorderedWire) {
		t.Fatal("capture ordering changed the canonical execution identity")
	}
	execution.TargetPlans[0].Binding.TargetIdentity.Value = "mutated.example"
	execution.TargetPlans[0].Scope.Candidates[0].Name = "mutated-path"
	execution.ExcludedBindings[0].ActualAdapter = "wrong-adapter"
	unchanged, err := CanonicalRoutePlanSnapshotBytes(snapshot)
	if err != nil || !bytes.Equal(wire, unchanged) {
		t.Fatal("published snapshot borrowed mutable caller bindings")
	}
}

func TestCatalogExecutionAllowsIndependentTargetDeadline(t *testing.T) {
	input, catalog, execution := catalogExecutionObservedFixture(t)
	hot := &execution.TargetPlans[0]
	hot.Plan.ValidUntilUnixMS = execution.ValidUntilUnixMS - 1
	var err error
	hot.PlanIdentitySHA256, err = RouteCatalogTargetPlanIdentitySHA256(*hot)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := BuildRouteCatalogOnlySnapshot(input, catalog, execution)
	if err != nil {
		t.Fatalf("independently expiring target revoked cold execution: %v", err)
	}
	wire, err := CanonicalRoutePlanSnapshotBytes(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if parsed, err := ParseCanonicalRoutePlanSnapshot(wire); err != nil || !reflect.DeepEqual(parsed, snapshot) {
		t.Fatalf("independent expiry failed canonical round trip: %v", err)
	}
}

func TestCatalogExecutionRejectsCrossTargetReplayAndExcludedBindingResurrection(t *testing.T) {
	for _, kind := range []string{"source-update", "actual-adapter", "missing-position", "target-replay", "excluded-hot", "duplicate-hot", "scope-replay", "template-missing", "constraint-broadened", "zero-hot-lease"} {
		t.Run(kind, func(t *testing.T) {
			input, catalog, execution := catalogExecutionObservedFixture(t)
			valid, err := BuildRouteCatalogOnlySnapshot(input, catalog, execution)
			if err != nil {
				t.Fatal(err)
			}
			validWire, err := CanonicalRoutePlanSnapshotBytes(valid)
			if err != nil {
				t.Fatal(err)
			}
			hot := &execution.TargetPlans[0]
			switch kind {
			case "source-update":
				execution.Source.ProxyRevision = routeCatalogTestHash("f")
			case "actual-adapter":
				execution.ExcludedBindings[0].ActualAdapter = "DIRECT"
			case "missing-position":
				hot.Binding.RuleIndex = nil
			case "target-replay":
				hot.Binding.TargetIdentity.Value = "different.example"
			case "excluded-hot":
				execution.ExcludedBindings = append(execution.ExcludedBindings, RouteCatalogExcludedBinding{RuleSpace: hot.Binding.RuleSpace, RuleIndex: *hot.Binding.RuleIndex, RuleFingerprint: hot.Binding.RuleFingerprint, ActualAdapter: routeCatalogPathAdapter(hot.Binding.OriginalPath), ReasonCode: "fixed_overlay"})
			case "duplicate-hot":
				execution.TargetPlans = append(execution.TargetPlans, *hot)
			case "scope-replay":
				hot.Binding.ScopeEpoch++
			case "template-missing":
				execution.Templates = execution.Templates[1:]
			case "constraint-broadened":
				hot.Constraint.AllowedPaths = append(hot.Constraint.AllowedPaths, hot.Constraint.OriginalPath)
			case "zero-hot-lease":
				hot.Plan.ValidUntilUnixMS = 0
			}
			// Rehash the changed object: the source/binding/semantic fence must
			// reject it even when a caller supplies a self-consistent digest.
			hot.PlanIdentitySHA256, err = RouteCatalogTargetPlanIdentitySHA256(*hot)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := BuildRouteCatalogOnlySnapshot(input, catalog, execution); err == nil {
				t.Fatalf("accepted %s", kind)
			}
			if unchanged, err := CanonicalRoutePlanSnapshotBytes(valid); err != nil || !bytes.Equal(unchanged, validWire) {
				t.Fatal("failed replacement damaged the previously issued snapshot")
			}
		})
	}
}

func TestCatalogExecutionParserRejectsRehashedHotPlanPayload(t *testing.T) {
	input, catalog, execution := catalogExecutionObservedFixture(t)
	snapshot, err := BuildRouteCatalogOnlySnapshot(input, catalog, execution)
	if err != nil {
		t.Fatal(err)
	}
	hot := &snapshot.CatalogExecution.TargetPlans[0]
	hot.Binding.TargetIdentity.Value = "borrowed.example"
	hot.PlanIdentitySHA256, err = RouteCatalogTargetPlanIdentitySHA256(*hot)
	if err != nil {
		t.Fatal(err)
	}
	snapshot.ContentSHA256, err = routePlanSnapshotContentSHA256(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	wire, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseCanonicalRoutePlanSnapshot(wire); err == nil {
		t.Fatal("parser accepted rehashed binding for another target's Rank result")
	}
}

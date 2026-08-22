package routing

import (
	"bytes"
	"reflect"
	"testing"
)

func catalogExecutionFixture(t testing.TB) (RoutePlanSnapshotBuildInput, RouteCatalog, RouteCatalogExecution) {
	t.Helper()
	input, template := routeColdFixture(t)
	ctx := input.Context
	build := RoutePlanSnapshotBuildInput{Graph: ctx.Graph, Policy: ctx.Policy, Network: ctx.Network, LearningScope: &ctx.LearningScope, Generation: template.Generation, Entries: []RoutePlanSnapshotEntry{}}
	execution := RouteCatalogExecution{CatalogIdentitySHA256: ctx.Catalog.IdentitySHA256, Source: ctx.Catalog.Source,
		EnforcementMode: ctx.Policy.EnforcementMode, ValidUntilUnixMS: template.ValidUntilUnixMS,
		Templates: []RouteColdTemplate{template}, ExcludedBindings: []RouteCatalogExcludedBinding{}, TargetPlans: []RouteCatalogTargetPlan{}}
	return build, ctx.Catalog, execution
}

func TestCatalogOnlySnapshotCanonicalRoundTripDoesNotInventDefault(t *testing.T) {
	input, catalog, execution := catalogExecutionFixture(t)
	snapshot, err := BuildRouteCatalogOnlySnapshot(input, catalog, execution)
	if err != nil {
		t.Fatal(err)
	}
	if !snapshot.DefaultEntryAbsent || !reflect.DeepEqual(snapshot.DefaultEntry, RoutePlanSnapshotEntry{}) || RoutePlanSnapshotPlanCount(snapshot) != 1 {
		t.Fatal("invented default or counted catalog rules as plans")
	}
	if err := ValidateRoutePlanSnapshot(input.Graph, input.Policy, input.Network, snapshot); err != nil {
		t.Fatal(err)
	}
	encoded, err := CanonicalRoutePlanSnapshotBytes(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseCanonicalRoutePlanSnapshot(encoded)
	if err != nil || !reflect.DeepEqual(parsed, snapshot) {
		t.Fatalf("round trip: %v", err)
	}
	if bytes.Contains(encoded, []byte(`"rules":`)) {
		t.Fatal("full native catalog leaked into bounded snapshot")
	}
	parsed.CatalogExecution.Templates[0].OrderedCandidates[0].Name = "caller-mutated"
	if _, err := CanonicalRoutePlanSnapshotBytes(snapshot); err != nil {
		t.Fatalf("parse aliased original: %v", err)
	}
	execution.Templates[0].OrderedCandidates[0].Name = "input-mutated"
	if _, err := CanonicalRoutePlanSnapshotBytes(snapshot); err != nil {
		t.Fatalf("builder aliased source: %v", err)
	}
}

func TestCatalogOnlyEmptyDecisionsKeepRejectAndBoundedExpiry(t *testing.T) {
	input, catalog, execution := catalogExecutionFixture(t)
	execution.Templates = []RouteColdTemplate{}
	snapshot, err := BuildRouteCatalogOnlySnapshot(input, catalog, execution)
	if err != nil {
		t.Fatal(err)
	}
	if RoutePlanSnapshotPlanCount(snapshot) != 0 || snapshot.SourcePlanCount != 0 || snapshot.CatalogExecution.ValidUntilUnixMS <= 0 {
		t.Fatal("empty permission invented plan or lost expiry")
	}
	if err := ValidateRoutePlanSnapshot(input.Graph, input.Policy, input.Network, snapshot); err != nil {
		t.Fatal(err)
	}
	snapshot.CatalogExecution = nil
	if _, err := CanonicalRoutePlanSnapshotBytes(snapshot); err == nil {
		t.Fatal("absent default accepted without catalog authority")
	}
}

func TestCatalogOnlySnapshotRejectsForeignTemplatesExclusionsAndDefault(t *testing.T) {
	for _, kind := range []string{"foreign-template", "invented-exclusion", "default-present", "wrong-enforcement", "expired-summary"} {
		t.Run(kind, func(t *testing.T) {
			input, catalog, execution := catalogExecutionFixture(t)
			switch kind {
			case "foreign-template":
				execution.Templates[0].CatalogIdentitySHA256 = routeCatalogTestHash("f")
			case "invented-exclusion":
				execution.ExcludedBindings = []RouteCatalogExcludedBinding{{RuleSpace: "main", RuleIndex: 100, RuleFingerprint: routeCatalogTestHash("9"), ActualAdapter: "DIRECT", ReasonCode: "fixed_overlay"}}
			case "default-present":
				input.DefaultEntry.Plan.Generation = 1
			case "wrong-enforcement":
				execution.EnforcementMode = "unsupported"
			case "expired-summary":
				execution.ValidUntilUnixMS = 0
			}
			if _, err := BuildRouteCatalogOnlySnapshot(input, catalog, execution); err == nil {
				t.Fatal("invalid catalog execution accepted")
			}
		})
	}
}

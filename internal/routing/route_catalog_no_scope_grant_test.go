package routing

import (
	"bytes"
	"reflect"
	"testing"
)

func TestNoScopeGrantAutomaticRoutingStatesCannotEnableExecution(t *testing.T) {
	for _, state := range []AutomaticRoutingState{"", AutomaticRoutingLegacy, AutomaticRoutingMigrationRequired, "enabled", "all_rules", "enforce"} {
		if state.GrantsAutomaticRouting() {
			t.Fatalf("state %q became a scope grant", state)
		}
	}
}

func TestNoScopeGrantMigrationStateIsCanonicalExecutionIdentityNotPolicyIdentity(t *testing.T) {
	input, catalog, execution := catalogExecutionFixture(t)
	legacy, err := BuildRouteCatalogOnlySnapshot(input, catalog, execution)
	if err != nil {
		t.Fatal(err)
	}
	execution.AutomaticRoutingState = AutomaticRoutingMigrationRequired
	current, err := BuildRouteCatalogOnlySnapshot(input, catalog, execution)
	if err != nil {
		t.Fatal(err)
	}
	if legacy.ContentSHA256 == current.ContentSHA256 || legacy.PolicySHA256 != current.PolicySHA256 ||
		!reflect.DeepEqual(legacy.LearningScope, current.LearningScope) || legacy.CatalogExecution.Source != current.CatalogExecution.Source {
		t.Fatal("migration did not bind execution, or rewrote user/source authority")
	}
	encoded, err := CanonicalRoutePlanSnapshotBytes(current)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseCanonicalRoutePlanSnapshot(encoded)
	if err != nil || parsed.CatalogExecution.AutomaticRoutingState != AutomaticRoutingMigrationRequired ||
		!bytes.Contains(encoded, []byte(`"automatic_routing_state":"migration_required"`)) {
		t.Fatalf("migration state disappeared from canonical execution: %v", err)
	}
}

func TestNoScopeGrantCatalogExecutionRejectsInventedEnableState(t *testing.T) {
	for _, state := range []AutomaticRoutingState{"enabled", "authorized", "all_rules"} {
		input, catalog, execution := catalogExecutionFixture(t)
		execution.AutomaticRoutingState = state
		if _, err := BuildRouteCatalogOnlySnapshot(input, catalog, execution); err == nil {
			t.Fatalf("invented automatic permission %q was published", state)
		}
	}
}

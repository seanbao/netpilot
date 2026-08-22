package routing

import (
	"reflect"
	"testing"
)

func catalogPersistentFixture(t *testing.T) (RoutePlanSnapshotBuildInput, RouteCatalog, RouteCatalogExecution) {
	t.Helper()
	input, catalog, execution := catalogTemporaryFixture(t)
	ctx, e := persistentExecutionFixture(t)
	e.ValidUntilUnixMS = execution.ValidUntilUnixMS
	e, err := BuildPersistentTargetRouteExecution(ctx, e)
	if err != nil {
		t.Fatal(err)
	}
	c := persistentCollectionFixture(t, e, 2, e)
	execution.PersistentTargetRoutes = &c
	return input, catalog, execution
}

func TestPersistentCatalogSnapshotPreservesBothDirectiveKindsAndCount(t *testing.T) {
	input, catalog, execution := catalogPersistentFixture(t)
	snapshot, err := BuildRouteCatalogOnlySnapshot(input, catalog, execution)
	if err != nil {
		t.Fatal(err)
	}
	if RoutePlanSnapshotPlanCount(snapshot) != 2 || snapshot.SourcePlanCount != 2 {
		t.Fatal("directive omitted from bounded plan total")
	}
	if err := ValidateRoutePlanSnapshot(input.Graph, input.Policy, input.Network, snapshot); err != nil {
		t.Fatal(err)
	}
	b, err := CanonicalRoutePlanSnapshotBytes(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseCanonicalRoutePlanSnapshot(b)
	if err != nil || !reflect.DeepEqual(parsed, snapshot) {
		t.Fatal("persistent snapshot canonical roundtrip", err)
	}
	execution.PersistentTargetRoutes.Entries[0].Scope.Domains[0] = "changed.example"
	if _, err := CanonicalRoutePlanSnapshotBytes(snapshot); err != nil {
		t.Fatal("snapshot aliases input scope", err)
	}
}

func TestPersistentCatalogSnapshotRejectsUnboundOriginalAndPermission(t *testing.T) {
	for _, kind := range []string{"unknown-row", "foreign-network", "constraint", "unknown-path", "excluded", "short-deadline", "observe"} {
		t.Run(kind, func(t *testing.T) {
			input, catalog, execution := catalogPersistentFixture(t)
			e := execution.PersistentTargetRoutes.Entries[0]
			switch kind {
			case "unknown-row":
				e.Authority.Rule.RuleIndex = 999
			case "foreign-network":
				e.Authority.Network.RouteEpoch++
			case "constraint":
				e.Authority.ConstraintSHA256 = routeCatalogTestHash("f")
			case "unknown-path":
				e.SelectedPath.Type, e.SelectedPath.Name = PathTypeNode, "unreviewed-node"
			case "excluded":
				b := e.Authority.Rule
				execution.ExcludedBindings = []RouteCatalogExcludedBinding{{RuleSpace: b.RuleSpace, RuleIndex: b.RuleIndex, RuleFingerprint: b.RuleFingerprint, ActualAdapter: routeCatalogPathAdapter(b.OriginalPath), ReasonCode: "fixed_overlay"}}
			case "short-deadline":
				execution.ValidUntilUnixMS--
			case "observe":
				execution.EnforcementMode = RouteEnforcementObserve
			}
			// Rehash independently valid shapes to test actual source/permission
			// joining, not only rejection of stale content hashes.
			e.IdentitySHA256, _ = persistentExecutionIdentity(e)
			c := persistentCollectionFixture(t, e, 2, e)
			execution.PersistentTargetRoutes = &c
			execution.TemporaryTargetRoutes = nil
			if _, err := BuildRouteCatalogOnlySnapshot(input, catalog, execution); err == nil {
				t.Fatal("unbound persistent execution admitted")
			}
		})
	}
}

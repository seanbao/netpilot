package routing

import (
	"reflect"
	"strings"
	"testing"
)

func catalogTemporaryFixture(t testing.TB) (RoutePlanSnapshotBuildInput, RouteCatalog, RouteCatalogExecution) {
	t.Helper()
	input, record := temporaryTargetFixture(t)
	learning := routeColdContext(t, input.Context.Graph, input.Context.Policy, input.Context.Catalog).LearningScope
	// Match this fixture's physical network, independent of learning lifetime.
	learning.Scope.NetworkContextID = input.Context.Network.OpaqueID
	learning.Scope.DNSContextID = RoutePlanDNSContextID(input.Context.Network.OpaqueID, input.Context.Network.DNSEpoch)
	ownedLearning, err := NewRoutePlanLearningScope(learning.Scope, learning.Epoch)
	if err != nil {
		t.Fatal(err)
	}
	entry := temporaryTargetExecution(t, record, input.Context.NowUnixMS, input.Context.NowUnixMS+10_000)
	collection := temporaryTargetCollection(t, record.Authority, record.Revision, entry)
	build := RoutePlanSnapshotBuildInput{Graph: input.Context.Graph, Policy: input.Context.Policy, Network: input.Context.Network,
		Generation: 9, LearningScope: ownedLearning, Entries: []RoutePlanSnapshotEntry{}}
	execution := RouteCatalogExecution{Source: record.Authority.Source, CatalogIdentitySHA256: record.Authority.CatalogIdentitySHA256, EnforcementMode: RouteEnforcementEnforce,
		ValidUntilUnixMS: entry.ValidUntilUnixMS, Templates: []RouteColdTemplate{}, ExcludedBindings: []RouteCatalogExcludedBinding{}, TargetPlans: []RouteCatalogTargetPlan{}, TemporaryTargetRoutes: &collection}
	return build, input.Context.Catalog, execution
}

func TestCatalogTemporaryTargetSnapshotHasIndependentCanonicalAuthority(t *testing.T) {
	input, catalog, execution := catalogTemporaryFixture(t)
	snapshot, err := BuildRouteCatalogOnlySnapshot(input, catalog, execution)
	if err != nil {
		t.Fatal(err)
	}
	if RoutePlanSnapshotPlanCount(snapshot) != 1 || snapshot.SourcePlanCount != 1 || len(snapshot.CatalogExecution.TargetPlans) != 0 || len(snapshot.CatalogExecution.Templates) != 0 {
		t.Fatal("temporary choice borrowed a cold/hot learning plan")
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
		t.Fatal("canonical temporary roundtrip differs", err)
	}
	execution.TemporaryTargetRoutes.Entries[0].Record.MatchScope.ExactTarget.Value = "caller-mutated.example"
	if _, err := CanonicalRoutePlanSnapshotBytes(snapshot); err != nil {
		t.Fatal("snapshot aliases caller collection", err)
	}
	if _, err := BuildRouteCatalogOnlySnapshot(input, catalog, execution); err == nil {
		t.Fatal("mutated collection hash accepted")
	}
}

func TestCatalogTemporaryTargetSnapshotRejectsForeignPolicyRowsAndExclusions(t *testing.T) {
	for _, change := range []string{"unknown-row", "unknown-path", "forged-constraint", "foreign-network", "exclusion", "short-snapshot", "observe"} {
		t.Run(change, func(t *testing.T) {
			input, catalog, execution := catalogTemporaryFixture(t)
			old := execution.TemporaryTargetRoutes.Entries[0]
			r := old.Record
			switch change {
			case "unknown-row":
				r.Authority.Rule.RuleIndex = 999
			case "unknown-path":
				r.SelectedPath.Name, r.SelectedPath.Type = "not-permitted", PathTypeNode
			case "forged-constraint":
				r.Authority.ConstraintSHA256 = "sha256:" + strings.Repeat("9", 64)
			case "foreign-network":
				r.Authority.Network.RouteEpoch++
			case "exclusion":
				b := r.Authority.Rule
				execution.ExcludedBindings = []RouteCatalogExcludedBinding{{RuleSpace: b.RuleSpace, RuleIndex: b.RuleIndex, RuleFingerprint: b.RuleFingerprint, ActualAdapter: routeCatalogPathAdapter(b.OriginalPath), ReasonCode: "fixed_overlay"}}
			case "short-snapshot":
				execution.ValidUntilUnixMS--
			case "observe":
				execution.EnforcementMode = RouteEnforcementObserve
			}
			var err error
			r.IdentitySHA256, err = temporaryTargetRecordDigest(r)
			if err != nil {
				t.Fatal(err)
			}
			entry := temporaryTargetExecution(t, r, old.IssuedAtUnixMS, old.ValidUntilUnixMS)
			collection := temporaryTargetCollection(t, r.Authority, r.Revision, entry)
			execution.TemporaryTargetRoutes = &collection
			if _, err := BuildRouteCatalogOnlySnapshot(input, catalog, execution); err == nil {
				t.Fatal("foreign temporary authority accepted")
			}
		})
	}
}

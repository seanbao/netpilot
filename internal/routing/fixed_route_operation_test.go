package routing

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func fixedOperationFixture(t testing.TB) (RoutePlanSnapshotBuildInput, RouteCatalog, RouteCatalogExecution) {
	t.Helper()
	input, catalog, execution := catalogExecutionFixture(t)
	entries := []FixedRouteOperation{
		{RecordID: "z-first", MatchKey: RouteMatchKey{Kind: "DOMAIN-SUFFIX", Value: "example"}, Path: input.Graph.Roots[0].Path},
		{RecordID: "a-second", MatchKey: RouteMatchKey{Kind: "MATCH"}, Path: input.Graph.Roots[1].Path},
	}
	collection, err := BuildFixedRouteOperationCollection(catalog.Source, catalog.IdentitySHA256, input.Network, execution.ValidUntilUnixMS-10, entries)
	if err != nil {
		t.Fatal(err)
	}
	execution.FixedRouteOperations = &collection
	return input, catalog, execution
}

func TestFixedRouteOperationsPreserveOrderAndAtomicIdentity(t *testing.T) {
	input, catalog, execution := fixedOperationFixture(t)
	snapshot, err := BuildRouteCatalogOnlySnapshot(input, catalog, execution)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateRoutePlanSnapshot(input.Graph, input.Policy, input.Network, snapshot); err != nil {
		t.Fatal(err)
	}
	fixed := snapshot.CatalogExecution.FixedRouteOperations
	if fixed.Entries[0].RecordID != "z-first" || fixed.Entries[1].RecordID != "a-second" ||
		RoutePlanSnapshotPlanCount(snapshot) != 3 || snapshot.SourcePlanCount != 3 || RoutePlanSnapshotRefreshDeadline(snapshot) != fixed.ValidUntilUnixMS {
		t.Fatal("fixed instruction precedence, count or lifetime was lost")
	}
	encoded, err := CanonicalRoutePlanSnapshotBytes(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encoded, []byte("fixed_overlay")) || bytes.Contains(encoded, []byte("fixed_path")) {
		t.Fatal("independent fixed operation fabricated an original-rule constraint")
	}
	parsed, err := ParseCanonicalRoutePlanSnapshot(encoded)
	if err != nil || !reflect.DeepEqual(parsed, snapshot) {
		t.Fatalf("canonical round trip: %v", err)
	}
	execution.FixedRouteOperations.Entries[0].RecordID = "caller-mutated"
	parsed.CatalogExecution.FixedRouteOperations.Entries[0].Path.Name = "parsed-mutated"
	if _, err := CanonicalRoutePlanSnapshotBytes(snapshot); err != nil {
		t.Fatalf("caller or parsed mutation aliased installed projection: %v", err)
	}
	reordered := *fixed
	reordered.Entries = []FixedRouteOperation{fixed.Entries[1], fixed.Entries[0]}
	if _, err := CanonicalFixedRouteOperationCollectionBytes(reordered); err == nil {
		t.Fatal("reordered instructions reused original collection capability")
	}
}

func TestFixedRouteOperationsRejectTamperedShapeAndDuplicateIDs(t *testing.T) {
	for _, mutation := range []string{"duplicate", "blank", "control", "oversize", "unknown-rule", "cold", "bad-ip", "wrong-family", "rule-injection", "path-profile", "entry-hash", "collection-hash", "nil", "capacity"} {
		t.Run(mutation, func(t *testing.T) {
			_, _, execution := fixedOperationFixture(t)
			c := *execution.FixedRouteOperations
			switch mutation {
			case "duplicate":
				c.Entries[1].RecordID = c.Entries[0].RecordID
			case "blank":
				c.Entries[0].RecordID = " "
			case "control":
				c.Entries[0].RecordID = "id\x00other"
			case "oversize":
				c.Entries[0].RecordID = strings.Repeat("x", MaxFixedRouteRecordIDBytes+1)
			case "unknown-rule":
				c.Entries[0].MatchKey.Kind = "PROCESS-NAME"
			case "cold":
				c.Entries[0].MatchKey = RouteMatchKey{Kind: RouteMatchKindColdOriginal}
			case "bad-ip":
				c.Entries[0].MatchKey = RouteMatchKey{Kind: "IP-CIDR", Value: "127.0.0.1"}
			case "wrong-family":
				c.Entries[0].MatchKey = RouteMatchKey{Kind: "IP-CIDR6", Value: "192.0.2.0/24"}
			case "rule-injection":
				c.Entries[0].MatchKey.Value = "example,DIRECT"
			case "path-profile":
				c.Entries[0].Path.ProfileID = "another-profile"
			case "entry-hash":
				c.Entries[0].IdentitySHA256 = routeCatalogTestHash("e")
			case "collection-hash":
				c.IdentitySHA256 = routeCatalogTestHash("e")
			case "nil":
				c.Entries = nil
			case "capacity":
				c.Entries = make([]FixedRouteOperation, MaxFixedRouteOperations+1)
			}
			if _, err := CanonicalFixedRouteOperationCollectionBytes(c); err == nil {
				t.Fatalf("invalid %s accepted", mutation)
			}
		})
	}
}

func TestFixedRouteOperationsRejectRehashedForeignSnapshotBindings(t *testing.T) {
	for _, mutation := range []string{"source", "catalog", "network", "android", "dns", "policy", "deadline", "graph", "absent-path"} {
		t.Run(mutation, func(t *testing.T) {
			input, catalog, execution := fixedOperationFixture(t)
			c := execution.FixedRouteOperations
			switch mutation {
			case "source":
				c.Source.NativeEpoch++
			case "catalog":
				c.CatalogIdentitySHA256 = routeCatalogTestHash("e")
			case "network":
				c.Network.Generation++
			case "android":
				c.Network.AndroidNetworkGeneration++
			case "dns":
				c.Network.DNSEpoch++
			case "policy":
				c.Network.PolicySHA256 = routeCatalogTestHash("e")
			case "deadline":
				c.ValidUntilUnixMS = execution.ValidUntilUnixMS + 1
			case "graph":
				c.Entries[0].Path.GraphGeneration++
			case "absent-path":
				c.Entries[0].Path.Type, c.Entries[0].Path.Name = PathTypeNode, "not-native"
			}
			for i := range c.Entries {
				c.Entries[i].IdentitySHA256, _ = FixedRouteOperationIdentitySHA256(c.Entries[i])
			}
			c.IdentitySHA256, _ = FixedRouteOperationCollectionIdentitySHA256(*c)
			if _, err := CanonicalFixedRouteOperationCollectionBytes(*c); err != nil {
				t.Fatal("test mutation has invalid local shape", err)
			}
			if _, err := BuildRouteCatalogOnlySnapshot(input, catalog, execution); err == nil {
				t.Fatalf("rehashed foreign %s accepted", mutation)
			}
		})
	}
}

func TestFixedRouteOperationsRemainIndependentOfAutomaticObservePolicy(t *testing.T) {
	input, catalog, execution := fixedOperationFixture(t)
	input.Policy.EnforcementMode = RouteEnforcementObserve
	input.Network.PolicySHA256, _ = CanonicalPolicySHA256(input.Policy)
	input.LearningScope.Scope.PolicySHA256 = input.Network.PolicySHA256
	ls, err := NewRoutePlanLearningScope(input.LearningScope.Scope, input.LearningScope.Epoch)
	if err != nil {
		t.Fatal(err)
	}
	input.LearningScope = ls
	execution.EnforcementMode, execution.AutomaticRoutingState = RouteEnforcementObserve, AutomaticRoutingMigrationRequired
	execution.Templates = []RouteColdTemplate{}
	c := execution.FixedRouteOperations
	c.Network = input.Network
	c.IdentitySHA256, _ = FixedRouteOperationCollectionIdentitySHA256(*c)
	snapshot, err := BuildRouteCatalogOnlySnapshot(input, catalog, execution)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.CatalogExecution.AutomaticRoutingState.GrantsAutomaticRouting() || RoutePlanSnapshotPlanCount(snapshot) != 2 {
		t.Fatal("fixed control became an automatic grant or was erased by observe policy")
	}
}

func TestFixedRouteOperationsPreserveExistingRecordBoundsWithoutTruncation(t *testing.T) {
	input, catalog, execution := fixedOperationFixture(t)
	entries := make([]FixedRouteOperation, MaxFixedRouteOperations)
	for i := range entries {
		entries[i] = FixedRouteOperation{RecordID: fmt.Sprintf("fixed-%04d", i),
			MatchKey: RouteMatchKey{Kind: "DOMAIN", Value: fmt.Sprintf("fixed-%04d.example", i)}, Path: input.Graph.Roots[0].Path}
	}
	entries[0].RecordID = strings.Repeat("x", MaxFixedRouteRecordIDBytes)
	c, err := BuildFixedRouteOperationCollection(catalog.Source, catalog.IdentitySHA256, input.Network, execution.ValidUntilUnixMS, entries)
	if err != nil {
		t.Fatal(err)
	}
	execution.FixedRouteOperations = &c
	snapshot, err := BuildRouteCatalogOnlySnapshot(input, catalog, execution)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := CanonicalRoutePlanSnapshotBytes(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.CatalogExecution.FixedRouteOperations.Entries) != MaxFixedRouteOperations || snapshot.DroppedPlanCount != 0 ||
		snapshot.SourcePlanCount != uint32(MaxFixedRouteOperations+1) || len(encoded) > MaxRoutePlanSnapshotBytes {
		t.Fatal("legitimate retained fixed records were truncated or exceeded bounded snapshot")
	}
	entries = append(entries, FixedRouteOperation{RecordID: "one-too-many", MatchKey: RouteMatchKey{Kind: "MATCH"}, Path: input.Graph.Roots[0].Path})
	if _, err := BuildFixedRouteOperationCollection(catalog.Source, catalog.IdentitySHA256, input.Network, execution.ValidUntilUnixMS, entries); err == nil {
		t.Fatal("over-capacity collection silently retained only a prefix")
	}
}

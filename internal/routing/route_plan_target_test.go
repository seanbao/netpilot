package routing

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestTargetSnapshotParserRejectsRehashedCrossScopeEntries(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*RoutePlanSnapshot)
	}{
		{"generation", func(s *RoutePlanSnapshot) { s.Entries[0].Plan.Generation++ }},
		{"network", func(s *RoutePlanSnapshot) { s.Entries[0].Plan.NetworkContextID = "other-network" }},
		{"graph", func(s *RoutePlanSnapshot) { s.Entries[0].Plan.GraphSHA256 = fmt.Sprintf("sha256:%064x", 999) }},
		{"default-policy", func(s *RoutePlanSnapshot) { s.DefaultEntry.Plan.PolicySHA256 = fmt.Sprintf("sha256:%064x", 999) }},
		{"duplicate-target", func(s *RoutePlanSnapshot) { s.Entries[1] = cloneRoutePlanSnapshotEntry(s.Entries[0]) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snapshot, err := BuildRoutePlanSnapshot(targetSnapshotFixture(t))
			if err != nil {
				t.Fatal(err)
			}
			tc.mutate(&snapshot)
			snapshot.DefaultEntry.PlanIdentitySHA256, err = routePlanSnapshotEntrySHA256(snapshot.DefaultEntry)
			if err != nil {
				t.Fatal(err)
			}
			for i := range snapshot.Entries {
				snapshot.Entries[i].PlanIdentitySHA256, err = routePlanSnapshotEntrySHA256(snapshot.Entries[i])
				if err != nil {
					t.Fatal(err)
				}
			}
			snapshot.ContentSHA256, err = routePlanSnapshotContentSHA256(snapshot)
			if err != nil {
				t.Fatal(err)
			}
			payload, err := json.Marshal(snapshot)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := ParseCanonicalRoutePlanSnapshot(payload); err == nil {
				t.Fatal("self-consistent hashes admitted entries from a different authority")
			}
		})
	}
}

func targetSnapshotFixture(t *testing.T) RoutePlanSnapshotBuildInput {
	t.Helper()
	graph, policy := rankFixture(t, "balanced", 490)
	network := rankNetwork(t, graph, policy)
	network.DNSEpoch = 17
	graphSHA, err := PathGraphSHA256(graph)
	if err != nil {
		t.Fatal(err)
	}
	learning, err := NewRoutePlanLearningScope(TargetEvidenceScope{
		Profile: graph.ProfileIdentity, ConfigurationRevision: fmt.Sprintf("sha256:%064x", 11),
		PolicySHA256: network.PolicySHA256, PathGraphSHA256: graphSHA,
		NetworkContextID: network.OpaqueID, DNSContextID: RoutePlanDNSContextID(network.OpaqueID, network.DNSEpoch),
	}, 3)
	if err != nil {
		t.Fatal(err)
	}
	input := RoutePlanSnapshotBuildInput{Graph: graph, Policy: policy, Network: network, Generation: 1,
		LearningScope: learning, DefaultEntry: snapshotEntry(t, graph, policy, network, "MATCH", "", 7, 9000)}
	for index, port := range []uint16{443, 8443} {
		entry := snapshotEntry(t, graph, policy, network, "DOMAIN", "alpha.example", 7, 9000)
		entry.Target = &RoutePlanTargetBinding{Identity: TargetIdentity{
			Kind: TargetDomain, Value: "alpha.example", Port: port, Protocol: TargetTCP, Family: TargetFamilyAny,
		}, Epoch: uint64(index + 1)}
		input.Entries = append(input.Entries, entry)
	}
	udp := cloneRoutePlanSnapshotEntry(input.Entries[0])
	udp.Target.Identity.Protocol = TargetUDP
	udp.Target.Epoch = 3
	input.Entries = append(input.Entries, udp)
	return input
}

func TestTargetSnapshotKeepsIndependentPortsAndProtocolsUnderSameActualRule(t *testing.T) {
	input := targetSnapshotFixture(t)
	snapshot, err := BuildRoutePlanSnapshot(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Entries) != 3 || snapshot.SourcePlanCount != 4 {
		t.Fatalf("target entries were lost: %#v", snapshot)
	}
	encoded, err := CanonicalRoutePlanSnapshotBytes(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseCanonicalRoutePlanSnapshot(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateRoutePlanSnapshot(input.Graph, input.Policy, input.Network, parsed); err != nil {
		t.Fatal(err)
	}
	keys := map[string]bool{}
	for _, entry := range parsed.Entries {
		key, err := RoutePlanTargetLookupKey(entry.Constraint.MatchedRuleFingerprint, entry.Target.Identity)
		if err != nil || keys[key] {
			t.Fatalf("target collision: %q %v", key, err)
		}
		keys[key] = true
	}
	input.Entries[0].Target.Identity.Value = "mutated.example"
	input.LearningScope.Epoch++
	if parsed.LearningScope.Epoch != 3 || snapshot.LearningScope.Epoch != 3 {
		t.Fatal("scope retained mutable alias")
	}
	for _, entry := range snapshot.Entries {
		if entry.Target.Identity.Value != "alpha.example" {
			t.Fatal("target retained mutable alias")
		}
	}
}

func TestTargetSnapshotRejectsUnboundStaleAndDuplicateTargets(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*RoutePlanSnapshotBuildInput)
	}{
		{"no scope", func(in *RoutePlanSnapshotBuildInput) { in.LearningScope = nil }},
		{"wrong scope hash", func(in *RoutePlanSnapshotBuildInput) {
			in.LearningScope.IdentitySHA256 = fmt.Sprintf("sha256:%064x", 99)
		}},
		{"wrong scope epoch", func(in *RoutePlanSnapshotBuildInput) { in.LearningScope.Epoch = 0 }},
		{"wrong DNS context", func(in *RoutePlanSnapshotBuildInput) { in.Network.DNSEpoch++ }},
		{"zero target epoch", func(in *RoutePlanSnapshotBuildInput) { in.Entries[0].Target.Epoch = 0 }},
		{"wrong target match", func(in *RoutePlanSnapshotBuildInput) { in.Entries[0].Target.Identity.Value = "other.example" }},
		{"target attached to default", func(in *RoutePlanSnapshotBuildInput) { in.DefaultEntry.Target = in.Entries[0].Target }},
		{"duplicate identity across epochs", func(in *RoutePlanSnapshotBuildInput) {
			e := cloneRoutePlanSnapshotEntry(in.Entries[0])
			e.Target.Epoch++
			in.Entries = append(in.Entries, e)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := targetSnapshotFixture(t)
			tc.mutate(&in)
			if _, err := BuildRoutePlanSnapshot(in); err == nil {
				t.Fatal("invalid target snapshot accepted")
			}
		})
	}
}

func TestTargetSnapshotIdentityIncludesTargetEpochAndConfiguration(t *testing.T) {
	input := targetSnapshotFixture(t)
	first, err := BuildRoutePlanSnapshot(input)
	if err != nil {
		t.Fatal(err)
	}
	input.Entries[0].Target.Epoch += 10
	second, err := BuildRoutePlanSnapshot(input)
	if err != nil {
		t.Fatal(err)
	}
	if first.ContentSHA256 == second.ContentSHA256 {
		t.Fatal("epoch missing from snapshot identity")
	}
	scope := input.LearningScope.Scope
	scope.ConfigurationRevision = fmt.Sprintf("sha256:%064x", 55)
	input.LearningScope, err = NewRoutePlanLearningScope(scope, 3)
	if err != nil {
		t.Fatal(err)
	}
	third, err := BuildRoutePlanSnapshot(input)
	if err != nil {
		t.Fatal(err)
	}
	if second.ContentSHA256 == third.ContentSHA256 {
		t.Fatal("configuration missing from snapshot identity")
	}
}

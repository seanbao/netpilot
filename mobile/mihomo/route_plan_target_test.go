package mihomo

import (
	"fmt"
	"testing"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func targetExecutionSnapshot(t *testing.T) routing.RoutePlanSnapshot {
	t.Helper()
	profile := &model.Profile{ID: "target-profile", ContentSHA256: fmt.Sprintf("sha256:%064x", 1), ProxyGroups: []model.ProxyGroup{{Name: "AUTO"}}}
	graph, err := routing.BuildPathGraph(profile, 7)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := routing.CompileCanonicalPolicy(routing.PolicyCompileInput{Graph: graph, EnforcementMode: routing.RouteEnforcementEnforce, RuntimePolicy: model.RuntimePolicy{ProfileID: profile.ID, Enabled: true, Strategy: "balanced", CandidatePaths: []model.PathRef{{Type: "direct"}, {Type: "proxy_group", Name: "AUTO"}}}})
	if err != nil {
		t.Fatal(err)
	}
	policyHash, err := routing.CanonicalPolicySHA256(policy)
	if err != nil {
		t.Fatal(err)
	}
	graphHash, err := routing.PathGraphSHA256(graph)
	if err != nil {
		t.Fatal(err)
	}
	network := routing.NetworkContext{Generation: 1, DNSEpoch: 5, IPv4Available: true, IPv6Available: true, OpaqueID: "network-target", PolicySHA256: policyHash, ProfileContentSHA256: profile.ContentSHA256, Transport: routing.NetworkTransportWiFi}
	constraint, err := routing.ResolveRuleConstraint(routing.RuleConstraintResolutionInput{Graph: graph, Policy: policy, Evidence: routing.RuleResolutionEvidence{Kind: routing.RuleResolutionProfileFallback, OriginalPath: policy.PreferenceOrder[0], MatchedRuleFingerprint: fmt.Sprintf("sha256:%064x", 7)}})
	if err != nil {
		t.Fatal(err)
	}
	scope, err := routing.BuildCandidateScope(graph, policy, constraint)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := routing.PrepareRankContext(graph, policy)
	if err != nil {
		t.Fatal(err)
	}
	input := routing.RankInput{Flow: routing.FlowContext{MatchKey: routing.RouteMatchKey{Kind: "MATCH"}}, Health: routing.PathHealthSnapshot{ContextID: network.OpaqueID}, Network: network, NowUnixMS: time.Now().UnixMilli(), PlanGeneration: 1, Prepared: prepared}
	plan, err := routing.Rank(input)
	if err != nil {
		t.Fatal(err)
	}
	learning, err := routing.NewRoutePlanLearningScope(routing.TargetEvidenceScope{Profile: graph.ProfileIdentity, ConfigurationRevision: fmt.Sprintf("sha256:%064x", 4), PolicySHA256: policyHash, PathGraphSHA256: graphHash, NetworkContextID: network.OpaqueID, DNSContextID: routing.RoutePlanDNSContextID(network.OpaqueID, network.DNSEpoch)}, 8)
	if err != nil {
		t.Fatal(err)
	}
	build := routing.RoutePlanSnapshotBuildInput{Graph: graph, Policy: policy, Network: network, Generation: 1, LearningScope: learning, DefaultEntry: routing.RoutePlanSnapshotEntry{Constraint: constraint, Scope: scope, Plan: plan}}
	targets := []struct {
		host     string
		port     uint16
		protocol routing.TargetProtocol
		path     int
	}{
		{"alpha.example", 443, routing.TargetTCP, 0}, {"beta.example", 443, routing.TargetTCP, 1}, {"alpha.example", 8443, routing.TargetTCP, 1}, {"alpha.example", 443, routing.TargetUDP, 1},
	}
	for i, target := range targets {
		identity := routing.TargetIdentity{Kind: routing.TargetDomain, Value: target.host, Port: target.port, Protocol: target.protocol, Family: routing.TargetFamilyAny}
		flow := input
		flow.Flow.MatchKey, err = routing.RoutePlanTargetMatchKey(identity)
		if err != nil {
			t.Fatal(err)
		}
		flow.Flow.AllowedPaths = []routing.BoundPathRef{policy.PreferenceOrder[target.path]}
		ranked, err := routing.Rank(flow)
		if err != nil {
			t.Fatal(err)
		}
		build.Entries = append(build.Entries, routing.RoutePlanSnapshotEntry{Target: &routing.RoutePlanTargetBinding{Identity: identity, Epoch: uint64(i + 1)}, Constraint: constraint, Scope: scope, Plan: ranked})
	}
	snapshot, err := routing.BuildRoutePlanSnapshot(build)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func TestTargetExecutionUsesActualRuleTargetPortAndProtocol(t *testing.T) {
	testScopedActualTargetIdentity(t)
}

func TestTargetResolutionRejectsSyntheticFallbackAndUntrustedHost(t *testing.T) {
	base := tunnel.RouteResolution{Host: "alpha.example", DestinationIP: "192.0.2.7", DestinationPort: 443, Network: "tcp", HostSource: "dns", HostConfidence: "conflicted"}
	target, err := routeResolutionTarget(base, time.Now().UnixMilli())
	if err != nil || target.Identity.Kind != routing.TargetIPv4 || target.Identity.Value != "192.0.2.7" {
		t.Fatalf("untrusted host must use real IP: %#v %v", target, err)
	}
	base.DestinationIsFakeIP = true
	base.OriginalDestinationIP = "198.18.0.3"
	if _, err := routeResolutionTarget(base, time.Now().UnixMilli()); err == nil {
		t.Fatal("synthetic address escaped conflicted mapping")
	}
	base.HostConfidence = "current_mapping"
	base.HostSource = "fake_ip"
	base.DNSValidUntilUnixMS = 0
	target, err = routeResolutionTarget(base, time.Now().UnixMilli())
	if err != nil || target.Identity.Kind != routing.TargetDomain {
		t.Fatalf("current fake-IP identity not accepted: %#v %v", target, err)
	}
}

package routing

import (
	"errors"
	"testing"
)

func TestRankSeparatesDestinationFamilyFromProxyTransport(t *testing.T) {
	for _, family := range []string{"ipv4", "ipv6"} {
		t.Run(family, func(t *testing.T) {
			graph, spec := rankFixture(t, "manual_order", 81)
			spec.AdaptiveScope = AdaptiveScopeAllRules
			network := rankNetwork(t, graph, spec)
			network.IPv4Available, network.IPv6Available = family != "ipv4", family != "ipv6"
			input := rankInput(graph, spec, network, unknownRankHealth(network.OpaqueID))
			input.Flow.RequireIPv4, input.Flow.RequireIPv6 = family == "ipv4", family == "ipv6"
			direct := findBoundPath(t, spec.AllowedPaths, PathTypeDirect, "")
			input.ColdOriginalPath = &direct
			input.Flow.MatchKey = RouteMatchKey{Kind: RouteMatchKindColdOriginal}
			plan, err := Rank(input)
			if err != nil {
				t.Fatal(err)
			}
			if plan.ConfidenceBPS != 0 || len(plan.OrderedCandidates) == 0 {
				t.Fatalf("unknown proxy capability was promoted to verified evidence: %#v", plan)
			}
			for _, candidate := range plan.OrderedCandidates {
				if candidate.Type == PathTypeDirect {
					t.Fatal("original preference bypassed unavailable direct address family")
				}
			}
			// An allowed proxy does not widen a DIRECT-only rule constraint.
			input.Flow.AllowedPaths = []BoundPathRef{direct}
			if _, err := Rank(input); !errors.Is(err, ErrNoEligiblePath) {
				t.Fatalf("direct-only constraint escaped through a proxy: %v", err)
			}
			input.Flow.AllowedPaths = nil
			input.Flow.ForbiddenPaths = plan.OrderedCandidates
			if _, err := Rank(input); !errors.Is(err, ErrNoEligiblePath) {
				t.Fatalf("forbidden proxies escaped family filtering: %v", err)
			}
			input.Flow.ForbiddenPaths = nil
			input.Network.IPv4Available, input.Network.IPv6Available = false, false
			if _, err := Rank(input); !errors.Is(err, ErrNoEligiblePath) {
				t.Fatalf("no physical transport should produce no plan: %v", err)
			}
			input.Network.IPv4Available, input.Network.IPv6Available = true, true
			plan, err = Rank(input)
			if err != nil || plan.Primary != direct {
				t.Fatalf("available direct original preference was lost: plan=%#v err=%v", plan, err)
			}
		})
	}
}

package tunnel

import (
	"strings"
	"testing"

	C "github.com/metacubex/mihomo/constant"
)

type observedRouteProxy struct {
	C.Proxy
	name string
}

func (p observedRouteProxy) Name() string { return p.name }

func TestObservedRouteDecisionUsesTheReturnedActor(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	actor := &routeScopedProxy{
		Proxy:          observedRouteProxy{name: "Gateway"},
		execution:      &RouteScopedExecution{candidateRoot: observedRouteProxy{name: "DIRECT"}, facts: RouteScopedPermitFacts{RecordSHA256: digest}},
		selectionFacts: RouteScopedTCPSelectionFacts{RankBasis: "target_transfer_preferred"},
		attemptLane:    "rank_selected",
	}
	metadata := C.Metadata{
		RouteResolutionMode: Rule.String(), RouteResolutionKind: string(RouteResolutionProfileFallback),
		RouteOriginalAdapter: "Gateway",
	}
	recordObservedRouteSource(&metadata, C.Chain{"DIRECT"}, actor, false)
	if metadata.RouteChangeReason != "transfer_comparison" || metadata.RouteGrantSHA256 != digest {
		t.Fatalf("decision did not use the returned permission and rank reason: %#v", metadata)
	}
	recordObservedRouteSource(&metadata, C.Chain{"DIRECT"}, actor, true)
	if metadata.RouteChangeReason != "fallback" || metadata.RouteGrantSHA256 != digest {
		t.Fatalf("fallback presented the ranking reason: %#v", metadata)
	}
	recordObservedRouteSource(&metadata, C.Chain{"Gateway"}, nil, false)
	if metadata.RouteSource != "yaml" || metadata.RouteChangeReason != "" || metadata.RouteGrantSHA256 != "" {
		t.Fatalf("the original route retained change evidence: %#v", metadata)
	}
}

func TestObservedRouteSourceDescribesReturnedConnections(t *testing.T) {
	original := C.Metadata{
		RouteResolutionMode:  Rule.String(),
		RouteResolutionKind:  string(RouteResolutionProfileFallback),
		RouteOriginalAdapter: "Gateway",
		RouteMatchedAdapter:  "node-a",
	}
	plan := original
	plan.RoutePlanGeneration = 4
	plan.RoutePlanApplied = true
	plan.RoutePlanRecommendedAdapter = "DIRECT"
	conflicting := plan
	conflicting.RoutePlanWinnerAdapter = "DIRECT"
	reverted := plan
	reverted.RoutePlanWinnerAdapter = "Gateway"
	unknownLeaf := original
	unknownLeaf.RouteMatchedAdapter = ""

	for _, test := range []struct {
		name     string
		metadata C.Metadata
		chain    C.Chain
		scoped   string
		want     string
	}{
		{"original group", original, C.Chain{"node-a", "Gateway"}, "", "yaml"},
		{"observed plan exit", plan, C.Chain{"DIRECT"}, "", "netpilot"},
		{"fallback returned to original", reverted, C.Chain{"node-a", "Gateway"}, "", "yaml"},
		{"missing chain", plan, nil, "", ""},
		{"winner disagrees with chain", conflicting, C.Chain{"node-a", "Gateway"}, "", ""},
		{"no executed plan", original, C.Chain{"DIRECT"}, "", ""},
		{"scoped direct", original, C.Chain{"DIRECT"}, "DIRECT", "netpilot"},
		{"scoped alternate leaf", original, C.Chain{"node-b", "Gateway"}, "Gateway", "netpilot"},
		{"scoped unchanged leaf", original, C.Chain{"node-a", "Gateway"}, "Gateway", "yaml"},
		{"scoped unknown original leaf", unknownLeaf, C.Chain{"node-b", "Gateway"}, "Gateway", ""},
		{"scoped actor disagrees with chain", original, C.Chain{"node-a", "Gateway"}, "DIRECT", ""},
		{"legacy metadata", C.Metadata{}, C.Chain{"DIRECT"}, "", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			var actor *routeScopedProxy
			if test.scoped != "" {
				actor = &routeScopedProxy{Proxy: observedRouteProxy{name: test.metadata.RouteOriginalAdapter},
					execution: &RouteScopedExecution{candidateRoot: observedRouteProxy{name: test.scoped}}}
			}
			recordObservedRouteSource(&test.metadata, test.chain, actor, false)
			if got := test.metadata.RouteSource; got != test.want {
				t.Fatalf("route source = %q, want %q", got, test.want)
			}
		})
	}
}

func TestObservedRouteTLSFallbackRequiresSequentialBackupWinner(t *testing.T) {
	for _, test := range []struct {
		name, winner, actor string
		hedged              bool
		wantReason          string
	}{
		{"sequential backup", "backup", "backup", false, "fallback"},
		{"overlapping backup", "backup", "backup", true, ""},
		{"primary selected", "first", "first", false, ""},
		{"different actor", "backup", "first", false, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			actor := &routeScopedProxy{
				execution:    &RouteScopedExecution{candidateRoot: observedRouteProxy{name: "DIRECT"}, candidateIdentity: test.actor},
				helloReceipt: &RouteScopedTLSHelloReceipt{ids: [2]string{"first", "backup"}, winner: test.winner, hedged: test.hedged},
			}
			metadata := C.Metadata{RouteResolutionMode: Rule.String(), RouteResolutionKind: string(RouteResolutionConcreteRule), RouteOriginalAdapter: "Gateway"}
			recordObservedRouteSource(&metadata, C.Chain{"DIRECT"}, actor, false)
			if metadata.RouteSource != "netpilot" || metadata.RouteChangeReason != test.wantReason {
				t.Fatalf("route source %q, reason %q, want netpilot and %q", metadata.RouteSource, metadata.RouteChangeReason, test.wantReason)
			}
		})
	}
}

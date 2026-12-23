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

func TestNonOverlappingHelloReviewRequiresSameSelectionAndAttempt(t *testing.T) {
	a := &routeScopedProxy{network: C.TCP, execution: &RouteScopedExecution{candidateIdentity: "d", candidateRoot: observedRouteProxy{name: "DIRECT"}},
		selectionFacts: RouteScopedTCPSelectionFacts{RankSelectedCandidateIdentity: "d", RankBasis: "highest_weighted_score"},
		candidateFacts: []RouteScopedCandidateFact{{Identity: "p", Direction: "proxy", Original: true}, {Identity: "d", Direction: "direct"}},
		helloReceipt:   &RouteScopedTLSHelloReceipt{winner: "d", ids: [2]string{"d", "p"}, attemptID: "native-scoped-tcp-v1:7", helloWait: 5_000_000}}
	a.attemptID.Store(7)
	m := C.Metadata{RouteResolutionMode: Rule.String(), RouteResolutionKind: string(RouteResolutionProfileFallback), RouteOriginalAdapter: "Gateway", RouteMatchedAdapter: "A"}
	check := func(want string) {
		t.Helper()
		recordObservedRouteSource(&m, C.Chain{"DIRECT"}, a, false)
		if m.RouteSelectionBasis != want || m.RouteDirectRaced || m.RouteServerHelloUS != 0 || m.RouteDirectCandidate != (want != "") {
			t.Fatalf("serial decision basis=%q want=%q candidate=%v raced=%v time=%d", m.RouteSelectionBasis, want, m.RouteDirectCandidate, m.RouteDirectRaced, m.RouteServerHelloUS)
		}
	}
	check("ranked")
	for reason, want := range map[string]string{
		"previous_plan_hysteresis":     "stable",
		"transfer_baseline_collecting": "collecting",
		"transfer_trial_ended":         "trial_ended",
		"transfer_baseline_retained":   "transfer_retained",
	} {
		a.selectionFacts.RankBasis = reason
		check(want)
	}
	a.selectionFacts.RankBasis = "highest_weighted_score"
	a.helloReceipt.attemptID = "native-scoped-tcp-v1:8"
	check("")
	a.helloReceipt.attemptID = "native-scoped-tcp-v1:7"
	a.helloReceipt.ids = [2]string{"p", "d"}
	a.selectionFacts.RankSelectedCandidateIdentity = "p"
	check("fallback")
	a.helloReceipt.ids[0] = "unbound"
	check("")
}

type eligibleReviewTicket struct {
	count  int
	direct bool
	family uint8
}

func (*eligibleReviewTicket) Current() bool { return true }
func (t *eligibleReviewTicket) RouteSelectionEligibility() (int, bool, uint8) {
	return t.count, t.direct, t.family
}

func TestObservedRouteCountsOnlyEligibleActors(t *testing.T) {
	for _, network := range []C.NetWork{C.TCP, C.UDP} {
		m := C.Metadata{RouteResolutionMode: Rule.String(), RouteResolutionKind: string(RouteResolutionProfileFallback), RouteOriginalAdapter: "Gateway", RouteMatchedAdapter: "A"}
		a := &routeScopedProxy{network: network, execution: &RouteScopedExecution{candidateIdentity: "p", candidateRoot: observedRouteProxy{name: "Gateway"}},
			selectionTicket: &eligibleReviewTicket{2, false, 6},
			attemptLane:     "rank_selected", selectionFacts: RouteScopedTCPSelectionFacts{RankBasis: "highest_weighted_score"},
			candidateFacts: []RouteScopedCandidateFact{{Identity: "p", Direction: "proxy", Original: true}, {Identity: "sibling", Direction: "proxy"}, {Identity: "d", Direction: "direct"}}}
		recordObservedRouteSource(&m, C.Chain{"A", "Gateway"}, a, false)
		if m.RouteCandidateCount != 2 || m.RouteDirectCandidate || m.RouteDirectMissingIPVersion != 6 || len(a.candidateFacts) != 3 {
			t.Fatalf("incorrect network filter or modified authority: %+v", m)
		}
		a.selectionTicket = &eligibleReviewTicket{3, true, 0}
		recordObservedRouteSource(&m, C.Chain{"A", "Gateway"}, a, false)
		if m.RouteCandidateCount != 3 || !m.RouteDirectCandidate || m.RouteDirectMissingIPVersion != 0 {
			t.Fatal("stale address family")
		}
		a.selectionTicket = &eligibleReviewTicket{4, true, 0}
		recordObservedRouteSource(&m, C.Chain{"A", "Gateway"}, a, false)
		if m.RouteCandidateCount != 0 || m.RouteDirectCandidate || m.RouteDirectMissingIPVersion != 0 {
			t.Fatal("malformed window reported")
		}
	}
}

func TestOriginalProxyWinnerRetainsOnlyBoundComparisonEvidence(t *testing.T) {
	m := C.Metadata{RouteResolutionMode: Rule.String(), RouteResolutionKind: string(RouteResolutionProfileFallback),
		RouteOriginalAdapter: "Gateway", RouteMatchedAdapter: "A"}
	a := &routeScopedProxy{network: C.TCP, execution: &RouteScopedExecution{candidateIdentity: "p", candidateRoot: observedRouteProxy{name: "Gateway"}},
		attemptLane: "rank_selected", selectionFacts: RouteScopedTCPSelectionFacts{RankBasis: "original_rule_preferred"},
		candidateFacts: []RouteScopedCandidateFact{
			{Identity: "p", Direction: "proxy", Original: true},
			{Identity: "sibling", Direction: "proxy"},
			{Identity: "d", Direction: "direct"},
		}}
	a.attemptID.Store(77)
	bind := func() { recordObservedRouteSource(&m, C.Chain{"A", "Gateway"}, a, false) }
	bind()
	if m.RouteSource != "yaml" || m.RouteSelectionBasis != "original" || !m.RouteDirectCandidate || m.RouteDirectRaced || m.RouteCandidateCount != 3 {
		t.Fatalf("candidate scope != actual race: %+v", m)
	}
	a.helloReceipt = &RouteScopedTLSHelloReceipt{winner: "p", ids: [2]string{"p", "d"}, hedged: true, attemptID: "native-scoped-tcp-v1:77", helloWait: 12_300_000}
	bind()
	if m.RouteSource != "yaml" || m.RouteGrantSHA256 != "" || m.RouteSelectionBasis != "tls_race" || !m.RouteDirectRaced || m.RouteServerHelloUS != 12300 {
		t.Fatalf("lost original winner evidence: %+v", m)
	}
	a.helloReceipt.ids[1] = "sibling"
	bind()
	if m.RouteDirectRaced || !m.RouteDirectCandidate || m.RouteSelectionBasis != "tls_race" {
		t.Fatal("direct qualified but did not race")
	}
	a.helloReceipt.attemptID = "native-scoped-tcp-v1:78"
	bind()
	if m.RouteSelectionBasis != "" || m.RouteCandidateCount > 0 || m.RouteDirectCandidate || m.RouteServerHelloUS != 0 {
		t.Fatal("receipt from another attempt")
	}
	a.helloReceipt = nil
	a.candidateFacts = a.candidateFacts[:2]
	bind()
	if m.RouteDirectCandidate || m.RouteDirectRaced || m.RouteCandidateCount != 2 {
		t.Fatal("invented direct option")
	}
	recordObservedRouteSource(&m, C.Chain{"A", "Gateway"}, nil, false)
	if m.RouteSelectionBasis != "" || m.RouteCandidateCount != 0 {
		t.Fatal("stale selection metadata")
	}
}

type observedReviewTicket struct{ eligibleReviewTicket }

func (*observedReviewTicket) RouteSelectionReview(winner string) (string, uint32) {
	if winner == "p" {
		return "history", 580
	}
	return "", 0
}

func TestObservedRouteReviewIsBoundToWinnerAndClearedOnFallback(t *testing.T) {
	m := C.Metadata{RouteResolutionMode: Rule.String(), RouteResolutionKind: string(RouteResolutionProfileFallback), RouteOriginalAdapter: "Gateway", RouteMatchedAdapter: "A"}
	a := &routeScopedProxy{network: C.TCP, execution: &RouteScopedExecution{candidateIdentity: "p", candidateRoot: observedRouteProxy{name: "Gateway"}},
		selectionTicket: &observedReviewTicket{eligibleReviewTicket{2, true, 0}}, attemptLane: "rank_selected",
		selectionFacts: RouteScopedTCPSelectionFacts{RankBasis: "interaction_history_preferred"},
		candidateFacts: []RouteScopedCandidateFact{{Identity: "p", Direction: "proxy", Original: true}, {Identity: "d", Direction: "direct"}}}
	recordObservedRouteSource(&m, C.Chain{"A", "Gateway"}, a, false)
	if m.RouteSelectionDetail != "history" || m.RoutePriorDeliveryGapMS != 580 || m.RouteSelectionBasis != "ranked" {
		t.Fatal("missed the returned primary", m.RouteSelectionDetail, m.RouteSelectionBasis)
	}
	recordObservedRouteSource(&m, C.Chain{"A", "Gateway"}, a, true)
	if m.RouteSelectionDetail != "" || m.RoutePriorDeliveryGapMS != 0 {
		t.Fatal("stale winner survived fallback")
	}
	a.execution.candidateIdentity = "d"
	recordObservedRouteSource(&m, C.Chain{"DIRECT"}, a, false)
	if m.RouteSelectionDetail != "" || m.RoutePriorDeliveryGapMS != 0 {
		t.Fatal("unbound actor")
	}
}

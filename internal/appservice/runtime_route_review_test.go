package appservice

import (
	"testing"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func TestRouteReviewUsesEligibleWindowNotDialLimit(t *testing.T) {
	for _, tt := range []struct {
		family                  routing.TargetAddressFamily
		v4, v6, offered, ranked bool
		expected                uint8
	}{
		{routing.TargetFamilyIPv6, true, false, true, false, 6},
		{routing.TargetFamilyIPv4, false, true, true, false, 4},
		{routing.TargetFamilyIPv4, true, false, true, false, 0},  // excluded by another filter
		{routing.TargetFamilyIPv6, true, false, false, false, 0}, // no direct permission
		{routing.TargetFamilyAny, true, false, true, false, 0},
		{routing.TargetFamilyIPv6, true, true, true, true, 0},
	} {
		p := &runtimeScopedSelectionTicket{learner: &runtimeEnhancementTargetLearner{network: routing.NetworkContext{IPv4Available: tt.v4, IPv6Available: tt.v6}}}
		p.key.Target.Family = tt.family
		if tt.offered {
			p.facts.Query.Candidates = []routing.ScopedNativeRankCandidate{{Direction: "direct"}}
		}
		plan := &p.ranked.Plan
		plan.OrderedCandidates = make([]routing.BoundPathRef, 5)
		if tt.ranked {
			plan.OrderedCandidates[4].Type = routing.PathTypeDirect
		}
		plan.EligibleCandidateCount = 5
		ticket := &RuntimeEnhancementTargetSelectionTicket{private: p}
		if count, direct, family := ticket.RouteSelectionEligibility(); count != 5 || direct != tt.ranked || family != tt.expected {
			t.Fatalf("review %v got %v %v %v", tt, count, direct, family)
		}
	}
}

func TestRouteReviewDoesNotInventNetworkReason(t *testing.T) {
	for _, tt := range []struct {
		family uint32
		direct bool
		want   uint32
	}{
		{6, false, 6}, {4, false, 4}, {7, false, 0}, {4, true, 0}, {0, false, 0},
	} {
		o := model.RuntimeObservation{Network: "udp", RouteOriginalAdapter: "P", RouteSelectionBasis: "ranked", RouteCandidateCount: 5, RouteDirectCandidate: tt.direct, RouteDirectMissingIPVersion: tt.family}
		normalizeRouteReview(&o)
		if o.RouteDirectMissingIPVersion != tt.want || o.RouteCandidateCount != 5 {
			t.Fatalf("bad exclusion detail %#v", o)
		}
		o.RouteSelectionBasis = ""
		normalizeRouteReview(&o)
		if o.RouteDirectMissingIPVersion != 0 {
			t.Fatal("removed review kept an orphan explanation")
		}
	}
}

func TestRouteReviewKeepsOnlySerialTCPSkipCodes(t *testing.T) {
	valid := model.RuntimeObservation{Network: "tcp", RouteOriginalAdapter: "proxy", RouteSelectionBasis: "original", RouteCandidateCount: 3, RouteDirectCandidate: true, RouteTLSRaceSkip: "non_tls"}
	normalizeRouteReview(&valid)
	if valid.RouteTLSRaceSkip != "non_tls" {
		t.Fatal("lost observed reason")
	}
	for _, change := range []func(*model.RuntimeObservation){
		func(o *model.RuntimeObservation) { o.Network = "udp" },
		func(o *model.RuntimeObservation) { o.RouteSelectionBasis = "tls_race" },
		func(o *model.RuntimeObservation) { o.RouteCandidateCount = 0 },
		func(o *model.RuntimeObservation) { o.RouteTLSRaceSkip = "payload" },
	} {
		v := valid
		change(&v)
		normalizeRouteReview(&v)
		if v.RouteTLSRaceSkip != "" {
			t.Fatal("inconsistent or unbounded reason", v.RouteTLSRaceSkip)
		}
	}
}

func TestRouteReviewRequiresCoherentBoundedFacts(t *testing.T) {
	valid := model.RuntimeObservation{Network: "tcp", RouteOriginalAdapter: "proxy", RouteSelectionBasis: "tls_race", RouteCandidateCount: 3, RouteDirectCandidate: true, RouteDirectRaced: true, RouteServerHelloUS: 8500}
	x := valid
	normalizeRouteReview(&x)
	if x.RouteSelectionBasis != "tls_race" || x.RouteServerHelloUS != 8500 || !x.RouteDirectRaced {
		t.Fatal("lost original winner")
	}
	for _, basis := range []string{"collecting", "trial_ended", "transfer_retained"} {
		x := valid
		x.RouteSelectionBasis = basis
		normalizeRouteReview(&x)
		if x.RouteSelectionBasis != "" {
			t.Fatalf("%s cannot imply a concurrent winner", basis)
		}
		x = valid
		x.RouteSelectionBasis, x.RouteDirectRaced, x.RouteServerHelloUS = basis, false, 0
		normalizeRouteReview(&x)
		if x.RouteSelectionBasis != basis || !x.RouteDirectCandidate {
			t.Fatalf("lost non-race assessment %q", basis)
		}
	}
	for _, invalid := range []func(*model.RuntimeObservation){
		func(o *model.RuntimeObservation) { o.RouteSelectionBasis = "ranked" },
		func(o *model.RuntimeObservation) { o.Network = "udp" },
		func(o *model.RuntimeObservation) { o.RouteOriginalAdapter = "" },
		func(o *model.RuntimeObservation) { o.RouteServerHelloUS = 120_000_001 },
		func(o *model.RuntimeObservation) { o.RouteCandidateCount = 9 },
		func(o *model.RuntimeObservation) { o.RouteCandidateCount = 1 },
		func(o *model.RuntimeObservation) { o.RouteDirectCandidate = false },
		func(o *model.RuntimeObservation) { o.RouteSelectionBasis = "unreviewed" },
	} {
		x := valid
		invalid(&x)
		normalizeRouteReview(&x)
		if x.RouteSelectionBasis != "" || x.RouteServerHelloUS != 0 || x.RouteCandidateCount != 0 || x.RouteDirectCandidate || x.RouteDirectRaced {
			t.Error("partial comparison survived invalid evidence")
		}
	}
}

func TestTerminalOutsideLearningWindowIsNotAnAcknowledgement(t *testing.T) {
	flow := &RuntimeEnhancementTargetFlow{private: &runtimeScopedTransferFlow{positiveUntil: 50000}}
	if flow.ClosedOutsideLearningWindow(0) || flow.ClosedOutsideLearningWindow(49999) || !flow.ClosedOutsideLearningWindow(50000) || flow.TerminalSettled() {
		t.Fatal("non-trial horizon")
	}
	flow.private.trial = &RuntimeEnhancementTransferTrial{private: &runtimeScopedTransferTrial{metadata: RuntimeEnhancementTransferTrialMetadata{ValidUntilUnixMS: 60000}}}
	if flow.ClosedOutsideLearningWindow(50000) || flow.ClosedOutsideLearningWindow(59999) || !flow.ClosedOutsideLearningWindow(60000) || flow.TerminalSettled() {
		t.Fatal("do not discard original trial settlement")
	}
	if (*RuntimeEnhancementTargetFlow)(nil).ClosedOutsideLearningWindow(60000) {
		t.Fatal("a missing handle is not a clock proof")
	}
}

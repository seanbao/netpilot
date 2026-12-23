package appservice

import (
	"testing"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func TestSelectionReviewRequiresTheActualMember(t *testing.T) {
	in := routing.ScopedNativeRankInput{ProfileFallbackProtocol: routing.TargetTCP}
	p := &runtimeScopedSelectionTicket{
		interaction: &interactionRow{slowLower: 901, fastUpper: 108},
		ranked:      routing.ScopedNativeRankResult{OrderedCandidateIdentities: []string{"one", "two"}},
	}
	p.ranked.Plan.ReasonCode = routing.RoutePlanReasonInteractionHistory
	ticket := &RuntimeEnhancementTargetSelectionTicket{private: p}
	p.review = p.describeSelection(in, selectionMeasurement{})
	p.interaction.slowLower = 5
	if detail, gap := ticket.RouteSelectionReview("one"); detail != "history" || gap != 793 {
		t.Fatalf("late read changed the decision %q %d", detail, gap)
	}
	for _, id := range []string{"two", "", "other"} {
		if d, g := ticket.RouteSelectionReview(id); d != "" || g != 0 {
			t.Fatalf("history attached to %q", id)
		}
	}
	p.revisit = true
	if got := p.describeSelection(in, selectionMeasurement{}); got.detail != "recent" || got.gapMS != 0 {
		t.Fatal("invented a positive margin", got)
	}
	p.ranked.Plan.ReasonCode = routing.RoutePlanReasonShortExploration
	p.openingTrial = true
	if got := p.describeSelection(in, selectionMeasurement{}); got.detail != "opening" || got.gapMS != 0 {
		t.Fatal(got)
	}
	p.ranked.OrderedCandidateIdentities = []string{"one"}
	if d, g := ticket.RouteSelectionReview("one"); d != "" || g != 0 {
		t.Fatal("single candidate is not a comparison")
	}
	var no *RuntimeEnhancementTargetSelectionTicket
	if d, g := no.RouteSelectionReview("one"); d != "" || g != 0 {
		t.Fatal("no ticket")
	}
}

func TestObservationRejectsUnboundReviewContext(t *testing.T) {
	for _, c := range []struct {
		net, basis, detail string
		n, gap             uint32
		want               string
		ms                 uint32
	}{
		{"TCP", "ranked", "history", 3, 149, "history", 149},
		{"tcp", "ranked", "short_pair", 3, 187, "short_pair", 187},
		{"tcp", "stable", "cost_guard", 2, 901, "cost_guard", 0},
		{"tcp", "original", "batch_wait", 2, 777, "batch_wait", 0},
		{"tcp", "fallback", "batch_wait", 2, 0, "", 0},
		{"udp", "original", "batch_wait", 2, 0, "", 0},
		{"tcp", "ranked", "segments", 2, 0, "segments", 0},
		{"tcp", "stable", "interactive", 2, 0, "interactive", 0},
		{"tcp", "original", "history_paused", 3, 0, "history_paused", 0},
		{"tcp", "exploration", "short_pair", 3, 90, "", 0},
		{"udp", "ranked", "short_pair", 3, 90, "", 0},
		{"TCP", "ranked", "recent", 3, 35001, "recent", 0},
		{"tcp", "exploration", "early_review", 2, 897, "early_review", 0},
		{"tcp", "exploration", "service", 2, 0, "service", 0},
		{"tcp", "original", "cold", 2, 920, "cold", 0},
		{"tcp", "ranked", "history", 1, 108, "", 0},
		{"tcp", "fallback", "recent", 2, 101, "", 0},
		{"tcp", "ranked", "other:untrusted", 2, 201, "", 0},
		{"udp", "ranked", "recent", 2, 224, "", 0},
		{"UDP", "original", "datagram", 2, 0, "datagram", 0},
		{"udp", "exploration", "quic_recovery", 2, 300, "quic_recovery", 0},
		{"udp", "ranked", "quic_comparison", 3, 0, "quic_comparison", 0},
		{"udp", "original", "window", 2, 0, "window", 0},
		{"udp", "ranked", "cooldown", 2, 800, "cooldown", 0},
		{"tcp", "tls_race", "history", 3, 413, "", 0},
		{"tcp", "ranked", "quic_comparison", 2, 0, "", 0},
		{"tcp", "ranked", "service", 2, 100, "", 0},
		{"tcp", "ranked", "", 3, 890, "", 0},
	} {
		row := model.RuntimeObservation{RouteOriginalAdapter: "group", Network: c.net, RouteSelectionBasis: c.basis, RouteSelectionDetail: c.detail, RouteCandidateCount: c.n, RoutePriorDeliveryGapMS: c.gap}
		normalizeRouteReview(&row)
		if row.RouteSelectionDetail != c.want || row.RoutePriorDeliveryGapMS != c.ms || row.RouteSelectionBasis != c.basis {
			t.Errorf("got %q %d %q for %+v", row.RouteSelectionDetail, row.RoutePriorDeliveryGapMS, row.RouteSelectionBasis, c)
		}
	}
}

func TestSelectionReviewDoesNotReviveOrSpendAnOffer(t *testing.T) {
	o := &runtimeShortExplorationOffer{issued: 1000, until: 10000}
	e := runtimeEnhancementTargetLearningEntry{shortOffer: o}
	if e.reviewAt(500, 11000) != "" || e.reviewAt(1100, 9000) != "" || e.reviewAt(9990, 10000) != "window" || o.claimedAt.Load() != 0 {
		t.Fatal("bad claim timing")
	}
	o.claimedAt.Store(1400)
	if e.reviewAt(1410, 2500) != "waiting" || e.reviewAt(10000, 11000) != "" || o.claimedAt.Load() != 1400 {
		t.Fatal("stale or mutated wait")
	}
	o.claimedAt.Store(-1)
	if e.reviewAt(2000, 11000) != "" {
		t.Fatal("cancelled offer is not pending")
	}
}

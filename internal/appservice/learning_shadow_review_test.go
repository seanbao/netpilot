package appservice

import (
	"fmt"
	"testing"
)

func openingReviewFixture(t *testing.T) *siblingFixture {
	t.Helper()
	f := newSiblingFixture(t, false)
	f.rank(t)
	s := f.ticket.private
	c := s.facts.Query.Candidates
	if len(c) != 3 || s.ranked.OrderedCandidateIdentities[0] != c[0].Identity {
		t.Fatal("need one ranked candidate and two alternatives")
	}
	s.shadow = c[2].Identity
	return f
}

func openingReviewResults() (shadow, rank, other int64) {
	return shadowCounts.reviewShadow.Load(), shadowCounts.reviewRank.Load(), shadowCounts.reviewOther.Load()
}

func TestOpeningShadowReviewDisagreement(t *testing.T) {
	for _, matched := range []bool{false, true} {
		t.Run(fmt.Sprintf("carrier-match-%t", matched), func(t *testing.T) {
			f := openingReviewFixture(t)
			s := f.ticket.private
			closed := s.issued + 200
			c := s.facts.Query.Candidates
			flow := &RuntimeEnhancementTargetFlow{private: &runtimeScopedTransferFlow{key: s.key, lease: s.lease}}
			facts := RuntimeEnhancementTargetOutcome{Kind: "transport_progress", Flow: flow, CandidateIdentity: c[0].Identity,
				StartedAtUnixMS: s.issued, ObservedAtUnixMS: closed}
			var wantMatch int64
			if matched {
				facts.CandidateIdentity, wantMatch = s.shadow, 1
			}
			w := &responseStartTestWitness{ticket: f.ticket, enhancementLearningTestWitness: &enhancementLearningTestWitness{
				current: true, lease: s.lease, facts: facts}}
			a := scopedAdmission{w: w, lease: s.lease, flow: flow}
			queued, observed, same := shadowCounts.reviewQueued.Load(), shadowCounts.disagreeClosed.Load(), shadowCounts.disagreeMatched.Load()
			observeShadowOutcome(a)
			if len(s.learner.shadowReviews) != 0 || shadowCounts.disagreeClosed.Load() != observed {
				t.Fatal("a progress receipt opened a review")
			}
			w.facts.Kind = "transport_closed"
			observeShadowOutcome(a)
			observeShadowOutcome(a)
			if shadowCounts.disagreeClosed.Load()-observed != 1 || shadowCounts.disagreeMatched.Load()-same != wantMatch {
				t.Fatal("carrier outcome was omitted, misclassified or counted twice")
			}
			// Another disagreement cannot renew the window. Older close receipts
			// can arrive later and must not evict the first admitted disagreement.
			s.queueShadowReview(closed + 1)
			s.queueShadowReview(closed - 1)
			want := shadowReview{closed: closed, shadow: c[2].SemanticSHA256, ranked: c[0].SemanticSHA256}
			if len(s.learner.shadowReviews) != 1 || s.learner.shadowReviews[f.keys.key] != want || shadowCounts.reviewQueued.Load()-queued != 1 {
				t.Fatal("a duplicate or delayed close displaced the pending review")
			}
		})
	}
}

func TestOpeningShadowReviewIndependentPair(t *testing.T) {
	for _, test := range []struct {
		name                    string
		winner, other           int
		shadow, rank, different int64
	}{
		{"shadow", 2, 0, 1, 0, 0},
		{"rank", 0, 2, 0, 1, 0},
		{"other-path", 2, 1, 0, 0, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := openingReviewFixture(t)
			s, id := f.ticket.private, f.keys.key
			p, closed := s.learner, s.issued+100
			live := p.cache.view.Load()
			c := s.facts.Query.Candidates
			shadow, rank, other := openingReviewResults()
			s.queueShadowReview(closed)
			// A sealed two-sided comparison starts strictly after the close.
			pair := testInteractionRow(1, closed+1001)
			pair.interactionKeys = f.keys
			pair.winner, pair.other = c[test.winner].SemanticSHA256, c[test.other].SemanticSHA256
			if !pair.valid() || pair.first != closed+1 {
				t.Fatal("invalid comparison fixture")
			}
			overlap, edge, wrong, weak := pair, pair, pair, pair
			overlap.first, edge.first = closed-1, closed
			overlap.expires, edge.expires = overlap.first+interactionLifetimeMS, edge.first+interactionLifetimeMS
			wrong.key = speedPriorHash("another target")
			weak.slowLower = weak.fastUpper + 1
			p.reviewOpening(id, &pair, s.key, live, pair.observed-1)
			for _, invalid := range []*interactionRow{nil, &overlap, &edge, &wrong, &weak} {
				p.reviewOpening(id, invalid, s.key, live, pair.observed)
			}
			if _, ok := p.shadowReviews[id]; !ok {
				t.Fatal("missing, overlapping, unrelated or weak evidence consumed the review")
			}
			p.reviewOpening(id, &pair, s.key, live, pair.observed)
			p.reviewOpening(id, &pair, s.key, live, pair.observed)
			a, b, d := openingReviewResults()
			if len(p.shadowReviews) != 0 || a-shadow != test.shadow || b-rank != test.rank || d-other != test.different {
				t.Fatalf("unexpected review deltas shadow=%d rank=%d other=%d", a-shadow, b-rank, d-other)
			}
		})
	}
}

func TestOpeningShadowReviewInvalidation(t *testing.T) {
	f := openingReviewFixture(t)
	s := f.ticket.private
	p, closed := s.learner, s.issued+200
	pair := testInteractionRow(1, closed+1001)
	pair.interactionKeys = f.keys
	c := s.facts.Query.Candidates
	pair.winner, pair.other = c[2].SemanticSHA256, c[0].SemanticSHA256
	shadow, rank, other := openingReviewResults()
	clear := runtimeEnhancementTargetClearBarrier{ProfileID: s.key.Scope.ProfileID, Target: s.key.Target, ClearedAtUnixMS: closed}
	for _, test := range []struct {
		name string
		now  int64
		view runtimeEnhancementTargetLearningView
	}{
		{"target-cleared", pair.observed, runtimeEnhancementTargetLearningView{barriers: []runtimeEnhancementTargetClearBarrier{clear}}},
		{"discarded", pair.observed, runtimeEnhancementTargetLearningView{discardThrough: closed}},
		{"expired", closed + interactionLifetimeMS, runtimeEnhancementTargetLearningView{}},
		{"clock-rollback", closed - 1, runtimeEnhancementTargetLearningView{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			s.queueShadowReview(closed)
			if len(p.shadowReviews) != 1 {
				t.Fatal("no pending review")
			}
			p.reviewOpening(f.keys.key, &pair, s.key, &test.view, test.now)
			a, b, d := openingReviewResults()
			if len(p.shadowReviews) != 0 || a != shadow || b != rank || d != other {
				t.Fatal("invalidated disagreement survived or produced a verdict")
			}
		})
	}
}

func TestOpeningShadowReviewRequiresStrictProof(t *testing.T) {
	f := openingReviewFixture(t)
	s := f.ticket.private
	n := &s.key.Scope.Network
	n.AndroidNetworkGeneration, n.Generation, n.StableUnderlaySHA256 = 1, 1, ""
	old := currentLearningEnvironment.Swap(nil)
	defer currentLearningEnvironment.Store(old)
	ObserveLearningEnvironment(1, 1, "", speedPriorHash("similar"))
	if environmentFor(*n) == "" {
		t.Fatal("missing similarity hint")
	}
	before := shadowCounts.reviewQueued.Load()
	s.queueShadowReview(s.issued + 100)
	if len(s.learner.shadowReviews) != 0 || shadowCounts.reviewQueued.Load() != before {
		t.Fatal("environment similarity admitted a strict review")
	}
}

func TestOpeningShadowReviewCapacityAndExpiry(t *testing.T) {
	f := openingReviewFixture(t)
	s := f.ticket.private
	p, closed := s.learner, s.issued+100
	before := shadowCounts.reviewQueued.Load()
	for i := 0; i < 65; i++ {
		s.key.Target.Value = fmt.Sprintf("site-%d.customer.com", i)
		s.facts.Query.Target.Identity = s.key.Target
		s.queueShadowReview(closed)
	}
	if len(p.shadowReviews) != 64 || shadowCounts.reviewQueued.Load()-before != 64 {
		t.Fatal("review queue exceeded its cap or displaced a pending comparison")
	}
	at := closed + interactionLifetimeMS
	s.facts.Query.Target.DNSValidUntilUnixMS = at + 60000
	s.queueShadowReview(at)
	keys, ok := p.interactionLookup(s.key, s.facts.Query, at, false)
	if !ok || len(p.shadowReviews) != 1 || p.shadowReviews[keys.key].closed != at || shadowCounts.reviewQueued.Load()-before != 65 {
		t.Fatal("expired disagreements blocked a new review")
	}
}

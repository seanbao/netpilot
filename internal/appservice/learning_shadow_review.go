package appservice

// One pending disagreement per strict interaction key. Keep only semantic
// hashes, in the learner's memory, under the existing serialized ingest lock.
// Never generate additional probes or use an environment hint as a proof.
type shadowReview struct {
	closed         int64
	shadow, ranked string
}

func (t *runtimeScopedSelectionTicket) queueShadowReview(closed int64) {
	p, q := t.learner, t.facts.Query
	if p == nil || closed <= 0 || !validConfigurationRevision(t.key.Scope.Network.StableUnderlaySHA256) {
		return
	}
	a, ok := p.interactionLookup(t.key, q, closed, false)
	if !ok {
		return
	}
	r := shadowReview{closed: closed}
	for _, c := range q.Candidates {
		if c.Identity == t.shadow {
			r.shadow = c.SemanticSHA256
		}
		if c.Identity == t.ranked.OrderedCandidateIdentities[0] {
			r.ranked = c.SemanticSHA256
		}
	}
	if r.shadow == "" || r.ranked == "" || r.shadow == r.ranked {
		return
	}
	if p.shadowReviews == nil {
		p.shadowReviews = make(map[string]shadowReview)
	}
	for key, prior := range p.shadowReviews {
		if closed-prior.closed >= interactionLifetimeMS {
			delete(p.shadowReviews, key)
		}
	}
	if _, exists := p.shadowReviews[a.key]; !exists && len(p.shadowReviews) < 64 {
		p.shadowReviews[a.key] = r
		shadowCounts.reviewQueued.Add(1)
	}
}

// Only later independent 3+3 evidence can resolve a disagreement. A carrier
// match, an overlapping comparison or another forecast cannot validate it.
func (p *runtimeEnhancementTargetLearner) reviewOpening(id string, pair *interactionRow, k runtimeEnhancementLearningKey, live *runtimeEnhancementTargetLearningView, now int64) {
	r, ok := p.shadowReviews[id]
	if !ok {
		return
	}
	if now < r.closed || now-r.closed >= interactionLifetimeMS || !live.allowsIssued(k, r.closed) || runtimeEnhancementTargetCleared(live, k, r.closed) {
		delete(p.shadowReviews, id)
		return
	}
	if pair == nil || pair.key != id || pair.first <= r.closed || !pair.usable(now, now) {
		return
	}
	delete(p.shadowReviews, id)
	switch {
	case pair.winner == r.shadow && pair.other == r.ranked:
		shadowCounts.reviewShadow.Add(1)
	case pair.winner == r.ranked && pair.other == r.shadow:
		shadowCounts.reviewRank.Add(1)
	default:
		shadowCounts.reviewOther.Add(1)
	}
}

package appservice

import (
	"slices"

	"github.com/seanbao/netpilot/internal/routing"
	"golang.org/x/net/publicsuffix"
)

// Plain traffic is classified after selection. Restrict this first-use
// policy to the standard HTTP port and a live name mapping; never infer
// HTTP success or disable an authorized TLS race. The same rule, grant,
// original, member window, route, DNS and network epochs are in trialScope.
func networkOpening(q RuntimeEnhancementTargetQuery) bool {
	return q.Target.Identity.Port == 80 && currentMappedName(q)
}

// A comparison with a material but non-exceptional lead cannot independently
// order its own next request. It may corroborate (or veto) the direction of
// the live network observation. No score or permanent preference is added.
func (d *firstDelivery) materialLead() bool {
	return d.upper <= mappedDeliveryLimitMS && usefulConfirmation(d.upper, d.lower)
}

// No extrapolated availability. Only independent, completed paid comparisons
// can lower the cost of one more choice. Retain the exact immutable proofs
// through adoption. The original remains the immediate ordered fallback.
type networkAgreement struct {
	proofs       [trialPeers]*firstDelivery
	continuation bool
	winner       string
	until        int64
}

func (t *runtimeScopedSelectionTicket) networkAgreement(v *runtimeEnhancementTargetLearningView, original routing.ScopedNativeRankCandidate, own *firstDelivery, now, through int64) (networkAgreement, bool) {
	var result, none networkAgreement
	q, k := t.facts.Query, t.key
	if !networkOpening(q) || k.Target != q.Target.Identity || v == nil || v.baseline == nil || v.observedAt > now || original.Identity != q.OriginalCandidateIdentity ||
		!t.lease.private.binding.allowsTLSHelloRace(t.learner.collection.private.planning.Behavior) {
		return none, false
	}
	scope := trialScopeFor(k, q)
	src := v.baseline.lookup(trialPath{scope, original})
	if src == nil || src.n < shortExplorationSamples+1 {
		return none, false
	}
	self, seen := v.entries[k]
	service := speedRegistrableDomain(k.Target.Value)
	if service == "" || seen != (own != nil) || own != nil && (self.recentDelivery != own || !own.materialLead()) {
		return none, false
	}
	if _, icann := publicsuffix.PublicSuffix(k.Target.Value); !icann {
		return none, false
	}
	if own != nil {
		// Cold admissions already resolve these keys before prediction.
		// A paid comparison must also respect the exact or paused record
		// and cannot substitute an incomplete session for a stable link.
		if t.learner.core == nil || !self.currentTrialEvidence() || self.recentTLSRace(now) || !self.recentShortReply(now) ||
			own.started > now || own.until <= through || own.against != original.Identity {
			return none, false
		}
		records := t.learner.core.interactions.Load()
		var keys interactionKeys
		var ok bool
		if k.Scope.Network.StableUnderlaySHA256 == "" {
			keys, ok = t.learner.sessionRevisitKeys(k, q, now)
		} else {
			keys, ok = t.learner.interactionLookup(k, q, now, false)
		}
		if !ok || records == nil || records.latest > now || records.exact[keys.key] != nil || v.revisits[keys.key] != nil {
			return none, false
		}
	}

	// A moderate, already paid comparison requires three independent
	// supporting services. A completely unknown destination requires a
	// fourth and at least two nonoverlapping measurement rounds.
	var roots [trialPeers]string
	var weights [trialPeers]int64
	var starts [trialPeers]int64
	var bounds mappedDeliveryBounds
	var earliestEnd, latestStart int64
	var votes, n int
	var alt *trialHistory
	result.until = now + liveFetchWindowMS
	for i := 0; i < src.n; i++ {
		s := src.samples[i]
		if s.until <= now || s.target == t.key.Target.Value {
			continue
		}
		k.Target.Value = s.target
		e := v.entries[k]
		d := e.recentDelivery
		if s.end > now || s.until <= through || d == nil || d.until <= through || d.against != original.Identity || d.started < s.end || d.started > now ||
			!d.materialLead() || e.recentTLSRace(now) || !e.currentTrialEvidence() || !e.recentShortReply(now) || !e.shortAttempt.answered || e.shortAttempt.id != d.attempt ||
			!sameEnhancementLearningCandidates(e.candidates, q.Candidates) ||
			!sameScopedSelectionChainMetadata(t.captures[d.against].metadata, d.firstChain) ||
			!sameScopedSelectionChainMetadata(t.captures[d.winner].metadata, d.secondChain) ||
			!scopedTransferControlEnabled(t.learner.collection.private.store, k.Scope.ProfileID, k.Target) {
			return none, false
		}
		if alt == nil {
			idx := e.candidateIndex(d.winner)
			if idx < 0 || e.candidates[idx].Direction == original.Direction || !t.lease.private.binding.allowsShortCandidate(q, e.candidates[idx]) {
				return none, false
			}
			alt = v.baseline.lookup(trialPath{scope, e.candidates[idx]})
			if alt == nil || own != nil && own.winner != d.winner {
				return none, false
			}
			result.winner = d.winner
		}
		if d.winner != result.winner || s.first < d.lower || s.whole < s.first {
			return none, false
		}
		var start, end int64
		var found bool
		for _, r := range e.completedPassive.responseStarts {
			if !r.mappedName || r.interactionDNSUntil != 0 || r.mappedAddress != "" || !r.completedInteraction(q, now) || r.StartedAtUnixMS < e.responseCut(r.CandidateIdentity) {
				return none, false
			}
			if r.AttemptID == s.attempt && r.CandidateIdentity == original.Identity && r.interactionEnd == s.end {
				found = true
			}
			if start == 0 || r.StartedAtUnixMS < start {
				start = r.StartedAtUnixMS
			}
			end = max(end, r.interactionEnd)
		}
		if !found || end <= d.started || end > now || start < now-responseComparisonTTLMS {
			return none, false
		}
		result.until = min(result.until, s.until, d.until)
		result.proofs[n] = d
		n++
		root := speedRegistrableDomain(s.target)
		if root == "" || root == service {
			return none, false
		}
		if _, icann := publicsuffix.PublicSuffix(s.target); !icann {
			return none, false
		}
		// Near the strong-pair boundary, count partial evidence instead
		// of dropping the whole comparison. Repeated subdomains cannot
		// supply independent votes. The weakest observation prevails.
		weight := d.weight(now)
		if weight < evidenceUnit/2 {
			continue
		}
		bounds.include(d)
		if j := slices.Index(roots[:votes], root); j >= 0 {
			weights[j] = min(weights[j], weight)
			starts[j] = min(starts[j], start)
			continue
		}
		roots[votes], weights[votes], starts[votes] = root, weight, start
		votes++
		if earliestEnd == 0 || end < earliestEnd {
			earliestEnd = end
		}
	}
	var support int64
	for j := range votes {
		support += weights[j]
		latestStart = max(latestStart, starts[j])
	}
	required := shortExplorationSamples
	if own == nil {
		required++
	}
	if votes < required || support < int64(required)*4*evidenceUnit/5 || !bounds.decisive() || own == nil && latestStart <= earliestEnd {
		return none, false
	}
	// Both sides must still own each comparison. A previous opening
	// does not cast a vote. Its exact receipt can only unlock a second
	// seat earned by an additional, independent, later comparison.
	var matched [trialPeers]bool
	for i := 0; i < alt.n; i++ {
		s := alt.samples[i]
		if s.until <= now || s.target == t.key.Target.Value {
			continue
		}
		k.Target.Value = s.target
		e := v.entries[k]
		index := slices.Index(result.proofs[:n], e.recentDelivery)
		if index < 0 {
			if own != nil || result.continuation || votes <= required || support < int64(required+1)*4*evidenceUnit/5 ||
				latestStart <= s.end || speedRegistrableDomain(s.target) == service || !t.confirmNetworkOpening(k, s, e, alt.key.path, result.proofs[:n], now, through) {
				return none, false
			}
			result.continuation = true
			result.until = min(result.until, s.until)
			continue
		}
		if matched[index] || s.until <= through || s.end > now || s.end < e.shortAttempt.at || s.whole == 0 || s.whole > e.recentDelivery.upper {
			return none, false
		}
		matched[index] = true
		result.until = min(result.until, s.until)
	}
	return result, !slices.Contains(matched[:n], false)
}

// Only a first, successful prediction in this exact live scope can
// release one subsequent attempt. Never feed its time back into the
// comparison or charge a later observation as a new independent vote.
func (t *runtimeScopedSelectionTicket) confirmNetworkOpening(k runtimeEnhancementLearningKey, s trialDelivery, e runtimeEnhancementTargetLearningEntry, c routing.ScopedNativeRankCandidate, proofs []*firstDelivery, now, through int64) bool {
	if t.store == nil || s.end > now || s.until <= through || s.first == 0 || s.whole < s.first || s.whole > promptExchangeMS || e.recentDelivery != nil ||
		!e.currentTrialEvidence() || e.recentTLSRace(now) || !sameEnhancementLearningCandidates(e.candidates, t.facts.Query.Candidates) ||
		!scopedTransferControlEnabled(t.learner.collection.private.store, k.Scope.ProfileID, k.Target) || len(e.completedPassive.responseStarts) != 1 {
		return false
	}
	prior := t.store.prior(k)
	if prior == nil || prior.retired.Load() || prior.ticket == nil || prior.ticket.key != k || prior.actual != c.Identity || prior.attempt != s.attempt ||
		prior.ticket.endpoint == nil || !prior.ticket.endpoint.network || prior.ticket.endpoint.continuation || prior.ticket.endpoint.winner != c.Identity ||
		prior.ticket.epoch != t.epoch || prior.ticket.until <= now || !selectionViewAllowsIssued(t.learner.cache.view.Load(), k, prior.issued) {
		return false
	}
	for _, d := range prior.ticket.endpoint.votes {
		if d != nil && !slices.Contains(proofs, d) {
			return false
		}
	}
	r := e.completedPassive.responseStarts[0]
	return r.AttemptID == s.attempt && r.CandidateIdentity == c.Identity && r.StartedAtUnixMS >= prior.issued && r.interactionEnd == s.end &&
		!r.explored && r.mappedName && r.completedInteraction(t.facts.Query, now) && r.StartedAtUnixMS >= e.responseCut(c.Identity) &&
		sameScopedSelectionChainMetadata(t.captures[c.Identity].metadata, r.chain.metadata)
}

// Dedicated cells prevent a hash collision with a service debit or the
// other stage. Never open a second seat when no first prediction exists.
func (s *runtimeScopedSelectionStore) claimNetworkPrediction(continuation bool, tick int64) bool {
	slot := &s.networkPredictions[0]
	if continuation {
		if slot.Load() <= tick {
			return false
		}
		slot = &s.networkPredictions[1]
	}
	old := slot.Load()
	return tick > 0 && tick >= old && slot.CompareAndSwap(old, tick+responseComparisonTTLMS)
}

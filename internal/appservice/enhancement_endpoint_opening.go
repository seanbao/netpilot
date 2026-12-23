package appservice

import (
	"hash/maphash"
	"slices"
	"strings"

	"github.com/seanbao/netpilot/internal/routing"
	"golang.org/x/net/publicsuffix"
)

// Only a corroborated live DNS mapping can substitute for a missing alias.
// This is the requested destination. It neither asserts how an upstream
// resolved a name, nor supplies an address to a subsequent dial.
func mappedInteractionAddress(q RuntimeEnhancementTargetQuery, through int64) string {
	d, target := q.SpeedDestination, q.Target
	if d.FakeIP || d.TerminalCNAME != "" || d.OriginAddress == "" ||
		target.Source != routing.TargetSourceDNS || target.Confidence != routing.TargetConfidenceCorroborated ||
		target.DNSValidUntilUnixMS <= through || target.Identity.Kind != routing.TargetDomain || target.Identity.Protocol != routing.TargetTCP {
		return ""
	}
	ip, ok := routing.PublicTargetAddress(d.OriginAddress)
	if !ok || ip.Is4() && d.Family != "ipv4" || ip.Is6() && d.Family != "ipv6" {
		return ""
	}
	return d.OriginAddress
}

// Fake IP supplies only a current name, with no implied real endpoint or
// DNS lifetime. It cannot share an address vote with an ordinary lookup.
func currentMappedName(q RuntimeEnhancementTargetQuery) bool {
	d, target := q.SpeedDestination, q.Target
	return d.FakeIP && d.OriginAddress == "" && d.TerminalCNAME == "" && (d.Family == "ipv4" || d.Family == "ipv6") &&
		target.Identity.Kind == routing.TargetDomain && target.Identity.Protocol == routing.TargetTCP &&
		target.Source == routing.TargetSourceFakeIP && target.Confidence == routing.TargetConfidenceCurrentMapping &&
		target.DNSValidUntilUnixMS == 0
}

// The live scope already partitions address family, port, route epoch,
// grant, resolver and candidate window. Compare siblings directly below
// the same parent, which must itself be inside the registrable domain.
type endpointPrediction struct {
	network, continuation    bool
	original                 routing.ScopedNativeRankCandidate
	parent, winner, semantic string
	until                    int64
	votes                    [trialPeers]*firstDelivery
	latest                   *runtimeShortExplorationOffer
}

// Most cold targets have no comparable siblings. Check the existing
// bounded index before computing any additional private history hashes.
func (p *endpointPrediction) possible(t *runtimeScopedSelectionTicket, live *runtimeEnhancementTargetLearningView, now, through int64) bool {
	q := t.facts.Query
	if live == nil || live.baseline == nil || live.observedAt > now ||
		t.key.Scope.Network.StableUnderlaySHA256 == "" && !currentMappedName(q) ||
		mappedInteractionAddress(q, through) == "" && !currentMappedName(q) {
		return false
	}
	_, parent, ok := strings.Cut(t.key.Target.Value, ".")
	if !ok {
		return false
	}
	p.parent, p.until = parent, q.Target.DNSValidUntilUnixMS
	if q.SpeedDestination.FakeIP {
		// No DNS expiry is asserted. The shortest individual delivery
		// and the independently bounded setup lease own this deadline.
		p.until = now + liveFetchWindowMS
	}
	for _, c := range q.Candidates {
		if c.Identity == q.OriginalCandidateIdentity {
			p.original = c
			break
		}
	}
	if p.original.Identity == "" {
		return false
	}
	if p.collect(t, live, now, through) {
		return true
	}
	if a, ok := t.networkAgreement(live, p.original, nil, now, through); ok {
		*p = endpointPrediction{network: true, continuation: a.continuation, parent: parent, original: p.original, winner: a.winner, until: a.until, votes: a.proofs}
		return true
	}
	return false
}

// Without a stable link proof, only the current Fake-IP mapping and the
// authenticated receipts in this exact live generation can be compared.
// sessionRevisitKeys checked the learner, epochs, scope and branches. Keep
// this debit out of both the durable and the exact-revisit key spaces.
func (p *endpointPrediction) predictInSession(t *runtimeScopedSelectionTicket, in *routing.ScopedNativeRankInput, v *interactionView, live *runtimeEnhancementTargetLearningView, keys interactionKeys, through int64) {
	q := t.facts.Query
	if !currentMappedName(q) || t.key.Scope.Network != t.learner.network {
		return
	}
	service := speedRegistrableDomain(p.parent)
	if service == "" {
		return
	}
	scope := trialScopeFor(t.key, q)
	keys.service = speedPriorHash([]any{"mapped-session-v1", scope.key, scope.family, scope.original, service})
	p.predict(t, in, v, live, keys, through)
}

func (p *endpointPrediction) predict(t *runtimeScopedSelectionTicket, in *routing.ScopedNativeRankInput, v *interactionView, live *runtimeEnhancementTargetLearningView, keys interactionKeys, through int64) bool {
	q := t.facts.Query
	b := &t.lease.private.binding
	if keys.service == "" || keys.alias != "" || v.latest > in.NowUnixMS || live.revisits[keys.key] != nil ||
		!t.learner.collection.private.catalog.matchedProfileFallback(q) || !b.permitsFallbackComparison(q) {
		return false
	}
	for _, c := range q.Candidates {
		if c.Identity != p.winner || c.Direction == p.original.Direction || !b.allowsShortCandidate(q, c) {
			continue
		}
		peers := v.related[keys.service]
		if len(peers) > maxRelatedInteractions {
			return false
		}
		for _, r := range peers {
			if r != nil && r.expires > in.NowUnixMS && (r.winner != c.SemanticSHA256 || r.other != p.original.SemanticSHA256) {
				return false
			}
		}
		if _, _, ok := t.siblingSignals(live, keys, p.original.SemanticSHA256, c.SemanticSHA256, in.NowUnixMS, through); !ok {
			return false
		}
		// Concurrent siblings compete for a single prediction backed by the
		// newest confirmed trial. Use it at most once, including if later
		// checks decline the admission. Never debit a live trial twice.
		if p.network {
			// Each stage has a separate, single-use debit, shared by all
			// services and members. A second prediction cannot fund a third.
			if t.store == nil || !t.store.claimNetworkPrediction(p.continuation, trialTick()) {
				return false
			}
		} else if p.latest == nil || q.SpeedDestination.FakeIP && !t.claimNamePrediction(keys.service) ||
			!p.latest.endpointUsed.CompareAndSwap(false, true) {
			return false
		}
		p.latest = nil
		p.semantic = c.SemanticSHA256
		in.InteractionWinner, in.InteractionAgainst = p.winner, p.original.Identity
		in.ValidUntilUnixMS = min(in.ValidUntilUnixMS, p.until)
		sealed := *p
		t.endpoint = &sealed
		t.relatedHint = &relatedInteractionHint{keys: keys, service: peers}
		return true
	}
	return false
}

// A mapped name has no common-IP proof. Compare each completed backup to
// its own original first byte. The same absolute and relative separation
// must hold in every pair. Two prompt windows cap the total forecast,
// including dispersion. This limit is never used for a single-target choice.
const mappedDeliveryLimitMS = 2 * promptExchangeMS

func (d *firstDelivery) supportsSibling(mapped bool) bool {
	if !mapped {
		return clearInteractionLead(int64(d.upper), int64(d.lower))
	}
	return d.upper <= mappedDeliveryLimitMS && separatedInteraction(int64(d.upper), int64(d.lower))
}

type mappedDeliveryBounds struct {
	quickestOriginal uint32
	best, worst      uint32
}

func (b *mappedDeliveryBounds) include(d *firstDelivery) {
	if b.best == 0 {
		b.best, b.quickestOriginal = d.upper, d.lower
	}
	b.best = min(b.best, d.upper)
	b.worst = max(b.worst, d.upper)
	b.quickestOriginal = min(b.quickestOriginal, d.lower)
}

// Under correlated load both paths may slow down on one target. Enforce
// fourfold separation within each target, not between unrelated extrema.
// Even with one additional full observed spread, the slowest backup must
// finish in half the quickest original time and save the absolute margin.
func (b mappedDeliveryBounds) decisive() bool {
	if b.best == 0 || b.worst < b.best || b.worst > mappedDeliveryLimitMS {
		return false
	}
	reserved := b.worst + (b.worst - b.best)
	return reserved <= mappedDeliveryLimitMS && b.quickestOriginal >= max(2*reserved, reserved+interactionLeadMS)
}

// Use the existing bounded index only to find possible witnesses. No path
// mean or single other target can choose a winner. Each comparison requires
// the original and the authorized candidate to have completed their own
// exchange. A changed, concurrent or contradictory sibling vetoes reuse.
func (p *endpointPrediction) collect(t *runtimeScopedSelectionTicket, v *runtimeEnhancementTargetLearningView, now, through int64) bool {
	if v == nil || v.observedAt > now || v.baseline == nil {
		return false
	}
	k, q := t.key, t.facts.Query
	if _, seen := v.entries[k]; seen {
		return false
	}
	h := v.baseline.lookup(trialPath{trialScopeFor(k, q), p.original})
	if h == nil || h.n < shortExplorationSamples {
		return false
	}
	var n int
	var newest int64
	var service string
	var bounds mappedDeliveryBounds
	namesOnly := q.SpeedDestination.FakeIP
	var intervals [trialPeers][2]int64
	for i := 0; i < h.n; i++ {
		s := h.samples[i]
		_, parent, ok := strings.Cut(s.target, ".")
		if !ok || parent != p.parent || !s.otherLiveTarget(t.key.Target.Value, now) {
			continue
		}
		k.Target.Value = s.target
		e := v.entries[k]
		d := e.recentDelivery
		if d == nil || d.until <= through || d.started > now || d.against != p.original.Identity ||
			p.winner != "" && p.winner != d.winner || !e.recentShortReply(now) || e.shortAttempt.id != d.attempt ||
			!d.supportsSibling(namesOnly) || !e.currentTrialEvidence() ||
			!sameEnhancementLearningCandidates(e.candidates, q.Candidates) ||
			!sameScopedSelectionChainMetadata(d.firstChain, t.captures[d.against].metadata) ||
			!sameScopedSelectionChainMetadata(d.secondChain, t.captures[d.winner].metadata) ||
			!scopedTransferControlEnabled(t.learner.collection.private.store, k.Scope.ProfileID, k.Target) {
			return false
		}
		// At allocation verify both sides of the private suffix boundary.
		// The same named immutable votes are required on revalidation.
		if p.semantic == "" {
			if service == "" {
				service = speedRegistrableDomain(p.parent)
				if service == "" || service != speedRegistrableDomain(t.key.Target.Value) {
					return false
				}
				if namesOnly {
					// A registrable name alone cannot identify a resource
					// cluster. Exclude private hosting suffixes entirely.
					if _, icann := publicsuffix.PublicSuffix(p.parent); !icann || p.parent == service {
						return false
					}
				}
			}
			if speedRegistrableDomain(s.target) != service {
				return false
			}
		}
		if namesOnly {
			if len(e.completedPassive.responseStarts) < 2 {
				return false
			}
			bounds.include(d)
		}
		first, last := p.deliveryInterval(e.completedPassive.responseStarts, q.SpeedDestination, through)
		if first <= 0 || last <= first || last > now || first < now-responseComparisonTTLMS {
			return false
		}
		for _, iv := range intervals[:n] {
			if first <= iv[1] && last >= iv[0] {
				return false
			}
		}
		intervals[n] = [2]int64{first, last}
		p.winner = d.winner
		p.until = min(p.until, d.until)
		p.votes[n] = d
		if d.started > newest {
			newest, p.latest = d.started, e.shortOffer
		}
		n++
	}
	if n < shortExplorationSamples || p.until <= through {
		return false
	}
	return !namesOnly || bounds.decisive() && p.compatibleResponses(t, v, now, bounds.quickestOriginal, n)
}

// An exchange must have the same kind of terminal proof on both
// branches. Never infer an alias, an address or a TTL for a mapped name.
func (p *endpointPrediction) deliveryInterval(rows []runtimeScopedResponseStart, dest RuntimeSpeedPriorDestination, through int64) (first, last int64) {
	for _, r := range rows {
		if dest.FakeIP {
			if !r.mappedName || r.interactionDNSUntil != 0 || r.mappedAddress != "" {
				return 0, 0
			}
		} else {
			if r.mappedName || r.mappedAddress != dest.OriginAddress || r.interactionDNSUntil <= through {
				return 0, 0
			}
			p.until = min(p.until, r.interactionDNSUntil)
		}
		if first == 0 || first > r.StartedAtUnixMS {
			first = r.StartedAtUnixMS
		}
		last = max(last, r.interactionEnd)
	}
	return first, last
}

// A prospective sibling has never sent a request. Take at most one risk
// per service and observation horizon, even if another target finishes a
// trial in the meantime. An unanswered request gets the same protection:
// no old comparison can fund another nomination when this debit expires.
// Hash collisions only postpone optional predictions.
func (t *runtimeScopedSelectionTicket) claimNamePrediction(service string) bool {
	if t.store == nil {
		return false
	}
	slots := &t.store.namePredictions
	slot := &slots[maphash.String(openingSeed, service)%uint64(len(slots))]
	tick, prior := trialTick(), slot.Load()
	return tick >= prior && slot.CompareAndSwap(prior, tick+responseComparisonTTLMS)
}

// A prior prediction may have no observation on the original,
// hence cannot appear in that branch's bounded peer index. A slow
// exchange on the proposed path vetoes reuse, never promotes its rival.
func (p *endpointPrediction) compatibleResponses(t *runtimeScopedSelectionTicket, v *runtimeEnhancementTargetLearningView, now int64, slow uint32, votes int) bool {
	k, q := t.key, t.facts.Query
	for _, c := range q.Candidates {
		if c.Identity != p.winner {
			continue
		}
		alt := v.baseline.lookup(trialPath{trialScopeFor(t.key, q), c})
		if alt == nil || alt.n < shortExplorationSamples {
			return false
		}
		// Every supporting target must still be present in both indexes.
		// The indexes may evict in a different order under heavy load.
		var supported [trialPeers]bool
		supporting := 0
		for j := 0; j < alt.n; j++ {
			a := alt.samples[j]
			_, parent, ok := strings.Cut(a.target, ".")
			if !ok || parent != p.parent || !a.otherLiveTarget(t.key.Target.Value, now) {
				continue
			}
			k.Target.Value = a.target
			e := v.entries[k]
			if !e.currentTrialEvidence() {
				return false
			}
			i := slices.Index(p.votes[:votes], e.recentDelivery)
			if i < 0 {
				// An unpaired prior choice can veto, never add confidence.
				if !clearInteractionLead(int64(a.whole), int64(slow)) {
					return false
				}
				continue
			}
			if supported[i] || a.whole == 0 || a.whole > p.votes[i].upper {
				return false
			}
			supported[i] = true
			supporting++
		}
		return supporting == votes
	}
	return false
}

func (p *endpointPrediction) current(t *runtimeScopedSelectionTicket, live *runtimeEnhancementTargetLearningView, now int64) bool {
	if n := t.key.Scope.Network; n.StableUnderlaySHA256 == "" && (n != t.learner.network || !currentMappedName(t.facts.Query)) {
		return false
	}
	next := endpointPrediction{original: p.original, parent: p.parent, winner: p.winner, semantic: p.semantic, until: p.until}
	if t.relatedHint == nil {
		return false
	}
	if p.network {
		a, ok := t.networkAgreement(live, p.original, nil, now, now)
		if !ok || a.proofs != p.votes || a.winner != p.winner || a.continuation != p.continuation {
			return false
		}
	} else if !next.collect(t, live, now, now) || next.votes != p.votes {
		return false
	}
	keys := t.relatedHint.keys
	if live.revisits[keys.key] != nil {
		return false
	}
	_, _, ok := t.siblingSignals(live, keys, p.original.SemanticSHA256, p.semantic, now, now)
	return ok
}

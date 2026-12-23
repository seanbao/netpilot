package appservice

import "github.com/seanbao/netpilot/internal/routing"

// Build-time stage only. An unknown stage always keeps the existing timer.
// No profile directive, remote command or stored preference can enable it.
var siblingTimingStage = "pilot"

// The exact lookup key is already a SHA-256 of the target, network, consent,
// rule and branch set. Two of sixteen buckets receive the earlier timer in
// the pilot. A burst and subsequent visits in the same scope stay together.
func siblingTrial(key, stage string) bool {
	return stage == "pilot" && validConfigurationRevision(key) && (key[7] == '0' || key[7] == '1')
}

// This token is never a route or an authorization. It only accompanies the
// first reservation and is discarded if the actual admitted pair differs.
type siblingTimingProposal struct {
	proof              relatedInteractionHint
	challenger, winner string
	original           string
	transient          bool
	corroborated       bool // distinct, sequential full comparisons with a wide margin
	until              int64
}

// Use two disjoint kinds of evidence. A single host cannot count twice by
// appearing in both. Only an independent quorum can advance the standby.
type siblingWindow struct {
	count                           int
	earliestEnd, latestStart, until int64
}

func (w *siblingWindow) add(start, end, until int64) {
	if w.count == 0 {
		w.earliestEnd, w.until = end, until
	}
	w.earliestEnd = min(w.earliestEnd, end)
	w.latestStart = max(w.latestStart, start)
	w.until = min(w.until, until)
	w.count++
}

func (w siblingWindow) independent() bool {
	return w.count >= 3 && w.latestStart > w.earliestEnd
}

// Advancing an ordinary TCP comparison costs a full natural request.
// Require three distinct non-overlapping histories, not three parallel
// hostnames from the same page. Pick the earliest finishing interval
// each time. The input is bounded, immutable and not ordered by finish.
func corroboratedDelivery(rows []*interactionRow, k interactionKeys, now, through int64) bool {
	var used [shortExplorationSamples]string
	var end int64
	for n := range used {
		var first *interactionRow
		for _, r := range rows {
			if r == nil || r.target == k.target || r.profile != k.profile || r.grant != k.grant ||
				r.service != k.service || !r.usable(now, through) || r.first <= end || r.first+3_600_000 <= through ||
				!clearInteractionLead(int64(r.fastUpper), int64(r.slowLower)) ||
				!r.tightSpread() || first != nil && r.observed >= first.observed {
				continue
			}
			duplicate := false
			for _, id := range used[:n] {
				duplicate = duplicate || id == r.target
			}
			if !duplicate {
				first = r
			}
		}
		if first == nil {
			return false
		}
		used[n], end = first.target, first.observed
	}
	return true
}

// A timing proposal cannot select a route by itself. Only a later
// connection racing an already pending original can use this hint.
// Revalidate against withdrawals and newly published exact evidence.
func (t *runtimeScopedSelectionTicket) earlySibling(alternate string, now, through int64) bool {
	s := t.siblingTiming
	if s == nil || !s.corroborated || s.transient || s.challenger != alternate || s.until <= through ||
		siblingTimingStage != "pilot" || t.learner.core == nil {
		return false
	}
	v := t.learner.core.interactions.Load()
	if v == nil || v.latest > now || !s.proof.current(v) {
		return false
	}
	_, _, ok := t.siblingSignals(t.learner.cache.view.Load(), s.proof.keys, s.original, s.winner, now, through)
	return ok
}

// Each admissible row represents exactly one scoped destination. A more
// specific result or any conflict vetoes timing. An alias can veto but can
// never recruit hosts from a common CDN into a service quorum.
func (t *runtimeScopedSelectionTicket) siblingProposal(keys interactionKeys, v *interactionView, live *runtimeEnhancementTargetLearningView, now, through int64) *siblingTimingProposal {
	rows, aliases := v.related[keys.service], v.related[keys.alias]
	if len(rows) > maxRelatedInteractions || len(aliases) > maxRelatedInteractions ||
		len(rows) < 3 && (live == nil || len(live.siblingTLS) < 3) {
		return nil
	}
	q := t.facts.Query
	var original routing.ScopedNativeRankCandidate
	for _, c := range q.Candidates {
		if c.Identity == q.OriginalCandidateIdentity {
			original = c
		}
	}
	if original.Identity == "" {
		return nil
	}
	var pairs siblingWindow
	var winner string
	for _, r := range rows {
		if !r.usable(now, now) || r.target == keys.target || r.profile != keys.profile || r.grant != keys.grant {
			continue
		}
		if winner != "" && winner != r.winner || r.other != original.SemanticSHA256 {
			return nil
		}
		winner = r.winner
		if end := min(r.first+3_600_000, r.expires); r.decisive() && end > through {
			pairs.add(r.first, r.observed, end)
		}
	}
	signals, winner, ok := t.siblingSignals(live, keys, original.SemanticSHA256, winner, now, through)
	if !ok || !pairs.independent() && !signals.independent() {
		return nil
	}
	for _, a := range aliases {
		if a.aliasUntil > now && a.usable(now, now) && a.winner != winner {
			return nil
		}
	}
	until := pairs.until
	if !pairs.independent() {
		until = signals.until
	}
	for _, c := range q.Candidates {
		if c.SemanticSHA256 == winner && c.Direction != original.Direction && t.lease.private.binding.allowsShortCandidate(q, c) {
			return &siblingTimingProposal{proof: relatedInteractionHint{keys: keys, service: rows, alias: aliases},
				challenger: c.Identity, original: original.SemanticSHA256, winner: winner, until: until, transient: !pairs.independent(),
				corroborated: pairs.independent() && corroboratedDelivery(rows, keys, now, through)}
		}
	}
	return nil
}

// A live vote disappears with its source. A new counterexample between
// allocation and inspection cancels only this optimization.
func (t *runtimeScopedSelectionTicket) siblingSignals(live *runtimeEnhancementTargetLearningView, keys interactionKeys, original, winner string, now, through int64) (siblingWindow, string, bool) {
	var votes siblingWindow
	if live == nil {
		return votes, winner, true
	}
	if _, seen := live.entries[t.key]; seen || live.observedAt > now {
		return votes, "", false
	}
	for _, s := range live.siblingTLS {
		if s.service != keys.service || s.until <= now || s.key.Scope != t.key.Scope || s.key.DNSContextID != t.key.DNSContextID ||
			s.key.Target.Family != t.key.Target.Family {
			continue
		}
		if s.veto || !s.complete || s.primary != original || s.end > now || s.key.Target.Value == t.key.Target.Value ||
			winner != "" && winner != s.standby || votes.count >= maxRelatedInteractions {
			return votes, "", false
		}
		entry, ok := live.entries[s.key]
		if !ok || entry.siblingTLS != s || !scopedComparisonWriteCurrent(entry) || scopedTransferChainWithdrawn(entry) ||
			!scopedTransferControlEnabled(t.learner.collection.private.store, s.key.Scope.ProfileID, s.key.Target) {
			return votes, "", false
		}
		winner = s.standby
		if s.until > through {
			votes.add(s.start, s.end, s.until)
		}
	}
	return votes, winner, true
}

// SiblingTLSOpening is queried by the scoped native owner only after a
// supported ClientHello and a successful claim for both branches. Recheck
// the sealed decision against withdrawals without re-ranking or reserving a
// second attempt. A missing hint always leaves the old timer alone.
func (t *RuntimeEnhancementTargetSelectionTicket) SiblingTLSOpening() (suggested, trial bool) {
	if !t.SelectionPending() {
		return false, false
	}
	p := t.private
	s, b, plan := p.siblingTiming, p.opening, &p.ranked.Plan
	order := p.ranked.OrderedCandidateIdentities
	if s == nil || b == nil || b.first != p.slot || b.plain.Load() || p.consumed.Load() ||
		p.raceCandidates.Load() < 2 || plan.Secondary == nil || plan.HedgeDelayMS != routing.OpeningHedgeDelayMS ||
		plan.ReasonCode != routing.RoutePlanReasonOriginalPreferred || len(order) < 2 ||
		order[0] != p.facts.Query.OriginalCandidateIdentity || order[1] != s.challenger {
		return false, false
	}
	v := p.learner.core.interactions.Load()
	now := p.learner.clock().UnixMilli()
	if v == nil || v.latest > now || now < p.issued || now >= min(p.until, s.until) || !s.proof.current(v) {
		return false, false
	}
	signals, _, ok := p.siblingSignals(p.learner.cache.view.Load(), s.proof.keys, s.original, s.winner, now, now)
	if !ok || s.transient && !signals.independent() {
		return false, false
	}
	return true, s.corroborated && siblingTimingStage == "pilot" || siblingTrial(s.proof.keys.key, siblingTimingStage)
}

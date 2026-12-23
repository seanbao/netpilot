package appservice

import (
	"sync/atomic"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// An extra transport connection costs less than another complete request,
// but still consumes resources. Each lane owns its active dial AND the
// remaining cooldown. A delayed or duplicate release cannot clear a new owner.
type plainDialBudget [2]atomic.Int64

func (s *plainDialBudget) claim(tick int64, width int) func() bool {
	if tick <= 0 || width < 1 || width > len(s) {
		return nil
	}
	for i := range width {
		slot := &s[i]
		prev := slot.Load()
		if prev < 0 || prev > tick || !slot.CompareAndSwap(prev, -tick) {
			continue
		}
		return func() bool { return slot.CompareAndSwap(-tick, tick+trialSpanMS) }
	}
	return nil
}

// ClaimPlainTCPRace only limits an existing, authenticated native claim.
// It is not a grant. Native has classified the opening positively as non-TLS,
// must prove both transports can attest destination connection, and must
// recheck the original capability before each dial and before adoption.
func (t *RuntimeEnhancementTargetSelectionTicket) ClaimPlainTCPRace(first, second string) (time.Duration, func()) {
	if !t.SelectionPending() {
		return 0, nil
	}
	p := t.private
	q, b, order := p.facts.Query, p.opening, p.ranked.OrderedCandidateIdentities
	if b == nil || !b.plain.Load() || b.first != p.slot || p.raceCandidates.Load() < 2 || p.consumed.Load() ||
		first == "" || second == "" || first == second || len(order) < 2 || order[0] != first || order[1] != second ||
		first != q.OriginalCandidateIdentity || p.key.Target.Protocol != routing.TargetTCP || p.key.Target != q.Target.Identity ||
		p.ranked.Plan.Secondary == nil || p.ranked.Plan.ReasonCode != routing.RoutePlanReasonOriginalPreferred ||
		p.openingTrial || p.shortOffer != nil || p.observation.dataBoundary() || p.speedView != nil || p.relatedHint != nil || p.interaction != nil ||
		p.servicePrediction != nil || p.siblingTiming != nil || p.historyHold != "" || p.arrivalLead || len(p.ranked.SpeedPriorPairs) > 0 ||
		p.health.Trial != nil || p.raceLearning.trial != nil || p.health.TransferComparison != nil || len(p.health.Health) != 0 ||
		p.health.TransferTrialPreference != nil || p.health.TransferCollectionPreference != nil {
		return 0, nil
	}
	c := p.learner.collection.private
	grant := &p.lease.private.binding
	if !c.planning.Behavior.PrefersInteraction() || !grant.allowsTLSHelloRace(c.planning.Behavior) ||
		!grant.permitsFallbackComparison(q) || !c.catalog.matchedProfileFallback(q) || !c.catalog.shortExplorationAllowed(p.lease, q) ||
		!scopedTransferControlEnabled(c.store, p.key.Scope.ProfileID, p.key.Target) {
		return 0, nil
	}
	var a, d routing.ScopedNativeRankCandidate
	for _, candidate := range q.Candidates {
		if candidate.Identity == first {
			a = candidate
		}
		if candidate.Identity == second {
			d = candidate
		}
	}
	if a.Identity == "" || d.Identity == "" || a.Direction == d.Direction || !grant.allowsShortCandidate(q, d) {
		return 0, nil
	}
	now := p.learner.clock().UnixMilli()
	if now < p.issued || now >= p.until || now-b.start >= observationFreshnessMS || now < b.start {
		return 0, nil
	}
	v := p.learner.cache.view.Load()
	if v != nil {
		if _, seen := v.entries[p.key]; seen || v.observedAt > now {
			return 0, nil
		}
	}
	if !b.plainClaimed.CompareAndSwap(false, true) || !b.comparing.CompareAndSwap(false, true) {
		return 0, nil
	}
	_, current := p.store.openingSlot(b.hash, now)
	if current != b || !t.SelectionPending() {
		b.comparing.Store(false)
		return 0, nil
	}
	source, alternative := p.openingProfiles(v, a, d, now)
	delay, width := source.dialTerms(alternative)
	release := p.store.plainDials.claim(trialTick(), width)
	if release == nil {
		b.comparing.Store(false)
		return 0, nil
	}
	return time.Duration(delay) * time.Millisecond, func() {
		if release() {
			b.comparing.Store(false)
		}
	}
}

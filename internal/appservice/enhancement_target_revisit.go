package appservice

import (
	"context"
	"maps"

	"github.com/seanbao/netpilot/internal/routing"
)

// A successful first trial can keep the original path from ever getting
// three samples. Keep a narrowly scoped hint for a short idle return.
// It is neither a durable comparison nor evidence for related targets.
const (
	revisitLifetimeMS int64 = 2 * defaultTransferDecisionTTLMS
	maxRevisits             = 64
)

type interactionRevisit struct {
	fourDeliveries bool // Moderate opening, stronger revalidation and no jitter grace.
	row            interactionRow
	occurrence     string
	// A later slow but still competitive exchange suspends this in-memory
	// hint. Independent, decisive deliveries on that same carrier can
	// restore it without moving the original expiration.
	pausedAt int64
	recovery revisitRecovery
}

// A larger outlier needs two naturally occurring deliveries on the same
// carrier. The earliest finish and latest start prove that at least two
// intervals are disjoint, independent of callback order or batch splitting.
// No socket, target or additional persistent key is retained.
type revisitRecovery struct {
	needPair                   bool
	firstEnd, lastStart, until int64
}

func (v *revisitRecovery) observe(r *runtimeScopedResponseStart, validUntil int64) {
	v.lastStart = max(v.lastStart, r.StartedAtUnixMS)
	if v.firstEnd == 0 || r.interactionEnd < v.firstEnd {
		v.firstEnd = r.interactionEnd
	}
	v.until = min(v.until, r.ValidUntilUnixMS, validUntil)
}

// When the OS cannot attest a link across publications, only the current
// live occurrence can supply a key. Never synthesize a stable network proof
// or make these keys available to SQLite, aliases or other targets.
func (p *runtimeEnhancementTargetLearner) sessionRevisitKeys(k runtimeEnhancementLearningKey, q RuntimeEnhancementTargetQuery, now int64) (interactionKeys, bool) {
	n := k.Scope.Network
	if n.StableUnderlaySHA256 != "" || n != p.network || n.AndroidNetworkGeneration == 0 ||
		n.Generation == 0 || n.DNSEpoch == 0 || n.RouteEpoch == 0 || n.OpaqueID == "" ||
		k.DNSContextID == "" || k.Scope.ProfileID == "" || k.Scope.Lineage == "" || !validConfigurationRevision(k.Scope.ConfigurationRevision) ||
		k.Target.Protocol != routing.TargetTCP || k.Target != q.Target.Identity ||
		q.Target.DNSValidUntilUnixMS != 0 && q.Target.DNSValidUntilUnixMS <= now ||
		len(q.Candidates) < 2 || len(q.Candidates) > routing.MaxRoutePlanCandidates {
		return interactionKeys{}, false
	}
	family := speedPriorFamily(k, q.SpeedDestination)
	if family == "" {
		return interactionKeys{}, false
	}
	original, paths := interactionBranches(q)
	if original == "" {
		return interactionKeys{}, false
	}
	return interactionKeys{key: speedPriorHash([]any{"interaction-live-v1", k, family, original, paths}), grant: k.Scope.RecordSHA256, profile: k.Scope.ProfileID, target: speedPriorTargetHash(k.Target)}, true
}

// Carry only RAM summaries forward on authenticated ingest. Reload,
// withdrawal, clear and chain retirement build views without this table.
// Normal batches share immutable rows and do no work until the next expiry.
func (v *runtimeEnhancementTargetLearningView) inheritRevisits(old *runtimeEnhancementTargetLearningView, now int64) {
	if old == nil || len(old.revisits) == 0 {
		return
	}
	v.revisits, v.revisitExpiry = old.revisits, old.revisitExpiry
	if old.revisitExpiry <= now {
		v.setRevisit("", nil, now)
	}
}

func (v *runtimeEnhancementTargetLearningView) setRevisit(key string, r *interactionRevisit, now int64) {
	if key != "" && v.revisits[key] == r {
		return
	}
	m := maps.Clone(v.revisits)
	if v.revisitExpiry <= now {
		maps.DeleteFunc(m, func(_ string, item *interactionRevisit) bool { return item.row.expires <= now })
	}
	if r == nil {
		delete(m, key)
	} else {
		if m == nil {
			m = make(map[string]*interactionRevisit)
		}
		m[key] = r
	}
	oldest := func() string {
		var first string
		for k, x := range m {
			if first == "" || x.row.expires < m[first].row.expires || x.row.expires == m[first].row.expires && k < first {
				first = k
			}
		}
		return first
	}
	first := oldest()
	if len(m) > maxRevisits {
		delete(m, first)
		first = oldest()
	}
	v.revisits = m
	v.revisitExpiry = 0
	if first != "" {
		v.revisitExpiry = m[first].row.expires
	}
}

// A first attempt may pay a one-off setup cost. It still has to beat the
// original convincingly. Only a full sequence of three subsequent ordinary
// deliveries can corroborate it. A weaker opening gets a shorter horizon,
// anchored at the same original dial. This is not a sliding cache.
type revisitWindow struct {
	originals int
	wins      int
	slow      uint32
}

func (e *runtimeEnhancementTargetLearningEntry) revisitWindow(q RuntimeEnhancementTargetQuery, now int64) (revisitWindow, bool) {
	var w revisitWindow
	rows := e.responseStarts
	if len(rows) < shortExplorationSamples+1 || len(rows) > len(e.candidates)+shortExplorationSamples+2 || e.recentTLSRace(now) {
		return w, false
	}
	base, last := rows[0], rows[len(rows)-1]
	if base.CandidateIdentity != q.OriginalCandidateIdentity || base.originalEnd() <= 0 || base.originalEnd() > now ||
		last.CandidateIdentity == q.OriginalCandidateIdentity || last.explored || last.interactionEnd <= 0 {
		return w, false
	}
	w.slow = base.ElapsedMS
	for n, r := range rows {
		switch r.CandidateIdentity {
		case q.OriginalCandidateIdentity:
			// Require a contiguous prefix. An intervening return to the original
			// is a counterexample. Three originals use the full comparison.
			if n != w.originals || n >= shortExplorationSamples-1 || r.explored || r.ElapsedMS < 2*promptFirstResponseMS {
				return w, false
			}
			w.slow = min(w.slow, r.ElapsedMS)
			w.originals++
		case last.CandidateIdentity:
			if r.explored != (w.wins == 0) {
				return w, false
			}
			w.wins++
		}
	}
	// Moderate waits never receive the ordinary three-visit allowance.
	// The faster first trial must be followed by three *ordinary* visits.
	if w.slow < 2*promptExchangeMS && w.wins != shortExplorationSamples+1 {
		return w, false
	}
	if w.wins < shortExplorationSamples || w.wins > shortExplorationSamples+2 {
		return w, false
	}
	// Discovery and confirmation have different clocks. A comparison
	// legitimately claimed on a later visit must have time to collect its
	// independent confirmations. Only the first opposing trial may open
	// the extra window. Its deadline and the original expiry never slide.
	span := int64(shortSlowRetryMS)
	if w.originals == 1 {
		firstTrial := rows[1]
		gap := firstTrial.StartedAtUnixMS - base.ObservedAtUnixMS
		if !firstTrial.explored || gap < 0 || gap >= openingReviewMS(base.ElapsedMS) {
			return w, false
		}
		if gap >= responseComparisonTTLMS && firstTrial.CandidateIdentity == last.CandidateIdentity {
			span = min(2*span, gap+span)
		}
	}
	if w.wins > shortExplorationSamples || w.originals > 1 {
		span = 2 * shortSlowRetryMS
	}
	return w, now-base.originalEnd() < span
}

func (e *runtimeEnhancementTargetLearningEntry) mayRevisit(q RuntimeEnhancementTargetQuery, now int64) bool {
	_, ok := e.revisitWindow(q, now)
	return ok
}

func (w revisitWindow) validate(ctx context.Context, q RuntimeEnhancementTargetQuery, b *RuntimeEnhancementBinding, proof routing.TargetEvidenceSnapshot, e *runtimeEnhancementTargetLearningEntry, now int64, winner int, upper uint32) (int64, bool) {
	var paid uint8
	var last int64
	var wins int
	life := revisitLifetimeMS
	rows := e.responseStarts
	for n, r := range rows {
		for j := 0; j < n; j++ {
			if rows[j].AttemptID == r.AttemptID {
				return 0, false
			}
		}
		i := e.candidateIndex(r.CandidateIdentity)
		end := r.interactionEnd
		if n < w.originals {
			end = r.originalEnd()
		}
		if i < 0 || i >= len(e.paths) || r.StartedAtUnixMS < last || end <= r.StartedAtUnixMS || end > now ||
			r.ObservedAtUnixMS > end || r.ValidUntilUnixMS <= now || r.StartedAtUnixMS < e.responseCut(r.CandidateIdentity) ||
			r.interactionOriginal != q.OriginalCandidateIdentity || r.interactionFamily != q.SpeedDestination.Family ||
			r.postHelloClosed != 0 || r.InitialDataMS != 0 || r.PayloadMS != 0 {
			return 0, false
		}
		last = end
		switch {
		case i == winner:
			wins++
			if w.wins-wins < shortExplorationSamples {
				// interactionPath has checked these exact last three. Do not let
				// it silently substitute a different row after filtering.
				if now-r.interactionEnd >= shortSlowRetryMS || r.ElapsedMS == 0 {
					return 0, false
				}
				continue
			}
			first := max(int64(r.ElapsedMS), r.interactionEnd-r.StartedAtUnixMS)
			if first <= 0 || int64(w.slow) < max(2*first, first+80) ||
				!sameScopedSelectionChainMetadata(r.chain.metadata, rows[len(rows)-1].chain.metadata) {
				return 0, false
			}
			// Permit a bounded warm-up prefix only if an observed slow
			// response precluded *every* shorter window. All its receipts
			// must still be at least twice as fast as the original. Three
			// newly decisive responses must follow that specific delay.
			if w.slow < 2*promptExchangeMS {
				// This pair could not have qualified with three receipts.
				// All four closes, including the first, must independently
				// clear the absolute and relative margins. Seven minutes
				// from the first dial; never a fresh clock on the fourth.
				if first > promptFirstResponseMS || !clearFirstDelivery(uint32(first), w.slow) {
					return 0, false
				}
				life -= 3 * shortSlowRetryMS
			} else {
				if w.wins-wins == shortExplorationSamples {
					// This is exactly the preceding three-response window's
					// oldest receipt. A qualifying window may never be renewed.
					if clearInteractionLead(first, int64(w.slow)) {
						return 0, false
					}
					life -= int64(w.wins-shortExplorationSamples+1) * shortSlowRetryMS
				}
			}
		case n < w.originals:
			if !sameScopedSelectionChainMetadata(r.chain.metadata, rows[0].chain.metadata) {
				return 0, false
			}
		default:
			bit := uint8(1) << uint(i)
			if bit == 0 || paid&bit != 0 || !r.explored || !b.allowsShortCandidate(q, e.candidates[i]) || r.ElapsedMS < confirmationThreshold(upper) {
				return 0, false
			}
			paid |= bit
		}
		if !scopedNativeChainCaptureCurrentWithContext(ctx, r.chain) || !qualifiedDeliveryUntil(proof, e.paths[i], r, now, end) {
			return 0, false
		}
	}
	return life, true
}

func (w revisitWindow) reliableUpper(ms uint32) bool {
	if w.slow >= 2*promptExchangeMS {
		return clearInteractionLead(int64(ms), int64(w.slow))
	}
	return w.wins == shortExplorationSamples+1 && clearFirstDelivery(ms, w.slow)
}

func recentDelivery(ctx context.Context, k runtimeEnhancementLearningKey, keys interactionKeys, q RuntimeEnhancementTargetQuery, b *RuntimeEnhancementBinding, e *runtimeEnhancementTargetLearningEntry, proof routing.TargetEvidenceSnapshot, added map[routing.TargetObservation]bool, now int64) *interactionRevisit {
	window, valid := e.revisitWindow(q, now)
	if !valid || len(e.paths) != len(e.candidates) {
		return nil
	}
	base, last := e.responseStarts[0], e.responseStarts[len(e.responseStarts)-1]
	a, i := e.candidateIndex(base.CandidateIdentity), e.candidateIndex(last.CandidateIdentity)
	if a < 0 || i < 0 || e.candidates[a].Direction == e.candidates[i].Direction || !b.allowsShortCandidate(q, e.candidates[i]) {
		return nil
	}
	confirmed := false
	for event := range added {
		if event.Outcome == routing.TargetEvidenceFailure {
			return nil
		}
		if event.Key.Level == routing.TargetEvidenceBidirectional && event.Key.Path == e.paths[i] && last.deliveredBy(&event, now) && event.ObservedAtUnixMS <= last.interactionEnd {
			confirmed = true
		}
	}
	if !confirmed {
		return nil
	}
	peer, ok := interactionPath(ctx, e, proof, q, i, shortExplorationSamples, now)
	if !ok || !window.reliableUpper(peer.last) {
		return nil
	}
	life, ok := window.validate(ctx, q, b, proof, e, now, i, peer.last)
	if !ok {
		return nil
	}
	keys.service, keys.alias, keys.aliasUntil = "", "", 0
	if window.slow < 2*promptExchangeMS {
		opening := e.responseStarts[window.originals]
		if opening.CandidateIdentity != last.CandidateIdentity {
			return nil
		}
		peer.last = max(peer.last, opening.ElapsedMS, uint32(opening.interactionEnd-opening.StartedAtUnixMS))
	}
	r := interactionRow{interactionKeys: keys, winner: e.candidates[i].SemanticSHA256, other: e.candidates[a].SemanticSHA256,
		fastMedian: peer.medianEnd, fastUpper: peer.last, slowLower: window.slow, slowMedian: window.slow,
		first: base.StartedAtUnixMS, observed: peer.latest, expires: base.StartedAtUnixMS + life}
	if !r.valid() || !r.usable(now, now) {
		return nil
	}
	return &interactionRevisit{row: r, occurrence: speedPriorHash(k), fourDeliveries: window.slow < 2*promptExchangeMS}
}

// No active hint can cross a failure, another carrier, an incomplete
// receipt or a bulk transfer. An isolated delay inside a large measured
// lead stops influencing admissions immediately. Use the existing reply
// comparison window to distinguish jitter from a sustained slowdown.
// Changes are immutable so an already issued ticket sees withdrawal.
func (r *interactionRevisit) afterDelivery(e *runtimeEnhancementTargetLearningEntry, added map[routing.TargetObservation]bool, now int64) *interactionRevisit {
	if r.row.expires <= now || e.trial != nil || e.bulkActivity != nil && e.bulkActivity.until > now ||
		r.pausedAt != 0 && (r.pausedAt > now || now-r.pausedAt >= responseComparisonTTLMS) {
		return nil
	}
	if r.recovery.needPair && (r.pausedAt == 0 || r.recovery.until <= now) {
		return nil
	}
	next := *r
	var delayed string
	for event := range added {
		if event.ObservedAtUnixMS <= r.row.observed {
			continue
		}
		if event.Outcome == routing.TargetEvidenceFailure {
			return nil
		}
		if event.Key.Level != routing.TargetEvidenceBidirectional {
			continue
		}
		var receipt *runtimeScopedResponseStart
		for i := range e.responseStarts {
			if e.responseStarts[i].AttemptID == event.RequestID {
				receipt = &e.responseStarts[i]
				break
			}
		}
		if receipt == nil || !receipt.deliveredBy(&event, now) || receipt.interactionEnd < event.ObservedAtUnixMS ||
			receipt.interactionEnd <= receipt.StartedAtUnixMS || receipt.interactionEnd > now {
			return nil
		}
		i := e.candidateIndex(receipt.CandidateIdentity)
		if i < 0 || i >= len(e.paths) || event.Key.Path != e.paths[i] || e.candidates[i].SemanticSHA256 != r.row.winner {
			return nil
		}
		whole := max(receipt.interactionEnd-receipt.StartedAtUnixMS, int64(receipt.ElapsedMS))
		if r.fourDeliveries {
			// A smaller lead has no tolerance for an ambiguous renewal.
			if receipt.explored || whole > promptFirstResponseMS || !clearFirstDelivery(uint32(whole), r.row.slowLower) {
				return nil
			}
			continue
		}
		if r.pausedAt != 0 {
			if receipt.explored || receipt.StartedAtUnixMS <= r.pausedAt || !clearInteractionLead(whole, int64(r.row.slowLower)) {
				return nil
			}
			next.recovery.observe(receipt, event.ValidUntilUnixMS)
		} else if whole > promptExchangeMS {
			// An isolated outlier can still have a twofold advantage.
			// A severe wait, repeated delay, or lost lead always withdraws.
			if delayed != "" && delayed != receipt.AttemptID || receipt.explored || whole >= 3*promptExchangeMS ||
				2*whole > int64(r.row.slowLower) || receipt.StartedAtUnixMS <= r.row.observed {
				return nil
			}
			delayed = receipt.AttemptID
			next.pausedAt = receipt.interactionEnd
			if whole > 2*promptExchangeMS {
				if receipt.ValidUntilUnixMS <= now {
					return nil
				}
				next.recovery.needPair = true
				expiry := min(r.row.expires, receipt.ValidUntilUnixMS, event.ValidUntilUnixMS)
				if next.recovery.until == 0 || expiry < next.recovery.until {
					next.recovery.until = expiry
				}
			}
		}
	}
	if next.recovery.firstEnd > 0 {
		if next.recovery.needPair && next.recovery.until <= now {
			return nil
		}
		if !next.recovery.needPair || next.recovery.lastStart > next.recovery.firstEnd {
			next.pausedAt = 0
			next.recovery = revisitRecovery{}
		}
	}
	if next == *r {
		return r
	}
	return &next
}

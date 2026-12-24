package appservice

import (
	"cmp"
	"context"
	"math"
	"slices"
	"sync/atomic"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// A recommendation has no path back into Rank, authorization, timing, or DNS.
// Count only published plans. Outcome observations concern the actual carrier.
var shadowCounts struct {
	writeAttempts, writeCommitted, writeNoop, writeWorkerBusy                                                                atomic.Int64
	writeConnectionBusy, writeStateBusy, writeBudget, writeViewChanged                                                       atomic.Int64
	writeBaseChanged, writeIneligible, writeMicros, writeWithinOne                                                           atomic.Int64
	writeWithinFive, writeWithinTwenty, writeOverTwenty, writeRows                                                           atomic.Int64
	writeDroppedRows, writeVetoDropped, recoveryQueued, recoveryCommitted                                                    atomic.Int64
	writeBusy, writeStale, writeFailed, disagreeClosed, disagreeMatched, reviewQueued, reviewShadow, reviewRank, reviewOther atomic.Int64
	eligible, exact, similar, paired, sibling, abstain, agree, disagree                                                      atomic.Int64
	weak, medium, strong, belowFloor                                                                                         atomic.Int64
	observed, matched, fast, slow, failed, stored, withdrawn, strengthened                                                   atomic.Int64
}

func appendShadowCounts(dst map[string]int64) {
	dst["learningShadowWriteAttempts"] = shadowCounts.writeAttempts.Load()
	dst["learningShadowWriteCommitted"] = shadowCounts.writeCommitted.Load()
	dst["learningShadowWriteNoop"] = shadowCounts.writeNoop.Load()
	dst["learningShadowWriteWorkerBusy"] = shadowCounts.writeWorkerBusy.Load()
	dst["learningShadowWriteConnectionBusy"] = shadowCounts.writeConnectionBusy.Load()
	dst["learningShadowWriteStateBusy"] = shadowCounts.writeStateBusy.Load()
	dst["learningShadowWriteBudget"] = shadowCounts.writeBudget.Load()
	dst["learningShadowWriteViewChanged"] = shadowCounts.writeViewChanged.Load()
	dst["learningShadowWriteBaseChanged"] = shadowCounts.writeBaseChanged.Load()
	dst["learningShadowWriteIneligible"] = shadowCounts.writeIneligible.Load()
	dst["learningShadowWriteMicros"] = shadowCounts.writeMicros.Load()
	dst["learningShadowWriteWithinOne"] = shadowCounts.writeWithinOne.Load()
	dst["learningShadowWriteWithinFive"] = shadowCounts.writeWithinFive.Load()
	dst["learningShadowWriteWithinTwenty"] = shadowCounts.writeWithinTwenty.Load()
	dst["learningShadowWriteOverTwenty"] = shadowCounts.writeOverTwenty.Load()
	dst["learningShadowWriteRows"] = shadowCounts.writeRows.Load()
	dst["learningShadowWriteDroppedRows"] = shadowCounts.writeDroppedRows.Load()
	dst["learningShadowWriteVetoDropped"] = shadowCounts.writeVetoDropped.Load()
	dst["learningShadowRecoveryQueued"] = shadowCounts.recoveryQueued.Load()
	dst["learningShadowRecoveryCommitted"] = shadowCounts.recoveryCommitted.Load()
	dst["learningShadowWriteBusy"] = shadowCounts.writeBusy.Load()
	dst["learningShadowWriteStale"] = shadowCounts.writeStale.Load()
	dst["learningShadowWriteFailed"] = shadowCounts.writeFailed.Load()
	dst["learningShadowDisagreeClosed"] = shadowCounts.disagreeClosed.Load()
	dst["learningShadowDisagreeMatched"] = shadowCounts.disagreeMatched.Load()
	dst["learningShadowReviewQueued"] = shadowCounts.reviewQueued.Load()
	dst["learningShadowReviewShadow"] = shadowCounts.reviewShadow.Load()
	dst["learningShadowReviewRank"] = shadowCounts.reviewRank.Load()
	dst["learningShadowReviewOther"] = shadowCounts.reviewOther.Load()
	dst["learningShadowEligible"] = shadowCounts.eligible.Load()
	dst["learningShadowExact"] = shadowCounts.exact.Load()
	dst["learningShadowSimilar"] = shadowCounts.similar.Load()
	dst["learningShadowPaired"] = shadowCounts.paired.Load()
	dst["learningShadowSibling"] = shadowCounts.sibling.Load()
	dst["learningShadowAbstain"] = shadowCounts.abstain.Load()
	dst["learningShadowBelowFloor"] = shadowCounts.belowFloor.Load()
	dst["learningShadowWeak"] = shadowCounts.weak.Load()
	dst["learningShadowMedium"] = shadowCounts.medium.Load()
	dst["learningShadowStrong"] = shadowCounts.strong.Load()
	dst["learningShadowAgree"] = shadowCounts.agree.Load()
	dst["learningShadowDisagree"] = shadowCounts.disagree.Load()
	dst["learningShadowObserved"] = shadowCounts.observed.Load()
	dst["learningShadowMatched"] = shadowCounts.matched.Load()
	dst["learningShadowFast"] = shadowCounts.fast.Load()
	dst["learningShadowSlow"] = shadowCounts.slow.Load()
	dst["learningShadowFailed"] = shadowCounts.failed.Load()
	dst["learningShadowStored"] = shadowCounts.stored.Load()
	dst["learningShadowWithdrawn"] = shadowCounts.withdrawn.Load()
	dst["learningShadowStrengthened"] = shadowCounts.strengthened.Load()
}

type openingKeys struct{ exact, similar string }

// Network similarity is a separate namespace. Even identical bits cannot
// satisfy a strict lookup. Limit learning to authorized MATCH directions.
func openingLookup(k runtimeEnhancementLearningKey, q RuntimeEnhancementTargetQuery, now int64) openingKeys {
	var keys openingKeys
	n, s := k.Scope.Network, k.Scope
	if k.Target.Protocol != routing.TargetTCP || k.Target != q.Target.Identity ||
		q.Target.DNSValidUntilUnixMS != 0 && q.Target.DNSValidUntilUnixMS <= now || k.DNSContextID == "" ||
		n.DNSEpoch == 0 || s.ProfileID == "" || s.Lineage == "" || !validConfigurationRevision(s.ConfigurationRevision) ||
		!validConfigurationRevision(s.RecordSHA256) {
		return keys
	}
	family := speedPriorFamily(k, q.SpeedDestination)
	if family == "" {
		return keys
	}
	strict, similar := n.StableUnderlaySHA256, environmentFor(n)
	if strict == "" && similar == "" {
		return keys
	}
	original, paths := interactionBranches(q)
	if original == "" {
		return keys
	}
	base := speedPriorHash([]any{"opening-v1", s.ProfileID, s.Lineage, s.ConfigurationRevision, s.RecordSHA256, s.ScopeSHA256, s.CollectionEpoch, s.SlotEpoch, n.PolicySHA256,
		n.Transport, n.Metered, n.IPv4Available, n.IPv6Available, k.RuleSpace, k.RuleFingerprint, k.BindingOrdinal, k.RuleProviderSemanticSHA256, k.OriginalAdapter,
		k.AutomaticGroupSHA256, k.CandidateWindow, k.Target, family, original, paths})
	if validConfigurationRevision(strict) {
		keys.exact = speedPriorHash([3]string{"strict", base, strict})
	}
	if similar != "" {
		keys.similar = speedPriorHash([3]string{"environment", base, similar})
	}
	return keys
}

func (p *runtimeEnhancementTargetLearner) mayObserveOpening(l *RuntimeEnhancementExecutionLease, k runtimeEnhancementLearningKey, q RuntimeEnhancementTargetQuery) bool {
	if p.core == nil || l == nil || l.private == nil || k.Target.Protocol != routing.TargetTCP || !p.collection.private.planning.Behavior.PrefersInteraction() {
		return false
	}
	b := &l.private.binding
	return b.allowsTLSHelloRace(p.collection.private.planning.Behavior) && b.permitsFallbackComparison(q) &&
		p.collection.private.catalog.matchedProfileFallback(q) && p.collection.private.catalog.shortExplorationAllowed(l, q) &&
		speedBranches(q, b.Permissions) && scopedTransferControlEnabled(p.collection.private.store, k.Scope.ProfileID, k.Target)
}

// A terminal of the exact raced stream is mandatory for the first observation.
// A later independent serial delivery may reinforce availability only. A new
// race must come from a different response comparison window. Neither slides
// expiry. Failures, stalls and opposite wins withdraw old support.
func (r *openingPrior) revise(e *runtimeEnhancementTargetLearningEntry, events map[routing.TargetObservation]bool,
	k runtimeEnhancementLearningKey, q RuntimeEnhancementTargetQuery, key string, now int64, ctx context.Context) *openingPrior {
	if r != nil && r.expires <= now {
		r = nil
	}
	orig := e.candidateIndex(q.OriginalCandidateIdentity)
	if orig < 0 {
		return nil
	}
	race := e.lastTLSHelloRace
	var racedSample *runtimeScopedResponseStart
	var retained [maxResponseStartsPerCandidate]*runtimeScopedResponseStart
	samples := retained[:0]
	// Negative outcomes need not be independent from a positive sample.
	// In particular, an older socket may report a failure after the win.
	var veto int64
	var winner string
	var since int64
	if r != nil {
		winner, since = r.winner, r.observed
	} else if race != nil {
		idx := e.candidateIndex(race.WinnerCandidateIdentity)
		if idx < 0 {
			return nil
		}
		winner, since = e.candidates[idx].SemanticSHA256, race.ObservedAtUnixMS
	} else {
		return nil
	}
	for event, ok := range events {
		if !ok || event.Source != routing.TargetEvidencePassive || event.Target.Identity != k.Target || event.Key.VerificationID != "" ||
			event.ObservedAtUnixMS > now || event.ValidUntilUnixMS <= now || event.ObservedAtUnixMS < since {
			continue
		}
		idx := slices.Index(e.paths, event.Key.Path)
		if idx < 0 {
			continue
		}
		c := e.candidates[idx]
		priorWinner := c.SemanticSHA256 == winner
		if priorWinner && event.Outcome == routing.TargetEvidenceFailure {
			veto = max(veto, event.ObservedAtUnixMS)
			continue
		}
		if event.Key.Level != routing.TargetEvidenceBidirectional || event.Outcome != routing.TargetEvidenceSuccess {
			continue
		}
		raced := race != nil && race.WinnerAttemptID == event.RequestID && race.WinnerCandidateIdentity == c.Identity
		if raced && r != nil && !priorWinner {
			veto = max(veto, event.ObservedAtUnixMS)
			continue
		}
		if !priorWinner {
			continue
		}
		for i := range e.responseStarts {
			s := &e.responseStarts[i]
			if s.CandidateIdentity != c.Identity || !s.deliveredBy(&event, now) || s.ValidUntilUnixMS <= now ||
				s.interactionOriginal != q.OriginalCandidateIdentity || s.interactionFamily != q.SpeedDestination.Family ||
				s.StartedAtUnixMS < e.responseCut(c.Identity) {
				continue
			}
			// Cumulative byte crossings can span idle time and multiple
			// requests. Only a witnessed stall is negative evidence here.
			if s.postHelloClosed > 0 {
				veto = max(veto, event.ObservedAtUnixMS)
				continue
			}
			if r != nil && s.StartedAtUnixMS <= r.observed || slices.Contains(samples, s) ||
				!s.completedInteraction(q, now) || s.interactionEnd < event.ObservedAtUnixMS ||
				!scopedNativeChainCaptureCurrentWithContext(ctx, s.chain) {
				continue
			}
			if raced && (race.SecondaryCandidateIdentity != c.Identity || race.PrimaryCandidateIdentity != q.OriginalCandidateIdentity ||
				c.Direction == e.candidates[orig].Direction || race.UnansweredLeadMS <= 0 || race.PeerWaitLowerBoundMS < race.UnansweredLeadMS ||
				race.PeerWaitLowerBoundMS > 6000 || race.ObservedAtUnixMS > s.interactionEnd || race.ObservedAtUnixMS < s.StartedAtUnixMS) {
				continue
			}
			if raced {
				racedSample = s
			}
			samples = append(samples, s)
		}
	}
	if veto > 0 {
		if r == nil {
			return nil
		}
		return &openingPrior{key: key, observed: veto}
	}
	if len(samples) == 0 || r == nil && racedSample == nil {
		return nil
	}
	var next openingPrior
	if r == nil {
		next = openingPrior{key: key, profile: k.Scope.ProfileID, grant: k.Scope.RecordSHA256, target: speedPriorTargetHash(k.Target),
			winner: winner, first: racedSample.StartedAtUnixMS, expires: racedSample.StartedAtUnixMS + interactionLifetimeMS}
	} else {
		next = *r
	}
	// An asynchronous batch can contain both the winning close and later
	// serial deliveries. Order them independently of callback/map order,
	// reserving the raced interval before counting other sockets.
	slices.SortFunc(samples, func(a, b *runtimeScopedResponseStart) int {
		if order := cmp.Compare(a.StartedAtUnixMS, b.StartedAtUnixMS); order != 0 {
			return order
		}
		return cmp.Compare(a.AttemptID, b.AttemptID)
	})
	last := next.observed
	for _, s := range samples {
		if s.StartedAtUnixMS < next.first || s.StartedAtUnixMS <= last ||
			racedSample != nil && s != racedSample && s.StartedAtUnixMS <= racedSample.interactionEnd && s.interactionEnd >= racedSample.StartedAtUnixMS {
			continue
		}
		if s == racedSample && (r == nil || s.StartedAtUnixMS-next.lastRace >= responseComparisonTTLMS) {
			next.races = min(16, next.races+1)
			next.lastRace = race.ObservedAtUnixMS
			next.headStart, next.peerFloor = race.UnansweredLeadMS, race.PeerWaitLowerBoundMS
		}
		next.includeDelivery(s)
		last = s.interactionEnd
	}
	if r != nil && next == *r {
		return nil
	}
	next.observed = last
	if next.expires <= now || !next.valid() {
		return nil
	}
	return &next
}

func (r *openingPrior) includeDelivery(s *runtimeScopedResponseStart) {
	r.deliveries = min(32, r.deliveries+1)
	// Begin with an arithmetic mean. From the fourth independent delivery
	// on, keep a quarter of each new sample so both slowdowns and recoveries
	// remain visible even after the availability count saturates.
	n := min(4, r.deliveries)
	smooth := func(old, fresh int64) int64 { return (old*(n-1) + fresh + n/2) / n }
	first := int64(s.ElapsedMS)
	r.firstByte = smooth(r.firstByte, first)
	r.completion = smooth(r.completion, max(first, s.interactionEnd-s.StartedAtUnixMS))
}

// These are diagnostic bands for relative weights, not probabilities.
// After the similarity discount a single race and delivery at 23 hours
// cannot reach the floor even with ideal timings (2^(-23/6) / 16).
const (
	shadowWeightFloor  = 0.005
	shadowWeightMedium = 0.025
	shadowWeightStrong = 0.10
)

func openingWeight(age int64, rounds, deliveries int64, first, end, margin float64) float64 {
	if age < 0 || age >= interactionLifetimeMS || rounds < 1 || deliveries < rounds || first <= 0 || end < first || margin <= 0 {
		return 0
	}
	decay := math.Exp2(-float64(age) / (6 * 3600000))
	availability := float64(deliveries) / float64(deliveries+1)
	relative := float64(rounds) / float64(rounds+1) * margin / (margin + first)
	absolute := 1 / ((1 + first/promptFirstResponseMS) * (1 + end/promptExchangeMS))
	return decay * availability * relative * absolute
}

func (r *openingPrior) weight(now int64) float64 {
	if r.observed > now || r.expires <= now {
		return 0
	}
	first, margin := float64(r.firstByte), float64(r.headStart)
	base := openingWeight(now-r.lastRace, r.races, r.deliveries, first, float64(r.completion), margin)
	// The guaranteed gain is only the head start. Even if later serial
	// replies were faster, cap its relative contribution at headStart /
	// peerFloor. Never turn a cancelled socket into a measured latency.
	wait := first + margin
	return base * (wait / max(wait, float64(r.peerFloor)))
}

type shadowChoice struct {
	id     string
	weight float64
	source *atomic.Int64
}

func (v *interactionView) predictOpening(t *runtimeScopedSelectionTicket, now int64) shadowChoice {
	k, q, p := t.key, t.facts.Query, t.learner
	var best shadowChoice
	consider := func(winner string, weight float64, source *atomic.Int64) {
		if weight <= best.weight {
			return
		}
		for _, c := range q.Candidates {
			if c.SemanticSHA256 == winner && slices.Contains(t.ranked.OrderedCandidateIdentities, c.Identity) {
				best = shadowChoice{c.Identity, weight, source}
				return
			}
		}
	}
	keys := openingLookup(k, q, now)
	for i, id := range []string{keys.exact, keys.similar} {
		if r := v.openings[id]; id != "" && r != nil && r.first > p.core.openingCutoff(id) {
			weight := r.weight(now)
			if i == 0 {
				consider(r.winner, weight, &shadowCounts.exact)
			} else {
				consider(r.winner, weight/4, &shadowCounts.similar)
			}
		}
	}
	if len(v.exact) != 0 {
		if a, ok := p.interactionLookup(k, q, now, true); ok {
			weight := func(r *interactionRow) float64 {
				return openingWeight(now-r.observed, 3, 3, float64(r.fastMedian), float64(r.fastUpper), float64(r.slowLower-r.fastUpper))
			}
			if r := v.exact[a.key]; r != nil && r.usable(now, now) {
				consider(r.winner, weight(r), &shadowCounts.paired)
			} else if best.weight < shadowWeightFloor && a.service != "" {
				if winner, _ := v.corroborated(a, now, now); winner != "" {
					for _, row := range v.related[a.service] {
						if row.winner == winner && row.target != a.target && row.profile == a.profile &&
							row.grant == a.grant && row.usable(now, now) {
							consider(winner, weight(row)/8, &shadowCounts.sibling)
						}
					}
				}
			}
		}
	}
	if best.weight < shadowWeightFloor {
		// Retain only the score for counting weak evidence separately
		// from a lookup without any applicable history.
		return shadowChoice{weight: best.weight}
	}
	return best
}

func (t *runtimeScopedSelectionTicket) shadowForecast(now int64) (shadowChoice, bool) {
	if !t.historyRead.cold || len(t.ranked.OrderedCandidateIdentities) < 2 || !t.learner.mayObserveOpening(t.lease, t.key, t.facts.Query) {
		return shadowChoice{}, false
	}
	v := t.learner.core.interactions.Load()
	if v == nil || max(v.latest, v.openingLatest) > now {
		return shadowChoice{}, true
	}
	return v.predictOpening(t, now), true
}

func (t *runtimeScopedSelectionTicket) publishShadow(c shadowChoice) {
	shadowCounts.eligible.Add(1)
	if c.id == "" {
		shadowCounts.abstain.Add(1)
		if c.weight > 0 {
			shadowCounts.belowFloor.Add(1)
		}
		return
	}
	switch {
	case c.weight >= shadowWeightStrong:
		shadowCounts.strong.Add(1)
	case c.weight >= shadowWeightMedium:
		shadowCounts.medium.Add(1)
	default:
		shadowCounts.weak.Add(1)
	}
	t.shadow = c.id
	c.source.Add(1)
	if t.ranked.OrderedCandidateIdentities[0] == c.id {
		shadowCounts.agree.Add(1)
	} else {
		shadowCounts.disagree.Add(1)
	}
}

func observeShadowOutcome(a scopedAdmission) {
	if a.flow == nil {
		return
	}
	source, ok := a.w.(shortAttemptWitness)
	if !ok {
		return
	}
	ticket := source.TargetTCPSelectionTicket()
	if ticket == nil || ticket.private == nil || ticket.private.shadow == "" {
		return
	}
	f := a.w.Facts()
	if f.Kind != "transport_closed" || f.Flow != a.flow || a.flow.private.key != ticket.private.key || a.lease != ticket.private.lease || !ticket.private.shadowCounted.CompareAndSwap(false, true) {
		return
	}
	shadowCounts.observed.Add(1)
	t := ticket.private
	if len(t.ranked.OrderedCandidateIdentities) > 0 && t.shadow != t.ranked.OrderedCandidateIdentities[0] {
		shadowCounts.disagreeClosed.Add(1)
		if f.CandidateIdentity == t.shadow {
			shadowCounts.disagreeMatched.Add(1)
		}
		t.queueShadowReview(f.ObservedAtUnixMS)
	}
	if f.CandidateIdentity != ticket.private.shadow {
		return
	}
	shadowCounts.matched.Add(1)
	if f.CloseFailed && !a.flow.private.stream.timing.short {
		shadowCounts.failed.Add(1)
		return
	}
	bins := a.flow.private.stream.timing
	if bins.short && bins.first > 0 {
		if bins.first <= timingBucket(promptFirstResponseMS*time.Millisecond) && f.ObservedAtUnixMS-f.StartedAtUnixMS <= promptExchangeMS {
			shadowCounts.fast.Add(1)
		} else {
			shadowCounts.slow.Add(1)
		}
	}
}

package appservice

import (
	"cmp"
	"slices"

	"github.com/seanbao/netpilot/internal/routing"
)

// A reservation is charged durably before a reader can see it. Only a
// live, never-claimed coverage reservation may be used for another offer,
// on the identical branch, in the same window. The old evidence grants
// no new lifetime. Require a new slow source visit and re-run admission,
// including the current phase, lease, candidates, comparison and DNS.
type shortCoverageReservation struct {
	source, attempt string
	ordinal         uint16
	replaced        bool
}

// A draft belongs to one detached batch. It must not retire an unused
// reservation in the published view while waiting for the state writer.
// A failed acquisition discards these pairs along with the draft.
type coverageHandoff struct {
	prior, replacement *runtimeShortExplorationOffer
}

func (w *learningWriter) stageCoverage(prior, offer *runtimeShortExplorationOffer) {
	// A retry after a committed but withdrawn write already owns the
	// handoff. It must not retire the predecessor a second time.
	if prior != nil && offer.coverage.replaced {
		w.replacements = append(w.replacements, coverageHandoff{prior, offer})
	}
}

// Under the state writer, before the first possible durable mutation.
// Never reopen an old offer. A stale reader, cancellation, or background
// use can win while the writer queues. In that case suppress the draft.
// Once a write may have started, uncertain outcomes keep the debit spent.
func (w *learningWriter) sealCoverage() {
	for _, pair := range w.replacements {
		prior := pair.prior
		if !prior.claimedAt.CompareAndSwap(0, -1) || prior.backgroundStarted.Load() || prior.deferredAt.Load() != 0 {
			pair.replacement.claimedAt.CompareAndSwap(0, -1)
		}
	}
	w.replacements = nil
}

// This only identifies a possible source for the evidence check. A
// fresh budget, restored ledger or competing claim cannot use it.
func (o *runtimeShortExplorationOffer) unusedOpening(now int64) string {
	if o != nil && o.firstMeasurement && o.serial != nil && o.serial.openings == 1 && o.coverage.ordinal == 1 &&
		o.until <= now && o.claimedAt.Load() == 0 {
		return o.coverage.attempt
	}
	return ""
}

func (e *runtimeEnhancementTargetLearningEntry) missedCoverage(plan *shortCoverage) *runtimeShortExplorationOffer {
	o := e.shortOffer
	if o == nil || o.coverage.ordinal == 0 || plan.retry != nil || plan.budget != e.shortBudget ||
		o.original != plan.query.OriginalCandidateIdentity || o.coverage.source != plan.primary.CandidateIdentity ||
		o.issued < plan.budget.StartedUnixMS || o.until > plan.now || o.issued >= o.until ||
		o.claimedAt.Load() != 0 || o.backgroundStarted.Load() || o.deferredAt.Load() != 0 ||
		!e.nativeAuthenticated || !scopedComparisonWriteCurrent(*e) || scopedTransferChainWithdrawn(*e) ||
		plan.measure == measureNone || plan.measure != o.measure || plan.slowFloor == 0 ||
		plan.primary.StartedAtUnixMS <= o.issued || plan.primary.AttemptID == o.coverage.attempt ||
		!slices.ContainsFunc(plan.responses, func(s runtimeScopedResponseStart) bool {
			return s.AttemptID == o.coverage.attempt && sameScopedSelectionChainMetadata(s.chain.metadata, plan.primary.chain.metadata)
		}) {
		return nil
	}
	i := e.candidateIndex(o.candidate)
	if i < 0 || plan.budget.Reserved[i] != o.coverage.ordinal || e.lostCoverageRace(i, o.issued, plan.now) {
		return nil
	}
	return o
}

// Inputs are read-only. This step only chooses which remaining sample is
// useful. It cannot debit the budget, publish an offer or open a connection.
type shortCoverage struct {
	view                     *runtimeEnhancementTargetLearningView
	key                      runtimeEnhancementLearningKey
	matchedFallback          bool
	slowFloor                uint32 // fastest wait in the qualifying rounds
	paced                    *pacedVisits
	measure                  responseMeasurement
	binding                  *RuntimeEnhancementBinding
	query                    RuntimeEnhancementTargetQuery
	budget                   *runtimeShortExplorationBudget
	retry                    *runtimeShortExplorationRetry
	now                      int64
	primary                  runtimeScopedResponseStart
	responses                []runtimeScopedResponseStart
	early, directOnly        bool
	backupGroup              bool
	spaceTrials, reviewGroup bool
}

// Keep the exact qualifying receipts with the chosen index. An
// ineligible front-runner must not starve the next eligible path.
type shortCoverageSelection struct {
	index  int
	missed *runtimeShortExplorationOffer
	demand shortSerialDemand
	until  int64
}

// The learning transaction already reduced this target at the receipt
// clock. Consult the same dial/body precedence used by Rank only when
// there is a failure. A branch which cannot be claimed must not consume
// the only pending slot or block a healthy member for the whole window.
func (e *runtimeEnhancementTargetLearningEntry) coverageBlocked(target routing.TargetIdentity, now int64) uint8 {
	if !slices.ContainsFunc(e.snapshot.Records, func(r routing.TargetEvidenceRecord) bool {
		return r.Key.Target == target && r.Key.VerificationID == "" && r.Summary.ValidUntilUnixMS > now &&
			(r.Summary.State == routing.TargetEvidenceCooling || r.Summary.State == routing.TargetEvidenceDegraded)
	}) {
		return 0
	}
	health := runtimeEnhancementTargetRankHealth(routing.PathHealthSnapshot{ContextID: e.snapshot.Scope.NetworkContextID}, e.snapshot, target, now)
	var blocked uint8
	for _, row := range health.Paths {
		if shortPathFailed(row, now) {
			if i := slices.Index(e.paths, row.Path); i >= 0 {
				blocked |= 1 << uint(i)
			}
		}
	}
	return blocked
}

func (e *runtimeEnhancementTargetLearningEntry) nextShortSample(plan shortCoverage) shortCoverageSelection {
	if retry, ok := e.timeoutReview(&plan); ok {
		return retry
	}
	// Unmeasured DIRECT retains first access. A slow MATCH request then
	// prefers a clear lead or an unmeasured sibling over repeating a loss.
	// A missing result never releases its reservation.
	result := shortCoverageSelection{index: -1, missed: e.missedCoverage(&plan)}
	var best explorationChoice
	var bestCost challengerCost
	var recentSlowTrial bool
	blocked := e.coverageBlocked(plan.query.Target.Identity, plan.now)
	var discoveryDeadline int64
	var checkedDiscovery bool

	keepMeasured := plan.transitioning() || e.preserveMeasuredDelivery(&plan)
	raced := plan.backupGroup && plan.measure == measureNone && e.recentTLSRace(plan.now)
	for i, c := range e.candidates {
		if blocked&(1<<uint(i)) != 0 || plan.directOnly && c.Direction != "direct" {
			continue
		}
		if !plan.measure.dataBoundary() && e.lostCoverageRace(i, 0, plan.now) {
			continue
		}
		if raced && e.backupSerial&(1<<uint(i)) == 0 {
			continue
		}
		required := int(plan.budget.Reserved[i])
		if plan.retry != nil {
			if c.Identity != plan.retry.offer.candidate || required == 0 {
				continue
			}
			required-- // Count only prior reservations. This slot stays debited.
		} else if result.missed != nil && result.missed.candidate == c.Identity {
			required--
		}
		if c.Identity == plan.primary.CandidateIdentity || !plan.allows(c) {
			continue
		}
		if required >= shortExplorationSamples && !plan.spaceTrials {
			continue
		}
		other := scopedResponseStartSamples(*e, c.Identity, plan.now, true)
		var demand shortSerialDemand
		var until int64
		if plan.paced != nil {
			if plan.paced.missedOpening != "" && (result.missed == nil || result.missed.candidate != c.Identity) {
				continue
			}
			demand = shortSerialDemand{source: plan.primary.CandidateIdentity, attempt: plan.primary.AttemptID, cadence: plan.measure, missedOpening: plan.paced.missedOpening}
			if len(other) > 0 {
				demand.peerAttempt = other[len(other)-1].AttemptID
			}
			// Verify before ranking, using every raw receipt. Projecting
			// first would hide an intervening change of response phase.
			if len(other) == 0 && checkedDiscovery {
				until = discoveryDeadline
			} else {
				until = plan.paced.deadline(demand, other, plan.now)
				if len(other) == 0 {
					discoveryDeadline, checkedDiscovery = until, true
				}
			}
			if until <= plan.now {
				continue
			}
		} else {
			other = plan.measure.comparable(other)
		}
		n := len(other)
		// There is only one pending offer. A discovery published just
		// before the third original receipt can block a paid confirmation
		// for the entire cross-target cooldown. Collect the missing
		// original on the ordinary path instead. This neither reserves
		// the peer nor confirms it: the next receipt must qualify again.
		if plan.early && plan.backupGroup && plan.measure == measureNone && required == 1 && n == 1 &&
			len(plan.responses) == shortExplorationSamples-1 && plan.responses[len(plan.responses)-1].AttemptID == plan.primary.AttemptID &&
			plan.confirmationEvidence(other) != 0 {
			return shortCoverageSelection{index: -1}
		}
		// An opaque reply is weak evidence. Do not keep spending a full
		// request on the same peer when even its best arrival did not help.
		// A different phase, real failure or positive confirmation is independent.
		if plan.measure.isBurst() && plan.retry == nil && n > 0 && !worthBurstRetry(other, plan.slowFloor, plan.now) {
			continue
		}
		if keepMeasured && n == 0 || n < required || plan.early && (required != 0 || n != 0) || n >= shortExplorationSamples && !plan.spaceTrials {
			continue
		}
		// A configured member can be measured by ordinary traffic before a
		// different branch takes over. Count that receipt for the same
		// cooldown as a paid trial, never as a debit. Do not defer unseen
		// members, a recovery retry, or a first comparison of delivery.
		observedOriginal := plan.reviewGroup && !plan.measure.dataBoundary() && plan.retry == nil &&
			c.Identity == plan.query.OriginalCandidateIdentity && n > 0
		if required > 0 || observedOriginal || plan.spaceTrials && n >= shortExplorationSamples {
			current, _ := responseRegime(other)
			if deferSlowShortSample(plan.responses, current, plan.now) {
				if plan.spaceTrials && slices.ContainsFunc(current, func(v runtimeScopedResponseStart) bool { return plan.now-v.ObservedAtUnixMS < shortTrialSpacingMS }) {
					recentSlowTrial = true
				}
				continue
			}
		}
		if required >= shortExplorationSamples || n >= shortExplorationSamples {
			continue
		}
		choice := plan.sampleOrder(c, other)
		cost := challengerUnknown
		if choice.priority == exploreNew && n == 0 && plan.retry == nil && plan.matchedFallback && !plan.measure.dataBoundary() {
			cost = plan.view.untriedCost(plan.key, plan.query, c, plan.now)
		}
		if result.index < 0 || choice.before(best) || choice == best && cost.preferableTo(bestCost) {
			bestCost = cost
			result.index, best = i, choice
			result.demand, result.until = demand, until
		}
	}
	// Do not spend the rest of a fast burst on unknown relays or clearly
	// trailing confirmations. A competitive measurement, first DIRECT
	// sample, retry and genuine pre-business fallback are never deferred.
	if recentSlowTrial && best.space {
		result.index = -1
	}
	return result
}

// A measured member can become the serving path while the configured
// branch stays unchanged. Validate both endpoints against that branch.
// A backup can compare siblings only within the reviewed set.
func (b *RuntimeEnhancementBinding) pacedSource(q RuntimeEnhancementTargetQuery, id string) bool {
	return slices.ContainsFunc(q.Candidates, func(c routing.ScopedNativeRankCandidate) bool {
		return c.Identity == id && (id == q.OriginalCandidateIdentity || b.allowsShortCandidate(q, c))
	})
}

func (b *RuntimeEnhancementBinding) allowsPaced(q RuntimeEnhancementTargetQuery, source string, c routing.ScopedNativeRankCandidate) bool {
	if source == q.OriginalCandidateIdentity {
		return b.allowsShortCandidate(q, c)
	}
	return b.allowsRecheck(q, source, c)
}

func (p *shortCoverage) allows(c routing.ScopedNativeRankCandidate) bool {
	if p.paced != nil {
		return p.binding.allowsPaced(p.query, p.primary.CandidateIdentity, c)
	}
	return p.binding.allowsCoverage(p.query, p.primary.CandidateIdentity, c, p.measure)
}

// A download may save substantial time even if its first block does not
// arrive twice as fast. Confirm that lead before sampling every sibling.
// This only orders already permitted visits. It cannot buy a measurement
// or publish a timing prior. Use the fastest of the last three independent
// serving rounds and the slowest of the peer's one or two actual deliveries.
// A useful lead saves at least 100 ms and one third of that wait.
// A fast handshake or a single slow current result cannot establish it.
func deliveryLead(samples []runtimeScopedResponseStart, primary, peer uint32, now int64) bool {
	if peer == 0 || peer >= primary || primary-peer < promptFirstResponseMS || 3*uint64(peer) > 2*uint64(primary) {
		return false
	}
	for _, s := range samples {
		if s.ElapsedMS == 0 || s.ObservedAtUnixMS > now || now-s.ObservedAtUnixMS >= shortSlowRetryMS {
			return false
		}
	}
	// The proposal needs a separate trial of this peer, not another
	// copy of the same burst. Callers own these detached samples.
	slices.SortFunc(samples, func(a, b runtimeScopedResponseStart) int { return cmp.Compare(a.StartedAtUnixMS, b.StartedAtUnixMS) })
	return responseRounds(samples, nil) == len(samples)
}

// A confirmed path is eligible for review as soon as we have the normal
// three independent responses after its final paid visit. Use actual close
// times when available. Overlapping reads count as a single serving round.
// Rows are already filtered for the current carrier, epoch and freshness.
func confirmedWindowComplete(rows []runtimeScopedResponseStart, paidAt int64) bool {
	if paidAt <= 0 || len(rows) < shortExplorationSamples || len(rows) > maxResponseStartsPerCandidate {
		return false
	}
	// Project the intervals alone. Never reorder the caller's rows.
	type interval struct{ begin, end int64 }
	var buf [maxResponseStartsPerCandidate]interval
	intervals := buf[:0]
	for i := range rows {
		s := &rows[i]
		if s.explored || s.StartedAtUnixMS < paidAt || s.ElapsedMS == 0 || s.ObservedAtUnixMS < s.StartedAtUnixMS {
			continue
		}
		intervals = append(intervals, interval{s.StartedAtUnixMS, max(s.ObservedAtUnixMS, s.interactionEnd, s.shortObserved, s.StartedAtUnixMS+1)})
	}
	slices.SortFunc(intervals, func(a, b interval) int { return cmp.Compare(a.begin, b.begin) })
	rounds := 0
	var end int64
	for _, span := range intervals {
		if span.begin >= end {
			rounds++
		}
		end = max(end, span.end)
	}
	return rounds >= shortExplorationSamples
}

func allDeliveredTrials(rows []runtimeScopedResponseStart) bool {
	for _, r := range rows {
		if !r.explored || r.ShortExchangeMS == 0 || r.ShortExchangeMS < r.ElapsedMS || r.shortObserved < r.ObservedAtUnixMS ||
			r.InitialDataMS != 0 || r.PayloadMS != 0 || r.postHelloClosed != 0 {
			return false
		}
	}
	return len(rows) != 0
}

// A lead can justify confirming an already paid measurement well before
// it is strong enough to order the peer first. Use complete exchanges for
// the challenger and the quickest first byte on the original. Require
// independent rounds, the current target and no intervening change of
// response phase. This chooses between existing authorized slots only.
func (p *shortCoverage) confirmationWait(peer []runtimeScopedResponseStart) uint32 {
	if p.early || len(p.responses) < shortExplorationSamples {
		return 0
	}
	return p.confirmationEvidence(peer)
}

// Before the full sample count this evidence may only postpone a new
// discovery. Only confirmationWait can give a measured branch priority.
func (p *shortCoverage) confirmationEvidence(peer []runtimeScopedResponseStart) uint32 {
	if !p.matchedFallback || p.retry != nil || p.spaceTrials || p.paced != nil || p.measure.dataBoundary() ||
		len(peer) == 0 || len(peer) >= shortExplorationSamples ||
		p.primary.CandidateIdentity != p.query.OriginalCandidateIdentity || len(p.query.Candidates) < 3 {
		return 0
	}
	var slow, fast trialRange
	// The newest observation can be the actual first byte that triggered
	// this offer. It gives a lower bound on delay, never a made-up close.
	// All earlier originals and every trial still require a clean finish.
	var end int64
	for i := range p.responses {
		s := &p.responses[i]
		if s.explored || s.CandidateIdentity != p.primary.CandidateIdentity || s.StartedAtUnixMS < end ||
			p.now-s.ObservedAtUnixMS >= shortSlowRetryMS || !s.interactionStart(p.query, p.now) {
			return 0
		}
		if i == len(p.responses)-1 && s.AttemptID == p.primary.AttemptID && p.measure == measureFirstReply &&
			s.interactionEnd == 0 && s.delayedClose == 0 && p.now-s.ObservedAtUnixMS <= observationFreshnessMS {
			end = s.ObservedAtUnixMS
		} else if s.completedInteraction(p.query, p.now) {
			end = s.interactionEnd
		} else {
			return 0
		}
		slow.include(s.ElapsedMS, s.ElapsedMS)
	}
	end = 0
	for i := range peer {
		s := &peer[i]
		if !s.explored || s.CandidateIdentity == p.primary.CandidateIdentity || s.StartedAtUnixMS < end ||
			!s.completedInteraction(p.query, p.now) || p.now-s.ObservedAtUnixMS >= shortSlowRetryMS ||
			s.interactionEnd > p.primary.StartedAtUnixMS || s.interactionEnd-s.StartedAtUnixMS < int64(s.ElapsedMS)-1 {
			return 0
		}
		for j := range p.responses {
			r := &p.responses[j]
			if s.AttemptID == r.AttemptID || s.StartedAtUnixMS < max(r.ObservedAtUnixMS, r.interactionEnd) && r.StartedAtUnixMS < s.interactionEnd {
				return 0
			}
		}
		end = s.interactionEnd
		fast.include(s.ElapsedMS, max(s.ElapsedMS, uint32(end-s.StartedAtUnixMS)))
	}
	if usefulConfirmation(fast.high, slow.low) && stableReplyDemand(slow.low, slow.high) {
		return fast.high
	}
	return 0
}

func (p *shortCoverage) sampleOrder(c routing.ScopedNativeRankCandidate, samples []runtimeScopedResponseStart) explorationChoice {
	if p.paced != nil && len(samples) > 0 {
		// The phase and the lead were checked before this candidate
		// entered the shortlist. Break ties by its slowest real reply.
		_, high := responseRange(samples)
		return explorationChoice{priority: exploreConfirm, wait: high}
	}
	if p.measure.dataBoundary() && len(samples) == 0 && c.Identity == p.query.OriginalCandidateIdentity && p.primary.CandidateIdentity != c.Identity {
		return explorationChoice{priority: exploreDirection}
	}
	if p.measure.dataBoundary() && len(samples) > 0 {
		_, wait := responseRange(samples)
		if deliveryLead(samples, p.slowFloor, wait, p.now) {
			return explorationChoice{priority: exploreConfirm, wait: wait}
		}
		return explorationChoice{priority: exploreRepeat, wait: wait}
	}
	if wait := p.confirmationWait(samples); wait > 0 {
		return explorationChoice{priority: exploreConfirm, wait: wait}
	}
	primary, backupGroup, reviewGroup := p.primary.ElapsedMS, p.backupGroup, p.reviewGroup
	if backupGroup {
		if len(samples) == 0 {
			return explorationChoice{priority: exploreNew}
		}
		// Very slow original, already promising backup. Complete this
		// comparison before charging a visit to another arbitrary member.
		// A single fast handshake or overlapping responses cannot qualify.
		wait := backupSampleWait(samples)
		if !p.early && len(p.responses) >= shortExplorationSamples && len(samples) < shortExplorationSamples &&
			deliveryLead(samples, primary, wait, p.now) {
			low, _ := responseRange(p.responses)
			if clearInteractionLead(int64(wait), int64(low)) && allDeliveredTrials(samples) {
				return explorationChoice{priority: exploreConfirm, wait: wait}
			}
		}
		return explorationChoice{priority: exploreRepeat, wait: wait}
	}
	if c.Direction == "direct" && (!reviewGroup || len(samples) == 0) {
		return explorationChoice{priority: exploreOpposite}
	}
	if !reviewGroup {
		// Outside a slow MATCH comparison preserve native order. Only
		// defer a proxy confirmation if even its best sample is far behind.
		pause := len(samples) == 0
		if len(samples) > 0 {
			best, _ := responseRange(samples)
			pause = best >= max(4*primary, primary+160)
		}
		return explorationChoice{priority: exploreRepeat, space: pause}
	}
	if len(samples) == 0 {
		return explorationChoice{priority: exploreNew}
	}
	_, wait := responseRange(samples)
	if wait > 0 && primary >= confirmationThreshold(wait) {
		return explorationChoice{priority: exploreConfirm, wait: wait}
	}
	// A few milliseconds of jitter must not keep buying confirmations
	// of the same peer after the serving path slows down. Among repeats
	// indistinguishable from that path, refresh the oldest result first.
	// Neither the stored wait nor the authorization or budget changes.
	if wait > 0 && primary > 0 && !meaningfulReplyLead(wait, primary) && !meaningfulReplyLead(primary, wait) {
		latest, _ := latestResponseStart(samples)
		return explorationChoice{priority: exploreRepeat, wait: primary, last: latest.ObservedAtUnixMS}
	}
	return explorationChoice{priority: exploreRepeat, wait: wait}
}

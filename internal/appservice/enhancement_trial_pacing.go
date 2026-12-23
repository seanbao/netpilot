package appservice

import (
	"context"
	"hash/maphash"
	"sync/atomic"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Network, profile, grant, rule, original path and proposed direction have
// separate windows. Rotating through members cannot multiply the budget.
// Only already authorized, naturally arriving TCP comparisons enter here.
// In particular no dial failure, TLS race, unanswered fetch, transfer,
// recheck or positive confirmation needs one of these slots.
type trialDirection struct {
	scope     trialScope
	source    routing.ScopedNativeRankCandidate
	direction string
}

type trialCadence uint8

const (
	trialUnknown trialCadence = iota
	trialCostly
	trialPromising
	trialSustained
	trialIndependent
)

// Rollout parameters are compile-time constants. Shadow evaluation executes
// the same accounting but never affects a reservation or a Rank input.
const trialShadow = false
const trialWidth = 1
const trialSpanMS = 750

// A first reply bounds an opening from below, not from above. Do not
// put it in a completed range or in the cross-target index. In particular
// it cannot make another member look costly, fast or healthy.
type trialDemand struct {
	completed     trialRange
	openingMS     uint32
	discovery     bool // One unmeasured challenger of the exact original, never a burst or recheck.
	firstExchange bool // An authenticated, completed short exchange. Not a handshake.
}

// Spending an actual request is different from racing a handshake. Compute
// headroom BEFORE reserving a seat. A cohort may veto a weak speculative
// measurement; it cannot assert that the alternative would fail. Use the
// fastest observed first byte against the full cost of the proposed path.
// With no peer price, a prompt group buys one more local observation first.
// A single slow outlier must not erase a group of prompt exchanges forever.
func (d trialDemand) deferDiscovery(source, alternative trialRange) bool {
	own := d.completed
	if !d.firstExchange || own.count == 0 || own.low == 0 || own.high < own.low ||
		own.high > promptExchangeMS || d.openingMS != 0 {
		return false
	}
	if alternative.count >= 2 {
		// Bound jitter with the actually observed spread. Repeated local
		// demand can still earn a test when the paths are too close to call.
		price := uint64(alternative.high)*2 - uint64(alternative.low)
		if price <= uint64(own.low) && meaningfulReplyLead(uint32(price), own.low) {
			return false
		}
		if meaningfulReplyLead(own.high, alternative.low) {
			return true
		}
	}
	if source.count < shortExplorationSamples-1 || source.high > promptExchangeMS {
		return false
	}
	// One responsive exchange is insufficient to move a whole request.
	// Do not pay on a return to prompt service either. Two independent,
	// consistently slower completions re-enter the normal rotation.
	return own.count == 1 || !meaningfulReplyLead(promptFirstResponseMS, own.low)
}

func (d trialDemand) pace(source, alternative trialRange) trialCadence {
	own := d.completed
	// Even an initially slow path may have a still slower alternative.
	// Require two independent receipts before narrowing a severe opening.
	// A real failure never uses this policy.
	if own.count > 0 && alternative.count >= 2 && meaningfulReplyLead(own.high, alternative.low) {
		return trialCostly
	}
	// A very slow *qualified* original already has independent admission
	// rules. Do not queue these behind unrelated weak measurements.
	if own.count > 0 && own.low >= 3*promptExchangeMS || own.count == 0 && d.openingMS >= 3*promptExchangeMS {
		return trialIndependent
	}
	if alternative.count == 0 {
		// A single target's first byte can pay for its own discovery.
		// Widen only when at least two *other* targets on the same
		// captured path have also finished slow exchanges. A faster
		// receipt on any of them vetoes the extra exposure. The seats
		// never assert that an unseen challenger will be faster.
		floor := own.low
		if floor == 0 || d.openingMS != 0 && d.openingMS < floor {
			floor = d.openingMS
		}
		if d.discovery && floor >= 2*promptExchangeMS && source.count >= shortExplorationSamples-1 && source.low >= 2*promptExchangeMS {
			return trialSustained
		}
		if own.count > 0 && source.count < 2 {
			// Keep a second chance for isolated targets, unless both
			// already completed promptly. In that case pay only once.
			if source.count == 1 && source.high <= promptExchangeMS && own.high <= promptExchangeMS {
				return trialUnknown
			}
			return trialPromising
		}
		return trialUnknown
	}
	// Even a slow peer's earliest first byte lags the original's complete
	// exchange. An in-flight opening has no known completion bound.
	if own.count > 0 && meaningfulReplyLead(own.high, alternative.low) ||
		own.count == 0 && source.count >= 2 && meaningfulReplyLead(source.high, alternative.low) {
		return trialCostly
	}
	if own.count > 0 && source.count < 2 {
		return trialPromising
	}
	// A narrow cross-site lead can relax pacing but cannot select a winner.
	// Include all jitter and never extrapolate past a faster local reply.
	low := source.low
	if own.count > 0 && (low == 0 || own.low < low) {
		low = own.low
	}
	if own.count > 0 && source.count >= 2 && meaningfulReplyLead(alternative.high, low) {
		if alternative.count >= 2 && alternative.high <= promptExchangeMS && alternative.high*2 <= low ||
			source.count >= 4 && source.high <= source.low+explorationGainMS && clearFirstDelivery(alternative.high, low) {
			return trialIndependent
		}
		return trialPromising
	}
	return trialUnknown
}

// A fixed set of atomic windows; neither wall-clock corrections nor a stream
// of rejections can move the window's end. Only salted process-local hashes
// are kept. A collision must neither share another scope's quota nor
// silently exempt a whole burst from pacing. Publish all ways in a single
// CAS. Separate probes could otherwise reserve two windows for one key
// during expiration.
type trialPacer [128]atomic.Pointer[trialSet]
type trialSet [4]*trialWindow

func (s *trialSet) find(group uint64, tick int64) (int, *trialWindow) {
	if s == nil {
		return 0, nil
	}
	free := -1
	for i, w := range s {
		if w != nil && w.group == group {
			return i, w
		}
		if w == nil {
			free = i
			continue
		}
		if w.ends <= tick && !w.cooling(tick) && (free < 0 || s[free] != nil && s[free].ends > w.ends) {
			free = i
		}
	}
	return free, nil
}

type trialWindow struct {
	group uint64
	ends  int64
	users [shortExplorationSamples]*trialSeat
	// The longer cooldown follows only an actual costly seat.
	// It can survive a window rollover but never a lost claim.
	costly                      *trialSeat
	costUntil                   int64
	priority, waiting           uint64
	priorityUntil, waitingSince int64
}

func (w *trialWindow) cooling(tick int64) bool {
	return w.costly != nil && tick < w.costUntil && w.costly.state.Load() != trialRefunded
}

// A provisional grant has exactly one terminal transition. Refunding a
// lost claim needs no bucket CAS and cannot free a newer owner's slot.
const (
	trialUnsettled uint32 = iota
	trialUsed
	trialRefunded
)

type trialSeat struct {
	owner uint64
	state atomic.Uint32
}
type trialPermit struct{ seat *trialSeat }

var trialEpoch = time.Now()

func trialTick() int64 { return time.Since(trialEpoch).Milliseconds() + 1 }

// Give the oldest unserved target first refusal in the next window. An
// absent target cannot hold a slot indefinitely. Each offer retains its
// original expiration and reservation. A failed CAS never waits on a peer.
func (p *trialPacer) reserve(group, owner uint64, tick, debt int64, pace trialCadence, width int) (trialPermit, bool) {
	var pass trialPermit
	if pace == trialIndependent {
		return pass, true
	}
	switch pace {
	case trialSustained:
		width = shortExplorationSamples
	case trialPromising:
		width = 2
	}
	if debt <= 0 || debt > tick {
		debt = tick
	}
	slot := &p[group%uint64(len(p))]
	for retry := 0; retry < 8; retry++ {
		oldSet := slot.Load()
		way, old := oldSet.find(group, tick)
		if way < 0 {
			// Saturation defers the speculative trial only. The request
			// immediately continues on its existing route.
			return pass, false
		}
		// The same admission clock and capacity apply in every window.
		// Expensive comparisons spend both an ordinary seat and a cooldown
		// for expensive trials. A previous owner's cost cannot prevent
		// a cheaper discovery after the ordinary window expires.
		next := trialWindow{group: group, ends: tick + trialSpanMS}
		if old != nil {
			if tick < old.ends-trialSpanMS {
				return pass, false // Another claimant already opened a newer window.
			}
			if tick < old.ends {
				next = *old
			} else {
				if tick-old.ends < trialSpanMS/4 && old.waiting != 0 {
					next.priority, next.priorityUntil = old.waiting, old.ends+trialSpanMS/4
				}
				if old.cooling(tick) {
					next.costly, next.costUntil = old.costly, old.costUntil
				}
			}
		}
		// Returning owners may use their own approved members, but a
		// cheap seat cannot pay for a newly expensive comparison.
		returning := false
		for i, seat := range next.users {
			if seat == nil {
				continue
			}
			state := seat.state.Load()
			if state == trialRefunded {
				next.users[i] = nil
			} else if seat.owner == owner {
				if state != trialUsed {
					return pass, false
				}
				returning = true
			}
		}
		if pace == trialCostly && next.cooling(tick) {
			return pass, next.costly.owner == owner && next.costly.state.Load() == trialUsed
		}
		if returning {
			return pass, pace != trialCostly
		}
		// Reserve exactly one seat for the oldest deferral. A late
		// arrival keeps first refusal without freezing a wider window.
		start := 0
		if next.priority != owner && next.priority != 0 && tick < next.priorityUntil {
			start = 1
		}
		index := -1
		for i := start; i < width; i++ {
			if next.users[i] == nil {
				index = i
				break
			}
		}
		if index >= 0 {
			next.users[index] = &trialSeat{owner: owner}
			if pace == trialCostly {
				next.costly, next.costUntil = next.users[index], tick+6*trialSpanMS
			}
			if start == 0 {
				next.priority = 0
			}
			if next.waiting == owner {
				next.waiting, next.waitingSince = 0, 0
			}
		} else if next.waiting == 0 || debt < next.waitingSince {
			next.waiting, next.waitingSince = owner, debt
		} else {
			return pass, false
		}
		nextSet := new(trialSet)
		if oldSet != nil {
			*nextSet = *oldSet
		}
		// Publish a copy only on a change. Refusals and repeated
		// owners can inspect a stack window without allocating it.
		published := new(trialWindow)
		*published = next
		nextSet[way] = published
		if slot.CompareAndSwap(oldSet, nextSet) {
			if index < 0 {
				return pass, false
			}
			return trialPermit{next.users[index]}, true
		}
	}
	return pass, false
}

func (p trialPermit) settle(consumed bool) {
	if p.seat == nil {
		return
	}
	state := uint32(trialRefunded)
	if consumed {
		state = trialUsed
	}
	p.seat.state.CompareAndSwap(trialUnsettled, state)
}

func (t *runtimeScopedSelectionTicket) trialTurn(v *runtimeEnhancementTargetLearningView, source, peer string, demand trialDemand, now int64, debt *atomic.Int64, consume func() bool) bool {
	q := t.facts.Query
	var a, b routing.ScopedNativeRankCandidate
	for _, c := range q.Candidates {
		switch c.Identity {
		case source:
			a = c
		case peer:
			b = c
		}
	}
	if a.Identity == "" || b.Identity == "" || t.store == nil {
		return consume()
	}
	scope := trialScopeFor(t.key, q)
	configured, candidate := t.openingProfiles(v, a, b, now)
	slow, other := configured.trialRange, candidate.trialRange
	pace := demand.pace(slow, other)
	// A favourable but aging price can still fund a comparison. It
	// cannot release the entire first wave at once. Keep the ordinary
	// path for stalls, first bytes in flight, and genuine failures.
	if demand.firstExchange && demand.completed.low < 3*promptExchangeMS && pace == trialIndependent && candidate.advantageOver(configured) < evidenceUnit/2 {
		pace = trialSustained
	}
	group := maphash.Comparable(openingSeed, trialDirection{scope, a, b.Direction})
	owner := maphash.Comparable(openingSeed, t.key) | 1
	tick := trialTick()
	var since int64
	if debt != nil {
		since = debt.Load()
	}
	// An economic deferral is not a lost seat and creates no queue
	// priority. Re-evaluate against the next immutable view, even if a
	// new receipt was published after this offer was staged.
	hold := demand.deferDiscovery(slow, other)
	var permit trialPermit
	var allow bool
	if !hold {
		permit, allow = t.store.pacer.reserve(group, owner, tick, since, pace, trialWidth)
	}
	if !allow {
		if !trialShadow {
			if debt != nil && !hold {
				debt.CompareAndSwap(0, tick)
			}
			t.paced = true
			t.pacingCost = hold || pace == trialCostly
			learningCounts.pacedDeferred.Add(1)
			return false
		}
		if !consume() {
			return false
		}
		learningCounts.pacedShadow.Add(1)
		return true
	}
	claimed := consume()
	permit.settle(claimed)
	if !claimed {
		return false
	}
	if pace == trialIndependent {
		learningCounts.pacedIndependent.Add(1)
	} else {
		learningCounts.pacedAdmitted.Add(1)
	}
	if since > 0 {
		learningCounts.pacedResumed.Add(1)
	}
	return true
}

func (t *runtimeScopedSelectionTicket) claimShort(ctx context.Context, v *runtimeEnhancementTargetLearningView, e *runtimeEnhancementTargetLearningEntry, now int64) bool {
	o := e.shortOffer
	if o.coverage.ordinal == 0 || o.recheck != nil || o.quiet != nil || o.postHello || o.confirmAttempt != "" ||
		o.measure.dataBoundary() && !o.measure.isBurst() || o.serial != nil && (o.serial.timeoutAt > 0 || o.serial.baseline != 0) {
		return o.claim(ctx, now)
	}
	source := o.coverage.source
	var own, peer trialRange
	var fastest uint32
	var opening, completedTrigger, closedTrigger bool
	for i := range e.responseStarts {
		s := &e.responseStarts[i]
		if s.StartedAtUnixMS < e.responseCut(s.CandidateIdentity) || s.ValidUntilUnixMS <= now || s.ObservedAtUnixMS > now ||
			s.postHelloClosed != 0 || s.PayloadMS != 0 || s.InitialDataMS != 0 || s.ElapsedMS == 0 ||
			now-s.ObservedAtUnixMS > shortSlowRetryMS ||
			!sameScopedSelectionChainMetadata(s.chain.metadata, t.captures[s.CandidateIdentity].metadata) {
			continue
		}
		if o.measure.isBurst() {
			if d := o.measure.waiting(*s); d > 0 {
				if s.CandidateIdentity == source && !s.explored {
					own.include(d, d)
					fastest = own.low
				}
				if s.CandidateIdentity == o.candidate {
					peer.include(d, d)
				}
			}
			continue
		}
		// A still-open or remotely finished original can bound its own
		// first reply, never a whole delivery or another target's cost.
		// A paid confirmation against that bound must not take the first
		// discovery slot away from the next destination.
		if s.CandidateIdentity == source && !s.explored && s.interactionStart(t.facts.Query, now) {
			if s.AttemptID == o.coverage.attempt && s.completedInteraction(t.facts.Query, now) {
				closedTrigger = true
			}
			if fastest == 0 || s.ElapsedMS < fastest {
				fastest = s.ElapsedMS
			}
			if s.AttemptID == o.coverage.attempt && s.ObservedAtUnixMS <= o.issued &&
				s.interactionEnd >= s.ObservedAtUnixMS && s.interactionEnd <= now {
				completedTrigger = true
			}
			// The original reservation was already issued for this
			// exact reply. Do not penalize an open keep-alive merely
			// because another site happened to obtain a quicker EOF.
			if d := o.serial; d != nil && d.openings == 1 && o.firstMeasurement && o.measure == measureFirstReply &&
				o.coverage.ordinal == 1 && source == t.facts.Query.OriginalCandidateIdentity &&
				s.AttemptID == d.attempt && s.AttemptID == o.coverage.attempt && !s.advancedBeyond(measureFirstReply) &&
				s.ObservedAtUnixMS <= o.issued && d.validOpening(s, now) {
				opening = true
			}
		}
		if s.interactionEnd > now || s.interactionEnd < s.ObservedAtUnixMS {
			continue
		}
		whole := max(s.ElapsedMS, uint32(s.interactionEnd-s.StartedAtUnixMS))
		if s.CandidateIdentity == source && !s.explored {
			own.include(s.ElapsedMS, whole)
		}
		if s.CandidateIdentity == o.candidate {
			peer.include(s.ElapsedMS, whole)
		}
	}
	if peer.count > 0 && (meaningfulReplyLead(peer.high, own.low) ||
		o.coverage.ordinal > 1 && usefulConfirmation(peer.high, fastest)) {
		return o.claim(ctx, now)
	}
	demand := trialDemand{
		completed: own,
		firstExchange: closedTrigger && o.firstMeasurement && o.coverage.ordinal == 1 &&
			source == t.facts.Query.OriginalCandidateIdentity && peer.count == 0 &&
			v != nil && v.observedAt <= now && e.currentTrialEvidence(),
		discovery: (completedTrigger || opening) && fastest >= 2*promptExchangeMS &&
			o.coverage.ordinal == 1 && source == t.facts.Query.OriginalCandidateIdentity &&
			peer.count == 0 && v != nil && v.observedAt <= now,
	}
	if opening {
		demand.openingMS = fastest
	}
	ok := t.trialTurn(v, source, o.candidate, demand, now, &o.waitSince, func() bool { return o.claim(ctx, now) })
	if !ok && t.paced && o.serial != nil && o.serial.openings > 0 {
		o.deferredAt.CompareAndSwap(0, now)
	}
	return ok
}

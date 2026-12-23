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
	completed trialRange
	openingMS uint32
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
	if own.count > 0 && source.count < 2 {
		// No broad burst: two unrelated sites keep their original chances.
		return trialPromising
	}
	if alternative.count == 0 {
		return trialUnknown
	}
	// Even a slow peer's earliest first byte lags the original's complete
	// exchange. An in-flight opening has no known completion bound.
	if own.count > 0 && meaningfulReplyLead(own.high, alternative.low) ||
		own.count == 0 && source.count >= 2 && meaningfulReplyLead(source.high, alternative.low) {
		return trialCostly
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
		if w.ends <= tick && (free < 0 || s[free] != nil && s[free].ends > w.ends) {
			free = i
		}
	}
	return free, nil
}

type trialWindow struct {
	group                       uint64
	ends                        int64
	users                       [2]*trialSeat
	priority, waiting           uint64
	priorityUntil, waitingSince int64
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
	if pace == trialPromising {
		width = 2
	}
	span := int64(trialSpanMS)
	if pace == trialCostly {
		span *= 6
	}
	if debt == 0 {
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
		var next trialWindow
		if old == nil || old.ends <= tick {
			next = trialWindow{group: group, ends: tick + span}
			if old != nil && tick-old.ends < trialSpanMS && old.waiting != 0 {
				next.priority, next.priorityUntil = old.waiting, old.ends+trialSpanMS/4
			}
		} else {
			next = *old
		}
		// Keep the original per-target caps as the only limit when a
		// single site makes progress through its approved members.
		for i, seat := range next.users {
			if seat == nil {
				continue
			}
			state := seat.state.Load()
			if state == trialRefunded {
				next.users[i] = nil
			} else if seat.owner == owner {
				return pass, state == trialUsed
			}
		}
		index := -1
		if next.priority == owner || next.priority == 0 || tick >= next.priorityUntil {
			for i := 0; i < width; i++ {
				if next.users[i] == nil {
					index = i
					break
				}
			}
		}
		if index >= 0 {
			next.users[index] = &trialSeat{owner: owner}
			next.priority = 0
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
		nextSet[way] = &next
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
	slow := v.bounds(trialPath{scope, a}, t.key.Target.Value, now, t.captures[source].metadata)
	other := v.bounds(trialPath{scope, b}, t.key.Target.Value, now, t.captures[peer].metadata)
	pace := demand.pace(slow, other)
	group := maphash.Comparable(openingSeed, trialDirection{scope, a, b.Direction})
	owner := maphash.Comparable(openingSeed, t.key) | 1
	tick := trialTick()
	var since int64
	if debt != nil {
		since = debt.Load()
	}
	permit, allow := t.store.pacer.reserve(group, owner, tick, since, pace, trialWidth)
	if !allow {
		if !trialShadow {
			if debt != nil {
				debt.CompareAndSwap(0, tick)
			}
			t.paced = true
			t.pacingCost = pace == trialCostly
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
		o.measure.dataBoundary() || o.serial != nil && (o.serial.timeoutAt > 0 || o.serial.baseline != 0) {
		return o.claim(ctx, now)
	}
	source := o.coverage.source
	var own, peer trialRange
	var fastest uint32
	var opening bool
	for i := range e.responseStarts {
		s := &e.responseStarts[i]
		if s.StartedAtUnixMS < e.responseCut(s.CandidateIdentity) || s.ValidUntilUnixMS <= now || s.ObservedAtUnixMS > now ||
			s.postHelloClosed != 0 || s.PayloadMS != 0 || s.InitialDataMS != 0 || s.ElapsedMS == 0 ||
			now-s.ObservedAtUnixMS > shortSlowRetryMS ||
			!sameScopedSelectionChainMetadata(s.chain.metadata, t.captures[s.CandidateIdentity].metadata) {
			continue
		}
		// A still-open or remotely finished original can bound its own
		// first reply, never a whole delivery or another target's cost.
		// A paid confirmation against that bound must not take the first
		// discovery slot away from the next destination.
		if s.CandidateIdentity == source && !s.explored && s.interactionStart(t.facts.Query, now) {
			if fastest == 0 || s.ElapsedMS < fastest {
				fastest = s.ElapsedMS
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
	demand := trialDemand{completed: own}
	if opening {
		demand.openingMS = fastest
	}
	ok := t.trialTurn(v, source, o.candidate, demand, now, &o.waitSince, func() bool { return o.claim(ctx, now) })
	if !ok && t.paced && o.serial != nil && o.serial.openings > 0 {
		o.deferredAt.CompareAndSwap(0, now)
	}
	return ok
}

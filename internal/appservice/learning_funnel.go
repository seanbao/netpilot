package appservice

import (
	"cmp"
	"slices"
	"sync/atomic"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Process totals only. This observer has no second index, no route identifiers
// and no way to issue a recommendation. Count a visit once at publication,
// a real adoption after its final fence and a receipt only on durable progress.
var funnel learningFunnel

type learningFunnel struct {
	tcpVisits, coldVisits, noProofVisits, restoredVisits                       atomic.Int64
	exactLookups, exactHit, sessionHit, shortHit                               atomic.Int64
	exactRanked, shortRanked, exactAdopted, sessionAdopted, shortAdopted       atomic.Int64
	historyExpired, historyPaused, historySaved, historyWithdrawn              atomic.Int64
	targetsAdded, targetsEvicted, targetsExpired, tlsRaces, tlsRepeated        atomic.Int64
	tcpClosed, closeFailed, shortClosed, shortEligible, shortNoProof           atomic.Int64
	shortOneSided, shortInsufficient, shortPaired, shortTargets, pairedTargets atomic.Int64
	first, exchange, block, payload                                            learningHistogram
}

// Only the last step of one lookup is needed. A volatile revisit may also
// follow an exact miss, hence the separate flag for an actual key lookup.
type historyRead struct {
	cold, exactLookup, exact, session, short bool
}

func (c *learningFunnel) issued(t *runtimeScopedSelectionTicket, protocol routing.TargetProtocol) {
	if protocol != routing.TargetTCP {
		return
	}
	c.tcpVisits.Add(1)
	if t.key.Scope.Network.StableUnderlaySHA256 == "" {
		c.noProofVisits.Add(1)
	}
	if t.healthReadStage == "resumed_passive_health" {
		c.restoredVisits.Add(1)
	}
	if t.historyRead.cold {
		c.coldVisits.Add(1)
	}
	if t.historyRead.exactLookup {
		c.exactLookups.Add(1)
	}
	if t.historyRead.exact {
		c.exactHit.Add(1)
	}
	if t.historyRead.session {
		c.sessionHit.Add(1)
	}
	if t.historyRead.short {
		c.shortHit.Add(1)
	}
	switch t.historyHold {
	case "history_expired":
		c.historyExpired.Add(1)
	case "history_paused":
		c.historyPaused.Add(1)
	}
	if t.ranked.Plan.ReasonCode != routing.RoutePlanReasonInteractionHistory {
		return
	}
	switch {
	case t.recentDelivery != nil:
		c.shortRanked.Add(1)
	case t.interaction != nil && !t.revisit:
		c.exactRanked.Add(1)
	}
}

func (c *learningFunnel) adopted(t *runtimeScopedSelectionTicket, lane string) {
	if lane != "rank_selected" || t.ranked.Plan.ReasonCode != routing.RoutePlanReasonInteractionHistory {
		return
	}
	switch {
	case t.recentDelivery != nil:
		c.shortAdopted.Add(1)
	case t.interaction != nil && t.revisit:
		c.sessionAdopted.Add(1)
	case t.interaction != nil:
		c.exactAdopted.Add(1)
	}
}

// Each socket's cursor records only buckets, never another copy of its
// measurements. Bucket zero means missing. Upper bounds are inclusive and
// buckets are disjoint, so adding all seven gives the measured population.
type learningHistogram [7]atomic.Int64

type timingBins struct {
	first, exchange, block, payload uint8
	short, failed, late             bool
}

func timingBucket(d time.Duration) uint8 {
	if d <= 0 {
		return 0
	}
	for i, ms := range [...]time.Duration{50, 100, 250, 500, 1000, 3000} {
		if d <= ms*time.Millisecond {
			return uint8(i + 1)
		}
	}
	return 7
}

func (b *timingBins) observe(t RuntimeEnhancementResponseStartTiming) {
	if b.first == 0 {
		b.first = timingBucket(t.Elapsed)
	}
	if b.exchange == 0 {
		b.exchange = timingBucket(t.ShortExchangeElapsed)
	}
	if b.block == 0 {
		b.block = timingBucket(t.InitialDataElapsed)
	}
	if b.payload == 0 {
		b.payload = timingBucket(t.PayloadElapsed)
	}
	b.short = b.short || t.interactionEnd > 0
	b.late = b.late || t.lateInteraction
}

func (h *learningHistogram) advance(old, next uint8) {
	if old == 0 && next > 0 {
		h[next-1].Add(1)
	}
}

func (c *learningFunnel) progress(old, next timingBins) {
	c.first.advance(old.first, next.first)
	c.exchange.advance(old.exchange, next.exchange)
	c.block.advance(old.block, next.block)
	c.payload.advance(old.payload, next.payload)
}

// Keep the two distinct-target milestones on their existing in-memory
// occurrence. Eviction, a different scope or a process restart begins a new
// occurrence. Several closes in a batch all see its final sample population.
type shortCoverageCounts struct {
	eligible, paired bool
}

func (c *learningFunnel) closed(e *runtimeEnhancementTargetLearningEntry, flow *runtimeScopedTransferFlow, now int64) {
	if flow.key.Target.Protocol != routing.TargetTCP {
		return
	}
	c.tcpClosed.Add(1)
	if flow.stream.timing.failed {
		c.closeFailed.Add(1)
		// Only a confirmed same-stream peer EOF can also qualify. The
		// raw socket error remains independently countable.
	}
	if !flow.stream.timing.short {
		return
	}
	c.shortClosed.Add(1)
	if flow.key.Scope.Network.StableUnderlaySHA256 == "" {
		c.shortNoProof.Add(1)
		return
	}
	q, p, lease := flow.facts.Query, flow.learner, flow.lease
	catalog := p.collection.private.catalog
	if p.core == nil || !p.collection.private.planning.Behavior.PrefersInteraction() ||
		!catalog.matchedProfileFallback(q) || !lease.private.binding.permitsFallbackComparison(q) ||
		!catalog.shortExplorationAllowed(lease, q) || !speedBranches(q, lease.private.binding.Permissions) ||
		speedPriorFamily(flow.key, q.SpeedDestination) == "" || !p.passiveRuleContextKnown(flow.key) {
		return
	}
	original := e.candidateIndex(q.OriginalCandidateIdentity)
	if original < 0 {
		return
	}
	peer := -1
	for i, candidate := range e.candidates {
		if candidate.Direction != e.candidates[original].Direction && lease.private.binding.allowsShortCandidate(q, candidate) {
			peer = max(peer, e.shortRounds(i, q, now))
		}
	}
	if peer >= 0 {
		c.coverage(&e.coverageCounts, e.shortRounds(original, q, now), peer)
	}
}

func (c *learningFunnel) coverage(seen *shortCoverageCounts, original, peer int) {
	c.shortEligible.Add(1)
	if !seen.eligible {
		c.shortTargets.Add(1)
		seen.eligible = true
	}
	switch {
	case min(original, peer) == 0:
		c.shortOneSided.Add(1)
	case min(original, peer) < shortExplorationSamples:
		c.shortInsufficient.Add(1)
	default:
		c.shortPaired.Add(1)
		if !seen.paired {
			c.pairedTargets.Add(1)
			seen.paired = true
		}
	}
}

// This measures sample supply only. A complete 3+3 count grants no proof
// of chain, health, separation or suitability for a persistent preference.
// Use the same independent interval rule as interactionPath without querying
// native custody a second time or combining different standby candidates.
func (e *runtimeEnhancementTargetLearningEntry) shortRounds(index int, q RuntimeEnhancementTargetQuery, now int64) int {
	type interval struct{ start, end int64 }
	var buf [maxResponseStartsPerCandidate]interval
	rows := buf[:0]
	id := e.candidates[index].Identity
	cut := e.responseCut(id)
	for i := range e.responseStarts {
		r := &e.responseStarts[i]
		if r.CandidateIdentity == id && r.StartedAtUnixMS >= cut && r.completedInteraction(q, now) && now-r.interactionEnd < shortSlowRetryMS {
			rows = append(rows, interval{r.StartedAtUnixMS, r.interactionEnd})
		}
	}
	slices.SortFunc(rows, func(a, b interval) int { return cmp.Compare(a.start, b.start) })
	var end int64
	n := 0
	for _, row := range rows {
		if row.start >= end {
			n++
		}
		end = max(end, row.end, row.start+1)
	}
	return n
}

type learningChurn struct{ added, expired, evicted, races, repeated int64 }

func (d *learningChurn) race(old, next *RuntimeEnhancementTLSHelloRace, started int64) {
	if next == nil || old == next {
		return
	}
	d.races++
	if old != nil && old.WinnerAttemptID != next.WinnerAttemptID && old.ObservedAtUnixMS < started &&
		started-old.ObservedAtUnixMS < routing.DefaultTargetEvidenceLimits().TTLMS {
		d.repeated++
	}
}

func (c *learningFunnel) publish(d learningChurn) {
	c.targetsAdded.Add(d.added)
	c.targetsExpired.Add(d.expired)
	c.targetsEvicted.Add(d.evicted)
	c.tlsRaces.Add(d.races)
	c.tlsRepeated.Add(d.repeated)
}

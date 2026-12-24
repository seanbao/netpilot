package appservice

import (
	"hash/maphash"
	"slices"

	"github.com/seanbao/netpilot/internal/routing"
)

type transportVerdict uint8

const (
	reviewNone transportVerdict = iota
	reviewHit
	reviewRaceHit
	reviewMiss
)

type transportPrediction struct {
	path             routing.ScopedNativeRankCandidate
	class            transportClass
	cost             challengerCost
	confirmed, raced bool
	until            int64
}

type transportPredictions struct {
	nodes               []transportPrediction
	common              bool
	promoted, displaced string
	through             int64
}

func (p *transportPredictions) find(id string) transportPrediction {
	if p != nil {
		for _, v := range p.nodes {
			if v.path.Identity == id {
				return v
			}
		}
	}
	return transportPrediction{}
}

// Independent short, live observations only. Repeated streams to the same
// site, concurrent pages, and old pressure before a contrary observation
// cannot accumulate a quorum. No DIRECT socket is generalized across sites.
func (v *runtimeEnhancementTargetLearningView) nodeForecast(scope trialScope, target string, path routing.ScopedNativeRankCandidate,
	chain RuntimeEnhancementTargetNativeChainMetadata, now int64) (transportPrediction, bool) {
	if v == nil || v.transport == nil || v.observedAt > now || path.Direction != "proxy" || path.Identity == "" || len(chain.AdapterChain) == 0 {
		return transportPrediction{}, false
	}
	var result transportPrediction
	var targets [8]string
	seen, checks, races := 0, 0, 0
	before := now
	for _, r := range v.transport.samples[:v.transport.count] {
		if seen == 0 && now-r.end > 20_000 {
			break
		}
		// A cheap branch check avoids repeatedly copying unrelated target
		// ledgers. Later matches still verify exact scope, chain and custody.
		if r.path.Identity != path.Identity && r.veto != path.Identity || r.until <= now || r.end > now || r.scope != scope {
			continue
		}
		if r.veto == path.Identity && r.retained(v, now) {
			break
		}
		if r.path != path || !sameScopedSelectionChainMetadata(chain, r.chain) {
			continue
		}
		if r.vetoNode() || r.review == reviewMiss {
			if r.retained(v, now) {
				break
			}
			continue
		}
		if r.target == target || r.sensor.AtUnixMS == 0 || r.sensor.AtUnixMS >= now || r.start >= r.end {
			continue
		}
		if !r.retained(v, now) {
			continue
		}
		cost := r.sensor.cost()
		if cost == challengerUnknown {
			break
		}
		if seen == 0 {
			result = transportPrediction{path: path, class: r.sensor.class(), cost: cost, until: r.end + 20_000}
		}
		if cost != result.cost || r.sensor.Family != result.class.family {
			break
		}
		if r.end >= before || r.sensor.class() != result.class || slices.Contains(targets[:seen], r.target) {
			continue
		}
		targets[seen] = r.target
		seen++
		before = r.start
		result.until = min(result.until, r.until)
		if r.review == reviewHit || r.review == reviewRaceHit {
			checks++
		}
		if r.review == reviewRaceHit {
			races++
		}
		if seen == len(targets) {
			break
		}
	}
	if seen < 3 || result.until <= now {
		return transportPrediction{}, false
	}
	if v.networkPressure(scope.key, result.class.family, now) {
		return transportPrediction{}, true
	}
	result.confirmed, result.raced = checks >= 3, races >= 3
	return result, false
}

// Compute before rank, with no probes, and freeze on this exact admission.
// Unknown sensors retain a neutral baseline. Hash bucketing keeps a control
// arm on the normal timeline, even after independent validation.
func (t *runtimeScopedSelectionTicket) forecastTransport(v *runtimeEnhancementTargetLearningView, now int64) {
	if v == nil || v.transport == nil {
		t.transport = &transportPredictions{}
		return
	}
	q := t.facts.Query
	scope := trialScopeFor(t.key, q)
	var proposals transportPredictions
	for _, path := range q.Candidates {
		if path.Direction != "proxy" {
			continue
		}
		pred, common := v.nodeForecast(scope, t.key.Target.Value, path, t.captures[path.Identity].metadata, now)
		proposals.common = proposals.common || common
		if pred.cost != challengerUnknown {
			proposals.nodes = append(proposals.nodes, pred)
		}
	}
	t.transport = &proposals
}
func (t *runtimeScopedSelectionTicket) transportPilot() bool {
	return maphash.Comparable(openingSeed, t.key)%4 != 0
}

// This is the sole proxy ordering tie-break. Both branches must already be
// authorized and untried with equal delivery cost. A previous real target
// measurement always wins. No addition to the candidate set or direction.
func (t *runtimeScopedSelectionTicket) transportPrefers(id, current string, now int64) bool {
	if t.transport == nil || !t.transportPilot() {
		return false
	}
	a, b := t.transport.find(id), t.transport.find(current)
	return a.confirmed && b.confirmed && a.cost == challengerPrompt && b.cost == challengerLate &&
		max(now, t.transport.through) < min(a.until, b.until)
}

// Recheck only a comparison that actually changed the next backup.
func (t *runtimeScopedSelectionTicket) transportOrderCurrent(v *runtimeEnhancementTargetLearningView, now int64) bool {
	p := t.transport
	if p == nil || p.promoted == "" || len(t.ranked.OrderedCandidateIdentities) < 2 || t.ranked.OrderedCandidateIdentities[1] != p.promoted {
		return true
	}
	scope := trialScopeFor(t.key, t.facts.Query)
	for _, id := range [...]string{p.promoted, p.displaced} {
		old := p.find(id)
		fresh, _ := v.nodeForecast(scope, t.key.Target.Value, old.path, t.captures[id].metadata, now)
		if now >= old.until || !fresh.confirmed || fresh.cost != old.cost || fresh.class != old.class {
			return false
		}
	}
	return true
}

func (t *runtimeScopedSelectionTicket) publishTransport() {
	p := t.transport
	if p == nil {
		return
	}
	transportTotals.eligible.Add(1)
	if p.common {
		transportTotals.common.Add(1)
	}
	if p.promoted != "" && len(t.ranked.OrderedCandidateIdentities) > 1 && t.ranked.OrderedCandidateIdentities[1] == p.promoted {
		transportTotals.reordered.Add(1)
	}
	if len(p.nodes) == 0 {
		transportTotals.abstain.Add(1)
	}
	for _, n := range p.nodes {
		if n.confirmed {
			transportTotals.confirmed.Add(1)
		}
		if n.cost == challengerPrompt {
			transportTotals.fast.Add(1)
		} else {
			transportTotals.slow.Add(1)
		}
	}
}

// Compare only with a later, separately committed short delivery on the
// predicted branch. The actual carrier alone can't prove a prediction.
// A newly observed contradiction withdraws earlier support immediately.
func reviewTransport(a scopedAdmission, r *transportRecord, v *runtimeEnhancementTargetLearningView) transportVerdict {
	if a.flow == nil || r.sensor.Terminal == "" || r.excluded {
		return reviewNone
	}
	w, ok := a.w.(shortAttemptWitness)
	if !ok {
		return reviewNone
	}
	ticket := w.TargetTCPSelectionTicket()
	if ticket == nil || ticket.private == nil {
		return reviewNone
	}
	t := ticket.private
	if t.transport == nil || t.key != r.key() || t.lease != a.lease || t.issued > r.start || a.flow.private.learner != t.learner ||
		a.flow.private.facts.AttemptID != r.sensor.AttemptID || len(t.ranked.OrderedCandidateIdentities) < 2 {
		return reviewNone
	}
	primary := t.ranked.OrderedCandidateIdentities[0]
	e := v.entries[t.key]
	race := e.lastTLSHelloRace
	paired := r.tlsRace && race != nil && race.WinnerCandidateIdentity == r.path.Identity &&
		race.WinnerAttemptID == r.sensor.AttemptID && race.PrimaryCandidateIdentity == primary &&
		race.SecondaryCandidateIdentity == t.ranked.OrderedCandidateIdentities[1] && race.ObservedAtUnixMS >= r.start && race.ObservedAtUnixMS <= r.end
	if paired && r.path.Identity != primary && t.transport.find(primary).cost == challengerPrompt {
		r.veto = primary
		transportTotals.overturned.Add(1)
	}
	pred := t.transport.find(r.path.Identity)
	if pred.cost == challengerUnknown {
		return reviewNone
	}
	if r.abnormal() || !a.flow.private.stream.timing.short || r.sensor.AtUnixMS <= 0 ||
		pred.path != r.path || pred.class != r.sensor.class() || !sameScopedSelectionChainMetadata(t.captures[r.path.Identity].metadata, r.chain) ||
		r.start >= pred.until || !e.currentTrialEvidence() {
		transportTotals.unresolved.Add(1)
		return reviewNone
	}
	for _, s := range e.completedPassive.responseStarts {
		if s.AttemptID != r.sensor.AttemptID || s.CandidateIdentity != r.path.Identity || s.interactionEnd != r.end ||
			s.ElapsedMS == 0 || s.StartedAtUnixMS < t.issued || s.StartedAtUnixMS > r.end {
			continue
		}
		fast := s.ElapsedMS <= promptFirstResponseMS && r.end-s.StartedAtUnixMS <= promptExchangeMS
		if fast != (pred.cost == challengerPrompt) {
			transportTotals.miss.Add(1)
			return reviewMiss
		}
		transportTotals.hit.Add(1)
		// A treated comparison cannot validate its own lead. Count its
		// measured delivery, but only an untouched pair may renew the timer.
		if t.transport.promoted == r.path.Identity {
			return reviewNone
		}
		if paired && fast && r.sensor.BeatWrittenDirect && r.path.Identity == primary && !(pred.raced && t.transportPilot()) {
			transportTotals.raceHit.Add(1)
			return reviewRaceHit
		}
		return reviewHit
	}
	transportTotals.unresolved.Add(1)
	return reviewNone
}

// A fresh, repeatedly validated fast proxy can keep its existing head start
// for a few more milliseconds. Only an already claimed, exact 10ms TLS race
// is eligible. Re-read the immutable view after rank and before any dial.
func (t *RuntimeEnhancementTargetSelectionTicket) TransportTLSOpening() (suggested, pilot bool) {
	if !t.SelectionPending() {
		return false, false
	}
	p := t.private
	b, plan, ids := p.opening, p.ranked.Plan, p.ranked.OrderedCandidateIdentities
	if p.transport == nil || p.siblingTiming != nil || b == nil || b.first != p.slot || b.plain.Load() || p.consumed.Load() ||
		p.raceCandidates.Load() < 2 || plan.Secondary == nil || plan.HedgeDelayMS != routing.OpeningHedgeDelayMS ||
		plan.ReasonCode != routing.RoutePlanReasonOriginalPreferred || len(ids) < 2 || ids[0] != p.facts.Query.OriginalCandidateIdentity ||
		p.observation.dataBoundary() || p.speedView != nil || p.shortOffer != nil || p.interaction != nil || p.historyHold != "" ||
		p.relatedHint != nil || p.servicePrediction != nil || p.arrivalLead || p.openingTrial || len(p.health.Health) != 0 {
		return false, false
	}
	pred := p.transport.find(ids[0])
	if !pred.raced || pred.cost != challengerPrompt {
		return false, false
	}
	q := p.facts.Query
	direct := false
	for _, c := range q.Candidates {
		if c.Identity == ids[1] && c.Direction == "direct" {
			direct = true
		}
	}
	now := p.learner.clock().UnixMilli()
	if !direct || now < p.issued || now >= min(p.until, pred.until) || !scopedTransferControlEnabled(p.learner.collection.private.store, p.key.Scope.ProfileID, p.key.Target) {
		return false, false
	}
	fresh, _ := p.learner.cache.view.Load().nodeForecast(trialScopeFor(p.key, q), p.key.Target.Value, pred.path, p.captures[ids[0]].metadata, now)
	if !fresh.raced || fresh.cost != pred.cost || fresh.class != pred.class {
		return false, false
	}
	return true, p.transportPilot()
}

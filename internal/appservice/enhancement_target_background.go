package appservice

import (
	"context"
	"slices"
	"sync/atomic"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// A comparison can only advise an existing, unspent short-request trial.
// Its lifetime, candidate and budget come from real traffic. It has no
// learning row, rank score, route preference or restart representation.
type backgroundHandshakeResult struct {
	resolved       RuntimeBackgroundResolution
	origin, family string
	issued, until  int64
	originalFaster bool
	ceilingMS      int64
}

// A synthetic address alone never identifies a dialable destination.
// The original mobile resolver receipt binds the mapping generation to a
// checked direct answer. No public descriptor can supply that authority.
type RuntimeBackgroundResolution interface {
	CurrentBackgroundPeer(RuntimeEnhancementTargetSelectionAdmissionWitness) (string, int64)
}

type RuntimeBackgroundHandshake struct {
	private *backgroundHandshake
}

type backgroundHandshake struct {
	ticket            *runtimeScopedSelectionTicket
	offer             *runtimeShortExplorationOffer
	attempt           string
	issued, until     int64
	started, finished atomic.Bool
}

// The pair spends two handshakes. A policy may tighten the independent
// process caps but cannot increase them or turn on automatic measurement.
func backgroundTimeoutMS(policy routing.CanonicalPolicySpec) int64 {
	b := policy.ProbeBudget
	if !policy.OptimizationEnabled || policy.EnforcementMode != routing.RouteEnforcementEnforce ||
		!policy.PrefersInteraction() || b.MaxConcurrent < 2 || b.MaxPerMinute < 6 {
		return 0
	}
	return min(int64(b.TimeoutMS), 2000)
}

func (RuntimeBackgroundHandshake) MarshalJSON() ([]byte, error) {
	return nil, ErrRuntimeEnhancementTargetLearning
}
func (*RuntimeBackgroundHandshake) UnmarshalJSON([]byte) error {
	return ErrRuntimeEnhancementTargetLearning
}

// A real address must be public and corroborated by DNS. A synthetic
// address may only request a scoped lookup. It never supplies an IP or
// an unbounded TTL. Neither case asserts which IP the proxy actually used.
func backgroundTarget(k runtimeEnhancementLearningKey, q RuntimeEnhancementTargetQuery, now int64) bool {
	n, d := k.Scope.Network, q.SpeedDestination
	if n.Metered || n.Transport != routing.NetworkTransportWiFi && n.Transport != routing.NetworkTransportEthernet ||
		n.AndroidNetworkGeneration == 0 || n.Generation == 0 || !validConfigurationRevision(n.StableUnderlaySHA256) ||
		k.Target != q.Target.Identity || k.Target.Kind != routing.TargetDomain || k.Target.Protocol != routing.TargetTCP ||
		k.Target.Port == 0 {
		return false
	}
	family := speedPriorFamily(k, d)
	if d.FakeIP {
		return family != "" && family == d.Family && d.OriginAddress == "" && q.Target.Source == routing.TargetSourceFakeIP &&
			q.Target.Confidence == routing.TargetConfidenceCurrentMapping && q.Target.DNSValidUntilUnixMS == 0
	}
	ip, valid := routing.PublicTargetAddress(d.OriginAddress)
	return q.Target.Source == routing.TargetSourceDNS && q.Target.Confidence == routing.TargetConfidenceCorroborated &&
		q.Target.DNSValidUntilUnixMS > now && valid && family != "" && (family == "ipv4") == ip.Is4()
}

// Do not turn an isolated request or a completed handshake race into more
// traffic. Require two real, recent slow starts, including this exact one,
// before spending a pair on a still-unobserved alternative.
func backgroundDemand(e runtimeEnhancementTargetLearningEntry, offer *runtimeShortExplorationOffer, attempt string, now int64) bool {
	if offer == nil || e.shortOffer != offer || !e.nativeAuthenticated || offer.claimedAt.Load() != 0 ||
		offer.coverage.replaced || offer.confirmAttempt != "" || offer.recheck != nil || offer.postHello || offer.quiet != nil ||
		offer.source != "" || offer.measure.dataBoundary() || now < offer.issued || now >= offer.until ||
		offer.until > e.shortCollectionDeadline(now) || e.bulkActivity != nil && now < e.bulkActivity.until ||
		e.trial != nil || e.recentTLSRace(now) || !scopedComparisonWriteCurrent(e) || scopedTransferChainWithdrawn(e) ||
		len(scopedResponseStartSamples(e, offer.candidate, now, true)) != 0 {
		return false
	}
	actual, peer := false, false
	for _, row := range scopedResponseStartSamples(e, offer.original, now, true) {
		if now-row.ObservedAtUnixMS > responseComparisonTTLMS {
			continue
		}
		if row.ElapsedMS <= promptFirstResponseMS {
			return false
		}
		if row.AttemptID == attempt {
			actual = now-row.ObservedAtUnixMS <= observationFreshnessMS
		} else if row.AttemptID != "" {
			peer = true
		}
	}
	return actual && peer
}

// One handshake pair describes only its two participants. While another
// approved path is still unknown, the ordinary discovery order is more
// valuable: deferring this offer would postpone that path as well. Consult
// only current real exchanges for the exact member, never a probe or a
// response from a previous generation of its group.
func (o *runtimeShortExplorationOffer) missingCoverage(t *runtimeScopedSelectionTicket, e *runtimeEnhancementTargetLearningEntry, now int64) bool {
	q := t.facts.Query
	if len(q.Candidates) <= 2 {
		return false
	}
	for _, c := range q.Candidates {
		if c.Identity == o.original || c.Identity == o.candidate || !t.lease.private.binding.allowsShortCandidate(q, c) {
			continue
		}
		cut := e.responseCut(c.Identity)
		chain, ok := t.captures[c.Identity]
		if !ok || !slices.ContainsFunc(e.responseStarts, func(r runtimeScopedResponseStart) bool {
			return r.CandidateIdentity == c.Identity && r.StartedAtUnixMS >= cut &&
				r.ObservedAtUnixMS > 0 && now-r.ObservedAtUnixMS < responseComparisonTTLMS &&
				r.interactionEnd >= r.ObservedAtUnixMS && r.interactionEnd <= now && r.ValidUntilUnixMS > now &&
				sameScopedSelectionChainMetadata(r.chain.metadata, chain.metadata)
		}) {
			return true
		}
	}
	return false
}

// The trusted mobile adapter can only rejoin a settled flow with its
// actual native selection. This does not renew the consumed business ticket.
// Do all source reads on the background lane, never inside a packet write.
func (t *RuntimeEnhancementTargetSelectionTicket) BackgroundHandshake(flow *RuntimeEnhancementTargetFlow) *RuntimeBackgroundHandshake {
	if t == nil || t.private == nil || !flow.TerminalSettled() {
		return nil
	}
	p, f := t.private, flow.private
	if p.learner == nil || p.lease == nil || p.lease.private == nil || f.learner != p.learner || f.lease != p.lease || f.key != p.key ||
		p.admission == nil || p.admission.Lease() != p.lease || f.trial != nil || p.shortOffer != nil || p.openingTrial || p.raceCandidates.Load() != 0 {
		return nil
	}
	b, q, a := &p.lease.private.binding, p.facts.Query, f.facts
	if !b.Permissions.AllowsBackgroundHandshake() || !sameScopedSelectionQuery(a.Query, q) ||
		a.DestinationIsFakeIP != q.SpeedDestination.FakeIP || a.DestinationIsFakeIP && a.OriginAddress != "" ||
		!a.DestinationIsFakeIP && (a.RequestedAddress == "" || a.RequestedAddress != q.SpeedDestination.OriginAddress) ||
		a.OriginAddress != "" && a.OriginAddress != a.RequestedAddress ||
		a.AttemptID == "" || a.Selection == nil || a.Selection.ActualAttemptLane != "rank_selected" ||
		a.CandidateIdentity != q.OriginalCandidateIdentity || a.Selection.SelectedCandidateIdentity != a.CandidateIdentity ||
		len(p.ranked.OrderedCandidateIdentities) == 0 || p.ranked.OrderedCandidateIdentities[0] != a.CandidateIdentity {
		return nil
	}
	view := p.learner.cache.view.Load()
	now := p.learner.clock().UnixMilli()
	if view == nil || !backgroundTarget(p.key, q, now) || !selectionViewCurrentAt(view, p.key, p.issued, now) || now < p.issued {
		return nil
	}
	entry := view.entries[p.key]
	o := entry.shortOffer
	if o == nil || o.original != a.CandidateIdentity || o.backgroundStarted.Load() ||
		!sameEnhancementLearningCandidates(q.Candidates, entry.candidates) || !backgroundDemand(entry, o, a.AttemptID, now) {
		return nil
	}
	c := p.learner.collection.private
	timeout := backgroundTimeoutMS(c.planning.Behavior)
	if timeout == 0 || q.RuleSpace != "main" || !c.catalog.matchedProfileFallback(q) ||
		!c.catalog.shortExplorationAllowed(p.lease, q) || !b.permitsFallbackComparison(q) || !speedBranches(q, b.Permissions) ||
		!scopedTransferControlEnabled(c.store, p.key.Scope.ProfileID, p.key.Target) ||
		!slices.ContainsFunc(q.Candidates, func(candidate routing.ScopedNativeRankCandidate) bool {
			return candidate.Identity == o.candidate && (candidate.Direction == "direct") != (q.OriginalAdapter == "DIRECT") &&
				b.allowsShortCandidate(q, candidate)
		}) {
		return nil
	}
	for _, h := range p.health.Health {
		if (h.Identity == o.original || h.Identity == o.candidate) && shortPathFailed(h.Health, now) {
			return nil
		}
	}
	if o.missingCoverage(p, &entry, now) {
		learningCounts.backgroundCoverage.Add(1)
		return nil
	}
	until := min(o.until, b.ValidUntilUnixMS, now+timeout)
	if !q.SpeedDestination.FakeIP {
		until = min(until, q.Target.DNSValidUntilUnixMS)
	}
	return &RuntimeBackgroundHandshake{private: &backgroundHandshake{
		ticket: p, offer: o, attempt: a.AttemptID, issued: now, until: until,
	}}
}

func (h *RuntimeBackgroundHandshake) Remaining() time.Duration {
	if h == nil || h.private == nil || h.private.finished.Load() {
		return 0
	}
	m := h.private
	now := m.ticket.learner.clock().UnixMilli()
	if now < m.issued || now >= m.until {
		return 0
	}
	return time.Duration(m.until-now) * time.Millisecond
}

func (h *RuntimeBackgroundHandshake) Pair() (RuntimeEnhancementTargetSelectionAdmissionWitness, string, string) {
	if h == nil || h.private == nil {
		return nil, "", ""
	}
	m := h.private
	return m.ticket.admission, m.offer.original, m.offer.candidate
}

// Fresh authorizations, network, DNS, policy, branch custody and committed
// learning state are all required up to and including the final read.
func (h *RuntimeBackgroundHandshake) Current(ctx context.Context) bool {
	if h == nil || h.private == nil || h.private.finished.Load() || ctx == nil || ctx.Err() != nil {
		return false
	}
	m := h.private
	p := m.ticket
	if !p.lease.CurrentWithContext(ctx) || !selectionAdmissionCurrentWithContext(ctx, p.admission) ||
		!selectionAdmissionMatches(p.admission.Facts(), p.facts) {
		return false
	}
	view := p.learner.cache.view.Load()
	now := p.learner.clock().UnixMilli()
	return view != nil && now >= m.issued && now < m.until && selectionViewCurrentAt(view, p.key, p.issued, now) &&
		scopedTransferControlEnabled(p.learner.collection.private.store, p.key.Scope.ProfileID, p.key.Target) &&
		backgroundDemand(view.entries[p.key], m.offer, m.attempt, now) && ctx.Err() == nil
}

func (t *RuntimeEnhancementTargetSelectionTicket) BackgroundHandshakeEnabled() bool {
	return t != nil && t.private != nil && t.private.lease != nil && t.private.lease.private != nil &&
		t.private.lease.private.binding.Permissions.AllowsBackgroundHandshake() &&
		t.private.facts.Query.RuleSpace == "main" && !t.private.key.Scope.Network.Metered
}

// Cheap rejection on the terminal-ack lane. Even with opt-in, a one-off
// connection or already claimed visit needs no goroutine or source read.
func (t *RuntimeEnhancementTargetSelectionTicket) BackgroundTrialPending() bool {
	if !t.BackgroundHandshakeEnabled() || t.private.learner == nil {
		return false
	}
	p := t.private
	v := p.learner.cache.view.Load()
	if v == nil {
		return false
	}
	e := v.entries[p.key]
	o := e.shortOffer
	return o != nil && o.claimedAt.Load() == 0 && !o.backgroundStarted.Load() && len(e.responseStarts) >= 2
}

func (h *RuntimeBackgroundHandshake) Start(ctx context.Context) bool {
	if !h.Current(ctx) {
		return false
	}
	// Pair with sealCoverage: either the writer observes the background
	// owner or this caller observes the retired reservation before I/O.
	o := h.private.offer
	return o.backgroundStarted.CompareAndSwap(false, true) && o.claimedAt.Load() == 0 && h.private.started.CompareAndSwap(false, true)
}

func clearHandshakeLead(left, right time.Duration) bool {
	return left > 0 && right > 0 && right <= 2*time.Second && right-left >= 80*time.Millisecond && left <= right/2
}

// A strong result may defer one outstanding exploration. It can neither
// authorize an extra visit nor install a winner. Successful application I/O
// remains necessary for all positive or negative long-term evidence.
func (h *RuntimeBackgroundHandshake) Finish(ctx context.Context, original, other time.Duration, resolved RuntimeBackgroundResolution) bool {
	if !h.Current(ctx) || !h.private.started.Load() || !h.private.finished.CompareAndSwap(false, true) {
		return false
	}
	m := h.private
	p := m.ticket
	now := p.learner.clock().UnixMilli()
	if now < m.issued || now >= m.until || m.offer.claimedAt.Load() != 0 || ctx.Err() != nil {
		return false
	}
	first := clearHandshakeLead(original, other)
	if !first && !clearHandshakeLead(other, original) {
		return false
	}
	q := p.facts.Query
	origin, until := q.SpeedDestination.OriginAddress, q.Target.DNSValidUntilUnixMS
	if q.SpeedDestination.FakeIP != (resolved != nil) {
		return false
	}
	if resolved != nil {
		origin, until = resolved.CurrentBackgroundPeer(p.admission)
		ip, ok := routing.PublicTargetAddress(origin)
		if !ok || until <= now || ip.Is4() != (q.SpeedDestination.Family == "ipv4") {
			return false
		}
	}
	return m.offer.background.CompareAndSwap(nil, &backgroundHandshakeResult{
		origin: origin, family: q.SpeedDestination.Family, resolved: resolved,
		ceilingMS: (other / 2).Milliseconds(), issued: now, until: min(m.offer.until, until, now+15_000), originalFaster: first,
	})
}

// A full page can be slow even with a quick TLS handshake. Only hold the
// existing offer while recent completed interactions also beat the slow
// handshake by at least 2x. Any contradictory reply or incomplete new
// exchange releases it. The original expiry never slides with traffic.
func (m *backgroundHandshakeResult) shortBurst(e *runtimeEnhancementTargetLearningEntry, o *runtimeShortExplorationOffer, now int64) bool {
	if e == nil || e.shortOffer != o || m.ceilingMS <= 0 || !m.originalFaster || now < m.issued || now >= m.until {
		return false
	}
	completed := 0
	for i := range e.responseStarts {
		r := &e.responseStarts[i]
		if r.ValidUntilUnixMS <= now || r.ObservedAtUnixMS > now || now-r.ObservedAtUnixMS > responseComparisonTTLMS {
			continue
		}
		if r.CandidateIdentity == o.candidate {
			return false
		}
		if r.CandidateIdentity != o.original {
			continue
		}
		if r.StartedAtUnixMS <= 0 || r.interactionEnd < r.ObservedAtUnixMS || r.interactionEnd > now ||
			r.interactionEnd-r.StartedAtUnixMS > m.ceilingMS || int64(r.ElapsedMS) > m.ceilingMS {
			return false
		}
		completed++
	}
	return completed >= 2
}

func (result *backgroundHandshakeResult) live(t *runtimeScopedSelectionTicket, now int64) bool {
	if result == nil || now < result.issued || now >= result.until || !t.lease.private.binding.Permissions.AllowsBackgroundHandshake() {
		return false
	}
	q := t.facts.Query
	if q.SpeedDestination.Family != result.family || q.SpeedDestination.FakeIP != (result.resolved != nil) || !backgroundTarget(t.key, q, now) {
		return false
	}
	if result.resolved != nil {
		ip, expiry := result.resolved.CurrentBackgroundPeer(t.admission)
		return ip == result.origin && expiry >= result.until
	}
	return q.SpeedDestination.OriginAddress == result.origin
}

func (o *runtimeShortExplorationOffer) deferMeasuredTrial(t *runtimeScopedSelectionTicket, e *runtimeEnhancementTargetLearningEntry, now int64) bool {
	result := o.background.Load()
	if result == nil || !result.originalFaster || !result.live(t, now) {
		return false
	}
	if !result.shortBurst(e, o, now) || o.missingCoverage(t, e, now) {
		o.background.CompareAndSwap(result, nil)
		return false
	}
	// The other members have recent receipts. Still let a group use
	// the next discovery turn after at most one deferral.
	if len(t.facts.Query.Candidates) != 2 && !o.background.CompareAndSwap(result, nil) {
		return false
	}
	if o.serial != nil && o.serial.openings > 0 {
		o.deferredAt.CompareAndSwap(0, now)
	}
	learningCounts.backgroundDeferred.Add(1)
	return true
}

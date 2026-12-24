package appservice

import (
	"cmp"
	"context"
	"slices"

	"github.com/seanbao/netpilot/internal/routing"
)

// One immutable projection per learner. It has no hostname, DNS answer,
// health score, TTL or executable authority. A concurrent miss computes an
// independent digest instead of waiting. The digest format remains v1.
type interactionProjection struct {
	context                runtimeEnhancementLearningKey
	original, family, base string
	candidates             []routing.ScopedNativeRankCandidate
	scope                  speedPriorScope
}

// Both identity domains use the same canonical branch list. The outer
// keys remain disjoint: one carries a stable link proof, the other every
// live generation. Never substitute a display name for branch semantics.
func interactionBranches(q RuntimeEnhancementTargetQuery) (string, []string) {
	if len(q.Candidates) < 2 || len(q.Candidates) > routing.MaxRoutePlanCandidates {
		return "", nil
	}
	var original string
	paths := make([]string, len(q.Candidates))
	for i, c := range q.Candidates {
		if !validConfigurationRevision(c.SemanticSHA256) {
			return "", nil
		}
		paths[i] = c.Direction + "/" + c.SemanticSHA256
		if c.Identity == q.OriginalCandidateIdentity {
			original = paths[i]
		}
	}
	slices.Sort(paths)
	return original, paths
}

func (p *runtimeEnhancementTargetLearner) interactionProjection(k runtimeEnhancementLearningKey, q RuntimeEnhancementTargetQuery, family string) *interactionProjection {
	k.Target.Value = ""
	prior := p.interactionScope.Load()
	if prior != nil && prior.context == k && prior.family == family && prior.original == q.OriginalCandidateIdentity && slices.Equal(prior.candidates, q.Candidates) {
		return prior
	}
	scope, ok := speedScope(k)
	if !ok {
		return nil
	}
	original, paths := interactionBranches(q)
	if original == "" {
		return nil
	}
	s := k.Scope
	base := speedPriorHash([]any{"interaction-v1", scope.profile, scope.lineage, scope.revision, scope.network,
		s.RecordSHA256, s.ScopeSHA256, s.CollectionEpoch, s.SlotEpoch, s.Network.PolicySHA256,
		k.RuleSpace, k.RuleFingerprint, k.BindingOrdinal, k.RuleProviderSemanticSHA256, k.OriginalAdapter,
		k.AutomaticGroupSHA256, k.CandidateWindow, k.Target.Protocol, k.Target.Port, family, original, paths})
	next := &interactionProjection{context: k, original: q.OriginalCandidateIdentity, family: family, base: base, candidates: slices.Clone(q.Candidates), scope: scope}
	p.interactionScope.CompareAndSwap(prior, next)
	return next
}

// Reuse only across freshly admitted occurrences of the same rule, consent,
// physical link and concrete set of paths. Process-local names may rotate.
// The address used by a previous socket is never a destination for a new one.
func (p *runtimeEnhancementTargetLearner) interactionLookup(k runtimeEnhancementLearningKey, q RuntimeEnhancementTargetQuery, now int64, related bool) (interactionKeys, bool) {
	if k.Target.Protocol != routing.TargetTCP || k.Target != q.Target.Identity ||
		q.Target.DNSValidUntilUnixMS > 0 && q.Target.DNSValidUntilUnixMS <= now ||
		len(q.Candidates) < 2 || len(q.Candidates) > routing.MaxRoutePlanCandidates {
		return interactionKeys{}, false
	}
	family := speedPriorFamily(k, q.SpeedDestination)
	if family == "" {
		return interactionKeys{}, false
	}
	ref := p.interactionProjection(k, q, family)
	if ref == nil {
		return interactionKeys{}, false
	}
	base, scope := ref.base, ref.scope
	s := k.Scope
	keys := interactionKeys{profile: scope.profile, grant: s.RecordSHA256, target: speedPriorTargetHash(k.Target)}
	keys.key = speedPriorHash([2]string{base, keys.target})
	// Serial decisions with no standby queue need only the exact comparison.
	if !related {
		return keys, true
	}
	// Use the existing private suffix, fake-IP, address and CNAME checks.
	// No shared exit or plain IP prefix may stand in for a DNS identity.
	if k.Target.Kind == routing.TargetDomain {
		service, alias := speedDomainNames(k.Target, q.SpeedDestination, q.Target.DNSValidUntilUnixMS, now)
		if service != "" {
			keys.service = speedPriorHash([2]string{base, speedTierHash(routing.SpeedPriorRegistrable, service, k.Target, family)})
		}
		if alias != "" {
			keys.alias = speedPriorHash([2]string{base, speedTierHash(routing.SpeedPriorCNAME, alias, k.Target, family)})
			keys.aliasUntil = q.Target.DNSValidUntilUnixMS
		}
	} else if q.SpeedDestination.OriginAddress == k.Target.Value && !q.SpeedDestination.FakeIP {
		shared := speedLookupKeys(k, scope, q.SpeedDestination, 0, now, "", false)
		if prefix := shared[routing.SpeedPriorPrefix].hash; prefix != "" {
			keys.service = speedPriorHash([2]string{base, prefix})
		}
	}
	return keys, true
}

// Each side is a conservative interval. A clean small stream has returned
// its first byte by the lower bound and closed by the upper bound. We do not
// treat a server handshake or a proxy ACK as completion of a page.
type interactionBounds struct {
	earliest, latest, aliasUntil        int64
	first, medianFirst, medianEnd, last uint32
	aliasValid                          bool
}

func interactionPath(ctx context.Context, e *runtimeEnhancementTargetLearningEntry, proof routing.TargetEvidenceSnapshot, q RuntimeEnhancementTargetQuery, i, required int, now int64) (interactionBounds, bool) {
	if i < 0 || i >= len(e.candidates) || i >= len(e.paths) || required < shortExplorationSamples-1 || required > shortExplorationSamples {
		return interactionBounds{}, false
	}
	id, path := e.candidates[i].Identity, e.paths[i]
	if required == shortExplorationSamples && !scopedProxySetupPathHealthy(proof, q.Target.Identity, path, now) {
		return interactionBounds{}, false
	}
	var tmp [maxResponseStartsPerCandidate]runtimeScopedResponseStart
	rows := tmp[:0]
	for j := range e.responseStarts {
		r := &e.responseStarts[j]
		if r.CandidateIdentity != id || r.StartedAtUnixMS < e.responseCut(id) || r.ValidUntilUnixMS <= now ||
			r.interactionEnd <= 0 || r.interactionEnd > now || now-r.interactionEnd >= shortSlowRetryMS ||
			r.interactionOriginal != q.OriginalCandidateIdentity || r.interactionFamily != q.SpeedDestination.Family ||
			r.ObservedAtUnixMS > r.interactionEnd || r.interactionEnd < r.StartedAtUnixMS || r.ElapsedMS == 0 ||
			r.postHelloClosed != 0 || r.InitialDataMS != 0 || r.PayloadMS != 0 {
			continue
		}
		if len(rows) >= len(tmp) {
			return interactionBounds{}, false
		}
		rows = append(rows, *r)
		rows[len(rows)-1].ObservedAtUnixMS = r.interactionEnd
	}
	if len(rows) < required || required < shortExplorationSamples && len(rows) != required {
		return interactionBounds{}, false
	}
	slices.SortFunc(rows, func(a, b runtimeScopedResponseStart) int { return cmp.Compare(a.StartedAtUnixMS, b.StartedAtUnixMS) })
	var cuts [maxResponseStartsPerCandidate + 1]int
	n := responseRounds(rows, cuts[:])
	if n < required {
		return interactionBounds{}, false
	}
	// Overlap counts as one observation. Keep both extremes, including a
	// slower sibling in a busy burst. A receipt must have been qualified by
	// the exact original request, not merely by an unrelated healthy dial.
	b := interactionBounds{aliasValid: true, aliasUntil: q.Target.DNSValidUntilUnixMS}
	// The bulk ledger may have no capture for a small stream. Its response
	// receipt owns the actual chain. Require one current generation across
	// all rounds and agreement with any independently retained bulk chain.
	chain := rows[cuts[n-required]].chain
	if prior, ok := e.chainCaptures[id]; ok && !sameScopedSelectionChainMetadata(prior.metadata, chain.metadata) {
		return interactionBounds{}, false
	}
	var starts, ends [shortExplorationSamples]uint32
	for round := range required {
		index := n - required + round
		for _, r := range rows[cuts[index]:cuts[index+1]] {
			if required < shortExplorationSamples && !r.explored || !qualifiedInteraction(proof, path, r, now) || !scopedNativeChainCaptureCurrentWithContext(ctx, r.chain) ||
				!sameScopedSelectionChainMetadata(r.chain.metadata, chain.metadata) {
				return interactionBounds{}, false
			}
			if b.earliest == 0 {
				b.earliest = r.StartedAtUnixMS
			}
			b.aliasValid = b.aliasValid && r.interactionAlias == q.SpeedDestination.TerminalCNAME
			b.aliasUntil = min(b.aliasUntil, r.interactionDNSUntil)
			b.latest = max(b.latest, r.interactionEnd)
			if starts[round] == 0 || r.ElapsedMS < starts[round] {
				starts[round] = r.ElapsedMS
			}
			ends[round] = max(ends[round], r.ElapsedMS, uint32(r.interactionEnd-r.StartedAtUnixMS))
		}
	}
	slices.Sort(starts[:required])
	slices.Sort(ends[:required])
	b.first, b.medianFirst = starts[0], starts[(required-1)/2]
	b.medianEnd, b.last = ends[required/2], ends[required-1]
	return b, true
}

func qualifiedInteraction(proof routing.TargetEvidenceSnapshot, path routing.BoundPathRef, r runtimeScopedResponseStart, now int64) bool {
	return qualifiedDeliveryUntil(proof, path, r, now, r.interactionEnd)
}

func qualifiedDeliveryUntil(proof routing.TargetEvidenceSnapshot, path routing.BoundPathRef, r runtimeScopedResponseStart, now, end int64) bool {
	for _, record := range proof.Records {
		if record.Key.Path != path || record.Key.Level != routing.TargetEvidenceBidirectional || record.Key.VerificationID != "" {
			continue
		}
		for _, event := range record.Events {
			if r.deliveredBy(&event, now) && event.ObservedAtUnixMS <= end {
				return true
			}
		}
	}
	return false
}

// Reuse requires a gap beyond ordinary timing noise even between the
// winner's slowest close and the other route's fastest first byte.
func (r *interactionRow) usable(now, through int64) bool {
	if r == nil || r.observed > now || r.expires <= through || now < r.first {
		return false
	}
	return r.slowLower >= r.fastUpper+max(30, (r.fastUpper+3)/4)
}

func (r *interactionRow) decisive() bool {
	return r.slowLower >= max(2*r.fastUpper, r.fastUpper+80)
}

// Only a fully authenticated new receipt can seal or retire a preference.
// Called by the asynchronous writer after qualifying its passive observations.
func (p *runtimeEnhancementTargetLearner) confirmInteraction(ctx context.Context, k runtimeEnhancementLearningKey, q RuntimeEnhancementTargetQuery, e runtimeEnhancementTargetLearningEntry, added map[routing.TargetObservation]bool, now int64, live *runtimeEnhancementTargetLearningView) (interactionRow, bool) {
	if p.core == nil || k.Target.Protocol != routing.TargetTCP || !e.nativeAuthenticated ||
		len(e.paths) != len(e.candidates) || !sameEnhancementLearningCandidates(e.candidates, q.Candidates) ||
		!p.collection.private.catalog.matchedProfileFallback(q) || !p.collection.private.planning.Behavior.PrefersInteraction() ||
		!scopedComparisonWriteCurrent(e) || scopedTransferChainWithdrawn(e) || !scopedTransferControlEnabled(p.collection.private.store, k.Scope.ProfileID, k.Target) {
		return interactionRow{}, false
	}
	view := p.core.interactions.Load()
	candidate := e.mayRevisit(q, now)
	if view == nil || len(e.responseStarts) < 2*shortExplorationSamples && !candidate && !view.has(k.Scope.ProfileID) && len(live.revisits) == 0 {
		return interactionRow{}, false
	}
	var lease *RuntimeEnhancementExecutionLease
	for l, scope := range p.keys {
		if scope == k.Scope {
			lease = l
			break
		}
	}
	if lease == nil || !lease.private.binding.permitsFallbackComparison(q) || !speedBranches(q, lease.private.binding.Permissions) ||
		!p.collection.private.catalog.shortExplorationAllowed(lease, q) || !lease.ObservationCurrentWithContext(ctx) {
		return interactionRow{}, false
	}
	sessionOnly := k.Scope.Network.StableUnderlaySHA256 == ""
	var keys interactionKeys
	var ok bool
	if sessionOnly {
		keys, ok = p.sessionRevisitKeys(k, q, now)
	} else {
		keys, ok = p.interactionLookup(k, q, now, true)
	}
	if !ok {
		return interactionRow{}, false
	}
	var old *interactionRow
	if !sessionOnly {
		old = view.exact[keys.key]
	}
	prior := live.revisits[keys.key]
	if prior != nil {
		var next *interactionRevisit
		if old == nil {
			next = prior.afterDelivery(&e, added, now)
		}
		if next != prior {
			live.setRevisit(keys.key, next, now)
		}
	}
	if old != nil {
		for event := range added {
			if event.ObservedAtUnixMS <= old.observed || event.Outcome != routing.TargetEvidenceFailure {
				continue
			}
			for i, c := range e.candidates {
				if c.SemanticSHA256 == old.winner && e.paths[i] == event.Key.Path {
					return interactionRow{interactionKeys: keys, observed: event.ObservedAtUnixMS}, true
				}
			}
		}
		// A single contrary receipt can withdraw a lead, never promote its
		// opponent. This also works on the first request after a restart,
		// before the new session has enough samples for a fresh comparison.
		for i, c := range e.candidates {
			if c.SemanticSHA256 != old.winner {
				continue
			}
			for _, r := range e.responseStarts {
				if r.CandidateIdentity != c.Identity || r.interactionEnd <= old.observed || r.interactionEnd > now || r.ElapsedMS < old.slowLower {
					continue
				}
				for event := range added {
					if event.RequestID == r.AttemptID && event.Key.Path == e.paths[i] && event.Key.Level == routing.TargetEvidenceBidirectional &&
						event.Outcome == routing.TargetEvidenceSuccess {
						return interactionRow{interactionKeys: keys, observed: r.interactionEnd}, true
					}
				}
			}
		}
	}
	draft := candidate && old == nil && prior == nil
	if !draft && len(e.responseStarts) < 2*shortExplorationSamples || e.trial != nil || e.bulkActivity != nil && now < e.bulkActivity.until {
		return interactionRow{}, false
	}
	var snapshot routing.TargetEvidenceSnapshot
	if sessionOnly {
		if !draft || e.completedPassive == nil || len(e.responseStarts) != len(e.completedPassive.responseStarts) {
			return interactionRow{}, false
		}
		// Only the sealed in-memory receipts are eligible here. A session-only
		// draft always returns below before normal long-term comparison.
		e.responseStarts = e.completedPassive.responseStarts
		snapshot = e.completedPassive.snapshot
	} else {
		snapshot, ok = qualifiedPassiveSnapshot(k, e)
		if !ok {
			return interactionRow{}, false
		}
	}
	proof, err := runtimeEnhancementTargetEvidenceAt(snapshot, now)
	if err != nil {
		return interactionRow{}, false
	}
	if draft {
		if row := recentDelivery(ctx, k, keys, q, &lease.private.binding, &e, proof, added, now); row != nil {
			live.setRevisit(keys.key, row, now)
			learningCounts.revisitQualified.Add(1)
		}
		return interactionRow{}, false
	}
	original := e.candidateIndex(q.OriginalCandidateIdentity)
	if original < 0 {
		return interactionRow{}, false
	}
	base, ok := interactionPath(ctx, &e, proof, q, original, shortExplorationSamples, now)
	if !ok {
		return interactionRow{}, false
	}
	var best interactionRow
	for i, c := range e.candidates {
		if c.Direction == e.candidates[original].Direction || !lease.private.binding.allowsShortCandidate(q, c) {
			continue
		}
		peer, ok := interactionPath(ctx, &e, proof, q, i, shortExplorationSamples, now)
		if !ok {
			continue
		}
		fast, slow := base, peer
		winner, other := e.candidates[original].SemanticSHA256, c.SemanticSHA256
		if peer.last < base.first {
			fast, slow = peer, base
			winner, other = other, winner
		}
		r := interactionRow{interactionKeys: keys, winner: winner, other: other,
			fastMedian: fast.medianEnd, fastUpper: fast.last, slowLower: slow.first, slowMedian: slow.medianFirst,
			first: min(base.earliest, peer.earliest), observed: max(base.latest, peer.latest)}
		r.expires = r.first + interactionLifetimeMS
		if !base.aliasValid || !peer.aliasValid || min(base.aliasUntil, peer.aliasUntil) <= now {
			r.alias, r.aliasUntil = "", 0
		}
		r.aliasUntil = min(r.aliasUntil, r.expires, base.aliasUntil, peer.aliasUntil)
		if !r.valid() || !r.usable(now, now) {
			continue
		}
		if best.winner == "" || r.fastUpper < best.fastUpper || r.fastUpper == best.fastUpper && r.winner < best.winner {
			best = r
		}
	}
	// Do not slide a comparison forward on a single busy path. Require a
	// completely fresh pair to refresh an unchanged preference.
	if best.winner == "" || old != nil && (best.observed <= old.observed || best.winner == old.winner && best.first <= old.observed) {
		return interactionRow{}, false
	}
	live.setRevisit(keys.key, nil, now)
	return best, true
}

// Large shared CDNs cannot impose unbounded work on synchronous ranking.
const maxRelatedInteractions = 64

// One vote per qualified exact target, across at least two independent
// observation windows. A conflicting child vetoes the whole bucket.
func (v *interactionView) corroborated(keys interactionKeys, now, through int64) (string, int64) {
	var winner string
	supported := false
	until := int64(0)
	for _, bucket := range []string{keys.alias, keys.service} {
		if bucket == "" {
			continue
		}
		rows := v.related[bucket]
		if len(rows) > maxRelatedInteractions {
			return "", 0
		}
		count := 0
		var earliest, latest int64
		for _, r := range rows {
			if r.target == keys.target || !r.usable(now, through) || r.profile != keys.profile || r.grant != keys.grant {
				continue
			}
			end := r.expires
			if bucket == keys.alias {
				end = min(end, keys.aliasUntil, r.aliasUntil)
			}
			if end <= through {
				continue
			}
			if winner != "" && winner != r.winner {
				return "", 0
			}
			winner = r.winner
			if until == 0 {
				until = end
			}
			until = min(until, end)
			if earliest == 0 || r.observed < earliest {
				earliest = r.observed
			}
			latest = max(latest, r.first)
			count++
		}
		// A CNAME quorum must not hide a contrary service receipt or vice
		// versa. Conversely, do not add votes from overlapping buckets.
		supported = supported || count >= 3 && latest > earliest
	}
	if supported {
		return winner, until
	}
	return "", 0
}

// Pin only the two bounded buckets used to order an eligible comparison.
// A later exact result, withdrawal or change to either bucket takes priority.
// An unrelated write does not invalidate the rest of a burst.
type relatedInteractionHint struct {
	exact          *interactionRow
	keys           interactionKeys
	alias, service []*interactionRow
}

func (h *relatedInteractionHint) current(v *interactionView) bool {
	if h.exact != nil {
		return v != nil && v.exact[h.exact.key] == h.exact
	}
	return v != nil && v.exact[h.keys.key] == nil &&
		slices.Equal(v.related[h.keys.alias], h.alias) && slices.Equal(v.related[h.keys.service], h.service)
}

// Called only for an authenticated cold read. Live health and transfer
// demand keep precedence. An expired authority or comparison cannot shorten
// the setup window enough to force a fallback.
func (t *runtimeScopedSelectionTicket) applyInteraction(in *routing.ScopedNativeRankInput, through int64) {
	p, q := t.learner, t.facts.Query
	if p.core == nil || in.ProfileFallbackProtocol != routing.TargetTCP || in.PreviousRoutePlan != nil ||
		!p.collection.private.planning.Behavior.PrefersInteraction() || len(in.SpeedPriors) != 0 ||
		in.TransferCollectionPreference != nil || in.TransferTrialPreference != nil || in.TransferComparison != nil {
		return
	}
	t.historyRead.cold = true
	v := p.core.interactions.Load()
	// A single authorized standby cannot be reordered. It can still get a
	// timing suggestion on this exact cold TLS comparison in either direction.
	canTime := t.key.Target.Kind == routing.TargetDomain && in.ColdOriginalIdentity == q.OriginalCandidateIdentity &&
		len(in.Health) == 0 && t.lease.private.binding.allowsTLSHelloRace(p.collection.private.planning.Behavior)
	live := p.cache.view.Load()
	if canTime {
		if live != nil {
			_, seen := live.entries[t.key]
			canTime = !seen && live.observedAt <= in.NowUnixMS
		}
	}
	haveLive := canTime && live != nil && len(live.siblingTLS) >= 3
	haveRecent := live != nil && len(live.revisits) > 0 && live.observedAt <= in.NowUnixMS && in.ColdOriginalIdentity == q.OriginalCandidateIdentity && len(in.Health) == 0
	var endpoint endpointPrediction
	canMap := in.ColdOriginalIdentity != "" && in.ColdOriginalIdentity == q.OriginalCandidateIdentity && len(in.Health) == 0 &&
		endpoint.possible(t, live, in.NowUnixMS, through)
	if v == nil || !v.has(t.key.Scope.ProfileID) && !haveLive && !haveRecent && !canMap ||
		!p.passiveRuleContextKnown(t.key) ||
		!p.collection.private.catalog.shortExplorationAllowed(t.lease, q) || !speedBranches(q, t.lease.private.binding.Permissions) {
		return
	}
	now := in.NowUnixMS
	if v.latest > now {
		// A delayed rank may predate another writer. Only a fresh ordered
		// clock observation can retire rows, never this admission timestamp.
		p.core.observeSpeedPriorClock(p.clock)
		v = p.core.interactions.Load()
		if !v.has(t.key.Scope.ProfileID) {
			return
		}
	}
	var keys interactionKeys
	var row *interactionRow
	var ok bool
	sessionOnly := t.key.Scope.Network.StableUnderlaySHA256 == ""
	if sessionOnly {
		if !haveRecent && !canMap {
			return
		}
		keys, ok = p.sessionRevisitKeys(t.key, q, now)
	} else {
		keys, ok = p.interactionLookup(t.key, q, now, canTime || canMap || len(in.BackupChallengers) >= 2)
		if ok {
			t.historyRead.exactLookup = true
			row = v.exact[keys.key]
		}
	}
	if !ok {
		return
	}
	var short bool
	if row == nil && haveRecent {
		if r := live.revisits[keys.key]; r != nil {
			switch {
			case r.occurrence != speedPriorHash(t.key):
				t.historyHold = "history_context"
			case r.row.expires <= through:
				t.historyHold = "history_expired"
			case r.pausedAt != 0:
				t.historyHold = "history_paused"
			case r.row.usable(now, through):
				row = &r.row
				short = true
			}
		}
	}
	if sessionOnly && !short {
		if canMap && t.historyHold == "" {
			endpoint.predictInSession(t, in, v, live, keys, through)
		}
		return
	}
	var winner string
	var until int64
	if row != nil {
		if row.grant != keys.grant || row.target != keys.target || row.profile != keys.profile {
			t.historyHold = "history_context"
			return
		}
		if row.firstChoiceUntil() <= through {
			t.historyHold = "history_expired"
		}
		if !row.usable(now, through) {
			return
		}
		winner, until = row.winner, row.expires
	} else {
		if canMap && !sessionOnly && t.historyHold == "" && endpoint.predict(t, in, v, live, keys, through) {
			return
		}
		if canTime && keys.service != "" {
			// Optional evidence cannot change the plan, its expiry or
			// admission. Only the original, sealed pair may consume it.
			t.siblingTiming = t.siblingProposal(keys, v, live, now, through)
			if t.predictServiceOpening(in, through) {
				return
			}
		}
		if len(in.BackupChallengers) < 2 {
			return
		}
		winner, until = v.corroborated(keys, now, through)
	}
	if winner == "" {
		return
	}
	var original, peer, other routing.ScopedNativeRankCandidate
	for _, c := range q.Candidates {
		if c.Identity == q.OriginalCandidateIdentity {
			original = c
		}
		if c.SemanticSHA256 == winner {
			peer = c
		}
		if row != nil && c.SemanticSHA256 == row.other {
			other = c
		}
	}
	if peer.Identity == "" || original.Identity == "" {
		if row != nil {
			t.historyHold = "history_context"
		}
		return
	}
	alternate := peer
	if peer == original {
		alternate = other
	}
	if alternate.Identity == "" || alternate.Direction == original.Direction || !t.lease.private.binding.allowsShortCandidate(q, alternate) {
		if row != nil {
			t.historyHold = "history_context"
		}
		return
	}
	if row != nil && (other == original || peer == original) && row.firstChoiceUntil() > through {
		in.InteractionWinner = peer.Identity
		in.InteractionAgainst = other.Identity
		in.ValidUntilUnixMS = min(in.ValidUntilUnixMS, row.firstChoiceUntil())
		t.interaction = row
		t.revisit = short
		t.historyRead.exact, t.historyRead.session = !short, short
		return
	}
	// Older exact and independently corroborated sibling hints only move
	// a proxy already admitted to the handshake queue. No change to the
	// first carrier, trial budget, candidate set or serial order.
	if i := slices.Index(in.BackupChallengers, peer.Identity); i > 0 {
		copy(in.BackupChallengers[1:i+1], in.BackupChallengers[:i])
		in.BackupChallengers[0] = peer.Identity
		in.ValidUntilUnixMS = min(in.ValidUntilUnixMS, until)
		if row != nil {
			t.relatedHint = &relatedInteractionHint{exact: row}
		} else {
			t.relatedHint = &relatedInteractionHint{keys: keys, alias: v.related[keys.alias], service: v.related[keys.service]}
		}
	}
}

// The live budget is per candidate, including the configured baseline. A
// resumed alternative can be the only one with real responses this session.
// Three independently slow, small replies may reserve its missing opposite.
// Subsequent slots require each paid exchange to have completed well before
// even the quickest recent response. Recompute the same bound at claim time.
func (d shortSerialDemand) originalDeadline(e runtimeEnhancementTargetLearningEntry, q RuntimeEnhancementTargetQuery, now int64, pending bool) int64 {
	if d.baseline == 0 || d.baseline > shortExplorationSamples || d.source == q.OriginalCandidateIdentity ||
		!e.nativeAuthenticated || !scopedComparisonWriteCurrent(e) || scopedTransferChainWithdrawn(e) ||
		e.recentTLSRace(now) || e.bulkActivity != nil && now < e.bulkActivity.until {
		return 0
	}
	var source, original string
	for _, c := range q.Candidates {
		if c.Identity == d.source {
			source = c.Direction
		}
		if c.Identity == q.OriginalCandidateIdentity {
			original = c.Direction
		}
	}
	if source == "" || original == "" || source == original {
		return 0
	}
	rows := scopedResponseStartSamples(e, d.source, now, true)
	for i := range rows {
		rows[i].ObservedAtUnixMS = max(rows[i].ObservedAtUnixMS, rows[i].interactionEnd)
	}
	recent := recentResponseRounds(rows, d.attempt)
	if len(recent) == 0 {
		return 0
	}
	whole := func(r runtimeScopedResponseStart) bool {
		return r.interactionEnd > 0 && r.interactionEnd <= now && r.interactionEnd >= r.ObservedAtUnixMS &&
			r.interactionOriginal == q.OriginalCandidateIdentity && r.interactionFamily == q.SpeedDestination.Family &&
			r.PayloadMS == 0 && r.InitialDataMS == 0 && r.postHelloClosed == 0
	}
	for _, r := range recent {
		if !whole(r) && !(pending && r.AttemptID == d.attempt) || r.explored || r.ElapsedMS <= promptFirstResponseMS {
			return 0
		}
	}
	bound := d.deadline(recent, now)
	if bound <= now {
		return 0
	}
	peer := scopedResponseStartSamples(e, q.OriginalCandidateIdentity, now, true)
	if len(peer) != int(d.baseline)-1 {
		return 0
	}
	low, high := responseRange(recent)
	for i, r := range peer {
		if !whole(r) || !r.explored || r.interactionEnd < r.StartedAtUnixMS || r.interactionEnd >= recent[len(recent)-1].StartedAtUnixMS {
			return 0
		}
		// A restored path must meet the same paid-delivery margin as
		// ordinary coverage. Three stable arrivals can justify confirming
		// a smaller gain, even with only two authorized candidates.
		cost := max(r.ElapsedMS, uint32(r.interactionEnd-r.StartedAtUnixMS))
		if low < confirmationThreshold(cost) && !(usefulConfirmation(cost, low) && stableReplyDemand(low, high)) {
			return 0
		}
		peer[i].ObservedAtUnixMS = r.interactionEnd
		bound = min(bound, r.ValidUntilUnixMS, r.interactionEnd+responseComparisonTTLMS)
	}
	slices.SortFunc(peer, func(a, b runtimeScopedResponseStart) int { return cmp.Compare(a.StartedAtUnixMS, b.StartedAtUnixMS) })
	if responseRounds(peer, nil) != len(peer) {
		return 0
	}
	return bound
}

// A slow original has already supplied three independent receipts. If both
// paid visits to one challenger completed well before even the fastest reply
// on the original, finish that comparison with the next natural connection.
// No extra trial is minted: consume the third and final ordinary debit.
func (p *runtimeEnhancementTargetLearner) finishInteraction(e runtimeEnhancementTargetLearningEntry, f *runtimeScopedTransferFlow, x RuntimeEnhancementTargetOutcome, now, until int64) runtimeEnhancementTargetLearningEntry {
	q, o, b := x.Query, e.shortOffer, e.shortBudget
	if b == nil || len(b.Reserved) != len(e.candidates) || f.shortRetry != nil ||
		!p.collection.private.planning.Behavior.PrefersInteraction() || !p.collection.private.catalog.matchedProfileFallback(q) ||
		!f.lease.private.binding.permitsFallbackComparison(q) || !e.closedShortTrial(now) || !e.shortAttempt.answered ||
		e.shortAttempt.id != x.AttemptID || e.shortAttempt.at != x.ObservedAtUnixMS || o.original != q.OriginalCandidateIdentity ||
		o.candidate != x.CandidateIdentity || o.recheck != nil || o.measure.dataBoundary() || o.firstMeasurement ||
		!sameEnhancementLearningCandidates(q.Candidates, e.candidates) || !e.nativeAuthenticated || !scopedComparisonWriteCurrent(e) ||
		scopedTransferChainWithdrawn(e) || e.recentTLSRace(now) || e.bulkActivity != nil && now < e.bulkActivity.until {
		return e
	}
	i := e.candidateIndex(o.candidate)
	if i < 0 || b.Reserved[i] != shortExplorationSamples-1 || !f.lease.private.binding.allowsShortCandidate(q, e.candidates[i]) {
		return e
	}
	until = min(until, o.until, b.StartedUnixMS+defaultTransferDecisionTTLMS, e.confirmationUntil(context.Background(), q, o.candidate, x.AttemptID, now))
	if until <= now {
		return e
	}
	next := *b
	next.Reserved = slices.Clone(b.Reserved)
	next.Reserved[i]++
	e.shortBudget = &next
	e.shortOffer = &runtimeShortExplorationOffer{original: o.original, candidate: o.candidate, issued: now, until: until, confirmAttempt: x.AttemptID, sourceWindow: x.Windows[len(x.Windows)-1].Sequence}
	return e
}

func (e *runtimeEnhancementTargetLearningEntry) confirmationUntil(ctx context.Context, q RuntimeEnhancementTargetQuery, candidate, attempt string, now int64) int64 {
	if len(e.candidates) != len(e.paths) || e.recentTLSRace(now) || now < e.promptDirectUntil {
		return 0
	}
	original, peer := -1, -1
	for i, c := range e.candidates {
		if c.Identity == candidate {
			peer = i
		}
		if c.Identity == q.OriginalCandidateIdentity {
			original = i
		}
	}
	if original < 0 || peer < 0 || e.candidates[original].Direction == e.candidates[peer].Direction {
		return 0
	}
	until := int64(0)
	for i := range e.responseStarts {
		r := &e.responseStarts[i]
		if r.CandidateIdentity != candidate && r.CandidateIdentity != q.OriginalCandidateIdentity || r.ValidUntilUnixMS <= now {
			continue
		}
		if r.interactionEnd == 0 || r.interactionEnd > now || r.StartedAtUnixMS < e.responseCut(r.CandidateIdentity) {
			return 0
		}
		if until == 0 {
			until = r.ValidUntilUnixMS
		}
		until = min(until, r.ValidUntilUnixMS)
	}
	base, ok := interactionPath(ctx, e, e.snapshot, q, original, shortExplorationSamples, now)
	if !ok {
		return 0
	}
	other, ok := interactionPath(ctx, e, e.snapshot, q, peer, shortExplorationSamples-1, now)
	prompt := other.last <= promptFirstResponseMS && base.first >= confirmationThreshold(other.last)
	// The same conservative paid-delivery bound also orders the final
	// confirmation. The full interaction proof above is still mandatory.
	moderate := len(q.Candidates) >= 3 && usefulConfirmation(other.last, base.first) && stableReplyDemand(base.first, base.medianEnd)
	if !ok || other.latest <= base.latest || !(prompt || moderate) ||
		!slices.ContainsFunc(e.responseStarts, func(s runtimeScopedResponseStart) bool {
			return s.AttemptID == attempt && s.CandidateIdentity == candidate && s.interactionEnd == other.latest
		}) {
		return 0
	}
	return min(until, base.earliest+shortSlowRetryMS, other.earliest+shortSlowRetryMS, other.latest+responseComparisonTTLMS)
}

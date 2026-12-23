package appservice

import (
	"context"
	"maps"
	"slices"
	"sync/atomic"

	"github.com/seanbao/netpilot/internal/routing"
)

// A fresh QUIC Initial can take a different route on the next association.
// Never race a datagram or change an existing socket. The ordinary Rank
// result owns eligibility, permissions, availability and transfer priority.
const (
	quicSlowMS          = 2 * promptFirstResponseMS
	quicTrialsPerWindow = 5
)

type quicRound struct {
	at, until int64
	reply     uint32
	progress  quicProgress
}
type quicPath struct {
	chain RuntimeEnhancementTargetNativeChainMetadata
	last  [shortExplorationSamples]quicRound // newest first
}

// Immutable except for the single-use claim shared across publications.
// Until a dial is attempted the exact ticket can return its reservation.
// Once attempted, only that exchange settling can release the next turn.
// A missing response consumes the remainder of this comparison window.
type quicComparisonTurn struct {
	claimedAt atomic.Int64
	// Newest first. Carry reservations, never scores, across a budget
	// boundary. A claim with no reply also occupies one slot for a minute.
	prior [quicTrialsPerWindow]int64
}

func (u *quicComparisonTurn) claimed() bool { return u.claimedAt.Load() != 0 }

// Published turns are immutable apart from their single reservation. A new
// turn cannot inherit the right to release its predecessor's reservation.
func (u *quicComparisonTurn) next() *quicComparisonTurn {
	v := new(quicComparisonTurn)
	if u != nil {
		if at := u.claimedAt.Load(); at != 0 {
			v.prior[0] = at
			copy(v.prior[1:], u.prior[:])
		} else {
			v.prior = u.prior
		}
	}
	return v
}

// The discovery window bounds how much to explore in one comparison.
// Its end cannot reset the rolling rate limit. All trial kinds share it.
func (w *quicResponseWindow) hasTrialBudget(now int64) bool {
	if w.turn == nil || w.spent >= quicTrialsPerWindow || now <= 0 || now < w.turn.prior[0] {
		return false
	}
	oldest := w.turn.prior[quicTrialsPerWindow-1]
	return oldest == 0 || now-oldest >= shortSlowRetryMS
}

// Called only after winning the exact ticket slot. An old handle cannot
// return a reused turn, even if another reader already claimed it again.
func (t *runtimeScopedSelectionTicket) releaseUnstartedQUIC() {
	if t.quicTurn != nil {
		t.quicTurn.claimedAt.Store(0)
	}
}

// Held by the immutable timing window and any decision derived from it.
// A -> B -> A is a new set of observations even if the same Fake-IP alias
// and the same proxy chain survived both address changes.
type quicResponseOrigin struct {
	initial, requested, peer, original string
	mapped                             bool
}

// A single inactive peer contains detached observations only. No origin,
// claim or plan is carried from one appearance of a peer to the next.
type quicPeerHistory struct {
	peer  string
	paths map[string]quicPath
}

type quicResponseWindow struct {
	// At most one live association per newly confirmed response can
	// consult the two-sided rescue timing. A timeout cannot replenish it.
	fastRescue *atomic.Bool
	previous   *quicPeerHistory
	recovery   *quicRecoveryWindow
	*quicResponseOrigin
	paths                      map[string]quicPath
	through, latest, lastStart int64
	spent                      int
	turn                       *quicComparisonTurn
	// Deadlines only. Repeated slow openings on one current mapping can
	// justify an initial visit, never a score across peers.
	slowOpenings [shortExplorationSamples]int64
	// Only a paid, in-order visit on this very peer can qualify for
	// confirmation. Discard the identity on rotation, overlap or expiry.
	confirmCandidate string
}

// A current Fake-IP mapping is a domain identity, never the wire peer.
// Native pins it for the association. Compare only reports that also
// reached the same actual peer. A mapping change discards both peers.
func (t *runtimeScopedSelectionTicket) mappedQUICPeer() bool {
	d := t.facts.Query.Target
	return d.Identity.Kind == routing.TargetDomain && d.Source == routing.TargetSourceFakeIP && d.Confidence == routing.TargetConfidenceCurrentMapping
}

func (w *quicResponseWindow) current(t *runtimeScopedSelectionTicket) bool {
	if w == nil || w.quicResponseOrigin == nil || w.initial != t.facts.QUICInitial || w.requested != t.facts.QUICAddress || w.mapped != t.mappedQUICPeer() || w.original != t.facts.Query.OriginalCandidateIdentity {
		return false
	}
	return quicChainsCurrent(w.paths, t)
}

func quicChainsCurrent(paths map[string]quicPath, t *runtimeScopedSelectionTicket) bool {
	for id, p := range paths {
		c, ok := t.captures[id]
		if !ok || !sameScopedSelectionChainMetadata(c.metadata, p.chain) {
			return false
		}
	}
	return true
}

// Keep at most the adjacent address, within one trial window. Only an
// actual new reply at the saved address can reopen its own observations.
// Primary-only visits still have the existing one-visit demand rule.
func (w *quicResponseWindow) returningPaths(t *runtimeScopedSelectionTicket, x *RuntimeEnhancementTargetDatagramExchange, paid bool) map[string]quicPath {
	prev := w.previous
	if prev == nil || prev.peer != x.PeerIP || !quicChainsCurrent(prev.paths, t) {
		return nil
	}
	_, hasOriginal := prev.paths[w.original]
	if x.CandidateIdentity == w.original {
		if hasOriginal && len(prev.paths) == 1 {
			return nil
		}
	} else if !hasOriginal {
		return nil
	} else if !paid {
		// A comparison based on the exact previous peer can deliver a
		// normal winning visit at this address. Keep that address's own
		// pair, never promote the prior winner or fund another trial.
		if t.quicTurn != nil || t.quicOrigin != w.quicResponseOrigin {
			return nil
		}
		challenge := prev.paths[x.CandidateIdentity].stats(x.ObservedAtUnixMS, x.ObservedAtUnixMS)
		base := prev.paths[w.original].stats(x.ObservedAtUnixMS, x.ObservedAtUnixMS)
		if challenge.count < 1 || base.count < 1 || base.incomplete || !challenge.aheadOf(base) {
			return nil
		}
	}
	// A fast first packet followed by a stalled handshake cannot bootstrap
	// a comparison on return. Never give an old sample a new deadline.
	for _, path := range prev.paths {
		last := path.last[0]
		wait, stalled, delivered := last.followup()
		if last.at <= 0 || last.at > x.StartedAtUnixMS || last.until <= x.ObservedAtUnixMS || wait == 0 || stalled != 0 || !delivered {
			return nil
		}
	}
	return maps.Clone(prev.paths)
}

// A future mapped visit could land on either peer. If the adjacent peer
// independently shows the opposite lead, abstain. Never compare one peer's
// latency with the other's or use either as an extra vote for its neighbor.
func (w *quicResponseWindow) oppositeLead(faster, slower string, now, through int64) bool {
	if w.previous == nil {
		return false
	}
	prev := w.previous.paths
	a, b := prev[faster].stats(now, through), prev[slower].stats(now, through)
	return a.count > 0 && b.count > 0 && !a.incomplete && b.aheadOf(a)
}

func (e *runtimeEnhancementTargetLearningEntry) observeQUICResponse(a *establishedDatagram, until, now int64) {
	t, x := a.admission, a.exchange
	if t == nil || t.facts.Query.Target.Identity.Protocol != routing.TargetUDP || !knownQUICInitial(x.QUICInitialState) || x.QUICInitialState != t.facts.QUICInitial ||
		x.QUICInitialFallbackUsed || x.QUICInitialAttemptCount != 1 || x.FirstReplyElapsedMS == 0 ||
		x.PeerIP == "" || t.facts.QUICAddress == "" || x.PeerIP != t.facts.QUICAddress && !t.mappedQUICPeer() || x.SentBytes == 0 || x.ReceivedBytes == 0 ||
		x.StartedAtUnixMS <= 0 || x.StartedAtUnixMS > x.ObservedAtUnixMS || x.ObservedAtUnixMS > now ||
		len(t.ranked.OrderedCandidateIdentities) < 2 || t.ranked.OrderedCandidateIdentities[0] != x.CandidateIdentity {
		return
	}
	// Include setup waiting. A path cannot earn a fast sample by delaying
	// its first write. Do not turn a packet reply into a TCP or bandwidth prior.
	elapsed := max(x.ObservedAtUnixMS-x.StartedAtUnixMS, int64(x.FirstReplyElapsedMS))
	until = min(until, x.ObservedAtUnixMS+shortSlowRetryMS)
	if elapsed > 120000 || until <= now {
		return
	}
	w := e.quic
	sameBinding := w.current(t)
	fresh := !sameBinding || w.peer != x.PeerIP
	// Concurrent paths can report in reverse order or in the same
	// millisecond. Only the exact pending trial may settle behind the
	// target clock. It still needs a newer independent sample on its
	// own path below. Never move a mapping back to a retired peer.
	settles := w != nil && t.quicTurn != nil && t.quicTurn == w.turn && t.quicTurn.claimed()
	// A fast Initial with progress already confirmed needs no window.
	// Pending first replies can still stall after the learner has returned.
	if w == nil && !meaningfulReplyLead(promptFirstResponseMS, uint32(elapsed)) {
		if a.progress == nil {
			return
		}
		if _, _, delivered := a.progress(); delivered {
			return
		}
	}
	if fresh && sameBinding && x.StartedAtUnixMS < w.lastStart {
		return
	}
	if w != nil && x.ObservedAtUnixMS <= w.latest &&
		(!settles || fresh || t.quicOrigin != w.quicResponseOrigin || x.StartedAtUnixMS < w.through-shortSlowRetryMS) {
		return
	}
	q, c := t.facts.Query, t.learner.collection.private.catalog
	if !c.matchedProfileFallback(q) || !t.lease.private.binding.permitsFallbackComparison(q) ||
		!c.shortExplorationAllowed(t.lease, q) || !sameEnhancementLearningCandidates(q.Candidates, e.candidates) {
		return
	}
	var openings [shortExplorationSamples]int64
	var confirmCandidate string
	if t.mappedQUICPeer() {
		independent := sameBinding && x.StartedAtUnixMS >= w.latest
		samePeerWindow := independent && !fresh && x.ObservedAtUnixMS < w.through
		switch {
		case x.CandidateIdentity == q.OriginalCandidateIdentity && elapsed >= 2*quicSlowMS:
			if independent {
				copy(openings[1:], w.slowOpenings[:len(openings)-1])
			}
			openings[0] = until
			if samePeerWindow {
				confirmCandidate = w.confirmCandidate
			}
		case samePeerWindow && settles && t.quicOrigin == w.quicResponseOrigin && x.CandidateIdentity != q.OriginalCandidateIdentity:
			// A challenger is not an observation of the original. Keep
			// the original deadlines without renewing any of them.
			openings, confirmCandidate = w.slowOpenings, x.CandidateIdentity
		}
	}
	// Keep evidence time separate from trial accounting. A fresh visit can
	// corroborate a wait from the previous minute, but cannot carry a
	// previous peer's speed comparison or a paid confirmation into this one.
	continuous := sameBinding && x.StartedAtUnixMS >= w.latest && w.turn != nil &&
		(t.quicOrigin == nil || t.quicOrigin == w.quicResponseOrigin) &&
		(t.quicTurn == nil && !w.turn.claimed() || settles && t.quicOrigin != nil)
	retainPeer := continuous && t.mappedQUICPeer() && x.ObservedAtUnixMS < w.through
	receipt := quicRound{x.ObservedAtUnixMS, until, uint32(elapsed), a.progress}
	var recovery *quicRecoveryWindow
	if continuous {
		recovery = w.recoveryAfter(t, x, receipt, settles)
	}
	if fresh {
		// Every address change retires the decision and its exact custody.
		origin := &quicResponseOrigin{initial: x.QUICInitialState, requested: t.facts.QUICAddress, mapped: t.mappedQUICPeer(), peer: x.PeerIP, original: q.OriginalCandidateIdentity}
		reset := &quicResponseWindow{quicResponseOrigin: origin}
		if retainPeer {
			reset.previous = &quicPeerHistory{peer: w.peer, paths: w.paths}
			reset.paths = w.returningPaths(t, &x, settles)
		}
		if reset.paths == nil {
			reset.paths = make(map[string]quicPath)
		}
		if w != nil {
			reset.through, reset.spent, reset.turn = w.through, w.spent, w.turn
		}
		w = reset
	}
	path := w.paths[x.CandidateIdentity]
	if last := path.last[0].at; x.StartedAtUnixMS < last || x.ObservedAtUnixMS <= last {
		return
	}
	next := *w
	if !retainPeer || !fresh && next.previous != nil && !quicChainsCurrent(next.previous.paths, t) {
		next.previous = nil
	}
	next.latest = max(w.latest, x.ObservedAtUnixMS)
	next.lastStart = max(next.lastStart, x.StartedAtUnixMS)
	next.slowOpenings, next.confirmCandidate = openings, confirmCandidate
	if !fresh {
		next.paths = maps.Clone(w.paths)
	}
	path.chain = a.capture.metadata
	copy(path.last[1:], path.last[:len(path.last)-1])
	path.last[0] = receipt
	next.recovery = recovery
	next.paths[x.CandidateIdentity] = path
	if len(next.paths) > 1 {
		next.fastRescue = new(atomic.Bool)
	}
	if x.ObservedAtUnixMS >= w.through {
		next.through = x.ObservedAtUnixMS + shortSlowRetryMS
		next.turn = w.turn.next()
		next.spent = 0
	} else if settles {
		next.spent++
		next.turn = w.turn.next()
	}
	e.quic = &next
}

// Only independent, comparable first replies survive. Coverage expires
// with the oldest sample, even when a new setup would cross that deadline.
type quicStats struct {
	count             int
	low, high, median uint32
	followupHigh      uint32
	until             int64
	incomplete        bool
}

func (p quicPath) stats(now, through int64) quicStats {
	var r quicStats
	for _, x := range p.last {
		if x.at == 0 || x.at > now || x.until <= through {
			break
		}
		if r.count == 0 {
			r.low, r.until = x.reply, x.until
		}
		// The first datagram can be a very quick reply to an Initial
		// followed by a stalled handshake. It can account for one visit
		// and its debit, never qualify a speed lead on its own.
		// A single short-header packet may be an ACK. Wait for the
		// detached observer to confirm the downstream byte floor too.
		wait, stalled, delivered := x.followup()
		if wait == 0 || stalled != 0 || !delivered {
			r.incomplete = true
		}
		r.followupHigh = max(r.followupHigh, wait)
		r.low, r.high = min(x.reply, r.low), max(x.reply, r.high)
		r.until = min(x.until, r.until)
		r.median += x.reply
		r.count++
	}
	if r.count == shortExplorationSamples {
		r.median -= r.low + r.high
	}
	return r
}

// A slow exchange can veto a lead. It cannot make the competing route
// look faster, change the first-reply median or inflate a slow baseline.
func (s quicStats) upperBound() uint32 { return max(s.high, s.followupHigh) }

func (s quicStats) aheadOf(other quicStats) bool {
	return !s.incomplete && meaningfulReplyLead(s.upperBound(), other.low)
}
func (s quicStats) beats(other quicStats) bool {
	return !other.incomplete && s.count == shortExplorationSamples && other.count == shortExplorationSamples &&
		s.aheadOf(other)
}

func (w *quicResponseWindow) comparison(in routing.ScopedNativeRankInput, ids []string, through int64) (routing.ScopedNativeRankInput, bool) {
	// Health from the reducer must separately establish both exits. Never
	// modify the cached health slice or treat an unknown path as zero delay.
	var best, worst quicStats
	var bestID, worstID string
	for _, row := range in.Health {
		if row.Health.State != routing.PathHealthHealthy || row.Health.EvidenceCount < shortExplorationSamples ||
			shortPathFailed(row.Health, in.NowUnixMS) || !slices.Contains(ids, row.Identity) {
			continue
		}
		s := w.paths[row.Identity].stats(in.NowUnixMS, through)
		if s.count != shortExplorationSamples || s.incomplete {
			continue
		}
		if best.count == 0 || s.upperBound() < best.upperBound() {
			best, bestID = s, row.Identity
		}
		if s.low > worst.low {
			worst, worstID = s, row.Identity
		}
	}
	if !best.beats(worst) || w.oppositeLead(bestID, worstID, in.NowUnixMS, through) {
		return in, false
	}
	in.Health = slices.Clone(in.Health)
	for i, row := range in.Health {
		if row.Health.State != routing.PathHealthHealthy || row.Health.EvidenceCount < shortExplorationSamples ||
			shortPathFailed(row.Health, in.NowUnixMS) || !slices.Contains(ids, row.Identity) {
			continue
		}
		// Reuse the same two endpoint observations that established the
		// comparison. A third path must prove its own lead before its
		// first-reply median can compete. Otherwise a stalled path could
		// win just because two unrelated paths were comparable.
		var s quicStats
		switch row.Identity {
		case worstID:
			s = worst
		case bestID:
			s = best
		default:
			s = w.paths[row.Identity].stats(in.NowUnixMS, through)
			if !s.beats(worst) || w.oppositeLead(row.Identity, worstID, in.NowUnixMS, through) {
				continue
			}
		}
		in.Health[i].Health.ResponseStartWaitingP50MS = s.median
		in.Health[i].Health.ResponseStartSampleCount = shortExplorationSamples
		in.ValidUntilUnixMS = min(in.ValidUntilUnixMS, s.until)
	}
	return in, true
}

// A rotating address can leave two useful comparisons stranded at 2+1.
// Keep the normal, single-peer rule first. Only the same two eligible
// paths at both addresses can corroborate a lead. The slower path must
// be the configured original, regardless of which direction it uses.
func (w *quicResponseWindow) pairedComparison(in routing.ScopedNativeRankInput, ids []string, through int64) (routing.ScopedNativeRankInput, bool) {
	if w.previous == nil || w.quicResponseOrigin == nil || !w.mapped || w.peer == "" ||
		w.previous.peer == "" || w.previous.peer == w.peer || w.through <= through ||
		len(w.paths) != 2 || len(w.previous.paths) != 2 {
		return in, false
	}
	type measurements struct {
		index            int
		current, prior   [2]uint32
		active, previous quicStats
	}
	var original, challenger measurements
	for i, row := range in.Health {
		active, ok := w.paths[row.Identity]
		if !ok {
			continue
		}
		prior, ok := w.previous.paths[row.Identity]
		if !ok || !sameScopedSelectionChainMetadata(active.chain, prior.chain) ||
			row.Health.State != routing.PathHealthHealthy || row.Health.EvidenceCount < shortExplorationSamples ||
			shortPathFailed(row.Health, in.NowUnixMS) || !slices.Contains(ids, row.Identity) {
			return in, false
		}
		a, b := active.stats(in.NowUnixMS, through), prior.stats(in.NowUnixMS, through)
		if a.count == 0 || b.count == 0 || a.incomplete || b.incomplete {
			return in, false
		}
		v := measurements{
			index: i, active: a, previous: b,
			current: [2]uint32{active.last[0].reply, active.last[1].reply},
			prior:   [2]uint32{prior.last[0].reply, prior.last[1].reply},
		}
		if row.Identity == w.original {
			original = v
		} else {
			challenger = v
		}
	}
	// Every current reply must agree, including samples beyond the three
	// used for scoring. A single contradictory or stalled reply vetoes it.
	slow := min(original.active.low, original.previous.low)
	fast := max(challenger.active.upperBound(), challenger.previous.upperBound())
	onCurrent := min(original.active.count, challenger.active.count)
	onPrevious := min(original.previous.count, challenger.previous.count)
	if onCurrent == 0 || onPrevious == 0 || onCurrent+onPrevious < shortExplorationSamples ||
		slow < 2*quicSlowMS || fast == 0 || 2*fast > slow {
		return in, false
	}
	// One pair at each address, then the second pair from the active
	// address if available. Both medians have identical peer weights.
	// No unpaired response can supply the missing half of a comparison.
	in.Health = slices.Clone(in.Health)
	in.ValidUntilUnixMS = min(in.ValidUntilUnixMS, w.through)
	for _, path := range []*measurements{&original, &challenger} {
		a, b := path.current, path.prior
		third := a[1]
		if onCurrent < 2 {
			third = b[1]
		}
		wait := medianReplyMS(a[0], b[0], third)
		health := &in.Health[path.index].Health
		health.ResponseStartSampleCount = shortExplorationSamples
		health.ResponseStartWaitingP50MS = wait
		in.ValidUntilUnixMS = min(in.ValidUntilUnixMS, path.active.until, path.previous.until)
	}
	return in, true
}

func (w *quicResponseWindow) candidate(t *runtimeScopedSelectionTicket, ids []string, in routing.ScopedNativeRankInput, through int64) (string, int64) {
	now := in.NowUnixMS
	if len(ids) < 2 || !w.hasTrialBudget(in.NowUnixMS) || w.turn.claimed() || w.through <= through {
		return "", 0
	}
	primary := w.paths[ids[0]].stats(now, through)
	q := t.facts.Query
	// Two independent very slow, progressing sessions at the exact
	// peer may pull forward a single comparison. No timing becomes
	// rankable until both sides meet the full sample requirement.
	urgent := primary.count == shortExplorationSamples-1 && !primary.incomplete &&
		primary.low >= 3*quicSlowMS && w.spent == 0 && ids[0] == q.OriginalCandidateIdentity &&
		w.current(t) && t.lease.private.binding.permitsFallbackComparison(q)
	rotating := primary.count < shortExplorationSamples && !urgent
	moderate := !rotating && primary.low < quicSlowMS
	var direction string
	if rotating {
		// A CDN may change the wire peer on each visit even while the
		// application keeps the identical, authenticated Fake-IP binding.
		// Three slow openings fund one opposing visit. A paid visit
		// may only be confirmed against a slow, progressing sample on
		// the current peer. No elapsed time crosses an address change.
		until := slices.Min(w.slowOpenings[:])
		i := slices.IndexFunc(q.Candidates, func(c routing.ScopedNativeRankCandidate) bool { return c.Identity == ids[0] })
		if i < 0 || primary.count == 0 || w.spent >= shortExplorationSamples || !w.current(t) || !w.mapped || ids[0] != q.OriginalCandidateIdentity ||
			until <= through || !t.lease.private.binding.permitsFallbackComparison(q) {
			return "", 0
		}
		if w.spent > 0 && (w.confirmCandidate == "" || primary.incomplete || primary.low < 2*quicSlowMS) {
			return "", 0
		}
		direction = q.Candidates[i].Direction
		primary.until = min(primary.until, until)
	} else if moderate && !stableReplyDemand(primary.low, primary.high) {
		return "", 0
	}
	// Compare directions first. If one alternative is slow, other approved
	// group members can still supply independent evidence.
	var next string
	var bound int64
	var best explorationChoice
	for _, id := range ids[1:] {
		i := slices.IndexFunc(q.Candidates, func(c routing.ScopedNativeRankCandidate) bool { return c.Identity == id })
		if i < 0 || id != q.OriginalCandidateIdentity && !t.lease.private.binding.allowsShortCandidate(q, q.Candidates[i]) {
			continue
		}
		if slices.ContainsFunc(in.Health, func(h routing.ScopedNativeRankHealth) bool { return h.Identity == id && shortPathFailed(h.Health, now) }) {
			continue
		}
		other := w.paths[id].stats(now, through)
		if rotating {
			if q.Candidates[i].Direction == direction || w.spent == 0 && other.count != 0 ||
				w.spent > 0 && (id != w.confirmCandidate || other.count == 0) {
				continue
			}
		}
		if other.count == shortExplorationSamples || other.count > 0 && (!other.aheadOf(primary) || w.oppositeLead(id, ids[0], now, through)) {
			continue
		}
		until := min(primary.until, w.through)
		choice := explorationChoice{priority: exploreNew}
		switch {
		case other.count > 0:
			// Consider every admissible partial lead, including follow-up
			// delivery. The first in configuration order may be slower.
			choice.priority, choice.wait = exploreConfirm, other.upperBound()
			until = min(until, other.until)
		case moderate && w.spent != 0:
			continue // one discovery only for moderate demand
		case q.Candidates[i].Direction == "direct":
			// A new direction beats an unseen sibling, never a proven
			// partial lead. Native order is stable on an equal comparison.
			choice.priority = exploreDirection
		}
		if next == "" || choice.before(best) {
			next, best, bound = id, choice, until
		}
	}
	return next, bound
}

// Propose against a filtered comparison set. Serial fallback still
// uses the full, unmodified native order. A proposal cannot debit a turn.
type quicProposal struct {
	id         string
	until      int64
	recovering bool
}

func (w *quicResponseWindow) propose(t *runtimeScopedSelectionTicket, ids []string, in routing.ScopedNativeRankInput, through int64, measured bool) quicProposal {
	if !w.hasTrialBudget(in.NowUnixMS) || w.turn.claimed() || len(ids) < 2 {
		return quicProposal{}
	}
	if !measured {
		if id, until := w.recoveryCandidate(t, ids, in, through); id != "" {
			return quicProposal{id, until, true}
		}
	}
	id, until := w.candidate(t, ids, in, through)
	return quicProposal{id, until, false}
}

func (w *quicResponseWindow) rank(ctx context.Context, t *runtimeScopedSelectionTicket, ranker *routing.ScopedNativeRanker, in routing.ScopedNativeRankInput, source selectionEvidence) (routing.ScopedNativeRankResult, selectionMeasurement, error) {
	var m selectionMeasurement
	normal, err := ranker.Rank(in)
	ids := normal.OrderedCandidateIdentities
	if err != nil || len(ids) < 2 || ctx.Err() != nil {
		return normal, m, err
	}
	// Apply identical exclusion rules to history, same-peer scoring,
	// rotating addresses, recovery and new trials. One retired sibling
	// must not prevent two other healthy members from competing.
	var available [routing.MaxRoutePlanCandidates]string
	deferred := datagramCooldowns(source.view, t.key, t.facts.Query.Candidates, in.NowUnixMS)
	ids = deferred.eligible(ids, &available)
	if len(ids) < 2 {
		m.hold = "cooldown"
		return normal, m, nil
	}
	scored, compared := w.comparison(in, ids, source.through)
	if !compared {
		scored, compared = w.pairedComparison(in, ids, source.through)
		m.quicPaired = compared
	}
	if compared {
		r, err := ranker.Rank(scored)
		if err != nil || r.Plan.ValidUntilUnixMS <= source.through {
			return normal, m, nil
		}
		// Keep the measured order for serial fallback, competing requests
		// and failed claims. A lead over one slow exit need not end a
		// window while even the winner remains consistently slow.
		ids = deferred.eligible(r.OrderedCandidateIdentities, &available)
		if len(ids) == 0 {
			m.hold = "cooldown"
			return normal, m, nil
		}
		m.quicOrigin = w.quicResponseOrigin
		if len(ids) < 3 || !w.hasTrialBudget(in.NowUnixMS) {
			return r, m, nil
		}
		leader := w.paths[ids[0]].stats(in.NowUnixMS, source.through)
		if leader.count != shortExplorationSamples {
			return r, m, nil
		}
		normal, in = r, scored
	}
	if w.turn != nil {
		if w.turn.claimed() {
			m.hold = "waiting"
		} else if !w.hasTrialBudget(in.NowUnixMS) {
			m.hold = "budget"
		}
	}
	next := w.propose(t, ids, in, source.through, compared)
	id, until := next.id, next.until
	if id == "" {
		return normal, m, nil
	}
	in.ShortExplorationIdentity = id
	in.ValidUntilUnixMS = min(in.ValidUntilUnixMS, until)
	trial, err := ranker.Rank(in)
	if err != nil || trial.Plan.ValidUntilUnixMS <= source.through || trial.Plan.ReasonCode != routing.RoutePlanReasonShortExploration ||
		len(trial.OrderedCandidateIdentities) < 2 || trial.OrderedCandidateIdentities[0] != id {
		return normal, m, nil
	}
	live := t.learner.cache.view.Load()
	if live != nil && live != source.view {
		current := datagramCooldowns(live, t.key, t.facts.Query.Candidates, in.NowUnixMS)
		if current.has(ids[0]) || current.has(id) {
			m.hold = "cooldown"
			return normal, m, nil
		}
	}
	if live == nil || !w.claim(ctx, live.entries[t.key], in.NowUnixMS) {
		return normal, m, nil
	}
	if next.recovering {
		if current, _ := w.recoveryCandidate(t, []string{ids[0], id}, in, source.through); current != id {
			w.turn.claimedAt.Store(0)
			return normal, m, nil
		}
		m.recovering = true
		learningCounts.quicRecoveryClaimed.Add(1)
	} else if w.mapped && w.previous != nil && w.paths[ids[0]].stats(in.NowUnixMS, source.through).count < shortExplorationSamples {
		learningCounts.quicRotatingClaimed.Add(1)
	}
	if !next.recovering && !m.quicPaired {
		t.quicWait = w.challengerWait(ids[0], trial.OrderedCandidateIdentities, in.NowUnixMS, source.through)
	}
	m.quicOrigin, m.quicTurn = w.quicResponseOrigin, w.turn
	return trial, m, nil
}

func (w *quicResponseWindow) claim(ctx context.Context, live runtimeEnhancementTargetLearningEntry, now int64) bool {
	return live.quic == w && live.nativeAuthenticated && scopedComparisonWriteCurrent(live) && ctx.Err() == nil &&
		w.hasTrialBudget(now) && w.turn.claimedAt.CompareAndSwap(0, now)
}

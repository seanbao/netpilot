package appservice

import (
	"context"
	"hash/maphash"
	"slices"
	"sync/atomic"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// A cold batch borrows the first ticket or its admitted flow. It owns no
// route, payload, target name, learned score, lease or socket. A hash collision
// only misses an optimization: key, query and captured chains must still match.
type tcpOpeningBatch struct {
	hash         uint64
	first        int
	start        int64
	used         atomic.Uint32
	plain        atomic.Bool
	plainClaimed atomic.Bool
	comparing    atomic.Bool
	peer         atomic.Uint32 // independent pending ticket slot + 1, never a flow
	spent        bool          // immutable debit, installed by replacing the slot
	signalled    atomic.Bool
	followers    chan struct{}
}

var openingSeed = maphash.MakeSeed()

// After the initial burst the clock alone is no longer a signal. Only a
// live read on a single, complete HTTP fetch can extend the opportunity.
// Do not extend the ticket, the batch slot's reservation or any lease.
const liveFetchWindowMS = 12_000

// The ordinary adoption already owns the established stream. Never retain a
// second flow in the opening table or reactivate the spent allocation ticket.
// The only useful fact here is that the original is still awaiting byte one.
func (t *runtimeScopedSelectionTicket) waitingOpening(b *tcpOpeningBatch, now int64) *runtimeScopedSelectionPrior {
	if !b.plain.Load() || b.spent || now-b.start < promptFirstResponseMS {
		return nil
	}
	prior := t.store.prior(t.key)
	q := t.facts.Query
	if prior == nil || prior.ticket == nil || prior.ticket.opening != b || !t.sameOpeningGrant(prior) ||
		prior.actual != q.OriginalCandidateIdentity || !prior.ticket.consumed.Load() ||
		!prior.waitingForFirstResponse(now-b.start >= observationFreshnessMS) ||
		!selectionPriorCurrent(prior, t.learner, t.lease, t.key, q.Candidates, t.captures, now) {
		return nil
	}
	return prior
}

// A control refresh can replace an allocation lease without changing
// the grant. Only an already admitted flow may contribute its current
// read wait across that refresh. Never carry a pending dial, a challenger
// or permission across it. The scope includes the grant/collection epochs,
// owner, catalog publication, configuration and network. selectionPriorCurrent
// also validates the old observation and this connection's new lease.
func (t *runtimeScopedSelectionTicket) sameOpeningGrant(prior *runtimeScopedSelectionPrior) bool {
	p := prior.ticket
	if p.lease == t.lease {
		return true
	}
	if p.learner == nil || t.learner == nil || p.learner.cache != t.learner.cache ||
		p.learner.policySHA256 == "" || p.learner.policySHA256 != t.learner.policySHA256 ||
		p.lease == nil || p.lease.private == nil || t.lease == nil || t.lease.private == nil ||
		p.lease.private.store != t.lease.private.store || p.lease.private.clockIncarnation != t.lease.private.clockIncarnation ||
		prior.flow == nil || prior.flow.private == nil || prior.flow.private.lease != p.lease ||
		p.key != t.key || prior.flow.private.key != t.key {
		return false
	}
	oldScope, ok := p.learner.keys[p.lease]
	newScope, current := t.learner.keys[t.lease]
	return ok && current && oldScope == t.key.Scope && newScope == oldScope
}

func (p *runtimeScopedSelectionPrior) waitingForFirstResponse(fetchOnly bool) (waiting bool) {
	defer func() {
		if recover() != nil {
			waiting = false
		}
	}()
	w, ok := p.adoption.(interface{ PendingOpeningWait(bool) time.Duration })
	if !ok || p.retired.Load() || p.flow == nil || p.flow.private == nil || p.adoption.Flow() != p.flow {
		return false
	}
	ticket := p.adoption.Ticket()
	if ticket == nil || ticket.private != p.ticket {
		return false
	}
	blocked := w.PendingOpeningWait(fetchOnly)
	if fetchOnly {
		return blocked >= 2*time.Second && blocked <= liveFetchWindowMS*time.Millisecond
	}
	return blocked >= promptFirstResponseMS*time.Millisecond
}

// A sticky plan is not a live socket. When the last opening has already
// ended with a confirmed unanswered fetch, keep its original plan window
// but let the new opening supply the live read and its own setup deadline.
// No second flow reference or separate reservation table is needed.
func (t *runtimeScopedSelectionTicket) nextFetchOpening(old *runtimeScopedSelectionPrior, view *runtimeEnhancementTargetLearningView) bool {
	b := t.opening
	if b == nil || view == nil || !b.plain.Load() || b == old.ticket.opening || b.first != t.slot || b.start != t.issued ||
		t.issued <= old.ticket.issued || t.until < old.until || old.ticket.epoch != t.epoch || !t.sameOpeningGrant(old) {
		return false
	}
	h := view.entries[t.key].quiet
	return h.followsFetch(old.actual, t.issued) && h.attempt == old.attempt
}

// Silence on an earlier page must not join an unrelated later visit just
// because its ordinary evidence has a longer expiry.
func (h *scopedQuietHistory) followsFetch(original string, issued int64) bool {
	return h != nil && h.shortFetch && h.reply == "" && h.overlap == nil && h.original == original &&
		h.closed < issued && issued-h.closed < liveFetchWindowMS && issued < h.until
}

// Worker timing must not change the result. The same socket's adapter_return
// is an inconclusive dial, not an independent response. The only other
// admissible history is an exact earlier unanswered HTTP fetch plus a new
// independent read still blocked on the same path. Check again after Rank.
func (t *runtimeScopedSelectionTicket) openingUnanswered(prior *runtimeScopedSelectionPrior, through int64) (*scopedQuietHistory, bool) {
	v := t.learner.cache.view.Load()
	if v == nil {
		return nil, true
	}
	e, exists := v.entries[t.key]
	if !exists {
		return nil, true
	}
	if prior == nil || prior.ticket == nil || !e.nativeAuthenticated || e.history != nil || e.shortBudget != nil || e.shortOffer != nil ||
		e.bulkActivity != nil || e.transfer != nil || e.trial != nil || e.lastTLSHelloRace != nil ||
		len(e.snapshot.Records) > 2 ||
		len(e.responseStarts) != 0 || !scopedComparisonWriteCurrent(e) || scopedTransferChainWithdrawn(e) {
		return nil, false
	}
	h := e.quiet
	if h == nil {
		return nil, t.openingDials(prior, &e)
	}
	if len(e.adoptions) > 2 || !h.followsFetch(prior.actual, prior.ticket.issued) || h.attempt == prior.attempt ||
		h.until <= through || prior.until <= through ||
		!sameScopedSelectionChainMetadata(h.chain.metadata, prior.capture.metadata) || !scopedNativeChainCaptureCurrent(h.chain) ||
		!prior.waitingForFirstResponse(true) {
		return nil, false
	}
	// Match both halves of the in-process evidence. The stream cursor
	// uses a suffixed attempt ID, but its request ID is the socket ID.
	var closed, opened bool
	for _, a := range e.adoptions {
		if a.CandidateIdentity != prior.actual || a.DownloadBytes != 0 || !slices.Equal(a.AdapterChain, prior.capture.metadata.AdapterChain) {
			return nil, false
		}
		switch {
		case !opened && a.Stage == "adapter_return" && a.AttemptID == prior.attempt && a.UploadBytes == 0:
			opened = true
		case !closed && a.Stage == "transport_closed" && a.AttemptID == h.attempt && a.ObservedAtUnixMS == h.closed && a.UploadBytes > 0 && a.UploadBytes <= 4096:
			closed = true
		default:
			return nil, false
		}
	}
	if !closed {
		return nil, false
	}
	var dial, closedDial, wait bool
	for _, r := range e.snapshot.Records {
		if len(r.Events) == 0 || r.Key.Target != t.key.Target || r.Key.Path != prior.plan.Primary || r.Key.VerificationID != "" ||
			r.Key.Level != routing.TargetEvidenceDial && r.Key.Level != routing.TargetEvidenceBidirectional {
			return nil, false
		}
		for _, event := range r.Events {
			if event.Key != r.Key || event.Source != routing.TargetEvidencePassive || event.Outcome != routing.TargetEvidenceUnknown {
				return nil, false
			}
			switch {
			case opened && !dial && r.Key.Level == routing.TargetEvidenceDial && event.AttemptID == prior.attempt && event.RequestID == prior.attempt:
				dial = true
			case !closedDial && r.Key.Level == routing.TargetEvidenceDial && event.AttemptID == h.attempt && event.RequestID == h.attempt:
				closedDial = true
			case r.Key.Level == routing.TargetEvidenceBidirectional && event.RequestID == h.attempt && event.ObservedAtUnixMS <= h.closed:
				wait = wait || event.ObservedAtUnixMS == h.closed
			default:
				return nil, false
			}
		}
	}
	return h, opened == dial && wait
}

// An original may have returned one or more tunnels while the first
// fetch is still waiting. A DIRECT socket can also report its target TCP
// connect time. Neither is a reply. Match the complete set of passive dial
// observations to this batch's original adoptions. No other path, attempt,
// error, application progress or earlier visit may authorize a shortcut.
func (t *runtimeScopedSelectionTicket) openingDials(prior *runtimeScopedSelectionPrior, e *runtimeEnhancementTargetLearningEntry) bool {
	if len(e.adoptions) == 0 || len(e.adoptions) > 16 || len(e.snapshot.Records) != 1 || t.issued < prior.ticket.issued ||
		len(e.adoptions) > 1 && t.issued-prior.ticket.issued >= observationFreshnessMS {
		return false
	}
	record := &e.snapshot.Records[0]
	if record.Key.Target != t.key.Target || record.Key.Path != prior.plan.Primary || record.Key.VerificationID != "" ||
		record.Key.Level != routing.TargetEvidenceDial || len(record.Events) < len(e.adoptions) || len(record.Events) > 2*len(e.adoptions) {
		return false
	}
	var dials, connects uint16
	var original bool
	for i := range e.adoptions {
		a := &e.adoptions[i]
		if a.AttemptID == "" || a.Stage != "adapter_return" || a.CandidateIdentity != prior.actual ||
			a.UploadBytes != 0 || a.DownloadBytes != 0 || !slices.Equal(a.AdapterChain, prior.capture.metadata.AdapterChain) ||
			a.Selection.SelectedCandidateIdentity != prior.actual || a.Selection.ActualAttemptLane != "rank_selected" ||
			a.Selection.ComparisonIdentitySHA256 != "" || a.Selection.TrialIdentitySHA256 != "" {
			return false
		}
		if a.Selection.RankBasis != string(routing.RoutePlanReasonOriginalPreferred) &&
			(t.facts.Query.OriginalAdapter != "DIRECT" || a.AttemptID == prior.attempt || !ordinaryDialRank(routing.RoutePlanReasonCode(a.Selection.RankBasis))) {
			return false
		}
		original = original || a.AttemptID == prior.attempt
	}
	if !original {
		return false
	}
	for j := range record.Events {
		r := &record.Events[j]
		if r.Key != record.Key || r.Source != routing.TargetEvidencePassive || r.StartedAtUnixMS < prior.ticket.issued ||
			r.ObservedAtUnixMS < r.StartedAtUnixMS || r.ObservedAtUnixMS > t.issued || r.ValidUntilUnixMS <= t.issued {
			return false
		}
		i := slices.IndexFunc(e.adoptions, func(a RuntimeEnhancementTargetTransferAdoption) bool { return a.AttemptID == r.AttemptID })
		if i < 0 {
			return false
		}
		bit := uint16(1) << i
		switch {
		case r.RequestID == r.AttemptID && r.Outcome == routing.TargetEvidenceUnknown && r.ObservedAtUnixMS == e.adoptions[i].ObservedAtUnixMS && dials&bit == 0:
			dials |= bit
		case t.facts.Query.OriginalAdapter == "DIRECT" && r.RequestID == r.AttemptID+":target_tcp_connected" && r.Outcome == routing.TargetEvidenceSuccess && connects&bit == 0:
			connects |= bit
		default:
			return false
		}
	}
	return dials == uint16(1<<len(e.adoptions)-1)
}

func ordinaryDialRank(reason routing.RoutePlanReasonCode) bool {
	return reason == routing.RoutePlanReasonWeightedScore || reason == routing.RoutePlanReasonPreviousHysteresis || reason == routing.RoutePlanReasonPreferenceTieBreak
}

func (t *runtimeScopedSelectionTicket) sameOpeningWait(prior *runtimeScopedSelectionPrior, through int64, expected *scopedQuietHistory) bool {
	h, ok := t.openingUnanswered(prior, through)
	return ok && h == expected
}

func (b *tcpOpeningBatch) reusable(now int64) bool {
	return b == nil || now-b.start >= observationFreshnessMS && (!b.spent || now-b.start >= shortSlowRetryMS)
}

// Unrelated targets frequently arrive together. Look at up to four slots
// before giving up on a cold comparison, without growing the table or
// evicting an active batch. A matching reservation always takes precedence
// over an earlier free slot. Only the caller winning the original CAS pays.
func (s *runtimeScopedSelectionStore) openingSlot(hash uint64, now int64) (*atomic.Pointer[tcpOpeningBatch], *tcpOpeningBatch) {
	var free *atomic.Pointer[tcpOpeningBatch]
	var prior *tcpOpeningBatch
	for i := uint64(0); i < 4; i++ {
		slot := &s.openings[(hash+i)%uint64(len(s.openings))]
		b := slot.Load()
		if b != nil && b.hash == hash {
			return slot, b
		}
		if free == nil && b.reusable(now) {
			free, prior = slot, b
		}
	}
	return free, prior
}

func (p *runtimeEnhancementTargetLearner) pendingOpeningTrial(key runtimeEnhancementLearningKey, now int64) bool {
	if p == nil || p.cache == nil {
		return false
	}
	store := p.cache.selection.Load()
	if store == nil {
		return false
	}
	hash := maphash.Comparable(openingSeed, key)
	_, b := store.openingSlot(hash, now)
	return b != nil && b.hash == hash && now >= b.start && now-b.start < observationFreshnessMS && b.spent
}

// NoteNonTLSOpening is called only after Native has claimed the handshake
// comparison and positively excluded TLS. A short read, ECH or unsupported
// ClientHello is never an invitation to try a different application path.
func (t *RuntimeEnhancementTargetSelectionTicket) NoteNonTLSOpening() {
	if !t.SelectionPending() {
		return
	}
	p := t.private
	if b := p.opening; b != nil && b.first == p.slot && p.raceCandidates.Load() >= 2 {
		b.plain.Store(true)
	}
}

// An earlier verified ServerHello can shorten at most two already-authorized
// waits on the same pair. This signal carries no timing sample or route. No
// follower waits for the leader or starts an otherwise disallowed attempt.
func (t *RuntimeEnhancementTargetSelectionTicket) NoteOpeningChallenger(id string) {
	if !t.SelectionPending() {
		return
	}
	p := t.private
	b := p.opening
	if b == nil || b.followers == nil || b.plain.Load() || p.raceCandidates.Load() < 2 ||
		len(p.ranked.OrderedCandidateIdentities) < 2 || p.ranked.OrderedCandidateIdentities[1] != id ||
		!b.signalled.CompareAndSwap(false, true) {
		return
	}
	for range cap(b.followers) {
		select {
		case b.followers <- struct{}{}:
		default:
			return
		}
	}
}

func (t *RuntimeEnhancementTargetSelectionTicket) OpeningTLSOpportunity() <-chan struct{} {
	if !t.SelectionPending() || t.private.raceCandidates.Load() < 2 {
		return nil
	}
	return t.private.openingSignal
}

// Reserve a distinct backup for each concurrent handshake until all have had
// one opportunity. The mask describes proposals only, never participation.
// After coverage, return to Rank's ordinary order without waiting for peers.
func (b *tcpOpeningBatch) nextBackup(branches []routing.ScopedNativeRankCandidate, ids []string, preferred string) string {
	index := slices.Index(ids, preferred)
	if index < 0 || len(branches) > routing.MaxRoutePlanCandidates || len(ids) > len(branches) {
		return ""
	}
	// The caller has checked the exact native query, including its order.
	// Sibling hints can still reorder or filter the challenger queue between
	// consecutive readers. Charge the branch, never the queue position.
	var bit [routing.MaxRoutePlanCandidates]uint32
	var mask uint32
	for i, id := range ids {
		j := slices.IndexFunc(branches, func(c routing.ScopedNativeRankCandidate) bool { return c.Identity == id })
		if j < 0 || mask&(1<<j) != 0 {
			return ""
		}
		bit[i] = 1 << j
		mask |= bit[i]
	}
	for used := b.used.Load(); used&mask != mask; used = b.used.Load() {
		i := index
		if used&bit[i] != 0 {
			i = 0
			for used&bit[i] != 0 {
				i++
			}
		}
		if b.used.CompareAndSwap(used, used|bit[i]) {
			return ids[i]
		}
	}
	return ""
}

// A burst supplies a second live witness, not another permit. A short
// dial alone is normal. When two independent originals are still pending,
// a third natural request may use the existing comparison slot earlier.
// Keep only a slot number. An abandoned/reused slot or an in-progress
// publication cannot count as a witness. No scan, additional socket,
// buffering, wait or payload replay.
func (t *runtimeScopedSelectionTicket) pendingOpeningPeer(b *tcpOpeningBatch, now int64) *RuntimeEnhancementTargetSelectionTicket {
	idx := b.peer.Load()
	if idx != 0 {
		peer := t.store.tickets[idx-1].Load()
		if peer.SelectionPending() {
			p := peer.private
			if p != t && p.openingPeer == b && p.issued >= b.start && p.issued <= now && p.until > now &&
				!p.consumed.Load() && p.lease == t.lease && p.key == t.key && p.epoch == t.epoch &&
				p.ranked.Plan.ReasonCode == routing.RoutePlanReasonOriginalPreferred && !p.openingTrial {
				return peer
			}
			return nil
		}
		// A ticket may still be assembling its immutable fields.
		if peer != nil && peer.private != nil && peer.private.preparing.Load() {
			return nil
		}
	}
	if b.peer.CompareAndSwap(idx, uint32(t.slot+1)) {
		t.openingPeer = b
	}
	return nil
}

func (t *runtimeScopedSelectionTicket) rankOpening(ctx context.Context, ranker *routing.ScopedNativeRanker, in routing.ScopedNativeRankInput, through int64) (routing.ScopedNativeRankResult, error) {
	q := t.facts.Query
	if t.store == nil || !t.lease.private.binding.allowsTLSHelloRace(t.learner.collection.private.planning.Behavior) ||
		!t.learner.collection.private.catalog.shortExplorationAllowed(t.lease, q) ||
		!speedBranches(q, t.lease.private.binding.Permissions) || ctx.Err() != nil {
		return ranker.Rank(in)
	}
	hash := maphash.Comparable(openingSeed, t.key)
	now := in.NowUnixMS
	slot, b := t.store.openingSlot(hash, now)
	if slot == nil {
		return ranker.Rank(in)
	}
	// A later fetch may reuse the caller's still-blocked socket as a
	// measurement, never as a carrier for another request. Other traffic
	// gets the regular short reservation and normal cold-start offset.
	var adopted *runtimeScopedSelectionPrior
	connected := in.ColdOriginalIdentity == ""
	if b != nil && b.hash == hash && now-b.start < liveFetchWindowMS && (connected || now-b.start >= observationFreshnessMS) {
		adopted = t.waitingOpening(b, now)
	}
	// A live connect measurement can join the original blocked read,
	// but never create a cold reservation or change the normal ranking.
	if connected && adopted == nil {
		return ranker.Rank(in)
	}
	in.FastOpening = adopted == nil && b.reusable(now)
	r, err := ranker.Rank(in)
	if err != nil || (r.Plan.ReasonCode != routing.RoutePlanReasonOriginalPreferred && (!connected || !ordinaryDialRank(r.Plan.ReasonCode))) ||
		r.Plan.Secondary == nil || len(r.OrderedCandidateIdentities) < 2 || r.OrderedCandidateIdentities[0] != q.OriginalCandidateIdentity ||
		r.StrongL1(now) {
		return r, err
	}
	alternate := r.OrderedCandidateIdentities[1]
	rotate := len(in.BackupChallengers) > 1
	if in.FastOpening {
		fresh := &tcpOpeningBatch{hash: hash, first: t.slot, start: now}
		if r.Plan.HedgeDelayMS == routing.OpeningHedgeDelayMS {
			fresh.followers = make(chan struct{}, 2)
		}
		if rotate {
			fresh.nextBackup(q.Candidates, in.BackupChallengers, alternate)
		}
		t.opening = fresh
		if slot.CompareAndSwap(b, fresh) {
			return r, nil
		}
		t.opening = nil
		b = slot.Load()
		in.FastOpening = false
		r, err = ranker.Rank(in)
		if err != nil {
			return r, err
		}
	}
	if b == nil || b.spent || b.hash != hash || now < b.start || adopted == nil && now-b.start >= observationFreshnessMS {
		return r, nil
	}
	first := t.store.tickets[b.first].Load()
	var p *runtimeScopedSelectionTicket
	if adopted != nil {
		p = adopted.ticket
	} else if first.SelectionPending() && first.private.opening == b {
		p = first.private
	} else {
		adopted = t.waitingOpening(b, now)
		if adopted == nil {
			return r, nil
		}
		p = adopted.ticket
	}
	if p == t || p.issued != b.start || p.key != t.key || p.epoch != t.epoch || p.retired.Load() ||
		(adopted == nil && (p.lease != t.lease || p.consumed.Load())) ||
		!sameScopedSelectionQuery(p.facts.Query, q) {
		return r, nil
	}
	for id, c := range t.captures {
		if !sameScopedSelectionChainMetadata(c.metadata, p.captures[id].metadata) {
			return r, nil
		}
	}
	if b.plain.Load() {
		// Only one later natural connection may try the other direction.
		// On the interactive presets reserve half the prompt-response
		// budget for that independent dial. A fast original keeps it all.
		wait := int64(promptFirstResponseMS)
		if t.learner.collection.private.planning.Behavior.PrefersInteraction() {
			wait /= 2
		}
		if p.opening != b || now >= p.until || len(r.SpeedPriorPairs) > 0 {
			return r, nil
		}
		i := slices.IndexFunc(q.Candidates, func(c routing.ScopedNativeRankCandidate) bool { return c.Identity == alternate })
		if i < 0 || (q.OriginalAdapter == "DIRECT") == (q.Candidates[i].Direction == "direct") ||
			!t.lease.private.binding.allowsShortCandidate(q, q.Candidates[i]) {
			return r, nil
		}
		var peer *RuntimeEnhancementTargetSelectionTicket
		var early string
		if now-b.start < wait {
			if adopted != nil || !t.learner.collection.private.planning.Behavior.PrefersInteraction() {
				return r, nil
			}
			if now-b.start >= routing.OpeningHedgeDelayMS && t.earlySibling(alternate, now, through) {
				early = "service"
				in.ValidUntilUnixMS = min(in.ValidUntilUnixMS, t.siblingTiming.until)
			} else {
				peer = t.pendingOpeningPeer(b, now)
				if peer == nil || now-b.start < routing.OpeningHedgeDelayMS {
					return r, nil
				}
				early = "early_review"
			}
		}
		waited, allowed := t.openingUnanswered(adopted, through)
		if !allowed {
			return r, nil
		}
		if waited != nil {
			in.ValidUntilUnixMS = min(in.ValidUntilUnixMS, waited.until, adopted.until)
		}
		in.ColdOriginalIdentity = ""
		in.ShortExplorationIdentity = alternate
		trial, err := ranker.Rank(in)
		// A response, cancellation or a new prior during Rank vetoes the
		// optional comparison. Dial and read share the very same debit.
		var pending bool
		if adopted != nil {
			pending = t.store.prior(t.key) == adopted && adopted.waitingForFirstResponse(now-b.start >= observationFreshnessMS)
		} else {
			pending = first.SelectionPending() && (peer == nil || peer.SelectionPending() && !peer.private.consumed.Load())
		}
		if err == nil && trial.Plan.ReasonCode == routing.RoutePlanReasonShortExploration && trial.Plan.ValidUntilUnixMS > through &&
			len(trial.OrderedCandidateIdentities) >= 2 && trial.OrderedCandidateIdentities[0] == alternate &&
			pending && ctx.Err() == nil && t.sameOpeningWait(adopted, through, waited) &&
			(early != "service" || t.earlySibling(alternate, now, through)) &&
			t.claimOpening(slot, b, waited, alternate, now) {
			t.openingTrial, t.openingWait, t.openingReview = true, waited, early
			if early == "service" {
				t.relatedHint = &t.siblingTiming.proof
			}
			if waited != nil {
				// Live offers are issued and claimed in the same CAS.
				learningCounts.quietFetchOffered.Add(1)
				learningCounts.quietOffered.Add(1)
				learningCounts.quietClaimed.Add(1)
			}
			return trial, nil
		}
		return r, nil
	}
	var next string
	if rotate {
		next = b.nextBackup(q.Candidates, in.BackupChallengers, alternate)
	}
	if next == "" {
		if b.followers != nil && first.SelectionPending() && p.opening == b && now < p.until &&
			len(p.ranked.OrderedCandidateIdentities) >= 2 && p.ranked.OrderedCandidateIdentities[1] == alternate &&
			slot.Load() == b {
			t.openingSignal = b.followers
		}
		return r, nil
	}
	in.BackupChallengers = []string{next}
	in.FastOpening = true
	second, err := ranker.Rank(in)
	if err == nil && second.Plan.Primary == r.Plan.Primary && second.Plan.Secondary != nil &&
		len(second.OrderedCandidateIdentities) > 1 && second.OrderedCandidateIdentities[1] == next &&
		second.Plan.ValidUntilUnixMS > through && slot.Load() == b {
		return second, nil
	}
	return r, nil
}

func (t *runtimeScopedSelectionTicket) claimOpening(slot *atomic.Pointer[tcpOpeningBatch], b *tcpOpeningBatch, waited *scopedQuietHistory, alternate string, now int64) bool {
	consume := func() bool {
		if !b.comparing.CompareAndSwap(false, true) {
			return false
		}
		defer b.comparing.Store(false)
		return slot.CompareAndSwap(b, &tcpOpeningBatch{hash: b.hash, start: now, spent: true})
	}
	if waited != nil || now-b.start >= 3*promptExchangeMS {
		return consume()
	}
	return t.trialTurn(t.learner.cache.view.Load(), t.facts.Query.OriginalCandidateIdentity, alternate, trialDemand{}, now, nil, consume)
}

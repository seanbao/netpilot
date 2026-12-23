package appservice

import (
	"context"
	"slices"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// QuietComparison lets the transport report the first answer on an admitted
// comparison and count its settlement. It never substitutes for Current or
// any authorization check.
func (t *RuntimeEnhancementTargetSelectionTicket) QuietComparison() bool {
	return t != nil && t.private != nil && (t.private.openingTrial && t.private.openingWait != nil ||
		t.private.shortOffer != nil && t.private.shortOffer.quiet != nil)
}

// QuietComparisonCarried identifies the socket that actually carried the
// comparison. A rejected first dial is not a response from that candidate.
// This reads the original ticket only, never granting a new attempt.
func (t *RuntimeEnhancementTargetSelectionTicket) QuietComparisonCarried(x RuntimeEnhancementTargetOutcome) bool {
	if !t.QuietComparison() || x.Selection == nil || x.Selection.RankBasis != string(routing.RoutePlanReasonShortExploration) {
		return false
	}
	p, o := t.private, t.private.shortOffer
	if p.lease == nil || p.lease.private == nil || !sameScopedSelectionQuery(p.facts.Query, x.Query) {
		return false
	}
	if h := p.openingWait; h != nil {
		return p.openingTrial && o == nil && h.original == x.Query.OriginalCandidateIdentity && h.original != x.CandidateIdentity &&
			x.Selection.ActualAttemptLane == "rank_selected" && x.Selection.SelectedCandidateIdentity == x.CandidateIdentity &&
			len(p.ranked.OrderedCandidateIdentities) > 0 && p.ranked.OrderedCandidateIdentities[0] == x.CandidateIdentity
	}
	if x.Selection.SelectedCandidateIdentity != o.candidate {
		return false
	}
	if x.Selection.ActualAttemptLane == "rank_selected" {
		return x.CandidateIdentity == o.candidate
	}
	if x.Selection.ActualAttemptLane != "ordered_prebusiness_fallback" || x.Query.OriginalAdapter != "DIRECT" ||
		o.quiet.waitingOn(x.CandidateIdentity) || len(p.ranked.OrderedCandidateIdentities) < 2 ||
		p.ranked.OrderedCandidateIdentities[0] != o.candidate {
		return false
	}
	return slices.Contains(p.ranked.OrderedCandidateIdentities[1:], x.CandidateIdentity) &&
		slices.ContainsFunc(x.Query.Candidates, func(c routing.ScopedNativeRankCandidate) bool {
			return c.Identity == x.CandidateIdentity && c.Direction == "proxy" && p.lease.private.binding.allowsDirectBackup(c)
		})
}

func (o *runtimeShortExplorationOffer) carriedQuietFallback(x RuntimeEnhancementTargetOutcome, w RuntimeEnhancementTargetOutcomeWitness) bool {
	source, ok := w.(shortAttemptWitness)
	if !ok || x.Selection == nil || x.Selection.ActualAttemptLane != "ordered_prebusiness_fallback" {
		return false
	}
	t := source.TargetTCPSelectionTicket()
	return t.QuietComparison() && t.private.shortOffer == o && t.QuietComparisonCarried(x)
}

// An inconclusive read is not a failure. Keep one start point in the live
// target entry (exact network, DNS, grant, match, port and candidate set).
// Nothing in the durable diagnostics can reconstruct a comparison.
type scopedQuietHistory struct {
	original, attempt      string
	started, closed, until int64
	chain                  runtimeScopedNativeChainCapture
	shortFetch             bool // volatile proof; never restored from the debit
	overlap                *quietFetchOverlap
	// Each silent member is an actual, independently settled comparison.
	// Only the live offer carries this proof. Its deadline can only shrink.
	silent     []quietMember
	debit      uint16
	reply      string
	replyChain runtimeScopedNativeChainCapture
}

// A client can start its replacement fetch just before the old socket's
// close is observed. That replacement covers the gap to a later fetch,
// but cannot itself count as the second independent wait. Keep only one
// receipt overlapping the original interval, never a chain of extensions.
type quietFetchOverlap struct {
	attempt       string
	closed, until int64
	chain         runtimeScopedNativeChainCapture
}

func (h *scopedQuietHistory) attachFetchOverlap(next *scopedQuietHistory, now int64) bool {
	if next.started-h.closed <= 2_000 {
		return true
	}
	tail := h.overlap
	if tail == nil || tail.until <= now || next.started-tail.closed > 2_000 || !scopedNativeChainCaptureCurrent(tail.chain) {
		return false
	}
	next.until = min(next.until, tail.until)
	next.overlap = tail
	return true
}

type quietMember struct {
	id    string
	chain runtimeScopedNativeChainCapture
}

func (h *scopedQuietHistory) waitingOn(id string) bool {
	return h.original == id || slices.ContainsFunc(h.silent, func(m quietMember) bool { return m.id == id })
}

func (e runtimeEnhancementTargetLearningEntry) endQuietRun(candidate string, observed int64) runtimeEnhancementTargetLearningEntry {
	// Terminal batches can arrive out of order. An older observation on
	// another socket cannot end a later wait. Ties remain inconclusive.
	if e.quiet != nil && observed >= e.quiet.started && e.quiet.waitingOn(candidate) {
		e.quiet = nil
		if e.shortOffer != nil && e.shortOffer.quiet != nil {
			e.shortOffer = nil
		}
	}
	return e
}

// A reply before the first wait is not evidence that a later request
// received anything. An intervening reply (even on another socket) is a
// veto. Compare observation times, not the order of worker batches.
func (e *runtimeEnhancementTargetLearningEntry) hasReplySince(candidate string, since, now int64) bool {
	for i, c := range e.candidates {
		if c.Identity != candidate || i >= len(e.paths) {
			continue
		}
		for _, r := range e.snapshot.Records {
			if r.Key.Path != e.paths[i] || r.Key.Level != routing.TargetEvidenceBidirectional {
				continue
			}
			for _, v := range r.Events {
				if v.Outcome == routing.TargetEvidenceSuccess && v.ObservedAtUnixMS >= since && v.ValidUntilUnixMS > now {
					return true
				}
			}
		}
	}
	return false
}

func (p *runtimeEnhancementTargetLearner) observeQuietClose(e runtimeEnhancementTargetLearningEntry, f *runtimeScopedTransferFlow, x RuntimeEnhancementTargetOutcome, w RuntimeEnhancementTargetOutcomeWitness, chain runtimeScopedNativeChainCapture, until, now int64) runtimeEnhancementTargetLearningEntry {
	q, s := x.Query, x.Selection
	if x.Kind != "transport_closed" || x.UploadBytes == 0 || x.UploadBytes > 4096 || x.DownloadBytes != 0 ||
		q.Target.Identity.Protocol != routing.TargetTCP ||
		s == nil || !validScopedSelection(*s) ||
		f.trial != nil || f.shortRetry != nil || chain.custody == nil || until <= now {
		learningCounts.quietIneligible.Add(1)
		return e
	}
	comparison := s.RankBasis == string(routing.RoutePlanReasonShortExploration)
	if comparison {
		if !e.canContinueQuietComparison(f, x, w, now) {
			learningCounts.quietIneligible.Add(1)
			return e
		}
	} else if x.CandidateIdentity != q.OriginalCandidateIdentity || s.ActualAttemptLane != "rank_selected" || s.SelectedCandidateIdentity != x.CandidateIdentity {
		learningCounts.quietIneligible.Add(1)
		return e
	} else if !e.quietBudgetAvailable(f.facts.StartedAtUnixMS, now) {
		learningCounts.quietActive.Add(1)
		learningCounts.quietBudgetHeld.Add(1)
		return e
	}
	started := f.facts.StartedAtUnixMS
	if e.quiet != nil && e.quiet.until > now {
		started = min(started, e.quiet.started)
	}
	if e.transfer != nil && now < e.transfer.Decision.ValidUntilUnixMS || e.bulkActivity != nil && now < e.bulkActivity.until {
		learningCounts.quietActive.Add(1)
		learningCounts.quietTransferHeld.Add(1)
		return e
	}
	if started <= 0 || scopedTransferChainWithdrawn(e) || !scopedComparisonWriteCurrent(e) ||
		!sameEnhancementLearningCandidates(q.Candidates, e.candidates) {
		learningCounts.quietActive.Add(1)
		return e
	}
	if e.hasReplySince(x.CandidateIdentity, started, now) {
		learningCounts.quietActive.Add(1)
		learningCounts.quietResponseSeen.Add(1)
		return e
	}
	original := &f.lease.private.binding
	if !p.collection.private.catalog.matchedProfileFallback(q) || !original.permitsFallbackComparison(q) ||
		!p.collection.private.catalog.shortExplorationAllowed(f.lease, q) ||
		!scopedTransferControlEnabled(p.collection.private.store, p.profile.ID, q.Target.Identity) {
		learningCounts.quietDenied.Add(1)
		return e
	}
	var wait time.Duration
	var ok bool
	if x.CloseFailed {
		// A failed Close alone never qualifies. Only the native receipt can
		// establish that the peer had already finished both stream halves.
		if receipt, valid := w.(interface{ TargetTCPPeerQuietWait() (time.Duration, bool) }); valid {
			wait, ok = receipt.TargetTCPPeerQuietWait()
		}
		if !ok {
			learningCounts.quietCloseRejected.Add(1)
			return e
		}
		learningCounts.quietPeerFinished.Add(1)
	} else if receipt, valid := w.(interface{ TargetTCPQuietWait() (time.Duration, bool) }); valid {
		wait, ok = receipt.TargetTCPQuietWait()
	}
	if !ok || len(x.Windows) == 0 {
		learningCounts.quietNoProof.Add(1)
		return e
	}
	tail := x.Windows[len(x.Windows)-1]
	life := time.Duration(tail.ObservedUnixNS - f.facts.StartedUnixNS)
	if !tail.Terminal || tail.DownloadEndBytes != 0 || uint64(tail.UploadEndBytes) != x.UploadBytes {
		learningCounts.quietNoProof.Add(1)
		return e
	}
	// A peer closing after exactly one eligible ClientHello and before
	// any reply supplies stronger evidence than silence.
	// Only change the next natural connection, never retry this socket.
	helloStopped := false
	if receipt, valid := w.(interface{ TargetTCPHelloPeerStop() bool }); valid && !x.CloseFailed {
		helloStopped = receipt.TargetTCPHelloPeerStop()
	}
	if wait <= 0 || wait > life || life > 30*time.Second || x.ObservedAtUnixMS != tail.ObservedUnixNS/1_000_000 {
		learningCounts.quietDuration.Add(1)
		return e
	}
	// A media client may cancel each fetch long before a generic silent
	// stream qualifies. Require two successive, independently closed HTTP
	// requests on the original. Do not shorten the opaque TCP threshold
	// or rotate another member on one short wait by a comparison socket.
	shortFetch := !helloStopped && wait < 6*time.Second
	if shortFetch {
		request, known := w.(interface{ TargetTCPUnansweredFetch() bool })
		if comparison || x.CloseFailed || wait < 2*time.Second || life > 6*time.Second || !known || !request.TargetTCPUnansweredFetch() {
			learningCounts.quietDuration.Add(1)
			return e
		}
		learningCounts.quietShortFetch.Add(1)
	}
	prev := e.quiet
	// The original can finish on either side of the challenger's first
	// reply. Its silent terminal cannot erase that paid comparison. An
	// actual reply on the original still ends the run via endQuietRun.
	if !comparison && prev != nil && prev.shortFetch && prev.until > now &&
		(prev.reply != "" || p.pendingOpeningTrial(f.key, now)) {
		return e
	}
	if comparison {
		// Each follow-up is bound to the original observations, even
		// when a later peer closes immediately after ClientHello.
		h := *prev
		h.silent = append(slices.Clone(h.silent), quietMember{id: x.CandidateIdentity, chain: chain})
		h.closed, h.attempt = x.ObservedAtUnixMS, x.AttemptID
		h.until = min(h.until, until, e.shortOffer.until)
		return e.offerQuietMember(q, original, &h, e.shortBudget, now)
	}
	if prev != nil && (prev.attempt == x.AttemptID || prev.overlap != nil && prev.overlap.attempt == x.AttemptID) {
		learningCounts.quietOverlap.Add(1)
		return e
	}
	if prev != nil && f.facts.StartedAtUnixMS <= prev.closed {
		learningCounts.quietOverlap.Add(1)
		if shortFetch && prev.shortFetch && prev.until > now && prev.original == x.CandidateIdentity &&
			f.facts.StartedAtUnixMS > prev.started && x.ObservedAtUnixMS > prev.closed &&
			(prev.overlap == nil || x.ObservedAtUnixMS > prev.overlap.closed) &&
			sameScopedSelectionChainMetadata(prev.chain.metadata, chain.metadata) &&
			scopedNativeChainCaptureCurrent(prev.chain) {
			h := *prev
			h.overlap = &quietFetchOverlap{attempt: x.AttemptID, closed: x.ObservedAtUnixMS, until: until, chain: chain}
			e.quiet = &h
		}
		return e
	}
	// A brief fetch must neither consume nor replace a stronger live wait.
	if shortFetch && prev != nil && !prev.shortFetch && prev.until > now {
		return e
	}
	current := &scopedQuietHistory{original: x.CandidateIdentity, attempt: x.AttemptID, started: f.facts.StartedAtUnixMS, closed: x.ObservedAtUnixMS, until: until, chain: chain, shortFetch: shortFetch}
	e.quiet = current
	if !helloStopped {
		if prev == nil {
			learningCounts.quietFirst.Add(1)
			return e
		}
		if prev.until <= now || prev.original != current.original || prev.shortFetch != shortFetch ||
			!sameScopedSelectionChainMetadata(prev.chain.metadata, chain.metadata) || !scopedNativeChainCaptureCurrent(prev.chain) ||
			shortFetch && !prev.attachFetchOverlap(current, now) {
			learningCounts.quietReset.Add(1)
			return e
		}
		current.until = min(current.until, prev.until)
		current.started = prev.started
	}
	budget := e.shortBudget
	if budget == nil || now >= budget.StartedUnixMS+defaultTransferDecisionTTLMS {
		budget = &runtimeShortExplorationBudget{StartedUnixMS: now, Reserved: make([]uint16, len(e.candidates))}
	}
	return e.offerQuietMember(q, original, current, budget, now)
}

// A completed latency comparison should not disable recovery for the rest
// of its five-minute window. Share its remaining debits only after settlement
// and only for a *subsequent* wait. A restored debit alone, an unresolved
// offer or an earlier quiet comparison cannot issue another one.
func (e *runtimeEnhancementTargetLearningEntry) quietBudgetAvailable(started, now int64) bool {
	if e.awaitingShortResult(now) {
		return false
	}
	b, o, a := e.shortBudget, e.shortOffer, e.shortAttempt
	if b == nil || now >= b.StartedUnixMS+defaultTransferDecisionTTLMS {
		return true
	}
	return len(b.Reserved) == len(e.candidates) && o != nil && o.quiet == nil && o.recheck == nil &&
		o.issued >= b.StartedUnixMS && o.claimedAt.Load() > 0 && a.offer == o && a.terminal && a.answered && a.at < started
}

// A sibling cannot be sampled merely because the previous request is still
// outstanding. Require the exact claimed natural trial and its own terminal.
func (e *runtimeEnhancementTargetLearningEntry) canContinueQuietComparison(f *runtimeScopedTransferFlow, x RuntimeEnhancementTargetOutcome, w RuntimeEnhancementTargetOutcomeWitness, now int64) bool {
	q, h, o, a, b := x.Query, e.quiet, e.shortOffer, e.shortAttempt, e.shortBudget
	if q.OriginalAdapter != "DIRECT" || len(q.Candidates) < 3 || h == nil || h.reply != "" || h.original != q.OriginalCandidateIdentity ||
		o == nil || o.quiet != h || o.original != h.original || o.until <= now || h.until <= now ||
		b == nil || len(b.Reserved) != len(e.candidates) || b.StartedUnixMS > o.issued || now >= b.StartedUnixMS+defaultTransferDecisionTTLMS ||
		f.facts.StartedAtUnixMS <= h.closed || h.waitingOn(o.candidate) || e.hasReplySince(h.original, h.started, now) ||
		!f.lease.private.binding.directBackupSet(q) || !scopedNativeChainCaptureCurrent(h.chain) {
		return false
	}
	if !o.carriedQuietFallback(x, w) && (x.Selection.ActualAttemptLane != "rank_selected" ||
		x.Selection.SelectedCandidateIdentity != x.CandidateIdentity || o.candidate != x.CandidateIdentity ||
		a.offer != o || a.id != x.AttemptID || !a.terminal || a.answered || a.at != x.ObservedAtUnixMS) {
		return false
	}
	i := e.candidateIndex(o.candidate)
	claimed := o.claimedAt.Load()
	return i >= 0 && h.debit > 0 && b.Reserved[i] == h.debit && claimed >= o.issued && claimed > 0 && claimed <= f.facts.StartedAtUnixMS &&
		h.silentCurrent(context.Background(), nil)
}

func (h *scopedQuietHistory) silentCurrent(ctx context.Context, captures map[string]runtimeScopedNativeChainCapture) bool {
	if h.overlap != nil && !scopedNativeChainCaptureCurrentWithContext(ctx, h.overlap.chain) {
		return false
	}
	for _, m := range h.silent {
		if captures != nil && !sameScopedSelectionChainMetadata(m.chain.metadata, captures[m.id].metadata) ||
			!scopedNativeChainCaptureCurrentWithContext(ctx, m.chain) {
			return false
		}
	}
	return true
}

// Spend one natural request at a time, at most once per distinct authorized
// member. The immutable previous ledger must not see a later reservation.
func (e runtimeEnhancementTargetLearningEntry) offerQuietMember(q RuntimeEnhancementTargetQuery, original *RuntimeEnhancementBinding, current *scopedQuietHistory, ledger *runtimeShortExplorationBudget, now int64) runtimeEnhancementTargetLearningEntry {
	blocked := e.coverageBlocked(q.Target.Identity, now)
	current.until = min(current.until, ledger.StartedUnixMS+defaultTransferDecisionTTLMS)
	index := -1
	var bestWait uint32
	for _, c := range q.Candidates {
		i := e.candidateIndex(c.Identity)
		if i < 0 || ledger.Reserved[i] >= shortExplorationSamples || blocked&(1<<uint(i)) != 0 || current.waitingOn(c.Identity) ||
			(q.OriginalAdapter != "DIRECT" && c.Direction != "direct") || !original.allowsShortCandidate(q, c) ||
			e.hasReplySince(c.Identity, current.started, now) || scopedTransferCandidateChainWithdrawn(e, c.Identity) {
			continue
		}
		// An older reply may order a new comparison but cannot count as
		// its answer. Never spend a second debit on an unresolved trial.
		rows := scopedResponseStartSamples(e, c.Identity, now, true)
		if len(rows) < int(ledger.Reserved[i]) {
			continue
		}
		wait := backupSampleWait(rows)
		if index < 0 || wait > 0 && (bestWait == 0 || wait < bestWait) {
			index, bestWait = i, wait
		}
	}
	if index < 0 {
		learningCounts.quietNoCandidate.Add(1)
		return e
	}
	budget := *ledger
	budget.Reserved = slices.Clone(ledger.Reserved)
	budget.Reserved[index]++
	current.debit = budget.Reserved[index]
	e.shortBudget, e.quiet = &budget, current
	e.shortOffer = &runtimeShortExplorationOffer{original: current.original, candidate: e.candidates[index].Identity, issued: now, until: current.until, quiet: current, firstMeasurement: bestWait == 0}
	learningCounts.quietOffered.Add(1)
	if current.shortFetch {
		learningCounts.quietFetchOffered.Add(1)
	}
	return e
}

// Seal only a response from the comparison itself. The per-path ledger
// evicts old attempt IDs after a handful of requests. Later two-way replies
// on that branch may keep their own availability while this distinction is
// live, but never renew the original comparison or its DNS deadline.
func (e runtimeEnhancementTargetLearningEntry) observeQuietReply(x RuntimeEnhancementTargetOutcome, w RuntimeEnhancementTargetOutcomeWitness, chain runtimeScopedNativeChainCapture, healthUntil, now int64) runtimeEnhancementTargetLearningEntry {
	e = e.endQuietRun(x.CandidateIdentity, x.ObservedAtUnixMS)
	o, s := e.shortOffer, x.Selection
	if e.quiet == nil || healthUntil <= now || s == nil || s.RankBasis != string(routing.RoutePlanReasonShortExploration) ||
		chain.custody == nil || x.CloseFailed || x.UploadBytes == 0 || x.DownloadBytes == 0 {
		return e
	}
	q := *e.quiet
	if o == nil {
		// A live opening pays through the batch CAS, not the closed
		// comparison ledger. Only its own still-current wait can benefit.
		source, ok := w.(shortAttemptWitness)
		if !ok || e.shortBudget != nil || now >= q.until {
			return e
		}
		ticket := source.TargetTCPSelectionTicket()
		if !ticket.QuietComparisonCarried(x) || ticket.private.openingWait != e.quiet ||
			x.StartedAtUnixMS < ticket.private.issued || now >= ticket.private.until {
			return e
		}
	} else {
		if o.quiet != e.quiet || o.claimedAt.Load() <= 0 || x.StartedAtUnixMS < o.claimedAt.Load() || now >= o.until {
			return e
		}
		if !o.carriedQuietFallback(x, w) && (s.ActualAttemptLane != "rank_selected" ||
			x.Selection.SelectedCandidateIdentity != o.candidate || x.CandidateIdentity != o.candidate ||
			e.shortAttempt.offer != o || e.shortAttempt.id != x.AttemptID) {
			return e
		}
		q.until = min(q.until, o.until)
	}
	// The allocation must still be valid when sealing this reply. It is
	// never used to dial again. Keep the two authenticated observations
	// only until the earlier passive/DNS deadline. A later visit must
	// independently obtain authority and project live bidirectional data.
	q.until = min(q.until, healthUntil)
	q.reply, q.replyChain = x.CandidateIdentity, chain
	e.quiet = &q
	return e
}

// Return the actual responding path once per projection. Only that path's
// ordinary evidence may win, never a fabricated failure for a quiet stream.
func (e *runtimeEnhancementTargetLearningEntry) quietReply(ctx context.Context, snapshot routing.TargetEvidenceSnapshot, original string, now int64) (routing.BoundPathRef, bool) {
	q := e.quiet
	if q == nil || q.original != original || q.reply == "" || now >= q.until || q.started <= 0 ||
		e.hasReplySince(original, q.started, now) || !q.silentCurrent(ctx, nil) ||
		!scopedNativeChainCaptureCurrentWithContext(ctx, q.replyChain) || !scopedNativeChainCaptureCurrentWithContext(ctx, q.chain) {
		return routing.BoundPathRef{}, false
	}
	i := e.candidateIndex(q.reply)
	if i < 0 || i >= len(e.paths) {
		return routing.BoundPathRef{}, false
	}
	path := e.paths[i]
	for _, r := range snapshot.Records {
		if r.Key.Path != path || r.Key.Level != routing.TargetEvidenceBidirectional || r.Key.VerificationID != "" {
			continue
		}
		for _, v := range r.Events {
			if v.StartedAtUnixMS >= q.closed && v.Outcome == routing.TargetEvidenceSuccess && v.ValidUntilUnixMS > now {
				return path, true
			}
		}
	}
	return routing.BoundPathRef{}, false
}

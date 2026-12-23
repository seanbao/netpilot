package appservice

import (
	"slices"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// A new comparison on an open relay needs explicit concurrent fallback
// permission. A local FIN is not proof of a completed, failed or replayable
// transaction. Only accept a genuine native wait with a live veto.
func postHelloInterval(w RuntimeEnhancementTargetOutcomeWitness, facts RuntimeEnhancementTargetOutcome, f *runtimeScopedTransferFlow) (time.Duration, <-chan struct{}) {
	if smallCompletedExchange(facts) {
		if r, ok := w.(interface{ TargetTCPPostHelloWait() (time.Duration, bool) }); ok {
			if d, ok := r.TargetTCPPostHelloWait(); ok {
				return d, nil
			}
		}
	} else if facts.Kind == "transport_progress" && responseMeasurementAllowed(facts) &&
		f != nil && f.lease != nil && f.lease.private != nil && f.learner != nil && f.learner.collection != nil && f.learner.collection.private != nil &&
		f.lease.private.binding.allowsTLSHelloRace(f.learner.collection.private.planning.Behavior) {
		if r, ok := w.(interface {
			TargetTCPPendingPostHello() (time.Duration, <-chan struct{})
		}); ok {
			if d, abort := r.TargetTCPPendingPostHello(); abort != nil && postHelloActive(abort) {
				return d, abort
			}
		}
	}
	return 0, nil
}

func postHelloActive(abort <-chan struct{}) bool {
	select {
	case <-abort:
		return false
	default:
		return true
	}
}

// A single live observation must cost at least the same total blocked
// read time as two independent waits. It buys no ongoing preference.
// Only monotonic native read time counts toward this stricter threshold.
const (
	postHelloWatchMin = 2500 * time.Millisecond // native read watch, live evidence only
	postHelloWaitMin  = 4 * time.Second
	postHelloWaitMax  = 15 * time.Second
)

type postHelloPair [2]<-chan struct{}

func (p postHelloPair) active() bool { return postHelloActive(p[0]) && postHelloActive(p[1]) }

// The sustained preference requires two similar waits on distinct,
// strictly sequential sockets. A reply that overtakes an old terminal
// cancels the opportunity. A one-shot live retry cannot supply this pair.
func postHelloReceipts(rows []runtimeScopedResponseStart, now, issued int64) (int64, postHelloPair) {
	if len(rows) < 2 {
		return 0, postHelloPair{}
	}
	var first, last *runtimeScopedResponseStart
	for i := range rows {
		row := &rows[i]
		if last == nil || row.StartedAtUnixMS > last.StartedAtUnixMS {
			first, last = last, row
		} else if first == nil || row.StartedAtUnixMS > first.StartedAtUnixMS {
			first = row
		}
	}
	if first.StartedAtUnixMS <= 0 || first.AttemptID == "" || last.AttemptID == "" ||
		first.ObservedAtUnixMS < first.StartedAtUnixMS || last.ObservedAtUnixMS < last.StartedAtUnixMS ||
		first.postHelloClosed <= 0 || last.postHelloClosed <= 0 || last.postHelloClosed > issued || now < issued ||
		first.AttemptID == last.AttemptID || first.explored || last.explored ||
		first.postHelloBlocked > 0 && first.postHelloBlocked < postHelloWaitMin ||
		last.postHelloBlocked > 0 && last.postHelloBlocked < postHelloWaitMin ||
		first.CandidateIdentity != last.CandidateIdentity || first.postHelloClosed >= last.StartedAtUnixMS ||
		!sameScopedSelectionChainMetadata(first.chain.metadata, last.chain.metadata) {
		return 0, postHelloPair{}
	}
	a, b := first.postHelloClosed-first.ObservedAtUnixMS, last.postHelloClosed-last.ObservedAtUnixMS
	pair := postHelloPair{first.postHelloCancel, last.postHelloCancel}
	if min(a, b) < postHelloWaitMin.Milliseconds() || max(a, b) > 19_000 || max(a, b) > min(a, b)+1000 || !pair.active() {
		return 0, postHelloPair{}
	}
	return min(first.ValidUntilUnixMS, last.ValidUntilUnixMS, first.postHelloClosed+shortSlowRetryMS, last.postHelloClosed+responseComparisonTTLMS), pair
}

// A single long wait or two closely spaced, independently blocked
// reads can buy one trial. Only a native, currently pending half-close
// qualifies. In both cases the exact competing race must still be known.
func (s *runtimeScopedResponseStart) pendingRead(now int64) bool {
	return s.postHelloCancel != nil && postHelloActive(s.postHelloCancel) && !s.explored &&
		s.postHelloBlocked >= postHelloWatchMin && s.postHelloBlocked <= postHelloWaitMax &&
		s.StartedAtUnixMS > 0 && s.ObservedAtUnixMS >= s.StartedAtUnixMS &&
		s.postHelloClosed-s.ObservedAtUnixMS+1 >= s.postHelloBlocked.Milliseconds() && s.postHelloClosed <= now &&
		s.ShortExchangeMS == 0 && s.InitialDataMS == 0 && s.PayloadMS == 0 && s.burst.ms == 0 &&
		s.AttemptID != "" && s.ValidUntilUnixMS > now
}

// A ServerHello on a socket that subsequently stopped progressing is
// still useful diagnostic history, never a speed vote. A repeated or
// long, still-valid wait also makes first-flight timing alone insufficient
// on the same path. Keep real byte milestones. A late response withdraws
// the veto without changing any observation, health, debit or lifetime.
// Call only with detached current samples of one authorized candidate.
func deliveredTimings(rows []runtimeScopedResponseStart) []runtimeScopedResponseStart {
	var earliestClose, latestStart int64
	var seen, requireProgress bool
	for i := range rows {
		r := &rows[i]
		if r.postHelloClosed == 0 {
			continue
		}
		seen = true
		if postHelloActive(r.postHelloCancel) && r.postHelloBlocked >= postHelloWatchMin {
			if earliestClose == 0 || r.postHelloClosed < earliestClose {
				earliestClose = r.postHelloClosed
			}
			latestStart = max(latestStart, r.StartedAtUnixMS)
			requireProgress = requireProgress || r.postHelloBlocked >= 2*postHelloWaitMin
		}
	}
	if !seen {
		return rows
	}
	requireProgress = requireProgress || latestStart > earliestClose
	return slices.DeleteFunc(rows, func(r runtimeScopedResponseStart) bool {
		return r.postHelloClosed != 0 || requireProgress && r.ShortExchangeMS == 0 && r.InitialDataMS == 0 && r.burst.ms == 0
	})
}

func (e *runtimeEnhancementTargetLearningEntry) liveRetryPeer(rows []runtimeScopedResponseStart, now int64) (string, int64, postHelloPair) {
	r := e.lastTLSHelloRace
	if len(rows) == 0 || len(rows) > 2 || r == nil || r.ClientHelloToServerHelloUS == 0 || r.WinnerAttemptID == "" || r.PrimaryCandidateIdentity == r.SecondaryCandidateIdentity {
		return "", 0, postHelloPair{}
	}
	last := &rows[0]
	var prior *runtimeScopedResponseStart
	if len(rows) == 2 {
		prior = &rows[1]
		if last.StartedAtUnixMS < prior.StartedAtUnixMS {
			prior, last = last, prior
		}
	}
	if !last.pendingRead(now) || now-last.postHelloClosed > observationFreshnessMS {
		return "", 0, postHelloPair{}
	}
	pair := postHelloPair{nil, last.postHelloCancel}
	until := min(last.ValidUntilUnixMS, last.postHelloClosed+liveFetchWindowMS)
	winner := last
	if prior == nil {
		if last.postHelloBlocked < 2*postHelloWaitMin {
			return "", 0, postHelloPair{}
		}
	} else {
		// Two short independent application deadlines often cost less
		// than one long timeout. They can never create a preference.
		// The client must have asked again while the first wait was live.
		gap := last.StartedAtUnixMS - prior.postHelloClosed
		if gap <= 0 || gap > observationFreshnessMS || !prior.pendingRead(now) ||
			max(prior.postHelloBlocked, last.postHelloBlocked) >= postHelloWaitMin ||
			max(prior.postHelloBlocked, last.postHelloBlocked)-min(prior.postHelloBlocked, last.postHelloBlocked) > 500*time.Millisecond ||
			prior.AttemptID == last.AttemptID || prior.postHelloCancel == last.postHelloCancel ||
			prior.CandidateIdentity != last.CandidateIdentity || !sameScopedSelectionChainMetadata(prior.chain.metadata, last.chain.metadata) {
			return "", 0, postHelloPair{}
		}
		if prior.AttemptID == r.WinnerAttemptID {
			winner = prior
		}
		pair[0] = prior.postHelloCancel
		until = min(until, prior.ValidUntilUnixMS)
	}
	if winner.AttemptID != r.WinnerAttemptID || winner.CandidateIdentity != r.WinnerCandidateIdentity ||
		r.ObservedAtUnixMS < winner.StartedAtUnixMS || r.ObservedAtUnixMS > winner.postHelloClosed {
		return "", 0, postHelloPair{}
	}
	peer := r.PrimaryCandidateIdentity
	if peer == r.WinnerCandidateIdentity {
		peer = r.SecondaryCandidateIdentity
	} else if r.SecondaryCandidateIdentity != r.WinnerCandidateIdentity {
		return "", 0, postHelloPair{}
	}
	if peer == "" {
		return "", 0, postHelloPair{}
	}
	return peer, until, pair
}

func (e runtimeEnhancementTargetLearningEntry) offerAfterHello(f *runtimeScopedTransferFlow, x RuntimeEnhancementTargetOutcome, rows []runtimeScopedResponseStart, now, collectionUntil int64) runtimeEnhancementTargetLearningEntry {
	q := x.Query
	if !e.nativeAuthenticated || scopedTransferChainWithdrawn(e) || !scopedComparisonWriteCurrent(e) ||
		e.transfer != nil && e.transfer.Decision.ValidUntilUnixMS > now || e.bulkActivity != nil && e.bulkActivity.until > now ||
		e.trial != nil {
		return e
	}
	issued := now
	if retry := f.shortRetry; retry != nil {
		o := retry.offer
		if o == nil || !o.postHello || e.shortOffer != nil || e.shortBudget == nil || e.shortBudget != retry.budget ||
			o.source != x.CandidateIdentity || o.original != q.OriginalCandidateIdentity || o.claimedAt.Load() != 0 ||
			o.sourceWindow != x.Windows[len(x.Windows)-1].Sequence || now >= o.until {
			return e
		}
		issued = o.issued
	}
	until, pair := postHelloReceipts(rows, now, issued)
	var peer string
	if until == 0 && x.Kind == "transport_progress" && x.Selection != nil &&
		(x.Selection.ActualAttemptLane == "tls_hello_race" || len(rows) == 2 && x.Selection.ActualAttemptLane == "rank_selected" && x.Selection.SelectedCandidateIdentity == x.CandidateIdentity) &&
		x.Trial == nil && f.learner != nil && f.learner.collection != nil && f.learner.collection.private != nil &&
		f.lease.private.binding.allowsTLSHelloRace(f.learner.collection.private.planning.Behavior) {
		peer, until, pair = e.liveRetryPeer(rows, now)
	}
	until = min(collectionUntil, until)
	if until <= now {
		return e
	}
	// Prefer returning to the rule if its alternate was the waiting path.
	// Otherwise compare directions only inside this exact MATCH grant.
	from := slices.IndexFunc(q.Candidates, func(c routing.ScopedNativeRankCandidate) bool { return c.Identity == x.CandidateIdentity })
	if from < 0 {
		return e
	}
	for _, c := range q.Candidates {
		if (peer != "" && c.Identity != peer) || c.Direction == q.Candidates[from].Direction ||
			(x.CandidateIdentity != q.OriginalCandidateIdentity && c.Identity != q.OriginalCandidateIdentity) ||
			!f.lease.private.binding.allowsRecheck(q, x.CandidateIdentity, c) || scopedTransferCandidateChainWithdrawn(e, c.Identity) {
			continue
		}
		// A later pair must find the same reserved participant even when
		// several other members of an authorized backup group precede it.
		if old := e.shortOffer; old != nil && old.retryOnly && old.candidate != c.Identity {
			continue
		}
		i := slices.Index(e.candidates, c)
		if i < 0 {
			return e
		}
		// The original flow may retry a failed publication, never extend
		// or reassign a debit that survived withdrawal.
		if retry := f.shortRetry; retry != nil {
			if retry.offer.retryOnly == (peer != "") && retry.offer.candidate == c.Identity && retry.offer.until <= until && retry.offer.waits == pair {
				e.shortOffer = retry.offer
			}
			return e
		}
		if budget := e.shortBudget; budget != nil && now < budget.StartedUnixMS+defaultTransferDecisionTTLMS {
			// The first retry might never have arrived. Let a genuine second
			// wait use the same unclaimed debit for the same peer. The CAS
			// fences old readers before we publish the stronger pair. Never
			// issue a second trial or revive a withdrawn or restored allowance.
			old := e.shortOffer
			if peer != "" || old == nil || !old.retryOnly || old.candidate != c.Identity || old.source != x.CandidateIdentity ||
				old.original != q.OriginalCandidateIdentity || old.waits[1] == nil || old.waits[1] != pair[0] ||
				old.issued != budget.StartedUnixMS || i >= len(budget.Reserved) || budget.Reserved[i] != 1 ||
				!old.claimedAt.CompareAndSwap(0, -1) {
				return e
			}
			until = min(until, budget.StartedUnixMS+defaultTransferDecisionTTLMS)
		} else {
			budget := &runtimeShortExplorationBudget{StartedUnixMS: now, Reserved: make([]uint16, len(e.candidates))}
			budget.Reserved[i] = 1
			e.shortBudget = budget
		}
		e.shortOffer = &runtimeShortExplorationOffer{original: q.OriginalCandidateIdentity, candidate: c.Identity, source: x.CandidateIdentity, postHello: true, retryOnly: peer != "", waits: pair, issued: now, until: until, sourceWindow: x.Windows[len(x.Windows)-1].Sequence}
		break
	}
	return e
}

func (t *runtimeScopedSelectionTicket) waitingSourceCurrent(e *runtimeEnhancementTargetLearningEntry, o *runtimeShortExplorationOffer, now int64) bool {
	// Recheck the original wait evidence and actual source chain.
	c, ok := t.captures[o.source]
	if !ok {
		return false
	}
	var buf [maxResponseStartsPerCandidate]runtimeScopedResponseStart
	rows := e.appendResponseStarts(buf[:0], o.source, now, now, true)
	until, pair := postHelloReceipts(rows, now, o.issued)
	if o.retryOnly {
		var peer string
		peer, until, pair = e.liveRetryPeer(rows, now)
		if peer == "" || peer != o.candidate {
			return false
		}
	}
	if until < o.until || pair != o.waits || pair != (postHelloPair{}) && !t.lease.private.binding.allowsTLSHelloRace(t.learner.collection.private.planning.Behavior) {
		return false
	}
	for _, s := range rows {
		if !sameScopedSelectionChainMetadata(s.chain.metadata, c.metadata) {
			return false
		}
	}
	return true
}

// The comparison itself must have finished a measured exchange on the
// exact socket, including a later response. ServerHello alone, a retry or
// bytes arriving on another socket cannot retain the measured exit.
func (t *runtimeScopedSelectionTicket) postHelloReply(e *runtimeEnhancementTargetLearningEntry, now, through int64) *runtimeShortExplorationOffer {
	o, a := e.shortOffer, e.shortAttempt
	if o == nil || !o.postHello || o.retryOnly || o.until <= through || !e.nativeAuthenticated || !scopedComparisonWriteCurrent(*e) ||
		a.offer != o || !a.terminal || !a.answered || !a.shortReply || !a.postHelloReply || a.at > now ||
		o.until > e.shortCollectionDeadline(now) || scopedTransferChainWithdrawn(*e) {
		return nil
	}
	q := t.facts.Query
	c := slices.IndexFunc(q.Candidates, func(v routing.ScopedNativeRankCandidate) bool { return v.Identity == o.candidate })
	cat := t.learner.collection.private.catalog
	if c < 0 || o.original != q.OriginalCandidateIdentity || !cat.matchedProfileFallback(q) || !cat.shortExplorationAllowed(t.lease, q) ||
		!t.lease.private.binding.permitsFallbackComparison(q) || !t.lease.private.binding.allowsRecheck(q, o.source, q.Candidates[c]) ||
		!sameEnhancementLearningCandidates(q.Candidates, e.candidates) ||
		!scopedTransferControlEnabled(t.learner.collection.private.store, t.key.Scope.ProfileID, t.key.Target) {
		return nil
	}
	claimed := o.claimedAt.Load()
	if claimed <= 0 || a.at < claimed || !t.waitingSourceCurrent(e, o, now) {
		return nil
	}
	for _, s := range e.responseStarts {
		if s.AttemptID == a.id && s.CandidateIdentity == o.candidate && s.explored &&
			s.postHelloClosed == 0 && a.at >= s.ObservedAtUnixMS && a.at-s.StartedAtUnixMS <= 2001 &&
			s.StartedAtUnixMS >= claimed && s.StartedAtUnixMS >= e.responseCut(o.candidate) &&
			s.ValidUntilUnixMS > through && sameScopedSelectionChainMetadata(s.chain.metadata, t.captures[o.candidate].metadata) &&
			scopedNativeChainCaptureCurrent(s.chain) {
			return o
		}
	}
	return nil
}

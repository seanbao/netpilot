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

type postHelloPair [2]<-chan struct{}

func (p postHelloPair) active() bool { return postHelloActive(p[0]) && postHelloActive(p[1]) }

// An encrypted upload that never drew another byte before local shutdown
// can be a normal operation. Only two similar waits on different, strictly
// sequential sockets can fund one comparison. A later reply, including one
// that overtakes an old terminal receipt, cancels the opportunity.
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
		first.CandidateIdentity != last.CandidateIdentity || first.postHelloClosed >= last.StartedAtUnixMS ||
		!sameScopedSelectionChainMetadata(first.chain.metadata, last.chain.metadata) {
		return 0, postHelloPair{}
	}
	a, b := first.postHelloClosed-first.ObservedAtUnixMS, last.postHelloClosed-last.ObservedAtUnixMS
	pair := postHelloPair{first.postHelloCancel, last.postHelloCancel}
	if min(a, b) < 4000 || max(a, b) > 19_000 || max(a, b) > min(a, b)+1000 || !pair.active() {
		return 0, postHelloPair{}
	}
	return min(first.ValidUntilUnixMS, last.ValidUntilUnixMS, first.postHelloClosed+shortSlowRetryMS, last.postHelloClosed+responseComparisonTTLMS), pair
}

func (e runtimeEnhancementTargetLearningEntry) offerAfterHello(f *runtimeScopedTransferFlow, x RuntimeEnhancementTargetOutcome, rows []runtimeScopedResponseStart, now, collectionUntil int64) runtimeEnhancementTargetLearningEntry {
	q := x.Query
	if !e.nativeAuthenticated || scopedTransferChainWithdrawn(e) || !scopedComparisonWriteCurrent(e) ||
		e.transfer != nil && e.transfer.Decision.ValidUntilUnixMS > now || e.bulkActivity != nil && e.bulkActivity.until > now ||
		e.trial != nil || f.shortRetry == nil && e.shortBudget != nil && now < e.shortBudget.StartedUnixMS+defaultTransferDecisionTTLMS {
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
		if c.Direction == q.Candidates[from].Direction || x.CandidateIdentity != q.OriginalCandidateIdentity && c.Identity != q.OriginalCandidateIdentity ||
			!f.lease.private.binding.allowsRecheck(q, x.CandidateIdentity, c) || scopedTransferCandidateChainWithdrawn(e, c.Identity) {
			continue
		}
		i := slices.Index(e.candidates, c)
		if i < 0 {
			return e
		}
		// The original flow may retry a failed publication, never extend
		// or reassign a debit that survived withdrawal.
		if retry := f.shortRetry; retry != nil {
			if retry.offer.candidate == c.Identity && retry.offer.until <= until && retry.offer.waits == pair {
				e.shortOffer = retry.offer
			}
			return e
		}
		budget := &runtimeShortExplorationBudget{StartedUnixMS: now, Reserved: make([]uint16, len(e.candidates))}
		budget.Reserved[i] = 1
		e.shortBudget = budget
		e.shortOffer = &runtimeShortExplorationOffer{original: q.OriginalCandidateIdentity, candidate: c.Identity, source: x.CandidateIdentity, postHello: true, waits: pair, issued: now, until: until, sourceWindow: x.Windows[len(x.Windows)-1].Sequence}
		break
	}
	return e
}

func (t *runtimeScopedSelectionTicket) waitingSourceCurrent(e *runtimeEnhancementTargetLearningEntry, o *runtimeShortExplorationOffer, now int64) bool {
	// Claims and later use of the reply share the same original two
	// independent receipts and actual source chain.
	c, ok := t.captures[o.source]
	if !ok {
		return false
	}
	var buf [maxResponseStartsPerCandidate]runtimeScopedResponseStart
	rows := e.appendResponseStarts(buf[:0], o.source, now, now, true)
	until, pair := postHelloReceipts(rows, now, o.issued)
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
	if o == nil || !o.postHello || o.until <= through || !e.nativeAuthenticated || !scopedComparisonWriteCurrent(*e) ||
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

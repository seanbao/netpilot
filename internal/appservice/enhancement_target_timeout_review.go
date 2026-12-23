package appservice

import (
	"cmp"
	"slices"

	"github.com/seanbao/netpilot/internal/routing"
)

// Only live receipt identities, never restored from a stored debit.
type shortTimeoutEvidence struct {
	timeout  string
	attempts []string
}

// A dial timeout demotes a route to fallback. Infrequent connections
// would otherwise have to wait for the entire ledger to expire before
// proving recovery. Spend at most the first review in the existing
// window, and only to revisit an independently measured, faster path.
func (e *runtimeEnhancementTargetLearningEntry) timeoutReview(p *shortCoverage) (shortCoverageSelection, bool) {
	if p.paced == nil || p.measure != measureFirstReply || p.retry != nil || p.early || p.budget.Rechecks != 0 ||
		!e.nativeAuthenticated || !scopedComparisonWriteCurrent(*e) || scopedTransferChainWithdrawn(*e) || e.recentTLSRace(p.now) {
		return shortCoverageSelection{}, false
	}
	d := shortSerialDemand{source: p.primary.CandidateIdentity, attempt: p.primary.AttemptID, cadence: measureFirstReply}
	var best shortCoverageSelection
	var wait uint32
	for _, r := range e.snapshot.Records {
		if r.Key.Level != routing.TargetEvidenceDial || r.Summary.State != routing.TargetEvidenceDegraded || r.Key.VerificationID != "" || r.Key.Target != p.query.Target.Identity {
			continue
		}
		i := slices.Index(e.paths, r.Key.Path)
		if i < 0 || i >= len(e.candidates) || !p.binding.allowsRecheck(p.query, d.source, e.candidates[i]) {
			continue
		}
		d.timeoutAt = targetRankSummary(r, p.now).LastObservedUnixMS
		high, until, proof := e.timeoutReviewProof(p.query, i, p.paced, d, p.now)
		if until > p.now && (wait == 0 || high < wait) {
			wait = high
			d.timeoutEvidence = proof
			best = shortCoverageSelection{index: i, until: until, demand: d}
		}
	}
	return best, wait > 0
}

// Recompute on the claim as well. Never treat a refusal, a reset, a
// repeated timeout or a stalled response as this one isolated incident.
// No observation is removed, promoted or given a new lifetime.
func (e *runtimeEnhancementTargetLearningEntry) timeoutReviewProof(q RuntimeEnhancementTargetQuery, i int, v *pacedVisits, d shortSerialDemand, now int64) (uint32, int64, *shortTimeoutEvidence) {
	if i < 0 || i >= len(e.candidates) || i >= len(e.paths) || d.cadence != measureFirstReply || d.timeoutAt <= 0 || now-d.timeoutAt < shortSlowRetryMS ||
		v.rounds < shortExplorationSamples || v.round(v.rounds - shortExplorationSamples)[0].StartedAtUnixMS <= d.timeoutAt || e.recentTLSRace(now) {
		return 0, 0, nil
	}
	low, until := v.demand(d, now, shortExplorationSamples)
	if low == 0 || until <= now {
		return 0, 0, nil
	}
	var timeout *routing.TargetObservation
	var delivered []routing.TargetObservation
	for j := range e.snapshot.Records {
		r := &e.snapshot.Records[j]
		if r.Key.Path != e.paths[i] || r.Key.Target != q.Target.Identity || r.Key.VerificationID != "" {
			continue
		}
		if r.Key.Level == routing.TargetEvidenceBidirectional {
			delivered = r.Events
		}
		for k := range r.Events {
			fact := &r.Events[k]
			if fact.ValidUntilUnixMS <= now {
				continue
			}
			if fact.Outcome == routing.TargetEvidenceSuccess && fact.ObservedAtUnixMS >= d.timeoutAt {
				return 0, 0, nil
			}
			if fact.Outcome != routing.TargetEvidenceFailure {
				continue
			}
			if timeout != nil || r.Key.Level != routing.TargetEvidenceDial || fact.FailureCode != "dial_timeout" || fact.ObservedAtUnixMS != d.timeoutAt ||
				r.Summary.State != routing.TargetEvidenceDegraded || r.Summary.FailureCount != 1 || r.Summary.ConsecutiveFailures != 1 || r.Summary.CooldownUntilUnixMS != 0 {
				return 0, 0, nil
			}
			timeout = fact
		}
	}
	if timeout == nil || len(delivered) < 2 {
		return 0, 0, nil
	}
	until = min(until, timeout.ValidUntilUnixMS)
	// Match the latest two independent timing rounds to actual two-way
	// receipts on exactly this target, generation and response phase.
	rows := scopedResponseStartSamples(*e, e.candidates[i].Identity, now, true)
	if len(rows) < 2 || len(rows) > maxResponseStartsPerCandidate {
		return 0, 0, nil
	}
	slices.SortFunc(rows, func(a, b runtimeScopedResponseStart) int { return cmp.Compare(a.StartedAtUnixMS, b.StartedAtUnixMS) })
	var cuts [maxResponseStartsPerCandidate + 1]int
	n := responseRounds(rows, cuts[:])
	if n < 2 {
		return 0, 0, nil
	}
	recent := rows[cuts[n-2]:]
	_, high := responseRange(recent)
	if low < slowResponseThreshold(high) {
		return 0, 0, nil
	}
	if timeout.AttemptID == "" {
		return 0, 0, nil
	}
	proof := &shortTimeoutEvidence{timeout: timeout.AttemptID, attempts: make([]string, 0, len(recent))}
	for _, s := range recent {
		if s.AttemptID == "" {
			return 0, 0, nil
		}
		proof.attempts = append(proof.attempts, s.AttemptID)
		if s.ObservedAtUnixMS >= timeout.StartedAtUnixMS || !d.matchesPhase(s) || !sameScopedSelectionChainMetadata(s.chain.metadata, recent[0].chain.metadata) {
			return 0, 0, nil
		}
		limit := int64(0)
		for _, r := range delivered {
			if s.deliveredBy(&r, now) && r.ObservedAtUnixMS < timeout.StartedAtUnixMS {
				limit = max(limit, r.ValidUntilUnixMS)
			}
		}
		if limit <= now {
			return 0, 0, nil
		}
		until = min(until, limit, s.ValidUntilUnixMS)
	}
	return high, until, proof
}

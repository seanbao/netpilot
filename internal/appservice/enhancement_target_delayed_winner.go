package appservice

import "github.com/seanbao/netpilot/internal/routing"

// A losing socket is cancelled. It cannot contribute an RTT or a failure.
// It can, however, disprove an old fast response: the same peer has caught
// up from behind repeatedly before the primary received a single byte.
// Keep only one in-progress comparison and one cut per admitted branch.
type delayedWinnerWindow struct {
	before [routing.MaxRoutePlanCandidates]int64
	run    delayedWinnerRun
}

type delayedWinnerRun struct {
	primary, secondary       string
	chains                   [2]RuntimeEnhancementTargetNativeChainMetadata
	started, finished, until int64
	rounds                   uint8
}

func (e *runtimeEnhancementTargetLearningEntry) responseCut(id string) int64 {
	if e.delayedWinner != nil {
		for i, c := range e.candidates {
			if c.Identity == id {
				return e.delayedWinner.before[i]
			}
		}
	}
	return 0
}

// Called only after the original pair, winning socket, timing, ticket and
// target were authenticated. The ticket issue time precedes both dials and
// the receipt follows cleanup, so these bounds cannot split a parallel burst.
func (e *runtimeEnhancementTargetLearningEntry) observeDelayedWinner(r RuntimeEnhancementTLSHelloRace, t *runtimeScopedSelectionTicket, dnsUntil, now int64) {
	start, end := t.issued, r.ObservedAtUnixMS
	if start <= 0 || end <= start || end > now || r.UnansweredLeadMS < 50 || r.UnansweredLeadMS > end-start+1 ||
		len(e.candidates) > routing.MaxRoutePlanCandidates {
		return
	}
	until := scopedPassiveFactDeadline(end, e.snapshot.Limits.TTLMS, dnsUntil)
	if until <= now {
		return
	}
	primary, secondary := r.PrimaryCandidateIdentity, r.SecondaryCandidateIdentity
	a, okA := t.captures[primary]
	b, okB := t.captures[secondary]
	if !okA || !okB || primary == secondary {
		return
	}
	var next delayedWinnerWindow
	if e.delayedWinner != nil {
		next = *e.delayedWinner
	}
	run := next.run
	if start < run.finished {
		return
	}
	var fast int
	var latest int64
	cut := e.responseCut(primary)
	for _, s := range e.responseStarts {
		if s.CandidateIdentity != primary || s.StartedAtUnixMS < cut || s.ValidUntilUnixMS <= now ||
			!sameScopedSelectionChainMetadata(s.chain.metadata, a.metadata) {
			continue
		}
		latest = max(latest, s.ObservedAtUnixMS)
		if s.ElapsedMS > 0 && int64(s.ElapsedMS) < r.UnansweredLeadMS {
			fast++
		}
	}
	if fast < shortExplorationSamples || latest >= start {
		return
	}
	if run.primary != primary || run.secondary != secondary || run.until <= now || latest >= run.started ||
		!sameScopedSelectionChainMetadata(run.chains[0], a.metadata) || !sameScopedSelectionChainMetadata(run.chains[1], b.metadata) {
		run = delayedWinnerRun{primary: primary, secondary: secondary, started: start, until: until,
			chains: [2]RuntimeEnhancementTargetNativeChainMetadata{a.metadata, b.metadata}}
	}
	run.finished, run.until = end, min(run.until, until)
	run.rounds++
	if run.rounds >= shortExplorationSamples {
		// Withdraw only pre-change timings and their stickiness. Keep
		// availability, throughput, fallback eligibility and raw diagnostics.
		for i, c := range e.candidates {
			if c.Identity == primary {
				next.before[i] = end
			}
		}
		run = delayedWinnerRun{}
	}
	next.run = run
	e.delayedWinner = &next
}

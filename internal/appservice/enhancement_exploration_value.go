package appservice

import (
	"hash/maphash"

	"github.com/seanbao/netpilot/internal/routing"
)

// The potential gain must pay for the stagger and still leave a useful
// margin. This only invites a challenger into a cancellable TLS slot. It
// never funds a full request or treats the cancelled peer as unhealthy.
func (e *runtimeEnhancementTargetLearningEntry) roomForDiscovery(q RuntimeEnhancementTargetQuery, now int64) bool {
	win := e.lastTLSHelloRace
	if win == nil || win.ObservedAtUnixMS > now || now-win.ObservedAtUnixMS >= shortSlowRetryMS || win.ClientHelloToServerHelloUS == 0 || e.completedPassive == nil || len(q.Candidates) < 3 || e.awaitingShortResult(now) {
		return false
	}
	var direct string
	for _, c := range q.Candidates {
		if c.Direction == "direct" {
			direct = c.Identity
			break
		}
	}
	if direct == "" || len(e.completedPassive.responseStarts) != len(e.responseStarts) || win.PrimaryCandidateIdentity != direct && win.SecondaryCandidateIdentity != direct {
		return false
	}
	// A successful challenger needs the same chance to confirm. Its
	// opponent's first read and its own first response must have a real
	// margin. Consume at most the two missing comparisons.
	if win.WinnerCandidateIdentity != direct {
		if win.WinnerCandidateIdentity == q.OriginalCandidateIdentity {
			return false
		}
		n := 0
		var peak uint32
		for i := len(e.responseStarts) - 1; i >= 0; i-- {
			r := &e.responseStarts[i]
			if r.ValidUntilUnixMS <= now || r.StartedAtUnixMS < e.responseCut(r.CandidateIdentity) || r.ObservedAtUnixMS > now || now-r.ObservedAtUnixMS >= responseComparisonTTLMS || r.InitialDataMS != 0 || r.postHelloClosed != 0 || r.interactionEnd < r.ObservedAtUnixMS {
				return false
			}
			if r.CandidateIdentity == win.WinnerCandidateIdentity {
				n++
				peak = max(peak, r.ElapsedMS)
				if n >= shortExplorationSamples {
					return false
				}
			}
			if n > 0 && r.CandidateIdentity == direct {
				return meaningfulReplyLead(peak, r.ElapsedMS)
			}
		}
		return false
	}
	var count int
	var end int64 = now + 1
	// Latest actual traffic must be homogenous. An open body or delivery
	// phase change withdraws the extra handshake opportunity.
	for i := len(e.responseStarts) - 1; i >= 0; i-- {
		s := &e.responseStarts[i]
		if s.CandidateIdentity != direct || s.ValidUntilUnixMS <= now || s.StartedAtUnixMS < e.responseCut(direct) || s.ObservedAtUnixMS > now || now-s.ObservedAtUnixMS >= responseComparisonTTLMS ||
			s.explored || s.InitialDataMS != 0 || s.postHelloClosed != 0 || s.interactionEnd < s.ObservedAtUnixMS || s.interactionEnd >= end || s.ElapsedMS < explorationGainMS+promptFirstResponseMS/4 {
			return false
		}
		count++
		end = s.StartedAtUnixMS
		if count >= shortExplorationSamples {
			return true
		}
	}
	return false
}

// Rate-limit extra group coverage separately from serial sampling. A
// collision can delay an optional handshake but cannot grant permission.
// The monotonic budget is consumed only by the native claimant.
func (t *runtimeScopedSelectionTicket) claimComparison(now int64) bool {
	if t.store == nil || now < t.issued || now >= t.until {
		return false
	}
	key := trialScopeFor(t.key, t.facts.Query)
	idx := maphash.Comparable(openingSeed, key) % uint64(len(t.store.comparisons))
	slot := &t.store.comparisons[idx]
	tick, prior := trialTick(), slot.Load()
	return tick >= prior && slot.CompareAndSwap(prior, tick+trialSpanMS)
}

// An alias alone is not a service boundary. Combining independently
// authenticated service AND alias evidence makes this a narrow exception
// to the timing-only sibling policy. Every receipt must support the same
// ordered pair. Exact evidence (including a veto) always runs first.
func (s *siblingTimingProposal) serviceFirstUntil(now, through int64) int64 {
	if s == nil || s.transient || !s.corroborated || s.challenger == "" || s.until <= through {
		return 0
	}
	k := s.proof.keys
	if k.alias == "" || k.service == "" || k.aliasUntil <= through || len(s.proof.service) > maxRelatedInteractions || len(s.proof.alias) > maxRelatedInteractions {
		return 0
	}
	rows := make([]*interactionRow, 0, len(s.proof.service))
	until := min(k.aliasUntil, s.until)
	for _, r := range s.proof.service {
		if r == nil || r.target == k.target || r.profile != k.profile || r.grant != k.grant || !r.usable(now, through) {
			continue
		}
		if r.other != s.original || r.winner != s.winner {
			return 0
		}
		if r.service != k.service || r.alias != k.alias || r.aliasUntil <= through || r.firstChoiceUntil() <= through {
			continue
		}
		for _, a := range s.proof.alias {
			if a == r {
				rows = append(rows, r)
				until = min(until, r.aliasUntil, r.firstChoiceUntil())
				break
			}
		}
	}
	if !corroboratedDelivery(rows, k, now, through) {
		return 0
	}
	return until
}

func (t *runtimeScopedSelectionTicket) predictServiceOpening(in *routing.ScopedNativeRankInput, through int64) bool {
	s := t.siblingTiming
	if s == nil || in.ColdOriginalIdentity == "" || in.ProfileFallbackProtocol != routing.TargetTCP || len(in.Health) != 0 || len(in.SpeedPriors) > 0 || in.PreviousRoutePlan != nil {
		return false
	}
	until := s.serviceFirstUntil(in.NowUnixMS, through)
	if until <= through {
		return false
	}
	// Durable sibling votes only predict when current, independent
	// deliveries on this precise underlay and both same chains agree.
	v := t.learner.cache.view.Load()
	if !t.serviceCostAgrees(v, s, in.NowUnixMS) {
		return false
	}
	in.InteractionWinner = s.challenger
	in.InteractionAgainst = in.ColdOriginalIdentity
	in.ValidUntilUnixMS = min(in.ValidUntilUnixMS, until)
	t.servicePrediction = s
	t.relatedHint = &s.proof
	t.siblingTiming = nil
	return true
}

// Live delivery acts only as a veto. The three independently authorized
// service receipts are still required to propose a specific winner.
func (t *runtimeScopedSelectionTicket) serviceCostAgrees(v *runtimeEnhancementTargetLearningView, s *siblingTimingProposal, now int64) bool {
	if v == nil || v.baseline == nil || v.observedAt > now {
		return false
	}
	q := t.facts.Query
	scope := trialScopeFor(t.key, q)
	var proposed, original trialRange
	for _, c := range q.Candidates {
		if c.Identity != q.OriginalCandidateIdentity && c.Identity != s.challenger {
			continue
		}
		capture, ok := t.captures[c.Identity]
		if !ok {
			return false
		}
		samples := v.bounds(trialPath{scope, c}, t.key.Target.Value, now, capture.metadata)
		if c.Identity == q.OriginalCandidateIdentity {
			original = samples
		} else {
			proposed = samples
		}
	}
	return proposed.count >= 2 && original.count >= 2 && usefulConfirmation(proposed.high, original.low)
}

func worthBurstRetry(other []runtimeScopedResponseStart, floor uint32, now int64) bool {
	for _, s := range other {
		if s.ObservedAtUnixMS <= now && now-s.ObservedAtUnixMS < shortTrialSpacingMS && !meaningfulReplyLead(s.ElapsedMS, floor) {
			return false
		}
	}
	return true
}

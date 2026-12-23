package appservice

import "github.com/seanbao/netpilot/internal/routing"

// An opening can repeatedly finish on one branch, leaving no full exchange
// from its peer. Keep only the observed head start and the outcome of the
// real, delivered stream. Never assign latency, loss or a score to its peer.
// The source entry owns this object. It is neither a persisted preference nor
// a way to change the first carrier. Copies are immutable after publication.
type siblingTLSObservation struct {
	key                       runtimeEnhancementLearningKey
	service, primary, standby string
	attempt                   string
	start, end, until         int64
	complete, veto            bool
}

func (e *runtimeEnhancementTargetLearningEntry) observeSiblingOpening(k runtimeEnhancementLearningKey, q RuntimeEnhancementTargetQuery, t *runtimeScopedSelectionTicket, r RuntimeEnhancementTLSHelloRace, now int64) {
	if prev := e.siblingTLS; prev != nil && now < prev.until {
		// A later conflicting result can retire, never refresh, this vote.
		if !prev.veto && r.WinnerCandidateIdentity == q.OriginalCandidateIdentity {
			next := *prev
			next.veto = true
			e.siblingTLS = &next
		}
		return
	}
	if t.opening == nil || t.opening.first != t.slot || t.ranked.Plan.HedgeDelayMS != routing.OpeningHedgeDelayMS ||
		t.ranked.Plan.ReasonCode != routing.RoutePlanReasonOriginalPreferred ||
		k.Target.Kind != routing.TargetDomain || q.OriginalCandidateIdentity != r.PrimaryCandidateIdentity ||
		t.issued <= 0 || r.ObservedAtUnixMS <= t.issued || !t.lease.private.binding.permitsFallbackComparison(q) {
		return
	}
	veto := r.WinnerCandidateIdentity == r.PrimaryCandidateIdentity
	// A result helped by a sibling must never recruit the next sibling.
	// A refusal, HRR, third attempt, partial response or a near-simultaneous
	// start supplies no evidence of an unanswered lead.
	if !veto && (t.siblingTiming != nil || t.relatedHint != nil || r.UnansweredLeadMS < int64(routing.OpeningHedgeDelayMS)/2 ||
		r.UnansweredLeadMS > r.ObservedAtUnixMS-t.issued+1 || r.ClientHelloToServerHelloUS > promptFirstResponseMS*1000) {
		return
	}
	var a, b routing.ScopedNativeRankCandidate
	for _, c := range q.Candidates {
		switch c.Identity {
		case r.PrimaryCandidateIdentity:
			a = c
		case r.SecondaryCandidateIdentity:
			b = c
		}
	}
	if a.Identity == "" || b.Identity == "" || a.Direction == b.Direction || !t.lease.private.binding.allowsShortCandidate(q, b) {
		return
	}
	keys, ok := t.learner.interactionLookup(k, q, now, true)
	if !ok || keys.service == "" {
		return
	}
	until := scopedPassiveFactDeadline(t.issued, shortSlowRetryMS, q.Target.DNSValidUntilUnixMS)
	if until <= now {
		return
	}
	e.siblingTLS = &siblingTLSObservation{key: k, service: keys.service, primary: a.SemanticSHA256, standby: b.SemanticSHA256,
		start: t.issued, end: r.ObservedAtUnixMS, until: until, attempt: r.WinnerAttemptID, veto: veto}
}

// Require the same authenticated bidirectional terminal, not just the
// handshake or an unrelated success in this learning batch.
func (e *runtimeEnhancementTargetLearningEntry) confirmSiblingOpening(events map[routing.TargetObservation]bool, now int64) {
	s := e.siblingTLS
	if s == nil || now >= s.until || !e.nativeAuthenticated || len(e.paths) != len(e.candidates) {
		return
	}
	var confirmed *siblingTLSObservation
	for event, accepted := range events {
		if !accepted || event.Source != routing.TargetEvidencePassive || event.Target.Identity != s.key.Target ||
			event.ObservedAtUnixMS < s.start || event.ObservedAtUnixMS > now || event.ValidUntilUnixMS <= now {
			continue
		}
		if event.Outcome == routing.TargetEvidenceFailure && !s.veto {
			for i, c := range e.candidates {
				if c.SemanticSHA256 == s.standby && event.Key.Path == e.paths[i] {
					veto := *s
					veto.veto, veto.complete = true, true
					e.siblingTLS = &veto
					return
				}
			}
		}
		if s.complete || event.RequestID != s.attempt || event.Key.Level != routing.TargetEvidenceBidirectional || event.Key.VerificationID != "" ||
			event.Outcome != routing.TargetEvidenceSuccess || event.StartedAtUnixMS < s.start {
			continue
		}
		for _, r := range e.responseStarts {
			if r.AttemptID != s.attempt || r.interactionEnd < s.end || r.interactionEnd > now || r.StartedAtUnixMS != event.StartedAtUnixMS ||
				r.ObservedAtUnixMS > event.ObservedAtUnixMS || r.interactionEnd < event.ObservedAtUnixMS || r.ValidUntilUnixMS <= now ||
				r.postHelloClosed != 0 || r.InitialDataMS != 0 || r.PayloadMS != 0 || r.ElapsedMS == 0 {
				continue
			}
			for i, c := range e.candidates {
				if c.Identity != r.CandidateIdentity || e.paths[i] != event.Key.Path {
					continue
				}
				next := *s
				next.complete = true
				next.end = r.interactionEnd
				next.until = min(s.until, r.ValidUntilUnixMS, event.ValidUntilUnixMS)
				next.veto = s.veto || c.SemanticSHA256 != s.standby || next.end-next.start > promptExchangeMS
				// Another receipt in this same batch can still veto the win.
				// Map iteration order must not decide a success vs failure tie.
				if confirmed == nil || next.until < confirmed.until {
					confirmed = &next
				}
			}
		}
	}
	if confirmed != nil {
		e.siblingTLS = confirmed
	}
}

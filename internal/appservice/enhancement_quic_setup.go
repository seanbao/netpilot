package appservice

import (
	"slices"

	"github.com/seanbao/netpilot/internal/routing"
)

// A relay's time to *start* a QUIC packet can dominate a first rescue.
// Keep a small, RAM-only index of authenticated observations in the same
// publication as the receipts. It carries no selection ticket, DNS answer,
// destination latency or additional dial permission.
const maxQUICRelaySetups = 32

type quicRelaySetup struct {
	key               runtimeEnhancementLearningKey
	candidate         routing.ScopedNativeRankCandidate
	chain             RuntimeEnhancementTargetNativeChainMetadata
	attempt, initial  string
	start, end, until int64
	setup             uint32
}

func (v *runtimeEnhancementTargetLearningView) observeRelaySetup(key runtimeEnhancementLearningKey, a *establishedDatagram, until, now int64) {
	t, x := a.admission, a.exchange
	if t == nil || key.OriginalAdapter != "DIRECT" || key.Target.Protocol != routing.TargetUDP || x.AttemptID == "" ||
		!knownQUICInitial(x.QUICInitialState) || x.QUICInitialState != t.facts.QUICInitial || x.FirstReplyElapsedMS == 0 ||
		x.StartedAtUnixMS <= 0 || x.ObservedAtUnixMS > now || x.SentBytes == 0 || x.ReceivedBytes == 0 ||
		len(a.capture.metadata.Generations) == 0 {
		return
	}
	q := t.facts.Query
	if len(q.Candidates) < 3 || !t.lease.private.binding.directBackupSet(q) || !t.learner.collection.private.catalog.matchedProfileFallback(q) {
		return
	}
	idx := slices.IndexFunc(q.Candidates, func(c routing.ScopedNativeRankCandidate) bool {
		return c.Identity == x.CandidateIdentity && c.Direction == "proxy" && validConfigurationRevision(c.SemanticSHA256)
	})
	if idx < 0 {
		return
	}
	// FirstReplyElapsedMS starts at first write. Subtract it rather than
	// lending a different site's reply time to a new destination. Reject
	// inconsistent epochs, allowing the 1 ms granularity at each boundary.
	pre := x.ObservedAtUnixMS - x.StartedAtUnixMS - int64(x.FirstReplyElapsedMS)
	if pre < -1 || pre > 2000 {
		return
	}
	until = min(until, x.ObservedAtUnixMS+responseComparisonTTLMS)
	if q.Target.DNSValidUntilUnixMS > 0 {
		until = min(until, q.Target.DNSValidUntilUnixMS)
	}
	if until <= now {
		return
	}
	s := &quicRelaySetup{key: key, candidate: q.Candidates[idx], chain: a.capture.metadata, attempt: x.AttemptID, initial: x.QUICInitialState,
		start: x.StartedAtUnixMS, end: x.ObservedAtUnixMS, until: until, setup: uint32(max(pre, 1))}
	// One vote per target and member. Each insertion owns its slice. An
	// uncommitted write cannot change the previously published hints.
	next := make([]*quicRelaySetup, 1, min(maxQUICRelaySetups, 1+len(v.quicSetups)))
	next[0] = s
	for _, old := range v.quicSetups {
		if old.key == key && old.candidate == s.candidate {
			if old.end >= s.end {
				return
			}
			continue
		}
		if old.until > now && len(next) < maxQUICRelaySetups {
			next = append(next, old)
		}
	}
	v.quicSetups = next
}

// Rejoin each hint to the last surviving association in the live ledger.
// Do not turn an old success, a saved diagnostic or an overlapping burst
// into a vote. Unlike a rank prior, this can only order otherwise untried
// secondary relays after an unmeasured DIRECT opening.
func (v *runtimeEnhancementTargetLearningView) quicStandby(k runtimeEnhancementLearningKey, f RuntimeEnhancementTargetSelectionAdmissionFacts, captures map[string]runtimeScopedNativeChainCapture, configured string, now, through int64) (string, int64) {
	if v == nil || v.observedAt > now || len(v.quicSetups) < 2 || k.Target.Protocol != routing.TargetUDP || k.OriginalAdapter != "DIRECT" ||
		!knownQUICInitial(f.QUICInitial) || configured == "" || through < now {
		return "", 0
	}
	if _, ok := v.entries[k]; ok {
		return "", 0
	}
	type bounds struct {
		trialRange
		latestStart, earliestEnd, until int64
	}
	var scores [routing.MaxRoutePlanCandidates]bounds
	if len(f.Query.Candidates) > len(scores) {
		return "", 0
	}
	for _, s := range v.quicSetups {
		if s.end > now || s.until <= through || s.initial != f.QUICInitial || s.key.Target.Value == k.Target.Value {
			continue
		}
		scope := s.key
		scope.Target.Value = k.Target.Value
		if scope != k {
			continue
		}
		idx := slices.Index(f.Query.Candidates, s.candidate)
		if idx < 0 || !sameScopedSelectionChainMetadata(captures[s.candidate.Identity].metadata, s.chain) {
			continue
		}
		e := v.entries[s.key]
		p := e.udpTransfer.path(s.candidate.Identity)
		if p == nil || p.LastKind != "datagram_bidirectional" || p.LastAttempt != s.attempt || p.LastAtUnixMS != s.end ||
			p.quarantineUntil() > now || !e.nativeAuthenticated || !scopedComparisonWriteCurrent(e) || scopedTransferChainWithdrawn(e) ||
			!sameEnhancementLearningCandidates(e.candidates, f.Query.Candidates) {
			continue
		}
		b := &scores[idx]
		if b.count == 0 {
			b.earliestEnd, b.until = s.end, s.until
		}
		b.include(s.setup, s.setup)
		b.latestStart = max(b.latestStart, s.start)
		b.earliestEnd = min(b.earliestEnd, s.end)
		b.until = min(b.until, s.until)
	}
	var peer string
	var until int64
	for i, c := range f.Query.Candidates {
		b := scores[i]
		if b.count < 2 || b.earliestEnd >= b.latestStart || b.challengeCost() != challengerPrompt {
			continue
		}
		if c.Identity == configured {
			return "", 0
		}
		if peer == "" {
			peer, until = c.Identity, b.until
		}
	}
	return peer, until
}

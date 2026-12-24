package appservice

import (
	"github.com/seanbao/netpilot/internal/routing"
)

// Cost orders otherwise identical, untried proxy challengers only. Unknown
// is the neutral case. Never let a losing sample become a failure or remove
// an authorized member. A target already attempted is handled by its own
// coverage, cooldown and confirmation rules.
type challengerCost uint8

const (
	challengerUnknown challengerCost = iota
	challengerPrompt
	challengerLate
)

func (r trialRange) challengeCost() challengerCost {
	if r.count < 2 {
		return challengerUnknown
	}
	if r.high <= promptExchangeMS && r.high <= r.low+explorationGainMS {
		return challengerPrompt
	}
	if r.low >= 2*promptExchangeMS {
		return challengerLate
	}
	return challengerUnknown
}

func (p challengerCost) preferableTo(other challengerCost) bool {
	return p != other && (p == challengerPrompt || other == challengerLate)
}

// Runs during staging on the writer, never as a dial. A fresh actual
// capture is needed for this hint as well as current semantic identity.
// Another member's timings cannot describe an uncovered proxy.
func (v *runtimeEnhancementTargetLearningView) untriedCost(key runtimeEnhancementLearningKey, q RuntimeEnhancementTargetQuery, c routing.ScopedNativeRankCandidate, now int64) challengerCost {
	if v == nil || v.baseline == nil || c.Direction != "proxy" || c.SemanticSHA256 == "" {
		return challengerUnknown
	}
	path := trialPath{trialScopeFor(key, q), c}
	g := v.baseline.lookup(path)
	if g == nil || g.n < 2 {
		return challengerUnknown
	}
	for i := 0; i < g.n; i++ {
		s := g.samples[i]
		if s.target == key.Target.Value || s.end > now || s.until <= now {
			continue
		}
		k := key
		k.Target.Value = s.target
		e := v.entries[k]
		if e.completedPassive == nil {
			continue
		}
		for j := range e.completedPassive.responseStarts {
			r := &e.completedPassive.responseStarts[j]
			if r.AttemptID == s.attempt && r.CandidateIdentity == c.Identity && scopedNativeChainCaptureCurrent(r.chain) {
				return v.bounds(path, key.Target.Value, now, r.chain.metadata).challengeCost()
			}
		}
	}
	return challengerUnknown
}

// A safe handshake can challenge one authorized path without transferring
// a previous target's decision. Keep confirmation and active target history
// in their original positions. The per-opening rotation remains in charge.
func (t *runtimeScopedSelectionTicket) orderChallengers(v *runtimeEnhancementTargetLearningView, e *runtimeEnhancementTargetLearningEntry, ids []string, now int64) []string {
	if len(ids) < 2 || (v == nil || v.baseline == nil) && t.transport == nil {
		return ids
	}
	q := t.facts.Query
	scope := trialScopeFor(t.key, q)
	best := -1
	var cost challengerCost
	for i, id := range ids {
		if j := e.candidateIndex(id); j >= 0 && (e.tlsComparedAt[j] > 0 || e.shortBudget != nil && j < len(e.shortBudget.Reserved) && e.shortBudget.Reserved[j] > 0) {
			// A measured entry can never be displaced by another site.
			break
		}
		for _, c := range q.Candidates {
			if c.Identity != id || c.Direction != "proxy" {
				continue
			}
			hint := challengerUnknown
			if capture, ok := t.captures[id]; ok && c.SemanticSHA256 != "" {
				hint = v.bounds(trialPath{scope, c}, t.key.Target.Value, now, capture.metadata).challengeCost()
			}
			if best < 0 || hint.preferableTo(cost) {
				best, cost = i, hint
				if t.transport != nil {
					t.transport.promoted, t.transport.displaced = "", ""
				}
			} else if hint == cost && t.transportPrefers(id, ids[best], now) {
				t.transport.promoted, t.transport.displaced = id, ids[best]
				best = i
			}
			break
		}
	}
	if best > 0 {
		winner := ids[best]
		copy(ids[1:best+1], ids[:best])
		ids[0] = winner
	}
	return ids
}

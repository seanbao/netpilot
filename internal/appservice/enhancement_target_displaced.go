package appservice

import "slices"

// Ranking counts sockets. Budget admission needs up to four independent visits.
// Keep their displaced receipts for one busy serving path only. They are
// never scored, persisted, or counted towards the number of paid trials.
const maxVisitRows = (shortExplorationSamples + 1) * maxResponseStartsPerCandidate

type displacedReplies struct {
	source  string
	through int64 // Never infer a full visit from the tail of a clipped burst.
	rows    []*runtimeScopedResponseStart
}

func (e *runtimeEnhancementTargetLearningEntry) displaceReply(row *runtimeScopedResponseStart, now int64) {
	const limit = maxVisitRows - maxResponseStartsPerCandidate
	if !e.nativeAuthenticated || len(e.candidates) < 2 || e.bulkActivity != nil && now < e.bulkActivity.until {
		e.displaced = displacedReplies{}
		return
	}
	old := e.displaced
	if old.source != row.CandidateIdentity {
		old = displacedReplies{source: row.CandidateIdentity}
	}
	// Prompt paths need no extra history. Once collecting, include even
	// prompt or mixed-phase siblings: a single one may veto the entire visit.
	if !slices.ContainsFunc(e.responseStarts, func(r runtimeScopedResponseStart) bool {
		return r.CandidateIdentity == old.source && r.ValidUntilUnixMS > now && !r.explored &&
			r.PayloadMS == 0 && r.postHelloClosed == 0 && max(r.ElapsedMS, r.InitialDataMS) > promptExchangeMS
	}) {
		old.clip(row)
		old.rows = nil
		e.displaced = old
		return
	}
	// Never mutate a previously published view or retain its backing array.
	list := make([]*runtimeScopedResponseStart, 0, min(limit, len(old.rows)+1))
	for i, s := range old.rows {
		if (i == 0 && len(old.rows) == limit) || s.ValidUntilUnixMS <= now {
			old.clip(s)
		} else if s.AttemptID != row.AttemptID {
			list = append(list, s)
		}
	}
	receipt := *row
	old.rows = append(list, &receipt)
	e.displaced = old
}

func (h *displacedReplies) clip(s *runtimeScopedResponseStart) {
	h.through = max(h.through, s.ObservedAtUnixMS, s.StartedAtUnixMS+int64(max(1, s.ElapsedMS, s.InitialDataMS, s.PayloadMS)))
}

// Rebuild the same limited proof on offer and claim. The active window
// already excluded expired, retired and superseded measurements. A hole
// in that window precludes reaching farther back. A late close supersedes
// its own displaced receipt and never counts as another visit.
func (e *runtimeEnhancementTargetLearningEntry) servingVisits(d shortSerialDemand, rows []runtimeScopedResponseStart, now int64) pacedVisits {
	h := e.displaced
	if h.source != d.source || len(rows) != maxResponseStartsPerCandidate || len(h.rows) == 0 {
		return d.visits(rows)
	}
	cut := max(h.through, e.responseCut(d.source))
	out := make([]runtimeScopedResponseStart, 0, len(rows)+len(h.rows))
	for _, s := range h.rows {
		if s.StartedAtUnixMS < cut || s.ValidUntilUnixMS <= now || s.ObservedAtUnixMS > now || !scopedNativeChainCaptureCurrent(s.chain) {
			h.clip(s)
			cut = max(cut, h.through)
			continue
		}
		if !slices.ContainsFunc(rows, func(r runtimeScopedResponseStart) bool { return r.AttemptID == s.AttemptID }) {
			out = append(out, *s)
		}
	}
	v := d.visits(append(out, rows...))
	v.notBefore = cut
	return v
}

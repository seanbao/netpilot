package appservice

import (
	"math"

	"github.com/seanbao/netpilot/internal/routing"
)

// For an opening that crosses the end of a cooldown, eligibility and the
// lifetime of a successful alternative are different things. Exclude the
// cooling path for this admission. Do not let its impending return cancel
// setup on the other paths, or let that exclusion become a sticky choice.
//
// Only a detached projection is changed. The coverage check runs on the
// rare short-boundary case, before attaching any timing or transfer hints.
// A real event, another circuit or an earlier deadline may still stop setup.
func isolateSetupCooldown(h *routing.PathHealthSnapshot, evidence routing.TargetEvidenceSnapshot, target routing.TargetIdentity, now, through int64) int64 {
	if through <= now || h.ValidUntilUnixMS <= now || h.ValidUntilUnixMS > through {
		return 0
	}
	crossing := func(row routing.PathHealth) bool {
		return row.State == routing.PathHealthUnhealthy && row.CircuitOpenUntilUnixMS > now && row.CircuitOpenUntilUnixMS <= through
	}
	cutoff := int64(math.MaxInt64)
	for _, row := range h.Paths {
		if crossing(row) {
			cutoff = min(cutoff, row.CircuitOpenUntilUnixMS)
		}
	}
	if cutoff != h.ValidUntilUnixMS {
		return 0
	}
	bound := int64(math.MaxInt64)
	for _, record := range evidence.Records {
		if record.Key.Target != target || record.Key.VerificationID != "" {
			continue
		}
		s := record.Summary
		if s.State == routing.TargetEvidenceCooling && s.CooldownUntilUnixMS > now && s.CooldownUntilUnixMS <= through {
			if len(record.Events) == 0 || s.ValidUntilUnixMS != s.CooldownUntilUnixMS {
				return 0
			}
			for _, event := range record.Events {
				bound = min(bound, event.ValidUntilUnixMS)
			}
		} else if s.ValidUntilUnixMS > now {
			bound = min(bound, s.ValidUntilUnixMS)
		}
	}
	if bound <= through || bound == math.MaxInt64 {
		return 0
	}
	for i, row := range h.Paths {
		if crossing(row) {
			// A single-use veto carries no score, positive evidence or
			// implicit authority to open this path when the timer elapses.
			h.Paths[i] = routing.PathHealth{Path: row.Path, ContextID: row.ContextID, State: routing.PathHealthUnhealthy}
		}
	}
	h.ValidUntilUnixMS = bound
	return cutoff
}

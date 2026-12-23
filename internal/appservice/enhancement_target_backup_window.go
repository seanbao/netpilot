package appservice

import (
	"slices"
	"strings"

	"github.com/seanbao/netpilot/internal/routing"
)

// The native window hint contains only the shared baseline. Recheck the
// complete candidate set against the grant before using a window's receipts.
func (p *runtimeEnhancementTargetLearner) compareBackupWindows(lease *RuntimeEnhancementExecutionLease, q RuntimeEnhancementTargetQuery) bool {
	b := &lease.private.binding
	return q.Target.Identity.Protocol == routing.TargetTCP && q.OriginalAdapter == "DIRECT" &&
		b.Scope.Kind == "rule" && b.Scope.Rule != nil && strings.EqualFold(b.Scope.Rule.Kind, "MATCH") &&
		b.Permissions.DirectToProxy != nil && *b.Permissions.DirectToProxy && len(b.Permissions.OtherGroups) == 1 &&
		p.collection.private.catalog.matchedProfileFallback(q) &&
		scopedTransferControlEnabled(p.collection.private.store, p.profile.ID, q.Target.Identity)
}

// This is a read-only shortlist, not a route decision. Never combine health
// evidence or transfer a trial or a sampling reservation across windows.
type scopedBackupWindows struct {
	first, pending, fastDirect, partial, fastest uint16
	lastDirect, leastRecent                      int64
	bestExchange                                 uint32
	measured                                     bool
}

func (w *scopedBackupWindows) observe(window uint16, e *runtimeEnhancementTargetLearningEntry, state scopedWindowHealth, now int64) {
	if scopedTransferChainWithdrawn(*e) || !scopedComparisonWriteCurrent(*e) {
		return
	}
	if e.trial.Metadata().ValidUntilUnixMS > now ||
		e.transferAuthenticated && e.transfer != nil && e.transfer.Decision.ValidUntilUnixMS > now ||
		e.awaitingShortResult(now) {
		w.pending = window
		return
	}
	missing := false
	for i, c := range e.candidates {
		if state.unavailable&(1<<uint(i)) != 0 {
			continue
		}
		var samples []runtimeScopedResponseStart
		if state.live&(1<<uint(i)) != 0 {
			samples = scopedResponseStartSamples(*e, c.Identity, now, true)
		}
		if c.Direction == "direct" {
			for _, s := range samples {
				if s.ObservedAtUnixMS <= w.lastDirect || now-s.ObservedAtUnixMS >= shortSlowRetryMS {
					continue
				}
				w.measured = true
				w.lastDirect, w.fastDirect = s.ObservedAtUnixMS, 0
				if s.ElapsedMS > 0 && s.ElapsedMS <= promptFirstResponseMS && s.ShortExchangeMS > 0 && s.ShortExchangeMS <= 250 {
					w.fastDirect = window
				}
			}
			continue
		}
		// A losing handshake or spent serial attempt counts as coverage,
		// never as proof of health or as a speed measurement.
		at := e.tlsComparedAt[i]
		raced := at > 0 && at <= now && now-at < shortSlowRetryMS ||
			len(e.candidates) == 2 && e.recentTLSRace(now)
		b := e.shortBudget
		spent := b != nil && i < len(b.Reserved) && b.Reserved[i] > 0 &&
			b.StartedUnixMS <= now && now-b.StartedUnixMS < defaultTransferDecisionTTLMS
		if len(samples) == 0 && !spent && !raced {
			missing = true
			continue
		}
		w.measured = true
		var waits []uint32
		for _, s := range samples {
			if s.ShortExchangeMS > 0 {
				waits = append(waits, s.ShortExchangeMS)
			}
		}
		if len(waits) > 0 {
			slices.Sort(waits)
			if median := waits[(len(waits)-1)/2]; w.fastest == 0 || median < w.bestExchange {
				w.fastest, w.bestExchange = window, median
			}
		}
	}
	if missing && (w.partial == 0 || e.lastUsed < w.leastRecent) {
		w.partial, w.leastRecent = window, e.lastUsed
	}
}

func (w scopedBackupWindows) choose(unknown uint16) uint16 {
	if w.pending != 0 {
		return w.pending
	}
	if !w.measured {
		return w.first
	}
	if w.fastDirect != 0 {
		return w.fastDirect
	}
	if unknown != 0 {
		return unknown
	}
	if w.partial != 0 {
		return w.partial
	}
	if w.fastest != 0 {
		return w.fastest
	}
	return w.first
}

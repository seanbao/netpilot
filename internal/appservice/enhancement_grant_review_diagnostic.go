package appservice

import (
	"sync/atomic"
	"time"
)

// EnhancementGrantReviewDiagnosticResult is a detached observation of the
// original review validator's return, not a permission or execution receipt.
// It excludes review/profile IDs, names, configuration, captures and errors.
type EnhancementGrantReviewDiagnosticResult struct {
	Phase, Stage                  string
	Accepted                      bool
	Publication                   RuntimeCatalogPublication
	RuleFingerprint               string
	StartedUnixNS, FinishedUnixNS int64
}

type enhancementGrantReviewDiagnosticObserver struct {
	observe  func(EnhancementGrantReviewDiagnosticResult)
	previous *enhancementGrantReviewDiagnosticObserver
	retired  atomic.Bool
}

var installedEnhancementGrantReviewDiagnosticObserver atomic.Pointer[enhancementGrantReviewDiagnosticObserver]

// SetEnhancementGrantReviewDiagnosticObserver installs optional memory-only
// diagnostics. Callbacks run under the existing Core lock and must not call
// Core, perform I/O, change state, or renew/validate any source or review. The
// returned cleanup only restores a still-live predecessor if this exact
// registration owns the slot; it cannot remove a newer observer.
func SetEnhancementGrantReviewDiagnosticObserver(observe func(EnhancementGrantReviewDiagnosticResult)) func() {
	next := &enhancementGrantReviewDiagnosticObserver{observe: observe}
	for {
		next.previous = installedEnhancementGrantReviewDiagnosticObserver.Load()
		if installedEnhancementGrantReviewDiagnosticObserver.CompareAndSwap(next.previous, next) {
			break
		}
	}
	return func() {
		next.retired.Store(true)
		previous := next.previous
		for previous != nil && previous.retired.Load() {
			previous = previous.previous
		}
		installedEnhancementGrantReviewDiagnosticObserver.CompareAndSwap(next, previous)
		// A predecessor can retire after the preceding scan but before CAS.
		// Prune only retired installed heads; a live newer observer always wins.
		for {
			head := installedEnhancementGrantReviewDiagnosticObserver.Load()
			if head == nil || !head.retired.Load() {
				return
			}
			previous = head.previous
			for previous != nil && previous.retired.Load() {
				previous = previous.previous
			}
			if installedEnhancementGrantReviewDiagnosticObserver.CompareAndSwap(head, previous) {
				continue
			}
		}
	}
}

func (observer *enhancementGrantReviewDiagnosticObserver) publish(phase, stage string, accepted bool, lease enhancementGrantReviewLease, started time.Time) {
	defer func() { _ = recover() }()
	if observer == nil || observer.observe == nil || observer.retired.Load() {
		return
	}
	result := EnhancementGrantReviewDiagnosticResult{
		Phase: phase, Stage: stage, Accepted: accepted, Publication: lease.Capture.Publication,
		StartedUnixNS: started.UnixNano(), FinishedUnixNS: time.Now().UnixNano(),
	}
	if rule := enhancementScopeRule(lease.Scope); rule != nil && validConfigurationRevision(rule.RuleFingerprint) {
		result.RuleFingerprint = rule.RuleFingerprint
	}
	observer.observe(result)
}

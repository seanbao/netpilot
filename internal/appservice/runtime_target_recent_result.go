package appservice

import (
	"cmp"

	"github.com/seanbao/netpilot/internal/routing"
)

// RuntimeTargetRecentResult describes one retained, admitted observation, not
// target availability or a currently installed outbound. SameTimeCount keeps
// simultaneous observations visible instead of choosing a success as a verdict.
type RuntimeTargetRecentResult struct {
	Path                               routing.BoundPathRef
	Level                              routing.TargetEvidenceLevel
	VerificationID                     string
	Source                             routing.TargetEvidenceSource
	Outcome                            routing.TargetEvidenceOutcome
	FailureCode                        string
	ObservedAtUnixMS, ValidUntilUnixMS int64
	SameTimeCount                      uint32
}

// Called only with facts from the validated reducer view. Raw diagnostic
// receipts and transfer rates cannot become application-result observations.
func runtimeTargetRecentResult(previous *RuntimeTargetRecentResult, event routing.TargetObservation, now int64) *RuntimeTargetRecentResult {
	if event.ObservedAtUnixMS <= 0 || event.ObservedAtUnixMS > now || event.ValidUntilUnixMS <= now ||
		previous != nil && previous.ObservedAtUnixMS > event.ObservedAtUnixMS {
		return previous
	}
	next := &RuntimeTargetRecentResult{Path: event.Key.Path, Level: event.Key.Level, VerificationID: event.Key.VerificationID,
		Source: event.Source, Outcome: event.Outcome, FailureCode: event.FailureCode,
		ObservedAtUnixMS: event.ObservedAtUnixMS, ValidUntilUnixMS: event.ValidUntilUnixMS, SameTimeCount: 1}
	if previous == nil || previous.ObservedAtUnixMS < next.ObservedAtUnixMS {
		return next
	}
	count := previous.SameTimeCount + 1
	// Stable serialization order only; simultaneous facts remain ambiguous for
	// the consumer. This ordering is not evidence strength or a routing rank.
	order := cmp.Or(cmp.Compare(next.Level, previous.Level), cmp.Compare(next.Source, previous.Source),
		cmp.Compare(next.Outcome, previous.Outcome), cmp.Compare(next.FailureCode, previous.FailureCode),
		cmp.Compare(next.Path.Type, previous.Path.Type), cmp.Compare(next.Path.Name, previous.Path.Name),
		cmp.Compare(next.Path.GraphGeneration, previous.Path.GraphGeneration),
		cmp.Compare(next.VerificationID, previous.VerificationID), cmp.Compare(next.ValidUntilUnixMS, previous.ValidUntilUnixMS))
	if order < 0 {
		next.SameTimeCount = count
		return next
	}
	copy := *previous
	copy.SameTimeCount = count
	return &copy
}

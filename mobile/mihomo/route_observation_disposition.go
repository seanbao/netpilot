package mihomo

import (
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
)

// Read only stable carrier-local facts when the controller removes a row.
// Never poll Current(), take a source lock, or use this for retry admission.
// A past commit remains a commit even if a stop raced with its observation.
func (o *ScopedEnhancementTCPOutcome) LearningDisposition(fallback appservice.LearningDisposition) appservice.LearningDisposition {
	if o == nil {
		return fallback
	}
	terminal := o.facts.Kind == "transport_closed" && o.facts.Flow != nil
	failed := o.facts.Kind == "adapter_error" && o.facts.Flow == nil && o.facts.Trial == nil
	if terminal && o.facts.Flow.TerminalSettled() || failed && o.committedObservation.Load() {
		return appservice.LearningConfirmed
	}
	if o.session.observationSourceRetired(currentRouteAuthorityOwner.Load()) {
		return appservice.LearningWithdrawn
	}
	if terminal {
		if o.facts.Flow.TerminalRejection() != appservice.RuntimeTerminalUnconfirmed {
			return appservice.LearningRejected
		}
		if o.native != nil {
			if f := o.native.EstablishedFlow(); f != nil && f.ClosedAtUnixMS() > 0 &&
				(o.facts.Flow.ClosedOutsideLearningWindow(f.ClosedAtUnixMS()) || !f.ClosedObservationWithin(ScopedEnhancementClosedTerminalRetention)) {
				return appservice.LearningExpired
			}
		}
	}
	if (terminal || failed) && fallback == appservice.LearningReturned {
		return appservice.LearningUnconfirmed
	}
	return fallback
}
func (o *ScopedEnhancementUDPOutcome) LearningDisposition(fallback appservice.LearningDisposition) appservice.LearningDisposition {
	if o == nil {
		return fallback
	}
	if o.settled.Load() {
		return appservice.LearningConfirmed
	}
	if o.session.observationSourceRetired(currentRouteAuthorityOwner.Load()) {
		return appservice.LearningWithdrawn
	}
	if until := o.TerminalObservationRetryUntilUnixMS(); until > 0 {
		if time.Now().UnixMilli() >= until {
			return appservice.LearningExpired
		}
		if fallback == appservice.LearningReturned {
			return appservice.LearningUnconfirmed
		}
	}
	return fallback
}

package mihomo

import "time"

func (o *ScopedEnhancementTCPOutcome) PostHelloWaitWindow() bool {
	return o != nil && o.native != nil && o.native.PostHelloWaitWindow()
}

func (o *ScopedEnhancementTCPOutcome) TargetTCPPendingPostHello() (time.Duration, <-chan struct{}) {
	if o == nil || o.native == nil || o.facts.Flow == nil || !o.Current() {
		return 0, nil
	}
	return o.native.TargetTCPPendingPostHello()
}

func (o *ScopedEnhancementTCPOutcome) TargetTCPPostHelloWait() (time.Duration, bool) {
	if o == nil || o.native == nil || o.facts.Flow == nil || !o.Current() {
		return 0, false
	}
	return o.native.TargetTCPPostHelloWait()
}

// No JSON observation or elapsed-time estimate can stand in for the
// original terminal receipt held by this exact actor.
func (o *ScopedEnhancementTCPOutcome) TargetTCPQuietWait() (time.Duration, bool) {
	if o == nil || o.facts.Flow == nil || !o.Current() {
		return 0, false
	}
	return o.native.TargetTCPQuietWait()
}

func (o *ScopedEnhancementTCPOutcome) TargetTCPHelloPeerStop() bool {
	return o != nil && o.native != nil && o.facts.Flow != nil && o.Current() && o.native.TargetTCPHelloPeerStop()
}

func (o *ScopedEnhancementTCPOutcome) TargetTCPUnansweredFetch() bool {
	return o != nil && o.native != nil && o.facts.Flow != nil && o.Current() && o.native.TargetTCPUnansweredFetch()
}

func (o *ScopedEnhancementTCPOutcome) TargetTCPPeerQuietWait() (time.Duration, bool) {
	if o == nil || o.facts.Flow == nil || !o.Current() {
		return 0, false
	}
	return o.native.TargetTCPPeerQuietWait()
}

// A peer finish does not change Facts().CloseFailed.
func (o *ScopedEnhancementTCPOutcome) TargetTCPPeerFinishedResponse() bool {
	return o != nil && o.facts.Flow != nil && o.facts.CloseFailed && o.Current() && o.native.TargetTCPPeerFinishedResponse()
}

func (o *ScopedEnhancementTCPOutcome) TargetTCPPostHelloReply() bool {
	return o != nil && o.native != nil && o.facts.Flow != nil && o.Current() && o.native.TargetTCPPostHelloReply()
}

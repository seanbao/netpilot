package appservice

import (
	"maps"
	"reflect"
	"slices"
)

// A later round may inherit a winning sample, but cannot settle its stream.
// Remember only digests and chain versions for contributing flows whose own
// terminal passed the durable write and final source checks. The cohort's
// private fence bounds their lifetime. No flow, socket or permit is retained.
func sealedExplorationStreams(e runtimeEnhancementTargetLearningEntry, flow *RuntimeEnhancementTargetFlow, now int64) map[string]RuntimeEnhancementTargetNativeChainMetadata {
	v := e.transfer
	if !e.nativeAuthenticated || !e.transferAuthenticated || v == nil || v.ExplorationSchemaVersion != 2 ||
		now >= v.ExplorationUntilUnixMS || e.chainFence == nil || scopedTransferChainWithdrawn(e) {
		return nil
	}
	var sealed map[string]RuntimeEnhancementTargetNativeChainMetadata
	if old := e.completedPassive; old != nil && old.chainFence == e.chainFence {
		sealed = old.explorationStreams
	}
	if !flow.TerminalSettled() || !flow.private.stream.Progress.Terminal || len(sealed) >= maxRuntimeTransferSamples {
		return sealed
	}
	a := flow.private.stream.Admission
	id := transferStreamSHA256(a.Key)
	contributed := func(d runtimeTransferDecision) bool {
		return slices.ContainsFunc(d.Samples, func(s runtimeTransferSample) bool {
			return s.StreamSHA256 == id && s.Path == a.Path && s.TrialIdentitySHA256 == a.TrialIdentitySHA256
		})
	}
	// The last terminal may have completed and archived its own round.
	if !contributed(v.Decision) && !slices.ContainsFunc(v.CompletedRounds, func(r runtimeScopedTransferCompletedRound) bool {
		return contributed(r.Decision)
	}) {
		return sealed
	}
	f := flow.private.facts
	metadata, ok := completedTransferChainMetadata(f.NativeChain)
	if !ok || !sameScopedSelectionChainMetadata(metadata, e.chainCaptures[f.CandidateIdentity].metadata) {
		return sealed
	}
	next := make(map[string]RuntimeEnhancementTargetNativeChainMetadata, len(sealed)+1)
	maps.Copy(next, sealed)
	next[id] = metadata
	return next
}

// A failed receipt may veto an already published later round, never supply
// samples or a trial. Retain only the original, entirely settled exploration
// when the failed batch left it untouched. This checks immutable RAM state and
// one-way fences under the writer lock. Authority, chain currency and the
// original native account are independently checked again on use and settlement.
func unchangedSettledExploration(key runtimeEnhancementLearningKey, old, next runtimeEnhancementTargetLearningEntry, now int64) bool {
	v := old.transfer
	if v == nil || v.ExplorationSchemaVersion != 2 || len(v.CompletedRounds) == 0 || now >= v.ExplorationUntilUnixMS ||
		!old.nativeAuthenticated || !old.transferAuthenticated || !next.nativeAuthenticated || !next.transferAuthenticated ||
		old.trial == nil || old.trial != next.trial || !scopedTransferTrialUnstopped(v) ||
		old.completedPassive == nil || old.completedPassive.chainFence != old.chainFence || old.chainFence == nil ||
		old.chainFence != next.chainFence || scopedTransferChainWithdrawn(old) ||
		old.comparisonFence == nil || old.comparisonFence != next.comparisonFence || old.comparisonEpoch != next.comparisonEpoch ||
		!scopedComparisonWriteCurrent(old) || !slices.Equal(old.candidates, next.candidates) || !slices.Equal(old.paths, next.paths) ||
		!reflect.DeepEqual(v, next.transfer) || len(old.chainCaptures) != len(next.chainCaptures) {
		return false
	}
	p := old.trial.private
	if p == nil || p.key != key || p.suspended.Load() || p.lease == nil || p.lease.private == nil || p.lease.private.observationRetired.Load() {
		return false
	}
	m, d := p.metadata, v.Decision.Trial
	if d == nil || v.Decision.Baseline == nil || v.OpaqueIdentitySHA256 != m.IdentitySHA256 || m.ExplorationUntilUnixMS != v.ExplorationUntilUnixMS ||
		now < m.IssuedAtUnixMS || now >= m.ValidUntilUnixMS || d.IssuedAtUnixMS != m.IssuedAtUnixMS || d.ValidUntilUnixMS != m.ValidUntilUnixMS ||
		d.MaxNewConnections != m.MaxNewConnections || d.MaxConcurrentConnections != m.MaxConcurrentConnections || d.DialTimeoutMS != m.DialTimeoutMS {
		return false
	}
	for candidate, original := range old.chainCaptures {
		if !sameScopedSelectionChainMetadata(original.metadata, next.chainCaptures[candidate].metadata) {
			return false
		}
	}
	settled := func(d runtimeTransferDecision) bool {
		if len(d.Reviews) != 0 || d.ReviewInvalidatedBy != nil || d.ReviewContinuation != nil || d.CohortInvalidatedBy != nil ||
			d.PathInvalidatedBy != nil || d.RetiredAtUnixMS != 0 || d.TrialStoppedBy != nil || len(d.Samples) < defaultTransferSamplesPerPath {
			return false
		}
		for _, sample := range d.Samples {
			original, ok := old.completedPassive.explorationStreams[sample.StreamSHA256]
			i := slices.Index(old.paths, sample.Path)
			if !ok || i < 0 || i >= len(old.candidates) ||
				!sameScopedSelectionChainMetadata(original, old.chainCaptures[old.candidates[i].Identity].metadata) {
				return false
			}
		}
		return true
	}
	return settled(v.Decision) && !slices.ContainsFunc(v.CompletedRounds, func(r runtimeScopedTransferCompletedRound) bool {
		return !settled(r.Decision)
	})
}

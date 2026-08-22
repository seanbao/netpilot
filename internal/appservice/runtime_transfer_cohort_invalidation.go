package appservice

import (
	"errors"
	"math/bits"
	"slices"
)

// Retain contrary active progress separately from the immutable cohort. A
// stream still counts once; this witness can only withdraw authority, never
// improve a path, extend expiry, mint credit or declare application failure.
type runtimeTransferCohortInvalidation struct {
	Evidence            runtimeTransferReviewSample `json:"evidence"`
	InvalidatedAtUnixMS int64                       `json:"invalidated_at_unix_ms"`
}

// Reuse Rank's minimum 30% separation before treating a prefix as an
// optimistic advantage. Tiny same-rate timing noise must not spend a trial.
func transferCohortHadSeparation(fast, slow uint64) bool {
	leftHi, leftLo := bits.Mul64(fast, 100)
	rightHi, rightLo := bits.Mul64(slow, 130)
	return slow > 0 && (leftHi > rightHi || leftHi == rightHi && leftLo > rightLo)
}

func transferCohortContradiction(item runtimeTransferDecision, sample runtimeTransferSample, admitted, now int64) bool {
	if item.Trial == nil || item.Baseline == nil || item.RetiredAtUnixMS != 0 || item.ReviewContinuation != nil ||
		now < item.CreatedUnixMS || now >= item.ValidUntilUnixMS || admitted <= 0 ||
		!validRuntimeTransferSampleDuration(sample) || sample.Windows < defaultTransferMinWindows || sample.Windows > 8 ||
		sample.DownloadBytes < defaultTransferMinBytes || sample.StartedUnixNS < admitted ||
		sample.ObservedUnixNS/1_000_000 > now || transferSampleRate(sample) == 0 {
		return false
	}
	index := slices.IndexFunc(item.Samples, func(s runtimeTransferSample) bool { return s.StreamSHA256 == sample.StreamSHA256 })
	if index < 0 {
		return false // Only the exact original admitted stream may contradict itself.
	}
	prior := item.Samples[index]
	if sample.Path != prior.Path || sample.TrialIdentitySHA256 != prior.TrialIdentitySHA256 ||
		!sameRuntimeTransferPathIdentity(prior, sample) || admitted > prior.StartedUnixNS ||
		sample.StartedUnixNS < prior.ObservedUnixNS || sample.ObservedUnixNS <= prior.ObservedUnixNS {
		return false // No overlapping, relabelled or replayed segment.
	}
	rate := transferSampleRate(sample)
	if sample.Path == item.Trial.Candidate && sample.TrialIdentitySHA256 == item.Trial.IdentitySHA256 {
		// This works during trial collection too. A later active segment that
		// loses the early stream's advantage cannot keep that optimistic prefix
		// available for a comparison completed by subsequently arriving streams.
		if runtimeTransferBaselineSampleCount(item, *item.Baseline, now) != defaultTransferSamplesPerPath {
			return false
		}
		var upper uint64
		for _, s := range item.Samples {
			if s.Path == *item.Baseline && s.TrialIdentitySHA256 == item.BaselineTrialIdentitySHA256 {
				upper = max(upper, transferSampleRate(s))
			}
		}
		return transferCohortHadSeparation(transferSampleRate(prior), upper) && rate <= upper
	}
	// A newly faster baseline can likewise contradict a completed candidate
	// preference. It does not create a reverse preference from a single stream.
	c := runtimeTransferOriginalComparison(item, now)
	return c != nil && sample.Path == *item.Baseline && sample.TrialIdentitySHA256 == "" &&
		transferCohortHadSeparation(c.CandidateLowerBPS, c.BaselineUpperBPS) && rate >= c.CandidateLowerBPS
}

func invalidateRuntimeTransferCohort(item runtimeTransferDecision, sample runtimeTransferSample, admitted, now int64) (runtimeTransferDecision, bool) {
	if item.CohortInvalidatedBy != nil || item.TrialStoppedBy != nil || item.PathInvalidatedBy != nil ||
		!transferCohortContradiction(item, sample, admitted, now) {
		return item, false
	}
	sample.AdapterChain = slices.Clone(sample.AdapterChain)
	item.CohortInvalidatedBy = &runtimeTransferCohortInvalidation{
		Evidence: runtimeTransferReviewSample{AdmissionUnixNS: admitted, Sample: sample}, InvalidatedAtUnixMS: now,
	}
	return item, true
}

func validateRuntimeTransferCohortInvalidation(item runtimeTransferDecision) error {
	w := item.CohortInvalidatedBy
	if w != nil && (item.TrialStoppedBy != nil || item.ReviewInvalidatedBy != nil ||
		!transferCohortContradiction(item, w.Evidence.Sample, w.Evidence.AdmissionUnixNS, w.InvalidatedAtUnixMS)) {
		return errors.New("runtime transfer cohort: invalid contrary progress receipt")
	}
	return nil
}

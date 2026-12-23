package appservice

import (
	"errors"
	"slices"

	"github.com/seanbao/netpilot/internal/routing"
)

// Reviews consume only newly admitted, ordinary user streams after the complete
// trial cohort. The admission watermark prevents old established connections,
// reordered windows and history replay from resetting or filling a streak.
// A healthy sample resets the adverse streak. Nothing renews the original TTL,
// trial identity or credit ceiling. At most two paths and three samples each.
type runtimeTransferReview struct {
	Path               routing.BoundPathRef          `json:"path"`
	LastAdmittedUnixNS int64                         `json:"last_admitted_unix_ns"`
	LastStreamSHA256   string                        `json:"last_stream_sha256"`
	Samples            []runtimeTransferReviewSample `json:"samples,omitempty"`
}

type runtimeTransferReviewSample struct {
	AdmissionUnixNS int64                 `json:"admission_unix_ns"`
	Sample          runtimeTransferSample `json:"sample"`
}

func transferReviewAfter(admitted int64, stream string, previous int64, previousStream string) bool {
	return admitted > previous || admitted == previous && stream > previousStream
}

// The initial path and the trial are named by admission order. Either one
// can have won. Overlapping intervals do not establish a winner for review.
func transferReviewHasWinner(c *routing.TargetTransferComparison) bool {
	return c != nil && (c.CandidateLowerBPS > c.BaselineUpperBPS || c.BaselineLowerBPS > c.CandidateUpperBPS)
}

// Withdrawal requires three independent samples showing no remaining rate
// advantage over the other path's original cohort. It is deliberately more
// conservative than merely falling below Rank's promotion margin. Ambiguous
// changes retain the original bounded TTL, never a fresh preference lifetime.
func transferReviewAdverse(c *routing.TargetTransferComparison, sample runtimeTransferSample) bool {
	rate := transferSampleRate(sample)
	if c.BaselineLowerBPS > c.CandidateUpperBPS {
		return sample.Path == c.Baseline && rate <= c.CandidateUpperBPS ||
			sample.Path == c.Candidate && rate >= c.BaselineLowerBPS
	}
	return sample.Path == c.Candidate && rate <= c.BaselineUpperBPS ||
		sample.Path == c.Baseline && rate >= c.CandidateLowerBPS
}

// The original per-stream comparison can favor the trial while the concurrent
// baseline held the route. A later, genuinely slow baseline must still be able
// to lose to that trial. Keep the recorded comparison immutable for replay.
func splitBaselineHeld(c *routing.TargetTransferComparison, group []runtimeTransferSample) bool {
	if c == nil || c.CandidateLowerBPS <= c.BaselineUpperBPS {
		return false
	}
	upper := c.BaselineUpperBPS
	return concurrentTransferCeiling(group, &upper) && upper >= c.CandidateLowerBPS
}

func reviewSplitSample(c *routing.TargetTransferComparison, s runtimeTransferSample) bool {
	return s.Path == c.Baseline && transferSampleRate(s) < c.CandidateLowerBPS
}

// A streak of apparent slowdowns can be one download split between sockets.
// Recheck the whole burst before retiring a preference. Consume its admission
// watermark even when discarding it, just like a healthy sample.
func (r *runtimeTransferReview) observe(c *routing.TargetTransferComparison, s runtimeTransferSample, admitted int64, split bool) {
	r.LastAdmittedUnixNS, r.LastStreamSHA256 = admitted, s.StreamSHA256
	if c == nil {
		r.Samples = append(slices.Clone(r.Samples), runtimeTransferReviewSample{admitted, s})
		return
	}
	var limit uint64
	switch {
	case split && s.Path == c.Baseline:
		limit = c.CandidateLowerBPS
		if !reviewSplitSample(c, s) {
			r.Samples = nil
			return
		}
		// Never combine a partial pre-upgrade streak in the other direction.
		if len(r.Samples) > 0 && !reviewSplitSample(c, r.Samples[0].Sample) {
			r.Samples = nil
		}
	case !transferReviewAdverse(c, s):
		r.Samples = nil
		return
	case s.Path == c.Baseline && c.BaselineLowerBPS > c.CandidateUpperBPS:
		limit = c.CandidateUpperBPS
	case s.Path == c.Candidate && c.CandidateLowerBPS > c.BaselineUpperBPS:
		limit = c.BaselineUpperBPS
	}
	r.Samples = append(slices.Clone(r.Samples), runtimeTransferReviewSample{admitted, s})
	// A faster challenger needs no slowdown check.
	if limit == 0 || len(r.Samples) != defaultTransferSamplesPerPath {
		return
	}
	var group [defaultTransferSamplesPerPath]runtimeTransferSample
	for i, v := range r.Samples {
		group[i] = v.Sample
	}
	var upper uint64
	if concurrentTransferCeiling(group[:], &upper) && upper > limit {
		r.Samples = nil
	}
}

func reviewRuntimeTransferDecision(item runtimeTransferDecision, sample runtimeTransferSample, admitted, now int64) (runtimeTransferDecision, bool) {
	if item.RetiredAtUnixMS != 0 || sample.TrialIdentitySHA256 != "" || admitted <= 0 {
		return item, false
	}
	var pair runtimeTransferComparedSamples
	c := runtimeTransferOriginalComparison(item, now, &pair)
	if !transferReviewHasWinner(c) || sample.Path != c.Baseline && sample.Path != c.Candidate {
		return item, false
	}
	for _, original := range item.Samples {
		if sample.StreamSHA256 == original.StreamSHA256 || admitted <= original.ObservedUnixNS ||
			original.Path == sample.Path && !sameRuntimeTransferPathIdentity(original, sample) {
			return item, false
		}
	}
	index := slices.IndexFunc(item.Reviews, func(r runtimeTransferReview) bool { return r.Path == sample.Path })
	r := runtimeTransferReview{Path: sample.Path}
	if index >= 0 {
		r = item.Reviews[index]
		if !transferReviewAfter(admitted, sample.StreamSHA256, r.LastAdmittedUnixNS, r.LastStreamSHA256) {
			return item, false
		}
	}
	r.observe(c, sample, admitted, splitBaselineHeld(c, pair.baseline))
	item.Reviews = slices.Clone(item.Reviews)
	if index < 0 {
		item.Reviews = append(item.Reviews, r)
	} else {
		item.Reviews[index] = r
	}
	if len(r.Samples) == defaultTransferSamplesPerPath {
		item.RetiredAtUnixMS = now
	}
	return item, true
}

func validateRuntimeTransferReviews(item runtimeTransferDecision) error {
	bad := errors.New("runtime transfer review: invalid bounded state")
	if len(item.Reviews) == 0 {
		if item.RetiredAtUnixMS != 0 || item.ReviewInvalidatedBy != nil {
			return bad
		}
		return nil
	}
	if len(item.Reviews) > 2 || item.Trial == nil || item.Baseline == nil ||
		item.RetiredAtUnixMS != 0 && (item.RetiredAtUnixMS < item.CreatedUnixMS || item.RetiredAtUnixMS >= item.ValidUntilUnixMS) {
		return bad
	}
	// Validate against the retained cohort even after the decision expires.
	originalNow := item.CreatedUnixMS
	for _, sample := range item.Samples {
		originalNow = max(originalNow, sample.ObservedUnixNS/1_000_000)
	}
	var pair runtimeTransferComparedSamples
	c := runtimeTransferOriginalComparison(item, originalNow, &pair)
	if !transferReviewHasWinner(c) {
		return bad
	}
	seen := map[routing.BoundPathRef]bool{}
	streams := map[string]bool{}
	var completed bool
	for _, r := range item.Reviews {
		if seen[r.Path] || r.Path != c.Baseline && r.Path != c.Candidate ||
			r.LastAdmittedUnixNS <= 0 || r.LastAdmittedUnixNS/1_000_000 >= item.ValidUntilUnixMS ||
			!validConfigurationRevision(r.LastStreamSHA256) || len(r.Samples) > defaultTransferSamplesPerPath {
			return bad
		}
		seen[r.Path] = true
		for _, original := range item.Samples {
			if r.LastAdmittedUnixNS <= original.ObservedUnixNS || r.LastStreamSHA256 == original.StreamSHA256 {
				return bad
			}
		}
		var prior runtimeTransferReviewSample
		// Older releases could only collect the original direction. A
		// replacement streak must qualify in full under one interpretation.
		ordinary, split := true, splitBaselineHeld(c, pair.baseline)
		for i, v := range r.Samples {
			s := v.Sample
			ordinary = ordinary && transferReviewAdverse(c, s)
			split = split && reviewSplitSample(c, s)
			if s.Path != r.Path || !validConfigurationRevision(s.StreamSHA256) || streams[s.StreamSHA256] || s.TrialIdentitySHA256 != "" ||
				v.AdmissionUnixNS <= 0 || v.AdmissionUnixNS > s.StartedUnixNS || s.ObservedUnixNS <= s.StartedUnixNS ||
				!validRuntimeTransferSampleDuration(s) || s.ObservedUnixNS/1_000_000 >= item.ValidUntilUnixMS ||
				s.DownloadBytes < defaultTransferMinBytes || s.Windows < defaultTransferMinWindows || s.Windows > 8 ||
				transferSampleRate(s) == 0 || !ordinary && !split ||
				i > 0 && !transferReviewAfter(v.AdmissionUnixNS, s.StreamSHA256, prior.AdmissionUnixNS, prior.Sample.StreamSHA256) {
				return bad
			}
			for _, original := range item.Samples {
				if v.AdmissionUnixNS <= original.ObservedUnixNS || s.StreamSHA256 == original.StreamSHA256 ||
					original.Path == r.Path && !sameRuntimeTransferPathIdentity(original, s) {
					return bad
				}
			}
			if item.RetiredAtUnixMS != 0 && s.ObservedUnixNS/1_000_000 > item.RetiredAtUnixMS {
				return bad
			}
			streams[s.StreamSHA256] = true
			prior = v
		}
		if len(r.Samples) > 0 && (prior.AdmissionUnixNS != r.LastAdmittedUnixNS || prior.Sample.StreamSHA256 != r.LastStreamSHA256) {
			return bad
		}
		completed = completed || len(r.Samples) == defaultTransferSamplesPerPath
	}
	if completed != (item.RetiredAtUnixMS != 0) {
		return bad
	}
	if v := item.ReviewInvalidatedBy; v != nil {
		s := v.Sample
		if !validConfigurationRevision(s.StreamSHA256) || len(s.AdapterChain) == 0 || len(s.AdapterChain) > 8 || len(s.RequestedAddress) > 64 ||
			s.StartedUnixNS < v.AdmissionUnixNS || s.ObservedUnixNS <= s.StartedUnixNS || s.ObservedUnixNS/1_000_000 >= item.ValidUntilUnixMS ||
			!validRuntimeTransferSampleDuration(s) || s.DownloadBytes < defaultTransferMinBytes ||
			s.Windows < defaultTransferMinWindows || s.Windows > 8 || transferSampleRate(s) == 0 {
			return bad
		}
		for _, name := range s.AdapterChain {
			if len(name) == 0 || len(name) > 256 {
				return bad
			}
		}
		copy := item
		copy.ReviewInvalidatedBy = nil
		if _, changed := invalidateRuntimeTransferReview(copy, s, v.AdmissionUnixNS); !changed {
			return bad
		}
	}
	return nil
}

// A fresh node/address change also retires the reverse comparison. Retain its
// actual witness separately so neither the original nor review cohort is
// relabeled or rotated back to life by old progress reports.
func invalidateRuntimeTransferReview(item runtimeTransferDecision, sample runtimeTransferSample, admitted int64) (runtimeTransferDecision, bool) {
	if item.RetiredAtUnixMS == 0 || item.ReviewInvalidatedBy != nil || item.Trial == nil || item.Baseline == nil ||
		sample.TrialIdentitySHA256 != "" || admitted/1_000_000 < item.RetiredAtUnixMS ||
		sample.Path != *item.Baseline && sample.Path != item.Trial.Candidate {
		return item, false
	}
	if c := item.ReviewContinuation; c != nil && !runtimeTransferContinuationFresh(c, sample, admitted) {
		return item, false
	}
	changedIdentity := false
	for _, original := range item.Samples {
		if admitted <= original.ObservedUnixNS || sample.StreamSHA256 == original.StreamSHA256 {
			return item, false
		}
		if original.Path == sample.Path && !sameRuntimeTransferPathIdentity(original, sample) {
			changedIdentity = true
		}
	}
	for _, r := range item.Reviews {
		if admitted <= r.LastAdmittedUnixNS || sample.StreamSHA256 == r.LastStreamSHA256 {
			return item, false
		}
		for _, s := range r.Samples {
			if admitted <= s.Sample.ObservedUnixNS || sample.StreamSHA256 == s.Sample.StreamSHA256 {
				return item, false
			}
		}
	}
	if !changedIdentity {
		return item, false
	}
	item.ReviewInvalidatedBy = &runtimeTransferReviewSample{AdmissionUnixNS: admitted, Sample: sample}
	return item, true
}

// A retired preference may support the opposite direction when the fresh
// ordinary streams and the original alternative pass the same conservative
// Rank margin. This derives no permission, credit or extra lifetime. Mere loss
// of the old advantage does not itself qualify an opposite preference.
func runtimeTransferReviewComparison(item runtimeTransferDecision, now int64, capture ...*runtimeTransferComparedSamples) *routing.TargetTransferComparison {
	if item.RetiredAtUnixMS == 0 || item.ReviewInvalidatedBy != nil || now < item.RetiredAtUnixMS || item.Trial == nil || item.Baseline == nil {
		return nil
	}
	var pair runtimeTransferComparedSamples
	original := runtimeTransferOriginalComparison(item, now, &pair)
	if !transferReviewHasWinner(original) {
		return nil
	}
	reverse := original.CandidateLowerBPS > original.BaselineUpperBPS
	for _, r := range item.Reviews {
		if len(r.Samples) != defaultTransferSamplesPerPath {
			continue
		}
		fresh := make([]runtimeTransferSample, 0, len(r.Samples))
		for _, s := range r.Samples {
			fresh = append(fresh, s.Sample)
		}
		if r.Path == item.Trial.Candidate {
			pair.candidate = fresh
		} else if r.Path == *item.Baseline {
			if splitBaselineHeld(original, pair.baseline) && reviewSplitSample(original, fresh[0]) {
				reverse = false
			}
			pair.baseline = fresh
		}
	}
	// Put the previous winner first. Rank still requires the other path to
	// clear the full switch margin against the updated samples.
	if reverse {
		pair.baseline, pair.candidate = pair.candidate, pair.baseline
	}
	comparison := runtimeTransferSamplesComparison(item.Binding, pair.baseline[0].Path, pair.candidate[0].Path,
		pair.baseline, pair.candidate, now, item.ValidUntilUnixMS, capture...)
	if comparison != nil {
		comparison.RetentionBaseline = *item.Baseline
	}
	return comparison
}

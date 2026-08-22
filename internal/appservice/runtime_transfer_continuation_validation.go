package appservice

import (
	"errors"
	"reflect"
	"slices"

	"github.com/seanbao/netpilot/internal/routing"
)

func validTransferContinuationSample(item runtimeTransferDecision, v runtimeTransferReviewSample) bool {
	s := v.Sample
	floor, ok := transferReviewTimeFloor(item.RetiredAtUnixMS)
	if !ok || v.AdmissionUnixNS <= floor || s.StartedUnixNS < v.AdmissionUnixNS || s.ObservedUnixNS <= s.StartedUnixNS ||
		s.ObservedUnixNS/1_000_000 >= item.ValidUntilUnixMS || !validRuntimeTransferSampleDuration(s) ||
		s.ElapsedNS < defaultTransferMinElapsedNS || s.DownloadBytes < defaultTransferMinBytes || s.Windows < defaultTransferMinWindows || s.Windows > 8 ||
		!validConfigurationRevision(s.StreamSHA256) || s.TrialIdentitySHA256 != "" || transferSampleRate(s) == 0 {
		return false
	}
	var matched bool
	for _, original := range item.Samples {
		if original.StreamSHA256 == s.StreamSHA256 || v.AdmissionUnixNS <= original.ObservedUnixNS ||
			original.Path == s.Path && !sameRuntimeTransferPathIdentity(original, s) {
			return false
		}
		matched = matched || original.Path == s.Path
	}
	for _, r := range item.Reviews {
		if r.LastStreamSHA256 == s.StreamSHA256 || v.AdmissionUnixNS <= r.LastAdmittedUnixNS {
			return false
		}
		for _, old := range r.Samples {
			if old.Sample.StreamSHA256 == s.StreamSHA256 || v.AdmissionUnixNS <= old.Sample.ObservedUnixNS {
				return false
			}
		}
	}
	return matched
}

func validateRuntimeTransferReviewContinuation(item runtimeTransferDecision) error {
	c := item.ReviewContinuation
	if c == nil {
		return nil
	}
	bad := errors.New("runtime transfer continuation: invalid bounded state")
	if item.RetiredAtUnixMS == 0 || item.Trial == nil || item.Baseline == nil || c.Generation == 0 || len(c.Latest) != 2 || len(c.Pending) > 2 {
		return bad
	}
	seed := seedRuntimeTransferContinuation(item)
	untilFloor, ok := transferReviewTimeFloor(item.ValidUntilUnixMS)
	if seed == nil || !ok || c.AdmissionFloorUnixNS < seed.AdmissionFloorUnixNS || c.AdmissionFloorUnixNS >= untilFloor {
		return bad
	}
	seen := map[string]bool{}
	currentSealed := c.Generation == 1
	for i, g := range c.Latest {
		if g.Path != seed.Latest[i].Path || len(g.Samples) != defaultTransferSamplesPerPath || g.SealedGeneration > c.Generation {
			return bad
		}
		if g.Source != "ordinary_review" {
			if !reflect.DeepEqual(g, seed.Latest[i]) {
				return bad
			}
		} else {
			if g.SealedGeneration < 2 {
				return bad
			}
			currentSealed = currentSealed || g.SealedGeneration == c.Generation
		}
		for j, v := range g.Samples {
			if seen[v.Sample.StreamSHA256] || v.Sample.Path != g.Path || v.Sample.ObservedUnixNS > c.AdmissionFloorUnixNS ||
				g.Source == "ordinary_review" && (!validTransferContinuationSample(item, v) ||
					j > 0 && !transferReviewAfter(v.AdmissionUnixNS, v.Sample.StreamSHA256, g.Samples[j-1].AdmissionUnixNS, g.Samples[j-1].Sample.StreamSHA256)) {
				return bad
			}
			seen[v.Sample.StreamSHA256] = true
		}
	}
	if !currentSealed {
		return bad
	}
	if c.StoppedReason != "" && c.StoppedReason != "review_generation_exhausted" && c.StoppedReason != "invalid_review_clock" ||
		c.CurrentComparisonIdentitySHA256 != runtimeTransferContinuationIdentity(item) {
		return bad
	}
	watermarks := map[routing.BoundPathRef]runtimeTransferReview{}
	for _, r := range c.Pending {
		index := slices.IndexFunc(c.Latest, func(g runtimeTransferReviewCohort) bool { return g.Path == r.Path })
		if _, exists := watermarks[r.Path]; exists || index < 0 || len(r.Samples) >= defaultTransferSamplesPerPath ||
			r.LastAdmittedUnixNS <= seed.AdmissionFloorUnixNS || r.LastAdmittedUnixNS/1_000_000 >= item.ValidUntilUnixMS || !validConfigurationRevision(r.LastStreamSHA256) ||
			c.StoppedReason != "" && len(r.Samples) != 0 {
			return bad
		}
		watermarks[r.Path] = r
		for _, old := range item.Samples {
			if old.StreamSHA256 == r.LastStreamSHA256 {
				return bad
			}
		}
		now := max(item.RetiredAtUnixMS, c.AdmissionFloorUnixNS/1_000_000)
		for _, v := range r.Samples {
			now = max(now, v.Sample.ObservedUnixNS/1_000_000)
		}
		comparison := runtimeTransferContinuationComparison(item, now)
		for j, v := range r.Samples {
			if v.Sample.Path != r.Path || seen[v.Sample.StreamSHA256] || v.AdmissionUnixNS <= c.AdmissionFloorUnixNS || !validTransferContinuationSample(item, v) ||
				comparison != nil && !transferReviewAdverse(comparison, v.Sample) ||
				j > 0 && !transferReviewAfter(v.AdmissionUnixNS, v.Sample.StreamSHA256, r.Samples[j-1].AdmissionUnixNS, r.Samples[j-1].Sample.StreamSHA256) {
				return bad
			}
			seen[v.Sample.StreamSHA256] = true
		}
		if n := len(r.Samples); n > 0 && (r.Samples[n-1].AdmissionUnixNS != r.LastAdmittedUnixNS || r.Samples[n-1].Sample.StreamSHA256 != r.LastStreamSHA256) {
			return bad
		}
	}
	for _, g := range c.Latest {
		if g.Source != "ordinary_review" {
			continue
		}
		last := g.Samples[len(g.Samples)-1]
		r, exists := watermarks[g.Path]
		if !exists || r.LastAdmittedUnixNS < last.AdmissionUnixNS || r.LastAdmittedUnixNS == last.AdmissionUnixNS && r.LastStreamSHA256 != last.Sample.StreamSHA256 {
			return bad
		}
	}
	if w := c.LastWithdrawal; w != nil {
		if !validConfigurationRevision(w.ComparisonIdentitySHA256) || w.ComparisonIdentitySHA256 == c.CurrentComparisonIdentitySHA256 ||
			w.Generation == 0 || w.Generation >= c.Generation || w.AtUnixMS < item.RetiredAtUnixMS || w.AtUnixMS >= item.ValidUntilUnixMS ||
			w.AtUnixMS > c.AdmissionFloorUnixNS/1_000_000 || w.Reason != "rate_advantage_lost" {
			return bad
		}
	}
	return nil
}

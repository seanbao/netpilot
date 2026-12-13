package appservice

import (
	"math"
	"reflect"
	"slices"

	"github.com/seanbao/netpilot/internal/routing"
)

// Comparisons remain target-local. Within each path, samples must use one
// actual adapter chain and requested destination. Across paths, an exact domain
// may resolve differently or remotely. Keep that uncertainty for stricter Rank
// separation; it does not prove an identical origin or application resource.
func runtimeTransferComparison(value *runtimeTargetLearningState, binding routing.RouteObservedBinding, now int64) *routing.TargetTransferComparison {
	if value == nil {
		return nil
	}
	for _, item := range value.TransferDecisions {
		if item.Trial == nil || item.Baseline == nil || item.TrialStoppedBy != nil || item.PathInvalidatedBy != nil || item.CohortInvalidatedBy != nil || !reflect.DeepEqual(item.Binding, binding) ||
			now < item.CreatedUnixMS || now >= item.ValidUntilUnixMS {
			continue
		}
		return runtimeTransferDecisionComparison(item, now)
	}
	return nil
}

// Pure comparison of one already retained decision. It has no legacy target
// scope/lease envelope and neither emits a trial nor establishes execution.
type runtimeTransferComparedSamples struct{ baseline, candidate []runtimeTransferSample }

func runtimeTransferDecisionComparison(item runtimeTransferDecision, now int64, capture ...*runtimeTransferComparedSamples) *routing.TargetTransferComparison {
	if item.Trial == nil || item.Baseline == nil || item.TrialStoppedBy != nil || item.PathInvalidatedBy != nil || item.CohortInvalidatedBy != nil ||
		now < item.CreatedUnixMS || now >= item.ValidUntilUnixMS {
		return nil
	}
	if item.RetiredAtUnixMS != 0 {
		if item.ReviewInvalidatedBy != nil {
			return nil
		}
		if item.ReviewContinuation != nil {
			return runtimeTransferContinuationComparison(item, now, capture...)
		}
		return runtimeTransferReviewComparison(item, now, capture...)
	}
	return runtimeTransferOriginalComparison(item, now, capture...)
}

// The original trial cohort is immutable during same-path rate review.
func runtimeTransferOriginalComparison(item runtimeTransferDecision, now int64, capture ...*runtimeTransferComparedSamples) *routing.TargetTransferComparison {
	if item.Trial == nil || item.Baseline == nil || now < item.CreatedUnixMS || now >= item.ValidUntilUnixMS {
		return nil
	}
	baseline, candidate := []runtimeTransferSample{}, []runtimeTransferSample{}
	for _, sample := range item.Samples {
		if sample.Path == *item.Baseline && sample.TrialIdentitySHA256 == item.BaselineTrialIdentitySHA256 {
			baseline = append(baseline, sample)
		}
		if sample.Path == item.Trial.Candidate && sample.TrialIdentitySHA256 == item.Trial.IdentitySHA256 {
			candidate = append(candidate, sample)
		}
	}
	comparison := runtimeTransferSamplesComparison(item.Binding, *item.Baseline, item.Trial.Candidate, baseline, candidate, now, item.ValidUntilUnixMS, capture...)
	if comparison != nil {
		comparison.RetentionBaseline = *item.Baseline
	}
	return comparison
}

// Aggregate qualified cohorts without rewriting their native trial markers.
func runtimeTransferSamplesComparison(binding routing.RouteObservedBinding, baselinePath, candidatePath routing.BoundPathRef, baseline, candidate []runtimeTransferSample, now, until int64, capture ...*runtimeTransferComparedSamples) *routing.TargetTransferComparison {
	if len(baseline) < defaultTransferSamplesPerPath || len(candidate) < defaultTransferSamplesPerPath {
		return nil
	}
	comparison := &routing.TargetTransferComparison{Baseline: baselinePath, Candidate: candidatePath,
		BaselineSamples: uint32(len(baseline)), CandidateSamples: uint32(len(candidate)), BaselineLowerBPS: math.MaxUint64, CandidateLowerBPS: math.MaxUint64, ValidUntilUnixMS: until}
	comparison.RequestedDestinationRelation = runtimeTransferDestinationRelation(baseline[0], candidate[0])
	for groupIndex, samples := range [][]runtimeTransferSample{baseline, candidate} {
		for _, sample := range samples {
			observed := sample.ObservedUnixNS / 1_000_000
			if observed > now || now-observed >= defaultTransferDecisionTTLMS || !slices.Equal(sample.AdapterChain, samples[0].AdapterChain) ||
				sample.RequestedAddress != samples[0].RequestedAddress || sample.DestinationIsFakeIP != samples[0].DestinationIsFakeIP {
				return nil
			}
			rate := transferSampleRate(sample)
			if rate == 0 {
				return nil
			}
			comparison.ObservedAtUnixMS = max(comparison.ObservedAtUnixMS, observed)
			comparison.ValidUntilUnixMS = min(comparison.ValidUntilUnixMS, observed+defaultTransferDecisionTTLMS)
			if groupIndex == 0 {
				comparison.BaselineUpperBPS = max(comparison.BaselineUpperBPS, rate)
				comparison.BaselineLowerBPS = min(comparison.BaselineLowerBPS, rate)
			} else {
				comparison.CandidateLowerBPS = min(comparison.CandidateLowerBPS, rate)
				comparison.CandidateUpperBPS = max(comparison.CandidateUpperBPS, rate)
			}
		}
	}
	var err error
	comparison.MatchKey, err = routing.RoutePlanTargetMatchKey(binding.TargetIdentity)
	if err != nil {
		return nil
	}
	if comparison.RequestedDestinationRelation != routing.TransferSameRequestedDestination && comparison.MatchKey.Kind != "DOMAIN" {
		return nil
	}
	if len(capture) > 0 {
		*capture[0] = runtimeTransferComparedSamples{baseline, candidate}
	}
	return comparison
}

func runtimeTransferDestinationRelation(a, b runtimeTransferSample) routing.RequestedDestinationRelation {
	if a.RequestedAddress == "" || b.RequestedAddress == "" || a.DestinationIsFakeIP || b.DestinationIsFakeIP {
		return routing.TransferOriginUnobserved
	}
	if a.RequestedAddress != b.RequestedAddress {
		return routing.TransferChangedRequestedDestination
	}
	return routing.TransferSameRequestedDestination
}

// Read and Rank use the same pair of three-association cohorts. Partial
// or quarantined paths never create a synthetic TCP trial or explore a route.
func udpTransferComparison(k runtimeEnhancementLearningKey, l *udpTransferLedger, now int64, capture ...*runtimeTransferComparedSamples) *routing.TargetTransferComparison {
	if l == nil {
		return nil
	}
	var best *routing.TargetTransferComparison
	var groups runtimeTransferComparedSamples
	for i, a := range l.Paths {
		if now < a.quarantineUntil() || len(a.Samples) != defaultTransferSamplesPerPath {
			continue
		}
		for _, b := range l.Paths[i+1:] {
			if now < b.quarantineUntil() || len(b.Samples) != defaultTransferSamplesPerPath {
				continue
			}
			sides := func(p udpTransferPath) []runtimeTransferSample {
				var result []runtimeTransferSample
				for _, s := range p.Samples {
					result = append(result, s.Sample)
				}
				return result
			}
			base, other := sides(a), sides(b)
			if b.Identity == l.Original {
				base, other = other, base
			}
			var pair runtimeTransferComparedSamples
			compare := func() *routing.TargetTransferComparison {
				return runtimeTransferSamplesComparison(scopedTransferBinding(k, base[0].Path), base[0].Path, other[0].Path, base, other, now, now+defaultTransferDecisionTTLMS, &pair)
			}
			c := compare()
			if c == nil {
				continue
			}
			if c.BaselineLowerBPS > c.CandidateUpperBPS {
				base, other = other, base
				c = compare()
			}
			if best == nil || c.CandidateLowerBPS > best.CandidateLowerBPS || c.CandidateLowerBPS == best.CandidateLowerBPS && c.BaselineUpperBPS < best.BaselineUpperBPS {
				best, groups = c, pair
			}
		}
	}
	if len(capture) > 0 {
		*capture[0] = groups
	}
	return best
}

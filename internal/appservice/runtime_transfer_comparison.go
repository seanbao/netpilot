package appservice

import (
	"math"
	"math/bits"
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

// Three streams sharing a path can split its capacity. Compare the whole
// bytes delivered in each overlapping pair and the full cohort over their
// enclosing interval, without extrapolating partial windows. A burst can
// raise the bar for switching away, never the lower bound for winning.
func concurrentTransferCeiling(samples []runtimeTransferSample, upper *uint64) bool {
	overlap := false
	for i, s := range samples {
		for _, earlier := range samples[:i] {
			if s.StartedUnixNS < earlier.ObservedUnixNS && earlier.StartedUnixNS < s.ObservedUnixNS {
				overlap = true
				*upper = max(*upper, transferBatchRate(s, earlier))
			}
		}
	}
	if overlap && len(samples) == defaultTransferSamplesPerPath {
		*upper = max(*upper, transferBatchRate(samples...))
	}
	return overlap
}

func transferBatchRate(samples ...runtimeTransferSample) uint64 {
	start, end := samples[0].StartedUnixNS, samples[0].ObservedUnixNS
	var bytes uint64
	var longest int64
	for _, s := range samples {
		start, end = min(start, s.StartedUnixNS), max(end, s.ObservedUnixNS)
		longest = max(longest, s.ElapsedNS)
		if uint64(s.DownloadBytes) > math.MaxUint64-bytes {
			return routing.MaxHealthThroughputBPS
		}
		bytes += uint64(s.DownloadBytes)
	}
	// Wall timestamps locate overlap. Never compress a stream below its
	// measured monotonic duration because the wall clock moved.
	span := uint64(max(end-start, longest))
	hi, lo := bits.Mul64(bytes, 1_000_000_000)
	if hi >= span {
		return routing.MaxHealthThroughputBPS
	}
	rate, _ := bits.Div64(hi, lo, span)
	return min(rate, routing.MaxHealthThroughputBPS)
}

type runtimeTransferComparedSamples struct {
	baseline, candidate []runtimeTransferSample
	concurrent          bool
}

// Keep the original per-stream evidence for ledger validation and review
// identities. Only project the concurrency guard when reading a decision for
// selection, including reversed reviews and subsequent exploration rounds.
func runtimeTransferDecisionComparison(item runtimeTransferDecision, now int64, capture ...*runtimeTransferComparedSamples) *routing.TargetTransferComparison {
	if item.Trial == nil || item.Baseline == nil || item.TrialStoppedBy != nil || item.PathInvalidatedBy != nil || item.CohortInvalidatedBy != nil ||
		now < item.CreatedUnixMS || now >= item.ValidUntilUnixMS {
		return nil
	}
	var pair runtimeTransferComparedSamples
	var c *routing.TargetTransferComparison
	switch {
	case item.RetiredAtUnixMS == 0:
		c = runtimeTransferOriginalComparison(item, now, &pair)
	case item.ReviewInvalidatedBy != nil:
		return nil
	case item.ReviewContinuation != nil:
		c = runtimeTransferContinuationComparison(item, now, &pair)
	default:
		c = runtimeTransferReviewComparison(item, now, &pair)
	}
	if c == nil {
		return nil
	}
	if item.Binding.TargetIdentity.Protocol == routing.TargetTCP {
		base := concurrentTransferCeiling(pair.baseline, &c.BaselineUpperBPS)
		other := concurrentTransferCeiling(pair.candidate, &c.CandidateUpperBPS)
		pair.concurrent = base || other
	}
	if len(capture) > 0 {
		*capture[0] = pair
	}
	return c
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
		*capture[0] = runtimeTransferComparedSamples{baseline: baseline, candidate: candidate}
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
		if !a.comparable(now) {
			continue
		}
		for _, b := range l.Paths[i+1:] {
			if !b.comparable(now) {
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

package appservice

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"slices"

	"github.com/seanbao/netpilot/internal/routing"
)

// Each path retains only its latest sealed group. The immutable initial trial
// and first review remain separate history; generation is evidence, never a
// new trial capability or a new native guard lifetime.
type runtimeTransferReviewContinuation struct {
	Generation                      uint32                           `json:"generation"`
	AdmissionFloorUnixNS            int64                            `json:"admission_floor_unix_ns"`
	Latest                          []runtimeTransferReviewCohort    `json:"latest"`
	Pending                         []runtimeTransferReview          `json:"pending,omitempty"`
	CurrentComparisonIdentitySHA256 string                           `json:"current_comparison_identity_sha256,omitempty"`
	LastWithdrawal                  *runtimeTransferReviewWithdrawal `json:"last_withdrawal,omitempty"`
	StoppedReason                   string                           `json:"stopped_reason,omitempty"`
}

type runtimeTransferReviewCohort struct {
	Path             routing.BoundPathRef          `json:"path"`
	SealedGeneration uint32                        `json:"sealed_generation"`
	Source           string                        `json:"source"`
	Samples          []runtimeTransferReviewSample `json:"samples"`
}

type runtimeTransferReviewWithdrawal struct {
	ComparisonIdentitySHA256 string `json:"comparison_identity_sha256"`
	Generation               uint32 `json:"generation"`
	AtUnixMS                 int64  `json:"at_unix_ms"`
	Reason                   string `json:"reason"`
}

// Upper edge of this millisecond. New admissions must be strictly later.
func transferReviewTimeFloor(now int64) (int64, bool) {
	if now <= 0 || now >= math.MaxInt64/1_000_000 {
		return 0, false
	}
	return (now+1)*1_000_000 - 1, true
}

func seedRuntimeTransferContinuation(item runtimeTransferDecision) *runtimeTransferReviewContinuation {
	floor, ok := transferReviewTimeFloor(item.RetiredAtUnixMS)
	if !ok || item.Trial == nil || item.Baseline == nil {
		return nil
	}
	c := &runtimeTransferReviewContinuation{Generation: 1, AdmissionFloorUnixNS: floor}
	for i, path := range []routing.BoundPathRef{*item.Baseline, item.Trial.Candidate} {
		g := runtimeTransferReviewCohort{Path: path, Source: "initial_baseline"}
		if i == 1 {
			g.Source = "initial_trial"
		}
		for _, s := range item.Samples {
			c.AdmissionFloorUnixNS = max(c.AdmissionFloorUnixNS, s.ObservedUnixNS)
			if s.Path == path {
				g.Samples = append(g.Samples, runtimeTransferReviewSample{Sample: s})
			}
		}
		for _, r := range item.Reviews {
			c.AdmissionFloorUnixNS = max(c.AdmissionFloorUnixNS, r.LastAdmittedUnixNS)
			for _, s := range r.Samples {
				c.AdmissionFloorUnixNS = max(c.AdmissionFloorUnixNS, s.Sample.ObservedUnixNS)
			}
			if r.Path == path && len(r.Samples) == defaultTransferSamplesPerPath {
				g.Source, g.SealedGeneration, g.Samples = "first_review", 1, slices.Clone(r.Samples)
			}
		}
		if len(g.Samples) != defaultTransferSamplesPerPath {
			return nil
		}
		c.Latest = append(c.Latest, g)
	}
	item.ReviewContinuation = c
	c.CurrentComparisonIdentitySHA256 = runtimeTransferContinuationIdentity(item)
	return c
}

// Use admission, not a later window start on an existing connection. Watermarks
// survive healthy samples and sealing, so partial groups cannot cross epochs.
func runtimeTransferContinuationFresh(c *runtimeTransferReviewContinuation, sample runtimeTransferSample, admitted int64) bool {
	if admitted <= c.AdmissionFloorUnixNS {
		return false
	}
	for _, g := range c.Latest {
		for _, v := range g.Samples {
			if v.Sample.StreamSHA256 == sample.StreamSHA256 {
				return false
			}
		}
	}
	for _, r := range c.Pending {
		if sample.StreamSHA256 == r.LastStreamSHA256 || r.Path == sample.Path &&
			!transferReviewAfter(admitted, sample.StreamSHA256, r.LastAdmittedUnixNS, r.LastStreamSHA256) {
			return false
		}
		for _, v := range r.Samples {
			if v.Sample.StreamSHA256 == sample.StreamSHA256 {
				return false
			}
		}
	}
	return true
}

func continueRuntimeTransferReview(item runtimeTransferDecision, sample runtimeTransferSample, admitted, now int64) (runtimeTransferDecision, bool) {
	if item.RetiredAtUnixMS == 0 || item.Trial == nil || item.Baseline == nil || item.PathInvalidatedBy != nil || item.ReviewInvalidatedBy != nil ||
		now < item.RetiredAtUnixMS || now >= item.ValidUntilUnixMS || !validTransferContinuationSample(item, runtimeTransferReviewSample{AdmissionUnixNS: admitted, Sample: sample}) ||
		sample.ObservedUnixNS/1_000_000 > now {
		return item, false
	}
	c := item.ReviewContinuation
	if c == nil {
		c = seedRuntimeTransferContinuation(item)
	}
	if c == nil || c.StoppedReason != "" || !runtimeTransferContinuationFresh(c, sample, admitted) {
		return item, false
	}
	index := slices.IndexFunc(c.Latest, func(g runtimeTransferReviewCohort) bool { return g.Path == sample.Path })
	if index < 0 || !sameRuntimeTransferPathIdentity(c.Latest[index].Samples[0].Sample, sample) {
		return item, false
	}
	copy := *c
	copy.Latest, copy.Pending = slices.Clone(c.Latest), slices.Clone(c.Pending)
	c, item.ReviewContinuation = &copy, &copy
	comparison := runtimeTransferContinuationComparison(item, now)
	pi := slices.IndexFunc(c.Pending, func(r runtimeTransferReview) bool { return r.Path == sample.Path })
	r := runtimeTransferReview{Path: sample.Path}
	if pi >= 0 {
		r = c.Pending[pi]
	}
	r.LastAdmittedUnixNS, r.LastStreamSHA256 = admitted, sample.StreamSHA256
	if comparison == nil || transferReviewAdverse(comparison, sample) {
		r.Samples = append(slices.Clone(r.Samples), runtimeTransferReviewSample{AdmissionUnixNS: admitted, Sample: sample})
	} else {
		r.Samples = nil
	}
	if pi < 0 {
		c.Pending = append(c.Pending, r)
	} else {
		c.Pending[pi] = r
	}
	if len(r.Samples) != defaultTransferSamplesPerPath {
		return item, true
	}
	floor, ok := transferReviewTimeFloor(now)
	if !ok || c.Generation == math.MaxUint32 {
		c.StoppedReason = "review_generation_exhausted"
		if !ok {
			c.StoppedReason = "invalid_review_clock"
		}
		c.CurrentComparisonIdentitySHA256 = ""
	} else {
		if c.CurrentComparisonIdentitySHA256 != "" {
			c.LastWithdrawal = &runtimeTransferReviewWithdrawal{ComparisonIdentitySHA256: c.CurrentComparisonIdentitySHA256,
				Generation: c.Generation, AtUnixMS: now, Reason: "rate_advantage_lost"}
		}
		c.Generation++
		c.Latest[index] = runtimeTransferReviewCohort{Path: sample.Path, SealedGeneration: c.Generation, Source: "ordinary_review", Samples: r.Samples}
		c.AdmissionFloorUnixNS = max(c.AdmissionFloorUnixNS, floor)
		c.CurrentComparisonIdentitySHA256 = runtimeTransferContinuationIdentity(item)
	}
	for i := range c.Pending {
		c.Pending[i].Samples = nil
	}
	return item, true
}

// Returning nil here is authoritative: never recover a superseded initial or
// first reverse comparison when current intervals overlap or have expired.
func runtimeTransferContinuationComparison(item runtimeTransferDecision, now int64, capture ...*runtimeTransferComparedSamples) *routing.TargetTransferComparison {
	c := item.ReviewContinuation
	if c == nil || c.StoppedReason != "" || len(c.Latest) != 2 || now < item.RetiredAtUnixMS || now >= item.ValidUntilUnixMS {
		return nil
	}
	var groups [2][]runtimeTransferSample
	for i, g := range c.Latest {
		for _, s := range g.Samples {
			groups[i] = append(groups[i], s.Sample)
		}
	}
	for _, order := range [][2]int{{0, 1}, {1, 0}} {
		a, b := order[0], order[1]
		comparison := runtimeTransferSamplesComparison(item.Binding, c.Latest[a].Path, c.Latest[b].Path, groups[a], groups[b], now, item.ValidUntilUnixMS, capture...)
		if comparison != nil && comparison.CandidateLowerBPS > comparison.BaselineUpperBPS {
			if item.Baseline == nil {
				return nil
			}
			comparison.RetentionBaseline = *item.Baseline
			return comparison
		}
	}
	return nil
}

// Identity is derived at the historical observation time, so loading expired
// records does not change their evidence. Exported comparisons still check now.
func runtimeTransferContinuationIdentity(item runtimeTransferDecision) string {
	c := item.ReviewContinuation
	now := item.RetiredAtUnixMS
	for _, g := range c.Latest {
		for _, v := range g.Samples {
			now = max(now, v.Sample.ObservedUnixNS/1_000_000)
		}
	}
	if runtimeTransferContinuationComparison(item, now) == nil {
		return ""
	}
	payload, err := json.Marshal(struct {
		Domain     string
		Trial      string
		Binding    routing.RouteObservedBinding
		Generation uint32
		Until      int64
		Latest     []runtimeTransferReviewCohort
	}{"netpilot/transfer-review-comparison/v1", item.Trial.IdentitySHA256, item.Binding, c.Generation, item.ValidUntilUnixMS, c.Latest})
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(payload)
	return "sha256:" + hex.EncodeToString(sum[:])
}

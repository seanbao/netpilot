package appservice

import (
	"slices"
	"sort"

	"github.com/seanbao/netpilot/internal/routing"
)

// These detached facts describe retained transport samples. Reading them does
// not issue a trial, run Rank, claim a native installation or infer completion.
type RuntimeTargetTransferPathSummary struct {
	Path                                     routing.BoundPathRef
	SampleCount, TrialSampleCount            uint32
	LowerBytesPerSecond, UpperBytesPerSecond uint64
	FirstObservedUnixMS, LastObservedUnixMS  int64
	MinSampleDurationMS, MaxSampleDurationMS uint64
	ConsistentIdentity                       bool
	AdapterChain                             []string
	RequestedAddress                         string
	DestinationIsFakeIP                      bool
}

type RuntimeTargetTransferTrialSummary struct {
	Baseline, Candidate              routing.BoundPathRef
	IdentitySHA256                   string
	IssuedAtUnixMS, ValidUntilUnixMS int64
	MaxNewConnections                uint32
}

type RuntimeTargetTransferEvidence struct {
	RuleFingerprint, RuleSpace          string
	RuleIndex                           uint32
	OriginalPath                        routing.BoundPathRef
	CreatedAtUnixMS, ValidUntilUnixMS   int64
	State, RequestedDestinationRelation string
	Trial                               *RuntimeTargetTransferTrialSummary
	Paths                               []RuntimeTargetTransferPathSummary
	ReviewPaths                         []RuntimeTargetTransferPathSummary
	ReviewContinuation                  *RuntimeTargetTransferContinuationSummary
}

// This shared projector consumes only immutable decision facts. The legacy
// caller keeps its original source/epoch/binding checks above it; scoped reads
// do not invent a legacy RuntimeTargetLearning or target lease to use it.
type runtimeTransferDecisionProjection struct {
	CreatedAtUnixMS, ValidUntilUnixMS   int64
	State, RequestedDestinationRelation string
	Trial                               *RuntimeTargetTransferTrialSummary
	Paths, ReviewPaths                  []RuntimeTargetTransferPathSummary
	ReviewContinuation                  *RuntimeTargetTransferContinuationSummary
}

func projectRuntimeTransferDecision(d runtimeTransferDecision, now int64) runtimeTransferDecisionProjection {
	v := runtimeTransferDecisionProjection{CreatedAtUnixMS: d.CreatedUnixMS, ValidUntilUnixMS: d.ValidUntilUnixMS, State: "collecting"}
	if d.Trial != nil && d.Baseline != nil {
		v.Trial = &RuntimeTargetTransferTrialSummary{Baseline: *d.Baseline, Candidate: d.Trial.Candidate,
			IdentitySHA256: d.Trial.IdentitySHA256, IssuedAtUnixMS: d.Trial.IssuedAtUnixMS, ValidUntilUnixMS: d.Trial.ValidUntilUnixMS, MaxNewConnections: d.Trial.MaxNewConnections}
	}
	v.Paths = runtimeTransferPathSummaries(d.Samples, d.Trial)
	for _, p := range v.Paths {
		if !p.ConsistentIdentity {
			v.State = "incomparable"
		}
	}
	var reviews []runtimeTransferSample
	for _, r := range d.Reviews {
		// Only the completed streak caused withdrawal. An opposing, partial
		// streak remains a private admission watermark for continuation.
		if d.RetiredAtUnixMS != 0 && len(r.Samples) != defaultTransferSamplesPerPath {
			continue
		}
		for _, s := range r.Samples {
			reviews = append(reviews, s.Sample)
		}
	}
	v.ReviewPaths = runtimeTransferPathSummaries(reviews, nil)
	v.ReviewContinuation = runtimeTransferContinuationSummary(d, now)
	if now < d.CreatedUnixMS || now >= d.ValidUntilUnixMS {
		v.State = "expired"
	} else if d.ReviewInvalidatedBy != nil || d.PathInvalidatedBy != nil || d.CohortInvalidatedBy != nil {
		v.State = "incomparable"
	} else if d.TrialStoppedBy != nil {
		v.State = "trial_stopped"
	} else if d.RetiredAtUnixMS != 0 {
		v.State = "preference_retired"
	} else if c := runtimeTransferDecisionComparison(d, now); c != nil {
		v.State = "comparison_ready"
		switch c.RequestedDestinationRelation {
		case routing.TransferSameRequestedDestination:
			v.RequestedDestinationRelation = "same"
		case routing.TransferChangedRequestedDestination:
			v.RequestedDestinationRelation = "changed"
		case routing.TransferOriginUnobserved:
			v.RequestedDestinationRelation = "unobserved"
		}
	}
	return v
}

func runtimeTargetTransferEvidence(value *runtimeTargetLearningState, lease routing.TargetEvidenceLease, scopeID string, now int64) []*RuntimeTargetTransferEvidence {
	var result []*RuntimeTargetTransferEvidence
	for _, d := range value.TransferDecisions {
		b := d.Binding
		if b.TargetIdentity != lease.Target || b.TargetEpoch != lease.Epoch || b.ScopeIdentitySHA256 != scopeID ||
			b.ScopeEpoch != value.ScopeEpoch || b.RuleIndex == nil || !runtimeTransferBindingCurrent(value, b) {
			continue
		}
		p := projectRuntimeTransferDecision(d, now)
		v := &RuntimeTargetTransferEvidence{RuleFingerprint: b.RuleFingerprint, RuleSpace: b.RuleSpace, RuleIndex: *b.RuleIndex,
			OriginalPath: b.OriginalPath, CreatedAtUnixMS: p.CreatedAtUnixMS, ValidUntilUnixMS: p.ValidUntilUnixMS, State: p.State,
			RequestedDestinationRelation: p.RequestedDestinationRelation, Trial: p.Trial, Paths: p.Paths, ReviewPaths: p.ReviewPaths, ReviewContinuation: p.ReviewContinuation}
		result = append(result, v)
	}
	// Pagination remains stable even if the admission table was rebuilt.
	sort.Slice(result, func(i, j int) bool {
		a, b := result[i], result[j]
		if a.RuleSpace != b.RuleSpace {
			return a.RuleSpace < b.RuleSpace
		}
		if a.RuleIndex != b.RuleIndex {
			return a.RuleIndex < b.RuleIndex
		}
		return a.RuleFingerprint < b.RuleFingerprint
	})
	return result
}

func runtimeTransferPathSummaries(samples []runtimeTransferSample, trial *routing.RouteTransferTrial) []RuntimeTargetTransferPathSummary {
	var result []RuntimeTargetTransferPathSummary
	groups := map[routing.BoundPathRef][]runtimeTransferSample{}
	for _, sample := range samples {
		groups[sample.Path] = append(groups[sample.Path], sample)
	}
	for path, samples := range groups {
		first := samples[0]
		p := RuntimeTargetTransferPathSummary{Path: path, ConsistentIdentity: true,
			LowerBytesPerSecond: transferSampleRate(first), FirstObservedUnixMS: first.ObservedUnixNS / 1_000_000,
			MinSampleDurationMS: uint64(first.ElapsedNS / 1_000_000),
			AdapterChain:        append([]string(nil), first.AdapterChain...), RequestedAddress: first.RequestedAddress, DestinationIsFakeIP: first.DestinationIsFakeIP}
		for _, sample := range samples {
			p.SampleCount++
			if trial != nil && sample.Path == trial.Candidate && sample.TrialIdentitySHA256 == trial.IdentitySHA256 {
				p.TrialSampleCount++
			}
			rate, observed := transferSampleRate(sample), sample.ObservedUnixNS/1_000_000
			p.LowerBytesPerSecond, p.UpperBytesPerSecond = min(p.LowerBytesPerSecond, rate), max(p.UpperBytesPerSecond, rate)
			p.FirstObservedUnixMS, p.LastObservedUnixMS = min(p.FirstObservedUnixMS, observed), max(p.LastObservedUnixMS, observed)
			p.MinSampleDurationMS, p.MaxSampleDurationMS = min(p.MinSampleDurationMS, uint64(sample.ElapsedNS/1_000_000)), max(p.MaxSampleDurationMS, uint64(sample.ElapsedNS/1_000_000))
			p.ConsistentIdentity = p.ConsistentIdentity && slices.Equal(first.AdapterChain, sample.AdapterChain) &&
				first.RequestedAddress == sample.RequestedAddress && first.DestinationIsFakeIP == sample.DestinationIsFakeIP
		}
		if !p.ConsistentIdentity {
			// Never label mixed samples with the first sample's node/address.
			p.AdapterChain, p.RequestedAddress, p.DestinationIsFakeIP = nil, "", false
		}
		result = append(result, p)
	}
	sort.Slice(result, func(i, j int) bool {
		a, b := result[i].Path, result[j].Path
		if a.Type != b.Type {
			return a.Type < b.Type
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.GraphGeneration < b.GraphGeneration
	})
	return result
}

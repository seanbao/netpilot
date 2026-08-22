package appservice

import "github.com/seanbao/netpilot/internal/routing"

// Initial and first-review summaries retain their historical meaning. These
// facts expose the latest two sealed groups, which need not be simultaneous.
type RuntimeTargetTransferContinuationCohort struct {
	Source           string
	SealedGeneration uint32
	Path             RuntimeTargetTransferPathSummary
}

type RuntimeTargetTransferContinuationSummary struct {
	Generation                             uint32
	Phase, CurrentComparisonIdentitySHA256 string
	RequestedDestinationRelation           string
	FirstRetiredAtUnixMS, ValidUntilUnixMS int64
	ComparisonValidUntilUnixMS             int64
	Latest                                 []RuntimeTargetTransferContinuationCohort
	Pending                                []RuntimeTargetTransferPathSummary
	LastWithdrawalIdentitySHA256           string
	LastWithdrawalGeneration               uint32
	LastWithdrawalAtUnixMS                 int64
}

func runtimeTransferContinuationSummary(item runtimeTransferDecision, now int64) *RuntimeTargetTransferContinuationSummary {
	c := item.ReviewContinuation
	if c == nil {
		return nil
	}
	v := &RuntimeTargetTransferContinuationSummary{Generation: c.Generation, Phase: "collecting", FirstRetiredAtUnixMS: item.RetiredAtUnixMS, ValidUntilUnixMS: item.ValidUntilUnixMS}
	for _, g := range c.Latest {
		var samples []runtimeTransferSample
		for _, s := range g.Samples {
			samples = append(samples, s.Sample)
		}
		v.Latest = append(v.Latest, RuntimeTargetTransferContinuationCohort{Source: g.Source, SealedGeneration: g.SealedGeneration, Path: runtimeTransferPathSummaries(samples, item.Trial)[0]})
	}
	var pending []runtimeTransferSample
	for _, r := range c.Pending {
		for _, s := range r.Samples {
			pending = append(pending, s.Sample)
		}
	}
	v.Pending = runtimeTransferPathSummaries(pending, nil)
	if w := c.LastWithdrawal; w != nil {
		v.LastWithdrawalIdentitySHA256, v.LastWithdrawalGeneration, v.LastWithdrawalAtUnixMS = w.ComparisonIdentitySHA256, w.Generation, w.AtUnixMS
	}
	if now < item.RetiredAtUnixMS || now >= item.ValidUntilUnixMS {
		v.Phase = "expired"
	} else if item.PathInvalidatedBy != nil || item.ReviewInvalidatedBy != nil || c.StoppedReason != "" {
		v.Phase = "incomparable"
	} else if comparison := runtimeTransferContinuationComparison(item, now); comparison != nil {
		v.Phase, v.CurrentComparisonIdentitySHA256, v.ComparisonValidUntilUnixMS = "comparison_ready", c.CurrentComparisonIdentitySHA256, comparison.ValidUntilUnixMS
		switch comparison.RequestedDestinationRelation {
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

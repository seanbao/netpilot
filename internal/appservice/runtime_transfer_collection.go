package appservice

import (
	"reflect"

	"github.com/seanbao/netpilot/internal/routing"
)

// Retain a sampled baseline before trial issuance and after an incomplete trial
// expires. Expiry must not promote the unproven candidate via ordinary dial
// scoring. The original rule wins before issuance when it has qualified samples;
// after expiry, retain the exact issued baseline. Rank still checks authorization
// and availability. This preference creates no new connection allowance.
func runtimeTransferCollectionPreference(value *runtimeTargetLearningState, binding routing.RouteObservedBinding, now int64) *routing.TransferCollectionPreference {
	return runtimeTransferCollectionFrom(value, binding, now, binding.OriginalPath)
}

// Use the selected baseline's own identity and deadline, even when a
// concurrent sample also exists on the original path.
func runtimeTransferCollectionFrom(value *runtimeTargetLearningState, binding routing.RouteObservedBinding, now int64, initial routing.BoundPathRef) *routing.TransferCollectionPreference {
	if value == nil {
		return nil
	}
	for _, item := range value.TransferDecisions {
		if !reflect.DeepEqual(item.Binding, binding) || item.PathInvalidatedBy != nil ||
			item.RetiredAtUnixMS != 0 || now < item.CreatedUnixMS || now >= item.ValidUntilUnixMS || len(item.Samples) == 0 {
			continue
		}
		ended := item.Trial != nil && item.Baseline != nil && (item.TrialStoppedBy != nil || item.CohortInvalidatedBy != nil || now >= item.Trial.ValidUntilUnixMS)
		if item.Trial != nil || item.Baseline != nil {
			if !ended || item.CohortInvalidatedBy == nil && runtimeTransferOriginalComparison(item, now) != nil {
				continue
			}
		}
		path := initial
		if ended {
			path = *item.Baseline
		} else if path == binding.OriginalPath && runtimeTransferBaselineSampleCount(item, path, now) == 0 {
			path = item.Samples[0].Path
		}
		if runtimeTransferBaselineSampleCount(item, path, now) == 0 || !runtimeTransferPathIdentityConsistent(item, path) {
			continue
		}
		key, err := routing.RoutePlanTargetMatchKey(binding.TargetIdentity)
		if err != nil {
			return nil
		}
		until := item.ValidUntilUnixMS
		for _, sample := range item.Samples {
			if sample.Path == path && sample.TrialIdentitySHA256 == item.BaselineTrialIdentitySHA256 {
				until = min(until, sample.ObservedUnixNS/1_000_000+defaultTransferDecisionTTLMS)
			}
		}
		if until <= now {
			return nil
		}
		return &routing.TransferCollectionPreference{MatchKey: key, Baseline: path, ValidUntilUnixMS: until, TrialEnded: ended}
	}
	return nil
}

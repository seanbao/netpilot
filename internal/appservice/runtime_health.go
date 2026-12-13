package appservice

import (
	"math"
	"strings"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// A route plan may remain valid for days, but path-health observations describe
// the current underlay. Bound them to the same five-minute horizon used by
// target evidence so a brief radio outage cannot poison a stable Android
// network context for the entire policy-cache lifetime.
const maxRuntimePathHealthEvidenceAgeMS int64 = 5 * 60 * 1_000

func runtimePathHealthSnapshot(
	spec routing.CanonicalPolicySpec,
	network routing.NetworkContext,
	samples []model.MetricSample,
	nowUnixMS int64,
) (routing.PathHealthSnapshot, error) {
	attempts := make([]routing.FlowAttempt, 0, len(samples))
	evidenceDeadline := int64(0)
	evidenceTTLMS := min(int64(spec.PlanTTLSeconds)*1_000, maxRuntimePathHealthEvidenceAgeMS)
	paths := make(map[string]routing.BoundPathRef, len(spec.AllowedPaths))
	for _, path := range spec.AllowedPaths {
		paths[pathKey(model.PathRef{Type: string(path.Type), Name: path.Name})] = path
	}
	for index, sample := range samples {
		if !runtimeMetricSampleEligibleForPathLearning(sample) {
			continue
		}
		if sample.NetworkContextID != network.OpaqueID || sample.RoutePlanGeneration == 0 ||
			sample.ID == "" || sample.RecordedAt <= 0 || sample.RecordedAt > math.MaxInt64/1_000 {
			continue
		}
		path, exists := paths[pathKey(sample.Path)]
		if !exists {
			continue
		}
		terminalUnixMS := sample.RecordedAt * 1_000
		// RoutePlan TTL remains an upper bound, while volatile underlay health
		// has a shorter ceiling independent of a long-lived policy cache.
		if terminalUnixMS > nowUnixMS || nowUnixMS-terminalUnixMS >= evidenceTTLMS {
			continue
		}
		deadline := int64(math.MaxInt64)
		if terminalUnixMS <= math.MaxInt64-evidenceTTLMS {
			deadline = terminalUnixMS + evidenceTTLMS
		}
		if evidenceDeadline == 0 || deadline < evidenceDeadline {
			evidenceDeadline = deadline
		}
		match := routing.RouteMatchKey{
			Kind:  strings.ToUpper(strings.TrimSpace(sample.MatchKind)),
			Value: strings.TrimSpace(sample.MatchValue),
		}
		outcome := routing.FlowOutcomeConnected
		if !sample.Success {
			outcome = routing.FlowOutcomePreConnectFailure
			if strings.Contains(strings.ToLower(sample.FailureReason), "timeout") {
				outcome = routing.FlowOutcomeTimeout
			}
		}
		bytesReceived := uint64(0)
		if sample.Success && sample.TransferBytes > 0 {
			bytesReceived = uint64(sample.TransferBytes)
		}
		throughput := uint64(0)
		source := runtimeFlowAttemptSource(sample)
		// Legacy passive samples measured lifetime bytes, including upload and
		// application idle time. Even persisted samples cannot provide a path
		// throughput score; target transfer evidence has separate custody.
		monitor := sample.Provenance != nil && sample.Provenance.Producer.Kind == model.RuntimeEvidenceProducerConnectionMonitor
		if sample.ThroughputBPS > 0 && source != routing.FlowAttemptSourcePassive && !monitor {
			throughput = min(uint64(sample.ThroughputBPS), uint64(routing.MaxHealthThroughputBPS))
		}
		latency := uint32(0)
		if sample.LatencyMS > 0 {
			latency = uint32(min(sample.LatencyMS, int64(math.MaxUint32)))
		}
		attempts = append(attempts, routing.FlowAttempt{
			BytesReceived:       bytesReceived,
			ConnectLatencyMS:    latency,
			ContextID:           network.OpaqueID,
			MatchKey:            match,
			OpaqueFlowID:        sample.ID,
			Outcome:             outcome,
			Path:                path,
			Phase:               routing.FlowAttemptPhaseTerminal,
			RoutePlanGeneration: sample.RoutePlanGeneration,
			Source:              source,
			SourceSequence:      uint64(index) + 1, // retained metric history is in append order
			TerminalUnixMS:      terminalUnixMS,
			ThroughputBPS:       throughput,
		})
	}
	circuitOpenForMS := int64(spec.HedgeDelayMS) * 100
	circuitOpenForMS = min(max(circuitOpenForMS, int64(30_000)), int64(5*60_000))
	health, err := routing.ReducePathHealth(routing.ReducePathHealthInput{
		Attempts:         attempts,
		CircuitOpenForMS: circuitOpenForMS,
		ContextID:        network.OpaqueID,
		FailureThreshold: spec.ProbeBudget.FailureThreshold,
		MinimumHealthBPS: spec.MinimumHealthBPS,
		NowUnixMS:        nowUnixMS,
		Paths:            spec.AllowedPaths,
	})
	health.ValidUntilUnixMS = evidenceDeadline
	return health, err
}

// ManualProbe and AutomaticProbe both probe one requested endpoint. Neither a
// successful connect nor a failed arbitrary URL proves all-target path health:
// failures may instead belong to that endpoint, its credentials, or the local
// probe controller. Retain the receipts for diagnostics, but do not score them
// or build legacy decisions from them. Fence both sources and producer kinds so
// persisted receipts cannot gain authority by omitting or relabeling a source.
// A FailureReason string (including path_unavailable) cannot grant native
// node-absence custody; issued native target evidence has its separate channel.
// ConnectionMonitor may retain a positive close whose establishment custody is
// unknown/expired. Blank/zero tags are diagnostic, not permission to populate a
// network-agnostic legacy cache. A present tuple still does not replace native
// owner admission or make this legacy writer grant-aware.
func runtimeMetricSampleEligibleForPathLearning(sample model.MetricSample) bool {
	source := strings.ToLower(strings.TrimSpace(sample.AttemptSource))
	if source == "reactive_probe" || source == "warm_probe" {
		return false
	}
	// Old Android monitors could emit a negative sample for the *winning*
	// path just because another candidate failed and the winner had no
	// downstream bytes. A transfer size, generation or latency on that
	// record does not make it a failed dial. Keep the raw diagnostic but
	// exclude it from both health and legacy cache rebuilds.
	reason := strings.ToLower(strings.TrimSpace(sample.FailureReason))
	if sample.Success && reason != "" || provisionalNoReply(reason) {
		return false
	}
	switch reason {
	case routing.TargetFailureZeroDownloadStall, routing.TargetFailureTCPResponseTimeout, "zero_download_stall_fallback_recorded",
		"canceled", "cancelled", "context canceled", "context cancelled",
		"capacity_unavailable", "native_unavailable", "invalid_native_result":
		// Neither a target-specific fallback nor a local cancellation is
		// evidence of a generally unhealthy outbound.
		return false
	}
	if sample.Provenance != nil {
		switch sample.Provenance.Producer.Kind {
		case model.RuntimeEvidenceProducerAutomaticProbe, model.RuntimeEvidenceProducerManualProbe:
			return false
		case model.RuntimeEvidenceProducerConnectionMonitor:
			if sample.RoutePlanGeneration == 0 || sample.NetworkContextID == "" ||
				sample.NetworkContextID != strings.TrimSpace(sample.NetworkContextID) || len(sample.NetworkContextID) > 256 {
				return false
			}
		}
	}
	return true
}

func runtimeFlowAttemptSource(sample model.MetricSample) routing.FlowAttemptSource {
	switch sample.AttemptSource {
	case "warm_probe":
		return routing.FlowAttemptSourceWarmProbe
	case "reactive_probe":
		return routing.FlowAttemptSourceReactiveProbe
	case "half_open":
		return routing.FlowAttemptSourceHalfOpen
	case "passive":
		return routing.FlowAttemptSourcePassive
	}
	if sample.Provenance != nil {
		switch sample.Provenance.Producer.Kind {
		case model.RuntimeEvidenceProducerAutomaticProbe:
			return routing.FlowAttemptSourceReactiveProbe
		case model.RuntimeEvidenceProducerManualProbe,
			model.RuntimeEvidenceProducerStartupSelfTest:
			return routing.FlowAttemptSourceWarmProbe
		}
	}
	return routing.FlowAttemptSourcePassive
}

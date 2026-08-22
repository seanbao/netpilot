package appservice

import (
	"math"
	"strings"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func runtimePathHealthSnapshot(
	spec routing.CanonicalPolicySpec,
	network routing.NetworkContext,
	samples []model.MetricSample,
	nowUnixMS int64,
) (routing.PathHealthSnapshot, error) {
	attempts := make([]routing.FlowAttempt, 0, len(samples))
	evidenceDeadline := int64(0)
	paths := make(map[string]routing.BoundPathRef, len(spec.AllowedPaths))
	for _, path := range spec.AllowedPaths {
		paths[pathKey(model.PathRef{Type: string(path.Type), Name: path.Name})] = path
	}
	for _, sample := range samples {
		if sample.NetworkContextID != network.OpaqueID || sample.RoutePlanGeneration == 0 ||
			sample.ID == "" || sample.RecordedAt <= 0 || sample.RecordedAt > math.MaxInt64/1_000 {
			continue
		}
		path, exists := paths[pathKey(sample.Path)]
		if !exists {
			continue
		}
		terminalUnixMS := sample.RecordedAt * 1_000
		// RoutePlan TTL also bounds the age of the evidence authorizing it.
		if terminalUnixMS > nowUnixMS || nowUnixMS-terminalUnixMS >= int64(spec.PlanTTLSeconds)*1_000 {
			continue
		}
		ttlMS := int64(spec.PlanTTLSeconds) * 1_000
		deadline := int64(math.MaxInt64)
		if terminalUnixMS <= math.MaxInt64-ttlMS {
			deadline = terminalUnixMS + ttlMS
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
		if sample.ThroughputBPS > 0 {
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
			Source:              runtimeFlowAttemptSource(sample),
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

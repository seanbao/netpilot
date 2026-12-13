package appservice

import (
	"errors"
	"fmt"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func runtimeTargetSnapshotEntries(req model.RuntimePathPlanRequest, graph routing.PathGraph, policy routing.CanonicalPolicySpec,
	network routing.NetworkContext, health routing.PathHealthSnapshot, fallback routing.RoutePlanSnapshotEntry,
	overlays []routing.RoutePlanSnapshotEntry, evidence routing.TargetEvidenceSnapshot) ([]routing.RoutePlanSnapshotEntry, error) {
	graphHash, err := routing.PathGraphSHA256(graph)
	if err != nil {
		return nil, err
	}
	expected := routing.TargetEvidenceScope{Profile: graph.ProfileIdentity, ConfigurationRevision: req.RuntimeConfig.ConfigurationRevision,
		PolicySHA256: network.PolicySHA256, PathGraphSHA256: graphHash, NetworkContextID: network.OpaqueID,
		DNSContextID: routing.RoutePlanDNSContextID(network.OpaqueID, network.DNSEpoch)}
	view, err := routing.ReduceTargetEvidence(routing.ReduceTargetEvidenceInput{Previous: evidence, Scope: expected,
		ScopeEpoch: evidence.ScopeEpoch, NowUnixMS: req.NowUnixMS})
	if err != nil {
		return nil, fmt.Errorf("runtime target planner: %w", err)
	}
	bases := append([]routing.RoutePlanSnapshotEntry{fallback}, overlays...)
	entries := make([]routing.RoutePlanSnapshotEntry, 0, len(view.Leases)*len(bases))
	for _, base := range bases {
		if base.Constraint.Class != routing.RuleConstraintFallback && base.Constraint.Class != routing.RuleConstraintAdaptive {
			continue
		}
		spec := policy
		if base.BuildPolicy != nil {
			spec = *base.BuildPolicy
		}
		prepared, err := routing.PrepareRankContext(graph, spec)
		if err != nil {
			return nil, err
		}
		entryNetwork := network
		entryNetwork.PolicySHA256, err = routing.CanonicalPolicySHA256(spec)
		if err != nil {
			return nil, err
		}
		baseHealth := health
		if base.BuildPolicy != nil {
			baseHealth, err = runtimePathHealthSnapshot(spec, entryNetwork, req.RuntimeConfig.MetricSamples, req.NowUnixMS)
			if err != nil {
				return nil, err
			}
		}
		for _, lease := range view.Leases {
			match, err := routing.RoutePlanTargetMatchKey(lease.Target)
			if err != nil {
				return nil, err
			}
			scopedHealth := runtimeTargetRankHealth(baseHealth, view, lease.Target, req.NowUnixMS)
			plan, err := routing.Rank(routing.RankInput{Prepared: prepared, Network: entryNetwork, Health: scopedHealth,
				Flow: routing.FlowContext{MatchKey: match, AllowedPaths: base.Scope.Candidates,
					RequireIPv4: lease.Target.Family == routing.TargetFamilyIPv4, RequireIPv6: lease.Target.Family == routing.TargetFamilyIPv6},
				PlanGeneration: req.RuntimeConfig.StateVersion.Generation, NowUnixMS: req.NowUnixMS})
			if errors.Is(err, routing.ErrNoEligiblePath) {
				// No target plan is preferable to silently bypassing a known cooldown.
				// Native keeps the authoritative constrained baseline; no hidden path is added.
				continue
			}
			if err != nil {
				return nil, err
			}
			entry := base
			entry.Plan = plan
			entry.Target = &routing.RoutePlanTargetBinding{Identity: lease.Target, Epoch: lease.Epoch}
			entries = append(entries, entry)
		}
	}
	return entries, nil
}

// Only this detached RankInput sees target transport facts. UDP availability
// requires matched two-way datagrams; an allocated socket is insufficient.
// Global health and other targets retain their original evidence. Neither
// transport layer becomes TLS, HTTP, or application success.
func runtimeTargetRankHealth(base routing.PathHealthSnapshot, evidence routing.TargetEvidenceSnapshot, target routing.TargetIdentity, now int64) routing.PathHealthSnapshot {
	return runtimeTargetRankHealthAtLevel(base, evidence, target, runtimeTargetAvailabilityLevel(target), now, false)
}

func runtimeTargetRankHealthAtLevel(base routing.PathHealthSnapshot, evidence routing.TargetEvidenceSnapshot, target routing.TargetIdentity, level routing.TargetEvidenceLevel, now int64, includeDegraded bool) routing.PathHealthSnapshot {
	result := base
	result.Paths = append([]routing.PathHealth(nil), base.Paths...)
	for _, record := range evidence.Records {
		if record.Key.Target != target || record.Key.Level != level || record.Key.VerificationID != "" {
			continue
		}
		summary := targetRankSummary(record, now)
		softFailure := includeDegraded && summary.State == routing.TargetEvidenceDegraded
		if target.Protocol == routing.TargetUDP && level == routing.TargetEvidenceDial && summary.State != routing.TargetEvidenceCooling {
			continue // UDP setup can supply cooldown, never target reachability.
		}
		if summary.ValidUntilUnixMS <= now || summary.LastObservedUnixMS > now ||
			(summary.State != routing.TargetEvidenceCooling && summary.State != routing.TargetEvidenceAvailable && !softFailure) {
			continue
		}
		if result.ValidUntilUnixMS == 0 || summary.ValidUntilUnixMS < result.ValidUntilUnixMS {
			result.ValidUntilUnixMS = summary.ValidUntilUnixMS
		}
		index := -1
		for i := range result.Paths {
			if result.Paths[i].Path == record.Key.Path {
				index = i
				break
			}
		}
		if index < 0 {
			result.Paths = append(result.Paths, routing.PathHealth{Path: record.Key.Path, ContextID: base.ContextID, State: routing.PathHealthUnknown})
			index = len(result.Paths) - 1
		}
		value := &result.Paths[index]
		// A global probe/other-target circuit is a prior, not proof that this
		// exact target cannot use the path. Current target dial evidence may
		// replace it in this detached view. Explicit quarantine remains hard.
		if value.State == routing.PathHealthQuarantined || softFailure &&
			(value.State == routing.PathHealthUnhealthy || value.LastObservedUnixMS > summary.LastObservedUnixMS) {
			continue
		}
		value.EvidenceCount = uint32(summary.SuccessCount) + uint32(summary.FailureCount)
		value.LastObservedUnixMS = summary.LastObservedUnixMS
		switch summary.State {
		case routing.TargetEvidenceDegraded:
			// A single scoped TCP refusal keeps the path as a serial fallback.
			value.State = routing.PathHealthDegraded
			value.ConsecutiveFailures = summary.ConsecutiveFailures
			value.CircuitOpenUntilUnixMS = 0
			value.EvidenceCount, value.AvailabilityConfidenceBPS = 0, 0
		case routing.TargetEvidenceCooling:
			value.State = routing.PathHealthUnhealthy
			value.CircuitOpenUntilUnixMS = summary.CooldownUntilUnixMS
			value.ConsecutiveFailures = summary.ConsecutiveFailures
		case routing.TargetEvidenceAvailable:
			value.State = routing.PathHealthHealthy
			value.CircuitOpenUntilUnixMS = 0
			value.ConsecutiveFailures = 0
			value.EvidenceCount = uint32(summary.SuccessCount)
			value.AvailabilityConfidenceBPS = summary.ConfidenceBPS
			if record.Key.Level == routing.TargetEvidenceDial {
				value.ConnectLatencyP50MS = summary.LatencyP50MS
				value.ConnectLatencyP95MS = summary.LatencyP50MS
			}
		}
	}
	return result
}

// A later inconclusive close cannot refresh an older success or failure
// when Rank compares observations from different protocol layers.
func targetRankSummary(record routing.TargetEvidenceRecord, now int64) routing.TargetEvidenceSummary {
	summary := record.Summary
	if summary.UnknownCount == 0 && summary.CancelledCount == 0 {
		return summary
	}
	for i := len(record.Events) - 1; i >= 0; i-- {
		e := record.Events[i]
		if e.ValidUntilUnixMS > now && (e.Outcome == routing.TargetEvidenceSuccess ||
			e.Outcome == routing.TargetEvidenceFailure && e.FailureCode != routing.TargetFailureZeroDownloadStall) {
			summary.LastObservedUnixMS = e.ObservedAtUnixMS
			break
		}
	}
	return summary
}

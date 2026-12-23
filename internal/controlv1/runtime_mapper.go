package controlv1

import (
	"fmt"
	"math"
	"strings"

	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
)

func runtimeConfigResponse(config *model.RuntimeConfig) (*contractv1.RuntimeConfigResponse, error) {
	if config == nil {
		return nil, fmt.Errorf("runtime config is nil")
	}
	profileID := strings.TrimSpace(config.ProfileID)
	if profileID == "" || profileID != config.ProfileID {
		return nil, fmt.Errorf("runtime config identity is invalid")
	}
	stateVersion, err := stateVersionMessage(config.StateVersion)
	if err != nil {
		return nil, fmt.Errorf("runtime config state version is invalid: %w", err)
	}
	policy, err := runtimePolicyMessage(config.RuntimePolicy, profileID)
	if err != nil {
		return nil, err
	}
	observationTotal, err := nonnegativeUint32(config.ObservationTotal, "observation_total")
	if err != nil {
		return nil, err
	}
	metricTotal, err := nonnegativeUint32(config.MetricSampleTotal, "metric_sample_total")
	if err != nil {
		return nil, err
	}
	changeTotal, err := nonnegativeUint32(
		config.ChangeHistoryTotal,
		"change_history_total",
	)
	if err != nil {
		return nil, err
	}
	if config.ObservationTotal < len(config.Observations) ||
		config.MetricSampleTotal < len(config.MetricSamples) ||
		config.ChangeHistoryTotal < len(config.ChangeHistory) {
		return nil, fmt.Errorf("runtime config totals are smaller than their projections")
	}
	response := &contractv1.RuntimeConfigResponse{
		ProfileId:             profileID,
		RuntimePolicy:         policy,
		ObservationTotal:      observationTotal,
		MetricSampleTotal:     metricTotal,
		ChangeHistoryTotal:    changeTotal,
		StateVersion:          stateVersion,
		ConfigurationRevision: config.ConfigurationRevision,
	}
	if overrides := config.SelectorOverrides; overrides != nil {
		response.SelectorOverrides = &contractv1.SelectorGroupOverridesSnapshot{ControlRevision: overrides.ControlRevision}
		for _, selection := range overrides.Selections {
			response.SelectorOverrides.Selections = append(response.SelectorOverrides.Selections, &contractv1.SelectorGroupSelection{
				GroupName: selection.GroupName, SelectedMember: selection.SelectedMember,
			})
		}
	}
	if config.Profile != nil {
		if config.Profile.ID != profileID || !contentSHA256Pattern.MatchString(config.Profile.ContentSHA256) {
			return nil, fmt.Errorf("runtime config source profile identity is invalid")
		}
		response.ProfileContentSha256 = config.Profile.ContentSHA256
	}
	if config.RoutingPolicy != nil {
		response.RoutingPolicy, err = routingPolicyBundleMessage(*config.RoutingPolicy, profileID)
		if err != nil {
			return nil, fmt.Errorf("routing policy: %w", err)
		}
	}
	if config.AdaptiveRoutingPolicy != nil {
		response.AdaptiveRoutingPolicy, err = adaptiveRoutingPolicySummaryMessage(
			config.AdaptiveRoutingPolicy,
		)
		if err != nil {
			return nil, fmt.Errorf("adaptive routing policy: %w", err)
		}
	}
	if config.AdaptiveRoutingMigration != nil {
		response.AdaptiveRoutingMigration, err = adaptiveRoutingMigrationPreviewMessage(
			config.AdaptiveRoutingMigration,
		)
		if err != nil {
			return nil, fmt.Errorf("adaptive routing migration: %w", err)
		}
	}
	for index, path := range config.AvailablePaths {
		mapped, mapErr := runtimePathMessage(path)
		if mapErr != nil {
			return nil, fmt.Errorf("available_paths[%d]: %w", index, mapErr)
		}
		response.AvailablePaths = append(response.AvailablePaths, mapped)
	}
	if len(response.AvailablePaths) == 0 {
		return nil, fmt.Errorf("runtime config has no available paths")
	}
	for index, rule := range config.RuleOverlays {
		mapped, mapErr := runtimeRuleMessage(rule, profileID)
		if mapErr != nil {
			return nil, fmt.Errorf("rule_overlays[%d]: %w", index, mapErr)
		}
		response.RuleOverlays = append(response.RuleOverlays, mapped)
	}
	for index, cache := range config.DecisionCache {
		mapped, mapErr := decisionCacheMessage(cache, profileID)
		if mapErr != nil {
			return nil, fmt.Errorf("decision_cache[%d]: %w", index, mapErr)
		}
		response.DecisionCache = append(response.DecisionCache, mapped)
	}
	for index, observation := range config.Observations {
		mapped, mapErr := runtimeObservationMessage(observation, profileID)
		if mapErr != nil {
			return nil, fmt.Errorf("observations[%d]: %w", index, mapErr)
		}
		response.Observations = append(response.Observations, mapped)
	}
	for index, sample := range config.MetricSamples {
		mapped, mapErr := metricSampleMessage(sample, profileID)
		if mapErr != nil {
			return nil, fmt.Errorf("metric_samples[%d]: %w", index, mapErr)
		}
		response.MetricSamples = append(response.MetricSamples, mapped)
	}
	for index, change := range config.ChangeHistory {
		mapped, mapErr := runtimeChangeMessage(change, profileID)
		if mapErr != nil {
			return nil, fmt.Errorf("change_history[%d]: %w", index, mapErr)
		}
		response.ChangeHistory = append(response.ChangeHistory, mapped)
	}
	return response, nil
}

func adaptiveRoutingPolicySummaryMessage(
	summary *model.AdaptiveRoutingPolicySummary,
) (*contractv1.AdaptiveRoutingPolicySummary, error) {
	if summary == nil || summary.SchemaVersion == 0 ||
		!contentSHA256Pattern.MatchString(summary.CanonicalPolicySHA256) ||
		summary.AllowedPathCount <= 0 || summary.AllowedPathCount > 256 ||
		summary.MaxParallelAttempts <= 0 || summary.MaxParallelAttempts > 2 ||
		summary.ConnectionFallbackEnabled != (summary.MaxParallelAttempts > 1) {
		return nil, fmt.Errorf("summary identity or bounds are invalid")
	}
	scope := contractv1.AdaptiveRoutingScope_ADAPTIVE_ROUTING_SCOPE_UNSPECIFIED
	switch summary.AdaptiveScope {
	case "fallback_only":
		scope = contractv1.AdaptiveRoutingScope_ADAPTIVE_ROUTING_SCOPE_FALLBACK_ONLY
	case "selected_rules":
		scope = contractv1.AdaptiveRoutingScope_ADAPTIVE_ROUTING_SCOPE_SELECTED_RULES
	case "all_rules":
		scope = contractv1.AdaptiveRoutingScope_ADAPTIVE_ROUTING_SCOPE_ALL_RULES
	default:
		return nil, fmt.Errorf("summary adaptive scope is invalid")
	}
	enforcement, err := adaptiveRoutingEnforcementValue(summary.EnforcementMode)
	if err != nil {
		return nil, err
	}
	optimizationEnabled := summary.OptimizationEnabled
	directAllowed := summary.DirectAllowed
	proxyAllowed := summary.ProxyAllowed
	connectionFallbackEnabled := summary.ConnectionFallbackEnabled
	return &contractv1.AdaptiveRoutingPolicySummary{
		SchemaVersion:             summary.SchemaVersion,
		CanonicalPolicySha256:     summary.CanonicalPolicySHA256,
		AdaptiveScope:             scope,
		EnforcementMode:           enforcement,
		OptimizationEnabled:       &optimizationEnabled,
		AllowedPathCount:          uint32(summary.AllowedPathCount),
		DirectAllowed:             &directAllowed,
		ProxyAllowed:              &proxyAllowed,
		ConnectionFallbackEnabled: &connectionFallbackEnabled,
		MaxParallelAttempts:       uint32(summary.MaxParallelAttempts),
	}, nil
}

func adaptiveRoutingMigrationPreviewMessage(
	preview *model.AdaptiveRoutingMigrationPreview,
) (*contractv1.AdaptiveRoutingMigrationPreview, error) {
	if preview == nil || preview.SourceModelVersion == 0 || preview.TargetModelVersion == 0 ||
		!contentSHA256Pattern.MatchString(preview.CurrentCanonicalPolicySHA256) ||
		!contentSHA256Pattern.MatchString(preview.TargetCanonicalPolicySHA256) {
		return nil, fmt.Errorf("preview identity or versions are invalid")
	}
	state := contractv1.AdaptiveRoutingMigrationState_ADAPTIVE_ROUTING_MIGRATION_STATE_UNSPECIFIED
	switch preview.State {
	case model.AdaptiveRoutingMigrationNotRequired:
		if preview.TargetBuiltIn != nil || preview.SelectedProxyPath != nil ||
			preview.TargetModelVersion != preview.SourceModelVersion {
			return nil, fmt.Errorf("not-required preview shape is invalid")
		}
		state = contractv1.AdaptiveRoutingMigrationState_ADAPTIVE_ROUTING_MIGRATION_STATE_NOT_REQUIRED
	case model.AdaptiveRoutingMigrationPreviewRequired:
		if preview.TargetBuiltIn == nil || preview.TargetModelVersion <= preview.SourceModelVersion {
			return nil, fmt.Errorf("preview-required target is invalid")
		}
		state = contractv1.AdaptiveRoutingMigrationState_ADAPTIVE_ROUTING_MIGRATION_STATE_PREVIEW_REQUIRED
	case model.AdaptiveRoutingMigrationApplied:
		if preview.TargetBuiltIn != nil || preview.SelectedProxyPath != nil ||
			preview.TargetModelVersion != preview.SourceModelVersion {
			return nil, fmt.Errorf("applied preview shape is invalid")
		}
		state = contractv1.AdaptiveRoutingMigrationState_ADAPTIVE_ROUTING_MIGRATION_STATE_APPLIED
	default:
		return nil, fmt.Errorf("preview state is invalid")
	}
	behaviorEquivalent := preview.BehaviorEquivalent
	mapped := &contractv1.AdaptiveRoutingMigrationPreview{
		State:                        state,
		SourceModelVersion:           preview.SourceModelVersion,
		TargetModelVersion:           preview.TargetModelVersion,
		CurrentCanonicalPolicySha256: preview.CurrentCanonicalPolicySHA256,
		TargetCanonicalPolicySha256:  preview.TargetCanonicalPolicySHA256,
		BehaviorEquivalent:           &behaviorEquivalent,
	}
	if preview.TargetBuiltIn != nil {
		var err error
		mapped.TargetBuiltIn, err = builtInPolicyRefMessage(*preview.TargetBuiltIn)
		if err != nil {
			return nil, err
		}
		if mapped.TargetBuiltIn.Version != preview.TargetModelVersion {
			return nil, fmt.Errorf("preview target ref version differs")
		}
	}
	if preview.SelectedProxyPath != nil {
		selected, mapErr := runtimePathMessage(*preview.SelectedProxyPath)
		if mapErr != nil {
			return nil, fmt.Errorf("preview selected proxy path: %w", mapErr)
		}
		mapped.SelectedProxyPath = selected
		if mapped.SelectedProxyPath.GetType() == contractv1.PathType_PATH_TYPE_DIRECT {
			return nil, fmt.Errorf("preview selected proxy path is direct")
		}
	}
	return mapped, nil
}

func adaptiveRoutingEnforcementValue(
	value string,
) (contractv1.AdaptiveRoutingEnforcementMode, error) {
	switch value {
	case "observe":
		return contractv1.AdaptiveRoutingEnforcementMode_ADAPTIVE_ROUTING_ENFORCEMENT_MODE_OBSERVE, nil
	case "enforce":
		return contractv1.AdaptiveRoutingEnforcementMode_ADAPTIVE_ROUTING_ENFORCEMENT_MODE_ENFORCE, nil
	default:
		return contractv1.AdaptiveRoutingEnforcementMode_ADAPTIVE_ROUTING_ENFORCEMENT_MODE_UNSPECIFIED,
			fmt.Errorf("adaptive routing enforcement mode is invalid")
	}
}

func runtimePolicyMessage(policy model.RuntimePolicy, profileID string) (*contractv1.RuntimePolicy, error) {
	if policy.ProfileID != profileID {
		return nil, fmt.Errorf("runtime policy profile_id does not match runtime config")
	}
	strategy, err := runtimeStrategyValue(policy.Strategy)
	if err != nil {
		return nil, err
	}
	logLevel, err := runtimeLogLevelValue(policy.LogLevel)
	if err != nil {
		return nil, err
	}
	if policy.CacheTTLSeconds <= 0 || policy.SuspectThreshold <= 0 || policy.ProbeTimeoutMS <= 0 ||
		policy.BandwidthBytes <= 0 || uint64(policy.SuspectThreshold) > math.MaxUint32 ||
		uint64(policy.ProbeTimeoutMS) > math.MaxUint32 {
		return nil, fmt.Errorf("runtime policy numeric bounds are invalid")
	}
	enabled := policy.Enabled
	message := &contractv1.RuntimePolicy{
		ProfileId:        profileID,
		Enabled:          &enabled,
		Strategy:         strategy,
		LogLevel:         logLevel,
		CacheTtlSeconds:  policy.CacheTTLSeconds,
		SuspectThreshold: uint32(policy.SuspectThreshold),
		ProbeTimeoutMs:   uint32(policy.ProbeTimeoutMS),
		ProbeExpected:    policy.ProbeExpected,
		BandwidthBytes:   policy.BandwidthBytes,
	}
	for index, path := range policy.CandidatePaths {
		mapped, mapErr := runtimePathMessage(path)
		if mapErr != nil {
			return nil, fmt.Errorf("runtime policy candidate_paths[%d]: %w", index, mapErr)
		}
		message.CandidatePaths = append(message.CandidatePaths, mapped)
	}
	if len(message.CandidatePaths) == 0 {
		return nil, fmt.Errorf("runtime policy has no candidate paths")
	}
	return message, nil
}

func runtimeRuleMessage(rule model.RuleOverlay, profileID string) (*contractv1.RuleOverlay, error) {
	if strings.TrimSpace(rule.ID) == "" || rule.ProfileID != profileID {
		return nil, fmt.Errorf("rule identity is invalid")
	}
	if _, err := runtimeMatchKindValue(rule.Kind); err != nil {
		return nil, err
	}
	strategy, err := runtimeStrategyValue(rule.Strategy)
	if err != nil {
		return nil, err
	}
	if rule.CacheTTLSeconds <= 0 || rule.CreatedAt < 0 || rule.UpdatedAt < 0 {
		return nil, fmt.Errorf("rule numeric bounds are invalid")
	}
	message := &contractv1.RuleOverlay{
		Id:                 rule.ID,
		ProfileId:          profileID,
		Name:               rule.Name,
		Enabled:            rule.Enabled,
		Kind:               rule.Kind,
		Value:              rule.Value,
		Strategy:           strategy,
		CacheTtlSeconds:    rule.CacheTTLSeconds,
		CreatedUnixSeconds: rule.CreatedAt,
		UpdatedUnixSeconds: rule.UpdatedAt,
	}
	for index, path := range rule.CandidatePaths {
		mapped, mapErr := runtimePathMessage(path)
		if mapErr != nil {
			return nil, fmt.Errorf("candidate_paths[%d]: %w", index, mapErr)
		}
		message.CandidatePaths = append(message.CandidatePaths, mapped)
	}
	if rule.FixedPath != nil {
		message.FixedPath, err = runtimePathMessage(*rule.FixedPath)
		if err != nil {
			return nil, fmt.Errorf("fixed_path: %w", err)
		}
	}
	if len(message.CandidatePaths) == 0 && message.FixedPath == nil {
		return nil, fmt.Errorf("rule has no path selection")
	}
	return message, nil
}

func decisionCacheMessage(cache model.DecisionCache, profileID string) (*contractv1.DecisionCache, error) {
	if strings.TrimSpace(cache.ID) == "" || cache.ProfileID != profileID {
		return nil, fmt.Errorf("decision cache identity is invalid")
	}
	if _, err := runtimeMatchKindValue(cache.MatchKind); err != nil {
		return nil, err
	}
	strategy, err := runtimeStrategyValue(cache.Strategy)
	if err != nil {
		return nil, err
	}
	path, err := runtimePathMessage(cache.SelectedPath)
	if err != nil {
		return nil, err
	}
	if cache.Confidence < 0 || cache.Confidence > 1 || cache.SuccessRate < 0 || cache.SuccessRate > 1 ||
		cache.LatencyMS < 0 || cache.ThroughputBPS < 0 || cache.SampleCount < 0 ||
		uint64(cache.SampleCount) > math.MaxUint32 ||
		cache.LastSampleAt < 0 || cache.CreatedAt < 0 || cache.UpdatedAt < 0 || cache.ExpiresAt < 0 {
		return nil, fmt.Errorf("decision cache numeric bounds are invalid")
	}
	return &contractv1.DecisionCache{
		Id:                    cache.ID,
		ProfileId:             profileID,
		MatchKind:             cache.MatchKind,
		MatchValue:            cache.MatchValue,
		SelectedPath:          path,
		Strategy:              strategy,
		Reason:                cache.Reason,
		Confidence:            cache.Confidence,
		LatencyMs:             cache.LatencyMS,
		ThroughputBps:         cache.ThroughputBPS,
		SuccessRate:           cache.SuccessRate,
		Source:                cache.Source,
		SampleCount:           uint32(cache.SampleCount),
		LastSampleUnixSeconds: cache.LastSampleAt,
		CreatedUnixSeconds:    cache.CreatedAt,
		UpdatedUnixSeconds:    cache.UpdatedAt,
		ExpiresUnixSeconds:    cache.ExpiresAt,
	}, nil
}

func runtimeObservationMessage(observation model.RuntimeObservation, profileID string) (*contractv1.RuntimeObservation, error) {
	if err := model.ValidateRuntimeTransfer(observation); err != nil {
		return nil, err
	}
	if strings.TrimSpace(observation.ID) == "" || observation.ProfileID != profileID {
		return nil, fmt.Errorf("runtime observation identity is invalid")
	}
	if observation.UploadBytes < 0 || observation.DownloadBytes < 0 || observation.CreatedAt < 0 ||
		observation.ObservedAt < 0 || observation.ClosedAt < 0 {
		return nil, fmt.Errorf("runtime observation numeric bounds are invalid")
	}
	provenance, err := runtimeEvidenceProvenanceMessage(observation.Provenance)
	if err != nil {
		return nil, fmt.Errorf("runtime observation provenance: %w", err)
	}
	var routeSource contractv1.RuntimeRouteSource
	switch observation.RouteSource {
	case model.RuntimeRouteSourceYAML:
		routeSource = contractv1.RuntimeRouteSource_RUNTIME_ROUTE_SOURCE_YAML
	case model.RuntimeRouteSourceNetPilot:
		routeSource = contractv1.RuntimeRouteSource_RUNTIME_ROUTE_SOURCE_NETPILOT
	}
	var decision *contractv1.RuntimeRouteDecision
	if routeSource != contractv1.RuntimeRouteSource_RUNTIME_ROUTE_SOURCE_UNSPECIFIED && observation.RouteOriginalAdapter != "" {
		decision = &contractv1.RuntimeRouteDecision{
			OriginalAdapter: observation.RouteOriginalAdapter,
			OriginalLeaf:    observation.RouteOriginalLeaf,
			GrantSha256:     observation.RouteGrantSHA256,
			SelectionBasis:  contractv1.RuntimeRouteSelectionBasis(contractv1.RuntimeRouteSelectionBasis_value["RUNTIME_ROUTE_SELECTION_BASIS_"+strings.ToUpper(observation.RouteSelectionBasis)]),
			CandidateCount:  observation.RouteCandidateCount, DirectCandidate: observation.RouteDirectCandidate,
			DirectRaced: observation.RouteDirectRaced, ServerHelloUs: observation.RouteServerHelloUS,
			DirectMissingIpVersion: observation.RouteDirectMissingIPVersion,
			TlsRaceSkip:            contractv1.RuntimeTLSRaceSkip(contractv1.RuntimeTLSRaceSkip_value["RUNTIME_TLS_RACE_SKIP_"+strings.ToUpper(observation.RouteTLSRaceSkip)]),
			SelectionDetail:        contractv1.RuntimeSelectionDetail(contractv1.RuntimeSelectionDetail_value["RUNTIME_SELECTION_DETAIL_"+strings.ToUpper(observation.RouteSelectionDetail)]),
			PriorDeliveryGapMs:     observation.RoutePriorDeliveryGapMS,
		}
		switch observation.RouteChangeReason {
		case model.RuntimeRouteFallback:
			decision.Reason = contractv1.RuntimeRouteChangeReason_RUNTIME_ROUTE_CHANGE_REASON_FALLBACK
		case model.RuntimeRouteTransferComparison:
			decision.Reason = contractv1.RuntimeRouteChangeReason_RUNTIME_ROUTE_CHANGE_REASON_TRANSFER_COMPARISON
		case model.RuntimeRouteTrial:
			decision.Reason = contractv1.RuntimeRouteChangeReason_RUNTIME_ROUTE_CHANGE_REASON_TRIAL
		}
	}
	return &contractv1.RuntimeObservation{
		Id:                  observation.ID,
		ProfileId:           profileID,
		State:               observation.State,
		Network:             observation.Network,
		Host:                observation.Host,
		Destination:         observation.Destination,
		Rule:                observation.Rule,
		Outbound:            observation.Outbound,
		OutboundType:        observation.OutboundType,
		Chain:               append([]string(nil), observation.Chain...),
		UploadBytes:         observation.UploadBytes,
		DownloadBytes:       observation.DownloadBytes,
		CreatedUnixSeconds:  observation.CreatedAt,
		ObservedUnixSeconds: observation.ObservedAt,
		ClosedUnixSeconds:   observation.ClosedAt,
		Suspect:             observation.Suspect,
		Reason:              observation.Reason,
		Provenance:          provenance,
		Transfer:            runtimeTransferMessage(observation.Transfer),
		RouteSource:         routeSource,
		RouteDecision:       decision,
	}, nil
}

func metricSampleMessage(sample model.MetricSample, profileID string) (*contractv1.MetricSample, error) {
	if sample.ProfileID != profileID {
		return nil, fmt.Errorf("metric sample profile_id does not match runtime config")
	}
	if _, err := runtimeMatchKindValue(sample.MatchKind); err != nil {
		return nil, err
	}
	path, err := runtimePathMessage(sample.Path)
	if err != nil {
		return nil, err
	}
	if sample.LatencyMS < 0 || sample.ThroughputBPS < 0 || sample.TransferBytes < 0 || sample.RecordedAt < 0 {
		return nil, fmt.Errorf("metric sample numeric bounds are invalid")
	}
	provenance, err := runtimeEvidenceProvenanceMessage(sample.Provenance)
	if err != nil {
		return nil, fmt.Errorf("metric sample provenance: %w", err)
	}
	attemptSource, err := flowAttemptSourceValue(sample.AttemptSource)
	if err != nil {
		return nil, err
	}
	return &contractv1.MetricSample{
		AttemptSource:       attemptSource,
		Id:                  sample.ID,
		ProfileId:           profileID,
		MatchKind:           sample.MatchKind,
		MatchValue:          sample.MatchValue,
		Path:                path,
		NetworkContextId:    sample.NetworkContextID,
		RoutePlanGeneration: sample.RoutePlanGeneration,
		Success:             sample.Success,
		LatencyMs:           sample.LatencyMS,
		ThroughputBps:       sample.ThroughputBPS,
		TransferBytes:       sample.TransferBytes,
		FailureReason:       sample.FailureReason,
		RecordedUnixSeconds: sample.RecordedAt,
		Provenance:          provenance,
	}, nil
}

func flowAttemptSourceValue(value string) (contractv1.FlowAttemptSource, error) {
	switch value {
	case "":
		return contractv1.FlowAttemptSource_FLOW_ATTEMPT_SOURCE_UNSPECIFIED, nil
	case "passive":
		return contractv1.FlowAttemptSource_FLOW_ATTEMPT_SOURCE_PASSIVE, nil
	case "warm_probe":
		return contractv1.FlowAttemptSource_FLOW_ATTEMPT_SOURCE_WARM_PROBE, nil
	case "reactive_probe":
		return contractv1.FlowAttemptSource_FLOW_ATTEMPT_SOURCE_REACTIVE_PROBE, nil
	case "half_open":
		return contractv1.FlowAttemptSource_FLOW_ATTEMPT_SOURCE_HALF_OPEN, nil
	default:
		return contractv1.FlowAttemptSource_FLOW_ATTEMPT_SOURCE_UNSPECIFIED,
			fmt.Errorf("metric sample attempt source %q is unsupported", value)
	}
}

func runtimeEvidenceProvenanceMessage(
	provenance *model.RuntimeEvidenceProvenance,
) (*contractv1.RuntimeEvidenceProvenance, error) {
	if provenance == nil {
		return nil, fmt.Errorf("runtime evidence provenance is missing")
	}
	owner, err := runtimeEvidenceOwnerMessage(model.RuntimeEvidenceOwner{
		ProfileID:      provenance.ProfileID,
		TunnelSession:  provenance.TunnelSession,
		TunnelArtifact: provenance.TunnelArtifact,
	})
	if err != nil {
		return nil, err
	}
	producerKind, producerPrefix, ok := runtimeEvidenceProducerKindValue(provenance.Producer.Kind)
	producerMatch := runtimeEvidenceProducerPattern.FindStringSubmatch(provenance.Producer.OpaqueID)
	if !ok || producerMatch == nil || strings.Trim(producerMatch[2], "0") == "" ||
		producerMatch[1] != producerPrefix || provenance.Producer.Generation == 0 {
		return nil, fmt.Errorf("runtime evidence producer is invalid")
	}
	return &contractv1.RuntimeEvidenceProvenance{
		ProfileId:      owner.GetProfileId(),
		TunnelSession:  owner.GetTunnelSession(),
		TunnelArtifact: owner.GetTunnelArtifact(),
		Producer: &contractv1.RuntimeEvidenceProducerRef{
			OpaqueId:   provenance.Producer.OpaqueID,
			Generation: provenance.Producer.Generation,
			Kind:       producerKind,
		},
	}, nil
}

// Legacy starts do not supply a policy fingerprint. Never derive one from the
// current configuration when acknowledging evidence from an earlier session.
func validEvidencePolicy(hash string) bool {
	return hash == "" || contentSHA256Pattern.MatchString(hash)
}

func runtimeEvidenceOwnerMessage(
	owner model.RuntimeEvidenceOwner,
) (*contractv1.RuntimeEvidenceOwner, error) {
	if strings.TrimSpace(owner.ProfileID) == "" ||
		strings.TrimSpace(owner.ProfileID) != owner.ProfileID ||
		len(owner.ProfileID) > 256 {
		return nil, fmt.Errorf("runtime evidence owner profile is invalid")
	}
	session := owner.TunnelSession
	if !runtimeEvidenceSessionPattern.MatchString(session.OpaqueID) ||
		strings.Trim(session.OpaqueID, "0") == "" ||
		session.Generation == 0 ||
		session.Revision == 0 ||
		session.UpdatedUnixMS <= 0 {
		return nil, fmt.Errorf("runtime evidence tunnel session is invalid")
	}
	artifact := owner.TunnelArtifact
	if !runtimeEvidenceSHA256Pattern.MatchString(artifact.ConfigSHA256) || !validEvidencePolicy(artifact.RoutingPolicySHA256) {
		return nil, fmt.Errorf("runtime evidence tunnel artifact hash is invalid")
	}
	sourceStateVersion, err := stateVersionMessage(
		artifact.SourceStateVersion,
	)
	if err != nil {
		return nil, fmt.Errorf("runtime evidence source state version: %w", err)
	}
	smartRouting := artifact.SmartRouting
	return &contractv1.RuntimeEvidenceOwner{
		ProfileId: owner.ProfileID,
		TunnelSession: &contractv1.TunnelSessionCursor{
			Ref: &contractv1.TunnelSessionRef{
				OpaqueId:   session.OpaqueID,
				Generation: session.Generation,
			},
			Revision:      session.Revision,
			UpdatedUnixMs: session.UpdatedUnixMS,
		},
		TunnelArtifact: &contractv1.TunnelArtifactIdentity{
			ConfigSha256:        artifact.ConfigSHA256,
			SourceStateVersion:  sourceStateVersion,
			SmartRouting:        &smartRouting,
			RoutingPolicySha256: artifact.RoutingPolicySHA256,
		},
	}, nil
}

func runtimeEvidenceProducerKindValue(
	kind model.RuntimeEvidenceProducerKind,
) (contractv1.RuntimeEvidenceProducerKind, string, bool) {
	switch kind {
	case model.RuntimeEvidenceProducerConnectionMonitor:
		return contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR, "rm1", true
	case model.RuntimeEvidenceProducerAutomaticProbe:
		return contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE, "ap1", true
	case model.RuntimeEvidenceProducerManualProbe:
		return contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE, "mp1", true
	case model.RuntimeEvidenceProducerStartupSelfTest:
		return contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST, "sp1", true
	default:
		return contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_UNSPECIFIED, "", false
	}
}

func runtimeChangeMessage(change model.RuntimeChange, profileID string) (*contractv1.RuntimeChange, error) {
	if strings.TrimSpace(change.ID) == "" || change.ProfileID != profileID || change.CreatedAt < 0 {
		return nil, fmt.Errorf("runtime change identity is invalid")
	}
	message := &contractv1.RuntimeChange{
		Id:                 change.ID,
		ProfileId:          profileID,
		Kind:               change.Kind,
		Action:             change.Action,
		TargetId:           change.TargetID,
		MatchKind:          change.MatchKind,
		MatchValue:         change.MatchValue,
		SelectedPath:       change.SelectedPath,
		Summary:            change.Summary,
		RollbackAction:     change.RollbackAction,
		CreatedUnixSeconds: change.CreatedAt,
	}
	var err error
	if change.PreviousRuntimePolicy != nil {
		message.PreviousRuntimePolicy, err = runtimePolicyMessage(*change.PreviousRuntimePolicy, profileID)
		if err != nil {
			return nil, fmt.Errorf("previous_runtime_policy: %w", err)
		}
	}
	if change.PreviousRuleOverlay != nil {
		message.PreviousRuleOverlay, err = runtimeRuleMessage(*change.PreviousRuleOverlay, profileID)
		if err != nil {
			return nil, fmt.Errorf("previous_rule_overlay: %w", err)
		}
	}
	if change.PreviousDecisionCache != nil {
		message.PreviousDecisionCache, err = decisionCacheMessage(*change.PreviousDecisionCache, profileID)
		if err != nil {
			return nil, fmt.Errorf("previous_decision_cache: %w", err)
		}
	}
	for index, sample := range change.PreviousMetricSamples {
		mapped, mapErr := metricSampleMessage(sample, profileID)
		if mapErr != nil {
			return nil, fmt.Errorf("previous_metric_samples[%d]: %w", index, mapErr)
		}
		message.PreviousMetricSamples = append(message.PreviousMetricSamples, mapped)
	}
	return message, nil
}

func runtimePathMessage(path model.PathRef) (*contractv1.PathRef, error) {
	switch strings.ToLower(strings.TrimSpace(path.Type)) {
	case "direct":
		if strings.TrimSpace(path.Name) != "" {
			return nil, fmt.Errorf("direct path has a name")
		}
		return &contractv1.PathRef{Type: contractv1.PathType_PATH_TYPE_DIRECT}, nil
	case "proxy_group":
		if strings.TrimSpace(path.Name) == "" || strings.TrimSpace(path.Name) != path.Name {
			return nil, fmt.Errorf("proxy group path name is invalid")
		}
		return &contractv1.PathRef{Type: contractv1.PathType_PATH_TYPE_PROXY_GROUP, Name: path.Name}, nil
	case "node":
		if strings.TrimSpace(path.Name) == "" || strings.TrimSpace(path.Name) != path.Name {
			return nil, fmt.Errorf("node path name is invalid")
		}
		return &contractv1.PathRef{Type: contractv1.PathType_PATH_TYPE_NODE, Name: path.Name}, nil
	default:
		return nil, fmt.Errorf("path type %q is unsupported", path.Type)
	}
}

func runtimeStrategyValue(strategy string) (contractv1.RuntimeStrategy, error) {
	switch strings.ToLower(strings.TrimSpace(strategy)) {
	case "balanced":
		return contractv1.RuntimeStrategy_RUNTIME_STRATEGY_BALANCED, nil
	case "manual_order":
		return contractv1.RuntimeStrategy_RUNTIME_STRATEGY_MANUAL_ORDER, nil
	case "latency_first":
		return contractv1.RuntimeStrategy_RUNTIME_STRATEGY_LATENCY_FIRST, nil
	case "bandwidth_first":
		return contractv1.RuntimeStrategy_RUNTIME_STRATEGY_BANDWIDTH_FIRST, nil
	case "sticky":
		return contractv1.RuntimeStrategy_RUNTIME_STRATEGY_STICKY, nil
	default:
		return contractv1.RuntimeStrategy_RUNTIME_STRATEGY_UNSPECIFIED, fmt.Errorf("runtime strategy %q is unsupported", strategy)
	}
}

func runtimeLogLevelValue(level string) (contractv1.RuntimeLogLevel, error) {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "error":
		return contractv1.RuntimeLogLevel_RUNTIME_LOG_LEVEL_ERROR, nil
	case "info":
		return contractv1.RuntimeLogLevel_RUNTIME_LOG_LEVEL_INFO, nil
	case "debug":
		return contractv1.RuntimeLogLevel_RUNTIME_LOG_LEVEL_DEBUG, nil
	default:
		return contractv1.RuntimeLogLevel_RUNTIME_LOG_LEVEL_UNSPECIFIED, fmt.Errorf("runtime log level %q is unsupported", level)
	}
}

func runtimeMatchKindValue(kind string) (contractv1.RuntimeMatchKind, error) {
	switch strings.ToUpper(strings.TrimSpace(kind)) {
	case "MATCH":
		return contractv1.RuntimeMatchKind_RUNTIME_MATCH_KIND_MATCH, nil
	case "DOMAIN":
		return contractv1.RuntimeMatchKind_RUNTIME_MATCH_KIND_DOMAIN, nil
	case "DOMAIN-SUFFIX":
		return contractv1.RuntimeMatchKind_RUNTIME_MATCH_KIND_DOMAIN_SUFFIX, nil
	case "DOMAIN-KEYWORD":
		return contractv1.RuntimeMatchKind_RUNTIME_MATCH_KIND_DOMAIN_KEYWORD, nil
	case "IP-CIDR":
		return contractv1.RuntimeMatchKind_RUNTIME_MATCH_KIND_IP_CIDR, nil
	case "IP-CIDR6":
		return contractv1.RuntimeMatchKind_RUNTIME_MATCH_KIND_IP_CIDR6, nil
	default:
		return contractv1.RuntimeMatchKind_RUNTIME_MATCH_KIND_UNSPECIFIED, fmt.Errorf("runtime match kind %q is unsupported", kind)
	}
}

func nonnegativeUint32(value int, field string) (uint32, error) {
	if value < 0 || uint64(value) > math.MaxUint32 {
		return 0, fmt.Errorf("%s is outside uint32", field)
	}
	return uint32(value), nil
}

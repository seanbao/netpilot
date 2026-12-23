package controlv1

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

const (
	maxRuntimeEvidenceBatch = 256
)

var (
	runtimeEvidenceIDPattern       = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
	runtimeEvidenceSessionPattern  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	runtimeEvidenceSHA256Pattern   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	runtimeEvidenceProducerPattern = regexp.MustCompile(`^(rm1|ap1|mp1|sp1):([0-9a-f]{32})$`)
)

func (e *Executor) executeReportMetricSamples(
	ctx context.Context,
	request *contractv1.ReportMetricSamplesRequest,
) (*contractv1.ExecuteResponse, error) {
	profileID, batchID, observationLimit, metricLimit, err := runtimeEvidenceRequestMetadata(
		request.GetProfileId(),
		request.GetEvidenceBatchId(),
		request.GetObservationLimit(),
		request.GetMetricSampleLimit(),
		"report_metric_samples",
	)
	if err != nil {
		return nil, err
	}
	if len(request.GetSamples()) > maxRuntimeEvidenceBatch {
		return nil, invalidRuntimeHostArgument("metric sample batch exceeds the supported maximum", "report_metric_samples.samples")
	}
	provenance, err := modelRuntimeEvidenceProvenance(
		request.GetProvenance(),
		profileID,
		"report_metric_samples.provenance",
		model.RuntimeEvidenceProducerConnectionMonitor,
		model.RuntimeEvidenceProducerAutomaticProbe,
		model.RuntimeEvidenceProducerManualProbe,
	)
	if err != nil {
		return nil, err
	}
	samples := make([]model.MetricSample, 0, len(request.GetSamples()))
	for index, sample := range request.GetSamples() {
		if sample != nil && sample.GetProvenance() != nil {
			return nil, invalidRuntimeHostArgument(
				"metric sample must omit item provenance",
				fmt.Sprintf("report_metric_samples.samples[%d].provenance", index),
			)
		}
		samples = append(samples, modelMetricSample(sample))
	}
	result, err := e.Service.ReportMetricSamplesWithEvidence(ctx, model.ReportMetricSampleRequest{
		EvidenceBatchID:  batchID,
		ProfileID:        profileID,
		Provenance:       provenance,
		Samples:          samples,
		MaxObservations:  observationLimit,
		MaxMetricSamples: metricLimit,
	})
	if err != nil {
		return nil, runtimeEvidenceExecutionError(err, "report_metric_samples.profile_id")
	}
	if result == nil || result.EvidenceBatchID != batchID ||
		!reflect.DeepEqual(result.Provenance, provenance) ||
		result.AcceptedCount < 0 || result.IgnoredCount < 0 || result.DuplicateCount < 0 ||
		result.AcceptedCount+result.IgnoredCount+result.DuplicateCount != len(samples) {
		return nil, fmt.Errorf("Core returned inconsistent metric evidence counts")
	}
	runtimeConfig, err := runtimeConfigResponse(result.RuntimeConfig)
	if err != nil {
		return nil, fmt.Errorf("map metric report runtime config: %w", err)
	}
	committedVersion, err := stateVersionMessage(result.CommittedStateVersion)
	if err != nil {
		return nil, fmt.Errorf("map metric report committed state version: %w", err)
	}
	response := &contractv1.ReportMetricSamplesResponse{
		EvidenceBatchId:        batchID,
		RuntimeConfig:          runtimeConfig,
		ExecutableRouteChanged: result.ExecutableRouteChanged,
		CommittedStateVersion:  committedVersion,
		AcceptedCount:          uint32(result.AcceptedCount),
		IgnoredCount:           uint32(result.IgnoredCount),
		DuplicateCount:         uint32(result.DuplicateCount),
	}
	response.Provenance, err = runtimeEvidenceProvenanceMessage(result.Provenance)
	if err != nil {
		return nil, fmt.Errorf("map metric report provenance: %w", err)
	}
	if result.CommittedUnixSeconds > 0 {
		response.CommittedUnixSeconds = &result.CommittedUnixSeconds
	}
	if result.NextDecisionExpiryUnixSeconds > 0 {
		response.NextDecisionExpiryUnixSeconds = &result.NextDecisionExpiryUnixSeconds
	}
	return &contractv1.ExecuteResponse{
		Result: &contractv1.ExecuteResponse_ReportMetricSamples{ReportMetricSamples: response},
	}, nil
}

func (e *Executor) executeReportRuntimeObservations(
	ctx context.Context,
	request *contractv1.ReportRuntimeObservationsRequest,
) (*contractv1.ExecuteResponse, error) {
	profileID, batchID, observationLimit, metricLimit, err := runtimeEvidenceRequestMetadata(
		request.GetProfileId(),
		request.GetEvidenceBatchId(),
		request.GetObservationLimit(),
		request.GetMetricSampleLimit(),
		"report_runtime_observations",
	)
	if err != nil {
		return nil, err
	}
	if len(request.GetObservations()) > maxRuntimeEvidenceBatch {
		return nil, invalidRuntimeHostArgument("runtime observation batch exceeds the supported maximum", "report_runtime_observations.observations")
	}
	provenance, err := modelRuntimeEvidenceProvenance(
		request.GetProvenance(),
		profileID,
		"report_runtime_observations.provenance",
		model.RuntimeEvidenceProducerConnectionMonitor,
	)
	if err != nil {
		return nil, err
	}
	observations := make([]model.RuntimeObservation, 0, len(request.GetObservations()))
	for index, observation := range request.GetObservations() {
		if observation != nil && observation.GetProvenance() != nil {
			return nil, invalidRuntimeHostArgument(
				"runtime observation must omit item provenance",
				fmt.Sprintf("report_runtime_observations.observations[%d].provenance", index),
			)
		}
		observations = append(observations, modelRuntimeObservation(observation))
	}
	result, err := e.Service.ReportRuntimeObservationsWithEvidence(ctx, model.ReportRuntimeObservationRequest{
		EvidenceBatchID:  batchID,
		ProfileID:        profileID,
		Provenance:       provenance,
		Observations:     observations,
		MaxObservations:  observationLimit,
		MaxMetricSamples: metricLimit,
		ReceiptOnly:      request.GetReceiptOnly(),
	})
	if err != nil {
		return nil, runtimeEvidenceExecutionError(err, "report_runtime_observations.profile_id")
	}
	if result == nil || result.EvidenceBatchID != batchID ||
		!reflect.DeepEqual(result.Provenance, provenance) ||
		result.AcceptedCount < 0 || result.IgnoredCount < 0 || result.DuplicateCount < 0 ||
		result.AcceptedCount+result.IgnoredCount+result.DuplicateCount != len(observations) {
		return nil, fmt.Errorf("Core returned inconsistent observation evidence counts")
	}
	response := &contractv1.ReportRuntimeObservationsResponse{
		EvidenceBatchId: batchID,
		AcceptedCount:   uint32(result.AcceptedCount),
		IgnoredCount:    uint32(result.IgnoredCount),
		DuplicateCount:  uint32(result.DuplicateCount),
	}
	if request.GetReceiptOnly() {
		if result.RuntimeConfig != nil || result.Receipt == nil || result.Receipt.ProfileID != profileID {
			return nil, fmt.Errorf("Core returned inconsistent observation receipt projection")
		}
		version, versionErr := stateVersionMessage(result.Receipt.CommittedStateVersion)
		if versionErr != nil {
			return nil, fmt.Errorf("map observation receipt committed version: %w", versionErr)
		}
		response.Receipt = &contractv1.RuntimeObservationReportReceipt{
			ProfileId: profileID, CommittedStateVersion: version,
		}
	} else {
		if result.Receipt != nil {
			return nil, fmt.Errorf("Core returned unexpected observation receipt projection")
		}
		response.RuntimeConfig, err = runtimeConfigResponse(result.RuntimeConfig)
		if err != nil {
			return nil, fmt.Errorf("map observation report runtime config: %w", err)
		}
	}
	response.Provenance, err = runtimeEvidenceProvenanceMessage(result.Provenance)
	if err != nil {
		return nil, fmt.Errorf("map observation report provenance: %w", err)
	}
	return &contractv1.ExecuteResponse{
		Result: &contractv1.ExecuteResponse_ReportRuntimeObservations{ReportRuntimeObservations: response},
	}, nil
}

func (e *Executor) executePlanRuntimePaths(
	ctx context.Context,
	request *contractv1.PlanRuntimePathsRequest,
	now time.Time,
) (*contractv1.ExecuteResponse, error) {
	host := request.GetHost()
	// An empty host is a policy-only plan. Companion hosts are restricted to
	// that form and one bounded event drain with an exact version.
	validHost := func(value string) bool {
		return strings.TrimSpace(value) == value && len(value) <= 2048 && !strings.ContainsAny(value, "\x00\r\n\t")
	}
	if !validHost(host) {
		return nil, invalidRuntimeHostArgument("runtime path host is invalid", "plan_runtime_paths.host")
	}
	extra := request.GetAdditionalHosts()
	if len(extra) > 0 {
		if len(extra) > appservice.MaxRuntimePlanAdditionalHosts || host != "" || request.GetContext() == nil {
			return nil, invalidRuntimeHostArgument("runtime planning batch requires one bounded policy read", "plan_runtime_paths.additional_hosts")
		}
		seen := make(map[string]bool, len(extra))
		for _, name := range extra {
			if name == "" || !validHost(name) || seen[name] {
				return nil, invalidRuntimeHostArgument("invalid or repeated runtime path host", "plan_runtime_paths.additional_hosts")
			}
			seen[name] = true
		}
	}
	if request.GetSnapshot() != nil {
		return nil, invalidRuntimeHostArgument(
			"runtime path planning snapshot is retired; use authoritative context",
			"plan_runtime_paths.snapshot",
		)
	}
	var config *model.RuntimeConfig
	var networkContext *model.RuntimeNetworkContextObservation
	if planningContext := request.GetContext(); planningContext != nil {
		var authorityErr error
		config, networkContext, authorityErr = e.runtimePlanningAuthority(
			ctx, planningContext, "plan_runtime_paths",
		)
		if authorityErr != nil {
			return nil, authorityErr
		}
	}
	plan, err := appservice.PlanRuntimePath(model.RuntimePathPlanRequest{
		RuntimeConfig:  config,
		Host:           host,
		NetworkContext: networkContext,
		NowUnixMS:      now.UnixMilli(),
	}, extra...)
	if err != nil {
		return nil, err
	}
	response, err := runtimePlanResponse(config, plan)
	if err != nil {
		return nil, err
	}
	if len(plan.Additional) != len(extra) {
		return nil, fmt.Errorf("runtime plan batch is incomplete")
	}
	for i, item := range plan.Additional {
		mapped, err := runtimePlanResponse(config, item)
		if err != nil {
			return nil, err
		}
		response.AdditionalPlans = append(response.AdditionalPlans, &contractv1.RuntimeHostPlan{Host: extra[i], Plan: mapped})
	}
	return &contractv1.ExecuteResponse{
		Result: &contractv1.ExecuteResponse_PlanRuntimePaths{PlanRuntimePaths: response},
	}, nil
}

func runtimePlanResponse(config *model.RuntimeConfig, plan appservice.RuntimePathPlanResult) (*contractv1.PlanRuntimePathsResponse, error) {
	var err error
	if config != nil && (plan.RoutePlan == nil || len(plan.RoutePlan.OrderedCandidates) == 0) {
		return nil, fmt.Errorf("Core runtime planner returned no RoutePlan candidates")
	}
	response := &contractv1.PlanRuntimePathsResponse{
		MatchKey: &contractv1.RuntimePathMatchKey{
			Value: plan.MatchKey.Value,
		},
		ProbePolicy: &contractv1.RuntimeProbePolicySnapshot{
			Enabled:          plan.ProbePolicy.Enabled,
			SuspectThreshold: uint32(plan.ProbePolicy.SuspectThreshold),
			ProbeTimeoutMs:   uint32(plan.ProbePolicy.ProbeTimeoutMS),
			ProbeExpected:    plan.ProbePolicy.ProbeExpected,
		},
	}
	if config != nil {
		response.ProfileId = &config.ProfileID
		response.SourceStateVersion, err = stateVersionMessage(config.StateVersion)
		if err != nil {
			return nil, fmt.Errorf("map runtime planning state version: %w", err)
		}
	}
	response.Source, err = runtimePathPlanSourceValue(plan.Source)
	if err != nil {
		return nil, fmt.Errorf("map runtime plan source: %w", err)
	}
	response.MatchKey.Kind, err = runtimeMatchKindValue(plan.MatchKey.Kind)
	if err != nil {
		return nil, fmt.Errorf("map runtime plan match key: %w", err)
	}
	response.ProbePolicy.LogLevel, err = runtimeLogLevelValue(plan.ProbePolicy.LogLevel)
	if err != nil {
		return nil, fmt.Errorf("map runtime plan probe policy: %w", err)
	}
	if plan.RoutePlan == nil {
		return response, nil
	}
	routePlan := plan.RoutePlan
	response.HedgeDelayMs = routePlan.HedgeDelayMS
	response.ConfidenceBps = uint32(routePlan.ConfidenceBPS)
	response.ValidUntilUnixMs = routePlan.ValidUntilUnixMS
	response.RoutePlanGeneration = routePlan.Generation
	response.GraphGeneration = routePlan.GraphGeneration
	response.GraphSha256 = routePlan.GraphSHA256
	response.PolicySha256 = routePlan.PolicySHA256
	response.EligibleCandidateCount = uint32(routePlan.EligibleCandidateCount)
	response.NetworkContextId = routePlan.NetworkContextID
	response.ReasonCode, err = routePlanReasonValue(routePlan.ReasonCode)
	if err != nil {
		return nil, fmt.Errorf("map RoutePlan reason: %w", err)
	}
	for index, path := range routePlan.OrderedCandidates {
		mapped, mapErr := runtimePathMessage(model.PathRef{Type: string(path.Type), Name: path.Name})
		if mapErr != nil {
			return nil, fmt.Errorf("map runtime plan path %d: %w", index, mapErr)
		}
		response.Paths = append(response.Paths, mapped)
	}
	response.Primary, err = runtimePathMessage(model.PathRef{
		Type: string(routePlan.Primary.Type), Name: routePlan.Primary.Name,
	})
	if err != nil {
		return nil, fmt.Errorf("map RoutePlan primary: %w", err)
	}
	if routePlan.Secondary != nil {
		response.Secondary, err = runtimePathMessage(model.PathRef{
			Type: string(routePlan.Secondary.Type), Name: routePlan.Secondary.Name,
		})
		if err != nil {
			return nil, fmt.Errorf("map RoutePlan secondary: %w", err)
		}
	}
	return response, nil
}

func (e *Executor) executeBuildRoutePlanSnapshot(
	ctx context.Context,
	request *contractv1.BuildRoutePlanSnapshotRequest,
	now time.Time,
) (*contractv1.ExecuteResponse, error) {
	planningContext := request.GetContext()
	if planningContext == nil {
		return nil, invalidRuntimeHostArgument(
			"RoutePlanSnapshot context is required",
			"build_route_plan_snapshot.context",
		)
	}
	config, networkContext, err := e.runtimePlanningAuthority(
		ctx, planningContext, "build_route_plan_snapshot",
	)
	if err != nil {
		return nil, err
	}
	if !contentSHA256Pattern.MatchString(request.GetArtifactSha256()) || networkContext == nil {
		return nil, invalidRuntimeHostArgument("target plans require the applied artifact and current network", "build_route_plan_snapshot.artifact_sha256")
	}
	var result appservice.RuntimeRoutePlanSnapshotResult
	if e.RuntimeCatalogReader != nil {
		result, err = e.buildCatalogRouteSnapshot(ctx, config, networkContext, request.GetArtifactSha256(), now)
	} else {
		result, err = e.Service.BuildTargetAwareRuntimeRoutePlanSnapshot(ctx, appservice.RuntimeTargetPlanRequest{
			ProfileID: config.ProfileID, ExpectedStateVersion: config.StateVersion,
			NetworkContext: networkContext, ArtifactSHA256: request.GetArtifactSha256(), NowUnixMS: now.UnixMilli(),
		})
	}
	if err != nil {
		return nil, runtimeTargetExecutionError(routePlanSnapshotBuildError(err), "build_route_plan_snapshot")
	}
	snapshot := result.Snapshot
	validSourceVersion := result.SourceStateVersion.Lineage == config.StateVersion.Lineage &&
		result.SourceStateVersion.Generation >= config.StateVersion.Generation &&
		result.SourceStateVersion.Generation-config.StateVersion.Generation <= 2
	if result.ProfileID != config.ProfileID || !validSourceVersion ||
		len(result.CanonicalPayload) == 0 || len(result.CanonicalPayload) > routing.MaxRoutePlanSnapshotBytes ||
		snapshot.Generation != result.SourceStateVersion.Generation ||
		!contentSHA256Pattern.MatchString(snapshot.ContentSHA256) ||
		!contentSHA256Pattern.MatchString(snapshot.GraphSHA256) ||
		!contentSHA256Pattern.MatchString(snapshot.PolicySHA256) ||
		snapshot.NetworkContextID == "" || snapshot.SchemaVersion != routing.RoutePlanSnapshotSchemaVersion ||
		routing.RoutePlanSnapshotPlanCount(snapshot) > routing.MaxRoutePlanSnapshotPlans ||
		snapshot.SourcePlanCount < uint32(routing.RoutePlanSnapshotPlanCount(snapshot)) {
		return nil, fmt.Errorf("Core returned an invalid RoutePlanSnapshot projection")
	}
	if result.SourceStateVersion != config.StateVersion &&
		(snapshot.LearningScope == nil || snapshot.LearningScope.Scope.ConfigurationRevision != config.ConfigurationRevision) {
		return nil, fmt.Errorf("Core RoutePlanSnapshot advanced unrelated configuration")
	}
	parsed, err := routing.ParseCanonicalRoutePlanSnapshot(result.CanonicalPayload)
	if err != nil || !reflect.DeepEqual(parsed, snapshot) {
		return nil, fmt.Errorf("Core returned non-canonical RoutePlanSnapshot bytes")
	}
	stateVersion, err := stateVersionMessage(result.SourceStateVersion)
	if err != nil {
		return nil, fmt.Errorf("map RoutePlanSnapshot source version: %w", err)
	}
	response := &contractv1.BuildRoutePlanSnapshotResponse{
		ProfileId:                result.ProfileID,
		SourceStateVersion:       stateVersion,
		CanonicalSnapshotJson:    append([]byte(nil), result.CanonicalPayload...),
		Generation:               snapshot.Generation,
		ContentSha256:            snapshot.ContentSHA256,
		GraphSha256:              snapshot.GraphSHA256,
		PolicySha256:             snapshot.PolicySHA256,
		NetworkContextId:         snapshot.NetworkContextID,
		PlanCount:                uint32(routing.RoutePlanSnapshotPlanCount(snapshot)),
		SourcePlanCount:          snapshot.SourcePlanCount,
		DroppedPlanCount:         snapshot.DroppedPlanCount,
		SchemaVersion:            snapshot.SchemaVersion,
		GraphGeneration:          snapshot.GraphGeneration,
		AndroidNetworkGeneration: snapshot.AndroidNetworkGeneration,
		NetworkGeneration:        snapshot.NetworkGeneration,
		ConfigurationRevision:    config.ConfigurationRevision,
	}
	if e.RuntimeCatalogReader != nil && e.RefreshScopedEnhancements != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if networkContext == nil || snapshot.CatalogExecution == nil {
			return nil, runtimeTargetExecutionError(appservice.ErrRuntimeCatalogSource, "build_route_plan_snapshot")
		}
		// Project only the exact, already validated Core/native source facts.
		// The mobile composition root receives no model-layer dependencies and
		// this value is not a lease or a caller-selectable execution capability.
		observation := *networkContext
		collectionRequest := appservice.RuntimeEnhancementExecutionCollectionRequest{
			ProfileID: config.ProfileID, ExpectedStateVersion: result.SourceStateVersion,
			ExpectedConfigurationRevision: config.ConfigurationRevision,
			CatalogIdentitySHA256:         snapshot.CatalogExecution.CatalogIdentitySHA256,
			NetworkContext:                &observation,
		}
		if err := e.RefreshScopedEnhancements(appservice.RuntimeEnhancementSnapshotHookContext(ctx), e.Service, collectionRequest, result); err != nil {
			if errors.Is(err, appservice.ErrRuntimeEnhancementCollectionStateAdvanced) {
				// Replaying the identical request cannot satisfy this CAS.
				return nil, executionError{
					code:    contractv1.ErrorCode_ERROR_CODE_CONFLICT,
					message: "Core state advanced before scoped refresh. Read current state before retrying.",
					field:   "build_route_plan_snapshot.context.expected_state_version",
				}
			}
			return nil, runtimeTargetExecutionError(routePlanSnapshotHookError(err), "build_route_plan_snapshot")
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return &contractv1.ExecuteResponse{
		Result: &contractv1.ExecuteResponse_BuildRoutePlanSnapshot{
			BuildRoutePlanSnapshot: response,
		},
	}, nil
}

// Label control contention only in OP133's two scoped hooks. Preserve all
// other errors and the shared control-lane classification.
func routePlanSnapshotHookError(err error) error {
	if !errors.Is(err, appservice.ErrRuntimeEnhancementControlBusy) {
		return err
	}
	failure := classifyExecutionError(appservice.ErrRuntimeEnhancementControlBusy)
	failure.field = "build_route_plan_snapshot.scoped_control_busy"
	return failure
}

func routePlanSnapshotBuildError(err error) error {
	if errors.Is(err, appservice.ErrRuntimeEnhancementObservationPending) {
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE, message: "Native observations are awaiting acknowledgement", retryable: true, field: "build_route_plan_snapshot.scoped_observations"}
	}
	if errors.Is(err, appservice.ErrRuntimeCatalogFence) {
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_CONFLICT, message: "Runtime catalog references changed; read current state before retrying", field: "build_route_plan_snapshot.context.expected_state_version"}
	}
	if errors.Is(err, routing.ErrNoEligiblePath) {
		return executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION,
			message: "No eligible path remains in the current adaptive-routing scope",
			field:   "build_route_plan_snapshot.candidates",
		}
	}
	return err
}

func (e *Executor) runtimePlanningAuthority(
	ctx context.Context,
	planningContext *contractv1.RuntimePathPlanningContext,
	fieldPrefix string,
) (*model.RuntimeConfig, *model.RuntimeNetworkContextObservation, error) {
	profileID := planningContext.GetProfileId()
	if strings.TrimSpace(profileID) == "" || strings.TrimSpace(profileID) != profileID || len(profileID) > 256 {
		return nil, nil, invalidRuntimeHostArgument(
			"runtime planning profile_id is invalid",
			fieldPrefix+".context.profile_id",
		)
	}
	expected, err := modelStateVersion(planningContext.GetExpectedStateVersion())
	if err != nil {
		return nil, nil, invalidRuntimeHostArgument(
			"runtime planning expected_state_version is invalid",
			fieldPrefix+".context.expected_state_version",
		)
	}
	config, err := e.Service.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{
		ProfileID: profileID, IncludeHealthEvidence: true,
	})
	if err != nil {
		return nil, nil, err
	}
	if config == nil || config.StateVersion != expected {
		return nil, nil, executionError{
			code:      contractv1.ErrorCode_ERROR_CODE_CONFLICT,
			message:   "runtime planning Core state changed; refresh and retry",
			retryable: true,
			field:     fieldPrefix + ".context.expected_state_version",
		}
	}
	var networkContext *model.RuntimeNetworkContextObservation
	if planningContext.GetNetworkContext() != nil {
		networkContext, err = modelRuntimeNetworkContext(planningContext.GetNetworkContext())
		if err != nil {
			return nil, nil, invalidRuntimeHostArgument(
				"runtime planning network_context is invalid",
				fieldPrefix+".context.network_context",
			)
		}
	}
	return config, networkContext, nil
}

func runtimeEvidenceRequestMetadata(
	profileID string,
	batchID string,
	observationLimit uint32,
	metricLimit uint32,
	fieldPrefix string,
) (string, string, int, int, error) {
	if strings.TrimSpace(profileID) == "" || strings.TrimSpace(profileID) != profileID || len(profileID) > 256 {
		return "", "", 0, 0, invalidRuntimeHostArgument("runtime evidence profile_id is invalid", fieldPrefix+".profile_id")
	}
	if !runtimeEvidenceIDPattern.MatchString(batchID) {
		return "", "", 0, 0, invalidRuntimeHostArgument("runtime evidence batch ID is invalid", fieldPrefix+".evidence_batch_id")
	}
	observations, err := boundedRuntimeLimit(observationLimit, defaultObservationLimit, maxObservationLimit, fieldPrefix+".observation_limit")
	if err != nil {
		return "", "", 0, 0, err
	}
	metrics, err := boundedRuntimeLimit(metricLimit, defaultMetricSampleLimit, maxMetricSampleLimit, fieldPrefix+".metric_sample_limit")
	if err != nil {
		return "", "", 0, 0, err
	}
	return profileID, batchID, observations, metrics, nil
}

func invalidRuntimeHostArgument(message string, field string) executionError {
	return executionError{code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: message, field: field}
}

func runtimeEvidenceExecutionError(err error, profileField string) error {
	switch {
	case errors.Is(err, context.Canceled):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_CANCELLED, message: "runtime evidence report was cancelled", retryable: true}
	case errors.Is(err, context.DeadlineExceeded):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_DEADLINE_EXCEEDED, message: "runtime evidence report exceeded its deadline", retryable: true}
	case errors.Is(err, appservice.ErrProfileNotFound):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_NOT_FOUND, message: "runtime evidence profile was not found", field: profileField}
	case errors.Is(err, appservice.ErrRuntimeEvidenceBatchTooLarge):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "runtime evidence batch exceeds the supported maximum"}
	case errors.Is(err, appservice.ErrRuntimeEvidenceProvenance):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "runtime evidence provenance is invalid"}
	case errors.Is(err, appservice.ErrDecisionCacheExpiryReconciliationRequired):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION, message: "Core decision-cache expiry must be reconciled before reporting metrics", retryable: true, field: profileField}
	default:
		return err
	}
}

func modelMetricSample(sample *contractv1.MetricSample) model.MetricSample {
	if sample == nil {
		return model.MetricSample{ID: " "}
	}
	id := sample.GetId()
	if id == "" {
		id = " " // Typed reports require an explicit stable item identity.
	}
	return model.MetricSample{
		AttemptSource:       modelFlowAttemptSource(sample.GetAttemptSource()),
		ID:                  id,
		ProfileID:           sample.GetProfileId(),
		MatchKind:           sample.GetMatchKind(),
		MatchValue:          sample.GetMatchValue(),
		Path:                modelRuntimePath(sample.GetPath()),
		NetworkContextID:    sample.GetNetworkContextId(),
		RoutePlanGeneration: sample.GetRoutePlanGeneration(),
		Success:             sample.GetSuccess(),
		LatencyMS:           sample.GetLatencyMs(),
		ThroughputBPS:       sample.GetThroughputBps(),
		TransferBytes:       sample.GetTransferBytes(),
		FailureReason:       sample.GetFailureReason(),
		RecordedAt:          sample.GetRecordedUnixSeconds(),
	}
}

func modelFlowAttemptSource(value contractv1.FlowAttemptSource) string {
	switch value {
	case contractv1.FlowAttemptSource_FLOW_ATTEMPT_SOURCE_PASSIVE:
		return "passive"
	case contractv1.FlowAttemptSource_FLOW_ATTEMPT_SOURCE_WARM_PROBE:
		return "warm_probe"
	case contractv1.FlowAttemptSource_FLOW_ATTEMPT_SOURCE_REACTIVE_PROBE:
		return "reactive_probe"
	case contractv1.FlowAttemptSource_FLOW_ATTEMPT_SOURCE_HALF_OPEN:
		return "half_open"
	default:
		return ""
	}
}

func modelRuntimeNetworkContext(
	value *contractv1.RuntimeNetworkContextSnapshot,
) (*model.RuntimeNetworkContextObservation, error) {
	if value == nil {
		return nil, nil
	}
	var transport string
	switch value.GetTransport() {
	case contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_WIFI:
		transport = "wifi"
	case contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_ETHERNET:
		transport = "ethernet"
	case contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_CELLULAR:
		transport = "cellular"
	case contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_OTHER:
		transport = "other"
	default:
		return nil, fmt.Errorf("runtime network transport is unsupported")
	}
	result := &model.RuntimeNetworkContextObservation{
		StableUnderlaySHA256:     value.GetStableUnderlaySha256(),
		AndroidNetworkGeneration: value.GetAndroidNetworkGeneration(),
		Revision:                 value.GetRevision(),
		Transport:                transport,
		Metered:                  value.GetMetered(),
		IPv4Available:            value.GetIpv4Available(),
		IPv6Available:            value.GetIpv6Available(),
		DNSEpoch:                 value.GetDnsEpoch(),
		RouteEpoch:               value.GetRouteEpoch(),
	}
	if result.AndroidNetworkGeneration == 0 || result.Revision == 0 ||
		result.DNSEpoch == 0 || result.RouteEpoch == 0 ||
		result.StableUnderlaySHA256 != "" && (!strings.HasPrefix(result.StableUnderlaySHA256, "sha256:") ||
			!runtimeEvidenceSHA256Pattern.MatchString(strings.TrimPrefix(result.StableUnderlaySHA256, "sha256:"))) ||
		!result.IPv4Available && !result.IPv6Available {
		return nil, fmt.Errorf("runtime network context bounds are invalid")
	}
	return result, nil
}

func modelRuntimeObservation(observation *contractv1.RuntimeObservation) model.RuntimeObservation {
	if observation == nil {
		return model.RuntimeObservation{ID: " "}
	}
	id := observation.GetId()
	if id == "" {
		id = " "
	}
	var routeSource model.RuntimeRouteSource
	switch observation.GetRouteSource() {
	case contractv1.RuntimeRouteSource_RUNTIME_ROUTE_SOURCE_YAML:
		routeSource = model.RuntimeRouteSourceYAML
	case contractv1.RuntimeRouteSource_RUNTIME_ROUTE_SOURCE_NETPILOT:
		routeSource = model.RuntimeRouteSourceNetPilot
	}
	decision := observation.GetRouteDecision()
	var basis string
	if value := decision.GetSelectionBasis(); value != 0 {
		basis = strings.ToLower(strings.TrimPrefix(contractv1.RuntimeRouteSelectionBasis_name[int32(value)], "RUNTIME_ROUTE_SELECTION_BASIS_"))
	}
	var skip string
	if value := decision.GetTlsRaceSkip(); value != 0 {
		skip = strings.ToLower(strings.TrimPrefix(contractv1.RuntimeTLSRaceSkip_name[int32(value)], "RUNTIME_TLS_RACE_SKIP_"))
	}
	var routeReason model.RuntimeRouteChangeReason
	switch decision.GetReason() {
	case contractv1.RuntimeRouteChangeReason_RUNTIME_ROUTE_CHANGE_REASON_FALLBACK:
		routeReason = model.RuntimeRouteFallback
	case contractv1.RuntimeRouteChangeReason_RUNTIME_ROUTE_CHANGE_REASON_TRANSFER_COMPARISON:
		routeReason = model.RuntimeRouteTransferComparison
	case contractv1.RuntimeRouteChangeReason_RUNTIME_ROUTE_CHANGE_REASON_TRIAL:
		routeReason = model.RuntimeRouteTrial
	}
	return model.RuntimeObservation{
		ID:                          id,
		ProfileID:                   observation.GetProfileId(),
		State:                       observation.GetState(),
		Network:                     observation.GetNetwork(),
		Host:                        observation.GetHost(),
		Destination:                 observation.GetDestination(),
		Rule:                        observation.GetRule(),
		Outbound:                    observation.GetOutbound(),
		OutboundType:                observation.GetOutboundType(),
		Chain:                       append([]string(nil), observation.GetChain()...),
		UploadBytes:                 observation.GetUploadBytes(),
		DownloadBytes:               observation.GetDownloadBytes(),
		CreatedAt:                   observation.GetCreatedUnixSeconds(),
		ObservedAt:                  observation.GetObservedUnixSeconds(),
		ClosedAt:                    observation.GetClosedUnixSeconds(),
		Suspect:                     observation.GetSuspect(),
		Reason:                      observation.GetReason(),
		Transfer:                    modelRuntimeTransfer(observation.GetTransfer()),
		RouteSource:                 routeSource,
		RouteOriginalAdapter:        decision.GetOriginalAdapter(),
		RouteOriginalLeaf:           decision.GetOriginalLeaf(),
		RouteChangeReason:           routeReason,
		RouteGrantSHA256:            decision.GetGrantSha256(),
		RouteSelectionBasis:         basis,
		RouteCandidateCount:         decision.GetCandidateCount(),
		RouteDirectCandidate:        decision.GetDirectCandidate(),
		RouteDirectRaced:            decision.GetDirectRaced(),
		RouteServerHelloUS:          decision.GetServerHelloUs(),
		RouteDirectMissingIPVersion: decision.GetDirectMissingIpVersion(),
		RouteTLSRaceSkip:            skip,
		RouteSelectionDetail:        strings.ToLower(strings.TrimPrefix(contractv1.RuntimeSelectionDetail_name[int32(decision.GetSelectionDetail())], "RUNTIME_SELECTION_DETAIL_")),
		RoutePriorDeliveryGapMS:     decision.GetPriorDeliveryGapMs(),
	}
}

func modelRuntimeEvidenceProvenance(
	provenance *contractv1.RuntimeEvidenceProvenance,
	profileID string,
	field string,
	allowedKinds ...model.RuntimeEvidenceProducerKind,
) (*model.RuntimeEvidenceProvenance, error) {
	if provenance == nil || provenance.GetProfileId() != profileID {
		return nil, invalidRuntimeHostArgument("runtime evidence provenance profile is invalid", field+".profile_id")
	}
	session := provenance.GetTunnelSession()
	sessionRef := session.GetRef()
	if session == nil || sessionRef == nil ||
		!runtimeEvidenceSessionPattern.MatchString(sessionRef.GetOpaqueId()) ||
		strings.Trim(sessionRef.GetOpaqueId(), "0") == "" ||
		sessionRef.GetGeneration() == 0 || session.GetRevision() == 0 || session.GetUpdatedUnixMs() <= 0 {
		return nil, invalidRuntimeHostArgument("runtime evidence tunnel session is invalid", field+".tunnel_session")
	}
	artifact := provenance.GetTunnelArtifact()
	if artifact == nil || artifact.SmartRouting == nil ||
		!runtimeEvidenceSHA256Pattern.MatchString(artifact.GetConfigSha256()) ||
		!validEvidencePolicy(artifact.GetRoutingPolicySha256()) {
		return nil, invalidRuntimeHostArgument("runtime evidence tunnel artifact is invalid", field+".tunnel_artifact")
	}
	sourceStateVersion, err := modelStateVersion(artifact.GetSourceStateVersion())
	if err != nil {
		return nil, invalidRuntimeHostArgument("runtime evidence source state version is invalid", field+".tunnel_artifact.source_state_version")
	}
	producer := provenance.GetProducer()
	if producer == nil || producer.GetGeneration() == 0 {
		return nil, invalidRuntimeHostArgument("runtime evidence producer is invalid", field+".producer")
	}
	kind, prefix, ok := modelRuntimeEvidenceProducerKind(producer.GetKind())
	match := runtimeEvidenceProducerPattern.FindStringSubmatch(producer.GetOpaqueId())
	if !ok || match == nil || strings.Trim(match[2], "0") == "" || match[1] != prefix {
		return nil, invalidRuntimeHostArgument("runtime evidence producer is invalid", field+".producer")
	}
	allowed := false
	for _, allowedKind := range allowedKinds {
		if allowedKind == kind {
			allowed = true
			break
		}
	}
	if !allowed {
		return nil, invalidRuntimeHostArgument("runtime evidence producer kind is invalid for this operation", field+".producer.kind")
	}
	return &model.RuntimeEvidenceProvenance{
		ProfileID: profileID,
		TunnelSession: model.RuntimeEvidenceTunnelSession{
			OpaqueID:      sessionRef.GetOpaqueId(),
			Generation:    sessionRef.GetGeneration(),
			Revision:      session.GetRevision(),
			UpdatedUnixMS: session.GetUpdatedUnixMs(),
		},
		TunnelArtifact: model.RuntimeEvidenceTunnelArtifact{
			ConfigSHA256:        artifact.GetConfigSha256(),
			SourceStateVersion:  sourceStateVersion,
			SmartRouting:        artifact.GetSmartRouting(),
			RoutingPolicySHA256: artifact.GetRoutingPolicySha256(),
		},
		Producer: model.RuntimeEvidenceProducerRef{
			OpaqueID:   producer.GetOpaqueId(),
			Generation: producer.GetGeneration(),
			Kind:       kind,
		},
	}, nil
}

func modelRuntimeEvidenceProducerKind(
	kind contractv1.RuntimeEvidenceProducerKind,
) (model.RuntimeEvidenceProducerKind, string, bool) {
	switch kind {
	case contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR:
		return model.RuntimeEvidenceProducerConnectionMonitor, "rm1", true
	case contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE:
		return model.RuntimeEvidenceProducerAutomaticProbe, "ap1", true
	case contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE:
		return model.RuntimeEvidenceProducerManualProbe, "mp1", true
	case contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST:
		return model.RuntimeEvidenceProducerStartupSelfTest, "sp1", true
	default:
		return "", "", false
	}
}

func modelRuntimePath(path *contractv1.PathRef) model.PathRef {
	mapped, _ := checkedModelRuntimePath(path)
	return mapped
}

func checkedModelRuntimePath(path *contractv1.PathRef) (model.PathRef, bool) {
	if path == nil {
		return model.PathRef{}, false
	}
	var mapped model.PathRef
	switch path.GetType() {
	case contractv1.PathType_PATH_TYPE_DIRECT:
		mapped.Type = "direct"
	case contractv1.PathType_PATH_TYPE_PROXY_GROUP:
		mapped.Type = "proxy_group"
	case contractv1.PathType_PATH_TYPE_NODE:
		mapped.Type = "node"
	default:
		return model.PathRef{}, false
	}
	mapped.Name = path.GetName()
	if _, err := runtimePathMessage(mapped); err != nil {
		return model.PathRef{}, false
	}
	return mapped, true
}

func runtimePathPlanSourceValue(source string) (contractv1.RuntimePathPlanSource, error) {
	switch source {
	case "available_paths":
		return contractv1.RuntimePathPlanSource_RUNTIME_PATH_PLAN_SOURCE_AVAILABLE_PATHS, nil
	case "rule_overlay_fixed":
		return contractv1.RuntimePathPlanSource_RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY_FIXED, nil
	case "rule_overlay":
		return contractv1.RuntimePathPlanSource_RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY, nil
	case "runtime_policy":
		return contractv1.RuntimePathPlanSource_RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY, nil
	default:
		return contractv1.RuntimePathPlanSource_RUNTIME_PATH_PLAN_SOURCE_UNSPECIFIED, fmt.Errorf("runtime plan source %q is unsupported", source)
	}
}

func routePlanReasonValue(value routing.RoutePlanReasonCode) (contractv1.RoutePlanReasonCode, error) {
	switch value {
	case routing.RoutePlanReasonFixedPath:
		return contractv1.RoutePlanReasonCode_ROUTE_PLAN_REASON_CODE_FIXED_PATH, nil
	case routing.RoutePlanReasonOnlyEligible:
		return contractv1.RoutePlanReasonCode_ROUTE_PLAN_REASON_CODE_ONLY_ELIGIBLE_PATH, nil
	case routing.RoutePlanReasonWeightedScore:
		return contractv1.RoutePlanReasonCode_ROUTE_PLAN_REASON_CODE_HIGHEST_WEIGHTED_SCORE, nil
	case routing.RoutePlanReasonPreferenceTieBreak:
		return contractv1.RoutePlanReasonCode_ROUTE_PLAN_REASON_CODE_PREFERENCE_TIE_BREAK, nil
	case routing.RoutePlanReasonPreviousHysteresis:
		return contractv1.RoutePlanReasonCode_ROUTE_PLAN_REASON_CODE_PREVIOUS_PLAN_HYSTERESIS, nil
	case routing.RoutePlanReasonTargetTransfer:
		return contractv1.RoutePlanReasonCode_ROUTE_PLAN_REASON_CODE_TARGET_TRANSFER_PREFERRED, nil
	default:
		return contractv1.RoutePlanReasonCode_ROUTE_PLAN_REASON_CODE_UNSPECIFIED,
			fmt.Errorf("RoutePlan reason %q is unsupported", value)
	}
}

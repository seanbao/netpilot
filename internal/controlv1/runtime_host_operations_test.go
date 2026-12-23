package controlv1

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"google.golang.org/protobuf/proto"
)

func TestExecutorRetainsDiagnosticMetricsWithoutGrantAcrossIdempotentRetry(t *testing.T) {
	service, profileID, base, executor := runtimeHostExecutorForTest(t)
	_ = service
	request := &contractv1.ReportMetricSamplesRequest{
		ProfileId:       profileID,
		EvidenceBatchId: "batch-metric-typed-1",
		Provenance: runtimeEvidenceProvenanceForTest(
			t,
			service,
			profileID,
			contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR,
		),
		Samples: []*contractv1.MetricSample{
			typedMetricSampleForTest(profileID, "metric-typed-1", "typed.example", 20),
			typedMetricSampleForTest(profileID, "metric-typed-1", "typed.example", 20),
			typedMetricSampleForTest(profileID, "bad id", "invalid.example", 30),
		},
		ObservationLimit:  20,
		MetricSampleLimit: 20,
	}
	envelope := coreReadEnvelopeForTest(base, "typed-metric-report", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_ReportMetricSamples{ReportMetricSamples: request},
	})
	traceparent := "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	envelope.TraceContext = &contractv1.TraceContext{Traceparent: &traceparent}

	firstEnvelope := executeEnvelopeForTest(t, executor, envelope)
	first := firstEnvelope.GetExecute().GetReportMetricSamples()
	if firstEnvelope.GetRequestId() != "typed-metric-report" || firstEnvelope.GetTraceContext().GetTraceparent() != traceparent {
		t.Fatalf("metric report correlation = %#v", firstEnvelope)
	}
	if first.GetEvidenceBatchId() != request.GetEvidenceBatchId() || first.GetAcceptedCount() != 1 ||
		first.GetDuplicateCount() != 1 || first.GetIgnoredCount() != 1 ||
		first.GetRuntimeConfig().GetMetricSampleTotal() != 1 ||
		!proto.Equal(first.GetProvenance(), request.GetProvenance()) ||
		!proto.Equal(first.GetRuntimeConfig().GetMetricSamples()[0].GetProvenance(), request.GetProvenance()) ||
		!validProtoStateVersionForTest(first.GetCommittedStateVersion()) {
		t.Fatalf("first typed metric report = %#v", first)
	}
	firstVersion := proto.Clone(first.GetRuntimeConfig().GetStateVersion()).(*contractv1.StateVersion)

	second := executeEnvelopeForTest(t, executor, envelope).GetExecute().GetReportMetricSamples()
	if second.GetAcceptedCount() != 0 || second.GetDuplicateCount() != 2 || second.GetIgnoredCount() != 1 ||
		second.GetRuntimeConfig().GetMetricSampleTotal() != 1 || !proto.Equal(second.GetRuntimeConfig().GetStateVersion(), firstVersion) {
		t.Fatalf("retried typed metric report = %#v", second)
	}
	// This fixture has no normal-confirmed native scoped grant. Retained
	// diagnostics and an idempotent write must not create execution health,
	// an automatic cache, or a future cache-expiry authority.
	if len(first.GetRuntimeConfig().GetDecisionCache()) != 0 || len(second.GetRuntimeConfig().GetDecisionCache()) != 0 ||
		first.GetExecutableRouteChanged() || second.GetExecutableRouteChanged() ||
		first.NextDecisionExpiryUnixSeconds != nil || second.NextDecisionExpiryUnixSeconds != nil {
		t.Fatal("diagnostic retry manufactured ungranted execution/cache authority")
	}
}

func TestExecutorReportsObservationEvidenceWithPartialInvalidAndLifecycleIdempotency(t *testing.T) {
	service, profileID, base, executor := runtimeHostExecutorForTest(t)
	observation := &contractv1.RuntimeObservation{
		Id:                  "observation-typed-1",
		ProfileId:           profileID,
		State:               "active",
		Network:             "TCP",
		Host:                "observation.example",
		Destination:         "192.0.2.10:443",
		UploadBytes:         10,
		DownloadBytes:       20,
		CreatedUnixSeconds:  100,
		ObservedUnixSeconds: 101,
		Suspect:             true,
		Reason:              "tracked for test",
	}
	request := &contractv1.ReportRuntimeObservationsRequest{
		ProfileId:       profileID,
		EvidenceBatchId: "batch-observation-typed-1",
		Provenance: runtimeEvidenceProvenanceForTest(
			t,
			service,
			profileID,
			contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR,
		),
		Observations: []*contractv1.RuntimeObservation{
			observation,
			proto.Clone(observation).(*contractv1.RuntimeObservation),
			{Id: "bad id", ProfileId: profileID, State: "active"},
			{Id: "observation-negative", ProfileId: profileID, State: "active", UploadBytes: -1},
		},
	}
	envelope := coreReadEnvelopeForTest(base, "typed-observation-report", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_ReportRuntimeObservations{ReportRuntimeObservations: request},
	})
	first := executeEnvelopeForTest(t, executor, envelope).GetExecute().GetReportRuntimeObservations()
	if first.GetEvidenceBatchId() != request.GetEvidenceBatchId() || first.GetAcceptedCount() != 1 ||
		first.GetDuplicateCount() != 1 || first.GetIgnoredCount() != 2 || first.GetRuntimeConfig().GetObservationTotal() != 1 ||
		!proto.Equal(first.GetProvenance(), request.GetProvenance()) ||
		!proto.Equal(first.GetRuntimeConfig().GetObservations()[0].GetProvenance(), request.GetProvenance()) ||
		first.GetRuntimeConfig().GetObservations()[0].GetNetwork() != "tcp" {
		t.Fatalf("first typed observation report = %#v", first)
	}
	second := executeEnvelopeForTest(t, executor, envelope).GetExecute().GetReportRuntimeObservations()
	if second.GetAcceptedCount() != 0 || second.GetDuplicateCount() != 2 || second.GetIgnoredCount() != 2 ||
		second.GetRuntimeConfig().GetObservationTotal() != 1 {
		t.Fatalf("retried typed observation report = %#v", second)
	}
}

func TestExecutorRejectsEvidenceBatchesOverLimitWithoutMutationRef(t *testing.T) {
	_, profileID, base, executor := runtimeHostExecutorForTest(t)
	samples := make([]*contractv1.MetricSample, maxRuntimeEvidenceBatch+1)
	for index := range samples {
		samples[index] = typedMetricSampleForTest(profileID, fmt.Sprintf("metric-limit-%03d", index), "limit.example", int64(index+1))
	}
	envelope := coreReadEnvelopeForTest(base, "typed-metric-limit", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_ReportMetricSamples{ReportMetricSamples: &contractv1.ReportMetricSamplesRequest{
			ProfileId:       profileID,
			EvidenceBatchId: "batch-metric-limit",
			Samples:         samples,
		}},
	})
	failure := executeEnvelopeForTest(t, executor, envelope).GetError()
	if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT ||
		len(failure.GetFieldViolations()) != 1 || failure.GetFieldViolations()[0].GetField() != "report_metric_samples.samples" {
		t.Fatalf("oversized typed metric error = %#v", failure)
	}

	envelope.MutationRef = &contractv1.MutationRef{}
	failure = executeEnvelopeForTest(t, executor, envelope).GetError()
	if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT ||
		len(failure.GetFieldViolations()) != 1 || failure.GetFieldViolations()[0].GetField() != "mutation_ref" {
		t.Fatalf("host-internal report MutationRef error = %#v", failure)
	}
}

func TestExecutorPlansRuntimePathsFromAuthoritativeTypedContext(t *testing.T) {
	service, profileID, base, executor := runtimeHostExecutorForTest(t)
	config, err := service.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profileID})
	if err != nil {
		t.Fatalf("runtime config: %v", err)
	}
	mapped, err := runtimeConfigResponse(config)
	if err != nil {
		t.Fatalf("map runtime config fixture: %v", err)
	}
	expectedVersion := proto.Clone(mapped.GetStateVersion()).(*contractv1.StateVersion)
	envelope := coreReadEnvelopeForTest(base, "typed-runtime-plan", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_PlanRuntimePaths{PlanRuntimePaths: &contractv1.PlanRuntimePathsRequest{
			Context: &contractv1.RuntimePathPlanningContext{
				ProfileId: profileID, ExpectedStateVersion: expectedVersion,
			},
			Host: "api.example.com",
		}},
	})
	plan := executeEnvelopeForTest(t, executor, envelope).GetExecute().GetPlanRuntimePaths()
	if plan.GetProfileId() != profileID || !proto.Equal(plan.GetSourceStateVersion(), expectedVersion) ||
		plan.GetSource() != contractv1.RuntimePathPlanSource_RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY ||
		len(plan.GetPaths()) == 0 || len(plan.GetPaths()) > routing.MaxRoutePlanCandidates ||
		!proto.Equal(plan.GetPrimary(), plan.GetPaths()[0]) ||
		plan.GetReasonCode() == contractv1.RoutePlanReasonCode_ROUTE_PLAN_REASON_CODE_UNSPECIFIED ||
		plan.GetRoutePlanGeneration() != expectedVersion.GetGeneration() ||
		plan.GetGraphGeneration() == 0 ||
		!contentSHA256Pattern.MatchString(plan.GetGraphSha256()) ||
		!contentSHA256Pattern.MatchString(plan.GetPolicySha256()) ||
		plan.GetEligibleCandidateCount() < uint32(len(plan.GetPaths())) ||
		plan.GetNetworkContextId() == "" || plan.GetValidUntilUnixMs() <= base.UnixMilli() ||
		plan.GetMatchKey().GetValue() != "example.com" || plan.GetProbePolicy() == nil {
		t.Fatalf("typed runtime path plan = %#v", plan)
	}
	if plan.GetSecondary() != nil &&
		(len(plan.GetPaths()) < 2 || !proto.Equal(plan.GetSecondary(), plan.GetPaths()[1]) || plan.GetHedgeDelayMs() == 0) {
		t.Fatalf("typed runtime fallback plan = %#v", plan)
	}

	staleVersion := proto.Clone(expectedVersion).(*contractv1.StateVersion)
	staleVersion.Generation++
	envelope.GetExecute().GetPlanRuntimePaths().Context.ExpectedStateVersion = staleVersion
	failure := executeEnvelopeForTest(t, executor, envelope).GetError()
	if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_CONFLICT || !failure.GetRetryable() ||
		len(failure.GetFieldViolations()) != 1 ||
		failure.GetFieldViolations()[0].GetField() != "plan_runtime_paths.context.expected_state_version" {
		t.Fatalf("stale runtime context failure = %#v", failure)
	}
}

func TestExecutorNeverEnablesProbeWithoutRuntimeSnapshotOrGrant(t *testing.T) {
	_, _, base, executor := runtimeHostExecutorForTest(t)
	envelope := coreReadEnvelopeForTest(base, "typed-runtime-plan-default", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_PlanRuntimePaths{
			PlanRuntimePaths: &contractv1.PlanRuntimePathsRequest{},
		},
	})
	plan := executeEnvelopeForTest(t, executor, envelope).GetExecute().GetPlanRuntimePaths()
	if plan.ProfileId != nil || plan.GetSourceStateVersion() != nil || len(plan.GetPaths()) != 0 ||
		plan.GetSource() != contractv1.RuntimePathPlanSource_RUNTIME_PATH_PLAN_SOURCE_AVAILABLE_PATHS ||
		plan.GetMatchKey().GetKind() != contractv1.RuntimeMatchKind_RUNTIME_MATCH_KIND_MATCH ||
		plan.GetMatchKey().GetValue() != "" || plan.GetProbePolicy().GetEnabled() ||
		plan.GetProbePolicy().GetLogLevel() != contractv1.RuntimeLogLevel_RUNTIME_LOG_LEVEL_ERROR ||
		plan.GetPrimary() != nil || plan.GetReasonCode() != contractv1.RoutePlanReasonCode_ROUTE_PLAN_REASON_CODE_UNSPECIFIED {
		t.Fatalf("snapshot-free runtime plan = %#v", plan)
	}
}

func TestExecutorBuildsCanonicalTargetRoutePlanSnapshotFromAuthoritativeContext(t *testing.T) {
	service, profileID, base, executor := runtimeHostExecutorForTest(t)
	config, err := service.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profileID})
	if err != nil {
		t.Fatal(err)
	}
	mapped, err := runtimeConfigResponse(config)
	if err != nil {
		t.Fatal(err)
	}
	expectedVersion := proto.Clone(mapped.GetStateVersion()).(*contractv1.StateVersion)
	request := &contractv1.BuildRoutePlanSnapshotRequest{
		ArtifactSha256: "sha256:" + strings.Repeat("b", 64),
		Context: &contractv1.RuntimePathPlanningContext{
			ProfileId:            profileID,
			ExpectedStateVersion: expectedVersion,
			NetworkContext: &contractv1.RuntimeNetworkContextSnapshot{
				AndroidNetworkGeneration: 7,
				Revision:                 3,
				Transport:                contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_WIFI,
				Ipv4Available:            true,
				DnsEpoch:                 3,
				RouteEpoch:               3,
			},
		},
	}
	envelope := coreReadEnvelopeForTest(base, "typed-route-plan-snapshot", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_BuildRoutePlanSnapshot{BuildRoutePlanSnapshot: request},
	})
	responseEnvelope := executeEnvelopeForTest(t, executor, envelope)
	if responseEnvelope.GetError() != nil {
		t.Fatalf("RoutePlanSnapshot error = %#v", responseEnvelope.GetError())
	}
	response := responseEnvelope.GetExecute().GetBuildRoutePlanSnapshot()
	resultVersion := proto.Clone(expectedVersion).(*contractv1.StateVersion)
	if config.RuntimePolicy.Enabled {
		resultVersion.Generation++
	}
	if response.GetProfileId() != profileID || !proto.Equal(response.GetSourceStateVersion(), resultVersion) ||
		response.GetGeneration() != resultVersion.GetGeneration() || response.GetConfigurationRevision() != config.ConfigurationRevision ||
		response.GetSchemaVersion() != routing.RoutePlanSnapshotSchemaVersion ||
		response.GetGraphGeneration() == 0 || response.GetAndroidNetworkGeneration() != 7 ||
		response.GetNetworkGeneration() != 3 || response.GetPlanCount() != 1 ||
		response.GetSourcePlanCount() != 1 || response.GetDroppedPlanCount() != 0 ||
		!contentSHA256Pattern.MatchString(response.GetContentSha256()) ||
		!contentSHA256Pattern.MatchString(response.GetGraphSha256()) ||
		!contentSHA256Pattern.MatchString(response.GetPolicySha256()) ||
		response.GetNetworkContextId() == "" || len(response.GetCanonicalSnapshotJson()) == 0 ||
		len(response.GetCanonicalSnapshotJson()) > routing.MaxRoutePlanSnapshotBytes {
		t.Fatalf("RoutePlanSnapshot response = %#v", response)
	}
	snapshot, err := routing.ParseCanonicalRoutePlanSnapshot(response.GetCanonicalSnapshotJson())
	if err != nil || snapshot.ContentSHA256 != response.GetContentSha256() ||
		snapshot.Generation != response.GetGeneration() || snapshot.NetworkContextID != response.GetNetworkContextId() {
		t.Fatalf("RoutePlanSnapshot payload=%#v err=%v", snapshot, err)
	}

	stale := proto.Clone(resultVersion).(*contractv1.StateVersion)
	stale.Generation++
	request.Context.ExpectedStateVersion = stale
	failure := executeEnvelopeForTest(t, executor, envelope).GetError()
	if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_CONFLICT || !failure.GetRetryable() ||
		len(failure.GetFieldViolations()) != 1 ||
		failure.GetFieldViolations()[0].GetField() != "build_route_plan_snapshot.context.expected_state_version" {
		t.Fatalf("stale RoutePlanSnapshot failure = %#v", failure)
	}

	request.Context = nil
	failure = executeEnvelopeForTest(t, executor, envelope).GetError()
	if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT ||
		len(failure.GetFieldViolations()) != 1 ||
		failure.GetFieldViolations()[0].GetField() != "build_route_plan_snapshot.context" {
		t.Fatalf("missing RoutePlanSnapshot context failure = %#v", failure)
	}
}

func TestRoutePlanSnapshotNoEligiblePathHasTypedCandidateFailure(t *testing.T) {
	failure := classifyExecutionError(routePlanSnapshotBuildError(fmt.Errorf(
		"rank fallback: %w",
		routing.ErrNoEligiblePath,
	)))
	if failure.code != contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION ||
		failure.retryable ||
		failure.field != "build_route_plan_snapshot.candidates" {
		t.Fatalf("no-eligible-path failure = %#v", failure)
	}
}

func runtimeHostExecutorForTest(t *testing.T) (*appservice.Service, string, time.Time, *Executor) {
	t.Helper()
	service := appservice.New()
	profile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "runtime-host.yaml",
		Content:    runtimeExecutorProfile,
	})
	if err != nil {
		t.Fatalf("save runtime host profile: %v", err)
	}
	base := time.Now().UTC().Truncate(time.Millisecond)
	executor := &Executor{Service: service, Now: func() time.Time { return base }}
	return service, profile.ID, base, executor
}

func typedMetricSampleForTest(profileID string, id string, host string, latency int64) *contractv1.MetricSample {
	return &contractv1.MetricSample{
		Id:                  id,
		ProfileId:           profileID,
		MatchKind:           "DOMAIN",
		MatchValue:          host,
		Path:                &contractv1.PathRef{Type: contractv1.PathType_PATH_TYPE_DIRECT},
		Success:             true,
		FailureReason:       "probe failed",
		LatencyMs:           latency,
		RecordedUnixSeconds: 100,
	}
}

func runtimeEvidenceProvenanceForTest(
	t *testing.T,
	service *appservice.Service,
	profileID string,
	kind contractv1.RuntimeEvidenceProducerKind,
) *contractv1.RuntimeEvidenceProvenance {
	t.Helper()
	config, err := service.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{
		ProfileID: profileID,
	})
	if err != nil {
		t.Fatalf("read runtime evidence source version: %v", err)
	}
	sourceStateVersion, err := stateVersionMessage(config.StateVersion)
	if err != nil {
		t.Fatalf("map runtime evidence source version: %v", err)
	}
	prefix := map[contractv1.RuntimeEvidenceProducerKind]string{
		contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR: "rm1",
		contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE:    "ap1",
		contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE:       "mp1",
		contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST:  "sp1",
	}[kind]
	smartRouting := true
	return &contractv1.RuntimeEvidenceProvenance{
		ProfileId: profileID,
		TunnelSession: &contractv1.TunnelSessionCursor{
			Ref: &contractv1.TunnelSessionRef{
				OpaqueId:   strings.Repeat("a", 64),
				Generation: 1,
			},
			Revision:      1,
			UpdatedUnixMs: 100,
		},
		TunnelArtifact: &contractv1.TunnelArtifactIdentity{
			ConfigSha256:       strings.Repeat("b", 64),
			SourceStateVersion: sourceStateVersion,
			SmartRouting:       &smartRouting,
		},
		Producer: &contractv1.RuntimeEvidenceProducerRef{
			OpaqueId:   prefix + ":" + strings.Repeat("c", 32),
			Generation: 1,
			Kind:       kind,
		},
	}
}

func cloneProtoPathsForTest(paths []*contractv1.PathRef) []*contractv1.PathRef {
	cloned := make([]*contractv1.PathRef, 0, len(paths))
	for _, path := range paths {
		cloned = append(cloned, proto.Clone(path).(*contractv1.PathRef))
	}
	return cloned
}

func TestMonitorPlansAllHostsFromOneExactRead(t *testing.T) {
	svc, id, base, executor := runtimeHostExecutorForTest(t)
	ctx := t.Context()
	data, err := svc.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: id})
	if err != nil {
		t.Fatal(err)
	}
	version, err := stateVersionMessage(data.StateVersion)
	if err != nil {
		t.Fatal(err)
	}
	authority := &contractv1.RuntimePathPlanningContext{ProfileId: id, ExpectedStateVersion: version}
	var hosts []string
	for i := 0; i < appservice.MaxRuntimePlanAdditionalHosts; i++ {
		hosts = append(hosts, fmt.Sprintf("app%d.example%d.net", i, i))
	}
	read := func(host string, others []string, owner *contractv1.RuntimePathPlanningContext) *contractv1.ResponseEnvelope {
		t.Helper()
		request := &contractv1.PlanRuntimePathsRequest{Context: owner, Host: host, AdditionalHosts: others}
		return executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(base, "batch-monitor-plan", &contractv1.ExecuteRequest{
			Operation: &contractv1.ExecuteRequest_PlanRuntimePaths{PlanRuntimePaths: request},
		}))
	}
	batch := read("", hosts, authority).GetExecute().GetPlanRuntimePaths()
	if len(batch.GetAdditionalPlans()) != len(hosts) {
		t.Fatalf("incomplete batch: %d", len(batch.GetAdditionalPlans()))
	}
	for i, x := range batch.AdditionalPlans {
		single := read(hosts[i], nil, authority).GetExecute().GetPlanRuntimePaths()
		if x.Host != hosts[i] || x.Plan == nil || len(x.Plan.GetAdditionalPlans()) != 0 || !proto.Equal(x.Plan, single) || !proto.Equal(x.Plan.GetSourceStateVersion(), version) {
			t.Fatalf("companion %d not equal to its own authoritative plan", i)
		}
	}
	batch.AdditionalPlans = nil
	if !proto.Equal(batch, read("", nil, authority).GetExecute().GetPlanRuntimePaths()) {
		t.Fatal("different policy result")
	}
	for _, bad := range [][]string{append(hosts, "too-many.test"), {"a.test", "a.test"}, {""}, {" a.example"}, {"a\n.b"}, {strings.Repeat("x", 2049)}} {
		if got := read("", bad, authority).GetError().GetCode(); got != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Errorf("invalid planning batch returned %v", got)
		}
	}
	for _, r := range []*contractv1.ResponseEnvelope{read("non-empty.example", hosts, authority), read("", hosts, nil)} {
		if r.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Fatal("accepted extra hosts outside an exact policy read")
		}
	}
	version.Generation++
	conflict := read("", hosts, authority)
	if conflict.GetExecute() != nil || conflict.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_CONFLICT || !conflict.GetError().GetRetryable() {
		t.Fatal("stale version produced a partial batch")
	}
}

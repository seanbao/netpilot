package appservice

import (
	"context"
	"errors"
	"net"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func TestRuntimePointProbeScopeCannotBeGrantedByReasonSourceOrID(t *testing.T) {
	for _, kind := range []model.RuntimeEvidenceProducerKind{model.RuntimeEvidenceProducerAutomaticProbe, model.RuntimeEvidenceProducerManualProbe} {
		for _, source := range []string{"reactive_probe", "", "warm_probe", "passive", "half_open"} {
			for _, reason := range []string{"", "timeout", "connection_refused", "connect_failed", "path_unavailable", "canceled", "capacity_unavailable", "native_unavailable", "invalid_native_result"} {
				for _, success := range []bool{false, true} {
					sample := model.MetricSample{ID: "unrelated-old-format-id", AttemptSource: source, Success: success, FailureReason: reason,
						Provenance: &model.RuntimeEvidenceProvenance{Producer: model.RuntimeEvidenceProducerRef{Kind: kind}}}
					if runtimeMetricSampleEligibleForPathLearning(sample) {
						t.Fatalf("point probe gained global authority: kind=%s sample=%+v", kind, sample)
					}
				}
			}
		}
	}
	for _, kind := range []model.RuntimeEvidenceProducerKind{model.RuntimeEvidenceProducerConnectionMonitor, model.RuntimeEvidenceProducerManualProbe, model.RuntimeEvidenceProducerStartupSelfTest} {
		sample := model.MetricSample{AttemptSource: "reactive_probe", Success: true,
			Provenance: &model.RuntimeEvidenceProvenance{Producer: model.RuntimeEvidenceProducerRef{Kind: kind}}}
		if runtimeMetricSampleEligibleForPathLearning(sample) {
			t.Fatal("explicit target reactive source gained global authority", kind)
		}
		sample.AttemptSource = "warm_probe"
		if runtimeMetricSampleEligibleForPathLearning(sample) {
			t.Fatal("explicit endpoint warm source gained global authority", kind)
		}
	}
	for _, source := range []string{"warm_probe", "reactive_probe", " WARM_PROBE ", " REACTIVE_PROBE "} {
		if runtimeMetricSampleEligibleForPathLearning(model.MetricSample{AttemptSource: source, Success: true}) {
			t.Fatal("legacy source without producer gained global authority", source)
		}
	}
}

func TestRuntimeUnansweredAndLocalFailuresCannotDegradeAnExit(t *testing.T) {
	svc, req, _, _ := runtimeCatalogTestFixture(t)
	config := runtimeConfigForMutationTest(t, svc, req.ProfileID)
	before := runtimeProbeScopeHealth(t, config, req.NetworkContext, req.NowUnixMS)
	template := model.MetricSample{ProfileID: req.ProfileID, MatchKind: "DOMAIN", MatchValue: "example.test",
		Path: model.PathRef{Type: "direct"}, AttemptSource: "passive", TransferBytes: 392, LatencyMS: 45,
		RecordedAt: req.NowUnixMS/1000 - 1, NetworkContextID: before.ContextID, RoutePlanGeneration: config.StateVersion.Generation,
		Provenance: runtimeEvidenceProvenanceForAppserviceTest(svc, req.ProfileID, model.RuntimeEvidenceProducerConnectionMonitor)}
	for i, reason := range []string{"closed without downstream traffic", "closed_without_downstream_traffic", "active_without_downstream_traffic",
		"sustained_without_downstream_traffic", "zero_download_stall", "tcp_response_timeout", "zero_download_stall_fallback_recorded",
		"context canceled", "cancelled", "capacity_unavailable", "native_unavailable", "invalid_native_result"} {
		sample := template
		sample.ID = string(rune('a' + i))
		sample.FailureReason = reason
		if runtimeMetricSampleEligibleForPathLearning(sample) {
			t.Fatal("ambiguous failure gained path authority", reason)
		}
		config.MetricSamples = append(config.MetricSamples, sample)
	}
	after := runtimeProbeScopeHealth(t, config, req.NetworkContext, req.NowUnixMS)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("diagnostic history changed path health")
	}
	template.FailureReason = "pre-connect candidate failed before winner"
	if !runtimeMetricSampleEligibleForPathLearning(template) {
		t.Fatal("lost distinct pre-connect failure")
	}
	template.Success = true
	if runtimeMetricSampleEligibleForPathLearning(template) {
		t.Fatal("contradictory result admitted")
	}
}

func TestRuntimeConnectionMonitorWithoutContextCustodyIsDiagnosticOnly(t *testing.T) {
	for _, tc := range []struct {
		context    string
		generation uint64
	}{
		{"", 0}, {"", 1}, {"existing-context", 0}, {" existing-context ", 1}, {strings.Repeat("x", 257), 1},
	} {
		for _, success := range []bool{false, true} {
			sample := model.MetricSample{AttemptSource: "passive", Success: success, LatencyMS: 25, TransferBytes: 128,
				NetworkContextID: tc.context, RoutePlanGeneration: tc.generation,
				Provenance: &model.RuntimeEvidenceProvenance{Producer: model.RuntimeEvidenceProducerRef{Kind: model.RuntimeEvidenceProducerConnectionMonitor}}}
			if runtimeMetricSampleEligibleForPathLearning(sample) {
				t.Fatalf("monitor close without valid context custody became learning evidence: %+v", sample)
			}
		}
	}
}

func TestRuntimeQualifiedExistingMonitorContextRetainsHealthReducerEvidence(t *testing.T) {
	svc, req, _, _ := runtimeCatalogTestFixture(t)
	config := runtimeConfigForMutationTest(t, svc, req.ProfileID)
	before := runtimeProbeScopeHealth(t, config, req.NetworkContext, req.NowUnixMS)
	config.MetricSamples = []model.MetricSample{{
		ID: "known-context-monitor-success", ProfileID: req.ProfileID, MatchKind: "DOMAIN", MatchValue: "a.example",
		Path: model.PathRef{Type: "direct"}, AttemptSource: "passive", Success: true, LatencyMS: 25, TransferBytes: 128,
		RecordedAt: req.NowUnixMS/1_000 - 1, NetworkContextID: before.ContextID, RoutePlanGeneration: config.StateVersion.Generation,
		Provenance: runtimeEvidenceProvenanceForAppserviceTest(svc, req.ProfileID, model.RuntimeEvidenceProducerConnectionMonitor),
	}}
	if !runtimeMetricSampleEligibleForPathLearning(config.MetricSamples[0]) {
		t.Fatal("qualified existing-context reducer evidence was disabled along with unknown closes")
	}
	after := runtimeProbeScopeHealth(t, config, req.NetworkContext, req.NowUnixMS)
	for _, path := range after.Paths {
		if path.Path.Type == routing.PathTypeDirect {
			if path.EvidenceCount != 1 || path.ConnectLatencyP50MS != 25 || path.ThroughputEWMABPS != 0 {
				t.Fatalf("existing-context passive reducer control lost evidence or scored lifetime throughput: %+v", path)
			}
			return
		}
	}
	t.Fatal("qualified path missing from reducer control")
	// This is a reducer control using Core-derived scope, not native match-time
	// attestation, a grant, or proof that old-network legacy caches are scoped.
}

// This is real host TCP refusal/success followed by production Core reporting
// and catalog composition. The catalog port remains its explicit test fixture;
// this is not Android TUN, a native node-absence proof, or a full F5 acceptance.
func TestRuntimePointProbeActualTCPDiagnosticsDoNotChangeGlobalPriorOrCatalog(t *testing.T) {
	for _, kind := range []model.RuntimeEvidenceProducerKind{model.RuntimeEvidenceProducerAutomaticProbe, model.RuntimeEvidenceProducerManualProbe} {
		t.Run(string(kind), func(t *testing.T) {
			svc, req, _, _ := runtimeCatalogTestFixture(t)
			beforeCatalog := runtimeCatalogTestBuild(t, svc, req)
			config := runtimeConfigForMutationTest(t, svc, req.ProfileID)
			beforeHealth := runtimeProbeScopeHealth(t, config, req.NetworkContext, req.NowUnixMS)
			beforeLearning := cloneStateFile(svc.stateStore().state).RuntimeTargetLearning
			listener, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = listener.Close() })
			refused, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			refusedAddress := refused.Addr().String()
			if err := refused.Close(); err != nil {
				t.Fatal(err)
			}
			connection, err := net.DialTimeout("tcp4", refusedAddress, time.Second)
			if connection != nil {
				_ = connection.Close()
			}
			if !errors.Is(err, syscall.ECONNREFUSED) {
				t.Fatalf("A did not actually refuse its TCP connect: %v", err)
			}
			connectedAt := time.Now()
			connection, err = net.DialTimeout("tcp4", listener.Addr().String(), time.Second)
			latency := time.Since(connectedAt).Milliseconds()
			if err != nil {
				t.Fatalf("B did not actually accept a TCP connect: %v", err)
			}
			_ = connection.Close()
			provenance := runtimeEvidenceProvenanceForAppserviceTest(svc, req.ProfileID, kind)
			samples := []model.MetricSample{
				{ID: "actual-refused-a", ProfileID: req.ProfileID, MatchKind: "DOMAIN", MatchValue: "a.example", Path: model.PathRef{Type: "direct"}, FailureReason: "connection_refused"},
				{ID: "actual-connected-b", ProfileID: req.ProfileID, MatchKind: "DOMAIN", MatchValue: "b.example", Path: model.PathRef{Type: "direct"}, Success: true, LatencyMS: latency},
			}
			source := "reactive_probe"
			if kind == model.RuntimeEvidenceProducerManualProbe {
				source = "warm_probe"
			}
			for index := range samples {
				samples[index].AttemptSource = source
				samples[index].RecordedAt = req.NowUnixMS / 1_000
				samples[index].NetworkContextID = beforeHealth.ContextID
				samples[index].RoutePlanGeneration = config.StateVersion.Generation
			}
			result, err := svc.reportMetricSamplesWithEvidenceAt(context.Background(), model.ReportMetricSampleRequest{ProfileID: req.ProfileID, Provenance: provenance, Samples: samples}, time.UnixMilli(req.NowUnixMS))
			if err != nil || result.AcceptedCount != 2 || result.IgnoredCount != 0 {
				t.Fatalf("real probe diagnostics were lost: %+v %v", result, err)
			}
			if len(svc.stateStore().state.MetricSamples[req.ProfileID]) != 2 || len(result.RuntimeConfig.DecisionCache) != 0 {
				t.Fatal("target probes were discarded or became legacy decisions", result.RuntimeConfig)
			}
			runtimeProbeScopeAssertDiagnosticPage(t, svc, provenance, 2)
			afterHealth := runtimeProbeScopeHealth(t, result.RuntimeConfig, req.NetworkContext, req.NowUnixMS)
			if !reflect.DeepEqual(beforeHealth, afterHealth) {
				t.Fatalf("A refusal/B connect changed all-target prior: before=%+v after=%+v", beforeHealth, afterHealth)
			}
			afterCatalog := runtimeCatalogTestBuild(t, svc, req)
			if len(afterCatalog.Templates) != len(beforeCatalog.Templates) {
				t.Fatal("diagnostic probes changed actual catalog cold coverage")
			}
			for index, before := range beforeCatalog.Templates {
				after := afterCatalog.Templates[index]
				if before.OriginalPath != after.OriginalPath || before.OriginalEligible != after.OriginalEligible ||
					!reflect.DeepEqual(before.OrderedCandidates, after.OrderedCandidates) || before.ReasonCode != after.ReasonCode {
					t.Fatalf("unrelated catalog path changed after target probe: before=%+v after=%+v", before, after)
				}
			}
			if !reflect.DeepEqual(beforeLearning, svc.stateStore().state.RuntimeTargetLearning) {
				t.Fatal("Host connect probe manufactured native target custody")
			}
		})
	}
}

func TestRuntimeProbeControlDiagnosticsNeverDegradeGlobalNodeHealth(t *testing.T) {
	path := model.PathRef{Type: "direct"}
	config := runtimePlanConfig(model.RuntimePolicy{Enabled: true, CandidatePaths: []model.PathRef{path}, Strategy: "balanced"}, nil, []model.PathRef{path})
	before := runtimeProbeScopeHealth(t, config, nil, 10_000)
	for _, reason := range []string{"canceled", "capacity_unavailable", "native_unavailable", "invalid_native_result"} {
		for _, source := range []string{"warm_probe", "reactive_probe", "passive", "half_open", ""} {
			config.MetricSamples = []model.MetricSample{{ID: "control-diagnostic", MatchKind: "DOMAIN", MatchValue: "a.example", Path: path,
				FailureReason: reason, RecordedAt: 9, AttemptSource: source, NetworkContextID: before.ContextID, RoutePlanGeneration: 1,
			}}
			if _, ok := normalizeMetricSample(config.MetricSamples[0], config.ProfileID, knownPathMap(config.AvailablePaths), 10); !ok {
				t.Fatalf("control failure was lost instead of retained as diagnostic: %s", reason)
			}
			if !reflect.DeepEqual(before, runtimeProbeScopeHealth(t, config, nil, 10_000)) {
				t.Fatalf("control failure degraded path: source=%s reason=%s", source, reason)
			}
		}
	}
}

func TestRuntimeProbeReasonDoesNotGrantNativeNodeAbsenceAuthority(t *testing.T) {
	path := model.PathRef{Type: "direct"}
	config := runtimePlanConfig(model.RuntimePolicy{Enabled: true, CandidatePaths: []model.PathRef{path}, Strategy: "balanced", SuspectThreshold: 2}, nil, []model.PathRef{path})
	before := runtimeProbeScopeHealth(t, config, nil, 10_000)
	for _, kind := range []model.RuntimeEvidenceProducerKind{model.RuntimeEvidenceProducerManualProbe, model.RuntimeEvidenceProducerAutomaticProbe, model.RuntimeEvidenceProducerStartupSelfTest} {
		config.MetricSamples = nil
		for index, at := range []int64{8, 9} {
			config.MetricSamples = append(config.MetricSamples, model.MetricSample{ID: []string{"node-health-a", "node-health-b"}[index], MatchKind: "MATCH", Path: path,
				FailureReason: "path_unavailable", RecordedAt: at, AttemptSource: "warm_probe", NetworkContextID: before.ContextID, RoutePlanGeneration: 1,
				Provenance: &model.RuntimeEvidenceProvenance{Producer: model.RuntimeEvidenceProducerRef{Kind: kind}}})
		}
		health := runtimeProbeScopeHealth(t, config, nil, 10_000)
		if !reflect.DeepEqual(before, health) {
			t.Fatalf("failure reason manufactured native node-absence custody: kind=%s health=%+v", kind, health)
		}
	}
	// Native missing-object execution needs its own receipt, not a probe reason.
}

func TestRuntimeMapperZeroDownstreamShapeIsIgnoredByMetricReporting(t *testing.T) {
	svc, req, _, _ := runtimeCatalogTestFixture(t)
	config := runtimeConfigForMutationTest(t, svc, req.ProfileID)
	provenance := runtimeEvidenceProvenanceForAppserviceTest(svc, req.ProfileID, model.RuntimeEvidenceProducerConnectionMonitor)
	health := runtimeProbeScopeHealth(t, config, req.NetworkContext, req.NowUnixMS)
	result, err := svc.reportMetricSamplesWithEvidenceAt(context.Background(), model.ReportMetricSampleRequest{ProfileID: req.ProfileID, Provenance: provenance,
		Samples: []model.MetricSample{{ID: "metric-mapper-zero-downstream", ProfileID: req.ProfileID, MatchKind: "DOMAIN", MatchValue: "a.example",
			Path: model.PathRef{Type: "proxy_group", Name: "AUTO"}, FailureReason: "closed without downstream traffic", RecordedAt: req.NowUnixMS / 1_000,
			AttemptSource: "passive", NetworkContextID: health.ContextID, RoutePlanGeneration: config.StateVersion.Generation}}}, time.UnixMilli(req.NowUnixMS))
	if err != nil || result.AcceptedCount != 0 || result.IgnoredCount != 1 || result.CommittedStateVersion != config.StateVersion {
		t.Fatalf("exact production mapper failure shape crossed OP117 service admission: %+v %v", result, err)
	}
	if len(result.RuntimeConfig.MetricSamples) != 0 || !reflect.DeepEqual(health, runtimeProbeScopeHealth(t, result.RuntimeConfig, req.NetworkContext, req.NowUnixMS)) {
		t.Fatal("zero-downstream close became path failure")
	}
}

func TestRuntimeAutomaticCacheExpiryPreservesQueryablePointProbeDiagnostics(t *testing.T) {
	directory := t.TempDir()
	store, err := newFileStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	svc, req, _, _ := runtimeCatalogTestFixtureWithStore(t, store)
	expiresAt := time.Now().Unix()
	for index, kind := range []model.RuntimeEvidenceProducerKind{model.RuntimeEvidenceProducerManualProbe, model.RuntimeEvidenceProducerAutomaticProbe, model.RuntimeEvidenceProducerConnectionMonitor} {
		provenance := runtimeEvidenceProvenanceForAppserviceTest(svc, req.ProfileID, kind)
		result, err := svc.reportMetricSamplesWithEvidenceAt(context.Background(), model.ReportMetricSampleRequest{
			ProfileID: req.ProfileID, Provenance: provenance, Samples: []model.MetricSample{{
				ID: []string{"manual-expiry-diagnostic", "automatic-expiry-diagnostic", "unknown-context-positive-close"}[index], ProfileID: req.ProfileID,
				MatchKind: "DOMAIN", MatchValue: "diagnostic.example", Path: model.PathRef{Type: "direct"},
				Success: index != 1, LatencyMS: int64(index + 1), TransferBytes: 128, FailureReason: []string{"", "path_unavailable", ""}[index],
				AttemptSource: []string{"warm_probe", "reactive_probe", "passive"}[index], RecordedAt: expiresAt - 1,
			}},
		}, time.Unix(expiresAt-1, 0))
		if err != nil || result.AcceptedCount != 1 || len(result.RuntimeConfig.DecisionCache) != 0 {
			t.Fatalf("point-probe report lost diagnostics or gained cache authority: %+v %v", result, err)
		}
	}
	// Seed a historical decision after real reporting. This models an older
	// cache persisted by an earlier version, not a new point-probe grant.
	// Reports may use the normal deferred runtime batch; absorb it before the
	// test's direct historical-state transaction, as real Core mutations do.
	if err := svc.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	err = store.mutateAndSaveLocked(func() {
		store.state.DecisionCache[req.ProfileID] = []model.DecisionCache{{
			ID: cacheID(req.ProfileID, "DOMAIN", "diagnostic.example"), ProfileID: req.ProfileID,
			MatchKind: "DOMAIN", MatchValue: "diagnostic.example", SelectedPath: model.PathRef{Type: "direct"},
			Source: "runtime", Strategy: "balanced", CreatedAt: expiresAt - 100, UpdatedAt: expiresAt - 1, ExpiresAt: expiresAt,
		}}
	})
	before := cloneMetricSamples(store.state.MetricSamples[req.ProfileID])
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	result, err := svc.reconcileExpiredDecisionCachesAt(context.Background(), model.ReconcileExpiredDecisionCachesRequest{ProfileID: req.ProfileID}, time.Unix(expiresAt, 0))
	if err != nil || !result.Changed || result.ExpiredDecisionCount != 1 {
		t.Fatalf("historical decision did not expire: %+v %v", result, err)
	}
	if !reflect.DeepEqual(before, store.state.MetricSamples[req.ProfileID]) || len(store.state.DecisionCache[req.ProfileID]) != 0 {
		t.Fatal("automatic cache expiry erased or rewrote unrelated diagnostic receipts")
	}
	if loaded, err := store.coreState.Load(); err != nil {
		t.Fatalf("expiry persisted invalid Core state: %v", err)
	} else if !reflect.DeepEqual(before, loaded.state.MetricSamples[req.ProfileID]) {
		t.Fatalf("expiry delta did not persist diagnostic receipts: before=%+v loaded=%+v", before, loaded.state.MetricSamples[req.ProfileID])
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	resumed := newServiceWithStore(reopened)
	t.Cleanup(func() { _ = resumed.Close() })
	if !reflect.DeepEqual(before, reopened.state.MetricSamples[req.ProfileID]) {
		t.Fatalf("expiry transaction failed to retain SQLite diagnostics across reopen: before=%+v after=%+v", before, reopened.state.MetricSamples[req.ProfileID])
	}
	for _, sample := range before {
		runtimeProbeScopeAssertDiagnosticPage(t, resumed, sample.Provenance, 3)
	}
	cleared := clearDecisionCacheMatchForTest(t, resumed, req.ProfileID, "DOMAIN", "diagnostic.example")
	if len(cleared.MetricSamples) != 0 || len(reopened.state.MetricSamples[req.ProfileID]) != 0 {
		t.Fatal("explicit target Clear no longer removes its diagnostic history")
	}
}

func TestRuntimePersistedTargetProbesRemainDiagnosticButCannotRebuildLegacyCache(t *testing.T) {
	for _, kind := range []model.RuntimeEvidenceProducerKind{model.RuntimeEvidenceProducerAutomaticProbe, model.RuntimeEvidenceProducerManualProbe} {
		t.Run(string(kind), func(t *testing.T) {
			directory := t.TempDir()
			store, err := newFileStore(directory)
			if err != nil {
				t.Fatal(err)
			}
			svc, req, _, _ := runtimeCatalogTestFixtureWithStore(t, store)
			config := runtimeConfigForMutationTest(t, svc, req.ProfileID)
			health := runtimeProbeScopeHealth(t, config, req.NetworkContext, req.NowUnixMS)
			provenance := runtimeEvidenceProvenanceForAppserviceTest(svc, req.ProfileID, kind)
			oldSamples := storedMetricSamplesForTest(req.ProfileID, config.StateVersion, []model.MetricSample{
				{ID: "old-target-refused", MatchKind: "DOMAIN-SUFFIX", MatchValue: "example", Path: model.PathRef{Type: "direct"},
					FailureReason: "path_unavailable", RecordedAt: 999, NetworkContextID: health.ContextID, RoutePlanGeneration: config.StateVersion.Generation, Provenance: provenance},
				{ID: "old-target-connected", MatchKind: "DOMAIN-SUFFIX", MatchValue: "example", Path: model.PathRef{Type: "proxy_group", Name: "AUTO"},
					Success: true, LatencyMS: 1, AttemptSource: "warm_probe", RecordedAt: 999, NetworkContextID: health.ContextID, RoutePlanGeneration: config.StateVersion.Generation, Provenance: provenance},
			})
			oldCache := model.DecisionCache{ID: cacheID(req.ProfileID, "DOMAIN-SUFFIX", "example"), ProfileID: req.ProfileID,
				MatchKind: "DOMAIN-SUFFIX", MatchValue: "example", SelectedPath: model.PathRef{Type: "proxy_group", Name: "AUTO"},
				Strategy: "balanced", Source: "runtime", CreatedAt: 999, UpdatedAt: 999, ExpiresAt: 1_060, SampleCount: 2, LastSampleAt: 999}
			restored := model.DecisionCache{ID: cacheID(req.ProfileID, "DOMAIN", "restored.example"), ProfileID: req.ProfileID,
				MatchKind: "DOMAIN", MatchValue: "restored.example", SelectedPath: model.PathRef{Type: "direct"},
				Strategy: "balanced", Source: "restored", CreatedAt: 999, UpdatedAt: 999, ExpiresAt: 1_060}
			store.mu.Lock()
			err = store.mutateAndSaveLocked(func() {
				store.state.MetricSamples[req.ProfileID] = cloneMetricSamples(oldSamples)
				store.state.DecisionCache[req.ProfileID] = []model.DecisionCache{oldCache, restored}
			})
			store.mu.Unlock()
			if err != nil {
				t.Fatal(err)
			}
			if err := svc.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := newFileStore(directory)
			if err != nil {
				t.Fatal(err)
			}
			resumed := newServiceWithStore(reopened)
			t.Cleanup(func() { _ = resumed.Close() })
			beforeRead := cloneStateFile(reopened.state)
			beforeVersion := reopened.versionLocked()
			loaded, err := resumed.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: req.ProfileID, IncludeHealthEvidence: true})
			if err != nil {
				t.Fatal(err)
			}
			if len(loaded.MetricSamples) != 2 || !reflect.DeepEqual(beforeRead, reopened.state) || beforeVersion != reopened.versionLocked() {
				t.Fatal("scope defense deleted persisted diagnostics or migrated during a read")
			}
			if !reflect.DeepEqual(health, runtimeProbeScopeHealth(t, loaded, req.NetworkContext, req.NowUnixMS)) {
				t.Fatal("old AutomaticProbe omitted/relabeled source entered global health")
			}
			if len(loaded.DecisionCache) != 2 {
				t.Fatal("historical/restored cache was silently deleted on read")
			}
			result, err := resumed.reportMetricSamplesWithEvidenceAt(context.Background(), model.ReportMetricSampleRequest{ProfileID: req.ProfileID,
				Provenance: runtimeEvidenceProvenanceForAppserviceTest(resumed, req.ProfileID, kind),
				Samples: []model.MetricSample{{ID: "new-target-control-diagnostic", ProfileID: req.ProfileID, MatchKind: "DOMAIN", MatchValue: "a.example",
					Path: model.PathRef{Type: "direct"}, FailureReason: "capacity_unavailable", RecordedAt: 1_000, AttemptSource: "reactive_probe",
					NetworkContextID: health.ContextID, RoutePlanGeneration: loaded.StateVersion.Generation}}}, time.Unix(1_000, 0))
			if err != nil || result.AcceptedCount != 1 {
				t.Fatalf("new diagnostic was lost: %+v %v", result, err)
			}
			if len(reopened.state.MetricSamples[req.ProfileID]) != 3 {
				t.Fatal("cache eligibility defense erased diagnostic history")
			}
			runtimeProbeScopeAssertDiagnosticPage(t, resumed, provenance, 3)
			if len(result.RuntimeConfig.DecisionCache) != 1 || result.RuntimeConfig.DecisionCache[0].Source != "restored" {
				t.Fatal("legacy runtime cache reused target-only probes or damaged explicit restored cache", result.RuntimeConfig.DecisionCache)
			}
			for _, sample := range reopened.state.MetricSamples[req.ProfileID] {
				if sample.ID == oldSamples[0].ID && !reflect.DeepEqual(sample, oldSamples[0]) ||
					sample.ID == oldSamples[1].ID && !reflect.DeepEqual(sample, oldSamples[1]) {
					t.Fatal("diagnostic reclassification rewrote an original persisted receipt")
				}
			}
		})
	}
}

func runtimeProbeScopeAssertDiagnosticPage(t *testing.T, svc *Service, provenance *model.RuntimeEvidenceProvenance, count int) {
	t.Helper()
	owner := &model.RuntimeEvidenceOwner{ProfileID: provenance.ProfileID, TunnelSession: provenance.TunnelSession, TunnelArtifact: provenance.TunnelArtifact}
	page, err := svc.ListRuntimeMetricSamplePage(context.Background(), model.RuntimeMetricSamplePageRequest{Owner: owner, PageSize: 16}, time.Unix(1_000, 0))
	if err != nil || len(page.Samples) != count || page.MatchedTotal != count {
		t.Fatalf("retained probe diagnostics were not queryable: %+v %v", page, err)
	}
}

func runtimeProbeScopeHealth(t *testing.T, config *model.RuntimeConfig, observation *model.RuntimeNetworkContextObservation, now int64) routing.PathHealthSnapshot {
	t.Helper()
	graph, err := routing.BuildPathGraph(config.Profile, runtimeProfileGraphGeneration(config.Profile.ContentSHA256))
	if err != nil {
		t.Fatal(err)
	}
	policy, err := runtimeCanonicalPolicy(config.Profile, graph, config.RuntimePolicy, nil)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := routing.CanonicalPolicySHA256(policy)
	if err != nil {
		t.Fatal(err)
	}
	network, err := runtimeRankNetworkContext(config, identity, observation)
	if err != nil {
		t.Fatal(err)
	}
	health, err := runtimePathHealthSnapshot(policy, network, config.MetricSamples, now)
	if err != nil {
		t.Fatal(err)
	}
	return health
}

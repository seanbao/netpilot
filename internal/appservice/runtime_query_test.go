package appservice

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestRuntimeConfigReturnsDefaultRuntimePolicyWithoutMutatingState(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "basic.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	store := svc.stateStore()
	store.mu.Lock()
	delete(store.state.RuntimePolicy, profile.ID)
	beforeState := cloneStateFile(store.state)
	beforeGeneration := store.version.Generation
	store.mu.Unlock()

	config, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{
		ProfileID: profile.ID,
	})
	if err != nil {
		t.Fatalf("runtime config: %v", err)
	}
	if !config.RuntimePolicy.Enabled {
		t.Fatalf("runtime policy enabled = false, want restored default enabled")
	}
	if len(config.RuntimePolicy.CandidatePaths) == 0 {
		t.Fatalf("runtime policy candidate paths empty")
	}
	if config.RuntimePolicy.ProbeExpected != "auto" {
		t.Fatalf("probe expected = %q, want auto", config.RuntimePolicy.ProbeExpected)
	}
	if config.ProfileID != profile.ID {
		t.Fatalf("profile ID = %q, want %q", config.ProfileID, profile.ID)
	}
	if config.StateVersion.Generation != beforeGeneration {
		t.Fatalf("state generation = %d, want snapshot generation %d", config.StateVersion.Generation, beforeGeneration)
	}
	store.mu.Lock()
	afterState := cloneStateFile(store.state)
	afterGeneration := store.version.Generation
	store.mu.Unlock()
	if !reflect.DeepEqual(afterState, beforeState) || afterGeneration != beforeGeneration {
		t.Fatalf("runtime config read changed state or generation: generation %d -> %d", beforeGeneration, afterGeneration)
	}
}

func TestRuntimeConfigReturnsNotFoundForMissingProfile(t *testing.T) {
	svc := New()
	_, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: "missing-profile"})
	if !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("explicit missing profile error = %v, want ErrProfileNotFound", err)
	}

	_, err = svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{})
	if !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("missing active profile error = %v, want ErrProfileNotFound", err)
	}
}

func TestRuntimeConfigUsesCommittedBaselineAndLiveWindowUntilPendingRuntimeBatchFlushes(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	svc := newServiceWithStore(store)
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "pending-runtime.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	before, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatalf("read committed runtime config: %v", err)
	}
	statePath := filepath.Join(dataDir, stateFileName)
	beforeBytes, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read committed state: %v", err)
	}

	pending, err := reportRuntimeObservationsForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID: profile.ID,
		Observations: []model.RuntimeObservation{{
			ID:      "pending-observation",
			Host:    "pending.example",
			Suspect: true,
			Reason:  "pending evidence",
		}},
	})
	if err != nil {
		t.Fatalf("schedule pending runtime observation: %v", err)
	}
	if pending.StateVersion != before.StateVersion || !runtimeConfigHasObservation(pending, "pending-observation") {
		t.Fatalf("pending response = version %#v observations %#v, want committed version plus process-local observation", pending.StateVersion, pending.Observations)
	}
	queried, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatalf("query pending runtime config: %v", err)
	}
	if queried.StateVersion != before.StateVersion || !runtimeConfigHasObservation(queried, "pending-observation") {
		t.Fatalf("pending query = version %#v observations %#v, want committed version plus process-local observation", queried.StateVersion, queried.Observations)
	}
	afterReadBytes, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read state after pending query: %v", err)
	}
	store.mu.Lock()
	pendingBatch := store.runtimeSavePending
	pendingTimer := store.runtimeSaveTimer
	liveHasPending := false
	for _, observation := range store.state.Observations[profile.ID] {
		liveHasPending = liveHasPending || observation.ID == "pending-observation"
	}
	store.mu.Unlock()
	if !bytes.Equal(afterReadBytes, beforeBytes) || !pendingBatch || pendingTimer == nil || !liveHasPending {
		t.Fatalf("pending read side effects = bytes_changed %t pending %t timer %v live_pending %t", !bytes.Equal(afterReadBytes, beforeBytes), pendingBatch, pendingTimer != nil, liveHasPending)
	}

	if err := svc.Flush(context.Background()); err != nil {
		t.Fatalf("flush pending runtime batch: %v", err)
	}
	flushed, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatalf("query flushed runtime config: %v", err)
	}
	if flushed.StateVersion.Lineage != before.StateVersion.Lineage ||
		flushed.StateVersion.Generation <= before.StateVersion.Generation ||
		!runtimeConfigHasObservation(flushed, "pending-observation") {
		t.Fatalf("flushed runtime config = version %#v observations %#v", flushed.StateVersion, flushed.Observations)
	}
}

func TestRuntimeConfigRejectsPendingBatchWithoutBaseline(t *testing.T) {
	svc := New()
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "missing-baseline.yaml", Content: string(content)})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	store := svc.stateStore()
	store.mu.Lock()
	store.runtimeSavePending = true
	store.runtimeSaveBaseline = nil
	store.mu.Unlock()
	_, err = svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err == nil || !strings.Contains(err.Error(), "pending runtime baseline is missing") {
		t.Fatalf("runtime config error = %v, want missing baseline rejection", err)
	}
}

func runtimeConfigHasObservation(config *model.RuntimeConfig, observationID string) bool {
	for _, observation := range config.Observations {
		if observation.ID == observationID {
			return true
		}
	}
	return false
}

func TestRuntimeConfigFiltersRuntimeEvidenceByLogLevel(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "basic.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	_, err = reportRuntimeObservationsForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID: profile.ID,
		Observations: []model.RuntimeObservation{
			{
				ID:            "normal-closed",
				State:         "closed",
				Host:          "ok.example",
				Outbound:      "DIRECT",
				UploadBytes:   100,
				DownloadBytes: 200,
				ClosedAt:      100,
			},
			{
				ID:          "suspect-closed",
				State:       "closed",
				Host:        "fail.example",
				Outbound:    "Proxy",
				UploadBytes: 100,
				ClosedAt:    101,
				Suspect:     true,
				Reason:      "closed without downstream traffic",
			},
			{
				ID:       "normal-active",
				State:    "active",
				Host:     "active.example",
				Outbound: "Proxy",
			},
		},
	})
	if err != nil {
		t.Fatalf("report runtime observations: %v", err)
	}
	config, err := reportMetricSamplesForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "test-metric-runtime-query-237", MatchKind: "DOMAIN",
				MatchValue: "ok.example",
				Path:       model.PathRef{Type: "direct"},
				Success:    true,
				LatencyMS:  20,
			},
			{ID: "test-metric-runtime-query-244", MatchKind: "DOMAIN",
				MatchValue:    "fail.example",
				Path:          model.PathRef{Type: "proxy_group", Name: "AUTO"},
				Success:       false,
				FailureReason: "timeout",
			},
		},
	})
	if err != nil {
		t.Fatalf("report metric samples: %v", err)
	}
	if got := observationHosts(config.Observations); !reflect.DeepEqual(got, []string{"ok.example", "fail.example", "active.example"}) {
		t.Fatalf("default error observations = %#v, want recent connections plus suspect history", got)
	}
	store := svc.stateStore()
	store.mu.Lock()
	durableHosts := observationHosts(store.state.Observations[profile.ID])
	store.mu.Unlock()
	if !reflect.DeepEqual(durableHosts, []string{"fail.example"}) {
		t.Fatalf("default error durable observations = %#v, want suspect history only", durableHosts)
	}
	if got := metricSampleMatches(config.MetricSamples); !reflect.DeepEqual(got, []string{"fail.example"}) {
		t.Fatalf("default error samples = %#v, want only failed", got)
	}

	config = upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
		Enabled:  true,
		LogLevel: "info",
	})
	if got := observationHosts(config.Observations); !reflect.DeepEqual(got, []string{"ok.example", "fail.example", "active.example"}) {
		t.Fatalf("info observations = %#v, want closed history plus live connection", got)
	}
	if got := metricSampleMatches(config.MetricSamples); !reflect.DeepEqual(got, []string{"ok.example", "fail.example"}) {
		t.Fatalf("info samples = %#v, want all samples", got)
	}

	config = upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
		Enabled:  true,
		LogLevel: "debug",
	})
	if got := observationHosts(config.Observations); !reflect.DeepEqual(got, []string{"ok.example", "fail.example", "active.example"}) {
		t.Fatalf("debug observations = %#v, want all observations", got)
	}
}

func TestRuntimeReportRequestsCanLimitReturnedEvidence(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "basic.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
		Enabled:  true,
		LogLevel: "debug",
	})

	config, err := reportRuntimeObservationsForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID:        profile.ID,
		MaxObservations:  1,
		MaxMetricSamples: 1,
		Observations: []model.RuntimeObservation{
			{ID: "obs-1", State: "closed", Host: "one.example", DownloadBytes: 1, ClosedAt: 101},
			{ID: "obs-2", State: "closed", Host: "two.example", DownloadBytes: 1, ClosedAt: 102},
			{ID: "obs-3", State: "closed", Host: "three.example", DownloadBytes: 1, ClosedAt: 103},
		},
	})
	if err != nil {
		t.Fatalf("report runtime observations: %v", err)
	}
	if got := observationHosts(config.Observations); !reflect.DeepEqual(got, []string{"three.example"}) {
		t.Fatalf("limited observations = %#v, want latest one", got)
	}
	if config.ObservationTotal != 3 {
		t.Fatalf("observation total = %d, want 3", config.ObservationTotal)
	}

	config, err = reportMetricSamplesForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID:        profile.ID,
		MaxObservations:  1,
		MaxMetricSamples: 1,
		Samples: []model.MetricSample{
			{ID: "test-metric-runtime-query-326", MatchKind: "DOMAIN", MatchValue: "one.example", Path: model.PathRef{Type: "direct"}, Success: true, LatencyMS: 11, RecordedAt: 101},
			{ID: "test-metric-runtime-query-327", MatchKind: "DOMAIN", MatchValue: "two.example", Path: model.PathRef{Type: "direct"}, Success: true, LatencyMS: 12, RecordedAt: 102},
			{ID: "test-metric-runtime-query-328", MatchKind: "DOMAIN", MatchValue: "three.example", Path: model.PathRef{Type: "direct"}, Success: true, LatencyMS: 13, RecordedAt: 103},
		},
	})
	if err != nil {
		t.Fatalf("report metric samples: %v", err)
	}
	if got := observationHosts(config.Observations); !reflect.DeepEqual(got, []string{"three.example"}) {
		t.Fatalf("limited returned observations = %#v, want latest one", got)
	}
	if got := metricSampleMatches(config.MetricSamples); !reflect.DeepEqual(got, []string{"three.example"}) {
		t.Fatalf("limited metric samples = %#v, want latest one", got)
	}
	if config.ObservationTotal != 3 {
		t.Fatalf("limited observation total = %d, want 3", config.ObservationTotal)
	}
	if config.MetricSampleTotal != 3 {
		t.Fatalf("metric sample total = %d, want 3", config.MetricSampleTotal)
	}

	full, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatalf("runtime config: %v", err)
	}
	if got := observationHosts(full.Observations); !reflect.DeepEqual(got, []string{"one.example", "two.example", "three.example"}) {
		t.Fatalf("stored observations = %#v, want all entries", got)
	}
	if got := metricSampleMatches(full.MetricSamples); !reflect.DeepEqual(got, []string{"one.example", "two.example", "three.example"}) {
		t.Fatalf("stored metric samples = %#v, want all entries", got)
	}
	if full.ObservationTotal != 3 {
		t.Fatalf("full observation total = %d, want 3", full.ObservationTotal)
	}
	if full.MetricSampleTotal != 3 {
		t.Fatalf("full metric sample total = %d, want 3", full.MetricSampleTotal)
	}
}

func TestRuntimeConfigDropsUninformativeSamplesWithoutRewritingCommittedCache(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "basic.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
		Enabled:  true,
		LogLevel: "info",
	})
	config, err := reportMetricSamplesForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "test-metric-runtime-query-385", MatchKind: "DOMAIN",
				MatchValue: "stale-drop.example",
				Path:       model.PathRef{Type: "direct"},
				Success:    true,
				LatencyMS:  12,
			},
		},
	})
	if err != nil {
		t.Fatalf("report initial metric samples: %v", err)
	}
	config = seedHistoricalDecisionCachesForLifecycleTest(t, svc, profile.ID,
		model.DecisionCache{MatchKind: "DOMAIN", MatchValue: "stale-drop.example", SelectedPath: model.PathRef{Type: "direct"}},
	)
	_ = findCacheForSamples(t, config.DecisionCache, []model.MetricSample{{
		MatchKind:  "DOMAIN",
		MatchValue: "stale-drop.example",
	}})

	store := svc.stateStore()
	store.mu.Lock()
	store.state.MetricSamples[profile.ID] = storedMetricSamplesForTest(profile.ID, store.versionLocked(), []model.MetricSample{
		{
			ProfileID:     profile.ID,
			MatchKind:     "DOMAIN",
			MatchValue:    "stale-drop.example",
			Path:          model.PathRef{Type: "direct"},
			Success:       false,
			FailureReason: "closed without downstream traffic",
		},
	})
	store.state.DecisionCache[profile.ID] = config.DecisionCache
	store.mu.Unlock()

	config, err = svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatalf("runtime config: %v", err)
	}
	if len(config.MetricSamples) != 0 {
		t.Fatalf("metric samples = %#v, want stale zero-byte closure dropped", config.MetricSamples)
	}
	if len(config.DecisionCache) != 1 || config.DecisionCache[0].MatchValue != "stale-drop.example" {
		t.Fatalf("committed decision cache projection = %#v, want stored cache until explicit mutation", config.DecisionCache)
	}
}

func TestRuntimeConfigNormalizesMetricSamplesWithoutPersistingRead(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	svc := newServiceWithStore(store)
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "basic.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
		Enabled:  true,
		LogLevel: "info",
	})
	config, err := reportMetricSamplesForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "test-metric-runtime-query-454", MatchKind: "DOMAIN",
				MatchValue: "persist-drop.example",
				Path:       model.PathRef{Type: "direct"},
				Success:    true,
				LatencyMS:  12,
			},
		},
	})
	if err != nil {
		t.Fatalf("report initial metric samples: %v", err)
	}
	config = seedHistoricalDecisionCachesForLifecycleTest(t, svc, profile.ID,
		model.DecisionCache{MatchKind: "DOMAIN", MatchValue: "persist-drop.example", SelectedPath: model.PathRef{Type: "direct"}},
	)

	store.mu.Lock()
	store.state.MetricSamples[profile.ID] = storedMetricSamplesForTest(profile.ID, store.versionLocked(), []model.MetricSample{
		{
			ProfileID:     profile.ID,
			MatchKind:     "DOMAIN",
			MatchValue:    "persist-drop.example",
			Path:          model.PathRef{Type: "direct"},
			Success:       false,
			FailureReason: "closed without downstream traffic",
		},
	})
	store.state.DecisionCache[profile.ID] = config.DecisionCache
	if err := store.saveLocked(); err != nil {
		store.mu.Unlock()
		t.Fatalf("save stale state: %v", err)
	}
	beforeGeneration := store.version.Generation
	store.mu.Unlock()
	statePath := filepath.Join(dataDir, stateFileName)
	beforeBytes, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read state before runtime config: %v", err)
	}

	config, err = svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatalf("runtime config cleanup: %v", err)
	}
	if len(config.MetricSamples) != 0 {
		t.Fatalf("returned metric samples = %#v, want stale sample omitted", config.MetricSamples)
	}
	if len(config.DecisionCache) != 1 || config.DecisionCache[0].MatchValue != "persist-drop.example" {
		t.Fatalf("committed decision cache projection = %#v, want stored cache until explicit mutation", config.DecisionCache)
	}
	repeated, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatalf("repeat runtime config: %v", err)
	}
	if !reflect.DeepEqual(repeated, config) {
		t.Fatalf("repeated pure read changed response\nfirst: %#v\nnext:  %#v", config, repeated)
	}
	afterBytes, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read state after runtime config: %v", err)
	}
	if !bytes.Equal(afterBytes, beforeBytes) {
		t.Fatal("runtime config read changed durable state bytes")
	}
	store.mu.Lock()
	afterGeneration := store.version.Generation
	storedSamples := append([]model.MetricSample(nil), store.state.MetricSamples[profile.ID]...)
	store.mu.Unlock()
	if afterGeneration != beforeGeneration {
		t.Fatalf("state generation = %d after read, want %d", afterGeneration, beforeGeneration)
	}
	if len(storedSamples) != 1 || storedSamples[0].FailureReason != "closed without downstream traffic" {
		t.Fatalf("stored samples changed on read: %#v", storedSamples)
	}
}

func TestRuntimeConfigDoesNotExtendDecisionCacheTTL(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "basic.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
		Enabled: true,
		CandidatePaths: []model.PathRef{
			{Type: "direct"},
			{Type: "proxy_group", Name: "AUTO"},
		},
		Strategy:        "balanced",
		CacheTTLSeconds: 60,
	})
	config, err := reportMetricSamplesForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "test-metric-runtime-query-552", MatchKind: "DOMAIN",
				MatchValue: "ttl.example",
				Path:       model.PathRef{Type: "direct"},
				Success:    true,
				LatencyMS:  12,
			},
		},
	})
	if err != nil {
		t.Fatalf("report metric samples: %v", err)
	}
	config = seedHistoricalDecisionCachesForLifecycleTest(t, svc, profile.ID,
		model.DecisionCache{MatchKind: "DOMAIN", MatchValue: "ttl.example", SelectedPath: model.PathRef{Type: "direct"}},
	)
	cache := findCacheForSamples(t, config.DecisionCache, []model.MetricSample{{
		MatchKind:  "DOMAIN",
		MatchValue: "ttl.example",
	}})

	const sentinelCreatedAt int64 = 222
	const sentinelUpdatedAt int64 = 333
	sentinelExpiresAt := time.Now().Unix() + 3600
	store := svc.stateStore()
	store.mu.Lock()
	for index := range store.state.DecisionCache[profile.ID] {
		if store.state.DecisionCache[profile.ID][index].ID == cache.ID {
			store.state.DecisionCache[profile.ID][index].CreatedAt = sentinelCreatedAt
			store.state.DecisionCache[profile.ID][index].UpdatedAt = sentinelUpdatedAt
			store.state.DecisionCache[profile.ID][index].ExpiresAt = sentinelExpiresAt
		}
	}
	store.mu.Unlock()

	config, err = svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatalf("runtime config: %v", err)
	}
	cache = findCacheForSamples(t, config.DecisionCache, []model.MetricSample{{
		MatchKind:  "DOMAIN",
		MatchValue: "ttl.example",
	}})
	if cache.CreatedAt != sentinelCreatedAt || cache.UpdatedAt != sentinelUpdatedAt || cache.ExpiresAt != sentinelExpiresAt {
		t.Fatalf("cache timing changed on read: %#v", cache)
	}
}

func TestRuntimeConfigProjectsExpiredCommittedCacheDeterministically(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "expired-query.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	const expiredAt int64 = 1_600_000_000
	store := svc.stateStore()
	store.mu.Lock()
	err = store.mutateAndSaveLocked(func() {
		store.state.RuleOverlays[profile.ID] = []model.RuleOverlay{{
			ProfileID: profile.ID,
			Enabled:   true,
			Kind:      "DOMAIN",
			Value:     "deterministic-projection.example",
			FixedPath: &model.PathRef{Type: "direct"},
		}}
		store.state.DecisionCache[profile.ID] = []model.DecisionCache{{
			ID:           "expired-query-cache",
			ProfileID:    profile.ID,
			MatchKind:    "DOMAIN",
			MatchValue:   "expired-query.example",
			SelectedPath: model.PathRef{Type: "direct"},
			Source:       "runtime",
			ExpiresAt:    expiredAt,
		}}
		store.state.MetricSamples[profile.ID] = []model.MetricSample{{
			ProfileID:  profile.ID,
			MatchKind:  "DOMAIN",
			MatchValue: "expired-query.example",
			Path:       model.PathRef{Type: "direct"},
			Success:    true,
			RecordedAt: expiredAt - 60,
		}}
	})
	version := store.versionLocked()
	store.mu.Unlock()
	if err != nil {
		t.Fatalf("seed expired query cache: %v", err)
	}

	first, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatalf("first runtime config: %v", err)
	}
	second, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatalf("second runtime config: %v", err)
	}
	if !reflect.DeepEqual(first, second) || first.StateVersion != version {
		t.Fatalf("same committed state produced different query projections\nfirst: %#v\nsecond: %#v", first, second)
	}
	if len(first.DecisionCache) != 1 || first.DecisionCache[0].ExpiresAt != expiredAt {
		t.Fatalf("expired committed cache was silently filtered or rewritten: %#v", first.DecisionCache)
	}
	if len(first.RuleOverlays) != 1 || first.RuleOverlays[0].ID == "" ||
		first.RuleOverlays[0].CreatedAt != 0 || first.RuleOverlays[0].UpdatedAt != 0 {
		t.Fatalf("read projection invented wall-clock overlay metadata: %#v", first.RuleOverlays)
	}
}

func TestRuntimeConfigReplacesStoredUnknownCandidatePaths(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	svc := newServiceWithStore(store)
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "basic.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	store.mu.Lock()
	store.state.RuntimePolicy[profile.ID] = model.RuntimePolicy{
		ProfileID:        profile.ID,
		Enabled:          true,
		CandidatePaths:   []model.PathRef{{Type: "proxy_group", Name: "MISSING"}},
		Strategy:         "manual_order",
		CacheTTLSeconds:  600,
		SuspectThreshold: 2,
	}
	if err := store.saveLocked(); err != nil {
		store.mu.Unlock()
		t.Fatalf("save stale runtime policy: %v", err)
	}
	store.mu.Unlock()
	statePath := filepath.Join(dataDir, stateFileName)
	beforeBytes, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read state before runtime config: %v", err)
	}

	config, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatalf("runtime config: %v", err)
	}
	if !reflect.DeepEqual(config.RuntimePolicy.CandidatePaths, config.AvailablePaths) {
		t.Fatalf("candidate paths = %#v, want fallback available paths %#v", config.RuntimePolicy.CandidatePaths, config.AvailablePaths)
	}
	afterBytes, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read state after runtime config: %v", err)
	}
	store.mu.Lock()
	storedCandidates := append([]model.PathRef(nil), store.state.RuntimePolicy[profile.ID].CandidatePaths...)
	store.mu.Unlock()
	if !reflect.DeepEqual(storedCandidates, []model.PathRef{{Type: "proxy_group", Name: "MISSING"}}) {
		t.Fatalf("stored candidate paths changed on read: %#v", storedCandidates)
	}
	if !bytes.Equal(afterBytes, beforeBytes) {
		t.Fatal("runtime config read changed durable state bytes")
	}
}

func TestRuntimeConfigNormalizesRuleOverlayPathsWithoutPersistingRead(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	svc := newServiceWithStore(store)
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "basic.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	store.mu.Lock()
	store.state.RuleOverlays[profile.ID] = []model.RuleOverlay{
		{
			ID:      "stale-overlay",
			Enabled: true,
			Kind:    "DOMAIN",
			Value:   "stale-overlay.example",
			CandidatePaths: []model.PathRef{
				{Type: "node", Name: "missing-node"},
				{Type: "direct"},
			},
			FixedPath:       &model.PathRef{Type: "proxy_group", Name: "MISSING"},
			Strategy:        "manual_order",
			CacheTTLSeconds: 600,
			CreatedAt:       10,
			UpdatedAt:       20,
		},
	}
	if err := store.saveLocked(); err != nil {
		store.mu.Unlock()
		t.Fatalf("save stale rule overlay: %v", err)
	}
	store.mu.Unlock()
	statePath := filepath.Join(dataDir, stateFileName)
	beforeBytes, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read state before runtime config: %v", err)
	}

	config, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatalf("runtime config: %v", err)
	}
	if len(config.RuleOverlays) != 1 {
		t.Fatalf("rule overlay count = %d, want 1", len(config.RuleOverlays))
	}
	rule := config.RuleOverlays[0]
	if !reflect.DeepEqual(rule.CandidatePaths, []model.PathRef{{Type: "direct"}}) {
		t.Fatalf("candidate paths = %#v, want direct only", rule.CandidatePaths)
	}
	if rule.FixedPath != nil {
		t.Fatalf("fixed path = %#v, want dropped unknown path", *rule.FixedPath)
	}
	if rule.UpdatedAt != 20 {
		t.Fatalf("stored normalization changed updated_at = %d, want 20", rule.UpdatedAt)
	}
	store.mu.Lock()
	persisted := cloneStateRuleOverlays(store.state.RuleOverlays[profile.ID])[0]
	store.mu.Unlock()
	if !reflect.DeepEqual(persisted.CandidatePaths, []model.PathRef{
		{Type: "node", Name: "missing-node"},
		{Type: "direct"},
	}) || persisted.FixedPath == nil || *persisted.FixedPath != (model.PathRef{Type: "proxy_group", Name: "MISSING"}) {
		t.Fatalf("stored overlay changed on read: %#v", persisted)
	}
	afterBytes, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read state after runtime config: %v", err)
	}
	if !bytes.Equal(afterBytes, beforeBytes) {
		t.Fatal("runtime config read changed durable state bytes")
	}
}

func TestRuntimeConfigReturnsDetachedSnapshot(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "basic.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	store := svc.stateStore()
	store.mu.Lock()
	store.state.RuleOverlays[profile.ID] = []model.RuleOverlay{{
		ID:             "detached-rule",
		ProfileID:      profile.ID,
		Enabled:        true,
		Kind:           "DOMAIN",
		Value:          "detached.example",
		CandidatePaths: []model.PathRef{{Type: "direct"}},
		FixedPath:      &model.PathRef{Type: "direct"},
		CreatedAt:      10,
		UpdatedAt:      20,
	}}
	store.state.Observations[profile.ID] = []model.RuntimeObservation{{
		ID:        "detached-observation",
		ProfileID: profile.ID,
		Suspect:   true,
		Chain:     []string{"one", "two"},
	}}
	before := cloneStateFile(store.state)
	store.mu.Unlock()

	config, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{
		ProfileID: profile.ID,
	})
	if err != nil {
		t.Fatalf("runtime config: %v", err)
	}
	config.Profile.SourceName = "mutated-return-value"
	config.RuntimePolicy.CandidatePaths[0].Type = "mutated"
	config.RuleOverlays[0].CandidatePaths[0].Type = "mutated"
	config.RuleOverlays[0].FixedPath.Type = "mutated"
	config.Observations[0].Chain[0] = "mutated"

	store.mu.Lock()
	after := cloneStateFile(store.state)
	store.mu.Unlock()
	if !reflect.DeepEqual(after, before) {
		t.Fatal("mutating returned runtime config changed stored state")
	}
	again, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	if again.Profile.SourceName != profile.SourceName ||
		again.RuntimePolicy.CandidatePaths[0].Type == "mutated" ||
		again.RuleOverlays[0].CandidatePaths[0].Type != "direct" ||
		again.RuleOverlays[0].FixedPath.Type != "direct" ||
		again.Observations[0].Chain[0] != "one" {
		t.Fatal("mutating returned runtime config changed the next cached read")
	}
}

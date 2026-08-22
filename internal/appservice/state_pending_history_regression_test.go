package appservice

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// Real Core/SQLite transactions and public scoped consent, with trusted Native
// test-port facts. This is storage evidence, not socket/device acceptance.
func pendingHistoryFixture(t *testing.T) (currentManualFixture, string) {
	t.Helper()
	content, err := os.ReadFile("../../fixtures/mihomo/realistic.yaml")
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	store, err := newFileStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	paths := []model.PathRef{{Type: "direct"}, {Type: "proxy_group", Name: "Proxy"}}
	f := currentManual(t, store, string(content), model.RuntimePolicy{Enabled: true, CandidatePaths: paths, Strategy: "manual_order", CacheTTLSeconds: 600}, []model.RuleOverlay{{Enabled: true, Kind: "DOMAIN", Value: "pending-history.example", CandidatePaths: paths, Strategy: "manual_order"}}, "target", routing.TargetIdentity{Kind: routing.TargetDomain, Value: "pending-history.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, paths)
	t.Cleanup(func() { _ = f.svc.Close() })
	_, err = reportMetricSamplesWithEvidenceAtForTest(f.svc, context.Background(), model.ReportMetricSampleRequest{ProfileID: f.profile, Samples: []model.MetricSample{
		{ID: "pending-history:0", MatchKind: "DOMAIN", MatchValue: "pending-history.example", Path: paths[0], Success: false, FailureReason: "controlled diagnostic refusal"},
		{ID: "pending-history:1", MatchKind: "DOMAIN", MatchValue: "pending-history.example", Path: paths[1], Success: true, LatencyMS: 86},
	}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !store.runtimeSavePending || store.runtimeSaveBaseline == nil || len(store.state.MetricSamples[f.profile]) != 2 {
		t.Fatal("fixture did not produce a genuine unflushed runtime batch")
	}
	assertPendingHistoryRows(t, store, f.profile, 0)
	return f, directory
}

func assertPendingHistoryRows(t *testing.T, store *stateStore, profileID string, want int) {
	t.Helper()
	var count int
	if err := store.coreState.history.db.QueryRow("SELECT count(*) FROM runtime_history_metric_samples WHERE profile_id=?", profileID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != want {
		t.Fatalf("actual SQLite metric rows = %d, want %d", count, want)
	}
}

func TestPendingHistoryScopedCommitIncludesOriginalUnflushedBatch(t *testing.T) {
	f, directory := pendingHistoryFixture(t)
	store := f.svc.stateStore()
	lineage := store.version.Lineage
	f.sample(t, 0, "pending-history:actual-native-refusal", "adapter_error", 5)
	assertPendingHistoryRows(t, store, f.profile, 2)
	if store.runtimeSavePending || store.runtimeSaveBaseline != nil || store.state.RuntimeScopedTargetCache == nil || len(store.state.RuntimeScopedTargetCache.Entries) == 0 {
		t.Fatal("successful combined commit lost scoped data or left a deferred batch")
	}
	if err := f.svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	service := newServiceWithStore(reopened)
	t.Cleanup(func() { _ = service.Close() })
	assertPendingHistoryRows(t, reopened, f.profile, 2)
	if reopened.version.Lineage != lineage || len(reopened.state.MetricSamples[f.profile]) != 2 || reopened.state.RuntimeScopedTargetCache == nil || len(reopened.state.RuntimeScopedTargetCache.Entries) == 0 || len(reopened.enhancementGrantCommitted) != 0 {
		t.Fatal("restart lost committed raw data or reconstructed private consent")
	}
}

func TestPendingHistoryFailedScopedCommitRetainsOriginalBatchForFlush(t *testing.T) {
	f, _ := pendingHistoryFixture(t)
	store := f.svc.stateStore()
	db := store.coreState.history.db
	if _, err := db.Exec("CREATE TRIGGER fail_pending_scoped BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT,'controlled combined commit failure'); END"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("DROP TRIGGER IF EXISTS fail_pending_scoped") })
	beforeVersion := store.version
	f.clock.Add(15)
	at := f.clock.Load()
	facts := RuntimeEnhancementTargetOutcome{Query: f.query, CandidateIdentity: f.query.Candidates[0].Identity, AttemptID: "pending-history:failed-native-refusal", Kind: "adapter_error", ErrorKind: "connection_refused", StartedAtUnixMS: at - 5, ObservedAtUnixMS: at, ElapsedMS: 5, NativeChain: f.chains[f.query.Candidates[0].Identity]}
	result, err := f.learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: f.lease, current: true, facts: facts}})
	if err == nil || result.Accepted != 0 {
		t.Fatal("decisive SQLite failure accepted a scoped result", result, err)
	}
	assertPendingHistoryRows(t, store, f.profile, 0)
	if store.version != beforeVersion || !store.runtimeSavePending || store.runtimeSaveBaseline == nil || len(store.state.MetricSamples[f.profile]) != 2 || store.state.RuntimeScopedTargetCache != nil && len(store.state.RuntimeScopedTargetCache.Entries) != 0 {
		t.Fatal("failed combined commit lost the pending batch or published partial scoped state")
	}
	if _, err := db.Exec("DROP TRIGGER fail_pending_scoped"); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	assertPendingHistoryRows(t, store, f.profile, 2)
	if store.runtimeSavePending || store.runtimeSaveBaseline != nil {
		t.Fatal("successful retry left an unfinished original batch")
	}
}

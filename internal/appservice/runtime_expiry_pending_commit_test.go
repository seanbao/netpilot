package appservice

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestReconcileNoExpiryCommitsPendingDiagnosticEvidence(t *testing.T) {
	fixture := newPendingNoExpiryDiagnosticFixture(t)
	result, err := fixture.svc.reconcileExpiredDecisionCachesAt(context.Background(),
		model.ReconcileExpiredDecisionCachesRequest{ProfileID: fixture.profileID}, fixture.now)
	if err != nil {
		t.Fatal(err)
	}
	assertNoExpiryDiagnosticCommit(t, fixture, result)

	// A maintenance response's Changed field describes expiry removal, not the
	// earlier runtime partition flush. With no remaining pending batch or cache,
	// the next request is a truly version-stable no-op.
	committed := stateSnapshotForTest(fixture.store)
	replayed, err := fixture.svc.reconcileExpiredDecisionCachesAt(context.Background(),
		model.ReconcileExpiredDecisionCachesRequest{ProfileID: fixture.profileID}, fixture.now.Add(time.Second))
	if err != nil || replayed == nil || replayed.Changed || replayed.ExpiredDecisionCount != 0 ||
		replayed.CommittedStateVersion != result.CommittedStateVersion || replayed.CommittedUnixSeconds != 0 ||
		replayed.NextDecisionExpiryUnixSeconds != 0 {
		t.Fatalf("no-expiry replay changed the committed fence: result=%#v err=%v", replayed, err)
	}
	assertStoreStateForTest(t, fixture.store, committed)
}

func TestReconcileNoExpiryPendingCommitFailureRollsBack(t *testing.T) {
	fixture := newPendingNoExpiryDiagnosticFixture(t)
	persistedBefore, err := fixture.store.coreState.Load()
	if err != nil {
		t.Fatal(err)
	}
	// Fail the real SQLite transaction after its runtime-history writes but
	// before publishing the new Core version, so rollback must undo both.
	const injected = "injected no-expiry pending Core commit failure"
	db := fixture.store.coreState.history.db
	if _, err := db.Exec(`CREATE TRIGGER fail_no_expiry_pending_commit BEFORE UPDATE ON core_state_meta BEGIN SELECT RAISE(ABORT, 'injected no-expiry pending Core commit failure'); END`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("DROP TRIGGER IF EXISTS fail_no_expiry_pending_commit") })
	result, err := fixture.svc.reconcileExpiredDecisionCachesAt(context.Background(),
		model.ReconcileExpiredDecisionCachesRequest{ProfileID: fixture.profileID}, fixture.now)
	if result != nil || !errors.Is(err, ErrDecisionCacheExpiryPersistence) || !strings.Contains(err.Error(), injected) {
		t.Fatalf("pending no-expiry flush claimed success: result=%#v err=%v", result, err)
	}
	if _, err := db.Exec("DROP TRIGGER fail_no_expiry_pending_commit"); err != nil {
		t.Fatal(err)
	}
	persistedAfter, err := fixture.store.coreState.Load()
	if err != nil || !reflect.DeepEqual(persistedAfter, persistedBefore) {
		t.Fatalf("failed pending transaction changed SQLite: before=%#v after=%#v err=%v", persistedBefore, persistedAfter, err)
	}
	assertStoreStateForTest(t, fixture.store, fixture.committedBeforeReport)
	assertNoPendingNoExpiryBatch(t, fixture.store)
	failedView, err := fixture.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: fixture.profileID})
	if err != nil || failedView.StateVersion != fixture.baseline.StateVersion || failedView.MetricSampleTotal != 0 ||
		len(failedView.MetricSamples) != 0 || len(failedView.DecisionCache) != 0 {
		t.Fatalf("failed pending evidence became committed: config=%#v err=%v", failedView, err)
	}

	// The failed pending transaction must not leave a latent timer or hidden
	// evidence that a later maintenance-only request can resurrect.
	replayed, err := fixture.svc.reconcileExpiredDecisionCachesAt(context.Background(),
		model.ReconcileExpiredDecisionCachesRequest{ProfileID: fixture.profileID}, fixture.now.Add(time.Second))
	if err != nil || replayed == nil || replayed.Changed || replayed.ExpiredDecisionCount != 0 ||
		replayed.CommittedStateVersion != fixture.baseline.StateVersion || replayed.CommittedUnixSeconds != 0 ||
		replayed.NextDecisionExpiryUnixSeconds != 0 {
		t.Fatalf("maintenance resurrected rolled-back evidence: result=%#v err=%v", replayed, err)
	}
	assertStoreStateForTest(t, fixture.store, fixture.committedBeforeReport)

	// Actual retry through the reporting boundary is still accepted and can be
	// committed. No generation, sample, scope or grant is manually installed.
	queueNoExpiryDiagnosticForTest(t, fixture)
	recovered, err := fixture.svc.reconcileExpiredDecisionCachesAt(context.Background(),
		model.ReconcileExpiredDecisionCachesRequest{ProfileID: fixture.profileID}, fixture.now.Add(2*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	assertNoExpiryDiagnosticCommit(t, fixture, recovered)
}

type pendingNoExpiryDiagnosticFixture struct {
	svc                   *Service
	store                 *stateStore
	profileID             string
	now                   time.Time
	request               model.ReportMetricSampleRequest
	baseline              *model.RuntimeConfig
	committedBeforeReport transactionalStoreSnapshot
}

func newPendingNoExpiryDiagnosticFixture(t *testing.T) *pendingNoExpiryDiagnosticFixture {
	t.Helper()
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := newServiceWithStore(store)
	t.Cleanup(func() {
		if err := svc.Close(); err != nil {
			t.Errorf("close no-expiry fixture: %v", err)
		}
	})
	profile := saveTransactionProfileForTest(t, svc, transactionProfileContent(t))
	upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{Enabled: true, LogLevel: "info"})
	baseline, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil || baseline.MetricSampleTotal != 0 || len(baseline.DecisionCache) != 0 {
		t.Fatalf("no-expiry fixture baseline: config=%#v err=%v", baseline, err)
	}
	fixture := &pendingNoExpiryDiagnosticFixture{
		svc: svc, store: store, profileID: profile.ID, now: time.Unix(4_000_000_000, 0), baseline: baseline,
		request: model.ReportMetricSampleRequest{ProfileID: profile.ID, EvidenceBatchID: "no-expiry-diagnostic-batch",
			Samples: []model.MetricSample{{ID: "no-expiry-pending-diagnostic", MatchKind: "DOMAIN",
				MatchValue: "pending-diagnostic.example", Path: model.PathRef{Type: "direct"}, Success: true, LatencyMS: 12}}},
		committedBeforeReport: stateSnapshotForTest(store),
	}
	queueNoExpiryDiagnosticForTest(t, fixture)
	return fixture
}

func queueNoExpiryDiagnosticForTest(t *testing.T, fixture *pendingNoExpiryDiagnosticFixture) {
	t.Helper()
	fixture.store.mu.Lock()
	fixture.store.lastRuntimeSaveAt = time.Now()
	fixture.store.mu.Unlock()
	// The standard helper supplies ManualProbe diagnostic provenance only; it
	// does not install a learning scope or enhancement permission.
	report, err := reportMetricSamplesWithEvidenceAtForTest(fixture.svc, context.Background(), fixture.request, fixture.now)
	if err != nil || report == nil || report.AcceptedCount != 1 || report.IgnoredCount != 0 || report.DuplicateCount != 0 ||
		report.ExecutableRouteChanged || report.CommittedUnixSeconds != 0 || report.NextDecisionExpiryUnixSeconds != 0 ||
		report.CommittedStateVersion != fixture.baseline.StateVersion || report.RuntimeConfig == nil ||
		report.RuntimeConfig.StateVersion != fixture.baseline.StateVersion || report.RuntimeConfig.MetricSampleTotal != 0 ||
		len(report.RuntimeConfig.DecisionCache) != 0 {
		t.Fatalf("pending diagnostic report did not expose its committed baseline: report=%#v err=%v", report, err)
	}
	fixture.store.mu.Lock()
	pending := fixture.store.runtimeSavePending && fixture.store.runtimeSaveBaseline != nil && fixture.store.runtimeSaveTimer != nil
	stopped := pending && fixture.store.runtimeSaveTimer.Stop()
	var sample model.MetricSample
	if samples := fixture.store.state.MetricSamples[fixture.profileID]; len(samples) == 1 {
		sample = samples[0]
	}
	noGrants := fixture.store.state.EnhancementGrants == nil || len(fixture.store.state.EnhancementGrants.Slots) == 0
	fixture.store.mu.Unlock()
	if !pending || !stopped || sample.ID != fixture.request.Samples[0].ID || sample.Provenance == nil ||
		sample.Provenance.Producer.Kind != model.RuntimeEvidenceProducerManualProbe || !noGrants {
		t.Fatalf("actual diagnostic was not a controlled pending batch without grants: pending=%t stopped=%t sample=%#v noGrants=%t",
			pending, stopped, sample, noGrants)
	}
}

func assertNoExpiryDiagnosticCommit(t *testing.T, fixture *pendingNoExpiryDiagnosticFixture, result *model.ReconcileExpiredDecisionCachesResult) {
	t.Helper()
	wantVersion := fixture.baseline.StateVersion
	wantVersion.Generation++
	if result == nil || result.ProfileID != fixture.profileID || result.Changed || result.ExpiredDecisionCount != 0 ||
		result.CommittedStateVersion != wantVersion || result.CommittedUnixSeconds != 0 || result.NextDecisionExpiryUnixSeconds != 0 {
		t.Fatalf("pending-only reconciliation did not commit exactly one diagnostic generation: result=%#v wantVersion=%#v", result, wantVersion)
	}
	assertNoPendingNoExpiryBatch(t, fixture.store)
	config, err := fixture.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: fixture.profileID})
	if err != nil || config.StateVersion != wantVersion || config.ConfigurationRevision != fixture.baseline.ConfigurationRevision ||
		config.MetricSampleTotal != 1 || len(config.MetricSamples) != 1 || config.MetricSamples[0].ID != fixture.request.Samples[0].ID ||
		config.MetricSamples[0].Provenance == nil || config.MetricSamples[0].Provenance.Producer.Kind != model.RuntimeEvidenceProducerManualProbe ||
		len(config.DecisionCache) != 0 || !reflect.DeepEqual(config.ChangeHistory, fixture.baseline.ChangeHistory) {
		t.Fatalf("diagnostic commit changed authority or lost evidence: config=%#v err=%v", config, err)
	}
	persisted, err := fixture.store.coreState.Load()
	if err != nil || persisted.version != wantVersion || len(persisted.state.MetricSamples[fixture.profileID]) != 1 ||
		persisted.state.MetricSamples[fixture.profileID][0].ID != fixture.request.Samples[0].ID ||
		len(persisted.state.DecisionCache[fixture.profileID]) != 0 ||
		(persisted.state.EnhancementGrants != nil && len(persisted.state.EnhancementGrants.Slots) != 0) {
		t.Fatalf("diagnostic commit was not durable without routing authority: persisted=%#v err=%v", persisted, err)
	}
}

func assertNoPendingNoExpiryBatch(t *testing.T, store *stateStore) {
	t.Helper()
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.runtimeSavePending || store.runtimeSaveBaseline != nil || store.runtimeSaveTimer != nil {
		t.Fatal("pending runtime metadata survived no-expiry reconciliation")
	}
	if store.state.EnhancementGrants != nil && len(store.state.EnhancementGrants.Slots) != 0 {
		t.Fatal("diagnostic evidence created an enhancement grant")
	}
}

package appservice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/dnsevidence"
)

func runtimeDNSTestRequest(t *testing.T, svc *Service, profileID string, count int) RuntimeDNSReportRequest {
	t.Helper()
	config := runtimeConfigForMutationTest(t, svc, profileID)
	network, dns, _ := dnsevidence.ContextIDs(1, 2, 3)
	capture := dnsevidence.Capture{CaptureID: strings.Repeat("a", 32), OwnerEpoch: "rm1:" + strings.Repeat("b", 32) + ":1", ArtifactSHA256: runtimeTargetArtifact, AndroidNetworkGeneration: 1, NetworkGeneration: 2, DNSEpoch: 3, NetworkContextID: network, DNSContextID: dns}
	epoch := strings.Repeat("c", 32)
	req := RuntimeDNSReportRequest{ReportScope: dnsevidence.Scope{ProfileID: profileID, ConfigurationRevision: config.ConfigurationRevision, Capture: capture}, NowUnixMS: 1_000_100,
		BufferSnapshot: RuntimeDNSBufferSnapshot{BufferEpoch: epoch, FirstSequence: 1, LastSequence: uint64(count), Offered: uint64(count), BufferLastSequence: uint64(count), Retained: uint32(count), Capacity: 512, MaxBatchBytes: 256 * 1024, PendingBatch: true, EvidenceKind: "native_dns_and_pre_match_facts_only", BatchToken: fmt.Sprintf("%s:1:%d", epoch, count)}}
	for i := 0; i < count; i++ {
		start := int64(1_000_010+i) * 1_000_000
		req.Entries = append(req.Entries, RuntimeDNSBufferedEvent{Sequence: uint64(i + 1), Event: dnsevidence.Event{Capture: capture, SchemaVersion: 1, OperationID: fmt.Sprintf("dns:%d", i), Stage: "completed", Phase: "dns_exchange", Host: "dns.example", QueryType: 1, QueryClass: 1, ResponseCode: 3, Outcome: "failed", FailureKind: "nxdomain", StartedUnixNS: start, EndedUnixNS: start + 1_000_000, ObservedUnixNS: start + 1_000_000, ElapsedNS: 1_000_000}})
	}
	return req
}
func runtimeDNSTestReport(t *testing.T, svc *Service, req RuntimeDNSReportRequest) RuntimeDNSReportResult {
	t.Helper()
	got, err := svc.ReportRuntimeDNSEvidence(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
func runtimeDNSTestPage(t *testing.T, svc *Service, req RuntimeDNSPageRequest, ms int64) RuntimeDNSEvidencePage {
	t.Helper()
	got, err := svc.ListRuntimeDNSEvidencePage(context.Background(), req, time.UnixMilli(ms))
	if err != nil {
		t.Fatal(err)
	}
	return *got
}

func TestRuntimeDNSMixedCaptureReceiptsAndLossStayOutOfRouteHealth(t *testing.T) {
	svc, plan := runtimeTargetTestService(t, nil)
	req := runtimeDNSTestRequest(t, svc, plan.ProfileID, 3)
	req.Entries[1].Event.OwnerEpoch = "rm1:" + strings.Repeat("d", 32) + ":1"
	req.Entries[2].Event.Stage = "started"
	req.Entries[2].Event.Outcome = "pending"
	req.Entries[2].Event.EndedUnixNS = 0
	req.Entries[2].Event.ElapsedNS = 0
	req.BufferSnapshot.Offered += 4
	req.BufferSnapshot.DroppedCapacity = 4
	before := cloneStateFile(svc.stateStore().state)
	got := runtimeDNSTestReport(t, svc, req)
	if got.AcceptedCount != 1 || got.RejectedCount != 1 || got.IgnoredCount != 1 || got.Receipts[1].ReasonCode != "source_owner_mismatch" {
		t.Fatalf("mixed receipts: %#v", got)
	}
	repeated := runtimeDNSTestReport(t, svc, req)
	if repeated.DuplicateCount != 1 || repeated.SourceStateVersion != got.SourceStateVersion {
		t.Fatalf("duplicate changed state: %#v", repeated)
	}
	after := svc.stateStore().state
	if !reflect.DeepEqual(before.MetricSamples, after.MetricSamples) || !reflect.DeepEqual(before.RuntimeTargetLearning, after.RuntimeTargetLearning) || !reflect.DeepEqual(before.DecisionCache, after.DecisionCache) {
		t.Fatal("DNS facts or dropped telemetry changed route health")
	}
	page := runtimeDNSTestPage(t, svc, RuntimeDNSPageRequest{First: &RuntimeDNSPageFirst{ProfileID: plan.ProfileID}}, req.NowUnixMS)
	if len(page.Records) != 1 || page.Records[0].Record.Event.ResponseCode != 3 || page.BufferSnapshots[0].Snapshot.DroppedCapacity != 4 || page.Records[0].Source.Sequence != 1 {
		t.Fatalf("native facts lost: %#v", page)
	}
	// Reject an older cumulative view without combining counters into a fiction.
	older := req
	older.BufferSnapshot.Offered++
	older.BufferSnapshot.DroppedCapacity--
	runtimeDNSTestReport(t, svc, older)
	if svc.stateStore().state.RuntimeDNSEvidence.Buffers[0].Snapshot != req.BufferSnapshot {
		t.Fatal("regressing counter replaced exact prior snapshot")
	}
}

func TestRuntimeDNSLossOnlyCommitIsIdempotentAndStrictlyEmpty(t *testing.T) {
	svc, plan := runtimeTargetTestService(t, nil)
	req := runtimeDNSTestRequest(t, svc, plan.ProfileID, 1)
	req.Entries = nil
	req.BufferSnapshot.FirstSequence = 0
	req.BufferSnapshot.LastSequence = 0
	req.BufferSnapshot.BatchToken = ""
	req.BufferSnapshot.PendingBatch = false
	req.BufferSnapshot.Retained = 0
	req.BufferSnapshot.AcknowledgedThrough = 1
	req.BufferSnapshot.Offered = 5
	req.BufferSnapshot.DroppedContended = 4
	got := runtimeDNSTestReport(t, svc, req)
	if len(got.Receipts) != 0 || got.AcceptedCount+got.RejectedCount+got.IgnoredCount+got.DuplicateCount != 0 {
		t.Fatal("loss converted into evidence")
	}
	if again := runtimeDNSTestReport(t, svc, req); again.SourceStateVersion != got.SourceStateVersion {
		t.Fatal("same loss snapshot rewrote state")
	}
	req.BufferSnapshot.PendingBatch = true
	if _, err := svc.ReportRuntimeDNSEvidence(context.Background(), req); !errors.Is(err, ErrRuntimeDNSRequest) {
		t.Fatal("empty payload hid pending native batch")
	}
}

func TestRuntimeDNSPreparedScopeRemainsHistoricalAcrossConfigurationChange(t *testing.T) {
	svc, plan := runtimeTargetTestService(t, nil)
	req := runtimeDNSTestRequest(t, svc, plan.ProfileID, 1)
	policy := runtimeConfigForMutationTest(t, svc, plan.ProfileID).RuntimePolicy
	policy.Enabled = false
	upsertRuntimePolicyForTest(t, svc, plan.ProfileID, policy)
	current := runtimeConfigForMutationTest(t, svc, plan.ProfileID)
	if current.ConfigurationRevision == req.ReportScope.ConfigurationRevision {
		t.Fatal("fixture did not change revision")
	}
	got := runtimeDNSTestReport(t, svc, req)
	if got.AcceptedCount != 1 || got.ConfigurationRevision != current.ConfigurationRevision {
		t.Fatal("historical report rejected or current revision mislabeled")
	}
	page := runtimeDNSTestPage(t, svc, RuntimeDNSPageRequest{First: &RuntimeDNSPageFirst{ProfileID: plan.ProfileID}}, req.NowUnixMS)
	if page.Records[0].Record.ReportScope != req.ReportScope || page.ConfigurationRevision != current.ConfigurationRevision {
		t.Fatal("history relabeled to commit configuration")
	}
}

func TestRuntimeDNSPaginationFreezesFactsAndExpiresWithoutMutation(t *testing.T) {
	svc, plan := runtimeTargetTestService(t, nil)
	req := runtimeDNSTestRequest(t, svc, plan.ProfileID, 3)
	runtimeDNSTestReport(t, svc, req)
	first := runtimeDNSTestPage(t, svc, RuntimeDNSPageRequest{First: &RuntimeDNSPageFirst{ProfileID: plan.ProfileID, PageSize: 1}}, req.NowUnixMS)
	nextReq := req
	nextReq.Entries = append([]RuntimeDNSBufferedEvent(nil), req.Entries...)
	nextReq.Entries[0].Event.OperationID = "dns:new"
	nextReq.NowUnixMS++
	runtimeDNSTestReport(t, svc, nextReq)
	second := runtimeDNSTestPage(t, svc, RuntimeDNSPageRequest{PageToken: first.NextPageToken}, nextReq.NowUnixMS)
	if second.SnapshotID != first.SnapshotID || second.SourceStateVersion != first.SourceStateVersion || second.TotalRetainedRecords != 3 || second.Offset != 1 {
		t.Fatal("continuation read live state")
	}
	frozen := cloneStateFile(svc.stateStore().state)
	if _, err := svc.ListRuntimeDNSEvidencePage(context.Background(), RuntimeDNSPageRequest{PageToken: first.NextPageToken}, time.UnixMilli(req.NowUnixMS+120_001)); !errors.Is(err, ErrRuntimeDNSPageToken) {
		t.Fatalf("expired token: %v", err)
	}
	expired := runtimeDNSTestPage(t, svc, RuntimeDNSPageRequest{First: &RuntimeDNSPageFirst{ProfileID: plan.ProfileID}}, req.NowUnixMS+dnsevidence.RetentionMS+1)
	if len(expired.Records) != 0 || len(expired.BufferSnapshots) != 0 || !reflect.DeepEqual(frozen, svc.stateStore().state) {
		t.Fatal("read retained expired evidence or rewrote state")
	}
	if _, err := svc.ListRuntimeDNSEvidencePage(context.Background(), RuntimeDNSPageRequest{First: &RuntimeDNSPageFirst{ProfileID: plan.ProfileID}}, time.UnixMilli(req.NowUnixMS)); !errors.Is(err, dnsevidence.ErrClock) {
		t.Fatal("clock rollback accepted")
	}
}

func TestRuntimeDNSSchema16PersistsExactFactsAndMigrates15WithoutRewritingPayload(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, plan := runtimeTargetTestService(t, store)
	// Schema15 has target learning; migration must preserve it and all profile bytes.
	runtimeTargetTestBuild(t, svc, plan)
	db := store.coreState.history.db
	preparePreEnhancementMigrationFixture(t, db)
	var before []byte
	if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE core_state_meta SET state_schema=15 WHERE singleton=1"); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.coreState.Load()
	if err != nil {
		t.Fatal(err)
	}
	var after []byte
	if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, preEnhancementMigrationProjection(t, db, after)) || loaded.version != store.versionLocked() || !reflect.DeepEqual(loaded.state.RuntimeTargetLearning, store.state.RuntimeTargetLearning) || loaded.state.RuntimeDNSEvidence != nil {
		t.Fatal("schema15 migration changed prior data")
	}
	// Subsequent reports use the actually migrated, hydrated transaction
	// baseline, not the in-memory schema28 seed used to create the old fixture.
	if err := store.loadInstalledCoreState(store.coreState); err != nil {
		t.Fatal(err)
	}
	req := runtimeDNSTestRequest(t, svc, plan.ProfileID, 1)
	runtimeDNSTestReport(t, svc, req)
	want := cloneRuntimeDNSEvidence(store.state.RuntimeDNSEvidence)
	version := store.versionLocked()
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer newServiceWithStore(reopened).Close()
	if !reflect.DeepEqual(want, reopened.state.RuntimeDNSEvidence) || reopened.versionLocked() != version {
		t.Fatal("restart lost source provenance, counters or version")
	}
	var schema int
	if err := reopened.coreState.history.db.QueryRow("SELECT state_schema FROM core_state_meta WHERE singleton=1").Scan(&schema); err != nil || schema != coreStateSQLiteStorageSchema {
		t.Fatalf("schema %d: %v", schema, err)
	}
}

func TestRuntimeDNSPersistenceFailureHasNoReceiptAndRetryCommitsOnce(t *testing.T) {
	for _, n := range []int{1, MaxRuntimeDNSEntries} {
		t.Run(fmt.Sprintf("size=%d", n), func(t *testing.T) { testRuntimeDNSCommitRetry(t, n) })
	}
}

func testRuntimeDNSCommitRetry(t *testing.T, n int) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, plan := runtimeTargetTestService(t, store)
	req := runtimeDNSTestRequest(t, svc, plan.ProfileID, n)
	if n > 1 {
		// Force a full DNS envelope to share a durable boundary with a
		// pending, independently admitted connection observation.
		pendingCombinationObservation(t, svc, plan.ProfileID, "pending-on-dns", 91)
	}
	before := stateSnapshotForTest(store)
	db := store.coreState.history.db
	if _, err := db.Exec("CREATE TRIGGER reject_dns_commit BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT, 'DNS injected commit failure'); END"); err != nil {
		t.Fatal(err)
	}
	got, err := svc.ReportRuntimeDNSEvidence(context.Background(), req)
	if err == nil || len(got.Receipts) != 0 || got.AcceptedCount != 0 {
		t.Fatalf("uncertain receipt could be acknowledged: %#v %v", got, err)
	}
	assertStoreStateForTest(t, store, before)
	if n > 1 {
		assertRuntimeBatchPendingForTest(t, store)
	}
	if _, err := db.Exec("DROP TRIGGER reject_dns_commit"); err != nil {
		t.Fatal(err)
	}
	committed := runtimeDNSTestReport(t, svc, req)
	replayed := runtimeDNSTestReport(t, svc, req)
	if int(committed.AcceptedCount) != n || int(replayed.DuplicateCount) != n || committed.SourceStateVersion != replayed.SourceStateVersion {
		t.Fatal("retry did not preserve exact durable receipt")
	}
	if n > 1 {
		after := stateSnapshotForTest(store)
		if after.stateVersion.Generation != before.stateVersion.Generation+1 || !reflect.DeepEqual(after.state.Observations, before.state.Observations) {
			t.Fatal("DNS retry did not absorb the pending connection exactly once")
		}
		assertPendingCombinationSQL(t, store, runtimeHistoryFromState(after.state), after.stateVersion)
	}
}

func TestRuntimeDNSFullChunkReplayPreservesEachReceiptWithoutSQLiteWrites(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, plan := runtimeTargetTestService(t, store)
	req := runtimeDNSTestRequest(t, svc, plan.ProfileID, 8)
	req.Entries[3].Event.Capture = dnsevidence.Capture{} // explicitly unbound
	req.Entries[6].Event.Stage, req.Entries[6].Event.Outcome = "started", "pending"
	req.Entries[6].Event.EndedUnixNS, req.Entries[6].Event.ElapsedNS = 0, 0
	committed := runtimeDNSTestReport(t, svc, req)
	if committed.AcceptedCount != 6 || committed.RejectedCount != 1 || committed.IgnoredCount != 1 {
		t.Fatalf("mixed report = %#v", committed)
	}
	db := store.coreState.history.db
	readChanges := func() (changes int64) {
		t.Helper()
		if err := db.QueryRow("SELECT total_changes()").Scan(&changes); err != nil {
			t.Fatal(err)
		}
		return changes
	}
	before := readChanges()
	replayed := runtimeDNSTestReport(t, svc, req)
	if after := readChanges(); after != before || replayed.SourceStateVersion != committed.SourceStateVersion ||
		replayed.DuplicateCount != 6 || replayed.RejectedCount != 1 || replayed.IgnoredCount != 1 {
		t.Fatalf("no-op replay changed SQLite by %d rows or lost receipts: %#v", after-before, replayed)
	}
	for i, receipt := range replayed.Receipts {
		original := committed.Receipts[i]
		if original.Disposition == "accepted" {
			original.Disposition, original.ReasonCode = "duplicate", "already_retained"
		}
		if receipt != original {
			t.Fatalf("receipt %d = %#v, want %#v", i, receipt, original)
		}
	}
}

func TestRuntimeDNSPaginationBoundedRowsAndIndependentBufferTruncation(t *testing.T) {
	svc, plan := runtimeTargetTestService(t, nil)
	for i := 0; i < 5; i++ {
		req := runtimeDNSTestRequest(t, svc, plan.ProfileID, 8)
		req.NowUnixMS += int64(i)
		req.BufferSnapshot.BufferEpoch = fmt.Sprintf("%032x", i+1)
		req.BufferSnapshot.BatchToken = req.BufferSnapshot.BufferEpoch + ":1:8"
		for j := range req.Entries {
			req.Entries[j].Event.OperationID = fmt.Sprintf("dns:%d:%d", i, j)
		}
		runtimeDNSTestReport(t, svc, req)
	}
	page := runtimeDNSTestPage(t, svc, RuntimeDNSPageRequest{First: &RuntimeDNSPageFirst{ProfileID: plan.ProfileID}}, 1_000_105)
	if len(page.Records) != 8 || len(page.BufferSnapshots) != 4 || !page.BufferSnapshotsPartial || page.TotalRetainedRecords != 40 || page.Complete {
		t.Fatalf("bounded page: %#v", page)
	}
	seen := len(page.Records)
	for !page.Complete {
		page = runtimeDNSTestPage(t, svc, RuntimeDNSPageRequest{PageToken: page.NextPageToken}, 1_000_105)
		seen += len(page.Records)
	}
	if seen != 40 {
		t.Fatal("frozen drain omitted retained facts")
	}
	if _, err := svc.ListRuntimeDNSEvidencePage(context.Background(), RuntimeDNSPageRequest{First: &RuntimeDNSPageFirst{ProfileID: plan.ProfileID, PageSize: 9}}, time.UnixMilli(1_000_105)); !errors.Is(err, ErrRuntimeDNSRequest) {
		t.Fatal("oversized page admitted")
	}
	state := cloneStateFile(svc.stateStore().state)
	state.RuntimeDNSEvidence.Sources[0].BatchToken = "wrong"
	if validateRuntimeDNSEvidenceState(&state) == nil {
		t.Fatal("persisted source with unmatched batch token accepted")
	}
}

func TestRuntimeDNSFullTurnCommitsOnceWithoutReclassifyingTheSource(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, plan := runtimeTargetTestService(t, store)
	req := runtimeDNSTestRequest(t, svc, plan.ProfileID, 32)
	req.Entries[10].Event.Capture = dnsevidence.Capture{}
	req.Entries[11].Event = req.Entries[0].Event
	before := store.versionLocked()
	bad := req
	bad.Entries = append([]RuntimeDNSBufferedEvent(nil), req.Entries...)
	bad.Entries[31].Sequence--
	if got, err := svc.ReportRuntimeDNSEvidence(t.Context(), bad); err == nil || len(got.Receipts) > 0 || store.versionLocked() != before {
		t.Fatal("part of a malformed batch became visible", got, err)
	}
	larger := runtimeDNSTestRequest(t, svc, plan.ProfileID, 33)
	if got, err := svc.ReportRuntimeDNSEvidence(t.Context(), larger); !errors.Is(err, ErrRuntimeDNSRequest) || len(got.Receipts) > 0 || store.versionLocked() != before {
		t.Fatal("report count bound not enforced", got, err)
	}
	first := runtimeDNSTestReport(t, svc, req)
	if first.SourceStateVersion.Generation != before.Generation+1 || first.AcceptedCount != 30 || first.RejectedCount != 1 || first.DuplicateCount != 1 || len(first.Receipts) != 32 {
		t.Fatal("expected one transaction with mixed receipts", first)
	}
	for i, r := range first.Receipts {
		if r.Sequence != uint64(i+1) || r.OperationID != req.Entries[i].Event.OperationID {
			t.Fatal("lost or reordered diagnostics", i)
		}
	}
	saved := cloneRuntimeDNSEvidence(store.state.RuntimeDNSEvidence)
	again := runtimeDNSTestReport(t, svc, req)
	if again.DuplicateCount != 31 || again.RejectedCount != 1 || again.SourceStateVersion != first.SourceStateVersion {
		t.Fatal("replay did not preserve the exact durable version", again)
	}
	page := runtimeDNSTestPage(t, svc, RuntimeDNSPageRequest{First: &RuntimeDNSPageFirst{ProfileID: plan.ProfileID}}, req.NowUnixMS)
	if len(page.Records) != 8 || page.TotalRetainedRecords != 30 || page.Complete {
		t.Fatal("a larger write changed the public page bound")
	}
	req.Entries[0].Event.Host = "changed.example"
	loaded, err := store.coreState.Load()
	if err != nil || !reflect.DeepEqual(saved, loaded.state.RuntimeDNSEvidence) || !reflect.DeepEqual(saved, store.state.RuntimeDNSEvidence) {
		t.Fatal("published DNS facts do not match SQLite or borrowed input memory", err)
	}
}

func TestRuntimeDNSCancelledWriterDoesNotWaitForAnotherTransaction(t *testing.T) {
	svc, plan := runtimeTargetTestService(t, nil)
	req := runtimeDNSTestRequest(t, svc, plan.ProfileID, 1)
	store := svc.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	before := store.versionLocked()
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := svc.ReportRuntimeDNSEvidence(ctx, req); done <- err }()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) || store.versionLocked() != before || store.state.RuntimeDNSEvidence != nil {
			t.Fatal("cancelled acquisition changed state", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancelled DNS producer still waiting")
	}
}

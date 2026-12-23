package appservice

import (
	"bytes"
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestRuntimeTargetSQLite15PersistsFactsButNeverRestoresSourceCapabilities(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, req := runtimeTargetTestService(t, store)
	plan := runtimeTargetTestBuild(t, svc, req)
	event := runtimeTargetTestEvent(plan, "persist.example", "DIRECT", "persist:1", "returned_connection", 1_000_010)
	if got := runtimeTargetTestReport(t, svc, req, 1_000_020, event); got.AcceptedCount != 1 {
		t.Fatalf("seed = %#v", got)
	}
	want := cloneRuntimeTargetLearning(store.state.RuntimeTargetLearning)
	config := runtimeConfigForMutationTest(t, svc, req.ProfileID)
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	replacement := newServiceWithStore(reopened)
	defer replacement.Close()
	if !reflect.DeepEqual(want, reopened.state.RuntimeTargetLearning) || len(reopened.runtimeTargetIssued) != 0 {
		t.Fatal("restart lost facts or restored source capabilities")
	}
	actual := runtimeConfigForMutationTest(t, replacement, req.ProfileID)
	if actual.StateVersion != config.StateVersion || actual.ConfigurationRevision != config.ConfigurationRevision {
		t.Fatal("restart rewrote configuration or version")
	}
	event.AttemptID = "persist:late"
	if got := runtimeTargetTestReport(t, replacement, req, 1_000_030, event); got.RejectedCount != 1 {
		t.Fatalf("previous process capability survived: %#v", got)
	}
	req.NowUnixMS = 1_000_040
	resumed := runtimeTargetTestBuild(t, replacement, req)
	if resumed.SourceStateVersion != config.StateVersion || resumed.Snapshot.LearningScope.Epoch != plan.Snapshot.LearningScope.Epoch {
		t.Fatal("valid persisted learning was silently reset on read")
	}
	var schema int
	if err := reopened.coreState.history.db.QueryRow("SELECT state_schema FROM core_state_meta WHERE singleton=1").Scan(&schema); err != nil || schema != coreStateSQLiteStorageSchema {
		t.Fatalf("schema = %d / %v", schema, err)
	}
}

func TestRuntimeTargetSchema14MigrationIsLosslessAndDoesNotPromoteLegacyCaches(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, req := runtimeTargetTestService(t, store)
	db := store.coreState.history.db
	preparePreEnhancementMigrationFixture(t, db)
	version := store.versionLocked()
	var before []byte
	if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE core_state_meta SET state_schema=14 WHERE singleton=1"); err != nil {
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
	if !bytes.Equal(before, preEnhancementMigrationProjection(t, db, after)) || loaded.version != version || loaded.state.RuntimeTargetLearning != nil || loaded.state.Profiles[req.ProfileID].ContentRef != store.state.Profiles[req.ProfileID].ContentRef {
		t.Fatal("migration changed configuration or fabricated evidence")
	}
	if err := validateCoreStateMetadata(coreStateDatabaseMetadata{stateSchema: 14}); err == nil {
		t.Fatal("current writer accepted old schema without explicit migration")
	}
	// The strict supported-version guard also rejects any future executable's
	// data, preserving the same fail-closed contract used by a schema-14 binary.
	if err := validateCoreStateMetadataForLoad(coreStateDatabaseMetadata{stateSchema: coreStateSQLiteStorageSchema + 1}); err == nil {
		t.Fatal("future schema accepted")
	}
	_ = svc
}

func TestRuntimeTargetOwnerFenceRunsBeforeIntermediateStageAndLearning(t *testing.T) {
	svc, req := runtimeTargetTestService(t, nil)
	plan := runtimeTargetTestBuild(t, svc, req)
	before := cloneStateFile(svc.stateStore().state)
	for _, stage := range []string{"started", "completed", "settled", "cancel_requested"} {
		for _, owner := range []string{"", "owner:old"} {
			event := runtimeTargetTestEvent(plan, "owner.example", "DIRECT", "owner:"+stage, "returned_connection", 1_000_010)
			event.OwnerEpoch, event.Stage = owner, stage
			result := runtimeTargetTestReport(t, svc, req, 1_000_030, event)
			if result.RejectedCount != 1 || result.Receipts[0].ReasonCode != "source_owner_mismatch" {
				t.Fatalf("owner fence %#v", result)
			}
		}
	}
	if !reflect.DeepEqual(before, svc.stateStore().state) {
		t.Fatal("old owner's event reached persisted diagnostics or learning")
	}
}

func TestRuntimeTargetCapacityEvictionFencesColdResurrectionOnly(t *testing.T) {
	svc, req := runtimeTargetTestService(t, nil)
	cold := runtimeTargetTestBuild(t, svc, req)
	// Use the same production algorithm with a smaller deterministic capacity.
	svc.stateStore().state.RuntimeTargetLearning.Snapshot.Limits.MaxEntries = 2
	for i, host := range []string{"a.example", "b.example"} {
		event := runtimeTargetTestEvent(cold, host, "DIRECT", fmt.Sprintf("seed:%d", i), "returned_connection", 1_000_010+int64(i*10))
		if got := runtimeTargetTestReport(t, svc, req, 1_000_040+int64(i), event); got.AcceptedCount != 1 {
			t.Fatalf("seed %#v", got)
		}
	}
	req.NowUnixMS = 1_000_050
	warm := runtimeTargetTestBuild(t, svc, req)
	b := runtimeTargetTestEvent(warm, "b.example", "DIRECT", "b:late", "returned_connection", 1_000_060)
	c := runtimeTargetTestEvent(warm, "c.example", "DIRECT", "c:new", "returned_connection", 1_000_060)
	if got := runtimeTargetTestReport(t, svc, req, 1_000_070, c); got.AcceptedCount != 1 {
		t.Fatalf("eviction %#v", got)
	}
	oldA := runtimeTargetTestEvent(cold, "a.example", "DIRECT", "a:resurrect", "returned_connection", 1_000_060)
	got := runtimeTargetTestReport(t, svc, req, 1_000_080, oldA, b)
	if got.AcceptedCount != 1 || got.RejectedCount != 1 || got.Receipts[1].AcceptedTargetEpoch != b.TargetEpoch {
		t.Fatalf("eviction fence crossed targets %#v", got)
	}
	read, err := svc.ReadRuntimeTargetEvidence(context.Background(), RuntimeTargetReadRequest{ProfileID: req.ProfileID, NetworkContext: req.NetworkContext, NowUnixMS: 1_000_090})
	if err != nil {
		t.Fatal(err)
	}
	for _, lease := range read.Learning.Leases {
		if lease.Target.Value == "a.example" {
			t.Fatal("evicted A resurrected")
		}
	}
}

func TestRuntimeTargetReadExpiryIsDetachedAndClockRollbackFailsClosed(t *testing.T) {
	svc, req := runtimeTargetTestService(t, nil)
	plan := runtimeTargetTestBuild(t, svc, req)
	event := runtimeTargetTestEvent(plan, "time.example", "DIRECT", "time:1", "returned_connection", 1_000_010)
	if got := runtimeTargetTestReport(t, svc, req, 1_000_020, event); got.AcceptedCount != 1 {
		t.Fatal(got)
	}
	before := cloneStateFile(svc.stateStore().state)
	read, err := svc.ReadRuntimeTargetEvidence(context.Background(), RuntimeTargetReadRequest{ProfileID: req.ProfileID, NetworkContext: req.NetworkContext, NowUnixMS: 1_300_020})
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range read.Learning.Records {
		if len(record.Events) > 0 || record.Summary.State != routing.TargetEvidenceUnconfirmed {
			t.Fatal("expired facts remained executable")
		}
	}
	if !reflect.DeepEqual(before, svc.stateStore().state) {
		t.Fatal("expiry query rewrote persistent facts")
	}
	if _, err := svc.ReadRuntimeTargetEvidence(context.Background(), RuntimeTargetReadRequest{ProfileID: req.ProfileID, NetworkContext: req.NetworkContext, NowUnixMS: 1_000_030}); err == nil {
		t.Fatal("backward clock accepted")
	}
}

func TestRuntimeTargetReporterCanRetireStaleScopeWithoutRelabeling(t *testing.T) {
	svc, req := runtimeTargetTestService(t, nil)
	plan := runtimeTargetTestBuild(t, svc, req)
	event := runtimeTargetTestEvent(plan, "stale.example", "DIRECT", "stale:1", "returned_connection", 1_000_010)
	version := svc.stateStore().versionLocked()
	network := *req.NetworkContext
	network.Revision++
	req.NetworkContext = &network
	got := runtimeTargetTestReport(t, svc, req, 1_000_020, event)
	if got.RejectedCount != 1 || got.Receipts[0].ReasonCode != "stale_learning_scope" || got.SourceStateVersion != version || got.ScopeEpoch != 0 {
		t.Fatalf("stale scope retirement = %#v", got)
	}
	req.NowUnixMS = 1_000_030
	runtimeTargetTestBuild(t, svc, req)
	got = runtimeTargetTestReport(t, svc, req, 1_000_040, event)
	if got.RejectedCount != 1 || got.Receipts[0].ReasonCode != "stale_learning_scope" {
		t.Fatalf("old event under new scope = %#v", got)
	}
	policy := runtimeConfigForMutationTest(t, svc, req.ProfileID).RuntimePolicy
	policy.Enabled = false
	upsertRuntimePolicyForTest(t, svc, req.ProfileID, policy)
	oldOwner := event
	oldOwner.OwnerEpoch = "owner:old"
	got = runtimeTargetTestReport(t, svc, req, 1_000_050, event, oldOwner)
	if got.RejectedCount != 2 || got.Receipts[0].ReasonCode != "learning_disabled" || got.Receipts[1].ReasonCode != "source_owner_mismatch" {
		t.Fatalf("disabled/owner retirement = %#v", got)
	}
	if svc.stateStore().state.RuntimeTargetLearning.Snapshot != nil {
		t.Fatal("stale report restarted disabled learning")
	}
}

func TestRuntimeTargetDescriptorMatchesUntrustedDNSAndFakeIPBoundary(t *testing.T) {
	base := RuntimeTargetEvent{Host: "ambiguous.example", HostSource: "dns", HostConfidence: "conflicted", DestinationIP: "192.0.2.7", DestinationPort: 443, Transport: "tcp", StartedUnixNS: 1_000_000_000_000}
	for _, confidence := range []string{"expired", "conflicted", "missing", "unverified"} {
		base.HostConfidence = confidence
		target, err := runtimeTargetDescriptor(base)
		if err != nil || target.Identity.Kind != routing.TargetIPv4 || target.Identity.Value != "192.0.2.7" {
			t.Fatalf("ordinary %s = %#v / %v", confidence, target, err)
		}
	}
	base.DestinationIsFakeIP, base.OriginalIP = true, "198.18.0.7"
	if _, err := runtimeTargetDescriptor(base); err == nil {
		t.Fatal("ambiguous fake IP became real IP")
	}
	base.HostSource, base.HostConfidence = "fake_ip", "current_mapping"
	target, err := runtimeTargetDescriptor(base)
	if err != nil || target.Identity.Kind != routing.TargetDomain || target.DNSValidUntilUnixMS != 0 {
		t.Fatalf("current fake mapping = %#v / %v", target, err)
	}
}

func TestRuntimeTargetPlanningDuringPendingTelemetryUsesCommittedSnapshot(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, req := runtimeTargetTestService(t, store)
	first := runtimeTargetTestBuild(t, svc, req)
	store.mu.Lock()
	before := cloneStateFile(store.state)
	store.runtimeSaveBaseline, store.runtimeSavePending = &before, true
	// This deliberately corrupts only the uncommitted copy. Planning must
	// consume the committed baseline rather than mixing facts from two states.
	store.state.RuntimeTargetLearning.Snapshot.Scope.NetworkContextID = "uncommitted:network"
	store.mu.Unlock()
	req.NowUnixMS = 1_000_010
	second := runtimeTargetTestBuild(t, svc, req)
	if second.SourceStateVersion != first.SourceStateVersion || !bytes.Equal(second.CanonicalPayload, first.CanonicalPayload) {
		t.Fatal("pending state entered read-only plan")
	}
	store.mu.Lock()
	store.state = before
	store.runtimeSaveBaseline, store.runtimeSavePending = nil, false
	store.mu.Unlock()
}

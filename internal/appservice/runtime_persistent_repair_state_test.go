package appservice

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
	"github.com/seanbao/netpilot/internal/targetverify"
)

// Storage integration uses explicit trusted-owner fixture inputs. It does not
// claim that a physical native verification or a public API commit occurred.
func persistentStorageRecord(t *testing.T, store *stateStore, profileID string, revision uint64) rulerepair.PersistentRepairRecord {
	t.Helper()
	now := mutationTestNow.UnixMilli()
	h := func(c string) string { return "sha256:" + strings.Repeat(c, 64) }
	config, err := profileConfigurationRevision(store.state, profileID, store.version.Lineage)
	if err != nil {
		t.Fatal(err)
	}
	s, err := rulerepair.FreezeSnapshot(rulerepair.SnapshotInput{ProfileID: profileID, ConfigurationRevision: config, ArtifactSHA256: h("1"), CapturedRulesRevision: h("2"), Rules: []rulerepair.Rule{
		{Fingerprint: h("3"), Source: "test-native-owner", Path: "Proxy", Disposition: "route", Predicate: rulerepair.Predicate{Kind: "domain", Value: "download.example"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	context := rulerepair.Context{SnapshotIdentity: s.Identity(), OwnerEpoch: "owner", NetworkContextID: "network", DNSContextID: "dns"}
	target := rulerepair.Target{Identity: routing.TargetIdentity{Kind: routing.TargetDomain, Value: "download.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyIPv4}, Address: "8.8.8.8"}
	failure, err := rulerepair.FreezeFailure(s, rulerepair.FailureInput{ReceiptID: "failed-original", Context: context, Target: target, HostSource: routing.TargetSourceExplicit, HostConfidence: routing.TargetConfidenceObserved, RuleIndex: 0, RuleFingerprint: h("3"), OriginalPath: "Proxy", Inbound: "test", ObservedUnixMS: now - 1000, Signal: rulerepair.TLSFailure}, now)
	if err != nil {
		t.Fatal(err)
	}
	grant := rulerepair.DiagnosticGrant{ID: "grant", Purpose: "diagnostic_only", Context: context, Target: target, OriginalRuleFingerprint: h("3"), OriginalPath: "Proxy", AlternativePath: "DIRECT", IssuedUnixMS: now - 900, ExpiresUnixMS: now + 60000, MaxDurationMS: 15000, MaxReadBytes: targetverify.MaxReadBytes, MaxWrittenBytes: targetverify.MaxWriteBytes}
	original := rulerepair.VerificationInput{ReceiptID: "original", GrantID: grant.ID, Context: context, Target: target, Name: target.Identity.Value, Resolution: "pinned_address", StartedUnixMS: now - 500, FinishedUnixMS: now - 300,
		Result: targetverify.Result{Path: "Proxy", Target: target.Identity, ContextValid: true, ElapsedMS: 200, ReadBytes: 1024, WrittenBytes: 128, Layers: []targetverify.Layer{{Name: "adapter", Outcome: "returned_connection"}, {Name: "tls", Outcome: "failed", Failure: "network_error"}}}}
	alternative := original
	alternative.ReceiptID = "alternative"
	alternative.Result.Path = "DIRECT"
	alternative.Result.CertificateSHA256 = strings.Repeat("a", 64)
	alternative.Result.Layers = []targetverify.Layer{{Name: "adapter", Outcome: "returned_connection"}, {Name: "tls", Outcome: "verified"}}
	comparison, err := rulerepair.FreezeComparison(s, failure, rulerepair.ComparisonInput{Grant: grant, Original: original, Alternative: alternative}, now)
	if err != nil {
		t.Fatal(err)
	}
	authority := rulerepair.RepairAuthority{Context: context, CanOverrideConcreteRule: true, AllowedPaths: []string{"DIRECT"}}
	source, err := rulerepair.NewProposal(s, failure, comparison, authority, now, 60000)
	if err != nil {
		t.Fatal(err)
	}
	scope, err := rulerepair.ExactPersistentRepairScope(target)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := rulerepair.PreviewPersistentRepair(s, source, authority, scope, now)
	if err != nil {
		t.Fatal(err)
	}
	r, err := preview.Commit(s, authority, preview.View().IdentitySHA256, "prr1:"+strings.Repeat("a", 32), revision, false, now)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func seedPersistentStorage(t *testing.T, store *stateStore, record rulerepair.PersistentRepairRecord) {
	t.Helper()
	store.mu.Lock()
	defer store.mu.Unlock()
	before := cloneStateFile(store.state)
	expected := runtimePersistentRepairRevision(before.RuntimePersistentRepairs, store.version.Lineage)
	candidate := cloneStateFile(before)
	if err := appendRuntimePersistentRepair(&candidate, record, store.version.Lineage, expected); err != nil {
		t.Fatal(err)
	}
	if err := store.mutateAndSaveLocked(func() { store.state = candidate }); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(store.state.Profiles, before.Profiles) || !reflect.DeepEqual(store.state.RuleOverlays, before.RuleOverlays) || !reflect.DeepEqual(store.state.RuntimeTargetLearning, before.RuntimeTargetLearning) {
		t.Fatal("persistent storage rewrote YAML, overlays or learning")
	}
}

func TestPersistentRepairSQLiteRecordRestartAndIndependentRevocation(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc := newServiceWithStore(store)
	profile := newLifecycleProfile(t, svc, "proxies: []\nrules: [MATCH,DIRECT]\n")
	record := persistentStorageRecord(t, store, profile.ID, 2)
	seedPersistentStorage(t, store, record)
	before := cloneStateFile(store.state)
	version := store.version
	// Returned immutable record slices cannot alter accepted business state.
	record.Reviewed.Scope.Domains[0] = "changed.example"
	if store.state.RuntimePersistentRepairs.Records[0].Record.Reviewed.Scope.Domains[0] != "download.example" {
		t.Fatal("caller retained storage alias")
	}
	if err = svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer newServiceWithStore(reopened).Close()
	if reopened.version != version || !reflect.DeepEqual(reopened.state.RuntimePersistentRepairs, before.RuntimePersistentRepairs) {
		t.Fatalf("restart: version=%+v want=%+v rules=%+v want=%+v", reopened.version, version, reopened.state.RuntimePersistentRepairs, before.RuntimePersistentRepairs)
	}
	v := cloneRuntimePersistentRepairs(reopened.state.RuntimePersistentRepairs)
	if err = transitionRuntimePersistentRepair(v, 0, RuntimePersistentRepairRevoked, v.ClockUnixMS+1); err != nil {
		t.Fatal(err)
	}
	reopened.mu.Lock()
	err = reopened.mutateAndSaveLocked(func() { reopened.state.RuntimePersistentRepairs = v })
	reopened.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := reopened.coreState.Load()
	if err != nil {
		t.Fatal(err)
	}
	item := loaded.state.RuntimePersistentRepairs.Records[0]
	if item.State != RuntimePersistentRepairRevoked || item.Record.IdentitySHA256 != before.RuntimePersistentRepairs.Records[0].Record.IdentitySHA256 || item.Revision != 3 {
		t.Fatal("revoke lost immutable provenance")
	}
}

func TestPersistentRepairSchema17MigrationPreservesExactPayloadAndReceipts(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := newServiceWithStore(store)
	defer svc.Close()
	newLifecycleProfile(t, svc, "proxies: []\n")
	db := store.coreState.history.db
	preparePreEnhancementMigrationFixture(t, db)
	var before, after []byte
	if err = db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&before); err != nil {
		t.Fatal(err)
	}
	version := store.version
	if _, err = db.Exec("UPDATE core_state_meta SET state_schema=17 WHERE singleton=1"); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.coreState.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&after); err != nil {
		t.Fatal(err)
	}
	var schema int
	if err = db.QueryRow("SELECT state_schema FROM core_state_meta WHERE singleton=1").Scan(&schema); err != nil {
		t.Fatal(err)
	}
	if schema != coreStateSQLiteStorageSchema || loaded.version != version || !bytes.Equal(before, preEnhancementMigrationProjection(t, db, after)) || loaded.state.RuntimePersistentRepairs != nil || !reflect.DeepEqual(loaded.state.MutationJournal, store.state.MutationJournal) {
		t.Fatal("schema migration invented rules or rewrote prior state")
	}
}

func TestPersistentRepairConfigurationChangeAndUndoDoNotRevive(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := newServiceWithStore(store)
	defer svc.Close()
	profile := newLifecycleProfile(t, svc, "proxies: []\n")
	record := persistentStorageRecord(t, store, profile.ID, 2)
	seedPersistentStorage(t, store, record)
	original := cloneStoredProfile(store.state.Profiles[profile.ID])
	store.mu.Lock()
	err = store.mutateAndSaveLocked(func() {
		p := cloneStoredProfile(original)
		p.Profile.SourceName = "renamed.yaml"
		store.state.Profiles[profile.ID] = p
	})
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if store.state.RuntimePersistentRepairs.Records[0].State != RuntimePersistentRepairNeedsReview {
		t.Fatal("configuration change did not retire permission")
	}
	store.mu.Lock()
	err = store.mutateAndSaveLocked(func() { store.state.Profiles[profile.ID] = original })
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if store.state.RuntimePersistentRepairs.Records[0].State != RuntimePersistentRepairNeedsReview {
		t.Fatal("undo resurrected a retired rule")
	}
	v := cloneRuntimePersistentRepairs(store.state.RuntimePersistentRepairs)
	if err = transitionRuntimePersistentRepair(v, 0, RuntimePersistentRepairEnabled, v.ClockUnixMS); err == nil {
		t.Fatal("enable bypassed fresh review")
	}
	state := cloneStateFile(store.state)
	delete(state.Profiles, profile.ID)
	if err = invalidateRuntimePersistentRepairConfiguration(&state, store.version.Lineage); err != nil {
		t.Fatal(err)
	}
	if state.RuntimePersistentRepairs.Records[0].State != RuntimePersistentRepairRevoked {
		t.Fatal("deleted profile retained a rule")
	}
}

func TestPersistentRepairStorageCASValidationAndClone(t *testing.T) {
	svc := New()
	store := svc.stateStore()
	profile := newLifecycleProfile(t, svc, "proxies: []\n")
	r := persistentStorageRecord(t, store, profile.ID, 2)
	before := cloneStateFile(store.state)
	firstRevision := runtimePersistentRepairRevision(nil, store.version.Lineage)
	if err := appendRuntimePersistentRepair(&store.state, r, store.version.Lineage, firstRevision); err != nil {
		t.Fatal(err)
	}
	accepted := cloneStateFile(store.state)
	if err := appendRuntimePersistentRepair(&store.state, r, store.version.Lineage, firstRevision); !errors.Is(err, ErrRuntimePersistentRepairConflict) {
		t.Fatal("stale collection was accepted")
	}
	if !reflect.DeepEqual(accepted, store.state) {
		t.Fatal("failed CAS changed state")
	}
	if firstRevision == runtimePersistentRepairRevision(nil, "another-lineage") {
		t.Fatal("recovery reused collection revision")
	}
	clone := cloneStateFile(store.state)
	clone.RuntimePersistentRepairs.Records[0].Record.Reviewed.Scope.Domains[0] = "changed.example"
	if reflect.DeepEqual(clone.RuntimePersistentRepairs, store.state.RuntimePersistentRepairs) {
		t.Fatal("state clone aliases scope")
	}
	for name, change := range map[string]func(*runtimePersistentRepairState){
		"future-schema": func(s *runtimePersistentRepairState) { s.SchemaVersion = runtimePersistentRepairScopedStateSchema + 1 },
		"bad-record":    func(s *runtimePersistentRepairState) { s.Records[0].Record.IdentitySHA256 = "bad" },
		"duplicate":     func(s *runtimePersistentRepairState) { s.Records = append(s.Records, s.Records[0]) },
		"bad-state":     func(s *runtimePersistentRepairState) { s.Records[0].State = "installed" },
		"bad-revision":  func(s *runtimePersistentRepairState) { s.Records[0].Revision = s.Epoch + 1 },
	} {
		t.Run(name, func(t *testing.T) {
			bad := cloneStateFile(accepted)
			change(bad.RuntimePersistentRepairs)
			if err := validateRuntimePersistentRepairs(&bad); err == nil {
				t.Fatal("invalid partition accepted")
			}
		})
	}
	v := cloneRuntimePersistentRepairs(accepted.RuntimePersistentRepairs)
	v.Epoch = math.MaxUint64
	if err := transitionRuntimePersistentRepair(v, 0, RuntimePersistentRepairRevoked, v.ClockUnixMS); !errors.Is(err, ErrRuntimePersistentRepairCapacity) {
		t.Fatal("epoch wrapped")
	}
	if before.RuntimePersistentRepairs != nil {
		t.Fatal("test baseline polluted")
	}
	encoded, _ := json.Marshal(accepted.RuntimePersistentRepairs)
	if len(encoded) == 0 {
		t.Fatal("record not serializable")
	}
}

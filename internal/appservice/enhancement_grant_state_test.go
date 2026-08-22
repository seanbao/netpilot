package appservice

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

// These are format/storage fixtures only. No production confirm operation,
// native capture, executor publication or granted request is fabricated.
func enhancementFixtureRecord(t *testing.T, state stateFile, lineage, id string) model.EnhancementGrantRecord {
	t.Helper()
	rev, err := profileConfigurationRevision(state, id, lineage)
	if err != nil {
		t.Fatal(err)
	}
	no, yes := false, true
	h := "sha256:" + strings.Repeat("a", 64)
	group := model.EnhancementGrantGroupBinding{Name: "Proxy", SemanticSHA256: h, MemberSetSHA256: h}
	r := model.EnhancementGrantRecord{SchemaVersion: 1, ID: "storage-fixture-grant", Revision: state.EnhancementGrants.Epoch + 1,
		Source:      model.EnhancementGrantSource{ProfileID: id, ContentSHA256: state.Profiles[id].ContentRef.ContentSHA256, ConfigurationRevision: rev},
		Scope:       model.EnhancementGrantScope{Kind: "rule", Rule: &model.EnhancementGrantRuleBinding{RuleSpace: "main", RuleFingerprint: h, Kind: "DOMAIN", Value: "example.com", OriginalAdapterType: "group", OriginalAdapter: "Proxy", OriginalAdapterSHA256: h, OriginalGroup: &group}},
		Permissions: model.EnhancementGrantPermissions{WithinOriginalGroup: &yes, OtherGroups: []model.EnhancementGrantGroupBinding{}, DirectToProxy: &no, ProxyToDirect: &no, ActiveProbe: &no, Hedge: &no},
		Origin:      "explicit_review_confirm", ReviewSHA256: h, CreatedAtUnixMS: time.Now().UnixMilli()}
	r.IdentitySHA256 = enhancementGrantRecordSHA256(r)
	return r
}

func enhancementFixtureService(t *testing.T, disk bool) (*Service, string, string) {
	t.Helper()
	store := newMemoryStore()
	dir := ""
	if disk {
		dir = t.TempDir()
		var err error
		store, err = newFileStore(dir)
		if err != nil {
			t.Fatal(err)
		}
	}
	s := newServiceWithStore(store)
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "grant.yaml", Content: string(content)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, p.ID, dir
}

func seedEnhancementStorageFixture(t *testing.T, service *Service, id string) model.EnhancementGrantRecord {
	t.Helper()
	store := service.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	r := enhancementFixtureRecord(t, store.state, store.version.Lineage, id)
	err := store.mutateAndSaveLocked(func() {
		v := cloneEnhancementGrants(store.state.EnhancementGrants)
		v.Epoch, v.ClockUnixMS = r.Revision, r.CreatedAtUnixMS
		v.Slots = append(v.Slots, model.EnhancementGrantSlot{ProfileID: id, ScopeSHA256: enhancementGrantScopeSHA256(r.Scope), Revision: r.Revision, State: model.EnhancementGrantActive, Reason: "pure_storage_fixture_not_native_authority", ChangedAtUnixMS: r.CreatedAtUnixMS, Record: &r})
		store.state.EnhancementGrants = v
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestEnhancementGrantDesiredModelBoundariesAndDeepClone(t *testing.T) {
	s, id, _ := enhancementFixtureService(t, false)
	r := seedEnhancementStorageFixture(t, s, id)
	if err := validateEnhancementGrantRecord(r); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(*model.EnhancementGrantRecord){
		"missing_permission":  func(r *model.EnhancementGrantRecord) { r.Permissions.ProxyToDirect = nil },
		"missing_cross_list":  func(r *model.EnhancementGrantRecord) { r.Permissions.OtherGroups = nil },
		"all_rules_not_scope": func(r *model.EnhancementGrantRecord) { r.Scope.Kind = "all_rules" },
		"multiple_arms":       func(r *model.EnhancementGrantRecord) { r.Scope.Group = r.Scope.Rule.OriginalGroup },
		"implicit_origin":     func(r *model.EnhancementGrantRecord) { r.Origin = "routing_policy_adopted" },
		"duplicate_groups": func(r *model.EnhancementGrantRecord) {
			g := *r.Scope.Rule.OriginalGroup
			g.Name = "Other"
			r.Permissions.OtherGroups = []model.EnhancementGrantGroupBinding{g, g}
		},
		"invalid_sha":      func(r *model.EnhancementGrantRecord) { r.Source.ContentSHA256 = "same-name" },
		"control_value":    func(r *model.EnhancementGrantRecord) { r.Scope.Rule.Value = "example.com\nDIRECT" },
		"expired_creation": func(r *model.EnhancementGrantRecord) { r.ExpiresAtUnixMS = r.CreatedAtUnixMS },
		"noncanonical_target": func(r *model.EnhancementGrantRecord) {
			rule := *r.Scope.Rule
			r.Scope.Rule = nil
			r.Scope.Kind = "target"
			r.Scope.Target = &model.EnhancementGrantTargetBinding{Kind: "domain", Value: "Example.COM", Port: 443, Protocol: "tcp", Family: "any", Rule: rule}
		},
	}
	for name, modify := range cases {
		t.Run(name, func(t *testing.T) {
			v := cloneEnhancementGrantRecord(r)
			modify(&v)
			v.IdentitySHA256 = enhancementGrantRecordSHA256(v)
			if validateEnhancementGrantRecord(v) == nil {
				t.Fatal("invalid record accepted")
			}
		})
	}
	v := cloneEnhancementGrantRecord(r)
	v.IdentitySHA256 = "sha256:" + strings.Repeat("b", 64)
	if validateEnhancementGrantRecord(v) == nil {
		t.Fatal("changed digest accepted")
	}
	store := s.stateStore()
	before := cloneStateFile(store.state)
	clone := cloneStateFile(before)
	*clone.EnhancementGrants.Slots[0].Record.Permissions.WithinOriginalGroup = false
	clone.EnhancementGrants.Slots[0].Record.Scope.Rule.OriginalGroup.Name = "changed"
	clone.EnhancementGrants.Migration[id] = model.EnhancementMigrationReview{}
	if !*before.EnhancementGrants.Slots[0].Record.Permissions.WithinOriginalGroup || before.EnhancementGrants.Slots[0].Record.Scope.Rule.OriginalGroup.Name != "Proxy" || before.EnhancementGrants.Migration[id].State == "" {
		t.Fatal("grant deep clone shares mutable storage")
	}
	projection := coreBusinessStateV13FromState(before)
	restored := stateFromCoreBusinessStateV13(projection, coreStateDatabaseMetadata{})
	if !reflect.DeepEqual(restored.EnhancementGrants, before.EnhancementGrants) {
		t.Fatal("business mapping dropped grants")
	}
	*restored.EnhancementGrants.Slots[0].Record.Permissions.Hedge = true
	if *before.EnhancementGrants.Slots[0].Record.Permissions.Hedge || *projection.EnhancementGrants.Slots[0].Record.Permissions.Hedge {
		t.Fatal("from/to grant mappings alias")
	}
	changed := cloneStateFile(before)
	changed.EnhancementGrants.Epoch++
	if coreBusinessStateEqual(before, changed) {
		t.Fatal("epoch-only change omitted from durable equality")
	}
	changed = cloneStateFile(before)
	changed.EnhancementGrants.Slots[0].Reason = "changed"
	if coreBusinessStateEqual(before, changed) {
		t.Fatal("slot-only change omitted from durable equality")
	}
}

func TestEnhancementGrantSQLiteRoundTripAndConfigurationABA(t *testing.T) {
	s, id, dir := enhancementFixtureService(t, true)
	r := seedEnhancementStorageFixture(t, s, id)
	store := s.stateStore()
	initial := cloneEnhancementGrants(store.state.EnhancementGrants)
	lineage := store.version.Lineage
	original, _ := profileConfigurationRevision(store.state, id, lineage)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	loaded, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	s2 := newServiceWithStore(loaded)
	defer s2.Close()
	if !reflect.DeepEqual(loaded.state.EnhancementGrants, initial) {
		t.Fatal("SQLite reopen changed desired provenance")
	}
	for _, name := range []string{"different.yaml", "grant.yaml"} {
		p := loaded.state.Profiles[id]
		h := p.ContentRef.ContentSHA256
		if _, err := s2.SaveProfile(context.Background(), model.ImportProfileRequest{ProfileID: &id, ExpectedProfileContentSHA256: &h, SourceName: name, Content: p.Content}); err != nil {
			t.Fatal(err)
		}
	}
	current, _ := profileConfigurationRevision(loaded.state, id, lineage)
	slot := loaded.state.EnhancementGrants.Slots[0]
	if current != original || slot.State != model.EnhancementGrantNeedsReview || slot.Revision <= initial.Slots[0].Revision || !reflect.DeepEqual(*slot.Record, r) {
		t.Fatal("A-to-B-to-A restored authority or rewrote provenance")
	}
	if err := s2.Close(); err != nil {
		t.Fatal(err)
	}
	final, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer newServiceWithStore(final).Close()
	if final.state.EnhancementGrants.Slots[0].State != model.EnhancementGrantNeedsReview {
		t.Fatal("restart revived suspended desired record")
	}
}

func TestEnhancementGrantActiveBindingRejectsRehashedWrongConfigurationOrLineage(t *testing.T) {
	for _, subject := range []string{"configuration", "lineage"} {
		t.Run(subject, func(t *testing.T) {
			s, id, dir := enhancementFixtureService(t, true)
			seedEnhancementStorageFixture(t, s, id)
			store := s.stateStore()
			bad := cloneStateFile(store.state)
			r := bad.EnhancementGrants.Slots[0].Record
			r.Source.ConfigurationRevision = "sha256:" + strings.Repeat("c", 64)
			if subject == "lineage" {
				var err error
				r.Source.ConfigurationRevision, err = profileConfigurationRevision(bad, id, "different-lineage")
				if err != nil {
					t.Fatal(err)
				}
			}
			r.IdentitySHA256 = enhancementGrantRecordSHA256(*r)
			if validateEnhancementGrantState(&bad) != nil || validateEnhancementGrantBindings(&bad, store.version.Lineage) == nil {
				t.Fatal("digest/format validation substituted for exact configuration review")
			}
			before, version := cloneStateFile(store.state), store.version
			store.mu.Lock()
			err := store.mutateAndSaveLocked(func() { store.state.EnhancementGrants = cloneEnhancementGrants(bad.EnhancementGrants) })
			store.mu.Unlock()
			if err == nil || store.version != version || !coreBusinessStateEqual(store.state, before) {
				t.Fatal("invalid active desired binding did not roll back save")
			}
			payload, err := encodeCoreBusinessState(bad)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			db, err := sql.Open("sqlite3", filepath.Join(dir, runtimeHistoryDatabaseName))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec("UPDATE core_business_state SET payload=? WHERE singleton=1", payload); err != nil {
				t.Fatal(err)
			}
			// Without an older legitimate recovery checkpoint, the bad current
			// review must fail closed instead of being silently reactivated.
			if _, err := db.Exec("DELETE FROM core_state_recovery"); err != nil {
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			if loaded, err := newFileStore(dir); err == nil {
				_ = newServiceWithStore(loaded).Close()
				t.Fatal("schema28 load accepted stale active desired binding")
			}
		})
	}
}

func TestEnhancementGrantTransitionsTombstonesRecoveryAndLegacyWriter(t *testing.T) {
	s, id, _ := enhancementFixtureService(t, false)
	r := seedEnhancementStorageFixture(t, s, id)
	store := s.stateStore()
	state := cloneStateFile(store.state)
	lineage := store.version.Lineage
	scope := enhancementGrantScopeSHA256(r.Scope)
	collection := enhancementGrantCollectionRevision(state.EnhancementGrants, lineage)
	slot := enhancementGrantSlotRevision(state.EnhancementGrants, lineage, id, scope)
	beforeConfig, _ := profileConfigurationRevision(state, id, lineage)
	if err := transitionEnhancementGrantSlot(&state, lineage, collection, slot, id, scope, model.EnhancementGrantRevoked, "explicit_revoke", r.CreatedAtUnixMS+1); err != nil {
		t.Fatal(err)
	}
	if err := transitionEnhancementGrantSlot(&state, lineage, collection, slot, id, scope, model.EnhancementGrantActive, "revive", r.CreatedAtUnixMS+2); err == nil {
		t.Fatal("old review reactivated")
	}
	afterConfig, _ := profileConfigurationRevision(state, id, lineage)
	if beforeConfig != afterConfig {
		t.Fatal("grant transition contaminated configuration hash")
	}
	removed := cloneStateFile(state)
	removed.EnhancementGrants.Slots = []model.EnhancementGrantSlot{}
	if enhancementGrantSlotRevision(removed.EnhancementGrants, lineage, id, scope) == slot {
		t.Fatal("pruned slot revived old revision")
	}
	if enhancementGrantCollectionRevision(state.EnhancementGrants, "new-lineage") == enhancementGrantCollectionRevision(state.EnhancementGrants, lineage) {
		t.Fatal("collection lost lineage")
	}
	exhausted := cloneStateFile(state)
	exhausted.EnhancementGrants.Epoch = math.MaxUint64
	if _, err := nextEnhancementGrantEpoch(exhausted.EnhancementGrants); err == nil {
		t.Fatal("epoch wrapped")
	}
	recovered := cloneStateFile(store.state)
	if err := suspendEnhancementGrantsForRecovery(&recovered); err != nil {
		t.Fatal(err)
	}
	if recovered.EnhancementGrants.Slots[0].State != model.EnhancementGrantNeedsReview || !reflect.DeepEqual(*recovered.EnhancementGrants.Slots[0].Record, r) {
		t.Fatal("recovery did not suspend immutable provenance")
	}
	legacy := &stateStore{state: state, backend: newFileSnapshotBackend(filepath.Join(t.TempDir(), "legacy.json"))}
	if err := legacy.writeLocked(); err == nil {
		t.Fatal("legacy writer silently dropped desired grants")
	}
	missing := cloneStateFile(state)
	missing.EnhancementGrants = nil
	ensureStateMaps(&missing)
	if validateEnhancementGrantState(&missing) == nil || missing.EnhancementGrants != nil {
		t.Fatal("ensure maps masked missing schema28 state")
	}
}

func TestEnhancementGrantBoundsPrunedTombstoneAndForeignRevision(t *testing.T) {
	s, id, _ := enhancementFixtureService(t, false)
	base := cloneStateFile(s.stateStore().state)
	r := enhancementFixtureRecord(t, base, s.stateStore().version.Lineage, id)
	base.EnhancementGrants.ClockUnixMS = r.CreatedAtUnixMS
	base.EnhancementGrants.Epoch = 1000
	for i := 0; i <= maxEnhancementGrantCurrent; i++ {
		v := cloneEnhancementGrantRecord(r)
		v.ID = fmt.Sprintf("storage-only-%d", i)
		v.Revision = uint64(i + 2)
		v.Scope.Rule.Value = fmt.Sprintf("storage-%d.example", i)
		v.IdentitySHA256 = enhancementGrantRecordSHA256(v)
		base.EnhancementGrants.Slots = append(base.EnhancementGrants.Slots, model.EnhancementGrantSlot{ProfileID: id,
			ScopeSHA256: enhancementGrantScopeSHA256(v.Scope), Revision: uint64(i + 2), State: model.EnhancementGrantActive,
			Reason: "storage_bound_fixture", ChangedAtUnixMS: r.CreatedAtUnixMS, Record: &v})
		if i == maxEnhancementGrantCurrent-1 && validateEnhancementGrantBindings(&base, s.stateStore().version.Lineage) != nil {
			t.Fatal("64 bounded current records rejected")
		}
	}
	if validateEnhancementGrantState(&base) == nil {
		t.Fatal("current-record overflow accepted")
	}
	base.EnhancementGrants.Slots = []model.EnhancementGrantSlot{}
	for i := 0; i <= maxEnhancementGrantTerminal; i++ {
		base.EnhancementGrants.Slots = append(base.EnhancementGrants.Slots, model.EnhancementGrantSlot{ProfileID: id,
			ScopeSHA256: fmt.Sprintf("sha256:%064x", i+1), Revision: uint64(i + 1), State: model.EnhancementGrantRevoked,
			Reason: "bounded_history_fixture", ChangedAtUnixMS: r.CreatedAtUnixMS})
	}
	oldest := base.EnhancementGrants.Slots[0].ScopeSHA256
	lineage := s.stateStore().version.Lineage
	oldFence := enhancementGrantSlotRevision(base.EnhancementGrants, lineage, id, oldest)
	if validateEnhancementGrantState(&base) == nil {
		t.Fatal("terminal history overflow accepted")
	}
	if err := pruneEnhancementGrantHistory(base.EnhancementGrants); err != nil || len(base.EnhancementGrants.Slots) != maxEnhancementGrantTerminal ||
		base.EnhancementGrants.Epoch != 1001 || validateEnhancementGrantState(&base) != nil || oldFence == enhancementGrantSlotRevision(base.EnhancementGrants, lineage, id, oldest) {
		t.Fatal("bounded pruning lost anti-ABA tombstone floor", err)
	}
	for i := 0; i < maxEnhancementGrantGroups; i++ {
		g := *r.Scope.Rule.OriginalGroup
		g.Name = fmt.Sprintf("other-%d", i)
		r.Permissions.OtherGroups = append(r.Permissions.OtherGroups, g)
	}
	r.IdentitySHA256 = enhancementGrantRecordSHA256(r)
	if validateEnhancementGrantRecord(r) != nil {
		t.Fatal("16 explicit group bindings rejected")
	}
	g := *r.Scope.Rule.OriginalGroup
	g.Name = "overflow"
	r.Permissions.OtherGroups = append(r.Permissions.OtherGroups, g)
	r.IdentitySHA256 = enhancementGrantRecordSHA256(r)
	if validateEnhancementGrantRecord(r) == nil {
		t.Fatal("other-group overflow accepted")
	}
	r.Permissions.OtherGroups = []model.EnhancementGrantGroupBinding{}
	r.Revision = math.MaxUint64 // Immutable foreign provenance, not a local counter.
	r.IdentitySHA256 = enhancementGrantRecordSHA256(r)
	destination, destID, _ := enhancementFixtureService(t, false)
	state := cloneStateFile(destination.stateStore().state)
	epoch := state.EnhancementGrants.Epoch
	if err := restoreEnhancementInputs(&state, destID, []model.EnhancementGrantRecord{r}, r.CreatedAtUnixMS+1000); err != nil ||
		state.EnhancementGrants.Epoch != epoch+1 || state.EnhancementGrants.Slots[0].Revision != epoch+1 || state.EnhancementGrants.Slots[0].Record.Revision != math.MaxUint64 {
		t.Fatal("foreign revision moved local epoch or lost immutable provenance", err)
	}
}

func TestEnhancementGrantJournalProfileDeletionKeepsRevokedProvenance(t *testing.T) {
	s, id, dir := enhancementFixtureService(t, true)
	r := seedEnhancementStorageFixture(t, s, id)
	epoch := s.stateStore().state.EnhancementGrants.Epoch
	now := time.Now()
	command := mutationRequestForTest(t, now, 8841, CoreMutationDeleteProfile,
		model.DeleteProfileRequest{ProfileID: id, Owner: profileCatalogMutationOwnerForTest(t, s, id)})
	if out := executeMutationForTest(t, s, command, now); out.State != MutationStateCommitted {
		t.Fatal("profile deletion failed", out)
	}
	state := s.stateStore().state
	if len(state.Profiles) != 0 || len(state.EnhancementGrants.Migration) != 0 || len(state.EnhancementGrants.Slots) != 1 ||
		state.EnhancementGrants.Slots[0].State != model.EnhancementGrantRevoked || state.EnhancementGrants.Epoch <= epoch ||
		!reflect.DeepEqual(*state.EnhancementGrants.Slots[0].Record, r) {
		t.Fatal("profile deletion retained current rights or lost provenance")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer newServiceWithStore(reopened).Close()
	if !reflect.DeepEqual(state.EnhancementGrants, reopened.state.EnhancementGrants) {
		t.Fatal("profile deletion grant tombstone not durable")
	}
}

func TestEnhancementGrantPortableV3KeepsProvenancePendingAndOldFormatsNative(t *testing.T) {
	s, id, _ := enhancementFixtureService(t, false)
	r := seedEnhancementStorageFixture(t, s, id)
	backup, err := backupForProfile(s.stateStore().state, id)
	if err != nil {
		t.Fatal(err)
	}
	b, err := encodePortableProfileBackup(backup)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodePortableProfileBackup(b)
	if err != nil || decoded.Version != 3 || !reflect.DeepEqual(decoded.EnhancementInputs, []model.EnhancementGrantRecord{r}) {
		t.Fatalf("v3 roundtrip: %v", err)
	}
	destination, destID, _ := enhancementFixtureService(t, false)
	state := cloneStateFile(destination.stateStore().state)
	if err := restoreBackupConfiguration(&state, state.Profiles[destID].Profile, decoded, time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	entry := state.EnhancementGrants.Slots[0]
	if entry.ProfileID != destID || entry.State != model.EnhancementGrantImportedPendingReview || !reflect.DeepEqual(*entry.Record, r) || entry.Record.Source.ProfileID != id {
		t.Fatal("portable import rewrote original grant provenance or activated it")
	}
	epoch := state.EnhancementGrants.Epoch
	if err := restoreEnhancementInputs(&state, destID, decoded.EnhancementInputs, time.Now().Add(2*time.Second).UnixMilli()); err != nil || state.EnhancementGrants.Epoch != epoch {
		t.Fatal("identical portable input was not idempotent")
	}
	for _, version := range []uint32{1, 2} {
		old := decoded
		old.Version = version
		old.EnhancementInputs = nil
		old.RepairInputs = nil
		body, _ := encodePortableProfileBackup(old)
		if _, err := decodePortableProfileBackup(body); err != nil {
			t.Fatal(err)
		}
		old.EnhancementInputs = []model.EnhancementGrantRecord{r}
		body, _ = encodePortableProfileBackup(old)
		if _, err := decodePortableProfileBackup(body); err == nil {
			t.Fatal("old backup carried new grant fields")
		}
	}
	if bytes.Contains([]byte(state.Profiles[destID].Content), []byte("enhancement_grants")) {
		t.Fatal("grant metadata entered original YAML")
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(b, &fields)
	fields["enhancement_inputs"] = json.RawMessage(`[{"runtime_owner":"untrusted"}]`)
	bad, _ := json.Marshal(fields)
	if _, err := decodePortableProfileBackup(bad); err == nil {
		t.Fatal("runtime fields entered portable desired record")
	}
}

package appservice

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/compiler/mihomo"
	"github.com/seanbao/netpilot/internal/model"
)

func TestAppVpnScopePreservesImportedListsAndPersistsExplicitOverride(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc := newServiceWithStore(store)
	profile := saveTunnelArtifactProfile(t, svc, readTunnelArtifactFixture(t)+"\ntun:\n  include-package: [org.browser.original]\n")
	initial, err := svc.GetAppVpnScope(context.Background(), profile.ID)
	if err != nil || initial.Scope.Mode != model.AppVpnScopeInclude || !reflect.DeepEqual(initial.Scope.PackageNames, []string{"org.browser.original"}) {
		t.Fatalf("imported selection = %#v, error %v", initial, err)
	}
	before := prepareTunnelArtifactForTest(t, svc, profile.ID, store.version)
	store.mu.Lock()
	err = store.mutateAndSaveLocked(func() {
		store.state.AppVpnScopes[profile.ID] = model.AppVpnScope{Mode: model.AppVpnScopeExclude, PackageNames: []string{"org.browser.other"}}
	})
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	after := prepareTunnelArtifactForTest(t, svc, profile.ID, store.version)
	if after.ConfigHash == before.ConfigHash {
		t.Fatal("changed application capture did not change artifact identity")
	}
	decoded, err := mihomo.AppVpnScopeFromConfig(after.ConfigYAML)
	if err != nil || !reflect.DeepEqual(decoded, after.AppScope) || decoded.Mode != model.AppVpnScopeExclude {
		t.Fatalf("artifact scope = %#v / %#v, %v", decoded, after.AppScope, err)
	}
	if err := store.runtimeHistory.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.runtimeHistory.Close()
	restored, err := newServiceWithStore(reopened).GetAppVpnScope(context.Background(), profile.ID)
	if err != nil || !reflect.DeepEqual(restored.Scope, decoded) {
		t.Fatalf("restored scope = %#v, %v", restored, err)
	}
	if restored.ConfigurationRevision == initial.ConfigurationRevision {
		t.Fatal("editable revision ignored changed application scope")
	}
}

func TestAppVpnScopeCanonicalWireAndStaleRevisionFence(t *testing.T) {
	store := newMemoryStore()
	svc := newServiceWithStore(store)
	profile := saveTunnelArtifactProfile(t, svc, readTunnelArtifactFixture(t))
	current, err := svc.GetAppVpnScope(context.Background(), profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"expected_configuration_revision": current.ConfigurationRevision,
		"profile_id": profile.ID, "scope": map[string]any{"mode": "APP_VPN_SCOPE_MODE_INCLUDE", "package_names": []string{"org.browser.z", "org.browser.a"}}})
	canonical, payload, handled, err := canonicalAppVpnScopeMutationPayload(CoreMutationUpdateAppVpnScope, raw)
	if err != nil || !handled || string(canonical) != string(raw) {
		t.Fatalf("canonical receipt rewrote wire payload: %s / %s, %v", canonical, raw, err)
	}
	validated := validatedCoreMutation{typedPayload: payload}
	_, rejection, handled := applyAppVpnScopeMutationToState(&store.state, validated, store.version)
	if rejection != nil || !handled {
		t.Fatalf("apply = %#v", rejection)
	}
	if !reflect.DeepEqual(store.state.AppVpnScopes[profile.ID].PackageNames, []string{"org.browser.a", "org.browser.z"}) {
		t.Fatal("stored packages not normalized")
	}
	_, rejection, _ = applyAppVpnScopeMutationToState(&store.state, validated, store.version)
	if rejection == nil || rejection.code != "conflict" {
		t.Fatal("stale configuration revision overwrote the new selection")
	}
	for _, bad := range []string{
		`{"mode":"APP_VPN_SCOPE_MODE_INCLUDE"}`,
		`{"mode":"APP_VPN_SCOPE_MODE_ALL","package_names":["org.browser.app"]}`,
		`{"mode":"APP_VPN_SCOPE_MODE_INCLUDE","package_names":["org.browser.app","org.browser.app"]}`,
		`{"mode":"APP_VPN_SCOPE_MODE_INCLUDE","package_names":["bad package"]}`,
	} {
		request := []byte(`{"expected_configuration_revision":"` + current.ConfigurationRevision + `","profile_id":"` + profile.ID + `","scope":` + bad + `}`)
		if _, _, _, err := canonicalAppVpnScopeMutationPayload(CoreMutationUpdateAppVpnScope, request); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	all := []byte(`{"expected_configuration_revision":"` + current.ConfigurationRevision + `","profile_id":"` + profile.ID + `","scope":{"mode":"APP_VPN_SCOPE_MODE_ALL"}}`)
	canonical, _, _, err = canonicalAppVpnScopeMutationPayload(CoreMutationUpdateAppVpnScope, all)
	if err != nil || string(canonical) != string(all) {
		t.Fatal("omitted empty wire package list did not round trip")
	}
}

func TestSchema13UpgradeRetainsExactBusinessPayloadAndRollsBackFailedMigration(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.runtimeHistory.Close()
	svc := newServiceWithStore(store)
	profile := saveTunnelArtifactProfile(t, svc, readTunnelArtifactFixture(t))
	db := store.coreState.history.db
	preparePreEnhancementMigrationFixture(t, db)
	var before []byte
	if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton = 1").Scan(&before); err != nil {
		t.Fatal(err)
	}
	version := store.version
	if _, err := db.Exec("UPDATE core_state_meta SET state_schema = 13 WHERE singleton = 1"); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.coreState.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.version != version || loaded.state.Profiles[profile.ID].ContentRef != store.state.Profiles[profile.ID].ContentRef {
		t.Fatal("migration replaced existing profile or lineage")
	}
	var after []byte
	if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton = 1").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if string(before) != string(preEnhancementMigrationProjection(t, db, after)) {
		t.Fatal("schema 13 migration rewrote profile settings")
	}
	var schema int
	if err := db.QueryRow("SELECT state_schema FROM core_state_meta WHERE singleton = 1").Scan(&schema); err != nil || schema != coreStateSQLiteStorageSchema {
		t.Fatalf("schema = %d, %v", schema, err)
	}
	if _, err := db.Exec("UPDATE core_state_meta SET state_schema = 13 WHERE singleton = 1"); err != nil {
		t.Fatal(err)
	}
	// A broken payload fails inside the migration transaction, preserving both
	// the previous schema marker and payload for recovery instead of clearing.
	if _, err := db.Exec("UPDATE core_business_state SET payload = ? WHERE singleton = 1", []byte(`{"broken":true}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.coreState.Load(); err == nil {
		t.Fatal("corrupt prior projection migrated")
	}
	if err := db.QueryRow("SELECT state_schema FROM core_state_meta WHERE singleton = 1").Scan(&schema); err != nil || schema != 13 {
		t.Fatalf("failed migration changed schema: %d, %v", schema, err)
	}
	if !strings.Contains(string(before), profile.ID) {
		t.Fatal("fixture had no actual profile")
	}
}

func TestSchema13TombstoneRemainsAuthoritativeAcrossUpgrade(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	profile := saveTunnelArtifactProfile(t, newServiceWithStore(store), readTunnelArtifactFixture(t))
	ref := store.state.RuntimeHistoryRef
	preparePreEnhancementMigrationFixture(t, store.coreState.history.db)
	if _, err := store.coreState.history.db.Exec("UPDATE core_state_meta SET state_schema = 13"); err != nil {
		t.Fatal(err)
	}
	if err := store.runtimeHistory.Close(); err != nil {
		t.Fatal(err)
	}
	old, _ := json.Marshal(coreStateTombstone{SchemaVersion: 13, Storage: coreStateTombstoneStorage, DatabaseID: ref.DatabaseID})
	if err := os.WriteFile(filepath.Join(dir, stateFileName), old, 0600); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.state.Profiles[profile.ID].Profile == nil {
		t.Fatal("upgrade lost profile")
	}
	if err := reopened.runtimeHistory.Close(); err != nil {
		t.Fatal(err)
	}
	witness, err := inspectCoreStateTombstone(dir)
	if err != nil || witness == nil || witness.SchemaVersion != coreStateSQLiteStorageSchema || witness.DatabaseID != ref.DatabaseID {
		t.Fatalf("upgraded witness = %#v, %v", witness, err)
	}
	// Simulate an old installation with a lost DB; it must fail before creating
	// a new empty authority, even if the tombstone predates this executable.
	if err := os.WriteFile(filepath.Join(dir, stateFileName), old, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, runtimeHistoryDatabaseName)); err != nil {
		t.Fatal(err)
	}
	if _, err := newFileStore(dir); err == nil {
		t.Fatal("schema 13 witness allowed a missing DB to be replaced")
	}
}

package appservice

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

func TestSchema12RoutingPoliciesMigrateToExactCustomMigrationRequiredBundles(t *testing.T) {
	profileID := "profile-a"
	profileHash := "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	legacyPolicy := model.RuntimePolicy{
		ProfileID:        profileID,
		Enabled:          false,
		CandidatePaths:   []model.PathRef{{Type: "proxy_group", Name: "Proxy"}, {Type: "direct"}},
		Strategy:         "manual_order",
		LogLevel:         "debug",
		CacheTTLSeconds:  123,
		SuspectThreshold: 7,
		ProbeTimeoutMS:   456,
		ProbeExpected:    "204",
		BandwidthBytes:   789,
	}
	legacy := coreBusinessStateFile{
		LastProfileID: profileID,
		Profiles: map[string]storedProfile{
			profileID: {
				Profile: &model.Profile{
					ID:               profileID,
					ContentSHA256:    profileHash,
					ContentSizeBytes: 12,
					ProxyGroups:      []model.ProxyGroup{{Name: "Proxy"}},
				},
				ContentRef: model.ProfileContentDescriptor{ContentSHA256: profileHash, ContentSizeBytes: 12},
			},
		},
		RuntimePolicy: map[string]model.RuntimePolicy{profileID: legacyPolicy},
	}
	before := cloneCoreBusinessStateFileForPolicyMigrationTest(legacy)

	migrated, err := migrateCoreBusinessState12To13(legacy)
	if err != nil {
		t.Fatalf("migrate schema 12 business state: %v", err)
	}
	if !reflect.DeepEqual(legacy, before) {
		t.Fatal("schema migration mutated its decoded schema-12 input")
	}
	if migrated.RuntimePolicy != nil {
		t.Fatalf("schema-13 projection retained legacy runtime_policy writer: %#v", migrated.RuntimePolicy)
	}
	bundle, ok := migrated.RoutingPolicy[profileID]
	if !ok || bundle.ProfileID != profileID || bundle.Mode != model.RoutingPolicyModeCustom ||
		bundle.BuiltIn != nil || !reflect.DeepEqual(bundle.RuntimePolicy, legacyPolicy) ||
		bundle.DynamicRulesEnabled != nil || bundle.PolicySHA256 != "" ||
		bundle.ResolvedProfileContentSHA256 != profileHash ||
		bundle.Compatibility != model.RoutingPolicyCompatibilityMigrationRequired ||
		bundle.MigrationState != model.RoutingPolicyMigrationLegacyHostPreferenceNeeded {
		t.Fatalf("migrated bundle = %#v", bundle)
	}
	if migrated.RoutingPolicyAuthority.Version != 1 ||
		migrated.RoutingPolicyAuthority.MigrationState != model.RoutingPolicyMigrationLegacyHostPreferenceNeeded ||
		migrated.RoutingPolicyAuthority.AdoptionWitnessSHA256 != "" ||
		migrated.RoutingPolicyAuthority.AdoptedCoreStateVersion != nil {
		t.Fatalf("migrated authority = %#v", migrated.RoutingPolicyAuthority)
	}

	encoded, err := encodeCoreBusinessStateV13(migrated)
	if err != nil {
		t.Fatalf("encode schema-13 business state: %v", err)
	}
	var topLevel map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &topLevel); err != nil {
		t.Fatalf("decode schema-13 top-level fields: %v", err)
	}
	if topLevel["runtime_policy"] != nil ||
		!bytes.Contains(encoded, []byte(`"routing_policy"`)) ||
		!bytes.Contains(encoded, []byte(`"routing_policy_authority"`)) {
		t.Fatalf("schema-13 payload retained a legacy writer or omitted authority: %s", encoded)
	}
	decoded, err := decodeCoreBusinessStateV13(encoded)
	if err != nil {
		t.Fatalf("decode schema-13 business state: %v", err)
	}
	if !reflect.DeepEqual(decoded, migrated) {
		t.Fatalf("schema-13 round trip = %#v, want %#v", decoded, migrated)
	}
	corrupt := append(append([]byte(nil), encoded[:len(encoded)-1]...), []byte(`,"unknown":true}`)...)
	if _, err := decodeCoreBusinessStateV13(corrupt); err == nil {
		t.Fatal("schema-13 decoder accepted an unknown field")
	}
}

func cloneCoreBusinessStateFileForPolicyMigrationTest(value coreBusinessStateFile) coreBusinessStateFile {
	state := stateFromCoreBusinessState(value, coreStateDatabaseMetadata{})
	clone := cloneStateFile(state)
	return coreBusinessStateFromState(clone)
}

func TestOpeningSchema12SQLiteMigratesPolicyAuthorityAtomicallyAndIdempotently(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("create schema-13 store: %v", err)
	}
	service := newServiceWithStore(store)
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	profile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "schema-12.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	store.mu.Lock()
	snapshot := cloneStateFile(store.state)
	version := store.version
	legacyPolicy := cloneRuntimePolicy(store.state.RuntimePolicy[profile.ID])
	store.mu.Unlock()
	legacyPayload, err := json.Marshal(coreBusinessStateFromState(snapshot))
	if err != nil {
		t.Fatalf("encode schema-12 payload: %v", err)
	}
	if err := service.Close(); err != nil {
		t.Fatalf("close seed store: %v", err)
	}

	databasePath := filepath.Join(dataDir, runtimeHistoryDatabaseName)
	database, err := sql.Open("sqlite3", databasePath)
	if err != nil {
		t.Fatalf("open SQLite fixture: %v", err)
	}
	if _, err := database.Exec(
		"UPDATE core_business_state SET payload = ? WHERE singleton = 1",
		legacyPayload,
	); err != nil {
		t.Fatalf("install schema-12 business payload: %v", err)
	}
	if _, err := database.Exec(
		"UPDATE core_state_meta SET state_schema = ? WHERE singleton = 1",
		legacyCoreStateSQLiteStorageSchema,
	); err != nil {
		t.Fatalf("install schema-12 metadata: %v", err)
	}
	if _, err := database.Exec("DELETE FROM core_state_recovery"); err != nil {
		t.Fatalf("clear recovery fixture: %v", err)
	}
	if err := database.Close(); err != nil {
		t.Fatalf("close SQLite fixture: %v", err)
	}
	legacyTombstone := coreStateTombstone{
		SchemaVersion: legacyCoreStateSQLiteStorageSchema,
		Storage:       coreStateTombstoneStorage,
		DatabaseID:    snapshot.RuntimeHistoryRef.DatabaseID,
	}
	tombstoneBytes, err := json.Marshal(legacyTombstone)
	if err != nil {
		t.Fatalf("encode schema-12 tombstone: %v", err)
	}
	if err := atomicWriteFile(
		filepath.Join(dataDir, stateFileName),
		append(tombstoneBytes, '\n'),
		0o600,
	); err != nil {
		t.Fatalf("install schema-12 tombstone: %v", err)
	}

	migrated, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("open schema-12 store: %v", err)
	}
	if migrated.version != version {
		t.Fatalf("schema migration changed StateVersion from %#v to %#v", version, migrated.version)
	}
	bundle := migrated.state.RoutingPolicy[profile.ID]
	if !reflect.DeepEqual(bundle.RuntimePolicy, legacyPolicy) ||
		bundle.Mode != model.RoutingPolicyModeCustom || bundle.DynamicRulesEnabled != nil ||
		bundle.PolicySHA256 != "" ||
		bundle.Compatibility != model.RoutingPolicyCompatibilityMigrationRequired ||
		bundle.MigrationState != model.RoutingPolicyMigrationLegacyHostPreferenceNeeded {
		t.Fatalf("live migrated bundle = %#v", bundle)
	}
	metadata, err := readCoreStateMetadata(migrated.runtimeHistory.(*sqliteRuntimeHistoryStore).db)
	if err != nil || metadata.stateSchema != coreStateSQLiteStorageSchema {
		t.Fatalf("migrated metadata = %#v error %v", metadata, err)
	}
	if err := newServiceWithStore(migrated).Close(); err != nil {
		t.Fatalf("close migrated store: %v", err)
	}
	reopened, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reopen migrated store: %v", err)
	}
	if reopened.version != version || !reflect.DeepEqual(reopened.state.RoutingPolicy[profile.ID], bundle) {
		t.Fatalf("idempotent reopen changed state: version %#v bundle %#v", reopened.version, reopened.state.RoutingPolicy[profile.ID])
	}
	if err := newServiceWithStore(reopened).Close(); err != nil {
		t.Fatalf("close reopened store: %v", err)
	}
}

func TestRoutingPolicySchemaRejectsCorruptAuthorityVariants(t *testing.T) {
	legacy := coreBusinessStateFile{
		Profiles:      map[string]storedProfile{},
		RuntimePolicy: map[string]model.RuntimePolicy{},
	}
	valid, err := migrateCoreBusinessState12To13(legacy)
	if err != nil {
		t.Fatalf("migrate empty legacy state: %v", err)
	}
	variants := []coreBusinessStateFileV13{
		func() coreBusinessStateFileV13 {
			value := valid
			value.RuntimePolicy = map[string]model.RuntimePolicy{}
			return value
		}(),
		func() coreBusinessStateFileV13 {
			value := valid
			value.RoutingPolicy = nil
			return value
		}(),
		func() coreBusinessStateFileV13 {
			value := valid
			value.RoutingPolicyAuthority.Version = 2
			return value
		}(),
		func() coreBusinessStateFileV13 {
			value := valid
			value.RoutingPolicyAuthority.MigrationState = model.RoutingPolicyMigrationNotRequired
			return value
		}(),
		func() coreBusinessStateFileV13 {
			value := valid
			value.RoutingPolicyAuthority.AdoptionWitnessSHA256 = "sha256:" + strings.Repeat("1", 64)
			return value
		}(),
		func() coreBusinessStateFileV13 {
			value := valid
			value.RoutingPolicy["orphan"] = model.RoutingPolicyBundle{ProfileID: "orphan"}
			return value
		}(),
		func() coreBusinessStateFileV13 {
			value := valid
			value.RoutingPolicyAuthority.MigrationState = model.RoutingPolicyMigrationAdopted
			return value
		}(),
	}
	for index, variant := range variants {
		if err := validateCoreBusinessStateV13(variant); err == nil {
			t.Fatalf("corrupt schema-13 authority variant %d succeeded", index)
		}
	}

	metadata := coreStateDatabaseMetadata{
		stateSchema: coreStateSQLiteStorageSchema + 1,
		reference: runtimeHistoryReference{
			SchemaVersion: runtimeHistoryStorageSchema,
			DatabaseID:    "runtime_history_11111111111111111111111111111111",
		},
		version:                   model.StateVersion{Lineage: "s1:" + strings.Repeat("2", 32), Generation: 1},
		mutationJournalGeneration: 1,
	}
	if err := validateCoreStateMetadataForLoad(metadata); err == nil ||
		!strings.Contains(err.Error(), "future") {
		t.Fatalf("future Core metadata error = %v", err)
	}
	metadata.stateSchema = 1
	if err := validateCoreStateMetadataForLoad(metadata); err == nil {
		t.Fatal("obsolete Core metadata schema succeeded")
	}
}

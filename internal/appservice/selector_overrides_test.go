package appservice

import (
	"bytes"
	"context"
	"database/sql"
	"math"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

const selectorProfileYAML = `profile: {store-selected: true}
proxy-groups:
  - {name: Z, type: select, proxies: [DIRECT, REJECT], default-selected: ' DIRECT '}
  - {name: A, type: select, proxies: [DIRECT, REJECT]}
  - {name: Automatic, type: url-test, proxies: [DIRECT]}
rules: ['MATCH,Z']
`

func TestSelectorOverridesDurableCASAndImmutableArtifacts(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc := newServiceWithStore(store)
	t.Cleanup(func() { _ = svc.Close() })
	profile := saveTunnelArtifactProfile(t, svc, selectorProfileYAML)
	other := saveTunnelArtifactProfile(t, svc, selectorProfileYAML)
	before := runtimeConfigForMutationTest(t, svc, profile.ID)
	if before.SelectorOverrides != nil || profile.ProxyGroups[0].DefaultSelected != "DIRECT" ||
		!reflect.DeepEqual(profile.ProxyGroups[0].Proxies, []string{"DIRECT", "REJECT"}) {
		t.Fatalf("fresh profile defaults or override baseline are wrong: %+v", profile.ProxyGroups)
	}
	artifact := func(version model.StateVersion, smartRouting bool) *model.PrepareTunnelArtifactResult {
		t.Helper()
		result, err := svc.PrepareTunnelArtifact(ctx, model.PrepareTunnelArtifactRequest{
			ProfileID: profile.ID, MinimumStateVersion: version, Target: model.TunnelArtifactTargetMihomo,
			HostExecutionCapability: testTunnelArtifactHostExecutionCapability(), SmartRouting: &smartRouting,
		})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	baseline := artifact(before.StateVersion, false)
	smartBaseline := artifact(before.StateVersion, true)
	now := time.Now()
	command := func(nonce int, revision uint64, payload setSelectorGroupSelectionPayload) CoreMutationExecuteRequest {
		t.Helper()
		payload.ProfileID = profile.ID
		payload.ExpectedConfigurationRevision = before.ConfigurationRevision
		payload.ExpectedControlRevision = &revision
		return mutationRequestForTest(t, now, nonce, CoreMutationSetSelectorGroupSelection, payload)
	}
	first := command(16601, 0, setSelectorGroupSelectionPayload{Select: &selectorGroupSelect{GroupName: "Z", MemberName: "REJECT"}})
	firstOutcome := executeMutationForTest(t, svc, first, now)
	closeExisting := true
	second := command(16602, 1, setSelectorGroupSelectionPayload{Select: &selectorGroupSelect{GroupName: "A", MemberName: "DIRECT"}, CloseExistingConnections: &closeExisting})
	secondOutcome := executeMutationForTest(t, svc, second, now)
	if firstOutcome.State != MutationStateCommitted || firstOutcome.SelectorGroupSelection == nil || firstOutcome.SelectorGroupSelection.ControlRevision != 1 ||
		secondOutcome.State != MutationStateCommitted || secondOutcome.SelectorGroupSelection == nil || secondOutcome.SelectorGroupSelection.ControlRevision != 2 ||
		!secondOutcome.SelectorGroupSelection.CloseExistingConnections {
		t.Fatalf("selector receipts: first=%+v second=%+v", firstOutcome, secondOutcome)
	}
	after := runtimeConfigForMutationTest(t, svc, profile.ID)
	want := []model.SelectorGroupSelection{{GroupName: "A", SelectedMember: "DIRECT"}, {GroupName: "Z", SelectedMember: "REJECT"}}
	if after.ConfigurationRevision != before.ConfigurationRevision || after.StateVersion != secondOutcome.StateVersion ||
		after.SelectorOverrides.ControlRevision != 2 || !reflect.DeepEqual(after.SelectorOverrides.Selections, want) {
		t.Fatalf("selector snapshot is miscorrelated: %+v", after.SelectorOverrides)
	}
	after.SelectorOverrides.Selections[0].SelectedMember = "changed read copy"
	if !reflect.DeepEqual(runtimeConfigForMutationTest(t, svc, profile.ID).SelectorOverrides.Selections, want) ||
		runtimeConfigForMutationTest(t, svc, other.ID).SelectorOverrides != nil {
		t.Fatal("selector projection aliased Core state or leaked into a different profile")
	}
	for i, original := range []*model.PrepareTunnelArtifactResult{baseline, smartBaseline} {
		compiled := artifact(after.StateVersion, i == 1)
		if compiled.ConfigHash != original.ConfigHash || compiled.ConfigYAML != original.ConfigYAML {
			t.Fatalf("selector overlay changed artifact bytes: %s vs %s", compiled.ConfigHash, original.ConfigHash)
		}
	}
	if stored := store.state.Profiles[profile.ID]; stored.Content != selectorProfileYAML || stored.ContentRef.ContentSHA256 != profile.ContentSHA256 {
		t.Fatal("selector overlay changed immutable profile bytes or SHA-256")
	}
	reset := command(16603, 2, setSelectorGroupSelectionPayload{ResetGroup: &selectorGroupReset{GroupName: "Z"}})
	cleared := executeMutationForTest(t, svc, reset, now)
	if snapshot := runtimeConfigForMutationTest(t, svc, profile.ID).SelectorOverrides; cleared.State != MutationStateCommitted ||
		snapshot.ControlRevision != 3 || !reflect.DeepEqual(snapshot.Selections, want[:1]) {
		t.Fatalf("group reset cleared the wrong entries: %+v", snapshot)
	}
	for i := uint64(3); i < 5; i++ {
		resetAll := command(16610+int(i), i, setSelectorGroupSelectionPayload{ResetAll: &struct{}{}})
		outcome := executeMutationForTest(t, svc, resetAll, now)
		if outcome.State != MutationStateCommitted || outcome.SelectorGroupSelection.ControlRevision != i+1 {
			t.Fatalf("reset all did not advance the fence: %+v", outcome)
		}
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc = newServiceWithStore(reopened)
	if snapshot := runtimeConfigForMutationTest(t, svc, profile.ID).SelectorOverrides; snapshot == nil || snapshot.ControlRevision != 5 || len(snapshot.Selections) != 0 {
		t.Fatalf("reset tombstone was lost on reopen: %+v", snapshot)
	}
	wantReplay := *firstOutcome
	wantReplay.Replayed = true
	if replay := executeMutationForTest(t, svc, first, now); !reflect.DeepEqual(replay, &wantReplay) {
		t.Fatalf("old mutation did not replay its exact commit: %+v", replay)
	}
	stale := command(16620, 0, setSelectorGroupSelectionPayload{Select: &selectorGroupSelect{GroupName: "Z", MemberName: "REJECT"}})
	if rejected := executeMutationForTest(t, svc, stale, now); rejected.State != MutationStateRejectedTerminal || rejected.ErrorCode != "conflict" {
		t.Fatalf("reset allowed stale initial CAS: %+v", rejected)
	}
}

func TestSelectorOverridesValidateStaticMembersAndPruneOnProfileUpdate(t *testing.T) {
	ctx := context.Background()
	const input = `proxy-providers:
  Demo: {type: inline, payload: []}
proxy-groups:
  - {name: Removed, type: select, proxies: [DIRECT]}
  - {name: Static, type: SeLeCt, proxies: [DIRECT, REJECT], include-all: false}
  - {name: ChangedType, type: select, proxies: [DIRECT]}
  - {name: Provider, type: select, proxies: [DIRECT], use: [Demo]}
  - {name: All, type: select, proxies: [DIRECT], include-all: true}
  - {name: AllProxies, type: select, proxies: [DIRECT], include-all-proxies: true}
  - {name: AllProviders, type: select, proxies: [DIRECT], include-all-providers: true}
  - {name: Automatic, type: url-test, proxies: [DIRECT]}
rules: ['MATCH,DIRECT']
`
	const replacement = `proxy-groups:
  - {name: Static, type: select, proxies: [DIRECT]}
  - {name: ChangedType, type: fallback, proxies: [DIRECT]}
  - {name: Provider, type: select, include-all-providers: true}
rules: ['MATCH,DIRECT']
`
	svc := New()
	defer svc.Close()
	profile := saveTunnelArtifactProfile(t, svc, input)
	baseline := runtimeConfigForMutationTest(t, svc, profile.ID)
	now := time.Now()
	selectMember := func(nonce int, expected uint64, group, member string) *CoreMutationOutcome {
		t.Helper()
		return executeMutationForTest(t, svc, mutationRequestForTest(t, now, nonce, CoreMutationSetSelectorGroupSelection, setSelectorGroupSelectionPayload{
			ProfileID: profile.ID, ExpectedConfigurationRevision: baseline.ConfigurationRevision, ExpectedControlRevision: &expected,
			Select: &selectorGroupSelect{GroupName: group, MemberName: member},
		}), now)
	}
	for index, group := range []string{"missing", "Automatic", "Static"} {
		if rejected := selectMember(16701+index, 0, group, "unknown"); rejected.State != MutationStateRejectedTerminal || rejected.ErrorCode != "invalid_argument" {
			t.Fatalf("invalid selection in %s was accepted: %+v", group, rejected)
		}
	}
	for index, selection := range []selectorGroupSelect{
		{GroupName: "Removed", MemberName: "DIRECT"}, {GroupName: "Static", MemberName: "REJECT"}, {GroupName: "ChangedType", MemberName: "DIRECT"},
		{GroupName: "Provider", MemberName: "provider-member"}, {GroupName: "All", MemberName: "dynamic"},
		{GroupName: "AllProxies", MemberName: "dynamic"}, {GroupName: "AllProviders", MemberName: "dynamic"},
	} {
		if committed := selectMember(16710+index, uint64(index), selection.GroupName, selection.MemberName); committed.State != MutationStateCommitted {
			t.Fatalf("valid selection in %s was rejected: %+v", selection.GroupName, committed)
		}
	}
	_, err := svc.SaveProfile(ctx, model.ImportProfileRequest{ProfileID: &profile.ID, SourceName: profile.SourceName, Content: replacement, ExpectedProfileContentSHA256: &profile.ContentSHA256})
	if err != nil {
		t.Fatal(err)
	}
	after := runtimeConfigForMutationTest(t, svc, profile.ID)
	want := []model.SelectorGroupSelection{{GroupName: "Provider", SelectedMember: "provider-member"}}
	if after.SelectorOverrides.ControlRevision != 8 || !reflect.DeepEqual(after.SelectorOverrides.Selections, want) {
		t.Fatalf("changed profile did not prune vanished groups, nonselectors and missing static members: %+v", after.SelectorOverrides)
	}
	if rejected := selectMember(16720, 8, "Provider", "candidate"); rejected.ErrorCode != "conflict" {
		t.Fatalf("stale configuration CAS accepted: %+v", rejected)
	}
}

func TestSelectorOverridesPersistAnActualProviderMember(t *testing.T) {
	svc := New()
	t.Cleanup(func() { _ = svc.Close() })
	profile := saveTunnelArtifactProfile(t, svc, `proxy-providers:
  Demo:
    type: inline
    payload:
      - {name: ProviderEdge, type: socks5, server: 127.0.0.1, port: 9}
proxy-groups:
  - {name: ProviderOnly, type: select, use: [Demo]}
  - {name: Mixed, type: select, use: [Demo], proxies: [DIRECT]}
rules: ['MATCH,ProviderOnly']
`)
	before := runtimeConfigForMutationTest(t, svc, profile.ID)
	now := time.Now()
	for i, group := range []string{"ProviderOnly", "Mixed"} {
		revision := uint64(i)
		result := executeMutationForTest(t, svc, mutationRequestForTest(t, now, 16750+i, CoreMutationSetSelectorGroupSelection,
			setSelectorGroupSelectionPayload{ProfileID: profile.ID, ExpectedConfigurationRevision: before.ConfigurationRevision,
				ExpectedControlRevision: &revision, Select: &selectorGroupSelect{GroupName: group, MemberName: "ProviderEdge"}}), now)
		if result.State != MutationStateCommitted {
			t.Fatalf("%s provider selection was denied: %+v", group, result)
		}
	}
	after := runtimeConfigForMutationTest(t, svc, profile.ID)
	want := []model.SelectorGroupSelection{{GroupName: "Mixed", SelectedMember: "ProviderEdge"}, {GroupName: "ProviderOnly", SelectedMember: "ProviderEdge"}}
	if after.ConfigurationRevision != before.ConfigurationRevision || after.SelectorOverrides.ControlRevision != 2 ||
		!reflect.DeepEqual(after.SelectorOverrides.Selections, want) {
		t.Fatalf("provider choices did not commit independently of the profile: %+v", after.SelectorOverrides)
	}
}

func TestSelectorOverridesPauseOnlyTheManuallySelectedGroupGrant(t *testing.T) {
	svc := New()
	t.Cleanup(func() { _ = svc.Close() })
	profile := saveTunnelArtifactProfile(t, svc, selectorProfileYAML)
	store := svc.stateStore()
	store.mu.Lock()
	err := store.mutateAndSaveLocked(func() {
		for _, name := range []string{"Z", "A"} {
			record := enhancementFixtureRecord(t, store.state, store.version.Lineage, profile.ID)
			group := *record.Scope.Rule.OriginalGroup
			group.Name = name
			record.ID += "-" + name
			record.Scope = model.EnhancementGrantScope{Kind: "group", Group: &group}
			record.IdentitySHA256 = enhancementGrantRecordSHA256(record)
			collection := store.state.EnhancementGrants
			collection.Epoch, collection.ClockUnixMS = record.Revision, record.CreatedAtUnixMS
			collection.Slots = append(collection.Slots, model.EnhancementGrantSlot{
				ProfileID: profile.ID, ScopeSHA256: enhancementGrantScopeSHA256(record.Scope),
				Revision: record.Revision, State: model.EnhancementGrantActive, Reason: "saved_fixture",
				ChangedAtUnixMS: record.CreatedAtUnixMS, Record: &record,
			})
		}
	})
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	read := func() map[string]model.EnhancementGrantSlot {
		t.Helper()
		grants, err := svc.ReadEnhancementGrants(t.Context(), profile.ID)
		if err != nil {
			t.Fatal(err)
		}
		byGroup := make(map[string]model.EnhancementGrantSlot)
		for _, slot := range grants.Slots {
			byGroup[slot.Record.Scope.Group.Name] = slot
		}
		return byGroup
	}
	before := read()
	config := runtimeConfigForMutationTest(t, svc, profile.ID)
	now := time.Now()
	revision := uint64(0)
	command := setSelectorGroupSelectionPayload{ProfileID: profile.ID, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedControlRevision: &revision, Select: &selectorGroupSelect{GroupName: "Z", MemberName: "DIRECT"}}
	if outcome := executeMutationForTest(t, svc, mutationRequestForTest(t, now, 16650, CoreMutationSetSelectorGroupSelection, command), now); outcome.State != MutationStateCommitted {
		t.Fatalf("manual choice did not commit: %+v", outcome)
	}
	after := read()
	if after["Z"].State != model.EnhancementGrantNeedsReview || after["Z"].Revision <= before["Z"].Revision ||
		!reflect.DeepEqual(after["Z"].Record, before["Z"].Record) || !reflect.DeepEqual(after["A"], before["A"]) {
		t.Fatal("selection did not preserve the matching record and pause only its grant")
	}
	revision++
	command.Select, command.ResetGroup = nil, &selectorGroupReset{GroupName: "Z"}
	if outcome := executeMutationForTest(t, svc, mutationRequestForTest(t, now, 16651, CoreMutationSetSelectorGroupSelection, command), now); outcome.State != MutationStateCommitted {
		t.Fatalf("reset did not commit: %+v", outcome)
	}
	if !reflect.DeepEqual(read(), after) {
		t.Fatal("reset revived or rewrote saved grants")
	}
}

func TestSelectorOverrideResetsPauseOnlyGrantsForClearedGroups(t *testing.T) {
	for _, resetAll := range []bool{false, true} {
		name := "group"
		if resetAll {
			name = "all"
		}
		t.Run(name, func(t *testing.T) {
			svc := New()
			t.Cleanup(func() { _ = svc.Close() })
			profile := saveTunnelArtifactProfile(t, svc, selectorProfileYAML)
			store := svc.stateStore()
			store.mu.Lock()
			err := store.mutateAndSaveLocked(func() {
				stored := store.state.Profiles[profile.ID]
				stored.SelectorOverrides = &storedSelectorOverrides{Revision: 1, Selections: map[string]string{"Z": "DIRECT"}}
				store.state.Profiles[profile.ID] = stored
				collection := store.state.EnhancementGrants
				for _, name := range []string{"A", "Z"} {
					record := enhancementFixtureRecord(t, store.state, store.version.Lineage, profile.ID)
					group := *record.Scope.Rule.OriginalGroup
					group.Name = name
					record.ID += "-" + name
					record.Scope = model.EnhancementGrantScope{Kind: "group", Group: &group}
					record.IdentitySHA256 = enhancementGrantRecordSHA256(record)
					collection.Epoch, collection.ClockUnixMS = record.Revision, record.CreatedAtUnixMS
					collection.Slots = append(collection.Slots, model.EnhancementGrantSlot{
						ProfileID: profile.ID, ScopeSHA256: enhancementGrantScopeSHA256(record.Scope),
						Revision: record.Revision, State: model.EnhancementGrantActive, Reason: "saved_fixture",
						ChangedAtUnixMS: record.CreatedAtUnixMS, Record: &record,
					})
				}
			})
			store.mu.Unlock()
			if err != nil {
				t.Fatal(err)
			}
			config := runtimeConfigForMutationTest(t, svc, profile.ID)
			revision := uint64(1)
			command := setSelectorGroupSelectionPayload{ProfileID: profile.ID, ExpectedConfigurationRevision: config.ConfigurationRevision,
				ExpectedControlRevision: &revision, ResetGroup: &selectorGroupReset{GroupName: "Z"}}
			if resetAll {
				command.ResetGroup, command.ResetAll = nil, &struct{}{}
			}
			now := time.Now()
			if outcome := executeMutationForTest(t, svc, mutationRequestForTest(t, now, 16652, CoreMutationSetSelectorGroupSelection, command), now); outcome.State != MutationStateCommitted {
				t.Fatalf("reset did not commit: %+v", outcome)
			}
			grants, err := svc.ReadEnhancementGrants(t.Context(), profile.ID)
			if err != nil || len(grants.Slots) != 2 {
				t.Fatalf("reset lost saved grants: %+v, %v", grants, err)
			}
			for _, slot := range grants.Slots {
				name := slot.Record.Scope.Group.Name
				if name == "Z" && (slot.State != model.EnhancementGrantNeedsReview || slot.Reason != "selector_selection_changed") ||
					name == "A" && slot.State != model.EnhancementGrantActive {
					t.Fatalf("reset affected the wrong grant: %+v", slot)
				}
			}
		})
	}
}

func TestSelectorOverrideSQLiteFailureLeavesNoPartialUpdate(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := newServiceWithStore(store)
	defer svc.Close()
	profile := saveTunnelArtifactProfile(t, svc, selectorProfileYAML)
	initial := runtimeConfigForMutationTest(t, svc, profile.ID)
	now := time.Now()
	revision := uint64(0)
	payload := setSelectorGroupSelectionPayload{ProfileID: profile.ID, ExpectedConfigurationRevision: initial.ConfigurationRevision,
		ExpectedControlRevision: &revision, Select: &selectorGroupSelect{GroupName: "Z", MemberName: "REJECT"}}
	command := mutationRequestForTest(t, now, 16801, CoreMutationSetSelectorGroupSelection, payload)
	db := store.coreState.history.db
	if _, err := db.Exec("CREATE TRIGGER fail_selector_write BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT, 'injected selector failure'); END"); err != nil {
		t.Fatal(err)
	}
	if outcome, err := svc.executeCoreMutationAt(context.Background(), command, now); err == nil && outcome.State == MutationStateCommitted {
		t.Fatal("failed write claimed a commit")
	}
	if after := runtimeConfigForMutationTest(t, svc, profile.ID); after.SelectorOverrides != nil {
		t.Fatal("failed transaction exposed a selector override")
	}
	if _, err := db.Exec("DROP TRIGGER fail_selector_write"); err != nil {
		t.Fatal(err)
	}
	if outcome := executeMutationForTest(t, svc, command, now); outcome.State != MutationStateCommitted || outcome.SelectorGroupSelection.ControlRevision != 1 {
		t.Fatalf("same reference did not recover exactly once: %+v", outcome)
	}
	candidate := cloneStateFile(store.state)
	stored := candidate.Profiles[profile.ID]
	stored.SelectorOverrides.Revision = math.MaxUint64
	revision = math.MaxUint64
	if _, rejection := applySetSelectorGroupSelection(&candidate, payload, store.version, time.Now()); rejection == nil || rejection.code != "failed_precondition" {
		t.Fatalf("exhausted revision wrapped: %+v", rejection)
	}
}

func TestSelectorOverridesSchema29ToCurrentPreservesBusinessRecoveryAndReceipts(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc := newServiceWithStore(store)
	profile := saveTunnelArtifactProfile(t, svc, selectorProfileYAML)
	// Schema 29 projected members but never imported the YAML default.
	store.mu.Lock()
	err = store.mutateAndSaveLocked(func() {
		store.state.Profiles[profile.ID].Profile.ProxyGroups[0].DefaultSelected = ""
	})
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	rename := mutationRequestForTest(t, now, 16901, CoreMutationRenameProfile, model.RenameProfileRequest{
		ProfileID: profile.ID, SourceName: "renamed.yaml", Owner: profileCatalogMutationOwnerForTest(t, svc, profile.ID),
	})
	receipt := executeMutationForTest(t, svc, rename, now)
	if receipt.State != MutationStateCommitted {
		t.Fatalf("could not seed existing journal: %+v", receipt)
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	_, original, recovery := readEnhancementSchemaRows(t, dir)
	db, err := sql.Open("sqlite3", filepath.Join(dir, runtimeHistoryDatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE core_state_meta SET state_schema = ? WHERE singleton=1", previousSelectorOverridesSQLiteStorageSchema); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	loaded, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	reopened := newServiceWithStore(loaded)
	defer reopened.Close()
	schema, current, previous := readEnhancementSchemaRows(t, dir)
	stored := loaded.state.Profiles[profile.ID]
	if schema != coreStateSQLiteStorageSchema || !bytes.Equal(original, current) || !bytes.Equal(recovery, previous) || loaded.version != receipt.StateVersion ||
		stored.SelectorOverrides != nil || stored.Content != selectorProfileYAML || stored.ContentRef.ContentSHA256 != profile.ContentSHA256 ||
		stored.Profile.SourceName != "renamed.yaml" {
		t.Fatal("schema 29 migration rewrote retained state or changed its version")
	}
	wantReplay := *receipt
	wantReplay.Replayed = true
	if replay := executeMutationForTest(t, reopened, rename, now); !reflect.DeepEqual(replay, &wantReplay) {
		t.Fatal("schema 29 migration changed the existing receipt")
	}
	config, err := reopened.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil || config.Profile.ProxyGroups[0].DefaultSelected != "DIRECT" || stored.Profile.ProxyGroups[0].DefaultSelected != "" {
		t.Fatalf("legacy YAML default was not recovered as a detached projection: %+v, %v", config, err)
	}
}

package appservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func lifecycleEncodingServiceForTest(t *testing.T, persisted bool) (*Service, func() *Service) {
	t.Helper()
	service := New()
	directory := ""
	open := func() *Service {
		t.Helper()
		store, err := newFileStore(directory)
		if err != nil {
			t.Fatal(err)
		}
		return newServiceWithStore(store)
	}
	if persisted {
		directory = t.TempDir()
		service = open()
	}
	t.Cleanup(func() {
		if err := service.Close(); err != nil {
			t.Error(err)
		}
	})
	return service, func() *Service {
		t.Helper()
		if persisted {
			if err := service.Close(); err != nil {
				t.Fatal(err)
			}
			service = open()
		}
		return service
	}
}

func lifecycleEncodingReadForTest(t *testing.T, service *Service, profileID, revisionID string) []byte {
	t.Helper()
	lifecycle := lifecycleForTest(t, service, profileID)
	var body []byte
	var descriptor model.ProfileContentDescriptor
	for {
		chunk, err := service.GetProfileRevision(context.Background(), model.GetProfileRevisionRequest{
			ProfileID: profileID, RevisionID: revisionID,
			ExpectedConfigurationRevision: lifecycle.ConfigurationRevision,
			OffsetBytes:                   uint64(len(body)), MaxChunkBytes: MaxProfileContentChunkBytes,
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(chunk.Chunk) == 0 || len(body)+len(chunk.Chunk) > MaxProfileTransferBytes ||
			chunk.OffsetBytes != uint64(len(body)) || len(body) != 0 && descriptor != chunk.BackupDescriptor {
			t.Fatal("backup chunk lost its bounded body identity")
		}
		descriptor = chunk.BackupDescriptor
		body = append(body, chunk.Chunk...)
		if chunk.Complete {
			if descriptor != profileContentDescriptor(string(body)) {
				t.Fatal("backup chunk digest differs from the complete raw body")
			}
			return body
		}
	}
}

func lifecycleEncodingApplyForTest(t *testing.T, service *Service, command model.ProfileUpdateCommand, lease *model.ProfileContentLease, nonce int) string {
	t.Helper()
	now := time.Now()
	if _, err := service.PreviewProfileUpdate(context.Background(), command, lease, now); err != nil {
		t.Fatal(err)
	}
	request := mutationRequestForTest(t, now, nonce, CoreMutationApplyProfileUpdate, model.ApplyProfileUpdateRequest{Command: command})
	request.ProfileContentLease = lease
	outcome := executeMutationForTest(t, service, request, now)
	if outcome.State != MutationStateCommitted {
		t.Fatalf("reviewed configuration update failed: %s %s", outcome.State, outcome.Error)
	}
	return mutationResultProfileIDForTest(t, outcome)
}

func TestProfileLifecycleBackupEncodingLargeYAMLRoundTrip(t *testing.T) {
	const prefix = "proxies: []\n#"
	for _, persisted := range []bool{false, true} {
		for name, content := range map[string]string{
			"html-characters": prefix + strings.Repeat("&<>", 300_000) + "\n",
			// With HTML escaping disabled, the remaining YAML characters that
			// expand most (such as backslashes) still need two JSON bytes each.
			"maximum-json-escaping": prefix + strings.Repeat("\\", MaxProfileContentBytes-len(prefix)),
		} {
			t.Run(fmt.Sprintf("%s/sqlite=%t", name, persisted), func(t *testing.T) {
				service, reopen := lifecycleEncodingServiceForTest(t, persisted)
				profile := newLifecycleProfile(t, service, content)
				body := lifecycleEncodingReadForTest(t, service, profile.ID, "")
				backup, err := decodePortableProfileBackup(body)
				if err != nil || backup.Content != content || backup.ContentSHA256 != profile.ContentSHA256 {
					t.Fatalf("large YAML export changed its source bytes or digest: %v", err)
				}
				// Exercise the exported document's production preview/apply path.
				lease := stageLifecycleBody(t, service, body, time.Now(), "large-backup-export")
				copyID := lifecycleEncodingApplyForTest(t, service, model.ProfileUpdateCommand{
					Kind: model.ProfileUpdateBackup, ContentDescriptor: &lease.Descriptor,
				}, &lease, 94001)
				if copyID == profile.ID || service.stateStore().state.Profiles[copyID].Content != content {
					t.Fatal("exported backup did not restore as an independent exact configuration")
				}
				const replacement = "proxies: []\n# small replacement\n"
				small := stageLifecycleBody(t, service, []byte(replacement), time.Now(), "small-yaml-replacement")
				lifecycle := lifecycleForTest(t, service, profile.ID)
				lifecycleEncodingApplyForTest(t, service, model.ProfileUpdateCommand{
					ProfileID: &profile.ID, ExpectedConfigurationRevision: lifecycle.ConfigurationRevision,
					Kind: model.ProfileUpdateYAML, SourceName: "small.yaml", ContentDescriptor: &small.Descriptor,
				}, &small, 94002)
				service = reopen()
				lifecycle = lifecycleForTest(t, service, profile.ID)
				if service.stateStore().state.Profiles[profile.ID].Content != replacement ||
					service.stateStore().state.Profiles[copyID].Content != content || len(lifecycle.Revisions) != 1 {
					t.Fatal("replacement, restored copy, or history did not survive reopening")
				}
				revisionID := lifecycle.Revisions[0].RevisionID
				if revisionID != profileContentDescriptor(string(body)).ContentSHA256 ||
					!bytes.Equal(lifecycleEncodingReadForTest(t, service, profile.ID, revisionID), body) {
					t.Fatal("large configuration history changed its raw backup or revision identity")
				}
				lifecycleEncodingApplyForTest(t, service, model.ProfileUpdateCommand{
					ProfileID: &profile.ID, ExpectedConfigurationRevision: lifecycle.ConfigurationRevision,
					ExpectedRepairStateRevision: lifecycle.RepairStateRevision,
					Kind:                        model.ProfileUpdateRevision, RevisionID: revisionID,
				}, nil, 94003)
				service = reopen()
				if restored := service.stateStore().state.Profiles[profile.ID]; restored.Content != content ||
					restored.Profile.ContentSHA256 != profile.ContentSHA256 {
					t.Fatal("historical restore did not preserve the large YAML after reopening")
				}
				readback, err := decodePortableProfileBackup(lifecycleEncodingReadForTest(t, service, profile.ID, ""))
				if err != nil || readback.Content != content ||
					!bytes.Equal(lifecycleEncodingReadForTest(t, service, profile.ID, revisionID), body) {
					t.Fatalf("restored export or retained history changed source bytes: %v", err)
				}
			})
		}
	}
}

func TestProfileLifecycleBackupEncodingPreservesLegacyRevisionBytes(t *testing.T) {
	for version := uint32(1); version <= 4; version++ {
		t.Run(fmt.Sprintf("v%d", version), func(t *testing.T) {
			service, reopen := lifecycleEncodingServiceForTest(t, true)
			profile := newLifecycleProfile(t, service, "proxies: []\n# current\n")
			store := service.stateStore()
			backup, err := backupForProfile(store.state, profile.ID)
			if err != nil {
				t.Fatal(err)
			}
			backup.Version = version
			backup.Content = fmt.Sprintf("proxies: []\n# legacy v%d <>&\\\n", version)
			backup.ContentSHA256 = profileContentDescriptor(backup.Content).ContentSHA256
			// These are actual legacy encoder bytes, not a newly encoded backup.
			legacy, err := json.Marshal(backup)
			if err != nil || !bytes.Contains(legacy, []byte(`\u0026`)) {
				t.Fatal("legacy fixture does not contain the previous JSON representation")
			}
			if _, err := decodePortableProfileBackup(legacy); err != nil {
				t.Fatalf("legacy v%d backup is no longer decodable: %v", version, err)
			}
			descriptor := profileContentDescriptor(string(legacy))
			revision := storedProfileRevision{BackupRef: descriptor, BackupContent: string(legacy),
				Summary: model.ProfileRevisionSummary{RevisionID: descriptor.ContentSHA256, SourceName: backup.SourceName,
					ContentSHA256: backup.ContentSHA256, SavedUnixSeconds: time.Now().Unix()}}
			store.mu.Lock()
			err = store.mutateAndSaveLocked(func() {
				stored := store.state.Profiles[profile.ID]
				stored.History = []storedProfileRevision{revision}
				store.state.Profiles[profile.ID] = stored
			})
			store.mu.Unlock()
			if err != nil {
				t.Fatal(err)
			}
			service = reopen()
			if !bytes.Equal(lifecycleEncodingReadForTest(t, service, profile.ID, revision.Summary.RevisionID), legacy) {
				t.Fatal("SQLite reload re-encoded a legacy revision")
			}
			lifecycle := lifecycleForTest(t, service, profile.ID)
			lifecycleEncodingApplyForTest(t, service, model.ProfileUpdateCommand{
				ProfileID: &profile.ID, ExpectedConfigurationRevision: lifecycle.ConfigurationRevision,
				ExpectedRepairStateRevision: lifecycle.RepairStateRevision,
				Kind:                        model.ProfileUpdateRevision, RevisionID: revision.Summary.RevisionID,
			}, nil, 94100+int(version))
			service = reopen()
			if service.stateStore().state.Profiles[profile.ID].Content != backup.Content ||
				!bytes.Equal(lifecycleEncodingReadForTest(t, service, profile.ID, revision.Summary.RevisionID), legacy) {
				t.Fatal("restoring a legacy revision changed its raw bytes or YAML")
			}
			retained := service.stateStore().state.Profiles[profile.ID].History
			for _, stored := range retained {
				if stored.Summary.RevisionID == revision.Summary.RevisionID && !reflect.DeepEqual(stored, revision) {
					t.Fatal("restoring a legacy revision refreshed its original descriptor or summary")
				}
			}
		})
	}
}

func TestProfileLifecycleBackupEncodingKeepsTransferAndYAMLLimits(t *testing.T) {
	service := New()
	t.Cleanup(func() { _ = service.Close() })
	profile := newLifecycleProfile(t, service, "proxies: []\n# preserved\n")
	store := service.stateStore()
	backup, err := backupForProfile(store.state, profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	before, version := cloneStateFile(store.state), store.version
	rejectOversized := func(name string, candidate portableProfileBackup) {
		t.Helper()
		if body, err := encodePortableProfileBackup(candidate); err == nil || body != nil {
			t.Fatalf("%s bypassed the 4 MiB backup transfer limit", name)
		}
		oversized, err := json.Marshal(candidate)
		if err != nil || len(oversized) <= MaxProfileTransferBytes {
			t.Fatalf("%s fixture does not exceed the actual JSON transfer budget", name)
		}
		if _, err := decodePortableProfileBackup(oversized); err == nil {
			t.Fatalf("oversized incoming %s was accepted", name)
		}
		lease := profileContentLeaseForTest(name, oversized, time.Now())
		if _, err := service.BeginProfileContent(context.Background(), lease, time.Now()); err == nil {
			t.Fatalf("oversized %s could enter the staged apply path", name)
		}
	}
	// Required JSON escaping remains and counts toward the actual byte budget.
	escaped := backup
	escaped.Content = strings.Repeat("\\", MaxProfileTransferBytes/2)
	escaped.ContentSHA256 = profileContentDescriptor(escaped.Content).ContentSHA256
	rejectOversized("ordinary-json-escaping", escaped)
	// A small valid YAML must not exempt the rest of the document from that
	// budget. Each rule/path stays within its individual command limits.
	for i := 0; i < 40; i++ {
		command := validRuleOverlayMutationCommand(fmt.Sprintf("rule-%02d.example", i))
		command.CandidatePaths = nil
		for path := 0; path < maxRuntimeCommandPaths; path++ {
			command.CandidatePaths = append(command.CandidatePaths, runtimeMutationPath{
				Type: "PATH_TYPE_NODE", Name: fmt.Sprintf("node-%03d-%s", path, strings.Repeat("x", maxRuntimeCommandText-9)),
			})
		}
		if err := validateRuleOverlayCommand(*command); err != nil {
			t.Fatalf("metadata fixture exceeded an individual rule limit: %v", err)
		}
		backup.RuleOverlays = append(backup.RuleOverlays, runtimeRuleOverlay(*command, profile.ID, fmt.Sprintf("rule-%02d", i), time.Now()))
	}
	rejectOversized("cumulative-overlay-metadata", backup)
	if _, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		ProfileID: &profile.ID, ExpectedProfileContentSHA256: &profile.ContentSHA256,
		SourceName: "too-large.yaml", Content: "proxies: []\n#" + strings.Repeat("x", MaxProfileContentBytes),
	}); !errors.Is(err, ErrProfileContentTooLarge) {
		t.Fatalf("portable encoding changed the separate 1 MiB YAML limit: %v", err)
	}
	if !reflect.DeepEqual(before, store.state) || version != store.version {
		t.Fatal("rejected transfers or oversized YAML changed the existing configuration/history")
	}
}

func lifecycleEncodingNearBudgetForTest(t *testing.T, service *Service) (*model.Profile, *ruleOverlayMutationCommand, CoreMutationExecuteRequest) {
	t.Helper()
	var yaml strings.Builder
	yaml.WriteString("proxies:\n")
	command := validRuleOverlayMutationCommand("budget.example")
	command.CandidatePaths = nil
	// Each typed command remains below the 64 KiB mutation payload limit;
	// every selected path also exists in the imported configuration.
	for i := 0; i < 100; i++ {
		name := fmt.Sprintf("node-%03d-%s", i, strings.Repeat("x", maxRuntimeCommandText-9))
		fmt.Fprintf(&yaml, "- {name: %s, type: socks5, server: 203.0.113.1, port: 1080}\n", name)
		command.CandidatePaths = append(command.CandidatePaths, runtimeMutationPath{Type: "PATH_TYPE_NODE", Name: name})
	}
	profile := newLifecycleProfile(t, service, yaml.String())
	now := time.Now()
	anchor := mutationRequestForTest(t, now, 94200, CoreMutationUpsertRuleOverlay,
		upsertRuleOverlayMutationPayload{ProfileID: profile.ID, Create: validRuleOverlayMutationCommand("anchor.example")})
	if outcome := executeMutationForTest(t, service, anchor, now); outcome.State != MutationStateCommitted {
		t.Fatalf("anchor rule did not commit: %+v", outcome)
	}
	store := service.stateStore()
	candidate := cloneStateFile(store.state)
	for i := 0; ; i++ {
		rule := runtimeRuleOverlay(*command, profile.ID, fmt.Sprintf("seed-rule-%03d", i), now)
		candidate.RuleOverlays[profile.ID] = append(candidate.RuleOverlays[profile.ID], rule)
		backup, err := backupForProfile(candidate, profile.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := encodePortableProfileBackup(backup); err != nil {
			candidate.RuleOverlays[profile.ID] = candidate.RuleOverlays[profile.ID][:len(candidate.RuleOverlays[profile.ID])-1]
			break
		}
		if i >= maxBackupRuleOverlays-2 {
			t.Fatal("fixture never crossed the portable backup budget")
		}
	}
	// Seed a valid, exportable boundary state in one transaction. The crossing
	// and shrinking operations below use the real typed rule mutation path.
	store.mu.Lock()
	err := store.mutateAndSaveLocked(func() { store.state.RuleOverlays[profile.ID] = candidate.RuleOverlays[profile.ID] })
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	return profile, command, anchor
}

func TestProfileLifecycleBackupBudgetTypedCrossingDoesNotStrandProfile(t *testing.T) {
	for _, persisted := range []bool{false, true} {
		t.Run(fmt.Sprintf("sqlite=%t", persisted), func(t *testing.T) {
			service, reopen := lifecycleEncodingServiceForTest(t, persisted)
			profile, command, anchor := lifecycleEncodingNearBudgetForTest(t, service)
			store := service.stateStore()
			if !persisted {
				oversized := cloneStateFile(store.state)
				oversized.RuleOverlays[profile.ID] = append(oversized.RuleOverlays[profile.ID],
					runtimeRuleOverlay(*command, profile.ID, "over-budget-extra", time.Now()))
				candidate := cloneStateFile(oversized)
				if err := recordProfileRevisionTransitions(emptyState(), &candidate, time.Now()); !errors.Is(err, errProfileBackupTransferLimit) ||
					!reflect.DeepEqual(candidate, oversized) {
					t.Fatal("new-profile budget check accepted oversized metadata or altered its history before rejection")
				}
				// Model a journal/runtime-only update to pre-existing oversized
				// data. It must not encode or discard that unchanged data.
				candidate = cloneStateFile(oversized)
				candidate.MutationJournalGeneration++
				if err := recordProfileRevisionTransitions(oversized, &candidate, time.Now()); err != nil ||
					!reflect.DeepEqual(candidate.Profiles, oversized.Profiles) {
					t.Fatalf("unchanged desired state triggered backup serialization or history replacement: %v", err)
				}
				// Shrinking an already-oversized legacy configuration still needs
				// its original history. This change must fail rather than drop it.
				candidate = cloneStateFile(oversized)
				candidate.RuleOverlays[profile.ID] = candidate.RuleOverlays[profile.ID][:len(candidate.RuleOverlays[profile.ID])-1]
				if err := recordProfileRevisionTransitions(oversized, &candidate, time.Now()); !errors.Is(err, errProfileBackupTransferLimit) ||
					!reflect.DeepEqual(candidate.Profiles, oversized.Profiles) {
					t.Fatalf("legacy budget failure discarded or re-encoded its retained history: %v", err)
				}
			}
			before := cloneStateFile(store.state)
			lifecycle := lifecycleForTest(t, service, profile.ID)
			body := lifecycleEncodingReadForTest(t, service, profile.ID, "")
			now := time.Now()
			request := mutationRequestForTest(t, now, 94201, CoreMutationUpsertRuleOverlay, upsertRuleOverlayMutationPayload{
				ProfileID: profile.ID, ExpectedConfigurationRevision: lifecycle.ConfigurationRevision, Create: command,
			})
			outcome := executeMutationForTest(t, service, request, now)
			if outcome.State != MutationStateRejectedTerminal || !outcome.Terminal || outcome.ErrorCode != "invalid_payload" {
				// Record both halves of the original defect in the red run.
				current := lifecycleForTest(t, service, profile.ID)
				_, exportErr := service.GetProfileRevision(context.Background(), model.GetProfileRevisionRequest{
					ProfileID: profile.ID, ExpectedConfigurationRevision: current.ConfigurationRevision, MaxChunkBytes: MaxProfileContentChunkBytes,
				})
				shrink := mutationRequestForTest(t, now, 94202, CoreMutationDeleteRuleOverlay, deleteRuleOverlayMutationPayload{
					ProfileID: profile.ID, ExpectedConfigurationRevision: current.ConfigurationRevision,
					RuleID: before.RuleOverlays[profile.ID][1].ID,
				})
				shrinkOutcome := executeMutationForTest(t, service, shrink, now)
				t.Fatalf("crossing=%s/%s; export=%v; next shrink=%s/%s (%s)", outcome.State, outcome.ErrorCode, exportErr,
					shrinkOutcome.State, shrinkOutcome.ErrorCode, shrinkOutcome.Error)
			}
			after := cloneStateFile(store.state)
			if !reflect.DeepEqual(after.MutationJournal[anchor.LogicalID], before.MutationJournal[anchor.LogicalID]) {
				t.Fatal("budget rejection changed an existing durable receipt")
			}
			// A new durable rejection advances journal/state generations. Its
			// reservation and receipt must be the only installed differences.
			after.MutationJournal = before.MutationJournal
			after.MutationJournalGeneration = before.MutationJournalGeneration
			after.MutationDedupeFloorUnixMS = before.MutationDedupeFloorUnixMS
			if !reflect.DeepEqual(before, after) || lifecycleForTest(t, service, profile.ID).ConfigurationRevision != lifecycle.ConfigurationRevision {
				t.Fatal("over-budget candidate changed configuration, history, or runtime business data")
			}
			service = reopen()
			version := service.stateStore().version
			query, err := service.QueryCoreMutation(context.Background(), CoreMutationQueryRequest{LogicalID: request.LogicalID})
			if err != nil || query.State != outcome.State || query.ErrorCode != outcome.ErrorCode || query.Error != outcome.Error ||
				query.StateVersion != outcome.StateVersion || !query.Terminal {
				t.Fatalf("durable rejected query differs after reopen: %+v %v", query, err)
			}
			replayed := executeMutationForTest(t, service, request, now.Add(time.Second))
			if !replayed.Replayed || replayed.State != outcome.State || replayed.ErrorCode != outcome.ErrorCode ||
				replayed.Error != outcome.Error || replayed.StateVersion != outcome.StateVersion || service.stateStore().version != version {
				t.Fatalf("replaying an oversized rule changed its rejected outcome: %+v", replayed)
			}
			if !bytes.Equal(lifecycleEncodingReadForTest(t, service, profile.ID, ""), body) {
				t.Fatal("budget rejection or replay changed the exported raw configuration")
			}
			shrink := mutationRequestForTest(t, now, 94203, CoreMutationDeleteRuleOverlay, deleteRuleOverlayMutationPayload{
				ProfileID: profile.ID, ExpectedConfigurationRevision: lifecycle.ConfigurationRevision,
				RuleID: before.RuleOverlays[profile.ID][1].ID,
			})
			if shrunk := executeMutationForTest(t, service, shrink, now); shrunk.State != MutationStateCommitted {
				t.Fatalf("a rejected oversized rule stranded later shrinking edits: %+v", shrunk)
			}
			service = reopen()
			lifecycleEncodingReadForTest(t, service, profile.ID, "")
		})
	}
}

func TestProfileLifecyclePreviewRejectsAnUpdateAboveBackupBudget(t *testing.T) {
	service, _ := lifecycleEncodingServiceForTest(t, false)
	profile, _, _ := lifecycleEncodingNearBudgetForTest(t, service)
	store := service.stateStore()
	backup, err := backupForProfile(store.state, profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := encodePortableProfileBackup(backup)
	if err != nil {
		t.Fatal(err)
	}
	// The subscription YAML fits by itself, but preserving the selected
	// paths and rule overlays would exceed the complete backup budget.
	yaml := backup.Content + "\n#" + strings.Repeat("x", MaxProfileTransferBytes-len(encoded)+32)
	if len(yaml) > MaxProfileContentBytes {
		t.Fatal("fixture exceeds the independent YAML import limit")
	}
	now := time.Now()
	lease := stageLifecycleBody(t, service, []byte(yaml), now, "yaml-over-complete-backup-budget")
	command := model.ProfileUpdateCommand{
		ProfileID: &profile.ID, Kind: model.ProfileUpdateYAML,
		ExpectedConfigurationRevision: lifecycleForTest(t, service, profile.ID).ConfigurationRevision,
		ContentDescriptor:             &lease.Descriptor,
	}
	before, version := cloneStateFile(store.state), store.version
	preview, err := service.PreviewProfileUpdate(t.Context(), command, &lease, now)
	if !reflect.DeepEqual(before, store.state) || version != store.version {
		t.Fatal("preview changed the current configuration or history")
	}
	request := mutationRequestForTest(t, now, 94231, CoreMutationApplyProfileUpdate, model.ApplyProfileUpdateRequest{Command: command})
	request.ProfileContentLease = &lease
	outcome := executeMutationForTest(t, service, request, now)
	if preview != nil || !errors.Is(err, errProfileBackupTransferLimit) ||
		outcome.State != MutationStateRejectedTerminal || outcome.ErrorCode != "invalid_payload" {
		t.Fatalf("preview and apply must both enforce the full backup budget: preview=%t err=%v apply=%s/%s",
			preview != nil, err, outcome.State, outcome.ErrorCode)
	}
	after := cloneStateFile(store.state)
	after.MutationJournal = before.MutationJournal
	after.MutationJournalGeneration = before.MutationJournalGeneration
	after.MutationDedupeFloorUnixMS = before.MutationDedupeFloorUnixMS
	if !reflect.DeepEqual(after, before) {
		t.Fatal("rejected update changed the current configuration or history")
	}
}

func TestProfileLifecycleBackupBudgetIncludesLiveRepairInputs(t *testing.T) {
	service, _ := lifecycleEncodingServiceForTest(t, false)
	profile, _, _ := lifecycleEncodingNearBudgetForTest(t, service)
	store := service.stateStore()
	backup, err := backupForProfile(store.state, profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	body, err := encodePortableProfileBackup(backup)
	if err != nil {
		t.Fatal(err)
	}
	// Leave less space than one live repair's exported intent, while the
	// configuration remains valid and fully exportable. The YAML stays <1 MiB.
	padding := MaxProfileTransferBytes - len(body) - 64 - 3
	if padding < 0 {
		t.Fatal("near-budget fixture has no padding room")
	}
	hash := profile.ContentSHA256
	profile, err = service.SaveProfile(context.Background(), model.ImportProfileRequest{
		ProfileID: &profile.ID, ExpectedProfileContentSHA256: &hash, SourceName: profile.SourceName,
		Content: backup.Content + "\n#" + strings.Repeat("x", padding),
	})
	if err != nil {
		t.Fatal(err)
	}
	before, version := cloneStateFile(store.state), store.version
	candidate := cloneStateFile(before)
	// This is the existing trusted storage fixture, not a claim of physical
	// native verification or public permission acquisition.
	record := persistentStorageRecord(t, store, profile.ID, 2)
	if err := appendRuntimePersistentRepair(&candidate, record, store.version.Lineage,
		runtimePersistentRepairRevision(candidate.RuntimePersistentRepairs, store.version.Lineage)); err != nil {
		t.Fatal(err)
	}
	if !profileDesiredStateEqual(before, candidate, profile.ID) {
		t.Fatal("fixture also changed the existing editable-profile history inputs")
	}
	if portable, err := backupForProfile(candidate, profile.ID); err != nil {
		t.Fatal(err)
	} else if _, err := encodePortableProfileBackup(portable); !errors.Is(err, errProfileBackupTransferLimit) {
		t.Fatalf("live repair fixture does not cross the complete backup budget: %v", err)
	}
	metadataOnly := cloneStateFile(candidate)
	metadataOnly.RuntimePersistentRepairs.ClockUnixMS++
	metadataOnly.RuntimePersistentRepairs.Epoch++
	if err := recordProfileRevisionTransitions(candidate, &metadataOnly, time.Now()); err != nil ||
		!reflect.DeepEqual(metadataOnly.Profiles, candidate.Profiles) {
		t.Fatalf("non-portable repair metadata triggered full backup encoding or history changes: %v", err)
	}
	room := cloneStateFile(before)
	room.RuleOverlays[profile.ID] = append(room.RuleOverlays[profile.ID][:1], room.RuleOverlays[profile.ID][2:]...)
	withRepair := cloneStateFile(room)
	withRepair.RuntimePersistentRepairs = cloneRuntimePersistentRepairs(candidate.RuntimePersistentRepairs)
	if err := recordProfileRevisionTransitions(room, &withRepair, time.Now()); err != nil ||
		!reflect.DeepEqual(withRepair.Profiles, room.Profiles) {
		t.Fatalf("an admissible repair-only change altered editable history: %v", err)
	}
	store.mu.Lock()
	err = store.mutateAndSaveLocked(func() { store.state = candidate })
	store.mu.Unlock()
	if !errors.Is(err, errProfileBackupTransferLimit) || store.version != version || !reflect.DeepEqual(store.state, before) {
		t.Fatalf("live portable repair input bypassed admission or changed the rejected state: %v", err)
	}
}

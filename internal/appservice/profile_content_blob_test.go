package appservice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestProfileContentBlobSchemaNineMigrationIsReopenable(t *testing.T) {
	dataDir := t.TempDir()
	statePath := filepath.Join(dataDir, stateFileName)
	const profileID = "profile-schema-nine-blob"
	content := "proxies: []\n# schema-nine-inline-body\n"
	descriptor := profileContentDescriptor(content)
	profile := &model.Profile{
		ID:               profileID,
		SourceName:       "schema-nine.yaml",
		Engine:           "mihomo",
		ContentSizeBytes: descriptor.ContentSizeBytes,
		ContentSHA256:    descriptor.ContentSHA256,
	}
	legacy := emptyState()
	legacy.LastProfileID = profileID
	legacy.Profiles[profileID] = storedProfile{
		Profile:    profile,
		ContentRef: descriptor,
		Content:    content,
		UpdatedAt:  1_700_000_000,
	}
	versionNine := marshalEnvelopeForTest(t, stateEnvelope{
		SchemaVersion: profileSourceNameAuthorityStateSchema,
		Lineage:       statePersistenceTestLineage,
		Generation:    9,
		State:         legacy,
	})
	if err := os.WriteFile(statePath, versionNine, 0o600); err != nil {
		t.Fatalf("write schema-nine snapshot: %v", err)
	}

	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("migrate schema-nine snapshot: %v", err)
	}
	if store.version != (model.StateVersion{Lineage: statePersistenceTestLineage, Generation: 10}) {
		t.Fatalf("migrated version = %#v", store.version)
	}
	stored := store.state.Profiles[profileID]
	if stored.ContentRef != descriptor || stored.Content != content {
		t.Fatalf("migrated profile content = %#v", stored)
	}
	current, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read Core tombstone: %v", err)
	}
	if bytes.Contains(current, []byte(`"content":`)) ||
		bytes.Contains(current, []byte(`"content_ref":`)) ||
		bytes.Contains(current, []byte(content)) {
		t.Fatalf("Core tombstone retained profile state or raw body: %s", current)
	}
	assertCoreStateTombstoneForTest(t, dataDir, store)
	blobPath := profileContentBlobPathForTest(t, store, descriptor)
	assertFileContentForTest(t, blobPath, []byte(content))
	assertProfileContentBlobPermissionsForTest(t, dataDir, blobPath)

	reloaded, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reopen migrated schema-ten snapshot: %v", err)
	}
	if reloaded.version != store.version ||
		reloaded.state.Profiles[profileID].Content != content ||
		reloaded.state.Profiles[profileID].ContentRef != descriptor {
		t.Fatalf("reopened migrated state = version %#v profile %#v", reloaded.version, reloaded.state.Profiles[profileID])
	}
	assertFileContentForTest(t, statePath, current)
}

func TestProfileContentBlobSchemaNineMigrationFailureLeavesLegacyCurrentRetryable(t *testing.T) {
	dataDir := t.TempDir()
	statePath := filepath.Join(dataDir, stateFileName)
	content := "proxies: []\n# retryable-migration\n"
	descriptor := profileContentDescriptor(content)
	profile := &model.Profile{
		ID:               "profile-retryable-migration",
		SourceName:       "retryable.yaml",
		Engine:           "mihomo",
		ContentSizeBytes: descriptor.ContentSizeBytes,
		ContentSHA256:    descriptor.ContentSHA256,
	}
	legacy := emptyState()
	legacy.LastProfileID = profile.ID
	legacy.Profiles[profile.ID] = storedProfile{
		Profile:    profile,
		ContentRef: descriptor,
		Content:    content,
	}
	versionNine := marshalEnvelopeForTest(t, stateEnvelope{
		SchemaVersion: profileSourceNameAuthorityStateSchema,
		Lineage:       statePersistenceTestLineage,
		Generation:    4,
		State:         legacy,
	})
	if err := os.WriteFile(statePath, versionNine, 0o600); err != nil {
		t.Fatalf("write schema-nine snapshot: %v", err)
	}
	staging, err := newFileProfileContentStagingStore(dataDir)
	if err != nil {
		t.Fatalf("create staging store: %v", err)
	}
	blobs, err := newFileProfileContentBlobStore(dataDir)
	if err != nil {
		t.Fatalf("create blob store: %v", err)
	}
	baseOperations := blobs.ops
	blobs.ops = &profileBlobFaultOperations{
		fileOperations: baseOperations,
		point:          profileBlobFaultDirectorySync,
	}
	initial := mustNewStateVersion()
	initial.Generation = 0
	store := &stateStore{
		backend:               newFileSnapshotBackend(statePath),
		state:                 emptyState(),
		version:               initial,
		profileContentStaging: staging,
		profileContentBlobs:   blobs,
	}
	if err := store.load(); !errors.Is(err, ErrProfileContentBlobPersistence) {
		t.Fatalf("interrupted migration error = %v", err)
	}
	assertFileContentForTest(t, statePath, versionNine)
	if store.version.Generation != 0 || len(store.state.Profiles) != 0 {
		t.Fatalf("failed migration installed state = version %#v profiles %d", store.version, len(store.state.Profiles))
	}

	retried, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("retry schema-nine migration: %v", err)
	}
	if retried.version.Generation != 5 || retried.state.Profiles[profile.ID].Content != content {
		t.Fatalf("retried migration = version %#v profile %#v", retried.version, retried.state.Profiles[profile.ID])
	}
}

func TestCurrentProfileContentSchemaRejectsInlineBody(t *testing.T) {
	content := "proxies: []\n"
	descriptor := profileContentDescriptor(content)
	profile := &model.Profile{
		ID:               "profile-inline-current",
		SourceName:       "inline-current.yaml",
		Engine:           "mihomo",
		ContentSizeBytes: descriptor.ContentSizeBytes,
		ContentSHA256:    descriptor.ContentSHA256,
	}
	state := emptyState()
	state.Profiles[profile.ID] = storedProfile{
		Profile:    profile,
		ContentRef: descriptor,
		Content:    content,
	}
	legacy := marshalEnvelopeForTest(t, stateEnvelope{
		SchemaVersion: profileSourceNameAuthorityStateSchema,
		Lineage:       statePersistenceTestLineage,
		Generation:    9,
		State:         state,
	})
	forged := bytes.Replace(
		legacy,
		[]byte(fmt.Sprintf(`"schema_version":%d`, profileSourceNameAuthorityStateSchema)),
		[]byte(fmt.Sprintf(`"schema_version":%d`, currentStateSchema)),
		1,
	)
	forged = bytes.Replace(
		forged,
		[]byte(`"state":`),
		[]byte(`"runtime_history":{"schema_version":1,"database_id":"runtime_history_11111111111111111111111111111111"},"state":`),
		1,
	)
	if _, _, _, err := decodeStateSnapshot(forged); err == nil ||
		!strings.Contains(err.Error(), `unknown field "content"`) {
		t.Fatalf("current inline-content decode error = %v", err)
	}
}

func TestProfileContentBlobDeduplicatesSharedBody(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	service := newServiceWithStore(store)
	content := transactionProfileContent(t)
	first := saveProfileContentBlobForTest(t, service, "first-shared.yaml", content)
	second := saveProfileContentBlobForTest(t, service, "second-shared.yaml", content)
	if first.ID == second.ID || first.ContentSHA256 != second.ContentSHA256 {
		t.Fatalf("shared profiles = first %#v second %#v", first, second)
	}
	blobs, err := filepath.Glob(filepath.Join(
		dataDir,
		profileContentDirectoryName,
		profileContentBlobDirectory,
		"*"+profileContentBlobSuffix,
	))
	if err != nil {
		t.Fatalf("enumerate shared blobs: %v", err)
	}
	if len(blobs) != 1 {
		t.Fatalf("shared content physical blobs = %v, want one", blobs)
	}
	current, err := os.ReadFile(filepath.Join(dataDir, stateFileName))
	if err != nil {
		t.Fatalf("read current snapshot: %v", err)
	}
	if bytes.Contains(current, []byte(`"content":`)) || bytes.Contains(current, []byte(content)) {
		t.Fatalf("deduplicated snapshot retained raw content")
	}

	reloaded, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reload shared-content store: %v", err)
	}
	for _, profileID := range []string{first.ID, second.ID} {
		if reloaded.state.Profiles[profileID].Content != content {
			t.Fatalf("reloaded shared content for %q differs", profileID)
		}
	}
}

func TestProfileContentBlobCurrentFailureRecoversPrevious(t *testing.T) {
	for _, testCase := range []struct {
		name   string
		damage func(*testing.T, string)
	}{
		{
			name: "missing",
			damage: func(t *testing.T, path string) {
				t.Helper()
				if err := os.Remove(path); err != nil {
					t.Fatalf("remove current blob: %v", err)
				}
			},
		},
		{
			name: "corrupt",
			damage: func(t *testing.T, path string) {
				t.Helper()
				if err := os.WriteFile(path, []byte("corrupt"), 0o600); err != nil {
					t.Fatalf("corrupt current blob: %v", err)
				}
			},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			dataDir := t.TempDir()
			store, err := newFileStore(dataDir)
			if err != nil {
				t.Fatalf("new file store: %v", err)
			}
			service := newServiceWithStore(store)
			previousContent := transactionProfileContent(t)
			profile := saveProfileContentBlobForTest(t, service, "previous.yaml", previousContent)
			currentContent := previousContent + "\n# current-content\n"
			expected := profile.ContentSHA256
			updated, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
				ProfileID:                    &profile.ID,
				SourceName:                   "current.yaml",
				Content:                      currentContent,
				ExpectedProfileContentSHA256: &expected,
			})
			if err != nil {
				t.Fatalf("update profile: %v", err)
			}
			currentPath := profileContentBlobPathForTest(t, store, profileContentDescriptor(currentContent))
			testCase.damage(t, currentPath)

			recovered, err := newFileStore(dataDir)
			if err != nil {
				t.Fatalf("recover previous profile blob: %v", err)
			}
			if recovered.version.Generation != 1 || recovered.version.Lineage == store.version.Lineage {
				t.Fatalf("recovered version = %#v", recovered.version)
			}
			stored := recovered.state.Profiles[profile.ID]
			if stored.Content != previousContent || stored.ContentRef.ContentSHA256 != profile.ContentSHA256 ||
				stored.ContentRef.ContentSHA256 == updated.ContentSHA256 {
				t.Fatalf("recovered profile = %#v", stored)
			}
			if _, statErr := os.Stat(currentPath); !errors.Is(statErr, fs.ErrNotExist) {
				t.Fatalf("unreferenced damaged current blob stat error = %v", statErr)
			}
			if _, err := newFileStore(dataDir); err != nil {
				t.Fatalf("reopen repaired state: %v", err)
			}
		})
	}
}

func TestProfileContentBlobMissingFromCurrentAndPreviousFailsClosed(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	service := newServiceWithStore(store)
	previousContent := transactionProfileContent(t)
	profile := saveProfileContentBlobForTest(t, service, "previous.yaml", previousContent)
	currentContent := previousContent + "\n# current-content\n"
	expected := profile.ContentSHA256
	if _, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		ProfileID:                    &profile.ID,
		SourceName:                   "current.yaml",
		Content:                      currentContent,
		ExpectedProfileContentSHA256: &expected,
	}); err != nil {
		t.Fatalf("update profile: %v", err)
	}
	currentVersion := store.version
	for _, content := range []string{previousContent, currentContent} {
		path := profileContentBlobPathForTest(t, store, profileContentDescriptor(content))
		if err := os.Remove(path); err != nil {
			t.Fatalf("remove blob: %v", err)
		}
	}
	if _, err := newFileStore(dataDir); err == nil ||
		!errors.Is(err, ErrProfileContentBlobNotFound) ||
		!strings.Contains(err.Error(), "no valid Core state") {
		t.Fatalf("double-missing blob load error = %v", err)
	}
	current, err := store.coreState.Load()
	if err != nil || current.version != currentVersion ||
		current.state.Profiles[profile.ID].ContentRef != profileContentDescriptor(currentContent) {
		t.Fatalf("current Core state changed after failed recovery: %#v error %v", current, err)
	}
	recovery, err := store.coreState.LoadRecovery()
	if err != nil || recovery.state.Profiles[profile.ID].ContentRef != profileContentDescriptor(previousContent) {
		t.Fatalf("Core recovery checkpoint changed after failed recovery: %#v error %v", recovery, err)
	}
}

func TestProfileContentBlobPersistenceFailuresRollbackBeforeSnapshotCommit(t *testing.T) {
	for _, point := range []string{
		profileBlobFaultCreateTemp,
		profileBlobFaultChmod,
		profileBlobFaultWrite,
		profileBlobFaultFileSync,
		profileBlobFaultFileClose,
		profileBlobFaultRename,
		profileBlobFaultDirectoryOpen,
		profileBlobFaultDirectorySync,
		profileBlobFaultDirectoryClose,
	} {
		t.Run(point, func(t *testing.T) {
			dataDir := t.TempDir()
			statePath := filepath.Join(dataDir, stateFileName)
			store, err := newFileStore(dataDir)
			if err != nil {
				t.Fatalf("new file store: %v", err)
			}
			service := newServiceWithStore(store)
			before := stateSnapshotForTest(store)
			beforeFile, err := os.ReadFile(statePath)
			if err != nil {
				t.Fatalf("read baseline snapshot: %v", err)
			}
			blobStore := fileProfileContentBlobStoreForTest(t, store)
			baseOperations := blobStore.ops
			faults := &profileBlobFaultOperations{fileOperations: baseOperations, point: point}
			blobStore.ops = faults
			content := transactionProfileContent(t) + "\n# blob-fault-" + point + "\n"
			_, err = service.SaveProfile(context.Background(), model.ImportProfileRequest{
				SourceName: point + ".yaml",
				Content:    content,
			})
			if !errors.Is(err, ErrProfileContentBlobPersistence) || !faults.triggered {
				t.Fatalf("SaveProfile fault = %v triggered=%t", err, faults.triggered)
			}
			assertStoreStateForTest(t, store, before)
			assertFileContentForTest(t, statePath, beforeFile)
			temps, globErr := filepath.Glob(filepath.Join(blobStore.root, ".blob.tmp-*"))
			if globErr != nil || len(temps) != 0 {
				t.Fatalf("blob temps after failure = %v error %v", temps, globErr)
			}

			blobStore.ops = baseOperations
			if _, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
				SourceName: "retry-" + point + ".yaml",
				Content:    content,
			}); err != nil {
				t.Fatalf("retry after %s: %v", point, err)
			}
			blobPath := profileContentBlobPathForTest(t, store, profileContentDescriptor(content))
			assertFileContentForTest(t, blobPath, []byte(content))
		})
	}
}

func TestProfileContentBlobFailureKeepsMutationReservedAndPinned(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	service := newServiceWithStore(store)
	blobStore := fileProfileContentBlobStoreForTest(t, store)
	baseOperations := blobStore.ops
	blobStore.ops = &profileBlobFaultOperations{
		fileOperations: baseOperations,
		point:          profileBlobFaultDirectorySync,
	}
	content := mutationProfileContent(t) + "\n# durable-blob-reservation\n"
	request := mutationRequestForTest(
		t,
		mutationTestNow,
		980,
		CoreMutationSaveProfile,
		model.ImportProfileRequest{SourceName: "blob-reserved.yaml", Content: content},
	)
	outcome := executeMutationForTest(t, service, request, mutationTestNow)
	if outcome.State != MutationStateReserved || outcome.Terminal || outcome.ErrorCode != "persistence_failed" {
		t.Fatalf("blob failure mutation outcome = %#v", outcome)
	}
	store.mu.Lock()
	record := store.state.MutationJournal[request.LogicalID]
	profileCount := len(store.state.Profiles)
	version := store.versionLocked()
	store.mu.Unlock()
	if record.State != MutationStateReserved || profileCount != 0 || version.Generation != 2 {
		t.Fatalf("reserved state = record %#v profiles %d version %#v", record, profileCount, version)
	}
	descriptor := profileContentDescriptor(content)
	blobPath := profileContentBlobPathForTest(t, store, descriptor)
	assertFileContentForTest(t, blobPath, []byte(content))
	blobStore.ops = baseOperations

	// Startup GC must retain the installed-but-uncommitted blob because the
	// durable reservation pin is an explicit root.
	reloaded, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reload reserved mutation: %v", err)
	}
	assertFileContentForTest(t, blobPath, []byte(content))
	resumed, err := newServiceWithStore(reloaded).resumeCoreMutationAt(
		context.Background(),
		CoreMutationResumeRequest{LogicalID: request.LogicalID},
		mutationTestNow.Add(time.Second),
	)
	if err != nil || resumed.State != MutationStateCommitted || resumed.StateVersion.Generation != 3 {
		t.Fatalf("resume blob reservation = %#v error %v", resumed, err)
	}
	if len(reloaded.state.Profiles) != 1 {
		t.Fatalf("resumed profiles = %d", len(reloaded.state.Profiles))
	}
	if _, statErr := os.Stat(reloaded.profileContentStaging.pinManifestPath(request.LogicalID)); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("terminal mutation pin manifest stat error = %v", statErr)
	}
}

func TestProfileContentBlobStartupGCProtectsCurrentPreviousAndStage(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	service := newServiceWithStore(store)
	previousContent := transactionProfileContent(t)
	profile := saveProfileContentBlobForTest(t, service, "gc-previous.yaml", previousContent)
	currentContent := previousContent + "\n# gc-current\n"
	expected := profile.ContentSHA256
	if _, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		ProfileID:                    &profile.ID,
		SourceName:                   "gc-current.yaml",
		Content:                      currentContent,
		ExpectedProfileContentSHA256: &expected,
	}); err != nil {
		t.Fatalf("update GC profile: %v", err)
	}
	blobStore := fileProfileContentBlobStoreForTest(t, store)
	orphanContent := "proxies: []\n# orphan\n"
	stageContent := "proxies: []\n# active-stage-root\n"
	for _, content := range []string{orphanContent, stageContent} {
		if err := blobStore.Ensure(profileContentDescriptor(content), []byte(content)); err != nil {
			t.Fatalf("seed detached blob: %v", err)
		}
	}
	now := time.Now()
	stageDescriptor := profileContentDescriptor(stageContent)
	lease := model.ProfileContentLease{
		OpaqueToken:   "gc-stage-token",
		Descriptor:    stageDescriptor,
		CreatedUnixMS: now.UnixMilli(),
		ExpiresUnixMS: now.Add(10 * time.Minute).UnixMilli(),
	}
	if _, err := service.BeginProfileContent(context.Background(), lease, now); err != nil {
		t.Fatalf("begin GC-root stage: %v", err)
	}
	if _, err := service.AppendProfileContent(
		context.Background(),
		lease,
		0,
		[]byte(stageContent),
		canonicalProfileContentBytesSHA256([]byte(stageContent)),
		now,
	); err != nil {
		t.Fatalf("append GC-root stage: %v", err)
	}
	if _, err := service.FinalizeProfileContent(context.Background(), lease, now); err != nil {
		t.Fatalf("finalize GC-root stage: %v", err)
	}

	previousPath := profileContentBlobPathForTest(t, store, profileContentDescriptor(previousContent))
	currentPath := profileContentBlobPathForTest(t, store, profileContentDescriptor(currentContent))
	orphanPath := profileContentBlobPathForTest(t, store, profileContentDescriptor(orphanContent))
	stagePath := profileContentBlobPathForTest(t, store, stageDescriptor)
	reloaded, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reload with GC roots: %v", err)
	}
	for _, path := range []string{previousPath, currentPath, stagePath} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("retained GC root %s: %v", filepath.Base(path), err)
		}
	}
	if _, err := os.Stat(orphanPath); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("orphan blob stat error = %v", err)
	}

	// Once another snapshot makes both current and .prev point at the new body,
	// the old body remains until the next startup GC, never during the mutation.
	reloadedService := newServiceWithStore(reloaded)
	if _, err := reloadedService.renameProfileDirectForTest(context.Background(), model.RenameProfileRequest{
		ProfileID:  profile.ID,
		SourceName: "gc-current-renamed.yaml",
	}); err != nil {
		t.Fatalf("advance GC root snapshots: %v", err)
	}
	if _, err := os.Stat(previousPath); err != nil {
		t.Fatalf("old blob was deleted during live update: %v", err)
	}
	if _, err := newFileStore(dataDir); err != nil {
		t.Fatalf("reload after old root retirement: %v", err)
	}
	if _, err := os.Stat(previousPath); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("retired previous blob stat error = %v", err)
	}
	for _, path := range []string{currentPath, stagePath} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("live blob after second GC %s: %v", filepath.Base(path), err)
		}
	}
}

func TestProfileContentBlobDirectoryRejectsSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink and POSIX private-directory semantics are Android/Linux specific")
	}
	dataDir := t.TempDir()
	target := t.TempDir()
	if err := os.Symlink(target, filepath.Join(dataDir, profileContentDirectoryName)); err != nil {
		t.Fatalf("create profile-content symlink: %v", err)
	}
	if _, err := newFileProfileContentBlobStore(dataDir); err == nil ||
		!strings.Contains(err.Error(), "not a real directory") {
		t.Fatalf("symlink directory initialization error = %v", err)
	}
}

func saveProfileContentBlobForTest(
	t *testing.T,
	service *Service,
	sourceName string,
	content string,
) *model.Profile {
	t.Helper()
	profile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: sourceName,
		Content:    content,
	})
	if err != nil {
		t.Fatalf("save profile %q: %v", sourceName, err)
	}
	return profile
}

func fileProfileContentBlobStoreForTest(
	t *testing.T,
	store *stateStore,
) *fileProfileContentBlobStore {
	t.Helper()
	blobs, ok := store.profileContentBlobs.(*fileProfileContentBlobStore)
	if !ok {
		t.Fatalf("profile content blob store type = %T", store.profileContentBlobs)
	}
	return blobs
}

func profileContentBlobPathForTest(
	t *testing.T,
	store *stateStore,
	descriptor model.ProfileContentDescriptor,
) string {
	t.Helper()
	path, err := fileProfileContentBlobStoreForTest(t, store).path(descriptor)
	if err != nil {
		t.Fatalf("resolve profile content blob path: %v", err)
	}
	return path
}

func assertProfileContentBlobPermissionsForTest(t *testing.T, dataDir, blobPath string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return
	}
	for _, directory := range []string{
		filepath.Join(dataDir, profileContentDirectoryName),
		filepath.Join(dataDir, profileContentDirectoryName, profileContentBlobDirectory),
	} {
		info, err := os.Stat(directory)
		if err != nil {
			t.Fatalf("stat profile content directory: %v", err)
		}
		if info.Mode().Perm() != 0o700 {
			t.Fatalf("profile content directory %s mode = %#o", filepath.Base(directory), info.Mode().Perm())
		}
	}
	info, err := os.Stat(blobPath)
	if err != nil {
		t.Fatalf("stat profile content blob: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("profile content blob mode = %#o", info.Mode().Perm())
	}
}

const (
	profileBlobFaultCreateTemp     = "create_temp"
	profileBlobFaultChmod          = "chmod"
	profileBlobFaultWrite          = "write"
	profileBlobFaultFileSync       = "file_sync"
	profileBlobFaultFileClose      = "file_close"
	profileBlobFaultRename         = "rename"
	profileBlobFaultDirectoryOpen  = "directory_open"
	profileBlobFaultDirectorySync  = "directory_sync"
	profileBlobFaultDirectoryClose = "directory_close"
)

type profileBlobFaultOperations struct {
	fileOperations
	point     string
	triggered bool
}

func (o *profileBlobFaultOperations) trigger(point string) bool {
	if o.triggered || o.point != point {
		return false
	}
	o.triggered = true
	return true
}

func (o *profileBlobFaultOperations) CreateTemp(dir, pattern string) (atomicTempFile, error) {
	if o.trigger(profileBlobFaultCreateTemp) {
		return nil, errors.New("injected profile blob create-temp failure")
	}
	file, err := o.fileOperations.CreateTemp(dir, pattern)
	if err != nil {
		return nil, err
	}
	return &profileBlobFaultTempFile{atomicTempFile: file, owner: o}, nil
}

func (o *profileBlobFaultOperations) Rename(oldPath, newPath string) error {
	if o.trigger(profileBlobFaultRename) {
		return errors.New("injected profile blob rename failure")
	}
	return o.fileOperations.Rename(oldPath, newPath)
}

func (o *profileBlobFaultOperations) Open(path string) (syncFile, error) {
	if o.trigger(profileBlobFaultDirectoryOpen) {
		return nil, errors.New("injected profile blob directory-open failure")
	}
	file, err := o.fileOperations.Open(path)
	if err != nil {
		return nil, err
	}
	return &profileBlobFaultDirectory{syncFile: file, owner: o}, nil
}

type profileBlobFaultTempFile struct {
	atomicTempFile
	owner *profileBlobFaultOperations
}

func (f *profileBlobFaultTempFile) Chmod(mode os.FileMode) error {
	if f.owner.trigger(profileBlobFaultChmod) {
		return errors.New("injected profile blob chmod failure")
	}
	return f.atomicTempFile.Chmod(mode)
}

func (f *profileBlobFaultTempFile) Write(body []byte) (int, error) {
	if f.owner.trigger(profileBlobFaultWrite) {
		return 0, errors.New("injected profile blob write failure")
	}
	return f.atomicTempFile.Write(body)
}

func (f *profileBlobFaultTempFile) Sync() error {
	if f.owner.trigger(profileBlobFaultFileSync) {
		return errors.New("injected profile blob file-sync failure")
	}
	return f.atomicTempFile.Sync()
}

func (f *profileBlobFaultTempFile) Close() error {
	err := f.atomicTempFile.Close()
	if f.owner.trigger(profileBlobFaultFileClose) {
		return errors.Join(err, errors.New("injected profile blob file-close failure"))
	}
	return err
}

type profileBlobFaultDirectory struct {
	syncFile
	owner *profileBlobFaultOperations
}

func (f *profileBlobFaultDirectory) Sync() error {
	if f.owner.trigger(profileBlobFaultDirectorySync) {
		return errors.New("injected profile blob directory-sync failure")
	}
	return f.syncFile.Sync()
}

func (f *profileBlobFaultDirectory) Close() error {
	err := f.syncFile.Close()
	if f.owner.trigger(profileBlobFaultDirectoryClose) {
		return errors.Join(err, errors.New("injected profile blob directory-close failure"))
	}
	return err
}

func TestMemoryProfileContentBlobPruneRetainsOnlyValidatedRoots(t *testing.T) {
	store := newMemoryProfileContentBlobStore()
	retainedBody := []byte("retained")
	prunedBody := []byte("pruned")
	retained := profileContentDescriptor(string(retainedBody))
	pruned := profileContentDescriptor(string(prunedBody))
	for descriptor, body := range map[model.ProfileContentDescriptor][]byte{
		retained: retainedBody,
		pruned:   prunedBody,
	} {
		if err := store.Ensure(descriptor, body); err != nil {
			t.Fatalf("ensure memory blob: %v", err)
		}
	}
	if err := store.Prune(map[string]model.ProfileContentDescriptor{
		retained.ContentSHA256: retained,
	}); err != nil {
		t.Fatalf("prune memory blobs: %v", err)
	}
	if body, err := store.Read(retained); err != nil || !bytes.Equal(body, retainedBody) {
		t.Fatalf("retained memory blob = %q error %v", body, err)
	}
	if _, err := store.Read(pruned); !errors.Is(err, ErrProfileContentBlobNotFound) {
		t.Fatalf("pruned memory blob error = %v", err)
	}
	if err := store.Prune(map[string]model.ProfileContentDescriptor{
		"wrong-key": retained,
	}); err == nil {
		t.Fatal("invalid memory blob roots were accepted")
	}
}

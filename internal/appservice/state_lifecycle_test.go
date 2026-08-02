package appservice

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestStateLifecycleFlushesPendingRuntimeState(t *testing.T) {
	svc, store, backend := newTransactionalServiceForTest()
	scheduleLifecycleRuntimeMutation(t, store, "pending-success")

	if err := svc.Flush(context.Background()); err != nil {
		t.Fatalf("Flush pending state: %v", err)
	}
	assertLifecycleBatchCleared(t, store)
	store.mu.Lock()
	gotID := store.state.LastProfileID
	generation := store.version.Generation
	store.mu.Unlock()
	if gotID != "pending-success" || generation != 2 {
		t.Fatalf("flushed state = id %q generation %d, want pending-success/2", gotID, generation)
	}
	state, _, _, err := decodeStateSnapshot(backend.currentSnapshot())
	if err != nil || state.LastProfileID != "pending-success" {
		t.Fatalf("durable state = id %q error %v", state.LastProfileID, err)
	}
}

func TestStateLifecycleFlushReturnsFailureAndRestoresPendingBaseline(t *testing.T) {
	svc, store, backend := newTransactionalServiceForTest()
	scheduleLifecycleRuntimeMutation(t, store, "must-rollback")
	backend.failNext(errors.New("injected pending flush failure"))

	err := svc.Flush(context.Background())
	if err == nil || !strings.Contains(err.Error(), "injected pending flush failure") {
		t.Fatalf("Flush error = %v, want injected failure", err)
	}
	assertLifecycleBatchCleared(t, store)
	store.mu.Lock()
	gotID := store.state.LastProfileID
	status := store.lifecycle
	store.mu.Unlock()
	if gotID != "" || status != stateLifecycleOpen {
		t.Fatalf("failed flush state = id %q lifecycle %d, want rolled back/open", gotID, status)
	}
}

func TestStateLifecycleFlushReportsAndRepairsUncertainCommit(t *testing.T) {
	svc, store, backend := newTransactionalServiceForTest()
	scheduleLifecycleRuntimeMutation(t, store, "uncertain-installed")
	backend.failNext(&snapshotCommitError{err: errors.New("injected uncertain directory sync")})

	err := svc.Flush(context.Background())
	if err == nil || !snapshotWasReplaced(err) {
		t.Fatalf("Flush error = %v, want replaced-but-uncertain result", err)
	}
	store.mu.Lock()
	gotID := store.state.LastProfileID
	generation := store.version.Generation
	uncertain := store.durabilityUncertain
	store.mu.Unlock()
	if gotID != "uncertain-installed" || generation != 3 || uncertain {
		t.Fatalf("repaired state = id %q generation %d uncertain %t, want installed/3/false", gotID, generation, uncertain)
	}
	if err := svc.Flush(context.Background()); err != nil {
		t.Fatalf("second Flush after repaired uncertainty: %v", err)
	}
}

func TestStateLifecycleFlushConsumesAsyncErrorWithoutPendingTimer(t *testing.T) {
	svc, store, backend := newTransactionalServiceForTest()
	scheduleLifecycleRuntimeMutation(t, store, "async-failure")
	backend.failNext(errors.New("injected async failure"))
	store.flushRuntimeSave()
	assertLifecycleBatchCleared(t, store)

	err := svc.Flush(context.Background())
	if err == nil || !strings.Contains(err.Error(), "injected async failure") {
		t.Fatalf("Flush error = %v, want deferred async failure", err)
	}
	store.mu.Lock()
	remaining := store.runtimeSaveErr
	gotID := store.state.LastProfileID
	store.mu.Unlock()
	if remaining != nil || gotID != "" {
		t.Fatalf("async failure after Flush = remaining %v id %q, want consumed/rolled back", remaining, gotID)
	}
	if err := svc.Flush(context.Background()); err != nil {
		t.Fatalf("second Flush after consumed async failure: %v", err)
	}
}

func TestStateLifecycleCloseIsIdempotentAndFailsClosed(t *testing.T) {
	svc := New()
	store := svc.stateStore()
	store.mu.Lock()
	if err := store.mutateAndSaveLocked(func() { store.state.LastProfileID = "memory" }); err != nil {
		store.mu.Unlock()
		t.Fatalf("seed memory store: %v", err)
	}
	store.mu.Unlock()

	if err := svc.Close(); err != nil {
		t.Fatalf("Close memory service: %v", err)
	}
	if err := svc.Close(); err != nil {
		t.Fatalf("repeated Close: %v", err)
	}
	if err := svc.Flush(context.Background()); !errors.Is(err, ErrServiceClosed) {
		t.Fatalf("Flush after Close error = %v, want ErrServiceClosed", err)
	}
	store.mu.Lock()
	mutated := false
	err := store.mutateAndSaveLocked(func() {
		mutated = true
		store.state.LastProfileID = "orphan"
	})
	state := store.state.LastProfileID
	timer := store.runtimeSaveTimer
	store.mu.Unlock()
	if !errors.Is(err, ErrServiceClosed) || mutated || state != "memory" || timer != nil {
		t.Fatalf("closed mutation = error %v invoked %t state %q timer %v", err, mutated, state, timer)
	}

	// Closed stores expose their final snapshot to already-acquired readers,
	// but never normalize or mutate it.
	list, err := svc.ListProfiles(context.Background())
	if err != nil || list.ActiveProfileID != "memory" {
		t.Fatalf("closed snapshot read = %#v error %v", list, err)
	}
}

func TestStateLifecycleCloseReleasesRuntimeHistoryDatabase(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	svc := newServiceWithStore(store)
	if _, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "close-runtime-history.yaml",
		Content:    transactionProfileContent(t),
	}); err != nil {
		t.Fatalf("save profile: %v", err)
	}
	reference := store.runtimeHistoryRef
	if err := svc.Close(); err != nil {
		t.Fatalf("Close file service: %v", err)
	}
	if _, _, err := store.runtimeHistory.Load(reference); err == nil {
		t.Fatal("runtime history load after Close error = nil")
	}
	if err := svc.Close(); err != nil {
		t.Fatalf("repeated Close: %v", err)
	}
}

func TestStateLifecycleCloseFailureLeavesServiceOpenForRetry(t *testing.T) {
	svc, store, backend := newTransactionalServiceForTest()
	scheduleLifecycleRuntimeMutation(t, store, "must-rollback-before-close")
	backend.failNext(errors.New("injected close flush failure"))

	err := svc.Close()
	if err == nil || !strings.Contains(err.Error(), "injected close flush failure") {
		t.Fatalf("Close error = %v, want injected failure", err)
	}
	store.mu.Lock()
	status := store.lifecycle
	store.mu.Unlock()
	if status != stateLifecycleOpen {
		t.Fatalf("lifecycle after failed Close = %d, want open", status)
	}
	if err := svc.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	store.mu.Lock()
	status = store.lifecycle
	store.mu.Unlock()
	if status != stateLifecycleClosed {
		t.Fatalf("lifecycle after retry Close = %d, want closed", status)
	}
}

func TestStateLifecycleTimerAndCloseRaceHasSingleCommitAndNoTimer(t *testing.T) {
	backend := newBlockingSnapshotBackend()
	store := newTestStoreWithBackend(backend)
	svc := newServiceWithStore(store)
	scheduleLifecycleRuntimeMutation(t, store, "racing-close")

	asyncDone := make(chan struct{})
	go func() {
		store.flushRuntimeSave()
		close(asyncDone)
	}()
	<-backend.commitStarted
	closeDone := make(chan error, 1)
	go func() { closeDone <- svc.Close() }()
	close(backend.releaseCommit)

	select {
	case <-asyncDone:
	case <-time.After(2 * time.Second):
		t.Fatal("async timer flush did not finish")
	}
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("Close racing timer: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close racing timer did not finish")
	}
	store.mu.Lock()
	status := store.lifecycle
	pending := store.runtimeSavePending
	timer := store.runtimeSaveTimer
	store.mu.Unlock()
	if status != stateLifecycleClosed || pending || timer != nil || backend.commitCount() != 1 {
		t.Fatalf("race result = lifecycle %d pending %t timer %v commits %d", status, pending, timer, backend.commitCount())
	}
}

func TestInitializeDefaultStoreFlushesThenClosesOldService(t *testing.T) {
	dataDir := t.TempDir()
	oldStore, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new old store: %v", err)
	}
	old := newServiceWithStore(oldStore)
	installDefaultServiceForLifecycleTest(t, old)
	scheduleLifecycleRuntimeMutation(t, oldStore, "survives-same-directory-swap")

	if err := ReplaceDefaultStore(dataDir); err != nil {
		t.Fatalf("initialize replacement: %v", err)
	}
	newService := defaultService()
	if newService == old {
		t.Fatal("initialize retained old Service")
	}
	newStore := newService.stateStore()
	newStore.mu.Lock()
	gotID := newStore.state.LastProfileID
	newStore.mu.Unlock()
	if gotID != "survives-same-directory-swap" {
		t.Fatalf("replacement loaded profile id %q", gotID)
	}
	oldStore.mu.Lock()
	oldStatus := oldStore.lifecycle
	oldMutation := oldStore.mutateAndSaveLocked(func() { oldStore.state.LastProfileID = "orphan" })
	oldStore.mu.Unlock()
	if oldStatus != stateLifecycleClosed || !errors.Is(oldMutation, ErrServiceClosed) {
		t.Fatalf("old store after replacement = lifecycle %d mutation %v", oldStatus, oldMutation)
	}
}

func TestInitializeDefaultStoreFailureThawsOldService(t *testing.T) {
	old := New()
	installDefaultServiceForLifecycleTest(t, old)
	invalidDataDir := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(invalidDataDir, []byte("file"), 0o600); err != nil {
		t.Fatalf("create invalid data dir: %v", err)
	}

	err := ReplaceDefaultStore(invalidDataDir)
	if err == nil {
		t.Fatal("initialize invalid data dir error = nil")
	}
	if defaultService() != old {
		t.Fatal("failed initialize replaced default Service")
	}
	store := old.stateStore()
	store.mu.Lock()
	status := store.lifecycle
	mutationErr := store.mutateAndSaveLocked(func() { store.state.LastProfileID = "still-writable" })
	gotID := store.state.LastProfileID
	store.mu.Unlock()
	if status != stateLifecycleOpen || mutationErr != nil || gotID != "still-writable" {
		t.Fatalf("old service after failed initialize = lifecycle %d mutation %v id %q", status, mutationErr, gotID)
	}
}

func TestInitializeDefaultStoreStopsOnOldFlushFailure(t *testing.T) {
	old, store, backend := newTransactionalServiceForTest()
	installDefaultServiceForLifecycleTest(t, old)
	scheduleLifecycleRuntimeMutation(t, store, "must-not-be-silently-swapped")
	backend.failNext(errors.New("injected initialize flush failure"))

	err := ReplaceDefaultStore(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "injected initialize flush failure") {
		t.Fatalf("initialize error = %v, want old flush failure", err)
	}
	if defaultService() != old {
		t.Fatal("initialize replaced service after old flush failure")
	}
	store.mu.Lock()
	status := store.lifecycle
	gotID := store.state.LastProfileID
	store.mu.Unlock()
	if status != stateLifecycleOpen || gotID != "" {
		t.Fatalf("old store after failed swap = lifecycle %d id %q, want open durable baseline", status, gotID)
	}
}

func TestReplaceDefaultStoreRejectsUnsafePathsBeforeReplacement(t *testing.T) {
	old := New()
	installDefaultServiceForLifecycleTest(t, old)
	for name, dataDir := range map[string]string{
		"relative":   "relative/state",
		"control":    "/tmp/netpilot\nstate",
		"not-clean":  "/tmp/netpilot/../state",
		"over-limit": "/" + strings.Repeat("a", maxDefaultStoreDataDirBytes),
	} {
		t.Run(name, func(t *testing.T) {
			if err := ReplaceDefaultStore(dataDir); err == nil {
				t.Fatalf("ReplaceDefaultStore(%q) error = nil", dataDir)
			}
			if defaultService() != old {
				t.Fatal("unsafe path replaced the default service")
			}
		})
	}
}

func scheduleLifecycleRuntimeMutation(t *testing.T, store *stateStore, profileID string) {
	t.Helper()
	store.mu.Lock()
	store.lastRuntimeSaveAt = time.Now()
	err := store.mutateAndSaveRuntimeLocked(func() { store.state.LastProfileID = profileID })
	pending := store.runtimeSavePending
	timer := store.runtimeSaveTimer
	store.mu.Unlock()
	if err != nil || !pending || timer == nil {
		t.Fatalf("schedule runtime mutation = error %v pending %t timer %v", err, pending, timer)
	}
}

func assertLifecycleBatchCleared(t *testing.T, store *stateStore) {
	t.Helper()
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.runtimeSavePending || store.runtimeSaveTimer != nil || store.runtimeSaveBaseline != nil {
		t.Fatalf("runtime batch not cleared: pending %t timer %v baseline %v", store.runtimeSavePending, store.runtimeSaveTimer, store.runtimeSaveBaseline)
	}
}

func installDefaultServiceForLifecycleTest(t *testing.T, service *Service) {
	t.Helper()
	defaultState.Lock()
	defaultState.service = service
	defaultState.Unlock()
	t.Cleanup(func() {
		defaultState.Lock()
		defaultState.service = newServiceWithStore(newMemoryStore())
		defaultState.Unlock()
	})
}

type blockingSnapshotBackend struct {
	mu            sync.Mutex
	current       []byte
	previous      []byte
	commits       int
	commitStarted chan struct{}
	releaseCommit chan struct{}
	startOnce     sync.Once
}

func newBlockingSnapshotBackend() *blockingSnapshotBackend {
	return &blockingSnapshotBackend{
		commitStarted: make(chan struct{}),
		releaseCommit: make(chan struct{}),
	}
}

func (b *blockingSnapshotBackend) ReadCurrent() ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.current == nil {
		return nil, fs.ErrNotExist
	}
	return append([]byte(nil), b.current...), nil
}

func (b *blockingSnapshotBackend) ReadPrevious() ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.previous == nil {
		return nil, fs.ErrNotExist
	}
	return append([]byte(nil), b.previous...), nil
}

func (b *blockingSnapshotBackend) Commit(current, previous []byte) error {
	b.startOnce.Do(func() { close(b.commitStarted) })
	<-b.releaseCommit
	b.mu.Lock()
	defer b.mu.Unlock()
	b.commits++
	b.current = append(b.current[:0], current...)
	b.previous = append(b.previous[:0], previous...)
	return nil
}

func (b *blockingSnapshotBackend) commitCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.commits
}

func TestClosedServiceRejectsStatefulAPIMutation(t *testing.T) {
	svc := New()
	if err := svc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	_, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "closed.yaml",
		Content:    transactionProfileContent(t),
	})
	if !errors.Is(err, ErrServiceClosed) {
		t.Fatalf("SaveProfile after Close error = %v, want ErrServiceClosed", err)
	}
}

func TestStateLifecycleSnapshotIsStableAfterClose(t *testing.T) {
	svc := New()
	store := svc.stateStore()
	store.mu.Lock()
	store.state.LastProfileID = "stable"
	before := cloneStateFile(store.state)
	store.mu.Unlock()
	if err := svc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	store.mu.Lock()
	after := cloneStateFile(store.state)
	store.mu.Unlock()
	if !reflect.DeepEqual(after, before) {
		t.Fatalf("closed memory snapshot changed\n got: %#v\nwant: %#v", after, before)
	}
}

package appservice

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

func TestStateSnapshotFileReadIsBoundedBeforeDecode(t *testing.T) {
	path := filepath.Join(t.TempDir(), stateFileName)
	if err := os.WriteFile(path, []byte(strings.Repeat("x", 17)), 0o600); err != nil {
		t.Fatalf("write oversized snapshot fixture: %v", err)
	}
	if _, err := readFileBounded(path, 16); !errors.Is(err, ErrStateSnapshotTooLarge) {
		t.Fatalf("bounded read error = %v, want ErrStateSnapshotTooLarge", err)
	}
}

func TestStateSnapshotCapacityBoundary(t *testing.T) {
	content := marshalEnvelopeForTest(t, stateEnvelope{
		SchemaVersion: currentStateSchema,
		Lineage:       statePersistenceTestLineage,
		Generation:    7,
		State:         emptyState(),
	})

	if _, version, _, err := decodeStateSnapshotWithLimit(content, len(content)); err != nil {
		t.Fatalf("decode snapshot at exact capacity: %v", err)
	} else if version.Generation != 7 {
		t.Fatalf("decoded generation = %d, want 7", version.Generation)
	}
	if _, _, _, err := decodeStateSnapshotWithLimit(content, len(content)-1); !errors.Is(err, ErrStateSnapshotTooLarge) {
		t.Fatalf("decode over-capacity error = %v, want ErrStateSnapshotTooLarge", err)
	}
}

func TestStateSnapshotCapacityFailureRollsBackTransaction(t *testing.T) {
	svc, store, backend := newTransactionalServiceForTest()
	before := stateSnapshotForTest(store)
	store.stateSnapshotBytesLimit = 1

	_, err := svc.SaveProfile(t.Context(), model.ImportProfileRequest{
		SourceName: "capacity.yaml",
		Content:    transactionProfileContent(t),
	})
	if !errors.Is(err, ErrStateSnapshotTooLarge) {
		t.Fatalf("SaveProfile error = %v, want ErrStateSnapshotTooLarge", err)
	}
	assertStoreStateForTest(t, store, before)
	if got := backend.currentSnapshot(); got != nil {
		t.Fatalf("capacity rejection committed %d bytes", len(got))
	}
}

func TestStateSnapshotCapacityRecoversPreviousWithoutInstallingOversizedCurrent(t *testing.T) {
	previous := marshalEnvelopeForTest(t, stateEnvelope{
		SchemaVersion: currentStateSchema,
		Lineage:       statePersistenceTestLineage,
		Generation:    5,
		State: stateFile{
			LastProfileID:             "previous-capacity-safe",
			MutationJournalGeneration: 1,
		},
	})
	limit := len(previous) + 256
	oversizedCurrent := append(append([]byte(nil), previous...), []byte(strings.Repeat("x", limit))...)
	backend := &faultSnapshotBackend{
		current:  oversizedCurrent,
		previous: append([]byte(nil), previous...),
	}
	store := newTestStoreWithBackend(backend)
	store.stateSnapshotBytesLimit = limit

	if err := store.load(); err != nil {
		t.Fatalf("recover capacity-safe previous snapshot: %v", err)
	}
	if store.state.LastProfileID != "previous-capacity-safe" || store.version.Generation != 1 || store.version.Lineage == statePersistenceTestLineage {
		t.Fatalf("recovered state = profile %q version %#v", store.state.LastProfileID, store.version)
	}
	repaired := backend.currentSnapshot()
	if len(repaired) == 0 || len(repaired) > limit {
		t.Fatalf("repaired current size = %d, want 1-%d", len(repaired), limit)
	}
	if reflect.DeepEqual(repaired, oversizedCurrent) {
		t.Fatal("oversized current snapshot remained installed")
	}
}

func TestStateSnapshotCapacityRejectsWhenCurrentAndPreviousExceedLimit(t *testing.T) {
	limit := 512
	oversized := []byte(strings.Repeat("x", limit+1))
	backend := &faultSnapshotBackend{
		current:  append([]byte(nil), oversized...),
		previous: append([]byte(nil), oversized...),
	}
	store := newTestStoreWithBackend(backend)
	store.stateSnapshotBytesLimit = limit

	err := store.load()
	if !errors.Is(err, ErrStateSnapshotTooLarge) || !strings.Contains(err.Error(), "no valid snapshot") {
		t.Fatalf("load error = %v, want no valid capacity-safe snapshot", err)
	}
	if store.state.LastProfileID != "" || store.version.Generation != 1 {
		t.Fatalf("failed load installed state: profile %q version %#v", store.state.LastProfileID, store.version)
	}
}

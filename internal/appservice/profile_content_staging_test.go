package appservice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestProfileContentStagingMemoryLifecycleIsBoundedAndIdempotent(t *testing.T) {
	svc := New()
	now := time.Now().UTC().Truncate(time.Millisecond)
	content := []byte("proxies: []\n#" + strings.Repeat("x", MaxProfileContentChunkBytes+37))
	lease := profileContentLeaseForTest("memory-lifecycle", content, now)

	begun, err := svc.BeginProfileContent(context.Background(), lease, now)
	if err != nil || begun.State != model.PutProfileContentUploading || begun.BytesReceived != 0 || begun.Replayed {
		t.Fatalf("begin = %#v error %v", begun, err)
	}
	replayedBegin, err := svc.BeginProfileContent(context.Background(), lease, now)
	if err != nil || !replayedBegin.Replayed {
		t.Fatalf("replayed begin = %#v error %v", replayedBegin, err)
	}

	first := content[:MaxProfileContentChunkBytes]
	firstHash := canonicalProfileContentBytesSHA256(first)
	appended, err := svc.AppendProfileContent(context.Background(), lease, 0, first, firstHash, now)
	if err != nil || appended.BytesReceived != uint64(len(first)) || appended.Replayed {
		t.Fatalf("first append = %#v error %v", appended, err)
	}
	duplicate, err := svc.AppendProfileContent(context.Background(), lease, 0, first, firstHash, now)
	if err != nil || !duplicate.Replayed || duplicate.BytesReceived != uint64(len(first)) {
		t.Fatalf("duplicate append = %#v error %v", duplicate, err)
	}
	if _, err := svc.AppendProfileContent(
		context.Background(),
		lease,
		uint64(len(first)+1),
		content[len(first):],
		canonicalProfileContentBytesSHA256(content[len(first):]),
		now,
	); !errors.Is(err, ErrProfileContentStageConflict) {
		t.Fatalf("gapped append error = %v, want conflict", err)
	}
	if _, err := svc.AppendProfileContent(
		context.Background(),
		lease,
		uint64(len(first)),
		bytes.Repeat([]byte{'x'}, MaxProfileContentChunkBytes+1),
		canonicalProfileContentBytesSHA256(bytes.Repeat([]byte{'x'}, MaxProfileContentChunkBytes+1)),
		now,
	); !errors.Is(err, ErrProfileContentStageInvalid) {
		t.Fatalf("oversized chunk error = %v, want invalid", err)
	}

	second := content[len(first):]
	if _, err := svc.AppendProfileContent(
		context.Background(),
		lease,
		uint64(len(first)),
		second,
		canonicalProfileContentBytesSHA256(second),
		now,
	); err != nil {
		t.Fatalf("second append: %v", err)
	}
	finalized, err := svc.FinalizeProfileContent(context.Background(), lease, now)
	if err != nil || finalized.State != model.PutProfileContentComplete || finalized.Replayed {
		t.Fatalf("finalize = %#v error %v", finalized, err)
	}
	replayedFinalize, err := svc.FinalizeProfileContent(context.Background(), lease, now)
	if err != nil || !replayedFinalize.Replayed {
		t.Fatalf("replayed finalize = %#v error %v", replayedFinalize, err)
	}
	resolved, err := svc.ResolveProfileContent(context.Background(), lease, now)
	if err != nil || !bytes.Equal(resolved, content) {
		t.Fatalf("resolved content length = %d error %v", len(resolved), err)
	}

	released, err := svc.ReleaseProfileContent(context.Background(), lease, now)
	if err != nil || released.State != model.PutProfileContentReleased || released.Replayed {
		t.Fatalf("release = %#v error %v", released, err)
	}
	replayedRelease, err := svc.ReleaseProfileContent(context.Background(), lease, now)
	if err != nil || !replayedRelease.Replayed {
		t.Fatalf("replayed release = %#v error %v", replayedRelease, err)
	}
	if _, err := svc.ResolveProfileContent(context.Background(), lease, now); !errors.Is(err, ErrProfileContentStageConflict) {
		t.Fatalf("resolve released error = %v, want conflict", err)
	}
}

func TestProfileContentStagingQuotaAndTTLGC(t *testing.T) {
	svc := New()
	now := time.Now().UTC().Truncate(time.Millisecond)
	content := []byte("proxies: []\n")
	for index := 0; index < maxStagedProfileContents; index++ {
		lease := profileContentLeaseForTest("quota-"+string(rune('a'+index)), content, now)
		lease.ExpiresUnixMS = now.Add(10 * time.Minute).UnixMilli()
		if _, err := svc.BeginProfileContent(context.Background(), lease, now); err != nil {
			t.Fatalf("begin quota stage %d: %v", index, err)
		}
	}
	extra := profileContentLeaseForTest("quota-overflow", content, now)
	extra.ExpiresUnixMS = now.Add(10 * time.Minute).UnixMilli()
	if _, err := svc.BeginProfileContent(context.Background(), extra, now); !errors.Is(err, ErrProfileContentStageCapacity) {
		t.Fatalf("overflow stage error = %v, want capacity", err)
	}

	afterExpiry := now.Add(11 * time.Minute)
	reclaimed := profileContentLeaseForTest("quota-reclaimed", content, afterExpiry)
	if _, err := svc.BeginProfileContent(context.Background(), reclaimed, afterExpiry); err != nil {
		t.Fatalf("begin after TTL GC: %v", err)
	}
	if _, err := svc.QueryProfileContent(context.Background(), extra, afterExpiry); !errors.Is(err, ErrProfileContentStageExpired) {
		t.Fatalf("expired lease query error = %v, want expired", err)
	}
}

func TestProfileContentStagingBoundsReleasedRecordsAndMutationPins(t *testing.T) {
	svc := New()
	now := time.Now().UTC().Truncate(time.Millisecond)
	content := []byte("proxies: []\n")
	for index := 0; index < maxStagedProfileRecords; index++ {
		lease := profileContentLeaseForTest(fmt.Sprintf("released-record-%d", index), content, now)
		if _, err := svc.BeginProfileContent(context.Background(), lease, now); err != nil {
			t.Fatalf("begin released record %d: %v", index, err)
		}
		if _, err := svc.ReleaseProfileContent(context.Background(), lease, now); err != nil {
			t.Fatalf("release record %d: %v", index, err)
		}
	}
	overflow := profileContentLeaseForTest("released-record-overflow", content, now)
	if _, err := svc.BeginProfileContent(context.Background(), overflow, now); !errors.Is(err, ErrProfileContentStageCapacity) {
		t.Fatalf("released record overflow error = %v, want capacity", err)
	}

	staging := svc.stateStore().profileContentStaging
	descriptor := model.ProfileContentDescriptor{
		ContentSizeBytes: uint64(len(content)),
		ContentSHA256:    canonicalProfileContentBytesSHA256(content),
	}
	for index := 0; index < maxPinnedProfileContents; index++ {
		if err := staging.pinMutation(
			fmt.Sprintf("pin-capacity-%d", index),
			descriptor,
			nil,
			content,
			now,
		); err != nil {
			t.Fatalf("pin mutation %d: %v", index, err)
		}
	}
	if err := staging.pinMutation(
		"pin-capacity-overflow",
		descriptor,
		nil,
		content,
		now,
	); !errors.Is(err, ErrProfileContentStageCapacity) {
		t.Fatalf("mutation pin overflow error = %v, want capacity", err)
	}
}

func TestProfileContentStagingFileStoreRecoversOneMiBAcrossRestart(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("create file store: %v", err)
	}
	svc := newServiceWithStore(store)
	now := time.Now().UTC().Truncate(time.Millisecond)
	content := bytes.Repeat([]byte{'x'}, MaxProfileContentBytes)
	content[0] = '#'
	lease := profileContentLeaseForTest("file-one-mib", content, now)
	if _, err := svc.BeginProfileContent(context.Background(), lease, now); err != nil {
		t.Fatalf("begin one MiB stage: %v", err)
	}
	for offset := 0; offset < len(content); {
		end := offset + MaxProfileContentChunkBytes
		if end > len(content) {
			end = len(content)
		}
		chunk := content[offset:end]
		if _, err := svc.AppendProfileContent(
			context.Background(),
			lease,
			uint64(offset),
			chunk,
			canonicalProfileContentBytesSHA256(chunk),
			now,
		); err != nil {
			t.Fatalf("append one MiB stage at %d: %v", offset, err)
		}
		offset = end
	}
	if _, err := svc.FinalizeProfileContent(context.Background(), lease, now); err != nil {
		t.Fatalf("finalize one MiB stage: %v", err)
	}

	reloaded, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reload file store: %v", err)
	}
	reloadedService := newServiceWithStore(reloaded)
	resolved, err := reloadedService.ResolveProfileContent(context.Background(), lease, now.Add(time.Second))
	if err != nil || !bytes.Equal(resolved, content) {
		t.Fatalf("resolve reloaded one MiB stage length = %d error %v", len(resolved), err)
	}
	if _, err := reloadedService.ReleaseProfileContent(context.Background(), lease, now.Add(time.Second)); err != nil {
		t.Fatalf("release reloaded stage: %v", err)
	}
	reloadedAgain, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reload released file store: %v", err)
	}
	status, err := newServiceWithStore(reloadedAgain).QueryProfileContent(
		context.Background(),
		lease,
		now.Add(2*time.Second),
	)
	if err != nil || status.State != model.PutProfileContentReleased {
		t.Fatalf("released tombstone after restart = %#v error %v", status, err)
	}
}

func TestProfileContentFileStoreGCReclaimsExpiredAndOrphanArtifacts(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("create file store: %v", err)
	}
	svc := newServiceWithStore(store)
	now := time.Now().UTC().Truncate(time.Millisecond)
	content := []byte("proxies: []\n")
	for index := 0; index < maxStagedProfileContents; index++ {
		lease := profileContentLeaseForTest("file-gc-"+string(rune('a'+index)), content, now)
		lease.ExpiresUnixMS = now.Add(time.Minute).UnixMilli()
		if _, err := svc.BeginProfileContent(context.Background(), lease, now); err != nil {
			t.Fatalf("begin file GC stage %d: %v", index, err)
		}
	}
	stageDir := filepath.Join(dataDir, "profile-content", "stages")
	orphan := filepath.Join(stageDir, strings.Repeat("f", 64)+".blob")
	if err := os.WriteFile(orphan, []byte("orphan"), 0o600); err != nil {
		t.Fatalf("write orphan stage artifact: %v", err)
	}
	afterExpiry := now.Add(2 * time.Minute)
	reclaimed := profileContentLeaseForTest("file-gc-reclaimed", content, afterExpiry)
	if _, err := svc.BeginProfileContent(context.Background(), reclaimed, afterExpiry); err != nil {
		t.Fatalf("begin after file GC: %v", err)
	}
	if _, err := os.Stat(orphan); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("orphan stage artifact stat error = %v, want not exist", err)
	}
	manifests, err := filepath.Glob(filepath.Join(stageDir, "*.json"))
	if err != nil || len(manifests) != 1 {
		t.Fatalf("stage manifests after GC = %v error %v", manifests, err)
	}
}

func TestFileMutationPinRecoversWithoutLeaseAndNeverJournalsBodyOrToken(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("create file store: %v", err)
	}
	if _, err := store.coreState.history.db.Exec(`
CREATE TRIGGER fail_terminal_core_business_update
BEFORE UPDATE OF payload ON core_business_state
BEGIN
    SELECT RAISE(ABORT, 'injected terminal persistence failure');
END`); err != nil {
		t.Fatalf("install Core SQLite failure trigger: %v", err)
	}
	svc := newServiceWithStore(store)
	now := mutationTestNow
	content := []byte("proxies: []\n# mutation-pin-secret\n")
	lease := profileContentLeaseForTest("secret-bearer-token", content, now)
	if _, err := svc.BeginProfileContent(context.Background(), lease, now); err != nil {
		t.Fatalf("begin staged mutation content: %v", err)
	}
	if _, err := svc.AppendProfileContent(
		context.Background(),
		lease,
		0,
		content,
		canonicalProfileContentBytesSHA256(content),
		now,
	); err != nil {
		t.Fatalf("append staged mutation content: %v", err)
	}
	if _, err := svc.FinalizeProfileContent(context.Background(), lease, now); err != nil {
		t.Fatalf("finalize staged mutation content: %v", err)
	}
	payload := model.SaveProfileMutationRequest{
		SourceName:        "pinned.yaml",
		ContentDescriptor: lease.Descriptor,
	}
	request := mutationRequestForTest(t, now, 77_001, CoreMutationSaveProfile, payload)
	request.ProfileContentLease = &lease
	first := executeMutationForTest(t, svc, request, now)
	if first.State != MutationStateReserved || first.ErrorCode != "persistence_failed" {
		t.Fatalf("terminal failure outcome = %#v", first)
	}
	if _, err := store.coreState.history.db.Exec(
		"DROP TRIGGER fail_terminal_core_business_update",
	); err != nil {
		t.Fatalf("remove Core SQLite failure trigger: %v", err)
	}
	var privatePayload []byte
	if err := store.coreState.history.db.QueryRow(
		"SELECT payload FROM core_mutation_journal WHERE logical_id = ?",
		request.LogicalID,
	).Scan(&privatePayload); err != nil {
		t.Fatalf("read reserved Core mutation: %v", err)
	}
	if bytes.Contains(privatePayload, content) ||
		bytes.Contains(privatePayload, []byte(lease.OpaqueToken)) ||
		bytes.Contains(privatePayload, []byte(`"content"`)) {
		t.Fatalf("reserved journal leaked body or bearer token: %s", privatePayload)
	}

	reloaded, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reload reserved mutation and pin: %v", err)
	}
	reloadedService := newServiceWithStore(reloaded)
	resumed, err := reloadedService.resumeCoreMutationAt(
		context.Background(),
		CoreMutationResumeRequest{LogicalID: request.LogicalID},
		now.Add(time.Second),
	)
	if err != nil || resumed.State != MutationStateCommitted {
		t.Fatalf("resume without lease = %#v error %v", resumed, err)
	}
	pinArtifacts, err := filepath.Glob(filepath.Join(dataDir, "profile-content", "pins", "*"))
	if err != nil || len(pinArtifacts) != 0 {
		t.Fatalf("terminal mutation pin artifacts = %v error %v", pinArtifacts, err)
	}
	request.ProfileContentLease = nil
	replayed := executeMutationForTest(t, reloadedService, request, now.Add(2*time.Second))
	if !replayed.Replayed || replayed.State != MutationStateCommitted {
		t.Fatalf("terminal replay without lease = %#v", replayed)
	}
}

func TestProfileContentDescriptorRejectsOverFourMiBTransfer(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	lease := profileContentLeaseForTest("too-large", []byte("x"), now)
	lease.Descriptor.ContentSizeBytes = MaxProfileTransferBytes + 1
	if _, err := New().BeginProfileContent(context.Background(), lease, now); !errors.Is(err, ErrProfileContentStageInvalid) {
		t.Fatalf("oversized descriptor error = %v, want invalid", err)
	}
}

func TestProfileContentStagingBlocksWritesAfterCloseButAllowsRelease(t *testing.T) {
	svc := New()
	now := time.Now().UTC().Truncate(time.Millisecond)
	content := []byte("proxies: []\n")
	lease := profileContentLeaseForTest("close-release", content, now)
	if _, err := svc.BeginProfileContent(context.Background(), lease, now); err != nil {
		t.Fatalf("begin before close: %v", err)
	}
	if err := svc.Close(); err != nil {
		t.Fatalf("close service: %v", err)
	}
	if _, err := svc.AppendProfileContent(
		context.Background(),
		lease,
		0,
		content,
		canonicalProfileContentBytesSHA256(content),
		now,
	); !errors.Is(err, ErrServiceClosed) {
		t.Fatalf("append after close error = %v, want ErrServiceClosed", err)
	}
	if _, err := svc.ReleaseProfileContent(context.Background(), lease, now); err != nil {
		t.Fatalf("release after close: %v", err)
	}
}

func profileContentLeaseForTest(
	token string,
	content []byte,
	now time.Time,
) model.ProfileContentLease {
	return model.ProfileContentLease{
		OpaqueToken: token,
		Descriptor: model.ProfileContentDescriptor{
			ContentSizeBytes: uint64(len(content)),
			ContentSHA256:    canonicalProfileContentBytesSHA256(content),
		},
		CreatedUnixMS: now.UnixMilli(),
		ExpiresUnixMS: now.Add(20 * time.Minute).UnixMilli(),
	}
}

type failNthDelegatingSnapshotBackend struct {
	mu       sync.Mutex
	delegate snapshotBackend
	commits  int
	failAt   int
	err      error
}

func (b *failNthDelegatingSnapshotBackend) ReadCurrent() ([]byte, error) {
	return b.delegate.ReadCurrent()
}

func (b *failNthDelegatingSnapshotBackend) ReadPrevious() ([]byte, error) {
	return b.delegate.ReadPrevious()
}

func (b *failNthDelegatingSnapshotBackend) Commit(current, previous []byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.commits++
	if b.commits == b.failAt {
		return b.err
	}
	return b.delegate.Commit(current, previous)
}

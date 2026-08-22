package appservice

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"sync"
	"time"
)

const (
	defaultRuntimePageSnapshotCapacity = 32
	defaultRuntimePageRecordCapacity   = 4096
	defaultRuntimePageByteCapacity     = 32 * 1024 * 1024
	defaultRuntimePageSnapshotTTL      = 2 * time.Minute
	runtimePageOpaqueTokenBytes        = 24
	runtimePageTokenAttempts           = 16
	maxRuntimePageTokenBytes           = 256
)

type runtimePageKind uint8

const (
	runtimePageKindObservation runtimePageKind = iota + 1
	runtimePageKindMetricSample
	runtimePageKindChange
	runtimePageKindTargetEvidence
	runtimePageKindDNSEvidence
	runtimePageKindEnhancementTargetCache
)

type runtimePageStoreSpec struct {
	kind           runtimePageKind
	snapshotPrefix string
	cursorPrefix   string
	tokenError     error
	capacityError  error
	tooLargeError  error
}

type runtimePageSnapshot struct {
	id             string
	kind           runtimePageKind
	createdAt      time.Time
	expiresAt      time.Time
	snapshotUnixMS int64
	pageSize       int
	recordCount    int
	retainedBytes  int
	cursorPrefix   string
	payload        any
	tokensByOffset map[int]string
}

type runtimePageCursor struct {
	snapshotID string
	kind       runtimePageKind
	offset     int
	pageSize   int
}

type runtimePageWindow struct {
	snapshot      *runtimePageSnapshot
	start         int
	end           int
	nextPageToken string
}

// runtimePageSnapshotStore is the single process-local capability and memory
// budget for observation, metric-sample, and runtime-change snapshots. Business
// capture, validation, ordering, cloning, and page projection remain
// operation-specific; only immutable snapshot retention is shared.
type runtimePageSnapshotStore struct {
	mu        sync.Mutex
	snapshots map[string]*runtimePageSnapshot
	cursors   map[string]runtimePageCursor

	// Tests may lower these limits. Zero selects the production default.
	capacity       int
	recordCapacity int
	byteCapacity   int
	ttl            time.Duration
	totalRecords   int
	totalBytes     int
}

func (store *runtimePageSnapshotStore) firstPage(
	spec runtimePageStoreSpec,
	snapshot *runtimePageSnapshot,
	now time.Time,
) (runtimePageWindow, error) {
	if snapshot == nil ||
		spec.kind == 0 ||
		spec.snapshotPrefix == "" ||
		spec.cursorPrefix == "" ||
		spec.tokenError == nil ||
		spec.capacityError == nil ||
		spec.tooLargeError == nil ||
		snapshot.kind != spec.kind ||
		snapshot.pageSize <= 0 ||
		snapshot.recordCount < 0 ||
		snapshot.retainedBytes < 0 ||
		snapshot.payload == nil {
		return runtimePageWindow{}, errors.New("runtime page snapshot is invalid")
	}
	end := min(snapshot.pageSize, snapshot.recordCount)

	store.mu.Lock()
	defer store.mu.Unlock()
	store.initializeLocked()
	store.pruneExpiredLocked(now)

	snapshotID, err := store.newUniqueTokenLocked(spec.snapshotPrefix)
	if err != nil {
		return runtimePageWindow{}, err
	}
	snapshot.id = snapshotID
	snapshot.createdAt = now
	snapshot.snapshotUnixMS = now.UnixMilli()
	snapshot.cursorPrefix = spec.cursorPrefix
	if snapshot.tokensByOffset == nil {
		snapshot.tokensByOffset = make(map[int]string)
	}
	if snapshot.retainedBytes > store.effectiveByteCapacityLocked() ||
		snapshot.recordCount > store.effectiveRecordCapacityLocked() {
		return runtimePageWindow{}, spec.tooLargeError
	}
	if end == snapshot.recordCount {
		return runtimePageWindow{snapshot: snapshot, end: end}, nil
	}
	if !store.evictForCapacityLocked(snapshot.recordCount, snapshot.retainedBytes) {
		return runtimePageWindow{}, spec.capacityError
	}

	snapshot.expiresAt = now.Add(store.effectiveTTLLocked())
	store.snapshots[snapshot.id] = snapshot
	store.totalRecords += snapshot.recordCount
	store.totalBytes += snapshot.retainedBytes

	nextToken, err := store.tokenForOffsetLocked(snapshot, end)
	if err != nil {
		store.removeSnapshotLocked(snapshot.id)
		return runtimePageWindow{}, err
	}
	return runtimePageWindow{
		snapshot:      snapshot,
		end:           end,
		nextPageToken: nextToken,
	}, nil
}

func (store *runtimePageSnapshotStore) continuationPage(
	spec runtimePageStoreSpec,
	pageToken string,
	now time.Time,
) (runtimePageWindow, error) {
	if len(pageToken) > maxRuntimePageTokenBytes {
		return runtimePageWindow{}, spec.tokenError
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	store.initializeLocked()
	store.pruneExpiredLocked(now)

	cursor, exists := store.cursors[pageToken]
	if !exists || cursor.kind != spec.kind {
		return runtimePageWindow{}, spec.tokenError
	}
	snapshot := store.snapshots[cursor.snapshotID]
	if snapshot == nil ||
		snapshot.kind != spec.kind ||
		snapshot.cursorPrefix != spec.cursorPrefix ||
		cursor.pageSize != snapshot.pageSize ||
		cursor.offset <= 0 ||
		cursor.offset >= snapshot.recordCount ||
		cursor.offset%snapshot.pageSize != 0 {
		return runtimePageWindow{}, spec.tokenError
	}

	end := min(cursor.offset+snapshot.pageSize, snapshot.recordCount)
	nextToken := ""
	if end < snapshot.recordCount {
		var err error
		nextToken, err = store.tokenForOffsetLocked(snapshot, end)
		if err != nil {
			return runtimePageWindow{}, err
		}
	}
	return runtimePageWindow{
		snapshot:      snapshot,
		start:         cursor.offset,
		end:           end,
		nextPageToken: nextToken,
	}, nil
}

func (store *runtimePageSnapshotStore) initializeLocked() {
	if store.snapshots == nil {
		store.snapshots = make(map[string]*runtimePageSnapshot)
	}
	if store.cursors == nil {
		store.cursors = make(map[string]runtimePageCursor)
	}
}

func (store *runtimePageSnapshotStore) effectiveCapacityLocked() int {
	if store.capacity > 0 {
		return store.capacity
	}
	return defaultRuntimePageSnapshotCapacity
}

func (store *runtimePageSnapshotStore) effectiveRecordCapacityLocked() int {
	if store.recordCapacity > 0 {
		return store.recordCapacity
	}
	return defaultRuntimePageRecordCapacity
}

func (store *runtimePageSnapshotStore) effectiveByteCapacityLocked() int {
	if store.byteCapacity > 0 {
		return store.byteCapacity
	}
	return defaultRuntimePageByteCapacity
}

func (store *runtimePageSnapshotStore) effectiveTTLLocked() time.Duration {
	if store.ttl > 0 {
		return store.ttl
	}
	return defaultRuntimePageSnapshotTTL
}

func (store *runtimePageSnapshotStore) pruneExpiredLocked(now time.Time) {
	for id, snapshot := range store.snapshots {
		if !now.Before(snapshot.expiresAt) {
			store.removeSnapshotLocked(id)
		}
	}
}

func (store *runtimePageSnapshotStore) evictForCapacityLocked(
	incomingRecords int,
	incomingBytes int,
) bool {
	capacity := store.effectiveCapacityLocked()
	recordCapacity := store.effectiveRecordCapacityLocked()
	byteCapacity := store.effectiveByteCapacityLocked()
	if incomingRecords > recordCapacity || incomingBytes > byteCapacity {
		return false
	}
	for len(store.snapshots) >= capacity ||
		store.totalRecords+incomingRecords > recordCapacity ||
		store.totalBytes+incomingBytes > byteCapacity {
		oldestID := ""
		var oldestCreatedAt time.Time
		for id, snapshot := range store.snapshots {
			if oldestID == "" ||
				snapshot.createdAt.Before(oldestCreatedAt) ||
				snapshot.createdAt.Equal(oldestCreatedAt) && id < oldestID {
				oldestID = id
				oldestCreatedAt = snapshot.createdAt
			}
		}
		if oldestID == "" {
			return false
		}
		store.removeSnapshotLocked(oldestID)
	}
	return true
}

func (store *runtimePageSnapshotStore) tokenForOffsetLocked(
	snapshot *runtimePageSnapshot,
	offset int,
) (string, error) {
	if token := snapshot.tokensByOffset[offset]; token != "" {
		return token, nil
	}
	token, err := store.newUniqueTokenLocked(snapshot.cursorPrefix)
	if err != nil {
		return "", err
	}
	snapshot.tokensByOffset[offset] = token
	store.cursors[token] = runtimePageCursor{
		snapshotID: snapshot.id,
		kind:       snapshot.kind,
		offset:     offset,
		pageSize:   snapshot.pageSize,
	}
	return token, nil
}

func (store *runtimePageSnapshotStore) newUniqueTokenLocked(prefix string) (string, error) {
	for attempt := 0; attempt < runtimePageTokenAttempts; attempt++ {
		token, err := newRuntimePageOpaqueToken(prefix)
		if err != nil {
			return "", fmt.Errorf("generate runtime page continuation: %w", err)
		}
		if _, exists := store.snapshots[token]; exists {
			continue
		}
		if _, exists := store.cursors[token]; !exists {
			return token, nil
		}
	}
	return "", errors.New("generate runtime page continuation: repeated identity collisions")
}

func newRuntimePageOpaqueToken(prefix string) (string, error) {
	random := make([]byte, runtimePageOpaqueTokenBytes)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return prefix + base64.RawURLEncoding.EncodeToString(random), nil
}

func (store *runtimePageSnapshotStore) removeSnapshotLocked(snapshotID string) {
	snapshot := store.snapshots[snapshotID]
	if snapshot == nil {
		return
	}
	for _, token := range snapshot.tokensByOffset {
		delete(store.cursors, token)
	}
	store.totalRecords -= snapshot.recordCount
	if store.totalRecords < 0 {
		store.totalRecords = 0
	}
	store.totalBytes -= snapshot.retainedBytes
	if store.totalBytes < 0 {
		store.totalBytes = 0
	}
	delete(store.snapshots, snapshotID)
}

func (store *runtimePageSnapshotStore) clear() {
	store.mu.Lock()
	defer store.mu.Unlock()
	store.snapshots = nil
	store.cursors = nil
	store.totalRecords = 0
	store.totalBytes = 0
}

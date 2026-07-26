package appservice

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/seanbao/netpilot/internal/model"
)

const (
	MaxProfileContentBytes      = 1 << 20
	MaxProfileContentChunkBytes = 48 << 10
	maxProfileContentReadBytes  = MaxProfileContentBytes
	maxProfileContentLeaseAge   = 30 * time.Minute
	maxStagedProfileContents    = 8
	maxStagedProfileRecords     = 64
	maxPinnedProfileContents    = 32
	maxProfileContentTokenBytes = 256
)

var (
	ErrProfileContentStageInvalid     = errors.New("profile content stage is invalid")
	ErrProfileContentStageConflict    = errors.New("profile content stage conflicts with existing state")
	ErrProfileContentStageNotFound    = errors.New("profile content stage was not found")
	ErrProfileContentStageExpired     = errors.New("profile content lease expired")
	ErrProfileContentStageCapacity    = errors.New("profile content staging capacity reached")
	ErrProfileContentStagePersistence = errors.New("profile content staging persistence failed")
)

type profileContentStageRecord struct {
	lease model.ProfileContentLease
	state model.PutProfileContentState
	data  []byte
}

type profileContentStageManifest struct {
	Descriptor    model.ProfileContentDescriptor `json:"descriptor"`
	CreatedUnixMS int64                          `json:"created_unix_ms"`
	ExpiresUnixMS int64                          `json:"expires_unix_ms"`
	State         model.PutProfileContentState   `json:"state"`
	BytesReceived uint64                         `json:"bytes_received"`
}

type profileContentPinManifest struct {
	Descriptor model.ProfileContentDescriptor `json:"descriptor"`
}

type profileContentStagingStore struct {
	mu      sync.Mutex
	root    string
	records map[string]*profileContentStageRecord
	pins    map[string][]byte
}

func newMemoryProfileContentStagingStore() *profileContentStagingStore {
	return &profileContentStagingStore{
		records: make(map[string]*profileContentStageRecord),
		pins:    make(map[string][]byte),
	}
}

func newFileProfileContentStagingStore(dataDir string) (*profileContentStagingStore, error) {
	root := filepath.Join(dataDir, "profile-content")
	for _, dir := range []string{
		filepath.Join(root, "stages"),
		filepath.Join(root, "pins"),
	} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("%w: create staging directory: %v", ErrProfileContentStagePersistence, err)
		}
	}
	store := &profileContentStagingStore{root: root}
	store.mu.Lock()
	err := store.cleanupExpiredLocked(time.Now())
	store.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return store, nil
}

func (s *Service) BeginProfileContent(
	ctx context.Context,
	lease model.ProfileContentLease,
	now time.Time,
) (*model.PutProfileContentResult, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := store.ensureWritableLocked(); err != nil {
		return nil, err
	}
	return store.profileContentStaging.begin(lease, now)
}

func (s *Service) AppendProfileContent(
	ctx context.Context,
	lease model.ProfileContentLease,
	offset uint64,
	chunk []byte,
	chunkSHA256 string,
	now time.Time,
) (*model.PutProfileContentResult, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := store.ensureWritableLocked(); err != nil {
		return nil, err
	}
	return store.profileContentStaging.append(lease, offset, chunk, chunkSHA256, now)
}

func (s *Service) QueryProfileContent(
	ctx context.Context,
	lease model.ProfileContentLease,
	now time.Time,
) (*model.PutProfileContentResult, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	return s.stateStore().profileContentStaging.query(lease, now)
}

func (s *Service) FinalizeProfileContent(
	ctx context.Context,
	lease model.ProfileContentLease,
	now time.Time,
) (*model.PutProfileContentResult, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := store.ensureWritableLocked(); err != nil {
		return nil, err
	}
	return store.profileContentStaging.finalize(lease, now)
}

func (s *Service) ReleaseProfileContent(
	ctx context.Context,
	lease model.ProfileContentLease,
	now time.Time,
) (*model.PutProfileContentResult, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	return s.stateStore().profileContentStaging.release(lease, now)
}

func (s *Service) ResolveProfileContent(
	ctx context.Context,
	lease model.ProfileContentLease,
	now time.Time,
) ([]byte, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	return s.stateStore().profileContentStaging.resolve(lease, now)
}

func contextError(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}

func (s *profileContentStagingStore) begin(
	lease model.ProfileContentLease,
	now time.Time,
) (*model.PutProfileContentResult, error) {
	if err := validateProfileContentLease(lease, now, false); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.cleanupExpiredLocked(now); err != nil {
		return nil, err
	}
	record, err := s.loadStageLocked(lease)
	if err == nil {
		return stageResult(lease, record.state, uint64(len(record.data)), true), nil
	}
	if !errors.Is(err, ErrProfileContentStageNotFound) {
		return nil, err
	}
	count, err := s.stageCountLocked()
	if err != nil {
		return nil, err
	}
	if count >= maxStagedProfileContents {
		return nil, ErrProfileContentStageCapacity
	}
	total, err := s.stageRecordCountLocked()
	if err != nil {
		return nil, err
	}
	if total >= maxStagedProfileRecords {
		return nil, ErrProfileContentStageCapacity
	}
	record = &profileContentStageRecord{lease: lease, state: model.PutProfileContentUploading}
	if s.root == "" {
		s.records[profileContentIdentity(lease.OpaqueToken)] = record
	} else {
		if err := s.writeStageBodyLocked(lease, nil, false); err != nil {
			return nil, err
		}
		if err := s.writeStageManifestLocked(record); err != nil {
			_ = s.removeStageFilesLocked(lease)
			return nil, err
		}
	}
	return stageResult(lease, record.state, 0, false), nil
}

func (s *profileContentStagingStore) append(
	lease model.ProfileContentLease,
	offset uint64,
	chunk []byte,
	chunkSHA256 string,
	now time.Time,
) (*model.PutProfileContentResult, error) {
	if err := validateProfileContentLease(lease, now, false); err != nil {
		return nil, err
	}
	if len(chunk) == 0 || len(chunk) > MaxProfileContentChunkBytes {
		return nil, fmt.Errorf("%w: chunk size must be between 1 and %d bytes", ErrProfileContentStageInvalid, MaxProfileContentChunkBytes)
	}
	if canonicalProfileContentBytesSHA256(chunk) != chunkSHA256 {
		return nil, fmt.Errorf("%w: chunk_sha256 does not match chunk", ErrProfileContentStageInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.loadStageLocked(lease)
	if err != nil {
		return nil, err
	}
	received := uint64(len(record.data))
	if offset < received {
		end := offset + uint64(len(chunk))
		if end > received || !bytes.Equal(record.data[offset:end], chunk) {
			return nil, fmt.Errorf("%w: append overlaps different staged bytes", ErrProfileContentStageConflict)
		}
		return stageResult(lease, record.state, received, true), nil
	}
	if record.state != model.PutProfileContentUploading {
		return nil, fmt.Errorf("%w: finalized content cannot be appended", ErrProfileContentStageConflict)
	}
	if offset != received {
		return nil, fmt.Errorf("%w: append offset creates a gap", ErrProfileContentStageConflict)
	}
	if received+uint64(len(chunk)) > lease.Descriptor.ContentSizeBytes {
		return nil, fmt.Errorf("%w: append exceeds declared content size", ErrProfileContentStageConflict)
	}
	updated := append(append([]byte(nil), record.data...), chunk...)
	if s.root != "" {
		if err := s.writeStageBodyLocked(lease, updated, false); err != nil {
			return nil, err
		}
	}
	record.data = updated
	if err := s.persistStageRecordLocked(record); err != nil {
		return nil, err
	}
	return stageResult(lease, record.state, uint64(len(updated)), false), nil
}

func (s *profileContentStagingStore) query(
	lease model.ProfileContentLease,
	now time.Time,
) (*model.PutProfileContentResult, error) {
	if err := validateProfileContentLease(lease, now, false); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.loadStageLocked(lease)
	if err != nil {
		return nil, err
	}
	return stageResult(lease, record.state, uint64(len(record.data)), true), nil
}

func (s *profileContentStagingStore) finalize(
	lease model.ProfileContentLease,
	now time.Time,
) (*model.PutProfileContentResult, error) {
	if err := validateProfileContentLease(lease, now, false); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.loadStageLocked(lease)
	if err != nil {
		return nil, err
	}
	if record.state == model.PutProfileContentComplete {
		return stageResult(lease, record.state, uint64(len(record.data)), true), nil
	}
	if record.state != model.PutProfileContentUploading {
		return nil, fmt.Errorf("%w: released content cannot be finalized", ErrProfileContentStageConflict)
	}
	if uint64(len(record.data)) != lease.Descriptor.ContentSizeBytes {
		return nil, fmt.Errorf("%w: staged content is incomplete", ErrProfileContentStageConflict)
	}
	if !utf8.Valid(record.data) {
		return nil, fmt.Errorf("%w: profile content must be valid UTF-8", ErrProfileContentStageInvalid)
	}
	if canonicalProfileContentBytesSHA256(record.data) != lease.Descriptor.ContentSHA256 {
		return nil, fmt.Errorf("%w: profile content hash does not match descriptor", ErrProfileContentStageConflict)
	}
	if s.root != "" {
		if err := s.writeStageBodyLocked(lease, record.data, true); err != nil {
			return nil, err
		}
	}
	record.state = model.PutProfileContentComplete
	if err := s.persistStageRecordLocked(record); err != nil {
		return nil, err
	}
	if s.root != "" {
		_ = os.Remove(s.stagePartPath(lease))
	}
	return stageResult(lease, record.state, uint64(len(record.data)), false), nil
}

func (s *profileContentStagingStore) release(
	lease model.ProfileContentLease,
	now time.Time,
) (*model.PutProfileContentResult, error) {
	if err := validateProfileContentLease(lease, now, true); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.loadStageLocked(lease)
	if errors.Is(err, ErrProfileContentStageNotFound) {
		return stageResult(lease, model.PutProfileContentReleased, 0, true), nil
	}
	if err != nil {
		return nil, err
	}
	replayed := record.state == model.PutProfileContentReleased
	record.state = model.PutProfileContentReleased
	record.data = nil
	if s.root == "" {
		s.records[profileContentIdentity(lease.OpaqueToken)] = record
	} else {
		if err := s.writeStageManifestLocked(record); err != nil {
			return nil, err
		}
		for _, path := range []string{s.stagePartPath(lease), s.stageBlobPath(lease)} {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("%w: release staged body: %v", ErrProfileContentStagePersistence, err)
			}
		}
		if err := syncDirectory(filepath.Join(s.root, "stages")); err != nil {
			return nil, fmt.Errorf("%w: sync released staged body: %v", ErrProfileContentStagePersistence, err)
		}
	}
	return stageResult(lease, record.state, 0, replayed), nil
}

func (s *profileContentStagingStore) resolve(
	lease model.ProfileContentLease,
	now time.Time,
) ([]byte, error) {
	if err := validateProfileContentLease(lease, now, false); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.loadStageLocked(lease)
	if err != nil {
		return nil, err
	}
	if record.state != model.PutProfileContentComplete {
		return nil, fmt.Errorf("%w: staged content is not finalized", ErrProfileContentStageConflict)
	}
	if err := validateProfileContentBody(record.data, lease.Descriptor); err != nil {
		return nil, err
	}
	return append([]byte(nil), record.data...), nil
}

// pinMutation makes the immutable body durable before a new mutation
// reservation is journaled. An existing matching pin is sufficient for
// terminal/resume replay and does not require the bearer lease.
func (s *profileContentStagingStore) pinMutation(
	logicalID string,
	descriptor model.ProfileContentDescriptor,
	lease *model.ProfileContentLease,
	unstagedContent []byte,
	now time.Time,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if data, err := s.loadPinLocked(logicalID, descriptor); err == nil {
		return validateProfileContentBody(data, descriptor)
	} else if !errors.Is(err, ErrProfileContentStageNotFound) {
		return err
	}
	var body []byte
	if lease != nil {
		if lease.Descriptor != descriptor {
			return fmt.Errorf("%w: lease descriptor does not match mutation payload", ErrProfileContentStageConflict)
		}
		if err := validateProfileContentLease(*lease, now, false); err != nil {
			return err
		}
		record, err := s.loadStageLocked(*lease)
		if err != nil {
			return err
		}
		if record.state != model.PutProfileContentComplete {
			return fmt.Errorf("%w: staged content is not finalized", ErrProfileContentStageConflict)
		}
		body = record.data
	} else {
		body = unstagedContent
	}
	if len(body) == 0 {
		return fmt.Errorf("%w: profile content lease is required before reservation", ErrProfileContentStageNotFound)
	}
	if err := validateProfileContentBody(body, descriptor); err != nil {
		return err
	}
	pinCount, err := s.pinCountLocked()
	if err != nil {
		return err
	}
	if pinCount >= maxPinnedProfileContents {
		return ErrProfileContentStageCapacity
	}
	if s.root == "" {
		s.pins[profileContentIdentity(logicalID)] = append([]byte(nil), body...)
		return nil
	}
	if err := atomicWriteFile(s.pinBodyPath(logicalID), body, 0o600); err != nil {
		return fmt.Errorf("%w: write mutation body: %v", ErrProfileContentStagePersistence, err)
	}
	manifest := profileContentPinManifest{Descriptor: descriptor}
	if err := atomicWriteJSON(s.pinManifestPath(logicalID), manifest); err != nil {
		_ = os.Remove(s.pinBodyPath(logicalID))
		return fmt.Errorf("%w: write mutation body manifest: %v", ErrProfileContentStagePersistence, err)
	}
	return nil
}

func (s *profileContentStagingStore) readPinned(
	logicalID string,
	descriptor model.ProfileContentDescriptor,
) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := s.loadPinLocked(logicalID, descriptor)
	if err != nil {
		return nil, err
	}
	if err := validateProfileContentBody(data, descriptor); err != nil {
		return nil, err
	}
	return append([]byte(nil), data...), nil
}

func (s *profileContentStagingStore) releasePin(logicalID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.root == "" {
		delete(s.pins, profileContentIdentity(logicalID))
		return nil
	}
	var first error
	for _, path := range []string{s.pinBodyPath(logicalID), s.pinManifestPath(logicalID)} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) && first == nil {
			first = err
		}
	}
	if first != nil {
		return fmt.Errorf("%w: release mutation body: %v", ErrProfileContentStagePersistence, first)
	}
	return syncDirectory(filepath.Join(s.root, "pins"))
}

func (s *profileContentStagingStore) reconcilePins(
	activeLogicalIDs map[string]model.ProfileContentDescriptor,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	active := make(map[string]struct{}, len(activeLogicalIDs))
	for logicalID := range activeLogicalIDs {
		active[profileContentIdentity(logicalID)] = struct{}{}
	}
	if s.root == "" {
		for identity := range s.pins {
			if _, ok := active[identity]; !ok {
				delete(s.pins, identity)
			}
		}
		for logicalID, descriptor := range activeLogicalIDs {
			body, ok := s.pins[profileContentIdentity(logicalID)]
			if !ok {
				continue
			}
			if err := validateProfileContentBody(body, descriptor); err != nil {
				return fmt.Errorf("%w: active mutation pin is inconsistent: %v", ErrProfileContentStagePersistence, err)
			}
		}
		return nil
	}
	entries, err := os.ReadDir(filepath.Join(s.root, "pins"))
	if err != nil {
		return fmt.Errorf("%w: enumerate mutation pins: %v", ErrProfileContentStagePersistence, err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			return fmt.Errorf("%w: unexpected mutation pin directory", ErrProfileContentStagePersistence)
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".profile-content-") {
			if err := os.Remove(filepath.Join(s.root, "pins", name)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("%w: remove abandoned mutation pin temp: %v", ErrProfileContentStagePersistence, err)
			}
			continue
		}
		extension := filepath.Ext(name)
		if extension != ".json" && extension != ".blob" {
			return fmt.Errorf("%w: unexpected mutation pin artifact", ErrProfileContentStagePersistence)
		}
		identity := strings.TrimSuffix(name, extension)
		if _, ok := active[identity]; ok {
			continue
		}
		if err := os.Remove(filepath.Join(s.root, "pins", name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: remove orphan mutation pin: %v", ErrProfileContentStagePersistence, err)
		}
	}
	for logicalID, descriptor := range activeLogicalIDs {
		body, err := s.loadPinLocked(logicalID, descriptor)
		if errors.Is(err, ErrProfileContentStageNotFound) {
			// Pre-staging snapshots can contain a recoverable journal intent
			// without a private pin. Keep the application readable; an attempt
			// to resume that legacy intent fails closed with failed_precondition.
			continue
		}
		if err != nil {
			return fmt.Errorf("%w: active mutation pin is unavailable: %v", ErrProfileContentStagePersistence, err)
		}
		if err := validateProfileContentBody(body, descriptor); err != nil {
			return fmt.Errorf("%w: active mutation pin is inconsistent: %v", ErrProfileContentStagePersistence, err)
		}
	}
	return syncDirectory(filepath.Join(s.root, "pins"))
}

// activeBlobRoots is used only while a file-backed Service is still private
// to its constructor. At that point no read lease or pending runtime baseline
// can exist, but durable stages and mutation pins may still protect a blob
// installed by an interrupted earlier attempt.
func (s *profileContentStagingStore) activeBlobRoots(
	now time.Time,
) (map[string]model.ProfileContentDescriptor, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.cleanupExpiredLocked(now); err != nil {
		return nil, err
	}
	roots := make(map[string]model.ProfileContentDescriptor)
	if s.root == "" {
		for _, record := range s.records {
			if record.state == model.PutProfileContentReleased {
				continue
			}
			if err := addProfileContentBlobRoot(roots, record.lease.Descriptor); err != nil {
				return nil, err
			}
		}
		for _, body := range s.pins {
			if err := addProfileContentBlobRoot(roots, profileContentDescriptor(string(body))); err != nil {
				return nil, err
			}
		}
		return roots, nil
	}

	stageManifests, err := filepath.Glob(filepath.Join(s.root, "stages", "*.json"))
	if err != nil {
		return nil, fmt.Errorf("%w: enumerate stage GC roots: %v", ErrProfileContentStagePersistence, err)
	}
	for _, path := range stageManifests {
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, fmt.Errorf("%w: read stage GC root: %v", ErrProfileContentStagePersistence, readErr)
		}
		var manifest profileContentStageManifest
		if err := decodeStrictJSON(raw, &manifest); err != nil || !validProfileContentStageManifest(manifest) {
			return nil, fmt.Errorf("%w: invalid stage GC root", ErrProfileContentStagePersistence)
		}
		if manifest.State == model.PutProfileContentReleased {
			continue
		}
		if err := addProfileContentBlobRoot(roots, manifest.Descriptor); err != nil {
			return nil, err
		}
	}

	pinManifests, err := filepath.Glob(filepath.Join(s.root, "pins", "*.json"))
	if err != nil {
		return nil, fmt.Errorf("%w: enumerate pin GC roots: %v", ErrProfileContentStagePersistence, err)
	}
	for _, path := range pinManifests {
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, fmt.Errorf("%w: read pin GC root: %v", ErrProfileContentStagePersistence, readErr)
		}
		var manifest profileContentPinManifest
		if err := decodeStrictJSON(raw, &manifest); err != nil {
			return nil, fmt.Errorf("%w: invalid pin GC root", ErrProfileContentStagePersistence)
		}
		if err := addProfileContentBlobRoot(roots, manifest.Descriptor); err != nil {
			return nil, err
		}
	}
	return roots, nil
}

func activeMutationPinDescriptors(
	state stateFile,
) (map[string]model.ProfileContentDescriptor, error) {
	active := make(map[string]model.ProfileContentDescriptor)
	for logicalID, record := range state.MutationJournal {
		if record.Operation != CoreMutationSaveProfile ||
			(record.State != MutationStateReserved &&
				record.State != MutationStateRunning &&
				record.State != MutationStateUnknown) {
			continue
		}
		_, typed, err := canonicalReplayMutationPayload(
			record.Operation,
			record.Payload,
			record.MigratedProfileSourceName,
		)
		if err != nil {
			return nil, fmt.Errorf("decode active mutation pin descriptor: %w", err)
		}
		payload, ok := typed.(model.SaveProfileMutationRequest)
		if !ok {
			return nil, errors.New("active save mutation has no content descriptor")
		}
		active[logicalID] = payload.ContentDescriptor
	}
	return active, nil
}

func validateProfileContentLease(
	lease model.ProfileContentLease,
	now time.Time,
	allowExpired bool,
) error {
	if err := validateProfileContentDescriptor(lease.Descriptor); err != nil {
		return err
	}
	token := lease.OpaqueToken
	if token == "" || token != strings.TrimSpace(token) || len(token) > maxProfileContentTokenBytes || !utf8.ValidString(token) {
		return fmt.Errorf("%w: lease opaque_token is invalid", ErrProfileContentStageInvalid)
	}
	for _, value := range token {
		if unicode.IsControl(value) {
			return fmt.Errorf("%w: lease opaque_token is invalid", ErrProfileContentStageInvalid)
		}
	}
	if lease.CreatedUnixMS <= 0 || lease.ExpiresUnixMS <= lease.CreatedUnixMS ||
		lease.ExpiresUnixMS-lease.CreatedUnixMS > maxProfileContentLeaseAge.Milliseconds() {
		return fmt.Errorf("%w: lease lifetime is invalid", ErrProfileContentStageInvalid)
	}
	if lease.CreatedUnixMS > now.Add(2*time.Minute).UnixMilli() {
		return fmt.Errorf("%w: lease creation time is in the future", ErrProfileContentStageInvalid)
	}
	if !allowExpired && lease.ExpiresUnixMS <= now.UnixMilli() {
		return ErrProfileContentStageExpired
	}
	return nil
}

func validateProfileContentDescriptor(descriptor model.ProfileContentDescriptor) error {
	if descriptor.ContentSizeBytes == 0 || descriptor.ContentSizeBytes > MaxProfileContentBytes {
		return fmt.Errorf("%w: content size must be between 1 and %d bytes", ErrProfileContentStageInvalid, MaxProfileContentBytes)
	}
	if !canonicalSHA256String(descriptor.ContentSHA256) {
		return fmt.Errorf("%w: content_sha256 is invalid", ErrProfileContentStageInvalid)
	}
	return nil
}

func validateProfileContentBody(body []byte, descriptor model.ProfileContentDescriptor) error {
	if err := validateProfileContentDescriptor(descriptor); err != nil {
		return err
	}
	if uint64(len(body)) != descriptor.ContentSizeBytes || canonicalProfileContentBytesSHA256(body) != descriptor.ContentSHA256 {
		return fmt.Errorf("%w: staged content does not match descriptor", ErrProfileContentStageConflict)
	}
	if !utf8.Valid(body) {
		return fmt.Errorf("%w: profile content must be valid UTF-8", ErrProfileContentStageInvalid)
	}
	return nil
}

func validateProfileContentStringBody(
	body string,
	descriptor model.ProfileContentDescriptor,
) error {
	if err := validateProfileContentDescriptor(descriptor); err != nil {
		return err
	}
	if uint64(len(body)) != descriptor.ContentSizeBytes ||
		canonicalProfileContentStringSHA256(body) != descriptor.ContentSHA256 {
		return fmt.Errorf("%w: staged content does not match descriptor", ErrProfileContentStageConflict)
	}
	if !utf8.ValidString(body) {
		return fmt.Errorf("%w: profile content must be valid UTF-8", ErrProfileContentStageInvalid)
	}
	return nil
}

func canonicalSHA256String(value string) bool {
	if len(value) != len("sha256:")+sha256.Size*2 || !strings.HasPrefix(value, "sha256:") {
		return false
	}
	encoded := strings.TrimPrefix(value, "sha256:")
	decoded, err := hex.DecodeString(encoded)
	return err == nil && len(decoded) == sha256.Size && encoded == strings.ToLower(encoded)
}

func canonicalProfileContentBytesSHA256(body []byte) string {
	digest := sha256.Sum256(body)
	return "sha256:" + hex.EncodeToString(digest[:])
}

func canonicalProfileContentStringSHA256(body string) string {
	digest := sha256.New()
	var chunk [32 * 1024]byte
	for len(body) > 0 {
		written := copy(chunk[:], body)
		_, _ = digest.Write(chunk[:written])
		body = body[written:]
	}
	return "sha256:" + hex.EncodeToString(digest.Sum(nil))
}

func profileContentIdentity(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}

func stageResult(
	lease model.ProfileContentLease,
	state model.PutProfileContentState,
	received uint64,
	replayed bool,
) *model.PutProfileContentResult {
	return &model.PutProfileContentResult{
		Lease:         lease,
		State:         state,
		BytesReceived: received,
		Replayed:      replayed,
	}
}

func sameProfileContentLease(left, right model.ProfileContentLease) bool {
	return left.OpaqueToken == right.OpaqueToken &&
		left.Descriptor == right.Descriptor &&
		left.CreatedUnixMS == right.CreatedUnixMS &&
		left.ExpiresUnixMS == right.ExpiresUnixMS
}

func (s *profileContentStagingStore) persistStageRecordLocked(record *profileContentStageRecord) error {
	if s.root == "" {
		s.records[profileContentIdentity(record.lease.OpaqueToken)] = record
		return nil
	}
	return s.writeStageManifestLocked(record)
}

func (s *profileContentStagingStore) loadStageLocked(
	lease model.ProfileContentLease,
) (*profileContentStageRecord, error) {
	identity := profileContentIdentity(lease.OpaqueToken)
	if s.root == "" {
		record := s.records[identity]
		if record == nil {
			return nil, ErrProfileContentStageNotFound
		}
		if !sameProfileContentLease(record.lease, lease) {
			return nil, fmt.Errorf("%w: token was already bound to a different lease", ErrProfileContentStageConflict)
		}
		return record, nil
	}
	raw, err := os.ReadFile(s.stageManifestPath(lease))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrProfileContentStageNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("%w: read stage manifest: %v", ErrProfileContentStagePersistence, err)
	}
	var manifest profileContentStageManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, fmt.Errorf("%w: decode stage manifest: %v", ErrProfileContentStagePersistence, err)
	}
	if !validProfileContentStageManifest(manifest) {
		return nil, fmt.Errorf("%w: stage manifest is inconsistent", ErrProfileContentStagePersistence)
	}
	persisted := model.ProfileContentLease{
		OpaqueToken:   lease.OpaqueToken,
		Descriptor:    manifest.Descriptor,
		CreatedUnixMS: manifest.CreatedUnixMS,
		ExpiresUnixMS: manifest.ExpiresUnixMS,
	}
	if !sameProfileContentLease(persisted, lease) {
		return nil, fmt.Errorf("%w: token was already bound to a different lease", ErrProfileContentStageConflict)
	}
	var body []byte
	if manifest.State != model.PutProfileContentReleased {
		bodyPath := s.stagePartPath(lease)
		if manifest.State == model.PutProfileContentComplete {
			bodyPath = s.stageBlobPath(lease)
		}
		body, err = os.ReadFile(bodyPath)
		if err != nil {
			return nil, fmt.Errorf("%w: read staged body: %v", ErrProfileContentStagePersistence, err)
		}
		if uint64(len(body)) > lease.Descriptor.ContentSizeBytes {
			return nil, fmt.Errorf("%w: staged body exceeds descriptor", ErrProfileContentStagePersistence)
		}
	}
	return &profileContentStageRecord{lease: lease, state: manifest.State, data: body}, nil
}

func (s *profileContentStagingStore) loadPinLocked(
	logicalID string,
	descriptor model.ProfileContentDescriptor,
) ([]byte, error) {
	identity := profileContentIdentity(logicalID)
	if s.root == "" {
		data, ok := s.pins[identity]
		if !ok {
			return nil, ErrProfileContentStageNotFound
		}
		return data, nil
	}
	raw, err := os.ReadFile(s.pinManifestPath(logicalID))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrProfileContentStageNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("%w: read mutation body manifest: %v", ErrProfileContentStagePersistence, err)
	}
	var manifest profileContentPinManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, fmt.Errorf("%w: decode mutation body manifest: %v", ErrProfileContentStagePersistence, err)
	}
	if manifest.Descriptor != descriptor {
		return nil, fmt.Errorf("%w: logical mutation ID is pinned to different content", ErrProfileContentStageConflict)
	}
	data, err := os.ReadFile(s.pinBodyPath(logicalID))
	if err != nil {
		return nil, fmt.Errorf("%w: read mutation body: %v", ErrProfileContentStagePersistence, err)
	}
	return data, nil
}

func (s *profileContentStagingStore) stageCountLocked() (int, error) {
	if s.root == "" {
		count := 0
		for _, record := range s.records {
			if record.state != model.PutProfileContentReleased {
				count++
			}
		}
		return count, nil
	}
	entries, err := filepath.Glob(filepath.Join(s.root, "stages", "*.json"))
	if err != nil {
		return 0, fmt.Errorf("%w: count stage manifests: %v", ErrProfileContentStagePersistence, err)
	}
	count := 0
	for _, path := range entries {
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return 0, fmt.Errorf("%w: read stage manifest: %v", ErrProfileContentStagePersistence, readErr)
		}
		var manifest profileContentStageManifest
		if err := json.Unmarshal(raw, &manifest); err != nil || !validProfileContentStageManifest(manifest) {
			return 0, fmt.Errorf("%w: invalid stage manifest", ErrProfileContentStagePersistence)
		}
		if manifest.State != model.PutProfileContentReleased {
			count++
		}
	}
	return count, nil
}

func (s *profileContentStagingStore) stageRecordCountLocked() (int, error) {
	if s.root == "" {
		return len(s.records), nil
	}
	entries, err := filepath.Glob(filepath.Join(s.root, "stages", "*.json"))
	if err != nil {
		return 0, fmt.Errorf("%w: count stage records: %v", ErrProfileContentStagePersistence, err)
	}
	return len(entries), nil
}

func (s *profileContentStagingStore) pinCountLocked() (int, error) {
	if s.root == "" {
		return len(s.pins), nil
	}
	entries, err := filepath.Glob(filepath.Join(s.root, "pins", "*.json"))
	if err != nil {
		return 0, fmt.Errorf("%w: count mutation pins: %v", ErrProfileContentStagePersistence, err)
	}
	return len(entries), nil
}

func (s *profileContentStagingStore) cleanupExpiredLocked(now time.Time) error {
	if s.root == "" {
		for identity, record := range s.records {
			if record.lease.ExpiresUnixMS <= now.UnixMilli() {
				delete(s.records, identity)
			}
		}
		return nil
	}
	entries, err := filepath.Glob(filepath.Join(s.root, "stages", "*.json"))
	if err != nil {
		return fmt.Errorf("%w: enumerate stage manifests: %v", ErrProfileContentStagePersistence, err)
	}
	retained := make(map[string]model.PutProfileContentState, len(entries))
	changed := false
	for _, path := range entries {
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return fmt.Errorf("%w: read stage manifest: %v", ErrProfileContentStagePersistence, readErr)
		}
		var manifest profileContentStageManifest
		if err := json.Unmarshal(raw, &manifest); err != nil || !validProfileContentStageManifest(manifest) {
			return fmt.Errorf("%w: invalid stage manifest", ErrProfileContentStagePersistence)
		}
		if manifest.ExpiresUnixMS > now.UnixMilli() {
			retained[strings.TrimSuffix(filepath.Base(path), ".json")] = manifest.State
			continue
		}
		base := strings.TrimSuffix(path, ".json")
		for _, artifact := range []string{path, base + ".part", base + ".blob"} {
			if err := os.Remove(artifact); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("%w: remove expired stage artifact: %v", ErrProfileContentStagePersistence, err)
			}
		}
		changed = true
	}
	stageDir := filepath.Join(s.root, "stages")
	artifacts, err := os.ReadDir(stageDir)
	if err != nil {
		return fmt.Errorf("%w: enumerate stage artifacts: %v", ErrProfileContentStagePersistence, err)
	}
	for _, artifact := range artifacts {
		if artifact.IsDir() {
			return fmt.Errorf("%w: unexpected stage directory", ErrProfileContentStagePersistence)
		}
		name := artifact.Name()
		if strings.HasPrefix(name, ".profile-content-") {
			if err := os.Remove(filepath.Join(stageDir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("%w: remove abandoned stage temp: %v", ErrProfileContentStagePersistence, err)
			}
			changed = true
			continue
		}
		extension := filepath.Ext(name)
		if extension == ".json" {
			continue
		}
		if extension != ".part" && extension != ".blob" {
			return fmt.Errorf("%w: unexpected stage artifact", ErrProfileContentStagePersistence)
		}
		identity := strings.TrimSuffix(name, extension)
		state, exists := retained[identity]
		expected := exists &&
			((state == model.PutProfileContentUploading && extension == ".part") ||
				(state == model.PutProfileContentComplete && extension == ".blob"))
		if expected {
			continue
		}
		if err := os.Remove(filepath.Join(stageDir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: remove orphan stage artifact: %v", ErrProfileContentStagePersistence, err)
		}
		changed = true
	}
	if changed {
		if err := syncDirectory(stageDir); err != nil {
			return fmt.Errorf("%w: sync stage GC: %v", ErrProfileContentStagePersistence, err)
		}
	}
	return nil
}

func validProfileContentStageManifest(manifest profileContentStageManifest) bool {
	if validateProfileContentDescriptor(manifest.Descriptor) != nil ||
		manifest.CreatedUnixMS <= 0 ||
		manifest.ExpiresUnixMS <= manifest.CreatedUnixMS ||
		manifest.ExpiresUnixMS-manifest.CreatedUnixMS > maxProfileContentLeaseAge.Milliseconds() ||
		manifest.BytesReceived > manifest.Descriptor.ContentSizeBytes {
		return false
	}
	switch manifest.State {
	case model.PutProfileContentUploading:
		return true
	case model.PutProfileContentComplete:
		return manifest.BytesReceived == manifest.Descriptor.ContentSizeBytes
	case model.PutProfileContentReleased:
		return manifest.BytesReceived == 0
	default:
		return false
	}
}

func (s *profileContentStagingStore) writeStageBodyLocked(
	lease model.ProfileContentLease,
	data []byte,
	complete bool,
) error {
	target := s.stagePartPath(lease)
	if complete {
		target = s.stageBlobPath(lease)
	}
	if err := atomicWriteFile(target, data, 0o600); err != nil {
		return fmt.Errorf("%w: write staged body: %v", ErrProfileContentStagePersistence, err)
	}
	return nil
}

func (s *profileContentStagingStore) writeStageManifestLocked(record *profileContentStageRecord) error {
	manifest := profileContentStageManifest{
		Descriptor:    record.lease.Descriptor,
		CreatedUnixMS: record.lease.CreatedUnixMS,
		ExpiresUnixMS: record.lease.ExpiresUnixMS,
		State:         record.state,
		BytesReceived: uint64(len(record.data)),
	}
	if err := atomicWriteJSON(s.stageManifestPath(record.lease), manifest); err != nil {
		return fmt.Errorf("%w: write stage manifest: %v", ErrProfileContentStagePersistence, err)
	}
	return nil
}

func (s *profileContentStagingStore) removeStageFilesLocked(lease model.ProfileContentLease) error {
	for _, path := range []string{s.stageManifestPath(lease), s.stagePartPath(lease), s.stageBlobPath(lease)} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (s *profileContentStagingStore) stageBasePath(lease model.ProfileContentLease) string {
	return filepath.Join(s.root, "stages", profileContentIdentity(lease.OpaqueToken))
}

func (s *profileContentStagingStore) stageManifestPath(lease model.ProfileContentLease) string {
	return s.stageBasePath(lease) + ".json"
}

func (s *profileContentStagingStore) stagePartPath(lease model.ProfileContentLease) string {
	return s.stageBasePath(lease) + ".part"
}

func (s *profileContentStagingStore) stageBlobPath(lease model.ProfileContentLease) string {
	return s.stageBasePath(lease) + ".blob"
}

func (s *profileContentStagingStore) pinBasePath(logicalID string) string {
	return filepath.Join(s.root, "pins", profileContentIdentity(logicalID))
}

func (s *profileContentStagingStore) pinBodyPath(logicalID string) string {
	return s.pinBasePath(logicalID) + ".blob"
}

func (s *profileContentStagingStore) pinManifestPath(logicalID string) string {
	return s.pinBasePath(logicalID) + ".json"
}

func atomicWriteJSON(path string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return atomicWriteFile(path, raw, 0o600)
}

func atomicWriteFile(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, ".profile-content-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	installed := false
	defer func() {
		_ = temp.Close()
		if !installed {
			_ = os.Remove(tempPath)
		}
	}()
	if err := temp.Chmod(mode); err != nil {
		return err
	}
	if _, err := temp.Write(data); err != nil {
		return err
	}
	if err := temp.Sync(); err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempPath, path); err != nil {
		return err
	}
	installed = true
	return syncDirectory(dir)
}

func syncDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

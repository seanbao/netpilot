package appservice

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

const (
	profileContentDirectoryName = "profile-content"
	profileContentBlobDirectory = "blobs"
	profileContentBlobSuffix    = ".blob"
)

var (
	ErrProfileContentBlobNotFound    = errors.New("profile content blob is missing")
	ErrProfileContentBlobInvalid     = errors.New("profile content blob is invalid")
	ErrProfileContentBlobPersistence = errors.New("profile content blob persistence failed")
)

// profileContentBlobStore owns immutable raw profile bodies. stateFile stores
// only their descriptor; callers must make the blob durable before publishing
// a state snapshot that references it.
type profileContentBlobStore interface {
	Ensure(descriptor model.ProfileContentDescriptor, body []byte) error
	Read(descriptor model.ProfileContentDescriptor) ([]byte, error)
	Prune(roots map[string]model.ProfileContentDescriptor) error
}

func profileContentDescriptor(content string) model.ProfileContentDescriptor {
	size, hash := profileContentMetadata(content)
	return model.ProfileContentDescriptor{
		ContentSizeBytes: size,
		ContentSHA256:    hash,
	}
}

func validateProfileContentReferenceState(state *stateFile, requireBody bool) error {
	if err := validateProfileContentReferenceMetadataState(state); err != nil {
		return err
	}
	if err := validateProfileLifecycleState(state, requireBody); err != nil {
		return err
	}
	for profileID, stored := range state.Profiles {
		if requireBody {
			if err := validateProfileContentStringBody(stored.Content, stored.ContentRef); err != nil {
				return fmt.Errorf("state: profile %q content body: %w", profileID, err)
			}
		} else if stored.Content != "" {
			return fmt.Errorf("state: profile %q decoded content must come from its blob", profileID)
		}
	}
	return nil
}

func validateProfileContentReferenceMetadataState(state *stateFile) error {
	for profileID, stored := range state.Profiles {
		if stored.Profile == nil || stored.Profile.ID != profileID {
			return fmt.Errorf("state: profile %q content owner is invalid", profileID)
		}
		if err := validateProfileContentDescriptor(stored.ContentRef); err != nil {
			return fmt.Errorf("state: profile %q content_ref: %w", profileID, err)
		}
		if stored.ContentRef.ContentSizeBytes > MaxProfileContentBytes {
			return errors.New("profile YAML exceeds its 1 MiB content limit")
		}
		if stored.Profile.ContentSizeBytes != stored.ContentRef.ContentSizeBytes ||
			stored.Profile.ContentSHA256 != stored.ContentRef.ContentSHA256 {
			return fmt.Errorf("state: profile %q content metadata differs from content_ref", profileID)
		}
	}
	return nil
}

func (s *stateStore) ensureProfileContentBlobsLocked() error {
	return s.ensureProfileContentBlobsForStateLocked(&s.state)
}

func (s *stateStore) ensureProfileContentBlobsForStateLocked(state *stateFile) error {
	if s.profileContentBlobs == nil {
		return errors.New("state: profile content blob store is missing")
	}
	if err := validateProfileContentReferenceState(state, true); err != nil {
		return err
	}
	type witnessedBlob struct {
		descriptor model.ProfileContentDescriptor
		body       string
	}
	seen := make(map[string]witnessedBlob, len(state.Profiles))
	for profileID, stored := range state.Profiles {
		for _, revision := range stored.History {
			if err := s.profileContentBlobs.Ensure(revision.BackupRef, []byte(revision.BackupContent)); err != nil {
				return errors.New("profile revision blob could not be stored")
			}
		}
		if existing, ok := seen[stored.ContentRef.ContentSHA256]; ok {
			if existing.descriptor != stored.ContentRef || existing.body != stored.Content {
				return fmt.Errorf("state: profile %q content hash aliases a different blob", profileID)
			}
			continue
		}
		if err := s.profileContentBlobs.Ensure(stored.ContentRef, []byte(stored.Content)); err != nil {
			return fmt.Errorf("state: profile %q content blob: %w", profileID, err)
		}
		seen[stored.ContentRef.ContentSHA256] = witnessedBlob{
			descriptor: stored.ContentRef,
			body:       stored.Content,
		}
	}
	return nil
}

func (s *stateStore) prepareLoadedProfileContentsLocked(state *stateFile) error {
	hasBody := false
	hasReferenceOnly := false
	for _, stored := range state.Profiles {
		if stored.Content == "" {
			hasReferenceOnly = true
		} else {
			hasBody = true
		}
	}
	if hasBody && hasReferenceOnly {
		return errors.New("state: profile content migration mixes inline and referenced bodies")
	}
	if hasBody {
		return s.ensureProfileContentBlobsForStateLocked(state)
	}
	return s.hydrateProfileContentsLocked(state)
}

func (s *stateStore) hydrateProfileContentsLocked(state *stateFile) error {
	if s.profileContentBlobs == nil {
		return errors.New("state: profile content blob store is missing")
	}
	if err := validateProfileContentReferenceState(state, false); err != nil {
		return err
	}
	cache := make(map[string]string, len(state.Profiles))
	for profileID, stored := range state.Profiles {
		for index := range stored.History {
			body, err := s.profileContentBlobs.Read(stored.History[index].BackupRef)
			if err != nil {
				return errors.New("profile revision blob could not be read")
			}
			stored.History[index].BackupContent = string(body)
		}
		content, ok := cache[stored.ContentRef.ContentSHA256]
		if !ok {
			body, err := s.profileContentBlobs.Read(stored.ContentRef)
			if err != nil {
				return fmt.Errorf("state: profile %q content blob: %w", profileID, err)
			}
			content = string(body)
			cache[stored.ContentRef.ContentSHA256] = content
		}
		stored.Content = content
		state.Profiles[profileID] = stored
	}
	return validateProfileContentReferenceState(state, true)
}

func (s *stateStore) pruneProfileContentBlobsAtStartupLocked(now time.Time) error {
	if s.profileContentBlobs == nil || s.profileContentStaging == nil {
		return errors.New("state: profile content stores are missing")
	}
	roots := make(map[string]model.ProfileContentDescriptor)
	if err := addStateProfileContentBlobRoots(roots, s.state); err != nil {
		return err
	}
	if s.runtimeSaveBaseline != nil {
		if err := addStateProfileContentBlobRoots(roots, *s.runtimeSaveBaseline); err != nil {
			return err
		}
	}
	stageRoots, err := s.profileContentStaging.activeBlobRoots(now)
	if err != nil {
		return err
	}
	for _, descriptor := range stageRoots {
		if err := addProfileContentBlobRoot(roots, descriptor); err != nil {
			return err
		}
	}
	// Schema 12 commits the complete Core state atomically in SQLite and has no
	// writable previous JSON snapshot. Its transactional predecessor is still a
	// live rollback root, however, so retain every blob it names. If that
	// checkpoint cannot be decoded safely, skip deletion rather than guessing.
	if s.coreState != nil {
		recovery, err := s.coreState.LoadRecovery()
		if err == nil {
			if err := addStateProfileContentBlobRoots(roots, recovery.state); err != nil {
				return nil
			}
		} else if !errors.Is(err, errCoreStateNoRecovery) {
			return nil
		}
		return s.profileContentBlobs.Prune(roots)
	}
	if s.backend == nil {
		return s.profileContentBlobs.Prune(roots)
	}

	previous, err := s.backend.ReadPrevious()
	if err == nil {
		previousState, _, _, decodeErr := s.decodeStateSnapshot(previous)
		if decodeErr != nil {
			// A corrupt or unsupported rollback snapshot may contain references
			// that cannot be enumerated safely. Preserve every blob until a later
			// successful commit replaces that snapshot.
			return nil
		}
		if err := addStateProfileContentBlobRoots(roots, previousState); err != nil {
			return nil
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		// Read uncertainty is also a reason to skip deletion, never to guess.
		return nil
	}
	return s.profileContentBlobs.Prune(roots)
}

func addStateProfileContentBlobRoots(
	roots map[string]model.ProfileContentDescriptor,
	state stateFile,
) error {
	for profileID, stored := range state.Profiles {
		for _, revision := range stored.History {
			if err := addProfileContentBlobRoot(roots, revision.BackupRef); err != nil {
				return errors.New("profile revision GC root is invalid")
			}
		}
		if err := addProfileContentBlobRoot(roots, stored.ContentRef); err != nil {
			return fmt.Errorf("state: profile %q content GC root: %w", profileID, err)
		}
	}
	return nil
}

type memoryProfileContentBlobStore struct {
	mu    sync.Mutex
	blobs map[string][]byte
}

func newMemoryProfileContentBlobStore() *memoryProfileContentBlobStore {
	return &memoryProfileContentBlobStore{blobs: make(map[string][]byte)}
}

func (s *memoryProfileContentBlobStore) Ensure(
	descriptor model.ProfileContentDescriptor,
	body []byte,
) error {
	if err := validateProfileContentBody(body, descriptor); err != nil {
		return fmt.Errorf("%w: %v", ErrProfileContentBlobInvalid, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.blobs[descriptor.ContentSHA256]; ok {
		if !bytes.Equal(existing, body) {
			return fmt.Errorf("%w: existing body differs", ErrProfileContentBlobInvalid)
		}
		return nil
	}
	s.blobs[descriptor.ContentSHA256] = append([]byte(nil), body...)
	return nil
}

func (s *memoryProfileContentBlobStore) Read(
	descriptor model.ProfileContentDescriptor,
) ([]byte, error) {
	if err := validateProfileContentDescriptor(descriptor); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrProfileContentBlobInvalid, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	body, ok := s.blobs[descriptor.ContentSHA256]
	if !ok {
		return nil, ErrProfileContentBlobNotFound
	}
	if err := validateProfileContentBody(body, descriptor); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrProfileContentBlobInvalid, err)
	}
	return append([]byte(nil), body...), nil
}

func (s *memoryProfileContentBlobStore) Prune(
	roots map[string]model.ProfileContentDescriptor,
) error {
	if err := validateProfileContentBlobRoots(roots); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for digest := range s.blobs {
		if _, retained := roots[digest]; !retained {
			delete(s.blobs, digest)
		}
	}
	return nil
}

type fileProfileContentBlobStore struct {
	mu    sync.Mutex
	root  string
	ops   fileOperations
	known map[string]struct{}
}

func newFileProfileContentBlobStore(dataDir string) (*fileProfileContentBlobStore, error) {
	contentRoot := filepath.Join(dataDir, profileContentDirectoryName)
	blobRoot := filepath.Join(contentRoot, profileContentBlobDirectory)
	for _, directory := range []string{contentRoot, blobRoot} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			return nil, fmt.Errorf("initialize: create profile content directory: %w", err)
		}
		info, err := os.Lstat(directory)
		if err != nil {
			return nil, fmt.Errorf("initialize: inspect profile content directory: %w", err)
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("initialize: profile content directory is not a real directory")
		}
		if err := os.Chmod(directory, 0o700); err != nil {
			return nil, fmt.Errorf("initialize: secure profile content directory: %w", err)
		}
	}
	// Persist both directory entries and their private modes before any state
	// snapshot is allowed to reference a blob below them.
	for _, directory := range []string{blobRoot, contentRoot, dataDir} {
		if err := syncDirectory(directory); err != nil {
			return nil, fmt.Errorf("initialize: sync profile content directory: %w", err)
		}
	}
	return &fileProfileContentBlobStore{
		root:  blobRoot,
		ops:   profileContentFileOperations{},
		known: make(map[string]struct{}),
	}, nil
}

type profileContentFileOperations struct {
	osFileOperations
}

func (profileContentFileOperations) ReadFile(path string) ([]byte, error) {
	return readFileBounded(path, MaxProfileTransferBytes)
}

func (s *fileProfileContentBlobStore) Ensure(
	descriptor model.ProfileContentDescriptor,
	body []byte,
) error {
	if err := validateProfileContentBody(body, descriptor); err != nil {
		return fmt.Errorf("%w: %v", ErrProfileContentBlobInvalid, err)
	}
	path, err := s.path(descriptor)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.known[descriptor.ContentSHA256]; ok {
		return nil
	}
	if existing, readErr := s.readLocked(path, descriptor); readErr == nil {
		if !bytes.Equal(existing, body) {
			return fmt.Errorf("%w: existing body differs", ErrProfileContentBlobInvalid)
		}
		// A prior attempt may have installed this pathname and then failed its
		// directory fsync. Re-sync before treating an unremembered blob as a
		// durable dependency of the next state snapshot.
		if err := s.syncDirectoryLocked(); err != nil {
			return fmt.Errorf("%w: sync existing blob directory: %v", ErrProfileContentBlobPersistence, err)
		}
		s.known[descriptor.ContentSHA256] = struct{}{}
		return nil
	} else if !errors.Is(readErr, ErrProfileContentBlobNotFound) {
		return readErr
	}

	temporary, err := s.writeTempLocked(body)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrProfileContentBlobPersistence, err)
	}
	renamed := false
	defer func() {
		if !renamed {
			_ = s.ops.Remove(temporary)
		}
	}()
	if err := s.ops.Rename(temporary, path); err != nil {
		return fmt.Errorf("%w: replace blob: %v", ErrProfileContentBlobPersistence, err)
	}
	renamed = true
	if err := s.syncDirectoryLocked(); err != nil {
		return fmt.Errorf("%w: sync blob directory: %v", ErrProfileContentBlobPersistence, err)
	}
	s.known[descriptor.ContentSHA256] = struct{}{}
	return nil
}

func (s *fileProfileContentBlobStore) Read(
	descriptor model.ProfileContentDescriptor,
) ([]byte, error) {
	path, err := s.path(descriptor)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	body, err := s.readLocked(path, descriptor)
	if err != nil {
		return nil, err
	}
	s.known[descriptor.ContentSHA256] = struct{}{}
	return body, nil
}

func (s *fileProfileContentBlobStore) Prune(
	roots map[string]model.ProfileContentDescriptor,
) error {
	if err := validateProfileContentBlobRoots(roots); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(s.root)
	if err != nil {
		return fmt.Errorf("%w: enumerate blobs: %v", ErrProfileContentBlobPersistence, err)
	}
	changed := false
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".blob.tmp-") {
			if err := s.ops.Remove(filepath.Join(s.root, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("%w: remove abandoned blob temp: %v", ErrProfileContentBlobPersistence, err)
			}
			changed = true
			continue
		}
		digest, valid := profileContentBlobDigestFromName(name)
		info, infoErr := entry.Info()
		if infoErr != nil {
			return fmt.Errorf("%w: inspect blob artifact %q: %v", ErrProfileContentBlobPersistence, name, infoErr)
		}
		if !valid || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: unexpected blob artifact %q", ErrProfileContentBlobInvalid, name)
		}
		canonical := "sha256:" + digest
		if _, retained := roots[canonical]; retained {
			continue
		}
		if err := s.ops.Remove(filepath.Join(s.root, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%w: remove orphan blob: %v", ErrProfileContentBlobPersistence, err)
		}
		delete(s.known, canonical)
		changed = true
	}
	if changed {
		if err := s.syncDirectoryLocked(); err != nil {
			return fmt.Errorf("%w: sync blob GC: %v", ErrProfileContentBlobPersistence, err)
		}
	}
	return nil
}

func (s *fileProfileContentBlobStore) path(
	descriptor model.ProfileContentDescriptor,
) (string, error) {
	if err := validateProfileContentDescriptor(descriptor); err != nil {
		return "", fmt.Errorf("%w: %v", ErrProfileContentBlobInvalid, err)
	}
	digest := strings.TrimPrefix(descriptor.ContentSHA256, "sha256:")
	return filepath.Join(s.root, digest+profileContentBlobSuffix), nil
}

func (s *fileProfileContentBlobStore) readLocked(
	path string,
	descriptor model.ProfileContentDescriptor,
) ([]byte, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrProfileContentBlobNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("%w: stat blob: %v", ErrProfileContentBlobPersistence, err)
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("%w: blob is not a regular file", ErrProfileContentBlobInvalid)
	}
	if info.Size() < 0 || uint64(info.Size()) != descriptor.ContentSizeBytes {
		return nil, fmt.Errorf("%w: blob size differs from descriptor", ErrProfileContentBlobInvalid)
	}
	if info.Mode().Perm() != 0o600 {
		if err := os.Chmod(path, 0o600); err != nil {
			return nil, fmt.Errorf("%w: secure blob: %v", ErrProfileContentBlobPersistence, err)
		}
		file, err := s.ops.Open(path)
		if err != nil {
			return nil, fmt.Errorf("%w: open secured blob: %v", ErrProfileContentBlobPersistence, err)
		}
		if err := file.Sync(); err != nil {
			_ = file.Close()
			return nil, fmt.Errorf("%w: sync secured blob: %v", ErrProfileContentBlobPersistence, err)
		}
		if err := file.Close(); err != nil {
			return nil, fmt.Errorf("%w: close secured blob: %v", ErrProfileContentBlobPersistence, err)
		}
	}
	body, err := s.ops.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%w: read blob: %v", ErrProfileContentBlobPersistence, err)
	}
	if err := validateProfileContentBody(body, descriptor); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrProfileContentBlobInvalid, err)
	}
	return body, nil
}

func (s *fileProfileContentBlobStore) writeTempLocked(body []byte) (string, error) {
	file, err := s.ops.CreateTemp(s.root, ".blob.tmp-*")
	if err != nil {
		return "", err
	}
	path := file.Name()
	closed := false
	keep := false
	defer func() {
		if !closed {
			_ = file.Close()
		}
		if !keep {
			_ = s.ops.Remove(path)
		}
	}()
	if err := file.Chmod(0o600); err != nil {
		return "", err
	}
	if _, err := io.Copy(file, bytes.NewReader(body)); err != nil {
		return "", err
	}
	if err := file.Sync(); err != nil {
		return "", err
	}
	if err := file.Close(); err != nil {
		closed = true
		return "", err
	}
	closed = true
	keep = true
	return path, nil
}

func (s *fileProfileContentBlobStore) syncDirectoryLocked() error {
	directory, err := s.ops.Open(s.root)
	if err != nil {
		return err
	}
	if err := directory.Sync(); err != nil {
		_ = directory.Close()
		return err
	}
	return directory.Close()
}

func validateProfileContentBlobRoots(
	roots map[string]model.ProfileContentDescriptor,
) error {
	for digest, descriptor := range roots {
		if digest != descriptor.ContentSHA256 {
			return fmt.Errorf("%w: blob root identity differs from descriptor", ErrProfileContentBlobInvalid)
		}
		if err := validateProfileContentDescriptor(descriptor); err != nil {
			return fmt.Errorf("%w: blob root: %v", ErrProfileContentBlobInvalid, err)
		}
	}
	return nil
}

func addProfileContentBlobRoot(
	roots map[string]model.ProfileContentDescriptor,
	descriptor model.ProfileContentDescriptor,
) error {
	if err := validateProfileContentDescriptor(descriptor); err != nil {
		return fmt.Errorf("%w: blob root: %v", ErrProfileContentBlobInvalid, err)
	}
	if existing, ok := roots[descriptor.ContentSHA256]; ok && existing != descriptor {
		return fmt.Errorf("%w: blob root descriptors conflict", ErrProfileContentBlobInvalid)
	}
	roots[descriptor.ContentSHA256] = descriptor
	return nil
}

func profileContentBlobDigestFromName(name string) (string, bool) {
	if !strings.HasSuffix(name, profileContentBlobSuffix) {
		return "", false
	}
	digest := strings.TrimSuffix(name, profileContentBlobSuffix)
	if len(digest) != 2*sha256.Size || digest != strings.ToLower(digest) {
		return "", false
	}
	decoded, err := hex.DecodeString(digest)
	return digest, err == nil && len(decoded) == sha256.Size
}

package cachefile

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sync"

	"github.com/metacubex/bbolt"
	"github.com/vmihailenco/msgpack/v5"
)

var (
	ErrResourceEffectsConflict         = errors.New("cache resource effects compare-and-swap conflict")
	ErrResourceEffectsUnavailable      = errors.New("cache resource effects database unavailable")
	ErrResourceEffectsInvalidSnapshot  = errors.New("cache resource effects invalid snapshot")
	ErrResourceEffectsSealed           = errors.New("cache resource effects batch already applied")
	ErrResourceEffectsInvalidRevision  = errors.New("cache resource effects invalid revision")
	ErrResourceEffectsRevisionOverflow = errors.New("cache resource effects revision overflow")
)

// Existing entries need no migration: a missing revision is revision zero.
// The actual bucket and raw key occupy separate bucket/key components, framing
// the namespace without shrinking bbolt's supported resource-key length.
var bucketResourceEffectsRevision = []byte("_netpilot_resource_effects_revision_v1")

// ResourceEffectSnapshot retains the exact value and existence observed by a
// resource read. Capture it before the shared read or HTTP request starts, and
// pass the same snapshot to Stage; recapturing during commit preparation would
// incorrectly associate a newer cache value with an older response.
//
// The fields are private so callers cannot change its key, database or preimage.
// Both bytes and a persisted per-key revision participate in the CAS. All
// writers to these keys must use writeResourceEffectTx; arbitrary direct bbolt
// writers cannot be fenced against ABA. The activation owner must additionally
// provide its own ownership/generation fencing across Apply and Rollback. This
// package does not decide that owner.
type ResourceEffectSnapshot struct {
	db    *bbolt.DB
	kind  resourceEffectKind
	key   []byte
	image resourceEffectImage
	valid bool
}

type resourceEffectKind uint8

const (
	resourceEffectETag resourceEffectKind = iota + 1
	resourceEffectSubscriptionInfo
)

func (k resourceEffectKind) bucket() []byte {
	switch k {
	case resourceEffectETag:
		return bucketETag
	case resourceEffectSubscriptionInfo:
		return bucketSubscriptionInfo
	default:
		return nil
	}
}

type resourceEffectImage struct {
	exists   bool
	value    []byte
	revision uint64
}

func (i resourceEffectImage) clone() resourceEffectImage {
	return resourceEffectImage{exists: i.exists, value: bytes.Clone(i.value), revision: i.revision}
}

func (i resourceEffectImage) equal(other resourceEffectImage) bool {
	return i.exists == other.exists && bytes.Equal(i.value, other.value) && i.revision == other.revision
}

type resourceEffectOperation struct {
	kind   resourceEffectKind
	key    []byte
	before resourceEffectImage
	after  resourceEffectImage
}

// ResourceEffectsBatch stages changes to the existing ETag and subscription
// buckets. Stage only copies/encodes data in memory. Apply validates every
// preimage and writes every change in one DB.Update transaction. Callers must
// serialize formal activation with their own exact-owner/generation checks.
type ResourceEffectsBatch struct {
	mu     sync.Mutex
	db     *bbolt.DB
	ops    []resourceEffectOperation
	sealed bool
}

// ResourceEffectsRestore contains only entries actually written by one
// successful Apply. It stores their original raw bytes, including unknown
// encoded fields, and their actual postimages and revisions. A same-byte write
// still advances the revision and participates in this token. It never deletes
// an entire bucket or restores unrelated cache entries.
type ResourceEffectsRestore struct {
	mu         sync.Mutex
	db         *bbolt.DB
	ops        []resourceEffectOperation
	rolledBack bool
}

func (c *CacheFile) NewResourceEffectsBatch() *ResourceEffectsBatch {
	var db *bbolt.DB
	if c != nil {
		db = c.DB
	}
	return &ResourceEffectsBatch{db: db}
}

// CaptureETagWithHash reads the current ETag and captures its exact persisted
// preimage in the same read transaction. The existing GetETagWithHash API and
// msgpack entry encoding are unchanged.
func (c *CacheFile) CaptureETagWithHash(url string) (EtagWithHash, ResourceEffectSnapshot, error) {
	snapshot, err := c.captureResourceEffect(resourceEffectETag, url)
	if err != nil {
		return EtagWithHash{}, ResourceEffectSnapshot{}, err
	}
	var value EtagWithHash
	if snapshot.image.exists {
		if err := msgpack.Unmarshal(snapshot.image.value, &value); err != nil {
			return EtagWithHash{}, ResourceEffectSnapshot{}, err
		}
	}
	return value, snapshot, nil
}

// CaptureSubscriptionInfo reads the current raw subscription header and
// captures its preimage in the same read transaction. A stored empty header
// remains distinct from an absent record even though the returned strings match.
func (c *CacheFile) CaptureSubscriptionInfo(name string) (string, ResourceEffectSnapshot, error) {
	snapshot, err := c.captureResourceEffect(resourceEffectSubscriptionInfo, name)
	if err != nil {
		return "", ResourceEffectSnapshot{}, err
	}
	return string(snapshot.image.value), snapshot, nil
}

func (c *CacheFile) captureResourceEffect(kind resourceEffectKind, key string) (ResourceEffectSnapshot, error) {
	if c == nil || c.DB == nil {
		return ResourceEffectSnapshot{}, ErrResourceEffectsUnavailable
	}
	snapshot := ResourceEffectSnapshot{db: c.DB, kind: kind, key: []byte(key)}
	err := snapshot.db.View(func(tx *bbolt.Tx) error {
		image, err := readResourceEffectImage(tx, kind, snapshot.key)
		if err != nil {
			return err
		}
		snapshot.image = image.clone()
		return nil
	})
	if err != nil {
		return ResourceEffectSnapshot{}, err
	}
	snapshot.valid = true
	return snapshot, nil
}

// StageETagWithHash encodes the value exactly as SetETagWithHash does and keeps
// an immutable copy. expected must come from CaptureETagWithHash on this DB.
func (b *ResourceEffectsBatch) StageETagWithHash(expected ResourceEffectSnapshot, value EtagWithHash) error {
	encoded, err := msgpack.Marshal(value)
	if err != nil {
		return err
	}
	return b.stage(expected, resourceEffectETag, encoded)
}

// StageSubscriptionInfo stages the same raw bytes as SetSubscriptionInfo.
// expected must come from CaptureSubscriptionInfo on this DB.
func (b *ResourceEffectsBatch) StageSubscriptionInfo(expected ResourceEffectSnapshot, value string) error {
	return b.stage(expected, resourceEffectSubscriptionInfo, []byte(value))
}

func (b *ResourceEffectsBatch) stage(expected ResourceEffectSnapshot, kind resourceEffectKind, value []byte) error {
	if b == nil {
		return ErrResourceEffectsUnavailable
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.sealed {
		return ErrResourceEffectsSealed
	}
	if b.db == nil {
		return ErrResourceEffectsUnavailable
	}
	if !expected.valid || expected.db != b.db || expected.kind != kind {
		return ErrResourceEffectsInvalidSnapshot
	}
	for i := range b.ops {
		op := &b.ops[i]
		if op.kind != kind || !bytes.Equal(op.key, expected.key) {
			continue
		}
		// Multiple reads may stage the same resource, but a later capture must
		// never replace the request-start preimage with a newer persisted value.
		if !op.before.equal(expected.image) {
			return resourceEffectsConflict(kind, expected.key)
		}
		op.after = resourceEffectImage{exists: true, value: bytes.Clone(value)}
		return nil
	}
	b.ops = append(b.ops, resourceEffectOperation{
		kind: kind, key: bytes.Clone(expected.key), before: expected.image.clone(),
		after: resourceEffectImage{exists: true, value: bytes.Clone(value)},
	})
	return nil
}

// Validate is an advisory read-only check. Apply repeats every comparison in
// its write transaction, since another writer may run after Validate returns.
func (b *ResourceEffectsBatch) Validate() error {
	if b == nil {
		return ErrResourceEffectsUnavailable
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.sealed {
		return ErrResourceEffectsSealed
	}
	if b.db == nil {
		return ErrResourceEffectsUnavailable
	}
	return b.db.View(func(tx *bbolt.Tx) error { return validateResourceEffects(tx, b.ops, false) })
}

// Apply seals the batch and atomically compares and writes its staged entries.
// An error returns no restore token and leaves all DB entries unchanged.
// It reserves one revision increment for immediate rollback; a revision with
// fewer than two increments left fails closed before any entry is written.
func (b *ResourceEffectsBatch) Apply() (*ResourceEffectsRestore, error) {
	if b == nil {
		return nil, ErrResourceEffectsUnavailable
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.sealed {
		return nil, ErrResourceEffectsSealed
	}
	b.sealed = true
	if b.db == nil {
		return nil, ErrResourceEffectsUnavailable
	}
	restore := &ResourceEffectsRestore{db: b.db}
	err := b.db.Update(func(tx *bbolt.Tx) error {
		if err := validateResourceEffects(tx, b.ops, false); err != nil {
			return err
		}
		for _, op := range b.ops {
			if op.before.revision >= math.MaxUint64-1 {
				return ErrResourceEffectsRevisionOverflow
			}
		}
		for _, op := range b.ops {
			if err := writeResourceEffectImage(tx, op.kind, op.key, op.after); err != nil {
				return err
			}
			postimage, err := readResourceEffectImage(tx, op.kind, op.key)
			if err != nil {
				return err
			}
			restore.ops = append(restore.ops, resourceEffectOperation{
				kind: op.kind, key: bytes.Clone(op.key),
				before: op.before.clone(), after: postimage.clone(),
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return restore, nil
}

// Rollback atomically restores the original images only if every current entry
// still equals this Apply's postimage and revision. A conflict leaves all entries
// unchanged, including every newer writer's value. Successful rollback is idempotent.
// Restoring the old bytes advances the revision; it never rewinds the revision.
// Arbitrary direct bbolt writes remain outside this generation contract.
func (r *ResourceEffectsRestore) Rollback() error {
	if r == nil {
		return ErrResourceEffectsUnavailable
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.rolledBack {
		return nil
	}
	if r.db == nil {
		return ErrResourceEffectsUnavailable
	}
	err := r.db.Update(func(tx *bbolt.Tx) error {
		if err := validateResourceEffects(tx, r.ops, true); err != nil {
			return err
		}
		for _, op := range r.ops {
			if err := writeResourceEffectImage(tx, op.kind, op.key, op.before); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		r.rolledBack = true
	}
	return err
}

func validateResourceEffects(tx *bbolt.Tx, ops []resourceEffectOperation, postimage bool) error {
	for _, op := range ops {
		current, err := readResourceEffectImage(tx, op.kind, op.key)
		if err != nil {
			return err
		}
		expected := op.before
		if postimage {
			expected = op.after
		}
		if !current.equal(expected) {
			return resourceEffectsConflict(op.kind, op.key)
		}
	}
	return nil
}

func readResourceEffectImage(tx *bbolt.Tx, kind resourceEffectKind, key []byte) (resourceEffectImage, error) {
	revision, err := readResourceEffectRevision(tx, kind.bucket(), key)
	if err != nil {
		return resourceEffectImage{}, err
	}
	bucket := tx.Bucket(kind.bucket())
	if bucket == nil {
		return resourceEffectImage{revision: revision}, nil
	}
	if bucket.Bucket(key) != nil {
		return resourceEffectImage{}, bbolt.ErrIncompatibleValue
	}
	value := bucket.Get(key)
	return resourceEffectImage{exists: value != nil, value: value, revision: revision}, nil
}

func writeResourceEffectImage(tx *bbolt.Tx, kind resourceEffectKind, key []byte, image resourceEffectImage) error {
	if image.exists {
		value := image.value
		if value == nil {
			value = []byte{}
		}
		return writeResourceEffectTx(tx, kind.bucket(), key, value)
	}
	return writeResourceEffectTx(tx, kind.bucket(), key, nil)
}

// writeResourceEffectTx is the shared write boundary for existing Set methods
// and resource batches. The caller must return its error from DB.Update/Batch
// so the value and monotonically increasing revision commit atomically.
// nil deletes an entry; a non-nil empty slice stores a legal empty value.
// Every invocation advances the revision, including same-byte writes/deletes.
func writeResourceEffectTx(tx *bbolt.Tx, bucketName, key, value []byte) error {
	revision, err := readResourceEffectRevision(tx, bucketName, key)
	if err != nil {
		return err
	}
	if revision == math.MaxUint64 {
		return ErrResourceEffectsRevisionOverflow
	}
	if value != nil {
		bucket, err := tx.CreateBucketIfNotExists(bucketName)
		if err != nil {
			return err
		}
		if err := bucket.Put(key, value); err != nil {
			return err
		}
	} else if bucket := tx.Bucket(bucketName); bucket != nil {
		if err := bucket.Delete(key); err != nil {
			return err
		}
	}
	revisionRoot, err := tx.CreateBucketIfNotExists(bucketResourceEffectsRevision)
	if err != nil {
		return err
	}
	revisions, err := revisionRoot.CreateBucketIfNotExists(bucketName)
	if err != nil {
		return err
	}
	var encoded [8]byte
	binary.BigEndian.PutUint64(encoded[:], revision+1)
	return revisions.Put(key, encoded[:])
}

func readResourceEffectRevision(tx *bbolt.Tx, bucketName, key []byte) (uint64, error) {
	revisionRoot := tx.Bucket(bucketResourceEffectsRevision)
	if revisionRoot == nil {
		return 0, nil
	}
	revisions := revisionRoot.Bucket(bucketName)
	if revisions == nil {
		if revisionRoot.Get(bucketName) != nil {
			return 0, ErrResourceEffectsInvalidRevision
		}
		return 0, nil
	}
	if revisions.Bucket(key) != nil {
		return 0, ErrResourceEffectsInvalidRevision
	}
	encoded := revisions.Get(key)
	if encoded == nil {
		return 0, nil
	}
	if len(encoded) != 8 {
		return 0, ErrResourceEffectsInvalidRevision
	}
	return binary.BigEndian.Uint64(encoded), nil
}

func resourceEffectsConflict(kind resourceEffectKind, key []byte) error {
	return fmt.Errorf("%w: bucket %q key %q", ErrResourceEffectsConflict, kind.bucket(), key)
}

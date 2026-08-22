package cachefile

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/bbolt"
	"github.com/metacubex/mihomo/common/utils"
	"github.com/vmihailenco/msgpack/v5"
)

// Each test opens the real bbolt implementation at its own temporary path.
// None calls Cache(), changes C.Path, or opens the user's singleton database.
func newResourceEffectsTestCache(t *testing.T) *CacheFile {
	t.Helper()
	db, err := bbolt.Open(filepath.Join(t.TempDir(), "cache.db"), 0o600, &bbolt.Options{Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("real bbolt fixture: %s (fresh CacheFile constructor, no singleton)", db.Path())
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	return &CacheFile{DB: db}
}

func resourceEffectsTestImage(t *testing.T, c *CacheFile, kind resourceEffectKind, key string) resourceEffectImage {
	t.Helper()
	var image resourceEffectImage
	if err := c.DB.View(func(tx *bbolt.Tx) error {
		current, err := readResourceEffectImage(tx, kind, []byte(key))
		image = current.clone()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return image
}

func resourceEffectsTestWrite(t *testing.T, c *CacheFile, kind resourceEffectKind, key string, value []byte) {
	t.Helper()
	if err := c.DB.Update(func(tx *bbolt.Tx) error {
		return writeResourceEffectTx(tx, kind.bucket(), []byte(key), value)
	}); err != nil {
		t.Fatal(err)
	}
}

// Direct writes are used only for legacy/malformed fixtures and for the
// documented boundary where another writer has not adopted the revision helper.
func resourceEffectsTestLegacyWrite(t *testing.T, c *CacheFile, kind resourceEffectKind, key string, value []byte) {
	t.Helper()
	if err := c.DB.Update(func(tx *bbolt.Tx) error {
		bucket, err := tx.CreateBucketIfNotExists(kind.bucket())
		if err != nil {
			return err
		}
		if value == nil {
			return bucket.Delete([]byte(key))
		}
		return bucket.Put([]byte(key), value)
	}); err != nil {
		t.Fatal(err)
	}
}

func resourceEffectsTestCaptureSub(t *testing.T, c *CacheFile, key string) ResourceEffectSnapshot {
	t.Helper()
	_, snapshot, err := c.CaptureSubscriptionInfo(key)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func resourceEffectsTestStageSub(t *testing.T, b *ResourceEffectsBatch, snapshot ResourceEffectSnapshot, value string) {
	t.Helper()
	if err := b.StageSubscriptionInfo(snapshot, value); err != nil {
		t.Fatal(err)
	}
}

func resourceEffectsTestApply(t *testing.T, b *ResourceEffectsBatch) *ResourceEffectsRestore {
	t.Helper()
	restore, err := b.Apply()
	if err != nil {
		t.Fatal(err)
	}
	if restore == nil {
		t.Fatal("successful Apply returned no restore token")
	}
	return restore
}

func TestResourceEffectsActualSchemaAndRawRollback(t *testing.T) {
	c := newResourceEffectsTestCache(t)
	const url = "https://actual-provider.example/subscription?user=one"
	const name = "same-display-name"
	oldETag := EtagWithHash{Hash: utils.MakeHash([]byte("actual-original-body")), ETag: `"original"`, Time: time.Unix(1720000000, 123456789).UTC()}
	c.SetETagWithHash(url, oldETag)
	c.SetSubscriptionInfo(name, "upload=1; download=2; total=3000; expire=4102444800")
	encodedOriginal, err := msgpack.Marshal(oldETag)
	if err != nil {
		t.Fatal(err)
	}
	if got := resourceEffectsTestImage(t, c, resourceEffectETag, url); !bytes.Equal(got.value, encodedOriginal) {
		t.Fatal("existing setter does not use the actual EtagWithHash msgpack encoding")
	}
	// A future writer's field must survive exact rollback without re-encoding.
	withFuture := struct {
		Hash   utils.HashType
		ETag   string
		Time   time.Time
		Future []byte
	}{oldETag.Hash, oldETag.ETag, oldETag.Time, []byte("preserve-user-future-field")}
	futureRaw, err := msgpack.Marshal(withFuture)
	if err != nil {
		t.Fatal(err)
	}
	resourceEffectsTestLegacyWrite(t, c, resourceEffectETag, url, futureRaw)
	c.SetSubscriptionInfo("other-user", "keep=unrelated-user-value")
	c.SetStorage("unrelated-storage", []byte("keep-storage-schema"))
	originalETag := resourceEffectsTestImage(t, c, resourceEffectETag, url)
	originalSub := resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, name)
	unrelated := resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, "other-user")
	gotETag, etagSnapshot, err := c.CaptureETagWithHash(url)
	if err != nil || !gotETag.Hash.Equal(oldETag.Hash) || gotETag.ETag != oldETag.ETag || !gotETag.Time.Equal(oldETag.Time) {
		t.Fatalf("actual ETag capture: got=%+v error=%v", gotETag, err)
	}
	gotSub, subSnapshot, err := c.CaptureSubscriptionInfo(name)
	if err != nil || gotSub != string(originalSub.value) {
		t.Fatalf("actual subscription capture: got=%q error=%v", gotSub, err)
	}
	b := c.NewResourceEffectsBatch()
	newETag := EtagWithHash{Hash: utils.MakeHash([]byte("complete-candidate-body")), ETag: `"candidate"`, Time: oldETag.Time.Add(time.Hour)}
	if err := b.StageETagWithHash(etagSnapshot, newETag); err != nil {
		t.Fatal(err)
	}
	resourceEffectsTestStageSub(t, b, subSnapshot, "upload=900; download=800; total=7000; expire=4102444999")
	if err := b.Validate(); err != nil {
		t.Fatal(err)
	}
	if !resourceEffectsTestImage(t, c, resourceEffectETag, url).equal(originalETag) || !resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, name).equal(originalSub) {
		t.Fatal("staging or read-only validation mutated persisted entries")
	}
	restore := resourceEffectsTestApply(t, b)
	committedETag := c.GetETagWithHash(url)
	if !committedETag.Hash.Equal(newETag.Hash) || committedETag.ETag != newETag.ETag || !committedETag.Time.Equal(newETag.Time) || c.GetSubscriptionInfo(name) != "upload=900; download=800; total=7000; expire=4102444999" {
		t.Fatal("existing Get APIs did not decode committed real-schema records")
	}
	if len(restore.ops) != 2 || restore.ops[0].after.revision != originalETag.revision+1 || restore.ops[1].after.revision != originalSub.revision+1 {
		t.Fatal("restore token does not contain exactly the actual writes and post-revisions")
	}
	if err := restore.Rollback(); err != nil {
		t.Fatal(err)
	}
	rolledETag := resourceEffectsTestImage(t, c, resourceEffectETag, url)
	rolledSub := resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, name)
	if !bytes.Equal(rolledETag.value, futureRaw) || rolledETag.revision != originalETag.revision+2 || !bytes.Equal(rolledSub.value, originalSub.value) || rolledSub.revision != originalSub.revision+2 {
		t.Fatal("rollback did not preserve raw future fields and monotonically advance revisions")
	}
	if !resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, "other-user").equal(unrelated) || !bytes.Equal(c.GetStorage("unrelated-storage"), []byte("keep-storage-schema")) {
		t.Fatal("resource transaction affected another user or existing storage schema")
	}
	if err := restore.Rollback(); err != nil || !resourceEffectsTestImage(t, c, resourceEffectETag, url).equal(rolledETag) {
		t.Fatalf("successful rollback is not idempotent: %v", err)
	}
}

func TestResourceEffectsAbsentAndEmptyAreDifferent(t *testing.T) {
	for _, initiallyPresent := range []bool{false, true} {
		t.Run(map[bool]string{false: "absent-to-empty", true: "empty-to-absent"}[initiallyPresent], func(t *testing.T) {
			c := newResourceEffectsTestCache(t)
			const key = "empty-legal-header"
			if initiallyPresent {
				resourceEffectsTestLegacyWrite(t, c, resourceEffectSubscriptionInfo, key, []byte{})
			}
			value, snapshot, err := c.CaptureSubscriptionInfo(key)
			if err != nil || value != "" || snapshot.image.exists != initiallyPresent || snapshot.image.revision != 0 {
				t.Fatalf("capture legacy empty/absent: value=%q snapshot=%+v error=%v", value, snapshot.image, err)
			}
			b := c.NewResourceEffectsBatch()
			resourceEffectsTestStageSub(t, b, snapshot, "candidate")
			if initiallyPresent {
				resourceEffectsTestLegacyWrite(t, c, resourceEffectSubscriptionInfo, key, nil)
			} else {
				resourceEffectsTestLegacyWrite(t, c, resourceEffectSubscriptionInfo, key, []byte{})
			}
			current := resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, key)
			if err := b.Validate(); !errors.Is(err, ErrResourceEffectsConflict) {
				t.Fatalf("empty-vs-absent conflict was missed by Validate: %v", err)
			}
			if restore, err := b.Apply(); restore != nil || !errors.Is(err, ErrResourceEffectsConflict) {
				t.Fatalf("empty-vs-absent conflict was missed by Apply: restore=%v error=%v", restore, err)
			}
			if !resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, key).equal(current) {
				t.Fatal("conflict overwrote the changed legacy entry")
			}
		})
	}
	t.Run("restore-empty-and-restore-absent", func(t *testing.T) {
		c := newResourceEffectsTestCache(t)
		resourceEffectsTestWrite(t, c, resourceEffectSubscriptionInfo, "empty", []byte{})
		b := c.NewResourceEffectsBatch()
		resourceEffectsTestStageSub(t, b, resourceEffectsTestCaptureSub(t, c, "empty"), "new-empty")
		resourceEffectsTestStageSub(t, b, resourceEffectsTestCaptureSub(t, c, "absent"), "new-absent")
		restore := resourceEffectsTestApply(t, b)
		if err := restore.Rollback(); err != nil {
			t.Fatal(err)
		}
		empty := resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, "empty")
		absent := resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, "absent")
		if !empty.exists || len(empty.value) != 0 || absent.exists || absent.revision != 2 {
			t.Fatalf("rollback collapsed empty and absent or lost tombstone revision: empty=%+v absent=%+v", empty, absent)
		}
	})
}

func TestResourceEffectsRequestStartSnapshotAndAtomicConflict(t *testing.T) {
	c := newResourceEffectsTestCache(t)
	resourceEffectsTestWrite(t, c, resourceEffectSubscriptionInfo, "one", []byte("old-one"))
	resourceEffectsTestWrite(t, c, resourceEffectSubscriptionInfo, "two", []byte("old-two"))
	one := resourceEffectsTestCaptureSub(t, c, "one")
	two := resourceEffectsTestCaptureSub(t, c, "two")
	resourceEffectsTestWrite(t, c, resourceEffectSubscriptionInfo, "two", []byte("newer-two"))
	b := c.NewResourceEffectsBatch()
	resourceEffectsTestStageSub(t, b, one, "candidate-one")
	// Stage happens after the newer writer. It must retain the old capture.
	resourceEffectsTestStageSub(t, b, two, "old-request-response")
	beforeOne := resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, "one")
	beforeTwo := resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, "two")
	if restore, err := b.Apply(); restore != nil || !errors.Is(err, ErrResourceEffectsConflict) {
		t.Fatalf("stale response was relabeled with a newer preimage: restore=%v error=%v", restore, err)
	}
	if !resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, "one").equal(beforeOne) || !resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, "two").equal(beforeTwo) {
		t.Fatal("one-key CAS conflict partially changed another key")
	}
	if _, err := b.Apply(); !errors.Is(err, ErrResourceEffectsSealed) {
		t.Fatalf("failed Apply did not seal the batch: %v", err)
	}
}

func TestResourceEffectsApplyErrorRollsBackEarlierWrites(t *testing.T) {
	c := newResourceEffectsTestCache(t)
	b := c.NewResourceEffectsBatch()
	resourceEffectsTestStageSub(t, b, resourceEffectsTestCaptureSub(t, c, "first-valid-key"), "candidate")
	resourceEffectsTestStageSub(t, b, resourceEffectsTestCaptureSub(t, c, ""), "invalid-empty-key")
	if restore, err := b.Apply(); restore != nil || !errors.Is(err, bbolt.ErrKeyRequired) {
		t.Fatalf("actual second Put failure: restore=%v error=%v", restore, err)
	}
	if err := c.DB.View(func(tx *bbolt.Tx) error {
		if tx.Bucket(bucketSubscriptionInfo) != nil || tx.Bucket(bucketResourceEffectsRevision) != nil {
			t.Error("failed Update committed an earlier write, revision, or new bucket")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestResourceEffectsRollbackPreservesNewerWriterAtomically(t *testing.T) {
	c := newResourceEffectsTestCache(t)
	resourceEffectsTestWrite(t, c, resourceEffectSubscriptionInfo, "one", []byte("old-one"))
	resourceEffectsTestWrite(t, c, resourceEffectSubscriptionInfo, "two", []byte("old-two"))
	b := c.NewResourceEffectsBatch()
	resourceEffectsTestStageSub(t, b, resourceEffectsTestCaptureSub(t, c, "one"), "own-one")
	resourceEffectsTestStageSub(t, b, resourceEffectsTestCaptureSub(t, c, "two"), "own-two")
	restore := resourceEffectsTestApply(t, b)
	resourceEffectsTestWrite(t, c, resourceEffectSubscriptionInfo, "two", []byte("newer-two"))
	one := resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, "one")
	two := resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, "two")
	if err := restore.Rollback(); !errors.Is(err, ErrResourceEffectsConflict) {
		t.Fatalf("rollback failed to detect a newer writer: %v", err)
	}
	if !resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, "one").equal(one) || !resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, "two").equal(two) {
		t.Fatal("conflicting rollback changed an owned value or overwrote the newer writer")
	}
}

func TestResourceEffectsRevisionDetectsABAAndSameByteWrites(t *testing.T) {
	for _, phase := range []string{"snapshot-ABA", "rollback-ABA", "snapshot-same-byte", "same-byte-apply-and-rollback"} {
		t.Run(phase, func(t *testing.T) {
			c := newResourceEffectsTestCache(t)
			const key = "versioned-actual-record"
			resourceEffectsTestWrite(t, c, resourceEffectSubscriptionInfo, key, []byte("A"))
			snapshot := resourceEffectsTestCaptureSub(t, c, key)
			b := c.NewResourceEffectsBatch()
			resourceEffectsTestStageSub(t, b, snapshot, "A")
			switch phase {
			case "snapshot-ABA", "snapshot-same-byte":
				if phase == "snapshot-ABA" {
					resourceEffectsTestWrite(t, c, resourceEffectSubscriptionInfo, key, []byte("B"))
				}
				resourceEffectsTestWrite(t, c, resourceEffectSubscriptionInfo, key, []byte("A"))
				current := resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, key)
				if !bytes.Equal(current.value, snapshot.image.value) || current.revision <= snapshot.image.revision {
					t.Fatal("fixture did not return to A with a newer persisted revision")
				}
				if restore, err := b.Apply(); restore != nil || !errors.Is(err, ErrResourceEffectsConflict) {
					t.Fatalf("revision CAS missed ABA/same-byte writer: restore=%v error=%v", restore, err)
				}
			case "rollback-ABA":
				restore := resourceEffectsTestApply(t, b)
				resourceEffectsTestWrite(t, c, resourceEffectSubscriptionInfo, key, []byte("B"))
				resourceEffectsTestWrite(t, c, resourceEffectSubscriptionInfo, key, []byte("A"))
				current := resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, key)
				if err := restore.Rollback(); !errors.Is(err, ErrResourceEffectsConflict) {
					t.Fatalf("rollback missed ABA to its own postimage: %v", err)
				}
				if !resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, key).equal(current) {
					t.Fatal("ABA rollback overwrote a newer revision")
				}
			case "same-byte-apply-and-rollback":
				restore := resourceEffectsTestApply(t, b)
				if len(restore.ops) != 1 || restore.ops[0].after.revision != snapshot.image.revision+1 {
					t.Fatal("same-byte Apply did not advance revision and record its actual write")
				}
				if err := restore.Rollback(); err != nil {
					t.Fatal(err)
				}
				current := resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, key)
				if string(current.value) != "A" || current.revision != snapshot.image.revision+2 {
					t.Fatal("rollback rewound revision instead of advancing it")
				}
				oldSnapshotBatch := c.NewResourceEffectsBatch()
				resourceEffectsTestStageSub(t, oldSnapshotBatch, snapshot, "stale")
				if _, err := oldSnapshotBatch.Apply(); !errors.Is(err, ErrResourceEffectsConflict) {
					t.Fatalf("restored bytes allowed old snapshot reuse: %v", err)
				}
			}
		})
	}
}

func TestResourceEffectsExistingSetAPIsFenceABAAndSameByteWrites(t *testing.T) {
	for _, kind := range []resourceEffectKind{resourceEffectETag, resourceEffectSubscriptionInfo} {
		for _, phase := range []string{"snapshot-ABA", "snapshot-same-byte", "rollback-ABA", "rollback-same-byte"} {
			t.Run(string(kind.bucket())+"/"+phase, func(t *testing.T) {
				c := newResourceEffectsTestCache(t)
				const key = "actual-existing-Set-key"
				etag := func(value string) EtagWithHash {
					return EtagWithHash{Hash: utils.MakeHash([]byte(value)), ETag: value, Time: time.Unix(1730000000, 12345).UTC()}
				}
				write := func(value string) {
					if kind == resourceEffectETag {
						c.SetETagWithHash(key, etag(value))
					} else {
						c.SetSubscriptionInfo(key, value)
					}
				}
				write("A")
				var snapshot ResourceEffectSnapshot
				var err error
				if kind == resourceEffectETag {
					_, snapshot, err = c.CaptureETagWithHash(key)
				} else {
					_, snapshot, err = c.CaptureSubscriptionInfo(key)
				}
				if err != nil || snapshot.image.revision != 1 {
					t.Fatalf("existing Set failed to establish revision one: image=%+v error=%v", snapshot.image, err)
				}
				b := c.NewResourceEffectsBatch()
				if kind == resourceEffectETag {
					err = b.StageETagWithHash(snapshot, etag("candidate"))
				} else {
					err = b.StageSubscriptionInfo(snapshot, "candidate")
				}
				if err != nil {
					t.Fatal(err)
				}
				isRollback := phase == "rollback-ABA" || phase == "rollback-same-byte"
				var restore *ResourceEffectsRestore
				if isRollback {
					restore = resourceEffectsTestApply(t, b)
				}
				beforeWriter := resourceEffectsTestImage(t, c, kind, key)
				writeCount := uint64(1)
				if phase == "snapshot-ABA" || phase == "rollback-ABA" {
					write("B")
					writeCount++
				}
				if isRollback {
					write("candidate")
				} else {
					write("A")
				}
				current := resourceEffectsTestImage(t, c, kind, key)
				if !bytes.Equal(current.value, beforeWriter.value) || current.revision != beforeWriter.revision+writeCount {
					t.Fatalf("existing Set did not preserve byte encoding and advance revision per write: before=%+v after=%+v", beforeWriter, current)
				}
				if isRollback {
					if err := restore.Rollback(); !errors.Is(err, ErrResourceEffectsConflict) {
						t.Fatalf("existing Set ABA/same-byte writer allowed old rollback: %v", err)
					}
				} else if restore, err := b.Apply(); restore != nil || !errors.Is(err, ErrResourceEffectsConflict) {
					t.Fatalf("existing Set ABA/same-byte writer allowed stale Apply: restore=%v error=%v", restore, err)
				}
				if !resourceEffectsTestImage(t, c, kind, key).equal(current) {
					t.Fatal("CAS conflict overwrote the real existing setter's newer entry")
				}
				t.Logf("actual Set API preserved postimage bytes, revision %d -> %d, old %s rejected", beforeWriter.revision, current.revision, phase)
			})
		}
	}
}

func TestResourceEffectsStageCopiesAndDuplicateSnapshots(t *testing.T) {
	c := newResourceEffectsTestCache(t)
	resourceEffectsTestWrite(t, c, resourceEffectSubscriptionInfo, "copy", []byte("original-copy"))
	snapshot := resourceEffectsTestCaptureSub(t, c, "copy")
	b := c.NewResourceEffectsBatch()
	payload := []byte("staged-copy")
	if err := b.stage(snapshot, resourceEffectSubscriptionInfo, payload); err != nil {
		t.Fatal(err)
	}
	copy(payload, "caller-edit")
	copy(snapshot.key, "evil")
	copy(snapshot.image.value, "caller-mutated")
	restore := resourceEffectsTestApply(t, b)
	if c.GetSubscriptionInfo("copy") != "staged-copy" || c.GetSubscriptionInfo("evil") != "" {
		t.Fatal("staged operation retained caller-owned key/value memory")
	}
	if err := restore.Rollback(); err != nil || c.GetSubscriptionInfo("copy") != "original-copy" {
		t.Fatalf("restore preimage retained caller-owned snapshot memory: %v", err)
	}
	duplicate := resourceEffectsTestCaptureSub(t, c, "copy")
	duplicateBatch := c.NewResourceEffectsBatch()
	resourceEffectsTestStageSub(t, duplicateBatch, duplicate, "first-staged")
	resourceEffectsTestStageSub(t, duplicateBatch, duplicate, "last-staged")
	if len(duplicateBatch.ops) != 1 {
		t.Fatal("same key/snapshot stages were not merged")
	}
	resourceEffectsTestWrite(t, c, resourceEffectSubscriptionInfo, "copy", []byte("newer"))
	newSnapshot := resourceEffectsTestCaptureSub(t, c, "copy")
	if err := duplicateBatch.StageSubscriptionInfo(newSnapshot, "relabel-old-candidate"); !errors.Is(err, ErrResourceEffectsConflict) {
		t.Fatalf("different duplicate snapshot replaced original preimage: %v", err)
	}
}

func TestResourceEffectsValidateIsAdvisoryAndConcurrentCAS(t *testing.T) {
	c := newResourceEffectsTestCache(t)
	resourceEffectsTestWrite(t, c, resourceEffectSubscriptionInfo, "race", []byte("original"))
	snapshot := resourceEffectsTestCaptureSub(t, c, "race")
	batches := []*ResourceEffectsBatch{c.NewResourceEffectsBatch(), c.NewResourceEffectsBatch()}
	for _, batch := range batches {
		resourceEffectsTestStageSub(t, batch, snapshot, "same-postimage")
		if err := batch.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	wg.Add(len(batches))
	results := make(chan error, len(batches))
	for _, batch := range batches {
		go func(batch *ResourceEffectsBatch) {
			defer wg.Done()
			_, err := batch.Apply()
			results <- err
		}(batch)
	}
	wg.Wait()
	close(results)
	var successes, conflicts int
	for err := range results {
		if err == nil {
			successes++
		} else if errors.Is(err, ErrResourceEffectsConflict) {
			conflicts++
		} else {
			t.Fatal(err)
		}
	}
	if successes != 1 || conflicts != 1 || resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, "race").revision != snapshot.image.revision+1 {
		t.Fatalf("same-byte concurrent prevalidated writers both committed: success=%d conflict=%d", successes, conflicts)
	}
}

func TestResourceEffectsRevisionOverflowAndCorruptionFailClosed(t *testing.T) {
	for _, fixture := range []string{"overflow", "no-rollback-headroom", "bad-revision", "nested-revision", "nested-resource"} {
		t.Run(fixture, func(t *testing.T) {
			c := newResourceEffectsTestCache(t)
			b := c.NewResourceEffectsBatch()
			resourceEffectsTestStageSub(t, b, resourceEffectsTestCaptureSub(t, c, "first"), "candidate-first")
			const key = "second"
			originalSecond := resourceEffectsTestCaptureSub(t, c, key)
			if err := c.DB.Update(func(tx *bbolt.Tx) error {
				if fixture == "nested-resource" {
					bucket, err := tx.CreateBucketIfNotExists(bucketSubscriptionInfo)
					if err != nil {
						return err
					}
					_, err = bucket.CreateBucket([]byte(key))
					return err
				}
				revisionRoot, err := tx.CreateBucketIfNotExists(bucketResourceEffectsRevision)
				if err != nil {
					return err
				}
				revisions, err := revisionRoot.CreateBucketIfNotExists(bucketSubscriptionInfo)
				if err != nil {
					return err
				}
				if fixture == "nested-revision" {
					_, err = revisions.CreateBucket([]byte(key))
					return err
				}
				if fixture == "bad-revision" {
					return revisions.Put([]byte(key), []byte("malformed"))
				}
				var encoded [8]byte
				revision := uint64(math.MaxUint64)
				if fixture == "no-rollback-headroom" {
					revision--
				}
				binary.BigEndian.PutUint64(encoded[:], revision)
				return revisions.Put([]byte(key), encoded[:])
			}); err != nil {
				t.Fatal(err)
			}
			snapshot, captureErr := func() (ResourceEffectSnapshot, error) {
				_, snapshot, err := c.CaptureSubscriptionInfo(key)
				return snapshot, err
			}()
			if fixture != "overflow" && fixture != "no-rollback-headroom" {
				if captureErr == nil {
					t.Fatal("capture silently accepted malformed/nested existing entry")
				}
				resourceEffectsTestStageSub(t, b, originalSecond, "candidate-second")
				if restore, err := b.Apply(); restore != nil || err == nil {
					t.Fatalf("changed DB schema did not fail closed: restore=%v error=%v", restore, err)
				}
				if first := resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, "first"); first.exists || first.revision != 0 {
					t.Fatal("malformed revision/resource partially committed another value")
				}
				return
			}
			if captureErr != nil || snapshot.image.revision < math.MaxUint64-1 {
				t.Fatalf("capture max revision: snapshot=%+v error=%v", snapshot.image, captureErr)
			}
			resourceEffectsTestStageSub(t, b, snapshot, "candidate-second")
			if restore, err := b.Apply(); restore != nil || !errors.Is(err, ErrResourceEffectsRevisionOverflow) {
				t.Fatalf("revision overflow did not fail closed: restore=%v error=%v", restore, err)
			}
			first := resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, "first")
			second := resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, key)
			if first.exists || first.revision != 0 || second.exists || second.revision != snapshot.image.revision {
				t.Fatal("overflow partially committed value or wrapped revisions")
			}
		})
	}
}

func TestResourceEffectsSnapshotBindingAndLegacyRevisionZero(t *testing.T) {
	c := newResourceEffectsTestCache(t)
	other := newResourceEffectsTestCache(t)
	resourceEffectsTestLegacyWrite(t, c, resourceEffectSubscriptionInfo, "same-key", []byte("legacy-user-value"))
	snapshot := resourceEffectsTestCaptureSub(t, c, "same-key")
	if snapshot.image.revision != 0 || string(snapshot.image.value) != "legacy-user-value" {
		t.Fatal("existing raw entries required migration or were changed during capture")
	}
	if err := other.NewResourceEffectsBatch().StageSubscriptionInfo(snapshot, "wrong-db"); !errors.Is(err, ErrResourceEffectsInvalidSnapshot) {
		t.Fatalf("snapshot from another actual DB accepted: %v", err)
	}
	if err := c.NewResourceEffectsBatch().StageETagWithHash(snapshot, EtagWithHash{}); !errors.Is(err, ErrResourceEffectsInvalidSnapshot) {
		t.Fatalf("subscription snapshot accepted for ETag bucket: %v", err)
	}
	if err := c.NewResourceEffectsBatch().StageSubscriptionInfo(ResourceEffectSnapshot{}, "invalid"); !errors.Is(err, ErrResourceEffectsInvalidSnapshot) {
		t.Fatalf("uncaptured zero snapshot accepted: %v", err)
	}
	resourceEffectsTestWrite(t, c, resourceEffectETag, "same-key", []byte("independent-etag-bytes"))
	resourceEffectsTestWrite(t, c, resourceEffectSubscriptionInfo, "same-key", []byte("independent-subscription-bytes"))
	resourceEffectsTestWrite(t, c, resourceEffectSubscriptionInfo, "same-key", []byte("new-subscription-bytes"))
	if resourceEffectsTestImage(t, c, resourceEffectETag, "same-key").revision != 1 || resourceEffectsTestImage(t, c, resourceEffectSubscriptionInfo, "same-key").revision != 2 {
		t.Fatal("revision namespace collides across actual bucket boundaries")
	}
	if _, _, err := (&CacheFile{}).CaptureSubscriptionInfo("missing-db"); !errors.Is(err, ErrResourceEffectsUnavailable) {
		t.Fatalf("nil database capture accepted: %v", err)
	}
	if restore, err := (&CacheFile{}).NewResourceEffectsBatch().Apply(); restore != nil || !errors.Is(err, ErrResourceEffectsUnavailable) {
		t.Fatalf("nil database Apply accepted: restore=%v error=%v", restore, err)
	}
}

func TestResourceEffectsExistingMaxSizeKeysRemainCompatible(t *testing.T) {
	for _, kind := range []resourceEffectKind{resourceEffectETag, resourceEffectSubscriptionInfo} {
		t.Run(string(kind.bucket()), func(t *testing.T) {
			c := newResourceEffectsTestCache(t)
			key := strings.Repeat("k", bbolt.MaxKeySize)
			b := c.NewResourceEffectsBatch()
			if kind == resourceEffectETag {
				old := EtagWithHash{Hash: utils.MakeHash([]byte("original")), ETag: "old", Time: time.Unix(1740000000, 0)}
				c.SetETagWithHash(key, old)
				_, snapshot, err := c.CaptureETagWithHash(key)
				if err != nil || snapshot.image.revision != 1 {
					t.Fatalf("existing max-size ETag key was rejected: revision=%d error=%v", snapshot.image.revision, err)
				}
				if err := b.StageETagWithHash(snapshot, EtagWithHash{Hash: utils.MakeHash([]byte("candidate")), ETag: "new", Time: old.Time}); err != nil {
					t.Fatal(err)
				}
			} else {
				c.SetSubscriptionInfo(key, "original")
				snapshot := resourceEffectsTestCaptureSub(t, c, key)
				if snapshot.image.revision != 1 {
					t.Fatal("existing max-size subscription key was rejected")
				}
				resourceEffectsTestStageSub(t, b, snapshot, "candidate")
			}
			before := resourceEffectsTestImage(t, c, kind, key)
			restore := resourceEffectsTestApply(t, b)
			if err := restore.Rollback(); err != nil {
				t.Fatal(err)
			}
			after := resourceEffectsTestImage(t, c, kind, key)
			if !bytes.Equal(after.value, before.value) || after.revision != before.revision+2 {
				t.Fatal("max-size raw key encoding or rollback/revision was changed")
			}
			t.Logf("actual Set/Capture/Apply/Rollback accepted %d-byte original key", len(key))
		})
	}
}

package resource

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func publicationFixture(t *testing.T, name, content string, mode os.FileMode) (string, PublicationTarget) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	publicationWrite(t, path, []byte(content), mode)
	target, data, err := ReadPublicationTarget(path)
	if err != nil || string(data) != content {
		t.Fatalf("capture: data=%q err=%v", data, err)
	}
	return path, target
}

func publicationWrite(t *testing.T, path string, data []byte, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, data, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func publicationBytes(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != want {
		t.Fatalf("%s: data=%q want=%q err=%v", path, data, want, err)
	}
}

func publicationPrepare(t *testing.T, p *Publication, target PublicationTarget, data string) {
	t.Helper()
	if err := p.Prepare(target, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func publicationClose(t *testing.T, p *Publication) {
	t.Helper()
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestPublicationPreparePrivateAndCommitPreservesMode(t *testing.T) {
	path, expected := publicationFixture(t, "credentials", "old-secret", 0o600)
	p := NewPublication()
	publicationPrepare(t, p, expected, "new-secret")
	current, _, err := ReadPublicationTarget(path)
	if err != nil || !expected.fileVersion().same(current.fileVersion()) {
		t.Fatalf("prepare changed final file: %v", err)
	}
	if err := p.Commit(); err != nil {
		t.Fatal(err)
	}
	publicationBytes(t, path, "new-secret")
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("credential mode=%v err=%v", info, err)
	}
	if err := p.Commit(); err != nil {
		t.Fatal(err)
	}
	publicationClose(t, p)
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Fatalf("private files left: %v %v", entries, err)
	}
}

func TestPublicationSameBytesPrepareDoesNotTouchSharedTimestamp(t *testing.T) {
	path, expected := publicationFixture(t, "cache", "unchanged", 0o600)
	p := NewPublication()
	publicationPrepare(t, p, expected, "unchanged")
	publicationClose(t, p)
	current, _, err := ReadPublicationTarget(path)
	if err != nil || !expected.fileVersion().same(current.fileVersion()) {
		t.Fatalf("same-byte preparation touched shared file: %v", err)
	}
}

func TestPublicationAbsentTargetAndMissingParent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing")
	target, data, err := ReadPublicationTarget(path)
	if err != nil || target.Exists() || data != nil {
		t.Fatalf("capture missing: %v %q %v", target, data, err)
	}
	p := NewPublication()
	if err := p.Prepare(target, []byte("created"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("prepare created final: %v", err)
	}
	if err := p.Commit(); err != nil {
		t.Fatal(err)
	}
	publicationBytes(t, path, "created")
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("created mode=%v", info.Mode())
	}
	publicationClose(t, p)
	missingParent := filepath.Join(t.TempDir(), "absent-directory", "cache")
	if _, _, err := ReadPublicationTarget(missingParent); err == nil {
		t.Fatal("missing parent accepted")
	}
	if _, err := os.Stat(filepath.Dir(missingParent)); !os.IsNotExist(err) {
		t.Fatalf("capture created parent: %v", err)
	}
}

func TestPublicationExpectedIsFromOriginalRead(t *testing.T) {
	path, expected := publicationFixture(t, "cache", "old", 0o644)
	publicationWrite(t, path, []byte("newer"), 0o644)
	p := NewPublication()
	if err := p.Prepare(expected, []byte("candidate"), 0o644); !errors.Is(err, ErrPublicationTargetChanged) {
		t.Fatalf("stale prepare: %v", err)
	}
	if err := p.Commit(); !errors.Is(err, ErrPublicationFailed) {
		t.Fatalf("failed plan reused: %v", err)
	}
	publicationClose(t, p)
	publicationBytes(t, path, "newer")
}

func TestPublicationRejectsEveryVersionChange(t *testing.T) {
	for _, change := range []string{"inode", "mode", "mtime", "hash", "delete", "symlink", "directory"} {
		t.Run(change, func(t *testing.T) {
			path, expected := publicationFixture(t, "cache", "old", 0o644)
			p := NewPublication()
			publicationPrepare(t, p, expected, "candidate")
			switch change {
			case "inode":
				replacement := filepath.Join(filepath.Dir(path), "replacement")
				publicationWrite(t, replacement, []byte("old"), 0o644)
				if err := os.Chtimes(replacement, expected.ModTime(), expected.ModTime()); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(replacement, path); err != nil {
					t.Fatal(err)
				}
			case "mode":
				if err := os.Chmod(path, 0o600); err != nil {
					t.Fatal(err)
				}
			case "mtime":
				later := expected.ModTime().Add(time.Second)
				if err := os.Chtimes(path, later, later); err != nil {
					t.Fatal(err)
				}
			case "hash":
				publicationWrite(t, path, []byte("new"), 0o644)
				if err := os.Chtimes(path, expected.ModTime(), expected.ModTime()); err != nil {
					t.Fatal(err)
				}
			case "delete", "symlink", "directory":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if change == "symlink" {
					if err := os.Symlink("destination", path); err != nil {
						t.Fatal(err)
					}
				} else if change == "directory" {
					if err := os.Mkdir(path, 0o755); err != nil {
						t.Fatal(err)
					}
				}
			}
			before, err := os.Lstat(path)
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if err := p.Commit(); !errors.Is(err, ErrPublicationTargetChanged) {
				t.Fatalf("change accepted: %v", err)
			}
			after, err := os.Lstat(path)
			if before == nil {
				if !os.IsNotExist(err) {
					t.Fatalf("deleted final restored: %v", err)
				}
			} else if err != nil || !os.SameFile(before, after) || before.Mode() != after.Mode() || !before.ModTime().Equal(after.ModTime()) {
				t.Fatalf("conflict changed current file: %v", err)
			}
			publicationClose(t, p)
		})
	}
}

func TestPublicationAbsentBecomesPresentIsStale(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache")
	expected, _, err := ReadPublicationTarget(path)
	if err != nil {
		t.Fatal(err)
	}
	p := NewPublication()
	publicationPrepare(t, p, expected, "candidate")
	publicationWrite(t, path, []byte("newer"), 0o600)
	if err := p.Commit(); !errors.Is(err, ErrPublicationTargetChanged) {
		t.Fatalf("creation accepted: %v", err)
	}
	publicationClose(t, p)
	publicationBytes(t, path, "newer")
}

func TestPublicationAllTargetsPreflightBeforeAnyVisibleWrite(t *testing.T) {
	a, expectedA := publicationFixture(t, "a", "old-a", 0o644)
	b, expectedB := publicationFixture(t, "b", "old-b", 0o644)
	p := NewPublication()
	publicationPrepare(t, p, expectedA, "new-a")
	if err := p.Observe(expectedB); err != nil {
		t.Fatal(err)
	}
	publicationWrite(t, b, []byte("newer-b"), 0o644)
	called := false
	err := p.CommitWithHooks(PublicationHooks{Validate: func() error { called = true; return nil }, Finalize: func() { called = true }})
	if !errors.Is(err, ErrPublicationTargetChanged) || called {
		t.Fatalf("preflight error=%v called=%v", err, called)
	}
	publicationBytes(t, a, "old-a")
	publicationBytes(t, b, "newer-b")
	current, _, err := ReadPublicationTarget(a)
	if err != nil || !expectedA.fileVersion().same(current.fileVersion()) {
		t.Fatalf("first target touched: %v", err)
	}
	publicationClose(t, p)
}

func TestPublicationRejectsNonRegularCaptureAndAliases(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "target")
	publicationWrite(t, path, []byte("data"), 0o644)
	link := filepath.Join(dir, "link")
	if err := os.Symlink("target", link); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ReadPublicationTarget(link); err == nil {
		t.Fatal("target symlink accepted")
	}
	invalid, _, err := ReadPublicationTarget(link)
	if err == nil {
		t.Fatal("invalid capture unexpectedly succeeded")
	}
	invalidPlan := NewPublication()
	if err := invalidPlan.Observe(invalid); err == nil {
		t.Fatal("failed capture produced an admissible target")
	}
	publicationClose(t, invalidPlan)
	if _, _, err := ReadPublicationTarget(dir); err == nil {
		t.Fatal("target directory accepted")
	}
	alias := filepath.Join(t.TempDir(), "parent-alias")
	if err := os.Symlink(dir, alias); err != nil {
		t.Fatal(err)
	}
	first, _, _ := ReadPublicationTarget(path)
	second, _, err := ReadPublicationTarget(filepath.Join(alias, "target"))
	if err != nil {
		t.Fatal(err)
	}
	p := NewPublication()
	publicationPrepare(t, p, first, "first")
	if err := p.Observe(second); err == nil {
		t.Fatal("duplicate alias accepted")
	}
	publicationClose(t, p)
	publicationBytes(t, path, "data")
}

func TestPublicationParentReplacementAndRedirect(t *testing.T) {
	for _, redirect := range []bool{false, true} {
		t.Run(fmt.Sprintf("symlink-%v", redirect), func(t *testing.T) {
			dir := t.TempDir()
			parent := filepath.Join(dir, "live")
			if err := os.Mkdir(parent, 0o755); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(parent, "cache")
			publicationWrite(t, path, []byte("old"), 0o600)
			expected, _, err := ReadPublicationTarget(path)
			if err != nil {
				t.Fatal(err)
			}
			p := NewPublication()
			publicationPrepare(t, p, expected, "candidate")
			moved := filepath.Join(dir, "moved")
			if err := os.Rename(parent, moved); err != nil {
				t.Fatal(err)
			}
			if redirect {
				other := t.TempDir()
				publicationWrite(t, filepath.Join(other, "cache"), []byte("newer"), 0o644)
				if err := os.Symlink(other, parent); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.Mkdir(parent, 0o755); err != nil {
					t.Fatal(err)
				}
				publicationWrite(t, path, []byte("newer"), 0o644)
			}
			if err := p.Commit(); !errors.Is(err, ErrPublicationTargetChanged) {
				t.Fatalf("parent replacement accepted: %v", err)
			}
			publicationClose(t, p)
			publicationBytes(t, path, "newer")
			publicationBytes(t, filepath.Join(moved, "cache"), "old")
			entries, _ := os.ReadDir(moved)
			if len(entries) != 1 {
				t.Fatalf("anchored cleanup leaked stages: %v", entries)
			}
		})
	}
}

func TestPublicationHooksAndPartialWriteRollback(t *testing.T) {
	a, expectedA := publicationFixture(t, "a", "old-a", 0o600)
	b, expectedB := publicationFixture(t, "b", "old-b", 0o644)
	p := NewPublication()
	publicationPrepare(t, p, expectedA, "new-a")
	publicationPrepare(t, p, expectedB, "new-b")
	var order []string
	failure := errors.New("effects failure")
	err := p.CommitWithHooks(PublicationHooks{
		Validate: func() error { order = append(order, "validate"); publicationBytes(t, a, "old-a"); return nil },
		BeforeVisible: func() (func(), error) {
			order = append(order, "begin")
			return func() { order = append(order, "end"); publicationBytes(t, a, "old-a") }, nil
		},
		ApplyEffects: func() error {
			order = append(order, "effects")
			publicationBytes(t, a, "new-a")
			publicationBytes(t, b, "new-b")
			return failure
		},
		Finalize: func() { order = append(order, "finalize") },
	})
	if !errors.Is(err, failure) || !reflect.DeepEqual(order, []string{"validate", "begin", "effects", "end"}) {
		t.Fatalf("err=%v order=%v", err, order)
	}
	publicationBytes(t, a, "old-a")
	publicationBytes(t, b, "old-b")
	info, _ := os.Stat(a)
	if info.Mode().Perm() != 0o600 || !info.ModTime().Equal(expectedA.ModTime()) {
		t.Fatalf("restore metadata=%v time=%v", info.Mode(), info.ModTime())
	}
	if err := p.Commit(); !errors.Is(err, ErrPublicationFailed) {
		t.Fatalf("partial failed commit reused: %v", err)
	}
	publicationClose(t, p)
}

func TestPublicationLaterStageFailureRollsBackEarlierWrite(t *testing.T) {
	for _, existed := range []bool{false, true} {
		t.Run(fmt.Sprintf("existed-%v", existed), func(t *testing.T) {
			a := filepath.Join(t.TempDir(), "a")
			if existed {
				publicationWrite(t, a, []byte("old-a"), 0o600)
			}
			expectedA, _, err := ReadPublicationTarget(a)
			if err != nil {
				t.Fatal(err)
			}
			b, expectedB := publicationFixture(t, "b", "old-b", 0o644)
			p := NewPublication()
			publicationPrepare(t, p, expectedA, "new-a")
			publicationPrepare(t, p, expectedB, "new-b")
			err = p.CommitWithHooks(PublicationHooks{BeforeVisible: func() (func(), error) { return nil, p.entries[1].root.Remove(p.entries[1].next.name) }})
			if !errors.Is(err, ErrPublicationTargetChanged) {
				t.Fatalf("missing later stage accepted: %v", err)
			}
			if existed {
				publicationBytes(t, a, "old-a")
			} else if _, err := os.Stat(a); !os.IsNotExist(err) {
				t.Fatalf("own created image not removed: %v", err)
			}
			publicationBytes(t, b, "old-b")
			publicationClose(t, p)
		})
	}
}

func TestPublicationRollbackPreservesNewerWriterAndRecovery(t *testing.T) {
	for _, replaceInode := range []bool{false, true} {
		t.Run(fmt.Sprintf("replace-%v", replaceInode), func(t *testing.T) {
			path, expected := publicationFixture(t, "cache", "old", 0o600)
			p := NewPublication()
			publicationPrepare(t, p, expected, "candidate")
			recoveryPath := p.entries[0].recoveryPath()
			failure := errors.New("later control-plane effect failed")
			err := p.CommitWithHooks(PublicationHooks{ApplyEffects: func() error {
				if replaceInode {
					replacement := filepath.Join(filepath.Dir(path), "replacement")
					publicationWrite(t, replacement, []byte("newer"), 0o600)
					if err := os.Rename(replacement, path); err != nil {
						t.Fatal(err)
					}
				} else {
					publicationWrite(t, path, []byte("newer"), 0o600)
				}
				return failure
			}})
			if !errors.Is(err, failure) || !errors.Is(err, ErrPublicationTargetChanged) || !strings.Contains(err.Error(), recoveryPath) {
				t.Fatalf("rollback error=%v", err)
			}
			publicationBytes(t, path, "newer")
			publicationBytes(t, recoveryPath, "old")
			if err := p.Close(); err == nil || !strings.Contains(err.Error(), recoveryPath) {
				t.Fatalf("lost recovery close error=%v", err)
			}
			publicationBytes(t, recoveryPath, "old")
			if err := p.Close(); err == nil {
				t.Fatal("idempotent Close lost retained recovery error")
			}
		})
	}
}

func TestPublicationPrivateStageTamperNeverPublishesOrDeletesImpostor(t *testing.T) {
	for _, how := range []string{"replace", "symlink", "bytes"} {
		t.Run(how, func(t *testing.T) {
			path, expected := publicationFixture(t, "cache", "old", 0o644)
			p := NewPublication()
			publicationPrepare(t, p, expected, "candidate")
			stage := filepath.Join(expected.parent, p.entries[0].next.name)
			if how != "bytes" {
				if err := os.Remove(stage); err != nil {
					t.Fatal(err)
				}
			}
			if how == "symlink" {
				if err := os.Symlink("cache", stage); err != nil {
					t.Fatal(err)
				}
			} else {
				publicationWrite(t, stage, []byte("impostor"), 0o644)
			}
			if err := p.Commit(); !errors.Is(err, ErrPublicationTargetChanged) {
				t.Fatalf("tampered stage accepted: %v", err)
			}
			publicationBytes(t, path, "old")
			if err := p.Close(); !errors.Is(err, ErrPublicationTargetChanged) {
				t.Fatalf("tampered stage cleanup=%v", err)
			}
			if _, err := os.Lstat(stage); err != nil {
				t.Fatalf("impostor removed: %v", err)
			}
		})
	}
}

func TestPublicationTamperedRecoveryIsRetained(t *testing.T) {
	path, expected := publicationFixture(t, "cache", "old", 0o600)
	p := NewPublication()
	publicationPrepare(t, p, expected, "candidate")
	recoveryPath := p.entries[0].recoveryPath()
	failure := errors.New("effects failure")
	err := p.CommitWithHooks(PublicationHooks{ApplyEffects: func() error { publicationWrite(t, recoveryPath, []byte("tampered"), 0o600); return failure }})
	if !errors.Is(err, failure) || !strings.Contains(err.Error(), recoveryPath) {
		t.Fatalf("recovery error=%v", err)
	}
	publicationBytes(t, path, "candidate")
	if err := p.Close(); err == nil || !strings.Contains(err.Error(), recoveryPath) {
		t.Fatalf("lost recovery=%v", err)
	}
	publicationBytes(t, recoveryPath, "tampered")
}

func TestPublicationRollbackAbsentTargetPreservesNewerWriter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache")
	expected, _, err := ReadPublicationTarget(path)
	if err != nil {
		t.Fatal(err)
	}
	p := NewPublication()
	publicationPrepare(t, p, expected, "candidate")
	failure := errors.New("effects failure")
	err = p.CommitWithHooks(PublicationHooks{ApplyEffects: func() error {
		publicationWrite(t, path, []byte("newer"), 0o600)
		return failure
	}})
	if !errors.Is(err, failure) || !errors.Is(err, ErrPublicationTargetChanged) {
		t.Fatalf("rollback error=%v", err)
	}
	publicationClose(t, p)
	publicationBytes(t, path, "newer")
}

func TestPublicationRollbackUsesOriginalAnchorAfterParentMoved(t *testing.T) {
	dir := t.TempDir()
	parent, moved := filepath.Join(dir, "live"), filepath.Join(dir, "moved")
	if err := os.Mkdir(parent, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(parent, "cache")
	publicationWrite(t, path, []byte("old"), 0o600)
	expected, _, err := ReadPublicationTarget(path)
	if err != nil {
		t.Fatal(err)
	}
	p := NewPublication()
	publicationPrepare(t, p, expected, "candidate")
	failure := errors.New("effects failure")
	err = p.CommitWithHooks(PublicationHooks{ApplyEffects: func() error {
		if err := os.Rename(parent, moved); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(parent, 0o755); err != nil {
			t.Fatal(err)
		}
		publicationWrite(t, path, []byte("newer"), 0o600)
		return failure
	}})
	if !errors.Is(err, failure) {
		t.Fatalf("rollback error=%v", err)
	}
	publicationClose(t, p)
	publicationBytes(t, path, "newer")
	publicationBytes(t, filepath.Join(moved, "cache"), "old")
}

func TestPublicationHooksAdmissionAndSuccess(t *testing.T) {
	for _, failAt := range []string{"validate", "begin", "none"} {
		t.Run(failAt, func(t *testing.T) {
			path, expected := publicationFixture(t, "cache", "old", 0o600)
			p := NewPublication()
			publicationPrepare(t, p, expected, "candidate")
			failure := errors.New("admission failed")
			var order []string
			err := p.CommitWithHooks(PublicationHooks{
				Validate: func() error {
					order = append(order, "validate")
					if failAt == "validate" {
						return failure
					}
					return nil
				},
				BeforeVisible: func() (func(), error) {
					order = append(order, "begin")
					end := func() { order = append(order, "end") }
					if failAt == "begin" {
						return end, failure
					}
					return end, nil
				},
				ApplyEffects: func() error { order = append(order, "effects"); publicationBytes(t, path, "candidate"); return nil },
				Finalize:     func() { order = append(order, "finalize") },
			})
			want := []string{"validate"}
			if failAt == "begin" {
				want = []string{"validate", "begin", "end"}
			}
			if failAt == "none" {
				want = []string{"validate", "begin", "effects", "finalize", "end"}
				if err != nil {
					t.Fatal(err)
				}
				publicationBytes(t, path, "candidate")
				if err := p.CommitWithHooks(PublicationHooks{Finalize: func() { t.Fatal("duplicate finalize") }}); err != nil {
					t.Fatal(err)
				}
			} else {
				if !errors.Is(err, failure) {
					t.Fatalf("admission=%v", err)
				}
				publicationBytes(t, path, "old")
			}
			if !reflect.DeepEqual(order, want) {
				t.Fatalf("order=%v want=%v", order, want)
			}
			publicationClose(t, p)
		})
	}
}

func TestPublicationConcurrentWritersAndClose(t *testing.T) {
	path, expected := publicationFixture(t, "cache", "old", 0o600)
	first, second := NewPublication(), NewPublication()
	publicationPrepare(t, first, expected, "first")
	publicationPrepare(t, second, expected, "second")
	var wg sync.WaitGroup
	errorsOut := make(chan error, 2)
	for _, p := range []*Publication{first, second} {
		wg.Add(1)
		go func(p *Publication) { defer wg.Done(); errorsOut <- p.Commit() }(p)
	}
	wg.Wait()
	close(errorsOut)
	success, stale := 0, 0
	for err := range errorsOut {
		if err == nil {
			success++
		} else if errors.Is(err, ErrPublicationTargetChanged) {
			stale++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || stale != 1 {
		t.Fatalf("success=%d stale=%d", success, stale)
	}
	publicationClose(t, first)
	publicationClose(t, second)
	data, _ := os.ReadFile(path)
	if string(data) != "first" && string(data) != "second" {
		t.Fatalf("winner overwritten: %q", data)
	}
	current, _, err := ReadPublicationTarget(path)
	if err != nil {
		t.Fatal(err)
	}
	p := NewPublication()
	publicationPrepare(t, p, current, "raced")
	commitErr, closeErr := make(chan error, 1), make(chan error, 1)
	go func() { commitErr <- p.Commit() }()
	go func() { closeErr <- p.Close() }()
	if err := <-commitErr; err != nil && !errors.Is(err, ErrPublicationClosed) {
		t.Fatal(err)
	}
	if err := <-closeErr; err != nil {
		t.Fatal(err)
	}
	if err := p.Commit(); !errors.Is(err, ErrPublicationClosed) {
		t.Fatalf("closed plan committed: %v", err)
	}
}

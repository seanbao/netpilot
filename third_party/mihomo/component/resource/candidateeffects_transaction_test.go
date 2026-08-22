package resource

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/metacubex/mihomo/common/ruleauthority"
)

func TestColdPublicationStagesDirectoriesPrivatelyAndCommitsSharedParents(t *testing.T) {
	anchor := t.TempDir()
	p := NewPublication()
	defer publicationClose(t, p)
	for _, relative := range []string{"providers/a/cache", "providers/a/rules", "providers/b/cache"} {
		path := filepath.Join(anchor, relative)
		target, data, err := ReadPublicationTargetWithParents(path)
		if err != nil || target.Exists() || data != nil {
			t.Fatalf("capture cold %s: %v", relative, err)
		}
		if err := p.Prepare(target, []byte(relative), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(anchor, "providers")); !os.IsNotExist(err) {
		t.Fatalf("private preparation created shared directory: %v", err)
	}
	before := ruleauthority.Read()
	if err := p.CommitWithHooks(PublicationHooks{BeforeVisible: func() (func(), error) { return ruleauthority.Begin(ruleauthority.Configuration), nil }}); err != nil {
		t.Fatal(err)
	}
	if ruleauthority.Current(before) {
		t.Fatal("cold visible directory/file creation retained original source")
	}
	for _, relative := range []string{"providers/a/cache", "providers/a/rules", "providers/b/cache"} {
		path := filepath.Join(anchor, relative)
		publicationBytes(t, path, relative)
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o640 {
			t.Fatalf("cold mode %s: %v %v", relative, info, err)
		}
	}
}

func TestColdPublicationConflictAndPartialFailurePreserveNewerParents(t *testing.T) {
	t.Run("request-start-parent-conflict", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "providers", "nested", "cache")
		target, _, err := ReadPublicationTargetWithParents(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("newer"), 0o600); err != nil {
			t.Fatal(err)
		}
		p := NewPublication()
		defer publicationClose(t, p)
		if err := p.Prepare(target, []byte("stale"), 0o600); !errors.Is(err, ErrPublicationTargetChanged) {
			t.Fatalf("cold CAS conflict: %v", err)
		}
		publicationBytes(t, path, "newer")
	})
	t.Run("rollback-created-directories", func(t *testing.T) {
		anchor := t.TempDir()
		path := filepath.Join(anchor, "providers", "nested", "cache")
		target, _, err := ReadPublicationTargetWithParents(path)
		if err != nil {
			t.Fatal(err)
		}
		p := NewPublication()
		defer publicationClose(t, p)
		if err := p.Prepare(target, []byte("candidate"), 0o600); err != nil {
			t.Fatal(err)
		}
		failure := errors.New("actual participant failure")
		if err := p.CommitWithHooks(PublicationHooks{ApplyEffects: func() error { return failure }}); !errors.Is(err, failure) {
			t.Fatalf("partial failure: %v", err)
		}
		if _, err := os.Stat(filepath.Join(anchor, "providers")); !os.IsNotExist(err) {
			t.Fatalf("owned cold directories not rolled back: %v", err)
		}
	})
	t.Run("newer-directory-mode-is-preserved", func(t *testing.T) {
		anchor := t.TempDir()
		path := filepath.Join(anchor, "providers", "cache")
		target, _, err := ReadPublicationTargetWithParents(path)
		if err != nil {
			t.Fatal(err)
		}
		p := NewPublication()
		defer publicationClose(t, p)
		if err := p.Prepare(target, []byte("candidate"), 0o600); err != nil {
			t.Fatal(err)
		}
		failure := errors.New("actual later failure after directory chmod")
		err = p.CommitWithHooks(PublicationHooks{ApplyEffects: func() error {
			if err := os.Chmod(filepath.Dir(path), 0o700); err != nil {
				return err
			}
			return failure
		}})
		if !errors.Is(err, failure) || !errors.Is(err, ErrPublicationTargetChanged) {
			t.Fatalf("newer parent conflict not identified: %v", err)
		}
		info, err := os.Stat(filepath.Dir(path))
		if err != nil || info.Mode().Perm() != 0o700 {
			t.Fatalf("rollback removed or changed newer directory: %v %v", info, err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("transaction's own file not rolled back: %v", err)
		}
	})
}

func TestDirectVehicleNewCacheCreationPreservesActualDefaultFileMode(t *testing.T) {
	anchor := t.TempDir()
	reference := filepath.Join(anchor, "reference")
	if err := os.WriteFile(reference, []byte("same kernel creation mode"), fileMode); err != nil {
		t.Fatal(err)
	}
	expected, err := os.Stat(reference)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(anchor, "cold", "cache")
	if err := NewHTTPVehicle("", path, "", nil, 0, 0).Write([]byte("accepted direct write")); err != nil {
		t.Fatal(err)
	}
	actual, err := os.Stat(path)
	if err != nil || actual.Mode() != expected.Mode() {
		t.Fatalf("new vehicle cache changed default creation mode: actual=%v expected=%v error=%v", actual, expected, err)
	}
}

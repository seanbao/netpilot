package resource

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/metacubex/mihomo/common/ruleauthority"
)

func TestPublicationSharedReadOnlyObservations(t *testing.T) {
	t.Run("same-version-does-not-touch-target", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "shared-cache")
		publicationWrite(t, path, []byte("accepted shared cache"), 0o600)
		first, _, err := ReadPublicationTarget(path)
		if err != nil {
			t.Fatal(err)
		}
		second, _, err := ReadPublicationTarget(path)
		if err != nil {
			t.Fatal(err)
		}
		p := NewPublication()
		defer publicationClose(t, p)
		if err := p.Observe(first); err != nil {
			t.Fatal(err)
		}
		if err := p.Observe(second); err != nil {
			t.Fatalf("independent readers of identical cache version conflict: %v", err)
		}
		token, finalized := ruleauthority.Read(), 0
		if err := p.CommitWithHooks(PublicationHooks{Finalize: func() { finalized++ }}); err != nil {
			t.Fatal(err)
		}
		after, _, err := ReadPublicationTarget(path)
		if err != nil || !first.fileVersion().same(after.fileVersion()) || finalized != 1 || !ruleauthority.Current(token) {
			t.Fatalf("read-only commit touched target/source or finalized incorrectly: %v", err)
		}
	})
	t.Run("every-parent-alias-is-still-validated", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "cache")
		publicationWrite(t, path, []byte("same bytes"), 0o600)
		alias := filepath.Join(t.TempDir(), "alias")
		if err := os.Symlink(dir, alias); err != nil {
			t.Fatal(err)
		}
		first, _, err := ReadPublicationTarget(path)
		if err != nil {
			t.Fatal(err)
		}
		second, _, err := ReadPublicationTarget(filepath.Join(alias, "cache"))
		if err != nil {
			t.Fatal(err)
		}
		p := NewPublication()
		defer publicationClose(t, p)
		if err := p.Observe(first); err != nil {
			t.Fatal(err)
		}
		if err := p.Observe(second); err != nil {
			t.Fatalf("valid independent alias observer rejected: %v", err)
		}
		redirect := t.TempDir()
		publicationWrite(t, filepath.Join(redirect, "cache"), []byte("same bytes"), 0o600)
		if err := os.Remove(alias); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(redirect, alias); err != nil {
			t.Fatal(err)
		}
		visible := false
		err = p.CommitWithHooks(PublicationHooks{BeforeVisible: func() (func(), error) { visible = true; return nil, nil }})
		if !errors.Is(err, ErrPublicationTargetChanged) || visible {
			t.Fatalf("shared read-only alias was not independently CAS checked: %v visible=%t", err, visible)
		}
		publicationBytes(t, path, "same bytes")
	})
}

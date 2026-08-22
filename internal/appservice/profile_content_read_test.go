package appservice

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

type growingProfileReader struct{ read int }

func (r *growingProfileReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = '#'
	}
	r.read += len(p)
	return len(p), nil
}

func TestProfileFileReaderBoundsGrowingStreamsAndCancellation(t *testing.T) {
	growing := &growingProfileReader{}
	if _, err := readProfileContent(t.Context(), growing); !errors.Is(err, ErrProfileContentTooLarge) || growing.read != MaxProfileContentBytes+1 {
		t.Fatal("growing source was not stopped at the shared content boundary", growing.read, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	untouched := &growingProfileReader{}
	if _, err := readProfileContent(ctx, untouched); !errors.Is(err, context.Canceled) || untouched.read != 0 {
		t.Fatal("cancelled content read consumed input", untouched.read, err)
	}
	ctx, cancel = context.WithCancel(t.Context())
	reader := profileReadFunc(func(p []byte) (int, error) {
		n := copy(p, "rules: [MATCH,DIRECT]\n")
		cancel()
		return n, io.EOF
	})
	if _, err := readProfileContent(ctx, reader); !errors.Is(err, context.Canceled) {
		t.Fatal("read completion hid caller cancellation", err)
	}
}

type profileReadFunc func([]byte) (int, error)

func (f profileReadFunc) Read(p []byte) (int, error) { return f(p) }

func TestCompileAndImportUseTheSameBoundedProfileInput(t *testing.T) {
	for _, input := range []struct {
		name, content string
		want          error
	}{
		{"oversized", "rules: [MATCH,DIRECT]\n#" + strings.Repeat("x", MaxProfileContentBytes), ErrProfileContentTooLarge},
		{"invalid UTF8", "rules: [MATCH,DIRECT]\n#\xff\n", nil},
		{"empty", " \n\t", nil},
	} {
		t.Run(input.name, func(t *testing.T) {
			svc := New()
			before, version := cloneStateFile(svc.stateStore().state), svc.stateStore().versionLocked()
			path := filepath.Join(t.TempDir(), "input.yaml")
			if err := os.WriteFile(path, []byte(input.content), 0o600); err != nil {
				t.Fatal(err)
			}
			for _, run := range []func() error{
				func() error {
					_, err := svc.ImportProfile(t.Context(), model.ImportProfileRequest{Content: input.content})
					return err
				},
				func() error {
					_, err := svc.CompileProfile(t.Context(), model.CompileProfileRequest{Content: input.content})
					return err
				},
				func() error { _, err := svc.ImportProfileFile(t.Context(), path); return err },
				func() error { _, err := svc.CompileProfileFile(t.Context(), path, "mihomo"); return err },
			} {
				err := run()
				if err == nil || input.want != nil && !errors.Is(err, input.want) {
					t.Fatal("import/compile admitted invalid or over-budget content", err)
				}
			}
			if !reflect.DeepEqual(before, svc.stateStore().state) || version != svc.stateStore().versionLocked() {
				t.Fatal("rejected content changed Core state")
			}
		})
	}
	const prefix = "rules:\n  - MATCH,DIRECT\n#"
	content := prefix + strings.Repeat("x", MaxProfileContentBytes-len(prefix))
	path := filepath.Join(t.TempDir(), "exact-limit.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := New()
	profile, err := svc.ImportProfileFile(t.Context(), path)
	if err != nil || profile.ContentSizeBytes != MaxProfileContentBytes {
		t.Fatal("valid content at the exact shared limit rejected", profile, err)
	}
	if result, err := svc.CompileProfileFile(t.Context(), path, "mihomo"); err != nil || !strings.Contains(result.ConfigYAML, "MATCH,DIRECT") {
		t.Fatal("exact-limit file did not compile", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, run := range []func() error{
		func() error { _, err := svc.SaveProfile(ctx, model.ImportProfileRequest{Content: content}); return err },
		func() error {
			_, err := svc.CompileProfile(ctx, model.CompileProfileRequest{Content: content})
			return err
		},
		func() error {
			_, err := svc.ImportProfileFile(ctx, filepath.Join(t.TempDir(), "missing.yaml"))
			return err
		},
		func() error {
			_, err := svc.CompileProfileFile(ctx, filepath.Join(t.TempDir(), "missing.yaml"), "mihomo")
			return err
		},
	} {
		if err := run(); !errors.Is(err, context.Canceled) {
			t.Fatal("cancelled operation read/parsed input", err)
		}
	}
}

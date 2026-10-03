//go:build (linux && !android) || windows

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/seanbao/netpilot/internal/desktophost"
)

func TestReadyRecordAndShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := run(ctx, []string{"--data-dir", filepath.Join(dir, "data"), "--runtime-dir", filepath.Join(dir, "run"), "--listen", "127.0.0.1:0", "--print-ready-json"}, &out)
	if err != nil {
		t.Fatal(err)
	}
	var ready desktophost.Ready
	if err := json.Unmarshal(out.Bytes(), &ready); err != nil || bytes.Count(out.Bytes(), []byte("\n")) != 1 || ready.Transport != "tcp" || ready.TokenFile == "" {
		t.Fatalf("invalid ready record: %q %v", out.String(), err)
	}
	var capability struct {
		Available *bool  `json:"tun_available"`
		Reason    string `json:"tun_reason"`
	}
	if err := json.Unmarshal(out.Bytes(), &capability); err != nil || capability.Available == nil ||
		capability.Reason == "" || *capability.Available != (capability.Reason == "ready") {
		t.Fatalf("missing or inconsistent ready capability: %s", out.Bytes())
	}
	if _, err := os.Stat(ready.TokenFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("token survives shutdown")
	}
}

func TestInvalidCommandLine(t *testing.T) {
	if err := run(t.Context(), []string{"unexpected"}, new(bytes.Buffer)); err == nil {
		t.Fatal("unexpected positional argument accepted")
	}
}

//go:build (linux && !android) || windows

// Package desktophost owns the desktop process, its ingress and per-user IPC.
// Business state, compilation and durable profile commands belong to Core.
package desktophost

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Options are process configuration. An empty mixed port requests an ephemeral port.
type Options struct {
	DataDir, RuntimeDir, Socket, Listen, TokenFile string
	MixedPort                                      int
	AdoptRoutingPolicy                             bool
	SystemProxy, TUN                               bool
}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func paths(o Options) (Options, error) {
	if o.DataDir == "" {
		o.DataDir = os.Getenv("NETPILOT_DATA_DIR")
	}
	if o.DataDir == "" {
		var err error
		o.DataDir, err = defaultDataDir()
		if err != nil {
			return o, err
		}
	}
	if o.RuntimeDir == "" {
		o.RuntimeDir = os.Getenv("NETPILOT_RUNTIME_DIR")
	}
	if o.RuntimeDir == "" {
		o.RuntimeDir = defaultRuntimeDir(o.DataDir)
	}
	for _, p := range []*string{&o.DataDir, &o.RuntimeDir} {
		v, err := filepath.Abs(*p)
		if err != nil {
			return o, err
		}
		*p = v
		if err := privateDirectory(v); err != nil {
			return o, fmt.Errorf("private desktop directory: %w", err)
		}
	}
	if o.Socket != "" && o.Listen != "" {
		return o, errors.New("select one IPC transport")
	}
	if o.Socket == "" && o.Listen == "" {
		defaultEndpoint(&o)
	}
	if o.Listen != "" && o.TokenFile == "" {
		o.TokenFile = filepath.Join(o.RuntimeDir, "session.token")
	}
	if o.Socket != "" && o.TokenFile != "" {
		return o, errors.New("token-file requires TCP")
	}
	for _, file := range []*string{&o.Socket, &o.TokenFile} {
		p := *file
		if p == "" {
			continue
		}
		if filepath.Base(p) == p && p != "." && p != ".." {
			p = filepath.Join(o.RuntimeDir, p)
		}
		if filepath.Dir(p) != o.RuntimeDir || filepath.Base(p) == ".desktop.lock" || filepath.Clean(p) != p {
			return o, errors.New("IPC files must be distinct direct children of runtime-dir")
		}
		*file = p
	}
	if o.MixedPort < 0 || o.MixedPort > 65535 {
		return o, errors.New("invalid mixed port")
	}
	return o, nil
}

// Write the entire recovery record before making it visible or changing the OS.
func atomicPrivateWrite(path string, data []byte) error {
	dir := filepath.Dir(path)
	f, err := privateTemp(dir)
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	if err = replaceFile(f.Name(), path); err != nil {
		return err
	}
	return syncDirectory(dir)
}

func lockDirectory(dir string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(dir, ".desktop.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = lockFile(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("desktop directory already in use: %w", err)
	}
	return f, nil
}

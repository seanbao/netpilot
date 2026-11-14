//go:build (linux && !android) || windows

// Package desktophost owns the desktop process, its ingress and per-user IPC.
// Business state, compilation and durable profile commands belong to Core.
package desktophost

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Options are process configuration. An empty mixed port requests an ephemeral port.
type Options struct {
	DataDir, RuntimeDir, Socket, Listen, TokenFile string
	GUIExecutable                                  string
	MixedPort                                      int
	AdoptRoutingPolicy                             bool
	SystemProxy, TUN, ResumeSession                bool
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
		base := filepath.Base(p)
		reserved := base == ".desktop.lock"
		if runtime.GOOS == "windows" {
			reserved = strings.EqualFold(base, ".desktop.lock") || strings.Contains(base, ":") || strings.TrimRight(base, ". ") != base
		}
		if filepath.Dir(p) != o.RuntimeDir || !filepath.IsLocal(base) || reserved || filepath.Clean(p) != p {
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
	_, err := publishPrivateFile(path, data)
	return err
}

func publishPrivateFile(path string, data []byte) (os.FileInfo, error) {
	dir, err := openPrivateDir(filepath.Dir(path), false)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	return dir.publish(filepath.Base(path), data)
}

func (dir *privateDir) publish(name string, data []byte) (os.FileInfo, error) {
	f, err := dir.temp()
	if err != nil {
		return nil, err
	}
	tmp := filepath.Base(f.Name())
	defer dir.remove(tmp)
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	info, statErr := f.Stat()
	err = errors.Join(err, statErr, f.Close())
	if err != nil {
		return nil, err
	}
	if err = dir.replace(tmp, name); err != nil {
		return nil, err
	}
	return info, dir.sync()
}

func syncDirectory(path string) error {
	dir, err := openPrivateDir(path, false)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.sync()
}

func removePrivateRecord(path string) error {
	dir, err := openPrivateDir(filepath.Dir(path), false)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := dir.remove(filepath.Base(path)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return dir.sync()
}

func lockDirectory(dir string) (*os.File, error) {
	f, err := openPrivateFile(filepath.Join(dir, ".desktop.lock"), true)
	if err != nil {
		return nil, err
	}
	if err = lockFile(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("desktop directory already in use: %w", err)
	}
	return f, nil
}

func openPrivateFile(path string, createLock bool) (*os.File, error) {
	dir, err := openPrivateDir(filepath.Dir(path), false)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	return dir.openPrivate(filepath.Base(path), createLock)
}

func readPrivateFile(path string, limit int64) ([]byte, error) {
	f, err := openPrivateFile(path, false)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readLimited(f, limit)
}

func readLimited(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if int64(len(data)) > limit {
		return nil, errors.New("desktop file exceeds its size limit")
	}
	return data, err
}

// Drop only the directory entry this session identified, while its runtime
// directory lock is still held. A replacement belongs to a different owner.
func removeSameFile(path string, owned os.FileInfo) error {
	dir, err := openPrivateDir(filepath.Dir(path), false)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.removeSame(filepath.Base(path), owned)
}

func (dir *privateDir) removeSame(name string, owned os.FileInfo) error {
	current, err := dir.lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !os.SameFile(owned, current) {
		return errors.New("desktop IPC file was replaced")
	}
	return dir.remove(name)
}

//go:build (linux && !android) || windows

package desktophost

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// The supervising GUI supplies its own executable at startup. A standalone
// daemon uses its packaged sibling. IPC clients can only toggle the entry.
func (h *Coordinator) launchAtLogin(enabled *bool) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	path := h.engine.options.GUIExecutable
	if path == "" {
		daemon, err := os.Executable()
		if err != nil {
			return false, err
		}
		name := "netpilot"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		path = filepath.Join(filepath.Dir(daemon), name)
	}
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || filepath.Dir(path) == path ||
		!utf8.ValidString(path) || strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return false, errors.New("invalid desktop executable path")
	}
	if enabled != nil && *enabled {
		info, err := os.Lstat(path)
		if err != nil {
			return false, err
		}
		if !info.Mode().IsRegular() || (runtime.GOOS == "linux" && info.Mode().Perm()&0111 == 0) {
			return false, errors.New("expected a regular desktop executable")
		}
		if runtime.GOOS == "linux" {
			resolved, err := filepath.EvalSymlinks(path)
			if err != nil || resolved != path {
				return false, errors.New("expected a desktop executable without symlink components")
			}
		}
	}
	return platformLaunchAtLogin(path, enabled)
}

func windowsLoginCommand(path string) (string, error) {
	// HKCU Run passes REG_SZ to CreateProcess as a command line. A Windows
	// executable name cannot contain quotes or end in a backslash.
	if !strings.HasSuffix(strings.ToLower(path), ".exe") || strings.ContainsAny(path, `"<>|*?`) ||
		strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return "", errors.New("invalid Windows login executable")
	}
	command := `"` + path + `"`
	if len(utf16.Encode([]rune(command))) > 260 {
		return "", errors.New("login command exceeds the Windows Run limit")
	}
	return command, nil
}

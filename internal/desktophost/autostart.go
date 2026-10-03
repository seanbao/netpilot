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
	// The reserved OS entry survives moving the GUI. Reading or removing it
	// must also work from an installation that cannot itself be registered.
	if enabled == nil || !*enabled {
		return platformLaunchAtLogin("", enabled)
	}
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
	if err := checkLoginExecutable(path); err != nil {
		return false, err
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

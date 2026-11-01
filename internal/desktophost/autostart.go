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
	// The reserved entry can always be removed after moving the GUI.
	// Windows readback also checks which portable installation it launches.
	if (enabled != nil && !*enabled) || (enabled == nil && runtime.GOOS != "windows") {
		return platformLaunchAtLogin("", enabled)
	}
	path, err := h.guiExecutable()
	if err != nil {
		if enabled == nil {
			return false, nil
		}
		return false, err
	}
	if enabled != nil {
		if err := checkLoginExecutable(path); err != nil {
			return false, err
		}
	}
	return platformLaunchAtLogin(path, enabled)
}

func (h *Coordinator) guiExecutable() (string, error) {
	path := h.engine.options.GUIExecutable
	if path == "" {
		daemon, err := os.Executable()
		if err != nil {
			return "", err
		}
		name := "netpilot"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		path = filepath.Join(filepath.Dir(daemon), name)
	}
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || filepath.Dir(path) == path ||
		!utf8.ValidString(path) || strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return "", errors.New("invalid desktop executable path")
	}
	return path, nil
}

func matchesWindowsLoginCommand(value, quotedExecutable string) bool {
	return strings.EqualFold(strings.TrimSuffix(value, " --minimized"), quotedExecutable) &&
		len(utf16.Encode([]rune(value))) <= 260
}

func quotedWindowsExecutable(path string) (string, error) {
	// HKCU Run passes REG_SZ to CreateProcess as a command line. A Windows
	// executable name cannot contain quotes or end in a backslash.
	if !strings.HasSuffix(strings.ToLower(path), ".exe") || strings.ContainsAny(path, `"<>|*?`) ||
		strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return "", errors.New("invalid Windows login executable")
	}
	return `"` + path + `"`, nil
}

func windowsLoginCommand(path string) (string, error) {
	command, err := quotedWindowsExecutable(path)
	if err != nil {
		return "", err
	}
	if len(utf16.Encode([]rune(command))) > 260 {
		return "", errors.New("login command exceeds the Windows Run limit")
	}
	return command, nil
}

//go:build (linux && !android) || windows

package desktophost

import (
	"strings"
	"testing"
)

func TestWindowsLoginCommand(t *testing.T) {
	for _, path := range []string{`C:\NetPilot\netpilot.exe`, `C:\Program Files (x86)\网络 & Tools\NetPilot.exe`, `\\server\share name\netpilot.exe`} {
		if got, err := windowsLoginCommand(path); err != nil || got != `"`+path+`"` {
			t.Errorf("command for %q = %q, %v", path, got, err)
		}
	}
	for _, path := range []string{`C:\broken"path\netpilot.exe`, "C:\\bad\nentry.exe", `C:\dir\`, `C:\` + strings.Repeat("😀", 130) + ".exe"} {
		if _, err := windowsLoginCommand(path); err == nil {
			t.Errorf("invalid Run command accepted: %q", path)
		}
	}
}

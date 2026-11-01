//go:build linux && !android

package desktophost

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestXDGLaunchAtLogin(t *testing.T) {
	base := privateTestDir(t)
	t.Setenv("HOME", base)
	t.Setenv("XDG_CONFIG_HOME", "")
	config := filepath.Join(base, ".config")
	dir := filepath.Join(config, "autostart")
	entry := filepath.Join(dir, loginEntryName)
	executable := filepath.Join(base, "Net Pilot $x`\"\\%f")
	if err := os.WriteFile(executable, nil, 0700); err != nil {
		t.Fatal(err)
	}
	h := Coordinator{engine: engine{options: Options{GUIExecutable: executable}}}
	check := func(value *bool, want bool) {
		t.Helper()
		got, err := h.launchAtLogin(value)
		if err != nil || got != want {
			t.Fatalf("launch at login = %t, %v; want %t", got, err, want)
		}
	}
	on, off := true, false
	check(nil, false)
	check(&off, false)
	if _, err := os.Stat(config); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("reading or disabling created the config directory", err)
	}
	check(&on, true)
	check(nil, true)
	data, err := os.ReadFile(entry)
	want := "Exec=/usr/bin/env -- \"" + base + "/Net Pilot \\\\$x\\\\`\\\\\"\\\\\\\\%%f\"\n"
	if err != nil || !strings.Contains(string(data), want) || !strings.Contains(string(data), "X-GNOME-Autostart-enabled=true\n") {
		t.Fatalf("incorrect desktop entry: %q, %v", data, err)
	}
	// Existing XDG directories and files are often world-readable.
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(entry, 0644); err != nil {
		t.Fatal(err)
	}
	check(nil, true)
	if err := os.WriteFile(entry, append(data, []byte("Hidden=true\n")...), 0644); err != nil {
		t.Fatal(err)
	}
	check(nil, false)
	check(&on, true)
	check(&off, false)
	check(&off, false)
	if _, err := os.Lstat(entry); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("disabled entry still exists", err)
	}
	st, err := os.Stat(dir)
	if err != nil || st.Mode().Perm() != 0755 {
		t.Fatal("autostart directory permissions changed", err)
	}
}

func TestXDGLaunchAtLoginRejectsUnsafePaths(t *testing.T) {
	base := privateTestDir(t)
	exe := filepath.Join(base, "netpilot")
	if err := os.WriteFile(exe, nil, 0700); err != nil {
		t.Fatal(err)
	}
	h := Coordinator{engine: engine{options: Options{GUIExecutable: exe}}}
	on, off := true, false
	for _, scenario := range []string{"relative", "traversal", "ancestor-link", "directory-link", "writable-directory", "entry-link", "dangling-link"} {
		t.Run(scenario, func(t *testing.T) {
			root := privateTestDir(t)
			config := filepath.Join(root, "config")
			dir := filepath.Join(config, "autostart")
			entry := filepath.Join(dir, loginEntryName)
			sentinel := filepath.Join(root, "outside")
			if err := os.WriteFile(sentinel, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			var err error
			switch scenario {
			case "relative":
				config = "relative"
			case "traversal":
				config = root + "/other/../config"
			case "ancestor-link":
				err = os.Symlink(base, config)
				config = filepath.Join(config, "child")
			case "directory-link":
				if err = os.Mkdir(config, 0700); err == nil {
					err = os.Symlink(base, dir)
				}
			default:
				if err = os.MkdirAll(dir, 0700); err == nil {
					switch scenario {
					case "writable-directory":
						err = os.Chmod(dir, 0777)
					case "entry-link":
						err = os.Symlink(sentinel, entry)
					case "dangling-link":
						err = os.Symlink(sentinel+".absent", entry)
					}
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv("XDG_CONFIG_HOME", config)
			for _, value := range []*bool{nil, &on, &off} {
				if _, err := h.launchAtLogin(value); err == nil {
					t.Fatal("unsafe path was accepted")
				}
			}
			if data, err := os.ReadFile(sentinel); err != nil || string(data) != "original" {
				t.Fatal("outside file changed", err)
			}
		})
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "unused"))
	link := exe + "-link"
	if err := os.Symlink(exe, link); err != nil {
		t.Fatal(err)
	}
	linkedDir := filepath.Join(base, "linked-directory")
	if err := os.Symlink(base, linkedDir); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"netpilot", exe + "\nExec=other", base + "/../netpilot", exe + "=bad", link, filepath.Join(linkedDir, "netpilot"), base} {
		h.engine.options.GUIExecutable = path
		if _, err := h.launchAtLogin(&on); err == nil {
			t.Fatalf("invalid executable accepted: %q", path)
		}
	}
}

func TestXDGLoginExecutablePermissions(t *testing.T) {
	config := privateTestDir(t)
	t.Setenv("XDG_CONFIG_HOME", config)
	on := true
	for _, tc := range []struct {
		name               string
		ancestorMode, mode os.FileMode
	}{
		{"shared ancestor", 0777, 0755},
		{"group-writable executable", 0755, 0775},
		{"world-writable executable", 0755, 0757},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bundle := t.TempDir()
			dir := filepath.Join(bundle, "app")
			if err := os.Mkdir(dir, 0755); err != nil {
				t.Fatal(err)
			}
			exe := filepath.Join(dir, "netpilot")
			if err := os.WriteFile(exe, nil, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(bundle, tc.ancestorMode); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(exe, tc.mode); err != nil {
				t.Fatal(err)
			}
			h := Coordinator{engine: engine{options: Options{GUIExecutable: exe}}}
			if _, err := h.launchAtLogin(&on); err == nil {
				t.Fatal("registered a replaceable executable")
			}
			if _, err := os.Lstat(filepath.Join(config, "autostart", loginEntryName)); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("unexpected startup entry", err)
			}
		})
	}
}

func TestXDGLoginCanDisablePreviousInstallation(t *testing.T) {
	base := privateTestDir(t)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "config"))
	exe := filepath.Join(base, "old-netpilot")
	if err := os.WriteFile(exe, nil, 0700); err != nil {
		t.Fatal(err)
	}
	h := Coordinator{engine: engine{options: Options{GUIExecutable: exe}}}
	on, off := true, false
	if active, err := h.launchAtLogin(&on); err != nil || !active {
		t.Fatalf("enable = %v, %v", active, err)
	}
	h.engine.options.GUIExecutable = filepath.Join(base, "new-netpilot")
	if active, err := h.launchAtLogin(nil); err != nil || !active {
		t.Fatalf("previous installation must be visible: %v, %v", active, err)
	}
	h.engine.options.GUIExecutable = filepath.Join(base, "new=location", "netpilot")
	if active, err := h.launchAtLogin(&off); err != nil || active {
		t.Fatalf("disable = %v, %v", active, err)
	}
	if _, err := os.Lstat(filepath.Join(base, "config", "autostart", loginEntryName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("previous login entry survived removal", err)
	}
}

func TestXDGLoginPreservesMinimizedEntry(t *testing.T) {
	base := privateTestDir(t)
	t.Setenv("XDG_CONFIG_HOME", base)
	exe := filepath.Join(base, "netpilot")
	if err := os.WriteFile(exe, nil, 0700); err != nil {
		t.Fatal(err)
	}
	on := true
	if _, err := platformLaunchAtLogin(exe, &on); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(base, "autostart", loginEntryName)
	custom := "[Desktop Entry]\nType=Application\nExec=" + exe + " --minimized\n"
	if err := os.WriteFile(entry, []byte(custom), 0600); err != nil {
		t.Fatal(err)
	}
	if active, err := platformLaunchAtLogin(exe, &on); err != nil || !active {
		t.Fatalf("re-enable minimized login = %v, %v", active, err)
	}
	if data, err := os.ReadFile(entry); err != nil || string(data) != custom {
		t.Fatalf("minimized login entry changed: %q, %v", data, err)
	}
}

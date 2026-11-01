//go:build linux && !android

package desktophost

import (
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func fakeDesktopTool(t *testing.T, dir, name, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nset -eu\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
}

func TestLinuxProfilePickerArguments(t *testing.T) {
	for _, tool := range []string{"zenity", "kdialog"} {
		t.Run(tool, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("PATH", dir)
			t.Setenv("DISPLAY", ":fixture")
			args := `[ "$#" = 4 ] && [ "$1" = --file-selection ] && [ "$2" = --title=NetPilot ] &&
  [ "$3" = '--file-filter=YAML (*.yaml *.yml) | *.yaml *.yml' ] && [ "$4" = '--file-filter=All files | *' ]`
			if tool == "kdialog" {
				args = `[ "$#" = 5 ] && [ "$1" = --getopenfilename ] && [ -z "$2" ] &&
  [ "$3" = '*.yaml *.yml|YAML profiles
*|All files' ] && [ "$4" = --title ] && [ "$5" = NetPilot ]`
			}
			fakeDesktopTool(t, dir, tool, args+" || exit 2\nprintf '/tmp/example profile.yml\\n'")
			if path, err := pickFile(t.Context()); !pickerAvailable() || err != nil || path != "/tmp/example profile.yml" {
				t.Fatal(path, err)
			}
		})
	}
}

func TestGNOMEGSettingsScalarRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("GSETTINGS_BACKEND", "keyfile")
	settings := filepath.Join(dir, "glib-2.0", "settings")
	if err := os.MkdirAll(settings, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(settings, "keyfile"), []byte("[system/proxy]\nmode='manual'\n[system/proxy/http]\nhost=''\nport=7890\nenabled=false\n"), 0600); err != nil {
		t.Fatal(err)
	}
	fakeDesktopTool(t, dir, "gsettings", `case "$1" in
get) printf '%s\n' "$FIXTURE_VALUE" ;;
set) [ "$#" = 4 ] && [ "$4" = "$FIXTURE_VALUE" ] ;;
reset) [ "$#" = 3 ] ;;
*) exit 1 ;;
esac`)
	backend := nativeProxy{}
	for _, tc := range []struct{ key, literal string }{
		{"org.gnome.system.proxy mode", "'manual'"},
		{"org.gnome.system.proxy.http host", "'127.0.0.1'"},
		{"org.gnome.system.proxy.http host", `"a'b\\c"`},
		{"org.gnome.system.proxy.http host", "''"},
		{"org.gnome.system.proxy.http port", "7890"},
		{"org.gnome.system.proxy.http enabled", "false"},
	} {
		t.Setenv("FIXTURE_VALUE", tc.literal)
		value, err := backend.read(t.Context(), tc.key)
		if err != nil || value != (proxyValue{Key: tc.key, Value: tc.literal, Present: true}) {
			t.Fatal(value, err)
		}
		if err := backend.write(t.Context(), value); err != nil {
			t.Fatal(err)
		}
	}
	value, err := backend.read(t.Context(), "org.gnome.system.proxy.https host")
	if err != nil || value.Present || backend.write(t.Context(), value) != nil {
		t.Fatal("inherited key did not use reset", value, err)
	}
	t.Setenv("FIXTURE_VALUE", "broken 'literal")
	if _, err := backend.read(t.Context(), "org.gnome.system.proxy.http host"); err == nil {
		t.Fatal("accepted a malformed GVariant")
	}
}

func TestGNOMEDconfUserLayer(t *testing.T) {
	for _, tool := range []string{"dconf", "gsettings"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " unavailable")
		}
	}
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	t.Setenv("GSETTINGS_BACKEND", "dconf")
	t.Setenv("DCONF_PROFILE", filepath.Join(dir, "profile"))
	compile := func(name, content string) string {
		t.Helper()
		source := t.TempDir()
		if err := os.WriteFile(filepath.Join(source, "settings"), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "dconf", name)
		if out, err := exec.Command("dconf", "compile", path, source).CombinedOutput(); err != nil {
			t.Fatal(string(out), err)
		}
		return path
	}
	if err := os.Mkdir(filepath.Join(dir, "dconf"), 0700); err != nil {
		t.Fatal(err)
	}
	compile("account", "[system/proxy/http]\nhost='same.example'\n")
	admin := compile("defaults", "[system/proxy]\nmode='auto'\n[system/proxy/http]\nhost='same.example'\n")
	if err := os.WriteFile(os.Getenv("DCONF_PROFILE"), []byte("user-db:account\nfile-db:"+admin+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, want := range []proxyValue{{Key: "org.gnome.system.proxy mode"},
		{Key: "org.gnome.system.proxy.http host", Present: true, Value: "'same.example'"}} {
		if got, err := (nativeProxy{}).read(t.Context(), want.Key); err != nil || got != want {
			t.Fatalf("user setting %s = %+v, %v; want %+v", want.Key, got, err, want)
		}
	}
}

func TestKDEProxyJournal(t *testing.T) {
	const tool = `file="$XDG_CONFIG_HOME/kioslaverc"
if [ "$7" = -- ]; then file=kioslaverc; fi
[ "$1" = --file ] && [ "$2" = "$file" ] &&
  [ "$3" = --group ] && [ "$4" = 'Proxy Settings' ] && [ "$5" = --key ] || exit 2
entry="$XDG_CONFIG_HOME/$6"
case "${0##*/}:$7" in
kreadconfig*:--default)
  if [ -f "$entry" ]; then /bin/cat "$entry"; else printf '%s\n' "$8"; fi ;;
kwriteconfig*:--delete) /bin/rm -f -- "$entry" ;;
kwriteconfig*:--) printf '%s\n' "$8" > "$entry" ;;
*) exit 2 ;;
esac`
	for _, version := range []string{"5", "6"} {
		t.Run(version, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("XDG_CONFIG_HOME", dir)
			t.Setenv("PATH", dir)
			t.Setenv("XDG_CURRENT_DESKTOP", "ubuntu")
			t.Setenv("DESKTOP_SESSION", "Plasma")
			t.Setenv("DBUS_SESSION_BUS_ADDRESS", "fixture")
			fakeDesktopTool(t, dir, "kreadconfig6", "exit 2")
			fakeDesktopTool(t, dir, "kreadconfig"+version, tool)
			if _, ok := desktopProxyBackend(); ok {
				t.Fatal("advertised KDE without a matching writer")
			}
			fakeDesktopTool(t, dir, "kwriteconfig"+version, tool)
			fakeDesktopTool(t, dir, "dbus-send", `printf '%s\n' "$*" > "$XDG_CONFIG_HOME/signal"; exit 1`)
			backend, ok := desktopProxyBackend()
			if !ok {
				t.Fatal("matching KDE tools not detected")
			}
			t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
			if _, ok := desktopProxyBackend(); ok {
				t.Fatal("accepted a desktop without a session bus")
			}
			t.Setenv("DBUS_SESSION_BUS_ADDRESS", "fixture")
			ctx := t.Context()
			initial := []proxyValue{
				{Key: "ProxyType", Value: "2", Present: true},
				{Key: "httpProxy", Value: "--prior proxy 8080 ", Present: true},
				{Key: "httpsProxy", Present: true},
				{Key: "NoProxyFor", Value: "corp.example", Present: true},
			}
			for _, v := range initial {
				if err := backend.write(ctx, v); err != nil {
					t.Fatal(err)
				}
			}
			p := systemProxy{backend: backend, journal: filepath.Join(privateTestDir(t), "journal")}
			addr := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 7890}
			if err := p.enable(ctx, addr); err != nil {
				t.Fatal(err)
			}
			for key, want := range map[string]string{"httpProxy": "http://127.0.0.1:7890", "httpsProxy": "http://127.0.0.1:7890", "socksProxy": "socks://127.0.0.1:7890", "NoProxyFor": "localhost,127.0.0.0/8,::1", "ProxyType": "1"} {
				v, err := backend.read(ctx, key)
				if err != nil || !v.Present || v.Value != want {
					t.Fatal(key, v, err)
				}
			}
			initial[3].Value = "edited.example"
			if err := backend.write(ctx, initial[3]); err != nil {
				t.Fatal(err)
			}
			// Restart in GNOME after a KDE crash: only the KDE keys may be restored.
			p.backend = nativeProxy{}
			if err := p.restore(); err != nil {
				t.Fatal(err)
			}
			for _, want := range append(initial, proxyValue{Key: "socksProxy"}) {
				if got, err := backend.read(ctx, want.Key); err != nil || got != want {
					t.Fatal("restore", want, got, err)
				}
			}
			signal, err := os.ReadFile(filepath.Join(dir, "signal"))
			if err != nil || strings.TrimSpace(string(signal)) != "--session --type=signal /KIO/Scheduler org.kde.KIO.Scheduler.reparseSlaveConfiguration string:" {
				t.Fatal("KIO notification", string(signal), err)
			}
			if _, err := os.Stat(p.journal); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("completed restore retained the journal", err)
			}
		})
	}
}

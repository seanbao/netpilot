//go:build linux && !android

package desktophost

import (
	"encoding/json"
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
	compile("account", "[system/proxy]\nignore-hosts=@as []\n[system/proxy/http]\nhost='same.example'\n[system/proxy/https]\nhost=''\nport=443\n")
	admin := compile("defaults", "[system/proxy]\nmode='auto'\nignore-hosts=['managed']\n[system/proxy/http]\nhost='same.example'\n")
	if err := os.WriteFile(os.Getenv("DCONF_PROFILE"), []byte("user-db:account\nfile-db:"+admin+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	// Repeat against the same databases with only the gsettings executable.
	glib := t.TempDir()
	settings, err := exec.LookPath("gsettings")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(settings, filepath.Join(glib, "gsettings")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{os.Getenv("PATH"), glib} {
		t.Setenv("PATH", path)
		for _, want := range []proxyValue{{Key: "org.gnome.system.proxy mode"},
			{Key: gnomeIgnoreHostsKey, Present: true, Value: "@as []"},
			{Key: "org.gnome.system.proxy.socks host"},
			{Key: "org.gnome.system.proxy.https host", Present: true, Value: "''"},
			{Key: "org.gnome.system.proxy.https port", Present: true, Value: "443"},
			{Key: "org.gnome.system.proxy.http host", Present: true, Value: "'same.example'"}} {
			if got, err := (nativeProxy{}).read(t.Context(), want.Key); err != nil || got != want {
				t.Fatalf("user setting %s = %+v, %v; want %+v", want.Key, got, err, want)
			}
		}
	}
}

func TestGNOMEIgnoreHostsJournal(t *testing.T) {
	if _, err := exec.LookPath("gsettings"); err != nil {
		t.Skip("gsettings unavailable")
	}
	const required = "'localhost', '127.0.0.0/8', '::1', '10.0.0.0/8', '172.16.0.0/12', '192.168.0.0/16'"
	const custom = "['*.corp.example', 'a,b', 'localhost', '*.corp.example']"
	for _, tc := range []struct{ name, original, applied, edit string }{
		{"inherited", "", "['*.managed.example', " + required + "]", ""}, {"explicit empty", "@as []", "[" + required + "]", ""},
		{"custom", custom, "['*.corp.example', 'a,b', " + required + "]", ""},
		{"user changed", "['original']", "['original', " + required + "]", "['edited.local']"},
		{"user reset", "['original']", "['original', " + required + "]", "reset"}, {"legacy", "['unowned']", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GSETTINGS_BACKEND", "keyfile")
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			if tc.name == "inherited" {
				schemas := t.TempDir()
				for _, name := range []string{"org.gnome.desktop.enums.xml", "org.gnome.system.proxy.gschema.xml"} {
					if err := os.Symlink(filepath.Join("/usr/share/glib-2.0/schemas", name), filepath.Join(schemas, name)); err != nil {
						t.Fatal(err)
					}
				}
				override := "[org.gnome.system.proxy]\nignore-hosts=['*.managed.example', 'localhost']\n"
				if err := os.WriteFile(filepath.Join(schemas, "90_test.gschema.override"), []byte(override), 0600); err != nil {
					t.Fatal(err)
				}
				if out, err := exec.Command("glib-compile-schemas", "--strict", schemas).CombinedOutput(); err != nil {
					t.Fatal(string(out), err)
				}
				t.Setenv("GSETTINGS_SCHEMA_DIR", schemas)
			}
			ctx, backend := t.Context(), nativeProxy{}
			p := systemProxy{backend: backend, journal: filepath.Join(privateTestDir(t), "journal")}
			address := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 7890}
			want := proxyValue{Key: gnomeIgnoreHostsKey, Present: tc.original != "", Value: tc.original}
			if err := backend.write(ctx, want); err != nil {
				t.Fatal(err)
			}
			if !want.Present {
				want.Value = "['*.managed.example', 'localhost']"
			}
			if tc.name == "legacy" {
				var legacy []proxyChange
				for _, v := range backend.settings(address) {
					if v.Key == gnomeIgnoreHostsKey {
						continue
					}
					legacy = append(legacy, proxyChange{Before: proxyValue{Key: v.Key}, Applied: v})
					if err := backend.write(ctx, v); err != nil {
						t.Fatal(err)
					}
				}
				data, err := json.Marshal(legacy)
				if err != nil || atomicPrivateWrite(p.journal, data) != nil {
					t.Fatal("could not stage legacy journal")
				}
			} else {
				if err := p.enable(ctx, address); err != nil {
					t.Fatal(err)
				}
				changes, err := p.recoveryChanges()
				if err != nil || len(changes) != 8 || changes[6].Before != want {
					t.Fatal("incorrect ignore-hosts snapshot", changes, err)
				}
				if got, err := backend.read(ctx, want.Key); err != nil || !got.Present || got.Value != tc.applied || changes[6].Applied != got {
					t.Fatal("incorrect applied bypass list", got, err)
				}
				if tc.edit != "" {
					want = proxyValue{Key: want.Key}
					if tc.edit != "reset" {
						want.Present, want.Value = true, tc.edit
					}
					if err := backend.write(ctx, want); err != nil {
						t.Fatal(err)
					}
					if !want.Present {
						want, err = backend.read(ctx, want.Key)
						if err != nil || want.Present {
							t.Fatal("user reset failed", want, err)
						}
					}
				}
			}
			if err := p.restore(); err != nil {
				t.Fatal(err)
			}
			if got, err := backend.read(ctx, want.Key); err != nil || got != want {
				t.Fatal("incorrect restore", got, want, err)
			}
			if got, err := backend.read(ctx, gnomeModeKey); err != nil || got.Present {
				t.Fatal("manual mode still active", got, err)
			}
		})
	}
}

func TestGSettingsDesktopDetection(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("DESKTOP_SESSION", "")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "fixture")
	t.Setenv("GSETTINGS_BACKEND", "keyfile")
	t.Setenv("XDG_CONFIG_HOME", dir)
	fakeDesktopTool(t, dir, "gsettings", `[ "$2 $3" = "org.gnome.system.proxy mode" ] || exit 1
case "$1" in get) echo "'none'" ;; writable) echo "$WRITABLE" ;; *) exit 1 ;; esac`)
	t.Setenv("WRITABLE", "true")
	for _, desktop := range []string{"ubuntu:GNOME", "X-Cinnamon", "MATE", "XFCE", "Budgie:GNOME", "pantheon", "Unity"} {
		t.Setenv("XDG_CURRENT_DESKTOP", desktop)
		if _, ok := desktopProxyBackend(); !ok {
			t.Fatal("writable desktop unavailable", desktop)
		}
	}
	t.Setenv("WRITABLE", "false")
	if _, ok := desktopProxyBackend(); ok {
		t.Fatal("advertised a locked proxy mode")
	}
	t.Setenv("WRITABLE", "true")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	if _, ok := desktopProxyBackend(); ok {
		t.Fatal("advertised proxy without a session bus")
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
			fakeDesktopTool(t, dir, "dbus-send", `printf '%s\n' "$*" > "$XDG_CONFIG_HOME/signal"
[ ! -f "$XDG_CONFIG_HOME/reload-fails" ]`)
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
			reversal := proxyValue{Key: "ReversedException", Value: "true", Present: true}
			if version == "5" {
				initial = append(initial, reversal)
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
			for key, want := range map[string]string{"httpProxy": "http://127.0.0.1:7890", "httpsProxy": "http://127.0.0.1:7890", "socksProxy": "socks://127.0.0.1:7890", "NoProxyFor": "localhost,127.0.0.0/8,::1", "ProxyType": "1", "ReversedException": "false"} {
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
			failure := filepath.Join(dir, "reload-fails")
			if err := os.WriteFile(failure, nil, 0600); err != nil {
				t.Fatal(err)
			}
			if p.restore() == nil {
				t.Fatal("KIO reload failure was ignored")
			}
			if _, err := os.Stat(p.journal); err != nil {
				t.Fatal("lost recovery after failed KIO reload", err)
			}
			if err := os.Remove(failure); err != nil {
				t.Fatal(err)
			}
			if err := p.restore(); err != nil {
				t.Fatal(err)
			}
			if version == "6" {
				initial = append(initial, proxyValue{Key: "ReversedException"})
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
			// A pre-upgrade journal ends in NoProxyFor, ProxyType. Recover
			// those keys even after a desktop switch, without touching reversal.
			var legacy []proxyChange
			for _, v := range backend.settings(addr) {
				if v.Key != "ReversedException" {
					legacy = append(legacy, proxyChange{Before: proxyValue{Key: v.Key}, Applied: v})
				}
			}
			data, err := json.Marshal(legacy)
			if err != nil || atomicPrivateWrite(p.journal, data) != nil {
				t.Fatal("could not stage legacy journal")
			}
			if err := backend.write(ctx, reversal); err != nil {
				t.Fatal(err)
			}
			if err := p.restore(); err != nil {
				t.Fatal("legacy restore", err)
			}
			if got, err := backend.read(ctx, reversal.Key); err != nil || got != reversal {
				t.Fatal("legacy journal claimed reversal", got, err)
			}
		})
	}
}

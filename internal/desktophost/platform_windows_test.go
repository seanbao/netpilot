//go:build windows

package desktophost

import (
	"encoding/json"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func TestWindowsLoginRunValue(t *testing.T) {
	// Exercise the real registry without touching the user's startup list.
	subkey := `Software\NetPilotTest-` + randomHex(10)
	t.Cleanup(func() { registry.DeleteKey(registry.CURRENT_USER, subkey) })
	exe := filepath.Join(t.TempDir(), "NetPilot 应用.exe")
	if err := os.WriteFile(exe, nil, 0700); err != nil {
		t.Fatal(err)
	}
	on, off := true, false
	check := func(value *bool, want bool) {
		t.Helper()
		if got, err := windowsLaunchAtLogin(subkey, exe, value); err != nil || got != want {
			t.Fatalf("Run value = %v, %v; want %v", got, err, want)
		}
	}
	check(nil, false)
	check(&off, false)
	check(&on, true)
	key, err := registry.OpenKey(registry.CURRENT_USER, subkey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer key.Close()
	cmd, kind, err := key.GetStringValue("NetPilot")
	if err != nil || kind != registry.SZ || cmd != `"`+exe+`"` {
		t.Fatal("incorrect Run command", cmd, err)
	}
	args, err := windows.DecomposeCommandLine(cmd)
	if err != nil || len(args) != 1 || args[0] != exe {
		t.Fatal("Run command does not round trip", args, err)
	}
	check(nil, true)
	if err := key.SetStringValue("NetPilot", cmd+" --minimized"); err != nil {
		t.Fatal(err)
	}
	check(nil, true)
	check(&on, true)
	if got, _, err := key.GetStringValue("NetPilot"); err != nil || got != cmd+" --minimized" {
		t.Fatal("re-enabling lost the minimized preference", got, err)
	}
	if err := os.Remove(exe); err != nil {
		t.Fatal(err)
	}
	check(nil, false)
	if err := key.SetStringValue("Other", "untouched"); err != nil {
		t.Fatal(err)
	}
	// A moved installation can still remove the stale reserved entry.
	exe = filepath.Join(t.TempDir(), "NetPilot.exe")
	if err := os.WriteFile(exe, nil, 0700); err != nil {
		t.Fatal(err)
	}
	check(nil, false)
	exe = `C:\` + strings.Repeat("directory\\", 32) + "netpilot.exe"
	check(nil, false)
	check(&off, false)
	check(nil, false)
	if _, _, err := key.GetStringValue("NetPilot"); err != registry.ErrNotExist {
		t.Fatal("disabled value still exists", err)
	}
	if other, _, err := key.GetStringValue("Other"); err != nil || other != "untouched" {
		t.Fatal("unrelated startup entry changed", err)
	}
}

// Use the native registry operations on an isolated key, without broadcasting
// a change to the user's actual Internet Settings.
type testWindowsProxy struct{ nativeProxy }

func (testWindowsProxy) notify() error { return nil }

func TestWindowsProxyPACRecovery(t *testing.T) {
	const pac = "AutoConfigURL"
	for _, scenario := range []string{"absent", "url", "expandable", "user-edit", "legacy"} {
		t.Run(scenario, func(t *testing.T) {
			subkey := `Software\NetPilotTest-` + randomHex(10)
			key, _, err := registry.CreateKey(registry.CURRENT_USER, subkey, registry.ALL_ACCESS)
			if err != nil {
				t.Fatal(err)
			}
			key.Close()
			t.Cleanup(func() { registry.DeleteKey(registry.CURRENT_USER, subkey) })
			ctx := t.Context()
			backend := testWindowsProxy{nativeProxy{subkey}}
			p := systemProxy{backend: backend, journal: filepath.Join(privateTestDir(t), "journal")}
			address := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8000}
			before := proxyValue{Key: pac, Value: "https://example.invalid/prior.pac", Kind: registry.SZ, Present: true}
			switch scenario {
			case "absent":
				before = proxyValue{Key: pac}
			case "expandable":
				before.Kind, before.Value = registry.EXPAND_SZ, `%USERPROFILE%\proxy.pac`
			}
			write := func(v proxyValue) {
				t.Helper()
				if err := backend.write(ctx, v); err != nil {
					t.Fatal(err)
				}
			}
			check := func(want proxyValue) {
				t.Helper()
				if got, err := backend.read(ctx, want.Key); err != nil || got != want {
					t.Fatalf("read %s = %+v, %v; want %+v", want.Key, got, err, want)
				}
			}
			write(before)
			disabled := proxyValue{Key: "ProxyEnable", Value: "0", Kind: registry.DWORD, Present: true}
			write(disabled)
			if scenario == "legacy" {
				// A previous daemon owned exactly these three registry values.
				var legacy []proxyChange
				for _, applied := range backend.settings(address)[:3] {
					original, err := backend.read(ctx, applied.Key)
					if err != nil {
						t.Fatal(err)
					}
					legacy = append(legacy, proxyChange{original, applied})
					write(applied)
				}
				data, err := json.Marshal(legacy)
				if err != nil {
					t.Fatal(err)
				}
				if err := atomicPrivateWrite(p.journal, data); err != nil {
					t.Fatal(err)
				}
			}
			if err := p.enable(ctx, address); err != nil {
				t.Fatal(err)
			}
			check(proxyValue{Key: pac})
			check(proxyValue{Key: "ProxyEnable", Value: "1", Kind: registry.DWORD, Present: true})
			changes, err := p.recoveryChanges()
			if err != nil || len(changes) != 4 || changes[3] != (proxyChange{before, proxyValue{Key: pac}}) {
				t.Fatal("PAC was not journaled", changes, err)
			}
			if scenario == "user-edit" {
				before.Value = "https://example.invalid/updated.pac"
				write(before)
			}
			if err := p.restore(); err != nil {
				t.Fatal(err)
			}
			check(before)
			check(disabled)
		})
	}
}

// NTFS confidentiality depends on the DACL, independently of Go's ModePerm.
func TestWindowsTokenACL(t *testing.T) {
	s := startTest(t, isolated(t))
	token := s.Ready().TokenFile
	sd, err := windows.GetNamedSecurityInfo(token, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	owner, _, err := sd.Owner()
	if err != nil || !owner.Equals(user.User.Sid) {
		t.Fatal("token owner differs from the current user")
	}
	control, _, err := sd.Control()
	if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
		t.Fatal("token DACL permits inherited access")
	}
	acl, _, err := sd.DACL()
	var ace *windows.ACCESS_ALLOWED_ACE
	if err != nil || acl == nil || acl.AceCount != 1 || windows.GetAce(acl, 0, &ace) != nil ||
		ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE || !user.User.Sid.Equals((*windows.SID)(unsafe.Pointer(&ace.SidStart))) {
		t.Fatal("token is accessible beyond the current user")
	}
}

func TestWindowsDefaultRoutesIncludeNextHopAndInterfaceMetric(t *testing.T) {
	v4 := windows.MibIpForwardRow2{InterfaceIndex: 2, InterfaceLuid: 12, ValidLifetime: 60, Metric: 5}
	*(*windows.RawSockaddrInet4)(unsafe.Pointer(&v4.NextHop)) = windows.RawSockaddrInet4{
		Family: windows.AF_INET, Addr: [4]byte{192, 0, 2, 1},
	}
	v6 := windows.MibIpForwardRow2{InterfaceIndex: 3, InterfaceLuid: 13, ValidLifetime: 60, Metric: 10}
	ip := netip.MustParseAddr("fe80::1")
	*(*windows.RawSockaddrInet6)(unsafe.Pointer(&v6.NextHop)) = windows.RawSockaddrInet6{
		Family: windows.AF_INET6, Addr: ip.As16(),
	}
	local, expired, removed := v4, v6, v4
	local.DestinationPrefix.PrefixLength = 24
	expired.ValidLifetime = 0
	removed.InterfaceIndex, removed.InterfaceLuid = 4, 14
	routes, err := windowsDefaultRoutes([]windows.MibIpForwardRow2{v4, removed, v6, local, expired}, map[int]bool{2: true, 3: true, 4: true},
		func(row *windows.MibIpInterfaceRow) error {
			if row.InterfaceLuid == removed.InterfaceLuid {
				return windows.ERROR_NOT_FOUND
			}
			row.Connected = 1
			row.Metric = uint32(row.InterfaceLuid)
			return nil
		})
	want := []defaultRoute{{2, netip.MustParseAddr("192.0.2.1"), 17}, {3, ip, 23}}
	if err != nil || !slices.Equal(routes, want) {
		t.Fatal(routes, err)
	}
}

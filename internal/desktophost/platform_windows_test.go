//go:build windows

package desktophost

import (
	"net/netip"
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
	exe := `C:\Program Files\NetPilot 应用\netpilot.exe`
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
	if err := key.SetStringValue("Other", "untouched"); err != nil {
		t.Fatal(err)
	}
	// A moved installation must still expose and remove its old Run value,
	// even when the new location is too long to register.
	exe = `C:\New NetPilot\netpilot.exe`
	check(nil, true)
	exe = `C:\` + strings.Repeat("directory\\", 32) + "netpilot.exe"
	check(nil, true)
	check(&off, false)
	check(nil, false)
	if _, _, err := key.GetStringValue("NetPilot"); err != registry.ErrNotExist {
		t.Fatal("disabled value still exists", err)
	}
	if other, _, err := key.GetStringValue("Other"); err != nil || other != "untouched" {
		t.Fatal("unrelated startup entry changed", err)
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

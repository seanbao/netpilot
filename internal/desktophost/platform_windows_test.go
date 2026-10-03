//go:build windows

package desktophost

import (
	"net/netip"
	"slices"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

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
	local, expired := v4, v6
	local.DestinationPrefix.PrefixLength = 24
	expired.ValidLifetime = 0
	routes, err := windowsDefaultRoutes([]windows.MibIpForwardRow2{v4, v6, local, expired}, map[int]bool{2: true, 3: true},
		func(row *windows.MibIpInterfaceRow) error {
			row.Connected = 1
			row.Metric = uint32(row.InterfaceLuid)
			return nil
		})
	want := []defaultRoute{{2, netip.MustParseAddr("192.0.2.1"), 17}, {3, ip, 23}}
	if err != nil || !slices.Equal(routes, want) {
		t.Fatal(routes, err)
	}
}

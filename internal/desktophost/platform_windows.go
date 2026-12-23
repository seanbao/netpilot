//go:build windows

package desktophost

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	tun "github.com/metacubex/sing-tun"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const ingressAddressInUse = windows.WSAEADDRINUSE

func platformDefaultRoutes(links map[int]bool) ([]defaultRoute, error) {
	var table *windows.MibIpForwardTable2
	if err := windows.GetIpForwardTable2(windows.AF_UNSPEC, &table); err != nil {
		return nil, err
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	return windowsDefaultRoutes(table.Rows(), links, windows.GetIpInterfaceEntry)
}

func windowsDefaultRoutes(rows []windows.MibIpForwardRow2, links map[int]bool, getInterface func(*windows.MibIpInterfaceRow) error) ([]defaultRoute, error) {
	var routes []defaultRoute
	for _, row := range rows {
		if row.DestinationPrefix.PrefixLength != 0 || row.Loopback != 0 || row.ValidLifetime == 0 || !links[int(row.InterfaceIndex)] {
			continue
		}
		var gateway netip.Addr
		switch row.NextHop.Family {
		case windows.AF_INET:
			gateway = netip.AddrFrom4((*windows.RawSockaddrInet4)(unsafe.Pointer(&row.NextHop)).Addr)
		case windows.AF_INET6:
			gateway = netip.AddrFrom16((*windows.RawSockaddrInet6)(unsafe.Pointer(&row.NextHop)).Addr)
		default:
			continue
		}
		iface := windows.MibIpInterfaceRow{Family: row.NextHop.Family, InterfaceLuid: row.InterfaceLuid}
		if err := getInterface(&iface); err != nil {
			if errors.Is(err, windows.ERROR_NOT_FOUND) {
				continue
			}
			return nil, err
		}
		if iface.Connected != 0 && iface.DisableDefaultRoutes == 0 {
			routes = append(routes, defaultRoute{int(row.InterfaceIndex), gateway, uint64(row.Metric) + uint64(iface.Metric)})
		}
	}
	return routes, nil
}

func platformDNSFacts(servers []string) ([]string, error) { return servers, nil }

func defaultDataDir() (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if !filepath.IsAbs(base) {
		return "", errors.New("LOCALAPPDATA is unavailable")
	}
	return filepath.Join(base, "NetPilot"), nil
}
func defaultRuntimeDir(data string) string { return filepath.Join(data, "run") }
func defaultEndpoint(o *Options)           { o.Listen = "127.0.0.1:0" }
func platformVersion() string {
	v := windows.RtlGetVersion()
	return fmt.Sprintf("Windows %d.%d.%d", v.MajorVersion, v.MinorVersion, v.BuildNumber)
}

// os.Chmod(0600) changes only the read-only attribute on Windows. Create
// private directories with a protected, inheritable current-user-only DACL.
func privateSecurity(inherit bool) (*windows.SID, *windows.SECURITY_DESCRIPTOR, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, nil, err
	}
	sid := user.User.Sid
	flags := ""
	if inherit {
		flags = "OICI"
	}
	desc, err := windows.SecurityDescriptorFromString("O:" + sid.String() + "D:P(A;" + flags + ";FA;;;" + sid.String() + ")")
	return sid, desc, err
}

type privateDir struct{ path string }

func openPrivateDir(path string, create bool) (*privateDir, error) {
	if create {
		if err := privateDirectory(path); err != nil {
			return nil, err
		}
	}
	return &privateDir{path}, nil
}
func (d *privateDir) entries() ([]os.DirEntry, error) { return os.ReadDir(d.path) }
func (d *privateDir) Close() error                    { return nil }
func (d *privateDir) remove(name string) error        { return os.Remove(filepath.Join(d.path, name)) }
func (d *privateDir) lstat(name string) (os.FileInfo, error) {
	return os.Lstat(filepath.Join(d.path, name))
}

func (d *privateDir) temp() (*os.File, error) {
	_, desc, err := privateSecurity(false)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(d.path, ".pending-"+randomHex(16))
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: desc}, windows.CREATE_NEW, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), path), nil
}
func privateDirectory(path string) error {
	sid, desc, err := privateSecurity(true)
	if err != nil {
		return err
	}
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		name, err := windows.UTF16PtrFromString(dir)
		if err != nil {
			return err
		}
		attr, err := windows.GetFileAttributes(name)
		if err == nil && attr&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return errors.New("desktop directory traverses a reparse point")
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	err = windows.CreateDirectory(name, &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: desc})
	if err == nil {
		return nil
	}
	if !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return err
	}
	attr, err := windows.GetFileAttributes(name)
	if err != nil {
		return err
	}
	if attr&windows.FILE_ATTRIBUTE_DIRECTORY == 0 || attr&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return errors.New("unsafe desktop directory")
	}
	actual, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	return checkPrivateACL(actual, sid, true)
}

func checkPrivateACL(actual *windows.SECURITY_DESCRIPTOR, sid *windows.SID, directory bool) error {
	owner, _, err := actual.Owner()
	if err != nil || !sid.Equals(owner) {
		return errors.New("desktop path is owned by another account")
	}
	// Never adopt a directory whose contents could already have been written by another account.
	acl, _, err := actual.DACL()
	if err != nil || acl == nil {
		return errors.New("missing private directory DACL")
	}
	control, _, err := actual.Control()
	if err != nil {
		return err
	}
	var ace *windows.ACCESS_ALLOWED_ACE
	if acl.AceCount != 1 || windows.GetAce(acl, 0, &ace) != nil || ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE ||
		!sid.Equals((*windows.SID)(unsafe.Pointer(&ace.SidStart))) {
		return errors.New("expected current-user-only access to desktop path")
	}
	const inherit = windows.OBJECT_INHERIT_ACE | windows.CONTAINER_INHERIT_ACE
	if directory && (control&windows.SE_DACL_PROTECTED == 0 || ace.Header.AceFlags&inherit != inherit) {
		return errors.New("desktop directory needs a protected, inheritable DACL")
	}
	return nil
}

func (dir *privateDir) openPrivate(base string, createLock bool) (*os.File, error) {
	path := filepath.Join(dir.path, base)
	sid, desc, err := privateSecurity(false)
	if err != nil {
		return nil, err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	access, disposition := uint32(windows.GENERIC_READ), uint32(windows.OPEN_EXISTING)
	if createLock {
		access |= windows.GENERIC_WRITE
		disposition = windows.OPEN_ALWAYS
	}
	share := uint32(windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE)
	if !createLock {
		share |= windows.FILE_SHARE_DELETE
	}
	h, err := windows.CreateFile(name, access, share,
		&windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: desc},
		disposition, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	var info windows.ByHandleFileInformation
	if err = windows.GetFileInformationByHandle(h, &info); err == nil {
		if info.FileAttributes&(windows.FILE_ATTRIBUTE_DIRECTORY|windows.FILE_ATTRIBUTE_REPARSE_POINT) != 0 || info.NumberOfLinks != 1 {
			err = errors.New("expected a single-link regular desktop file")
		} else {
			var actual *windows.SECURITY_DESCRIPTOR
			actual, err = windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
			if err == nil {
				err = checkPrivateACL(actual, sid, false)
			}
		}
	}
	if err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	return os.NewFile(uintptr(h), path), nil
}
func (d *privateDir) sync() error { return nil }
func (d *privateDir) replace(from, to string) error {
	src, err := windows.UTF16PtrFromString(filepath.Join(d.path, from))
	if err != nil {
		return err
	}
	dst, err := windows.UTF16PtrFromString(filepath.Join(d.path, to))
	if err != nil {
		return err
	}
	return windows.MoveFileEx(src, dst, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
func systemProxyDir() (string, error) {
	root, err := defaultDataDir()
	return filepath.Join(filepath.Dir(root), "NetPilot.SystemProxy"), err
}
func lockBusy(err error) bool { return errors.Is(err, windows.ERROR_LOCK_VIOLATION) }
func lockFile(f *os.File) error {
	return windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
}
func unixListener(string) (net.Listener, error) {
	return nil, errors.New("Windows desktop IPC requires loopback TCP")
}
func sameUser(net.Conn) bool { return false }

var windowsTUNProbe = newWindowsTUNProbe(tun.ProbeWintun)

func platformWatchTunDNS(context.Context, *tunDevice, int, error, func()) {}

func (nativeTun) Readiness() tunCapability {
	return windowsTUNProbe(windows.RtlGetVersion().MajorVersion, windows.GetCurrentProcessToken().IsElevated())
}

const internetSettings = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

type nativeProxy struct {
	subkey     string
	connection winInetConnection
}

func desktopProxyBackend() (proxyBackend, bool) {
	backend := nativeProxy{internetSettings, systemWinInet{}}
	if internetQueryOption.Find() != nil || internetSetOption.Find() != nil {
		return backend, false
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, internetSettings, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return backend, false
	}
	k.Close()
	return backend, true
}
func (nativeProxy) settings(a *net.TCPAddr) []proxyValue {
	return []proxyValue{
		{Key: "ProxyServer", Value: a.String(), Kind: registry.SZ, Present: true},
		{Key: "ProxyOverride", Value: "<local>;localhost;127.*;[::1]", Kind: registry.SZ, Present: true},
		{Key: "ProxyEnable", Value: "1", Kind: registry.DWORD, Present: true},
		{Key: "AutoConfigURL"}, // A PAC takes precedence over a manual proxy.
		{Key: connectionFlagsKey, Value: "3", Kind: registry.DWORD, Present: true}, // DIRECT | PROXY
	}
}
func (p nativeProxy) read(ctx context.Context, name string) (proxyValue, error) {
	v := proxyValue{Key: name}
	if name == connectionFlagsKey {
		flags, err := p.connection.flags()
		return proxyValue{Key: name, Kind: registry.DWORD, Present: true, Value: strconv.FormatUint(uint64(flags), 10)}, err
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, p.subkey, registry.QUERY_VALUE)
	if err != nil {
		return v, err
	}
	defer k.Close()
	if name == "ProxyEnable" {
		var n uint64
		n, v.Kind, err = k.GetIntegerValue(name)
		v.Value = strconv.FormatUint(n, 10)
	} else {
		v.Value, v.Kind, err = k.GetStringValue(name)
	}
	if errors.Is(err, registry.ErrNotExist) {
		return proxyValue{Key: name}, nil
	}
	v.Present = err == nil
	return v, err
}
func (p nativeProxy) write(ctx context.Context, v proxyValue) error {
	if v.Key != connectionFlagsKey {
		return p.writeRegistry(v)
	}
	server, err := p.read(ctx, "ProxyServer")
	if err != nil {
		return err
	}
	enable, err := p.read(ctx, "ProxyEnable")
	if err != nil {
		return err
	}
	return p.writeManualConnection(ctx, v, server, enable)
}

func (p nativeProxy) writeManualConnection(ctx context.Context, mode, server, enable proxyValue) error {
	flags, err := strconv.ParseUint(mode.Value, 10, 32)
	if err != nil || !mode.Present || mode.Kind != registry.DWORD {
		return errProxyRecoverySetting
	}
	bypass, err := p.read(ctx, "ProxyOverride")
	if err != nil {
		return err
	}
	pac, err := p.read(ctx, "AutoConfigURL")
	if err != nil {
		return err
	}
	if err := p.connection.set(uint32(flags), server.Value, bypass.Value, pac.Value); err != nil {
		return err
	}
	// WinINet mirrors these options into the registry, normalizing types and
	// absent strings. Preserve the exact settings that the restore selected.
	for _, want := range []proxyValue{server, bypass, pac, enable} {
		got, err := p.read(ctx, want.Key)
		if err != nil {
			return err
		}
		if got != want {
			if err := p.writeRegistry(want); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p nativeProxy) writeRegistry(v proxyValue) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, p.subkey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !v.Present {
		err = k.DeleteValue(v.Key)
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return err
	}
	switch v.Kind {
	case registry.SZ:
		return k.SetStringValue(v.Key, v.Value)
	case registry.EXPAND_SZ:
		return k.SetExpandStringValue(v.Key, v.Value)
	case registry.DWORD, registry.QWORD:
		n, err := strconv.ParseUint(v.Value, 10, 64)
		if err != nil {
			return err
		}
		if v.Kind == registry.QWORD {
			return k.SetQWordValue(v.Key, n)
		}
		return k.SetDWordValue(v.Key, uint32(n))
	default:
		return errors.New("unsupported Windows proxy registry type")
	}
}

var winInetDLL = windows.NewLazySystemDLL("wininet.dll")
var internetSetOption = winInetDLL.NewProc("InternetSetOptionW")

func (nativeProxy) notify() error {
	if err := internetSetOption.Find(); err != nil {
		return err
	}
	const internetOptionSettingsChanged = 39
	const internetOptionRefresh = 37
	for _, option := range []uintptr{internetOptionSettingsChanged, internetOptionRefresh} {
		r, _, err := internetSetOption.Call(0, option, 0, 0)
		if r == 0 {
			return err
		}
	}
	return nil
}
func platformFeatures() []string {
	features := []string{"desktop.wintun.bundled"}
	manager, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return features
	}
	defer windows.CloseServiceHandle(manager)
	name, _ := windows.UTF16PtrFromString("Wintun")
	driver, err := windows.OpenService(manager, name, windows.SERVICE_QUERY_STATUS)
	if err == nil {
		windows.CloseServiceHandle(driver)
		features = append(features, "desktop.wintun.installed")
	}
	return features
}
func pickerPath() (string, error) {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe"), nil
}
func pickerAvailable() bool {
	path, err := pickerPath()
	if err != nil {
		return false
	}
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular()
}
func pickFile(ctx context.Context) (string, error) {
	const dialog = `
$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [Text.UTF8Encoding]::new($false)
Add-Type -AssemblyName System.Windows.Forms
$d = New-Object Windows.Forms.OpenFileDialog
try {
    $d.Title = 'NetPilot'
    $d.Filter = 'YAML files (*.yaml;*.yml)|*.yaml;*.yml|All files (*.*)|*.*'
    if ($d.ShowDialog() -eq 'OK') { [Console]::Write($d.FileName) }
} finally { $d.Dispose() }`
	path, err := pickerPath()
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, path, "-NoProfile", "-NonInteractive", "-STA", "-Command", dialog)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	b, err := cmd.Output()
	// The picker writes a UTF-8 path without a newline. Preserve valid spaces.
	return strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r"), err
}

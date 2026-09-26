//go:build windows

package desktophost

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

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
func privateTemp(dir string) (*os.File, error) {
	_, desc, err := privateSecurity(false)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, ".pending-"+randomHex(16))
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

func openPrivateFile(path string, createLock bool) (*os.File, error) {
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
func syncDirectory(string) error { return nil }
func replaceFile(from, to string) error {
	src, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	dst, err := windows.UTF16PtrFromString(to)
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

// The vendored sing-tun embeds the architecture-matched Wintun DLL. Starting
// the actual adapter is the final driver/access check.
func tunAvailable() bool {
	return windows.RtlGetVersion().MajorVersion >= 10 && windows.GetCurrentProcessToken().IsElevated()
}

const internetSettings = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

type nativeProxy struct{}

func proxyAvailable() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, internetSettings, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false
	}
	k.Close()
	return true
}
func (nativeProxy) settings(a *net.TCPAddr) []proxyValue {
	return []proxyValue{
		{Key: "ProxyServer", Value: a.String(), Kind: registry.SZ, Present: true},
		{Key: "ProxyOverride", Value: "<local>;localhost;127.*;[::1]", Kind: registry.SZ, Present: true},
		{Key: "ProxyEnable", Value: "1", Kind: registry.DWORD, Present: true},
	}
}
func (nativeProxy) read(ctx context.Context, name string) (proxyValue, error) {
	v := proxyValue{Key: name}
	k, err := registry.OpenKey(registry.CURRENT_USER, internetSettings, registry.QUERY_VALUE)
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
func (nativeProxy) write(ctx context.Context, v proxyValue) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, internetSettings, registry.SET_VALUE)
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

var internetSetOption = windows.NewLazySystemDLL("wininet.dll").NewProc("InternetSetOptionW")

func (nativeProxy) notify() error {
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
	const dialog = `[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false); Add-Type -AssemblyName System.Windows.Forms; $d=New-Object Windows.Forms.OpenFileDialog; if ($d.ShowDialog() -eq 'OK') { [Console]::Write($d.FileName) }; $d.Dispose()`
	path, err := pickerPath()
	if err != nil {
		return "", err
	}
	b, err := exec.CommandContext(ctx, path, "-NoProfile", "-STA", "-Command", dialog).Output()
	// The picker writes a UTF-8 path without a newline. Preserve valid spaces.
	return strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r"), err
}

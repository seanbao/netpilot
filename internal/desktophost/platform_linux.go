//go:build linux && !android

package desktophost

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

func privateTemp(dir string) (*os.File, error) { return os.CreateTemp(dir, ".pending-*") }
func replaceFile(from, to string) error        { return os.Rename(from, to) }
func platformFeatures() []string               { return nil }
func platformVersion() string {
	var name unix.Utsname
	if unix.Uname(&name) != nil {
		return "Linux"
	}
	return "Linux " + unix.ByteSliceToString(name.Release[:])
}
func defaultDataDir() (string, error) {
	if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
		return filepath.Join(d, "netpilot"), nil
	}
	h, err := os.UserHomeDir()
	return filepath.Join(h, ".local", "share", "netpilot"), err
}
func defaultRuntimeDir(data string) string {
	if d := os.Getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(d) {
		return filepath.Join(d, "netpilot")
	}
	return filepath.Join(data, "run")
}
func defaultEndpoint(o *Options) { o.Socket = filepath.Join(o.RuntimeDir, "control.sock") }
func privateDirectory(path string) error {
	// Walk from the root without following links, including existing parents.
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	const flags = unix.O_PATH | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC
	fd, err := unix.Open("/", flags, 0)
	if err != nil {
		return err
	}
	defer func() { unix.Close(fd) }()
	for _, name := range strings.FieldsFunc(path, func(r rune) bool { return r == '/' }) {
		next, err := unix.Openat(fd, name, flags, 0)
		if errors.Is(err, unix.ENOENT) {
			if err = unix.Mkdirat(fd, name, 0700); err != nil && !errors.Is(err, unix.EEXIST) {
				return err
			}
			next, err = unix.Openat(fd, name, flags, 0)
		}
		if err != nil {
			return err
		}
		unix.Close(fd)
		fd = next
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return err
	}
	if st.Mode&07777 != 0700 || st.Uid != uint32(os.Geteuid()) {
		return errors.New("directory must be owned by the current user with mode 0700")
	}
	return nil
}

func openPrivateFile(path string, createLock bool) (*os.File, error) {
	flags := os.O_RDONLY
	if createLock {
		flags = os.O_RDWR | os.O_CREATE
	}
	f, err := os.OpenFile(path, flags|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	var st unix.Stat_t
	if err = unix.Fstat(int(f.Fd()), &st); err == nil &&
		(st.Mode != unix.S_IFREG|0600 || st.Uid != uint32(os.Geteuid()) || st.Nlink != 1) {
		err = errors.New("expected an owned, single-link regular file with mode 0600")
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
func syncDirectory(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
func lockFile(f *os.File) error { return unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB) }
func lockBusy(err error) bool   { return errors.Is(err, unix.EWOULDBLOCK) }
func systemProxyDir() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "netpilot", "desktop-proxy"), err
}

type ownedUnixListener struct {
	*net.UnixListener
	file os.FileInfo
}

func (l *ownedUnixListener) Close() error {
	return errors.Join(l.UnixListener.Close(), removeSameFile(l.Addr().String(), l.file))
}

func unixListener(path string) (net.Listener, error) {
	st, err := os.Lstat(path)
	if err == nil {
		if st.Mode()&os.ModeSocket == 0 || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
			return nil, errors.New("existing IPC path is not an owned socket")
		}
		peer, dialErr := net.DialTimeout("unix", path, 300*time.Millisecond)
		if dialErr == nil {
			peer.Close()
			return nil, errors.New("Unix socket already has a listener")
		}
		if !errors.Is(dialErr, unix.ECONNREFUSED) {
			return nil, dialErr
		}
		if err = removeSameFile(path, st); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	l.SetUnlinkOnClose(false)
	// Pin the socket inode before changing its mode. O_PATH works on sockets.
	fd, err := unix.Open(path, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		l.Close()
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	st, err = f.Stat()
	if err != nil || st.Mode()&os.ModeSocket == 0 {
		l.Close()
		return nil, errors.New("could not identify bound Unix socket")
	}
	owned := &ownedUnixListener{l, st}
	if err := os.Chmod("/proc/self/fd/"+strconv.Itoa(fd), 0600); err != nil {
		owned.Close()
		return nil, err
	}
	return owned, nil
}
func sameUser(c net.Conn) bool { return peerHasUID(c, uint32(os.Geteuid())) }
func peerHasUID(c net.Conn, uid uint32) bool {
	u, ok := c.(*net.UnixConn)
	if !ok {
		return false
	}
	rc, err := u.SyscallConn()
	if err != nil {
		return false
	}
	var cred *unix.Ucred
	err = rc.Control(func(fd uintptr) { cred, _ = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED) })
	return err == nil && cred != nil && cred.Uid == uid
}
func tunAvailable() bool {
	h := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var caps [2]unix.CapUserData
	if unix.Capget(&h, &caps[0]) != nil || caps[0].Effective&(1<<unix.CAP_NET_ADMIN) == 0 {
		return false
	}
	f, err := os.OpenFile("/dev/net/tun", os.O_RDWR, 0)
	if err != nil {
		return false
	}
	f.Close()
	return true
}

type nativeProxy struct{}

func proxyAvailable() bool {
	_, err := exec.LookPath("gsettings")
	desktop := strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP") + ":" + os.Getenv("DESKTOP_SESSION"))
	return err == nil && (strings.Contains(desktop, "gnome") || strings.Contains(desktop, "ubuntu")) && os.Getenv("DBUS_SESSION_BUS_ADDRESS") != ""
}
func (nativeProxy) settings(a *net.TCPAddr) []proxyValue {
	settings := []proxyValue{}
	for _, protocol := range []string{"http", "https", "socks"} {
		k := "org.gnome.system.proxy." + protocol + " "
		settings = append(settings, proxyValue{Key: k + "host", Value: "'127.0.0.1'", Present: true}, proxyValue{Key: k + "port", Value: strconv.Itoa(a.Port), Present: true})
	}
	return append(settings, proxyValue{Key: "org.gnome.system.proxy mode", Value: "'manual'", Present: true})
}
func (nativeProxy) read(ctx context.Context, key string) (proxyValue, error) {
	s, k, ok := strings.Cut(key, " ")
	if !ok {
		return proxyValue{}, errors.New("invalid GNOME proxy setting")
	}
	b, err := exec.CommandContext(ctx, "gsettings", "get", s, k).Output()
	return proxyValue{Key: key, Value: strings.TrimSpace(string(b)), Present: true}, err
}
func (nativeProxy) write(ctx context.Context, v proxyValue) error {
	s, k, _ := strings.Cut(v.Key, " ")
	if err := exec.CommandContext(ctx, "gsettings", "set", s, k, v.Value).Run(); err != nil {
		return err
	}
	actual, err := (nativeProxy{}).read(ctx, v.Key)
	if err == nil && actual != v {
		return errors.New("GNOME did not apply the proxy setting")
	}
	return err
}
func (nativeProxy) notify() error { return nil }

func pickerAvailable() bool {
	_, err := exec.LookPath("zenity")
	return err == nil && (os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "")
}
func pickFile(ctx context.Context) (string, error) {
	b, err := exec.CommandContext(ctx, "zenity", "--file-selection", "--title=Import NetPilot profile").Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return "", nil
	}
	return strings.TrimSuffix(string(b), "\n"), err
}

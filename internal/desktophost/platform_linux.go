//go:build linux && !android

package desktophost

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/metacubex/sing-tun/resolved"
	"github.com/sagernet/netlink"
	"golang.org/x/sys/unix"
)

const ingressAddressInUse = unix.EADDRINUSE

func platformFeatures() []string { return nil }
func platformVersion() string {
	var name unix.Utsname
	if unix.Uname(&name) != nil {
		return "Linux"
	}
	return "Linux " + unix.ByteSliceToString(name.Release[:])
}
func platformDefaultRoutes(links map[int]bool) ([]defaultRoute, error) {
	table, err := netlink.RouteListFiltered(unix.AF_UNSPEC, &netlink.Route{Type: unix.RTN_UNICAST}, netlink.RT_FILTER_TYPE)
	if err != nil {
		return nil, err
	}
	return linuxDefaultRoutes(table, links), nil
}

func linuxDefaultRoutes(table []netlink.Route, links map[int]bool) []defaultRoute {
	var routes []defaultRoute
	for _, r := range table {
		if r.Flags&(unix.RTNH_F_DEAD|unix.RTNH_F_LINKDOWN) != 0 {
			continue
		}
		if r.Dst != nil {
			if bits, _ := r.Dst.Mask.Size(); bits != 0 {
				continue
			}
		}
		add := func(link int, gw net.IP) {
			if !links[link] {
				return
			}
			gateway, ok := netip.AddrFromSlice(gw)
			if !ok { // An on-link default has no gateway attribute.
				gateway = netip.IPv4Unspecified()
				if r.Family == unix.AF_INET6 {
					gateway = netip.IPv6Unspecified()
				}
			}
			routes = append(routes, defaultRoute{link, gateway.Unmap(), uint64(r.Priority)})
		}
		if len(r.MultiPath) == 0 {
			add(r.LinkIndex, r.Gw)
		}
		for _, hop := range r.MultiPath {
			if hop.Flags&(unix.RTNH_F_DEAD|unix.RTNH_F_LINKDOWN) == 0 {
				add(hop.LinkIndex, hop.Gw)
			}
		}
	}
	return routes
}

func platformDNSFacts(servers []string) ([]string, error) {
	if !slices.Contains(servers, "127.0.0.53") && !slices.Contains(servers, "127.0.0.54") {
		return servers, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	var upstream []resolvedUpstream
	// This background observation can also run while resolved is stopped.
	conn, err := dbus.ConnectSystemBus(dbus.WithContext(ctx))
	if err == nil {
		defer conn.Close()
		manager := conn.Object(resolved.Service, resolved.Path)
		call := manager.CallWithContext(ctx, properties+".Get", dbus.FlagNoAutoStart, resolved.Manager, "DNSEx")
		if call.Store(&upstream) != nil {
			upstream = nil
		}
	}
	return resolvedDNSFacts(servers, upstream, "/run/systemd/resolve/resolv.conf")
}

type resolvedUpstream struct {
	Index   int32
	Family  int32
	Address []byte
	Port    uint16
	Name    string
}

func resolvedDNSFacts(stub []string, upstream []resolvedUpstream, fallback string) ([]string, error) {
	byLink := make(map[int32][]string)
	for _, dns := range upstream {
		ip, ok := netip.AddrFromSlice(dns.Address)
		if !ok || (ip.Is4() && dns.Family != unix.AF_INET) || (ip.Is6() && dns.Family != unix.AF_INET6) {
			continue
		}
		server := ip.String()
		if dns.Port != 0 {
			server = netip.AddrPortFrom(ip, dns.Port).String()
		}
		if dns.Name != "" {
			server += "#" + dns.Name
		}
		byLink[dns.Index] = append(byLink[dns.Index], server)
	}
	var links []string
	for index, servers := range byLink {
		label := "Global"
		if index > 0 {
			label = "Link " + strconv.Itoa(int(index))
			if link, err := net.InterfaceByIndex(int(index)); err == nil {
				label += " (" + link.Name + ")"
			}
		}
		links = append(links, label+": "+strings.Join(servers, " "))
	}
	if len(links) != 0 {
		slices.Sort(links)
		return append(slices.Clone(stub), links...), nil
	}
	f, err := os.OpenFile(fallback, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("invalid systemd-resolved upstream file")
	}
	data, err := readLimited(f, 64<<10)
	if err != nil {
		return nil, err
	}
	var addresses []string
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "nameserver" {
			if ip, err := netip.ParseAddr(fields[1]); err == nil && !slices.Contains(stub, ip.String()) {
				addresses = append(addresses, ip.String())
			}
		}
	}
	if len(addresses) == 0 {
		return nil, errors.New("no observed systemd-resolved upstream DNS")
	}
	return append(slices.Clone(stub), addresses...), nil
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

type privateDir struct{ *os.File }

func (d *privateDir) entries() ([]os.DirEntry, error) { return d.ReadDir(-1) }

func privateDirectory(path string) error {
	dir, err := openPrivateDir(path, true)
	if err != nil {
		return err
	}
	return dir.Close()
}

func openPrivateDir(path string, create bool) (*privateDir, error) {
	return openDesktopDir(path, create, privateStateDir)
}

type desktopDirectory uint8

const (
	privateStateDir desktopDirectory = iota
	loginConfigDir
	loginExecutableDir
)

// Walk from the root using pinned, no-follow directories. System installs
// may be root-owned and XDG autostart directories may be world-readable.
func openDesktopDir(path string, create bool, kind desktopDirectory) (*privateDir, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	const flags = unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC
	fd, err := unix.Open("/", flags|unix.O_PATH, 0)
	if err != nil {
		return nil, err
	}
	defer func() {
		if fd >= 0 {
			unix.Close(fd)
		}
	}()
	uid := uint32(os.Geteuid())
	parts := strings.FieldsFunc(path, func(r rune) bool { return r == '/' })
	var st unix.Stat_t
	privateAncestor := false
	for i := 0; ; i++ {
		if err := unix.Fstat(fd, &st); err != nil {
			return nil, err
		}
		// A directory owner can change its mode. Sticky shared parents (e.g.
		// /tmp) protect only entries owned by a trusted user. The next fstat
		// checks that owner on the opened child, including the private leaf.
		// User-local toolchains can be group-writable below an owner-only
		// search boundary. Keep rejecting world-writable install directories.
		privateInstall := kind == loginExecutableDir && privateAncestor && st.Mode&0002 == 0
		if (st.Uid != 0 && st.Uid != uid) || (st.Mode&0022 != 0 && st.Mode&unix.S_ISVTX == 0 && !privateInstall) {
			return nil, errors.New("desktop directory has a replaceable ancestor: " + path)
		}
		if i == len(parts) {
			break
		}
		privateAncestor = privateAncestor || st.Mode&0011 == 0
		name := parts[i]
		openFlags := flags | unix.O_PATH
		if i == len(parts)-1 && kind != loginExecutableDir {
			openFlags = flags | unix.O_RDONLY // also used for fsync after publication
		}
		next, err := unix.Openat(fd, name, openFlags, 0)
		if create && errors.Is(err, unix.ENOENT) {
			if err = unix.Mkdirat(fd, name, 0700); err != nil && !errors.Is(err, unix.EEXIST) {
				return nil, err
			}
			next, err = unix.Openat(fd, name, openFlags, 0)
		}
		if err != nil {
			return nil, err
		}
		unix.Close(fd)
		fd = next
	}
	if kind == privateStateDir && st.Mode&07777 != 0700 {
		return nil, errors.New("directory must be owned by the current user with mode 0700")
	}
	if kind != loginExecutableDir && (st.Uid != uid || st.Mode&0022 != 0) {
		return nil, errors.New("expected an owned directory writable only by the current user")
	}
	dir := &privateDir{os.NewFile(uintptr(fd), path)}
	fd = -1
	return dir, nil
}

func (d *privateDir) open(name string, flags int) (*os.File, error) {
	fd, err := unix.Openat(int(d.Fd()), name, flags|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), filepath.Join(d.Name(), name)), nil
}
func (d *privateDir) temp() (*os.File, error) {
	return d.open(".pending-"+randomHex(16), unix.O_RDWR|unix.O_CREAT|unix.O_EXCL)
}
func (d *privateDir) replace(from, to string) error {
	return unix.Renameat(int(d.Fd()), from, int(d.Fd()), to)
}
func (d *privateDir) remove(name string) error { return unix.Unlinkat(int(d.Fd()), name, 0) }
func (d *privateDir) sync() error              { return d.Sync() }
func (d *privateDir) lstat(name string) (os.FileInfo, error) {
	f, err := d.open(name, unix.O_PATH)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.Stat()
}

func (dir *privateDir) openPrivate(name string, createLock bool) (*os.File, error) {
	flags := unix.O_RDONLY
	if createLock {
		flags = unix.O_RDWR | unix.O_CREAT
	}
	return dir.openUserFile(name, flags, true)
}

func (dir *privateDir) openUserFile(name string, flags int, requirePrivate bool) (*os.File, error) {
	f, err := dir.open(name, flags|unix.O_NONBLOCK)
	if err != nil {
		return nil, err
	}
	var st unix.Stat_t
	if err = unix.Fstat(int(f.Fd()), &st); err == nil &&
		(st.Mode&unix.S_IFMT != unix.S_IFREG || st.Mode&0022 != 0 || st.Uid != uint32(os.Geteuid()) || st.Nlink != 1 ||
			(requirePrivate && st.Mode&07777 != 0600)) {
		err = errors.New("unsafe desktop file type, ownership, links or permissions")
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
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
	dir  *privateDir
	addr *net.UnixAddr
}

func (l *ownedUnixListener) Addr() net.Addr { return l.addr }

func (l *ownedUnixListener) Close() error {
	return errors.Join(l.UnixListener.Close(), l.dir.removeSame(filepath.Base(l.addr.Name), l.file), l.dir.Close())
}

func unixListener(path string) (net.Listener, error) {
	if len(path) >= len(unix.RawSockaddrUnix{}.Path) {
		return nil, errors.New("desktop socket path exceeds the Unix address limit")
	}
	dir, err := openPrivateDir(filepath.Dir(path), false)
	if err != nil {
		return nil, err
	}
	keep := false
	defer func() {
		if !keep {
			dir.Close()
		}
	}()
	name := filepath.Base(path)
	// Linux has no bindat. Bind and inspect the socket through the pinned
	// directory, while advertising its ordinary pathname to other processes.
	bindPath := filepath.Join("/proc/self/fd", strconv.FormatUint(uint64(dir.Fd()), 10), name)
	st, err := dir.lstat(name)
	if err == nil {
		if st.Mode()&os.ModeSocket == 0 || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
			return nil, errors.New("existing IPC path is not an owned socket")
		}
		peer, dialErr := net.DialTimeout("unix", bindPath, 300*time.Millisecond)
		if dialErr == nil {
			peer.Close()
			return nil, errors.New("Unix socket already has a listener")
		}
		if !errors.Is(dialErr, unix.ECONNREFUSED) {
			return nil, dialErr
		}
		if err = dir.removeSame(name, st); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: bindPath, Net: "unix"})
	if err != nil {
		return nil, err
	}
	l.SetUnlinkOnClose(false)
	// Pin the socket inode before changing its mode. O_PATH works on sockets.
	f, err := dir.open(name, unix.O_PATH)
	if err != nil {
		l.Close()
		return nil, err
	}
	defer f.Close()
	st, err = f.Stat()
	if err != nil || st.Mode()&os.ModeSocket == 0 {
		l.Close()
		return nil, errors.New("could not identify bound Unix socket")
	}
	owned := &ownedUnixListener{l, st, dir, &net.UnixAddr{Name: path, Net: "unix"}}
	keep = true
	if err := os.Chmod("/proc/self/fd/"+strconv.FormatUint(uint64(f.Fd()), 10), 0600); err != nil {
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
func (nativeTun) Readiness() tunCapability {
	fd, openErr := unix.Open("/dev/net/tun", unix.O_RDWR|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if openErr != nil && !errors.Is(openErr, os.ErrPermission) {
		return tunCapability{TUNReason: "device_unavailable"}
	}
	if openErr == nil {
		defer unix.Close(fd)
		flags, err := unix.IoctlGetInt(fd, unix.TUNGETFEATURES)
		if err != nil || flags&unix.IFF_TUN == 0 {
			return tunCapability{TUNReason: "device_unavailable"}
		}
	}
	h := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var caps [2]unix.CapUserData
	if unix.Capget(&h, &caps[0]) != nil {
		return tunCapability{TUNReason: "probe_failed"}
	}
	if caps[0].Effective&(1<<unix.CAP_NET_ADMIN) == 0 {
		return tunCapability{TUNReason: "requires_elevation"}
	}
	// A second setcap cannot grant access to a restricted device node.
	if openErr != nil {
		return tunCapability{TUNReason: "device_unavailable"}
	}
	return tunCapability{TUNAvailable: true, TUNReason: "ready"}
}

type nativeProxy struct{}

// gsettings prints typed GVariant literals. Retain quotes and escapes verbatim
// so an empty string, a boolean and a number each round-trip in their OS type.
const gsettingsString = `(?:'(?:[^'\\\r\n]|\\.)*'|"(?:[^"\\\r\n]|\\.)*")`

var gsettingsScalar = regexp.MustCompile("^(?:" + gsettingsString + "|-?[0-9]+|true|false)$")
var gsettingsStringArray = regexp.MustCompile(`^(?:@as )?\[(?:` + gsettingsString + `(?:, ` + gsettingsString + `)*)?\]$`)

func validGSettingsValue(key, value string) bool {
	if key == gnomeIgnoreHostsKey {
		return gsettingsStringArray.MatchString(value)
	}
	return gsettingsScalar.MatchString(value)
}

func desktopProxyBackend() (proxyBackend, bool) {
	desktop := strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP") + ":" + os.Getenv("DESKTOP_SESSION"))
	bus := os.Getenv("DBUS_SESSION_BUS_ADDRESS") != ""
	if strings.Contains(desktop, "kde") || strings.Contains(desktop, "plasma") {
		kde, ok := findKDEProxy()
		return kde, ok && bus
	}
	sessions := strings.FieldsFunc(desktop, func(r rune) bool { return strings.ContainsRune(":/_-", r) })
	if !bus || !slices.ContainsFunc(sessions, func(name string) bool {
		switch name {
		case "gnome", "ubuntu", "cinnamon", "mate", "xfce", "xfce4", "budgie", "pantheon", "unity":
			return true
		}
		return false
	}) {
		return nativeProxy{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := (nativeProxy{}).read(ctx, gnomeModeKey)
	if err != nil {
		return nativeProxy{}, false
	}
	writable, err := exec.CommandContext(ctx, "gsettings", "writable", "org.gnome.system.proxy", "mode").Output()
	return nativeProxy{}, err == nil && strings.TrimSpace(string(writable)) == "true"
}
func (nativeProxy) settings(a *net.TCPAddr) []proxyValue {
	settings := []proxyValue{}
	for _, protocol := range []string{"http", "https", "socks"} {
		k := "org.gnome.system.proxy." + protocol + " "
		settings = append(settings, proxyValue{Key: k + "host", Value: "'127.0.0.1'", Present: true}, proxyValue{Key: k + "port", Value: strconv.Itoa(a.Port), Present: true})
	}
	return append(settings,
		proxyValue{Key: gnomeIgnoreHostsKey, Value: "['localhost', '127.0.0.0/8', '::1', '10.0.0.0/8', '172.16.0.0/12', '192.168.0.0/16']", Present: true},
		proxyValue{Key: gnomeModeKey, Value: "'manual'", Present: true})
}
func (nativeProxy) read(ctx context.Context, key string) (proxyValue, error) {
	s, k, ok := strings.Cut(key, " ")
	if !ok {
		return proxyValue{}, errors.New("invalid GNOME proxy setting")
	}
	b, err := exec.CommandContext(ctx, "gsettings", "get", s, k).CombinedOutput()
	if err != nil {
		return proxyValue{}, err
	}
	// Keep the GVariant literal, including quotes and escapes, for an exact
	// gsettings set round trip. A schema default alone is never a user value.
	value := strings.TrimSuffix(string(b), "\n")
	if !validGSettingsValue(key, value) {
		return proxyValue{}, errors.New("invalid gsettings value")
	}
	present, err := gnomeUserValuePresent(ctx, s, k, value)
	if err != nil || (!present && key != gnomeIgnoreHostsKey) {
		return proxyValue{Key: key}, err
	}
	// Keep the effective bypasses even when reset will restore inheritance.
	return proxyValue{Key: key, Value: value, Present: present}, nil
}
func (nativeProxy) write(ctx context.Context, v proxyValue) error {
	s, k, _ := strings.Cut(v.Key, " ")
	args := []string{"reset", s, k}
	if v.Present {
		if !validGSettingsValue(v.Key, v.Value) {
			return errors.New("invalid gsettings value")
		}
		args = []string{"set", s, k, v.Value}
	}
	return exec.CommandContext(ctx, "gsettings", args...).Run()
}
func (nativeProxy) notify() error { return nil }

func pickerAvailable() bool {
	_, zenity := exec.LookPath("zenity")
	_, kdialog := exec.LookPath("kdialog")
	return (zenity == nil || kdialog == nil) && (os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "")
}
func pickFile(ctx context.Context) (string, error) {
	cmd := exec.CommandContext(ctx, "zenity", "--file-selection", "--title=NetPilot",
		"--file-filter=YAML (*.yaml *.yml) | *.yaml *.yml", "--file-filter=All files | *")
	if errors.Is(cmd.Err, exec.ErrNotFound) {
		cmd = exec.CommandContext(ctx, "kdialog", "--getopenfilename", "", "*.yaml *.yml|YAML profiles\n*|All files", "--title", "NetPilot")
	}
	b, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return "", nil
	}
	return strings.TrimSuffix(string(b), "\n"), err
}

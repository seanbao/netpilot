//go:build linux && !android

package desktophost

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"github.com/sagernet/netlink"
	"golang.org/x/sys/unix"
	"net"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	quic "github.com/metacubex/quic-go"
	tls "github.com/metacubex/tls"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
)

func TestUnixPeerAndMode(t *testing.T) {
	o := isolated(t)
	s := startTest(t, o)
	r := s.Ready()
	for path, mode := range map[string]os.FileMode{r.Address: 0600, o.RuntimeDir: 0700} {
		st, err := os.Stat(path)
		if err != nil || st.Mode().Perm() != mode {
			t.Fatalf("incorrect mode for %s", path)
		}
	}
	c := connect(t, r, 'C')
	if !sameUser(c) {
		t.Fatal("SO_PEERCRED did not identify daemon owner")
	}
	result(t, c, request(t, 214, &pb.TunnelStatusRequest{}))
	// TCP needs the separate bearer handshake.
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	tcp, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()
	if sameUser(tcp) {
		t.Fatal("accepted TCP as a Unix peer")
	}
	if peerHasUID(c, uint32(os.Geteuid())+1) {
		t.Fatal("accepted a foreign UID")
	}
}

func TestPrivateIPCPaths(t *testing.T) {
	dir := privateTestDir(t)
	link := filepath.Join(dir, "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{link, filepath.Join(link, "run")} {
		if err := privateDirectory(path); err == nil {
			t.Fatal("accepted linked runtime directory")
		}
	}
	if _, err := unixListener(link); err == nil {
		t.Fatal("accepted linked socket")
	}
	token := strings.Repeat("a", 64)
	if _, err := writeToken(link, token); err == nil {
		t.Fatal("accepted linked token")
	}
	if err := os.Symlink(link, filepath.Join(dir, ".desktop.lock")); err != nil {
		t.Fatal(err)
	}
	if f, err := lockDirectory(dir); err == nil {
		f.Close()
		t.Fatal("accepted linked lock")
	}
	path := filepath.Join(dir, "old.token")
	if err := os.WriteFile(path, []byte(token+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := writeToken(path, token); err == nil {
		t.Fatal("accepted non-private token")
	}
}

func TestUnixSocketOwnershipAndCleanup(t *testing.T) {
	path := filepath.Join(privateTestDir(t), "control.sock")
	old, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	old.SetUnlinkOnClose(false)
	defer old.Close()
	if _, err := unixListener(path); err == nil {
		t.Fatal("replaced a live listener")
	}
	old.Close()
	current, err := unixListener(path)
	if err != nil {
		t.Fatalf("could not reclaim the dead socket: %v", err)
	}
	if err := os.Rename(path, path+".moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := current.Close(); err == nil {
		t.Fatal("socket replacement was not detected")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "replacement" {
		t.Fatal("shutdown removed a replacement")
	}
}

// Exercise the built executable, its real signal handler and the gsettings
// CLI. GLib's isolated keyfile backend prevents changes to the user's desktop.
func TestDaemonSignalAndCrashRecovery(t *testing.T) {
	if _, err := exec.LookPath("gsettings"); err != nil {
		t.Skip("gsettings is unavailable")
	}
	o := isolated(t)
	base := filepath.Dir(o.DataDir)
	binary := filepath.Join(base, "desktopd")
	build := exec.Command("go", "build", "-o", binary, "./cmd/netpilot-desktopd")
	build.Dir = "../.."
	if b, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build daemon: %v %s", err, b)
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "gsettings"))
	t.Setenv("GSETTINGS_BACKEND", "keyfile")
	t.Setenv("XDG_CURRENT_DESKTOP", "GNOME")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+filepath.Join(base, "unused"))
	setting := func(op, schema, key string, args ...string) string {
		t.Helper()
		cmd := exec.Command("gsettings", append([]string{op, schema, key}, args...)...)
		data, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("gsettings: %s %v", data, err)
		}
		return strings.TrimSpace(string(data))
	}
	const schema = "org.gnome.system.proxy"
	setting("set", schema, "mode", "'auto'")
	setting("set", schema+".http", "host", "'original.invalid'")
	setting("set", schema+".http", "port", "4128")
	// Trust a localhost-only fixture CA in the child process.
	fixture := httptest.NewTLSServer(nil)
	cert := fixture.TLS.Certificates[0]
	fixture.Close()
	roots := filepath.Join(base, "fixture-roots.pem")
	if err := os.WriteFile(roots, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]}), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SSL_CERT_FILE", roots)
	endpoint, err := quic.ListenAddr("127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{{Certificate: cert.Certificate, PrivateKey: cert.PrivateKey}}, NextProtos: []string{"h3"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer endpoint.Close()
	var log bytes.Buffer
	launch := func(tcp bool) (*exec.Cmd, Ready) {
		t.Helper()
		args := []string{"--data-dir", o.DataDir, "--runtime-dir", o.RuntimeDir, "--print-ready-json", "--system-proxy"}
		if tcp {
			args = append(args, "--listen", "127.0.0.1:0")
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		t.Cleanup(cancel)
		cmd := exec.CommandContext(ctx, binary, args...)
		cmd.Stderr = &log
		pipe, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err = cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if cmd.ProcessState == nil {
				cmd.Process.Kill()
				cmd.Wait()
			}
		})
		line, err := bufio.NewReader(pipe).ReadBytes('\n')
		var ready Ready
		if err != nil || json.Unmarshal(line, &ready) != nil {
			cmd.Process.Kill()
			cmd.Wait()
			t.Fatalf("missing ready: %q %v %s", line, err, log.String())
		}
		return cmd, ready
	}
	waitSignal := func(cmd *exec.Cmd, sig os.Signal) {
		t.Helper()
		if err := cmd.Process.Signal(sig); err != nil {
			t.Fatal(err)
		}
		err := cmd.Wait()
		if sig == syscall.SIGTERM && err != nil {
			t.Fatalf("SIGTERM: %v %s", err, log.String())
		}
	}
	restored := func() {
		t.Helper()
		inherited, err := (nativeProxy{}).read(t.Context(), schema+".https host")
		if err != nil || inherited.Present {
			t.Fatalf("inherited HTTPS host became a user override: %+v, %v", inherited, err)
		}
		if mode := setting("get", schema, "mode"); mode != "'auto'" || setting("get", schema+".http", "host") != "'original.invalid'" || setting("get", schema+".http", "port") != "4128" {
			t.Fatalf("did not restore GNOME settings, mode %s", mode)
		}
	}
	start, ready := launch(true)
	c := connect(t, ready, 'C')
	id := saveProfile(t, c)
	status := startProfile(t, c, id)
	if _, err := observeNetwork(); err == nil {
		verifyQUIC(t, c, id, uint32(endpoint.Addr().(*net.UDPAddr).Port), true)
	}
	events := connect(t, ready, 'E')
	mixed := nextEvent(t, events, true).Mixed
	if setting("get", schema, "mode") != "'manual'" || setting("get", schema+".http", "host") != "'127.0.0.1'" {
		t.Fatal("GNOME manual proxy not applied")
	}
	// Change one setting independently while the daemon owns the others.
	userPort := "49321"
	if strings.HasSuffix(mixed, ":"+userPort) {
		userPort = "49322"
	}
	setting("set", schema+".socks", "port", userPort)
	stopProfile(t, c, status)
	restored()
	if setting("get", schema+".socks", "port") != userPort {
		t.Fatal("OP213 overwrote a concurrent user preference")
	}
	if leaked, err := net.DialTimeout("tcp", mixed, 300*time.Millisecond); err == nil {
		leaked.Close()
		t.Fatal("OP213 retained the previous GNOME proxy listener")
	}
	startProfile(t, c, id)
	mixed = nextEvent(t, connect(t, ready, 'E'), true).Mixed
	waitSignal(start, syscall.SIGTERM)
	restored()
	if _, err := os.Stat(ready.TokenFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("SIGTERM retained IPC token")
	}
	if c, err := net.DialTimeout("tcp", mixed, 300*time.Millisecond); err == nil {
		c.Close()
		t.Fatal("SIGTERM retained mixed port")
	}
	crash, r := launch(false)
	c = connect(t, r, 'C')
	startProfile(t, c, id)
	waitSignal(crash, syscall.SIGKILL)
	if setting("get", schema, "mode") != "'manual'" {
		t.Fatal("missing crash recovery fixture")
	}
	// The system proxy journal belongs to the login account. A successor
	// using an isolated Core database must also be able to recover it.
	o.DataDir = filepath.Join(base, "second-data")
	recover, r := launch(false)
	restored()
	c = connect(t, r, 'C')
	if result(t, c, request(t, 214, &pb.TunnelStatusRequest{})).GetGetTunnelStatus().Runtime.GetIngressActive() {
		t.Fatal("crash recovery reported an active listener")
	}
	waitSignal(recover, syscall.SIGTERM)
	if _, err := os.Stat(r.Address); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(fmt.Errorf("SIGTERM retained Unix socket: %w", err))
	}
}

func TestPrivateDirectoryAncestorsAndPinnedPublication(t *testing.T) {
	base := privateTestDir(t)
	parent := filepath.Join(base, "shared")
	child := filepath.Join(parent, "private")
	if err := privateDirectory(child); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []os.FileMode{0777, 0770} {
		if err := os.Chmod(parent, mode); err != nil {
			t.Fatal(err)
		}
		if _, err := lockDirectory(child); err == nil {
			t.Fatal("lock admitted a replaceable ancestor")
		}
		if err := atomicPrivateWrite(filepath.Join(child, "state"), []byte("test")); err == nil {
			t.Fatal("publication admitted a replaceable ancestor")
		}
	}
	if err := os.Chmod(parent, os.ModeSticky|0777); err != nil {
		t.Fatal(err)
	}
	dir, err := openPrivateDir(child, false)
	if err != nil {
		t.Fatal("trusted sticky parent rejected", err)
	}
	defer dir.Close()
	moved := child + "-original"
	if err := os.Rename(child, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	info, err := dir.publish("state", []byte("original"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(child, "state")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("publication followed the replacement parent", err)
	}
	if err := os.WriteFile(filepath.Join(child, "state"), []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := dir.removeSame("state", info); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(child, "state")); err != nil || string(data) != "replacement" {
		t.Fatal("cleanup followed the replacement parent", err)
	}
}

func TestLinuxDefaultRoutesAndResolvedUpstreams(t *testing.T) {
	_, prefix, _ := net.ParseCIDR("192.0.2.0/24")
	table := []netlink.Route{
		{Family: unix.AF_INET, LinkIndex: 2, Gw: net.ParseIP("192.0.2.1"), Priority: 10},
		{Family: unix.AF_INET, LinkIndex: 2, Dst: prefix},
		{Family: unix.AF_INET6, MultiPath: []*netlink.NexthopInfo{{LinkIndex: 3, Gw: net.ParseIP("fe80::1")}, {LinkIndex: 4, Flags: unix.RTNH_F_DEAD}}},
		{Family: unix.AF_INET6, LinkIndex: 4},
		{Family: unix.AF_INET, LinkIndex: 99},
	}
	routes := linuxDefaultRoutes(table, map[int]bool{2: true, 3: true, 4: true})
	want := []defaultRoute{{2, netip.MustParseAddr("192.0.2.1"), 10}, {3, netip.MustParseAddr("fe80::1"), 0}, {4, netip.IPv6Unspecified(), 0}}
	if !slices.Equal(routes, want) {
		t.Fatalf("wrong default next hops: %v", routes)
	}
	stub := []string{"127.0.0.53"}
	fallback := filepath.Join(t.TempDir(), "resolv.conf")
	sig := func(links []resolvedUpstream) string {
		t.Helper()
		servers, err := resolvedDNSFacts(stub, links, fallback)
		if err != nil {
			t.Fatal(err)
		}
		return observedDesktopSample(t, []underlayAddress{{2, "eth0", netip.MustParsePrefix("192.0.2.10/24")}}, routes, servers).signature
	}
	initial := []resolvedUpstream{
		{Index: 2, Family: unix.AF_INET, Address: []byte{192, 0, 2, 53}},
		{Index: 3, Family: unix.AF_INET6, Address: netip.MustParseAddr("2001:db8::53").AsSlice()},
	}
	changedIP, changedLink := slices.Clone(initial), slices.Clone(initial)
	changedIP[0].Address = []byte{192, 0, 2, 54}
	changedLink[0].Index = 4
	if sig(initial) == sig(changedIP) || sig(initial) == sig(changedLink) {
		t.Fatal("stub masked upstream or link change")
	}
	if _, err := resolvedDNSFacts(stub, nil, fallback); err == nil {
		t.Fatal("asserted a DNS identity with no observable upstream")
	}
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(fallback, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("nameserver 192.0.2.53\n")
	old := sig(nil)
	write("# DHCP update\nnameserver 2001:db8::53\n")
	if sig(nil) == old {
		t.Fatal("fallback missed upstream change")
	}
}

func TestElevationRestoresProxyUntilSuccessorBinds(t *testing.T) {
	o := isolated(t)
	t.Setenv("XDG_CONFIG_HOME", privateTestDir(t))
	t.Setenv("XDG_CURRENT_DESKTOP", "GNOME")
	t.Setenv("GSETTINGS_BACKEND", "keyfile")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+filepath.Join(o.DataDir, "unused"))
	o.SystemProxy = true
	old := startTest(t, o)
	control := connect(t, old.Ready(), 'C')
	profile := saveProfile(t, control)
	startProfile(t, control, profile)
	before, _ := old.host.event()
	journal := old.host.engine.proxy.journal
	bytes, err := os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	assertProxy := func() {
		t.Helper()
		record, err := os.ReadFile(journal)
		if err != nil || string(record) != string(bytes) {
			t.Fatal("proxy recovery journal changed", err)
		}
		mode, err := (nativeProxy{}).read(t.Context(), "org.gnome.system.proxy mode")
		if err != nil || !mode.Present || mode.Value != "'manual'" {
			t.Fatal("proxy ceased to be manual", mode, err)
		}
	}
	for _, phase := range []elevationPhase{elevationPrepared, elevationAcknowledged} {
		if err := old.host.prepareElevation(t.Context(), before.Owner, phase); err != nil {
			t.Fatal(err)
		}
	}
	assertProxy()
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	if mode, err := (nativeProxy{}).read(t.Context(), gnomeModeKey); err != nil || mode.Present {
		t.Fatal("proxy still active before successor startup", mode, err)
	}
	// A failed successor cannot repoint the OS before it owns the port.
	blocked, err := net.Listen("tcp4", before.Mixed)
	if err != nil {
		t.Fatal(err)
	}
	o.ResumeSession, o.SystemProxy = true, false
	failed, startErr := Start(o)
	blocked.Close()
	if startErr == nil {
		failed.Close()
		t.Fatal("resumed without owning the original port")
	}
	if _, err := os.Stat(journal); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("failed bind retained the proxy journal", err)
	}
	if mode, err := (nativeProxy{}).read(t.Context(), "org.gnome.system.proxy mode"); err != nil || mode.Present {
		t.Fatal("failed bind did not restore the original mode", mode, err)
	}
	replacement := startTest(t, o)
	after, _ := replacement.host.event()
	if after.Mixed != before.Mixed || !after.SystemProxy || replacement.host.engine.profile != profile {
		t.Fatal(after)
	}
	assertProxy()
	// Transfer the recovered session once more with the port available.
	// Pin the file so we can recognize the successor's fresh journal.
	original, err := os.Open(journal)
	if err != nil {
		t.Fatal(err)
	}
	defer original.Close()
	originalInfo, err := original.Stat()
	if err != nil {
		t.Fatal(err)
	}
	for _, phase := range []elevationPhase{elevationPrepared, elevationAcknowledged} {
		if err := replacement.host.prepareElevation(t.Context(), after.Owner, phase); err != nil {
			t.Fatal(err)
		}
	}
	if err := replacement.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(journal); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("outgoing journal still active", err)
	}
	next := startTest(t, o)
	adopted, err := os.Stat(journal)
	if err != nil || os.SameFile(originalInfo, adopted) {
		t.Fatal("successor did not start a fresh proxy journal", err)
	}
	assertProxy()
	if err := next.Close(); err != nil {
		t.Fatal(err)
	}
	mode, err := (nativeProxy{}).read(t.Context(), "org.gnome.system.proxy mode")
	if mode.Present || err != nil {
		t.Fatal("final shutdown lost the original proxy setting", mode, err)
	}
}

func TestGNOMEProxyRestoresUserValuePresence(t *testing.T) {
	dir := privateTestDir(t)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("GSETTINGS_BACKEND", "keyfile")
	backend := nativeProxy{}
	p := systemProxy{backend: backend, journal: filepath.Join(dir, "system-proxy.json")}
	// A user may explicitly pin the schema default. It must remain explicit,
	// whereas an initially inherited mode must follow future admin defaults.
	const mode = "org.gnome.system.proxy mode"
	pinned := proxyValue{Key: "org.gnome.system.proxy.http host", Value: "''", Present: true}
	ctx := t.Context()
	if err := p.writeVerified(ctx, pinned); err != nil {
		t.Fatal(err)
	}
	if v, err := backend.read(ctx, mode); err != nil || v.Present {
		t.Fatal(v, err)
	}
	if err := p.enable(ctx, &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 7890}); err != nil {
		t.Fatal(err)
	}
	if err := p.restore(); err != nil {
		t.Fatal(err)
	}
	if v, err := backend.read(ctx, mode); err != nil || v.Present {
		t.Fatal("mode became a user override", v, err)
	}
	if v, err := backend.read(ctx, pinned.Key); err != nil || v != pinned {
		t.Fatal("lost explicitly pinned default", v, err)
	}
}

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
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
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
		if mode := setting("get", schema, "mode"); mode != "'auto'" || setting("get", schema+".http", "host") != "'original.invalid'" || setting("get", schema+".http", "port") != "4128" {
			t.Fatalf("did not restore GNOME settings, mode %s", mode)
		}
	}
	start, ready := launch(true)
	c := connect(t, ready, 'C')
	id := saveProfile(t, c)
	status := startProfile(t, c, id)
	if _, _, _, err := observeNetwork(); err == nil {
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

//go:build !windows

package mihomo

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter/inbound"
	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/listener/auth"
	LC "github.com/metacubex/mihomo/listener/config"
	"github.com/metacubex/mihomo/listener/mixed"
	"github.com/metacubex/mihomo/transport/socks5"
	"github.com/metacubex/mihomo/tunnel"
)

// The transport remains loopback-only. Supply a LAN peer identity at Accept
// so admission and forwarding can run on hosts without a physical LAN.
type lanTestListener struct{ net.Listener }
type lanTestPeer struct{ net.Conn }

func (lanTestPeer) RemoteAddr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(192, 168, 1, 42), Port: 53123}
}

func (l lanTestListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return lanTestPeer{conn}, nil
}

func TestLanProxyRejectsNonPrivatePeersBeforeTracking(t *testing.T) {
	for _, ip := range []string{"8.8.8.8", "127.0.0.1", "100.64.0.1", "169.254.1.1", "fd00::1", "::1"} {
		if privateLanProxyPeer(&net.TCPAddr{IP: net.ParseIP(ip)}) {
			t.Fatalf("admitted %s", ip)
		}
	}
	raw, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	socket := &lanProxySocket{Listener: raw, clients: make(map[*lanProxyClient]struct{}), slots: make(chan struct{}, 1), closed: make(chan struct{})}
	defer socket.Close()
	client := dialLanProxyTest(t, raw.Addr().String())
	defer client.Close()
	if c, err := socket.Accept(); err == nil || c != nil || len(socket.slots) != 0 || len(socket.clients) != 0 {
		t.Fatal("public admission path retained a non-private client")
	}
}

func TestLanProxyBindValidation(t *testing.T) {
	for _, ip := range []string{
		"0.0.0.0", "127.0.0.1", "8.8.8.8", "100.64.0.1", "172.32.0.1",
		"224.0.0.1", "192.168.0.256", "localhost", "::ffff:192.168.1.2", "fe80::1", "",
	} {
		if endpoint, err := StartLanProxy(0, ip, 0); endpoint != nil || err == nil || errors.Is(err, errLanProxySession) {
			t.Errorf("%q passed address validation: %+v, %v", ip, endpoint, err)
		}
	}
	for _, ip := range []string{"10.0.0.2", "172.16.0.2", "172.31.0.2", "192.168.1.2", "169.254.0.2"} {
		_, err := StartLanProxy(0, ip, 0)
		if !errors.Is(err, errLanProxySession) {
			t.Errorf("%q failed address validation: %v", ip, err)
		}
	}
	for _, port := range []int32{-1, 65536} {
		if _, err := StartLanProxy(0, "192.168.1.2", port); err == nil || errors.Is(err, errLanProxySession) {
			t.Errorf("invalid preferred port %d was accepted: %v", port, err)
		}
	}
}

func TestLanProxyMixedUsesLiveTunnelAndRetiresWithTun(t *testing.T) {
	originalListen := listenLanProxy
	listenLanProxy = func(network, addr string) (net.Listener, error) {
		l, err := originalListen(network, addr)
		return lanTestListener{l}, err
	}
	t.Cleanup(func() { listenLanProxy = originalListen })
	if err := Init(t.TempDir(), t.TempDir(), testPlatform{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := Shutdown(); err != nil {
			t.Error(err)
		}
	})
	controllerPort, err := AvailablePort()
	if err != nil {
		t.Fatal(err)
	}
	if err := LoadConfig(fmt.Sprintf(`
external-controller: 127.0.0.1:%d
secret: test-lan-controller-secret
mixed-port: 0
netpilot-android-owner-rules: true
find-process-mode: strict
hosts:
  controller-alias.lan.test: 127.0.0.1
proxies:
  - {name: lan-fixture, type: direct}
sub-rules:
  remote:
    - UID,12345,REJECT
    - MATCH,lan-fixture
rules:
  - PROCESS-NAME,com.example.local,REJECT
  - UID,12345,REJECT
  - NOT,((UID,12345)),REJECT
  - SUB-RULE,(DOMAIN,nested.lan.test),remote
  - DOMAIN,nested.lan.test,REJECT
  - DOMAIN,rejected.lan.test,REJECT
  - DOMAIN,controller-alias.lan.test,DIRECT
  - MATCH,lan-fixture
`, controllerPort)); err != nil {
		t.Fatal(err)
	}
	upstreamClosed := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/echo" {
			body, err := io.ReadAll(req.Body)
			if err != nil {
				http.Error(w, "incomplete test request", http.StatusBadRequest)
				return
			}
			_, _ = w.Write(body)
			return
		}
		if req.URL.Path == "/hold" {
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			<-req.Context().Done()
			close(upstreamClosed)
			return
		}
		_, _ = io.WriteString(w, "via-live-rule")
	}))
	defer upstream.Close()
	proxies := maps.Clone(tunnel.Proxies())
	proxies["lan-fixture"] = &lanProxyTestOutbound{
		Proxy: proxies["lan-fixture"], upstream: upstream.Listener.Addr().String(),
	}
	tunnel.UpdateProxies(proxies, tunnel.Providers())

	readEnd, writeEnd, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer readEnd.Close()
	defer writeEnd.Close()
	originalFactory := newTunListener
	defer func() { newTunListener = originalFactory }()
	newTunListener = func(options LC.Tun) (tunListenerStartResult, error) {
		return tunListenerStartResult{
			listener: descriptorCloser{fd: options.FileDescriptor}, descriptorOwnershipTransferred: true,
		}, nil
	}
	startTun := func() int64 {
		t.Helper()
		if err := StartTun(int32(readEnd.Fd()), "system", "172.19.0.1/30", "172.19.0.2", 1500); err != nil {
			t.Fatal(err)
		}
		if id := LanProxySessionID(); id > 0 && !LanProxyStatus().Active {
			return id
		}
		t.Fatal("TUN must publish its session with sharing off")
		return 0
	}
	session := startTun()

	// Exercise real sockets without exposing a test listener to the host LAN.
	// The public entry point's address checks are covered independently.
	loopback := netip.MustParseAddr("127.0.0.1")
	occupied, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	preferred := uint16(occupied.Addr().(*net.TCPAddr).Port)
	endpoint, err := lanProxy.start(session, loopback, preferred)
	if err != nil || !endpoint.Active || endpoint.BindIP != loopback.String() ||
		endpoint.Port == 0 || endpoint.Port == int32(preferred) || *LanProxyStatus() != *endpoint {
		t.Fatalf("fallback endpoint or status is wrong: %+v, %v", endpoint, err)
	}
	same, err := lanProxy.start(session, loopback, preferred)
	if err != nil || *same != *endpoint {
		t.Fatalf("repeating start changed endpoint: %+v, %v", same, err)
	}
	addr := net.JoinHostPort(endpoint.BindIP, strconv.Itoa(int(endpoint.Port)))
	transport := &http.Transport{Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: addr})}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 6 * time.Second}
	readHTTP := func(target string, code int) string {
		t.Helper()
		request, err := http.NewRequest(http.MethodGet, target, nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer test-lan-controller-secret")
		resp, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != code {
			t.Fatalf("%s: status %d, body %q, err %v", target, resp.StatusCode, body, err)
		}
		return string(body)
	}
	if body := readHTTP("http://upstream.lan.test/", http.StatusOK); body != "via-live-rule" {
		t.Fatalf("HTTP payload = %q", body)
	}
	readHTTP("http://nested.lan.test/", http.StatusOK)
	readHTTP("http://rejected.lan.test/", http.StatusBadGateway)
	readHTTP(fmt.Sprintf("http://127.0.0.1:%d/configs", controllerPort), http.StatusBadGateway)
	readHTTP(fmt.Sprintf("http://controller-alias.lan.test:%d/configs", controllerPort), http.StatusBadGateway)

	payload := bytes.Repeat([]byte("fixture body "), lanProxyMaxHeaderBytes/8)
	assertEcho := func(resp *http.Response, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != http.StatusOK || !bytes.Equal(body, payload) {
			t.Fatalf("echo payload length = %d, HTTP status = %d, error = %v", len(body), resp.StatusCode, err)
		}
	}
	assertEcho(client.Post("http://upstream.lan.test/echo", "application/octet-stream", bytes.NewReader(payload)))

	socks := dialLanProxyTest(t, addr)
	defer socks.Close()
	if _, err := socks5.ClientHandshake(socks, socks5.ParseAddr("upstream.lan.test:80"), socks5.CmdConnect, nil); err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, "http://upstream.lan.test/echo", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	request.Close = true
	if err := request.Write(socks); err != nil {
		t.Fatal(err)
	}
	assertEcho(http.ReadResponse(bufio.NewReader(socks), request))
	// The same profile must still abort a local TUN flow whose owner is unknown.
	localApp, ingress := net.Pipe()
	defer localApp.Close()
	_ = localApp.SetDeadline(time.Now().Add(time.Second))
	done := make(chan struct{})
	go func() {
		defer close(done)
		tunnel.Tunnel.HandleTCPConn(ingress, &C.Metadata{Type: C.TUN, NetWork: C.TCP,
			SrcIP: netip.MustParseAddr("172.19.0.1"), SrcPort: 50101, DstIP: netip.MustParseAddr("192.0.2.4"), DstPort: 80})
	}()
	if _, err := localApp.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatalf("unverified local TUN fell through to MATCH: %v", err)
	}
	<-done
	held, err := client.Get("http://upstream.lan.test/hold")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Body.Close()
	idle := dialLanProxyTest(t, addr)
	defer idle.Close()
	partial := dialLanProxyTest(t, addr)
	defer partial.Close()
	if _, err := partial.Write([]byte{5}); err != nil {
		t.Fatal(err)
	}
	StopLanProxy()
	StopLanProxy()
	assertLanProxyClosed(t, addr, idle, partial)
	select {
	case <-upstreamClosed:
	case <-time.After(time.Second):
		t.Fatal("turning sharing off left an active forwarding connection")
	}
	if LanProxySessionID() != session {
		t.Fatal("turning off LAN sharing retired the TUN")
	}

	endpoint, err = lanProxy.start(session, loopback, preferred)
	if err != nil {
		t.Fatal(err)
	}
	addr = net.JoinHostPort(endpoint.BindIP, strconv.Itoa(int(endpoint.Port)))
	idle = dialLanProxyTest(t, addr)
	defer idle.Close()
	StopTun()
	assertLanProxyClosed(t, addr, idle)
	if LanProxySessionID() != 0 {
		t.Fatal("StopTun retained a LAN proxy session")
	}
	next := startTun()
	if next <= session {
		t.Fatal("new TUN reused a retired LAN proxy session")
	}
	if _, err := StartLanProxy(session, "192.168.1.2", 0); !errors.Is(err, errLanProxySession) {
		t.Fatal("retired session reached the binder", err)
	}
	endpoint, err = lanProxy.start(next, loopback, preferred)
	if err != nil {
		t.Fatal(err)
	}
	StopLanProxyForSession(session)
	if *LanProxyStatus() != *endpoint {
		t.Fatal("retired session closed its successor")
	}
	addr = net.JoinHostPort(endpoint.BindIP, strconv.Itoa(int(endpoint.Port)))
	idle = dialLanProxyTest(t, addr)
	defer idle.Close()
	if err := Shutdown(); err != nil {
		t.Fatal(err)
	}
	assertLanProxyClosed(t, addr, idle)
}

func TestLanProxyHeaderBudgetCountsBufferedBytesAndReleasesPayload(t *testing.T) {
	local, peer := net.Pipe()
	defer local.Close()
	defer peer.Close()
	client := &lanProxyClient{Conn: local}

	for _, payload := range []string{"abcdef", "uvwxyz"} {
		finish := client.BeginProxyHeader(lanProxyMaxHeaderBytes - 3)
		go func() { _, _ = io.WriteString(peer, payload) }()
		data := make([]byte, len(payload))
		if n, err := io.ReadFull(client, data); n != 3 || !errors.Is(err, errLanProxyHeaderLimit) {
			t.Fatalf("header read = %d, %v", n, err)
		}
		finish()
		if _, err := io.ReadFull(client, data[3:]); err != nil || string(data) != payload {
			t.Fatalf("payload read = %q, %v", data, err)
		}
	}
}

func TestLanProxyClosesAtCapacityAndReleasesClientSlots(t *testing.T) {
	raw, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	socket := &lanProxySocket{
		Listener: lanTestListener{raw},
		clients:  make(map[*lanProxyClient]struct{}),
		slots:    make(chan struct{}, 1),
		closed:   make(chan struct{}),
	}
	defer socket.Close()
	first := dialLanProxyTest(t, raw.Addr().String())
	defer first.Close()
	firstAccepted, err := socket.Accept()
	if err != nil {
		t.Fatal(err)
	}
	second := dialLanProxyTest(t, raw.Addr().String())
	defer second.Close()
	type receipt struct {
		conn net.Conn
		err  error
	}
	accept := func() <-chan receipt {
		done := make(chan receipt, 1)
		go func() {
			conn, err := socket.Accept()
			done <- receipt{conn, err}
		}()
		return done
	}
	secondPending := accept()
	select {
	case <-secondPending:
		t.Fatal("listener accepted a client beyond its limit")
	case <-time.After(25 * time.Millisecond):
	}
	if err := firstAccepted.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case accepted := <-secondPending:
		if accepted.err != nil {
			t.Fatal(accepted.err)
		}
		defer accepted.conn.Close()
	case <-time.After(time.Second):
		t.Fatal("closing a client did not reopen admission")
	}
	lastPending := accept()
	if err := socket.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case accepted := <-lastPending:
		if !errors.Is(accepted.err, net.ErrClosed) {
			t.Fatalf("retired listener accepted another client: %+v", accepted)
		}
	case <-time.After(time.Second):
		t.Fatal("listener close did not unblock admission")
	}
	assertLanProxyClosed(t, raw.Addr().String(), second)
}

func TestLanProxyConcurrentStartStopAndStatus(t *testing.T) {
	loopback := netip.MustParseAddr("127.0.0.1")
	lanProxy.openSession()
	t.Cleanup(lanProxy.closeSession)
	session := LanProxySessionID()
	port, err := AvailablePort()
	if err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	for range 5 {
		workers.Go(func() {
			for range 20 {
				if _, err := lanProxy.start(session, loopback, uint16(port)); err != nil {
					t.Error(err)
					return
				}
				if status := LanProxyStatus(); status.Active && (status.BindIP != loopback.String() || status.Port < 1) {
					t.Errorf("inconsistent endpoint: %+v", status)
				}
				StopLanProxy()
			}
		})
	}
	workers.Wait()
	if LanProxyStatus().Active {
		t.Fatal("concurrent stop left the listener open")
	}
}

func dialLanProxyTest(t *testing.T, addr string) net.Conn {
	t.Helper()
	conn, err := net.DialTimeout("tcp4", addr, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	return conn
}

func assertLanProxyClosed(t *testing.T, addr string, connections ...net.Conn) {
	t.Helper()
	if status := LanProxyStatus(); *status != (LanProxyEndpoint{}) {
		t.Fatalf("retirement retained an endpoint: %+v", status)
	}
	if unexpected, err := net.DialTimeout("tcp4", addr, time.Second); err == nil {
		unexpected.Close()
		t.Fatal("retired listener still accepts")
	}
	for _, conn := range connections {
		if _, err := conn.Read(make([]byte, 1)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("accepted client was not disconnected: %v", err)
		}
	}
}

type lanProxyTestOutbound struct {
	C.Proxy
	upstream string
}

func (p *lanProxyTestOutbound) DialContext(ctx context.Context, _ *C.Metadata) (C.Conn, error) {
	dialer := net.Dialer{}
	conn, err := dialer.DialContext(ctx, "tcp4", p.upstream)
	if err != nil {
		return nil, err
	}
	return outbound.NewConn(conn, p), nil
}

type lanTestHTTPTunnel struct{ C.Tunnel }

func (lanTestHTTPTunnel) HandleTCPConn(c net.Conn, m *C.Metadata) {
	defer c.Close()
	if m.Type == C.HTTPS {
		_, _ = io.Copy(c, c)
		return
	}
	req, err := http.ReadRequest(bufio.NewReader(c))
	if err == nil {
		defer req.Body.Close()
		if req.Method == http.MethodPost {
			if body, err := io.ReadAll(req.Body); err != nil || string(body) != "xy" {
				return
			}
		}
		_, _ = io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\nok")
	}
}

func TestLanProxyKeepAliveIdleReleasesSlotAndPreservesCONNECT(t *testing.T) {
	raw, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	socket := &lanProxySocket{Listener: lanTestListener{raw}, clients: make(map[*lanProxyClient]struct{}), slots: make(chan struct{}, 3), closed: make(chan struct{})}
	listener, err := mixed.NewWithConfig(LC.AuthServer{Enable: true, Listen: raw.Addr().String(), AuthStore: auth.Nil}, socket, lanTestHTTPTunnel{}, inbound.WithInName("NETPILOT-LAN"))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	open := func() net.Conn {
		c := dialLanProxyTest(t, raw.Addr().String())
		t.Cleanup(func() { _ = c.Close() })
		_ = c.SetDeadline(time.Now().Add(8 * time.Second))
		return c
	}
	connect := func(c net.Conn) {
		t.Helper()
		if _, err := io.WriteString(c, "CONNECT upstream.test:80 HTTP/1.1\r\nHost: upstream.test\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		response, err := http.ReadResponse(bufio.NewReader(c), &http.Request{Method: http.MethodConnect})
		if err != nil || response.StatusCode != 200 {
			t.Fatalf("CONNECT: %v, %v", response, err)
		}
	}
	tunnelClient := open()
	connect(tunnelClient)
	upload := open()
	if _, err := io.WriteString(upload, "POST http://upstream.test/ HTTP/1.1\r\nHost: upstream.test\r\nContent-Length: 2\r\nProxy-Connection: keep-alive\r\n\r\nx"); err != nil {
		t.Fatal(err)
	}
	idle := open()
	start := time.Now()
	_, err = io.WriteString(idle, "GET http://upstream.test/ HTTP/1.1\r\nHost: upstream.test\r\nProxy-Connection: keep-alive\r\n\r\n")
	if err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(idle)
	response, err := http.ReadResponse(reader, nil)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if err != nil || string(body) != "ok" || response.Close {
		t.Fatalf("keep-alive response: %q, %v", body, err)
	}
	if len(socket.slots) != cap(socket.slots) {
		t.Fatal("expected all slots occupied")
	}
	// All three slots are occupied. Only the idle keep-alive may time out.
	connect(open())
	if time.Since(start) < 4*time.Second {
		t.Fatal("idle slot released before the advertised keep-alive deadline")
	}
	if _, err := reader.ReadByte(); !errors.Is(err, io.EOF) {
		t.Fatalf("idle socket still open: %v", err)
	}
	if _, err := tunnelClient.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	var echo [1]byte
	if _, err := io.ReadFull(tunnelClient, echo[:]); err != nil || echo[0] != 'x' {
		t.Fatalf("active tunnel lost: %v", err)
	}
	if _, err := io.WriteString(upload, "y"); err != nil {
		t.Fatal(err)
	}
	uploaded, err := http.ReadResponse(bufio.NewReader(upload), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer uploaded.Body.Close()
	if body, err := io.ReadAll(uploaded.Body); err != nil || uploaded.StatusCode != 200 || string(body) != "ok" {
		t.Fatalf("slow upload lost: status %d, body %q, err %v", uploaded.StatusCode, body, err)
	}
}

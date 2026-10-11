package mihomo

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/metacubex/mihomo/adapter/inbound"
	"github.com/metacubex/mihomo/component/dialer"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/listener/auth"
	LC "github.com/metacubex/mihomo/listener/config"
	"github.com/metacubex/mihomo/listener/mixed"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/sing/common"
)

const (
	lanProxyDefaultPort      = 7890
	lanProxyMaxClients       = 64
	lanProxyMaxHeaderBytes   = 64 * 1024
	lanProxyHandshakeTimeout = 10 * time.Second
)

// LanProxyEndpoint is a snapshot of the sharing socket, independent of the
// profiles and of the loopback controller.
type LanProxyEndpoint struct {
	Active bool
	BindIP string
	Port   int32
}

var (
	lanProxy               lanProxyRuntime
	listenLanProxy         = net.Listen
	errLanProxySession     = errors.New("LAN proxy VPN session is inactive")
	errLanProxyDestination = errors.New("LAN proxy cannot reach a local proxy or controller")
	errLanProxyHeaderLimit = errors.New("LAN proxy header exceeds its byte limit")
)

type lanProxyRuntime struct {
	mu         sync.Mutex
	generation int64
	sessionID  int64
	active     *lanProxyIngress
}

// Called under operations after startup succeeds.
func (r *lanProxyRuntime) openSession() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.openSessionLocked()
}

// The dispatch gate opens with operations unlocked. Stop aborts the gate before
// taking this same lock to clear the LAN session.
func (r *lanProxyRuntime) openGatedSession(releaseDispatch func() bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !releaseDispatch() {
		return false
	}
	r.openSessionLocked()
	return true
}

func (r *lanProxyRuntime) openSessionLocked() {
	r.generation++
	r.sessionID = r.generation
}

func (r *lanProxyRuntime) closeSession() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sessionID = 0
	r.stopLocked()
}

// LanProxySessionID returns the generation of the current running native TUN.
// Android also requires the running Service to have committed before sharing.
func LanProxySessionID() int64 {
	lanProxy.mu.Lock()
	defer lanProxy.mu.Unlock()
	return lanProxy.sessionID
}

// StartLanProxy binds the exact IPv4 verified by the Android Host. A stale
// caller cannot create or replace a listener after its TUN has retired.
func StartLanProxy(sessionID int64, bindIPv4 string, preferredPort int32) (*LanProxyEndpoint, error) {
	ip, err := netip.ParseAddr(bindIPv4)
	if err != nil || !ip.Is4() || !(ip.IsPrivate() || ip.IsLinkLocalUnicast()) {
		return nil, errors.New("LAN proxy requires a private or link-local IPv4 address")
	}
	if preferredPort < 0 || preferredPort > 65535 {
		return nil, errors.New("invalid LAN proxy port")
	}
	return lanProxy.start(sessionID, ip, uint16(preferredPort))
}

func (r *lanProxyRuntime) start(sessionID int64, ip netip.Addr, port uint16) (*LanProxyEndpoint, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if sessionID == 0 || sessionID != r.sessionID {
		return nil, errLanProxySession
	}
	if port == 0 {
		port = lanProxyDefaultPort
	}
	requested := netip.AddrPortFrom(ip, port)
	if r.active != nil && r.active.requested == requested {
		return r.active.endpoint(), nil
	}
	r.stopLocked()
	active, err := newLanProxyIngress(requested, port)
	if errors.Is(err, syscall.EADDRINUSE) {
		active, err = newLanProxyIngress(requested, 0)
	}
	if err != nil {
		return nil, err
	}
	r.active = active
	return active.endpoint(), nil
}

// StopLanProxy closes the listening socket and all accepted sockets.
func StopLanProxy() {
	lanProxy.mu.Lock()
	defer lanProxy.mu.Unlock()
	lanProxy.stopLocked()
}

// StopLanProxyForSession fences delayed cleanup from a retired Service.
func StopLanProxyForSession(sessionID int64) {
	lanProxy.mu.Lock()
	defer lanProxy.mu.Unlock()
	if sessionID != 0 && sessionID == lanProxy.sessionID {
		lanProxy.stopLocked()
	}
}

func (r *lanProxyRuntime) stopLocked() {
	if r.active != nil {
		r.active.cancel()
		_ = r.active.listener.Close()
		r.active = nil
	}
}

func LanProxyStatus() *LanProxyEndpoint {
	lanProxy.mu.Lock()
	defer lanProxy.mu.Unlock()
	if lanProxy.active == nil {
		return &LanProxyEndpoint{}
	}
	return lanProxy.active.endpoint()
}

type lanProxyIngress struct {
	requested netip.AddrPort
	bound     netip.AddrPort
	listener  *mixed.Listener
	cancel    context.CancelFunc
}

func newLanProxyIngress(requested netip.AddrPort, port uint16) (*lanProxyIngress, error) {
	raw, err := listenLanProxy("tcp4", netip.AddrPortFrom(requested.Addr(), port).String())
	if err != nil {
		return nil, err
	}
	socketAddress := raw.Addr().(*net.TCPAddr).AddrPort()
	bound := netip.AddrPortFrom(socketAddress.Addr().Unmap(), socketAddress.Port())
	socket := &lanProxySocket{
		Listener: raw,
		clients:  make(map[*lanProxyClient]struct{}),
		slots:    make(chan struct{}, lanProxyMaxClients),
		closed:   make(chan struct{}),
	}
	route := &lanProxyTunnel{bound: bound}
	ctx, cancel := context.WithCancel(context.Background())
	route.ctx = dialer.WithDialDestinationGuard(ctx, route)
	listener, err := mixed.NewWithConfig(
		LC.AuthServer{Enable: true, Listen: bound.String(), AuthStore: auth.Nil},
		socket, route, inbound.WithInName("NETPILOT-LAN"),
	)
	if err != nil {
		cancel()
		_ = socket.Close()
		return nil, err
	}
	return &lanProxyIngress{requested: requested, bound: bound, listener: listener, cancel: cancel}, nil
}

func (i *lanProxyIngress) endpoint() *LanProxyEndpoint {
	return &LanProxyEndpoint{Active: true, BindIP: i.bound.Addr().String(), Port: int32(i.bound.Port())}
}

// Hold every TCP socket from accept, including clients that never send a
// first byte and therefore never enter the tunnel's connection tracker.
type lanProxySocket struct {
	net.Listener
	acceptMu sync.Mutex
	mu       sync.Mutex
	clients  map[*lanProxyClient]struct{}
	slots    chan struct{}
	closed   chan struct{}
	close    sync.Once
}

func (l *lanProxySocket) Listen(context.Context, string, string) (net.Listener, error) {
	return l, nil
}

func (l *lanProxySocket) ListenPacket(context.Context, string, string) (net.PacketConn, error) {
	return nil, errors.New("LAN proxy accepts TCP only")
}

func (l *lanProxySocket) Accept() (net.Conn, error) {
	l.acceptMu.Lock()
	defer l.acceptMu.Unlock()
	select {
	case l.slots <- struct{}{}:
	case <-l.closed:
		return nil, net.ErrClosed
	}
	conn, err := l.Listener.Accept()
	if err != nil {
		<-l.slots
		return nil, err
	}
	peer, ok := conn.RemoteAddr().(*net.TCPAddr)
	if !ok || !privateLanProxyPeer(peer) {
		_ = conn.Close()
		<-l.slots
		return nil, errors.New("LAN proxy requires a private IPv4 peer")
	}
	client := &lanProxyClient{Conn: conn, owner: l}
	client.beginProxyHeader(0)
	l.mu.Lock()
	l.clients[client] = struct{}{}
	l.mu.Unlock()
	return client, nil
}

func privateLanProxyPeer(peer *net.TCPAddr) bool {
	if peer == nil {
		return false
	}
	ip := peer.AddrPort().Addr().Unmap()
	return ip.Is4() && ip.IsPrivate()
}

func (l *lanProxySocket) Close() error {
	var err error
	l.close.Do(func() {
		close(l.closed)
		err = l.Listener.Close()
		l.acceptMu.Lock()
		defer l.acceptMu.Unlock()
		l.mu.Lock()
		defer l.mu.Unlock()
		for client := range l.clients {
			_ = client.Conn.Close()
			<-l.slots
		}
		clear(l.clients)
	})
	return err
}

type lanProxyClient struct {
	net.Conn
	owner           *lanProxySocket
	headerRemaining atomic.Int64 // Negative after negotiation, during unrestricted payload reads.
}

// BeginProxyHeader is used by the mixed listener for every HTTP request, including keep-alive.
func (c *lanProxyClient) BeginProxyHeader(buffered int) func() {
	c.beginProxyHeader(buffered)
	return c.finishProxyHeader
}

func (c *lanProxyClient) beginProxyHeader(buffered int) {
	c.headerRemaining.Store(int64(max(0, lanProxyMaxHeaderBytes-buffered)))
	_ = c.SetReadDeadline(time.Now().Add(lanProxyHandshakeTimeout))
}

func (c *lanProxyClient) finishProxyHeader() {
	c.headerRemaining.Store(-1)
	_ = c.SetReadDeadline(time.Time{})
}

func (c *lanProxyClient) Read(p []byte) (int, error) {
	remaining := c.headerRemaining.Load()
	if remaining < 0 {
		return c.Conn.Read(p)
	}
	if remaining == 0 {
		return 0, errLanProxyHeaderLimit
	}
	n, err := c.Conn.Read(p[:min(int64(len(p)), remaining)])
	c.headerRemaining.Add(-int64(n))
	return n, err
}

func (c *lanProxyClient) Close() error {
	err := c.Conn.Close()
	c.owner.mu.Lock()
	if _, live := c.owner.clients[c]; live {
		delete(c.owner.clients, c)
		<-c.owner.slots
	}
	c.owner.mu.Unlock()
	return err
}

type lanProxyTunnel struct {
	ctx   context.Context
	bound netip.AddrPort
}

func (t *lanProxyTunnel) NatTable() C.NatTable { return tunnel.Tunnel.NatTable() }

func (t *lanProxyTunnel) HandleUDPPacket(packet C.UDPPacket, _ *C.Metadata) { packet.Drop() }

func (t *lanProxyTunnel) HandleTCPConn(conn net.Conn, metadata *C.Metadata) {
	host := strings.ToLower(strings.TrimSuffix(metadata.Host, "."))
	ip, _ := netip.ParseAddr(host)
	if t.ctx.Err() != nil || host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		t.blocked(metadata.DstIP, metadata.DstPort) || t.blocked(ip, metadata.DstPort) {
		_ = conn.Close()
		return
	}
	if metadata.Type == C.SOCKS4 || metadata.Type == C.SOCKS5 {
		if client, ok := common.Cast[*lanProxyClient](conn); ok {
			client.finishProxyHeader()
		}
	}
	metadata.AndroidLANInbound = true
	tunnel.Tunnel.HandleTCPConnContext(t.ctx, conn, metadata)
}

// Check again after DNS and IP4P resolution so aliases cannot reach the
// loopback controller or recursively dial this sharing listener.
func (t *lanProxyTunnel) CheckResolvedDestination(ctx context.Context, _ string, ip netip.Addr, port string, _ bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	number, _ := strconv.ParseUint(port, 10, 16)
	if t.blocked(ip, uint16(number)) {
		return errLanProxyDestination
	}
	return nil
}

func (t *lanProxyTunnel) blocked(ip netip.Addr, port uint16) bool {
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsUnspecified() || netip.AddrPortFrom(ip, port) == t.bound
}

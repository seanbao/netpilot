package mihomo

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/metacubex/mihomo/adapter/inbound"
	"github.com/metacubex/mihomo/component/dialer"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/listener/auth"
	LC "github.com/metacubex/mihomo/listener/config"
	"github.com/metacubex/mihomo/listener/mixed"
	"github.com/metacubex/mihomo/tunnel"
)

const lanProxyDefaultPort = 7890

// LanProxyEndpoint is a snapshot of the sharing socket, independent of the
// profiles and of the loopback controller.
type LanProxyEndpoint struct {
	Active bool
	BindIP string
	Port   int32
}

var (
	lanProxy               lanProxyRuntime
	errLanProxySession     = errors.New("LAN proxy VPN session is inactive")
	errLanProxyDestination = errors.New("LAN proxy cannot reach a local proxy or controller")
)

type lanProxyRuntime struct {
	mu         sync.Mutex
	generation int64
	sessionID  int64
	active     *lanProxyIngress
}

// Called under operations after startup succeeds and before TUN teardown.
func (r *lanProxyRuntime) openSession() {
	r.mu.Lock()
	defer r.mu.Unlock()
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
	raw, err := net.ListenTCP("tcp4", net.TCPAddrFromAddrPort(netip.AddrPortFrom(requested.Addr(), port)))
	if err != nil {
		return nil, err
	}
	socketAddress := raw.Addr().(*net.TCPAddr).AddrPort()
	bound := netip.AddrPortFrom(socketAddress.Addr().Unmap(), socketAddress.Port())
	socket := &lanProxySocket{Listener: raw, clients: make(map[*lanProxyClient]struct{})}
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
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	client := &lanProxyClient{Conn: conn, owner: l}
	l.mu.Lock()
	l.clients[client] = struct{}{}
	l.mu.Unlock()
	return client, nil
}

func (l *lanProxySocket) Close() error {
	err := l.Listener.Close()
	l.acceptMu.Lock()
	defer l.acceptMu.Unlock()
	l.mu.Lock()
	defer l.mu.Unlock()
	for client := range l.clients {
		_ = client.Conn.Close()
	}
	clear(l.clients)
	return err
}

type lanProxyClient struct {
	net.Conn
	owner *lanProxySocket
}

func (c *lanProxyClient) Close() error {
	err := c.Conn.Close()
	c.owner.mu.Lock()
	delete(c.owner.clients, c)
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

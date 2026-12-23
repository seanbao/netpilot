//go:build (linux && !android) || windows

package desktophost

import (
	"context"
	"errors"
	"net"
	"sync"

	"github.com/metacubex/mihomo/adapter/inbound"
	"github.com/metacubex/mihomo/listener/auth"
	LC "github.com/metacubex/mihomo/listener/config"
	"github.com/metacubex/mihomo/listener/mixed"
	"github.com/metacubex/mihomo/listener/socks"
	"github.com/metacubex/mihomo/tunnel"
)

// Keep ownership of sockets even before the first HTTP/SOCKS byte. Those
// connections have no Mihomo tracker yet. The gate holds first dispatch until
// Core's selections and native authority have been published.
type ingress struct {
	config   net.ListenConfig
	mu       sync.Mutex
	conns    map[*ingressConn]struct{}
	closed   bool
	ready    chan struct{}
	done     chan struct{}
	listener *mixed.Listener
	reserved net.PacketConn
	udp      *socks.UDPListener
}
type ingressListener struct {
	net.Listener
	owner *ingress
}
type ingressConn struct {
	net.Conn
	owner *ingress
}

func (c *ingressConn) Close() error {
	c.owner.mu.Lock()
	delete(c.owner.conns, c)
	c.owner.mu.Unlock()
	return c.Conn.Close()
}
func (l ingressListener) Accept() (net.Conn, error) {
	select {
	case <-l.owner.ready:
	case <-l.owner.done:
		return nil, net.ErrClosed
	}
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	w := &ingressConn{c, l.owner}
	l.owner.mu.Lock()
	defer l.owner.mu.Unlock()
	if l.owner.closed {
		c.Close()
		return nil, net.ErrClosed
	}
	l.owner.conns[w] = struct{}{}
	return w, nil
}

// An ephemeral TCP port may already be occupied on UDP. Reserve both
// sockets before publishing any tunnel state. Never move a fixed port.
func (i *ingress) Listen(ctx context.Context, _ string, address string) (net.Listener, error) {
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	const maxAttempts = 8
	for attempt := 1; ; attempt++ {
		l, err := i.config.Listen(ctx, "tcp4", address)
		if err != nil {
			return nil, err
		}
		socket, err := i.config.ListenPacket(ctx, "udp4", l.Addr().String())
		if err == nil {
			i.reserved = socket
			return ingressListener{l, i}, nil
		}
		if closeErr := l.Close(); closeErr != nil {
			return nil, errors.Join(err, closeErr)
		}
		if port != "0" || attempt == maxAttempts || !errors.Is(err, ingressAddressInUse) {
			return nil, err
		}
	}
}

// Called synchronously by the SOCKS listener in openUDP. The socket is
// already bound, but no packets are dispatched before authority is ready.
func (i *ingress) ListenPacket(ctx context.Context, network, address string) (net.PacketConn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if network != "udp" || i.reserved == nil || i.reserved.LocalAddr().String() != address {
		return nil, net.ErrClosed
	}
	return i.reserved, nil
}

func newIngress(address string) (*ingress, error) {
	return newIngressWithConfig(address, net.ListenConfig{})
}

func newIngressWithConfig(address string, config net.ListenConfig) (*ingress, error) {
	i := &ingress{config: config, conns: make(map[*ingressConn]struct{}), ready: make(chan struct{}), done: make(chan struct{})}
	l, err := mixed.NewWithConfig(LC.AuthServer{Enable: true, Listen: address, AuthStore: auth.Nil}, i, tunnel.Tunnel, inbound.WithInName("NETPILOT-MIXED"))
	if err != nil {
		return nil, err
	}
	i.listener = l
	return i, nil
}
func (i *ingress) openUDP() error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.closed || i.reserved == nil {
		return net.ErrClosed
	}
	var err error
	i.udp, err = socks.NewUDPWithConfig(LC.AuthServer{Enable: true, Listen: i.listener.Address(), AuthStore: auth.Nil}, i, tunnel.Tunnel, inbound.WithInName("NETPILOT-MIXED"))
	if err == nil {
		i.reserved = nil // ownership passed to the UDP listener
	}
	return err
}
func (i *ingress) Close() error {
	i.mu.Lock()
	if i.closed {
		i.mu.Unlock()
		return nil
	}
	i.closed = true
	// Close Mihomo's accept loop before releasing any not-yet-ready listener.
	err := i.listener.Close()
	if i.udp != nil {
		err = errors.Join(err, i.udp.Close())
	} else if i.reserved != nil {
		err = errors.Join(err, i.reserved.Close())
		i.reserved = nil
	}
	close(i.done)
	for c := range i.conns {
		_ = c.Conn.Close()
	}
	i.mu.Unlock()
	return err
}

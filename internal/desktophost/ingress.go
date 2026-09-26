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
	net.ListenConfig
	mu       sync.Mutex
	conns    map[*ingressConn]struct{}
	closed   bool
	ready    chan struct{}
	done     chan struct{}
	listener *mixed.Listener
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
func (i *ingress) Listen(ctx context.Context, network, address string) (net.Listener, error) {
	l, err := i.ListenConfig.Listen(ctx, "tcp4", address)
	if err != nil {
		return nil, err
	}
	return ingressListener{l, i}, nil
}
func newIngress(address string) (*ingress, error) {
	i := &ingress{conns: make(map[*ingressConn]struct{}), ready: make(chan struct{}), done: make(chan struct{})}
	l, err := mixed.NewWithConfig(LC.AuthServer{Enable: true, Listen: address, AuthStore: auth.Nil}, i, tunnel.Tunnel, inbound.WithInName("NETPILOT-MIXED"))
	if err != nil {
		return nil, err
	}
	i.listener = l
	return i, nil
}
func (i *ingress) openUDP() error {
	var err error
	i.udp, err = socks.NewUDPWithConfig(LC.AuthServer{Enable: true, Listen: i.listener.Address(), AuthStore: auth.Nil}, i, tunnel.Tunnel, inbound.WithInName("NETPILOT-MIXED"))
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
	}
	close(i.done)
	for c := range i.conns {
		_ = c.Conn.Close()
	}
	i.mu.Unlock()
	return err
}

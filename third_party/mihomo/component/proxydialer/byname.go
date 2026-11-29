package proxydialer

import (
	"context"
	"fmt"
	"net"
	"net/netip"

	C "github.com/metacubex/mihomo/constant"
)

type Tunnel interface {
	C.Tunnel
	Proxies() map[string]C.Proxy
}

// BootstrapRouting belongs to one parsed candidate, including nested relay
// dials and DNS upstreams configured to respect routing rules.
type BootstrapRouting struct {
	Proxies  map[string]C.Proxy
	DNSRoute func(*C.Metadata) (C.Proxy, C.Rule, error)
}

type bootstrapRoutingKey struct{}

func (b *BootstrapRouting) WithContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, bootstrapRoutingKey{}, b)
}

func BootstrapFromContext(ctx context.Context) *BootstrapRouting {
	b, _ := ctx.Value(bootstrapRoutingKey{}).(*BootstrapRouting)
	return b
}

type byNameProxyDialer struct {
	proxyName string
	tunnel    C.Tunnel
}

func (d byNameProxyDialer) resolve(ctx context.Context) (C.Dialer, error) {
	var proxies map[string]C.Proxy
	if b := BootstrapFromContext(ctx); b != nil {
		proxies = b.Proxies
	} else if tunnel, ok := d.tunnel.(Tunnel); ok {
		proxies = tunnel.Proxies()
	} else {
		return nil, fmt.Errorf("tunnel is invalid, must be proxydialer.Tunnel, but got: %T", d.tunnel)
	}
	proxy, ok := proxies[d.proxyName]
	if !ok {
		return nil, fmt.Errorf("proxyName[%s] not found", d.proxyName)
	}
	return New(proxy, true), nil
}

func (d byNameProxyDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	dial, err := d.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return dial.DialContext(ctx, network, address)
}

func (d byNameProxyDialer) ListenPacket(ctx context.Context, network, address string, rAddrPort netip.AddrPort) (net.PacketConn, error) {
	dial, err := d.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return dial.ListenPacket(ctx, network, address, rAddrPort)
}

func NewByName(proxyName string, tunnel C.Tunnel) C.Dialer {
	return byNameProxyDialer{proxyName: proxyName, tunnel: tunnel}
}

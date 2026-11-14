package dns

import (
	"context"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/metacubex/mihomo/component/dhcp"
	"github.com/metacubex/mihomo/component/iface"
	D "github.com/miekg/dns"
)

const (
	IfaceTTL    = time.Second * 20
	DHCPTTL     = time.Hour
	DHCPTimeout = time.Minute
)

type dhcpClient struct {
	ifaceName string

	lock            sync.Mutex
	ifaceInvalidate time.Time
	dnsInvalidate   time.Time

	ifaceAddr netip.Prefix
	done      chan struct{}
	cancel    context.CancelFunc
	clients   []dnsClient
	err       error
}

var _ dnsClient = (*dhcpClient)(nil)

// Address implements dnsClient
func (d *dhcpClient) Address() string {
	addrs := make([]string, 0)
	for _, c := range d.currentClients() {
		addrs = append(addrs, c.Address())
	}
	return strings.Join(addrs, ",")
}

func (d *dhcpClient) ExchangeContext(ctx context.Context, m *D.Msg) (msg *D.Msg, err error) {
	clients, err := d.resolve(ctx)
	if err != nil {
		return nil, err
	}

	msg, _, err = batchExchange(ctx, clients, m)
	return
}

func (d *dhcpClient) currentClients() []dnsClient {
	d.lock.Lock()
	defer d.lock.Unlock()
	return d.clients
}

func (d *dhcpClient) ResetConnection() {
	d.lock.Lock()
	if d.done != nil {
		d.cancel()
		close(d.done)
		d.done, d.cancel = nil, nil
	}
	clients := d.clients
	d.clients, d.err = nil, nil
	d.ifaceInvalidate, d.dnsInvalidate = time.Time{}, time.Time{}
	d.lock.Unlock()
	for _, client := range clients {
		client.ResetConnection()
	}
}

func (d *dhcpClient) resolve(ctx context.Context) ([]dnsClient, error) {
	for {
		d.lock.Lock()
		invalidated, err := d.invalidate()
		if err != nil {
			d.err = err
		} else if invalidated {
			discoveryCtx, cancel := context.WithTimeout(context.Background(), DHCPTimeout)
			done := make(chan struct{})
			d.done, d.cancel = done, cancel
			go d.discover(discoveryCtx, done, cancel)
		}
		res, err, done := d.clients, d.err, d.done
		d.lock.Unlock()
		if res != nil || err != nil {
			return res, err
		}
		select {
		case <-done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (d *dhcpClient) discover(ctx context.Context, done chan struct{}, cancel context.CancelFunc) {
	defer cancel()
	servers, err := dhcp.ResolveDNSFromDHCP(ctx, d.ifaceName)
	var clients []dnsClient
	if err == nil {
		nameservers := make([]NameServer, 0, len(servers))
		for _, ip := range servers {
			nameservers = append(nameservers, NameServer{Addr: net.JoinHostPort(ip.String(), "53"), ProxyName: d.ifaceName})
		}
		clients = transform(nameservers, nil)
	}
	d.lock.Lock()
	defer d.lock.Unlock()
	if d.done == done {
		d.clients, d.err = clients, err
		d.done, d.cancel = nil, nil
		close(done)
	}
}

func (d *dhcpClient) invalidate() (bool, error) {
	if time.Now().Before(d.ifaceInvalidate) {
		return false, nil
	}

	d.ifaceInvalidate = time.Now().Add(IfaceTTL)

	ifaceObj, err := iface.ResolveInterface(d.ifaceName)
	if err != nil {
		return false, err
	}

	addr, err := ifaceObj.PickIPv4Addr(netip.Addr{})
	if err != nil {
		return false, err
	}

	if time.Now().Before(d.dnsInvalidate) && d.ifaceAddr == addr {
		return false, nil
	}

	d.dnsInvalidate = time.Now().Add(DHCPTTL)
	d.ifaceAddr = addr

	return d.done == nil, nil
}

func newDHCPClient(ifaceName string) *dhcpClient {
	return &dhcpClient{ifaceName: ifaceName}
}

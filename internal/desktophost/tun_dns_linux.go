//go:build linux && !android

package desktophost

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/metacubex/sing-tun/resolved"
	"golang.org/x/sys/unix"
)

const (
	properties   = "org.freedesktop.DBus.Properties"
	busInterface = "org.freedesktop.DBus"
)

// Each device owns its bus connection, match rules and published status.
type resolvedWatch struct {
	index      int32
	conn       *dbus.Conn
	cancelConn context.CancelFunc
	signals    chan *dbus.Signal
	link       dbus.ObjectPath
}

func platformWatchTunDNS(openCtx context.Context, device *tunDevice, index int, setupErr error, signal func()) {
	ctx, cancel := context.WithCancel(context.Background())
	initial, done := make(chan struct{}), make(chan struct{})
	device.stopDNS = func() { cancel(); <-done }
	go func() {
		defer close(done)
		watch := resolvedWatch{index: int32(index)}
		defer watch.disconnect()
		// Some resolved versions do not emit PropertiesChanged for every link
		// property. Also retry missing links or a disconnected system bus.
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		first := true
		for ctx.Err() == nil {
			status := watch.read(ctx)
			if ctx.Err() != nil {
				return
			}
			if first && setupErr != nil && status.TUNDNSConfigured != nil && !*status.TUNDNSConfigured {
				status.TUNDNSWarning = setupErr.Error()
			}
			device.dnsMu.Lock()
			changed := !sameDNSStatus(device.dns, status)
			device.dns = status
			device.dnsMu.Unlock()
			if first {
				close(initial)
				first = false
			} else if changed && ctx.Err() == nil && signal != nil {
				signal()
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			case _, ok := <-watch.signals:
				if !ok {
					watch.disconnect()
				}
			}
		}
	}()
	select {
	case <-initial:
	case <-openCtx.Done():
		cancel()
	}
}

func sameDNSStatus(a, b tunDNSStatus) bool {
	if a.TUNDNSConfigured == nil || b.TUNDNSConfigured == nil {
		return a.TUNDNSConfigured == b.TUNDNSConfigured
	}
	return *a.TUNDNSConfigured == *b.TUNDNSConfigured && a.TUNDNSWarning == b.TUNDNSWarning
}

func (w *resolvedWatch) disconnect() {
	if w.conn != nil {
		w.cancelConn()
		w.conn.Close()
	}
	w.conn, w.signals, w.link = nil, nil, ""
}

func propertiesMatch(path dbus.ObjectPath, iface string) []dbus.MatchOption {
	return []dbus.MatchOption{dbus.WithMatchSender(resolved.Service), dbus.WithMatchObjectPath(path),
		dbus.WithMatchInterface(properties), dbus.WithMatchMember("PropertiesChanged"), dbus.WithMatchArg(0, iface)}
}

func (w *resolvedWatch) connect(lifetime, ctx context.Context) error {
	connCtx, cancel := context.WithCancel(lifetime)
	stopDeadline := context.AfterFunc(ctx, cancel)
	conn, err := dbus.ConnectSystemBus(dbus.WithContext(connCtx))
	stopDeadline()
	if err != nil {
		cancel()
		return err
	}
	w.conn = conn
	w.cancelConn = cancel
	w.signals = make(chan *dbus.Signal, 16)
	conn.Signal(w.signals)
	err = conn.AddMatchSignalContext(ctx, dbus.WithMatchSender(busInterface),
		dbus.WithMatchObjectPath("/org/freedesktop/DBus"), dbus.WithMatchInterface(busInterface),
		dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, resolved.Service))
	if err == nil {
		err = conn.AddMatchSignalContext(ctx, propertiesMatch(resolved.Path, resolved.Manager)...)
	}
	return err
}

func (w *resolvedWatch) read(lifetime context.Context) tunDNSStatus {
	ctx, cancel := context.WithTimeout(lifetime, 3*time.Second)
	defer cancel()
	if w.conn == nil {
		if err := w.connect(lifetime, ctx); err != nil {
			hasBus := w.conn != nil
			w.disconnect()
			if hasBus {
				return dnsReadback(err)
			}
			return tunDNSStatus{}
		}
	}
	active, err := resolved.HasOwner(ctx, w.conn.BusObject())
	if err != nil {
		w.disconnect()
		return tunDNSStatus{}
	}
	if !active {
		return tunDNSStatus{}
	}
	return dnsReadback(w.verify(ctx))
}

func dnsReadback(err error) tunDNSStatus {
	ok := err == nil
	status := tunDNSStatus{TUNDNSConfigured: &ok}
	if err != nil {
		status.TUNDNSWarning = err.Error()
	}
	return status
}

func (w *resolvedWatch) verify(ctx context.Context) error {
	if w.index <= 0 {
		return errors.New("missing TUN interface index")
	}
	var path dbus.ObjectPath
	manager := w.conn.Object(resolved.Service, resolved.Path)
	if err := manager.CallWithContext(ctx, resolved.Manager+".GetLink", dbus.FlagNoAutoStart, w.index).Store(&path); err != nil {
		return err
	}
	if path != w.link {
		if w.link != "" {
			if err := w.conn.RemoveMatchSignalContext(ctx, propertiesMatch(w.link, resolved.Link)...); err != nil {
				return err
			}
			w.link = ""
		}
		if err := w.conn.AddMatchSignalContext(ctx, propertiesMatch(path, resolved.Link)...); err != nil {
			return err
		}
		w.link = path
	}
	link := w.conn.Object(resolved.Service, path)
	reply := link.CallWithContext(ctx, properties+".GetAll", dbus.FlagNoAutoStart, resolved.Link)
	if reply.Err != nil {
		return reply.Err
	}
	// Store into a second variant map would re-infer signatures for decoded
	// structs ([][]any). Keep the signatures supplied on the wire.
	if len(reply.Body) != 1 {
		return errors.New("invalid systemd-resolved link property reply")
	}
	props, ok := reply.Body[0].(map[string]dbus.Variant)
	if !ok {
		return errors.New("invalid systemd-resolved link property dictionary")
	}
	if field := unmatchedDNSProperty(props, buildCapability().Tun.DnsAddresses); field != "" {
		return fmt.Errorf("systemd-resolved did not confirm %s on TUN link %d", field, w.index)
	}
	return nil
}

func unmatchedDNSProperty(props map[string]dbus.Variant, want []string) string {
	var addresses []resolved.DNSAddress
	dns := props["DNS"]
	if dns.Signature().String() != "a(iay)" || dns.Store(&addresses) != nil {
		return "DNS"
	}
	servers := make([]string, 0, len(addresses))
	for _, entry := range addresses {
		ip, ok := netip.AddrFromSlice(entry.Address)
		if !ok || !((entry.Family == unix.AF_INET && ip.Is4()) || (entry.Family == unix.AF_INET6 && ip.Is6())) {
			return "DNS"
		}
		servers = append(servers, ip.String())
	}
	sorted := slices.Clone(want)
	slices.Sort(sorted)
	slices.Sort(servers)
	if !slices.Equal(servers, sorted) {
		return "DNS"
	}
	var domains []resolved.Domain
	route := props["Domains"]
	if route.Signature().String() != "a(sb)" || route.Store(&domains) != nil ||
		len(domains) != 1 || domains[0] != (resolved.Domain{Domain: ".", RoutingOnly: true}) {
		return "Domains"
	}
	if enabled, _ := props["DefaultRoute"].Value().(bool); !enabled {
		return "DefaultRoute"
	}
	return ""
}

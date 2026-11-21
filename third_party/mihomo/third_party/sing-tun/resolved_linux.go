//go:build !android

package tun

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/metacubex/sing-tun/resolved"
	"golang.org/x/sys/unix"
)

func activeResolvedBus(ctx context.Context) *dbus.Conn {
	conn, err := dbus.ConnectSystemBus(dbus.WithContext(ctx))
	if err != nil {
		return nil
	}
	if active, _ := resolved.HasOwner(ctx, conn.BusObject()); !active {
		conn.Close()
		return nil
	}
	return conn
}

func SystemdResolvedActive() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn := activeResolvedBus(ctx)
	if conn == nil {
		return false
	}
	conn.Close()
	return true
}

func (t *NativeTun) setSearchDomainForSystemdResolved(configure bool) error {
	if t.ifIndex <= 0 || t.options.EXP_DisableDNSHijack {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn := activeResolvedBus(ctx)
	if conn == nil {
		return nil
	}
	defer conn.Close()
	return t.configureResolvedLink(ctx, conn, configure)
}

// Older resolved versions request interactive authorization themselves, even
// when the client leaves the interactive message flag unset. Check the same
// bus subject and action without interaction before handing them a write.
func checkResolvedAuthorization(ctx context.Context, conn *dbus.Conn, actions ...string) error {
	if os.Geteuid() == 0 {
		return nil
	}
	systemd := conn.Object("org.freedesktop.systemd1", "/org/freedesktop/systemd1")
	var version dbus.Variant
	if err := systemd.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", dbus.FlagNoAutoStart,
		"org.freedesktop.systemd1.Manager", "Version").Store(&version); err == nil {
		label, _ := version.Value().(string)
		var major int
		if _, err := fmt.Sscanf(label, "%d", &major); err == nil && major >= 257 {
			// Let resolved include its interface-specific authorization details.
			return nil
		}
	}
	return checkLegacyResolvedActions(ctx, conn, actions)
}

func checkLegacyResolvedActions(ctx context.Context, conn *dbus.Conn, actions []string) error {
	subject := struct {
		Kind    string
		Details map[string]dbus.Variant
	}{"system-bus-name", map[string]dbus.Variant{"name": dbus.MakeVariant(conn.Names()[0])}}
	authority := conn.Object("org.freedesktop.PolicyKit1", "/org/freedesktop/PolicyKit1/Authority")
	for _, name := range actions {
		action := resolved.Service + "." + name
		var result struct {
			Authorized bool
			Challenge  bool
			Details    map[string]string
		}
		// Allow starting the authority. CheckAuthorization flags 0 prohibit a prompt.
		err := authority.CallWithContext(ctx, "org.freedesktop.PolicyKit1.Authority.CheckAuthorization", 0,
			subject, action, map[string]string{}, uint32(0), "").Store(&result)
		if err != nil {
			var busErr dbus.Error
			if errors.As(err, &busErr) && busErr.Name == "org.freedesktop.DBus.Error.ServiceUnknown" {
				return nil // No Polkit installation. Let resolved check the sender natively.
			}
			return fmt.Errorf("check %s: %w", action, err)
		}
		if !result.Authorized {
			reason := "org.freedesktop.DBus.Error.AccessDenied"
			if result.Challenge {
				reason = "org.freedesktop.DBus.Error.InteractiveAuthorizationRequired"
			}
			return dbus.Error{Name: reason, Body: []any{action + " is not authorized without interaction"}}
		}
	}
	return nil
}

func (t *NativeTun) configureResolvedLink(ctx context.Context, conn *dbus.Conn, configure bool) error {
	manager := conn.Object(resolved.Service, resolved.Path)
	call := func(method string, args ...any) error {
		args = append([]any{int32(t.ifIndex)}, args...)
		if err := manager.CallWithContext(ctx, resolved.Manager+"."+method, dbus.FlagNoAutoStart, args...).Err; err != nil {
			return fmt.Errorf("%s on TUN link %d: %w", method, t.ifIndex, err)
		}
		return nil
	}
	if !configure {
		if err := checkResolvedAuthorization(ctx, conn, "revert"); err != nil {
			return err
		}
		return call("RevertLink")
	}
	servers := t.options.DNSServers
	if len(servers) == 0 {
		for _, prefixes := range [][]netip.Prefix{t.options.Inet4Address, t.options.Inet6Address} {
			if len(prefixes) > 0 && HasNextAddress(prefixes[0], 1) {
				servers = append(servers, prefixes[0].Addr().Next())
			}
		}
	}
	if len(servers) == 0 {
		return nil
	}
	addresses := make([]resolved.DNSAddress, 0, len(servers))
	for _, ip := range servers {
		ip = ip.Unmap()
		family := int32(unix.AF_INET6)
		if ip.Is4() {
			family = unix.AF_INET
		}
		if !ip.IsValid() {
			return fmt.Errorf("invalid DNS address on TUN link %d", t.ifIndex)
		}
		addresses = append(addresses, resolved.DNSAddress{Family: family, Address: ip.AsSlice()})
	}
	if err := checkResolvedAuthorization(ctx, conn, "set-dns-servers", "set-domains", "set-default-route"); err != nil {
		return err
	}
	if err := call("SetLinkDNS", addresses); err != nil {
		return err
	}
	if err := call("SetLinkDomains", []resolved.Domain{{Domain: ".", RoutingOnly: true}}); err != nil {
		return err
	}
	return call("SetLinkDefaultRoute", true)
}

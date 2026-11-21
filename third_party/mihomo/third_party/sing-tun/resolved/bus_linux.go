// Package resolved defines the systemd-resolved link wire types used by the
// TUN writer and by desktop hosts that verify their link's configuration.
package resolved

import (
	"context"

	"github.com/godbus/dbus/v5"
)

const (
	Service                 = "org.freedesktop.resolve1"
	Path    dbus.ObjectPath = "/org/freedesktop/resolve1"
	Manager                 = Service + ".Manager"
	Link                    = Service + ".Link"
)

type DNSAddress struct {
	Family  int32
	Address []byte
}

type Domain struct {
	Domain      string
	RoutingOnly bool
}

// Query the bus itself: this also works when resolved is stopped.
func HasOwner(ctx context.Context, bus dbus.BusObject) (bool, error) {
	var active bool
	err := bus.CallWithContext(ctx, "org.freedesktop.DBus.NameHasOwner", dbus.FlagNoAutoStart, Service).Store(&active)
	return active, err
}

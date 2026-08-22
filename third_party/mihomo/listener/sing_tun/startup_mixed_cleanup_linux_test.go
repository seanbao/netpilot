//go:build linux && with_gvisor

package sing_tun

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/metacubex/gvisor/pkg/tcpip/stack"
	"github.com/metacubex/mihomo/log"
	tun "github.com/metacubex/sing-tun"
	"golang.org/x/sys/unix"
)

// Actual System TCP listeners are real loopback kernel resources. The fake
// I/O device is only for Mixed construction: no actual TUN, routes, traffic,
// metadata/source or permission is manufactured by this resource control.
func TestStartupMixedPartialFailureClosesRealSystemListener(t *testing.T) {
	before := startupRealLoopbackListeners(t)
	original, originalDevice := startupActualPartialMixed(t)
	t.Cleanup(func() { _ = original.System.Close(); _ = original.Close() })
	if err := original.Start(); err == nil {
		t.Fatal("required real partial System.start failure did not occur")
	}
	if err := original.Close(); err != nil {
		t.Fatal("counterfactual original Mixed.Close", err)
	}
	retained := startupNewListeners(before, startupRealLoopbackListeners(t))
	if len(retained) != 1 || originalDevice.reads.Load() != 0 {
		t.Fatal("original Mixed.Close did not expose exactly one actual partial listener", retained)
	}
	for fd, address := range retained {
		t.Logf("counterfactual actual System listen fd=%d loopback=%s survives original Mixed.Close", fd, address)
	}
	if err := original.System.Close(); err != nil {
		t.Fatal("counterfactual explicit real System.Close", err)
	}
	if remaining := startupNewListeners(before, startupRealLoopbackListeners(t)); len(remaining) != 0 {
		t.Fatal("counterfactual cleanup leaked actual listener", remaining)
	}

	gate := NewStartupDispatchGate()
	actual, device := startupActualPartialMixed(t)
	l := &Listener{startupGate: gate, tunIf: device}
	t.Cleanup(func() { _ = l.Close() })
	called := 0
	err := l.startConstructedStack(actual, func(prepared *Listener) error {
		called++
		if prepared != l || prepared.tunStack != actual || prepared.tunIf != device ||
			len(startupNewListeners(before, startupRealLoopbackListeners(t))) != 0 {
			t.Fatal("actual partial stack was not dormant at original callback")
		}
		return nil
	})
	if err == nil || called != 1 || device.reads.Load() != 0 {
		t.Fatal("gated actual partial failure was not preserved", err, called)
	}
	if remaining := startupNewListeners(before, startupRealLoopbackListeners(t)); len(remaining) != 0 {
		t.Fatal("production gated failure helper left actual TCP listener open", remaining)
	}
	// Same final close as constructor deferred rollback: owns the device once,
	// never manually closes a borrowed/numeric FD or replays a packet.
	if err := l.Close(); err != nil || device.closes.Load() != 1 || gate.Release() || !errors.Is(gate.Wait(t.Context()), ErrStartupDispatchAborted) {
		t.Fatal("failed gated factory cleanup/gate ownership changed", err, device.closes.Load())
	}
	if remaining := startupNewListeners(before, startupRealLoopbackListeners(t)); len(remaining) != 0 {
		t.Fatal("factory cleanup reintroduced a real listener", remaining)
	}
	t.Log("production gated partial System failure retires the real kernel TCP listener; no business packet/TUN source was asserted")
}

func startupActualPartialMixed(t *testing.T) (*tun.Mixed, *startupMixedDevice) {
	t.Helper()
	device := &startupMixedDevice{}
	value, err := tun.NewMixed(tun.StackOptions{Context: context.Background(), Tun: device,
		TunOptions: tun.Options{Name: "netpilot-startup-control", MTU: 1500,
			Inet4Address: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/30")},
			Inet6Address: []netip.Prefix{netip.MustParsePrefix("2001:db8:ffff::1/126")}},
		Handler: &ListenerHandler{DisableICMPForwarding: true}, Logger: log.SingLogger})
	if err != nil {
		t.Fatal("actual Mixed construction", err)
	}
	return value.(*tun.Mixed), device
}

func startupRealLoopbackListeners(t *testing.T) map[int]string {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatal(err)
	}
	result := map[int]string{}
	for _, entry := range entries {
		fd, e := strconv.Atoi(entry.Name())
		if e != nil {
			continue
		}
		accepting, e := unix.GetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_ACCEPTCONN)
		if e != nil || accepting != 1 {
			continue
		}
		address, e := unix.Getsockname(fd)
		if e != nil {
			continue
		}
		ipv4, ok := address.(*unix.SockaddrInet4)
		if !ok || ipv4.Addr != [4]byte{127, 0, 0, 1} || ipv4.Port == 0 {
			continue
		}
		result[fd] = netip.AddrPortFrom(netip.AddrFrom4(ipv4.Addr), uint16(ipv4.Port)).String()
	}
	return result
}

func startupNewListeners(before, after map[int]string) map[int]string {
	result := map[int]string{}
	for fd, address := range after {
		if before[fd] != address {
			result[fd] = address
		}
	}
	return result
}

type startupMixedDevice struct{ reads, closes atomic.Int32 }

func (d *startupMixedDevice) Read([]byte) (int, error) {
	d.reads.Add(1)
	return 0, errors.New("control device must not read traffic")
}
func (*startupMixedDevice) Write(p []byte) (int, error) { return len(p), nil }
func (d *startupMixedDevice) Close() error              { d.closes.Add(1); return nil }
func (*startupMixedDevice) WritePacket(*stack.PacketBuffer) (int, error) {
	return 0, errors.New("no actual packet in resource control")
}
func (*startupMixedDevice) NewEndpoint() (stack.LinkEndpoint, stack.NICOptions, error) {
	return nil, stack.NICOptions{}, errors.New("no endpoint in partial-start control")
}

//go:build linux && with_gvisor

package sing_tun

import (
	"context"
	"net"
	"net/netip"
	"syscall"
	"testing"
	"time"

	"github.com/metacubex/mihomo/log"
	tun "github.com/metacubex/sing-tun"
)

type interruptedDevice struct {
	startupMixedDevice
	ready chan struct{}
	stop  chan struct{}
}

func (d *interruptedDevice) Read(p []byte) (int, error) {
	switch d.reads.Add(1) {
	case 1:
		return 0, syscall.EBADFD
	case 2:
		p[0] = 0
		return 1, nil
	default:
		close(d.ready)
		<-d.stop
		return 0, net.ErrClosed
	}
}

func TestDataPlaneHealthReportsOnlyUnexpectedExit(t *testing.T) {
	if (&Listener{}).DataPlaneHealth().Supported || (*Listener)(nil).DataPlaneHealth().Supported {
		t.Fatal("missing stack must not report support")
	}
	for _, kind := range []string{"system", "mixed"} {
		t.Run(kind, func(t *testing.T) {
			d := &interruptedDevice{ready: make(chan struct{}), stop: make(chan struct{})}
			defer func() {
				select {
				case <-d.stop:
				default:
					close(d.stop)
				}
			}()
			stack, err := tun.NewStack(kind, tun.StackOptions{
				Context: context.Background(), Tun: d, UDPTimeout: time.Minute, ICMPTimeout: time.Minute,
				TunOptions: tun.Options{MTU: 1500, Inet4Address: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/30")}},
				Handler:    &ListenerHandler{DisableICMPForwarding: true}, Logger: log.SingLogger,
			})
			if err != nil {
				t.Fatal(err)
			}
			l := &Listener{startupGate: NewStartupDispatchGate(), tunIf: d}
			defer l.Close()
			if err := l.startConstructedStack(stack, nil); err != nil {
				t.Fatal(err)
			}
			select {
			case <-d.ready:
			case <-time.After(time.Second):
				t.Fatal("read did not resume")
			}
			if h := l.DataPlaneHealth(); !h.Supported || h.Stopped || h.ReaderExited || h.TCPAcceptExited || h.ReadFailures != 0 || h.ReadBatches != 1 {
				t.Fatalf("normal idle state %+v", h)
			}
			close(d.stop)
			end := time.Now().Add(time.Second)
			for !l.DataPlaneHealth().ReaderExited && time.Now().Before(end) {
				time.Sleep(time.Millisecond)
			}
			if h := l.DataPlaneHealth(); !h.ReaderExited || h.TCPAcceptExited || h.Stopped {
				t.Fatalf("unexpected reader exit hidden %+v", h)
			}
			if err := l.Close(); err != nil {
				t.Fatal(err)
			}
			if h := l.DataPlaneHealth(); !h.Supported || h.ReaderExited || h.TCPAcceptExited || !h.Stopped || h.ReadBatches != 1 {
				t.Fatalf("normal close reported as a fault %+v", h)
			}
		})
	}
}

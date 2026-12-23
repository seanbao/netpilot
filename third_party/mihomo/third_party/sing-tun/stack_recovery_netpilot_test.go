//go:build linux

package tun

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/metacubex/sing/common/logger"
)

// Inject pressure only at Accept, then hand the actual accepted descriptor
// back to the normal rejection/ownership path. Never exhaust process FDs.
type netpilotTransientListener struct {
	*netpilotAcceptedListener
	err error
}

func (l *netpilotTransientListener) Accept() (net.Conn, error) {
	if l.err != nil {
		err := l.err
		l.err = nil
		return nil, &net.OpError{Op: "accept", Net: "tcp", Err: os.NewSyscallError("accept4", err)}
	}
	return l.netpilotAcceptedListener.Accept()
}

func TestNetpilotTCPAcceptRecoversAfterPressure(t *testing.T) {
	for _, failure := range []syscall.Errno{syscall.EMFILE, syscall.ENFILE, syscall.ENOBUFS, syscall.ENOMEM, syscall.ECONNABORTED} {
		t.Run(failure.Error(), func(t *testing.T) {
			conn, peer, raw := netpilotAcceptedSocketPair(t, 10381)
			l := &netpilotTransientListener{
				netpilotAcceptedListener: &netpilotAcceptedListener{connections: []net.Conn{conn}, acceptError: net.ErrClosed},
				err:                      failure,
			}
			s := netpilotPacketStack(t)
			s.acceptLoop(l)
			if l.acceptCount != 2 {
				t.Fatalf("accept loop retired prematurely, subsequent accepts %d", l.acceptCount)
			}
			netpilotAssertAcceptedSocketClosed(t, conn, peer, raw)
		})
	}
}

type netpilotResumeReader struct {
	Tun
	reads  int
	writes int
	s      *System
	t      *testing.T
}

func (r *netpilotResumeReader) Read(b []byte) (int, error) {
	r.reads++
	h := r.s.DataPlaneHealth()
	switch r.reads {
	case 1:
		return 0, &os.PathError{Op: "read", Path: "tun", Err: syscall.EBADFD}
	case 2:
		if h.ReadFailures != 1 || h.ReaderExited {
			r.t.Fatalf("not retrying detached state %+v", h)
		}
		return 0, syscall.EIO
	case 3:
		if h.ReadFailures != 2 {
			r.t.Fatalf("lost failure run %+v", h)
		}
		n := copy(b, netpilotTCPPacket(netip.MustParseAddrPort("192.0.2.1:12345"), netip.MustParseAddrPort("198.51.100.5:443")))
		return n, nil
	default:
		if !h.Supported || h.Stopped || h.ReaderExited || h.ReadFailures != 0 || h.ReadBatches != 1 {
			r.t.Fatalf("did not recover after forwarding %+v", h)
		}
		return 0, os.ErrClosed
	}
}

func (r *netpilotResumeReader) Write(b []byte) (int, error) {
	r.writes++
	return len(b), nil
}

func TestNetpilotReadHealthTracksRecoverAndExit(t *testing.T) {
	s := netpilotPacketStack(t)
	r := &netpilotResumeReader{s: s, t: t}
	s.mtu, s.tun = 1500, r
	s.tunLoop()
	h := s.DataPlaneHealth()
	if r.writes != 1 || !h.ReaderExited || h.Stopped || h.ReadBatches != 1 || h.TCPAcceptExited {
		t.Fatalf("writes=%d health=%+v", r.writes, h)
	}
}

func TestNetpilotLoopHealthAgesAndScopes(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &System{ctx: ctx, logger: logger.NOP()}
	s.loops.reader.failures.Store(&failureRun{at: time.Now().Add(-2 * time.Second), count: 30})
	s.loops.accept4.fail()
	s.loops.accept6.fail()
	s.loops.accept6.fail()
	h := s.DataPlaneHealth()
	if h.ReadFailures != 0 || h.TCPAcceptFailures != 2 || h.ReaderExited || h.TCPAcceptExited || h.Stopped {
		t.Fatalf("idle reader must not inherit stale errors %+v", h)
	}
	s.acceptWithHealth(&netpilotAcceptedListener{acceptError: errors.New("permanent")}, &s.loops.accept6)
	if !s.DataPlaneHealth().TCPAcceptExited {
		t.Fatal("unknown persistent accept failure remained invisible")
	}
	cancel()
	if h := s.DataPlaneHealth(); !h.Stopped || h.ReaderExited || h.TCPAcceptExited || h.TCPAcceptFailures != 0 {
		t.Fatalf("cancelled stack reported a failure %+v", h)
	}
}

func TestNetpilotReadHealthStopsOnCloseDuringRetry(t *testing.T) {
	raw, err := NewSystem(StackOptions{Context: context.Background(), Logger: logger.NOP(), TunOptions: Options{MTU: 1500, Inet4Address: []netip.Prefix{netip.MustParsePrefix("10.0.0.1/24")}}})
	if err != nil {
		t.Fatal(err)
	}
	s := raw.(*System)
	read := make(chan struct{}, 1)
	s.tun = netpilotReadFixture{read: func([]byte) (int, error) {
		select {
		case read <- struct{}{}:
		default:
		}
		return 0, syscall.EBADFD
	}}
	done := make(chan struct{})
	go func() { s.tunLoop(); close(done) }()
	<-read
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("read retry outlived its stack")
	}
	if h := s.DataPlaneHealth(); !h.Stopped || h.ReaderExited || h.ReadFailures != 0 {
		t.Fatalf("normal shutdown reported as failed %+v", h)
	}
}

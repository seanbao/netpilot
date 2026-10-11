package mihomo

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

type underlayTestTun struct{ generation int }

func (*underlayTestTun) Close() error { return nil }

func setUnderlayTestTun(t *testing.T, generation int) {
	t.Helper()
	state.mu.Lock()
	previous := state.tun
	state.tun = &underlayTestTun{generation: generation}
	state.mu.Unlock()
	t.Cleanup(func() {
		state.mu.Lock()
		state.tun = previous
		state.mu.Unlock()
	})
}

func trackUnderlayTestTCP(t *testing.T, manager *statistic.Manager, conn net.Conn) statistic.Tracker {
	t.Helper()
	tracker := statistic.NewTCPTracker(outbound.NewConn(conn, outbound.NewDirect()), manager, &C.Metadata{}, nil, 0, 0, false)
	t.Cleanup(func() {
		if manager.Get(tracker.ID()) != nil {
			_ = tracker.Close()
		}
	})
	return tracker
}

func TestUnderlayCutoffClosesOnlyPreCutoverTCPAndUDP(t *testing.T) {
	setUnderlayTestTun(t, 1)
	manager := &statistic.Manager{}
	oldTCP, oldPeer := net.Pipe()
	defer oldPeer.Close()
	staleTCP := trackUnderlayTestTCP(t, manager, oldTCP)
	udp, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	staleUDP := statistic.NewUDPTracker(outbound.NewPacketConn(udp, outbound.NewDirect()), manager, &C.Metadata{}, nil, 0, 0, false)
	cutoff := CaptureUnderlayConnectionCutoff()

	newTCP, newPeer := net.Pipe()
	defer newPeer.Close()
	fresh := trackUnderlayTestTCP(t, manager, newTCP)
	count, err := cutoff.closeStaleConnections(manager, time.Second)
	if err != nil || count != 2 {
		t.Fatalf("close pre-cutover trackers: count=%d, error=%v", count, err)
	}
	if manager.Get(staleTCP.ID()) != nil || manager.Get(staleUDP.ID()) != nil || manager.Get(fresh.ID()) != fresh {
		t.Fatal("recovery did not preserve the post-cutover tracker")
	}
	_ = oldPeer.SetWriteDeadline(time.Now().Add(time.Second))
	if _, err := oldPeer.Write([]byte{1}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("stale TCP transport survived the close: %v", err)
	}
	if _, err := udp.WriteTo([]byte{1}, udp.LocalAddr()); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("stale UDP transport survived the close: %v", err)
	}
}

func TestUnderlayCutoffCannotActOnAReplacementTun(t *testing.T) {
	setUnderlayTestTun(t, 1)
	cutoff := CaptureUnderlayConnectionCutoff()
	setUnderlayTestTun(t, 2)
	manager := &statistic.Manager{}
	client, peer := net.Pipe()
	defer peer.Close()
	tracker := trackUnderlayTestTCP(t, manager, client)

	if _, err := cutoff.closeStaleConnections(manager, time.Second); !errors.Is(err, errUnderlayRetired) {
		t.Fatalf("retired TUN cutoff was accepted: %v", err)
	}
	if manager.Get(tracker.ID()) != tracker {
		t.Fatal("a retired cutoff removed a replacement TUN tracker")
	}
}

func TestUnderlayCloseDeadlineKeepsSlowTrackerCloseSingleFlight(t *testing.T) {
	setUnderlayTestTun(t, 1)
	manager := &statistic.Manager{}
	client, peer := net.Pipe()
	defer peer.Close()
	gated := &gatedSelectorClose{Conn: client, entered: make(chan struct{}), release: make(chan struct{})}
	trackUnderlayTestTCP(t, manager, gated)
	cutoff := CaptureUnderlayConnectionCutoff()
	done := make(chan error, 1)
	go func() {
		_, err := cutoff.closeStaleConnections(manager, 250*time.Millisecond)
		done <- err
	}()
	defer func() {
		close(gated.release)
		underlayCloseWorker.Lock()
		underlayCloseWorker.Unlock()
	}()
	select {
	case <-gated.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("tracker close did not start")
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("slow tracker returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("slow tracker close prevented the caller deadline")
	}
	if _, err := cutoff.closeStaleConnections(manager, time.Second); !errors.Is(err, errUnderlayBusy) {
		t.Fatalf("a second close overlapped the stalled operation: %v", err)
	}
}

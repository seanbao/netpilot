package tunnel

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/log"
)

func TestRouteScopedUDPSetupLogUsesTypedFailureWithoutErrorText(t *testing.T) {
	previous := log.Level()
	log.SetLevel(log.DEBUG)
	defer log.SetLevel(previous)
	sub := log.Subscribe()
	defer log.UnSubscribe(sub)
	for _, tc := range []struct {
		err  error
		want string
	}{
		{diagnosticPrivateError{}, "other"},
		{nil, "missing_association"},
		{context.DeadlineExceeded, "deadline"},
		{context.Canceled, "cancelled"},
		{&net.OpError{Op: "dial", Addr: &net.TCPAddr{IP: net.ParseIP("198.51.100.7"), Port: 12345}, Err: syscall.ECONNREFUSED}, "connection_refused"},
		{&net.DNSError{Name: "private-target.example", Server: "private-dns", IsTimeout: true}, "dns_timeout"},
		{errors.Join(errRouteScopedUDPReturnedConnection, diagnosticPrivateError{}), "returned_connection"},
		{errors.Join(C.ErrScopedExecutionRevoked, diagnosticPrivateError{}), "scoped_execution_revoked"},
	} {
		logRouteScopedUDPSetupFailure("candidate_setup", 2, tc.err)
		select {
		case event := <-sub:
			want := fmt.Sprintf("[NetPilotScopedUDP] stage=candidate_setup attempt=2 error=%s", tc.want)
			if event.LogLevel != log.DEBUG || event.Payload != want {
				t.Fatalf("unsafe or incorrect UDP failure projection: %#v, want %q", event, want)
			}
		case <-time.After(time.Second):
			t.Fatal("actual setup failure was not published to the existing debug channel")
		}
	}
	logRouteScopedUDPSetupFailure("private-target/password", 0, diagnosticPrivateError{})
	select {
	case event := <-sub:
		if event.Payload != "[NetPilotScopedUDP] stage=unspecified attempt=0 error=other" {
			t.Fatal("arbitrary stage escaped the closed projection", event.Payload)
		}
	case <-time.After(time.Second):
		t.Fatal("missing closed stage projection")
	}
}

func TestRouteScopedUDPSetupLogOutsideDebugPublishesNothing(t *testing.T) {
	previous := log.Level()
	defer log.SetLevel(previous)
	sub := log.Subscribe()
	defer log.UnSubscribe(sub)
	for _, level := range []log.LogLevel{log.INFO, log.WARNING, log.ERROR, log.SILENT} {
		log.SetLevel(level)
		logRouteScopedUDPSetupFailure("association_setup", 0, diagnosticPrivateError{})
		// The existing logger publishes this sentinel even outside DEBUG, so
		// order proves no failure event was emitted without a timed absence check.
		log.Debugln("scoped-udp-setup-log-sentinel")
		select {
		case event := <-sub:
			if event.Payload != "scoped-udp-setup-log-sentinel" {
				t.Fatal("non-debug mode emitted a setup failure event", event.Payload)
			}
		case <-time.After(time.Second):
			t.Fatal("missing ordered sentinel")
		}
	}
}

type scopedUDPSetupFailProxy struct {
	C.Proxy
	err   error
	calls int
	ctx   context.Context
}

func (*scopedUDPSetupFailProxy) Name() string        { return "private-node/password" }
func (*scopedUDPSetupFailProxy) Type() C.AdapterType { return C.Socks5 }
func (p *scopedUDPSetupFailProxy) ListenPacketContext(ctx context.Context, _ *C.Metadata) (C.PacketConn, error) {
	p.calls++
	p.ctx = ctx
	return nil, p.err
}

type scopedUDPSetupFailPacket struct {
	scopedUDPRegistryPacket
	dropped atomic.Int32
}

func (p *scopedUDPSetupFailPacket) Drop() { p.dropped.Add(1) }

func TestRouteScopedUDPEntrySetupFailureLogsAfterOriginalCleanup(t *testing.T) {
	scopedUDPRegistryIsolate(t)
	previous := log.Level()
	log.SetLevel(log.DEBUG)
	defer log.SetLevel(previous)
	sub := log.Subscribe()
	defer log.UnSubscribe(sub)
	for _, tc := range []struct {
		err  error
		want string
	}{{diagnosticPrivateError{}, "other"}, {nil, "missing_association"}} {
		proxy := &scopedUDPSetupFailProxy{err: tc.err}
		packet := &scopedUDPSetupFailPacket{scopedUDPRegistryPacket: scopedUDPRegistryPacket{local: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 32001}}}
		metadata := &C.Metadata{NetWork: C.UDP, Host: "private-target.example", DstIP: netip.MustParseAddr("198.51.100.7"), DstPort: 12345}
		entry := &routeScopedUDPEntry{slot: routeScopedUDPSlot{source: "owned-test"}, sender: newPacketSender(), metadata: metadata, original: proxy}
		if _, created := retainRouteScopedUDPEntry(entry); !created {
			t.Fatal("failed to install test entry")
		}
		entry.sender.Send(C.NewPacketAdapter(packet, metadata))
		entry.run(nil, nil)
		routeScopedUDPAssociations.Lock()
		_, retained := routeScopedUDPAssociations.entries[entry.slot]
		routeScopedUDPAssociations.Unlock()
		if retained || !entry.closed.Load() || entry.sender.ctx.Err() == nil || packet.dropped.Load() != 1 || proxy.calls != 1 || proxy.ctx.Err() != context.Canceled || entry.association.Load() != nil {
			t.Fatal("setup logging changed failure cleanup, packet ownership or attempt count")
		}
		select {
		case event := <-sub:
			want := "[NetPilotScopedUDP] stage=association_setup attempt=0 error=" + tc.want
			if event.Payload != want || strings.Contains(event.Payload, "private") {
				t.Fatalf("actual entry error was not safely visible: %#v", event)
			}
		case <-time.After(time.Second):
			t.Fatal("actual failed entry returned without a debug failure event")
		}
	}
}

type scopedUDPSetupMapping struct {
	acquired int
	released atomic.Int32
}

func (*scopedUDPSetupMapping) Host() string   { return "private-target.example" }
func (*scopedUDPSetupMapping) IP() netip.Addr { return netip.MustParseAddr("198.18.0.7") }
func (*scopedUDPSetupMapping) Current() bool  { return true }
func (m *scopedUDPSetupMapping) AcquirePin() (resolver.FakeIPMappingPin, error) {
	m.acquired++
	return m, nil
}
func (m *scopedUDPSetupMapping) Release() { m.released.Add(1) }

func TestRouteScopedUDPEntrySetupFailureReturnsWithSaturatedLogSubscriber(t *testing.T) {
	scopedUDPRegistryIsolate(t)
	previous := log.Level()
	log.SetLevel(log.DEBUG)
	defer log.SetLevel(previous)
	slow := log.Subscribe()
	const cleanupMarker = "[NetPilotScopedUDP] stage=unspecified attempt=-9021019 error=other"
	defer func() {
		// UnSubscribe alone cannot unblock Emit while the observable holds its
		// mutex. Drain first, then observe a FIFO worker marker after all queued
		// events before unsubscribing and joining the test's sole drain worker.
		seen, drained := make(chan struct{}), make(chan struct{})
		go func() {
			defer close(drained)
			for event := range slow {
				if event.Payload == cleanupMarker {
					close(seen)
				}
			}
		}()
		routeScopedUDPSetupLogs <- routeScopedUDPSetupLog{stage: "unspecified", attempt: -9021019, kind: "other"}
		select {
		case <-seen:
		case <-time.After(2 * time.Second):
			t.Error("log worker did not recover after draining the slow subscriber")
		}
		log.UnSubscribe(slow)
		<-drained
	}()
	// The first cap(slow) events fill the real subscriber; the next is
	// accepted by logCh and blocks the observable's Emit on that full buffer.
	for i := 0; i <= cap(slow); i++ {
		log.Debugln("scoped-udp-saturated-subscriber")
	}
	if len(slow) != cap(slow) {
		t.Fatal("slow subscriber was not actually saturated")
	}
	logRouteScopedUDPSetupFailure("candidate_setup", 1, diagnosticPrivateError{})
	deadline := time.Now().Add(time.Second)
	for len(routeScopedUDPSetupLogs) != 0 {
		if time.Now().After(deadline) {
			t.Fatal("lazy log worker did not take its first event")
		}
		runtime.Gosched()
	}
	// The sole worker now owns that event and cannot send it to logCh. Fill
	// every bounded pending slot; further diagnostic events must be dropped.
	for i := 0; i < cap(routeScopedUDPSetupLogs); i++ {
		logRouteScopedUDPSetupFailure("candidate_setup", 1, diagnosticPrivateError{})
	}
	if len(routeScopedUDPSetupLogs) != cap(routeScopedUDPSetupLogs) {
		t.Fatal("pending diagnostic queue was not actually saturated")
	}
	proxy := &scopedUDPSetupFailProxy{err: diagnosticPrivateError{}}
	packet := &scopedUDPSetupFailPacket{scopedUDPRegistryPacket: scopedUDPRegistryPacket{local: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 32002}}}
	metadata := &C.Metadata{NetWork: C.UDP, Host: "private-target.example", DstIP: netip.MustParseAddr("198.51.100.7"), DstPort: 12345}
	entry := &routeScopedUDPEntry{slot: routeScopedUDPSlot{source: "owned-saturated-test"}, sender: newPacketSender(), metadata: metadata, original: proxy}
	if _, created := retainRouteScopedUDPEntry(entry); !created {
		t.Fatal("failed to install test entry")
	}
	entry.sender.Send(C.NewPacketAdapter(packet, metadata))
	done := make(chan struct{})
	go func() {
		entry.run(nil, nil)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("saturated diagnostic subscriber blocked UDP setup return")
	}
	routeScopedUDPAssociations.Lock()
	_, retained := routeScopedUDPAssociations.entries[entry.slot]
	routeScopedUDPAssociations.Unlock()
	if retained || !entry.closed.Load() || entry.sender.ctx.Err() == nil || packet.dropped.Load() != 1 || proxy.calls != 1 || proxy.ctx.Err() != context.Canceled || entry.association.Load() != nil {
		t.Fatal("saturated diagnostic subscriber blocked original UDP failure cleanup")
	}
	// Exercise the original deferred pin release too: the invalid actor is a
	// negative admission fixture that must fail before calling any adapter.
	mapping := &scopedUDPSetupMapping{}
	pinned := &routeScopedUDPEntry{slot: routeScopedUDPSlot{source: "owned-saturated-pin-test"}, sender: newPacketSender(), metadata: metadata,
		actor: &routeScopedProxy{network: C.TCP}, mapping: mapping}
	if _, created := retainRouteScopedUDPEntry(pinned); !created {
		t.Fatal("failed to install pinned test entry")
	}
	pinDone := make(chan struct{})
	go func() {
		pinned.run(nil, nil)
		close(pinDone)
	}()
	select {
	case <-pinDone:
	case <-time.After(time.Second):
		t.Fatal("saturated diagnostic subscriber blocked deferred pin release")
	}
	routeScopedUDPAssociations.Lock()
	_, retained = routeScopedUDPAssociations.entries[pinned.slot]
	routeScopedUDPAssociations.Unlock()
	if retained || !pinned.closed.Load() || pinned.sender.ctx.Err() == nil || mapping.acquired != 1 || mapping.released.Load() != 1 || pinned.association.Load() != nil {
		t.Fatal("saturated diagnostic subscriber changed the failed actor's pin custody")
	}
}

package sing_tun

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/sing/common/buf"
	M "github.com/metacubex/sing/common/metadata"
	N "github.com/metacubex/sing/common/network"
	D "github.com/miekg/dns"
)

type testDNSService func(context.Context, *D.Msg) (*D.Msg, error)

func (s testDNSService) ServeMsg(ctx context.Context, q *D.Msg) (*D.Msg, error) {
	return s(ctx, q)
}

func testDNSListener(t *testing.T, service testDNSService) (*Listener, *ListenerHandler) {
	t.Helper()
	gate := NewStartupDispatchGate()
	gate.Release()
	previous := resolver.DefaultService
	resolver.DefaultService = service
	t.Cleanup(func() {
		gate.Abort()
		resolver.DefaultService = previous
	})
	return &Listener{startupGate: gate}, &ListenerHandler{startupGate: gate,
		DnsAddrPorts: []netip.AddrPort{netip.MustParseAddrPort("127.0.0.1:53")}}
}

func testDNSRelay(ctx context.Context, h *ListenerHandler, a dnsAdmission, queued time.Time, mu *sync.Mutex) <-chan *handoffReply {
	raw, _ := new(D.Msg).SetQuestion("service.test.", D.TypeA).Pack()
	packet := buf.NewSize(len(raw))
	packet.Write(raw)
	result := make(chan *handoffReply, 1)
	go func() {
		reply := new(handoffReply)
		var writer N.PacketWriter = reply
		h.relayDnsPacket(ctx, packet, N.ReadWaitOptions{MTU: resolver.SafeDnsPacketSize},
			M.ParseSocksaddr("127.0.0.1:53"), mu, &writer, a, queued)
		result <- reply
	}()
	return result
}

func assertDNSReply(t *testing.T, result <-chan *handoffReply, rcode int) {
	t.Helper()
	select {
	case reply := <-result:
		if rcode < 0 {
			if reply.calls != 0 {
				t.Fatal("wrote after cancellation")
			}
			return
		}
		var answer D.Msg
		if reply.calls != 1 || answer.Unpack(reply.data) != nil || !answer.Response || answer.Rcode != rcode ||
			len(answer.Question) != 1 || answer.Question[0].Name != "service.test." {
			t.Fatalf("wrong DNS result: writes=%d rcode=%d", reply.calls, answer.Rcode)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("relay did not settle")
	}
}

func TestDNSEpochCommitsBeforeOptionalPolicyOnly(t *testing.T) {
	serviceCalled := make(chan struct{}, 2)
	l, h := testDNSListener(t, func(ctx context.Context, q *D.Msg) (*D.Msg, error) {
		serviceCalled <- struct{}{}
		return new(D.Msg).SetReply(q), nil
	})
	g := h.startupGate
	pause := l.PauseForUnderlay()
	business := make(chan error, 1)
	go func() { business <- g.waitForUnderlay(t.Context()) }()
	result := testDNSRelay(t.Context(), h, g.captureDNS(), time.Now(), nil)
	awaitUnderlayWaiters(t, g, 2)
	pause.RoutePublished()
	if len(serviceCalled) != 0 {
		t.Fatal("lookup began before physical commit")
	}
	before := dnsUDP.physical.Load()
	start := time.Now()
	pause.RouteCommitted(true)
	assertDNSReply(t, result, D.RcodeSuccess)
	assertDNSReply(t, testDNSRelay(t.Context(), h, g.captureDNS(), time.Now(), nil), D.RcodeSuccess)
	if len(serviceCalled) != 2 || dnsUDP.physical.Load() != before+2 || l.PendingRouteRefresh() != pause {
		t.Fatal("queries did not use the original resolver before the policy refresh")
	}
	if len(business) != 0 {
		t.Fatal("ordinary traffic escaped the policy gate")
	}
	t.Logf("two DNS replies after physical commit in %v, business still held", time.Since(start))
	pause.RoutePublished()
	if err := <-business; err != nil {
		t.Fatal(err)
	}
}

func TestDNSEpochStaleOrCancelledAnswers(t *testing.T) {
	for _, mode := range []string{"queued", "resolving", "writer", "retired", "session", "expired"} {
		t.Run(mode, func(t *testing.T) {
			entered := make(chan struct{})
			returned := make(chan struct{})
			l, h := testDNSListener(t, func(ctx context.Context, q *D.Msg) (*D.Msg, error) {
				close(entered)
				if mode != "writer" {
					select {
					case <-ctx.Done():
					case <-time.After(3 * time.Second):
					}
				}
				close(returned)
				// Simulate a response winning the cancellation race.
				return new(D.Msg).SetReply(q), nil
			})
			g := h.startupGate
			admission := g.captureDNS()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			queued := time.Now()
			if mode == "expired" {
				queued = queued.Add(-resolver.DefaultDnsRelayTimeout)
			}
			if mode == "queued" {
				l.PauseForUnderlay().RouteCommitted(false)
			}
			var lock sync.Mutex
			lock.Lock()
			result := testDNSRelay(ctx, h, admission, queued, &lock)
			if mode != "queued" && mode != "expired" {
				select {
				case <-entered:
				case <-time.After(time.Second):
					t.Fatal("not resolving")
				}
				if mode == "writer" {
					<-returned
				}
			}
			rc := D.RcodeServerFailure
			switch mode {
			case "retired":
				g.Abort()
				rc = -1
			case "session":
				cancel()
				rc = -1
			case "resolving", "writer":
				first := l.PauseForUnderlay()
				first.RouteCommitted(true)
				next := l.PauseForUnderlay()
				first.RoutePublished()
				next.RouteCommitted(true)
				next.RoutePublished()
			}
			lock.Unlock()
			assertDNSReply(t, result, rc)
			if mode == "queued" || mode == "expired" {
				select {
				case <-entered:
					t.Fatal("stale or timed-out work touched resolver")
				default:
				}
			} else {
				select {
				case <-returned:
				default:
					t.Fatal("handler was not cancelled")
				}
			}
		})
	}
}

func TestDNSEpochTCPStreamRetiresAcrossChange(t *testing.T) {
	l, h := testDNSListener(t, nil)
	peer, conn := net.Pipe()
	defer peer.Close()
	defer conn.Close()
	pause := l.PauseForUnderlay()
	done := make(chan error, 1)
	go func() {
		done <- h.NewConnection(t.Context(), conn, M.Metadata{Destination: M.ParseSocksaddr("127.0.0.1:53")})
	}()
	awaitUnderlayWaiters(t, h.startupGate, 1)
	pause.RouteCommitted(true)
	_ = peer.SetWriteDeadline(time.Now().Add(time.Second))
	if _, err := peer.Write([]byte{0}); err != nil {
		t.Fatal(err)
	}
	pause.RoutePublished()
	l.PauseForUnderlay().RouteCommitted(false)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("stale persistent DNS stream remained blocked")
	}
}

func TestDNSEpochStartupRejectsWithoutInitialization(t *testing.T) {
	g := NewStartupDispatchGate()
	h := &ListenerHandler{startupGate: g}
	start, rejected := dnsUDP.entries.Load(), dnsUDP.startupRejected.Load()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if !errors.Is(h.waitForPacketStart(ctx, true), context.Canceled) {
		t.Fatal("cancellation bypass")
	}
	g.Abort()
	if !errors.Is(h.waitForPacketStart(t.Context(), true), ErrStartupDispatchAborted) {
		t.Fatal("startup bypass")
	}
	if dnsUDP.entries.Load() != start+2 || dnsUDP.startupRejected.Load() != rejected+2 {
		t.Fatal("pre-relay counters missing")
	}
}

func TestPendingHandoffObservationDoesNotReleaseWaiters(t *testing.T) {
	l, _ := testDNSListener(t, func(ctx context.Context, q *D.Msg) (*D.Msg, error) {
		return new(D.Msg).SetReply(q), nil
	})
	check := func(physical, policy bool) {
		t.Helper()
		if p, r := l.PendingHandoff(); p != physical || r != policy {
			t.Fatalf("physical=%t, policy=%t", p, r)
		}
	}
	check(false, false)
	pause := l.PauseForUnderlay()
	check(true, false)
	pause.RoutePublished()
	check(true, false)
	pause.RouteCommitted(true)
	check(false, true)
	pause.RoutePublished()
	check(false, false)
}

func TestOnlyCurrentHandoffCanReportRetirement(t *testing.T) {
	l, _ := testDNSListener(t, nil)
	first := l.PauseForUnderlay()
	first.RouteCommitted(true)
	next := l.PauseForUnderlay()
	if first.Finish(false) || !next.Finish(false) || next.Finish(false) {
		t.Fatal("retirement must belong to the unreleased current pause exactly once")
	}
}

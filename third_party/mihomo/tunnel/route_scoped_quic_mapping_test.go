package tunnel

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"sync/atomic"
	"testing"

	C "github.com/metacubex/mihomo/constant"
)

type changingQUICMapping struct {
	scopedUDPSetupMapping
	stale atomic.Bool
}

func (m *changingQUICMapping) Current() bool { return !m.stale.Load() }

func mappedRetryFixture(t *testing.T) (*routeScopedUDPPacketConn, *routeScopedUDPAttempt, *changingQUICMapping) {
	t.Helper()
	m := &changingQUICMapping{}
	origin := &C.Metadata{NetWork: C.UDP, Host: m.Host(), DstPort: 443, DNSMode: C.DNSFakeIP,
		RouteTargetHostSource: "fake_ip", RouteTargetHostConfidence: "current_mapping", RouteTargetOriginalIP: m.IP().String(), RouteTargetDestinationIsFakeIP: true}
	a, b := scopedQUICFixtureAttempt(newScopedQUICFixtureSocket(), 1), scopedQUICFixtureAttempt(newScopedQUICFixtureSocket(), 2)
	b.association.peer = netip.MustParseAddrPort("203.0.113.7:443")
	for _, v := range []*routeScopedUDPAttempt{a, b} {
		v.association.metadata = origin.Clone()
		v.association.metadata.DstIP = v.association.peer.Addr()
		v.association.facts.PeerIP = v.association.peer.Addr().String()
		v.association.facts.PeerPort = v.association.peer.Port()
	}
	c := scopedQUICFixtureConn(t, a, 2, nil)
	c.mappingPin = m
	c.mapped = &routeScopedUDPMappedTarget{query: origin, source: m}
	c.dialNext = func(ctx context.Context, prior *routeScopedUDPAttempt, q *C.Metadata) (*routeScopedUDPAttempt, error) {
		if prior != a || q != origin || q.DstIP.IsValid() || ctx.Err() != nil {
			t.Error("the previous route supplied the answer")
		}
		return b, nil
	}
	return c, b, m
}

func TestRouteScopedUDPInitialNewPeerRequiresCurrentMapping(t *testing.T) {
	initial := scopedQUICFixtureInitial(t)
	for _, kind := range []string{"no_pin", "unmapped", "host", "port", "private", "original", "answered", "retired", "replaced", "pre_resolved"} {
		t.Run(kind, func(t *testing.T) {
			c, b, m := mappedRetryFixture(t)
			dial := c.dialNext
			var attempts atomic.Int32
			c.dialNext = func(ctx context.Context, prior *routeScopedUDPAttempt, q *C.Metadata) (*routeScopedUDPAttempt, error) {
				attempts.Add(1)
				if kind == "unmapped" {
					return b, nil
				}
				if kind == "replaced" {
					m.stale.Store(true)
				}
				return dial(ctx, prior, q)
			}
			after := true
			switch kind {
			case "no_pin":
				c.mappingPin = nil
				after = false
			case "unmapped":
				c.mapped = nil
			case "host":
				b.association.metadata.Host = "different.example"
			case "port":
				b.association.peer = netip.AddrPortFrom(b.association.peer.Addr(), 8443)
				b.association.metadata.DstPort = 8443
			case "private":
				b.association.peer = netip.MustParseAddrPort("10.9.8.7:443")
				b.association.metadata.DstIP = b.association.peer.Addr()
			case "original":
				b.association.metadata.RouteTargetOriginalIP = "198.18.0.8"
			case "answered":
				b.association.metadata.RouteTargetHostConfidence = "observed"
			case "retired":
				m.stale.Store(true)
				after = false
			case "pre_resolved":
				c.mapped.query.DstIP = c.peer.Addr()
				after = false
			}
			if _, err := c.WriteTo(initial, net.UDPAddrFromAddrPort(c.peer)); err != nil {
				t.Fatal(err)
			}
			if err := c.waitForMappedClose(t); !errors.Is(err, net.ErrClosed) {
				t.Fatal(err)
			}
			if (attempts.Load() != 0) != after || len(b.io.(*scopedQUICFixtureSocket).writes) != 0 {
				t.Fatal("unverified destination admitted", attempts.Load())
			}
		})
	}
}
func (c *routeScopedUDPPacketConn) waitForMappedClose(t *testing.T) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { _, _, err := c.ReadFrom(make([]byte, 32)); done <- err }()
	return scopedQUICFixtureTake(t, done)
}

func TestRouteScopedUDPInitialReplyRestoresOnlyCurrentPeer(t *testing.T) {
	c, b, m := mappedRetryFixture(t)
	addr := net.UDPAddrFromAddrPort(c.peer)
	initial := scopedQUICFixtureInitial(t)
	if _, err := c.WriteTo(initial, addr); err != nil {
		t.Fatal(err)
	}
	next := b.io.(*scopedQUICFixtureSocket)
	if data := scopedQUICFixtureTake(t, next.writes); !bytes.Equal(data, initial) {
		t.Fatal("wrong datagram")
	}
	wire := net.UDPAddrFromAddrPort(b.association.peer)
	var freed atomic.Int32
	next.incoming <- scopedQUICFixtureRead{peer: addr, data: []byte("late"), put: func() { freed.Add(1) }}
	next.incoming <- scopedQUICFixtureRead{peer: wire, data: []byte("reply")}
	data, put, source, err := c.WaitReadFrom()
	if put != nil {
		defer put()
	}
	if err != nil || source.String() != addr.String() || string(data) != "reply" || freed.Load() != 1 || b.redirect == nil || b.redirect.String() != wire.String() {
		t.Fatal("NAT reply, release or wire peer", source, err)
	}
	if f := b.association.MatchedOutcome().Facts(); f.PeerIP != b.association.peer.Addr().String() || f.DownloadBytes != 5 || !f.QUICInitialFallbackUsed {
		t.Fatal("wrong peer in receipt", f)
	}
	if _, err := c.WriteTo([]byte("next"), wire); !errors.Is(err, C.ErrScopedExecutionRevoked) {
		t.Fatal("wire destination accepted from client")
	}
	if _, err := c.WriteTo([]byte("next"), addr); err != nil {
		t.Fatal(err)
	}
	if got := string(scopedQUICFixtureTake(t, next.writes)); got != "next" {
		t.Fatal(got)
	}
	next.incoming <- scopedQUICFixtureRead{peer: addr, data: []byte("unrelated"), err: os.ErrDeadlineExceeded, put: func() { freed.Add(1) }}
	if n, src, err := c.ReadFrom(make([]byte, 32)); !errors.Is(err, os.ErrDeadlineExceeded) || src != nil || n != 0 || freed.Load() != 2 {
		t.Fatal("address restored on unrelated read error", n, src, err)
	}
	if err := c.Close(); err != nil || m.released.Load() != 1 {
		t.Fatal("pin", err, m.released.Load())
	}
}

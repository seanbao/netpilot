// Package transportstats samples the actual egress socket. It holds no
// destination, application data, route, permission, or global connection map.
package transportstats

import (
	"context"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/quic-go"
	"github.com/metacubex/sing/common"
)

// Each sample owns a disjoint interval on one outer connection. Retransmissions
// and QUIC declared losses have different units and must not be added together.
// RTT is for the actual peer (the first hop on a proxy).
type Sample struct {
	Kind                                                          string
	RTT, Deviation, Minimum                                       time.Duration
	Sent, Retransmitted, Lost                                     uint64
	Window                                                        uint32
	Congested, Correction, Shared, Reused, Concurrent, Suppressed bool
	Family                                                        uint8
	AtUnixMS                                                      int64
}

type reading struct {
	rtt, deviation, minimum   time.Duration
	sent, retransmitted, lost uint64
	window                    uint32
	congested                 bool
}

type Session struct {
	kind         string
	family       uint8
	read         func() (reading, bool)
	active       atomic.Int32
	generation   atomic.Uint64
	mu           sync.Mutex
	last, anchor time.Time
	prior        reading
}

func family(a net.Addr) uint8 {
	var ip net.IP
	switch v := a.(type) {
	case *net.TCPAddr:
		ip = v.IP
	case *net.UDPAddr:
		ip = v.IP
	}
	if ip.To4() != nil {
		return 4
	}
	if ip.To16() != nil {
		return 6
	}
	return 0
}

func TCP(conn net.Conn) *Session {
	c, ok := common.Cast[*net.TCPConn](conn)
	if !ok || c == nil {
		return nil
	}
	return &Session{kind: "tcp", family: family(c.RemoteAddr()), read: func() (reading, bool) { return tcpInfo(c) }}
}

func QUIC(c *quic.Conn) *Session {
	if c == nil {
		return nil
	}
	return &Session{kind: "quic", family: family(c.RemoteAddr()), read: func() (reading, bool) {
		select {
		case <-c.HandshakeComplete():
		default:
			return reading{}, false
		}
		v := c.ConnectionStats()
		// The pinned library initializes all three RTTs to 100 ms before
		// its first measurement. A handshake and real packets are required.
		if v.PacketsSent == 0 || v.PacketsReceived == 0 || v.SmoothedRTT == 100*time.Millisecond &&
			v.MinRTT == v.SmoothedRTT && v.LatestRTT == v.SmoothedRTT && v.MeanDeviation == 0 {
			return reading{}, false
		}
		return reading{rtt: v.SmoothedRTT, deviation: v.MeanDeviation, minimum: v.MinRTT, sent: v.PacketsSent, lost: v.PacketsLost}, true
	}}
}

// Slot is local to one leaf dial. Session owners attach their exact connection
// under the same lock/gate that returns the stream. Never look up a client's
// "current" session later: it may have reconnected by the time a stream ends.
type Slot struct{ pending atomic.Pointer[Stream] }
type slotKey struct{}
type binding struct {
	slot       *Slot
	generation uint64
}

func (b *Slot) ContextForUnderlay(ctx context.Context, generation uint64) context.Context {
	// Zero is a real initial network generation. Reserve the zero token
	// for an unbound session only.
	return context.WithValue(ctx, slotKey{}, binding{b, generation + 1})
}
func (b *Slot) Context(ctx context.Context) context.Context {
	return b.ContextForUnderlay(ctx, 0)
}
func (s *Session) Bind(ctx context.Context, reused bool) {
	if s == nil || ctx == nil {
		return
	}
	if b, ok := ctx.Value(slotKey{}).(binding); ok && b.slot != nil {
		s.generation.CompareAndSwap(0, b.generation)
		if b.generation == 0 || s.generation.Load() != b.generation {
			b.slot.pending.Store(nil)
			return
		}
		if reused && s.active.Load() == 0 {
			s.prime(time.Now())
		}
		b.slot.pending.Store(&Stream{session: s, shared: true, reused: reused})
	}
}

// A prewarmed connection may have transferred bytes before the first
// scoped visit. Anchor cumulative counters at stream allocation, without
// spending a vote. A real reply must still be observed after this read.
func (m *Session) prime(now time.Time) {
	if !m.mu.TryLock() {
		return
	}
	defer m.mu.Unlock()
	if !m.anchor.IsZero() && now.Sub(m.anchor) <= 90*time.Second {
		return
	}
	if r, ok := m.read(); ok && r.rtt > 0 {
		m.prior, m.anchor, m.last = r, now, time.Time{}
	}
}

// Promote counts only admitted streams, never losing speculative sockets.
func (b *Slot) Promote() *Stream {
	s := b.pending.Swap(nil)
	if s != nil {
		s.concurrent = s.session.active.Add(1) > 1
	}
	return s
}
func Dedicated(conn net.Conn) *Stream {
	if s := TCP(conn); s != nil {
		return &Stream{session: s}
	}
	return nil
}

type Stream struct {
	session                    *Session
	shared, reused, concurrent bool
	ended                      atomic.Bool
}

func (s *Stream) End() {
	if s != nil && s.shared && s.ended.CompareAndSwap(false, true) {
		s.session.active.Add(-1)
	}
}

// The relay never waits behind another reader. A pooled connection with many
// streams gets at most one vote per second, including across TCP and UDP.
func (s *Stream) Sample(now time.Time) Sample {
	if s == nil || s.ended.Load() {
		return Sample{}
	}
	m := s.session
	v := Sample{Kind: m.kind, Family: m.family, Shared: s.shared, Reused: s.reused, Concurrent: s.concurrent || m.active.Load() > 1}
	if !m.mu.TryLock() {
		v.Suppressed = true
		return v
	}
	defer m.mu.Unlock()
	if !m.last.IsZero() && now.Sub(m.last) < time.Second {
		v.Suppressed = true
		return v
	}
	r, ok := m.read()
	if !ok || r.rtt <= 0 || r.rtt > 120*time.Second || r.deviation < 0 || r.minimum < 0 {
		return v
	}
	prev := m.prior
	// An unmeasured pooled session can carry traffic from before this
	// observation. Do not charge its lifetime counters to the new scope.
	unbounded := s.shared && (s.reused && m.anchor.IsZero() || !m.anchor.IsZero() && (now.Before(m.anchor) || now.Sub(m.anchor) > 90*time.Second))
	m.prior, m.last, m.anchor = r, now, now
	if unbounded {
		v.Correction = true
		return v
	}
	if r.sent < prev.sent || r.retransmitted < prev.retransmitted {
		// A counter reset or a wrap is not a very large burst of loss.
		v.Correction = true
		return v
	}
	if prev.rtt != 0 && r.sent == prev.sent && r.sent != 0 {
		v.Suppressed = true
		return v
	}
	v.AtUnixMS = now.UnixMilli()
	v.RTT, v.Deviation, v.Minimum = r.rtt, r.deviation, r.minimum
	v.Window, v.Congested = r.window, r.congested
	v.Sent, v.Retransmitted = r.sent-prev.sent, r.retransmitted-prev.retransmitted
	if r.lost >= prev.lost {
		v.Lost = r.lost - prev.lost
	} else {
		// quic-go can retract a previously declared loss on a late ACK.
		v.Correction = true
	}
	return v
}

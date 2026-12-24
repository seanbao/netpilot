package tunnel

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/pool"
	"github.com/metacubex/mihomo/common/transportstats"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/sniffer"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

const (
	maxQUICInitialBufferPackets          = 4
	maxQUICInitialBufferBytes            = 8192
	defaultRouteScopedQUICInitialTimeout = 700 * time.Millisecond
)

var testRouteScopedQUICInitialTimeout atomic.Int64

// SetRouteScopedQUICInitialTimeoutForTesting sets the wait for new associations
// and returns a function to restore the previous value.
func SetRouteScopedQUICInitialTimeoutForTesting(timeout time.Duration) func() {
	previous := testRouteScopedQUICInitialTimeout.Swap(int64(timeout))
	return func() { testRouteScopedQUICInitialTimeout.Store(previous) }
}

func routeScopedQUICInitialTimeout() time.Duration {
	if timeout := time.Duration(testRouteScopedQUICInitialTimeout.Load()); timeout > 0 {
		return timeout
	}
	return defaultRouteScopedQUICInitialTimeout
}

// Each attempt keeps its own peer receipt, byte counters and monitor tracker.
// Only the scoped ingress association and its DNS pin span a replacement.
type routeScopedUDPAttempt struct {
	meter       *transportstats.Stream
	raw, io     C.PacketConn
	association *RouteScopedUDPAssociation
	tracker     statistic.Tracker
	redirect    *net.UDPAddr // Immutable wire destination if the pinned name resolved differently.
	ordinal     uint32
	closeOnce   sync.Once
	closeErr    error

	// Protected by the owning association's mu.
	pendingWrite, firstWrite, firstReply time.Time
	establishedAt                        time.Time
	sent, received                       uint64
	fallbackUsed                         bool
	opening                              *scopedQUICOpening
	ring                                 routeScopedUDPRing
	samplingControl                      func() bool
	samplingStopped                      bool
}

type routeScopedUDPRing struct {
	start     time.Time
	slots     [8]RouteScopedUDPWindow
	published int64
}

func (r *routeScopedUDPRing) record(now time.Time, bytes int, upload bool) {
	if bytes < 0 || r.start.IsZero() || now.Before(r.start) {
		return
	}
	index := int64(now.Sub(r.start) / time.Second)
	slot := &r.slots[index%int64(len(r.slots))]
	if slot.Sequence != index+1 {
		*slot = RouteScopedUDPWindow{Sequence: index + 1, StartedUnixNS: r.start.Add(time.Duration(index) * time.Second).UnixNano(), Elapsed: time.Second}
	}
	if upload {
		slot.UploadBytes += uint64(bytes)
		slot.UploadPackets++
	} else {
		slot.DownloadBytes += uint64(bytes)
		slot.DownloadPackets++
	}
}

// Snapshot before reusing a slot. Sequence numbers include idle seconds.
// A partial tail never becomes a short one-second measurement at close.
func (r *routeScopedUDPRing) completed(now time.Time) []RouteScopedUDPWindow {
	if r.start.IsZero() {
		return nil
	}
	end := int64(now.Sub(r.start) / time.Second)
	if end <= r.published {
		return nil
	}
	var windows []RouteScopedUDPWindow
	for _, w := range r.slots {
		if w.Sequence > 0 && w.Sequence <= end {
			windows = append(windows, w)
		}
	}
	slices.SortFunc(windows, func(a, b RouteScopedUDPWindow) int { return cmp.Compare(a.Sequence, b.Sequence) })
	r.published = end
	return windows
}

func (a *routeScopedUDPAttempt) sampling() bool {
	if !a.samplingStopped && a.samplingControl != nil && !a.samplingControl() {
		a.samplingStopped = true
		a.ring = routeScopedUDPRing{}
	}
	return !a.samplingStopped
}

func (a *routeScopedUDPAttempt) completedOutcome(now time.Time) *RouteScopedUDPOutcome {
	matched := a.association.MatchedOutcome()
	if matched == nil || !a.sampling() {
		return nil
	}
	windows := a.ring.completed(now)
	// The original wire receipt has millisecond precision. Keep the exact
	// monotonic establishment boundary here, including reply-before-write.
	windows = slices.DeleteFunc(windows, func(w RouteScopedUDPWindow) bool {
		return a.ring.start.Add(time.Duration(w.Sequence-1) * time.Second).Before(a.establishedAt)
	})
	if len(windows) == 0 {
		return nil
	}
	f := matched.facts
	f.Kind, f.ObservedAtUnixMS = "datagram_windows", now.UnixMilli()
	return &RouteScopedUDPOutcome{association: a.association, facts: f, windows: windows}
}

func (a *routeScopedUDPAttempt) closeSocket() error {
	_, err := a.closeTrackedSocket()
	return err
}

// Only the caller that actually retired the socket can report a cutoff.
func (a *routeScopedUDPAttempt) closeTrackedSocket() (bool, error) {
	closed := false
	a.closeOnce.Do(func() {
		closed = true
		a.meter.End()
		a.closeErr = a.raw.Close()
		a.association.closedAt.Store(time.Now().UnixMilli())
		if a.tracker != nil {
			statistic.DefaultManager.Leave(a.tracker)
		}
	})
	return closed, a.closeErr
}

func (a *routeScopedUDPAttempt) publish(outcome *RouteScopedUDPOutcome) {
	a.association.actor.publishUDPOutcome(outcome)
}

func (a *routeScopedUDPAttempt) outcome(kind, initialState string, up, down uint64) *RouteScopedUDPOutcome {
	var elapsed uint32
	if !a.firstWrite.IsZero() && !a.firstReply.IsZero() {
		ms := a.firstReply.Sub(a.firstWrite).Milliseconds()
		switch {
		case ms < 1:
			elapsed = 1
		case ms > 120000:
			elapsed = 120000
		default:
			elapsed = uint32(ms)
		}
	}
	return &RouteScopedUDPOutcome{association: a.association, matched: kind == "datagram_bidirectional",
		facts: RouteScopedUDPOutcomeFacts{RouteScopedUDPAssociationFacts: a.association.Facts(), Kind: kind,
			ObservedAtUnixMS: time.Now().UnixMilli(), UploadBytes: up, DownloadBytes: down,
			FirstReplyElapsedMS: elapsed, QUICInitialState: initialState,
			QUICInitialFallbackUsed: a.fallbackUsed, QUICInitialAttemptCount: a.ordinal}}
}

func (a *routeScopedUDPAttempt) matchedOutcome(initialState string) *RouteScopedUDPOutcome {
	if a.association.MatchedOutcome() != nil || a.sent == 0 || a.received == 0 {
		return nil
	}
	sample := a.meter.Sample(time.Now())
	outcome := a.outcome("datagram_bidirectional", initialState, a.sent, a.received)
	outcome.transport = sample
	if a.ordinal == 1 && !a.fallbackUsed && (initialState == sniffer.QUICInitialV1 || initialState == sniffer.QUICInitialV2) {
		outcome.progress = &scopedQUICProgress{}
		a.opening = &scopedQUICOpening{signal: outcome.progress}
		reviews.udpQUICOpenReplies.Add(1)
	}
	if a.fallbackUsed && !a.firstWrite.IsZero() && !a.firstReply.Before(a.firstWrite) {
		reviews.udpRescueReplies.Add(1)
		reviews.udpRescueReplyMicros.Add(a.firstReply.Sub(a.firstWrite).Microseconds())
	}
	a.establishedAt = time.Now()
	a.association.matched.Store(outcome)
	return outcome
}

// Only after a matched Initial. Ignore coalesced long-header datagrams,
// truncated reads and unfamiliar forms. The visible header is a conservative
// sign of progress (RFC 9000, 17.3.1), never proof of HTTP or TLS success.
func scopedQUICHeader(data []byte, n int) bool {
	return n >= 21 && n <= len(data) && data[0]&0x40 != 0
}

func scopedQUICShortHeader(data []byte, n int) bool {
	return scopedQUICHeader(data, n) && data[0]&0x80 == 0
}

// The ingress sender retains its original NAT handle. Only a verified,
// pinned fake address can represent another public answer for the same
// name and port. No reply has reached the client during this transition.
type routeScopedUDPMappedTarget struct {
	query  *C.Metadata
	source resolver.FakeIPMappingObservation
}

func (m *routeScopedUDPMappedTarget) current(a *RouteScopedUDPAssociation) bool {
	if m.source == nil || m.query == nil || a == nil || a.metadata == nil {
		return false
	}
	id := m.query.RouteTargetIdentity()
	peer := a.peer
	return id.DestinationIsFakeIP && id.HostSource == "fake_ip" && id.HostConfidence == "current_mapping" &&
		m.query.DNSMode == C.DNSFakeIP && !m.query.DstIP.IsValid() && m.query.Host != "" &&
		m.source.IP().String() == id.OriginalIP && sameRouteTargetHost(m.source.Host(), id.Host) &&
		sameRouteTargetHost(m.query.Host, id.Host) && a.metadata.RouteTargetIdentity() == id &&
		a.metadata.AddrPort() == peer && peer.Port() == m.query.DstPort && peer.Addr().IsGlobalUnicast() &&
		!peer.Addr().IsPrivate() && !resolver.IsFakeIP(peer.Addr()) && m.source.Current()
}

type routeScopedUDPPacketConn struct {
	peer           netip.AddrPort
	ctx            context.Context // Bounds new dials, independent of a held socket's lifetime.
	cancel         context.CancelFunc
	timeout        time.Duration
	challengerWait time.Duration
	attemptLimit   uint32
	dialNext       func(context.Context, *routeScopedUDPAttempt, *C.Metadata) (*routeScopedUDPAttempt, error)
	track          func(*routeScopedUDPAttempt) bool
	mappingPin     resolver.FakeIPMappingPin
	mapped         *routeScopedUDPMappedTarget

	// writeMu serializes client writes and replay. mu arbitrates replies, writes
	// and expiry. Close never waits for writeMu, and retry closes the old socket
	// before waiting for its last writer. No packet I/O or observer runs under mu.
	writeMu   sync.Mutex
	mu        sync.Mutex
	active    *routeScopedUDPAttempt
	closed    bool
	closeOnce sync.Once

	readDeadline, writeDeadline time.Time
	transition                  chan struct{} // Readers and writers wait while no socket is usable.
	inspected, pinned           bool
	initialState                string
	initialConnection           sniffer.QUICInitialConnectionID
	buffer                      [][]byte
	bufferBytes                 int
	nextHello, bufferRolls      int
	timer                       *time.Timer
}

var _ C.PacketConn = (*routeScopedUDPPacketConn)(nil)

func (c *routeScopedUDPPacketConn) stopTimerLocked() {
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
}

func (c *routeScopedUDPPacketConn) disarmLocked() {
	// Hold the ticket across a permitted QUIC Initial retry. Once pinned
	// or closed there can be no further allocation, even on a long stream.
	if !c.pinned && c.active != nil && c.active.association != nil {
		c.active.association.actor.completeSelection()
	}
	c.pinned = true
	c.stopTimerLocked()
	c.buffer = nil
	c.bufferBytes, c.nextHello = 0, 0
	c.cancel()
}

func (c *routeScopedUDPPacketConn) fitsInitialBufferLocked(data []byte) bool {
	return len(c.buffer) < maxQUICInitialBufferPackets && len(data) <= maxQUICInitialBufferBytes-c.bufferBytes
}

// A fragmented ClientHello can occupy two datagrams. The client can send
// both again at 200 and 600 ms, before the first 700 ms fallback deadline.
// Retain the first flight when a new, independently verified ClientHello
// follows a buffered retry. A fresh upstream may need the original start.
// Only drop whole runs, never single fragments. The deadline never moves,
// and the limit on shifts spans all sockets of this association.
func (c *routeScopedUDPPacketConn) canAdvanceInitialLocked() bool {
	return c.nextHello > 0 && c.bufferRolls < MaxRouteScopedUDPAttempts-1
}

func (c *routeScopedUDPPacketConn) bufferInitialLocked(data []byte, startsHello bool) bool {
	fresh := startsHello && len(c.buffer) > 0 && !slices.ContainsFunc(c.buffer, func(b []byte) bool { return bytes.Equal(b, data) })
	if !c.fitsInitialBufferLocked(data) {
		if !c.canAdvanceInitialLocked() {
			return false
		}
		first, last := 0, c.nextHello
		if fresh {
			first, last = c.nextHello, len(c.buffer)
		}
		for _, packet := range c.buffer[first:last] {
			c.bufferBytes -= len(packet)
		}
		c.buffer = slices.Delete(c.buffer, first, last)
		c.nextHello = 0
		c.bufferRolls++
		if !c.fitsInitialBufferLocked(data) {
			return false
		}
	}
	if fresh {
		c.nextHello = len(c.buffer)
	}
	c.buffer = append(c.buffer, bytes.Clone(data))
	c.bufferBytes += len(data)
	return true
}

func (c *routeScopedUDPPacketConn) inspectWriteLocked(a *routeScopedUDPAttempt, data []byte, info sniffer.QUICInitialFallbackInfo) {
	if c.pinned {
		return
	}
	if !c.inspected {
		c.initialState = info.State
		c.initialConnection = info.Connection
		c.inspected = true
		if !info.StartsClientHello {
			c.disarmLocked()
			return
		}
	}
	if a.ordinal >= c.attemptLimit || info.CoalescedZeroRTT || !info.InitialOnly ||
		c.initialConnection != info.Connection || !c.bufferInitialLocked(data, info.StartsClientHello) {
		c.disarmLocked()
	}
}

func (c *routeScopedUDPPacketConn) beginRetryLocked(a *routeScopedUDPAttempt, timedOut bool) bool {
	if c.closed || c.active != a || c.transition != nil || len(c.buffer) == 0 ||
		a.ordinal >= c.attemptLimit || c.ctx.Err() != nil {
		return false
	}
	c.stopTimerLocked()
	c.transition = make(chan struct{})
	go c.retry(a, timedOut)
	return true
}

func (c *routeScopedUDPPacketConn) retry(prior *routeScopedUDPAttempt, timedOut bool) {
	// A Close error leaves socket custody uncertain. Only an already-closed
	// error can be treated as a completed close.
	closeErr := prior.closeSocket()
	c.writeMu.Lock()
	c.writeMu.Unlock()

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	closed := closeErr == nil || errors.Is(closeErr, net.ErrClosed)
	retry := closed && len(c.buffer) > 0 && c.ctx.Err() == nil
	var outcome *RouteScopedUDPOutcome
	// A shorter exploratory allowance is not a measured full timeout.
	// It may yield to the incumbent but never cools down a healthy path.
	if retry && timedOut && prior.sent > 0 && !(prior.ordinal == 1 && c.challengerWait > 0) {
		outcome = prior.outcome("quic_initial_timeout", c.initialState, prior.sent, 0)
		prior.association.timedOut.Store(outcome)
	} else {
		outcome = prior.outcome("association_closed", c.initialState, 0, 0)
	}
	c.mu.Unlock()
	prior.publish(outcome)
	if !retry || c.ctx.Err() != nil {
		_ = c.Close()
		return
	}

	query := prior.association.metadata
	if c.mapped != nil {
		if c.mappingPin == nil || !c.mapped.current(prior.association) {
			_ = c.Close()
			return
		}
		// Start again from the admitted unresolved name. The adapter
		// applies its own resolver. Never copy the previous route's IP.
		query = c.mapped.query
	}
	start := time.Now()
	next, err := c.dialNext(c.ctx, prior, query)
	reviews.udpRescueSetups.Add(1)
	reviews.udpRescueSetupMicros.Add(time.Since(start).Microseconds())
	if err != nil || next == nil {
		reviews.recordRescueSetupError(c.ctx, err)
		_ = c.Close()
		return
	}
	validPeer := next.association.peer == c.peer
	if c.mapped != nil {
		validPeer = c.mapped.current(next.association)
		if validPeer && next.association.peer != c.peer {
			next.redirect = net.UDPAddrFromAddrPort(next.association.peer)
		}
	}
	c.writeMu.Lock()
	c.mu.Lock()
	if c.closed || len(c.buffer) == 0 || c.ctx.Err() != nil || !validPeer {
		outcome := next.outcome("association_closed", c.initialState, 0, 0)
		c.mu.Unlock()
		c.writeMu.Unlock()
		_ = next.closeSocket()
		next.publish(outcome)
		_ = c.Close()
		return
	}
	_ = next.io.SetReadDeadline(c.readDeadline)
	_ = next.io.SetWriteDeadline(c.writeDeadline)
	next.fallbackUsed = true
	c.active = next
	if c.track != nil && !c.track(next) {
		c.mu.Unlock()
		c.writeMu.Unlock()
		_ = c.Close()
		return
	}
	batch := slices.Clone(c.buffer) // The datagrams are already privately owned and immutable.
	close(c.transition)
	c.transition = nil
	c.mu.Unlock()

	// A reply can pin this socket while replay is in progress. The remaining
	// Initial fragments still belong to this attempt and precede new writes.
	addr := net.UDPAddrFromAddrPort(next.association.peer)
	var matched *RouteScopedUDPOutcome
	for _, data := range batch {
		c.mu.Lock()
		if c.closed || c.transition != nil {
			c.mu.Unlock()
			break
		}
		next.pendingWrite = time.Now()
		c.mu.Unlock()
		n, err, outcome, windows := c.writePacket(next, data, addr, true)
		next.publish(windows)
		if outcome != nil {
			matched = outcome
		}
		if err != nil || n != len(data) {
			break
		}
	}
	c.mu.Lock()
	if next.ordinal == c.attemptLimit {
		c.disarmLocked()
	}
	c.mu.Unlock()
	c.writeMu.Unlock()
	next.publish(matched)
}

func (c *routeScopedUDPPacketConn) writePacket(a *routeScopedUDPAttempt, data []byte, addr net.Addr, replay bool) (int, error, *RouteScopedUDPOutcome, *RouteScopedUDPOutcome) {
	n, err := a.io.WriteTo(data, addr)
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	var windows *RouteScopedUDPOutcome
	if !c.closed && c.active == a && c.transition == nil {
		windows = a.completedOutcome(now)
	}
	if err == nil && n == len(data) && n > 0 {
		if a.firstWrite.IsZero() {
			a.firstWrite = a.pendingWrite
			if len(c.buffer) > 0 && !c.closed && c.transition == nil && a.ordinal < c.attemptLimit {
				wait := c.timeout
				early := a.ordinal == 1 && c.challengerWait > 0
				if early {
					wait = c.challengerWait
				}
				c.timer = time.AfterFunc(wait, func() {
					c.mu.Lock()
					if c.beginRetryLocked(a, true) {
						reviews.udpRescueTimers.Add(1)
						reviews.udpRescueWaitMicros.Add(time.Since(now).Microseconds())
						if early {
							reviews.udpRescueEarly.Add(1)
						}
					}
					c.mu.Unlock()
				})
			}
		}
		a.sent += uint64(n)
		if a.opening != nil && !replay && !c.closed && c.active == a && c.transition == nil && scopedQUICHeader(data, n) {
			if now.Sub(a.firstReply) <= quicOpeningWatch {
				a.opening.sent(now, scopedQUICShortHeader(data, n))
			} else if a.opening.signal.waitingSince.Load() == 0 {
				a.opening = nil
			}
		}
	} else {
		if a.sent == 0 && (err != nil || n != len(data)) {
			a.received, a.firstReply = 0, time.Time{}
			a.ring = routeScopedUDPRing{}
		}
		if err != nil && !errors.Is(err, os.ErrDeadlineExceeded) {
			c.beginRetryLocked(a, false)
		}
	}
	// Zero-length UDP is a complete packet. It counts in the mean
	// packet size but cannot establish reachability or arm an Initial.
	if !replay && err == nil && n == len(data) && !c.closed && c.active == a && c.transition == nil && a.sampling() {
		if a.ring.start.IsZero() {
			a.ring.start = a.firstWrite
			if a.ring.start.IsZero() {
				a.ring.start = now
			}
		}
		a.ring.record(now, n, true)
	}
	a.pendingWrite = time.Time{}
	return n, err, a.matchedOutcome(c.initialState), windows
}

func (c *routeScopedUDPPacketConn) WriteTo(data []byte, addr net.Addr) (int, error) {
	if peer, ok := routePacketPeer(addr); !ok || peer != c.peer {
		return 0, C.ErrScopedExecutionRevoked
	}
	var info sniffer.QUICInitialFallbackInfo
	classified := false
	for {
		c.writeMu.Lock()
		c.mu.Lock()
		if !classified && !c.closed && c.transition == nil && !c.pinned &&
			(!c.inspected || c.fitsInitialBufferLocked(data) ||
				len(data) <= maxQUICInitialBufferBytes && c.canAdvanceInitialLocked()) {
			c.mu.Unlock()
			info, _ = sniffer.ClassifyQUICInitialForFallback(data)
			classified = true
			c.mu.Lock()
		}
		if c.closed {
			c.mu.Unlock()
			c.writeMu.Unlock()
			return 0, net.ErrClosed
		}
		if wait := c.transition; wait != nil {
			c.mu.Unlock()
			c.writeMu.Unlock()
			<-wait
			continue
		}
		a := c.active
		c.inspectWriteLocked(a, data, info)
		if len(data) > 0 {
			a.pendingWrite = time.Now()
		}
		c.mu.Unlock()
		if a.redirect != nil {
			addr = a.redirect
		}
		n, err, outcome, windows := c.writePacket(a, data, addr, false)
		c.writeMu.Unlock()
		a.publish(outcome)
		a.publish(windows)
		return n, err
	}
}

func (c *routeScopedUDPPacketConn) waitActive() (*routeScopedUDPAttempt, error) {
	for {
		c.mu.Lock()
		a, wait, closed := c.active, c.transition, c.closed
		c.mu.Unlock()
		if closed {
			return nil, net.ErrClosed
		}
		if wait == nil {
			return a, nil
		}
		<-wait
	}
}

func (c *routeScopedUDPPacketConn) readResult(a *routeScopedUDPAttempt, n int, addr net.Addr, err error, complete bool, wire []byte) (bool, *RouteScopedUDPOutcome, *RouteScopedUDPOutcome) {
	peer, ok := routePacketPeer(addr)
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if c.closed || c.active != a || c.transition != nil {
		return false, nil, nil
	}
	var windows *RouteScopedUDPOutcome
	if ok && peer == a.association.peer && (err == nil || n > 0) {
		c.disarmLocked()
		if complete && err == nil && (a.sent > 0 && !now.Before(a.firstWrite) || !a.pendingWrite.IsZero() && !now.Before(a.pendingWrite)) {
			if n > 0 {
				if a.firstReply.IsZero() {
					a.firstReply = now
				}
				a.received += uint64(n)
				if a.opening != nil && scopedQUICHeader(wire, n) {
					short := scopedQUICShortHeader(wire, n)
					done := false
					if now.Sub(a.firstReply) > quicOpeningWatch {
						done = a.opening.lateDelivery(short, n)
					} else {
						done = a.opening.reply(now, short, n)
					}
					if done {
						a.opening = nil
					}
				}
			}
			if a.sampling() {
				if a.ring.start.IsZero() {
					a.ring.start = a.firstWrite
					if a.ring.start.IsZero() {
						a.ring.start = a.pendingWrite
					}
				}
				windows = a.completedOutcome(now)
				a.ring.record(now, n, false)
			}
		}
		return true, a.matchedOutcome(c.initialState), windows
	}
	if err != nil {
		return errors.Is(err, os.ErrDeadlineExceeded) || !c.beginRetryLocked(a, false), nil, nil
	}
	// A wrong-peer packet must not reach the client while a socket swap is
	// still possible. Never treat another source as an answer for a
	// translated peer. Other sockets retain ordinary UDP forwarding.
	return a.association.peer == c.peer && (c.pinned || a.ordinal == c.attemptLimit), nil, nil
}

func (c *routeScopedUDPPacketConn) readPacket(limit int, read func(C.PacketConn) (int, func(), net.Addr, []byte, error)) (int, func(), net.Addr, error) {
	for {
		a, err := c.waitActive()
		if err != nil {
			return 0, nil, nil, err
		}
		n, put, peer, wire, err := read(a.io)
		complete := limit < 0 || n <= limit
		if !complete {
			n = limit
		}
		deliver, outcome, windows := c.readResult(a, n, peer, err, complete, wire)
		a.publish(outcome)
		a.publish(windows)
		if deliver {
			// Only a reply from the actual attempted destination is
			// restored to the sender's stable NAT handle.
			if a.redirect != nil {
				// A read error can carry bytes as well as an address. Do
				// not translate an unrelated packet, even on the last leg.
				if err != nil {
					if from, ok := routePacketPeer(peer); !ok || from != a.association.peer {
						return 0, put, nil, err
					}
				}
				peer = net.UDPAddrFromAddrPort(c.peer)
			}
			return n, put, peer, err
		}
		if put != nil {
			put()
		}
	}
}

func (c *routeScopedUDPPacketConn) ReadFrom(data []byte) (int, net.Addr, error) {
	// PacketConn does not report MSG_TRUNC. Probe one extra byte so a
	// successful truncated read cannot masquerade as a complete datagram.
	scratch := data
	if len(data) < 65535 {
		scratch = pool.Get(len(data) + 1)
		defer pool.Put(scratch)
	}
	n, _, addr, err := c.readPacket(len(data), func(pc C.PacketConn) (int, func(), net.Addr, []byte, error) {
		n, addr, err := pc.ReadFrom(scratch)
		return n, nil, addr, scratch, err
	})
	if len(scratch) != len(data) && n > 0 {
		copy(data, scratch[:n])
	}
	return n, addr, err
}

func (c *routeScopedUDPPacketConn) WaitReadFrom() ([]byte, func(), net.Addr, error) {
	var data []byte
	_, put, addr, err := c.readPacket(-1, func(pc C.PacketConn) (int, func(), net.Addr, []byte, error) {
		var put func()
		var addr net.Addr
		var err error
		data, put, addr, err = pc.WaitReadFrom()
		return len(data), put, addr, data, err
	})
	if err != nil {
		if put != nil {
			put()
		}
		return nil, nil, addr, err
	}
	return data, put, addr, nil
}

// CloseTrackedTransport closes the transport represented by a tracker. A scoped UDP
// association can replace its egress while a caller still holds the previous tracker.
func CloseTrackedTransport(tracker statistic.Tracker) (bool, error) {
	if tracked, ok := tracker.(interface{ Upstream() any }); ok {
		if scoped, ok := tracked.Upstream().(*routeScopedUDPPacketConn); ok {
			return scoped.closeTrackedEgress(tracker)
		}
	}
	return true, tracker.Close()
}

func (c *routeScopedUDPPacketConn) closeTrackedEgress(tracker statistic.Tracker) (bool, error) {
	c.mu.Lock()
	active := c.active
	current := !c.closed && active.tracker == tracker
	c.mu.Unlock()
	if !current {
		return false, nil
	}
	return active.closeTrackedSocket()
}

func (c *routeScopedUDPPacketConn) Close() (err error) {
	c.closeOnce.Do(func() {
		c.mu.Lock()
		c.closed = true
		if c.transition != nil {
			close(c.transition)
			c.transition = nil
		}
		c.disarmLocked()
		a := c.active
		windows := a.completedOutcome(time.Now())
		outcome := a.outcome("association_closed", c.initialState, 0, 0)
		c.mu.Unlock()
		err = a.closeSocket()
		if c.mappingPin != nil {
			c.mappingPin.Release()
		}
		a.publish(windows)
		a.publish(outcome)
	})
	return err
}

func (c *routeScopedUDPPacketConn) activeConn() C.PacketConn {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.active.raw
}

func (c *routeScopedUDPPacketConn) LocalAddr() net.Addr { return c.activeConn().LocalAddr() }
func (c *routeScopedUDPPacketConn) RemoteDestination() string {
	return c.activeConn().RemoteDestination()
}
func (c *routeScopedUDPPacketConn) Chains() C.Chain         { return c.activeConn().Chains() }
func (c *routeScopedUDPPacketConn) ProviderChains() C.Chain { return c.activeConn().ProviderChains() }
func (c *routeScopedUDPPacketConn) AppendToChains(adapter C.ProxyAdapter) {
	c.activeConn().AppendToChains(adapter)
}

func (c *routeScopedUDPPacketConn) ResolveUDP(ctx context.Context, metadata *C.Metadata) error {
	return c.activeConn().ResolveUDP(ctx, metadata)
}

func (c *routeScopedUDPPacketConn) SetReadDeadline(t time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.readDeadline = t
	return c.active.raw.SetReadDeadline(t)
}

func (c *routeScopedUDPPacketConn) SetWriteDeadline(t time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.writeDeadline = t
	return c.active.raw.SetWriteDeadline(t)
}

func (c *routeScopedUDPPacketConn) SetDeadline(t time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.readDeadline, c.writeDeadline = t, t
	return c.active.raw.SetDeadline(t)
}

// Failures are local to setting up the new socket. Preserve terminal
// classification and distinguish a changed owner or cancellation from
// an actual adapter error. No error message or address is retained.
func (r *selectionReviewTotals) recordRescueSetupError(ctx context.Context, err error) {
	r.udpRescueSetupErrors.Add(1)
	switch {
	case errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled):
		r.udpRescueCancelled.Add(1)
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, errRouteScopedUDPAttemptBudget):
		r.udpRescueDeadline.Add(1)
	case errors.Is(err, C.ErrScopedExecutionRevoked) || errors.Is(err, C.ErrTransferPathChanged) || errors.Is(err, errRouteScopedUDPReturnedConnection):
		r.udpRescueGuarded.Add(1)
	default:
		r.udpRescueSetupFailed.Add(1)
	}
}

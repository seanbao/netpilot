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
	raw, io     C.PacketConn
	association *RouteScopedUDPAssociation
	tracker     statistic.Tracker
	ordinal     uint32
	closeOnce   sync.Once
	closeErr    error

	// Protected by the owning association's mu.
	pendingWrite, firstWrite, firstReply time.Time
	establishedAt                        time.Time
	sent, received                       uint64
	fallbackUsed                         bool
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
	outcome := a.outcome("datagram_bidirectional", initialState, a.sent, a.received)
	a.establishedAt = time.Now()
	a.association.matched.Store(outcome)
	return outcome
}

type routeScopedUDPPacketConn struct {
	peer         netip.AddrPort
	ctx          context.Context // Bounds new dials, independent of a held socket's lifetime.
	cancel       context.CancelFunc
	timeout      time.Duration
	attemptLimit uint32
	dialNext     func(context.Context, *routeScopedUDPAttempt) (*routeScopedUDPAttempt, error)
	track        func(*routeScopedUDPAttempt) bool
	mappingPin   resolver.FakeIPMappingPin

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
	c.pinned = true
	c.stopTimerLocked()
	c.buffer = nil
	c.bufferBytes = 0
	c.cancel()
}

func (c *routeScopedUDPPacketConn) fitsInitialBufferLocked(data []byte) bool {
	return len(c.buffer) < maxQUICInitialBufferPackets && len(data) <= maxQUICInitialBufferBytes-c.bufferBytes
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
	if a.ordinal >= c.attemptLimit || !c.fitsInitialBufferLocked(data) ||
		info.CoalescedZeroRTT || !info.InitialOnly || c.initialConnection != info.Connection {
		c.disarmLocked()
		return
	}
	c.buffer = append(c.buffer, bytes.Clone(data))
	c.bufferBytes += len(data)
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
	if retry && timedOut && prior.sent > 0 {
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

	next, err := c.dialNext(c.ctx, prior)
	if err != nil || next == nil {
		_ = c.Close()
		return
	}
	c.writeMu.Lock()
	c.mu.Lock()
	if c.closed || len(c.buffer) == 0 || c.ctx.Err() != nil || next.association.peer != c.peer {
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
	addr := net.UDPAddrFromAddrPort(c.peer)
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
				c.timer = time.AfterFunc(c.timeout, func() {
					c.mu.Lock()
					c.beginRetryLocked(a, true)
					c.mu.Unlock()
				})
			}
		}
		a.sent += uint64(n)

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
		if !classified && !c.closed && c.transition == nil && !c.pinned && (!c.inspected || c.fitsInitialBufferLocked(data)) {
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

func (c *routeScopedUDPPacketConn) readResult(a *routeScopedUDPAttempt, n int, addr net.Addr, err error, complete bool) (bool, *RouteScopedUDPOutcome, *RouteScopedUDPOutcome) {
	peer, ok := routePacketPeer(addr)
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if c.closed || c.active != a || c.transition != nil {
		return false, nil, nil
	}
	var windows *RouteScopedUDPOutcome
	if ok && peer == c.peer && (err == nil || n > 0) {
		c.disarmLocked()
		if complete && err == nil && (a.sent > 0 && !now.Before(a.firstWrite) || !a.pendingWrite.IsZero() && !now.Before(a.pendingWrite)) {
			if n > 0 {
				if a.firstReply.IsZero() {
					a.firstReply = now
				}
				a.received += uint64(n)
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
	// still possible. After pinning, preserve ordinary UDP forwarding.
	return c.pinned || a.ordinal == c.attemptLimit, nil, nil
}

func (c *routeScopedUDPPacketConn) readPacket(limit int, read func(C.PacketConn) (int, func(), net.Addr, error)) (int, func(), net.Addr, error) {
	for {
		a, err := c.waitActive()
		if err != nil {
			return 0, nil, nil, err
		}
		n, put, peer, err := read(a.io)
		complete := limit < 0 || n <= limit
		if !complete {
			n = limit
		}
		deliver, outcome, windows := c.readResult(a, n, peer, err, complete)
		a.publish(outcome)
		a.publish(windows)
		if deliver {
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
	n, _, addr, err := c.readPacket(len(data), func(pc C.PacketConn) (int, func(), net.Addr, error) {
		n, addr, err := pc.ReadFrom(scratch)
		return n, nil, addr, err
	})
	if len(scratch) != len(data) && n > 0 {
		copy(data, scratch[:n])
	}
	return n, addr, err
}

func (c *routeScopedUDPPacketConn) WaitReadFrom() ([]byte, func(), net.Addr, error) {
	var data []byte
	_, put, addr, err := c.readPacket(-1, func(pc C.PacketConn) (int, func(), net.Addr, error) {
		var put func()
		var addr net.Addr
		var err error
		data, put, addr, err = pc.WaitReadFrom()
		return len(data), put, addr, err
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

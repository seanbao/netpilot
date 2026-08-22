package dialer

import (
	"errors"
	"net"
	"net/netip"
	"reflect"
	"sync"
	"time"
)

var errTCPConnectReceipt = errors.New("actual TCP connect receipt unavailable")

// TCPConnectReceipt is an observation, never routing permission. Only the
// ordinary net.Dialer success path constructs it; literals/JSON cannot supply
// its actual connection or monotonic timestamps. Relay/target meaning must be
// established independently by the actual adapter that requested this dial.
type TCPConnectReceipt struct {
	private *tcpConnectReceipt
}

type tcpConnectReceipt struct {
	conn        net.Conn
	destination netip.AddrPort
	started     time.Time
	finished    time.Time
	valid       bool
	mu          sync.Mutex
	owner       any
	attempt     uint64
}

func (*TCPConnectReceipt) MarshalJSON() ([]byte, error) { return nil, errTCPConnectReceipt }
func (*TCPConnectReceipt) UnmarshalJSON([]byte) error   { return errTCPConnectReceipt }

func (r *TCPConnectReceipt) Matches(conn net.Conn) bool {
	if r == nil || r.private == nil || conn == nil || !reflect.TypeOf(conn).Comparable() {
		return false
	}
	p := r.private
	if !p.mu.TryLock() {
		return false
	}
	defer p.mu.Unlock()
	return p.valid && p.conn == conn
}

func (r *TCPConnectReceipt) Destination() netip.AddrPort {
	if r == nil || r.private == nil || !r.private.valid {
		return netip.AddrPort{}
	}
	return r.private.destination
}

func (r *TCPConnectReceipt) Elapsed() time.Duration {
	if r == nil || r.private == nil || !r.private.valid || r.private.started.IsZero() || r.private.finished.Before(r.private.started) {
		return 0
	}
	return r.private.finished.Sub(r.private.started)
}

func (r *TCPConnectReceipt) StartedAtUnixMS() int64 {
	if r == nil || r.private == nil || !r.private.valid {
		return 0
	}
	return r.private.started.UnixMilli()
}

func (r *TCPConnectReceipt) FinishedAtUnixMS() int64 {
	if r == nil || r.private == nil || !r.private.valid {
		return 0
	}
	return r.private.finished.UnixMilli()
}

// Bind attaches one actual receipt to one retained in-process owner/attempt.
// Copies share private binding state. It grants no route or business authority.
func (r *TCPConnectReceipt) Bind(owner any, attempt uint64, conn net.Conn) bool {
	if !r.Matches(conn) || owner == nil || attempt == 0 || !reflect.TypeOf(owner).Comparable() {
		return false
	}
	p := r.private
	if !p.mu.TryLock() {
		return false
	}
	defer p.mu.Unlock()
	if p.owner != nil || p.conn != conn || !p.valid {
		return false
	}
	p.owner, p.attempt = owner, attempt
	p.conn = nil // Original socket identity has been joined; do not retain it.
	return true
}

func (r *TCPConnectReceipt) BoundTo(owner any, attempt uint64) bool {
	if r == nil || r.private == nil || owner == nil || attempt == 0 || !reflect.TypeOf(owner).Comparable() {
		return false
	}
	p := r.private
	if !p.mu.TryLock() {
		return false
	}
	defer p.mu.Unlock()
	return p.owner == owner && p.attempt == attempt
}

// A collector is caller-owned and bounded. Losing races, failed dials, custom
// transports and lazy TFO never yield a selected receipt. Closing the collector
// prevents delayed race results from retaining any discarded connection.
type TCPConnectCollector struct {
	private *tcpConnectCollector
}

type tcpConnectCollector struct {
	mu       sync.Mutex
	begun    bool
	closed   bool
	receipts map[net.Conn]*TCPConnectReceipt
	winner   net.Conn
	selected *TCPConnectReceipt
}

func NewTCPConnectCollector() *TCPConnectCollector {
	return &TCPConnectCollector{private: &tcpConnectCollector{}}
}

func WithTCPConnectCollector(collector *TCPConnectCollector) Option {
	return func(opt *option) { opt.tcpConnectCollector = collector }
}

func (handle *TCPConnectCollector) begin() bool {
	if handle == nil || handle.private == nil {
		return false
	}
	c := handle.private
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.begun || c.closed {
		return false
	}
	c.begun = true
	return true
}

func (handle *TCPConnectCollector) record(conn net.Conn, destination netip.AddrPort, started, finished time.Time) {
	if handle == nil || handle.private == nil || conn == nil || !reflect.TypeOf(conn).Comparable() || !destination.IsValid() || finished.Before(started) {
		return
	}
	c := handle.private
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || len(c.receipts) >= 16 {
		return
	}
	if c.receipts == nil {
		c.receipts = make(map[net.Conn]*TCPConnectReceipt)
	}
	c.receipts[conn] = &TCPConnectReceipt{private: &tcpConnectReceipt{conn: conn, destination: destination, started: started, finished: finished, valid: true}}
}

// Only DialContext seals its actual returned winner; a caller cannot nominate
// one of the losing sockets or invoke another constructor through metadata.
func (handle *TCPConnectCollector) sealWinner(conn net.Conn) {
	if handle == nil || handle.private == nil {
		return
	}
	c := handle.private
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	c.closed = true
	if conn != nil && reflect.TypeOf(conn).Comparable() {
		if receipt := c.receipts[conn]; receipt != nil {
			c.winner, c.selected = conn, receipt
		}
	}
	c.receipts = nil
}

// TakeWinner reads the independently sealed exact returned socket once. It
// neither closes/wraps a socket nor changes or grants execution permission.
func (handle *TCPConnectCollector) TakeWinner(conn net.Conn) *TCPConnectReceipt {
	if handle == nil || handle.private == nil || conn == nil || !reflect.TypeOf(conn).Comparable() {
		return nil
	}
	c := handle.private
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed || c.winner != conn {
		return nil
	}
	receipt := c.selected
	c.winner, c.selected = nil, nil
	return receipt
}

// Discard drops only observation references, never the underlying socket.
// Cancellation or an adapter that cannot preserve custody should call it.
func (handle *TCPConnectCollector) Discard() {
	if handle == nil || handle.private == nil {
		return
	}
	c := handle.private
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	c.receipts, c.winner, c.selected = nil, nil, nil
}

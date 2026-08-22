package outbound

import (
	"context"
	"errors"
	"net"
	"reflect"
	"strconv"
	"sync"
	"time"

	"github.com/metacubex/mihomo/component/dialer"
	C "github.com/metacubex/mihomo/constant"
)

var errProxySetupReceipt = errors.New("actual proxy setup receipt unavailable")

const (
	ProxySetupSocks5Connect = C.ProxySetupSocks5Connect
	ProxySetupHTTPConnect   = C.ProxySetupHTTPConnect
)

// ProxySetupReceipt confirms only the client's complete accepted protocol
// reply and command waiting interval. It is not target TCP connect, target
// availability, application success, relay dial latency or routing permission.
// Only a normal winning relay socket plus an actual accepted handshake can
// construct it. Literals, JSON and copied headers cannot attest that origin.
type ProxySetupReceipt struct{ private *proxySetupReceipt }

func init() { C.RegisterScopedProxySetupReceiptType(reflect.TypeOf((*ProxySetupReceipt)(nil))) }

type proxySetupReceipt struct {
	self                       *ProxySetupReceipt
	conn                       net.Conn
	requestedAddress, protocol string
	started, finished          time.Time
	mu                         sync.Mutex
	owner                      any
	attempt                    uint64
}

func (*ProxySetupReceipt) MarshalJSON() ([]byte, error) { return nil, errProxySetupReceipt }
func (*ProxySetupReceipt) UnmarshalJSON([]byte) error   { return errProxySetupReceipt }

func (r *ProxySetupReceipt) state() *proxySetupReceipt {
	if r == nil || r.private == nil || r.private.self != r {
		return nil
	}
	return r.private
}

func newProxySetupReceipt(relay net.Conn, socket *dialer.TCPConnectReceipt, stream net.Conn, requested, protocol string, started, finished time.Time) *ProxySetupReceipt {
	if socket == nil || !socket.Matches(relay) || stream == nil || !reflect.TypeOf(stream).Comparable() ||
		started.IsZero() || finished.Before(started) || finished.Sub(started) > 120*time.Second ||
		(protocol != ProxySetupSocks5Connect && protocol != ProxySetupHTTPConnect) || len(requested) > 1024 {
		return nil
	}
	host, port, err := net.SplitHostPort(requested)
	p, portErr := strconv.ParseUint(port, 10, 16)
	if err != nil || portErr != nil || host == "" || p == 0 {
		return nil
	}
	r := &ProxySetupReceipt{private: &proxySetupReceipt{conn: stream, requestedAddress: requested, protocol: protocol, started: started, finished: finished}}
	r.private.self = r
	return r
}

func (r *ProxySetupReceipt) Matches(conn net.Conn) bool {
	p := r.state()
	if p == nil || conn == nil || !reflect.TypeOf(conn).Comparable() || !p.mu.TryLock() {
		return false
	}
	defer p.mu.Unlock()
	return p.conn == conn
}
func (r *ProxySetupReceipt) RequestedAddress() string {
	if p := r.state(); p != nil {
		return p.requestedAddress
	}
	return ""
}
func (r *ProxySetupReceipt) Protocol() string {
	if p := r.state(); p != nil {
		return p.protocol
	}
	return ""
}
func (r *ProxySetupReceipt) Elapsed() time.Duration {
	if p := r.state(); p != nil {
		return p.finished.Sub(p.started)
	}
	return 0
}
func (r *ProxySetupReceipt) StartedAtUnixMS() int64 {
	if p := r.state(); p != nil {
		return p.started.UnixMilli()
	}
	return 0
}
func (r *ProxySetupReceipt) FinishedAtUnixMS() int64 {
	if p := r.state(); p != nil {
		return p.finished.UnixMilli()
	}
	return 0
}

// Bind consumes the exact original stream identity once, then drops its socket
// reference. A shallow copy still cannot bind or create a second observation.
func (r *ProxySetupReceipt) Bind(owner any, attempt uint64, conn net.Conn) bool {
	p := r.state()
	if p == nil || owner == nil || attempt == 0 || conn == nil || !reflect.TypeOf(owner).Comparable() ||
		!reflect.TypeOf(conn).Comparable() || !p.mu.TryLock() {
		return false
	}
	defer p.mu.Unlock()
	if p.owner != nil || p.conn != conn {
		return false
	}
	p.owner, p.attempt, p.conn = owner, attempt, nil
	return true
}
func (r *ProxySetupReceipt) BoundTo(owner any, attempt uint64) bool {
	p := r.state()
	if p == nil || owner == nil || attempt == 0 || !reflect.TypeOf(owner).Comparable() || !p.mu.TryLock() {
		return false
	}
	defer p.mu.Unlock()
	return p.owner == owner && p.attempt == attempt
}

// Keep the existing actual dialer's options. Custom/proxy API dialers and lazy
// TFO preserve their business behavior but cannot supply a normal socket proof.
// The relay receipt is only an origin check, never the measured setup duration.
func dialProxySetupRelay(ctx context.Context, metadata *C.Metadata, original C.Dialer, address string, ordinary bool) (net.Conn, *dialer.TCPConnectReceipt, error) {
	if !ordinary || !C.ScopedProxySetupObservationEnabled(ctx, metadata) {
		c, err := original.DialContext(ctx, "tcp", address)
		return c, nil, err
	}
	var actual dialer.Dialer
	switch d := original.(type) {
	case dialer.Dialer:
		actual = d
	case *dialer.Dialer:
		if d == nil {
			c, err := original.DialContext(ctx, "tcp", address)
			return c, nil, err
		}
		actual = *d
	default:
		c, err := original.DialContext(ctx, "tcp", address)
		return c, nil, err
	}
	collector := dialer.NewTCPConnectCollector()
	defer collector.Discard()
	c, err := dialer.DialContext(ctx, "tcp", address, dialer.WithOption(actual.Opt), dialer.WithTCPConnectCollector(collector))
	if err != nil {
		return c, nil, err
	}
	return c, collector.TakeWinner(c), nil
}

type proxySetupObservation func(net.Conn, string, time.Time, time.Time)

func observeProxySetup(observe proxySetupObservation, conn net.Conn, requested string, started, finished time.Time) {
	if observe == nil {
		return
	}
	defer func() { _ = recover() }()
	observe(conn, requested, started, finished)
}

var _ C.ScopedProxySetupReceipt = (*ProxySetupReceipt)(nil)

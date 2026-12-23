package tun

import (
	"context"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"
)

const firstTCPNatPort = 10000

type TCPNat struct {
	timeout   time.Duration
	mu        sync.Mutex // Allocation and retirement only, never established packets.
	portIndex uint16
	count     int
	addrMap   sync.Map // tcpNatKey -> *TCPSession
	ports     [256]atomic.Pointer[tcpNatPage]
}

// The reverse index is addressed by the two bytes of the NAT port. Allocate
// pages lazily and reuse them across wraparound. Empty stacks pay no 64K table.
type tcpNatPage [256]atomic.Pointer[TCPSession]

type tcpNatKey struct {
	Source      netip.AddrPort
	Destination netip.AddrPort
}

type TCPSession struct {
	sync.Mutex
	Source      netip.AddrPort
	Destination netip.AddrPort
	LastActive  time.Time
	port        uint16
	handlers    atomic.Int32
	retired     bool
}

func NewNat(ctx context.Context, timeout time.Duration) *TCPNat {
	n := &TCPNat{timeout: timeout, portIndex: firstTCPNatPort}
	go n.loopCheckTimeout(ctx)
	return n
}

func (n *TCPNat) loopCheckTimeout(ctx context.Context) {
	ticker := time.NewTicker(n.timeout)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			n.checkTimeout()
		case <-ctx.Done():
			return
		}
	}
}

func (n *TCPNat) checkTimeout() {
	now := time.Now()
	// A sweep over many idle entries must not stall new connections.
	// Hold the allocator only to unlink an expired pair. It never waits
	// on the session mutex.
	n.addrMap.Range(func(key, value any) bool {
		s := value.(*TCPSession)
		if s.handlers.Load() != 0 {
			return true
		}
		s.Lock()
		if !s.retired && s.handlers.Load() == 0 && now.Sub(s.LastActive) > n.timeout {
			n.mu.Lock()
			s.retired = true
			n.addrMap.Delete(key)
			n.ports[s.port>>8].Load()[byte(s.port)].Store(nil)
			n.count--
			n.mu.Unlock()
		}
		s.Unlock()
		return true
	})
}

func (n *TCPNat) session(port uint16) *TCPSession {
	page := n.ports[port>>8].Load()
	if page == nil {
		return nil
	}
	return page[byte(port)].Load()
}

func (s *TCPSession) matchesFamily(ipv6 bool) bool {
	return s != nil && s.Source.Addr().Is6() == ipv6 && s.Destination.Addr().Is6() == ipv6
}

// Pin accepted sockets across idle intervals until the handler closes them.
// Accept and expiry serialize on this session, not on unrelated connections.
func (n *TCPNat) accept(port uint16, ipv6 bool) *TCPSession {
	s := n.session(port)
	if !s.matchesFamily(ipv6) {
		return nil
	}
	s.Lock()
	defer s.Unlock()
	if s.retired {
		return nil
	}
	s.handlers.Add(1)
	return s
}

func (s *TCPSession) release() {
	s.Lock()
	s.LastActive = time.Now()
	s.handlers.Add(-1)
	s.Unlock()
}

// The handler owns established traffic. Only handshakes and closed tails
// need activity timestamps. A lookup racing retirement cannot revive it.
func (s *TCPSession) touch() bool {
	if s.handlers.Load() != 0 {
		return true
	}
	s.Lock()
	defer s.Unlock()
	if s.retired {
		return false
	}
	s.LastActive = time.Now()
	return true
}

func (n *TCPNat) LookupBack(port uint16) *TCPSession {
	s := n.session(port)
	if s == nil || !s.touch() {
		return nil
	}
	return s
}

func (n *TCPNat) Lookup(source netip.AddrPort, destination netip.AddrPort) uint16 {
	key := tcpNatKey{Source: source, Destination: destination}
	for {
		v, loaded := n.addrMap.Load(key)
		if !loaded {
			n.mu.Lock()
			v, loaded = n.addrMap.Load(key)
			if !loaded {
				port := n.allocateLocked(key)
				n.mu.Unlock()
				return port
			}
			n.mu.Unlock()
		}
		if s := v.(*TCPSession); s.touch() {
			return s.port
		}
	}
}

func (n *TCPNat) allocateLocked(key tcpNatKey) uint16 {
	if n.count >= 1<<16-firstTCPNatPort {
		return 0
	}
	for {
		if n.portIndex < firstTCPNatPort {
			n.portIndex = firstTCPNatPort
		}
		port := n.portIndex
		n.portIndex++
		if n.session(port) != nil {
			continue
		}
		s := &TCPSession{Source: key.Source, Destination: key.Destination, LastActive: time.Now(), port: port}
		// Publish the reverse side before a packet can leave with this port.
		page := n.ports[port>>8].Load()
		if page == nil {
			page = new(tcpNatPage)
			n.ports[port>>8].Store(page)
		}
		page[byte(port)].Store(s)
		n.addrMap.Store(key, s)
		n.count++
		return port
	}
}

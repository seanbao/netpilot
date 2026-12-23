package tun

import (
	"context"
	"net/netip"
	"sync"
	"testing"
	"time"
)

func TestNetpilotTCPNatWrapSkipsLivePorts(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	n := NewNat(ctx, time.Hour)
	src := netip.MustParseAddrPort("192.0.2.10:52000")
	dst := netip.MustParseAddrPort("203.0.113.7:443")
	first := n.Lookup(src, dst)
	n.portIndex = 65535
	src6 := netip.MustParseAddrPort("[2001:db8::1]:52000")
	dst6 := netip.MustParseAddrPort("[2001:db8::3]:443")
	if last := n.Lookup(src6, dst6); last != 65535 {
		t.Fatal(last)
	}
	dst6 = netip.MustParseAddrPort("[2001:db8::4]:443")
	next := n.Lookup(src6, dst6)
	if first < 10000 || next == first || next < 10000 {
		t.Fatalf("wrapped port %d aliases live IPv4 port %d", next, first)
	}
	if back := n.LookupBack(first); back == nil || back.Source != src || back.Destination != dst {
		t.Fatal("lost original reverse association")
	}
	if back := n.LookupBack(next); back == nil || back.Source != src6 || back.Destination != dst6 {
		t.Fatal("wrong next reverse association")
	}
}

func TestNetpilotTCPNatConcurrentFirstPacketsKeepOneMapping(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	n := NewNat(ctx, time.Hour)
	src := netip.MustParseAddrPort("192.0.2.10:52000")
	dst := netip.MustParseAddrPort("203.0.113.7:443")
	const workers = 40
	for i := 0; i < 24; i++ {
		peer := netip.AddrPortFrom(dst.Addr(), uint16(443+i))
		ready := make(chan struct{})
		var wg sync.WaitGroup
		var ports [workers]uint16
		for j := 0; j < workers; j++ {
			j := j
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-ready
				port := n.Lookup(src, peer)
				ports[j] = port
				if back := n.LookupBack(port); back == nil || back.Source != src || back.Destination != peer {
					t.Error("forward published without its reverse")
				}
			}()
		}
		close(ready)
		wg.Wait()
		for _, v := range ports {
			if v == 0 || v != ports[0] {
				t.Fatal("inconsistent simultaneous lookup", ports)
			}
		}
	}
	if netpilotReverseSize(n) != 24 || netpilotNatSize(&n.addrMap) != 24 {
		t.Fatal("orphan NAT mapping", netpilotReverseSize(n), netpilotNatSize(&n.addrMap))
	}
}

func TestNetpilotTCPNatCapacityDoesNotStealOrPublishZero(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	n := NewNat(ctx, time.Hour)
	addr := netip.MustParseAddr("192.0.2.1")
	dst := netip.MustParseAddrPort("203.0.113.7:443")
	const count = 65536 - 10000
	for i := 1; i <= count; i++ {
		if port := n.Lookup(netip.AddrPortFrom(addr, uint16(i)), dst); port != uint16(i+9999) {
			t.Fatal("unexpected allocation", i, port)
		}
	}
	if port := n.Lookup(netip.AddrPortFrom(addr, 60000), dst); port != 0 || netpilotNatSize(&n.addrMap) != count || netpilotReverseSize(n) != count {
		t.Fatal("exhaustion replaced an existing association", port)
	}
	if back := n.LookupBack(10000); back == nil || back.Source.Port() != 1 {
		t.Fatal("first live association changed")
	}
	n.session(10006).LastActive = time.Now().Add(-2 * time.Hour)
	n.checkTimeout()
	if n.LookupBack(10006) != nil {
		t.Fatal("expired port not released")
	}
	src := netip.AddrPortFrom(addr, 60000)
	if port := n.Lookup(src, dst); port != 10006 || n.LookupBack(port).Source != src {
		t.Fatal("did not reuse the one free port", port)
	}
}

func TestNetpilotTCPNatIdleHandlerRetainsBothDirections(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	n := NewNat(ctx, time.Minute)
	src := netip.MustParseAddrPort("192.0.2.10:52000")
	dst := netip.MustParseAddrPort("203.0.113.7:443")
	port := n.Lookup(src, dst)
	a, b := n.accept(port, false), n.accept(port, false)
	if a == nil || a != b {
		t.Fatal("accept lost original association")
	}
	a.release()
	b.Lock()
	b.LastActive = time.Now().Add(-2 * time.Hour)
	b.Unlock()
	n.checkTimeout()
	if n.Lookup(src, dst) != port || n.LookupBack(port) != b {
		t.Fatal("handler-owned session expired")
	}
	b.release()
	n.checkTimeout()
	if n.LookupBack(port) != b {
		t.Fatal("last release did not start the tail timeout")
	}
	b.Lock()
	b.LastActive = time.Now().Add(-2 * time.Hour)
	b.Unlock()
	n.checkTimeout()
	if n.LookupBack(port) != nil || netpilotNatSize(&n.addrMap) != 0 || netpilotReverseSize(n) != 0 {
		t.Fatal("expired idle session remained reachable")
	}
}

func netpilotNatSize(m *sync.Map) int {
	count := 0
	m.Range(func(_, _ any) bool { count++; return true })
	return count
}

func netpilotReverseSize(n *TCPNat) int {
	count := 0
	for port := 0; port < 65536; port++ {
		if n.session(uint16(port)) != nil {
			count++
		}
	}
	return count
}

func TestNetpilotTCPNatConcurrentExpiryAndPinnedLookups(t *testing.T) {
	n := &TCPNat{timeout: time.Minute}
	src := netip.MustParseAddrPort("192.0.2.1:42000")
	dst := netip.MustParseAddrPort("198.51.100.2:443")
	port := n.Lookup(src, dst)
	s := n.accept(port, false)
	if s == nil {
		t.Fatal("no session")
	}
	defer s.release()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 120; j++ {
				remote := netip.AddrPortFrom(dst.Addr(), uint16(10000+i*120+j))
				p := n.Lookup(src, remote)
				tail := n.session(p)
				if tail == nil || tail.Destination != remote {
					t.Error("invalid new association")
					return
				}
				tail.Lock()
				tail.LastActive = time.Now().Add(-time.Hour)
				tail.Unlock()
				n.checkTimeout()
				if tail.touch() || n.LookupBack(p) != nil {
					t.Error("retired reference was revived")
					return
				}
				if n.Lookup(src, dst) != port || n.LookupBack(port) != s {
					t.Error("active socket lost during unrelated reap")
					return
				}
			}
		}()
	}
	wg.Wait()
	if n.count != 1 || netpilotNatSize(&n.addrMap) != 1 || netpilotReverseSize(n) != 1 {
		t.Fatal("inconsistent indexes", n.count)
	}
}

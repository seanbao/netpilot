package tunnel

import (
	"net"
	"net/netip"
	"sync"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

// A source-keyed Mihomo association may carry several targets. Keep only one
// frozen origin and one actual peer, and stop attributing replies as soon as
// another origin/peer is sent. This bounded observer never retains payloads,
// sends probes, changes the association, or interprets encrypted protocols.
type routePacketObservation struct {
	mu                       sync.Mutex
	recorder                 *routeAttemptRecorder
	origin                   routePacketOrigin
	until                    int64
	peer                     netip.AddrPort
	pending                  bool
	sent                     bool
	received                 bool
	tainted                  bool
	closing                  bool
	done                     bool
	sentBytes, receivedBytes uint64
}

type routePacketOrigin struct {
	host string
	ip   netip.Addr
	port uint16
	net  C.NetWork
}

func packetOrigin(m *C.Metadata) routePacketOrigin {
	return routePacketOrigin{host: m.Host, ip: m.DstIP.Unmap(), port: m.DstPort, net: m.NetWork}
}

func newRoutePacketObservation(r *routeAttemptRecorder, origin, selected *C.Metadata) *routePacketObservation {
	if r == nil || r.observation.IdentityOmitted || r.observation.ActualAdapter == "" || r.observation.ContextState != "" || r.observation.Transport != "udp" {
		return nil
	}
	until := r.started.Add(120 * time.Second).UnixMilli()
	for _, deadline := range []int64{selected.RoutePlanValidUntilUnixMS, r.observation.DNSValidUntilUnixMS} {
		if deadline > 0 && deadline < until {
			until = deadline
		}
	}
	return &routePacketObservation{recorder: r, origin: packetOrigin(origin), until: until}
}

func routePacketPeer(addr net.Addr) (netip.AddrPort, bool) {
	udp, ok := addr.(*net.UDPAddr)
	if !ok || udp == nil || udp.Zone != "" || udp.Port <= 0 || udp.Port > 65535 {
		return netip.AddrPort{}, false
	}
	peer := udp.AddrPort()
	if !peer.IsValid() || peer.Addr().IsUnspecified() || peer.Addr().IsMulticast() {
		return netip.AddrPort{}, false
	}
	return netip.AddrPortFrom(peer.Addr().Unmap(), peer.Port()), true
}

func (o *routePacketObservation) beforeSend(m *C.Metadata, addr *net.UDPAddr) {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.done || o.closing {
		return
	}
	peer, ok := routePacketPeer(addr)
	if !ok || packetOrigin(m) != o.origin || o.peer.IsValid() && o.peer != peer {
		o.tainted = true
		return
	}
	o.peer, o.pending = peer, true
}

func (o *routePacketObservation) afterSend(err error, counts ...int) {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.pending || o.done {
		return
	}
	o.pending = false
	defer func() {
		if o.closing {
			o.settleClosed()
		}
	}()
	if len(counts) != 0 && (len(counts) != 2 || counts[0] <= 0 || counts[0] != counts[1]) {
		return
	}
	if err == nil {
		o.sent = true
		if len(counts) == 2 {
			o.sentBytes = uint64(counts[0])
		}
	} else if !o.sent {
		o.received = false
	}
	o.publishMatched()
}

func (o *routePacketObservation) readFrom(addr net.Addr, counts ...int) {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	peer, ok := routePacketPeer(addr)
	if o.done || o.closing || !ok || peer != o.peer || !o.sent && !o.pending {
		return
	}
	o.received = true
	if len(counts) == 1 && counts[0] > 0 {
		o.receivedBytes = uint64(counts[0])
	}
	o.publishMatched()
}

// Called under mu. A reply can race a successful WriteTo return; defer its
// publication until that send succeeds, without holding a lock across I/O.
func (o *routePacketObservation) publishMatched() {
	if o.done || o.tainted || !o.sent || !o.received {
		return
	}
	o.done = true
	now := time.Now()
	if now.UnixMilli() >= o.until || now.Before(o.recorder.started) {
		return
	}
	r := o.recorder
	if o.sentBytes > 0 && o.receivedBytes > 0 {
		r.datagram.Store(&routeAttemptDatagramMatch{peer: o.peer, sent: o.sentBytes, received: o.receivedBytes})
	}
	r.observation.DestinationIP = o.peer.Addr().String()
	r.observation.EndedUnixNS = now.UnixNano()
	r.observation.ElapsedNS = now.Sub(r.started).Nanoseconds()
	r.settle("bidirectional_datagram", "", false, nil)
}

func (o *routePacketObservation) close() {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.done || o.closing {
		return
	}
	o.closing = true
	// A matching reply may precede the successful WriteTo return. The
	// receive-loop cleanup still closes the actual socket immediately; retain
	// only that already received reply until the pending send reports its
	// result. No later send/reply can contribute to the frozen observation.
	if o.pending && o.received && !o.tainted {
		return
	}
	o.settleClosed()
}

// Called under mu. The recorder's terminal CAS preserves a pre-close matched
// exchange published by afterSend; failed/short/expired sends stay diagnostic.
func (o *routePacketObservation) settleClosed() {
	o.done = true
	// Silence, timeout, ambiguous peers and cancellation do not establish a
	// target failure. Keep the original creation outcome diagnostic-only.
	o.recorder.settle("association_closed", "", true, nil)
}

package tunnel

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/netip"
	"strings"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

// No dial address, name, TLS config or business bytes are accepted from a
// caller. Only the exact mobile job can spend the Core reservation. In
// particular, a saved active-probe bit or a diagnostic DTO is not an issuer.
type RouteScopedBackgroundJob interface {
	ClaimBackgroundPair(context.Context, *RouteScopedTCPFlow, *RouteScopedSelection, *RouteScopedSelection) bool
	BackgroundCurrent(context.Context) bool
	BackgroundDestination() netip.Addr
}

type backgroundTLSGuard struct {
	ip  netip.Addr
	job RouteScopedBackgroundJob
}

type RouteScopedBackgroundPair struct {
	Original, Alternative time.Duration
	Attempts, Verified    int
	TLSBytes              int64
}

func (f *RouteScopedTCPFlow) BackgroundNameConfirmed() bool {
	return f != nil && f.backgroundEligible && f.backgroundNameConfirmed.Load()
}

func (s *RouteScopedSelection) BackgroundMappingMatches(ip netip.Addr) bool {
	if s == nil || s.actor == nil || !ip.IsValid() {
		return false
	}
	r := s.actor.resolution
	return r.DestinationIsFakeIP && r.HostSource == "fake_ip" && r.HostConfidence == "current_mapping" &&
		r.DNSValidUntilUnixMS == 0 && r.OriginalDestinationIP == ip.String()
}

func (f *RouteScopedTCPFlow) backgroundAddress() (netip.Addr, bool) {
	if !f.BackgroundNameConfirmed() || f.metadata == nil || f.actor == nil || f.actor.execution == nil ||
		f.terminal.Load() == nil || f.actor.helloReceipt != nil || !isRouteScopedCoreTicket(f.actor.selectionTicket) {
		return netip.Addr{}, false
	}
	r := f.facts.Resolution
	if r.DestinationIsFakeIP {
		// A mapping identifies a name but supplies no dial address.
		// The sealed, opted-in job must first obtain a real DNS answer.
		return netip.Addr{}, f.facts.DestinationIsFakeIP && r.Host != "" && r.HostSource == "fake_ip" &&
			r.HostConfidence == "current_mapping" && r.DNSValidUntilUnixMS == 0 && f.facts.OriginAddress == "" &&
			f.metadata.DstPort == r.DestinationPort && r.DestinationPort != 0
	}
	ip, err := netip.ParseAddr(f.facts.RequestedAddress)
	return ip, err == nil && ip == ip.Unmap() && ip.Zone() == "" && ip.IsGlobalUnicast() && !ip.IsPrivate() &&
		!ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !r.DestinationIsFakeIP && !f.facts.DestinationIsFakeIP &&
		r.HostSource == "dns" && r.HostConfidence == "corroborated" && r.Host != "" && r.DNSValidUntilUnixMS > time.Now().UnixMilli() &&
		r.DestinationIP == ip.String() && r.OriginalDestinationIP == r.DestinationIP && r.literalOrigin == r.DestinationIP &&
		f.facts.RequestedAddress == r.DestinationIP && f.metadata.DstIP.Unmap() == ip && f.metadata.DstPort == r.DestinationPort && r.DestinationPort != 0
}

func (f *RouteScopedTCPFlow) CompareBackgroundTLS(ctx context.Context, job RouteScopedBackgroundJob, original, other *RouteScopedSelection) (out RouteScopedBackgroundPair) {
	ip, ok := f.backgroundAddress()
	if !ok || ctx == nil || ctx.Err() != nil || !routeNativeConcrete(job, "github.com/seanbao/netpilot/mobile/mihomo", "scopedBackgroundJob") ||
		original == nil || original.actor != f.actor || other == nil || other.actor == nil || other.actor.execution == nil ||
		original.occurrence == nil || original.occurrence != other.occurrence || !original.Original() || other.Original() ||
		original.Direction() == other.Direction() || other.actor.execution.permit != original.actor.execution.permit ||
		other.actor.execution.facts != f.facts.Permit || other.actor.target != f.actor.target || other.actor.port != f.actor.port {
		return
	}
	until, bounded := ctx.Deadline()
	if !bounded || time.Until(until) > 2*time.Second {
		return
	}
	for _, s := range []*RouteScopedSelection{original, other} {
		// No autonomous provider refresh, round-robin re-selection or
		// widening to another member. Only a retained concrete leaf.
		if s.actor.network != C.TCP || len(s.actor.branch) != 1 || s.actor.entry != s.actor.branch[0] ||
			!s.NativeSourceCurrentWithContext(ctx) || !s.actor.matchesMetadata(f.metadata) {
			return
		}
	}
	if !job.ClaimBackgroundPair(ctx, f, original, other) {
		return
	}
	peer := job.BackgroundDestination()
	if !peer.IsValid() || peer != peer.Unmap() || peer.Zone() != "" || !peer.IsGlobalUnicast() || peer.IsPrivate() ||
		ip.IsValid() && peer != ip || !ip.IsValid() && (f.facts.Resolution.OriginalDestinationIP == peer.String() ||
		f.facts.RequestedAddress != "" && f.facts.RequestedAddress != peer.String()) {
		return
	}
	ip = peer
	// Loading the system trust store can touch many files on the first
	// connection. Charge that local work to the overall deadline, not to
	// whichever path happens to receive its certificate first.
	roots, err := x509.SystemCertPool()
	if err != nil || roots == nil || ctx.Err() != nil || !job.BackgroundCurrent(ctx) {
		return
	}
	results := make(chan backgroundTLSResult, 2)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	for _, s := range []*RouteScopedSelection{original, other} {
		go func(s *RouteScopedSelection) {
			var r backgroundTLSResult
			defer func() {
				if recover() != nil {
					r.verified = false
				}
				r.original = s == original
				results <- r
			}()
			f.backgroundTLS(ctx, job, s.actor, ip, roots, &r)
		}(s)
	}
	var version uint16
	for i := 0; i < 2; i++ {
		r := <-results
		out.TLSBytes += r.bytes
		if r.dialed {
			out.Attempts++
		}
		if !r.verified {
			cancel()
			continue
		}
		out.Verified++
		if version != 0 && version != r.version {
			cancel()
		}
		version = r.version
		if r.original {
			out.Original = r.elapsed
		} else {
			out.Alternative = r.elapsed
		}
	}
	if out.Verified != 2 || ctx.Err() != nil || !job.BackgroundCurrent(ctx) {
		out.Original, out.Alternative = 0, 0
	}
	return
}

type backgroundTLSResult struct {
	original, dialed, verified bool
	elapsed                    time.Duration
	version                    uint16
	bytes                      int64
}

func (f *RouteScopedTCPFlow) backgroundTLS(ctx context.Context, job RouteScopedBackgroundJob, p *routeScopedProxy, ip netip.Addr, roots *x509.CertPool, r *backgroundTLSResult) {
	m := f.metadata.WithFixedDialAddress(ip)
	// Never copy the consumed ticket, counters, fallback list, callback
	// receipts or observer. All configured adapter guards remain in force.
	actor := &routeScopedProxy{Proxy: p.Proxy, execution: p.execution, entry: p.entry, transport: p.transport, branch: p.branch,
		target: p.target, port: p.port, network: C.TCP, resolution: p.resolution, background: &backgroundTLSGuard{ip, job}}
	m.RouteScopedExecution = actor
	ctx = C.WithScopedExecutionGuard(ctx, actor)
	if !actor.allocationCurrent(ctx, m) {
		return
	}
	start := time.Now()
	r.dialed = true
	conn, err := actor.entry.DialContext(ctx, m)
	if conn == nil {
		return
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer func() {
		if stop() {
			_ = conn.Close()
		}
	}()
	if err != nil || !actor.leafInvoked.Load() || ctx.Err() != nil || !actor.allocationCurrent(ctx, m) {
		return
	}
	deadline, _ := ctx.Deadline()
	if conn.SetDeadline(deadline) != nil {
		return
	}
	counted := &backgroundTLSConn{Conn: conn}
	defer func() { r.bytes = counted.upload + counted.download }()
	// This is a fresh TLS client. Use system roots, full hostname checks,
	// no session, no client credential, no application request or 0-RTT.
	name := strings.TrimSuffix(f.facts.Resolution.Host, ".")
	client := tls.Client(counted, &tls.Config{ServerName: name, MinVersion: tls.VersionTLS12, RootCAs: roots})
	if client.HandshakeContext(ctx) != nil {
		return
	}
	r.elapsed = time.Since(start)
	state := client.ConnectionState()
	r.version = state.Version
	r.verified = state.HandshakeComplete && len(state.VerifiedChains) > 0 && !state.DidResume &&
		ctx.Err() == nil && actor.allocationCurrent(ctx, m)
}

// Hard limits on TLS stream bytes, including a peer-controlled chain.
// Underlying tunnel/transport framing is deliberately not counted as TLS.
type backgroundTLSConn struct {
	net.Conn
	upload, download int64
}

func (c *backgroundTLSConn) Read(buf []byte) (int, error) {
	room := int64(32<<10) - c.download
	if room <= 0 {
		return 0, io.ErrUnexpectedEOF
	}
	if room < int64(len(buf)) {
		buf = buf[:room]
	}
	n, err := c.Conn.Read(buf)
	c.download += int64(n)
	return n, err
}
func (c *backgroundTLSConn) Write(buf []byte) (int, error) {
	if int64(len(buf)) > 8<<10-c.upload {
		return 0, io.ErrShortWrite
	}
	n, err := c.Conn.Write(buf)
	c.upload += int64(n)
	return n, err
}

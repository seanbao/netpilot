package mihomo

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/transport/socks5"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

// Only these loopback proxy endpoints and loopback origin sockets are opened.
// Documentation-address destinations are carried over the real SOCKS wire,
// never added to an interface or contacted on the public network. The proxy
// fixture accepts one reserved domain/address and maps it to its local origin.
type scopedSOCKSFixture struct {
	udpDelay                                   time.Duration
	listener                                   net.Listener
	origin                                     *httptest.Server
	body                                       []byte
	tcpConnects, udpAssociations, udpDatagrams atomic.Int64
	refuseTCP                                  atomic.Bool
	httpRequests                               atomic.Int64
	mu                                         sync.Mutex
	connections                                map[net.Conn]bool
	wg                                         sync.WaitGroup
	// Test-only closed target allowlist is set before any exchange. It maps
	// reserved SOCKS destinations to this one controlled loopback origin.
	allowedTCP        map[string]bool
	allowedUDP        map[string]bool
	beforeTCPReply    func()
	respondTCP        func(net.Conn)
	tcpTargets        []string
	bodyChunkSize     int
	bodyChunkInterval time.Duration
	streamTimeout     time.Duration
}

func newScopedSOCKSFixture(t *testing.T) *scopedSOCKSFixture {
	return newScopedSOCKSFixtureWithUDPDelay(t, 0)
}

func newScopedSOCKSFixtureWithUDPDelay(t *testing.T, delay time.Duration) *scopedSOCKSFixture {
	return newScopedSOCKSFixtureWithBodyGate(t, delay, nil, nil)
}

func newScopedSOCKSFixtureWithBodyGate(t *testing.T, delay time.Duration, started chan<- struct{}, resume <-chan struct{}) *scopedSOCKSFixture {
	t.Helper()
	s := &scopedSOCKSFixture{body: bytes.Repeat([]byte("scoped-native-complete-body\n"), 4096), udpDelay: delay, connections: make(map[net.Conn]bool)}
	s.origin = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.httpRequests.Add(1)
		w.Header().Set("Content-Length", strconv.Itoa(len(s.body)))
		w.Header().Set("Connection", "close")
		s.mu.Lock()
		chunkSize, chunkInterval := s.bodyChunkSize, s.bodyChunkInterval
		s.mu.Unlock()
		if chunkSize > 0 && chunkInterval > 0 {
			for offset := 0; offset < len(s.body); offset += chunkSize {
				time.Sleep(chunkInterval)
				end := min(offset+chunkSize, len(s.body))
				if _, err := w.Write(s.body[offset:end]); err != nil {
					return
				}
				w.(http.Flusher).Flush()
			}
		} else if started != nil && resume != nil {
			_, _ = w.Write(s.body[:4096])
			w.(http.Flusher).Flush()
			select {
			case started <- struct{}{}:
			default:
			}
			<-resume
			_, _ = w.Write(s.body[4096:])
		} else {
			_, _ = w.Write(s.body)
		}
	}))
	var err error
	s.listener, err = net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for {
			conn, err := s.listener.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.connections[conn] = true
			s.mu.Unlock()
			s.wg.Add(1)
			go func() { defer s.wg.Done(); s.serve(conn); s.mu.Lock(); delete(s.connections, conn); s.mu.Unlock() }()
		}
	}()
	t.Cleanup(func() {
		_ = s.listener.Close()
		s.mu.Lock()
		for c := range s.connections {
			_ = c.Close()
		}
		s.mu.Unlock()
		s.wg.Wait()
		s.origin.Close()
	})
	return s
}

func (s *scopedSOCKSFixture) serve(c net.Conn) {
	defer c.Close()
	s.mu.Lock()
	streamBudget := 5 * time.Second
	if s.streamTimeout > streamBudget {
		streamBudget = s.streamTimeout
	}
	if s.bodyChunkSize > 0 && s.bodyChunkInterval > 0 {
		streamBudget += s.bodyChunkInterval * time.Duration((len(s.body)+s.bodyChunkSize-1)/s.bodyChunkSize)
	}
	s.mu.Unlock()
	_ = c.SetDeadline(time.Now().Add(streamBudget))
	var head [3]byte
	if _, err := io.ReadFull(c, head[:2]); err != nil || head[0] != 5 {
		return
	}
	methods := make([]byte, int(head[1]))
	if _, err := io.ReadFull(c, methods); err != nil {
		return
	}
	if _, err := c.Write([]byte{5, 0}); err != nil {
		return
	}
	if _, err := io.ReadFull(c, head[:]); err != nil || head[0] != 5 || head[2] != 0 {
		return
	}
	addr, err := socks5.ReadAddr0(c)
	if err != nil {
		return
	}
	reply := func(local net.Addr) bool {
		bound := socks5.ParseAddrToSocksAddr(local)
		_, err := c.Write(append([]byte{5, 0, 0}, bound...))
		return err == nil
	}
	switch head[1] {
	case socks5.CmdConnect:
		s.mu.Lock()
		allowed, beforeReply := s.allowedTCP[addr.String()], s.beforeTCPReply
		s.mu.Unlock()
		if addr.String() != "scope.example:80" && addr.String() != "198.51.100.10:80" && !allowed {
			return
		}
		if s.refuseTCP.Load() {
			s.tcpConnects.Add(1)
			_, _ = c.Write([]byte{5, byte(socks5.ErrConnectionRefused), 0, socks5.AtypIPv4, 0, 0, 0, 0, 0, 0})
			return
		}
		upstream, err := net.DialTimeout("tcp", s.origin.Listener.Addr().String(), time.Second)
		if err != nil {
			return
		}
		defer upstream.Close()
		_ = upstream.SetDeadline(time.Now().Add(streamBudget))
		if beforeReply != nil {
			beforeReply()
		}
		if !reply(upstream.LocalAddr()) {
			return
		}
		s.tcpConnects.Add(1)
		s.mu.Lock()
		s.tcpTargets = append(s.tcpTargets, addr.String())
		respond := s.respondTCP
		s.mu.Unlock()
		if respond != nil {
			respond(c)
			return
		}
		done := make(chan struct{})
		go func() { _, _ = io.Copy(upstream, c); close(done) }()
		_, _ = io.Copy(c, upstream)
		_ = c.Close()
		_ = upstream.Close()
		<-done
	case socks5.CmdUDPAssociate:
		pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			return
		}
		defer pc.Close()
		if !reply(pc.LocalAddr()) {
			return
		}
		s.udpAssociations.Add(1)
		done := make(chan struct{})
		go func() {
			defer close(done)
			for {
				wire := make([]byte, 65536)
				n, peer, err := pc.ReadFrom(wire)
				if err != nil {
					return
				}
				destination, payload, err := socks5.DecodeUDPPacket(wire[:n])
				if err != nil {
					continue
				}
				s.mu.Lock()
				allowed := s.allowedUDP[destination.String()]
				s.mu.Unlock()
				if destination.String() != "198.51.100.10:80" && !allowed {
					continue
				}
				s.udpDatagrams.Add(1)
				if s.udpDelay != 0 {
					time.Sleep(s.udpDelay)
				}
				encoded, err := socks5.EncodeUDPPacket(destination, payload)
				if err == nil {
					_, _ = pc.WriteTo(encoded, peer)
				}
			}
		}()
		_, _ = io.Copy(io.Discard, c)
		_ = pc.Close()
		<-done
	}
}

func scopedSOCKSYAML(t *testing.T, s *scopedSOCKSFixture) string {
	t.Helper()
	broken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_ = broken.Close()
	return scopedSOCKSYAMLForPrimary(s, broken.Addr())
}

func scopedSOCKSYAMLForPrimary(s *scopedSOCKSFixture, primary net.Addr) string {
	_, primaryPort, _ := net.SplitHostPort(primary.String())
	_, healthyPort, _ := net.SplitHostPort(s.listener.Addr().String())
	return fmt.Sprintf(`mode: rule
proxies:
  - {name: local-proxy, type: socks5, server: 127.0.0.1, port: %s, udp: true}
  - {name: healthy-alt, type: socks5, server: 127.0.0.1, port: %s, udp: true}
proxy-groups:
  - {name: Inner, type: select, proxies: [local-proxy, DIRECT]}
  - {name: Review, type: select, proxies: [Inner, healthy-alt, DIRECT]}
rules:
  - DOMAIN,direct.example,DIRECT
  - DOMAIN,blocked.example,REJECT
  - MATCH,Review
`, primaryPort, healthyPort)
}

func scopedSocketFixture(t *testing.T) (enhancementGrantNativeFixture, *scopedSOCKSFixture, ScopedEnhancementPlanningContext) {
	t.Helper()
	socks := newScopedSOCKSFixture(t)
	f := newEnhancementGrantNativeFixtureWithYAML(t, scopedSOCKSYAML(t, socks))
	planning := scopedEnhancementDNSPlanning(t, f)
	oldStatus := tunnel.Status()
	tunnel.OnInnerLoading()
	tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
	t.Cleanup(func() {
		tunnel.ClearRouteResolutionSelector()
		if oldStatus == tunnel.Running {
			tunnel.OnRunning()
		} else if oldStatus == tunnel.Inner {
			tunnel.OnInnerLoading()
		} else {
			tunnel.OnSuspend()
		}
	})
	return f, socks, planning
}

func scopedSocketReview(t *testing.T, f enhancementGrantNativeFixture, rule bool, within bool) appservice.EnhancementGrantReview {
	t.Helper()
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	deny := false
	permissions := appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &within, OtherGroupNames: []string{},
		DirectToProxy: &deny, ProxyToDirect: &deny, ActiveProbe: &deny, Hedge: &deny}
	var review appservice.EnhancementGrantReview
	var err error
	if rule {
		review, err = f.service.PreviewEnhancementRuleGrant(context.Background(), appservice.EnhancementRuleGrantReviewRequest{
			ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
			CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, BindingOrdinal: 2, Permissions: permissions})
	} else {
		review, err = f.service.PreviewEnhancementGroupGrant(context.Background(), appservice.EnhancementGroupGrantReviewRequest{
			ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
			CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, GroupName: "Review", Permissions: permissions})
	}
	if err != nil {
		t.Fatal(err)
	}
	return review
}

func scopedTCPExchange(t *testing.T, host string) ([]byte, *C.Metadata, error) {
	return scopedTCPExchangePort(t, host, 80)
}

func scopedTCPExchangePort(t *testing.T, host string, port uint16) ([]byte, *C.Metadata, error) {
	return scopedTCPExchangeDestination(t, host, port, netip.MustParseAddr("198.51.100.10"))
}

func scopedTCPExchangeDestination(t *testing.T, host string, port uint16, destination netip.Addr) ([]byte, *C.Metadata, error) {
	return scopedTCPExchangeDestinationContext(t, context.Background(), host, port, destination)
}

func scopedTCPExchangeDestinationContext(t *testing.T, ctx context.Context, host string, port uint16, destination netip.Addr) ([]byte, *C.Metadata, error) {
	t.Helper()
	return scopedTCPExchangeWithTimeout(t, ctx, host, port, destination, 3*time.Second)
}

func scopedTCPExchangeWithTimeout(t *testing.T, ctx context.Context, host string, port uint16, destination netip.Addr, timeout time.Duration) ([]byte, *C.Metadata, error) {
	t.Helper()
	client, ingress := net.Pipe()
	m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: host, DstIP: destination, DstPort: port,
		SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 32101}
	if destination.IsLoopback() {
		// Ordinary DIRECT's RemoteAddress uses Host before IP. Keep the actual
		// compiled rule's name in the rule-host field but freeze this controlled
		// test dial to its loopback origin; never resolve an example name online.
		m.Host, m.SniffHost = "", host
	}
	done := make(chan struct{})
	go func() { tunnel.Tunnel.HandleTCPConnContext(ctx, ingress, m); close(done) }()
	_ = client.SetDeadline(time.Now().Add(timeout))
	_, writeErr := fmt.Fprintf(client, "GET /fixture HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", host)
	r, err := http.ReadResponse(bufio.NewReader(client), nil)
	var body []byte
	if err == nil {
		body, err = io.ReadAll(io.LimitReader(r.Body, 200000))
		_ = r.Body.Close()
		if r.StatusCode != 200 {
			err = fmt.Errorf("status %d", r.StatusCode)
		}
	}
	_ = client.Close()
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		t.Fatal("actual TCP ingress did not settle")
	}
	if err == nil {
		err = writeErr
	}
	return body, m, err
}

// This is explicitly host-provenance target health, not a Core learner or an
// Android benchmark. Each value below comes from an actual reserved-target
// failed original socket and an actual completed alternative socket. It does
// not call probes or change the group's current selection.
type scopedSocketHealth struct {
	observed int64
	network  string
	tcp, udp bool
}

func (h scopedSocketHealth) ReadScopedEnhancementHealth(_ *appservice.RuntimeEnhancementExecutionLease, r tunnel.RouteResolution, candidates []ScopedEnhancementCandidate, _ string, now int64) (ScopedEnhancementHealthSnapshot, bool) {
	if r.Host != "scope.example" || r.DestinationPort != 80 || (r.Network == "tcp" && !h.tcp) || (r.Network == "udp" && !h.udp) {
		return ScopedEnhancementHealthSnapshot{}, false
	}
	out := ScopedEnhancementHealthSnapshot{ObservedAtUnixMS: h.observed, ValidUntilUnixMS: h.observed + 10000}
	for _, candidate := range candidates {
		row := routing.PathHealth{ContextID: h.network, EvidenceCount: 1, LastObservedUnixMS: h.observed, State: routing.PathHealthHealthy,
			AvailabilityConfidenceBPS: 10000, ConnectLatencyP50MS: 1, ConnectLatencyP95MS: 1}
		if candidate.Original {
			row.State = routing.PathHealthUnhealthy
			row.ConsecutiveFailures = 1
			row.AvailabilityConfidenceBPS = 0
		}
		out.Health = append(out.Health, routing.ScopedNativeRankHealth{Identity: candidate.Identity, Health: row})
	}
	return out, now < out.ValidUntilUnixMS
}

func scopedAlternativeSample(t *testing.T, s *scopedSOCKSFixture, udp bool) {
	t.Helper()
	p := tunnel.Proxies()["healthy-alt"] // Actual test-only parsed object, never a production candidate lookup.
	m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, Host: "scope.example", DstIP: netip.MustParseAddr("198.51.100.10"), DstPort: 80}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if udp {
		m.NetWork = C.UDP
		pc, err := p.ListenPacketContext(ctx, m)
		if err != nil {
			t.Fatal(err)
		}
		defer pc.Close()
		_ = pc.SetDeadline(time.Now().Add(time.Second))
		payload := []byte("actual-alternative-udp-sample")
		if _, err = pc.WriteTo(payload, net.UDPAddrFromAddrPort(m.AddrPort())); err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, 256)
		n, _, err := pc.ReadFrom(buf)
		if err != nil || !bytes.Equal(payload, buf[:n]) {
			t.Fatal("actual alternative UDP sample", err)
		}
		return
	}
	conn, err := p.DialContext(ctx, m)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	_, _ = fmt.Fprintf(conn, "GET /sample HTTP/1.1\r\nHost: scope.example\r\nConnection: close\r\n\r\n")
	r, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(r.Body)
	_ = r.Body.Close()
	if err != nil || sha256.Sum256(body) != sha256.Sum256(s.body) {
		t.Fatal("actual alternative complete TCP sample", err)
	}
}

func TestScopedEnhancementActualConfirmedGroupAndRuleTCPSockets(t *testing.T) {
	for _, rule := range []bool{false, true} {
		t.Run(map[bool]string{false: "group", true: "rule"}[rule], func(t *testing.T) {
			f, socks, planning := scopedSocketFixture(t)
			source := ruleauthority.Read()
			if body, m, err := scopedTCPExchange(t, "scope.example"); err == nil || len(body) != 0 || m.RouteScopedExecution != nil {
				t.Fatal("failed original fixture was not an actual unchanged baseline", err)
			}
			scopedAlternativeSample(t, socks, false)
			planning.health = scopedSocketHealth{observed: time.Now().UnixMilli(), network: planning.Network.OpaqueID, tcp: true}
			lease := scopedEnhancementIssue(t, f, scopedSocketReview(t, f, rule, true), 46101)
			if err := InstallScopedEnhancementExecution(context.Background(), lease, planning); err != nil {
				t.Fatal(err)
			}
			if installedRoutePlanSnapshot.Load() != nil {
				t.Fatal("scoped installer borrowed shared legacy template")
			}
			before := socks.tcpConnects.Load()
			body, m, err := scopedTCPExchange(t, "scope.example")
			if err != nil || len(body) != len(socks.body) || sha256.Sum256(body) != sha256.Sum256(socks.body) || socks.tcpConnects.Load() != before+1 || m.RouteScopedExecution == nil {
				t.Fatal("confirmed actual native scoped TCP did not deliver full body", err, m)
			}
			if f.outer.Now() != "Inner" || f.inner.Now() != "local-proxy" || ruleauthority.Read() != source || m.RoutePlanApplied || m.RoutePlanHedged || m.RoutePlanSecondaryAdapter != "" || len(m.RoutePlanFallbackAdapters) != 0 {
				t.Fatal("scoped execution changed original source/manual state or global automatic plan")
			}
			// Retained public metadata/observer receipts cannot re-use occurrence.
			s := installedScopedEnhancements.Load().sessions[0]
			if s.Select(tunnel.RouteResolution{Network: "tcp", Mode: "rule", OriginalAdapter: "Review", RuleSpace: "main", RuleIndex: 2, RuleIndexKnown: true, RuleFingerprint: m.RouteRuleFingerprint}).ScopedExecution != nil {
				t.Fatal("reconstructed occurrence created capability")
			}
			if body, blocked, err := scopedTCPExchange(t, "blocked.example"); err == nil || len(body) != 0 || blocked.RouteScopedExecution != nil || socks.tcpConnects.Load() != before+1 {
				t.Fatal("REJECT rule borrowed a group/rule grant")
			}
		})
	}
}

func TestScopedEnhancementActualConfirmedRevocationAndColdBaselineTCP(t *testing.T) {
	f, socks, planning := scopedSocketFixture(t)
	lease := scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 46102)
	if err := InstallScopedEnhancementExecution(context.Background(), lease, planning); err != nil {
		t.Fatal(err)
	}
	if body, _, err := scopedTCPExchange(t, "scope.example"); err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || socks.tcpConnects.Load() != 1 {
		t.Fatal("cold context did not retain original first and then use its permitted pre-business alternate", err)
	}
	b := lease.Binding()
	payload, _ := json.Marshal(map[string]any{"profile_id": b.ProfileID, "record_id": b.RecordID, "expected_record_revision": b.RecordRevision,
		"expected_record_sha256": b.RecordSHA256, "expected_collection_revision": b.CollectionRevision, "expected_slot_revision": b.SlotRevision})
	out, err := f.service.ExecuteCoreMutation(context.Background(), enhancementGrantNativeMutation(t, appservice.CoreMutationRevokeEnhancementGrant, payload, 46103))
	if err != nil || out == nil || out.State != appservice.MutationStateCommitted || lease.Current() {
		t.Fatal("normal public durable revoke retained native authority", err, out)
	}
	if body, m, err := scopedTCPExchange(t, "scope.example"); err == nil || len(body) != 0 || m.RouteScopedExecution != nil || socks.tcpConnects.Load() != 1 {
		t.Fatal("revoked lease changed original socket execution")
	}
}

type scopedIngressPacket struct {
	payload []byte
	local   net.Addr
	reply   chan []byte
	dropped chan struct{}
	once    sync.Once
}

func (p *scopedIngressPacket) Data() []byte        { return p.payload }
func (p *scopedIngressPacket) LocalAddr() net.Addr { return p.local }
func (p *scopedIngressPacket) Drop()               { p.once.Do(func() { close(p.dropped) }) }
func (p *scopedIngressPacket) WriteBack(b []byte, _ net.Addr) (int, error) {
	select {
	case p.reply <- append([]byte{}, b...):
	default:
	}
	return len(b), nil
}

func TestScopedEnhancementUDPDeclinesAndOriginalSocketRemains(t *testing.T) {
	original, alternate := newScopedSOCKSFixtureWithUDPDelay(t, 25*time.Millisecond), newScopedSOCKSFixture(t)
	yaml := scopedSOCKSYAML(t, alternate)
	_, originalPort, _ := net.SplitHostPort(original.listener.Addr().String())
	lines := strings.Split(yaml, "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "  - {name: local-proxy,") {
			lines[i] = fmt.Sprintf("  - {name: local-proxy, type: socks5, server: 127.0.0.1, port: %s, udp: true}", originalPort)
		}
	}
	f := newEnhancementGrantNativeFixtureWithYAML(t, strings.Join(lines, "\n"))
	planning := scopedEnhancementDNSPlanning(t, f)
	// Both samples are ordinary real SOCKS UDP sockets, not scoped admission.
	// Controlled delay gives actual host-only evidence preferring the alternate.
	originalLatency := scopedOrdinaryUDPSample(t, tunnel.Proxies()["local-proxy"])
	alternateLatency := scopedOrdinaryUDPSample(t, tunnel.Proxies()["healthy-alt"])
	if originalLatency <= alternateLatency {
		t.Fatal("controlled actual UDP preference samples not ordered")
	}
	health := &scopedUDPPreferenceHealth{observed: time.Now().UnixMilli(), context: planning.Network.OpaqueID,
		originalMS: originalLatency, alternateMS: alternateLatency}
	planning.health = health
	oldStatus := tunnel.Status()
	tunnel.OnInnerLoading()
	var scopedUDPSelections atomic.Int64
	tunnel.SetRouteResolutionSelector(func(r tunnel.RouteResolution) tunnel.RouteResolutionSelection {
		selected := selectInstalledRoutePlan(r)
		if r.Network == C.UDP.String() && selected.ScopedExecution != nil {
			scopedUDPSelections.Add(1)
		}
		return selected
	})
	t.Cleanup(func() {
		tunnel.ClearRouteResolutionSelector()
		if oldStatus == tunnel.Running {
			tunnel.OnRunning()
		} else if oldStatus == tunnel.Inner {
			tunnel.OnInnerLoading()
		} else {
			tunnel.OnSuspend()
		}
	})
	lease := scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 46104)
	if err := InstallScopedEnhancementExecution(context.Background(), lease, planning); err != nil {
		t.Fatal(err)
	}
	if lane := installedScopedEnhancements.Load().sessions[0].networks["udp"]; len(lane.branches) != 0 {
		t.Fatal("unsupported scoped UDP branch was prepared")
	}
	// Rank is a decision helper, never authority. Independently verify the
	// samples would prefer the alternative; the UDP consumer must still decline.
	s := installedScopedEnhancements.Load().sessions[0]
	var projected []routing.ScopedNativeRankCandidate
	var infos []ScopedEnhancementCandidate
	for _, branch := range s.networks["tcp"].branches {
		projected = append(projected, routing.ScopedNativeRankCandidate{Identity: branch.info.Identity, Direction: branch.info.Direction})
		infos = append(infos, branch.info)
	}
	ranker, err := routing.PrepareScopedNativeRank(planning.Profile, planning.Generation, planning.Behavior, projected)
	if err != nil {
		t.Fatal(err)
	}
	evidence, _ := health.ReadScopedEnhancementHealth(nil, tunnel.RouteResolution{Host: "scope.example", DestinationPort: 80, Network: C.UDP.String()}, infos, "", time.Now().UnixMilli())
	ranked, err := ranker.Rank(routing.ScopedNativeRankInput{NowUnixMS: time.Now().UnixMilli(), ValidUntilUnixMS: s.binding.ValidUntilUnixMS,
		Network: planning.Network, MatchKey: routing.RouteMatchKey{Kind: "MATCH"}, Health: evidence.Health,
		HealthObservedAtUnixMS: evidence.ObservedAtUnixMS, HealthValidUntilUnixMS: evidence.ValidUntilUnixMS})
	if err != nil || len(ranked.OrderedCandidateIdentities) == 0 || ranked.OrderedCandidateIdentities[0] == s.networks["tcp"].original {
		t.Fatal("actual host samples did not prefer alternate", err)
	}
	health.calls.Store(0)
	prior := make(map[string]bool)
	statistic.DefaultManager.Range(func(c statistic.Tracker) bool { prior[c.ID()] = true; return true })
	t.Cleanup(func() {
		statistic.DefaultManager.Range(func(c statistic.Tracker) bool {
			if !prior[c.ID()] {
				_ = c.Close()
			}
			return true
		})
	})
	local, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()
	packet := &scopedIngressPacket{payload: []byte("ordinary-original-udp-complete-payload"), local: local.LocalAddr(), reply: make(chan []byte, 1), dropped: make(chan struct{})}
	m := &C.Metadata{Type: C.INNER, NetWork: C.UDP, Host: "scope.example", DstIP: netip.MustParseAddr("198.51.100.10"), DstPort: 80, SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: uint16(local.LocalAddr().(*net.UDPAddr).Port)}
	before := original.udpDatagrams.Load()
	beforeAssociations, alternateAssociations, alternateDatagrams := original.udpAssociations.Load(), alternate.udpAssociations.Load(), alternate.udpDatagrams.Load()
	tunnel.Tunnel.HandleUDPPacket(packet, m)
	select {
	case reply := <-packet.reply:
		if !bytes.Equal(reply, packet.payload) {
			t.Fatal("real SOCKS UDP payload changed")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("ordinary original real UDP did not complete after scoped TCP grant")
	}
	select {
	case <-packet.dropped:
	case <-time.After(time.Second):
		t.Fatal("native UDP packet ownership did not settle")
	}
	if original.udpDatagrams.Load() != before+1 || original.udpAssociations.Load() != beforeAssociations+1 || scopedUDPSelections.Load() != 0 || health.calls.Load() != 0 || alternate.udpAssociations.Load() != alternateAssociations || alternate.udpDatagrams.Load() != alternateDatagrams || alternate.tcpConnects.Load() != 0 || f.outer.Now() != "Inner" || f.inner.Now() != "local-proxy" {
		t.Fatal("scoped UDP was admitted, touched an alternate socket, duplicated payload or mutated manual selection")
	}
	// SOCKS relay wire contains a documentation-address destination, not a
	// disguised local target. Explicitly assert the fixture constant's port.
	if m.DstPort != 80 || m.DstIP != netip.MustParseAddr("198.51.100.10") {
		t.Fatal("UDP actual target port changed")
	}
}

func scopedOrdinaryUDPSample(t *testing.T, proxy C.Proxy) uint32 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	m := &C.Metadata{Type: C.INNER, NetWork: C.UDP, Host: "scope.example", DstIP: netip.MustParseAddr("198.51.100.10"), DstPort: 80}
	started := time.Now()
	pc, err := proxy.ListenPacketContext(ctx, m)
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	_ = pc.SetDeadline(time.Now().Add(time.Second))
	payload := []byte("ordinary-udp-actual-preference-sample")
	if _, err := pc.WriteTo(payload, net.UDPAddrFromAddrPort(m.AddrPort())); err != nil {
		t.Fatal(err)
	}
	buffer := make([]byte, 128)
	n, _, err := pc.ReadFrom(buffer)
	if err != nil || !bytes.Equal(buffer[:n], payload) {
		t.Fatal("actual ordinary UDP sample", err)
	}
	return uint32(time.Since(started).Milliseconds() + 1)
}

type scopedUDPPreferenceHealth struct {
	observed                int64
	context                 string
	originalMS, alternateMS uint32
	calls                   atomic.Int64
}

func (h *scopedUDPPreferenceHealth) ReadScopedEnhancementHealth(_ *appservice.RuntimeEnhancementExecutionLease, r tunnel.RouteResolution, candidates []ScopedEnhancementCandidate, _ string, now int64) (ScopedEnhancementHealthSnapshot, bool) {
	h.calls.Add(1)
	if r.Network != C.UDP.String() || r.Host != "scope.example" || r.DestinationPort != 80 {
		return ScopedEnhancementHealthSnapshot{}, false
	}
	snapshot := ScopedEnhancementHealthSnapshot{ObservedAtUnixMS: h.observed, ValidUntilUnixMS: h.observed + 10000}
	for _, candidate := range candidates {
		latency := h.alternateMS
		if candidate.Original {
			latency = h.originalMS
		}
		snapshot.Health = append(snapshot.Health, routing.ScopedNativeRankHealth{Identity: candidate.Identity, Health: routing.PathHealth{
			ContextID: h.context, EvidenceCount: 1, LastObservedUnixMS: h.observed, State: routing.PathHealthHealthy,
			AvailabilityConfidenceBPS: 10000, ConnectLatencyP50MS: latency, ConnectLatencyP95MS: latency}})
	}
	return snapshot, now < snapshot.ValidUntilUnixMS
}

func TestScopedEnhancementActualRuleOwnsOverlapAndBlocksGroupWhenUnavailable(t *testing.T) {
	f, socks, planning := scopedSocketFixture(t)
	if _, _, err := scopedTCPExchange(t, "scope.example"); err == nil {
		t.Fatal("expected actual original target failure")
	}
	scopedAlternativeSample(t, socks, false)
	planning.health = scopedSocketHealth{observed: time.Now().UnixMilli(), network: planning.Network.OpaqueID, tcp: true}
	group := scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 46105)
	rule := scopedEnhancementIssue(t, f, scopedSocketReview(t, f, true, true), 46106)
	// The second public commit invalidates the first execution lease's exact
	// state-version fence. Explicitly reissue the still-valid private group
	// anchor, so both opaque leases share the new current desired version.
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	group, err := f.service.IssueRuntimeEnhancementExecution(context.Background(), appservice.RuntimeEnhancementBindingRequest{
		ProfileID: f.profile.ID, RecordID: group.Binding().RecordID, ExpectedStateVersion: config.StateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256})
	if err != nil || !group.Current() || !rule.Current() {
		t.Fatal("actual overlapping committed anchors", err)
	}
	if err := InstallScopedEnhancementExecution(context.Background(), group, planning); err != nil {
		t.Fatal(err)
	}
	if err := InstallScopedEnhancementExecution(context.Background(), rule, planning); err != nil {
		t.Fatal(err)
	}
	before := socks.tcpConnects.Load()
	if body, m, err := scopedTCPExchange(t, "scope.example"); err != nil || !bytes.Equal(body, socks.body) || m.RouteScopedExecution == nil ||
		m.RouteGrantSHA256 != rule.Binding().RecordSHA256 || socks.tcpConnects.Load() != before+1 {
		t.Fatal("matching rule did not exclusively own the connection", err)
	}
	set := installedScopedEnhancements.Load()
	var groupSession, ruleSession *ScopedEnhancementExecution
	for _, session := range set.sessions {
		if session.facts.ScopeKind == "group" {
			groupSession = session
		} else if session.facts.ScopeKind == "rule" {
			ruleSession = session
		}
	}
	if groupSession == nil || ruleSession == nil || !groupSession.Current() || !ruleSession.Current() {
		t.Fatal("actual normal confirmed overlap not retained")
	}
	// A host-only unavailable-lease fence fixture makes ONLY the real rule
	// session Current fail while retaining its exact confirmed declaration.
	// This is not claimed to be real Core lock contention or forged consent.
	// Previously counting only nonnil selections let the current group swallow
	// this uncertain rule; static facts now deny, never mint a capability.
	ruleSession.lease = nil
	if ruleSession.Current() || !groupSession.Current() {
		t.Fatal("isolated rule-current failure fixture did not preserve current group")
	}
	if body, m, err := scopedTCPExchange(t, "scope.example"); err == nil || len(body) != 0 || m.RouteScopedExecution != nil || socks.tcpConnects.Load() != before+1 {
		t.Fatal("current group swallowed a retained exact rule after rule Current failure")
	}
}

func TestScopedEnhancementLargeGroupProjectsAuthorizedCandidatesWithoutSockets(t *testing.T) {
	socks := newScopedSOCKSFixture(t)
	yaml := scopedSOCKSYAML(t, socks)
	_, healthyPort, _ := net.SplitHostPort(socks.listener.Addr().String())
	var extra, members string
	for i := 0; i < 7; i++ {
		extra += fmt.Sprintf("  - {name: extra-%d, type: socks5, server: 127.0.0.1, port: %s, udp: true}\n", i, healthyPort)
		members += fmt.Sprintf(", extra-%d", i)
	}
	yaml = strings.Replace(yaml, "proxy-groups:\n", extra+"proxy-groups:\n", 1)
	yaml = strings.Replace(yaml, "[Inner, healthy-alt, DIRECT]", "[Inner, healthy-alt"+members+", DIRECT]", 1)
	f := newEnhancementGrantNativeFixtureWithYAML(t, yaml, map[string]string{"Review": "extra-6"})
	planning := scopedEnhancementDNSPlanning(t, f)
	lease := scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 46107)
	s, err := PrepareScopedEnhancementExecution(context.Background(), lease, planning)
	if err != nil {
		t.Fatal(err)
	}
	lane := s.networks["tcp"]
	if len(lane.branches) != tunnel.MaxRouteScopedTCPAttempts || len(lane.windows) < 2 || !lane.branches[0].info.Original || f.outer.Now() != "extra-6" {
		t.Fatal("large group lost the native original or candidate bound", len(lane.branches), f.outer.Now())
	}
	for _, branch := range lane.branches {
		if branch.info.Direction != "proxy" {
			t.Fatal("unauthorized cross-direction branch projected")
		}
	}
	if socks.tcpConnects.Load() != 0 || socks.udpAssociations.Load() != 0 || installedScopedEnhancements.Load() != nil {
		t.Fatal("bounded qualification allocated a socket or published partial authority")
	}
}

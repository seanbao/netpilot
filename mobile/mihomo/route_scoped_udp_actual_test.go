package mihomo

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/transport/socks5"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

// Real SOCKS UDP association -> independent real UDP4/UDP6 origin. Reserved
// global targets travel on the actual SOCKS wire, not an interface/public net.
// No source mapping, permission, packet peer or outcome is synthesized.
type scopedUDPRelayFixture struct {
	setupDelay       atomic.Int64
	firstReplyDelay  atomic.Int64
	tcp              net.Listener
	respondToSetup   func(net.Conn)
	mu               sync.Mutex
	connections      map[net.Conn]bool
	allowed          map[string]*net.UDPAddr
	associations     atomic.Int64
	forwarded        atomic.Int64
	wg               sync.WaitGroup
	sendMu           sync.Mutex // Explicit fixture joins only; the relay never takes it.
	received         atomic.Uint64
	discard          atomic.Bool
	discarded        chan [32]byte
	completionArmed  atomic.Bool
	completions      chan scopedUDPRelayCompletion
	confirmedReceive uint64 // Protected by sendMu.
	confirmedCommit  int64
	completionPeers  map[scopedUDPRelaySendKey]scopedUDPRelayCompletion
}

// These correlate real fixture I/O; they carry no Native/Core witness or permit.
type scopedUDPRelayCompletion struct {
	receiveOrdinal                  uint64
	commitOrdinal                   int64
	association                     int64
	relay, client, upstream, origin netip.AddrPort
	destination                     string
	payloadSize                     int
	payloadSHA                      [32]byte
}

type scopedUDPRelaySendKey struct{ source, host, destination string }

func scopedUDPRelayTuple(addr *net.UDPAddr) netip.AddrPort {
	p := addr.AddrPort()
	return netip.AddrPortFrom(p.Addr().Unmap(), p.Port())
}

func newScopedUDPRelayFixture(t *testing.T) *scopedUDPRelayFixture {
	t.Helper()
	return newScopedUDPRelayFixtureWithSetup(t, nil)
}

func newScopedUDPRelayFixtureWithSetup(t *testing.T, respond func(net.Conn)) *scopedUDPRelayFixture {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &scopedUDPRelayFixture{tcp: l, respondToSetup: respond, connections: make(map[net.Conn]bool), allowed: make(map[string]*net.UDPAddr),
		discarded:   make(chan [32]byte, 8),
		completions: make(chan scopedUDPRelayCompletion, 64), completionPeers: make(map[scopedUDPRelaySendKey]scopedUDPRelayCompletion)}
	f.wg.Add(1)
	go func() {
		defer f.wg.Done()
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			f.mu.Lock()
			f.connections[c] = true
			f.mu.Unlock()
			f.wg.Add(1)
			go func() { defer f.wg.Done(); f.serve(c); f.mu.Lock(); delete(f.connections, c); f.mu.Unlock() }()
		}
	}()
	t.Cleanup(func() {
		_ = f.tcp.Close()
		f.mu.Lock()
		for c := range f.connections {
			_ = c.Close()
		}
		f.mu.Unlock()
		f.wg.Wait()
	})
	return f
}

func (f *scopedUDPRelayFixture) serve(c net.Conn) {
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(50 * time.Second))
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
	if _, err := io.ReadFull(c, head[:]); err != nil || head[0] != 5 || head[1] != socks5.CmdUDPAssociate || head[2] != 0 {
		return
	}
	if _, err := socks5.ReadAddr0(c); err != nil {
		return
	}
	if delay := f.setupDelay.Load(); delay > 0 {
		time.Sleep(time.Duration(delay))
	}
	if f.respondToSetup != nil {
		f.respondToSetup(c)
		return
	}
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return
	}
	defer pc.Close()
	if _, err := c.Write(append([]byte{5, 0, 0}, socks5.ParseAddrToSocksAddr(pc.LocalAddr())...)); err != nil {
		return
	}
	association := f.associations.Add(1)
	var mu sync.Mutex
	var replies sync.WaitGroup
	upstreams := map[string]*net.UDPConn{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			wire := make([]byte, 65536)
			n, client, err := pc.ReadFromUDP(wire)
			if err != nil {
				return
			}
			destination, payload, err := socks5.DecodeUDPPacket(wire[:n])
			if err != nil {
				continue
			}
			f.mu.Lock()
			origin := f.allowed[destination.String()]
			f.mu.Unlock()
			if origin == nil {
				continue
			}
			receiveOrdinal := f.received.Add(1)
			if f.discard.Load() {
				select {
				case f.discarded <- sha256.Sum256(payload):
				default:
				}
				continue
			}
			mu.Lock()
			upstream := upstreams[destination.String()]
			if upstream == nil {
				family := "udp4"
				if origin.IP.To4() == nil {
					family = "udp6"
				}
				upstream, err = net.DialUDP(family, nil, origin)
				if err != nil {
					mu.Unlock()
					continue
				}
				upstreams[destination.String()] = upstream
				replies.Add(1)
				go func(conn *net.UDPConn, target socks5.Addr, peer *net.UDPAddr) {
					defer replies.Done()
					delay := time.Duration(f.firstReplyDelay.Load())
					for {
						data := make([]byte, 65536)
						n, err := conn.Read(data)
						if err != nil {
							return
						}
						if delay > 0 {
							time.Sleep(delay)
							delay = 0
						}
						encoded, err := socks5.EncodeUDPPacket(target, data[:n])
						if err == nil {
							_, _ = pc.WriteToUDP(encoded, peer)
						}
					}
				}(upstream, append(socks5.Addr(nil), destination...), client)
			}
			mu.Unlock()
			if n, err := upstream.Write(payload); err == nil && n == len(payload) {
				commitOrdinal := f.forwarded.Add(1)
				if f.completionArmed.Load() {
					completion := scopedUDPRelayCompletion{receiveOrdinal: receiveOrdinal, commitOrdinal: commitOrdinal, association: association,
						relay: scopedUDPRelayTuple(pc.LocalAddr().(*net.UDPAddr)), client: scopedUDPRelayTuple(client),
						upstream: scopedUDPRelayTuple(upstream.LocalAddr().(*net.UDPAddr)), origin: scopedUDPRelayTuple(upstream.RemoteAddr().(*net.UDPAddr)),
						destination: destination.String(), payloadSize: len(payload), payloadSHA: sha256.Sum256(payload)}
					select {
					case f.completions <- completion:
					default: // A lost notification fails the existing bounded join.
					}
				}
			}
		}
	}()
	_, _ = io.Copy(io.Discard, c)
	_ = pc.Close()
	<-done
	mu.Lock()
	for _, conn := range upstreams {
		_ = conn.Close()
	}
	mu.Unlock()
	replies.Wait()
}

type scopedUDPEchoFixture struct {
	pc       *net.UDPConn
	prefix   string
	requests atomic.Int64
	mu       sync.Mutex
	sources  []string
	sha      [][32]byte
}

func newScopedUDPEchoFixture(t *testing.T, family, prefix string) *scopedUDPEchoFixture {
	t.Helper()
	ip := net.IPv4(127, 0, 0, 1)
	if family == "udp6" {
		ip = net.IPv6loopback
	}
	pc, err := net.ListenUDP(family, &net.UDPAddr{IP: ip})
	if err != nil {
		t.Fatal("real origin family", family, err)
	}
	f := &scopedUDPEchoFixture{pc: pc, prefix: prefix}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			b := make([]byte, 65536)
			n, peer, err := pc.ReadFromUDP(b)
			if err != nil {
				return
			}
			f.requests.Add(1)
			f.mu.Lock()
			f.sources = append(f.sources, peer.String())
			f.sha = append(f.sha, sha256.Sum256(b[:n]))
			f.mu.Unlock()
			_, _ = pc.WriteToUDP(append([]byte(prefix), b[:n]...), peer)
		}
	}()
	t.Cleanup(func() { _ = pc.Close(); <-done })
	return f
}

func scopedUDPActualLab(t *testing.T, family string) (enhancementGrantNativeFixture, ScopedEnhancementPlanningContext, *scopedUDPRelayFixture, *scopedUDPRelayFixture, *scopedUDPEchoFixture, *scopedUDPEchoFixture, netip.Addr) {
	t.Helper()
	return scopedUDPActualLabWithPrimary(t, family, nil)
}

func scopedUDPActualLabWithPrimary(t *testing.T, family string, primary *scopedUDPRelayFixture) (enhancementGrantNativeFixture, ScopedEnhancementPlanningContext, *scopedUDPRelayFixture, *scopedUDPRelayFixture, *scopedUDPEchoFixture, *scopedUDPEchoFixture, netip.Addr) {
	t.Helper()
	return scopedUDPActualLabWithHost(t, family, primary, "127.0.0.1")
}

func scopedUDPActualLabWithHost(t *testing.T, family string, primary *scopedUDPRelayFixture, primaryHost string) (enhancementGrantNativeFixture, ScopedEnhancementPlanningContext, *scopedUDPRelayFixture, *scopedUDPRelayFixture, *scopedUDPEchoFixture, *scopedUDPEchoFixture, netip.Addr) {
	t.Helper()
	for len(DrainScopedEnhancementUDPObservations(64)) != 0 {
	}
	a, b := newScopedUDPRelayFixture(t), newScopedUDPRelayFixture(t)
	originA, originB := newScopedUDPEchoFixture(t, family, "A:"), newScopedUDPEchoFixture(t, family, "B:")
	destination := netip.MustParseAddr("198.51.100.10")
	if family == "udp6" {
		destination = netip.MustParseAddr("2001:db8::10")
	}
	address := net.JoinHostPort(destination.String(), "80")
	a.allowed[address], b.allowed[address] = originA.pc.LocalAddr().(*net.UDPAddr), originB.pc.LocalAddr().(*net.UDPAddr)
	var primaryAddr string
	if primary == nil {
		refused, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		primaryAddr = refused.Addr().String()
		_ = refused.Close()
	} else {
		primaryAddr = primary.tcp.Addr().String()
	}
	_, primaryPort, _ := net.SplitHostPort(primaryAddr)
	_, aPort, _ := net.SplitHostPort(a.tcp.Addr().String())
	_, bPort, _ := net.SplitHostPort(b.tcp.Addr().String())
	yaml := fmt.Sprintf(`mode: rule
proxies:
  - {name: local-proxy, type: socks5, server: %s, port: %s, udp: true}
  - {name: healthy-alt, type: socks5, server: 127.0.0.1, port: %s, udp: true}
  - {name: native-b, type: socks5, server: 127.0.0.1, port: %s, udp: true}
proxy-groups:
  - {name: Inner, type: select, proxies: [local-proxy, DIRECT]}
  - {name: Review, type: select, proxies: [Inner, healthy-alt, DIRECT]}
rules:
  - DOMAIN,scope.example,Review
  - DOMAIN,other.example,native-b
  - DOMAIN,ungranted-alt.example,healthy-alt
  - DOMAIN,invalid.example,Review
  - DOMAIN,blocked.example,REJECT
  - DOMAIN,localhost,DIRECT
  - MATCH,REJECT
`, primaryHost, primaryPort, aPort, bPort)
	f := newEnhancementGrantNativeFixtureWithYAMLStrategy(t, yaml, "RUNTIME_STRATEGY_BALANCED")
	_ = scopedMigrationBuildCatalog(t, f)
	scopedMigrationReadmit(t, &f)
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	prior := map[string]bool{}
	statistic.DefaultManager.Range(func(c statistic.Tracker) bool { prior[c.ID()] = true; return true })
	t.Cleanup(func() {
		statistic.DefaultManager.Range(func(c statistic.Tracker) bool {
			if !prior[c.ID()] {
				_ = c.Close()
			}
			return true
		})
	})
	return f, planning, a, b, originA, originB, destination
}

func scopedUDPActualSend(t *testing.T, local net.Addr, host string, destination netip.Addr, payload []byte, expect string, relays ...*scopedUDPRelayFixture) *C.Metadata {
	t.Helper()
	if len(relays) > 1 || len(relays) == 1 && relays[0] == nil {
		t.Fatal("one actual relay is required for an explicit fixture join")
	}
	var relay *scopedUDPRelayFixture
	if len(relays) == 1 {
		relay = relays[0]
	}
	m, reply := scopedUDPActualExchange(t, local, host, destination, netip.AddrPortFrom(destination, 80), payload, relay)
	if !bytes.Equal(reply, append([]byte(expect), payload...)) {
		t.Fatalf("actual full UDP body changed: bytes=%d hash=%x", len(reply), sha256.Sum256(reply))
	}
	return m
}

// A reply can arrive before the relay commits its upstream write count.
// Join that exact write using the expected SOCKS peer, while the original
// ingress address (possibly a fake IP) still goes through native resolution.
func scopedUDPActualExchange(t *testing.T, local net.Addr, host string, ingress netip.Addr, wire netip.AddrPort, payload []byte, relay *scopedUDPRelayFixture) (*C.Metadata, []byte) {
	t.Helper()
	var receiveOrdinal uint64
	var origin netip.AddrPort
	var key scopedUDPRelaySendKey
	var payloadSHA [32]byte
	if relay != nil {
		relay.sendMu.Lock()
		defer relay.sendMu.Unlock()
		floor := relay.received.Load()
		if floor != relay.confirmedReceive || floor == ^uint64(0) {
			t.Fatalf("relay has an unexpected unjoined receive: actual=%d confirmed=%d", floor, relay.confirmedReceive)
		}
		receiveOrdinal = floor + 1
		key = scopedUDPRelaySendKey{source: local.String(), host: host, destination: wire.String()}
		relay.mu.Lock()
		allowed := relay.allowed[key.destination]
		if allowed != nil {
			origin = scopedUDPRelayTuple(allowed)
		}
		relay.mu.Unlock()
		if !origin.IsValid() {
			t.Fatal("actual relay has no declared origin for this destination")
		}
		payloadSHA = sha256.Sum256(payload)
		relay.completionArmed.Store(true)
		defer relay.completionArmed.Store(false)
	}
	p := &scopedIngressPacket{payload: append([]byte(nil), payload...), local: local, reply: make(chan []byte, 1), dropped: make(chan struct{})}
	m := &C.Metadata{Type: C.INNER, NetWork: C.UDP, Host: host, DstIP: ingress, DstPort: wire.Port()}
	tunnel.Tunnel.HandleUDPPacket(p, m)
	var reply []byte
	select {
	case reply = <-p.reply:
	case <-time.After(3 * time.Second):
		t.Fatal("actual UDP reply missing", host, ingress, wire.Port())
	}
	// The original post-reply ownership second covers both actual completions.
	ownershipUntil := time.Now().Add(time.Second)
	timer := time.NewTimer(time.Until(ownershipUntil))
	defer timer.Stop()
	drop := p.dropped
	var completions <-chan scopedUDPRelayCompletion
	if relay != nil {
		completions = relay.completions
	}
	dropped, completed := false, relay == nil
	var accepted scopedUDPRelayCompletion
	for !dropped || !completed {
		select {
		case <-drop:
			dropped, drop = true, nil
		case completion := <-completions:
			if completion.receiveOrdinal != receiveOrdinal || completion.commitOrdinal <= relay.confirmedCommit || completion.association <= 0 ||
				!completion.relay.IsValid() || !completion.client.IsValid() || !completion.upstream.IsValid() || completion.origin != origin ||
				completion.destination != key.destination || completion.payloadSize != len(payload) || completion.payloadSHA != payloadSHA {
				t.Fatalf("actual relay completion does not match this receive: want_ordinal=%d completion=%+v", receiveOrdinal, completion)
			}
			if previous, exists := relay.completionPeers[key]; exists &&
				(previous.association != completion.association || previous.relay != completion.relay || previous.client != completion.client ||
					previous.upstream != completion.upstream || previous.origin != completion.origin) {
				t.Fatal("existing actual relay association or peer tuple changed")
			}
			accepted, completed, completions = completion, true, nil
		case <-timer.C:
			t.Fatalf("packet ownership did not settle: native_drop=%t relay_completion=%t", dropped, completed)
		}
	}
	if !time.Now().Before(ownershipUntil) {
		t.Fatal("packet ownership completed outside its original post-reply second")
	}
	if relay != nil {
		if relay.received.Load() != receiveOrdinal {
			t.Fatal("relay received an unexpected additional packet during this join")
		}
		relay.confirmedReceive, relay.confirmedCommit = receiveOrdinal, accepted.commitOrdinal
		relay.completionPeers[key] = accepted
	}
	return m, reply
}

func scopedUDPActualRevoke(t *testing.T, f enhancementGrantNativeFixture, lease *appservice.RuntimeEnhancementExecutionLease) {
	t.Helper()
	b := lease.Binding()
	payload, _ := json.Marshal(map[string]any{"profile_id": b.ProfileID, "record_id": b.RecordID, "expected_record_revision": b.RecordRevision,
		"expected_record_sha256": b.RecordSHA256, "expected_collection_revision": b.CollectionRevision, "expected_slot_revision": b.SlotRevision})
	out, err := f.service.ExecuteCoreMutation(context.Background(), enhancementGrantNativeMutation(t, appservice.CoreMutationRevokeEnhancementGrant, payload, 50102))
	if err != nil || out == nil || out.State != appservice.MutationStateCommitted || lease.Current() {
		t.Fatal("actual public revoke", err, out)
	}
}

func TestScopedUDPActualSetupFailureAndCallerCancellation(t *testing.T) {
	for _, kind := range []string{"dial_timeout", "network_unreachable", "connection_reset", "caller_cancel"} {
		t.Run(kind, func(t *testing.T) {
			started, closed := make(chan struct{}, 2), make(chan struct{}, 2)
			primary := newScopedUDPRelayFixtureWithSetup(t, func(c net.Conn) {
				started <- struct{}{}
				defer func() { closed <- struct{}{} }()
				switch kind {
				case "network_unreachable":
					_, _ = c.Write([]byte{5, byte(socks5.ErrNetworkUnreachable), 0, 1, 0, 0, 0, 0, 0, 0})
				case "connection_reset":
					_ = c.(*net.TCPConn).SetLinger(0)
				default:
					_, _ = io.Copy(io.Discard, c)
				}
			})
			f, planning, alternate, _, origin, _, destination := scopedUDPActualLabWithPrimary(t, "udp4", primary)
			ordinal := uint32(0)
			_, learner := scopedMigrationInstall(t, f, planning, &ordinal, 51349)
			local, err := net.ListenPacket("udp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer local.Close()
			if kind == "caller_cancel" {
				packet := &scopedIngressPacket{payload: []byte("cancel before association"), local: local.LocalAddr(), dropped: make(chan struct{}), reply: make(chan []byte, 1)}
				tunnel.Tunnel.HandleUDPPacket(packet, &C.Metadata{Type: C.INNER, NetWork: C.UDP, Host: "scope.example", DstIP: destination, DstPort: 80})
				select {
				case <-started:
				case <-time.After(time.Second):
					t.Fatal("SOCKS server never received UDP ASSOCIATE")
				}
				tunnel.CloseRouteScopedUDPAssociations()
				select {
				case <-closed:
				case <-time.After(time.Second):
					t.Fatal("caller cancellation did not close SOCKS handshake")
				}
				select {
				case <-packet.dropped:
				case <-time.After(time.Second):
					t.Fatal("cancelled datagram still pending")
				}
				if alternate.associations.Load() != 0 || origin.requests.Load() != 0 || len(DrainScopedEnhancementUDPObservations(64)) != 0 {
					t.Fatal("caller cancellation retried or became route health")
				}
				return
			}
			scopedUDPActualSend(t, local.LocalAddr(), "scope.example", destination, []byte("one datagram after setup failure"), "A:", alternate)
			matched := DrainScopedEnhancementUDPOutcomes(64)
			if len(matched) != 1 || matched[0].Facts().Kind != "datagram_bidirectional" {
				t.Fatal("missing the alternate's exact matched exchange")
			}
			if result, err := learner.Ingest(t.Context(), matched); err != nil || result.Accepted != 1 {
				t.Fatal("alternate delivery did not reach route health", result, err)
			}
			failures := DrainScopedEnhancementUDPObservations(64)
			if len(failures) != 1 || failures[0].Facts().ErrorKind != kind || !failures[0].(*ScopedEnhancementUDPOutcome).TargetDatagramSetupFailed() ||
				primary.associations.Load() != 0 || alternate.associations.Load() != 1 || origin.requests.Load() != 1 {
				t.Fatalf("expected one %s setup failure and one alternate delivery, failures=%d", kind, len(failures))
			}
			if result, err := learner.Ingest(t.Context(), failures); err != nil || result.Accepted != 1 || result.Ignored != 0 {
				t.Fatal("failed setup did not reach scoped route health", result, err)
			}
		})
	}
}

func TestScopedUDPActualAssociationIsolatesNativeSameSourceAndKeepsRevokedSession(t *testing.T) {
	for _, family := range []string{"udp4", "udp6"} {
		t.Run(family, func(t *testing.T) {
			f, planning, a, b, originA, originB, destination := scopedUDPActualLab(t, family)
			local, err := net.ListenPacket("udp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer local.Close()
			// Remain below the unchanged native SOCKS receive-buffer budget.
			// This is not a claim about jumbo/fragmented UDP compatibility.
			payload := bytes.Repeat([]byte("actual-scoped-UDP-complete-payload\n"), 128)
			// Native B is established first, before any grant. A must not borrow
			// B's original source-key association when the grant is confirmed.
			scopedUDPActualSend(t, local.LocalAddr(), "other.example", destination, payload, "B:", b)
			ordinal := uint32(0)
			collection, learner := scopedMigrationInstall(t, f, planning, &ordinal, 50101)
			scopedUDPActualSend(t, local.LocalAddr(), "scope.example", destination, payload, "A:", a)
			rows := DrainScopedEnhancementUDPOutcomes(64)
			if len(rows) != 1 {
				t.Fatalf("actual matched exchange witnesses=%d want=1; allocation is not a learning fact", len(rows))
			}
			var exchange *ScopedEnhancementUDPOutcome
			for _, w := range rows {
				facts := w.Facts()
				if !w.Current() || facts.Query.Target.Identity.Protocol != routing.TargetUDP || facts.Query.Target.Identity.Value != "scope.example" ||
					facts.Query.OriginalAdapter != "Review" || facts.Flow != nil || facts.Trial != nil || len(facts.Windows) != 0 || facts.ElapsedMS != 0 {
					t.Fatal("actual UDP custody mislabeled", facts)
				}
				if _, err := json.Marshal(w); err == nil {
					t.Fatal("private witness serialized")
				}
				if facts.Kind == "datagram_bidirectional" {
					exchange = w.(*ScopedEnhancementUDPOutcome)
					proof, ok := exchange.TargetDatagramExchange()
					if !ok || proof.PeerIP != destination.String() || proof.PeerPort != 80 || proof.SentBytes != uint64(len(payload)) || proof.ReceivedBytes != uint64(len(payload)+2) {
						t.Fatal("actual successful WriteTo/matched pre-DNAT reply join missing", proof)
					}
				}
			}
			if exchange == nil {
				t.Fatal("actual bidirectional receipt absent")
			}
			result, err := learner.Ingest(context.Background(), rows)
			if err != nil || result.Accepted != 1 || result.Ignored != 0 {
				t.Fatal("UDP learning did not preserve unknown socket creation", result, err)
			}
			health, ok := learner.Read(exchange.Lease(), exchange.Facts().Query, time.Now().UnixMilli())
			if !ok || len(health.Health) != 1 || health.Health[0].Health.State != routing.PathHealthHealthy || health.Health[0].Health.ConnectLatencyP50MS != 0 || health.Trial != nil || health.TransferComparison != nil {
				t.Fatal("real UDP reply did not yield only zero-RTT bidirectional availability", health)
			}
			// Both packets share the exact original source and documentation IP.
			// Explicit B never borrows the scoped A pc/permission/target evidence.
			scopedUDPActualSend(t, local.LocalAddr(), "other.example", destination, payload, "B:", b)
			scopedUDPActualSend(t, local.LocalAddr(), "scope.example", destination, payload, "A:", a)
			if len(DrainScopedEnhancementUDPOutcomes(64)) != 0 || a.associations.Load() != 1 || b.associations.Load() != 1 || a.forwarded.Load() != 2 || b.forwarded.Load() != 2 {
				t.Fatal("same-source target cross-use, per-packet Rank/association recreation or duplicate business packet")
			}
			lease := collection.private.core.Leases()[0]
			scopedUDPActualRevoke(t, f, lease)
			// Revoke blocks NEW associations, not A's admitted transport/security
			// session. It also must not close/re-route unrelated native B.
			scopedUDPActualSend(t, local.LocalAddr(), "scope.example", destination, payload, "A:", a)
			scopedUDPActualSend(t, local.LocalAddr(), "other.example", destination, payload, "B:", b)
			fresh, err := net.ListenPacket("udp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer fresh.Close()
			blocked := &scopedUDPSettlementPacket{scopedIngressPacket: &scopedIngressPacket{payload: payload, local: fresh.LocalAddr(), reply: make(chan []byte, 1), dropped: make(chan struct{})}, started: time.Now()}
			tunnel.Tunnel.HandleUDPPacket(blocked, &C.Metadata{Type: C.INNER, NetWork: C.UDP, Host: "scope.example", DstIP: destination, DstPort: 80})
			// Native tunnel.retry waits after all ten refusals, including the
			// final one. Its capped jittered backoff can total 4.27s, so the old
			// 4s observation expired before a legal retry sequence completed.
			// Observe the unchanged native dial budget plus the same 1s packet
			// ownership window used by scopedUDPActualSend. No resend, authority
			// renewal or existing A/B association close is performed here.
			settlementBudget := C.DefaultUDPTimeout + time.Second
			if !blocked.waitUntil(blocked.started.Add(settlementBudget)) {
				t.Fatalf("revoked new original refused association did not settle: elapsed=%s native_dial_budget=%s ownership_observation=1s", time.Since(blocked.started), C.DefaultUDPTimeout)
			}
			t.Logf("diagnostic revoked native refusal: family=%s packet_drop_after=%s exceeded_original_4s=%t native_dial_budget=%s ownership_observation=1s A_associations=%d B_associations=%d A_forwarded=%d B_forwarded=%d", family, time.Duration(blocked.droppedAfter.Load()), time.Duration(blocked.droppedAfter.Load()) > 4*time.Second, C.DefaultUDPTimeout, a.associations.Load(), b.associations.Load(), a.forwarded.Load(), b.forwarded.Load())
			select {
			case <-blocked.reply:
				t.Fatal("revoked new source borrowed old scope socket")
			default:
			}
			if a.associations.Load() != 1 || b.associations.Load() != 1 || a.forwarded.Load() != 3 || b.forwarded.Load() != 3 ||
				originA.requests.Load() != 3 || originB.requests.Load() != 3 || len(DrainScopedEnhancementUDPOutcomes(64)) != 0 {
				t.Fatal("actual origin/association counts show replay, cross-lane use or post-revoke learning")
			}
			for _, origin := range []*scopedUDPEchoFixture{originA, originB} {
				origin.mu.Lock()
				if len(origin.sources) != 3 || origin.sources[0] != origin.sources[1] || origin.sources[1] != origin.sources[2] {
					t.Error("already admitted actual origin transport changed")
				}
				for _, got := range origin.sha {
					if got != sha256.Sum256(payload) {
						t.Error("origin received incomplete/replayed payload")
					}
				}
				origin.mu.Unlock()
			}
			t.Logf("scope=host native socket/Core public scope; %s actual origins A=3 B=3, one association per lane, full body SHA256=%x; not Android VPN/QUIC proof", family, sha256.Sum256(payload))
		})
	}
}

func TestScopedUDPZeroOpaqueReceiptAndNonPositiveDrainLimit(t *testing.T) {
	if (&tunnel.RouteScopedUDPAssociation{}).NativeCurrent() || (&tunnel.RouteScopedUDPOutcome{}).MatchedBidirectional() || (&ScopedEnhancementUDPOutcome{}).Current() {
		t.Fatal("empty opaque objects created UDP evidence")
	}
	if DrainScopedEnhancementUDPOutcomes(0) != nil || DrainScopedEnhancementUDPOutcomes(-1) != nil {
		t.Fatal("non-positive drain consumed an independent batch")
	}
	if _, err := json.Marshal(&ScopedEnhancementUDPOutcome{}); err == nil {
		t.Fatal("UDP private witness JSON constructor exists")
	}
}

func TestScopedUDPActualNewREJECTDoesNotBorrowNativeSameSourceAssociation(t *testing.T) {
	f, planning, a, b, _, originB, destination := scopedUDPActualLab(t, "udp4")
	local, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()
	payload := []byte("one actual native B baseline then hard REJECT")
	scopedUDPActualSend(t, local.LocalAddr(), "other.example", destination, payload, "B:", b)
	ordinal := uint32(0)
	_, _ = scopedMigrationInstall(t, f, planning, &ordinal, 50105)
	scopedUDPActualSend(t, local.LocalAddr(), "scope.example", destination, payload, "A:", a)
	packet := &scopedIngressPacket{payload: payload, local: local.LocalAddr(), reply: make(chan []byte, 1), dropped: make(chan struct{})}
	tunnel.Tunnel.HandleUDPPacket(packet, &C.Metadata{Type: C.INNER, NetWork: C.UDP, Host: "blocked.example", DstIP: destination, DstPort: 80})
	select {
	case <-packet.dropped:
	case <-time.After(time.Second):
		t.Fatal("hard REJECT ownership not settled")
	}
	// A real returned reply would prove this new target borrowed an older
	// native source-key pc, even though it did not borrow the scoped A pc.
	select {
	case reply := <-packet.reply:
		t.Fatalf("actual hard REJECT borrowed native B association: reply=%q originB=%d", reply, originB.requests.Load())
	case <-time.After(100 * time.Millisecond):
	}
	if originB.requests.Load() != 1 || b.forwarded.Load() != 1 || a.forwarded.Load() != 1 {
		t.Fatal("hard REJECT was transmitted on an existing source-key lane")
	}
}

func TestScopedUDPActualLocalAndDifferentOriginalProxyKeepNativeRules(t *testing.T) {
	f, planning, a, b, originA, originB, destination := scopedUDPActualLab(t, "udp4")
	localOrigin := newScopedUDPEchoFixture(t, "udp4", "LOCAL:")
	local, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()
	payload := []byte("exact original UDP rule, not a borrowed enhancement")
	scopedUDPActualSend(t, local.LocalAddr(), "other.example", destination, payload, "B:", b)
	ordinal := uint32(0)
	_, _ = scopedMigrationInstall(t, f, planning, &ordinal, 50106)
	scopedUDPActualSend(t, local.LocalAddr(), "scope.example", destination, payload, "A:", a)
	if len(DrainScopedEnhancementUDPOutcomes(64)) != 1 {
		t.Fatal("actual scope A custody unavailable")
	}
	// New target's original rule explicitly names healthy-alt. It may use that
	// native leaf without a grant, but not B's already-created source-key pc.
	scopedUDPActualSend(t, local.LocalAddr(), "ungranted-alt.example", destination, payload, "A:", a)
	for i := 0; i < 2; i++ {
		packet := &scopedIngressPacket{payload: payload, local: local.LocalAddr(), reply: make(chan []byte, 1), dropped: make(chan struct{})}
		peer := localOrigin.pc.LocalAddr().(*net.UDPAddr).AddrPort()
		tunnel.Tunnel.HandleUDPPacket(packet, &C.Metadata{Type: C.INNER, NetWork: C.UDP, Host: "localhost", DstIP: peer.Addr(), DstPort: peer.Port()})
		select {
		case reply := <-packet.reply:
			if !bytes.Equal(reply, append([]byte("LOCAL:"), payload...)) {
				t.Fatal("original local DIRECT payload changed")
			}
		case <-time.After(2 * time.Second):
			t.Fatal("new local target was dropped or sent via an old proxy")
		}
		select {
		case <-packet.dropped:
		case <-time.After(time.Second):
			t.Fatal("native local ownership unsettled")
		}
	}
	scopedUDPActualSend(t, local.LocalAddr(), "other.example", destination, payload, "B:", b)
	if a.associations.Load() != 2 || b.associations.Load() != 1 || a.forwarded.Load() != 2 || b.forwarded.Load() != 2 ||
		originA.requests.Load() != 2 || originB.requests.Load() != 2 || localOrigin.requests.Load() != 2 || len(DrainScopedEnhancementUDPOutcomes(64)) != 0 {
		t.Fatal("original-rule exception borrowed scoped permissions, rerouted B or fabricated learning")
	}
	localOrigin.mu.Lock()
	if len(localOrigin.sources) != 2 || localOrigin.sources[0] != localOrigin.sources[1] {
		t.Error("existing native local association was reallocated")
	}
	localOrigin.mu.Unlock()
}

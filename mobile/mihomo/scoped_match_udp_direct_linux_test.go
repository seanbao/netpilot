//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"context"
	"fmt"
	"github.com/metacubex/mihomo/component/trie"
	"net"
	"net/netip"
	"os/exec"
	"slices"
	"testing"
	"time"

	http "github.com/metacubex/http"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/tunnel"
	quic "github.com/metacubex/quic-go"
	"github.com/seanbao/netpilot/internal/appservice"
)

// The production Initial timeout (700 ms) is longer than a failure receipt's
// lifetime (500 ms). Consume while the verified HTTP/3 exchange runs,
// just like the app worker, not after the final response.
func learnQUICInitialFallback(t *testing.T, learner *appservice.RuntimeEnhancementTargetLearner, client *http.Client, expected int) []string {
	t.Helper()
	if expected != 2 && expected != 3 {
		t.Fatal("invalid serial attempt count")
	}
	paths := make([]string, expected)
	done := make(chan struct{})
	var result error
	go func() {
		defer close(done)
		result = readVerifiedQUICFallback(client)
	}()
	defer func() { <-done }()
	tick := time.NewTicker(4 * time.Millisecond)
	defer tick.Stop()
	timeout := time.NewTimer(client.Timeout + 400*time.Millisecond)
	defer timeout.Stop()
	complete := done
	n := 0
	for n < len(paths) || complete != nil {
		select {
		case <-complete:
			complete = nil
			if result != nil {
				t.Fatal("HTTP/3 failed", result, paths)
			}
		case <-timeout.C:
			t.Fatal("incomplete production fallback", paths)
		case <-tick.C:
			rows := DrainScopedEnhancementUDPObservations(64)
			if len(rows) == 0 {
				continue
			}
			for _, r := range rows {
				o := r.(*ScopedEnhancementUDPOutcome)
				f := o.Facts()
				if o.Lease().Binding().Scope.Kind != "rule" || len(f.AdapterChain) == 0 || n >= len(paths) {
					t.Fatal("unexpected MATCH route", f.Kind, n)
				}
				paths[n] = f.AdapterChain[0]
				if n < len(paths)-1 {
					if x, ok := o.TargetQUICInitialTimeout(); !ok || x.QUICInitialAttemptCount != uint32(n+1) ||
						x.ReceivedBytes != 0 || x.SentBytes == 0 {
						t.Fatal("expected silent initial", n+1, f.Kind)
					}
				} else if x, ok := o.TargetDatagramExchange(); !ok || !x.QUICInitialFallbackUsed ||
					x.QUICInitialAttemptCount != uint32(n+1) {
					t.Fatal("missing final response", f.Kind)
				}
				n++
			}
			if v, err := learner.Ingest(t.Context(), rows); err != nil || int(v.Accepted) != len(rows) {
				t.Fatal("live ingress", v, err)
			}
		}
	}
	return paths
}

// Both records are served by the fixture. Only one is usable on each route.
// The client retains one fake address throughout the handshake.
type scopedQUICResolver struct {
	resolver.Resolver
	ip netip.Addr
}

func (r *scopedQUICResolver) Invalid() bool { return true }
func (r *scopedQUICResolver) LookupIPv4(ctx context.Context, name string) ([]netip.Addr, error) {
	if name != "scope.example" {
		return nil, resolver.ErrIPNotFound
	}
	return []netip.Addr{r.ip}, ctx.Err()
}
func (r *scopedQUICResolver) LookupIP(ctx context.Context, name string) ([]netip.Addr, error) {
	return r.LookupIPv4(ctx, name)
}
func (r *scopedQUICResolver) LookupIPv6(context.Context, string) ([]netip.Addr, error) {
	return nil, resolver.ErrIPNotFound
}
func splitQUICMapping(t *testing.T) netip.AddrPort {
	t.Helper()
	direct := netip.MustParseAddr("8.8.8.8")
	main := netip.MustParseAddr("8.8.4.4")
	fake := scopedQUICMappedEndpoint(t, "scope.example", direct)
	resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
	old, oldDirect := resolver.DefaultResolver, resolver.DirectHostResolver
	t.Cleanup(func() { resolver.DefaultResolver, resolver.DirectHostResolver = old, oldDirect })
	resolver.DefaultResolver, resolver.DirectHostResolver = &scopedQUICResolver{ip: main}, &scopedQUICResolver{ip: direct}
	return fake
}

func TestScopedMatchDirectQUICInitialUsesBackupSibling(t *testing.T) {
	testDirectQUICFallback(t, false)
}
func TestScopedMatchQUICSplitDNSDirectToProxy(t *testing.T) {
	testDirectQUICFallback(t, true)
}
func TestScopedMatchQUICSplitDNSProxyToDirect(t *testing.T) {
	inScopedDirectNamespace(t, func(t *testing.T) { testMatchQUICFallback(t, 5, false, true) })
}
func testDirectQUICFallback(t *testing.T, split bool) {
	inScopedDirectNamespace(t, func(t *testing.T) {
		// Bind a silent DIRECT receiver inside the private namespace. Only
		// the non-default proxy can reach the real HTTP/3 origin.
		peer := netip.MustParseAddrPort("8.8.8.8:443")
		sink, err := net.ListenPacket("udp4", peer.String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = sink.Close() })
		origin, clientTLS := scopedQUICFallbackOrigin(t, quic.Version1, false)
		// Use the same default ClientHello as the mobile client.
		clientTLS.CurvePreferences = nil
		first, second := newScopedUDPRelayFixture(t), newScopedUDPRelayFixture(t)
		first.discard.Store(true)
		proxyPeer := peer
		if split {
			proxyPeer = netip.MustParseAddrPort("8.8.4.4:443")
		}
		scopedQUICFallbackAllow(first, proxyPeer, origin)
		scopedQUICFallbackAllow(second, proxyPeer, origin)
		profile := fmt.Sprintf(`mode: rule
proxies:
  - {name: proxy-1, type: socks5, server: 127.0.0.1, port: %d, udp: true}
  - {name: proxy-2, type: socks5, server: 127.0.0.1, port: %d, udp: true}
proxy-groups:
  - {name: Inner, type: select, proxies: [proxy-1]}
  - {name: Review, type: select, proxies: [proxy-1, proxy-2]}
rules:
  - MATCH,DIRECT
`, first.tcp.Addr().(*net.TCPAddr).Port, second.tcp.Addr().(*net.TCPAddr).Port)
		f := newEnhancementGrantNativeFixtureWithYAMLStrategy(t, profile, "RUNTIME_STRATEGY_BALANCED", map[string]string{"Inner": "proxy-1", "Review": "proxy-1"})
		planning := scopedEnhancementDNSPlanning(t, f)
		scopedMigrationIngress(t)
		issueShortBackupPermission(t, f, false)
		_, learner := scopedMigrationRefresh(t, f, planning, nil)
		host, target := "scope.example", peer
		if split {
			host, target = "", splitQUICMapping(t)
		}
		newClient := func() *http.Client {
			front := scopedUDPActualIngress(t, host, target)
			return scopedQUICFallbackClient(t, front.LocalAddr(), clientTLS, quic.Version1)
		}
		if got := learnQUICInitialFallback(t, learner, newClient(), 3); !slices.Equal(got, []string{"DIRECT", "proxy-1", "proxy-2"}) {
			t.Fatal("missing ordered fallback", got)
		}
		scopedQUICFallbackGet(t, newClient())
		warm := scopedQUICFallbackOutcomes(t, 1)[0].(*ScopedEnhancementUDPOutcome)
		reply, ok := warm.TargetDatagramExchange()
		if !ok || reply.PeerIP != proxyPeer.Addr().String() || warm.Facts().AdapterChain[0] != "proxy-2" || reply.QUICInitialAttemptCount != 1 || f.outer.Now() != "proxy-1" {
			t.Fatal("warm QUIC selection failed or changed group default", reply, f.outer.Now())
		}
	})
}

func TestScopedMatchFiveProxyGroupQUICInitialFallsBackToDirect(t *testing.T) {
	inScopedDirectNamespace(t, func(t *testing.T) { testMatchQUICFallback(t, 5, false, false) })
}

func TestScopedMatchAndSelectorGrantQUICFallback(t *testing.T) {
	inScopedDirectNamespace(t, func(t *testing.T) { testMatchQUICFallback(t, 5, true, false) })
}

func TestScopedMatchLargeGroupQUICInitialFallsBackToDirect(t *testing.T) {
	inScopedDirectNamespace(t, func(t *testing.T) { testMatchQUICFallback(t, 64, false, false) })
}

func testMatchQUICFallback(t *testing.T, size int, withGroup, split bool) {
	// The namespace binds this globally routable address on loopback.
	peer := netip.MustParseAddrPort("8.8.8.8:443")
	origin, clientTLS := scopedQUICFallbackOriginAt(t, quic.Version1, false, peer.String())
	clientTLS.CurvePreferences = nil
	proxyPeer := peer
	if split {
		proxyPeer = netip.MustParseAddrPort("8.8.4.4:443")
	}
	endpoints := make([]netip.AddrPort, size)
	var relays []*scopedUDPRelayFixture
	for i := range endpoints {
		relay := newScopedUDPRelayFixture(t)
		relay.discard.Store(true)
		scopedQUICFallbackAllow(relay, proxyPeer, origin)
		endpoints[i] = netip.MustParseAddrPort(relay.tcp.Addr().String())
		relays = append(relays, relay)
	}
	f := proxyMatchFixture(t, endpoints, "proxy-1")
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	if withGroup {
		issueProxyGroupGrant(t, f)
	}
	_, learner := installProxyMatchGrant(t, f, planning, false)
	host, target := "scope.example", peer
	if split {
		host, target = "", splitQUICMapping(t)
	}
	front := scopedUDPActualIngress(t, host, target)
	started := time.Now()
	attempts := learnQUICInitialFallback(t, learner, scopedQUICFallbackClient(t, front.LocalAddr(), clientTLS, quic.Version1), 2)
	if !slices.Equal(attempts, []string{"proxy-1", "DIRECT"}) {
		t.Fatal("must try the opposite, unmeasured direction after one silent relay", attempts)
	}
	t.Logf("cold HTTP/3 attempts=%d response_ms=%d", len(attempts), time.Since(started).Milliseconds())
	for i, relay := range relays {
		name := fmt.Sprintf("proxy-%d", i+1)
		var wantAssociations int64
		if i == 0 {
			wantAssociations = 1
		}
		if relay.associations.Load() != wantAssociations || relay.forwarded.Load() != 0 {
			t.Fatal("unexpected SOCKS traffic", name, relay.associations.Load(), relay.forwarded.Load())
		}
	}
	// A second client source gets a fresh UDP association. The earlier
	// blackholes and the completed DIRECT exchange must be available to Rank.
	another := scopedUDPActualIngress(t, host, target)
	scopedQUICFallbackGet(t, scopedQUICFallbackClient(t, another.LocalAddr(), clientTLS, quic.Version1))
	warm := scopedQUICFallbackOutcomes(t, 1)
	outcome := warm[0].(*ScopedEnhancementUDPOutcome)
	reply, ok := outcome.TargetDatagramExchange()
	if !ok || reply.PeerIP != peer.Addr().String() || reply.QUICInitialAttemptCount != 1 || reply.QUICInitialFallbackUsed || outcome.Facts().AdapterChain[0] != "DIRECT" ||
		outcome.Lease().Binding().Scope.Kind != "rule" {
		t.Fatal("new UDP association missed the learned DIRECT egress", reply, outcome.Facts().AdapterChain)
	}
}

// Each GET uses a new QUIC association. A server that answers consistently
// before the Initial timeout is still a poor choice if an authorized path
// returns the same response much sooner.
func TestScopedMatchQUICRepeatedSlowHealthyProxy(t *testing.T) {
	checkRepeatedQUICProxy(t, false, false, 235*time.Millisecond)
}
func TestScopedMatchQUICRepeatedSlowMappedProxy(t *testing.T) {
	checkRepeatedQUICProxy(t, true, false, 235*time.Millisecond)
}

func TestScopedMatchQUICRepeatedBusyMapping(t *testing.T) {
	checkRepeatedQUICProxy(t, true, true, 235*time.Millisecond)
}

func TestScopedMatchQUICStableModerateDelay(t *testing.T) {
	// A repeatable wait below the old 200 ms cutoff can still justify one
	// bounded comparison. Only independent QUIC replies can confirm a lead.
	checkRepeatedQUICProxy(t, true, false, 180*time.Millisecond)
}

func checkRepeatedQUICProxy(t *testing.T, mapped, busy bool, delay time.Duration) {
	inScopedDirectNamespace(t, func(t *testing.T) {
		// The HTTP/3 response and the observer have different deadlines.
		// Keep both visible on a failure without extending either deadline
		// or adding work while the packet is in flight.
		t.Cleanup(func() {
			if t.Failed() {
				stats := make(map[string]int64)
				observedRoutes.addTo(stats)
				t.Logf("isolated UDP decisions applied=%d declined=%d plan_expired=%d apply_expired=%d replies=%d dropped=%d",
					stats["scopedApplied"], stats["scopedDeclined"], stats["scopedPlanExpired"], stats["scopedApplyExpired"], stats["udpReplies"], scopedTCPOutcomeQueue.dropped.Load())
			}
		})
		peer := netip.MustParseAddrPort("8.8.8.8:443")
		origin, clientTLS := scopedQUICFallbackOriginAt(t, quic.Version1, false, peer.String())
		endpoints := make([]netip.AddrPort, 5)
		for i := range endpoints {
			r := newScopedUDPRelayFixture(t)
			r.firstReplyDelay.Store(int64(delay))
			scopedQUICFallbackAllow(r, peer, origin)
			endpoints[i] = netip.MustParseAddrPort(r.tcp.Addr().String())
		}
		f := proxyMatchFixture(t, endpoints, "proxy-1")
		planning := scopedEnhancementDNSPlanning(t, f)
		scopedMigrationIngress(t)
		_, learner := installProxyMatchGrant(t, f, planning, false)
		target, host := peer, "scope.example"
		if mapped {
			target, host = scopedQUICMappedEndpoint(t, host, peer.Addr()), ""
		}
		// Exercise both the first lookup after the previous socket closes
		// and the shared-pin path used by concurrent applications.
		if busy {
			stop, done := make(chan struct{}), make(chan struct{})
			defer func() { close(stop); <-done }()
			go func() {
				defer close(done)
				for {
					select {
					case <-stop:
						return
					default:
					}
					for range 24 {
						resolver.FindHostMappingByIP(target.Addr())
						resolver.FindHostByIP(target.Addr())
					}
					time.Sleep(30 * time.Microsecond)
				}
			}()
		}
		var leaves []string
		for i := 0; i < 10; i++ {
			in := scopedUDPActualIngress(t, host, target)
			scopedQUICFallbackGet(t, scopedQUICFallbackClient(t, in.LocalAddr(), clientTLS, quic.Version1))
			rows := scopedQUICFallbackOutcomes(t, 1)
			o := rows[0].(*ScopedEnhancementUDPOutcome)
			x, ok := o.TargetDatagramExchange()
			facts := o.Facts()
			if !ok || facts.DestinationIsFakeIP != mapped || x.PeerIP != peer.Addr().String() || x.QUICInitialFallbackUsed || x.QUICInitialAttemptCount != 1 || len(facts.AdapterChain) == 0 {
				t.Fatalf("invalid one-path reply: %t %+v", ok, x)
			}
			leaf := facts.AdapterChain[0]
			leaves = append(leaves, leaf)
			t.Logf("visit %d, %s, first reply %d ms, QUIC=%s, tx=%d rx=%d", i+1, leaf, x.FirstReplyElapsedMS, x.QUICInitialState, x.SentBytes, x.ReceivedBytes)
			if got, err := learner.Ingest(t.Context(), rows); err != nil || got.Accepted != 1 {
				t.Fatal(got, err)
			}
			if busy && i < 5 {
				// Stop this application's ingress before retiring its association.
				// Closing can publish terminal accounting but no extra opening.
				if err := in.SetReadDeadline(time.Now()); err != nil {
					t.Fatal(err)
				}
				time.Sleep(12 * time.Millisecond)
				tunnel.CloseRouteScopedUDPAssociations()
				time.Sleep(12 * time.Millisecond)
				for _, end := range DrainScopedEnhancementUDPObservations(64) {
					if _, ok := end.(*ScopedEnhancementUDPOutcome).TargetDatagramExchange(); ok {
						t.Fatal("duplicate opening")
					}
				}
			}
			time.Sleep(4 * time.Millisecond)
		}
		if leaves[0] != "proxy-1" || leaves[1] != "proxy-1" || leaves[2] != "proxy-1" || f.outer.Now() != "proxy-1" {
			t.Fatal("lost the baseline or changed the group", leaves)
		}
		if busy {
			for _, leaf := range leaves[3:] {
				if leaf != "DIRECT" {
					t.Fatal("a busy mapping stranded an unused visit", leaves)
				}
			}
		}
		for _, leaf := range leaves[len(leaves)-3:] {
			if leaf != "DIRECT" {
				t.Fatal("recurring slow QUIC never learned the faster authorized path", leaves)
			}
		}
	})
}

// The same origin listens on a delayed direct socket and the two relays'
// upstream socket. Only the first inbound packet per direct peer waits.
type delayedQUICRead struct {
	net.PacketConn
	seen  map[string]bool
	delay time.Duration
}

func (d *delayedQUICRead) ReadFrom(b []byte) (int, net.Addr, error) {
	n, from, err := d.PacketConn.ReadFrom(b)
	if err == nil && !d.seen[from.String()] {
		d.seen[from.String()] = true
		time.Sleep(d.delay)
	}
	return n, from, err
}

func TestScopedMatchQUICRepeatedSlowDirect(t *testing.T) {
	inScopedDirectNamespace(t, func(t *testing.T) {
		peer := netip.MustParseAddrPort("8.8.8.8:443")
		direct, err := net.ListenPacket("udp4", peer.String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = direct.Close() })
		origin, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		clientTLS := serveScopedQUICOrigin(t, quic.Version2, false, &delayedQUICRead{direct, make(map[string]bool), 235 * time.Millisecond}, origin)
		first, second := newScopedUDPRelayFixture(t), newScopedUDPRelayFixture(t)
		first.firstReplyDelay.Store(int64(350 * time.Millisecond))
		scopedQUICFallbackAllow(first, peer, origin)
		scopedQUICFallbackAllow(second, peer, origin)
		profile := fmt.Sprintf(`mode: rule
proxies:
  - {name: proxy-1, type: socks5, server: 127.0.0.1, port: %d, udp: true}
  - {name: proxy-2, type: socks5, server: 127.0.0.1, port: %d, udp: true}
proxy-groups:
  - {name: Inner, type: select, proxies: [proxy-1]}
  - {name: Review, type: select, proxies: [proxy-1, proxy-2]}
rules:
  - MATCH,DIRECT
`, first.tcp.Addr().(*net.TCPAddr).Port, second.tcp.Addr().(*net.TCPAddr).Port)
		f := newEnhancementGrantNativeFixtureWithYAMLStrategy(t, profile, "RUNTIME_STRATEGY_BALANCED", map[string]string{"Inner": "proxy-1", "Review": "proxy-1"})
		planning := scopedEnhancementDNSPlanning(t, f)
		scopedMigrationIngress(t)
		issueShortBackupPermission(t, f, false)
		_, learner := scopedMigrationRefresh(t, f, planning, nil)
		var leaves []string
		for i := 0; i < 11; i++ {
			in := scopedUDPActualIngress(t, "scope.example", peer)
			scopedQUICFallbackGet(t, scopedQUICFallbackClient(t, in.LocalAddr(), clientTLS, quic.Version2))
			rows := scopedQUICFallbackOutcomes(t, 1)
			o := rows[0].(*ScopedEnhancementUDPOutcome)
			x, ok := o.TargetDatagramExchange()
			facts := o.Facts()
			if !ok || x.QUICInitialFallbackUsed || x.QUICInitialAttemptCount != 1 || len(facts.AdapterChain) == 0 {
				t.Fatalf("invalid one-path reply: %t %+v", ok, x)
			}
			leaf := facts.AdapterChain[0]
			leaves = append(leaves, leaf)
			t.Logf("visit %d, %s, first reply %d ms", i+1, leaf, x.FirstReplyElapsedMS)
			if got, err := learner.Ingest(t.Context(), rows); err != nil || got.Accepted != 1 {
				t.Fatal(got, err)
			}
			time.Sleep(4 * time.Millisecond)
		}
		if leaves[0] != "DIRECT" || leaves[1] != "DIRECT" || leaves[2] != "DIRECT" || f.outer.Now() != "proxy-1" {
			t.Fatal("changed default", leaves)
		}
		for _, leaf := range leaves[len(leaves)-3:] {
			if leaf != "proxy-2" {
				t.Fatal("did not converge on the faster authorized sibling", leaves)
			}
		}
	})
}

// An authenticated name can alternate wire peers on every new connection.
// One slower but healthy DIRECT reply must not become a standing preference.
func TestScopedMatchQUICMappedRotationDoesNotPromoteTrial(t *testing.T) {
	scopedMappedRotation(t, false)
}

// Three independent comparisons arrive in groups of two and one. The
// first eight visits leave neither address with three samples per path.
// The ninth association has a real choice between two corroborated exits.
func TestScopedMatchQUICMappedRotationConfirmsBalancedReplies(t *testing.T) {
	scopedMappedRotation(t, true)
}

func scopedMappedRotation(t *testing.T, paired bool) {
	t.Helper()
	inScopedDirectNamespace(t, func(t *testing.T) {
		if ifs, err := net.Interfaces(); err != nil || len(ifs) != 1 || ifs[0].Name != "lo" {
			t.Fatal("isolated loopback required", err)
		}
		peers := []netip.AddrPort{netip.MustParseAddrPort("8.8.8.8:443"), netip.MustParseAddrPort("8.8.4.4:443")}
		if out, err := exec.CommandContext(t.Context(), "ip", "addr", "add", "8.8.4.4/32", "dev", "lo").CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
		listen := func(address string) net.PacketConn {
			t.Helper()
			pc, err := net.ListenPacket("udp4", address)
			if err != nil {
				t.Fatal(err)
			}
			return pc
		}
		origin := listen("127.0.0.1:0")
		sockets := []net.PacketConn{origin}
		relay := newScopedUDPRelayFixture(t)
		relay.firstReplyDelay.Store(int64(465 * time.Millisecond))
		directDelay := 595 * time.Millisecond
		order := []int{0, 1, 0, 1, 0, 1, 0}
		if paired {
			directDelay = 45 * time.Millisecond
			order = []int{0, 0, 0, 0, 1, 1, 0, 0, 1, 0, 1, 0}
		}
		for _, peer := range peers {
			sockets = append(sockets, &delayedQUICRead{listen(peer.String()), make(map[string]bool), directDelay})
			scopedQUICFallbackAllow(relay, peer, origin)
		}
		clientTLS := serveScopedQUICOrigin(t, quic.Version1, false, sockets...)
		f := proxyMatchFixture(t, []netip.AddrPort{netip.MustParseAddrPort(relay.tcp.Addr().String())}, "proxy-1")
		planning := scopedEnhancementDNSPlanning(t, f)
		scopedMigrationIngress(t)
		_, learner := installProxyMatchGrant(t, f, planning, false)
		const host = "scope.example"
		target := scopedQUICMappedEndpoint(t, host, peers[0].Addr())
		for i, address := range order {
			peer := peers[address].Addr()
			if err := resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{peer}}); err != nil {
				t.Fatal(err)
			}
			in := scopedUDPActualIngress(t, "", target)
			scopedQUICFallbackGet(t, scopedQUICFallbackClient(t, in.LocalAddr(), clientTLS, quic.Version1))
			rows := scopedQUICFallbackOutcomes(t, 1)
			o := rows[0].(*ScopedEnhancementUDPOutcome)
			x, ok := o.TargetDatagramExchange()
			facts := o.Facts()
			want := "proxy-1"
			if i == 3 || paired && (i == 4 || i >= 7) {
				want = "DIRECT"
			}
			t.Logf("visit %d peer %d route %v reply %d ms", i+1, address, facts.AdapterChain, x.FirstReplyElapsedMS)
			if !ok || !facts.DestinationIsFakeIP || x.PeerIP != peer.String() || x.QUICInitialFallbackUsed || x.QUICInitialAttemptCount != 1 ||
				len(facts.AdapterChain) == 0 || facts.AdapterChain[0] != want || f.outer.Now() != "proxy-1" {
				t.Fatalf("visit %d: want %s at %s, got %v %+v", i+1, want, peer, facts.AdapterChain, x)
			}
			if result, err := learner.Ingest(t.Context(), rows); err != nil || result.Accepted != 1 {
				t.Fatal(result, err)
			}
			time.Sleep(10 * time.Millisecond)
		}
		stats := map[string]int64{}
		tunnel.AppendSelectionReviewCounts(stats)
		appservice.AppendLearningCounts(stats)
		if paired {
			if stats["udpQUICTrial"] != 3 || stats["learningQUICCompared"] != 4 || stats["learningQUICPaired"] < 2 {
				t.Fatal("missing independent same-address comparison or extra paid visit", stats)
			}
			return
		}
		if stats["udpQUICTrial"] != 1 || stats["learningQUICRotatingClaimed"] != 1 || stats["learningQUICCompared"] != 0 || stats["learningQUICPeerChanges"] != 6 {
			t.Fatal("unexpected trial or comparison across peers", stats)
		}
	})
}

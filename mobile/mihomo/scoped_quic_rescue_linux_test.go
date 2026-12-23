//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"fmt"
	"io"
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/transport/socks5"
	"github.com/metacubex/mihomo/tunnel"
	quic "github.com/metacubex/quic-go"
	"github.com/seanbao/netpilot/internal/appservice"
)

// Test the actual fallback order. Three previously unseen names share
// one silent primary, a silent selected relay and a reachable sibling.
// The first two responses can describe the sibling's setup cost, not the
// third destination's reachability. The third DIRECT attempt must remain.
func TestScopedQUICRescueLearnsRelaySetup(t *testing.T) {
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
		scopedQUICFallbackAllow(first, proxyPeer, origin)
		scopedQUICFallbackAllow(second, proxyPeer, origin)
		f, learner := rescueBackupGrant(t, first, second)
		for i, host := range []string{"first.example", "second.example", "third.example"} {
			front := scopedUDPActualIngress(t, host, peer)
			client := scopedQUICFallbackClient(t, front.LocalAddr(), clientTLS, quic.Version1)
			want := []string{"DIRECT", "proxy-1", "proxy-2"}
			if i == 2 {
				want = []string{"DIRECT", "proxy-2"}
			}
			start := time.Now()
			got := learnQUICInitialFallback(t, learner, client, len(want))
			t.Logf("opening=%d paths=%v elapsed=%d ms", i+1, got, time.Since(start).Milliseconds())
			if !slices.Equal(got, want) || f.outer.Now() != "proxy-1" {
				t.Fatal("lost relay setup ordering or changed selector", got)
			}
		}
	})
}

func TestScopedQUICRescueWhenConfirmedWinnerStalls(t *testing.T) {
	inScopedDirectNamespace(t, func(t *testing.T) {
		peer := netip.MustParseAddrPort("8.8.8.8:443")
		direct, err := net.ListenPacket("udp4", peer.String())
		if err != nil {
			t.Fatal(err)
		}
		origin, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		content := strings.Repeat(scopedQUICFallbackBody, 140)
		cfg := serveScopedQUICOriginContent(t, quic.Version1, false, content, &delayedQUICRead{direct, make(map[string]bool), 180 * time.Millisecond}, origin)
		relay := newScopedUDPRelayFixture(t)
		scopedQUICFallbackAllow(relay, peer, origin)
		profile := fmt.Sprintf(`mode: rule
proxies:
  - {name: proxy-1, type: socks5, server: 127.0.0.1, port: %d, udp: true}
proxy-groups:
  - {name: Inner, type: select, proxies: [proxy-1]}
  - {name: Review, type: select, proxies: [proxy-1]}
rules:
  - MATCH,DIRECT
`, relay.tcp.Addr().(*net.TCPAddr).Port)
		f := newEnhancementGrantNativeFixtureWithYAMLStrategy(t, profile, "RUNTIME_STRATEGY_BALANCED", map[string]string{"Inner": "proxy-1", "Review": "proxy-1"})
		planning := scopedEnhancementDNSPlanning(t, f)
		scopedMigrationIngress(t)
		issueShortBackupPermission(t, f, false)
		_, learner := scopedMigrationRefresh(t, f, planning, nil)
		measure := func() {
			front := scopedUDPActualIngress(t, "scope.example", peer)
			cl := scopedQUICFallbackClient(t, front.LocalAddr(), cfg, quic.Version1)
			resp, err := cl.Get("https://scope.example/actual")
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil || string(body) != content || resp.StatusCode != 200 || resp.ProtoMajor != 3 || resp.TLS == nil || len(resp.TLS.VerifiedChains) == 0 {
				t.Fatal("unexpected origin response", err)
			}
		}
		for i := range 8 {
			measure()
			rows := scopedQUICFallbackOutcomes(t, 1)
			o := rows[0].(*ScopedEnhancementUDPOutcome)
			x, ok := o.TargetDatagramExchange()
			if !ok || x.QUICInitialAttemptCount != 1 || x.QUICInitialFallbackUsed {
				t.Fatal("unexpected warmup", x)
			}
			leaf := o.Facts().AdapterChain[0]
			delay, stall, delivered := o.QUICProgress()()
			t.Logf("visit=%d path=%s followup=%d stall=%d delivered=%t", i+1, leaf, delay, stall, delivered)
			if i >= 5 && leaf != "proxy-1" {
				t.Fatal("not yet on measured path", i)
			}
			if got, e := learner.Ingest(t.Context(), rows); e != nil || got.Accepted != 1 {
				t.Fatal("missing receipt", got, e)
			}
			time.Sleep(time.Millisecond * 5)
		}
		before, after := map[string]int64{}, map[string]int64{}
		tunnel.AppendSelectionReviewCounts(before)
		relay.discard.Store(true)
		start := time.Now()
		measure()
		elapsed := time.Since(start)
		tunnel.AppendSelectionReviewCounts(after)
		t.Logf("stalled winner elapsed_ms=%d timer_us=%d early=%d", elapsed.Milliseconds(), after["udpRescueWaitMicros"]-before["udpRescueWaitMicros"], after["udpRescueEarly"]-before["udpRescueEarly"])
		if after["udpRescueEarly"] != before["udpRescueEarly"]+1 || after["udpRescueTimers"] != before["udpRescueTimers"]+1 {
			t.Fatal("missing bounded early retry")
		}
		rows := scopedQUICFallbackOutcomes(t, 1)
		x, ok := rows[0].(*ScopedEnhancementUDPOutcome).TargetDatagramExchange()
		if !ok || x.QUICInitialAttemptCount != 2 || !x.QUICInitialFallbackUsed || rows[0].Facts().AdapterChain[0] != "DIRECT" {
			t.Fatal("expected successful rescue without a timeout debit", x)
		}
	})
}

func rescueBackupGrant(t *testing.T, first, second *scopedUDPRelayFixture) (enhancementGrantNativeFixture, *appservice.RuntimeEnhancementTargetLearner) {
	t.Helper()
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
	return f, learner
}

// A failed SOCKS association has a 500 ms observation lifetime. It must
// reach the original learner while the next approved relay is still in
// setup. The same physical HTTP/3 request must finish on the third actor.
func TestScopedQUICRescuePublishesSetupFailureBeforeNextDial(t *testing.T) {
	for _, kind := range []string{"network_unreachable", "dial_timeout"} {
		t.Run(kind, func(t *testing.T) {
			inScopedDirectNamespace(t, func(t *testing.T) { checkQUICSetupFailurePublication(t, kind) })
		})
	}
}
func checkQUICSetupFailurePublication(t *testing.T, kind string) {
	t.Helper()
	peer := netip.MustParseAddrPort("8.8.8.8:443")
	sink, err := net.ListenPacket("udp4", peer.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	origin, cfg := scopedQUICFallbackOrigin(t, quic.Version1, false)
	cfg.CurvePreferences = nil
	first := newScopedUDPRelayFixtureWithSetup(t, func(c net.Conn) {
		if kind == "dial_timeout" {
			_, _ = io.Copy(io.Discard, c)
			return
		}
		_, _ = c.Write([]byte{5, byte(socks5.ErrNetworkUnreachable), 0, 1, 0, 0, 0, 0, 0, 0})
	})
	second := newScopedUDPRelayFixture(t)
	second.setupDelay.Store(int64(850 * time.Millisecond))
	scopedQUICFallbackAllow(second, peer, origin)
	f, learner := rescueBackupGrant(t, first, second)
	front := scopedUDPActualIngress(t, "scope.example", peer)
	client := scopedQUICFallbackClient(t, front.LocalAddr(), cfg, quic.Version1)
	start := time.Now()
	client.Timeout = 6 * time.Second
	done := make(chan error, 1)
	go func() { done <- readVerifiedQUICFallback(client) }()
	tick := time.NewTicker(4 * time.Millisecond)
	defer tick.Stop()
	var timeout, setup, replies int
	var setupAt time.Duration
	for {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			done = nil
		case <-tick.C:
		}
		rows := DrainScopedEnhancementUDPObservations(64)
		for _, row := range rows {
			o := row.(*ScopedEnhancementUDPOutcome)
			switch x := o.Facts(); x.Kind {
			case "quic_initial_timeout":
				timeout++
				if len(x.AdapterChain) == 0 || x.AdapterChain[0] != "DIRECT" {
					t.Fatal("wrong silent path")
				}
			case "adapter_error":
				setup++
				setupAt = time.Since(start)
				if x.ErrorKind != kind || !o.TargetDatagramSetupFailed() || o.native.Association() != nil || !o.TargetObservationPending() ||
					o.TerminalObservationRetryUntilUnixMS() != x.ObservedAtUnixMS+500 || second.associations.Load() != 0 {
					t.Fatal("late, stale or misattributed setup failure")
				}
			case "datagram_bidirectional":
				replies++
				r, ok := o.TargetDatagramExchange()
				if !ok || r.QUICInitialAttemptCount != 3 || !r.QUICInitialFallbackUsed || len(x.AdapterChain) == 0 || x.AdapterChain[0] != "proxy-2" {
					t.Fatal("missing final reply")
				}
			default:
				t.Fatal("unexpected observation", x.Kind)
			}
		}
		if len(rows) > 0 {
			if got, err := learner.IngestPending(t.Context(), rows); err != nil || int(got.Accepted) != len(rows) {
				t.Fatal("actual learning commit", got, err)
			}
			for _, row := range rows {
				if row.(*ScopedEnhancementUDPOutcome).TargetObservationPending() {
					t.Fatal("unconfirmed failure")
				}
			}
		}
		if done == nil && replies > 0 || time.Since(start) > 7*time.Second {
			break
		}
	}
	t.Logf("elapsed_ms=%d setup_failure_ms=%d timeouts=%d setup_failures=%d replies=%d", time.Since(start).Milliseconds(), setupAt.Milliseconds(), timeout, setup, replies)
	if done != nil || timeout != 1 || setup != 1 || replies != 1 || f.outer.Now() != "proxy-1" || second.associations.Load() != 1 {
		t.Fatal("missing observation or extra association")
	}
}

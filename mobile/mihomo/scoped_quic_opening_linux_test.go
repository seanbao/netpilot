//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"fmt"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	quic "github.com/metacubex/quic-go"
	"github.com/seanbao/netpilot/internal/appservice"
)

// Three independent application associations each receive a prompt first
// packet, followed only by more long-header traffic. Feed the learner before
// this becomes apparent, as the production worker does. The first three
// streams must stay on their own sockets. Only a fourth, fresh HTTP/3
// request may use the other authorized direction.
func TestScopedQUICOpeningWaitOnNaturalConnection(t *testing.T) {
	for _, direct := range []bool{true, false} {
		t.Run(fmt.Sprintf("direct=%v", direct), func(t *testing.T) {
			inScopedDirectNamespace(t, func(t *testing.T) {
				checkQUICOpeningWait(t, direct)
			})
		})
	}
}

func checkQUICOpeningWait(t *testing.T, direct bool) {
	t.Helper()
	peer := netip.MustParseAddrPort("8.8.8.8:443")
	slow, fast := peer.String(), "127.0.0.1:0"
	if !direct {
		slow, fast = fast, slow
	}
	bad, err := net.ListenPacket("udp4", slow)
	if err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		var buf [4096]byte
		for {
			_, src, err := bad.ReadFrom(buf[:])
			if err != nil {
				return
			}
			requests.Add(1)
			// Controlled packet shapes only. The separate fast origin
			// serves verified HTTP/3 with a real TLS identity.
			if _, err = bad.WriteTo(append([]byte{0xc0}, make([]byte, 127)...), src); err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() { _ = bad.Close(); <-done })
	good, tls := scopedQUICFallbackOriginAt(t, quic.Version2, false, fast)
	fromProxy := good
	if !direct {
		fromProxy = bad
	}
	first, second := newScopedUDPRelayFixture(t), newScopedUDPRelayFixture(t)
	scopedQUICFallbackAllow(first, peer, fromProxy)
	scopedQUICFallbackAllow(second, peer, fromProxy)
	endpoints := []netip.AddrPort{netip.MustParseAddrPort(first.tcp.Addr().String()), netip.MustParseAddrPort(second.tcp.Addr().String())}
	var f enhancementGrantNativeFixture
	if direct {
		profile := fmt.Sprintf(`mode: rule
proxies:
  - {name: proxy-1, type: socks5, server: 127.0.0.1, port: %d, udp: true}
  - {name: proxy-2, type: socks5, server: 127.0.0.1, port: %d, udp: true}
proxy-groups:
  - {name: Inner, type: select, proxies: [proxy-1]}
  - {name: Review, type: select, proxies: [proxy-1, proxy-2]}
rules:
  - MATCH,DIRECT
`, endpoints[0].Port(), endpoints[1].Port())
		f = newEnhancementGrantNativeFixtureWithYAMLStrategy(t, profile, "RUNTIME_STRATEGY_BALANCED", map[string]string{"Inner": "proxy-1", "Review": "proxy-1"})
	} else {
		f = proxyMatchFixture(t, endpoints, "proxy-1")
	}
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	var learner *appservice.RuntimeEnhancementTargetLearner
	if direct {
		issueShortBackupPermission(t, f, false)
		_, learner = scopedMigrationRefresh(t, f, planning, nil)
	} else {
		_, learner = installProxyMatchGrant(t, f, planning, false)
	}
	const host = "scope.example"
	for i := 0; i < 3; i++ {
		in := scopedUDPActualIngress(t, host, peer)
		client, err := net.Dial("udp4", in.LocalAddr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = client.Close() })
		send := func(b []byte) {
			t.Helper()
			_ = client.SetDeadline(time.Now().Add(time.Second))
			if _, err := client.Write(b); err != nil {
				t.Fatal(err)
			}
			var r [2048]byte
			if n, err := client.Read(r[:]); err != nil || n != 128 || r[0] != 0xc0 {
				t.Fatalf("attempt %d unexpectedly moved during its lifetime: %d %v", i, n, err)
			}
		}
		send(captureScopedQUICInitial(t, host))
		rows := scopedQUICFallbackOutcomes(t, 1)
		o := rows[0].(*ScopedEnhancementUDPOutcome)
		x, ok := o.TargetDatagramExchange()
		if !ok || x.QUICInitialAttemptCount != 1 || x.QUICInitialFallbackUsed || (o.Facts().AdapterChain[0] == "DIRECT") != direct {
			t.Fatal(i, x)
		}
		if got, err := learner.Ingest(t.Context(), rows); err != nil || got.Accepted != 1 {
			t.Fatal(i, got, err)
		}
		for j := 0; j < 3; j++ {
			if j != 0 {
				time.Sleep(740 * time.Millisecond)
			}
			send(append([]byte{0x40}, make([]byte, 63)...))
		}
		_ = client.Close()
	}
	if requests.Load() != 12 {
		t.Fatal("unexpected original traffic", requests.Load())
	}
	in := scopedUDPActualIngress(t, host, peer)
	scopedQUICFallbackGet(t, scopedQUICFallbackClient(t, in.LocalAddr(), tls, quic.Version2))
	got := scopedQUICFallbackOutcomes(t, 1)[0].(*ScopedEnhancementUDPOutcome)
	x, ok := got.TargetDatagramExchange()
	if !ok || x.QUICInitialAttemptCount != 1 || x.QUICInitialFallbackUsed || requests.Load() != 12 || (got.Facts().AdapterChain[0] == "DIRECT") == direct || f.outer.Now() != "proxy-1" {
		t.Fatal("new request failed to use only the alternate", x, requests.Load(), got.Facts().AdapterChain)
	}
	stats := map[string]int64{}
	observedRoutes.addTo(stats)
	if stats["learningQUICRecoveryClaimed"] != 1 {
		t.Fatal("missing isolated recovery debit", stats["learningQUICRecoveryClaimed"])
	}
}

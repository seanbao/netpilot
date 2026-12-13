//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"fmt"
	"net/netip"
	"testing"

	"github.com/metacubex/mihomo/tunnel"
	quic "github.com/metacubex/quic-go"
	"github.com/seanbao/netpilot/internal/routing"
)

func TestScopedMatchFiveProxyGroupQUICInitialFallsBackToDirect(t *testing.T) {
	inScopedDirectNamespace(t, func(t *testing.T) { testMatchQUICFallback(t, 5) })
}

func TestScopedMatchLargeGroupQUICInitialFallsBackToDirect(t *testing.T) {
	inScopedDirectNamespace(t, func(t *testing.T) { testMatchQUICFallback(t, 64) })
}

func testMatchQUICFallback(t *testing.T, size int) {
	t.Cleanup(tunnel.SetRouteScopedQUICInitialTimeoutForTesting(scopedQUICFallbackWait))
	// The namespace binds this globally routable address on loopback.
	peer := netip.MustParseAddrPort("8.8.8.8:443")
	origin, clientTLS := scopedQUICFallbackOriginAt(t, quic.Version1, false, peer.String())
	endpoints := make([]netip.AddrPort, size)
	var relays []*scopedUDPRelayFixture
	for i := range endpoints {
		relay := newScopedUDPRelayFixture(t)
		relay.discard.Store(true)
		scopedQUICFallbackAllow(relay, peer, origin)
		endpoints[i] = netip.MustParseAddrPort(relay.tcp.Addr().String())
		relays = append(relays, relay)
	}
	f := proxyMatchFixture(t, endpoints, "proxy-1")
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	_, learner := installProxyMatchGrant(t, f, planning, false)
	front := scopedUDPActualIngress(t, "scope.example", peer)
	scopedQUICFallbackGet(t, scopedQUICFallbackClient(t, front.LocalAddr(), clientTLS, quic.Version1))
	rows := scopedQUICFallbackOutcomes(t, 3)
	timeouts := map[string]uint32{}
	var directReply bool
	for _, row := range rows {
		outcome := row.(*ScopedEnhancementUDPOutcome)
		facts := row.Facts()
		if len(facts.AdapterChain) == 0 {
			t.Fatal("missing actual egress")
		}
		if facts.Kind == routing.TargetFailureQUICInitialTimeout {
			timeout, ok := outcome.TargetQUICInitialTimeout()
			if !ok || timeout.QUICInitialAttemptCount < 1 || timeout.QUICInitialAttemptCount > 2 || timeout.ReceivedBytes != 0 {
				t.Fatal("invalid Initial timeout", timeout)
			}
			timeouts[facts.AdapterChain[0]] = timeout.QUICInitialAttemptCount
		} else if reply, ok := outcome.TargetDatagramExchange(); ok && facts.AdapterChain[0] == "DIRECT" && reply.QUICInitialAttemptCount == 3 && reply.QUICInitialFallbackUsed {
			directReply = true
		}
	}
	if len(timeouts) != 2 || timeouts["proxy-1"] != 1 || !directReply {
		t.Fatal("missing proxy timeouts or third DIRECT reply", timeouts, directReply)
	}
	for i, relay := range relays {
		name := fmt.Sprintf("proxy-%d", i+1)
		var wantAssociations int64
		if ordinal := timeouts[name]; ordinal != 0 {
			wantAssociations = 1
			if i != 0 && ordinal != 2 {
				t.Fatal("unexpected backup ordinal", name, ordinal)
			}
		}
		if relay.associations.Load() != wantAssociations || relay.forwarded.Load() != 0 {
			t.Fatal("unexpected SOCKS traffic", name, relay.associations.Load(), relay.forwarded.Load())
		}
	}
	if result, err := learner.Ingest(t.Context(), rows); err != nil || result.Accepted != 3 {
		t.Fatal("failed to ingest three native UDP outcomes", result, err)
	}
	// A second client source gets a fresh UDP association. The earlier
	// blackholes and the completed DIRECT exchange must be available to Rank.
	another := scopedUDPActualIngress(t, "scope.example", peer)
	scopedQUICFallbackGet(t, scopedQUICFallbackClient(t, another.LocalAddr(), clientTLS, quic.Version1))
	warm := scopedQUICFallbackOutcomes(t, 1)
	outcome := warm[0].(*ScopedEnhancementUDPOutcome)
	reply, ok := outcome.TargetDatagramExchange()
	if !ok || reply.QUICInitialAttemptCount != 1 || reply.QUICInitialFallbackUsed || outcome.Facts().AdapterChain[0] != "DIRECT" {
		t.Fatal("new UDP association missed the learned DIRECT egress", reply, outcome.Facts().AdapterChain)
	}
}

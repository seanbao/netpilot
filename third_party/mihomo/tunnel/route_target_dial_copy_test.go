package tunnel

import (
	"context"
	"net/netip"
	"reflect"
	"syscall"
	"testing"

	C "github.com/metacubex/mihomo/constant"
)

func TestPureCandidateCopiesKeepPinnedAddressAndReturnCompleteWinner(t *testing.T) {
	for _, winnerName := range []string{"PRIMARY", "SECONDARY", "FALLBACK"} {
		t.Run(winnerName, func(t *testing.T) {
			original := routeDialTestMetadata(2_000)
			original.DNSMode, original.DstIP = C.DNSHosts, netip.MustParseAddr("183.2.172.177")
			original.RouteTargetHostSource, original.RouteTargetHostConfidence = "hosts", "corroborated"
			original.RouteTargetDNSValidUntilUnixMS, original.RouteTargetOriginalIP = 123456, original.DstIP.String()
			original.RoutePlanFallbackAdapters = []string{"FALLBACK"}
			wantIdentity := original.RouteTargetIdentity()
			pinned := original.DstIP
			winnerIP := netip.MustParseAddr("203.0.113.19")
			makeProxy := func(name string) C.Proxy {
				return &routeDialTestProxy{name: name, dial: func(_ context.Context, m *C.Metadata) (C.Conn, error) {
					if m.Host != "" || m.DstIP != pinned || m.RouteTargetIdentity() != wantIdentity {
						t.Errorf("candidate %s inherited a loser's destination or lost identity: %+v", name, m)
					}
					if name == winnerName {
						m.DstIP = winnerIP
						return newRouteDialTestConn(name), nil
					}
					m.DstIP = netip.MustParseAddr("10.0.0.9")
					return nil, syscall.ECONNREFUSED
				}}
			}
			primary, secondary, fallback := makeProxy("PRIMARY"), makeProxy("SECONDARY"), makeProxy("FALLBACK")
			t.Cleanup(installRouteDialTestProxies(primary, secondary, fallback))
			pure := original.Pure()
			conn, winning, winner, err := dialTCPRoutePlan(context.Background(), primary, pure, func(C.Proxy, error) {})
			if err != nil {
				t.Fatal(err)
			}
			_ = conn.Close()
			if winner.Name() != winnerName || winning.RoutePlanWinnerAdapter != winnerName || winning.DstIP != winnerIP || winning.RouteTargetIdentity() != wantIdentity {
				t.Fatalf("incomplete or redirected winner: proxy=%s metadata=%+v", winner.Name(), winning)
			}
			copyTCPRouteDialOutcome(original, winning)
			if original.Host != "example.com" || original.DstIP != pinned || original.RoutePlanWinnerAdapter != winnerName ||
				original.RoutePlanApplied != (winnerName != "PRIMARY") || original.RoutePlanHedged != (winnerName != "PRIMARY") {
				t.Fatalf("coordinator copied identity/address or lost result: %+v", original)
			}
			var failed []string
			if winnerName != "PRIMARY" {
				failed = append(failed, "PRIMARY")
			}
			if winnerName == "FALLBACK" {
				failed = append(failed, "SECONDARY")
			}
			if !reflect.DeepEqual(original.RoutePlanFailedAdapters, failed) || !reflect.DeepEqual(winning.RoutePlanFailedAdapters, failed) {
				t.Fatalf("lost failed candidates: original=%v winning=%v want=%v", original.RoutePlanFailedAdapters, winning.RoutePlanFailedAdapters, failed)
			}
		})
	}
}

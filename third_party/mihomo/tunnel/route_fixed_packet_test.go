package tunnel

import (
	"context"
	"errors"
	"testing"

	C "github.com/metacubex/mihomo/constant"
)

func TestFixedPacketRecordsActualExchangeOrCloseWithoutAutomaticScope(t *testing.T) {
	for _, exchange := range []bool{false, true} {
		t.Run(map[bool]string{false: "closed", true: "two_way"}[exchange], func(t *testing.T) {
			f, _ := fixedDialFixture(t, C.UDP, successfulRouteDial("SECONDARY", nil))
			events := routeAttemptTestObserver(t)
			packet := &temporaryTestPacketConn{}
			proxy := &temporaryTestPacketProxy{Proxy: f.primary, listen: func(context.Context, *C.Metadata) (C.PacketConn, error) { return packet, nil }}
			// Bind the current candidate instance before the actual match, not
			// by changing the publication after this flow's source was captured.
			ps := Proxies()
			ps["SECONDARY"] = proxy
			UpdateProxies(ps, nil)
			m := &C.Metadata{NetWork: C.UDP, Type: C.INNER, Host: "catalog-dial.example", DstPort: 443}
			selected, _, err := resolveMetadata(m)
			if err != nil || selected != proxy {
				t.Fatalf("actual packet fixed selection: %v", err)
			}
			pc, recorder, err := listenRoutePacket(context.Background(), proxy, m)
			if err != nil || pc != packet || recorder == nil || len(events) != 2 {
				t.Fatalf("socket creation was lost or claimed reachability: pc=%v recorder=%v events=%d err=%v", pc, recorder, len(events), err)
			}
			observation := newRoutePacketObservation(recorder, m, m)
			if observation == nil {
				t.Fatal("fixed packet lifetime observation lost")
			}
			if exchange {
				// Existing production observer requires an actual successful
				// send and unambiguous response; this is a focused host fixture.
				peer := f.metadata.UDPAddr()
				observation.beforeSend(m, peer)
				observation.afterSend(nil)
				observation.readFrom(peer)
			}
			observation.close()
			if len(events) != 3 {
				t.Fatal("fixed association did not settle exactly once")
			}
			var last RouteAttemptObservation
			for len(events) > 0 {
				last = <-events
			}
			want := "association_closed"
			if exchange {
				want = "bidirectional_datagram"
			}
			if last.Stage != "settled" || last.Disposition != want || last.RouteSelectionKind != "fixed_rule" || last.DialOutcome != "returned_packet_connection" ||
				last.TargetScopeIdentity != "" || last.TargetScopeEpoch != 0 || last.TargetEpoch != 0 || last.TemporaryRecordID != "" || last.PersistentRecordID != "" || last.FailureKind != "" {
				t.Fatalf("fixed packet borrowed automatic/directive authority: %+v", last)
			}
		})
	}
}

func TestFixedPacketRevokedAdmissionDoesNotAllocateOrObserve(t *testing.T) {
	f, gate := fixedDialFixture(t, C.UDP, successfulRouteDial("SECONDARY", nil))
	events := routeAttemptTestObserver(t)
	gate.live.Store(false)
	conn, recorder, err := listenRoutePacket(context.Background(), f.primary, f.metadata)
	if conn != nil || recorder != nil || !errors.Is(err, errRouteCatalogDialRevoked) || len(events) != 0 {
		t.Fatal("revoked fixed packet created a socket or observation", err)
	}
}

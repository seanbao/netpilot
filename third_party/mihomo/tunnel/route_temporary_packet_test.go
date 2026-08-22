package tunnel

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	C "github.com/metacubex/mihomo/constant"
)

type temporaryTestPacketConn struct {
	C.PacketConn
	closed bool
}

func (p *temporaryTestPacketConn) Chains() C.Chain { return C.Chain{"packet-leaf"} }
func (p *temporaryTestPacketConn) Close() error    { p.closed = true; return nil }

type temporaryTestPacketProxy struct {
	C.Proxy
	listen func(context.Context, *C.Metadata) (C.PacketConn, error)
}

func (p *temporaryTestPacketProxy) ListenPacketContext(ctx context.Context, m *C.Metadata) (C.PacketConn, error) {
	return p.listen(ctx, m)
}

func TestTemporaryPacketRecordsAssociationWithoutClaimingResponse(t *testing.T) {
	for _, outcome := range []string{"association", "cancelled", "failed", "missing"} {
		t.Run(outcome, func(t *testing.T) {
			var calls atomic.Int32
			f, _ := temporaryDialFixture(t, successfulRouteDial("ORIGINAL", &calls), successfulRouteDial("SECONDARY", &calls), successfulRouteDial("FALLBACK", &calls))
			m := f.metadata.Pure()
			m.NetWork = C.UDP
			m.RouteOwnerEpoch = "rm1:11111111111111111111111111111111:1"
			m.RouteAttemptID, m.RouteAttemptOwnerEpoch = "stale", "old-owner"
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			packet := &temporaryTestPacketConn{}
			proxy := &temporaryTestPacketProxy{Proxy: f.primary, listen: func(context.Context, *C.Metadata) (C.PacketConn, error) {
				calls.Add(1)
				switch outcome {
				case "cancelled":
					cancel()
				case "failed":
					return packet, errors.New("association failed")
				case "missing":
					return nil, nil
				}
				return packet, nil
			}}
			var events []RouteAttemptObservation
			if err := SetRouteAttemptObserver(func(e RouteAttemptObservation) { events = append(events, e) }); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(ClearRouteAttemptObserver)
			conn, err := listenTemporaryRoutePacket(ctx, proxy, m)
			if calls.Load() != 1 || len(events) != 3 {
				t.Fatal("packet receipt added attempts or lost stages")
			}
			last := events[2]
			if last.RouteSelectionKind != "temporary" || last.Transport != "udp" || last.TargetEpoch != 0 || last.TargetScopeEpoch != 0 || last.Stage != "settled" {
				t.Fatal(last)
			}
			if outcome == "association" {
				if conn != packet || err != nil || packet.closed || last.Disposition != "association_created" || last.DialOutcome != "returned_packet_connection" {
					t.Fatal(last, err)
				}
				if m.RouteAttemptID != last.AttemptID || m.RouteAttemptOwnerEpoch != last.OwnerEpoch {
					t.Fatal("packet stream lost its observed association link")
				}
			} else if conn != nil || err == nil || outcome != "missing" && !packet.closed {
				t.Fatal("invalid packet result retained")
			}
			if outcome != "association" && (m.RouteAttemptID != "" || m.RouteAttemptOwnerEpoch != "") {
				t.Fatal("failed packet association retained a transfer link")
			}
			if last.DialOutcome == "returned_connection" {
				t.Fatal("UDP association claimed TCP result")
			}
		})
	}
}

func TestOrdinaryPacketAssociationDoesNotBorrowAnEarlierAttempt(t *testing.T) {
	observed := routeAttemptTestObserver(t)
	metadata := &C.Metadata{NetWork: C.UDP, RouteAttemptID: "stale", RouteAttemptOwnerEpoch: "old-owner"}
	packet := &temporaryTestPacketConn{}
	proxy := &temporaryTestPacketProxy{Proxy: &routeDialTestProxy{name: "ORDINARY-UDP"},
		listen: func(context.Context, *C.Metadata) (C.PacketConn, error) { return packet, nil }}
	conn, err := listenTemporaryRoutePacket(context.Background(), proxy, metadata)
	if conn != packet || err != nil || packet.closed || metadata.RouteAttemptID == "stale" || metadata.RouteAttemptOwnerEpoch == "old-owner" {
		t.Fatal("ordinary UDP behavior changed or borrowed an observed attempt")
	}
	// Ordinary attempts are now passively observed without granting learning
	// or execution. Their new inert IDs must never borrow the stale attempt.
	if len(observed) != 2 {
		t.Fatal("ordinary association lost its original start/return observation", len(observed))
	}
	for i := 0; i < 2; i++ {
		event := <-observed
		if event.AttemptID == "" || event.AttemptID == "stale" || event.OwnerEpoch == "old-owner" ||
			event.PlanIdentity != "" || event.TargetScopeIdentity != "" || event.TargetScopeEpoch != 0 || event.TargetEpoch != 0 ||
			event.TransferTrialIdentitySHA256 != "" || event.TemporaryExecutionIdentitySHA256 != "" || event.PersistentExecutionIdentitySHA256 != "" {
			t.Fatal("passive ordinary observation borrowed old execution authority", event)
		}
	}
}

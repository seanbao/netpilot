package tunnel

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

type observationTransferGuard struct{ calls atomic.Int32 }

func (*observationTransferGuard) Allows(*C.Metadata) bool { return false }
func (a *observationTransferGuard) CheckChain(*C.Metadata, []string, bool) bool {
	a.calls.Add(1)
	return false
}

type observationTransferDelegate struct {
	C.ProxyAdapter
	calls atomic.Int32
}

func (*observationTransferDelegate) Name() string        { return "guarded-leaf" }
func (*observationTransferDelegate) Type() C.AdapterType { return C.Socks5 }
func (p *observationTransferDelegate) DialContext(context.Context, *C.Metadata) (C.Conn, error) {
	p.calls.Add(1)
	return nil, errors.New("unadmitted TCP allocation boundary entered")
}
func (p *observationTransferDelegate) ListenPacketContext(context.Context, *C.Metadata) (C.PacketConn, error) {
	p.calls.Add(1)
	return nil, errors.New("unadmitted UDP allocation boundary entered")
}

func TestTransferAdapterGuardTCPUDPObserverRejectsAsControlNotTargetFailure(t *testing.T) {
	for _, network := range []C.NetWork{C.TCP, C.UDP} {
		for _, scenario := range []string{"stale_restriction", "cancelled", "deadline"} {
			t.Run(network.String()+"/"+scenario, func(t *testing.T) {
				observed := routeAttemptTestObserver(t)
				gate := &observationTransferGuard{}
				delegate := &observationTransferDelegate{}
				m := &C.Metadata{NetWork: network, Host: "guard.example", DstPort: 443, RouteTransferPathAdmission: gate}
				ctx, cancel := context.WithCancel(context.Background())
				wantContext := error(nil)
				if scenario == "cancelled" {
					cancel()
					wantContext = context.Canceled
				}
				if scenario == "deadline" {
					cancel()
					ctx, cancel = context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
					wantContext = context.DeadlineExceeded
				}
				defer cancel()
				// Actual Proxy wrappers are tested in adapter/mobile. This internal
				// recorder layer consumes the real constant guard's control error;
				// importing adapter here would form adapter→DNS→tunnel's cycle.
				recorder := beginRouteAttempt(m, &routeDialTestProxy{name: delegate.Name()})
				if recorder == nil {
					t.Fatal("observer was not installed")
				}
				guardedContext, err := C.GuardTransferAdapterDial(ctx, m, delegate)
				if network == C.TCP {
					if err == nil {
						conn, dialErr := delegate.DialContext(guardedContext, m)
						err = dialErr
						if conn != nil {
							_ = conn.Close()
							t.Fatal("rejected TCP connection escaped")
						}
					}
				} else {
					if err == nil {
						pc, listenErr := delegate.ListenPacketContext(guardedContext, m)
						err = listenErr
						if pc != nil {
							_ = pc.Close()
							t.Fatal("rejected UDP association escaped")
						}
					}
				}
				if !errors.Is(err, C.ErrTransferPathChanged) || wantContext != nil && !errors.Is(err, wantContext) || delegate.calls.Load() != 0 {
					t.Fatal("guard rejection allocated or lost control/caller identity", err)
				}
				if scenario == "stale_restriction" && gate.calls.Load() != 1 || scenario != "stale_restriction" && gate.calls.Load() != 0 {
					t.Fatal("cancelled restriction invoked callback")
				}
				recorder.complete(ctx, nil, err)
				events := routeAttemptTestCollect(t, observed, 1)
				if len(events) != 3 || events[0].Stage != "started" || events[1].Stage != "completed" || events[2].Stage != "settled" {
					t.Fatalf("missing bounded observer lifecycle: %+v", events)
				}
				completed, settled := events[1], events[2]
				if completed.Transport != network.String() || completed.DialOutcome != "cancelled" || completed.FailureKind != "cancelled" ||
					settled.Disposition != "caller_cancelled" || settled.CancellationReason != "transfer_path_changed" || settled.ConnectionCloseRequested {
					t.Fatalf("control rejection became target failure or connection evidence: %+v", events)
				}
				for _, event := range events {
					if event.ActualAdapter != "" || len(event.AdapterChain) != 0 || event.Disposition == "failed" || event.Disposition == "winner" {
						t.Fatal("pre-allocation control invented target/connection outcome")
					}
				}
			})
		}
	}
}

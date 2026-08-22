package tunnel

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

type transferPathTestAdmission struct{ live atomic.Bool }

func (a *transferPathTestAdmission) Allows(*C.Metadata) bool { return a.live.Load() }
func (a *transferPathTestAdmission) CheckChain(*C.Metadata, []string, bool) bool {
	return a.live.Load()
}

func TestTransferPathRetirementRefreshesBeforeWriteWithoutNetworkFailure(t *testing.T) {
	for _, hedged := range []bool{false, true} {
		t.Run(map[bool]string{false: "sequential", true: "hedged"}[hedged], func(t *testing.T) {
			a := &transferPathTestAdmission{}
			a.live.Store(true)
			var calls, failures atomic.Int32
			cancelled := make(chan struct{}, 1)
			f := catalogDialFixture(t, time.Now().Add(time.Minute), true, func(ctx context.Context, _ *C.Metadata) (C.Conn, error) {
				if calls.Add(1) == 1 {
					if hedged {
						<-ctx.Done()
						cancelled <- struct{}{}
						return nil, ctx.Err()
					}
					a.live.Store(false)
					return nil, C.ErrTransferPathChanged
				}
				return newRouteDialTestConn("original-leaf"), nil
			}, func(context.Context, *C.Metadata) (C.Conn, error) {
				a.live.Store(false)
				return nil, C.ErrTransferPathChanged
			}, func(context.Context, *C.Metadata) (C.Conn, error) {
				t.Error("stale fallback dialed")
				return nil, errors.New("unexpected")
			})
			if _, err := CaptureRouteAuthorityCatalog(); err != nil {
				t.Fatal(err)
			}
			f.metadata.RouteTransferPathAdmission = a
			if !hedged {
				f.metadata.RoutePlanSecondaryAdapter = ""
				f.metadata.RoutePlanFallbackAdapters = nil
			} else {
				f.metadata.RoutePlanHedgeDelayMS = 50
			}
			var refreshes atomic.Int32
			SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
				refreshes.Add(1)
				if r.OriginalAdapter != "ORIGINAL" || r.Host != "catalog-dial.example" {
					t.Error("refresh lost actual match")
				}
				return RouteResolutionSelection{} // original native YAML path
			})
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			conn, m, winner, err := dialTCPRoutePlan(ctx, f.primary, f.metadata, func(_ C.Proxy, err error) {
				if !errors.Is(err, context.Canceled) {
					failures.Add(1)
				}
			})
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if calls.Load() != 2 || failures.Load() != 0 || refreshes.Load() != 1 || winner.Name() != "ORIGINAL" || m.RouteTransferPathAdmission != nil || m.RouteTransferTrialIdentitySHA256 != "" {
				t.Fatal("retirement did not make one clean refresh", calls.Load(), failures.Load(), refreshes.Load())
			}
			if hedged {
				select {
				case <-cancelled:
				case <-time.After(time.Second):
					t.Fatal("old setup was not cancelled")
				}
			}
		})
	}
}

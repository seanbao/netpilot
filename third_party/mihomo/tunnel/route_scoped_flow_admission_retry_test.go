package tunnel_test

import (
	"context"
	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	. "github.com/metacubex/mihomo/tunnel"
	"net"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

type scopedRetryObservationPermit struct {
	*scopedTestPermit
	first    *RouteScopedTCPFlow
	calls    atomic.Int32
	admitted atomic.Bool
}

func (*scopedRetryObservationPermit) RetainRouteScopedTCPPrebusinessOutcomes() bool { return true }
func (*scopedRetryObservationPermit) RetryRouteScopedTCPFlowObservation() bool      { return true }
func (p *scopedRetryObservationPermit) AdmitRouteScopedTCPFlow(flow *RouteScopedTCPFlow) bool {
	n := p.calls.Add(1)
	if n == 1 {
		p.first = flow
		return false
	}
	if flow != p.first || !flow.NativeCurrent() || !p.Current() {
		return false
	}
	p.admitted.Store(true)
	return true
}
func (*scopedRetryObservationPermit) ObserveRouteScopedTCPFlowOutcome(*RouteScopedTCPOutcome) {}

// Actual adapter/socket/first I/O, with an observation-only trusted test port.
// This does not create Core consent or claim an authenticated app response.
func TestScopedExecutionOriginalFlowEarlyIOObservationRetryIsBounded(t *testing.T) {
	for _, scenario := range []string{"current", "after-500ms", "revoked"} {
		t.Run(scenario, func(t *testing.T) {
			scopedTestConfig(t)
			port, hits, _ := scopedTestSocksPeer(t, nil, func(c net.Conn) { b := make([]byte, 1); _, _ = c.Read(b) })
			direct := adapter.NewProxy(outbound.NewDirect())
			leaf := scopedTestSocketLeaf(t, "actual", port)
			_, rootProxy := nativeInspectionSelector(t, "root", "actual", direct, []C.Proxy{leaf})
			UpdateProxies(map[string]C.Proxy{"root": rootProxy, "actual": leaf, "DIRECT": direct}, nil)
			UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
			if _, err := CaptureRouteAuthorityCatalog(); err != nil {
				t.Fatal(err)
			}
			capture, rows := nativeBindingCapture(t)
			root := nativeInspectionNamed(t, rows, "root")
			permit := &scopedRetryObservationPermit{scopedTestPermit: &scopedTestPermit{facts: scopedTestFacts(capture, root)}}
			permit.live.Store(true)
			execution, err := PrepareRouteScopedExecution(context.Background(), permit, capture, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, RootMemberObjectID: root.EffectiveMembers[0], Network: C.TCP, AddressFamily: "any"})
			if err != nil {
				t.Fatal(err)
			}
			SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
				return RouteResolutionSelection{ScopedExecution: execution.Select(r)}
			})
			m := scopedTestMetadata(C.TCP)
			selected, err := ScopedExecutionTestResolve(m)
			if err != nil || selected == rootProxy {
				t.Fatal("real selected occurrence", err)
			}
			conn, err := ScopedExecutionTestTCP(context.Background(), selected, m)
			if err != nil || conn == nil || permit.first == nil || permit.calls.Load() != 1 {
				t.Fatal("actual observation-first socket", err)
			}
			defer conn.Close()
			original := permit.first.Facts()
			if scenario == "after-500ms" {
				time.Sleep(510 * time.Millisecond)
			}
			if scenario == "revoked" {
				permit.live.Store(false)
			}
			if n, err := conn.Write([]byte("X")); err != nil || n != 1 {
				t.Fatal("established real business write changed", n, err)
			}
			expected := scenario == "current"
			if permit.admitted.Load() != expected || hits.Load() != 1 || !reflect.DeepEqual(original, permit.first.Facts()) {
				t.Fatal("retry renewed flow/attempt/socket or crossed deadline/revoke")
			}
			if !expected && permit.calls.Load() != 1 {
				t.Fatal("expired observation was readmitted")
			}
		})
	}
}

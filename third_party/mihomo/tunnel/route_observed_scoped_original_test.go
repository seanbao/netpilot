package tunnel_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	. "github.com/metacubex/mihomo/tunnel"
)

func TestObservedScopedOriginalActualSocketReceiptAndAlternativeRejection(t *testing.T) {
	for _, scenario := range []string{"original", "alternative", "failed-original-then-alternative"} {
		t.Run(scenario, func(t *testing.T) {
			scopedTestConfig(t)
			oldStatus := Status()
			OnInnerLoading()
			t.Cleanup(func() {
				SetRouteObservedTargetMatchObserver(nil)
				switch oldStatus {
				case Running:
					OnRunning()
				case Inner:
					OnInnerLoading()
				default:
					OnSuspend()
				}
			})
			body := []byte("one-actual-native-scoped-business-body")
			port, hits, closed := scopedTestSocksPeer(t, nil, func(conn net.Conn) {
				actual := make([]byte, len(body))
				if _, err := io.ReadFull(conn, actual); err == nil && bytes.Equal(actual, body) {
					_, _ = conn.Write(actual)
				}
			})
			direct := adapter.NewProxy(outbound.NewDirect())
			leaf := scopedTestSocketLeaf(t, "real-leaf", port)
			broken := scopedTestSocketLeaf(t, "broken-leaf", 1)
			original := leaf
			if scenario == "failed-original-then-alternative" {
				original = broken
			}
			inner, innerProxy := nativeInspectionSelector(t, "inner", original.Name(), direct, []C.Proxy{original, direct})
			_, rootProxy := nativeInspectionSelector(t, "root", "inner", direct, []C.Proxy{innerProxy, leaf})
			UpdateProxies(map[string]C.Proxy{"root": rootProxy, "real-leaf": leaf, "DIRECT": direct}, nil)
			UpdateRules([]C.Rule{RC.NewMatch("DIRECT")}, map[string][]C.Rule{"actual-subrule": {RC.NewMatch("root")}}, nil)
			if _, err := CaptureRouteAuthorityCatalog(); err != nil {
				t.Fatal(err)
			}
			capture, rows := nativeBindingCapture(t)
			root := nativeInspectionNamed(t, rows, "root")
			member := nativeInspectionNamed(t, rows, "real-leaf")
			baseline, permit := scopedTestPrepare(t, capture, root, "", C.TCP)
			alternative, err := PrepareRouteScopedExecution(context.Background(), permit, capture, RouteScopedExecutionRequest{
				RootObjectID: root.ObjectID, RootMemberObjectID: member.ObjectID, Network: C.TCP, AddressFamily: "any"})
			if err != nil {
				t.Fatal(err)
			}
			SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
				if scenario == "original" {
					return RouteResolutionSelection{ScopedExecution: baseline.Select(r)}
				}
				if scenario == "alternative" {
					return RouteResolutionSelection{ScopedExecution: alternative.Select(r)}
				}
				return RouteResolutionSelection{ScopedExecution: PrepareRouteScopedTCPSequence(context.Background(), []*RouteScopedSelection{baseline.Select(r), alternative.Select(r)})}
			})
			observed := make(chan *RouteObservedTargetMatch, 1)
			SetRouteObservedTargetMatchObserver(func(m *RouteObservedTargetMatch) { observed <- m })
			client, inbound := net.Pipe()
			metadata := scopedTestMetadata(C.TCP)
			metadata.Uid, metadata.InName, metadata.InUser, metadata.SpecialRules = 10042, "actual-inbound", "actual-user", "actual-subrule"
			done := make(chan struct{})
			go func() { Tunnel.HandleTCPConn(inbound, metadata); close(done) }()
			_ = client.SetDeadline(time.Now().Add(3 * time.Second))
			if _, err := client.Write(body); err != nil {
				t.Fatal(err)
			}
			actual := make([]byte, len(body))
			_, err = io.ReadFull(client, actual)
			_ = client.Close()
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Fatal("actual native scoped ingress did not settle")
			}
			if err != nil || !bytes.Equal(actual, body) || hits.Load() != 1 || metadata.RouteScopedExecution == nil {
				t.Fatal("scoped receipt changed/replayed actual business", err, hits.Load())
			}
			match := <-observed
			if match.Facts().Resolution.RuleSpace != "sub:actual-subrule" {
				t.Fatal("original native subrule custody was replaced")
			}
			receipt := match.SettledTCPAttempt()
			if scenario != "original" {
				if receipt != nil {
					t.Fatal("alternative or intermediate failed original published an original receipt", receipt.Facts())
				}
				return
			}
			if receipt == nil || !receipt.NativeCurrent() || !receipt.NativeChainCurrent() {
				t.Fatal("authorized exact original scoped actor lost actual receipt")
			}
			facts, chain := receipt.Facts(), receipt.NativeChainMetadata()
			if strings.Join(facts.AdapterChain, "/") != "real-leaf/inner/root" || strings.Join(chain.AdapterChain, "/") != "real-leaf/inner/root" ||
				len(chain.Generations) != 2 || !facts.ReturnedConnection || facts.AdapterError || facts.DialOutcome != "returned_connection" {
				t.Fatal("actual skipped-Selector root/full traversal custody incomplete", facts, chain)
			}
			for _, edge := range chain.Generations {
				if edge.Generation == 0 || edge.ObjectIdentity == "" || edge.ChildIdentity == "" {
					t.Fatal("native original edge lost monotonic generation")
				}
			}
			if _, err := json.Marshal(receipt); err == nil {
				t.Fatal("public JSON fabricated original attempt authority")
			}
			permit.panicCurrent.Store(true)
			if !receipt.NativeCurrent() || !receipt.NativeSourceCurrent() || !receipt.NativeChainCurrent() {
				t.Fatal("pure native receipt read called scoped permit/Core")
			}
			permit.panicCurrent.Store(false)
			inner.ForceSet("DIRECT")
			inner.ForceSet(original.Name())
			if receipt.NativeCurrent() || receipt.NativeSourceCurrent() || receipt.NativeChainCurrent() {
				t.Fatal("source ABA revived exact original scoped receipt")
			}
			select {
			case <-closed:
			case <-time.After(time.Second):
				t.Fatal("actual scoped original socket leaked")
			}
		})
	}
}

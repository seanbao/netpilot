package tunnel_test

import (
	"context"

	"errors"
	"io"
	"net"

	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	. "github.com/metacubex/mihomo/tunnel"
)

func TestScopedClosedBulkNeedsPeerEOFAndSeparatedRealReads(t *testing.T) {
	for _, scenario := range []string{"delivered", "fast-delivery", "client-close-keepalive", "rst-after-body", "delayed-burst", "burst-then-idle"} {
		scenario := scenario
		t.Run(scenario, func(t *testing.T) {
			scopedTestConfig(t)
			const chunks = 12
			chunk := make([]byte, 1<<20)
			release := make(chan struct{})
			defer close(release)
			port, _, peerDone := scopedTestSocksPeer(t, nil, func(peer net.Conn) {
				var request [1]byte
				if _, err := io.ReadFull(peer, request[:]); err != nil {
					return
				}
				if scenario == "delayed-burst" {
					time.Sleep(2100 * time.Millisecond)
				}
				for i := 0; i < chunks; i++ {
					if scenario == "fast-delivery" {
						if i == chunks/2 {
							time.Sleep(400 * time.Millisecond)
						}
					} else if i > 0 && scenario != "delayed-burst" && scenario != "burst-then-idle" {
						time.Sleep(190 * time.Millisecond)
					}
					if _, err := peer.Write(chunk); err != nil {
						return
					}
				}
				if _, err := io.ReadFull(peer, request[:]); err != nil {
					return
				}
				switch scenario {
				case "client-close-keepalive":
					<-release
				case "rst-after-body":
					if err := peer.(*net.TCPConn).SetLinger(0); err != nil {
						t.Error(err)
					}
					peer.Close()
				case "burst-then-idle":
					time.Sleep(2100 * time.Millisecond)
					peer.(*net.TCPConn).CloseWrite()
				default:
					peer.(*net.TCPConn).CloseWrite()
				}
			})
			t.Cleanup(func() {
				select {
				case <-peerDone:
				case <-time.After(6 * time.Second):
					t.Error("fixture peer did not close")
				}
			})
			direct := adapter.NewProxy(outbound.NewDirect())
			leaf := scopedTestSocketLeaf(t, "real-proxy", port)
			_, rootProxy := nativeInspectionSelector(t, "root", "real-proxy", direct, []C.Proxy{leaf, direct})
			UpdateProxies(map[string]C.Proxy{"root": rootProxy, "real-proxy": leaf, "DIRECT": direct}, nil)
			UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
			if _, err := CaptureRouteAuthorityCatalog(); err != nil {
				t.Fatal(err)
			}
			capture, bindings := nativeBindingCapture(t)
			root, member := nativeInspectionNamed(t, bindings, "root"), nativeInspectionNamed(t, bindings, "real-proxy")
			permit := &scopedWindowTailPermit{scopedTestPermit: &scopedTestPermit{facts: scopedTestFacts(capture, root)}}
			permit.live.Store(true)
			execution, err := PrepareRouteScopedExecution(context.Background(), permit, capture, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, RootMemberObjectID: member.ObjectID, Network: C.TCP, AddressFamily: "any"})
			if err != nil {
				t.Fatal(err)
			}
			SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
				return RouteResolutionSelection{ScopedExecution: execution.Select(r)}
			})
			metadata := scopedTestMetadata(C.TCP)
			selected, err := ScopedExecutionTestResolve(metadata)
			if err != nil {
				t.Fatal(err)
			}
			conn, err := ScopedExecutionTestTCP(context.Background(), selected, metadata)
			if err != nil || conn == nil || permit.flow == nil {
				t.Fatal("actual original flow admission", err)
			}

			defer conn.Close()
			if _, err := conn.Write([]byte{1}); err != nil {
				t.Fatal(err)
			}
			if n, err := io.CopyN(io.Discard, conn, chunks*int64(len(chunk))); err != nil || n != chunks*int64(len(chunk)) {
				t.Fatal(n, err)
			}
			if _, err := conn.Write([]byte{2}); err != nil {
				t.Fatal(err)
			}
			if scenario != "client-close-keepalive" {
				var tail [1]byte
				n, end := conn.Read(tail[:])
				if n != 0 || end == nil || (scenario == "rst-after-body") == errors.Is(end, io.EOF) {
					t.Fatal("unexpected transport ending", n, end)
				}
			}
			if err := conn.Close(); err != nil {
				t.Fatal(err)
			}
			terminal := permit.flow.TerminalOutcome()
			if terminal == nil || terminal.Facts().ClosedBulkProgress != (scenario == "delivered") {
				t.Fatal("incorrect terminal speed proof", scenario, terminal != nil)
			}
			if terminal.Facts().ClosedDownloadActivity != (scenario == "delivered" || scenario == "fast-delivery") {
				t.Fatal("incorrect short-lived download activity", scenario)
			}
		})
	}
}

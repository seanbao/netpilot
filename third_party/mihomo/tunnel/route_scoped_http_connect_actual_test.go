package tunnel_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	. "github.com/metacubex/mihomo/tunnel"
)

// Real native HTTP adapter/socket/CONNECT status custody. The permit is the
// established trusted test port; this does not prove Core grant or Android VPN.
func TestScopedExecutionActualHTTPConnectKeepsTypedRejection(t *testing.T) {
	for _, status := range []int{400, 403, 405, 407, 429, 500, 501, 502, 503, 504, 505} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			scopedTestConfig(t)
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = listener.Close() })
			peer := make(chan error, 1)
			go func() {
				conn, err := listener.Accept()
				if err != nil {
					peer <- err
					return
				}
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
				request, err := http.ReadRequest(bufio.NewReader(conn))
				if err != nil {
					peer <- err
					return
				}
				if request.Method != http.MethodConnect {
					peer <- fmt.Errorf("method %s was not CONNECT", request.Method)
					return
				}
				_, err = fmt.Fprintf(conn, "HTTP/1.1 %d %s\r\nContent-Length: 0\r\nConnection: close\r\n\r\n", status, http.StatusText(status))
				peer <- err
			}()
			leaf, err := adapter.ParseProxy(map[string]any{"type": "http", "name": "http-peer", "server": "127.0.0.1", "port": listener.Addr().(*net.TCPAddr).Port})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = leaf.Close() })
			direct := adapter.NewProxy(outbound.NewDirect())
			_, rootProxy := nativeInspectionSelector(t, "root", "DIRECT", direct, []C.Proxy{direct, leaf})
			UpdateProxies(map[string]C.Proxy{"root": rootProxy, "DIRECT": direct, "http-peer": leaf}, nil)
			UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
			if _, err := CaptureRouteAuthorityCatalog(); err != nil {
				t.Fatal(err)
			}
			capture, rows := nativeBindingCapture(t)
			root, member := nativeInspectionNamed(t, rows, "root"), nativeInspectionNamed(t, rows, "http-peer")
			execution, permit := scopedTestPrepare(t, capture, root, member.ObjectID, C.TCP)
			outcomes := make(chan *RouteScopedTCPOutcome, 2)
			permit.observer = func(o *RouteScopedTCPOutcome) { outcomes <- o }
			SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
				return RouteResolutionSelection{ScopedExecution: execution.Select(r)}
			})
			metadata := scopedTestMetadata(C.TCP)
			selected, err := ScopedExecutionTestResolve(metadata)
			if err != nil || selected == rootProxy {
				t.Fatal("actual scoped resolution missing", err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			conn, err := ScopedExecutionTestTCP(ctx, selected, metadata)
			if conn != nil {
				_ = conn.Close()
				t.Fatal("CONNECT rejection returned a business connection")
			}
			var typed *C.HTTPConnectError
			if !errors.As(err, &typed) || typed.StatusCode != status {
				t.Fatal("actual adapter lost typed CONNECT status", err)
			}
			if err := <-peer; err != nil {
				t.Fatal(err)
			}
			if len(outcomes) != 1 {
				t.Fatalf("error outcome count=%d, want1", len(outcomes))
			}
			outcome := <-outcomes
			facts := outcome.Facts()
			want := "dial_error"
			if status == 403 || status == 502 || status == 503 || status == 504 {
				want = "proxy_connect_rejected"
			}
			if facts.Kind != "adapter_error" || facts.ErrorKind != want || facts.UploadBytes != 0 || facts.DownloadBytes != 0 || outcome.EstablishedFlow() != nil {
				t.Fatalf("typed CONNECT status%d learned wrong stage/cause or business body: %+v", status, facts)
			}
			if !outcome.Current() || !outcome.Claim() || outcome.Claim() {
				t.Fatal("actual original outcome custody lost or duplicated")
			}
		})
	}
}

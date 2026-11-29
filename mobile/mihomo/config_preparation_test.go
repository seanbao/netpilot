package mihomo

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/listener/inner"
)

type preparationLiveTunnel struct {
	C.Tunnel
	calls atomic.Int32
}

func (t *preparationLiveTunnel) HandleTCPConn(conn net.Conn, _ *C.Metadata) {
	t.calls.Add(1)
	_ = conn.Close()
}

func preparationFixture(t *testing.T) {
	t.Helper()
	setInitializedRuntimeStateForTest()
	home, previous := C.Path.HomeDir(), inner.GetTunnel()
	C.SetHomeDir(t.TempDir())
	inner.New(nil)
	t.Cleanup(func() { CancelConfigPreparation(); resetRuntimeStateForTest(); inner.New(previous); C.SetHomeDir(home) })
}

func TestPreparedConfigExactBytesAndExpiry(t *testing.T) {
	preparationFixture(t)
	oldApply, oldReady := applyRouteAndEngine, awaitControllerReady
	defer func() { applyRouteAndEngine, awaitControllerReady = oldApply, oldReady }()
	originalParse := parseEmbeddedYAML
	defer func() { parseEmbeddedYAML = originalParse }()
	var parses int
	parseEmbeddedYAML = func(ctx context.Context, b []byte) (*config.Config, error) {
		parses++
		return originalParse(ctx, b)
	}
	var applied *config.Config
	applyRouteAndEngine = func(cfg *config.Config) error { applied = cfg; return nil }
	awaitControllerReady = func(controllerIdentity, time.Duration) error { return nil }
	const controller = "127.0.0.1:19091"
	for _, kind := range []string{"exact", "mismatch", "expired"} {
		t.Run(kind, func(t *testing.T) {
			parses = 0
			yaml := testConfigWithController(controller, "info")
			if err := PrepareCandidateConfig(yaml); err != nil {
				t.Fatal(err)
			}
			preparations.Lock()
			stage := preparations.ready
			if kind == "expired" {
				stage.expires = time.Now().Add(-time.Second)
			}
			preparations.Unlock()
			if kind == "mismatch" {
				yaml += "\n"
			}
			if err := LoadConfig(yaml); err != nil {
				t.Fatal(err)
			}
			defer executor.DiscardConfig(applied)
			if (stage.cfg == applied) != (kind == "exact") {
				t.Fatal("unexpected parsed object consumed", kind)
			}
			if kind == "exact" && parses != 1 || kind != "exact" && parses != 2 {
				t.Fatalf("%s parse count = %d", kind, parses)
			}
			if preparations.ready != nil {
				t.Fatal("stage survived consumption")
			}
		})
	}
}

func TestCancelConfigPreparationAbortsProviderAndGeoHTTP(t *testing.T) {
	preparationFixture(t)
	live := new(preparationLiveTunnel)
	inner.New(live)
	for _, kind := range []string{"provider", "geodata"} {
		t.Run(kind, func(t *testing.T) {
			requested, disconnected := make(chan struct{}), make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				close(requested)
				<-r.Context().Done()
				close(disconnected)
			}))
			defer server.Close()
			yaml := testConfigWithController("127.0.0.1:19090", "info")
			if kind == "provider" {
				yaml += fmt.Sprintf("rule-providers:\n  slow: {type: http, behavior: domain, format: text, url: %q, path: ./rules/slow}\n", server.URL)
			} else {
				yaml = fmt.Sprintf("external-controller: 127.0.0.1:19090\ngeodata-mode: true\ngeox-url: {asn: %q}\nrules: ['IP-ASN,64512,DIRECT,no-resolve']\n", server.URL)
			}
			done := make(chan error, 1)
			go func() { done <- PrepareCandidateConfig(yaml) }()
			select {
			case <-requested:
			case err := <-done:
				t.Fatal("download never started", err)
			case <-time.After(4 * time.Second):
				CancelConfigPreparation()
				t.Fatal("download never started")
			}
			start := time.Now()
			CancelConfigPreparation()
			deadline := time.After(500 * time.Millisecond)
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("prepare returned %v", err)
				}
			case <-deadline:
				t.Fatal("prepare ignored cancellation")
			}
			select {
			case <-disconnected:
			case <-deadline:
				t.Fatal("HTTP connection remained open")
			}
			if elapsed := time.Since(start); elapsed >= 500*time.Millisecond {
				t.Fatalf("cancellation took %v", elapsed)
			} else {
				t.Log("cancellation and disconnect", elapsed)
			}
			if live.calls.Load() != 0 {
				t.Fatal("candidate download entered the installed tunnel")
			}
		})
	}
}

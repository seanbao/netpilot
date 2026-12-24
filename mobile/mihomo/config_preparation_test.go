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

type preparationPlatform struct {
	testPlatform
	protected atomic.Int32
}

func (p *preparationPlatform) ProtectSocket(fd int32) bool {
	p.protected.Add(1)
	return fd >= 0
}

func TestProviderFailureHasClosedHostMessage(t *testing.T) {
	home, previous := C.Path.HomeDir(), inner.GetTunnel()
	if err := Init(t.TempDir(), t.TempDir(), new(preparationPlatform)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Shutdown(); inner.New(previous); C.SetHomeDir(home) })
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	conf := testConfigWithController("127.0.0.1:19090", "info")
	conf += fmt.Sprintf("rule-providers:\n  private-name: {type: http, behavior: domain, format: text, url: %q, path: ./rules/private-name}\n", server.URL+"/secret?token=not-a-real-token")
	p := NewConfigPreparation()
	defer p.CancelConfigPreparation()
	var failure candidateProviderError
	if err := p.PrepareCandidateConfig(conf); !errors.As(err, &failure) ||
		err.Error() != "configuration provider unavailable" || errors.Unwrap(err) == nil {
		t.Fatalf("provider failure was not classified at its source: %v", err)
	}
	if err := p.PrepareCandidateConfig("rules: ["); err == nil || errors.As(err, &failure) {
		t.Fatal("parse error confused with provider initialization")
	}
}

func TestCancelConfigPreparationAbortsProviderAndGeoHTTP(t *testing.T) {
	home, previous := C.Path.HomeDir(), inner.GetTunnel()
	platform := new(preparationPlatform)
	if err := Init(t.TempDir(), t.TempDir(), platform); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Shutdown(); inner.New(previous); C.SetHomeDir(home) })
	live := new(preparationLiveTunnel)
	inner.New(live)
	for _, kind := range []string{"provider", "geodata"} {
		t.Run(kind, func(t *testing.T) {
			checkCancelledPreparationHTTP(t, kind, platform, live, PrepareCandidateConfig, CancelConfigPreparation)
		})
		t.Run("scoped/"+kind, func(t *testing.T) {
			p := NewConfigPreparation()
			defer p.CancelConfigPreparation()
			checkCancelledPreparationHTTP(t, kind, platform, live, p.PrepareCandidateConfig, p.CancelConfigPreparation)
		})
	}
}

func checkCancelledPreparationHTTP(t *testing.T, kind string, platform *preparationPlatform, live *preparationLiveTunnel, prepare func(string) error, cancel func()) {
	t.Helper()
	before := platform.protected.Load()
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
	go func() { done <- prepare(yaml) }()
	select {
	case <-requested:
	case err := <-done:
		t.Fatal("download never started", err)
	case <-time.After(4 * time.Second):
		cancel()
		t.Fatal("download never started")
	}
	start := time.Now()
	cancel()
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
	if platform.protected.Load() == before {
		t.Fatal("candidate HTTP never protected its physical socket")
	}
	if live.calls.Load() != 0 {
		t.Fatal("candidate download entered the installed tunnel")
	}
}

func TestConfigPreparationOwnerFencesCancelAndConsumption(t *testing.T) {
	preparationFixture(t)
	yaml := testConfigWithController("127.0.0.1:19091", "info")
	retired := NewConfigPreparation()
	retired.CancelConfigPreparation()
	if err := retired.PrepareCandidateConfig(yaml); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel before native prepare returned %v", err)
	}
	current := NewConfigPreparation()
	defer current.CancelConfigPreparation()
	if err := current.PrepareCandidateConfig(yaml); err != nil {
		t.Fatal(err)
	}
	retired.CancelConfigPreparation()
	preparations.Lock()
	ready := preparations.ready
	preparations.Unlock()
	if ready == nil || ready.owner != current {
		t.Fatal("stale cancellation discarded the new preparation")
	}
	oldParse := parseEmbeddedYAML
	defer func() { parseEmbeddedYAML = oldParse }()
	parseEmbeddedYAML = func(context.Context, []byte) (*config.Config, error) {
		t.Fatal("scoped load attempted cold preparation after takeover")
		return nil, nil
	}
	if err := current.LoadConfig(yaml + "\n"); err == nil {
		t.Fatal("scoped load applied a different artifact")
	}
}

func TestGlobalCancelReachesReservedPreparationBeforeJNI(t *testing.T) {
	start := NewConfigPreparation()
	defer start.CancelConfigPreparation()
	CancelConfigPreparation()
	if err := start.PrepareCandidateConfig(""); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled start entered preparation: %v", err)
	}
	next := NewConfigPreparation()
	defer next.CancelConfigPreparation()
	start.CancelConfigPreparation()
	if err := next.ctx.Err(); err != nil {
		t.Fatalf("successor cancelled: %v", err)
	}
}

func TestCandidateWarmupDeadlineCancelsWholePreparation(t *testing.T) {
	home, previous := C.Path.HomeDir(), inner.GetTunnel()
	if err := Init(t.TempDir(), t.TempDir(), new(preparationPlatform)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Shutdown(); inner.New(previous); C.SetHomeDir(home) })
	requested, disconnected := make(chan struct{}, 1), make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested <- struct{}{}
		<-r.Context().Done()
		disconnected <- struct{}{}
	}))
	defer server.Close()
	conf := testConfigWithController("127.0.0.1:19090", "info")
	slow := conf + fmt.Sprintf("rule-providers:\n  slow: {type: http, behavior: domain, format: text, url: %q, path: ./rules/slow}\n", server.URL+"/private?token=fake")
	owner := NewConfigPreparation()
	defer owner.CancelConfigPreparation()
	if err := owner.prepareWithin(slow, 750*time.Millisecond); err != context.DeadlineExceeded {
		t.Fatal("expected only a redacted deadline error", err)
	}
	select {
	case <-requested:
	default:
		t.Fatal("provider was never requested")
	}
	select {
	case <-disconnected:
	case <-time.After(time.Second):
		t.Fatal("timed out provider still running")
	}
	if owner.ctx.Err() != nil || preparations.ready != nil {
		t.Fatal("deadline cancelled owner or left a candidate")
	}
	if err := owner.PrepareCandidateConfig(conf); err != nil {
		t.Fatal("subsequent preparation unavailable", err)
	}
	ops, err := candidateForApply(owner.ctx, conf, owner)
	if err != nil || ops == nil {
		t.Fatal("warmup cancellation leaked into candidate consumption", err)
	}
	_ = executor.DiscardConfig(ops)
}

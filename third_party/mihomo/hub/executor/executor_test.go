package executor

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	"github.com/metacubex/mihomo/listener/inner"
	"github.com/metacubex/mihomo/tunnel"
)

type failingProvider struct {
	name         string
	err          error
	closeErr     error
	initialCalls *int
	closeCalls   *int
}

func (p failingProvider) Name() string             { return p.name }
func (failingProvider) VehicleType() P.VehicleType { return P.File }
func (failingProvider) Type() P.ProviderType       { return P.Rule }
func (p failingProvider) Initial() error {
	if p.initialCalls != nil {
		(*p.initialCalls)++
	}
	return p.err
}
func (failingProvider) Update() error { return nil }
func (p failingProvider) Close() error {
	if p.closeCalls != nil {
		(*p.closeCalls)++
	}
	return p.closeErr
}

func TestLoadProviderReturnsEveryInitializationFailure(t *testing.T) {
	err := loadProvider(context.Background(), map[string]failingProvider{
		"a": {name: "provider-a", err: errors.New("download failed")},
		"b": {name: "provider-b", err: errors.New("invalid payload")},
	})
	if err == nil {
		t.Fatal("loadProvider succeeded despite provider initialization failures")
	}
	for _, expected := range []string{
		`initial provider "provider-a": download failed`,
		`initial provider "provider-b": invalid payload`,
	} {
		if !strings.Contains(err.Error(), expected) {
			t.Fatalf("loadProvider error = %q, want containing %q", err, expected)
		}
	}
}

type recordingProxyProvider struct {
	failingProvider
}

func (recordingProxyProvider) Proxies() []C.Proxy { return nil }
func (recordingProxyProvider) Count() int         { return 0 }
func (recordingProxyProvider) Touch()             {}
func (recordingProxyProvider) HealthCheck()       {}
func (recordingProxyProvider) Version() uint32    { return 0 }
func (recordingProxyProvider) RegisterHealthCheckTask(
	string,
	utils.IntRanges[uint16],
	string,
	uint,
) {
}
func (recordingProxyProvider) HealthCheckURL() string { return "" }

type recordingRuleProvider struct {
	failingProvider
}

func (recordingRuleProvider) Behavior() P.RuleBehavior { return P.Domain }
func (recordingRuleProvider) Count() int               { return 0 }
func (recordingRuleProvider) Match(*C.Metadata, C.RuleMatchHelper) bool {
	return false
}
func (recordingRuleProvider) Strategy() any { return nil }

type orderedProxyProvider struct {
	recordingProxyProvider
	order *[]string
	err   error
}

func (p orderedProxyProvider) Initial() error {
	*p.order = append(*p.order, "proxy")
	return p.err
}

type orderedRuleProvider struct {
	recordingRuleProvider
	order *[]string
}

func (p orderedRuleProvider) Initial() error {
	*p.order = append(*p.order, "rule")
	return nil
}

func initializeProviders(proxies map[string]C.Proxy, providers map[string]P.ProxyProvider, rules map[string]P.RuleProvider) error {
	return initializeProvidersReplacing(context.Background(), &config.Config{Proxies: proxies, Providers: providers, RuleProviders: rules}, nil, nil)
}

func TestInitializeProvidersClosesEveryCandidateBeforePublishingAFailure(t *testing.T) {
	proxyCloseCalls := 0
	ruleCloseCalls := 0
	err := initializeProviders(
		map[string]C.Proxy{},
		map[string]P.ProxyProvider{
			"proxy": recordingProxyProvider{
				failingProvider: failingProvider{
					name:       "proxy",
					closeCalls: &proxyCloseCalls,
				},
			},
		},
		map[string]P.RuleProvider{
			"rules": recordingRuleProvider{
				failingProvider: failingProvider{
					name:       "rules",
					err:        errors.New("initial payload unavailable"),
					closeCalls: &ruleCloseCalls,
				},
			},
		},
	)

	if err == nil || !strings.Contains(err.Error(), "initial payload unavailable") {
		t.Fatalf("initializeProviders error = %v, want initialization failure", err)
	}
	if proxyCloseCalls != 1 || ruleCloseCalls != 1 {
		t.Fatalf(
			"provider close calls = (%d, %d), want every candidate closed once",
			proxyCloseCalls,
			ruleCloseCalls,
		)
	}
}

func TestInitializeProvidersKeepsSuccessfulCandidatesOpen(t *testing.T) {
	proxyCloseCalls := 0
	ruleCloseCalls := 0
	err := initializeProviders(
		map[string]C.Proxy{},
		map[string]P.ProxyProvider{
			"proxy": recordingProxyProvider{
				failingProvider: failingProvider{
					name:       "proxy",
					closeCalls: &proxyCloseCalls,
				},
			},
		},
		map[string]P.RuleProvider{
			"rules": recordingRuleProvider{
				failingProvider: failingProvider{
					name:       "rules",
					closeCalls: &ruleCloseCalls,
				},
			},
		},
	)

	if err != nil {
		t.Fatalf("initializeProviders: %v", err)
	}
	if proxyCloseCalls != 0 || ruleCloseCalls != 0 {
		t.Fatalf(
			"provider close calls = (%d, %d), want successful candidates retained",
			proxyCloseCalls,
			ruleCloseCalls,
		)
	}
}

func TestInitializeProvidersReplacingPreservesReusedOwnerOnCandidateFailure(t *testing.T) {
	reusedInitialCalls := 0
	reusedCloseCalls := 0
	reused := &recordingProxyProvider{
		failingProvider: failingProvider{
			name:         "reused",
			initialCalls: &reusedInitialCalls,
			closeCalls:   &reusedCloseCalls,
		},
	}
	failedInitialCalls := 0
	failedCloseCalls := 0
	failed := &recordingProxyProvider{
		failingProvider: failingProvider{
			name:         "failed",
			err:          errors.New("candidate initialization failed"),
			initialCalls: &failedInitialCalls,
			closeCalls:   &failedCloseCalls,
		},
	}

	err := initializeProvidersReplacing(context.Background(),
		&config.Config{Providers: map[string]P.ProxyProvider{
			"reused-under-new-name": reused,
			"failed":                failed,
		}},
		map[string]P.ProxyProvider{"published": reused},
		nil,
	)

	if err == nil || !strings.Contains(err.Error(), "candidate initialization failed") {
		t.Fatalf("initializeProvidersReplacing error = %v, want candidate failure", err)
	}
	if reusedInitialCalls != 0 || reusedCloseCalls != 0 {
		t.Fatalf(
			"reused provider calls = initial:%d close:%d, want both 0",
			reusedInitialCalls,
			reusedCloseCalls,
		)
	}
	if failedInitialCalls != 1 || failedCloseCalls != 1 {
		t.Fatalf(
			"failed candidate calls = initial:%d close:%d, want both 1",
			failedInitialCalls,
			failedCloseCalls,
		)
	}
}

func TestCloseRetiredProvidersSkipsReusedOwnerAndReportsCloseErrors(t *testing.T) {
	reusedCloseCalls := 0
	reused := &recordingProxyProvider{
		failingProvider: failingProvider{
			name:       "reused",
			closeCalls: &reusedCloseCalls,
		},
	}
	retiredCloseCalls := 0
	retired := &recordingProxyProvider{
		failingProvider: failingProvider{
			name:       "retired",
			closeErr:   errors.New("retirement did not finish cleanly"),
			closeCalls: &retiredCloseCalls,
		},
	}

	err := closeRetiredProviders(
		map[string]P.ProxyProvider{
			"published-reused": reused,
			"retired":          retired,
			"retired-alias":    retired,
		},
		map[string]P.ProxyProvider{"replacement-reused": reused},
	)

	if err == nil || !strings.Contains(err.Error(), "retirement did not finish cleanly") {
		t.Fatalf("closeRetiredProviders error = %v, want visible close failure", err)
	}
	if reusedCloseCalls != 0 {
		t.Fatalf("reused provider close calls = %d, want 0", reusedCloseCalls)
	}
	if retiredCloseCalls != 1 {
		t.Fatalf("retired provider close calls = %d, want 1", retiredCloseCalls)
	}
}

func TestApplyConfigPublishesReplacementBeforeReturningRetirementFailure(t *testing.T) {
	cfg, err := ParseWithBytes([]byte(`
mixed-port: 0
log-level: silent
proxies: []
proxy-groups: []
rules: []
`))
	if err != nil {
		t.Fatalf("parse replacement config: %v", err)
	}

	previousProxies := tunnel.Proxies()
	previousProviders := tunnel.Providers()
	t.Cleanup(func() {
		tunnel.UpdateProxies(previousProxies, previousProviders)
	})

	retirementErr := errors.New("published provider retirement failed")
	closeCalls := 0
	oldProvider := &recordingProxyProvider{
		failingProvider: failingProvider{
			name:       "published-old",
			closeErr:   retirementErr,
			closeCalls: &closeCalls,
		},
	}
	tunnel.UpdateProxies(
		map[string]C.Proxy{"published-old": nil},
		map[string]P.ProxyProvider{"published-old": oldProvider},
	)

	err = ApplyConfig(cfg, false)
	if !errors.Is(err, retirementErr) {
		t.Fatalf("ApplyConfig error = %v, want retirement failure", err)
	}
	if !IsPostPublishError(err) {
		t.Fatalf("ApplyConfig error = %v, want post-publication classification", err)
	}
	if closeCalls != 1 {
		t.Fatalf("old provider close calls = %d, want 1", closeCalls)
	}
	if _, ok := tunnel.Providers()["published-old"]; ok {
		t.Fatal("old provider remained published after replacement")
	}
	for name, provider := range cfg.Providers {
		if got := tunnel.Providers()[name]; !sameProviderOwner(got, provider) {
			t.Fatalf("replacement provider %q was not published", name)
		}
	}
}

func TestInitializeProvidersInitializesProxyProvidersBeforeRuleProviders(t *testing.T) {
	var order []string
	err := initializeProviders(
		map[string]C.Proxy{},
		map[string]P.ProxyProvider{
			"proxy": orderedProxyProvider{order: &order},
		},
		map[string]P.RuleProvider{
			"rule": orderedRuleProvider{order: &order},
		},
	)
	if err != nil {
		t.Fatalf("initializeProviders: %v", err)
	}
	if got, want := strings.Join(order, ","), "proxy,rule"; got != want {
		t.Fatalf("initialization order = %q, want %q", got, want)
	}
}

func TestInitializeProvidersSkipsRulesAndKeepsPublishedEngineOnProxyFailure(t *testing.T) {
	previousProxies := tunnel.Proxies()
	previousProviders := tunnel.Providers()
	oldProviders := map[string]P.ProxyProvider{
		"old": recordingProxyProvider{
			failingProvider: failingProvider{name: "old"},
		},
	}
	tunnel.UpdateProxies(map[string]C.Proxy{"old": nil}, oldProviders)
	t.Cleanup(func() {
		tunnel.UpdateProxies(previousProxies, previousProviders)
	})

	var order []string
	err := initializeProviders(
		map[string]C.Proxy{"candidate": nil},
		map[string]P.ProxyProvider{
			"candidate": orderedProxyProvider{
				order: &order,
				err:   errors.New("candidate proxy provider failed"),
			},
		},
		map[string]P.RuleProvider{
			"rule": orderedRuleProvider{order: &order},
		},
	)
	if err == nil || !strings.Contains(err.Error(), "candidate proxy provider failed") {
		t.Fatalf("initializeProviders error = %v, want proxy provider failure", err)
	}
	if got, want := strings.Join(order, ","), "proxy"; got != want {
		t.Fatalf("initialization order = %q, want %q", got, want)
	}
	if _, ok := tunnel.Proxies()["old"]; !ok {
		t.Fatal("previous proxy engine was replaced after candidate initialization failed")
	}
	if _, ok := tunnel.Proxies()["candidate"]; ok {
		t.Fatal("candidate proxy was published after initialization failed")
	}
	if _, ok := tunnel.Providers()["old"]; !ok {
		t.Fatal("previous provider engine was replaced after candidate initialization failed")
	}
	if _, ok := tunnel.Providers()["candidate"]; ok {
		t.Fatal("candidate provider was published after initialization failed")
	}
}

type countingProxy struct {
	C.Proxy
	dialCalls atomic.Int32
}

func (p *countingProxy) DialContext(ctx context.Context, metadata *C.Metadata) (C.Conn, error) {
	p.dialCalls.Add(1)
	return p.Proxy.DialContext(ctx, metadata)
}

func TestInitializeProvidersBootstrapsEmptyRuleCacheThroughCandidateProxy(t *testing.T) {
	if !isolatedCandidateHTTPProcess(t) {
		return
	}
	homeDir := t.TempDir()
	previousHomeDir := C.Path.HomeDir()
	C.SetHomeDir(homeDir)
	t.Cleanup(func() {
		C.SetHomeDir(previousHomeDir)
	})

	previousInnerTunnel := inner.GetTunnel()
	inner.New(nil)
	t.Cleanup(func() {
		inner.New(previousInnerTunnel)
	})

	var requests atomic.Int32
	server := http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			requests.Add(1)
			_, _ = w.Write([]byte("example.com\n"))
		}),
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() {
		_ = server.Close()
	})
	go func() {
		_ = server.Serve(listener)
	}()
	providerURL := "http://" + listener.Addr().String() + "/bootstrap.txt"

	cfg, err := ParseWithBytes([]byte(fmt.Sprintf(`
proxies: []
proxy-groups:
  - name: Proxy
    type: select
    proxies:
      - DIRECT
rule-providers:
  bootstrap:
    type: http
    behavior: domain
    format: text
    url: %s
    path: ./rules/bootstrap.txt
    proxy: Proxy
rules:
  - RULE-SET,bootstrap,DIRECT
  - MATCH,DIRECT
`, providerURL)))
	if err != nil {
		t.Fatalf("parse config: %v", err)
	}

	cachePath := filepath.Join(homeDir, "rules", "bootstrap.txt")
	if _, err := os.Stat(cachePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("fresh provider cache stat error = %v, want os.ErrNotExist", err)
	}

	proxy := &countingProxy{Proxy: cfg.Proxies["Proxy"]}
	cfg.Proxies["Proxy"] = proxy

	if err := PrepareConfig(context.Background(), cfg); err != nil {
		t.Fatalf("initialize providers: %v", err)
	}
	t.Cleanup(func() {
		_ = closeProviders(cfg.Providers)
		_ = closeProviders(cfg.RuleProviders)
	})

	if got := proxy.dialCalls.Load(); got != 1 {
		t.Fatalf("candidate Proxy dial calls = %d, want 1", got)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("rule provider requests = %d, want 1", got)
	}
	// A real successful private bootstrap has not yet published its resource
	// cache. Keep the actual candidate-proxy/download assertions above, then
	// prove that the same configuration's formal Apply commits that cache.
	if _, err := os.Stat(cachePath); !os.IsNotExist(err) {
		t.Fatalf("unpublished candidate bootstrap changed shared cache: %v", err)
	}
	if err := ApplyConfig(cfg, false); err != nil {
		t.Fatalf("formal candidate Apply: %v", err)
	}
	if _, err := os.Stat(cachePath); err != nil {
		t.Fatalf("formally published provider cache was not written: %v", err)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("formal publication redownloaded accepted bootstrap body: %d", got)
	}
}

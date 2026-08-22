package executor

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/geodata/router"
	mihomoHTTP "github.com/metacubex/mihomo/component/http"
	"github.com/metacubex/mihomo/component/resource"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"google.golang.org/protobuf/proto"
)

type originalCandidateAuthority struct {
	cfg     *config.Config
	token   ruleauthority.Token
	catalog *tunnel.RouteAuthorityCatalog
	native  *tunnel.RouteNativeInspection
	traffic map[string]any
}

func originalCandidateAuthorityFixture(t *testing.T) *originalCandidateAuthority {
	t.Helper()
	raw := config.DefaultRawConfig()
	raw.GlobalUA, raw.ETagSupport = "formally-installed-provider-authority-original", true
	raw.Proxy = []map[string]any{{"name": "installed-original-direct", "type": "direct"}}
	raw.Rule = []string{"MATCH,installed-original-direct"}
	cfg := parseCandidateAuthorityConfig(t, raw)
	if err := ApplyConfig(cfg, false); err != nil {
		t.Fatal("formal original configuration ApplyConfig", err)
	}
	catalog, err := tunnel.CaptureRouteAuthorityCatalog()
	if err != nil {
		t.Fatal("actual original rule catalog capture", err)
	}
	native, err := tunnel.CaptureRouteNativeInspection()
	if err != nil {
		t.Fatal("actual original native proxy capture", err)
	}
	original := &originalCandidateAuthority{cfg: cfg, token: ruleauthority.Read(), catalog: catalog, native: native, traffic: validationTrafficSettings(GetGeneral())}
	if !ruleauthority.Current(original.token) || !catalog.Current() || !native.Current() {
		t.Fatal("formal original engine has no actual current authority")
	}
	return original
}

func parseCandidateAuthorityConfig(t *testing.T, raw *config.RawConfig) *config.Config {
	t.Helper()
	cfg, err := config.ParseRawConfig(raw)
	if err != nil {
		t.Fatal("real candidate provider configuration parse", err)
	}
	t.Cleanup(func() { _ = closeProviders(cfg.RuleProviders); _ = closeProviders(cfg.Providers) })
	return cfg
}

func (o *originalCandidateAuthority) check(t *testing.T, stage string) {
	t.Helper()
	currentProxies, currentRules := tunnel.Proxies(), tunnel.Rules()
	tablesSame := len(currentProxies) == len(o.cfg.Proxies) && len(currentRules) == len(o.cfg.Rules) && len(tunnel.Providers()) == len(o.cfg.Providers) && len(tunnel.RuleProviders()) == len(o.cfg.RuleProviders)
	for name, original := range o.cfg.Proxies {
		tablesSame = tablesSame && currentProxies[name] == original
	}
	for index, original := range o.cfg.Rules {
		tablesSame = tablesSame && index < len(currentRules) && currentRules[index] == original
	}
	for name, original := range o.cfg.Providers {
		tablesSame = tablesSame && tunnel.Providers()[name] == original
	}
	for name, original := range o.cfg.RuleProviders {
		tablesSame = tablesSame && tunnel.RuleProviders()[name] == original
	}
	generalSame := reflect.DeepEqual(o.traffic, validationTrafficSettings(GetGeneral())) && mihomoHTTP.UA() == o.cfg.General.GlobalUA && resource.ETag() == o.cfg.General.ETagSupport
	before, current := o.token.Source(), ruleauthority.Read().Source()
	tokenCurrent, catalogCurrent, nativeCurrent := ruleauthority.Current(o.token), o.catalog.Current(), o.native.Current()
	t.Logf("actual candidate Apply boundary stage=%s old_tables_same=%t old_general_same=%t old_token_current=%t old_catalog_current=%t old_native_current=%t rule_revision_changed=%t proxy_revision_changed=%t before=%+v current=%+v", stage, tablesSame, generalSame, tokenCurrent, catalogCurrent, nativeCurrent, before.RuleRevision != current.RuleRevision, before.ProxyRevision != current.ProxyRevision, before, current)
	if !tablesSame || !generalSame {
		t.Errorf("%s: unpublished/rejected candidate changed actual installed engine objects or controls", stage)
	}
	if !tokenCurrent || !catalogCurrent || !nativeCurrent {
		t.Errorf("%s: unpublished/rejected candidate withdrew actual original source", stage)
	}
}

type candidateAuthorityHeldHTTP struct {
	body                  io.ReadCloser
	during, after         chan struct{}
	duringOnce, afterOnce sync.Once
}

func holdOriginalCandidateAuthorityHTTP(t *testing.T) *candidateAuthorityHeldHTTP {
	t.Helper()
	flow := &candidateAuthorityHeldHTTP{during: make(chan struct{}), after: make(chan struct{})}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "original-before|")
		w.(http.Flusher).Flush()
		select {
		case <-flow.during:
		case <-r.Context().Done():
			return
		}
		_, _ = io.WriteString(w, "original-during|")
		w.(http.Flusher).Flush()
		select {
		case <-flow.after:
		case <-r.Context().Done():
			return
		}
		_, _ = io.WriteString(w, "original-after|")
	}))
	t.Cleanup(server.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.Cleanup(cancel)
	response, err := mihomoHTTP.HttpRequest(ctx, server.URL+"/original-held", "GET", nil, nil)
	if err != nil {
		t.Fatal("real original native HTTP stream did not open", err)
	}
	flow.body = response.Body
	t.Cleanup(func() {
		flow.duringOnce.Do(func() { close(flow.during) })
		flow.afterOnce.Do(func() { close(flow.after) })
		_ = response.Body.Close()
	})
	flow.readStage(t, "before", "original-before|")
	return flow
}

func (f *candidateAuthorityHeldHTTP) readStage(t *testing.T, stage, expected string) {
	t.Helper()
	data := make([]byte, len(expected))
	n, err := io.ReadFull(f.body, data)
	t.Logf("actual original held HTTP stage=%s bytes=%d expected_bytes=%d body_equal=%t read_error=%v", stage, n, len(expected), bytes.Equal(data, []byte(expected)), err)
	if err != nil || !bytes.Equal(data, []byte(expected)) {
		t.Errorf("%s: actual original native held stream lost its body: %v", stage, err)
	}
}

func (f *candidateAuthorityHeldHTTP) duringCandidate(t *testing.T) {
	f.duringOnce.Do(func() { close(f.during) })
	f.readStage(t, "candidate-paused", "original-during|")
}

func (f *candidateAuthorityHeldHTTP) afterRejectedCandidate(t *testing.T) {
	f.afterOnce.Do(func() { close(f.after) })
	f.readStage(t, "candidate-rejected", "original-after|")
	if trailing, err := io.ReadAll(f.body); err != nil || len(trailing) != 0 {
		t.Error("real original HTTP stream did not finish cleanly after candidate rejection", len(trailing), err)
	}
}

func awaitCandidateAuthorityRequest(t *testing.T, entered <-chan struct{}, finished <-chan error) {
	t.Helper()
	select {
	case <-entered:
	case err := <-finished:
		t.Fatalf("candidate ApplyConfig returned before its real paused HTTP request: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("candidate ApplyConfig did not reach its real paused provider HTTP request")
	}
}

func awaitCandidateAuthorityFailure(t *testing.T, finished <-chan error) error {
	t.Helper()
	select {
	case err := <-finished:
		if err == nil {
			t.Fatal("actual candidate ApplyConfig unexpectedly succeeded")
		}
		t.Logf("actual rejected candidate ApplyConfig error=%v", err)
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("released candidate ApplyConfig did not settle")
	}
	return nil
}

func TestCandidateProxyInitialThenRuleFailurePreservesOriginalAuthorityAndFlow(t *testing.T) {
	if !isolatedCandidateHTTPProcess(t) {
		return
	}
	original := originalCandidateAuthorityFixture(t)
	flow := holdOriginalCandidateAuthorityHTTP(t)
	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/proxy-success":
			_, _ = io.WriteString(w, "proxies:\n  - {name: actual-candidate-node, type: socks5, server: 127.0.0.1, port: 9}\n")
		case "/rule-failure":
			close(entered)
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
			_, _ = io.WriteString(w, "complete-HTTP-body-with-invalid-native-MRS-format")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(func() { unblock(); server.Close() })
	raw := config.DefaultRawConfig()
	raw.GlobalUA = "unpublished-proxy-then-rule-candidate"
	raw.ProxyProvider = map[string]map[string]any{"candidate-proxy": {"type": "http", "url": server.URL + "/proxy-success", "path": "./candidate/proxy.yaml", "interval": 0}}
	raw.RuleProvider = map[string]map[string]any{"candidate-failure": {"type": "http", "url": server.URL + "/rule-failure", "path": "./candidate/failure.mrs", "behavior": "domain", "format": "mrs", "interval": 0}}
	raw.Rule = []string{"RULE-SET,candidate-failure,DIRECT", "MATCH,DIRECT"}
	candidate := parseCandidateAuthorityConfig(t, raw)
	original.check(t, "after-real-candidate-parse-before-Apply")
	finished := make(chan error, 1)
	go func() { finished <- ApplyConfig(candidate, false) }()
	awaitCandidateAuthorityRequest(t, entered, finished)
	provider := candidate.Providers["candidate-proxy"]
	if provider.Count() != 1 || provider.Proxies()[0].Name() != "actual-candidate-node" {
		t.Fatal("first genuine HTTP proxy provider did not successfully initialize before later rule failure")
	}
	original.check(t, "successful-proxy-Initial-later-rule-HTTP-paused")
	flow.duringCandidate(t)
	unblock()
	err := awaitCandidateAuthorityFailure(t, finished)
	if !strings.Contains(err.Error(), `initial provider "candidate-failure"`) {
		t.Fatal("candidate did not fail in its actual later rule provider", err)
	}
	original.check(t, "after-rule-provider-failure-returned")
	flow.afterRejectedCandidate(t)
}

func TestCandidateRuleInitialThenGeoPrepareFailurePreservesOriginalAuthorityAndFlow(t *testing.T) {
	if !isolatedCandidateHTTPProcess(t) {
		return
	}
	original := originalCandidateAuthorityFixture(t)
	flow := holdOriginalCandidateAuthorityHTTP(t)
	geo, err := proto.Marshal(&router.GeoIPList{Entry: []*router.GeoIP{{CountryCode: "CN", Cidr: []*router.CIDR{{Ip: []byte{203, 0, 113, 0}, Prefix: 24}}}}})
	if err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/GeoIP.dat":
			_, _ = w.Write(geo)
		case "/rule-success":
			close(entered)
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
			_, _ = io.WriteString(w, "actual-candidate-rule.example\n")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(func() { unblock(); server.Close() })
	raw := config.DefaultRawConfig()
	raw.GlobalUA, raw.GeodataMode, raw.GeodataLoader = "unpublished-rule-then-Geo-candidate", true, "standard"
	raw.GeoXUrl.GeoIp = server.URL + "/GeoIP.dat"
	raw.RuleProvider = map[string]map[string]any{"candidate-success": {"type": "http", "url": server.URL + "/rule-success", "path": "./candidate/success.txt", "behavior": "domain", "format": "text", "interval": 0}}
	raw.Rule = []string{"RULE-SET,candidate-success,DIRECT", "GEOIP,CN,DIRECT,no-resolve", "MATCH,DIRECT"}
	candidate := parseCandidateAuthorityConfig(t, raw)
	original.check(t, "after-real-rule-candidate-and-Geo-download-parse")
	// Candidate Geo bytes were downloaded and validated privately. An exact
	// directory in this disposable HomeDir causes the real filesystem publish
	// preparation to reject after the real rule provider Initial succeeds.
	if err := os.Mkdir(C.Path.GeoIP(), 0o700); err != nil {
		t.Fatal("create isolated exact GeoIP target obstacle", err)
	}
	finished := make(chan error, 1)
	go func() { finished <- ApplyConfig(candidate, false) }()
	awaitCandidateAuthorityRequest(t, entered, finished)
	original.check(t, "candidate-rule-HTTP-paused-before-successful-Initial")
	flow.duringCandidate(t)
	unblock()
	err = awaitCandidateAuthorityFailure(t, finished)
	if !strings.Contains(err.Error(), "geodata target must be a regular file") {
		t.Fatal("real candidate did not reach Geo filesystem preparation failure", err)
	}
	provider := candidate.RuleProviders["candidate-success"]
	if provider.Count() != 1 || !provider.Match(&C.Metadata{Host: "actual-candidate-rule.example"}, C.RuleMatchHelper{}) {
		t.Fatal("real rule HTTP body was not successfully initialized before Geo preparation failed")
	}
	original.check(t, "after-successful-rule-Initial-Geo-prepare-failure-returned")
	flow.afterRejectedCandidate(t)
	t.Logf("actual isolated Geo prepare failure target=%s error=%s", C.Path.GeoIP(), fmt.Sprint(err))
}

func TestCandidateSameNameProxyInitialDoesNotCloseOriginalHeldHTTPBeforeRejectedApply(t *testing.T) {
	if !isolatedCandidateHTTPProcess(t) {
		return
	}
	const providerName = "same-displayed-provider"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/original-provider" {
			_, _ = io.WriteString(w, "proxies:\n  - {name: actual-installed-provider-direct, type: direct}\n")
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)
	raw := config.DefaultRawConfig()
	raw.GlobalUA = "formally-installed-same-name-provider-original"
	raw.ProxyProvider = map[string]map[string]any{providerName: {"type": "http", "url": server.URL + "/original-provider", "path": "./original/provider.yaml", "interval": 0}}
	raw.ProxyGroup = []map[string]any{{"name": "actual-original-provider-group", "type": "select", "use": []string{providerName}}}
	raw.Rule = []string{"MATCH,actual-original-provider-group"}
	installed := parseCandidateAuthorityConfig(t, raw)
	if err := ApplyConfig(installed, false); err != nil {
		t.Fatal("formal original provider/group ApplyConfig", err)
	}
	catalog, err := tunnel.CaptureRouteAuthorityCatalog()
	if err != nil {
		t.Fatal(err)
	}
	native, err := tunnel.CaptureRouteNativeInspection()
	if err != nil {
		t.Fatal(err)
	}
	original := &originalCandidateAuthority{cfg: installed, token: ruleauthority.Read(), catalog: catalog, native: native, traffic: validationTrafficSettings(GetGeneral())}
	flow := holdOriginalCandidateAuthorityHTTP(t)
	var retainedTrackers []string
	statistic.DefaultManager.Range(func(tracker statistic.Tracker) bool {
		for _, chain := range tracker.ProviderChains() {
			if chain == providerName {
				retainedTrackers = append(retainedTrackers, tracker.ID())
				t.Logf("actual original provider held tracker id=%s provider_chains=%v adapter_chains=%v", tracker.ID(), tracker.ProviderChains(), tracker.Chains())
			}
		}
		return true
	})
	if len(retainedTrackers) != 1 {
		t.Fatal("real original native held HTTP did not retain its actual provider tracker", len(retainedTrackers))
	}
	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	candidateServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/candidate-provider":
			_, _ = io.WriteString(w, "proxies:\n  - {name: actual-unpublished-candidate-direct, type: direct}\n")
		case "/later-rule-failure":
			close(entered)
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
			_, _ = io.WriteString(w, "complete-HTTP-body-with-invalid-native-MRS-format")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(func() { unblock(); candidateServer.Close() })
	candidateRaw := config.DefaultRawConfig()
	candidateRaw.GlobalUA = "unpublished-same-name-provider-candidate"
	candidateRaw.ProxyProvider = map[string]map[string]any{providerName: {"type": "http", "url": candidateServer.URL + "/candidate-provider", "path": "./candidate/same-name-provider.yaml", "interval": 0}}
	candidateRaw.RuleProvider = map[string]map[string]any{"later-failure": {"type": "http", "url": candidateServer.URL + "/later-rule-failure", "path": "./candidate/later-failure.mrs", "behavior": "domain", "format": "mrs", "interval": 0}}
	candidateRaw.Rule = []string{"RULE-SET,later-failure,DIRECT", "MATCH,DIRECT"}
	candidate := parseCandidateAuthorityConfig(t, candidateRaw)
	if candidate.Providers[providerName] == installed.Providers[providerName] {
		t.Fatal("same-name candidate reused the actual original provider owner")
	}
	original.check(t, "same-name-candidate-parsed-before-Initial")
	finished := make(chan error, 1)
	go func() { finished <- ApplyConfig(candidate, false) }()
	awaitCandidateAuthorityRequest(t, entered, finished)
	provider := candidate.Providers[providerName]
	if provider.Count() != 1 || provider.Proxies()[0].Name() != "actual-unpublished-candidate-direct" {
		t.Fatal("same-name candidate did not complete its actual distinct provider Initial")
	}
	original.check(t, "same-name-distinct-provider-Initial-later-rule-paused")
	// The original actual response body, rather than a fake close counter,
	// proves whether candidate Initial closed this live provider-owned stream.
	flow.duringCandidate(t)
	unblock()
	if err := awaitCandidateAuthorityFailure(t, finished); !strings.Contains(err.Error(), `initial provider "later-failure"`) {
		t.Fatal("same-name candidate did not exercise the real later provider failure", err)
	}
	original.check(t, "same-name-candidate-failure-returned")
	flow.afterRejectedCandidate(t)
}

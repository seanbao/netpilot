package executor

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/component/dialer"
	mihomoHTTP "github.com/metacubex/mihomo/component/http"
	"github.com/metacubex/mihomo/component/profile/cachefile"
	"github.com/metacubex/mihomo/component/resource"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
)

type candidateParseResult struct {
	cfg *config.Config
	err error
}

type pausedCandidateGeoParse struct {
	requests <-chan string
	result   <-chan candidateParseResult
	release  func()
}

// The loopback response holds the real parser after its candidate General and
// resource context exist, before it can finish validating the GeoIP rule.
func pauseCandidateGeoParse(t *testing.T, raw *config.RawConfig) *pausedCandidateGeoParse {
	t.Helper()
	previousHome := C.Path.HomeDir()
	C.SetHomeDir(t.TempDir())
	t.Cleanup(func() { C.SetHomeDir(previousHome) })
	return pauseCandidateGeoParseAtHome(t, raw)
}

func pauseCandidateGeoParseAtHome(t *testing.T, raw *config.RawConfig) *pausedCandidateGeoParse {
	t.Helper()
	requests, release := make(chan string, 1), make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case requests <- r.UserAgent():
		default:
		}
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		_, _ = io.WriteString(w, "invalid-GeoIP-resource-rejects-real-candidate")
	}))
	t.Cleanup(server.Close)
	raw.GeodataMode, raw.GeodataLoader = true, "standard"
	raw.GeoXUrl.GeoIp = server.URL + "/GeoIP.dat"
	raw.Rule = []string{"GEOIP,CN,DIRECT,no-resolve", "MATCH,DIRECT"}
	result, settled := make(chan candidateParseResult, 1), make(chan struct{})
	go func() {
		cfg, err := config.ParseRawConfig(raw)
		result <- candidateParseResult{cfg, err}
		close(settled)
	}()
	t.Cleanup(func() {
		unblock()
		select {
		case <-settled:
		case <-time.After(5 * time.Second):
			t.Error("real candidate parser did not settle after releasing its Geo response")
		}
	})
	return &pausedCandidateGeoParse{requests: requests, result: result, release: unblock}
}

func (p *pausedCandidateGeoParse) awaitRequest(t *testing.T) string {
	t.Helper()
	select {
	case ua := <-p.requests:
		return ua
	case result := <-p.result:
		t.Fatalf("candidate parser returned before the real Geo HTTP pause: %v", result.err)
	case <-time.After(5 * time.Second):
		t.Fatal("candidate parser did not reach its loopback Geo HTTP download")
	}
	return ""
}

func (p *pausedCandidateGeoParse) finish(t *testing.T) candidateParseResult {
	t.Helper()
	p.release()
	select {
	case result := <-p.result:
		return result
	case <-time.After(5 * time.Second):
		t.Fatal("released candidate parser did not return its real rejection")
	}
	return candidateParseResult{}
}

// CacheFile is a process singleton. A fresh test subprocess ensures every real
// ETag/cache/profile write belongs to this test's temporary HomeDir, even when
// the parent package already initialized another cache or applied an engine.
func isolatedCandidateHTTPProcess(t *testing.T) bool {
	t.Helper()
	const childKey = "NETPILOT_EXECUTOR_CANDIDATE_HTTP_CHILD"
	if os.Getenv(childKey) == t.Name() {
		previousHome := C.Path.HomeDir()
		C.SetHomeDir(t.TempDir())
		t.Cleanup(func() {
			if cached := cachefile.Cache(); cached.DB != nil {
				_ = cached.Close()
			}
			C.SetHomeDir(previousHome)
		})
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v")
	command.Env = append(os.Environ(), childKey+"="+t.Name())
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("isolated real native HTTP configuration test failed: %v\n%s", err, output)
	}
	t.Logf("isolated real native HTTP configuration proof:\n%s", output)
	return false
}

func parseCandidateHTTPConfig(t *testing.T, ua string, etag bool) *config.Config {
	t.Helper()
	raw := config.DefaultRawConfig()
	raw.GlobalUA, raw.ETagSupport = ua, etag
	raw.Rule = []string{"MATCH,DIRECT"}
	cfg, err := config.ParseRawConfig(raw)
	if err != nil {
		t.Fatal("real HTTP configuration parse", err)
	}
	t.Cleanup(func() {
		if err := closeProviders(cfg.RuleProviders); err != nil {
			t.Error("close owned rule providers", err)
		}
		if err := closeProviders(cfg.Providers); err != nil {
			t.Error("close owned proxy providers", err)
		}
	})
	return cfg
}

func installCandidateValidationBaseline(t *testing.T) {
	t.Helper()
	baseline := parseCandidateHTTPConfig(t, "installed-traffic-validation-baseline-UA", true)
	if err := ApplyConfig(baseline, false); err != nil {
		t.Fatal("formal valid original traffic baseline ApplyConfig", err)
	}
}

type candidateHTTPRequest struct {
	path, userAgent, ifNoneMatch, installedUA string
	installedETag                             bool
	sourceCurrent                             bool
}

func receiveCandidateHTTPRequest(t *testing.T, requests <-chan candidateHTTPRequest) candidateHTTPRequest {
	t.Helper()
	select {
	case request := <-requests:
		return request
	case <-time.After(5 * time.Second):
		t.Fatal("real provider HTTP request receipt missing")
	}
	return candidateHTTPRequest{}
}

func TestCandidateGeoHTTPParseCannotBorrowLiveDefaultsOrOverwriteNewerApply(t *testing.T) {
	if !isolatedCandidateHTTPProcess(t) {
		return
	}
	requests := make(chan candidateHTTPRequest, 4)
	const body, etag = "actual-original-provider-content", `"original-provider-v1"`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- candidateHTTPRequest{path: r.URL.Path, userAgent: r.UserAgent(), ifNoneMatch: r.Header.Get("If-None-Match")}
		w.Header().Set("ETag", etag)
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	original := parseCandidateHTTPConfig(t, "installed-original-UA", true)
	newer := parseCandidateHTTPConfig(t, "newer-formally-applied-UA", true)
	if err := ApplyConfig(original, false); err != nil {
		t.Fatal("formal original ApplyConfig", err)
	}
	initialSource := ruleauthority.Read()
	live := resource.NewHTTPVehicle(server.URL+"/live-provider", filepath.Join(C.Path.HomeDir(), "live-provider-cache"), "", nil, 3*time.Second, 4096)
	live.SetProxyDialer(dialer.NewDialer())
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	data, oldHash, err := live.Read(ctx, utils.HashType{})
	before := receiveCandidateHTTPRequest(t, requests)
	if err != nil || !bytes.Equal(data, []byte(body)) || !oldHash.IsValid() || before.userAgent != original.General.GlobalUA || before.ifNoneMatch != "" {
		t.Fatal("original real provider read did not establish its own content/ETag", err, before)
	}
	cached := cachefile.Cache().GetETagWithHash(live.Url())
	if cached.ETag != etag || !cached.Hash.Equal(oldHash) {
		t.Fatal("original HTTP response did not retain its real ETag/hash", cached)
	}
	raw := config.DefaultRawConfig()
	raw.GlobalUA, raw.ETagSupport = "unapplied-candidate-UA", false
	paused := pauseCandidateGeoParseAtHome(t, raw)
	if ua := paused.awaitRequest(t); ua != raw.GlobalUA {
		t.Fatalf("candidate Geo HTTP UA = %q, want %q", ua, raw.GlobalUA)
	}
	data, duringHash, err := live.Read(ctx, oldHash)
	during := receiveCandidateHTTPRequest(t, requests)
	if err != nil || len(data) != 0 || !duringHash.Equal(oldHash) || during.userAgent != original.General.GlobalUA || during.ifNoneMatch != etag ||
		mihomoHTTP.UA() != original.General.GlobalUA || !resource.ETag() || !ruleauthority.Current(initialSource) {
		t.Fatal("paused candidate parse changed the real live provider defaults or original source", err, during)
	}
	if err := ApplyConfig(newer, false); err != nil {
		t.Fatal("formal newer ApplyConfig while original candidate is paused", err)
	}
	newSource := ruleauthority.Read()
	if ruleauthority.Current(initialSource) || mihomoHTTP.UA() != newer.General.GlobalUA {
		t.Fatal("newer formal ApplyConfig did not publish its actual defaults/source")
	}
	if result := paused.finish(t); result.err == nil {
		t.Fatal("invalid candidate Geo response unexpectedly parsed")
	}
	data, afterHash, err := live.Read(ctx, oldHash)
	after := receiveCandidateHTTPRequest(t, requests)
	if err != nil || len(data) != 0 || !afterHash.Equal(oldHash) || after.userAgent != newer.General.GlobalUA || after.ifNoneMatch != etag ||
		mihomoHTTP.UA() != newer.General.GlobalUA || !resource.ETag() || !ruleauthority.Current(newSource) {
		t.Fatal("rejected older candidate overwrote newer applied HTTP defaults/source", err, after)
	}
	t.Logf("actual loopback live provider before_ua=%q before_if_none_match=%q during_ua=%q during_if_none_match=%q after_ua=%q after_if_none_match=%q original_source=%+v newer_source=%+v", before.userAgent, before.ifNoneMatch, during.userAgent, during.ifNoneMatch, after.userAgent, after.ifNoneMatch, initialSource.Source(), newSource.Source())
}

func TestCandidateHTTPProvidersInitialDownloadUsesOwnDefaultsBeforePublication(t *testing.T) {
	if !isolatedCandidateHTTPProcess(t) {
		return
	}
	const installedUA, candidateUA = "installed-provider-default-UA", "candidate-provider-owned-UA"
	original := parseCandidateHTTPConfig(t, installedUA, false)
	if err := ApplyConfig(original, false); err != nil {
		t.Fatal("formal original ApplyConfig", err)
	}
	requests := make(chan candidateHTTPRequest, 4)
	originalSource := ruleauthority.Read()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- candidateHTTPRequest{path: r.URL.Path, userAgent: r.UserAgent(), ifNoneMatch: r.Header.Get("If-None-Match"), installedUA: mihomoHTTP.UA(), installedETag: resource.ETag(), sourceCurrent: ruleauthority.Current(originalSource)}
		w.Header().Set("ETag", `"candidate-provider-response"`)
		switch r.URL.Path {
		case "/proxies":
			_, _ = io.WriteString(w, "proxies:\n  - {name: candidate-real-node, type: socks5, server: 127.0.0.1, port: 9}\n")
		case "/rules":
			_, _ = io.WriteString(w, "candidate-real-domain.example\n")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	raw := config.DefaultRawConfig()
	raw.GlobalUA, raw.ETagSupport = candidateUA, true
	raw.ProxyProvider = map[string]map[string]any{"candidate-http-proxy": {"type": "http", "url": server.URL + "/proxies", "path": "./proxies/candidate-http.yaml", "interval": 0}}
	raw.RuleProvider = map[string]map[string]any{"candidate-http-rule": {"type": "http", "url": server.URL + "/rules", "path": "./rules/candidate-http.txt", "behavior": "domain", "format": "text", "interval": 0}}
	raw.Rule = []string{"RULE-SET,candidate-http-rule,DIRECT", "MATCH,DIRECT"}
	cfg, err := config.ParseRawConfig(raw)
	if err != nil {
		t.Fatal("actual HTTP proxy/rule candidate parse", err)
	}
	t.Cleanup(func() { _ = closeProviders(cfg.RuleProviders); _ = closeProviders(cfg.Providers) })
	for _, path := range []string{"proxies/candidate-http.yaml", "rules/candidate-http.txt"} {
		if _, err := os.Stat(filepath.Join(C.Path.HomeDir(), path)); !os.IsNotExist(err) {
			t.Fatal("candidate initial provider download is not a genuine cache miss", path, err)
		}
	}
	if mihomoHTTP.UA() != installedUA || resource.ETag() {
		t.Fatal("candidate ParseRawConfig changed formal installed defaults before ApplyConfig")
	}
	if err := ApplyConfig(cfg, false); err != nil {
		t.Fatal("formal candidate ApplyConfig with real cache-miss initial downloads", err)
	}
	for _, expectedPath := range []string{"/proxies", "/rules"} {
		select {
		case request := <-requests:
			if request.path != expectedPath || request.userAgent != candidateUA || request.installedUA != installedUA || request.installedETag || request.ifNoneMatch != "" {
				t.Fatal("candidate initial HTTP download borrowed installed defaults or happened after publication", request)
			}
			if request.path == "/proxies" && !request.sourceCurrent {
				t.Fatal("first real provider download began after the original source was withdrawn", request)
			}
			t.Logf("actual formal prepublication initial download: %+v", request)
		default:
			t.Fatal("formal ApplyConfig omitted actual provider initial download", expectedPath)
		}
	}
	proxyProvider, ruleProvider := cfg.Providers["candidate-http-proxy"], cfg.RuleProviders["candidate-http-rule"]
	if proxyProvider.Count() != 1 || proxyProvider.Proxies()[0].Name() != "candidate-real-node" || ruleProvider.Count() != 1 ||
		!ruleProvider.Match(&C.Metadata{Host: "candidate-real-domain.example"}, C.RuleMatchHelper{}) ||
		mihomoHTTP.UA() != candidateUA || !resource.ETag() {
		t.Fatal("actual downloaded provider bodies were not initialized and formally applied", fmt.Sprint(proxyProvider.Proxies()), ruleProvider.Count())
	}
}

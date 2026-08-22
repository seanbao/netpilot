package executor

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	AP "github.com/metacubex/mihomo/adapter/provider"
	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/profile/cachefile"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

func captureOriginalCacheAuthority(t *testing.T, cfg *config.Config) *originalCandidateAuthority {
	t.Helper()
	catalog, err := tunnel.CaptureRouteAuthorityCatalog()
	if err != nil {
		t.Fatal(err)
	}
	native, err := tunnel.CaptureRouteNativeInspection()
	if err != nil {
		t.Fatal(err)
	}
	return &originalCandidateAuthority{cfg: cfg, token: ruleauthority.Read(), catalog: catalog, native: native, traffic: validationTrafficSettings(GetGeneral())}
}

func installOriginalCacheFileProvider(t *testing.T, name, path string, payload []byte) (*originalCandidateAuthority, *AP.ProxySetProvider) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	raw := config.DefaultRawConfig()
	raw.GlobalUA = "actual-shared-cache-original-UA"
	raw.ProxyProvider = map[string]map[string]any{name: {"type": "file", "path": path, "interval": 0}}
	raw.ProxyGroup = []map[string]any{{"name": "actual-cache-original-group", "type": "select", "use": []string{name}}}
	raw.Rule = []string{"MATCH,actual-cache-original-group"}
	cfg := parseCandidateAuthorityConfig(t, raw)
	if err := ApplyConfig(cfg, false); err != nil {
		t.Fatal("formal original file-provider ApplyConfig", err)
	}
	provider := cfg.Providers[name].(*AP.ProxySetProvider)
	if provider.Version() != 1 || provider.Count() != 1 || provider.Proxies()[0].Name() != "actual-old-cache-node" {
		t.Fatal("original cache file did not load through its actual provider Initial")
	}
	return captureOriginalCacheAuthority(t, cfg), provider
}

type actualProviderCacheFile struct {
	data           []byte
	mtime, sampled time.Time
}

func actualProviderCacheSnapshot(t *testing.T, path string) actualProviderCacheFile {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal("read exact original provider cache", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal("stat exact original provider cache", err)
	}
	return actualProviderCacheFile{data: data, mtime: info.ModTime(), sampled: time.Now()}
}

func assertOriginalProviderCacheFile(t *testing.T, stage, path string, before actualProviderCacheFile) {
	t.Helper()
	after := actualProviderCacheSnapshot(t, path)
	contentSame, mtimeSame := bytes.Equal(before.data, after.data), before.mtime.Equal(after.mtime)
	t.Logf("actual shared provider cache stage=%s content_same=%t mtime_same=%t before_sha256=%x after_sha256=%x before_mtime_ns=%d after_mtime_ns=%d before_sample_wall_ns=%d after_sample_wall_ns=%d path=%s", stage, contentSame, mtimeSame, sha256.Sum256(before.data), sha256.Sum256(after.data), before.mtime.UnixNano(), after.mtime.UnixNano(), before.sampled.UnixNano(), after.sampled.UnixNano(), path)
	if !contentSame || !mtimeSame {
		t.Errorf("%s: unpublished/rejected candidate changed original provider cache content or mtime", stage)
	}
}

func observeOriginalFileWatcher(t *testing.T, provider *AP.ProxySetProvider, originalVersion uint32, budget time.Duration) {
	t.Helper()
	started, deadline := time.Now(), time.Now().Add(budget)
	for provider.Version() == originalVersion && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	members := provider.Proxies()
	name := ""
	if len(members) == 1 {
		name = members[0].Name()
	}
	t.Logf("actual original FileVehicle watcher observed_ms=%d before_version=%d after_version=%d member_count=%d member=%q source=%+v", time.Since(started).Milliseconds(), originalVersion, provider.Version(), len(members), name, ruleauthority.Read().Source())
	if provider.Version() != originalVersion || len(members) != 1 || name != "actual-old-cache-node" {
		t.Error("unpublished candidate cache mutation caused actual old FileVehicle watcher to replace installed members")
	}
}

type pausedCacheCandidate struct {
	config   *config.Config
	entered  <-chan struct{}
	result   <-chan error
	receipts <-chan actualCandidateCacheReceipt
	release  func()
}

type actualCandidateCacheReceipt struct {
	userAgent         string
	bodyBytes         int
	bodySHA256        [32]byte
	completedWallTime time.Time
}

func (c *pausedCacheCandidate) downloadedBody(t *testing.T, body []byte) {
	t.Helper()
	select {
	case receipt := <-c.receipts:
		t.Logf("actual candidate provider loopback body bytes=%d sha256=%x user_agent=%q completed_wall_ns=%d", receipt.bodyBytes, receipt.bodySHA256, receipt.userAgent, receipt.completedWallTime.UnixNano())
		if receipt.bodyBytes != len(body) || receipt.bodySHA256 != sha256.Sum256(body) || receipt.userAgent != "actual-unpublished-cache-candidate-UA" {
			t.Fatal("actual candidate HTTP body receipt changed", receipt)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("candidate produced no actual loopback HTTP body receipt")
	}
}

func beginPausedCacheCandidate(t *testing.T, name, path, filter string, body []byte, subscriptionHeader string) *pausedCacheCandidate {
	t.Helper()
	entered, release := make(chan struct{}), make(chan struct{})
	receipts := make(chan actualCandidateCacheReceipt, 4)
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/actual-candidate-provider":
			if subscriptionHeader != "" {
				w.Header().Set("subscription-userinfo", subscriptionHeader)
			}
			n, _ := w.Write(body)
			receipts <- actualCandidateCacheReceipt{userAgent: r.UserAgent(), bodyBytes: n, bodySHA256: sha256.Sum256(body), completedWallTime: time.Now()}
		case "/actual-later-rule-failure":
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
	raw.GlobalUA, raw.ETagSupport = "actual-unpublished-cache-candidate-UA", false
	raw.ProxyProvider = map[string]map[string]any{name: {"type": "http", "url": server.URL + "/actual-candidate-provider", "path": path, "filter": filter, "interval": 0}}
	raw.RuleProvider = map[string]map[string]any{"cache-later-failure": {"type": "http", "url": server.URL + "/actual-later-rule-failure", "path": "./candidate/later-cache-failure.mrs", "behavior": "domain", "format": "mrs", "interval": 0}}
	raw.Rule = []string{"RULE-SET,cache-later-failure,DIRECT", "MATCH,DIRECT"}
	cfg := parseCandidateAuthorityConfig(t, raw)
	result, settled := make(chan error, 1), make(chan struct{})
	go func() { result <- ApplyConfig(cfg, false); close(settled) }()
	t.Cleanup(func() {
		unblock()
		select {
		case <-settled:
		case <-time.After(5 * time.Second):
			t.Error("released actual cache candidate ApplyConfig did not settle")
		}
	})
	awaitCandidateAuthorityRequest(t, entered, result)
	return &pausedCacheCandidate{config: cfg, entered: entered, result: result, receipts: receipts, release: unblock}
}

func (c *pausedCacheCandidate) reject(t *testing.T) {
	t.Helper()
	c.release()
	if err := awaitCandidateAuthorityFailure(t, c.result); !strings.Contains(err.Error(), `initial provider "cache-later-failure"`) {
		t.Fatal("candidate did not reject at its actual later provider failure", err)
	}
}

func TestCandidateSharedCacheWriteDoesNotChangeOriginalFileWatcherBeforeFailedApply(t *testing.T) {
	if !isolatedCandidateHTTPProcess(t) {
		return
	}
	path := filepath.Join(C.Path.HomeDir(), "shared", "providers.yaml")
	oldBody := []byte("proxies:\n  - {name: actual-old-cache-node, type: direct}\n")
	newBody := []byte("proxies:\n  - {name: actual-candidate-cache-node, type: direct}\n")
	original, oldProvider := installOriginalCacheFileProvider(t, "actual-original-file-provider", path, oldBody)
	flow := holdOriginalCandidateAuthorityHTTP(t)
	before, oldVersion := actualProviderCacheSnapshot(t, path), oldProvider.Version()
	// This candidate's real filter rejects the valid old cache, forcing a real
	// HTTP bootstrap without unlinking or corrupting the installed file.
	candidate := beginPausedCacheCandidate(t, "actual-private-cache-writer", path, "^actual-candidate-cache-node$", newBody, "")
	provider := candidate.config.Providers["actual-private-cache-writer"]
	if provider.Count() != 1 || provider.Proxies()[0].Name() != "actual-candidate-cache-node" {
		t.Fatal("real candidate HTTP body did not successfully parse/initialize")
	}
	candidate.downloadedBody(t, newBody)
	assertOriginalProviderCacheFile(t, "later-rule-paused-after-candidate-HTTP-Initial", path, before)
	observeOriginalFileWatcher(t, oldProvider, oldVersion, 1500*time.Millisecond)
	original.check(t, "shared-cache-candidate-paused-after-watcher-observation")
	flow.duringCandidate(t)
	candidate.reject(t)
	assertOriginalProviderCacheFile(t, "after-shared-cache-candidate-rejection", path, before)
	original.check(t, "shared-cache-candidate-rejected")
	flow.afterRejectedCandidate(t)
}

func TestCandidateEqualHashHTTPUpdateDoesNotTouchOriginalCacheMtimeBeforeFailedApply(t *testing.T) {
	if !isolatedCandidateHTTPProcess(t) {
		return
	}
	path := filepath.Join(C.Path.HomeDir(), "shared", "equal-hash.yaml")
	body := []byte("proxies:\n  - {name: actual-old-cache-node, type: direct}\n")
	original, oldProvider := installOriginalCacheFileProvider(t, "actual-original-equal-hash-file", path, body)
	flow := holdOriginalCandidateAuthorityHTTP(t)
	before, oldVersion := actualProviderCacheSnapshot(t, path), oldProvider.Version()
	candidate := beginPausedCacheCandidate(t, "actual-private-equal-hash-writer", path, "", body, "")
	provider := candidate.config.Providers["actual-private-equal-hash-writer"].(*AP.ProxySetProvider)
	if provider.Version() != 1 || provider.Count() != 1 || provider.Proxies()[0].Name() != "actual-old-cache-node" {
		t.Fatal("actual candidate Initial did not load the existing valid cache and its real hash")
	}
	requestStarted := time.Now()
	_, same, err := provider.Fetcher.Update()
	if err != nil || !same || provider.Version() != 1 {
		t.Fatal("real unpublished candidate HTTP equal-body Update did not exercise the equal-hash path", same, err)
	}
	candidate.downloadedBody(t, body)
	t.Logf("actual equal-hash HTTP Update same=%t request_started_wall_ns=%d request_completed_wall_ns=%d candidate_version=%d body_sha256=%x", same, requestStarted.UnixNano(), time.Now().UnixNano(), provider.Version(), sha256.Sum256(body))
	assertOriginalProviderCacheFile(t, "real-equal-hash-HTTP-Update-completed", path, before)
	observeOriginalFileWatcher(t, oldProvider, oldVersion, 350*time.Millisecond)
	original.check(t, "equal-hash-candidate-paused")
	flow.duringCandidate(t)
	candidate.reject(t)
	assertOriginalProviderCacheFile(t, "equal-hash-candidate-rejected", path, before)
	original.check(t, "equal-hash-candidate-rejected")
	flow.afterRejectedCandidate(t)
}

func TestCandidateSubscriptionHeaderDoesNotOverwriteSameNameLiveRecordBeforeFailedApply(t *testing.T) {
	if !isolatedCandidateHTTPProcess(t) {
		return
	}
	const name = "actual-same-subscription-display-name"
	const originalInfo = "upload=1; download=2; total=3000; expire=4102444800"
	const candidateInfo = "upload=900; download=800; total=7000; expire=4102444999"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("subscription-userinfo", originalInfo)
		_, _ = io.WriteString(w, "proxies:\n  - {name: actual-old-subscription-node, type: direct}\n")
	}))
	t.Cleanup(server.Close)
	raw := config.DefaultRawConfig()
	raw.GlobalUA = "actual-original-subscription-UA"
	raw.ProxyProvider = map[string]map[string]any{name: {"type": "http", "url": server.URL + "/actual-original-subscription", "path": "./old/subscription.yaml", "interval": 0}}
	raw.ProxyGroup = []map[string]any{{"name": "actual-original-subscription-group", "type": "select", "use": []string{name}}}
	raw.Rule = []string{"MATCH,actual-original-subscription-group"}
	cfg := parseCandidateAuthorityConfig(t, raw)
	if err := ApplyConfig(cfg, false); err != nil {
		t.Fatal("formal original subscription provider ApplyConfig", err)
	}
	original := captureOriginalCacheAuthority(t, cfg)
	oldProvider := cfg.Providers[name].(*AP.ProxySetProvider)
	flow := holdOriginalCandidateAuthorityHTTP(t)
	if cachefile.Cache().GetSubscriptionInfo(name) != originalInfo {
		t.Fatal("real original HTTP response did not create its actual subscription cache record")
	}
	oldJSON, err := oldProvider.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var oldDTO struct {
		SubscriptionInfo *AP.SubscriptionInfo `json:"subscriptionInfo"`
	}
	if err := json.Unmarshal(oldJSON, &oldDTO); err != nil || oldDTO.SubscriptionInfo == nil || oldDTO.SubscriptionInfo.Upload != 1 || oldDTO.SubscriptionInfo.Download != 2 {
		t.Fatal("real original provider did not retain its actual header metadata", err)
	}
	candidateBody := []byte("proxies:\n  - {name: actual-candidate-subscription-node, type: direct}\n")
	candidate := beginPausedCacheCandidate(t, name, filepath.Join(C.Path.HomeDir(), "candidate", "subscription.yaml"), "", candidateBody, candidateInfo)
	if candidate.config.Providers[name] == oldProvider || candidate.config.Providers[name].Count() != 1 {
		t.Fatal("actual subscription candidate failed to initialize a distinct owner")
	}
	candidate.downloadedBody(t, candidateBody)
	checkMetadata := func(stage string) {
		stored := cachefile.Cache().GetSubscriptionInfo(name)
		live, err := oldProvider.MarshalJSON()
		var liveDTO struct {
			SubscriptionInfo *AP.SubscriptionInfo `json:"subscriptionInfo"`
		}
		if err != nil || json.Unmarshal(live, &liveDTO) != nil || liveDTO.SubscriptionInfo == nil {
			t.Fatal("actual live subscription DTO read failed", err)
		}
		t.Logf("actual subscription metadata stage=%s cache_same=%t old_live_upload=%d old_live_download=%d actual_cache=%q expected_old_cache=%q", stage, stored == originalInfo, liveDTO.SubscriptionInfo.Upload, liveDTO.SubscriptionInfo.Download, stored, originalInfo)
		if stored != originalInfo || *liveDTO.SubscriptionInfo != *oldDTO.SubscriptionInfo {
			t.Errorf("%s: unpublished/rejected same-name candidate overwrote the actual live subscription cache or DTO", stage)
		}
	}
	checkMetadata("same-name-candidate-initialized-later-rule-paused")
	original.check(t, "subscription-candidate-paused")
	flow.duringCandidate(t)
	candidate.reject(t)
	checkMetadata("same-name-candidate-rejected")
	original.check(t, "subscription-candidate-rejected")
	flow.afterRejectedCandidate(t)
	t.Logf("actual isolated subscription cache path=%s", fmt.Sprint(cachefile.Cache().DB.Path()))
}

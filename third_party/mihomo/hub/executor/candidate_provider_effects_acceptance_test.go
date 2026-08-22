package executor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	AP "github.com/metacubex/mihomo/adapter/provider"
	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/component/profile/cachefile"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

func acceptanceEffectsBody(member string) []byte {
	return []byte("proxies:\n  - {name: " + member + ", type: direct}\n")
}

func acceptanceEffectsRaw(name, url, path, ua, filter string, interval int) *config.RawConfig {
	raw := config.DefaultRawConfig()
	raw.GlobalUA, raw.ETagSupport = ua, true
	raw.ProxyProvider = map[string]map[string]any{name: {"type": "http", "url": url, "path": path, "filter": filter, "interval": interval}}
	raw.ProxyGroup = []map[string]any{{"name": "actual-effects-group", "type": "select", "use": []string{name}}}
	raw.Rule = []string{"MATCH,actual-effects-group"}
	return raw
}

func acceptanceEffectsSubscription(t *testing.T, provider *AP.ProxySetProvider) AP.SubscriptionInfo {
	t.Helper()
	data, err := provider.MarshalJSON()
	var value struct {
		SubscriptionInfo *AP.SubscriptionInfo `json:"subscriptionInfo"`
	}
	if err != nil || json.Unmarshal(data, &value) != nil || value.SubscriptionInfo == nil {
		t.Fatal("actual initialized provider has no readable response subscription metadata", err)
	}
	return *value.SubscriptionInfo
}

func acceptanceEffectsStored(t *testing.T, url, name string, body []byte, etag, subscription string) {
	t.Helper()
	actual := cachefile.Cache().GetETagWithHash(url)
	if actual.ETag != etag || !actual.Hash.Equal(utils.MakeHash(body)) || cachefile.Cache().GetSubscriptionInfo(name) != subscription {
		t.Fatal("actual committed response metadata does not match its validated body", actual.ETag, actual.Hash.String(), cachefile.Cache().GetSubscriptionInfo(name))
	}
	t.Logf("actual committed effects url=%s etag=%q body_hash=%s subscription=%q", url, actual.ETag, actual.Hash.String(), subscription)
}

func acceptanceEffectsFile(t *testing.T, path string, body []byte) {
	t.Helper()
	actual, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(actual, body) {
		t.Fatal("actual formally committed provider cache body differs from its parsed owner", path, err, string(actual))
	}
}

func TestCandidateEffectsSuccessfulApplyCommitsFreshHeadersAndRestoresLivePolling(t *testing.T) {
	if !isolatedCandidateHTTPProcess(t) {
		return
	}
	const name = "actual-success-effects-owner"
	const oldInfo = "upload=1; download=2; total=3000"
	const newInfo = "upload=11; download=12; total=13000"
	const pollInfo = "upload=21; download=22; total=23000"
	oldBody, newBody, pollBody := acceptanceEffectsBody("actual-old-cache-node"), acceptanceEffectsBody("effects-new-node"), acceptanceEffectsBody("effects-polled-node")
	var phase, requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		body, etag, subscription := oldBody, `"old-effects"`, oldInfo
		if r.UserAgent() == "actual-effects-new-UA" {
			body, etag, subscription = newBody, `"new-effects"`, newInfo
			if phase.Load() == 2 {
				body, etag, subscription = pollBody, `"polled-effects"`, pollInfo
			}
		}
		w.Header().Set("ETag", etag)
		w.Header().Set("subscription-userinfo", subscription)
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)
	path := filepath.Join(C.Path.HomeDir(), "shared", "successful-effects.yaml")
	oldHTTP := parseCandidateAuthorityConfig(t, acceptanceEffectsRaw(name, server.URL, path, "actual-effects-old-UA", "", 0))
	if err := ApplyConfig(oldHTTP, false); err != nil {
		t.Fatal("actual original HTTP owner ApplyConfig", err)
	}
	acceptanceEffectsStored(t, server.URL, name, oldBody, `"old-effects"`, oldInfo)
	fileRaw := acceptanceEffectsRaw(name, server.URL, path, "actual-effects-old-UA", "", 0)
	fileRaw.ProxyProvider[name] = map[string]any{"type": "file", "path": path, "interval": 0}
	oldFile := parseCandidateAuthorityConfig(t, fileRaw)
	if err := ApplyConfig(oldFile, false); err != nil {
		t.Fatal("actual original shared-cache FileVehicle owner ApplyConfig", err)
	}
	original := captureOriginalCacheAuthority(t, oldFile)
	flow := holdOriginalCandidateAuthorityHTTP(t)
	before := actualProviderCacheSnapshot(t, path)
	candidate := parseCandidateAuthorityConfig(t, acceptanceEffectsRaw(name, server.URL, path, "actual-effects-new-UA", "^effects-", 1))
	provider := candidate.Providers[name].(*AP.ProxySetProvider)
	if err := provider.Initial(); err != nil {
		t.Fatal("actual candidate private validated download", err)
	}
	if provider.Count() != 1 || provider.Proxies()[0].Name() != "effects-new-node" || acceptanceEffectsSubscription(t, provider).Upload != 11 {
		t.Fatal("fresh private response headers/body were replaced with the old same-name persisted metadata")
	}
	assertOriginalProviderCacheFile(t, "successful-candidate-validated-before-formal-Apply", path, before)
	acceptanceEffectsStored(t, server.URL, name, oldBody, `"old-effects"`, oldInfo)
	original.check(t, "successful-candidate-validated-before-formal-Apply")
	flow.duringCandidate(t)
	if err := ApplyConfig(candidate, false); err != nil {
		t.Fatal("actual successful candidate formal ApplyConfig", err)
	}
	acceptanceEffectsFile(t, path, newBody)
	acceptanceEffectsStored(t, server.URL, name, newBody, `"new-effects"`, newInfo)
	if tunnel.Providers()[name] != provider || !ruleauthority.ProviderOwnerOf(provider).WithPublished(ruleauthority.Proxies, func() {}) ||
		ruleauthority.ProviderOwnerOf(oldFile.Providers[name]).WithPublished(ruleauthority.Proxies, func() {}) || ruleauthority.Current(original.token) {
		t.Fatal("successful effects commit did not activate the exact new owner and withdraw original source")
	}
	flow.afterRejectedCandidate(t) // Same real old stream must also survive successful replacement.
	version, token := provider.Version(), ruleauthority.Read()
	phase.Store(2)
	deadline := time.Now().Add(3 * time.Second)
	for provider.Version() == version && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if provider.Version() == version || provider.Proxies()[0].Name() != "effects-polled-node" || ruleauthority.Current(token) {
		t.Fatal("successful activation did not resume actual live HTTP polling/publication")
	}
	acceptanceEffectsFile(t, path, pollBody)
	acceptanceEffectsStored(t, server.URL, name, pollBody, `"polled-effects"`, pollInfo)
	version, requestCount := provider.Version(), requests.Load()
	if err := ApplyConfig(candidate, false); err != nil {
		t.Fatal("actual reused-owner ApplyConfig", err)
	}
	if tunnel.Providers()[name] != provider || provider.Version() != version || requests.Load() != requestCount {
		t.Fatal("reused actual owner was reinitialized/downloaded or replaced during formal Apply")
	}
	acceptanceEffectsFile(t, path, pollBody)
	acceptanceEffectsStored(t, server.URL, name, pollBody, `"polled-effects"`, pollInfo)
	current := ruleauthority.Read()
	if err := oldHTTP.Providers[name].Update(); !errors.Is(err, context.Canceled) || !ruleauthority.Current(current) || tunnel.Providers()[name] != provider {
		t.Fatal("retired old HTTP owner refreshed or rewrote the current owner's source", err)
	}
}

func TestCandidateEffectsHTTPAndPayloadFailuresDoNotCommitResponseHeaders(t *testing.T) {
	if !isolatedCandidateHTTPProcess(t) {
		return
	}
	for _, failure := range []string{"http-status", "payload-parser"} {
		t.Run(failure, func(t *testing.T) {
			name := "actual-failed-effects-" + failure
			const oldInfo, newInfo = "upload=1; download=2; total=3000", "upload=91; download=92; total=93000"
			oldBody := acceptanceEffectsBody("actual-old-cache-node")
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.UserAgent() == "actual-effects-old-UA" {
					w.Header().Set("ETag", `"original-failure-control"`)
					w.Header().Set("subscription-userinfo", oldInfo)
					_, _ = w.Write(oldBody)
					return
				}
				w.Header().Set("ETag", `"must-not-commit"`)
				w.Header().Set("subscription-userinfo", newInfo)
				if failure == "http-status" {
					w.WriteHeader(http.StatusInternalServerError)
					_, _ = io.WriteString(w, "actual-complete-HTTP-500-body")
				} else {
					_, _ = io.WriteString(w, "proxies:\n  - {name: invalid-node, type: nonexistent-native-adapter}\n")
				}
			}))
			t.Cleanup(server.Close)
			path := filepath.Join(C.Path.HomeDir(), failure, "provider.yaml")
			old := parseCandidateAuthorityConfig(t, acceptanceEffectsRaw(name, server.URL, path, "actual-effects-old-UA", "", 0))
			if err := ApplyConfig(old, false); err != nil {
				t.Fatal(err)
			}
			original, before := captureOriginalCacheAuthority(t, old), actualProviderCacheSnapshot(t, path)
			flow := holdOriginalCandidateAuthorityHTTP(t)
			candidate := parseCandidateAuthorityConfig(t, acceptanceEffectsRaw(name, server.URL, path, "actual-effects-rejected-UA", "^invalid-node$", 0))
			if err := ApplyConfig(candidate, false); err == nil {
				t.Fatal("actual HTTP/payload failure unexpectedly formally applied", failure)
			}
			assertOriginalProviderCacheFile(t, failure, path, before)
			acceptanceEffectsStored(t, server.URL, name, oldBody, `"original-failure-control"`, oldInfo)
			original.check(t, failure)
			flow.duringCandidate(t)
			flow.afterRejectedCandidate(t)
		})
	}
}

func TestCandidateEffectsSharedPathCASPreservesActualLiveWriterUpdate(t *testing.T) {
	if !isolatedCandidateHTTPProcess(t) {
		return
	}
	path := filepath.Join(C.Path.HomeDir(), "shared", "live-writer-CAS.yaml")
	oldBody, candidateBody, liveBody := acceptanceEffectsBody("actual-old-cache-node"), acceptanceEffectsBody("effects-candidate-node"), acceptanceEffectsBody("effects-live-writer-node")
	original, oldProvider := installOriginalCacheFileProvider(t, "actual-CAS-old-file", path, oldBody)
	flow := holdOriginalCandidateAuthorityHTTP(t)
	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/candidate" {
			w.Header().Set("ETag", `"CAS-private-candidate"`)
			w.Header().Set("subscription-userinfo", "upload=55; download=56; total=57000")
			_, _ = w.Write(candidateBody)
			return
		}
		close(entered)
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		_, _ = io.WriteString(w, "actual-successful-later-rule.example\n")
	}))
	t.Cleanup(func() { unblock(); server.Close() })
	raw := acceptanceEffectsRaw("actual-CAS-candidate", server.URL+"/candidate", path, "actual-effects-CAS-UA", "^effects-candidate-node$", 0)
	raw.RuleProvider = map[string]map[string]any{"CAS-after-provider": {"type": "http", "url": server.URL + "/later-valid-rule", "path": "./CAS/valid-rule.txt", "behavior": "domain", "format": "text", "interval": 0}}
	raw.Rule = append([]string{"RULE-SET,CAS-after-provider,DIRECT"}, raw.Rule...)
	candidate := parseCandidateAuthorityConfig(t, raw)
	finished := make(chan error, 1)
	go func() { finished <- ApplyConfig(candidate, false) }()
	awaitCandidateAuthorityRequest(t, entered, finished)
	if candidate.Providers["actual-CAS-candidate"].Count() != 1 {
		t.Fatal("actual candidate was not validated before live writer collision")
	}
	_, same, err := oldProvider.Fetcher.SideUpdate(liveBody)
	if err != nil || same || oldProvider.Proxies()[0].Name() != "effects-live-writer-node" {
		t.Fatal("real current owner SideUpdate did not publish its newer parsed body", err, same)
	}
	newerSource, liveFile := ruleauthority.Read(), actualProviderCacheSnapshot(t, path)
	if ruleauthority.Current(original.token) {
		t.Fatal("real live writer update failed to retire original authority")
	}
	flow.duringCandidate(t)
	unblock()
	if err := awaitCandidateAuthorityFailure(t, finished); !strings.Contains(strings.ToLower(err.Error()), "chang") && !strings.Contains(strings.ToLower(err.Error()), "conflict") {
		t.Fatal("stale private candidate did not fail on its actual file/version preimage", err)
	}
	assertOriginalProviderCacheFile(t, "newer-live-writer-preserved-after-CAS-reject", path, liveFile)
	if tunnel.Providers()["actual-CAS-old-file"] != oldProvider || !ruleauthority.Current(newerSource) || oldProvider.Proxies()[0].Name() != "effects-live-writer-node" ||
		cachefile.Cache().GetETagWithHash(server.URL+"/candidate").Hash.IsValid() || cachefile.Cache().GetSubscriptionInfo("actual-CAS-candidate") != "" {
		t.Fatal("CAS reject changed newer old-owner body/source or partially committed candidate metadata")
	}
	flow.afterRejectedCandidate(t)
}

func TestCandidateEffectsConcurrentSameVehicleReadsBindHeadersToValidatedBody(t *testing.T) {
	if !isolatedCandidateHTTPProcess(t) {
		return
	}
	const name = "actual-concurrent-response-owner"
	seedBody, slowBody, fastBody := acceptanceEffectsBody("effects-seed-node"), acceptanceEffectsBody("effects-slow-node"), acceptanceEffectsBody("effects-fast-node")
	const seedInfo, slowInfo, fastInfo = "upload=1; total=100", "upload=2; total=200", "upload=3; total=300"
	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request := requests.Add(1)
		body, etag, subscription := seedBody, `"seed-response"`, seedInfo
		if request == 2 || request > 3 {
			body, etag, subscription = slowBody, `"slow-response"`, slowInfo
		} else if request == 3 {
			body, etag, subscription = fastBody, `"fast-response"`, fastInfo
		}
		w.Header().Set("ETag", etag)
		w.Header().Set("subscription-userinfo", subscription)
		if request == 2 {
			w.Header().Set("Content-Length", fmt.Sprint(len(body)))
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush() // Actual slow response headers precede the fast body.
			close(entered)
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(func() { unblock(); server.Close() })
	path := filepath.Join(C.Path.HomeDir(), "private", "same-vehicle.yaml")
	candidate := parseCandidateAuthorityConfig(t, acceptanceEffectsRaw(name, server.URL, path, "actual-effects-concurrent-UA", "", 0))
	provider := candidate.Providers[name].(*AP.ProxySetProvider)
	if err := provider.Initial(); err != nil {
		t.Fatal(err)
	}
	slowDone := make(chan error, 1)
	go func() { slowDone <- provider.Update() }()
	awaitCandidateAuthorityRequest(t, entered, slowDone)
	if err := provider.Update(); err != nil || provider.Proxies()[0].Name() != "effects-fast-node" {
		t.Fatal("actual fast concurrent response did not finish and validate first", err)
	}
	unblock()
	select {
	case err := <-slowDone:
		if err != nil {
			t.Fatal("actual slow concurrent response failed", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("actual slow concurrent body did not settle")
	}
	if provider.Proxies()[0].Name() != "effects-slow-node" || acceptanceEffectsSubscription(t, provider).Upload != 2 ||
		cachefile.Cache().GetSubscriptionInfo(name) != "" || cachefile.Cache().GetETagWithHash(server.URL).Hash.IsValid() {
		t.Fatal("response headers were paired with a different completed body or escaped private validation")
	}
	if err := ApplyConfig(candidate, false); err != nil {
		t.Fatal("actual formal apply of last validated same-vehicle response", err)
	}
	acceptanceEffectsFile(t, path, slowBody)
	acceptanceEffectsStored(t, server.URL, name, slowBody, `"slow-response"`, slowInfo)
}

func TestCandidateEffectsRequestStartCASRejectsDelayedSameURLCandidate(t *testing.T) {
	if !isolatedCandidateHTTPProcess(t) {
		return
	}
	const name = "actual-delayed-shared-URL-owner"
	oldBody, slowBody, fastBody := acceptanceEffectsBody("effects-old-node"), acceptanceEffectsBody("effects-delayed-node"), acceptanceEffectsBody("effects-newer-node")
	entered, release := make(chan struct{}), make(chan struct{})
	var enteredOnce, releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, etag, subscription := oldBody, `"original-URL"`, "upload=1; total=100"
		if r.UserAgent() == "actual-effects-delayed-UA" {
			body, etag, subscription = slowBody, `"delayed-URL"`, "upload=2; total=200"
			enteredOnce.Do(func() { close(entered) })
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		} else if r.UserAgent() == "actual-effects-newer-UA" {
			body, etag, subscription = fastBody, `"newer-URL"`, "upload=3; total=300"
		}
		w.Header().Set("ETag", etag)
		w.Header().Set("subscription-userinfo", subscription)
		_, _ = w.Write(body)
	}))
	t.Cleanup(func() { unblock(); server.Close() })
	original := parseCandidateAuthorityConfig(t, acceptanceEffectsRaw(name, server.URL, filepath.Join(C.Path.HomeDir(), "old", "provider.yaml"), "actual-effects-original-UA", "", 0))
	if err := ApplyConfig(original, false); err != nil {
		t.Fatal(err)
	}
	delayed := parseCandidateAuthorityConfig(t, acceptanceEffectsRaw(name, server.URL, filepath.Join(C.Path.HomeDir(), "delayed", "provider.yaml"), "actual-effects-delayed-UA", "", 0))
	newer := parseCandidateAuthorityConfig(t, acceptanceEffectsRaw(name, server.URL, filepath.Join(C.Path.HomeDir(), "newer", "provider.yaml"), "actual-effects-newer-UA", "", 0))
	done := make(chan error, 1)
	go func() { done <- delayed.Providers[name].Initial() }()
	awaitCandidateAuthorityRequest(t, entered, done)
	if err := ApplyConfig(newer, false); err != nil {
		t.Fatal("actual newer same-URL response/configuration ApplyConfig", err)
	}
	newerToken := ruleauthority.Read()
	acceptanceEffectsStored(t, server.URL, name, fastBody, `"newer-URL"`, "upload=3; total=300")
	unblock()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal("actual delayed body did not finish private validation", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("delayed same-URL candidate body did not finish")
	}
	if err := ApplyConfig(delayed, false); err == nil {
		t.Fatal("delayed request recaptured newer persisted preimages instead of rejecting stale original metadata")
	}
	if !ruleauthority.Current(newerToken) || tunnel.Providers()[name] != newer.Providers[name] {
		t.Fatal("rejected delayed same-URL candidate withdrew or replaced the actual newer owner")
	}
	acceptanceEffectsFile(t, filepath.Join(C.Path.HomeDir(), "newer", "provider.yaml"), fastBody)
	acceptanceEffectsStored(t, server.URL, name, fastBody, `"newer-URL"`, "upload=3; total=300")
}

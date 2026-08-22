package executor

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	AP "github.com/metacubex/mihomo/adapter/provider"
	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/component/profile/cachefile"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

// SideUpdate is an exported native Go Fetcher API, promoted by ProxySetProvider.
// The current HTTP provider route invokes Update, not SideUpdate. This case
// proves the actual public Go API sequence without claiming an HTTP user flow.
func TestCandidateCompositeBodyOnlySideUpdateDoesNotPublishPriorHTTPReceipt(t *testing.T) {
	if !isolatedCandidateHTTPProcess(t) {
		return
	}
	original := originalCandidateAuthorityFixture(t)
	flow := holdOriginalCandidateAuthorityHTTP(t)
	const name = "actual-body-only-candidate"
	const etagA = `"actual-http-body-A"`
	const subscriptionA = "upload=101; download=102; total=103000"
	bodyA := acceptanceEffectsBody("actual-http-member-A")
	bodyB := acceptanceEffectsBody("actual-side-member-B")
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("ETag", etagA)
		w.Header().Set("subscription-userinfo", subscriptionA)
		n, err := w.Write(bodyA)
		t.Logf("actual HTTP receipt url=%s UA=%q status=200 written=%d expected=%d body_sha256=%x etag=%q subscription=%q write_error=%v", r.URL.Path, r.UserAgent(), n, len(bodyA), sha256.Sum256(bodyA), etagA, subscriptionA, err)
	}))
	t.Cleanup(server.Close)
	path := filepath.Join(C.Path.HomeDir(), "body-only", "candidate.yaml")
	candidate := parseCandidateAuthorityConfig(t, acceptanceEffectsRaw(name, server.URL, path, "actual-body-only-candidate-UA", "", 0))
	provider := candidate.Providers[name].(*AP.ProxySetProvider)
	if err := provider.Initial(); err != nil {
		t.Fatal("real candidate HTTP Initial A", err)
	}
	if requests.Load() != 1 || provider.Version() != 1 || provider.Count() != 1 || provider.Proxies()[0].Name() != "actual-http-member-A" {
		t.Fatal("actual complete HTTP A did not establish the private parsed provider", requests.Load(), provider.Version(), provider.Count())
	}
	if acceptanceEffectsSubscription(t, provider).Upload != 101 {
		t.Fatal("actual HTTP A subscription header was not accepted privately")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("private Initial published its configured resource", err)
	}
	if value := cachefile.Cache().GetETagWithHash(server.URL); value.Hash.IsValid() || value.ETag != "" || cachefile.Cache().GetSubscriptionInfo(name) != "" {
		t.Fatal("fresh private HTTP A receipt escaped before formal Apply")
	}
	_, same, err := provider.Fetcher.SideUpdate(bodyB)
	if err != nil || same || provider.Version() != 2 || provider.Count() != 1 || provider.Proxies()[0].Name() != "actual-side-member-B" {
		t.Fatal("real native SideUpdate did not accept legal parsed B", err, same, provider.Version())
	}
	if requests.Load() != 1 {
		t.Fatal("body-only SideUpdate made an unexpected HTTP request")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("private SideUpdate published its configured resource", err)
	}
	original.check(t, "private-HTTP-A-followed-by-body-only-B")
	flow.duringCandidate(t)
	if err := ApplyConfig(candidate, false); err != nil {
		t.Fatal("actual formal Apply of accepted SideUpdate B", err)
	}
	actualBody, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(actualBody, bodyB) || requests.Load() != 1 || provider.Proxies()[0].Name() != "actual-side-member-B" || provider.Version() != 2 {
		t.Fatal("formal Apply did not preserve final parsed B without another GET", err, requests.Load(), provider.Version())
	}
	if tunnel.Providers()[name] != provider || !ruleauthority.ProviderOwnerOf(provider).WithPublished(ruleauthority.Proxies, func() {}) || ruleauthority.Current(original.token) {
		t.Fatal("formal resource commit did not install the exact B owner and withdraw original source")
	}
	flow.afterRejectedCandidate(t) // The same original real stream survives successful replacement.
	storedETag := cachefile.Cache().GetETagWithHash(server.URL)
	storedSubscription := cachefile.Cache().GetSubscriptionInfo(name)
	t.Logf("actual final B file_sha256=%x file_hash=%s cached_hash=%s cached_hash_is_A=%t cached_hash_is_B=%t cached_etag=%q cached_subscription=%q requests=%d version=%d cache_db=%s", sha256.Sum256(actualBody), utils.MakeHash(actualBody).String(), storedETag.Hash.String(), storedETag.Hash.Equal(utils.MakeHash(bodyA)), storedETag.Hash.Equal(utils.MakeHash(bodyB)), storedETag.ETag, storedSubscription, requests.Load(), provider.Version(), cachefile.Cache().DB.Path())
	// This URL/name had no previously committed record. Body-only B received no
	// HTTP headers: a prior A receipt cannot become B's formal metadata effect,
	// and relabeling A's ETag with B's hash would also be incorrect.
	if storedETag.Hash.IsValid() || storedETag.ETag != "" || storedSubscription != "" {
		t.Error("formal body-only B committed the prior HTTP A receipt rather than effects of B's accepted content")
	}
}

func TestCandidateCompositeReadOnlyProvidersShareActualCacheAndKeepDistinctFilters(t *testing.T) {
	if !isolatedCandidateHTTPProcess(t) {
		return
	}
	original := originalCandidateAuthorityFixture(t)
	flow := holdOriginalCandidateAuthorityHTTP(t)
	path := filepath.Join(C.Path.HomeDir(), "shared", "providers.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	body := []byte("proxies:\n  - {name: actual-shared-alpha, type: direct}\n  - {name: actual-shared-beta, type: direct}\n")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	before := actualProviderCacheSnapshot(t, path)
	raw := config.DefaultRawConfig()
	raw.GlobalUA, raw.ETagSupport = "actual-shared-read-candidate-UA", true
	raw.ProxyProvider = map[string]map[string]any{
		"shared-alpha": {"type": "file", "path": path, "filter": "^actual-shared-alpha$", "interval": 0},
		"shared-beta":  {"type": "file", "path": path, "filter": "^actual-shared-beta$", "interval": 0},
	}
	raw.ProxyGroup = []map[string]any{{"name": "actual-shared-read-group", "type": "select", "use": []string{"shared-alpha", "shared-beta"}}}
	raw.Rule = []string{"MATCH,actual-shared-read-group"}
	candidate := parseCandidateAuthorityConfig(t, raw)
	for _, name := range []string{"shared-alpha", "shared-beta"} {
		provider := candidate.Providers[name].(*AP.ProxySetProvider)
		if err := provider.Initial(); err != nil {
			t.Fatal("actual shared read-only Initial", name, err)
		}
		if provider.Version() != 1 || provider.Count() != 1 || provider.Proxies()[0].Name() != "actual-"+name {
			t.Fatal("shared original bytes did not satisfy distinct real provider filter", name, provider.Version(), provider.Count())
		}
		t.Logf("actual shared read-only candidate provider=%s member=%s version=%d path=%s owner=%p", name, provider.Proxies()[0].Name(), provider.Version(), provider.Vehicle().Path(), ruleauthority.ProviderOwnerOf(provider))
	}
	if ruleauthority.ProviderOwnerOf(candidate.Providers["shared-alpha"]) == ruleauthority.ProviderOwnerOf(candidate.Providers["shared-beta"]) {
		t.Fatal("distinct legitimate provider objects unexpectedly shared one publication owner")
	}
	assertOriginalProviderCacheFile(t, "two-valid-private-readers-before-formal-Apply", path, before)
	original.check(t, "two-valid-private-readers-before-formal-Apply")
	flow.duringCandidate(t)
	err := ApplyConfig(candidate, false)
	t.Logf("actual shared read-only formal Apply error=%v original_source_current=%t path=%s bytes_sha256=%x", err, ruleauthority.Current(original.token), path, sha256.Sum256(body))
	assertOriginalProviderCacheFile(t, "two-shared-readers-after-formal-Apply", path, before)
	flow.afterRejectedCandidate(t)
	if err != nil {
		original.check(t, "valid-shared-readers-rejected-before-publication")
		t.Fatalf("two legitimate read-only providers of the same cache were rejected by the composite: %v", err)
	}
	for _, name := range []string{"shared-alpha", "shared-beta"} {
		provider := candidate.Providers[name].(*AP.ProxySetProvider)
		if tunnel.Providers()[name] != provider || !ruleauthority.ProviderOwnerOf(provider).WithPublished(ruleauthority.Proxies, func() {}) || provider.Version() != 1 || provider.Proxies()[0].Name() != fmt.Sprint("actual-", name) {
			t.Fatal("successful shared observation did not preserve each real filtered owner", name)
		}
	}
	if ruleauthority.Current(original.token) {
		t.Fatal("actual new filtered provider tables retained old source")
	}
}

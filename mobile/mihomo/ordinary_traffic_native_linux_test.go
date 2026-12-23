//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"testing"
	"time"
)

// Run the same default-rule grant the ordinary setup screen saves. The fixed
// site and the download initially use the same exit, but only MATCH may adapt.
func TestOrdinaryTrafficDefaultRuleLearnsWithoutWebsiteRules(t *testing.T) {
	checkOrdinaryDownload(t, false)
}

func TestDailySelectionEarlierDownloadKeepsFixedExit(t *testing.T) {
	checkOrdinaryDownload(t, true)
}

func enterDailyNetwork(t *testing.T) bool {
	const child = "NETPILOT_ORDINARY_TRAFFIC_PARENT_NS"
	current, err := os.Readlink("/proc/self/ns/net")
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv(child) == "" {
		bin, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), "unshare", "-Urn", "sh", "-eu", "-c", `ip link set lo up
ip addr add 198.51.100.10/32 dev lo
ip addr add 198.51.100.20/32 dev lo
ip addr add 198.51.100.53/32 dev lo
exec "$@"`, "ordinary-traffic", bin, isolatedCasePattern(t.Name()), "-test.v", "-test.timeout=3m")
		cmd.Env = append(os.Environ(), child+"="+current)
		out, err := cmd.CombinedOutput()
		t.Logf("%s", out)
		if err != nil {
			t.Fatal(err)
		}
		return false
	}
	if current == os.Getenv(child) {
		t.Fatal("private network namespace required")
	}
	return true
}

func checkOrdinaryDownload(t *testing.T, earlier bool) {
	if !enterDailyNetwork(t) {
		return
	}

	rules, kind := "  - DOMAIN,proxy-only.example,Review\n  - MATCH,%s\n", "Match"
	if earlier {
		rules, kind = "  - DOMAIN,proxy-only.example,Review\n  - DOMAIN,download.example,Review\n  - MATCH,%s\n", "Domain"
	}
	l := newScopedRepeatedResourceLabWithRules(t, "proxy_to_direct", rules, 1)
	l.authorize(t, "proxy_to_direct")
	if len(l.grants.Slots) != 1 || l.grants.Slots[0].Record.Scope.Rule.Kind != kind {
		t.Fatal("unexpected permission for the selected rule", l.grants.Slots)
	}
	for _, id := range []string{"original-1", "original-2", "original-3"} {
		l.expect(t, "download.example", id, l.original, "ordinary")
	}
	l.trial = l.health(t).Trial
	if l.trial == nil {
		t.Fatal("completed slow downloads never offered a bounded candidate trial")
	}
	l.originalTrial = l.trial.Metadata()
	if l.originalTrial.MaxNewConnections != 3 {
		t.Fatal("unexpected trial budget")
	}
	for _, id := range []string{"direct-1", "direct-2", "direct-3"} {
		l.expect(t, "download.example", id, l.fast, "trial_candidate")
	}
	if l.health(t).TransferComparison == nil {
		t.Fatal("missing actual comparison")
	}
	l.expect(t, "download.example", "fast-after-comparison", l.fast, "ordinary")
	l.checkOther(t, "fixed-proxy-site")
	l.observedHost = "another.example"
	if earlier {
		id := "unselected-default"
		if r := l.complete(t, l.observedHost, id); r.Path != l.original || l.metadataByID[id].RouteScopedExecution != nil {
			t.Fatal("unselected default was changed")
		}
	} else {
		l.expect(t, l.observedHost, "second-site-no-direct-evidence", l.original, "ordinary")
	}
	// Verify the controlled site's direct-only failure independently of the
	// application. No probe permission or request is added to NetPilot.
	directClient := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: l.roots, ServerName: l.observedHost, MinVersion: tls.VersionTLS12},
	}}
	defer directClient.CloseIdleConnections()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://198.51.100.10/resource", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Host = l.observedHost
	response, err := directClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("direct control for the second site returned %d", response.StatusCode)
	}
	t.Log("second-site direct control returned HTTP 403; original proxy served verified content")
	l.checkPermission(t)
	lease := installedScopedEnhancements.Load().sessions[0].lease
	// Publish a different Android network context through its normal native
	// input while the original grant is still active. The physical link stays
	// inside the isolated namespace.
	operations.Lock()
	change := dnsCaptureInstall{ExpectedRuntimeToken: dnsRuntimeToken,
		ExpectedSystemDNSPublicationToken: dnsSystemDNSPublicationToken, Source: dnsCapture.source}
	operations.Unlock()
	change.Source.CaptureID = ""
	change.Source.AndroidNetworkGeneration++
	change.Source.NetworkContextID = fmt.Sprintf("dns-network-v1:%d:%d", change.Source.AndroidNetworkGeneration, change.Source.NetworkGeneration)
	change.Source.DNSContextID = fmt.Sprintf("%s:dns:%d", change.Source.NetworkContextID, change.Source.DNSEpoch)
	raw, err := json.Marshal(change)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = InstallDNSCaptureContextJSON(string(raw)); err != nil {
		t.Fatal(err)
	}
	checkOriginal := func(id string) {
		t.Helper()
		start := time.Now()
		conn, resp, meta, done := l.connect(t, "download.example", id, "/resource", 40*time.Second)
		body, err := io.ReadAll(io.LimitReader(resp.Body, int64(len(l.body)+1)))
		result := l.finish(t, "download.example", id, start, conn, resp, meta, done, body, err)
		if result.Path != l.original || meta.RouteScopedExecution != nil {
			t.Fatal(id, "reused a scoped decision or failed to restore the original exit")
		}
	}
	checkOriginal("network-changed-while-authorized")
	scopedUDPActualRevoke(t, l.f, lease)
	checkOriginal("after-disable")
	stored, err := l.f.service.ReadEnhancementGrants(t.Context(), l.f.profile.ID)
	if err != nil || len(stored.Slots) != 1 || string(stored.Slots[0].State) != "revoked" {
		t.Fatal("grant was not revoked", err)
	}
}

func TestDailyNodesOnlyOffersOneSelectedBackupAndStartsDirect(t *testing.T) {
	if !enterDailyNetwork(t) {
		return
	}
	const source = `proxies:
  - {name: local-proxy, type: http, server: 198.51.100.20, port: 3128}
  - {name: manual-spare, type: http, server: 198.51.100.20, port: 3200}
dns:
  enable: true
  ipv6: false
  nameserver: [udp://198.51.100.53:53]
  default-nameserver: [198.51.100.53]
`
	l := newScopedRepeatedResourceLabWithSource(t, "direct_to_proxy", "", 0, source)
	const chosen = "NetPilot · local-proxy"
	l.authorizeWithBackup(t, "direct_to_proxy", chosen)
	r := l.grants.Slots[0].Record
	if r.Scope.Rule.Kind != "Match" || r.Scope.Rule.OriginalAdapter != "DIRECT" || len(r.Permissions.OtherGroups) != 1 || r.Permissions.OtherGroups[0].Name != chosen {
		t.Fatal("unexpected light profile grant", r.Scope, r.Permissions.OtherGroups)
	}
	for _, id := range []string{"light-base-1", "light-base-2", "light-base-3"} {
		l.expect(t, "download.example", id, l.original, "ordinary")
	}
	l.trial = l.health(t).Trial
	if l.trial == nil {
		t.Fatal("missing backup trial")
	}
	l.originalTrial = l.trial.Metadata()
	l.expect(t, "download.example", "light-selected-backup", l.fast, "trial_candidate")
	l.checkPermission(t)
}

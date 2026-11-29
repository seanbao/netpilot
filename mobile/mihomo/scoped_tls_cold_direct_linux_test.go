//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

func TestScopedTLSColdRefusedPrimary(t *testing.T) {
	inScopedDirectNamespace(t, testScopedTLSColdRefusedPrimary)
}

func testScopedTLSColdRefusedPrimary(t *testing.T) {
	const host = "example.com"
	ip := netip.MustParseAddr("8.8.8.8") // Owned by lo inside this isolated namespace.
	body := bytes.Repeat([]byte("Find N6 cold HTTPS\n"), 8192)
	wantDigest := sha256.Sum256(body)
	var requests atomic.Int32
	origin := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Write(body)
	}))
	origin.Listener.Close()
	var err error
	origin.Listener, err = net.Listen("tcp4", net.JoinHostPort(ip.String(), "443"))
	if err != nil {
		t.Fatal(err)
	}
	origin.StartTLS()
	t.Cleanup(origin.Close)
	hosts := trie.New[resolver.HostValue]()
	if err := hosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{ip}}); err != nil {
		t.Fatal(err)
	}
	oldHosts := resolver.DefaultHosts
	resolver.DefaultHosts = resolver.NewHosts(hosts)
	t.Cleanup(func() { resolver.DefaultHosts = oldHosts })

	for _, tc := range []struct {
		name    string
		version uint16
		delay   time.Duration
	}{
		{"auto", 0, 0}, {"TLS12", tls.VersionTLS12, 0}, {"TLS13", tls.VersionTLS13, 0},
		{"deferred", 0, 750 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// New Core, grant, learner and registry for every first request.
			drainScopedTCPQueueForTest()
			yaml := strings.Replace(enhancementGrantNativeYAML, "  - MATCH,Review", "  - DOMAIN,example.com,Review\n  - MATCH,REJECT", 1)
			f := newEnhancementGrantNativeFixtureWithYAML(t, yaml)
			planning := scopedEnhancementDNSPlanning(t, f)
			scopedMigrationIngress(t)
			config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
			yes, no := true, false
			review, err := f.service.PreviewEnhancementGroupGrant(t.Context(), appservice.EnhancementGroupGrantReviewRequest{
				ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
				CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, GroupName: "Review",
				Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &yes, OtherGroupNames: []string{}, ProxyToDirect: &yes, DirectToProxy: &no, ActiveProbe: &no, Hedge: &yes},
			})
			if err != nil {
				t.Fatal(err)
			}
			scopedEnhancementIssue(t, f, review, 63301)
			core := scopedCollectionCore(t, f, planning)
			learner, err := f.service.PrepareRuntimeEnhancementTargetLearning(t.Context(), core)
			if err != nil {
				t.Fatal(err)
			}
			collection, err := PrepareScopedEnhancementExecutionCollection(t.Context(), core, ScopedEnhancementLearnerHealth(learner))
			if err != nil {
				t.Fatal(err)
			}
			if err := InstallScopedEnhancementExecutionCollection(t.Context(), collection, nil); err != nil {
				t.Fatal(err)
			}
			ingress, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			metadata := &C.Metadata{Type: C.INNER, NetWork: C.TCP, Host: host, DstIP: ip, DstPort: 443}
			done := make(chan struct{})
			go func() {
				defer close(done)
				if conn, err := ingress.Accept(); err == nil {
					tunnel.Tunnel.HandleTCPConn(conn, metadata)
				}
			}()
			t.Cleanup(func() { ingress.Close(); <-done })
			transport := origin.Client().Transport.(*http.Transport).Clone()
			transport.TLSClientConfig.MinVersion, transport.TLSClientConfig.MaxVersion = tc.version, tc.version
			transport.DisableKeepAlives = true
			transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
				conn, err := (&net.Dialer{}).DialContext(ctx, "tcp4", ingress.Addr().String())
				if err == nil && tc.delay > 0 {
					time.Sleep(tc.delay)
				}
				return conn, err
			}
			t.Cleanup(transport.CloseIdleConnections)
			client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
			before := requests.Load()
			response, err := client.Get("https://" + host + "/file")
			if err != nil {
				t.Fatal("first HTTPS request", err)
			}
			data, err := io.ReadAll(response.Body)
			response.Body.Close()
			<-done
			if err != nil || response.StatusCode != http.StatusOK || len(response.TLS.VerifiedChains) == 0 ||
				tc.version != 0 && response.TLS.Version != tc.version || sha256.Sum256(data) != wantDigest || requests.Load() != before+1 {
				t.Fatalf("download: HTTP %d, TLS %x, bytes %d, SHA-256 %x, requests %d, err %v", response.StatusCode, response.TLS.Version, len(data), sha256.Sum256(data), requests.Load()-before, err)
			}
			receipt := collection.private.set.sessions[0].lastTLSHelloRace.Load()
			if metadata.RouteSource != "netpilot" || metadata.RouteChangeReason != "fallback" {
				t.Fatalf("refused primary and completed DIRECT fallback reported source %q, reason %q", metadata.RouteSource, metadata.RouteChangeReason)
			}
			if metadata.RouteScopedExecution == nil || metadata.RoutePlanHedged || (receipt != nil) != (tc.delay == 0) {
				t.Fatalf("wrong path: winner %q, hedged %t, TLS transaction %t", metadata.RoutePlanWinnerAdapter, metadata.RoutePlanHedged, receipt != nil)
			}
			if receipt != nil {
				if metadata.RoutePlanWinnerAdapter != "DIRECT" || receipt.WinnerIdentity() != receipt.CandidateIdentities()[1] || receipt.Hedged() {
					t.Fatal("fast refusal must select the second actor without recording an overlapping dial")
				}
			} else {
				var refused, direct bool
				for _, row := range DrainScopedEnhancementTCPOutcomes(64) {
					facts := row.Facts()
					if facts.Kind == "adapter_error" && facts.ErrorKind == "connection_refused" {
						refused = true
					}
					if facts.Kind == "transport_closed" && containsHTTP502DirectChain(facts.AdapterChain, "DIRECT") &&
						facts.Selection != nil && facts.Selection.ActualAttemptLane == "ordered_prebusiness_fallback" {
						direct = true
					}
				}
				if !refused || !direct {
					t.Fatalf("delayed TLS serial observations: primary refused %t, DIRECT fallback %t", refused, direct)
				}
			}
		})
	}
}

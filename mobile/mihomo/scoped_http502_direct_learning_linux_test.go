//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"bufio"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/resolver"
	nativeconfig "github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	nativeDNS "github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/tunnel"
	D "github.com/miekg/dns"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

// The public-unicast test destination is an actual local socket ONLY inside a
// separate user/network namespace. No host route or public endpoint changes,
// destination-guard bypass, custom fake dialer or manufactured authority.
func TestScopedHTTP502DirectActualColdFailureACKAndWarmLearning(t *testing.T) {
	inScopedDirectNamespace(t, runScopedHTTP502DirectActual)
}

func TestScopedTCPUnreachableAndResetLearnDirect(t *testing.T) {
	for _, kind := range []string{"network_unreachable", "connection_reset"} {
		t.Run(kind, func(t *testing.T) {
			inScopedDirectNamespace(t, func(t *testing.T) {
				runScopedTCPFailureDirectActual(t, kind, nil, nil)
			})
		})
	}
}

func inScopedDirectNamespace(t *testing.T, run func(*testing.T)) {
	t.Helper()
	inScopedDirectNamespaceFor(t, time.Minute, run)
}

func inScopedDirectNamespaceFor(t *testing.T, limit time.Duration, run func(*testing.T)) {
	t.Helper()
	const parentKey = "NETPILOT_SCOPED_DIRECT_PARENT_NS"
	if parent := os.Getenv(parentKey); parent != "" {
		current, err := os.Readlink("/proc/self/ns/net")
		if err != nil || current == parent {
			t.Fatal("actual isolated child network namespace required", err)
		}
		run(t)
		return
	}
	parent, err := os.Readlink("/proc/self/ns/net")
	if err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), limit+30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "unshare", "-Urn", "sh", "-eu", "-c", `ip link set lo up
ip addr add 8.8.8.8/32 dev lo
exec "$@"`, "scoped-direct", executable, isolatedCasePattern(t.Name()), "-test.v", "-test.timeout="+limit.String())
	cmd.Env = append(os.Environ(), parentKey+"="+parent)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("isolated DIRECT child: %v\n%s", err, output)
	}
	t.Logf("%s", output)
}

func runScopedHTTP502DirectActual(t *testing.T) {
	runScopedHTTP502DirectActualWithHook(t, nil, nil)
}

// Test-only hook after genuine consent/native installation, before any actual
// request. The baseline nil hook preserves every original transport assertion.
func runScopedHTTP502DirectActualWithHook(t *testing.T, beforeRequest func(*testing.T, *ScopedEnhancementExecution), afterColdRequest func(*testing.T)) {
	runScopedTCPFailureDirectActual(t, "proxy_connect_rejected", beforeRequest, afterColdRequest)
}

func runScopedTCPFailureDirectActual(t *testing.T, failureKind string, beforeRequest func(*testing.T, *ScopedEnhancementExecution), afterColdRequest func(*testing.T)) {
	interfaces, err := net.Interfaces()
	if err != nil || len(interfaces) != 1 || interfaces[0].Name != "lo" {
		t.Fatal("isolated child must expose only loopback", err)
	}
	drainScopedTCPQueueForTest()
	const host = "http502-direct.example"
	const destination = "8.8.8.8"
	body := []byte("actual HTTP502 original rejection and DIRECT complete response\n")
	var proxyCount, originCount atomic.Int64

	dnsPacket, err := net.ListenPacket("udp4", destination+":53")
	if err != nil {
		t.Fatal("actual isolated DNS bind", err)
	}
	dnsServer := &D.Server{PacketConn: dnsPacket, Handler: D.HandlerFunc(func(w D.ResponseWriter, q *D.Msg) {
		r := new(D.Msg)
		r.SetReply(q)
		for _, question := range q.Question {
			if question.Qtype == D.TypeA && question.Name == host+"." {
				r.Answer = append(r.Answer, &D.A{Hdr: D.RR_Header{Name: question.Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}, A: net.ParseIP(destination)})
			}
		}
		_ = w.WriteMsg(r)
	})}
	go func() { _ = dnsServer.ActivateAndServe() }()
	t.Cleanup(func() { _ = dnsServer.Shutdown() })

	originListener, err := net.Listen("tcp4", destination+":0")
	if err != nil {
		t.Fatal("actual isolated public-unicast origin", err)
	}
	port := uint16(originListener.Addr().(*net.TCPAddr).Port)
	origin := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/fixture" || r.Host != host {
			http.Error(w, "undeclared business", http.StatusBadRequest)
			return
		}
		originCount.Add(1)
		w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		_, _ = w.Write(body)
	})}
	go func() { _ = origin.Serve(originListener) }()
	t.Cleanup(func() { _ = origin.Close() })
	literalAuthority := net.JoinHostPort(destination, fmt.Sprint(port))
	domainAuthority := net.JoinHostPort(host, fmt.Sprint(port))
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.Host != literalAuthority && r.Host != domainAuthority {
			http.Error(w, "undeclared CONNECT", http.StatusForbidden)
			return
		}
		proxyCount.Add(1)
		if failureKind == "connection_reset" {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				_ = conn.(*net.TCPConn).SetLinger(0)
				_ = conn.Close()
			}
			return
		}
		w.Header().Set("Content-Length", "0")
		w.Header().Set("Connection", "close")
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(proxy.Close)
	proxyAddress := netip.MustParseAddrPort(proxy.Listener.Addr().String())
	wantProxyRequests := int64(1)
	if failureKind == "network_unreachable" {
		// This namespace has only loopback and no route to this proxy.
		proxyAddress = netip.AddrPortFrom(netip.MustParseAddr("198.51.100.70"), proxyAddress.Port())
		wantProxyRequests = 0
	}
	yaml := fmt.Sprintf(`mode: rule
dns:
  enable: true
  nameserver: [udp://8.8.8.8:53]
  default-nameserver: [8.8.8.8]
proxies:
  - {name: local-proxy, type: http, server: '%s', port: %d}
proxy-groups:
  - {name: Inner, type: select, proxies: [local-proxy]}
  - {name: Review, type: select, proxies: [Inner]}
rules:
  - DOMAIN,%s,local-proxy
  - MATCH,REJECT
`, proxyAddress.Addr(), proxyAddress.Port(), host)
	parsed, err := nativeconfig.Parse([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	dns := nativeDNS.NewResolver(nativeDNS.Config{Main: parsed.DNS.NameServer, Default: parsed.DNS.DefaultNameserver})
	oldResolver, oldDirect := resolver.DefaultResolver, resolver.DirectHostResolver
	resolver.DefaultResolver, resolver.DirectHostResolver = dns.Resolver, dns.Resolver
	t.Cleanup(func() {
		dns.ResetConnection()
		resolver.DefaultResolver, resolver.DirectHostResolver = oldResolver, oldDirect
		for _, p := range parsed.Proxies {
			_ = p.Close()
		}
	})
	f := newEnhancementGrantNativeFixtureWithYAMLStrategy(t, yaml, "RUNTIME_STRATEGY_BALANCED")
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	yes, no := true, false
	review, err := f.service.PreviewEnhancementRuleGrant(t.Context(), appservice.EnhancementRuleGrantReviewRequest{ProfileID: f.profile.ID,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, BindingOrdinal: 0,
		Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &no, OtherGroupNames: []string{}, DirectToProxy: &no, ProxyToDirect: &yes, ActiveProbe: &no, Hedge: &no}})
	if err != nil {
		t.Fatal("normal independent proxy-to-DIRECT rule review", err)
	}
	grant := scopedEnhancementIssue(t, f, review, 61194)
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
	if beforeRequest != nil {
		set := installedScopedEnhancements.Load()
		if set == nil || len(set.sessions) != 1 {
			t.Fatal("genuine installed single scoped session required")
		}
		beforeRequest(t, set.sessions[0])
	}
	source := ruleauthority.Read()
	dropped := scopedTCPOutcomeQueue.dropped.Load()
	got, metadata, err := scopedHTTP502DirectExchange(host, port)
	if err != nil || metadata.RouteScopedExecution == nil || sha256.Sum256(got) != sha256.Sum256(body) || proxyCount.Load() != wantProxyRequests || originCount.Load() != 1 {
		t.Fatal("expected failed proxy then full DIRECT response", failureKind, err, len(got), proxyCount.Load(), originCount.Load())
	}
	if metadata.RouteSource != "netpilot" || metadata.RouteChangeReason != "fallback" ||
		metadata.RouteOriginalAdapter != "local-proxy" || metadata.RouteGrantSHA256 != grant.Binding().RecordSHA256 {
		t.Fatal("502 to DIRECT did not retain the executed grant and fallback", metadata.RouteSource, metadata.RouteChangeReason)
	}
	if afterColdRequest != nil {
		afterColdRequest(t)
	}
	rows := DrainScopedEnhancementTCPOutcomes(64)
	var rejected, closed *ScopedEnhancementTCPOutcome
	for _, w := range rows {
		value, ok := w.(*ScopedEnhancementTCPOutcome)
		if !ok {
			t.Fatal("foreign outcome type")
		}
		facts := value.Facts()
		if facts.Kind == "adapter_error" {
			if rejected != nil {
				t.Fatal("multiple original error observations")
			}
			rejected = value
		}
		if facts.Kind == "transport_closed" {
			if closed != nil {
				t.Fatal("multiple cold terminal observations")
			}
			closed = value
		}
	}
	if rejected == nil || closed == nil {
		t.Fatal("original typed failure or real DIRECT terminal missing", len(rows), rejected != nil, closed != nil)
	}
	bad, good := rejected.Facts(), closed.Facts()
	if bad.ErrorKind != failureKind || bad.Flow != nil || bad.UploadBytes != 0 || bad.DownloadBytes != 0 || bad.Selection == nil || bad.Selection.RankBasis != "original_rule_preferred" || bad.Selection.ActualAttemptLane != "rank_selected" || bad.Selection.SelectedCandidateIdentity != bad.CandidateIdentity ||
		good.Flow == nil || good.AttemptID == bad.AttemptID || good.CandidateIdentity == bad.CandidateIdentity || good.UploadBytes == 0 || good.DownloadBytes < uint64(len(body)) || good.Selection == nil || good.Selection.ActualAttemptLane != "ordered_prebusiness_fallback" || good.Selection.SelectedCandidateIdentity != bad.CandidateIdentity || !containsHTTP502DirectChain(good.AdapterChain, "DIRECT") || !rejected.TargetObservationPending() {
		t.Fatal("actual cold receipt/rank/transport custody mismatch", bad.ErrorKind, failureKind)
	}
	result, err := learner.Ingest(t.Context(), rows)
	if err != nil || result.Accepted != len(rows) || result.Ignored != 0 || rejected.TargetObservationPending() || !good.Flow.TerminalSettled() {
		t.Fatal("actual cold durable error ACK or terminal settlement missing", result, err, rejected.TargetObservationPending(), good.Flow.TerminalSettled())
	}
	query := bad.Query
	read, err := f.service.ReadRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{ProfileID: f.profile.ID, Target: &query.Target.Identity, NowUnixMS: time.Now().UnixMilli()})
	if err != nil || len(read.Entries) != 1 {
		t.Fatal("actual cold read model", err, len(read.Entries))
	}
	entry := read.Entries[0]
	failureCount, errorAdoptions, closedAdoptions := 0, 0, 0
	for _, record := range entry.Evidence.Records {
		if record.Key.Level == routing.TargetEvidenceDial {
			failureCount += int(record.Summary.FailureCount)
		}
	}
	if entry.Transfer == nil {
		t.Fatal("actual adoption sidecar missing")
	}
	for _, adoption := range entry.Transfer.Adoptions {
		if adoption.AttemptID == bad.AttemptID && adoption.Stage == "adapter_error" {
			errorAdoptions++
		}
		if adoption.AttemptID == good.AttemptID && adoption.Stage == "transport_closed" {
			closedAdoptions++
		}
	}
	if failureCount != 1 || errorAdoptions != 1 || closedAdoptions != 1 {
		t.Fatal("original failure event/adoption and DIRECT closed must both persist", failureCount, errorAdoptions, closedAdoptions)
	}
	got, metadata, err = scopedHTTP502DirectExchange(host, port)
	if err != nil || metadata.RouteScopedExecution == nil || sha256.Sum256(got) != sha256.Sum256(body) || proxyCount.Load() != wantProxyRequests || originCount.Load() != 2 {
		t.Fatal("independent hot DIRECT full body touched original proxy", err, len(got), proxyCount.Load(), originCount.Load())
	}
	if metadata.RouteSource != "netpilot" || metadata.RouteGrantSHA256 != grant.Binding().RecordSHA256 {
		t.Fatal("warm DIRECT selection lost the executed grant", metadata.RouteSource)
	}
	hot := DrainScopedEnhancementTCPOutcomes(64)
	hotClosed := 0
	for _, w := range hot {
		facts := w.Facts()
		if facts.Kind == "adapter_error" {
			t.Fatal("hot request repeated original failed proxy")
		}
		if facts.Kind == "transport_closed" {
			hotClosed++
			if facts.AttemptID == good.AttemptID || facts.CandidateIdentity != good.CandidateIdentity || facts.Selection == nil || facts.Selection.ActualAttemptLane != "rank_selected" || facts.Selection.SelectedCandidateIdentity != facts.CandidateIdentity || facts.Selection.RankBasis == "original_rule_preferred" || facts.Selection.TrialIdentitySHA256 != "" || facts.Selection.ComparisonIdentitySHA256 != "" {
				t.Fatal("hot complete terminal is not actual new learned DIRECT selection")
			}
		}
	}
	if hotClosed != 1 {
		t.Fatal("hot original complete terminal count", hotClosed)
	}
	if result, err := learner.Ingest(t.Context(), hot); err != nil || result.Accepted != len(hot) || result.Ignored != 0 {
		t.Fatal("hot real terminal persistence", result, err)
	}
	if ruleauthority.Read() != source || f.outer.Now() != "Inner" || f.inner.Now() != "local-proxy" || scopedTCPOutcomeQueue.dropped.Load() != dropped {
		t.Fatal("actual test changed native original/source or dropped observations")
	}
	t.Logf("original proxy failure %s; cold fallback and independent warm DIRECT request both returned the full body", bad.ErrorKind)
}

func containsHTTP502DirectChain(chain []string, want string) bool {
	for _, value := range chain {
		if value == want {
			return true
		}
	}
	return false
}

func scopedHTTP502DirectExchange(host string, port uint16) ([]byte, *C.Metadata, error) {
	client, ingress := net.Pipe()
	metadata := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSNormal, Host: host, DstIP: netip.MustParseAddr("8.8.8.8"), DstPort: port, SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 32197}
	done := make(chan struct{})
	go func() { tunnel.Tunnel.HandleTCPConn(ingress, metadata); close(done) }()
	_ = client.SetDeadline(time.Now().Add(4 * time.Second))
	_, err := fmt.Fprintf(client, "GET /fixture HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", host)
	var body []byte
	if err == nil {
		response, readErr := http.ReadResponse(bufio.NewReader(client), nil)
		err = readErr
		if err == nil {
			body, err = io.ReadAll(io.LimitReader(response.Body, 4096))
			_ = response.Body.Close()
			if response.StatusCode != http.StatusOK {
				err = fmt.Errorf("controlled response status %d", response.StatusCode)
			}
		}
	}
	_ = client.Close()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		return body, metadata, fmt.Errorf("actual Native ingress did not settle")
	}
	if err == nil && (!reflect.DeepEqual(metadata.DstIP, netip.MustParseAddr("8.8.8.8")) || strings.TrimSpace(metadata.Host) != host) {
		err = fmt.Errorf("original fixed destination provenance changed")
	}
	return body, metadata, err
}

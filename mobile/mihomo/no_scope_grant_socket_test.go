package mihomo

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	nativeconfig "github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	nativeDNS "github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/tunnel"
	D "github.com/miekg/dns"
	"github.com/seanbao/netpilot/internal/routing"
)

// Exercise ordinary TCP ingress and real native outbound sockets. A real
// loopback DNS fixture resolves the reserved test domains only at dial time,
// after the rule/selector boundary; no destination IP or resolution is forged.
// This is L2 host proof, not an Android TUN or granted optimization benchmark.
func TestNoScopeGrantNativeOrdinaryTCPSocketsPreserveOriginalAndManualExit(t *testing.T) {
	for _, selectedMember := range []string{"local-proxy", "DIRECT"} {
		t.Run(selectedMember, func(t *testing.T) {
			body := bytes.Repeat([]byte("no-scope-grant-complete-body\n"), 4096)
			wantSHA := sha256.Sum256(body)
			var originRequests, originBytes, proxyConnects, dnsQueries atomic.Int64
			origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				originRequests.Add(1)
				w.Header().Set("Content-Length", strconv.Itoa(len(body)))
				w.Header().Set("Connection", "close")
				n, err := w.Write(body)
				originBytes.Add(int64(n))
				if err != nil || n != len(body) {
					t.Errorf("origin complete body: bytes=%d err=%v", n, err)
				}
			}))
			t.Cleanup(origin.Close)
			_, originPort, err := net.SplitHostPort(origin.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodConnect {
					http.Error(w, "CONNECT required", http.StatusMethodNotAllowed)
					return
				}
				host, port, err := net.SplitHostPort(r.Host)
				if err != nil || port != originPort || host != "select.example" {
					http.Error(w, "fixture destination denied", http.StatusForbidden)
					return
				}
				upstream, err := net.DialTimeout("tcp", origin.Listener.Addr().String(), time.Second)
				if err != nil {
					http.Error(w, "fixture origin unavailable", http.StatusBadGateway)
					return
				}
				defer upstream.Close()
				client, buffered, err := w.(http.Hijacker).Hijack()
				if err != nil {
					return
				}
				defer client.Close()
				_ = client.SetDeadline(time.Now().Add(5 * time.Second))
				_ = upstream.SetDeadline(time.Now().Add(5 * time.Second))
				proxyConnects.Add(1)
				_, _ = buffered.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
				_ = buffered.Flush()
				done := make(chan struct{})
				go func() { _, _ = io.Copy(upstream, buffered); close(done) }()
				_, _ = io.Copy(client, upstream)
				_ = client.Close()
				_ = upstream.Close()
				<-done
			}))
			t.Cleanup(proxy.Close)
			_, proxyPort, err := net.SplitHostPort(proxy.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			broken, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			_, brokenPort, _ := net.SplitHostPort(broken.Addr().String())
			_ = broken.Close()
			dnsAddress := noScopeGrantLoopbackDNS(t, &dnsQueries)
			sourceYAML := fmt.Sprintf(`mode: rule
dns:
  enable: true
  nameserver: [%s]
  default-nameserver: [%s]
proxies:
  - name: local-proxy
    type: http
    server: 127.0.0.1
    port: %s
  - name: broken-node
    type: http
    server: 127.0.0.1
    port: %s
proxy-groups:
  - name: AUTO
    type: select
    proxies: [local-proxy, DIRECT]
rules:
  - DOMAIN,direct.example,DIRECT
  - DOMAIN,node.example,broken-node
  - DOMAIN,select.example,AUTO
  - MATCH,REJECT
`, dnsAddress, dnsAddress, proxyPort, brokenPort)
			parsed, err := nativeconfig.Parse([]byte(sourceYAML))
			if err != nil {
				t.Fatal(err)
			}
			previousHosts, previousSystemHosts := resolver.DefaultHosts, resolver.UseSystemHosts
			previousResolver, previousDirect, previousProxy := resolver.DefaultResolver, resolver.DirectHostResolver, resolver.ProxyServerHostResolver
			resolver.DefaultHosts, resolver.UseSystemHosts = resolver.NewHosts(trie.New[resolver.HostValue]()), false
			dns := nativeDNS.NewResolver(nativeDNS.Config{Main: parsed.DNS.NameServer, Default: parsed.DNS.DefaultNameserver})
			resolver.DefaultResolver, resolver.DirectHostResolver, resolver.ProxyServerHostResolver = dns.Resolver, dns.Resolver, dns.Resolver
			t.Cleanup(func() {
				dns.ResetConnection()
				resolver.DefaultHosts, resolver.UseSystemHosts = previousHosts, previousSystemHosts
				resolver.DefaultResolver, resolver.DirectHostResolver, resolver.ProxyServerHostResolver = previousResolver, previousDirect, previousProxy
			})
			snapshot, _ := noScopeGrantPipelineFixtureWithYAML(t, sourceYAML, selectedMember)
			oldStatus := tunnel.Status()
			tunnel.OnInnerLoading()
			tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
			t.Cleanup(func() {
				tunnel.ClearRouteResolutionSelector()
				if oldStatus == tunnel.Running {
					tunnel.OnRunning()
				} else if oldStatus == tunnel.Inner {
					tunnel.OnInnerLoading()
				} else {
					tunnel.OnSuspend()
				}
			})
			observations := make(chan tunnel.RouteAttemptObservation, 64)
			selections := make(chan tunnel.RouteSelectionDiagnosticResult, 8)
			var droppedObservations atomic.Int64
			t.Cleanup(tunnel.SetRouteSelectionDiagnosticObserver(func(e tunnel.RouteSelectionDiagnosticResult) {
				select {
				case selections <- e:
				default:
					droppedObservations.Add(1)
				}
			}))
			if err := tunnel.SetRouteAttemptObserver(func(e tunnel.RouteAttemptObservation) {
				select {
				case observations <- e:
				default:
					droppedObservations.Add(1)
				}
			}); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = tunnel.SetRouteAttemptObserver(routeAttemptObservations.offer) })
			port, _ := strconv.ParseUint(originPort, 10, 16)
			request := func(host, original, actual string, succeeds bool) {
				t.Helper()
				client, ingress := net.Pipe()
				metadata := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: host, DstPort: uint16(port), SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 32001}
				done := make(chan struct{})
				go func() { tunnel.Tunnel.HandleTCPConn(ingress, metadata); close(done) }()
				_ = client.SetDeadline(time.Now().Add(5 * time.Second))
				_, writeErr := fmt.Fprintf(client, "GET /fixture HTTP/1.1\r\nHost: %s:%s\r\nConnection: close\r\n\r\n", host, originPort)
				response, readErr := http.ReadResponse(bufio.NewReader(client), nil)
				var received []byte
				if readErr == nil {
					received, readErr = io.ReadAll(io.LimitReader(response.Body, int64(len(body)+1)))
					_ = response.Body.Close()
				}
				_ = client.Close()
				select {
				case <-done:
				case <-time.After(6 * time.Second):
					t.Fatal("ordinary native ingress did not settle")
				}
				if succeeds {
					if writeErr != nil || readErr != nil || response.StatusCode != http.StatusOK || len(received) != len(body) || sha256.Sum256(received) != wantSHA || response.ContentLength != int64(len(body)) {
						t.Fatalf("complete HTTP body for %s: write=%v read=%v response=%+v len=%d", host, writeErr, readErr, response, len(received))
					}
				} else if readErr == nil || len(received) != 0 {
					t.Fatalf("broken original node unexpectedly delivered body: %v %d", readErr, len(received))
				}
				if metadata.RouteOriginalAdapter != original || metadata.RoutePlanEnforced || metadata.RoutePlanApplied || metadata.RoutePlanHedged ||
					metadata.RoutePlanSecondaryAdapter != "" || len(metadata.RoutePlanFallbackAdapters) != 0 || metadata.RouteCatalogIdentitySHA256 != "" ||
					metadata.RouteOwnerEpoch != "" || metadata.RoutePlanIdentity != "" || metadata.RoutePlanGeneration != 0 ||
					metadata.RouteTargetScopeIdentity != "" || metadata.RouteTargetScopeEpoch != 0 || metadata.RouteTargetEpoch != 0 ||
					metadata.RouteAuthorityEpoch != snapshot.CatalogExecution.Source.NativeEpoch ||
					metadata.RouteAuthorityRuleRevision != snapshot.CatalogExecution.Source.RuleRevision || metadata.RouteAuthorityProxyRevision != snapshot.CatalogExecution.Source.ProxyRevision {
					t.Fatalf("ordinary execution borrowed automatic authority: %+v", metadata)
				}
				if len(selections) != 1 {
					t.Fatal("ordinary request lost its actual selector diagnostic", len(selections))
				}
				diagnostic := <-selections
				if diagnostic.EventKind != "selection_return" || diagnostic.Reason != "scope_grant_required" || diagnostic.PlanReason != "scope_grant_required" ||
					!diagnostic.OriginalRetained || diagnostic.SelectorScoped || diagnostic.MetadataScoped || diagnostic.RuleFingerprint != metadata.RouteRuleFingerprint ||
					diagnostic.RuleIndex != metadata.RouteRuleIndex || diagnostic.Source.NativeEpoch != snapshot.CatalogExecution.Source.NativeEpoch ||
					diagnostic.Source.RuleRevision != snapshot.CatalogExecution.Source.RuleRevision || diagnostic.Source.ProxyRevision != snapshot.CatalogExecution.Source.ProxyRevision {
					t.Fatalf("ungranted original request lost actual source/reason or acquired scoped authority: %+v", diagnostic)
				}
				var attempts []tunnel.RouteAttemptObservation
				for len(observations) > 0 {
					attempts = append(attempts, <-observations)
				}
				// Ordinary native retry may make up to ten attempts against the
				// same outlet. It is not authority to try another outlet.
				if droppedObservations.Load() != 0 || len(attempts) < 3 || len(attempts) > 30 || len(attempts)%3 != 0 || succeeds && len(attempts) != 3 {
					t.Fatalf("native dial observations=%d dropped=%d, want bounded complete native attempts", len(attempts), droppedObservations.Load())
				}
				seenAttempts := make(map[string]bool)
				for index, event := range attempts {
					stageIndex, firstIndex := index%3, index-index%3
					wantStage := []string{"started", "completed", "settled"}[stageIndex]
					if stageIndex == 0 {
						if event.AttemptID == "" || seenAttempts[event.AttemptID] {
							t.Fatalf("native retry lost distinct attempt identity: %+v", event)
						}
						seenAttempts[event.AttemptID] = true
					}
					wantActual := actual
					if stageIndex == 0 {
						wantActual = ""
					}
					if event.Stage != wantStage || event.AttemptID != attempts[firstIndex].AttemptID || event.OriginalAdapter != original || event.CandidateAdapter != original || event.ActualAdapter != wantActual || event.CatalogIdentitySHA256 != "" || event.OwnerEpoch != "" ||
						event.Host != host || event.DestinationPort != uint16(port) || event.Transport != "tcp" || event.TargetEpoch != 0 || event.TransferTrialIdentitySHA256 != "" ||
						event.PlanIdentity != "" || event.PlanGeneration != 0 || event.TargetScopeIdentity != "" || event.TargetScopeEpoch != 0 ||
						event.NativeEpoch != 0 || event.RuleRevision != "" || event.ProxyRevision != "" {
						t.Fatalf("native attempt escaped original outlet or source: %+v", event)
					}
					if stageIndex != 0 && (succeeds && event.DialOutcome != "returned_connection" || !succeeds && event.DialOutcome != "failed") {
						t.Fatalf("native returned-connection layer mismatched actual outcome: %+v", event)
					}
				}
				t.Logf("host=%s original=%s actual=%s full_body=%v body_bytes=%d expected_body_sha256=%x attempts=%d observations=%d", host, original, actual, succeeds, len(received), wantSHA, len(attempts)/3, len(attempts))
			}
			request("direct.example", "DIRECT", "DIRECT", true)
			if originRequests.Load() != 1 || originBytes.Load() != int64(len(body)) || proxyConnects.Load() != 0 {
				t.Fatal("DIRECT did not use only the loopback origin")
			}
			beforeDNS := dnsQueries.Load()
			request("node.example", "broken-node", "", false)
			if originRequests.Load() != 1 || originBytes.Load() != int64(len(body)) || proxyConnects.Load() != 0 || dnsQueries.Load() != beforeDNS {
				t.Fatal("broken node fell back to direct/proxy or performed destination DNS")
			}
			request("select.example", "AUTO", selectedMember, true)
			wantProxy := int64(0)
			if selectedMember == "local-proxy" {
				wantProxy = 1
			}
			if originRequests.Load() != 2 || originBytes.Load() != int64(len(body))*2 || proxyConnects.Load() != wantProxy || tunnel.Proxies()["AUTO"].Adapter().(*outboundgroup.Selector).Now() != selectedMember {
				t.Fatal("manual selected member/body/counters changed")
			}
			if snapshot.CatalogExecution.AutomaticRoutingState != routing.AutomaticRoutingMigrationRequired {
				t.Fatal("fixture gained a grant")
			}
			t.Logf("selected_member=%s origin_requests=%d origin_bytes=%d proxy_connects=%d dns_queries=%d dropped_observations=%d", selectedMember, originRequests.Load(), originBytes.Load(), proxyConnects.Load(), dnsQueries.Load(), droppedObservations.Load())
		})
	}
}

func noScopeGrantLoopbackDNS(t *testing.T, queries *atomic.Int64) string {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &D.Server{PacketConn: conn, Handler: D.HandlerFunc(func(w D.ResponseWriter, m *D.Msg) {
		queries.Add(1)
		response := new(D.Msg)
		response.SetReply(m)
		for _, q := range m.Question {
			host := strings.TrimSuffix(q.Name, ".")
			if host != "direct.example" && host != "node.example" && host != "select.example" {
				response.Rcode = D.RcodeNameError
				continue
			}
			if q.Qtype == D.TypeA {
				response.Answer = append(response.Answer, &D.A{Hdr: D.RR_Header{Name: q.Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 30}, A: net.IPv4(127, 0, 0, 1)})
			}
		}
		_ = w.WriteMsg(response)
	})}
	done := make(chan struct{})
	go func() { _ = server.ActivateAndServe(); close(done) }()
	t.Cleanup(func() { _ = server.Shutdown(); _ = conn.Close(); <-done })
	return conn.LocalAddr().String()
}

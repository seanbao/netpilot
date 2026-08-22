package tunnel_test

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/component/process"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	. "github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

func TestTCPCatalogLateHostsLocalKeepsMatchedOriginalWithoutAdaptiveAttempt(t *testing.T) {
	const host = "late-local.example"
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || r.URL.Path != "/original" {
			t.Errorf("original rule destination changed: %s %s", r.Host, r.URL.Path)
		}
		_, _ = io.WriteString(w, "original-local-body")
	}))
	defer origin.Close()
	var alternateCalls atomic.Int32
	alternate := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		alternateCalls.Add(1)
		http.Error(w, "must not explore this path for local service", http.StatusForbidden)
	}))
	defer alternate.Close()
	alternateAdapter, err := outbound.NewHttp(outbound.HttpOption{Name: "ALTERNATE", Server: "127.0.0.1", Port: alternate.Listener.Addr().(*net.TCPAddr).Port})
	if err != nil {
		t.Fatal(err)
	}
	oldProxies, oldProviders := Proxies(), Providers()
	oldRules, oldRuleProviders, oldMode, oldStatus, oldProcess := Rules(), RuleProviders(), Mode(), Status(), FindProcessMode()
	oldSniff := IsSniffing()
	oldMapper, oldHosts, oldSystemHosts := resolver.DefaultHostMapper, resolver.DefaultHosts, resolver.UseSystemHosts
	t.Cleanup(func() {
		ClearRouteResolutionSelector()
		ClearRouteAttemptObserver()
		UpdateRules(oldRules, nil, oldRuleProviders)
		UpdateProxies(oldProxies, oldProviders)
		SetMode(oldMode)
		switch oldStatus {
		case Running:
			OnRunning()
		case Inner:
			OnInnerLoading()
		default:
			OnSuspend()
		}
		SetFindProcessMode(oldProcess)
		SetSniffing(oldSniff)
		resolver.DefaultHostMapper, resolver.DefaultHosts, resolver.UseSystemHosts = oldMapper, oldHosts, oldSystemHosts
		statistic.DefaultManager.ResetRecentlyClosed()
	})
	UpdateProxies(map[string]C.Proxy{"DIRECT": adapter.NewProxy(outbound.NewDirect()), "ALTERNATE": adapter.NewProxy(alternateAdapter), "REJECT": adapter.NewProxy(outbound.NewReject())}, nil)
	UpdateRules([]C.Rule{RC.NewDomain(host, "DIRECT"), RC.NewMatch("REJECT")}, nil, nil)
	SetMode(Rule)
	OnRunning()
	SetFindProcessMode(process.FindProcessOff)
	SetSniffing(false)
	resolver.DefaultHostMapper = &dialIdentityMapper{evidence: resolver.HostMappingEvidence{Host: host, Source: "fake_ip", Confidence: "current_mapping", DestinationIsFakeIP: true}}
	resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
	resolver.UseSystemHosts = false
	var selected atomic.Int32
	SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
		selected.Add(1)
		if r.DestinationIP != "" || r.Host != host || r.OriginalAdapter != "DIRECT" {
			t.Errorf("expected exact DOMAIN match before address discovery: %+v", r)
		}
		// Model an address that only becomes known after rule/plan selection.
		// The actual TCP entry must then use its existing hosts pinning step.
		if err := resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{netip.MustParseAddr("127.0.0.1")}}); err != nil {
			t.Error(err)
		}
		return RouteResolutionSelection{Adapter: "ALTERNATE", SecondaryAdapter: "DIRECT", HedgeDelayMS: 2_000,
			Enforce: true, SnapshotGeneration: 7, ValidUntilUnixMS: time.Now().Add(time.Minute).UnixMilli(),
			PlanIdentitySHA256: "sha256:" + strings.Repeat("a", 64), CatalogIdentitySHA256: "sha256:" + strings.Repeat("b", 64), TemplateIdentitySHA256: "sha256:" + strings.Repeat("c", 64),
			RuleSpace: r.RuleSpace, RuleIndex: r.RuleIndex, RuleIndexKnown: true, NativeEpoch: r.AuthoritySource.NativeEpoch,
			RuleRevision: r.AuthoritySource.RuleRevision, ProxyRevision: r.AuthoritySource.ProxyRevision}
	})
	observed := make(chan RouteAttemptObservation, 32)
	if err := SetRouteAttemptObserver(func(e RouteAttemptObservation) { observed <- e }); err != nil {
		t.Fatal(err)
	}
	metadata := &C.Metadata{NetWork: C.TCP, Type: C.TUN, DstIP: netip.MustParseAddr("198.18.0.4"), DstPort: uint16(origin.Listener.Addr().(*net.TCPAddr).Port)}
	client, inbound := net.Pipe()
	defer client.Close()
	defer inbound.Close()
	_ = client.SetDeadline(time.Now().Add(5 * time.Second))
	done := make(chan struct{})
	go func() { Tunnel.HandleTCPConn(inbound, metadata); close(done) }()
	if _, err := fmt.Fprintf(client, "GET /original HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", host); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(client), nil)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if err != nil || response.StatusCode != http.StatusOK || string(body) != "original-local-body" {
		t.Fatalf("original local access failed: status=%d body=%q err=%v", response.StatusCode, body, err)
	}
	_ = client.Close()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("tunnel did not finish")
	}
	if selected.Load() != 1 || alternateCalls.Load() != 0 {
		t.Errorf("late local address triggered another match or an adaptive attempt: selections=%d alternate_calls=%d", selected.Load(), alternateCalls.Load())
	}
	if metadata.Host != host || metadata.RouteOriginalAdapter != "DIRECT" || metadata.DstIP.String() != "127.0.0.1" || metadata.RoutePlanApplied || metadata.RoutePlanHedged || metadata.RoutePlanGeneration != 0 || len(metadata.RoutePlanFailedAdapters) != 0 {
		t.Errorf("local original path retained adaptive choice or changed target: %+v", metadata)
	}
	for len(observed) > 0 {
		event := <-observed
		if event.CandidateAdapter != "DIRECT" || event.CatalogIdentitySHA256 != "" || event.PlanGeneration != 0 || event.FailureKind != "" {
			t.Errorf("guard decline became catalog learning/network failure: %+v", event)
		}
	}
}

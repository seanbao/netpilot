package dns_test

import (
	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/component/process"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/dns"
	RC "github.com/metacubex/mihomo/rules/common"
	"github.com/metacubex/mihomo/tunnel"
	D "github.com/miekg/dns"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type dnsObservationCapture struct {
	mu      sync.Mutex
	events  []resolver.DNSObservation
	changed chan struct{}
}

func captureDNSObservations(t *testing.T) *dnsObservationCapture {
	t.Helper()
	capture := &dnsObservationCapture{changed: make(chan struct{}, 1)}
	if err := resolver.SetDNSObserver(func(o resolver.DNSObservation) {
		capture.mu.Lock()
		capture.events = append(capture.events, o)
		capture.mu.Unlock()
		select {
		case capture.changed <- struct{}{}:
		default:
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(resolver.ClearDNSObserver)
	return capture
}
func (c *dnsObservationCapture) snapshot() []resolver.DNSObservation {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]resolver.DNSObservation(nil), c.events...)
}
func (c *dnsObservationCapture) wait(t *testing.T, predicate func(resolver.DNSObservation) bool) resolver.DNSObservation {
	t.Helper()
	timeout := time.NewTimer(3 * time.Second)
	defer timeout.Stop()
	for {
		for _, o := range c.snapshot() {
			if predicate(o) {
				return o
			}
		}
		select {
		case <-c.changed:
		case <-timeout.C:
			t.Fatalf("missing observed native result: %+v", c.snapshot())
		}
	}
}
func controlledObservedDNS(t *testing.T, handler D.HandlerFunc) *dns.Resolver {
	t.Helper()
	socket, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ready := make(chan struct{})
	done := make(chan error, 1)
	server := &D.Server{PacketConn: socket, Handler: handler, NotifyStartedFunc: func() { close(ready) }}
	go func() { done <- server.ActivateAndServe() }()
	<-ready
	t.Cleanup(func() {
		_ = server.Shutdown()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	return dns.NewResolver(dns.Config{Main: []dns.NameServer{{Net: "udp", Addr: socket.LocalAddr().String()}}}).Resolver
}

func TestDNSObservationNativeTCPPreMatchResolveBeforeSelectorFailureAndRecovery(t *testing.T) {
	capture := captureDNSObservations(t)
	var recovered, wire atomic.Int32
	r := controlledObservedDNS(t, func(w D.ResponseWriter, q *D.Msg) {
		wire.Add(1)
		reply := new(D.Msg)
		reply.SetReply(q)
		if recovered.Load() == 0 {
			reply.Rcode = D.RcodeNameError
		} else {
			reply.Answer = []D.RR{&D.A{Hdr: D.RR_Header{Name: q.Question[0].Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 0}, A: net.ParseIP("192.0.2.85")}}
		}
		_ = w.WriteMsg(reply)
	})
	oldResolver, oldHosts, oldSystemHosts, oldDisableIPv6 := resolver.DefaultResolver, resolver.DefaultHosts, resolver.UseSystemHosts, resolver.DisableIPv6
	oldMode, oldStatus, oldProcess := tunnel.Mode(), tunnel.Status(), tunnel.FindProcessMode()
	oldProxies, oldProviders, oldRules, oldRuleProviders := tunnel.Proxies(), tunnel.Providers(), tunnel.Rules(), tunnel.RuleProviders()
	resolver.DefaultResolver, resolver.DefaultHosts, resolver.UseSystemHosts, resolver.DisableIPv6 = r, resolver.NewHosts(trie.New[resolver.HostValue]()), false, true
	tunnel.UpdateProxies(map[string]C.Proxy{"REJECT": adapter.NewProxy(outbound.NewReject())}, nil)
	ipRule, err := RC.NewIPCIDR("192.0.2.0/24", "REJECT")
	if err != nil {
		t.Fatal(err)
	}
	tunnel.UpdateRules([]C.Rule{ipRule, RC.NewMatch("REJECT")}, nil, nil)
	tunnel.SetMode(tunnel.Rule)
	tunnel.SetFindProcessMode(process.FindProcessOff)
	tunnel.OnRunning()
	t.Cleanup(func() {
		tunnel.ClearRouteResolutionObserver()
		tunnel.UpdateProxies(oldProxies, oldProviders)
		tunnel.UpdateRules(oldRules, nil, oldRuleProviders)
		tunnel.SetMode(oldMode)
		tunnel.SetFindProcessMode(oldProcess)
		switch oldStatus {
		case tunnel.Running:
			tunnel.OnRunning()
		case tunnel.Inner:
			tunnel.OnInnerLoading()
		default:
			tunnel.OnSuspend()
		}
		resolver.DefaultResolver, resolver.DefaultHosts, resolver.UseSystemHosts, resolver.DisableIPv6 = oldResolver, oldHosts, oldSystemHosts, oldDisableIPv6
	})
	var selected atomic.Int32
	tunnel.SetRouteResolutionObserver(func(tunnel.RouteResolution) {
		found := false
		for _, o := range capture.snapshot() {
			if o.Phase == "pre_match_resolve" && o.Stage == "completed" {
				found = true
			}
		}
		if !found {
			t.Error("selector boundary reached without native pre-match DNS completion")
		}
		selected.Add(1)
	})
	connect := func() {
		local, peer := net.Pipe()
		defer local.Close()
		defer peer.Close()
		done := make(chan struct{})
		go func() {
			tunnel.Tunnel.HandleTCPConn(local, &C.Metadata{NetWork: C.TCP, Type: C.INNER, Host: "prematch.controlled.test", DstPort: 443})
			close(done)
		}()
		_ = peer.Close()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatal("native TCP preprocessing did not finish")
		}
	}
	connect()
	failure := capture.wait(t, func(o resolver.DNSObservation) bool {
		return o.Phase == "pre_match_resolve" && o.Stage == "completed" && o.FailureKind == "no_address"
	})
	dnsFailure := capture.wait(t, func(o resolver.DNSObservation) bool {
		return o.Phase == "dns_exchange" && o.Stage == "completed" && o.ParentOperationID == failure.OperationID
	})
	if dnsFailure.FailureKind != "rcode_name_error" || failure.HostSource != "explicit" || failure.HostConfidence != "observed" {
		t.Fatalf("native pre-match identity/rcode lost: %+v %+v", failure, dnsFailure)
	}
	recovered.Store(1)
	r.ClearCache()
	connect()
	success := capture.wait(t, func(o resolver.DNSObservation) bool {
		return o.Phase == "pre_match_resolve" && o.Stage == "completed" && o.Outcome == "resolved"
	})
	if success.CorrelationKey != failure.CorrelationKey || success.DestinationIP != "192.0.2.85" || selected.Load() != 2 || wire.Load() != 2 {
		t.Fatalf("native TCP recovery changed routing or repeated DNS: %+v selector=%d wire=%d", success, selected.Load(), wire.Load())
	}
}

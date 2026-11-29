package executor

import (
	"context"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/ca"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel"
	D "github.com/miekg/dns"
)

func bootstrapTestDNS(t *testing.T) (string, *atomic.Int32) {
	t.Helper()
	socket, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	calls := new(atomic.Int32)
	ready := make(chan struct{})
	server := &D.Server{PacketConn: socket, NotifyStartedFunc: func() { close(ready) }, Handler: D.HandlerFunc(func(w D.ResponseWriter, q *D.Msg) {
		calls.Add(1)
		m := new(D.Msg).SetReply(q)
		if question := q.Question[0]; question.Qtype == D.TypeA {
			m.Answer = []D.RR{&D.A{Hdr: D.RR_Header{Name: question.Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}, A: net.IPv4(127, 0, 0, 1)}}
		}
		_ = w.WriteMsg(m)
	})}
	go func() { _ = server.ActivateAndServe() }()
	<-ready
	t.Cleanup(func() { _ = server.Shutdown() })
	return socket.LocalAddr().String(), calls
}

func TestColdProviderUsesCandidateHostsDNSAndTrustBeforeRejection(t *testing.T) {
	if !isolatedCandidateHTTPProcess(t) {
		return
	}
	var served atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		served.Add(1)
		fmt.Fprint(w, "proxies: [{name: member, type: direct}]")
	}))
	defer server.Close()
	cert := server.Certificate()
	host := cert.DNSNames[0]
	url := strings.Replace(server.URL, "127.0.0.1", host, 1)
	var relayCalls atomic.Int32
	relay := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			http.Error(w, "expected CONNECT", http.StatusBadRequest)
			return
		}
		upstream, err := net.Dial("tcp", server.Listener.Addr().String())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer upstream.Close()
		client, buf, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer client.Close()
		relayCalls.Add(1)
		fmt.Fprint(buf, "HTTP/1.1 200 Connection Established\r\n\r\n")
		if err := buf.Flush(); err != nil {
			return
		}
		go func() { _, _ = io.Copy(upstream, buf); _ = upstream.Close() }()
		_, _ = io.Copy(client, upstream)
	}))
	defer relay.Close()
	live := config.DefaultRawConfig()
	live.Hosts = map[string]any{host: "127.0.0.2"}
	live.Rule = []string{"MATCH,REJECT"}
	cfg, err := config.ParseRawConfig(live)
	if err != nil {
		t.Fatal(err)
	}
	if err := ApplyConfig(cfg, false); err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"hosts", "nameserver", "default-nameserver", "direct-nameserver", "proxy-server-nameserver", "named-dns-proxy", "respect-rules"} {
		t.Run(role, func(t *testing.T) {
			ns, calls := bootstrapTestDNS(t)
			raw := config.DefaultRawConfig()
			raw.IPv6 = false
			raw.TLS.CustomTrustCert = []string{string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}))}
			raw.DNS.Enable = true
			raw.DNS.DefaultNameserver = []string{ns}
			raw.DNS.NameServer = []string{"rcode://refused"}
			raw.ProxyProvider = map[string]map[string]any{"remote": {"type": "http", "path": "./cold/" + role, "url": url}}
			var defaultCalls *atomic.Int32
			switch role {
			case "hosts":
				raw.Hosts = map[string]any{host: "127.0.0.1"}
			case "nameserver":
				raw.DNS.NameServer = []string{ns}
			case "default-nameserver":
				var bootstrap string
				bootstrap, defaultCalls = bootstrapTestDNS(t)
				raw.DNS.DefaultNameserver = []string{bootstrap}
				raw.DNS.NameServer = []string{strings.Replace(ns, "127.0.0.1", "upstream.example", 1)}
			case "direct-nameserver":
				raw.DNS.DirectNameServer = []string{ns}
			case "proxy-server-nameserver":
				raw.Proxy = []map[string]any{{"name": "relay", "type": "http", "tls": true, "sni": relay.Certificate().DNSNames[0], "server": "relay.example", "port": relay.Listener.Addr().(*net.TCPAddr).Port}}
				raw.DNS.ProxyServerNameserver = []string{ns}
				raw.ProxyProvider["remote"]["proxy"] = "relay"
			case "named-dns-proxy":
				raw.Proxy = []map[string]any{{"name": "dns-out", "type": "direct"}}
				raw.DNS.NameServer = []string{ns + "#dns-out"}
			case "respect-rules":
				raw.RuleProvider = map[string]map[string]any{"upstreams": {"type": "inline", "behavior": "ipcidr", "payload": []string{"127.0.0.0/8"}}}
				raw.Rule = []string{"RULE-SET,upstreams,DIRECT,no-resolve", "MATCH,REJECT"}
				raw.DNS.RespectRules = true
				raw.DNS.NameServer = []string{ns}
				raw.DNS.ProxyServerNameserver = []string{ns}
			}
			candidate, err := config.ParseRawConfig(raw)
			if err != nil {
				t.Fatal(err)
			}
			reject := errors.New("late rule rejection")
			candidate.RuleProviders["late"] = recordingRuleProvider{failingProvider{name: "late", err: reject}}
			token, roots, level := ruleauthority.Read(), ca.GetCertPool(), log.Level()
			liveResolver, liveProxy := resolver.DefaultResolver, tunnel.Proxies()["DIRECT"]
			before := served.Load()
			if err := ApplyConfig(candidate, false); !errors.Is(err, reject) {
				t.Fatalf("candidate failed before the late rejection: %v", err)
			}
			if served.Load() != before+1 || (role != "hosts") != (calls.Load() > 0) {
				t.Fatalf("HTTP count %d, DNS count %d", served.Load()-before, calls.Load())
			}
			if defaultCalls != nil && defaultCalls.Load() == 0 || role == "proxy-server-nameserver" && relayCalls.Load() != 1 {
				t.Fatal("provider skipped its configured bootstrap resolver or relay")
			}
			value, ok := resolver.DefaultHosts.Search(host, false)
			if !ok || value.IPs[0].String() != "127.0.0.2" || ca.GetCertPool() != roots || resolver.DefaultResolver != liveResolver || tunnel.Proxies()["DIRECT"] != liveProxy || !ruleauthority.Current(token) || log.Level() != level {
				t.Fatal("a rejected candidate changed the installed configuration")
			}
			if _, err := os.Stat(filepath.Join(C.Path.HomeDir(), "cold", role)); !os.IsNotExist(err) {
				t.Fatalf("published cold provider cache: %v", err)
			}
		})
	}
}

func TestProxyProviderDependencyWavesAndCycle(t *testing.T) {
	if !isolatedCandidateHTTPProcess(t) {
		return
	}
	var hits atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		fmt.Fprint(w, "proxies: [{name: wrong-route, type: direct}]")
	}))
	defer origin.Close()
	via := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "proxies: [{name: block, type: reject}]")
	}))
	defer via.Close()
	for _, cycle := range []bool{true, false} {
		raw := config.DefaultRawConfig()
		raw.ProxyProvider = map[string]map[string]any{
			"a": {"type": "http", "url": origin.URL, "proxy": "outer", "path": "./providers/a.yaml"},
			"b": {"type": "http", "url": via.URL, "path": "./providers/b.yaml"},
		}
		raw.ProxyGroup = []map[string]any{
			{"name": "outer", "type": "select", "proxies": []string{"inner"}},
			{"name": "inner", "type": "select", "use": []string{"b"}},
			{"name": "through-a", "type": "select", "use": []string{"a"}},
		}
		if cycle {
			raw.ProxyProvider["b"]["proxy"] = "through-a"
		}
		cfg, err := config.ParseRawConfig(raw)
		if err != nil {
			t.Fatal(err)
		}
		waves, err := providerWaves(cfg.Proxies, cfg.Providers)
		if cycle {
			if err == nil || !strings.Contains(err.Error(), "cycle") {
				t.Fatal("undetected dependency cycle", err)
			}
			err = PrepareConfig(t.Context(), cfg)
			if err == nil || !strings.Contains(err.Error(), "cycle") {
				t.Fatal(err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		indices := map[string]int{}
		for i, w := range waves {
			for name := range w {
				indices[name] = i
			}
		}
		if indices["a"] <= indices["b"] {
			t.Fatal("dependent is in the wrong wave", indices)
		}
		err = PrepareConfig(t.Context(), cfg)
		if err == nil || !strings.Contains(err.Error(), `initial provider "a"`) || cfg.Providers["b"].Count() != 1 || hits.Load() != 0 {
			t.Fatalf("dependent bypassed the loaded rejecting proxy: err=%v origin=%d", err, hits.Load())
		}
	}
}

type gatedInitialProvider struct {
	failingProvider
	entered chan<- struct{}
	release <-chan struct{}
}

func (p gatedInitialProvider) Initial() error {
	p.entered <- struct{}{}
	<-p.release
	return nil
}

func TestProviderInitialConcurrencyBound(t *testing.T) {
	providers := map[string]gatedInitialProvider{}
	entered, release := make(chan struct{}, 16), make(chan struct{})
	for i := 0; i < 16; i++ {
		name := fmt.Sprint(i)
		providers[name] = gatedInitialProvider{failingProvider{name: name}, entered, release}
	}
	done := make(chan error, 1)
	go func() { done <- loadProvider(context.Background(), providers) }()
	defer close(release)
	if concurrentCount < 1 || concurrentCount > 6 {
		t.Fatalf("provider concurrency %d", concurrentCount)
	}
	for i := 0; i < concurrentCount; i++ {
		select {
		case <-entered:
		case <-time.After(time.Second):
			t.Fatal("worker did not enter")
		}
	}
	select {
	case <-entered:
		t.Fatal("provider concurrency exceeded cap")
	case <-time.After(25 * time.Millisecond):
	}
	for range providers {
		release <- struct{}{}
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

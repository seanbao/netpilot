//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/ca"
	"github.com/metacubex/mihomo/component/fakeip"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	nativeconfig "github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	dns "github.com/metacubex/mihomo/dns"
	D "github.com/miekg/dns"
)

// The isolated test namespace owns both the proxy and an HTTPS DNS
// server. No public resolver, external endpoint or system trust change.
type backgroundMappingLab struct {
	pool                 *fakeip.Pool
	questions, redirects atomic.Int32
}

func installBackgroundMappingLab(t *testing.T, name, host string) *backgroundMappingLab {
	t.Helper()
	prefix := "198.18.0.0/16"
	if name == "mapped-custom-pool" {
		// A custom range can look public. No address within that range
		// should be usable as a real peer, even later in an answer.
		prefix = "11.11.0.0/16"
	}
	pool, err := fakeip.New(fakeip.Options{IPNet: netip.MustParsePrefix(prefix), Size: 16})
	if err != nil {
		t.Fatal(err)
	}
	lab := &backgroundMappingLab{pool: pool}
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/dns-query" {
			lab.redirects.Add(1)
			http.Error(w, "unexpected request", 400)
			return
		}
		lab.questions.Add(1)
		raw, err := base64.RawURLEncoding.DecodeString(r.URL.Query().Get("dns"))
		q := new(D.Msg)
		if err != nil || q.Unpack(raw) != nil || len(q.Question) != 1 || q.Question[0].Name != D.Fqdn(host) || q.Question[0].Qtype != D.TypeA || r.Method != "GET" || r.Header.Get("X-User") != "" || r.Header.Get("Cookie") != "" {
			t.Error("unexpected DNS question or user bytes")
			http.Error(w, "bad question", 400)
			return
		}
		switch name {
		case "mapped-bounce":
			http.Redirect(w, r, "/redirect", 302)
			return
		case "mapped-stall":
			select {
			case <-r.Context().Done():
				return
			case <-time.After(1500 * time.Millisecond):
			}
		case "mapped-oversize":
			w.Write(make([]byte, 20<<10))
			return
		}
		msg := new(D.Msg)
		msg.SetReply(q)
		ttl := uint32(45)
		ip := net.IPv4(8, 8, 8, 8)
		switch name {
		case "mapped-private":
			ip = net.IPv4(10, 10, 10, 10)
		case "mapped-virtual":
			ip = net.IPv4(198, 18, 0, 8)
		case "mapped-zero":
			ttl = 0
		case "mapped-wrong":
			msg.Question[0].Name = "another.example."
		case "mapped-expired":
			ttl = 1
		}
		msg.Answer = []D.RR{&D.A{Hdr: D.RR_Header{Name: msg.Question[0].Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: ttl}, A: ip}}
		if name == "mapped-mixed" {
			msg.Answer = append(msg.Answer, &D.A{Hdr: *msg.Answer[0].Header(), A: net.IPv4(192, 168, 1, 8)})
		}
		if name == "mapped-custom-pool" {
			msg.Answer = append(msg.Answer, &D.A{Hdr: *msg.Answer[0].Header(), A: net.IPv4(11, 11, 0, 9)})
		}
		data, _ := msg.Pack()
		w.Header().Set("Content-Type", "application/dns-message")
		_, _ = w.Write(data)
	}))
	t.Cleanup(upstream.Close)
	if name != "mapped-untrusted" {
		if err := ca.AddCertificate(string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: upstream.Certificate().Raw}))); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(ca.ResetCertificate)
	}
	ns := dns.NameServer{Net: "https", Addr: upstream.URL + "/dns-query", ProxyName: "DIRECT"}
	if name == "mapped-unsupported" {
		ns.Params = map[string]string{"skip-cert-verify": "true"}
	}
	serverConfig := dns.Config{DirectServer: []dns.NameServer{ns, ns}}
	if name == "mapped-profile" {
		// Use the actual YAML compiler, a named HTTPS server and a
		// DIRECT override, with both endpoints on isolated loopback.
		oldHosts := resolver.DefaultHosts
		resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
		t.Cleanup(func() { resolver.DefaultHosts = oldHosts })
		if err := resolver.DefaultHosts.Insert("example.com", resolver.HostValue{IPs: []netip.Addr{netip.MustParseAddr("127.0.0.1")}}); err != nil {
			t.Fatal(err)
		}
		addr := fmt.Sprintf("https://example.com:%d/dns-query#DIRECT", upstream.Listener.Addr().(*net.TCPAddr).Port)
		config, err := nativeconfig.Parse([]byte(fmt.Sprintf("mode: rule\ndns:\n  enable: true\n  enhanced-mode: fake-ip\n  default-nameserver: [127.0.0.1]\n  nameserver: ['%s']\n  direct-nameserver: ['%s']\n  direct-nameserver-follow-policy: false\n  proxy-server-nameserver: ['%s']\n  respect-rules: true\nrules:\n  - MATCH,DIRECT\n", addr, addr, addr)))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			for _, proxy := range config.Proxies {
				_ = proxy.Close()
			}
		})
		serverConfig = dns.Config{Main: config.DNS.NameServer, Default: config.DNS.DefaultNameserver, DirectServer: config.DNS.DirectNameServer, DirectFollowPolicy: config.DNS.DirectFollowPolicy}
	}
	conf := dns.NewResolver(serverConfig)
	oldMapper, oldDirect := resolver.DefaultHostMapper, resolver.DirectHostResolver
	resolver.DefaultHostMapper = dns.NewEnhancer(dns.EnhancerConfig{EnhancedMode: C.DNSFakeIP, FakeIPPool: pool})
	resolver.DirectHostResolver = conf.DirectResolver
	t.Cleanup(func() {
		conf.ResetConnection()
		resolver.DefaultHostMapper, resolver.DirectHostResolver = oldMapper, oldDirect
	})
	return lab
}

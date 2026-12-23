package executor

import (
	"context"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/ca"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/config"
	"github.com/metacubex/mihomo/tunnel"
	D "github.com/miekg/dns"
)

// One CONNECT proxy accepts TCP but does not return any TLS data. Only its
// sibling can complete the handshake. The origin must see exactly one GET.
func TestNamedHTTPSFallbackBeforeRequest(t *testing.T) {
	if !isolatedCandidateHTTPProcess(t) {
		return
	}
	for _, kind := range []string{"provider", "dns", "resource-unrated", "dns-unrated", "dns-setup", "dns-slow-primary", "trusted-first", "bad-certificate", "pinned", "direct-sibling"} {
		t.Run(kind, func(t *testing.T) {
			var requests, first, second atomic.Int32
			live := kind == "dns-setup" || kind == "dns-slow-primary"
			isDNS := strings.HasPrefix(kind, "dns")
			origin := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.Method != http.MethodGet {
					t.Error("expected GET")
				}
				if !isDNS {
					fmt.Fprintln(w, "scope.example")
					return
				}
				if r.ProtoMajor != 2 {
					t.Error("HTTP/2 was not negotiated", r.Proto)
				}
				b, err := base64.RawURLEncoding.DecodeString(r.URL.Query().Get("dns"))
				question := new(D.Msg)
				if err != nil || question.Unpack(b) != nil || len(question.Question) != 1 || question.Question[0].Name != "scope.example." {
					t.Error("unexpected DNS query")
					w.WriteHeader(400)
					return
				}
				answer := new(D.Msg).SetReply(question)
				answer.Answer = []D.RR{&D.A{Hdr: D.RR_Header{Name: "scope.example.", Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}, A: net.IPv4(192, 0, 2, 17)}}
				wire, _ := answer.Pack()
				w.Header().Set("content-type", "application/dns-message")
				_, _ = w.Write(wire)
			}))
			origin.EnableHTTP2 = true
			origin.StartTLS()
			defer origin.Close()
			node := func(name string, calls *atomic.Int32, silent bool) map[string]any {
				proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Method != "CONNECT" || r.Host != origin.Listener.Addr().String() {
						t.Error("unexpected destination", r.Method, r.Host)
						w.WriteHeader(403)
						return
					}
					c, buf, err := w.(http.Hijacker).Hijack()
					if err != nil {
						return
					}
					defer c.Close()
					calls.Add(1)
					fmt.Fprint(buf, "HTTP/1.1 200 Connection Established\r\n\r\n")
					if buf.Flush() != nil {
						return
					}
					if silent {
						_ = c.SetDeadline(time.Now().Add(6 * time.Second))
						_, _ = io.Copy(io.Discard, buf)
						return
					}
					// The alternate still needs time to finish TLS and answer.
					if kind == "dns-setup" && name == "next" {
						time.Sleep(750 * time.Millisecond)
					}
					if kind == "dns-slow-primary" && name == "first" {
						time.Sleep(1100 * time.Millisecond)
					}
					remote, err := net.DialTimeout("tcp", origin.Listener.Addr().String(), time.Second)
					if err != nil {
						t.Error(err)
						return
					}
					defer remote.Close()
					go func() { _, _ = io.Copy(remote, buf); _ = remote.Close() }()
					_, _ = io.Copy(c, remote)
				}))
				t.Cleanup(proxy.Close)
				return map[string]any{"type": "http", "name": name, "server": "127.0.0.1", "port": proxy.Listener.Addr().(*net.TCPAddr).Port}
			}
			raw := config.DefaultRawConfig()
			raw.IPv6 = false
			if kind != "bad-certificate" {
				raw.TLS.CustomTrustCert = []string{string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: origin.Certificate().Raw}))}
			}
			raw.Proxy = []map[string]any{node("first", &first, kind != "trusted-first" && kind != "bad-certificate" && kind != "dns-slow-primary"), node("next", &second, false)}
			sibling := "next"
			if kind == "direct-sibling" {
				sibling = "DIRECT"
			}
			raw.ProxyGroup = []map[string]any{
				{"name": "automatic", "type": "fallback", "proxies": []string{"first", sibling}, "url": origin.URL, "lazy": true, "interval": 0},
				{"name": "resources", "type": "select", "proxies": []string{"automatic"}},
			}
			raw.Rule = []string{"MATCH,REJECT"}
			if isDNS {
				raw.DNS.Enable = true
				raw.DNS.DefaultNameserver = []string{"127.0.0.1"}
				raw.DNS.NameServer = []string{origin.URL + "/dns-query#automatic"}
			} else {
				raw.RuleProvider = map[string]map[string]any{"test": {"type": "http", "path": "./" + kind + "/rules", "url": origin.URL + "/rules", "behavior": "domain", "format": "text", "proxy": "resources"}}
			}
			cfg, err := config.ParseRawConfig(raw)
			if err != nil {
				t.Fatal(err)
			}
			defer DiscardConfig(cfg)
			g := cfg.Proxies["automatic"].Adapter()
			if kind == "resource-unrated" || kind == "dns-unrated" || kind == "dns-setup" {
				// Simulate a temporarily unreachable health URL. The group
				// still selects the first configured proxy for real traffic.
				stopped, stop := context.WithCancel(context.Background())
				stop()
				for _, name := range []string{"first", "next"} {
					p := cfg.Proxies[name]
					_, _ = p.URLTest(stopped, origin.URL, nil)
					if p.AliveForTestUrl(origin.URL) {
						t.Fatal("expected a failed health check")
					}
				}
			}
			if kind == "pinned" {
				g.(interface{ ForceSet(string) }).ForceSet("first")
			}
			timeout := 5 * time.Second
			if kind == "direct-sibling" || kind == "pinned" {
				timeout = 2200 * time.Millisecond
			}
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			if live {
				// A two-second socket setup is waiting for a shared five-second
				// DNS exchange. It must get an answer without restarting DNS.
				old, providers := tunnel.Proxies(), tunnel.Providers()
				tunnel.UpdateProxies(cfg.Proxies, cfg.Providers)
				defer tunnel.UpdateProxies(old, providers)
				if e := ca.AddCertificate(raw.TLS.CustomTrustCert[0]); e != nil {
					t.Fatal(e)
				}
				defer ca.ResetCertificate()
				rs := configuredResolvers(cfg.DNS, false)
				defer rs.CloseBootstrap()
				setup, stop := context.WithTimeout(ctx, 2*time.Second)
				defer stop()
				a, e := rs.Resolver.LookupIPv4(setup, "scope.example")
				// Even if setup expired, the exchange is shared with this longer waiter.
				b, later := rs.Resolver.LookupIPv4(ctx, "scope.example")
				if later != nil || len(b) != 1 || b[0].String() != "192.0.2.17" {
					t.Fatalf("shared lookup: %v %v", b, later)
				}
				if e != nil || len(a) != 1 || a[0] != b[0] {
					t.Fatalf("setup missed shared reply: %v, dials %d/%d, HTTP %d", e, first.Load(), second.Load(), requests.Load())
				}
			} else if isDNS {
				private, release, e := bootstrapContext(ctx, cfg)
				if e != nil {
					t.Fatal(e)
				}
				defer release()
				addrs, e := resolver.DefaultResolverFor(private).LookupIPv4(private, "scope.example")
				if e != nil || len(addrs) != 1 || addrs[0].String() != "192.0.2.17" {
					t.Fatalf("no verified DNS answer %v %v dials=%d/%d", addrs, e, first.Load(), second.Load())
				}
			} else {
				err = PrepareConfig(ctx, cfg)
			}
			if g.(interface{ Now() string }).Now() != "first" {
				t.Error("changed the group preference")
			}
			switch kind {
			case "bad-certificate", "pinned", "direct-sibling":
				if err == nil || requests.Load() != 0 || first.Load() != 1 || second.Load() != 0 {
					t.Error("crossed a boundary", err, requests.Load(), first.Load(), second.Load())
				}
			default:
				want := int32(1)
				if kind == "trusted-first" || kind == "dns-slow-primary" {
					want = 0
				}
				if err != nil || requests.Load() != 1 || first.Load() != 1 || second.Load() != want {
					t.Error("unexpected requests", err, requests.Load(), first.Load(), second.Load())
				}
			}
		})
	}
}

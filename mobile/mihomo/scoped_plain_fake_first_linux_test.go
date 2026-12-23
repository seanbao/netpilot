//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/fakeip"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/tunnel"
)

// No real origin or alias is available to Core. Exercise actual Fake-IP
// lookups, single-delivery HTTP requests and the normal terminal writer.
func TestScopedPlainFakeFirst(t *testing.T) {
	for _, original := range []string{"Review", "DIRECT"} {
		t.Run(original, func(t *testing.T) {
			inScopedDirectNamespaceFor(t, 32*time.Second, func(t *testing.T) {
				testPlainFakeFirst(t, original)
			})
		})
	}
}

func testPlainFakeFirst(t *testing.T, original string) {
	visit := preparePlainFake(t, original, nil)
	base, preferred := "US", "DIRECT"
	if original == "DIRECT" {
		base, preferred = preferred, base
	}
	for _, host := range []string{"a.static.example.com", "b.static.example.com", "c.static.example.com"} {
		if via, _ := visit(host); via != base {
			t.Fatal("early prediction", host, via)
		}
		if via, _ := visit(host); via != preferred {
			t.Fatal("missing natural comparison", host, via)
		}
	}
	if via, why := visit("d.static.example.com"); via != preferred || why != "interaction_history_preferred" {
		t.Fatal("no mapped prediction", via, why)
	}
	if via, _ := visit("e.static.example.net"); via != base {
		t.Fatal("prediction crossed service boundary")
	}
	if via, _ := visit("f.static.example.com"); via != base {
		t.Fatal("one trial reused across parallel requests")
	}

}
func preparePlainFake(t *testing.T, original string, cost func(string, bool) time.Duration) func(string) (string, string) {
	_, count, learner := plainOpeningWithCost(t, original, nil, nil, cost)
	prior, oldDirect := resolver.DefaultHostMapper, resolver.DirectHostResolver
	t.Cleanup(func() { resolver.DefaultHostMapper, resolver.DirectHostResolver = prior, oldDirect })
	pool, err := fakeip.New(fakeip.Options{IPNet: netip.MustParsePrefix("198.18.0.0/16"), Size: 16})
	if err != nil {
		t.Fatal(err)
	}
	resolver.DefaultHostMapper = dns.NewEnhancer(dns.EnhancerConfig{EnhancedMode: C.DNSFakeIP, FakeIPPool: pool})
	visit := func(host string) (string, string) {
		t.Helper()
		mapper := &backgroundTestDNS{scopedStaleHostMapper: scopedStaleHostMapper{host: host}, until: time.Now().Add(time.Minute).UnixMilli()}
		ip := pool.Lookup(host)
		resolver.DirectHostResolver = mapper
		n := count.Load()
		m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DstIP: ip, DstPort: 80, SrcPort: 32345}
		client, ingress := net.Pipe()
		done := make(chan struct{})
		go func() { defer close(done); tunnel.Tunnel.HandleTCPConn(ingress, m) }()
		_ = client.SetDeadline(time.Now().Add(4 * time.Second))
		begin := time.Now()
		if _, err := fmt.Fprintf(client, "GET /fixture HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", host); err != nil {
			t.Fatal(err)
		}
		res, err := http.ReadResponse(bufio.NewReader(client), nil)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		client.Close()
		<-done
		if err != nil || res.StatusCode != 200 || m.RouteScopedExecution == nil || m.RoutePlanHedged || count.Load() != n+1 {
			t.Fatal("unscoped or repeated response", err)
		}
		rows := DrainScopedEnhancementTCPOutcomes(64)
		basis := ""
		for _, w := range rows {
			x := w.Facts()
			if x.Kind != "transport_closed" {
				continue
			}
			if x.Query.Target.Identity.Value != host || !x.DestinationIsFakeIP || !x.Query.SpeedDestination.FakeIP || x.Query.SpeedDestination.OriginAddress != "" || x.Selection == nil || len(x.AdapterChain) == 0 || x.AdapterChain[0] != string(body) || basis != "" {
				t.Fatal("bad receipt", x.Query.Target.Identity.Value)
			}
			basis = x.Selection.RankBasis
			t.Logf("route original=%s host=%s exit=%s basis=%s elapsed=%dms dns=%s confidence=%s requested=%s address=%s origin=%s", original, host, body, basis, time.Since(begin).Milliseconds(), x.Query.Target.Source, x.Query.Target.Confidence, x.RequestedAddress, x.Query.SpeedDestination.OriginAddress, x.OriginAddress)
		}
		if basis == "" {
			t.Fatal("missing close")
		}
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		result, err := learner.IngestPending(ctx, rows)
		if err != nil || result.Accepted != len(rows) || result.Ignored != 0 {
			t.Fatal("failed ingestion", result, err)
		}
		time.Sleep(3 * time.Millisecond)
		return string(body), basis
	}
	return visit
}

func TestScopedPlainNetwork(t *testing.T) {
	for _, original := range []string{"Review", "DIRECT"} {
		t.Run(original, func(t *testing.T) {
			inScopedDirectNamespaceFor(t, 40*time.Second, func(t *testing.T) {
				visit := preparePlainFake(t, original, func(host string, original bool) time.Duration {
					if host == "shop.modest.com" {
						if original {
							return 595 * time.Millisecond
						}
						return 401 * time.Millisecond
					}
					if original {
						return 810 * time.Millisecond
					}
					return 30 * time.Millisecond
				})
				base, preferred := "US", "DIRECT"
				if original == "DIRECT" {
					base, preferred = preferred, base
				}
				for _, host := range []string{"shop.modest.com", "a.first.com", "b.second.net", "c.third.org", "d.fourth.com"} {
					if via, _ := visit(host); via != base {
						t.Fatal("early prediction", host, via)
					}
					if via, _ := visit(host); via != preferred {
						t.Fatal("missing actual comparison", host, via)
					}
				}
				for _, host := range []string{"shop.modest.com", "new.unseen.net", "more.fresh.org"} {
					via, why := visit(host)
					want := base
					if host != "more.fresh.org" {
						want = preferred
					}
					if via != want || (why == "interaction_history_preferred") != (want == preferred) {
						t.Errorf("unverified result %s=%s (%s), want %s", host, via, why, want)
					}
				}
			})
		})
	}
}

// Four distinct paid deliveries with a stable lead just below the
// single-observation threshold. The next unmeasured name must not spend
// that evidence twice. One additional independent paid comparison can
// fund a second prediction only after the first request really delivered.
func TestScopedPlainNetworkConfidence(t *testing.T) {
	for _, original := range []string{"Review", "DIRECT"} {
		t.Run(original, func(t *testing.T) {
			inScopedDirectNamespaceFor(t, 40*time.Second, func(t *testing.T) {
				base, preferred := "US", "DIRECT"
				if original == "DIRECT" {
					base, preferred = preferred, base
				}
				visit := preparePlainFake(t, original, func(_ string, initial bool) time.Duration {
					if initial {
						return 780 * time.Millisecond
					}
					return 205 * time.Millisecond
				})
				compare := func(host string) {
					t.Helper()
					if via, _ := visit(host); via != base {
						t.Fatal("unfunded opening", host, via)
					}
					if via, why := visit(host); via != preferred || why != "short_connection_exploration" {
						t.Fatal("no natural trial", host, via, why)
					}
				}
				predict := func(host string) {
					t.Helper()
					if via, why := visit(host); via != preferred || why != "interaction_history_preferred" {
						t.Error("unexpected opening", host, via, why)
					}
				}
				for _, host := range []string{"cold.first.com", "new.second.net", "a.third.org", "b.fourth.com"} {
					compare(host)
				}
				predict("one.newsite.com")
				compare("next.other.net")
				predict("two.holdout.org")
				if via, _ := visit("three.last.net"); via != base {
					t.Fatal("chained prediction", via)
				}
			})
		})
	}
}

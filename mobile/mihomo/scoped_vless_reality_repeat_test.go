package mihomo

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	N "github.com/metacubex/mihomo/common/net"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	nativeDNS "github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/listener/inbound"
	"github.com/metacubex/mihomo/tunnel"
	D "github.com/miekg/dns"
	"github.com/seanbao/netpilot/internal/appservice"
)

// Both the Reality handshake destination and the granted HTTPS destination are local.
type scopedRealityOrigin struct {
	C.Tunnel
	address string
	delay   *atomic.Bool
}

func (o scopedRealityOrigin) HandleTCPConn(conn net.Conn, _ *C.Metadata) {
	defer conn.Close()
	// The outer Reality exchange and the proxied ClientHello each make progress
	// within the attempt budget. Their combined latency can exceed that budget.
	if o.delay.Load() {
		time.Sleep(tunnel.RouteScopedTCPAttemptBudget/2 + 75*time.Millisecond)
	}
	up, err := net.DialTimeout("tcp", o.address, time.Second)
	if err != nil {
		return
	}
	defer up.Close()
	N.Relay(conn, up)
}

func TestScopedVLESSRealityBlackholeRepeatHTTPS(t *testing.T) {
	t.Run("within_group_backup_before_DIRECT", func(t *testing.T) { testScopedVLESSRealityFallback(t, false) })
	t.Run("DIRECT_refused_before_third", func(t *testing.T) { testScopedVLESSRealityFallback(t, true) })
}

// Only DIRECT needs local destination DNS. Both proxy endpoints use loopback
// literals and the origin certificate is verified for the original hostname.
func refusedScopedDirectDNS(t *testing.T) *atomic.Int32 {
	t.Helper()
	socket, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var queries atomic.Int32
	ready, done := make(chan struct{}), make(chan struct{})
	server := &D.Server{PacketConn: socket, NotifyStartedFunc: func() { close(ready) }, Handler: D.HandlerFunc(func(w D.ResponseWriter, q *D.Msg) {
		queries.Add(1)
		_ = w.WriteMsg(new(D.Msg).SetRcode(q, D.RcodeRefused))
	})}
	go func() { defer close(done); _ = server.ActivateAndServe() }()
	<-ready
	dns := nativeDNS.NewResolver(nativeDNS.Config{Main: []nativeDNS.NameServer{{Net: "udp", Addr: socket.LocalAddr().String()}}})
	prior := resolver.DirectHostResolver
	resolver.DirectHostResolver = dns.Resolver
	t.Cleanup(func() {
		resolver.DirectHostResolver = prior
		dns.ResetConnection()
		_ = server.Shutdown()
		<-done
	})
	return &queries
}

func testScopedVLESSRealityFallback(t *testing.T, crossGroup bool) {
	t.Helper()
	drainScopedTCPQueueForTest()
	var requests atomic.Int32
	origin := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	origin.TLS = &tls.Config{MinVersion: tls.VersionTLS13, CurvePreferences: []tls.CurveID{tls.X25519}}
	origin.StartTLS()
	t.Cleanup(origin.Close)
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	const uuid = "83120514-bd03-4168-a055-e29c80d81618"
	server, err := inbound.NewVless(&inbound.VlessOption{
		BaseOption: inbound.BaseOption{NameStr: "test-reality", Listen: "127.0.0.1", Port: "0"},
		Users:      []inbound.VlessUser{{Username: "test", UUID: uuid}},
		RealityConfig: inbound.RealityConfig{
			Dest: origin.Listener.Addr().String(), ServerNames: []string{"example.com"},
			PrivateKey: base64.RawURLEncoding.EncodeToString(key.Bytes()), ShortID: []string{"12"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var slow atomic.Bool
	if err := server.Listen(scopedRealityOrigin{address: origin.Listener.Addr().String(), delay: &slow}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	blackhole, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { blackhole.Close() })

	go func() {
		for {
			c, err := blackhole.Accept()
			if err != nil {
				return
			}

			go func() {
				defer c.Close()
				io.Copy(io.Discard, c)
			}()
		}
	}()
	_, healthyPort, err := net.SplitHostPort(server.Address())
	if err != nil {
		t.Fatal(err)
	}
	node := func(name, port string) string {
		return fmt.Sprintf("  - {name: %s, type: vless, server: 127.0.0.1, port: %s, uuid: %s, tls: true, servername: example.com, client-fingerprint: chrome, reality-opts: {public-key: %s, short-id: '12'}}\n",
			name, port, uuid, base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()))
	}
	blackholePort := strconv.Itoa(blackhole.Addr().(*net.TCPAddr).Port)
	members, groups := "blackhole, healthy", []string{}
	if crossGroup {
		members, groups = "blackhole", []string{"Inner"}
	}
	yaml := "mode: rule\nproxies:\n" + node("blackhole", blackholePort) + node("healthy", healthyPort) +
		"proxy-groups:\n  - {name: Inner, type: select, proxies: [healthy]}\n  - {name: Review, type: select, proxies: [" + members + "]}\nrules:\n  - DOMAIN,example.com,Review\n  - MATCH,REJECT\n"
	f := newEnhancementGrantNativeFixtureWithYAMLStrategy(t, yaml, "RUNTIME_STRATEGY_BALANCED", map[string]string{"Review": "blackhole", "Inner": "healthy"})
	dnsQueries := refusedScopedDirectDNS(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	yes, no := true, false
	review, err := f.service.PreviewEnhancementGroupGrant(t.Context(), appservice.EnhancementGroupGrantReviewRequest{
		ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, GroupName: "Review",
		Permissions: appservice.EnhancementGrantPermissionIntent{
			WithinOriginalGroup: &yes, OtherGroupNames: groups, DirectToProxy: &no,
			ProxyToDirect: &yes, ActiveProbe: &no, Hedge: &yes,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	scopedEnhancementIssue(t, f, review, 63302)
	collection, learner := scopedMigrationRefresh(t, f, planning, nil)

	var healthyIdentity, previousAttempt string
	for attempt := 1; attempt <= 3; attempt++ {
		slow.Store(attempt == 2)
		meta := &C.Metadata{
			NetWork: C.TCP, Type: C.INNER, Host: "example.com", DstPort: 443,
			DstIP: netip.MustParseAddr("192.0.2.10"),
			SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: uint16(34000 + attempt),
		}
		client, ingress := net.Pipe()
		done := make(chan struct{})
		go func() {
			defer close(done)
			tunnel.Tunnel.HandleTCPConn(ingress, meta)
		}()
		transport := origin.Client().Transport.(*http.Transport).Clone()
		transport.DisableKeepAlives = true
		transport.DialContext = func(context.Context, string, string) (net.Conn, error) { return client, nil }
		start := time.Now()
		resp, err := (&http.Client{Transport: transport, Timeout: 4 * time.Second}).Get("https://example.com/generate_204")
		if resp != nil {
			resp.Body.Close()
		}
		client.Close()
		<-done
		elapsed := time.Since(start)
		rows := DrainScopedEnhancementTCPOutcomes(64)
		if err != nil {
			t.Fatalf("attempt %d: HTTPS %v after %v, winner %q, observations %d", attempt, err, elapsed, meta.RoutePlanWinnerAdapter, len(rows))
		}
		if resp.StatusCode != http.StatusNoContent || resp.TLS == nil || len(resp.TLS.VerifiedChains) == 0 ||
			requests.Load() != int32(attempt) || elapsed >= 3*time.Second {
			t.Fatalf("attempt %d: HTTP %d after %v, requests %d", attempt, resp.StatusCode, elapsed, requests.Load())
		}
		receipt := collection.private.set.sessions[0].lastTLSHelloRace.Load()
		if receipt == nil || receipt.AttemptID() == previousAttempt || meta.RoutePlanWinnerAdapter != "healthy" {
			t.Fatalf("attempt %d missing a new win from the healthy leaf", attempt)
		}
		previousAttempt = receipt.AttemptID()
		if attempt == 1 {
			healthyIdentity = receipt.CandidateIdentities()[1]
			if !receipt.Hedged() || receipt.WinnerIdentity() != healthyIdentity {
				t.Fatal("cold secondary did not win")
			}
			var failed []string
			for _, row := range rows {
				facts := row.Facts()
				if facts.Kind == "adapter_error" {
					if facts.ErrorKind != "dns_failure" {
						t.Fatal("DIRECT DNS refusal mislabeled as remote transport failure", facts.ErrorKind)
					}
					if facts.AttemptID == receipt.AttemptID() || facts.UploadBytes != 0 || facts.DownloadBytes != 0 {
						t.Fatal("failed branch shared the business attempt", facts)
					}
					for _, c := range facts.Query.Candidates {
						if c.Identity == facts.CandidateIdentity {
							failed = append(failed, c.Direction)
						}
					}
				}
			}
			if (dnsQueries.Load() > 0) != crossGroup || crossGroup && !slices.Equal(failed, []string{"direct"}) || !crossGroup && len(failed) != 0 {
				t.Fatalf("first request: DIRECT DNS queries %d, failed branches %v", dnsQueries.Load(), failed)
			}
		} else if receipt.CandidateIdentities()[0] != healthyIdentity || receipt.WinnerIdentity() != healthyIdentity {
			t.Fatalf("attempt %d selected %v, winner %s", attempt, receipt.CandidateIdentities(), receipt.WinnerIdentity())
		}
		var measured, closed bool
		for _, row := range rows {
			facts := row.Facts()
			native, ok := row.(*ScopedEnhancementTCPOutcome)
			if !ok {
				continue
			}
			timing, valid := native.ResponseStartTiming()
			if facts.AttemptID != receipt.AttemptID() || facts.CandidateIdentity != healthyIdentity {
				if valid || facts.Kind == "transport_closed" {
					t.Fatal("a losing branch received the business outcome", facts.AttemptID)
				}
				continue
			}
			if facts.Kind == "transport_closed" {
				closed = facts.Selection != nil && facts.Selection.SelectedCandidateIdentity == healthyIdentity
				measured = valid && timing.AttemptID == receipt.AttemptID() && timing.CandidateIdentity == healthyIdentity && timing.Elapsed > 0
			}
		}
		if !closed || !measured {
			t.Fatalf("HTTPS winner %d (overlap %v): terminal winner=%v, dial-to-first-down=%v", attempt, receipt.Hedged(), closed, measured)
		}
		result, err := learner.Ingest(t.Context(), rows)
		if err != nil || result.Accepted == 0 {
			t.Fatal("persist actual transport outcomes", result, err)
		}
		if attempt == 1 {
			target := rows[0].Facts().Query.Target.Identity
			page, err := f.service.ReadRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{
				ProfileID: f.profile.ID, Target: &target, NowUnixMS: time.Now().UnixMilli(),
			})
			if err != nil || len(page.Entries) != 1 {
				t.Fatalf("target details: %v, %v", page, err)
			}
			entry := page.Entries[0]
			if entry.LastTLSHelloRace == nil || entry.LastTLSHelloRace.WinnerAttemptID != receipt.AttemptID() ||
				entry.LastTLSHelloRace.WinnerCandidateIdentity != healthyIdentity || entry.Source.OriginalAdapter != "Review" ||
				entry.Source.RuleFingerprint != meta.RouteRuleFingerprint || entry.Transfer == nil ||
				!slices.ContainsFunc(entry.Transfer.Adoptions, func(a appservice.RuntimeEnhancementTargetTransferAdoption) bool {
					return a.AttemptID == receipt.AttemptID() && a.CandidateIdentity == healthyIdentity && a.Stage == "transport_closed" && a.Selection.ActualAttemptLane == "tls_hello_race" &&
						len(a.AdapterChain) > 0 && a.AdapterChain[0] == "healthy"
				}) {
				t.Fatalf("TLS winner, actual exit or original rule missing from target details: %+v", entry)
			}
			if crossGroup {
				return
			}
		}
	}
}

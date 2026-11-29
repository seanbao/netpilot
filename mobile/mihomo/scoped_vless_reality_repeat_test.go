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
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	N "github.com/metacubex/mihomo/common/net"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/listener/inbound"
	"github.com/metacubex/mihomo/tunnel"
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
	yaml := "mode: rule\nproxies:\n" + node("blackhole", blackholePort) + node("healthy", healthyPort) +
		"proxy-groups:\n  - {name: Inner, type: select, proxies: [blackhole]}\n  - {name: Review, type: select, proxies: [blackhole, healthy]}\nrules:\n  - DOMAIN,example.com,Review\n  - MATCH,REJECT\n"
	f := newEnhancementGrantNativeFixtureWithYAMLStrategy(t, yaml, "RUNTIME_STRATEGY_BALANCED", map[string]string{"Review": "blackhole", "Inner": "blackhole"})
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	yes, no := true, false
	review, err := f.service.PreviewEnhancementGroupGrant(t.Context(), appservice.EnhancementGroupGrantReviewRequest{
		ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, GroupName: "Review",
		Permissions: appservice.EnhancementGrantPermissionIntent{
			WithinOriginalGroup: &yes, OtherGroupNames: []string{}, DirectToProxy: &no,
			ProxyToDirect: &no, ActiveProbe: &no, Hedge: &yes,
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
			for _, row := range rows {
				if row.Facts().Kind == "adapter_error" {
					t.Fatal("cancelled cold loser was recorded as a failed adapter")
				}
			}
		} else if receipt.CandidateIdentities()[0] != healthyIdentity || receipt.WinnerIdentity() != healthyIdentity {
			t.Fatalf("attempt %d selected %v, winner %s", attempt, receipt.CandidateIdentities(), receipt.WinnerIdentity())
		}
		result, err := learner.Ingest(t.Context(), rows)
		if err != nil || result.Accepted == 0 {
			t.Fatal("persist actual transport outcomes", result, err)
		}
	}
}

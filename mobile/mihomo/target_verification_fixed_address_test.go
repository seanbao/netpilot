package mihomo

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/fakeip"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/dns"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/targetverify"
)

// The real Core-issued catalog selects a real Mihomo HTTP proxy through AUTO.
// This controlled proxy maps both CONNECT destinations to one local TLS server.
// It proves destination encoding and TLS/Host identity, not public-IP reachability.
func TestManualFixedAddressUsesActualProxyWireAndOriginalTLSIdentity(t *testing.T) {
	body := "controlled fixed-address verification content\n"
	identities := make(chan string, 2)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identities <- r.Host + "/" + r.TLS.ServerName
		if r.Method != "GET" || r.URL.RawQuery != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected business request or credentials")
		}
		_, _ = io.WriteString(w, body)
	}))
	defer server.Close()
	host := server.Certificate().DNSNames[0]
	destinations := make(chan string, 2)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "CONNECT" {
			http.Error(w, "CONNECT required", http.StatusMethodNotAllowed)
			return
		}
		destinations <- r.Host
		upstream, err := net.DialTimeout("tcp", server.Listener.Addr().String(), time.Second)
		if err != nil {
			http.Error(w, "controlled destination unavailable", 502)
			return
		}
		defer upstream.Close()
		client, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer client.Close()
		_ = client.SetDeadline(time.Now().Add(5 * time.Second))
		_ = upstream.SetDeadline(time.Now().Add(5 * time.Second))
		_, _ = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		_ = rw.Flush()
		done := make(chan struct{})
		go func() { _, _ = io.Copy(upstream, rw); _ = upstream.Close(); close(done) }()
		_, _ = io.Copy(client, upstream)
		_ = client.Close()
		<-done
	}))
	defer proxy.Close()
	address := netip.MustParseAddrPort(proxy.Listener.Addr().String())
	yaml := strings.Replace(catalogPipelineYAML, "type: ss\n    server: example.invalid\n    port: 8388\n    cipher: aes-128-gcm\n    password: fixture-only",
		fmt.Sprintf("type: http\n    server: %s\n    port: %d", address.Addr(), address.Port()), 1)
	yaml = strings.Replace(yaml, "DOMAIN,a.example,AUTO", "DOMAIN,"+host+",AUTO", 1)
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	request := manualCatalogVerificationFixtureWithYAML(t, roots, yaml)
	request.Target = routing.TargetIdentity{Kind: routing.TargetDomain, Value: host, Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
	request.CandidateTags = []string{"AUTO"}
	sum := sha256.Sum256([]byte(body))
	request.HTTP = &targetverify.HTTPContract{Path: "/", StatusCode: 200, BodySHA256: hex.EncodeToString(sum[:]), BodyLimit: 1024}
	before, err := RouteAttemptObservationStatusJSON()
	if err != nil {
		t.Fatal(err)
	}
	for i, fixed := range []string{"", "8.8.8.8", "2606:4700:4700::1111"} {
		request.FixedDestinationIP = fixed
		request.Ticket.VerificationID = fmt.Sprintf("verify:fixed-%d", i)
		request.DeadlineUnixMS = time.Now().Add(3 * time.Second).UnixMilli()
		if beginManualVerification(t, request).Disposition != "running" {
			t.Fatal("not admitted")
		}
		result := awaitManualVerification(t, request.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition != "running" })
		if result.Disposition != "completed" || result.FixedDestinationIP != fixed || result.DNSExchanges != 0 || len(result.Results) != 1 {
			t.Fatalf("wrong retained comparison: %+v", result)
		}
		row := result.Results[0]
		if !row.ContextValid || !row.BodyComplete || row.BodySHA256 != request.HTTP.BodySHA256 || row.CertificateSHA256 == "" || row.HTTPStatus != 200 ||
			row.ActualAdapter != "AUTO" || strings.Join(row.ActualChain, ",") != "test-node,AUTO" {
			t.Fatalf("missing actual proxy/TLS/content proof: %+v", row)
		}
		want := host
		if fixed != "" {
			want = fixed
		}
		if got := <-destinations; got != net.JoinHostPort(want, "443") {
			t.Fatalf("CONNECT destination %q, want %q", got, want)
		}
		if got := <-identities; got != net.JoinHostPort(host, "443")+"/"+host {
			t.Fatalf("HTTP Host or TLS identity changed: %s", got)
		}
		replayed := beginManualVerification(t, request)
		one, _ := json.Marshal(result)
		two, _ := json.Marshal(replayed)
		if string(one) != string(two) {
			t.Fatal("exact replay changed retained result")
		}
		changed := request
		changed.FixedDestinationIP = "1.1.1.1"
		raw, _ := json.Marshal(changed)
		if _, err := BeginTargetVerificationJSON(string(raw)); err == nil {
			t.Fatal("same ticket admitted a different fixed address")
		}
	}
	request.Ticket.VerificationID = "verify:fixed-rejected"
	request.Target.Value = "blocked.example"
	request.DeadlineUnixMS = time.Now().Add(3 * time.Second).UnixMilli()
	beginManualVerification(t, request)
	rejected := awaitManualVerification(t, request.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition != "running" })
	if rejected.Disposition != "rejected" || rejected.ReasonCode != "rule_rejected" || len(rejected.Results) != 0 || len(destinations) != 0 || len(identities) != 0 {
		t.Fatalf("fixed address bypassed original rejection: %+v", rejected)
	}
	after, _ := RouteAttemptObservationStatusJSON()
	if after != before {
		t.Fatal("active comparison created passive application learning")
	}
}

func TestManualFixedAddressRejectsConfiguredPublicLookingFakePool(t *testing.T) {
	pool, err := fakeip.New(fakeip.Options{IPNet: netip.MustParsePrefix("8.8.8.0/24"), Size: 16})
	if err != nil {
		t.Fatal(err)
	}
	previous := resolver.DefaultHostMapper
	resolver.DefaultHostMapper = dns.NewEnhancer(dns.EnhancerConfig{EnhancedMode: C.DNSFakeIP, FakeIPPool: pool})
	t.Cleanup(func() { resolver.DefaultHostMapper = previous })
	f, request := manualVerificationFixture(t, nil)
	request.Target = routing.TargetIdentity{Kind: routing.TargetDomain, Value: "example.com", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
	request.FixedDestinationIP = "8.8.8.8"
	beginManualVerification(t, request)
	receipt := awaitManualVerification(t, request.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition != "running" })
	if receipt.Disposition != "rejected" || receipt.ReasonCode != "synthetic_destination" || len(receipt.Results) != 0 || f.queries.Load() != 0 {
		t.Fatalf("custom fake pool escaped to DNS or adapter: %+v", receipt)
	}
}

func TestManualFixedAddressRejectsNonPublicOrMismatchedTargetsBeforeAdmission(t *testing.T) {
	_, request := manualVerificationFixture(t, nil)
	request.Target = routing.TargetIdentity{Kind: routing.TargetDomain, Value: "example.com", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
	for _, address := range []string{"localhost", "127.0.0.1", "10.0.0.1", "100.64.0.1", "198.18.0.1", "192.0.2.1", "::1", "2001:db8::1", "::ffff:8.8.8.8", "fe80::1%wlan0", "8.8.8.8:443", " 8.8.8.8"} {
		request.FixedDestinationIP = address
		raw, _ := json.Marshal(request)
		if _, err := BeginTargetVerificationJSON(string(raw)); err == nil {
			t.Fatalf("invalid fixed address admitted: %q", address)
		}
	}
	request.FixedDestinationIP = "8.8.8.8"
	request.Target.Family = routing.TargetFamilyIPv6
	raw, _ := json.Marshal(request)
	if _, err := BeginTargetVerificationJSON(string(raw)); err == nil {
		t.Fatal("wrong address family admitted")
	}
	request.Target = routing.TargetIdentity{Kind: routing.TargetIPv4, Value: "1.1.1.1", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyIPv4}
	raw, _ = json.Marshal(request)
	if _, err := BeginTargetVerificationJSON(string(raw)); err == nil {
		t.Fatal("IP identity could select another address")
	}
}

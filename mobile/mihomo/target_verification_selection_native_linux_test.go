//go:build linux && netpilot_verification_lab

package mihomo

import (
	"context"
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
	"os"
	"os/exec"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/targetverify"
)

// The opt-in socket lab has no external network interface. A documentation IP
// exists only inside its user/network namespace, so DIRECT really opens a native
// socket without weakening local-service admission or borrowing a public server.
// The original rule, candidate order, adapters and authority all come from the
// normal importer/Core/native catalog pipeline. The TUN owner remains a lifecycle
// fixture; this proves native host execution, not Android VPN data-plane behavior.
func TestManualRulePathsNativeOriginalOnlyExecution(t *testing.T) {
	if os.Getenv("NETPILOT_RULE_PATHS_LAB_CHILD") != "1" {
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, "unshare", "-Urn", "sh", "-eu", "-c", `ip link set lo up
ip addr add 198.51.100.10/32 dev lo
exec "$@"`, "netpilot-rule-paths-lab", executable, "-test.run=^TestManualRulePathsNativeOriginalOnlyExecution$", "-test.v", "-test.timeout=45s")
		cmd.Env = append(os.Environ(), "NETPILOT_RULE_PATHS_LAB_CHILD=1")
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("isolated rule-path socket lab: %v\n%s", err, output)
		}
		t.Logf("%s", output)
		return
	}
	for _, scenario := range []struct {
		name       string
		original   string
		breakProxy bool
	}{
		{name: "proxy_original_only_verified", original: "AUTO"},
		{name: "direct_original_only_verified", original: "DIRECT"},
		{name: "proxy_tls_failure_does_not_dial_direct", original: "AUTO", breakProxy: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			runManualRulePathsNativeOriginal(t, scenario.original, scenario.breakProxy)
		})
	}
}

func runManualRulePathsNativeOriginal(t *testing.T, original string, breakProxy bool) {
	t.Helper()
	const body = "complete rule-selected native original-path verification content\n"
	var originRequests, proxyConnects atomic.Int64
	identities := make(chan string, 4)
	destinations := make(chan string, 4)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		originRequests.Add(1)
		identities <- r.Host + "/" + r.TLS.ServerName
		if r.Method != http.MethodGet || r.URL.Path != "/rule-path-proof" || r.URL.RawQuery != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected business request or credentials")
		}
		_, _ = io.WriteString(w, body)
	}))
	_ = server.Listener.Close()
	listener, err := net.Listen("tcp4", "198.51.100.10:0")
	if err != nil {
		t.Fatal(err)
	}
	server.Listener = listener
	server.StartTLS()
	t.Cleanup(server.Close)
	host := server.Certificate().DNSNames[0]
	port := netip.MustParseAddrPort(server.Listener.Addr().String()).Port()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			http.Error(w, "CONNECT required", http.StatusMethodNotAllowed)
			return
		}
		proxyConnects.Add(1)
		destinations <- r.Host
		client, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer client.Close()
		_ = client.SetDeadline(time.Now().Add(5 * time.Second))
		_, _ = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		_ = rw.Flush()
		if breakProxy {
			// A real accepted CONNECT followed by a closed stream must remain a
			// TLS failure; a plain check must not try another outlet.
			return
		}
		upstream, err := net.DialTimeout("tcp", server.Listener.Addr().String(), time.Second)
		if err != nil {
			t.Error(err)
			return
		}
		defer upstream.Close()
		_ = upstream.SetDeadline(time.Now().Add(5 * time.Second))
		done := make(chan struct{})
		go func() { _, _ = io.Copy(upstream, rw); _ = upstream.Close(); close(done) }()
		_, _ = io.Copy(client, upstream)
		_ = client.Close()
		<-done
	}))
	t.Cleanup(proxy.Close)
	address := netip.MustParseAddrPort(proxy.Listener.Addr().String())
	yaml := strings.Replace(catalogPipelineYAML, "type: ss\n    server: example.invalid\n    port: 8388\n    cipher: aes-128-gcm\n    password: fixture-only",
		fmt.Sprintf("type: http\n    server: %s\n    port: %d", address.Addr(), address.Port()), 1)
	yaml = strings.Replace(yaml, "DOMAIN,a.example,AUTO", "DOMAIN,"+host+","+original, 1)
	previousHosts, previousSystemHosts := resolver.DefaultHosts, resolver.UseSystemHosts
	resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
	resolver.UseSystemHosts = false
	t.Cleanup(func() { resolver.DefaultHosts, resolver.UseSystemHosts = previousHosts, previousSystemHosts })
	if err := resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{netip.MustParseAddr("198.51.100.10")}}); err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	request, svc, _ := manualCatalogVerificationCoreFixture(t, roots, yaml)
	request.Target = routing.TargetIdentity{Kind: routing.TargetDomain, Value: host, Port: port, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
	request.CandidateTags = nil
	request.UseRulePaths = true
	bodyHash := sha256.Sum256([]byte(body))
	request.HTTP = &targetverify.HTTPContract{Path: "/rule-path-proof", StatusCode: http.StatusOK, BodySHA256: hex.EncodeToString(bodyHash[:]), BodyLimit: 1024}
	requestBefore, _ := json.Marshal(request)
	publicationBefore := ruleauthority.Read()
	rulesBefore := append([]C.Rule(nil), tunnel.Rules()...)
	installedBefore := installedRoutePlanSnapshot.Load()
	snapshotBefore, err := routing.CanonicalRoutePlanSnapshotBytes(installedBefore.snapshot)
	if err != nil {
		t.Fatal(err)
	}
	configBefore, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: request.ProfileID})
	if err != nil {
		t.Fatal(err)
	}
	observationsBefore, err := RouteAttemptObservationStatusJSON()
	if err != nil {
		t.Fatal(err)
	}
	if originRequests.Load() != 0 || proxyConnects.Load() != 0 {
		t.Fatal("preparing the default check performed network work")
	}
	if admitted := beginManualVerification(t, request); admitted.Disposition != "running" {
		t.Fatalf("rule-path verification not admitted: %+v", admitted)
	}
	receipt := awaitManualVerification(t, request.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition != "running" })
	if receipt.Disposition != "completed" || receipt.ReasonCode != "checks_finished" || receipt.NativeCallsPending || receipt.OriginalAdapter != original ||
		receipt.PlanIdentitySHA256 != installedBefore.catalog.templates[original].IdentitySHA256 || receipt.ConstraintClass != string(routing.RuleConstraintAdaptive) ||
		receipt.DNSExchanges != 0 || receipt.FixedDestinationIP != "" || len(receipt.Results) != 1 || receipt.Results[0].Path != original {
		t.Fatalf("plain check did not retain only its actual original outlet: %+v", receipt)
	}
	certificateHash := sha256.Sum256(server.Certificate().Raw)
	for _, proof := range receipt.Results {
		wantChain := []string{"DIRECT"}
		if proof.Path == "AUTO" {
			wantChain = []string{"test-node", "AUTO"}
		} else if proof.Path == "test-node" {
			wantChain = []string{"test-node"}
		}
		if !proof.ContextValid || proof.ActualAdapter != proof.Path || !reflect.DeepEqual(proof.ActualChain, wantChain) {
			t.Fatalf("native adapter identity missing: %+v", proof)
		}
		if breakProxy && proof.Path == "AUTO" {
			if proof.BodyComplete || proof.CertificateSHA256 != "" || len(proof.Layers) != 2 || proof.Layers[1].Name != "tls" || proof.Layers[1].Outcome != "failed" {
				t.Fatalf("accepted CONNECT became false TLS/HTTP success: %+v", proof)
			}
			continue
		}
		if !proof.BodyComplete || proof.BodySHA256 != request.HTTP.BodySHA256 || proof.BodyBytes != int64(len(body)) || proof.HTTPStatus != http.StatusOK ||
			proof.CertificateSHA256 != hex.EncodeToString(certificateHash[:]) || len(proof.Layers) != 3 || proof.Layers[1].Outcome != "verified" || proof.Layers[2].Outcome != "verified" {
			t.Fatalf("native TLS identity and full HTTP content not verified: %+v", proof)
		}
	}
	wantRequests := int64(1)
	if breakProxy {
		wantRequests = 0
	}
	wantProxy := int64(0)
	if original == "AUTO" {
		wantProxy = 1
	}
	if originRequests.Load() != wantRequests || proxyConnects.Load() != wantProxy || len(destinations) != int(wantProxy) || len(identities) != int(wantRequests) {
		t.Fatalf("unbounded or missing sockets: HTTP=%d CONNECT=%d", originRequests.Load(), proxyConnects.Load())
	}
	wantHost := net.JoinHostPort(host, fmt.Sprint(port))
	if wantProxy != 0 {
		if got := <-destinations; got != wantHost {
			t.Fatalf("proxy lost domain destination: %q", got)
		}
	}
	for range wantRequests {
		if got := <-identities; got != wantHost+"/"+host {
			t.Fatalf("HTTP Host or TLS identity changed: %q", got)
		}
	}
	operations.Lock()
	frozen := targetVerifications.jobs[request.Ticket.VerificationID].request
	inFlight := targetVerifications.engine.InFlightCalls()
	active := targetVerifications.active
	operations.Unlock()
	if !frozen.UseRulePaths || frozen.CandidateTags != nil || active != nil || inFlight != 0 {
		t.Fatalf("frozen selection consent changed or execution did not close: %+v", frozen)
	}
	// Admission assigns the trusted HTTP contract ID; no selected path may be
	// written into the retained user command or the caller's request.
	if frozen.HTTP == nil || frozen.HTTP.ID != targetverify.ContractID(request.Target, *request.HTTP) {
		t.Fatal("retained HTTP contract was not bound to the requested target")
	}
	frozenHTTP := *frozen.HTTP
	frozenHTTP.ID = ""
	frozen.HTTP = &frozenHTTP
	if !reflect.DeepEqual(frozen, request) {
		t.Fatalf("retained request differs beyond the trusted contract ID: %+v", frozen)
	}
	if again := beginManualVerification(t, request); !reflect.DeepEqual(again, receipt) || originRequests.Load() != wantRequests || proxyConnects.Load() != wantProxy {
		t.Fatal("replaying the exact ticket created network work or changed its receipt")
	}
	if after, _ := json.Marshal(request); string(after) != string(requestBefore) {
		t.Fatal("caller request was mutated")
	}
	if !ruleauthority.Current(publicationBefore) || !reflect.DeepEqual(rulesBefore, tunnel.Rules()) || installedRoutePlanSnapshot.Load() != installedBefore {
		t.Fatal("diagnostic replaced original routing authority")
	}
	if after, err := routing.CanonicalRoutePlanSnapshotBytes(installedBefore.snapshot); err != nil || string(after) != string(snapshotBefore) {
		t.Fatal("diagnostic rewrote its Core-issued plan")
	}
	if after, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: request.ProfileID}); err != nil || !reflect.DeepEqual(after, configBefore) {
		t.Fatal("diagnostic rewrote profile rules or policy")
	}
	if after, err := RouteAttemptObservationStatusJSON(); err != nil || after != observationsBefore {
		t.Fatal("active check fed passive routing observations")
	}
	encoded, _ := json.Marshal(receipt)
	t.Logf("actual native rule-path receipt: %s", encoded)
}

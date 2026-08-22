package mihomo

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"testing"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/targetverify"
)

func TestManualRulePathsUseActualCoreCatalogAndKeepOnlyOriginal(t *testing.T) {
	manualCatalogVerificationFixture(t, nil)
	installed := installedRoutePlanSnapshot.Load()
	target := routing.TargetIdentity{Kind: routing.TargetDomain, Value: "a.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
	matched, err := tunnel.MatchManualTarget(context.Background(), &C.Metadata{Type: C.INNER, NetWork: C.TCP, Host: target.Value, DstPort: 443}, nil)
	if err != nil {
		t.Fatal(err)
	}
	template := installed.catalog.templates["AUTO"]
	if len(template.Candidates) < 2 || !reflect.DeepEqual(template.OrderedCandidates, []routing.BoundPathRef{template.OriginalPath}) ||
		installed.snapshot.CatalogExecution.AutomaticRoutingState.GrantsAutomaticRouting() {
		t.Fatal("fixture must retain global planning candidates without an execution grant")
	}
	want := []string{"AUTO"}
	if got := selectManualRulePaths(installed, matched.Resolution, target); !reflect.DeepEqual(got, want) {
		t.Fatalf("plain check expanded its original group: %v", got)
	}
	for _, names := range [][]string{{"DIRECT"}, {"test-node"}, {"AUTO", "DIRECT"}, {"AUTO", "test-node"}} {
		if _, ok := authorizeManualTargetCandidates(installed, matched.Resolution, target, names); ok {
			t.Fatalf("plain explicit candidates borrowed planning authority: %v", names)
		}
	}
	for name, change := range map[string]func(*tunnel.RouteResolution){
		"foreign-source":   func(r *tunnel.RouteResolution) { r.AuthoritySource.NativeEpoch++ },
		"foreign-original": func(r *tunnel.RouteResolution) { r.OriginalAdapter = "outside-policy" },
		"foreign-rule":     func(r *tunnel.RouteResolution) { r.RuleIndex += 999 },
		"reject":           func(r *tunnel.RouteResolution) { r.MatchedAdapterDisposition = "reject" },
	} {
		t.Run(name, func(t *testing.T) {
			r := matched.Resolution
			change(&r)
			if got := selectManualRulePaths(installed, r, target); len(got) != 0 {
				t.Fatalf("invented authority: %v", got)
			}
		})
	}
	local := matched.Resolution
	local.DestinationIP = "192.168.1.1"
	if got := selectManualRulePaths(installed, local, target); !reflect.DeepEqual(got, []string{"AUTO"}) {
		t.Fatalf("local service expanded beyond original: %v", got)
	}
	saved := template
	t.Cleanup(func() { installed.catalog.templates["AUTO"] = saved })
	for _, candidate := range template.Candidates {
		if routePlanPathTag(candidate) != "AUTO" {
			template.ForbiddenPaths = append(template.ForbiddenPaths, candidate)
		}
	}
	installed.catalog.templates["AUTO"] = template
	if got := selectManualRulePaths(installed, matched.Resolution, target); !reflect.DeepEqual(got, []string{"AUTO"}) {
		t.Fatalf("forbidden alternative selected: %v", got)
	}
	end := ruleauthority.Begin(ruleauthority.Rules)
	end()
	if got := selectManualRulePaths(installed, matched.Resolution, target); len(got) != 0 {
		t.Fatalf("stale source selected: %v", got)
	}
}

func TestManualRulePathsDirectOriginalCannotAcquireProxyCandidate(t *testing.T) {
	manualCatalogVerificationFixture(t, nil)
	installed := installedRoutePlanSnapshot.Load()
	target := routing.TargetIdentity{Kind: routing.TargetDomain, Value: "b.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
	matched, err := tunnel.MatchManualTarget(context.Background(), &C.Metadata{Type: C.INNER, NetWork: C.TCP, Host: target.Value, DstPort: target.Port}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := selectManualRulePaths(installed, matched.Resolution, target); !reflect.DeepEqual(got, []string{"DIRECT"}) {
		t.Fatalf("DIRECT rule expanded to proxy: %v", got)
	}
	for _, names := range [][]string{{"AUTO"}, {"test-node"}, {"DIRECT", "AUTO"}} {
		if _, ok := authorizeManualTargetCandidates(installed, matched.Resolution, target, names); ok {
			t.Fatalf("DIRECT rule granted a proxy comparison: %v", names)
		}
	}
}

func TestManualRulePathsExecuteOnceAndNeverRewriteFrozenConsent(t *testing.T) {
	const body = "rule-selected verified content"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, body) }))
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	request := manualCatalogVerificationFixture(t, roots)
	request.Target.Port = netip.MustParseAddrPort(server.Listener.Addr().String()).Port()
	request.CandidateTags = nil
	request.UseRulePaths = true
	sum := sha256.Sum256([]byte(body))
	request.HTTP = &targetverify.HTTPContract{Path: "/", StatusCode: 200, BodySHA256: hex.EncodeToString(sum[:]), BodyLimit: 1024}
	if admitted := beginManualVerification(t, request); admitted.Disposition != "running" {
		t.Fatal(admitted)
	}
	receipt := awaitManualVerification(t, request.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition != "running" })
	if receipt.Disposition != "completed" || receipt.ReasonCode != "checks_finished" || len(receipt.Results) != 1 || receipt.Results[0].Path != "DIRECT" || !receipt.Results[0].BodyComplete || receipt.Results[0].BodySHA256 != request.HTTP.BodySHA256 {
		t.Fatalf("rule-selected request lacked full TLS/HTTP proof: %+v", receipt)
	}
	operations.Lock()
	frozen := targetVerifications.jobs[request.Ticket.VerificationID].request
	operations.Unlock()
	if !frozen.UseRulePaths || len(frozen.CandidateTags) != 0 {
		t.Fatalf("frozen consent rewritten: %+v", frozen)
	}
	if again := beginManualVerification(t, request); !reflect.DeepEqual(again, receipt) {
		t.Fatal("same ticket changed receipt")
	}
	manual := request
	manual.UseRulePaths = false
	manual.CandidateTags = []string{"DIRECT"}
	raw, _ := json.Marshal(manual)
	if _, err := BeginTargetVerificationJSON(string(raw)); err == nil {
		t.Fatal("same ticket changed path-selection consent")
	}
	mixed := request
	mixed.CandidateTags = []string{"DIRECT"}
	raw, _ = json.Marshal(mixed)
	if _, err := BeginTargetVerificationJSON(string(raw)); err == nil {
		t.Fatal("automatic selection accepted explicit candidates")
	}
}

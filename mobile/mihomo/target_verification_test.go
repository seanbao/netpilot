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
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/targetverify"
)

func manualVerificationFixture(t *testing.T, roots *x509.CertPool) (*mobileDNSRecoveryFixture, targetVerificationBegin) {
	t.Helper()
	return manualVerificationFixtureWithIPv6(t, roots, false)
}

func manualVerificationFixtureWithIPv6(t *testing.T, roots *x509.CertPool, ipv6 bool) (*mobileDNSRecoveryFixture, targetVerificationBegin) {
	t.Helper()
	isolateTemporaryTargetNativeFence(t)
	f := mobileDNSRecoveryWithIPv6(t, ipv6)
	oldRules, oldRuleProviders, oldProxies, oldProviders, oldMode := tunnel.Rules(), tunnel.RuleProviders(), tunnel.Proxies(), tunnel.Providers(), tunnel.Mode()
	oldInstalled := installedRoutePlanSnapshot.Load()
	operations.Lock()
	oldLedger := targetVerifications
	targetVerifications = &targetVerificationLedger{engine: targetverify.New(roots), jobs: make(map[string]*targetVerificationJob)}
	operations.Unlock()
	t.Cleanup(func() {
		operations.Lock()
		active := targetVerifications.active
		if active != nil {
			active.cancel()
		}
		operations.Unlock()
		if active != nil {
			deadline := time.Now().Add(time.Second)
			for time.Now().Before(deadline) {
				operations.Lock()
				done := targetVerifications.active == nil
				operations.Unlock()
				if done {
					break
				}
				time.Sleep(time.Millisecond)
			}
		}
		operations.Lock()
		if targetVerifications.active != nil {
			t.Error("verification cleanup did not finish")
		}
		targetVerifications = oldLedger
		operations.Unlock()
		installedRoutePlanSnapshot.Store(oldInstalled)
		tunnel.UpdateRules(oldRules, nil, oldRuleProviders)
		tunnel.UpdateProxies(oldProxies, oldProviders)
		tunnel.SetMode(oldMode)
	})
	installedRoutePlanSnapshot.Store(nil)
	snapshot := mobileRoutePlanSnapshotWithNetwork(t, "profile-verify", 1, "network:manual", 1, 2)
	snapshot.DNSEpoch = 3
	snapshot.ContentSHA256 = ""
	encoded, _ := json.Marshal(snapshot)
	sum := sha256.Sum256(encoded)
	snapshot.ContentSHA256 = "sha256:" + hex.EncodeToString(sum[:])
	if _, err := InstallRoutePlanSnapshotForOwnerJSON(mobileRoutePlanSnapshotPayload(t, snapshot), f.source.OwnerEpoch); err != nil {
		t.Fatal(err)
	}
	if original := routePlanPathTag(snapshot.DefaultEntry.Constraint.OriginalPath); original != "DIRECT" {
		t.Fatalf("fixture original: %s", original)
	}
	tunnel.SetMode(tunnel.Rule)
	tunnel.UpdateProxies(map[string]C.Proxy{"DIRECT": adapter.NewProxy(outbound.NewDirect()), "REJECT": adapter.NewProxy(outbound.NewReject())}, nil)
	tunnel.UpdateRules([]C.Rule{RC.NewMatch("DIRECT")}, nil, nil)
	return f, targetVerificationBegin{Ticket: targetVerificationTicket{VerificationID: "verify:one", Source: f.source, RouteSnapshotSHA256: snapshot.ContentSHA256, RouteSnapshotGeneration: snapshot.Generation}, ProfileID: "profile-verify",
		Target: routing.TargetIdentity{Kind: routing.TargetIPv4, Value: "127.0.0.1", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyIPv4}, CandidateTags: []string{"DIRECT"}, TimeoutMS: 3_000, DeadlineUnixMS: time.Now().Add(3 * time.Second).UnixMilli()}
}

type manualCountingProxy struct {
	C.Proxy
	calls atomic.Int64
}

func (p *manualCountingProxy) DialContext(context.Context, *C.Metadata) (C.Conn, error) {
	p.calls.Add(1)
	return nil, io.EOF
}

func TestManualVerificationCancellationBeforeAdmissionPreventsLateNetworkWork(t *testing.T) {
	_, request := manualVerificationFixture(t, nil)
	proxy := &manualCountingProxy{Proxy: adapter.NewProxy(outbound.NewDirect())}
	tunnel.UpdateProxies(map[string]C.Proxy{"DIRECT": proxy}, nil)
	ticket, _ := json.Marshal(request.Ticket)
	before, err := CancelTargetVerificationJSON(string(ticket))
	if err != nil {
		t.Fatal(err)
	}
	beginManualVerification(t, request)
	result := awaitManualVerification(t, request.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition != "running" })
	if proxy.calls.Load() != 0 || result.Disposition != "cancelled" || result.ReasonCode != "cancelled_before_admission" {
		t.Fatalf("cancelled ticket admitted work: calls=%d receipt=%+v", proxy.calls.Load(), result)
	}
	after, err := TargetVerificationStatusJSON(string(ticket))
	if err != nil || before != after {
		t.Fatalf("late Begin changed the original cancellation receipt: %v", err)
	}
}

func TestManualVerificationJSONRejectsAmbiguousFenceAndKeepsUint64Exact(t *testing.T) {
	_, request := manualVerificationFixture(t, nil)
	request.Ticket.RouteSnapshotGeneration = 1<<63 + 1
	payload, _ := json.Marshal(request)
	var decoded targetVerificationBegin
	if err := decodeTargetVerification(string(payload), &decoded); err != nil || decoded.Ticket.RouteSnapshotGeneration != request.Ticket.RouteSnapshotGeneration || len(decoded.CandidateTags) != 1 {
		t.Fatalf("array or exact integer rejected: %+v %v", decoded, err)
	}
	for _, bad := range []string{
		strings.Replace(string(payload), `"verification_id":`, `"verification_id":"shadow","verification_id":`, 1),
		strings.Replace(string(payload), `"candidate_tags":["DIRECT"]`, `"candidate_tags":["DIRECT"],"candidate_tags":["OTHER"]`, 1),
		strings.Replace(string(payload), `"timeout_ms":3000`, `"timeout_ms":3000,"root_ca":"untrusted"`, 1),
		string(payload) + ` {}`,
	} {
		if err := decodeTargetVerification(bad, &decoded); err == nil {
			t.Fatal("ambiguous or expanded request accepted")
		}
	}
}

func beginManualVerification(t *testing.T, request targetVerificationBegin) targetVerificationReceipt {
	t.Helper()
	raw, _ := json.Marshal(request)
	encoded, err := BeginTargetVerificationJSON(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	var receipt targetVerificationReceipt
	if err := json.Unmarshal([]byte(encoded), &receipt); err != nil {
		t.Fatal(err)
	}
	return receipt
}
func readManualVerification(t *testing.T, ticket targetVerificationTicket) targetVerificationReceipt {
	t.Helper()
	raw, _ := json.Marshal(ticket)
	encoded, err := TargetVerificationStatusJSON(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	var receipt targetVerificationReceipt
	if err := json.Unmarshal([]byte(encoded), &receipt); err != nil {
		t.Fatal(err)
	}
	return receipt
}
func awaitManualVerification(t *testing.T, ticket targetVerificationTicket, predicate func(targetVerificationReceipt) bool) targetVerificationReceipt {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		r := readManualVerification(t, ticket)
		if predicate(r) {
			return r
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("verification receipt deadline")
	return targetVerificationReceipt{}
}

func TestManualVerificationRealNativeTLSAndFullHTTPBodyWithoutLearning(t *testing.T) {
	body := "complete controlled native verification body\n"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.RawQuery != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected business credentials or method")
		}
		_, _ = io.WriteString(w, body)
	}))
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	_, request := manualVerificationFixture(t, roots)
	address := netip.MustParseAddrPort(server.Listener.Addr().String())
	request.Target.Port = address.Port()
	sum := sha256.Sum256([]byte(body))
	request.HTTP = &targetverify.HTTPContract{Path: "/", StatusCode: 200, BodySHA256: hex.EncodeToString(sum[:]), BodyLimit: 1024}
	before, err := RouteAttemptObservationStatusJSON()
	if err != nil {
		t.Fatal(err)
	}
	if r := beginManualVerification(t, request); r.Disposition != "running" {
		t.Fatalf("not admitted: %+v", r)
	}
	completed := awaitManualVerification(t, request.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition != "running" })
	if completed.Disposition != "completed" || completed.ManualScope != manualTargetVerificationScope || len(completed.Results) != 1 {
		t.Fatalf("bad result: %+v", completed)
	}
	r := completed.Results[0]
	if !r.ContextValid || !r.BodyComplete || r.BodyBytes != int64(len(body)) || r.BodySHA256 != request.HTTP.BodySHA256 || len(r.CertificateSHA256) != 64 || r.HTTPContractID == "" || r.HTTPStatus != 200 || len(r.ActualChain) == 0 {
		t.Fatalf("TLS/payload proof incomplete: %+v", r)
	}
	if len(r.Layers) != 3 || r.Layers[0].Outcome != "returned_connection" || r.Layers[1].Outcome != "verified" || r.Layers[2].Outcome != "verified" {
		t.Fatalf("layer semantics: %+v", r.Layers)
	}
	after, _ := RouteAttemptObservationStatusJSON()
	if after != before {
		t.Fatal("manual verification wrote target-learning dial observations")
	}
	replay := beginManualVerification(t, request)
	if fmt.Sprint(replay) != fmt.Sprint(completed) {
		t.Fatal("exact retry changed receipt")
	}
	request.CandidateTags = []string{"AUTO"}
	raw, _ := json.Marshal(request)
	if _, err := BeginTargetVerificationJSON(string(raw)); err == nil {
		t.Fatal("same ticket accepted changed requested path")
	}
}

func TestManualVerificationConcreteRulesCannotBorrowMATCHCandidates(t *testing.T) {
	_, request := manualVerificationFixture(t, nil)
	request.Target = routing.TargetIdentity{Kind: routing.TargetDomain, Value: "fixed.controlled.test", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
	tunnel.UpdateRules([]C.Rule{RC.NewDomain(request.Target.Value, "DIRECT"), RC.NewMatch("DIRECT")}, nil, nil)
	beginManualVerification(t, request)
	r := awaitManualVerification(t, request.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition != "running" })
	if r.Disposition != "rejected" || r.ReasonCode != "candidate_not_authorized" || len(r.Results) != 0 {
		t.Fatalf("unregistered concrete rule borrowed MATCH: %+v", r)
	}
	request.Ticket.VerificationID = "verify:reject"
	tunnel.UpdateRules([]C.Rule{RC.NewDomain(request.Target.Value, "REJECT"), RC.NewMatch("DIRECT")}, nil, nil)
	beginManualVerification(t, request)
	r = awaitManualVerification(t, request.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition != "running" })
	if r.ReasonCode != "rule_rejected" {
		t.Fatalf("explicit reject bypassed: %+v", r)
	}
}

type manualBlockingProxy struct {
	C.Proxy
	entered chan struct{}
	release chan struct{}
	peer    chan net.Conn
}

func (p *manualBlockingProxy) DialContext(context.Context, *C.Metadata) (C.Conn, error) {
	close(p.entered)
	<-p.release
	left, right := net.Pipe()
	p.peer <- right
	return outbound.NewConn(left, p), nil
}

func TestManualVerificationCancellationRetainsActiveSlotUntilActualNativeCleanup(t *testing.T) {
	_, request := manualVerificationFixture(t, nil)
	p := &manualBlockingProxy{Proxy: adapter.NewProxy(outbound.NewDirect()), entered: make(chan struct{}), release: make(chan struct{}), peer: make(chan net.Conn, 1)}
	tunnel.UpdateProxies(map[string]C.Proxy{"DIRECT": p}, nil)
	beginManualVerification(t, request)
	select {
	case <-p.entered:
	case <-time.After(time.Second):
		t.Fatal("native dial not entered")
	}
	raw, _ := json.Marshal(request.Ticket)
	if _, err := CancelTargetVerificationJSON(string(raw)); err != nil {
		t.Fatal(err)
	}
	pending := awaitManualVerification(t, request.Ticket, func(r targetVerificationReceipt) bool { return r.NativeCallsPending })
	if pending.Disposition != "running" || pending.ReasonCode != "cleanup_pending" {
		t.Fatalf("false cleanup: %+v", pending)
	}
	other := request
	other.Ticket.VerificationID = "verify:other"
	if rejected := beginManualVerification(t, other); rejected.ReasonCode != "capacity_exhausted" {
		t.Fatalf("cancel released worker capacity: %+v", rejected)
	}
	close(p.release)
	peer := <-p.peer
	defer peer.Close()
	_ = peer.SetReadDeadline(time.Now().Add(time.Second))
	b := make([]byte, 1)
	if n, err := peer.Read(b); n != 0 || err != io.EOF {
		t.Fatalf("late adapter connection leaked: %d %v", n, err)
	}
	r := awaitManualVerification(t, request.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition != "running" })
	if r.Disposition != "cancelled" || r.NativeCallsPending {
		t.Fatalf("cleanup receipt: %+v", r)
	}
}

func TestManualVerificationOwnerChangeCancelsRealTLSReadAndPreservesHistoricalReceipt(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		close(entered)
		<-release
		_, _ = io.WriteString(w, "late")
	}))
	defer server.Close()
	defer close(release)
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	f, request := manualVerificationFixture(t, roots)
	request.Target.Port = netip.MustParseAddrPort(server.Listener.Addr().String()).Port()
	sum := sha256.Sum256([]byte("late"))
	request.HTTP = &targetverify.HTTPContract{Path: "/", StatusCode: 200, BodySHA256: hex.EncodeToString(sum[:]), BodyLimit: 1024}
	beginManualVerification(t, request)
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("TLS request not entered")
	}
	next := f.source
	next.OwnerEpoch = "rm1:" + strings.Repeat("e", 32) + ":2"
	installMobileDNSSource(t, next)
	r := awaitManualVerification(t, request.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition != "running" })
	if r.Disposition != "cancelled" || r.ReasonCode != "context_changed" || len(r.Results) != 1 || r.Results[0].ContextValid {
		t.Fatalf("stale TLS result accepted: %+v", r)
	}
	if replay := beginManualVerification(t, request); fmt.Sprint(replay) != fmt.Sprint(r) {
		t.Fatal("owner change destroyed exact historical receipt")
	}
}

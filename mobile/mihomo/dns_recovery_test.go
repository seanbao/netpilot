package mihomo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/dialer"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/dns"
	D "github.com/miekg/dns"
)

type mobileDNSRecoveryFixture struct {
	r        dns.Resolvers
	mode     atomic.Int32
	queries  atomic.Int32
	answerIP atomic.Value
	arrived  chan struct{}
	release  chan struct{}
	source   resolver.DNSObservationSource
}

func mobileDNSRecovery(t *testing.T) *mobileDNSRecoveryFixture {
	t.Helper()
	return mobileDNSRecoveryWithIPv6(t, false)
}

func mobileDNSRecoveryWithIPv6(t *testing.T, ipv6 bool) *mobileDNSRecoveryFixture {
	t.Helper()
	f := &mobileDNSRecoveryFixture{arrived: make(chan struct{}, 8), release: make(chan struct{})}
	f.answerIP.Store("192.0.2.95")
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ready := make(chan struct{})
	done := make(chan error, 1)
	server := &D.Server{PacketConn: pc, NotifyStartedFunc: func() { close(ready) }, Handler: D.HandlerFunc(func(w D.ResponseWriter, q *D.Msg) {
		f.queries.Add(1)
		mode := f.mode.Load()
		if mode == 2 {
			f.arrived <- struct{}{}
			<-f.release
		}
		reply := new(D.Msg)
		reply.SetReply(q)
		if mode == 0 {
			reply.Rcode = D.RcodeNameError
			reply.Ns = []D.RR{&D.SOA{Hdr: D.RR_Header{Name: q.Question[0].Name, Rrtype: D.TypeSOA, Class: D.ClassINET, Ttl: 120}, Ns: "ns.controlled.test.", Mbox: "admin.controlled.test.", Minttl: 120}}
		} else if ipv6 && q.Question[0].Qtype == D.TypeAAAA {
			reply.Answer = []D.RR{&D.AAAA{Hdr: D.RR_Header{Name: q.Question[0].Name, Rrtype: D.TypeAAAA, Class: D.ClassINET, Ttl: 60}, AAAA: net.IPv6loopback}}
		} else {
			reply.Answer = []D.RR{&D.A{Hdr: D.RR_Header{Name: q.Question[0].Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}, A: net.ParseIP(f.answerIP.Load().(string))}}
		}
		_ = w.WriteMsg(reply)
	})}
	go func() { done <- server.ActivateAndServe() }()
	<-ready
	f.r = dns.NewResolver(dns.Config{IPv6: ipv6, Main: []dns.NameServer{{Net: "udp", Addr: pc.LocalAddr().String()}}})
	operations.Lock()
	previousPublication := dnsSystemDNSPublicationToken
	dnsSystemDNSPublicationToken = freshDNSRuntimeToken()
	previousLedger := dnsRecoveryLedger
	dnsRecoveryLedger = newDNSRecoveryLedger()
	previousCapture, previousToken, previousArtifact, previousResolver := dnsCapture, dnsRuntimeToken, dnsLoadedArtifactSHA256, resolver.DefaultResolver
	state.mu.Lock()
	previousInit, previousLoaded := state.initialized, state.configLoaded
	previousPlatform := state.platform
	state.initialized, state.configLoaded = true, true
	state.platform = testPlatform{}
	state.mu.Unlock()
	dnsCapture = nil
	dnsRuntimeToken = freshDNSRuntimeToken()
	noteDNSLoadedArtifact("controlled mobile recovery config")
	resolver.DefaultResolver = f.r
	operations.Unlock()
	t.Cleanup(func() {
		operations.Lock()
		invalidateDNSCaptureLocked()
		dnsSystemDNSPublicationToken = previousPublication
		dnsRecoveryLedger = previousLedger
		dnsCapture, dnsRuntimeToken, dnsLoadedArtifactSHA256, resolver.DefaultResolver = previousCapture, previousToken, previousArtifact, previousResolver
		state.mu.Lock()
		state.initialized, state.configLoaded = previousInit, previousLoaded
		state.platform = previousPlatform
		state.mu.Unlock()
		if previousCapture != nil {
			_ = resolver.SetDNSObservationSource(previousCapture.source)
		}
		operations.Unlock()
		close(f.release)
		_ = server.Shutdown()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	source := resolver.DNSObservationSource{OwnerEpoch: "rm1:" + strings.Repeat("c", 32) + ":1", ArtifactSHA256: dnsLoadedArtifactSHA256, AndroidNetworkGeneration: 1, NetworkGeneration: 2, DNSEpoch: 3, NetworkContextID: "dns-network-v1:1:2", DNSContextID: "dns-network-v1:1:2:dns:3"}
	f.source = installMobileDNSSource(t, source)
	return f
}
func installMobileDNSSource(t *testing.T, source resolver.DNSObservationSource) resolver.DNSObservationSource {
	t.Helper()
	source.CaptureID = ""
	encoded, _ := DNSCaptureStatusJSON()
	var before dnsCaptureStatus
	_ = json.Unmarshal([]byte(encoded), &before)
	request, _ := json.Marshal(dnsCaptureInstall{ExpectedRuntimeToken: before.RuntimeToken, ExpectedSystemDNSPublicationToken: before.SystemDNSPublicationToken, Source: source})
	encoded, err := InstallDNSCaptureContextJSON(string(request))
	if err != nil {
		t.Fatal(err)
	}
	var after dnsCaptureStatus
	_ = json.Unmarshal([]byte(encoded), &after)
	return after.Source
}
func (f *mobileDNSRecoveryFixture) request(t *testing.T, host string) dnsRecoveryRequest {
	t.Helper()
	if _, err := f.r.LookupIPv4(context.Background(), host); !errors.Is(err, resolver.ErrIPNotFound) {
		t.Fatalf("controlled DNS failure absent: %v", err)
	}
	var trigger resolver.DNSObservation
	dnsRecoveryTriggers.Lock()
	for _, o := range dnsRecoveryTriggers.items {
		if o.Host == host && o.DNSObservationSource == f.source && o.Phase == "dns_exchange" {
			trigger = o
		}
	}
	dnsRecoveryTriggers.Unlock()
	if trigger.OperationID == "" {
		t.Fatal("native failure did not retain an admissible trigger")
	}
	return dnsRecoveryRequest{Source: f.source, RecoveryID: "recover:" + host, TriggerOperationID: trigger.OperationID, CandidateID: configuredDNSRecoveryCandidate, Host: host, QueryType: D.TypeA, DeadlineUnixMS: time.Now().Add(3 * time.Second).UnixMilli(), MaxExchanges: 2}
}
func runMobileDNSRecovery(t *testing.T, request dnsRecoveryRequest) dnsRecoveryReceipt {
	t.Helper()
	payload, _ := json.Marshal(request)
	encoded, err := RunDNSRecoveryJSON(string(payload))
	if err != nil {
		t.Fatal(err)
	}
	var receipt dnsRecoveryReceipt
	if err = json.Unmarshal([]byte(encoded), &receipt); err != nil {
		t.Fatal(err)
	}
	return receipt
}

func TestMobileDNSRecoveryExactReceiptAndAppliedResultReachNextNativeRequest(t *testing.T) {
	f := mobileDNSRecovery(t)
	request := f.request(t, "applied.controlled.test")
	f.mode.Store(1)
	receipt := runMobileDNSRecovery(t, request)
	if receipt.Disposition != "applied" || !receipt.CacheApplied || receipt.ExchangeAttempts != 1 {
		t.Fatalf("receipt=%+v", receipt)
	}
	if replay := runMobileDNSRecovery(t, request); replay != receipt || f.queries.Load() != 2 {
		t.Fatal("uncertain receipt retry repeated DNS or changed receipt")
	}
	ips, err := f.r.LookupIPv4(context.Background(), request.Host)
	if err != nil || len(ips) != 1 || ips[0].String() != "192.0.2.95" || f.queries.Load() != 2 {
		t.Fatalf("next native request not repaired: %v %v wire=%d", ips, err, f.queries.Load())
	}
	var linked bool
	dnsObservations.mu.Lock()
	for i := 0; i < dnsObservations.size; i++ {
		o := dnsObservations.ring[(dnsObservations.head+i)%len(dnsObservations.ring)].Observation
		if o.RecoveryID == request.RecoveryID && o.RecoveryTriggerOperationID == request.TriggerOperationID && o.Phase == "dns_exchange" && o.Stage == "completed" && o.Outcome == "response" && o.DNSObservationSource == request.Source {
			linked = true
		}
	}
	dnsObservations.mu.Unlock()
	if !linked {
		t.Fatal("recovery result lost immutable trigger/source lineage")
	}
	request.MaxExchanges++
	payload, _ := json.Marshal(request)
	if _, err := RunDNSRecoveryJSON(string(payload)); err == nil {
		t.Fatal("changed duplicate ticket executed")
	}
}

func TestMobileDNSRecoveryRetainsExactReceiptAfterOwnerReplacement(t *testing.T) {
	f := mobileDNSRecovery(t)
	request := f.request(t, "retained.controlled.test")
	f.mode.Store(1)
	receipt := runMobileDNSRecovery(t, request)
	next := f.source
	next.OwnerEpoch = "rm1:" + strings.Repeat("d", 32) + ":2"
	f.source = installMobileDNSSource(t, next)
	if replay := runMobileDNSRecovery(t, request); replay != receipt || f.queries.Load() != 2 {
		t.Fatal("owner replacement lost the original terminal receipt or repeated DNS")
	}
	encoded, err := DNSRecoveryStatusJSON(request.Source.OwnerEpoch, request.Source.CaptureID, request.RecoveryID)
	var historical dnsRecoveryReceipt
	_ = json.Unmarshal([]byte(encoded), &historical)
	if err != nil || historical != receipt || f.queries.Load() != 2 {
		t.Fatal("read-only query lost historical receipt")
	}
	encoded, err = DNSRecoveryStatusJSON(request.Source.OwnerEpoch, request.Source.CaptureID, "unknown:receipt")
	_ = json.Unmarshal([]byte(encoded), &historical)
	if err != nil || historical.Disposition != "not_found" || f.queries.Load() != 2 {
		t.Fatal("unknown receipt query executed network work")
	}
}

func TestMobileDNSRecoveryOwnerReplacementCannotResetProcessBudget(t *testing.T) {
	f := mobileDNSRecovery(t)
	for i := 0; i < 4; i++ {
		f.mode.Store(0)
		request := f.request(t, fmt.Sprintf("budget%d.controlled.test", i))
		f.mode.Store(1)
		if got := runMobileDNSRecovery(t, request); !got.CacheApplied {
			t.Fatalf("seed receipt: %+v", got)
		}
	}
	next := f.source
	next.OwnerEpoch = "rm1:" + strings.Repeat("e", 32) + ":2"
	f.source = installMobileDNSSource(t, next)
	f.mode.Store(0)
	request := f.request(t, "budget-next.controlled.test")
	f.mode.Store(1)
	before := f.queries.Load()
	payload, _ := json.Marshal(request)
	if _, err := RunDNSRecoveryJSON(string(payload)); err == nil || !strings.Contains(err.Error(), "budget") {
		t.Fatalf("owner replacement reset the process admission budget: %v", err)
	}
	if f.queries.Load() != before {
		t.Fatal("budget rejection issued a DNS query")
	}
}

func TestMobileDNSCaptureRequiresExactSuccessfulSystemDNSPublication(t *testing.T) {
	f := mobileDNSRecovery(t)
	original := applySystemDNSUpdate
	t.Cleanup(func() { applySystemDNSUpdate = original })
	applySystemDNSUpdate = func([]string) error { return nil }
	old := dnsSystemDNSPublicationToken
	token, err := UpdateSystemDNSForObservation("192.0.2.53")
	if err != nil || token == "" || token == old {
		t.Fatalf("successful publication did not return its exact new token: %s %v", token, err)
	}
	encoded, _ := DNSCaptureStatusJSON()
	var status dnsCaptureStatus
	_ = json.Unmarshal([]byte(encoded), &status)
	source := f.source
	source.CaptureID = ""
	install := dnsCaptureInstall{ExpectedRuntimeToken: status.RuntimeToken, ExpectedSystemDNSPublicationToken: old, Source: source}
	payload, _ := json.Marshal(install)
	if _, err := InstallDNSCaptureContextJSON(string(payload)); err == nil {
		t.Fatal("observed network could reuse a different DNS publication")
	}
	install.ExpectedSystemDNSPublicationToken = token
	payload, _ = json.Marshal(install)
	if _, err := InstallDNSCaptureContextJSON(string(payload)); err != nil {
		t.Fatal(err)
	}
	applySystemDNSUpdate = func([]string) error { return errors.New("controlled publication failure") }
	if _, err := UpdateSystemDNSForObservation("192.0.2.54"); err == nil {
		t.Fatal("fixture did not fail publication")
	}
	if dnsSystemDNSPublicationToken != "" || dnsCapture != nil {
		t.Fatal("uncertain DNS publication retained capture authority")
	}
}

func TestMobileDNSRecoveryCancellationBeforeNativeAdmissionFencesLateRun(t *testing.T) {
	f := mobileDNSRecovery(t)
	request := f.request(t, "cancel-before.controlled.test")
	f.mode.Store(1)
	before := f.queries.Load()
	if err := CancelDNSRecovery(request.Source.OwnerEpoch, request.Source.CaptureID, request.RecoveryID); err != nil {
		t.Fatal(err)
	}
	if receipt := runMobileDNSRecovery(t, request); receipt.Disposition != "cancelled" || receipt.CacheApplied || receipt.ExchangeAttempts != 0 {
		t.Fatalf("late admission ignored cancellation: %+v", receipt)
	}
	if f.queries.Load() != before {
		t.Fatal("cancelled admission issued DNS")
	}
}

func TestMobileDNSRecoveryOwnerReplacementCancelsLateReplyAndCannotClearSuccessor(t *testing.T) {
	f := mobileDNSRecovery(t)
	request := f.request(t, "late.controlled.test")
	f.mode.Store(2)
	payload, _ := json.Marshal(request)
	done := make(chan string, 1)
	go func() {
		receipt, err := RunDNSRecoveryJSON(string(payload))
		if err != nil {
			done <- "error"
		} else {
			done <- receipt
		}
	}()
	<-f.arrived
	next := f.source
	next.OwnerEpoch = "rm1:" + strings.Repeat("d", 32) + ":2"
	next = installMobileDNSSource(t, next)
	if next.CaptureID == f.source.CaptureID {
		t.Fatal("owner replacement reused source capture")
	}
	select {
	case encoded := <-done:
		var receipt dnsRecoveryReceipt
		_ = json.Unmarshal([]byte(encoded), &receipt)
		if receipt.CacheApplied || receipt.Disposition != "cancelled" {
			t.Fatalf("late result applied: %s", encoded)
		}
	case <-time.After(time.Second):
		t.Fatal("old owner recovery not cancelled")
	}
	_ = ClearDNSCaptureContext(f.source.OwnerEpoch)
	status, _ := DNSCaptureStatusJSON()
	var current dnsCaptureStatus
	_ = json.Unmarshal([]byte(status), &current)
	if current.Source != next {
		t.Fatal("late clear revoked successor")
	}
	if _, err := f.r.LookupIPv4(context.Background(), request.Host); !errors.Is(err, resolver.ErrIPNotFound) {
		t.Fatal("late recovery changed ordinary cache")
	}
}

func TestMobileDNSRecoveryAuthorizationTriggerAndInstallCASFailBeforeDial(t *testing.T) {
	f := mobileDNSRecovery(t)
	request := f.request(t, "denied.controlled.test")
	f.mode.Store(1)
	request.CandidateID = "unconfigured_public_dns"
	payload, _ := json.Marshal(request)
	if _, err := RunDNSRecoveryJSON(string(payload)); err == nil || f.queries.Load() != 1 {
		t.Fatal("unconfigured recovery candidate dialled")
	}
	request.CandidateID = configuredDNSRecoveryCandidate
	request.TriggerOperationID = "unknown:trigger"
	payload, _ = json.Marshal(request)
	if _, err := RunDNSRecoveryJSON(string(payload)); err == nil || f.queries.Load() != 1 {
		t.Fatal("unobserved trigger authorized a recovery")
	}
	status, _ := DNSCaptureStatusJSON()
	var before dnsCaptureStatus
	_ = json.Unmarshal([]byte(status), &before)
	operations.Lock()
	invalidateDNSCaptureLocked()
	operations.Unlock()
	source := f.source
	source.CaptureID = ""
	install, _ := json.Marshal(dnsCaptureInstall{ExpectedRuntimeToken: before.RuntimeToken, ExpectedSystemDNSPublicationToken: before.SystemDNSPublicationToken, Source: source})
	if _, err := InstallDNSCaptureContextJSON(string(install)); err == nil {
		t.Fatal("network publication token CAS accepted stale install")
	}
	if _, err := InstallDNSCaptureContextJSON(`{"expected_runtime_token":"a","expected_runtime_token":"b"}`); err == nil {
		t.Fatal("ambiguous duplicate publication key accepted")
	}
}

func TestMobileDNSRecoveryExplicitCancelAndNetworkRevocationCannotApply(t *testing.T) {
	for _, change := range []string{"explicit_cancel", "network_dns_change", "artifact_change"} {
		t.Run(change, func(t *testing.T) {
			f := mobileDNSRecovery(t)
			request := f.request(t, "revoke.controlled.test")
			f.mode.Store(2)
			payload, _ := json.Marshal(request)
			done := make(chan string, 1)
			go func() {
				encoded, err := RunDNSRecoveryJSON(string(payload))
				if err != nil {
					done <- "error"
				} else {
					done <- encoded
				}
			}()
			<-f.arrived
			if duplicate := runMobileDNSRecovery(t, request); duplicate.Disposition != "running" || f.queries.Load() != 2 {
				t.Fatal("concurrent exact retry issued another query")
			}
			switch change {
			case "explicit_cancel":
				_ = CancelDNSRecovery(request.Source.OwnerEpoch, request.Source.CaptureID, request.RecoveryID)
			case "network_dns_change":
				// Exercise the public physical-publication revocation, not runtime teardown.
				if err := InvalidateDNSCaptureForPublication(dnsSystemDNSPublicationToken); err != nil {
					t.Fatal(err)
				}
			case "artifact_change":
				// Config apply revokes before publication, including post-publish errors.
				operations.Lock()
				invalidateDNSCaptureLocked()
				noteDNSLoadedArtifact("replacement loaded artifact")
				operations.Unlock()
			}
			select {
			case encoded := <-done:
				var receipt dnsRecoveryReceipt
				_ = json.Unmarshal([]byte(encoded), &receipt)
				if receipt.CacheApplied || receipt.Disposition != "cancelled" || receipt.ExchangeAttempts != 1 {
					t.Fatalf("revocation=%s receipt=%s", change, encoded)
				}
			case <-time.After(time.Second):
				t.Fatal("recovery did not stop after revocation")
			}
			if _, err := f.r.LookupIPv4(context.Background(), request.Host); !errors.Is(err, resolver.ErrIPNotFound) {
				t.Fatal("revoked answer replaced existing cache")
			}
		})
	}
}

func TestMobileDNSRecoveryWindowBudgetAndIdempotentCaptureCannotBeReset(t *testing.T) {
	f := mobileDNSRecovery(t)
	for i := 0; i < 5; i++ {
		f.mode.Store(0)
		request := f.request(t, fmt.Sprintf("budget%d.controlled.test", i))
		f.mode.Store(1)
		if again := installMobileDNSSource(t, f.source); again != f.source {
			t.Fatal("same source install reset capture and budget")
		}
		if i < 4 {
			if receipt := runMobileDNSRecovery(t, request); !receipt.CacheApplied {
				t.Fatalf("allowed recovery %d failed: %+v", i, receipt)
			}
		} else {
			before := f.queries.Load()
			payload, _ := json.Marshal(request)
			if _, err := RunDNSRecoveryJSON(string(payload)); err == nil || f.queries.Load() != before {
				t.Fatal("window budget reset or performed another exchange")
			}
		}
	}
}

func TestMobileDNSRecoveryEnablesFollowingOrdinaryHostnameTCPRequest(t *testing.T) {
	f := mobileDNSRecovery(t)
	f.answerIP.Store("127.0.0.1")
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	served := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			served <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(time.Second))
		_, err = io.WriteString(conn, "controlled-application-response-complete\n")
		served <- err
	}()
	request := f.request(t, "business.controlled.test")
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	address := net.JoinHostPort(request.Host, port)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// A bare component dialer deliberately defaults to ProxyServerHostResolver
	// (bootstrap). This application fixture uses the installed normal resolver.
	if conn, err := dialer.DialContext(ctx, "tcp4", address, dialer.WithResolver(resolver.DefaultResolver)); err == nil {
		conn.Close()
		t.Fatal("cached DNS failure unexpectedly reached application endpoint")
	}
	f.mode.Store(1)
	if receipt := runMobileDNSRecovery(t, request); !receipt.CacheApplied {
		t.Fatalf("recovery=%+v", receipt)
	}
	conn, err := dialer.DialContext(ctx, "tcp4", address, dialer.WithResolver(resolver.DefaultResolver))
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	body, err := io.ReadAll(conn)
	conn.Close()
	if err != nil || string(body) != "controlled-application-response-complete\n" || f.queries.Load() != 2 {
		t.Fatalf("ordinary hostname request after recovery: %q %v queries=%d", body, err, f.queries.Load())
	}
	if err := <-served; err != nil {
		t.Fatal(err)
	}
}

package mihomo

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	nativeprofile "github.com/metacubex/mihomo/component/profile"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	nativeconfig "github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	nativeDNS "github.com/metacubex/mihomo/dns"
	nativeroute "github.com/metacubex/mihomo/hub/route"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/model"
)

// Real Native sockets and Core ordinary persistence; retained TUN/packet ingress
// are host fixtures, not Android TUN or granted optimization proof.
func TestOrdinaryManualSelectorChangeKeepsFreshNativeObservationSource(t *testing.T) {
	ordinaryManualSelectorSourceActual(t, true)
}

func TestOrdinaryDirectSelectorSetNeedsStructuralCatalogRefreshDiagnostic(t *testing.T) {
	ordinaryManualSelectorSourceActual(t, false)
}

func TestOrdinaryAuthenticatedManualSelectorCaptureFailureKeepsSuccessfulSelection(t *testing.T) {
	ordinaryManualSelectorSourceActual(t, true, true)
}

func TestOrdinaryAuthenticatedManualSelectorRetiredPendingDoesNotBlockFreshRows(t *testing.T) {
	ordinaryManualSelectorSourceActual(t, true, false, true)
}

func TestOrdinaryPendingSourceRetirementRequiresStablePublication(t *testing.T) {
	original := ruleauthority.Read().Source()
	if original.NativeEpoch == 0 || ordinaryObservationSourceReplaced(original) || ordinaryObservationSourceReplaced(ruleauthority.Source{}) {
		t.Fatal("current or unknown source classified as retired")
	}
	finish := ruleauthority.Begin(ruleauthority.Proxies)
	t.Cleanup(finish)
	if ordinaryObservationSourceReplaced(original) {
		t.Fatal("in-progress structural writer classified as permanent retirement")
	}
	finish()
	if !ordinaryObservationSourceReplaced(original) || ordinaryObservationSourceReplaced(ruleauthority.Read().Source()) {
		t.Fatal("stable replacement did not isolate only the old source")
	}
}

func ordinaryManualSelectorSourceActual(t *testing.T, authenticatedHTTP bool, failureCase ...bool) {
	captureFailure := len(failureCase) > 0 && failureCase[0]
	retainedPending := len(failureCase) > 1 && failureCase[1]
	ordinarySelectorSourceActual(t, authenticatedHTTP, captureFailure, retainedPending, nil)
}

func ordinarySelectorSourceActual(t *testing.T, authenticatedHTTP, captureFailure, retainedPending bool,
	applySelector func(*testing.T, enhancementGrantNativeFixture, string)) {
	t.Helper()
	body := bytes.Repeat([]byte("ordinary manual source complete body\n"), 1024)
	var origins, connects, queries atomic.Int64
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		origins.Add(1)
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.Header().Set("Connection", "close")
		if n, err := w.Write(body); err != nil || n != len(body) {
			t.Errorf("actual complete origin: %d %v", n, err)
		}
	}))
	t.Cleanup(origin.Close)
	_, originPort, err := net.SplitHostPort(origin.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.Host != "select.example:"+originPort {
			http.Error(w, "denied", 403)
			return
		}
		connects.Add(1)
		w.Header().Set("Content-Length", "0")
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(peer.Close)
	_, peerPort, err := net.SplitHostPort(peer.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	dnsAddress := noScopeGrantLoopbackDNS(t, &queries)
	content := fmt.Sprintf("dns:\n  enable: true\n  nameserver: [%s]\n  default-nameserver: [%s]\n", dnsAddress, dnsAddress) +
		strings.Replace(strings.Replace(enhancementGrantNativeYAML, "type: socks5, server: 127.0.0.1, port: 9, udp: true", "type: http, server: 127.0.0.1, port: "+peerPort, 1), "DOMAIN,direct.example,DIRECT", "DOMAIN,select.example,Inner", 1)
	parsed, err := nativeconfig.Parse([]byte(content))
	if err != nil {
		t.Fatal(err)
	}
	oldHosts, oldSystem := resolver.DefaultHosts, resolver.UseSystemHosts
	oldResolver, oldDirect, oldProxy := resolver.DefaultResolver, resolver.DirectHostResolver, resolver.ProxyServerHostResolver
	resolver.DefaultHosts, resolver.UseSystemHosts = resolver.NewHosts(trie.New[resolver.HostValue]()), false
	dns := nativeDNS.NewResolver(nativeDNS.Config{Main: parsed.DNS.NameServer, Default: parsed.DNS.DefaultNameserver})
	resolver.DefaultResolver, resolver.DirectHostResolver, resolver.ProxyServerHostResolver = dns.Resolver, dns.Resolver, dns.Resolver
	t.Cleanup(func() {
		dns.ResetConnection()
		resolver.DefaultHosts, resolver.UseSystemHosts = oldHosts, oldSystem
		resolver.DefaultResolver, resolver.DirectHostResolver, resolver.ProxyServerHostResolver = oldResolver, oldDirect, oldProxy
	})
	prior := currentOrdinaryCoreObservationBinding.Load()
	t.Cleanup(func() { currentOrdinaryCoreObservationBinding.Store(prior) })
	f := newEnhancementGrantNativeFixtureWithYAML(t, content)
	selectMember := func(member string) {
		t.Helper()
		if err := f.inner.Set(member); err != nil {
			t.Fatal(err)
		}
	}
	if authenticatedHTTP {
		// The production handler otherwise writes selected state into a user cache.
		storedSelections := nativeprofile.StoreSelected.Swap(false)
		t.Cleanup(func() { nativeprofile.StoreSelected.Store(storedSelections) })
		reserved, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		address := reserved.Addr().String()
		if err := reserved.Close(); err != nil {
			t.Fatal(err)
		}
		const secret = "owned-selector-handler-test-only"
		nativeroute.ReCreateServer(&nativeroute.Config{Addr: address, Secret: secret})
		transport := &http.Transport{Proxy: nil, DisableKeepAlives: true, ResponseHeaderTimeout: 2 * time.Second, MaxResponseHeaderBytes: 16 * 1024}
		client := &http.Client{Transport: transport, Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		t.Cleanup(func() {
			transport.CloseIdleConnections()
			nativeroute.ReCreateServer(&nativeroute.Config{})
			until := time.Now().Add(2 * time.Second)
			for time.Now().Before(until) {
				conn, err := net.DialTimeout("tcp4", address, 100*time.Millisecond)
				if err != nil {
					return
				}
				_ = conn.Close()
				time.Sleep(10 * time.Millisecond)
			}
			t.Error("owned external-controller listener did not close")
		})
		until := time.Now().Add(2 * time.Second)
		for {
			conn, err := net.DialTimeout("tcp4", address, 100*time.Millisecond)
			if err == nil {
				_ = conn.Close()
				break
			}
			if time.Now().After(until) {
				t.Fatal("owned external-controller listener unavailable")
			}
			time.Sleep(10 * time.Millisecond)
		}
		control := func(method, member string, authorized bool, wantStatus int) []byte {
			t.Helper()
			var body io.Reader
			if method == http.MethodPut {
				encoded, err := json.Marshal(map[string]string{"name": member})
				if err != nil {
					t.Fatal("owned selector payload invalid")
				}
				body = bytes.NewReader(encoded)
			}
			req, err := http.NewRequest(method, "http://"+address+"/proxies/Inner", body)
			if err != nil {
				t.Fatal("owned selector request invalid")
			}
			req.Close = true
			req.Header.Set("Content-Type", "application/json")
			if authorized {
				req.Header.Set("Authorization", "Bearer "+secret)
			}
			response, err := client.Do(req)
			if err != nil {
				t.Fatal("owned selector HTTP transport failed")
			}
			defer response.Body.Close()
			payload, err := io.ReadAll(io.LimitReader(response.Body, 32*1024+1))
			if err != nil || len(payload) > 32*1024 || response.StatusCode != wantStatus {
				t.Fatal("owned selector HTTP status/body contract failed", response.StatusCode)
			}
			if wantStatus == 204 && len(payload) != 0 {
				t.Fatal("owned selector 204 had a body")
			}
			return payload
		}
		readSelected := func(want string) {
			t.Helper()
			var choice struct{ Type, Now string }
			if err := json.Unmarshal(control(http.MethodGet, "", true, 200), &choice); err != nil || choice.Type != "Selector" || choice.Now != want {
				t.Fatal("actual GET selector choice differs", choice.Type, choice.Now)
			}
		}
		originalSource, originalChoice := ruleauthority.Read().Source(), f.inner.Now()
		control(http.MethodPut, "DIRECT", false, 401)
		control(http.MethodPut, "not-an-owned-member", true, 400)
		if ruleauthority.Read().Source() != originalSource || f.inner.Now() != originalChoice {
			t.Fatal("failed selector request changed real source or choice")
		}
		readSelected("local-proxy")
		selectMember = func(member string) { t.Helper(); control(http.MethodPut, member, true, 204); readSelected(member) }
	}
	if applySelector != nil {
		selectMember = func(member string) { t.Helper(); applySelector(t, f, member) }
	}
	planning := scopedEnhancementDNSPlanning(t, f)
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	x := ordinaryBridgeTestFixture{f: f, bridge: &ordinaryObservationBridge{}, buffer: testRouteAttemptBuffer(t, routeAttemptBufferCapacity)}
	x.install = ordinaryObservationInstall{Profile: planning.Profile, ConfigurationRevision: config.ConfigurationRevision,
		ArtifactSHA256: f.catalog.Catalog.Source.ArtifactSHA256, OwnerEpoch: f.catalog.Catalog.Source.OwnerEpoch, MinimumStateVersion: config.StateVersion,
		Network: model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 7, Revision: 3, Transport: "wifi", IPv4Available: true, IPv6Available: true, DNSEpoch: 2, RouteEpoch: 1}}
	if _, err := x.bridge.bind(f.service, ordinaryBridgeJSON(t, x.install)); err != nil {
		t.Fatal(err)
	}
	x.binding = currentOrdinaryCoreObservationBinding.Load()
	if x.binding == nil || !x.binding.current() {
		t.Fatal("original private owner/DNS binding absent")
	}
	if err := tunnel.SetRouteAttemptWitnessObserver(x.buffer.offerWitness); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tunnel.SetRouteAttemptWitnessObserver(routeAttemptObservations.offerWitness) })
	scopedMigrationIngress(t)
	port, err := strconv.ParseUint(originPort, 10, 16)
	if err != nil {
		t.Fatal(err)
	}
	request := func(succeeds bool, srcPort uint16) *RouteAttemptObservationBatchWitness {
		t.Helper()
		client, ingress := net.Pipe()
		metadata := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: "select.example", DstPort: uint16(port), SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: srcPort}
		done := make(chan struct{})
		go func() { tunnel.Tunnel.HandleTCPConn(ingress, metadata); close(done) }()
		_ = client.SetDeadline(time.Now().Add(5 * time.Second))
		_, writeErr := fmt.Fprintf(client, "GET /fixture HTTP/1.1\r\nHost: select.example:%s\r\nConnection: close\r\n\r\n", originPort)
		response, readErr := http.ReadResponse(bufio.NewReader(client), nil)
		var got []byte
		if readErr == nil {
			got, readErr = io.ReadAll(io.LimitReader(response.Body, int64(len(body)+1)))
			_ = response.Body.Close()
		}
		_ = client.Close()
		select {
		case <-done:
		case <-time.After(6 * time.Second):
			t.Fatal("actual ordinary TCP did not close")
		}
		if succeeds {
			if writeErr != nil || readErr != nil || response.StatusCode != 200 || response.ContentLength != int64(len(body)) || sha256.Sum256(got) != sha256.Sum256(body) {
				t.Fatal("actual DIRECT full body failed", writeErr, readErr, len(got))
			}
		} else if readErr == nil || len(got) != 0 {
			t.Fatal("original rejecting NODE delivered HTTP body")
		}
		if metadata.RouteOriginalAdapter != "Inner" || metadata.RoutePlanApplied || metadata.RoutePlanEnforced || metadata.RouteTargetEpoch != 0 || metadata.RouteTargetScopeEpoch != 0 {
			t.Fatal("manual request gained automatic authority", metadata)
		}
		return ordinaryBridgePending(t, x.buffer)
	}
	persist := func(batch *RouteAttemptObservationBatchWitness) (accepted, rejected int) {
		t.Helper()
		result := ordinaryBridgePersist(t, x, batch)
		for _, row := range result.Rows {
			switch row.Disposition {
			case "accepted":
				accepted++
			case "rejected":
				rejected++
			default:
				t.Fatal("unexpected ordinary receipt", row)
			}
		}
		facts := batch.Facts()
		if _, err := x.buffer.ack(routeAttemptAcknowledgement{BufferEpoch: facts.BufferEpoch, BatchToken: facts.BatchToken, LastSequence: facts.LastSequence}); err != nil {
			t.Fatal(err)
		}
		return
	}
	first := request(false, 32001)
	var oldRow *tunnel.RouteAttemptObservationWitness
	for _, row := range first.Rows() {
		if row.Facts().Stage == "completed" && row.NativeCurrent() {
			oldRow = row
			break
		}
	}
	if oldRow == nil {
		t.Fatal("actual initial completed native witness missing")
	}
	oldFacts := oldRow.Facts()
	oldSource := oldRow.SourceFacts()
	a0, r0 := persist(first)
	if a0 == 0 || !oldRow.Authentic() {
		t.Fatal("initial NODE ordinary history missing", a0, r0)
	}
	if captureFailure {
		// Real native rule objects/publication exceed the production hard limit;
		// the first matching route is unchanged and no Capture function is replaced.
		originalRules, originalProviders := tunnel.Rules(), tunnel.RuleProviders()
		oversized := make([]C.Rule, tunnel.MaxRouteAuthorityRules+1)
		for i := range oversized {
			oversized[i] = originalRules[0]
		}
		tunnel.UpdateRules(oversized, nil, originalProviders)
		t.Cleanup(func() { tunnel.UpdateRules(originalRules, nil, originalProviders) })
	}
	selectMember("DIRECT")
	beforeDirect := connects.Load()
	directBatch := request(true, 32002)
	if captureFailure {
		if catalog, err := tunnel.CaptureRouteAuthorityCatalog(); catalog != nil || !errors.Is(err, tunnel.ErrRouteAuthorityCapacity) {
			t.Fatal("real oversized rule capture did not fail closed", err)
		}
		if catalog, err := tunnel.CurrentRouteAuthorityCatalog(); catalog != nil || !errors.Is(err, tunnel.ErrRouteAuthorityChanged) {
			t.Fatal("failed capture left a current structural catalog", err)
		}
		resolution := tunnel.RouteResolution{Kind: tunnel.RouteResolutionConcreteRule, RuleIndexKnown: true,
			AuthoritySource: ruleauthority.Read().Source(), RuleSpace: oldSource.RuleSpace, RuleIndex: oldSource.RuleIndex,
			RuleFingerprint: oldSource.RuleFingerprint, OriginalAdapter: oldSource.OriginalAdapter}
		if _, ok := tunnel.LookupRouteAuthorityBinding(resolution); ok {
			t.Fatal("capacity-failed lookup returned a current route binding")
		}
		for _, row := range directBatch.Rows() {
			if row.NativeCurrent() {
				t.Fatal("capacity-failed current lookup authenticated a new ordinary row")
			}
		}
	}
	if retainedPending {
		// Keep the original DIRECT batch unconsumed across the real user
		// mutation. The existing consumer must classify that retired source
		// without blocking separately captured fresh NODE rows behind it.
		saved := directBatch.Facts()
		var directRow *tunnel.RouteAttemptObservationWitness
		for _, row := range directBatch.Rows() {
			if row.Facts().Stage == "completed" && row.NativeCurrent() {
				directRow = row
				break
			}
		}
		if directRow == nil {
			t.Fatal("actual completed DIRECT row missing before user mutation")
		}
		directFacts, directSource := directRow.Facts(), directRow.SourceFacts()
		selectMember("local-proxy")
		if pending := request(false, 32003); !reflect.DeepEqual(pending.Facts(), saved) {
			t.Fatal("existing consumer lost or rebased exact pending DIRECT batch")
		}
		encoded, err := x.bridge.persist(f.service, x.buffer, saved.BufferEpoch, saved.BatchToken, saved.LastSequence)
		if err != nil {
			t.Fatal("retired manual source blocked fresh rows before Core admission", err)
		}
		var result ordinaryObservationBridgeResult
		if err := json.Unmarshal([]byte(encoded), &result); err != nil || len(result.Rows) != len(saved.Entries) {
			t.Fatal("retired pending classification missing", err)
		}
		for _, row := range result.Rows {
			if row.Disposition != "rejected" || row.ReasonCode != "ordinary_source_unavailable" {
				t.Fatal("retired source admitted as current history", row)
			}
		}
		ordinaryBridgeAssertPending(t, x.buffer, directBatch)
		if _, err := x.buffer.ack(routeAttemptAcknowledgement{BufferEpoch: saved.BufferEpoch, BatchToken: saved.BatchToken, LastSequence: saved.LastSequence}); err != nil {
			t.Fatal(err)
		}
		fresh := ordinaryBridgePending(t, x.buffer)
		a, r := persist(fresh)
		if a == 0 || !directRow.Authentic() || directRow.NativeCurrent() || directRow.SourceFacts() != directSource || !reflect.DeepEqual(directRow.Facts(), directFacts) {
			t.Fatal("new NODE history missing or retired DIRECT source revived", a, r)
		}
		if currentOrdinaryCoreObservationBinding.Load() != x.binding || !x.binding.current() || x.binding.owner != currentRouteAuthorityOwner.Load() || x.binding.dns != dnsCapture || connects.Load() == 0 || origins.Load() != 1 {
			t.Fatal("manual pending classification changed original binding or real routing")
		}
		t.Logf("retired_DIRECT_rows=%d fresh_NODE_accepted=%d rejected=%d original_deadline_unchanged=true", len(result.Rows), a, r)
		return
	}
	a1, r1 := persist(directBatch)
	if origins.Load() != 1 || connects.Load() != beforeDirect {
		t.Fatal("manual DIRECT did not use only actual origin")
	}
	selectMember("local-proxy")
	a2, r2 := persist(request(false, 32003))
	if oldRow.NativeCurrent() || !reflect.DeepEqual(oldRow.Facts(), oldFacts) || oldRow.SourceFacts() != oldSource {
		t.Fatal("old captured witness revived or changed after manual ABA")
	}
	unchanged := func() {
		t.Helper()
		now := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
		if currentOrdinaryCoreObservationBinding.Load() != x.binding || !x.binding.current() || x.binding.owner != currentRouteAuthorityOwner.Load() || x.binding.dns != dnsCapture || now.ConfigurationRevision != config.ConfigurationRevision || !reflect.DeepEqual(now.RoutingPolicy, config.RoutingPolicy) || !reflect.DeepEqual(now.RuntimePolicy, config.RuntimePolicy) {
			t.Fatal("manual action changed owner/DNS/configuration/consent")
		}
		for _, observation := range now.Observations {
			if observation.RouteSource != model.RuntimeRouteSourceYAML {
				t.Fatalf("manual selector observation reported route source %q", observation.RouteSource)
			}
		}
	}
	unchanged()
	if captureFailure {
		if a1 != 0 || a2 != 0 || r1 == 0 || r2 == 0 || !oldRow.Authentic() || oldRow.NativeCurrent() || f.inner.Now() != "local-proxy" {
			t.Fatal("capture failure rolled back successful HTTP selection or revived ordinary authority", a1, r1, a2, r2)
		}
		x.buffer.mu.Lock()
		status := x.buffer.statusLocked()
		x.buffer.mu.Unlock()
		if status.Dropped != (routeAttemptLoss{}) || status.Retained != 0 || status.PendingBatch {
			t.Fatal("capture-failure telemetry cleanup unknown", status)
		}
		t.Logf("actual capacity failure after manual selection: direct=%d/%d reverse=%d/%d old_authentic=%t old_current=%t origin=%d CONNECT=%d", a1, r1, a2, r2, oldRow.Authentic(), oldRow.NativeCurrent(), origins.Load(), connects.Load())
		return
	}
	// Only the independent low-level Set diagnostic gets this causal control.
	// The actual authenticated HTTP journey must succeed without a test refresh.
	if !authenticatedHTTP && applySelector == nil {
		if a1 != 0 || a2 != 0 {
			t.Fatal("direct Set diagnostic did not reproduce stale structural metadata", a1, a2)
		}
		if _, err := tunnel.CaptureRouteAuthorityCatalog(); err != nil {
			t.Fatal(err)
		}
	}
	a3, r3 := persist(request(false, 32004))
	unchanged()
	if a3 == 0 || oldRow.NativeCurrent() {
		t.Fatal("real catalog capture did not restore only fresh ordinary custody", a3, r3)
	}
	x.buffer.mu.Lock()
	status := x.buffer.statusLocked()
	x.buffer.mu.Unlock()
	if status.Dropped != (routeAttemptLoss{}) || status.Retained != 0 || status.PendingBatch {
		t.Fatal("ordinary telemetry was dropped or left pending", status)
	}
	t.Logf("ordinary accepted/rejected initial=%d/%d direct=%d/%d reverse=%d/%d capture-control=%d/%d origin=%d CONNECT=%d DNS=%d", a0, r0, a1, r1, a2, r2, a3, r3, origins.Load(), connects.Load(), queries.Load())
	// Pending dial-start rows are not completed-history proofs and may be
	// rejected. Newly completed/settled ordinary rows must still be admitted.
	if (authenticatedHTTP || applySelector != nil) && (a1 == 0 || a2 == 0) {
		t.Fatal("actual authenticated manual PUT lost fresh ordinary observation custody")
	}
}

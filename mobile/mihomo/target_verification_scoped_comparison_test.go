package mihomo

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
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
	"path/filepath"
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
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/targetverify"
)

type nativeScopedComparisonPort struct{}

func (nativeScopedComparisonPort) PrepareRuntimeTemporaryTargetScoped(ctx context.Context, r appservice.RuntimeTemporaryTargetScopedPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
	return PrepareRuntimeTemporaryTargetScoped(ctx, r)
}
func (nativeScopedComparisonPort) PrepareRuntimeTemporaryTargetScopedComparison(ctx context.Context, r appservice.RuntimeTemporaryTargetScopedComparisonPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
	return PrepareRuntimeTemporaryTargetScopedComparison(ctx, r)
}
func (nativeScopedComparisonPort) PrepareRuntimeTemporaryTargetScopedRecord(ctx context.Context, r appservice.RuntimeTemporaryTargetScopedRecordPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
	return PrepareRuntimeTemporaryTargetScopedRecord(ctx, r)
}

func (nativeScopedComparisonPort) ReadRuntimeTemporaryTargetScopedComparison(ctx context.Context, reference string) (appservice.RuntimeTemporaryTargetScopedComparisonWitness, error) {
	return ReadRuntimeTemporaryTargetScopedComparison(ctx, reference)
}

type nativeScopedComparisonFixture struct {
	f                         enhancementGrantNativeFixture
	p                         *nativeTemporaryScopedPreparation
	r                         targetVerificationBegin
	originCalls, good, bad    *atomic.Int64
	originalCalls             int64
	roots                     *x509.CertPool
	identities, goodAddresses chan string
}

// The actual parsed proxy objects perform CONNECT, TLS and HTTP over loopback
// sockets. The proxy maps the literal public destination to a controlled local
// TLS origin; this proves native custody/wire/identity, not public reachability
// or the remote origin IP of the earlier domain-addressed business request.
func scopedComparisonNativeFixture(t *testing.T, originalLayer string, responseGate <-chan struct{}, actualAddress netip.Addr, ruleSuffix ...string) nativeScopedComparisonFixture {
	options := scopedComparisonNativeOptions{within: true}
	if len(ruleSuffix) != 0 {
		options.ruleSuffix = ruleSuffix[0]
	}
	return scopedComparisonNativeConfiguredFixture(t, originalLayer, responseGate, actualAddress, options)
}

type scopedComparisonNativeOptions struct {
	ruleSuffix, extraGroups, selectedRoot, providerFile string
	otherGroups                                         []string
	within                                              bool
	service                                             *appservice.Service
	// The direct-path lab supplies a TLS listener in its private network namespace.
	directOrigin net.Listener
}

func scopedComparisonNativeConfiguredFixture(t *testing.T, originalLayer string, responseGate <-chan struct{}, actualAddress netip.Addr, options scopedComparisonNativeOptions) nativeScopedComparisonFixture {
	t.Helper()
	body := "actual scoped fixed-address comparison body\n"
	originCalls, goodCount, badCount := new(atomic.Int64), new(atomic.Int64), new(atomic.Int64)
	identities, goodAddresses := make(chan string, 4), make(chan string, 4)
	origin := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		originCalls.Add(1)
		identities <- r.Host + "/" + r.TLS.ServerName
		if responseGate != nil {
			<-responseGate
		}
		_, _ = io.WriteString(w, body)
	}))
	if options.directOrigin != nil {
		_ = origin.Listener.Close()
		origin.Listener = options.directOrigin
	}
	origin.StartTLS()
	t.Cleanup(origin.Close)
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		badCount.Add(1)
		if originalLayer == "adapter" {
			http.Error(w, "controlled unavailable original", 502)
			return
		}
		client, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer client.Close()
		_ = client.SetDeadline(time.Now().Add(3 * time.Second))
		_, _ = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		_ = rw.Flush()
		// Both the ordinary plaintext business request and the diagnostic TLS
		// ClientHello actually enter this socket, before controlled closure.
		first := make([]byte, 5)
		_, _ = io.ReadFull(rw, first)
	}))
	t.Cleanup(bad.Close)
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "CONNECT" || r.Host != "8.8.8.8:443" {
			http.Error(w, "only retained fixed destination is accepted", 502)
			return
		}
		goodCount.Add(1)
		goodAddresses <- r.Host
		upstream, err := net.DialTimeout("tcp", origin.Listener.Addr().String(), time.Second)
		if err != nil {
			http.Error(w, "fixture unavailable", 502)
			return
		}
		defer upstream.Close()
		client, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer client.Close()
		_ = client.SetDeadline(time.Now().Add(4 * time.Second))
		_ = upstream.SetDeadline(time.Now().Add(4 * time.Second))
		_, _ = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		_ = rw.Flush()
		done := make(chan struct{})
		go func() { _, _ = io.Copy(upstream, rw); _ = upstream.Close(); close(done) }()
		_, _ = io.Copy(client, upstream)
		_ = client.Close()
		<-done
	}))
	t.Cleanup(good.Close)
	badAddr, goodAddr := netip.MustParseAddrPort(bad.Listener.Addr().String()), netip.MustParseAddrPort(good.Listener.Addr().String())
	yaml := fmt.Sprintf(`mode: rule
proxies:
  - {name: local-proxy, type: http, server: '%s', port: %d}
  - {name: healthy-alt, type: http, server: '%s', port: %d}
proxy-groups:
  - {name: Inner, type: select, proxies: [local-proxy]}
  - {name: Review, type: select, proxies: [Inner, healthy-alt]}
rules:
  - DOMAIN,direct.example,DIRECT
  - DOMAIN,blocked.example,REJECT
  - MATCH,Review
`, badAddr.Addr(), badAddr.Port(), goodAddr.Addr(), goodAddr.Port())
	if options.providerFile != "" {
		providerBody := fmt.Sprintf("proxies:\n  - {name: healthy-alt, type: http, server: '%s', port: %d}\n", goodAddr.Addr(), goodAddr.Port())
		if err := os.WriteFile(options.providerFile, []byte(providerBody), 0600); err != nil {
			t.Fatal(err)
		}
		yaml = strings.Replace(yaml, fmt.Sprintf("  - {name: healthy-alt, type: http, server: '%s', port: %d}\n", goodAddr.Addr(), goodAddr.Port()), "", 1)
		yaml = strings.Replace(yaml, "proxy-groups:\n", fmt.Sprintf("proxy-providers:\n  verified:\n    type: file\n    path: '%s'\n    health-check: {enable: false}\n    payload:\n      - {name: healthy-alt, type: http, server: '%s', port: %d}\nproxy-groups:\n", filepath.Base(options.providerFile), goodAddr.Addr(), goodAddr.Port()), 1)
		yaml = strings.Replace(yaml, "proxies: [Inner, healthy-alt]", "proxies: [Inner], use: [verified]", 1)
	}
	if options.extraGroups != "" {
		at := strings.Index(yaml, "rules:\n")
		yaml = yaml[:at] + options.extraGroups + yaml[at:]
	}
	if options.ruleSuffix != "" {
		yaml = yaml[:strings.Index(yaml, "rules:\n")] + strings.ReplaceAll(options.ruleSuffix, "{{HOST}}", origin.Certificate().DNSNames[0])
	}
	ownerResolution := model.TunnelArtifactOwnerRuleResolutionUnavailable
	if strings.Contains(options.ruleSuffix, "UID,") {
		ownerResolution = model.TunnelArtifactOwnerRuleResolutionProcessAndUID
	}
	f := newEnhancementGrantNativeFixtureWithYAMLStrategyOwnerAndService(t, yaml, "RUNTIME_STRATEGY_LATENCY_FIRST", ownerResolution, options.service)
	if options.providerFile != "" {
		if err := tunnel.Providers()["verified"].Update(); err != nil {
			t.Fatal("actual local provider initial content", err)
		}
		scopedMigrationReadmit(t, &f)
	}
	for _, name := range options.otherGroups {
		if current, ok := tunnel.Proxies()[name].Adapter().(interface{ Now() string }); ok {
			_ = current.Now()
		}
	}
	_ = scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	oldHolder := installedTemporaryScopedHolder.Swap(nil)
	t.Cleanup(func() {
		clearInstalledTemporaryTargetScopedHolder()
		installedTemporaryScopedHolder.Store(oldHolder)
		scopedTCPOutcomeQueue.mu.Lock()
		scopedTCPOutcomeQueue.temporary = nil
		scopedTCPOutcomeQueue.mu.Unlock()
	})
	host := origin.Certificate().DNSNames[0]
	if options.directOrigin != nil {
		previousHosts, previousSystem := resolver.DefaultHosts, resolver.UseSystemHosts
		resolver.DefaultHosts, resolver.UseSystemHosts = resolver.NewHosts(trie.New[resolver.HostValue]()), false
		t.Cleanup(func() { resolver.DefaultHosts, resolver.UseSystemHosts = previousHosts, previousSystem })
		if err := resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{actualAddress}}); err != nil {
			t.Fatal(err)
		}
	}
	if body, metadata, err := scopedTCPExchangeDestination(t, host, 443, actualAddress); err == nil || len(body) != 0 || metadata.RouteScopedExecution != nil || badCount.Load() == 0 {
		t.Fatal("ordinary original did not actually fail before diagnostic authorization", err, badCount.Load())
	}
	operations.Lock()
	var observed *nativeObservedTargetMatch
	for _, row := range nativeObservedTargetMatches {
		if row.owner == currentRouteAuthorityOwner.Load() && row.target.Identity.Value == host && row.target.Identity.Port == 443 {
			observed = row
		}
	}
	operations.Unlock()
	if observed == nil {
		t.Fatal("no actual original first-match occurrence")
	}
	review := appservice.EnhancementGrantReview{}
	if options.directOrigin != nil {
		config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
		yes, no := true, false
		var err error
		review, err = f.service.PreviewEnhancementRuleGrant(t.Context(), appservice.EnhancementRuleGrantReviewRequest{
			ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
			CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, BindingOrdinal: 0,
			Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &no, OtherGroupNames: []string{}, DirectToProxy: &no, ProxyToDirect: &yes, ActiveProbe: &no, Hedge: &no},
		})
		if err != nil {
			t.Fatal("proxy-to-direct rule grant", err)
		}
	} else if len(options.otherGroups) == 0 {
		review = scopedSocketReview(t, f, false, options.within)
	} else {
		config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
		no := false
		var err error
		review, err = f.service.PreviewEnhancementGroupGrant(t.Context(), appservice.EnhancementGroupGrantReviewRequest{ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, GroupName: "Review", Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &options.within, OtherGroupNames: options.otherGroups, DirectToProxy: &no, ProxyToDirect: &no, ActiveProbe: &no, Hedge: &no}})
		if err != nil {
			t.Fatal("actual other-root explicit grant review", err)
		}
	}
	grant := scopedEnhancementIssue(t, f, review, 489201)
	prepared, err := PrepareRuntimeTemporaryTargetScoped(t.Context(), appservice.RuntimeTemporaryTargetScopedPrepareRequest{ObservationReference: observed.native.Facts().Reference,
		Target: observed.target.Identity, Grant: grant})
	if err != nil {
		t.Fatal("real settled native preparation", err)
	}
	p, ok := prepared.(*nativeTemporaryScopedPreparation)
	if !ok || p.grant != grant || !p.NativeCurrent() {
		t.Fatal("preparation lost original opaque grant/actors")
	}
	selected := ""
	leaf := "healthy-alt"
	if options.directOrigin != nil {
		leaf = "DIRECT"
	}
	for _, candidate := range p.facts.Candidates {
		if candidate.LeafName == leaf && (options.selectedRoot == "" || candidate.RootName == options.selectedRoot) {
			selected = candidate.CandidateReference
		}
	}
	if selected == "" || selected == p.facts.OriginalCandidateReference {
		t.Fatal("real independently permitted prepared alternative missing")
	}
	roots := x509.NewCertPool()
	roots.AddCert(origin.Certificate())
	operations.Lock()
	priorLedger := targetVerifications
	targetVerifications = &targetVerificationLedger{engine: targetverify.New(roots), jobs: make(map[string]*targetVerificationJob)}
	operations.Unlock()
	t.Cleanup(func() {
		operations.Lock()
		active := targetVerifications.active
		if active != nil {
			active.cancel()
		}
		operations.Unlock()
		deadline := time.Now().Add(2 * time.Second)
		for active != nil && time.Now().Before(deadline) {
			operations.Lock()
			active = targetVerifications.active
			operations.Unlock()
			time.Sleep(time.Millisecond)
		}
		operations.Lock()
		if targetVerifications.active != nil {
			t.Error("actual diagnostic cleanup did not finish")
		}
		targetVerifications = priorLedger
		operations.Unlock()
	})
	sum := sha256.Sum256([]byte(body))
	r := targetVerificationBegin{Ticket: targetVerificationTicket{VerificationID: "verify:scoped-real", Source: p.observed.dns.source}, ProfileID: f.profile.ID,
		Target: p.facts.Target.Identity, TimeoutMS: 3000, DeadlineUnixMS: time.Now().Add(3 * time.Second).UnixMilli(),
		ScopedCaptureReference: p.facts.CaptureReference, ScopedSelectedCandidateReference: selected,
		HTTP: &targetverify.HTTPContract{Path: "/", StatusCode: 200, BodyLimit: 1024, BodySHA256: hex.EncodeToString(sum[:])}}
	return nativeScopedComparisonFixture{f: f, p: p, r: r, originCalls: originCalls, good: goodCount, bad: badCount, originalCalls: badCount.Load(), roots: roots, identities: identities, goodAddresses: goodAddresses}
}

func scopedComparisonFutureTLS(t *testing.T, f nativeScopedComparisonFixture, address netip.Addr) ([]byte, *C.Metadata, error) {
	t.Helper()
	client, ingress := net.Pipe()
	metadata := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: f.r.Target.Value, DstIP: address, DstPort: f.r.Target.Port,
		SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 32102}
	done := make(chan struct{})
	go func() { tunnel.Tunnel.HandleTCPConn(ingress, metadata); close(done) }()
	connection := tls.Client(client, &tls.Config{RootCAs: f.roots, ServerName: f.r.Target.Value, MinVersion: tls.VersionTLS12})
	_ = connection.SetDeadline(time.Now().Add(3 * time.Second))
	err := connection.Handshake()
	var body []byte
	if err == nil {
		_, err = fmt.Fprintf(connection, "GET / HTTP/1.1\r\nHost: %s:443\r\nConnection: close\r\n\r\n", f.r.Target.Value)
		if err == nil {
			response, readErr := http.ReadResponse(bufio.NewReader(connection), nil)
			err = readErr
			if err == nil {
				body, err = io.ReadAll(io.LimitReader(response.Body, 1025))
				_ = response.Body.Close()
				if response.StatusCode != 200 {
					err = fmt.Errorf("status %d", response.StatusCode)
				}
			}
		}
	}
	_ = connection.Close()
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		t.Fatal("actual future TLS business flow did not settle")
	}
	return body, metadata, err
}

func TestScopedManualComparisonUsesActualCompletedLedgerAndPreparedActors(t *testing.T) {
	for _, originalLayer := range []string{"adapter", "tls"} {
		t.Run(originalLayer, func(t *testing.T) {
			scopedManualComparisonScenario(t, originalLayer, originalLayer == "tls")
		})
	}
}

func scopedManualComparisonScenario(t *testing.T, originalLayer string, exerciseFuture bool) {
	t.Helper()
	gate := make(chan struct{})
	closed := false
	defer func() {
		if !closed {
			close(gate)
		}
	}()
	f := scopedComparisonNativeFixture(t, originalLayer, gate, netip.MustParseAddr("8.8.8.8"))
	source := ruleauthority.Read()
	before, _ := RouteAttemptObservationStatusJSON()
	if _, err := ReadRuntimeTemporaryTargetScopedComparison(t.Context(), f.r.Ticket.VerificationID); err == nil || f.good.Load() != 0 {
		t.Fatal("comparison read started a probe or minted completion")
	}
	if begin := beginManualVerification(t, f.r); begin.Disposition != "running" || begin.ComparisonIdentitySHA256 != "" {
		t.Fatal("manual native admission did not retain running job", begin)
	}
	deadline := time.Now().Add(time.Second)
	for f.originCalls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if _, err := ReadRuntimeTemporaryTargetScopedComparison(t.Context(), f.r.Ticket.VerificationID); err == nil {
		t.Fatal("running diagnostic became a completed comparison")
	}
	close(gate)
	closed = true
	result := awaitManualVerification(t, f.r.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition != "running" })
	if result.Disposition != "completed" || result.ComparisonIdentitySHA256 == "" || result.DNSExchanges != 0 || result.NativeCallsPending || f.good.Load() != 1 || f.bad.Load() != f.originalCalls+1 || f.originCalls.Load() != 1 {
		t.Fatal("completed actual scoped comparison missing", result, f.good.Load(), f.bad.Load(), f.originCalls.Load())
	}
	witness, err := ReadRuntimeTemporaryTargetScopedComparison(t.Context(), f.r.Ticket.VerificationID)
	if err != nil || witness == nil || !witness.NativeCurrent() {
		t.Fatal("completed ledger read", err)
	}
	private := witness.(*nativeTemporaryScopedComparison)
	facts := witness.Facts()
	if private.manual.prepared != f.p || private.manual.prepared.grant != f.p.grant || private.manual.original != f.p.branches[f.p.facts.OriginalCandidateReference] ||
		private.manual.selected != f.p.branches[f.r.ScopedSelectedCandidateReference] || facts.IdentitySHA256 != result.ComparisonIdentitySHA256 ||
		facts.ComparisonReference != f.r.Ticket.VerificationID || facts.ManualAuthorizationReference == "" || facts.AttemptReference != f.p.attempt.Facts().AttemptReference ||
		facts.Original.Path != f.p.facts.OriginalCandidateReference || facts.Selected.Path != f.r.ScopedSelectedCandidateReference || facts.DestinationIP != "8.8.8.8" ||
		facts.Original.Layers[len(facts.Original.Layers)-1].Name != originalLayer || !facts.Selected.BodyComplete || facts.Selected.BodySHA256 != f.r.HTTP.BodySHA256 {
		t.Fatal("comparison did not retain same original/selected actors, settled attempt and manual admission", facts)
	}
	if _, err := json.Marshal(witness); err == nil {
		t.Fatal("private comparison witness serialized")
	}
	if _, err := ReadRuntimeTemporaryTargetScopedComparison(t.Context(), facts.IdentitySHA256); err == nil {
		t.Fatal("content SHA became a completed job permission")
	}
	if got := <-f.goodAddresses; got != "8.8.8.8:443" {
		t.Fatal(got)
	}
	if got := <-f.identities; got != f.r.Target.Value+":443/"+f.r.Target.Value {
		t.Fatal("fixed address changed TLS/HTTP domain identity", got)
	}
	// The witness must remain valid below the real Core mutex and after a
	// separate Core issuance prepares the same immutable native source.
	b := f.p.grant.Binding()
	config := enhancementGrantNativeConfig(t, f.f.service, f.f.profile.ID)
	contextRequest := appservice.RuntimeTemporaryTargetRouteContextRequest{ProfileID: f.f.profile.ID, ExpectedConfigurationRevision: config.ConfigurationRevision,
		Scoped: &appservice.RuntimeTemporaryTargetScopedContextReference{ExpectedStateVersion: config.StateVersion, CatalogIdentitySHA256: b.CatalogIdentitySHA256,
			ObservationReference: f.p.facts.ObservationReference, Target: f.r.Target, GrantRecordID: b.RecordID, GrantRecordRevision: b.RecordRevision, GrantRecordSHA256: b.RecordSHA256, GrantSlotRevision: b.SlotRevision}}
	read, err := f.f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.f.profile.ID, Target: &f.r.Target})
	if err != nil {
		t.Fatal(err)
	}
	preview, err := f.f.service.PreviewRuntimeScopedTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRoutePreviewRequest{Context: contextRequest,
		ExpectedSlotRevision: read.SlotRevision, SelectedCandidateReference: f.r.ScopedSelectedCandidateReference, ComparisonReference: f.r.Ticket.VerificationID, DurationSeconds: 300}, nativeScopedComparisonPort{})
	if err != nil || preview.Scoped == nil || len(preview.Scoped.VerifiedAddresses) != 1 || preview.Scoped.VerifiedAddresses[0].Address != "8.8.8.8" || !witness.NativeCurrent() {
		t.Fatal("real Core could not authenticate actual completed comparison under its mutex", err, preview)
	}
	if replay := beginManualVerification(t, f.r); !reflect.DeepEqual(replay, result) {
		t.Fatal("exact Begin replay changed actual retained receipt")
	}
	detached := witness.Facts()
	detached.Selected.Layers[0].Outcome = "forged"
	if witness.Facts().Selected.Layers[0].Outcome == "forged" {
		t.Fatal("detached facts mutated ledger custody")
	}
	after, _ := RouteAttemptObservationStatusJSON()
	if after != before || len(DrainScopedEnhancementTCPOutcomes(64)) != 0 || ruleauthority.Read() != source || f.f.outer.Now() != "Inner" || f.f.inner.Now() != "local-proxy" || f.good.Load() != 1 {
		t.Fatal("diagnostic/read transferred passive learning, changed native choices or opened new sockets")
	}
	if exerciseFuture {
		// Normal public Apply and private Core/native installation carry
		// the verified address into a future ordinary business connection.
		payload, err := json.Marshal(map[string]string{"expected_slot_revision": preview.SlotRevision, "preview_id": preview.PreviewID,
			"preview_sha256": preview.PreviewSHA256, "profile_id": f.f.profile.ID})
		if err != nil {
			t.Fatal(err)
		}
		out, err := f.f.service.ExecuteCoreMutation(t.Context(), enhancementGrantNativeMutation(t, appservice.CoreMutationApplyRuntimeTemporaryTargetRoute, payload, 489202))
		if err != nil || out == nil || out.State != appservice.MutationStateCommitted || out.TemporaryTargetRoute == nil {
			t.Fatal("public actual fixed-address Apply", err, out)
		}
		next, _ := temporaryScopedRealCollection(t, f.f, f.p.observed)
		if err := InstallTemporaryTargetScopedExecutionCollection(t.Context(), next, nil); err != nil {
			t.Fatal(err)
		}
		body, metadata, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8"))
		if err != nil || metadata.RouteScopedExecution == nil || f.good.Load() != 2 || f.originCalls.Load() != 2 || fmt.Sprintf("%x", sha256.Sum256(body)) != f.r.HTTP.BodySHA256 {
			t.Fatal("actual fixed-address future TLS/HTTP body was not completed through retained selected branch", err, metadata, f.good.Load(), f.originCalls.Load())
		}
		uses := DrainRuntimeTemporaryTargetScopedUses(128)
		if len(uses) != 1 || !uses[0].NativeCurrent() || strings.Join(uses[0].Facts().AdapterChain, ",") != "healthy-alt,Review" || uses[0].Facts().UploadBytes == 0 || uses[0].Facts().DownloadBytes == 0 {
			t.Fatal("future business did not retain original actual allocated use", uses)
		}
		if _, metadata, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("1.1.1.1")); err == nil || metadata.RouteScopedExecution != nil || f.good.Load() != 2 {
			t.Fatal("changed actual destination matched proved domain/address conjunction", err, metadata, f.good.Load())
		}
	}
	f.f.inner.ForceSet("DIRECT")
	f.f.inner.ForceSet("local-proxy")
	if witness.NativeCurrent() {
		t.Fatal("native generation ABA revived old completed job")
	}
	if _, err := ReadRuntimeTemporaryTargetScopedComparison(t.Context(), f.r.Ticket.VerificationID); err == nil {
		t.Fatal("stale completed comparison read")
	}
}

func TestScopedManualComparisonRejectsNamesForgedInputsCancellationAndMissingAddress(t *testing.T) {
	for _, testCase := range []string{"adapter-name", "capture-hash", "different-target", "caller-fixed-ip", "cancel-before-begin", "unknown-original-address", "selected-contract-mismatch"} {
		t.Run(testCase, func(t *testing.T) {
			address := netip.MustParseAddr("8.8.8.8")
			if testCase == "unknown-original-address" {
				address = netip.Addr{}
			}
			f := scopedComparisonNativeFixture(t, "adapter", nil, address)
			r := f.r
			switch testCase {
			case "adapter-name":
				r.ScopedSelectedCandidateReference = "healthy-alt"
			case "capture-hash":
				r.ScopedCaptureReference = "sha256:" + strings.Repeat("1", 64)
			case "different-target":
				r.Target.Value = "different.example"
			case "caller-fixed-ip":
				r.FixedDestinationIP = "8.8.8.8"
			case "cancel-before-begin":
				encoded, _ := json.Marshal(r.Ticket)
				if _, err := CancelTargetVerificationJSON(string(encoded)); err != nil {
					t.Fatal(err)
				}
			case "selected-contract-mismatch":
				r.HTTP.BodySHA256 = strings.Repeat("1", 64)
			}
			raw, _ := json.Marshal(r)
			encoded, err := BeginTargetVerificationJSON(string(raw))
			var result targetVerificationReceipt
			if testCase == "caller-fixed-ip" {
				if err == nil {
					t.Fatal("caller IP assertion was accepted")
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal([]byte(encoded), &result); err != nil {
					t.Fatal(err)
				}
				if result.Disposition == "running" {
					result = awaitManualVerification(t, r.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition != "running" })
				}
				if result.ComparisonIdentitySHA256 != "" || testCase != "selected-contract-mismatch" && result.Disposition != "rejected" && result.Disposition != "cancelled" {
					t.Fatal("invalid diagnostic minted completed comparison", result)
				}
			}
			if _, err := ReadRuntimeTemporaryTargetScopedComparison(t.Context(), r.Ticket.VerificationID); err == nil {
				t.Fatal("non-comparison ledger row accepted")
			}
			wantGood := int64(0)
			if testCase == "selected-contract-mismatch" {
				wantGood = 1
			}
			if f.good.Load() != wantGood {
				t.Fatal("read/invalid admission performed wrong socket work", f.good.Load(), "origin", f.originCalls.Load(), "receipt", result)
			}
			if testCase == "selected-contract-mismatch" {
				if result.Disposition != "completed" || len(result.Results) != 2 || f.originCalls.Load() != 1 {
					t.Fatal("contract mismatch was not checked over the actual selected connection", result)
				}
				selected := result.Results[1]
				if selected.Path != r.ScopedSelectedCandidateReference || !selected.ContextValid || !selected.BodyComplete || len(selected.Layers) != 3 ||
					selected.Layers[2].Name != "http" || selected.Layers[2].Outcome != "failed" || selected.Layers[2].Failure != "contract_mismatch" {
					t.Fatal("real content mismatch was replaced with authorization/transport ambiguity", selected)
				}
			}
		})
	}
}

// Real clocks and sockets: successful verification survives its original
// observation/read-token lifetime, while a committed preference outlives the
// proof's reading window only through new short metadata/actor custody.
func TestScopedManualCompletedProofReadAndSavedTemporaryCrossOriginalDeadlines(t *testing.T) {
	if runScopedFixtureInChild(t, nil) {
		return
	}
	f := scopedComparisonNativeFixture(t, "tls", nil, netip.MustParseAddr("8.8.8.8"))
	if begin := beginManualVerification(t, f.r); begin.Disposition != "running" {
		t.Fatal(begin)
	}
	result := awaitManualVerification(t, f.r.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition != "running" })
	if result.Disposition != "completed" || result.ComparisonIdentitySHA256 == "" || result.NativeCallsPending {
		t.Fatal("real successful completed proof required", result)
	}
	witness, err := ReadRuntimeTemporaryTargetScopedComparison(t.Context(), f.r.Ticket.VerificationID)
	if err != nil {
		t.Fatal(err)
	}
	proof := witness.Facts()
	original := f.p.Facts()
	if proof.ValidUntilUnixMS != proof.VerifiedAtUnixMS+120_000 || proof.ValidUntilUnixMS <= original.ValidUntilUnixMS {
		t.Fatal("completed proof still inherits original allocation deadline", proof, original)
	}
	// Waiting for actual elapsed time cannot manufacture a current observation
	// or pretend that an expired DNS fact acquired a new lease.
	until := time.UnixMilli(original.OriginalObservedAtUnixMS + 30_020)
	if remaining := time.Until(until); remaining > 0 {
		t.Logf("waiting %s for original real 30s observation to expire", remaining)
		time.Sleep(remaining)
	}
	if f.p.NativeCurrent() || f.p.observed.native.NativeCurrent() {
		t.Fatal("original allocation source was extended")
	}
	for range 2 {
		read, err := ReadRuntimeTemporaryTargetScopedComparison(t.Context(), f.r.Ticket.VerificationID)
		if err != nil || !reflect.DeepEqual(proof, read.Facts()) || f.good.Load() != 1 || f.originCalls.Load() != 1 {
			t.Fatal("read expired original source renewed proof or business", err)
		}
	}
	config := enhancementGrantNativeConfig(t, f.f.service, f.f.profile.ID)
	read, err := f.f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.f.profile.ID, Target: &f.r.Target})
	if err != nil {
		t.Fatal(err)
	}
	preview, err := f.f.service.PreviewRuntimeScopedTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRoutePreviewRequest{
		Context:              appservice.RuntimeTemporaryTargetRouteContextRequest{ProfileID: f.f.profile.ID, ExpectedConfigurationRevision: config.ConfigurationRevision},
		ExpectedSlotRevision: read.SlotRevision, ComparisonReference: f.r.Ticket.VerificationID, SelectedCandidateReference: f.r.ScopedSelectedCandidateReference, DurationSeconds: 300}, nativeScopedComparisonPort{})
	if err != nil || preview.Scoped == nil {
		t.Fatal("genuine completed proof could not prepare fresh consent after old observation expired", err)
	}
	fresh := preview.Scoped.Source
	if fresh.Observation != original.Observation || fresh.OriginalObservedAtUnixMS != original.OriginalObservedAtUnixMS || fresh.ObservationValidUntilUnixMS != original.ObservationValidUntilUnixMS ||
		fresh.Target != original.Target || fresh.ValidUntilUnixMS <= original.ValidUntilUnixMS || fresh.ValidUntilUnixMS-fresh.IssuedAtUnixMS > 30_000 || f.good.Load() != 1 {
		t.Fatal("new short actor changed historical source/DNS or sent another probe", original, fresh)
	}
	payload, _ := json.Marshal(map[string]string{"expected_slot_revision": preview.SlotRevision, "preview_id": preview.PreviewID,
		"preview_sha256": preview.PreviewSHA256, "profile_id": f.f.profile.ID})
	applied, err := f.f.service.ExecuteCoreMutation(t.Context(), enhancementGrantNativeMutation(t, appservice.CoreMutationApplyRuntimeTemporaryTargetRoute, payload, 489211))
	if err != nil || applied.State != appservice.MutationStateCommitted {
		t.Fatal("independent post-read explicit Apply", err, applied)
	}
	holder, saved := temporaryScopedRealCollection(t, f.f, nil)
	if err := InstallTemporaryTargetScopedExecutionCollection(t.Context(), holder, nil); err != nil {
		t.Fatal(err)
	}
	if holder.RenewalDeadlineUnixMS() <= time.Now().UnixMilli() {
		t.Fatal("real active short collection has no renewal deadline")
	}
	if body, m, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8")); err != nil || m.RouteScopedExecution == nil || fmt.Sprintf("%x", sha256.Sum256(body)) != f.r.HTTP.BodySHA256 {
		t.Fatal("real fresh DNS first match/selected body after original observation deadline", err, m)
	}
	until = time.UnixMilli(proof.ValidUntilUnixMS + 20)
	if remaining := time.Until(until); remaining > 0 {
		t.Logf("waiting %s for original real proof reading window to expire", remaining)
		time.Sleep(remaining)
	}
	if _, err := ReadRuntimeTemporaryTargetScopedComparison(t.Context(), f.r.Ticket.VerificationID); err == nil || holder.RenewalDeadlineUnixMS() != 0 {
		t.Fatal("expired proof/old actor was renewed by a read")
	}
	current, err := f.f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.f.profile.ID, Target: &f.r.Target})
	if err != nil || len(current.Records) != 1 || current.Records[0].State != appservice.RuntimeTemporaryTargetActive || !reflect.DeepEqual(saved.Records[0].Scoped, current.Records[0].Scoped) {
		t.Fatal("reading expiry changed saved duration/provenance/desired state", err, current)
	}
	next, _ := temporaryScopedRealCollection(t, f.f, nil)
	if err := InstallTemporaryTargetScopedExecutionCollection(t.Context(), next, holder); err != nil {
		t.Fatal("fresh short actors from same opaque committed record", err)
	}
	if body, m, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8")); err != nil || m.RouteScopedExecution == nil || fmt.Sprintf("%x", sha256.Sum256(body)) != f.r.HTTP.BodySHA256 || f.good.Load() != 3 || f.originCalls.Load() != 3 {
		t.Fatal("committed preference could not use current source after proof reading expired", err, m)
	}
	if _, m, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("1.1.1.1")); err == nil || m.RouteScopedExecution != nil || f.good.Load() != 3 {
		t.Fatal("reading lifetime became permission to change the verified destination", err, m)
	}
	f.f.inner.ForceSet("DIRECT")
	f.f.inner.ForceSet("local-proxy")
	r := current.Records[0].Scoped
	if _, err := f.f.service.PrepareRuntimeScopedTemporaryTargetExecution(t.Context(), appservice.RuntimeTemporaryTargetScopedExecutionRequest{ProfileID: f.f.profile.ID,
		RecordID: r.RecordID, ExpectedRecordRevision: r.Revision, ExpectedRecordSHA256: r.IdentitySHA256, ExpectedSlotRevision: current.RecordSlotRevisions[r.RecordID],
		ExpectedStateVersion: current.SourceStateVersion, ExpectedConfigurationRevision: current.ConfigurationRevision, CatalogIdentitySHA256: f.f.catalog.Catalog.IdentitySHA256,
		ObservationReference: r.Source.Source.ObservationReference}, actualTemporaryScopedReader()); err == nil {
		t.Fatal("source generation ABA revived saved record's private actors")
	}
}

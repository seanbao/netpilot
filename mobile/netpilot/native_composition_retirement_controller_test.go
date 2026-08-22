//go:build netpilot_native_composition

package netpilot

import (
	"bufio"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"

	native "github.com/seanbao/netpilot/mobile/mihomo"
)

// This fixture uses the existing host-owned TUN/platform tag. The parser,
// owner, source readers, Core reviews, opaque leases, sockets and terminal
// receipts are production objects. It is not Android or public-network proof.
type retirementControllerFixture struct {
	service                  *appservice.Service
	profile                  string
	owner                    string
	artifact                 string
	target                   routing.TargetIdentity
	catalog                  appservice.RuntimeCatalogAdmissionResult
	context                  appservice.RuntimeTemporaryTargetRouteContextRequest
	selected                 string
	body                     []byte
	gate                     chan struct{}
	gateOnce                 sync.Once
	started                  chan struct{}
	heldDone                 chan struct{}
	held                     atomic.Bool
	origin, original, chosen atomic.Int64
	roots                    *x509.CertPool
	originalTLSFailure       atomic.Bool
}

func retirementControllerProxy(t *testing.T, origin string, destination, domainDestination string, count *atomic.Int64, failTLS *atomic.Bool) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "CONNECT" || (r.Host != destination && r.Host != domainDestination) {
			http.Error(w, "undeclared destination", http.StatusBadGateway)
			return
		}
		count.Add(1)
		if failTLS != nil && failTLS.Load() {
			client, rw, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			defer client.Close()
			_ = client.SetDeadline(time.Now().Add(time.Second))
			_, _ = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
			_ = rw.Flush()
			first := make([]byte, 5)
			_, _ = io.ReadFull(rw, first)
			return
		}
		upstream, err := net.DialTimeout("tcp", origin, time.Second)
		if err != nil {
			http.Error(w, "controlled origin", http.StatusBadGateway)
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
	t.Cleanup(server.Close)
	return server
}

func newRetirementControllerFixture(t *testing.T, verifiedTLS bool, nonce uint64, readers ...appservice.RuntimeCatalogReader) *retirementControllerFixture {
	t.Helper()
	f := &retirementControllerFixture{service: appservice.New(), body: []byte("original held retirement body; no replay\n"), gate: make(chan struct{}), started: make(chan struct{}, 1)}
	t.Cleanup(func() { _ = f.service.Close() })
	originHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.origin.Add(1)
		if f.held.Load() {
			select {
			case f.started <- struct{}{}:
			default:
			}
			select {
			case <-f.gate:
			case <-r.Context().Done():
				return
			}
		}
		_, _ = w.Write(f.body)
	})
	var origin *httptest.Server
	f.target = routing.TargetIdentity{Kind: routing.TargetDomain, Value: "scope.example", Port: 80, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
	if verifiedTLS {
		f.originalTLSFailure.Store(true)
		origin = httptest.NewTLSServer(originHandler)
		f.roots = x509.NewCertPool()
		f.roots.AddCert(origin.Certificate())
		f.target.Value, f.target.Port = origin.Certificate().DNSNames[0], 443
	} else {
		origin = httptest.NewServer(originHandler)
	}
	t.Cleanup(origin.Close)
	destination := fmt.Sprintf("8.8.8.8:%d", f.target.Port)
	domainDestination := net.JoinHostPort(f.target.Value, fmt.Sprint(f.target.Port))
	a := retirementControllerProxy(t, origin.Listener.Addr().String(), destination, domainDestination, &f.original, &f.originalTLSFailure)
	b := retirementControllerProxy(t, origin.Listener.Addr().String(), destination, domainDestination, &f.chosen, nil)
	pa, pb := netip.MustParseAddrPort(a.Listener.Addr().String()), netip.MustParseAddrPort(b.Listener.Addr().String())
	yaml := fmt.Sprintf("mode: rule\nproxies:\n  - {name: original, type: http, server: '%s', port: %d}\n  - {name: alternate, type: http, server: '%s', port: %d}\nproxy-groups:\n  - {name: Inner, type: select, proxies: [original]}\n  - {name: Review, type: select, proxies: [Inner, alternate]}\nrules:\n  - MATCH,Review\n", pa.Addr(), pa.Port(), pb.Addr(), pb.Port())
	profile, err := f.service.SaveProfile(t.Context(), model.ImportProfileRequest{SourceName: "retirement-controller.yaml", Content: yaml})
	if err != nil {
		t.Fatal(err)
	}
	f.profile = profile.ID
	config, err := f.service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	yes, no := true, false
	artifact, err := f.service.PrepareTunnelArtifact(t.Context(), model.PrepareTunnelArtifactRequest{ProfileID: f.profile, MinimumStateVersion: config.StateVersion, Target: model.TunnelArtifactTargetMihomo, SmartRouting: &yes, HostExecutionCapability: tunnelArtifactHostCapabilityForControllerTest()})
	if err != nil {
		t.Fatal(err)
	}
	f.owner, f.artifact = "rm1:"+strings.Repeat("9", 32)+":1", "sha256:"+artifact.ConfigHash
	var cleanup func()
	if f.roots == nil {
		cleanup, err = native.BeginNativeCompositionLab(artifact.ConfigYAML, f.owner)
	} else {
		cleanup, err = native.BeginNativeCompositionLab(artifact.ConfigYAML, f.owner, f.roots)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	reader := newNativeRuntimeCatalogReader()
	if len(readers) != 0 {
		if len(readers) != 1 || readers[0] == nil {
			t.Fatal("one actual catalog reader is required")
		}
		reader = readers[0]
	}
	f.catalog, err = f.service.AdmitRuntimeRouteCatalog(t.Context(), appservice.RuntimeCatalogAdmissionRequest{ProfileID: f.profile, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: f.owner, ExpectedArtifactSHA256: f.artifact, NowUnixMS: time.Now().UnixMilli()}, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body, metadata, err := f.exchange(t); verifiedTLS {
		if err == nil || len(body) != 0 || metadata.RouteScopedExecution != nil || f.original.Load() != 1 || f.origin.Load() != 0 {
			t.Fatal("actual original TLS failure missing", err)
		}
	} else if err != nil || !reflect.DeepEqual(body, f.body) || metadata.RouteScopedExecution != nil {
		t.Fatal("actual ordinary baseline", err)
	}
	review, err := f.service.PreviewEnhancementGroupGrant(t.Context(), appservice.EnhancementGroupGrantReviewRequest{ProfileID: f.profile, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, GroupName: "Review", Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &yes, OtherGroupNames: []string{}, DirectToProxy: &no, ProxyToDirect: &no, ActiveProbe: &no, Hedge: &no}})
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{"expected_collection_revision": review.CollectionRevision, "expected_slot_revision": review.SlotRevision, "profile_id": f.profile, "review_id": review.ReviewID, "review_sha256": review.ReviewSHA256})
	grant := compositionMutation(t, f.service, appservice.CoreMutationConfirmEnhancementGrant, payload, nonce).EnhancementGrant
	config, err = f.service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	choices, err := f.service.ReadEnhancementTargetChoices(t.Context(), appservice.EnhancementTargetChoicesRequest{ProfileID: f.profile, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, Limit: 128, Target: &f.target})
	if err != nil || len(choices.Choices) != 1 {
		t.Fatal("actual original occurrence", err)
	}
	f.context = appservice.RuntimeTemporaryTargetRouteContextRequest{ProfileID: f.profile, ExpectedConfigurationRevision: config.ConfigurationRevision, Scoped: &appservice.RuntimeTemporaryTargetScopedContextReference{ExpectedStateVersion: config.StateVersion, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, ObservationReference: choices.Choices[0].ObservationReference, Target: f.target, GrantRecordID: grant.RecordID, GrantRecordRevision: grant.Revision, GrantRecordSHA256: grant.RecordSHA256, GrantSlotRevision: grant.SlotRevision}}
	read, err := f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile, Target: &f.target})
	if err != nil {
		t.Fatal(err)
	}
	preview, err := f.service.PreviewRuntimeScopedTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRoutePreviewRequest{Context: f.context, ExpectedSlotRevision: read.SlotRevision, DurationSeconds: 300}, newNativeTemporaryTargetReader().(appservice.RuntimeTemporaryTargetScopedPrepareReader))
	if err != nil || preview.Scoped == nil {
		t.Fatal("actual selected candidate review", err)
	}
	for _, c := range preview.Scoped.Source.Candidates {
		if c.LeafName == "alternate" {
			f.selected = c.CandidateReference
		}
	}
	if f.selected == "" {
		t.Fatal("actual alternate candidate missing")
	}
	// Registered last so an early assertion failure releases a held origin
	// before server shutdown waits for its request handler.
	t.Cleanup(func() { f.releaseAndJoinHeld(t) })
	return f
}

func (f *retirementControllerFixture) exchange(t *testing.T) ([]byte, *C.Metadata, error) {
	t.Helper()
	client, ingress := net.Pipe()
	m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: f.target.Value, DstIP: netip.MustParseAddr("8.8.8.8"), DstPort: f.target.Port, SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 32113}
	done := make(chan struct{})
	go func() { tunnel.Tunnel.HandleTCPConn(ingress, m); close(done) }()
	var conn net.Conn = client
	if f.roots != nil {
		conn = tls.Client(client, &tls.Config{RootCAs: f.roots, ServerName: f.target.Value, MinVersion: tls.VersionTLS12})
	}
	_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
	_, err := fmt.Fprintf(conn, "GET / HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", f.target.Value)
	var body []byte
	if err == nil {
		response, e := http.ReadResponse(bufio.NewReader(conn), nil)
		err = e
		if err == nil {
			body, err = io.ReadAll(response.Body)
			_ = response.Body.Close()
			if response.StatusCode != 200 {
				err = fmt.Errorf("status %d", response.StatusCode)
			}
		}
	}
	_ = conn.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Error("owned actual stream did not settle")
	}
	return body, m, err
}

func (f *retirementControllerFixture) releaseGate() {
	f.gateOnce.Do(func() { close(f.gate) })
}

func (f *retirementControllerFixture) releaseAndJoinHeld(t *testing.T) {
	t.Helper()
	f.releaseGate()
	if f.heldDone != nil {
		select {
		case <-f.heldDone:
		case <-time.After(time.Second):
			t.Error("owned held body did not settle during cleanup")
		}
	}
}

type retirementControllerExchange struct {
	body     []byte
	metadata *C.Metadata
	err      error
}

func (f *retirementControllerFixture) hold(t *testing.T) <-chan retirementControllerExchange {
	t.Helper()
	f.held.Store(true)
	done := make(chan retirementControllerExchange, 1)
	f.heldDone = make(chan struct{})
	go func() {
		defer close(f.heldDone)
		body, metadata, err := f.exchange(t)
		done <- retirementControllerExchange{body, metadata, err}
	}()
	select {
	case <-f.started:
	case <-time.After(time.Second):
		t.Fatal("actual selected business never reached origin")
	}
	return done
}

func (f *retirementControllerFixture) finishHeld(t *testing.T, done <-chan retirementControllerExchange) {
	t.Helper()
	select {
	case <-done:
		t.Fatal("retirement truncated or completed the gated original body")
	default:
	}
	f.held.Store(false)
	select {
	case f.gate <- struct{}{}:
	case <-time.After(time.Second):
		t.Fatal("original controlled origin no longer waiting for its body release")
	}
	var result retirementControllerExchange
	select {
	case result = <-done:
	case <-time.After(time.Second):
		t.Fatal("original body did not complete after its owned release")
	}
	if result.err != nil || result.metadata.RouteScopedExecution == nil || !reflect.DeepEqual(result.body, f.body) {
		t.Fatal("original allocated body was truncated/replayed", result.err)
	}
}

// The existing worker owns these same flush lanes. A test's explicit one-shot
// consumer is serialized with that worker's nonblocking control operation.
// This orchestration-only barrier neither replaces source/custody nor retries,
// rebases a terminal deadline, ACKs a row or changes any socket behavior.
func retirementControllerFlushOnce(t *testing.T, flush func() error) {
	t.Helper()
	productionScopedEnhancements.mu.Lock()
	defer productionScopedEnhancements.mu.Unlock()
	if err := flush(); err != nil {
		t.Fatal("original actual terminal one-shot controller report", err)
	}
}

// An already dispatched or deferred peer callback can run outside the global
// controller lock while holding its own lane. This case's orchestration takes
// all three lanes in one fixed order; it does not silence all Native work.
func retirementTemporaryWithControllerLanes(operation func() error) error {
	productionScopedEnhancements.mu.Lock()
	defer productionScopedEnhancements.mu.Unlock()
	productionTemporaryTargets.mu.Lock()
	defer productionTemporaryTargets.mu.Unlock()
	productionPersistentRepairs.mu.Lock()
	defer productionPersistentRepairs.mu.Unlock()
	return operation()
}

func retirementTemporaryOriginalTerminalDeadlines(rows []appservice.RuntimeTemporaryTargetScopedUseWitness, busy bool) ([]int64, error) {
	if busy {
		return nil, fmt.Errorf("original temporary terminal snapshot unknown: queue busy")
	}
	deadlines := make([]int64, 0, len(rows))
	for _, row := range rows {
		if row == nil || row.Facts().SettledAtUnixMS <= 0 {
			return nil, fmt.Errorf("original temporary terminal snapshot unknown: missing settlement")
		}
		deadlines = append(deadlines, row.Facts().SettledAtUnixMS+500)
	}
	return deadlines, nil
}

func TestNativeCompositionTemporaryPublicRevokeKeepsEstablishedBodyAndRetiresFutureActor(t *testing.T) {
	f := newRetirementControllerFixture(t, false, 948001)
	c := &productionTemporaryTargets
	// This test verifies retirement and the original established body, not the
	// nonblocking public admission boundary. Dispatched peer callbacks must also
	// finish before this fixture enters a one-shot collection transition.
	withLane := retirementTemporaryWithControllerLanes
	refresh := func() (err error) {
		// Preserve refresh's input/cancellation and panic-to-source contract;
		// its original two-second context still starts inside refreshLocked.
		defer func() {
			if recover() != nil {
				err = appservice.ErrRuntimeTemporaryTargetRouteSource
			}
		}()
		parent := t.Context()
		if c == nil || parent == nil || parent.Err() != nil || f.service == nil {
			return appservice.ErrRuntimeTemporaryTargetRouteSource
		}
		return withLane(func() error {
			if parent.Err() != nil {
				return appservice.ErrRuntimeTemporaryTargetRouteSource
			}
			return c.refreshLocked(parent, f.service, f.profile)
		})
	}
	flush := func() error {
		ctx := t.Context()
		if c == nil || ctx == nil || ctx.Err() != nil || f.service == nil {
			return appservice.ErrRuntimeTemporaryTargetRouteSource
		}
		return withLane(func() error {
			if ctx.Err() != nil {
				return appservice.ErrRuntimeTemporaryTargetRouteSource
			}
			// No new context, retry, ACK or settlement deadline is introduced.
			return c.flushLocked(ctx, f.service)
		})
	}
	read, err := f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile, Target: &f.target})
	if err != nil {
		t.Fatal(err)
	}
	preview, err := f.service.PreviewRuntimeScopedTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRoutePreviewRequest{Context: f.context, ExpectedSlotRevision: read.SlotRevision, DurationSeconds: 300, SelectedCandidateReference: f.selected}, newNativeTemporaryTargetReader().(appservice.RuntimeTemporaryTargetScopedPrepareReader))
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{"expected_slot_revision": preview.SlotRevision, "preview_id": preview.PreviewID, "preview_sha256": preview.PreviewSHA256, "profile_id": f.profile})
	_ = compositionMutation(t, f.service, appservice.CoreMutationApplyRuntimeTemporaryTargetRoute, payload, 948002)
	if err := refresh(); err != nil {
		t.Fatal(err)
	}
	// Run before t.Context is cancelled by t.Cleanup; terminal retirement
	// still waits only until the original EOF+500ms, including Fatal paths.
	defer func() {
		_ = withLane(func() error {
			f.releaseAndJoinHeld(t)
			rows, busy := native.DrainRuntimeTemporaryTargetScopedUsesWithStatus(128)
			deadlines, err := retirementTemporaryOriginalTerminalDeadlines(rows, busy)
			if err != nil {
				t.Error(err) // Unknown remains a failure even if the later read is empty.
			}
			native.StopTun()
			c.service, c.profile, c.owned = nil, "", nil // Temporary lane is already held.
			var latest int64
			for _, deadline := range deadlines {
				latest = max(latest, deadline)
			}
			if wait := time.Until(time.UnixMilli(latest)); latest > 0 && wait > 0 {
				timer := time.NewTimer(wait)
				defer timer.Stop()
				select {
				case <-timer.C:
				case <-t.Context().Done():
					t.Error("original terminal cleanup cancelled")
				}
			}
			remaining, busy := native.DrainRuntimeTemporaryTargetScopedUsesWithStatus(128)
			if busy {
				t.Error("original temporary terminal pruning unknown: queue busy")
			} else if len(remaining) != 0 {
				if err == nil {
					t.Error("production expiry pruning retained owned terminal rows", len(remaining))
				} else {
					t.Log("original terminal deadline remains unknown; later observed rows", len(remaining))
				}
			}
			if !native.TemporaryTargetScopedExecutionRegistryEmpty() {
				t.Error("temporary fixture retained an actor or unACKed original terminal after Stop")
			}
			return nil
		})
	}()
	done := f.hold(t)
	if f.original.Load() != 1 || f.chosen.Load() != 1 || f.origin.Load() != 2 {
		t.Fatal("held selected request count")
	}
	read, err = f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile})
	if err != nil || len(read.Records) != 1 {
		t.Fatal("actual committed temporary record", err)
	}
	r := read.Records[0]
	originalRecord := r.Scoped
	payload, _ = json.Marshal(map[string]any{"expected_record_revision": r.Revision, "expected_record_sha256": r.Scoped.IdentitySHA256, "expected_slot_revision": read.RecordSlotRevisions[r.Scoped.RecordID], "profile_id": f.profile, "record_id": r.Scoped.RecordID})
	_ = compositionMutation(t, f.service, appservice.CoreMutationRevokeRuntimeTemporaryTargetRoute, payload, 948003)
	if err := refresh(); err != nil {
		t.Fatal("real revoked empty replacement", err)
	}
	witness, err := native.ReadRuntimeTemporaryTargetScopedExecution(t.Context(), f.profile)
	if err != nil || len(witness.Installed()) != 0 {
		t.Fatal("revoked actor remains executable", err)
	}
	f.finishHeld(t, done)
	if err := flush(); err != nil {
		t.Fatal("original actual terminal one-shot controller report", err)
	}
	after, err := f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile})
	if err != nil || after.Records[0].State != appservice.RuntimeTemporaryTargetRevoked || !reflect.DeepEqual(after.Records[0].Scoped, originalRecord) || len(after.Records[0].ScopedRecentUses) != 1 {
		t.Fatal("revocation lost original history or rewrote review", err)
	}
	use := after.Records[0].ScopedRecentUses[0]
	if use.RecordID != originalRecord.RecordID || use.RecordSHA256 != originalRecord.IdentitySHA256 || use.StartedAtUnixMS > after.Records[0].ChangedAtUnixMS || use.SettledAtUnixMS < after.Records[0].ChangedAtUnixMS || use.UploadBytes == 0 || use.DownloadBytes < uint64(len(f.body)) || use.DialOutcome != "returned_connection" {
		t.Fatal("late temporary history lacks the exact original pre-revoke allocation and full transport facts")
	}
	if body, metadata, err := f.exchange(t); err != nil || metadata.RouteScopedExecution != nil || !reflect.DeepEqual(body, f.body) || f.original.Load() != 2 || f.chosen.Load() != 1 || f.origin.Load() != 3 {
		t.Fatal("future request did not use original exactly once", err)
	}
}

func TestNativeCompositionPersistentDisabledSourceABANeedsReviewKeepsEstablishedBody(t *testing.T) {
	f := newRetirementControllerFixture(t, true, 949001)
	c := &productionPersistentRepairs
	// This case exercises the installed disable/ABA transition, not the
	// independent nonblocking refresh-admission boundary. Serialize with both
	// worker refresh and its lease-renewal reads using the actual lane mutex.
	refresh := func() error {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.refreshLocked(t.Context(), f.service, f.profile)
	}
	statusJSON, err := native.DNSCaptureStatusJSON()
	if err != nil {
		t.Fatal(err)
	}
	var status map[string]any
	if json.Unmarshal([]byte(statusJSON), &status) != nil {
		t.Fatal("actual native DNS status")
	}
	verificationID := "verify:retirement-controller"
	ticket := map[string]any{"verification_id": verificationID, "source": status["source"], "route_snapshot_sha256": "", "route_snapshot_generation": 0}
	ticketJSON, _ := json.Marshal(ticket)
	// Re-read the same ordinary occurrence through the real prepare reader. The
	// actual capture reference, never a reconstructed JSON authority, starts the
	// independent TLS/full-body manual verification.
	temporary, err := f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile, Target: &f.target})
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := f.service.PreviewRuntimeScopedTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRoutePreviewRequest{Context: f.context, ExpectedSlotRevision: temporary.SlotRevision, DurationSeconds: 300, SelectedCandidateReference: f.selected}, newNativeTemporaryTargetReader().(appservice.RuntimeTemporaryTargetScopedPrepareReader))
	if err != nil {
		t.Fatal(err)
	}
	beginJSON, _ := json.Marshal(map[string]any{"ticket": ticket, "profile_id": f.profile, "target": f.target, "candidate_tags": []string{}, "timeout_ms": 3000,
		"deadline_unix_ms": time.Now().Add(3 * time.Second).UnixMilli(), "scoped_capture_reference": prepared.Scoped.Source.CaptureReference,
		"scoped_selected_candidate_reference": f.selected, "http_contract": map[string]any{"path": "/", "status_code": 200, "body_limit": 1024, "body_sha256": fmt.Sprintf("%x", sha256.Sum256(f.body))}})
	if _, err := native.BeginTargetVerificationJSON(string(beginJSON)); err != nil {
		t.Fatal("independent actual manual verification", err)
	}
	completed := false
	until := time.Now().Add(4 * time.Second)
	for time.Now().Before(until) {
		raw, err := native.TargetVerificationStatusJSON(string(ticketJSON))
		if err != nil {
			t.Fatal(err)
		}
		var result map[string]any
		_ = json.Unmarshal([]byte(raw), &result)
		if result["disposition"] == "completed" {
			completed = true
			break
		}
		if result["disposition"] != "running" {
			t.Fatal("real manual verification failed", result["disposition"])
		}
		time.Sleep(time.Millisecond)
	}
	if !completed {
		t.Fatal("actual manual ledger did not complete")
	}
	read, err := f.service.ReadRuntimePersistentRepairs(t.Context(), f.profile)
	if err != nil {
		t.Fatal(err)
	}
	yes, no := true, false
	preview, err := f.service.PreviewRuntimePersistentRepair(t.Context(), appservice.RuntimePersistentRepairPreviewRequest{Context: f.context, ExpectedCollectionRevision: read.CollectionRevision, ComparisonReference: verificationID, SelectedCandidateReference: f.selected, PersistentPermissions: &appservice.RuntimePersistentRepairScopedPermissionIntent{WithinOriginalGroup: &yes, AllowSelectedOtherRoot: &no, DirectToProxy: &no, ProxyToDirect: &no}}, newNativeTemporaryTargetReader())
	if err != nil {
		t.Fatal("actual independent persistent review", err)
	}
	payload, _ := json.Marshal(map[string]any{"acknowledge_expanded_scope": false, "acknowledge_persistent": true, "acknowledge_priority": false, "expected_collection_revision": preview.CollectionRevision, "preview_id": preview.PreviewID, "preview_sha256": preview.PreviewSHA256, "profile_id": f.profile})
	_ = compositionMutation(t, f.service, appservice.CoreMutationApplyRuntimePersistentRepair, payload, 949002)
	if err := refresh(); err != nil {
		t.Fatal(err)
	}
	// A test Cleanup runs after t.Context cancellation. Join/prune this
	// original body first, without rebasing its End+500ms retirement fence.
	defer func() {
		f.releaseAndJoinHeld(t)
		var deadlines []int64
		for _, row := range native.DrainRuntimePersistentRepairScopedUses(128) {
			deadlines = append(deadlines, row.Facts().EndedAtUnixMS+500)
		}
		native.StopTun()
		c.mu.Lock()
		c.service, c.profile, c.owned = nil, "", nil
		c.mu.Unlock()
		observationRetryPruneOriginalTerminals(t, deadlines, func() int { return len(native.DrainRuntimePersistentRepairScopedUses(128)) })
		if !native.PersistentRepairScopedExecutionRegistryEmpty() {
			t.Error("persistent fixture retained an actor or unACKed original terminal after Stop")
		}
	}()
	done := f.hold(t)
	read, err = f.service.ReadRuntimePersistentRepairs(t.Context(), f.profile)
	if err != nil || len(read.Records) != 1 {
		t.Fatal("actual persistent committed record", err)
	}
	r := read.Records[0]
	immutable := r.Scoped
	payload, _ = json.Marshal(map[string]any{"enabled": false, "expected_collection_revision": read.CollectionRevision, "expected_configuration_revision": read.ConfigurationRevision, "expected_record_revision": r.Revision, "expected_record_sha256": r.RecordSHA256(), "profile_id": f.profile, "record_id": r.RecordID()})
	_ = compositionMutation(t, f.service, appservice.CoreMutationSetRuntimePersistentRepairEnabled, payload, 949003)
	if err := refresh(); err != nil {
		t.Fatal("disabled actual actor retirement", err)
	}
	// Disable retires future allocation, not this original already sent body.
	// Settle its actual receipt before the independent source-change case;
	// an ABA source retirement must not borrow obsolete native authority.
	f.finishHeld(t, done)
	retirementControllerFlushOnce(t, func() error { return c.flushOwned(t.Context()) })
	disabled, err := f.service.ReadRuntimePersistentRepairs(t.Context(), f.profile)
	if err != nil || len(disabled.Records[0].ScopedRecentUses) != 1 || disabled.Records[0].State != appservice.RuntimePersistentRepairDisabled || !reflect.DeepEqual(disabled.Records[0].Scoped, immutable) {
		t.Fatal("disable lost original late use or rewrote review", err)
	}
	use := disabled.Records[0].ScopedRecentUses[0]
	if use.RecordID != immutable.ID || use.RecordSHA256 != immutable.IdentitySHA256 || use.ActivationRevision != r.Revision || use.StartedAtUnixMS > disabled.Records[0].ChangedAtUnixMS || use.EndedAtUnixMS < disabled.Records[0].ChangedAtUnixMS || use.UploadBytes == 0 || use.DownloadBytes < uint64(len(f.body)) || use.Outcome != "stream_complete" {
		t.Fatal("late persistent history lacks the exact original pre-disable allocation and full transport facts")
	}
	selector, ok := tunnel.Proxies()["Review"].Adapter().(interface{ Set(string) error })
	if !ok {
		t.Fatal("real manual selector facet missing")
	}
	if err := selector.Set("alternate"); err != nil {
		t.Fatal(err)
	}
	if err := selector.Set("Inner"); err != nil {
		t.Fatal(err)
	}
	if err := refresh(); err != nil {
		t.Fatal("actual disabled-source ABA audit", err)
	}
	after, err := f.service.ReadRuntimePersistentRepairs(t.Context(), f.profile)
	if err != nil || after.Records[0].State != appservice.RuntimePersistentRepairNeedsReview || !reflect.DeepEqual(after.Records[0].Scoped, immutable) || after.ConfigurationRevision != read.ConfigurationRevision {
		t.Fatal("disabled ABA silently rebound immutable review", err)
	}
	witness, err := native.ReadRuntimePersistentRepairScopedExecution(t.Context(), f.profile)
	if err != nil || len(witness.Installed()) != 0 {
		t.Fatal("needs-review actor remains executable", err)
	}
	after, err = f.service.ReadRuntimePersistentRepairs(t.Context(), f.profile)
	if err != nil || len(after.Records[0].ScopedRecentUses) != 1 || after.Records[0].State != appservice.RuntimePersistentRepairNeedsReview || !reflect.DeepEqual(after.Records[0].Scoped, immutable) {
		t.Fatal("needs-review transition lost settled original history", err)
	}
	f.originalTLSFailure.Store(false) // The controlled origin is now reachable natively; no new repair grant.
	if body, metadata, err := f.exchange(t); err != nil || metadata.RouteScopedExecution != nil || !reflect.DeepEqual(body, f.body) || f.original.Load() != 3 || f.chosen.Load() != 2 || f.origin.Load() != 3 {
		t.Fatal("future original body was replayed or repaired without review", err, f.original.Load(), f.chosen.Load(), f.origin.Load())
	}
}

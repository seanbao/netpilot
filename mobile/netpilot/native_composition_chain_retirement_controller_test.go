//go:build netpilot_native_composition

package netpilot

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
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

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	native "github.com/seanbao/netpilot/mobile/mihomo"
	"google.golang.org/protobuf/proto"
)

// The tag supplies only the existing host-owned TUN/platform lifecycle. Core
// policy/review, owner/parser, Rank, sockets, windows, chain custody, retirement
// and durable ACK are real. This is not Android or public-network proof.
type compositionChainFixture struct {
	service                        *appservice.Service
	controller                     *scopedEnhancementController
	reader                         appservice.RuntimeCatalogReader
	profile, owner, artifact, host string
	target                         routing.TargetIdentity
	network                        *model.RuntimeNetworkContextObservation
	roots                          *x509.CertPool
	body                           []byte
	slow, fast                     atomic.Int64
	holdBody                       atomic.Bool
	heldStarted                    chan struct{}
	heldRelease                    chan struct{}
	heldReleaseOnce                sync.Once
	beforeCONNECTReply             func()
	slowHelloDelay, fastHelloDelay atomic.Int64
	applicationRequests            atomic.Int64
	lastRefreshResult              appservice.RuntimeRoutePlanSnapshotResult
}

func compositionChainProxy(t *testing.T, origin, domain string, count *atomic.Int64, beforeReply ...func()) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "CONNECT" || (r.Host != "8.8.8.8:443" && r.Host != domain) {
			http.Error(w, "undeclared destination", http.StatusBadGateway)
			return
		}
		count.Add(1)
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
		_ = client.SetDeadline(time.Now().Add(10 * time.Second))
		_ = upstream.SetDeadline(time.Now().Add(10 * time.Second))
		for _, before := range beforeReply {
			before()
		}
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

func newCompositionChainFixture(t *testing.T) *compositionChainFixture {
	t.Helper()
	return newCompositionChainFixtureWithController(t, &productionScopedEnhancements)
}

func (f *compositionChainFixture) executeControl(t *testing.T, id string, request *contractv1.ExecuteRequest, mutation *contractv1.MutationRef) *contractv1.ResponseEnvelope {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second).UnixMilli()
	envelope := &contractv1.RequestEnvelope{ProtocolVersion: proto.Uint32(contractv1.ProtocolVersion),
		SchemaFingerprint: proto.String(contractv1.SchemaFingerprint), RequestId: &id, DeadlineUnixMs: &deadline,
		MutationRef: mutation, Request: &contractv1.RequestEnvelope_Execute{Execute: request}}
	input, err := proto.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	// Match the mobile composition root: each binary request receives a
	// fresh real Native reader, including OP133 during observation settlement.
	executor := controlv1.NewExecutor(f.service)
	executor.RuntimeCatalogReader = newNativeRuntimeCatalogReader()
	executor.BeforeScopedEnhancementCatalogAdmission = f.controller.flush
	executor.RefreshScopedEnhancements = f.controller.refresh
	response := &contractv1.ResponseEnvelope{}
	if err := proto.Unmarshal(executor.Execute(t.Context(), input), response); err != nil {
		t.Fatal(err)
	}
	return response
}

func (f *compositionChainFixture) buildSnapshot(t *testing.T, id string, version model.StateVersion) *contractv1.ResponseEnvelope {
	t.Helper()
	return f.executeControl(t, id, &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_BuildRoutePlanSnapshot{
		BuildRoutePlanSnapshot: &contractv1.BuildRoutePlanSnapshotRequest{ArtifactSha256: f.artifact,
			Context: &contractv1.RuntimePathPlanningContext{ProfileId: f.profile,
				ExpectedStateVersion: &contractv1.StateVersion{Lineage: version.Lineage, Generation: version.Generation},
				NetworkContext: &contractv1.RuntimeNetworkContextSnapshot{AndroidNetworkGeneration: f.network.AndroidNetworkGeneration,
					Revision: f.network.Revision, Transport: contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_WIFI,
					Ipv4Available: f.network.IPv4Available, DnsEpoch: f.network.DNSEpoch, RouteEpoch: f.network.RouteEpoch}}}}}, nil)
}

func TestNativeCompositionSnapshotWaitsForOriginalHTTPSReceipt(t *testing.T) {
	c := compositionScopedFailureController()
	f := newCompositionChainGrantFixture(t, c, nil, true)
	body, metadata, err := f.exchange(t)
	if err != nil || metadata.RouteScopedExecution == nil || sha256.Sum256(body) != sha256.Sum256(f.body) {
		t.Fatal("original HTTPS download", err)
	}
	readVersion := func() model.StateVersion {
		t.Helper()
		state, err := f.service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
		if err != nil {
			t.Fatal(err)
		}
		return state.StateVersion
	}
	// Hold only the terminal acknowledgement. All earlier native witnesses
	// go through the real learner. Each retry must retain the same Close.
	ingest := c.ports.ingest
	var terminal appservice.RuntimeEnhancementTargetOutcomeWitness
	c.ports.ingest = func(ctx context.Context, learner *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		var ready []appservice.RuntimeEnhancementTargetOutcomeWitness
		for _, row := range rows {
			if row.Facts().Kind == "transport_closed" {
				if terminal != nil && row != terminal {
					t.Fatal("replaced original Close receipt")
				}
				terminal = row
			} else {
				ready = append(ready, row)
			}
		}
		if len(ready) == 0 {
			return nil
		}
		return ingest(ctx, learner, ready)
	}
	owned := c.owned
	for i := 0; i < 2; i++ {
		if _, err := f.service.ReadRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{
			ProfileID: f.profile, Target: &f.target, NowUnixMS: time.Now().UnixMilli(),
		}); err != nil {
			t.Fatal(err)
		}
		reply := f.buildSnapshot(t, fmt.Sprintf("https-pending-%d", i), readVersion())
		failure := reply.GetError()
		if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE || !failure.GetRetryable() ||
			len(failure.GetFieldViolations()) != 1 || failure.FieldViolations[0].Field != "build_route_plan_snapshot.scoped_observations" ||
			reply.GetExecute() != nil || c.owned != owned || !owned.Installed() ||
			terminal == nil || len(c.pending) != 1 || c.pending[0] != terminal || terminal.Facts().Flow.TerminalSettled() {
			t.Fatal("pending OP133 changed publication or receipt", failure)
		}
	}
	c.ports.ingest = ingest
	before := readVersion()
	reply := f.buildSnapshot(t, "https-ack", before)
	after := readVersion()
	if !terminal.Facts().Flow.TerminalSettled() || len(c.pending) != 0 || after.Generation <= before.Generation ||
		reply.GetExecute() != nil || reply.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_CONFLICT {
		t.Fatal("accepted terminal did not fence the old snapshot", reply.GetError())
	}
	reply = f.buildSnapshot(t, "https-settled", after)
	if reply.GetExecute().GetBuildRoutePlanSnapshot() == nil || reply.GetError() != nil || f.applicationRequests.Load() != 1 {
		t.Fatal("fresh OP133 failed or replayed HTTPS", reply.GetError())
	}
}

// A slow final fence can use up the original Close observation window.
// An otherwise idle device has no subsequent socket or drain to reap it.
func TestNativeCompositionExpiredCloseReleasesWithoutAnotherConnection(t *testing.T) {
	c := compositionScopedFailureController()
	f := newCompositionChainWorkload(t, c, nil, false, "fallback", 25*time.Millisecond)
	counts := func() map[string]int64 {
		t.Helper()
		raw, err := native.TrafficJSON()
		var stats map[string]int64
		if err != nil || json.Unmarshal([]byte(raw), &stats) != nil {
			t.Fatal("native counters", err)
		}
		return stats
	}
	before := counts()
	ingest := c.ports.ingest
	var closeRow *native.ScopedEnhancementTCPOutcome
	c.ports.ingest = func(ctx context.Context, l *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		for _, row := range rows {
			if tcp, ok := row.(*native.ScopedEnhancementTCPOutcome); ok && tcp.TerminalObservationPending() {
				closeRow = tcp
				return context.DeadlineExceeded
			}
		}
		return ingest(ctx, l, rows)
	}
	body, m, err := f.exchange(t)
	if err != nil || !bytes.Equal(body, f.body) || m.RouteScopedExecution == nil {
		t.Fatal("actual HTTPS response", err)
	}
	if err = c.flush(t.Context(), f.service); !errors.Is(err, context.DeadlineExceeded) || closeRow == nil {
		t.Fatal("expected the original unconfirmed Close", err)
	}
	c.ports.ingest = ingest
	until := closeRow.TerminalObservationRetryUntilUnixMS()
	if wait := time.Until(time.UnixMilli(until + 2)); wait > 0 {
		time.Sleep(wait)
	}
	// A pending pass must not drain a successor batch to fix accounting.
	drain := c.ports.drain
	c.ports.drain = func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
		t.Fatal("unexpected second drain")
		return nil
	}
	err = c.flush(t.Context(), f.service)
	c.ports.drain = drain
	after := counts()
	if err != nil || len(c.pending) != 0 || closeRow.Facts().Flow.TerminalSettled() ||
		after["learningTerminalExpired"]-before["learningTerminalExpired"] != 1 ||
		after["learningTerminalSettled"] != before["learningTerminalSettled"] {
		t.Fatal("idle expiry not accounted exactly once without ACK", err, len(c.pending), before, after)
	}
	f.download(t)
	next := counts()
	if next["learningTerminalExpired"] != after["learningTerminalExpired"] ||
		next["learningTerminalSettled"]-before["learningTerminalSettled"] != 1 ||
		f.applicationRequests.Load() != 2 {
		t.Fatal("new request lost, replayed or charged the old receipt", before, next)
	}
}

func TestNativeCompositionPendingGrantReviewSurvivesFreshReaderOP133UnchangedSource(t *testing.T) {
	f := newCompositionChainFixture(t)
	config, err := f.service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	grants, err := f.service.ReadEnhancementGrants(t.Context(), f.profile)
	if err != nil {
		t.Fatal(err)
	}
	source := ruleauthority.Read()
	owner, err := native.RouteAuthorityOwnerJSON()
	if err != nil || !ruleauthority.Current(source) || f.lastRefreshResult.Snapshot.CatalogExecution == nil {
		t.Fatal("actual current reviewed Native source", err)
	}
	catalogIdentity := f.lastRefreshResult.Snapshot.CatalogExecution.CatalogIdentitySHA256
	preview := f.executeControl(t, "pending-native-review", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_PreviewEnhancementGrant{
		PreviewEnhancementGrant: &contractv1.PreviewEnhancementGrantRequest{ProfileId: f.profile,
			ExpectedStateVersion:          &contractv1.StateVersion{Lineage: config.StateVersion.Lineage, Generation: config.StateVersion.Generation},
			ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySha256: catalogIdentity,
			Scope: &contractv1.PreviewEnhancementGrantRequest_Rule{Rule: &contractv1.EnhancementGrantRuleReference{BindingOrdinal: proto.Uint32(0)}},
			Permissions: &contractv1.EnhancementGrantPermissionIntent{WithinOriginalGroup: proto.Bool(true), OtherGroupNames: []string{},
				DirectToProxy: proto.Bool(false), ProxyToDirect: proto.Bool(false), ActiveProbe: proto.Bool(false), Hedge: proto.Bool(false)}}}}, nil)
	review := preview.GetExecute().GetPreviewEnhancementGrant().GetReview()
	if preview.GetError() != nil || review == nil || review.GetReplacesRecordId() == "" || review.GetReplacesRecordRevision() == 0 ||
		review.GetValidUntilUnixMs() <= time.Now().UnixMilli() {
		t.Fatal("new public pending review of the actual current rule grant", preview.GetError(), review)
	}
	originalReview := proto.Clone(review).(*contractv1.EnhancementGrantReview)
	confirm := &contractv1.ConfirmEnhancementGrantRequest{ProfileId: f.profile, ReviewId: review.ReviewId, ReviewSha256: review.ReviewSha256,
		ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision}
	canonical, err := controlv1.CanonicalMutationPayload(confirm)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(canonical)
	now := time.Now()
	created, expires := now.UnixMilli(), now.Add(time.Hour).UnixMilli()
	mutation := &contractv1.MutationRef{LogicalId: fmt.Sprintf("m1:%d:%d:%032x", created, expires, 959001),
		Operation: contractv1.Operation_OPERATION_CONFIRM_ENHANCEMENT_GRANT, PayloadFingerprint: fmt.Sprintf("sha256:%x", digest),
		CreatedUnixMs: created, ExpiresUnixMs: expires}
	build := f.buildSnapshot(t, "pending-native-review-op133", config.StateVersion)
	built := build.GetExecute().GetBuildRoutePlanSnapshot()
	if build.GetError() != nil || built == nil {
		t.Fatal("actual binary OP133 with fresh Native reader", build.GetError())
	}
	snapshot, err := routing.ParseCanonicalRoutePlanSnapshot(built.GetCanonicalSnapshotJson())
	if err != nil || snapshot.CatalogExecution == nil || snapshot.CatalogExecution.CatalogIdentitySHA256 != catalogIdentity {
		t.Fatal("OP133 changed the complete catalog source identity", err)
	}
	currentConfig, err := f.service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil || !reflect.DeepEqual(currentConfig, config) {
		t.Fatal("OP133 changed Core configuration or state", err)
	}
	currentGrants, err := f.service.ReadEnhancementGrants(t.Context(), f.profile)
	if err != nil || !reflect.DeepEqual(currentGrants, grants) {
		t.Fatal("OP133 changed grant collection/slot CAS", err)
	}
	currentOwner, err := native.RouteAuthorityOwnerJSON()
	if err != nil || currentOwner != owner || ruleauthority.Read() != source || !ruleauthority.Current(source) ||
		!proto.Equal(review, originalReview) || originalReview.GetValidUntilUnixMs() <= time.Now().UnixMilli() {
		t.Fatal("OP133 changed the real owner/artifact/structural source or original review lifetime", err)
	}
	confirmed := f.executeControl(t, "pending-native-review-confirm", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ConfirmEnhancementGrant{
		ConfirmEnhancementGrant: confirm}}, mutation)
	result := confirmed.GetExecute().GetConfirmEnhancementGrant()
	if confirmed.GetError() != nil || result == nil || result.GetMutation().GetState() != contractv1.MutationState_MUTATION_STATE_COMMITTED ||
		result.GetResult().GetRecordId() == "" || result.GetResult().GetRevision() != originalReview.GetReplacesRecordRevision()+1 ||
		!proto.Equal(review, originalReview) {
		t.Fatal("original public pending review must remain confirmable after unchanged-source fresh-reader OP133", confirmed.GetError(), result)
	}
}

func newCompositionChainFixtureWithController(t *testing.T, controller *scopedEnhancementController, readers ...appservice.RuntimeCatalogReader) *compositionChainFixture {
	return newCompositionChainFixtureWithService(t, controller, nil, readers...)
}

// A supplied Service is used from the first profile/grant/opaque lease. The
// default entry keeps its original in-memory composition and cleanup order.
func newCompositionChainFixtureWithService(t *testing.T, controller *scopedEnhancementController, service *appservice.Service, readers ...appservice.RuntimeCatalogReader) *compositionChainFixture {
	t.Helper()
	return newCompositionChainGrantFixture(t, controller, service, false, readers...)
}

func newCompositionChainGrantFixture(t *testing.T, controller *scopedEnhancementController, service *appservice.Service, hedge bool, readers ...appservice.RuntimeCatalogReader) *compositionChainFixture {
	t.Helper()
	return newCompositionChainWorkload(t, controller, service, hedge, "fallback", 0, readers...)
}

// A short interval changes only the test origin's payload and pacing. The
// controller, deadlines and all Native and Core delegates stay in production.
func newCompositionChainWorkload(t *testing.T, controller *scopedEnhancementController, service *appservice.Service, hedge bool, groupType string, intervalOverride time.Duration, readers ...appservice.RuntimeCatalogReader) *compositionChainFixture {
	t.Helper()
	if controller == nil {
		t.Fatal("actual fixture controller required")
	}
	if controller != &productionScopedEnhancements {
		// Its process-lifetime worker shares the native wake/receipt queues.
		// Hold the empty production holder until every owned cleanup completes;
		// no second controller may drain the local publisher's actual rows.
		productionScopedEnhancements.mu.Lock()
		if productionScopedEnhancements.service != nil || productionScopedEnhancements.learner != nil || productionScopedEnhancements.owned != nil || len(productionScopedEnhancements.pending) != 0 {
			productionScopedEnhancements.mu.Unlock()
			t.Fatal("local fixture cannot borrow an occupied production holder")
		}
		t.Cleanup(productionScopedEnhancements.mu.Unlock)
	}
	if service == nil {
		service = appservice.New()
	}
	f := &compositionChainFixture{service: service, controller: controller, body: bytes.Repeat([]byte("verified native automatic chain body\n"), 4096), network: &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 7, Revision: 3, Transport: "wifi", IPv4Available: true, DNSEpoch: 2, RouteEpoch: 1}, heldStarted: make(chan struct{}, 1), heldRelease: make(chan struct{})}
	if intervalOverride > 0 {
		f.body = f.body[:2048]
	}
	if len(readers) > 1 {
		t.Fatal("only one original native reader may own the fixture")
	}
	if len(readers) == 1 {
		f.reader = readers[0]
	}
	t.Cleanup(func() { _ = f.service.Close() })
	origin := func(interval time.Duration, delay *atomic.Int64) *httptest.Server {
		if intervalOverride > 0 {
			interval = intervalOverride
		}
		s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			f.applicationRequests.Add(1)
			if r.Method != "GET" || r.URL.Path != "/fixture" {
				http.Error(w, "undeclared business", http.StatusBadRequest)
				return
			}
			held := f.holdBody.CompareAndSwap(true, false)
			w.Header().Set("Content-Length", fmt.Sprint(len(f.body)))
			chunk := (len(f.body) + 2) / 3
			for offset := 0; offset < len(f.body); offset += chunk {
				timer := time.NewTimer(interval)
				select {
				case <-timer.C:
				case <-r.Context().Done():
					timer.Stop()
					return
				}
				if _, err := w.Write(f.body[offset:min(offset+chunk, len(f.body))]); err != nil {
					return
				}
				w.(http.Flusher).Flush()
				if held && offset == 0 {
					f.heldStarted <- struct{}{}
					select {
					case <-f.heldRelease:
					case <-r.Context().Done():
						return
					}
				}
			}
		}))
		if hedge {
			s.TLS = &tls.Config{GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
				time.Sleep(time.Duration(delay.Load()))
				return nil, nil
			}}
		}
		s.StartTLS()
		t.Cleanup(s.Close)
		return s
	}
	slow, fast := origin(2*time.Second, &f.slowHelloDelay), origin(1050*time.Millisecond, &f.fastHelloDelay)
	f.roots = x509.NewCertPool()
	f.roots.AddCert(slow.Certificate())
	f.roots.AddCert(fast.Certificate())
	f.host = slow.Certificate().DNSNames[0]
	f.target = routing.TargetIdentity{Kind: routing.TargetDomain, Value: f.host, Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
	domain := net.JoinHostPort(f.host, "443")
	a := compositionChainProxy(t, slow.Listener.Addr().String(), domain, &f.slow, func() {
		if f.beforeCONNECTReply != nil {
			f.beforeCONNECTReply()
		}
	})
	b := compositionChainProxy(t, fast.Listener.Addr().String(), domain, &f.fast)
	pa, pb := netip.MustParseAddrPort(a.Listener.Addr().String()), netip.MustParseAddrPort(b.Listener.Addr().String())
	yaml := fmt.Sprintf("mode: rule\nproxies:\n  - {name: original, type: http, server: '%s', port: %d}\n  - {name: alternate, type: http, server: '%s', port: %d}\nproxy-groups:\n  - {name: Inner, type: select, proxies: [original]}\n  - {name: Review, type: %s, url: https://%s/fixture, interval: 0, lazy: true, proxies: [Inner, alternate]}\nrules:\n  - DOMAIN,%s,Review\n  - MATCH,REJECT\n", pa.Addr(), pa.Port(), pb.Addr(), pb.Port(), groupType, f.host, f.host)
	yes, no := true, false
	f.installChainWorkload(t, yaml, appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &yes, OtherGroupNames: []string{}, DirectToProxy: &no, ProxyToDirect: &no, ActiveProbe: &no, Hedge: &hedge})
	// Runs before listener cleanup even if an assertion fails while held.
	t.Cleanup(func() { f.heldReleaseOnce.Do(func() { close(f.heldRelease) }) })
	return f
}

func (f *compositionChainFixture) installChainWorkload(t *testing.T, yaml string, permissions appservice.EnhancementGrantPermissionIntent) {
	t.Helper()
	profile, err := f.service.SaveProfile(t.Context(), model.ImportProfileRequest{SourceName: "actual-chain-controller.yaml", Content: yaml})
	if err != nil {
		t.Fatal(err)
	}
	f.profile = profile.ID
	policy := []byte(fmt.Sprintf(`{"policy":{"bandwidth_bytes":524288,"cache_ttl_seconds":3600,"candidate_paths":[{"type":"PATH_TYPE_DIRECT"},{"name":"Review","type":"PATH_TYPE_PROXY_GROUP"}],"enabled":true,"log_level":"RUNTIME_LOG_LEVEL_INFO","probe_expected":"auto","probe_timeout_ms":5000,"strategy":"RUNTIME_STRATEGY_BALANCED","suspect_threshold":2},"profile_id":%q}`, f.profile))
	compositionMutation(t, f.service, appservice.CoreMutationUpsertRuntimePolicy, policy, 956001)
	config, err := f.service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil || config.RuntimePolicy.Strategy != "balanced" {
		t.Fatal("actual balanced policy", err)
	}
	yes := true
	artifact, err := f.service.PrepareTunnelArtifact(t.Context(), model.PrepareTunnelArtifactRequest{ProfileID: f.profile, MinimumStateVersion: config.StateVersion, Target: model.TunnelArtifactTargetMihomo, SmartRouting: &yes, HostExecutionCapability: tunnelArtifactHostCapabilityForControllerTest()})
	if err != nil {
		t.Fatal(err)
	}
	f.owner, f.artifact = "rm1:"+strings.Repeat("7", 32)+":1", "sha256:"+artifact.ConfigHash
	cleanup, err := native.BeginNativeCompositionLab(artifact.ConfigYAML, f.owner, f.roots)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	catalog, err := f.service.AdmitRuntimeRouteCatalog(t.Context(), appservice.RuntimeCatalogAdmissionRequest{ProfileID: f.profile, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: f.owner, ExpectedArtifactSHA256: f.artifact, NowUnixMS: time.Now().UnixMilli()}, f.runtimeCatalogReader())
	if err != nil {
		t.Fatal(err)
	}
	review, err := f.service.PreviewEnhancementRuleGrant(t.Context(), appservice.EnhancementRuleGrantReviewRequest{ProfileID: f.profile, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, BindingOrdinal: 0, Permissions: permissions})
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{"expected_collection_revision": review.CollectionRevision, "expected_slot_revision": review.SlotRevision, "profile_id": f.profile, "review_id": review.ReviewID, "review_sha256": review.ReviewSHA256})
	compositionMutation(t, f.service, appservice.CoreMutationConfirmEnhancementGrant, payload, 956002)
	f.refresh(t)
	t.Cleanup(func() {
		// Actual lifecycle retirement precedes forgetting this fixture's holder.
		// No private native queue clear or fabricated ACK is used for cleanup.
		native.StopTun()
		f.controller.mu.Lock()
		if f.controller.service == f.service {
			f.controller.owned, f.controller.ownedCore, f.controller.renewalRequest = nil, nil, nil
			f.controller.learner = nil
			f.controller.service = nil
			f.controller.clearPending()
		}
		f.controller.mu.Unlock()
	})
}

func (f *compositionChainFixture) runtimeCatalogReader() appservice.RuntimeCatalogReader {
	if f.reader != nil {
		return f.reader
	}
	return newNativeRuntimeCatalogReader()
}

func (f *compositionChainFixture) refresh(t *testing.T) {
	t.Helper()
	if err := f.refreshOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func (f *compositionChainFixture) refreshOnce(ctx context.Context) error {
	// This fixture tests genuine comparison retirement, not nonblocking OP133
	// admission. Keep the process worker outside this single capture/publication
	// transition; production refresh keeps its original TryLock boundary.
	c := f.controller
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.flushLocked(ctx, f.service); err != nil {
		return fmt.Errorf("settle before native recapture: %w", err)
	}
	config, err := f.service.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		return fmt.Errorf("read actual fixture runtime config: %w", err)
	}
	catalog, err := f.service.AdmitRuntimeRouteCatalog(ctx, appservice.RuntimeCatalogAdmissionRequest{ProfileID: f.profile, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: f.owner, ExpectedArtifactSHA256: f.artifact, NowUnixMS: time.Now().UnixMilli()}, f.runtimeCatalogReader())
	if err != nil {
		return fmt.Errorf("admit actual fixture catalog: %w", err)
	}
	plans, err := f.service.BuildRuntimeCatalogRoutePlans(ctx, appservice.RuntimeCatalogPlanRequest{ProfileID: f.profile, ExpectedStateVersion: config.StateVersion, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, NetworkContext: f.network, NowUnixMS: time.Now().UnixMilli()})
	if err != nil {
		return fmt.Errorf("build actual fixture plans: %w", err)
	}
	canonical, err := routing.CanonicalRoutePlanSnapshotBytes(plans.BaselineSnapshot)
	if err != nil {
		return fmt.Errorf("encode actual fixture canonical snapshot: %w", err)
	}
	if _, err = native.InstallRoutePlanSnapshotForOwnerJSON(string(canonical), f.owner); err != nil {
		return fmt.Errorf("install actual fixture Native snapshot: %w", err)
	}
	request := appservice.RuntimeEnhancementExecutionCollectionRequest{ProfileID: f.profile, ExpectedStateVersion: plans.SourceStateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, NetworkContext: f.network}
	result := appservice.RuntimeRoutePlanSnapshotResult{CanonicalPayload: canonical, ProfileID: f.profile, SourceStateVersion: plans.SourceStateVersion, Snapshot: plans.BaselineSnapshot}
	f.lastRefreshResult = result // Exact original input, not a recapture or authority.
	if err = c.refreshLocked(ctx, f.service, request, nil); err != nil {
		return fmt.Errorf("actual production collection refresh: %w", err)
	}
	return nil
}

func (f *compositionChainFixture) exchange(t *testing.T) ([]byte, *C.Metadata, error) {
	t.Helper()
	return f.exchangeFrom(32217)
}

func (f *compositionChainFixture) exchangeFrom(sourcePort uint16) ([]byte, *C.Metadata, error) {
	client, ingress := net.Pipe()
	m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: f.host, DstIP: netip.MustParseAddr("8.8.8.8"), DstPort: 443, SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: sourcePort}
	done := make(chan struct{})
	go func() { tunnel.Tunnel.HandleTCPConn(ingress, m); close(done) }()
	conn := tls.Client(client, &tls.Config{RootCAs: f.roots, ServerName: f.host, MinVersion: tls.VersionTLS12})
	_ = conn.SetDeadline(time.Now().Add(12 * time.Second))
	_, err := fmt.Fprintf(conn, "GET /fixture HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", f.host)
	var body []byte
	if err == nil {
		var response *http.Response
		response, err = http.ReadResponse(bufio.NewReader(conn), nil)
		if err == nil {
			body, err = io.ReadAll(io.LimitReader(response.Body, int64(len(f.body)+1)))
			_ = response.Body.Close()
			if response.StatusCode != http.StatusOK || response.ContentLength != int64(len(f.body)) || len(response.TransferEncoding) != 0 {
				err = fmt.Errorf("non-qualified HTTP response")
			}
		}
	}
	if err == nil && (!conn.ConnectionState().HandshakeComplete || len(conn.ConnectionState().VerifiedChains) == 0) {
		err = fmt.Errorf("TLS identity not verified")
	}
	_ = conn.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		return nil, m, errors.New("actual native TLS stream did not settle")
	}
	return body, m, err
}

func (f *compositionChainFixture) download(t *testing.T) {
	t.Helper()
	// Keep the production consumer and lease scheduler running during I/O.
	// Holding c.mu across a multi-second download can prevent renewal of
	// the very collection this test expects to handle the next connection.
	body, m, err := f.exchange(t)
	c := f.controller
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil || sha256.Sum256(body) != sha256.Sum256(f.body) || m.RouteScopedExecution == nil {
		t.Fatal("actual verified TLS full body", err, len(body), m.RouteScopedExecution != nil)
	}
	err = c.flushLocked(t.Context(), f.service)
	if errors.Is(err, appservice.ErrRuntimeEnhancementObservationPending) && len(c.pending) > 0 {
		// The fixture owns c.mu, so the real worker cannot deliver this
		// batch's next pass. Drive only the same unacknowledged Close,
		// through the production controller and within both original limits.
		batch, learner, until := c.pendingBatch, c.pendingLearner, c.pendingUntil
		var terminal *appservice.RuntimeEnhancementTargetFlow
		for _, w := range c.pending {
			row := w.Facts()
			if row.Kind != "transport_closed" || row.Flow == nil {
				continue
			}
			if terminal != nil && terminal != row.Flow {
				t.Fatal("unexpected second download")
			}
			terminal = row.Flow
			closeLimit := time.UnixMilli(w.(interface{ TerminalObservationRetryUntilUnixMS() int64 }).TerminalObservationRetryUntilUnixMS())
			if closeLimit.Before(until) {
				until = closeLimit
			}
		}
		for terminal != nil && errors.Is(err, appservice.ErrRuntimeEnhancementObservationPending) && len(c.pending) > 0 {
			if c.pendingBatch != batch || c.pendingLearner != learner || !time.Now().Add(50*time.Millisecond).Before(until) {
				t.Fatal("original terminal batch replaced or unconfirmed at deadline", err)
			}
			time.Sleep(50 * time.Millisecond)
			err = c.flushLocked(t.Context(), f.service)
		}
		if terminal == nil || !terminal.TerminalSettled() || !time.Now().Before(until) {
			t.Fatal("missing original durable terminal ACK", err)
		}
	}
	if err != nil {
		t.Fatal("production window/terminal ingestion", err)
	}
}

func (f *compositionChainFixture) transfer(t *testing.T) appservice.RuntimeEnhancementTargetTransferEvidence {
	t.Helper()
	read, err := f.service.ReadRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{ProfileID: f.profile, Target: &f.target, NowUnixMS: time.Now().UnixMilli()})
	if err != nil || len(read.Entries) != 1 || read.Entries[0].Transfer == nil {
		t.Fatal("actual transfer projection", err, len(read.Entries))
	}
	return *read.Entries[0].Transfer
}

// The pause represents an already admitted production worker critical section,
// not an authority mock. Its eventual self-consumer, all fixture ports, Core,
// Native publisher and TLS exchange remain the original production paths.
func TestNativeCompositionChainFixtureRefreshWaitsForOwnedWorkerLane(t *testing.T) {
	f := newCompositionChainFixture(t)
	c := f.controller
	before, err := f.service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	owner, err := native.RouteAuthorityOwnerJSON()
	if err != nil {
		t.Fatal(err)
	}
	status, err := native.RoutePlanSnapshotStatusJSON()
	if err != nil {
		t.Fatal(err)
	}
	request := appservice.RuntimeEnhancementExecutionCollectionRequest{ProfileID: f.profile,
		ExpectedStateVersion:          f.lastRefreshResult.SourceStateVersion,
		ExpectedConfigurationRevision: before.ConfigurationRevision,
		CatalogIdentitySHA256:         f.lastRefreshResult.Snapshot.CatalogExecution.CatalogIdentitySHA256,
		NetworkContext:                f.network}

	var prepares, installs atomic.Int32
	c.mu.Lock()
	originalPrepare, originalInstall := c.ports.prepareCore, c.ports.install
	c.ports.prepareCore = func(ctx context.Context, service *appservice.Service, req appservice.RuntimeEnhancementExecutionCollectionRequest) (*appservice.RuntimeEnhancementExecutionCollection, error) {
		prepares.Add(1)
		return originalPrepare(ctx, service, req)
	}
	c.ports.install = func(ctx context.Context, next, expected *native.ScopedEnhancementExecutionCollection) error {
		installs.Add(1)
		return originalInstall(ctx, next, expected)
	}
	c.mu.Unlock()
	workerEntered, workerRelease, workerDone := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(workerRelease) }) }
	var workerError error
	var refreshDone chan struct{}
	t.Cleanup(func() {
		release()
		select {
		case <-workerDone:
		case <-time.After(3 * time.Second):
			t.Error("controlled worker did not release its original lane")
			return
		}
		if refreshDone != nil {
			select {
			case <-refreshDone:
			case <-time.After(3 * time.Second):
				t.Error("single fixture refresh did not terminate")
				return
			}
		}
		c.mu.Lock()
		c.ports.prepareCore, c.ports.install = originalPrepare, originalInstall
		c.mu.Unlock()
	})
	go func() {
		defer close(workerDone)
		c.mu.Lock()
		defer c.mu.Unlock()
		close(workerEntered)
		<-workerRelease
		workerError = c.flushOutcomesLocked(t.Context(), f.service)
	}()
	select {
	case <-workerEntered:
	case <-time.After(3 * time.Second):
		t.Fatal("controlled worker never acquired the real main lane")
	}
	// These are the unchanged public boundaries. The old fixture's first flush
	// would fail here; the validated public refresh must also stay nonblocking.
	if err := c.flush(t.Context(), f.service); !errors.Is(err, appservice.ErrRuntimeEnhancementControlBusy) {
		t.Fatal("occupied public flush did not preserve Busy", err)
	}
	if err := c.refresh(t.Context(), f.service, request, f.lastRefreshResult); !errors.Is(err, appservice.ErrRuntimeEnhancementControlBusy) {
		t.Fatal("occupied validated public refresh did not preserve Busy", err)
	}
	refreshStarted := make(chan struct{})
	refreshErrors := make(chan error, 1)
	refreshDone = make(chan struct{})
	go func() {
		defer close(refreshDone)
		close(refreshStarted)
		refreshErrors <- f.refreshOnce(t.Context())
	}()
	<-refreshStarted
	select {
	case <-refreshDone:
		t.Fatal("fixture refresh failed or advanced before the owned lane was released")
	case <-time.After(100 * time.Millisecond):
		// Only a test observation window; no production deadline is changed.
	}
	current, err := f.service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil || !reflect.DeepEqual(current, before) || prepares.Load() != 0 || installs.Load() != 0 || f.slow.Load() != 0 || f.fast.Load() != 0 {
		t.Fatal("waiting fixture changed Core, entered publication or sent business", err, prepares.Load(), installs.Load())
	}
	currentOwner, err := native.RouteAuthorityOwnerJSON()
	currentStatus, statusErr := native.RoutePlanSnapshotStatusJSON()
	if err != nil || statusErr != nil || currentOwner != owner || currentStatus != status {
		t.Fatal("waiting fixture changed original Native owner/snapshot", err, statusErr)
	}
	release()
	select {
	case <-workerDone:
	case <-time.After(3 * time.Second):
		t.Fatal("controlled original worker did not settle")
	}
	select {
	case <-refreshDone:
	case <-time.After(3 * time.Second):
		t.Fatal("released fixture did not finish its one original refresh")
	}
	if refreshError := <-refreshErrors; refreshError != nil {
		t.Fatal("single fixture refresh failed after worker release", refreshError)
	}
	if workerError != nil || prepares.Load() != 1 || installs.Load() != 1 || f.slow.Load() != 0 || f.fast.Load() != 0 {
		t.Fatal("release duplicated refresh/publication/business or lost worker error", workerError, prepares.Load(), installs.Load())
	}
	c.mu.Lock()
	live := c.service == f.service && c.owned != nil && c.ownedCore != nil && c.learner != nil && c.renewalRequest != nil &&
		c.owned.Current() && c.ownedCore.Current() && c.learner.Current() && c.renewalRequest.ProfileID == f.profile
	c.mu.Unlock()
	currentOwner, err = native.RouteAuthorityOwnerJSON()
	if !live || err != nil || currentOwner != owner || f.owner == "" || f.artifact == "" {
		t.Fatal("released refresh lost genuine Current/profile/Native owner", live, err)
	}
	// One real TLS exchange verifies the original body and owner, after the
	// no-business waiting/publication window. No request is replayed by refresh.
	f.download(t)
	if f.slow.Load() != 1 || f.fast.Load() != 0 {
		t.Fatal("single original body used/replayed an unexpected proxy", f.slow.Load(), f.fast.Load())
	}
}

// The first socket on the new automatic member has already closed. It
// starts a fresh series, while the original trial remains readable by
// identity. The cache does not guarantee which generation comes first.
func (f *compositionChainFixture) retiredTransfer(t *testing.T, original appservice.RuntimeEnhancementTargetTransferTrialSummary, comparisonID string) appservice.RuntimeEnhancementTargetTransferEvidence {
	t.Helper()
	read, err := f.service.ReadRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{
		ProfileID: f.profile, Target: &f.target, NowUnixMS: time.Now().UnixMilli(),
	})
	if err != nil || len(read.Entries) != 2 {
		t.Fatal("expected retired and fresh automatic member histories", err, len(read.Entries))
	}
	old, fresh := read.Entries[0], read.Entries[1]
	if old.Transfer == nil || fresh.Transfer == nil || old.ID == fresh.ID || old.RecordID != fresh.RecordID ||
		!reflect.DeepEqual(old.Source, fresh.Source) || !reflect.DeepEqual(old.Target, fresh.Target) {
		t.Fatal("automatic member histories lost their distinct entries or shared target and source")
	}
	if old.Transfer.Trial == nil {
		old, fresh = fresh, old
	}
	retired, next := old.Transfer, fresh.Transfer
	if retired.Trial == nil || *retired.Trial != original || retired.Withdrawal == nil ||
		retired.Withdrawal.ComparisonIdentitySHA256 != comparisonID {
		t.Fatal("withdrawal lost the original trial or comparison identity")
	}
	if len(retired.Paths) != 2 {
		t.Fatal("retirement lost a measured path")
	}
	baseline, trial := retired.Paths[0], retired.Paths[1]
	if baseline.CandidateIdentity != original.BaselineIdentity {
		baseline, trial = trial, baseline
	}
	if baseline.CandidateIdentity != original.BaselineIdentity || baseline.SampleCount != 3 || baseline.TrialSampleCount != 0 ||
		trial.CandidateIdentity != original.CandidateIdentity || trial.SampleCount != 3 || trial.TrialSampleCount != 3 {
		t.Fatal("retirement changed the original baseline or trial samples")
	}
	if next.State != "collecting" || next.Trial != nil || next.ComparisonIdentitySHA256 != "" || next.Withdrawal != nil ||
		next.ReviewContinuation != nil || next.Current != nil && next.Current.Trial != nil || len(next.Paths) != 1 || len(next.Adoptions) != 1 {
		t.Fatal("new automatic member inherited an old trial, comparison or sample history")
	}
	path, adoption := next.Paths[0], next.Adoptions[0]
	if path.SampleCount != 1 || path.TrialSampleCount != 0 || path.CandidateIdentity != original.CandidateIdentity || adoption.CandidateIdentity != path.CandidateIdentity ||
		adoption.Stage != "transport_closed" || adoption.Selection.RankBasis != string(routing.RoutePlanReasonOriginalPreferred) || adoption.Selection.ActualAttemptLane != "rank_selected" ||
		adoption.Selection.TrialIdentitySHA256 != "" || adoption.Selection.ComparisonIdentitySHA256 != "" {
		t.Fatal("fresh member did not start with one independent original-rule sample")
	}
	return *retired
}

func TestNativeCompositionProductionAutomaticChainRetirementSettlesRealTLSComparison(t *testing.T) {
	f := newCompositionChainFixture(t)
	root := tunnel.Proxies()["Review"].Adapter().(interface{ Now() string })
	if root.Now() != "Inner" {
		t.Fatal("original fallback baseline differs")
	}
	for i := 0; i < 3; i++ {
		f.download(t)
	}
	baseline := f.transfer(t)
	if baseline.Trial == nil || baseline.State != "trial_issued" {
		t.Fatal("real baseline did not issue finite trial", baseline.State)
	}
	originalTrial := *baseline.Trial
	if originalTrial.MaxNewConnections != 3 || originalTrial.MaxConcurrentConnections != 1 || originalTrial.DialTimeoutMS != 1000 || originalTrial.ValidUntilUnixMS <= originalTrial.IssuedAtUnixMS {
		t.Fatal("baseline did not retain original finite trial ceilings")
	}
	f.refresh(t)
	for i := 0; i < 3; i++ {
		f.download(t)
	}
	comparison := f.transfer(t)
	if comparison.State != "comparison_ready" || comparison.ComparisonIdentitySHA256 == "" || len(comparison.Paths) != 2 || f.slow.Load() != 3 || f.fast.Load() != 3 {
		t.Fatal("real qualified comparison missing", comparison.State, f.slow.Load(), f.fast.Load())
	}
	if comparison.Current == nil || comparison.Current.Trial == nil || comparison.Current.Trial.IdentitySHA256 != originalTrial.IdentitySHA256 || comparison.Current.Trial.UsedConnections == nil || *comparison.Current.Trial.UsedConnections != 3 || comparison.Current.Trial.ActiveConnections == nil || *comparison.Current.Trial.ActiveConnections != 0 || comparison.Current.Trial.RemainingConnections == nil || *comparison.Current.Trial.RemainingConnections != 0 {
		t.Fatal("actual native finite trial account was not fully spent")
	}
	// This genuine normal allocation retains the exact comparison chain guard.
	f.download(t)
	f.refresh(t)
	f.holdBody.Store(true)
	held := make(chan retirementControllerExchange, 1)
	go func() {
		body, metadata, err := f.exchange(t)
		held <- retirementControllerExchange{body: body, metadata: metadata, err: err}
	}()
	select {
	case <-f.heldStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("genuine established original body did not reach origin")
	}
	source := ruleauthority.Read()
	first := tunnel.Proxies()["Inner"]
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	_, _ = first.URLTest(cancelled, "https://"+f.host+"/fixture", nil)
	if root.Now() != "alternate" || ruleauthority.Read() != source {
		t.Fatal("real generation change missing or global source changed")
	}
	c := &productionScopedEnhancements
	c.mu.Lock()
	// Helpers may call Fatal while the production worker is excluded.
	// Release the lock before fixture cleanup also acquires it.
	unlock := sync.OnceFunc(c.mu.Unlock)
	defer unlock()
	body, metadata, err := f.exchange(t)
	if err != nil || sha256.Sum256(body) != sha256.Sum256(f.body) || metadata.RouteScopedExecution == nil {
		t.Fatal("changed original automatic branch full body", err)
	}
	rows := native.DrainScopedEnhancementChainRetirements(64)
	if len(rows) == 0 {
		t.Fatal("actual generation transition emitted no sealed retirement")
	}
	for _, row := range rows {
		facts := row.Facts()
		if !row.Current() || row.Lease() == nil || row.OriginalChainCustody() == nil || row.OriginalChainCustody().NativeCurrent() || facts.Guard == nil || facts.Guard.Metadata().ComparisonIdentitySHA256 != comparison.ComparisonIdentitySHA256 {
			t.Fatal("retirement lost original comparison/native generation custody")
		}
	}
	// Native drain is non-destructive. The production controller must consume
	// these same rows, call the real learner retirement lane and durably ACK.
	err = c.flushLocked(t.Context(), f.service)
	remaining := native.DrainScopedEnhancementChainRetirements(64)
	if err != nil || len(remaining) != 0 {
		t.Fatal("production chain retirement/ACK failed", err, len(remaining))
	}
	retiredBeforeBodyClose := f.retiredTransfer(t, originalTrial, comparison.ComparisonIdentitySHA256)
	if retiredBeforeBodyClose.State != "incomparable" || retiredBeforeBodyClose.Withdrawal == nil || retiredBeforeBodyClose.Withdrawal.ReasonCode != "actual_path_changed" || retiredBeforeBodyClose.ComparisonIdentitySHA256 != "" {
		t.Fatal("actual chain retirement lacks durable original withdrawal before body Close")
	}
	select {
	case result := <-held:
		t.Fatal("chain retirement closed or prematurely completed original held body", result.err)
	default:
	}
	f.heldReleaseOnce.Do(func() { close(f.heldRelease) })
	select {
	case result := <-held:
		if result.err != nil || sha256.Sum256(result.body) != sha256.Sum256(f.body) || result.metadata.RouteScopedExecution == nil {
			t.Fatal("original established body was truncated/replayed", result.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("original established body failed after owned release")
	}
	// Body continuity does not authorize learning from an obsolete automatic
	// chain. NativeCurrent explicitly fences the original selected AND baseline
	// generation. ClaimTerminalObservation retains raw Close facts only; it is
	// not a persistence ACK. Keep this raw terminal's original Close deadline.
	err = c.flushLocked(t.Context(), f.service)
	if !errors.Is(err, appservice.ErrRuntimeEnhancementObservationPending) || len(c.pending) != 1 {
		t.Fatal("obsolete chain terminal did not remain denied/pending", err, len(c.pending))
	}
	terminal := c.pending[0]
	facts := terminal.Facts()
	deadline, deadlineKnown := terminal.(interface{ TerminalObservationRetryUntilUnixMS() int64 })
	if facts.Kind != "transport_closed" || facts.Flow == nil || facts.Flow.TerminalSettled() || terminal.Current() || facts.NativeChain == nil || facts.NativeChain.NativeCurrent() || facts.Selection == nil || facts.Selection.ComparisonIdentitySHA256 != comparison.ComparisonIdentitySHA256 || facts.UploadBytes == 0 || facts.DownloadBytes < uint64(len(f.body)) || len(facts.Windows) == 0 || !facts.Windows[len(facts.Windows)-1].Terminal || !deadlineKnown {
		t.Fatal("original completed body terminal gained obsolete chain authority or lost raw custody")
	}
	until := deadline.TerminalObservationRetryUntilUnixMS()
	if until <= time.Now().UnixMilli() || until-time.Now().UnixMilli() > native.ScopedEnhancementClosedTerminalRetention.Milliseconds() {
		t.Fatal("terminal lacks original native closed-observation expiry")
	}
	if err = c.flushLocked(t.Context(), f.service); !errors.Is(err, appservice.ErrRuntimeEnhancementObservationPending) || len(c.pending) != 1 || c.pending[0] != terminal || !reflect.DeepEqual(c.pending[0].Facts(), facts) || facts.Flow.TerminalSettled() {
		t.Fatal("failed terminal report ACKed/rebased/replaced original raw facts", err)
	}
	timer := time.NewTimer(time.Until(time.UnixMilli(until)))
	select {
	case <-timer.C:
	case <-t.Context().Done():
		timer.Stop()
		t.Fatal("owned terminal original-expiry cleanup canceled", t.Context().Err())
	}
	if time.Now().UnixMilli() < until {
		t.Fatal("terminal cleanup returned before original expiry")
	}
	err = c.flushLocked(t.Context(), f.service)
	remainingOutcomes := native.DrainScopedEnhancementTCPOutcomes(64)
	pendingCount := len(c.pending)
	unlock()
	if err != nil || pendingCount != 0 || len(remainingOutcomes) != 0 || facts.Flow.TerminalSettled() || terminal.Current() {
		t.Fatal("original expiry production pruning fabricated ACK or retained old terminal", err, pendingCount, len(remainingOutcomes))
	}
	withdrawn := f.retiredTransfer(t, originalTrial, comparison.ComparisonIdentitySHA256)
	if withdrawn.State != "incomparable" || withdrawn.Withdrawal == nil || withdrawn.Withdrawal.ReasonCode != "actual_path_changed" || withdrawn.ComparisonIdentitySHA256 != "" {
		t.Fatal("durable retirement projection missing", withdrawn.State)
	}
	if !reflect.DeepEqual(withdrawn.Withdrawal, retiredBeforeBodyClose.Withdrawal) || !reflect.DeepEqual(withdrawn.Paths, retiredBeforeBodyClose.Paths) || !reflect.DeepEqual(withdrawn.Trial, retiredBeforeBodyClose.Trial) {
		t.Fatal("obsolete body terminal changed durable withdrawal, samples or original trial")
	}
	if withdrawn.Current != nil && withdrawn.Current.Trial != nil {
		account := withdrawn.Current.Trial
		if account.IdentitySHA256 != originalTrial.IdentitySHA256 || account.UsedConnections == nil || *account.UsedConnections != 3 || account.ActiveConnections == nil || *account.ActiveConnections != 0 || account.RemainingConnections == nil || *account.RemainingConnections != 0 || account.Retired == nil || !*account.Retired {
			t.Fatal("chain retirement renewed credit or original native account")
		}
	}
	if ruleauthority.Read() != source || f.slow.Load() != 3 || f.fast.Load() != 6 {
		t.Fatal("retirement changed source or replayed body", f.slow.Load(), f.fast.Load())
	}
	t.Logf("actual public rule grant -> 3 baseline + 3 trial verified TLS full bodies -> normal Rank -> native fallback generation -> sealed chain retirement -> production Core write + native ACK; established body complete, obsolete-chain terminal denied without ACK until original Close-anchored pruning; body SHA256=%x; host composition only", sha256.Sum256(f.body))
}

// The actual reviewed grant, installed Core learner, native handles, ticket,
// automatic group and TLS endpoints all participate in the same transaction.
func TestNativeCompositionScopedTLSHelloColdGrantAndWarmComparison(t *testing.T) {
	for _, name := range []string{"cold", "warm"} {
		t.Run(name, func(t *testing.T) {
			warm := name == "warm"
			f := newCompositionChainGrantFixture(t, &productionScopedEnhancements, nil, true)
			if warm {
				// The baseline needs three original-path samples. Keep hedging
				// enabled, but delay the alternate ServerHello during this phase
				// so a scheduling pause cannot easily split those samples.
				f.fastHelloDelay.Store(int64(800 * time.Millisecond))
				for i := 0; i < 3; i++ {
					f.download(t)
				}
				f.fastHelloDelay.Store(0)
				if transfer := f.transfer(t); transfer.Trial == nil || transfer.State != "trial_issued" {
					t.Fatal("missing actual finite trial before warm-up", transfer.State)
				}
				f.refresh(t)
				for i := 0; i < 3; i++ {
					f.download(t)
				}
				if transfer := f.transfer(t); transfer.ComparisonIdentitySHA256 == "" || transfer.State != "comparison_ready" {
					t.Fatal("missing actual exact comparison", transfer.State)
				}
				f.refresh(t)
			}
			f.slowHelloDelay.Store(int64(800 * time.Millisecond))
			if warm {
				f.fastHelloDelay.Store(int64(800 * time.Millisecond))
			}
			slow, fast, requests := f.slow.Load(), f.fast.Load(), f.applicationRequests.Load()
			f.controller.mu.Lock()
			defer f.controller.mu.Unlock()
			body, m, err := f.exchange(t)
			if err != nil || sha256.Sum256(body) != sha256.Sum256(f.body) || f.applicationRequests.Load()-requests != 1 {
				t.Fatal("verified TLS response or application request count", err, f.applicationRequests.Load()-requests)
			}
			if m.RouteScopedExecution == nil || m.RoutePlanHedged == warm || f.fast.Load()-fast != 1 {
				t.Fatal("actual grant/rank did not select expected race or warm path", m.RoutePlanHedged, m.RoutePlanWinnerAdapter, f.slow.Load()-slow, f.fast.Load()-fast)
			}
			if warm && f.slow.Load() != slow || !warm && (f.slow.Load()-slow != 1 || m.RoutePlanWinnerAdapter != "alternate") {
				t.Fatal("unauthorized accepts or wrong cold winner", m.RoutePlanWinnerAdapter, f.slow.Load()-slow)
			}
			if err := f.controller.flushLocked(t.Context(), f.service); err != nil {
				t.Fatal("production ingestion of the committed flow", err)
			}
			page, err := f.service.ReadRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{
				ProfileID: f.profile, Target: &f.target, NowUnixMS: time.Now().UnixMilli(),
			})
			if err != nil || len(page.Entries) != 1 {
				t.Fatal("exact TLS cache read", len(page.Entries), err)
			}
			if !warm {
				race := page.Entries[0].LastTLSHelloRace
				if race == nil || race.PrimaryCandidateIdentity == race.SecondaryCandidateIdentity || race.WinnerCandidateIdentity != race.SecondaryCandidateIdentity ||
					race.ClientHelloToServerHelloUS == 0 || race.WinnerAttemptID == "" || race.ObservedAtUnixMS <= 0 {
					t.Fatal("real two-attempt ServerHello did not reach its cache page", race)
				}
				transfer := page.Entries[0].Transfer
				if transfer == nil {
					t.Fatal("the native TLS winner has no returned exit evidence")
				}
				var confirmed int
				for _, adoption := range transfer.Adoptions {
					if adoption.AttemptID == race.WinnerAttemptID && adoption.CandidateIdentity == race.WinnerCandidateIdentity &&
						adoption.Selection.ActualAttemptLane == "tls_hello_race" && len(adoption.AdapterChain) > 0 &&
						adoption.AdapterChain[0] == m.RoutePlanWinnerAdapter {
						confirmed++
					}
				}
				if confirmed != 1 {
					t.Fatalf("expected the one winning attempt to carry its returned exit %q, got %d", m.RoutePlanWinnerAdapter, confirmed)
				}
			}
		})
	}
}

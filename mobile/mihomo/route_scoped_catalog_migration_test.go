package mihomo

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
	"github.com/seanbao/netpilot/internal/runtimecatalog"
	"google.golang.org/protobuf/proto"
)

func scopedMigrationReader() appservice.RuntimeCatalogReader {
	return runtimecatalog.NewReader(runtimecatalog.NativePort{NewEnhancementReviewPort: nativeEnhancementReviewPortForTest, Owner: RouteAuthorityOwnerJSON, Begin: BeginRouteAuthorityCatalogReadJSON,
		Page: ReadRouteAuthorityCatalogPageJSON, Validate: ValidateRouteAuthorityCatalogReadJSON,
		ExecutionSourceValidate: ValidateRuntimeEnhancementExecutionSource, InspectionBegin: BeginRouteNativeInspectionReadJSON,
		ObservationSourceValidate: ValidateRuntimeEnhancementObservationSource,
		TransferCurrentRead:       ReadRuntimeEnhancementTargetTransferCurrent,
		TargetCaptureRead:         ReadRuntimeEnhancementTargetCapture, TargetCaptureValidate: ValidateRuntimeEnhancementTargetCapture, TargetChoicesRead: ReadRuntimeEnhancementTargetChoices,
		InspectionPage: ReadRouteNativeInspectionPageJSON, InspectionValidate: ValidateRouteNativeInspectionReadJSON})
}

func scopedMigrationIngress(t *testing.T) {
	t.Helper()
	old := tunnel.Status()
	tunnel.OnInnerLoading()
	tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
	t.Cleanup(func() {
		tunnel.ClearRouteResolutionSelector()
		if old == tunnel.Running {
			tunnel.OnRunning()
		} else if old == tunnel.Inner {
			tunnel.OnInnerLoading()
		} else {
			tunnel.OnSuspend()
		}
	})
}

// Binary OP133 still installs an inert, exact original-rule catalog. Reading
// that catalog is not consent and cannot create a native flow capability.
func scopedMigrationCatalogResponse(t *testing.T, f enhancementGrantNativeFixture) *contractv1.ResponseEnvelope {
	t.Helper()
	c := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	now := time.Now()
	e := controlv1.NewExecutor(f.service)
	e.RuntimeCatalogReader = scopedMigrationReader()
	p, fp, id, deadline := contractv1.ProtocolVersion, contractv1.SchemaFingerprint, "actual-scoped-catalog", now.Add(time.Minute).UnixMilli()
	request := &contractv1.RequestEnvelope{ProtocolVersion: &p, SchemaFingerprint: &fp, RequestId: &id, DeadlineUnixMs: &deadline,
		Request: &contractv1.RequestEnvelope_Execute{Execute: &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_BuildRoutePlanSnapshot{BuildRoutePlanSnapshot: &contractv1.BuildRoutePlanSnapshotRequest{
			ArtifactSha256: f.catalog.Catalog.Source.ArtifactSHA256, Context: &contractv1.RuntimePathPlanningContext{ProfileId: f.profile.ID,
				ExpectedStateVersion: &contractv1.StateVersion{Lineage: c.StateVersion.Lineage, Generation: c.StateVersion.Generation},
				NetworkContext:       &contractv1.RuntimeNetworkContextSnapshot{AndroidNetworkGeneration: 7, Revision: 3, Transport: contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_WIFI, Ipv4Available: true, DnsEpoch: 2, RouteEpoch: 1}}}}}}}
	input, err := proto.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	var response contractv1.ResponseEnvelope
	if err = proto.Unmarshal(e.Execute(context.Background(), input), &response); err != nil {
		t.Fatal("binary OP133 response", err)
	}
	return &response
}

func scopedMigrationBuildCatalog(t *testing.T, f enhancementGrantNativeFixture) routing.RoutePlanSnapshot {
	t.Helper()
	response := scopedMigrationCatalogResponse(t, f)
	if response.GetError() != nil {
		t.Fatal("binary OP133", response.GetError())
	}
	payload := response.GetExecute().GetBuildRoutePlanSnapshot().GetCanonicalSnapshotJson()
	snapshot, err := routing.ParseCanonicalRoutePlanSnapshot(payload)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = InstallRoutePlanSnapshotForOwnerJSON(string(payload), f.catalog.Catalog.Source.OwnerEpoch); err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func scopedMigrationReadmit(t *testing.T, f *enhancementGrantNativeFixture) {
	t.Helper()
	c := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	a, err := f.service.AdmitRuntimeRouteCatalog(context.Background(), appservice.RuntimeCatalogAdmissionRequest{ProfileID: f.profile.ID,
		ExpectedStateVersion: c.StateVersion, ExpectedConfigurationRevision: c.ConfigurationRevision,
		ExpectedOwnerEpoch: f.catalog.Catalog.Source.OwnerEpoch, ExpectedArtifactSHA256: f.catalog.Catalog.Source.ArtifactSHA256,
		NowUnixMS: time.Now().UnixMilli()}, scopedMigrationReader())
	if err != nil {
		t.Fatal(err)
	}
	f.catalog = a
}

func scopedMigrationInstall(t *testing.T, f enhancementGrantNativeFixture, planning ScopedEnhancementPlanningContext, ruleOrdinal *uint32, nonce uint64) (*ScopedEnhancementExecutionCollection, *appservice.RuntimeEnhancementTargetLearner) {
	t.Helper()
	c := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	allow, deny := true, false
	permissions := appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &allow, OtherGroupNames: []string{}, DirectToProxy: &deny, ProxyToDirect: &deny, ActiveProbe: &deny, Hedge: &deny}
	var review appservice.EnhancementGrantReview
	var err error
	if ruleOrdinal == nil {
		review, err = f.service.PreviewEnhancementGroupGrant(context.Background(), appservice.EnhancementGroupGrantReviewRequest{ProfileID: f.profile.ID,
			ExpectedStateVersion: c.StateVersion, ExpectedConfigurationRevision: c.ConfigurationRevision, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, GroupName: "Review", Permissions: permissions})
	} else {
		review, err = f.service.PreviewEnhancementRuleGrant(context.Background(), appservice.EnhancementRuleGrantReviewRequest{ProfileID: f.profile.ID,
			ExpectedStateVersion: c.StateVersion, ExpectedConfigurationRevision: c.ConfigurationRevision, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, BindingOrdinal: *ruleOrdinal, Permissions: permissions})
	}
	if err != nil {
		t.Fatal("normal public scoped review", err)
	}
	_ = scopedEnhancementIssue(t, f, review, nonce)
	return scopedMigrationRefresh(t, f, planning, nil)
}

func scopedMigrationRefresh(t *testing.T, f enhancementGrantNativeFixture, planning ScopedEnhancementPlanningContext, prior *ScopedEnhancementExecutionCollection) (*ScopedEnhancementExecutionCollection, *appservice.RuntimeEnhancementTargetLearner) {
	t.Helper()
	core := scopedCollectionCore(t, f, planning)
	learner, err := f.service.PrepareRuntimeEnhancementTargetLearning(context.Background(), core)
	if err != nil {
		t.Fatal(err)
	}
	native, err := PrepareScopedEnhancementExecutionCollection(context.Background(), core, ScopedEnhancementLearnerHealth(learner))
	if err != nil {
		t.Fatal(err)
	}
	if err = InstallScopedEnhancementExecutionCollection(context.Background(), native, prior); err != nil {
		t.Fatal(err)
	}
	return native, learner
}

// Failure-only facts from the original exchange/drain. Do not enable capture,
// validate Current, claim another event, or drain again to reconstruct history.
func reportScopedMigrationFailure(t *testing.T, host string, port uint16, count int, body []byte, m *C.Metadata, err error, rows []appservice.RuntimeEnhancementTargetOutcomeWitness, rowsObtained bool) {
	t.Helper()
	t.Logf("failure-only observation at_unix_ns=%d target=%s:%d err=%v body_bytes=%d rows_obtained=%t rows=%d want=%d diagnostic_observer_enabled_now=%t historical_NativeClose_MobileFlow_Terminal_stages=unavailable_without_prior_capture",
		time.Now().UnixNano(), host, port, err, len(body), rowsObtained, len(rows), count, tunnel.RouteScopedObservationDiagnosticsEnabled())
	if m != nil {
		t.Logf("failure-only metadata scoped=%t original=%q rule_fingerprint=%q", m.RouteScopedExecution != nil, m.RouteOriginalAdapter, m.RouteRuleFingerprint)
	}
	if !rowsObtained {
		return // The original body-failure path never reached Drain; do not invent missing events.
	}
	kinds := make(map[string]int)
	for i, row := range rows {
		if row == nil {
			t.Logf("failure-only row=%d nil witness", i)
			continue
		}
		facts := row.Facts()
		kinds[facts.Kind]++
		t.Logf("failure-only row=%d kind=%q attempt=%q candidate=%q target=%+v rule=%q original=%q started_unix_ns=%d observed_unix_ns=%d upload=%d download=%d chain=%q has_core_flow=%t",
			i, facts.Kind, facts.AttemptID, facts.CandidateIdentity, facts.Query.Target.Identity, facts.Query.RuleFingerprint, facts.Query.OriginalAdapter,
			facts.StartedUnixNS, facts.ObservedUnixNS, facts.UploadBytes, facts.DownloadBytes, facts.AdapterChain, facts.Flow != nil)
		if actual, ok := row.(*ScopedEnhancementTCPOutcome); ok && actual != nil && actual.native != nil {
			if flow := actual.native.EstablishedFlow(); flow != nil {
				terminal := flow.TerminalOutcome() // Existing immutable raw pointer; no claim or source check.
				t.Logf("failure-only row=%d native_closed_unix_ms=%d native_terminal_present=%t", i, flow.ClosedAtUnixMS(), terminal != nil)
				if terminal != nil {
					f := terminal.Facts()
					t.Logf("failure-only row=%d native_terminal kind=%q attempt=%q observed_unix_ns=%d upload=%d download=%d", i, f.Kind, f.AttemptID, f.ObservedUnixNS, f.UploadBytes, f.DownloadBytes)
				}
			}
		}
	}
	expected := []string{"adapter_return", "transport_closed"}
	if count == 3 {
		expected = append([]string{"adapter_error"}, expected...)
	}
	missing := make([]string, 0)
	for _, kind := range expected {
		if kinds[kind] == 0 {
			missing = append(missing, kind)
		}
	}
	t.Logf("failure-only observed_kind_counts=%v missing_fixture_kinds=%q (diagnostic only; original count oracle unchanged)", kinds, missing)
}

func scopedMigrationBody(t *testing.T, socks *scopedSOCKSFixture, host string, port uint16, count int) ([]appservice.RuntimeEnhancementTargetOutcomeWitness, *C.Metadata) {
	t.Helper()
	body, m, err := scopedTCPExchangePort(t, host, port)
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || m.RouteScopedExecution == nil {
		reportScopedMigrationFailure(t, host, port, count, body, m, err, nil, false)
		t.Fatal("actual scoped full body", host, port, err)
	}
	rows := DrainScopedEnhancementTCPOutcomes(64)
	if len(rows) != count {
		reportScopedMigrationFailure(t, host, port, count, body, m, nil, rows, true)
		t.Fatalf("actual %s:%d attempt custody count=%d want=%d", host, port, len(rows), count)
	}
	for _, w := range rows {
		facts := w.Facts()
		if !w.Current() || w.Lease() == nil || facts.Query.Target.Identity.Port != port || facts.Query.Target.Identity.Protocol != routing.TargetTCP || facts.Query.RuleFingerprint != m.RouteRuleFingerprint || facts.Query.OriginalAdapter != "Review" {
			t.Fatal("actual target/rule custody lost", facts)
		}
		if facts.Kind == "transport_closed" && (facts.UploadBytes == 0 || facts.DownloadBytes < uint64(len(body))) {
			t.Fatal("full body was not accompanied by genuine two-way byte custody")
		}
	}
	return rows, m
}

func testScopedCatalogRealPipeline(t *testing.T) {
	drainScopedTCPQueueForTest()
	socks := newScopedSOCKSFixture(t)
	socks.mu.Lock()
	socks.allowedTCP = map[string]bool{"a.example:80": true, "c.example:80": true}
	socks.mu.Unlock()
	yaml := strings.Replace(scopedSOCKSYAML(t, socks), "  - DOMAIN,direct.example,DIRECT\n  - DOMAIN,blocked.example,REJECT\n  - MATCH,Review", "  - DOMAIN,a.example,Review\n  - DOMAIN,b.example,DIRECT\n  - DOMAIN,c.example,Review\n  - MATCH,REJECT", 1)
	f := newEnhancementGrantNativeFixtureWithYAML(t, yaml)
	snapshot := scopedMigrationBuildCatalog(t, f)
	if !snapshot.DefaultEntryAbsent || snapshot.CatalogExecution == nil || len(snapshot.CatalogExecution.Templates) != 2 || len(snapshot.CatalogExecution.TargetPlans) != 0 {
		t.Fatal("exact sparse original rule catalog lost", snapshot.CatalogExecution)
	}
	scopedMigrationReadmit(t, &f)
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	if body, m, err := scopedTCPExchange(t, "a.example"); err == nil || len(body) != 0 || m.RouteScopedExecution != nil || socks.tcpConnects.Load() != 0 {
		t.Fatal("OP133 alone created socket authority", err)
	}
	ordinal := uint32(0)
	native, learner := scopedMigrationInstall(t, f, planning, &ordinal, 47001)
	source := ruleauthority.Read()
	rows, m := scopedMigrationBody(t, socks, "a.example", 80, 3)
	if m.RouteRuleFingerprint != f.catalog.Catalog.Rules[0].RuleFingerprint || m.RouteOriginalAdapter != "Review" {
		t.Fatal("actual first-match concrete binding rewritten", m)
	}
	if got, err := learner.Ingest(context.Background(), rows); err != nil || got.Accepted != 3 {
		t.Fatal("actual native Core ingestion", got, err)
	}
	scopedMigrationBody(t, socks, "a.example", 80, 2)
	var replaced []scopedMigrationPriorCohort
	// Each negative control and each hot body owns a separate genuine Native
	// occurrence. Calling the full selector twice inside one occurrence would
	// charge the changed diagnostic request against the original hot request's
	// sole25ms validation budget, which production never does.
	for name, change := range map[string]func(*tunnel.RouteResolution){
		"foreign_index":    func(r *tunnel.RouteResolution) { r.RuleIndex = 100 },
		"foreign_original": func(r *tunnel.RouteResolution) { r.OriginalAdapter = "DIRECT" },
		"selected_reject":  func(r *tunnel.RouteResolution) { r.MatchedAdapterDisposition = "reject" },
		"local_service":    func(r *tunnel.RouteResolution) { r.DestinationIP = "192.168.1.1" },
		"fake_original_local_current": func(r *tunnel.RouteResolution) {
			r.DestinationIsFakeIP = true
			r.OriginalDestinationIP = "198.18.0.2"
			r.DestinationIP = "192.168.1.1"
		},
		"mapped_local_name":         func(r *tunnel.RouteResolution) { r.Host = "printer.local" },
		"unmapped_private_original": func(r *tunnel.RouteResolution) { r.OriginalDestinationIP = "10.0.0.1" },
		"foreign_source":            func(r *tunnel.RouteResolution) { r.AuthoritySource.NativeEpoch++ },
	} {
		t.Run(name, func(t *testing.T) {
			// Each boundary owns a fresh real child window. The complete matrix
			// may outlive thirty seconds; it must not renew the prior actors or
			// confuse their natural expiry with a changed imported source.
			var prior scopedMigrationPriorCohort
			native, _, prior = scopedMigrationSuccessor(t, f, socks, planning, native)
			replaced = append(replaced, prior)
			// Keep only detached facts from these two original selector/apply
			// returns. Failure reporting does not recheck Current or replay them.
			var observed [2]atomic.Pointer[tunnel.RouteSelectionDiagnosticResult]
			var observedCount atomic.Uint32
			restore := tunnel.SetRouteSelectionDiagnosticObserver(func(row tunnel.RouteSelectionDiagnosticResult) {
				if row.EventKind == "selection_return" {
					if index := observedCount.Add(1) - 1; index < uint32(len(observed)) {
						observed[index].Store(&row)
					}
				}
			})
			t.Cleanup(func() {
				restore()
				if t.Failed() {
					for index := range observed {
						t.Logf("failure-only original Native selector/apply[%d]=%+v", index, observed[index].Load())
					}
				}
			})
			tunnel.SetRouteResolutionSelector(func(r tunnel.RouteResolution) tunnel.RouteResolutionSelection {
				changed := r
				change(&changed)
				selected := selectInstalledRoutePlan(changed)
				if selected.ScopedExecution != nil || selected.Adapter != "" {
					t.Error("changed occurrence acquired a native capability")
				}
				if ctx := r.ScopedValidationContext(); ctx == nil || ctx.Err() != nil {
					t.Error("negative control did not finish inside its original Native validation occurrence")
				}
				return selected
			})
			before := socks.tcpConnects.Load()
			if body, m, err := scopedTCPExchange(t, "a.example"); err == nil || len(body) != 0 || m.RouteScopedExecution != nil || socks.tcpConnects.Load() != before || len(DrainScopedEnhancementTCPOutcomes(64)) != 0 {
				t.Fatal("changed occurrence reached an authorized socket/body", err, len(body), m.RouteScopedExecution != nil, before, socks.tcpConnects.Load())
			}
			tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
			scopedMigrationBody(t, socks, "a.example", 80, 2)
		})
	}
	tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
	expectedSockets := socks.tcpConnects.Load()
	if expectedSockets != 10 {
		t.Fatal("boundary controls did not each preserve the genuine hot occurrence", expectedSockets)
	}
	if body, m, err := scopedTCPExchange(t, "c.example"); err == nil || len(body) != 0 || m.RouteScopedExecution != nil || socks.tcpConnects.Load() != expectedSockets {
		t.Fatal("one concrete rule borrowed authority from another actual rule", err)
	}
	// A real compiled DIRECT rule still serves a local ordinary connection.
	// This is NOT a scoped DIRECT candidate or a public destination proof.
	_, directPortText, err := net.SplitHostPort(socks.origin.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	directPort, err := strconv.ParseUint(directPortText, 10, 16)
	if err != nil {
		t.Fatal(err)
	}
	directBody, directMetadata, err := scopedTCPExchangeDestination(t, "b.example", uint16(directPort), netip.MustParseAddr("127.0.0.1"))
	if err != nil || sha256.Sum256(directBody) != sha256.Sum256(socks.body) || directMetadata.RouteScopedExecution != nil || socks.tcpConnects.Load() != expectedSockets || len(DrainScopedEnhancementTCPOutcomes(64)) != 0 {
		t.Fatal("ordinary original DIRECT rule changed under another rule's grant", err)
	}
	if body, m, err := scopedTCPExchange(t, "unmatched.example"); err == nil || len(body) != 0 || m.RouteScopedExecution != nil || socks.tcpConnects.Load() != expectedSockets {
		t.Fatal("MATCH REJECT borrowed a rule grant", err)
	}
	if f.outer.Now() != "Inner" || f.inner.Now() != "local-proxy" || ruleauthority.Read() != source {
		t.Fatal("hot optimization edited imported manual/native source")
	}
	if !native.Current() {
		t.Fatal("latest independently prepared boundary cohort is not current")
	}
	for _, prior := range replaced {
		prior.assertRetired(t)
	}
	operations.Lock()
	capture := currentRouteAuthorityRead.header.CaptureID
	operations.Unlock()
	revision := enhancementGrantNativeConfig(t, f.service, f.profile.ID).ConfigurationRevision
	binding, err := ReadRuntimePersistentRepairBinding(capture, f.profile.ID, revision)
	if err != nil || len(binding) != 71 {
		t.Fatal("real persistent inspection source", binding, err)
	}
	if again, err := ReadRuntimePersistentRepairBinding(capture, f.profile.ID, revision); err != nil || again != binding {
		t.Fatal("read-only persistent binding changed", err)
	}
	raw, err := ReadRuntimePersistentRepairInspectionJSON(capture, f.profile.ID, revision)
	var input rulerepair.SnapshotInput
	if err != nil || json.Unmarshal([]byte(raw), &input) != nil {
		t.Fatal("real native inspection unavailable", err)
	}
	frozen, err := rulerepair.FreezeSnapshot(input)
	if err != nil || rulerepair.PersistentRepairSourceBinding(frozen) != binding {
		t.Fatal("persistent inspection changed original rule source", err)
	}
	tunnel.UpdateRules(tunnel.Rules(), nil, tunnel.RuleProviders())
	if native.Current() {
		t.Fatal("equal-content native source replacement kept old execution")
	}
	if _, err := ReadRuntimePersistentRepairBinding(capture, f.profile.ID, revision); err == nil {
		t.Fatal("old rule publication kept persistent inspection")
	}
	if _, err := ReadRuntimePersistentRepairInspectionJSON(capture, f.profile.ID, revision); err == nil {
		t.Fatal("stale capture returned native definitions")
	}
	if status, err := RoutePlanSnapshotStatusJSON(); err != nil || status != `{"installed":false}` {
		t.Fatal("stale legacy catalog advertised execution", status, err)
	}
	if body, m, err := scopedTCPExchange(t, "a.example"); err == nil || len(body) != 0 || m.RouteScopedExecution != nil || socks.tcpConnects.Load() != expectedSockets {
		t.Fatal("stale source reached alternate socket", err)
	}
	// The first call must consume the observed stale private source without
	// silently beginning a label-equal capture in the same operation. A later
	// explicit request reads current Core state and may admit the new source;
	// neither operation can restore this rule's retired consent/flow custody.
	rejected := scopedMigrationCatalogResponse(t, f)
	failure := rejected.GetError()
	fields := failure.GetFieldViolations()
	if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE || !failure.GetRetryable() ||
		failure.GetOrigin() != contractv1.ErrorOrigin_ERROR_ORIGIN_CORE || len(fields) != 1 ||
		fields[0].GetField() != "build_route_plan_snapshot.catalog_reference" || rejected.GetExecute() != nil {
		t.Fatal("changed structural source was silently readmitted or not rejected", rejected)
	}
	operations.Lock()
	sameCapture := currentRouteAuthorityRead != nil && currentRouteAuthorityRead.header.CaptureID == capture
	operations.Unlock()
	if !sameCapture || native.Current() {
		t.Fatal("rejected OP133 began a new capture or revived old execution")
	}
	next := scopedMigrationBuildCatalog(t, f)
	if next.CatalogExecution.CatalogIdentitySHA256 == snapshot.CatalogExecution.CatalogIdentitySHA256 {
		t.Fatal("fresh OP133 reused stale native catalog identity")
	}
	if !next.DefaultEntryAbsent || len(next.CatalogExecution.TargetPlans) != 0 || native.Current() {
		t.Fatal("fresh original-rule catalog revived a scoped grant or executable default")
	}
	if body, m, err := scopedTCPExchange(t, "a.example"); err == nil || len(body) != 0 || m.RouteScopedExecution != nil || socks.tcpConnects.Load() != expectedSockets {
		t.Fatal("fresh source catalog borrowed the old rule grant", err)
	}
}

func testScopedCatalogActualDialMemberGuard(t *testing.T) {
	for _, late := range []bool{false, true} {
		t.Run(map[bool]string{false: "selection_to_leaf_guard", true: "returned_connection_settlement_guard"}[late], func(t *testing.T) {
			drainScopedTCPQueueForTest()
			f, socks, planning := scopedSocketFixture(t)
			native, learner := scopedMigrationInstall(t, f, planning, nil, 47002)
			scopedTransferTraceOriginalSelection(t)
			rows, _ := scopedMigrationBody(t, socks, "scope.example", 80, 3)
			if result, err := learner.Ingest(context.Background(), rows); err != nil || result.Accepted != 3 {
				t.Fatal(result, err)
			}
			if late {
				socks.mu.Lock()
				socks.beforeTCPReply = func() { f.inner.ForceSet("DIRECT"); f.inner.ForceSet("local-proxy") }
				socks.mu.Unlock()
			} else {
				tunnel.SetRouteResolutionSelector(func(r tunnel.RouteResolution) tunnel.RouteResolutionSelection {
					selected := selectInstalledRoutePlan(r)
					if selected.ScopedExecution == nil {
						t.Error("actual hot original occurrence was not admitted before guard control")
					}
					f.inner.ForceSet("DIRECT")
					f.inner.ForceSet("local-proxy")
					return selected
				})
			}
			if body, _, err := scopedTCPExchange(t, "scope.example"); err == nil || len(body) != 0 {
				t.Fatal("changed actual manual member delivered/replayed business", err)
			}
			wantSockets := int64(1)
			if late {
				wantSockets = 2
			}
			if socks.tcpConnects.Load() != wantSockets || socks.httpRequests.Load() != 1 || native.Current() || f.inner.Now() != "local-proxy" || f.outer.Now() != "Inner" {
				t.Fatal("leaf boundary or permanent manual ABA guard failed", socks.tcpConnects.Load())
			}
			if stale := DrainScopedEnhancementTCPOutcomes(64); len(stale) != 0 {
				t.Fatal("changed source generated target negative/positive custody", len(stale))
			}
			tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
			if body, m, err := scopedTCPExchange(t, "scope.example"); err == nil || len(body) != 0 || m.RouteScopedExecution != nil || socks.tcpConnects.Load() != wantSockets {
				t.Fatal("A-B-A revived old actual branch", err)
			}
			if err := InstallScopedEnhancementExecutionCollection(context.Background(), native, native); err == nil {
				t.Fatal("old current-source publication resurrected stale branch")
			}
		})
	}
}

func waitForScopedEvidenceDeadline(ctx context.Context, deadline time.Time, wallNow func() time.Time) error {
	// A monotonic timer can fire before the wall deadline after a clock step.
	// Core compares the evidence expiry with wall time.
	for remaining := deadline.Sub(wallNow()); remaining > 0; remaining = deadline.Sub(wallNow()) {
		timer := time.NewTimer(remaining)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return ctx.Err()
}

func TestScopedEvidenceExpiryWaitRechecksWallClockAfterRollback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started := time.Now()
		wallNow := func() time.Time {
			now := time.Now()
			if now.Sub(started) >= 5*time.Second {
				now = now.Add(-3 * time.Second)
			}
			return now.Round(0)
		}
		deadline := wallNow().Add(10 * time.Second)
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		if err := waitForScopedEvidenceDeadline(ctx, deadline, wallNow); err != nil {
			t.Fatal(err)
		}
		if elapsed := time.Since(started); elapsed != 13*time.Second || wallNow().Before(deadline) {
			t.Fatalf("elapsed %s, wall clock %s, evidence deadline %s", elapsed, wallNow(), deadline)
		}
	})
}

func testScopedCatalogNaturalTargetExpiry(t *testing.T) {
	if runScopedFixtureInChild(t, nil) {
		return
	}
	drainScopedTCPQueueForTest()
	f, socks, planning := scopedSocketFixture(t)
	old, learner := scopedMigrationInstall(t, f, planning, nil, 47003)
	oldBinding := old.private.core.Binding()
	source := ruleauthority.Read()
	operations.Lock()
	originalDNS, originalDNSPublication := dnsCapture, dnsSystemDNSPublicationToken
	dnsSource := originalDNS.source
	operations.Unlock()
	scopedTransferTraceOriginalSelection(t)
	rows, m := scopedMigrationBody(t, socks, "scope.example", 80, 3)
	if result, err := learner.Ingest(context.Background(), rows); err != nil || result.Accepted != 3 {
		t.Fatal(result, err)
	}
	query := rows[0].Facts().Query
	health, ok := learner.Read(rows[0].Lease(), query, time.Now().UnixMilli())
	if !ok || len(health.Health) == 0 || health.ValidUntilUnixMS <= old.ValidUntilUnixMS() {
		t.Fatal("completed health still inherits its short allocation capture", health, ok)
	}
	readCache := func() appservice.RuntimeEnhancementTargetCacheEntry {
		t.Helper()
		read, err := f.service.ReadRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{
			ProfileID: f.profile.ID, Target: &query.Target.Identity, NowUnixMS: time.Now().UnixMilli()})
		if err != nil || len(read.Entries) != 1 {
			t.Fatal("original completed cache missing", err, len(read.Entries))
		}
		return read.Entries[0]
	}
	completed := func(entry appservice.RuntimeEnhancementTargetCacheEntry) []routing.TargetEvidenceRecord {
		var result []routing.TargetEvidenceRecord
		for _, record := range entry.Evidence.Records {
			if record.Key.Level == routing.TargetEvidenceBidirectional && record.Summary.SuccessCount > 0 {
				result = append(result, record)
			}
		}
		return result
	}
	original := readCache()
	originalCompleted := completed(original)
	if len(originalCompleted) != 1 || originalCompleted[0].Summary.State != routing.TargetEvidenceAvailable || len(originalCompleted[0].Events) != 1 {
		t.Fatal("expected the winning flow's single bidirectional success", originalCompleted)
	}
	// This fixture uses the real default health/flow policy. EOF may be capped
	// by its original transport-open window; it cannot gain observed+TTL anew.
	ttl := original.Evidence.Limits.TTLMS
	if ttl != routing.DefaultTargetEvidenceLimits().TTLMS {
		t.Fatal("unexpected original fixture policy", ttl)
	}
	var openedAt int64
	for _, row := range rows {
		if actual, ok := row.(*ScopedEnhancementTCPOutcome); ok && actual.native != nil {
			if flow := actual.native.EstablishedFlow(); flow != nil {
				openedAt = flow.Facts().ObservedAtUnixMS
			}
		}
	}
	if openedAt <= 0 {
		t.Fatal("original native transport-open custody missing")
	}
	event := originalCompleted[0].Events[0]
	failed := rows[0].Facts()
	if failed.Kind != "adapter_error" || failed.ErrorKind != "connection_refused" {
		t.Fatal("missing the original candidate's refusal", failed.Kind, failed.ErrorKind)
	}
	winnerUntil := min(openedAt, event.ObservedAtUnixMS) + ttl
	failureUntil := failed.ObservedAtUnixMS + ttl
	if dnsUntil := query.Target.DNSValidUntilUnixMS; dnsUntil != 0 {
		winnerUntil, failureUntil = min(winnerUntil, dnsUntil), min(failureUntil, dnsUntil)
	}
	if event.Source != routing.TargetEvidencePassive || event.Outcome != routing.TargetEvidenceSuccess ||
		event.ValidUntilUnixMS != winnerUntil || originalCompleted[0].Summary.ValidUntilUnixMS != winnerUntil {
		t.Fatal("completed fact did not retain its original policy/flow/DNS deadline", originalCompleted[0], winnerUntil)
	}
	// Rank must refresh when either fact expires. The other fact keeps its own deadline.
	if len(health.Health) != 2 || health.ValidUntilUnixMS != min(failureUntil, winnerUntil) {
		t.Fatal("mixed health did not expire at its first evidence transition", health, failureUntil, winnerUntil)
	}
	deadline := max(failureUntil, winnerUntil)
	if query.Target.DNSValidUntilUnixMS != 0 && query.Target.DNSValidUntilUnixMS <= deadline+10_000 {
		t.Fatal("DNS would expire with the target fact, masking independent target expiry", query.Target)
	}
	warm, _ := scopedMigrationBody(t, socks, "scope.example", 80, 2)
	if warm[0].Facts().Kind == "adapter_error" || warm[0].Facts().CandidateIdentity == rows[0].Facts().CandidateIdentity {
		t.Fatal("warm body did not suppress the original failed candidate")
	}
	connections, requests := socks.tcpConnects.Load(), socks.httpRequests.Load()
	if requests != 2 {
		t.Fatal("cold/warm complete business count changed", requests)
	}
	grants, err := f.service.ReadEnhancementGrants(t.Context(), f.profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	checkAuthority := func() {
		t.Helper()
		current, err := f.service.ReadEnhancementGrants(t.Context(), f.profile.ID)
		if err != nil || !reflect.DeepEqual(current, grants) || ruleauthority.Read() != source || !ruleauthority.Current(source) ||
			old.private.core.Binding().Publication != oldBinding.Publication || f.outer.Now() != "Inner" || f.inner.Now() != "local-proxy" {
			t.Fatal("target expiry/read/refresh changed original permission/publication/rule source", err)
		}
		operations.Lock()
		dnsCurrent := dnsCapture == originalDNS && !originalDNS.revoked.Load() && originalDNS.source == dnsSource && dnsSystemDNSPublicationToken == originalDNSPublication
		operations.Unlock()
		if !dnsCurrent || query.Target.DNSValidUntilUnixMS != 0 && time.Now().UnixMilli() >= query.Target.DNSValidUntilUnixMS {
			t.Fatal("target expiry was confused with an actual DNS source/validity change")
		}
	}
	checkOriginal := func() {
		t.Helper()
		current := readCache()
		if current.ID != original.ID || !reflect.DeepEqual(current.Source, original.Source) ||
			!reflect.DeepEqual(completed(current), originalCompleted) || current.ValidUntilUnixMS != original.ValidUntilUnixMS {
			t.Fatal("read/recapture renewed original completed times, counters, source or fixed deadline")
		}
		if socks.tcpConnects.Load() != connections || socks.httpRequests.Load() != requests {
			t.Fatal("read/recapture performed new business")
		}
		checkAuthority()
	}
	checkOriginal()
	waitUntil := func(at int64) {
		t.Helper()
		wallDeadline := time.UnixMilli(at)
		wait := time.Until(wallDeadline)
		limit := time.Duration(ttl)*time.Millisecond + time.Second
		if wait <= 0 || wait > limit {
			t.Fatal("original natural fact wait is not bounded", wait)
		}
		t.Logf("natural original fact wait=%s wall_deadline=%d old_capture_until=%d", wait, at, old.ValidUntilUnixMS())
		ctx, cancel := context.WithTimeout(t.Context(), limit)
		defer cancel()
		if err := waitForScopedEvidenceDeadline(ctx, wallDeadline, time.Now); err != nil {
			t.Fatalf("waiting for evidence wall deadline %d at %d: %v", at, time.Now().UnixMilli(), err)
		}
	}
	// Keep the full original ~300s policy lifetime. Only near its actual end
	// acquire a fresh real 30s cohort, so target expiry cannot be lease expiry.
	waitUntil(health.ValidUntilUnixMS - 10_000)
	if old.Current() || rows[0].Lease().Current() || !reflect.DeepEqual(old.private.core.Binding(), oldBinding) {
		t.Fatal("waiting renewed the expired original allocation lease")
	}
	checkOriginal()
	operations.Lock()
	catalogCapture := currentRouteAuthorityRead.header.CaptureID
	operations.Unlock()
	// This is the real native API's fresh capture, not edited issuance labels.
	// Core's committed-anchor lane observes and refreshes the replaced slot.
	if _, err := BeginRouteNativeInspectionReadJSON(catalogCapture); err != nil {
		t.Fatal("real fresh native read slot", err)
	}
	next, nextLearner := scopedMigrationRefresh(t, f, planning, old)
	session := installedScopedEnhancements.Load().sessions[0]
	nextBinding := next.private.core.Binding()
	if old.Current() || !next.Current() || time.Now().UnixMilli() >= deadline || next.ValidUntilUnixMS() <= deadline+10_000 ||
		nextBinding.CaptureID == oldBinding.CaptureID || nextBinding.Publication != oldBinding.Publication ||
		nextBinding.CollectionRevision != oldBinding.CollectionRevision || nextBinding.CatalogIdentitySHA256 != oldBinding.CatalogIdentitySHA256 {
		t.Fatal("fresh scope did not own an independent later deadline")
	}
	for _, w := range rows {
		if w.Facts().Flow == nil && w.Current() || w.Lease().Current() {
			t.Fatal("old dial/allocation witness revived on reissue")
		}
	}
	if fresh, ok := nextLearner.Read(session.lease, query, time.Now().UnixMilli()); !ok || fresh.ValidUntilUnixMS != health.ValidUntilUnixMS ||
		fresh.ObservedAtUnixMS != health.ObservedAtUnixMS || !reflect.DeepEqual(fresh.Health, health.Health) {
		t.Fatal("same-source renewal changed original sample expiry", fresh, ok)
	}
	checkOriginal()
	waitUntil(deadline + 20)
	if !next.Current() {
		t.Fatal("target sample expiry revoked the independently valid original-rule scope")
	}
	checkAuthority()
	checkedAt := time.Now().UnixMilli()
	if got, ok := nextLearner.Read(session.lease, query, checkedAt); ok {
		t.Fatalf("target health still usable at %d after original deadline %d with projected deadline %d", checkedAt, deadline, got.ValidUntilUnixMS)
	}
	if _, ok := nextLearner.Read(session.lease, query, health.ObservedAtUnixMS); ok {
		t.Fatal("caller old clock revived expired actual sample")
	}
	cold, after := scopedMigrationBody(t, socks, "scope.example", 80, 3)
	if cold[0].Facts().Kind != "adapter_error" || after.RouteOriginalAdapter != "Review" || after.RouteRuleFingerprint != m.RouteRuleFingerprint || f.outer.Now() != "Inner" || f.inner.Now() != "local-proxy" {
		t.Fatal("natural target expiry changed original rule binding or skipped cold original")
	}
	if socks.tcpConnects.Load() != connections+1 || socks.httpRequests.Load() != requests+1 {
		t.Fatal("cold/warm/expired-cold business was dropped or replayed")
	}
	if replay, err := nextLearner.Ingest(context.Background(), rows); err != nil || replay.Accepted != 0 || replay.Ignored != 3 {
		t.Fatal("expired receipt publication replayed", replay, err)
	}
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), old, next); err == nil {
		t.Fatal("expired prior collection was reinstallable")
	}
}

// TCP cache identity uses a normal GROUP grant. The UDP non-interference
// control independently reviews an actual exact TCP TARGET, not a mislabeled
// group grant that also intentionally authorizes UDP under the F14 contract.
func testScopedActualTargetIdentity(t *testing.T) {
	t.Run("genuine_tcp_target_cache_identity", func(t *testing.T) {
		drainScopedTCPQueueForTest()
		f, socks, planning := scopedSocketFixture(t)
		socks.mu.Lock()
		socks.allowedTCP = map[string]bool{"alpha.example:443": true, "beta.example:443": true, "alpha.example:8443": true, "beta.example:9443": true, "ALPHA.EXAMPLE.:443": true,
			"198.51.100.10:443": true, "198.51.100.10:8443": true, "198.51.100.10:9443": true}
		socks.mu.Unlock()
		_, learner := scopedMigrationInstall(t, f, planning, nil, 47004)
		scopedTransferTraceOriginalSelection(t)
		first, _ := scopedMigrationBody(t, socks, "alpha.example", 443, 3)
		if got, err := learner.Ingest(context.Background(), first); err != nil || got.Accepted != 3 {
			t.Fatal(got, err)
		}
		for _, tc := range []struct {
			host  string
			port  uint16
			count int
		}{{"alpha.example", 443, 2}, {"beta.example", 443, 3}, {"alpha.example", 8443, 3}, {"ALPHA.EXAMPLE.", 443, 2}, {"beta.example", 9443, 3}} {
			t.Run(fmt.Sprintf("%s:%d/tcp", tc.host, tc.port), func(t *testing.T) {
				rows, _ := scopedMigrationBody(t, socks, tc.host, tc.port, tc.count)
				for _, w := range rows {
					if w.Facts().Query.Target.Identity.Value != strings.ToLower(strings.TrimSuffix(tc.host, ".")) {
						t.Fatal("actual canonical target identity lost host provenance", w.Facts().Query.Target)
					}
				}
				if tc.count == 3 && rows[0].Facts().Kind != "adapter_error" {
					t.Fatal("unlearned host/port borrowed hot failure suppression")
				}
				if tc.count == 2 && rows[0].Facts().CandidateIdentity == first[0].Facts().CandidateIdentity {
					t.Fatal("canonical hot target repeated failed original")
				}
			})
		}
		q := first[0].Facts().Query
		for name, mutate := range map[string]func(*appservice.RuntimeEnhancementTargetQuery){
			"wrong_actual_rule": func(q *appservice.RuntimeEnhancementTargetQuery) { q.BindingOrdinal++ },
			"wrong_fingerprint": func(q *appservice.RuntimeEnhancementTargetQuery) {
				q.RuleFingerprint = "sha256:" + strings.Repeat("f", 64)
			},
			"cold_port":   func(q *appservice.RuntimeEnhancementTargetQuery) { q.Target.Identity.Port = 9443 },
			"udp_not_tcp": func(q *appservice.RuntimeEnhancementTargetQuery) { q.Target.Identity.Protocol = routing.TargetUDP },
		} {
			t.Run(name, func(t *testing.T) {
				wrong := q
				mutate(&wrong)
				if _, ok := learner.Read(first[0].Lease(), wrong, time.Now().UnixMilli()); ok {
					t.Fatal("wrong rule/port/protocol borrowed real target memory")
				}
			})
		}
		if f.outer.Now() != "Inner" || f.inner.Now() != "local-proxy" {
			t.Fatal("identity-specific learning changed manual selection")
		}
	})
	t.Run("genuine_original_rule_udp_echo_zero_scoped_interference", func(t *testing.T) {
		drainScopedTCPQueueForTest()
		original, alternate := newScopedSOCKSFixture(t), newScopedSOCKSFixture(t)
		original.mu.Lock()
		original.allowedUDP = map[string]bool{"198.51.100.10:443": true}
		original.allowedTCP = map[string]bool{"alpha.example:443": true, "198.51.100.10:443": true}
		original.mu.Unlock()
		yaml := scopedSOCKSYAML(t, alternate)
		_, port, _ := net.SplitHostPort(original.listener.Addr().String())
		lines := strings.Split(yaml, "\n")
		for i, line := range lines {
			if strings.HasPrefix(line, "  - {name: local-proxy,") {
				lines[i] = fmt.Sprintf("  - {name: local-proxy, type: socks5, server: 127.0.0.1, port: %s, udp: true}", port)
			}
		}
		f := newEnhancementGrantNativeFixtureWithYAML(t, strings.Join(lines, "\n"))
		planning := scopedEnhancementDNSPlanning(t, f)
		scopedMigrationIngress(t)
		// Obtain the original TCP first-match observation before requesting
		// exact TARGET consent. A GROUP label is not protocol-specific consent.
		body, _, err := scopedTCPExchangePort(t, "alpha.example", 443)
		if err != nil || sha256.Sum256(body) != sha256.Sum256(original.body) {
			t.Fatal("real original TCP observation prerequisite", err)
		}
		config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
		choices, err := f.service.ReadEnhancementTargetChoices(t.Context(), appservice.EnhancementTargetChoicesRequest{
			ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
			CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, Limit: 64})
		if err != nil {
			t.Fatal(err)
		}
		var choice appservice.EnhancementTargetChoice
		for _, item := range choices.Choices {
			if item.Target.Value == "alpha.example" && item.Target.Port == 443 && item.Target.Protocol == routing.TargetTCP {
				choice = item
				break
			}
		}
		if choice.ObservationReference == "" {
			t.Fatal("actual exact TCP TARGET observation missing")
		}
		yes, no := true, false
		review, err := f.service.PreviewEnhancementTargetGrant(t.Context(), appservice.EnhancementTargetGrantReviewRequest{
			ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
			CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, ObservationReference: choice.ObservationReference, Target: choice.Target,
			Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &yes, OtherGroupNames: []string{}, DirectToProxy: &no, ProxyToDirect: &no, ActiveProbe: &no, Hedge: &no}})
		if err != nil || review.Scope.Kind != "target" || review.Scope.Target.Protocol != "tcp" {
			t.Fatal("exact public TCP target review", review, err)
		}
		_ = scopedEnhancementIssue(t, f, review, 47005)
		_, _ = scopedMigrationRefresh(t, f, planning, nil)
		var interference atomic.Int64
		var actualUDP atomic.Pointer[tunnel.RouteResolution]
		tunnel.SetRouteResolutionSelector(func(r tunnel.RouteResolution) tunnel.RouteResolutionSelection {
			selected := selectInstalledRoutePlan(r)
			if r.Network == "udp" {
				actualUDP.Store(&r)
			}
			if r.Network == "udp" && selected.ScopedExecution != nil {
				interference.Add(1)
			}
			return selected
		})
		prior := make(map[string]bool)
		statistic.DefaultManager.Range(func(c statistic.Tracker) bool { prior[c.ID()] = true; return true })
		t.Cleanup(func() {
			statistic.DefaultManager.Range(func(c statistic.Tracker) bool {
				if !prior[c.ID()] {
					_ = c.Close()
				}
				return true
			})
		})
		local, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer local.Close()
		packet := &scopedIngressPacket{payload: []byte("actual-original-rule-udp-identity"), local: local.LocalAddr(), reply: make(chan []byte, 1), dropped: make(chan struct{})}
		m := &C.Metadata{Type: C.INNER, NetWork: C.UDP, Host: "alpha.example", DstIP: netip.MustParseAddr("198.51.100.10"), DstPort: 443, SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: uint16(local.LocalAddr().(*net.UDPAddr).Port)}
		tunnel.Tunnel.HandleUDPPacket(packet, m)
		select {
		case reply := <-packet.reply:
			if !bytes.Equal(reply, packet.payload) {
				t.Fatal("native UDP payload changed")
			}
		case <-time.After(3 * time.Second):
			t.Fatal("actual original-rule UDP echo did not complete")
		}
		select {
		case <-packet.dropped:
		case <-time.After(time.Second):
			t.Fatal("native UDP ownership did not settle")
		}
		actual := actualUDP.Load()
		if original.udpAssociations.Load() != 1 || original.udpDatagrams.Load() != 1 || alternate.udpAssociations.Load() != 0 || alternate.udpDatagrams.Load() != 0 || interference.Load() != 0 || m.RouteScopedExecution != nil || actual == nil || actual.OriginalAdapter != "Review" || !actual.RuleIndexKnown || actual.RuleIndex != 2 || actual.DestinationPort != 443 || len(DrainScopedEnhancementTCPOutcomes(64)) != 0 || f.outer.Now() != "Inner" || f.inner.Now() != "local-proxy" {
			t.Fatal("scoped TCP grant interfered with original actual UDP association")
		}
	})
}

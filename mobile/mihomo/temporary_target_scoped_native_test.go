package mihomo

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/runtimecatalog"
)

func actualTemporaryScopedReader() appservice.RuntimeTemporaryTargetScopedPrepareReader {
	return runtimecatalog.NewTemporaryTargetReader(runtimecatalog.TemporaryTargetNativePort{PrepareScoped: PrepareRuntimeTemporaryTargetScoped, PrepareComparison: PrepareRuntimeTemporaryTargetScopedComparison, PrepareRecord: PrepareRuntimeTemporaryTargetScopedRecord, ReadScopedExecution: ReadRuntimeTemporaryTargetScopedExecution}).(appservice.RuntimeTemporaryTargetScopedPrepareReader)
}

func temporaryScopedActualReader() appservice.RuntimeCatalogReader {
	return runtimecatalog.NewReader(runtimecatalog.NativePort{NewEnhancementReviewPort: nativeEnhancementReviewPortForTest, Owner: RouteAuthorityOwnerJSON, Begin: BeginRouteAuthorityCatalogReadJSON, Page: ReadRouteAuthorityCatalogPageJSON, Validate: ValidateRouteAuthorityCatalogReadJSON,
		ExecutionSourceValidate:         ValidateRuntimeEnhancementExecutionSource,
		RetainedExecutionSourceValidate: ValidateInstalledScopedExecutionSource, ObservationSourceValidate: ValidateRuntimeEnhancementObservationSource,
		InspectionBegin: BeginRouteNativeInspectionReadJSON, InspectionPage: ReadRouteNativeInspectionPageJSON, InspectionValidate: ValidateRouteNativeInspectionReadJSON,
		TargetCaptureRead: ReadRuntimeEnhancementTargetCapture, TargetCaptureValidate: ValidateRuntimeEnhancementTargetCapture, TargetChoicesRead: ReadRuntimeEnhancementTargetChoices})
}

func temporaryScopedFreshActualTargetState(t *testing.T, f enhancementGrantNativeFixture, observed *nativeObservedTargetMatch, previous *TemporaryTargetScopedExecutionCollection) *TemporaryTargetScopedExecutionCollection {
	t.Helper()
	read, err := f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	oldBinding := previous.private.binding
	catalog, err := f.service.AdmitRuntimeRouteCatalog(t.Context(), appservice.RuntimeCatalogAdmissionRequest{ProfileID: f.profile.ID, ExpectedStateVersion: read.SourceStateVersion,
		ExpectedConfigurationRevision: read.ConfigurationRevision, ExpectedOwnerEpoch: oldBinding.Publication.OwnerEpoch, ExpectedArtifactSHA256: oldBinding.Publication.ArtifactSHA256, NowUnixMS: time.Now().UnixMilli()}, temporaryScopedActualReader())
	if err != nil || catalog.Catalog.IdentitySHA256 != oldBinding.CatalogIdentitySHA256 {
		t.Fatal("actual unchanged source metadata readmission", err)
	}
	var lease *appservice.RuntimeTemporaryTargetScopedExecutionLease
	for _, stored := range read.Records {
		if stored.Scoped != nil && stored.State == appservice.RuntimeTemporaryTargetActive && stored.Scoped.Source.Source.Target.Identity == observed.target.Identity {
			r := stored.Scoped
			lease, err = f.service.PrepareRuntimeScopedTemporaryTargetExecution(t.Context(), appservice.RuntimeTemporaryTargetScopedExecutionRequest{ProfileID: f.profile.ID, RecordID: r.RecordID, ExpectedRecordRevision: r.Revision,
				ExpectedRecordSHA256: r.IdentitySHA256, ExpectedSlotRevision: read.RecordSlotRevisions[r.RecordID], ExpectedStateVersion: read.SourceStateVersion, ExpectedConfigurationRevision: read.ConfigurationRevision,
				CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, ObservationReference: observed.native.Facts().Reference}, actualTemporaryScopedReader())
			if err != nil {
				t.Fatal("genuine new original observation preparation", err)
			}
			break
		}
	}
	if lease == nil {
		t.Fatal("new actual target lease missing")
	}
	state, err := f.service.PrepareRuntimeTemporaryTargetScopedStateCollection(t.Context(), appservice.RuntimeTemporaryTargetScopedExecutionCollectionRequest{ProfileID: f.profile.ID, ExpectedStateVersion: read.SourceStateVersion,
		ExpectedConfigurationRevision: read.ConfigurationRevision, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, ExpectedCollectionEpoch: read.Epoch, PreparedLeases: []*appservice.RuntimeTemporaryTargetScopedExecutionLease{lease}})
	if err != nil {
		t.Fatal("genuine partial fresh STATE authority", err)
	}
	next, err := PrepareTemporaryTargetScopedStateCollection(t.Context(), state, previous)
	if err != nil {
		t.Fatal("fresh native target STATE preparation", err)
	}
	if err := InstallTemporaryTargetScopedExecutionCollection(t.Context(), next, previous); err != nil {
		t.Fatal("fresh target actual publication", err)
	}
	return next
}

func TestOrdinaryTCPDoesNotWakeEmptyTemporaryTargetCollection(t *testing.T) {
	socks := newScopedSOCKSFixture(t)
	f, _, grant := temporaryScopedRealFixture(t, socks)
	ctx := t.Context()
	read, err := f.service.ReadRuntimeTemporaryTargetRoute(ctx, appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	state, err := f.service.PrepareRuntimeTemporaryTargetScopedStateCollection(ctx, appservice.RuntimeTemporaryTargetScopedExecutionCollectionRequest{
		ProfileID: f.profile.ID, ExpectedStateVersion: read.SourceStateVersion, ExpectedConfigurationRevision: read.ConfigurationRevision,
		CatalogIdentitySHA256: grant.Binding().CatalogIdentitySHA256, ExpectedCollectionEpoch: read.Epoch,
	})
	if err != nil || len(state.Slots()) != 0 || len(state.Leases()) != 0 {
		t.Fatal("expected an authoritative empty temporary-target collection", err)
	}
	holder, err := PrepareTemporaryTargetScopedStateCollection(ctx, state, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := InstallTemporaryTargetScopedExecutionCollection(ctx, holder, nil); err != nil {
		t.Fatal(err)
	}
	before := RuntimeTemporaryTargetObservationSequence()
	body, metadata, err := temporaryScopedExchange(t)
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || metadata.RouteScopedExecution != nil {
		t.Fatal("expected completed ordinary TCP traffic", err)
	}
	if RuntimeTemporaryTargetObservationSequence() != before || !holder.Installed() {
		t.Fatal("ordinary traffic woke temporary-route maintenance for an empty installation")
	}
}

func TestTemporaryScopedActualFreshObservationRollsOneTargetWithoutRenewingOther(t *testing.T) {
	socks := newScopedSOCKSFixture(t)
	f, first, grant := temporaryScopedRealFixture(t, socks)
	socks.mu.Lock()
	socks.allowedTCP["second-scope.example:80"] = true
	socks.mu.Unlock()
	if _, _, err := scopedTCPExchangeDestination(t, "second-scope.example", 80, netip.MustParseAddr("8.8.8.8")); err != nil {
		t.Fatal(err)
	}
	second := temporaryScopedObservedForHost(t, f, "second-scope.example")
	_ = temporaryScopedRealApply(t, f, first, grant, 49871)
	_ = temporaryScopedRealApply(t, f, second, grant, 49872)
	holder, old := temporaryScopedRealCollection(t, f, second)
	if err := InstallTemporaryTargetScopedExecutionCollection(t.Context(), holder, nil); err != nil {
		t.Fatal(err)
	}
	oldByTarget := map[string]*appservice.RuntimeTemporaryTargetScopedRecord{}
	for _, stored := range old.Records {
		if stored.Scoped != nil {
			oldByTarget[stored.Scoped.Source.Source.Target.Identity.Value] = stored.Scoped
		}
	}
	until := time.UnixMilli(holder.private.native.header.ValidUntilUnixMS).Add(20 * time.Millisecond)
	if wait := time.Until(until); wait > 0 {
		time.Sleep(wait)
	}
	beforeSequence := RuntimeTemporaryTargetObservationSequence()
	// No fresh original source is fabricated. One ordinary fallback performs
	// genuine B business and produces its new original settlement/wake.
	body, m, err := scopedTCPExchangeDestination(t, "second-scope.example", 80, netip.MustParseAddr("8.8.8.8"))
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || m.RouteScopedExecution != nil || RuntimeTemporaryTargetObservationSequence() <= beforeSequence {
		t.Fatal("expired metadata did not preserve original/wake", err)
	}
	newSecond := temporaryScopedObservedForHost(t, f, "second-scope.example")
	if newSecond == second || newSecond.seen.Equal(second.seen) {
		t.Fatal("original observation was renewed instead of genuinely replaced")
	}
	next := temporaryScopedFreshActualTargetState(t, f, newSecond, holder)
	if len(next.private.slots) != 2 || len(next.private.leases) != 1 || next.private.leases[0].Record().Source.Source.Target.Identity != newSecond.target.Identity {
		t.Fatal("idle A gained synthetic preparation or blocked B")
	}
	body, m, err = scopedTCPExchangeDestination(t, "second-scope.example", 80, netip.MustParseAddr("8.8.8.8"))
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || m.RouteScopedExecution == nil {
		t.Fatal("genuine fresh B failed future scoped business", err)
	}
	current, err := f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, stored := range current.Records {
		if stored.Scoped != nil && !reflect.DeepEqual(stored.Scoped, oldByTarget[stored.Scoped.Source.Source.Target.Identity.Value]) {
			t.Fatal("metadata/event refresh renewed or changed original directive", stored.Scoped)
		}
	}
}
func temporaryScopedObserved(t *testing.T, f enhancementGrantNativeFixture) *nativeObservedTargetMatch {
	return temporaryScopedObservedForHost(t, f, "scope.example")
}
func temporaryScopedObservedForHost(t *testing.T, f enhancementGrantNativeFixture, host string) *nativeObservedTargetMatch {
	t.Helper()
	operations.Lock()
	defer operations.Unlock()
	var result *nativeObservedTargetMatch
	for _, row := range nativeObservedTargetMatches {
		if row.owner == currentRouteAuthorityOwner.Load() && row.target.Identity.Value == host && row.native.SettledTCPAttempt() != nil {
			if result == nil || row.seen.After(result.seen) {
				result = row
			}
		}
	}
	if result == nil {
		t.Fatal("no actual settled original occurrence")
	}
	return result
}
func temporaryScopedRealFixture(t *testing.T, socks *scopedSOCKSFixture) (enhancementGrantNativeFixture, *nativeObservedTargetMatch, *appservice.RuntimeEnhancementExecutionLease) {
	t.Helper()
	return temporaryScopedRealFixtureWithExtras(t, socks, 0)
}

func temporaryScopedRealFixtureWithExtras(t *testing.T, socks *scopedSOCKSFixture, extra int) (enhancementGrantNativeFixture, *nativeObservedTargetMatch, *appservice.RuntimeEnhancementExecutionLease) {
	t.Helper()
	// The real proxy accepts this literal public wire destination and maps it
	// only to its controlled loopback origin; no external address is contacted.
	socks.mu.Lock()
	socks.allowedTCP = map[string]bool{"8.8.8.8:80": true}
	socks.mu.Unlock()
	yaml := strings.Replace(scopedSOCKSYAML(t, socks), "proxies: [local-proxy, DIRECT]", "proxies: [healthy-alt, local-proxy]", 1)
	if extra > 0 {
		_, port, _ := net.SplitHostPort(socks.listener.Addr().String())
		var nodes, names strings.Builder
		for i := 1; i <= extra; i++ {
			fmt.Fprintf(&nodes, "  - {name: backup-%d, type: socks5, server: 127.0.0.1, port: %s, udp: true}\n", i, port)
			fmt.Fprintf(&names, ", backup-%d", i)
		}
		yaml = strings.Replace(yaml, "proxy-groups:", nodes.String()+"proxy-groups:", 1)
		yaml = strings.Replace(yaml, "[Inner, healthy-alt, DIRECT]", "[Inner, healthy-alt"+names.String()+", DIRECT]", 1)
	}
	f := newEnhancementGrantNativeFixtureWithYAML(t, yaml, map[string]string{"Inner": "healthy-alt"})
	_ = scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	old := installedTemporaryScopedHolder.Swap(nil)
	t.Cleanup(func() {
		clearInstalledTemporaryTargetScopedHolder()
		installedTemporaryScopedHolder.Store(old)
		scopedTCPOutcomeQueue.mu.Lock()
		scopedTCPOutcomeQueue.temporary = nil
		scopedTCPOutcomeQueue.mu.Unlock()
	})
	body, m, err := temporaryScopedExchange(t)
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || m.RouteScopedExecution != nil {
		t.Fatal("original real business", err)
	}
	observed := temporaryScopedObserved(t, f)
	grant := scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 49801)
	return f, observed, grant
}

func temporaryScopedExchange(t *testing.T) ([]byte, *C.Metadata, error) {
	return scopedTCPExchangeDestination(t, "scope.example", 80, netip.MustParseAddr("8.8.8.8"))
}

func temporaryScopedPipe(t *testing.T) (net.Conn, *C.Metadata, <-chan struct{}) {
	t.Helper()
	client, ingress := net.Pipe()
	m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: "scope.example", DstIP: netip.MustParseAddr("8.8.8.8"), DstPort: 80, SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 32102}
	done := make(chan struct{})
	go func() { tunnel.Tunnel.HandleTCPConn(ingress, m); close(done) }()
	_ = client.SetDeadline(time.Now().Add(45 * time.Second))
	return client, m, done
}

func temporaryScopedReadBody(client net.Conn) ([]byte, error) {
	_, err := fmt.Fprint(client, "GET /fixture HTTP/1.1\r\nHost: scope.example\r\nConnection: close\r\n\r\n")
	if err != nil {
		return nil, err
	}
	r, err := http.ReadResponse(bufio.NewReader(client), nil)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	return io.ReadAll(io.LimitReader(r.Body, 200000))
}
func temporaryScopedContextRequest(t *testing.T, f enhancementGrantNativeFixture, observed *nativeObservedTargetMatch, grant *appservice.RuntimeEnhancementExecutionLease) appservice.RuntimeTemporaryTargetRouteContextRequest {
	t.Helper()
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	b := grant.Binding()
	return appservice.RuntimeTemporaryTargetRouteContextRequest{ProfileID: f.profile.ID, ExpectedConfigurationRevision: config.ConfigurationRevision,
		Scoped: &appservice.RuntimeTemporaryTargetScopedContextReference{ExpectedStateVersion: config.StateVersion, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256,
			ObservationReference: observed.native.Facts().Reference, Target: observed.target.Identity, GrantRecordID: b.RecordID, GrantRecordRevision: b.RecordRevision, GrantRecordSHA256: b.RecordSHA256, GrantSlotRevision: b.SlotRevision}}
}
func temporaryScopedRealApply(t *testing.T, f enhancementGrantNativeFixture, observed *nativeObservedTargetMatch, grant *appservice.RuntimeEnhancementExecutionLease, nonce uint64) *appservice.CoreMutationOutcome {
	t.Helper()
	ctx := t.Context()
	reader := actualTemporaryScopedReader()
	request := temporaryScopedContextRequest(t, f, observed, grant)
	read, err := f.service.ReadRuntimeTemporaryTargetRoute(ctx, appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile.ID, Target: &observed.target.Identity})
	if err != nil {
		t.Fatal(err)
	}
	choices, err := f.service.PreviewRuntimeScopedTemporaryTargetRoute(ctx, appservice.RuntimeTemporaryTargetRoutePreviewRequest{Context: request, ExpectedSlotRevision: read.SlotRevision, DurationSeconds: 300}, reader)
	if err != nil || choices.Scoped == nil || len(choices.Scoped.Candidates) != 2 {
		t.Fatalf("real scoped choices: %v %+v", err, choices.Scoped)
	}
	selected := ""
	for _, c := range choices.Scoped.Candidates {
		if strings.Join(c.NativeChain.AdapterChain, "/") == "healthy-alt/Review" {
			selected = c.CandidateReference
		}
	}
	if selected == "" {
		t.Fatal("exact real alternate chain absent")
	}
	preview, err := f.service.PreviewRuntimeScopedTemporaryTargetRoute(ctx, appservice.RuntimeTemporaryTargetRoutePreviewRequest{Context: request, ExpectedSlotRevision: read.SlotRevision, DurationSeconds: 300, SelectedCandidateReference: selected}, reader)
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte(fmt.Sprintf(`{"expected_slot_revision":%q,"preview_id":%q,"preview_sha256":%q,"profile_id":%q}`, preview.SlotRevision, preview.PreviewID, preview.PreviewSHA256, f.profile.ID))
	out, err := f.service.ExecuteCoreMutation(ctx, enhancementGrantNativeMutation(t, appservice.CoreMutationApplyRuntimeTemporaryTargetRoute, payload, nonce))
	if err != nil || out == nil || out.State != appservice.MutationStateCommitted || out.TemporaryTargetRoute == nil {
		t.Fatal("normal public Apply", err, out)
	}
	return out
}
func temporaryScopedRealCollection(t *testing.T, f enhancementGrantNativeFixture, observed *nativeObservedTargetMatch) (*TemporaryTargetScopedExecutionCollection, appservice.RuntimeTemporaryTargetRouteReadResult) {
	t.Helper()
	ctx := t.Context()
	read, err := f.service.ReadRuntimeTemporaryTargetRoute(ctx, appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	leases := []*appservice.RuntimeTemporaryTargetScopedExecutionLease{}
	for _, stored := range read.Records {
		if stored.Scoped == nil || stored.State != appservice.RuntimeTemporaryTargetActive {
			continue
		}
		r := stored.Scoped
		reference := r.Source.Source.ObservationReference
		if observed != nil && observed.target.Identity == r.Source.Source.Target.Identity {
			reference = observed.native.Facts().Reference
		}
		lease, err := f.service.PrepareRuntimeScopedTemporaryTargetExecution(ctx, appservice.RuntimeTemporaryTargetScopedExecutionRequest{ProfileID: f.profile.ID, RecordID: r.RecordID, ExpectedRecordRevision: r.Revision, ExpectedRecordSHA256: r.IdentitySHA256,
			ExpectedSlotRevision: read.RecordSlotRevisions[r.RecordID], ExpectedStateVersion: read.SourceStateVersion, ExpectedConfigurationRevision: read.ConfigurationRevision, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256,
			ObservationReference: reference}, actualTemporaryScopedReader())
		if err != nil || lease == nil || !lease.Current() {
			t.Fatal("actual opaque execution preparation", err)
		}
		leases = append(leases, lease)
	}
	core, err := f.service.PrepareRuntimeTemporaryTargetScopedCollection(ctx, appservice.RuntimeTemporaryTargetScopedExecutionCollectionRequest{ProfileID: f.profile.ID, ExpectedStateVersion: read.SourceStateVersion,
		ExpectedConfigurationRevision: read.ConfigurationRevision, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, ExpectedCollectionEpoch: read.Epoch, PreparedLeases: leases})
	if err != nil || core == nil || !core.Current() {
		t.Fatal("actual opaque complete Core collection", err)
	}
	next, err := PrepareTemporaryTargetScopedExecutionCollection(ctx, core)
	if err != nil {
		t.Fatal("native collection preparation", err)
	}
	return next, read
}

func TestTemporaryScopedLargeGroupCanSelectLastPreparedCandidate(t *testing.T) {
	socks := newScopedSOCKSFixture(t)
	const extra = 61 // Inner, healthy-alt, 61 more proxies, and a forbidden DIRECT.
	f, observed, grant := temporaryScopedRealFixtureWithExtras(t, socks, extra)
	request := temporaryScopedContextRequest(t, f, observed, grant)
	read, err := f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile.ID, Target: &observed.target.Identity})
	if err != nil {
		t.Fatal(err)
	}
	preview := appservice.RuntimeTemporaryTargetRoutePreviewRequest{Context: request, ExpectedSlotRevision: read.SlotRevision, DurationSeconds: 300}
	choices, err := f.service.PreviewRuntimeScopedTemporaryTargetRoute(t.Context(), preview, actualTemporaryScopedReader())
	if err != nil || choices.Scoped == nil || len(choices.Scoped.Candidates) != extra+2 {
		t.Fatal("expected all 63 granted candidates in manual review", err)
	}
	for _, candidate := range choices.Scoped.Candidates {
		if candidate.Direction == "direct" {
			t.Fatal("forbidden direct exit offered in manual review")
		}
		if candidate.LeafName == "backup-61" {
			preview.SelectedCandidateReference = candidate.CandidateReference
		}
	}
	selected, err := f.service.PreviewRuntimeScopedTemporaryTargetRoute(t.Context(), preview, actualTemporaryScopedReader())
	if err != nil || selected.Scoped == nil || selected.Scoped.SelectedCandidate == nil || selected.Scoped.SelectedCandidate.LeafName != "backup-61" {
		t.Fatal("last authorized branch could not be selected", err)
	}
	if f.outer.Now() != "Inner" || socks.httpRequests.Load() != 1 {
		t.Fatal("review switched the selector or sent an extra application request")
	}
	payload := []byte(fmt.Sprintf(`{"expected_slot_revision":%q,"preview_id":%q,"preview_sha256":%q,"profile_id":%q}`, selected.SlotRevision, selected.PreviewID, selected.PreviewSHA256, f.profile.ID))
	out, err := f.service.ExecuteCoreMutation(t.Context(), enhancementGrantNativeMutation(t, appservice.CoreMutationApplyRuntimeTemporaryTargetRoute, payload, 49891))
	if err != nil || out == nil || out.State != appservice.MutationStateCommitted {
		t.Fatal("could not apply the reviewed last branch", err)
	}
	holder, _ := temporaryScopedRealCollection(t, f, observed)
	if len(holder.private.prepared) != 1 || len(holder.private.prepared[0].branches) != 2 {
		t.Fatal("manual execution should retain the original and confirmed branches")
	}
	if err := InstallTemporaryTargetScopedExecutionCollection(t.Context(), holder, nil); err != nil {
		t.Fatal(err)
	}
	body, m, err := temporaryScopedExchange(t)
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || m.RouteScopedExecution == nil ||
		f.outer.Now() != "Inner" || socks.httpRequests.Load() != 2 {
		t.Fatal("last reviewed branch did not carry one new request", err)
	}
	uses := DrainRuntimeTemporaryTargetScopedUses(128)
	if len(uses) != 1 || !uses[0].NativeCurrent() || strings.Join(uses[0].Facts().AdapterChain, "/") != "backup-61/Review" {
		t.Fatal("new request did not use the reviewed branch", uses)
	}
}

func TestTemporaryScopedActualPreparationOriginalCustodyAndForgeryRejection(t *testing.T) {
	socks := newScopedSOCKSFixture(t)
	f, observed, grant := temporaryScopedRealFixture(t, socks)
	request := appservice.RuntimeTemporaryTargetScopedPrepareRequest{Grant: grant, ObservationReference: observed.native.Facts().Reference, Target: observed.target.Identity}
	w, err := PrepareRuntimeTemporaryTargetScoped(t.Context(), request)
	if err != nil || w == nil || !w.NativeCurrent() || w.Grant() != grant {
		t.Fatal("real retained preparation", err)
	}
	facts := w.Facts()
	if facts.Observation.AttemptReference != observed.native.SettledTCPAttempt().Facts().AttemptReference || facts.OriginalObservedAtUnixMS != observed.seen.UnixMilli() || facts.ObservationValidUntilUnixMS != observed.deadline.UnixMilli() || facts.ValidUntilUnixMS > facts.ObservationValidUntilUnixMS {
		t.Fatal("original settlement/deadline renewed", facts)
	}
	for _, c := range facts.Candidates {
		if len(c.NativeChain.AdapterChain) == 0 {
			t.Fatal("missing actual chain")
		}
		for _, g := range c.NativeChain.Generations {
			if g.Generation == 0 {
				t.Fatal("synthetic zero native edge")
			}
		}
	}
	if _, err := json.Marshal(w); err == nil || (&nativeTemporaryScopedPreparation{}).NativeCurrent() {
		t.Fatal("serialized/literal facts recreated native custody")
	}
	for _, reason := range []string{"reference", "target", "literal-grant", "cancel"} {
		t.Run(reason, func(t *testing.T) {
			bad := request
			ctx := t.Context()
			switch reason {
			case "reference":
				bad.ObservationReference = "public-json-observation"
			case "target":
				bad.Target.Port++
			case "literal-grant":
				bad.Grant = &appservice.RuntimeEnhancementExecutionLease{}
			case "cancel":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			if got, err := PrepareRuntimeTemporaryTargetScoped(ctx, bad); err == nil || got != nil {
				t.Fatal("forged request prepared", reason)
			}
		})
	}
	if socks.tcpConnects.Load() != 1 || socks.httpRequests.Load() != 1 {
		t.Fatal("metadata preparation dialled")
	}
	f.inner.ForceSet("local-proxy")
	f.inner.ForceSet("healthy-alt")
	if w.NativeCurrent() {
		t.Fatal("actual nested ABA revived preparation")
	}
}

func TestTemporaryScopedActualHolderFutureSocketsUseRevokeEmptyAndCAS(t *testing.T) {
	socks := newScopedSOCKSFixture(t)
	f, observed, grant := temporaryScopedRealFixture(t, socks)
	out := temporaryScopedRealApply(t, f, observed, grant, 49811)
	next, read := temporaryScopedRealCollection(t, f, observed)
	if next.Installed() || (&TemporaryTargetScopedExecutionCollection{}).Installed() {
		t.Fatal("preparation/literal became installation")
	}
	if err := InstallTemporaryTargetScopedExecutionCollection(t.Context(), next, nil); err != nil {
		t.Fatal(err)
	}
	reader := actualTemporaryScopedReader().(appservice.RuntimeTemporaryTargetScopedExecutionReader)
	status, err := f.service.ReadRuntimeScopedTemporaryTargetRouteWithExecution(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile.ID, Target: &observed.target.Identity}, reader)
	if err != nil || status.ExecutionStatuses[out.TemporaryTargetRoute.RecordID].State != "confirmed_active" {
		t.Fatal("actual holder status", err, status.ExecutionStatuses)
	}
	body, m, err := temporaryScopedExchange(t)
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || m.RouteScopedExecution == nil || socks.tcpConnects.Load() != 2 || socks.httpRequests.Load() != 2 {
		t.Fatal("future real socket/full body", err, socks.tcpConnects.Load(), socks.httpRequests.Load())
	}
	rows := DrainRuntimeTemporaryTargetScopedUses(128)
	if len(rows) != 1 || !rows[0].NativeCurrent() || strings.Join(rows[0].Facts().AdapterChain, "/") != "healthy-alt/Review" || rows[0].Facts().UploadBytes == 0 || rows[0].Facts().DownloadBytes == 0 {
		t.Fatal("actual original allocated-use custody", rows)
	}
	result, err := f.service.ReportRuntimeScopedTemporaryTargetUses(t.Context(), f.profile.ID, rows)
	if err != nil || result.AcceptedCount != 1 {
		t.Fatal("actual use report", err, result)
	}
	duplicate, err := f.service.ReportRuntimeScopedTemporaryTargetUses(t.Context(), f.profile.ID, rows)
	if err != nil || duplicate.DuplicateCount != 1 {
		t.Fatal("original exact duplicate", err, duplicate)
	}
	AcknowledgeRuntimeTemporaryTargetScopedUses(rows, result)
	if len(DrainRuntimeTemporaryTargetScopedUses(128)) != 0 {
		t.Fatal("durably acknowledged row retried")
	}
	read, err = f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile.ID})
	if err != nil || len(read.Records) != 1 || len(read.Records[0].ScopedRecentUses) != 1 {
		t.Fatal("durable exact use", err, read)
	}
	r := read.Records[0].Scoped
	payload := []byte(fmt.Sprintf(`{"expected_record_revision":%d,"expected_record_sha256":%q,"expected_slot_revision":%q,"profile_id":%q,"record_id":%q}`, r.Revision, r.IdentitySHA256, read.RecordSlotRevisions[r.RecordID], f.profile.ID, r.RecordID))
	revoked, err := f.service.ExecuteCoreMutation(t.Context(), enhancementGrantNativeMutation(t, appservice.CoreMutationRevokeRuntimeTemporaryTargetRoute, payload, 49812))
	if err != nil || revoked.State != appservice.MutationStateCommitted || next.private.allocationCurrent() {
		t.Fatal("revoke did not fence future allocation", err, revoked)
	}
	empty, _ := temporaryScopedRealCollection(t, f, observed)
	if err := InstallTemporaryTargetScopedExecutionCollection(t.Context(), empty, nil); err == nil {
		t.Fatal("unknown empty token clobbered actual holder")
	}
	if err := InstallTemporaryTargetScopedExecutionCollection(t.Context(), empty, next); err != nil {
		t.Fatal("exact empty CAS", err)
	}
	status, err = f.service.ReadRuntimeScopedTemporaryTargetRouteWithExecution(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile.ID, Target: &observed.target.Identity}, reader)
	if err != nil || status.ExecutionStatuses[r.RecordID].State != "confirmed_inactive" {
		t.Fatal("actual empty ACK", err, status)
	}
	emptyTarget := observed.target.Identity
	emptyTarget.Value = "empty-scope.example"
	emptyStatus, err := f.service.ReadRuntimeScopedTemporaryTargetRouteWithExecution(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile.ID, Target: &emptyTarget}, reader)
	if err != nil || emptyStatus.EmptySlotExecutionStatus == nil || emptyStatus.EmptySlotExecutionStatus.State != "confirmed_inactive" {
		t.Fatal("actual empty slot ACK", err, emptyStatus)
	}
	body, m, err = temporaryScopedExchange(t)
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || m.RouteScopedExecution != nil || socks.httpRequests.Load() != 3 {
		t.Fatal("revoked future original baseline", err)
	}
	if empty.private.binding.CollectionEpoch <= next.private.binding.CollectionEpoch {
		t.Fatal("revocation epoch not advanced")
	}
	if !reflect.DeepEqual(grant.Binding().Publication, empty.private.binding.Publication) {
		t.Fatal("empty ACK borrowed another source")
	}
}

func temporaryScopedRevokeReal(t *testing.T, f enhancementGrantNativeFixture, nonce uint64) {
	t.Helper()
	read, err := f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile.ID})
	if err != nil || len(read.Records) != 1 || read.Records[0].Scoped == nil {
		t.Fatal("real revoke source", err, read)
	}
	r := read.Records[0].Scoped
	payload := []byte(fmt.Sprintf(`{"expected_record_revision":%d,"expected_record_sha256":%q,"expected_slot_revision":%q,"profile_id":%q,"record_id":%q}`, r.Revision, r.IdentitySHA256, read.RecordSlotRevisions[r.RecordID], f.profile.ID, r.RecordID))
	out, err := f.service.ExecuteCoreMutation(t.Context(), enhancementGrantNativeMutation(t, appservice.CoreMutationRevokeRuntimeTemporaryTargetRoute, payload, nonce))
	if err != nil || out == nil || out.State != appservice.MutationStateCommitted {
		t.Fatal("real journaled revoke", err, out)
	}
}

func TestTemporaryScopedActualFirstBusinessWriteRevokeDoesNotReplay(t *testing.T) {
	socks := newScopedSOCKSFixture(t)
	f, observed, grant := temporaryScopedRealFixture(t, socks)
	_ = temporaryScopedRealApply(t, f, observed, grant, 49821)
	holder, _ := temporaryScopedRealCollection(t, f, observed)
	if err := InstallTemporaryTargetScopedExecutionCollection(t.Context(), holder, nil); err != nil {
		t.Fatal(err)
	}
	client, _, done := temporaryScopedPipe(t)
	defer client.Close()
	until := time.Now().Add(time.Second)
	for {
		scopedTCPOutcomeQueue.mu.Lock()
		admitted := len(scopedTCPOutcomeQueue.temporary) == 1
		scopedTCPOutcomeQueue.mu.Unlock()
		if admitted {
			break
		}
		if time.Now().After(until) {
			t.Fatal("real returned connection did not reserve its original flow")
		}
		time.Sleep(time.Millisecond)
	}
	// No inbound business has been sent. Let native return the admitted socket
	// and enter relay's actual read before the separately journaled revoke.
	time.Sleep(250 * time.Millisecond)
	if socks.tcpConnects.Load() != 2 || socks.httpRequests.Load() != 1 {
		t.Fatal("pre-business socket is not genuine", socks.tcpConnects.Load(), socks.httpRequests.Load())
	}
	temporaryScopedRevokeReal(t, f, 49822)
	if _, err := temporaryScopedReadBody(client); err == nil {
		t.Fatal("revoked first business write reached origin")
	}
	_ = client.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("firstwrite rejection retained ingress")
	}
	if socks.tcpConnects.Load() != 2 || socks.httpRequests.Load() != 1 {
		t.Fatal("returned connection triggered retry/business replay", socks.tcpConnects.Load(), socks.httpRequests.Load())
	}
}

func TestTemporaryScopedActualEstablishedBodyCrossesOriginalMetadataExpiry(t *testing.T) {
	started := make(chan struct{}, 2)
	resume := make(chan struct{}, 1)
	resume <- struct{}{}
	socks := newScopedSOCKSFixtureWithBodyGate(t, 0, started, resume)
	socks.mu.Lock()
	socks.streamTimeout = 45 * time.Second
	socks.mu.Unlock()
	f, observed, grant := temporaryScopedRealFixture(t, socks)
	<-started // Baseline's genuinely completed body consumed its one release.
	_ = temporaryScopedRealApply(t, f, observed, grant, 49831)
	holder, _ := temporaryScopedRealCollection(t, f, observed)
	if err := InstallTemporaryTargetScopedExecutionCollection(t.Context(), holder, nil); err != nil {
		t.Fatal(err)
	}
	originalRecord := holder.private.leases[0].Record()
	client, _, closed := temporaryScopedPipe(t)
	defer client.Close()
	type bodyResult struct {
		body []byte
		err  error
	}
	done := make(chan bodyResult, 1)
	go func() {
		body, err := temporaryScopedReadBody(client)
		done <- bodyResult{body, err}
		_ = client.Close()
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		close(resume)
		t.Fatal("actual body did not start")
	}
	// The real wall clock crosses the original capture and observed-match
	// lifetime. No source facts, clocks or private deadlines are rewritten.
	remaining := time.Until(time.UnixMilli(holder.private.binding.ValidUntilUnixMS).Add(30 * time.Millisecond))
	if remaining > 0 {
		time.Sleep(remaining)
	}
	if holder.private.allocationCurrent() || holder.private.leases[0].Current() {
		close(resume)
		t.Fatal("expired original metadata allocated again")
	}
	select {
	case <-done:
		close(resume)
		t.Fatal("established real body was truncated by metadata expiry")
	default:
	}
	close(resume)
	result := <-done
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("body close not settled")
	}
	if result.err != nil || sha256.Sum256(result.body) != sha256.Sum256(socks.body) || socks.httpRequests.Load() != 2 || socks.tcpConnects.Load() != 2 {
		t.Fatal("established body replay/truncation", result.err, socks.httpRequests.Load())
	}
	rows := DrainRuntimeTemporaryTargetScopedUses(128)
	if len(rows) != 1 || !rows[0].NativeCurrent() || rows[0].Facts().SettledAtUnixMS <= holder.private.binding.ValidUntilUnixMS {
		t.Fatal("original allocated use did not settle after metadata expiry", rows)
	}
	report, err := f.service.ReportRuntimeScopedTemporaryTargetUses(t.Context(), f.profile.ID, rows)
	if err != nil || report.AcceptedCount != 1 || !reflect.DeepEqual(originalRecord, holder.private.leases[0].Record()) {
		t.Fatal("late original use changed directive/credit", err, report)
	}
	AcknowledgeRuntimeTemporaryTargetScopedUses(rows, report)
}

func TestTemporaryScopedActualIndependentTargetSurvivesOtherPendingApply(t *testing.T) {
	socks := newScopedSOCKSFixture(t)
	f, first, grant := temporaryScopedRealFixture(t, socks)
	socks.mu.Lock()
	socks.allowedTCP["second-scope.example:80"] = true
	socks.mu.Unlock()
	if body, _, err := scopedTCPExchangeDestination(t, "second-scope.example", 80, netip.MustParseAddr("8.8.8.8")); err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) {
		t.Fatal("actual second original", err)
	}
	second := temporaryScopedObservedForHost(t, f, "second-scope.example")
	_ = temporaryScopedRealApply(t, f, second, grant, 49861)
	holder, _ := temporaryScopedRealCollection(t, f, second)
	if err := InstallTemporaryTargetScopedExecutionCollection(t.Context(), holder, nil); err != nil {
		t.Fatal(err)
	}
	before := holder.private.leases[0].Record()
	ref, err := holder.ReadContextForRenewal(t.Context())
	if err != nil {
		t.Fatal("actual original B renewal context", err)
	}
	_ = temporaryScopedRealApply(t, f, first, grant, 49862)
	// A is saved but intentionally has not acquired any native holder. B's
	// original actor/record/source remain unchanged and must still allocate.
	checkSecond := func(stage string) {
		t.Helper()
		body, m, err := scopedTCPExchangeDestination(t, "second-scope.example", 80, netip.MustParseAddr("8.8.8.8"))
		if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || m.RouteScopedExecution == nil {
			t.Fatal(stage, "unrelated A disabled B's real future scoped socket", err)
		}
		if !reflect.DeepEqual(before, holder.private.leases[0].Record()) {
			t.Fatal(stage, "A rewrote/renewed B")
		}
		status, err := f.service.ReadRuntimeScopedTemporaryTargetRouteWithExecution(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile.ID, Target: &second.target.Identity}, actualTemporaryScopedReader().(appservice.RuntimeTemporaryTargetScopedExecutionReader))
		if err != nil || status.ExecutionStatuses[before.RecordID].State != "confirmed_active" || status.ExecutionStatuses[before.RecordID].CollectionEpoch != holder.private.binding.CollectionEpoch {
			t.Fatal(stage, "A erased/forged B installation", err, status)
		}
		rows := DrainRuntimeTemporaryTargetScopedUses(128)
		if len(rows) != 1 || rows[0].Facts().RecordID != before.RecordID {
			t.Fatal(stage, "B lost original use")
		}
		uses, err := f.service.ReportRuntimeScopedTemporaryTargetUses(t.Context(), f.profile.ID, rows)
		if err != nil || uses.AcceptedCount != 1 {
			t.Fatal(stage, "B lost durable use", err, uses)
		}
		AcknowledgeRuntimeTemporaryTargetScopedUses(rows, uses)
	}
	checkSecond("pending apply")
	// Refresh only genuine metadata before publishing the STATE directory.
	// Retained B must keep its earlier original lease, not inherit the newer
	// empty prepared-lease collection's deadline as its next renewal timer.
	retainedUntil := holder.private.leases[0].ValidUntilUnixMS()
	time.Sleep(2 * time.Millisecond)
	if err := f.service.RefreshRuntimeScopedExecutionMetadata(t.Context(), f.profile.ID, ref.CatalogCaptureID, ref.Publication); err != nil {
		t.Fatal("actual newer STATE metadata", err)
	}
	// A complete genuine STATE directory may contain pending A and omit new
	// prepared leases. Its emptiness is not a native empty ACK. Native retains
	// only B's still-current ORIGINAL lease, never emits an actor from Slots.
	all, err := f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	state, err := f.service.PrepareRuntimeTemporaryTargetScopedStateCollection(t.Context(), appservice.RuntimeTemporaryTargetScopedExecutionCollectionRequest{ProfileID: f.profile.ID,
		ExpectedStateVersion: all.SourceStateVersion, ExpectedConfigurationRevision: all.ConfigurationRevision, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, ExpectedCollectionEpoch: all.Epoch})
	if err != nil || len(state.Slots()) != 2 || len(state.Leases()) != 0 {
		t.Fatal("genuine pending STATE directory", err)
	}
	partial, err := PrepareTemporaryTargetScopedStateCollection(t.Context(), state, holder)
	if err != nil || len(partial.private.leases) != 1 || partial.private.leases[0] != holder.private.leases[0] {
		t.Fatal("partial directory failed exact retained B custody", err)
	}
	if err := InstallTemporaryTargetScopedExecutionCollection(t.Context(), partial, holder); err != nil {
		t.Fatal(err)
	}
	if partial.private.binding.ValidUntilUnixMS <= retainedUntil || partial.private.native.header.ValidUntilUnixMS <= retainedUntil ||
		partial.RenewalDeadlineUnixMS() != retainedUntil || partial.RenewalScheduleDeadlineUnixMS() != retainedUntil {
		t.Fatal("STATE timer replaced retained B's original earlier deadline", retainedUntil,
			partial.private.binding.ValidUntilUnixMS, partial.private.native.header.ValidUntilUnixMS,
			partial.RenewalDeadlineUnixMS(), partial.RenewalScheduleDeadlineUnixMS())
	}
	if holder.Installed() {
		t.Fatal("old full publication still installed")
	}
	holder = partial
	checkSecond("published pending A")
	pending, err := f.service.ReadRuntimeScopedTemporaryTargetRouteWithExecution(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile.ID, Target: &first.target.Identity}, actualTemporaryScopedReader().(appservice.RuntimeTemporaryTargetScopedExecutionReader))
	if err != nil || len(pending.Records) != 1 || pending.ExecutionStatuses[pending.Records[0].Scoped.RecordID].State != "pending_install" {
		t.Fatal("pending A gained actor/empty acknowledgement", err, pending)
	}
	assertStaleDeclaration(t, first.native.Facts().Resolution, selectTemporaryTargetScopedRoute)
	_ = temporaryScopedRealApply(t, f, first, grant, 49863)
	checkSecond("pending replacement")
	read, err := f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile.ID, Target: &first.target.Identity})
	if err != nil {
		t.Fatal(err)
	}
	var active *appservice.RuntimeTemporaryTargetScopedRecord
	for _, stored := range read.Records {
		if stored.Scoped != nil && stored.State == appservice.RuntimeTemporaryTargetActive {
			active = stored.Scoped
		}
	}
	if active == nil {
		t.Fatal("A active replacement missing")
	}
	payload := []byte(fmt.Sprintf(`{"expected_record_revision":%d,"expected_record_sha256":%q,"expected_slot_revision":%q,"profile_id":%q,"record_id":%q}`, active.Revision, active.IdentitySHA256, read.RecordSlotRevisions[active.RecordID], f.profile.ID, active.RecordID))
	out, err := f.service.ExecuteCoreMutation(t.Context(), enhancementGrantNativeMutation(t, appservice.CoreMutationRevokeRuntimeTemporaryTargetRoute, payload, 49864))
	if err != nil || out.State != appservice.MutationStateCommitted {
		t.Fatal("actual independent revoke A", err, out)
	}
	checkSecond("pending revoke")
	final, err := f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile.ID, Target: &second.target.Identity})
	if err != nil || len(final.Records) != 1 || len(final.Records[0].ScopedRecentUses) != 4 || final.Records[0].Scoped.ExpiresAtUnixMS != before.ExpiresAtUnixMS {
		t.Fatal("A clear/replacement lost or renewed B history/cost", err, final)
	}
}

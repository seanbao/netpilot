package mihomo

import (
	"context"
	"crypto/sha256"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/runtimecatalog"
)

// Genuine public consent, Native actors/sockets and terminal learning. Only a
// read-only trusted port's return is test-scheduled. No Core.mu is directly held,
// no Current result or grant/actor identity is fabricated, and the historical
// physical 6079 lock holder is explicitly NOT claimed to be this callback.
func TestScopedActualCachePageReadSourceCallbackContendsWithWarmAllocation(t *testing.T) {
	drainScopedTCPQueueForTest()
	f, socks, planning := scopedSocketFixture(t)
	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	releaseRead := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseRead)
	var armed atomic.Bool
	var barrierUsed atomic.Bool
	var sourceCalls atomic.Int32
	reader := runtimecatalog.NewReader(runtimecatalog.NativePort{
		NewEnhancementReviewPort: nativeEnhancementReviewPortForTest,
		Owner:                    RouteAuthorityOwnerJSON, Begin: BeginRouteAuthorityCatalogReadJSON,
		Page: ReadRouteAuthorityCatalogPageJSON, Validate: ValidateRouteAuthorityCatalogReadJSON,
		ExecutionSourceValidate:   ValidateRuntimeEnhancementExecutionSource,
		ObservationSourceValidate: ValidateRuntimeEnhancementObservationSource,
		TransferCurrentRead: func(ctx context.Context, req appservice.RuntimeEnhancementTargetTransferCurrentRequest) (appservice.RuntimeEnhancementTargetTransferCurrentObservation, error) {
			sourceCalls.Add(1)
			observed, err := ReadRuntimeEnhancementTargetTransferCurrent(ctx, req)
			if armed.Load() && barrierUsed.CompareAndSwap(false, true) {
				close(entered)
				select {
				case <-release:
				case <-ctx.Done():
					return observed, ctx.Err()
				}
			}
			return observed, err
		},
		TargetCaptureRead: ReadRuntimeEnhancementTargetCapture, TargetCaptureValidate: ValidateRuntimeEnhancementTargetCapture,
		TargetChoicesRead: ReadRuntimeEnhancementTargetChoices,
		InspectionBegin:   BeginRouteNativeInspectionReadJSON, InspectionPage: ReadRouteNativeInspectionPageJSON,
		InspectionValidate: ValidateRouteNativeInspectionReadJSON,
	})
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	admission, err := f.service.AdmitRuntimeRouteCatalog(context.Background(), appservice.RuntimeCatalogAdmissionRequest{
		ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedOwnerEpoch: f.catalog.Catalog.Source.OwnerEpoch, ExpectedArtifactSHA256: f.catalog.Catalog.Source.ArtifactSHA256,
		NowUnixMS: time.Now().UnixMilli(),
	}, reader)
	if err != nil {
		t.Fatal("genuine Native reader re-admission before consent", err)
	}
	f.catalog = admission
	_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, true, true), 61192)
	core := scopedCollectionCore(t, f, planning)
	learner, err := f.service.PrepareRuntimeEnhancementTargetLearning(context.Background(), core)
	if err != nil {
		t.Fatal("genuine learner", err)
	}
	native, err := PrepareScopedEnhancementExecutionCollection(context.Background(), core, ScopedEnhancementLearnerHealth(learner))
	if err != nil {
		t.Fatal("genuine native collection", err)
	}
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), native, nil); err != nil {
		t.Fatal(err)
	}
	session := installedScopedEnhancements.Load().sessions[0]
	source := ruleauthority.Read()
	body, metadata, err := scopedTCPExchange(t, "scope.example")
	if err != nil || metadata.RouteScopedExecution == nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || socks.tcpConnects.Load() != 1 {
		t.Fatal("actual cold fallback body failed", err, len(body), socks.tcpConnects.Load())
	}
	witnesses := DrainScopedEnhancementTCPOutcomes(64)
	if len(witnesses) != 3 {
		t.Fatal("actual cold refused/return/terminal witnesses required", len(witnesses))
	}
	terminal := 0
	for _, witness := range witnesses {
		if witness.Facts().Kind == "transport_closed" {
			terminal++
		}
	}
	if terminal != 1 {
		t.Fatal("no actual terminal learning witness", terminal)
	}
	ingest, err := learner.Ingest(context.Background(), witnesses)
	if err != nil || ingest.Accepted != 3 || ingest.Ignored != 0 {
		t.Fatal("genuine cold learning", ingest, err)
	}

	// TEST-only passive scalars from existing callbacks; never source authority.
	type passiveDiagnostic struct {
		EventKind, OutcomeStage, ErrorCode, AdapterErrorCode string
		GuardStage, GuardPermitStage                         string
		AdapterErrorKnown                                    bool
		GuardCurrentKnown, GuardCurrent                      bool
		ReturnedConnection                                   bool
		AttemptCount                                         uint32
		ConnectionClosedKnown, ConnectionClosed              bool
	}
	passiveTrace := make(chan passiveDiagnostic, 128)
	var drainedTrace []passiveDiagnostic // Test-thread-only, at most the original 128 events.
	defer func() {
		if !t.Failed() {
			return
		}
		t.Logf("TEST-only passive warm EOF: origin_http_requests=%d", socks.httpRequests.Load())
		logRow := func(row passiveDiagnostic) {
			t.Logf("TEST-only passive event=%s stage=%s error=%s adapter_error_known=%t adapter_error=%s guard_current_known=%t guard_current=%t guard_stage=%s guard_permit_stage=%s returned_connection=%t attempt_count=%d connection_closed_known=%t connection_closed=%t",
				row.EventKind, row.OutcomeStage, row.ErrorCode, row.AdapterErrorKnown, row.AdapterErrorCode,
				row.GuardCurrentKnown, row.GuardCurrent, row.GuardStage, row.GuardPermitStage, row.ReturnedConnection, row.AttemptCount,
				row.ConnectionClosedKnown, row.ConnectionClosed)
		}
		for _, row := range drainedTrace {
			logRow(row)
		}
		for i := len(drainedTrace); i < cap(passiveTrace) && len(passiveTrace) != 0; i++ {
			logRow(<-passiveTrace)
		}
	}()
	selectionResults := make(chan tunnel.RouteSelectionDiagnosticResult, 2)
	restore := tunnel.SetRouteSelectionDiagnosticObserver(func(row tunnel.RouteSelectionDiagnosticResult) {
		if row.EventKind == "selection_return" {
			selectionResults <- row
		}
		if row.EventKind == "scoped_attempt_return" {
			releaseRead()
		}
		// Capture after original selection send/releaseRead; never delay release.
		select {
		case passiveTrace <- passiveDiagnostic{EventKind: row.EventKind, OutcomeStage: row.OutcomeStage,
			ErrorCode: row.ErrorCode, AdapterErrorKnown: row.AdapterErrorKnown, AdapterErrorCode: row.AdapterErrorCode,
			GuardStage: row.GuardStage, GuardPermitStage: row.GuardPermitStage,
			GuardCurrentKnown: row.GuardCurrentKnown, GuardCurrent: row.GuardCurrent, ReturnedConnection: row.ReturnedConnection,
			AttemptCount: row.AttemptCount, ConnectionClosedKnown: row.ConnectionClosedKnown, ConnectionClosed: row.ConnectionClosed}:
		default:
		}
	})
	t.Cleanup(restore)
	selectorEntered := make(chan struct{})
	tunnel.SetRouteResolutionSelector(func(resolution tunnel.RouteResolution) tunnel.RouteResolutionSelection {
		close(selectorEntered)
		select {
		case <-entered:
		case <-release:
		}
		result := selectInstalledRoutePlan(resolution)
		return result
	})
	finished := make(chan struct{})
	var warmBody []byte
	var warmErr error
	var warmScoped bool
	go func() {
		value, metadata, err := scopedApplyBoundaryExchange()
		warmBody, warmErr, warmScoped = value, err, metadata.RouteScopedExecution != nil
		close(finished)
	}()
	select {
	case <-selectorEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("real warm selector not entered")
	}
	armed.Store(true)
	pageDone := make(chan struct{})
	var page *appservice.RuntimeEnhancementTargetCachePageResult
	var pageErr error
	go func() {
		page, pageErr = f.service.ListRuntimeEnhancementTargetCachePage(context.Background(), appservice.RuntimeEnhancementTargetCachePageRequest{
			First: &appservice.RuntimeEnhancementTargetCachePageFirst{ProfileID: f.profile.ID, PageSize: 2},
		}, time.Now())
		close(pageDone)
	}()
	select {
	case <-pageDone:
	case <-time.After(2 * time.Second):
		releaseRead()
		t.Fatal("real cache-page read failed to settle")
	}
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("real original warm baseline failed to settle")
	}
	var rejected tunnel.RouteSelectionDiagnosticResult
	select {
	case rejected = <-selectionResults:
	default:
		t.Fatal("actual warm selection result missing")
	}
	if pageErr != nil || page == nil || len(page.Read.Entries) != 1 || !barrierUsed.Load() || sourceCalls.Load() != 1 {
		t.Fatal("genuine cache-page/source callback did not execute exactly once within original budget", pageErr, barrierUsed.Load(), sourceCalls.Load())
	}
	if rejected.Reason != "scoped_single_primary_selected" || rejected.PlanStage != "scoped_learning_read_accepted" || rejected.ApplyStage != "scoped_apply_applied" ||
		!rejected.SelectorScoped || !rejected.MetadataScoped || rejected.OriginalRetained || !warmScoped || warmErr != nil || sha256.Sum256(warmBody) != sha256.Sum256(socks.body) || socks.tcpConnects.Load() != 2 || session.retired.Load() {
		t.Fatal("real off-lock cache source read still blocked genuine hot selection", rejected, warmErr, len(warmBody), socks.tcpConnects.Load(), session.retired.Load())
	}
	// After the real read returns, a separate occurrence consumes actual cold
	// evidence normally. It does not retry the declined occurrence or its I/O.
	tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
	body, metadata, err = scopedTCPExchange(t, "scope.example")
	if err != nil || metadata.RouteScopedExecution == nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || socks.tcpConnects.Load() != 3 {
		t.Fatal("independent post-read genuine hot complete body", err, len(body), socks.tcpConnects.Load())
	}
	select {
	case selected := <-selectionResults:
		if selected.ApplyStage != "scoped_apply_applied" || selected.PlanStage != "scoped_learning_read_accepted" || selected.RankBasis == "original_rule_preferred" {
			t.Fatal("independent post-read hot selection did not consume genuine learning", selected)
		}
	default:
		t.Fatal("independent post-read hot diagnostic missing")
	}
	if ruleauthority.Read() != source || f.outer.Now() != "Inner" || f.inner.Now() != "local-proxy" {
		t.Fatal("read contention changed original source/manual selections")
	}
	// These are detached copies of the two already completed, genuine warm
	// whole dials above. No additional Current/source check or request is made.
	acceptedFinalGuards := 0
	for i := 0; i < cap(passiveTrace) && len(passiveTrace) != 0; i++ {
		row := <-passiveTrace
		drainedTrace = append(drainedTrace, row)
		if row.EventKind != "scoped_whole_dial_return" {
			continue
		}
		if row.OutcomeStage != "whole_returned_connection" || !row.ReturnedConnection || !row.GuardCurrentKnown || !row.GuardCurrent || row.GuardStage != "accepted" || row.GuardPermitStage != "" {
			t.Fatal("original successful whole-final guard was not copied without another validation", row)
		}
		acceptedFinalGuards++
	}
	if acceptedFinalGuards != 2 {
		t.Fatal("both original genuine warm whole-final returns must be observable", acceptedFinalGuards)
	}
}

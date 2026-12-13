package controlv1

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"google.golang.org/protobuf/proto"
)

// A deterministic trusted-reader seam, not evidence of an actual loaded TUN.
// Native collection/socket tests cover the independently retained native facts.
type scopedCompositionCatalogReader struct {
	capture appservice.RuntimeCatalogCapture
	err     error
	onRead  func()
}

func (r *scopedCompositionCatalogReader) ReadRuntimeRouteCatalog(ctx context.Context) (appservice.RuntimeCatalogCapture, error) {
	if err := ctx.Err(); err != nil {
		return appservice.RuntimeCatalogCapture{}, err
	}
	if r.onRead != nil {
		r.onRead()
	}
	return r.capture, r.err
}
func (r *scopedCompositionCatalogReader) ValidateRuntimeRouteCatalog(ctx context.Context, id string, p appservice.RuntimeCatalogPublication) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.err != nil {
		return r.err
	}
	if id != r.capture.CaptureID || p != r.capture.Publication {
		return appservice.ErrRuntimeCatalogSource
	}
	return nil
}

func TestScopedCompositionHookRunsOnlyAfterTrustedCatalogAndCanonicalOP133(t *testing.T) {
	service, profileID, base, executor := runtimeHostExecutorForTest(t)
	t.Cleanup(func() { _ = service.Close() })
	config, err := service.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profileID})
	if err != nil {
		t.Fatal(err)
	}
	version, err := stateVersionMessage(config.StateVersion)
	if err != nil {
		t.Fatal(err)
	}
	prepare := &contractv1.PrepareTunnelArtifactRequest{ProfileId: profileID, MinimumStateVersion: version, Target: contractv1.TunnelArtifactTarget_TUNNEL_ARTIFACT_TARGET_MIHOMO, HostExecutionCapability: tunnelArtifactHostExecutionCapabilityForTest()}
	if config.RoutingPolicy != nil && config.RoutingPolicy.PolicySHA256 != "" {
		prepare.ExpectedPolicySha256 = config.RoutingPolicy.PolicySHA256
	} else {
		// This unmigrated fixture still requires an artifact policy fence. False
		// proves the new scoped handoff does not require old global auto-routing.
		baselineOnly := false
		prepare.SmartRouting = &baselineOnly
	}
	artifactResponse := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(base, "scope-artifact", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_PrepareTunnelArtifact{PrepareTunnelArtifact: prepare}}))
	artifact := artifactResponse.GetExecute().GetPrepareTunnelArtifact()
	if artifact == nil {
		t.Fatalf("artifact not issued: %v", artifactResponse.GetError())
	}
	reader := &scopedCompositionCatalogReader{capture: appservice.RuntimeCatalogCapture{CaptureID: strings.Repeat("1", 32), Complete: true, RuleObjectCount: 1,
		Publication: appservice.RuntimeCatalogPublication{OwnerEpoch: "rm1:" + strings.Repeat("a", 32) + ":1", ArtifactSHA256: "sha256:" + artifact.GetConfigHash(), NativeEpoch: 1, RuleRevision: "sha256:" + strings.Repeat("b", 64), ProxyRevision: "sha256:" + strings.Repeat("c", 64)},
		Rules:       []appservice.RuntimeCatalogNativeRule{{RuleSpace: "main", RuleIndex: 0, RuleFingerprint: "sha256:" + strings.Repeat("d", 64), ResolutionKind: routing.RuleResolutionProfileFallback, OriginalAdapter: "AUTO", AdapterKind: "Selector", AdapterIsGroup: true, Disposition: routing.RouteCatalogRoute, Dependencies: []routing.RouteCatalogDependency{}}}}}
	executor.RuntimeCatalogReader = reader
	invocations := 0
	preAdmissions, reads := 0, 0
	executor.BeforeScopedEnhancementCatalogAdmission = func(ctx context.Context, got *appservice.Service) error {
		if got != service || ctx.Err() != nil {
			t.Fatal("pre-admission flush lost trusted service/context")
		}
		preAdmissions++
		return nil
	}
	reader.onRead = func() {
		reads++
		if preAdmissions == 0 {
			t.Fatal("native catalog replaced old lease before outcome flush")
		}
	}
	hookFailure := errors.New("native atomic publish unavailable")
	executor.RefreshScopedEnhancements = func(ctx context.Context, gotService *appservice.Service, got appservice.RuntimeEnhancementExecutionCollectionRequest, result appservice.RuntimeRoutePlanSnapshotResult) error {
		invocations++
		parsed, err := routing.ParseCanonicalRoutePlanSnapshot(result.CanonicalPayload)
		if ctx.Err() != nil || gotService != service || got.ProfileID != profileID || result.ProfileID != profileID || result.SourceStateVersion != got.ExpectedStateVersion || got.ExpectedConfigurationRevision != config.ConfigurationRevision || got.NetworkContext == nil || got.NetworkContext.AndroidNetworkGeneration != 7 || parsed.ContentSHA256 != result.Snapshot.ContentSHA256 || err != nil || result.Snapshot.CatalogExecution == nil || got.CatalogIdentitySHA256 != result.Snapshot.CatalogExecution.CatalogIdentitySHA256 || !result.Snapshot.DefaultEntryAbsent {
			t.Fatal("hook ran without validated exact catalog/canonical response")
		}
		return hookFailure
	}
	request := &contractv1.BuildRoutePlanSnapshotRequest{ArtifactSha256: reader.capture.Publication.ArtifactSHA256, Context: &contractv1.RuntimePathPlanningContext{ProfileId: profileID, ExpectedStateVersion: version, NetworkContext: &contractv1.RuntimeNetworkContextSnapshot{AndroidNetworkGeneration: 7, Revision: 3, Transport: contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_WIFI, Ipv4Available: true, DnsEpoch: 3, RouteEpoch: 3}}}
	envelope := coreReadEnvelopeForTest(base, "scope-build", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_BuildRoutePlanSnapshot{BuildRoutePlanSnapshot: request}})
	failed := executeEnvelopeForTest(t, executor, envelope)
	if failed.GetError() == nil || failed.GetExecute() != nil || invocations != 1 || preAdmissions != 1 {
		t.Fatalf("publish failure returned success or hook absent: %v calls=%d", failed, invocations)
	}
	// A retry reads a fresh committed version and re-admits source; it does not
	// reuse the caller's old version merely to make publication succeed.
	config, err = service.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profileID})
	if err != nil {
		t.Fatal(err)
	}
	request.Context.ExpectedStateVersion, err = stateVersionMessage(config.StateVersion)
	if err != nil {
		t.Fatal(err)
	}
	executor.RefreshScopedEnhancements = func(context.Context, *appservice.Service, appservice.RuntimeEnhancementExecutionCollectionRequest, appservice.RuntimeRoutePlanSnapshotResult) error {
		invocations++
		return nil
	}
	ok := executeEnvelopeForTest(t, executor, envelope)
	if ok.GetError() != nil || ok.GetExecute().GetBuildRoutePlanSnapshot() == nil || invocations != 2 || preAdmissions != 2 {
		t.Fatalf("valid hook retry failed: %v calls=%d", ok, invocations)
	}
	// Invalid external fences and unavailable native source cannot reach the
	// installer. This includes stale versions, not just malformed protobuf.
	request.Context.ExpectedStateVersion = proto.Clone(request.Context.ExpectedStateVersion).(*contractv1.StateVersion)
	request.Context.ExpectedStateVersion.Generation += 99
	if failure := executeEnvelopeForTest(t, executor, envelope); failure.GetError() == nil || invocations != 2 {
		t.Fatal("stale caller reached scoped publication")
	}
	config, _ = service.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profileID})
	request.Context.ExpectedStateVersion, _ = stateVersionMessage(config.StateVersion)
	reader.err = appservice.ErrRuntimeCatalogSource
	if failure := executeEnvelopeForTest(t, executor, envelope); failure.GetError() == nil || invocations != 2 {
		t.Fatal("unavailable native capture reached scoped publication")
	}
	reader.err = nil
	request.ArtifactSha256 = "sha256:" + strings.Repeat("f", 64)
	if failure := executeEnvelopeForTest(t, executor, envelope); failure.GetError() == nil || invocations != 2 {
		t.Fatal("artifact mismatch reached scoped publication")
	}
	// A failed trusted flush must not re-admit source or return a successful
	// canonical snapshot. No external envelope can choose the flush function.
	beforeReads := reads
	request.ArtifactSha256 = reader.capture.Publication.ArtifactSHA256
	executor.BeforeScopedEnhancementCatalogAdmission = func(context.Context, *appservice.Service) error {
		return errors.New("current outcome queue unavailable")
	}
	if failure := executeEnvelopeForTest(t, executor, envelope); failure.GetError() == nil || failure.GetExecute() != nil || reads != beforeReads || invocations != 2 {
		t.Fatal("failed outcome flush replaced source or published success")
	}
}

func TestScopedCompositionHookCannotBeSelectedBySnapshotWithoutNativePort(t *testing.T) {
	service, profileID, base, executor := runtimeHostExecutorForTest(t)
	t.Cleanup(func() { _ = service.Close() })
	config, err := service.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profileID})
	if err != nil {
		t.Fatal(err)
	}
	version, _ := stateVersionMessage(config.StateVersion)
	called := false
	preCalled := false
	executor.BeforeScopedEnhancementCatalogAdmission = func(context.Context, *appservice.Service) error {
		preCalled = true
		return nil
	}
	executor.RefreshScopedEnhancements = func(context.Context, *appservice.Service, appservice.RuntimeEnhancementExecutionCollectionRequest, appservice.RuntimeRoutePlanSnapshotResult) error {
		called = true
		return nil
	}
	request := &contractv1.BuildRoutePlanSnapshotRequest{ArtifactSha256: "sha256:" + strings.Repeat("b", 64), Context: &contractv1.RuntimePathPlanningContext{ProfileId: profileID, ExpectedStateVersion: version, NetworkContext: &contractv1.RuntimeNetworkContextSnapshot{AndroidNetworkGeneration: 7, Revision: 3, Transport: contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_WIFI, Ipv4Available: true, DnsEpoch: 3, RouteEpoch: 3}}}
	response := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(base, "scope-no-native", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_BuildRoutePlanSnapshot{BuildRoutePlanSnapshot: request}}))
	if response.GetError() != nil || response.GetExecute().GetBuildRoutePlanSnapshot() == nil || called || preCalled {
		t.Fatal("non-native snapshot selected execution hook")
	}
}

func TestScopedCompositionDurableEvidenceVersionAdvanceRequiresFreshCallerCASBeforeNativeRead(t *testing.T) {
	testScopedCompositionVersionAdvance(t, false, nil)
}

func TestScopedCompositionVersionAdvanceBetweenBuildAndRefreshRequiresNewCAS(t *testing.T) {
	testScopedCompositionVersionAdvance(t, true, nil)
}

func TestScopedCompositionConcurrentCommitDoesNotMaskRefreshFailures(t *testing.T) {
	t.Run("authority", func(t *testing.T) {
		testScopedCompositionVersionAdvance(t, true, appservice.ErrRuntimeEnhancementExecution)
	})
	t.Run("learning", func(t *testing.T) {
		testScopedCompositionVersionAdvance(t, true, appservice.ErrRuntimeEnhancementTargetLearning)
	})
}

func testScopedCompositionVersionAdvance(t *testing.T, duringRefresh bool, refreshFailure error) {
	t.Helper()
	f := newEnhancementControlFixture(t, false)
	config, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	version, _ := stateVersionMessage(config.StateVersion)
	q := &contractv1.BuildRoutePlanSnapshotRequest{ArtifactSha256: f.reader.catalog.Publication.ArtifactSHA256,
		Context: &contractv1.RuntimePathPlanningContext{ProfileId: f.profile, ExpectedStateVersion: version,
			NetworkContext: &contractv1.RuntimeNetworkContextSnapshot{AndroidNetworkGeneration: 7, Revision: 3, Transport: contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_WIFI, Ipv4Available: true, DnsEpoch: 3, RouteEpoch: 3}}}
	originalVersion := proto.Clone(q.Context.ExpectedStateVersion)
	flushed, installed := false, 0
	advance := func(ctx context.Context, svc *appservice.Service) error {
		if flushed {
			return nil
		}
		read, err := svc.ReadRuntimeEnhancementTargetCache(ctx, appservice.RuntimeEnhancementTargetCacheRequest{ProfileID: f.profile, NowUnixMS: time.Now().UnixMilli()})
		if err != nil {
			return err
		}
		// A real cache-only Core transaction is a deterministic surrogate for a
		// flush persisting new facts, not a fabricated native receipt or clock.
		clear := &contractv1.ClearRuntimeEnhancementTargetCacheRequest{ProfileId: f.profile, ExpectedCacheRevision: read.CacheRevision, Scope: &contractv1.ClearRuntimeEnhancementTargetCacheRequest_All{All: &contractv1.ClearAllEnhancementTargetCache{}}}
		r := executeEnvelopeForTest(t, f.e, runtimeMutationEnvelopeForTest(t, time.Now(), "pre-admission-cache", contractv1.Operation_OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE, clear, 863300))
		if r.GetError() != nil || r.GetExecute().GetClearRuntimeEnhancementTargetCache() == nil {
			t.Fatal("real cache-only transaction failed", r)
		}
		flushed = true
		return nil
	}
	if !duringRefresh {
		f.e.BeforeScopedEnhancementCatalogAdmission = advance
	}
	f.e.RefreshScopedEnhancements = func(ctx context.Context, svc *appservice.Service, req appservice.RuntimeEnhancementExecutionCollectionRequest, _ appservice.RuntimeRoutePlanSnapshotResult) error {
		if duringRefresh {
			// Interleave a real commit after the planner returned its own version
			// and before the controller acquires the collection preparation lock.
			if err := advance(ctx, svc); err != nil {
				return err
			}
			if refreshFailure != nil {
				return refreshFailure
			}
			collection, err := svc.PrepareRuntimeEnhancementExecutionCollection(ctx, req)
			if err != nil {
				return err
			}
			if collection == nil || collection.Binding().SourceStateVersion != req.ExpectedStateVersion {
				t.Fatal("Core silently updated a stale collection request")
			}
		}
		installed++
		return nil
	}
	beforeReads := f.reader.catalogReads
	envelope := coreReadEnvelopeForTest(time.Now(), "durable-preflush-build", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_BuildRoutePlanSnapshot{BuildRoutePlanSnapshot: q}})
	r := executeEnvelopeForTest(t, f.e, envelope)
	failure := r.GetError()
	fields := failure.GetFieldViolations()
	if refreshFailure != nil {
		if !flushed || installed != 0 || r.GetExecute() != nil || failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_INTERNAL ||
			failure.GetRetryable() || len(fields) != 0 {
			t.Fatal("an unrelated commit masked a genuine scoped failure", r)
		}
		return
	}
	if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_CONFLICT || failure.GetOrigin() != contractv1.ErrorOrigin_ERROR_ORIGIN_CORE ||
		failure.GetRetryable() || len(fields) != 1 || fields[0].GetField() != "build_route_plan_snapshot.context.expected_state_version" ||
		r.GetExecute() != nil || !flushed || (!duringRefresh && f.reader.catalogReads != beforeReads) ||
		installed != 0 || !proto.Equal(q.Context.ExpectedStateVersion, originalVersion) {
		t.Fatal("OP133 did not require a fresh caller CAS after a scoped commit", r)
	}
	fresh, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil || fresh.StateVersion.Generation <= config.StateVersion.Generation || fresh.ConfigurationRevision != config.ConfigurationRevision {
		t.Fatal("cache-only transition did not preserve configuration while advancing evidence version", fresh, err)
	}
	q.Context.ExpectedStateVersion, _ = stateVersionMessage(fresh.StateVersion)
	r = executeEnvelopeForTest(t, f.e, envelope)
	if r.GetError() != nil || r.GetExecute().GetBuildRoutePlanSnapshot() == nil || installed != 1 {
		t.Fatal("explicit freshly read caller could not publish current source", r)
	}
}

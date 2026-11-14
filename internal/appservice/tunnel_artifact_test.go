package appservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestPrepareTunnelArtifactIsPureAgainstLiveFileStore(t *testing.T) {
	content := readTunnelArtifactFixture(t)
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	backend := &tunnelArtifactCountingBackend{snapshotBackend: store.backend}
	store.backend = backend
	svc := newServiceWithStore(store)
	profile := saveTunnelArtifactProfile(t, svc, content)

	store.mu.Lock()
	err = store.mutateAndSaveLocked(func() {
		store.state.RuleOverlays[profile.ID] = tunnelArtifactOverlays(profile.ID, "pure-snapshot.example")
	})
	store.mu.Unlock()
	artifactSnapshotScope(t, svc, profile.ID, "org.netpilot.pure.snapshot", 996001)
	store.mu.Lock()
	beforeState := cloneStateFile(store.state)
	beforeVersion := store.versionLocked()
	beforeSnapshot := append([]byte(nil), store.committedSnapshot...)
	backend.commits.Store(0)
	store.mu.Unlock()
	if err != nil {
		t.Fatalf("seed runtime state: %v", err)
	}

	smartRouting := true
	result, err := svc.PrepareTunnelArtifact(context.Background(), model.PrepareTunnelArtifactRequest{
		ProfileID:               profile.ID,
		MinimumStateVersion:     beforeVersion,
		Target:                  model.TunnelArtifactTargetMihomo,
		HostExecutionCapability: testTunnelArtifactHostExecutionCapability(),
		SmartRouting:            &smartRouting,
		ClashAPI: &model.ClashAPI{
			Enabled:            true,
			ExternalController: "127.0.0.1:19090",
			Secret:             "artifact-secret",
		},
	})
	if err != nil {
		t.Fatalf("PrepareTunnelArtifact: %v", err)
	}
	if result.ProfileID != profile.ID ||
		result.SourceStateVersion != beforeVersion ||
		result.Target != model.TunnelArtifactTargetMihomo ||
		result.ConfigYAML == "" ||
		result.ConfigHash == "" {
		t.Fatalf("artifact result = %#v", result)
	}
	wantDigest := sha256.Sum256([]byte(result.ConfigYAML))
	wantHash := hex.EncodeToString(wantDigest[:])
	if result.ConfigHash != wantHash || len(result.ConfigHash) != sha256.Size*2 {
		t.Fatalf("artifact hash = %q, want full SHA-256 %q", result.ConfigHash, wantHash)
	}
	for _, want := range []string{"org.netpilot.pure.snapshot", "127.0.0.1:19090", "artifact-secret"} {
		if !strings.Contains(result.ConfigYAML, want) {
			t.Fatalf("artifact config omitted %q:\n%s", want, result.ConfigYAML)
		}
	}
	artifactSnapshotAssertBytes(t, result.ConfigYAML, result.ConfigHash, content, "org.netpilot.pure.snapshot")
	if !reflect.DeepEqual(store.state.RuleOverlays[profile.ID], tunnelArtifactOverlays(profile.ID, "pure-snapshot.example")) {
		t.Fatal("read discarded original explicit fixed instruction data")
	}
	if len(result.RuntimeRulesApplied) != 0 {
		t.Fatalf("applied runtime rules = %#v, want no original-rule rewrite", result.RuntimeRulesApplied)
	}
	summary := result.ExecutionSummary
	if summary == nil || summary.TunExecutionMode != model.TunnelArtifactTunExecutionModeHostExternalFD ||
		summary.ConfigTunEnabled || summary.ConfigAutoRouteEnabled ||
		summary.ConfigStrictRouteEnabled ||
		summary.ConfigRouteAutoDetectInterfaceEnabled ||
		!summary.HostAutoRouteEnabled || !summary.HostStrictRouteEnabled ||
		!summary.DNSHijackEnabled || summary.TunStack != "system" ||
		summary.TunMTU != 9000 || summary.RouteRuleCount != 3 ||
		summary.ProxyCount != 2 || summary.ProxyGroupCount != 2 ||
		summary.FirstMatchRuleTarget != "SELECT" {
		t.Fatalf("typed execution summary = %#v", summary)
	}

	store.mu.Lock()
	afterState := cloneStateFile(store.state)
	afterVersion := store.versionLocked()
	afterSnapshot := append([]byte(nil), store.committedSnapshot...)
	store.mu.Unlock()
	if !reflect.DeepEqual(afterState, beforeState) {
		t.Fatalf("PrepareTunnelArtifact changed live state\n got: %#v\nwant: %#v", afterState, beforeState)
	}
	if afterVersion != beforeVersion {
		t.Fatalf("PrepareTunnelArtifact version = %#v, want unchanged %#v", afterVersion, beforeVersion)
	}
	if !reflect.DeepEqual(afterSnapshot, beforeSnapshot) {
		t.Fatal("PrepareTunnelArtifact changed committed file snapshot")
	}
	if commits := backend.commits.Load(); commits != 0 {
		t.Fatalf("PrepareTunnelArtifact performed %d real snapshot commits, want 0", commits)
	}
}

func TestPrepareTunnelArtifactUsesAuthoritativePolicyHashFenceAfterAdoption(t *testing.T) {
	service, profileID := adoptedRoutingPolicyServiceForTest(t)
	store := service.stateStore()
	store.mu.Lock()
	version := store.version
	bundle := model.CloneRoutingPolicyBundle(store.state.RoutingPolicy[profileID])
	store.mu.Unlock()

	result, err := service.PrepareTunnelArtifact(context.Background(), model.PrepareTunnelArtifactRequest{
		ProfileID:               profileID,
		MinimumStateVersion:     version,
		Target:                  model.TunnelArtifactTargetMihomo,
		ExpectedPolicySHA256:    bundle.PolicySHA256,
		HostExecutionCapability: testTunnelArtifactHostExecutionCapability(),
	})
	if err != nil {
		t.Fatalf("prepare authoritative artifact: %v", err)
	}
	if result.RoutingPolicyEvidence == nil ||
		result.RoutingPolicyEvidence.PolicySHA256 != bundle.PolicySHA256 ||
		result.RoutingPolicyEvidence.ProfileContentSHA256 != bundle.ResolvedProfileContentSHA256 ||
		result.RoutingPolicyEvidence.DynamicRulesEnabled == nil ||
		*result.RoutingPolicyEvidence.DynamicRulesEnabled != *bundle.DynamicRulesEnabled {
		t.Fatalf("artifact policy evidence = %#v, want bundle %#v", result.RoutingPolicyEvidence, bundle)
	}

	stale := model.PrepareTunnelArtifactRequest{
		ProfileID:               profileID,
		MinimumStateVersion:     version,
		Target:                  model.TunnelArtifactTargetMihomo,
		ExpectedPolicySHA256:    "sha256:" + strings.Repeat("f", 64),
		HostExecutionCapability: testTunnelArtifactHostExecutionCapability(),
	}
	if _, err := service.PrepareTunnelArtifact(context.Background(), stale); !errors.Is(err, ErrTunnelArtifactPolicyConflict) {
		t.Fatalf("stale policy fence error = %v", err)
	}
	legacySmartRouting := true
	stale.ExpectedPolicySHA256 = ""
	stale.SmartRouting = &legacySmartRouting
	if _, err := service.PrepareTunnelArtifact(context.Background(), stale); !errors.Is(err, ErrTunnelArtifactPolicyFenceInvalid) {
		t.Fatalf("legacy bool after adoption error = %v", err)
	}
}

func TestPrepareTunnelArtifactReturnsNewestCoveringVersion(t *testing.T) {
	svc := New()
	profile := saveTunnelArtifactProfile(t, svc, readTunnelArtifactFixture(t))
	minimum := tunnelArtifactVersion(t, svc)

	store := svc.stateStore()
	store.mu.Lock()
	err := store.mutateAndSaveLocked(func() {
		store.state.RuleOverlays[profile.ID] = tunnelArtifactOverlays(profile.ID, "newest.example")
	})
	store.mu.Unlock()
	artifactSnapshotScope(t, svc, profile.ID, "org.netpilot.newest.snapshot", 996002)
	store.mu.Lock()
	current := store.versionLocked()
	store.mu.Unlock()
	if err != nil {
		t.Fatalf("advance runtime state: %v", err)
	}
	if current.Generation <= minimum.Generation {
		t.Fatalf("current version %#v did not advance past %#v", current, minimum)
	}

	result := prepareTunnelArtifactForTest(t, svc, profile.ID, minimum)
	if result.SourceStateVersion != current {
		t.Fatalf("source version = %#v, want newest covering version %#v", result.SourceStateVersion, current)
	}
	artifactSnapshotAssertBytes(t, result.ConfigYAML, result.ConfigHash, readTunnelArtifactFixture(t), "org.netpilot.newest.snapshot")
	if !strings.Contains(result.ConfigYAML, "org.netpilot.newest.snapshot") {
		t.Fatalf("artifact did not use newest runtime state:\n%s", result.ConfigYAML)
	}
}

func TestPrepareTunnelArtifactDoesNotMislabelPendingRuntimeBatch(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	backend := &tunnelArtifactCountingBackend{snapshotBackend: store.backend}
	store.backend = backend
	svc := newServiceWithStore(store)
	profile := saveTunnelArtifactProfile(t, svc, readTunnelArtifactFixture(t))

	artifactSnapshotScope(t, svc, profile.ID, "org.netpilot.durable.baseline", 996003)
	store.mu.Lock()
	err = store.mutateAndSaveLocked(func() {
		store.state.RuleOverlays[profile.ID] = tunnelArtifactOverlays(profile.ID, "durable-baseline.example")
	})
	if err == nil {
		err = store.mutateAndSaveRuntimeLocked(func() {
			store.state.Observations[profile.ID] = storedRuntimeObservationsForTest(
				profile.ID, store.version, []model.RuntimeObservation{{ID: "pending-artifact"}},
			)
		})
	}
	if err == nil && store.runtimeSavePending {
		// Stage divergent desired state independently of the telemetry callback
		// to exercise the artifact reader's committed-version guarantee.
		store.setPendingBaselineBusinessLocked(cloneStateFile(store.state), false)
		setTunnelArtifactOverlayValue(store, profile.ID, "pending-runtime.example")
		store.state.AppVpnScopes[profile.ID] = model.AppVpnScope{Mode: model.AppVpnScopeInclude, PackageNames: []string{"org.netpilot.pending.runtime"}}
	}
	version := store.versionLocked()
	pending := store.runtimeSavePending
	backend.commits.Store(0)
	store.mu.Unlock()
	if err != nil {
		t.Fatalf("seed pending runtime batch: %v", err)
	}
	if !pending {
		t.Fatal("runtime update committed immediately; test requires a pending batch")
	}
	t.Cleanup(func() {
		store.mu.Lock()
		if store.runtimeSaveTimer != nil {
			store.runtimeSaveTimer.Stop()
			store.runtimeSaveTimer = nil
		}
		store.runtimeSavePending = false
		store.runtimeSaveBaseline = nil
		store.runtimeSaveBaselineSharedBusiness = false
		store.mu.Unlock()
	})

	result := prepareTunnelArtifactForTest(t, svc, profile.ID, version)
	if result.SourceStateVersion != version {
		t.Fatalf("source version = %#v, want durable version %#v", result.SourceStateVersion, version)
	}
	artifactSnapshotAssertBytes(t, result.ConfigYAML, result.ConfigHash, readTunnelArtifactFixture(t), "org.netpilot.durable.baseline")
	if !strings.Contains(result.ConfigYAML, "org.netpilot.durable.baseline") ||
		strings.Contains(result.ConfigYAML, "org.netpilot.pending.runtime") {
		t.Fatalf("artifact mislabeled pending state as durable version %#v:\n%s", version, result.ConfigYAML)
	}
	if commits := backend.commits.Load(); commits != 0 {
		t.Fatalf("PrepareTunnelArtifact flushed pending batch with %d commits", commits)
	}
}

func TestPrepareTunnelArtifactRejectsUnorderedAndFutureMinimums(t *testing.T) {
	svc := New()
	profile := saveTunnelArtifactProfile(t, svc, readTunnelArtifactFixture(t))
	current := tunnelArtifactVersion(t, svc)

	mismatch := current
	if strings.HasSuffix(mismatch.Lineage, "0") {
		mismatch.Lineage = strings.TrimSuffix(mismatch.Lineage, "0") + "1"
	} else {
		mismatch.Lineage = mismatch.Lineage[:len(mismatch.Lineage)-1] + "0"
	}
	_, err := svc.PrepareTunnelArtifact(context.Background(), model.PrepareTunnelArtifactRequest{
		ProfileID:               profile.ID,
		MinimumStateVersion:     mismatch,
		Target:                  model.TunnelArtifactTargetMihomo,
		HostExecutionCapability: testTunnelArtifactHostExecutionCapability(),
		SmartRouting:            legacySmartRoutingForTunnelArtifactTest(),
	})
	if !errors.Is(err, ErrPrepareTunnelArtifactLineageMismatch) {
		t.Fatalf("lineage mismatch error = %v", err)
	}
	var mismatchError *PrepareTunnelArtifactLineageMismatchError
	if !errors.As(err, &mismatchError) || mismatchError.Minimum != mismatch || mismatchError.Current != current {
		t.Fatalf("typed lineage mismatch = %#v, want minimum/current details", mismatchError)
	}
	if retryable, ok := err.(interface{ Retryable() bool }); ok && retryable.Retryable() {
		t.Fatalf("lineage mismatch must not be retryable: %v", err)
	}

	future := current
	future.Generation++
	_, err = svc.PrepareTunnelArtifact(context.Background(), model.PrepareTunnelArtifactRequest{
		ProfileID:               profile.ID,
		MinimumStateVersion:     future,
		Target:                  model.TunnelArtifactTargetMihomo,
		HostExecutionCapability: testTunnelArtifactHostExecutionCapability(),
		SmartRouting:            legacySmartRoutingForTunnelArtifactTest(),
	})
	if !errors.Is(err, ErrPrepareTunnelArtifactMinimumTooNew) {
		t.Fatalf("future minimum error = %v", err)
	}
	var futureError *PrepareTunnelArtifactMinimumTooNewError
	if !errors.As(err, &futureError) || futureError.Minimum != future || futureError.Current != current {
		t.Fatalf("typed future minimum = %#v, want minimum/current details", futureError)
	}
	if !futureError.Retryable() {
		t.Fatalf("future minimum must be retryable: %v", futureError)
	}
}

func TestPrepareTunnelArtifactClassifiesCompileFailureAndPreservesContext(t *testing.T) {
	svc := New()
	profile := saveTunnelArtifactProfile(t, svc, readTunnelArtifactFixture(t))
	store := svc.stateStore()
	store.mu.Lock()
	err := store.mutateAndSaveLocked(func() {
		stored := store.state.Profiles[profile.ID]
		stored.Content = "proxies: ["
		store.state.Profiles[profile.ID] = stored
	})
	version := store.versionLocked()
	store.mu.Unlock()
	if err != nil {
		t.Fatalf("seed invalid stored config: %v", err)
	}

	_, err = svc.PrepareTunnelArtifact(context.Background(), model.PrepareTunnelArtifactRequest{
		ProfileID:               profile.ID,
		MinimumStateVersion:     version,
		Target:                  model.TunnelArtifactTargetMihomo,
		HostExecutionCapability: testTunnelArtifactHostExecutionCapability(),
		SmartRouting:            legacySmartRoutingForTunnelArtifactTest(),
	})
	if !errors.Is(err, ErrPrepareTunnelArtifactCompile) {
		t.Fatalf("compile failure = %v, want typed compile sentinel", err)
	}
	var compileError *PrepareTunnelArtifactCompileError
	if !errors.As(err, &compileError) || compileError.Cause == nil {
		t.Fatalf("typed compile failure = %#v", compileError)
	}
	if retryable, ok := err.(interface{ Retryable() bool }); ok && retryable.Retryable() {
		t.Fatalf("compile failure must not be retryable: %v", err)
	}

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = svc.PrepareTunnelArtifact(canceled, model.PrepareTunnelArtifactRequest{
		ProfileID:               profile.ID,
		MinimumStateVersion:     version,
		Target:                  model.TunnelArtifactTargetMihomo,
		HostExecutionCapability: testTunnelArtifactHostExecutionCapability(),
	})
	if !errors.Is(err, context.Canceled) || errors.Is(err, ErrPrepareTunnelArtifactCompile) {
		t.Fatalf("canceled PrepareTunnelArtifact error = %v", err)
	}
}

func TestPrepareTunnelArtifactDoesNotExecuteOrBlockOnDecisionCache(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	backend := &tunnelArtifactCountingBackend{snapshotBackend: store.backend}
	store.backend = backend
	svc := newServiceWithStore(store)
	profile := saveTunnelArtifactProfile(t, svc, readTunnelArtifactFixture(t))
	cutoff := time.Unix(1_700_000_000, 0)
	seedExpiryStateForTest(t, store, profile.ID, cutoff.Unix())
	beforeState := stateSnapshotForTest(store)
	beforeVersion := stateVersionForExpiryTest(store)
	backend.commits.Store(0)

	req := model.PrepareTunnelArtifactRequest{
		ProfileID:               profile.ID,
		MinimumStateVersion:     beforeVersion,
		Target:                  model.TunnelArtifactTargetMihomo,
		HostExecutionCapability: testTunnelArtifactHostExecutionCapability(),
		SmartRouting:            legacySmartRoutingForTunnelArtifactTest(),
	}
	result, err := svc.prepareTunnelArtifactAt(context.Background(), req, cutoff)
	if err != nil {
		t.Fatalf("prepare with learning cache: %v", err)
	}
	if result.SourceStateVersion != beforeVersion || result.ValidUntilUnixSeconds != 0 ||
		strings.Contains(result.ConfigYAML, "expired.example") ||
		strings.Contains(result.ConfigYAML, "future.example") {
		t.Fatalf("learning cache leaked into executable artifact: %#v\n%s", result, result.ConfigYAML)
	}
	assertStoreStateForTest(t, store, beforeState)
	if got := stateVersionForExpiryTest(store); got != beforeVersion {
		t.Fatalf("prepare StateVersion = %#v, want unchanged %#v", got, beforeVersion)
	}
	if commits := backend.commits.Load(); commits != 0 {
		t.Fatalf("prepare committed %d snapshots, want 0", commits)
	}
}

func TestPrepareTunnelArtifactIsDeterministicForStateVersionAndCutoff(t *testing.T) {
	svc := New()
	profile := saveTunnelArtifactProfile(t, svc, readTunnelArtifactFixture(t))
	cutoff := time.Unix(1_700_000_000, 0)
	store := svc.stateStore()
	store.mu.Lock()
	err := store.mutateAndSaveLocked(func() {
		store.state.DecisionCache[profile.ID] = []model.DecisionCache{{
			ID:           "deterministic-cache",
			ProfileID:    profile.ID,
			MatchKind:    "DOMAIN",
			MatchValue:   "deterministic.example",
			SelectedPath: model.PathRef{Type: "direct"},
			Reason:       "fixed snapshot evidence",
			ExpiresAt:    cutoff.Unix() + 120,
		}}
	})
	version := store.versionLocked()
	beforeState := cloneStateFile(store.state)
	store.mu.Unlock()
	if err != nil {
		t.Fatalf("seed deterministic cache: %v", err)
	}

	req := model.PrepareTunnelArtifactRequest{
		ProfileID:               profile.ID,
		MinimumStateVersion:     version,
		Target:                  model.TunnelArtifactTargetMihomo,
		HostExecutionCapability: testTunnelArtifactHostExecutionCapability(),
		SmartRouting:            legacySmartRoutingForTunnelArtifactTest(),
	}
	first, err := svc.prepareTunnelArtifactAt(context.Background(), req, cutoff)
	if err != nil {
		t.Fatalf("first deterministic prepare: %v", err)
	}
	second, err := svc.prepareTunnelArtifactAt(context.Background(), req, cutoff)
	if err != nil {
		t.Fatalf("second deterministic prepare: %v", err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("same version and cutoff produced different artifacts\nfirst: %#v\nsecond: %#v", first, second)
	}
	if first.ValidUntilUnixSeconds != 0 ||
		strings.Contains(first.ConfigYAML, "deterministic.example") {
		t.Fatalf("deterministic deadline evidence = %#v", first)
	}
	store.mu.Lock()
	afterState := cloneStateFile(store.state)
	afterVersion := store.versionLocked()
	store.mu.Unlock()
	if !reflect.DeepEqual(afterState, beforeState) || afterVersion != version {
		t.Fatalf("deterministic prepare mutated state or version: version %#v -> %#v", version, afterVersion)
	}
}

func TestPreviewProfileArtifactBoundDraftInheritsOneSnapshotWithoutMutation(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	backend := &tunnelArtifactCountingBackend{snapshotBackend: store.backend}
	store.backend = backend
	svc := newServiceWithStore(store)
	baseContent := readTunnelArtifactFixture(t)
	profile := saveTunnelArtifactProfile(t, svc, baseContent)
	evaluation := time.Unix(1_700_000_000, 0)

	store.mu.Lock()
	metricVersion := store.versionLocked()
	err = store.mutateAndSaveLocked(func() {
		store.state.RuleOverlays[profile.ID] = tunnelArtifactOverlays(
			profile.ID,
			"bound-draft-overlay.example",
		)
		store.state.DecisionCache[profile.ID] = []model.DecisionCache{{
			ID:           "bound-draft-cache",
			ProfileID:    profile.ID,
			MatchKind:    "DOMAIN",
			MatchValue:   "bound-draft-cache.example",
			SelectedPath: model.PathRef{Type: "direct"},
			Reason:       "same snapshot cache",
			ExpiresAt:    evaluation.Unix() + 120,
		}}
		store.state.MetricSamples[profile.ID] = storedMetricSamplesForTest(
			profile.ID,
			metricVersion,
			[]model.MetricSample{{
				ID:         "untouched-preview-metric",
				MatchKind:  "DOMAIN",
				MatchValue: "metric.example",
				Path:       model.PathRef{Type: "direct"},
				Success:    true,
				RecordedAt: evaluation.Unix() - 1,
			}},
		)
	})
	store.mu.Unlock()
	artifactSnapshotScope(t, svc, profile.ID, "org.netpilot.bound.draft", 996004)
	store.mu.Lock()
	beforeVersion := store.versionLocked()
	beforeState := cloneStateFile(store.state)
	beforeSnapshot := append([]byte(nil), store.committedSnapshot...)
	backend.commits.Store(0)
	store.mu.Unlock()
	if err != nil {
		t.Fatalf("seed bound draft runtime snapshot: %v", err)
	}

	draftContent := baseContent + "\n# unsaved bound draft\n"
	descriptor := model.ProfileContentDescriptor{
		ContentSizeBytes: uint64(len([]byte(draftContent))),
		ContentSHA256:    canonicalProfileContentBytesSHA256([]byte(draftContent)),
	}
	baseProfileID := profile.ID
	expectedBaseHash := profile.ContentSHA256
	smartRouting := true
	result, err := svc.previewProfileArtifactAt(
		context.Background(),
		model.PreviewProfileArtifactRequest{
			SourceName:                       "bound-draft.yaml",
			ContentDescriptor:                descriptor,
			Content:                          draftContent,
			BaseProfileID:                    &baseProfileID,
			ExpectedBaseProfileContentSHA256: &expectedBaseHash,
			MinimumStateVersion:              beforeVersion,
			Target:                           model.TunnelArtifactTargetMihomo,
			SmartRouting:                     &smartRouting,
			HostExecutionCapability:          testTunnelArtifactHostExecutionCapability(),
		},
		evaluation,
	)
	if err != nil {
		t.Fatalf("PreviewProfileArtifact bound draft: %v", err)
	}
	if result.ContentDescriptor != descriptor ||
		result.BaseProfileID == nil ||
		*result.BaseProfileID != profile.ID ||
		result.SourceStateVersion != beforeVersion ||
		result.ValidUntilUnixSeconds != 0 {
		t.Fatalf("bound draft preview evidence = %#v", result)
	}
	artifactSnapshotAssertBytes(t, result.ConfigYAML, result.ConfigHash, draftContent, "org.netpilot.bound.draft")
	if !strings.Contains(result.ConfigYAML, "org.netpilot.bound.draft") ||
		strings.Contains(result.ConfigYAML, "bound-draft-cache.example") {
		t.Fatalf("bound draft preview projected the wrong runtime state:\n%s", result.ConfigYAML)
	}
	sources := make(map[string]bool)
	for _, rule := range result.RuntimeRulesApplied {
		sources[rule.Source] = true
	}
	if sources["fixed_overlay"] || sources["decision_cache"] {
		// Explicit post-match fixed controls remain in the captured source;
		// no cached/global or fixed instruction is prepended into original YAML.
		t.Fatalf("bound draft inherited rules = %#v", result.RuntimeRulesApplied)
	}

	if !reflect.DeepEqual(store.state.RuleOverlays[profile.ID], tunnelArtifactOverlays(profile.ID, "bound-draft-overlay.example")) ||
		len(store.state.DecisionCache[profile.ID]) != 1 || len(store.state.MetricSamples[profile.ID]) != 1 {
		t.Fatal("draft preview discarded original overlay/cache/metric data")
	}
	store.mu.Lock()
	afterVersion := store.versionLocked()
	afterState := cloneStateFile(store.state)
	afterSnapshot := append([]byte(nil), store.committedSnapshot...)
	store.mu.Unlock()
	if afterVersion != beforeVersion ||
		!reflect.DeepEqual(afterState, beforeState) ||
		!reflect.DeepEqual(afterSnapshot, beforeSnapshot) {
		t.Fatal("bound draft preview changed profile, compile summary, telemetry, or state version")
	}
	if commits := backend.commits.Load(); commits != 0 {
		t.Fatalf("bound draft preview committed %d snapshots, want 0", commits)
	}
}

func TestPreviewProfileArtifactNewDraftUsesDefaultRuntimeAndBaseFence(t *testing.T) {
	svc := New()
	base := saveTunnelArtifactProfile(t, svc, readTunnelArtifactFixture(t))
	version := tunnelArtifactVersion(t, svc)
	draftContent := readTunnelArtifactFixture(t) + "\n# new unsaved draft\n"
	descriptor := model.ProfileContentDescriptor{
		ContentSizeBytes: uint64(len([]byte(draftContent))),
		ContentSHA256:    canonicalProfileContentBytesSHA256([]byte(draftContent)),
	}
	smartRouting := false
	request := model.PreviewProfileArtifactRequest{
		SourceName:              "new-draft.yaml",
		ContentDescriptor:       descriptor,
		Content:                 draftContent,
		MinimumStateVersion:     version,
		Target:                  model.TunnelArtifactTargetMihomo,
		SmartRouting:            &smartRouting,
		HostExecutionCapability: testTunnelArtifactHostExecutionCapability(),
	}
	result, err := svc.PreviewProfileArtifact(context.Background(), request)
	if err != nil {
		t.Fatalf("PreviewProfileArtifact new draft: %v", err)
	}
	if result.BaseProfileID != nil ||
		result.ContentDescriptor != descriptor ||
		result.SourceStateVersion != version ||
		result.ValidUntilUnixSeconds != 0 ||
		len(result.RuntimeRulesApplied) != 0 {
		t.Fatalf("new draft default runtime preview = %#v", result)
	}

	baseID := base.ID
	staleHash := "sha256:" + strings.Repeat("0", 64)
	request.BaseProfileID = &baseID
	request.ExpectedBaseProfileContentSHA256 = &staleHash
	_, err = svc.PreviewProfileArtifact(context.Background(), request)
	if !errors.Is(err, ErrProfileContentHashMismatch) {
		t.Fatalf("stale bound draft fence error = %v", err)
	}
	request.ExpectedBaseProfileContentSHA256 = nil
	_, err = svc.PreviewProfileArtifact(context.Background(), request)
	if err == nil || !strings.Contains(err.Error(), "must be supplied together") {
		t.Fatalf("partial bound draft fence error = %v", err)
	}
	if got := tunnelArtifactVersion(t, svc); got != version {
		t.Fatalf("draft preview validation advanced state version from %#v to %#v", version, got)
	}
}

func TestBoundPreviewReturnsAuthoritativePolicyEvidenceAndImpact(t *testing.T) {
	service, profileID := adoptedRoutingPolicyServiceForTest(t)
	store := service.stateStore()
	store.mu.Lock()
	stored := store.state.Profiles[profileID]
	version := store.version
	bundle := model.CloneRoutingPolicyBundle(store.state.RoutingPolicy[profileID])
	store.mu.Unlock()
	draftContent := stored.Content + "\n# policy impact\n"
	descriptor := model.ProfileContentDescriptor{
		ContentSizeBytes: uint64(len([]byte(draftContent))),
		ContentSHA256:    canonicalProfileContentBytesSHA256([]byte(draftContent)),
	}
	baseProfileID := profileID
	baseHash := stored.ContentRef.ContentSHA256
	result, err := service.PreviewProfileArtifact(context.Background(), model.PreviewProfileArtifactRequest{
		SourceName:                       "policy-impact.yaml",
		ContentDescriptor:                descriptor,
		Content:                          draftContent,
		BaseProfileID:                    &baseProfileID,
		ExpectedBaseProfileContentSHA256: &baseHash,
		MinimumStateVersion:              version,
		Target:                           model.TunnelArtifactTargetMihomo,
		ExpectedPolicySHA256:             bundle.PolicySHA256,
		HostExecutionCapability:          testTunnelArtifactHostExecutionCapability(),
	})
	if err != nil {
		t.Fatalf("preview authoritative policy impact: %v", err)
	}
	if result.RoutingPolicyEvidence == nil || result.RoutingPolicyImpact == nil ||
		result.RoutingPolicyEvidence.PolicySHA256 != bundle.PolicySHA256 ||
		result.RoutingPolicyImpact.OldProfileContentSHA256 != baseHash ||
		result.RoutingPolicyImpact.NewProfileContentSHA256 != descriptor.ContentSHA256 ||
		result.RoutingPolicyImpact.OldPolicySHA256 != bundle.PolicySHA256 ||
		result.RoutingPolicyImpact.NewPolicySHA256 == "" ||
		result.RoutingPolicyImpact.NewPolicySHA256 == bundle.PolicySHA256 ||
		result.RoutingPolicyImpact.Compatibility != model.RoutingPolicyCompatibilityApplicable ||
		result.RoutingPolicyImpact.RequiresUserDecision {
		t.Fatalf("preview policy evidence/impact = %#v / %#v", result.RoutingPolicyEvidence, result.RoutingPolicyImpact)
	}
}

func TestBuiltInProfileImpactDistinguishesContentOnlyPathDriftAndMissingTemplate(t *testing.T) {
	service, profileID := adoptedRoutingPolicyServiceForTest(t)
	store := service.stateStore()
	store.mu.Lock()
	profile := cloneProfile(store.state.Profiles[profileID].Profile)
	current := model.CloneRoutingPolicyBundle(store.state.RoutingPolicy[profileID])
	store.mu.Unlock()
	payload := upsertRuntimePolicyMutationPayload{
		BuiltIn: &selectBuiltInPolicyMutationCommand{
			ExpectedCurrentPolicySHA256:  current.PolicySHA256,
			ExpectedProfileContentSHA256: profile.ContentSHA256,
			Ref:                          builtInPolicyMutationRef{ID: "stable-v1", Version: 1},
		},
		ProfileID: profileID,
	}
	request := mutationRequestForTest(t, mutationTestNow.Add(time.Second), 111201, CoreMutationUpsertRuntimePolicy, payload)
	if outcome := executeMutationForTest(t, service, request, mutationTestNow.Add(time.Second)); outcome.State != MutationStateCommitted {
		t.Fatalf("select stable policy: %#v", outcome)
	}
	store.mu.Lock()
	stable := model.CloneRoutingPolicyBundle(store.state.RoutingPolicy[profileID])
	store.mu.Unlock()

	samePaths := cloneProfile(profile)
	samePaths.ContentSHA256 = "sha256:" + strings.Repeat("d", 64)
	next, impact, err := routingPolicyOutcomeForDraft(stable, samePaths)
	if err != nil || next == nil || impact == nil || impact.RequiresUserDecision ||
		impact.Compatibility != model.RoutingPolicyCompatibilityApplicable {
		t.Fatalf("content-only built-in impact = next %#v impact %#v error %v", next, impact, err)
	}

	pathDrift := cloneProfile(samePaths)
	pathDrift.ProxyGroups = nil
	pathDrift.Nodes = nil
	next, impact, err = routingPolicyOutcomeForDraft(stable, pathDrift)
	if err != nil || next == nil || impact == nil || !impact.RequiresUserDecision {
		t.Fatalf("built-in path drift = next %#v impact %#v error %v", next, impact, err)
	}

	missing := model.CloneRoutingPolicyBundle(stable)
	missing.BuiltIn.ID = "retired-template-v1"
	next, impact, err = routingPolicyOutcomeForDraft(missing, samePaths)
	if err != nil || next != nil || impact == nil ||
		impact.Compatibility != model.RoutingPolicyCompatibilityTemplateUnavailable ||
		!impact.RequiresUserDecision || len(impact.Issues) != 1 {
		t.Fatalf("missing template impact = next %#v impact %#v error %v", next, impact, err)
	}
}

func TestTunnelArtifactTypedErrorsExposeStableClassification(t *testing.T) {
	minimum := model.StateVersion{Lineage: "s1:" + strings.Repeat("1", 32), Generation: 2}
	current := model.StateVersion{Lineage: "s1:" + strings.Repeat("2", 32), Generation: 1}
	lineage := &PrepareTunnelArtifactLineageMismatchError{Minimum: minimum, Current: current}
	if lineage.Error() == "" || !errors.Is(lineage, ErrPrepareTunnelArtifactLineageMismatch) || lineage.Retryable() {
		t.Fatalf("lineage classification = %v", lineage)
	}
	tooNew := &PrepareTunnelArtifactMinimumTooNewError{Minimum: minimum, Current: minimum}
	if tooNew.Error() == "" || !errors.Is(tooNew, ErrPrepareTunnelArtifactMinimumTooNew) || !tooNew.Retryable() {
		t.Fatalf("minimum classification = %v", tooNew)
	}
	cache := &PrepareTunnelArtifactCacheExpiredError{ProfileID: "profile", EvaluationUnixSeconds: 1, ExpiredCount: 2}
	if cache.Error() == "" || !errors.Is(cache, ErrPrepareTunnelArtifactCacheExpired) || !cache.Retryable() {
		t.Fatalf("cache classification = %v", cache)
	}
	if cache.Unwrap() != ErrPrepareTunnelArtifactCacheExpired {
		t.Fatalf("cache unwrap = %v", cache.Unwrap())
	}
	compileCause := errors.New("compile-cause")
	compile := &PrepareTunnelArtifactCompileError{Cause: compileCause}
	if compile.Error() == "" || !errors.Is(compile, ErrPrepareTunnelArtifactCompile) ||
		!errors.Is(compile, compileCause) || compile.Retryable() {
		t.Fatalf("compile classification = %v", compile)
	}
	if (&PrepareTunnelArtifactCompileError{}).Error() != ErrPrepareTunnelArtifactCompile.Error() ||
		(*PrepareTunnelArtifactCompileError)(nil).Unwrap() != nil {
		t.Fatal("nil prepare compile error classification changed")
	}
	preview := &PreviewProfileArtifactCompileError{Cause: compileCause}
	if preview.Error() == "" || !errors.Is(preview, ErrPreviewProfileArtifactCompile) ||
		!errors.Is(preview, compileCause) || preview.Retryable() {
		t.Fatalf("preview classification = %v", preview)
	}
	if (&PreviewProfileArtifactCompileError{}).Error() != ErrPreviewProfileArtifactCompile.Error() ||
		(*PreviewProfileArtifactCompileError)(nil).Unwrap() != nil {
		t.Fatal("nil preview compile error classification changed")
	}
}

func TestPrepareTunnelArtifactConcurrentMutationUsesOneSnapshot(t *testing.T) {
	svc := New()
	content := readTunnelArtifactFixture(t)
	profile := saveTunnelArtifactProfile(t, svc, content)
	minimum := tunnelArtifactVersion(t, svc)
	store := svc.stateStore()

	// Retain the original explicit fixed instruction as immutable desired data.
	// It does not rewrite original rules or act as the artifact-version marker.
	store.mu.Lock()
	err := store.mutateAndSaveLocked(func() {
		store.state.RuleOverlays[profile.ID] = tunnelArtifactOverlays(profile.ID, "snapshot-second.example")
	})
	originalOverlays := cloneStateRuleOverlays(store.state.RuleOverlays[profile.ID])
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	nonce := 996010
	setScope := func(pkg string) model.StateVersion {
		t.Helper()
		nonce++
		return artifactSnapshotScope(t, svc, profile.ID, pkg, nonce)
	}
	markers := [2]string{"org.netpilot.snapshot.first", "org.netpilot.snapshot.second"}
	hashes := [2]string{}
	firstVersion := setScope("org.netpilot.snapshot.first")
	hashes[0] = prepareTunnelArtifactForTest(t, svc, profile.ID, minimum).ConfigHash
	secondVersion := setScope("org.netpilot.snapshot.second")
	if secondVersion.Lineage != firstVersion.Lineage || secondVersion.Generation <= firstVersion.Generation {
		t.Fatalf("public scope journal did not advance its committed witness: %#v then %#v", firstVersion, secondVersion)
	}
	hashes[1] = prepareTunnelArtifactForTest(t, svc, profile.ID, minimum).ConfigHash
	if hashes[0] == hashes[1] {
		t.Fatalf("snapshot variants compiled to the same hash %q", hashes[0])
	}
	const (
		readerCount = 6
		readCount   = 20
		writeCount  = 60
	)
	start := make(chan struct{})
	errCh := make(chan error, readerCount*readCount+writeCount)
	results := make(chan *model.PrepareTunnelArtifactResult, readerCount*readCount)
	// Each real journal reservation exposes the previous package snapshot;
	// its terminal version exposes the committed package. No generation parity
	// or unstated one-commit increment is assumed. Validate all reader samples
	// after the writer has recorded each exact persisted version.
	versions := map[model.StateVersion]int{secondVersion: 1}
	lastCommitted := secondVersion
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		for index := 0; index < writeCount; index++ {
			nextVariant := index % 2
			previousVariant := 1 - nextVariant
			current := lastCommitted
			value := markers[nextVariant]
			nonce++
			next, err := artifactSnapshotSetScope(t, svc, profile.ID, value, nonce)
			if err != nil || next.Lineage != current.Lineage || next.Generation <= current.Generation {
				errCh <- fmt.Errorf("single explicit package commit: %v version %#v -> %#v", err, current, next)
				return
			}
			store.mu.Lock()
			var reservation, terminal model.StateVersion
			for _, record := range store.state.MutationJournal {
				if record.Operation == CoreMutationUpdateAppVpnScope && record.TerminalVersion == next {
					reservation, terminal = record.ReservationVersion, record.TerminalVersion
					break
				}
			}
			actualVersion := store.versionLocked()
			store.mu.Unlock()
			if reservation.Lineage != current.Lineage || reservation.Generation <= current.Generation || terminal != next || actualVersion != next {
				errCh <- fmt.Errorf("public package journal versions not exact: before=%#v reserved=%#v terminal=%#v actual=%#v", current, reservation, terminal, actualVersion)
				return
			}
			versions[reservation] = previousVariant
			versions[terminal] = nextVariant
			lastCommitted = next
		}
	}()
	for reader := 0; reader < readerCount; reader++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for index := 0; index < readCount; index++ {
				result, err := svc.PrepareTunnelArtifact(context.Background(), model.PrepareTunnelArtifactRequest{
					ProfileID: profile.ID, MinimumStateVersion: minimum, Target: model.TunnelArtifactTargetMihomo,
					HostExecutionCapability: testTunnelArtifactHostExecutionCapability(),
					SmartRouting:            legacySmartRoutingForTunnelArtifactTest(),
				})
				if err != nil {
					errCh <- err
					return
				}
				digest := sha256.Sum256([]byte(result.ConfigYAML))
				if result.ConfigHash != hex.EncodeToString(digest[:]) {
					errCh <- errors.New("concurrent full hash does not describe its actual bytes")
					return
				}
				results <- result
			}
		}()
	}
	close(start)
	wg.Wait()
	close(errCh)
	close(results)
	for err := range errCh {
		t.Errorf("concurrent snapshot: %v", err)
	}
	readSamples := 0
	for result := range results {
		readSamples++
		variant, known := versions[result.SourceStateVersion]
		scope, scopeErr := ExtractArtifactAppVpnScope(result.ConfigYAML)
		if !known || scopeErr != nil || !reflect.DeepEqual(scope.PackageNames, []string{markers[variant]}) || result.ConfigHash != hashes[variant] || result.SourceStateVersion.Lineage != minimum.Lineage {
			t.Errorf("actual captured package/hash doesn't match exact public journal version: version=%#v known=%t scope=%#v gotHash=%s", result.SourceStateVersion, known, scope, result.ConfigHash)
		}
	}
	if readSamples != readerCount*readCount {
		t.Errorf("reader matrix incomplete: actual=%d want=%d", readSamples, readerCount*readCount)
	}
	store.mu.Lock()
	after := cloneStateRuleOverlays(store.state.RuleOverlays[profile.ID])
	finalVersion := store.versionLocked()
	store.mu.Unlock()
	if !reflect.DeepEqual(originalOverlays, after) || finalVersion != lastCommitted || len(versions) != 1+2*writeCount {
		t.Fatal("reads changed retained overlays or committed beyond the 60 legitimate writes")
	}
}

type tunnelArtifactCountingBackend struct {
	snapshotBackend
	commits atomic.Int64
}

func (b *tunnelArtifactCountingBackend) Commit(current, previous []byte) error {
	b.commits.Add(1)
	return b.snapshotBackend.Commit(current, previous)
}

type tunnelArtifactSnapshotMismatch struct {
	version  model.StateVersion
	gotHash  string
	wantHash string
}

func (e *tunnelArtifactSnapshotMismatch) Error() string {
	return "source " + e.version.Lineage + "/" + strconv.FormatUint(e.version.Generation, 10) +
		" compiled hash " + e.gotHash + ", want " + e.wantHash
}

func readTunnelArtifactFixture(t *testing.T) string {
	t.Helper()
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return string(content)
}

func saveTunnelArtifactProfile(t *testing.T, svc *Service, content string) *model.Profile {
	t.Helper()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "tunnel-artifact.yaml",
		Content:    content,
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	return profile
}

func tunnelArtifactVersion(t *testing.T, svc *Service) model.StateVersion {
	t.Helper()
	store := svc.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	version := store.versionLocked()
	if err := version.Validate(); err != nil {
		t.Fatalf("state version %#v: %v", version, err)
	}
	return version
}

func prepareTunnelArtifactForTest(
	t *testing.T,
	svc *Service,
	profileID string,
	minimum model.StateVersion,
) *model.PrepareTunnelArtifactResult {
	t.Helper()
	request := model.PrepareTunnelArtifactRequest{
		ProfileID:               profileID,
		MinimumStateVersion:     minimum,
		Target:                  model.TunnelArtifactTargetMihomo,
		HostExecutionCapability: testTunnelArtifactHostExecutionCapability(),
		SmartRouting:            legacySmartRoutingForTunnelArtifactTest(),
	}
	store := svc.stateStore()
	store.mu.Lock()
	if store.state.RoutingPolicyAuthority.MigrationState == model.RoutingPolicyMigrationAdopted {
		request.SmartRouting = nil
		request.ExpectedPolicySHA256 = store.state.RoutingPolicy[profileID].PolicySHA256
	}
	store.mu.Unlock()
	result, err := svc.PrepareTunnelArtifact(context.Background(), request)
	if err != nil {
		t.Fatalf("PrepareTunnelArtifact: %v", err)
	}
	return result
}

func legacySmartRoutingForTunnelArtifactTest() *bool {
	value := true
	return &value
}

func tunnelArtifactOverlays(profileID, value string) []model.RuleOverlay {
	return []model.RuleOverlay{{
		ID:        "snapshot-rule",
		ProfileID: profileID,
		Enabled:   true,
		Kind:      "DOMAIN",
		Value:     value,
		FixedPath: &model.PathRef{Type: "direct"},
	}}
}

func setTunnelArtifactOverlayValue(store *stateStore, profileID, value string) {
	overlays := store.state.RuleOverlays[profileID]
	if len(overlays) == 0 {
		store.state.RuleOverlays[profileID] = tunnelArtifactOverlays(profileID, value)
		return
	}
	overlays[0].Value = value
	store.state.RuleOverlays[profileID] = overlays
}

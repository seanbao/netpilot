package mihomo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/mihomo/config"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func TestInstallRoutePlanSnapshotIsAtomicMonotonicAndIdempotent(t *testing.T) {
	clearInstalledRoutePlanSnapshot()
	t.Cleanup(clearInstalledRoutePlanSnapshot)
	first := mobileRoutePlanSnapshot(t, "profile-a", 1, "context-a")
	firstPayload := mobileRoutePlanSnapshotPayload(t, first)

	receipt, err := installRoutePlanSnapshot(firstPayload)
	if err != nil || receipt.Disposition != RoutePlanSnapshotInstalled {
		t.Fatalf("first receipt=%#v err=%v", receipt, err)
	}
	replayed, err := installRoutePlanSnapshot(firstPayload)
	if err != nil || replayed.Disposition != RoutePlanSnapshotIdempotent {
		t.Fatalf("replay receipt=%#v err=%v", replayed, err)
	}

	second := mobileRoutePlanSnapshot(t, "profile-a", 2, "context-b")
	secondPayload := mobileRoutePlanSnapshotPayload(t, second)
	if receipt, err = installRoutePlanSnapshot(secondPayload); err != nil ||
		receipt.Disposition != RoutePlanSnapshotInstalled || receipt.Generation != 2 {
		t.Fatalf("second receipt=%#v err=%v", receipt, err)
	}
	if _, err := installRoutePlanSnapshot(firstPayload); !errors.Is(err, ErrRoutePlanSnapshotStale) {
		t.Fatalf("stale error = %v", err)
	}
	conflict := mobileRoutePlanSnapshot(t, "profile-a", 2, "context-c")
	if _, err := installRoutePlanSnapshot(mobileRoutePlanSnapshotPayload(t, conflict)); !errors.Is(err, ErrRoutePlanSnapshotConflict) {
		t.Fatalf("same-generation conflict error = %v", err)
	}
	installed := installedRoutePlanSnapshot.Load()
	if installed == nil || installed.snapshot.Generation != 2 ||
		installed.snapshot.ContentSHA256 != second.ContentSHA256 {
		t.Fatalf("failed install replaced current snapshot: %#v", installed)
	}
}

func TestInstallRoutePlanSnapshotRejectsOwnerChangeUntilStructuralClear(t *testing.T) {
	clearInstalledRoutePlanSnapshot()
	t.Cleanup(clearInstalledRoutePlanSnapshot)
	first := mobileRoutePlanSnapshot(t, "profile-a", 1, "context-a")
	if _, err := installRoutePlanSnapshot(mobileRoutePlanSnapshotPayload(t, first)); err != nil {
		t.Fatal(err)
	}
	other := mobileRoutePlanSnapshot(t, "profile-b", 2, "context-b")
	if _, err := installRoutePlanSnapshot(mobileRoutePlanSnapshotPayload(t, other)); !errors.Is(err, ErrRoutePlanSnapshotOwner) {
		t.Fatalf("owner mismatch error = %v", err)
	}
	clearInstalledRoutePlanSnapshot()
	if receipt, err := installRoutePlanSnapshot(mobileRoutePlanSnapshotPayload(t, other)); err != nil ||
		receipt.Disposition != RoutePlanSnapshotInstalled {
		t.Fatalf("post-clear receipt=%#v err=%v", receipt, err)
	}
}

func TestInstallRoutePlanSnapshotOrdersNetworkRevisionBeforeCoreGeneration(t *testing.T) {
	clearInstalledRoutePlanSnapshot()
	t.Cleanup(clearInstalledRoutePlanSnapshot)
	first := mobileRoutePlanSnapshotWithNetwork(t, "profile-a", 7, "context-a", 11, 3)
	if _, err := installRoutePlanSnapshot(mobileRoutePlanSnapshotPayload(t, first)); err != nil {
		t.Fatal(err)
	}
	newNetwork := mobileRoutePlanSnapshotWithNetwork(t, "profile-a", 7, "context-b", 11, 4)
	if _, err := installRoutePlanSnapshot(mobileRoutePlanSnapshotPayload(t, newNetwork)); err != nil {
		t.Fatalf("new network revision was rejected: %v", err)
	}
	oldNetworkHigherCore := mobileRoutePlanSnapshotWithNetwork(t, "profile-a", 8, "context-old", 11, 3)
	if _, err := installRoutePlanSnapshot(mobileRoutePlanSnapshotPayload(t, oldNetworkHigherCore)); !errors.Is(err, ErrRoutePlanSnapshotStale) {
		t.Fatalf("old network with newer Core generation error = %v", err)
	}
}

func TestInstallRoutePlanSnapshotRejectsNonCanonicalPayloadAndRetainsCurrent(t *testing.T) {
	clearInstalledRoutePlanSnapshot()
	t.Cleanup(clearInstalledRoutePlanSnapshot)
	snapshot := mobileRoutePlanSnapshot(t, "profile-a", 1, "context-a")
	payload := mobileRoutePlanSnapshotPayload(t, snapshot)
	if _, err := installRoutePlanSnapshot(payload); err != nil {
		t.Fatal(err)
	}
	if _, err := installRoutePlanSnapshot(" " + payload); err == nil {
		t.Fatal("non-canonical payload was accepted")
	}
	installed := installedRoutePlanSnapshot.Load()
	if installed == nil || installed.snapshot.ContentSHA256 != snapshot.ContentSHA256 {
		t.Fatalf("invalid install replaced current snapshot: %#v", installed)
	}
}

func TestConcurrentRoutePlanSnapshotInstallConvergesToHighestGeneration(t *testing.T) {
	clearInstalledRoutePlanSnapshot()
	t.Cleanup(clearInstalledRoutePlanSnapshot)
	const count = 16
	payloads := make([]string, count)
	for generation := 1; generation <= count; generation++ {
		payloads[generation-1] = mobileRoutePlanSnapshotPayload(
			t,
			mobileRoutePlanSnapshot(t, "profile-a", uint64(generation), "context-a"),
		)
	}
	var workers sync.WaitGroup
	workers.Add(count)
	errorsSeen := make(chan error, count)
	for generation := 1; generation <= count; generation++ {
		generation := generation
		go func() {
			defer workers.Done()
			_, err := installRoutePlanSnapshot(payloads[generation-1])
			if err != nil && !errors.Is(err, ErrRoutePlanSnapshotStale) {
				errorsSeen <- err
			}
		}()
	}
	workers.Wait()
	close(errorsSeen)
	for err := range errorsSeen {
		t.Errorf("unexpected install error: %v", err)
	}
	installed := installedRoutePlanSnapshot.Load()
	if installed == nil || installed.snapshot.Generation != count {
		t.Fatalf("highest generation did not win: %#v", installed)
	}
}

func TestRoutePlanSnapshotStatusJSONIsBoundedAndRedacted(t *testing.T) {
	clearInstalledRoutePlanSnapshot()
	t.Cleanup(clearInstalledRoutePlanSnapshot)
	snapshot := mobileRoutePlanSnapshot(t, "profile-a", 1, "context-a")
	if _, err := installRoutePlanSnapshot(mobileRoutePlanSnapshotPayload(t, snapshot)); err != nil {
		t.Fatal(err)
	}
	payload, err := RoutePlanSnapshotStatusJSON()
	if err != nil {
		t.Fatal(err)
	}
	var status RoutePlanSnapshotStatus
	if err := json.Unmarshal([]byte(payload), &status); err != nil {
		t.Fatal(err)
	}
	if !status.Installed || status.Generation != 1 || status.ContentSHA256 != snapshot.ContentSHA256 ||
		status.PlanCount != 1 || status.NetworkContextID != "context-a" {
		t.Fatalf("status = %#v", status)
	}
	if len(payload) > 2_048 {
		t.Fatalf("status payload is unbounded: %d", len(payload))
	}
}

func TestExportedSnapshotInstallDoesNotReloadOrChangeEngineState(t *testing.T) {
	clearInstalledRoutePlanSnapshot()
	resetRuntimeStateForTest()
	t.Cleanup(func() {
		clearInstalledRoutePlanSnapshot()
		resetRuntimeStateForTest()
	})
	state.mu.Lock()
	state.initialized = true
	state.configLoaded = true
	state.mu.Unlock()
	snapshot := mobileRoutePlanSnapshot(t, "profile-a", 1, "context-a")
	payload := mobileRoutePlanSnapshotPayload(t, snapshot)

	receiptJSON, err := InstallRoutePlanSnapshotJSON(payload)
	if err != nil {
		t.Fatal(err)
	}
	var receipt RoutePlanSnapshotInstallReceipt
	if err := json.Unmarshal([]byte(receiptJSON), &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.Disposition != RoutePlanSnapshotInstalled || receipt.Generation != 1 {
		t.Fatalf("receipt = %#v", receipt)
	}
	state.mu.RLock()
	initialized, loaded, tun := state.initialized, state.configLoaded, state.tun
	state.mu.RUnlock()
	if !initialized || !loaded || tun != nil {
		t.Fatalf("snapshot install changed engine lifecycle: initialized=%v loaded=%v tun=%#v", initialized, loaded, tun)
	}
}

func TestInstalledSnapshotSelectorObservesThenEnforcesFallbackOnly(t *testing.T) {
	drainScopedTCPQueueForTest()
	f, socks, planning := scopedSocketFixture(t)
	// Without explicit scope consent, observation keeps the real matched
	// original and cannot use a legacy snapshot's recommended global names.
	if body, _, err := scopedTCPExchange(t, "scope.example"); err == nil || len(body) != 0 || socks.tcpConnects.Load() != 0 {
		t.Fatal("observation changed original routing before Confirm", err)
	}
	lease := scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 46911)
	if err := InstallScopedEnhancementExecution(context.Background(), lease, planning); err != nil {
		t.Fatal(err)
	}
	body, _, err := scopedTCPExchange(t, "scope.example")
	if err != nil || !bytes.Equal(body, socks.body) || socks.tcpConnects.Load() != 1 {
		t.Fatal("confirmed actual native fallback did not complete full body", err)
	}
	rows := DrainScopedEnhancementTCPOutcomes(64)
	if len(rows) != 3 || rows[0].Facts().Kind != "adapter_error" || rows[1].Facts().Kind != "adapter_return" || rows[2].Facts().Kind != "transport_closed" {
		t.Fatal("bounded original-first fallback stages lost", len(rows))
	}
	if rows[0].Facts().CandidateIdentity == rows[1].Facts().CandidateIdentity || rows[1].Facts().CandidateIdentity != rows[2].Facts().CandidateIdentity {
		t.Fatal("authorized original and alternate native identities conflated")
	}
	if rows[2].Facts().UploadBytes == 0 || rows[2].Facts().DownloadBytes < uint64(len(body)) || f.outer.Now() != "Inner" || f.inner.Now() != "local-proxy" {
		t.Fatal("business replay or manual native mutation")
	}
	if selected := selectInstalledRoutePlan(tunnel.RouteResolution{Kind: tunnel.RouteResolutionEngineMode, Mode: "direct", Network: "tcp", OriginalAdapter: "DIRECT"}); selected.ScopedExecution != nil || selected.Adapter != "" || selected.Enforce {
		t.Fatal("engine mode escaped actual scoped occurrence boundary")
	}
}

func TestConfigApplyTunStopAndNetworkChangeInvalidateInstalledSnapshot(t *testing.T) {
	originalApplyRouteAndEngine := applyRouteAndEngine
	originalAwaitControllerReady := awaitControllerReady
	originalApplySystemDNS := applySystemDNSUpdate
	t.Cleanup(func() {
		applyRouteAndEngine = originalApplyRouteAndEngine
		awaitControllerReady = originalAwaitControllerReady
		applySystemDNSUpdate = originalApplySystemDNS
		clearInstalledRoutePlanSnapshot()
		resetRuntimeStateForTest()
	})
	applyRouteAndEngine = func(*config.Config) error { return nil }
	awaitControllerReady = func(controllerIdentity, time.Duration) error { return nil }
	applySystemDNSUpdate = func([]string) error { return nil }
	resetRuntimeStateForTest()
	setInitializedRuntimeStateForTest()
	snapshot := mobileRoutePlanSnapshot(t, "profile-a", 1, "context-a")
	payload := mobileRoutePlanSnapshotPayload(t, snapshot)
	install := func() {
		if _, err := installRoutePlanSnapshot(payload); err != nil {
			t.Fatal(err)
		}
		if installedRoutePlanSnapshot.Load() == nil {
			t.Fatal("snapshot install was lost")
		}
	}

	install()
	if err := LoadConfig(testConfigWithController("127.0.0.1:19090", "info")); err != nil {
		t.Fatal(err)
	}
	if installedRoutePlanSnapshot.Load() != nil {
		t.Fatal("config apply retained a stale snapshot")
	}

	install()
	if err := UpdateSystemDNS("1.1.1.1"); err != nil {
		t.Fatal(err)
	}
	if installedRoutePlanSnapshot.Load() != nil {
		t.Fatal("network DNS change retained a stale snapshot")
	}

	install()
	StopTun()
	if installedRoutePlanSnapshot.Load() != nil {
		t.Fatal("TUN stop retained a stale snapshot")
	}
}

func mobileRoutePlanSnapshot(
	t *testing.T,
	profileID string,
	generation uint64,
	contextID string,
) routing.RoutePlanSnapshot {
	return mobileRoutePlanSnapshotWithNetwork(t, profileID, generation, contextID, 0, 1)
}

func mobileRoutePlanSnapshotWithNetwork(
	t *testing.T,
	profileID string,
	generation uint64,
	contextID string,
	androidNetworkGeneration uint64,
	networkGeneration uint64,
) routing.RoutePlanSnapshot {
	t.Helper()
	return mobileRoutePlanSnapshotWithNetworkAt(t, profileID, generation, contextID, androidNetworkGeneration, networkGeneration, time.Now().UnixMilli())
}

func mobileRoutePlanSnapshotWithNetworkAt(
	t *testing.T,
	profileID string,
	generation uint64,
	contextID string,
	androidNetworkGeneration uint64,
	networkGeneration uint64,
	nowUnixMS int64,
) routing.RoutePlanSnapshot {
	t.Helper()
	profileHash := fmt.Sprintf("sha256:%064x", len(profileID)+100)
	profile := &model.Profile{
		ID:            profileID,
		ContentSHA256: profileHash,
		ProxyGroups:   []model.ProxyGroup{{Name: "AUTO"}},
	}
	graph, err := routing.BuildPathGraph(profile, 7)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := routing.CompileCanonicalPolicy(routing.PolicyCompileInput{
		Graph: graph,
		RuntimePolicy: model.RuntimePolicy{
			ProfileID:      profileID,
			Enabled:        true,
			CandidatePaths: []model.PathRef{{Type: "direct"}, {Type: "proxy_group", Name: "AUTO"}},
			Strategy:       "balanced",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	policySHA256, err := routing.CanonicalPolicySHA256(policy)
	if err != nil {
		t.Fatal(err)
	}
	network := routing.NetworkContext{
		AndroidNetworkGeneration: androidNetworkGeneration,
		Generation:               networkGeneration,
		IPv4Available:            true,
		OpaqueID:                 contextID,
		PolicySHA256:             policySHA256,
		ProfileContentSHA256:     profileHash,
		Transport:                routing.NetworkTransportWiFi,
	}
	constraint, err := routing.ResolveRuleConstraint(routing.RuleConstraintResolutionInput{
		Graph:  graph,
		Policy: policy,
		Evidence: routing.RuleResolutionEvidence{
			Kind:                   routing.RuleResolutionProfileFallback,
			OriginalPath:           policy.PreferenceOrder[0],
			MatchedRuleFingerprint: fmt.Sprintf("sha256:%064x", generation),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	scope, err := routing.BuildCandidateScope(graph, policy, constraint)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := routing.PrepareRankContext(graph, policy)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := routing.Rank(routing.RankInput{
		Flow:           routing.FlowContext{MatchKey: routing.RouteMatchKey{Kind: "MATCH"}},
		Health:         routing.PathHealthSnapshot{ContextID: contextID},
		Network:        network,
		NowUnixMS:      nowUnixMS,
		PlanGeneration: generation,
		Prepared:       prepared,
	})
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := routing.BuildRoutePlanSnapshot(routing.RoutePlanSnapshotBuildInput{
		Graph:        graph,
		Policy:       policy,
		Network:      network,
		Generation:   generation,
		DefaultEntry: routing.RoutePlanSnapshotEntry{Constraint: constraint, Scope: scope, Plan: plan},
	})
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func mobileRoutePlanSnapshotPayload(t *testing.T, snapshot routing.RoutePlanSnapshot) string {
	t.Helper()
	payload, err := routing.CanonicalRoutePlanSnapshotBytes(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	return string(payload)
}

func mobileSelectorSnapshot(
	t *testing.T,
	generation uint64,
	enforcement routing.RouteEnforcementMode,
) routing.RoutePlanSnapshot {
	t.Helper()
	profileHash := "sha256:" + strings.Repeat("e", 64)
	profile := &model.Profile{
		ID: "profile-selector", ContentSHA256: profileHash,
		ProxyGroups: []model.ProxyGroup{{Name: "AUTO"}},
		Nodes:       []model.Node{{DisplayName: "NODE"}},
	}
	graph, err := routing.BuildPathGraph(profile, 9)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := routing.CompileCanonicalPolicy(routing.PolicyCompileInput{
		AdaptiveScope:   routing.AdaptiveScopeFallbackOnly,
		EnforcementMode: enforcement,
		Graph:           graph,
		RuntimePolicy: model.RuntimePolicy{
			ProfileID: profile.ID, Enabled: true,
			CandidatePaths: []model.PathRef{
				{Type: "direct"},
				{Type: "proxy_group", Name: "AUTO"},
				{Type: "node", Name: "NODE"},
			},
			Strategy: "balanced",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	policySHA, err := routing.CanonicalPolicySHA256(policy)
	if err != nil {
		t.Fatal(err)
	}
	network := routing.NetworkContext{
		Generation: 1, IPv4Available: true, OpaqueID: "network:selector",
		PolicySHA256: policySHA, ProfileContentSHA256: profileHash,
		Transport: routing.NetworkTransportWiFi,
	}
	var original routing.BoundPathRef
	for _, path := range policy.PreferenceOrder {
		if path.Type == routing.PathTypeProxyGroup && path.Name == "AUTO" {
			original = path
		}
	}
	constraint, err := routing.ResolveRuleConstraint(routing.RuleConstraintResolutionInput{
		Graph: graph, Policy: policy,
		Evidence: routing.RuleResolutionEvidence{
			Kind:                   routing.RuleResolutionProfileFallback,
			OriginalPath:           original,
			MatchedRuleFingerprint: "sha256:" + strings.Repeat("d", 64),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	scope, err := routing.BuildCandidateScope(graph, policy, constraint)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := routing.PrepareRankContext(graph, policy)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := routing.Rank(routing.RankInput{
		Flow:           routing.FlowContext{MatchKey: routing.RouteMatchKey{Kind: "MATCH"}},
		Health:         routing.PathHealthSnapshot{ContextID: network.OpaqueID},
		Network:        network,
		NowUnixMS:      time.Now().UnixMilli(),
		PlanGeneration: generation,
		Prepared:       prepared,
	})
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := routing.BuildRoutePlanSnapshot(routing.RoutePlanSnapshotBuildInput{
		Graph: graph, Policy: policy, Network: network, Generation: generation,
		DefaultEntry: routing.RoutePlanSnapshotEntry{Constraint: constraint, Scope: scope, Plan: plan},
	})
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

var _ func(string) (string, error) = InstallRoutePlanSnapshotJSON
var _ func() (string, error) = RoutePlanSnapshotStatusJSON

func TestRoutePlanSnapshotRenewsOnlyExpiredIdenticalAuthority(t *testing.T) {
	clearInstalledRoutePlanSnapshot()
	t.Cleanup(clearInstalledRoutePlanSnapshot)
	build := func(now int64, context string) routing.RoutePlanSnapshot {
		return mobileRoutePlanSnapshotWithNetworkAt(t, "profile-renew", 7, context, 11, 3, now)
	}
	first := build(10_000, "context-renew")
	payload := mobileRoutePlanSnapshotPayload(t, first)
	if _, err := installRoutePlanSnapshotAt(payload, 10_000); err != nil {
		t.Fatal(err)
	}
	expires := first.DefaultEntry.Plan.ValidUntilUnixMS
	fresh := build(expires, "context-renew")
	freshPayload := mobileRoutePlanSnapshotPayload(t, fresh)
	if _, err := installRoutePlanSnapshotAt(freshPayload, expires-1); !errors.Is(err, ErrRoutePlanSnapshotConflict) {
		t.Fatalf("unexpired same-generation mutation accepted: %v", err)
	}
	changedContext := mobileRoutePlanSnapshotPayload(t, build(expires, "context-other"))
	if _, err := installRoutePlanSnapshotAt(changedContext, expires); !errors.Is(err, ErrRoutePlanSnapshotConflict) {
		t.Fatalf("renewal crossed the network context fence: %v", err)
	}
	if _, err := installRoutePlanSnapshotAt(payload, expires); !errors.Is(err, ErrRoutePlanSnapshotStale) {
		t.Fatalf("expired payload replay remained idempotent: %v", err)
	}
	if receipt, err := installRoutePlanSnapshotAt(freshPayload, expires); err != nil || receipt.Disposition != RoutePlanSnapshotInstalled {
		t.Fatalf("expired same-authority snapshot did not renew: %#v %v", receipt, err)
	}
	if receipt, err := installRoutePlanSnapshotAt(freshPayload, expires+1); err != nil || receipt.Disposition != RoutePlanSnapshotIdempotent {
		t.Fatalf("live renewal replay is not idempotent: %#v %v", receipt, err)
	}
	if _, err := installRoutePlanSnapshotAt(payload, expires+1); !errors.Is(err, ErrRoutePlanSnapshotStale) {
		t.Fatalf("delayed expired payload replaced renewal: %v", err)
	}
	if got := installedRoutePlanSnapshot.Load(); got.snapshot.ContentSHA256 != fresh.ContentSHA256 {
		t.Fatal("rejected callback changed the installed renewal")
	}
}

func TestRoutePlanSelectorDiagnosticReasonsDoNotCreateSelectionAuthority(t *testing.T) {
	clearInstalledRoutePlanSnapshot()
	t.Cleanup(clearInstalledRoutePlanSnapshot)
	resolution := tunnel.RouteResolution{Kind: tunnel.RouteResolutionProfileFallback, OriginalAdapter: "AUTO", RuleFingerprint: "sha256:" + strings.Repeat("f", 64)}
	assertSkipped := func(want string) {
		t.Helper()
		selected := selectInstalledRoutePlan(resolution)
		if selected.DiagnosticReason != want || selected.Adapter != "" || selected.Enforce || selected.SnapshotGeneration != 0 || selected.OwnerEpoch != "" || selected.TargetScopeEpoch != 0 {
			t.Fatalf("reason %s changed skip authority: %+v", want, selected)
		}
	}
	assertSkipped("snapshot_missing")
	snapshot := mobileSelectorSnapshot(t, 1, routing.RouteEnforcementEnforce)
	if _, err := installRoutePlanSnapshot(mobileRoutePlanSnapshotPayload(t, snapshot)); err != nil {
		t.Fatal(err)
	}
	assertSkipped("scope_grant_required")
	resolution.Kind = tunnel.RouteResolutionConcreteRule
	assertSkipped("no_authorized_entry")
	resolution.Kind = tunnel.RouteResolutionEngineMode
	assertSkipped("no_authorized_entry")
	resolution.Kind = tunnel.RouteResolutionSpecialProxy
	assertSkipped("no_authorized_entry")
	resolution.Kind = tunnel.RouteResolutionProfileFallback
	resolution.OriginalAdapter = "REJECT"
	assertSkipped("original_adapter_mismatch")
	resolution.OriginalAdapter = "AUTO"
	current := *installedRoutePlanSnapshot.Load()
	current.defaultEntry.Plan.ValidUntilUnixMS = time.Now().UnixMilli() - 1
	installedRoutePlanSnapshot.Store(&current)
	assertSkipped("snapshot_expired")
	// A genuine current scope is the positive control. Its reason accompanies
	// an opaque actual-match selection, never becomes a name/JSON capability.
	drainScopedTCPQueueForTest()
	f, socks, planning := scopedSocketFixture(t)
	lease := scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 46912)
	if err := InstallScopedEnhancementExecution(context.Background(), lease, planning); err != nil {
		t.Fatal(err)
	}
	var reasons []string
	retainedDeclines := 0
	tunnel.SetRouteResolutionSelector(func(actual tunnel.RouteResolution) tunnel.RouteResolutionSelection {
		// Public source facts remain a receipt, even while a current scoped
		// grant is installed. JSON cannot retain Native's occurrence context.
		payload, err := json.Marshal(actual)
		if err != nil {
			t.Fatal(err)
		}
		var retained tunnel.RouteResolution
		if err := json.Unmarshal(payload, &retained); err != nil {
			t.Fatal(err)
		}
		baseline := selectInstalledRoutePlanBaseline(retained)
		declined := selectInstalledRoutePlan(retained)
		if retained.ScopedValidationContext() != nil || declined.ScopedExecution != nil ||
			!reflect.DeepEqual(declined, baseline) {
			t.Fatalf("retained receipt changed baseline or acquired scoped authority: %+v baseline=%+v", declined, baseline)
		}
		retainedDeclines++
		value := selectInstalledRoutePlan(actual)
		if value.ScopedExecution != nil {
			reasons = append(reasons, value.DiagnosticReason)
		}
		return value
	})
	body, _, err := scopedTCPExchange(t, "scope.example")
	if err != nil || !bytes.Equal(body, socks.body) || retainedDeclines != 1 || len(reasons) != 1 || reasons[0] != "confirmed_scoped_native_rank" {
		t.Fatal("actual authorized positive reason/complete body missing", reasons, err)
	}
	if len(DrainScopedEnhancementTCPOutcomes(64)) != 3 {
		t.Fatal("diagnostic positive omitted actual branch custody")
	}
}

package mihomo

import (
	"testing"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/routing"
)

func assertNoScopeGrantSelection(t *testing.T, resolution tunnel.RouteResolution, selected tunnel.RouteResolutionSelection) {
	t.Helper()
	if selected.Adapter != "" || selected.Enforce || selected.DiagnosticReason != "scope_grant_required" ||
		selected.SecondaryAdapter != "" || len(selected.FallbackAdapters) != 0 || selected.HedgeDelayMS != 0 || selected.TargetEpoch != 0 ||
		selected.TransferTrialAdmission != nil || selected.TransferPathAdmission != nil || !selected.RuleIndexKnown ||
		selected.CatalogIdentitySHA256 == "" || selected.TemplateIdentitySHA256 == "" || selected.OwnerEpoch == "" ||
		selected.NativeEpoch != resolution.AuthoritySource.NativeEpoch || selected.RuleRevision != resolution.AuthoritySource.RuleRevision ||
		selected.ProxyRevision != resolution.AuthoritySource.ProxyRevision || selected.RuleSpace != resolution.RuleSpace || selected.RuleIndex != resolution.RuleIndex ||
		selected.ValidUntilUnixMS <= time.Now().UnixMilli() || selected.PlanIdentitySHA256 != "" || selected.SnapshotGeneration != 0 ||
		selected.TargetScopeIdentity != "" || selected.TargetScopeEpoch != 0 {
		t.Fatalf("ungranted diagnostic decline carried execution authority or lost actual source facts: %+v", selected)
	}
}

func TestNoScopeGrantSelectorIgnoresRetainedLegacyHotAndTrialPayloads(t *testing.T) {
	_, resolutions := noScopeGrantPipelineFixture(t)
	installed := installedRoutePlanSnapshot.Load()
	resolution := resolutions["AUTO"]
	target, err := routeResolutionTarget(resolution, time.Now().UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	key, err := catalogExecutionHotKey(resolution.RuleSpace, resolution.RuleIndex, resolution.RuleFingerprint, resolution.OriginalAdapter, target.Identity)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a retained in-memory hot payload from the old authority rules.
	// This is not a newly canonicalized grant or genuine trial issuance.
	template := installed.catalog.templates[resolution.OriginalAdapter]
	installed.catalog.hot[key] = routing.RouteCatalogTargetPlan{Binding: routing.RouteObservedBinding{TargetEpoch: 99},
		Plan: routing.RoutePlan{Primary: template.OriginalPath, OrderedCandidates: []routing.BoundPathRef{{Type: routing.PathTypeDirect}},
			ValidUntilUnixMS: template.ValidUntilUnixMS}, PlanIdentitySHA256: "old-hot-plan",
		TransferTrial: &routing.RouteTransferTrial{IdentitySHA256: "old-trial"}, TransferPathGuard: &routing.RouteTransferPathGuard{}}
	for _, state := range []routing.AutomaticRoutingState{"", routing.AutomaticRoutingLegacy, routing.AutomaticRoutingMigrationRequired} {
		installed.snapshot.CatalogExecution.AutomaticRoutingState = state
		assertNoScopeGrantSelection(t, resolution, selectInstalledRoutePlan(resolution))
	}
}

func TestNoScopeGrantLegacySnapshotsCannotEnforceFallbackOrTargetPayload(t *testing.T) {
	clearInstalledRoutePlanSnapshot()
	t.Cleanup(clearInstalledRoutePlanSnapshot)
	snapshot := targetExecutionSnapshot(t)
	if _, err := installRoutePlanSnapshot(mobileRoutePlanSnapshotPayload(t, snapshot)); err != nil {
		t.Fatal(err)
	}
	resolution := tunnel.RouteResolution{Kind: tunnel.RouteResolutionProfileFallback, Mode: "rule", OriginalAdapter: routePlanPathTag(snapshot.DefaultEntry.Constraint.OriginalPath),
		RuleFingerprint: snapshot.DefaultEntry.Constraint.MatchedRuleFingerprint, Host: "beta.example", HostSource: "explicit", HostConfidence: "observed", DestinationPort: 443, Network: "tcp"}
	selected := selectInstalledRoutePlan(resolution)
	if selected.Enforce || selected.Adapter != "" || selected.SecondaryAdapter != "" || selected.TargetEpoch != 0 || selected.DiagnosticReason != "scope_grant_required" {
		t.Fatalf("legacy snapshot invented enhancement authority: %+v", selected)
	}
}

func TestNoScopeGrantSelectorStillDeclinesLocalAndStaleNativeSources(t *testing.T) {
	_, resolutions := noScopeGrantPipelineFixture(t)
	for name, mutate := range map[string]func(*tunnel.RouteResolution){
		"private-ip":    func(r *tunnel.RouteResolution) { r.DestinationIP = "192.168.1.1" },
		"local-host":    func(r *tunnel.RouteResolution) { r.Host = "printer.local" },
		"foreign-owner": func(r *tunnel.RouteResolution) { r.AuthoritySource.NativeEpoch++ },
		"foreign-rule":  func(r *tunnel.RouteResolution) { r.RuleIndex += 999 },
	} {
		t.Run(name, func(t *testing.T) {
			resolution := resolutions["AUTO"]
			mutate(&resolution)
			selection := selectInstalledRoutePlan(resolution)
			if selection.Adapter != "" || selection.Enforce || selection.CatalogIdentitySHA256 != "" {
				t.Fatalf("invalid flow acquired observation/route capability: %+v", selection)
			}
		})
	}
}

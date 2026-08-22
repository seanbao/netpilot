from pathlib import Path
import tempfile
import unittest

from scripts.assert_adaptive_routing_architecture import check


REPOSITORY = Path(__file__).resolve().parents[2]


class AdaptiveRoutingArchitectureTest(unittest.TestCase):
    def test_current_repository_has_one_planner_and_only_registered_legacy_debt(self) -> None:
        self.assertEqual([], check(REPOSITORY))

    def test_second_production_planner_is_rejected(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "internal/appservice/another_plan.go",
                "package appservice\nfunc PlanRuntimePath() {}\n",
            )
            violations = check(root)
            self.assertTrue(
                any("exactly one production PlanRuntimePath owner" in item.detail for item in violations)
            )

    def test_data_plane_cannot_branch_on_builtin_policy_identity(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "mobile/mihomo/selector.go",
                'package mihomo\nconst selected = "smart-balanced-v1"\n',
            )
            violations = check(root)
            self.assertTrue(any("must not branch on built-in policy ID" in item.detail for item in violations))

    def test_legacy_strategy_or_reload_debt_cannot_expand(self) -> None:
        with self.fixture() as root:
            path = root / "internal/appservice/decision_engine.go"
            path.write_text(
                path.read_text(encoding="utf-8") + "\nfunc second() { switch policy.Strategy { } }\n",
                encoding="utf-8",
            )
            violations = check(root)
            self.assertTrue(any("legacy strategy branch" in item.detail for item in violations))

    def test_second_canonical_compiler_or_strategy_field_is_rejected(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "internal/routing/second.go",
                "package routing\nfunc CompileCanonicalPolicy() {}\n",
            )
            types = root / "internal/routing/types.go"
            types.write_text(
                types.read_text(encoding="utf-8").replace(
                    "type CanonicalPolicySpec struct {",
                    "type CanonicalPolicySpec struct {\nStrategy string",
                ),
                encoding="utf-8",
            )
            violations = check(root)
            self.assertTrue(any("exactly one production CompileCanonicalPolicy" in item.detail for item in violations))
            self.assertTrue(any("never built-in identity, mode, or strategy" in item.detail for item in violations))

    def test_canonical_policy_cannot_drop_boundary_scope_or_enforcement(self) -> None:
        with self.fixture() as root:
            types = root / "internal/routing/types.go"
            types.write_text(
                types.read_text(encoding="utf-8")
                .replace("AdaptiveScope string; ", "")
                .replace("EnforcementMode string; ", ""),
                encoding="utf-8",
            )
            violations = check(root)
            self.assertTrue(any("must retain boundary-aware field AdaptiveScope" in item.detail for item in violations))
            self.assertTrue(any("must retain boundary-aware field EnforcementMode" in item.detail for item in violations))

    def test_second_rank_or_strategy_branch_in_rank_is_rejected(self) -> None:
        with self.fixture() as root:
            self.write(root, "internal/routing/second_rank.go", "package routing\nfunc Rank() {}\n")
            rank = root / "internal/routing/rank.go"
            rank.write_text(
                rank.read_text(encoding="utf-8") + "\nfunc bad() { switch value.Strategy {} }\n",
                encoding="utf-8",
            )
            violations = check(root)
            self.assertTrue(any("exactly one production Rank owner" in item.detail for item in violations))
            self.assertTrue(any("never branch on strategy" in item.detail for item in violations))

    def test_second_rule_constraint_owner_or_all_rules_scope_is_rejected(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "internal/routing/second_constraint.go",
                'package routing\nfunc ResolveRuleConstraint() {}\nconst scope = "all_rules"\n',
            )
            violations = check(root)
            self.assertTrue(any("exactly one production ResolveRuleConstraint owner" in item.detail for item in violations))
            self.assertTrue(any("must not expose an all-rules adaptive scope" in item.detail for item in violations))

    def test_mihomo_rule_resolution_has_one_observation_only_owner(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "third_party/mihomo/tunnel/second_resolution.go",
                "package tunnel\nfunc publishRouteResolution() { DialContext() }\n",
            )
            violations = check(root)
            self.assertTrue(any("exactly one typed publishRouteResolution owner" in item.detail for item in violations))

            second = root / "third_party/mihomo/tunnel/second_resolution.go"
            second.unlink()
            tunnel = root / "third_party/mihomo/tunnel/tunnel.go"
            tunnel.write_text(
                tunnel.read_text(encoding="utf-8").replace(
                    "applyRouteResolutionSelection()\n}",
                    "applyRouteResolutionSelection()\napplyRouteResolutionSelection()\n}",
                ),
                encoding="utf-8",
            )
            violations = check(root)
            self.assertTrue(any("published only at the two terminal paths" in item.detail for item in violations))

    def test_data_plane_resolution_cannot_claim_constraint_source_or_candidates(self) -> None:
        with self.fixture() as root:
            owner = root / "internal/routing/rule_constraint.go"
            owner.write_text(
                owner.read_text(encoding="utf-8").replace(
                    "type RuleResolutionEvidence struct { Kind string }",
                    "type RuleResolutionEvidence struct { Kind string; Source string; CandidatePaths []string }",
                ),
                encoding="utf-8",
            )
            violations = check(root)
            self.assertTrue(any("constraint source and candidate metadata remain Core-owned" in item.detail for item in violations))

    def test_second_snapshot_builder_or_missing_capacity_is_rejected(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "internal/routing/second_snapshot.go",
                "package routing\nfunc BuildRoutePlanSnapshot() {}\n",
            )
            violations = check(root)
            self.assertTrue(any("exactly one production BuildRoutePlanSnapshot owner" in item.detail for item in violations))

            second = root / "internal/routing/second_snapshot.go"
            second.unlink()
            snapshot = root / "internal/routing/route_plan_snapshot.go"
            snapshot.write_text(
                snapshot.read_text(encoding="utf-8").replace(
                    "MaxRoutePlanSnapshotPlans             = 4_096",
                    "MaxRoutePlanSnapshotPlans             = 40_960",
                ),
                encoding="utf-8",
            )
            violations = check(root)
            self.assertTrue(any("omitted bounded canonical invariant" in item.detail for item in violations))

    def test_second_core_snapshot_composition_owner_is_rejected(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "internal/appservice/second_snapshot.go",
                "package appservice\nfunc BuildRuntimeRoutePlanSnapshot() {}\n",
            )
            violations = check(root)
            self.assertTrue(any("exactly one Core RoutePlanSnapshot composition owner" in item.detail for item in violations))

    def test_automatic_probe_cannot_restore_business_host_http_delay(self) -> None:
        with self.fixture() as root:
            monitor = root / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "RuntimeConnectionMonitor.kt"
            )
            monitor.write_text(
                monitor.read_text(encoding="utf-8") +
                '\nval legacy = MihomoDelayProbeRequest(targetURL = "https://business.example/")\n',
                encoding="utf-8",
            )
            violations = check(root)
            self.assertTrue(any("must not restore business-host HTTP probing" in item.detail for item in violations))

    def test_snapshot_install_cannot_reload_or_lose_atomic_owner(self) -> None:
        with self.fixture() as root:
            owner = root / "mobile/mihomo/route_plan_snapshot.go"
            owner.write_text(
                owner.read_text(encoding="utf-8") + "\nfunc bad() { ReloadConfig() }\n",
                encoding="utf-8",
            )
            violations = check(root)
            self.assertTrue(any("must not execute a second route pipeline" in item.detail for item in violations))

    def test_snapshot_selector_cannot_rank_on_the_data_plane(self) -> None:
        with self.fixture() as root:
            owner = root / "mobile/mihomo/route_plan_snapshot.go"
            owner.write_text(
                owner.read_text(encoding="utf-8") + "\nfunc badSelector() { routing.Rank() }\n",
                encoding="utf-8",
            )
            violations = check(root)
            self.assertTrue(any("must not execute a second route pipeline" in item.detail for item in violations))

    def test_retired_decision_cache_execution_path_cannot_return(self) -> None:
        with self.fixture() as root:
            compiler = root / "internal/compiler/mihomo/compiler.go"
            compiler.write_text('add("decision_cache", value)', encoding="utf-8")
            violations = check(root)
            self.assertTrue(any("retired dynamic DecisionCache execution path was restored" in item.detail for item in violations))

    def test_op123_cannot_reintroduce_host_projected_policy(self) -> None:
        with self.fixture() as root:
            host = root / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidHostInternalRuntimeCore.kt"
            )
            host.write_text(
                host.read_text(encoding="utf-8") +
                "\nfun legacy() = setSnapshot(it.toPlanningSnapshot())\n",
                encoding="utf-8",
            )
            violations = check(root)
            self.assertTrue(any("must not reintroduce Host-projected policy" in item.detail for item in violations))

    def test_ar7_flutter_cannot_invent_policy_or_cache_route_authority(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "ui/flutter/lib/home/adaptive_routing_status_card.dart",
                "PolicyWeights duplicated; switch (policy.strategy) {}\n",
            )
            self.write(
                root,
                "ui/flutter/lib/diagnostics/rule_explanation.dart",
                "layer: RuleExplanationLayer.decisionCache\n",
            )
            violations = check(root)
            self.assertTrue(any("not duplicate policy parameters" in item.detail for item in violations))
            self.assertTrue(any("path-learning records as executable" in item.detail for item in violations))

    def test_product_surfaces_cannot_restore_cache_rules_or_reload_copy(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "ui/flutter/lib/diagnostics/effective_rule_stack.dart",
                "key: EffectiveLayerKey.decisionCache\nconfig.decisionCache.length\n",
            )
            violations = check(root)
            self.assertTrue(any("executable rule stack" in item.detail for item in violations))

    def test_ordinary_home_cannot_guess_a_route_from_candidates(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "ui/flutter/lib/home/simple_home_page.dart",
                "final route = config.availablePaths.first;\n",
            )
            violations = check(root)
            self.assertTrue(any("must not guess a route" in item.detail for item in violations))

    def test_ar7_typed_policy_route_and_migration_models_are_required(self) -> None:
        with self.fixture() as root:
            self.write(root, "contracts/netpilot/v1/read_models.proto", "message LegacyOnly {}\n")
            violations = check(root)
            self.assertTrue(any("AR7 typed UI read model" in item.detail for item in violations))

    def test_ar7_migration_must_reuse_fenced_builtin_selection(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "ui/flutter/lib/home/home_controller_runtime_actions.dart",
                "migrateAdaptiveRoutingPolicy() { preview.behaviorEquivalent; }\n",
            )
            violations = check(root)
            self.assertTrue(any("fenced atomic selection" in item.detail for item in violations))

    def test_ar7_new_profiles_cannot_recreate_v1_migration_debt(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "ui/flutter/lib/bridge/control_v1_client.dart",
                "const ref = BuiltInPolicyRef(id: 'smart-balanced-v1', version: 1);\n",
            )
            violations = check(root)
            self.assertTrue(any("must select the current v2 model" in item.detail for item in violations))

    def fixture(self):
        temporary = tempfile.TemporaryDirectory()
        root = Path(temporary.name)
        self.addCleanup(temporary.cleanup)

        self.write(
            root,
            "internal/appservice/runtime_plan.go",
            "package appservice\nfunc PlanRuntimePath(req any) any { return routing.Rank(input) }\n",
        )
        self.write(
            root,
            "internal/appservice/runtime_route_plan_snapshot.go",
            "package appservice\n"
            "func BuildRuntimeRoutePlanSnapshot() {\n"
            "routing.RouteEnforcementEnforce\n"
            "routing.RouteEnforcementEnforce\n"
            "routing.ResolveRuleConstraint()\n"
            "routing.ResolveRuleConstraint()\n"
            "routing.Rank()\n"
            "routing.Rank()\n"
            "routing.BuildRoutePlanSnapshot()\n"
            "}\n",
        )
        self.write(
            root,
            "internal/controlv1/runtime_host_operations.go",
            "package controlv1\n"
            "var state = e.Service.RuntimeConfig(ctx, request)\n"
            "var retired = request.GetSnapshot() != nil\n"
            "var plan = appservice.PlanRuntimePath(request)\n",
        )
        self.write(
            root,
            "contracts/netpilot/v1/common.proto",
            "enum Operation { OPERATION_PLAN_RUNTIME_PATHS = 123; OPERATION_BUILD_ROUTE_PLAN_SNAPSHOT = 133; }\n",
        )
        self.write(
            root,
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/RuntimeConnectionMonitor.kt",
            "class RuntimeConnectionMonitor(\n"
            "  private val runtimePathPlanner: AndroidRuntimePathPlanningPort,\n"
            "  private val probe = MihomoConnectProbeClient()::probe,\n"
            ") { fun run() {\n"
            "runtimePathPlanner.plan(snapshot, host)\n"
            "routePlan.primary\nroutePlan.secondary\n"
            "probeEnvironment(context)\nprobeGate.tryStartProbe(key, environment)\n"
            "scheduleRoutePlanSnapshotInstall()\n"
            "core.build(snapshot)\n"
            "installer.install(built.canonicalPayload, built.expectation)\n"
            "built.sourceStateVersion != snapshot.stateVersion\n"
            "built.planningNetworkContext != plannedNetwork\n"
            "} }\n",
        )
        self.write(
            root,
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidHostInternalRuntimeCore.kt",
            "class Core {\n"
            "  fun plan(snapshot: AndroidRuntimeSnapshot) = setContext(it.toPlanningContext(value))\n"
            "  fun snapshot() { Operation.OPERATION_BUILD_ROUTE_PLAN_SNAPSHOT; setBuildRoutePlanSnapshot(request); validateRoutePlanSnapshotResponse(); AndroidRoutePlanSnapshotExpectation() }\n"
            "  private fun AndroidRuntimeSnapshot.toPlanningContext(value: Any): RuntimePathPlanningContext = TODO()\n"
            "}\n"
            "data class Decision(val routePlan: RuntimeRoutePlanEvidence?)\n",
        )
        self.write(
            root,
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/RuntimePathSelector.kt",
            "data class Decision(val routePlan: RuntimeRoutePlanEvidence?)\n",
        )
        debt_sources = {
            "internal/appservice/decision_engine.go":
                "package appservice\nfunc selectPath() { return rankLegacyDecisionPath(input) }\n",
            "internal/appservice/legacy_rank_adapter.go":
                "package appservice\nfunc rankLegacyDecisionPath() { routing.Rank(input) }\n",
            "internal/compiler/mihomo/compiler.go": "package mihomo\n",
            "internal/appservice/runtime_reporting.go": "package appservice\n",
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidMainActivityComposition.kt":
                "coreRuntimeCommitStager.stage(commit)",
        }
        for path, source in debt_sources.items():
            self.write(root, path, source)

        routing_sources = {
            "internal/routing/types.go": (
                "package routing\n"
                "type CanonicalPolicySpec struct { AdaptiveScope string; EnforcementMode string; AllowedPaths []string }\n"
                "type PathGraph struct { Roots []string }\n"
            ),
            "internal/routing/rank_types.go":
                "package routing\ntype RoutePlan struct { Paths []string }\n",
            "internal/routing/rank_prepare.go":
                "package routing\nfunc PrepareRankContext() {}\n",
            "internal/routing/rank.go":
                "package routing\nfunc Rank() {}\n",
            "internal/routing/path_graph.go":
                "package routing\nfunc BuildPathGraph() {}\n",
            "internal/routing/policy_compile.go": (
                "package routing\n"
                "func CompileCanonicalPolicy() {}\n"
                "func normalizeLegacyStrategy() {}\n"
            ),
            "internal/routing/canonical.go":
                "package routing\nfunc ValidateCanonicalPolicySpec() {}\n",
            "internal/routing/rule_constraint.go": (
                "package routing\n"
                "type RuleConstraint struct { Class string }\n"
                "type RuleResolutionEvidence struct { Kind string }\n"
                "func ResolveRuleConstraint() {}\n"
                "func BuildCandidateScope() {}\n"
            ),
            "internal/routing/route_plan_snapshot.go": (
                "package routing\n"
                "const MaxRoutePlanSnapshotPlans             = 4_096\n"
                "const MaxRoutePlanSnapshotBytes             = 1024 * 1024\n"
                "type RoutePlanSnapshot struct { PlanIdentitySHA256 string; DroppedPlanCount int }\n"
                "func BuildRoutePlanSnapshot() { BuildCandidateScope() }\n"
                "func ValidateRoutePlanSnapshot() {}\n"
                "func CanonicalRoutePlanSnapshotBytes() { routePlanSnapshotContentSHA256() }\n"
                "func ParseCanonicalRoutePlanSnapshot() {}\n"
            ),
        }
        for path, source in routing_sources.items():
            self.write(root, path, source)

        self.write(
            root,
            "third_party/mihomo/tunnel/route_resolution.go",
            "package tunnel\n"
            "type RouteResolution struct { Kind string }\n"
            "func SetRouteResolutionObserver() {}\n"
            "func publishRouteResolution() {}\n"
            "func SetRouteResolutionSelector() {}\n"
            "func applyRouteResolutionSelection() {\n"
            "SecondaryAdapter\nFallbackAdapters\n"
            "metadata.NetWork != C.TCP\n"
            "metadata.RoutePlanSecondaryAdapter = selection.SecondaryAdapter\n"
            "}\n",
        )
        self.write(
            root,
            "third_party/mihomo/tunnel/tunnel.go",
            "package tunnel\n"
            "func resolveMetadata() {\n"
            "publishRouteResolution()\n"
            "applyRouteResolutionSelection()\n"
            "publishRouteResolution()\n"
            "applyRouteResolutionSelection()\n"
            "}\n"
            "func handleTCPConn() {\n"
            "dialTCPRoutePlan()\n"
            "completeTCPRouteHandshake()\n"
            "RememberClosedInfo\n"
            "}\n",
        )
        self.write(
            root,
            "third_party/mihomo/tunnel/route_dial.go",
            "package tunnel\n"
            "func dialTCPRoutePlan() {\n"
            "results := make(chan tcpRouteDialResult, 2)\n"
            "time.NewTimer(time.Duration(metadata.RoutePlanHedgeDelayMS))\n"
            "startSecondary()\n"
            "routePlanFallbackProxies(metadata, primary, secondary)\n"
            "}\n"
            "func completeTCPRouteHandshake() { remote.Write(peekBytes) }\n",
        )
        self.write(
            root,
            "mobile/mihomo/connect_probe.go",
            "package mihomo\n"
            "const maxConnectProbeCandidates = 2\n"
            "var connectProbeDialSlots = 1\n"
            "func ConnectProbePathsJSON() { context.WithTimeout() }\n",
        )
        self.write(
            root,
            "mobile/mihomo/route_plan_snapshot.go",
            "package mihomo\n"
            "var installed atomic.Pointer[installedRoutePlanSnapshotState]\n"
            "var _ = ErrRoutePlanSnapshotStale\n"
            "var _ = ErrRoutePlanSnapshotConflict\n"
            "var _ = ErrRoutePlanSnapshotOwner\n"
            "var entriesByFingerprint = 1\n"
            "func InstallRoutePlanSnapshotJSON() { routing.ParseCanonicalRoutePlanSnapshot() }\n"
            "func selectInstalledRoutePlan() { entry.Plan.ValidUntilUnixMS <= time.Now().UnixMilli(); entry.Constraint.EnforcementMode == routing.RouteEnforcementEnforce }\n",
        )
        self.write(
            root,
            "mobile/mihomo/mihomo.go",
            "package mihomo\n"
            "func lifecycle() {\n"
            "clearInstalledRoutePlanSnapshot()\n"
            "tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)\n"
            "tunnel.ClearRouteResolutionSelector()\n"
            "clearInstalledRoutePlanSnapshot()\n"
            "clearInstalledRoutePlanSnapshot()\n"
            "clearInstalledRoutePlanSnapshot()\n"
            "}\n",
        )
        self.write(
            root,
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/NetpilotVpnService.kt",
            "class Service {\n"
            "val environment = AndroidRuntimeProbeEnvironmentProvider\n"
            "val core = routePlanSnapshotCore = AndroidProductionRuntimeCorePorts\n"
            "val installer = routePlanSnapshotInstaller = AndroidMihomoRoutePlanSnapshotInstaller()\n"
            "}\n",
        )

        class FixtureContext:
            def __enter__(self_nonlocal):
                return root

            def __exit__(self_nonlocal, exc_type, exc, traceback):
                temporary.cleanup()
                return False

        return FixtureContext()

    @staticmethod
    def write(root: Path, relative: str, content: str) -> None:
        path = root / relative
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding="utf-8")


if __name__ == "__main__":
    unittest.main()

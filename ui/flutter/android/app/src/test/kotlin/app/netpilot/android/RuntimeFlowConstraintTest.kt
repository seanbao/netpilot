package app.netpilot.android

import app.netpilot.contract.v1.RoutePlanReasonCode
import app.netpilot.contract.v1.RuntimePathPlanSource
import org.junit.Assert.assertEquals
import org.junit.Test

class RuntimeFlowConstraintTest {
    @Test
    fun `only real fallback or Core-selected overlay enters adaptive learning`() {
        val cases = listOf(
            Case("imported concrete", "concrete_rule", "rule", RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY, RuntimeFlowConstraintClass.Fixed),
            Case("profile final", "profile_fallback", "rule", RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY, RuntimeFlowConstraintClass.Fallback),
            Case("provably unmatched", "unmatched", "rule", RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY, RuntimeFlowConstraintClass.Fallback),
            Case("selected concrete", "concrete_rule", "rule", RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY, RuntimeFlowConstraintClass.Adaptive),
            Case("selected match", "profile_fallback", "rule", RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY, RuntimeFlowConstraintClass.Adaptive),
            Case("fixed overlay", "concrete_rule", "rule", RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY_FIXED, RuntimeFlowConstraintClass.Fixed),
            Case("direct mode", "engine_mode", "direct", RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY, RuntimeFlowConstraintClass.Fixed),
            Case("global mode", "engine_mode", "global", RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY, RuntimeFlowConstraintClass.Fixed),
            Case("special proxy", "special_proxy", "rule", RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY, RuntimeFlowConstraintClass.Fixed),
            Case("available paths", "unmatched", "rule", RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_AVAILABLE_PATHS, RuntimeFlowConstraintClass.Fixed),
        )
        cases.forEach { case ->
            assertEquals(
                case.name,
                case.expected,
                runtimeFlowConstraintClass(
                    snapshot(kind = case.kind, mode = case.mode),
                    decision(case.source),
                ),
            )
        }
    }

    @Test
    fun `missing forged or mismatched data-plane evidence fails closed`() {
        val adaptive = decision(RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY)
        assertEquals(
            RuntimeFlowConstraintClass.Fixed,
            runtimeFlowConstraintClass(snapshot(fingerprint = ""), adaptive),
        )
        assertEquals(
            RuntimeFlowConstraintClass.Fixed,
            runtimeFlowConstraintClass(snapshot(fingerprint = "sha256:${"A".repeat(64)}"), adaptive),
        )
        assertEquals(
            RuntimeFlowConstraintClass.Fixed,
            runtimeFlowConstraintClass(snapshot(originalAdapter = "Other"), adaptive),
        )
        assertEquals(
            RuntimeFlowConstraintClass.Fixed,
            runtimeFlowConstraintClass(snapshot(), adaptive.copy(routePlan = null)),
        )
    }

    @Test
    fun `verified secondary winner remains inside the same adaptive constraint`() {
        val fallback = decision(RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY)
        val routePlan = requireNotNull(fallback.routePlan).copy(
            secondary = AndroidRuntimePath("direct"),
            hedgeDelayMS = 150L,
            eligibleCandidateCount = 2L,
        )
        val decision = fallback.copy(routePlan = routePlan)
        val secondaryWinner = snapshot(
            kind = "profile_fallback",
            originalAdapter = "Proxy",
            outbound = "DIRECT",
            routePlanRecommendedAdapter = "Proxy",
            routePlanWinnerAdapter = "DIRECT",
            routePlanGeneration = 1L,
        )

        assertEquals(
            RuntimeFlowConstraintClass.Fallback,
            runtimeFlowConstraintClass(secondaryWinner, decision),
        )
        assertEquals(
            RuntimeFlowConstraintClass.Fixed,
            runtimeFlowConstraintClass(
                secondaryWinner.copy(routePlanWinnerAdapter = "Other", outbound = "Other"),
                decision,
            ),
        )
        assertEquals(
            RuntimeFlowConstraintClass.Fixed,
            runtimeFlowConstraintClass(secondaryWinner.copy(routePlanGeneration = 2L), decision),
        )
    }

    private fun snapshot(
        kind: String = "concrete_rule",
        mode: String = "rule",
        fingerprint: String = "sha256:${"a".repeat(64)}",
        originalAdapter: String = "Proxy",
        outbound: String = "Proxy",
        routePlanRecommendedAdapter: String = "",
        routePlanWinnerAdapter: String = "",
        routePlanGeneration: Long = 0L,
    ) = RuntimeConnectionSnapshot(
        id = "connection",
        state = "closed",
        closed = true,
        host = "example.com",
        destination = "example.com:443",
        rule = "DOMAIN,example.com",
        outbound = outbound,
        outboundType = "proxy",
        chain = listOf("Proxy"),
        upload = 1L,
        download = 0L,
        createdAt = 1L,
        closedAt = 2L,
        destinationPort = 443,
        routeResolutionKind = kind,
        routeResolutionMode = mode,
        routeOriginalAdapter = originalAdapter,
        routeRuleFingerprint = fingerprint,
        routePlanRecommendedAdapter = routePlanRecommendedAdapter,
        routePlanWinnerAdapter = routePlanWinnerAdapter,
        routePlanGeneration = routePlanGeneration,
    )

    private fun decision(source: RuntimePathPlanSource) = RuntimePathPlanDecision(
        selection = RuntimePathSelection(listOf(AndroidRuntimePath("proxy_group", "Proxy")), source),
        matchKey = RuntimeMatchKey("DOMAIN", "example.com"),
        probePolicy = RuntimeProbePolicy(true, "error", 2, 5_000, "auto"),
        routePlan = RuntimeRoutePlanEvidence(
            primary = AndroidRuntimePath("proxy_group", "Proxy"),
            secondary = null,
            hedgeDelayMS = 0L,
            confidenceBPS = 0L,
            reasonCode = RoutePlanReasonCode.ROUTE_PLAN_REASON_CODE_ONLY_ELIGIBLE_PATH,
            validUntilUnixMS = Long.MAX_VALUE,
            generation = 1L,
            graphGeneration = 1L,
            graphSHA256 = "sha256:${"b".repeat(64)}",
            policySHA256 = "sha256:${"c".repeat(64)}",
            eligibleCandidateCount = 1L,
            networkContextID = "network:test",
        ),
    )

    private data class Case(
        val name: String,
        val kind: String,
        val mode: String,
        val source: RuntimePathPlanSource,
        val expected: RuntimeFlowConstraintClass,
    )
}

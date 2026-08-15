package app.netpilot.android

import app.netpilot.contract.v1.RuntimePathPlanSource
import app.netpilot.contract.v1.RoutePlanReasonCode

internal data class RuntimePathSelection(
    val paths: List<AndroidRuntimePath>,
    val source: RuntimePathPlanSource,
)

internal data class RuntimeProbePolicy(
    val enabled: Boolean,
    val logLevel: String,
    val suspectThreshold: Int,
    val probeTimeoutMS: Int,
    val probeExpected: String,
)

internal data class RuntimeMatchKey(
    val kind: String,
    val value: String,
) {
    fun cacheKey(): String = kind + "\u0000" + value
}

internal data class RuntimePathPlanDecision(
    val selection: RuntimePathSelection,
    val matchKey: RuntimeMatchKey,
    val probePolicy: RuntimeProbePolicy,
    val routePlan: RuntimeRoutePlanEvidence? = null,
    val networkContext: AndroidRoutingNetworkContext? = null,
)

internal data class RuntimeRoutePlanEvidence(
    val primary: AndroidRuntimePath,
    val secondary: AndroidRuntimePath?,
    val hedgeDelayMS: Long,
    val confidenceBPS: Long,
    val reasonCode: RoutePlanReasonCode,
    val validUntilUnixMS: Long,
    val generation: Long,
    val graphGeneration: Long,
    val graphSHA256: String,
    val policySHA256: String,
    val eligibleCandidateCount: Long,
    val networkContextID: String,
)

/** Core owns policy/rule interpretation; Android only consumes its strict protobuf decision. */
internal object RuntimePathSelector {
    fun select(data: AndroidRuntimeSnapshot, host: String): RuntimePathSelection =
        plan(data, host).selection

    fun matchKey(data: AndroidRuntimeSnapshot?, host: String): RuntimeMatchKey =
        plan(data, host).matchKey

    fun probePolicy(data: AndroidRuntimeSnapshot): RuntimeProbePolicy =
        plan(data, "").probePolicy

    fun plan(data: AndroidRuntimeSnapshot?, host: String): RuntimePathPlanDecision =
        AndroidProductionRuntimeCorePorts.plan(data, host)
}

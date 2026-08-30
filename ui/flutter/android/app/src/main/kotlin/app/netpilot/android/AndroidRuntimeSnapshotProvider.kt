package app.netpilot.android

import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.PathRef
import app.netpilot.contract.v1.PathType
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.RuntimeConfigRequest
import app.netpilot.contract.v1.RuntimeConfigResponse
import app.netpilot.contract.v1.RuntimeLogLevel
import app.netpilot.contract.v1.RuntimeStrategy
import app.netpilot.contract.v1.SchemaMetadata
import io.nekohasekai.netpilot.Netpilot
import java.util.UUID

internal data class AndroidRuntimePath(
    val type: String,
    val name: String = "",
) {
    val tag: String
        get() = if (type == "direct") "DIRECT" else name

}

internal data class AndroidRuntimePolicySnapshot(
    val enabled: Boolean,
    val candidatePaths: List<AndroidRuntimePath>,
    val strategy: String,
    val logLevel: String,
    val cacheTTLSeconds: Long,
    val suspectThreshold: Long,
    val probeTimeoutMS: Long,
    val probeExpected: String,
    val bandwidthBytes: Long,
)

internal data class AndroidRuntimeRuleSnapshot(
    val id: String,
    val profileID: String,
    val enabled: Boolean,
    val kind: String,
    val value: String,
    val candidatePaths: List<AndroidRuntimePath>,
    val strategy: String,
    val cacheTTLSeconds: Long,
    val fixedPath: AndroidRuntimePath?,
)

internal data class AndroidRuntimeDecisionSnapshot(
    val matchKind: String,
    val matchValue: String,
    val selectedPath: AndroidRuntimePath,
    val strategy: String,
)

/** Native routing consumers intentionally omit observations, samples and change history. */
internal data class AndroidRuntimeSnapshot(
    val profileID: String,
    val stateVersion: AndroidCoreStateVersion,
    val policy: AndroidRuntimePolicySnapshot,
    val availablePaths: List<AndroidRuntimePath>,
    val rules: List<AndroidRuntimeRuleSnapshot>,
    val decisionCaches: List<AndroidRuntimeDecisionSnapshot>,
    val configurationRevision: String = "",
    val profileContentSHA256: String = "",
    val selectorOverrides: Map<String, String> = emptyMap(),
    val selectorControlRevision: Long = 0L,
) {
    fun decisionCacheSignature(): String = decisionCaches
        .map { cache ->
            listOf(
                cache.matchKind,
                cache.matchValue,
                cache.selectedPath.type,
                cache.selectedPath.name,
                cache.strategy,
            ).joinToString("|")
        }
        .sorted()
        .joinToString("\n")
}

internal fun interface AndroidRuntimeSnapshotProvider {
    fun read(profileID: String): AndroidRuntimeSnapshot
}

/**
 * Typed binary runtime read shared by the connection monitor and manual path diagnostics.
 * The request keeps their previous one-item observation and metric-sample limits.
 */
internal class AndroidControlV1RuntimeSnapshotProvider(
    ensureCoreInitialized: () -> Unit,
    executeCoreControlV1: (ByteArray) -> ByteArray,
    private val nowMs: () -> Long = System::currentTimeMillis,
    private val requestID: () -> String = {
        "native-runtime-${UUID.randomUUID().toString().replace("-", "").lowercase()}"
    },
) : AndroidRuntimeSnapshotProvider {
    private val core = AndroidCoreControlV1RuntimeOperations(
        ensureCoreInitialized = ensureCoreInitialized,
        executeCoreControlV1 = executeCoreControlV1,
        onCommittedRuntimeMutation = {},
    )

    override fun read(profileID: String): AndroidRuntimeSnapshot {
        val now = nowMs()
        val request = RequestEnvelope.newBuilder()
            .setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId(requestID())
            .setDeadlineUnixMs(now + AndroidControlV1Dispatcher.DEFAULT_DEADLINE_MS)
            .setExecute(
                ExecuteRequest.newBuilder().setGetRuntimeConfig(
                    RuntimeConfigRequest.newBuilder()
                        .setProfileId(profileID)
                        .setObservationLimit(RESPONSE_ITEM_LIMIT)
                        .setMetricSampleLimit(RESPONSE_ITEM_LIMIT),
                ),
            )
            .build()
        return map(core.execute(request).getRuntimeConfig)
    }

    private fun map(response: RuntimeConfigResponse): AndroidRuntimeSnapshot {
        if (!response.hasRuntimePolicy()) {
            throw data("get_runtime_config.runtime_policy", "Core runtime snapshot omitted policy")
        }
        val policy = response.runtimePolicy
        validateProfileOwner(
            policy.profileId,
            response.profileId,
            "get_runtime_config.runtime_policy.profile_id",
        )
        if (!policy.hasEnabled()) {
            throw data(
                "get_runtime_config.runtime_policy.enabled",
                "Core runtime policy omitted enabled presence",
            )
        }
        return AndroidRuntimeSnapshot(
            profileID = response.profileId,
            profileContentSHA256 = response.profileContentSha256.takeIf { Regex("sha256:[0-9a-f]{64}").matches(it) }.orEmpty(),
            configurationRevision = response.configurationRevision,
            selectorOverrides = response.selectorOverrides.selectionsList.associate { it.groupName to it.selectedMember },
            selectorControlRevision = response.selectorOverrides.controlRevision,
            stateVersion = if (response.hasStateVersion()) {
                AndroidCoreStateVersion.fromProto(
                    response.stateVersion,
                    "get_runtime_config.state_version",
                )
            } else {
                throw data("get_runtime_config.state_version", "Core runtime snapshot omitted StateVersion")
            },
            policy = AndroidRuntimePolicySnapshot(
                enabled = policy.enabled,
                candidatePaths = policy.candidatePathsList.mapIndexed { index, value ->
                    path(value, "get_runtime_config.runtime_policy.candidate_paths[$index]")
                },
                strategy = strategy(policy.strategyValue, "get_runtime_config.runtime_policy.strategy"),
                logLevel = logLevel(policy.logLevelValue, "get_runtime_config.runtime_policy.log_level"),
                cacheTTLSeconds = policy.cacheTtlSeconds,
                suspectThreshold = Integer.toUnsignedLong(policy.suspectThreshold),
                probeTimeoutMS = Integer.toUnsignedLong(policy.probeTimeoutMs),
                probeExpected = policy.probeExpected,
                bandwidthBytes = policy.bandwidthBytes,
            ),
            availablePaths = response.availablePathsList.mapIndexed { index, value ->
                path(value, "get_runtime_config.available_paths[$index]")
            },
            rules = response.ruleOverlaysList.mapIndexed { index, rule ->
                if (rule.id.isBlank()) {
                    throw data(
                        "get_runtime_config.rule_overlays[$index].id",
                        "Core runtime rule omitted its stable identity",
                    )
                }
                validateProfileOwner(
                    rule.profileId,
                    response.profileId,
                    "get_runtime_config.rule_overlays[$index].profile_id",
                )
                AndroidRuntimeRuleSnapshot(
                    id = rule.id,
                    profileID = rule.profileId,
                    enabled = rule.enabled,
                    kind = rule.kind,
                    value = rule.value,
                    candidatePaths = rule.candidatePathsList.mapIndexed { pathIndex, value ->
                        path(
                            value,
                            "get_runtime_config.rule_overlays[$index].candidate_paths[$pathIndex]",
                        )
                    },
                    strategy = strategy(
                        rule.strategyValue,
                        "get_runtime_config.rule_overlays[$index].strategy",
                    ),
                    cacheTTLSeconds = rule.cacheTtlSeconds,
                    fixedPath = rule.takeIf { it.hasFixedPath() }?.fixedPath?.let { value ->
                        path(value, "get_runtime_config.rule_overlays[$index].fixed_path")
                    },
                )
            },
            decisionCaches = response.decisionCacheList.mapIndexed { index, decision ->
                validateProfileOwner(
                    decision.profileId,
                    response.profileId,
                    "get_runtime_config.decision_cache[$index].profile_id",
                )
                if (!decision.hasSelectedPath()) {
                    throw data(
                        "get_runtime_config.decision_cache[$index].selected_path",
                        "Core decision cache omitted selected path",
                    )
                }
                AndroidRuntimeDecisionSnapshot(
                    matchKind = decision.matchKind,
                    matchValue = decision.matchValue,
                    selectedPath = path(
                        decision.selectedPath,
                        "get_runtime_config.decision_cache[$index].selected_path",
                    ),
                    strategy = strategy(
                        decision.strategyValue,
                        "get_runtime_config.decision_cache[$index].strategy",
                    ),
                )
            },
        )
    }

    private fun path(value: PathRef, field: String): AndroidRuntimePath = when (value.type) {
        PathType.PATH_TYPE_DIRECT -> {
            if (value.name.isNotEmpty()) {
                throw data("$field.name", "direct path must not carry a name")
            }
            AndroidRuntimePath(type = "direct")
        }
        PathType.PATH_TYPE_PROXY_GROUP -> AndroidRuntimePath(
            type = "proxy_group",
            name = value.name.takeIf(String::isNotBlank)
                ?: throw data("$field.name", "proxy group path omitted its name"),
        )
        PathType.PATH_TYPE_NODE -> AndroidRuntimePath(
            type = "node",
            name = value.name.takeIf(String::isNotBlank)
                ?: throw data("$field.name", "node path omitted its name"),
        )
        PathType.PATH_TYPE_UNSPECIFIED,
        PathType.UNRECOGNIZED,
        null,
        -> throw data("$field.type", "Core returned an unsupported runtime path type")
    }

    private fun logLevel(raw: Int, field: String): String = when (RuntimeLogLevel.forNumber(raw)) {
        RuntimeLogLevel.RUNTIME_LOG_LEVEL_ERROR -> "error"
        RuntimeLogLevel.RUNTIME_LOG_LEVEL_INFO -> "info"
        RuntimeLogLevel.RUNTIME_LOG_LEVEL_DEBUG -> "debug"
        RuntimeLogLevel.RUNTIME_LOG_LEVEL_UNSPECIFIED,
        RuntimeLogLevel.UNRECOGNIZED,
        null,
        -> throw data(field, "Core returned an unsupported runtime log level")
    }

    private fun strategy(raw: Int, field: String): String = when (RuntimeStrategy.forNumber(raw)) {
        RuntimeStrategy.RUNTIME_STRATEGY_BALANCED -> "balanced"
        RuntimeStrategy.RUNTIME_STRATEGY_MANUAL_ORDER -> "manual_order"
        RuntimeStrategy.RUNTIME_STRATEGY_LATENCY_FIRST -> "latency_first"
        RuntimeStrategy.RUNTIME_STRATEGY_BANDWIDTH_FIRST -> "bandwidth_first"
        RuntimeStrategy.RUNTIME_STRATEGY_STICKY -> "sticky"
        RuntimeStrategy.RUNTIME_STRATEGY_UNSPECIFIED,
        RuntimeStrategy.UNRECOGNIZED,
        null,
        -> throw data(field, "Core returned an unsupported runtime strategy")
    }

    private fun validateProfileOwner(actual: String, expected: String, field: String) {
        if (actual != expected) {
            throw data(field, "Core runtime child belongs to a different profile")
        }
    }

    private fun data(field: String, message: String): AndroidControlV1ProviderDataException =
        AndroidControlV1ProviderDataException(field, message)

    private companion object {
        const val RESPONSE_ITEM_LIMIT = 1
    }
}

internal object AndroidNetpilotRuntimeSnapshotProvider : AndroidRuntimeSnapshotProvider {
    private val delegate = AndroidControlV1RuntimeSnapshotProvider(
        // Production callers initialize Core through their process owner first.
        ensureCoreInitialized = {},
        executeCoreControlV1 = Netpilot::executeCoreControlV1,
    )

    override fun read(profileID: String): AndroidRuntimeSnapshot = delegate.read(profileID)
}

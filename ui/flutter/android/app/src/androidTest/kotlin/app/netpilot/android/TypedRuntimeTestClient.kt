package app.netpilot.android

import android.content.Context
import android.os.SystemClock
import app.netpilot.contract.v1.ClearAllDecisionCache
import app.netpilot.contract.v1.ClearDecisionCacheRequest
import app.netpilot.contract.v1.ClearRuntimeDiagnosticsRequest
import app.netpilot.contract.v1.DecisionCacheMatch
import app.netpilot.contract.v1.DeleteRuleOverlayRequest
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.RestoreDecisionCacheRequest
import app.netpilot.contract.v1.RuleOverlay
import app.netpilot.contract.v1.RuleOverlayCommand
import app.netpilot.contract.v1.RuntimeConfigRequest
import app.netpilot.contract.v1.RuntimeConfigResponse
import app.netpilot.contract.v1.RuntimeMatchKind
import app.netpilot.contract.v1.RuntimeMutationResponse
import app.netpilot.contract.v1.RuntimePolicyCommand
import app.netpilot.contract.v1.SchemaMetadata
import app.netpilot.contract.v1.UpdateRuleOverlayCommand
import app.netpilot.contract.v1.UpsertRuleOverlayRequest
import app.netpilot.contract.v1.UpsertCustomRoutingPolicyCommand
import app.netpilot.contract.v1.UpsertRuntimePolicyRequest
import io.nekohasekai.netpilot.Netpilot
import java.util.UUID

/** Shared control.v1 client for Android instrumentation setup and assertions. */
internal class TypedRuntimeTestClient(context: Context) {
    private val applicationContext = context.applicationContext

    init {
        AndroidNetpilotCoreRuntime.ensureInitialized(applicationContext)
    }

    private val core = AndroidCoreControlV1RuntimeOperations(
        ensureCoreInitialized = {
            AndroidNetpilotCoreRuntime.ensureInitialized(applicationContext)
        },
        executeCoreControlV1 = { request -> Netpilot.executeCoreControlV1(request) },
        onCommittedRuntimeMutation = {},
    )

    fun runtimeConfig(
        profileID: String,
        observationLimit: Int = MAX_OBSERVATION_LIMIT,
        metricSampleLimit: Int = MAX_METRIC_SAMPLE_LIMIT,
        changeHistoryLimit: Int = MAX_CHANGE_HISTORY_LIMIT,
        absoluteDeadline: Long = Long.MAX_VALUE,
    ): RuntimeConfigResponse {
        requireProfileID(profileID)
        require(observationLimit in 1..MAX_OBSERVATION_LIMIT) {
            "observationLimit must be in 1..$MAX_OBSERVATION_LIMIT"
        }
        require(metricSampleLimit in 1..MAX_METRIC_SAMPLE_LIMIT) {
            "metricSampleLimit must be in 1..$MAX_METRIC_SAMPLE_LIMIT"
        }
        require(changeHistoryLimit in 1..MAX_CHANGE_HISTORY_LIMIT) {
            "changeHistoryLimit must be in 1..$MAX_CHANGE_HISTORY_LIMIT"
        }

        val execute = ExecuteRequest.newBuilder()
            .setGetRuntimeConfig(
                RuntimeConfigRequest.newBuilder()
                    .setProfileId(profileID)
                    .setObservationLimit(observationLimit)
                    .setMetricSampleLimit(metricSampleLimit)
                    .setChangeHistoryLimit(changeHistoryLimit),
            )
            .build()
        val config = core.execute(readEnvelope(execute, absoluteDeadline)).getRuntimeConfig
        if (absoluteDeadline != Long.MAX_VALUE) check(SystemClock.elapsedRealtime() < absoluteDeadline) {
            "original runtime config read budget exhausted"
        }
        check(config.observationsCount <= observationLimit) {
            "Core returned ${config.observationsCount} observations for limit $observationLimit"
        }
        check(config.metricSamplesCount <= metricSampleLimit) {
            "Core returned ${config.metricSamplesCount} metric samples for limit $metricSampleLimit"
        }
        check(config.changeHistoryCount <= changeHistoryLimit) {
            "Core returned ${config.changeHistoryCount} runtime changes for limit $changeHistoryLimit"
        }
        check(config.observationTotal >= config.observationsCount) {
            "observation total is smaller than the bounded result"
        }
        check(config.metricSampleTotal >= config.metricSamplesCount) {
            "metric sample total is smaller than the bounded result"
        }
        return config
    }

    fun customPolicy(profileID: String, policy: RuntimePolicyCommand, dynamicRules: Boolean = true): UpsertCustomRoutingPolicyCommand {
        val current = runtimeConfig(profileID)
        return UpsertCustomRoutingPolicyCommand.newBuilder().setRuntimePolicy(policy)
            .setDynamicRulesEnabled(dynamicRules)
            .setExpectedProfileContentSha256(current.profileContentSha256)
            .setExpectedCurrentPolicySha256(current.routingPolicy.policySha256).build()
    }

    fun upsertRuntimePolicy(
        profileID: String,
        policy: RuntimePolicyCommand,
        dynamicRules: Boolean = true,
    ): RuntimeConfigResponse {
        requireProfileID(profileID)
        val execute = ExecuteRequest.newBuilder()
            .setUpsertRuntimePolicy(
                UpsertRuntimePolicyRequest.newBuilder()
                    .setProfileId(profileID)
                    .setCustom(customPolicy(profileID, policy, dynamicRules)),
            )
            .build()
        val mutation = executeMutation(execute, Operation.OPERATION_UPSERT_RUNTIME_POLICY)
        return runtimeConfigAfter(profileID, mutation)
    }

    fun createRule(
        profileID: String,
        rule: RuleOverlayCommand,
    ): RuleOverlay {
        requireProfileID(profileID)
        val existingRuleIDs = runtimeConfig(profileID).ruleOverlaysList.mapTo(mutableSetOf()) { it.id }
        val execute = ExecuteRequest.newBuilder()
            .setUpsertRuleOverlay(
                UpsertRuleOverlayRequest.newBuilder()
                    .setProfileId(profileID)
                    .setCreate(rule),
            )
            .build()
        val mutation = executeMutation(execute, Operation.OPERATION_UPSERT_RULE_OVERLAY)
        val created = runtimeConfigAfter(profileID, mutation).ruleOverlaysList
            .filter { it.id !in existingRuleIDs }
        check(created.size == 1) {
            "typed rule create produced ${created.size} new rules for profile $profileID"
        }
        return created.single()
    }

    fun updateRule(
        profileID: String,
        ruleID: String,
        rule: RuleOverlayCommand,
    ): RuleOverlay {
        requireProfileID(profileID)
        requireIdentifier(ruleID, "ruleID")
        val execute = ExecuteRequest.newBuilder()
            .setUpsertRuleOverlay(
                UpsertRuleOverlayRequest.newBuilder()
                    .setProfileId(profileID)
                    .setUpdate(
                        UpdateRuleOverlayCommand.newBuilder()
                            .setRuleId(ruleID)
                            .setRule(rule),
                    ),
            )
            .build()
        val mutation = executeMutation(execute, Operation.OPERATION_UPSERT_RULE_OVERLAY)
        return runtimeConfigAfter(profileID, mutation).ruleOverlaysList.singleOrNull { it.id == ruleID }
            ?: error("updated rule $ruleID was not returned for profile $profileID")
    }

    fun deleteRule(profileID: String, ruleID: String): RuntimeConfigResponse {
        requireProfileID(profileID)
        requireIdentifier(ruleID, "ruleID")
        val execute = ExecuteRequest.newBuilder()
            .setDeleteRuleOverlay(
                DeleteRuleOverlayRequest.newBuilder()
                    .setProfileId(profileID)
                    .setRuleId(ruleID),
            )
            .build()
        val mutation = executeMutation(execute, Operation.OPERATION_DELETE_RULE_OVERLAY)
        return runtimeConfigAfter(profileID, mutation).also { config ->
            check(config.ruleOverlaysList.none { it.id == ruleID }) {
                "deleted rule $ruleID is still present for profile $profileID"
            }
        }
    }

    fun clearAllDecisionCache(profileID: String): RuntimeConfigResponse {
        requireProfileID(profileID)
        val execute = ExecuteRequest.newBuilder()
            .setClearDecisionCache(
                ClearDecisionCacheRequest.newBuilder()
                    .setProfileId(profileID)
                    .setAll(ClearAllDecisionCache.getDefaultInstance()),
            )
            .build()
        val mutation = executeMutation(execute, Operation.OPERATION_CLEAR_DECISION_CACHE)
        return runtimeConfigAfter(profileID, mutation).also { config ->
            check(config.decisionCacheList.isEmpty()) {
                "decision cache was not cleared for profile $profileID"
            }
        }
    }

    fun clearDecisionCache(
        profileID: String,
        matchKind: RuntimeMatchKind,
        matchValue: String,
    ): RuntimeConfigResponse {
        requireProfileID(profileID)
        require(matchKind != RuntimeMatchKind.RUNTIME_MATCH_KIND_UNSPECIFIED) {
            "matchKind must be specified"
        }
        requireIdentifier(matchValue, "matchValue")
        val execute = ExecuteRequest.newBuilder()
            .setClearDecisionCache(
                ClearDecisionCacheRequest.newBuilder()
                    .setProfileId(profileID)
                    .setMatch(
                        DecisionCacheMatch.newBuilder()
                            .setMatchKind(matchKind)
                            .setMatchValue(matchValue),
                    ),
            )
            .build()
        val mutation = executeMutation(execute, Operation.OPERATION_CLEAR_DECISION_CACHE)
        return runtimeConfigAfter(profileID, mutation)
    }

    fun restoreDecisionCache(
        profileID: String,
        runtimeChangeID: String,
    ): RuntimeConfigResponse {
        requireProfileID(profileID)
        requireIdentifier(runtimeChangeID, "runtimeChangeID")
        val execute = ExecuteRequest.newBuilder()
            .setRestoreDecisionCache(
                RestoreDecisionCacheRequest.newBuilder()
                    .setProfileId(profileID)
                    .setRuntimeChangeId(runtimeChangeID),
            )
            .build()
        val mutation = executeMutation(execute, Operation.OPERATION_RESTORE_DECISION_CACHE)
        return runtimeConfigAfter(profileID, mutation)
    }

    fun clearRuntimeDiagnostics(profileID: String): RuntimeConfigResponse {
        requireProfileID(profileID)
        val execute = ExecuteRequest.newBuilder()
            .setClearRuntimeDiagnostics(
                ClearRuntimeDiagnosticsRequest.newBuilder().setProfileId(profileID),
            )
            .build()
        val mutation = executeMutation(execute, Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS)
        return runtimeConfigAfter(profileID, mutation)
    }

    fun runtimeStateVersion(profileID: String): AndroidCoreStateVersion {
        return stateVersion(runtimeConfig(profileID))
    }

    fun stateVersion(config: RuntimeConfigResponse): AndroidCoreStateVersion = canonicalCoreStateVersion(
            present = config.hasStateVersion(),
            version = config.stateVersion,
            field = "get_runtime_config.state_version",
        )

    fun awaitRuntimeConfig(
        profileID: String,
        description: String,
        timeoutMs: Long = RUNTIME_PERSIST_TIMEOUT_MS,
        predicate: (RuntimeConfigResponse) -> Boolean,
    ): RuntimeConfigResponse {
        require(timeoutMs > 0) { "timeoutMs must be positive" }
        val deadlineNanos = System.nanoTime() + timeoutMs * 1_000_000
        var last = runtimeConfig(profileID)
        while (!predicate(last) && System.nanoTime() < deadlineNanos) {
            Thread.sleep(RUNTIME_POLL_INTERVAL_MS)
            last = runtimeConfig(profileID)
        }
        check(predicate(last)) {
            "timed out waiting for $description on profile $profileID; " +
                "StateVersion=${last.stateVersion}, caches=${last.decisionCacheCount}, " +
                "observations=${last.observationTotal}, samples=${last.metricSampleTotal}"
        }
        return last
    }

    fun awaitRuntimeConfigAfter(
        profileID: String,
        previous: AndroidCoreStateVersion,
        description: String,
        predicate: (RuntimeConfigResponse) -> Boolean,
    ): RuntimeConfigResponse = awaitRuntimeConfig(profileID, description) { snapshot ->
        val current = stateVersion(snapshot)
        current.sameLineage(previous) && current.generation > previous.generation && predicate(snapshot)
    }

    fun prepareTunnelArtifact(
        profileID: String,
        minimumStateVersion: AndroidCoreStateVersion = runtimeStateVersion(profileID),
    ): AndroidPreparedTunnelArtifact = AndroidTunnelArtifactPreparer(
        core = core,
        routingPolicyAuthorityAdopted = { true },
    ).prepare(
        AndroidTunnelArtifactRequest(
            profileID = profileID,
            minimumStateVersion = minimumStateVersion,
            // Current connected tests always create a versioned Core-owned policy. This value is
            // only the unreachable legacy fallback; OP110 supplies the actual policy fence.
            smartRouting = true,
            clashPort = 0,
        ),
    )

    private fun runtimeConfigAfter(
        profileID: String,
        mutation: RuntimeMutationResponse,
    ): RuntimeConfigResponse = runtimeConfig(profileID).also { config ->
        val configVersion = canonicalCoreStateVersion(
            present = config.hasStateVersion(),
            version = config.stateVersion,
            field = "get_runtime_config.state_version",
        )
        val mutationVersion = canonicalCoreStateVersion(
            present = mutation.mutation.hasStateVersion(),
            version = mutation.mutation.stateVersion,
            field = "runtime_mutation.mutation.state_version",
        )
        check(configVersion.covers(mutationVersion)) {
            "runtime read StateVersion $configVersion does not cover committed mutation $mutationVersion"
        }
    }

    private fun executeMutation(
        execute: ExecuteRequest,
        operation: Operation,
    ): RuntimeMutationResponse {
        val envelope = mutationEnvelope(execute, operation)
        val response = core.execute(envelope)
        return when (execute.operationCase) {
            ExecuteRequest.OperationCase.UPSERT_RUNTIME_POLICY -> response.upsertRuntimePolicy
            ExecuteRequest.OperationCase.UPSERT_RULE_OVERLAY -> response.upsertRuleOverlay
            ExecuteRequest.OperationCase.DELETE_RULE_OVERLAY -> response.deleteRuleOverlay
            ExecuteRequest.OperationCase.CLEAR_DECISION_CACHE -> response.clearDecisionCache
            ExecuteRequest.OperationCase.RESTORE_DECISION_CACHE -> response.restoreDecisionCache
            ExecuteRequest.OperationCase.CLEAR_RUNTIME_DIAGNOSTICS -> response.clearRuntimeDiagnostics
            else -> error("unsupported typed runtime test mutation: ${execute.operationCase}")
        }
    }

    private fun readEnvelope(execute: ExecuteRequest, absoluteDeadline: Long = Long.MAX_VALUE): RequestEnvelope {
        val now = System.currentTimeMillis()
        val remaining = if (absoluteDeadline == Long.MAX_VALUE) REQUEST_TIMEOUT_MS else {
            minOf(REQUEST_TIMEOUT_MS, absoluteDeadline - SystemClock.elapsedRealtime()).also {
                check(it > 0 && !Thread.currentThread().isInterrupted) { "original runtime config read budget exhausted" }
            }
        }
        return RequestEnvelope.newBuilder()
            .setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId(requestID())
            .setDeadlineUnixMs(now + remaining)
            .setExecute(execute)
            .build()
    }

    private fun mutationEnvelope(
        execute: ExecuteRequest,
        operation: Operation,
    ): RequestEnvelope {
        check(execute.operationCase.coreRuntimeOperation() == operation) {
            "typed operation ${execute.operationCase} does not match $operation"
        }
        val created = System.currentTimeMillis()
        val expires = created + RECOVERY_HORIZON_MS
        val random = UUID.randomUUID().toString().replace("-", "").lowercase()
        val canonical = AndroidControlV1MutationCanonicalizer.canonicalize(execute)
        val mutationRef = MutationRef.newBuilder()
            .setLogicalId("m1:$created:$expires:$random")
            .setOperation(operation)
            .setPayloadFingerprint(canonical.fingerprint)
            .setCreatedUnixMs(created)
            .setExpiresUnixMs(expires)
            .build()
        return RequestEnvelope.newBuilder()
            .setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId(requestID())
            .setDeadlineUnixMs(created + REQUEST_TIMEOUT_MS)
            .setMutationRef(mutationRef)
            .setExecute(execute)
            .build()
    }

    private fun requireProfileID(profileID: String) {
        requireIdentifier(profileID, "profileID")
    }

    private fun requireIdentifier(value: String, field: String) {
        require(value.isNotBlank() && value.trim() == value && value.length <= MAX_IDENTIFIER_LENGTH) {
            "$field must be non-blank, trimmed, and at most $MAX_IDENTIFIER_LENGTH characters"
        }
    }

    private fun requestID(): String = "android-test:${UUID.randomUUID()}"

    private companion object {
        const val MAX_OBSERVATION_LIMIT = 200
        const val MAX_METRIC_SAMPLE_LIMIT = 200
        const val MAX_CHANGE_HISTORY_LIMIT = 50
        const val MAX_IDENTIFIER_LENGTH = 256
        const val REQUEST_TIMEOUT_MS = 5_000L
        const val RECOVERY_HORIZON_MS = 24L * 60 * 60 * 1_000
        const val RUNTIME_PERSIST_TIMEOUT_MS = 8_000L
        const val RUNTIME_POLL_INTERVAL_MS = 50L
    }
}

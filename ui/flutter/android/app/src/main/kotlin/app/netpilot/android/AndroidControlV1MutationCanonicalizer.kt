package app.netpilot.android

import app.netpilot.contract.v1.ClearDecisionCacheRequest
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.InitialRoutingPolicySelection
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.PathRef
import app.netpilot.contract.v1.PathType
import app.netpilot.contract.v1.ProfileCatalogMutationOwner
import app.netpilot.contract.v1.ProfileSummary
import app.netpilot.contract.v1.RuleOverlayCommand
import app.netpilot.contract.v1.RuntimeLogLevel
import app.netpilot.contract.v1.RuntimeMatchKind
import app.netpilot.contract.v1.RuntimePolicyCommand
import app.netpilot.contract.v1.RuntimeStrategy
import app.netpilot.contract.v1.RoutingPolicyReconcileDecision
import app.netpilot.contract.v1.SelectBuiltInPolicyCommand
import app.netpilot.contract.v1.UpsertCustomRoutingPolicyCommand
import app.netpilot.contract.v1.UpdateRuleOverlayCommand
import app.netpilot.contract.v1.UpsertRuleOverlayRequest
import java.nio.charset.StandardCharsets
import java.security.MessageDigest

internal data class AndroidCanonicalMutationPayload(
    val canonicalJSON: String,
    val sha256: String,
) {
    val fingerprint: String
        get() = "sha256:$sha256"
}

/**
 * Android mirror of Core's protobuf-reflection fingerprint contract.
 *
 * GeneratedMessageLite has no descriptor API, so only the ten enabled command
 * messages are projected explicitly. The serializer itself is generic and
 * recursively sorts every object by protobuf source-field name.
 */
internal object AndroidControlV1MutationCanonicalizer {
    fun canonicalize(request: ExecuteRequest): AndroidCanonicalMutationPayload {
        val tree = when (request.operationCase) {
            ExecuteRequest.OperationCase.SAVE_PROFILE -> {
                val save = request.saveProfile
                objectValue(
                    "content_descriptor" to save
                        .takeIf { it.hasContentDescriptor() }
                        ?.contentDescriptor
                        ?.let { descriptor ->
                            objectValue(
                                "content_sha256" to descriptor
                                    .takeIf { it.hasContentSha256() }
                                    ?.contentSha256,
                                "content_size_bytes" to descriptor
                                    .takeIf { it.hasContentSizeBytes() }
                                    ?.contentSizeBytes
                                    ?.let(::presentUInt64),
                            )
                        },
                    "expected_profile_content_sha256" to save
                        .takeIf { it.hasExpectedProfileContentSha256() }
                        ?.expectedProfileContentSha256,
                    "initial_routing_policy" to save
                        .takeIf { it.hasInitialRoutingPolicy() }
                        ?.initialRoutingPolicy
                        ?.let(::initialRoutingPolicy),
                    "profile_id" to save.takeIf { it.hasProfileId() }?.profileId,
                    "routing_policy_reconcile" to save
                        .takeIf { it.hasRoutingPolicyReconcile() }
                        ?.routingPolicyReconcile
                        ?.let(::routingPolicyReconcile),
                    "source_name" to presentString(save.sourceName),
                )
            }
            ExecuteRequest.OperationCase.ACTIVATE_PROFILE -> objectValue(
                "profile_id" to presentString(request.activateProfile.profileId),
            )
            ExecuteRequest.OperationCase.RENAME_PROFILE -> objectValue(
                "owner" to request.renameProfile
                    .takeIf { it.hasOwner() }
                    ?.owner
                    ?.let(::profileCatalogMutationOwner),
                "profile_id" to presentString(request.renameProfile.profileId),
                "source_name" to presentString(request.renameProfile.sourceName),
            )
            ExecuteRequest.OperationCase.DELETE_PROFILE -> objectValue(
                "owner" to request.deleteProfile
                    .takeIf { it.hasOwner() }
                    ?.owner
                    ?.let(::profileCatalogMutationOwner),
                "profile_id" to presentString(request.deleteProfile.profileId),
            )
            ExecuteRequest.OperationCase.UPSERT_RUNTIME_POLICY -> {
                val command = request.upsertRuntimePolicy
                objectValue(
                    "built_in" to command.takeIf { it.hasBuiltIn() }?.builtIn?.let(::builtInPolicy),
                    "custom" to command.takeIf { it.hasCustom() }?.custom?.let(::customPolicy),
                    "policy" to command.takeIf { it.hasPolicy() }?.policy?.let(::runtimePolicy),
                    "profile_id" to presentString(command.profileId),
                )
            }
            ExecuteRequest.OperationCase.UPSERT_RULE_OVERLAY -> upsertRule(request.upsertRuleOverlay)
            ExecuteRequest.OperationCase.DELETE_RULE_OVERLAY -> objectValue(
                "profile_id" to presentString(request.deleteRuleOverlay.profileId),
                "rule_id" to presentString(request.deleteRuleOverlay.ruleId),
            )
            ExecuteRequest.OperationCase.CLEAR_DECISION_CACHE -> clearDecisionCache(
                request.clearDecisionCache,
            )
            ExecuteRequest.OperationCase.RESTORE_DECISION_CACHE -> objectValue(
                "profile_id" to presentString(request.restoreDecisionCache.profileId),
                "runtime_change_id" to presentString(
                    request.restoreDecisionCache.runtimeChangeId,
                ),
            )
            ExecuteRequest.OperationCase.CLEAR_RUNTIME_DIAGNOSTICS -> objectValue(
                "profile_id" to presentString(request.clearRuntimeDiagnostics.profileId),
            )
            ExecuteRequest.OperationCase.ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY -> {
                val adoption = request.adoptLegacyRoutingPolicyAuthority
                objectValue(
                    "expected_catalog_state_version" to adoption
                        .takeIf { it.hasExpectedCatalogStateVersion() }
                        ?.expectedCatalogStateVersion
                        ?.let { version ->
                            objectValue(
                                "generation" to presentUInt64(version.generation),
                                "lineage" to presentString(version.lineage),
                            )
                        },
                    "legacy_host_state_version" to adoption
                        .takeIf { it.hasLegacyHostStateVersion() }
                        ?.legacyHostStateVersion
                        ?.let { version ->
                            objectValue(
                                "generation" to presentUInt64(version.generation),
                                "lineage" to presentString(version.lineage),
                            )
                        },
                    "legacy_preferences_generation" to presentUInt64(
                        adoption.legacyPreferencesGeneration,
                    ),
                    "legacy_smart_routing" to adoption.legacySmartRouting
                        .takeIf { adoption.hasLegacySmartRouting() },
                )
            }
            else -> throw IllegalArgumentException(
                "operation has no canonical Core mutation payload: ${request.operationCase}",
            )
        }
        val canonical = canonicalJSON(tree)
        return AndroidCanonicalMutationPayload(
            canonicalJSON = canonical,
            sha256 = sha256(canonical.toByteArray(StandardCharsets.UTF_8)),
        )
    }

    private fun profileCatalogMutationOwner(
        owner: ProfileCatalogMutationOwner,
    ): Map<String, Any> = objectValue(
        "catalog_active_profile_id" to presentString(owner.catalogActiveProfileId),
        "catalog_state_version" to owner
            .takeIf { it.hasCatalogStateVersion() }
            ?.catalogStateVersion
            ?.let { version ->
                objectValue(
                    "generation" to presentUInt64(version.generation),
                    "lineage" to presentString(version.lineage),
                )
            },
        "summary" to owner.takeIf { it.hasSummary() }?.summary?.let(::profileSummary),
    )

    private fun profileSummary(summary: ProfileSummary): Map<String, Any> = objectValue(
        "active" to summary.active.takeIf { it },
        "config_hash" to presentString(summary.configHash),
        "content_sha256" to presentString(summary.contentSha256),
        "content_size_bytes" to presentUInt64(summary.contentSizeBytes),
        "engine" to presentString(summary.engine),
        "id" to presentString(summary.id),
        "imported_unix_seconds" to presentInt64(summary.importedUnixSeconds),
        "node_count" to presentUInt32(summary.nodeCount),
        "proxy_group_count" to presentUInt32(summary.proxyGroupCount),
        "rule_count" to presentUInt32(summary.ruleCount),
        "source_name" to presentString(summary.sourceName),
        "updated_unix_seconds" to presentInt64(summary.updatedUnixSeconds),
        "warning_count" to presentUInt32(summary.warningCount),
    )

    private fun runtimePolicy(command: RuntimePolicyCommand): Map<String, Any> = objectValue(
        "bandwidth_bytes" to presentUInt64(command.bandwidthBytes),
        "cache_ttl_seconds" to presentUInt64(command.cacheTtlSeconds),
        "candidate_paths" to presentList(command.candidatePathsList.map(::path)),
        "enabled" to command.enabled.takeIf { command.hasEnabled() },
        "log_level" to presentEnum(
            command.logLevelValue,
            RuntimeLogLevel.forNumber(command.logLevelValue)?.name,
        ),
        "probe_expected" to presentString(command.probeExpected),
        "probe_timeout_ms" to presentUInt32(command.probeTimeoutMs),
        "strategy" to presentEnum(
            command.strategyValue,
            RuntimeStrategy.forNumber(command.strategyValue)?.name,
        ),
        "suspect_threshold" to presentUInt32(command.suspectThreshold),
    )

    private fun builtInPolicy(command: SelectBuiltInPolicyCommand): Map<String, Any> = objectValue(
        "expected_current_policy_sha256" to presentString(command.expectedCurrentPolicySha256),
        "expected_profile_content_sha256" to presentString(command.expectedProfileContentSha256),
        "ref" to command.takeIf { it.hasRef() }?.ref?.let { ref ->
            objectValue(
                "id" to presentString(ref.id),
                "version" to presentUInt32(ref.version),
            )
        },
        "selected_proxy_path" to command
            .takeIf { it.hasSelectedProxyPath() }
            ?.selectedProxyPath
            ?.let(::path),
    )

    private fun customPolicy(command: UpsertCustomRoutingPolicyCommand): Map<String, Any> = objectValue(
        "dynamic_rules_enabled" to command.dynamicRulesEnabled
            .takeIf { command.hasDynamicRulesEnabled() },
        "expected_current_policy_sha256" to presentString(command.expectedCurrentPolicySha256),
        "expected_profile_content_sha256" to presentString(command.expectedProfileContentSha256),
        "runtime_policy" to command
            .takeIf { it.hasRuntimePolicy() }
            ?.runtimePolicy
            ?.let(::runtimePolicy),
    )

    private fun initialRoutingPolicy(
        selection: InitialRoutingPolicySelection,
    ): Map<String, Any> = objectValue(
        "built_in" to selection.takeIf { it.hasBuiltIn() }?.builtIn?.let(::builtInPolicy),
        "custom" to selection.takeIf { it.hasCustom() }?.custom?.let(::customPolicy),
    )

    private fun routingPolicyReconcile(
        decision: RoutingPolicyReconcileDecision,
    ): Map<String, Any> = objectValue(
        "accept_builtin_resolution" to decision
            .takeIf { it.hasAcceptBuiltinResolution() }
            ?.acceptBuiltinResolution
            ?.let(::builtInPolicy),
        "acknowledge_custom_needs_attention" to decision
            .acknowledgeCustomNeedsAttention
            .takeIf { decision.hasAcknowledgeCustomNeedsAttention() },
        "expected_current_policy_sha256" to presentString(
            decision.expectedCurrentPolicySha256,
        ),
    )

    private fun upsertRule(request: UpsertRuleOverlayRequest): Map<String, Any> = objectValue(
        "create" to request.takeIf { it.hasCreate() }?.create?.let(::rule),
        "profile_id" to presentString(request.profileId),
        "update" to request.takeIf { it.hasUpdate() }?.update?.let(::updateRule),
    )

    private fun updateRule(command: UpdateRuleOverlayCommand): Map<String, Any> = objectValue(
        "rule" to command.takeIf { it.hasRule() }?.rule?.let(::rule),
        "rule_id" to presentString(command.ruleId),
    )

    private fun rule(command: RuleOverlayCommand): Map<String, Any> = objectValue(
        "cache_ttl_seconds" to presentUInt64(command.cacheTtlSeconds),
        "candidate_paths" to presentList(command.candidatePathsList.map(::path)),
        "enabled" to command.enabled.takeIf { command.hasEnabled() },
        "fixed_path" to command.takeIf { it.hasFixedPath() }?.fixedPath?.let(::path),
        "kind" to presentEnum(
            command.kindValue,
            RuntimeMatchKind.forNumber(command.kindValue)?.name,
        ),
        "name" to presentString(command.name),
        "strategy" to presentEnum(
            command.strategyValue,
            RuntimeStrategy.forNumber(command.strategyValue)?.name,
        ),
        "value" to presentString(command.value),
    )

    private fun clearDecisionCache(request: ClearDecisionCacheRequest): Map<String, Any> =
        objectValue(
            "all" to if (request.hasAll()) emptyMap<String, Any>() else null,
            "match" to request.takeIf { it.hasMatch() }?.match?.let { match ->
                objectValue(
                    "match_kind" to presentEnum(
                        match.matchKindValue,
                        RuntimeMatchKind.forNumber(match.matchKindValue)?.name,
                    ),
                    "match_value" to presentString(match.matchValue),
                )
            },
            "profile_id" to presentString(request.profileId),
        )

    private fun path(path: PathRef): Map<String, Any> = objectValue(
        "name" to presentString(path.name),
        "type" to presentEnum(path.typeValue, PathType.forNumber(path.typeValue)?.name),
    )

    private fun objectValue(vararg fields: Pair<String, Any?>): Map<String, Any> = buildMap {
        fields.forEach { (name, value) ->
            if (value != null) put(name, value)
        }
    }

    private fun presentString(value: String): String? = value.takeIf(String::isNotEmpty)

    private fun presentList(value: List<Any>): List<Any>? = value.takeIf(List<Any>::isNotEmpty)

    private fun presentInt64(value: Long): CanonicalNumber? =
        value.takeIf { it != 0L }?.let { CanonicalNumber(it.toString()) }

    private fun presentUInt32(value: Int): CanonicalNumber? =
        value.takeIf { it != 0 }?.let { CanonicalNumber(Integer.toUnsignedString(it)) }

    private fun presentUInt64(value: Long): CanonicalNumber? =
        value.takeIf { it != 0L }?.let { CanonicalNumber(java.lang.Long.toUnsignedString(it)) }

    private fun presentEnum(raw: Int, symbol: String?): Any? = when {
        raw == 0 -> null
        symbol != null -> symbol
        else -> CanonicalNumber(raw.toString())
    }

    private fun canonicalJSON(value: Any): String = when (value) {
        is String -> goJSONString(value)
        is Boolean -> value.toString()
        is CanonicalNumber -> value.encoded
        is List<*> -> value.joinToString(prefix = "[", postfix = "]", separator = ",") { item ->
            canonicalJSON(requireNotNull(item))
        }
        is Map<*, *> -> value.entries
            .map { entry ->
                val key = entry.key as? String
                    ?: throw IllegalArgumentException("canonical object key must be a string")
                key to requireNotNull(entry.value)
            }
            .sortedBy(Pair<String, Any>::first)
            .joinToString(prefix = "{", postfix = "}", separator = ",") { (key, item) ->
                "${goJSONString(key)}:${canonicalJSON(item)}"
            }
        else -> throw IllegalArgumentException(
            "unsupported canonical mutation value: ${value.javaClass.name}",
        )
    }

    private fun sha256(value: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(value)
        .toLowercaseHex()

    private data class CanonicalNumber(val encoded: String)
}

internal fun ExecuteRequest.OperationCase.coreMutationOperation(): Operation? = when (this) {
    ExecuteRequest.OperationCase.SAVE_PROFILE -> Operation.OPERATION_SAVE_PROFILE
    ExecuteRequest.OperationCase.ACTIVATE_PROFILE -> Operation.OPERATION_ACTIVATE_PROFILE
    ExecuteRequest.OperationCase.RENAME_PROFILE -> Operation.OPERATION_RENAME_PROFILE
    ExecuteRequest.OperationCase.DELETE_PROFILE -> Operation.OPERATION_DELETE_PROFILE
    ExecuteRequest.OperationCase.UPSERT_RUNTIME_POLICY -> Operation.OPERATION_UPSERT_RUNTIME_POLICY
    ExecuteRequest.OperationCase.UPSERT_RULE_OVERLAY -> Operation.OPERATION_UPSERT_RULE_OVERLAY
    ExecuteRequest.OperationCase.DELETE_RULE_OVERLAY -> Operation.OPERATION_DELETE_RULE_OVERLAY
    ExecuteRequest.OperationCase.CLEAR_DECISION_CACHE -> Operation.OPERATION_CLEAR_DECISION_CACHE
    ExecuteRequest.OperationCase.RESTORE_DECISION_CACHE -> Operation.OPERATION_RESTORE_DECISION_CACHE
    ExecuteRequest.OperationCase.CLEAR_RUNTIME_DIAGNOSTICS -> Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS
    else -> null
}

/** Go encoding/json-compatible string quoting shared by every mutation type. */
internal fun goJSONString(value: String): String = buildString(value.length + 2) {
    append('"')
    var index = 0
    while (index < value.length) {
        val character = value[index]
        when (character) {
            '"' -> append("\\\"")
            '\\' -> append("\\\\")
            '\b' -> append("\\b")
            '\u000c' -> append("\\f")
            '\n' -> append("\\n")
            '\r' -> append("\\r")
            '\t' -> append("\\t")
            '<' -> append("\\u003c")
            '>' -> append("\\u003e")
            '&' -> append("\\u0026")
            '\u2028' -> append("\\u2028")
            '\u2029' -> append("\\u2029")
            else -> when {
                character.code < 0x20 -> append("\\u00${character.code.toString(16).padStart(2, '0')}")
                character.isHighSurrogate() -> {
                    val low = value.getOrNull(index + 1)
                    if (low?.isLowSurrogate() == true) {
                        append(character)
                        append(low)
                        index += 1
                    } else {
                        append('\uFFFD')
                    }
                }
                character.isLowSurrogate() -> append('\uFFFD')
                else -> append(character)
            }
        }
        index += 1
    }
    append('"')
}

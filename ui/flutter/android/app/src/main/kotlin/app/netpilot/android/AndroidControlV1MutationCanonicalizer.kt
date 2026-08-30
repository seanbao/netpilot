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
    fun canonicalize(request: ExecuteRequest): AndroidCanonicalMutationPayload = canonicalize(request,false)
    /** Exact old disk-command hash for query-only recovery; never live submission. */
    fun canonicalizeHistoricalPersistent(request: ExecuteRequest): AndroidCanonicalMutationPayload {
        require(request.operationCase in setOf(ExecuteRequest.OperationCase.APPLY_RUNTIME_PERSISTENT_REPAIR,
            ExecuteRequest.OperationCase.REVOKE_RUNTIME_PERSISTENT_REPAIR,ExecuteRequest.OperationCase.SET_RUNTIME_PERSISTENT_REPAIR_ENABLED))
        return canonicalize(request,true)
    }
    private fun canonicalize(request: ExecuteRequest,historicalPersistent:Boolean): AndroidCanonicalMutationPayload {
        val tree = when (request.operationCase) {
            ExecuteRequest.OperationCase.SET_SELECTOR_GROUP_SELECTION -> {
                AndroidSelectorOverrideValidation.request(request)
                val command = request.setSelectorGroupSelection
                objectValue(
                    "close_existing_connections" to command.takeIf { it.hasCloseExistingConnections() }
                        ?.closeExistingConnections,
                    "expected_configuration_revision" to command.expectedConfigurationRevision,
                    "expected_control_revision" to CanonicalNumber(java.lang.Long.toUnsignedString(command.expectedControlRevision)),
                    "profile_id" to command.profileId,
                    "reset_all" to if (command.hasResetAll()) objectValue() else null,
                    "reset_group" to if (command.hasResetGroup()) objectValue(
                        "group_name" to command.resetGroup.groupName,
                    ) else null,
                    "select" to if (command.hasSelect()) objectValue(
                        "group_name" to command.select.groupName,
                        "member_name" to command.select.memberName,
                    ) else null,
                )
            }
            ExecuteRequest.OperationCase.SET_RUNTIME_TARGET_TRANSFER_PAUSED -> {
                AndroidRuntimeTargetTransferControlValidation.request(request)
                val command = request.setRuntimeTargetTransferPaused
                objectValue(
                    "expected_configuration_revision" to command.expectedConfigurationRevision,
                    // Optional scalar presence is part of this CAS payload, including 0/false.
                    "expected_control_revision" to CanonicalNumber(java.lang.Long.toUnsignedString(command.expectedControlRevision)),
                    "paused" to command.paused,
                    "profile_id" to command.profileId,
                    "target" to objectValue(
                        "family" to command.target.family,
                        "kind" to command.target.kind,
                        "port" to presentUInt32(command.target.port),
                        "protocol" to command.target.protocol,
                        "value" to command.target.value,
                    ),
                )
            }
            ExecuteRequest.OperationCase.CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE -> {
                AndroidEnhancementTargetCacheValidation.request(request)
                val command = request.clearRuntimeEnhancementTargetCache
                objectValue(
                    "all" to if (command.hasAll()) objectValue() else null,
                    "expected_cache_revision" to command.expectedCacheRevision,
                    "profile_id" to command.profileId,
                    "target" to if (command.hasTarget()) objectValue(
                        "family" to command.target.family,
                        "kind" to command.target.kind,
                        "port" to presentUInt32(command.target.port),
                        "protocol" to command.target.protocol,
                        "value" to command.target.value,
                    ) else null,
                )
            }
            ExecuteRequest.OperationCase.RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE -> {
                AndroidEnhancementTargetCacheValidation.request(request)
                val command = request.restoreRuntimeEnhancementTargetCache
                objectValue(
                    "expected_cache_revision" to command.expectedCacheRevision,
                    "profile_id" to command.profileId,
                    "snapshot_id" to command.snapshotId,
                )
            }
            ExecuteRequest.OperationCase.CONFIRM_ENHANCEMENT_GRANT -> {
                AndroidEnhancementGrantValidation.request(request)
                val c=request.confirmEnhancementGrant
                objectValue("expected_collection_revision" to c.expectedCollectionRevision,"expected_slot_revision" to c.expectedSlotRevision,"profile_id" to c.profileId,"review_id" to c.reviewId,"review_sha256" to c.reviewSha256)
            }
            ExecuteRequest.OperationCase.REVOKE_ENHANCEMENT_GRANT -> {
                AndroidEnhancementGrantValidation.request(request)
                val c=request.revokeEnhancementGrant
                objectValue("expected_collection_revision" to c.expectedCollectionRevision,"expected_record_revision" to presentUInt64(c.expectedRecordRevision),"expected_record_sha256" to c.expectedRecordSha256,"expected_slot_revision" to c.expectedSlotRevision,"profile_id" to c.profileId,"record_id" to c.recordId)
            }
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
                "expected_configuration_revision" to request.deleteRuleOverlay
                    .takeIf { it.hasExpectedConfigurationRevision() }?.expectedConfigurationRevision,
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
            ExecuteRequest.OperationCase.APPLY_RUNTIME_PERSISTENT_REPAIR -> {
                if(historicalPersistent) AndroidRuntimePersistentRepairValidation.historicalPendingRequest(request)
                else AndroidRuntimePersistentRepairValidation.request(request)
                val c=request.applyRuntimePersistentRepair
                objectValue("acknowledge_expanded_scope" to c.acknowledgeExpandedScope, "acknowledge_persistent" to (if(c.hasAcknowledgePersistent()) c.acknowledgePersistent else null), "acknowledge_priority" to c.acknowledgePriority,
                    "expected_collection_revision" to c.expectedCollectionRevision, "preview_id" to c.previewId, "preview_sha256" to c.previewSha256, "profile_id" to c.profileId)
            }
            ExecuteRequest.OperationCase.SET_RUNTIME_PERSISTENT_REPAIR_ENABLED -> {
                AndroidRuntimePersistentRepairValidation.request(request)
                val c=request.setRuntimePersistentRepairEnabled
                objectValue("enabled" to c.enabled,"expected_collection_revision" to c.expectedCollectionRevision,
                    "expected_configuration_revision" to c.expectedConfigurationRevision,"expected_record_revision" to presentUInt64(c.expectedRecordRevision),
                    "expected_record_sha256" to c.expectedRecordSha256,"profile_id" to c.profileId,"record_id" to c.recordId)
            }
            ExecuteRequest.OperationCase.REVOKE_RUNTIME_PERSISTENT_REPAIR -> {
                AndroidRuntimePersistentRepairValidation.request(request)
                val c=request.revokeRuntimePersistentRepair
                objectValue("expected_collection_revision" to c.expectedCollectionRevision,"expected_record_revision" to presentUInt64(c.expectedRecordRevision),
                    "expected_record_sha256" to c.expectedRecordSha256,"profile_id" to c.profileId,"record_id" to c.recordId)
            }
    ExecuteRequest.OperationCase.APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE -> {
                AndroidRuntimeTemporaryTargetValidation.request(request)
                val command = request.applyRuntimeTemporaryTargetRoute
                objectValue(
                    "expected_slot_revision" to command.expectedSlotRevision,
                    "preview_id" to command.previewId,
                    "preview_sha256" to command.previewSha256,
                    "profile_id" to command.profileId,
                )
            }
            ExecuteRequest.OperationCase.REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE -> {
                AndroidRuntimeTemporaryTargetValidation.request(request)
                val command = request.revokeRuntimeTemporaryTargetRoute
                objectValue(
                    "expected_record_revision" to presentUInt64(command.expectedRecordRevision),
                    "expected_record_sha256" to command.expectedRecordSha256,
                    "expected_slot_revision" to command.expectedSlotRevision,
                    "profile_id" to command.profileId,
                    "record_id" to command.recordId,
                )
            }
            ExecuteRequest.OperationCase.CLEAR_RUNTIME_TARGET_EVIDENCE -> {
                val command = request.clearRuntimeTargetEvidence
                AndroidRuntimeTargetValidation.request(request)
                objectValue(
                    "expected_configuration_revision" to command.expectedConfigurationRevision,
                    "expected_observation_source_sha256" to command.expectedObservationSourceSha256.takeIf { command.observationOnly },
                    "expected_scope_epoch" to presentUInt64(command.expectedScopeEpoch),
                    "expected_scope_identity_sha256" to presentString(command.expectedScopeIdentitySha256),
                    "expected_state_version" to command.expectedStateVersion.takeIf { command.observationOnly && command.hasExpectedStateVersion() }?.let {
                        objectValue("generation" to presentUInt64(it.generation), "lineage" to it.lineage)
                    },
                    "expected_target_epoch" to presentUInt64(command.expectedTargetEpoch),
                    "observation_only" to true.takeIf { command.observationOnly },
                    "profile_id" to command.profileId,
                    "target" to objectValue(
                        "family" to command.target.family,
                        "kind" to command.target.kind,
                        "port" to presentUInt32(command.target.port),
                        "protocol" to command.target.protocol,
                        "value" to command.target.value,
                    ),
                )
            }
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
            ExecuteRequest.OperationCase.DELETE_PROFILE_REPAIR_INPUT -> request.deleteProfileRepairInput.let {
                objectValue("profile_id" to presentString(it.profileId),
                    "expected_configuration_revision" to presentString(it.expectedConfigurationRevision),
                    "expected_inputs_revision" to presentString(it.expectedInputsRevision),
                    "input_sha256" to presentString(it.inputSha256))
            }
            ExecuteRequest.OperationCase.APPLY_PROFILE_UPDATE -> objectValue(
                "command" to request.applyProfileUpdate.takeIf { it.hasCommand() }
                    ?.command?.let(::profileUpdateCommand),
            )
            ExecuteRequest.OperationCase.UPDATE_PROFILE_SUBSCRIPTION -> objectValue(
                "profile_id" to presentString(request.updateProfileSubscription.profileId),
                "expected_configuration_revision" to presentString(request.updateProfileSubscription.expectedConfigurationRevision),
                "url" to request.updateProfileSubscription.takeIf { it.hasUrl() }?.url,
                "trusted_lan_https" to request.updateProfileSubscription.trustedLanHttps.takeIf { it },
            )
            ExecuteRequest.OperationCase.UPDATE_APP_VPN_SCOPE -> objectValue(
                "profile_id" to presentString(request.updateAppVpnScope.profileId),
                "expected_configuration_revision" to presentString(request.updateAppVpnScope.expectedConfigurationRevision),
                "scope" to request.updateAppVpnScope.takeIf { it.hasScope() }?.scope?.let { scope ->
                    objectValue(
                        "mode" to presentEnum(scope.modeValue, app.netpilot.contract.v1.AppVpnScopeMode.forNumber(scope.modeValue)?.name),
                        "package_names" to presentList(scope.packageNamesList),
                    )
                },
            )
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
        "expected_configuration_revision" to request.takeIf { it.hasExpectedConfigurationRevision() }?.expectedConfigurationRevision,
        "create" to request.takeIf { it.hasCreate() }?.create?.let(::rule),
        "profile_id" to presentString(request.profileId),
        "update" to request.takeIf { it.hasUpdate() }?.update?.let(::updateRule),
    )

    private fun profileUpdateCommand(command: app.netpilot.contract.v1.ProfileUpdateCommand): Map<String, Any> = objectValue(
        "profile_id" to command.takeIf { it.hasProfileId() }?.profileId,
        "expected_configuration_revision" to presentString(command.expectedConfigurationRevision),
        "expected_repair_state_revision" to presentString(command.expectedRepairStateRevision),
        "kind" to presentEnum(command.kindValue, app.netpilot.contract.v1.ProfileUpdateKind.forNumber(command.kindValue)?.name),
        "source_name" to presentString(command.sourceName),
        "revision_id" to presentString(command.revisionId),
        "subscription_url_sha256" to presentString(command.subscriptionUrlSha256),
        "expected_subscription_source_id" to presentString(command.expectedSubscriptionSourceId),
        "new_subscription_url" to presentString(command.newSubscriptionUrl),
        "new_subscription_trusted_lan_https" to command.newSubscriptionTrustedLanHttps.takeIf { it },
        "content_descriptor" to command.takeIf { it.hasContentDescriptor() }?.contentDescriptor?.let { descriptor ->
            objectValue(
                "content_sha256" to descriptor.takeIf { it.hasContentSha256() }?.contentSha256,
                "content_size_bytes" to descriptor.takeIf { it.hasContentSizeBytes() }?.contentSizeBytes?.let(::presentUInt64),
            )
        },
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
    ExecuteRequest.OperationCase.SET_SELECTOR_GROUP_SELECTION -> Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION
    ExecuteRequest.OperationCase.SET_RUNTIME_TARGET_TRANSFER_PAUSED -> Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED
    ExecuteRequest.OperationCase.CONFIRM_ENHANCEMENT_GRANT -> Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT
    ExecuteRequest.OperationCase.REVOKE_ENHANCEMENT_GRANT -> Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT
    ExecuteRequest.OperationCase.CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE -> Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE
    ExecuteRequest.OperationCase.RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE -> Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE
    ExecuteRequest.OperationCase.APPLY_PROFILE_UPDATE -> Operation.OPERATION_APPLY_PROFILE_UPDATE
    ExecuteRequest.OperationCase.UPDATE_PROFILE_SUBSCRIPTION -> Operation.OPERATION_UPDATE_PROFILE_SUBSCRIPTION
    ExecuteRequest.OperationCase.DELETE_PROFILE_REPAIR_INPUT -> Operation.OPERATION_DELETE_PROFILE_REPAIR_INPUT
    ExecuteRequest.OperationCase.UPDATE_APP_VPN_SCOPE -> Operation.OPERATION_UPDATE_APP_VPN_SCOPE
    ExecuteRequest.OperationCase.SAVE_PROFILE -> Operation.OPERATION_SAVE_PROFILE
    ExecuteRequest.OperationCase.ACTIVATE_PROFILE -> Operation.OPERATION_ACTIVATE_PROFILE
    ExecuteRequest.OperationCase.RENAME_PROFILE -> Operation.OPERATION_RENAME_PROFILE
    ExecuteRequest.OperationCase.DELETE_PROFILE -> Operation.OPERATION_DELETE_PROFILE
    ExecuteRequest.OperationCase.UPSERT_RUNTIME_POLICY -> Operation.OPERATION_UPSERT_RUNTIME_POLICY
    ExecuteRequest.OperationCase.UPSERT_RULE_OVERLAY -> Operation.OPERATION_UPSERT_RULE_OVERLAY
    ExecuteRequest.OperationCase.DELETE_RULE_OVERLAY -> Operation.OPERATION_DELETE_RULE_OVERLAY
    ExecuteRequest.OperationCase.CLEAR_DECISION_CACHE -> Operation.OPERATION_CLEAR_DECISION_CACHE
    ExecuteRequest.OperationCase.RESTORE_DECISION_CACHE -> Operation.OPERATION_RESTORE_DECISION_CACHE
    ExecuteRequest.OperationCase.APPLY_RUNTIME_PERSISTENT_REPAIR -> Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR
    ExecuteRequest.OperationCase.REVOKE_RUNTIME_PERSISTENT_REPAIR -> Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR
    ExecuteRequest.OperationCase.SET_RUNTIME_PERSISTENT_REPAIR_ENABLED -> Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED
    ExecuteRequest.OperationCase.APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE -> Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE
    ExecuteRequest.OperationCase.REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE -> Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE
    ExecuteRequest.OperationCase.CLEAR_RUNTIME_TARGET_EVIDENCE -> Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE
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

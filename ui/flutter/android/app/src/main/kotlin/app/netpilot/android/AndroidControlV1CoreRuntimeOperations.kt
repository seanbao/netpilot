package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.FieldViolation
import app.netpilot.contract.v1.ListRuntimeObservationsRequest
import app.netpilot.contract.v1.ListRuntimeObservationsResponse
import app.netpilot.contract.v1.ListRuntimeMetricSamplesRequest
import app.netpilot.contract.v1.ListRuntimeMetricSamplesResponse
import app.netpilot.contract.v1.ListRuntimeChangesRequest
import app.netpilot.contract.v1.ListRuntimeChangesResponse
import app.netpilot.contract.v1.ListBuiltInPoliciesRequest
import app.netpilot.contract.v1.ListBuiltInPoliciesResponse
import app.netpilot.contract.v1.RoutingPolicyBundle
import app.netpilot.contract.v1.RoutingPolicyCompatibility
import app.netpilot.contract.v1.RoutingPolicyMigrationState
import app.netpilot.contract.v1.RoutingPolicyMode
import app.netpilot.contract.v1.DecisionCache
import app.netpilot.contract.v1.MetricSample
import app.netpilot.contract.v1.MutationState
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.MutationReceipt
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.ProfileContentDescriptor
import app.netpilot.contract.v1.ProfileContentLease
import app.netpilot.contract.v1.PutProfileContentState
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.ResponseEnvelope
import app.netpilot.contract.v1.RuntimeMutationResponse
import app.netpilot.contract.v1.RuntimePolicy
import app.netpilot.contract.v1.RuntimeNetworkContextSnapshot
import app.netpilot.contract.v1.RuntimeEvidenceOwner
import app.netpilot.contract.v1.RuntimeEvidenceProducerKind
import app.netpilot.contract.v1.RuntimeObservation
import app.netpilot.contract.v1.RuntimeChange
import app.netpilot.contract.v1.RuleOverlay
import app.netpilot.contract.v1.SchemaMetadata
import app.netpilot.contract.v1.SetSelectorGroupSelectionRequest
import app.netpilot.contract.v1.StructuredError
import app.netpilot.contract.v1.TunnelArtifactTarget
import com.google.protobuf.InvalidProtocolBufferException
import java.security.MessageDigest

/** Exact Core-journal identity retained until Android has durably staged its Host consequence. */
internal data class AndroidCommittedCoreMutationRef(
    val logicalID: String,
    val operation: Operation,
    val payloadFingerprint: String,
    val createdUnixMs: Long,
    val expiresUnixMs: Long,
) {
    init {
        require(operation in RUNTIME_MUTATION_OPERATIONS) {
            "committed Core mutation ref is not a runtime mutation"
        }
        require(PAYLOAD_FINGERPRINT.matches(payloadFingerprint)) {
            "committed Core mutation payload fingerprint is invalid"
        }
        val match = LOGICAL_ID.matchEntire(logicalID)
        require(
            match?.groupValues?.getOrNull(1)?.toLongOrNull() == createdUnixMs &&
                match.groupValues[2].toLongOrNull() == expiresUnixMs &&
                match.groupValues[3] != ZERO_NONCE &&
                createdUnixMs > 0 &&
                expiresUnixMs > createdUnixMs &&
                expiresUnixMs - createdUnixMs <= MAX_RECOVERY_HORIZON_MS
        ) {
            "committed Core mutation logical identity is invalid"
        }
    }

    companion object {
        private const val MAX_RECOVERY_HORIZON_MS = 30L * 24 * 60 * 60 * 1_000
        private const val ZERO_NONCE = "00000000000000000000000000000000"
        private val LOGICAL_ID = Regex("m1:([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})")
        private val PAYLOAD_FINGERPRINT = Regex("sha256:[0-9a-f]{64}")
        private val RUNTIME_MUTATION_OPERATIONS = setOf(
            Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED,
            Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION,
            Operation.OPERATION_APPLY_PROFILE_UPDATE,
            Operation.OPERATION_UPDATE_APP_VPN_SCOPE,
            Operation.OPERATION_UPSERT_RUNTIME_POLICY,
            Operation.OPERATION_UPSERT_RULE_OVERLAY,
            Operation.OPERATION_DELETE_RULE_OVERLAY,
            Operation.OPERATION_CLEAR_DECISION_CACHE,
            Operation.OPERATION_RESTORE_DECISION_CACHE,
            Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
            Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE,
            Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE,
            Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE,
            Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR,
            Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR,
            Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED,
            Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,
            Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT,
            Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
            Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE,
        )
    }
}

internal fun MutationRef.committedCoreMutationRef() = AndroidCommittedCoreMutationRef(
    logicalID = logicalId,
    operation = operation,
    payloadFingerprint = payloadFingerprint,
    createdUnixMs = createdUnixMs,
    expiresUnixMs = expiresUnixMs,
)

internal data class AndroidCommittedCoreMutation(
    val ref: AndroidCommittedCoreMutationRef,
    val operation: Operation,
    val profileID: String?,
    val stateVersion: AndroidCoreStateVersion,
    val selectorSelection: SetSelectorGroupSelectionRequest? = null,
) {
    init {
        require(ref.operation == operation) {
            "committed Core mutation ref operation differs from its receipt"
        }
        require(selectorSelection == null ||
            operation == Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION && selectorSelection.profileId == profileID) {
            "committed selector command differs from its receipt"
        }
    }
}

/** Platform-neutral Core runtime execution; Android forwards protobuf bytes only. */
internal interface AndroidControlV1CoreRuntimeOperations {
    /** Start the process-owned Core before creating a host-owned request deadline. */
    fun prepareCore() = Unit

    fun execute(request: RequestEnvelope): ExecuteResponse
}

internal object UnsupportedAndroidControlV1CoreRuntimeOperations : AndroidControlV1CoreRuntimeOperations {
    override fun execute(request: RequestEnvelope): ExecuteResponse =
        throw AndroidControlV1ProviderDataException(
            "core_runtime_operations",
            "typed Core runtime operations are not configured",
        )
}

/**
 * Validates the binary Core boundary again on the Android side. A malformed or
 * miscorrelated Core response never reaches Flutter as another request's data.
 */
internal class AndroidCoreControlV1RuntimeOperations(
    private val ensureCoreInitialized: () -> Unit,
    private val executeCoreControlV1: (ByteArray) -> ByteArray,
    private val onCommittedRuntimeMutation: (AndroidCommittedCoreMutation) -> Unit,
    private val onReconcileFailure: (Throwable) -> Unit = {},
    private val currentTargetEvidenceNetwork: (() -> RuntimeNetworkContextSnapshot?)? = null,
    private val onProfileCatalogChanged: () -> Unit = {},
) : AndroidControlV1CoreRuntimeOperations {
    override fun prepareCore() = ensureCoreInitialized()

    override fun execute(request: RequestEnvelope): ExecuteResponse {
        val operation = request.execute.operationCase.internalCoreRuntimeOperation()
            ?: throw data("execute.operation", "operation is not owned by the Core runtime boundary")
        try {
            AndroidDailyCoreValidation.request(request.execute)
            AndroidRuntimeTargetValidation.request(request.execute)
            AndroidRuntimeTemporaryTargetValidation.request(request.execute)
            AndroidRuntimePersistentRepairValidation.request(request.execute)
            AndroidRuntimeDNSValidation.request(request.execute)
            AndroidEnhancementGrantValidation.request(request.execute)
            AndroidEnhancementTargetCacheValidation.request(request.execute)
            AndroidRuntimeTargetTransferControlValidation.request(request.execute)
            AndroidSelectorOverrideValidation.request(request.execute)
        } catch (error: AndroidControlV1ProviderDataException) {
            throw transportArgument(error.field, "configuration lifecycle request is invalid")
        }
        if (request.execute.operationCase == ExecuteRequest.OperationCase.LIST_PROFILES) {
            validateProfileListRequest(request.execute.listProfiles)
        } else if (
            request.execute.operationCase ==
            ExecuteRequest.OperationCase.GET_PROFILE_DETAIL
        ) {
            validateProfileDetailRequest(request.execute.getProfileDetail)
        } else if (
            request.execute.operationCase ==
            ExecuteRequest.OperationCase.LIST_BUILT_IN_POLICIES
        ) {
            validateBuiltInPolicyCatalogRequest(request.execute.listBuiltInPolicies)
        } else if (
            request.execute.operationCase ==
            ExecuteRequest.OperationCase.LIST_RUNTIME_OBSERVATIONS
        ) {
            validateRuntimeObservationPageRequest(
                request.execute.listRuntimeObservations,
            )
        } else if (
            request.execute.operationCase ==
            ExecuteRequest.OperationCase.LIST_RUNTIME_METRIC_SAMPLES
        ) {
            validateRuntimeMetricSamplePageRequest(
                request.execute.listRuntimeMetricSamples,
            )
        } else if (
            request.execute.operationCase ==
            ExecuteRequest.OperationCase.LIST_RUNTIME_CHANGES
        ) {
            validateRuntimeChangePageRequest(
                request.execute.listRuntimeChanges,
            )
        } else if (
            request.execute.operationCase ==
            ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT
        ) {
            validateTunnelArtifactRequestCapability(request.execute.prepareTunnelArtifact)
        } else if (
            request.execute.operationCase ==
            ExecuteRequest.OperationCase.PREVIEW_PROFILE_ARTIFACT
        ) {
            validateProfileArtifactPreviewRequestCapability(
                request.execute.previewProfileArtifact,
            )
        } else if (
            request.execute.operationCase ==
            ExecuteRequest.OperationCase.ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY
        ) {
            validateRoutingPolicyAdoptionRequest(
                request.execute.adoptLegacyRoutingPolicyAuthority,
            )
        }
        if (operation in CORE_MUTATION_OPERATIONS) {
            val expectedFingerprint = AndroidControlV1MutationCanonicalizer
                .canonicalize(request.execute)
                .fingerprint
            if (
                !request.hasMutationRef() ||
                request.mutationRef.operation != operation ||
                request.mutationRef.payloadFingerprint != expectedFingerprint
            ) {
                throw AndroidControlV1OperationException(
                    code = ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
                    origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
                    message = "typed runtime mutation reference does not match its payload",
                    violations = listOf(
                        FieldViolation.newBuilder()
                            .setField("mutation_ref.payload_fingerprint")
                            .setDescription("fingerprint must match canonical typed mutation data")
                            .build(),
                    ),
                )
            }
        }
        ensureCoreInitialized()
        val targetFirstPage = currentTargetEvidenceNetwork != null &&
            request.execute.hasReadRuntimeTargetEvidence() &&
            request.execute.readRuntimeTargetEvidence.hasFirstPage()
        val targetNetwork = if (targetFirstPage) currentTargetEvidenceNetwork?.invoke() else null
        // The UI cannot attest the current Android network. Bind only a new
        // read snapshot to the host observation; an unavailable host context
        // deliberately leaves Core's retained-history semantics intact.
        // Continuation tokens and mutation payloads remain byte-for-byte fixed.
        val forwarded = if (targetFirstPage) {
            val read = request.execute.readRuntimeTargetEvidence.toBuilder()
            val first = read.firstPage.toBuilder().clearNetworkContext()
            targetNetwork?.let { first.setNetworkContext(it) }
            request.toBuilder().setExecute(request.execute.toBuilder()
                .setReadRuntimeTargetEvidence(read.setFirstPage(first))).build()
        } else request
        val raw = executeCoreControlV1(forwarded.toByteArray())
        if (raw.isEmpty() || raw.size > AndroidControlV1Dispatcher.MAX_RESPONSE_BYTES) {
            throw data("core.response", "Core response size is invalid")
        }
        val response = try {
            ResponseEnvelope.parseFrom(raw)
        } catch (_: InvalidProtocolBufferException) {
            throw data("core.response", "Core response is not a valid ResponseEnvelope")
        }
        validateCorrelation(request, response)
        if (targetFirstPage && targetNetwork != null && currentTargetEvidenceNetwork?.invoke() != targetNetwork) {
            throw data("target.network_context", "Android network changed while reading target evidence; read a new snapshot")
        }
        return when (response.responseCase) {
            ResponseEnvelope.ResponseCase.EXECUTE -> validateResult(forwarded, operation, response.execute).also { result ->
                AndroidSubscriptionQuotaSession.process.observe(forwarded, result)
                val receipt = if (result.hasQueryMutation()) result.queryMutation.receipt else null
                if (operation in PROFILE_CATALOG_MUTATIONS ||
                    (receipt?.state == MutationState.MUTATION_STATE_COMMITTED &&
                        receipt.ref.operation in PROFILE_CATALOG_MUTATIONS)
                ) {
                    runCatching(onProfileCatalogChanged)
                }
            }
            ResponseEnvelope.ResponseCase.ERROR -> throw coreFailure(response.error)
            ResponseEnvelope.ResponseCase.NEGOTIATE,
            ResponseEnvelope.ResponseCase.CANCEL,
            ResponseEnvelope.ResponseCase.RESPONSE_NOT_SET,
            null,
            -> throw data("core.response", "Core returned an unexpected response kind")
        }
    }

    private fun validateCorrelation(request: RequestEnvelope, response: ResponseEnvelope) {
        if (!response.hasProtocolVersion() || response.protocolVersion != AndroidControlV1Dispatcher.PROTOCOL_VERSION) {
            throw data("protocol_version", "Core response protocol version does not match the host")
        }
        if (
            !response.hasSchemaFingerprint() ||
            response.schemaFingerprint != SchemaMetadata.SCHEMA_FINGERPRINT
        ) {
            throw data("schema_fingerprint", "Core response schema fingerprint does not match the host")
        }
        if (!response.hasRequestId() || response.requestId != request.requestId) {
            throw data("request_id", "Core response is correlated to a different request")
        }
        if (!response.hasCompletedUnixMs() || response.completedUnixMs <= 0) {
            throw data("completed_unix_ms", "Core response completion time is invalid")
        }
        if (
            response.hasTraceContext() != request.hasTraceContext() ||
            (request.hasTraceContext() && response.traceContext != request.traceContext)
        ) {
            throw data("trace_context", "Core response trace context does not match the request")
        }
    }

    private fun validateResult(
        request: RequestEnvelope,
        operation: Operation,
        result: ExecuteResponse,
    ): ExecuteResponse {
        if (result.resultCase.number != request.execute.operationCase.number) {
            throw data("execute.result", "Core returned a different typed operation result")
        }
        AndroidDailyCoreValidation.result(request.execute, result)
        AndroidRuntimeTargetValidation.result(request.execute, result)
        AndroidRuntimeTemporaryTargetValidation.result(request.execute, result)
        AndroidRuntimePersistentRepairValidation.result(request.execute, result)
        AndroidRuntimeDNSValidation.result(request.execute, result)
        AndroidEnhancementGrantValidation.result(request.execute, result)
        AndroidEnhancementTargetCacheValidation.result(request.execute, result)
        AndroidRuntimeTargetTransferControlValidation.result(request.execute, result)
        AndroidSelectorOverrideValidation.result(request.execute, result)
        when (request.execute.operationCase) {
            ExecuteRequest.OperationCase.SET_SELECTOR_GROUP_SELECTION -> {
                val value = result.setSelectorGroupSelection
                validateMutation(
                    request, operation, "selector_override", request.execute.setSelectorGroupSelection.profileId,
                    RuntimeMutationResponse.newBuilder().setProfileId(value.profileId).setMutation(value.mutation).build(),
                )
            }
            ExecuteRequest.OperationCase.SET_RUNTIME_TARGET_TRANSFER_PAUSED -> {
                val value = result.setRuntimeTargetTransferPaused
                validateMutation(request, operation, "target_transfer_control",
                    request.execute.setRuntimeTargetTransferPaused.profileId,
                    RuntimeMutationResponse.newBuilder().setProfileId(value.profileId).setMutation(value.mutation).build())
            }
            ExecuteRequest.OperationCase.READ_RUNTIME_ENHANCEMENT_TARGET_CACHE -> Unit
            ExecuteRequest.OperationCase.CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
            ExecuteRequest.OperationCase.RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE -> {
                val restore = request.execute.hasRestoreRuntimeEnhancementTargetCache()
                val value = if (restore) result.restoreRuntimeEnhancementTargetCache
                    else result.clearRuntimeEnhancementTargetCache
                val profile = if (restore) request.execute.restoreRuntimeEnhancementTargetCache.profileId
                    else request.execute.clearRuntimeEnhancementTargetCache.profileId
                validateMutation(request, operation, "enhancement_target_cache", profile,
                    RuntimeMutationResponse.newBuilder().setProfileId(value.result.profileId).setMutation(value.mutation).build())
            }
            ExecuteRequest.OperationCase.READ_ENHANCEMENT_GRANTS,
            ExecuteRequest.OperationCase.READ_ENHANCEMENT_GRANT_CHOICES,
            ExecuteRequest.OperationCase.PREVIEW_ENHANCEMENT_GRANT -> Unit
            ExecuteRequest.OperationCase.CONFIRM_ENHANCEMENT_GRANT,
            ExecuteRequest.OperationCase.REVOKE_ENHANCEMENT_GRANT -> {
                val confirm=request.execute.hasConfirmEnhancementGrant()
                val value=if(confirm) result.confirmEnhancementGrant else result.revokeEnhancementGrant
                val profile=if(confirm) request.execute.confirmEnhancementGrant.profileId else request.execute.revokeEnhancementGrant.profileId
                validateMutation(request, operation, "enhancement_grant", profile,
                    RuntimeMutationResponse.newBuilder().setProfileId(value.result.profileId).setMutation(value.mutation).build())
            }
            ExecuteRequest.OperationCase.READ_RUNTIME_PERSISTENT_REPAIRS,
            ExecuteRequest.OperationCase.READ_PROFILE_REPAIR_INPUTS,
            ExecuteRequest.OperationCase.PREVIEW_RUNTIME_PERSISTENT_REPAIR,
            ExecuteRequest.OperationCase.READ_RUNTIME_TEMPORARY_TARGET_ROUTE,
            ExecuteRequest.OperationCase.PREVIEW_RUNTIME_TEMPORARY_TARGET_ROUTE,
            ExecuteRequest.OperationCase.READ_RUNTIME_TARGET_EVIDENCE,
            ExecuteRequest.OperationCase.READ_RUNTIME_DNS_EVIDENCE,
            ExecuteRequest.OperationCase.GET_PROFILE_LIFECYCLE,
            ExecuteRequest.OperationCase.GET_PROFILE_REVISION,
            ExecuteRequest.OperationCase.GET_APP_VPN_SCOPE -> Unit
            ExecuteRequest.OperationCase.PREVIEW_PROFILE_UPDATE ->
                validateProfile(result.previewProfileUpdate.profile, "preview_profile_update.profile")
            ExecuteRequest.OperationCase.APPLY_PROFILE_UPDATE -> validateMutation(
                request, operation, "apply_profile_update",
                request.execute.applyProfileUpdate.command.takeIf { it.hasProfileId() }?.profileId
                    ?: result.applyProfileUpdate.profileId,
                result.applyProfileUpdate,
            )
            ExecuteRequest.OperationCase.DELETE_PROFILE_REPAIR_INPUT -> validateProfileMutation(
                request, "delete_profile_repair_input", request.execute.deleteProfileRepairInput.profileId,
                result.deleteProfileRepairInput.profileId, result.deleteProfileRepairInput.mutation,
            )
            ExecuteRequest.OperationCase.UPDATE_PROFILE_SUBSCRIPTION -> validateProfileMutation(
                request, "update_profile_subscription", request.execute.updateProfileSubscription.profileId,
                result.updateProfileSubscription.profileId, result.updateProfileSubscription.mutation,
            )
            ExecuteRequest.OperationCase.UPDATE_APP_VPN_SCOPE -> validateMutation(
                request, operation, "update_app_vpn_scope", request.execute.updateAppVpnScope.profileId,
                result.updateAppVpnScope,
            )
            ExecuteRequest.OperationCase.IMPORT_PROFILE -> validateProfile(
                result.importProfile.profile,
                "import_profile.profile",
            )
            ExecuteRequest.OperationCase.LIST_PROFILES -> validateProfileList(
                request.execute.listProfiles,
                result.listProfiles,
            )
            ExecuteRequest.OperationCase.GET_PROFILE_CONTENT -> validateProfileContent(
                request.execute.getProfileContent,
                result.getProfileContent,
            )
            ExecuteRequest.OperationCase.GET_PROFILE_DETAIL -> validateProfileDetail(
                request.execute.getProfileDetail,
                result.getProfileDetail,
            )
            ExecuteRequest.OperationCase.LIST_BUILT_IN_POLICIES -> validateBuiltInPolicyCatalog(
                request.execute.listBuiltInPolicies,
                result.listBuiltInPolicies,
            )
            ExecuteRequest.OperationCase.PUT_PROFILE_CONTENT -> validatePutProfileContent(
                request.execute.putProfileContent,
                result.putProfileContent,
            )
            ExecuteRequest.OperationCase.SAVE_PROFILE -> validateProfileMutation(
                request = request,
                field = "save_profile",
                requestedProfileID = null,
                profileID = result.saveProfile.profileId,
                receipt = result.saveProfile.mutation,
            )
            ExecuteRequest.OperationCase.ACTIVATE_PROFILE -> validateProfileMutation(
                request = request,
                field = "activate_profile",
                requestedProfileID = request.execute.activateProfile.profileId,
                profileID = result.activateProfile.profileId,
                receipt = result.activateProfile.mutation,
            )
            ExecuteRequest.OperationCase.RENAME_PROFILE -> validateProfileMutation(
                request = request,
                field = "rename_profile",
                requestedProfileID = request.execute.renameProfile.profileId,
                profileID = result.renameProfile.profileId,
                receipt = result.renameProfile.mutation,
            )
            ExecuteRequest.OperationCase.DELETE_PROFILE -> validateProfileMutation(
                request = request,
                field = "delete_profile",
                requestedProfileID = request.execute.deleteProfile.profileId,
                profileID = result.deleteProfile.profileId,
                receipt = result.deleteProfile.mutation,
            )
            ExecuteRequest.OperationCase.QUERY_MUTATION -> validateMutationQuery(
                request.execute.queryMutation,
                result.queryMutation,
            )
            ExecuteRequest.OperationCase.LIST_MUTATIONS -> validateMutationList(result.listMutations)
            ExecuteRequest.OperationCase.GET_RUNTIME_CONFIG -> {
                val runtime = result.getRuntimeConfig
                if (runtime.profileId != request.execute.getRuntimeConfig.profileId) {
                    throw data(
                        "get_runtime_config.profile_id",
                        "Core returned runtime state for a different profile",
                    )
                }
                if (!runtime.hasStateVersion()) {
                    throw data("get_runtime_config.state_version", "Core runtime snapshot omitted StateVersion")
                }
                AndroidCoreStateVersion.fromProto(
                    runtime.stateVersion,
                    "get_runtime_config.state_version",
                )
            }
            ExecuteRequest.OperationCase.LIST_RUNTIME_OBSERVATIONS ->
                validateRuntimeObservationPage(
                    request.execute.listRuntimeObservations,
                    result.listRuntimeObservations,
                )
            ExecuteRequest.OperationCase.LIST_RUNTIME_METRIC_SAMPLES ->
                validateRuntimeMetricSamplePage(
                    request.execute.listRuntimeMetricSamples,
                    result.listRuntimeMetricSamples,
                )
            ExecuteRequest.OperationCase.LIST_RUNTIME_CHANGES ->
                validateRuntimeChangePage(
                    request.execute.listRuntimeChanges,
                    result.listRuntimeChanges,
                )
            ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT -> validateTunnelArtifact(
                request.execute.prepareTunnelArtifact,
                result.prepareTunnelArtifact,
            )
            ExecuteRequest.OperationCase.PREVIEW_PROFILE_ARTIFACT ->
                validateProfileArtifactPreview(
                    request.execute.previewProfileArtifact,
                    result.previewProfileArtifact,
                )
            ExecuteRequest.OperationCase.RECONCILE_EXPIRED_DECISION_CACHES ->
                validateDecisionCacheExpiry(
                    request.execute.reconcileExpiredDecisionCaches,
                    result.reconcileExpiredDecisionCaches,
                )
            ExecuteRequest.OperationCase.UPSERT_RUNTIME_POLICY -> validateMutation(
                request,
                operation,
                "upsert_runtime_policy",
                request.execute.upsertRuntimePolicy.profileId,
                result.upsertRuntimePolicy,
            )
            ExecuteRequest.OperationCase.UPSERT_RULE_OVERLAY -> validateMutation(
                request,
                operation,
                "upsert_rule_overlay",
                request.execute.upsertRuleOverlay.profileId,
                result.upsertRuleOverlay,
            )
            ExecuteRequest.OperationCase.DELETE_RULE_OVERLAY -> validateMutation(
                request,
                operation,
                "delete_rule_overlay",
                request.execute.deleteRuleOverlay.profileId,
                result.deleteRuleOverlay,
            )
            ExecuteRequest.OperationCase.CLEAR_DECISION_CACHE -> validateMutation(
                request,
                operation,
                "clear_decision_cache",
                request.execute.clearDecisionCache.profileId,
                result.clearDecisionCache,
            )
            ExecuteRequest.OperationCase.RESTORE_DECISION_CACHE -> validateMutation(
                request,
                operation,
                "restore_decision_cache",
                request.execute.restoreDecisionCache.profileId,
                result.restoreDecisionCache,
            )
            ExecuteRequest.OperationCase.CLEAR_RUNTIME_DIAGNOSTICS -> validateMutation(
                request,
                operation,
                "clear_runtime_diagnostics",
                request.execute.clearRuntimeDiagnostics.profileId,
                result.clearRuntimeDiagnostics,
            )
            ExecuteRequest.OperationCase.APPLY_RUNTIME_PERSISTENT_REPAIR,
            ExecuteRequest.OperationCase.REVOKE_RUNTIME_PERSISTENT_REPAIR,
            ExecuteRequest.OperationCase.SET_RUNTIME_PERSISTENT_REPAIR_ENABLED -> {
                val toggle = request.execute.hasSetRuntimePersistentRepairEnabled()
                val apply = request.execute.hasApplyRuntimePersistentRepair()
                val profile = if(toggle) request.execute.setRuntimePersistentRepairEnabled.profileId else if(apply) request.execute.applyRuntimePersistentRepair.profileId else request.execute.revokeRuntimePersistentRepair.profileId
                val v = if(toggle) result.setRuntimePersistentRepairEnabled else if(apply) result.applyRuntimePersistentRepair else result.revokeRuntimePersistentRepair
                validateMutation(request,operation,"persistent_repair",profile,RuntimeMutationResponse.newBuilder().setProfileId(v.profileId).setMutation(v.mutation).build())
            }
            ExecuteRequest.OperationCase.APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE,
            ExecuteRequest.OperationCase.REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE -> {
                val apply = request.execute.hasApplyRuntimeTemporaryTargetRoute()
                val commandProfile = if (apply) request.execute.applyRuntimeTemporaryTargetRoute.profileId
                    else request.execute.revokeRuntimeTemporaryTargetRoute.profileId
                val response = if (apply) result.applyRuntimeTemporaryTargetRoute else result.revokeRuntimeTemporaryTargetRoute
                validateMutation(request, operation, "temporary_target_route", commandProfile,
                    RuntimeMutationResponse.newBuilder().setProfileId(response.profileId).setMutation(response.mutation).build())
            }
            ExecuteRequest.OperationCase.CLEAR_RUNTIME_TARGET_EVIDENCE -> validateMutation(
                request, operation, "clear_runtime_target_evidence",
                request.execute.clearRuntimeTargetEvidence.profileId,
                RuntimeMutationResponse.newBuilder()
                    .setProfileId(result.clearRuntimeTargetEvidence.profileId)
                    .setMutation(result.clearRuntimeTargetEvidence.mutation).build(),
            )
            ExecuteRequest.OperationCase.ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY -> {
                val adoption = result.adoptLegacyRoutingPolicyAuthority
                if (!adoption.hasMutation()) {
                    throw data(
                        "adopt_legacy_routing_policy_authority.mutation",
                        "Core adoption response omitted its durable receipt",
                    )
                }
                validateCommittedReceipt(
                    request,
                    "adopt_legacy_routing_policy_authority",
                    adoption.mutation,
                )
                if (!PROFILE_CONTENT_SHA256.matches(adoption.adoptionWitnessSha256)) {
                    throw data(
                        "adopt_legacy_routing_policy_authority.adoption_witness_sha256",
                        "Core adoption response omitted its canonical witness",
                    )
                }
            }
            else -> throw data("execute.result", "Core returned an unsupported runtime result")
        }
        return result
    }

    private fun validateProfile(
        profile: app.netpilot.contract.v1.Profile,
        field: String,
    ) {
        if (profile.id.isBlank() || profile.sourceName.isBlank() || profile.engine.isBlank()) {
            throw data(field, "Core profile projection omitted its stable identity")
        }
        if (
            profile.contentSizeBytes <= 0 ||
            profile.contentSizeBytes > MAX_STORED_PROFILE_BYTES ||
            !PROFILE_CONTENT_SHA256.matches(profile.contentSha256)
        ) {
            throw data(field, "Core profile projection omitted valid content metadata")
        }
        if (
            profile.nodesCount > MAX_PROFILE_ITEMS ||
            profile.proxyGroupsCount > MAX_PROFILE_ITEMS ||
            profile.rulesCount > MAX_PROFILE_ITEMS ||
            profile.warningsCount > MAX_PROFILE_ITEMS
        ) {
            throw data(field, "Core profile projection exceeds its collection bounds")
        }
        profile.nodesList.forEachIndexed { index, node ->
            if (node.displayName.isBlank() || node.type.isBlank()) {
                throw data("$field.nodes[$index]", "Core profile node is incomplete")
            }
        }
        profile.proxyGroupsList.forEachIndexed { index, group ->
            if (group.name.isBlank() || group.type.isBlank()) {
                throw data("$field.proxy_groups[$index]", "Core profile group is incomplete")
            }
        }
    }

    private fun validateProfileSummary(
        summary: app.netpilot.contract.v1.ProfileSummary,
        field: String,
    ) {
        if (summary.id.isBlank() || summary.sourceName.isBlank() || summary.engine.isBlank()) {
            throw data(field, "Core profile summary omitted its stable identity")
        }
        if (summary.importedUnixSeconds < 0 || summary.updatedUnixSeconds < 0) {
            throw data(field, "Core profile summary omitted valid timestamps")
        }
        if (
            summary.contentSizeBytes <= 0 ||
            summary.contentSizeBytes > MAX_STORED_PROFILE_BYTES ||
            !PROFILE_CONTENT_SHA256.matches(summary.contentSha256)
        ) {
            throw data(field, "Core profile summary omitted valid content metadata")
        }
        if (
            summary.nodeCount < 0 || summary.nodeCount > MAX_PROFILE_ITEMS ||
            summary.proxyGroupCount < 0 || summary.proxyGroupCount > MAX_PROFILE_ITEMS ||
            summary.ruleCount < 0 || summary.ruleCount > MAX_PROFILE_ITEMS ||
            summary.warningCount < 0 || summary.warningCount > MAX_PROFILE_ITEMS
        ) {
            throw data(field, "Core profile summary exceeds its collection bounds")
        }
    }

    private fun validateProfileContent(
        request: app.netpilot.contract.v1.GetProfileContentRequest,
        response: app.netpilot.contract.v1.GetProfileContentResponse,
    ) {
        val bytes = response.content.toByteArray(Charsets.UTF_8)
        val computedSHA256 =
            "sha256:${MessageDigest.getInstance("SHA-256").digest(bytes).toLowercaseHex()}"
        if (
            request.profileId.isBlank() ||
            response.profileId != request.profileId ||
            !PROFILE_CONTENT_SHA256.matches(request.expectedContentSha256) ||
            response.contentSha256 != request.expectedContentSha256 ||
            response.contentSizeBytes <= 0 ||
            response.contentSizeBytes > MAX_READABLE_PROFILE_BYTES ||
            response.contentSizeBytes != bytes.size.toLong() ||
            response.contentSha256 != computedSHA256
        ) {
            throw data(
                "get_profile_content",
                "Core profile content does not match its metadata fence",
            )
        }
        if (!response.hasStateVersion()) {
            throw data(
                "get_profile_content.state_version",
                "Core profile content omitted StateVersion",
            )
        }
        AndroidCoreStateVersion.fromProto(
            response.stateVersion,
            "get_profile_content.state_version",
        )
    }

    private fun validateProfileDetailRequest(
        request: app.netpilot.contract.v1.GetProfileDetailRequest,
    ) {
        if (
            request.profileId.isBlank() ||
            request.profileId != request.profileId.trim() ||
            request.profileId.length > MAX_PROFILE_ID_LENGTH ||
            request.profileId.any(Char::isISOControl)
        ) {
            throw transportArgument(
                "get_profile_detail.profile_id",
                "profile detail profile_id is invalid",
            )
        }
        if (!PROFILE_CONTENT_SHA256.matches(request.expectedContentSha256)) {
            throw transportArgument(
                "get_profile_detail.expected_content_sha256",
                "profile detail expected_content_sha256 is invalid",
            )
        }
        if (
            request.hasMinimumStateVersion() &&
            !AndroidCoreStateVersion.isCanonical(
                request.minimumStateVersion.lineage,
                request.minimumStateVersion.generation,
            )
        ) {
            throw transportArgument(
                "get_profile_detail.minimum_state_version",
                "profile detail minimum_state_version is invalid",
            )
        }
    }

    private fun validateProfileDetail(
        request: app.netpilot.contract.v1.GetProfileDetailRequest,
        response: app.netpilot.contract.v1.GetProfileDetailResponse,
    ) {
        if (!response.hasProfile()) {
            throw data(
                "get_profile_detail.profile",
                "Core profile detail omitted its profile",
            )
        }
        validateProfile(response.profile, "get_profile_detail.profile")
        if (response.profile.id != request.profileId) {
            throw data(
                "get_profile_detail.profile.id",
                "Core returned profile detail for a different profile",
            )
        }
        if (response.profile.contentSha256 != request.expectedContentSha256) {
            throw data(
                "get_profile_detail.profile.content_sha256",
                "Core profile detail does not match its content hash fence",
            )
        }
        if (response.updatedUnixSeconds < 0) {
            throw data(
                "get_profile_detail.updated_unix_seconds",
                "Core profile detail update time is invalid",
            )
        }
        if (!response.hasStateVersion()) {
            throw data(
                "get_profile_detail.state_version",
                "Core profile detail omitted StateVersion",
            )
        }
        val stateVersion = AndroidCoreStateVersion.fromProto(
            response.stateVersion,
            "get_profile_detail.state_version",
        )
        if (request.hasMinimumStateVersion()) {
            val minimum = AndroidCoreStateVersion.fromProto(
                request.minimumStateVersion,
                "get_profile_detail.minimum_state_version",
            )
            if (!stateVersion.covers(minimum)) {
                throw data(
                    "get_profile_detail.state_version",
                    "Core profile detail does not cover its minimum StateVersion",
                )
            }
        }
    }

    private fun validateRoutingPolicyAdoptionRequest(
        request: app.netpilot.contract.v1.AdoptLegacyRoutingPolicyAuthorityRequest,
    ) {
        if (
            !request.hasExpectedCatalogStateVersion() ||
            !AndroidCoreStateVersion.isCanonical(
                request.expectedCatalogStateVersion.lineage,
                request.expectedCatalogStateVersion.generation,
            ) ||
            !request.hasLegacyHostStateVersion() ||
            !HOST_STATE_LINEAGE.matches(request.legacyHostStateVersion.lineage) ||
            request.legacyHostStateVersion.generation <= 0 ||
            request.legacyPreferencesGeneration <= 0
        ) {
            throw transportArgument(
                "adopt_legacy_routing_policy_authority",
                "routing-policy adoption authority fence is invalid",
            )
        }
    }

    private fun validateBuiltInPolicyCatalogRequest(request: ListBuiltInPoliciesRequest) {
        if (
            !runtimeProfileIDIsCanonical(request.profileId) ||
            !PROFILE_CONTENT_SHA256.matches(request.expectedProfileContentSha256)
        ) {
            throw transportArgument(
                "list_built_in_policies",
                "built-in policy Profile fence is invalid",
            )
        }
        if (
            request.hasMinimumStateVersion() &&
            !AndroidCoreStateVersion.isCanonical(
                request.minimumStateVersion.lineage,
                request.minimumStateVersion.generation,
            )
        ) {
            throw transportArgument(
                "list_built_in_policies.minimum_state_version",
                "built-in policy minimum StateVersion is invalid",
            )
        }
    }

    private fun validateBuiltInPolicyCatalog(
        request: ListBuiltInPoliciesRequest,
        response: ListBuiltInPoliciesResponse,
    ) {
        if (
            response.serializedSize <= 0 ||
            response.serializedSize >= MAX_BUILT_IN_POLICY_RESPONSE_BYTES ||
            response.profileId != request.profileId ||
            response.profileContentSha256 != request.expectedProfileContentSha256 ||
            !PROFILE_CONTENT_SHA256.matches(response.catalogSha256) ||
            response.policiesCount !in 1..MAX_BUILT_IN_POLICY_COUNT ||
            !response.hasStateVersion()
        ) {
            throw data(
                "list_built_in_policies",
                "Core built-in policy catalog identity or size is invalid",
            )
        }
        AndroidCoreStateVersion.fromProto(
            response.stateVersion,
            "list_built_in_policies.state_version",
        )
        val refs = mutableSetOf<Pair<String, Int>>()
        val orders = mutableSetOf<Int>()
        var previousOrder = 0
        response.policiesList.forEachIndexed { index, resolution ->
            val field = "list_built_in_policies.policies[$index]"
            val ref = resolution.ref
            if (
                !resolution.hasRef() ||
                !BUILT_IN_POLICY_ID.matches(ref.id) ||
                ref.version !in 1..Int.MAX_VALUE ||
                !refs.add(ref.id to ref.version) ||
                resolution.displayOrder <= previousOrder ||
                !orders.add(resolution.displayOrder) ||
                !routingPolicyKeyIsCanonical(resolution.displayNameKey) ||
                !routingPolicyKeyIsCanonical(resolution.descriptionKey) ||
                !routingPolicyKeyIsCanonical(resolution.iconKey) ||
                resolution.compatibility ==
                RoutingPolicyCompatibility.ROUTING_POLICY_COMPATIBILITY_UNSPECIFIED ||
                resolution.compatibility == RoutingPolicyCompatibility.UNRECOGNIZED ||
                resolution.issuesCount > MAX_ROUTING_POLICY_ISSUES ||
                resolution.hasResolved() == (resolution.issuesCount > 0)
            ) {
                throw data(field, "Core built-in policy resolution is non-canonical")
            }
            previousOrder = resolution.displayOrder
            resolution.issuesList.forEachIndexed { issueIndex, issue ->
                if (
                    !routingPolicyKeyIsCanonical(issue.code) ||
                    !routingPolicyKeyIsCanonical(issue.messageKey) ||
                    (issue.field.isNotEmpty() && !routingPolicyKeyIsCanonical(issue.field)) ||
                    (issue.hasPath() && !runtimePathIsCanonical(true, issue.path))
                ) {
                    throw data(
                        "$field.issues[$issueIndex]",
                        "Core routing-policy issue is non-canonical",
                    )
                }
            }
            if (resolution.hasResolved()) {
                validateRoutingPolicyBundle(
                    resolution.resolved,
                    response.profileId,
                    response.profileContentSha256,
                    field,
                )
                if (resolution.resolved.compatibility != resolution.compatibility) {
                    throw data(field, "Core resolution compatibility differs from its bundle")
                }
            }
        }
    }

    private fun validateRoutingPolicyBundle(
        bundle: RoutingPolicyBundle,
        profileID: String,
        profileContentSHA256: String,
        field: String,
    ) {
        if (
            bundle.profileId != profileID ||
            bundle.resolvedProfileContentSha256 != profileContentSHA256 ||
            !PROFILE_CONTENT_SHA256.matches(bundle.policySha256) ||
            !bundle.hasRuntimePolicy() ||
            !runtimePolicyRollbackIsCanonical(bundle.runtimePolicy, profileID) ||
            !bundle.hasDynamicRulesEnabled() ||
            bundle.compatibility ==
            RoutingPolicyCompatibility.ROUTING_POLICY_COMPATIBILITY_UNSPECIFIED ||
            bundle.compatibility == RoutingPolicyCompatibility.UNRECOGNIZED ||
            bundle.migrationState ==
            RoutingPolicyMigrationState.ROUTING_POLICY_MIGRATION_STATE_UNSPECIFIED ||
            bundle.migrationState == RoutingPolicyMigrationState.UNRECOGNIZED ||
            bundle.issuesCount > MAX_ROUTING_POLICY_ISSUES ||
            (bundle.compatibility ==
                RoutingPolicyCompatibility.ROUTING_POLICY_COMPATIBILITY_APPLICABLE &&
                bundle.issuesCount != 0) ||
            (bundle.mode == RoutingPolicyMode.ROUTING_POLICY_MODE_BUILT_IN && !bundle.hasBuiltIn()) ||
            (bundle.mode == RoutingPolicyMode.ROUTING_POLICY_MODE_CUSTOM && bundle.hasBuiltIn()) ||
            bundle.mode == RoutingPolicyMode.ROUTING_POLICY_MODE_UNSPECIFIED ||
            bundle.mode == RoutingPolicyMode.UNRECOGNIZED
        ) {
            throw data(field, "Core routing-policy bundle is non-canonical")
        }
    }

    private fun routingPolicyKeyIsCanonical(value: String): Boolean =
        value.toByteArray(Charsets.UTF_8).size <= MAX_ROUTING_POLICY_KEY_BYTES &&
            ROUTING_POLICY_KEY.matches(value)

    private fun validatePutProfileContent(
        request: app.netpilot.contract.v1.PutProfileContentRequest,
        response: app.netpilot.contract.v1.PutProfileContentResponse,
    ) {
        val requestedLease = when (request.actionCase) {
            app.netpilot.contract.v1.PutProfileContentRequest.ActionCase.BEGIN ->
                request.begin.takeIf { it.hasLease() }?.lease
            app.netpilot.contract.v1.PutProfileContentRequest.ActionCase.APPEND ->
                request.append.takeIf { it.hasLease() }?.lease
            app.netpilot.contract.v1.PutProfileContentRequest.ActionCase.QUERY ->
                request.query.takeIf { it.hasLease() }?.lease
            app.netpilot.contract.v1.PutProfileContentRequest.ActionCase.FINALIZE ->
                request.finalize.takeIf { it.hasLease() }?.lease
            app.netpilot.contract.v1.PutProfileContentRequest.ActionCase.RELEASE ->
                request.release.takeIf { it.hasLease() }?.lease
            app.netpilot.contract.v1.PutProfileContentRequest.ActionCase.ACTION_NOT_SET,
            null,
            -> null
        } ?: throw data(
            "put_profile_content.action",
            "Core profile content request omitted its lease",
        )
        validateProfileContentLease(requestedLease, "put_profile_content.request.lease")
        if (!response.hasLease() || response.lease != requestedLease) {
            throw data(
                "put_profile_content.lease",
                "Core returned a different profile content lease",
            )
        }
        if (
            !response.hasState() ||
            response.state == PutProfileContentState.PUT_PROFILE_CONTENT_STATE_UNSPECIFIED ||
            response.state == PutProfileContentState.UNRECOGNIZED ||
            !response.hasBytesReceived() ||
            response.bytesReceived > requestedLease.descriptor.contentSizeBytes ||
            !response.hasReplayed()
        ) {
            throw data(
                "put_profile_content",
                "Core profile content progress is incomplete or invalid",
            )
        }
        when (response.state) {
            PutProfileContentState.PUT_PROFILE_CONTENT_STATE_UPLOADING ->
                if (response.bytesReceived > requestedLease.descriptor.contentSizeBytes) {
                    throw data(
                        "put_profile_content.bytes_received",
                        "uploading content exceeds its declared size",
                    )
                }
            PutProfileContentState.PUT_PROFILE_CONTENT_STATE_COMPLETE ->
                if (response.bytesReceived != requestedLease.descriptor.contentSizeBytes) {
                    throw data(
                        "put_profile_content.bytes_received",
                        "completed content must match its declared size",
                    )
                }
            PutProfileContentState.PUT_PROFILE_CONTENT_STATE_RELEASED ->
                if (response.bytesReceived != 0L) {
                    throw data(
                        "put_profile_content.bytes_received",
                        "released content must report zero retained bytes",
                    )
                }
            PutProfileContentState.PUT_PROFILE_CONTENT_STATE_UNSPECIFIED,
            PutProfileContentState.UNRECOGNIZED,
            -> Unit
        }
    }

    private fun validateProfileContentLease(
        lease: ProfileContentLease,
        field: String,
    ) {
        if (
            !lease.hasOpaqueToken() ||
            lease.opaqueToken.isBlank() ||
            lease.opaqueToken != lease.opaqueToken.trim() ||
            lease.opaqueToken.length > MAX_PROFILE_CONTENT_TOKEN_LENGTH ||
            lease.opaqueToken.any(Char::isISOControl) ||
            !lease.hasDescriptor() ||
            !lease.hasCreatedUnixMs() ||
            !lease.hasExpiresUnixMs() ||
            lease.createdUnixMs <= 0 ||
            lease.expiresUnixMs <= lease.createdUnixMs ||
            lease.expiresUnixMs - lease.createdUnixMs > MAX_PROFILE_CONTENT_LEASE_MS
        ) {
            throw data(field, "profile content lease is non-canonical")
        }
        validateProfileContentDescriptor(lease.descriptor, "$field.descriptor", AndroidDailyCoreValidation.MAX_BACKUP_BYTES)
    }

    private fun validateProfileContentDescriptor(
        descriptor: ProfileContentDescriptor,
        field: String,
        maximum: Long = MAX_PROFILE_CONTENT_BYTES,
    ) {
        if (
            !descriptor.hasContentSizeBytes() ||
            descriptor.contentSizeBytes == 0L ||
            descriptor.contentSizeBytes > maximum ||
            !descriptor.hasContentSha256() ||
            !PROFILE_CONTENT_SHA256.matches(descriptor.contentSha256)
        ) {
            throw data(field, "profile content descriptor is invalid")
        }
    }

    private fun validateProfileListRequest(
        request: app.netpilot.contract.v1.ListProfilesRequest,
    ) {
        if (request.pageSize > MAX_PROFILE_COUNT) {
            throw AndroidControlV1OperationException(
                code = ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
                origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
                message = "profile catalogue page_size exceeds the supported maximum",
                violations = listOf(
                    FieldViolation.newBuilder()
                        .setField("list_profiles.page_size")
                        .setDescription("page_size must be between 0 and $MAX_PROFILE_COUNT")
                        .build(),
                ),
            )
        }
        if (
            request.pageToken.isNotEmpty() &&
            (
                request.pageToken.length > MAX_PROFILE_PAGE_TOKEN_LENGTH ||
                    request.pageToken != request.pageToken.trim() ||
                    request.pageToken.any(Char::isISOControl)
                )
        ) {
            throw AndroidControlV1OperationException(
                code = ErrorCode.ERROR_CODE_CONFLICT,
                origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
                message = "profile catalogue continuation is invalid; restart from the first page",
                retryable = true,
                violations = listOf(
                    FieldViolation.newBuilder()
                        .setField("list_profiles.page_token")
                        .setDescription("discard the opaque token and restart pagination")
                        .build(),
                ),
            )
        }
        if (
            request.hasMinimumStateVersion() &&
            !AndroidCoreStateVersion.isCanonical(
                request.minimumStateVersion.lineage,
                request.minimumStateVersion.generation,
            )
        ) {
            throw AndroidControlV1OperationException(
                code = ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
                origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
                message = "profile catalogue minimum_state_version is invalid",
                violations = listOf(
                    FieldViolation.newBuilder()
                        .setField("list_profiles.minimum_state_version")
                        .setDescription("use a canonical positive Core StateVersion")
                        .build(),
                ),
            )
        }
    }

    private fun validateRuntimeObservationPageRequest(
        request: ListRuntimeObservationsRequest,
    ) {
        when (request.pageCase) {
            ListRuntimeObservationsRequest.PageCase.START -> {
                val start = request.start
                if (!runtimeEvidenceOwnerIsCanonical(start.owner)) {
                    throw transportArgument(
                        "list_runtime_observations.start.owner",
                        "runtime evidence owner is non-canonical",
                    )
                }
                if (
                    start.pageSize < 0 ||
                    start.pageSize > MAX_RUNTIME_OBSERVATION_PAGE_SIZE
                ) {
                    throw transportArgument(
                        "list_runtime_observations.start.page_size",
                        "runtime observation page_size exceeds the supported maximum",
                    )
                }
                if (
                    start.hasMinimumStateVersion() &&
                    !AndroidCoreStateVersion.isCanonical(
                        start.minimumStateVersion.lineage,
                        start.minimumStateVersion.generation,
                    )
                ) {
                    throw transportArgument(
                        "list_runtime_observations.start.minimum_state_version",
                        "runtime observation minimum_state_version is invalid",
                    )
                }
            }
            ListRuntimeObservationsRequest.PageCase.PAGE_TOKEN -> {
                if (!RUNTIME_OBSERVATION_PAGE_TOKEN.matches(request.pageToken)) {
                    throw AndroidControlV1OperationException(
                        code = ErrorCode.ERROR_CODE_CONFLICT,
                        origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
                        message = "runtime observation continuation is invalid; restart from the first page",
                        retryable = true,
                        violations = listOf(
                            FieldViolation.newBuilder()
                                .setField("list_runtime_observations.page_token")
                                .setDescription("discard the opaque token and restart pagination")
                                .build(),
                        ),
                    )
                }
            }
            ListRuntimeObservationsRequest.PageCase.PAGE_NOT_SET,
            null,
            -> throw transportArgument(
                "list_runtime_observations.page",
                "runtime observation page selector is required",
            )
        }
    }

    private fun validateRuntimeObservationPage(
        request: ListRuntimeObservationsRequest,
        response: ListRuntimeObservationsResponse,
    ) {
        validateRuntimeEvidenceOwner(
            response.owner,
            "list_runtime_observations.owner",
        )
        if (
            request.pageCase == ListRuntimeObservationsRequest.PageCase.START &&
            response.owner != request.start.owner
        ) {
            throw data(
                "list_runtime_observations.owner",
                "Core returned observations for a different owner",
            )
        }
        val responseVersion = if (response.hasStateVersion()) {
            AndroidCoreStateVersion.fromProto(
                response.stateVersion,
                "list_runtime_observations.state_version",
            )
        } else {
            throw data(
                "list_runtime_observations.state_version",
                "Core observation snapshot omitted StateVersion",
            )
        }
        if (
            request.pageCase == ListRuntimeObservationsRequest.PageCase.START &&
            request.start.hasMinimumStateVersion() &&
            !responseVersion.covers(
                AndroidCoreStateVersion.fromProto(
                    request.start.minimumStateVersion,
                    "list_runtime_observations.start.minimum_state_version",
                ),
            )
        ) {
            throw data(
                "list_runtime_observations.state_version",
                "Core observation snapshot does not cover the requested state",
            )
        }
        if (
            !RUNTIME_OBSERVATION_SNAPSHOT_ID.matches(response.snapshotId) ||
            response.snapshotUnixMs <= 0 ||
            response.sourceTotal < 0 ||
            response.matchedTotal < 0 ||
            response.matchedTotal > response.sourceTotal ||
            response.observationsCount.toLong() > response.matchedTotal.toLong() ||
            response.observationsCount > MAX_RUNTIME_OBSERVATION_PAGE_SIZE ||
            (
                request.pageCase == ListRuntimeObservationsRequest.PageCase.START &&
                    request.start.pageSize > 0 &&
                    response.observationsCount > request.start.pageSize
                )
        ) {
            throw data(
                "list_runtime_observations",
                "Core observation snapshot metadata is inconsistent",
            )
        }
        if (
            response.nextPageToken.isNotEmpty() &&
            (
                !RUNTIME_OBSERVATION_PAGE_TOKEN.matches(response.nextPageToken) ||
                    response.observationsCount == 0 ||
                    response.matchedTotal.toLong() <= response.observationsCount.toLong()
                )
        ) {
            throw data(
                "list_runtime_observations.next_page_token",
                "Core observation continuation metadata is inconsistent",
            )
        }
        val identities = mutableSetOf<String>()
        response.observationsList.forEachIndexed { index, observation ->
            validateRuntimeObservation(
                observation,
                response.owner,
                "list_runtime_observations.observations[$index]",
            )
            if (!identities.add(runtimeObservationIdentity(observation))) {
                throw data(
                    "list_runtime_observations.observations[$index]",
                    "Core observation page contains a duplicate identity",
                )
            }
        }
        if (!runtimeObservationsAreCanonical(response.observationsList)) {
            throw data(
                "list_runtime_observations.observations",
                "Core observation page ordering is inconsistent",
            )
        }
    }

    private fun validateRuntimeEvidenceOwner(
        owner: RuntimeEvidenceOwner,
        field: String,
    ) {
        if (!runtimeEvidenceOwnerIsCanonical(owner)) {
            throw data(field, "runtime evidence owner is non-canonical")
        }
    }

    private fun runtimeEvidenceOwnerIsCanonical(
        owner: RuntimeEvidenceOwner,
    ): Boolean =
        !(
            owner.profileId.isBlank() ||
            owner.profileId != owner.profileId.trim() ||
            owner.profileId.length > MAX_PROFILE_ID_LENGTH ||
            owner.profileId.any(Char::isISOControl) ||
            !owner.hasTunnelSession() ||
            !owner.tunnelSession.hasRef() ||
            !RUNTIME_EVIDENCE_SESSION.matches(
                owner.tunnelSession.ref.opaqueId,
            ) ||
            owner.tunnelSession.ref.opaqueId.all { it == '0' } ||
            owner.tunnelSession.ref.generation <= 0 ||
            owner.tunnelSession.revision <= 0 ||
            owner.tunnelSession.updatedUnixMs <= 0 ||
            !owner.hasTunnelArtifact() ||
            !RUNTIME_EVIDENCE_SHA256.matches(
                owner.tunnelArtifact.configSha256,
            ) ||
            !owner.tunnelArtifact.hasSourceStateVersion() ||
            !AndroidCoreStateVersion.isCanonical(
                owner.tunnelArtifact.sourceStateVersion.lineage,
                owner.tunnelArtifact.sourceStateVersion.generation,
            ) ||
            !owner.tunnelArtifact.hasSmartRouting()
        )

    private fun validateRuntimeObservation(
        observation: RuntimeObservation,
        owner: RuntimeEvidenceOwner,
        field: String,
    ) {
        val provenance = observation.provenance
        if (
            !RUNTIME_EVIDENCE_ID.matches(observation.id) ||
            observation.profileId != owner.profileId ||
            observation.uploadBytes < 0 ||
            observation.downloadBytes < 0 ||
            observation.createdUnixSeconds < 0 ||
            observation.observedUnixSeconds < 0 ||
            observation.closedUnixSeconds < 0 ||
            !runtimeTransferObservationIsValid(observation) ||
            !observation.hasProvenance() ||
            provenance.profileId != owner.profileId ||
            provenance.tunnelSession != owner.tunnelSession ||
            provenance.tunnelArtifact != owner.tunnelArtifact ||
            !validRuntimeEvidenceProducer(provenance.producer)
        ) {
            throw data(field, "runtime observation is non-canonical or has another owner")
        }
    }

    private fun validRuntimeEvidenceProducer(
        producer: app.netpilot.contract.v1.RuntimeEvidenceProducerRef,
    ): Boolean {
        val expectedPrefix = when (producer.kind) {
            RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR -> "rm1"
            RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE -> "ap1"
            RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE -> "mp1"
            RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST -> "sp1"
            else -> return false
        }
        return producer.generation > 0 &&
            RUNTIME_EVIDENCE_PRODUCER.matches(producer.opaqueId) &&
            producer.opaqueId.startsWith("$expectedPrefix:") &&
            producer.opaqueId.substringAfter(':').any { it != '0' }
    }

    private fun runtimeObservationsAreCanonical(
        observations: List<RuntimeObservation>,
    ): Boolean = observations.zipWithNext().all { (left, right) ->
        runtimeObservationOrderKey(left) <= runtimeObservationOrderKey(right)
    }

    private fun runtimeObservationOrderKey(
        observation: RuntimeObservation,
    ): String {
        val provenance = observation.provenance
        val reverseObserved = Long.MAX_VALUE - observation.observedUnixSeconds
        val reverseCreated = Long.MAX_VALUE - observation.createdUnixSeconds
        return "%019d\u0000%019d\u0000%s\u0000%s\u0000%020d\u0000%s".format(
            reverseObserved,
            reverseCreated,
            observation.id,
            provenance.producer.opaqueId,
            provenance.producer.generation,
            provenance.producer.kind.name,
        )
    }

    private fun runtimeObservationIdentity(
        observation: RuntimeObservation,
    ): String {
        val producer = observation.provenance.producer
        return listOf(
            observation.id,
            producer.opaqueId,
            producer.generation.toString(),
            producer.kind.name,
        ).joinToString("\u0000")
    }

    private fun validateRuntimeMetricSamplePageRequest(
        request: ListRuntimeMetricSamplesRequest,
    ) {
        when (request.pageCase) {
            ListRuntimeMetricSamplesRequest.PageCase.START -> {
                val start = request.start
                if (!runtimeEvidenceOwnerIsCanonical(start.owner)) {
                    throw transportArgument(
                        "list_runtime_metric_samples.start.owner",
                        "runtime evidence owner is non-canonical",
                    )
                }
                if (
                    start.pageSize < 0 ||
                    start.pageSize > MAX_RUNTIME_METRIC_SAMPLE_PAGE_SIZE
                ) {
                    throw transportArgument(
                        "list_runtime_metric_samples.start.page_size",
                        "runtime metric sample page_size exceeds the supported maximum",
                    )
                }
                if (
                    start.hasMinimumStateVersion() &&
                    !AndroidCoreStateVersion.isCanonical(
                        start.minimumStateVersion.lineage,
                        start.minimumStateVersion.generation,
                    )
                ) {
                    throw transportArgument(
                        "list_runtime_metric_samples.start.minimum_state_version",
                        "runtime metric sample minimum_state_version is invalid",
                    )
                }
            }
            ListRuntimeMetricSamplesRequest.PageCase.PAGE_TOKEN -> {
                if (!RUNTIME_METRIC_SAMPLE_PAGE_TOKEN.matches(request.pageToken)) {
                    throw invalidRuntimePageContinuation(
                        "list_runtime_metric_samples.page_token",
                        "runtime metric sample continuation is invalid; restart from the first page",
                    )
                }
            }
            ListRuntimeMetricSamplesRequest.PageCase.PAGE_NOT_SET,
            null,
            -> throw transportArgument(
                "list_runtime_metric_samples.page",
                "runtime metric sample page selector is required",
            )
        }
    }

    private fun validateRuntimeChangePageRequest(
        request: ListRuntimeChangesRequest,
    ) {
        when (request.pageCase) {
            ListRuntimeChangesRequest.PageCase.START -> {
                val start = request.start
                if (!runtimeProfileIDIsCanonical(start.profileId)) {
                    throw transportArgument(
                        "list_runtime_changes.start.profile_id",
                        "runtime change profile is non-canonical",
                    )
                }
                if (
                    start.pageSize < 0 ||
                    start.pageSize > MAX_RUNTIME_CHANGE_PAGE_SIZE
                ) {
                    throw transportArgument(
                        "list_runtime_changes.start.page_size",
                        "runtime change page_size exceeds the supported maximum",
                    )
                }
                if (
                    start.hasMinimumStateVersion() &&
                    !AndroidCoreStateVersion.isCanonical(
                        start.minimumStateVersion.lineage,
                        start.minimumStateVersion.generation,
                    )
                ) {
                    throw transportArgument(
                        "list_runtime_changes.start.minimum_state_version",
                        "runtime change minimum_state_version is invalid",
                    )
                }
            }
            ListRuntimeChangesRequest.PageCase.PAGE_TOKEN -> {
                if (!RUNTIME_CHANGE_PAGE_TOKEN.matches(request.pageToken)) {
                    throw invalidRuntimePageContinuation(
                        "list_runtime_changes.page_token",
                        "runtime change continuation is invalid; restart from the first page",
                    )
                }
            }
            ListRuntimeChangesRequest.PageCase.PAGE_NOT_SET,
            null,
            -> throw transportArgument(
                "list_runtime_changes.page",
                "runtime change page selector is required",
            )
        }
    }

    private fun invalidRuntimePageContinuation(
        field: String,
        message: String,
    ) = AndroidControlV1OperationException(
        code = ErrorCode.ERROR_CODE_CONFLICT,
        origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
        message = message,
        retryable = true,
        violations = listOf(
            FieldViolation.newBuilder()
                .setField(field)
                .setDescription("discard the opaque token and restart pagination")
                .build(),
        ),
    )

    private fun validateRuntimeMetricSamplePage(
        request: ListRuntimeMetricSamplesRequest,
        response: ListRuntimeMetricSamplesResponse,
    ) {
        validateRuntimeEvidenceOwner(
            response.owner,
            "list_runtime_metric_samples.owner",
        )
        if (
            request.pageCase == ListRuntimeMetricSamplesRequest.PageCase.START &&
            response.owner != request.start.owner
        ) {
            throw data(
                "list_runtime_metric_samples.owner",
                "Core returned metric samples for a different owner",
            )
        }
        val responseVersion = runtimePageStateVersion(
            response.hasStateVersion(),
            response.stateVersion,
            "list_runtime_metric_samples",
        )
        if (
            request.pageCase == ListRuntimeMetricSamplesRequest.PageCase.START &&
            request.start.hasMinimumStateVersion() &&
            !responseVersion.covers(
                AndroidCoreStateVersion.fromProto(
                    request.start.minimumStateVersion,
                    "list_runtime_metric_samples.start.minimum_state_version",
                ),
            )
        ) {
            throw data(
                "list_runtime_metric_samples.state_version",
                "Core metric sample snapshot does not cover the requested state",
            )
        }
        if (
            !RUNTIME_METRIC_SAMPLE_SNAPSHOT_ID.matches(response.snapshotId) ||
            response.snapshotUnixMs <= 0 ||
            response.sourceTotal < 0 ||
            response.matchedTotal < 0 ||
            response.matchedTotal > response.sourceTotal ||
            response.samplesCount.toLong() > response.matchedTotal.toLong() ||
            response.samplesCount > MAX_RUNTIME_METRIC_SAMPLE_PAGE_SIZE ||
            (
                request.pageCase == ListRuntimeMetricSamplesRequest.PageCase.START &&
                    request.start.pageSize > 0 &&
                    response.samplesCount > request.start.pageSize
                )
        ) {
            throw data(
                "list_runtime_metric_samples",
                "Core metric sample snapshot metadata is inconsistent",
            )
        }
        if (
            response.nextPageToken.isNotEmpty() &&
            (
                !RUNTIME_METRIC_SAMPLE_PAGE_TOKEN.matches(response.nextPageToken) ||
                    response.samplesCount == 0 ||
                    response.matchedTotal.toLong() <= response.samplesCount.toLong()
                )
        ) {
            throw data(
                "list_runtime_metric_samples.next_page_token",
                "Core metric sample continuation metadata is inconsistent",
            )
        }
        val identities = mutableSetOf<String>()
        response.samplesList.forEachIndexed { index, sample ->
            validateRuntimeMetricSample(
                sample,
                response.owner,
                "list_runtime_metric_samples.samples[$index]",
            )
            if (!identities.add(runtimeMetricSampleIdentity(sample))) {
                throw data(
                    "list_runtime_metric_samples.samples[$index]",
                    "Core metric sample page contains a duplicate identity",
                )
            }
        }
        if (!runtimeMetricSamplesAreCanonical(response.samplesList)) {
            throw data(
                "list_runtime_metric_samples.samples",
                "Core metric sample page ordering is inconsistent",
            )
        }
    }

    private fun validateRuntimeChangePage(
        request: ListRuntimeChangesRequest,
        response: ListRuntimeChangesResponse,
    ) {
        if (!runtimeProfileIDIsCanonical(response.profileId)) {
            throw data(
                "list_runtime_changes.profile_id",
                "Core runtime change profile is non-canonical",
            )
        }
        if (
            request.pageCase == ListRuntimeChangesRequest.PageCase.START &&
            response.profileId != request.start.profileId
        ) {
            throw data(
                "list_runtime_changes.profile_id",
                "Core returned runtime changes for a different profile",
            )
        }
        val responseVersion = runtimePageStateVersion(
            response.hasStateVersion(),
            response.stateVersion,
            "list_runtime_changes",
        )
        if (
            request.pageCase == ListRuntimeChangesRequest.PageCase.START &&
            request.start.hasMinimumStateVersion() &&
            !responseVersion.covers(
                AndroidCoreStateVersion.fromProto(
                    request.start.minimumStateVersion,
                    "list_runtime_changes.start.minimum_state_version",
                ),
            )
        ) {
            throw data(
                "list_runtime_changes.state_version",
                "Core runtime change snapshot does not cover the requested state",
            )
        }
        if (
            !RUNTIME_CHANGE_SNAPSHOT_ID.matches(response.snapshotId) ||
            response.snapshotUnixMs <= 0 ||
            response.sourceTotal < 0 ||
            response.changesCount.toLong() > response.sourceTotal.toLong() ||
            response.changesCount > MAX_RUNTIME_CHANGE_PAGE_SIZE ||
            (
                request.pageCase == ListRuntimeChangesRequest.PageCase.START &&
                    request.start.pageSize > 0 &&
                    response.changesCount > request.start.pageSize
                )
        ) {
            throw data(
                "list_runtime_changes",
                "Core runtime change snapshot metadata is inconsistent",
            )
        }
        if (
            response.nextPageToken.isNotEmpty() &&
            (
                !RUNTIME_CHANGE_PAGE_TOKEN.matches(response.nextPageToken) ||
                    response.changesCount == 0 ||
                    response.sourceTotal.toLong() <= response.changesCount.toLong()
                )
        ) {
            throw data(
                "list_runtime_changes.next_page_token",
                "Core runtime change continuation metadata is inconsistent",
            )
        }
        val identities = mutableSetOf<String>()
        response.changesList.forEachIndexed { index, change ->
            validateRuntimeChange(
                change,
                response.profileId,
                "list_runtime_changes.changes[$index]",
            )
            if (!identities.add(change.id)) {
                throw data(
                    "list_runtime_changes.changes[$index]",
                    "Core runtime change page contains a duplicate identity",
                )
            }
        }
        if (!runtimeChangesAreCanonical(response.changesList)) {
            throw data(
                "list_runtime_changes.changes",
                "Core runtime change page ordering is inconsistent",
            )
        }
    }

    private fun runtimePageStateVersion(
        present: Boolean,
        version: app.netpilot.contract.v1.StateVersion,
        field: String,
    ): AndroidCoreStateVersion =
        if (present) {
            AndroidCoreStateVersion.fromProto(
                version,
                "$field.state_version",
            )
        } else {
            throw data(
                "$field.state_version",
                "Core runtime page omitted StateVersion",
            )
        }

    private fun runtimeProfileIDIsCanonical(profileID: String): Boolean =
        profileID.isNotBlank() &&
            profileID == profileID.trim() &&
            profileID.length <= MAX_PROFILE_ID_LENGTH &&
            profileID.none(Char::isISOControl)

    private fun validateRuntimeMetricSample(
        sample: MetricSample,
        owner: RuntimeEvidenceOwner,
        field: String,
    ) {
        val provenance = sample.provenance
        if (
            !RUNTIME_EVIDENCE_ID.matches(sample.id) ||
            sample.profileId != owner.profileId ||
            sample.latencyMs < 0 ||
            sample.throughputBps < 0 ||
            sample.transferBytes < 0 ||
            sample.recordedUnixSeconds < 0 ||
            !runtimePathIsCanonical(sample.hasPath(), sample.path) ||
            !sample.hasProvenance() ||
            provenance.profileId != owner.profileId ||
            provenance.tunnelSession != owner.tunnelSession ||
            provenance.tunnelArtifact != owner.tunnelArtifact ||
            !validRuntimeMetricProducer(provenance.producer)
        ) {
            throw data(field, "runtime metric sample is non-canonical or has another owner")
        }
    }

    private fun validateRuntimeChange(
        change: RuntimeChange,
        profileID: String,
        field: String,
    ) {
        if (
            !RUNTIME_CHANGE_ID.matches(change.id) ||
            change.profileId != profileID ||
            change.kind.isBlank() ||
            change.kind != change.kind.trim() ||
            change.action.isBlank() ||
            change.action != change.action.trim() ||
            change.createdUnixSeconds < 0 ||
            (
                change.hasPreviousRuntimePolicy() &&
                    !runtimePolicyRollbackIsCanonical(
                        change.previousRuntimePolicy,
                        profileID,
                    )
                ) ||
            (
                change.hasPreviousRuleOverlay() &&
                    !ruleOverlayRollbackIsCanonical(
                        change.previousRuleOverlay,
                        profileID,
                    )
                ) ||
            (
                change.hasPreviousDecisionCache() &&
                    !decisionCacheRollbackIsCanonical(
                        change.previousDecisionCache,
                        profileID,
                    )
                )
        ) {
            throw data(field, "runtime change is non-canonical or has another profile")
        }
        val identities = mutableSetOf<String>()
        change.previousMetricSamplesList.forEachIndexed { index, sample ->
            val provenance = sample.provenance
            val owner = RuntimeEvidenceOwner.newBuilder()
                .setProfileId(profileID)
                .setTunnelSession(provenance.tunnelSession)
                .setTunnelArtifact(provenance.tunnelArtifact)
                .build()
            if (!sample.hasProvenance()) {
                throw data(
                    "$field.previous_metric_samples[$index]",
                    "runtime change rollback metric sample is non-canonical",
                )
            }
            validateRuntimeMetricSample(
                sample,
                owner,
                "$field.previous_metric_samples[$index]",
            )
            if (!identities.add(runtimeMetricSampleIdentity(sample))) {
                throw data(
                    "$field.previous_metric_samples[$index]",
                    "runtime change rollback metric sample identity is duplicated",
                )
            }
        }
    }

    private fun runtimePolicyRollbackIsCanonical(
        policy: RuntimePolicy,
        profileID: String,
    ): Boolean =
        policy.profileId == profileID &&
            policy.hasEnabled() &&
            policy.candidatePathsCount > 0 &&
            policy.candidatePathsList.all { runtimePathIsCanonical(true, it) } &&
            policy.strategy != app.netpilot.contract.v1.RuntimeStrategy.RUNTIME_STRATEGY_UNSPECIFIED &&
            policy.strategy != app.netpilot.contract.v1.RuntimeStrategy.UNRECOGNIZED &&
            policy.logLevel != app.netpilot.contract.v1.RuntimeLogLevel.UNRECOGNIZED &&
            policy.cacheTtlSeconds >= 0 &&
            policy.suspectThreshold >= 0 &&
            policy.probeTimeoutMs >= 0 &&
            policy.bandwidthBytes >= 0 &&
            (
                policy.probeExpected.isEmpty() ||
                    runtimeOptionalTextIsCanonical(policy.probeExpected)
                )

    private fun ruleOverlayRollbackIsCanonical(
        overlay: RuleOverlay,
        profileID: String,
    ): Boolean =
        RUNTIME_EVIDENCE_ID.matches(overlay.id) &&
            overlay.profileId == profileID &&
            runtimeRequiredTextIsCanonical(overlay.kind) &&
            runtimeRequiredTextIsCanonical(overlay.value) &&
            (
                overlay.name.isEmpty() ||
                    runtimeOptionalTextIsCanonical(overlay.name)
                ) &&
            overlay.strategy != app.netpilot.contract.v1.RuntimeStrategy.RUNTIME_STRATEGY_UNSPECIFIED &&
            overlay.strategy != app.netpilot.contract.v1.RuntimeStrategy.UNRECOGNIZED &&
            overlay.candidatePathsList.all { runtimePathIsCanonical(true, it) } &&
            (!overlay.hasFixedPath() || runtimePathIsCanonical(true, overlay.fixedPath)) &&
            overlay.cacheTtlSeconds >= 0 &&
            overlay.createdUnixSeconds >= 0 &&
            overlay.updatedUnixSeconds >= 0 &&
            (
                overlay.createdUnixSeconds == 0L ||
                    overlay.updatedUnixSeconds == 0L ||
                    overlay.updatedUnixSeconds >= overlay.createdUnixSeconds
                )

    private fun decisionCacheRollbackIsCanonical(
        cache: DecisionCache,
        profileID: String,
    ): Boolean =
        RUNTIME_EVIDENCE_ID.matches(cache.id) &&
            cache.profileId == profileID &&
            runtimeRequiredTextIsCanonical(cache.matchKind) &&
            runtimeRequiredTextIsCanonical(cache.matchValue) &&
            cache.hasSelectedPath() &&
            runtimePathIsCanonical(true, cache.selectedPath) &&
            cache.strategy != app.netpilot.contract.v1.RuntimeStrategy.RUNTIME_STRATEGY_UNSPECIFIED &&
            cache.strategy != app.netpilot.contract.v1.RuntimeStrategy.UNRECOGNIZED &&
            (
                cache.reason.isEmpty() ||
                    runtimeOptionalTextIsCanonical(cache.reason)
                ) &&
            (
                cache.source.isEmpty() ||
                    runtimeOptionalTextIsCanonical(cache.source)
                ) &&
            cache.confidence.isFinite() &&
            cache.confidence in 0.0..1.0 &&
            cache.successRate.isFinite() &&
            cache.successRate in 0.0..1.0 &&
            cache.latencyMs >= 0 &&
            cache.throughputBps >= 0 &&
            cache.sampleCount >= 0 &&
            cache.lastSampleUnixSeconds >= 0 &&
            cache.createdUnixSeconds >= 0 &&
            cache.updatedUnixSeconds >= 0 &&
            cache.expiresUnixSeconds >= 0

    private fun runtimeRequiredTextIsCanonical(value: String): Boolean =
        value.isNotBlank() && runtimeOptionalTextIsCanonical(value)

    private fun runtimeOptionalTextIsCanonical(value: String): Boolean =
        value == value.trim() && value.none(Char::isISOControl)

    private fun validRuntimeMetricProducer(
        producer: app.netpilot.contract.v1.RuntimeEvidenceProducerRef,
    ): Boolean =
        producer.kind !=
            RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST &&
            validRuntimeEvidenceProducer(producer)

    private fun runtimePathIsCanonical(
        present: Boolean,
        path: app.netpilot.contract.v1.PathRef,
    ): Boolean =
        present &&
            when (path.type) {
                app.netpilot.contract.v1.PathType.PATH_TYPE_DIRECT ->
                    path.name.isEmpty()
                app.netpilot.contract.v1.PathType.PATH_TYPE_PROXY_GROUP,
                app.netpilot.contract.v1.PathType.PATH_TYPE_NODE,
                -> path.name.isNotBlank() && path.name == path.name.trim()
                app.netpilot.contract.v1.PathType.PATH_TYPE_UNSPECIFIED,
                app.netpilot.contract.v1.PathType.UNRECOGNIZED,
                -> false
            }

    private fun runtimeMetricSamplesAreCanonical(
        samples: List<MetricSample>,
    ): Boolean = samples.zipWithNext().all { (left, right) ->
        runtimeMetricSampleOrderKey(left) <= runtimeMetricSampleOrderKey(right)
    }

    private fun runtimeMetricSampleOrderKey(sample: MetricSample): String {
        val producer = sample.provenance.producer
        val reverseRecorded = Long.MAX_VALUE - sample.recordedUnixSeconds
        return "%019d\u0000%s\u0000%s\u0000%020d\u0000%s".format(
            reverseRecorded,
            sample.id,
            producer.opaqueId,
            producer.generation,
            producer.kind.name,
        )
    }

    private fun runtimeMetricSampleIdentity(sample: MetricSample): String {
        val producer = sample.provenance.producer
        return listOf(
            sample.id,
            producer.opaqueId,
            producer.generation.toString(),
            producer.kind.name,
        ).joinToString("\u0000")
    }

    private fun runtimeChangesAreCanonical(
        changes: List<RuntimeChange>,
    ): Boolean = changes.zipWithNext().all { (left, right) ->
        runtimeChangeOrderKey(left) <= runtimeChangeOrderKey(right)
    }

    private fun runtimeChangeOrderKey(change: RuntimeChange): String {
        val reverseCreated = Long.MAX_VALUE - change.createdUnixSeconds
        return "%019d\u0000%s".format(reverseCreated, change.id)
    }

    private fun transportArgument(
        field: String,
        message: String,
    ): AndroidControlV1OperationException = AndroidControlV1OperationException(
        code = ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
        message = message,
        violations = listOf(
            FieldViolation.newBuilder()
                .setField(field)
                .setDescription(message)
                .build(),
        ),
    )

    private fun validateProfileList(
        request: app.netpilot.contract.v1.ListProfilesRequest,
        response: app.netpilot.contract.v1.ListProfilesResponse,
    ) {
        if (
            response.profilesCount > MAX_PROFILE_COUNT ||
            (request.pageSize > 0 && response.profilesCount > request.pageSize)
        ) {
            throw data("list_profiles.profiles", "Core profile page exceeds the requested bound")
        }
        if (
            response.nextPageToken.isNotEmpty() &&
            (
                response.nextPageToken.length > MAX_PROFILE_PAGE_TOKEN_LENGTH ||
                    response.nextPageToken != response.nextPageToken.trim() ||
                    response.nextPageToken.any(Char::isISOControl) ||
                    response.nextPageToken == request.pageToken ||
                    response.profilesCount == 0
                )
        ) {
            throw data("list_profiles.next_page_token", "Core profile continuation is non-canonical")
        }
        if (!response.hasStateVersion()) {
            throw data("list_profiles.state_version", "Core profile list omitted StateVersion")
        }
        val stateVersion = AndroidCoreStateVersion.fromProto(
            response.stateVersion,
            "list_profiles.state_version",
        )
        if (request.hasMinimumStateVersion()) {
            val minimum = AndroidCoreStateVersion.fromProto(
                request.minimumStateVersion,
                "list_profiles.minimum_state_version",
            )
            if (!stateVersion.covers(minimum)) {
                throw data(
                    "list_profiles.state_version",
                    "Core profile page does not cover its minimum StateVersion",
                )
            }
        }
        if (
            response.activeProfileId.length > MAX_PROFILE_ID_LENGTH ||
            response.activeProfileId != response.activeProfileId.trim() ||
            response.activeProfileId.any(Char::isISOControl)
        ) {
            throw data("list_profiles.active_profile_id", "Core active profile identity is invalid")
        }
        var activeCount = 0
        var containsActiveIdentity = false
        val profileIDs = mutableSetOf<String>()
        response.profilesList.forEachIndexed { index, summary ->
            validateProfileSummary(summary, "list_profiles.profiles[$index]")
            if (!profileIDs.add(summary.id)) {
                throw data("list_profiles.profiles[$index].id", "Core profile page repeats an identity")
            }
            if (summary.id == response.activeProfileId) {
                containsActiveIdentity = true
                if (!summary.active) {
                    throw data(
                        "list_profiles.active_profile_id",
                        "Core active profile page omitted its active marker",
                    )
                }
            }
            if (summary.active) {
                activeCount += 1
                if (summary.id != response.activeProfileId) {
                    throw data("list_profiles.active_profile_id", "Core active profile marker is inconsistent")
                }
            }
        }
        if ((response.activeProfileId.isEmpty() && activeCount != 0) ||
            (response.activeProfileId.isNotEmpty() &&
                activeCount != if (containsActiveIdentity) 1 else 0)
        ) {
            throw data("list_profiles.active_profile_id", "Core active profile count is inconsistent")
        }
    }

    private fun validateProfileMutation(
        request: RequestEnvelope,
        field: String,
        requestedProfileID: String?,
        profileID: String,
        receipt: MutationReceipt,
    ) {
        if (profileID.isBlank() || (requestedProfileID != null && profileID != requestedProfileID)) {
            throw data("$field.profile_id", "Core committed a different profile")
        }
        validateCommittedReceipt(request, field, receipt)
    }

    private fun validateCommittedReceipt(
        request: RequestEnvelope,
        field: String,
        receipt: MutationReceipt,
    ) {
        if (!receipt.hasRef() || !request.hasMutationRef() || receipt.ref != request.mutationRef) {
            throw data("$field.mutation.ref", "Core receipt does not match MutationRef")
        }
        if (receipt.state != MutationState.MUTATION_STATE_COMMITTED ||
            !receipt.hasStateVersion() || receipt.terminalUnixMs <= 0
        ) {
            throw data("$field.mutation", "Core mutation receipt is not a complete commit")
        }
        AndroidCoreStateVersion.fromProto(receipt.stateVersion, "$field.mutation.state_version")
    }

    private fun validateMutationQuery(
        request: app.netpilot.contract.v1.QueryMutationRequest,
        response: app.netpilot.contract.v1.QueryMutationResponse,
    ) {
        if (!request.hasRef() || !response.hasReceipt() || !response.receipt.hasRef() ||
            response.receipt.ref != request.ref
        ) {
            throw data("query_mutation.receipt.ref", "Core query receipt does not match MutationRef")
        }
        validateJournalReceipt(response.receipt, "query_mutation.receipt")
        val committed = response.receipt.state == MutationState.MUTATION_STATE_COMMITTED
        val committedProfileExpected = committed &&
            response.receipt.ref.operation !=
                Operation.OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY
        if (committedProfileExpected != response.hasCommittedProfileId() ||
            (response.hasCommittedProfileId() && response.committedProfileId.isBlank())
        ) {
            throw data(
                "query_mutation.committed_profile_id",
                "Core committed profile identity presence is inconsistent",
            )
        }
        if (response.receipt.state == MutationState.MUTATION_STATE_REJECTED_TERMINAL) {
            if (!response.hasTerminalError()) {
                throw data("query_mutation.terminal_error", "Core rejection omitted its terminal error")
            }
            coreFailure(response.terminalError)
        } else if (response.hasTerminalError()) {
            throw data("query_mutation.terminal_error", "non-rejected mutation returned a terminal error")
        }
        AndroidRuntimeTemporaryTargetValidation.query(response)
        AndroidRuntimePersistentRepairValidation.query(response)
        AndroidEnhancementGrantValidation.query(response)
        AndroidEnhancementTargetCacheValidation.query(response)
        AndroidRuntimeTargetTransferControlValidation.query(response)
        if (committed && response.receipt.ref.operation in RUNTIME_MUTATION_OPERATIONS) {
            stageCommittedRuntimeMutation(
                onCommitted = onCommittedRuntimeMutation,
                onFailure = onReconcileFailure,
                commit = AndroidCommittedCoreMutation(
                    ref = response.receipt.ref.committedCoreMutationRef(),
                    operation = response.receipt.ref.operation,
                    profileID = response.committedProfileId,
                    stateVersion = AndroidCoreStateVersion.fromProto(
                        response.receipt.stateVersion,
                        "query_mutation.receipt.state_version",
                    ),
                ),
            )
        }
    }

    private fun validateMutationList(response: app.netpilot.contract.v1.ListMutationsResponse) {
        if (response.mutationsCount > MAX_MUTATION_LIST_SIZE || response.dedupeFloorUnixMs <= 0 ||
            response.snapshotUnixMs <= 0 || !response.hasSnapshotVersion()
        ) {
            throw data("list_mutations", "Core mutation list metadata is invalid")
        }
        AndroidCoreStateVersion.fromProto(response.snapshotVersion, "list_mutations.snapshot_version")
        response.mutationsList.forEachIndexed { index, receipt ->
            validateJournalReceipt(receipt, "list_mutations.mutations[$index]")
            if (receipt.state == MutationState.MUTATION_STATE_NOT_FOUND) {
                throw data("list_mutations.mutations[$index].state", "journal list contains NOT_FOUND")
            }
            if (receipt.state == MutationState.MUTATION_STATE_COMMITTED &&
                receipt.ref.operation in RUNTIME_MUTATION_OPERATIONS
            ) {
                stageCommittedRuntimeMutation(
                    onCommitted = onCommittedRuntimeMutation,
                    onFailure = onReconcileFailure,
                    commit = AndroidCommittedCoreMutation(
                        ref = receipt.ref.committedCoreMutationRef(),
                        operation = receipt.ref.operation,
                        profileID = null,
                        stateVersion = AndroidCoreStateVersion.fromProto(
                            receipt.stateVersion,
                            "list_mutations.mutations[$index].state_version",
                        ),
                    ),
                )
            }
        }
    }

    private fun validateJournalReceipt(receipt: MutationReceipt, field: String) {
        if (!receipt.hasRef() || receipt.ref.logicalId.isBlank() ||
            receipt.ref.operation == Operation.OPERATION_UNSPECIFIED ||
            receipt.ref.operation == Operation.UNRECOGNIZED ||
            receipt.state == MutationState.MUTATION_STATE_UNSPECIFIED ||
            receipt.state == MutationState.UNRECOGNIZED
        ) {
            throw data(field, "Core mutation receipt has incomplete identity or state")
        }
        val stateRequiresVersion = receipt.state != MutationState.MUTATION_STATE_NOT_FOUND
        if (stateRequiresVersion != receipt.hasStateVersion()) {
            throw data("$field.state_version", "Core mutation receipt StateVersion presence is invalid")
        }
        if (receipt.hasStateVersion()) {
            AndroidCoreStateVersion.fromProto(receipt.stateVersion, "$field.state_version")
        }
        val terminal = receipt.state in setOf(
            MutationState.MUTATION_STATE_COMMITTED,
            MutationState.MUTATION_STATE_REJECTED_TERMINAL,
            MutationState.MUTATION_STATE_OUTCOME_EVICTED,
            MutationState.MUTATION_STATE_EXPIRED,
        )
        if (terminal != (receipt.terminalUnixMs > 0)) {
            throw data("$field.terminal_unix_ms", "Core mutation terminal time is inconsistent")
        }
    }

    private fun validateMutation(
        request: RequestEnvelope,
        operation: Operation,
        field: String,
        requestedProfileID: String,
        mutation: RuntimeMutationResponse,
    ) {
        if (mutation.profileId != requestedProfileID || mutation.profileId.isBlank()) {
            throw data("$field.profile_id", "Core committed a different runtime profile")
        }
        if (!mutation.hasMutation()) {
            throw data("$field.mutation", "Core committed response omitted its durable receipt")
        }
        val receipt = mutation.mutation
        if (!request.hasMutationRef() || receipt.ref != request.mutationRef) {
            throw data("$field.mutation.ref", "Core receipt does not match the durable request reference")
        }
        if (receipt.state != MutationState.MUTATION_STATE_COMMITTED) {
            throw data("$field.mutation.state", "Core runtime mutation did not return COMMITTED")
        }
        if (!receipt.hasStateVersion()) {
            throw data("$field.mutation.state_version", "Core mutation receipt omitted StateVersion")
        }
        val stateVersion = AndroidCoreStateVersion.fromProto(
            receipt.stateVersion,
            "$field.mutation.state_version",
        )
        if (receipt.terminalUnixMs <= 0) {
            throw data("$field.mutation.terminal_unix_ms", "Core mutation terminal time must be positive")
        }
        // Core has committed. Dispatch the operation's Host effect before releasing the receipt.
        stageCommittedRuntimeMutation(
            onCommitted = onCommittedRuntimeMutation,
            onFailure = onReconcileFailure,
            commit = AndroidCommittedCoreMutation(
                ref = request.mutationRef.committedCoreMutationRef(),
                operation = operation,
                profileID = mutation.profileId,
                stateVersion = stateVersion,
                selectorSelection = request.execute.takeIf { it.hasSetSelectorGroupSelection() }?.setSelectorGroupSelection,
            ),
        )
    }

    private fun validateTunnelArtifact(
        request: app.netpilot.contract.v1.PrepareTunnelArtifactRequest,
        artifact: app.netpilot.contract.v1.PrepareTunnelArtifactResponse,
    ) {
        validateTunnelArtifactRequestCapability(request)
        if (
            !artifact.hasHostExecutionCapability() ||
            artifact.hostExecutionCapability != request.hostExecutionCapability
        ) {
            throw data(
                "prepare_tunnel_artifact.host_execution_capability",
                "Core did not exactly echo the Android Host execution capability",
            )
        }
        if (!request.hasMinimumStateVersion()) {
            throw data(
                "prepare_tunnel_artifact.minimum_state_version",
                "tunnel artifact request omitted minimum StateVersion",
            )
        }
        val minimum = AndroidCoreStateVersion.fromProto(
            request.minimumStateVersion,
            "prepare_tunnel_artifact.minimum_state_version",
        )
        if (artifact.profileId != request.profileId || artifact.profileId.isBlank()) {
            throw data("prepare_tunnel_artifact.profile_id", "Core prepared an artifact for another profile")
        }
        if (!PROFILE_CONTENT_SHA256.matches(artifact.profileContentSha256)) {
            throw data("prepare_tunnel_artifact.profile_content_sha256", "Core artifact omitted or malformed its original profile content hash")
        }
        if (!PROFILE_CONTENT_SHA256.matches(artifact.configurationRevision)) {
            throw data("prepare_tunnel_artifact.configuration_revision", "Core artifact omitted or malformed its original configuration revision")
        }
        if (
            request.target != TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO ||
            artifact.target != TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO
        ) {
            throw data("prepare_tunnel_artifact.target", "Core returned an unsupported artifact target")
        }
        if (!artifact.hasSourceStateVersion()) {
            throw data(
                "prepare_tunnel_artifact.source_state_version",
                "Core tunnel artifact omitted source StateVersion",
            )
        }
        val source = AndroidCoreStateVersion.fromProto(
            artifact.sourceStateVersion,
            "prepare_tunnel_artifact.source_state_version",
        )
        if (!source.covers(minimum)) {
            throw data(
                "prepare_tunnel_artifact.source_state_version",
                "Core artifact source does not cover its minimum StateVersion",
            )
        }
        if (artifact.configYaml.isBlank()) {
            throw data("prepare_tunnel_artifact.config_yaml", "Core tunnel artifact config is empty")
        }
        val expectedHash = MessageDigest.getInstance("SHA-256")
            .digest(artifact.configYaml.toByteArray(Charsets.UTF_8))
            .toLowercaseHex()
        if (artifact.configHash != expectedHash) {
            throw data("prepare_tunnel_artifact.config_hash", "Core tunnel artifact hash is invalid")
        }
        if (artifact.validUntilUnixSeconds < 0) {
            throw data(
                "prepare_tunnel_artifact.valid_until_unix_seconds",
                "Core tunnel artifact decision-cache deadline is invalid",
            )
        }
        if (
            artifact.warningsCount > MAX_ARTIFACT_WARNINGS ||
            artifact.runtimeRulesAppliedCount > MAX_ARTIFACT_RUNTIME_RULES ||
            artifact.warningsList.any { it.isBlank() || it.length > MAX_ARTIFACT_METADATA_TEXT }
        ) {
            throw data(
                "prepare_tunnel_artifact.warnings",
                "Core tunnel artifact metadata exceeds its bounds",
            )
        }
        artifact.runtimeRulesAppliedList.forEachIndexed { index, rule ->
            if (
                rule.source.isBlank() ||
                rule.source != rule.source.trim() ||
                rule.matchKind.isBlank() ||
                rule.matchKind != rule.matchKind.trim() ||
                rule.source.length > MAX_ARTIFACT_METADATA_TEXT ||
                rule.sourceId.length > MAX_ARTIFACT_METADATA_TEXT ||
                rule.matchKind.length > MAX_ARTIFACT_METADATA_TEXT ||
                rule.matchValue.length > MAX_ARTIFACT_METADATA_TEXT ||
                rule.reason.length > MAX_ARTIFACT_METADATA_TEXT ||
                !rule.hasPath() ||
                when (rule.path.type) {
                    app.netpilot.contract.v1.PathType.PATH_TYPE_DIRECT -> rule.path.name.isNotEmpty()
                    app.netpilot.contract.v1.PathType.PATH_TYPE_PROXY_GROUP,
                    app.netpilot.contract.v1.PathType.PATH_TYPE_NODE,
                    -> rule.path.name.isBlank() || rule.path.name != rule.path.name.trim()
                    app.netpilot.contract.v1.PathType.PATH_TYPE_UNSPECIFIED,
                    app.netpilot.contract.v1.PathType.UNRECOGNIZED,
                    -> true
                }
            ) {
                throw data(
                    "prepare_tunnel_artifact.runtime_rules_applied[$index]",
                    "Core applied runtime rule metadata is invalid",
                )
            }
        }
    }

    private fun validateTunnelArtifactRequestCapability(
        request: app.netpilot.contract.v1.PrepareTunnelArtifactRequest,
    ) {
        validateArtifactRequestCapability(
            present = request.hasHostExecutionCapability(),
            capability = request.hostExecutionCapability,
            field = "prepare_tunnel_artifact.host_execution_capability",
        )
    }

    private fun validateProfileArtifactPreview(
        request: app.netpilot.contract.v1.PreviewProfileArtifactRequest,
        artifact: app.netpilot.contract.v1.PreviewProfileArtifactResponse,
    ) {
        validateProfileArtifactPreviewRequestCapability(request)
        if (
            !request.hasContentDescriptor() ||
            !artifact.hasContentDescriptor() ||
            artifact.contentDescriptor != request.contentDescriptor
        ) {
            throw data(
                "preview_profile_artifact.content_descriptor",
                "Core did not exactly echo the staged draft descriptor",
            )
        }
        if (
            request.hasBaseProfileId() !=
            request.hasExpectedBaseProfileContentSha256() ||
            artifact.hasBaseProfileId() != request.hasBaseProfileId() ||
            (
                request.hasBaseProfileId() &&
                    artifact.baseProfileId != request.baseProfileId
                )
        ) {
            throw data(
                "preview_profile_artifact.base_profile_id",
                "Core changed the bound draft identity",
            )
        }
        if (
            !artifact.hasHostExecutionCapability() ||
            artifact.hostExecutionCapability != request.hostExecutionCapability
        ) {
            throw data(
                "preview_profile_artifact.host_execution_capability",
                "Core did not exactly echo the Android Host execution capability",
            )
        }
        if (!artifact.hasExecutionSummary() || !artifact.executionSummary.hasMihomo()) {
            throw data(
                "preview_profile_artifact.execution_summary",
                "Core profile artifact preview omitted Mihomo execution evidence",
            )
        }
        if (!request.hasMinimumStateVersion()) {
            throw data(
                "preview_profile_artifact.minimum_state_version",
                "profile artifact preview omitted minimum StateVersion",
            )
        }
        val minimum = AndroidCoreStateVersion.fromProto(
            request.minimumStateVersion,
            "preview_profile_artifact.minimum_state_version",
        )
        if (
            request.target != TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO ||
            artifact.target != TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO
        ) {
            throw data(
                "preview_profile_artifact.target",
                "Core returned an unsupported profile artifact preview target",
            )
        }
        if (!artifact.hasSourceStateVersion()) {
            throw data(
                "preview_profile_artifact.source_state_version",
                "Core profile artifact preview omitted source StateVersion",
            )
        }
        val source = AndroidCoreStateVersion.fromProto(
            artifact.sourceStateVersion,
            "preview_profile_artifact.source_state_version",
        )
        if (!source.covers(minimum)) {
            throw data(
                "preview_profile_artifact.source_state_version",
                "Core preview source does not cover its minimum StateVersion",
            )
        }
        if (artifact.configYaml.isBlank()) {
            throw data(
                "preview_profile_artifact.config_yaml",
                "Core profile artifact preview config is empty",
            )
        }
        val expectedHash = MessageDigest.getInstance("SHA-256")
            .digest(artifact.configYaml.toByteArray(Charsets.UTF_8))
            .toLowercaseHex()
        if (artifact.configHash != expectedHash) {
            throw data(
                "preview_profile_artifact.config_hash",
                "Core profile artifact preview hash is invalid",
            )
        }
        if (artifact.validUntilUnixSeconds < 0) {
            throw data(
                "preview_profile_artifact.valid_until_unix_seconds",
                "Core profile artifact preview cache deadline is invalid",
            )
        }
        if (
            artifact.warningsCount > MAX_ARTIFACT_WARNINGS ||
            artifact.runtimeRulesAppliedCount > MAX_ARTIFACT_RUNTIME_RULES ||
            artifact.warningsList.any {
                it.isBlank() || it.length > MAX_ARTIFACT_METADATA_TEXT
            }
        ) {
            throw data(
                "preview_profile_artifact.warnings",
                "Core profile artifact preview metadata exceeds its bounds",
            )
        }
        artifact.runtimeRulesAppliedList.forEachIndexed { index, rule ->
            if (
                rule.source.isBlank() ||
                rule.source != rule.source.trim() ||
                rule.matchKind.isBlank() ||
                rule.matchKind != rule.matchKind.trim() ||
                rule.source.length > MAX_ARTIFACT_METADATA_TEXT ||
                rule.sourceId.length > MAX_ARTIFACT_METADATA_TEXT ||
                rule.matchKind.length > MAX_ARTIFACT_METADATA_TEXT ||
                rule.matchValue.length > MAX_ARTIFACT_METADATA_TEXT ||
                rule.reason.length > MAX_ARTIFACT_METADATA_TEXT ||
                !rule.hasPath() ||
                when (rule.path.type) {
                    app.netpilot.contract.v1.PathType.PATH_TYPE_DIRECT ->
                        rule.path.name.isNotEmpty()
                    app.netpilot.contract.v1.PathType.PATH_TYPE_PROXY_GROUP,
                    app.netpilot.contract.v1.PathType.PATH_TYPE_NODE,
                    -> rule.path.name.isBlank() || rule.path.name != rule.path.name.trim()
                    app.netpilot.contract.v1.PathType.PATH_TYPE_UNSPECIFIED,
                    app.netpilot.contract.v1.PathType.UNRECOGNIZED,
                    -> true
                }
            ) {
                throw data(
                    "preview_profile_artifact.runtime_rules_applied[$index]",
                    "Core profile artifact preview rule metadata is invalid",
                )
            }
        }
    }

    private fun validateProfileArtifactPreviewRequestCapability(
        request: app.netpilot.contract.v1.PreviewProfileArtifactRequest,
    ) {
        val hasLegacyFence = request.hasSmartRouting()
        val hasAuthoritativeFence = request.expectedPolicySha256.isNotEmpty()
        if (hasLegacyFence == hasAuthoritativeFence) {
            throw AndroidControlV1OperationException(
                code = ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
                origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
                message = "profile artifact preview requires exactly one policy fence",
                violations = listOf(
                    FieldViolation.newBuilder()
                        .setField("preview_profile_artifact.expected_policy_sha256")
                        .setDescription("set one legacy smart_routing or authoritative policy hash")
                        .build(),
                ),
            )
        }
        if (
            hasAuthoritativeFence &&
            !PROFILE_CONTENT_SHA256.matches(request.expectedPolicySha256)
        ) {
            throw AndroidControlV1OperationException(
                code = ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
                origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
                message = "profile artifact preview policy hash is invalid",
                violations = listOf(
                    FieldViolation.newBuilder()
                        .setField("preview_profile_artifact.expected_policy_sha256")
                        .setDescription("expected_policy_sha256 must be canonical")
                        .build(),
                ),
            )
        }
        validateArtifactRequestCapability(
            present = request.hasHostExecutionCapability(),
            capability = request.hostExecutionCapability,
            field = "preview_profile_artifact.host_execution_capability",
        )
    }

    private fun validateArtifactRequestCapability(
        present: Boolean,
        capability: app.netpilot.contract.v1.TunnelArtifactHostExecutionCapability,
        field: String,
    ) {
        if (
            present &&
            AndroidTunnelArtifactHostExecutionCapabilityProvider.isExact(capability)
        ) {
            return
        }
        throw AndroidControlV1OperationException(
            code = ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
            message = "tunnel artifact Host execution capability is missing or does not match Android",
            violations = listOf(
                FieldViolation.newBuilder()
                    .setField(field)
                    .setDescription("use the exact capability advertised by the Android Host")
                    .build(),
            ),
        )
    }

    private fun validateDecisionCacheExpiry(
        request: app.netpilot.contract.v1.ReconcileExpiredDecisionCachesRequest,
        response: app.netpilot.contract.v1.ReconcileExpiredDecisionCachesResponse,
    ) {
        if (request.profileId.isBlank() || response.profileId != request.profileId) {
            throw data(
                "reconcile_expired_decision_caches.profile_id",
                "Core returned decision-cache expiry evidence for another profile",
            )
        }
        if (!response.hasStateVersion()) {
            throw data(
                "reconcile_expired_decision_caches.state_version",
                "Core decision-cache expiry evidence omitted StateVersion",
            )
        }
        AndroidCoreStateVersion.fromProto(
            response.stateVersion,
            "reconcile_expired_decision_caches.state_version",
        )
        val committed = response.takeIf { it.hasCommittedUnixSeconds() }
            ?.committedUnixSeconds
        val next = response.takeIf { it.hasNextDecisionExpiryUnixSeconds() }
            ?.nextDecisionExpiryUnixSeconds
        if (
            response.changed != (response.expiredDecisionCount > 0) ||
            response.changed != (committed != null && committed > 0) ||
            (committed != null && committed <= 0) ||
            (next != null && next <= 0) ||
            (committed != null && next != null && next <= committed)
        ) {
            throw data(
                "reconcile_expired_decision_caches",
                "Core decision-cache expiry evidence is inconsistent",
            )
        }
    }

    private fun coreFailure(error: StructuredError): AndroidControlV1OperationException {
        if (
            error.code == ErrorCode.ERROR_CODE_UNSPECIFIED ||
            error.code == ErrorCode.UNRECOGNIZED
        ) {
            throw data("error.code", "Core error code is missing or unknown")
        }
        if (error.origin != ErrorOrigin.ERROR_ORIGIN_CORE) {
            throw data("error.origin", "Core response used a non-Core error origin")
        }
        if (error.message.isBlank() || error.message.length > MAX_ERROR_MESSAGE_LENGTH) {
            throw data("error.message", "Core error message is missing or too long")
        }
        error.fieldViolationsList.forEachIndexed { index, violation ->
            if (violation.field.isBlank() || violation.description.isBlank()) {
                throw data("error.field_violations[$index]", "Core field violation is incomplete")
            }
        }
        return AndroidControlV1OperationException(
            code = error.code,
            origin = error.origin,
            message = error.message,
            retryable = error.retryable,
            violations = error.fieldViolationsList,
        )
    }

    private fun data(field: String, message: String): AndroidControlV1ProviderDataException =
        AndroidControlV1ProviderDataException(field, message)

    private companion object {
        const val MAX_ERROR_MESSAGE_LENGTH = 512
        const val MAX_ARTIFACT_WARNINGS = 1024
        const val MAX_ARTIFACT_RUNTIME_RULES = 2048
        const val MAX_ARTIFACT_METADATA_TEXT = 2048
        const val MAX_PROFILE_COUNT = 256
        const val MAX_PROFILE_ITEMS = 4096
        const val MAX_READABLE_PROFILE_BYTES = 1024L * 1024L
        const val MAX_STORED_PROFILE_BYTES = MAX_READABLE_PROFILE_BYTES
        const val MAX_PROFILE_CONTENT_BYTES = MAX_READABLE_PROFILE_BYTES
        const val MAX_PROFILE_CONTENT_TOKEN_LENGTH = 256
        const val MAX_PROFILE_PAGE_TOKEN_LENGTH = 256
        const val MAX_RUNTIME_OBSERVATION_PAGE_SIZE = 32
        const val MAX_RUNTIME_METRIC_SAMPLE_PAGE_SIZE = 32
        const val MAX_RUNTIME_CHANGE_PAGE_SIZE = 32
        const val MAX_PROFILE_ID_LENGTH = 256
        const val MAX_BUILT_IN_POLICY_RESPONSE_BYTES = 64 * 1024
        const val MAX_BUILT_IN_POLICY_COUNT = 32
        const val MAX_ROUTING_POLICY_ISSUES = 16
        const val MAX_ROUTING_POLICY_KEY_BYTES = 128
        const val MAX_PROFILE_CONTENT_LEASE_MS = 30L * 60L * 1_000L
        const val MAX_MUTATION_LIST_SIZE = 256
        val PROFILE_CONTENT_SHA256 = Regex("sha256:[0-9a-f]{64}")
        val HOST_STATE_LINEAGE = Regex("h1:[0-9a-f]{32}")
        val BUILT_IN_POLICY_ID = Regex("[a-z][a-z0-9-]{0,63}")
        val ROUTING_POLICY_KEY = Regex("[a-z0-9_.-]{1,128}")
        val RUNTIME_EVIDENCE_ID = Regex("[A-Za-z0-9._:-]{1,128}")
        val RUNTIME_EVIDENCE_SESSION = Regex("[0-9a-f]{64}")
        val RUNTIME_EVIDENCE_SHA256 = Regex("[0-9a-f]{64}")
        val RUNTIME_EVIDENCE_PRODUCER =
            Regex("(?:rm1|ap1|mp1|sp1):[0-9a-f]{32}")
        val RUNTIME_OBSERVATION_SNAPSHOT_ID =
            Regex("ros1_[A-Za-z0-9_-]{32}")
        val RUNTIME_OBSERVATION_PAGE_TOKEN =
            Regex("roc1_[A-Za-z0-9_-]{32}")
        val RUNTIME_METRIC_SAMPLE_SNAPSHOT_ID =
            Regex("rms1_[A-Za-z0-9_-]{32}")
        val RUNTIME_METRIC_SAMPLE_PAGE_TOKEN =
            Regex("rmc1_[A-Za-z0-9_-]{32}")
        val RUNTIME_CHANGE_SNAPSHOT_ID =
            Regex("rcs1_[A-Za-z0-9_-]{32}")
        val RUNTIME_CHANGE_PAGE_TOKEN =
            Regex("rcc1_[A-Za-z0-9_-]{32}")
        val RUNTIME_CHANGE_ID = Regex("[A-Za-z0-9._:-]{1,128}")
        val RUNTIME_MUTATION_OPERATIONS = setOf(
            Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED,
            Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION,
            Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,
            Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT,
            Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
            Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE,
            Operation.OPERATION_APPLY_PROFILE_UPDATE,
            Operation.OPERATION_UPDATE_APP_VPN_SCOPE,
            Operation.OPERATION_UPSERT_RUNTIME_POLICY,
            Operation.OPERATION_UPSERT_RULE_OVERLAY,
            Operation.OPERATION_DELETE_RULE_OVERLAY,
            Operation.OPERATION_CLEAR_DECISION_CACHE,
            Operation.OPERATION_RESTORE_DECISION_CACHE,
            Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
            Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE,
            Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE,
            Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE,
            Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR,
            Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR,
            Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED,
        )
        val PROFILE_CATALOG_MUTATIONS = setOf(
            Operation.OPERATION_SAVE_PROFILE,
            Operation.OPERATION_ACTIVATE_PROFILE,
            Operation.OPERATION_RENAME_PROFILE,
            Operation.OPERATION_DELETE_PROFILE,
        )
        val CORE_MUTATION_OPERATIONS = RUNTIME_MUTATION_OPERATIONS + PROFILE_CATALOG_MUTATIONS + setOf(
            Operation.OPERATION_UPDATE_PROFILE_SUBSCRIPTION,
            Operation.OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY,
        )
    }
}

internal fun stageCommittedRuntimeMutation(
    onCommitted: (AndroidCommittedCoreMutation) -> Unit,
    onFailure: (Throwable) -> Unit,
    commit: AndroidCommittedCoreMutation,
) {
    try {
        onCommitted(commit)
    } catch (error: AndroidControlV1OperationException) {
        runCatching { onFailure(error) }
        // The Core receipt is already COMMITTED. Preserve the precise Host-side durability,
        // deadline, lineage, or busy classification instead of rewriting it as an unknown commit.
        throw error
    } catch (error: Throwable) {
        runCatching { onFailure(error) }
        throw AndroidControlV1OperationException(
            code = ErrorCode.ERROR_CODE_PERSISTENCE_FAILED,
            origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message = "Core committed the runtime mutation but Android could not stage native apply",
            retryable = true,
        )
    }
}

/** Core operations intentionally reachable from the negotiated Flutter transport. */
internal fun ExecuteRequest.OperationCase.coreRuntimeOperation(): Operation? = when (this) {
    ExecuteRequest.OperationCase.SET_SELECTOR_GROUP_SELECTION -> Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION
    ExecuteRequest.OperationCase.SET_RUNTIME_TARGET_TRANSFER_PAUSED -> Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED
    ExecuteRequest.OperationCase.READ_ENHANCEMENT_GRANT_CHOICES -> Operation.OPERATION_READ_ENHANCEMENT_GRANT_CHOICES
    ExecuteRequest.OperationCase.PREVIEW_ENHANCEMENT_GRANT -> Operation.OPERATION_PREVIEW_ENHANCEMENT_GRANT
    ExecuteRequest.OperationCase.CONFIRM_ENHANCEMENT_GRANT -> Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT
    ExecuteRequest.OperationCase.REVOKE_ENHANCEMENT_GRANT -> Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT
    ExecuteRequest.OperationCase.READ_ENHANCEMENT_GRANTS -> Operation.OPERATION_READ_ENHANCEMENT_GRANTS
    ExecuteRequest.OperationCase.READ_RUNTIME_ENHANCEMENT_TARGET_CACHE -> Operation.OPERATION_READ_RUNTIME_ENHANCEMENT_TARGET_CACHE
    ExecuteRequest.OperationCase.CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE -> Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE
    ExecuteRequest.OperationCase.RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE -> Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE
    ExecuteRequest.OperationCase.READ_RUNTIME_TARGET_EVIDENCE -> Operation.OPERATION_READ_RUNTIME_TARGET_EVIDENCE
    ExecuteRequest.OperationCase.READ_RUNTIME_DNS_EVIDENCE -> Operation.OPERATION_READ_RUNTIME_DNS_EVIDENCE
    ExecuteRequest.OperationCase.READ_RUNTIME_PERSISTENT_REPAIRS -> Operation.OPERATION_READ_RUNTIME_PERSISTENT_REPAIRS
    ExecuteRequest.OperationCase.READ_PROFILE_REPAIR_INPUTS -> Operation.OPERATION_READ_PROFILE_REPAIR_INPUTS
    ExecuteRequest.OperationCase.PREVIEW_RUNTIME_PERSISTENT_REPAIR -> Operation.OPERATION_PREVIEW_RUNTIME_PERSISTENT_REPAIR
    ExecuteRequest.OperationCase.APPLY_RUNTIME_PERSISTENT_REPAIR -> Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR
    ExecuteRequest.OperationCase.REVOKE_RUNTIME_PERSISTENT_REPAIR -> Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR
    ExecuteRequest.OperationCase.SET_RUNTIME_PERSISTENT_REPAIR_ENABLED -> Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED
    ExecuteRequest.OperationCase.READ_RUNTIME_TEMPORARY_TARGET_ROUTE -> Operation.OPERATION_READ_RUNTIME_TEMPORARY_TARGET_ROUTE
    ExecuteRequest.OperationCase.PREVIEW_RUNTIME_TEMPORARY_TARGET_ROUTE -> Operation.OPERATION_PREVIEW_RUNTIME_TEMPORARY_TARGET_ROUTE
    ExecuteRequest.OperationCase.APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE -> Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE
    ExecuteRequest.OperationCase.REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE -> Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE
    ExecuteRequest.OperationCase.CLEAR_RUNTIME_TARGET_EVIDENCE -> Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE
    ExecuteRequest.OperationCase.GET_PROFILE_LIFECYCLE -> Operation.OPERATION_GET_PROFILE_LIFECYCLE
    ExecuteRequest.OperationCase.GET_PROFILE_REVISION -> Operation.OPERATION_GET_PROFILE_REVISION
    ExecuteRequest.OperationCase.PREVIEW_PROFILE_UPDATE -> Operation.OPERATION_PREVIEW_PROFILE_UPDATE
    ExecuteRequest.OperationCase.APPLY_PROFILE_UPDATE -> Operation.OPERATION_APPLY_PROFILE_UPDATE
    ExecuteRequest.OperationCase.UPDATE_PROFILE_SUBSCRIPTION -> Operation.OPERATION_UPDATE_PROFILE_SUBSCRIPTION
    ExecuteRequest.OperationCase.DELETE_PROFILE_REPAIR_INPUT -> Operation.OPERATION_DELETE_PROFILE_REPAIR_INPUT
    ExecuteRequest.OperationCase.GET_APP_VPN_SCOPE -> Operation.OPERATION_GET_APP_VPN_SCOPE
    ExecuteRequest.OperationCase.UPDATE_APP_VPN_SCOPE -> Operation.OPERATION_UPDATE_APP_VPN_SCOPE
    ExecuteRequest.OperationCase.IMPORT_PROFILE -> Operation.OPERATION_IMPORT_PROFILE
    ExecuteRequest.OperationCase.SAVE_PROFILE -> Operation.OPERATION_SAVE_PROFILE
    ExecuteRequest.OperationCase.LIST_PROFILES -> Operation.OPERATION_LIST_PROFILES
    ExecuteRequest.OperationCase.GET_PROFILE_CONTENT -> Operation.OPERATION_GET_PROFILE_CONTENT
    ExecuteRequest.OperationCase.GET_PROFILE_DETAIL -> Operation.OPERATION_GET_PROFILE_DETAIL
    ExecuteRequest.OperationCase.LIST_BUILT_IN_POLICIES ->
        Operation.OPERATION_LIST_BUILT_IN_POLICIES
    ExecuteRequest.OperationCase.PUT_PROFILE_CONTENT -> Operation.OPERATION_PUT_PROFILE_CONTENT
    ExecuteRequest.OperationCase.ACTIVATE_PROFILE -> Operation.OPERATION_ACTIVATE_PROFILE
    ExecuteRequest.OperationCase.RENAME_PROFILE -> Operation.OPERATION_RENAME_PROFILE
    ExecuteRequest.OperationCase.DELETE_PROFILE -> Operation.OPERATION_DELETE_PROFILE
    ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT -> Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT
    ExecuteRequest.OperationCase.PREVIEW_PROFILE_ARTIFACT ->
        Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT
    ExecuteRequest.OperationCase.GET_RUNTIME_CONFIG -> Operation.OPERATION_GET_RUNTIME_CONFIG
    ExecuteRequest.OperationCase.LIST_RUNTIME_OBSERVATIONS ->
        Operation.OPERATION_LIST_RUNTIME_OBSERVATIONS
    ExecuteRequest.OperationCase.LIST_RUNTIME_METRIC_SAMPLES ->
        Operation.OPERATION_LIST_RUNTIME_METRIC_SAMPLES
    ExecuteRequest.OperationCase.LIST_RUNTIME_CHANGES ->
        Operation.OPERATION_LIST_RUNTIME_CHANGES
    ExecuteRequest.OperationCase.UPSERT_RUNTIME_POLICY -> Operation.OPERATION_UPSERT_RUNTIME_POLICY
    ExecuteRequest.OperationCase.UPSERT_RULE_OVERLAY -> Operation.OPERATION_UPSERT_RULE_OVERLAY
    ExecuteRequest.OperationCase.DELETE_RULE_OVERLAY -> Operation.OPERATION_DELETE_RULE_OVERLAY
    ExecuteRequest.OperationCase.CLEAR_DECISION_CACHE -> Operation.OPERATION_CLEAR_DECISION_CACHE
    ExecuteRequest.OperationCase.RESTORE_DECISION_CACHE -> Operation.OPERATION_RESTORE_DECISION_CACHE
    ExecuteRequest.OperationCase.CLEAR_RUNTIME_DIAGNOSTICS -> Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS
    ExecuteRequest.OperationCase.QUERY_MUTATION -> Operation.OPERATION_QUERY_MUTATION
    ExecuteRequest.OperationCase.LIST_MUTATIONS -> Operation.OPERATION_LIST_MUTATIONS
    else -> null
}

/** Includes Host-internal Core maintenance that must never be forwarded from Flutter. */
internal fun ExecuteRequest.OperationCase.internalCoreRuntimeOperation(): Operation? =
    coreRuntimeOperation() ?: when (this) {
        ExecuteRequest.OperationCase.RECONCILE_EXPIRED_DECISION_CACHES ->
            Operation.OPERATION_RECONCILE_EXPIRED_DECISION_CACHES
        ExecuteRequest.OperationCase.ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY ->
            Operation.OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY
        else -> null
    }

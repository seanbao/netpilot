package app.netpilot.android

import android.content.Context
import android.os.SystemClock
import app.netpilot.contract.v1.BuiltInPolicyRef
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.HostCommandPhase
import app.netpilot.contract.v1.HostCommandReceipt
import app.netpilot.contract.v1.LoadUiPreferencesRequest
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.MutationState
import app.netpilot.contract.v1.NegotiateRequest
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.PathRef
import app.netpilot.contract.v1.Platform
import app.netpilot.contract.v1.PrepareTunnelArtifactRequest
import app.netpilot.contract.v1.PrepareTunnelArtifactResponse
import app.netpilot.contract.v1.QueryHostCommandRequest
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.ResponseEnvelope
import app.netpilot.contract.v1.RoutingPolicyBundle
import app.netpilot.contract.v1.RuntimeConfigRequest
import app.netpilot.contract.v1.RuntimeMutationResponse
import app.netpilot.contract.v1.RuntimePolicyCommand
import app.netpilot.contract.v1.SchemaMetadata
import app.netpilot.contract.v1.SelectBuiltInPolicyCommand
import app.netpilot.contract.v1.StartTunnelRequest
import app.netpilot.contract.v1.StopTunnelRequest
import app.netpilot.contract.v1.StructuredError
import app.netpilot.contract.v1.TunnelArtifactClashAPI
import app.netpilot.contract.v1.TunnelArtifactTarget
import app.netpilot.contract.v1.TunnelLifecycleState
import app.netpilot.contract.v1.TunnelSessionExpectation
import app.netpilot.contract.v1.TunnelStatusRequest
import app.netpilot.contract.v1.TunnelStatusResponse
import app.netpilot.contract.v1.TunnelStopReason
import app.netpilot.contract.v1.TargetOperationIntentRequest
import app.netpilot.contract.v1.TargetOperationIntentSnapshot
import app.netpilot.contract.v1.UpsertRuntimePolicyRequest
import app.netpilot.contract.v1.UpsertCustomRoutingPolicyCommand
import app.netpilot.contract.v1.UiPreferences
import io.nekohasekai.netpilot.Netpilot
import java.io.File
import java.util.UUID
import java.util.concurrent.atomic.AtomicReference

/** Production control.v1 host used by connected tests that need real platform side effects. */
internal class ProductionControlV1ConnectedTestClient(context: Context) {
    private val applicationContext = context.applicationContext
    private val bindings: AndroidControlV1ProductionBindings
    private val platformStateRepository: AndroidPlatformStateRepository
    private val lastPlatformFailure = AtomicReference<Throwable?>()

    init {
        AndroidNetpilotCoreRuntime.ensureInitialized(applicationContext)
        val platformState = AndroidNetpilotPlatformStateProcessRuntime.acquire(applicationContext)
        platformStateRepository = platformState.repository
        val coreRuntimeCommitStager = AndroidCoreRuntimeCommitStager(
            repository = platformState.repository,
            outboxScheduler = platformState.outboxScheduler,
        )
        val adaptiveRoutingEffectRouter = AndroidAdaptiveRoutingEffectRouter(
            repository = platformState.repository,
            coreArtifactSnapshot = checkNotNull(platformState.coreExecutableArtifactSnapshot),
            artifactReload = coreRuntimeCommitStager,
            routePlanRefresh = AndroidProductionRoutePlanSnapshotRefreshPort,
        )
        val platformStateBundle = platformState.providerBoundary.controlV1PlatformStateBundle(
            runtimeTunnelStatus = AndroidVpnProcessController::runtimeSnapshot,
            nativeRuntimeConfirmed = AndroidVpnProcessController::hasRuntimeSession,
        )
        bindings = AndroidControlV1ProductionBindings(
            uiTelemetrySink = object : UiTelemetrySink {
                override fun submitHeartbeat(request: UiHeartbeatRequest): UiTelemetryReceipt =
                    UiTelemetryReceipt(request.sessionID, request.sequence, UiTelemetryDisposition.Accepted)

                override fun submitSessionEnd(request: UiSessionEndRequest): UiTelemetryReceipt =
                    UiTelemetryReceipt(request.sessionID, request.lastSequence, UiTelemetryDisposition.Ended)
            },
            notificationPermissionStatus = {
                error("notification permission is outside this connected contract")
            },
            coreRuntimeOperations = AndroidCoreControlV1RuntimeOperations(
                ensureCoreInitialized = {
                    AndroidNetpilotCoreRuntime.ensureInitialized(applicationContext)
                },
                executeCoreControlV1 = Netpilot::executeCoreControlV1,
                currentTargetEvidenceNetwork = {
                    AndroidRoutingNetworkContextAuthority.snapshot()?.toProto()
                },
                onCommittedRuntimeMutation = { commit ->
                    try {
                        adaptiveRoutingEffectRouter.route(commit)
                    } catch (failure: Throwable) {
                        lastPlatformFailure.set(failure)
                        throw failure
                    }
                },
            ),
            hostInfo = AndroidControlV1HostInfo(
                platformVersion = "Android connected test",
                coreVersion = "production-gomobile",
                diagnosticSchemaVersion = AndroidRuntimeDiagnosticsCollector.DIAGNOSTIC_SCHEMA_VERSION,
            ),
            platformState = platformStateBundle,
            targetOperationIntents = AndroidTargetOperationIntentStore(
                File(applicationContext.noBackupFilesDir, "netpilot-target-intent/intent.pb"),
            ),
            unexpectedFailureReporter = lastPlatformFailure::set,
        )
        negotiate()
    }

    fun startTunnel(
        profileID: String,
        smartRouting: Boolean,
    ): HostCommandReceipt {
        require(profileID.isNotBlank() && profileID.trim() == profileID)
        return startTunnelAtStatus(profileID, smartRouting, tunnelStatus())
    }

    /** One Start against the caller's reviewed stopped cursor; never adopt a later owner. */
    fun startStoppedTunnel(
        profileID: String,
        smartRouting: Boolean,
        expectedStoppedStatus: TunnelStatusResponse,
    ): HostCommandReceipt {
        require(profileID.isNotBlank() && profileID.trim() == profileID)
        requireStoppedStart(expectedStoppedStatus)
        return startTunnelAtStatus(profileID, smartRouting, expectedStoppedStatus)
    }

    /** One fixture Start with its original policy and ref captured before any dispatch. */
    fun startOwnedStoppedTunnel(
        profileID: String,
        smartRouting: Boolean,
        expectedStoppedStatus: TunnelStatusResponse,
        expectedRoutingPolicySHA256: String,
        beforeDispatch: (MutationRef) -> Unit,
    ): HostCommandReceipt {
        require(profileID.isNotBlank() && profileID.trim() == profileID)
        require(Regex("sha256:[0-9a-f]{64}").matches(expectedRoutingPolicySHA256))
        requireStoppedStart(expectedStoppedStatus)
        return startTunnelAtStatus(profileID, smartRouting, expectedStoppedStatus,
            expectedRoutingPolicySHA256, beforeDispatch)
    }

    private fun requireStoppedStart(expectedStoppedStatus: TunnelStatusResponse) {
        check(expectedStoppedStatus.hasLifecycle() &&
            expectedStoppedStatus.hasRuntime() &&
            expectedStoppedStatus.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED &&
            (expectedStoppedStatus.lifecycle.session.hasSession() ||
                expectedStoppedStatus.lifecycle.session.currentCase == TunnelSessionExpectation.CurrentCase.ABSENT && expectedStoppedStatus.lifecycle.session.absent) &&
            !expectedStoppedStatus.runtime.hostRuntimeActive &&
            !expectedStoppedStatus.runtime.ingressActive &&
            !expectedStoppedStatus.runtime.controlEndpointActive) {
            "owned Start requires the reviewed stopped runtime"
        }
    }

    private fun startTunnelAtStatus(
        profileID: String,
        smartRouting: Boolean,
        status: TunnelStatusResponse,
        expectedRoutingPolicySHA256: String? = null,
        beforeDispatch: ((MutationRef) -> Unit)? = null,
    ): HostCommandReceipt {
        check(status.lifecycle.hasHostStateVersion()) {
            "durable tunnel status omitted HostStateVersion"
        }
        val start = StartTunnelRequest.newBuilder()
                    .setProfileId(profileID)
                    .setSmartRouting(smartRouting)
                    .setExpectedTunnel(tunnelExpectation(status))
                    .setExpectedHostStateVersion(status.lifecycle.hostStateVersion)
        if (expectedRoutingPolicySHA256 != null) start.setExpectedRoutingPolicySha256(expectedRoutingPolicySHA256)
        val execute = ExecuteRequest.newBuilder().setStartTunnel(start)
            .build()
        val request = hostMutationEnvelope(execute, Operation.OPERATION_START_TUNNEL)
        beforeDispatch?.invoke(request.mutationRef)
        val response = exchange(request)
        check(
            response.hasExecute() &&
                response.execute.hasStartTunnel() &&
                response.execute.startTunnel.hasCommand() &&
                response.execute.startTunnel.command.hasRef() &&
                response.execute.startTunnel.command.ref == request.mutationRef,
        ) {
            "control.v1 returned ${response.responseCase}/${response.execute.resultCase} for start_tunnel"
        }
        return awaitHostCommandTerminal(response.execute.startTunnel.command)
    }

    fun stopTunnel(): HostCommandReceipt {
        var conflictRetries = 0
        while (true) {
            val status = tunnelStatus()
            check(status.lifecycle.hasHostStateVersion()) {
                "durable tunnel status omitted HostStateVersion"
            }
            check(status.lifecycle.session.hasSession()) {
                "durable tunnel status omitted its exact session cursor"
            }
            val execute = ExecuteRequest.newBuilder()
                .setStopTunnel(
                    StopTunnelRequest.newBuilder()
                        .setExpectedTunnel(status.lifecycle.session.session)
                        .setReason(TunnelStopReason.TUNNEL_STOP_REASON_USER)
                        .setExpectedHostStateVersion(status.lifecycle.hostStateVersion),
                )
                .build()
            val request = hostMutationEnvelope(execute, Operation.OPERATION_STOP_TUNNEL)
            val response = exchangeValidated(request)
            if (response.hasError()) {
                if (
                    response.error.retryableStopAdmissionRace() &&
                    conflictRetries < MAX_STOP_CONFLICT_RETRIES
                ) {
                    conflictRetries += 1
                    continue
                }
                throwResponseError(response)
            }
            check(
                response.hasExecute() &&
                    response.execute.hasStopTunnel() &&
                    response.execute.stopTunnel.hasCommand() &&
                    response.execute.stopTunnel.command.hasRef() &&
                    response.execute.stopTunnel.command.ref == request.mutationRef,
            ) {
                "control.v1 returned ${response.responseCase}/${response.execute.resultCase} for stop_tunnel"
            }
            return awaitHostCommandTerminal(response.execute.stopTunnel.command)
        }
    }

    /** A preservation cleanup may stop only the caller's exact already-audited owner.
     * A changed Host/session fails once; it cannot adopt a freshly-read foreign tunnel.
     */
    fun stopOwnedTunnel(expectedProfileID: String, expectedStatus: TunnelStatusResponse): HostCommandReceipt =
        stopOwnedTunnelAtStatus(expectedProfileID, expectedStatus, null)

    fun stopOwnedTunnel(expectedProfileID: String, expectedStatus: TunnelStatusResponse,
        beforeDispatch: (MutationRef) -> Unit): HostCommandReceipt =
        stopOwnedTunnelAtStatus(expectedProfileID, expectedStatus, beforeDispatch)

    private fun stopOwnedTunnelAtStatus(expectedProfileID: String, expectedStatus: TunnelStatusResponse,
        beforeDispatch: ((MutationRef) -> Unit)?): HostCommandReceipt {
        val execute = ownedTunnelStopRequest(expectedProfileID, expectedStatus)
        val request = hostMutationEnvelope(execute, Operation.OPERATION_STOP_TUNNEL)
        beforeDispatch?.invoke(request.mutationRef)
        val response = exchange(request)
        check(response.hasExecute() && response.execute.hasStopTunnel() &&
            response.execute.stopTunnel.hasCommand() && response.execute.stopTunnel.command.hasRef() &&
            response.execute.stopTunnel.command.ref == request.mutationRef) {
            "owned Stop returned no exact command receipt"
        }
        return awaitHostCommandTerminal(response.execute.stopTunnel.command)
    }

    fun upsertRuntimePolicy(
        profileID: String,
        policy: RuntimePolicyCommand,
    ): RuntimeMutationResponse = commitRoutingPolicy(
        profileID = profileID,
        request = UpsertRuntimePolicyRequest.newBuilder()
            .setProfileId(profileID)
            .setPolicy(policy)
            .build(),
    )

    fun selectBuiltInRoutingPolicy(
        profileID: String,
        ref: BuiltInPolicyRef,
        expectedProfileContentSHA256: String,
        expectedCurrentPolicySHA256: String,
        selectedProxyPath: PathRef? = null,
    ): RuntimeMutationResponse {
        val selection = SelectBuiltInPolicyCommand.newBuilder()
            .setRef(ref)
            .setExpectedProfileContentSha256(expectedProfileContentSHA256)
            .setExpectedCurrentPolicySha256(expectedCurrentPolicySHA256)
        selectedProxyPath?.let(selection::setSelectedProxyPath)
        return commitRoutingPolicy(
            profileID = profileID,
            request = UpsertRuntimePolicyRequest.newBuilder()
            .setProfileId(profileID)
            .setBuiltIn(selection)
            .build(),
        )
    }

    fun upsertCustomRoutingPolicy(
        profileID: String,
        custom: UpsertCustomRoutingPolicyCommand,
    ): RuntimeMutationResponse = commitRoutingPolicy(
        profileID = profileID,
        request = UpsertRuntimePolicyRequest.newBuilder()
            .setProfileId(profileID)
            .setCustom(custom)
            .build(),
    )

    /** Freeze the original Core intent before the existing Host dispatch; never infer it from a later read. */
    fun upsertOwnedCustomRoutingPolicy(
        profileID: String,
        custom: UpsertCustomRoutingPolicyCommand,
        beforeDispatch: (MutationRef) -> Unit,
    ): RuntimeMutationResponse = commitRoutingPolicy(
        profileID = profileID,
        request = UpsertRuntimePolicyRequest.newBuilder().setProfileId(profileID).setCustom(custom).build(),
        beforeDispatch = beforeDispatch,
    )

    fun routingPolicyBundle(
        profileID: String,
        minimumStateVersion: AndroidCoreStateVersion,
    ): RoutingPolicyBundle = routingPolicySnapshot(profileID, minimumStateVersion).policy

    private fun commitRoutingPolicy(
        profileID: String,
        request: UpsertRuntimePolicyRequest,
        beforeDispatch: ((MutationRef) -> Unit)? = null,
    ): RuntimeMutationResponse {
        require(profileID.isNotBlank() && profileID.trim() == profileID) {
            "profileID must be non-blank and trimmed"
        }
        require(request.profileId == profileID) {
            "routing-policy request profile does not match its mutation owner"
        }
        val execute = ExecuteRequest.newBuilder()
            .setUpsertRuntimePolicy(request)
            .build()
        val request = mutationEnvelope(execute, Operation.OPERATION_UPSERT_RUNTIME_POLICY)
        beforeDispatch?.invoke(request.mutationRef)
        val response = exchangeCoreMutation(request)
        check(response.hasExecute() && response.execute.hasUpsertRuntimePolicy()) {
            "control.v1 returned ${response.responseCase}/${response.execute.resultCase} for upsert_runtime_policy"
        }
        return response.execute.upsertRuntimePolicy.also { mutation ->
            check(mutation.profileId == profileID) {
                "Core committed runtime policy for ${mutation.profileId}, want $profileID"
            }
            check(mutation.hasMutation() && mutation.mutation.ref == request.mutationRef) {
                "Core runtime policy receipt does not match the durable request"
            }
            check(mutation.mutation.state == MutationState.MUTATION_STATE_COMMITTED) {
                "Core runtime policy state is ${mutation.mutation.state}, want COMMITTED"
            }
            canonicalCoreStateVersion(
                present = mutation.mutation.hasStateVersion(),
                version = mutation.mutation.stateVersion,
                field = "upsert_runtime_policy.mutation.state_version",
            )
            check(mutation.mutation.terminalUnixMs > 0) {
                "Core runtime policy receipt has invalid terminal metadata"
            }
        }
    }

    fun tunnelStatus(): TunnelStatusResponse {
        val request = envelope(requestID("status"))
            .setExecute(
                ExecuteRequest.newBuilder()
                    .setGetTunnelStatus(TunnelStatusRequest.getDefaultInstance()),
            )
            .build()
        val response = exchange(request)
        check(response.hasExecute() && response.execute.hasGetTunnelStatus()) {
            "control.v1 returned ${response.responseCase}/${response.execute.resultCase} for get_tunnel_status"
        }
        return response.execute.getTunnelStatus
    }

    fun appVpnScope(profileID: String): app.netpilot.contract.v1.GetAppVpnScopeResponse {
        val execute = ExecuteRequest.newBuilder().setGetAppVpnScope(
            app.netpilot.contract.v1.GetAppVpnScopeRequest.newBuilder().setProfileId(profileID),
        )
        val response = exchange(envelope(requestID("app-scope-read")).setExecute(execute).build())
        check(response.hasExecute() && response.execute.hasGetAppVpnScope())
        return response.execute.getAppVpnScope
    }

    fun updateAppVpnScope(
        profileID: String,
        scope: app.netpilot.contract.v1.AppVpnScope,
        expectedConfigurationRevision: String,
    ): RuntimeMutationResponse {
        val execute = ExecuteRequest.newBuilder().setUpdateAppVpnScope(
            app.netpilot.contract.v1.UpdateAppVpnScopeRequest.newBuilder().setProfileId(profileID)
                .setScope(scope).setExpectedConfigurationRevision(expectedConfigurationRevision),
        ).build()
        val request = mutationEnvelope(execute, Operation.OPERATION_UPDATE_APP_VPN_SCOPE)
        val response = exchangeCoreMutation(request)
        check(response.hasExecute() && response.execute.hasUpdateAppVpnScope())
        return response.execute.updateAppVpnScope.also {
            check(it.profileId == profileID && it.hasMutation() && it.mutation.ref == request.mutationRef &&
                it.mutation.state == MutationState.MUTATION_STATE_COMMITTED && it.mutation.hasStateVersion())
        }
    }

    fun uiPreferences(): UiPreferences {
        val request = envelope(requestID("ui-preferences"))
            .setExecute(
                ExecuteRequest.newBuilder().setLoadUiPreferences(
                    LoadUiPreferencesRequest.getDefaultInstance(),
                ),
            )
            .build()
        val response = exchange(request)
        check(
            response.hasExecute() &&
                response.execute.hasLoadUiPreferences() &&
                response.execute.loadUiPreferences.hasPreferences()
        ) {
            "control.v1 returned ${response.responseCase}/${response.execute.resultCase} " +
                "for load_ui_preferences"
        }
        return response.execute.loadUiPreferences.preferences
    }

    fun prepareTunnelArtifact(
        profileID: String,
        minimumStateVersion: AndroidCoreStateVersion,
        clashPort: Int = 0,
        controllerSecret: String = "",
    ): PrepareTunnelArtifactResponse {
        require(profileID.isNotBlank() && profileID.trim() == profileID)
        require(minimumStateVersion.lineage.startsWith("s1:") && minimumStateVersion.generation > 0)
        require(clashPort in 0..65535)
        val policySnapshot = routingPolicySnapshot(profileID, minimumStateVersion)
        val request = envelope(requestID("artifact"))
            .setExecute(
                ExecuteRequest.newBuilder().setPrepareTunnelArtifact(
                    PrepareTunnelArtifactRequest.newBuilder()
                        .setProfileId(profileID)
                        .setMinimumStateVersion(minimumStateVersion.toProto())
                        .setTarget(TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO)
                        .setExpectedPolicySha256(policySnapshot.policy.policySha256)
                        .setHostExecutionCapability(
                            AndroidTunnelArtifactHostExecutionCapabilityProvider.capability,
                        )
                        .setClashApi(
                            TunnelArtifactClashAPI.newBuilder()
                                .setEnabled(clashPort > 0)
                                .setExternalController(
                                    if (clashPort > 0) "127.0.0.1:$clashPort" else "",
                                )
                                .setSecret(controllerSecret),
                        ),
                ),
            )
            .build()
        val response = exchange(request)
        check(response.hasExecute() && response.execute.hasPrepareTunnelArtifact()) {
            "control.v1 returned ${response.responseCase}/${response.execute.resultCase} for prepare_tunnel_artifact"
        }
        return response.execute.prepareTunnelArtifact.also { artifact ->
            check(
                artifact.profileId == profileID &&
                    artifact.target == TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO &&
                    artifact.hasSourceStateVersion() &&
                    artifact.sourceStateVersion.lineage == minimumStateVersion.lineage &&
                    artifact.sourceStateVersion.generation >= minimumStateVersion.generation &&
                    artifact.sourceStateVersion.generation >=
                    policySnapshot.stateVersion.generation &&
                    artifact.configYaml.isNotBlank() &&
                    artifact.configHash.matches(Regex("[0-9a-f]{64}")) &&
                    artifact.hasHostExecutionCapability() &&
                    AndroidTunnelArtifactHostExecutionCapabilityProvider.isExact(
                        artifact.hostExecutionCapability,
                    ) &&
                    artifact.hasRoutingPolicyEvidence() &&
                    artifact.routingPolicyEvidence.policySha256 ==
                    policySnapshot.policy.policySha256 &&
                    artifact.routingPolicyEvidence.mode == policySnapshot.policy.mode &&
                    artifact.routingPolicyEvidence.hasDynamicRulesEnabled() &&
                    artifact.routingPolicyEvidence.dynamicRulesEnabled ==
                    policySnapshot.policy.dynamicRulesEnabled &&
                    artifact.routingPolicyEvidence.profileContentSha256 ==
                    policySnapshot.policy.resolvedProfileContentSha256 &&
                    artifact.routingPolicyEvidence.hasBuiltIn() ==
                    policySnapshot.policy.hasBuiltIn() &&
                    (!policySnapshot.policy.hasBuiltIn() ||
                        artifact.routingPolicyEvidence.builtIn == policySnapshot.policy.builtIn),
            ) { "Core returned invalid pure artifact evidence" }
        }
    }

    /** Freezes the OP110 StateVersion and canonical policy fence used by the next OP109 read. */
    private fun routingPolicySnapshot(
        profileID: String,
        minimumStateVersion: AndroidCoreStateVersion,
    ): ConnectedRoutingPolicySnapshot {
        val request = envelope(requestID("runtime-policy"))
            .setExecute(
                ExecuteRequest.newBuilder().setGetRuntimeConfig(
                    RuntimeConfigRequest.newBuilder().setProfileId(profileID),
                ),
            )
            .build()
        val response = exchange(request)
        check(response.hasExecute() && response.execute.hasGetRuntimeConfig()) {
            "control.v1 returned ${response.responseCase}/${response.execute.resultCase} " +
                "for get_runtime_config"
        }
        val runtime = response.execute.getRuntimeConfig
        val stateVersion = canonicalCoreStateVersion(
            present = runtime.hasStateVersion(),
            version = runtime.stateVersion,
            field = "get_runtime_config.state_version",
        )
        check(runtime.profileId == profileID && stateVersion.covers(minimumStateVersion)) {
            "Core OP110 snapshot does not cover the requested Profile StateVersion"
        }
        check(runtime.hasRoutingPolicy()) {
            "Core OP110 snapshot omitted the adopted routing-policy authority"
        }
        val policy = runtime.routingPolicy
        check(
            policy.profileId == profileID &&
                POLICY_SHA256.matches(policy.policySha256) &&
                POLICY_SHA256.matches(policy.resolvedProfileContentSha256) &&
                policy.hasRuntimePolicy() &&
                policy.runtimePolicy.profileId == profileID &&
                policy.hasDynamicRulesEnabled(),
        ) {
            "Core OP110 snapshot returned an invalid routing-policy authority"
        }
        return ConnectedRoutingPolicySnapshot(stateVersion, policy)
    }

    private fun negotiate() {
        val request = envelope(requestID("negotiate"))
            .setNegotiate(
                NegotiateRequest.newBuilder()
                    .addSupportedProtocolVersions(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
                    .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                    .setClientName("android-connected-runtime-apply")
                    .setClientVersion("1")
                    .setPlatform(Platform.PLATFORM_ANDROID)
                    .addRequestedOperations(Operation.OPERATION_UPSERT_RUNTIME_POLICY)
                    .addRequestedOperations(Operation.OPERATION_GET_APP_VPN_SCOPE)
                    .addRequestedOperations(Operation.OPERATION_UPDATE_APP_VPN_SCOPE)
                    .addRequestedOperations(Operation.OPERATION_GET_RUNTIME_CONFIG)
                    .addRequestedOperations(Operation.OPERATION_GET_TUNNEL_STATUS)
                    .addRequestedOperations(Operation.OPERATION_LOAD_UI_PREFERENCES)
                    .addRequestedOperations(Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT)
                    .addRequestedOperations(Operation.OPERATION_START_TUNNEL)
                    .addRequestedOperations(Operation.OPERATION_READ_RUNTIME_TEMPORARY_TARGET_ROUTE)
                    .addRequestedOperations(Operation.OPERATION_PREVIEW_RUNTIME_TEMPORARY_TARGET_ROUTE)
                    .addRequestedOperations(Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE)
                    .addRequestedOperations(Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE)
                    .addRequestedOperations(Operation.OPERATION_READ_RUNTIME_PERSISTENT_REPAIRS)
                    .addRequestedOperations(Operation.OPERATION_PREVIEW_RUNTIME_PERSISTENT_REPAIR)
                    .addRequestedOperations(Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR)
                    .addRequestedOperations(Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR)
                    .addRequestedOperations(Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED)
                    .addRequestedOperations(Operation.OPERATION_QUERY_MUTATION)
                    .addRequestedOperations(Operation.OPERATION_TARGET_OPERATION_INTENT)
                    .addRequestedOperations(Operation.OPERATION_STOP_TUNNEL),
            )
            .build()
        val response = exchange(request)
        check(response.hasNegotiate()) {
            "control.v1 negotiation returned ${response.responseCase}"
        }
        check(
            response.negotiate.selectedProtocolVersion == AndroidControlV1Dispatcher.PROTOCOL_VERSION &&
                response.negotiate.schemaFingerprint == SchemaMetadata.SCHEMA_FINGERPRINT,
        ) {
            "control.v1 negotiation selected an incompatible protocol or schema"
        }
        val artifactCapability = response.negotiate.operationsList.single {
            it.operation == Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT
        }
        check(
            artifactCapability.enabled &&
                artifactCapability.hasTunnelArtifactHostExecutionCapability() &&
                AndroidTunnelArtifactHostExecutionCapabilityProvider.isExact(
                    artifactCapability.tunnelArtifactHostExecutionCapability,
                ) &&
                response.negotiate.operationsList
                    .filter { it.operation != Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT }
                    .none { it.hasTunnelArtifactHostExecutionCapability() },
        ) {
            "control.v1 negotiation omitted or misplaced the Android tunnel artifact capability"
        }
    }

    /** One exact physical acceptance exchange, with production effects and no automatic resend. */
    fun temporaryTargetRouteExchange(request: RequestEnvelope): ResponseEnvelope {
        check(request.hasExecute() && (request.execute.operationCase in setOf(
            ExecuteRequest.OperationCase.READ_RUNTIME_TEMPORARY_TARGET_ROUTE,
            ExecuteRequest.OperationCase.PREVIEW_RUNTIME_TEMPORARY_TARGET_ROUTE,
            ExecuteRequest.OperationCase.APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE,
            ExecuteRequest.OperationCase.REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE,
        ) || request.execute.hasQueryMutation() && request.execute.queryMutation.ref.operation in setOf(
            Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE,
            Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE,
        )))
        return exchangeValidated(request)
    }

    /** Exact persistent-repair exchange through the production effect router; no resend. */
    fun persistentRepairExchange(request: RequestEnvelope): ResponseEnvelope {
        val persistentQuery = request.execute.hasQueryMutation() && request.execute.queryMutation.ref.operation in setOf(
            Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR,
            Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR,
            Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED,
        )
        check(request.hasExecute() && (persistentQuery || request.execute.operationCase in setOf(
            ExecuteRequest.OperationCase.READ_RUNTIME_PERSISTENT_REPAIRS,
            ExecuteRequest.OperationCase.PREVIEW_RUNTIME_PERSISTENT_REPAIR,
            ExecuteRequest.OperationCase.APPLY_RUNTIME_PERSISTENT_REPAIR,
            ExecuteRequest.OperationCase.REVOKE_RUNTIME_PERSISTENT_REPAIR,
            ExecuteRequest.OperationCase.SET_RUNTIME_PERSISTENT_REPAIR_ENABLED,
        )))
        return exchangeValidated(request)
    }

    /** Production global-slot API only; callers must retain and compare its exact CAS owner. */
    fun targetIntentExchange(request: RequestEnvelope): ResponseEnvelope {
        check(request.hasExecute() && request.execute.hasTargetOperationIntent())
        return exchangeValidated(request)
    }

    fun readTargetIntentSnapshot(): TargetOperationIntentSnapshot {
        val execute = ExecuteRequest.newBuilder().setTargetOperationIntent(
            TargetOperationIntentRequest.newBuilder().setRead(true)).build()
        val response = exchange(envelope(requestID("target-intent-read")).setExecute(execute).build())
        check(response.hasExecute() && response.execute.hasTargetOperationIntent() &&
            response.execute.targetOperationIntent.hasSnapshot()) { "pending operation read is unknown" }
        return response.execute.targetOperationIntent.snapshot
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
        val ref = MutationRef.newBuilder()
            .setLogicalId("m1:$created:$expires:$random")
            .setOperation(operation)
            .setPayloadFingerprint(canonical.fingerprint)
            .setCreatedUnixMs(created)
            .setExpiresUnixMs(expires)
            .build()
        return envelope(requestID("mutation"))
            .setMutationRef(ref)
            .setExecute(execute)
            .build()
    }

    private fun hostMutationEnvelope(
        execute: ExecuteRequest,
        operation: Operation,
    ): RequestEnvelope {
        check(
            (execute.operationCase == ExecuteRequest.OperationCase.START_TUNNEL &&
                operation == Operation.OPERATION_START_TUNNEL) ||
                (execute.operationCase == ExecuteRequest.OperationCase.STOP_TUNNEL &&
                    operation == Operation.OPERATION_STOP_TUNNEL),
        ) { "typed Host operation ${execute.operationCase} does not match $operation" }
        val created = System.currentTimeMillis()
        val expires = created + RECOVERY_HORIZON_MS
        val random = UUID.randomUUID().toString().replace("-", "").lowercase()
        val canonical = AndroidControlV1HostCommandCanonicalizer.canonicalize(execute)
        val ref = MutationRef.newBuilder()
            .setLogicalId("m1:$created:$expires:$random")
            .setOperation(operation)
            .setPayloadFingerprint(canonical.fingerprint)
            .setCreatedUnixMs(created)
            .setExpiresUnixMs(expires)
            .build()
        return envelope(requestID("host-mutation"))
            .setMutationRef(ref)
            .setExecute(execute)
            .build()
    }

    private fun tunnelExpectation(status: TunnelStatusResponse): TunnelSessionExpectation =
        when {
            status.lifecycle.session.hasCorrupt() -> TunnelSessionExpectation.newBuilder()
                .setCorrupt(status.lifecycle.session.corrupt)
                .build()
            status.lifecycle.session.hasSession() -> TunnelSessionExpectation.newBuilder()
                .setSession(status.lifecycle.session.session)
                .build()
            else -> TunnelSessionExpectation.newBuilder().setAbsent(true).build()
        }

    private fun exchange(request: RequestEnvelope): ResponseEnvelope {
        val response = exchangeValidated(request)
        if (response.hasError()) {
            throwResponseError(response)
        }
        return response
    }

    /** Mirrors the production client's one exact-ref replay for a retryable Core mutation. */
    private fun exchangeCoreMutation(request: RequestEnvelope): ResponseEnvelope {
        var attempt = request
        repeat(MAX_CORE_MUTATION_ATTEMPTS) { index ->
            val response = exchangeValidated(attempt)
            if (!response.hasError()) return response
            if (!response.error.retryable || index + 1 >= MAX_CORE_MUTATION_ATTEMPTS) {
                throwResponseError(response)
            }
            attempt = request.toBuilder()
                .setRequestId(requestID("mutation-replay"))
                .setDeadlineUnixMs(System.currentTimeMillis() + REQUEST_TIMEOUT_MS)
                .build()
        }
        error("bounded Core mutation replay exhausted without a response")
    }

    /** Mirrors the production Host coordinator: admission is not completion. */
    private fun awaitHostCommandTerminal(initial: HostCommandReceipt): HostCommandReceipt {
        check(initial.hasRef()) { "Host command receipt omitted its durable reference" }
        val deadline = SystemClock.elapsedRealtime() + HOST_COMMAND_TIMEOUT_MS
        var observed = initial
        var retryableQueryDeadlines = 0
        while (true) {
            check(observed.hasRef() && observed.ref == initial.ref) {
                "Host command query returned a different durable reference"
            }
            if (observed.phase == HostCommandPhase.HOST_COMMAND_PHASE_SETTLED) {
                check(
                    observed.state == MutationState.MUTATION_STATE_COMMITTED &&
                        !observed.hasTerminalError() &&
                        observed.terminalUnixMs > 0,
                ) {
                    "Host command settled without a committed result: $observed"
                }
                return observed
            }
            val remaining = deadline - SystemClock.elapsedRealtime()
            if (remaining <= 0) {
                throw AssertionError(
                    "Host command did not settle within the bounded deadline after " +
                        "$retryableQueryDeadlines retryable query deadlines: $observed",
                )
            }
            SystemClock.sleep(minOf(HOST_COMMAND_POLL_INTERVAL_MS, remaining))
            val queryBudget = minOf(
                REQUEST_TIMEOUT_MS,
                deadline - SystemClock.elapsedRealtime(),
            )
            if (queryBudget <= 0) continue
            val queried = queryHostCommand(initial.ref, queryBudget)
            if (queried == null) {
                retryableQueryDeadlines += 1
                continue
            }
            observed = queried
        }
    }

    /**
     * Queries one exact durable reference with a fresh request deadline. A transport deadline is
     * read-side uncertainty, not Host-command terminal evidence, so the caller may retry it inside
     * its independent end-to-end budget. Every other structured error remains immediately fatal.
     */
    private fun queryHostCommand(
        ref: MutationRef,
        requestBudgetMs: Long,
    ): HostCommandReceipt? {
        require(requestBudgetMs > 0)
        val request = envelope(requestID("host-command-query"))
            .setDeadlineUnixMs(System.currentTimeMillis() + requestBudgetMs)
            .setExecute(
                ExecuteRequest.newBuilder()
                    .setQueryHostCommand(QueryHostCommandRequest.newBuilder().setRef(ref)),
            )
            .build()
        val response = exchangeValidated(request)
        if (response.hasError()) {
            if (response.error.retryableHostCommandQueryDeadline()) {
                lastPlatformFailure.set(null)
                return null
            }
            throwResponseError(response)
        }
        check(
            response.hasExecute() &&
                response.execute.hasQueryHostCommand() &&
                response.execute.queryHostCommand.hasCommand(),
        ) {
            "control.v1 returned ${response.responseCase}/${response.execute.resultCase} for query_host_command"
        }
        return response.execute.queryHostCommand.command
    }

    private fun exchangeValidated(request: RequestEnvelope): ResponseEnvelope {
        lastPlatformFailure.set(null)
        val response = ResponseEnvelope.parseFrom(bindings.dispatcher.exchange(request.toByteArray()))
        check(
            response.hasProtocolVersion() &&
                response.protocolVersion == AndroidControlV1Dispatcher.PROTOCOL_VERSION &&
                response.hasSchemaFingerprint() &&
                response.schemaFingerprint == SchemaMetadata.SCHEMA_FINGERPRINT &&
                response.hasRequestId() &&
                response.requestId == request.requestId &&
                response.hasCompletedUnixMs() &&
                response.completedUnixMs > 0,
        ) {
            "control.v1 response correlation or schema metadata is invalid: " +
                "protocol(has=${response.hasProtocolVersion()}, " +
                "actual=${response.protocolVersion}, " +
                "expected=${AndroidControlV1Dispatcher.PROTOCOL_VERSION}), " +
                "schema(has=${response.hasSchemaFingerprint()}, " +
                "actual=${response.schemaFingerprint}, " +
                "expected=${SchemaMetadata.SCHEMA_FINGERPRINT}), " +
                "request(has=${response.hasRequestId()}, " +
                "matches=${response.requestId == request.requestId}), " +
                "completed(has=${response.hasCompletedUnixMs()}, " +
                "value=${response.completedUnixMs})"
        }
        return response
    }

    private fun throwResponseError(response: ResponseEnvelope): Nothing {
        check(response.hasError()) { "control.v1 response omitted structured error evidence" }
        val error = response.error
        val violations = error.fieldViolationsList.joinToString { violation ->
            "${violation.field}: ${violation.description}"
        }
        val assertion = AssertionError(
            "control.v1 ${error.code}/${error.origin}: ${error.message}" +
                violations.takeIf(String::isNotBlank)?.let { "; $it" }.orEmpty(),
        )
        lastPlatformFailure.getAndSet(null)?.let(assertion::addSuppressed)
        if (error.code == ErrorCode.ERROR_CODE_PERSISTENCE_FAILED) {
            runCatching { platformStateRepository.snapshotAuthority() }
                .exceptionOrNull()
                ?.let(assertion::addSuppressed)
        }
        throw assertion
    }

    private fun StructuredError.retryableStopAdmissionRace(): Boolean =
        code == ErrorCode.ERROR_CODE_CONFLICT ||
            (
                code == ErrorCode.ERROR_CODE_FAILED_PRECONDITION &&
                    fieldViolationsList.any { violation ->
                        violation.field == "execute.stop_tunnel.expected_host_state_version"
                    }
                )

    private fun StructuredError.retryableHostCommandQueryDeadline(): Boolean =
        retryable &&
            code == ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED &&
            origin == ErrorOrigin.ERROR_ORIGIN_TRANSPORT

    private fun envelope(requestID: String): RequestEnvelope.Builder = RequestEnvelope.newBuilder()
        .setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
        .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
        .setRequestId(requestID)
        .setDeadlineUnixMs(System.currentTimeMillis() + REQUEST_TIMEOUT_MS)

    private fun requestID(prefix: String): String =
        "$prefix:${UUID.randomUUID()}".take(MAX_REQUEST_ID_LENGTH)

    private companion object {
        const val REQUEST_TIMEOUT_MS = 5_000L
        const val RECOVERY_HORIZON_MS = 24L * 60 * 60 * 1_000
        const val MAX_REQUEST_ID_LENGTH = 64
        const val MAX_STOP_CONFLICT_RETRIES = 8
        const val MAX_CORE_MUTATION_ATTEMPTS = 2
        // This is an end-to-end connected-test budget: admission, durable queueing, claim,
        // native execution, proof publication, Authority commit, and any CAS-loss retry all fit
        // inside it. A single native call already has its own 30-second production bound, so
        // reusing that phase budget here makes a loaded software emulator fail before the
        // production recovery chain can converge.
        const val HOST_COMMAND_TIMEOUT_MS = 120_000L
        const val HOST_COMMAND_POLL_INTERVAL_MS = 100L
        val POLICY_SHA256 = Regex("sha256:[0-9a-f]{64}")
    }
}

private data class ConnectedRoutingPolicySnapshot(
    val stateVersion: AndroidCoreStateVersion,
    val policy: RoutingPolicyBundle,
)

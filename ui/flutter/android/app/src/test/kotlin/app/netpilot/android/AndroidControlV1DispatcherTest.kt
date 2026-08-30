package app.netpilot.android

import app.netpilot.contract.v1.CancelDisposition
import app.netpilot.contract.v1.CancelRequest
import app.netpilot.contract.v1.ActivateProfileRequest
import app.netpilot.contract.v1.ActivateProfileResponse
import app.netpilot.contract.v1.DeleteProfileRequest
import app.netpilot.contract.v1.DeleteProfileResponse
import app.netpilot.contract.v1.DeferredOperationRequest
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.ImportProfileRequest
import app.netpilot.contract.v1.ImportProfileResponse
import app.netpilot.contract.v1.HostStateVersion
import app.netpilot.contract.v1.HostDiagnosticsRequest
import app.netpilot.contract.v1.ListHostCommandsRequest
import app.netpilot.contract.v1.ListHostCommandsResponse
import app.netpilot.contract.v1.ListProfilesRequest
import app.netpilot.contract.v1.ListProfilesResponse
import app.netpilot.contract.v1.LoadUiPreferencesRequest
import app.netpilot.contract.v1.ListMutationsRequest
import app.netpilot.contract.v1.ListMutationsResponse
import app.netpilot.contract.v1.MutationReceipt
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.MutationState
import app.netpilot.contract.v1.NotificationPermissionStatusRequest
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.OperationOwner
import app.netpilot.contract.v1.Platform
import app.netpilot.contract.v1.Profile
import app.netpilot.contract.v1.ProfileContentDescriptor
import app.netpilot.contract.v1.ProfileContentLease
import app.netpilot.contract.v1.ProfileSummary
import app.netpilot.contract.v1.PrepareTunnelArtifactRequest
import app.netpilot.contract.v1.PreviewProfileArtifactRequest
import app.netpilot.contract.v1.QueryMutationRequest
import app.netpilot.contract.v1.QueryMutationResponse
import app.netpilot.contract.v1.QueryHostCommandRequest
import app.netpilot.contract.v1.QueryHostCommandResponse
import app.netpilot.contract.v1.RenameProfileRequest
import app.netpilot.contract.v1.RenameProfileResponse
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.ResponseEnvelope
import app.netpilot.contract.v1.ReadLiveSelectorGroupsRequest
import app.netpilot.contract.v1.RuntimeMonitorConnectionState
import app.netpilot.contract.v1.SchemaMetadata
import app.netpilot.contract.v1.SaveProfileRequest
import app.netpilot.contract.v1.SaveProfileResponse
import app.netpilot.contract.v1.StartTunnelRequest
import app.netpilot.contract.v1.TraceContext
import app.netpilot.contract.v1.TunnelSessionExpectation
import app.netpilot.contract.v1.TunnelArtifactApplyState
import app.netpilot.contract.v1.TunnelLifecycleState
import app.netpilot.contract.v1.TunnelArtifactTarget
import app.netpilot.contract.v1.TunnelStatusRequest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.security.MessageDigest

class AndroidControlV1DispatcherTest {
    private var now = 1_735_689_600_000L
    private val mutationIdentities = mutableMapOf<String, Triple<Long, Long, String>>()

    @Test
    fun `live selectors are a read-only Host capability with native provider membership`() {
        val epoch = "rm1:${"a".repeat(32)}:1"
        var running = true
        var reads = 0
        val selector = AndroidMihomoSelectorControl(readLive = { owner ->
            assertEquals(epoch, owner)
            reads++
            if (!running) """{"tunnel_running":false,"groups":[]}""" else """
                {"tunnel_running":true,"owner_epoch":"$epoch","proxy_revision":"13","groups":[
                  {"group_name":"Subscription","now":"edge-two","default_selected":"edge-one",
                   "effective_members":["edge-one","edge-two"],"uses_provider":true,"implicit_global":false,
                   "member_latency_ms":{"edge-two":31}}]}
            """.trimIndent()
        })
        val operation = Operation.OPERATION_READ_LIVE_SELECTOR_GROUPS
        val dispatcher = dispatcher(providers().copy(liveSelectorGroups = AndroidControlV1LiveSelectorGroups { profileID ->
            assertTrue(profileID.isEmpty() || profileID == "profile-home")
            selector.readLiveSelectorGroups(epoch)
        }))
        val negotiation = exchange(dispatcher, envelope("selector-negotiation")
            .setDeadlineUnixMs(now + 5_000)
            .setNegotiate(app.netpilot.contract.v1.NegotiateRequest.newBuilder()
                .addSupportedProtocolVersions(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                .setClientName("netpilot-flutter").setClientVersion("test").setPlatform(Platform.PLATFORM_ANDROID)
                .addRequestedOperations(operation)).build())
        val capability = negotiation.negotiate.operationsList.single()
        assertEquals(operation, capability.operation)
        assertEquals(OperationOwner.OPERATION_OWNER_PLATFORM_HOST, capability.owner)
        assertTrue(capability.enabled)
        assertFalse(capability.mutationRefRequired)
        assertFalse(capability.cancellable)

        fun request(id: String, profile: String? = null): RequestEnvelope = executeEnvelope(id,
            ExecuteRequest.newBuilder().setReadLiveSelectorGroups(ReadLiveSelectorGroupsRequest.newBuilder()
                .apply { if (profile != null) profileId = profile }).build())

        val live = exchange(dispatcher, request("selector-running", "profile-home")).execute.readLiveSelectorGroups
        assertTrue(live.tunnelRunning)
        assertEquals(epoch, live.ownerEpoch)
        assertEquals(13L, live.proxyRevision)
        val group = live.groupsList.single()
        assertEquals("edge-two", group.now)
        assertEquals("edge-one", group.defaultSelected)
        assertEquals(listOf("edge-one", "edge-two"), group.effectiveMembersList)
        assertEquals(31, group.memberLatencyMsMap["edge-two"])
        assertTrue(group.usesProvider)

        val invalid = exchange(dispatcher, request("selector-invalid", " "))
        assertEquals(ErrorCode.ERROR_CODE_INVALID_ARGUMENT, invalid.error.code)
        running = false
        val stopped = exchange(dispatcher, request("selector-stopped")).execute.readLiveSelectorGroups
        assertFalse(stopped.tunnelRunning)
        assertTrue(stopped.groupsList.isEmpty())
        assertEquals("", stopped.ownerEpoch)
        assertEquals(0L, stopped.proxyRevision)
        assertEquals(2, reads)
    }

    @Test
    fun `subscription error crosses the real binary dispatcher with only fixed support metadata`() {
        val secret = "https://sensitive.example/feed?token=never-export-this"
        val safeFailure = AndroidSubscriptionDownloadException.from(
            AndroidSubscriptionDownloadPhase.HTTP_TRANSPORT,
            java.net.ProtocolException(secret),
        )
        var providerCalls = 0
        val instance = dispatcher(providers().copy(dailyUseOperations = AndroidControlV1DailyUseOperations {
            providerCalls++
            throw safeFailure
        }))
        val negotiated = exchange(instance, envelope("subscription-metadata-negotiate")
            .setDeadlineUnixMs(now + 5_000).setNegotiate(app.netpilot.contract.v1.NegotiateRequest.newBuilder()
                .addSupportedProtocolVersions(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                .setClientName("netpilot-flutter").setClientVersion("test").setPlatform(Platform.PLATFORM_ANDROID)
                .addRequestedOperations(Operation.OPERATION_FETCH_PROFILE_SUBSCRIPTION)).build())
        assertEquals(ResponseEnvelope.ResponseCase.NEGOTIATE, negotiated.responseCase)
        val response = exchange(instance, executeEnvelope("subscription-safe-metadata",
            ExecuteRequest.newBuilder().setFetchProfileSubscription(
                app.netpilot.contract.v1.FetchProfileSubscriptionRequest.newBuilder()
                    .setUrl(secret).setExpectedUrlSha256(subscriptionSHA256(secret.toByteArray())),
            ).build()))
        assertTrue(response.hasError())
        assertEquals(1, providerCalls)
        assertEquals(ErrorCode.ERROR_CODE_UNAVAILABLE, response.error.code)
        assertEquals(ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST, response.error.origin)
        assertEquals("subscription could not be downloaded; current configuration was kept", response.error.message)
        assertEquals(mapOf(
            "channel" to AndroidControlV1Registrar.CHANNEL,
            "subscription_failure_phase" to "HTTP_TRANSPORT",
            "subscription_failure_types" to "PROTOCOL",
        ), response.error.metadataMap)
        val wire = String(response.toByteArray(), Charsets.ISO_8859_1)
        assertFalse(wire.contains("sensitive.example"))
        assertFalse(wire.contains("never-export-this"))
        assertFalse(wire.contains("ProtocolException"))
        assertTrue(safeFailure.cause == null && safeFailure.suppressed.isEmpty())
    }

    @Test
    fun `target verification advertises provider availability and dispatches typed context only`() {
        var calls = 0
        val provider = AndroidControlV1TargetVerificationOperations { request ->
            calls++
            app.netpilot.contract.v1.VerifyRuntimeTargetResponse.newBuilder()
                .setProfileId(request.context.profileId).setDisposition("unavailable")
                .setReasonCode("current_context_unavailable").setManualScope("manual_target_no_app_identity").build()
        }
        for (enabled in listOf(false, true)) {
            val instance = dispatcher(providers().copy(targetVerificationOperations = if (enabled) provider else null))
            val negotiated = exchange(instance, envelope("verify-negotiate-$enabled")
                .setDeadlineUnixMs(now + 5_000).setNegotiate(app.netpilot.contract.v1.NegotiateRequest.newBuilder()
                    .addSupportedProtocolVersions(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                    .setClientName("netpilot-flutter").setClientVersion("test").setPlatform(Platform.PLATFORM_ANDROID)
                    .addRequestedOperations(Operation.OPERATION_VERIFY_RUNTIME_TARGET)).build())
            val capability = negotiated.negotiate.operationsList.single { it.operation == Operation.OPERATION_VERIFY_RUNTIME_TARGET }
            assertEquals(enabled, capability.enabled)
            assertEquals(OperationOwner.OPERATION_OWNER_PLATFORM_HOST, capability.owner)
            assertFalse(capability.mutationRefRequired)
            if (enabled) { assertEquals(16 * 1024, capability.maxRequestBytes); assertEquals(64 * 1024, capability.maxResponseBytes) }
            val response = exchange(instance, executeEnvelope("verify-context-$enabled", ExecuteRequest.newBuilder()
                .setVerifyRuntimeTarget(app.netpilot.contract.v1.VerifyRuntimeTargetRequest.newBuilder()
                    .setContext(app.netpilot.contract.v1.RuntimeTargetVerificationContextRequest.newBuilder().setProfileId("profile-one"))).build()))
            if (enabled) assertEquals("unavailable", response.execute.verifyRuntimeTarget.disposition)
            else assertTrue(response.hasError())
        }
        assertEquals(1, calls)
    }

    @Test
    fun `production usage observer preserves real Context dispatch and structured envelope rejection`() {
        AndroidControlV1UsageTracker.resetForConnectedTest()
        try {
            var calls = 0
            val provider = AndroidControlV1TargetVerificationOperations { request ->
                calls++
                assertEquals(
                    app.netpilot.contract.v1.VerifyRuntimeTargetRequest.ActionCase.CONTEXT,
                    request.actionCase,
                )
                app.netpilot.contract.v1.VerifyRuntimeTargetResponse.newBuilder()
                    .setProfileId(request.context.profileId)
                    .setDisposition("unavailable")
                    .setReasonCode("current_context_unavailable")
                    .setManualScope("manual_target_no_app_identity")
                    .build()
            }
            val instance = dispatcher(
                providers().copy(targetVerificationOperations = provider),
                observer = AndroidControlV1UsageTracker,
            )
            val negotiation = exchange(instance, envelope("observed-context-negotiate")
                .setDeadlineUnixMs(now + 5_000)
                .setNegotiate(app.netpilot.contract.v1.NegotiateRequest.newBuilder()
                    .addSupportedProtocolVersions(1)
                    .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                    .setClientName("netpilot-flutter").setClientVersion("test")
                    .setPlatform(Platform.PLATFORM_ANDROID)
                    .addRequestedOperations(Operation.OPERATION_VERIFY_RUNTIME_TARGET))
                .build())
            assertFalse(negotiation.hasError())
            val execute = ExecuteRequest.newBuilder().setVerifyRuntimeTarget(
                app.netpilot.contract.v1.VerifyRuntimeTargetRequest.newBuilder().setContext(
                    app.netpilot.contract.v1.RuntimeTargetVerificationContextRequest.newBuilder()
                        .setProfileId("profile-one"),
                ),
            ).build()
            val accepted = exchange(instance, executeEnvelope("observed-real-context", execute))
            assertFalse(accepted.hasError())
            assertEquals("unavailable", accepted.execute.verifyRuntimeTarget.disposition)
            assertEquals("profile-one", accepted.execute.verifyRuntimeTarget.profileId)
            assertEquals(1, calls)
            assertEquals(1L, AndroidControlV1UsageTracker.snapshot().verificationActionAttempts["CONTEXT"])
            val rejected = exchange(instance, executeEnvelope("observed-invalid-context-envelope", execute)
                .toBuilder().setSchemaFingerprint("wrong").build())
            assertError(rejected, ErrorCode.ERROR_CODE_PROTOCOL_MISMATCH, "schema_fingerprint")
            assertEquals(1, calls)
            val snapshot = AndroidControlV1UsageTracker.snapshot()
            assertEquals(2L, snapshot.verificationActionAttempts["CONTEXT"])
            assertEquals(2L, snapshot.attemptCounts[Operation.OPERATION_VERIFY_RUNTIME_TARGET])
            assertEquals(1L, snapshot.operationCounts[Operation.OPERATION_VERIFY_RUNTIME_TARGET])
            assertEquals(1L, snapshot.failureCounts[Operation.OPERATION_VERIFY_RUNTIME_TARGET])
            assertEquals(emptyMap<Operation, Long>(), snapshot.mutationRefAttempts)
        } finally {
            AndroidControlV1UsageTracker.resetForConnectedTest()
        }
    }

    @Test
    fun `negotiation advertises truthful typed and durable mutation capabilities`() {
        val dispatcher = dispatcher()
        val negotiate = app.netpilot.contract.v1.NegotiateRequest.newBuilder()
            .addSupportedProtocolVersions(1)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setClientName("netpilot-flutter")
            .setClientVersion("0.1.0")
            .setPlatform(Platform.PLATFORM_ANDROID)
        Operation.values()
            .filter { it != Operation.UNRECOGNIZED && it.number > 0 }
            .forEach(negotiate::addRequestedOperations)

        val response = exchange(dispatcher, envelope("negotiate-1").setNegotiate(negotiate).build())

        assertEquals(ResponseEnvelope.ResponseCase.NEGOTIATE, response.responseCase)
        assertTrue(response.hasProtocolVersion())
        assertEquals(1, response.protocolVersion)
        assertEquals(SchemaMetadata.SCHEMA_FINGERPRINT, response.schemaFingerprint)
        assertEquals("negotiate-1", response.requestId)
        assertTrue(response.hasCompletedUnixMs())
        val negotiation = response.negotiate
        assertTrue(negotiation.hasSelectedProtocolVersion())
        assertEquals(1, negotiation.selectedProtocolVersion)
        assertEquals(Platform.PLATFORM_ANDROID, negotiation.platform)
        assertEquals("android-test", negotiation.platformVersion)
        assertEquals("core-test", negotiation.coreVersion)
        assertEquals(11, negotiation.diagnosticSchemaVersion)
        assertEquals(AndroidControlV1Dispatcher.MAX_REQUEST_BYTES, negotiation.limits.maxRequestBytes)
        assertEquals(AndroidControlV1Dispatcher.MAX_RESPONSE_BYTES, negotiation.limits.maxResponseBytes)
        assertEquals(
            AndroidControlV1Dispatcher.ADVERTISED_MAX_IN_FLIGHT_REQUESTS,
            negotiation.limits.maxInFlightRequests,
        )
        assertEquals(AndroidControlV1Dispatcher.DEFAULT_DEADLINE_MS, negotiation.limits.defaultDeadlineMs)

        val enabled = negotiation.operationsList.filter { it.enabled }
        assertEquals(
            setOf(
                Operation.OPERATION_READ_ENHANCEMENT_GRANT_CHOICES,
                Operation.OPERATION_PREVIEW_ENHANCEMENT_GRANT,
                Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,
                Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT,
                Operation.OPERATION_READ_ENHANCEMENT_GRANTS,
                Operation.OPERATION_READ_RUNTIME_ENHANCEMENT_TARGET_CACHE,
                Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
                Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE,
                Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED,
                Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION,
                Operation.OPERATION_GET_PROFILE_LIFECYCLE,
                Operation.OPERATION_GET_PROFILE_REVISION,
                Operation.OPERATION_PREVIEW_PROFILE_UPDATE,
                Operation.OPERATION_APPLY_PROFILE_UPDATE,
                Operation.OPERATION_UPDATE_PROFILE_SUBSCRIPTION,
                Operation.OPERATION_GET_APP_VPN_SCOPE,
                Operation.OPERATION_UPDATE_APP_VPN_SCOPE,
                Operation.OPERATION_IMPORT_PROFILE,
                Operation.OPERATION_SAVE_PROFILE,
                Operation.OPERATION_LIST_PROFILES,
                Operation.OPERATION_GET_PROFILE_CONTENT,
                Operation.OPERATION_GET_PROFILE_DETAIL,
				Operation.OPERATION_LIST_BUILT_IN_POLICIES,
                Operation.OPERATION_PUT_PROFILE_CONTENT,
                Operation.OPERATION_ACTIVATE_PROFILE,
                Operation.OPERATION_RENAME_PROFILE,
                Operation.OPERATION_DELETE_PROFILE,
                Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT,
                Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT,
                Operation.OPERATION_GET_RUNTIME_CONFIG,
                Operation.OPERATION_LIST_RUNTIME_OBSERVATIONS,
                Operation.OPERATION_LIST_RUNTIME_METRIC_SAMPLES,
                Operation.OPERATION_LIST_RUNTIME_CHANGES,
                Operation.OPERATION_READ_RUNTIME_TARGET_EVIDENCE,
                Operation.OPERATION_READ_RUNTIME_TEMPORARY_TARGET_ROUTE,
                Operation.OPERATION_PREVIEW_RUNTIME_TEMPORARY_TARGET_ROUTE,
                Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE,
                Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE,
                Operation.OPERATION_READ_RUNTIME_DNS_EVIDENCE,
                Operation.OPERATION_READ_RUNTIME_PERSISTENT_REPAIRS,
                Operation.OPERATION_PREVIEW_RUNTIME_PERSISTENT_REPAIR,
                Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR,
                Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR,
                Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED,
                Operation.OPERATION_READ_PROFILE_REPAIR_INPUTS,
                Operation.OPERATION_DELETE_PROFILE_REPAIR_INPUT,
                Operation.OPERATION_UPSERT_RUNTIME_POLICY,
                Operation.OPERATION_UPSERT_RULE_OVERLAY,
                Operation.OPERATION_DELETE_RULE_OVERLAY,
                Operation.OPERATION_CLEAR_DECISION_CACHE,
                Operation.OPERATION_RESTORE_DECISION_CACHE,
                Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE,
                Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
                Operation.OPERATION_QUERY_MUTATION,
                Operation.OPERATION_LIST_MUTATIONS,
                Operation.OPERATION_LOAD_UI_PREFERENCES,
                Operation.OPERATION_GET_NOTIFICATION_PERMISSION_STATUS,
                Operation.OPERATION_GET_TUNNEL_STATUS,
                Operation.OPERATION_GET_HOST_DIAGNOSTICS,
            ),
            enabled.map { it.operation }.toSet(),
        )
        assertTrue(negotiation.featuresList.contains("typed_host_diagnostics"))
        assertTrue(negotiation.operationsList.all { !it.cancellable })
        assertEquals(
            setOf(
                Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,
                Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT,
                Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
                Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE,
                Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED,
                Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION,
                Operation.OPERATION_APPLY_PROFILE_UPDATE,
                Operation.OPERATION_UPDATE_PROFILE_SUBSCRIPTION,
                Operation.OPERATION_UPDATE_APP_VPN_SCOPE,
                Operation.OPERATION_SAVE_PROFILE,
                Operation.OPERATION_ACTIVATE_PROFILE,
                Operation.OPERATION_RENAME_PROFILE,
                Operation.OPERATION_DELETE_PROFILE,
                Operation.OPERATION_UPSERT_RUNTIME_POLICY,
                Operation.OPERATION_UPSERT_RULE_OVERLAY,
                Operation.OPERATION_DELETE_RULE_OVERLAY,
                Operation.OPERATION_CLEAR_DECISION_CACHE,
                Operation.OPERATION_RESTORE_DECISION_CACHE,
                Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE,
                Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE,
                Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE,
                Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
                Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR,
                Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR,
                Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED,
                Operation.OPERATION_DELETE_PROFILE_REPAIR_INPUT,
                Operation.OPERATION_UPDATE_UI_PREFERENCES,
                Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
                Operation.OPERATION_START_TUNNEL,
                Operation.OPERATION_STOP_TUNNEL,
                Operation.OPERATION_RECOVER_TUNNEL_SESSION,
            ),
            negotiation.operationsList
                .filter { it.mutationRefRequired }
                .map { it.operation }
                .toSet(),
        )
        assertEquals(
            OperationOwner.OPERATION_OWNER_CORE,
            negotiation.operationsList.single { it.operation == Operation.OPERATION_LIST_PROFILES }.owner,
        )
        assertEquals(
            OperationOwner.OPERATION_OWNER_CORE,
            negotiation.operationsList.single {
                it.operation == Operation.OPERATION_GET_PROFILE_CONTENT
            }.owner,
        )
        assertEquals(
            OperationOwner.OPERATION_OWNER_PLATFORM_HOST,
            negotiation.operationsList.single { it.operation == Operation.OPERATION_START_TUNNEL }.owner,
        )
        val artifactCapability = negotiation.operationsList.single {
            it.operation == Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT
        }
        assertTrue(artifactCapability.hasTunnelArtifactHostExecutionCapability())
        assertEquals(
            AndroidTunnelArtifactHostExecutionCapabilityProvider.capability,
            artifactCapability.tunnelArtifactHostExecutionCapability,
        )
        val previewCapability = negotiation.operationsList.single {
            it.operation == Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT
        }
        assertTrue(previewCapability.hasTunnelArtifactHostExecutionCapability())
        assertEquals(
            AndroidTunnelArtifactHostExecutionCapabilityProvider.capability,
            previewCapability.tunnelArtifactHostExecutionCapability,
        )
        assertTrue(
            negotiation.operationsList
                .filter {
                    it.operation != Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT &&
                        it.operation != Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT
                }
                .none { it.hasTunnelArtifactHostExecutionCapability() },
        )
        val deferred = negotiation.operationsList.single {
            it.operation == Operation.OPERATION_START_TUNNEL
        }
        assertFalse(deferred.enabled)
        assertEquals(0, deferred.maxRequestBytes)
        assertEquals(0, deferred.maxResponseBytes)
        assertFalse(
            negotiation.operationsList.single {
                it.operation == Operation.OPERATION_QUERY_HOST_COMMAND
            }.enabled,
        )
        assertFalse(
            negotiation.operationsList.single {
                it.operation == Operation.OPERATION_LIST_HOST_COMMANDS
            }.enabled,
        )
    }

    @Test
    fun `tunnel artifact request must carry the exact negotiated Android execution capability`() {
        var coreCalls = 0
        val dispatcher = dispatcher(
            providers = providers(
                coreRuntimeOperations = TestCoreOperations {
                    coreCalls += 1
                    error("invalid capability crossed the Android Host boundary")
                },
            ),
        )
        completeNegotiation(dispatcher, "artifact-capability-negotiate")
        val base = PrepareTunnelArtifactRequest.newBuilder()
            .setProfileId("profile-home")
            .setMinimumStateVersion(testCoreStateVersionProto(1))
            .setTarget(TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO)
            .setSmartRouting(true)
            .build()
        val invalid = listOf(
            base,
            base.toBuilder()
                .setHostExecutionCapability(
                    AndroidTunnelArtifactHostExecutionCapabilityProvider.capability
                        .toBuilder()
                        .setRevision(
                            AndroidTunnelArtifactHostExecutionCapabilityProvider.capability.revision +
                                1,
                        ),
                )
                .build(),
        )

        invalid.forEachIndexed { index, artifact ->
            val response = exchange(
                dispatcher,
                executeEnvelope(
                    "artifact-capability-invalid-$index",
                    ExecuteRequest.newBuilder().setPrepareTunnelArtifact(artifact).build(),
                ),
            )
            assertError(
                response,
                ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
                "execute.prepare_tunnel_artifact.host_execution_capability",
            )
        }
        assertEquals(0, coreCalls)
    }

    @Test
    fun `profile artifact preview accepts exactly one legacy or authoritative policy fence`() {
        var coreCalls = 0
        val dispatcher = dispatcher(
            providers = providers(
                coreRuntimeOperations = TestCoreOperations {
                    coreCalls += 1
                    error("accepted preview reached Core")
                },
            ),
        )
        completeNegotiation(dispatcher, "profile-preview-policy-negotiate")
        val descriptor = profileContentDescriptor()
        val base = PreviewProfileArtifactRequest.newBuilder()
            .setSourceName("profile.yaml")
            .setContentDescriptor(descriptor)
            .setMinimumStateVersion(testCoreStateVersionProto(1))
            .setTarget(TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO)
            .setHostExecutionCapability(
                AndroidTunnelArtifactHostExecutionCapabilityProvider.capability,
            )

        val authoritative = exchange(
            dispatcher,
            envelope("profile-preview-policy-authoritative")
                .setDeadlineUnixMs(now + 5_000)
                .setProfileContentLease(profileContentLease(descriptor))
                .setExecute(
                    ExecuteRequest.newBuilder().setPreviewProfileArtifact(
                        base.clone().setExpectedPolicySha256("sha256:${"a".repeat(64)}"),
                    ),
                )
                .build(),
        )
        assertEquals(1, coreCalls)
        assertFalse(
            authoritative.hasError() &&
                authoritative.error.fieldViolationsList.any { violation ->
                    violation.field ==
                        "execute.preview_profile_artifact.expected_policy_sha256"
                },
        )

        val invalid = listOf(
            base.clone().build(),
            base.clone()
                .setSmartRouting(true)
                .setExpectedPolicySha256("sha256:${"b".repeat(64)}")
                .build(),
            base.clone().setExpectedPolicySha256("invalid").build(),
        )
        invalid.forEachIndexed { index, preview ->
            val response = exchange(
                dispatcher,
                envelope("profile-preview-policy-invalid-$index")
                    .setDeadlineUnixMs(now + 5_000)
                    .setProfileContentLease(profileContentLease(descriptor))
                    .setExecute(
                        ExecuteRequest.newBuilder().setPreviewProfileArtifact(preview),
                    )
                    .build(),
            )
            assertError(
                response,
                ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
                "execute.preview_profile_artifact.expected_policy_sha256",
            )
        }
        assertEquals(1, coreCalls)
    }

    @Test
    fun `typed host command refs are validated before unavailable provider routing`() {
        val dispatcher = dispatcher()
        completeNegotiation(dispatcher, "host-command-validation-negotiate")
        val execute = ExecuteRequest.newBuilder().setStartTunnel(
            StartTunnelRequest.newBuilder()
                .setProfileId("profile-home")
                .setSmartRouting(true)
                .setExpectedTunnel(TunnelSessionExpectation.newBuilder().setAbsent(true))
                .setExpectedHostStateVersion(
                    HostStateVersion.newBuilder()
                        .setLineage("h1:${"1".repeat(32)}")
                        .setGeneration(1),
                ),
        ).build()
        val canonical = AndroidControlV1HostCommandCanonicalizer.canonicalize(execute)
        val hostRef = MutationRef.newBuilder()
            .setLogicalId("m1:$now:${now + 10_000}:${"a".repeat(32)}")
            .setOperation(Operation.OPERATION_START_TUNNEL)
            .setPayloadFingerprint(canonical.fingerprint)
            .setCreatedUnixMs(now)
            .setExpiresUnixMs(now + 10_000)
            .build()

        val disabled = exchange(
            dispatcher,
            executeEnvelope("host-start-disabled", execute).toBuilder()
                .setMutationRef(hostRef)
                .build(),
        )
        assertEquals(ResponseEnvelope.ResponseCase.ERROR, disabled.responseCase)
        assertEquals(ErrorCode.ERROR_CODE_UNSUPPORTED_OPERATION, disabled.error.code)
        assertEquals(
            app.netpilot.contract.v1.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            disabled.error.origin,
        )

        val invalidFingerprint = exchange(
            dispatcher,
            executeEnvelope("host-start-bad-fingerprint", execute).toBuilder()
                .setMutationRef(hostRef.toBuilder().setPayloadFingerprint("sha256:${"f".repeat(64)}"))
                .build(),
        )
        assertError(
            invalidFingerprint,
            ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            "mutation_ref.payload_fingerprint",
        )

        val query = ExecuteRequest.newBuilder().setQueryHostCommand(
            QueryHostCommandRequest.newBuilder().setRef(hostRef),
        ).build()
        val disabledQuery = exchange(
            dispatcher,
            executeEnvelope("host-query-disabled", query),
        )
        assertEquals(ResponseEnvelope.ResponseCase.ERROR, disabledQuery.responseCase)
        assertEquals(ErrorCode.ERROR_CODE_UNSUPPORTED_OPERATION, disabledQuery.error.code)
        assertEquals(
            app.netpilot.contract.v1.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            disabledQuery.error.origin,
        )
    }

    @Test
    fun `Host query and list remain unsupported without atomic platform bundle`() {
        val observed = mutableListOf<Operation>()
        val dispatcher = dispatcher(
            providers(),
            object : AndroidControlV1Observer {
                override fun executed(operation: Operation) {
                    observed += operation
                }
            },
        )
        completeNegotiation(dispatcher, "host-query-provider-negotiate")
        val ref = hostQueryRef()
        val queryRequest = QueryHostCommandRequest.newBuilder().setRef(ref).build()
        val listRequest = ListHostCommandsRequest.newBuilder().setPageSize(17).build()

        val query = exchange(
            dispatcher,
            executeEnvelope(
                "host-query-provider",
                ExecuteRequest.newBuilder().setQueryHostCommand(queryRequest).build(),
            ),
        )
        val list = exchange(
            dispatcher,
            executeEnvelope(
                "host-list-provider",
                ExecuteRequest.newBuilder().setListHostCommands(listRequest).build(),
            ),
        )

        assertEquals(ResponseEnvelope.ResponseCase.ERROR, query.responseCase)
        assertEquals(ErrorCode.ERROR_CODE_UNSUPPORTED_OPERATION, query.error.code)
        assertEquals(
            app.netpilot.contract.v1.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            query.error.origin,
        )
        assertEquals(ResponseEnvelope.ResponseCase.ERROR, list.responseCase)
        assertEquals(ErrorCode.ERROR_CODE_UNSUPPORTED_OPERATION, list.error.code)
        assertEquals(
            app.netpilot.contract.v1.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            list.error.origin,
        )
        assertTrue(observed.isEmpty())
    }

    @Test
    fun `typed platform reads preserve optional enum oneof and diagnostic values`() {
        val dispatcher = dispatcher()
        completeNegotiation(dispatcher, "typed-negotiate")

        val preferences = exchange(
            dispatcher,
            executeEnvelope(
                "preferences-1",
                ExecuteRequest.newBuilder()
                    .setLoadUiPreferences(LoadUiPreferencesRequest.getDefaultInstance())
                    .build(),
            ),
        )
        assertEquals(ResponseEnvelope.ResponseCase.EXECUTE, preferences.responseCase)
        assertEquals(ExecuteRequest.OperationCase.LOAD_UI_PREFERENCES.number, Operation.OPERATION_LOAD_UI_PREFERENCES.number)
        val uiPreferences = preferences.execute.loadUiPreferences.preferences
        assertEquals("zh-CN", uiPreferences.languageTag)
        assertTrue(uiPreferences.hasSmartRouting())
        assertFalse(uiPreferences.smartRouting)
        assertEquals(7L, uiPreferences.generation)

        val notification = exchange(
            dispatcher,
            executeEnvelope(
                "notification-1",
                ExecuteRequest.newBuilder()
                    .setGetNotificationPermissionStatus(
                        NotificationPermissionStatusRequest.getDefaultInstance(),
                    )
                    .build(),
            ),
        ).execute.getNotificationPermissionStatus
        assertTrue(notification.hasGranted())
        assertFalse(notification.granted)
        assertTrue(notification.hasRequired())
        assertTrue(notification.required)
        assertTrue(notification.hasRequested())
        assertFalse(notification.requested)
        assertTrue(notification.hasPermanentlyDenied())
        assertTrue(notification.permanentlyDenied)

        val tunnel = exchange(
            dispatcher,
            executeEnvelope(
                "tunnel-1",
                ExecuteRequest.newBuilder()
                    .setGetTunnelStatus(TunnelStatusRequest.getDefaultInstance())
                    .build(),
            ),
        ).execute.getTunnelStatus
        assertEquals(
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING,
            tunnel.lifecycle.state,
        )
        assertEquals("profile-1", tunnel.lifecycle.profileId)
        assertTrue(tunnel.runtime.hostRuntimeActive)
        assertEquals(
            RuntimeMonitorConnectionState.RUNTIME_MONITOR_CONNECTION_STATE_CONNECTED,
            tunnel.runtime.monitor.connectionState,
        )
        assertEquals(12L, tunnel.runtime.monitor.eventCount)
        assertTrue(tunnel.lifecycle.session.hasSession())
        assertEquals("a".repeat(64), tunnel.lifecycle.session.session.ref.opaqueId)
        assertEquals(9L, tunnel.lifecycle.session.session.ref.generation)
        assertEquals(2L, tunnel.lifecycle.session.session.revision)
        assertEquals(now - 100L, tunnel.lifecycle.session.session.updatedUnixMs)
        assertEquals("h1:${"c".repeat(32)}", tunnel.lifecycle.hostStateVersion.lineage)
        assertEquals(23L, tunnel.lifecycle.hostStateVersion.generation)
        assertEquals(
            TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED,
            tunnel.lifecycle.artifactApply.state,
        )
        assertEquals(
            testCoreStateVersionProto(17),
            tunnel.lifecycle.artifactApply.targetCoreStateVersion,
        )
        assertEquals(
            testCoreStateVersionProto(17),
            tunnel.lifecycle.artifactApply.appliedCoreStateVersion,
        )
        assertFalse(tunnel.lifecycle.artifactApply.recoveryRequired)
        assertTrue(tunnel.lifecycle.artifactApply.hasDesiredArtifact())
        assertTrue(tunnel.lifecycle.artifactApply.hasAppliedArtifact())
        assertEquals(
            testCoreStateVersionProto(17),
            tunnel.lifecycle.artifactApply.appliedArtifact.sourceStateVersion,
        )
        assertEquals("VPN running", tunnel.runtime.eventsList.single().detail)

        val host = exchange(
            dispatcher,
            executeEnvelope(
                "host-diagnostics-1",
                ExecuteRequest.newBuilder()
                    .setGetHostDiagnostics(HostDiagnosticsRequest.getDefaultInstance())
                    .build(),
            ),
        ).execute.getHostDiagnostics.diagnostics
        assertEquals("0.1.0", host.app.versionName)
        val processExit = host.android.recentApplicationExitsList.single()
        assertEquals("low_memory", processExit.reason)
        assertEquals(3, processExit.reasonCode)
        assertEquals(2_048L, processExit.pssKb)
        assertEquals(4_096L, processExit.rssKb)
        assertEquals("low memory", processExit.description)
    }

    @Test
    fun `typed profile workspace executes complete tranche and requires mutation ref`() {
        val dispatcher = dispatcher()
        completeNegotiation(dispatcher, "profile-negotiate")

        val imported = exchange(
            dispatcher,
            executeEnvelope(
                "profile-import",
                ExecuteRequest.newBuilder()
                    .setImportProfile(
                        ImportProfileRequest.newBuilder()
                            .setSourceName("profile.yaml")
                            .setContentDescriptor(profileContentDescriptor()),
                    )
                    .build(),
            ),
        )
        assertEquals("profile-1", imported.execute.importProfile.profile.id)

        val missingRef = exchange(
            dispatcher,
            executeEnvelope(
                "profile-save-no-key",
                ExecuteRequest.newBuilder()
                    .setSaveProfile(
                        SaveProfileRequest.newBuilder()
                            .setSourceName("profile.yaml")
                            .setContentDescriptor(profileContentDescriptor()),
                    )
                    .build(),
            ),
        )
        assertError(missingRef, ErrorCode.ERROR_CODE_INVALID_ARGUMENT, "mutation_ref")

        val saved = exchange(
            dispatcher,
            mutationEnvelope(
                "profile-save",
                ExecuteRequest.newBuilder()
                    .setSaveProfile(
                        SaveProfileRequest.newBuilder()
                            .setSourceName("profile.yaml")
                            .setContentDescriptor(profileContentDescriptor()),
                    )
                    .build(),
            ),
        )
        val listed = exchange(
            dispatcher,
            executeEnvelope(
                "profile-list",
                ExecuteRequest.newBuilder()
                    .setListProfiles(ListProfilesRequest.getDefaultInstance())
                    .build(),
            ),
        )
        val activated = exchange(
            dispatcher,
            mutationEnvelope(
                "profile-activate",
                ExecuteRequest.newBuilder()
                    .setActivateProfile(
                        ActivateProfileRequest.newBuilder().setProfileId("profile-1"),
                    )
                    .build(),
            ),
        )
        val renamed = exchange(
            dispatcher,
            mutationEnvelope(
                "profile-rename",
                ExecuteRequest.newBuilder()
                    .setRenameProfile(
                        RenameProfileRequest.newBuilder()
                            .setProfileId("profile-1")
                            .setSourceName("renamed.yaml"),
                    )
                    .build(),
            ),
        )
        val deleted = exchange(
            dispatcher,
            mutationEnvelope(
                "profile-delete",
                ExecuteRequest.newBuilder()
                    .setDeleteProfile(
                        DeleteProfileRequest.newBuilder().setProfileId("profile-1"),
                    )
                    .build(),
            ),
        )

        assertEquals("profile-1", saved.execute.saveProfile.profileId)
        assertEquals("profile-1", listed.execute.listProfiles.activeProfileId)
        assertEquals("profile-1", activated.execute.activateProfile.profileId)
        assertEquals("profile-1", renamed.execute.renameProfile.profileId)
        assertEquals("profile-1", deleted.execute.deleteProfile.profileId)
    }

    @Test
    fun `import requires a matched lease while save replay may rely on its Core pin`() {
        val dispatcher = dispatcher()
        completeNegotiation(dispatcher, "profile-lease-negotiate")
        val descriptor = profileContentDescriptor()
        val import = ExecuteRequest.newBuilder()
            .setImportProfile(
                ImportProfileRequest.newBuilder()
                    .setSourceName("profile.yaml")
                    .setContentDescriptor(descriptor),
            )
            .build()

        val missing = envelope("profile-lease-missing")
            .setDeadlineUnixMs(now + 5_000)
            .setExecute(import)
            .build()
        assertError(
            exchange(dispatcher, missing),
            ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            "profile_content_lease",
        )

        val mismatched = envelope("profile-lease-mismatch")
            .setDeadlineUnixMs(now + 5_000)
            .setProfileContentLease(
                profileContentLease(profileContentDescriptor("rules: [MATCH,DIRECT]")),
            )
            .setExecute(import)
            .build()
        assertError(
            exchange(dispatcher, mismatched),
            ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            "profile_content_lease.descriptor",
        )

        val unrelated = envelope("profile-lease-unrelated")
            .setDeadlineUnixMs(now + 5_000)
            .setProfileContentLease(profileContentLease(descriptor))
            .setExecute(
                ExecuteRequest.newBuilder()
                    .setListProfiles(ListProfilesRequest.getDefaultInstance()),
            )
            .build()
        assertError(
            exchange(dispatcher, unrelated),
            ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            "profile_content_lease",
        )

        val save = ExecuteRequest.newBuilder()
            .setSaveProfile(
                SaveProfileRequest.newBuilder()
                    .setSourceName("profile.yaml")
                    .setContentDescriptor(descriptor),
            )
            .build()
        val leaseLessSaveReplay = envelope("profile-save-replay-without-lease")
            .setDeadlineUnixMs(now + 5_000)
            .setMutationRef(mutationRef(save, "profile-save-replay-without-lease"))
            .setExecute(save)
            .build()
        val replay = exchange(dispatcher, leaseLessSaveReplay)
        assertEquals(ResponseEnvelope.ResponseCase.EXECUTE, replay.responseCase)
        assertEquals(
            MutationState.MUTATION_STATE_COMMITTED,
            replay.execute.saveProfile.mutation.state,
        )
    }

    @Test
    fun `mutation references fail closed and recovery operations are routed`() {
        val dispatcher = dispatcher()
        completeNegotiation(dispatcher, "mutation-validation-negotiate")
        val save = ExecuteRequest.newBuilder()
            .setSaveProfile(
                SaveProfileRequest.newBuilder()
                    .setSourceName("profile.yaml")
                    .setContentDescriptor(profileContentDescriptor()),
            )
            .build()
        val valid = mutationEnvelope("mutation-valid", save)

        val wrongOperation = valid.toBuilder()
            .setRequestId("mutation-wrong-operation")
            .setMutationRef(valid.mutationRef.toBuilder().setOperation(Operation.OPERATION_DELETE_PROFILE))
            .build()
        assertError(
            exchange(dispatcher, wrongOperation),
            ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            "mutation_ref.operation",
        )

        val wrongFingerprint = valid.toBuilder()
            .setRequestId("mutation-wrong-fingerprint")
            .setMutationRef(
                valid.mutationRef.toBuilder().setPayloadFingerprint("sha256:${"F".repeat(64)}"),
            )
            .build()
        assertError(
            exchange(dispatcher, wrongFingerprint),
            ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            "mutation_ref.payload_fingerprint",
        )

        val readWithRef = executeEnvelope("read-with-ref", tunnelExecute()).toBuilder()
            .setMutationRef(valid.mutationRef)
            .build()
        assertError(exchange(dispatcher, readWithRef), ErrorCode.ERROR_CODE_INVALID_ARGUMENT, "mutation_ref")

        val missingQueryRef = executeEnvelope(
            "query-missing-ref",
            ExecuteRequest.newBuilder().setQueryMutation(QueryMutationRequest.getDefaultInstance()).build(),
        )
        assertError(
            exchange(dispatcher, missingQueryRef),
            ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            "execute.query_mutation.ref",
        )

        val query = exchange(
            dispatcher,
            executeEnvelope(
                "query-valid",
                ExecuteRequest.newBuilder()
                    .setQueryMutation(QueryMutationRequest.newBuilder().setRef(valid.mutationRef))
                    .build(),
            ),
        )
        val listed = exchange(
            dispatcher,
            executeEnvelope(
                "list-valid",
                ExecuteRequest.newBuilder()
                    .setListMutations(ListMutationsRequest.newBuilder().setPageSize(64))
                    .build(),
            ),
        )
        assertEquals(MutationState.MUTATION_STATE_NOT_FOUND, query.execute.queryMutation.receipt.state)
        assertEquals(1, listed.execute.listMutations.dedupeFloorUnixMs)
    }

    @Test
    fun `same durable ref is delegated to Core and conflicting payload is rejected`() {
        val operations = RecordingCoreMutationPort()
        val dispatcher = dispatcher(
            providers = providers(
                coreRuntimeOperations = TestCoreOperations(operations::execute),
            ),
        )
        completeNegotiation(dispatcher, "idempotency-negotiate")
        val request = ExecuteRequest.newBuilder()
            .setSaveProfile(
                SaveProfileRequest.newBuilder()
                    .setSourceName("profile.yaml")
                    .setContentDescriptor(profileContentDescriptor()),
            )
            .build()

        val first = exchange(dispatcher, mutationEnvelope("idempotency-first", request, "idem-shared"))
        val replay = exchange(dispatcher, mutationEnvelope("idempotency-replay", request, "idem-shared"))
        val conflict = exchange(
            dispatcher,
            mutationEnvelope(
                "idempotency-conflict",
                request.toBuilder()
                    .setSaveProfile(
                        request.saveProfile.toBuilder()
                            .setContentDescriptor(
                                profileContentDescriptor("rules: [MATCH,DIRECT]"),
                            ),
                    )
                    .build(),
                "idem-shared",
            ),
        )

        assertEquals(ResponseEnvelope.ResponseCase.EXECUTE, first.responseCase)
        assertEquals(ResponseEnvelope.ResponseCase.EXECUTE, replay.responseCase)
        assertEquals("idempotency-replay", replay.requestId)
        assertEquals("profile-1", replay.execute.saveProfile.profileId)
        assertEquals(1, operations.businessEffects)
        assertError(conflict, ErrorCode.ERROR_CODE_CONFLICT, "mutation_ref")
        assertEquals(1, operations.businessEffects)
        assertEquals(3, operations.calls)
    }

    @Test
    fun `committed mutation receipt is independent of a failing workspace read provider`() {
        var workspaceReads = 0
        val core = TestCoreOperations { request ->
            if (request.execute.operationCase == ExecuteRequest.OperationCase.LIST_PROFILES) {
                workspaceReads += 1
                error("workspace response would fail or exceed its limit")
            }
            testCoreOperationResponse(request)
        }
        val dispatcher = dispatcher(
            providers = providers(
                coreRuntimeOperations = core,
            ),
        )
        completeNegotiation(dispatcher, "post-commit-boundary-negotiate")
        val request = ExecuteRequest.newBuilder()
            .setRenameProfile(
                RenameProfileRequest.newBuilder()
                    .setProfileId("profile-1")
                    .setSourceName("renamed.yaml"),
            )
            .build()

        val response = exchange(
            dispatcher,
            mutationEnvelope("post-commit-boundary", request),
        )

        assertEquals(ResponseEnvelope.ResponseCase.EXECUTE, response.responseCase)
        assertEquals(MutationState.MUTATION_STATE_COMMITTED, response.execute.renameProfile.mutation.state)
        assertEquals(0, workspaceReads)
    }

    @Test
    fun `deadline after durable mutation delegates the same ref again for Core replay`() {
        val durable = RecordingCoreMutationPort {
            if (it == 1) now += 6_000
        }
        val dispatcher = dispatcher(
            providers = providers(
                coreRuntimeOperations = TestCoreOperations(durable::execute),
            ),
        )
        completeNegotiation(dispatcher, "deadline-replay-negotiate")
        val request = ExecuteRequest.newBuilder()
            .setSaveProfile(
                SaveProfileRequest.newBuilder()
                    .setSourceName("profile.yaml")
                    .setContentDescriptor(profileContentDescriptor()),
            )
            .build()

        val timedOut = exchange(dispatcher, mutationEnvelope("deadline-first", request, "idem-deadline"))
        val replay = exchange(dispatcher, mutationEnvelope("deadline-retry", request, "idem-deadline"))

        assertError(timedOut, ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED, "deadline_unix_ms")
        assertEquals(ResponseEnvelope.ResponseCase.EXECUTE, replay.responseCase)
        assertEquals("deadline-retry", replay.requestId)
        assertEquals(2, durable.calls)
        assertEquals(1, durable.businessEffects)
    }

    @Test
    fun `observer records only successful negotiation and typed provider reads`() {
        val negotiations = mutableListOf<Pair<String, String>>()
        val attempts = mutableListOf<Operation>()
        val operations = mutableListOf<Operation>()
        val failures = mutableListOf<Triple<Operation, ErrorCode, ErrorOrigin>>()
        val observer = object : AndroidControlV1Observer {
            override fun negotiated(schemaFingerprint: String, clientName: String) {
                negotiations += schemaFingerprint to clientName
            }

            override fun attempted(operation: Operation) {
                attempts += operation
            }

            override fun executed(operation: Operation) {
                operations += operation
            }

            override fun failed(operation: Operation, error: app.netpilot.contract.v1.StructuredError) {
                failures += Triple(operation, error.code, error.origin)
            }
        }
        val dispatcher = dispatcher(observer = observer)

        val rejectedNegotiation = exchange(
            dispatcher,
            envelope("rejected-negotiate")
                .setNegotiate(
                    app.netpilot.contract.v1.NegotiateRequest.newBuilder()
                        .addSupportedProtocolVersions(1)
                        .setSchemaFingerprint("wrong")
                        .setClientName("netpilot-flutter")
                        .setClientVersion("0.1.0")
                        .setPlatform(Platform.PLATFORM_ANDROID),
                )
                .build(),
        )
        assertEquals(ResponseEnvelope.ResponseCase.ERROR, rejectedNegotiation.responseCase)
        assertTrue(negotiations.isEmpty())

        completeNegotiation(dispatcher, "observed-negotiate")
        exchange(
            dispatcher,
            executeEnvelope(
                "observed-preferences",
                ExecuteRequest.newBuilder()
                    .setLoadUiPreferences(LoadUiPreferencesRequest.getDefaultInstance())
                    .build(),
            ),
        )
        val rejectedExecute = exchange(
            dispatcher,
            executeEnvelope(
                "observed-deferred",
                ExecuteRequest.newBuilder()
                    .setStartTunnel(StartTunnelRequest.getDefaultInstance())
                    .build(),
            ),
        )

        assertEquals(ResponseEnvelope.ResponseCase.ERROR, rejectedExecute.responseCase)
        assertEquals(
            listOf(SchemaMetadata.SCHEMA_FINGERPRINT to "netpilot-flutter"),
            negotiations,
        )
        assertEquals(
            listOf(
                Operation.OPERATION_LOAD_UI_PREFERENCES,
                Operation.OPERATION_START_TUNNEL,
            ),
            attempts,
        )
        assertEquals(listOf(Operation.OPERATION_LOAD_UI_PREFERENCES), operations)
        assertEquals(
            listOf(
                Triple(
                    Operation.OPERATION_START_TUNNEL,
                    rejectedExecute.error.code,
                    rejectedExecute.error.origin,
                ),
            ),
            failures,
        )
    }

    @Test
    fun `invalid envelopes and malformed disabled commands fail closed with structured errors`() {
        val dispatcher = dispatcher()
        val invalidProtocol = executeEnvelope("invalid-protocol", tunnelExecute()).toBuilder()
            .setProtocolVersion(2)
            .build()
        assertError(
            exchange(dispatcher, invalidProtocol),
            ErrorCode.ERROR_CODE_PROTOCOL_MISMATCH,
            "protocol_version",
        )

        val staleFingerprint = executeEnvelope("stale-schema", tunnelExecute()).toBuilder()
            .setSchemaFingerprint("sha256:" + "0".repeat(64))
            .build()
        assertError(
            exchange(dispatcher, staleFingerprint),
            ErrorCode.ERROR_CODE_PROTOCOL_MISMATCH,
            "schema_fingerprint",
        )

        val missingID = executeEnvelope("valid-before-clear", tunnelExecute()).toBuilder()
            .clearRequestId()
            .build()
        assertError(exchange(dispatcher, missingID), ErrorCode.ERROR_CODE_INVALID_ARGUMENT, "request_id")

        val expired = executeEnvelope("expired-1", tunnelExecute()).toBuilder()
            .setDeadlineUnixMs(now)
            .build()
        assertError(exchange(dispatcher, expired), ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED, "deadline_unix_ms")

        val invalidTrace = executeEnvelope("trace-1", tunnelExecute()).toBuilder()
            .setTraceContext(
                TraceContext.newBuilder()
                    .setTraceparent("00-${"0".repeat(32)}-00f067aa0ba902b7-01"),
            )
            .build()
        assertError(exchange(dispatcher, invalidTrace), ErrorCode.ERROR_CODE_INVALID_ARGUMENT, "trace_context.traceparent")

        val beforeNegotiation = dispatcher()
        assertError(
            exchange(beforeNegotiation, executeEnvelope("before-negotiation", tunnelExecute())),
            ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            "request",
        )

        completeNegotiation(dispatcher, "invalid-negotiate")
        val deferred = ExecuteRequest.newBuilder()
            .setStartTunnel(StartTunnelRequest.getDefaultInstance())
            .build()
        assertError(
            exchange(dispatcher, executeEnvelope("deferred-1", deferred)),
            ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            "mutation_ref",
        )

        val oversized = dispatcher.exchange(ByteArray(AndroidControlV1Dispatcher.MAX_REQUEST_BYTES + 1))
        assertError(ResponseEnvelope.parseFrom(oversized), ErrorCode.ERROR_CODE_INVALID_ARGUMENT, "request")
        assertError(
            ResponseEnvelope.parseFrom(dispatcher.exchange(byteArrayOf(0xff.toByte()))),
            ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            "request",
        )
    }

    @Test
    fun `valid trace context is correlated and duplicate request IDs conflict`() {
        val dispatcher = dispatcher()
        completeNegotiation(dispatcher, "trace-negotiate")
        val trace = TraceContext.newBuilder()
            .setTraceparent("00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
            .setTracestate("netpilot=android,tenant@vendor=opaque")
            .build()
        val request = executeEnvelope("trace-ok", tunnelExecute()).toBuilder()
            .setTraceContext(trace)
            .build()

        val response = exchange(dispatcher, request)

        assertEquals(trace, response.traceContext)
        val duplicate = exchange(dispatcher, request)
        assertError(duplicate, ErrorCode.ERROR_CODE_CONFLICT, "request_id")
    }

    @Test
    fun `cancel reports completed unknown and noncancellable requests truthfully`() {
        val ledger = AndroidControlV1RequestLedger()
        assertTrue(ledger.begin("active-read"))
        assertEquals(
            CancelDisposition.CANCEL_DISPOSITION_NOT_CANCELLABLE,
            ledger.cancelDisposition("active-read"),
        )
        ledger.complete("active-read")
        assertEquals(
            CancelDisposition.CANCEL_DISPOSITION_ALREADY_COMPLETED,
            ledger.cancelDisposition("active-read"),
        )

        val dispatcher = dispatcher()
        completeNegotiation(dispatcher, "cancel-negotiate")
        val targetResponse = exchange(
            dispatcher,
            executeEnvelope(
                "completed-read",
                ExecuteRequest.newBuilder()
                    .setLoadUiPreferences(LoadUiPreferencesRequest.getDefaultInstance())
                    .build(),
            ),
        )
        assertNotNull(targetResponse)
        val completedCancel = cancel(dispatcher, "cancel-completed", "active-read")
        assertEquals(CancelDisposition.CANCEL_DISPOSITION_NOT_FOUND, completedCancel.disposition)
        val actualCompleted = cancel(dispatcher, "cancel-completed-real", "completed-read")
        assertEquals(CancelDisposition.CANCEL_DISPOSITION_ALREADY_COMPLETED, actualCompleted.disposition)
        val unknownCancel = cancel(dispatcher, "cancel-unknown", "never-seen")
        assertEquals(CancelDisposition.CANCEL_DISPOSITION_NOT_FOUND, unknownCancel.disposition)
        assertTrue(
            listOf(completedCancel, actualCompleted, unknownCancel).none {
                it.disposition == CancelDisposition.CANCEL_DISPOSITION_ACCEPTED
            },
        )
    }

    @Test
    fun `typed runtime projection keeps unavailable monitor absent`() {
        val status = AndroidControlV1ReadMapper.tunnelStatus(
            tunnelStatusFixture(
                runtime = tunnelRuntimeFixture(
                    hostRuntimeActive = false,
                    ingressActive = false,
                    controlEndpointActive = false,
                    monitor = null,
                ),
            ),
        )

        assertEquals(
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED,
            status.lifecycle.state,
        )
        assertFalse(status.runtime.hasMonitor())
        assertTrue(status.runtime.hasHostRuntimeActive())
        assertFalse(status.runtime.hostRuntimeActive)
    }

    @Test
    fun `artifact apply projection preserves presence and retry semantics`() {
        val target = testCoreStateVersion(19)
        val owner = artifactOwner(target)
        val notRequired = AndroidControlV1ReadMapper.tunnelStatus(
            tunnelStatusFixture(
                durable = tunnelControlStateFixture(
                    phase = AndroidTunnelSessionPhase.Active,
                    runtimeApply = AndroidRuntimeApplyOutcome(
                        state = AndroidRuntimeApplyState.NotRequired,
                        targetCoreStateVersion = target,
                        appliedCoreStateVersion = null,
                        error = "",
                    ),
                    artifactPhase = AndroidTunnelArtifactLifecyclePhase.Stable,
                    desired = owner,
                ),
            ),
        ).lifecycle.artifactApply
        assertEquals(
            TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_NOT_REQUIRED,
            notRequired.state,
        )
        assertTrue(notRequired.hasRecoveryRequired())
        assertFalse(notRequired.recoveryRequired)
        assertFalse(notRequired.hasDesiredArtifact())

        val pending = AndroidControlV1ReadMapper.tunnelStatus(
            tunnelStatusFixture(
                durable = tunnelControlStateFixture(
                    phase = AndroidTunnelSessionPhase.Active,
                    runtimeApply = AndroidRuntimeApplyOutcome.pending(
                        target,
                        error = "temporary native apply failure",
                    ),
                    artifactPhase = AndroidTunnelArtifactLifecyclePhase.Applying,
                    desired = owner,
                ),
            ),
        ).lifecycle.artifactApply
        assertEquals(
            TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_PENDING,
            pending.state,
        )
        assertTrue(pending.hasFailure())
        assertTrue(pending.failure.retryable)
        assertEquals("temporary native apply failure", pending.failure.message)

        val failed = AndroidControlV1ReadMapper.tunnelStatus(
            tunnelStatusFixture(
                durable = tunnelControlStateFixture(
                    phase = AndroidTunnelSessionPhase.Active,
                    runtimeApply = AndroidRuntimeApplyOutcome.failed(
                        targetCoreStateVersion = target,
                        appliedCoreStateVersion = null,
                        error = "native apply proof diverged",
                        recoveryRequired = true,
                    ),
                    artifactPhase = AndroidTunnelArtifactLifecyclePhase.Failed,
                    desired = owner,
                ),
            ),
        ).lifecycle.artifactApply
        assertEquals(
            TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_FAILED,
            failed.state,
        )
        assertTrue(failed.hasRecoveryRequired())
        assertTrue(failed.recoveryRequired)
        assertFalse(failed.failure.retryable)
    }

    @Test
    fun `corrupt tunnel status carries exact snapshot evidence and no session cursor`() {
        val digest = "c".repeat(64)
        val status = AndroidControlV1ReadMapper.tunnelStatus(
            tunnelStatusFixture(
                durable = tunnelControlStateFixture(
                    corrupt = AndroidCorruptTunnelSnapshot(digest, 17L),
                ),
            ),
        )

        assertEquals(
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_FAILED,
            status.lifecycle.state,
        )
        assertFalse(status.lifecycle.session.hasSession())
        assertTrue(status.lifecycle.session.hasCorrupt())
        assertEquals(digest, status.lifecycle.session.corrupt.sha256)
        assertEquals(17L, status.lifecycle.session.corrupt.sizeBytes)
        assertTrue(status.lifecycle.artifactApply.hasRecoveryRequired())
        assertFalse(status.lifecycle.artifactApply.recoveryRequired)
    }

    @Test
    fun `provider failures and oversized responses become bounded structured errors`() {
        val invalidProvider = dispatcher(
            providers(
                uiPreferences = {
                    mapOf("language" to "zh", "smart_routing" to "not-a-boolean")
                },
            ),
        )
        completeNegotiation(invalidProvider, "invalid-provider-negotiate")
        val invalid = exchange(
            invalidProvider,
            executeEnvelope(
                "provider-invalid",
                ExecuteRequest.newBuilder()
                    .setLoadUiPreferences(LoadUiPreferencesRequest.getDefaultInstance())
                    .build(),
            ),
        )
        assertError(invalid, ErrorCode.ERROR_CODE_INTERNAL, "smart_routing")

        val huge = "x".repeat(AndroidControlV1Dispatcher.MAX_RESPONSE_BYTES)
        val oversizedProvider = dispatcher(
            providers(tunnelStatus = AndroidTunnelStatusProvider { tunnelStatusSnapshot(huge) }),
        )
        completeNegotiation(oversizedProvider, "oversized-provider-negotiate")
        val oversized = exchange(
            oversizedProvider,
            executeEnvelope("response-too-large", tunnelExecute()),
        )
        assertEquals(ResponseEnvelope.ResponseCase.ERROR, oversized.responseCase)
        assertEquals(ErrorCode.ERROR_CODE_INTERNAL, oversized.error.code)
        assertTrue(oversized.toByteArray().size < AndroidControlV1Dispatcher.MAX_RESPONSE_BYTES)
    }

    private fun cancel(
        dispatcher: AndroidControlV1Dispatcher,
        requestID: String,
        targetRequestID: String,
    ): app.netpilot.contract.v1.CancelResponse {
        val request = envelope(requestID)
            .setDeadlineUnixMs(now + 5_000)
            .setCancel(CancelRequest.newBuilder().setTargetRequestId(targetRequestID))
            .build()
        return exchange(dispatcher, request).cancel
    }

    private fun dispatcher(
        providers: AndroidControlV1ReadProviders = providers(),
        observer: AndroidControlV1Observer? = null,
    ): AndroidControlV1Dispatcher =
        AndroidControlV1Dispatcher(
            providers = providers,
            hostInfo = AndroidControlV1HostInfo(
                platformVersion = "android-test",
                coreVersion = "core-test",
                diagnosticSchemaVersion = 11,
            ),
            nowMs = { now },
            observer = observer ?: object : AndroidControlV1Observer {},
        )

    private fun completeNegotiation(
        dispatcher: AndroidControlV1Dispatcher,
        requestID: String,
    ) {
        val response = exchange(
            dispatcher,
            envelope(requestID)
                .setDeadlineUnixMs(now + 5_000)
                .setNegotiate(
                    app.netpilot.contract.v1.NegotiateRequest.newBuilder()
                        .addSupportedProtocolVersions(1)
                        .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                        .setClientName("netpilot-flutter")
                        .setClientVersion("0.1.0")
                        .setPlatform(Platform.PLATFORM_ANDROID)
                        .addAllRequestedOperations(
                            listOf(
                                Operation.OPERATION_IMPORT_PROFILE,
                                Operation.OPERATION_SAVE_PROFILE,
                                Operation.OPERATION_LIST_PROFILES,
                                Operation.OPERATION_GET_PROFILE_CONTENT,
                                Operation.OPERATION_ACTIVATE_PROFILE,
                                Operation.OPERATION_RENAME_PROFILE,
                                Operation.OPERATION_DELETE_PROFILE,
                                Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT,
                                Operation.OPERATION_QUERY_MUTATION,
                                Operation.OPERATION_LIST_MUTATIONS,
                                Operation.OPERATION_LOAD_UI_PREFERENCES,
                                Operation.OPERATION_GET_NOTIFICATION_PERMISSION_STATUS,
                                Operation.OPERATION_GET_TUNNEL_STATUS,
                                Operation.OPERATION_GET_HOST_DIAGNOSTICS,
                            ),
                        ),
                )
                .build(),
        )
        assertEquals(ResponseEnvelope.ResponseCase.NEGOTIATE, response.responseCase)
    }

    private fun providers(
        uiPreferences: AndroidUiPreferencesProvider = AndroidUiPreferencesProvider { preferencesMap() },
        notification: AndroidNotificationPermissionStatusProvider = AndroidNotificationPermissionStatusProvider {
            mapOf(
                "granted" to false,
                "required" to true,
                "requested" to false,
                "permanently_denied" to true,
            )
        },
        tunnelStatus: AndroidTunnelStatusProvider =
            AndroidTunnelStatusProvider { tunnelStatusSnapshot() },
        hostDiagnostics: AndroidHostDiagnosticsProvider? =
            AndroidHostDiagnosticsProvider { hostDiagnosticsSnapshot() },
        coreRuntimeOperations: AndroidControlV1CoreRuntimeOperations = TestCoreOperations(),
    ): AndroidControlV1ReadProviders =
        AndroidControlV1ReadProviders(
            uiPreferences = uiPreferences,
            notificationPermission = notification,
            tunnelStatus = tunnelStatus,
            hostDiagnostics = hostDiagnostics,
            coreRuntimeOperations = coreRuntimeOperations,
        )

    private fun hostQueryRef(): MutationRef {
        val created = now - 1_000
        val expires = now + 60_000
        return MutationRef.newBuilder()
            .setLogicalId("m1:$created:$expires:${"b".repeat(32)}")
            .setOperation(Operation.OPERATION_UPDATE_UI_PREFERENCES)
            .setPayloadFingerprint("sha256:${"a".repeat(64)}")
            .setCreatedUnixMs(created)
            .setExpiresUnixMs(expires)
            .build()
    }

    private fun preferencesMap(): Map<String, Any?> =
        mapOf(
            "language" to "zh-CN",
            "smart_routing" to false,
            "generation" to 7L,
        )

    private fun tunnelStatusSnapshot(eventDetail: String = "VPN running"): AndroidTunnelStatusSnapshot {
        val coreVersion = testCoreStateVersion(17)
        val cursor = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("a".repeat(64), 9L),
            revision = 2L,
            updatedUnixMs = now - 100L,
        )
        val owner = artifactOwner(coreVersion, cursor)
        val durable = tunnelControlStateFixture(
            hostLineage = "h1:${"c".repeat(32)}",
            hostGeneration = 23L,
            phase = AndroidTunnelSessionPhase.Active,
            profileID = "profile-1",
            clashPort = 39_100,
            runtimeApply = AndroidRuntimeApplyOutcome.applied(coreVersion),
            sessionRef = cursor.ref,
            sessionRevision = cursor.revision,
            sessionUpdatedUnixMs = cursor.updatedUnixMs,
            artifactPhase = AndroidTunnelArtifactLifecyclePhase.Stable,
            applied = owner,
        )
        val monitor = AndroidRuntimeMonitorSnapshot(
            connectionState = AndroidRuntimeMonitorConnectionState.Connected,
            eventCount = 12L,
            observationReports = 0L,
            observationsReported = 0L,
            metricReports = 0L,
            metricSamplesReported = 0L,
            successfulMetricSamplesSkipped = 0L,
            skippedEventCount = 0L,
            probeQueued = 0L,
            probeRun = 0L,
            snapshotStages = 0L,
            reportFailures = 0L,
            lastError = "",
            pendingEventBatches = 0L,
            droppedEventBatches = 0L,
        )
        return tunnelStatusFixture(
            durable = durable,
            runtime = tunnelRuntimeFixture(
                hostRuntimeActive = true,
                ingressActive = true,
                controlEndpointActive = true,
                nativeOwnerConfirmed = true,
                controlHost = "127.0.0.1",
                controlPort = 39_100,
                monitor = monitor,
                events = listOf(
                    AndroidVpnRuntimeEvent(
                        kind = AndroidVpnRuntimeEventKind.LifecycleChanged,
                        observedUnixMs = now,
                        lifecycle = AndroidVpnLifecycleStatus.Running,
                        detail = eventDetail,
                    ),
                ),
                observedUnixMs = now,
                activeSinceUnixMs = now - 1_200L,
                activeElapsedMs = 1_200L,
            ),
        )
    }

    private fun artifactOwner(
        stateVersion: AndroidCoreStateVersion,
        cursor: AndroidTunnelSessionCursor = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("d".repeat(64), 1L),
            revision = 1L,
            updatedUnixMs = now - 100L,
        ),
    ): AndroidTunnelArtifactOwner = AndroidTunnelArtifactOwner(
        sessionCursor = cursor,
        artifact = AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity("b".repeat(64), 2L),
            provenance = AndroidTunnelArtifactProvenance(stateVersion, smartRouting = true),
        ),
    )

    private fun hostDiagnosticsSnapshot(): app.netpilot.contract.v1.HostDiagnosticsSnapshot =
        app.netpilot.contract.v1.HostDiagnosticsSnapshot.newBuilder()
            .setObservedUnixMs(now)
            .setApp(
                app.netpilot.contract.v1.HostApplicationDiagnostics.newBuilder()
                    .setApplicationId("app.netpilot.android")
                    .setVersionName("0.1.0")
                    .setVersionCode(1L),
            )
            .setAndroid(
                app.netpilot.contract.v1.AndroidHostDiagnostics.newBuilder()
                    .addRecentApplicationExits(
                        app.netpilot.contract.v1.AndroidApplicationExitInfo.newBuilder()
                            .setReason("low_memory")
                            .setReasonCode(3)
                            .setTimestampUnixMs(now - 3_000L)
                            .setImportance(100)
                            .setStatus(0)
                            .setPssKb(2_048L)
                            .setRssKb(4_096L)
                            .setDescription("low memory"),
                    ),
            )
            .build()

    private fun tunnelExecute(): ExecuteRequest =
        ExecuteRequest.newBuilder()
            .setGetTunnelStatus(TunnelStatusRequest.getDefaultInstance())
            .build()

    private fun executeEnvelope(requestID: String, execute: ExecuteRequest): RequestEnvelope =
        attachProfileContentLease(
            envelope(requestID)
            .setDeadlineUnixMs(now + 5_000)
                .setExecute(execute),
            execute,
        )
            .build()

    private fun mutationEnvelope(
        requestID: String,
        execute: ExecuteRequest,
        logicalKey: String = requestID,
    ): RequestEnvelope =
        attachProfileContentLease(
            envelope(requestID)
            .setDeadlineUnixMs(now + 5_000)
            .setMutationRef(mutationRef(execute, logicalKey))
                .setExecute(execute),
            execute,
        )
            .build()

    private fun mutationRef(execute: ExecuteRequest, logicalKey: String): MutationRef {
        val (created, expires, random) = mutationIdentities.getOrPut(logicalKey) {
            val created = now
            val expires = created + 30L * 24 * 60 * 60 * 1_000
            val random = sha256(logicalKey.toByteArray()).take(32).let { value ->
                if (value == "0".repeat(32)) "1" + value.drop(1) else value
            }
            Triple(created, expires, random)
        }
        val operation = when (execute.operationCase) {
            ExecuteRequest.OperationCase.SAVE_PROFILE -> Operation.OPERATION_SAVE_PROFILE
            ExecuteRequest.OperationCase.ACTIVATE_PROFILE -> Operation.OPERATION_ACTIVATE_PROFILE
            ExecuteRequest.OperationCase.RENAME_PROFILE -> Operation.OPERATION_RENAME_PROFILE
            ExecuteRequest.OperationCase.DELETE_PROFILE -> Operation.OPERATION_DELETE_PROFILE
            else -> error("not a mutation")
        }
        return MutationRef.newBuilder()
            .setLogicalId("m1:$created:$expires:$random")
            .setOperation(operation)
            .setPayloadFingerprint(
                AndroidControlV1MutationCanonicalizer.canonicalize(execute).fingerprint,
            )
            .setCreatedUnixMs(created)
            .setExpiresUnixMs(expires)
            .build()
    }

    private fun sha256(value: ByteArray): String =
        MessageDigest.getInstance("SHA-256")
            .digest(value)
            .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private fun profileContentDescriptor(
        content: String = "rules: []",
    ): ProfileContentDescriptor {
        val bytes = content.toByteArray(Charsets.UTF_8)
        return try {
            ProfileContentDescriptor.newBuilder()
                .setContentSizeBytes(bytes.size.toLong())
                .setContentSha256("sha256:${sha256(bytes)}")
                .build()
        } finally {
            bytes.fill(0)
        }
    }

    private fun profileContentLease(
        descriptor: ProfileContentDescriptor,
    ): ProfileContentLease =
        ProfileContentLease.newBuilder()
            .setOpaqueToken(
                "pc1:$now:${now + 30L * 60L * 1_000L}:${"7".repeat(32)}",
            )
            .setDescriptor(descriptor)
            .setCreatedUnixMs(now)
            .setExpiresUnixMs(now + 30L * 60L * 1_000L)
            .build()

    private fun attachProfileContentLease(
        builder: RequestEnvelope.Builder,
        execute: ExecuteRequest,
    ): RequestEnvelope.Builder {
        val descriptor = when (execute.operationCase) {
            ExecuteRequest.OperationCase.IMPORT_PROFILE ->
                execute.importProfile.takeIf { it.hasContentDescriptor() }?.contentDescriptor
            ExecuteRequest.OperationCase.SAVE_PROFILE ->
                execute.saveProfile.takeIf { it.hasContentDescriptor() }?.contentDescriptor
            else -> null
        }
        if (descriptor != null) {
            builder.profileContentLease = profileContentLease(descriptor)
        }
        return builder
    }

    private fun envelope(requestID: String): RequestEnvelope.Builder =
        RequestEnvelope.newBuilder()
            .setProtocolVersion(1)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId(requestID)

    private fun exchange(
        dispatcher: AndroidControlV1Dispatcher,
        request: RequestEnvelope,
    ): ResponseEnvelope = ResponseEnvelope.parseFrom(dispatcher.exchange(request.toByteArray()))

    private fun assertError(
        response: ResponseEnvelope,
        code: ErrorCode,
        field: String,
    ) {
        assertEquals(ResponseEnvelope.ResponseCase.ERROR, response.responseCase)
        assertEquals(code, response.error.code)
        assertTrue(response.error.message.isNotBlank())
        assertTrue(response.error.fieldViolationsList.any { it.field == field })
    }
}

private object TestCoreProfileResponses {
    val profile: Profile
        get() = Profile.newBuilder()
            .setId("profile-1")
            .setSourceName("profile.yaml")
            .setConfigHash("source-hash")
            .setEngine("mihomo")
            .setContentSizeBytes(9L)
            .setContentSha256(
                "sha256:00eb8a0ecfecb77c25d7e28890b0a2d479966fd1b88274af09fd5c70b7fc0f71",
            )
            .build()

    val summary: ProfileSummary
        get() = ProfileSummary.newBuilder()
            .setId(profile.id)
            .setSourceName(profile.sourceName)
            .setEngine(profile.engine)
            .setConfigHash(profile.configHash)
            .setImportedUnixSeconds(1L)
            .setUpdatedUnixSeconds(1L)
            .setNodeCount(profile.nodesCount)
            .setProxyGroupCount(profile.proxyGroupsCount)
            .setRuleCount(profile.rulesCount)
            .setWarningCount(profile.warningsCount)
            .setActive(true)
            .setContentSizeBytes(profile.contentSizeBytes)
            .setContentSha256(profile.contentSha256)
            .build()

    val list: ListProfilesResponse
        get() = ListProfilesResponse.newBuilder()
            .setActiveProfileId("profile-1")
            .addProfiles(summary)
            .setStateVersion(testCoreStateVersionProto(1))
            .build()

    fun importProfile(request: ImportProfileRequest): ImportProfileResponse =
        ImportProfileResponse.newBuilder().setProfile(profile).build()

    fun listProfiles(request: ListProfilesRequest): ListProfilesResponse = list
}

private object TestCoreMutationResponses {
    fun execute(ref: MutationRef, request: ExecuteRequest): ExecuteResponse {
        val receipt = MutationReceipt.newBuilder()
            .setRef(ref)
            .setState(MutationState.MUTATION_STATE_COMMITTED)
            .setStateVersion(testCoreStateVersionProto(6))
            .setTerminalUnixMs(ref.createdUnixMs + 1)
            .build()
        val response = app.netpilot.contract.v1.ExecuteResponse.newBuilder()
        when (request.operationCase) {
            ExecuteRequest.OperationCase.SAVE_PROFILE -> response.saveProfile =
                SaveProfileResponse.newBuilder()
                    .setProfileId("profile-1")
                    .setMutation(receipt)
                    .build()
            ExecuteRequest.OperationCase.ACTIVATE_PROFILE -> response.activateProfile =
                ActivateProfileResponse.newBuilder()
                    .setProfileId(request.activateProfile.profileId)
                    .setMutation(receipt)
                    .build()
            ExecuteRequest.OperationCase.RENAME_PROFILE -> response.renameProfile =
                RenameProfileResponse.newBuilder()
                    .setProfileId(request.renameProfile.profileId)
                    .setMutation(receipt)
                    .build()
            ExecuteRequest.OperationCase.DELETE_PROFILE -> response.deleteProfile =
                DeleteProfileResponse.newBuilder()
                    .setProfileId(request.deleteProfile.profileId)
                    .setMutation(receipt)
                    .build()
            else -> error("unsupported test mutation")
        }
        return response.build()
    }

    fun query(request: QueryMutationRequest): QueryMutationResponse =
        QueryMutationResponse.newBuilder()
            .setReceipt(
                MutationReceipt.newBuilder()
                    .setRef(request.ref)
                    .setState(MutationState.MUTATION_STATE_NOT_FOUND),
            )
            .build()

    fun list(request: ListMutationsRequest): ListMutationsResponse =
        ListMutationsResponse.newBuilder()
            .setDedupeFloorUnixMs(1)
            .setSnapshotVersion(testCoreStateVersionProto(1))
            .setSnapshotUnixMs(1)
            .build()
}

internal class TestCoreOperations(
    private val port: (RequestEnvelope) -> ExecuteResponse = ::testCoreOperationResponse,
) : AndroidControlV1CoreRuntimeOperations {
    override fun execute(request: RequestEnvelope): ExecuteResponse = port(request)
}

private fun testCoreOperationResponse(request: RequestEnvelope): ExecuteResponse {
    val execute = request.execute
    val response = ExecuteResponse.newBuilder()
    when (execute.operationCase) {
        ExecuteRequest.OperationCase.IMPORT_PROFILE ->
            response.importProfile = TestCoreProfileResponses.importProfile(execute.importProfile)
        ExecuteRequest.OperationCase.LIST_PROFILES ->
            response.listProfiles = TestCoreProfileResponses.listProfiles(execute.listProfiles)
        ExecuteRequest.OperationCase.QUERY_MUTATION ->
            response.queryMutation = TestCoreMutationResponses.query(execute.queryMutation)
        ExecuteRequest.OperationCase.LIST_MUTATIONS ->
            response.listMutations = TestCoreMutationResponses.list(execute.listMutations)
        ExecuteRequest.OperationCase.SAVE_PROFILE,
        ExecuteRequest.OperationCase.ACTIVATE_PROFILE,
        ExecuteRequest.OperationCase.RENAME_PROFILE,
        ExecuteRequest.OperationCase.DELETE_PROFILE,
        -> return TestCoreMutationResponses.execute(request.mutationRef, execute)
        else -> error("unsupported test Core operation ${execute.operationCase}")
    }
    return response.build()
}

private class RecordingCoreMutationPort(
    private val afterCall: (Int) -> Unit = {},
) {
    private val fingerprints = mutableMapOf<String, String>()
    var calls: Int = 0
        private set
    var businessEffects: Int = 0
        private set

    fun execute(envelope: RequestEnvelope): ExecuteResponse {
        val ref = envelope.mutationRef
        val request = envelope.execute
        calls += 1
        val previous = fingerprints.putIfAbsent(ref.logicalId, ref.payloadFingerprint)
        if (previous != null && previous != ref.payloadFingerprint) {
            throw AndroidControlV1OperationException(
                code = ErrorCode.ERROR_CODE_CONFLICT,
                origin = app.netpilot.contract.v1.ErrorOrigin.ERROR_ORIGIN_CORE,
                message = "logical mutation is bound to different durable content",
                violations = listOf(
                    app.netpilot.contract.v1.FieldViolation.newBuilder()
                        .setField("mutation_ref")
                        .setDescription("logical mutation is bound to different durable content")
                        .build(),
                ),
            )
        }
        if (previous == null) {
            businessEffects += 1
        }
        val response = TestCoreMutationResponses.execute(ref, request)
        afterCall(calls)
        return response
    }
}

package app.netpilot.android

import app.netpilot.contract.v1.ApplyTunnelPreferencesRequest
import app.netpilot.contract.v1.CorruptTunnelSnapshot
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.EnsureNotificationPermissionRequest
import app.netpilot.contract.v1.EnsureNotificationPermissionResponse
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.FieldViolation
import app.netpilot.contract.v1.ExportDiagnosticsRequest
import app.netpilot.contract.v1.ExportDiagnosticsResponse
import app.netpilot.contract.v1.HostCommandPhase
import app.netpilot.contract.v1.HostCommandReceipt
import app.netpilot.contract.v1.HostSnapshotRequest
import app.netpilot.contract.v1.HostSnapshotResponse
import app.netpilot.contract.v1.HostStateVersion
import app.netpilot.contract.v1.ListHostCommandsRequest
import app.netpilot.contract.v1.ListHostCommandsResponse
import app.netpilot.contract.v1.LoadUiPreferencesRequest
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.MutationState
import app.netpilot.contract.v1.NegotiateRequest
import app.netpilot.contract.v1.NotificationPermissionStatusRequest
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.OpenSettingsRequest
import app.netpilot.contract.v1.OpenSettingsResponse
import app.netpilot.contract.v1.Platform
import app.netpilot.contract.v1.PickProfileFileRequest
import app.netpilot.contract.v1.PickProfileFileResponse
import app.netpilot.contract.v1.QueryHostCommandRequest
import app.netpilot.contract.v1.QueryHostCommandResponse
import app.netpilot.contract.v1.RecoverTunnelSessionRequest
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.ResponseEnvelope
import app.netpilot.contract.v1.SchemaMetadata
import app.netpilot.contract.v1.StartTunnelRequest
import app.netpilot.contract.v1.StopTunnelRequest
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelSessionExpectation
import app.netpilot.contract.v1.TunnelSessionRef
import app.netpilot.contract.v1.TunnelLifecycleState
import app.netpilot.contract.v1.TunnelStatusRequest
import app.netpilot.contract.v1.TunnelStopReason
import app.netpilot.contract.v1.UpdateUiPreferencesRequest
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidControlV1ProductionBindingsTest {
    @Test
    fun productionCompositionEnablesAndRoutesTypedActivityRequests() {
        val permissionCalls = AtomicInteger()
        val settingsCalls = AtomicInteger()
        val exportCalls = AtomicInteger()
        val pickerCalls = AtomicInteger()
        val operations = object : AndroidControlV1ActivityRequestOperations {
            override fun ensureNotificationPermission(
                request: EnsureNotificationPermissionRequest,
            ): EnsureNotificationPermissionResponse {
                permissionCalls.incrementAndGet()
                return EnsureNotificationPermissionResponse.getDefaultInstance()
            }

            override fun openPlatformSettings(request: OpenSettingsRequest): OpenSettingsResponse {
                settingsCalls.incrementAndGet()
                return OpenSettingsResponse.getDefaultInstance()
            }

            override fun exportDiagnostics(request: ExportDiagnosticsRequest): ExportDiagnosticsResponse {
                exportCalls.incrementAndGet()
                return ExportDiagnosticsResponse.getDefaultInstance()
            }

            override fun pickProfileFile(request: PickProfileFileRequest): PickProfileFileResponse {
                pickerCalls.incrementAndGet()
                return PickProfileFileResponse.getDefaultInstance()
            }
        }
        val bindings = fallbackBindings(operations)
        val negotiation = negotiate(bindings).negotiate

        assertTrue(negotiation.featuresList.contains("typed_activity_requests"))
        listOf(
            Operation.OPERATION_ENSURE_NOTIFICATION_PERMISSION,
            Operation.OPERATION_OPEN_APP_SETTINGS,
            Operation.OPERATION_EXPORT_DIAGNOSTICS,
            Operation.OPERATION_PICK_PROFILE_FILE,
        ).forEach { operation ->
            assertTrue(negotiation.operationsList.single { it.operation == operation }.enabled)
        }

        val permission = execute(
            bindings,
            "activity-permission",
            ExecuteRequest.newBuilder()
                .setEnsureNotificationPermission(
                    EnsureNotificationPermissionRequest.getDefaultInstance(),
                )
                .build(),
        )
        val settings = execute(
            bindings,
            "activity-settings",
            ExecuteRequest.newBuilder()
                .setOpenAppSettings(OpenSettingsRequest.getDefaultInstance())
                .build(),
        )
        val export = execute(
            bindings,
            "activity-export",
            ExecuteRequest.newBuilder()
                .setExportDiagnostics(ExportDiagnosticsRequest.getDefaultInstance())
                .build(),
        )
        val picker = execute(
            bindings,
            "activity-picker",
            ExecuteRequest.newBuilder()
                .setPickProfileFile(PickProfileFileRequest.getDefaultInstance())
                .build(),
        )

        assertTrue(permission.execute.hasEnsureNotificationPermission())
        assertTrue(settings.execute.hasOpenAppSettings())
        assertTrue(export.execute.hasExportDiagnostics())
        assertTrue(picker.execute.hasPickProfileFile())
        assertEquals(1, permissionCalls.get())
        assertEquals(1, settingsCalls.get())
        assertEquals(1, exportCalls.get())
        assertEquals(1, pickerCalls.get())
    }

    @Test
    fun deferredProductionBindingsPublishesOnlyCompleteGraphAndCachesSuccessfulRetry() {
        val factoryCalls = AtomicInteger()
        val deferred = AndroidControlV1DeferredProductionBindings {
            if (factoryCalls.incrementAndGet() == 1) error("bundle construction failed")
            fallbackBindings()
        }

        assertThrows(IllegalStateException::class.java) { deferred.load() }
        val recovered = deferred.load()

        assertSame(recovered, deferred.load())
        assertEquals(2, factoryCalls.get())
    }

    @Test
    fun productionCompositionFailsClosedForEveryPlatformStateCapabilityWithoutBundle() {
        val preferenceReads = AtomicInteger()
        val permissionReads = AtomicInteger()
        val tunnelReads = AtomicInteger()
        val bindings = AndroidControlV1ProductionBindings(
            uiTelemetrySink = testUiTelemetrySink(),
            loadUiPreferences = {
                preferenceReads.incrementAndGet()
                mapOf("language" to "en", "smart_routing" to false)
            },
            notificationPermissionStatus = {
                permissionReads.incrementAndGet()
                mapOf("granted" to true, "required" to true, "requested" to false)
            },
            tunnelStatus = {
                tunnelReads.incrementAndGet()
                tunnelStatusFixture(
                    durable = tunnelControlStateFixture(
                        phase = AndroidTunnelSessionPhase.Stopped,
                    ),
                )
            },
            coreRuntimeOperations = UnsupportedAndroidControlV1CoreRuntimeOperations,
            hostInfo = AndroidControlV1HostInfo("Android test", "core-test", 11),
        )
        val negotiation = negotiate(bindings).negotiate
        assertTrue(negotiation.featuresList.contains("typed_ui_telemetry"))
        listOf(
            Operation.OPERATION_REPORT_UI_HEARTBEAT,
            Operation.OPERATION_REPORT_UI_SESSION_END,
        ).forEach { operation ->
            assertTrue(negotiation.operationsList.single { it.operation == operation }.enabled)
        }
        PLATFORM_STATE_OPERATIONS.forEach { operation ->
            assertFalse(
                negotiation.operationsList.single { it.operation == operation }.enabled,
            )
        }
        assertFalse(negotiation.featuresList.contains(DURABLE_PLATFORM_STATE_FEATURE))

        val preferences = execute(
            bindings,
            "prefs-1",
            ExecuteRequest.newBuilder()
                .setLoadUiPreferences(LoadUiPreferencesRequest.getDefaultInstance())
                .build(),
        ).execute.loadUiPreferences.preferences
        val permission = execute(
            bindings,
            "permission-1",
            ExecuteRequest.newBuilder()
                .setGetNotificationPermissionStatus(
                    NotificationPermissionStatusRequest.getDefaultInstance(),
                )
                .build(),
        ).execute.getNotificationPermissionStatus
        val tunnel = execute(
            bindings,
            "tunnel-1",
            ExecuteRequest.newBuilder()
                .setGetTunnelStatus(TunnelStatusRequest.getDefaultInstance())
                .build(),
        ).execute.getTunnelStatus
        val hostQuery = execute(
            bindings,
            "host-query-1",
            ExecuteRequest.newBuilder()
                .setQueryHostCommand(
                    QueryHostCommandRequest.newBuilder().setRef(hostRef()),
                )
                .build(),
        )
        val hostList = execute(
            bindings,
            "host-list-1",
            ExecuteRequest.newBuilder()
                .setListHostCommands(ListHostCommandsRequest.getDefaultInstance())
                .build(),
        )

        assertEquals("en", preferences.languageTag)
        assertEquals(false, preferences.smartRouting)
        assertTrue(permission.granted)
        assertEquals(
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED,
            tunnel.lifecycle.state,
        )
        assertEquals(1, preferenceReads.get())
        assertEquals(1, permissionReads.get())
        assertEquals(1, tunnelReads.get())
        assertEquals(ErrorCode.ERROR_CODE_UNSUPPORTED_OPERATION, hostQuery.error.code)
        assertEquals(ErrorCode.ERROR_CODE_UNSUPPORTED_OPERATION, hostList.error.code)
        assertEquals(ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST, hostQuery.error.origin)
        assertEquals(ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST, hostList.error.origin)

        platformMutationRequests().forEachIndexed { index, (_, request) ->
            val response = execute(
                bindings = bindings,
                requestID = "host-mutation-disabled-$index",
                execute = request,
                mutationRef = hostRef(request, index),
            )
            assertEquals(ResponseEnvelope.ResponseCase.ERROR, response.responseCase)
            assertEquals(ErrorCode.ERROR_CODE_UNSUPPORTED_OPERATION, response.error.code)
            assertEquals(ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST, response.error.origin)
        }
    }

    @Test
    fun productionCompositionEnablesAndRoutesTheCompletePlatformStateBundle() {
        val authority = stoppedAuthority()
        val mutationCalls = mutableListOf<ExecuteRequest.OperationCase>()
        val queryCalls = mutableListOf<QueryHostCommandRequest>()
        val listCalls = mutableListOf<ListHostCommandsRequest>()
        val mutationOperations = AndroidControlV1PlatformHostMutationOperations { request ->
            if (request.requestId == ERROR_REQUEST_ID) {
                throw AndroidControlV1OperationException(
                    code = ErrorCode.ERROR_CODE_CONFLICT,
                    origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                    message = "test platform-state conflict",
                    retryable = true,
                    violations = listOf(
                        FieldViolation.newBuilder()
                            .setField("execute.update_ui_preferences.expected_generation")
                            .setDescription("test authority advanced")
                            .build(),
                    ),
                )
            }
            mutationCalls += request.execute.operationCase
            AndroidControlV1HostMutationResponseMapper.response(
                execute = request.execute,
                status = AndroidTunnelStatusSnapshot(
                    durable = authority.controlStateSnapshot(),
                    runtime = tunnelRuntimeFixture(),
                ),
                command = commandReceipt(request.mutationRef),
                evidenceID = null,
            )
        }
        val sampleRef = hostRef(platformMutationRequests().first().second, 40)
        val snapshotCalls = AtomicInteger()
        val queries = object : AndroidControlV1HostCommandQueries {
            override fun query(request: QueryHostCommandRequest): QueryHostCommandResponse {
                queryCalls += request
                return QueryHostCommandResponse.newBuilder()
                    .setCommand(commandReceipt(request.ref))
                    .build()
            }

            override fun list(request: ListHostCommandsRequest): ListHostCommandsResponse {
                listCalls += request
                return ListHostCommandsResponse.newBuilder()
                    .addCommands(commandReceipt(sampleRef))
                    .setDedupeFloorUnixMs(1)
                    .setSnapshotVersion(hostVersion())
                    .setSnapshotUnixMs(System.currentTimeMillis())
                    .build()
            }
        }
        val bundle = AndroidControlV1PlatformStateProviderBundle(
            reads = repositoryReads(authority),
            mutations = mutationOperations,
            queries = queries,
            snapshot = AndroidControlV1HostSnapshotProvider {
                snapshotCalls.incrementAndGet()
                HostSnapshotResponse.getDefaultInstance()
            },
        )
        val notificationReads = AtomicInteger()
        val bindings = AndroidControlV1ProductionBindings(
            uiTelemetrySink = testUiTelemetrySink(),
            notificationPermissionStatus = {
                notificationReads.incrementAndGet()
                mapOf("granted" to true, "required" to true, "requested" to true)
            },
            coreRuntimeOperations = UnsupportedAndroidControlV1CoreRuntimeOperations,
            hostInfo = AndroidControlV1HostInfo("Android test", "core-test", 11),
            platformState = bundle,
        )

        val negotiation = negotiate(bindings).negotiate
        PLATFORM_STATE_OPERATIONS.forEach { operation ->
            assertTrue(negotiation.operationsList.single { it.operation == operation }.enabled)
        }
        assertTrue(negotiation.featuresList.contains(DURABLE_PLATFORM_STATE_FEATURE))

        val requests = platformMutationRequests()
        requests.forEachIndexed { index, (_, request) ->
            val response = execute(
                bindings = bindings,
                requestID = "host-mutation-enabled-$index",
                execute = request,
                mutationRef = hostRef(request, index),
            )
            assertTypedHostMutationResponse(request, response)
        }
        assertEquals(requests.map { it.second.operationCase }, mutationCalls)

        val failedRequest = requests.first().second
        val failed = execute(
            bindings = bindings,
            requestID = ERROR_REQUEST_ID,
            execute = failedRequest,
            mutationRef = hostRef(failedRequest, 99),
        )
        assertEquals(ResponseEnvelope.ResponseCase.ERROR, failed.responseCase)
        assertEquals(ErrorCode.ERROR_CODE_CONFLICT, failed.error.code)
        assertEquals(ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST, failed.error.origin)
        assertTrue(failed.error.retryable)
        assertEquals(
            "execute.update_ui_preferences.expected_generation",
            failed.error.fieldViolationsList.single().field,
        )

        val queryRequest = QueryHostCommandRequest.newBuilder().setRef(sampleRef).build()
        val listRequest = ListHostCommandsRequest.newBuilder().setPageSize(17).build()
        val query = execute(
            bindings,
            "host-query-enabled",
            ExecuteRequest.newBuilder().setQueryHostCommand(queryRequest).build(),
        )
        val list = execute(
            bindings,
            "host-list-enabled",
            ExecuteRequest.newBuilder().setListHostCommands(listRequest).build(),
        )
        assertTrue(query.execute.hasQueryHostCommand())
        assertEquals(sampleRef, query.execute.queryHostCommand.command.ref)
        assertTrue(list.execute.hasListHostCommands())
        assertEquals(1, list.execute.listHostCommands.commandsCount)
        assertEquals(listOf(queryRequest), queryCalls)
        assertEquals(listOf(listRequest), listCalls)
        val snapshot = execute(
            bindings,
            "host-snapshot-enabled",
            ExecuteRequest.newBuilder()
                .setGetHostSnapshot(HostSnapshotRequest.getDefaultInstance())
                .build(),
        )
        assertTrue(snapshot.execute.hasGetHostSnapshot())
        assertEquals(1, snapshotCalls.get())

        val preferences = execute(
            bindings,
            "authority-preferences",
            ExecuteRequest.newBuilder()
                .setLoadUiPreferences(LoadUiPreferencesRequest.getDefaultInstance())
                .build(),
        ).execute.loadUiPreferences.preferences
        val tunnel = execute(
            bindings,
            "authority-tunnel",
            ExecuteRequest.newBuilder()
                .setGetTunnelStatus(TunnelStatusRequest.getDefaultInstance())
                .build(),
        ).execute.getTunnelStatus
        val notification = execute(
            bindings,
            "legacy-notification",
            ExecuteRequest.newBuilder()
                .setGetNotificationPermissionStatus(
                    NotificationPermissionStatusRequest.getDefaultInstance(),
                )
                .build(),
        ).execute.getNotificationPermissionStatus
        assertEquals("zh-CN", preferences.languageTag)
        assertTrue(preferences.smartRouting)
        assertEquals(7L, preferences.generation)
        assertEquals(
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED,
            tunnel.lifecycle.state,
        )
        assertEquals(HOST_VERSION.lineage, tunnel.lifecycle.hostStateVersion.lineage)
        assertEquals(HOST_VERSION.generation, tunnel.lifecycle.hostStateVersion.generation)
        assertTrue(notification.granted)
        assertEquals(1, notificationReads.get())
    }

    @Test
    fun platformStateBundleRejectsUnsupportedPartialProviders() {
        val reads = repositoryReads(stoppedAuthority())
        val mutations = AndroidControlV1PlatformHostMutationOperations {
            ExecuteResponse.getDefaultInstance()
        }
        val queries = object : AndroidControlV1HostCommandQueries {
            override fun query(request: QueryHostCommandRequest): QueryHostCommandResponse =
                QueryHostCommandResponse.getDefaultInstance()

            override fun list(request: ListHostCommandsRequest): ListHostCommandsResponse =
                ListHostCommandsResponse.getDefaultInstance()
        }
        val snapshot = AndroidControlV1HostSnapshotProvider {
            HostSnapshotResponse.getDefaultInstance()
        }

        assertThrows(IllegalArgumentException::class.java) {
            AndroidControlV1PlatformStateProviderBundle(
                reads = reads,
                mutations = UnsupportedAndroidControlV1PlatformHostMutationOperations,
                queries = queries,
                snapshot = snapshot,
            )
        }
        assertThrows(IllegalArgumentException::class.java) {
            AndroidControlV1PlatformStateProviderBundle(
                reads = reads,
                mutations = mutations,
                queries = UnsupportedAndroidControlV1HostCommandQueries,
                snapshot = snapshot,
            )
        }
        assertThrows(IllegalArgumentException::class.java) {
            AndroidControlV1PlatformStateProviderBundle(
                reads = reads,
                mutations = mutations,
                queries = queries,
                snapshot = UnsupportedAndroidControlV1HostSnapshotProvider,
            )
        }
    }

    @Test
    fun productionCompositionFailsClosedWhenHostQueryRuntimeIsUnavailable() {
        val bindings = AndroidControlV1ProductionBindings(
            uiTelemetrySink = testUiTelemetrySink(),
            loadUiPreferences = { mapOf("language" to "en", "smart_routing" to false) },
            notificationPermissionStatus = {
                mapOf("granted" to true, "required" to true, "requested" to false)
            },
            tunnelStatus = { tunnelStatusFixture() },
            coreRuntimeOperations = UnsupportedAndroidControlV1CoreRuntimeOperations,
            hostInfo = AndroidControlV1HostInfo("Android test", "core-test", 11),
        )
        negotiate(bindings)

        val response = execute(
            bindings,
            "host-query-unavailable",
            ExecuteRequest.newBuilder()
                .setQueryHostCommand(QueryHostCommandRequest.newBuilder().setRef(hostRef()))
                .build(),
        )

        assertEquals(ResponseEnvelope.ResponseCase.ERROR, response.responseCase)
        assertEquals(ErrorCode.ERROR_CODE_UNSUPPORTED_OPERATION, response.error.code)
    }

    private fun negotiate(bindings: AndroidControlV1ProductionBindings): ResponseEnvelope {
        val response = ResponseEnvelope.parseFrom(
            bindings.dispatcher.exchange(
                envelope("negotiate-1").setNegotiate(
                    NegotiateRequest.newBuilder()
                        .addSupportedProtocolVersions(1)
                        .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                        .setClientName("flutter-test")
                        .setClientVersion("1")
                        .setPlatform(Platform.PLATFORM_ANDROID)
                        .addAllRequestedOperations(
                            PLATFORM_STATE_OPERATIONS + listOf(
                                Operation.OPERATION_REPORT_UI_HEARTBEAT,
                                Operation.OPERATION_REPORT_UI_SESSION_END,
                                Operation.OPERATION_LOAD_UI_PREFERENCES,
                                Operation.OPERATION_GET_NOTIFICATION_PERMISSION_STATUS,
                                Operation.OPERATION_GET_TUNNEL_STATUS,
                                Operation.OPERATION_ENSURE_NOTIFICATION_PERMISSION,
                                Operation.OPERATION_OPEN_APP_SETTINGS,
                                Operation.OPERATION_EXPORT_DIAGNOSTICS,
                                Operation.OPERATION_PICK_PROFILE_FILE,
                            ),
                        ),
                ).build().toByteArray(),
            ),
        )
        assertEquals(ResponseEnvelope.ResponseCase.NEGOTIATE, response.responseCase)
        return response
    }

    private fun fallbackBindings(
        activityRequests: AndroidControlV1ActivityRequestOperations? = null,
    ): AndroidControlV1ProductionBindings =
        AndroidControlV1ProductionBindings(
            uiTelemetrySink = testUiTelemetrySink(),
            loadUiPreferences = { mapOf("language" to "en", "smart_routing" to false) },
            notificationPermissionStatus = {
                mapOf("granted" to true, "required" to true, "requested" to false)
            },
            tunnelStatus = { tunnelStatusFixture() },
            coreRuntimeOperations = UnsupportedAndroidControlV1CoreRuntimeOperations,
            activityRequestOperations = activityRequests,
            hostInfo = AndroidControlV1HostInfo("Android test", "core-test", 11),
        )

    private fun testUiTelemetrySink(): UiTelemetrySink = object : UiTelemetrySink {
        override fun submitHeartbeat(request: UiHeartbeatRequest): UiTelemetryReceipt =
            UiTelemetryReceipt(request.sessionID, request.sequence, UiTelemetryDisposition.Accepted)

        override fun submitSessionEnd(request: UiSessionEndRequest): UiTelemetryReceipt =
            UiTelemetryReceipt(request.sessionID, request.lastSequence, UiTelemetryDisposition.Ended)
    }

    private fun execute(
        bindings: AndroidControlV1ProductionBindings,
        requestID: String,
        execute: ExecuteRequest,
        mutationRef: MutationRef? = null,
    ): ResponseEnvelope = ResponseEnvelope.parseFrom(
        bindings.dispatcher.exchange(
            envelope(requestID)
                .also { builder -> mutationRef?.let(builder::setMutationRef) }
                .setExecute(execute)
                .build()
                .toByteArray(),
        ),
    )

    private fun envelope(requestID: String): RequestEnvelope.Builder =
        RequestEnvelope.newBuilder()
            .setProtocolVersion(1)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId(requestID)
            .setDeadlineUnixMs(System.currentTimeMillis() + 5_000)

    private fun hostRef(): MutationRef = hostRef(platformMutationRequests().first().second, 70)

    private fun hostRef(execute: ExecuteRequest, index: Int): MutationRef {
        val created = System.currentTimeMillis() - 1_000
        val expires = created + 60_000
        return MutationRef.newBuilder()
            .setLogicalId(
                "m1:$created:$expires:${(index + 1).toString(16).padStart(32, '1')}",
            )
            .setOperation(execute.operationCase.hostOperation())
            .setPayloadFingerprint(
                AndroidControlV1HostCommandCanonicalizer.canonicalize(execute).fingerprint,
            )
            .setCreatedUnixMs(created)
            .setExpiresUnixMs(expires)
            .build()
    }

    private fun platformMutationRequests(): List<Pair<Operation, ExecuteRequest>> {
        val expectedTunnel = TunnelSessionExpectation.newBuilder()
            .setSession(sessionCursor())
            .build()
        return listOf(
            Operation.OPERATION_UPDATE_UI_PREFERENCES to ExecuteRequest.newBuilder()
                .setUpdateUiPreferences(
                    UpdateUiPreferencesRequest.newBuilder()
                        .setExpectedGeneration(7)
                        .setLanguageTag("en-US")
                        .setExpectedHostStateVersion(hostVersion()),
                )
                .build(),
            Operation.OPERATION_APPLY_TUNNEL_PREFERENCES to ExecuteRequest.newBuilder()
                .setApplyTunnelPreferences(
                    ApplyTunnelPreferencesRequest.newBuilder()
                        .setExpectedPreferencesGeneration(7)
                        .setSmartRouting(false)
                        .setExpectedTunnel(expectedTunnel)
                        .setExpectedHostStateVersion(hostVersion()),
                )
                .build(),
            Operation.OPERATION_START_TUNNEL to ExecuteRequest.newBuilder()
                .setStartTunnel(
                    StartTunnelRequest.newBuilder()
                        .setProfileId("profile-1")
                        .setSmartRouting(true)
                        .setExpectedTunnel(expectedTunnel)
                        .setExpectedHostStateVersion(hostVersion()),
                )
                .build(),
            Operation.OPERATION_STOP_TUNNEL to ExecuteRequest.newBuilder()
                .setStopTunnel(
                    StopTunnelRequest.newBuilder()
                        .setExpectedTunnel(sessionCursor())
                        .setReason(TunnelStopReason.TUNNEL_STOP_REASON_USER)
                        .setExpectedHostStateVersion(hostVersion()),
                )
                .build(),
            Operation.OPERATION_RECOVER_TUNNEL_SESSION to ExecuteRequest.newBuilder()
                .setRecoverTunnelSession(
                    RecoverTunnelSessionRequest.newBuilder()
                        .setExpectedCorruptSnapshot(
                            CorruptTunnelSnapshot.newBuilder()
                                .setSha256("e".repeat(64))
                                .setSizeBytes(1),
                        ),
                )
                .build(),
        )
    }

    private fun ExecuteRequest.OperationCase.hostOperation(): Operation = when (this) {
        ExecuteRequest.OperationCase.UPDATE_UI_PREFERENCES ->
            Operation.OPERATION_UPDATE_UI_PREFERENCES
        ExecuteRequest.OperationCase.APPLY_TUNNEL_PREFERENCES ->
            Operation.OPERATION_APPLY_TUNNEL_PREFERENCES
        ExecuteRequest.OperationCase.START_TUNNEL -> Operation.OPERATION_START_TUNNEL
        ExecuteRequest.OperationCase.STOP_TUNNEL -> Operation.OPERATION_STOP_TUNNEL
        ExecuteRequest.OperationCase.RECOVER_TUNNEL_SESSION ->
            Operation.OPERATION_RECOVER_TUNNEL_SESSION
        else -> error("not a platform Host mutation")
    }

    private fun assertTypedHostMutationResponse(
        request: ExecuteRequest,
        response: ResponseEnvelope,
    ) {
        assertEquals(ResponseEnvelope.ResponseCase.EXECUTE, response.responseCase)
        when (request.operationCase) {
            ExecuteRequest.OperationCase.UPDATE_UI_PREFERENCES ->
                assertTrue(response.execute.hasUpdateUiPreferences())
            ExecuteRequest.OperationCase.APPLY_TUNNEL_PREFERENCES ->
                assertTrue(response.execute.hasApplyTunnelPreferences())
            ExecuteRequest.OperationCase.START_TUNNEL ->
                assertTrue(response.execute.hasStartTunnel())
            ExecuteRequest.OperationCase.STOP_TUNNEL ->
                assertTrue(response.execute.hasStopTunnel())
            ExecuteRequest.OperationCase.RECOVER_TUNNEL_SESSION ->
                assertTrue(response.execute.hasRecoverTunnelSession())
            else -> error("not a platform Host mutation")
        }
    }

    private fun commandReceipt(ref: MutationRef): HostCommandReceipt =
        HostCommandReceipt.newBuilder()
            .setRef(ref)
            .setState(MutationState.MUTATION_STATE_COMMITTED)
            .setPhase(HostCommandPhase.HOST_COMMAND_PHASE_SETTLED)
            .setUpdatedUnixMs(System.currentTimeMillis())
            .setTerminalUnixMs(System.currentTimeMillis())
            .setHostStateVersion(hostVersion())
            .build()

    private fun repositoryReads(
        authority: AndroidPlatformStateAuthority,
    ): AndroidRepositoryControlV1PlatformStateReadProviders =
        AndroidRepositoryControlV1PlatformStateReadProviders(
            repository = AndroidPlatformStateRepository(ReadOnlyStore(authority)),
            runtimeTunnelStatus = { tunnelRuntimeFixture(hostRuntimeActive = true) },
            nativeRuntimeConfirmed = { false },
        )

    private fun stoppedAuthority(): AndroidPlatformStateAuthority {
        val cursor = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("1".repeat(64), 1),
            revision = 1,
            updatedUnixMs = System.currentTimeMillis() - 2_000,
        )
        return AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = HOST_VERSION,
                commands = emptyMap(),
                effectHistories = emptyMap(),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStopped(cursor),
                tunnelPhase = AndroidTunnelSessionPhase.Stopped,
                dedupeFloorUnixMs = 1,
            ),
            tunnelSession = AndroidTunnelSession(
                phase = AndroidTunnelSessionPhase.Stopped,
                ref = cursor.ref,
                revision = cursor.revision,
                config = null,
                configHash = null,
                profileID = null,
                smartRouting = null,
                clashPort = null,
                updatedAt = cursor.updatedUnixMs,
            ),
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", true, 7),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 1,
        )
    }

    private fun hostVersion(): HostStateVersion = HostStateVersion.newBuilder()
        .setLineage(HOST_VERSION.lineage)
        .setGeneration(HOST_VERSION.generation)
        .build()

    private fun sessionCursor(): TunnelSessionCursor = TunnelSessionCursor.newBuilder()
        .setRef(
            TunnelSessionRef.newBuilder()
                .setOpaqueId("1".repeat(64))
                .setGeneration(1),
        )
        .setRevision(1)
        .setUpdatedUnixMs(System.currentTimeMillis() - 2_000)
        .build()

    private class ReadOnlyStore(
        private val authority: AndroidPlatformStateAuthority,
    ) : AndroidPlatformStateStore {
        override fun load(): AndroidPlatformStateAuthority = authority

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult = error("read-only test Store")

        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult = error("read-only test Store")

        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? = null

        override fun commitPermissionResult(
            expectedHostStateVersion: AndroidHostStateVersion,
            requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef,
            expectedRequestedUnixMs: Long,
            granted: Boolean,
        ): AndroidPlatformPermissionResultCommitResult = error("read-only test Store")

        override fun close() = Unit
    }

    private companion object {
        const val DURABLE_PLATFORM_STATE_FEATURE = "durable_platform_state"
        const val ERROR_REQUEST_ID = "host-mutation-error"
        val HOST_VERSION = AndroidHostStateVersion("h1:${"5".repeat(32)}", 4)
        val PLATFORM_STATE_OPERATIONS = listOf(
            Operation.OPERATION_UPDATE_UI_PREFERENCES,
            Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
            Operation.OPERATION_START_TUNNEL,
            Operation.OPERATION_STOP_TUNNEL,
            Operation.OPERATION_RECOVER_TUNNEL_SESSION,
            Operation.OPERATION_QUERY_HOST_COMMAND,
            Operation.OPERATION_LIST_HOST_COMMANDS,
            Operation.OPERATION_GET_HOST_SNAPSHOT,
        )
    }
}

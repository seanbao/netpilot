package app.netpilot.android

import app.netpilot.contract.v1.ActivityRequestRef as ContractActivityRequestRef
import app.netpilot.contract.v1.BeginEnsureNotificationPermissionRequest
import app.netpilot.contract.v1.BeginOpenSettingsRequest
import app.netpilot.contract.v1.BeginPickProfileFileRequest
import app.netpilot.contract.v1.EnsureNotificationPermissionRequest
import app.netpilot.contract.v1.EnsureNotificationPermissionResponse
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.OpenSettingsRequest
import app.netpilot.contract.v1.OpenSettingsResponse
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.PickProfileFileRequest
import app.netpilot.contract.v1.PickProfileFileResponse
import app.netpilot.contract.v1.QueryActivityRequest
import app.netpilot.contract.v1.SettingsDestination
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Assert.assertThrows
import org.junit.Test

class AndroidControlV1ActivityRequestOperationsTest {
    @Test
    fun `OP207 canonical fixture begin maps exact strong ref to broker`() {
        val port = RecordingBrokerPort()
        val operations = AndroidTypedControlV1ActivityRequestOperations(port)
        val ref = ref(
            payload = AndroidActivityRequestPayload.EnsureNotificationPermission,
            operation = AndroidActivityRequestOperation.EnsureNotificationPermission,
            index = 2071,
            fingerprint = EMPTY_OBJECT_FINGERPRINT,
        )

        val response = operations.ensureNotificationPermission(permissionBegin(ref))

        assertEquals(ref.toDomain(), port.begun.single().ref)
        assertEquals(
            AndroidActivityRequestPayload.EnsureNotificationPermission,
            port.begun.single().payload,
        )
        assertEquals(ref.logicalId, response.receipt.ref.logicalId)
        assertEquals(
            app.netpilot.contract.v1.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING,
            response.receipt.state,
        )
        assertEquals(EnsureNotificationPermissionResponse.OutcomeCase.OUTCOME_NOT_SET, response.outcomeCase)
    }

    @Test
    fun `OP208 canonical fixture fingerprint and destination map exactly`() {
        val port = RecordingBrokerPort()
        val operations = AndroidTypedControlV1ActivityRequestOperations(port)
        val payload = AndroidActivityRequestPayload.OpenPlatformSettings(
            AndroidActivityBrokerSettingsDestination.BatteryOptimization,
        )
        val ref = ref(
            payload = payload,
            operation = AndroidActivityRequestOperation.OpenPlatformSettings,
            index = 2081,
            fingerprint = SETTINGS_FIXTURE_FINGERPRINT,
        )
        port.nextBegin = AndroidActivityRequestBeginResult.Accepted(
            pending(ref).copy(settingsActivity = settingsStatus(resumed = false)),
        )

        operations.openPlatformSettings(
            settingsBegin(ref, SettingsDestination.SETTINGS_DESTINATION_BATTERY_OPTIMIZATION),
        )

        assertEquals(SETTINGS_FIXTURE_FINGERPRINT, port.begun.single().ref.payloadFingerprint)
        assertEquals(payload, port.begun.single().payload)
    }

    @Test
    fun `OP207 maps pending completed cancelled expired and failed receipts`() {
        val payload = AndroidActivityRequestPayload.EnsureNotificationPermission
        val ref = ref(payload, AndroidActivityRequestOperation.EnsureNotificationPermission, 1)
        val port = RecordingBrokerPort()
        val operations = AndroidTypedControlV1ActivityRequestOperations(port)
        val request = permissionBegin(ref)

        port.nextBegin = AndroidActivityRequestBeginResult.Accepted(pending(ref))
        assertEquals(
            EnsureNotificationPermissionResponse.OutcomeCase.OUTCOME_NOT_SET,
            operations.ensureNotificationPermission(request).outcomeCase,
        )

        port.nextBegin = AndroidActivityRequestBeginResult.Accepted(
            terminal(
                ref,
                AndroidActivityRequestState.Completed,
                AndroidActivityRequestTerminalOutcome.NotificationPermission(
                    AndroidNotificationPermissionActivityResult(
                        granted = false,
                        required = true,
                        requested = true,
                        permanentlyDenied = true,
                    ),
                ),
            ),
        )
        val completed = operations.ensureNotificationPermission(request)
        assertEquals(EnsureNotificationPermissionResponse.OutcomeCase.COMPLETED, completed.outcomeCase)
        assertTrue(completed.completed.permanentlyDenied)

        port.nextBegin = AndroidActivityRequestBeginResult.Accepted(
            terminal(
                ref,
                AndroidActivityRequestState.Cancelled,
                AndroidActivityRequestTerminalOutcome.Cancelled("user_cancelled"),
            ),
        )
        assertEquals(
            EnsureNotificationPermissionResponse.OutcomeCase.CANCELLED,
            operations.ensureNotificationPermission(request).outcomeCase,
        )

        port.nextBegin = AndroidActivityRequestBeginResult.Accepted(
            terminal(
                ref,
                AndroidActivityRequestState.Expired,
                AndroidActivityRequestTerminalOutcome.Expired(ref.expiresUnixMs),
            ),
        )
        val expired = operations.ensureNotificationPermission(request)
        assertEquals(EnsureNotificationPermissionResponse.OutcomeCase.EXPIRED, expired.outcomeCase)
        assertEquals(ref.expiresUnixMs, expired.expired.expiredUnixMs)

        port.nextBegin = AndroidActivityRequestBeginResult.Accepted(failed(ref))
        val failed = operations.ensureNotificationPermission(request)
        assertEquals(EnsureNotificationPermissionResponse.OutcomeCase.OUTCOME_NOT_SET, failed.outcomeCase)
        assertEquals(
            app.netpilot.contract.v1.ActivityRequestState.ACTIVITY_REQUEST_STATE_FAILED,
            failed.receipt.state,
        )
        assertEquals(ErrorCode.ERROR_CODE_UNAVAILABLE, failed.receipt.terminalError.code)
        assertEquals("ACTIVITY_LAUNCH_FAILED", failed.receipt.terminalError.metadataMap["broker_code"])
    }

    @Test
    fun `OP211 maps typed file failures to safe platform host terminal errors`() {
        val ref = ref(
            AndroidActivityRequestPayload.PickProfileFile,
            AndroidActivityRequestOperation.PickProfileFile,
            2111,
        )
        val port = RecordingBrokerPort()
        val operations = AndroidTypedControlV1ActivityRequestOperations(port)
        val begin = PickProfileFileRequest.newBuilder()
            .setBegin(BeginPickProfileFileRequest.newBuilder().setRef(ref))
            .build()
        val query = PickProfileFileRequest.newBuilder()
            .setQuery(QueryActivityRequest.newBuilder().setRef(ref))
            .build()
        val failures = listOf(
            AndroidActivityRequestFailure(
                code = "PROFILE_FILE_TOO_LARGE",
                message = "selected profile file exceeds 4194304 byte transfer limit",
                retryable = false,
            ) to ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            AndroidActivityRequestFailure(
                code = "PROFILE_FILE_SOURCE_INVALID",
                message = "selected profile file is invalid",
                retryable = false,
            ) to ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            AndroidActivityRequestFailure(
                code = "PROFILE_FILE_PERMISSION_DENIED",
                message = "Android denied read access to the selected profile file",
                retryable = true,
            ) to ErrorCode.ERROR_CODE_PERMISSION_DENIED,
            AndroidActivityRequestFailure(
                code = "PROFILE_FILE_READ_FAILED",
                message = "profile file document read failed",
                retryable = true,
            ) to ErrorCode.ERROR_CODE_UNAVAILABLE,
        )
        failures.forEach { (failure, code) ->
            val receipt = failed(ref).copy(terminalFailure = failure)
            port.nextBegin = AndroidActivityRequestBeginResult.Accepted(receipt)
            port.nextQuery = AndroidActivityRequestQueryResult.Found(receipt)

            val response = operations.pickProfileFile(begin)
            val replayed = operations.pickProfileFile(query)
            assertEquals(response, replayed)
            assertEquals(PickProfileFileResponse.OutcomeCase.OUTCOME_NOT_SET, response.outcomeCase)
            assertEquals(
                app.netpilot.contract.v1.ActivityRequestState.ACTIVITY_REQUEST_STATE_FAILED,
                response.receipt.state,
            )
            assertEquals(ref, response.receipt.ref)
            val error = response.receipt.terminalError
            assertEquals(code, error.code)
            assertEquals(app.netpilot.contract.v1.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST, error.origin)
            assertEquals(failure.message, error.message)
            assertEquals(failure.retryable, error.retryable)
            assertEquals(mapOf("broker_code" to failure.code), error.metadataMap)
            assertTrue(error.fieldViolationsList.isEmpty())
            assertFalse(error.message.contains("private-provider-detail"))
        }
    }

    @Test
    fun `OP208 maps pending fallback and completed launch resume proof`() {
        val payload = AndroidActivityRequestPayload.OpenPlatformSettings(
            AndroidActivityBrokerSettingsDestination.BatteryOptimization,
        )
        val ref = ref(payload, AndroidActivityRequestOperation.OpenPlatformSettings, 1)
        val port = RecordingBrokerPort()
        val operations = AndroidTypedControlV1ActivityRequestOperations(port)
        val request = settingsBegin(
            ref,
            SettingsDestination.SETTINGS_DESTINATION_BATTERY_OPTIMIZATION,
        )
        val pendingStatus = settingsStatus(resumed = false)
        port.nextBegin = AndroidActivityRequestBeginResult.Accepted(
            pending(ref).copy(settingsActivity = pendingStatus),
        )

        val pending = operations.openPlatformSettings(request)
        assertEquals(OpenSettingsResponse.OutcomeCase.OUTCOME_NOT_SET, pending.outcomeCase)
        assertTrue(pending.activity.requested)
        assertTrue(pending.activity.launched)
        assertEquals(
            SettingsDestination.SETTINGS_DESTINATION_BATTERY_OPTIMIZATION,
            pending.activity.requestedDestination,
        )
        assertEquals(
            SettingsDestination.SETTINGS_DESTINATION_APPLICATION_DETAILS,
            pending.activity.launchedDestination,
        )
        assertEquals(7, pending.activity.launchFence.activityGeneration)
        assertEquals(3, pending.activity.launchFence.resumeSequence)
        assertFalse(pending.activity.hasResumedFence())

        val completedStatus = pendingStatus.copy(
            resumedFence = AndroidActivityResumeFence(
                activityGeneration = 8,
                resumeSequence = 1,
            ),
        )
        port.nextBegin = AndroidActivityRequestBeginResult.Accepted(
            terminal(
                ref,
                AndroidActivityRequestState.Completed,
                AndroidActivityRequestTerminalOutcome.PlatformSettings(completedStatus),
            ).copy(settingsActivity = completedStatus),
        )
        val completed = operations.openPlatformSettings(request)
        assertEquals(OpenSettingsResponse.OutcomeCase.COMPLETED, completed.outcomeCase)
        assertEquals(1, completed.activity.resumedFence.resumeSequence)
        assertEquals(8, completed.activity.resumedFence.activityGeneration)
    }

    @Test
    fun `OP208 maps cancelled expired and failed terminal receipts`() {
        val payload = AndroidActivityRequestPayload.OpenPlatformSettings(
            AndroidActivityBrokerSettingsDestination.General,
        )
        val ref = ref(payload, AndroidActivityRequestOperation.OpenPlatformSettings, 8)
        val port = RecordingBrokerPort()
        val operations = AndroidTypedControlV1ActivityRequestOperations(port)
        val request = settingsBegin(ref, SettingsDestination.SETTINGS_DESTINATION_GENERAL)

        port.nextBegin = AndroidActivityRequestBeginResult.Accepted(
            terminal(
                ref,
                AndroidActivityRequestState.Cancelled,
                AndroidActivityRequestTerminalOutcome.Cancelled("user_cancelled"),
            ).copy(
                settingsActivity = settingsStatus(
                    resumed = false,
                    requested = AndroidActivityBrokerSettingsDestination.General,
                    launched = AndroidActivityBrokerSettingsDestination.General,
                ),
            ),
        )
        val cancelled = operations.openPlatformSettings(request)
        assertEquals(OpenSettingsResponse.OutcomeCase.CANCELLED, cancelled.outcomeCase)
        assertEquals("user_cancelled", cancelled.cancelled.reason)

        port.nextBegin = AndroidActivityRequestBeginResult.Accepted(
            terminal(
                ref,
                AndroidActivityRequestState.Expired,
                AndroidActivityRequestTerminalOutcome.Expired(ref.expiresUnixMs),
            ).copy(
                settingsActivity = settingsStatus(
                    resumed = false,
                    requested = AndroidActivityBrokerSettingsDestination.General,
                    launched = AndroidActivityBrokerSettingsDestination.General,
                ),
            ),
        )
        val expired = operations.openPlatformSettings(request)
        assertEquals(OpenSettingsResponse.OutcomeCase.EXPIRED, expired.outcomeCase)
        assertEquals(ref.expiresUnixMs, expired.expired.expiredUnixMs)

        port.nextBegin = AndroidActivityRequestBeginResult.Accepted(
            failed(ref).copy(settingsActivity = unlaunchedSettingsStatus()),
        )
        val failed = operations.openPlatformSettings(request)
        assertEquals(OpenSettingsResponse.OutcomeCase.OUTCOME_NOT_SET, failed.outcomeCase)
        assertEquals(
            app.netpilot.contract.v1.ActivityRequestState.ACTIVITY_REQUEST_STATE_FAILED,
            failed.receipt.state,
        )
        assertEquals(ErrorCode.ERROR_CODE_UNAVAILABLE, failed.receipt.terminalError.code)
    }

    @Test
    fun `receipt model rejects pending and non-expired terminals at the expiry boundary`() {
        val payload = AndroidActivityRequestPayload.EnsureNotificationPermission
        val ref = ref(payload, AndroidActivityRequestOperation.EnsureNotificationPermission, 99).toDomain()

        assertThrows(IllegalArgumentException::class.java) {
            AndroidActivityRequestReceipt(
                ref = ref,
                state = AndroidActivityRequestState.Pending,
                replayed = false,
                updatedUnixMs = ref.expiresUnixMs,
            )
        }
        assertThrows(IllegalArgumentException::class.java) {
            AndroidActivityRequestReceipt(
                ref = ref,
                state = AndroidActivityRequestState.Failed,
                replayed = false,
                updatedUnixMs = ref.expiresUnixMs,
                terminalUnixMs = ref.expiresUnixMs,
                terminalFailure = AndroidActivityRequestFailure(
                    code = "ACTIVITY_LAUNCH_FAILED",
                    message = "late failure",
                    retryable = false,
                ),
            )
        }
        assertThrows(IllegalArgumentException::class.java) {
            AndroidActivityRequestReceipt(
                ref = ref,
                state = AndroidActivityRequestState.Expired,
                replayed = false,
                updatedUnixMs = ref.expiresUnixMs,
                terminalUnixMs = ref.expiresUnixMs,
                terminalOutcome = AndroidActivityRequestTerminalOutcome.Expired(
                    ref.expiresUnixMs + 1,
                ),
            )
        }
    }

    @Test
    fun `same begin replays once while payload conflict and kind busy are explicit conflicts`() {
        val fixture = coreFixture()
        val permissionPayload = AndroidActivityRequestPayload.EnsureNotificationPermission
        val permissionRef = ref(
            permissionPayload,
            AndroidActivityRequestOperation.EnsureNotificationPermission,
            1,
        )
        val permissionRequest = permissionBegin(permissionRef)

        val first = fixture.operations.ensureNotificationPermission(permissionRequest)
        val replay = fixture.operations.ensureNotificationPermission(permissionRequest)
        assertFalse(first.receipt.replayed)
        assertTrue(replay.receipt.replayed)
        assertEquals(1, fixture.launcher.launches.size)

        val busyRef = ref(
            permissionPayload,
            AndroidActivityRequestOperation.EnsureNotificationPermission,
            2,
        )
        val busy = operationFailure {
            fixture.operations.ensureNotificationPermission(permissionBegin(busyRef))
        }
        assertEquals(ErrorCode.ERROR_CODE_CONFLICT, busy.code)
        assertTrue(busy.retryable)

        val settingsFixture = coreFixture()
        val battery = AndroidActivityRequestPayload.OpenPlatformSettings(
            AndroidActivityBrokerSettingsDestination.BatteryOptimization,
        )
        val general = AndroidActivityRequestPayload.OpenPlatformSettings(
            AndroidActivityBrokerSettingsDestination.General,
        )
        val firstSettingsRef = ref(
            battery,
            AndroidActivityRequestOperation.OpenPlatformSettings,
            3,
        )
        settingsFixture.operations.openPlatformSettings(
            settingsBegin(
                firstSettingsRef,
                SettingsDestination.SETTINGS_DESTINATION_BATTERY_OPTIMIZATION,
            ),
        )
        val reboundRef = ref(
            payload = general,
            operation = AndroidActivityRequestOperation.OpenPlatformSettings,
            index = 3,
            createdUnixMs = firstSettingsRef.createdUnixMs,
            expiresUnixMs = firstSettingsRef.expiresUnixMs,
        )
        val conflict = operationFailure {
            settingsFixture.operations.openPlatformSettings(
                settingsBegin(reboundRef, SettingsDestination.SETTINGS_DESTINATION_GENERAL),
            )
        }
        assertEquals(ErrorCode.ERROR_CODE_CONFLICT, conflict.code)
        assertFalse(conflict.retryable)
    }

    @Test
    fun `query not found is an explicit platform-host StructuredError`() {
        val fixture = coreFixture()
        val ref = ref(
            AndroidActivityRequestPayload.EnsureNotificationPermission,
            AndroidActivityRequestOperation.EnsureNotificationPermission,
            1,
        )

        val failure = operationFailure {
            fixture.operations.ensureNotificationPermission(permissionQuery(ref))
        }

        assertEquals(ErrorCode.ERROR_CODE_NOT_FOUND, failure.code)
        assertEquals(app.netpilot.contract.v1.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST, failure.origin)
    }

    @Test
    fun `permission response loss is recovered by query with the same terminal evidence`() {
        val fixture = coreFixture()
        val ref = ref(
            AndroidActivityRequestPayload.EnsureNotificationPermission,
            AndroidActivityRequestOperation.EnsureNotificationPermission,
            1,
        )
        fixture.operations.ensureNotificationPermission(permissionBegin(ref))
        fixture.clock.nowUnixMs += 10
        val callback = fixture.broker.onRequestPermissionsResult(
            fixture.launcher.launches.single().callbackFence,
            granted = true,
        )
        assertTrue(callback is AndroidActivityRequestCallbackResult.Applied)

        val firstQuery = fixture.operations.ensureNotificationPermission(permissionQuery(ref))
        val replayedQuery = fixture.operations.ensureNotificationPermission(permissionQuery(ref))

        assertEquals(EnsureNotificationPermissionResponse.OutcomeCase.COMPLETED, firstQuery.outcomeCase)
        assertEquals(firstQuery, replayedQuery)
        assertTrue(firstQuery.completed.granted)
        assertEquals(firstQuery.receipt.terminalUnixMs, replayedQuery.receipt.terminalUnixMs)
    }

    @Test
    fun `settings response loss preserves fallback and exact resume proof on query`() {
        val fixture = coreFixture(
            launcherOutcome = { request ->
                if (request.intent.kind == AndroidActivityRequestKind.PlatformSettings) {
                    AndroidActivityRequestLaunchOutcome.SettingsLaunched(
                        AndroidActivityBrokerSettingsDestination.ApplicationDetails,
                    )
                } else {
                    AndroidActivityRequestLaunchOutcome.Launched
                }
            },
        )
        val payload = AndroidActivityRequestPayload.OpenPlatformSettings(
            AndroidActivityBrokerSettingsDestination.BatteryOptimization,
        )
        val ref = ref(payload, AndroidActivityRequestOperation.OpenPlatformSettings, 1)
        val request = settingsBegin(
            ref,
            SettingsDestination.SETTINGS_DESTINATION_BATTERY_OPTIMIZATION,
        )
        val pending = fixture.operations.openPlatformSettings(request)
        assertEquals(3, pending.activity.launchFence.resumeSequence)
        fixture.clock.nowUnixMs += 10
        fixture.broker.onResume(AndroidActivityResumeFence(7, 4))

        val completed = fixture.operations.openPlatformSettings(settingsQuery(ref))
        val replayed = fixture.operations.openPlatformSettings(settingsQuery(ref))

        assertEquals(OpenSettingsResponse.OutcomeCase.COMPLETED, completed.outcomeCase)
        assertEquals(completed, replayed)
        assertEquals(
            SettingsDestination.SETTINGS_DESTINATION_APPLICATION_DETAILS,
            completed.activity.launchedDestination,
        )
        assertEquals(3, completed.activity.launchFence.resumeSequence)
        assertEquals(4, completed.activity.resumedFence.resumeSequence)
    }

    @Test
    fun `malformed strong refs TTL and payload fingerprint fail before broker invocation`() {
        val port = RecordingBrokerPort()
        val operations = AndroidTypedControlV1ActivityRequestOperations(port)
        val payload = AndroidActivityRequestPayload.EnsureNotificationPermission
        val valid = ref(payload, AndroidActivityRequestOperation.EnsureNotificationPermission, 1)

        val missing = operationFailure {
            operations.ensureNotificationPermission(
                EnsureNotificationPermissionRequest.getDefaultInstance(),
            )
        }
        assertEquals("ensure_notification_permission.action", missing.violations.single().field)

        val wrongOperation = operationFailure {
            operations.ensureNotificationPermission(
                permissionBegin(
                    valid.toBuilder()
                        .setOperation(Operation.OPERATION_OPEN_APP_SETTINGS)
                        .build(),
                ),
            )
        }
        assertEquals("ensure_notification_permission.begin.ref.operation", wrongOperation.violations.single().field)

        val zeroNonce = operationFailure {
            operations.ensureNotificationPermission(
                permissionBegin(
                    valid.toBuilder()
                        .setLogicalId(
                            "a1:207:${valid.createdUnixMs}:${valid.expiresUnixMs}:${"0".repeat(32)}",
                        )
                        .build(),
                ),
            )
        }
        assertEquals("ensure_notification_permission.begin.ref.logical_id", zeroNonce.violations.single().field)

        val overlong = operationFailure {
            val expires = valid.createdUnixMs + 120_001
            operations.ensureNotificationPermission(
                permissionBegin(
                    valid.toBuilder()
                        .setExpiresUnixMs(expires)
                        .setLogicalId(
                            "a1:207:${valid.createdUnixMs}:$expires:${"1".repeat(32)}",
                        )
                        .build(),
                ),
            )
        }
        assertEquals("ensure_notification_permission.begin.ref.expires_unix_ms", overlong.violations.single().field)

        val badFingerprint = operationFailure {
            operations.ensureNotificationPermission(
                permissionBegin(
                    valid.toBuilder()
                        .setPayloadFingerprint("sha256:${"f".repeat(64)}")
                        .build(),
                ),
            )
        }
        assertEquals(
            "ensure_notification_permission.begin.ref.payload_fingerprint",
            badFingerprint.violations.single().field,
        )
        assertTrue(port.begun.isEmpty())
    }

    @Test
    fun `settings rejects absent unspecified unknown destination and payload mismatch`() {
        val port = RecordingBrokerPort()
        val operations = AndroidTypedControlV1ActivityRequestOperations(port)
        val payload = AndroidActivityRequestPayload.OpenPlatformSettings(
            AndroidActivityBrokerSettingsDestination.General,
        )
        val ref = ref(payload, AndroidActivityRequestOperation.OpenPlatformSettings, 1)

        val absent = operationFailure {
            operations.openPlatformSettings(
                OpenSettingsRequest.newBuilder()
                    .setBegin(BeginOpenSettingsRequest.newBuilder().setRef(ref))
                    .build(),
            )
        }
        assertEquals("open_app_settings.begin.destination", absent.violations.single().field)

        val unspecified = operationFailure {
            operations.openPlatformSettings(
                settingsBegin(ref, SettingsDestination.SETTINGS_DESTINATION_UNSPECIFIED),
            )
        }
        assertEquals("open_app_settings.begin.destination", unspecified.violations.single().field)

        val unknown = operationFailure {
            operations.openPlatformSettings(
                OpenSettingsRequest.newBuilder()
                    .setBegin(
                        BeginOpenSettingsRequest.newBuilder()
                            .setRef(ref)
                            .setDestinationValue(99),
                    )
                    .build(),
            )
        }
        assertEquals("open_app_settings.begin.destination", unknown.violations.single().field)

        val payloadMismatch = operationFailure {
            operations.openPlatformSettings(
                settingsBegin(
                    ref,
                    SettingsDestination.SETTINGS_DESTINATION_APPLICATION_DETAILS,
                ),
            )
        }
        assertEquals(
            "open_app_settings.begin.ref.payload_fingerprint",
            payloadMismatch.violations.single().field,
        )
        assertTrue(port.begun.isEmpty())
    }

    @Test
    fun `mapper rejects a broker receipt rebound to another ref`() {
        val payload = AndroidActivityRequestPayload.EnsureNotificationPermission
        val requested = ref(payload, AndroidActivityRequestOperation.EnsureNotificationPermission, 1)
        val other = ref(payload, AndroidActivityRequestOperation.EnsureNotificationPermission, 2)
        val port = RecordingBrokerPort().apply {
            nextBegin = AndroidActivityRequestBeginResult.Accepted(pending(other))
        }
        val operations = AndroidTypedControlV1ActivityRequestOperations(port)

        val failure = assertThrows(AndroidControlV1ProviderDataException::class.java) {
            operations.ensureNotificationPermission(permissionBegin(requested))
        }

        assertEquals("activity_request.receipt.ref", failure.field)
    }

    @Test
    fun `OP208 fails closed when broker omits mandatory Activity status`() {
        val payload = AndroidActivityRequestPayload.OpenPlatformSettings(
            AndroidActivityBrokerSettingsDestination.General,
        )
        val ref = ref(payload, AndroidActivityRequestOperation.OpenPlatformSettings, 9)
        val port = RecordingBrokerPort().apply {
            nextBegin = AndroidActivityRequestBeginResult.Accepted(pending(ref))
        }
        val operations = AndroidTypedControlV1ActivityRequestOperations(port)

        val failure = assertThrows(AndroidControlV1ProviderDataException::class.java) {
            operations.openPlatformSettings(
                settingsBegin(ref, SettingsDestination.SETTINGS_DESTINATION_GENERAL),
            )
        }

        assertEquals("open_app_settings.activity", failure.field)
    }

    private inner class RecordingBrokerPort : AndroidControlV1ActivityRequestBrokerPort {
        val begun = mutableListOf<AndroidActivityRequestIntent>()
        val queried = mutableListOf<AndroidActivityRequestRef>()
        var nextBegin: AndroidActivityRequestBeginResult? = null
        var nextQuery: AndroidActivityRequestQueryResult = AndroidActivityRequestQueryResult.NotFound

        override fun begin(intent: AndroidActivityRequestIntent): AndroidActivityRequestBeginResult {
            begun += intent
            return nextBegin ?: AndroidActivityRequestBeginResult.Accepted(
                AndroidActivityRequestReceipt(
                    ref = intent.ref,
                    state = AndroidActivityRequestState.Pending,
                    replayed = false,
                    updatedUnixMs = intent.ref.createdUnixMs,
                ),
            )
        }

        override fun beginDiagnosticsExport(
            intent: AndroidActivityRequestIntent,
            firstChunk: AndroidActivityDiagnosticsExportChunk,
        ): AndroidActivityRequestBeginResult = begin(intent)

        override fun appendDiagnosticsExportChunk(
            ref: AndroidActivityRequestRef,
            chunk: AndroidActivityDiagnosticsExportChunk,
        ): AndroidActivityRequestQueryResult = query(ref)

        override fun query(ref: AndroidActivityRequestRef): AndroidActivityRequestQueryResult {
            queried += ref
            return nextQuery
        }
    }

    private data class CoreFixture(
        val clock: MutableClock,
        val launcher: RecordingLauncher,
        val broker: AndroidActivityRequestBroker,
        val operations: AndroidTypedControlV1ActivityRequestOperations,
    )

    private fun coreFixture(
        launcherOutcome: (AndroidActivityRequestLaunch) -> AndroidActivityRequestLaunchOutcome = { request ->
            when (val payload = request.intent.payload) {
                is AndroidActivityRequestPayload.OpenPlatformSettings ->
                    AndroidActivityRequestLaunchOutcome.SettingsLaunched(payload.destination)
                else -> AndroidActivityRequestLaunchOutcome.Launched
            }
        },
    ): CoreFixture {
        val clock = MutableClock(NOW)
        val launcher = RecordingLauncher(launcherOutcome)
        val broker = AndroidActivityRequestBroker(
            clock = clock,
            scheduler = AndroidActivityRequestScheduler { _, _ ->
                AndroidActivityRequestScheduledTask {}
            },
        )
        val attach = broker.attachActivity(7, 3, launcher)
        assertTrue(attach is AndroidActivityRequestAttachResult.Attached)
        return CoreFixture(
            clock = clock,
            launcher = launcher,
            broker = broker,
            operations = AndroidTypedControlV1ActivityRequestOperations(broker),
        )
    }

    private class MutableClock(
        var nowUnixMs: Long,
    ) : AndroidActivityRequestClock {
        override fun nowUnixMs(): Long = nowUnixMs
    }

    private class RecordingLauncher(
        private val outcome: (AndroidActivityRequestLaunch) -> AndroidActivityRequestLaunchOutcome,
    ) : AndroidActivityRequestLauncher {
        val launches = mutableListOf<AndroidActivityRequestLaunch>()

        override fun launch(request: AndroidActivityRequestLaunch): AndroidActivityRequestLaunchOutcome {
            launches += request
            return outcome(request)
        }
    }

    private fun permissionBegin(ref: ContractActivityRequestRef): EnsureNotificationPermissionRequest =
        EnsureNotificationPermissionRequest.newBuilder()
            .setBegin(BeginEnsureNotificationPermissionRequest.newBuilder().setRef(ref))
            .build()

    private fun permissionQuery(ref: ContractActivityRequestRef): EnsureNotificationPermissionRequest =
        EnsureNotificationPermissionRequest.newBuilder()
            .setQuery(QueryActivityRequest.newBuilder().setRef(ref))
            .build()

    private fun settingsBegin(
        ref: ContractActivityRequestRef,
        destination: SettingsDestination,
    ): OpenSettingsRequest = OpenSettingsRequest.newBuilder()
        .setBegin(
            BeginOpenSettingsRequest.newBuilder()
                .setRef(ref)
                .setDestination(destination),
        )
        .build()

    private fun settingsQuery(ref: ContractActivityRequestRef): OpenSettingsRequest =
        OpenSettingsRequest.newBuilder()
            .setQuery(QueryActivityRequest.newBuilder().setRef(ref))
            .build()

    private fun ref(
        payload: AndroidActivityRequestPayload,
        operation: AndroidActivityRequestOperation,
        index: Int,
        fingerprint: String = AndroidActivityRequestPayloadCanonicalizer.fingerprint(payload),
        createdUnixMs: Long = NOW,
        expiresUnixMs: Long = NOW + 90_000,
    ): ContractActivityRequestRef = ContractActivityRequestRef.newBuilder()
        .setLogicalId(
            "a1:${operation.number}:$createdUnixMs:$expiresUnixMs:" +
                index.toString(16).padStart(32, '0'),
        )
        .setOperation(operation.toContract())
        .setPayloadFingerprint(fingerprint)
        .setCreatedUnixMs(createdUnixMs)
        .setExpiresUnixMs(expiresUnixMs)
        .build()

    private fun AndroidActivityRequestOperation.toContract(): Operation = when (this) {
        AndroidActivityRequestOperation.EnsureNotificationPermission ->
            Operation.OPERATION_ENSURE_NOTIFICATION_PERMISSION
        AndroidActivityRequestOperation.OpenPlatformSettings -> Operation.OPERATION_OPEN_APP_SETTINGS
        AndroidActivityRequestOperation.ExportDiagnostics -> Operation.OPERATION_EXPORT_DIAGNOSTICS
        AndroidActivityRequestOperation.PickProfileFile -> Operation.OPERATION_PICK_PROFILE_FILE
    }

    private fun ContractActivityRequestRef.toDomain(): AndroidActivityRequestRef =
        AndroidActivityRequestRef(
            logicalID = logicalId,
            operation = when (operation) {
                Operation.OPERATION_ENSURE_NOTIFICATION_PERMISSION ->
                    AndroidActivityRequestOperation.EnsureNotificationPermission
                Operation.OPERATION_OPEN_APP_SETTINGS -> AndroidActivityRequestOperation.OpenPlatformSettings
                Operation.OPERATION_PICK_PROFILE_FILE -> AndroidActivityRequestOperation.PickProfileFile
                else -> error("test ref operation is not supported")
            },
            payloadFingerprint = payloadFingerprint,
            createdUnixMs = createdUnixMs,
            expiresUnixMs = expiresUnixMs,
        )

    private fun pending(ref: ContractActivityRequestRef): AndroidActivityRequestReceipt =
        AndroidActivityRequestReceipt(
            ref = ref.toDomain(),
            state = AndroidActivityRequestState.Pending,
            replayed = false,
            updatedUnixMs = ref.createdUnixMs,
        )

    private fun terminal(
        ref: ContractActivityRequestRef,
        state: AndroidActivityRequestState,
        outcome: AndroidActivityRequestTerminalOutcome,
    ): AndroidActivityRequestReceipt {
        val domainRef = ref.toDomain()
        val terminalAt = if (state == AndroidActivityRequestState.Expired) {
            domainRef.expiresUnixMs
        } else {
            domainRef.createdUnixMs + 10
        }
        return AndroidActivityRequestReceipt(
            ref = domainRef,
            state = state,
            replayed = false,
            updatedUnixMs = terminalAt,
            terminalUnixMs = terminalAt,
            terminalOutcome = outcome,
        )
    }

    private fun failed(ref: ContractActivityRequestRef): AndroidActivityRequestReceipt =
        AndroidActivityRequestReceipt(
            ref = ref.toDomain(),
            state = AndroidActivityRequestState.Failed,
            replayed = false,
            updatedUnixMs = ref.createdUnixMs + 10,
            terminalUnixMs = ref.createdUnixMs + 10,
            terminalFailure = AndroidActivityRequestFailure(
                code = "ACTIVITY_LAUNCH_FAILED",
                message = "settings launcher unavailable",
                retryable = true,
            ),
        )

    private fun settingsStatus(
        resumed: Boolean,
        requested: AndroidActivityBrokerSettingsDestination =
            AndroidActivityBrokerSettingsDestination.BatteryOptimization,
        launched: AndroidActivityBrokerSettingsDestination =
            AndroidActivityBrokerSettingsDestination.ApplicationDetails,
    ): AndroidSettingsActivityStatus =
        AndroidSettingsActivityStatus(
            requestedDestination = requested,
            launchedDestination = launched,
            requested = true,
            launched = true,
            launchFence = AndroidActivityResumeFence(7, 3),
            resumedFence = if (resumed) AndroidActivityResumeFence(7, 4) else null,
        )

    private fun unlaunchedSettingsStatus(): AndroidSettingsActivityStatus =
        AndroidSettingsActivityStatus(
            requestedDestination = AndroidActivityBrokerSettingsDestination.General,
            launchedDestination = null,
            requested = true,
            launched = false,
            launchFence = AndroidActivityResumeFence(7, 3),
        )

    private fun operationFailure(block: () -> Unit): AndroidControlV1OperationException =
        assertThrows(AndroidControlV1OperationException::class.java, block)

    private companion object {
        const val NOW = 1_735_689_600_000L
        const val EMPTY_OBJECT_FINGERPRINT =
            "sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a"
        const val SETTINGS_FIXTURE_FINGERPRINT =
            "sha256:5547219034f761a9042f8a3c7ca6f665ab1224a2263b9bef3bef9315bf5a397a"
    }
}

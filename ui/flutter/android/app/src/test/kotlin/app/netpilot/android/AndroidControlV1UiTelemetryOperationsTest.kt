package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.NegotiateRequest
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.Platform
import app.netpilot.contract.v1.ReportUiHeartbeatRequest
import app.netpilot.contract.v1.ReportUiSessionEndRequest
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.ResponseEnvelope
import app.netpilot.contract.v1.SchemaMetadata
import app.netpilot.contract.v1.TunnelLifecycleState
import app.netpilot.contract.v1.UiLifecycleState
import app.netpilot.contract.v1.UiPointerEventKind
import app.netpilot.contract.v1.UiTelemetryDisposition as UiTelemetryDispositionProto
import java.util.concurrent.CopyOnWriteArrayList
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidControlV1UiTelemetryOperationsTest {
    @Test
    fun strictHeartbeatMapperPreservesEveryTypedFieldAndDurableReceipt() {
        val sink = RecordingSink(heartbeatDisposition = UiTelemetryDisposition.Persisted)
        val operations = AndroidUiTelemetrySinkControlV1Operations(sink) { NOW }

        val response = operations.reportHeartbeat(heartbeat(sequence = 7))

        val request = sink.heartbeats.single()
        assertEquals("ui-session", request.sessionID)
        assertEquals(7, request.sequence)
        assertEquals(NOW, request.clientTimeMS)
        assertEquals(2, request.tabIndex)
        assertTrue(request.busy)
        assertEquals("runtime_refresh", request.busyPhase)
        assertTrue(request.runtimeRefreshInProgress)
        assertFalse(request.startupSelfTestInProgress)
        assertFalse(request.exportDiagnosticsInProgress)
        assertEquals("resumed", request.lifecycle)
        assertEquals("running", request.tunnelStatus)
        assertEquals(9, request.eventLoopLagMS)
        assertEquals(12, request.maxEventLoopLagMS)
        assertEquals(3, request.skippedCount)
        assertEquals(100, request.frameCount)
        assertEquals(4, request.frameSlowCount)
        assertEquals(1, request.frameFrozenCount)
        assertEquals(8, request.frameMaxBuildMS)
        assertEquals(9, request.frameMaxRasterMS)
        assertEquals(14, request.frameMaxTotalMS)
        assertEquals(NOW - 200, request.frameLastSlowAt)
        assertEquals(2, request.inputPointerDownCount)
        assertEquals(2, request.inputPointerUpCount)
        assertEquals(1, request.inputPointerCancelCount)
        assertEquals(NOW - 150, request.inputLastPointerDownAt)
        assertEquals(NOW - 100, request.inputLastPointerUpAt)
        assertEquals(NOW - 120, request.inputLastPointerCancelAt)
        assertEquals(NOW - 100, request.inputLastPointerAt)
        assertEquals("up", request.inputLastPointerKind)
        assertEquals("timer", request.reason)

        val receipt = response.receipt
        assertEquals("ui-session", receipt.sessionId)
        assertEquals(7, receipt.acceptedSequence)
        assertEquals(UiTelemetryDispositionProto.UI_TELEMETRY_DISPOSITION_PERSISTED, receipt.disposition)
        assertTrue(receipt.hasDurableSequence())
        assertEquals(7, receipt.durableSequence)
        assertFalse(receipt.hasEndedSequence())
        assertEquals(NOW, receipt.acceptedUnixMs)
    }

    @Test
    fun mapperRequiresPresenceAndRejectsOutOfRangeOrIncoherentFields() {
        val missing = assertThrows(AndroidControlV1OperationException::class.java) {
            AndroidControlV1UiTelemetryMapper.heartbeatRequest(
                heartbeat().toBuilder().clearReason().build(),
            )
        }
        assertEquals(ErrorCode.ERROR_CODE_INVALID_ARGUMENT, missing.code)
        assertEquals(ErrorOrigin.ERROR_ORIGIN_TRANSPORT, missing.origin)
        assertTrue(missing.violations.any { it.field == "report_ui_heartbeat.reason" })

        val bounds = assertThrows(AndroidControlV1OperationException::class.java) {
            AndroidControlV1UiTelemetryMapper.heartbeatRequest(
                heartbeat().toBuilder()
                    .setSessionId("x".repeat(129))
                    .setTabIndex(32)
                    .setEventLoopLagMs(13)
                    .setMaxEventLoopLagMs(12)
                    .setFrameSlowCount(101)
                    .setInputLastPointerUnixMs(NOW - 99)
                    .build(),
            )
        }
        assertTrue(bounds.violations.any { it.field == "report_ui_heartbeat.session_id" })
        assertTrue(bounds.violations.any { it.field == "report_ui_heartbeat.tab_index" })
        assertTrue(bounds.violations.any { it.field == "report_ui_heartbeat.max_event_loop_lag_ms" })
        assertTrue(bounds.violations.any { it.field == "report_ui_heartbeat.frame_slow_count" })
        assertTrue(bounds.violations.any { it.field == "report_ui_heartbeat.input_last_pointer_unix_ms" })

        val sessionEnd = assertThrows(AndroidControlV1OperationException::class.java) {
            AndroidControlV1UiTelemetryMapper.sessionEndRequest(
                sessionEnd(sequence = 0).toBuilder()
                    .setLifecycle(UiLifecycleState.UI_LIFECYCLE_STATE_UNSPECIFIED)
                    .build(),
            )
        }
        assertTrue(sessionEnd.violations.any { it.field == "report_ui_session_end.sequence" })
        assertTrue(sessionEnd.violations.any { it.field == "report_ui_session_end.lifecycle" })
    }

    @Test
    fun receiptMapperCoversEverySuccessfulDispositionAndMapsRejectionsToStructuredErrors() {
        val success = listOf(
            UiTelemetryDisposition.Accepted to UiTelemetryDispositionProto.UI_TELEMETRY_DISPOSITION_ACCEPTED,
            UiTelemetryDisposition.Coalesced to UiTelemetryDispositionProto.UI_TELEMETRY_DISPOSITION_COALESCED,
            UiTelemetryDisposition.Persisted to UiTelemetryDispositionProto.UI_TELEMETRY_DISPOSITION_PERSISTED,
            UiTelemetryDisposition.Ended to UiTelemetryDispositionProto.UI_TELEMETRY_DISPOSITION_ENDED,
            UiTelemetryDisposition.AlreadyEnded to UiTelemetryDispositionProto.UI_TELEMETRY_DISPOSITION_ALREADY_ENDED,
        )
        success.forEach { (source, expected) ->
            val mapped = AndroidControlV1UiTelemetryMapper.receipt(
                UiTelemetryReceipt("session", 9, source),
                "report_ui_heartbeat",
                NOW,
            )
            assertEquals(expected, mapped.disposition)
            assertEquals(source in setOf(
                UiTelemetryDisposition.Persisted,
                UiTelemetryDisposition.Ended,
                UiTelemetryDisposition.AlreadyEnded,
            ), mapped.hasDurableSequence())
            assertEquals(source in setOf(
                UiTelemetryDisposition.Ended,
                UiTelemetryDisposition.AlreadyEnded,
            ), mapped.hasEndedSequence())
        }

        val rejected = listOf(
            UiTelemetryDisposition.RejectedInvalid to ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            UiTelemetryDisposition.RejectedStaleSequence to ErrorCode.ERROR_CODE_CONFLICT,
            UiTelemetryDisposition.RejectedEnded to ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            UiTelemetryDisposition.RejectedStaleSession to ErrorCode.ERROR_CODE_CONFLICT,
            UiTelemetryDisposition.RejectedCapacity to ErrorCode.ERROR_CODE_UNAVAILABLE,
            UiTelemetryDisposition.RejectedClosed to ErrorCode.ERROR_CODE_UNAVAILABLE,
            UiTelemetryDisposition.Failed to ErrorCode.ERROR_CODE_PERSISTENCE_FAILED,
        )
        rejected.forEach { (source, expected) ->
            val error = assertThrows(AndroidControlV1OperationException::class.java) {
                AndroidControlV1UiTelemetryMapper.receipt(
                    UiTelemetryReceipt("session", 9, source, "rejected\nreason"),
                    "report_ui_heartbeat",
                    NOW,
                )
            }
            assertEquals(expected, error.code)
            assertEquals(ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST, error.origin)
            assertFalse(error.message.contains('\n'))
        }
    }

    @Test
    fun coalescingLaneEnforcesStrictSequenceAndDurableEndFenceThroughTypedProvider() {
        val delegate = RecordingSink(
            heartbeatDisposition = UiTelemetryDisposition.Persisted,
            sessionEndDisposition = UiTelemetryDisposition.Ended,
        )
        val lane = CoalescingUiTelemetrySink(delegate)
        try {
            val operations = AndroidUiTelemetrySinkControlV1Operations(lane) { NOW }
            val accepted = operations.reportHeartbeat(heartbeat(sequence = 1)).receipt
            assertEquals(UiTelemetryDispositionProto.UI_TELEMETRY_DISPOSITION_ACCEPTED, accepted.disposition)

            val stale = assertThrows(AndroidControlV1OperationException::class.java) {
                operations.reportHeartbeat(heartbeat(sequence = 1))
            }
            assertEquals(ErrorCode.ERROR_CODE_CONFLICT, stale.code)

            val ended = operations.reportSessionEnd(sessionEnd(sequence = 2)).receipt
            assertEquals(UiTelemetryDispositionProto.UI_TELEMETRY_DISPOSITION_ENDED, ended.disposition)
            assertEquals(2, ended.durableSequence)
            assertEquals(2, ended.endedSequence)

            val late = assertThrows(AndroidControlV1OperationException::class.java) {
                operations.reportHeartbeat(heartbeat(sequence = 3))
            }
            assertEquals(ErrorCode.ERROR_CODE_FAILED_PRECONDITION, late.code)

            val replay = operations.reportSessionEnd(sessionEnd(sequence = 2)).receipt
            assertEquals(
                UiTelemetryDispositionProto.UI_TELEMETRY_DISPOSITION_ALREADY_ENDED,
                replay.disposition,
            )
        } finally {
            lane.close()
        }
    }

    @Test
    fun negotiationIsTruthfulAndDispatcherRoutesProviderFailuresAsSanitizedStructuredErrors() {
        val disabled = dispatcher(uiTelemetry = null)
        val disabledNegotiation = negotiate(disabled, "disabled-negotiate")
        assertFalse(disabledNegotiation.negotiate.featuresList.contains("typed_ui_telemetry"))
        TELEMETRY_OPERATIONS.forEach { operation ->
            assertFalse(disabledNegotiation.negotiate.operationsList.single { it.operation == operation }.enabled)
        }
        val disabledExecute = exchange(disabled, executeEnvelope("disabled-execute", heartbeat()))
        assertEquals(ErrorCode.ERROR_CODE_UNSUPPORTED_OPERATION, disabledExecute.error.code)

        val recording = RecordingSink()
        val enabled = dispatcher(AndroidUiTelemetrySinkControlV1Operations(recording) { NOW })
        val enabledNegotiation = negotiate(enabled, "enabled-negotiate")
        assertTrue(enabledNegotiation.negotiate.featuresList.contains("typed_ui_telemetry"))
        TELEMETRY_OPERATIONS.forEach { operation ->
            val capability = enabledNegotiation.negotiate.operationsList.single { it.operation == operation }
            assertTrue(capability.enabled)
            assertFalse(capability.mutationRefRequired)
        }
        val routed = exchange(enabled, executeEnvelope("heartbeat-1", heartbeat()))
        assertEquals(ResponseEnvelope.ResponseCase.EXECUTE, routed.responseCase)
        assertTrue(routed.execute.hasReportUiHeartbeat())
        assertEquals(1, recording.heartbeats.size)

        val failure = dispatcher(
            AndroidUiTelemetrySinkControlV1Operations(
                object : UiTelemetrySink {
                    override fun submitHeartbeat(request: UiHeartbeatRequest): UiTelemetryReceipt =
                        error("provider secret")

                    override fun submitSessionEnd(request: UiSessionEndRequest): UiTelemetryReceipt =
                        error("provider secret")
                },
            ) { NOW },
        )
        negotiate(failure, "failure-negotiate")
        val failed = exchange(failure, executeEnvelope("failure-execute", heartbeat()))
        assertEquals(ResponseEnvelope.ResponseCase.ERROR, failed.responseCase)
        assertEquals(ErrorCode.ERROR_CODE_INTERNAL, failed.error.code)
        assertEquals(ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST, failed.error.origin)
        assertEquals("platform provider failed", failed.error.message)
        assertFalse(failed.error.message.contains("secret"))
    }

    private fun dispatcher(
        uiTelemetry: AndroidControlV1UiTelemetryOperations?,
    ): AndroidControlV1Dispatcher = AndroidControlV1Dispatcher(
        providers = AndroidControlV1ReadProviders(
            uiPreferences = AndroidUiPreferencesProvider { emptyMap() },
            notificationPermission = AndroidNotificationPermissionStatusProvider { emptyMap() },
            tunnelStatus = AndroidTunnelStatusProvider { tunnelStatusFixture() },
            uiTelemetryOperations = uiTelemetry,
        ),
        hostInfo = AndroidControlV1HostInfo("android-test", "core-test", 1),
        nowMs = { NOW },
    )

    private fun negotiate(dispatcher: AndroidControlV1Dispatcher, requestID: String): ResponseEnvelope =
        exchange(
            dispatcher,
            envelope(requestID)
                .setNegotiate(
                    NegotiateRequest.newBuilder()
                        .addSupportedProtocolVersions(1)
                        .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                        .setClientName("telemetry-test")
                        .setClientVersion("1")
                        .setPlatform(Platform.PLATFORM_ANDROID)
                        .addAllRequestedOperations(TELEMETRY_OPERATIONS),
                )
                .build(),
        )

    private fun executeEnvelope(requestID: String, heartbeat: ReportUiHeartbeatRequest): RequestEnvelope =
        envelope(requestID)
            .setDeadlineUnixMs(NOW + 5_000)
            .setExecute(ExecuteRequest.newBuilder().setReportUiHeartbeat(heartbeat))
            .build()

    private fun envelope(requestID: String): RequestEnvelope.Builder = RequestEnvelope.newBuilder()
        .setProtocolVersion(1)
        .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
        .setRequestId(requestID)

    private fun exchange(dispatcher: AndroidControlV1Dispatcher, request: RequestEnvelope): ResponseEnvelope =
        ResponseEnvelope.parseFrom(dispatcher.exchange(request.toByteArray()))

    private fun heartbeat(sequence: Long = 1): ReportUiHeartbeatRequest =
        ReportUiHeartbeatRequest.newBuilder()
            .setSessionId("ui-session")
            .setSequence(sequence)
            .setClientUnixMs(NOW)
            .setTabIndex(2)
            .setBusy(true)
            .setBusyPhase("runtime_refresh")
            .setRuntimeRefreshInProgress(true)
            .setStartupSelfTestInProgress(false)
            .setExportDiagnosticsInProgress(false)
            .setLifecycle(UiLifecycleState.UI_LIFECYCLE_STATE_RESUMED)
            .setTunnelState(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING)
            .setEventLoopLagMs(9)
            .setMaxEventLoopLagMs(12)
            .setSkippedCount(3)
            .setFrameCount(100)
            .setFrameSlowCount(4)
            .setFrameFrozenCount(1)
            .setFrameMaxBuildMs(8)
            .setFrameMaxRasterMs(9)
            .setFrameMaxTotalMs(14)
            .setFrameLastSlowUnixMs(NOW - 200)
            .setInputPointerDownCount(2)
            .setInputPointerUpCount(2)
            .setInputPointerCancelCount(1)
            .setInputLastPointerDownUnixMs(NOW - 150)
            .setInputLastPointerUpUnixMs(NOW - 100)
            .setInputLastPointerCancelUnixMs(NOW - 120)
            .setInputLastPointerUnixMs(NOW - 100)
            .setInputLastPointerKind(UiPointerEventKind.UI_POINTER_EVENT_KIND_UP)
            .setReason("timer")
            .build()

    private fun sessionEnd(sequence: Long): ReportUiSessionEndRequest =
        ReportUiSessionEndRequest.newBuilder()
            .setSessionId("ui-session")
            .setSequence(sequence)
            .setClientUnixMs(NOW + 1)
            .setLifecycle(UiLifecycleState.UI_LIFECYCLE_STATE_DETACHED)
            .setTunnelState(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING)
            .setReason("dispose")
            .build()

    private class RecordingSink(
        private val heartbeatDisposition: UiTelemetryDisposition = UiTelemetryDisposition.Accepted,
        private val sessionEndDisposition: UiTelemetryDisposition = UiTelemetryDisposition.Ended,
    ) : UiTelemetrySink {
        val heartbeats = CopyOnWriteArrayList<UiHeartbeatRequest>()
        val sessionEnds = CopyOnWriteArrayList<UiSessionEndRequest>()

        override fun submitHeartbeat(request: UiHeartbeatRequest): UiTelemetryReceipt {
            heartbeats += request
            return UiTelemetryReceipt(request.sessionID, request.sequence, heartbeatDisposition)
        }

        override fun submitSessionEnd(request: UiSessionEndRequest): UiTelemetryReceipt {
            sessionEnds += request
            return UiTelemetryReceipt(request.sessionID, request.lastSequence, sessionEndDisposition)
        }
    }

    private companion object {
        const val NOW = 1_735_689_600_000L
        val TELEMETRY_OPERATIONS = listOf(
            Operation.OPERATION_REPORT_UI_HEARTBEAT,
            Operation.OPERATION_REPORT_UI_SESSION_END,
        )
    }
}

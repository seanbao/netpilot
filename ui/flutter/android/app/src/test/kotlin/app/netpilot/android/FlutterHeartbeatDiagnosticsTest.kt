package app.netpilot.android

import android.view.MotionEvent
import app.netpilot.contract.v1.TunnelLifecycleState
import app.netpilot.contract.v1.UiLifecycleState
import app.netpilot.contract.v1.UiPointerEventKind
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class FlutterHeartbeatDiagnosticsTest {
    @Test
    fun recordsHeartbeatAndComputesForegroundGap() {
        val prefs = FakeSharedPreferences()
        var now = 2000L
        val inputDiagnostics = AndroidInputDiagnostics(prefs) { now }
        val diagnostics = FlutterHeartbeatDiagnostics(prefs, inputDiagnostics) { now }

        assertReceipt(
            diagnostics.submitHeartbeat(
                heartbeat(
                    "session_id" to "s1",
                    "client_time_ms" to 1000L,
                    "lifecycle" to "resumed",
                    "event_loop_lag_ms" to 4L,
                    "max_event_loop_lag_ms" to 4L,
                    "input_pointer_down_count" to 1L,
                    "input_last_pointer_at" to 900L,
                    "input_last_pointer_kind" to "down",
                    "tunnel_status" to "running",
                    "busy" to true,
                    "busy_phase" to "path_probe",
                ),
            ),
            sessionID = "s1",
            sequence = 1000L,
            disposition = UiTelemetryDisposition.Accepted,
            accepted = true,
            persisted = false,
        )
        now = 2600L
        assertReceipt(
            diagnostics.submitHeartbeat(
                heartbeat(
                    "session_id" to "s1",
                    "client_time_ms" to 1600L,
                    "lifecycle" to "resumed",
                    "event_loop_lag_ms" to 9L,
                    "max_event_loop_lag_ms" to 11L,
                    "frame_count" to 20L,
                    "frame_slow_count" to 2L,
                    "frame_max_total_ms" to 37L,
                    "input_pointer_down_count" to 2L,
                    "input_last_pointer_at" to 1500L,
                    "input_last_pointer_kind" to "down",
                    "tunnel_status" to "running",
                ),
            ),
            sessionID = "s1",
            sequence = 1600L,
            disposition = UiTelemetryDisposition.Accepted,
            accepted = true,
            persisted = false,
        )

        val snapshot = diagnostics.snapshot()
        val current = requireNotNull(snapshot.currentSession)
        val frames = requireNotNull(snapshot.currentFrames)
        val input = requireNotNull(snapshot.currentInput)
        assertEquals("s1", current.sessionId)
        assertEquals(1000L, current.startedUnixMs)
        assertEquals(1600L, current.lastHeartbeatUnixMs)
        assertEquals(1600L, current.lastForegroundUnixMs)
        assertEquals(1000L, now - requireNotNull(current.lastHeartbeatUnixMs))
        assertEquals(2L, current.heartbeatCount)
        assertEquals(600L, current.lastHeartbeatGapMs)
        assertEquals(600L, current.maxHeartbeatGapMs)
        assertEquals(600L, current.maxForegroundGapMs)
        assertEquals(9L, current.lastEventLoopLagMs)
        assertEquals(11L, current.maxEventLoopLagMs)
        assertEquals(20L, frames.frameCount)
        assertEquals(2L, frames.slowFrameCount)
        assertEquals(37L, frames.maxTotalMs)
        assertEquals(2L, input.pointerDownCount)
        assertEquals(1500L, input.lastPointerUnixMs)
        assertEquals(UiPointerEventKind.UI_POINTER_EVENT_KIND_DOWN, input.lastPointerKind)
        assertEquals(1100L, input.lastPointerAgeMs)
        assertEquals(TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING, current.tunnelState)
        assertFalse(current.busy)
    }

    @Test
    fun capturesPreviousFlutterAndAndroidSessionOnSessionChange() {
        val prefs = FakeSharedPreferences()
        var now = 800L
        val inputDiagnostics = AndroidInputDiagnostics(prefs) { now }
        val diagnostics = FlutterHeartbeatDiagnostics(prefs, inputDiagnostics) { now }

        inputDiagnostics.recordMotionAction(MotionEvent.ACTION_DOWN)
        assertReceipt(
            diagnostics.submitHeartbeat(
                heartbeat(
                    "session_id" to "old",
                    "client_time_ms" to 1000L,
                    "lifecycle" to "resumed",
                    "event_loop_lag_ms" to 5L,
                    "max_event_loop_lag_ms" to 7L,
                    "frame_count" to 9L,
                    "frame_slow_count" to 1L,
                    "input_pointer_down_count" to 3L,
                    "input_last_pointer_at" to 900L,
                    "input_last_pointer_kind" to "down",
                    "busy" to true,
                    "busy_phase" to "startup_self_test",
                    "runtime_refresh_in_progress" to true,
                    "tunnel_status" to "running",
                ),
            ),
            sessionID = "old",
            sequence = 1000L,
            disposition = UiTelemetryDisposition.Accepted,
            accepted = true,
            persisted = false,
        )
        assertReceipt(
            diagnostics.submitHeartbeat(
                heartbeat(
                    "session_id" to "new",
                    "client_time_ms" to 4000L,
                    "lifecycle" to "resumed",
                    "event_loop_lag_ms" to 1L,
                    "tunnel_status" to "running",
                ),
            ),
            sessionID = "new",
            sequence = 4000L,
            disposition = UiTelemetryDisposition.Accepted,
            accepted = true,
            persisted = false,
        )

        val heartbeatSnapshot = diagnostics.snapshot()
        val current = requireNotNull(heartbeatSnapshot.currentSession)
        val previous = requireNotNull(heartbeatSnapshot.previousSession)
        val previousFrames = requireNotNull(heartbeatSnapshot.previousFrames)
        val previousInput = requireNotNull(heartbeatSnapshot.previousInput)
        assertEquals("new", current.sessionId)
        assertEquals(1L, current.heartbeatCount)
        assertEquals("old", previous.sessionId)
        assertEquals(1000L, previous.lastHeartbeatUnixMs)
        assertEquals(1000L, previous.lastForegroundUnixMs)
        assertEquals(3000L, previous.restartGapMs)
        assertEquals(3000L, previous.sinceLastForegroundMs)
        assertEquals(1L, previous.heartbeatCount)
        assertEquals(7L, previous.maxEventLoopLagMs)
        assertEquals(9L, previousFrames.frameCount)
        assertEquals(1L, previousFrames.slowFrameCount)
        assertEquals(3L, previousInput.pointerDownCount)
        assertEquals(900L, previousInput.lastPointerUnixMs)
        assertEquals(
            UiPointerEventKind.UI_POINTER_EVENT_KIND_DOWN,
            previousInput.lastPointerKind,
        )
        assertEquals(3100L, previousInput.lastPointerAgeMs)
        assertTrue(previous.busy)
        assertEquals("startup_self_test", previous.busyPhase)
        assertTrue(previous.runtimeRefreshInProgress)
        assertEquals(UiLifecycleState.UI_LIFECYCLE_STATE_RESUMED, previous.lifecycle)
        assertEquals(
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING,
            previous.tunnelState,
        )

        val androidInput = inputDiagnostics.snapshot()
        assertEquals(0L, androidInput.current.pointerDownCount)
        assertEquals(1L, androidInput.previous.pointerDownCount)
        assertEquals(800L, androidInput.previous.lastPointerUnixMs)
        assertEquals(3200L, androidInput.previous.lastPointerAgeMs)
    }

    @Test
    fun recordsSessionEndOnlyForCurrentSession() {
        val prefs = FakeSharedPreferences()
        var now = 1000L
        val diagnostics = FlutterHeartbeatDiagnostics(
            prefs,
            AndroidInputDiagnostics(prefs) { now },
        ) { now }

        assertReceipt(
            diagnostics.submitHeartbeat(
                heartbeat(
                    "session_id" to "s1",
                    "client_time_ms" to 1000L,
                    "lifecycle" to "resumed",
                    "tunnel_status" to "running",
                ),
            ),
            sessionID = "s1",
            sequence = 1000L,
            disposition = UiTelemetryDisposition.Accepted,
            accepted = true,
            persisted = false,
        )
        now = 1200L
        assertReceipt(
            diagnostics.submitSessionEnd(
                sessionEnd(
                    "session_id" to "other",
                    "client_time_ms" to 1200L,
                    "reason" to "detached",
                ),
            ),
            sessionID = "other",
            sequence = 0L,
            disposition = UiTelemetryDisposition.RejectedStaleSession,
            accepted = false,
            persisted = false,
            message = "session end does not match the active session",
        )
        assertFalse(requireNotNull(diagnostics.snapshot().currentSession).cleanShutdown)

        now = 1300L
        assertReceipt(
            diagnostics.submitSessionEnd(
                sessionEnd(
                    "session_id" to "s1",
                    "client_time_ms" to 1300L,
                    "reason" to "detached",
                    "lifecycle" to "paused",
                    "tunnel_status" to "stopping",
                ),
            ),
            sessionID = "s1",
            sequence = 1000L,
            disposition = UiTelemetryDisposition.Ended,
            accepted = true,
            persisted = true,
        )

        val current = requireNotNull(diagnostics.snapshot().currentSession)
        assertTrue(current.cleanShutdown)
        assertEquals(1300L, current.endedUnixMs)
        assertEquals("detached", current.endReason)
        assertEquals(UiLifecycleState.UI_LIFECYCLE_STATE_PAUSED, current.lifecycle)
        assertEquals(
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPING,
            current.tunnelState,
        )
    }

    @Test
    fun recordsWatchdogStallForStaleForegroundHeartbeat() {
        val prefs = FakeSharedPreferences()
        var now = 1000L
        val diagnostics = FlutterHeartbeatDiagnostics(
            prefs,
            AndroidInputDiagnostics(prefs) { now },
        ) { now }

        assertReceipt(
            diagnostics.submitHeartbeat(
                heartbeat(
                    "session_id" to "s1",
                    "client_time_ms" to 1000L,
                    "lifecycle" to "resumed",
                    "busy_phase" to "path_probe",
                    "tunnel_status" to "running",
                ),
            ),
            sessionID = "s1",
            sequence = 1000L,
            disposition = UiTelemetryDisposition.Accepted,
            accepted = true,
            persisted = false,
        )
        now = 8999L
        assertFalse(diagnostics.recordWatchdogStallIfStale(sessionStartedAt = 900L))
        now = 9000L
        assertTrue(diagnostics.recordWatchdogStallIfStale(sessionStartedAt = 900L))

        val watchdog = diagnostics.snapshot().watchdog
        assertEquals(1L, watchdog.stallCount)
        assertEquals(9000L, watchdog.lastStallUnixMs)
        assertEquals(8000L, watchdog.lastStallAgeMs)
        assertEquals(8000L, watchdog.maxStallAgeMs)
        assertEquals("s1", watchdog.lastStallSessionId)
        assertEquals(UiLifecycleState.UI_LIFECYCLE_STATE_RESUMED, watchdog.lastStallLifecycle)
        assertEquals(
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING,
            watchdog.lastStallTunnelState,
        )
        assertEquals("path_probe", watchdog.lastStallBusyPhase)
    }

    @Test
    fun watchdogStallSkipsOldSessionNonForegroundAndCleanShutdown() {
        val oldPrefs = FakeSharedPreferences()
        var oldNow = 1000L
        val oldDiagnostics = FlutterHeartbeatDiagnostics(
            oldPrefs,
            AndroidInputDiagnostics(oldPrefs) { oldNow },
        ) { oldNow }
        assertReceipt(
            oldDiagnostics.submitHeartbeat(
                heartbeat(
                    "session_id" to "old",
                    "client_time_ms" to 1000L,
                    "lifecycle" to "resumed",
                ),
            ),
            sessionID = "old",
            sequence = 1000L,
            disposition = UiTelemetryDisposition.Accepted,
            accepted = true,
            persisted = false,
        )
        oldNow = 10000L
        assertFalse(oldDiagnostics.recordWatchdogStallIfStale(sessionStartedAt = 2000L))

        val pausedPrefs = FakeSharedPreferences()
        var pausedNow = 1000L
        val pausedDiagnostics = FlutterHeartbeatDiagnostics(
            pausedPrefs,
            AndroidInputDiagnostics(pausedPrefs) { pausedNow },
        ) { pausedNow }
        assertReceipt(
            pausedDiagnostics.submitHeartbeat(
                heartbeat(
                    "session_id" to "paused",
                    "client_time_ms" to 1000L,
                    "lifecycle" to "paused",
                ),
            ),
            sessionID = "paused",
            sequence = 1000L,
            disposition = UiTelemetryDisposition.Accepted,
            accepted = true,
            persisted = false,
        )
        pausedNow = 10000L
        assertFalse(pausedDiagnostics.recordWatchdogStallIfStale(sessionStartedAt = 0L))

        val endedPrefs = FakeSharedPreferences()
        var endedNow = 1000L
        val endedDiagnostics = FlutterHeartbeatDiagnostics(
            endedPrefs,
            AndroidInputDiagnostics(endedPrefs) { endedNow },
        ) { endedNow }
        assertReceipt(
            endedDiagnostics.submitHeartbeat(
                heartbeat(
                    "session_id" to "ended",
                    "client_time_ms" to 1000L,
                    "lifecycle" to "resumed",
                ),
            ),
            sessionID = "ended",
            sequence = 1000L,
            disposition = UiTelemetryDisposition.Accepted,
            accepted = true,
            persisted = false,
        )
        assertReceipt(
            endedDiagnostics.submitSessionEnd(
                sessionEnd(
                    "session_id" to "ended",
                    "client_time_ms" to 1500L,
                    "reason" to "detached",
                ),
            ),
            sessionID = "ended",
            sequence = 1000L,
            disposition = UiTelemetryDisposition.Ended,
            accepted = true,
            persisted = true,
        )
        endedNow = 10000L
        assertFalse(endedDiagnostics.recordWatchdogStallIfStale(sessionStartedAt = 0L))
    }

    @Test
    fun watchdogStallThrottlesRepeatedWritesAndKeepsMaxAge() {
        val prefs = FakeSharedPreferences()
        var now = 1000L
        val diagnostics = FlutterHeartbeatDiagnostics(
            prefs,
            AndroidInputDiagnostics(prefs) { now },
        ) { now }
        assertReceipt(
            diagnostics.submitHeartbeat(
                heartbeat(
                    "session_id" to "s1",
                    "client_time_ms" to 1000L,
                    "lifecycle" to "resumed",
                ),
            ),
            sessionID = "s1",
            sequence = 1000L,
            disposition = UiTelemetryDisposition.Accepted,
            accepted = true,
            persisted = false,
        )

        now = 9000L
        assertTrue(diagnostics.recordWatchdogStallIfStale(sessionStartedAt = 0L))
        now = 12000L
        assertFalse(diagnostics.recordWatchdogStallIfStale(sessionStartedAt = 0L))
        assertEquals(1L, diagnostics.snapshot().watchdog.stallCount)
        now = 17000L
        assertTrue(diagnostics.recordWatchdogStallIfStale(sessionStartedAt = 0L))

        val watchdog = diagnostics.snapshot().watchdog
        assertEquals(2L, watchdog.stallCount)
        assertEquals(17000L, watchdog.lastStallUnixMs)
        assertEquals(16000L, watchdog.lastStallAgeMs)
        assertEquals(16000L, watchdog.maxStallAgeMs)
    }

    private fun heartbeat(vararg pairs: Pair<String, Any?>): UiHeartbeatRequest {
        val values = mapOf(*pairs)
        fun long(name: String): Long = (values[name] as? Number)?.toLong() ?: 0L
        return UiHeartbeatRequest(
            clientTimeMS = long("client_time_ms"),
            sessionID = values["session_id"] as? String ?: "",
            sequence = long("sequence").takeIf { it > 0L }
                ?: long("client_time_ms").takeIf { it > 0L }
                ?: 1L,
            tabIndex = (values["tab_index"] as? Number)?.toInt() ?: -1,
            busy = values["busy"] as? Boolean ?: false,
            busyPhase = values["busy_phase"] as? String ?: "",
            runtimeRefreshInProgress = values["runtime_refresh_in_progress"] as? Boolean ?: false,
            startupSelfTestInProgress = values["startup_self_test_in_progress"] as? Boolean ?: false,
            exportDiagnosticsInProgress = values["export_diagnostics_in_progress"] as? Boolean ?: false,
            lifecycle = values["lifecycle"] as? String ?: "unknown",
            tunnelStatus = values["tunnel_status"] as? String ?: "",
            eventLoopLagMS = long("event_loop_lag_ms"),
            maxEventLoopLagMS = long("max_event_loop_lag_ms"),
            frameCount = long("frame_count"),
            frameSlowCount = long("frame_slow_count"),
            frameFrozenCount = long("frame_frozen_count"),
            frameMaxBuildMS = long("frame_max_build_ms"),
            frameMaxRasterMS = long("frame_max_raster_ms"),
            frameMaxTotalMS = long("frame_max_total_ms"),
            frameLastSlowAt = long("frame_last_slow_at"),
            inputPointerDownCount = long("input_pointer_down_count"),
            inputPointerUpCount = long("input_pointer_up_count"),
            inputPointerCancelCount = long("input_pointer_cancel_count"),
            inputLastPointerDownAt = long("input_last_pointer_down_at"),
            inputLastPointerUpAt = long("input_last_pointer_up_at"),
            inputLastPointerCancelAt = long("input_last_pointer_cancel_at"),
            inputLastPointerAt = long("input_last_pointer_at"),
            inputLastPointerKind = values["input_last_pointer_kind"] as? String ?: "",
            reason = values["reason"] as? String ?: "",
        )
    }

    private fun sessionEnd(vararg pairs: Pair<String, Any?>): UiSessionEndRequest {
        val values = mapOf(*pairs)
        fun long(name: String): Long = (values[name] as? Number)?.toLong() ?: 0L
        return UiSessionEndRequest(
            clientTimeMS = long("client_time_ms"),
            sessionID = values["session_id"] as? String ?: "",
            lastSequence = long("last_sequence"),
            lifecycle = values["lifecycle"] as? String ?: "detached",
            tunnelStatus = values["tunnel_status"] as? String ?: "",
            reason = values["reason"] as? String ?: "ended",
        )
    }

    private fun assertReceipt(
        receipt: UiTelemetryReceipt,
        sessionID: String,
        sequence: Long,
        disposition: UiTelemetryDisposition,
        accepted: Boolean,
        persisted: Boolean,
        message: String = "",
    ) {
        assertEquals(sessionID, receipt.sessionID)
        assertEquals(sequence, receipt.sequence)
        assertEquals(disposition, receipt.disposition)
        assertEquals(message, receipt.message)
        assertEquals(accepted, receipt.accepted)
        assertEquals(persisted, receipt.persisted)
    }
}

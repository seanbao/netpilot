package app.netpilot.android

import app.netpilot.contract.v1.HostDiagnosticsSnapshot
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Test

class AndroidActivityDiagnosticsTest {
    @Test
    fun `lifecycle starts and stops watchdog owner exactly once`() {
        var starts = 0
        var stops = 0
        val motionActions = mutableListOf<Int>()
        val diagnostics = AndroidActivityDiagnostics.forTest(
            startWatchdogs = { starts += 1 },
            stopWatchdogs = { stops += 1 },
            recordMotionAction = motionActions::add,
        )

        diagnostics.start()
        diagnostics.start()
        diagnostics.recordMotionAction(7)
        diagnostics.stop()
        diagnostics.stop()
        diagnostics.recordMotionAction(8)
        diagnostics.start()

        assertEquals(1, starts)
        assertEquals(1, stops)
        assertEquals(listOf(7), motionActions)
    }

    @Test
    fun `typed telemetry sink and host diagnostics remain independent capabilities`() {
        val telemetrySink = object : UiTelemetrySink {
            override fun submitHeartbeat(request: UiHeartbeatRequest): UiTelemetryReceipt =
                UiTelemetryReceipt(
                    request.sessionID,
                    request.sequence,
                    UiTelemetryDisposition.Persisted,
                )

            override fun submitSessionEnd(request: UiSessionEndRequest): UiTelemetryReceipt =
                UiTelemetryReceipt(
                    request.sessionID,
                    request.lastSequence,
                    UiTelemetryDisposition.Ended,
                )
        }
        val hostDiagnostics = HostDiagnosticsSnapshot.newBuilder()
            .setObservedUnixMs(123L)
            .build()
        val diagnostics = AndroidActivityDiagnostics.forTest(
            telemetrySink = telemetrySink,
            hostDiagnosticsProvider = { hostDiagnostics },
        )

        assertSame(telemetrySink, diagnostics.uiTelemetrySink)
        assertEquals(hostDiagnostics, diagnostics.hostDiagnostics())
    }
}

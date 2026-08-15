package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidWatchdogCoordinatorTest {
    @Test
    fun startSchedulesMainThreadAndFlutterHeartbeatWatchdogs() {
        val prefs = FakeSharedPreferences()
        val scheduler = RecordingWatchdogScheduler()
        var now = 1000L
        val mainWatchdog = AndroidMainThreadWatchdog(
            prefs,
            mainThreadPoster = {},
            stackProvider = { stackFrames() },
            nowMs = { now },
        )
        val flutterDiagnostics = FlutterHeartbeatDiagnostics(
            prefs,
            AndroidInputDiagnostics(prefs),
            nowMs = { now },
        )
        assertAcceptedHeartbeat(
            flutterDiagnostics.submitHeartbeat(heartbeat(now)),
        )
        val coordinator = AndroidWatchdogCoordinator(
            mainThreadWatchdog = mainWatchdog,
            flutterHeartbeatDiagnostics = flutterDiagnostics,
            scheduler = scheduler,
        )

        coordinator.start()

        assertEquals(2, scheduler.fixedTasks.size)
        assertEquals(0L, scheduler.fixedTasks[0].initialDelayMs)
        assertEquals(AndroidMainThreadWatchdog.INTERVAL_MS, scheduler.fixedTasks[0].delayMs)
        assertEquals(
            FlutterHeartbeatDiagnostics.WATCHDOG_INTERVAL_MS,
            scheduler.fixedTasks[1].initialDelayMs,
        )
        assertEquals(
            FlutterHeartbeatDiagnostics.WATCHDOG_INTERVAL_MS,
            scheduler.fixedTasks[1].delayMs,
        )

        now = 1200L
        scheduler.fixedTasks[0].action()
        assertEquals(1, scheduler.delayedTasks.size)
        assertEquals(AndroidMainThreadWatchdog.STALL_MS, scheduler.delayedTasks.single().delayMs)

        now = 6200L
        scheduler.delayedTasks.single().action()
        assertEquals(1L, mainWatchdog.snapshot().stallCount)

        now = 9000L
        scheduler.fixedTasks[1].action()
        assertEquals(
            1L,
            flutterDiagnostics.snapshot().watchdog.stallCount,
        )
    }

    @Test
    fun repeatedStartDoesNotRegisterDuplicateWatchdogs() {
        val prefs = FakeSharedPreferences()
        val scheduler = RecordingWatchdogScheduler()
        var now = 1000L
        val coordinator = AndroidWatchdogCoordinator(
            mainThreadWatchdog = AndroidMainThreadWatchdog(
                prefs,
                mainThreadPoster = {},
                stackProvider = { stackFrames() },
                nowMs = { now },
            ),
            flutterHeartbeatDiagnostics = FlutterHeartbeatDiagnostics(
                prefs,
                AndroidInputDiagnostics(prefs),
                nowMs = { now },
            ),
            scheduler = scheduler,
        )

        coordinator.start()
        now = 1500L
        coordinator.start()

        assertEquals(2, scheduler.fixedTasks.size)
    }

    @Test
    fun stopShutsDownAndPreventsStaleTasksFromRecordingMoreEvidence() {
        val prefs = FakeSharedPreferences()
        val scheduler = RecordingWatchdogScheduler()
        var now = 1000L
        val mainWatchdog = AndroidMainThreadWatchdog(
            prefs,
            mainThreadPoster = {},
            stackProvider = { stackFrames() },
            nowMs = { now },
        )
        val flutterDiagnostics = FlutterHeartbeatDiagnostics(
            prefs,
            AndroidInputDiagnostics(prefs),
            nowMs = { now },
        )
        assertAcceptedHeartbeat(
            flutterDiagnostics.submitHeartbeat(heartbeat(now)),
        )
        val coordinator = AndroidWatchdogCoordinator(
            mainThreadWatchdog = mainWatchdog,
            flutterHeartbeatDiagnostics = flutterDiagnostics,
            scheduler = scheduler,
        )

        coordinator.start()
        coordinator.stop()
        now = 12000L
        scheduler.fixedTasks[0].action()
        scheduler.fixedTasks[1].action()

        assertTrue(scheduler.shutdown)
        assertTrue(scheduler.delayedTasks.isEmpty())
        assertEquals(0L, mainWatchdog.snapshot().stallCount)
        assertEquals(
            0L,
            flutterDiagnostics.snapshot().watchdog.stallCount,
        )
    }

    private fun stackFrames(): Array<StackTraceElement> =
        arrayOf(StackTraceElement("Example", "block", "Example.kt", 42))

    private fun heartbeat(now: Long): UiHeartbeatRequest = UiHeartbeatRequest(
        clientTimeMS = now,
        sessionID = "s1",
        sequence = 1L,
        lifecycle = "resumed",
        tunnelStatus = "running",
    )

    private fun assertAcceptedHeartbeat(receipt: UiTelemetryReceipt) {
        assertEquals("s1", receipt.sessionID)
        assertEquals(1L, receipt.sequence)
        assertEquals(UiTelemetryDisposition.Accepted, receipt.disposition)
        assertEquals("", receipt.message)
        assertTrue(receipt.accepted)
        assertFalse(receipt.persisted)
    }

    private class RecordingWatchdogScheduler : AndroidWatchdogTaskScheduler {
        val fixedTasks = mutableListOf<FixedTask>()
        val delayedTasks = mutableListOf<DelayedTask>()
        var shutdown = false

        override fun schedule(delayMs: Long, action: () -> Unit) {
            delayedTasks.add(DelayedTask(delayMs, action))
        }

        override fun scheduleWithFixedDelay(
            initialDelayMs: Long,
            delayMs: Long,
            action: () -> Unit,
        ) {
            fixedTasks.add(FixedTask(initialDelayMs, delayMs, action))
        }

        override fun shutdownNow() {
            shutdown = true
        }
    }

    private data class FixedTask(
        val initialDelayMs: Long,
        val delayMs: Long,
        val action: () -> Unit,
    )

    private data class DelayedTask(
        val delayMs: Long,
        val action: () -> Unit,
    )
}

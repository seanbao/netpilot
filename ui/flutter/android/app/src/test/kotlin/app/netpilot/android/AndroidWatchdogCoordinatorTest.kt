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

    @Test
    fun hiddenActivityCancelsTimersWithoutRetiringTheVisibleOwner() {
        val prefs = FakeSharedPreferences()
        val scheduler = RecordingWatchdogScheduler()
        var now = 1_000L
        var pings = 0
        val main = AndroidMainThreadWatchdog(
            prefs, mainThreadPoster = { pings++ }, stackProvider = { stackFrames() }, nowMs = { now },
        )
        val coordinator = AndroidWatchdogCoordinator(
            main, FlutterHeartbeatDiagnostics(prefs, AndroidInputDiagnostics(prefs), nowMs = { now }), scheduler,
        )
        coordinator.setVisible(false)
        coordinator.start()
        assertTrue(scheduler.fixedTasks.isEmpty())
        coordinator.setVisible(true)
        val previous = scheduler.fixedTasks.toList()
        previous.first().action()
        assertEquals(1, pings)
        coordinator.setVisible(false)
        assertTrue(scheduler.fixedTasks.isEmpty())
        now += 15_000L
        coordinator.setVisible(true)
        previous.forEach { it.action() }
        scheduler.delayedTasks.single().action()
        assertEquals(1, pings)
        assertEquals(0L, main.snapshot().stallCount)
        assertEquals(2, scheduler.fixedTasks.size)
        scheduler.fixedTasks.first().action()
        assertEquals(2, pings)
        coordinator.stop()
        coordinator.setVisible(false)
        coordinator.setVisible(true)
        scheduler.fixedTasks.first().action()
        assertEquals(2, pings)
    }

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

        override fun cancelPeriodic() {
            fixedTasks.clear()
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

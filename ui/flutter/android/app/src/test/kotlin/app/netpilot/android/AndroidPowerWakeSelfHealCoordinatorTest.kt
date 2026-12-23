package app.netpilot.android

import org.junit.Assert.*
import org.junit.Test

class AndroidPowerWakeSelfHealCoordinatorTest {
    private class Fixture(var idle: Boolean = false) : AndroidUnderlayRetryScheduler {
        var elapsed = 0L
        var uptime = 0L
        var live = true
        var captures = 0
        var refreshes = 0
        var timeout = false
        val connections = mutableMapOf<String, Int>()
        fun connect(id: String) { connections[id] = captures }
        val events = mutableListOf<String>()
        val tasks = mutableListOf<Pair<Long, () -> Unit>>()
        override fun schedule(delayMs: Long, action: () -> Unit): AndroidUnderlayRetryCancellation {
            val task = delayMs to action
            tasks += task
            return AndroidUnderlayRetryCancellation { tasks.remove(task) }
        }
        val wake = AndroidPowerWakeSelfHealCoordinator(
            { elapsed }, { uptime }, { idle }, this,
            captureIdleRefresh = {
                captures++
                val refresh: () -> Unit = {
                    refreshes++
                    if (timeout) throw java.net.SocketTimeoutException()
                }
                refresh
            },
            isSessionLive = { live }, recordEvent = events::add,
        )
        fun sleep(duration: Long, suspended: Long) {
            wake.onScreenOff()
            elapsed += duration
            uptime += duration - suspended
        }
        fun runNext(delay: Long = 0) {
            val (scheduled, action) = tasks.removeAt(0)
            assertEquals(delay, scheduled)
            elapsed += delay
            uptime += delay
            action()
        }
    }

    @Test fun recheckOnlyOnActualDozeExitEvenWhenPoolRefreshIsCoolingDown() {
        val f = Fixture()
        assertFalse(f.wake.onDeviceIdleModeChanged(false))
        assertFalse(f.wake.onDeviceIdleModeChanged(true))
        assertTrue(f.wake.onDeviceIdleModeChanged(false))
        assertFalse(f.wake.onDeviceIdleModeChanged(false))
        assertFalse(f.wake.onDeviceIdleModeChanged(true))
        assertTrue(f.wake.onDeviceIdleModeChanged(false))
        assertEquals(1, f.captures)
        f.wake.onDeviceIdleModeChanged(true)
        f.wake.retire()
        assertFalse(f.wake.onDeviceIdleModeChanged(false))
    }

    @Test fun overnightDozeExitScreenOnAndUnlockRecoverOnlyOnceInEitherOrder() {
        for (dozeFirst in listOf(true, false)) {
            val f = Fixture()
            f.connect("ssh")
            f.wake.onDeviceIdleModeChanged(false)
            assertTrue(f.tasks.isEmpty())
            f.wake.onScreenOff()
            f.wake.onDeviceIdleModeChanged(true)
            f.sleep(8 * 3_600_000L, 7 * 3_600_000L)
            if (dozeFirst) f.wake.onDeviceIdleModeChanged(false) else f.wake.onScreenOn()
            assertEquals(1, f.captures)
            assertEquals(0, f.refreshes)
            f.runNext()
            f.wake.onDeviceIdleModeChanged(false)
            f.wake.onScreenOn()
            f.wake.onUserPresent()
            assertTrue(f.tasks.isEmpty())
            assertEquals(1, f.captures)
            assertEquals(1, f.refreshes)
            assertTrue(f.connections.containsKey("ssh"))
            val reason = if (dozeFirst) "doze_exit" else "screen_wake"
            assertEquals("underlay_wake_self_heal_triggered reason=$reason sleep_ms=28800000 suspend_gap_ms=25200000 result=ok refreshed_idle_pools", f.events.single())
        }
    }

    @Test fun screenWakeRequiresAnActualMinuteOfCpuSuspend() {
        for ((sleep, suspended, trigger) in listOf(
            Triple(120_000L, 90_000L, true), Triple(720_000L, 0L, false),
            Triple(120_000L, 0L, false), Triple(599_999L, 59_999L, false),
            Triple(720_000L, 59_999L, false), Triple(60_000L, 60_000L, true),
        )) {
            val f = Fixture()
            f.connect("upload")
            f.sleep(sleep, suspended)
            f.wake.onUserPresent()
            f.wake.onScreenOn()
            if (trigger) f.runNext()
            assertEquals(if (trigger) 1 else 0, f.refreshes)
            assertTrue(f.connections.containsKey("upload"))
            assertEquals(if (trigger) 1 else 0, f.captures)
            assertTrue(f.tasks.isEmpty())
        }
    }

    @Test fun connectionsOpenedBetweenWakeAndWorkerSurviveEveryRetry() {
        val f = Fixture(idle = true)
        f.connect("before")
        f.wake.onDeviceIdleModeChanged(false)
        f.connect("immediately-after")
        assertEquals(setOf("before", "immediately-after"), f.connections.keys)
        f.timeout = true
        f.runNext()
        assertEquals(setOf("before", "immediately-after"), f.connections.keys)
        f.connect("before-retry")
        f.timeout = false
        f.runNext(1_500)
        assertEquals(setOf("before", "immediately-after", "before-retry"), f.connections.keys)
        assertEquals(1, f.captures)
    }

    @Test fun delayedUnlockCannotReuseTheSuspendGapAlreadyRecoveredOnDozeExit() {
        val f = Fixture(idle = true)
        f.sleep(720_000, 600_000)
        f.wake.onDeviceIdleModeChanged(false)
        f.runNext()
        f.connect("after-doze")
        f.elapsed += 20_000
        f.uptime += 20_000
        f.wake.onUserPresent()
        assertEquals(1, f.captures)
        assertTrue(f.tasks.isEmpty())
        assertTrue(f.connections.containsKey("after-doze"))
    }

    @Test fun dozeWithoutScreenEventsAndCooldownUseElapsedRealtime() {
        val f = Fixture(idle = true)
        fun exit() {
            f.idle = false
            f.wake.onDeviceIdleModeChanged()
        }
        exit()
        f.runNext()
        f.wake.onDeviceIdleModeChanged(true)
        f.elapsed += 14_999L
        exit()
        assertTrue(f.tasks.isEmpty())
        f.wake.onDeviceIdleModeChanged(true)
        f.elapsed++
        exit()
        f.runNext()
        assertEquals(2, f.refreshes)
    }

    @Test fun stoppedOrRetiredSessionsCannotRefresh() {
        val f = Fixture()
        f.live = false
        f.sleep(600_000, 60_000)
        f.wake.onScreenOn()
        assertEquals(0, f.captures)
        f.live = true
        f.sleep(600_000, 60_000)
        f.wake.onScreenOn()
        f.live = false
        f.runNext()
        assertEquals(0, f.refreshes)
        f.live = true
        f.sleep(600_000, 60_000)
        f.wake.onScreenOn()
        val late = f.tasks.single().second
        f.wake.retire()
        late()
        f.wake.onUserPresent()
        assertTrue(f.tasks.isEmpty())
        assertTrue(f.events.isEmpty())
        assertEquals(0, f.refreshes)
    }

    @Test fun idleRefreshRetriesUseOneSessionAndStopAtTheBound() {
        for (exhaust in listOf(false, true)) {
            val f = Fixture(idle = true)
            f.timeout = true
            f.wake.onDeviceIdleModeChanged(false)
            f.runNext()
            f.runNext(1_500)
            if (!exhaust) f.timeout = false
            f.runNext(3_000)
            if (exhaust) f.runNext(6_000)
            assertEquals(1, f.captures)
            assertTrue(f.tasks.isEmpty())
            assertTrue(f.events.last().endsWith(if (exhaust) "result=retry_exhausted" else "result=ok refreshed_idle_pools"))
        }
    }

    @Test fun anOvernightSuspendSupersedesTheDelayedIdleRefresh() {
        val f = Fixture(idle = true)
        f.timeout = true
        f.wake.onDeviceIdleModeChanged(false)
        f.runNext()
        val delayedRetry = f.tasks.single().second
        f.sleep(28_800_000, 25_200_000)
        f.wake.onScreenOn()
        delayedRetry()
        f.timeout = false
        f.runNext()
        assertEquals(2, f.captures)
        assertEquals(2, f.refreshes)
        assertTrue(f.tasks.isEmpty())
    }
}

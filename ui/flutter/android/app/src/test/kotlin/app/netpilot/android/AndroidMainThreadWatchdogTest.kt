package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidMainThreadWatchdogTest {
    @Test
    fun samplesAndAcknowledgesMainThreadLag() {
        val prefs = FakeSharedPreferences()
        var now = 1000L
        var posted: Runnable? = null
        val watchdog = AndroidMainThreadWatchdog(
            prefs,
            mainThreadPoster = { runnable -> posted = runnable },
            stackProvider = { stackFrames() },
            nowMs = { now },
        )

        assertTrue(watchdog.start())
        assertFalse(watchdog.start())
        now = 1200L
        val sample = watchdog.sample()

        assertNotNull(sample)
        assertEquals(1L, sample?.sequence)
        assertEquals(1200L, sample?.sentAt)
        now = 1300L
        val pendingSnapshot = watchdog.snapshot()
        assertEquals(1000L, pendingSnapshot.sessionStartedUnixMs)
        assertEquals(1200L, pendingSnapshot.lastPingUnixMs)
        assertEquals(1000L, pendingSnapshot.lastAckUnixMs)
        assertTrue(pendingSnapshot.pending)
        assertEquals(100L, pendingSnapshot.pendingLagMs)

        now = 1325L
        posted?.run()
        val ackSnapshot = watchdog.snapshot()
        assertFalse(ackSnapshot.pending)
        assertEquals(1325L, ackSnapshot.lastAckUnixMs)
        assertEquals(125L, ackSnapshot.lastLagMs)
        assertEquals(125L, ackSnapshot.maxLagMs)
        assertEquals(0L, ackSnapshot.stallCount)
    }

    @Test
    fun handlerBacklogKeepsOnlyOneOutstandingPing() {
        val prefs = FakeSharedPreferences()
        var now = 1000L
        val posted = mutableListOf<Runnable>()
        val watchdog = AndroidMainThreadWatchdog(
            prefs,
            mainThreadPoster = { runnable -> posted.add(runnable) },
            stackProvider = { stackFrames() },
            nowMs = { now },
        )

        assertTrue(watchdog.start())
        now = 1200L
        val first = requireNotNull(watchdog.sample())
        repeat(20) {
            now += AndroidMainThreadWatchdog.INTERVAL_MS
            assertNull(watchdog.sample())
        }

        assertEquals(1, posted.size)
        assertTrue(watchdog.snapshot().pending)

        posted.single().run()
        assertFalse(watchdog.snapshot().pending)
        now += AndroidMainThreadWatchdog.INTERVAL_MS
        val second = requireNotNull(watchdog.sample())

        assertEquals(first.generation, second.generation)
        assertEquals(first.sequence + 1L, second.sequence)
        assertEquals(2, posted.size)
    }

    @Test
    fun stopAndRestartFenceQueuedAcknowledgeAndStallDeadline() {
        val prefs = FakeSharedPreferences()
        var now = 1000L
        val posted = mutableListOf<Runnable>()
        val watchdog = AndroidMainThreadWatchdog(
            prefs,
            mainThreadPoster = { runnable -> posted.add(runnable) },
            stackProvider = { stackFrames() },
            nowMs = { now },
        )

        assertTrue(watchdog.start())
        now = 1200L
        val retiredSample = requireNotNull(watchdog.sample())
        watchdog.stop()

        now = 1800L
        posted.single().run()
        val stoppedSnapshot = watchdog.snapshot()
        assertFalse(stoppedSnapshot.pending)
        assertEquals(1000L, stoppedSnapshot.lastAckUnixMs)
        assertEquals(0L, stoppedSnapshot.lastLagMs)
        assertEquals(0L, stoppedSnapshot.maxLagMs)

        now = 2000L
        assertTrue(watchdog.start())
        now = 2100L
        val activeSample = requireNotNull(watchdog.sample())
        assertTrue(activeSample.generation > retiredSample.generation)
        assertEquals(2, posted.size)

        now = 8000L
        posted.first().run()
        assertFalse(watchdog.persistStallIfUnacked(retiredSample))
        val afterRetiredCallbacks = watchdog.snapshot()
        assertTrue(afterRetiredCallbacks.pending)
        assertEquals(2000L, afterRetiredCallbacks.lastAckUnixMs)
        assertEquals(0L, afterRetiredCallbacks.lastLagMs)
        assertEquals(0L, afterRetiredCallbacks.stallCount)

        posted.last().run()
        val activeSnapshot = watchdog.snapshot()
        assertFalse(activeSnapshot.pending)
        assertEquals(8000L, activeSnapshot.lastAckUnixMs)
        assertEquals(5900L, activeSnapshot.lastLagMs)
    }

    @Test
    fun posterFailureReleasesOutstandingSlotForRetry() {
        val prefs = FakeSharedPreferences()
        var now = 1000L
        var rejectNextPost = true
        val posted = mutableListOf<Runnable>()
        val watchdog = AndroidMainThreadWatchdog(
            prefs,
            mainThreadPoster = { runnable ->
                if (rejectNextPost) {
                    rejectNextPost = false
                    throw IllegalStateException("injected post failure")
                }
                posted.add(runnable)
            },
            stackProvider = { stackFrames() },
            nowMs = { now },
        )

        assertTrue(watchdog.start())
        now = 1200L
        try {
            watchdog.sample()
            throw AssertionError("expected injected post failure")
        } catch (failure: IllegalStateException) {
            assertEquals("injected post failure", failure.message)
        }

        val afterFailure = watchdog.snapshot()
        assertFalse(afterFailure.pending)
        assertNull(afterFailure.lastPingUnixMs)

        now = 1300L
        val retry = requireNotNull(watchdog.sample())
        assertEquals(2L, retry.sequence)
        assertEquals(1, posted.size)
    }

    @Test
    fun persistsUnackedStallsAndThrottlesRepeatedWrites() {
        val prefs = FakeSharedPreferences()
        var now = 1000L
        val watchdog = AndroidMainThreadWatchdog(
            prefs,
            mainThreadPoster = {},
            stackProvider = { stackFrames() },
            nowMs = { now },
        )

        assertTrue(watchdog.start())
        now = 1200L
        val sample = requireNotNull(watchdog.sample())

        now = 6199L
        assertFalse(watchdog.persistStallIfUnacked(sample))
        now = 6200L
        assertTrue(watchdog.persistStallIfUnacked(sample))
        val firstSnapshot = watchdog.snapshot()
        assertEquals(1L, firstSnapshot.stallCount)
        assertEquals(6200L, firstSnapshot.lastStallUnixMs)
        assertEquals(5000L, firstSnapshot.lastStallLagMs)
        assertEquals(5000L, firstSnapshot.maxLagMs)
        assertEquals(
            "Example.block(Example.kt:42) | Other.wait(Other.kt:7)",
            firstSnapshot.lastStallStack,
        )

        now = 6500L
        assertFalse(watchdog.persistStallIfUnacked(sample))
        assertEquals(1L, watchdog.snapshot().stallCount)
        now = 11200L
        assertTrue(watchdog.persistStallIfUnacked(sample))
        val secondSnapshot = watchdog.snapshot()
        assertEquals(2L, secondSnapshot.stallCount)
        assertEquals(10000L, secondSnapshot.lastStallLagMs)
        assertEquals(10000L, secondSnapshot.maxLagMs)
    }

    @Test
    fun stopDisablesSamplingAndStallPersistence() {
        val prefs = FakeSharedPreferences()
        var now = 1000L
        val watchdog = AndroidMainThreadWatchdog(
            prefs,
            mainThreadPoster = {},
            stackProvider = { stackFrames() },
            nowMs = { now },
        )

        assertTrue(watchdog.start())
        val sample = requireNotNull(watchdog.sample())
        watchdog.stop()
        now = 7000L

        assertNull(watchdog.sample())
        assertFalse(watchdog.persistStallIfUnacked(sample))
        assertEquals(0L, watchdog.snapshot().stallCount)
    }

    private fun stackFrames(): Array<StackTraceElement> =
        arrayOf(
            StackTraceElement("Example", "block", "Example.kt", 42),
            StackTraceElement("Other", "wait", "Other.kt", 7),
        )
}

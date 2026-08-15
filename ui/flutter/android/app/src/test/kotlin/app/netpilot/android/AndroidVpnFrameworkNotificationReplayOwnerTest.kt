package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnFrameworkNotificationReplayOwnerTest {
    @Test
    fun `destroy retirement after scheduling cancels exact callback and stale invocation`() {
        val scheduler = RecordingScheduler()
        val owner = scheduler.owner()
        var replays = 0

        val lease = checkNotNull(owner.schedule { replays += 1 })
        val scheduled = scheduler.scheduled.single()
        assertEquals(lease, owner.snapshot().pendingLease)

        assertTrue(owner.retire())
        assertEquals(listOf(scheduled), scheduler.cancelled)
        assertEquals(AndroidVpnFrameworkNotificationReplayLifecycle.Retired, owner.snapshot().lifecycle)
        assertNull(owner.snapshot().pendingLease)

        scheduled.run()
        assertEquals(0, replays)
        assertNull(owner.schedule { replays += 1 })
    }

    @Test
    fun `one pending callback keeps one lease and runs only the newest replay`() {
        val scheduler = RecordingScheduler()
        val owner = scheduler.owner()
        val replays = mutableListOf<String>()

        val first = owner.schedule { replays += "first" }
        val newest = owner.schedule { replays += "newest" }

        assertEquals(first, newest)
        assertEquals(1, scheduler.scheduled.size)
        scheduler.scheduled.single().run()

        assertEquals(listOf("newest"), replays)
        assertNull(owner.snapshot().pendingLease)
        assertEquals(AndroidVpnFrameworkNotificationReplayLifecycle.Active, owner.snapshot().lifecycle)
    }

    @Test
    fun `idempotent retirement of old owner never cancels replacement owner callback`() {
        val scheduler = RecordingScheduler()
        val retiredOwner = scheduler.owner()
        val replacementOwner = scheduler.owner()
        val replays = mutableListOf<String>()

        retiredOwner.schedule { replays += "retired" }
        replacementOwner.schedule { replays += "replacement" }
        val retiredCallback = scheduler.scheduled[0]
        val replacementCallback = scheduler.scheduled[1]

        assertTrue(retiredOwner.retire())
        assertFalse(retiredOwner.retire())
        assertEquals(listOf(retiredCallback), scheduler.cancelled)

        retiredCallback.run()
        replacementCallback.run()
        assertEquals(listOf("replacement"), replays)
        assertEquals(
            AndroidVpnFrameworkNotificationReplayLifecycle.Active,
            replacementOwner.snapshot().lifecycle,
        )
    }

    @Test
    fun `scheduler rejection clears the unique pending callback and permits a new lease`() {
        val scheduler = RecordingScheduler(accept = false)
        val owner = scheduler.owner()

        assertNull(owner.schedule {})
        assertNull(owner.snapshot().pendingLease)
        scheduler.accept = true

        val accepted = checkNotNull(owner.schedule {})
        assertEquals(2L, accepted.generation)
        assertEquals(accepted, owner.snapshot().pendingLease)
    }

    private class RecordingScheduler(
        var accept: Boolean = true,
    ) {
        val scheduled = mutableListOf<Runnable>()
        val cancelled = mutableListOf<Runnable>()

        fun owner() = AndroidVpnFrameworkNotificationReplayOwner(
            schedule = { callback ->
                scheduled += callback
                accept
            },
            cancel = { callback ->
                cancelled += callback
            },
        )
    }
}

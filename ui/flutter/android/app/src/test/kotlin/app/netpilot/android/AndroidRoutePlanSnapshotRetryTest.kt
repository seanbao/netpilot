package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Test
import java.util.concurrent.CountDownLatch

class AndroidRoutePlanSnapshotRetryTest {
    @Test
    fun `one retry burst has a finite budget and never claims success`() {
        val deadlines = TestRoutePlanSnapshotDeadlines()
        val wakes = mutableListOf<String>()
        var failures = 0
        lateinit var retry: AndroidRoutePlanSnapshotRetry<String>
        retry = AndroidRoutePlanSnapshotRetry(deadlines, { source ->
            wakes += source
            retry.request(source)
        }, { failures++ })
        retry.request("owner-config-network")
        repeat(6) { index ->
            assertEquals(250L shl index, deadlines.latest.delayMs)
            assertEquals(1, deadlines.pendingCount)
            deadlines.latest.action()
        }
        assertEquals(6, wakes.size)
        assertEquals(1, failures)
        assertEquals(0, deadlines.pendingCount)
        repeat(10) { retry.request("owner-config-network") }
        assertEquals(6, deadlines.tasks.size)
        assertEquals(1, failures)
    }

    @Test
    fun `source replacement success and stop invalidate old callbacks`() {
        val deadlines = TestRoutePlanSnapshotDeadlines()
        val wakes = mutableListOf<String>()
        val retry = AndroidRoutePlanSnapshotRetry(deadlines, wakes::add) { error("unavailable") }
        retry.request("old-owner-network")
        val old = deadlines.latest
        retry.request("current-owner-network")
        old.action()
        assertEquals(emptyList<String>(), wakes)
        assertEquals(1, deadlines.pendingCount)
        val current = deadlines.latest
        retry.cancel()
        current.action()
        assertEquals(emptyList<String>(), wakes)
        retry.request("third-owner-network")
        val stopped = deadlines.latest
        retry.close()
        stopped.action()
        retry.request("late")
        assertEquals(emptyList<String>(), wakes)
        assertEquals(0, deadlines.pendingCount)
    }

    @Test
    fun `concurrent retry requests share one handle and unavailable timer settles visibly`() {
        val deadlines = TestRoutePlanSnapshotDeadlines()
        var failures = 0
        val retry = AndroidRoutePlanSnapshotRetry<String>(deadlines, {}, { failures++ })
        val gate = CountDownLatch(1)
        val workers = List(8) { Thread { gate.await(); retry.request("current") }.apply { start() } }
        gate.countDown()
        workers.forEach { it.join() }
        assertEquals(1, deadlines.tasks.size)
        assertEquals(1, deadlines.pendingCount)
        retry.cancel()
        deadlines.reject = true
        retry.request("next")
        assertEquals(1, failures)
        assertEquals(0, deadlines.pendingCount)
        retry.request("next")
        assertEquals(1, failures)
    }
}

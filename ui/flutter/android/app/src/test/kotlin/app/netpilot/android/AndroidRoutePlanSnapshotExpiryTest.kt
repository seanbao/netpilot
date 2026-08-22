package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.concurrent.CountDownLatch

class AndroidRoutePlanSnapshotExpiryTest {
    @Test
    fun `one deadline retries with bounded backoff and rejects stale callbacks`() {
        val deadlines = TestRoutePlanSnapshotDeadlines()
        val wakes = mutableListOf<AndroidRoutePlanSnapshotExpiry.Wake>()
        val expiry = AndroidRoutePlanSnapshotExpiry(deadlines, { 1_000L }, wakes::add) {
            error("deadline unavailable")
        }
        expiry.arm(expiryExpectation("a"), 2_000L)
        assertEquals(1_000L, deadlines.latest.delayMs)
        val first = deadlines.latest
        first.action()
        val wake = wakes.single()
        repeat(8) { index ->
            expiry.retry(wake)
            assertEquals((1_000L shl index.coerceAtMost(5)).coerceAtMost(30_000L), deadlines.latest.delayMs)
            assertEquals(1, deadlines.pendingCount)
            deadlines.latest.action()
        }
        expiry.arm(expiryExpectation("b"), 4_000L)
        first.action()
        assertFalse(expiry.isCurrent(wake))
        val replacement = deadlines.latest
        val count = wakes.size
        expiry.close()
        replacement.action()
        expiry.retry(wake)
        assertEquals(count, wakes.size)
        assertEquals(0, deadlines.pendingCount)
    }

    @Test
    fun `expired deadline never spins at zero delay and unavailable lane is reported`() {
        val deadlines = TestRoutePlanSnapshotDeadlines()
        var failures = 0
        val expiry = AndroidRoutePlanSnapshotExpiry(deadlines, { 1_000L }, {}) { failures++ }
        expiry.arm(expiryExpectation("a"), 900L)
        assertEquals(1L, deadlines.latest.delayMs)
        deadlines.reject = true
        expiry.arm(expiryExpectation("b"), 2_000L)
        assertEquals(1, failures)
        assertEquals(0, deadlines.pendingCount)
    }

    @Test
    fun `concurrent retries install one timer and one callback only`() {
        val deadlines = TestRoutePlanSnapshotDeadlines()
        val wakes = mutableListOf<AndroidRoutePlanSnapshotExpiry.Wake>()
        val expiry = AndroidRoutePlanSnapshotExpiry(deadlines, { 1_000L }, wakes::add) { error("unavailable") }
        expiry.arm(expiryExpectation("a"), 2_000L)
        deadlines.latest.action()
        val wake = wakes.single()
        val start = CountDownLatch(1)
        val workers = List(8) {
            Thread { start.await(); expiry.retry(wake) }.apply { start() }
        }
        start.countDown()
        workers.forEach { it.join() }
        assertEquals(1, deadlines.pendingCount)
        assertEquals(2, deadlines.tasks.size)
        val retry = deadlines.latest
        retry.action()
        retry.action()
        assertEquals(2, wakes.size)
        expiry.close()
    }

    @Test
    fun `a rejected obsolete schedule cannot fail its replacement`() {
        var failures = 0
        lateinit var expiry: AndroidRoutePlanSnapshotExpiry
        val accepted = TestRoutePlanSnapshotDeadlines()
        var first = true
        val deadlines = object : AndroidRuntimeMonitorTelemetryDeadlinePort {
            override fun schedule(delayMs: Long, action: () -> Unit): AndroidBoundedDeadlineHandle? {
                if (first) {
                    first = false
                    expiry.arm(expiryExpectation("b"), 3_000L)
                    return null
                }
                return accepted.schedule(delayMs, action)
            }
        }
        expiry = AndroidRoutePlanSnapshotExpiry(deadlines, { 1_000L }, {}) { failures++ }
        expiry.arm(expiryExpectation("a"), 2_000L)
        assertEquals(0, failures)
        assertEquals(1, accepted.pendingCount)
        expiry.close()
    }
}

internal class TestRoutePlanSnapshotDeadlines : AndroidRuntimeMonitorTelemetryDeadlinePort {
    internal class Task(val delayMs: Long, private val callback: () -> Unit) {
        @Volatile var pending = true
        fun action() {
            pending = false
            callback()
        }
    }
    val tasks = mutableListOf<Task>()
    var reject = false
    val latest: Task get() = synchronized(tasks) { tasks.last() }
    val pendingCount: Int get() = synchronized(tasks) { tasks.count { it.pending } }

    override fun schedule(delayMs: Long, action: () -> Unit): AndroidBoundedDeadlineHandle? {
        if (reject) return null
        val task = Task(delayMs, action)
        synchronized(tasks) { tasks += task }
        return object : AndroidBoundedDeadlineHandle {
            override fun cancelAndAwait(timeoutMs: Long): Boolean {
                task.pending = false
                return true
            }
        }
    }
}

private fun expiryExpectation(hashCharacter: String) = AndroidRoutePlanSnapshotExpectation(
    androidNetworkGeneration = 1L,
    networkGeneration = 1L,
    generation = 1L,
    contentSHA256 = "sha256:${hashCharacter.repeat(64)}",
    profileID = "profile-expiry",
    graphSHA256 = "sha256:${"b".repeat(64)}",
    policySHA256 = "sha256:${"c".repeat(64)}",
    networkContextID = "network:expiry",
    planCount = 1,
    droppedPlanCount = 0,
)

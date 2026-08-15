package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidControlV1ReplyOwnerTest {
    @Test
    fun `running callback timeout retires exact lane and fences its late return`() {
        val owner = owner(capacity = 2)
        val blocked = BlockingReplyAction()
        val replacement = RecordingReplyAction()

        assertTrue(owner.dispatch(11L, blocked) is AndroidControlV1ReplyAdmission.Accepted)
        assertTrue(blocked.entered.await(1, TimeUnit.SECONDS))
        assertTrue(owner.dispatch(12L, replacement) is AndroidControlV1ReplyAdmission.Accepted)

        assertTrue(replacement.delivered.await(1, TimeUnit.SECONDS))
        val recovered = owner.snapshot()
        assertEquals(AndroidControlV1ReplyOwnerState.Open, recovered.state)
        assertEquals(1L, recovered.runningTimeoutCount)
        assertEquals(1L, recovered.laneRotationCount)
        assertEquals(0, replacement.discardCount.get())

        blocked.release.countDown()
        assertTrue(waitUntil { owner.snapshot().lateCompletionCount == 1L })
        assertEquals(1, blocked.deliveryCount.get())
        assertEquals(0, blocked.discardCount.get())
        owner.seal()
        assertTrue(owner.awaitTermination(1_000L))
    }

    @Test
    fun `second permanent callback stall poisons owner and discards every pending payload`() {
        val owner = owner(capacity = 3)
        val first = BlockingReplyAction()
        val second = BlockingReplyAction()
        val pending = RecordingReplyAction()

        owner.dispatch(21L, first)
        assertTrue(first.entered.await(1, TimeUnit.SECONDS))
        owner.dispatch(22L, second)
        assertTrue(second.entered.await(1, TimeUnit.SECONDS))
        owner.dispatch(23L, pending)

        assertTrue(waitUntil { owner.snapshot().state == AndroidControlV1ReplyOwnerState.Poisoned })
        assertEquals(1L, owner.snapshot().laneExhaustionCount)
        assertTrue(waitUntil { pending.discardCount.get() == 1 })
        assertEquals(0, pending.deliveryCount.get())

        val rejected = RecordingReplyAction()
        val rejection = owner.dispatch(24L, rejected)
        assertTrue(rejection is AndroidControlV1ReplyAdmission.Rejected)
        assertEquals(1, rejected.discardCount.get())
        assertEquals(0, rejected.deliveryCount.get())

        first.release.countDown()
        second.release.countDown()
        assertTrue(waitUntil { owner.snapshot().lateCompletionCount == 2L })
        assertTrue(owner.awaitTermination(1_000L))
    }

    @Test
    fun `seal and termination wait stay bounded while exact callback ignores interruption`() {
        val owner = owner(capacity = 1, runningTimeoutMs = 25L)
        val blocked = BlockingReplyAction()
        owner.dispatch(31L, blocked)
        assertTrue(blocked.entered.await(1, TimeUnit.SECONDS))

        val closeStarted = System.nanoTime()
        owner.seal()
        val closeElapsedMs = TimeUnit.NANOSECONDS.toMillis(System.nanoTime() - closeStarted)
        assertTrue("seal blocked for ${closeElapsedMs}ms", closeElapsedMs < 100L)

        val waitStarted = System.nanoTime()
        assertFalse(owner.awaitTermination(30L))
        val waitElapsedMs = TimeUnit.NANOSECONDS.toMillis(System.nanoTime() - waitStarted)
        assertTrue("termination wait exceeded its hard bound: ${waitElapsedMs}ms", waitElapsedMs < 250L)

        blocked.release.countDown()
        assertTrue(owner.awaitTermination(1_000L))
        assertTrue(waitUntil { owner.snapshot().lateCompletionCount == 1L })
    }

    @Test
    fun `callback failure releases payload and does not poison later exact replies`() {
        val owner = owner(capacity = 2)
        val failed = RecordingReplyAction(failure = IllegalStateException("engine detached"))
        val healthy = RecordingReplyAction()

        owner.dispatch(41L, failed)
        assertTrue(failed.delivered.await(1, TimeUnit.SECONDS))
        assertTrue(waitUntil {
            owner.snapshot().lastTerminal?.kind == AndroidControlV1ReplyTerminalKind.CallbackFailed
        })
        assertEquals(AndroidControlV1ReplyOwnerState.Open, owner.snapshot().state)

        owner.dispatch(42L, healthy)
        assertTrue(healthy.delivered.await(1, TimeUnit.SECONDS))
        assertEquals(1, healthy.deliveryCount.get())
        owner.seal()
        assertTrue(owner.awaitTermination(1_000L))
    }

    private fun owner(
        capacity: Int,
        runningTimeoutMs: Long = 35L,
    ) = AndroidControlV1ReplyOwner(
        capacity = capacity,
        startGraceMs = 25L,
        runningTimeoutMs = runningTimeoutMs,
    )

    private open class RecordingReplyAction(
        private val failure: Throwable? = null,
    ) : AndroidControlV1ReplyAction {
        val delivered = CountDownLatch(1)
        val deliveryCount = AtomicInteger(0)
        val discardCount = AtomicInteger(0)
        private val released = AtomicBoolean(false)

        override fun deliver() {
            deliveryCount.incrementAndGet()
            delivered.countDown()
            try {
                failure?.let { throw it }
            } finally {
                assertTrue("reply payload released more than once", released.compareAndSet(false, true))
            }
        }

        override fun discardBeforeDelivery() {
            if (released.compareAndSet(false, true)) discardCount.incrementAndGet()
        }
    }

    private inner class BlockingReplyAction : AndroidControlV1ReplyAction {
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val deliveryCount = AtomicInteger(0)
        val discardCount = AtomicInteger(0)
        private val released = AtomicBoolean(false)

        override fun deliver() {
            deliveryCount.incrementAndGet()
            entered.countDown()
            awaitIgnoringInterrupts(release)
            assertTrue("reply payload released more than once", released.compareAndSet(false, true))
        }

        override fun discardBeforeDelivery() {
            if (released.compareAndSet(false, true)) discardCount.incrementAndGet()
        }
    }

    private fun awaitIgnoringInterrupts(latch: CountDownLatch) {
        var interrupted = false
        while (true) {
            try {
                latch.await()
                break
            } catch (_: InterruptedException) {
                interrupted = true
            }
        }
        if (interrupted) Thread.currentThread().interrupt()
    }

    private fun waitUntil(timeoutMs: Long = 1_000L, predicate: () -> Boolean): Boolean {
        val deadline = System.nanoTime() + TimeUnit.MILLISECONDS.toNanos(timeoutMs)
        while (System.nanoTime() < deadline) {
            if (predicate()) return true
            Thread.yield()
        }
        return predicate()
    }
}

package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidControlV1ReplyOwnerTest {
    @Test
    fun `running callback timeout retires exact lane and fences its late return`() {
        withOwner(capacity = 2) { fixture ->
            val owner = fixture.owner
            val blocked = fixture.blockingReply()
            val replacement = RecordingReplyAction()

            val first = owner.dispatch(11L, blocked)
            assertTrue(first is AndroidControlV1ReplyAdmission.Accepted)
            assertTrue(blocked.entered.await(1, TimeUnit.SECONDS))
            assertTrue(owner.dispatch(12L, replacement) is AndroidControlV1ReplyAdmission.Accepted)
            fixture.fireRunningDeadline((first as AndroidControlV1ReplyAdmission.Accepted).ticket)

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
    }

    @Test
    fun `second permanent callback stall poisons owner and discards every pending payload`() {
        withOwner(capacity = 3) { fixture ->
            val owner = fixture.owner
            val first = fixture.blockingReply()
            val second = fixture.blockingReply()
            val pending = RecordingReplyAction()

            val firstAdmission = owner.dispatch(21L, first)
            assertTrue(firstAdmission is AndroidControlV1ReplyAdmission.Accepted)
            assertTrue(first.entered.await(1, TimeUnit.SECONDS))
            val secondAdmission = owner.dispatch(22L, second)
            assertTrue(secondAdmission is AndroidControlV1ReplyAdmission.Accepted)
            fixture.fireRunningDeadline((firstAdmission as AndroidControlV1ReplyAdmission.Accepted).ticket)
            assertTrue(second.entered.await(1, TimeUnit.SECONDS))
            assertTrue(owner.dispatch(23L, pending) is AndroidControlV1ReplyAdmission.Accepted)
            fixture.fireRunningDeadline((secondAdmission as AndroidControlV1ReplyAdmission.Accepted).ticket)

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
    }

    @Test
    fun `seal and termination wait stay bounded while exact callback ignores interruption`() {
        withOwner(capacity = 1, runningTimeoutMs = 25L) { fixture ->
            val owner = fixture.owner
            val blocked = fixture.blockingReply()
            val admission = owner.dispatch(31L, blocked)
            assertTrue(admission is AndroidControlV1ReplyAdmission.Accepted)
            assertTrue(blocked.entered.await(1, TimeUnit.SECONDS))

            val closeStarted = System.nanoTime()
            owner.seal()
            val closeElapsedMs = TimeUnit.NANOSECONDS.toMillis(System.nanoTime() - closeStarted)
            assertTrue("seal blocked for ${closeElapsedMs}ms", closeElapsedMs < 100L)
            fixture.fireRunningDeadline((admission as AndroidControlV1ReplyAdmission.Accepted).ticket)
            assertEquals(1L, owner.snapshot().runningTimeoutCount)

            val waitStarted = System.nanoTime()
            assertFalse(owner.awaitTermination(30L))
            val waitElapsedMs = TimeUnit.NANOSECONDS.toMillis(System.nanoTime() - waitStarted)
            assertTrue("termination wait exceeded its hard bound: ${waitElapsedMs}ms", waitElapsedMs < 250L)

            blocked.release.countDown()
            assertTrue(owner.awaitTermination(1_000L))
            assertTrue(waitUntil { owner.snapshot().lateCompletionCount == 1L })
        }
    }

    @Test
    fun `callback failure releases payload and does not poison later exact replies`() {
        withOwner(capacity = 2) { fixture ->
            val owner = fixture.owner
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
    }

    private fun withOwner(
        capacity: Int,
        runningTimeoutMs: Long = 35L,
        test: (OwnerFixture) -> Unit,
    ) {
        val fixture = OwnerFixture(capacity, runningTimeoutMs)
        var primary: Throwable? = null
        try {
            test(fixture)
        } catch (failure: Throwable) {
            primary = failure
            throw failure
        } finally {
            try {
                fixture.close()
            } catch (cleanupFailure: Throwable) {
                if (primary == null) throw cleanupFailure
                if (primary !== cleanupFailure) primary.addSuppressed(cleanupFailure)
            }
        }
    }

    private inner class OwnerFixture(capacity: Int, private val runningTimeoutMs: Long) {
        private val clock = AtomicLong(0L)
        private val deadlines = ManualDeadlines(clock, capacity * 2)
        private val blockingReplies = mutableListOf<BlockingReplyAction>()
        val owner = AndroidControlV1ReplyOwner(
            capacity = capacity,
            startGraceMs = 25L,
            runningTimeoutMs = runningTimeoutMs,
            elapsedMs = clock::get,
            execution = AndroidControlV1ReplyBoundedExecutionPort(capacity),
            deadlines = deadlines,
        )

        fun blockingReply() = BlockingReplyAction().also(blockingReplies::add)

        fun fireRunningDeadline(ticket: AndroidControlV1ReplyTicket) {
            // Callback entry is witnessed before advancing the original logical deadline.
            // The actual bounded lane still owns interruption, retirement and replacement.
            assertEquals(ticket, owner.snapshot().running)
            deadlines.fireNext(runningTimeoutMs)
        }

        fun close() {
            blockingReplies.forEach { it.release.countDown() }
            owner.seal()
            assertTrue("reply fixture resources did not terminate", owner.awaitTermination(1_000L))
        }
    }

    private class ManualDeadlines(
        private val clock: AtomicLong,
        private val capacity: Int,
    ) : AndroidControlV1ReplyDeadlinePort {
        private val lock = Any()
        private val tasks = mutableListOf<ManualDeadline>()
        private var closed = false

        override fun schedule(delayMs: Long, action: () -> Unit): AndroidBoundedDeadlineHandle? =
            synchronized(lock) {
                if (closed || tasks.count { it.pending } >= capacity) {
                    null
                } else {
                    ManualDeadline(delayMs, clock.get() + delayMs, action).also(tasks::add)
                }
            }

        fun fireNext(expectedDelayMs: Long) {
            val next = synchronized(lock) {
                checkNotNull(tasks.filter { it.pending }.minByOrNull { it.dueMs }) {
                    "no original deadline is pending"
                }
            }
            assertEquals("unexpected original deadline", expectedDelayMs, next.delayMs)
            assertTrue("logical deadline regressed", next.dueMs >= clock.get())
            clock.set(next.dueMs)
            next.fire()
        }

        override fun shutdownNow() {
            val cancelled = synchronized(lock) {
                closed = true
                tasks.toList()
            }
            cancelled.forEach { it.cancelAndAwait(0L) }
        }

        override fun awaitTermination(timeoutMs: Long): Boolean {
            val all = synchronized(lock) {
                if (!closed) return false
                tasks.toList()
            }
            val deadline = System.nanoTime() + TimeUnit.MILLISECONDS.toNanos(timeoutMs)
            return all.all { task ->
                task.awaitFinished((deadline - System.nanoTime()).coerceAtLeast(0L))
            }
        }

        private class ManualDeadline(
            val delayMs: Long,
            val dueMs: Long,
            private val action: () -> Unit,
        ) : AndroidBoundedDeadlineHandle {
            private val claimed = AtomicBoolean(false)
            private val finished = CountDownLatch(1)
            @Volatile private var runningThread: Thread? = null
            val pending: Boolean get() = !claimed.get()

            fun fire() {
                check(claimed.compareAndSet(false, true)) { "original deadline was already consumed" }
                runningThread = Thread.currentThread()
                try {
                    action()
                } finally {
                    finished.countDown()
                    runningThread = null
                }
            }

            override fun cancelAndAwait(timeoutMs: Long): Boolean {
                if (claimed.compareAndSet(false, true)) finished.countDown()
                if (runningThread === Thread.currentThread()) return true
                return finished.await(timeoutMs, TimeUnit.MILLISECONDS)
            }

            fun awaitFinished(timeoutNanos: Long): Boolean =
                finished.await(timeoutNanos, TimeUnit.NANOSECONDS)
        }
    }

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

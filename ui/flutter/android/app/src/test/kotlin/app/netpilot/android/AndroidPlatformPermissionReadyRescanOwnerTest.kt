package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.ExecutionException
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNotSame
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformPermissionReadyRescanOwnerTest {
    @Test
    fun `active permission rescans coalesce onto one exact future and successor gets a new ticket`() {
        val execution = FakeExecutionPort()
        val deadlines = FakeDeadlinePort()
        val scheduler = scheduler(execution, deadlines)
        val calls = AtomicInteger()
        val firstResult = scanResult(1)
        val laterResult = scanResult(2)
        try {
            val first = scheduler.submit {
                calls.incrementAndGet()
                firstResult
            }
            val firstTicket = checkNotNull(scheduler.snapshot().active).ticket
            val joined = scheduler.submit {
                error("coalesced permission rescan retained a second scan lambda")
            }

            assertSame(first, joined)
            assertEquals(1, execution.submittedCount)
            assertEquals(1, scheduler.snapshot().coalescedCount)

            execution.run(0)

            assertSame(firstResult, first.get(1, TimeUnit.SECONDS))
            assertSame(firstResult, joined.get(1, TimeUnit.SECONDS))
            assertEquals(1, calls.get())

            val successor = scheduler.submit {
                calls.incrementAndGet()
                laterResult
            }
            val successorTicket = checkNotNull(scheduler.snapshot().active).ticket
            assertNotSame(first, successor)
            assertEquals(firstTicket.ownerGeneration, successorTicket.ownerGeneration)
            assertTrue(successorTicket.requestID > firstTicket.requestID)

            execution.run(1)

            assertSame(laterResult, successor.get(1, TimeUnit.SECONDS))
            assertEquals(2, calls.get())
            assertEquals(2, scheduler.snapshot().acceptedCount)
        } finally {
            assertTrue(scheduler.closeForTests())
        }
    }

    @Test
    fun `accepted rescan that never starts poisons generation and is never replayed`() {
        val execution = FakeExecutionPort()
        val deadlines = FakeDeadlinePort()
        val scheduler = scheduler(execution, deadlines)
        val calls = AtomicInteger()
        try {
            val future = scheduler.submit {
                calls.incrementAndGet()
                scanResult(1)
            }
            val ticket = checkNotNull(scheduler.snapshot().active).ticket

            deadlines.fire(0)

            val failure = futureFailure(future)
            assertTrue(failure is AndroidPlatformPermissionReadyRescanException)
            assertEquals(
                AndroidPlatformPermissionReadyRescanTerminalKind.StartTimedOutBeforeScan,
                (failure as AndroidPlatformPermissionReadyRescanException).terminal.kind,
            )
            assertEquals(ticket, failure.terminal.ticket)
            assertEquals(0, calls.get())
            assertEquals(1, execution.removedCount)
            assertEquals(1, execution.neverStartedRecoveryCount)
            assertEquals(
                AndroidPlatformPermissionReadyRescanOwnerState.Poisoned,
                scheduler.snapshot().state,
            )

            val rejected = scheduler.submit {
                calls.incrementAndGet()
                scanResult(2)
            }
            val rejection = futureFailure(rejected)
                as AndroidPlatformPermissionReadyRescanException
            assertEquals(
                AndroidPlatformPermissionReadyRescanTerminalKind.RejectedOwnerPoisoned,
                rejection.terminal.kind,
            )
            assertEquals(0, calls.get())
        } finally {
            assertTrue(scheduler.closeForTests())
        }
    }

    @Test
    fun `running timeout retires exact lane and late scan cannot reopen or settle successor`() {
        val execution = FakeExecutionPort()
        val deadlines = FakeDeadlinePort()
        val scheduler = scheduler(execution, deadlines)
        val scanStarted = CountDownLatch(1)
        val releaseScan = CountDownLatch(1)
        val calls = AtomicInteger()
        try {
            val future = scheduler.submit {
                calls.incrementAndGet()
                scanStarted.countDown()
                awaitIgnoringInterrupt(releaseScan)
                scanResult(1)
            }
            val physical = Thread { execution.run(0) }.apply { start() }
            assertTrue(scanStarted.await(1, TimeUnit.SECONDS))
            assertTrue(deadlines.awaitEntries(2))
            val ticket = checkNotNull(scheduler.snapshot().active).ticket

            deadlines.fire(1)

            val failure = futureFailure(future)
                as AndroidPlatformPermissionReadyRescanException
            assertEquals(
                AndroidPlatformPermissionReadyRescanTerminalKind.RunningTimedOutOutcomeUnknown,
                failure.terminal.kind,
            )
            val timedOut = scheduler.snapshot()
            assertEquals(AndroidPlatformPermissionReadyRescanOwnerState.Poisoned, timedOut.state)
            assertEquals(ticket.ownerGeneration + 1L, timedOut.ownerGeneration)
            assertEquals(1, timedOut.runningTimeoutCount)
            assertEquals(1, timedOut.laneRotationCount)
            assertEquals(1, execution.unresponsiveRecoveryCount)

            val rejected = scheduler.submit {
                calls.incrementAndGet()
                scanResult(2)
            }
            assertTrue(futureFailure(rejected) is AndroidPlatformPermissionReadyRescanException)
            assertEquals(1, calls.get())

            releaseScan.countDown()
            physical.join(1_000)
            assertFalse(physical.isAlive)
            val late = scheduler.snapshot()
            assertEquals(AndroidPlatformPermissionReadyRescanOwnerState.Poisoned, late.state)
            assertEquals(1, late.lateCompletionCount)
            assertNotNull(late.lastLateCompletion)
            assertEquals(ticket, late.lastLateCompletion?.ticket)
            assertEquals(
                AndroidPlatformPermissionReadyRescanTerminalKind.Succeeded,
                late.lastLateCompletion?.kind,
            )
        } finally {
            releaseScan.countDown()
            assertTrue(scheduler.closeForTests())
        }
    }

    @Test
    fun `scan failure after possible scheduling poisons owner and preserves original failure`() {
        val execution = FakeExecutionPort()
        val deadlines = FakeDeadlinePort()
        val scheduler = scheduler(execution, deadlines)
        val original = IllegalStateException("Ready wake scheduling failed after submission")
        val calls = AtomicInteger()
        try {
            val future = scheduler.submit {
                calls.incrementAndGet()
                throw original
            }

            execution.run(0)

            assertSame(original, futureFailure(future))
            val failed = scheduler.snapshot()
            assertEquals(AndroidPlatformPermissionReadyRescanOwnerState.Poisoned, failed.state)
            assertEquals(1, failed.actionFailureCount)
            assertEquals(1, failed.laneRotationCount)
            assertEquals(
                AndroidPlatformPermissionReadyRescanTerminalKind.ActionFailedOutcomeUnknown,
                failed.poisonTerminal?.kind,
            )

            val rejected = scheduler.submit {
                calls.incrementAndGet()
                scanResult(2)
            }
            assertTrue(futureFailure(rejected) is AndroidPlatformPermissionReadyRescanException)
            assertEquals(1, calls.get())
        } finally {
            assertTrue(scheduler.closeForTests())
        }
    }

    @Test
    fun `synchronous execution is fenced before Store scan and poisons the broken owner`() {
        val execution = FakeExecutionPort(runInline = true)
        val deadlines = FakeDeadlinePort()
        val reports = mutableListOf<Throwable>()
        val scheduler = scheduler(execution, deadlines, reports)
        val calls = AtomicInteger()
        try {
            val future = scheduler.submit {
                calls.incrementAndGet()
                scanResult(1)
            }

            val failure = futureFailure(future)
            assertTrue(failure is AndroidPlatformDurableOutboxSynchronousExecutionException)
            assertEquals(0, calls.get())
            assertEquals(1, reports.size)
            assertSame(failure, reports.single())
            assertEquals(
                AndroidPlatformPermissionReadyRescanOwnerState.Poisoned,
                scheduler.snapshot().state,
            )
            assertEquals(
                AndroidPlatformPermissionReadyRescanTerminalKind.SynchronousExecutionRejected,
                scheduler.snapshot().poisonTerminal?.kind,
            )
        } finally {
            assertTrue(scheduler.closeForTests())
        }
    }

    private class FakeExecutionPort(
        private val runInline: Boolean = false,
        private val recoveryResult: AndroidBoundedAsyncRecoveryResult =
            AndroidBoundedAsyncRecoveryResult.Rotated,
    ) : AndroidPlatformPermissionReadyRescanExecutionPort {
        private val submitted = mutableListOf<AndroidBoundedAsyncTask>()

        @Volatile
        var removedCount = 0
            private set

        @Volatile
        var neverStartedRecoveryCount = 0
            private set

        @Volatile
        var unresponsiveRecoveryCount = 0
            private set

        val submittedCount: Int
            @Synchronized get() = submitted.size

        @Synchronized
        override fun execute(task: AndroidBoundedAsyncTask) {
            submitted += task
            if (runInline) task.run()
        }

        @Synchronized
        override fun remove(task: AndroidBoundedAsyncTask): Boolean {
            removedCount += 1
            return true
        }

        @Synchronized
        override fun recoverAfterNeverStartedTask(
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult {
            neverStartedRecoveryCount += 1
            return recoveryResult
        }

        @Synchronized
        override fun recoverAfterUnresponsiveTask(
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult {
            unresponsiveRecoveryCount += 1
            return recoveryResult
        }

        override fun taskFinished(task: AndroidBoundedAsyncTask) = Unit

        override fun shutdownNow(): List<Runnable> = emptyList()

        override fun awaitTermination(timeoutMs: Long): Boolean = true

        fun run(index: Int) = synchronized(this) { submitted[index] }.run()
    }

    private class FakeDeadlinePort : AndroidPlatformPermissionReadyRescanDeadlinePort {
        data class Entry(
            val action: () -> Unit,
            @Volatile var cancelled: Boolean = false,
        )

        private val entries = mutableListOf<Entry>()

        @Synchronized
        override fun schedule(
            delayMs: Long,
            action: () -> Unit,
        ): AndroidBoundedDeadlineHandle {
            val entry = Entry(action)
            entries += entry
            return object : AndroidBoundedDeadlineHandle {
                override fun cancelAndAwait(timeoutMs: Long): Boolean {
                    entry.cancelled = true
                    return true
                }
            }
        }

        override fun shutdownNow() = Unit

        override fun awaitTermination(timeoutMs: Long): Boolean = true

        fun fire(index: Int) {
            val entry = synchronized(this) { entries[index] }
            if (!entry.cancelled) entry.action()
        }

        fun awaitEntries(expected: Int): Boolean {
            val deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(1)
            while (System.nanoTime() < deadline) {
                if (synchronized(this) { entries.size >= expected }) return true
                Thread.yield()
            }
            return false
        }
    }

    private companion object {
        fun scheduler(
            execution: FakeExecutionPort,
            deadlines: FakeDeadlinePort,
            reports: MutableList<Throwable> = mutableListOf(),
        ) = AndroidPlatformStateProcessPermissionReadyRescanScheduler(
            startTimeoutMs = 1_000,
            runningTimeoutMs = 1_000,
            execution = execution,
            deadlines = deadlines,
            reporter = AndroidPlatformStateProcessPermissionReadyRescanReporter(reports::add),
        )

        fun futureFailure(
            future: java.util.concurrent.Future<AndroidPlatformOutboxProcessStartScan>,
        ): Throwable {
            val wrapper = try {
                future.get(1, TimeUnit.SECONDS)
                throw AssertionError("permission Ready rescan unexpectedly succeeded")
            } catch (failure: ExecutionException) {
                failure
            }
            return checkNotNull(wrapper.cause)
        }

        fun awaitIgnoringInterrupt(latch: CountDownLatch) {
            while (latch.count > 0) {
                try {
                    latch.await()
                } catch (_: InterruptedException) {
                    // Fault injection: model a Store/scheduler boundary that ignores interruption.
                }
            }
        }

        fun scanResult(generation: Long): AndroidPlatformOutboxProcessStartScan =
            AndroidPlatformOutboxProcessStartScan(
                scannedHostStateVersion = AndroidHostStateVersion(
                    "h1:${"1".repeat(32)}",
                    generation,
                ),
                readyTickets = emptyList(),
                scheduledTickets = emptyList(),
                duplicatePendingTickets = emptyList(),
                activeClaims = emptyList(),
                reconciliationRequired = emptyList(),
                scheduleFailures = emptyList(),
            )
    }
}

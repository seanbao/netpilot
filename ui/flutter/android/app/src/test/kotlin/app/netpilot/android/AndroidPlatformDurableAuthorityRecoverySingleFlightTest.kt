package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.ExecutionException
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformDurableAuthorityRecoverySingleFlightTest {
    @Test
    fun `concurrent callers join one exact successful ticket then a successor owns a new ticket`() {
        val execution = FakeExecutionPort()
        val deadlines = FakeDeadlinePort()
        val owner = owner(execution, deadlines)
        val calls = AtomicInteger()
        val shared = recoveryNowResult(1)
        val successor = recoveryNowResult(2)
        val callers = Executors.newFixedThreadPool(3)
        try {
            val first = callers.submit<AndroidPlatformOutboxProcessRecoveryNow> {
                owner.recover {
                    calls.incrementAndGet()
                    shared
                }
            }
            assertTrue(execution.awaitSubmitted(1))
            val firstTicket = checkNotNull(owner.snapshot().active).ticket
            val joined = callers.submit<AndroidPlatformOutboxProcessRecoveryNow> {
                owner.recover {
                    error("joined recovery caller became a physical owner")
                }
            }
            assertTrue(awaitCondition { owner.snapshot().joinedCount == 1L })

            execution.run(0)

            assertSame(shared, first.get(5, TimeUnit.SECONDS))
            assertSame(shared, joined.get(5, TimeUnit.SECONDS))
            assertEquals(1, calls.get())
            assertEquals(
                AndroidPlatformDurableAuthorityRecoveryTerminalKind.Succeeded,
                owner.snapshot().lastTerminal?.kind,
            )

            val later = callers.submit<AndroidPlatformOutboxProcessRecoveryNow> {
                owner.recover {
                    calls.incrementAndGet()
                    successor
                }
            }
            assertTrue(execution.awaitSubmitted(2))
            val successorTicket = checkNotNull(owner.snapshot().active).ticket
            assertEquals(firstTicket.ownerGeneration, successorTicket.ownerGeneration)
            assertTrue(successorTicket.requestID > firstTicket.requestID)

            execution.run(1)

            assertSame(successor, later.get(5, TimeUnit.SECONDS))
            assertEquals(2, calls.get())
            assertEquals(2, owner.snapshot().acceptedCount)
        } finally {
            callers.shutdownNow()
            assertTrue(owner.closeForTests())
        }
    }

    @Test
    fun `accepted task that never starts poisons its generation without running persistence`() {
        val execution = FakeExecutionPort()
        val deadlines = FakeDeadlinePort()
        val owner = owner(execution, deadlines)
        val calls = AtomicInteger()
        val caller = Executors.newSingleThreadExecutor()
        try {
            val recovery = caller.submit<AndroidPlatformOutboxProcessRecoveryNow> {
                owner.recover {
                    calls.incrementAndGet()
                    recoveryNowResult(1)
                }
            }
            assertTrue(execution.awaitSubmitted(1))
            val originalTicket = checkNotNull(owner.snapshot().active).ticket

            deadlines.fire(0)

            val failure = futureFailure(recovery)
            assertTrue(failure is AndroidPlatformDurableAuthorityRecoveryException)
            assertEquals(
                AndroidPlatformDurableAuthorityRecoveryTerminalKind.StartTimedOutBeforeOperation,
                (failure as AndroidPlatformDurableAuthorityRecoveryException).terminal.kind,
            )
            assertEquals(originalTicket, failure.terminal.ticket)
            assertEquals(0, calls.get())
            assertEquals(1, execution.removedCount)
            assertEquals(1, execution.neverStartedRecoveryCount)
            assertEquals(
                AndroidPlatformDurableAuthorityRecoveryOwnerState.Poisoned,
                owner.snapshot().state,
            )

            val rejected = assertThrows(AndroidPlatformDurableAuthorityRecoveryException::class.java) {
                owner.recover {
                    calls.incrementAndGet()
                    recoveryNowResult(2)
                }
            }
            assertEquals(
                AndroidPlatformDurableAuthorityRecoveryTerminalKind.RejectedOwnerPoisoned,
                rejected.terminal.kind,
            )
            assertEquals(0, calls.get())
        } finally {
            caller.shutdownNow()
            assertTrue(owner.closeForTests())
        }
    }

    @Test
    fun `running timeout retires exact lane and late completion cannot reopen or settle a successor`() {
        val execution = FakeExecutionPort()
        val deadlines = FakeDeadlinePort()
        val owner = owner(execution, deadlines)
        val actionStarted = CountDownLatch(1)
        val releaseAction = CountDownLatch(1)
        val calls = AtomicInteger()
        val caller = Executors.newSingleThreadExecutor()
        try {
            val recovery = caller.submit<AndroidPlatformOutboxProcessRecoveryNow> {
                owner.recover {
                    calls.incrementAndGet()
                    actionStarted.countDown()
                    awaitIgnoringInterrupt(releaseAction)
                    recoveryNowResult(1)
                }
            }
            assertTrue(execution.awaitSubmitted(1))
            val physical = Thread { execution.run(0) }.apply { start() }
            assertTrue(actionStarted.await(2, TimeUnit.SECONDS))
            assertTrue(deadlines.awaitEntries(2))
            val originalTicket = checkNotNull(owner.snapshot().active).ticket

            deadlines.fire(1)

            val failure = futureFailure(recovery)
            assertTrue(failure is AndroidPlatformDurableAuthorityRecoveryException)
            assertEquals(
                AndroidPlatformDurableAuthorityRecoveryTerminalKind.RunningTimedOutOutcomeUnknown,
                (failure as AndroidPlatformDurableAuthorityRecoveryException).terminal.kind,
            )
            val timedOut = owner.snapshot()
            assertEquals(AndroidPlatformDurableAuthorityRecoveryOwnerState.Poisoned, timedOut.state)
            assertEquals(originalTicket.ownerGeneration + 1L, timedOut.ownerGeneration)
            assertEquals(1, timedOut.runningTimeoutCount)
            assertEquals(1, timedOut.laneRotationCount)
            assertEquals(1, execution.unresponsiveRecoveryCount)

            val rejected = assertThrows(AndroidPlatformDurableAuthorityRecoveryException::class.java) {
                owner.recover {
                    calls.incrementAndGet()
                    recoveryNowResult(2)
                }
            }
            assertEquals(
                AndroidPlatformDurableAuthorityRecoveryTerminalKind.RejectedOwnerPoisoned,
                rejected.terminal.kind,
            )
            assertEquals(1, calls.get())

            releaseAction.countDown()
            physical.join(2_000)
            assertFalse(physical.isAlive)
            val late = owner.snapshot()
            assertEquals(AndroidPlatformDurableAuthorityRecoveryOwnerState.Poisoned, late.state)
            assertEquals(1, late.lateCompletionCount)
            assertNotNull(late.lastLateCompletion)
            assertEquals(originalTicket, late.lastLateCompletion?.ticket)
            assertEquals(
                AndroidPlatformDurableAuthorityRecoveryTerminalKind.Succeeded,
                late.lastLateCompletion?.kind,
            )
            assertEquals(
                AndroidPlatformDurableAuthorityRecoveryTerminalKind.RunningTimedOutOutcomeUnknown,
                late.poisonTerminal?.kind,
            )
        } finally {
            releaseAction.countDown()
            caller.shutdownNow()
            assertTrue(owner.closeForTests())
        }
    }

    @Test
    fun `failure after possible persistent mutation is shared then permanently poisons replay`() {
        val execution = FakeExecutionPort()
        val deadlines = FakeDeadlinePort()
        val owner = owner(execution, deadlines)
        val original = IllegalStateException("persistent recovery failed after commit")
        val calls = AtomicInteger()
        val callers = Executors.newFixedThreadPool(2)
        try {
            val first = callers.submit<AndroidPlatformOutboxProcessRecoveryNow> {
                owner.recover {
                    calls.incrementAndGet()
                    throw original
                }
            }
            assertTrue(execution.awaitSubmitted(1))
            val joined = callers.submit<AndroidPlatformOutboxProcessRecoveryNow> {
                owner.recover { error("joined recovery caller replayed persistence") }
            }
            assertTrue(awaitCondition { owner.snapshot().joinedCount == 1L })

            execution.run(0)

            assertSame(original, futureFailure(first))
            assertSame(original, futureFailure(joined))
            assertEquals(1, calls.get())
            val failed = owner.snapshot()
            assertEquals(AndroidPlatformDurableAuthorityRecoveryOwnerState.Poisoned, failed.state)
            assertEquals(1, failed.actionFailureCount)
            assertEquals(1, failed.laneRotationCount)
            assertEquals(
                AndroidPlatformDurableAuthorityRecoveryTerminalKind.ActionFailedOutcomeUnknown,
                failed.poisonTerminal?.kind,
            )

            assertThrows(AndroidPlatformDurableAuthorityRecoveryException::class.java) {
                owner.recover {
                    calls.incrementAndGet()
                    recoveryNowResult(2)
                }
            }
            assertEquals(1, calls.get())
        } finally {
            callers.shutdownNow()
            assertTrue(owner.closeForTests())
        }
    }

    @Test
    fun `operation cannot start when its running deadline is rejected`() {
        val execution = FakeExecutionPort()
        val deadlines = FakeDeadlinePort(rejectScheduleNumber = 2)
        val owner = owner(execution, deadlines)
        val calls = AtomicInteger()
        val caller = Executors.newSingleThreadExecutor()
        try {
            val recovery = caller.submit<AndroidPlatformOutboxProcessRecoveryNow> {
                owner.recover {
                    calls.incrementAndGet()
                    recoveryNowResult(1)
                }
            }
            assertTrue(execution.awaitSubmitted(1))

            execution.run(0)

            val failure = futureFailure(recovery)
            assertTrue(failure is AndroidPlatformDurableAuthorityRecoveryException)
            assertEquals(
                AndroidPlatformDurableAuthorityRecoveryTerminalKind
                    .RunningDeadlineRejectedBeforeOperation,
                (failure as AndroidPlatformDurableAuthorityRecoveryException).terminal.kind,
            )
            assertEquals(0, calls.get())
            assertEquals(
                AndroidPlatformDurableAuthorityRecoveryOwnerState.Poisoned,
                owner.snapshot().state,
            )
        } finally {
            caller.shutdownNow()
            assertTrue(owner.closeForTests())
        }
    }

    private class FakeExecutionPort(
        private val recoveryResult: AndroidBoundedAsyncRecoveryResult =
            AndroidBoundedAsyncRecoveryResult.Rotated,
    ) : AndroidPlatformDurableAuthorityRecoveryExecutionPort {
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

        @Synchronized
        override fun execute(task: AndroidBoundedAsyncTask) {
            submitted += task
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

        fun awaitSubmitted(expected: Int): Boolean = awaitCondition {
            synchronized(this) { submitted.size >= expected }
        }
    }

    private class FakeDeadlinePort(
        private val rejectScheduleNumber: Int? = null,
    ) : AndroidPlatformDurableAuthorityRecoveryDeadlinePort {
        data class Entry(
            val action: () -> Unit,
            @Volatile var cancelled: Boolean = false,
        )

        private val entries = mutableListOf<Entry>()
        private var scheduleCalls = 0

        @Synchronized
        override fun schedule(
            delayMs: Long,
            action: () -> Unit,
        ): AndroidBoundedDeadlineHandle? {
            scheduleCalls += 1
            if (scheduleCalls == rejectScheduleNumber) return null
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

        fun awaitEntries(expected: Int): Boolean = awaitCondition {
            synchronized(this) { entries.size >= expected }
        }
    }

    private companion object {
        fun owner(
            execution: FakeExecutionPort,
            deadlines: FakeDeadlinePort,
        ) = AndroidPlatformDurableAuthorityRecoverySingleFlight(
            startTimeoutMs = 1_000,
            runningTimeoutMs = 1_000,
            execution = execution,
            deadlines = deadlines,
        )

        fun futureFailure(
            future: java.util.concurrent.Future<AndroidPlatformOutboxProcessRecoveryNow>,
        ): Throwable {
            val wrapper = assertThrows(ExecutionException::class.java) {
                future.get(5, TimeUnit.SECONDS)
            }
            return checkNotNull(wrapper.cause)
        }

        fun awaitCondition(condition: () -> Boolean): Boolean {
            val deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(2)
            while (System.nanoTime() < deadline) {
                if (condition()) return true
                Thread.yield()
            }
            return condition()
        }

        fun awaitIgnoringInterrupt(latch: CountDownLatch) {
            while (latch.count > 0) {
                try {
                    latch.await()
                } catch (_: InterruptedException) {
                    // Fault injection: model persistence code that ignores cooperative cancellation.
                }
            }
        }

        fun recoveryNowResult(generation: Long): AndroidPlatformOutboxProcessRecoveryNow {
            val version = AndroidHostStateVersion("h1:${"1".repeat(32)}", generation)
            val readyScan = AndroidPlatformOutboxProcessStartScan(
                scannedHostStateVersion = version,
                readyTickets = emptyList(),
                scheduledTickets = emptyList(),
                duplicatePendingTickets = emptyList(),
                activeClaims = emptyList(),
                reconciliationRequired = emptyList(),
                scheduleFailures = emptyList(),
            )
            return AndroidPlatformOutboxProcessRecoveryNow(
                readyScan = readyScan,
                reconciliationReport = AndroidPlatformOutboxReconciliationReport(
                    initialHostStateVersion = version,
                    finalHostStateVersion = version,
                    authoritySnapshotCount = 1,
                    eligibleEffectCount = 0,
                    truncatedEffectCount = 0,
                    activeClaimCount = 0,
                    earliestActiveClaimLeaseUntilUnixMs = null,
                    events = emptyList(),
                    aborted = false,
                ),
            )
        }
    }
}

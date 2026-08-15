package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerTest {
    @Test
    fun `admission owns exactly two lanes and rejects overflow before acceptance`() {
        val execution = FakeExecutionPort(laneCount = 2)
        val deadlines = FakeDeadlinePort()
        val terminals = mutableListOf<AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal>()
        val owner = owner(execution, deadlines, terminals)

        assertTrue(owner.dispatch("a") { acknowledged(1) })
        assertTrue(owner.dispatch("b") { acknowledged(2) })
        assertFalse(owner.dispatch("overflow") { acknowledged(3) })

        val snapshot = owner.snapshot()
        assertEquals(AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerState.Open, snapshot.state)
        assertEquals(2, snapshot.active.size)
        assertEquals(2, snapshot.acceptedCount)
        assertEquals(1, snapshot.rejectedCount)
        assertEquals(
            AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.RejectedCapacity,
            terminals.single().kind,
        )
    }

    @Test
    fun `deadline rejection is a synchronous non-admission with no retained task`() {
        val execution = FakeExecutionPort(laneCount = 2)
        val deadlines = FakeDeadlinePort(rejectScheduleNumber = 1)
        val terminals = mutableListOf<AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal>()
        val owner = owner(execution, deadlines, terminals)

        assertFalse(owner.dispatch("deadline-rejected") { acknowledged(1) })

        assertTrue(owner.snapshot().active.isEmpty())
        assertTrue(execution.submitted.isEmpty())
        assertEquals(
            AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.RejectedDeadlineLane,
            terminals.single().kind,
        )
    }

    @Test
    fun `execution rejection cancels its admitted deadline and releases capacity`() {
        val execution = FakeExecutionPort(laneCount = 2, rejectExecution = true)
        val deadlines = FakeDeadlinePort()
        val terminals = mutableListOf<AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal>()
        val owner = owner(execution, deadlines, terminals)

        assertFalse(owner.dispatch("execution-rejected") { acknowledged(1) })

        assertTrue(owner.snapshot().active.isEmpty())
        assertTrue(deadlines.entries.single().cancelled)
        assertEquals(
            AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.RejectedExecutionLane,
            terminals.single().kind,
        )
    }

    @Test
    fun `accepted never run poisons owner and fences every other pending request`() {
        val execution = FakeExecutionPort(laneCount = 2)
        val deadlines = FakeDeadlinePort()
        val terminals = mutableListOf<AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal>()
        val owner = owner(execution, deadlines, terminals)

        assertTrue(owner.dispatch("never-runs") { acknowledged(1) })
        assertTrue(owner.dispatch("also-pending") { acknowledged(2) })
        deadlines.fire(0)

        val poisoned = owner.snapshot()
        assertEquals(
            AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerState.Poisoned,
            poisoned.state,
        )
        assertTrue(poisoned.active.isEmpty())
        assertEquals(1, poisoned.startTimeoutCount)
        assertEquals(2, execution.removed.size)
        assertEquals(
            listOf(
                AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.StartTimedOut,
                AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.OwnerPoisonedBeforeStart,
            ),
            terminals.map { it.kind },
        )

        assertFalse(owner.dispatch("after-poison") { acknowledged(3) })
        assertEquals(
            AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.RejectedOwnerPoisoned,
            terminals.last().kind,
        )
    }

    @Test
    fun `running deadline must be installed before action is allowed to execute`() {
        val execution = FakeExecutionPort(laneCount = 2)
        val deadlines = FakeDeadlinePort(rejectScheduleNumber = 2)
        val terminals = mutableListOf<AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal>()
        var actionCalls = 0
        val owner = owner(execution, deadlines, terminals)

        assertTrue(owner.dispatch("no-running-deadline") {
            actionCalls += 1
            acknowledged(1)
        })
        execution.run(0)

        assertEquals(0, actionCalls)
        assertEquals(
            AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerState.Poisoned,
            owner.snapshot().state,
        )
        assertEquals(
            AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind
                .RunningDeadlineRejectedBeforeAction,
            terminals.single().kind,
        )
    }

    @Test
    fun `running timeout rotates exact lane poisons owner and fences late completion`() {
        val execution = FakeExecutionPort(laneCount = 2)
        val deadlines = FakeDeadlinePort()
        val terminals = mutableListOf<AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal>()
        val actionStarted = CountDownLatch(1)
        val releaseAction = CountDownLatch(1)
        val owner = owner(execution, deadlines, terminals)

        assertTrue(owner.dispatch("stuck") {
            actionStarted.countDown()
            awaitIgnoringInterrupt(releaseAction)
            acknowledged(1)
        })
        val physical = Thread { execution.run(0) }.apply { start() }
        assertTrue(actionStarted.await(2, TimeUnit.SECONDS))
        assertTrue(deadlines.awaitEntries(2))

        deadlines.fire(1)

        val timedOut = owner.snapshot()
        assertEquals(
            AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerState.Poisoned,
            timedOut.state,
        )
        assertEquals(1, timedOut.runningTimeoutCount)
        assertEquals(1, timedOut.laneRotationCount)
        assertEquals(listOf(0), execution.recoveredLaneIndexes)
        assertEquals(
            AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind
                .RunningTimedOutOutcomeUnknown,
            terminals.single().kind,
        )

        releaseAction.countDown()
        physical.join(2_000)
        assertFalse(physical.isAlive)
        val late = owner.snapshot()
        assertEquals(1, late.lateCompletionCount)
        assertNotNull(late.lastLateCompletion)
        assertEquals(
            AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.Acknowledged,
            late.lastLateCompletion?.kind,
        )
        assertEquals(1, terminals.size)
    }

    @Test
    fun `acknowledged and unacknowledged outcomes release lane with exact terminal`() {
        val execution = FakeExecutionPort(laneCount = 2)
        val deadlines = FakeDeadlinePort()
        val terminals = mutableListOf<AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal>()
        val owner = owner(execution, deadlines, terminals)

        assertTrue(owner.dispatch("ack") { acknowledged(1) })
        execution.run(0)
        assertTrue(owner.dispatch("timeout") {
            AndroidDurableRecoveryForegroundTakeoverOutcome.TimedOut(2)
        })
        execution.run(1)

        assertEquals(
            listOf(
                AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.Acknowledged,
                AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.NotAcknowledged,
            ),
            terminals.map { it.kind },
        )
        assertTrue(owner.snapshot().active.isEmpty())
        assertEquals(AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerState.Open, owner.snapshot().state)
    }

    @Test
    fun `action failure after possible Service launch poisons owner and retires exact lane`() {
        val execution = FakeExecutionPort(laneCount = 2)
        val deadlines = FakeDeadlinePort()
        val terminals = mutableListOf<AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal>()
        val owner = owner(execution, deadlines, terminals)

        assertTrue(owner.dispatch("throws") { error("launcher failed") })
        execution.run(0)

        val snapshot = owner.snapshot()
        assertEquals(
            AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerState.Poisoned,
            snapshot.state,
        )
        assertEquals(1, snapshot.actionFailureCount)
        assertEquals(1, snapshot.laneRotationCount)
        assertEquals(listOf(0), execution.recoveredLaneIndexes)
        assertTrue(snapshot.active.isEmpty())
        assertEquals(
            AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.ActionFailedOutcomeUnknown,
            terminals.single().kind,
        )
        assertEquals("launcher failed", terminals.single().cause?.message)
        assertFalse(owner.dispatch("overlap") { acknowledged(2) })
        assertEquals(
            AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.RejectedOwnerPoisoned,
            terminals.last().kind,
        )
    }

    private class FakeExecutionPort(
        override val laneCount: Int,
        private val rejectExecution: Boolean = false,
        private val recoveryResult: AndroidBoundedAsyncRecoveryResult =
            AndroidBoundedAsyncRecoveryResult.Rotated,
    ) : AndroidPlatformDurableRecoveryDeadlineTakeoverExecutionPort {
        val submitted = mutableListOf<Pair<Int, AndroidBoundedAsyncTask>>()
        val removed = mutableListOf<Pair<Int, AndroidBoundedAsyncTask>>()
        val recoveredLaneIndexes = mutableListOf<Int>()

        override fun execute(laneIndex: Int, task: AndroidBoundedAsyncTask) {
            if (rejectExecution) throw java.util.concurrent.RejectedExecutionException("rejected")
            submitted += laneIndex to task
        }

        override fun remove(laneIndex: Int, task: AndroidBoundedAsyncTask): Boolean {
            removed += laneIndex to task
            return true
        }

        override fun recoverAfterUnresponsiveTask(
            laneIndex: Int,
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult {
            recoveredLaneIndexes += laneIndex
            return recoveryResult
        }

        override fun taskFinished(laneIndex: Int, task: AndroidBoundedAsyncTask) = Unit

        override fun shutdownNow(): List<Runnable> = emptyList()

        override fun awaitTermination(timeoutMs: Long): Boolean = true

        fun run(index: Int) = submitted[index].second.run()
    }

    private class FakeDeadlinePort(
        private val rejectScheduleNumber: Int? = null,
    ) : AndroidPlatformDurableRecoveryDeadlineTakeoverDeadlinePort {
        data class Entry(
            val action: () -> Unit,
            @Volatile var cancelled: Boolean = false,
        )

        val entries = mutableListOf<Entry>()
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

        fun awaitEntries(expected: Int): Boolean {
            val deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(2)
            while (System.nanoTime() < deadline) {
                if (synchronized(this) { entries.size >= expected }) return true
                Thread.yield()
            }
            return false
        }
    }

    private companion object {
        fun owner(
            execution: FakeExecutionPort,
            deadlines: FakeDeadlinePort,
            terminals: MutableList<AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal>,
        ) = AndroidPlatformDurableRecoveryDeadlineTakeoverOwner(
            capacity = execution.laneCount,
            startTimeoutMs = 10,
            runningTimeoutMs = 20,
            execution = execution,
            deadlines = deadlines,
            reportTerminal = terminals::add,
        )

        fun acknowledged(generation: Long) =
            AndroidDurableRecoveryForegroundTakeoverOutcome.Acknowledged(generation, generation)

        fun awaitIgnoringInterrupt(latch: CountDownLatch) {
            while (latch.count > 0) {
                try {
                    latch.await()
                } catch (_: InterruptedException) {
                    // Fault injection: model a third-party call that ignores cooperative cancel.
                }
            }
        }
    }
}

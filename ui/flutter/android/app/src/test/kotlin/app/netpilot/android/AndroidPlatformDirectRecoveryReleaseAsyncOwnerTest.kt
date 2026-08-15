package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformDirectRecoveryReleaseAsyncOwnerTest {
    @Test
    fun `capacity is bounded before executor submission`() {
        val execution = ManualExecutionPort()
        val deadlines = ManualDeadlinePort()
        val reported = mutableListOf<AndroidPlatformDirectRecoveryReleaseTerminal>()
        val owner = owner(
            capacity = 2,
            execution = execution,
            deadlines = deadlines,
            reported = reported,
        )

        assertTrue(owner.dispatch("one", {}) {})
        assertTrue(owner.dispatch("two", {}) {})
        assertFalse(owner.dispatch("three", {}) {})

        assertEquals(2, execution.queuedCount())
        assertEquals(2, owner.snapshot().acceptedCount)
        assertEquals(1, owner.snapshot().rejectedCount)
        assertEquals(
            AndroidPlatformDirectRecoveryReleaseTerminalKind.RejectedCapacity,
            reported.single().kind,
        )
    }

    @Test
    fun `queue position produces an explicit bounded start deadline`() {
        val execution = ManualExecutionPort()
        val deadlines = ManualDeadlinePort()
        val owner = AndroidPlatformDirectRecoveryReleaseAsyncOwner(
            capacity = 3,
            startGraceMs = 10,
            runningTimeoutMs = 100,
            elapsedMs = { 1_000 },
            execution = execution,
            deadlines = deadlines,
        )

        assertTrue(owner.dispatch("first", {}) {})
        assertTrue(owner.dispatch("second", {}) {})

        val pending = owner.snapshot().pending
        assertEquals(1_010L, pending[0].startDeadlineElapsedMs)
        assertEquals(1_360L, pending[1].startDeadlineElapsedMs)
    }

    @Test
    fun `accepted never run terminal rotates lane and reopens a new generation`() {
        val execution = ManualExecutionPort(
            neverStartedRecovery = AndroidBoundedAsyncRecoveryResult.Rotated,
        )
        val deadlines = ManualDeadlinePort()
        val failures = mutableListOf<AndroidPlatformDirectRecoveryReleaseTerminal>()
        val owner = owner(execution = execution, deadlines = deadlines)

        assertTrue(owner.dispatch("never-started", failures::add) {})
        assertTrue(deadlines.fireNextActive())

        val recovered = owner.snapshot()
        assertEquals(AndroidPlatformDirectRecoveryReleaseOwnerState.Open, recovered.state)
        assertEquals(2L, recovered.ownerGeneration)
        assertEquals(1L, recovered.startTimeoutCount)
        assertEquals(1L, recovered.laneRotationCount)
        assertEquals(
            AndroidPlatformDirectRecoveryReleaseTerminalKind.StartDeadlineExceeded,
            failures.single().kind,
        )
        assertTrue(owner.dispatch("replacement", failures::add) {})
    }

    @Test
    fun `accepted never run recovery exhaustion permanently poisons admission`() {
        val execution = ManualExecutionPort(
            neverStartedRecovery = AndroidBoundedAsyncRecoveryResult.Exhausted,
        )
        val deadlines = ManualDeadlinePort()
        val owner = owner(execution = execution, deadlines = deadlines)

        assertTrue(owner.dispatch("never-started", {}) {})
        assertTrue(deadlines.fireNextActive())

        val poisoned = owner.snapshot()
        assertEquals(AndroidPlatformDirectRecoveryReleaseOwnerState.Poisoned, poisoned.state)
        assertEquals(1L, poisoned.laneExhaustionCount)
        assertFalse(owner.dispatch("must-reject", {}) {})
        assertEquals(
            AndroidPlatformDirectRecoveryReleaseTerminalKind.RejectedOwnerPoisoned,
            owner.snapshot().lastTerminal?.kind,
        )
    }

    @Test
    fun `running timeout poisons owner rotates lane and fences late completion`() {
        val execution = ManualExecutionPort(
            runningRecovery = AndroidBoundedAsyncRecoveryResult.Rotated,
        )
        val deadlines = ManualDeadlinePort()
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val failures = mutableListOf<AndroidPlatformDirectRecoveryReleaseTerminal>()
        val owner = owner(execution = execution, deadlines = deadlines)

        assertTrue(
            owner.dispatch("stuck", failures::add) {
                entered.countDown()
                awaitIgnoringInterrupt(release)
            },
        )
        val runner = execution.runNextAsync()
        assertTrue(entered.await(5, TimeUnit.SECONDS))
        assertTrue(deadlines.fireNextActive())

        val timedOut = owner.snapshot()
        assertEquals(AndroidPlatformDirectRecoveryReleaseOwnerState.Poisoned, timedOut.state)
        assertEquals(1L, timedOut.runningTimeoutCount)
        assertEquals(1L, timedOut.laneRotationCount)
        assertEquals(
            AndroidPlatformDirectRecoveryReleaseTerminalKind
                .RunningDeadlineExceededOutcomeUnknown,
            failures.single().kind,
        )
        assertFalse(owner.dispatch("new-generation", {}) {})

        release.countDown()
        runner.join(5_000)
        assertFalse(runner.isAlive)
        val late = owner.snapshot()
        assertEquals(1L, late.lateCompletionCount)
        assertEquals("stuck", late.lastLateCompletion?.name)
        assertEquals(AndroidPlatformDirectRecoveryReleaseOwnerState.Poisoned, late.state)
    }

    @Test
    fun `running deadline rejection settles accepted task before action`() {
        val execution = ManualExecutionPort()
        val deadlines = ManualDeadlinePort(rejectSubmission = 2)
        val failures = mutableListOf<AndroidPlatformDirectRecoveryReleaseTerminal>()
        var actions = 0
        val owner = owner(execution = execution, deadlines = deadlines)

        assertTrue(owner.dispatch("deadline-rejected", failures::add) { actions += 1 })
        execution.runNext()

        assertEquals(0, actions)
        assertEquals(
            AndroidPlatformDirectRecoveryReleaseTerminalKind.AcceptedWithoutRunningDeadline,
            failures.single().kind,
        )
        assertEquals(AndroidPlatformDirectRecoveryReleaseOwnerState.Open, owner.snapshot().state)
        assertTrue(owner.snapshot().pending.isEmpty())
    }

    @Test
    fun `action failure is outcome unknown and permanently poisons later work`() {
        val execution = ManualExecutionPort()
        val deadlines = ManualDeadlinePort()
        val failures = mutableListOf<AndroidPlatformDirectRecoveryReleaseTerminal>()
        val expected = IllegalStateException("injected release failure")
        val owner = owner(execution = execution, deadlines = deadlines)

        assertTrue(owner.dispatch("fails", failures::add) { throw expected })
        execution.runNext()

        assertEquals(1, failures.size)
        assertEquals(
            AndroidPlatformDirectRecoveryReleaseTerminalKind.ActionFailedOutcomeUnknown,
            failures[0].kind,
        )
        assertEquals(expected, failures[0].cause)
        assertEquals(AndroidPlatformDirectRecoveryReleaseOwnerState.Poisoned, owner.snapshot().state)
        assertFalse(owner.dispatch("next", failures::add) {})
        assertEquals(1, failures.size)
    }

    @Test
    fun `executor rejection is pre admission and never invokes accepted failure`() {
        val execution = ManualExecutionPort(rejectExecution = true)
        val deadlines = ManualDeadlinePort()
        val acceptedFailures = mutableListOf<AndroidPlatformDirectRecoveryReleaseTerminal>()
        val reported = mutableListOf<AndroidPlatformDirectRecoveryReleaseTerminal>()
        val owner = owner(
            execution = execution,
            deadlines = deadlines,
            reported = reported,
        )

        assertFalse(owner.dispatch("rejected", acceptedFailures::add) {})

        assertTrue(acceptedFailures.isEmpty())
        assertEquals(
            AndroidPlatformDirectRecoveryReleaseTerminalKind.RejectedExecutionLane,
            reported.single().kind,
        )
        assertEquals(0L, owner.snapshot().acceptedCount)
        assertTrue(owner.snapshot().pending.isEmpty())
    }

    private fun owner(
        capacity: Int = 3,
        execution: ManualExecutionPort = ManualExecutionPort(),
        deadlines: ManualDeadlinePort = ManualDeadlinePort(),
        reported: MutableList<AndroidPlatformDirectRecoveryReleaseTerminal> = mutableListOf(),
    ) = AndroidPlatformDirectRecoveryReleaseAsyncOwner(
        capacity = capacity,
        startGraceMs = 10,
        runningTimeoutMs = 100,
        elapsedMs = { 1_000 },
        execution = execution,
        deadlines = deadlines,
        reportFailure = reported::add,
    )

    private fun awaitIgnoringInterrupt(latch: CountDownLatch) {
        while (true) {
            try {
                latch.await()
                return
            } catch (_: InterruptedException) {
                // The injected action models a platform call which ignores interruption.
            }
        }
    }

    private class ManualExecutionPort(
        private val neverStartedRecovery: AndroidBoundedAsyncRecoveryResult =
            AndroidBoundedAsyncRecoveryResult.Rotated,
        private val runningRecovery: AndroidBoundedAsyncRecoveryResult =
            AndroidBoundedAsyncRecoveryResult.Rotated,
        private val rejectExecution: Boolean = false,
    ) : AndroidPlatformDirectRecoveryReleaseExecutionPort {
        private val tasks = ArrayDeque<AndroidBoundedAsyncTask>()

        override fun execute(task: AndroidBoundedAsyncTask) {
            if (rejectExecution) throw java.util.concurrent.RejectedExecutionException("injected")
            tasks.addLast(task)
        }

        override fun remove(task: AndroidBoundedAsyncTask): Boolean = tasks.remove(task)

        override fun recoverAfterNeverStartedTask(
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult {
            tasks.removeAll { queued -> !queued.isPendingBeforeRun() }
            return neverStartedRecovery
        }

        override fun recoverAfterUnresponsiveTask(
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult = runningRecovery

        override fun taskFinished(task: AndroidBoundedAsyncTask) = Unit

        override fun shutdownNow(): List<Runnable> = tasks.toList().also { tasks.clear() }

        override fun awaitTermination(timeoutMs: Long): Boolean = true

        fun queuedCount(): Int = tasks.size

        fun runNext() {
            tasks.removeFirst().run()
        }

        fun runNextAsync(): Thread = Thread { runNext() }.apply { start() }
    }

    private class ManualDeadlinePort(
        private val rejectSubmission: Int? = null,
    ) : AndroidPlatformDirectRecoveryReleaseDeadlinePort {
        private val entries = mutableListOf<Entry>()
        private var submissions = 0

        override fun schedule(
            delayMs: Long,
            action: () -> Unit,
        ): AndroidBoundedDeadlineHandle? {
            submissions += 1
            if (submissions == rejectSubmission) return null
            val entry = Entry(delayMs, action)
            entries += entry
            return object : AndroidBoundedDeadlineHandle {
                override fun cancelAndAwait(timeoutMs: Long): Boolean {
                    entry.cancelled = true
                    return true
                }
            }
        }

        override fun shutdownNow() {
            entries.forEach { it.cancelled = true }
        }

        override fun awaitTermination(timeoutMs: Long): Boolean = true

        fun fireNextActive(): Boolean {
            val entry = entries
                .filterNot(Entry::cancelled)
                .minByOrNull(Entry::delayMs) ?: return false
            entry.cancelled = true
            entry.action()
            return true
        }

        private data class Entry(
            val delayMs: Long,
            val action: () -> Unit,
            var cancelled: Boolean = false,
        )
    }
}

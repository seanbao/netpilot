package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidActivityAsyncOwnerTest {
    @Test
    fun `accepted never started claim terminalizes and rotates its exact lane`() {
        val execution = NeverStartingExecutionPort()
        val owner = owner(
            name = "activity-async-never-started",
            execution = execution,
            startTimeoutMs = 20L,
        )
        val terminal = TerminalCapture()

        val admission = owner.admit(
            subjectGeneration = 17L,
            name = "never-started",
            onTerminal = terminal::capture,
            action = { error("never-started action must stay unreachable") },
        )

        assertTrue(admission is AndroidActivityAsyncAdmission.Accepted)
        val result = terminal.await()
        assertEquals(AndroidActivityAsyncTerminalKind.StartDeadlineExceeded, result.kind)
        assertEquals(17L, result.ticket.subjectGeneration)
        assertEquals(AndroidActivityAsyncOwnerState.Open, owner.snapshot().state)
        assertEquals(1L, owner.snapshot().startTimeoutCount)
        assertEquals(1L, owner.snapshot().laneRotationCount)
        assertEquals(1, execution.neverStartedRecoveries.get())
        owner.close()
    }

    @Test
    fun `running timeout fences late completion and replacement lane remains usable`() {
        val deadlines = AndroidActivityTestDeadlines()
        val owner = AndroidActivityAsyncOwner(
            startTimeoutMs = 200L,
            deadlines = deadlines,
            elapsedMs = deadlines::now,
            ownerName = "activity-async-running-timeout",
            runningTimeoutMs = 30L,
        )
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        try {
            val firstTerminal = TerminalCapture()
            val first = owner.admit(
                subjectGeneration = 3L,
                name = "blocked-delegate",
                onTerminal = firstTerminal::capture,
                action = {
                    entered.countDown()
                    awaitIgnoringInterrupts(release)
                },
            )
            assertTrue(first is AndroidActivityAsyncAdmission.Accepted)
            assertTrue(entered.await(1, TimeUnit.SECONDS))
            deadlines.advanceBy(29L)
            assertEquals(0L, owner.snapshot().laneRotationCount)
            deadlines.advanceBy(1L)

            val timedOut = firstTerminal.await()
            assertEquals(
                AndroidActivityAsyncTerminalKind.RunningDeadlineExceededOutcomeUnknown,
                timedOut.kind,
            )
            assertEquals(AndroidActivityAsyncOwnerState.Open, owner.snapshot().state)
            assertEquals(1L, owner.snapshot().laneRotationCount)

            val replacementTerminal = TerminalCapture()
            val replacement = owner.admit(
                subjectGeneration = 4L,
                name = "replacement",
                onTerminal = replacementTerminal::capture,
                action = {},
            )
            assertTrue(replacement is AndroidActivityAsyncAdmission.Accepted)
            assertEquals(
                AndroidActivityAsyncTerminalKind.Succeeded,
                replacementTerminal.await().kind,
            )
            assertNotEquals(
                (first as AndroidActivityAsyncAdmission.Accepted).ticket,
                (replacement as AndroidActivityAsyncAdmission.Accepted).ticket,
            )

            release.countDown()
            assertTrue(waitUntil { owner.snapshot().lateCompletionCount == 1L })
        } finally {
            release.countDown()
            owner.close()
        }
    }

    @Test
    fun `second permanently blocked lane exhausts supervision and poisons owner`() {
        val deadlines = AndroidActivityTestDeadlines()
        val owner = AndroidActivityAsyncOwner(
            startTimeoutMs = 200L,
            deadlines = deadlines,
            elapsedMs = deadlines::now,
            ownerName = "activity-async-poison",
            runningTimeoutMs = 25L,
        )
        val firstRelease = CountDownLatch(1)
        val secondRelease = CountDownLatch(1)
        try {
            val firstEntered = CountDownLatch(1)
            val firstTerminal = TerminalCapture()
            owner.admit(1L, "first", firstTerminal::capture) {
                firstEntered.countDown()
                awaitIgnoringInterrupts(firstRelease)
            }
            assertTrue(firstEntered.await(1, TimeUnit.SECONDS))
            deadlines.advanceBy(25L)
            assertEquals(
                AndroidActivityAsyncTerminalKind.RunningDeadlineExceededOutcomeUnknown,
                firstTerminal.await().kind,
            )

            val secondEntered = CountDownLatch(1)
            val secondTerminal = TerminalCapture()
            owner.admit(2L, "second", secondTerminal::capture) {
                secondEntered.countDown()
                awaitIgnoringInterrupts(secondRelease)
            }
            assertTrue(secondEntered.await(1, TimeUnit.SECONDS))
            deadlines.advanceBy(25L)
            assertEquals(
                AndroidActivityAsyncTerminalKind.RunningDeadlineExceededOutcomeUnknown,
                secondTerminal.await().kind,
            )
            assertEquals(AndroidActivityAsyncOwnerState.Poisoned, owner.snapshot().state)
            assertEquals(1L, owner.snapshot().laneExhaustionCount)
            assertTrue(
                owner.admit(3L, "rejected", {}, {}) is AndroidActivityAsyncAdmission.Rejected,
            )
        } finally {
            firstRelease.countDown()
            secondRelease.countDown()
            owner.close()
        }
    }

    @Test
    fun `synchronous execution is rejected without invoking delegate`() {
        val calls = AtomicInteger(0)
        val owner = owner(
            name = "activity-async-synchronous",
            execution = SynchronousExecutionPort(),
        )
        val terminal = TerminalCapture()

        val admission = owner.admit(9L, "sync", terminal::capture) {
            calls.incrementAndGet()
        }

        assertTrue(admission is AndroidActivityAsyncAdmission.Accepted)
        assertEquals(
            AndroidActivityAsyncTerminalKind.RejectedSynchronousExecution,
            terminal.await().kind,
        )
        assertEquals(0, calls.get())
        owner.close()
    }

    private fun owner(
        name: String,
        execution: AndroidActivityAsyncExecutionPort =
            AndroidActivityAsyncBoundedExecutionPort("$name-worker"),
        startTimeoutMs: Long = 200L,
        runningTimeoutMs: Long = 200L,
    ) = AndroidActivityAsyncOwner(
        ownerName = name,
        startTimeoutMs = startTimeoutMs,
        runningTimeoutMs = runningTimeoutMs,
        execution = execution,
    )

    private class TerminalCapture {
        private val latch = CountDownLatch(1)
        @Volatile
        private var value: AndroidActivityAsyncTerminal? = null

        fun capture(terminal: AndroidActivityAsyncTerminal) {
            value = terminal
            latch.countDown()
        }

        fun await(): AndroidActivityAsyncTerminal {
            assertTrue("terminal callback timed out", latch.await(2, TimeUnit.SECONDS))
            return checkNotNull(value)
        }
    }

    private open class NeverStartingExecutionPort : AndroidActivityAsyncExecutionPort {
        private val tasks = mutableListOf<AndroidBoundedAsyncTask>()
        val neverStartedRecoveries = AtomicInteger(0)

        override fun execute(task: AndroidBoundedAsyncTask) {
            tasks += task
        }

        override fun remove(task: AndroidBoundedAsyncTask): Boolean = tasks.remove(task)

        override fun recoverAfterNeverStartedTask(
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult {
            neverStartedRecoveries.incrementAndGet()
            return AndroidBoundedAsyncRecoveryResult.Rotated
        }

        override fun recoverAfterUnresponsiveTask(
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult = AndroidBoundedAsyncRecoveryResult.NotRunning

        override fun taskFinished(task: AndroidBoundedAsyncTask) = Unit

        override fun shutdownNow(): List<Runnable> = tasks.toList().also { tasks.clear() }

        override fun awaitTermination(timeoutMs: Long): Boolean = true
    }

    private class SynchronousExecutionPort : NeverStartingExecutionPort() {
        override fun execute(task: AndroidBoundedAsyncTask) = task.run()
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

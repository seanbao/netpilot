package app.netpilot.android

import java.util.Collections
import java.util.concurrent.CountDownLatch
import java.util.concurrent.CyclicBarrier
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidTunnelTransitionActorTest {
    @Test
    fun exactTransitionsRemainStrictlySerialAndEqualNamesDoNotCoalesce() {
        // Exercise the real serial worker while the test controls its deadlines.
        val elapsed = { 0L }
        val actor = AndroidTunnelTransitionActor(
            capacity = 4,
            startGraceMs = 50,
            runningTimeoutMs = 1_000,
            elapsedMs = elapsed,
            deadlines = AdvancingDeadlinePort(elapsed),
        )
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val finished = CountDownLatch(3)
        val events = Collections.synchronizedList(mutableListOf<String>())
        try {
            assertTrue(actor.dispatch("same", noFailure) {
                entered.countDown()
                release.await()
                events += "first"
                finished.countDown()
            })
            assertTrue(entered.await(1, TimeUnit.SECONDS))
            assertTrue(actor.dispatch("same", noFailure) {
                events += "second"
                finished.countDown()
            })
            assertTrue(actor.dispatch("stop", noFailure) {
                events += "third"
                finished.countDown()
            })

            release.countDown()

            assertTrue(finished.await(2, TimeUnit.SECONDS))
            assertEquals(listOf("first", "second", "third"), events)
            assertEquals(3L, actor.snapshot().acceptedCount)
        } finally {
            release.countDown()
            assertTrue(actor.closeForTests())
        }
    }

    @Test
    fun queuePositionExtendsStartDeadlineAcrossAValidSlowPredecessor() {
        val clock = AtomicLong(0)
        val deadlines = AdvancingDeadlinePort(clock::get)
        val actor = AndroidTunnelTransitionActor(
            capacity = 2,
            startGraceMs = 15,
            runningTimeoutMs = 180,
            elapsedMs = clock::get,
            deadlines = deadlines,
        )
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val secondRan = CountDownLatch(1)
        val failures = Collections.synchronizedList(mutableListOf<AndroidTunnelTransitionTerminal>())
        try {
            assertTrue(actor.dispatch("valid-slow", failures::add) {
                entered.countDown()
                release.await()
            })
            assertTrue(entered.await(1, TimeUnit.SECONDS))
            assertTrue(actor.dispatch("queued", failures::add) { secondRan.countDown() })

            // Exercise deadlines at a known elapsed time. A loaded test host
            // must not turn the intended 70 ms wait into a real 180 ms timeout.
            clock.set(70)
            deadlines.runDue()
            assertTrue(actor.snapshot().pending.single().startDeadlineElapsedMs > 70)
            release.countDown()

            assertTrue(secondRan.await(1, TimeUnit.SECONDS))
            assertTrue(failures.isEmpty())
            assertEquals(0L, actor.snapshot().startTimeoutCount)
        } finally {
            release.countDown()
            assertTrue(actor.closeForTests())
        }
    }

    @Test
    fun actualStartInstallsOneFreshRunningBudgetInsteadOfWorstCaseQueueBudget() {
        val deadlines = RecordingDeadlinePort()
        val actor = AndroidTunnelTransitionActor(
            capacity = 2,
            startGraceMs = 30,
            runningTimeoutMs = 200,
            deadlines = deadlines,
        )
        val firstEntered = CountDownLatch(1)
        val releaseFirst = CountDownLatch(1)
        val secondEntered = CountDownLatch(1)
        val releaseSecond = CountDownLatch(1)
        try {
            assertTrue(actor.dispatch("first", noFailure) {
                firstEntered.countDown()
                releaseFirst.await()
            })
            assertTrue(firstEntered.await(1, TimeUnit.SECONDS))
            assertTrue(actor.dispatch("second", noFailure) {
                secondEntered.countDown()
                releaseSecond.await()
            })
            releaseFirst.countDown()
            assertTrue(secondEntered.await(1, TimeUnit.SECONDS))

            val delays = deadlines.delays.toList()
            // first start, first running, second queue-position start, second exact running
            assertEquals(4, delays.size)
            assertTrue(delays[2] >= 220L)
            assertTrue(delays[3] in 0L..200L)
        } finally {
            releaseFirst.countDown()
            releaseSecond.countDown()
            assertTrue(actor.closeForTests())
        }
    }

    @Test
    fun concurrentSaturationRejectsBeforeAcceptanceAndNeverCallsAcceptedFailure() {
        val actor = actor(capacity = 4, runningTimeoutMs = 2_000)
        val start = CyclicBarrier(13)
        val release = CountDownLatch(1)
        val results = Collections.synchronizedList(mutableListOf<Boolean>())
        val callbacks = AtomicInteger(0)
        val threads = (1..12).map { index ->
            Thread {
                start.await()
                results += actor.dispatch("parallel-$index", { callbacks.incrementAndGet() }) {
                    release.await()
                }
            }.apply { start() }
        }
        start.await()
        threads.forEach { it.join(2_000) }
        try {
            assertEquals(4, results.count { it })
            assertEquals(8, results.count { !it })
            assertEquals(0, callbacks.get())
            assertEquals(8L, actor.snapshot().rejectedCount)
            val snapshot = actor.snapshot()
            assertEquals((snapshot.running?.let { 1 } ?: 0) + snapshot.pending.size, 4)
        } finally {
            release.countDown()
            assertTrue(actor.closeForTests())
        }
    }

    @Test
    fun executorAcceptedButNeverRanTaskExpiresThroughItsExactCallback() {
        val execution = NeverRunsExecutionPort()
        val actor = AndroidTunnelTransitionActor(
            capacity = 1,
            startGraceMs = 35,
            runningTimeoutMs = 500,
            execution = execution,
        )
        val callback = CountDownLatch(1)
        val terminal = arrayOfNulls<AndroidTunnelTransitionTerminal>(1)
        val mutated = AtomicBoolean(false)
        try {
            assertTrue(actor.dispatch("accepted-never-run", {
                terminal[0] = it
                callback.countDown()
            }) { mutated.set(true) })

            assertTrue(callback.await(1, TimeUnit.SECONDS))
            assertEquals(AndroidTunnelTransitionTerminalKind.StartTimedOut, terminal[0]?.kind)
            assertFalse(mutated.get())
            assertEquals(1L, actor.snapshot().startTimeoutCount)
            assertEquals(AndroidTunnelTransitionOwnerState.Poisoned, actor.snapshot().state)
            assertEquals("accepted-never-run", actor.snapshot().poisonTerminal?.name)
            assertNull(actor.snapshot().running)
            assertTrue(actor.snapshot().pending.isEmpty())
        } finally {
            assertTrue(actor.closeForTests())
        }
    }

    @Test
    fun runningTimeoutPoisonsGenerationRotatesLaneAndSettlesEveryAcceptedTask() {
        val actor = actor(
            capacity = 2,
            startGraceMs = 20,
            runningTimeoutMs = 90,
        )
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val firstFailure = CountDownLatch(1)
        val secondFailure = CountDownLatch(1)
        val terminals = Collections.synchronizedList(mutableListOf<AndroidTunnelTransitionTerminal>())
        val lateMutation = AtomicBoolean(false)
        val newGenerationRan = AtomicBoolean(false)
        try {
            assertTrue(actor.dispatch("stuck", {
                terminals += it
                firstFailure.countDown()
            }) {
                entered.countDown()
                awaitIgnoringInterrupt(release)
                lateMutation.set(true)
            })
            assertTrue(entered.await(1, TimeUnit.SECONDS))
            assertTrue(actor.dispatch("accepted-behind-stuck", {
                terminals += it
                secondFailure.countDown()
            }) { error("must never run") })

            assertTrue(firstFailure.await(2, TimeUnit.SECONDS))
            assertTrue(secondFailure.await(2, TimeUnit.SECONDS))
            val poisoned = actor.snapshot()
            assertEquals(AndroidTunnelTransitionOwnerState.Poisoned, poisoned.state)
            assertEquals(2L, poisoned.ownerGeneration)
            assertEquals(1L, poisoned.totalTimeoutCount)
            assertEquals(1L, poisoned.laneRotationCount)
            assertEquals(0L, poisoned.laneExhaustionCount)
            assertEquals("stuck", poisoned.poisonTerminal?.name)
            assertEquals(
                setOf(
                    AndroidTunnelTransitionTerminalKind.TotalTimedOutOutcomeUnknown,
                    AndroidTunnelTransitionTerminalKind.OwnerPoisonedBeforeStart,
                ),
                terminals.map { it.kind }.toSet(),
            )

            assertFalse(actor.dispatch("new-generation", noFailure) {
                newGenerationRan.set(true)
            })
            assertFalse(newGenerationRan.get())

            release.countDown()
            assertTrue(awaitCondition { actor.snapshot().lateCompletionCount == 1L })
            assertTrue(lateMutation.get())
            assertEquals("stuck", actor.snapshot().lastLateCompletion?.name)
        } finally {
            release.countDown()
            assertTrue(actor.closeForTests())
        }
    }

    @Test
    fun fastPredecessorDoesNotGiveRunningSuccessorItsWorstCaseAdmissionBudget() {
        val clock = AtomicLong(0)
        val deadlines = AdvancingDeadlinePort(clock::get)
        val actor = AndroidTunnelTransitionActor(
            capacity = 2,
            startGraceMs = 20,
            runningTimeoutMs = 300,
            elapsedMs = clock::get,
            deadlines = deadlines,
        )
        val firstEntered = CountDownLatch(1)
        val releaseFirst = CountDownLatch(1)
        val secondEntered = CountDownLatch(1)
        val releaseSecond = CountDownLatch(1)
        val secondTimedOut = CountDownLatch(1)
        val terminals = Collections.synchronizedList(mutableListOf<AndroidTunnelTransitionTerminal>())
        try {
            assertTrue(actor.dispatch("first", noFailure) {
                firstEntered.countDown()
                releaseFirst.await()
            })
            assertTrue(firstEntered.await(1, TimeUnit.SECONDS))
            assertTrue(actor.dispatch("second", {
                terminals += it
                secondTimedOut.countDown()
            }) {
                secondEntered.countDown()
                awaitIgnoringInterrupt(releaseSecond)
            })
            val queued = actor.snapshot().pending.single()
            assertEquals(870L, queued.totalDeadlineElapsedMs)

            // Advance product elapsed time independently of host scheduling. The old wall-clock
            // assertion also charged dispatch, handoff and callback scheduling against 500 ms.
            clock.set(50)
            releaseFirst.countDown()
            assertTrue(secondEntered.await(1, TimeUnit.SECONDS))
            val running = actor.snapshot().running!!
            assertEquals(queued.ticket, running.ticket)
            assertEquals(350L, running.totalDeadlineElapsedMs)

            clock.set(349)
            deadlines.runDue()
            assertEquals(1L, secondTimedOut.count)
            assertTrue(terminals.isEmpty())
            assertEquals(queued.ticket, actor.snapshot().running?.ticket)

            clock.set(350)
            deadlines.runDue()
            assertEquals(0L, secondTimedOut.count)
            val terminal = terminals.single()
            assertEquals(queued.ticket, terminal.ticket)
            assertEquals(AndroidTunnelTransitionTerminalKind.TotalTimedOutOutcomeUnknown, terminal.kind)
            assertEquals(350L, terminal.terminalElapsedMs)
            assertEquals(AndroidTunnelTransitionOwnerState.Poisoned, actor.snapshot().state)
            assertEquals(1L, actor.snapshot().totalTimeoutCount)

            clock.set(queued.totalDeadlineElapsedMs)
            deadlines.runDue()
            assertEquals(1, terminals.size)
            assertEquals(1L, actor.snapshot().failureCallbackCount)
        } finally {
            releaseFirst.countDown()
            releaseSecond.countDown()
            awaitCondition { actor.snapshot().lateCompletionCount >= 1L }
            assertTrue(actor.closeForTests())
        }
    }

    @Test
    fun actionFailureIsDeliveredExactlyOnceAndDoesNotPoisonFollowingWork() {
        val reports = Collections.synchronizedList(mutableListOf<AndroidTunnelTransitionTerminal>())
        val actor = actor(reportFailure = reports::add)
        val callback = CountDownLatch(1)
        val callbackCount = AtomicInteger(0)
        val followed = CountDownLatch(1)
        try {
            assertTrue(actor.dispatch("broken", {
                callbackCount.incrementAndGet()
                callback.countDown()
            }) { error("boom") })
            assertTrue(callback.await(1, TimeUnit.SECONDS))
            assertTrue(actor.dispatch("healthy", noFailure) { followed.countDown() })
            assertTrue(followed.await(1, TimeUnit.SECONDS))

            assertEquals(1, callbackCount.get())
            assertEquals(1L, actor.snapshot().actionFailureCount)
            assertEquals(AndroidTunnelTransitionOwnerState.Open, actor.snapshot().state)
            assertTrue(reports.any { it.kind == AndroidTunnelTransitionTerminalKind.ActionFailed })
        } finally {
            assertTrue(actor.closeForTests())
        }
    }

    @Test
    fun immediateDeadlineAndExecutionRejectionsAreNeverMisreportedAsAccepted() {
        val callbackCount = AtomicInteger(0)
        val deadlineActor = AndroidTunnelTransitionActor(
            capacity = 1,
            deadlines = RejectingDeadlinePort,
        )
        val executionActor = AndroidTunnelTransitionActor(
            capacity = 1,
            execution = RejectingExecutionPort,
        )
        try {
            assertFalse(deadlineActor.dispatch("deadline-rejected", {
                callbackCount.incrementAndGet()
            }) {})
            assertFalse(executionActor.dispatch("execution-rejected", {
                callbackCount.incrementAndGet()
            }) {})
            assertEquals(0, callbackCount.get())
            assertEquals(
                AndroidTunnelTransitionTerminalKind.RejectedDeadlineLane,
                deadlineActor.snapshot().lastTerminal?.kind,
            )
            assertEquals(
                AndroidTunnelTransitionTerminalKind.RejectedExecutionLane,
                executionActor.snapshot().lastTerminal?.kind,
            )
        } finally {
            assertTrue(deadlineActor.closeForTests())
            assertTrue(executionActor.closeForTests())
        }
    }

    @Test
    fun typedSnapshotPublishesBoundedOwnerAndTerminalCounters() {
        val actor = actor(capacity = 1)
        val done = CountDownLatch(1)
        try {
            assertTrue(actor.dispatch("observed", noFailure) { done.countDown() })
            assertTrue(done.await(1, TimeUnit.SECONDS))
            assertTrue(awaitCondition { actor.snapshot().lastTerminal != null })

            val snapshot = actor.snapshot()
            assertEquals(AndroidTunnelTransitionOwnerState.Open, snapshot.state)
            assertEquals(1, snapshot.capacity)
            assertEquals(1L, snapshot.acceptedCount)
            assertEquals(
                AndroidTunnelTransitionTerminalKind.Succeeded,
                snapshot.lastTerminal?.kind,
            )
        } finally {
            assertTrue(actor.closeForTests())
        }
    }

    private fun actor(
        capacity: Int = 4,
        startGraceMs: Long = 50,
        runningTimeoutMs: Long = 1_000,
        reportFailure: (AndroidTunnelTransitionTerminal) -> Unit = {},
    ) = AndroidTunnelTransitionActor(
        capacity = capacity,
        startGraceMs = startGraceMs,
        runningTimeoutMs = runningTimeoutMs,
        reportFailure = reportFailure,
    )

    private class AdvancingDeadlinePort(private val now: () -> Long) : AndroidTunnelTransitionDeadlinePort {
        private data class Entry(val at: Long, val cancelled: AtomicBoolean, val action: () -> Unit)
        private val entries = mutableListOf<Entry>()

        override fun schedule(delayMs: Long, action: () -> Unit): AndroidBoundedDeadlineHandle {
            val cancelled = AtomicBoolean(false)
            synchronized(entries) { entries += Entry(now() + delayMs, cancelled, action) }
            return object : AndroidBoundedDeadlineHandle {
                override fun cancelAndAwait(timeoutMs: Long): Boolean {
                    cancelled.set(true)
                    return true
                }
            }
        }

        fun runDue() {
            val due = synchronized(entries) {
                entries.filter { it.at <= now() }.also { entries.removeAll(it.toSet()) }
            }
            due.forEach { if (!it.cancelled.get()) it.action() }
        }

        override fun shutdownNow() { synchronized(entries) { entries.clear() } }
        override fun awaitTermination(timeoutMs: Long): Boolean = true
    }

    private class RecordingDeadlinePort : AndroidTunnelTransitionDeadlinePort {
        val delays = Collections.synchronizedList(mutableListOf<Long>())

        override fun schedule(delayMs: Long, action: () -> Unit): AndroidBoundedDeadlineHandle {
            delays += delayMs
            return NoOpDeadlineHandle
        }

        override fun shutdownNow() = Unit

        override fun awaitTermination(timeoutMs: Long): Boolean = true
    }

    private class NeverRunsExecutionPort : AndroidTunnelTransitionExecutionPort {
        @Volatile
        private var retained: AndroidBoundedAsyncTask? = null

        override fun execute(task: AndroidBoundedAsyncTask) {
            retained = task
        }

        override fun remove(task: AndroidBoundedAsyncTask): Boolean {
            val matched = retained === task
            if (matched) retained = null
            return matched
        }

        override fun recoverAfterUnresponsiveTask(
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult = AndroidBoundedAsyncRecoveryResult.NotRunning

        override fun taskFinished(task: AndroidBoundedAsyncTask) = Unit

        override fun shutdownNow(): List<Runnable> = emptyList()

        override fun awaitTermination(timeoutMs: Long): Boolean = true
    }

    private data object RejectingDeadlinePort : AndroidTunnelTransitionDeadlinePort {
        override fun schedule(delayMs: Long, action: () -> Unit): AndroidBoundedDeadlineHandle? = null

        override fun shutdownNow() = Unit

        override fun awaitTermination(timeoutMs: Long): Boolean = true
    }

    private data object RejectingExecutionPort : AndroidTunnelTransitionExecutionPort {
        override fun execute(task: AndroidBoundedAsyncTask) {
            throw java.util.concurrent.RejectedExecutionException("rejected")
        }

        override fun remove(task: AndroidBoundedAsyncTask): Boolean = false

        override fun recoverAfterUnresponsiveTask(
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult = AndroidBoundedAsyncRecoveryResult.NotRunning

        override fun taskFinished(task: AndroidBoundedAsyncTask) = Unit

        override fun shutdownNow(): List<Runnable> = emptyList()

        override fun awaitTermination(timeoutMs: Long): Boolean = true
    }

    private data object NoOpDeadlineHandle : AndroidBoundedDeadlineHandle {
        override fun cancelAndAwait(timeoutMs: Long): Boolean = true
    }

    companion object {
        private val noFailure: (AndroidTunnelTransitionTerminal) -> Unit = {
            error("unexpected accepted transition failure: $it")
        }

        private fun awaitIgnoringInterrupt(latch: CountDownLatch) {
            while (true) {
                try {
                    latch.await()
                    return
                } catch (_: InterruptedException) {
                    // Deliberately model a foreign call which ignores interruption.
                }
            }
        }

        private fun awaitCondition(
            timeoutMs: Long = 1_000,
            predicate: () -> Boolean,
        ): Boolean {
            val deadline = System.nanoTime() + TimeUnit.MILLISECONDS.toNanos(timeoutMs)
            while (System.nanoTime() < deadline) {
                if (predicate()) return true
                Thread.yield()
            }
            return predicate()
        }
    }
}

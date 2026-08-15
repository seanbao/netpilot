package app.netpilot.android

import java.util.ArrayDeque
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.CountDownLatch
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotSame
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnServiceCleanupAsyncOwnerTest {
    @Test
    fun `every non-success durable terminal requires process restart while provisional does not`() {
        AndroidVpnServiceCleanupTerminalKind.entries.forEach { kind ->
            assertEquals(
                "durable $kind restart rule",
                kind != AndroidVpnServiceCleanupTerminalKind.Succeeded,
                androidVpnServiceCleanupRequiresProcessRestart(DURABLE_A, kind),
            )
            assertFalse(
                "provisional $kind must remain local",
                androidVpnServiceCleanupRequiresProcessRestart(PROVISIONAL_C, kind),
            )
        }
    }

    @Test
    fun `same durable key coalesces lifecycle sources onto one exact ticket`() {
        val fixture = fixture()
        val first = accepted(fixture.owner.admit(spec(DURABLE_A)))
        val joined = fixture.owner.admit(spec(DURABLE_A))

        assertEquals(AndroidVpnServiceCleanupAdmission.Coalesced(first), joined)
        assertEquals(1, fixture.execution.queuedCount)
        assertEquals(2, fixture.deadlines.activeCount)
        assertEquals(1L, fixture.owner.snapshot().coalescedCount)
        assertEquals(1L, fixture.owner.snapshot().tasks.single().coalescedAdmissions)

        fixture.execution.runNext()

        assertEquals(AndroidVpnServiceCleanupTerminalKind.Succeeded, terminalKind(fixture))
        assertEquals(1, fixture.terminals.size)
        assertTrue(fixture.owner.snapshot().tasks.isEmpty())
    }

    @Test
    fun `total deadline installation uses original remaining bootstrap budget`() {
        val execution = ManualExecutionPort()
        val deadlines = FakeDeadlinePort()
        val clockReads = AtomicInteger()
        val owner = AndroidVpnServiceCleanupAsyncOwner(
            execution = execution,
            deadlines = deadlines,
            elapsedMs = {
                if (clockReads.incrementAndGet() == 1) {
                    START_ELAPSED_MS
                } else {
                    START_ELAPSED_MS + BOOTSTRAP_DELAY_MS
                }
            },
            capacity = 2,
        )

        accepted(owner.admit(spec(DURABLE_A)))

        val retained = owner.snapshot().tasks.single()
        assertEquals(START_ELAPSED_MS, retained.admittedElapsedMs)
        assertEquals(START_ELAPSED_MS + TOTAL_TIMEOUT_MS, retained.totalDeadlineElapsedMs)
        assertEquals(TOTAL_TIMEOUT_MS - BOOTSTRAP_DELAY_MS, deadlines.tasks.first().delayMs)
        assertEquals(START_TIMEOUT_MS, deadlines.tasks[1].delayMs)
        assertTrue(owner.closeForTests(timeoutMs = 0))
    }

    @Test
    fun `one running and one queued cleanup hard reject a third distinct key`() {
        val fixture = fixture()
        accepted(fixture.owner.admit(spec(DURABLE_A)))
        accepted(fixture.owner.admit(spec(DURABLE_B)))

        val rejected = rejected(fixture.owner.admit(spec(PROVISIONAL_C)))

        assertEquals(AndroidVpnServiceCleanupTerminalKind.RejectedCapacity, rejected.kind)
        assertEquals(PROVISIONAL_C, rejected.key)
        assertEquals(2, fixture.execution.queuedCount)
        assertEquals(4, fixture.deadlines.activeCount)
        assertEquals(2, fixture.owner.snapshot().tasks.size)
        assertEquals(1L, fixture.owner.snapshot().rejectedCount)

        fixture.execution.runAll()
        assertTrue(fixture.owner.snapshot().tasks.isEmpty())
    }

    @Test
    fun `provisional work cannot consume the slot reserved for durable retirement`() {
        val fixture = fixture(reservedDurableCapacity = 1)
        accepted(fixture.owner.admit(spec(PROVISIONAL_C)))

        val provisionalRejected = rejected(fixture.owner.admit(spec(PROVISIONAL_D)))
        val durableAccepted = accepted(fixture.owner.admit(spec(DURABLE_A)))

        assertEquals(
            AndroidVpnServiceCleanupTerminalKind.RejectedCapacity,
            provisionalRejected.kind,
        )
        assertFalse(provisionalRejected.requiresProcessRestart)
        assertEquals(DURABLE_A, fixture.owner.snapshot().tasks.last().key)
        assertTrue(durableAccepted.taskID > 0)
        fixture.execution.runAll()
        assertTrue(fixture.owner.snapshot().tasks.isEmpty())
    }

    @Test
    fun `accepted cleanup which never starts retries fresh attempt under exact ticket`() {
        val effects = AtomicInteger()
        val fixture = fixture()
        val ticket = accepted(
            fixture.owner.admit(
                spec(DURABLE_A) {
                    effects.incrementAndGet()
                    AndroidVpnServiceCleanupAttemptResult.Completed
                },
            ),
        )
        val retained = fixture.execution.retained.single()

        fixture.clock.advance(START_TIMEOUT_MS)
        fixture.deadlines.runActiveWithDelay(START_TIMEOUT_MS)

        val retried = task(fixture)
        assertEquals(ticket, retried.ticket)
        assertEquals(AndroidVpnServiceCleanupPhase.Accepted, retried.phase)
        assertEquals(2L, retried.attemptCount)
        assertEquals(1L, fixture.owner.snapshot().startTimeoutCount)
        assertEquals(1, fixture.execution.queuedCount)
        assertEquals(2, fixture.execution.retained.size)

        retained.run()
        assertEquals(0, effects.get())
        assertEquals(0L, fixture.owner.snapshot().lateCompletionCount)

        fixture.execution.runNext()

        assertEquals(1, effects.get())
        assertEquals(ticket, fixture.owner.snapshot().lastTerminal?.ticket)
        assertEquals(AndroidVpnServiceCleanupTerminalKind.Succeeded, terminalKind(fixture))
    }

    @Test
    fun `repeated accepted cleanup start timeout reaches bounded terminal`() {
        val effects = AtomicInteger()
        val fixture = fixture()
        val ticket = accepted(
            fixture.owner.admit(
                spec(DURABLE_A) {
                    effects.incrementAndGet()
                    AndroidVpnServiceCleanupAttemptResult.Completed
                },
            ),
        )

        fixture.clock.advance(START_TIMEOUT_MS)
        fixture.deadlines.runActiveWithDelay(START_TIMEOUT_MS)
        fixture.clock.advance(START_TIMEOUT_MS)
        fixture.deadlines.runActiveWithDelay(START_TIMEOUT_MS)

        val terminal = fixture.owner.snapshot().lastTerminal
        assertEquals(ticket, terminal?.ticket)
        assertEquals(AndroidVpnServiceCleanupTerminalKind.StartRetryBudgetExhausted, terminal?.kind)
        assertEquals(2L, fixture.owner.snapshot().startTimeoutCount)
        assertEquals(0, fixture.execution.queuedCount)
        assertTrue(fixture.owner.snapshot().tasks.isEmpty())

        fixture.execution.retained.forEach(Runnable::run)
        assertEquals(0, effects.get())
    }

    @Test
    fun `running total deadline rotates lane and late return cannot advance state`() {
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val observedFencedPermit = CountDownLatch(1)
        val fixture = fixture(
            recoveryResults = listOf(AndroidBoundedAsyncRecoveryResult.Rotated),
        )
        accepted(
            fixture.owner.admit(
                spec(DURABLE_A) { context ->
                    entered.countDown()
                    awaitIgnoringInterrupts(release)
                    if (!context.permit.canContinue()) observedFencedPermit.countDown()
                    AndroidVpnServiceCleanupAttemptResult.Completed
                },
            ),
        )
        val worker = fixture.execution.startNext()
        assertTrue(entered.await(TEST_WAIT_SECONDS, TimeUnit.SECONDS))

        fixture.clock.advance(TOTAL_TIMEOUT_MS)
        fixture.deadlines.runActiveWithDelay(TOTAL_TIMEOUT_MS)

        val timedOut = fixture.owner.snapshot().lastTerminal
        assertEquals(AndroidVpnServiceCleanupTerminalKind.TimedOutOutcomeUnknown, timedOut?.kind)
        assertEquals(
            listOf(AndroidBoundedAsyncRecoveryResult.Rotated),
            fixture.execution.recoveryOutcomes,
        )

        release.countDown()
        join(worker)

        assertTrue(observedFencedPermit.await(TEST_WAIT_SECONDS, TimeUnit.SECONDS))
        val snapshot = fixture.owner.snapshot()
        assertEquals(timedOut, snapshot.lastTerminal)
        assertEquals(AndroidVpnServiceCleanupAttemptOutcomeKind.Completed, snapshot.lastLateOutcome)
        assertEquals(1L, snapshot.lateCompletionCount)
    }

    @Test
    fun `retry reuses exact logical ticket with a fresh attempt runnable`() {
        val attempts = AtomicInteger()
        val fixture = fixture()
        val ticket = accepted(
            fixture.owner.admit(
                spec(DURABLE_A) {
                    if (attempts.incrementAndGet() == 1) {
                        AndroidVpnServiceCleanupAttemptResult.RetryAfter(
                            delayMs = RETRY_DELAY_MS,
                            detail = "transient cleanup failure",
                        )
                    } else {
                        AndroidVpnServiceCleanupAttemptResult.Completed
                    }
                },
            ),
        )
        val firstRunnable = fixture.execution.retained.single()

        fixture.execution.runNext()

        assertEquals(AndroidVpnServiceCleanupPhase.RetryWaiting, task(fixture).phase)
        assertEquals(1L, task(fixture).attemptCount)
        fixture.clock.advance(RETRY_DELAY_MS)
        fixture.deadlines.runActiveWithDelay(RETRY_DELAY_MS)
        val secondRunnable = fixture.execution.retained.last()

        assertNotSame(firstRunnable, secondRunnable)
        assertEquals(ticket, task(fixture).ticket)
        assertEquals(2L, task(fixture).attemptCount)
        fixture.execution.runNext()

        assertEquals(2, attempts.get())
        assertEquals(ticket, fixture.owner.snapshot().lastTerminal?.ticket)
        assertEquals(AndroidVpnServiceCleanupTerminalKind.Succeeded, terminalKind(fixture))
    }

    @Test
    fun `exact lease signal arriving before wait result is processed is not lost`() {
        val attempts = AtomicInteger()
        val ownerRef = AtomicReference<AndroidVpnServiceCleanupAsyncOwner>()
        val fixture = fixture()
        ownerRef.set(fixture.owner)
        val ticket = accepted(
            fixture.owner.admit(
                spec(DURABLE_A) { context ->
                    if (attempts.incrementAndGet() == 1) {
                        assertTrue(
                            ownerRef.get().signal(
                                context.ticket,
                                AndroidVpnServiceCleanupSignal.OperationLeasesQuiescent,
                            ),
                        )
                        AndroidVpnServiceCleanupAttemptResult.AwaitSignal(
                            AndroidVpnServiceCleanupSignal.OperationLeasesQuiescent,
                        )
                    } else {
                        AndroidVpnServiceCleanupAttemptResult.Completed
                    }
                },
            ),
        )

        fixture.execution.runNext()

        assertEquals(AndroidVpnServiceCleanupPhase.Accepted, task(fixture).phase)
        assertEquals(2L, task(fixture).attemptCount)
        assertFalse(
            fixture.owner.signal(
                ticket.copy(taskID = ticket.taskID + 10),
                AndroidVpnServiceCleanupSignal.OperationLeasesQuiescent,
            ),
        )
        fixture.execution.runNext()

        assertEquals(2, attempts.get())
        assertEquals(AndroidVpnServiceCleanupTerminalKind.Succeeded, terminalKind(fixture))
    }

    @Test
    fun `second unresponsive task exhausts supervision and fences its queued successor`() {
        val enteredA = CountDownLatch(1)
        val releaseA = CountDownLatch(1)
        val enteredB = CountDownLatch(1)
        val releaseB = CountDownLatch(1)
        val effectsC = AtomicInteger()
        val fixture = fixture(
            recoveryResults = listOf(
                AndroidBoundedAsyncRecoveryResult.Rotated,
                AndroidBoundedAsyncRecoveryResult.Exhausted,
            ),
        )
        accepted(
            fixture.owner.admit(
                spec(DURABLE_A, totalTimeoutMs = SHORT_TOTAL_TIMEOUT_MS) {
                    enteredA.countDown()
                    awaitIgnoringInterrupts(releaseA)
                    AndroidVpnServiceCleanupAttemptResult.Completed
                },
            ),
        )
        accepted(
            fixture.owner.admit(
                spec(DURABLE_B) {
                    enteredB.countDown()
                    awaitIgnoringInterrupts(releaseB)
                    AndroidVpnServiceCleanupAttemptResult.Completed
                },
            ),
        )
        val firstWorker = fixture.execution.startNext()
        assertTrue(enteredA.await(TEST_WAIT_SECONDS, TimeUnit.SECONDS))

        fixture.clock.advance(SHORT_TOTAL_TIMEOUT_MS)
        fixture.deadlines.runActiveWithDelay(SHORT_TOTAL_TIMEOUT_MS)
        accepted(
            fixture.owner.admit(
                spec(PROVISIONAL_C) {
                    effectsC.incrementAndGet()
                    AndroidVpnServiceCleanupAttemptResult.Completed
                },
            ),
        )
        val secondWorker = fixture.execution.startNext()
        assertTrue(enteredB.await(TEST_WAIT_SECONDS, TimeUnit.SECONDS))

        fixture.clock.advance(TOTAL_TIMEOUT_MS - SHORT_TOTAL_TIMEOUT_MS)
        fixture.deadlines.runActiveWithDelay(TOTAL_TIMEOUT_MS)

        assertEquals(AndroidVpnServiceCleanupTerminalKind.OwnerExhausted, terminalKind(fixture))
        assertEquals(PROVISIONAL_C, fixture.owner.snapshot().lastTerminal?.key)
        assertEquals(0, effectsC.get())
        assertEquals(0, fixture.execution.queuedCount)

        releaseA.countDown()
        releaseB.countDown()
        join(firstWorker)
        join(secondWorker)
    }

    @Test
    fun `inline execution terminal is not overwritten by late acceptance acknowledgement`() {
        val execution = ManualExecutionPort().apply { inline = true }
        val fixture = fixture(execution = execution)

        val admission = fixture.owner.admit(spec(DURABLE_A))

        assertTrue(admission is AndroidVpnServiceCleanupAdmission.Accepted)
        assertEquals(AndroidVpnServiceCleanupTerminalKind.Succeeded, terminalKind(fixture))
        assertTrue(fixture.owner.snapshot().tasks.isEmpty())
    }

    @Test
    fun `concurrent admissions keep total start and executor bootstrap FIFO`() {
        val firstExecuteEntered = CountDownLatch(1)
        val releaseFirstExecute = CountDownLatch(1)
        val executeCalls = AtomicInteger()
        val execution = ManualExecutionPort().apply {
            beforeExecute = {
                if (executeCalls.incrementAndGet() == 1) {
                    firstExecuteEntered.countDown()
                    awaitIgnoringInterrupts(releaseFirstExecute)
                }
            }
        }
        val observed = CopyOnWriteArrayList<AndroidVpnServiceCleanupKey>()
        val fixture = fixture(execution = execution)
        val firstAdmission = AtomicReference<AndroidVpnServiceCleanupAdmission>()
        val secondAdmission = AtomicReference<AndroidVpnServiceCleanupAdmission>()
        val first = Thread(
            {
                firstAdmission.set(
                    fixture.owner.admit(
                        spec(DURABLE_A) { context ->
                            observed += context.key
                            AndroidVpnServiceCleanupAttemptResult.Completed
                        },
                    ),
                )
            },
            "vpn-cleanup-first-admission",
        ).apply { start() }
        assertTrue(firstExecuteEntered.await(TEST_WAIT_SECONDS, TimeUnit.SECONDS))
        val second = Thread(
            {
                secondAdmission.set(
                    fixture.owner.admit(
                        spec(DURABLE_B) { context ->
                            observed += context.key
                            AndroidVpnServiceCleanupAttemptResult.Completed
                        },
                    ),
                )
            },
            "vpn-cleanup-second-admission",
        ).apply { start() }

        awaitState(second, Thread.State.BLOCKED)
        assertEquals(1, executeCalls.get())
        assertEquals(1, fixture.owner.snapshot().tasks.size)

        releaseFirstExecute.countDown()
        join(first)
        join(second)

        accepted(checkNotNull(firstAdmission.get()))
        accepted(checkNotNull(secondAdmission.get()))
        assertEquals(2, fixture.execution.queuedCount)
        fixture.execution.runAll()
        assertEquals(listOf(DURABLE_A, DURABLE_B), observed)
    }

    @Test
    fun `deadline and executor faults terminalize exact task without retained work`() {
        listOf(1, 2).forEach { rejectedScheduleCall ->
            val deadlines = FakeDeadlinePort(rejectScheduleCall = rejectedScheduleCall)
            val fixture = fixture(deadlines = deadlines)

            val terminal = rejected(fixture.owner.admit(spec(DURABLE_A)))

            assertEquals(AndroidVpnServiceCleanupTerminalKind.RejectedDeadlineLane, terminal.kind)
            assertTrue(fixture.owner.snapshot().tasks.isEmpty())
            assertEquals(0, fixture.execution.queuedCount)
        }

        val execution = ManualExecutionPort().apply {
            rejection = RejectedExecutionException("closed")
        }
        val fixture = fixture(execution = execution)

        val terminal = rejected(fixture.owner.admit(spec(DURABLE_A)))

        assertEquals(AndroidVpnServiceCleanupTerminalKind.RejectedExecutor, terminal.kind)
        assertTrue(fixture.deadlines.tasks.all(FakeDeadlineTask::cancelled))
        assertTrue(fixture.owner.snapshot().tasks.isEmpty())
    }

    @Test
    fun `terminal observer failure is contained and counted`() {
        val fixture = fixture(
            terminalObserver = { throw IllegalStateException("injected observer failure") },
        )

        accepted(fixture.owner.admit(spec(DURABLE_A)))
        fixture.execution.runNext()

        assertEquals(AndroidVpnServiceCleanupTerminalKind.Succeeded, terminalKind(fixture))
        assertEquals(1L, fixture.owner.snapshot().terminalObserverFailureCount)
    }

    @Test
    fun `bounded durable terminal history survives a later provisional terminal`() {
        val fixture = fixture()

        (1L..10L).forEach { serviceGeneration ->
            accepted(fixture.owner.admit(spec(durableKey(serviceGeneration))))
            fixture.execution.runNext()
        }
        accepted(fixture.owner.admit(spec(PROVISIONAL_C)))
        fixture.execution.runNext()

        val snapshot = fixture.owner.snapshot()
        assertEquals(PROVISIONAL_C, snapshot.lastTerminal?.key)
        assertEquals(8, snapshot.recentDurableTerminals.size)
        assertEquals(
            (3L..10L).toList(),
            snapshot.recentDurableTerminals.map { terminal ->
                (terminal.key as AndroidVpnServiceCleanupKey.DurableRetirement)
                    .serviceOwnerGeneration
            },
        )
        assertNull(snapshot.durableTerminalForServiceGeneration(1L))
        val exact = checkNotNull(snapshot.durableTerminalForServiceGeneration(10L))
        val exactKey = exact.key as AndroidVpnServiceCleanupKey.DurableRetirement
        assertEquals(AndroidVpnServiceCleanupTerminalKind.Succeeded, exact.kind)
        assertEquals(10L, exactKey.serviceOwnerGeneration)
        assertEquals(10L, exactKey.nativeServiceIdentity.serviceGeneration)
    }

    @Test
    fun `close terminalizes retained work and rejects later admission in new owner generation`() {
        val fixture = fixture()
        accepted(fixture.owner.admit(spec(DURABLE_A)))
        accepted(fixture.owner.admit(spec(DURABLE_B)))

        assertTrue(fixture.owner.closeForTests(timeoutMs = 0))

        val closed = fixture.owner.snapshot()
        assertEquals(AndroidVpnServiceCleanupLifecycle.Closed, closed.lifecycle)
        assertEquals(2L, closed.ownerGeneration)
        assertTrue(closed.tasks.isEmpty())
        assertTrue(fixture.execution.shutdown)
        assertTrue(fixture.deadlines.shutdown)

        val late = rejected(fixture.owner.admit(spec(PROVISIONAL_C)))
        assertEquals(AndroidVpnServiceCleanupTerminalKind.ClosedBeforeStart, late.kind)
        assertEquals(2L, late.ticket.ownerGeneration)
    }

    private fun fixture(
        execution: ManualExecutionPort = ManualExecutionPort(),
        deadlines: FakeDeadlinePort = FakeDeadlinePort(),
        recoveryResults: List<AndroidBoundedAsyncRecoveryResult> = emptyList(),
        reservedDurableCapacity: Int = 0,
        terminalObserver: (AndroidVpnServiceCleanupTerminal) -> Unit = {},
    ): Fixture {
        execution.recoveryResults.addAll(recoveryResults)
        val clock = FakeClock(START_ELAPSED_MS)
        val terminals = CopyOnWriteArrayList<AndroidVpnServiceCleanupTerminal>()
        val owner = AndroidVpnServiceCleanupAsyncOwner(
            execution = execution,
            deadlines = deadlines,
            elapsedMs = clock::now,
            capacity = 2,
            reservedDurableCapacity = reservedDurableCapacity,
            terminalObserver = { terminal ->
                terminals += terminal
                terminalObserver(terminal)
            },
        )
        return Fixture(clock, execution, deadlines, terminals, owner)
    }

    private fun spec(
        key: AndroidVpnServiceCleanupKey,
        startTimeoutMs: Long = START_TIMEOUT_MS,
        totalTimeoutMs: Long = TOTAL_TIMEOUT_MS,
        execute: (AndroidVpnServiceCleanupAttemptContext) -> AndroidVpnServiceCleanupAttemptResult = {
            AndroidVpnServiceCleanupAttemptResult.Completed
        },
    ) = AndroidVpnServiceCleanupTaskSpec(
        key = key,
        startTimeoutMs = startTimeoutMs,
        totalTimeoutMs = totalTimeoutMs,
        executeAttempt = execute,
    )

    private fun accepted(
        admission: AndroidVpnServiceCleanupAdmission,
    ): AndroidVpnServiceCleanupTaskTicket =
        (admission as AndroidVpnServiceCleanupAdmission.Accepted).ticket

    private fun rejected(
        admission: AndroidVpnServiceCleanupAdmission,
    ): AndroidVpnServiceCleanupTerminal =
        (admission as AndroidVpnServiceCleanupAdmission.Rejected).terminal

    private fun task(fixture: Fixture): AndroidVpnServiceCleanupTaskSnapshot =
        fixture.owner.snapshot().tasks.single()

    private fun terminalKind(fixture: Fixture): AndroidVpnServiceCleanupTerminalKind? =
        fixture.owner.snapshot().lastTerminal?.kind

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

    private fun join(thread: Thread) {
        thread.join(TimeUnit.SECONDS.toMillis(TEST_WAIT_SECONDS))
        assertFalse("worker did not finish", thread.isAlive)
    }

    private fun awaitState(thread: Thread, expected: Thread.State) {
        val timeoutNanos = TimeUnit.SECONDS.toNanos(TEST_WAIT_SECONDS)
        val startedAt = System.nanoTime()
        while (
            thread.state != expected &&
            (System.nanoTime() - startedAt).coerceAtLeast(0) < timeoutNanos
        ) {
            Thread.yield()
        }
        assertEquals("thread did not reach $expected", expected, thread.state)
    }

    private data class Fixture(
        val clock: FakeClock,
        val execution: ManualExecutionPort,
        val deadlines: FakeDeadlinePort,
        val terminals: CopyOnWriteArrayList<AndroidVpnServiceCleanupTerminal>,
        val owner: AndroidVpnServiceCleanupAsyncOwner,
    )

    private class FakeClock(initialElapsedMs: Long) {
        private val elapsedMs = AtomicLong(initialElapsedMs)

        fun now(): Long = elapsedMs.get()

        fun advance(deltaMs: Long) {
            require(deltaMs >= 0)
            elapsedMs.addAndGet(deltaMs)
        }
    }

    private class ManualExecutionPort : AndroidVpnServiceCleanupExecutionPort {
        private val queue = ArrayDeque<AndroidBoundedAsyncTask>()
        val retained = CopyOnWriteArrayList<AndroidBoundedAsyncTask>()
        val recoveryResults = ArrayDeque<AndroidBoundedAsyncRecoveryResult>()
        val recoveryOutcomes = CopyOnWriteArrayList<AndroidBoundedAsyncRecoveryResult>()

        @Volatile
        var rejection: Throwable? = null

        @Volatile
        var beforeExecute: ((AndroidBoundedAsyncTask) -> Unit)? = null

        @Volatile
        var inline = false

        @Volatile
        var shutdown = false

        val queuedCount: Int
            get() = synchronized(queue) { queue.size }

        override fun execute(task: AndroidBoundedAsyncTask) {
            beforeExecute?.invoke(task)
            rejection?.let { failure ->
                rejection = null
                throw failure
            }
            retained += task
            if (inline) {
                task.run()
            } else {
                synchronized(queue) { queue.addLast(task) }
            }
        }

        override fun remove(task: AndroidBoundedAsyncTask): Boolean = synchronized(queue) {
            queue.remove(task)
        }

        override fun recoverAfterUnresponsiveTask(
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult {
            val result = synchronized(recoveryResults) {
                if (recoveryResults.isEmpty()) {
                    AndroidBoundedAsyncRecoveryResult.NotRunning
                } else {
                    recoveryResults.removeFirst()
                }
            }
            recoveryOutcomes += result
            return result
        }

        override fun taskFinished(task: AndroidBoundedAsyncTask) = Unit

        override fun shutdownNow(): List<Runnable> {
            shutdown = true
            return synchronized(queue) {
                buildList {
                    while (queue.isNotEmpty()) add(queue.removeFirst())
                }
            }
        }

        override fun awaitTermination(timeoutMs: Long): Boolean = true

        fun runNext() = next().run()

        fun runAll() {
            while (queuedCount > 0) runNext()
        }

        fun startNext(): Thread = Thread(next(), "vpn-cleanup-owner-test").apply { start() }

        private fun next(): AndroidBoundedAsyncTask = synchronized(queue) { queue.removeFirst() }
    }

    private class FakeDeadlinePort(
        private val rejectScheduleCall: Int? = null,
    ) : AndroidVpnServiceCleanupDeadlinePort {
        val tasks = CopyOnWriteArrayList<FakeDeadlineTask>()
        private val scheduleCalls = AtomicInteger()

        @Volatile
        var shutdown = false

        val activeCount: Int
            get() = tasks.count { !it.cancelled && !it.ran }

        override fun schedule(
            delayMs: Long,
            action: () -> Unit,
        ): AndroidBoundedDeadlineHandle? {
            if (scheduleCalls.incrementAndGet() == rejectScheduleCall) return null
            return FakeDeadlineTask(delayMs, action).also(tasks::add)
        }

        override fun shutdownNow() {
            shutdown = true
            tasks.filter { !it.ran }.forEach { it.cancelAndAwait(0) }
        }

        override fun awaitTermination(timeoutMs: Long): Boolean = true

        fun runActiveWithDelay(delayMs: Long) {
            tasks.first { it.delayMs == delayMs && !it.cancelled && !it.ran }.run()
        }
    }

    private class FakeDeadlineTask(
        val delayMs: Long,
        private val action: () -> Unit,
    ) : AndroidBoundedDeadlineHandle {
        @Volatile
        var cancelled = false

        @Volatile
        var ran = false

        override fun cancelAndAwait(timeoutMs: Long): Boolean {
            cancelled = true
            return true
        }

        fun run() {
            if (cancelled || ran) return
            ran = true
            action()
        }
    }

    private companion object {
        const val START_ELAPSED_MS = 1_000L
        const val START_TIMEOUT_MS = 100L
        const val BOOTSTRAP_DELAY_MS = 400L
        const val SHORT_TOTAL_TIMEOUT_MS = 250L
        const val TOTAL_TIMEOUT_MS = 1_000L
        const val RETRY_DELAY_MS = 10L
        const val TEST_WAIT_SECONDS = 5L

        val PROCESS_EPOCH = AndroidPlatformNativeRuntimeProcessEpoch(
            "pe1:" + "01".repeat(32),
        )
        val DURABLE_A = durableKey(1)
        val DURABLE_B = durableKey(2)
        val PROVISIONAL_C = AndroidVpnServiceCleanupKey.ProvisionalForeground(
            processEpoch = PROCESS_EPOCH,
            serviceInstanceID = AndroidVpnServiceProcessInstanceID(3),
            foregroundGeneration = 1,
        )
        val PROVISIONAL_D = AndroidVpnServiceCleanupKey.ProvisionalForeground(
            processEpoch = PROCESS_EPOCH,
            serviceInstanceID = AndroidVpnServiceProcessInstanceID(4),
            foregroundGeneration = 1,
        )

        fun durableKey(generation: Long) = AndroidVpnServiceCleanupKey.DurableRetirement(
            processEpoch = PROCESS_EPOCH,
            serviceOwnerGeneration = generation,
            nativeServiceIdentity = AndroidPlatformNativeRuntimeServiceIdentity(
                processEpoch = PROCESS_EPOCH,
                serviceGeneration = generation,
            ),
        )
    }
}

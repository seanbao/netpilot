package app.netpilot.android

import java.util.ArrayDeque
import java.util.concurrent.CountDownLatch
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class NotificationStopProcessDeathDebugAsyncOwnerTest {
    @Test
    fun `success publishes durable outcome and terminal before releasing owner capacity`() {
        val fixture = fixture()
        val completion = FakeCompletion(onFinish = { fixture.events += "completion" })

        val ticket = accepted(fixture.owner.admit(fixture.request, completion))
        fixture.execution.runNext()

        assertEquals(1L, ticket.taskID)
        assertEquals(
            listOf("deadline-cancel", "outcome:arm", "terminal:Success", "completion"),
            fixture.events,
        )
        assertEquals(1, completion.finishes)
        assertEquals(NotificationStopProcessDeathDebugTerminalKind.Success, fixture.owner.snapshot().lastTerminal?.kind)
        assertNull(fixture.owner.snapshot().active)
    }

    @Test
    fun `deadline rejection never submits and fails the job lease exactly once`() {
        val fixture = fixture(deadlineRejection = true)
        val completion = FakeCompletion(onFinish = { fixture.events += "completion" })

        val terminal = rejected(fixture.owner.admit(fixture.request, completion))

        assertEquals(NotificationStopProcessDeathDebugTerminalKind.RejectedDeadlineLane, terminal.kind)
        assertEquals(0, fixture.execution.queuedCount)
        assertEquals(1, completion.finishes)
        assertEquals(listOf("failure:RejectedDeadlineLane", "completion"), fixture.events)
    }

    @Test
    fun `executor rejection cancels deadline and records one failed terminal`() {
        val execution = ManualExecutionPort().apply {
            rejection = RejectedExecutionException("closed")
        }
        val fixture = fixture(execution = execution)
        val completion = FakeCompletion(onFinish = { fixture.events += "completion" })

        val terminal = rejected(fixture.owner.admit(fixture.request, completion))

        assertEquals(NotificationStopProcessDeathDebugTerminalKind.RejectedExecutor, terminal.kind)
        assertTrue(fixture.deadlines.tasks.single().cancelled)
        assertEquals(1, completion.finishes)
        assertEquals(1, fixture.failureTerminals.size)
    }

    @Test
    fun `running timeout interrupts rotates and fences late success evidence`() {
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val fixture = fixture(
            execute = {
                entered.countDown()
                awaitIgnoringInterrupts(release)
                NotificationStopProcessDeathDebugOutcome("late")
            },
        )
        fixture.execution.recovery = AndroidBoundedAsyncRecoveryResult.Rotated
        val completion = FakeCompletion(onFinish = { fixture.events += "completion" })
        accepted(fixture.owner.admit(fixture.request, completion))
        val worker = fixture.execution.startNext()
        assertTrue(entered.await(TEST_WAIT_SECONDS, TimeUnit.SECONDS))

        fixture.deadlines.runNext()

        assertEquals(NotificationStopProcessDeathDebugTerminalKind.TimedOutUnknown, fixture.owner.snapshot().lastTerminal?.kind)
        assertEquals(1, completion.finishes)
        assertEquals(1, fixture.execution.interrupts.get())
        assertEquals(listOf(AndroidBoundedAsyncRecoveryResult.Rotated), fixture.execution.recoveries)
        assertTrue(fixture.events.indexOf("recover") < fixture.events.indexOf("failure:TimedOutUnknown"))
        assertTrue(fixture.events.indexOf("failure:TimedOutUnknown") < fixture.events.indexOf("completion"))

        release.countDown()
        join(worker)

        assertTrue(fixture.successOutcomes.isEmpty())
        assertEquals(1L, fixture.owner.snapshot().lateCompletionCount)
        assertEquals(NotificationStopProcessDeathDebugTerminalKind.TimedOutUnknown, fixture.owner.snapshot().lastTerminal?.kind)
        assertEquals(1, completion.finishes)
    }

    @Test
    fun `job completion failure records lifecycle failure after durable success`() {
        val fixture = fixture()
        val completionFailure = IllegalStateException("job lease closed")
        val completion = FakeCompletion(failure = completionFailure)

        accepted(fixture.owner.admit(fixture.request, completion))
        fixture.execution.runNext()

        assertEquals(1, completion.finishes)
        assertEquals(listOf(NotificationStopProcessDeathDebugTerminalKind.CompletionFailed), fixture.failureTerminals.map { it.kind })
        assertEquals(listOf(NotificationStopProcessDeathDebugTerminalKind.Success), fixture.successTerminals.map { it.kind })
        assertTrue(
            fixture.events.indexOf("terminal:Success") <
                fixture.events.indexOf("failure:CompletionFailed"),
        )
        assertEquals(NotificationStopProcessDeathDebugTerminalKind.CompletionFailed, fixture.owner.snapshot().lastTerminal?.kind)
    }

    @Test
    fun `success evidence writer failure cannot publish a success terminal`() {
        val fixture = fixture(outcomeFailure = IllegalStateException("atomic write failed"))
        val completion = FakeCompletion()

        accepted(fixture.owner.admit(fixture.request, completion))
        fixture.execution.runNext()

        assertEquals(1, completion.finishes)
        assertEquals(NotificationStopProcessDeathDebugTerminalKind.EvidenceFailed, fixture.owner.snapshot().lastTerminal?.kind)
        assertTrue(fixture.successTerminals.isEmpty())
        assertEquals(listOf(NotificationStopProcessDeathDebugTerminalKind.EvidenceFailed), fixture.failureTerminals.map { it.kind })
    }

    @Test
    fun `settling success retains capacity and cancels deadline before blocked evidence`() {
        val publishEntered = CountDownLatch(1)
        val releasePublish = CountDownLatch(1)
        val fixture = fixture(
            beforePublishOutcome = {
                publishEntered.countDown()
                awaitIgnoringInterrupts(releasePublish)
            },
        )
        val firstCompletion = FakeCompletion(onFinish = { fixture.events += "first-completion" })
        accepted(fixture.owner.admit(fixture.request, firstCompletion))
        val worker = fixture.execution.startNext()
        assertTrue(publishEntered.await(TEST_WAIT_SECONDS, TimeUnit.SECONDS))

        val rejectedCompletion = FakeCompletion()
        val rejection = rejected(fixture.owner.admit(request(), rejectedCompletion))

        assertEquals(NotificationStopProcessDeathDebugTerminalKind.RejectedCapacity, rejection.kind)
        assertEquals(1, rejectedCompletion.finishes)
        assertTrue(fixture.deadlines.tasks.single().cancelled)
        assertTrue(fixture.owner.snapshot().active != null)

        releasePublish.countDown()
        join(worker)

        assertNull(fixture.owner.snapshot().active)
        assertEquals(1, firstCompletion.finishes)
    }

    @Test
    fun `pending result setter is attempted once and finish is exact once when setter throws`() {
        val setterCalls = AtomicInteger()
        val finishCalls = AtomicInteger()
        val cancelCalls = AtomicInteger()
        val stages = mutableListOf<String>()
        val completion = NotificationStopProcessDeathPendingCompletion(
            applyResult = { _, _ ->
                setterCalls.incrementAndGet()
                throw IllegalStateException("result channel closed")
            },
            finishPending = { finishCalls.incrementAndGet() },
            cancelAdmission = { cancelCalls.incrementAndGet() },
            reportFailure = { stage, _ -> stages += stage },
            reportReporterFailure = { _, _ -> error("unexpected reporter failure") },
        )

        completion.applyAndFinish(true, "accepted")
        completion.applyAndFinish(false, "must-not-retry")

        assertEquals(1, setterCalls.get())
        assertEquals(1, finishCalls.get())
        assertEquals(1, cancelCalls.get())
        assertEquals(listOf("result-apply"), stages)
    }

    @Test
    fun `pending result finish failure is reported once without retrying result application`() {
        val setterCalls = AtomicInteger()
        val finishCalls = AtomicInteger()
        val cancelCalls = AtomicInteger()
        val stages = mutableListOf<String>()
        val completion = NotificationStopProcessDeathPendingCompletion(
            applyResult = { _, _ -> setterCalls.incrementAndGet() },
            finishPending = {
                finishCalls.incrementAndGet()
                throw IllegalStateException("finish failed")
            },
            cancelAdmission = { cancelCalls.incrementAndGet() },
            reportFailure = { stage, _ -> stages += stage },
            reportReporterFailure = { _, _ -> error("unexpected reporter failure") },
        )

        completion.applyAndFinish(true, "accepted")
        completion.applyAndFinish(false, "must-not-retry")

        assertEquals(1, setterCalls.get())
        assertEquals(1, finishCalls.get())
        assertEquals(1, cancelCalls.get())
        assertEquals(listOf("finish"), stages)
    }

    private fun fixture(
        execution: ManualExecutionPort = ManualExecutionPort(),
        deadlineRejection: Boolean = false,
        outcomeFailure: Throwable? = null,
        beforePublishOutcome: () -> Unit = {},
        execute: (NotificationStopProcessDeathDebugExecutionPermit) -> NotificationStopProcessDeathDebugOutcome = {
            NotificationStopProcessDeathDebugOutcome("arm")
        },
    ): Fixture {
        val events = mutableListOf<String>()
        val deadlines = ManualDeadlinePort(deadlineRejection, events)
        val outcomes = mutableListOf<NotificationStopProcessDeathDebugOutcome>()
        val successes = mutableListOf<NotificationStopProcessDeathDebugTerminal>()
        val failures = mutableListOf<NotificationStopProcessDeathDebugTerminal>()
        val owner = NotificationStopProcessDeathDebugAsyncOwner(
            execution = execution,
            deadlines = deadlines,
            settlements = ImmediateSettlementPort(),
            elapsedMs = { 1_000L },
            timeoutMs = 100L,
            publishOutcome = { _, _, outcome ->
                beforePublishOutcome()
                outcomeFailure?.let { throw it }
                outcomes += outcome
                events += "outcome:${outcome.value}"
            },
            publishSuccessTerminal = { terminal ->
                successes += terminal
                events += "terminal:${terminal.kind}"
            },
            publishFailureTerminal = { terminal ->
                failures += terminal
                events += "failure:${terminal.kind}"
            },
            reportReporterFailure = { _, failure -> throw failure },
        )
        execution.events = events
        val request = request(execute)
        return Fixture(owner, execution, deadlines, events, outcomes, successes, failures, request)
    }

    private fun request(
        execute: (NotificationStopProcessDeathDebugExecutionPermit) -> NotificationStopProcessDeathDebugOutcome = {
            NotificationStopProcessDeathDebugOutcome("arm")
        },
    ) = NotificationStopProcessDeathDebugWorkRequest(
        key = NotificationStopProcessDeathDebugWorkKey(
            operation = NotificationStopProcessDeathDebugOperation.Arm,
            scenarioToken = TOKEN,
        ),
        execute = execute,
    )

    private fun accepted(
        admission: NotificationStopProcessDeathDebugAdmission,
    ): NotificationStopProcessDeathDebugTaskTicket =
        (admission as NotificationStopProcessDeathDebugAdmission.Accepted).ticket

    private fun rejected(
        admission: NotificationStopProcessDeathDebugAdmission,
    ): NotificationStopProcessDeathDebugTerminal =
        (admission as NotificationStopProcessDeathDebugAdmission.Rejected).terminal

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

    private data class Fixture(
        val owner: NotificationStopProcessDeathDebugAsyncOwner,
        val execution: ManualExecutionPort,
        val deadlines: ManualDeadlinePort,
        val events: MutableList<String>,
        val successOutcomes: MutableList<NotificationStopProcessDeathDebugOutcome>,
        val successTerminals: MutableList<NotificationStopProcessDeathDebugTerminal>,
        val failureTerminals: MutableList<NotificationStopProcessDeathDebugTerminal>,
        val request: NotificationStopProcessDeathDebugWorkRequest,
    )

    private class FakeCompletion(
        private val failure: Throwable? = null,
        private val onFinish: () -> Unit = {},
    ) : NotificationStopProcessDeathDebugTaskCompletion {
        var finishes = 0
            private set

        override fun finish() {
            finishes += 1
            onFinish()
            failure?.let { throw it }
        }
    }

    private class ManualExecutionPort : NotificationStopProcessDeathDebugExecutionPort {
        private val queued = ArrayDeque<AndroidBoundedAsyncTask>()
        var rejection: Throwable? = null
        var recovery = AndroidBoundedAsyncRecoveryResult.NotRunning
        val recoveries = mutableListOf<AndroidBoundedAsyncRecoveryResult>()
        val interrupts = AtomicInteger()
        var events: MutableList<String>? = null

        val queuedCount: Int
            get() = synchronized(queued) { queued.size }

        override fun execute(task: AndroidBoundedAsyncTask) {
            rejection?.let { throw it }
            synchronized(queued) { queued += task }
        }

        override fun remove(task: AndroidBoundedAsyncTask): Boolean = synchronized(queued) {
            queued.remove(task)
        }

        override fun recoverAfterUnresponsiveTask(task: AndroidBoundedAsyncTask): AndroidBoundedAsyncRecoveryResult {
            interrupts.incrementAndGet()
            events?.add("recover")
            recoveries += recovery
            return recovery
        }

        override fun taskFinished(task: AndroidBoundedAsyncTask) = Unit

        override fun shutdownNow(): List<Runnable> = emptyList()

        override fun awaitTermination(timeoutMs: Long): Boolean = true

        fun runNext() = next().run()

        fun startNext(): Thread = Thread(next(), "notification-stop-debug-owner-test").apply { start() }

        private fun next(): AndroidBoundedAsyncTask = synchronized(queued) { queued.removeFirst() }
    }

    private class ManualDeadlinePort(
        private val reject: Boolean,
        private val events: MutableList<String>,
    ) : NotificationStopProcessDeathDebugDeadlinePort {
        val tasks = mutableListOf<ManualDeadline>()

        override fun schedule(delayMs: Long, action: () -> Unit): AndroidBoundedDeadlineHandle? {
            if (reject) return null
            return ManualDeadline(action, events).also(tasks::add)
        }

        override fun shutdownNow() = Unit

        override fun awaitTermination(timeoutMs: Long): Boolean = true

        fun runNext() = tasks.first { !it.cancelled && !it.ran }.run()
    }

    private class ManualDeadline(
        private val action: () -> Unit,
        private val events: MutableList<String>,
    ) : AndroidBoundedDeadlineHandle {
        var cancelled = false
        var ran = false

        override fun cancelAndAwait(timeoutMs: Long): Boolean {
            cancelled = true
            events += "deadline-cancel"
            return true
        }

        fun run() {
            if (cancelled || ran) return
            ran = true
            action()
        }
    }

    private class ImmediateSettlementPort : NotificationStopProcessDeathDebugSettlementPort {
        override fun execute(action: () -> Unit): Boolean {
            action()
            return true
        }

        override fun shutdownNow() = Unit

        override fun awaitTermination(timeoutMs: Long): Boolean = true
    }

    private companion object {
        const val TOKEN = "0123456789abcdef0123456789abcdef"
        const val TEST_WAIT_SECONDS = 2L
    }
}

package app.netpilot.android

import java.util.ArrayDeque
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.CountDownLatch
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnServiceUnadmittedForegroundCleanupTest {
    @Test
    fun `process owner binds one epoch and allocates monotonic Service instance IDs`() {
        val fixture = fixture()

        val first = fixture.processOwner.nextServiceInstance()
        val second = fixture.processOwner.nextServiceInstance()

        assertEquals(PROCESS_EPOCH, fixture.processOwner.processEpoch)
        assertEquals(PROCESS_EPOCH, first.processEpoch)
        assertEquals(PROCESS_EPOCH, second.processEpoch)
        assertTrue(first.serviceInstanceID.value > 0)
        assertEquals(first.serviceInstanceID.value + 1, second.serviceInstanceID.value)
    }

    @Test
    fun `claimed old stop linearizes before a newer foreground start and generation mark`() {
        val cleanup = AndroidVpnServiceDurableLogicalCleanupTracker()
        val oldGeneration = cleanup.markForegroundStarted()
        val claim = (
            cleanup.claimForegroundCleanup(oldGeneration) as
                AndroidVpnServiceForegroundCleanupClaimAdmission.Claimed
            ).claim
        val stopEntered = CountDownLatch(1)
        val releaseStop = CountDownLatch(1)
        val newStartInvoked = CountDownLatch(1)
        val order = CopyOnWriteArrayList<String>()
        val oldWorker = Thread {
            assertEquals(
                AndroidVpnServiceExactForegroundCleanupAttempt.Completed,
                claim.attempt {
                    stopEntered.countDown()
                    assertTrue(releaseStop.await(TEST_WAIT_SECONDS, TimeUnit.SECONDS))
                    order += "stop-old"
                    true
                },
            )
        }.apply { start() }
        assertTrue(stopEntered.await(TEST_WAIT_SECONDS, TimeUnit.SECONDS))

        val newStart = Thread {
            cleanup.startForegroundAndMark {
                order += "start-new"
                newStartInvoked.countDown()
                true
            }
        }.apply { start() }

        assertFalse(newStartInvoked.await(100, TimeUnit.MILLISECONDS))
        releaseStop.countDown()
        oldWorker.join(TimeUnit.SECONDS.toMillis(TEST_WAIT_SECONDS))
        newStart.join(TimeUnit.SECONDS.toMillis(TEST_WAIT_SECONDS))

        assertFalse(oldWorker.isAlive)
        assertFalse(newStart.isAlive)
        assertEquals(listOf("stop-old", "start-new"), order)
        assertEquals(oldGeneration + 1, cleanup.pendingForegroundGeneration())
        claim.release()
    }

    @Test
    fun `cleanup admitted for old foreground generation cannot stop a later generation`() {
        val stopCalls = AtomicInteger()
        val fixture = fixture(stopForeground = {
            stopCalls.incrementAndGet()
            true
        })
        val oldGeneration = fixture.logicalCleanup.markForegroundStarted()
        val oldAdmission = fixture.scheduler.schedule("destroy")
        val newGeneration = fixture.logicalCleanup.markForegroundStarted()

        assertTrue(oldAdmission is AndroidVpnServiceCleanupAdmission.Accepted)
        fixture.execution.runNext()

        assertEquals(0, stopCalls.get())
        assertEquals(newGeneration, fixture.logicalCleanup.pendingForegroundGeneration())
        assertEquals(AndroidVpnServiceCleanupTerminalKind.Succeeded, fixture.terminals.single().kind)
        assertEquals(1, fixture.execution.queuedCount)

        fixture.execution.runNext()
        assertEquals(1, stopCalls.get())
        assertNull(fixture.logicalCleanup.pendingForegroundGeneration())
        assertEquals(2, fixture.terminals.size)
        assertTrue(newGeneration > oldGeneration)
    }

    @Test
    fun `destroy and revoke cleanup sources coalesce on exact provisional key`() {
        val fixture = fixture()
        fixture.logicalCleanup.markForegroundStarted()

        val destroy = fixture.scheduler.schedule("destroy")
        val revoke = fixture.scheduler.schedule("revoke")

        val ticket = (destroy as AndroidVpnServiceCleanupAdmission.Accepted).ticket
        assertEquals(AndroidVpnServiceCleanupAdmission.Coalesced(ticket), revoke)
        assertEquals(1, fixture.execution.queuedCount)
        assertEquals(1L, fixture.processOwner.snapshot().coalescedCount)

        fixture.execution.runNext()
        assertEquals(AndroidVpnServiceCleanupTerminalKind.Succeeded, fixture.terminals.single().kind)
    }

    @Test
    fun `transient framework stop failures use typed retry and then succeed`() {
        val attempts = AtomicInteger()
        val fixture = fixture(stopForeground = { attempts.incrementAndGet() >= 3 })
        fixture.logicalCleanup.markForegroundStarted()

        assertTrue(fixture.scheduler.schedule("retry") is AndroidVpnServiceCleanupAdmission.Accepted)
        fixture.execution.runNext()
        assertEquals(AndroidVpnServiceCleanupPhase.RetryWaiting, fixture.processOwner.snapshot().tasks.single().phase)

        fixture.deadlines.runActiveWithDelay(RETRY_DELAY_MS)
        fixture.execution.runNext()
        assertEquals(AndroidVpnServiceCleanupPhase.RetryWaiting, fixture.processOwner.snapshot().tasks.single().phase)

        fixture.deadlines.runActiveWithDelay(RETRY_DELAY_MS)
        fixture.execution.runNext()

        assertEquals(3, attempts.get())
        assertNull(fixture.logicalCleanup.pendingForegroundGeneration())
        assertEquals(AndroidVpnServiceCleanupTerminalKind.Succeeded, fixture.terminals.single().kind)
    }

    @Test
    fun `bounded repeated framework stop failure becomes typed permanent terminal`() {
        val attempts = AtomicInteger()
        val fixture = fixture(stopForeground = {
            attempts.incrementAndGet()
            false
        })
        fixture.logicalCleanup.markForegroundStarted()

        assertTrue(fixture.scheduler.schedule("permanent") is AndroidVpnServiceCleanupAdmission.Accepted)
        repeat(MAX_EXECUTION_ATTEMPTS - 1) {
            fixture.execution.runNext()
            fixture.deadlines.runActiveWithDelay(RETRY_DELAY_MS)
        }
        fixture.execution.runNext()

        val terminal = fixture.terminals.single()
        assertEquals(MAX_EXECUTION_ATTEMPTS, attempts.get())
        assertEquals(AndroidVpnServiceCleanupTerminalKind.FailedPermanent, terminal.kind)
        assertFalse(terminal.requiresProcessRestart)
        assertTrue(fixture.processOwner.snapshot().tasks.isEmpty())
        assertTrue(fixture.logicalCleanup.hasForegroundStart())
        val released = fixture.logicalCleanup.claimForegroundCleanup(
            checkNotNull(fixture.logicalCleanup.pendingForegroundGeneration()),
        )
        assertTrue(released is AndroidVpnServiceForegroundCleanupClaimAdmission.Claimed)
        (released as AndroidVpnServiceForegroundCleanupClaimAdmission.Claimed).claim.release()
    }

    @Test
    fun `capacity rejection is returned and diagnosed without fallback execution`() {
        val base = fixture()
        val schedulers = (1..3).map {
            val logicalCleanup = AndroidVpnServiceDurableLogicalCleanupTracker().also {
                it.markForegroundStarted()
            }
            AndroidVpnServiceUnadmittedForegroundCleanupScheduler(
                cleanupOwner = base.processOwner,
                serviceInstance = base.processOwner.nextServiceInstance(),
                logicalCleanup = logicalCleanup,
                stopForeground = { true },
                terminalObserver = { _, terminal -> base.terminals += terminal },
                policy = POLICY,
            )
        }

        assertTrue(schedulers[0].schedule("first") is AndroidVpnServiceCleanupAdmission.Accepted)
        assertTrue(schedulers[1].schedule("second") is AndroidVpnServiceCleanupAdmission.Accepted)
        val rejected = schedulers[2].schedule("third") as AndroidVpnServiceCleanupAdmission.Rejected

        assertEquals(AndroidVpnServiceCleanupTerminalKind.RejectedCapacity, rejected.terminal.kind)
        assertFalse(rejected.terminal.requiresProcessRestart)
        assertEquals(2, base.execution.queuedCount)
        assertEquals(rejected.terminal, base.terminals.single())
    }

    @Test
    fun `superseded generation re-admits after an older different key and preserves capacity diagnostics`() {
        val base = fixture()
        val otherCleanup = AndroidVpnServiceDurableLogicalCleanupTracker().also {
            it.markForegroundStarted()
        }
        val other = AndroidVpnServiceUnadmittedForegroundCleanupScheduler(
            cleanupOwner = base.processOwner,
            serviceInstance = base.processOwner.nextServiceInstance(),
            logicalCleanup = otherCleanup,
            stopForeground = { true },
            terminalObserver = { _, terminal -> base.terminals += terminal },
            policy = POLICY,
        )
        val baseOldGeneration = base.logicalCleanup.markForegroundStarted()
        assertTrue(base.scheduler.schedule("base-old") is AndroidVpnServiceCleanupAdmission.Accepted)
        assertTrue(other.schedule("other") is AndroidVpnServiceCleanupAdmission.Accepted)
        val baseNewGeneration = base.logicalCleanup.markForegroundStarted()

        base.execution.runNext()

        val retainedKeys = base.processOwner.snapshot().tasks.map(AndroidVpnServiceCleanupTaskSnapshot::key)
        assertEquals(2, retainedKeys.size)
        val olderDifferentKey = retainedKeys[0] as
            AndroidVpnServiceCleanupKey.ProvisionalForeground
        val autonomouslyReadmitted = retainedKeys[1] as
            AndroidVpnServiceCleanupKey.ProvisionalForeground
        assertEquals(1L, olderDifferentKey.foregroundGeneration)
        assertEquals(baseNewGeneration, autonomouslyReadmitted.foregroundGeneration)
        assertFalse(olderDifferentKey.serviceInstanceID == autonomouslyReadmitted.serviceInstanceID)
        assertTrue(baseNewGeneration > baseOldGeneration)

        val thirdCleanup = AndroidVpnServiceDurableLogicalCleanupTracker().also {
            it.markForegroundStarted()
        }
        val third = AndroidVpnServiceUnadmittedForegroundCleanupScheduler(
            cleanupOwner = base.processOwner,
            serviceInstance = base.processOwner.nextServiceInstance(),
            logicalCleanup = thirdCleanup,
            stopForeground = { true },
            terminalObserver = { _, terminal -> base.terminals += terminal },
            policy = POLICY,
        )
        val rejected = third.schedule("capacity-after-migration") as
            AndroidVpnServiceCleanupAdmission.Rejected

        assertEquals(AndroidVpnServiceCleanupTerminalKind.RejectedCapacity, rejected.terminal.kind)
        assertEquals(rejected.terminal, base.terminals.last())
        assertEquals(2, base.execution.queuedCount)
    }

    @Test
    fun `executor and deadline rejection are returned and diagnosed fail closed`() {
        val executorFixture = fixture(
            execution = ManualExecutionPort().apply { rejectExecution = true },
        )
        executorFixture.logicalCleanup.markForegroundStarted()
        val executorRejected = executorFixture.scheduler.schedule("executor") as
            AndroidVpnServiceCleanupAdmission.Rejected
        assertEquals(AndroidVpnServiceCleanupTerminalKind.RejectedExecutor, executorRejected.terminal.kind)
        assertEquals(executorRejected.terminal, executorFixture.terminals.single())
        assertTrue(executorFixture.processOwner.snapshot().tasks.isEmpty())

        listOf(1, 2).forEach { rejectedCall ->
            val deadlineFixture = fixture(
                deadlines = ManualDeadlinePort(rejectScheduleCall = rejectedCall),
            )
            deadlineFixture.logicalCleanup.markForegroundStarted()
            val deadlineRejected = deadlineFixture.scheduler.schedule("deadline") as
                AndroidVpnServiceCleanupAdmission.Rejected
            assertEquals(
                AndroidVpnServiceCleanupTerminalKind.RejectedDeadlineLane,
                deadlineRejected.terminal.kind,
            )
            assertEquals(deadlineRejected.terminal, deadlineFixture.terminals.single())
            assertTrue(deadlineFixture.processOwner.snapshot().tasks.isEmpty())
        }
    }

    private fun fixture(
        execution: ManualExecutionPort = ManualExecutionPort(),
        deadlines: ManualDeadlinePort = ManualDeadlinePort(),
        stopForeground: () -> Boolean = { true },
    ): Fixture {
        val clock = AtomicLong(START_ELAPSED_MS)
        val terminals = CopyOnWriteArrayList<AndroidVpnServiceCleanupTerminal>()
        val asyncOwner = AndroidVpnServiceCleanupAsyncOwner(
            execution = execution,
            deadlines = deadlines,
            elapsedMs = clock::get,
            capacity = 2,
        )
        val processOwner = AndroidVpnServiceCleanupProcessOwner(
            processEpoch = PROCESS_EPOCH,
            asyncOwner = asyncOwner,
        )
        val logicalCleanup = AndroidVpnServiceDurableLogicalCleanupTracker()
        val scheduler = AndroidVpnServiceUnadmittedForegroundCleanupScheduler(
            cleanupOwner = processOwner,
            serviceInstance = processOwner.nextServiceInstance(),
            logicalCleanup = logicalCleanup,
            stopForeground = stopForeground,
            terminalObserver = { _, terminal -> terminals += terminal },
            policy = POLICY,
        )
        return Fixture(
            execution = execution,
            deadlines = deadlines,
            terminals = terminals,
            processOwner = processOwner,
            logicalCleanup = logicalCleanup,
            scheduler = scheduler,
        )
    }

    private data class Fixture(
        val execution: ManualExecutionPort,
        val deadlines: ManualDeadlinePort,
        val terminals: CopyOnWriteArrayList<AndroidVpnServiceCleanupTerminal>,
        val processOwner: AndroidVpnServiceCleanupProcessOwner,
        val logicalCleanup: AndroidVpnServiceDurableLogicalCleanupTracker,
        val scheduler: AndroidVpnServiceUnadmittedForegroundCleanupScheduler,
    )

    private class ManualExecutionPort : AndroidVpnServiceCleanupExecutionPort {
        private val queue = ArrayDeque<AndroidBoundedAsyncTask>()

        @Volatile
        var rejectExecution = false

        val queuedCount: Int
            get() = synchronized(queue) { queue.size }

        override fun execute(task: AndroidBoundedAsyncTask) {
            if (rejectExecution) throw RejectedExecutionException("injected rejection")
            synchronized(queue) { queue.addLast(task) }
        }

        override fun remove(task: AndroidBoundedAsyncTask): Boolean = synchronized(queue) {
            queue.remove(task)
        }

        override fun recoverAfterUnresponsiveTask(
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult = AndroidBoundedAsyncRecoveryResult.NotRunning

        override fun taskFinished(task: AndroidBoundedAsyncTask) = Unit

        override fun shutdownNow(): List<Runnable> = synchronized(queue) {
            buildList {
                while (queue.isNotEmpty()) add(queue.removeFirst())
            }
        }

        override fun awaitTermination(timeoutMs: Long): Boolean = true

        fun runNext() = synchronized(queue) { queue.removeFirst() }.run()
    }

    private class ManualDeadlinePort(
        private val rejectScheduleCall: Int? = null,
    ) : AndroidVpnServiceCleanupDeadlinePort {
        private val scheduleCalls = AtomicInteger()
        private val tasks = CopyOnWriteArrayList<ManualDeadlineTask>()

        override fun schedule(
            delayMs: Long,
            action: () -> Unit,
        ): AndroidBoundedDeadlineHandle? {
            if (scheduleCalls.incrementAndGet() == rejectScheduleCall) return null
            return ManualDeadlineTask(delayMs, action).also(tasks::add)
        }

        override fun shutdownNow() = Unit

        override fun awaitTermination(timeoutMs: Long): Boolean = true

        fun runActiveWithDelay(delayMs: Long) {
            tasks.first { it.delayMs == delayMs && !it.cancelled && !it.ran }.run()
        }
    }

    private class ManualDeadlineTask(
        val delayMs: Long,
        private val action: () -> Unit,
    ) : AndroidBoundedDeadlineHandle {
        var cancelled = false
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
        const val START_ELAPSED_MS = 10_000L
        const val START_TIMEOUT_MS = 100L
        const val TOTAL_TIMEOUT_MS = 1_000L
        const val RETRY_DELAY_MS = 10L
        const val MAX_EXECUTION_ATTEMPTS = 3
        const val TEST_WAIT_SECONDS = 5L

        val PROCESS_EPOCH = AndroidPlatformNativeRuntimeProcessEpoch(
            "pe1:" + "71".repeat(32),
        )
        val POLICY = AndroidVpnServiceUnadmittedForegroundCleanupPolicy(
            startTimeoutMs = START_TIMEOUT_MS,
            totalTimeoutMs = TOTAL_TIMEOUT_MS,
            retryDelayMs = RETRY_DELAY_MS,
            maxExecutionAttempts = MAX_EXECUTION_ATTEMPTS,
        )
    }
}

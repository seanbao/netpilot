package app.netpilot.android

import java.util.ArrayDeque
import java.util.concurrent.CountDownLatch
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformProcessOutboxExecutionOwnerTest {
    @Test
    fun `exact duplicate claim coalesces one physical task and one bounded waiter`() {
        val claims = ManualExecution()
        val reconciliation = ManualExecution()
        val deadlines = ManualDeadlines()
        val owner = owner(claims, reconciliation, deadlines)
        val actionCalls = AtomicInteger()
        val completions = mutableListOf<Result<Unit>>()

        val first = owner.submitClaim(
            durableTicket = TICKET,
            action = { actionCalls.incrementAndGet() },
            completion = completions::add,
        )
        val coalesced = owner.submitClaim(
            durableTicket = TICKET,
            action = { error("coalesced action must not replace exact admitted work") },
            completion = completions::add,
        )

        assertEquals(first, coalesced)
        assertEquals(1, claims.tasks.size)
        assertEquals(1, owner.snapshot().durableClaims.coalescedCount)

        claims.runSingle()

        assertEquals(1, actionCalls.get())
        assertEquals(2, completions.size)
        assertTrue(completions.all { it.isSuccess })
        assertEquals(0, owner.snapshot().durableClaims.activeTaskCount)
        assertTrue(owner.closeForTests())
    }

    @Test
    fun `accepted never-started claim rotates safely and remains retryable under a new generation`() {
        val claims = ManualExecution(
            neverStartedRecoveries = ArrayDeque(
                listOf(AndroidBoundedAsyncRecoveryResult.Rotated),
            ),
        )
        val deadlines = ManualDeadlines()
        val owner = owner(claims, ManualExecution(), deadlines)
        val completions = mutableListOf<Result<Unit>>()

        val first = owner.submitClaim(TICKET, {}, completions::add)
        deadlines.fireNextLive()

        assertEquals(1, completions.size)
        assertTrue(completions.single().isFailure)
        assertEquals(1, owner.snapshot().durableClaims.startTimeoutCount)
        assertEquals(1, owner.snapshot().durableClaims.laneRotationCount)

        val retry = owner.submitClaim(TICKET, {}, completions::add)

        assertNotEquals(first, retry)
        assertTrue(retry.ownerGeneration > first.ownerGeneration)
        assertEquals(1, claims.tasks.size)
        claims.runSingle()
        assertTrue(completions.last().isSuccess)
        assertTrue(owner.closeForTests())
    }

    @Test
    fun `claim failure proved before effect admission remains retryable`() {
        val claims = ManualExecution()
        val deadlines = ManualDeadlines()
        val owner = owner(claims, ManualExecution(), deadlines)
        val firstCompletion = mutableListOf<Result<Unit>>()

        owner.submitClaim(
            TICKET,
            {
                throw AndroidPlatformProcessOutboxBeforeEffectException(
                    IllegalStateException("permission handler is not attached"),
                )
            },
            firstCompletion::add,
        )
        claims.runSingle()

        assertEquals(1, firstCompletion.size)
        assertTrue(firstCompletion.single().isFailure)
        assertEquals(0, owner.snapshot().durableClaims.poisonedExactWorkCount)
        assertEquals(
            AndroidPlatformProcessOutboxExecutionTerminalKind.ActionFailedBeforeEffect,
            owner.snapshot().durableClaims.lastTerminal?.kind,
        )

        val retryCompletion = mutableListOf<Result<Unit>>()
        owner.submitClaim(TICKET, {}, retryCompletion::add)
        claims.runSingle()
        assertTrue(retryCompletion.single().isSuccess)
        assertTrue(owner.closeForTests())
    }

    @Test
    fun `running claim timeout poisons exact replay retires its lane and leaves reconciliation usable`() {
        val claims = ManualExecution(
            runningRecoveries = ArrayDeque(
                listOf(AndroidBoundedAsyncRecoveryResult.Rotated),
            ),
        )
        val reconciliation = ManualExecution()
        val deadlines = ManualDeadlines()
        val owner = owner(claims, reconciliation, deadlines)
        val entered = CountDownLatch(1)
        val release = AtomicBoolean(false)
        val completion = mutableListOf<Result<Unit>>()

        val claim = owner.submitClaim(
            durableTicket = TICKET,
            action = {
                entered.countDown()
                while (!release.get()) {
                    try {
                        Thread.sleep(1)
                    } catch (_: InterruptedException) {
                        // Deliberately model a JNI/Core/handler call that ignores interruption.
                    }
                }
            },
            completion = completion::add,
        )
        val claimThread = claims.runSingleAsync()
        assertTrue(entered.await(1, TimeUnit.SECONDS))

        deadlines.fireNextLive()

        assertEquals(1, completion.size)
        assertTrue(completion.single().isFailure)
        assertEquals(1, owner.snapshot().durableClaims.runningTimeoutCount)
        assertEquals(1, owner.snapshot().durableClaims.laneRotationCount)
        val replayFailure = assertThrows(RejectedExecutionException::class.java) {
            owner.submitClaim(TICKET, {}, {})
        }
        assertTrue(replayFailure.message.orEmpty().contains("must not replay"))

        val reconciliationResults = mutableListOf<Result<AndroidPlatformOutboxReconciliationExecutionResult>>()
        owner.submitReconciliation(
            pass = 1,
            action = { emptyReconciliationResult() },
            completion = reconciliationResults::add,
        )
        assertEquals(1, reconciliation.tasks.size)
        reconciliation.runSingle()
        assertTrue(reconciliationResults.single().isSuccess)

        release.set(true)
        claimThread.join(1_000)
        assertFalse(claimThread.isAlive)
        assertEquals(claim, owner.snapshot().durableClaims.lastLateCompletion?.ticket)
        assertEquals(1, owner.snapshot().durableClaims.lateCompletionCount)
        assertTrue(owner.closeForTests())
    }

    @Test
    fun `running reconciliation timeout fences its late report and never calls completion twice`() {
        val reconciliation = ManualExecution(
            runningRecoveries = ArrayDeque(
                listOf(AndroidBoundedAsyncRecoveryResult.Rotated),
            ),
        )
        val deadlines = ManualDeadlines()
        val owner = owner(ManualExecution(), reconciliation, deadlines)
        val entered = CountDownLatch(1)
        val release = AtomicBoolean(false)
        val completion = mutableListOf<Result<AndroidPlatformOutboxReconciliationExecutionResult>>()

        owner.submitReconciliation(
            pass = 1,
            action = {
                entered.countDown()
                while (!release.get()) {
                    try {
                        Thread.sleep(1)
                    } catch (_: InterruptedException) {
                        // Fault injection: the observation/CAS path ignores interruption.
                    }
                }
                emptyReconciliationResult()
            },
            completion = completion::add,
        )
        val thread = reconciliation.runSingleAsync()
        assertTrue(entered.await(1, TimeUnit.SECONDS))

        deadlines.fireNextLive()

        assertEquals(1, completion.size)
        assertTrue(completion.single().isFailure)
        assertEquals(1, owner.snapshot().reconciliation.runningTimeoutCount)
        release.set(true)
        thread.join(1_000)
        assertFalse(thread.isAlive)
        assertEquals(1, completion.size)
        assertEquals(1, owner.snapshot().reconciliation.lateCompletionCount)
        assertThrows(RejectedExecutionException::class.java) {
            owner.submitReconciliation(1, { emptyReconciliationResult() }, {})
        }
        assertTrue(owner.closeForTests())
    }

    @Test
    fun `second permanent claim stall poisons only the claim lane when retirement budget exhausts`() {
        val claims = ManualExecution(
            runningRecoveries = ArrayDeque(
                listOf(
                    AndroidBoundedAsyncRecoveryResult.Rotated,
                    AndroidBoundedAsyncRecoveryResult.Exhausted,
                ),
            ),
        )
        val reconciliation = ManualExecution()
        val deadlines = ManualDeadlines()
        val owner = owner(claims, reconciliation, deadlines)
        val firstEntered = CountDownLatch(1)
        val secondEntered = CountDownLatch(1)
        val firstRelease = AtomicBoolean(false)
        val secondRelease = AtomicBoolean(false)

        owner.submitClaim(TICKET, {
            firstEntered.countDown()
            while (!firstRelease.get()) {
                try {
                    Thread.sleep(1)
                } catch (_: InterruptedException) {
                    // keep the first retired lane physically alive
                }
            }
        }, {})
        val firstThread = claims.runSingleAsync()
        assertTrue(firstEntered.await(1, TimeUnit.SECONDS))
        deadlines.fireNextLive()

        owner.submitClaim(SECOND_TICKET, {
            secondEntered.countDown()
            while (!secondRelease.get()) {
                try {
                    Thread.sleep(1)
                } catch (_: InterruptedException) {
                    // keep the replacement lane physically alive
                }
            }
        }, {})
        val secondThread = claims.runSingleAsync()
        assertTrue(secondEntered.await(1, TimeUnit.SECONDS))
        deadlines.fireNextLive()

        val snapshot = owner.snapshot()
        assertEquals(
            AndroidPlatformProcessOutboxExecutionLaneState.Poisoned,
            snapshot.durableClaims.state,
        )
        assertEquals(1, snapshot.durableClaims.laneExhaustionCount)
        assertEquals(
            AndroidPlatformProcessOutboxExecutionLaneState.Open,
            snapshot.reconciliation.state,
        )
        owner.submitReconciliation(1, { emptyReconciliationResult() }, {})
        reconciliation.runSingle()
        firstRelease.set(true)
        secondRelease.set(true)
        firstThread.join(1_000)
        secondThread.join(1_000)
        assertFalse(firstThread.isAlive)
        assertFalse(secondThread.isAlive)
        assertTrue(owner.closeForTests())
    }

    private fun owner(
        claims: ManualExecution,
        reconciliation: ManualExecution,
        deadlines: ManualDeadlines,
    ) = AndroidPlatformStateProcessOutboxExecutionOwner(
        claimExecution = claims,
        reconciliationExecution = reconciliation,
        deadlines = deadlines,
        claimStartTimeoutMs = 10,
        claimRunningTimeoutMs = 20,
        reconciliationStartTimeoutMs = 10,
        reconciliationRunningTimeoutMs = 20,
    )

    private fun emptyReconciliationResult() = AndroidPlatformOutboxReconciliationExecutionResult(
        observedUnixMs = 1_000,
        report = AndroidPlatformOutboxReconciliationReport(
            initialHostStateVersion = VERSION,
            finalHostStateVersion = VERSION,
            authoritySnapshotCount = 1,
            eligibleEffectCount = 0,
            truncatedEffectCount = 0,
            activeClaimCount = 0,
            earliestActiveClaimLeaseUntilUnixMs = null,
            events = emptyList(),
            aborted = false,
        ),
    )

    private class ManualExecution(
        private val neverStartedRecoveries: ArrayDeque<AndroidBoundedAsyncRecoveryResult> =
            ArrayDeque(),
        private val runningRecoveries: ArrayDeque<AndroidBoundedAsyncRecoveryResult> =
            ArrayDeque(),
    ) : AndroidPlatformProcessOutboxExecutionLanePort {
        val tasks = mutableListOf<AndroidBoundedAsyncTask>()

        override fun execute(task: AndroidBoundedAsyncTask) {
            tasks += task
        }

        override fun remove(task: AndroidBoundedAsyncTask): Boolean = tasks.remove(task)

        override fun recoverAfterNeverStartedTask(
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult = if (neverStartedRecoveries.isEmpty()) {
            AndroidBoundedAsyncRecoveryResult.NotRunning
        } else {
            neverStartedRecoveries.removeFirst()
        }

        override fun recoverAfterUnresponsiveTask(
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult = if (runningRecoveries.isEmpty()) {
            AndroidBoundedAsyncRecoveryResult.NotRunning
        } else {
            runningRecoveries.removeFirst()
        }

        override fun taskFinished(task: AndroidBoundedAsyncTask) = Unit

        override fun shutdownNow(): List<Runnable> = tasks.toList().also { tasks.clear() }

        override fun awaitTermination(timeoutMs: Long): Boolean = true

        fun runSingle() {
            tasks.removeAt(0).run()
        }

        fun runSingleAsync(): Thread {
            val task = tasks.removeAt(0)
            return Thread(task).apply { start() }
        }

    }

    private class ManualDeadlines : AndroidPlatformProcessOutboxDeadlinePort {
        private val tasks = mutableListOf<Scheduled>()

        override fun schedule(
            delayMs: Long,
            action: () -> Unit,
        ): AndroidBoundedDeadlineHandle = Scheduled(action).also(tasks::add)

        fun fireNextLive() {
            val task = tasks.firstOrNull { !it.cancelled.get() && !it.fired.get() }
                ?: error("no live deadline")
            if (task.fired.compareAndSet(false, true)) task.action()
        }

        override fun shutdownNow() {
            tasks.forEach { it.cancelled.set(true) }
        }

        override fun awaitTermination(timeoutMs: Long): Boolean = true

        private class Scheduled(
            val action: () -> Unit,
            val cancelled: AtomicBoolean = AtomicBoolean(false),
            val fired: AtomicBoolean = AtomicBoolean(false),
        ) : AndroidBoundedDeadlineHandle {
            override fun cancelAndAwait(timeoutMs: Long): Boolean {
                cancelled.set(true)
                return true
            }
        }
    }

    private companion object {
        val VERSION = AndroidHostStateVersion("h1:${"1".repeat(32)}", 1)
        val COMMAND = AndroidHostCommandRef(
            logicalID = "m1:1000:2000:${"2".repeat(32)}",
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            payloadFingerprint = "sha256:${"3".repeat(64)}",
            createdUnixMs = 1_000,
            expiresUnixMs = 2_000,
        )
        val TICKET = AndroidPlatformStatePostCommitWorkTicket(
            committedHostStateVersion = VERSION,
            commandRef = COMMAND,
            effectID = "e1:${"4".repeat(32)}",
            kind = AndroidHostCommandEffectKind.PublishNotification,
        )
        val SECOND_TICKET = TICKET.copy(effectID = "e1:${"5".repeat(32)}")
    }
}

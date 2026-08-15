package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit

internal enum class AndroidPlatformDurableAuthorityRecoveryOwnerState {
    Open,
    Poisoned,
    Closed,
}

internal enum class AndroidPlatformDurableAuthorityRecoveryPhase {
    Pending,
    Running,
}

internal enum class AndroidPlatformDurableAuthorityRecoveryTerminalKind {
    Succeeded,
    ActionFailedOutcomeUnknown,
    StartTimedOutBeforeOperation,
    RunningDeadlineRejectedBeforeOperation,
    RunningTimedOutOutcomeUnknown,
    DroppedBeforeOperation,
    RejectedDeadlineLane,
    RejectedExecutionLane,
    RejectedOwnerPoisoned,
    RejectedOwnerClosed,
    ClosedBeforeOperation,
    ClosedOutcomeUnknown,
}

internal data class AndroidPlatformDurableAuthorityRecoveryTicket(
    val ownerGeneration: Long,
    val requestID: Long,
)

internal data class AndroidPlatformDurableAuthorityRecoveryTerminal(
    val ticket: AndroidPlatformDurableAuthorityRecoveryTicket,
    val kind: AndroidPlatformDurableAuthorityRecoveryTerminalKind,
    val phase: AndroidPlatformDurableAuthorityRecoveryPhase,
    val admittedElapsedMs: Long,
    val terminalElapsedMs: Long,
    val detail: String,
    val cause: Throwable? = null,
)

internal data class AndroidPlatformDurableAuthorityRecoveryTaskSnapshot(
    val ticket: AndroidPlatformDurableAuthorityRecoveryTicket,
    val phase: AndroidPlatformDurableAuthorityRecoveryPhase,
    val admittedElapsedMs: Long,
    val startDeadlineElapsedMs: Long,
    val runningDeadlineElapsedMs: Long?,
)

internal data class AndroidPlatformDurableAuthorityRecoveryOwnerSnapshot(
    val state: AndroidPlatformDurableAuthorityRecoveryOwnerState,
    val ownerGeneration: Long,
    val active: AndroidPlatformDurableAuthorityRecoveryTaskSnapshot?,
    val lastTerminal: AndroidPlatformDurableAuthorityRecoveryTerminal?,
    val poisonTerminal: AndroidPlatformDurableAuthorityRecoveryTerminal?,
    val lastLateCompletion: AndroidPlatformDurableAuthorityRecoveryTerminal?,
    val acceptedCount: Long,
    val joinedCount: Long,
    val rejectedCount: Long,
    val startTimeoutCount: Long,
    val runningTimeoutCount: Long,
    val actionFailureCount: Long,
    val lateCompletionCount: Long,
    val laneRotationCount: Long,
    val laneExhaustionCount: Long,
)

internal class AndroidPlatformDurableAuthorityRecoveryException(
    val terminal: AndroidPlatformDurableAuthorityRecoveryTerminal,
) : IllegalStateException(terminal.detail, terminal.cause)

internal interface AndroidPlatformDurableAuthorityRecoveryExecutionPort {
    fun execute(task: AndroidBoundedAsyncTask)

    fun remove(task: AndroidBoundedAsyncTask): Boolean

    fun recoverAfterNeverStartedTask(
        task: AndroidBoundedAsyncTask,
    ): AndroidBoundedAsyncRecoveryResult

    fun recoverAfterUnresponsiveTask(
        task: AndroidBoundedAsyncTask,
    ): AndroidBoundedAsyncRecoveryResult

    fun taskFinished(task: AndroidBoundedAsyncTask)

    fun shutdownNow(): List<Runnable>

    fun awaitTermination(timeoutMs: Long): Boolean
}

internal class AndroidPlatformDurableAuthorityRecoveryBoundedExecutionPort(
    private val lane: AndroidBoundedReplaceableExecutionLane =
        AndroidBoundedReplaceableExecutionLane(
            threadName = "netpilot-durable-authority-recovery",
            queueCapacity = 1,
            maxLiveRetiredLanes = 1,
        ),
) : AndroidPlatformDurableAuthorityRecoveryExecutionPort {
    override fun execute(task: AndroidBoundedAsyncTask) = lane.execute(task)

    override fun remove(task: AndroidBoundedAsyncTask): Boolean = lane.remove(task)

    override fun recoverAfterNeverStartedTask(
        task: AndroidBoundedAsyncTask,
    ): AndroidBoundedAsyncRecoveryResult = lane.recoverAfterNeverStartedTask(task)

    override fun recoverAfterUnresponsiveTask(
        task: AndroidBoundedAsyncTask,
    ): AndroidBoundedAsyncRecoveryResult = lane.recoverAfterUnresponsiveTask(task)

    override fun taskFinished(task: AndroidBoundedAsyncTask) = lane.taskFinished(task)

    override fun shutdownNow(): List<Runnable> = lane.shutdownNow()

    override fun awaitTermination(timeoutMs: Long): Boolean = lane.awaitTermination(timeoutMs)
}

internal interface AndroidPlatformDurableAuthorityRecoveryDeadlinePort {
    fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle?

    fun shutdownNow()

    fun awaitTermination(timeoutMs: Long): Boolean
}

internal class AndroidPlatformDurableAuthorityRecoveryBoundedDeadlinePort(
    private val lane: AndroidBoundedDeadlineLane = AndroidBoundedDeadlineLane(
        name = "netpilot-durable-authority-recovery-deadline",
        capacity = DEADLINE_CAPACITY,
    ),
) : AndroidPlatformDurableAuthorityRecoveryDeadlinePort {
    override fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle? = lane.schedule(delayMs, action)

    override fun shutdownNow() = lane.shutdownNow()

    override fun awaitTermination(timeoutMs: Long): Boolean = lane.awaitTermination(timeoutMs)

    private companion object {
        const val DEADLINE_CAPACITY = 2
    }
}

/**
 * Exact process-owned single-flight for synchronous durable-Authority recovery.
 *
 * The caller never executes the Store mutation directly. It admits or joins one exact ticket and
 * waits only against that ticket's finite start-plus-running budget. The physical operation runs on
 * one bounded replaceable lane, and both its start deadline and its fresh running deadline are
 * installed before the corresponding phase may proceed.
 *
 * Once an operation may have touched durable state, a timeout or thrown failure is outcome-unknown.
 * The owner permanently poisons its generation, interrupts and retires the exact lane, and rejects
 * every later attempt until process restart. A late old-generation completion is diagnostic-only:
 * it cannot clear the poison, publish a value, or settle a later ticket.
 */
internal class AndroidPlatformDurableAuthorityRecoverySingleFlight(
    private val startTimeoutMs: Long = DEFAULT_START_TIMEOUT_MS,
    private val runningTimeoutMs: Long = DEFAULT_RUNNING_TIMEOUT_MS,
    private val elapsedMs: () -> Long = {
        TimeUnit.NANOSECONDS.toMillis(System.nanoTime())
    },
    private val execution: AndroidPlatformDurableAuthorityRecoveryExecutionPort =
        AndroidPlatformDurableAuthorityRecoveryBoundedExecutionPort(),
    private val deadlines: AndroidPlatformDurableAuthorityRecoveryDeadlinePort =
        AndroidPlatformDurableAuthorityRecoveryBoundedDeadlinePort(),
    private val reportTerminal: (AndroidPlatformDurableAuthorityRecoveryTerminal) -> Unit = {},
) {
    private val admissionLock = Any()
    private val lock = Any()
    private var state = AndroidPlatformDurableAuthorityRecoveryOwnerState.Open
    private var ownerGeneration = 1L
    private var nextRequestID = 0L
    private var active: Task? = null
    private var lastTerminal: AndroidPlatformDurableAuthorityRecoveryTerminal? = null
    private var poisonTerminal: AndroidPlatformDurableAuthorityRecoveryTerminal? = null
    private var lastLateCompletion: AndroidPlatformDurableAuthorityRecoveryTerminal? = null
    private var acceptedCount = 0L
    private var joinedCount = 0L
    private var rejectedCount = 0L
    private var startTimeoutCount = 0L
    private var runningTimeoutCount = 0L
    private var actionFailureCount = 0L
    private var lateCompletionCount = 0L
    private var laneRotationCount = 0L
    private var laneExhaustionCount = 0L

    init {
        require(startTimeoutMs > 0) {
            "durable Authority recovery start timeout must be positive"
        }
        require(runningTimeoutMs > 0) {
            "durable Authority recovery running timeout must be positive"
        }
    }

    fun recover(
        operation: () -> AndroidPlatformOutboxProcessRecoveryNow,
    ): AndroidPlatformOutboxProcessRecoveryNow = awaitOutcome(admit(operation))

    fun snapshot(): AndroidPlatformDurableAuthorityRecoveryOwnerSnapshot = synchronized(lock) {
        AndroidPlatformDurableAuthorityRecoveryOwnerSnapshot(
            state = state,
            ownerGeneration = ownerGeneration,
            active = active?.snapshot(),
            lastTerminal = lastTerminal,
            poisonTerminal = poisonTerminal,
            lastLateCompletion = lastLateCompletion,
            acceptedCount = acceptedCount,
            joinedCount = joinedCount,
            rejectedCount = rejectedCount,
            startTimeoutCount = startTimeoutCount,
            runningTimeoutCount = runningTimeoutCount,
            actionFailureCount = actionFailureCount,
            lateCompletionCount = lateCompletionCount,
            laneRotationCount = laneRotationCount,
            laneExhaustionCount = laneExhaustionCount,
        )
    }

    /** Test-only teardown; production owns this single-flight until process death. */
    fun closeForTests(timeoutMs: Long = DEFAULT_CLOSE_TIMEOUT_MS): Boolean {
        require(timeoutMs >= 0) { "durable Authority recovery close timeout is invalid" }
        val effect = synchronized(lock) {
            if (state == AndroidPlatformDurableAuthorityRecoveryOwnerState.Closed) {
                null
            } else {
                state = AndroidPlatformDurableAuthorityRecoveryOwnerState.Closed
                advanceGenerationLocked()
                active?.let { task ->
                    terminalizeLocked(
                        task,
                        if (task.phase == AndroidPlatformDurableAuthorityRecoveryPhase.Running) {
                            AndroidPlatformDurableAuthorityRecoveryTerminalKind.ClosedOutcomeUnknown
                        } else {
                            AndroidPlatformDurableAuthorityRecoveryTerminalKind.ClosedBeforeOperation
                        },
                        "durable Authority recovery owner closed",
                    )
                }
            }
        }
        effect?.task?.interruptIfRunning()
        execution.shutdownNow().forEach { dropped ->
            runCatching { (dropped as? AndroidBoundedAsyncTask)?.cancelBeforeRun() }
        }
        deadlines.shutdownNow()
        effect?.let(::applyTerminal)
        val started = System.nanoTime()
        val executionDone = runCatching {
            execution.awaitTermination(timeoutMs)
        }.getOrDefault(false)
        val elapsed = TimeUnit.NANOSECONDS.toMillis(
            (System.nanoTime() - started).coerceAtLeast(0),
        )
        val deadlineDone = runCatching {
            deadlines.awaitTermination((timeoutMs - elapsed).coerceAtLeast(0))
        }.getOrDefault(false)
        return executionDone && deadlineDone
    }

    private fun admit(
        operation: () -> AndroidPlatformOutboxProcessRecoveryNow,
    ): Task = synchronized(admissionLock) {
        val admission = synchronized(lock) {
            val current = active
            when {
                current != null -> {
                    joinedCount += 1
                    Admission(current, null, ownsTask = false)
                }
                state == AndroidPlatformDurableAuthorityRecoveryOwnerState.Poisoned -> {
                    rejectedCount += 1
                    Admission(
                        null,
                        rejectedTerminalLocked(
                            AndroidPlatformDurableAuthorityRecoveryTerminalKind
                                .RejectedOwnerPoisoned,
                            "durable Authority recovery owner is poisoned; process restart is required",
                        ),
                        ownsTask = false,
                    )
                }
                state == AndroidPlatformDurableAuthorityRecoveryOwnerState.Closed -> {
                    rejectedCount += 1
                    Admission(
                        null,
                        rejectedTerminalLocked(
                            AndroidPlatformDurableAuthorityRecoveryTerminalKind.RejectedOwnerClosed,
                            "durable Authority recovery owner is closed",
                        ),
                        ownsTask = false,
                    )
                }
                else -> {
                    val task = createTaskLocked(operation)
                    active = task
                    Admission(task, null, ownsTask = true)
                }
            }
        }
        admission.rejection?.let { terminal ->
            reportSafely(terminal)
            throw AndroidPlatformDurableAuthorityRecoveryException(terminal)
        }
        val task = checkNotNull(admission.task)
        if (!admission.ownsTask) return@synchronized task

        val startDeadline = scheduleDeadline(startTimeoutMs) {
            expireBeforeStart(task)
        }
        if (startDeadline == null) {
            rejectDuringAdmission(
                task,
                AndroidPlatformDurableAuthorityRecoveryTerminalKind.RejectedDeadlineLane,
                "durable Authority recovery start deadline lane rejected the task",
            )
            return@synchronized task
        }
        val installed = synchronized(lock) {
            if (task.terminal != null || active !== task) {
                false
            } else {
                task.startDeadline = startDeadline
                true
            }
        }
        if (!installed) {
            safeCancelDeadline(startDeadline)
            return@synchronized task
        }

        val submitted = try {
            execution.execute(task)
            true
        } catch (_: RejectedExecutionException) {
            false
        } catch (_: Throwable) {
            false
        }
        if (!submitted) {
            rejectDuringAdmission(
                task,
                AndroidPlatformDurableAuthorityRecoveryTerminalKind.RejectedExecutionLane,
                "durable Authority recovery execution lane rejected the task",
            )
            return@synchronized task
        }
        synchronized(lock) { acceptedCount += 1 }
        task
    }

    private fun createTaskLocked(
        operation: () -> AndroidPlatformOutboxProcessRecoveryNow,
    ): Task {
        check(nextRequestID < Long.MAX_VALUE) {
            "durable Authority recovery request ID is exhausted"
        }
        val admitted = elapsedMs().coerceAtLeast(0)
        nextRequestID += 1
        return Task(
            owner = this,
            ticket = AndroidPlatformDurableAuthorityRecoveryTicket(
                ownerGeneration,
                nextRequestID,
            ),
            admittedElapsedMs = admitted,
            startDeadlineElapsedMs = saturatedAdd(admitted, startTimeoutMs),
            callerWaitBudgetNanos = TimeUnit.MILLISECONDS.toNanos(
                saturatedAdd(
                    saturatedAdd(startTimeoutMs, runningTimeoutMs),
                    CALLER_SETTLEMENT_GRACE_MS,
                ),
            ),
            operation = operation,
        )
    }

    private fun rejectedTerminalLocked(
        kind: AndroidPlatformDurableAuthorityRecoveryTerminalKind,
        detail: String,
    ): AndroidPlatformDurableAuthorityRecoveryTerminal {
        check(nextRequestID < Long.MAX_VALUE) {
            "durable Authority recovery request ID is exhausted"
        }
        nextRequestID += 1
        val now = elapsedMs().coerceAtLeast(0)
        return AndroidPlatformDurableAuthorityRecoveryTerminal(
            ticket = AndroidPlatformDurableAuthorityRecoveryTicket(
                ownerGeneration,
                nextRequestID,
            ),
            kind = kind,
            phase = AndroidPlatformDurableAuthorityRecoveryPhase.Pending,
            admittedElapsedMs = now,
            terminalElapsedMs = now,
            detail = detail,
        ).also { lastTerminal = it }
    }

    private fun rejectDuringAdmission(
        task: Task,
        kind: AndroidPlatformDurableAuthorityRecoveryTerminalKind,
        detail: String,
    ) {
        val effect = synchronized(lock) {
            rejectedCount += 1
            terminalizeLocked(task, kind, detail)
        }
        effect?.let(::applyTerminal)
    }

    private fun taskRun(task: Task) {
        val startDeadline = synchronized(lock) {
            if (
                task.terminal != null ||
                active !== task ||
                task.phase != AndroidPlatformDurableAuthorityRecoveryPhase.Pending
            ) {
                null
            } else {
                task.phase = AndroidPlatformDurableAuthorityRecoveryPhase.Running
                task.runActive = true
                task.runThread = Thread.currentThread()
                task.runningDeadlineElapsedMs = saturatedAdd(
                    elapsedMs().coerceAtLeast(0),
                    runningTimeoutMs,
                )
                task.startDeadline.also { task.startDeadline = null }
            }
        }
        if (!task.runActive) {
            startDeadline?.let(::safeCancelDeadline)
            execution.taskFinished(task)
            return
        }
        startDeadline?.let(::safeCancelDeadline)

        val runningDeadline = scheduleDeadline(runningTimeoutMs) {
            expireRunning(task)
        }
        if (runningDeadline == null) {
            poisonBeforeOperation(
                task,
                AndroidPlatformDurableAuthorityRecoveryTerminalKind
                    .RunningDeadlineRejectedBeforeOperation,
                "durable Authority recovery running deadline lane rejected the task",
            )
            finishPhysicalRun(task)
            return
        }
        val mayExecute = synchronized(lock) {
            if (task.terminal != null || active !== task) {
                false
            } else {
                task.runningDeadline = runningDeadline
                true
            }
        }
        if (!mayExecute) {
            safeCancelDeadline(runningDeadline)
            finishPhysicalRun(task)
            return
        }

        try {
            completeSuccess(task, task.operation())
        } catch (failure: Throwable) {
            completeFailure(task, failure)
        } finally {
            finishPhysicalRun(task)
        }
    }

    private fun finishPhysicalRun(task: Task) {
        synchronized(lock) {
            task.runActive = false
            task.runThread = null
        }
        execution.taskFinished(task)
    }

    private fun completeSuccess(
        task: Task,
        recovered: AndroidPlatformOutboxProcessRecoveryNow,
    ) {
        val effect = synchronized(lock) {
            if (task.terminal != null || active !== task) {
                recordLateCompletionLocked(
                    task,
                    AndroidPlatformDurableAuthorityRecoveryTerminalKind.Succeeded,
                    null,
                )
                null
            } else {
                task.recovered = recovered
                terminalizeLocked(
                    task,
                    AndroidPlatformDurableAuthorityRecoveryTerminalKind.Succeeded,
                    "durable Authority recovery completed",
                )
            }
        }
        effect?.let(::applyTerminal)
    }

    private fun completeFailure(task: Task, failure: Throwable) {
        val effect = synchronized(lock) {
            if (task.terminal != null || active !== task) {
                recordLateCompletionLocked(
                    task,
                    AndroidPlatformDurableAuthorityRecoveryTerminalKind
                        .ActionFailedOutcomeUnknown,
                    failure,
                )
                null
            } else {
                actionFailureCount += 1
                poisonOwnerLocked()
                terminalizeLocked(
                    task,
                    AndroidPlatformDurableAuthorityRecoveryTerminalKind
                        .ActionFailedOutcomeUnknown,
                    "durable Authority recovery failed after possible persistent mutation; " +
                        "outcome is unknown and process restart is required",
                    failure,
                ).also { poisonTerminal = it?.terminal }
            }
        }
        if (effect != null) retireRunningTask(task, interrupt = false)
        effect?.let(::applyTerminal)
    }

    private fun expireBeforeStart(task: Task) {
        val effect = synchronized(lock) {
            if (
                task.terminal != null ||
                active !== task ||
                task.phase != AndroidPlatformDurableAuthorityRecoveryPhase.Pending
            ) {
                null
            } else {
                startTimeoutCount += 1
                poisonOwnerLocked()
                terminalizeLocked(
                    task,
                    AndroidPlatformDurableAuthorityRecoveryTerminalKind
                        .StartTimedOutBeforeOperation,
                    "durable Authority recovery did not start before its exact deadline; " +
                        "the owner is poisoned until process restart",
                ).also { poisonTerminal = it?.terminal }
            }
        }
        if (effect != null) {
            execution.remove(task)
            recordLaneRecovery(
                runCatching { execution.recoverAfterNeverStartedTask(task) }.getOrNull(),
            )
            applyTerminal(effect)
        }
    }

    private fun poisonBeforeOperation(
        task: Task,
        kind: AndroidPlatformDurableAuthorityRecoveryTerminalKind,
        detail: String,
    ) {
        val effect = synchronized(lock) {
            if (task.terminal != null || active !== task) {
                null
            } else {
                poisonOwnerLocked()
                terminalizeLocked(task, kind, detail).also {
                    poisonTerminal = it?.terminal
                }
            }
        }
        // The operation has not started, so interrupting the current execution thread would leak
        // an interrupt into unrelated successor work (or into a direct test executor). Retire the
        // unsupervised lane without signalling its thread.
        if (effect != null) retireRunningTask(task, interrupt = false)
        effect?.let(::applyTerminal)
    }

    private fun expireRunning(task: Task) {
        val effect = synchronized(lock) {
            if (
                task.terminal != null ||
                active !== task ||
                task.phase != AndroidPlatformDurableAuthorityRecoveryPhase.Running
            ) {
                null
            } else {
                runningTimeoutCount += 1
                poisonOwnerLocked()
                terminalizeLocked(
                    task,
                    AndroidPlatformDurableAuthorityRecoveryTerminalKind
                        .RunningTimedOutOutcomeUnknown,
                    "running durable Authority recovery timed out; outcome is unknown and " +
                        "process restart is required",
                ).also { poisonTerminal = it?.terminal }
            }
        }
        if (effect != null) retireRunningTask(task)
        effect?.let(::applyTerminal)
    }

    private fun retireRunningTask(task: Task, interrupt: Boolean = true) {
        if (interrupt) task.interruptIfRunning()
        recordLaneRecovery(
            runCatching { execution.recoverAfterUnresponsiveTask(task) }.getOrNull(),
        )
    }

    private fun recordLaneRecovery(result: AndroidBoundedAsyncRecoveryResult?) {
        synchronized(lock) {
            when (result) {
                AndroidBoundedAsyncRecoveryResult.Rotated -> laneRotationCount += 1
                AndroidBoundedAsyncRecoveryResult.Exhausted, null -> laneExhaustionCount += 1
                AndroidBoundedAsyncRecoveryResult.NotRunning -> Unit
            }
        }
    }

    private fun cancelBeforeRun(task: Task) {
        val effect = synchronized(lock) {
            if (task.terminal != null || active !== task) {
                null
            } else {
                poisonOwnerLocked()
                terminalizeLocked(
                    task,
                    AndroidPlatformDurableAuthorityRecoveryTerminalKind.DroppedBeforeOperation,
                    "accepted durable Authority recovery was dropped before execution; " +
                        "process restart is required",
                ).also { poisonTerminal = it?.terminal }
            }
        }
        effect?.let(::applyTerminal)
    }

    private fun poisonOwnerLocked() {
        if (state == AndroidPlatformDurableAuthorityRecoveryOwnerState.Open) {
            state = AndroidPlatformDurableAuthorityRecoveryOwnerState.Poisoned
            advanceGenerationLocked()
        }
    }

    private fun advanceGenerationLocked() {
        check(ownerGeneration < Long.MAX_VALUE) {
            "durable Authority recovery owner generation is exhausted"
        }
        ownerGeneration += 1
    }

    private fun terminalizeLocked(
        task: Task,
        kind: AndroidPlatformDurableAuthorityRecoveryTerminalKind,
        detail: String,
        cause: Throwable? = null,
    ): TerminalEffect? {
        if (task.terminal != null || active !== task) return null
        active = null
        val terminal = AndroidPlatformDurableAuthorityRecoveryTerminal(
            ticket = task.ticket,
            kind = kind,
            phase = task.phase,
            admittedElapsedMs = task.admittedElapsedMs,
            terminalElapsedMs = elapsedMs().coerceAtLeast(0),
            detail = detail,
            cause = cause,
        )
        task.terminal = terminal
        lastTerminal = terminal
        return TerminalEffect(
            task = task,
            terminal = terminal,
            deadlines = listOfNotNull(task.startDeadline, task.runningDeadline),
        ).also {
            task.startDeadline = null
            task.runningDeadline = null
        }
    }

    private fun recordLateCompletionLocked(
        task: Task,
        kind: AndroidPlatformDurableAuthorityRecoveryTerminalKind,
        cause: Throwable?,
    ) {
        lateCompletionCount += 1
        lastLateCompletion = AndroidPlatformDurableAuthorityRecoveryTerminal(
            ticket = task.ticket,
            kind = kind,
            phase = task.phase,
            admittedElapsedMs = task.admittedElapsedMs,
            terminalElapsedMs = elapsedMs().coerceAtLeast(0),
            detail = "late durable Authority recovery completion was fenced",
            cause = cause,
        )
    }

    private fun applyTerminal(effect: TerminalEffect) {
        effect.deadlines.forEach(::safeCancelDeadline)
        effect.task.finished.countDown()
        reportSafely(effect.terminal)
    }

    private fun awaitOutcome(task: Task): AndroidPlatformOutboxProcessRecoveryNow {
        var interrupted = false
        try {
            while (task.finished.count > 0) {
                val elapsedNanos = (System.nanoTime() - task.admittedNanos).coerceAtLeast(0)
                val remainingNanos = (task.callerWaitBudgetNanos - elapsedNanos).coerceAtLeast(0)
                if (remainingNanos == 0L) {
                    expireFromCaller(task)
                    val settled = try {
                        task.finished.await(FINAL_SETTLEMENT_TIMEOUT_MS, TimeUnit.MILLISECONDS)
                    } catch (_: InterruptedException) {
                        interrupted = true
                        false
                    }
                    check(settled || task.finished.count == 0L) {
                        "durable Authority recovery exact ticket failed to settle within its bound"
                    }
                    break
                }
                try {
                    task.finished.await(remainingNanos, TimeUnit.NANOSECONDS)
                } catch (_: InterruptedException) {
                    interrupted = true
                }
            }
        } finally {
            if (interrupted) Thread.currentThread().interrupt()
        }
        val terminal = synchronized(lock) {
            checkNotNull(task.terminal) {
                "durable Authority recovery settled without an exact terminal"
            }
        }
        if (terminal.kind == AndroidPlatformDurableAuthorityRecoveryTerminalKind.Succeeded) {
            return synchronized(lock) {
                checkNotNull(task.recovered) {
                    "successful durable Authority recovery omitted its result"
                }
            }
        }
        terminal.cause?.let { throw it }
        throw AndroidPlatformDurableAuthorityRecoveryException(terminal)
    }

    private fun expireFromCaller(task: Task) {
        when (synchronized(lock) { task.phase }) {
            AndroidPlatformDurableAuthorityRecoveryPhase.Pending -> expireBeforeStart(task)
            AndroidPlatformDurableAuthorityRecoveryPhase.Running -> expireRunning(task)
        }
    }

    private fun scheduleDeadline(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle? = try {
        deadlines.schedule(delayMs, action)
    } catch (_: Throwable) {
        null
    }

    private fun safeCancelDeadline(handle: AndroidBoundedDeadlineHandle) {
        runCatching { handle.cancelAndAwait(DEADLINE_CANCELLATION_TIMEOUT_MS) }
    }

    private fun reportSafely(terminal: AndroidPlatformDurableAuthorityRecoveryTerminal) {
        runCatching { reportTerminal(terminal) }
    }

    private class Task(
        private val owner: AndroidPlatformDurableAuthorityRecoverySingleFlight,
        val ticket: AndroidPlatformDurableAuthorityRecoveryTicket,
        val admittedElapsedMs: Long,
        val startDeadlineElapsedMs: Long,
        val callerWaitBudgetNanos: Long,
        val operation: () -> AndroidPlatformOutboxProcessRecoveryNow,
    ) : AndroidBoundedAsyncTask {
        val admittedNanos = System.nanoTime()
        val finished = CountDownLatch(1)
        var phase = AndroidPlatformDurableAuthorityRecoveryPhase.Pending
        var runningDeadlineElapsedMs: Long? = null
        var startDeadline: AndroidBoundedDeadlineHandle? = null
        var runningDeadline: AndroidBoundedDeadlineHandle? = null
        var terminal: AndroidPlatformDurableAuthorityRecoveryTerminal? = null
        var recovered: AndroidPlatformOutboxProcessRecoveryNow? = null
        var runActive = false
        var runThread: Thread? = null
        private var lane: ThreadPoolExecutor? = null

        override fun bindExecutionLane(lane: ThreadPoolExecutor) {
            synchronized(owner.lock) { this.lane = lane }
        }

        override fun executionLane(): ThreadPoolExecutor? = synchronized(owner.lock) { lane }

        override fun isPendingBeforeRun(): Boolean = synchronized(owner.lock) {
            phase == AndroidPlatformDurableAuthorityRecoveryPhase.Pending && terminal == null
        }

        override fun isRunning(): Boolean = synchronized(owner.lock) { runActive }

        override fun cancelBeforeRun() = owner.cancelBeforeRun(this)

        override fun interruptIfRunning() {
            synchronized(owner.lock) { runThread }?.interrupt()
        }

        override fun run() = owner.taskRun(this)

        fun snapshot() = AndroidPlatformDurableAuthorityRecoveryTaskSnapshot(
            ticket = ticket,
            phase = phase,
            admittedElapsedMs = admittedElapsedMs,
            startDeadlineElapsedMs = startDeadlineElapsedMs,
            runningDeadlineElapsedMs = runningDeadlineElapsedMs,
        )
    }

    private data class Admission(
        val task: Task?,
        val rejection: AndroidPlatformDurableAuthorityRecoveryTerminal?,
        val ownsTask: Boolean,
    )

    private data class TerminalEffect(
        val task: Task,
        val terminal: AndroidPlatformDurableAuthorityRecoveryTerminal,
        val deadlines: List<AndroidBoundedDeadlineHandle>,
    )

    companion object {
        const val DEFAULT_START_TIMEOUT_MS = 2_000L
        const val DEFAULT_RUNNING_TIMEOUT_MS = 45_000L
        const val DEFAULT_CLOSE_TIMEOUT_MS = 2_000L
        private const val CALLER_SETTLEMENT_GRACE_MS = 500L
        private const val FINAL_SETTLEMENT_TIMEOUT_MS = 250L
        private const val DEADLINE_CANCELLATION_TIMEOUT_MS = 100L
    }
}

private fun saturatedAdd(left: Long, right: Long): Long =
    if (left >= Long.MAX_VALUE - right) Long.MAX_VALUE else left + right

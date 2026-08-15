package app.netpilot.android

import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit

/** The two independent physical lanes owned by the process outbox supervisor. */
internal enum class AndroidPlatformProcessOutboxExecutionLaneKind {
    DurableClaim,
    Reconciliation,
}

internal enum class AndroidPlatformProcessOutboxExecutionLaneState {
    Open,
    Poisoned,
    Closed,
}

internal enum class AndroidPlatformProcessOutboxExecutionPhase {
    Pending,
    Running,
}

internal enum class AndroidPlatformProcessOutboxExecutionTerminalKind {
    Succeeded,
    ActionFailedBeforeEffect,
    ActionFailedOutcomeUnknown,
    StartTimedOutBeforeAction,
    RunningDeadlineRejectedBeforeAction,
    RunningTimedOutOutcomeUnknown,
    SynchronousExecutionRejected,
    ExecutionRejectedBeforeAction,
    DeadlineRejectedBeforeAction,
    DroppedBeforeAction,
    LanePoisonedBeforeAction,
    RejectedExactOutcomeUnknown,
    RejectedCapacity,
    RejectedLanePoisoned,
    RejectedOwnerClosed,
    ClosedBeforeAction,
    ClosedOutcomeUnknown,
}

/** Stable work identity; only one of [durableClaim] and [reconciliationPass] may be present. */
internal data class AndroidPlatformProcessOutboxWorkIdentity(
    val lane: AndroidPlatformProcessOutboxExecutionLaneKind,
    val durableClaim: AndroidPlatformStatePostCommitWorkTicket? = null,
    val reconciliationPass: Int? = null,
) {
    init {
        when (lane) {
            AndroidPlatformProcessOutboxExecutionLaneKind.DurableClaim -> {
                require(durableClaim != null && reconciliationPass == null) {
                    "durable-claim execution identity is incomplete"
                }
            }
            AndroidPlatformProcessOutboxExecutionLaneKind.Reconciliation -> {
                require(durableClaim == null && reconciliationPass != null && reconciliationPass > 0) {
                    "reconciliation execution identity is incomplete"
                }
            }
        }
    }
}

/** Exact process-generation admission ticket for one physical execution attempt. */
internal data class AndroidPlatformProcessOutboxExecutionTicket(
    val ownerGeneration: Long,
    val requestID: Long,
    val work: AndroidPlatformProcessOutboxWorkIdentity,
)

internal data class AndroidPlatformProcessOutboxExecutionTerminal(
    val ticket: AndroidPlatformProcessOutboxExecutionTicket,
    val kind: AndroidPlatformProcessOutboxExecutionTerminalKind,
    val phase: AndroidPlatformProcessOutboxExecutionPhase,
    val admittedElapsedMs: Long,
    val terminalElapsedMs: Long,
    val detail: String,
    val cause: Throwable? = null,
)

internal data class AndroidPlatformProcessOutboxExecutionLaneSnapshot(
    val state: AndroidPlatformProcessOutboxExecutionLaneState,
    val capacity: Int,
    val activeTaskCount: Int,
    val poisonedExactWorkCount: Int,
    val acceptedCount: Long,
    val coalescedCount: Long,
    val rejectedCount: Long,
    val startTimeoutCount: Long,
    val runningTimeoutCount: Long,
    val actionFailureCount: Long,
    val lateCompletionCount: Long,
    val laneRotationCount: Long,
    val laneExhaustionCount: Long,
    val lastTerminal: AndroidPlatformProcessOutboxExecutionTerminal?,
    val lastLateCompletion: AndroidPlatformProcessOutboxExecutionTerminal?,
)

internal data class AndroidPlatformProcessOutboxExecutionOwnerSnapshot(
    val ownerGeneration: Long,
    val closed: Boolean,
    val durableClaims: AndroidPlatformProcessOutboxExecutionLaneSnapshot,
    val reconciliation: AndroidPlatformProcessOutboxExecutionLaneSnapshot,
)

internal class AndroidPlatformProcessOutboxExecutionException(
    val terminal: AndroidPlatformProcessOutboxExecutionTerminal,
) : IllegalStateException(terminal.detail, terminal.cause)

internal class AndroidPlatformProcessOutboxExecutionRejectedException(
    val terminal: AndroidPlatformProcessOutboxExecutionTerminal,
) : RejectedExecutionException(terminal.detail) {
    init {
        terminal.cause?.let(::initCause)
    }
}

/** A durable-claim action proved that it failed before any claim or external effect was admitted. */
internal class AndroidPlatformProcessOutboxBeforeEffectException(
    cause: Throwable,
) : IllegalStateException("process outbox claim failed before durable effect admission", cause)

/** Claim execution seam used by the async wake worker. */
internal interface AndroidPlatformOutboxClaimExecutionPort {
    fun submitClaim(
        durableTicket: AndroidPlatformStatePostCommitWorkTicket,
        action: () -> Unit,
        completion: (Result<Unit>) -> Unit,
    ): AndroidPlatformProcessOutboxExecutionTicket
}

internal data class AndroidPlatformOutboxReconciliationExecutionResult(
    val observedUnixMs: Long,
    val report: AndroidPlatformOutboxReconciliationReport,
)

/** Reconciliation execution seam; completion is delivered only for the still-current exact task. */
internal interface AndroidPlatformOutboxReconciliationExecutionPort {
    fun submitReconciliation(
        pass: Int,
        action: () -> AndroidPlatformOutboxReconciliationExecutionResult,
        completion: (Result<AndroidPlatformOutboxReconciliationExecutionResult>) -> Unit,
    ): AndroidPlatformProcessOutboxExecutionTicket
}

internal interface AndroidPlatformProcessOutboxExecutionLanePort {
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

internal class AndroidPlatformProcessOutboxBoundedExecutionLanePort(
    name: String,
    queueCapacity: Int,
    private val lane: AndroidBoundedReplaceableExecutionLane =
        AndroidBoundedReplaceableExecutionLane(
            threadName = name,
            queueCapacity = queueCapacity,
            maxLiveRetiredLanes = MAX_LIVE_RETIRED_LANES,
        ),
) : AndroidPlatformProcessOutboxExecutionLanePort {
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

    private companion object {
        const val MAX_LIVE_RETIRED_LANES = 1
    }
}

internal interface AndroidPlatformProcessOutboxDeadlinePort {
    fun schedule(delayMs: Long, action: () -> Unit): AndroidBoundedDeadlineHandle?

    fun shutdownNow()

    fun awaitTermination(timeoutMs: Long): Boolean
}

internal class AndroidPlatformProcessOutboxBoundedDeadlinePort(
    private val lane: AndroidBoundedDeadlineLane = AndroidBoundedDeadlineLane(
        name = "netpilot-process-outbox-deadline",
        capacity = AndroidPlatformStateProcessOutboxExecutionOwner.DEADLINE_CAPACITY,
    ),
) : AndroidPlatformProcessOutboxDeadlinePort {
    override fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle? = lane.schedule(delayMs, action)

    override fun shutdownNow() = lane.shutdownNow()

    override fun awaitTermination(timeoutMs: Long): Boolean = lane.awaitTermination(timeoutMs)
}

/**
 * Process-scoped bounded owner for durable claim and uncertain-effect reconciliation work.
 *
 * Durable claims and reconciliation use different replaceable physical lanes: a JNI/Core/handler
 * stall can therefore never pin reconciliation. Each lane admits one running task plus a fixed
 * queue. Exact duplicate work coalesces onto the admitted task (at most one extra waiter, matching
 * [AndroidPlatformOutboxScheduler]'s exact pending token). A running timeout poisons that exact
 * work identity for this process, retires the occupied lane, and fences all late completion. If a
 * second permanently stalled lane exhausts the single retired-lane budget, that logical lane is
 * poisoned while the other logical lane remains usable.
 */
internal class AndroidPlatformStateProcessOutboxExecutionOwner(
    claimExecution: AndroidPlatformProcessOutboxExecutionLanePort =
        AndroidPlatformProcessOutboxBoundedExecutionLanePort(
            name = "netpilot-durable-outbox-claim",
            queueCapacity = CLAIM_QUEUE_CAPACITY,
        ),
    reconciliationExecution: AndroidPlatformProcessOutboxExecutionLanePort =
        AndroidPlatformProcessOutboxBoundedExecutionLanePort(
            name = "netpilot-durable-outbox-reconciliation",
            queueCapacity = RECONCILIATION_QUEUE_CAPACITY,
        ),
    private val deadlines: AndroidPlatformProcessOutboxDeadlinePort =
        AndroidPlatformProcessOutboxBoundedDeadlinePort(),
    private val elapsedMs: () -> Long = { TimeUnit.NANOSECONDS.toMillis(System.nanoTime()) },
    private val claimStartTimeoutMs: Long = DEFAULT_START_TIMEOUT_MS,
    private val claimRunningTimeoutMs: Long = DEFAULT_CLAIM_RUNNING_TIMEOUT_MS,
    private val reconciliationStartTimeoutMs: Long = DEFAULT_START_TIMEOUT_MS,
    private val reconciliationRunningTimeoutMs: Long =
        DEFAULT_RECONCILIATION_RUNNING_TIMEOUT_MS,
) : AndroidPlatformOutboxClaimExecutionPort, AndroidPlatformOutboxReconciliationExecutionPort {
    private val lock = Any()
    private val admissionLock = Any()
    private var ownerGeneration = 1L
    private var nextRequestID = 0L
    private var closed = false
    private val claims = LaneRuntime(
        kind = AndroidPlatformProcessOutboxExecutionLaneKind.DurableClaim,
        execution = claimExecution,
        capacity = CLAIM_CAPACITY,
        startTimeoutMs = claimStartTimeoutMs,
        runningTimeoutMs = claimRunningTimeoutMs,
    )
    private val reconciliation = LaneRuntime(
        kind = AndroidPlatformProcessOutboxExecutionLaneKind.Reconciliation,
        execution = reconciliationExecution,
        capacity = RECONCILIATION_CAPACITY,
        startTimeoutMs = reconciliationStartTimeoutMs,
        runningTimeoutMs = reconciliationRunningTimeoutMs,
    )

    init {
        require(claimStartTimeoutMs > 0) { "outbox claim start timeout must be positive" }
        require(claimRunningTimeoutMs > 0) { "outbox claim running timeout must be positive" }
        require(reconciliationStartTimeoutMs > 0) {
            "outbox reconciliation start timeout must be positive"
        }
        require(reconciliationRunningTimeoutMs > 0) {
            "outbox reconciliation running timeout must be positive"
        }
    }

    override fun submitClaim(
        durableTicket: AndroidPlatformStatePostCommitWorkTicket,
        action: () -> Unit,
        completion: (Result<Unit>) -> Unit,
    ): AndroidPlatformProcessOutboxExecutionTicket = submit(
        lane = claims,
        work = AndroidPlatformProcessOutboxWorkIdentity(
            lane = AndroidPlatformProcessOutboxExecutionLaneKind.DurableClaim,
            durableClaim = durableTicket,
        ),
        action = action,
        completion = { value, failure ->
            completion(if (failure == null) Result.success(Unit) else Result.failure(failure))
        },
    )

    override fun submitReconciliation(
        pass: Int,
        action: () -> AndroidPlatformOutboxReconciliationExecutionResult,
        completion: (Result<AndroidPlatformOutboxReconciliationExecutionResult>) -> Unit,
    ): AndroidPlatformProcessOutboxExecutionTicket = submit(
        lane = reconciliation,
        work = AndroidPlatformProcessOutboxWorkIdentity(
            lane = AndroidPlatformProcessOutboxExecutionLaneKind.Reconciliation,
            reconciliationPass = pass,
        ),
        action = action,
        completion = { value, failure ->
            @Suppress("UNCHECKED_CAST")
            completion(
                if (failure == null) {
                    Result.success(value as AndroidPlatformOutboxReconciliationExecutionResult)
                } else {
                    Result.failure(failure)
                },
            )
        },
    )

    fun snapshot(): AndroidPlatformProcessOutboxExecutionOwnerSnapshot = synchronized(lock) {
        AndroidPlatformProcessOutboxExecutionOwnerSnapshot(
            ownerGeneration = ownerGeneration,
            closed = closed,
            durableClaims = claims.snapshot(),
            reconciliation = reconciliation.snapshot(),
        )
    }

    /** Test/process-reset close. Production owns this object until process death. */
    fun closeForTests(timeoutMs: Long = DEFAULT_CLOSE_TIMEOUT_MS): Boolean {
        require(timeoutMs >= 0) { "process outbox execution close timeout is invalid" }
        val effects = synchronized(lock) {
            if (closed) {
                emptyList()
            } else {
                closed = true
                advanceGenerationLocked()
                listOf(claims, reconciliation).flatMap { lane ->
                    lane.state = AndroidPlatformProcessOutboxExecutionLaneState.Closed
                    lane.tasks.values.toList().mapNotNull { task ->
                        if (task.phase == AndroidPlatformProcessOutboxExecutionPhase.Running) {
                            poisonExactLocked(lane, task.work)
                        }
                        terminalizeLocked(
                            lane,
                            task,
                            if (task.phase == AndroidPlatformProcessOutboxExecutionPhase.Running) {
                                AndroidPlatformProcessOutboxExecutionTerminalKind.ClosedOutcomeUnknown
                            } else {
                                AndroidPlatformProcessOutboxExecutionTerminalKind.ClosedBeforeAction
                            },
                            "process outbox execution owner closed",
                        )
                    }
                }
            }
        }
        effects.forEach { effect ->
            effect.task.interruptIfRunning()
            effect.lane.execution.remove(effect.task)
        }
        listOf(claims, reconciliation).forEach { lane ->
            lane.execution.shutdownNow().forEach { dropped ->
                runCatching { (dropped as? AndroidBoundedAsyncTask)?.cancelBeforeRun() }
            }
        }
        deadlines.shutdownNow()
        effects.forEach(::applyTerminal)

        val started = System.nanoTime()
        val executionDone = listOf(claims, reconciliation).all { lane ->
            val elapsed = TimeUnit.NANOSECONDS.toMillis(
                (System.nanoTime() - started).coerceAtLeast(0),
            )
            runCatching {
                lane.execution.awaitTermination((timeoutMs - elapsed).coerceAtLeast(0))
            }.getOrDefault(false)
        }
        val elapsed = TimeUnit.NANOSECONDS.toMillis(
            (System.nanoTime() - started).coerceAtLeast(0),
        )
        val deadlinesDone = runCatching {
            deadlines.awaitTermination((timeoutMs - elapsed).coerceAtLeast(0))
        }.getOrDefault(false)
        return executionDone && deadlinesDone
    }

    private fun submit(
        lane: LaneRuntime,
        work: AndroidPlatformProcessOutboxWorkIdentity,
        action: () -> Any?,
        completion: TerminalCallback,
    ): AndroidPlatformProcessOutboxExecutionTicket = synchronized(admissionLock) {
        val admission = synchronized(lock) {
            rejectIfUnavailableLocked(lane, work)?.let { throw it }
            lane.tasks[work]?.let { active ->
                if (active.callbacks.size >= MAX_CALLBACKS_PER_EXACT_TASK) {
                    lane.rejectedCount += 1
                    throw rejectedLocked(
                        lane,
                        work,
                        AndroidPlatformProcessOutboxExecutionTerminalKind.RejectedCapacity,
                        "exact outbox execution waiter capacity is exhausted",
                    )
                }
                active.callbacks += completion
                lane.coalescedCount += 1
                return@synchronized active
            }
            if (lane.tasks.size >= lane.capacity) {
                lane.rejectedCount += 1
                throw rejectedLocked(
                    lane,
                    work,
                    AndroidPlatformProcessOutboxExecutionTerminalKind.RejectedCapacity,
                    "${lane.kind} execution capacity ${lane.capacity} is exhausted",
                )
            }
            createTaskLocked(lane, work, action, completion).also { task ->
                lane.tasks[work] = task
            }
        }
        if (admission.submitted) return@synchronized admission.ticket

        val startDeadline = scheduleDeadline(admission.startDelayMs) {
            expireBeforeStart(admission)
        }
        if (startDeadline == null) {
            failAdmission(
                admission,
                AndroidPlatformProcessOutboxExecutionTerminalKind.DeadlineRejectedBeforeAction,
                "process outbox start deadline lane rejected ${lane.kind} work",
            )
            throw AndroidPlatformProcessOutboxExecutionRejectedException(
                checkNotNull(admission.terminal),
            )
        }
        val installed = synchronized(lock) {
            if (admission.terminal != null || lane.tasks[work] !== admission) {
                false
            } else {
                admission.startDeadline = startDeadline
                true
            }
        }
        if (!installed) {
            safeCancelDeadline(startDeadline)
            admission.synchronousFailure?.let { throw it }
            return@synchronized admission.ticket
        }

        try {
            lane.execution.execute(admission)
        } catch (failure: Throwable) {
            failAdmission(
                admission,
                AndroidPlatformProcessOutboxExecutionTerminalKind.ExecutionRejectedBeforeAction,
                "process outbox execution lane rejected ${lane.kind} work",
                failure,
            )
            throw AndroidPlatformProcessOutboxExecutionRejectedException(
                checkNotNull(admission.terminal),
            )
        } finally {
            admission.submissionReturned = true
        }
        admission.synchronousFailure?.let { throw it }
        synchronized(lock) {
            admission.submitted = true
            lane.acceptedCount += 1
        }
        admission.ticket
    }

    private fun rejectIfUnavailableLocked(
        lane: LaneRuntime,
        work: AndroidPlatformProcessOutboxWorkIdentity,
    ): AndroidPlatformProcessOutboxExecutionRejectedException? {
        val kind: AndroidPlatformProcessOutboxExecutionTerminalKind
        val detail: String
        when {
            closed -> {
                kind = AndroidPlatformProcessOutboxExecutionTerminalKind.RejectedOwnerClosed
                detail = "process outbox execution owner is closed"
            }
            lane.state != AndroidPlatformProcessOutboxExecutionLaneState.Open -> {
                kind = AndroidPlatformProcessOutboxExecutionTerminalKind.RejectedLanePoisoned
                detail = "${lane.kind} execution lane is poisoned; process restart is required"
            }
            work in lane.poisonedExactWork -> {
                kind = AndroidPlatformProcessOutboxExecutionTerminalKind.RejectedExactOutcomeUnknown
                detail = "exact ${lane.kind} outcome is unknown; current process must not replay it"
            }
            else -> return null
        }
        lane.rejectedCount += 1
        return rejectedLocked(lane, work, kind, detail)
    }

    private fun createTaskLocked(
        lane: LaneRuntime,
        work: AndroidPlatformProcessOutboxWorkIdentity,
        action: () -> Any?,
        completion: TerminalCallback,
    ): Task {
        check(nextRequestID < Long.MAX_VALUE) { "process outbox request ID is exhausted" }
        nextRequestID += 1
        val admitted = elapsedMs().coerceAtLeast(0)
        val queuePosition = lane.tasks.size.toLong()
        val startDelay = saturatedProcessOutboxAdd(
            lane.startTimeoutMs,
            saturatedProcessOutboxMultiply(queuePosition, lane.runningTimeoutMs),
        )
        return Task(
            owner = this,
            lane = lane,
            ticket = AndroidPlatformProcessOutboxExecutionTicket(
                ownerGeneration = ownerGeneration,
                requestID = nextRequestID,
                work = work,
            ),
            work = work,
            admittedElapsedMs = admitted,
            startDelayMs = startDelay,
            startDeadlineElapsedMs = saturatedProcessOutboxAdd(admitted, startDelay),
            admissionThread = Thread.currentThread(),
            action = action,
            callbacks = mutableListOf(completion),
        )
    }

    private fun rejectedLocked(
        lane: LaneRuntime,
        work: AndroidPlatformProcessOutboxWorkIdentity,
        kind: AndroidPlatformProcessOutboxExecutionTerminalKind,
        detail: String,
        cause: Throwable? = null,
    ): AndroidPlatformProcessOutboxExecutionRejectedException {
        check(nextRequestID < Long.MAX_VALUE) { "process outbox request ID is exhausted" }
        nextRequestID += 1
        val now = elapsedMs().coerceAtLeast(0)
        val terminal = AndroidPlatformProcessOutboxExecutionTerminal(
            ticket = AndroidPlatformProcessOutboxExecutionTicket(
                ownerGeneration = ownerGeneration,
                requestID = nextRequestID,
                work = work,
            ),
            kind = kind,
            phase = AndroidPlatformProcessOutboxExecutionPhase.Pending,
            admittedElapsedMs = now,
            terminalElapsedMs = now,
            detail = detail,
            cause = cause,
        )
        lane.lastTerminal = terminal
        return AndroidPlatformProcessOutboxExecutionRejectedException(terminal)
    }

    private fun failAdmission(
        task: Task,
        kind: AndroidPlatformProcessOutboxExecutionTerminalKind,
        detail: String,
        cause: Throwable? = null,
    ) {
        val effect = synchronized(lock) {
            task.lane.rejectedCount += 1
            terminalizeLocked(task.lane, task, kind, detail, cause)
        }
        effect?.let(::applyTerminal)
    }

    private fun taskRun(task: Task) {
        if (Thread.currentThread() === task.admissionThread && !task.submissionReturned) {
            rejectSynchronousExecution(task)
            task.lane.execution.taskFinished(task)
            return
        }
        val startDeadline = synchronized(lock) {
            if (
                task.terminal != null ||
                task.lane.tasks[task.work] !== task ||
                task.phase != AndroidPlatformProcessOutboxExecutionPhase.Pending
            ) {
                null
            } else {
                task.phase = AndroidPlatformProcessOutboxExecutionPhase.Running
                task.runActive = true
                task.runThread = Thread.currentThread()
                task.runningDeadlineElapsedMs = saturatedProcessOutboxAdd(
                    elapsedMs().coerceAtLeast(0),
                    task.lane.runningTimeoutMs,
                )
                task.startDeadline.also { task.startDeadline = null }
            }
        }
        if (!task.runActive) {
            startDeadline?.let(::safeCancelDeadline)
            task.lane.execution.taskFinished(task)
            return
        }
        startDeadline?.let(::safeCancelDeadline)

        val runningDeadline = scheduleDeadline(task.lane.runningTimeoutMs) {
            expireRunning(task)
        }
        if (runningDeadline == null) {
            completeBeforeActionFailure(
                task,
                AndroidPlatformProcessOutboxExecutionTerminalKind.RunningDeadlineRejectedBeforeAction,
                "process outbox running deadline lane rejected ${task.lane.kind} work",
            )
            finishPhysicalRun(task)
            return
        }
        val mayRun = synchronized(lock) {
            if (task.terminal != null || task.lane.tasks[task.work] !== task) {
                false
            } else {
                task.runningDeadline = runningDeadline
                true
            }
        }
        if (!mayRun) {
            safeCancelDeadline(runningDeadline)
            finishPhysicalRun(task)
            return
        }

        try {
            completeSuccess(task, task.action())
        } catch (failure: Throwable) {
            completeActionFailure(task, failure)
        } finally {
            finishPhysicalRun(task)
        }
    }

    private fun rejectSynchronousExecution(task: Task) {
        val failure = AndroidPlatformDurableOutboxSynchronousExecutionException()
        val effects = synchronized(lock) {
            if (task.terminal != null || task.lane.tasks[task.work] !== task) {
                emptyList()
            } else {
                task.synchronousFailure = failure
                task.lane.rejectedCount += 1
                task.lane.state = AndroidPlatformProcessOutboxExecutionLaneState.Poisoned
                advanceGenerationLocked()
                listOfNotNull(
                    terminalizeLocked(
                        task.lane,
                        task,
                        AndroidPlatformProcessOutboxExecutionTerminalKind.SynchronousExecutionRejected,
                        "process outbox execution ran on its admission caller",
                        failure,
                    ),
                ) + poisonPendingLocked(task.lane, exclude = task)
            }
        }
        effects.forEach(::applyTerminal)
    }

    private fun completeSuccess(task: Task, value: Any?) {
        val effect = synchronized(lock) {
            if (task.terminal != null || task.lane.tasks[task.work] !== task) {
                recordLateCompletionLocked(
                    task,
                    AndroidPlatformProcessOutboxExecutionTerminalKind.Succeeded,
                    null,
                )
                null
            } else {
                terminalizeLocked(
                    task.lane,
                    task,
                    AndroidPlatformProcessOutboxExecutionTerminalKind.Succeeded,
                    "${task.lane.kind} process outbox execution completed",
                    value = value,
                )
            }
        }
        effect?.let(::applyTerminal)
    }

    private fun completeActionFailure(task: Task, failure: Throwable) {
        val effect = synchronized(lock) {
            if (task.terminal != null || task.lane.tasks[task.work] !== task) {
                recordLateCompletionLocked(
                    task,
                    AndroidPlatformProcessOutboxExecutionTerminalKind.ActionFailedOutcomeUnknown,
                    failure,
                )
                null
            } else {
                task.lane.actionFailureCount += 1
                val failedBeforeEffect =
                    task.lane.kind == AndroidPlatformProcessOutboxExecutionLaneKind.DurableClaim &&
                        failure is AndroidPlatformProcessOutboxBeforeEffectException
                if (failedBeforeEffect) {
                    terminalizeLocked(
                        task.lane,
                        task,
                        AndroidPlatformProcessOutboxExecutionTerminalKind.ActionFailedBeforeEffect,
                        "durable claim failed before effect admission and remains retryable",
                        failure.cause ?: failure,
                    )
                } else {
                    poisonExactLocked(task.lane, task.work)
                    terminalizeLocked(
                        task.lane,
                        task,
                        AndroidPlatformProcessOutboxExecutionTerminalKind.ActionFailedOutcomeUnknown,
                        "${task.lane.kind} process outbox action failed after it may have changed " +
                            "durable or external state; current process must not replay it",
                        failure,
                    )
                }
            }
        }
        effect?.let(::applyTerminal)
    }

    private fun completeBeforeActionFailure(
        task: Task,
        kind: AndroidPlatformProcessOutboxExecutionTerminalKind,
        detail: String,
    ) {
        val effect = synchronized(lock) {
            terminalizeLocked(task.lane, task, kind, detail)
        }
        effect?.let(::applyTerminal)
    }

    private fun expireBeforeStart(task: Task) {
        val effect = synchronized(lock) {
            if (
                task.terminal != null ||
                task.lane.tasks[task.work] !== task ||
                task.phase != AndroidPlatformProcessOutboxExecutionPhase.Pending
            ) {
                null
            } else {
                task.lane.startTimeoutCount += 1
                terminalizeLocked(
                    task.lane,
                    task,
                    AndroidPlatformProcessOutboxExecutionTerminalKind.StartTimedOutBeforeAction,
                    "${task.lane.kind} process outbox task did not start before its exact deadline",
                )
            }
        } ?: return
        task.lane.execution.remove(task)
        val recovery = runCatching {
            task.lane.execution.recoverAfterNeverStartedTask(task)
        }.getOrNull()
        applyTerminal(effect)
        recordRecovery(task.lane, recovery)
    }

    private fun expireRunning(task: Task) {
        val effect = synchronized(lock) {
            if (
                task.terminal != null ||
                task.lane.tasks[task.work] !== task ||
                task.phase != AndroidPlatformProcessOutboxExecutionPhase.Running
            ) {
                null
            } else {
                task.lane.runningTimeoutCount += 1
                poisonExactLocked(task.lane, task.work)
                terminalizeLocked(
                    task.lane,
                    task,
                    AndroidPlatformProcessOutboxExecutionTerminalKind.RunningTimedOutOutcomeUnknown,
                    "running ${task.lane.kind} process outbox task timed out; outcome is unknown " +
                        "and current-process replay is forbidden",
                )
            }
        } ?: return
        task.interruptIfRunning()
        val recovery = runCatching {
            task.lane.execution.recoverAfterUnresponsiveTask(task)
        }.getOrNull()
        applyTerminal(effect)
        recordRecovery(task.lane, recovery)
    }

    private fun recordRecovery(
        lane: LaneRuntime,
        recovery: AndroidBoundedAsyncRecoveryResult?,
    ) {
        val poisoned = synchronized(lock) {
            when (recovery) {
                AndroidBoundedAsyncRecoveryResult.Rotated -> {
                    lane.laneRotationCount += 1
                    advanceGenerationLocked()
                    emptyList()
                }
                AndroidBoundedAsyncRecoveryResult.Exhausted, null -> {
                    lane.laneExhaustionCount += 1
                    if (lane.state == AndroidPlatformProcessOutboxExecutionLaneState.Open) {
                        lane.state = AndroidPlatformProcessOutboxExecutionLaneState.Poisoned
                        advanceGenerationLocked()
                    }
                    poisonPendingLocked(lane)
                }
                AndroidBoundedAsyncRecoveryResult.NotRunning -> emptyList()
            }
        }
        poisoned.forEach { effect ->
            effect.lane.execution.remove(effect.task)
            effect.task.interruptIfRunning()
            applyTerminal(effect)
        }
    }

    private fun poisonPendingLocked(
        lane: LaneRuntime,
        exclude: Task? = null,
    ): List<TerminalEffect> = lane.tasks.values.toList().mapNotNull { task ->
        if (task === exclude || task.terminal != null) {
            null
        } else {
            if (task.phase == AndroidPlatformProcessOutboxExecutionPhase.Running) {
                poisonExactLocked(lane, task.work)
            }
            terminalizeLocked(
                lane,
                task,
                if (task.phase == AndroidPlatformProcessOutboxExecutionPhase.Running) {
                    AndroidPlatformProcessOutboxExecutionTerminalKind.RunningTimedOutOutcomeUnknown
                } else {
                    AndroidPlatformProcessOutboxExecutionTerminalKind.LanePoisonedBeforeAction
                },
                "${lane.kind} execution supervision is exhausted; process restart is required",
            )
        }
    }

    private fun finishPhysicalRun(task: Task) {
        synchronized(lock) {
            task.runActive = false
            task.runThread = null
        }
        task.lane.execution.taskFinished(task)
    }

    private fun cancelBeforeRun(task: Task) {
        val effect = synchronized(lock) {
            if (task.terminal != null || task.lane.tasks[task.work] !== task) {
                null
            } else {
                terminalizeLocked(
                    task.lane,
                    task,
                    AndroidPlatformProcessOutboxExecutionTerminalKind.DroppedBeforeAction,
                    "accepted ${task.lane.kind} process outbox task was dropped before execution",
                )
            }
        }
        effect?.let(::applyTerminal)
    }

    private fun terminalizeLocked(
        lane: LaneRuntime,
        task: Task,
        kind: AndroidPlatformProcessOutboxExecutionTerminalKind,
        detail: String,
        cause: Throwable? = null,
        value: Any? = null,
    ): TerminalEffect? {
        if (task.terminal != null || lane.tasks[task.work] !== task) return null
        lane.tasks.remove(task.work)
        val terminal = AndroidPlatformProcessOutboxExecutionTerminal(
            ticket = task.ticket,
            kind = kind,
            phase = task.phase,
            admittedElapsedMs = task.admittedElapsedMs,
            terminalElapsedMs = elapsedMs().coerceAtLeast(0),
            detail = detail,
            cause = cause,
        )
        task.terminal = terminal
        lane.lastTerminal = terminal
        return TerminalEffect(
            lane = lane,
            task = task,
            terminal = terminal,
            value = value,
            failure = if (kind == AndroidPlatformProcessOutboxExecutionTerminalKind.Succeeded) {
                null
            } else {
                cause ?: AndroidPlatformProcessOutboxExecutionException(terminal)
            },
            callbacks = task.callbacks.toList(),
            deadlines = listOfNotNull(task.startDeadline, task.runningDeadline),
        ).also {
            task.startDeadline = null
            task.runningDeadline = null
            task.callbacks.clear()
        }
    }

    private fun applyTerminal(effect: TerminalEffect) {
        effect.deadlines.forEach(::safeCancelDeadline)
        effect.callbacks.forEach { callback ->
            runCatching { callback(effect.value, effect.failure) }
        }
    }

    private fun poisonExactLocked(
        lane: LaneRuntime,
        work: AndroidPlatformProcessOutboxWorkIdentity,
    ) {
        if (lane.poisonedExactWork.size >= MAX_POISONED_EXACT_WORK &&
            work !in lane.poisonedExactWork
        ) {
            if (lane.state == AndroidPlatformProcessOutboxExecutionLaneState.Open) {
                lane.state = AndroidPlatformProcessOutboxExecutionLaneState.Poisoned
                advanceGenerationLocked()
            }
        } else {
            lane.poisonedExactWork += work
        }
    }

    private fun recordLateCompletionLocked(
        task: Task,
        kind: AndroidPlatformProcessOutboxExecutionTerminalKind,
        cause: Throwable?,
    ) {
        task.lane.lateCompletionCount += 1
        task.lane.lastLateCompletion = AndroidPlatformProcessOutboxExecutionTerminal(
            ticket = task.ticket,
            kind = kind,
            phase = task.phase,
            admittedElapsedMs = task.admittedElapsedMs,
            terminalElapsedMs = elapsedMs().coerceAtLeast(0),
            detail = "late ${task.lane.kind} process outbox completion was fenced",
            cause = cause,
        )
    }

    private fun advanceGenerationLocked() {
        check(ownerGeneration < Long.MAX_VALUE) { "process outbox owner generation is exhausted" }
        ownerGeneration += 1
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

    private inner class LaneRuntime(
        val kind: AndroidPlatformProcessOutboxExecutionLaneKind,
        val execution: AndroidPlatformProcessOutboxExecutionLanePort,
        val capacity: Int,
        val startTimeoutMs: Long,
        val runningTimeoutMs: Long,
    ) {
        var state = AndroidPlatformProcessOutboxExecutionLaneState.Open
        val tasks = linkedMapOf<AndroidPlatformProcessOutboxWorkIdentity, Task>()
        val poisonedExactWork = linkedSetOf<AndroidPlatformProcessOutboxWorkIdentity>()
        var acceptedCount = 0L
        var coalescedCount = 0L
        var rejectedCount = 0L
        var startTimeoutCount = 0L
        var runningTimeoutCount = 0L
        var actionFailureCount = 0L
        var lateCompletionCount = 0L
        var laneRotationCount = 0L
        var laneExhaustionCount = 0L
        var lastTerminal: AndroidPlatformProcessOutboxExecutionTerminal? = null
        var lastLateCompletion: AndroidPlatformProcessOutboxExecutionTerminal? = null

        fun snapshot() = AndroidPlatformProcessOutboxExecutionLaneSnapshot(
            state = state,
            capacity = capacity,
            activeTaskCount = tasks.size,
            poisonedExactWorkCount = poisonedExactWork.size,
            acceptedCount = acceptedCount,
            coalescedCount = coalescedCount,
            rejectedCount = rejectedCount,
            startTimeoutCount = startTimeoutCount,
            runningTimeoutCount = runningTimeoutCount,
            actionFailureCount = actionFailureCount,
            lateCompletionCount = lateCompletionCount,
            laneRotationCount = laneRotationCount,
            laneExhaustionCount = laneExhaustionCount,
            lastTerminal = lastTerminal,
            lastLateCompletion = lastLateCompletion,
        )
    }

    private class Task(
        private val owner: AndroidPlatformStateProcessOutboxExecutionOwner,
        val lane: LaneRuntime,
        val ticket: AndroidPlatformProcessOutboxExecutionTicket,
        val work: AndroidPlatformProcessOutboxWorkIdentity,
        val admittedElapsedMs: Long,
        val startDelayMs: Long,
        val startDeadlineElapsedMs: Long,
        val admissionThread: Thread,
        val action: () -> Any?,
        val callbacks: MutableList<TerminalCallback>,
    ) : AndroidBoundedAsyncTask {
        @Volatile
        var submissionReturned = false
        var submitted = false
        var phase = AndroidPlatformProcessOutboxExecutionPhase.Pending
        var runningDeadlineElapsedMs: Long? = null
        var startDeadline: AndroidBoundedDeadlineHandle? = null
        var runningDeadline: AndroidBoundedDeadlineHandle? = null
        var terminal: AndroidPlatformProcessOutboxExecutionTerminal? = null
        var synchronousFailure: AndroidPlatformDurableOutboxSynchronousExecutionException? = null
        var runActive = false
        var runThread: Thread? = null
        private var physicalLane: ThreadPoolExecutor? = null

        override fun bindExecutionLane(lane: ThreadPoolExecutor) {
            synchronized(owner.lock) { physicalLane = lane }
        }

        override fun executionLane(): ThreadPoolExecutor? = synchronized(owner.lock) { physicalLane }

        override fun isPendingBeforeRun(): Boolean = synchronized(owner.lock) {
            phase == AndroidPlatformProcessOutboxExecutionPhase.Pending && terminal == null
        }

        override fun isRunning(): Boolean = synchronized(owner.lock) { runActive }

        override fun cancelBeforeRun() = owner.cancelBeforeRun(this)

        override fun interruptIfRunning() {
            synchronized(owner.lock) { runThread }?.interrupt()
        }

        override fun run() = owner.taskRun(this)
    }

    private data class TerminalEffect(
        val lane: LaneRuntime,
        val task: Task,
        val terminal: AndroidPlatformProcessOutboxExecutionTerminal,
        val value: Any?,
        val failure: Throwable?,
        val callbacks: List<TerminalCallback>,
        val deadlines: List<AndroidBoundedDeadlineHandle>,
    )

    companion object {
        const val CLAIM_QUEUE_CAPACITY = 256
        const val CLAIM_CAPACITY = CLAIM_QUEUE_CAPACITY + 1
        const val RECONCILIATION_QUEUE_CAPACITY = 1
        const val RECONCILIATION_CAPACITY = RECONCILIATION_QUEUE_CAPACITY + 1
        // At transition boundaries a task may briefly retain its start and running handles.
        const val DEADLINE_CAPACITY = (CLAIM_CAPACITY + RECONCILIATION_CAPACITY) * 2
        const val DEFAULT_START_TIMEOUT_MS = 2_000L
        const val DEFAULT_CLAIM_RUNNING_TIMEOUT_MS = 30_000L
        const val DEFAULT_RECONCILIATION_RUNNING_TIMEOUT_MS = 60_000L
        const val DEFAULT_CLOSE_TIMEOUT_MS = 2_000L
        private const val DEADLINE_CANCELLATION_TIMEOUT_MS = 100L
        private const val MAX_CALLBACKS_PER_EXACT_TASK = 2
        private const val MAX_POISONED_EXACT_WORK = CLAIM_QUEUE_CAPACITY
    }
}

private typealias TerminalCallback = (value: Any?, failure: Throwable?) -> Unit

private fun saturatedProcessOutboxAdd(left: Long, right: Long): Long =
    if (left >= Long.MAX_VALUE - right) Long.MAX_VALUE else left + right

private fun saturatedProcessOutboxMultiply(left: Long, right: Long): Long =
    if (left == 0L || right == 0L) 0L
    else if (left >= Long.MAX_VALUE / right) Long.MAX_VALUE
    else left * right

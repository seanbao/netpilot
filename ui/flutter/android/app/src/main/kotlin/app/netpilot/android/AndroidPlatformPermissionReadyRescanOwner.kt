package app.netpilot.android

import java.util.concurrent.CompletableFuture
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit

internal fun interface AndroidPlatformStateProcessPermissionReadyRescanReporter {
    fun failed(failure: Throwable)
}

internal enum class AndroidPlatformPermissionReadyRescanOwnerState {
    Open,
    Poisoned,
    Closed,
}

internal enum class AndroidPlatformPermissionReadyRescanPhase {
    Pending,
    Running,
}

internal enum class AndroidPlatformPermissionReadyRescanTerminalKind {
    Succeeded,
    ActionFailedOutcomeUnknown,
    StartTimedOutBeforeScan,
    RunningDeadlineRejectedBeforeScan,
    RunningTimedOutOutcomeUnknown,
    SynchronousExecutionRejected,
    DroppedBeforeScan,
    RejectedDeadlineLane,
    RejectedExecutionLane,
    RejectedOwnerPoisoned,
    RejectedOwnerClosed,
    ClosedBeforeScan,
    ClosedOutcomeUnknown,
}

internal data class AndroidPlatformPermissionReadyRescanTicket(
    val ownerGeneration: Long,
    val requestID: Long,
)

internal data class AndroidPlatformPermissionReadyRescanTerminal(
    val ticket: AndroidPlatformPermissionReadyRescanTicket,
    val kind: AndroidPlatformPermissionReadyRescanTerminalKind,
    val phase: AndroidPlatformPermissionReadyRescanPhase,
    val admittedElapsedMs: Long,
    val terminalElapsedMs: Long,
    val detail: String,
    val cause: Throwable? = null,
)

internal data class AndroidPlatformPermissionReadyRescanTaskSnapshot(
    val ticket: AndroidPlatformPermissionReadyRescanTicket,
    val phase: AndroidPlatformPermissionReadyRescanPhase,
    val admittedElapsedMs: Long,
    val startDeadlineElapsedMs: Long,
    val runningDeadlineElapsedMs: Long?,
)

internal data class AndroidPlatformPermissionReadyRescanOwnerSnapshot(
    val state: AndroidPlatformPermissionReadyRescanOwnerState,
    val ownerGeneration: Long,
    val capacity: Int,
    val active: AndroidPlatformPermissionReadyRescanTaskSnapshot?,
    val lastTerminal: AndroidPlatformPermissionReadyRescanTerminal?,
    val poisonTerminal: AndroidPlatformPermissionReadyRescanTerminal?,
    val lastLateCompletion: AndroidPlatformPermissionReadyRescanTerminal?,
    val acceptedCount: Long,
    val coalescedCount: Long,
    val rejectedCount: Long,
    val startTimeoutCount: Long,
    val runningTimeoutCount: Long,
    val actionFailureCount: Long,
    val lateCompletionCount: Long,
    val laneRotationCount: Long,
    val laneExhaustionCount: Long,
)

internal class AndroidPlatformPermissionReadyRescanException(
    val terminal: AndroidPlatformPermissionReadyRescanTerminal,
) : IllegalStateException(terminal.detail, terminal.cause)

internal interface AndroidPlatformPermissionReadyRescanExecutionPort {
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

internal class AndroidPlatformPermissionReadyRescanBoundedExecutionPort(
    private val lane: AndroidBoundedReplaceableExecutionLane =
        AndroidBoundedReplaceableExecutionLane(
            threadName = "netpilot-permission-ready-rescan",
            queueCapacity = AndroidPlatformStateProcessPermissionReadyRescanScheduler.CAPACITY,
            maxLiveRetiredLanes = 1,
        ),
) : AndroidPlatformPermissionReadyRescanExecutionPort {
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

internal interface AndroidPlatformPermissionReadyRescanDeadlinePort {
    fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle?

    fun shutdownNow()

    fun awaitTermination(timeoutMs: Long): Boolean
}

internal class AndroidPlatformPermissionReadyRescanBoundedDeadlinePort(
    private val lane: AndroidBoundedDeadlineLane = AndroidBoundedDeadlineLane(
        name = "netpilot-permission-ready-rescan-deadline",
        capacity = DEADLINE_CAPACITY,
    ),
) : AndroidPlatformPermissionReadyRescanDeadlinePort {
    override fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle? = lane.schedule(delayMs, action)

    override fun shutdownNow() = lane.shutdownNow()

    override fun awaitTermination(timeoutMs: Long): Boolean = lane.awaitTermination(timeoutMs)

    private companion object {
        const val DEADLINE_CAPACITY = AndroidPlatformStateProcessPermissionReadyRescanScheduler.CAPACITY * 2
    }
}

internal fun interface AndroidPlatformPermissionReadyRescanSchedulerFactory {
    fun create(
        reporter: AndroidPlatformStateProcessPermissionReadyRescanReporter,
    ): AndroidPlatformStateProcessPermissionReadyRescanScheduler
}

/**
 * Capacity-one process owner for Activity permission Ready rescans.
 *
 * Every submit while one scan is active coalesces onto that exact ticket and returns the very same
 * completion future; no second scan lambda or waiter node is retained. A later submit may create a
 * successor only after a successful exact terminal. Start/running timeout or a thrown scan is
 * outcome-unknown because scheduling durable Ready effects may already have happened. Those paths
 * poison the generation, retire the exact physical lane, and prohibit in-process replay. Late
 * completion is diagnostic-only and cannot settle a successor or reopen the owner.
 */
internal class AndroidPlatformStateProcessPermissionReadyRescanScheduler(
    private val startTimeoutMs: Long = DEFAULT_START_TIMEOUT_MS,
    private val runningTimeoutMs: Long = DEFAULT_RUNNING_TIMEOUT_MS,
    private val elapsedMs: () -> Long = {
        TimeUnit.NANOSECONDS.toMillis(System.nanoTime())
    },
    private val execution: AndroidPlatformPermissionReadyRescanExecutionPort =
        AndroidPlatformPermissionReadyRescanBoundedExecutionPort(),
    private val deadlines: AndroidPlatformPermissionReadyRescanDeadlinePort =
        AndroidPlatformPermissionReadyRescanBoundedDeadlinePort(),
    private val reporter: AndroidPlatformStateProcessPermissionReadyRescanReporter =
        AndroidPlatformStateProcessPermissionReadyRescanReporter {},
) {
    private val admissionLock = Any()
    private val lock = Any()
    private var state = AndroidPlatformPermissionReadyRescanOwnerState.Open
    private var ownerGeneration = 1L
    private var nextRequestID = 0L
    private var active: Task? = null
    private var lastTerminal: AndroidPlatformPermissionReadyRescanTerminal? = null
    private var poisonTerminal: AndroidPlatformPermissionReadyRescanTerminal? = null
    private var lastLateCompletion: AndroidPlatformPermissionReadyRescanTerminal? = null
    private var acceptedCount = 0L
    private var coalescedCount = 0L
    private var rejectedCount = 0L
    private var startTimeoutCount = 0L
    private var runningTimeoutCount = 0L
    private var actionFailureCount = 0L
    private var lateCompletionCount = 0L
    private var laneRotationCount = 0L
    private var laneExhaustionCount = 0L

    init {
        require(startTimeoutMs > 0) { "permission Ready rescan start timeout must be positive" }
        require(runningTimeoutMs > 0) { "permission Ready rescan running timeout must be positive" }
    }

    fun submit(
        scan: () -> AndroidPlatformOutboxProcessStartScan,
    ): CompletableFuture<AndroidPlatformOutboxProcessStartScan> = synchronized(admissionLock) {
        val admission = synchronized(lock) {
            val current = active
            when {
                current != null -> {
                    coalescedCount += 1
                    Admission(current, null, ownsTask = false)
                }
                state == AndroidPlatformPermissionReadyRescanOwnerState.Poisoned -> {
                    rejectedCount += 1
                    Admission(
                        null,
                        rejectedTerminalLocked(
                            AndroidPlatformPermissionReadyRescanTerminalKind.RejectedOwnerPoisoned,
                            "permission Ready rescan owner is poisoned; process restart is required",
                        ),
                        ownsTask = false,
                    )
                }
                state == AndroidPlatformPermissionReadyRescanOwnerState.Closed -> {
                    rejectedCount += 1
                    Admission(
                        null,
                        rejectedTerminalLocked(
                            AndroidPlatformPermissionReadyRescanTerminalKind.RejectedOwnerClosed,
                            "permission Ready rescan owner is closed",
                        ),
                        ownsTask = false,
                    )
                }
                else -> {
                    val task = createTaskLocked(scan)
                    active = task
                    Admission(task, null, ownsTask = true)
                }
            }
        }
        admission.rejection?.let { terminal ->
            return@synchronized failedCompletion(terminal)
        }
        val task = checkNotNull(admission.task)
        if (!admission.ownsTask) return@synchronized task.completion

        val startDeadline = scheduleDeadline(startTimeoutMs) {
            expireBeforeStart(task)
        }
        if (startDeadline == null) {
            rejectDuringAdmission(
                task,
                AndroidPlatformPermissionReadyRescanTerminalKind.RejectedDeadlineLane,
                "permission Ready rescan start deadline lane rejected the task",
            )
            return@synchronized task.completion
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
            return@synchronized task.completion
        }

        val submitted = try {
            execution.execute(task)
            true
        } catch (_: RejectedExecutionException) {
            false
        } catch (_: Throwable) {
            false
        } finally {
            task.submissionReturned = true
        }
        if (!submitted) {
            rejectDuringAdmission(
                task,
                AndroidPlatformPermissionReadyRescanTerminalKind.RejectedExecutionLane,
                "permission Ready rescan execution lane rejected the task",
            )
            return@synchronized task.completion
        }
        synchronized(lock) {
            if (task.terminal == null) acceptedCount += 1
        }
        task.completion
    }

    fun snapshot(): AndroidPlatformPermissionReadyRescanOwnerSnapshot = synchronized(lock) {
        AndroidPlatformPermissionReadyRescanOwnerSnapshot(
            state = state,
            ownerGeneration = ownerGeneration,
            capacity = CAPACITY,
            active = active?.snapshot(),
            lastTerminal = lastTerminal,
            poisonTerminal = poisonTerminal,
            lastLateCompletion = lastLateCompletion,
            acceptedCount = acceptedCount,
            coalescedCount = coalescedCount,
            rejectedCount = rejectedCount,
            startTimeoutCount = startTimeoutCount,
            runningTimeoutCount = runningTimeoutCount,
            actionFailureCount = actionFailureCount,
            lateCompletionCount = lateCompletionCount,
            laneRotationCount = laneRotationCount,
            laneExhaustionCount = laneExhaustionCount,
        )
    }

    /** Test-only close; production retains this owner until process death. */
    fun closeForTests(timeoutMs: Long = DEFAULT_CLOSE_TIMEOUT_MS): Boolean {
        require(timeoutMs >= 0) { "permission Ready rescan close timeout is invalid" }
        val effect = synchronized(lock) {
            if (state == AndroidPlatformPermissionReadyRescanOwnerState.Closed) {
                null
            } else {
                state = AndroidPlatformPermissionReadyRescanOwnerState.Closed
                advanceGenerationLocked()
                active?.let { task ->
                    terminalizeLocked(
                        task,
                        if (task.phase == AndroidPlatformPermissionReadyRescanPhase.Running) {
                            AndroidPlatformPermissionReadyRescanTerminalKind.ClosedOutcomeUnknown
                        } else {
                            AndroidPlatformPermissionReadyRescanTerminalKind.ClosedBeforeScan
                        },
                        "permission Ready rescan owner closed",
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

    private fun createTaskLocked(
        scan: () -> AndroidPlatformOutboxProcessStartScan,
    ): Task {
        check(nextRequestID < Long.MAX_VALUE) { "permission Ready rescan request ID is exhausted" }
        val admitted = elapsedMs().coerceAtLeast(0)
        nextRequestID += 1
        return Task(
            owner = this,
            ticket = AndroidPlatformPermissionReadyRescanTicket(ownerGeneration, nextRequestID),
            admittedElapsedMs = admitted,
            startDeadlineElapsedMs = saturatedPermissionReadyRescanAdd(admitted, startTimeoutMs),
            admissionThread = Thread.currentThread(),
            scan = scan,
        )
    }

    private fun rejectedTerminalLocked(
        kind: AndroidPlatformPermissionReadyRescanTerminalKind,
        detail: String,
    ): AndroidPlatformPermissionReadyRescanTerminal {
        check(nextRequestID < Long.MAX_VALUE) { "permission Ready rescan request ID is exhausted" }
        nextRequestID += 1
        val now = elapsedMs().coerceAtLeast(0)
        return AndroidPlatformPermissionReadyRescanTerminal(
            ticket = AndroidPlatformPermissionReadyRescanTicket(ownerGeneration, nextRequestID),
            kind = kind,
            phase = AndroidPlatformPermissionReadyRescanPhase.Pending,
            admittedElapsedMs = now,
            terminalElapsedMs = now,
            detail = detail,
        ).also { lastTerminal = it }
    }

    private fun rejectDuringAdmission(
        task: Task,
        kind: AndroidPlatformPermissionReadyRescanTerminalKind,
        detail: String,
    ) {
        val effect = synchronized(lock) {
            rejectedCount += 1
            terminalizeLocked(task, kind, detail)
        }
        effect?.let(::applyTerminal)
    }

    private fun taskRun(task: Task) {
        if (Thread.currentThread() === task.admissionThread && !task.submissionReturned) {
            rejectSynchronousExecution(task)
            execution.taskFinished(task)
            return
        }
        val startDeadline = synchronized(lock) {
            if (
                task.terminal != null ||
                active !== task ||
                task.phase != AndroidPlatformPermissionReadyRescanPhase.Pending
            ) {
                null
            } else {
                task.phase = AndroidPlatformPermissionReadyRescanPhase.Running
                task.runActive = true
                task.runThread = Thread.currentThread()
                task.runningDeadlineElapsedMs = saturatedPermissionReadyRescanAdd(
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
            poisonBeforeScan(
                task,
                AndroidPlatformPermissionReadyRescanTerminalKind.RunningDeadlineRejectedBeforeScan,
                "permission Ready rescan running deadline lane rejected the task",
            )
            finishPhysicalRun(task)
            return
        }
        val mayScan = synchronized(lock) {
            if (task.terminal != null || active !== task) {
                false
            } else {
                task.runningDeadline = runningDeadline
                true
            }
        }
        if (!mayScan) {
            safeCancelDeadline(runningDeadline)
            finishPhysicalRun(task)
            return
        }

        try {
            completeSuccess(task, task.scan())
        } catch (failure: Throwable) {
            completeFailure(task, failure)
        } finally {
            finishPhysicalRun(task)
        }
    }

    private fun rejectSynchronousExecution(task: Task) {
        val failure = AndroidPlatformDurableOutboxSynchronousExecutionException()
        val effect = synchronized(lock) {
            if (task.terminal != null || active !== task) {
                null
            } else {
                rejectedCount += 1
                poisonOwnerLocked()
                terminalizeLocked(
                    task,
                    AndroidPlatformPermissionReadyRescanTerminalKind.SynchronousExecutionRejected,
                    "permission Ready rescan execution ran on its admission caller",
                    failure,
                ).also { poisonTerminal = it?.terminal }
            }
        }
        effect?.let(::applyTerminal)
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
        result: AndroidPlatformOutboxProcessStartScan,
    ) {
        val effect = synchronized(lock) {
            if (task.terminal != null || active !== task) {
                recordLateCompletionLocked(
                    task,
                    AndroidPlatformPermissionReadyRescanTerminalKind.Succeeded,
                    null,
                )
                null
            } else {
                task.result = result
                terminalizeLocked(
                    task,
                    AndroidPlatformPermissionReadyRescanTerminalKind.Succeeded,
                    "permission Ready rescan completed",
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
                    AndroidPlatformPermissionReadyRescanTerminalKind.ActionFailedOutcomeUnknown,
                    failure,
                )
                null
            } else {
                actionFailureCount += 1
                poisonOwnerLocked()
                terminalizeLocked(
                    task,
                    AndroidPlatformPermissionReadyRescanTerminalKind.ActionFailedOutcomeUnknown,
                    "permission Ready rescan failed after possible durable wake scheduling; " +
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
                task.phase != AndroidPlatformPermissionReadyRescanPhase.Pending
            ) {
                null
            } else {
                startTimeoutCount += 1
                poisonOwnerLocked()
                terminalizeLocked(
                    task,
                    AndroidPlatformPermissionReadyRescanTerminalKind.StartTimedOutBeforeScan,
                    "permission Ready rescan did not start before its exact deadline; " +
                        "process restart is required",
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

    private fun poisonBeforeScan(
        task: Task,
        kind: AndroidPlatformPermissionReadyRescanTerminalKind,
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
        if (effect != null) retireRunningTask(task)
        effect?.let(::applyTerminal)
    }

    private fun expireRunning(task: Task) {
        val effect = synchronized(lock) {
            if (
                task.terminal != null ||
                active !== task ||
                task.phase != AndroidPlatformPermissionReadyRescanPhase.Running
            ) {
                null
            } else {
                runningTimeoutCount += 1
                poisonOwnerLocked()
                terminalizeLocked(
                    task,
                    AndroidPlatformPermissionReadyRescanTerminalKind.RunningTimedOutOutcomeUnknown,
                    "running permission Ready rescan timed out; outcome is unknown and " +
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
                    AndroidPlatformPermissionReadyRescanTerminalKind.DroppedBeforeScan,
                    "accepted permission Ready rescan was dropped before execution; " +
                        "process restart is required",
                ).also { poisonTerminal = it?.terminal }
            }
        }
        effect?.let(::applyTerminal)
    }

    private fun poisonOwnerLocked() {
        if (state == AndroidPlatformPermissionReadyRescanOwnerState.Open) {
            state = AndroidPlatformPermissionReadyRescanOwnerState.Poisoned
            advanceGenerationLocked()
        }
    }

    private fun advanceGenerationLocked() {
        check(ownerGeneration < Long.MAX_VALUE) {
            "permission Ready rescan owner generation is exhausted"
        }
        ownerGeneration += 1
    }

    private fun terminalizeLocked(
        task: Task,
        kind: AndroidPlatformPermissionReadyRescanTerminalKind,
        detail: String,
        cause: Throwable? = null,
    ): TerminalEffect? {
        if (task.terminal != null || active !== task) return null
        active = null
        val terminal = AndroidPlatformPermissionReadyRescanTerminal(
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
        kind: AndroidPlatformPermissionReadyRescanTerminalKind,
        cause: Throwable?,
    ) {
        lateCompletionCount += 1
        lastLateCompletion = AndroidPlatformPermissionReadyRescanTerminal(
            ticket = task.ticket,
            kind = kind,
            phase = task.phase,
            admittedElapsedMs = task.admittedElapsedMs,
            terminalElapsedMs = elapsedMs().coerceAtLeast(0),
            detail = "late permission Ready rescan completion was fenced",
            cause = cause,
        )
    }

    private fun applyTerminal(effect: TerminalEffect) {
        effect.deadlines.forEach(::safeCancelDeadline)
        if (effect.terminal.kind == AndroidPlatformPermissionReadyRescanTerminalKind.Succeeded) {
            effect.task.completion.complete(checkNotNull(effect.task.result))
        } else {
            val failure = effect.terminal.cause
                ?: AndroidPlatformPermissionReadyRescanException(effect.terminal)
            effect.task.completion.completeExceptionally(failure)
            reportSafely(failure)
        }
    }

    private fun failedCompletion(
        terminal: AndroidPlatformPermissionReadyRescanTerminal,
    ): CompletableFuture<AndroidPlatformOutboxProcessStartScan> {
        val failure = AndroidPlatformPermissionReadyRescanException(terminal)
        reportSafely(failure)
        return CompletableFuture<AndroidPlatformOutboxProcessStartScan>().also {
            it.completeExceptionally(failure)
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

    private fun reportSafely(failure: Throwable) {
        try {
            reporter.failed(failure)
        } catch (reportFailure: Throwable) {
            if (reportFailure !== failure) failure.addSuppressed(reportFailure)
        }
    }

    private class Task(
        private val owner: AndroidPlatformStateProcessPermissionReadyRescanScheduler,
        val ticket: AndroidPlatformPermissionReadyRescanTicket,
        val admittedElapsedMs: Long,
        val startDeadlineElapsedMs: Long,
        val admissionThread: Thread,
        val scan: () -> AndroidPlatformOutboxProcessStartScan,
    ) : AndroidBoundedAsyncTask {
        val completion = CompletableFuture<AndroidPlatformOutboxProcessStartScan>()

        @Volatile
        var submissionReturned = false
        var phase = AndroidPlatformPermissionReadyRescanPhase.Pending
        var runningDeadlineElapsedMs: Long? = null
        var startDeadline: AndroidBoundedDeadlineHandle? = null
        var runningDeadline: AndroidBoundedDeadlineHandle? = null
        var terminal: AndroidPlatformPermissionReadyRescanTerminal? = null
        var result: AndroidPlatformOutboxProcessStartScan? = null
        var runActive = false
        var runThread: Thread? = null
        private var lane: ThreadPoolExecutor? = null

        override fun bindExecutionLane(lane: ThreadPoolExecutor) {
            synchronized(owner.lock) { this.lane = lane }
        }

        override fun executionLane(): ThreadPoolExecutor? = synchronized(owner.lock) { lane }

        override fun isPendingBeforeRun(): Boolean = synchronized(owner.lock) {
            phase == AndroidPlatformPermissionReadyRescanPhase.Pending && terminal == null
        }

        override fun isRunning(): Boolean = synchronized(owner.lock) { runActive }

        override fun cancelBeforeRun() = owner.cancelBeforeRun(this)

        override fun interruptIfRunning() {
            synchronized(owner.lock) { runThread }?.interrupt()
        }

        override fun run() = owner.taskRun(this)

        fun snapshot() = AndroidPlatformPermissionReadyRescanTaskSnapshot(
            ticket = ticket,
            phase = phase,
            admittedElapsedMs = admittedElapsedMs,
            startDeadlineElapsedMs = startDeadlineElapsedMs,
            runningDeadlineElapsedMs = runningDeadlineElapsedMs,
        )
    }

    private data class Admission(
        val task: Task?,
        val rejection: AndroidPlatformPermissionReadyRescanTerminal?,
        val ownsTask: Boolean,
    )

    private data class TerminalEffect(
        val task: Task,
        val terminal: AndroidPlatformPermissionReadyRescanTerminal,
        val deadlines: List<AndroidBoundedDeadlineHandle>,
    )

    companion object {
        const val CAPACITY = 1
        const val DEFAULT_START_TIMEOUT_MS = 2_000L
        const val DEFAULT_RUNNING_TIMEOUT_MS = 15_000L
        const val DEFAULT_CLOSE_TIMEOUT_MS = 2_000L
        private const val DEADLINE_CANCELLATION_TIMEOUT_MS = 100L
    }
}

private fun saturatedPermissionReadyRescanAdd(left: Long, right: Long): Long =
    if (left >= Long.MAX_VALUE - right) Long.MAX_VALUE else left + right

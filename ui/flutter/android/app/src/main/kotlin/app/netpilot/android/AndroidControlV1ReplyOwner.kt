package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong

internal enum class AndroidControlV1ReplyOwnerState {
    Open,
    Recovering,
    Sealed,
    Poisoned,
}

internal enum class AndroidControlV1ReplyPhase {
    Pending,
    Running,
}

internal enum class AndroidControlV1ReplyTerminalKind {
    Delivered,
    CallbackFailed,
    RejectedCapacity,
    RejectedOwnerRecovering,
    RejectedOwnerSealed,
    RejectedOwnerPoisoned,
    RejectedDeadlineLane,
    RejectedExecutionLane,
    RejectedSynchronousExecution,
    StartDeadlineExceeded,
    RunningDeadlineUnavailableBeforeCallback,
    RunningDeadlineExceededOutcomeUnknown,
    OwnerPoisonedBeforeStart,
    ExecutionLaneDroppedBeforeStart,
}

internal data class AndroidControlV1ReplyTicket(
    val ownerGeneration: Long,
    val replyID: Long,
    val requestNumber: Long,
) {
    init {
        require(ownerGeneration > 0L) { "control.v1 reply owner generation must be positive" }
        require(replyID > 0L) { "control.v1 reply ID must be positive" }
        require(requestNumber >= 0L) { "control.v1 reply request number must not be negative" }
    }
}

internal data class AndroidControlV1ReplyTerminal(
    val ticket: AndroidControlV1ReplyTicket,
    val kind: AndroidControlV1ReplyTerminalKind,
    val phase: AndroidControlV1ReplyPhase,
    val detail: String,
    val cause: Throwable? = null,
)

internal data class AndroidControlV1ReplyOwnerSnapshot(
    val state: AndroidControlV1ReplyOwnerState,
    val ownerGeneration: Long,
    val activeCount: Int,
    val running: AndroidControlV1ReplyTicket?,
    val lastTerminal: AndroidControlV1ReplyTerminal?,
    val lastLateCompletion: AndroidControlV1ReplyTerminal?,
    val acceptedCount: Long,
    val rejectedCount: Long,
    val startTimeoutCount: Long,
    val runningTimeoutCount: Long,
    val lateCompletionCount: Long,
    val laneRotationCount: Long,
    val laneExhaustionCount: Long,
    val deadlineCancellationFailureCount: Long,
)

internal sealed interface AndroidControlV1ReplyAdmission {
    data class Accepted(
        val ticket: AndroidControlV1ReplyTicket,
    ) : AndroidControlV1ReplyAdmission

    data class Rejected(
        val terminal: AndroidControlV1ReplyTerminal,
    ) : AndroidControlV1ReplyAdmission
}

/**
 * One exact response payload owned by the reply dispatcher.
 *
 * [deliver] must release the payload in a `finally` block. [discardBeforeDelivery] is called only
 * while the exact ticket is fenced before callback entry; a running, outcome-unknown callback
 * retains its payload until that callback eventually returns.
 */
internal interface AndroidControlV1ReplyAction {
    fun deliver()

    fun discardBeforeDelivery()
}

internal interface AndroidControlV1ReplyExecutionPort {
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

internal class AndroidControlV1ReplyBoundedExecutionPort(
    capacity: Int,
    private val lane: AndroidBoundedReplaceableExecutionLane =
        AndroidBoundedReplaceableExecutionLane(
            threadName = "netpilot-control-v1-reply",
            queueCapacity = capacity,
            maxLiveRetiredLanes = 1,
        ),
) : AndroidControlV1ReplyExecutionPort {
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

internal interface AndroidControlV1ReplyDeadlinePort {
    fun schedule(delayMs: Long, action: () -> Unit): AndroidBoundedDeadlineHandle?

    fun shutdownNow()

    fun awaitTermination(timeoutMs: Long): Boolean
}

internal class AndroidControlV1ReplyBoundedDeadlinePort(
    capacity: Int,
    private val lane: AndroidBoundedDeadlineLane = AndroidBoundedDeadlineLane(
        name = "netpilot-control-v1-reply-deadline",
        capacity = capacity * 2,
    ),
) : AndroidControlV1ReplyDeadlinePort {
    override fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle? = lane.schedule(delayMs, action)

    override fun shutdownNow() = lane.shutdownNow()

    override fun awaitTermination(timeoutMs: Long): Boolean = lane.awaitTermination(timeoutMs)
}

/**
 * Per-coordinator owner for every Flutter control.v1 reply callback.
 *
 * Provider and deadline lanes only claim a terminal response and submit it here. Reply callbacks
 * execute on a bounded serial lane with queue-position-aware start deadlines and an actual-running
 * deadline. A first permanent callback stall retires its exact lane; exhaustion on a later stall
 * poisons the owner instead of leaking threads. Every completion is fenced by the exact ticket.
 */
internal class AndroidControlV1ReplyOwner(
    private val capacity: Int,
    private val startGraceMs: Long = DEFAULT_START_GRACE_MS,
    private val runningTimeoutMs: Long = DEFAULT_RUNNING_TIMEOUT_MS,
    private val elapsedMs: () -> Long = { TimeUnit.NANOSECONDS.toMillis(System.nanoTime()) },
    private val execution: AndroidControlV1ReplyExecutionPort =
        AndroidControlV1ReplyBoundedExecutionPort(capacity),
    private val deadlines: AndroidControlV1ReplyDeadlinePort =
        AndroidControlV1ReplyBoundedDeadlinePort(capacity),
    ownerGeneration: Long = nextOwnerGeneration(),
) {
    private val admissionLock = Any()
    private val lock = Any()
    private val resourcesShutdown = AtomicBoolean(false)
    private val resourcesShutdownLatch = CountDownLatch(1)
    private val ownerGeneration = ownerGeneration.also {
        require(it > 0L) { "control.v1 reply owner generation must be positive" }
    }
    private var state = AndroidControlV1ReplyOwnerState.Open
    private var sealRequested = false
    private var nextReplyID = 0L
    private val tasks = linkedMapOf<AndroidControlV1ReplyTicket, ReplyTask>()
    private var running: ReplyTask? = null
    private var lastTerminal: AndroidControlV1ReplyTerminal? = null
    private var lastLateCompletion: AndroidControlV1ReplyTerminal? = null
    private var acceptedCount = 0L
    private var rejectedCount = 0L
    private var startTimeoutCount = 0L
    private var runningTimeoutCount = 0L
    private var lateCompletionCount = 0L
    private var laneRotationCount = 0L
    private var laneExhaustionCount = 0L
    private var deadlineCancellationFailureCount = 0L

    init {
        require(capacity in 1..HARD_CAPACITY) {
            "control.v1 reply capacity is outside the bounded range"
        }
        require(startGraceMs > 0L) { "control.v1 reply start grace must be positive" }
        require(runningTimeoutMs > 0L) { "control.v1 reply running timeout must be positive" }
    }

    fun dispatch(
        requestNumber: Long,
        action: AndroidControlV1ReplyAction,
    ): AndroidControlV1ReplyAdmission = synchronized(admissionLock) {
        require(requestNumber >= 0L) { "control.v1 reply request number must not be negative" }
        val task = synchronized(lock) {
            val rejection = when {
                state == AndroidControlV1ReplyOwnerState.Recovering ->
                    AndroidControlV1ReplyTerminalKind.RejectedOwnerRecovering
                state == AndroidControlV1ReplyOwnerState.Sealed ->
                    AndroidControlV1ReplyTerminalKind.RejectedOwnerSealed
                state == AndroidControlV1ReplyOwnerState.Poisoned ->
                    AndroidControlV1ReplyTerminalKind.RejectedOwnerPoisoned
                tasks.size >= capacity -> AndroidControlV1ReplyTerminalKind.RejectedCapacity
                else -> null
            }
            if (rejection != null) {
                rejectedCount += 1L
                return@synchronized rejectedTerminalLocked(requestNumber, rejection)
            }
            createTaskLocked(requestNumber, action).also { created ->
                tasks[created.ticket] = created
            }
        }
        if (task is AndroidControlV1ReplyAdmission.Rejected) {
            discardSafely(action)
            return@synchronized task
        }
        task as ReplyTask

        val startDeadline = scheduleDeadline(remainingUntil(task.startDeadlineElapsedMs)) {
            expireBeforeStart(task)
        }
        if (startDeadline == null) {
            return@synchronized rejectDuringBootstrap(
                task,
                AndroidControlV1ReplyTerminalKind.RejectedDeadlineLane,
                "control.v1 reply start deadline was rejected",
            )
        }
        installStartDeadline(task, startDeadline)

        val submitted = try {
            execution.execute(task)
            true
        } catch (_: RejectedExecutionException) {
            false
        } catch (_: Throwable) {
            false
        } finally {
            task.submissionReturned.set(true)
        }
        if (!submitted) {
            return@synchronized rejectDuringBootstrap(
                task,
                AndroidControlV1ReplyTerminalKind.RejectedExecutionLane,
                "control.v1 reply execution lane rejected the exact ticket",
            )
        }

        val terminal = synchronized(lock) {
            task.terminal.also { existing ->
                if (existing == null) acceptedCount += 1L
            }
        }
        task.bootstrap.countDown()
        if (terminal != null) {
            AndroidControlV1ReplyAdmission.Rejected(terminal)
        } else {
            AndroidControlV1ReplyAdmission.Accepted(task.ticket)
        }
    }

    /** Stops new admissions and lets already accepted replies drain under their hard deadlines. */
    fun seal() {
        val terminate = synchronized(lock) {
            when (state) {
                AndroidControlV1ReplyOwnerState.Open -> state = AndroidControlV1ReplyOwnerState.Sealed
                AndroidControlV1ReplyOwnerState.Recovering -> sealRequested = true
                AndroidControlV1ReplyOwnerState.Sealed,
                AndroidControlV1ReplyOwnerState.Poisoned,
                -> Unit
            }
            state == AndroidControlV1ReplyOwnerState.Sealed && tasks.isEmpty()
        }
        if (terminate) shutdownResources()
    }

    fun snapshot(): AndroidControlV1ReplyOwnerSnapshot = synchronized(lock) {
        AndroidControlV1ReplyOwnerSnapshot(
            state = state,
            ownerGeneration = ownerGeneration,
            activeCount = tasks.size,
            running = running?.ticket,
            lastTerminal = lastTerminal,
            lastLateCompletion = lastLateCompletion,
            acceptedCount = acceptedCount,
            rejectedCount = rejectedCount,
            startTimeoutCount = startTimeoutCount,
            runningTimeoutCount = runningTimeoutCount,
            lateCompletionCount = lateCompletionCount,
            laneRotationCount = laneRotationCount,
            laneExhaustionCount = laneExhaustionCount,
            deadlineCancellationFailureCount = deadlineCancellationFailureCount,
        )
    }

    /** Waits against one shared caller-provided bound; this method never initiates an infinite wait. */
    fun awaitTermination(timeoutMs: Long): Boolean {
        require(timeoutMs >= 0L) { "control.v1 reply termination timeout must not be negative" }
        val deadlineNanos = saturatedAdd(
            System.nanoTime(),
            TimeUnit.MILLISECONDS.toNanos(timeoutMs),
        )
        if (!resourcesShutdownLatch.await(remainingMillis(deadlineNanos), TimeUnit.MILLISECONDS)) {
            return false
        }
        if (!execution.awaitTermination(remainingMillis(deadlineNanos))) {
            return false
        }
        return deadlines.awaitTermination(remainingMillis(deadlineNanos))
    }

    private fun createTaskLocked(
        requestNumber: Long,
        action: AndroidControlV1ReplyAction,
    ): ReplyTask {
        check(nextReplyID < Long.MAX_VALUE) { "control.v1 reply ID exhausted" }
        val admitted = elapsedMs().coerceAtLeast(0L)
        val predecessorBudget = saturatedMultiply(
            tasks.size.toLong(),
            saturatedAdd(runningTimeoutMs, SERIAL_HANDOFF_GRACE_MS),
        )
        nextReplyID += 1L
        return ReplyTask(
            owner = this,
            ticket = AndroidControlV1ReplyTicket(ownerGeneration, nextReplyID, requestNumber),
            action = action,
            admittedElapsedMs = admitted,
            startDeadlineElapsedMs = saturatedAdd(
                admitted,
                saturatedAdd(startGraceMs, predecessorBudget),
            ),
            submissionThread = Thread.currentThread(),
        )
    }

    private fun rejectedTerminalLocked(
        requestNumber: Long,
        kind: AndroidControlV1ReplyTerminalKind,
    ): AndroidControlV1ReplyAdmission.Rejected {
        check(nextReplyID < Long.MAX_VALUE) { "control.v1 reply ID exhausted" }
        nextReplyID += 1L
        val terminal = AndroidControlV1ReplyTerminal(
            ticket = AndroidControlV1ReplyTicket(ownerGeneration, nextReplyID, requestNumber),
            kind = kind,
            phase = AndroidControlV1ReplyPhase.Pending,
            detail = "control.v1 reply was rejected before admission",
        )
        lastTerminal = terminal
        return AndroidControlV1ReplyAdmission.Rejected(terminal)
    }

    private fun rejectDuringBootstrap(
        task: ReplyTask,
        kind: AndroidControlV1ReplyTerminalKind,
        detail: String,
    ): AndroidControlV1ReplyAdmission.Rejected {
        val effect = synchronized(lock) {
            rejectedCount += 1L
            terminalizeLocked(task, kind, detail)
        }
        task.bootstrap.countDown()
        effect?.let(::applyTerminalEffect)
        maybeShutdownSealed()
        return AndroidControlV1ReplyAdmission.Rejected(
            effect?.terminal ?: checkNotNull(task.terminal),
        )
    }

    private fun installStartDeadline(
        task: ReplyTask,
        handle: AndroidBoundedDeadlineHandle,
    ) {
        val cancel = synchronized(lock) {
            if (tasks[task.ticket] !== task || task.terminal != null) {
                true
            } else {
                check(task.startDeadline == null) { "control.v1 reply start deadline installed twice" }
                task.startDeadline = handle
                false
            }
        }
        if (cancel) cancelDeadline(handle)
    }

    private fun installRunningDeadline(
        task: ReplyTask,
        handle: AndroidBoundedDeadlineHandle,
    ): Boolean = synchronized(lock) {
        if (
            tasks[task.ticket] !== task ||
            task.terminal != null ||
            running !== task ||
            task.phase != AndroidControlV1ReplyPhase.Running
        ) {
            false
        } else {
            check(task.runningDeadline == null) { "control.v1 reply running deadline installed twice" }
            task.runningDeadline = handle
            true
        }
    }

    private fun start(task: ReplyTask): Boolean {
        val startDeadline = synchronized(lock) {
            if (
                (state != AndroidControlV1ReplyOwnerState.Open &&
                    state != AndroidControlV1ReplyOwnerState.Recovering &&
                    state != AndroidControlV1ReplyOwnerState.Sealed) ||
                tasks[task.ticket] !== task ||
                task.terminal != null ||
                task.phase != AndroidControlV1ReplyPhase.Pending ||
                running != null
            ) {
                return false
            }
            task.phase = AndroidControlV1ReplyPhase.Running
            task.runActive = true
            task.runThread = Thread.currentThread()
            running = task
            task.startDeadline.also { task.startDeadline = null }
        }
        startDeadline?.let(::cancelDeadline)

        val runningDeadline = scheduleDeadline(runningTimeoutMs) { expireRunning(task) }
        if (runningDeadline == null) {
            poisonBeforeCallback(
                task,
                AndroidControlV1ReplyTerminalKind.RunningDeadlineUnavailableBeforeCallback,
                "control.v1 reply running deadline was unavailable before callback entry",
            )
            return false
        }
        if (!installRunningDeadline(task, runningDeadline)) {
            cancelDeadline(runningDeadline)
            return false
        }
        return true
    }

    private fun complete(task: ReplyTask, failure: Throwable?) {
        val effect = synchronized(lock) {
            if (tasks[task.ticket] !== task || task.terminal != null) {
                recordLateCompletionLocked(task, failure)
                null
            } else {
                terminalizeLocked(
                    task,
                    if (failure == null) {
                        AndroidControlV1ReplyTerminalKind.Delivered
                    } else {
                        AndroidControlV1ReplyTerminalKind.CallbackFailed
                    },
                    if (failure == null) {
                        "control.v1 reply callback returned"
                    } else {
                        "control.v1 reply callback failed after entry"
                    },
                    failure,
                )
            }
        }
        effect?.let(::applyTerminalEffect)
        maybeShutdownSealed()
    }

    private fun expireBeforeStart(task: ReplyTask) {
        val plan = synchronized(lock) {
            if (
                task.phase != AndroidControlV1ReplyPhase.Pending ||
                task.terminal != null ||
                tasks[task.ticket] !== task ||
                (state != AndroidControlV1ReplyOwnerState.Open &&
                    state != AndroidControlV1ReplyOwnerState.Sealed)
            ) {
                return
            }
            running?.let { predecessor ->
                runningTimeoutCount += 1L
                return@synchronized beginRecoveryLocked(
                    predecessor,
                    AndroidControlV1ReplyTerminalKind.RunningDeadlineExceededOutcomeUnknown,
                    "control.v1 reply predecessor exceeded its bounded serial handoff",
                    runningTask = predecessor,
                )
            }
            startTimeoutCount += 1L
            beginRecoveryLocked(
                task,
                AndroidControlV1ReplyTerminalKind.StartDeadlineExceeded,
                "accepted control.v1 reply did not start before its position-aware deadline",
                runningTask = null,
            )
        }
        recover(plan)
    }

    private fun expireRunning(task: ReplyTask) {
        val plan = synchronized(lock) {
            if (
                task.phase != AndroidControlV1ReplyPhase.Running ||
                task.terminal != null ||
                tasks[task.ticket] !== task ||
                running !== task ||
                (state != AndroidControlV1ReplyOwnerState.Open &&
                    state != AndroidControlV1ReplyOwnerState.Sealed)
            ) {
                return
            }
            runningTimeoutCount += 1L
            beginRecoveryLocked(
                task,
                AndroidControlV1ReplyTerminalKind.RunningDeadlineExceededOutcomeUnknown,
                "control.v1 reply callback exceeded its running deadline; outcome is unknown",
                runningTask = task,
            )
        }
        recover(plan)
    }

    private fun beginRecoveryLocked(
        task: ReplyTask,
        kind: AndroidControlV1ReplyTerminalKind,
        detail: String,
        runningTask: ReplyTask?,
    ): RecoveryPlan {
        val resumeSealed = state == AndroidControlV1ReplyOwnerState.Sealed || sealRequested
        state = AndroidControlV1ReplyOwnerState.Recovering
        val effect = checkNotNull(terminalizeLocked(task, kind, detail))
        return RecoveryPlan(effect, task, runningTask, resumeSealed)
    }

    private fun recover(plan: RecoveryPlan) {
        if (plan.effect.phase == AndroidControlV1ReplyPhase.Pending) {
            runCatching { execution.remove(plan.recoveryTask) }
        }
        val recovery = if (plan.runningTask == null) {
            runCatching {
                execution.recoverAfterNeverStartedTask(plan.recoveryTask)
            }.getOrNull()
        } else {
            plan.runningTask.interruptIfRunning()
            runCatching {
                execution.recoverAfterUnresponsiveTask(plan.runningTask)
            }.getOrNull()
        }
        val poisoned = mutableListOf<TerminalEffect>()
        val terminate = synchronized(lock) {
            when (recovery) {
                AndroidBoundedAsyncRecoveryResult.Rotated -> {
                    laneRotationCount += 1L
                    state = if (plan.resumeSealed || sealRequested) {
                        AndroidControlV1ReplyOwnerState.Sealed
                    } else {
                        AndroidControlV1ReplyOwnerState.Open
                    }
                }
                AndroidBoundedAsyncRecoveryResult.Exhausted,
                AndroidBoundedAsyncRecoveryResult.NotRunning,
                null,
                -> {
                    laneExhaustionCount += 1L
                    state = AndroidControlV1ReplyOwnerState.Poisoned
                    tasks.values.toList().forEach { queued ->
                        terminalizeLocked(
                            queued,
                            AndroidControlV1ReplyTerminalKind.OwnerPoisonedBeforeStart,
                            "control.v1 reply was fenced after supervision exhaustion",
                        )?.let(poisoned::add)
                    }
                }
            }
            state == AndroidControlV1ReplyOwnerState.Poisoned ||
                (state == AndroidControlV1ReplyOwnerState.Sealed && tasks.isEmpty())
        }
        applyTerminalEffect(plan.effect)
        poisoned.forEach(::applyTerminalEffect)
        if (terminate) shutdownResources()
    }

    private fun poisonBeforeCallback(
        task: ReplyTask,
        kind: AndroidControlV1ReplyTerminalKind,
        detail: String,
    ) {
        val effects = synchronized(lock) {
            state = AndroidControlV1ReplyOwnerState.Poisoned
            val primary = terminalizeLocked(task, kind, detail)
            val pending = tasks.values.toList().mapNotNull { queued ->
                terminalizeLocked(
                    queued,
                    AndroidControlV1ReplyTerminalKind.OwnerPoisonedBeforeStart,
                    "control.v1 reply was fenced because supervision became unavailable",
                )
            }
            listOfNotNull(primary) + pending
        }
        effects.forEach(::applyTerminalEffect)
        shutdownResources()
    }

    private fun onSynchronousExecution(task: ReplyTask) {
        val effect = synchronized(lock) {
            rejectedCount += 1L
            terminalizeLocked(
                task,
                AndroidControlV1ReplyTerminalKind.RejectedSynchronousExecution,
                "control.v1 reply execution ran synchronously on its admission caller",
            )
        }
        effect?.let(::applyTerminalEffect)
    }

    private fun onDroppedBeforeRun(task: ReplyTask) {
        val effect = synchronized(lock) {
            terminalizeLocked(
                task,
                AndroidControlV1ReplyTerminalKind.ExecutionLaneDroppedBeforeStart,
                "control.v1 reply execution lane dropped the exact pending ticket",
            )
        }
        task.bootstrap.countDown()
        effect?.let(::applyTerminalEffect)
        maybeShutdownSealed()
    }

    private fun taskRun(task: ReplyTask) {
        if (Thread.currentThread() === task.submissionThread && !task.submissionReturned.get()) {
            onSynchronousExecution(task)
            return
        }
        var interrupted = false
        while (true) {
            try {
                task.bootstrap.await()
                break
            } catch (_: InterruptedException) {
                interrupted = true
                if (task.terminal != null) {
                    if (interrupted) Thread.currentThread().interrupt()
                    execution.taskFinished(task)
                    return
                }
            }
        }
        if (interrupted) Thread.currentThread().interrupt()
        if (!start(task)) {
            synchronized(lock) {
                task.runActive = false
                task.runThread = null
                if (running === task) running = null
            }
            execution.taskFinished(task)
            maybeShutdownSealed()
            return
        }
        var failure: Throwable? = null
        try {
            task.deliverOwned()
        } catch (caught: Throwable) {
            failure = caught
        } finally {
            complete(task, failure)
            synchronized(lock) {
                task.runActive = false
                task.runThread = null
                if (running === task) running = null
            }
            execution.taskFinished(task)
            maybeShutdownSealed()
        }
    }

    private fun terminalizeLocked(
        task: ReplyTask,
        kind: AndroidControlV1ReplyTerminalKind,
        detail: String,
        cause: Throwable? = null,
    ): TerminalEffect? {
        if (task.terminal != null || tasks.remove(task.ticket) !== task) return null
        if (running === task) running = null
        val terminal = AndroidControlV1ReplyTerminal(
            ticket = task.ticket,
            kind = kind,
            phase = task.phase,
            detail = detail,
            cause = cause,
        )
        task.terminal = terminal
        lastTerminal = terminal
        return TerminalEffect(
            task = task,
            terminal = terminal,
            phase = task.phase,
            deadlines = listOfNotNull(task.startDeadline, task.runningDeadline),
        ).also {
            task.startDeadline = null
            task.runningDeadline = null
        }
    }

    private fun applyTerminalEffect(effect: TerminalEffect) {
        effect.deadlines.forEach(::cancelDeadline)
        effect.task.discardOwnedBeforeDelivery()
    }

    private fun recordLateCompletionLocked(task: ReplyTask, failure: Throwable?) {
        lateCompletionCount += 1L
        lastLateCompletion = AndroidControlV1ReplyTerminal(
            ticket = task.ticket,
            kind = if (failure == null) {
                AndroidControlV1ReplyTerminalKind.Delivered
            } else {
                AndroidControlV1ReplyTerminalKind.CallbackFailed
            },
            phase = AndroidControlV1ReplyPhase.Running,
            detail = "late control.v1 reply completion was fenced by its exact ticket",
            cause = failure,
        )
    }

    private fun maybeShutdownSealed() {
        val terminate = synchronized(lock) {
            state == AndroidControlV1ReplyOwnerState.Sealed && tasks.isEmpty()
        }
        if (terminate) shutdownResources()
    }

    private fun shutdownResources() {
        if (!resourcesShutdown.compareAndSet(false, true)) return
        runCatching { execution.shutdownNow() }
            .getOrDefault(emptyList())
            .forEach { dropped ->
                runCatching { (dropped as? AndroidBoundedAsyncTask)?.cancelBeforeRun() }
            }
        runCatching { deadlines.shutdownNow() }
        resourcesShutdownLatch.countDown()
    }

    private fun scheduleDeadline(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle? = try {
        deadlines.schedule(delayMs, action)
    } catch (_: Throwable) {
        null
    }

    private fun cancelDeadline(handle: AndroidBoundedDeadlineHandle) {
        val settled = runCatching {
            handle.cancelAndAwait(DEADLINE_CANCELLATION_TIMEOUT_MS)
        }.getOrDefault(false)
        if (!settled) synchronized(lock) { deadlineCancellationFailureCount += 1L }
    }

    private fun remainingUntil(deadlineElapsedMs: Long): Long =
        (deadlineElapsedMs - elapsedMs().coerceAtLeast(0L)).coerceAtLeast(0L)

    private fun remainingMillis(deadlineNanos: Long): Long {
        val remaining = deadlineNanos - System.nanoTime()
        if (remaining <= 0L) return 0L
        return TimeUnit.NANOSECONDS.toMillis(remaining).coerceAtLeast(1L)
    }

    private fun discardSafely(action: AndroidControlV1ReplyAction) {
        runCatching { action.discardBeforeDelivery() }
    }

    private class ReplyTask(
        private val owner: AndroidControlV1ReplyOwner,
        val ticket: AndroidControlV1ReplyTicket,
        private val action: AndroidControlV1ReplyAction,
        val admittedElapsedMs: Long,
        val startDeadlineElapsedMs: Long,
        val submissionThread: Thread,
    ) : AndroidBoundedAsyncTask {
        val bootstrap = CountDownLatch(1)
        val submissionReturned = AtomicBoolean(false)
        private val payloadClaimed = AtomicBoolean(false)
        var phase = AndroidControlV1ReplyPhase.Pending
        var terminal: AndroidControlV1ReplyTerminal? = null
        var startDeadline: AndroidBoundedDeadlineHandle? = null
        var runningDeadline: AndroidBoundedDeadlineHandle? = null
        @Volatile
        var lane: ThreadPoolExecutor? = null
        var runActive = false
        var runThread: Thread? = null

        override fun bindExecutionLane(lane: ThreadPoolExecutor) {
            this.lane = lane
        }

        override fun executionLane(): ThreadPoolExecutor? = lane

        override fun isPendingBeforeRun(): Boolean = synchronized(owner.lock) {
            phase == AndroidControlV1ReplyPhase.Pending && terminal == null
        }

        override fun isRunning(): Boolean = synchronized(owner.lock) { runActive }

        override fun cancelBeforeRun() = owner.onDroppedBeforeRun(this)

        override fun interruptIfRunning() {
            synchronized(owner.lock) { runThread }?.interrupt()
        }

        override fun run() = owner.taskRun(this)

        fun deliverOwned() {
            check(payloadClaimed.compareAndSet(false, true)) {
                "control.v1 reply payload ownership was already consumed"
            }
            action.deliver()
        }

        fun discardOwnedBeforeDelivery() {
            if (payloadClaimed.compareAndSet(false, true)) {
                owner.discardSafely(action)
            }
        }
    }

    private data class TerminalEffect(
        val task: ReplyTask,
        val terminal: AndroidControlV1ReplyTerminal,
        val phase: AndroidControlV1ReplyPhase,
        val deadlines: List<AndroidBoundedDeadlineHandle>,
    )

    private data class RecoveryPlan(
        val effect: TerminalEffect,
        val recoveryTask: ReplyTask,
        val runningTask: ReplyTask?,
        val resumeSealed: Boolean,
    )

    private companion object {
        const val DEFAULT_START_GRACE_MS = 500L
        const val DEFAULT_RUNNING_TIMEOUT_MS = 2_000L
        private const val SERIAL_HANDOFF_GRACE_MS = 100L
        private const val DEADLINE_CANCELLATION_TIMEOUT_MS = 100L
        private const val HARD_CAPACITY = 32
        private val ownerGenerations = AtomicLong(0L)

        fun nextOwnerGeneration(): Long {
            val generation = ownerGenerations.incrementAndGet()
            check(generation > 0L) { "control.v1 reply owner generation exhausted" }
            return generation
        }

        fun saturatedAdd(value: Long, increment: Long): Long =
            if (increment > 0L && value > Long.MAX_VALUE - increment) Long.MAX_VALUE else value + increment

        fun saturatedMultiply(value: Long, multiplier: Long): Long = when {
            value == 0L || multiplier == 0L -> 0L
            value > Long.MAX_VALUE / multiplier -> Long.MAX_VALUE
            else -> value * multiplier
        }
    }
}

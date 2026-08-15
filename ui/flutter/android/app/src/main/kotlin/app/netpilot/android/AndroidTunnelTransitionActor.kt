package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit

internal enum class AndroidTunnelTransitionOwnerState {
    Open,
    Poisoned,
    Closed,
}

internal enum class AndroidTunnelTransitionPhase {
    Pending,
    Running,
}

internal enum class AndroidTunnelTransitionTerminalKind {
    Succeeded,
    ActionFailed,
    StartTimedOut,
    TotalTimedOutBeforeStart,
    TotalTimedOutOutcomeUnknown,
    OwnerPoisonedBeforeStart,
    RejectedCapacity,
    RejectedDeadlineLane,
    RejectedExecutionLane,
    RejectedOwnerPoisoned,
    RejectedOwnerClosed,
    ClosedBeforeStart,
    ClosedOutcomeUnknown,
}

internal data class AndroidTunnelTransitionTicket(
    val ownerGeneration: Long,
    val taskID: Long,
)

internal data class AndroidTunnelTransitionTerminal(
    val ticket: AndroidTunnelTransitionTicket,
    val name: String,
    val kind: AndroidTunnelTransitionTerminalKind,
    val admittedElapsedMs: Long,
    val terminalElapsedMs: Long,
    val detail: String,
    val cause: Throwable? = null,
) {
    fun asFailure(): Throwable = cause ?: AndroidTunnelTransitionTerminalException(this)
}

internal class AndroidTunnelTransitionTerminalException(
    terminal: AndroidTunnelTransitionTerminal,
) : IllegalStateException(
    "tunnel transition '${terminal.name}' terminated as ${terminal.kind}: ${terminal.detail}",
)

internal data class AndroidTunnelTransitionTaskSnapshot(
    val ticket: AndroidTunnelTransitionTicket,
    val name: String,
    val phase: AndroidTunnelTransitionPhase,
    val admittedElapsedMs: Long,
    val startDeadlineElapsedMs: Long,
    val totalDeadlineElapsedMs: Long,
)

internal data class AndroidTunnelTransitionOwnerSnapshot(
    val state: AndroidTunnelTransitionOwnerState,
    val ownerGeneration: Long,
    val capacity: Int,
    val running: AndroidTunnelTransitionTaskSnapshot?,
    val pending: List<AndroidTunnelTransitionTaskSnapshot>,
    val lastTerminal: AndroidTunnelTransitionTerminal?,
    val poisonTerminal: AndroidTunnelTransitionTerminal?,
    val lastLateCompletion: AndroidTunnelTransitionTerminal?,
    val acceptedCount: Long,
    val rejectedCount: Long,
    val startTimeoutCount: Long,
    val totalTimeoutCount: Long,
    val actionFailureCount: Long,
    val lateCompletionCount: Long,
    val laneRotationCount: Long,
    val laneExhaustionCount: Long,
    val failureCallbackCount: Long,
    val failureCallbackErrorCount: Long,
)

internal interface AndroidTunnelTransitionExecutionPort {
    fun execute(task: AndroidBoundedAsyncTask)

    fun remove(task: AndroidBoundedAsyncTask): Boolean

    fun recoverAfterUnresponsiveTask(
        task: AndroidBoundedAsyncTask,
    ): AndroidBoundedAsyncRecoveryResult

    fun taskFinished(task: AndroidBoundedAsyncTask)

    fun shutdownNow(): List<Runnable>

    fun awaitTermination(timeoutMs: Long): Boolean
}

internal class AndroidTunnelTransitionBoundedExecutionPort(
    queueCapacity: Int,
) : AndroidTunnelTransitionExecutionPort {
    private val lane = AndroidBoundedReplaceableExecutionLane(
        threadName = "netpilot-tunnel-transitions",
        queueCapacity = queueCapacity,
        maxLiveRetiredLanes = 1,
    )

    override fun execute(task: AndroidBoundedAsyncTask) = lane.execute(task)

    override fun remove(task: AndroidBoundedAsyncTask): Boolean = lane.remove(task)

    override fun recoverAfterUnresponsiveTask(
        task: AndroidBoundedAsyncTask,
    ): AndroidBoundedAsyncRecoveryResult = lane.recoverAfterUnresponsiveTask(task)

    override fun taskFinished(task: AndroidBoundedAsyncTask) = lane.taskFinished(task)

    override fun shutdownNow(): List<Runnable> = lane.shutdownNow()

    override fun awaitTermination(timeoutMs: Long): Boolean = lane.awaitTermination(timeoutMs)
}

internal interface AndroidTunnelTransitionDeadlinePort {
    fun schedule(delayMs: Long, action: () -> Unit): AndroidBoundedDeadlineHandle?

    fun shutdownNow()

    fun awaitTermination(timeoutMs: Long): Boolean
}

internal class AndroidTunnelTransitionBoundedDeadlinePort(
    capacity: Int,
) : AndroidTunnelTransitionDeadlinePort {
    private val lane = AndroidBoundedDeadlineLane(
        name = "netpilot-tunnel-transition-deadlines",
        capacity = capacity,
    )

    override fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle? = lane.schedule(delayMs, action)

    override fun shutdownNow() = lane.shutdownNow()

    override fun awaitTermination(timeoutMs: Long): Boolean = lane.awaitTermination(timeoutMs)
}

/**
 * Process-level, bounded, strictly serial owner for every VPN runtime transition.
 *
 * Transition actions are never coalesced: equal names do not prove equal captured ownership or
 * side effects. Admission therefore either retains one exact FIFO task or rejects it before
 * returning. Once admitted, every before-start or execution failure is delivered through the
 * caller's exact [onAcceptedFailure] callback.
 *
 * A pending task's start deadline includes the full running budget of every predecessor plus a
 * bounded handoff margin. When the task actually starts, that admission estimate is discarded and
 * one fresh exact running deadline is installed before its action. Normal FIFO waiting therefore
 * cannot be confused with accepted-never-run, while no action inherits a longer queue-position
 * budget after it begins.
 *
 * A running total timeout is outcome-unknown. The owner permanently poisons its generation,
 * terminalizes every accepted pending task, and retires the occupied execution lane. It never
 * admits a replacement generation in the same process, so a late old-generation action cannot run
 * concurrently with, or publish into, a newer transition generation. Process restart is the only
 * recovery from this state.
 */
internal class AndroidTunnelTransitionActor(
    private val capacity: Int = DEFAULT_CAPACITY,
    private val startGraceMs: Long = DEFAULT_START_GRACE_MS,
    private val runningTimeoutMs: Long = DEFAULT_RUNNING_TIMEOUT_MS,
    private val elapsedMs: () -> Long = { TimeUnit.NANOSECONDS.toMillis(System.nanoTime()) },
    private val execution: AndroidTunnelTransitionExecutionPort =
        AndroidTunnelTransitionBoundedExecutionPort(capacity),
    private val deadlines: AndroidTunnelTransitionDeadlinePort =
        AndroidTunnelTransitionBoundedDeadlinePort(capacity * DEADLINES_PER_TASK),
    private val reportFailure: (AndroidTunnelTransitionTerminal) -> Unit = {},
) : AndroidTunnelTransitionDispatcher {
    private val admissionLock = Any()
    private val lock = Any()
    private var state = AndroidTunnelTransitionOwnerState.Open
    private var ownerGeneration = 1L
    private var nextTaskID = 0L
    private val tasks = linkedMapOf<AndroidTunnelTransitionTicket, Task>()
    private var running: Task? = null
    private var lastTerminal: AndroidTunnelTransitionTerminal? = null
    private var poisonTerminal: AndroidTunnelTransitionTerminal? = null
    private var lastLateCompletion: AndroidTunnelTransitionTerminal? = null
    private var acceptedCount = 0L
    private var rejectedCount = 0L
    private var startTimeoutCount = 0L
    private var totalTimeoutCount = 0L
    private var actionFailureCount = 0L
    private var lateCompletionCount = 0L
    private var laneRotationCount = 0L
    private var laneExhaustionCount = 0L
    private var failureCallbackCount = 0L
    private var failureCallbackErrorCount = 0L

    init {
        require(capacity in 1..HARD_CAPACITY) {
            "tunnel transition owner capacity is outside the bounded range"
        }
        require(startGraceMs > 0) { "tunnel transition start grace must be positive" }
        require(runningTimeoutMs > 0) { "tunnel transition running timeout must be positive" }
        require(capacity <= Int.MAX_VALUE / DEADLINES_PER_TASK) {
            "tunnel transition deadline capacity overflowed"
        }
    }

    override fun dispatch(
        name: String,
        onAcceptedFailure: (AndroidTunnelTransitionTerminal) -> Unit,
        action: () -> Unit,
    ): Boolean = synchronized(admissionLock) {
        require(name.isNotBlank()) { "tunnel transition name is required" }
        val task = synchronized(lock) {
            val rejection = when {
                state == AndroidTunnelTransitionOwnerState.Closed -> rejectedLocked(
                    name,
                    AndroidTunnelTransitionTerminalKind.RejectedOwnerClosed,
                    "tunnel transition owner is closed",
                )
                state == AndroidTunnelTransitionOwnerState.Poisoned -> rejectedLocked(
                    name,
                    AndroidTunnelTransitionTerminalKind.RejectedOwnerPoisoned,
                    "tunnel transition owner is poisoned; process restart is required",
                )
                tasks.size >= capacity -> rejectedLocked(
                    name,
                    AndroidTunnelTransitionTerminalKind.RejectedCapacity,
                    "tunnel transition owner capacity is exhausted",
                )
                else -> null
            }
            if (rejection != null) {
                rejectedCount += 1
                return@synchronized null to rejection
            }
            createTaskLocked(
                name = name,
                predecessorCount = tasks.size,
                onAcceptedFailure = onAcceptedFailure,
                action = action,
            ).also { accepted ->
                tasks[accepted.ticket] = accepted
            } to null
        }
        val accepted = task.first
        val rejected = task.second
        if (accepted == null) {
            checkNotNull(rejected)
            reportSafely(rejected)
            return@synchronized false
        }

        val startDeadline = scheduleDeadline(remainingUntil(accepted.startDeadlineElapsedMs)) {
            expireBeforeStart(accepted)
        }
        if (startDeadline == null) {
            rejectDuringBootstrap(
                accepted,
                AndroidTunnelTransitionTerminalKind.RejectedDeadlineLane,
                "tunnel transition start deadline lane rejected the task",
            )
            return@synchronized false
        }
        installStartDeadline(accepted, startDeadline)

        val submitted = try {
            execution.execute(accepted)
            true
        } catch (_: RejectedExecutionException) {
            false
        } catch (_: Throwable) {
            false
        }
        if (!submitted) {
            rejectDuringBootstrap(
                accepted,
                AndroidTunnelTransitionTerminalKind.RejectedExecutionLane,
                "tunnel transition execution lane rejected the task",
            )
            return@synchronized false
        }

        val effect = synchronized(lock) {
            accepted.admissionPublished = true
            acceptedCount += 1
            accepted.bootstrap.countDown()
            accepted.terminal?.let { terminal -> failureEffectLocked(accepted, terminal) }
        }
        effect?.let(::deliverFailure)
        true
    }

    override fun snapshot(): AndroidTunnelTransitionOwnerSnapshot = synchronized(lock) {
        AndroidTunnelTransitionOwnerSnapshot(
            state = state,
            ownerGeneration = ownerGeneration,
            capacity = capacity,
            running = running?.snapshot(),
            pending = tasks.values.filter { it.phase == AndroidTunnelTransitionPhase.Pending }
                .map(Task::snapshot),
            lastTerminal = lastTerminal,
            poisonTerminal = poisonTerminal,
            lastLateCompletion = lastLateCompletion,
            acceptedCount = acceptedCount,
            rejectedCount = rejectedCount,
            startTimeoutCount = startTimeoutCount,
            totalTimeoutCount = totalTimeoutCount,
            actionFailureCount = actionFailureCount,
            lateCompletionCount = lateCompletionCount,
            laneRotationCount = laneRotationCount,
            laneExhaustionCount = laneExhaustionCount,
            failureCallbackCount = failureCallbackCount,
            failureCallbackErrorCount = failureCallbackErrorCount,
        )
    }

    /** Test-only teardown; production owns the singleton until process death. */
    fun closeForTests(timeoutMs: Long = DEFAULT_CLOSE_TIMEOUT_MS): Boolean {
        require(timeoutMs >= 0) { "tunnel transition close timeout must not be negative" }
        val effects = synchronized(lock) {
            if (state == AndroidTunnelTransitionOwnerState.Closed) {
                emptyList()
            } else {
                state = AndroidTunnelTransitionOwnerState.Closed
                advanceGenerationLocked()
                tasks.values.toList().mapNotNull { task ->
                    terminalizeLocked(
                        task,
                        if (task.phase == AndroidTunnelTransitionPhase.Running) {
                            AndroidTunnelTransitionTerminalKind.ClosedOutcomeUnknown
                        } else {
                            AndroidTunnelTransitionTerminalKind.ClosedBeforeStart
                        },
                        "tunnel transition owner closed",
                    )
                }
            }
        }
        effects.forEach(::applyFailureEffect)
        val dropped = runCatching { execution.shutdownNow() }.getOrDefault(emptyList())
        dropped.forEach { droppedTask ->
            runCatching { (droppedTask as? AndroidBoundedAsyncTask)?.cancelBeforeRun() }
        }
        runCatching { deadlines.shutdownNow() }
        val started = System.nanoTime()
        val executionDone = runCatching { execution.awaitTermination(timeoutMs) }.getOrDefault(false)
        val elapsed = TimeUnit.NANOSECONDS.toMillis(
            (System.nanoTime() - started).coerceAtLeast(0),
        )
        val remaining = (timeoutMs - elapsed).coerceAtLeast(0)
        val deadlinesDone = runCatching { deadlines.awaitTermination(remaining) }.getOrDefault(false)
        return executionDone && deadlinesDone
    }

    private fun createTaskLocked(
        name: String,
        predecessorCount: Int,
        onAcceptedFailure: (AndroidTunnelTransitionTerminal) -> Unit,
        action: () -> Unit,
    ): Task {
        check(nextTaskID < Long.MAX_VALUE) { "tunnel transition task ID exhausted" }
        val admitted = elapsedMs()
        require(admitted >= 0) { "tunnel transition monotonic clock is invalid" }
        // Every predecessor owns at most one running budget. Queue position therefore extends the
        // start deadline without weakening the hard execution bound of this exact transition.
        val predecessorBudget = saturatedMultiply(
            predecessorCount.toLong(),
            saturatedAdd(runningTimeoutMs, SERIAL_HANDOFF_GRACE_MS),
        )
        val startDeadline = saturatedAdd(
            admitted,
            saturatedAdd(startGraceMs, predecessorBudget),
        )
        nextTaskID += 1
        return Task(
            owner = this,
            ticket = AndroidTunnelTransitionTicket(ownerGeneration, nextTaskID),
            name = name,
            admittedElapsedMs = admitted,
            startDeadlineElapsedMs = startDeadline,
            // Replaced by exact start + running budget immediately before action execution.
            totalDeadlineElapsedMs = saturatedAdd(startDeadline, runningTimeoutMs),
            onAcceptedFailure = onAcceptedFailure,
            action = action,
        )
    }

    private fun rejectedLocked(
        name: String,
        kind: AndroidTunnelTransitionTerminalKind,
        detail: String,
    ): AndroidTunnelTransitionTerminal {
        check(nextTaskID < Long.MAX_VALUE) { "tunnel transition task ID exhausted" }
        nextTaskID += 1
        val now = elapsedMs().coerceAtLeast(0)
        return AndroidTunnelTransitionTerminal(
            ticket = AndroidTunnelTransitionTicket(ownerGeneration, nextTaskID),
            name = name,
            kind = kind,
            admittedElapsedMs = now,
            terminalElapsedMs = now,
            detail = detail,
        ).also { lastTerminal = it }
    }

    private fun scheduleDeadline(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle? = try {
        deadlines.schedule(delayMs, action)
    } catch (_: Throwable) {
        null
    }

    private fun installTotalDeadline(task: Task, handle: AndroidBoundedDeadlineHandle) {
        val cancel = synchronized(lock) {
            if (task.terminal != null || tasks[task.ticket] !== task) {
                true
            } else {
                check(task.totalDeadline == null) { "tunnel transition total deadline duplicated" }
                task.totalDeadline = handle
                false
            }
        }
        if (cancel) safeCancelDeadline(handle)
    }

    private fun installStartDeadline(task: Task, handle: AndroidBoundedDeadlineHandle) {
        val cancel = synchronized(lock) {
            if (task.terminal != null || tasks[task.ticket] !== task) {
                true
            } else {
                check(task.startDeadline == null) { "tunnel transition start deadline duplicated" }
                task.startDeadline = handle
                false
            }
        }
        if (cancel) safeCancelDeadline(handle)
    }

    private fun rejectDuringBootstrap(
        task: Task,
        kind: AndroidTunnelTransitionTerminalKind,
        detail: String,
    ) {
        val effect = synchronized(lock) {
            rejectedCount += 1
            terminalizeLocked(task, kind, detail)
        }
        task.bootstrap.countDown()
        effect?.let { bootstrapFailure ->
            cancelDeadlines(bootstrapFailure.deadlines)
            reportSafely(bootstrapFailure.terminal)
        }
    }

    private fun start(task: Task): AndroidBoundedDeadlineHandle? = synchronized(lock) {
        if (
            state != AndroidTunnelTransitionOwnerState.Open ||
            tasks[task.ticket] !== task ||
            task.terminal != null ||
            task.phase != AndroidTunnelTransitionPhase.Pending ||
            running != null
        ) {
            null
        } else {
            task.phase = AndroidTunnelTransitionPhase.Running
            task.runActive = true
            task.runThread = Thread.currentThread()
            task.totalDeadlineElapsedMs = saturatedAdd(
                elapsedMs().coerceAtLeast(0),
                runningTimeoutMs,
            )
            running = task
            task.startDeadline.also { task.startDeadline = null }
        }
    }

    private fun completeSuccess(task: Task) {
        val outcome = synchronized(lock) {
            if (task.terminal != null || tasks[task.ticket] !== task) {
                recordLateCompletionLocked(task, AndroidTunnelTransitionTerminalKind.Succeeded, null)
                null
            } else {
                terminalizeLocked(
                    task,
                    AndroidTunnelTransitionTerminalKind.Succeeded,
                    "tunnel transition completed",
                )
            }
        }
        outcome?.let(::applyTerminalEffect)
    }

    private fun completeFailure(task: Task, failure: Throwable) {
        val outcome = synchronized(lock) {
            if (task.terminal != null || tasks[task.ticket] !== task) {
                recordLateCompletionLocked(
                    task,
                    AndroidTunnelTransitionTerminalKind.ActionFailed,
                    failure,
                )
                null
            } else {
                actionFailureCount += 1
                terminalizeLocked(
                    task,
                    AndroidTunnelTransitionTerminalKind.ActionFailed,
                    "tunnel transition action failed",
                    failure,
                )
            }
        }
        outcome?.let(::applyTerminalEffect)
    }

    private fun expireBeforeStart(task: Task) {
        val predecessor = synchronized(lock) {
            if (
                task.phase != AndroidTunnelTransitionPhase.Pending ||
                task.terminal != null ||
                tasks[task.ticket] !== task
            ) {
                return
            }
            running
        }
        if (predecessor != null) {
            // The queue-position budget already includes every predecessor's full running bound
            // plus a handoff margin. If a predecessor is still physical here, supervise that exact
            // running task first; then re-check this pending ticket against the resulting state.
            expireTotal(predecessor)
            expireBeforeStart(task)
            return
        }
        val effects = synchronized(lock) {
            if (
                task.phase != AndroidTunnelTransitionPhase.Pending ||
                task.terminal != null ||
                tasks[task.ticket] !== task
            ) {
                emptyList()
            } else {
                startTimeoutCount += 1
                state = AndroidTunnelTransitionOwnerState.Poisoned
                advanceGenerationLocked()
                val primary = terminalizeLocked(
                    task,
                    AndroidTunnelTransitionTerminalKind.StartTimedOut,
                    "accepted tunnel transition did not start; owner poisoned until process restart",
                )
                poisonTerminal = primary?.terminal
                val pending = tasks.values.toList().mapNotNull { queued ->
                    terminalizeLocked(
                        queued,
                        AndroidTunnelTransitionTerminalKind.OwnerPoisonedBeforeStart,
                        "accepted tunnel transition was fenced by a never-started predecessor",
                    )
                }
                listOfNotNull(primary) + pending
            }
        }
        effects.forEach { effect -> runCatching { execution.remove(effect.task) } }
        effects.forEach(::applyFailureEffect)
    }

    private fun expireTotal(task: Task) {
        val effects = synchronized(lock) {
            if (task.terminal != null || tasks[task.ticket] !== task) {
                emptyList()
            } else if (task.phase == AndroidTunnelTransitionPhase.Pending) {
                totalTimeoutCount += 1
                listOfNotNull(
                    terminalizeLocked(
                        task,
                        AndroidTunnelTransitionTerminalKind.TotalTimedOutBeforeStart,
                        "accepted tunnel transition exhausted its total deadline before start",
                    ),
                )
            } else {
                totalTimeoutCount += 1
                state = AndroidTunnelTransitionOwnerState.Poisoned
                advanceGenerationLocked()
                val primary = terminalizeLocked(
                    task,
                    AndroidTunnelTransitionTerminalKind.TotalTimedOutOutcomeUnknown,
                    "running tunnel transition timed out; owner poisoned until process restart",
                )
                poisonTerminal = primary?.terminal
                val pending = tasks.values.toList().mapNotNull { queued ->
                    terminalizeLocked(
                        queued,
                        AndroidTunnelTransitionTerminalKind.OwnerPoisonedBeforeStart,
                        "accepted tunnel transition was fenced by a timed-out predecessor",
                    )
                }
                listOfNotNull(primary) + pending
            }
        }
        if (effects.isEmpty()) return
        effects.filter { it.phase == AndroidTunnelTransitionPhase.Pending }.forEach { effect ->
            runCatching { execution.remove(effect.task) }
        }
        val runningEffect = effects.firstOrNull {
            it.phase == AndroidTunnelTransitionPhase.Running
        }
        if (runningEffect != null) {
            runningEffect.task.interruptIfRunning()
            when (
                runCatching {
                    execution.recoverAfterUnresponsiveTask(runningEffect.task)
                }.getOrNull()
            ) {
                AndroidBoundedAsyncRecoveryResult.Rotated -> synchronized(lock) {
                    laneRotationCount += 1
                }
                AndroidBoundedAsyncRecoveryResult.Exhausted, null -> synchronized(lock) {
                    laneExhaustionCount += 1
                }
                AndroidBoundedAsyncRecoveryResult.NotRunning -> Unit
            }
        }
        // A delivered fail-closed callback may inspect diagnostics or mutate lifecycle owners. It
        // must only run after the stuck physical lane has been interrupted and retired.
        effects.forEach(::applyFailureEffect)
    }

    private fun terminalizeLocked(
        task: Task,
        kind: AndroidTunnelTransitionTerminalKind,
        detail: String,
        cause: Throwable? = null,
    ): TerminalEffect? {
        if (task.terminal != null || tasks.remove(task.ticket) !== task) return null
        if (running === task) running = null
        val terminal = AndroidTunnelTransitionTerminal(
            ticket = task.ticket,
            name = task.name,
            kind = kind,
            admittedElapsedMs = task.admittedElapsedMs,
            terminalElapsedMs = elapsedMs().coerceAtLeast(0),
            detail = detail,
            cause = cause,
        )
        task.terminal = terminal
        lastTerminal = terminal
        val effect = TerminalEffect(
            task = task,
            terminal = terminal,
            phase = task.phase,
            deadlines = listOfNotNull(task.startDeadline, task.totalDeadline),
        )
        task.startDeadline = null
        task.totalDeadline = null
        return effect
    }

    private fun applyTerminalEffect(effect: TerminalEffect) {
        if (effect.terminal.kind == AndroidTunnelTransitionTerminalKind.Succeeded) {
            cancelDeadlines(effect.deadlines)
        } else {
            applyFailureEffect(effect)
        }
    }

    private fun applyFailureEffect(effect: TerminalEffect) {
        cancelDeadlines(effect.deadlines)
        reportSafely(effect.terminal)
        val callback = synchronized(lock) {
            failureEffectLocked(effect.task, effect.terminal)
        } ?: return
        deliverFailure(callback)
    }

    private fun deliverFailure(callback: FailureEffect) {
        try {
            callback.task.onAcceptedFailure(callback.terminal)
            synchronized(lock) { failureCallbackCount += 1 }
        } catch (failure: Throwable) {
            synchronized(lock) { failureCallbackErrorCount += 1 }
            reportSafely(
                callback.terminal.copy(
                    detail = callback.terminal.detail + "; accepted-failure callback failed",
                    cause = failure,
                ),
            )
        }
    }

    private fun failureEffectLocked(
        task: Task,
        terminal: AndroidTunnelTransitionTerminal,
    ): FailureEffect? {
        if (
            !task.admissionPublished ||
            task.failureDelivered ||
            terminal.kind == AndroidTunnelTransitionTerminalKind.Succeeded
        ) {
            return null
        }
        task.failureDelivered = true
        return FailureEffect(task, terminal)
    }

    private fun recordLateCompletionLocked(
        task: Task,
        kind: AndroidTunnelTransitionTerminalKind,
        cause: Throwable?,
    ) {
        lateCompletionCount += 1
        lastLateCompletion = AndroidTunnelTransitionTerminal(
            ticket = task.ticket,
            name = task.name,
            kind = kind,
            admittedElapsedMs = task.admittedElapsedMs,
            terminalElapsedMs = elapsedMs().coerceAtLeast(0),
            detail = "late completion was fenced after transition terminalization",
            cause = cause,
        )
    }

    private fun cancelDeadlines(handles: List<AndroidBoundedDeadlineHandle>) {
        handles.forEach(::safeCancelDeadline)
    }

    private fun safeCancelDeadline(handle: AndroidBoundedDeadlineHandle) {
        runCatching { handle.cancelAndAwait(DEADLINE_CANCELLATION_TIMEOUT_MS) }
    }

    private fun reportSafely(terminal: AndroidTunnelTransitionTerminal) {
        runCatching { reportFailure(terminal) }
    }

    private fun advanceGenerationLocked() {
        check(ownerGeneration < Long.MAX_VALUE) { "tunnel transition owner generation exhausted" }
        ownerGeneration += 1
    }

    private fun taskRun(task: Task) {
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
        val startDeadline = start(task)
        if (startDeadline == null) {
            execution.taskFinished(task)
            return
        }
        safeCancelDeadline(startDeadline)
        val totalDeadline = scheduleDeadline(remainingUntil(task.totalDeadlineElapsedMs)) {
            expireTotal(task)
        }
        if (totalDeadline == null) {
            val effect = synchronized(lock) {
                rejectedCount += 1
                terminalizeLocked(
                    task,
                    AndroidTunnelTransitionTerminalKind.RejectedDeadlineLane,
                    "accepted tunnel transition could not install its running deadline",
                )
            }
            effect?.let(::applyFailureEffect)
            synchronized(lock) {
                task.runActive = false
                task.runThread = null
            }
            execution.taskFinished(task)
            return
        }
        installTotalDeadline(task, totalDeadline)
        val mayExecute = synchronized(lock) {
            task.terminal == null &&
                tasks[task.ticket] === task &&
                state == AndroidTunnelTransitionOwnerState.Open
        }
        if (!mayExecute) {
            synchronized(lock) {
                task.runActive = false
                task.runThread = null
            }
            execution.taskFinished(task)
            return
        }
        try {
            task.action()
            completeSuccess(task)
        } catch (failure: Throwable) {
            completeFailure(task, failure)
        } finally {
            synchronized(lock) {
                task.runActive = false
                task.runThread = null
            }
            execution.taskFinished(task)
        }
    }

    private fun taskCancelledBeforeRun(task: Task) {
        val effect = synchronized(lock) {
            if (task.terminal != null || tasks[task.ticket] !== task) {
                null
            } else {
                terminalizeLocked(
                    task,
                    AndroidTunnelTransitionTerminalKind.OwnerPoisonedBeforeStart,
                    "tunnel transition execution lane discarded an accepted pending task",
                )
            }
        }
        effect?.let(::applyFailureEffect)
        task.bootstrap.countDown()
    }

    private fun saturatedAdd(left: Long, right: Long): Long =
        if (left > Long.MAX_VALUE - right) Long.MAX_VALUE else left + right

    private fun saturatedMultiply(left: Long, right: Long): Long = when {
        left == 0L || right == 0L -> 0L
        left > Long.MAX_VALUE / right -> Long.MAX_VALUE
        else -> left * right
    }

    private fun remainingUntil(deadlineElapsedMs: Long): Long =
        (deadlineElapsedMs - elapsedMs().coerceAtLeast(0)).coerceAtLeast(0)

    private class Task(
        private val owner: AndroidTunnelTransitionActor,
        val ticket: AndroidTunnelTransitionTicket,
        val name: String,
        val admittedElapsedMs: Long,
        val startDeadlineElapsedMs: Long,
        var totalDeadlineElapsedMs: Long,
        val onAcceptedFailure: (AndroidTunnelTransitionTerminal) -> Unit,
        val action: () -> Unit,
    ) : AndroidBoundedAsyncTask {
        val bootstrap = CountDownLatch(1)
        var phase = AndroidTunnelTransitionPhase.Pending
        var terminal: AndroidTunnelTransitionTerminal? = null
        var admissionPublished = false
        var failureDelivered = false
        var startDeadline: AndroidBoundedDeadlineHandle? = null
        var totalDeadline: AndroidBoundedDeadlineHandle? = null
        var lane: ThreadPoolExecutor? = null
        var runActive = false
        var runThread: Thread? = null

        override fun bindExecutionLane(lane: ThreadPoolExecutor) {
            this.lane = lane
        }

        override fun executionLane(): ThreadPoolExecutor? = lane

        override fun isPendingBeforeRun(): Boolean = synchronized(owner.lock) {
            phase == AndroidTunnelTransitionPhase.Pending && terminal == null
        }

        override fun isRunning(): Boolean = synchronized(owner.lock) {
            runActive
        }

        override fun cancelBeforeRun() = owner.taskCancelledBeforeRun(this)

        override fun interruptIfRunning() {
            synchronized(owner.lock) { runThread }?.interrupt()
        }

        override fun run() = owner.taskRun(this)

        fun snapshot() = AndroidTunnelTransitionTaskSnapshot(
            ticket = ticket,
            name = name,
            phase = phase,
            admittedElapsedMs = admittedElapsedMs,
            startDeadlineElapsedMs = startDeadlineElapsedMs,
            totalDeadlineElapsedMs = totalDeadlineElapsedMs,
        )
    }

    private data class TerminalEffect(
        val task: Task,
        val terminal: AndroidTunnelTransitionTerminal,
        val phase: AndroidTunnelTransitionPhase,
        val deadlines: List<AndroidBoundedDeadlineHandle>,
    )

    private data class FailureEffect(
        val task: Task,
        val terminal: AndroidTunnelTransitionTerminal,
    )

    companion object {
        const val DEFAULT_CAPACITY = 16
        const val HARD_CAPACITY = 64
        const val DEFAULT_START_GRACE_MS = 5_000L
        // Covers a complete physical-underlay bootstrap followed by bounded provider/native
        // startup. It is still a hard outcome-unknown deadline, not an automatic retry loop.
        const val DEFAULT_RUNNING_TIMEOUT_MS = 120_000L
        const val DEFAULT_CLOSE_TIMEOUT_MS = 2_000L
        private const val SERIAL_HANDOFF_GRACE_MS = 250L
        private const val DEADLINES_PER_TASK = 2
        private const val DEADLINE_CANCELLATION_TIMEOUT_MS = 100L
    }
}

internal interface AndroidTunnelTransitionDispatcher {
    fun dispatch(
        name: String,
        onAcceptedFailure: (AndroidTunnelTransitionTerminal) -> Unit,
        action: () -> Unit,
    ): Boolean

    fun snapshot(): AndroidTunnelTransitionOwnerSnapshot
}

/** Process singleton. A poisoned transition generation can only recover through process restart. */
internal object AndroidNetpilotTunnelTransitions : AndroidTunnelTransitionDispatcher by
    AndroidTunnelTransitionActor(
        reportFailure = { terminal ->
            val cause = terminal.cause
            val message = "tunnel transition ${terminal.kind.name}: ${terminal.name}; " +
                terminal.detail
            when (terminal.kind) {
                AndroidTunnelTransitionTerminalKind.StartTimedOut,
                AndroidTunnelTransitionTerminalKind.TotalTimedOutOutcomeUnknown,
                -> AndroidNetpilotTunnelNativeWorker.markRestartRequired(message)
                else -> Unit
            }
            if (cause == null) {
                NetpilotLog.e("TunnelTransitions", message)
            } else {
                NetpilotLog.e("TunnelTransitions", message, cause)
            }
        },
    )

package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong

internal enum class AndroidActivityAsyncOwnerState {
    Open,
    Poisoned,
    Closed,
}

internal enum class AndroidActivityAsyncTaskPhase {
    Pending,
    Running,
}

internal enum class AndroidActivityAsyncTerminalKind {
    Succeeded,
    ActionFailed,
    StartDeadlineExceeded,
    RunningDeadlineExceededOutcomeUnknown,
    RunningDeadlineUnavailableBeforeAction,
    RejectedCapacity,
    RejectedDeadlineLane,
    RejectedExecutionLane,
    RejectedSynchronousExecution,
    RejectedOwnerPoisoned,
    RejectedOwnerClosed,
    ClosedBeforeStart,
    ClosedOutcomeUnknown,
}

/** Exact identity shared by Activity lifecycle and UI telemetry background claims. */
internal data class AndroidActivityAsyncTicket(
    val ownerGeneration: Long,
    val claimID: Long,
    val subjectGeneration: Long,
) {
    init {
        require(ownerGeneration > 0L && claimID > 0L && subjectGeneration > 0L) {
            "Activity async ticket components must be positive"
        }
    }
}

internal data class AndroidActivityAsyncTerminal(
    val ticket: AndroidActivityAsyncTicket,
    val name: String,
    val kind: AndroidActivityAsyncTerminalKind,
    val phase: AndroidActivityAsyncTaskPhase,
    val admittedElapsedMs: Long,
    val terminalElapsedMs: Long,
    val detail: String,
    val cause: Throwable? = null,
)

internal sealed interface AndroidActivityAsyncAdmission {
    data class Accepted(val ticket: AndroidActivityAsyncTicket) : AndroidActivityAsyncAdmission

    data class Rejected(val terminal: AndroidActivityAsyncTerminal) : AndroidActivityAsyncAdmission
}

internal data class AndroidActivityAsyncTaskSnapshot(
    val ticket: AndroidActivityAsyncTicket,
    val name: String,
    val phase: AndroidActivityAsyncTaskPhase,
    val admittedElapsedMs: Long,
)

internal data class AndroidActivityAsyncOwnerSnapshot(
    val state: AndroidActivityAsyncOwnerState,
    val ownerGeneration: Long,
    val active: AndroidActivityAsyncTaskSnapshot?,
    val lastTerminal: AndroidActivityAsyncTerminal?,
    val lastLateCompletion: AndroidActivityAsyncTerminal?,
    val acceptedCount: Long,
    val rejectedCount: Long,
    val startTimeoutCount: Long,
    val runningTimeoutCount: Long,
    val lateCompletionCount: Long,
    val laneRotationCount: Long,
    val laneExhaustionCount: Long,
    val terminalCallbackErrorCount: Long,
)

internal interface AndroidActivityAsyncExecutionPort {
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

internal class AndroidActivityAsyncBoundedExecutionPort(
    threadName: String,
    private val lane: AndroidBoundedReplaceableExecutionLane =
        AndroidBoundedReplaceableExecutionLane(
            threadName = threadName,
            queueCapacity = 1,
            maxLiveRetiredLanes = 1,
        ),
) : AndroidActivityAsyncExecutionPort {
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

internal interface AndroidActivityAsyncDeadlinePort {
    fun schedule(delayMs: Long, action: () -> Unit): AndroidBoundedDeadlineHandle?

    fun shutdownNow()

    fun awaitTermination(timeoutMs: Long): Boolean
}

internal class AndroidActivityAsyncBoundedDeadlinePort(
    threadName: String,
    capacity: Int,
    private val lane: AndroidBoundedDeadlineLane = AndroidBoundedDeadlineLane(
        name = threadName,
        capacity = capacity,
    ),
) : AndroidActivityAsyncDeadlinePort {
    override fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle? = lane.schedule(delayMs, action)

    override fun shutdownNow() = lane.shutdownNow()

    override fun awaitTermination(timeoutMs: Long): Boolean = lane.awaitTermination(timeoutMs)
}

/**
 * Activity-scoped owner for one exact blocking delegate call at a time.
 *
 * Admission is not completion. Every accepted claim receives a start deadline before submission
 * and a fresh running deadline before its delegate is invoked. A never-started task retires its
 * suspect lane. A running timeout is outcome-unknown, interrupts and retires that lane, and fences
 * any late completion by the exact owner/subject/claim ticket. One live retired lane is tolerated;
 * exhaustion poisons the owner so a permanently blocking provider cannot leak workers forever.
 */
internal class AndroidActivityAsyncOwner(
    private val ownerName: String,
    private val startTimeoutMs: Long,
    private val runningTimeoutMs: Long,
    private val elapsedMs: () -> Long = {
        TimeUnit.NANOSECONDS.toMillis(System.nanoTime())
    },
    private val execution: AndroidActivityAsyncExecutionPort =
        AndroidActivityAsyncBoundedExecutionPort("$ownerName-worker"),
    private val deadlines: AndroidActivityAsyncDeadlinePort =
        AndroidActivityAsyncBoundedDeadlinePort(
            threadName = "$ownerName-deadlines",
            capacity = DEFAULT_DEADLINE_CAPACITY,
        ),
    ownerGeneration: Long = nextOwnerGeneration(),
) : AutoCloseable {
    private val admissionLock = Any()
    private val lock = Any()
    private val executingOnOwnerLane = ThreadLocal<Boolean>()
    private val ownerGeneration = ownerGeneration.also {
        require(it > 0L) { "Activity async owner generation must be positive" }
    }
    private var state = AndroidActivityAsyncOwnerState.Open
    private var nextClaimID = 0L
    private var active: Task? = null
    private var lastTerminal: AndroidActivityAsyncTerminal? = null
    private var lastLateCompletion: AndroidActivityAsyncTerminal? = null
    private var acceptedCount = 0L
    private var rejectedCount = 0L
    private var startTimeoutCount = 0L
    private var runningTimeoutCount = 0L
    private var lateCompletionCount = 0L
    private var laneRotationCount = 0L
    private var laneExhaustionCount = 0L
    private var terminalCallbackErrorCount = 0L

    init {
        require(ownerName.isNotBlank()) { "Activity async owner name is required" }
        require(startTimeoutMs > 0L) { "Activity async start timeout must be positive" }
        require(runningTimeoutMs > 0L) { "Activity async running timeout must be positive" }
    }

    fun admit(
        subjectGeneration: Long,
        name: String,
        onTerminal: (AndroidActivityAsyncTerminal) -> Unit,
        action: (AndroidActivityAsyncTicket) -> Unit,
    ): AndroidActivityAsyncAdmission = synchronized(admissionLock) {
        require(subjectGeneration > 0L) { "Activity async subject generation must be positive" }
        require(name.isNotBlank()) { "Activity async claim name is required" }
        val task = synchronized(lock) {
            when (state) {
                AndroidActivityAsyncOwnerState.Closed -> return@synchronized rejectedLocked(
                    subjectGeneration,
                    name,
                    AndroidActivityAsyncTerminalKind.RejectedOwnerClosed,
                    "Activity async owner is closed",
                )
                AndroidActivityAsyncOwnerState.Poisoned -> return@synchronized rejectedLocked(
                    subjectGeneration,
                    name,
                    AndroidActivityAsyncTerminalKind.RejectedOwnerPoisoned,
                    "Activity async owner is poisoned",
                )
                AndroidActivityAsyncOwnerState.Open -> Unit
            }
            if (active != null) {
                return@synchronized rejectedLocked(
                    subjectGeneration,
                    name,
                    AndroidActivityAsyncTerminalKind.RejectedCapacity,
                    "Activity async owner already has an exact active claim",
                )
            }
            check(nextClaimID < Long.MAX_VALUE) { "Activity async claim ID exhausted" }
            nextClaimID += 1L
            Task(
                owner = this,
                ticket = AndroidActivityAsyncTicket(
                    ownerGeneration = ownerGeneration,
                    claimID = nextClaimID,
                    subjectGeneration = subjectGeneration,
                ),
                name = name,
                admittedElapsedMs = elapsedMs().coerceAtLeast(0L),
                onTerminal = onTerminal,
                action = action,
                submissionThread = Thread.currentThread(),
            ).also { active = it }
        }
        if (task is AndroidActivityAsyncAdmission.Rejected) {
            return@synchronized task
        }
        task as Task

        val startDeadline = scheduleDeadline(startTimeoutMs) { expireBeforeStart(task) }
        if (startDeadline == null) {
            return@synchronized rejectDuringBootstrap(
                task,
                AndroidActivityAsyncTerminalKind.RejectedDeadlineLane,
                "Activity async start deadline was rejected",
            )
        }
        if (!installStartDeadline(task, startDeadline)) {
            safeCancel(startDeadline)
            return@synchronized AndroidActivityAsyncAdmission.Rejected(
                checkNotNull(task.terminal),
            )
        }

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
            task.bootstrap.countDown()
            return@synchronized rejectDuringBootstrap(
                task,
                AndroidActivityAsyncTerminalKind.RejectedExecutionLane,
                "Activity async execution lane rejected the exact claim",
            )
        }

        val terminal = synchronized(lock) {
            task.admissionPublished = true
            acceptedCount += 1L
            task.terminal
        }
        task.bootstrap.countDown()
        terminal?.let { deliverTerminal(task, it) }
        AndroidActivityAsyncAdmission.Accepted(task.ticket)
    }

    /** Bounded wake-up path used only for exact lifecycle retry tokens. */
    fun scheduleWake(delayMs: Long, action: () -> Unit): Boolean {
        if (delayMs < 0L || synchronized(lock) { state != AndroidActivityAsyncOwnerState.Open }) {
            return false
        }
        return scheduleDeadline(delayMs, action) != null
    }

    fun snapshot(): AndroidActivityAsyncOwnerSnapshot = synchronized(lock) {
        AndroidActivityAsyncOwnerSnapshot(
            state = state,
            ownerGeneration = ownerGeneration,
            active = active?.snapshot(),
            lastTerminal = lastTerminal,
            lastLateCompletion = lastLateCompletion,
            acceptedCount = acceptedCount,
            rejectedCount = rejectedCount,
            startTimeoutCount = startTimeoutCount,
            runningTimeoutCount = runningTimeoutCount,
            lateCompletionCount = lateCompletionCount,
            laneRotationCount = laneRotationCount,
            laneExhaustionCount = laneExhaustionCount,
            terminalCallbackErrorCount = terminalCallbackErrorCount,
        )
    }

    override fun close() {
        val effect = synchronized(lock) {
            if (state == AndroidActivityAsyncOwnerState.Closed) return
            state = AndroidActivityAsyncOwnerState.Closed
            active?.let { task ->
                terminalizeLocked(
                    task,
                    if (task.phase == AndroidActivityAsyncTaskPhase.Running) {
                        AndroidActivityAsyncTerminalKind.ClosedOutcomeUnknown
                    } else {
                        AndroidActivityAsyncTerminalKind.ClosedBeforeStart
                    },
                    "Activity async owner closed before authoritative completion",
                )
            }
        }
        effect?.let { terminalEffect ->
            if (terminalEffect.phase == AndroidActivityAsyncTaskPhase.Running) {
                terminalEffect.task.interruptIfRunning()
            } else {
                runCatching { execution.remove(terminalEffect.task) }
                terminalEffect.task.cancelBeforeRun()
            }
            applyTerminalEffect(terminalEffect)
        }
        runCatching { execution.shutdownNow() }.getOrDefault(emptyList()).forEach { dropped ->
            runCatching { (dropped as? AndroidBoundedAsyncTask)?.cancelBeforeRun() }
        }
        runCatching { deadlines.shutdownNow() }
        if (executingOnOwnerLane.get() == true) {
            // The terminal callback may close its Activity owner from the owned worker. Waiting
            // for that same executor here would self-block until the timeout; the Runnable's
            // finally path will finish retirement immediately after the callback returns.
            return
        }
        val startedAt = System.nanoTime()
        runCatching { execution.awaitTermination(CLOSE_TIMEOUT_MS) }
        val elapsed = TimeUnit.NANOSECONDS.toMillis(
            (System.nanoTime() - startedAt).coerceAtLeast(0L),
        )
        runCatching { deadlines.awaitTermination((CLOSE_TIMEOUT_MS - elapsed).coerceAtLeast(0L)) }
    }

    private fun start(task: Task): AndroidBoundedDeadlineHandle? {
        val startDeadline = synchronized(lock) {
            if (
                state != AndroidActivityAsyncOwnerState.Open ||
                active !== task ||
                task.terminal != null ||
                task.phase != AndroidActivityAsyncTaskPhase.Pending
            ) {
                return null
            }
            task.phase = AndroidActivityAsyncTaskPhase.Running
            task.runActive = true
            task.runThread = Thread.currentThread()
            task.startDeadline.also { task.startDeadline = null }
        }
        startDeadline?.let(::safeCancel)
        val runningDeadline = scheduleDeadline(runningTimeoutMs) { expireRunning(task) }
        if (runningDeadline == null) {
            val effect = synchronized(lock) {
                terminalizeLocked(
                    task,
                    AndroidActivityAsyncTerminalKind.RunningDeadlineUnavailableBeforeAction,
                    "Activity async running deadline was unavailable before delegate invocation",
                )
            }
            effect?.let(::applyTerminalEffect)
            return null
        }
        val installed = synchronized(lock) {
            if (state == AndroidActivityAsyncOwnerState.Open && active === task && task.terminal == null) {
                task.runningDeadline = runningDeadline
                true
            } else {
                false
            }
        }
        if (!installed) {
            safeCancel(runningDeadline)
            return null
        }
        return runningDeadline
    }

    private fun complete(task: Task, failure: Throwable?) {
        val effect = synchronized(lock) {
            if (active !== task || task.terminal != null) {
                recordLateCompletionLocked(task, failure)
                null
            } else {
                terminalizeLocked(
                    task,
                    if (failure == null) {
                        AndroidActivityAsyncTerminalKind.Succeeded
                    } else {
                        AndroidActivityAsyncTerminalKind.ActionFailed
                    },
                    if (failure == null) {
                        "Activity async delegate completed"
                    } else {
                        "Activity async delegate failed"
                    },
                    failure,
                )
            }
        }
        effect?.let(::applyTerminalEffect)
    }

    private fun expireBeforeStart(task: Task) {
        val effect = synchronized(lock) {
            if (
                active !== task ||
                task.terminal != null ||
                task.phase != AndroidActivityAsyncTaskPhase.Pending
            ) {
                null
            } else {
                startTimeoutCount += 1L
                terminalizeLocked(
                    task,
                    AndroidActivityAsyncTerminalKind.StartDeadlineExceeded,
                    "Accepted Activity async claim never started",
                )
            }
        } ?: return
        runCatching { execution.remove(task) }
        val recovery = runCatching {
            execution.recoverAfterNeverStartedTask(task)
        }.getOrNull()
        recordRecovery(recovery)
        applyTerminalEffect(effect)
    }

    private fun expireRunning(task: Task) {
        val effect = synchronized(lock) {
            if (
                active !== task ||
                task.terminal != null ||
                task.phase != AndroidActivityAsyncTaskPhase.Running
            ) {
                null
            } else {
                runningTimeoutCount += 1L
                terminalizeLocked(
                    task,
                    AndroidActivityAsyncTerminalKind.RunningDeadlineExceededOutcomeUnknown,
                    "Running Activity async delegate exceeded its deadline; outcome is unknown",
                )
            }
        } ?: return
        task.interruptIfRunning()
        val recovery = runCatching {
            execution.recoverAfterUnresponsiveTask(task)
        }.getOrNull()
        recordRecovery(recovery)
        applyTerminalEffect(effect)
    }

    private fun recordRecovery(result: AndroidBoundedAsyncRecoveryResult?) = synchronized(lock) {
        when (result) {
            AndroidBoundedAsyncRecoveryResult.Rotated -> laneRotationCount += 1L
            AndroidBoundedAsyncRecoveryResult.Exhausted, null -> {
                laneExhaustionCount += 1L
                if (state == AndroidActivityAsyncOwnerState.Open) {
                    state = AndroidActivityAsyncOwnerState.Poisoned
                }
            }
            AndroidBoundedAsyncRecoveryResult.NotRunning -> Unit
        }
    }

    private fun onSynchronousExecution(task: Task) {
        val effect = synchronized(lock) {
            if (active !== task || task.terminal != null) {
                null
            } else {
                terminalizeLocked(
                    task,
                    AndroidActivityAsyncTerminalKind.RejectedSynchronousExecution,
                    "Activity async execution lane ran on the admission caller",
                )
            }
        }
        effect?.let(::applyTerminalEffect)
    }

    private fun onDroppedBeforeRun(task: Task) {
        val effect = synchronized(lock) {
            if (active !== task || task.terminal != null) {
                null
            } else {
                terminalizeLocked(
                    task,
                    AndroidActivityAsyncTerminalKind.ClosedBeforeStart,
                    "Activity async execution lane discarded the exact pending claim",
                )
            }
        }
        task.bootstrap.countDown()
        effect?.let(::applyTerminalEffect)
    }

    private fun taskRun(task: Task) {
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
        if (start(task) == null) {
            synchronized(lock) {
                task.runActive = false
                task.runThread = null
            }
            execution.taskFinished(task)
            return
        }
        val mayRun = synchronized(lock) {
            state == AndroidActivityAsyncOwnerState.Open && active === task && task.terminal == null
        }
        if (!mayRun) {
            synchronized(lock) {
                task.runActive = false
                task.runThread = null
            }
            execution.taskFinished(task)
            return
        }
        try {
            task.action(task.ticket)
            complete(task, null)
        } catch (failure: Throwable) {
            complete(task, failure)
        } finally {
            synchronized(lock) {
                task.runActive = false
                task.runThread = null
            }
            execution.taskFinished(task)
        }
    }

    private fun taskRunOwned(task: Task) {
        executingOnOwnerLane.set(true)
        try {
            taskRun(task)
        } finally {
            executingOnOwnerLane.remove()
        }
    }

    private fun installStartDeadline(
        task: Task,
        handle: AndroidBoundedDeadlineHandle,
    ): Boolean = synchronized(lock) {
        if (active !== task || task.terminal != null) {
            false
        } else {
            task.startDeadline = handle
            true
        }
    }

    private fun rejectDuringBootstrap(
        task: Task,
        kind: AndroidActivityAsyncTerminalKind,
        detail: String,
    ): AndroidActivityAsyncAdmission.Rejected {
        val effect = synchronized(lock) {
            rejectedCount += 1L
            terminalizeLocked(task, kind, detail)
        }
        task.bootstrap.countDown()
        effect?.let { terminalEffect ->
            cancelDeadlines(terminalEffect.deadlines)
        }
        return AndroidActivityAsyncAdmission.Rejected(
            effect?.terminal ?: checkNotNull(task.terminal),
        )
    }

    private fun rejectedLocked(
        subjectGeneration: Long,
        name: String,
        kind: AndroidActivityAsyncTerminalKind,
        detail: String,
    ): AndroidActivityAsyncAdmission.Rejected {
        check(nextClaimID < Long.MAX_VALUE) { "Activity async claim ID exhausted" }
        nextClaimID += 1L
        rejectedCount += 1L
        val now = elapsedMs().coerceAtLeast(0L)
        val terminal = AndroidActivityAsyncTerminal(
            ticket = AndroidActivityAsyncTicket(ownerGeneration, nextClaimID, subjectGeneration),
            name = name,
            kind = kind,
            phase = AndroidActivityAsyncTaskPhase.Pending,
            admittedElapsedMs = now,
            terminalElapsedMs = now,
            detail = detail,
        )
        lastTerminal = terminal
        return AndroidActivityAsyncAdmission.Rejected(terminal)
    }

    private fun terminalizeLocked(
        task: Task,
        kind: AndroidActivityAsyncTerminalKind,
        detail: String,
        cause: Throwable? = null,
    ): TerminalEffect? {
        if (active !== task || task.terminal != null) return null
        active = null
        val terminal = AndroidActivityAsyncTerminal(
            ticket = task.ticket,
            name = task.name,
            kind = kind,
            phase = task.phase,
            admittedElapsedMs = task.admittedElapsedMs,
            terminalElapsedMs = elapsedMs().coerceAtLeast(0L),
            detail = detail,
            cause = cause,
        )
        task.terminal = terminal
        lastTerminal = terminal
        val effect = TerminalEffect(
            task = task,
            terminal = terminal,
            phase = task.phase,
            deadlines = listOfNotNull(task.startDeadline, task.runningDeadline),
        )
        task.startDeadline = null
        task.runningDeadline = null
        return effect
    }

    private fun applyTerminalEffect(effect: TerminalEffect) {
        cancelDeadlines(effect.deadlines)
        deliverTerminal(effect.task, effect.terminal)
    }

    private fun deliverTerminal(task: Task, terminal: AndroidActivityAsyncTerminal) {
        val callback = synchronized(lock) {
            if (!task.admissionPublished || task.terminalDelivered) {
                null
            } else {
                task.terminalDelivered = true
                task.onTerminal
            }
        } ?: return
        try {
            callback(terminal)
        } catch (_: Throwable) {
            synchronized(lock) { terminalCallbackErrorCount += 1L }
        }
    }

    private fun recordLateCompletionLocked(task: Task, failure: Throwable?) {
        lateCompletionCount += 1L
        val now = elapsedMs().coerceAtLeast(0L)
        lastLateCompletion = AndroidActivityAsyncTerminal(
            ticket = task.ticket,
            name = task.name,
            kind = if (failure == null) {
                AndroidActivityAsyncTerminalKind.Succeeded
            } else {
                AndroidActivityAsyncTerminalKind.ActionFailed
            },
            phase = AndroidActivityAsyncTaskPhase.Running,
            admittedElapsedMs = task.admittedElapsedMs,
            terminalElapsedMs = now,
            detail = "Late Activity async delegate completion was fenced by its exact ticket",
            cause = failure,
        )
    }

    private fun scheduleDeadline(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle? = try {
        deadlines.schedule(delayMs, action)
    } catch (_: Throwable) {
        null
    }

    private fun cancelDeadlines(handles: List<AndroidBoundedDeadlineHandle>) {
        handles.forEach(::safeCancel)
    }

    private fun safeCancel(handle: AndroidBoundedDeadlineHandle) {
        runCatching { handle.cancelAndAwait(DEADLINE_CANCELLATION_TIMEOUT_MS) }
    }

    private class Task(
        private val owner: AndroidActivityAsyncOwner,
        val ticket: AndroidActivityAsyncTicket,
        val name: String,
        val admittedElapsedMs: Long,
        val onTerminal: (AndroidActivityAsyncTerminal) -> Unit,
        val action: (AndroidActivityAsyncTicket) -> Unit,
        val submissionThread: Thread,
    ) : AndroidBoundedAsyncTask {
        val bootstrap = CountDownLatch(1)
        val submissionReturned = AtomicBoolean(false)
        var phase = AndroidActivityAsyncTaskPhase.Pending
        var terminal: AndroidActivityAsyncTerminal? = null
        var admissionPublished = false
        var terminalDelivered = false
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
            phase == AndroidActivityAsyncTaskPhase.Pending && terminal == null
        }

        override fun isRunning(): Boolean = synchronized(owner.lock) { runActive }

        override fun cancelBeforeRun() = owner.onDroppedBeforeRun(this)

        override fun interruptIfRunning() {
            synchronized(owner.lock) { runThread }?.interrupt()
        }

        override fun run() = owner.taskRunOwned(this)

        fun snapshot() = AndroidActivityAsyncTaskSnapshot(
            ticket = ticket,
            name = name,
            phase = phase,
            admittedElapsedMs = admittedElapsedMs,
        )
    }

    private data class TerminalEffect(
        val task: Task,
        val terminal: AndroidActivityAsyncTerminal,
        val phase: AndroidActivityAsyncTaskPhase,
        val deadlines: List<AndroidBoundedDeadlineHandle>,
    )

    companion object {
        private val OWNER_GENERATIONS = AtomicLong(0L)
        private const val DEFAULT_DEADLINE_CAPACITY = 4
        private const val DEADLINE_CANCELLATION_TIMEOUT_MS = 100L
        private const val CLOSE_TIMEOUT_MS = 1_000L

        private fun nextOwnerGeneration(): Long = OWNER_GENERATIONS.updateAndGet { current ->
            check(current < Long.MAX_VALUE) { "Activity async owner generation exhausted" }
            current + 1L
        }
    }
}

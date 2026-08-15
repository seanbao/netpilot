package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit

internal enum class AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerState {
    Open,
    Poisoned,
    Closed,
}

internal enum class AndroidPlatformDurableRecoveryDeadlineTakeoverPhase {
    Pending,
    Running,
}

internal enum class AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind {
    Acknowledged,
    NotAcknowledged,
    ActionFailedOutcomeUnknown,
    StartTimedOut,
    RunningDeadlineRejectedBeforeAction,
    RunningTimedOutOutcomeUnknown,
    OwnerPoisonedBeforeStart,
    RejectedCapacity,
    RejectedDeadlineLane,
    RejectedExecutionLane,
    RejectedOwnerPoisoned,
    RejectedOwnerClosed,
    ClosedBeforeStart,
    ClosedOutcomeUnknown,
}

internal data class AndroidPlatformDurableRecoveryDeadlineTakeoverTicket(
    val ownerGeneration: Long,
    val requestID: Long,
)

internal data class AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal(
    val ticket: AndroidPlatformDurableRecoveryDeadlineTakeoverTicket,
    val name: String,
    val kind: AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind,
    val phase: AndroidPlatformDurableRecoveryDeadlineTakeoverPhase,
    val admittedElapsedMs: Long,
    val terminalElapsedMs: Long,
    val detail: String,
    val cause: Throwable? = null,
)

internal data class AndroidPlatformDurableRecoveryDeadlineTakeoverTaskSnapshot(
    val ticket: AndroidPlatformDurableRecoveryDeadlineTakeoverTicket,
    val name: String,
    val laneIndex: Int,
    val phase: AndroidPlatformDurableRecoveryDeadlineTakeoverPhase,
    val admittedElapsedMs: Long,
    val startDeadlineElapsedMs: Long,
    val runningDeadlineElapsedMs: Long?,
)

internal data class AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerSnapshot(
    val state: AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerState,
    val ownerGeneration: Long,
    val capacity: Int,
    val active: List<AndroidPlatformDurableRecoveryDeadlineTakeoverTaskSnapshot>,
    val lastTerminal: AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal?,
    val poisonTerminal: AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal?,
    val lastLateCompletion: AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal?,
    val acceptedCount: Long,
    val rejectedCount: Long,
    val startTimeoutCount: Long,
    val runningTimeoutCount: Long,
    val actionFailureCount: Long,
    val lateCompletionCount: Long,
    val laneRotationCount: Long,
    val laneExhaustionCount: Long,
)

internal interface AndroidPlatformDurableRecoveryDeadlineTakeoverExecutionPort {
    val laneCount: Int

    fun execute(laneIndex: Int, task: AndroidBoundedAsyncTask)

    fun remove(laneIndex: Int, task: AndroidBoundedAsyncTask): Boolean

    fun recoverAfterUnresponsiveTask(
        laneIndex: Int,
        task: AndroidBoundedAsyncTask,
    ): AndroidBoundedAsyncRecoveryResult

    fun taskFinished(laneIndex: Int, task: AndroidBoundedAsyncTask)

    fun shutdownNow(): List<Runnable>

    fun awaitTermination(timeoutMs: Long): Boolean
}

/** Two independent bounded lanes preserve the old two-way concurrency without an unbounded queue. */
internal class AndroidPlatformDurableRecoveryDeadlineTakeoverBoundedExecutionPort(
    override val laneCount: Int,
) : AndroidPlatformDurableRecoveryDeadlineTakeoverExecutionPort {
    private val lanes = List(laneCount) { laneIndex ->
        AndroidBoundedReplaceableExecutionLane(
            threadName = "netpilot-direct-recovery-takeover-$laneIndex",
            queueCapacity = 1,
            maxLiveRetiredLanes = 1,
        )
    }

    init {
        require(laneCount in 1..AndroidPlatformDurableRecoveryDeadlineTakeoverOwner.HARD_CAPACITY) {
            "durable recovery takeover lane count is outside the bounded range"
        }
    }

    override fun execute(laneIndex: Int, task: AndroidBoundedAsyncTask) =
        lane(laneIndex).execute(task)

    override fun remove(laneIndex: Int, task: AndroidBoundedAsyncTask): Boolean =
        lane(laneIndex).remove(task)

    override fun recoverAfterUnresponsiveTask(
        laneIndex: Int,
        task: AndroidBoundedAsyncTask,
    ): AndroidBoundedAsyncRecoveryResult =
        lane(laneIndex).recoverAfterUnresponsiveTask(task)

    override fun taskFinished(laneIndex: Int, task: AndroidBoundedAsyncTask) =
        lane(laneIndex).taskFinished(task)

    override fun shutdownNow(): List<Runnable> = lanes.flatMap { it.shutdownNow() }

    override fun awaitTermination(timeoutMs: Long): Boolean {
        require(timeoutMs >= 0) { "durable recovery takeover termination timeout is invalid" }
        val started = System.nanoTime()
        return lanes.all { lane ->
            val elapsed = TimeUnit.NANOSECONDS.toMillis(
                (System.nanoTime() - started).coerceAtLeast(0),
            )
            lane.awaitTermination((timeoutMs - elapsed).coerceAtLeast(0))
        }
    }

    private fun lane(index: Int): AndroidBoundedReplaceableExecutionLane =
        lanes.getOrElse(index) { error("durable recovery takeover lane index is invalid") }
}

internal interface AndroidPlatformDurableRecoveryDeadlineTakeoverDeadlinePort {
    fun schedule(delayMs: Long, action: () -> Unit): AndroidBoundedDeadlineHandle?

    fun shutdownNow()

    fun awaitTermination(timeoutMs: Long): Boolean
}

internal class AndroidPlatformDurableRecoveryDeadlineTakeoverBoundedDeadlinePort(
    capacity: Int,
) : AndroidPlatformDurableRecoveryDeadlineTakeoverDeadlinePort {
    private val lane = AndroidBoundedDeadlineLane(
        name = "netpilot-direct-recovery-takeover-deadlines",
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
 * Exact process owner for direct recovery foreground-Service takeover requests.
 *
 * Admission reserves one of a fixed number of physical lanes before returning. There is no shared
 * overflow queue: when both lanes are owned, the request is rejected synchronously and its caller
 * keeps the durable WorkManager fallback armed. Every accepted task receives a start deadline.
 * Immediately before its action, that deadline is replaced by one exact running deadline.
 *
 * A task that never starts is known not to have launched a Service, but it proves that the process
 * execution facility is no longer trustworthy; the owner therefore permanently poisons itself.
 * A running timeout is outcome-unknown because Service launch or acknowledgement may complete
 * later. The exact lane is interrupted and retired, the owner is permanently poisoned, and late
 * completion is diagnostic-only. Process restart is the only way to create a fresh generation.
 */
internal class AndroidPlatformDurableRecoveryDeadlineTakeoverOwner(
    private val capacity: Int = DEFAULT_CAPACITY,
    private val startTimeoutMs: Long = DEFAULT_START_TIMEOUT_MS,
    private val runningTimeoutMs: Long = DEFAULT_RUNNING_TIMEOUT_MS,
    private val elapsedMs: () -> Long = {
        TimeUnit.NANOSECONDS.toMillis(System.nanoTime())
    },
    private val execution: AndroidPlatformDurableRecoveryDeadlineTakeoverExecutionPort =
        AndroidPlatformDurableRecoveryDeadlineTakeoverBoundedExecutionPort(capacity),
    private val deadlines: AndroidPlatformDurableRecoveryDeadlineTakeoverDeadlinePort =
        AndroidPlatformDurableRecoveryDeadlineTakeoverBoundedDeadlinePort(
            capacity * DEADLINES_PER_TASK,
        ),
    private val reportTerminal: (AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal) -> Unit = {},
) {
    private val admissionLock = Any()
    private val lock = Any()
    private var state = AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerState.Open
    private var ownerGeneration = 1L
    private var nextRequestID = 0L
    private val tasks = linkedMapOf<AndroidPlatformDurableRecoveryDeadlineTakeoverTicket, Task>()
    private val laneOwners = arrayOfNulls<Task>(capacity)
    private var lastTerminal: AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal? = null
    private var poisonTerminal: AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal? = null
    private var lastLateCompletion: AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal? = null
    private var acceptedCount = 0L
    private var rejectedCount = 0L
    private var startTimeoutCount = 0L
    private var runningTimeoutCount = 0L
    private var actionFailureCount = 0L
    private var lateCompletionCount = 0L
    private var laneRotationCount = 0L
    private var laneExhaustionCount = 0L

    init {
        require(capacity in 1..HARD_CAPACITY) {
            "durable recovery takeover capacity is outside the bounded range"
        }
        require(execution.laneCount == capacity) {
            "durable recovery takeover execution lanes do not match capacity"
        }
        require(startTimeoutMs > 0) {
            "durable recovery takeover start timeout must be positive"
        }
        require(runningTimeoutMs > 0) {
            "durable recovery takeover running timeout must be positive"
        }
        require(capacity <= Int.MAX_VALUE / DEADLINES_PER_TASK) {
            "durable recovery takeover deadline capacity overflowed"
        }
    }

    /** Returns true only after one exact task and its start deadline are both admitted. */
    fun dispatch(
        name: String,
        action: () -> AndroidDurableRecoveryForegroundTakeoverOutcome,
    ): Boolean = synchronized(admissionLock) {
        require(name.isNotBlank()) { "durable recovery takeover name is required" }
        val admission = synchronized(lock) {
            val rejection = rejectionLocked(name)
            if (rejection != null) {
                rejectedCount += 1
                null to rejection
            } else {
                val laneIndex = checkNotNull(laneOwners.indexOfFirst { it == null }.takeIf { it >= 0 })
                val task = createTaskLocked(name, laneIndex, action)
                tasks[task.ticket] = task
                laneOwners[laneIndex] = task
                task to null
            }
        }
        val task = admission.first
        val immediateRejection = admission.second
        if (task == null) {
            reportSafely(checkNotNull(immediateRejection))
            return@synchronized false
        }

        val startDeadline = scheduleDeadline(startTimeoutMs) {
            task.awaitBootstrap()
            expireBeforeStart(task)
        }
        if (startDeadline == null) {
            rejectDuringBootstrap(
                task,
                AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.RejectedDeadlineLane,
                "durable recovery takeover start deadline lane rejected the task",
            )
            return@synchronized false
        }
        task.startDeadline = startDeadline

        val submitted = try {
            execution.execute(task.laneIndex, task)
            true
        } catch (_: RejectedExecutionException) {
            false
        } catch (_: Throwable) {
            false
        }
        if (!submitted) {
            rejectDuringBootstrap(
                task,
                AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.RejectedExecutionLane,
                "durable recovery takeover execution lane rejected the task",
            )
            return@synchronized false
        }

        synchronized(lock) {
            task.admissionPublished = true
            acceptedCount += 1
        }
        task.bootstrap.countDown()
        true
    }

    fun snapshot(): AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerSnapshot =
        synchronized(lock) {
            AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerSnapshot(
                state = state,
                ownerGeneration = ownerGeneration,
                capacity = capacity,
                active = tasks.values.map(Task::snapshot),
                lastTerminal = lastTerminal,
                poisonTerminal = poisonTerminal,
                lastLateCompletion = lastLateCompletion,
                acceptedCount = acceptedCount,
                rejectedCount = rejectedCount,
                startTimeoutCount = startTimeoutCount,
                runningTimeoutCount = runningTimeoutCount,
                actionFailureCount = actionFailureCount,
                lateCompletionCount = lateCompletionCount,
                laneRotationCount = laneRotationCount,
                laneExhaustionCount = laneExhaustionCount,
            )
        }

    /** Test-only teardown; the production singleton lives until process death. */
    fun closeForTests(timeoutMs: Long = DEFAULT_CLOSE_TIMEOUT_MS): Boolean {
        require(timeoutMs >= 0) { "durable recovery takeover close timeout is invalid" }
        val terminals = synchronized(lock) {
            if (state == AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerState.Closed) {
                emptyList()
            } else {
                state = AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerState.Closed
                advanceGenerationLocked()
                tasks.values.toList().mapNotNull { task ->
                    terminalizeLocked(
                        task,
                        if (task.phase == AndroidPlatformDurableRecoveryDeadlineTakeoverPhase.Running) {
                            AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind
                                .ClosedOutcomeUnknown
                        } else {
                            AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind
                                .ClosedBeforeStart
                        },
                        "durable recovery takeover owner closed",
                    )
                }
            }
        }
        terminals.forEach(::applyTerminal)
        execution.shutdownNow().forEach { dropped ->
            runCatching { (dropped as? AndroidBoundedAsyncTask)?.cancelBeforeRun() }
        }
        deadlines.shutdownNow()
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

    private fun rejectionLocked(
        name: String,
    ): AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal? = when {
        state == AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerState.Closed ->
            rejectedLocked(
                name,
                AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.RejectedOwnerClosed,
                "durable recovery takeover owner is closed",
            )
        state == AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerState.Poisoned ->
            rejectedLocked(
                name,
                AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.RejectedOwnerPoisoned,
                "durable recovery takeover owner is poisoned; process restart is required",
            )
        tasks.size >= capacity || laneOwners.none { it == null } ->
            rejectedLocked(
                name,
                AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.RejectedCapacity,
                "durable recovery takeover capacity is exhausted",
            )
        else -> null
    }

    private fun createTaskLocked(
        name: String,
        laneIndex: Int,
        action: () -> AndroidDurableRecoveryForegroundTakeoverOutcome,
    ): Task {
        check(nextRequestID < Long.MAX_VALUE) {
            "durable recovery takeover request ID is exhausted"
        }
        val admitted = elapsedMs().coerceAtLeast(0)
        nextRequestID += 1
        return Task(
            owner = this,
            ticket = AndroidPlatformDurableRecoveryDeadlineTakeoverTicket(
                ownerGeneration,
                nextRequestID,
            ),
            name = name,
            laneIndex = laneIndex,
            admittedElapsedMs = admitted,
            startDeadlineElapsedMs = saturatedAdd(admitted, startTimeoutMs),
            action = action,
        )
    }

    private fun rejectedLocked(
        name: String,
        kind: AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind,
        detail: String,
    ): AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal {
        check(nextRequestID < Long.MAX_VALUE) {
            "durable recovery takeover request ID is exhausted"
        }
        nextRequestID += 1
        val now = elapsedMs().coerceAtLeast(0)
        return AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal(
            ticket = AndroidPlatformDurableRecoveryDeadlineTakeoverTicket(
                ownerGeneration,
                nextRequestID,
            ),
            name = name,
            kind = kind,
            phase = AndroidPlatformDurableRecoveryDeadlineTakeoverPhase.Pending,
            admittedElapsedMs = now,
            terminalElapsedMs = now,
            detail = detail,
        ).also { lastTerminal = it }
    }

    private fun rejectDuringBootstrap(
        task: Task,
        kind: AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind,
        detail: String,
    ) {
        val terminal = synchronized(lock) {
            rejectedCount += 1
            terminalizeLocked(task, kind, detail)
        }
        task.bootstrap.countDown()
        terminal?.let(::applyTerminal)
    }

    private fun taskRun(task: Task) {
        task.awaitBootstrap()
        if (!task.admissionPublished) {
            execution.taskFinished(task.laneIndex, task)
            return
        }

        val startDeadline = synchronized(lock) {
            if (
                task.terminal != null ||
                tasks[task.ticket] !== task ||
                task.phase != AndroidPlatformDurableRecoveryDeadlineTakeoverPhase.Pending
            ) {
                null
            } else {
                task.phase = AndroidPlatformDurableRecoveryDeadlineTakeoverPhase.Running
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
            execution.taskFinished(task.laneIndex, task)
            return
        }
        startDeadline?.let(::safeCancelDeadline)

        val runningDeadline = scheduleDeadline(runningTimeoutMs) {
            expireRunning(task)
        }
        if (runningDeadline == null) {
            poisonBeforeAction(
                task,
                AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind
                    .RunningDeadlineRejectedBeforeAction,
                "durable recovery takeover running deadline lane rejected the task",
            )
            finishPhysicalRun(task)
            return
        }
        val mayExecute = synchronized(lock) {
            if (task.terminal != null || tasks[task.ticket] !== task) {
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
            completeOutcome(task, task.action())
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
            if (laneOwners[task.laneIndex] === task) {
                laneOwners[task.laneIndex] = null
            }
        }
        execution.taskFinished(task.laneIndex, task)
    }

    private fun completeOutcome(
        task: Task,
        outcome: AndroidDurableRecoveryForegroundTakeoverOutcome,
    ) {
        val kind = if (
            outcome is AndroidDurableRecoveryForegroundTakeoverOutcome.Acknowledged
        ) {
            AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.Acknowledged
        } else {
            AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.NotAcknowledged
        }
        val terminal = synchronized(lock) {
            if (task.terminal != null || tasks[task.ticket] !== task) {
                recordLateCompletionLocked(task, kind, null)
                null
            } else {
                terminalizeLocked(
                    task,
                    kind,
                    if (kind == AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.Acknowledged) {
                        "durable recovery takeover was acknowledged"
                    } else {
                        "durable recovery takeover was not acknowledged"
                    },
                )
            }
        }
        terminal?.let(::applyTerminal)
    }

    private fun completeFailure(task: Task, failure: Throwable) {
        val terminals = synchronized(lock) {
            if (task.terminal != null || tasks[task.ticket] !== task) {
                recordLateCompletionLocked(
                    task,
                    AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind
                        .ActionFailedOutcomeUnknown,
                    failure,
                )
                emptyList()
            } else {
                actionFailureCount += 1
                poisonOwnerLocked()
                val primary = terminalizeLocked(
                    task,
                    AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind
                        .ActionFailedOutcomeUnknown,
                    "durable recovery takeover action failed after possible Service launch; " +
                        "outcome is unknown and process restart is required",
                    failure,
                )
                poisonTerminal = primary?.terminal
                val fenced = tasks.values
                    .filter {
                        it.phase == AndroidPlatformDurableRecoveryDeadlineTakeoverPhase.Pending
                    }
                    .toList()
                    .mapNotNull { pending ->
                        terminalizeLocked(
                            pending,
                            AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind
                                .OwnerPoisonedBeforeStart,
                            "accepted durable recovery takeover was fenced by an outcome-unknown failure",
                        )
                    }
                listOfNotNull(primary) + fenced
            }
        }
        val primary = terminals.firstOrNull { it.task === task }
        if (primary != null) {
            when (
                runCatching {
                    execution.recoverAfterUnresponsiveTask(task.laneIndex, task)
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
        terminals.filter { it.task !== task }.forEach { effect ->
            execution.remove(effect.task.laneIndex, effect.task)
        }
        terminals.forEach(::applyTerminal)
    }

    private fun expireBeforeStart(task: Task) {
        val terminals = synchronized(lock) {
            if (
                task.terminal != null ||
                tasks[task.ticket] !== task ||
                task.phase != AndroidPlatformDurableRecoveryDeadlineTakeoverPhase.Pending
            ) {
                emptyList()
            } else {
                startTimeoutCount += 1
                poisonOwnerLocked()
                val primary = terminalizeLocked(
                    task,
                    AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.StartTimedOut,
                    "accepted durable recovery takeover never started; process restart is required",
                )
                poisonTerminal = primary?.terminal
                val fenced = tasks.values
                    .filter {
                        it.phase == AndroidPlatformDurableRecoveryDeadlineTakeoverPhase.Pending
                    }
                    .toList()
                    .mapNotNull { pending ->
                        terminalizeLocked(
                            pending,
                            AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind
                                .OwnerPoisonedBeforeStart,
                            "accepted durable recovery takeover was fenced by a broken execution lane",
                        )
                    }
                listOfNotNull(primary) + fenced
            }
        }
        terminals.forEach { effect ->
            execution.remove(effect.task.laneIndex, effect.task)
        }
        terminals.forEach(::applyTerminal)
    }

    private fun poisonBeforeAction(
        task: Task,
        kind: AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind,
        detail: String,
    ) {
        val terminals = synchronized(lock) {
            if (task.terminal != null || tasks[task.ticket] !== task) {
                emptyList()
            } else {
                poisonOwnerLocked()
                val primary = terminalizeLocked(task, kind, detail)
                poisonTerminal = primary?.terminal
                val fenced = tasks.values
                    .filter {
                        it.phase == AndroidPlatformDurableRecoveryDeadlineTakeoverPhase.Pending
                    }
                    .toList()
                    .mapNotNull { pending ->
                        terminalizeLocked(
                            pending,
                            AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind
                                .OwnerPoisonedBeforeStart,
                            "accepted durable recovery takeover was fenced before action start",
                        )
                    }
                listOfNotNull(primary) + fenced
            }
        }
        terminals.filter { it.task !== task }.forEach { effect ->
            execution.remove(effect.task.laneIndex, effect.task)
        }
        terminals.forEach(::applyTerminal)
    }

    private fun expireRunning(task: Task) {
        val terminals = synchronized(lock) {
            if (
                task.terminal != null ||
                tasks[task.ticket] !== task ||
                task.phase != AndroidPlatformDurableRecoveryDeadlineTakeoverPhase.Running
            ) {
                emptyList()
            } else {
                runningTimeoutCount += 1
                poisonOwnerLocked()
                val primary = terminalizeLocked(
                    task,
                    AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind
                        .RunningTimedOutOutcomeUnknown,
                    "running durable recovery takeover timed out; outcome is unknown and process restart is required",
                )
                poisonTerminal = primary?.terminal
                val fenced = tasks.values
                    .filter {
                        it.phase == AndroidPlatformDurableRecoveryDeadlineTakeoverPhase.Pending
                    }
                    .toList()
                    .mapNotNull { pending ->
                        terminalizeLocked(
                            pending,
                            AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind
                                .OwnerPoisonedBeforeStart,
                            "accepted durable recovery takeover was fenced by an outcome-unknown request",
                        )
                    }
                listOfNotNull(primary) + fenced
            }
        }
        val primary = terminals.firstOrNull { it.task === task }
        if (primary != null) {
            task.interruptIfRunning()
            when (
                runCatching {
                    execution.recoverAfterUnresponsiveTask(task.laneIndex, task)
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
        terminals.filter { it.task !== task }.forEach { effect ->
            execution.remove(effect.task.laneIndex, effect.task)
        }
        terminals.forEach(::applyTerminal)
    }

    private fun poisonOwnerLocked() {
        if (state == AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerState.Open) {
            state = AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerState.Poisoned
            advanceGenerationLocked()
        }
    }

    private fun advanceGenerationLocked() {
        check(ownerGeneration < Long.MAX_VALUE) {
            "durable recovery takeover owner generation is exhausted"
        }
        ownerGeneration += 1
    }

    private fun terminalizeLocked(
        task: Task,
        kind: AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind,
        detail: String,
        cause: Throwable? = null,
    ): TerminalEffect? {
        if (task.terminal != null || tasks.remove(task.ticket) !== task) return null
        if (
            task.phase == AndroidPlatformDurableRecoveryDeadlineTakeoverPhase.Pending &&
            laneOwners[task.laneIndex] === task
        ) {
            laneOwners[task.laneIndex] = null
        }
        val terminal = AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal(
            ticket = task.ticket,
            name = task.name,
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
        kind: AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind,
        cause: Throwable?,
    ) {
        lateCompletionCount += 1
        lastLateCompletion = AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal(
            ticket = task.ticket,
            name = task.name,
            kind = kind,
            phase = task.phase,
            admittedElapsedMs = task.admittedElapsedMs,
            terminalElapsedMs = elapsedMs().coerceAtLeast(0),
            detail = "late durable recovery takeover completion was fenced",
            cause = cause,
        )
    }

    private fun applyTerminal(effect: TerminalEffect) {
        effect.deadlines.forEach(::safeCancelDeadline)
        reportSafely(effect.terminal)
    }

    private fun reportSafely(
        terminal: AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal,
    ) {
        runCatching { reportTerminal(terminal) }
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

    private class Task(
        private val owner: AndroidPlatformDurableRecoveryDeadlineTakeoverOwner,
        val ticket: AndroidPlatformDurableRecoveryDeadlineTakeoverTicket,
        val name: String,
        val laneIndex: Int,
        val admittedElapsedMs: Long,
        val startDeadlineElapsedMs: Long,
        val action: () -> AndroidDurableRecoveryForegroundTakeoverOutcome,
    ) : AndroidBoundedAsyncTask {
        val bootstrap = CountDownLatch(1)
        @Volatile
        var admissionPublished = false
        var phase = AndroidPlatformDurableRecoveryDeadlineTakeoverPhase.Pending
        var runningDeadlineElapsedMs: Long? = null
        var startDeadline: AndroidBoundedDeadlineHandle? = null
        var runningDeadline: AndroidBoundedDeadlineHandle? = null
        var terminal: AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal? = null
        var runActive = false
        var runThread: Thread? = null
        private var lane: ThreadPoolExecutor? = null

        override fun bindExecutionLane(lane: ThreadPoolExecutor) {
            synchronized(owner.lock) { this.lane = lane }
        }

        override fun executionLane(): ThreadPoolExecutor? = synchronized(owner.lock) { lane }

        override fun isPendingBeforeRun(): Boolean = synchronized(owner.lock) {
            phase == AndroidPlatformDurableRecoveryDeadlineTakeoverPhase.Pending &&
                terminal == null
        }

        override fun isRunning(): Boolean = synchronized(owner.lock) { runActive }

        override fun cancelBeforeRun() = owner.cancelBeforeRun(this)

        override fun interruptIfRunning() {
            synchronized(owner.lock) { runThread }?.interrupt()
        }

        override fun run() = owner.taskRun(this)

        fun awaitBootstrap() {
            var interrupted = false
            while (true) {
                try {
                    bootstrap.await()
                    break
                } catch (_: InterruptedException) {
                    interrupted = true
                }
            }
            if (interrupted) Thread.currentThread().interrupt()
        }

        fun snapshot() = AndroidPlatformDurableRecoveryDeadlineTakeoverTaskSnapshot(
            ticket = ticket,
            name = name,
            laneIndex = laneIndex,
            phase = phase,
            admittedElapsedMs = admittedElapsedMs,
            startDeadlineElapsedMs = startDeadlineElapsedMs,
            runningDeadlineElapsedMs = runningDeadlineElapsedMs,
        )
    }

    private fun cancelBeforeRun(task: Task) {
        val terminal = synchronized(lock) {
            if (task.terminal != null || tasks[task.ticket] !== task) {
                null
            } else {
                poisonOwnerLocked()
                terminalizeLocked(
                    task,
                    AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.StartTimedOut,
                    "accepted durable recovery takeover was dropped before execution",
                ).also { poisonTerminal = it?.terminal }
            }
        }
        terminal?.let(::applyTerminal)
    }

    private data class TerminalEffect(
        val task: Task,
        val terminal: AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal,
        val deadlines: List<AndroidBoundedDeadlineHandle>,
    )

    companion object {
        const val DEFAULT_CAPACITY = 2
        const val HARD_CAPACITY = 4
        const val DEFAULT_START_TIMEOUT_MS = 2_000L
        const val DEFAULT_RUNNING_TIMEOUT_MS = 35_000L
        const val DEFAULT_CLOSE_TIMEOUT_MS = 2_000L
        private const val DEADLINES_PER_TASK = 2
        private const val DEADLINE_CANCELLATION_TIMEOUT_MS = 100L
    }
}

private fun saturatedAdd(left: Long, right: Long): Long =
    if (left >= Long.MAX_VALUE - right) Long.MAX_VALUE else left + right

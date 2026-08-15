package app.netpilot.android

import java.util.ArrayDeque
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicReference

internal data class AndroidVpnServiceProcessInstanceID(
    val value: Long,
) {
    init {
        require(value > 0) { "VPN Service process instance ID must be positive" }
    }
}

/** Exact process-lifetime identity of one independently cleanable Service resource set. */
internal sealed interface AndroidVpnServiceCleanupKey {
    data class DurableRetirement(
        val processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
        val serviceOwnerGeneration: Long,
        val nativeServiceIdentity: AndroidPlatformNativeRuntimeServiceIdentity,
    ) : AndroidVpnServiceCleanupKey {
        init {
            require(serviceOwnerGeneration > 0) {
                "durable cleanup Service owner generation must be positive"
            }
            require(nativeServiceIdentity.processEpoch == processEpoch) {
                "durable cleanup native identity crossed its process epoch"
            }
            require(nativeServiceIdentity.serviceGeneration == serviceOwnerGeneration) {
                "durable cleanup native identity crossed its Service owner generation"
            }
        }
    }

    data class ProvisionalForeground(
        val processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
        val serviceInstanceID: AndroidVpnServiceProcessInstanceID,
        val foregroundGeneration: Long,
    ) : AndroidVpnServiceCleanupKey {
        init {
            require(foregroundGeneration > 0) {
                "provisional foreground cleanup generation must be positive"
            }
        }
    }
}

internal data class AndroidVpnServiceCleanupTaskTicket(
    val taskID: Long,
    val ownerGeneration: Long,
) {
    init {
        require(taskID > 0 && ownerGeneration > 0) {
            "VPN Service cleanup task ticket is invalid"
        }
    }
}

internal enum class AndroidVpnServiceCleanupLifecycle {
    Open,
    Closed,
}

internal enum class AndroidVpnServiceCleanupPhase {
    Reserved,
    Accepted,
    Running,
    RetryWaiting,
}

internal enum class AndroidVpnServiceCleanupSignal {
    OperationLeasesQuiescent,
}

internal fun interface AndroidVpnServiceCleanupExecutionPermit {
    fun canContinue(): Boolean
}

internal data class AndroidVpnServiceCleanupAttemptContext(
    val ticket: AndroidVpnServiceCleanupTaskTicket,
    val key: AndroidVpnServiceCleanupKey,
    val attemptID: Long,
    val permit: AndroidVpnServiceCleanupExecutionPermit,
) {
    init {
        require(attemptID > 0) { "VPN Service cleanup attempt ID must be positive" }
    }
}

internal sealed interface AndroidVpnServiceCleanupAttemptResult {
    data object Completed : AndroidVpnServiceCleanupAttemptResult

    data class RetryAfter(
        val delayMs: Long,
        val detail: String,
    ) : AndroidVpnServiceCleanupAttemptResult {
        init {
            require(delayMs >= 0) { "VPN Service cleanup retry delay must not be negative" }
            require(detail.isNotBlank()) { "VPN Service cleanup retry detail is required" }
        }
    }

    data class AwaitSignal(
        val signal: AndroidVpnServiceCleanupSignal,
    ) : AndroidVpnServiceCleanupAttemptResult

    data class FailedPermanent(
        val detail: String,
        val failure: Throwable? = null,
        val requiresProcessRestart: Boolean = false,
    ) : AndroidVpnServiceCleanupAttemptResult {
        init {
            require(detail.isNotBlank()) { "permanent VPN Service cleanup failure detail is required" }
        }
    }
}

internal enum class AndroidVpnServiceCleanupAttemptOutcomeKind {
    Completed,
    RetryAfter,
    AwaitSignal,
    FailedPermanent,
}

internal class AndroidVpnServiceCleanupTaskSpec(
    val key: AndroidVpnServiceCleanupKey,
    val startTimeoutMs: Long,
    val totalTimeoutMs: Long,
    val maxStartAttempts: Int = DEFAULT_MAX_START_ATTEMPTS,
    val executeAttempt:
        (AndroidVpnServiceCleanupAttemptContext) -> AndroidVpnServiceCleanupAttemptResult,
    val terminalObserver: (AndroidVpnServiceCleanupTerminal) -> Unit = {},
) {
    init {
        require(startTimeoutMs > 0) { "VPN Service cleanup start timeout must be positive" }
        require(totalTimeoutMs > 0) { "VPN Service cleanup total timeout must be positive" }
        require(startTimeoutMs <= totalTimeoutMs) {
            "VPN Service cleanup start timeout exceeds its total timeout"
        }
        require(maxStartAttempts > 0) {
            "VPN Service cleanup start attempt count must be positive"
        }
    }

    private companion object {
        const val DEFAULT_MAX_START_ATTEMPTS = 2
    }
}

internal enum class AndroidVpnServiceCleanupTerminalKind {
    Succeeded,
    FailedPermanent,
    RejectedCapacity,
    RejectedExecutor,
    RejectedDeadlineLane,
    StartRetryBudgetExhausted,
    TotalDeadlineExceeded,
    TimedOutOutcomeUnknown,
    OwnerExhausted,
    ClosedBeforeStart,
    ClosedOutcomeUnknown,
}

/** Durable cleanup can be retried safely only by replacing the uncertain Linux process. */
internal fun androidVpnServiceCleanupRequiresProcessRestart(
    key: AndroidVpnServiceCleanupKey,
    kind: AndroidVpnServiceCleanupTerminalKind,
    requested: Boolean = false,
): Boolean = key is AndroidVpnServiceCleanupKey.DurableRetirement &&
    (requested || kind != AndroidVpnServiceCleanupTerminalKind.Succeeded)

internal data class AndroidVpnServiceCleanupTaskSnapshot(
    val ticket: AndroidVpnServiceCleanupTaskTicket,
    val key: AndroidVpnServiceCleanupKey,
    val phase: AndroidVpnServiceCleanupPhase,
    val admittedElapsedMs: Long,
    val totalDeadlineElapsedMs: Long,
    val attemptCount: Long,
    val coalescedAdmissions: Long,
    val waitingSignal: AndroidVpnServiceCleanupSignal?,
    val pendingSignals: Set<AndroidVpnServiceCleanupSignal>,
)

internal data class AndroidVpnServiceCleanupTerminal(
    val ticket: AndroidVpnServiceCleanupTaskTicket,
    val key: AndroidVpnServiceCleanupKey,
    val kind: AndroidVpnServiceCleanupTerminalKind,
    val admittedElapsedMs: Long,
    val terminalElapsedMs: Long,
    val attemptCount: Long,
    val coalescedAdmissions: Long,
    val detail: String,
    val requiresProcessRestart: Boolean = false,
)

internal data class AndroidVpnServiceCleanupAsyncSnapshot(
    val lifecycle: AndroidVpnServiceCleanupLifecycle,
    val ownerGeneration: Long,
    val nextTaskID: Long,
    val tasks: List<AndroidVpnServiceCleanupTaskSnapshot>,
    val lastTerminal: AndroidVpnServiceCleanupTerminal?,
    /**
     * Bounded process-local evidence for exact durable Service generations.
     *
     * [lastTerminal] may immediately be replaced by an unrelated provisional cleanup. Durable
     * retirement acceptance therefore queries this history by its exact Service generation.
     */
    val recentDurableTerminals: List<AndroidVpnServiceCleanupTerminal>,
    val lastLateOutcome: AndroidVpnServiceCleanupAttemptOutcomeKind?,
    val coalescedCount: Long,
    val rejectedCount: Long,
    val startTimeoutCount: Long,
    val totalTimeoutCount: Long,
    val lateCompletionCount: Long,
    val deadlineCancellationFailureCount: Long,
    val terminalObserverFailureCount: Long,
)

internal fun AndroidVpnServiceCleanupAsyncSnapshot.durableTerminalForServiceGeneration(
    serviceGeneration: Long,
): AndroidVpnServiceCleanupTerminal? {
    require(serviceGeneration > 0L) {
        "durable cleanup Service generation must be positive"
    }
    return recentDurableTerminals.lastOrNull { terminal ->
        val key = terminal.key as? AndroidVpnServiceCleanupKey.DurableRetirement
        key?.serviceOwnerGeneration == serviceGeneration &&
            key.nativeServiceIdentity.serviceGeneration == serviceGeneration
    }
}

internal sealed interface AndroidVpnServiceCleanupAdmission {
    data class Accepted(
        val ticket: AndroidVpnServiceCleanupTaskTicket,
    ) : AndroidVpnServiceCleanupAdmission

    data class Coalesced(
        val owner: AndroidVpnServiceCleanupTaskTicket,
    ) : AndroidVpnServiceCleanupAdmission

    data class Rejected(
        val terminal: AndroidVpnServiceCleanupTerminal,
    ) : AndroidVpnServiceCleanupAdmission
}

internal interface AndroidVpnServiceCleanupExecutionPort {
    fun execute(task: AndroidBoundedAsyncTask)

    fun remove(task: AndroidBoundedAsyncTask): Boolean

    fun recoverAfterUnresponsiveTask(
        task: AndroidBoundedAsyncTask,
    ): AndroidBoundedAsyncRecoveryResult

    fun taskFinished(task: AndroidBoundedAsyncTask)

    fun shutdownNow(): List<Runnable>

    fun awaitTermination(timeoutMs: Long): Boolean
}

internal interface AndroidVpnServiceCleanupDeadlinePort {
    fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle?

    fun shutdownNow()

    fun awaitTermination(timeoutMs: Long): Boolean
}

internal class AndroidVpnServiceCleanupBoundedExecutionPort(
    private val lane: AndroidBoundedReplaceableExecutionLane =
        AndroidBoundedReplaceableExecutionLane(
            threadName = "netpilot-vpn-service-cleanup",
            queueCapacity = 1,
            maxLiveRetiredLanes = 1,
        ),
) : AndroidVpnServiceCleanupExecutionPort {
    override fun execute(task: AndroidBoundedAsyncTask) = lane.execute(task)

    override fun remove(task: AndroidBoundedAsyncTask): Boolean = lane.remove(task)

    override fun recoverAfterUnresponsiveTask(
        task: AndroidBoundedAsyncTask,
    ): AndroidBoundedAsyncRecoveryResult = lane.recoverAfterUnresponsiveTask(task)

    override fun taskFinished(task: AndroidBoundedAsyncTask) = lane.taskFinished(task)

    override fun shutdownNow(): List<Runnable> = lane.shutdownNow()

    override fun awaitTermination(timeoutMs: Long): Boolean = lane.awaitTermination(timeoutMs)
}

internal class AndroidVpnServiceCleanupBoundedDeadlinePort(
    private val lane: AndroidBoundedDeadlineLane = AndroidBoundedDeadlineLane(
        name = "netpilot-vpn-service-cleanup-deadline",
        // Each of the two logical tasks can own one total, one start, and one retry timer.
        capacity = 6,
    ),
) : AndroidVpnServiceCleanupDeadlinePort {
    override fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle? = lane.schedule(delayMs, action)

    override fun shutdownNow() = lane.shutdownNow()

    override fun awaitTermination(timeoutMs: Long): Boolean = lane.awaitTermination(timeoutMs)
}

/**
 * Process-level bounded owner for durable retirement and provisional foreground cleanup.
 *
 * At most [capacity] logical keys are retained. A start timeout discards only the exact submitted
 * runnable and autonomously retries with a fresh runnable under the original ticket and total
 * deadline. A running total timeout is outcome-unknown and is never retried concurrently.
 */
internal class AndroidVpnServiceCleanupAsyncOwner(
    private val execution: AndroidVpnServiceCleanupExecutionPort,
    private val deadlines: AndroidVpnServiceCleanupDeadlinePort,
    private val elapsedMs: () -> Long,
    private val capacity: Int = DEFAULT_CAPACITY,
    private val reservedDurableCapacity: Int = 0,
    private val terminalObserver: (AndroidVpnServiceCleanupTerminal) -> Unit = {},
) {
    private val admissionLock = Any()
    private val submissionLock = Any()
    private val lock = Any()
    private var lifecycle = AndroidVpnServiceCleanupLifecycle.Open
    private var ownerGeneration = 1L
    private var nextTaskID = 0L
    private val tasks = linkedMapOf<AndroidVpnServiceCleanupKey, LogicalTask>()
    private var lastTerminal: AndroidVpnServiceCleanupTerminal? = null
    private val recentDurableTerminals =
        ArrayDeque<AndroidVpnServiceCleanupTerminal>(RECENT_DURABLE_TERMINAL_CAPACITY)
    private var lastLateOutcome: AndroidVpnServiceCleanupAttemptOutcomeKind? = null
    private var coalescedCount = 0L
    private var rejectedCount = 0L
    private var startTimeoutCount = 0L
    private var totalTimeoutCount = 0L
    private var lateCompletionCount = 0L
    private var deadlineCancellationFailureCount = 0L
    private var terminalObserverFailureCount = 0L

    init {
        require(capacity > 0) { "VPN Service cleanup owner capacity must be positive" }
        require(reservedDurableCapacity in 0 until capacity) {
            "VPN Service cleanup durable reservation must leave provisional capacity"
        }
    }

    fun admit(
        spec: AndroidVpnServiceCleanupTaskSpec,
    ): AndroidVpnServiceCleanupAdmission = synchronized(admissionLock) {
        admitSerially(spec)
    }

    private fun admitSerially(
        spec: AndroidVpnServiceCleanupTaskSpec,
    ): AndroidVpnServiceCleanupAdmission {
        var immediate: AndroidVpnServiceCleanupAdmission? = null
        val task = synchronized(lock) {
            val existing = tasks[spec.key]
            when {
                lifecycle == AndroidVpnServiceCleanupLifecycle.Closed -> {
                    val terminal = rejectedTerminalLocked(
                        spec = spec,
                        kind = AndroidVpnServiceCleanupTerminalKind.ClosedBeforeStart,
                        detail = "VPN Service cleanup owner is closed",
                    )
                    rejectedCount += 1
                    immediate = AndroidVpnServiceCleanupAdmission.Rejected(terminal)
                    null
                }

                existing != null -> {
                    existing.coalescedAdmissions += 1
                    coalescedCount += 1
                    immediate = AndroidVpnServiceCleanupAdmission.Coalesced(existing.ticket)
                    null
                }

                spec.key is AndroidVpnServiceCleanupKey.ProvisionalForeground &&
                    tasks.keys.count {
                        it is AndroidVpnServiceCleanupKey.ProvisionalForeground
                    } >= capacity - reservedDurableCapacity -> {
                    val terminal = rejectedTerminalLocked(
                        spec = spec,
                        kind = AndroidVpnServiceCleanupTerminalKind.RejectedCapacity,
                        detail = "VPN Service cleanup owner preserves durable retirement capacity",
                    )
                    rejectedCount += 1
                    immediate = AndroidVpnServiceCleanupAdmission.Rejected(terminal)
                    null
                }

                tasks.size >= capacity -> {
                    val terminal = rejectedTerminalLocked(
                        spec = spec,
                        kind = AndroidVpnServiceCleanupTerminalKind.RejectedCapacity,
                        detail = "VPN Service cleanup owner capacity is exhausted",
                    )
                    rejectedCount += 1
                    immediate = AndroidVpnServiceCleanupAdmission.Rejected(terminal)
                    null
                }

                else -> createTaskLocked(spec).also { created -> tasks[spec.key] = created }
            }
        }
        immediate?.let { admission ->
            if (admission is AndroidVpnServiceCleanupAdmission.Rejected) {
                reportTerminal(admission.terminal, spec)
            }
            return admission
        }
        checkNotNull(task)

        installTotalDeadline(task)?.let { terminal ->
            return AndroidVpnServiceCleanupAdmission.Rejected(terminal)
        }
        submitAttempt(task)?.let { terminal ->
            return AndroidVpnServiceCleanupAdmission.Rejected(terminal)
        }
        return AndroidVpnServiceCleanupAdmission.Accepted(task.ticket)
    }

    /** Signals only one exact logical ticket; an early signal is retained until that task waits. */
    fun signal(
        ticket: AndroidVpnServiceCleanupTaskTicket,
        signal: AndroidVpnServiceCleanupSignal,
    ): Boolean {
        var submit: LogicalTask? = null
        val accepted = synchronized(lock) {
            val task = findTaskLocked(ticket) ?: return@synchronized false
            if (
                task.phase == AndroidVpnServiceCleanupPhase.RetryWaiting &&
                task.waitingSignal == signal
            ) {
                task.waitingSignal = null
                task.phase = AndroidVpnServiceCleanupPhase.Reserved
                submit = task
            } else {
                task.pendingSignals += signal
            }
            true
        }
        submit?.let(::submitAttempt)
        return accepted
    }

    fun snapshot(): AndroidVpnServiceCleanupAsyncSnapshot = synchronized(lock) {
        AndroidVpnServiceCleanupAsyncSnapshot(
            lifecycle = lifecycle,
            ownerGeneration = ownerGeneration,
            nextTaskID = nextTaskID,
            tasks = tasks.values.map { task -> task.snapshot() },
            lastTerminal = lastTerminal,
            recentDurableTerminals = recentDurableTerminals.toList(),
            lastLateOutcome = lastLateOutcome,
            coalescedCount = coalescedCount,
            rejectedCount = rejectedCount,
            startTimeoutCount = startTimeoutCount,
            totalTimeoutCount = totalTimeoutCount,
            lateCompletionCount = lateCompletionCount,
            deadlineCancellationFailureCount = deadlineCancellationFailureCount,
            terminalObserverFailureCount = terminalObserverFailureCount,
        )
    }

    /** Test-only teardown. Production owns this object and its lanes until process death. */
    fun closeForTests(timeoutMs: Long = DEFAULT_CLOSE_TIMEOUT_MS): Boolean {
        require(timeoutMs >= 0) { "VPN Service cleanup close timeout must not be negative" }
        val budget = CloseBudget(timeoutMs)
        val effects = synchronized(lock) {
            if (lifecycle == AndroidVpnServiceCleanupLifecycle.Closed) {
                emptyList()
            } else {
                val terminalEffects = tasks.values.toList().mapNotNull { task ->
                    terminalizeLocked(
                        task = task,
                        kind = if (task.phase == AndroidVpnServiceCleanupPhase.Running) {
                            AndroidVpnServiceCleanupTerminalKind.ClosedOutcomeUnknown
                        } else {
                            AndroidVpnServiceCleanupTerminalKind.ClosedBeforeStart
                        },
                        detail = "VPN Service cleanup owner closed",
                    )
                }
                lifecycle = AndroidVpnServiceCleanupLifecycle.Closed
                check(ownerGeneration < Long.MAX_VALUE) {
                    "VPN Service cleanup owner generation exhausted"
                }
                ownerGeneration += 1
                terminalEffects
            }
        }
        var clean = true
        effects.forEach { effect ->
            if (!applyTerminalEffect(effect, budget.remainingMs())) clean = false
        }
        val dropped = try {
            execution.shutdownNow()
        } catch (_: Throwable) {
            clean = false
            emptyList()
        }
        dropped.forEach { runnable ->
            try {
                (runnable as? AndroidBoundedAsyncTask)?.cancelBeforeRun()
            } catch (_: Throwable) {
                clean = false
            }
        }
        try {
            deadlines.shutdownNow()
        } catch (_: Throwable) {
            clean = false
        }
        val executionDone = try {
            execution.awaitTermination(budget.remainingMs())
        } catch (_: Throwable) {
            false
        }
        val deadlinesDone = try {
            deadlines.awaitTermination(budget.remainingMs())
        } catch (_: Throwable) {
            false
        }
        return clean && executionDone && deadlinesDone
    }

    private fun createTaskLocked(spec: AndroidVpnServiceCleanupTaskSpec): LogicalTask {
        check(nextTaskID < Long.MAX_VALUE) { "VPN Service cleanup task ID exhausted" }
        val admitted = elapsedMs()
        require(admitted >= 0) { "VPN Service cleanup monotonic clock is invalid" }
        nextTaskID += 1
        return LogicalTask(
            ticket = AndroidVpnServiceCleanupTaskTicket(nextTaskID, ownerGeneration),
            spec = spec,
            admittedElapsedMs = admitted,
            totalDeadlineElapsedMs = saturatedAdd(admitted, spec.totalTimeoutMs),
        )
    }

    private fun rejectedTerminalLocked(
        spec: AndroidVpnServiceCleanupTaskSpec,
        kind: AndroidVpnServiceCleanupTerminalKind,
        detail: String,
    ): AndroidVpnServiceCleanupTerminal {
        check(nextTaskID < Long.MAX_VALUE) { "VPN Service cleanup task ID exhausted" }
        nextTaskID += 1
        val now = elapsedMs().coerceAtLeast(0)
        return AndroidVpnServiceCleanupTerminal(
            ticket = AndroidVpnServiceCleanupTaskTicket(nextTaskID, ownerGeneration),
            key = spec.key,
            kind = kind,
            admittedElapsedMs = now,
            terminalElapsedMs = now,
            attemptCount = 0,
            coalescedAdmissions = 0,
            detail = detail,
            requiresProcessRestart = androidVpnServiceCleanupRequiresProcessRestart(
                spec.key,
                kind,
            ),
        ).also(::rememberTerminalLocked)
    }

    /** Installs the original absolute total deadline without renewing bootstrap time. */
    private fun installTotalDeadline(task: LogicalTask): AndroidVpnServiceCleanupTerminal? {
        var expiredEffect: TerminalEffect? = null
        val remainingMs = synchronized(lock) {
            if (!isActiveLocked(task)) {
                return@synchronized null
            }
            val remaining = task.totalDeadlineElapsedMs - elapsedMs().coerceAtLeast(0)
            if (remaining <= 0) {
                totalTimeoutCount += 1
                expiredEffect = terminalizeLocked(
                    task = task,
                    kind = AndroidVpnServiceCleanupTerminalKind.TotalDeadlineExceeded,
                    detail = "VPN Service cleanup exceeded its total deadline during bootstrap",
                )
                null
            } else {
                remaining
            }
        }
        expiredEffect?.let { effect ->
            applyTerminalEffect(effect)
            return effect.terminal
        }
        if (remainingMs == null) return synchronized(lock) { task.terminal }

        val handle = try {
            deadlines.schedule(remainingMs) { expireTotal(task) }
        } catch (_: Throwable) {
            null
        }
        if (handle == null) {
            incrementRejected()
            return terminalize(
                task,
                AndroidVpnServiceCleanupTerminalKind.RejectedDeadlineLane,
                "VPN Service cleanup total deadline lane rejected the task",
            )
        }
        val cancel = synchronized(lock) {
            if (!isActiveLocked(task)) {
                true
            } else {
                check(task.totalDeadline == null) {
                    "VPN Service cleanup total deadline was already installed"
                }
                task.totalDeadline = handle
                false
            }
        }
        if (cancel) safeCancelDeadline(handle)
        return synchronized(lock) { task.terminal }
    }

    /**
     * Creates and submits one fresh physical runnable. The logical ticket and total deadline remain
     * unchanged across start-timeout and typed retry continuations.
     */
    private fun submitAttempt(
        task: LogicalTask,
    ): AndroidVpnServiceCleanupTerminal? = synchronized(submissionLock) {
        submitAttemptSerially(task)
    }

    private fun submitAttemptSerially(
        task: LogicalTask,
    ): AndroidVpnServiceCleanupTerminal? {
        var expiredEffect: TerminalEffect? = null
        val attempt = synchronized(lock) {
            if (!isActiveLocked(task) || task.phase != AndroidVpnServiceCleanupPhase.Reserved) {
                return@synchronized null
            }
            if (elapsedMs().coerceAtLeast(0) >= task.totalDeadlineElapsedMs) {
                totalTimeoutCount += 1
                expiredEffect = terminalizeLocked(
                    task,
                    AndroidVpnServiceCleanupTerminalKind.TotalDeadlineExceeded,
                    "VPN Service cleanup exceeded its total deadline before submission",
                )
                null
            } else {
                check(task.attemptCount < Long.MAX_VALUE) {
                    "VPN Service cleanup attempt ID exhausted"
                }
                task.attemptCount += 1
                AttemptTask(task, task.attemptCount).also { created ->
                    task.activeAttempt = created
                }
            }
        }
        expiredEffect?.let {
            applyTerminalEffect(it)
            return it.terminal
        }
        if (attempt == null) return synchronized(lock) { task.terminal }

        val remainingTotal = synchronized(lock) {
            (task.totalDeadlineElapsedMs - elapsedMs().coerceAtLeast(0)).coerceAtLeast(0)
        }
        val startDelay = minOf(task.spec.startTimeoutMs, remainingTotal)
        val startHandle = try {
            deadlines.schedule(startDelay) { expireStart(task, attempt) }
        } catch (_: Throwable) {
            null
        }
        if (startHandle == null) {
            attempt.cancelLocallyBeforeRun()
            incrementRejected()
            return terminalize(
                task,
                AndroidVpnServiceCleanupTerminalKind.RejectedDeadlineLane,
                "VPN Service cleanup start deadline lane rejected the attempt",
            )
        }
        val cancelStart = synchronized(lock) {
            if (!isActiveLocked(task) || task.activeAttempt !== attempt) {
                true
            } else {
                check(task.startDeadline == null) {
                    "VPN Service cleanup start deadline was already installed"
                }
                task.startDeadline = startHandle
                false
            }
        }
        if (cancelStart) {
            safeCancelDeadline(startHandle)
            attempt.cancelLocallyBeforeRun()
            return synchronized(lock) { task.terminal }
        }

        val submitted = try {
            execution.execute(attempt)
            true
        } catch (_: RejectedExecutionException) {
            false
        } catch (_: Throwable) {
            false
        }
        if (!submitted) {
            val stillOwned = synchronized(lock) {
                isActiveLocked(task) &&
                    task.activeAttempt === attempt &&
                    task.phase in setOf(
                        AndroidVpnServiceCleanupPhase.Reserved,
                        AndroidVpnServiceCleanupPhase.Accepted,
                    )
            }
            if (stillOwned) {
                attempt.cancelLocallyBeforeRun()
                incrementRejected()
                return terminalize(
                    task,
                    AndroidVpnServiceCleanupTerminalKind.RejectedExecutor,
                    "VPN Service cleanup execution lane rejected the attempt",
                )
            }
            return null
        }

        synchronized(lock) {
            if (
                isActiveLocked(task) &&
                task.activeAttempt === attempt &&
                task.phase == AndroidVpnServiceCleanupPhase.Reserved
            ) {
                task.phase = AndroidVpnServiceCleanupPhase.Accepted
            }
        }
        return null
    }

    private fun beginAttempt(task: LogicalTask, attempt: AttemptTask): Boolean {
        val startHandle = synchronized(lock) {
            if (
                lifecycle != AndroidVpnServiceCleanupLifecycle.Open ||
                !isActiveLocked(task) ||
                task.activeAttempt !== attempt ||
                task.phase !in setOf(
                    AndroidVpnServiceCleanupPhase.Reserved,
                    AndroidVpnServiceCleanupPhase.Accepted,
                )
            ) {
                return@synchronized null
            }
            task.phase = AndroidVpnServiceCleanupPhase.Running
            task.startDeadline.also { task.startDeadline = null }
        } ?: return false
        safeCancelDeadline(startHandle)
        return true
    }

    private fun completeAttempt(
        task: LogicalTask,
        attempt: AttemptTask,
        result: AndroidVpnServiceCleanupAttemptResult,
    ) {
        val outcome = result.outcomeKind()
        var effect: TerminalEffect? = null
        var retry: RetryContinuation? = null
        var submit = false
        synchronized(lock) {
            if (
                !isActiveLocked(task) ||
                task.activeAttempt !== attempt ||
                task.phase != AndroidVpnServiceCleanupPhase.Running
            ) {
                lateCompletionCount += 1
                lastLateOutcome = outcome
                return
            }
            when (result) {
                AndroidVpnServiceCleanupAttemptResult.Completed -> {
                    effect = terminalizeLocked(
                        task,
                        AndroidVpnServiceCleanupTerminalKind.Succeeded,
                        "VPN Service cleanup completed",
                    )
                }

                is AndroidVpnServiceCleanupAttemptResult.FailedPermanent -> {
                    effect = terminalizeLocked(
                        task = task,
                        kind = AndroidVpnServiceCleanupTerminalKind.FailedPermanent,
                        detail = result.detail,
                        requiresProcessRestart = result.requiresProcessRestart,
                    )
                }

                is AndroidVpnServiceCleanupAttemptResult.RetryAfter -> {
                    task.activeAttempt = null
                    task.phase = AndroidVpnServiceCleanupPhase.RetryWaiting
                    task.waitingSignal = null
                    check(task.retryGeneration < Long.MAX_VALUE) {
                        "VPN Service cleanup retry generation exhausted"
                    }
                    task.retryGeneration += 1
                    retry = RetryContinuation(
                        task = task,
                        generation = task.retryGeneration,
                        delayMs = result.delayMs,
                    )
                }

                is AndroidVpnServiceCleanupAttemptResult.AwaitSignal -> {
                    task.activeAttempt = null
                    if (task.pendingSignals.remove(result.signal)) {
                        task.waitingSignal = null
                        task.phase = AndroidVpnServiceCleanupPhase.Reserved
                        submit = true
                    } else {
                        task.waitingSignal = result.signal
                        task.phase = AndroidVpnServiceCleanupPhase.RetryWaiting
                    }
                }
            }
        }
        effect?.let {
            applyTerminalEffect(it)
            return
        }
        retry?.let(::scheduleRetry)
        if (submit) submitAttempt(task)
    }

    private fun scheduleRetry(continuation: RetryContinuation) {
        val remaining = synchronized(lock) {
            if (
                !isActiveLocked(continuation.task) ||
                continuation.task.phase != AndroidVpnServiceCleanupPhase.RetryWaiting ||
                continuation.task.retryGeneration != continuation.generation
            ) {
                return
            }
            (continuation.task.totalDeadlineElapsedMs - elapsedMs().coerceAtLeast(0))
                .coerceAtLeast(0)
        }
        if (remaining == 0L) {
            expireTotal(continuation.task)
            return
        }
        val delay = minOf(continuation.delayMs, remaining)
        val handle = try {
            deadlines.schedule(delay) {
                resumeRetry(continuation.task, continuation.generation)
            }
        } catch (_: Throwable) {
            null
        }
        if (handle == null) {
            incrementRejected()
            terminalize(
                continuation.task,
                AndroidVpnServiceCleanupTerminalKind.RejectedDeadlineLane,
                "VPN Service cleanup retry deadline lane rejected the continuation",
            )
            return
        }
        val cancel = synchronized(lock) {
            if (
                !isActiveLocked(continuation.task) ||
                continuation.task.phase != AndroidVpnServiceCleanupPhase.RetryWaiting ||
                continuation.task.retryGeneration != continuation.generation
            ) {
                true
            } else {
                check(continuation.task.retryDeadline == null) {
                    "VPN Service cleanup retry deadline was already installed"
                }
                continuation.task.retryDeadline = handle
                false
            }
        }
        if (cancel) safeCancelDeadline(handle)
    }

    private fun resumeRetry(task: LogicalTask, generation: Long) {
        val submit = synchronized(lock) {
            if (
                !isActiveLocked(task) ||
                task.phase != AndroidVpnServiceCleanupPhase.RetryWaiting ||
                task.retryGeneration != generation ||
                task.waitingSignal != null
            ) {
                false
            } else {
                task.retryDeadline = null
                task.phase = AndroidVpnServiceCleanupPhase.Reserved
                true
            }
        }
        if (submit) submitAttempt(task)
    }

    /** A pending start timeout retries the exact logical task; it never overlaps a running attempt. */
    private fun expireStart(task: LogicalTask, attempt: AttemptTask) {
        var retry = false
        var effect: TerminalEffect? = null
        synchronized(lock) {
            if (
                !isActiveLocked(task) ||
                task.activeAttempt !== attempt ||
                task.phase !in setOf(
                    AndroidVpnServiceCleanupPhase.Reserved,
                    AndroidVpnServiceCleanupPhase.Accepted,
                )
            ) {
                return
            }
            task.startDeadline = null
            startTimeoutCount += 1
            if (task.attemptCount < task.spec.maxStartAttempts) {
                task.activeAttempt = null
                task.phase = AndroidVpnServiceCleanupPhase.Reserved
                retry = true
            } else {
                effect = terminalizeLocked(
                    task,
                    AndroidVpnServiceCleanupTerminalKind.StartRetryBudgetExhausted,
                    "VPN Service cleanup start retry budget is exhausted",
                )
            }
        }
        runCatching { execution.remove(attempt) }
        attempt.cancelLocallyBeforeRun()
        effect?.let {
            applyTerminalEffect(it)
            return
        }
        if (retry) submitAttempt(task)
    }

    private fun expireTotal(task: LogicalTask) {
        val effect = synchronized(lock) {
            if (!isActiveLocked(task)) return
            totalTimeoutCount += 1
            terminalizeLocked(
                task = task,
                kind = if (task.phase == AndroidVpnServiceCleanupPhase.Running) {
                    AndroidVpnServiceCleanupTerminalKind.TimedOutOutcomeUnknown
                } else {
                    AndroidVpnServiceCleanupTerminalKind.TotalDeadlineExceeded
                },
                detail = "VPN Service cleanup exceeded its total deadline",
                requiresProcessRestart =
                    task.phase == AndroidVpnServiceCleanupPhase.Running &&
                        task.spec.key is AndroidVpnServiceCleanupKey.DurableRetirement,
            )
        } ?: return
        applyTerminalEffect(effect)
        val attempt = effect.activeAttempt ?: return
        if (effect.phase == AndroidVpnServiceCleanupPhase.Running) {
            attempt.interruptIfRunning()
            when (runCatching { execution.recoverAfterUnresponsiveTask(attempt) }.getOrNull()) {
                AndroidBoundedAsyncRecoveryResult.Exhausted -> exhaustPendingTasks()
                AndroidBoundedAsyncRecoveryResult.NotRunning,
                AndroidBoundedAsyncRecoveryResult.Rotated,
                null,
                -> Unit
            }
        } else {
            runCatching { execution.remove(attempt) }
            attempt.cancelLocallyBeforeRun()
        }
    }

    private fun exhaustPendingTasks() {
        val effects = synchronized(lock) {
            tasks.values.toList().mapNotNull { task ->
                if (task.phase == AndroidVpnServiceCleanupPhase.Running) {
                    null
                } else {
                    terminalizeLocked(
                        task = task,
                        kind = AndroidVpnServiceCleanupTerminalKind.OwnerExhausted,
                        detail = "VPN Service cleanup execution supervision is exhausted",
                        requiresProcessRestart =
                            task.spec.key is AndroidVpnServiceCleanupKey.DurableRetirement,
                    )
                }
            }
        }
        effects.forEach { effect ->
            applyTerminalEffect(effect)
            effect.activeAttempt?.let { attempt ->
                runCatching { execution.remove(attempt) }
                attempt.cancelLocallyBeforeRun()
            }
        }
    }

    private fun onAttemptDropped(task: LogicalTask, attempt: AttemptTask) {
        val effect = synchronized(lock) {
            if (
                !isActiveLocked(task) ||
                task.activeAttempt !== attempt ||
                task.phase !in setOf(
                    AndroidVpnServiceCleanupPhase.Reserved,
                    AndroidVpnServiceCleanupPhase.Accepted,
                )
            ) {
                return
            }
            rejectedCount += 1
            terminalizeLocked(
                task,
                AndroidVpnServiceCleanupTerminalKind.RejectedExecutor,
                "VPN Service cleanup attempt was dropped before execution",
            )
        } ?: return
        applyTerminalEffect(effect)
    }

    private fun terminalize(
        task: LogicalTask,
        kind: AndroidVpnServiceCleanupTerminalKind,
        detail: String,
        requiresProcessRestart: Boolean = false,
    ): AndroidVpnServiceCleanupTerminal? {
        val effect = synchronized(lock) {
            terminalizeLocked(task, kind, detail, requiresProcessRestart)
        } ?: return null
        applyTerminalEffect(effect)
        return effect.terminal
    }

    private fun terminalizeLocked(
        task: LogicalTask,
        kind: AndroidVpnServiceCleanupTerminalKind,
        detail: String,
        requiresProcessRestart: Boolean = false,
    ): TerminalEffect? {
        if (!isActiveLocked(task) || task.terminal != null) return null
        val phase = task.phase
        val terminal = AndroidVpnServiceCleanupTerminal(
            ticket = task.ticket,
            key = task.spec.key,
            kind = kind,
            admittedElapsedMs = task.admittedElapsedMs,
            terminalElapsedMs = elapsedMs().coerceAtLeast(task.admittedElapsedMs),
            attemptCount = task.attemptCount,
            coalescedAdmissions = task.coalescedAdmissions,
            detail = AndroidRuntimeApplyOutcome.sanitizeError(detail),
            requiresProcessRestart = androidVpnServiceCleanupRequiresProcessRestart(
                task.spec.key,
                kind,
                requiresProcessRestart,
            ),
        )
        task.terminal = terminal
        check(tasks.remove(task.spec.key) === task) {
            "VPN Service cleanup task owner changed during terminalization"
        }
        rememberTerminalLocked(terminal)
        return TerminalEffect(
            task = task,
            terminal = terminal,
            phase = phase,
            activeAttempt = task.activeAttempt,
            deadlines = listOfNotNull(
                task.totalDeadline,
                task.startDeadline,
                task.retryDeadline,
            ),
        ).also {
            task.totalDeadline = null
            task.startDeadline = null
            task.retryDeadline = null
            task.waitingSignal = null
        }
    }

    private fun applyTerminalEffect(
        effect: TerminalEffect,
        cancellationTimeoutMs: Long = DEADLINE_CANCELLATION_TIMEOUT_MS,
    ): Boolean {
        var clean = true
        try {
            effect.deadlines.forEach { deadline ->
                if (!safeCancelDeadline(deadline, cancellationTimeoutMs)) clean = false
            }
        } finally {
            reportTerminal(effect.terminal, effect.task.spec)
        }
        return clean
    }

    private fun safeCancelDeadline(
        handle: AndroidBoundedDeadlineHandle,
        timeoutMs: Long = DEADLINE_CANCELLATION_TIMEOUT_MS,
    ): Boolean = try {
        handle.cancelAndAwait(timeoutMs).also { settled ->
            if (!settled) incrementDeadlineCancellationFailure()
        }
    } catch (_: Throwable) {
        incrementDeadlineCancellationFailure()
        false
    }

    private fun reportTerminal(
        terminal: AndroidVpnServiceCleanupTerminal,
        spec: AndroidVpnServiceCleanupTaskSpec,
    ) {
        try {
            terminalObserver(terminal)
        } catch (_: Throwable) {
            incrementTerminalObserverFailure()
        }
        try {
            spec.terminalObserver(terminal)
        } catch (_: Throwable) {
            incrementTerminalObserverFailure()
        }
    }

    /** Caller holds [lock], or is still inside admission's locked rejection branch. */
    private fun rememberTerminalLocked(terminal: AndroidVpnServiceCleanupTerminal) {
        lastTerminal = terminal
        if (terminal.key !is AndroidVpnServiceCleanupKey.DurableRetirement) return
        if (recentDurableTerminals.size == RECENT_DURABLE_TERMINAL_CAPACITY) {
            recentDurableTerminals.removeFirst()
        }
        recentDurableTerminals.addLast(terminal)
    }

    private fun isAttemptActive(task: LogicalTask, attempt: AttemptTask): Boolean =
        synchronized(lock) {
            lifecycle == AndroidVpnServiceCleanupLifecycle.Open &&
                isActiveLocked(task) &&
                task.activeAttempt === attempt &&
                task.phase == AndroidVpnServiceCleanupPhase.Running
        }

    private fun isActiveLocked(task: LogicalTask): Boolean =
        lifecycle == AndroidVpnServiceCleanupLifecycle.Open &&
            tasks[task.spec.key] === task &&
            task.terminal == null

    private fun findTaskLocked(ticket: AndroidVpnServiceCleanupTaskTicket): LogicalTask? =
        tasks.values.firstOrNull { it.ticket == ticket }

    private fun incrementRejected() = synchronized(lock) { rejectedCount += 1 }

    private fun incrementDeadlineCancellationFailure() = synchronized(lock) {
        deadlineCancellationFailureCount += 1
    }

    private fun incrementTerminalObserverFailure() = synchronized(lock) {
        terminalObserverFailureCount += 1
    }

    private fun AndroidVpnServiceCleanupAttemptResult.outcomeKind():
        AndroidVpnServiceCleanupAttemptOutcomeKind = when (this) {
        AndroidVpnServiceCleanupAttemptResult.Completed ->
            AndroidVpnServiceCleanupAttemptOutcomeKind.Completed
        is AndroidVpnServiceCleanupAttemptResult.RetryAfter ->
            AndroidVpnServiceCleanupAttemptOutcomeKind.RetryAfter
        is AndroidVpnServiceCleanupAttemptResult.AwaitSignal ->
            AndroidVpnServiceCleanupAttemptOutcomeKind.AwaitSignal
        is AndroidVpnServiceCleanupAttemptResult.FailedPermanent ->
            AndroidVpnServiceCleanupAttemptOutcomeKind.FailedPermanent
    }

    private fun LogicalTask.snapshot() = AndroidVpnServiceCleanupTaskSnapshot(
        ticket = ticket,
        key = spec.key,
        phase = phase,
        admittedElapsedMs = admittedElapsedMs,
        totalDeadlineElapsedMs = totalDeadlineElapsedMs,
        attemptCount = attemptCount,
        coalescedAdmissions = coalescedAdmissions,
        waitingSignal = waitingSignal,
        pendingSignals = pendingSignals.toSet(),
    )

    private inner class AttemptTask(
        val logicalTask: LogicalTask,
        val attemptID: Long,
    ) : AndroidBoundedAsyncTask {
        private val workerState = AtomicReference(WorkerState.Pending)
        private val executionLane = AtomicReference<ThreadPoolExecutor?>()
        private val runner = AtomicReference<Thread?>()

        override fun run() {
            if (!workerState.compareAndSet(WorkerState.Pending, WorkerState.Running)) return
            val thread = Thread.currentThread()
            runner.set(thread)
            try {
                if (!beginAttempt(logicalTask, this)) return
                val result = try {
                    logicalTask.spec.executeAttempt(
                        AndroidVpnServiceCleanupAttemptContext(
                            ticket = logicalTask.ticket,
                            key = logicalTask.spec.key,
                            attemptID = attemptID,
                            permit = AndroidVpnServiceCleanupExecutionPermit {
                                isAttemptActive(logicalTask, this)
                            },
                        ),
                    )
                } catch (failure: Throwable) {
                    AndroidVpnServiceCleanupAttemptResult.FailedPermanent(
                        detail = "VPN Service cleanup worker failed",
                        failure = failure,
                        requiresProcessRestart =
                            logicalTask.spec.key is
                                AndroidVpnServiceCleanupKey.DurableRetirement,
                    )
                }
                completeAttempt(logicalTask, this, result)
            } finally {
                runner.compareAndSet(thread, null)
                workerState.set(WorkerState.Finished)
                execution.taskFinished(this)
            }
        }

        override fun bindExecutionLane(lane: ThreadPoolExecutor) {
            executionLane.set(lane)
        }

        override fun executionLane(): ThreadPoolExecutor? = executionLane.get()

        override fun isPendingBeforeRun(): Boolean = workerState.get() == WorkerState.Pending

        override fun isRunning(): Boolean = workerState.get() == WorkerState.Running

        override fun cancelBeforeRun() {
            if (workerState.compareAndSet(WorkerState.Pending, WorkerState.Cancelled)) {
                onAttemptDropped(logicalTask, this)
            }
        }

        fun cancelLocallyBeforeRun() {
            workerState.compareAndSet(WorkerState.Pending, WorkerState.Cancelled)
        }

        override fun interruptIfRunning() {
            if (isRunning()) runner.get()?.interrupt()
        }
    }

    private inner class LogicalTask(
        val ticket: AndroidVpnServiceCleanupTaskTicket,
        val spec: AndroidVpnServiceCleanupTaskSpec,
        val admittedElapsedMs: Long,
        val totalDeadlineElapsedMs: Long,
        var phase: AndroidVpnServiceCleanupPhase = AndroidVpnServiceCleanupPhase.Reserved,
        var attemptCount: Long = 0,
        var coalescedAdmissions: Long = 0,
        var retryGeneration: Long = 0,
        var waitingSignal: AndroidVpnServiceCleanupSignal? = null,
        val pendingSignals: MutableSet<AndroidVpnServiceCleanupSignal> = linkedSetOf(),
        var totalDeadline: AndroidBoundedDeadlineHandle? = null,
        var startDeadline: AndroidBoundedDeadlineHandle? = null,
        var retryDeadline: AndroidBoundedDeadlineHandle? = null,
        var activeAttempt: AttemptTask? = null,
        var terminal: AndroidVpnServiceCleanupTerminal? = null,
    )

    private data class RetryContinuation(
        val task: LogicalTask,
        val generation: Long,
        val delayMs: Long,
    )

    private data class TerminalEffect(
        val task: LogicalTask,
        val terminal: AndroidVpnServiceCleanupTerminal,
        val phase: AndroidVpnServiceCleanupPhase,
        val activeAttempt: AttemptTask?,
        val deadlines: List<AndroidBoundedDeadlineHandle>,
    )

    private class CloseBudget(timeoutMs: Long) {
        private val timeoutNanos = TimeUnit.MILLISECONDS.toNanos(timeoutMs)
        private val startedAtNanos = System.nanoTime()

        fun remainingMs(): Long {
            val elapsedNanos = (System.nanoTime() - startedAtNanos).coerceAtLeast(0)
            val remainingNanos = (timeoutNanos - elapsedNanos).coerceAtLeast(0)
            return TimeUnit.NANOSECONDS.toMillis(remainingNanos)
        }
    }

    private enum class WorkerState {
        Pending,
        Running,
        Finished,
        Cancelled,
    }

    private companion object {
        const val DEFAULT_CAPACITY = 2
        const val DEFAULT_CLOSE_TIMEOUT_MS = 2_000L
        const val DEADLINE_CANCELLATION_TIMEOUT_MS = 1_000L
        const val RECENT_DURABLE_TERMINAL_CAPACITY = 8

        fun saturatedAdd(value: Long, increment: Long): Long =
            if (value > Long.MAX_VALUE - increment) Long.MAX_VALUE else value + increment
    }
}

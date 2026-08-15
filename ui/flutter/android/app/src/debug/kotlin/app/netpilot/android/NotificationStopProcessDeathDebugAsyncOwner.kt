package app.netpilot.android

import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference

internal enum class NotificationStopProcessDeathDebugOperation(
    val wireName: String,
) {
    Arm("arm"),
    Cleanup("cleanup"),
    Dispatch("dispatch"),
    Probe("probe"),
    ;

    companion object {
        fun fromWireName(value: String?): NotificationStopProcessDeathDebugOperation? =
            entries.singleOrNull { it.wireName == value }
    }
}

internal data class NotificationStopProcessDeathDebugWorkKey(
    val operation: NotificationStopProcessDeathDebugOperation,
    val scenarioToken: String,
) {
    init {
        require(SCENARIO_TOKEN_PATTERN.matches(scenarioToken)) {
            "notification Stop process-death scenario token is invalid"
        }
    }

    private companion object {
        val SCENARIO_TOKEN_PATTERN = Regex("[0-9a-f]{32}")
    }
}

internal data class NotificationStopProcessDeathDebugTaskTicket(
    val taskID: Long,
    val ownerGeneration: Long,
    val key: NotificationStopProcessDeathDebugWorkKey,
) {
    init {
        require(taskID > 0 && ownerGeneration > 0) {
            "notification Stop debug task ticket is invalid"
        }
    }
}

internal fun interface NotificationStopProcessDeathDebugExecutionPermit {
    fun canContinue(): Boolean
}

internal data class NotificationStopProcessDeathDebugOutcome(
    val value: String,
    val evidenceFile: String? = null,
    val evidence: String? = null,
) {
    init {
        require(value.isNotBlank()) { "notification Stop debug outcome is blank" }
        require((evidenceFile == null) == (evidence == null)) {
            "notification Stop debug evidence file and document must be paired"
        }
    }
}

internal data class NotificationStopProcessDeathDebugWorkRequest(
    val key: NotificationStopProcessDeathDebugWorkKey,
    val execute:
        (NotificationStopProcessDeathDebugExecutionPermit) ->
            NotificationStopProcessDeathDebugOutcome,
)

internal fun interface NotificationStopProcessDeathDebugTaskCompletion {
    fun finish()
}

internal enum class NotificationStopProcessDeathDebugTaskPhase {
    Pending,
    Running,
}

internal enum class NotificationStopProcessDeathDebugTerminalKind {
    Success,
    ExecuteFailed,
    RejectedCapacity,
    RejectedDeadlineLane,
    RejectedExecutor,
    ExpiredBeforeStart,
    TimedOutUnknown,
    StoppedBeforeStart,
    StoppedOutcomeUnknown,
    OwnerExhausted,
    EvidenceFailed,
    CompletionFailed,
    ClosedBeforeStart,
    ClosedOutcomeUnknown,
}

internal data class NotificationStopProcessDeathDebugTerminal(
    val ticket: NotificationStopProcessDeathDebugTaskTicket,
    val kind: NotificationStopProcessDeathDebugTerminalKind,
    val phase: NotificationStopProcessDeathDebugTaskPhase,
    val admittedElapsedMs: Long,
    val terminalElapsedMs: Long,
    val timeoutMs: Long,
    val outcomeKnown: Boolean,
    val detail: String,
    val failure: Throwable? = null,
)

internal sealed interface NotificationStopProcessDeathDebugAdmission {
    data class Accepted(
        val ticket: NotificationStopProcessDeathDebugTaskTicket,
    ) : NotificationStopProcessDeathDebugAdmission

    data class Rejected(
        val terminal: NotificationStopProcessDeathDebugTerminal,
    ) : NotificationStopProcessDeathDebugAdmission
}

internal data class NotificationStopProcessDeathDebugTaskSnapshot(
    val ticket: NotificationStopProcessDeathDebugTaskTicket,
    val phase: NotificationStopProcessDeathDebugTaskPhase,
    val admittedElapsedMs: Long,
    val deadlineElapsedMs: Long,
)

internal data class NotificationStopProcessDeathDebugOwnerSnapshot(
    val ownerGeneration: Long,
    val nextTaskID: Long,
    val active: NotificationStopProcessDeathDebugTaskSnapshot?,
    val lastTerminal: NotificationStopProcessDeathDebugTerminal?,
    val lateCompletionCount: Long,
    val rejectedCount: Long,
    val timeoutCount: Long,
    val supervisionExhausted: Boolean,
    val closed: Boolean,
)

internal interface NotificationStopProcessDeathDebugExecutionPort {
    fun execute(task: AndroidBoundedAsyncTask)

    fun remove(task: AndroidBoundedAsyncTask): Boolean

    fun recoverAfterUnresponsiveTask(
        task: AndroidBoundedAsyncTask,
    ): AndroidBoundedAsyncRecoveryResult

    fun taskFinished(task: AndroidBoundedAsyncTask)

    fun shutdownNow(): List<Runnable>

    fun awaitTermination(timeoutMs: Long): Boolean
}

internal interface NotificationStopProcessDeathDebugDeadlinePort {
    fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle?

    fun shutdownNow()

    fun awaitTermination(timeoutMs: Long): Boolean
}

internal interface NotificationStopProcessDeathDebugSettlementPort {
    fun execute(action: () -> Unit): Boolean

    fun shutdownNow()

    fun awaitTermination(timeoutMs: Long): Boolean
}

internal class NotificationStopProcessDeathDebugBoundedExecutionPort(
    private val lane: AndroidBoundedReplaceableExecutionLane =
        AndroidBoundedReplaceableExecutionLane(
            threadName = "netpilot-notification-stop-process-death-debug",
            queueCapacity = 1,
            maxLiveRetiredLanes = 1,
        ),
) : NotificationStopProcessDeathDebugExecutionPort {
    override fun execute(task: AndroidBoundedAsyncTask) = lane.execute(task)

    override fun remove(task: AndroidBoundedAsyncTask): Boolean = lane.remove(task)

    override fun recoverAfterUnresponsiveTask(
        task: AndroidBoundedAsyncTask,
    ): AndroidBoundedAsyncRecoveryResult = lane.recoverAfterUnresponsiveTask(task)

    override fun taskFinished(task: AndroidBoundedAsyncTask) = lane.taskFinished(task)

    override fun shutdownNow(): List<Runnable> = lane.shutdownNow()

    override fun awaitTermination(timeoutMs: Long): Boolean = lane.awaitTermination(timeoutMs)
}

internal class NotificationStopProcessDeathDebugBoundedDeadlinePort(
    private val lane: AndroidBoundedDeadlineLane = AndroidBoundedDeadlineLane(
        name = "netpilot-notification-stop-process-death-debug-deadline",
        capacity = 1,
    ),
) : NotificationStopProcessDeathDebugDeadlinePort {
    override fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle? = lane.schedule(delayMs, action)

    override fun shutdownNow() = lane.shutdownNow()

    override fun awaitTermination(timeoutMs: Long): Boolean = lane.awaitTermination(timeoutMs)
}

internal class NotificationStopProcessDeathDebugBoundedSettlementPort(
    private val lane: ThreadPoolExecutor = newAndroidBoundedSingleThreadLane(
        name = "netpilot-notification-stop-process-death-debug-settlement",
        queueCapacity = 1,
    ),
) : NotificationStopProcessDeathDebugSettlementPort {
    override fun execute(action: () -> Unit): Boolean = try {
        lane.execute(action)
        true
    } catch (_: RejectedExecutionException) {
        false
    } catch (_: Throwable) {
        false
    }

    override fun shutdownNow() {
        lane.shutdownNow()
    }

    override fun awaitTermination(timeoutMs: Long): Boolean =
        lane.awaitTermination(timeoutMs, java.util.concurrent.TimeUnit.MILLISECONDS)
}

/**
 * Debug-only, process-owned supervisor for the destructive notification Stop fixture.
 *
 * Exactly one task may be active. The Android JobService owns process lifetime; this owner bounds
 * execution, claims one terminal under a single lock, and prevents a timed-out worker from
 * publishing either the operation artifact or the success terminal artifact.
 */
internal class NotificationStopProcessDeathDebugAsyncOwner(
    private val execution: NotificationStopProcessDeathDebugExecutionPort,
    private val deadlines: NotificationStopProcessDeathDebugDeadlinePort,
    private val settlements: NotificationStopProcessDeathDebugSettlementPort =
        NotificationStopProcessDeathDebugBoundedSettlementPort(),
    private val elapsedMs: () -> Long,
    private val timeoutMs: Long = DEFAULT_TIMEOUT_MS,
    private val publishOutcome:
        (
            NotificationStopProcessDeathDebugWorkRequest,
            NotificationStopProcessDeathDebugTaskTicket,
            NotificationStopProcessDeathDebugOutcome,
        ) -> Unit,
    private val publishSuccessTerminal: (NotificationStopProcessDeathDebugTerminal) -> Unit,
    private val publishFailureTerminal: (NotificationStopProcessDeathDebugTerminal) -> Unit,
    private val reportReporterFailure: (String, Throwable) -> Unit,
) {
    private val admissionLock = Any()
    private val lock = Any()
    private var ownerGeneration = 1L
    private var nextTaskID = 0L
    private var active: Task? = null
    private var lastTerminal: NotificationStopProcessDeathDebugTerminal? = null
    private var lateCompletionCount = 0L
    private var rejectedCount = 0L
    private var timeoutCount = 0L
    private var supervisionExhausted = false
    private var closed = false

    init {
        require(timeoutMs > 0) { "notification Stop debug timeout must be positive" }
    }

    fun admit(
        request: NotificationStopProcessDeathDebugWorkRequest,
        completion: NotificationStopProcessDeathDebugTaskCompletion,
    ): NotificationStopProcessDeathDebugAdmission = synchronized(admissionLock) {
        admitSerially(request, completion)
    }

    private fun admitSerially(
        request: NotificationStopProcessDeathDebugWorkRequest,
        completion: NotificationStopProcessDeathDebugTaskCompletion,
    ): NotificationStopProcessDeathDebugAdmission {
        val finishOnce = FinishOnce(completion)
        val immediate = synchronized(lock) {
            when {
                closed -> rejectedLocked(
                    request.key,
                    NotificationStopProcessDeathDebugTerminalKind.ClosedBeforeStart,
                    "notification Stop debug owner is closed",
                    finishOnce,
                )
                supervisionExhausted -> rejectedLocked(
                    request.key,
                    NotificationStopProcessDeathDebugTerminalKind.OwnerExhausted,
                    "notification Stop debug execution supervision is exhausted",
                    finishOnce,
                )
                active != null -> rejectedLocked(
                    request.key,
                    NotificationStopProcessDeathDebugTerminalKind.RejectedCapacity,
                    "notification Stop debug owner capacity is exhausted",
                    finishOnce,
                )
                else -> null
            }
        }
        if (immediate != null) {
            rejectedCountSafely()
            settleFailure(immediate)
            return NotificationStopProcessDeathDebugAdmission.Rejected(immediate.terminal)
        }

        val task = synchronized(lock) {
            createTaskLocked(request, finishOnce).also { active = it }
        }
        val deadline = try {
            deadlines.schedule(timeoutMs) { expire(task) }
        } catch (_: Throwable) {
            null
        }
        if (deadline == null) {
            val effect = checkNotNull(
                claim(
                    task,
                    NotificationStopProcessDeathDebugTerminalKind.RejectedDeadlineLane,
                    "notification Stop debug deadline lane rejected the task",
                ),
            )
            rejectedCountSafely()
            settleFailure(effect)
            return NotificationStopProcessDeathDebugAdmission.Rejected(effect.terminal)
        }
        installDeadline(task, deadline)
        if (!isActive(task)) {
            rejectedCountSafely()
            return NotificationStopProcessDeathDebugAdmission.Rejected(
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
        }
        if (!submitted) {
            val effect = claim(
                task,
                NotificationStopProcessDeathDebugTerminalKind.RejectedExecutor,
                "notification Stop debug execution lane rejected the task",
            )
            if (effect != null) {
                rejectedCountSafely()
                settleFailure(effect)
                return NotificationStopProcessDeathDebugAdmission.Rejected(effect.terminal)
            }
            return NotificationStopProcessDeathDebugAdmission.Rejected(
                checkNotNull(task.terminal),
            )
        }
        return NotificationStopProcessDeathDebugAdmission.Accepted(task.ticket)
    }

    fun stop(key: NotificationStopProcessDeathDebugWorkKey): Boolean {
        val effect = synchronized(lock) {
            val task = active?.takeIf { it.request.key == key } ?: return@synchronized null
            val kind = if (task.phase == NotificationStopProcessDeathDebugTaskPhase.Running) {
                NotificationStopProcessDeathDebugTerminalKind.StoppedOutcomeUnknown
            } else {
                NotificationStopProcessDeathDebugTerminalKind.StoppedBeforeStart
            }
            claimLocked(task, kind, "notification Stop debug JobService was stopped")
        } ?: return false
        retire(effect)
        settleFailure(effect)
        return true
    }

    fun snapshot(): NotificationStopProcessDeathDebugOwnerSnapshot = synchronized(lock) {
        NotificationStopProcessDeathDebugOwnerSnapshot(
            ownerGeneration = ownerGeneration,
            nextTaskID = nextTaskID,
            active = active?.snapshot(),
            lastTerminal = lastTerminal,
            lateCompletionCount = lateCompletionCount,
            rejectedCount = rejectedCount,
            timeoutCount = timeoutCount,
            supervisionExhausted = supervisionExhausted,
            closed = closed,
        )
    }

    fun closeForTests(timeoutMs: Long = 2_000L): Boolean {
        require(timeoutMs >= 0) { "notification Stop debug close timeout must not be negative" }
        val effect = synchronized(lock) {
            if (closed) return@synchronized null
            closed = true
            ownerGeneration += 1
            active?.let { task ->
                claimLocked(
                    task,
                    if (task.phase == NotificationStopProcessDeathDebugTaskPhase.Running) {
                        NotificationStopProcessDeathDebugTerminalKind.ClosedOutcomeUnknown
                    } else {
                        NotificationStopProcessDeathDebugTerminalKind.ClosedBeforeStart
                    },
                    "notification Stop debug owner closed",
                )
            }
        }
        effect?.let {
            retire(it)
            settleFailure(it)
        }
        var clean = true
        val dropped = try {
            execution.shutdownNow()
        } catch (_: Throwable) {
            clean = false
            emptyList()
        }
        dropped.forEach { runnable ->
            runCatching { (runnable as? AndroidBoundedAsyncTask)?.cancelBeforeRun() }
                .onFailure { clean = false }
        }
        runCatching { deadlines.shutdownNow() }.onFailure { clean = false }
        runCatching { settlements.shutdownNow() }.onFailure { clean = false }
        val executionDone = runCatching { execution.awaitTermination(timeoutMs) }.getOrDefault(false)
        val deadlineDone = runCatching { deadlines.awaitTermination(timeoutMs) }.getOrDefault(false)
        val settlementDone = runCatching {
            settlements.awaitTermination(timeoutMs)
        }.getOrDefault(false)
        return clean && executionDone && deadlineDone && settlementDone
    }

    private fun createTaskLocked(
        request: NotificationStopProcessDeathDebugWorkRequest,
        completion: FinishOnce,
    ): Task {
        check(nextTaskID < Long.MAX_VALUE) { "notification Stop debug task ID exhausted" }
        val admitted = elapsedMs().coerceAtLeast(0)
        nextTaskID += 1
        return Task(
            ticket = NotificationStopProcessDeathDebugTaskTicket(
                taskID = nextTaskID,
                ownerGeneration = ownerGeneration,
                key = request.key,
            ),
            request = request,
            admittedElapsedMs = admitted,
            deadlineElapsedMs = saturatedAdd(admitted, timeoutMs),
            completion = completion,
        )
    }

    private fun rejectedLocked(
        key: NotificationStopProcessDeathDebugWorkKey,
        kind: NotificationStopProcessDeathDebugTerminalKind,
        detail: String,
        completion: FinishOnce,
    ): TerminalEffect {
        check(nextTaskID < Long.MAX_VALUE) { "notification Stop debug task ID exhausted" }
        nextTaskID += 1
        val now = elapsedMs().coerceAtLeast(0)
        val terminal = NotificationStopProcessDeathDebugTerminal(
            ticket = NotificationStopProcessDeathDebugTaskTicket(nextTaskID, ownerGeneration, key),
            kind = kind,
            phase = NotificationStopProcessDeathDebugTaskPhase.Pending,
            admittedElapsedMs = now,
            terminalElapsedMs = now,
            timeoutMs = timeoutMs,
            outcomeKnown = true,
            detail = detail,
        )
        lastTerminal = terminal
        return TerminalEffect(null, terminal, null, completion)
    }

    private fun installDeadline(task: Task, handle: AndroidBoundedDeadlineHandle) {
        val cancel = synchronized(lock) {
            if (!isActiveLocked(task)) {
                true
            } else {
                check(task.deadline == null) { "notification Stop debug deadline is duplicated" }
                task.deadline = handle
                false
            }
        }
        if (cancel) runCatching { handle.cancelAndAwait(timeoutMs) }
    }

    private fun start(task: Task): Boolean = synchronized(lock) {
        if (!isActiveLocked(task) || task.phase != NotificationStopProcessDeathDebugTaskPhase.Pending) {
            false
        } else {
            task.phase = NotificationStopProcessDeathDebugTaskPhase.Running
            true
        }
    }

    private fun completeSuccess(
        task: Task,
        outcome: NotificationStopProcessDeathDebugOutcome,
    ) {
        val effect = claim(
            task,
            NotificationStopProcessDeathDebugTerminalKind.Success,
            outcome.value,
        )
        if (effect == null) {
            recordLateCompletion()
            return
        }
        settleSuccess(effect, task.request, outcome)
    }

    private fun completeFailure(task: Task, failure: Throwable) {
        if (failure is InterruptedException) Thread.currentThread().interrupt()
        val effect = claim(
            task,
            NotificationStopProcessDeathDebugTerminalKind.ExecuteFailed,
            failure.message ?: failure.javaClass.simpleName,
            failure,
        )
        if (effect == null) {
            recordLateCompletion()
            return
        }
        settleFailure(effect)
    }

    private fun expire(task: Task) {
        val effect = synchronized(lock) {
            if (!isActiveLocked(task)) return@synchronized null
            val kind = if (task.phase == NotificationStopProcessDeathDebugTaskPhase.Running) {
                NotificationStopProcessDeathDebugTerminalKind.TimedOutUnknown
            } else {
                NotificationStopProcessDeathDebugTerminalKind.ExpiredBeforeStart
            }
            claimLocked(task, kind, "notification Stop debug task exceeded its deadline")
                ?.also { timeoutCount += 1 }
        } ?: return
        retire(effect)
        if (!settlements.execute { settleFailure(effect) }) {
            val failure = RejectedExecutionException(
                "notification Stop debug settlement lane rejected the timeout",
            )
            val failed = replaceTerminal(
                effect,
                NotificationStopProcessDeathDebugTerminalKind.EvidenceFailed,
                failure.message.orEmpty(),
                failure,
            )
            reportReporterFailureSafely("timeout-settlement-rejected", failure)
            val final = finishFailureSafely(effect, failed)
            release(effect, final)
        }
    }

    private fun retire(effect: TerminalEffect) {
        val task = effect.task ?: return
        if (effect.terminal.phase == NotificationStopProcessDeathDebugTaskPhase.Pending) {
            runCatching { execution.remove(task) }
            return
        }
        task.interruptIfRunning()
        if (
            runCatching { execution.recoverAfterUnresponsiveTask(task) }.getOrNull() ==
            AndroidBoundedAsyncRecoveryResult.Exhausted
        ) {
            synchronized(lock) { supervisionExhausted = true }
        }
    }

    private fun claim(
        task: Task,
        kind: NotificationStopProcessDeathDebugTerminalKind,
        detail: String,
        failure: Throwable? = null,
    ): TerminalEffect? = synchronized(lock) {
        claimLocked(task, kind, detail, failure)
    }

    private fun claimLocked(
        task: Task,
        kind: NotificationStopProcessDeathDebugTerminalKind,
        detail: String,
        failure: Throwable? = null,
    ): TerminalEffect? {
        if (!isActiveLocked(task)) return null
        val terminal = NotificationStopProcessDeathDebugTerminal(
            ticket = task.ticket,
            kind = kind,
            phase = task.phase,
            admittedElapsedMs = task.admittedElapsedMs,
            terminalElapsedMs = elapsedMs().coerceAtLeast(task.admittedElapsedMs),
            timeoutMs = timeoutMs,
            outcomeKnown = kind !in setOf(
                NotificationStopProcessDeathDebugTerminalKind.TimedOutUnknown,
                NotificationStopProcessDeathDebugTerminalKind.StoppedOutcomeUnknown,
                NotificationStopProcessDeathDebugTerminalKind.ClosedOutcomeUnknown,
            ),
            detail = sanitize(detail),
            failure = failure,
        )
        task.terminal = terminal
        lastTerminal = terminal
        return TerminalEffect(task, terminal, task.deadline, task.completion).also {
            task.deadline = null
        }
    }

    private fun settleSuccess(
        effect: TerminalEffect,
        request: NotificationStopProcessDeathDebugWorkRequest,
        outcome: NotificationStopProcessDeathDebugOutcome,
    ) {
        cancelDeadline(effect)
        val outcomeFailure = runCatching {
            publishOutcome(request, effect.terminal.ticket, outcome)
        }.exceptionOrNull()
        if (outcomeFailure != null) {
            val failed = replaceTerminal(
                effect,
                NotificationStopProcessDeathDebugTerminalKind.EvidenceFailed,
                "notification Stop debug outcome evidence failed",
                outcomeFailure,
            )
            publishFailureSafely(failed)
            val final = finishFailureSafely(effect, failed)
            release(effect, final)
            return
        }

        val terminalFailure = runCatching {
            publishSuccessTerminal(effect.terminal)
        }.exceptionOrNull()
        if (terminalFailure != null) {
            val failed = replaceTerminal(
                effect,
                NotificationStopProcessDeathDebugTerminalKind.EvidenceFailed,
                "notification Stop debug success terminal evidence failed",
                terminalFailure,
            )
            publishFailureSafely(failed)
            val final = finishFailureSafely(effect, failed)
            release(effect, final)
            return
        }

        val completionFailure = effect.completion.finish()
        if (completionFailure != null) {
            val failed = replaceTerminal(
                effect,
                NotificationStopProcessDeathDebugTerminalKind.CompletionFailed,
                "notification Stop debug JobService completion failed",
                completionFailure,
            )
            publishFailureSafely(failed)
            release(effect, failed)
            return
        }
        release(effect, effect.terminal)
    }

    private fun settleFailure(effect: TerminalEffect) {
        cancelDeadline(effect)
        publishFailureSafely(effect.terminal)
        val final = finishFailureSafely(effect, effect.terminal)
        release(effect, final)
    }

    private fun finishFailureSafely(
        effect: TerminalEffect,
        previous: NotificationStopProcessDeathDebugTerminal,
    ): NotificationStopProcessDeathDebugTerminal {
        val failure = effect.completion.finish() ?: return previous
        val failed = replaceTerminal(
            effect,
            NotificationStopProcessDeathDebugTerminalKind.CompletionFailed,
            "notification Stop debug JobService completion failed",
            failure,
        )
        publishFailureSafely(failed)
        return failed
    }

    private fun cancelDeadline(effect: TerminalEffect) {
        runCatching { effect.deadline?.cancelAndAwait(timeoutMs) }
            .onFailure { failure ->
                reportReporterFailureSafely("deadline-cancel", failure)
            }
    }

    private fun publishFailureSafely(terminal: NotificationStopProcessDeathDebugTerminal) {
        runCatching { publishFailureTerminal(terminal) }
            .onFailure { failure -> reportReporterFailureSafely("failure-evidence", failure) }
    }

    private fun reportReporterFailureSafely(stage: String, failure: Throwable) {
        runCatching { reportReporterFailure(stage, failure) }
    }

    private fun replaceTerminal(
        effect: TerminalEffect,
        kind: NotificationStopProcessDeathDebugTerminalKind,
        detail: String,
        failure: Throwable,
    ): NotificationStopProcessDeathDebugTerminal = effect.terminal.copy(
        kind = kind,
        outcomeKnown = false,
        detail = sanitize(detail),
        failure = failure,
    ).also { replacement ->
        synchronized(lock) {
            if (lastTerminal?.ticket == effect.terminal.ticket) lastTerminal = replacement
            effect.task?.terminal = replacement
        }
    }

    private fun release(
        effect: TerminalEffect,
        terminal: NotificationStopProcessDeathDebugTerminal,
    ) {
        synchronized(lock) {
            effect.task?.let { task ->
                task.terminal = terminal
                if (active === task) active = null
            }
            if (lastTerminal?.ticket == terminal.ticket) lastTerminal = terminal
        }
    }

    private fun isActive(task: Task): Boolean = synchronized(lock) { isActiveLocked(task) }

    private fun isActiveLocked(task: Task): Boolean = !closed && active === task && task.terminal == null

    private fun rejectedCountSafely() {
        synchronized(lock) { rejectedCount += 1 }
    }

    private fun recordLateCompletion() {
        synchronized(lock) { lateCompletionCount += 1 }
    }

    private fun Task.snapshot() = NotificationStopProcessDeathDebugTaskSnapshot(
        ticket = ticket,
        phase = phase,
        admittedElapsedMs = admittedElapsedMs,
        deadlineElapsedMs = deadlineElapsedMs,
    )

    private inner class Task(
        val ticket: NotificationStopProcessDeathDebugTaskTicket,
        val request: NotificationStopProcessDeathDebugWorkRequest,
        val admittedElapsedMs: Long,
        val deadlineElapsedMs: Long,
        val completion: FinishOnce,
        var phase: NotificationStopProcessDeathDebugTaskPhase =
            NotificationStopProcessDeathDebugTaskPhase.Pending,
        var deadline: AndroidBoundedDeadlineHandle? = null,
        var terminal: NotificationStopProcessDeathDebugTerminal? = null,
    ) : AndroidBoundedAsyncTask {
        private val workerState = AtomicReference(WorkerState.Pending)
        private val executionLane = AtomicReference<ThreadPoolExecutor?>()
        private val runner = AtomicReference<Thread?>()

        override fun run() {
            if (!workerState.compareAndSet(WorkerState.Pending, WorkerState.Running)) return
            val thread = Thread.currentThread()
            runner.set(thread)
            try {
                if (!start(this)) return
                val outcome = try {
                    request.execute(NotificationStopProcessDeathDebugExecutionPermit { isActive(this) })
                } catch (failure: Throwable) {
                    completeFailure(this, failure)
                    return
                }
                completeSuccess(this, outcome)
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
            workerState.compareAndSet(WorkerState.Pending, WorkerState.Cancelled)
        }

        override fun interruptIfRunning() {
            if (isRunning()) runner.get()?.interrupt()
        }
    }

    private class FinishOnce(
        private val completion: NotificationStopProcessDeathDebugTaskCompletion,
    ) {
        private val finished = AtomicBoolean(false)

        fun finish(): Throwable? {
            if (!finished.compareAndSet(false, true)) return null
            return runCatching { completion.finish() }.exceptionOrNull()
        }
    }

    private data class TerminalEffect(
        val task: Task?,
        val terminal: NotificationStopProcessDeathDebugTerminal,
        val deadline: AndroidBoundedDeadlineHandle?,
        val completion: FinishOnce,
    )

    private enum class WorkerState {
        Pending,
        Running,
        Finished,
        Cancelled,
    }

    private companion object {
        // Software API 35 has measured a complete cold idle Restore near 44 seconds. JobService
        // owns this debug-only process lease, so leave headroom for Stable proof publication and
        // keep this separate from every production Stop/broadcast deadline.
        const val DEFAULT_TIMEOUT_MS = 120_000L
        const val MAX_DETAIL_LENGTH = 512

        fun saturatedAdd(value: Long, increment: Long): Long =
            if (value > Long.MAX_VALUE - increment) Long.MAX_VALUE else value + increment

        fun sanitize(value: String): String = value
            .replace(Regex("[\\r\\n\\t]+"), " ")
            .take(MAX_DETAIL_LENGTH)
    }
}

/** Receiver-side result channel. Neither result setters nor finish are ever retried. */
internal class NotificationStopProcessDeathPendingCompletion(
    private val applyResult: (Boolean, String) -> Unit,
    private val finishPending: () -> Unit,
    private val cancelAdmission: () -> Unit,
    private val reportFailure: (String, Throwable) -> Unit,
    private val reportReporterFailure: (String, Throwable) -> Unit,
) {
    private val completed = AtomicBoolean(false)

    fun applyAndFinish(success: Boolean, data: String) {
        if (!completed.compareAndSet(false, true)) return
        try {
            try {
                applyResult(success, data)
            } catch (failure: Throwable) {
                cancelSafely("result-apply-cancel")
                reportSafely("result-apply", failure)
            }
        } finally {
            try {
                finishPending()
            } catch (failure: Throwable) {
                cancelSafely("finish-cancel")
                reportSafely("finish", failure)
            }
        }
    }

    private fun cancelSafely(stage: String) {
        runCatching(cancelAdmission).onFailure { failure -> reportSafely(stage, failure) }
    }

    private fun reportSafely(stage: String, failure: Throwable) {
        runCatching { reportFailure(stage, failure) }
            .onFailure { reporterFailure ->
                runCatching { reportReporterFailure("$stage-reporter", reporterFailure) }
            }
    }
}

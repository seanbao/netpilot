package app.netpilot.android

import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference

internal data class AndroidDiagnosticsExportTaskKey(
    val logicalID: String,
    val claimToken: Long,
) {
    init {
        require(logicalID.isNotBlank()) { "diagnostics export logical ID is required" }
        require(claimToken > 0) { "diagnostics export claim token must be positive" }
    }
}

internal data class AndroidDiagnosticsExportTaskTicket(
    val taskID: Long,
    val ownerGeneration: Long,
) {
    init {
        require(taskID > 0 && ownerGeneration > 0) {
            "diagnostics export task ticket is invalid"
        }
    }
}

internal enum class AndroidDiagnosticsExportOwnerLifecycle {
    Open,
    Closed,
}

internal enum class AndroidDiagnosticsExportTaskPhase {
    Reserved,
    Running,
}

internal enum class AndroidDiagnosticsExportTerminalKind {
    Succeeded,
    ContentUnavailable,
    WriterFailed,
    WriterReceiptRejected,
    RejectedCapacity,
    RejectedExecutor,
    RejectedDeadlineLane,
    StartDeadlineExceeded,
    TotalDeadlineExceeded,
    TimedOutOutcomeUnknown,
    OwnerExhausted,
    ClosedBeforeStart,
    ClosedOutcomeUnknown,
}

internal data class AndroidDiagnosticsExportTerminal(
    val ticket: AndroidDiagnosticsExportTaskTicket,
    val key: AndroidDiagnosticsExportTaskKey,
    val kind: AndroidDiagnosticsExportTerminalKind,
    val phase: AndroidDiagnosticsExportTaskPhase,
    val admittedUnixMs: Long,
    val terminalUnixMs: Long,
    val detail: String,
)

internal data class AndroidDiagnosticsExportTaskSnapshot(
    val ticket: AndroidDiagnosticsExportTaskTicket,
    val key: AndroidDiagnosticsExportTaskKey,
    val phase: AndroidDiagnosticsExportTaskPhase,
    val admittedUnixMs: Long,
    val totalDeadlineUnixMs: Long,
    val coalescedAdmissions: Long,
)

internal data class AndroidDiagnosticsExportOwnerSnapshot(
    val lifecycle: AndroidDiagnosticsExportOwnerLifecycle,
    val ownerGeneration: Long,
    val capacity: Int,
    val tasks: List<AndroidDiagnosticsExportTaskSnapshot>,
    val lastTerminal: AndroidDiagnosticsExportTerminal?,
    val acceptedCount: Long,
    val coalescedCount: Long,
    val rejectedCount: Long,
    val startTimeoutCount: Long,
    val totalTimeoutCount: Long,
    val lateCompletionCount: Long,
    val deadlineCancellationFailureCount: Long,
)

internal sealed interface AndroidDiagnosticsExportAdmission {
    data class Accepted(
        val ticket: AndroidDiagnosticsExportTaskTicket,
    ) : AndroidDiagnosticsExportAdmission

    data class Coalesced(
        val owner: AndroidDiagnosticsExportTaskTicket,
    ) : AndroidDiagnosticsExportAdmission

    data class Rejected(
        val terminal: AndroidDiagnosticsExportTerminal,
    ) : AndroidDiagnosticsExportAdmission
}

internal interface AndroidDiagnosticsExportExecutionPort {
    fun execute(task: AndroidBoundedAsyncTask)

    fun remove(task: AndroidBoundedAsyncTask): Boolean

    fun recoverAfterUnresponsiveTask(
        task: AndroidBoundedAsyncTask,
    ): AndroidBoundedAsyncRecoveryResult

    fun taskFinished(task: AndroidBoundedAsyncTask)

    fun shutdownNow(): List<Runnable>

    fun awaitTermination(timeoutMs: Long): Boolean
}

internal interface AndroidDiagnosticsExportDeadlinePort {
    fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle?

    fun shutdownNow()

    fun awaitTermination(timeoutMs: Long): Boolean
}

/** One bounded writer lane plus one bounded retired lane for a provider that ignores interruption. */
internal class AndroidDiagnosticsExportBoundedExecutionPort(
    private val lane: AndroidBoundedReplaceableExecutionLane =
        AndroidBoundedReplaceableExecutionLane(
            threadName = "netpilot-diagnostics-export",
            queueCapacity = 1,
            maxLiveRetiredLanes = 1,
        ),
) : AndroidDiagnosticsExportExecutionPort {
    override fun execute(task: AndroidBoundedAsyncTask) = lane.execute(task)

    override fun remove(task: AndroidBoundedAsyncTask): Boolean = lane.remove(task)

    override fun recoverAfterUnresponsiveTask(
        task: AndroidBoundedAsyncTask,
    ): AndroidBoundedAsyncRecoveryResult = lane.recoverAfterUnresponsiveTask(task)

    override fun taskFinished(task: AndroidBoundedAsyncTask) = lane.taskFinished(task)

    override fun shutdownNow(): List<Runnable> = lane.shutdownNow()

    override fun awaitTermination(timeoutMs: Long): Boolean = lane.awaitTermination(timeoutMs)
}

internal class AndroidDiagnosticsExportBoundedDeadlinePort(
    private val lane: AndroidBoundedDeadlineLane = AndroidBoundedDeadlineLane(
        name = "netpilot-diagnostics-export-deadline",
        // Each of the two logical writes owns one start and one total deadline.
        capacity = 4,
    ),
) : AndroidDiagnosticsExportDeadlinePort {
    override fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle? = lane.schedule(delayMs, action)

    override fun shutdownNow() = lane.shutdownNow()

    override fun awaitTermination(timeoutMs: Long): Boolean = lane.awaitTermination(timeoutMs)
}

/**
 * Process-level bounded owner for OP210 document writes.
 *
 * Admission means only that this owner accepted responsibility for the exact claim; completion is
 * published solely through the broker receipt. A queued action has a start deadline, a running
 * provider has a total deadline, and all late outcomes are fenced by the exact task ticket.
 */
internal class AndroidDiagnosticsExportAsyncOwner(
    private val broker: AndroidActivityRequestBroker,
    private val execution: AndroidDiagnosticsExportExecutionPort =
        AndroidDiagnosticsExportBoundedExecutionPort(),
    private val deadlines: AndroidDiagnosticsExportDeadlinePort =
        AndroidDiagnosticsExportBoundedDeadlinePort(),
    private val clock: AndroidActivityRequestClock =
        AndroidActivityRequestClock { System.currentTimeMillis() },
    private val capacity: Int = DEFAULT_CAPACITY,
    private val startTimeoutMs: Long = DEFAULT_START_TIMEOUT_MS,
    private val totalTimeoutMs: Long = DEFAULT_TOTAL_TIMEOUT_MS,
    ownerGeneration: Long = nextOwnerGeneration(),
) : AutoCloseable {
    private val lock = Any()
    private val tasks = linkedMapOf<AndroidDiagnosticsExportTaskKey, LogicalTask>()
    private var lifecycle = AndroidDiagnosticsExportOwnerLifecycle.Open
    private var nextTaskID = 0L
    private var lastTerminal: AndroidDiagnosticsExportTerminal? = null
    private var acceptedCount = 0L
    private var coalescedCount = 0L
    private var rejectedCount = 0L
    private var startTimeoutCount = 0L
    private var totalTimeoutCount = 0L
    private var lateCompletionCount = 0L
    private var deadlineCancellationFailureCount = 0L

    private val ownerGeneration = ownerGeneration.also {
        require(it > 0) { "diagnostics export owner generation must be positive" }
    }

    init {
        require(capacity in 1..HARD_CAPACITY) {
            "diagnostics export owner capacity is outside the bounded range"
        }
        require(startTimeoutMs in 1..AndroidActivityRequestLimits.INTERACTIVE_TTL_MS) {
            "diagnostics export start timeout is outside the request lifetime"
        }
        require(totalTimeoutMs in 1..AndroidActivityRequestLimits.INTERACTIVE_TTL_MS) {
            "diagnostics export total timeout is outside the request lifetime"
        }
        require(startTimeoutMs <= totalTimeoutMs) {
            "diagnostics export start timeout exceeds its total timeout"
        }
    }

    fun admit(
        claim: AndroidDiagnosticsExportWriteClaim,
        writer: AndroidDiagnosticsExportDocumentWriter,
    ): AndroidDiagnosticsExportAdmission {
        val key = AndroidDiagnosticsExportTaskKey(claim.ref.logicalID, claim.token)
        val now = clock.nowUnixMs()
        val remainingMs = claim.ref.expiresUnixMs - now
        if (remainingMs <= 0) {
            return rejectWithoutTask(
                key = key,
                claim = claim,
                kind = AndroidDiagnosticsExportTerminalKind.TotalDeadlineExceeded,
                detail = "diagnostics export claim expired before writer admission",
                failure = TOTAL_TIMEOUT_FAILURE,
                now = now,
            )
        }
        val taskOrAdmission = synchronized(lock) {
            tasks[key]?.let { task ->
                task.coalescedAdmissions += 1
                coalescedCount += 1
                return@synchronized AndroidDiagnosticsExportAdmission.Coalesced(task.ticket)
            }
            when {
                lifecycle == AndroidDiagnosticsExportOwnerLifecycle.Closed ->
                    rejectedLocked(
                        key,
                        AndroidDiagnosticsExportTerminalKind.ClosedBeforeStart,
                        AndroidDiagnosticsExportTaskPhase.Reserved,
                        "diagnostics export owner is closed",
                        now,
                    )
                tasks.size >= capacity ->
                    rejectedLocked(
                        key,
                        AndroidDiagnosticsExportTerminalKind.RejectedCapacity,
                        AndroidDiagnosticsExportTaskPhase.Reserved,
                        "diagnostics export owner capacity is exhausted",
                        now,
                    )
                else -> {
                    val ticket = nextTicketLocked()
                    if (ticket == null) {
                        rejectedLocked(
                            key,
                            AndroidDiagnosticsExportTerminalKind.OwnerExhausted,
                            AndroidDiagnosticsExportTaskPhase.Reserved,
                            "diagnostics export owner ticket space is exhausted",
                            now,
                        )
                    } else {
                        LogicalTask(
                            key = key,
                            ticket = ticket,
                            claim = claim,
                            writer = writer,
                            admittedUnixMs = now,
                            totalDeadlineUnixMs = now + minOf(totalTimeoutMs, remainingMs),
                        ).also { task ->
                            tasks[key] = task
                            acceptedCount += 1
                        }
                    }
                }
            }
        }
        if (taskOrAdmission is AndroidDiagnosticsExportAdmission) {
            if (taskOrAdmission is AndroidDiagnosticsExportAdmission.Rejected) {
                failClaim(claim, failureFor(taskOrAdmission.terminal.kind))
            }
            return taskOrAdmission
        }
        val task = taskOrAdmission as LogicalTask

        installTotalDeadline(task)?.let { terminal ->
            return AndroidDiagnosticsExportAdmission.Rejected(terminal)
        }
        installStartDeadline(task)?.let { terminal ->
            return AndroidDiagnosticsExportAdmission.Rejected(terminal)
        }

        val attempt = AttemptTask(
            task = task,
            runAttempt = ::runAttempt,
            onDropped = ::onAttemptDropped,
            onFinished = { finished -> runCatching { execution.taskFinished(finished) } },
        )
        val active = synchronized(lock) {
            if (!isActiveLocked(task)) {
                false
            } else {
                task.attempt = attempt
                true
            }
        }
        if (!active) return AndroidDiagnosticsExportAdmission.Accepted(task.ticket)
        try {
            execution.execute(attempt)
        } catch (_: RejectedExecutionException) {
            val terminal = terminalize(
                task,
                AndroidDiagnosticsExportTerminalKind.RejectedExecutor,
                "diagnostics export execution lane rejected the writer",
                EXECUTOR_UNAVAILABLE_FAILURE,
            ) ?: return AndroidDiagnosticsExportAdmission.Accepted(task.ticket)
            return AndroidDiagnosticsExportAdmission.Rejected(terminal)
        } catch (_: Throwable) {
            val terminal = terminalize(
                task,
                AndroidDiagnosticsExportTerminalKind.RejectedExecutor,
                "diagnostics export execution lane failed during admission",
                EXECUTOR_UNAVAILABLE_FAILURE,
            ) ?: return AndroidDiagnosticsExportAdmission.Accepted(task.ticket)
            return AndroidDiagnosticsExportAdmission.Rejected(terminal)
        }
        return AndroidDiagnosticsExportAdmission.Accepted(task.ticket)
    }

    fun snapshot(): AndroidDiagnosticsExportOwnerSnapshot = synchronized(lock) {
        AndroidDiagnosticsExportOwnerSnapshot(
            lifecycle = lifecycle,
            ownerGeneration = ownerGeneration,
            capacity = capacity,
            tasks = tasks.values.map { task ->
                AndroidDiagnosticsExportTaskSnapshot(
                    ticket = task.ticket,
                    key = task.key,
                    phase = task.phase,
                    admittedUnixMs = task.admittedUnixMs,
                    totalDeadlineUnixMs = task.totalDeadlineUnixMs,
                    coalescedAdmissions = task.coalescedAdmissions,
                )
            },
            lastTerminal = lastTerminal,
            acceptedCount = acceptedCount,
            coalescedCount = coalescedCount,
            rejectedCount = rejectedCount,
            startTimeoutCount = startTimeoutCount,
            totalTimeoutCount = totalTimeoutCount,
            lateCompletionCount = lateCompletionCount,
            deadlineCancellationFailureCount = deadlineCancellationFailureCount,
        )
    }

    override fun close() {
        val effects = synchronized(lock) {
            if (lifecycle == AndroidDiagnosticsExportOwnerLifecycle.Closed) return
            lifecycle = AndroidDiagnosticsExportOwnerLifecycle.Closed
            tasks.values.toList().mapNotNull { task ->
                terminalizeLocked(
                    task = task,
                    kind = if (task.phase == AndroidDiagnosticsExportTaskPhase.Running) {
                        AndroidDiagnosticsExportTerminalKind.ClosedOutcomeUnknown
                    } else {
                        AndroidDiagnosticsExportTerminalKind.ClosedBeforeStart
                    },
                    detail = "diagnostics export owner closed before authoritative completion",
                    failure = if (task.phase == AndroidDiagnosticsExportTaskPhase.Running) {
                        CLOSED_OUTCOME_UNKNOWN_FAILURE
                    } else {
                        OWNER_CLOSED_FAILURE
                    },
                )
            }
        }
        effects.forEach(::applyTerminalEffect)
        effects.forEach { effect ->
            effect.attempt?.let { attempt ->
                if (effect.phase == AndroidDiagnosticsExportTaskPhase.Running) {
                    attempt.interruptIfRunning()
                } else {
                    runCatching { execution.remove(attempt) }
                    attempt.cancelBeforeRun()
                }
            }
        }
        runCatching { execution.shutdownNow() }.getOrDefault(emptyList()).forEach { dropped ->
            (dropped as? AndroidBoundedAsyncTask)?.cancelBeforeRun()
        }
        runCatching { deadlines.shutdownNow() }
        runCatching { execution.awaitTermination(CLOSE_AWAIT_MS) }
        runCatching { deadlines.awaitTermination(CLOSE_AWAIT_MS) }
    }

    private fun installTotalDeadline(task: LogicalTask): AndroidDiagnosticsExportTerminal? {
        val delayMs = (task.totalDeadlineUnixMs - clock.nowUnixMs()).coerceAtLeast(0)
        val handle = try {
            deadlines.schedule(delayMs) { expireTotal(task) }
        } catch (_: Throwable) {
            null
        }
        if (handle == null) {
            return terminalize(
                task,
                AndroidDiagnosticsExportTerminalKind.RejectedDeadlineLane,
                "diagnostics export deadline lane rejected the total deadline",
                DEADLINE_UNAVAILABLE_FAILURE,
            )
        }
        val cancel = synchronized(lock) {
            if (!isActiveLocked(task)) {
                true
            } else {
                task.totalDeadline = handle
                false
            }
        }
        if (cancel) safeCancelDeadline(handle)
        return null
    }

    private fun installStartDeadline(task: LogicalTask): AndroidDiagnosticsExportTerminal? {
        val remainingMs = (task.totalDeadlineUnixMs - clock.nowUnixMs()).coerceAtLeast(0)
        val handle = try {
            deadlines.schedule(minOf(startTimeoutMs, remainingMs)) { expireStart(task) }
        } catch (_: Throwable) {
            null
        }
        if (handle == null) {
            return terminalize(
                task,
                AndroidDiagnosticsExportTerminalKind.RejectedDeadlineLane,
                "diagnostics export deadline lane rejected the start deadline",
                DEADLINE_UNAVAILABLE_FAILURE,
            )
        }
        val cancel = synchronized(lock) {
            if (!isActiveLocked(task) || task.phase != AndroidDiagnosticsExportTaskPhase.Reserved) {
                true
            } else {
                task.startDeadline = handle
                false
            }
        }
        if (cancel) safeCancelDeadline(handle)
        return null
    }

    private fun runAttempt(attempt: AttemptTask) {
        val task = attempt.task
        val startDeadline = synchronized(lock) {
            if (
                !isActiveLocked(task) ||
                task.attempt !== attempt ||
                task.phase != AndroidDiagnosticsExportTaskPhase.Reserved
            ) {
                return
            }
            task.phase = AndroidDiagnosticsExportTaskPhase.Running
            task.startDeadline.also { task.startDeadline = null }
        }
        startDeadline?.let(::safeCancelDeadline)

        val lease = task.claim.acquireContentLease()
        if (lease == null) {
            if (
                terminalize(
                    task,
                    AndroidDiagnosticsExportTerminalKind.ContentUnavailable,
                    "diagnostics export verified content is unavailable",
                    CONTENT_UNAVAILABLE_FAILURE,
                ) == null
            ) {
                recordLateCompletion()
            }
            return
        }
        val writerReceipt = lease.use { content ->
            try {
                task.writer.write(content.bytes)
            } catch (error: Throwable) {
                val receiptFailure =
                    error is AndroidDiagnosticsExportDocumentReceiptException
                if (
                    terminalize(
                        task,
                        if (receiptFailure) {
                            AndroidDiagnosticsExportTerminalKind.WriterReceiptRejected
                        } else {
                            AndroidDiagnosticsExportTerminalKind.WriterFailed
                        },
                        if (receiptFailure) {
                            "diagnostics export document receipt was rejected"
                        } else {
                            "diagnostics export document writer failed"
                        },
                        writerFailure(error),
                    ) == null
                ) {
                    recordLateCompletion()
                }
                return
            }
        }
        if (
            !AndroidDiagnosticsExportDocumentNamePolicy.accepts(
                writerReceipt.providerDisplayName,
            )
        ) {
            if (
                terminalize(
                    task,
                    AndroidDiagnosticsExportTerminalKind.WriterReceiptRejected,
                    "diagnostics export document receipt was rejected",
                    UNSAFE_FILE_NAME_FAILURE,
                ) == null
            ) {
                recordLateCompletion()
            }
            return
        }
        if (
            terminalize(
                task,
                AndroidDiagnosticsExportTerminalKind.Succeeded,
                "diagnostics export document write completed",
                failure = null,
                writerReceipt = writerReceipt,
            ) == null
        ) {
            recordLateCompletion()
        }
    }

    private fun onAttemptDropped(attempt: AttemptTask) {
        terminalize(
            attempt.task,
            AndroidDiagnosticsExportTerminalKind.RejectedExecutor,
            "diagnostics export writer was dropped before execution",
            EXECUTOR_UNAVAILABLE_FAILURE,
        )
    }

    private fun expireStart(task: LogicalTask) {
        val effect = synchronized(lock) {
            if (
                !isActiveLocked(task) ||
                task.phase != AndroidDiagnosticsExportTaskPhase.Reserved
            ) {
                return
            }
            task.startDeadline = null
            startTimeoutCount += 1
            terminalizeLocked(
                task,
                AndroidDiagnosticsExportTerminalKind.StartDeadlineExceeded,
                "diagnostics export writer did not start before its deadline",
                START_TIMEOUT_FAILURE,
            )
        } ?: return
        effect.attempt?.let { attempt ->
            runCatching { execution.remove(attempt) }
            attempt.cancelBeforeRun()
        }
        applyTerminalEffect(effect)
    }

    private fun expireTotal(task: LogicalTask) {
        val effect = synchronized(lock) {
            if (!isActiveLocked(task)) return
            totalTimeoutCount += 1
            terminalizeLocked(
                task = task,
                kind = if (task.phase == AndroidDiagnosticsExportTaskPhase.Running) {
                    AndroidDiagnosticsExportTerminalKind.TimedOutOutcomeUnknown
                } else {
                    AndroidDiagnosticsExportTerminalKind.TotalDeadlineExceeded
                },
                detail = "diagnostics export document write exceeded its total deadline",
                failure = if (task.phase == AndroidDiagnosticsExportTaskPhase.Running) {
                    OUTCOME_UNKNOWN_FAILURE
                } else {
                    TOTAL_TIMEOUT_FAILURE
                },
            )
        } ?: return
        applyTerminalEffect(effect)
        val attempt = effect.attempt ?: return
        if (effect.phase == AndroidDiagnosticsExportTaskPhase.Running) {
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
            attempt.cancelBeforeRun()
        }
    }

    private fun exhaustPendingTasks() {
        val effects = synchronized(lock) {
            tasks.values.toList().mapNotNull { task ->
                if (task.phase == AndroidDiagnosticsExportTaskPhase.Running) {
                    null
                } else {
                    terminalizeLocked(
                        task,
                        AndroidDiagnosticsExportTerminalKind.OwnerExhausted,
                        "diagnostics export execution supervision is exhausted",
                        SUPERVISION_EXHAUSTED_FAILURE,
                    )
                }
            }
        }
        effects.forEach { effect ->
            effect.attempt?.let { attempt ->
                runCatching { execution.remove(attempt) }
                attempt.cancelBeforeRun()
            }
            applyTerminalEffect(effect)
        }
    }

    private fun terminalize(
        task: LogicalTask,
        kind: AndroidDiagnosticsExportTerminalKind,
        detail: String,
        failure: AndroidActivityRequestFailure?,
        writerReceipt: AndroidDiagnosticsExportDocumentWriteReceipt? = null,
    ): AndroidDiagnosticsExportTerminal? {
        val effect = synchronized(lock) {
            terminalizeLocked(task, kind, detail, failure, writerReceipt)
        } ?: return null
        applyTerminalEffect(effect)
        return effect.terminal
    }

    private fun terminalizeLocked(
        task: LogicalTask,
        kind: AndroidDiagnosticsExportTerminalKind,
        detail: String,
        failure: AndroidActivityRequestFailure?,
        writerReceipt: AndroidDiagnosticsExportDocumentWriteReceipt? = null,
    ): TerminalEffect? {
        if (!isActiveLocked(task)) return null
        require((failure == null) == (writerReceipt != null)) {
            "diagnostics export terminal effect has inconsistent completion evidence"
        }
        val terminal = AndroidDiagnosticsExportTerminal(
            ticket = task.ticket,
            key = task.key,
            kind = kind,
            phase = task.phase,
            admittedUnixMs = task.admittedUnixMs,
            terminalUnixMs = clock.nowUnixMs().coerceAtLeast(task.admittedUnixMs),
            detail = detail,
        )
        check(tasks.remove(task.key) === task) {
            "diagnostics export task owner changed during terminalization"
        }
        when (kind) {
            AndroidDiagnosticsExportTerminalKind.RejectedCapacity,
            AndroidDiagnosticsExportTerminalKind.RejectedExecutor,
            AndroidDiagnosticsExportTerminalKind.RejectedDeadlineLane,
            AndroidDiagnosticsExportTerminalKind.OwnerExhausted,
            AndroidDiagnosticsExportTerminalKind.ClosedBeforeStart,
            AndroidDiagnosticsExportTerminalKind.ClosedOutcomeUnknown,
            -> rejectedCount += 1
            else -> Unit
        }
        lastTerminal = terminal
        return TerminalEffect(
            task = task,
            terminal = terminal,
            phase = task.phase,
            attempt = task.attempt,
            deadlines = listOfNotNull(task.startDeadline, task.totalDeadline),
            failure = failure,
            writerReceipt = writerReceipt,
        ).also {
            task.startDeadline = null
            task.totalDeadline = null
        }
    }

    private fun applyTerminalEffect(effect: TerminalEffect) {
        effect.deadlines.forEach(::safeCancelDeadline)
        if (effect.failure == null) {
            broker.completeDiagnosticsExportWrite(
                effect.task.claim,
                checkNotNull(effect.writerReceipt) {
                    "diagnostics export completion omitted its writer receipt"
                },
            )
        } else {
            failClaim(effect.task.claim, effect.failure)
        }
    }

    private fun rejectWithoutTask(
        key: AndroidDiagnosticsExportTaskKey,
        claim: AndroidDiagnosticsExportWriteClaim,
        kind: AndroidDiagnosticsExportTerminalKind,
        detail: String,
        failure: AndroidActivityRequestFailure,
        now: Long,
    ): AndroidDiagnosticsExportAdmission.Rejected {
        val admission = synchronized(lock) {
            rejectedLocked(key, kind, AndroidDiagnosticsExportTaskPhase.Reserved, detail, now)
        }
        failClaim(claim, failure)
        return admission
    }

    private fun rejectedLocked(
        key: AndroidDiagnosticsExportTaskKey,
        kind: AndroidDiagnosticsExportTerminalKind,
        phase: AndroidDiagnosticsExportTaskPhase,
        detail: String,
        now: Long,
    ): AndroidDiagnosticsExportAdmission.Rejected {
        val ticket = nextTicketLocked() ?: AndroidDiagnosticsExportTaskTicket(
            taskID = Long.MAX_VALUE,
            ownerGeneration = ownerGeneration,
        )
        val terminal = AndroidDiagnosticsExportTerminal(
            ticket = ticket,
            key = key,
            kind = kind,
            phase = phase,
            admittedUnixMs = now,
            terminalUnixMs = now,
            detail = detail,
        )
        rejectedCount += 1
        lastTerminal = terminal
        return AndroidDiagnosticsExportAdmission.Rejected(terminal)
    }

    private fun failureFor(kind: AndroidDiagnosticsExportTerminalKind): AndroidActivityRequestFailure =
        when (kind) {
            AndroidDiagnosticsExportTerminalKind.RejectedCapacity -> CAPACITY_FAILURE
            AndroidDiagnosticsExportTerminalKind.OwnerExhausted -> SUPERVISION_EXHAUSTED_FAILURE
            AndroidDiagnosticsExportTerminalKind.ClosedBeforeStart -> OWNER_CLOSED_FAILURE
            AndroidDiagnosticsExportTerminalKind.ClosedOutcomeUnknown ->
                CLOSED_OUTCOME_UNKNOWN_FAILURE
            AndroidDiagnosticsExportTerminalKind.TotalDeadlineExceeded -> TOTAL_TIMEOUT_FAILURE
            else -> EXECUTOR_UNAVAILABLE_FAILURE
        }

    private fun failClaim(
        claim: AndroidDiagnosticsExportWriteClaim,
        failure: AndroidActivityRequestFailure,
    ) {
        broker.failDiagnosticsExportWrite(claim, failure)
    }

    private fun safeCancelDeadline(handle: AndroidBoundedDeadlineHandle) {
        val cancelled = runCatching {
            handle.cancelAndAwait(DEADLINE_CANCELLATION_TIMEOUT_MS)
        }.getOrDefault(false)
        if (!cancelled) synchronized(lock) { deadlineCancellationFailureCount += 1 }
    }

    private fun isActiveLocked(task: LogicalTask): Boolean = tasks[task.key] === task

    private fun recordLateCompletion() {
        synchronized(lock) { lateCompletionCount += 1 }
    }

    private fun nextTicketLocked(): AndroidDiagnosticsExportTaskTicket? {
        if (nextTaskID == Long.MAX_VALUE) return null
        nextTaskID += 1
        return AndroidDiagnosticsExportTaskTicket(nextTaskID, ownerGeneration)
    }

    private class LogicalTask(
        val key: AndroidDiagnosticsExportTaskKey,
        val ticket: AndroidDiagnosticsExportTaskTicket,
        val claim: AndroidDiagnosticsExportWriteClaim,
        val writer: AndroidDiagnosticsExportDocumentWriter,
        val admittedUnixMs: Long,
        val totalDeadlineUnixMs: Long,
        var phase: AndroidDiagnosticsExportTaskPhase = AndroidDiagnosticsExportTaskPhase.Reserved,
        var attempt: AttemptTask? = null,
        var startDeadline: AndroidBoundedDeadlineHandle? = null,
        var totalDeadline: AndroidBoundedDeadlineHandle? = null,
        var coalescedAdmissions: Long = 0,
    )

    private class AttemptTask(
        val task: LogicalTask,
        private val runAttempt: (AttemptTask) -> Unit,
        private val onDropped: (AttemptTask) -> Unit,
        private val onFinished: (AttemptTask) -> Unit,
    ) : AndroidBoundedAsyncTask {
        private val state = AtomicReference(AttemptState.Pending)
        private val lane = AtomicReference<ThreadPoolExecutor?>(null)
        private val runningThread = AtomicReference<Thread?>(null)

        override fun bindExecutionLane(lane: ThreadPoolExecutor) {
            check(state.get() == AttemptState.Pending) {
                "only a pending diagnostics export attempt can bind an execution lane"
            }
            this.lane.set(lane)
        }

        override fun executionLane(): ThreadPoolExecutor? = lane.get()

        override fun isPendingBeforeRun(): Boolean = state.get() == AttemptState.Pending

        override fun isRunning(): Boolean = state.get() == AttemptState.Running

        override fun cancelBeforeRun() {
            if (state.compareAndSet(AttemptState.Pending, AttemptState.Cancelled)) {
                onDropped(this)
            }
        }

        override fun interruptIfRunning() {
            runningThread.get()?.interrupt()
        }

        override fun run() {
            if (!state.compareAndSet(AttemptState.Pending, AttemptState.Running)) return
            runningThread.set(Thread.currentThread())
            try {
                runAttempt(this)
            } finally {
                runningThread.set(null)
                state.set(AttemptState.Completed)
                onFinished(this)
            }
        }

        private enum class AttemptState {
            Pending,
            Running,
            Cancelled,
            Completed,
        }
    }

    private data class TerminalEffect(
        val task: LogicalTask,
        val terminal: AndroidDiagnosticsExportTerminal,
        val phase: AndroidDiagnosticsExportTaskPhase,
        val attempt: AttemptTask?,
        val deadlines: List<AndroidBoundedDeadlineHandle>,
        val failure: AndroidActivityRequestFailure?,
        val writerReceipt: AndroidDiagnosticsExportDocumentWriteReceipt?,
    )

    private companion object {
        const val DEFAULT_CAPACITY = 2
        const val HARD_CAPACITY = 2
        const val DEFAULT_START_TIMEOUT_MS = 1_000L
        const val DEFAULT_TOTAL_TIMEOUT_MS = 30_000L
        const val DEADLINE_CANCELLATION_TIMEOUT_MS = 250L
        const val CLOSE_AWAIT_MS = 250L
        val OWNER_GENERATION = AtomicLong(0)

        fun nextOwnerGeneration(): Long = OWNER_GENERATION.updateAndGet { current ->
            check(current < Long.MAX_VALUE) { "diagnostics export owner generation is exhausted" }
            current + 1
        }

        fun writerFailure(error: Throwable): AndroidActivityRequestFailure =
            if (error is AndroidDiagnosticsExportDocumentReceiptException) {
                UNSAFE_FILE_NAME_FAILURE
            } else {
                AndroidActivityRequestFailure(
                    code = "DIAGNOSTICS_EXPORT_IO_FAILED",
                    message = error.message
                        ?.trim()
                        ?.takeIf(String::isNotEmpty)
                        ?.take(512)
                        ?: "diagnostics export document write failed",
                    retryable = true,
                )
            }

        val UNSAFE_FILE_NAME_FAILURE = AndroidActivityRequestFailure(
            code = "DIAGNOSTICS_EXPORT_FILE_NAME_UNSAFE",
            message = "diagnostics export provider returned no safe document name",
            retryable = false,
        )

        val CONTENT_UNAVAILABLE_FAILURE = AndroidActivityRequestFailure(
            code = "DIAGNOSTICS_EXPORT_CONTENT_UNAVAILABLE",
            message = "diagnostics export verified content is no longer available",
            retryable = false,
        )
        val EXECUTOR_UNAVAILABLE_FAILURE = AndroidActivityRequestFailure(
            code = "DIAGNOSTICS_EXPORT_IO_UNAVAILABLE",
            message = "diagnostics export owner rejected asynchronous writer work",
            retryable = true,
        )
        val CAPACITY_FAILURE = AndroidActivityRequestFailure(
            code = "DIAGNOSTICS_EXPORT_IO_CAPACITY_EXCEEDED",
            message = "diagnostics export writer capacity is exhausted",
            retryable = true,
        )
        val DEADLINE_UNAVAILABLE_FAILURE = AndroidActivityRequestFailure(
            code = "DIAGNOSTICS_EXPORT_IO_DEADLINE_UNAVAILABLE",
            message = "diagnostics export writer deadline supervision is unavailable",
            retryable = true,
        )
        val START_TIMEOUT_FAILURE = AndroidActivityRequestFailure(
            code = "DIAGNOSTICS_EXPORT_IO_START_TIMEOUT",
            message = "diagnostics export writer did not start before its deadline",
            retryable = true,
        )
        val TOTAL_TIMEOUT_FAILURE = AndroidActivityRequestFailure(
            code = "DIAGNOSTICS_EXPORT_IO_TIMEOUT",
            message = "diagnostics export document write exceeded its total deadline",
            retryable = true,
        )
        val OUTCOME_UNKNOWN_FAILURE = AndroidActivityRequestFailure(
            code = "DIAGNOSTICS_EXPORT_IO_OUTCOME_UNKNOWN",
            message = "diagnostics export writer timed out after the provider call started",
            retryable = false,
        )
        val SUPERVISION_EXHAUSTED_FAILURE = AndroidActivityRequestFailure(
            code = "DIAGNOSTICS_EXPORT_IO_SUPERVISION_EXHAUSTED",
            message = "diagnostics export writer supervision is exhausted",
            retryable = true,
        )
        val OWNER_CLOSED_FAILURE = AndroidActivityRequestFailure(
            code = "DIAGNOSTICS_EXPORT_IO_OWNER_CLOSED",
            message = "diagnostics export writer owner is closed",
            retryable = true,
        )
        val CLOSED_OUTCOME_UNKNOWN_FAILURE = AndroidActivityRequestFailure(
            code = "DIAGNOSTICS_EXPORT_IO_CLOSED_OUTCOME_UNKNOWN",
            message = "diagnostics export owner closed after the provider call started",
            retryable = false,
        )
    }
}

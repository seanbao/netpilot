package app.netpilot.android

import java.util.concurrent.Executor

internal data class AndroidPlatformOutboxReconciliationScheduleLimits(
    val maxPassesPerProcessStart: Int = 4,
    val minimumDelayMs: Long = 250L,
    val stillUnknownDelayMs: Long = 30_000L,
    val maximumDelayMs: Long = AndroidHostCommandEffectPolicy.MAX_LEASE_MS,
) {
    init {
        require(maxPassesPerProcessStart in 1..32) {
            "reconciliation process-start pass bound must be between 1 and 32"
        }
        require(minimumDelayMs in 1..60_000L) {
            "reconciliation minimum delay is invalid"
        }
        require(stillUnknownDelayMs in minimumDelayMs..maximumDelayMs) {
            "reconciliation StillUnknown delay is invalid"
        }
        require(maximumDelayMs in stillUnknownDelayMs..600_000L) {
            "reconciliation maximum delay is invalid"
        }
    }
}

internal fun interface AndroidPlatformOutboxReconciliationScheduleReporter {
    fun completed(
        pass: Int,
        report: AndroidPlatformOutboxReconciliationReport,
    )
}

internal fun interface AndroidPlatformOutboxReconciliationScheduleFailureReporter {
    fun failed(
        pass: Int,
        failure: Throwable,
    )
}

internal fun interface AndroidPlatformOutboxReconciliationBudgetReporter {
    fun exhausted(
        completedPasses: Int,
        lastReport: AndroidPlatformOutboxReconciliationReport,
    )
}

internal class AndroidPlatformOutboxReconciliationScheduleException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

/**
 * Process-start reconciler runner with a finite delayed-rescan budget.
 *
 * This scheduler never scans or claims Ready rows. A NotApplied resolution publishes its exact Ready
 * wake through the reconciler's post-commit scheduler; ordinary process-start Ready recovery remains
 * a separate operation. Every follow-up pass is asynchronous, coalesced, delayed, and counted toward
 * [AndroidPlatformOutboxReconciliationScheduleLimits.maxPassesPerProcessStart].
 */
internal class AndroidPlatformDurableOutboxReconciliationScheduler(
    private val reconciler: AndroidPlatformDurableOutboxReconciler,
    executor: Executor? = null,
    private val timer: AndroidPlatformDelayedOutboxTimer,
    private val clock: () -> Long,
    private val limits: AndroidPlatformOutboxReconciliationScheduleLimits =
        AndroidPlatformOutboxReconciliationScheduleLimits(),
    private val reporter: AndroidPlatformOutboxReconciliationScheduleReporter =
        AndroidPlatformOutboxReconciliationScheduleReporter { _, _ -> },
    private val failureReporter: AndroidPlatformOutboxReconciliationScheduleFailureReporter =
        AndroidPlatformOutboxReconciliationScheduleFailureReporter { _, _ -> },
    private val budgetReporter: AndroidPlatformOutboxReconciliationBudgetReporter =
        AndroidPlatformOutboxReconciliationBudgetReporter { _, _ -> },
    executionOwner: AndroidPlatformOutboxReconciliationExecutionPort? = null,
) {
    private val execution: AndroidPlatformOutboxReconciliationExecutionPort =
        executionOwner ?: AndroidPlatformExecutorBackedReconciliationExecutionPort(
            checkNotNull(executor) { "reconciliation executor is required" },
        )
    private val lock = Any()
    private var started = false
    private var inFlight = false
    private var delayed = false
    private var completedPasses = 0
    private var closed = false

    init {
        require((executor == null) != (executionOwner == null)) {
            "reconciliation requires exactly one execution owner"
        }
    }

    /** Starts exactly one bounded process-start burst; duplicate callers are coalesced. */
    fun startAtProcessStart(): Boolean {
        synchronized(lock) {
            if (closed) {
                throw AndroidPlatformOutboxReconciliationScheduleException(
                    "process-start reconciliation scheduler is closed",
                )
            }
            if (started) return false
            started = true
            inFlight = true
        }
        try {
            submit(pass = 1)
        } catch (failure: Throwable) {
            synchronized(lock) { inFlight = false }
            reportFailure(1, failure)
            throw AndroidPlatformOutboxReconciliationScheduleException(
                "process-start reconciliation executor rejected its first pass",
                failure,
            )
        }
        return true
    }

    internal fun completedPassesForTests(): Int = synchronized(lock) { completedPasses }

    internal fun delayedPassPendingForTests(): Boolean = synchronized(lock) { delayed }

    /** Process-owned close: queued timer callbacks become inert and cannot submit another pass. */
    fun close() {
        synchronized(lock) {
            if (closed) return
            closed = true
            delayed = false
        }
    }

    private fun submit(pass: Int) {
        execution.submitReconciliation(
            pass = pass,
            action = {
                val nowUnixMs = positiveClock()
                AndroidPlatformOutboxReconciliationExecutionResult(
                    observedUnixMs = nowUnixMs,
                    report = reconciler.reconcileOnce(nowUnixMs),
                )
            },
            completion = { result ->
                result.fold(
                    onSuccess = { completed ->
                        finishSuccess(pass, completed.report, completed.observedUnixMs)
                    },
                    onFailure = { failure -> finishFailure(pass, failure) },
                )
            },
        )
    }

    private fun finishSuccess(
        pass: Int,
        report: AndroidPlatformOutboxReconciliationReport,
        nowUnixMs: Long,
    ) {
        synchronized(lock) {
            if (closed) {
                inFlight = false
                return
            }
        }
        try {
            reporter.completed(pass, report)
        } catch (reportFailure: Throwable) {
            reportFailure(pass, reportFailure)
        }
        val delayMs = nextDelay(report, nowUnixMs, pass)
        var exhausted = false
        synchronized(lock) {
            completedPasses = pass
            inFlight = false
            if (!closed && delayMs != null) {
                if (pass >= limits.maxPassesPerProcessStart) {
                    exhausted = true
                } else if (!delayed) {
                    delayed = true
                }
            }
        }
        if (exhausted) {
            try {
                budgetReporter.exhausted(pass, report)
            } catch (failure: Throwable) {
                reportFailure(pass, failure)
            }
            return
        }
        if (delayMs == null) return
        try {
            timer.schedule(delayMs) { fireDelayed(pass + 1) }
        } catch (failure: Throwable) {
            synchronized(lock) { delayed = false }
            reportFailure(pass, failure)
        }
    }

    private fun fireDelayed(pass: Int) {
        synchronized(lock) {
            if (closed || !delayed || inFlight) return
            delayed = false
            inFlight = true
        }
        try {
            submit(pass)
        } catch (failure: Throwable) {
            synchronized(lock) { inFlight = false }
            reportFailure(pass, failure)
        }
    }

    private fun finishFailure(pass: Int, failure: Throwable) {
        val report = synchronized(lock) {
            inFlight = false
            if (closed) {
                false
            } else {
                completedPasses = maxOf(completedPasses, pass - 1)
                true
            }
        }
        if (report) reportFailure(pass, failure)
    }

    private fun nextDelay(
        report: AndroidPlatformOutboxReconciliationReport,
        nowUnixMs: Long,
        pass: Int,
    ): Long? {
        if (report.truncatedEffectCount > 0) return limits.minimumDelayMs
        report.earliestActiveClaimLeaseUntilUnixMs?.let { leaseUntil ->
            val untilLease = if (leaseUntil <= nowUnixMs) {
                limits.minimumDelayMs
            } else {
                leaseUntil - nowUnixMs
            }
            return untilLease.coerceIn(limits.minimumDelayMs, limits.maximumDelayMs)
        }
        val unresolved = report.aborted || report.events.any { event ->
            event.disposition in UNRESOLVED_DISPOSITIONS
        }
        if (!unresolved) return null
        val shift = (pass - 1).coerceAtMost(MAX_BACKOFF_SHIFT)
        val factor = 1L shl shift
        val backoff = if (limits.stillUnknownDelayMs > Long.MAX_VALUE / factor) {
            limits.maximumDelayMs
        } else {
            limits.stillUnknownDelayMs * factor
        }
        return backoff.coerceAtMost(limits.maximumDelayMs)
    }

    private fun positiveClock(): Long {
        val value = clock()
        if (value <= 0) {
            throw AndroidPlatformOutboxReconciliationScheduleException(
                "reconciliation clock is not positive",
            )
        }
        return value
    }

    private fun reportFailure(pass: Int, failure: Throwable) {
        try {
            failureReporter.failed(pass, failure)
        } catch (reportFailure: Throwable) {
            if (reportFailure !== failure) failure.addSuppressed(reportFailure)
        }
    }

    private companion object {
        const val MAX_BACKOFF_SHIFT = 8
        val UNRESOLVED_DISPOSITIONS = setOf(
            AndroidPlatformOutboxReconciliationDisposition.StillUnknown,
            AndroidPlatformOutboxReconciliationDisposition.ObservationRejected,
            AndroidPlatformOutboxReconciliationDisposition.AuthorityProjectionRejected,
            AndroidPlatformOutboxReconciliationDisposition.ResolverRejected,
            AndroidPlatformOutboxReconciliationDisposition.CasConflictExhausted,
            AndroidPlatformOutboxReconciliationDisposition.PersistenceUncertain,
        )
    }
}

/** Compatibility seam for isolated scheduler tests; production injects the process owner. */
private class AndroidPlatformExecutorBackedReconciliationExecutionPort(
    private val executor: Executor,
) : AndroidPlatformOutboxReconciliationExecutionPort {
    private val requestLock = Any()
    private var nextRequestID = 0L

    override fun submitReconciliation(
        pass: Int,
        action: () -> AndroidPlatformOutboxReconciliationExecutionResult,
        completion: (Result<AndroidPlatformOutboxReconciliationExecutionResult>) -> Unit,
    ): AndroidPlatformProcessOutboxExecutionTicket {
        val ticket = synchronized(requestLock) {
            check(nextRequestID < Long.MAX_VALUE) {
                "test reconciliation execution request ID is exhausted"
            }
            nextRequestID += 1
            AndroidPlatformProcessOutboxExecutionTicket(
                ownerGeneration = 1,
                requestID = nextRequestID,
                work = AndroidPlatformProcessOutboxWorkIdentity(
                    lane = AndroidPlatformProcessOutboxExecutionLaneKind.Reconciliation,
                    reconciliationPass = pass,
                ),
            )
        }
        val caller = Thread.currentThread()
        var submissionReturned = false
        var synchronousFailure: Throwable? = null
        try {
            executor.execute {
                if (Thread.currentThread() === caller && !submissionReturned) {
                    synchronousFailure = AndroidPlatformDurableOutboxSynchronousExecutionException()
                    return@execute
                }
                val result = try {
                    Result.success(action())
                } catch (failure: Throwable) {
                    Result.failure(failure)
                }
                runCatching { completion(result) }
            }
        } finally {
            submissionReturned = true
        }
        synchronousFailure?.let { throw it }
        return ticket
    }
}

internal data class AndroidPlatformOutboxProcessRecoveryStart(
    val readyScan: AndroidPlatformOutboxProcessStartScan,
    val reconciliationScheduled: Boolean,
)

/** One caller-thread recovery pass: complete Ready discovery followed by exact reconciliation. */
internal data class AndroidPlatformOutboxProcessRecoveryNow(
    val readyScan: AndroidPlatformOutboxProcessStartScan,
    val reconciliationReport: AndroidPlatformOutboxReconciliationReport,
)

internal class AndroidPlatformOutboxProcessReconciliationException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

/** Process-root ownership boundary for uncertain-effect reconciliation. */
internal interface AndroidPlatformOutboxProcessReconciliation : AutoCloseable {
    /**
     * Performs the ordinary Ready scan first, then schedules reconciliation asynchronously.
     * Implementations must never merge the two authorities into one replay path.
     */
    fun startAtProcessStart(
        readyScan: () -> AndroidPlatformOutboxProcessStartScan,
    ): AndroidPlatformOutboxProcessRecoveryStart

    /**
     * Performs one complete recovery pass on the caller.
     *
     * The Ready scan remains a wake-only operation and must finish before the exact reconciler
     * observes Claimed or Unknown effects. A custom composition that has no synchronous recovery
     * implementation fails closed instead of silently returning an empty report.
     */
    fun recoverNow(
        readyScan: () -> AndroidPlatformOutboxProcessStartScan,
    ): AndroidPlatformOutboxProcessRecoveryNow =
        throw AndroidPlatformOutboxProcessReconciliationException(
            "synchronous durable Authority recovery is unavailable",
        )
}

/** Keeps Ready recovery and uncertain-effect reconciliation explicit and independently testable. */
internal class AndroidPlatformDurableOutboxProcessRecovery(
    private val readyScan: () -> AndroidPlatformOutboxProcessStartScan,
    private val reconciliation: AndroidPlatformDurableOutboxReconciliationScheduler,
) {
    private val lock = Any()
    private var readyResult: AndroidPlatformOutboxProcessStartScan? = null

    fun startAtProcessStart(): AndroidPlatformOutboxProcessRecoveryStart = synchronized(lock) {
        // Ready scan is deliberately first and independently memoized. Duplicate process entry
        // points do not rescan the Repository or consume another reconciliation burst.
        val ready = readyResult ?: readyScan().also { readyResult = it }
        val scheduled = reconciliation.startAtProcessStart()
        AndroidPlatformOutboxProcessRecoveryStart(ready, scheduled)
    }
}

/**
 * Standalone production composition seam. The process root must inject its one Repository, ordinary
 * Ready scheduler, process execution owner, and retry timer, then call [processRecovery] exactly
 * once.
 */
internal class AndroidPlatformDurableOutboxProductionReconciliation(
    repository: AndroidPlatformStateRepository,
    observationPorts: AndroidPlatformOutboxAuthoritativeObservationPorts =
        AndroidPlatformOutboxAuthoritativeObservationPorts.failClosed(),
    outboxScheduler: AndroidPlatformOutboxScheduler,
    executor: Executor? = null,
    timer: AndroidPlatformDelayedOutboxTimer,
    private val clock: () -> Long,
    claimSupersessionPolicy: AndroidPlatformOutboxClaimSupersessionPolicy =
        AndroidPlatformNoOutboxClaimSupersessionPolicy,
    postCommitLifecycleScan: () -> Boolean = { false },
    reconcilerLimits: AndroidPlatformOutboxReconcilerLimits =
        AndroidPlatformOutboxReconcilerLimits(),
    scheduleLimits: AndroidPlatformOutboxReconciliationScheduleLimits =
        AndroidPlatformOutboxReconciliationScheduleLimits(),
    reporter: AndroidPlatformOutboxReconciliationScheduleReporter =
        AndroidPlatformOutboxReconciliationScheduleReporter { _, _ -> },
    failureReporter: AndroidPlatformOutboxReconciliationScheduleFailureReporter =
        AndroidPlatformOutboxReconciliationScheduleFailureReporter { _, _ -> },
    budgetReporter: AndroidPlatformOutboxReconciliationBudgetReporter =
        AndroidPlatformOutboxReconciliationBudgetReporter { _, _ -> },
    executionOwner: AndroidPlatformOutboxReconciliationExecutionPort? = null,
) : AndroidPlatformOutboxProcessReconciliation {
    private val lifecycleLock = Any()
    private var closed = false

    private val reconciler = AndroidPlatformDurableOutboxReconciler(
        repository = repository,
        observer = AndroidPlatformNineKindOutboxAuthoritativeObserver(observationPorts),
        resolver = AndroidPlatformPolicyOutboxAuthoritativeResolver(repository),
        postCommitScheduler = AndroidPlatformOutboxReconciliationPostCommitScheduler(
            outboxScheduler::schedule,
        ),
        postCommitLifecycleScan = postCommitLifecycleScan,
        claimSupersessionPolicy = claimSupersessionPolicy,
        limits = reconcilerLimits,
    )
    private val scheduler = AndroidPlatformDurableOutboxReconciliationScheduler(
        reconciler = reconciler,
        executor = executor,
        timer = timer,
        clock = clock,
        limits = scheduleLimits,
        reporter = reporter,
        failureReporter = failureReporter,
        budgetReporter = budgetReporter,
        executionOwner = executionOwner,
    )

    fun processRecovery(
        readyScan: () -> AndroidPlatformOutboxProcessStartScan,
    ): AndroidPlatformDurableOutboxProcessRecovery =
        AndroidPlatformDurableOutboxProcessRecovery(readyScan, scheduler)

    override fun startAtProcessStart(
        readyScan: () -> AndroidPlatformOutboxProcessStartScan,
    ): AndroidPlatformOutboxProcessRecoveryStart = synchronized(lifecycleLock) {
        requireOpen()
        processRecovery(readyScan).startAtProcessStart()
    }

    override fun recoverNow(
        readyScan: () -> AndroidPlatformOutboxProcessStartScan,
    ): AndroidPlatformOutboxProcessRecoveryNow = synchronized(lifecycleLock) {
        requireOpen()
        // Keep Ready replay and uncertain-effect authority separate, but make their order a
        // caller-thread contract for persistent process-recovery entry points.
        val scan = readyScan()
        val nowUnixMs = clock()
        if (nowUnixMs <= 0) {
            throw AndroidPlatformOutboxProcessReconciliationException(
                "synchronous reconciliation clock is not positive",
            )
        }
        AndroidPlatformOutboxProcessRecoveryNow(
            readyScan = scan,
            reconciliationReport = reconciler.reconcileOnce(nowUnixMs),
        )
    }

    override fun close() {
        synchronized(lifecycleLock) {
            if (closed) return
            closed = true
            scheduler.close()
        }
    }

    private fun requireOpen() {
        if (closed) {
            throw AndroidPlatformOutboxProcessReconciliationException(
                "durable Authority reconciliation is closed",
            )
        }
    }
}

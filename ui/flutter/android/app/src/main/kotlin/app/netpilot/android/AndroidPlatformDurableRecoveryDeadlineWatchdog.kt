package app.netpilot.android

import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.ComponentName
import android.content.Context
import android.os.Handler
import android.os.Looper
import android.os.PersistableBundle
import android.os.SystemClock
import androidx.work.WorkManager
import java.util.UUID
import java.util.concurrent.Executors
import java.util.concurrent.ScheduledFuture
import java.util.concurrent.TimeUnit

/** One observer-only baton in the direct JobScheduler recovery watchdog. */
internal data class AndroidPlatformDurableRecoveryDeadlineBaton(
    val token: String,
    val ordinal: Long,
) {
    init {
        require(TOKEN_PATTERN.matches(token)) { "durable recovery deadline token is invalid" }
        require(ordinal > 0) { "durable recovery deadline ordinal is invalid" }
    }

    private companion object {
        val TOKEN_PATTERN = Regex(
            "[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-" +
                "[89ab][0-9a-f]{3}-[0-9a-f]{12}",
        )
    }
}

internal enum class AndroidPlatformDurableRecoveryDeadlineSlot(
    val jobID: Int,
    val initialOrdinal: Long,
    val initialDelayMs: Long,
) {
    A(
        jobID = 0x4e50_0101,
        initialOrdinal = 1L,
        initialDelayMs = 20_000L,
    ),
    B(
        jobID = 0x4e50_0102,
        initialOrdinal = 2L,
        initialDelayMs = 40_000L,
    ),
    ;

    fun alternate(): AndroidPlatformDurableRecoveryDeadlineSlot = when (this) {
        A -> B
        B -> A
    }
}

internal data class AndroidPlatformDurableRecoveryDeadlineSchedule(
    val slot: AndroidPlatformDurableRecoveryDeadlineSlot,
    val baton: AndroidPlatformDurableRecoveryDeadlineBaton,
    val delayMs: Long,
) {
    init {
        require(delayMs > 0) { "durable recovery deadline delay is invalid" }
    }
}

/** Direct JobScheduler seam. It is deliberately independent of WorkManager's SystemJobService. */
internal interface AndroidPlatformDurableRecoveryDeadlineJobPort {
    fun schedule(request: AndroidPlatformDurableRecoveryDeadlineSchedule): Boolean

    fun cancel(slot: AndroidPlatformDurableRecoveryDeadlineSlot)
}

internal data class AndroidPlatformDurableRecoveryDeadlineAdmission(
    val accepted: Boolean,
    val rearmConfirmed: Boolean,
)

/**
 * Exact process-local owner for a rolling two-component watchdog chain.
 *
 * A new arm and every callback schedule/cancel share one monitor. Therefore an old callback either
 * publishes its next baton before a new token replaces the chain, or observes the new token and is
 * rejected. It can never overwrite or cancel the newer chain.
 */
internal class AndroidPlatformDurableRecoveryDeadlineOwner(
    private val jobPort: AndroidPlatformDurableRecoveryDeadlineJobPort,
    private val tokenFactory: () -> String = { UUID.randomUUID().toString() },
) {
    private var token: String? = null
    private var highestAcceptedOrdinal = 0L

    @Synchronized
    fun arm(): String {
        val replacement = tokenFactory()
        AndroidPlatformDurableRecoveryDeadlineBaton(replacement, 1L)
        check(replacement != token) { "durable recovery deadline token did not advance" }

        // Slot A is the atomic publication point. Until the OS confirms it, the previous token and
        // slot B remain authoritative. Once A is confirmed, publishing the replacement token fences
        // every old callback and leaves at least one valid future wake even if slot B is rejected.
        val anchor = AndroidPlatformDurableRecoveryDeadlineSlot.A
        check(jobPort.schedule(initialSchedule(anchor, replacement))) {
            "operating system rejected durable recovery deadline slot ${anchor.name}"
        }
        token = replacement
        highestAcceptedOrdinal = 0L

        val redundant = AndroidPlatformDurableRecoveryDeadlineSlot.B
        check(jobPort.schedule(initialSchedule(redundant, replacement))) {
            "operating system rejected durable recovery deadline slot ${redundant.name}"
        }
        return replacement
    }

    @Synchronized
    fun acceptAndRearm(
        slot: AndroidPlatformDurableRecoveryDeadlineSlot,
        baton: AndroidPlatformDurableRecoveryDeadlineBaton,
    ): AndroidPlatformDurableRecoveryDeadlineAdmission {
        val current = token
        if (current == null) {
            // A JobScheduler-created cold process adopts the first valid baton delivered in that
            // process. Strict ordinal admission then rejects any older batched baton for the token.
            token = baton.token
            highestAcceptedOrdinal = 0L
        } else if (current != baton.token) {
            return AndroidPlatformDurableRecoveryDeadlineAdmission(false, false)
        }
        if (baton.ordinal <= highestAcceptedOrdinal) {
            return AndroidPlatformDurableRecoveryDeadlineAdmission(false, false)
        }
        check(baton.ordinal < Long.MAX_VALUE) {
            "durable recovery deadline ordinal exhausted"
        }
        val rearmConfirmed = runCatching {
            jobPort.schedule(
                AndroidPlatformDurableRecoveryDeadlineSchedule(
                    slot = slot.alternate(),
                    baton = baton.copy(ordinal = baton.ordinal + 1L),
                    delayMs = ROLLING_DELAY_MS,
                ),
            )
        }.getOrDefault(false)
        // A failed platform schedule must leave this baton retryable. JobService asks the OS to
        // retry it with backoff; only a confirmed next baton commits the ordinal fence.
        if (rearmConfirmed) highestAcceptedOrdinal = baton.ordinal
        return AndroidPlatformDurableRecoveryDeadlineAdmission(true, rearmConfirmed)
    }

    @Synchronized
    fun cancelIfCurrent(candidateToken: String): Boolean {
        if (token != candidateToken) return false
        AndroidPlatformDurableRecoveryDeadlineSlot.entries.forEach(jobPort::cancel)
        token = null
        highestAcceptedOrdinal = 0L
        return true
    }

    private companion object {
        const val ROLLING_DELAY_MS = 20_000L
    }

    private fun initialSchedule(
        slot: AndroidPlatformDurableRecoveryDeadlineSlot,
        replacement: String,
    ) = AndroidPlatformDurableRecoveryDeadlineSchedule(
        slot = slot,
        baton = AndroidPlatformDurableRecoveryDeadlineBaton(
            replacement,
            slot.initialOrdinal,
        ),
        delayMs = slot.initialDelayMs,
    )
}

/** Serializes framework stop and finish ownership for one JobService component. */
internal class AndroidPlatformDurableRecoveryDeadlineCompletionOwner<K : Any> {
    internal class Ticket internal constructor(
        internal val rescheduleOnStop: Boolean,
    )

    private val active = mutableMapOf<K, Ticket>()

    @Synchronized
    fun register(key: K, rescheduleOnStop: Boolean): Ticket =
        Ticket(rescheduleOnStop).also { ticket ->
        check(active.put(key, ticket) == null) { "durable recovery deadline job is duplicated" }
    }

    @Synchronized
    fun stop(key: K): Boolean = active.remove(key)?.rescheduleOnStop ?: false

    @Synchronized
    fun abandon(key: K): Boolean = active.remove(key) != null

    @Synchronized
    fun complete(key: K, ticket: Ticket, finish: () -> Unit): Boolean {
        if (active[key] !== ticket) return false
        active.remove(key)
        // Keep the framework callback inside the same monitor. onStopJob can therefore either own
        // the stop first or observe an already-finished job, but can never race a late jobFinished.
        finish()
        return true
    }
}

internal fun interface AndroidPlatformDurableRecoveryDeadlineArmPort {
    fun arm()
}

internal data object AndroidPlatformNoOpDurableRecoveryDeadlineArmPort :
    AndroidPlatformDurableRecoveryDeadlineArmPort {
    override fun arm() = Unit
}

/**
 * Process-local companion to the persisted A/B deadline chain.
 *
 * JobScheduler remains the cross-process authority. This port only installs a second, in-process
 * observation deadline after the OS has already confirmed the persisted successor batons. It is
 * therefore safe for an OEM to delay JobService delivery while the current process is still alive:
 * the local observer may replace only that same process after its exact native claim has expired.
 */
internal fun interface AndroidPlatformDurableRecoveryLocalDeadlineArmPort {
    fun arm(request: AndroidPlatformDurableRecoveryWakeArmRequest)
}

internal data object AndroidPlatformNoOpDurableRecoveryLocalDeadlineArmPort :
    AndroidPlatformDurableRecoveryLocalDeadlineArmPort {
    override fun arm(request: AndroidPlatformDurableRecoveryWakeArmRequest) = Unit
}

/** Observer-only evidence; diagnostic failures cannot affect watchdog admission. */
internal data class AndroidPlatformDurableRecoveryDeadlineInvocation(
    val recordedUnixMs: Long,
    val processID: Int,
    val slot: AndroidPlatformDurableRecoveryDeadlineSlot,
    val baton: AndroidPlatformDurableRecoveryDeadlineBaton,
    val rearmConfirmed: Boolean,
)

internal fun interface AndroidPlatformDurableRecoveryDeadlineInvocationReporter {
    fun report(invocation: AndroidPlatformDurableRecoveryDeadlineInvocation)
}

internal object AndroidPlatformDurableRecoveryDeadlineDiagnostics {
    private val noOp = AndroidPlatformDurableRecoveryDeadlineInvocationReporter {}

    @Volatile
    private var reporter: AndroidPlatformDurableRecoveryDeadlineInvocationReporter = noOp

    @Synchronized
    fun install(
        replacement: AndroidPlatformDurableRecoveryDeadlineInvocationReporter,
    ): AndroidPlatformDurableRecoveryDeadlineInvocationReporter = reporter.also {
        reporter = replacement
    }

    fun reportSafely(invocation: AndroidPlatformDurableRecoveryDeadlineInvocation) {
        runCatching { reporter.report(invocation) }
    }
}

/** Pure live-process decision used after the next OS baton is already confirmed. */
internal enum class AndroidPlatformDurableRecoveryDeadlineLiveDecision {
    Converged,
    YieldToLiveOwner,
    Recover,
    ReplaceCurrentProcess,
}

internal object AndroidPlatformDurableRecoveryDeadlineLivePolicy {
    fun decide(
        obligations: List<AndroidPlatformDurableRecoveryObligation>,
        currentLeaseOwner: String?,
        nowUnixMs: Long,
    ): AndroidPlatformDurableRecoveryDeadlineLiveDecision {
        val native = obligations.filter { obligation ->
            AndroidPlatformNativeServiceDispatchTicketPolicy.isNativeKind(obligation.kind) &&
                !obligation.state.terminal
        }
        if (native.isEmpty()) return AndroidPlatformDurableRecoveryDeadlineLiveDecision.Converged
        if (currentLeaseOwner.isNullOrBlank() || nowUnixMs <= 0) {
            return AndroidPlatformDurableRecoveryDeadlineLiveDecision.Recover
        }
        val strandedCurrentProcessOwner = native.any { obligation ->
            obligation.leaseOwner == currentLeaseOwner &&
                when (obligation.state) {
                    AndroidHostCommandEffectState.Claimed ->
                        (obligation.leaseUntilUnixMs ?: 0L) <= nowUnixMs
                    AndroidHostCommandEffectState.Unknown -> true
                    AndroidHostCommandEffectState.Ready,
                    AndroidHostCommandEffectState.Succeeded,
                    AndroidHostCommandEffectState.FailedTerminal,
                    AndroidHostCommandEffectState.Cancelled,
                    -> false
                }
        }
        if (strandedCurrentProcessOwner) {
            // An accepted gomobile call is deliberately allowed to outlive its Host-thread
            // timeout: publishing a second native call in this process would create two physical
            // truths. Once the durable claim is expired or Unknown, however, the same process can
            // no longer take it over either. The direct callback has already confirmed its next
            // persisted A/B baton, so process replacement is the only bounded way to discard the
            // old native lane and let a new process reconcile SQLite receipts and physical state.
            return AndroidPlatformDurableRecoveryDeadlineLiveDecision.ReplaceCurrentProcess
        }
        val recoverable = native.any { obligation ->
            when (obligation.state) {
                AndroidHostCommandEffectState.Ready -> false
                AndroidHostCommandEffectState.Claimed ->
                    obligation.leaseOwner != currentLeaseOwner ||
                        (obligation.leaseUntilUnixMs ?: 0L) <= nowUnixMs
                AndroidHostCommandEffectState.Unknown -> true
                AndroidHostCommandEffectState.Succeeded,
                AndroidHostCommandEffectState.FailedTerminal,
                AndroidHostCommandEffectState.Cancelled,
                -> false
            }
        }
        return if (recoverable) {
            AndroidPlatformDurableRecoveryDeadlineLiveDecision.Recover
        } else {
            AndroidPlatformDurableRecoveryDeadlineLiveDecision.YieldToLiveOwner
        }
    }
}

internal fun interface AndroidPlatformDurableRecoveryLocalDeadlineHandle {
    fun cancel()
}

internal fun interface AndroidPlatformDurableRecoveryLocalDeadlineScheduler {
    /** Schedules asynchronously; [action] must never run before this method returns. */
    fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidPlatformDurableRecoveryLocalDeadlineHandle
}

internal data class AndroidPlatformDurableRecoveryLocalDeadlineSnapshot(
    val obligations: List<AndroidPlatformDurableRecoveryObligation>,
    val currentLeaseOwner: String?,
)

/**
 * Bounded same-process fallback for an OEM which accepted JobScheduler work but did not deliver it.
 *
 * A timer carries no execution capability. At its deadline it re-reads the complete Authority and
 * delegates to the same pure policy as the persisted JobService. Process replacement is possible
 * only for an expired/Unknown native claim owned by this exact process. Ready work, another process'
 * claim, a missing composition, or already-converged work can never terminate the process.
 */
internal class AndroidPlatformDurableRecoveryLocalDeadlineOwner(
    private val clock: () -> Long,
    private val scheduler: AndroidPlatformDurableRecoveryLocalDeadlineScheduler,
    private val snapshot: () -> AndroidPlatformDurableRecoveryLocalDeadlineSnapshot?,
    private val replaceCurrentProcess: () -> Unit,
    private val reportFailure: (String, Throwable) -> Unit = { _, _ -> },
    private val expiryGraceMs: Long = DEFAULT_EXPIRY_GRACE_MS,
    private val readRetryMs: Long = DEFAULT_READ_RETRY_MS,
) {
    private data class Entry(
        val request: AndroidPlatformDurableRecoveryWakeArmRequest,
        val generation: Long,
        var readFailures: Int = 0,
        var handle: AndroidPlatformDurableRecoveryLocalDeadlineHandle? = null,
    )

    private val lock = Any()
    private val entries = mutableMapOf<String, Entry>()
    private var nextGeneration = 0L

    init {
        require(expiryGraceMs > 0) { "local recovery expiry grace must be positive" }
        require(readRetryMs > 0) { "local recovery read retry must be positive" }
    }

    fun arm(request: AndroidPlatformDurableRecoveryWakeArmRequest) {
        val nowUnixMs = clock()
        require(nowUnixMs > 0) { "local recovery deadline clock is invalid" }
        val replacement = synchronized(lock) {
            val current = entries[request.effectID]
            if (current != null) {
                if (current.request.nextAttempt > request.nextAttempt) return
                if (current.request.nextAttempt == request.nextAttempt) {
                    require(current.request == request) {
                        "local recovery deadline changed one exact attempt"
                    }
                    return
                }
            }
            check(nextGeneration < Long.MAX_VALUE) {
                "local recovery deadline generation exhausted"
            }
            nextGeneration += 1L
            Entry(request, nextGeneration).also { entries[request.effectID] = it } to current
        }
        replacement.second?.handle?.cancelSafely()
        schedule(
            entry = replacement.first,
            delayMs = delayUntil(replacement.first.request.leaseUntilUnixMs, nowUnixMs),
        )
    }

    private fun schedule(entry: Entry, delayMs: Long) {
        require(delayMs > 0) { "local recovery deadline delay must be positive" }
        val handle = try {
            scheduler.schedule(delayMs) {
                evaluate(entry.request.effectID, entry.generation)
            }
        } catch (failure: Throwable) {
            synchronized(lock) {
                if (entries[entry.request.effectID] === entry) {
                    entries.remove(entry.request.effectID)
                }
            }
            throw failure
        }
        val retained = synchronized(lock) {
            val current = entries[entry.request.effectID]
            if (current === entry && current.generation == entry.generation) {
                current.handle = handle
                true
            } else {
                false
            }
        }
        if (!retained) handle.cancelSafely()
    }

    private fun evaluate(effectID: String, generation: Long) {
        val entry = synchronized(lock) {
            entries[effectID]
                ?.takeIf { candidate -> candidate.generation == generation }
                ?.also { candidate -> candidate.handle = null }
        } ?: return
        val nowUnixMs = clock()
        if (nowUnixMs <= 0) {
            retryRead(entry, IllegalStateException("local recovery deadline clock is invalid"))
            return
        }
        val observed = try {
            snapshot()
        } catch (failure: Throwable) {
            retryRead(entry, failure)
            return
        }
        if (observed == null) {
            complete(entry)
            return
        }
        when (
            AndroidPlatformDurableRecoveryDeadlineLivePolicy.decide(
                obligations = observed.obligations,
                currentLeaseOwner = observed.currentLeaseOwner,
                nowUnixMs = nowUnixMs,
            )
        ) {
            AndroidPlatformDurableRecoveryDeadlineLiveDecision.ReplaceCurrentProcess -> {
                complete(entry)
                replaceCurrentProcess()
            }
            AndroidPlatformDurableRecoveryDeadlineLiveDecision.YieldToLiveOwner -> {
                val exact = observed.obligations.singleOrNull { obligation ->
                    obligation.effectID == entry.request.effectID &&
                        obligation.attempt == entry.request.nextAttempt &&
                        obligation.kind == entry.request.kind
                }
                val leaseUntil = exact?.leaseUntilUnixMs
                if (
                    exact?.state == AndroidHostCommandEffectState.Claimed &&
                    exact.leaseOwner == observed.currentLeaseOwner &&
                    leaseUntil != null &&
                    leaseUntil > nowUnixMs
                ) {
                    schedule(entry, delayUntil(leaseUntil, nowUnixMs))
                } else {
                    complete(entry)
                }
            }
            AndroidPlatformDurableRecoveryDeadlineLiveDecision.Converged,
            AndroidPlatformDurableRecoveryDeadlineLiveDecision.Recover,
            -> complete(entry)
        }
    }

    private fun retryRead(entry: Entry, failure: Throwable) {
        runCatching {
            reportFailure("local durable recovery Authority observation failed", failure)
        }
        val retry = synchronized(lock) {
            val current = entries[entry.request.effectID]
            if (current !== entry || current.readFailures >= MAX_READ_RETRIES) {
                if (current === entry) entries.remove(entry.request.effectID)
                false
            } else {
                current.readFailures += 1
                true
            }
        }
        if (retry) schedule(entry, readRetryMs)
    }

    private fun complete(entry: Entry) {
        val handle = synchronized(lock) {
            if (entries[entry.request.effectID] !== entry) return
            entries.remove(entry.request.effectID)?.handle
        }
        handle?.cancelSafely()
    }

    private fun delayUntil(deadlineUnixMs: Long, nowUnixMs: Long): Long {
        val remaining = (deadlineUnixMs - nowUnixMs).coerceAtLeast(0L)
        return if (remaining > Long.MAX_VALUE - expiryGraceMs) {
            Long.MAX_VALUE
        } else {
            (remaining + expiryGraceMs).coerceAtLeast(1L)
        }
    }

    private fun AndroidPlatformDurableRecoveryLocalDeadlineHandle.cancelSafely() {
        runCatching(::cancel)
    }

    private companion object {
        const val DEFAULT_EXPIRY_GRACE_MS = 1_000L
        const val DEFAULT_READ_RETRY_MS = 1_000L
        const val MAX_READ_RETRIES = 3
    }
}

/** Same-process fallback; the persisted A/B watchdog remains the successor authority. */
internal object AndroidNetpilotDurableRecoveryLocalDeadlineWatchdog {
    private val executor = Executors.newSingleThreadScheduledExecutor { runnable ->
        Thread(runnable, "netpilot-local-recovery-deadline").apply { isDaemon = true }
    }
    private val owner = AndroidPlatformDurableRecoveryLocalDeadlineOwner(
        clock = System::currentTimeMillis,
        scheduler = AndroidPlatformDurableRecoveryLocalDeadlineScheduler { delayMs, action ->
            val future: ScheduledFuture<*> = executor.schedule(
                action,
                delayMs,
                TimeUnit.MILLISECONDS,
            )
            AndroidPlatformDurableRecoveryLocalDeadlineHandle {
                future.cancel(false)
            }
        },
        snapshot = {
            AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()?.let { composition ->
                AndroidPlatformDurableRecoveryLocalDeadlineSnapshot(
                    obligations = composition.repository
                        .snapshotAuthority()
                        .durableRecoveryObligations(),
                    currentLeaseOwner = composition.nativeRuntimeProcessEpoch?.leaseOwner(),
                )
            }
        },
        replaceCurrentProcess = AndroidPlatformDurableRecoveryCurrentProcessReplacement::replace,
        reportFailure = { message, failure ->
            NetpilotLog.e("RecoveryTakeover", message, failure)
        },
    )

    fun armSafely(request: AndroidPlatformDurableRecoveryWakeArmRequest) {
        runCatching { owner.arm(request) }.onFailure { failure ->
            NetpilotLog.e(
                "RecoveryTakeover",
                "local durable recovery deadline could not be armed; persisted watchdog retained",
                failure,
            )
        }
    }
}

/** Last-resort process fence after a confirmed successor recovery baton is already durable. */
internal object AndroidPlatformDurableRecoveryCurrentProcessReplacement {
    fun replace() {
        NetpilotLog.e(
            "RecoveryTakeover",
            "expired native work is still owned by this process; replacing the process for " +
                "durable recovery",
        )
        android.os.Process.killProcess(android.os.Process.myPid())
    }
}

/** A direct barrier is valid only before any process composition or WorkManager ingress exists. */
internal object AndroidPlatformDirectRecoveryPriorityAdmissionPolicy {
    fun shouldActivateBarrier(
        compositionAlreadyOwned: Boolean,
        workManagerInitialized: Boolean,
    ): Boolean = !compositionAlreadyOwned && !workManagerInitialized
}

private class AndroidJobSchedulerDurableRecoveryDeadlineJobPort(
    context: Context,
    private val jobScheduler: JobScheduler = context.applicationContext
        .getSystemService(JobScheduler::class.java),
) : AndroidPlatformDurableRecoveryDeadlineJobPort {
    private val applicationContext = context.applicationContext

    override fun schedule(request: AndroidPlatformDurableRecoveryDeadlineSchedule): Boolean {
        val component = ComponentName(
            applicationContext,
            when (request.slot) {
                AndroidPlatformDurableRecoveryDeadlineSlot.A ->
                    AndroidPlatformDurableRecoveryDeadlineJobServiceA::class.java
                AndroidPlatformDurableRecoveryDeadlineSlot.B ->
                    AndroidPlatformDurableRecoveryDeadlineJobServiceB::class.java
            },
        )
        val extras = PersistableBundle().apply {
            putString(TOKEN_KEY, request.baton.token)
            putLong(ORDINAL_KEY, request.baton.ordinal)
        }
        val job = JobInfo.Builder(request.slot.jobID, component)
            .setMinimumLatency(request.delayMs)
            .setOverrideDeadline(request.delayMs)
            .setBackoffCriteria(10_000L, JobInfo.BACKOFF_POLICY_LINEAR)
            .setPersisted(true)
            .setExtras(extras)
            .build()
        return jobScheduler.schedule(job) == JobScheduler.RESULT_SUCCESS
    }

    override fun cancel(slot: AndroidPlatformDurableRecoveryDeadlineSlot) {
        jobScheduler.cancel(slot.jobID)
    }

    companion object {
        const val TOKEN_KEY = "netpilot_deadline_token"
        const val ORDINAL_KEY = "netpilot_deadline_ordinal"
    }
}

/** Process singleton shared by the scheduler and both independent JobService components. */
internal object AndroidNetpilotDurableRecoveryDeadlineWatchdog {
    private val lock = Any()

    @Volatile
    private var owner: AndroidPlatformDurableRecoveryDeadlineOwner? = null

    fun arm(context: Context) {
        owner(context).arm()
    }

    fun acceptAndRearm(
        context: Context,
        slot: AndroidPlatformDurableRecoveryDeadlineSlot,
        baton: AndroidPlatformDurableRecoveryDeadlineBaton,
    ): AndroidPlatformDurableRecoveryDeadlineAdmission =
        owner(context).acceptAndRearm(slot, baton)

    fun cancelIfCurrent(context: Context, token: String): Boolean =
        owner(context).cancelIfCurrent(token)

    private fun owner(context: Context): AndroidPlatformDurableRecoveryDeadlineOwner =
        owner ?: synchronized(lock) {
            owner ?: AndroidPlatformDurableRecoveryDeadlineOwner(
                AndroidJobSchedulerDurableRecoveryDeadlineJobPort(context.applicationContext),
            ).also { owner = it }
        }
}

/** Process singleton; a poisoned takeover owner can recover only when Android restarts the process. */
internal object AndroidNetpilotDurableRecoveryDeadlineTakeovers {
    private val owner = AndroidPlatformDurableRecoveryDeadlineTakeoverOwner(
        reportTerminal = { terminal ->
            applyBarrierPolicy(terminal)
            val message = "direct recovery takeover ${terminal.kind.name}: ${terminal.name}; " +
                terminal.detail
            val failure = terminal.cause
            when (terminal.kind) {
                AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.Acknowledged ->
                    NetpilotLog.i("RecoveryTakeover", message)
                AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.StartTimedOut,
                AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind
                    .RunningDeadlineRejectedBeforeAction,
                AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind
                    .RunningTimedOutOutcomeUnknown,
                AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind
                    .ActionFailedOutcomeUnknown,
                AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind
                    .RejectedOwnerPoisoned,
                -> NetpilotLog.e("RecoveryTakeover", message, failure)
                else -> NetpilotLog.w("RecoveryTakeover", message, failure)
            }
        },
    )

    fun dispatch(
        name: String,
        action: () -> AndroidDurableRecoveryForegroundTakeoverOutcome,
    ): Boolean = owner.dispatch(name, action)

    fun snapshot(): AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerSnapshot = owner.snapshot()

    private fun applyBarrierPolicy(
        terminal: AndroidPlatformDurableRecoveryDeadlineTakeoverTerminal,
    ) {
        val action = AndroidPlatformDurableRecoveryTakeoverBarrierPolicy.decide(terminal.kind)
        val actionLabel = when (action) {
            AndroidPlatformDurableRecoveryTakeoverBarrierAction.AwaitAuthorityTerminal -> return
            AndroidPlatformDurableRecoveryTakeoverBarrierAction.CheckFixedExpiry ->
                "fixed-expiry check"
        }
        val reason = "direct recovery takeover ${terminal.kind.name.lowercase()}"
        val acceptedFailure: (AndroidPlatformDirectRecoveryReleaseTerminal) -> Unit =
            { releaseTerminal ->
                // Every takeover admission follows a confirmed alternate A/B baton; release-owner
                // failure must never be interpreted as loss of the durable JobScheduler retry.
                NetpilotLog.e(
                    "RecoveryTakeover",
                    "WorkManager $actionLabel ${releaseTerminal.kind.name} failed; " +
                        "the confirmed deadline baton remains armed",
                    releaseTerminal.cause,
                )
            }
        val accepted = runCatching {
            when (action) {
                AndroidPlatformDurableRecoveryTakeoverBarrierAction.AwaitAuthorityTerminal -> true
                AndroidPlatformDurableRecoveryTakeoverBarrierAction.CheckFixedExpiry ->
                    AndroidNetpilotDirectRecoveryWorkManagerBarrier.expireAsync(
                        reason = reason,
                        onAcceptedFailure = acceptedFailure,
                    )
            }
        }.getOrElse { failure ->
            NetpilotLog.e(
                "RecoveryTakeover",
                "WorkManager $actionLabel dispatch failed; " +
                    "the confirmed deadline baton remains armed",
                failure,
            )
            false
        }
        if (!accepted) {
            // Pre-admission rejection has no asynchronous settlement callback. The exact next A/B
            // baton was confirmed before launchRecoveryService was reachable.
            NetpilotLog.e(
                "RecoveryTakeover",
                "WorkManager $actionLabel was not admitted; " +
                    "the confirmed deadline baton remains armed",
            )
        }
    }
}

private fun decodeDeadlineBaton(
    params: JobParameters,
    slot: AndroidPlatformDurableRecoveryDeadlineSlot,
): AndroidPlatformDurableRecoveryDeadlineBaton? = runCatching {
    check(params.jobId == slot.jobID) { "durable recovery deadline job ID crossed slots" }
    AndroidPlatformDurableRecoveryDeadlineBaton(
        token = checkNotNull(
            params.extras.getString(
                AndroidJobSchedulerDurableRecoveryDeadlineJobPort.TOKEN_KEY,
            ),
        ),
        ordinal = params.extras.getLong(
            AndroidJobSchedulerDurableRecoveryDeadlineJobPort.ORDINAL_KEY,
            0L,
        ),
    )
}.getOrNull()

/** Shared implementation; A and B remain distinct framework components and ServiceRecords. */
abstract class AndroidPlatformDurableRecoveryDeadlineJobService protected constructor(
    slotJobID: Int,
) : JobService() {
    private val slot = checkNotNull(
        AndroidPlatformDurableRecoveryDeadlineSlot.entries.singleOrNull { it.jobID == slotJobID },
    ) { "durable recovery deadline Service has an invalid slot" }
    private val completionOwner =
        AndroidPlatformDurableRecoveryDeadlineCompletionOwner<
            AndroidPlatformDurableRecoveryDeadlineBaton
            >()
    private val mainHandler by lazy(LazyThreadSafetyMode.NONE) { Handler(Looper.getMainLooper()) }

    final override fun onStartJob(params: JobParameters): Boolean {
        val baton = decodeDeadlineBaton(params, slot) ?: return false
        val admission = runCatching {
            AndroidNetpilotDurableRecoveryDeadlineWatchdog.acceptAndRearm(
                applicationContext,
                slot,
                baton,
            )
        }.getOrElse { return false }
        if (!admission.accepted) return false
        AndroidPlatformDurableRecoveryDeadlineDiagnostics.reportSafely(
            AndroidPlatformDurableRecoveryDeadlineInvocation(
                recordedUnixMs = System.currentTimeMillis(),
                processID = android.os.Process.myPid(),
                slot = slot,
                baton = baton,
                rearmConfirmed = admission.rearmConfirmed,
            ),
        )
        // A monotonic fallback deadline may have elapsed while this process was stopped. Opening
        // it here is idempotent. Release drain stays off the JobService main thread.
        AndroidNetpilotDirectRecoveryWorkManagerBarrier.expireAsync("deadline callback entry")

        if (!admission.rearmConfirmed) {
            // The current OS callback is already a valid recovery wake, so use it immediately while
            // also preserving its baton through JobScheduler backoff. The owner did not advance the
            // ordinal, allowing the retry to publish the missing alternate slot.
            val completion = completionOwner.register(baton, rescheduleOnStop = true)
            val retryPosted = mainHandler.post {
                completeRollingRearmRetryExactly(params, baton, completion)
            }
            if (!retryPosted) {
                // Preserve the accepted Job until a background owner either launches recovery and
                // asks the OS to retry, or onStopJob wins the exact completion ticket.
                val fallbackPosted =
                    AndroidNetpilotDirectRecoveryWorkManagerBarrier.dispatchAsync(
                        "rolling-rearm-handler-rejection",
                        onAcceptedFailure = {
                            completionOwner.complete(baton, completion) {
                                // The exact background action was accepted but never completed.
                                // Preserve JobScheduler backoff without replaying an outcome-unknown
                                // recovery launch on another lane in this process.
                                jobFinished(params, true)
                            }
                        },
                    ) {
                        completeRollingRearmRetryExactly(params, baton, completion)
                    }
                if (!fallbackPosted) {
                    // Both asynchronous facilities rejected before acceptance, so neither can
                    // own a later side effect. Settle the exact framework ticket synchronously and
                    // explicitly request JobScheduler backoff. Returning true remains required:
                    // this callback accepted asynchronous ownership before jobFinished closed it.
                    completeRollingRearmRetryExactly(params, baton, completion)
                }
            }
            return true
        }

        val composition = AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()
        if (composition == null) {
            launchRecoveryServiceWithColdProcessPriority()
            return false
        }

        val completion = completionOwner.register(baton, rescheduleOnStop = false)
        val dispatched = AndroidNetpilotTunnelTransitions.dispatch(
            name = "durable-recovery-deadline-${slot.name.lowercase()}-${baton.ordinal}",
            onAcceptedFailure = {
                completionOwner.complete(baton, completion) {
                    jobFinished(params, true)
                }
            },
        ) {
            val decision = runCatching {
                composition.repository.snapshotAuthority().durableRecoveryObligations()
            }.getOrNull()?.let { obligations ->
                AndroidPlatformDurableRecoveryDeadlineLivePolicy.decide(
                    obligations = obligations,
                    currentLeaseOwner = composition.nativeRuntimeProcessEpoch?.leaseOwner(),
                    nowUnixMs = System.currentTimeMillis(),
                )
            }
            completionOwner.complete(baton, completion) {
                when (decision) {
                    AndroidPlatformDurableRecoveryDeadlineLiveDecision.Converged ->
                        AndroidNetpilotDurableRecoveryDeadlineWatchdog.cancelIfCurrent(
                            applicationContext,
                            baton.token,
                        )
                    AndroidPlatformDurableRecoveryDeadlineLiveDecision.Recover ->
                        launchRecoveryService()
                    AndroidPlatformDurableRecoveryDeadlineLiveDecision.ReplaceCurrentProcess -> {
                        // Consume this exact callback before terminating. The alternate persisted
                        // baton was confirmed before this branch and will create the successor
                        // process; retaining the current job as an additional retry is unnecessary.
                        jobFinished(params, false)
                        AndroidPlatformDurableRecoveryCurrentProcessReplacement.replace()
                        return@complete
                    }
                    AndroidPlatformDurableRecoveryDeadlineLiveDecision.YieldToLiveOwner,
                    null,
                    -> Unit
                }
                jobFinished(params, false)
            }
        }
        if (!dispatched) {
            completionOwner.abandon(baton)
            return false
        }
        return true
    }

    final override fun onStopJob(params: JobParameters): Boolean {
        val baton = decodeDeadlineBaton(params, slot) ?: return false
        // A confirmed alternate owns the normal path. A rearm-failure callback posts an explicit
        // retry before returning; if framework stop wins that race, preserve the same retry policy.
        return completionOwner.stop(baton)
    }

    /** Last-resort exact settlement when neither asynchronous facility accepted the retry. */
    private fun completeRollingRearmRetryExactly(
        params: JobParameters,
        baton: AndroidPlatformDurableRecoveryDeadlineBaton,
        completion: AndroidPlatformDurableRecoveryDeadlineCompletionOwner.Ticket,
    ) {
        completionOwner.complete(baton, completion) {
            try {
                launchRecoveryServiceWithColdProcessPriority()
            } finally {
                // A recovery launch failure must not consume the only retryable OS baton.
                jobFinished(params, true)
            }
        }
    }

    /** Applies the same cold-ingress priority fence even when rolling rearm needs OS backoff. */
    private fun launchRecoveryServiceWithColdProcessPriority() {
        val compositionAlreadyOwned =
            AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull() != null
        if (
            AndroidPlatformDirectRecoveryPriorityAdmissionPolicy.shouldActivateBarrier(
                compositionAlreadyOwned = compositionAlreadyOwned,
                workManagerInitialized = WorkManager.isInitialized(),
            )
        ) {
            launchColdRecoveryServiceBehindWorkManagerBarrier()
        } else {
            // WorkManager-created and already-composed processes keep their existing ingress.
            // Deferring it would move attempt+1 replacement past the native terminal receipt.
            launchRecoveryService()
        }
    }

    private fun launchColdRecoveryServiceBehindWorkManagerBarrier() {
        val admission =
            AndroidNetpilotDirectRecoveryWorkManagerBarrier.activateForColdLaunch(
                applicationContext,
            ) ?: return
        if (!admission.ownsServiceLaunch) return
        val delayMs = maxOf(
            0L,
            admission.deadlineElapsedMs - SystemClock.elapsedRealtime(),
        )
        val expiryPosted = mainHandler.postDelayed(
            {
                AndroidNetpilotDirectRecoveryWorkManagerBarrier.expireAsync("barrier deadline")
            },
            delayMs,
        )
        if (!expiryPosted) {
            NetpilotLog.w(
                "RecoveryTakeover",
                "local barrier expiry callback was rejected; " +
                    "the confirmed deadline baton owns fixed-expiry delivery",
            )
            AndroidNetpilotDirectRecoveryWorkManagerBarrier.expireAsync(
                "expiry callback rejection",
            )
        }
        if (!launchRecoveryService()) {
            // Boolean non-admission does not prove that another accepted or outcome-unknown ticket
            // cannot still cover this barrier generation. Only inspect the fixed deadline here.
            AndroidNetpilotDirectRecoveryWorkManagerBarrier.expireAsync(
                "recovery Service launch not admitted",
            )
        }
    }

    private fun launchRecoveryService(): Boolean {
        val context = applicationContext
        return AndroidNetpilotDurableRecoveryDeadlineTakeovers.dispatch(
            name = "deadline-${slot.name.lowercase()}",
        ) {
            AndroidDurableRecoveryForegroundTakeoverClient(
                launcher = AndroidDurableRecoveryForegroundTakeoverLauncher { request ->
                    val intent = AndroidPlatformNativeServiceIntentCodec.createRecovery(
                        context,
                        request.generation,
                    )
                    if (android.os.Build.VERSION.SDK_INT >= android.os.Build.VERSION_CODES.O) {
                        context.startForegroundService(intent)
                    } else {
                        context.startService(intent)
                    }
                },
                timeoutNanos = TimeUnit.SECONDS.toNanos(
                    RECOVERY_TAKEOVER_TIMEOUT_SECONDS,
                ),
            ).launchAndAwaitAcknowledgement()
        }
    }

    private companion object {
        const val RECOVERY_TAKEOVER_TIMEOUT_SECONDS = 30L
    }
}

class AndroidPlatformDurableRecoveryDeadlineJobServiceA :
    AndroidPlatformDurableRecoveryDeadlineJobService(
        AndroidPlatformDurableRecoveryDeadlineSlot.A.jobID,
    )

class AndroidPlatformDurableRecoveryDeadlineJobServiceB :
    AndroidPlatformDurableRecoveryDeadlineJobService(
        AndroidPlatformDurableRecoveryDeadlineSlot.B.jobID,
    )

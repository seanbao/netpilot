package app.netpilot.android

import java.util.concurrent.CountDownLatch
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit

private typealias AndroidPlatformDirectRecoveryDeferredWorkManagerCallback =
    (AndroidPlatformDirectRecoveryWorkManagerBarrierRelease) -> Unit

/** Stable identity used to replace duplicate deferred WorkManager arms without retaining closures. */
internal data class AndroidPlatformDirectRecoveryWorkManagerDeferralKey(
    val value: String,
) {
    init {
        require(value.isNotBlank()) { "direct recovery WorkManager deferral key must not be blank" }
    }
}

/** Atomic scheduler-facing gate; neither callback nor gate transports durable Authority. */
internal interface AndroidPlatformDirectRecoveryWorkManagerDeferral {
    fun isActive(): Boolean

    /**
     * Runs [immediate] under a WorkManager-opening lease, or registers [deferred] behind an active
     * direct barrier. [prepareForDeferral] runs before registration and reports through the Boolean
     * argument when a release race falls back to the immediate path.
     */
    fun runOrDefer(
        prepareForDeferral: () -> Unit = {},
        immediate: (preparedForDeferral: Boolean) -> Unit,
        deferred: () -> Unit,
        coalescingKey: AndroidPlatformDirectRecoveryWorkManagerDeferralKey? = null,
        onCapacityOverflow: () -> Unit = deferred,
    ): Boolean
}

internal data object AndroidPlatformNoOpDirectRecoveryWorkManagerDeferral :
    AndroidPlatformDirectRecoveryWorkManagerDeferral {
    override fun isActive(): Boolean = false

    override fun runOrDefer(
        prepareForDeferral: () -> Unit,
        immediate: (preparedForDeferral: Boolean) -> Unit,
        deferred: () -> Unit,
        coalescingKey: AndroidPlatformDirectRecoveryWorkManagerDeferralKey?,
        onCapacityOverflow: () -> Unit,
    ): Boolean {
        immediate(false)
        return false
    }
}

/** Why a direct-recovery barrier released deferred WorkManager operations. */
internal enum class AndroidPlatformDirectRecoveryWorkManagerBarrierRelease {
    Inactive,
    Terminal,
    Fallback,
}

/** Atomic activation result that elects exactly one cold Service launcher per barrier session. */
internal data class AndroidPlatformDirectRecoveryColdLaunchAdmission(
    val deadlineElapsedMs: Long,
    val ownsServiceLaunch: Boolean,
) {
    init {
        require(deadlineElapsedMs >= 0) {
            "direct recovery cold-launch deadline must be monotonic"
        }
    }
}

/**
 * Process-local barrier that keeps WorkManager dormant while direct cold recovery has priority.
 *
 * The barrier deliberately has no Android framework dependency. A session is admitted once with a
 * monotonic deadline. Re-admitting the same session returns the original deadline, while another
 * session is rejected until the current session reaches terminal state or falls back.
 *
 * Deferred callbacks are drained in registration order. Draining happens outside the state lock,
 * and callbacks registered while a drain is in progress join the tail of that same drain. A
 * callback failure therefore cannot strand the remaining callbacks; the first failure is rethrown
 * after every callback has been invoked exactly once, with later failures attached as suppressed
 * exceptions.
 */
internal class AndroidPlatformDirectRecoveryWorkManagerBarrier(
    private val timeoutMs: Long,
    private val maxDeferredCallbacks: Int = MAX_DEFERRED_CALLBACKS,
) {
    private data class DeferredCallback(
        val key: AndroidPlatformDirectRecoveryWorkManagerDeferralKey?,
        val callback: AndroidPlatformDirectRecoveryDeferredWorkManagerCallback,
    )

    private val lock = Any()
    private val deferred = ArrayList<DeferredCallback>()

    private var activeSession: String? = null
    private var activeDeadlineMonotonicMs = 0L
    private var drainingRelease: AndroidPlatformDirectRecoveryWorkManagerBarrierRelease? = null
    private var capacityOverflowed = false

    init {
        require(timeoutMs > 0) { "direct recovery WorkManager barrier timeout must be positive" }
        require(maxDeferredCallbacks >= 2) {
            "direct recovery WorkManager barrier callback capacity must be at least two"
        }
    }

    /**
     * Activates [session] and returns its fixed monotonic deadline.
     *
     * The same session is idempotent and never refreshes its deadline. `null` means another session
     * is active or the previous session is still flushing its callbacks.
     */
    fun activate(session: String, nowMonotonicMs: Long): Long? {
        requireSession(session)
        requireMonotonicTime(nowMonotonicMs)
        return synchronized(lock) {
            activeSession?.let { current ->
                return@synchronized if (current == session) {
                    activeDeadlineMonotonicMs
                } else {
                    null
                }
            }
            if (drainingRelease != null) return@synchronized null
            check(nowMonotonicMs <= Long.MAX_VALUE - timeoutMs) {
                "direct recovery WorkManager barrier deadline overflow"
            }
            activeSession = session
            activeDeadlineMonotonicMs = nowMonotonicMs + timeoutMs
            activeDeadlineMonotonicMs
        }
    }

    /** Activates [session] and atomically elects its only cold recovery Service launcher. */
    fun activateForColdLaunch(
        session: String,
        nowMonotonicMs: Long,
        onRelease: ((AndroidPlatformDirectRecoveryWorkManagerBarrierRelease) -> Unit)? = null,
    ): AndroidPlatformDirectRecoveryColdLaunchAdmission? {
        requireSession(session)
        requireMonotonicTime(nowMonotonicMs)
        return synchronized(lock) {
            activeSession?.let { current ->
                return@synchronized if (current == session) {
                    AndroidPlatformDirectRecoveryColdLaunchAdmission(
                        deadlineElapsedMs = activeDeadlineMonotonicMs,
                        ownsServiceLaunch = false,
                    )
                } else {
                    null
                }
            }
            if (drainingRelease != null) return@synchronized null
            check(nowMonotonicMs <= Long.MAX_VALUE - timeoutMs) {
                "direct recovery WorkManager barrier deadline overflow"
            }
            activeSession = session
            activeDeadlineMonotonicMs = nowMonotonicMs + timeoutMs
            onRelease?.let { callback -> addUnkeyedLocked(callback) }
            AndroidPlatformDirectRecoveryColdLaunchAdmission(
                deadlineElapsedMs = activeDeadlineMonotonicMs,
                ownsServiceLaunch = true,
            )
        }
    }

    /** Returns `true` from activation until the last deferred callback finishes flushing. */
    fun isActive(): Boolean = synchronized(lock) {
        activeSession != null || drainingRelease != null
    }

    /** Read-only fixed-deadline check; callers may avoid entering a release phase before it is due. */
    fun isExpiredAt(nowMonotonicMs: Long): Boolean {
        requireMonotonicTime(nowMonotonicMs)
        return synchronized(lock) {
            activeSession != null && nowMonotonicMs >= activeDeadlineMonotonicMs
        }
    }

    /**
     * Registers [callback] only when recovery is active or already flushing.
     *
     * Returns `true` when the callback was deferred. When it returns `false`, the callback has not
     * run and the caller remains responsible for executing its normal inactive path.
     */
    fun deferWithReleaseIfActive(
        callback: (AndroidPlatformDirectRecoveryWorkManagerBarrierRelease) -> Unit,
    ): Boolean = synchronized(lock) {
        if (activeSession == null && drainingRelease == null) return@synchronized false
        addUnkeyedLocked(callback)
        true
    }

    /**
     * Defers one keyed WorkManager arm while bounding retained closures.
     *
     * A duplicate key replaces its older callback in place. If distinct-key churn reaches the hard
     * capacity, every keyed callback collapses to one caller-supplied Authority-wide scan. Unkeyed
     * release callbacks are preserved, and later keyed callers join the same broad-scan obligation.
     */
    fun deferCoalescingIfActive(
        key: AndroidPlatformDirectRecoveryWorkManagerDeferralKey,
        onCapacityOverflow: () -> Unit,
        callback: () -> Unit,
    ): Boolean = synchronized(lock) {
        if (activeSession == null && drainingRelease == null) return@synchronized false
        if (capacityOverflowed) return@synchronized true

        val existingIndex = deferred.indexOfFirst { entry -> entry.key == key }
        val wrapped = DeferredCallback(key = key) { _ -> callback() }
        if (existingIndex >= 0) {
            deferred[existingIndex] = wrapped
            return@synchronized true
        }
        if (deferred.size < maxDeferredCallbacks) {
            deferred += wrapped
            return@synchronized true
        }

        deferred.removeAll { entry -> entry.key != null }
        if (deferred.size >= maxDeferredCallbacks) {
            throw RejectedExecutionException(
                "direct recovery WorkManager barrier has no slot for its capacity fallback",
            )
        }
        deferred += DeferredCallback(key = null) { _ -> onCapacityOverflow() }
        capacityOverflowed = true
        true
    }

    /** Registers a release-reason agnostic operation only while the barrier is active. */
    fun deferIfActive(callback: () -> Unit): Boolean =
        deferWithReleaseIfActive {
            _: AndroidPlatformDirectRecoveryWorkManagerBarrierRelease -> callback()
        }

    /**
     * Defers [callback] behind active recovery or executes it immediately with `Inactive`.
     *
     * The return value is `true` only when execution was deferred.
     */
    fun runOrDeferWithRelease(
        callback: (AndroidPlatformDirectRecoveryWorkManagerBarrierRelease) -> Unit,
    ): Boolean {
        if (deferWithReleaseIfActive(callback)) return true
        callback(AndroidPlatformDirectRecoveryWorkManagerBarrierRelease.Inactive)
        return false
    }

    /** Defers a release-reason agnostic operation or runs it immediately while inactive. */
    fun runOrDefer(callback: () -> Unit): Boolean =
        runOrDeferWithRelease {
            _: AndroidPlatformDirectRecoveryWorkManagerBarrierRelease -> callback()
        }

    fun resolveTerminal(session: String): Boolean = resolve(
        session,
        AndroidPlatformDirectRecoveryWorkManagerBarrierRelease.Terminal,
    )

    fun resolveFallback(session: String): Boolean = resolve(
        session,
        AndroidPlatformDirectRecoveryWorkManagerBarrierRelease.Fallback,
    )

    /** Resolves the active session as fallback once its fixed deadline has elapsed. */
    fun expire(nowMonotonicMs: Long): Boolean {
        requireMonotonicTime(nowMonotonicMs)
        val shouldDrain = synchronized(lock) {
            if (activeSession == null || nowMonotonicMs < activeDeadlineMonotonicMs) {
                false
            } else {
                beginDrainLocked(AndroidPlatformDirectRecoveryWorkManagerBarrierRelease.Fallback)
                true
            }
        }
        if (!shouldDrain) return false
        drain(AndroidPlatformDirectRecoveryWorkManagerBarrierRelease.Fallback)
        return true
    }

    private fun resolve(
        session: String,
        release: AndroidPlatformDirectRecoveryWorkManagerBarrierRelease,
    ): Boolean {
        requireSession(session)
        val shouldDrain = synchronized(lock) {
            if (activeSession != session) {
                false
            } else {
                beginDrainLocked(release)
                true
            }
        }
        if (!shouldDrain) return false
        drain(release)
        return true
    }

    private fun beginDrainLocked(
        release: AndroidPlatformDirectRecoveryWorkManagerBarrierRelease,
    ) {
        check(activeSession != null) { "direct recovery WorkManager barrier is inactive" }
        check(drainingRelease == null) { "direct recovery WorkManager barrier is already draining" }
        activeSession = null
        activeDeadlineMonotonicMs = 0L
        drainingRelease = release
    }

    private fun drain(release: AndroidPlatformDirectRecoveryWorkManagerBarrierRelease) {
        var firstFailure: Throwable? = null
        while (true) {
            val callback = synchronized(lock) {
                check(drainingRelease == release) {
                    "direct recovery WorkManager barrier drain ownership changed"
                }
                if (deferred.isEmpty()) {
                    drainingRelease = null
                    capacityOverflowed = false
                    null
                } else {
                    deferred.removeAt(0).callback
                }
            } ?: break

            try {
                callback(release)
            } catch (failure: Throwable) {
                if (firstFailure == null) {
                    firstFailure = failure
                } else if (firstFailure !== failure) {
                    firstFailure.addSuppressed(failure)
                }
            }
        }
        firstFailure?.let { throw it }
    }

    internal fun deferredCountForTests(): Int = synchronized(lock) { deferred.size }

    internal fun overflowedForTests(): Boolean = synchronized(lock) { capacityOverflowed }

    private fun addUnkeyedLocked(
        callback: AndroidPlatformDirectRecoveryDeferredWorkManagerCallback,
    ) {
        if (deferred.size >= maxDeferredCallbacks) {
            throw RejectedExecutionException(
                "direct recovery WorkManager barrier callback capacity is exhausted",
            )
        }
        deferred += DeferredCallback(key = null, callback = callback)
    }

    private companion object {
        const val MAX_DEFERRED_CALLBACKS = 1_024

        fun requireSession(session: String) {
            require(session.isNotBlank()) {
                "direct recovery WorkManager barrier session must not be blank"
            }
        }

        fun requireMonotonicTime(nowMonotonicMs: Long) {
            require(nowMonotonicMs >= 0) {
                "direct recovery WorkManager barrier monotonic time must not be negative"
            }
        }
    }
}

/**
 * Owns activation generations and keeps a release fenced until WorkManager handoff is admitted.
 *
 * Terminal callback failures and every fallback release request a broad WorkManager re-scan only
 * after the complete callback drain. When rearm is required, WorkManager initialization is
 * confirmed synchronously while the owner is still Releasing; a later cold callback therefore
 * cannot activate another direct generation in the check-to-open gap.
 */
internal class AndroidPlatformDirectRecoveryWorkManagerBarrierReleaseCoordinator<ContextT : Any>(
    private val barrier: AndroidPlatformDirectRecoveryWorkManagerBarrier,
    private val sessionPrefix: String,
    private val canActivate: (ContextT) -> Boolean = { true },
    private val initializeWorkManager: (ContextT) -> Unit,
    private val requestWorkManagerRearm: (Long, ContextT, String) -> Boolean,
    private val reportFailure: (String, Throwable) -> Unit,
) : AndroidPlatformDirectRecoveryWorkManagerDeferral {
    private enum class Phase {
        Idle,
        Opening,
        Active,
        Releasing,
    }

    private enum class ReleaseMode {
        Terminal,
        Fallback,
    }

    private data class ReleaseLease<ContextT>(
        val generation: Long,
        val session: String,
        val context: ContextT,
    )

    private val lock = Any()
    private var phase = Phase.Idle
    private var nextGeneration = 0L
    private var activeGeneration = 0L
    private var activeSession: String? = null
    private var activeContext: ContextT? = null
    private var workManagerOpeningCount = 0

    init {
        require(sessionPrefix.isNotBlank()) {
            "direct recovery release coordinator session prefix must not be blank"
        }
    }

    fun activateForColdLaunch(
        context: ContextT,
        nowMonotonicMs: Long,
    ): AndroidPlatformDirectRecoveryColdLaunchAdmission? = synchronized(lock) {
        when (phase) {
            Phase.Opening,
            Phase.Releasing,
            -> null
            Phase.Active -> barrier.activateForColdLaunch(
                checkNotNull(activeSession),
                nowMonotonicMs,
            )
            Phase.Idle -> {
                if (!canActivate(context)) return@synchronized null
                check(nextGeneration < Long.MAX_VALUE) {
                    "direct recovery activation generation exhausted"
                }
                val generation = nextGeneration + 1
                val session = "$sessionPrefix:$generation"
                val admission = checkNotNull(
                    barrier.activateForColdLaunch(session, nowMonotonicMs),
                ) { "idle direct recovery owner could not activate its barrier" }
                nextGeneration = generation
                activeGeneration = generation
                activeSession = session
                activeContext = context
                phase = Phase.Active
                admission
            }
        }
    }

    override fun isActive(): Boolean = synchronized(lock) {
        phase == Phase.Active || phase == Phase.Releasing
    }

    fun deferIfActive(callback: () -> Unit): Boolean = barrier.deferIfActive(callback)

    override fun runOrDefer(
        prepareForDeferral: () -> Unit,
        immediate: (preparedForDeferral: Boolean) -> Unit,
        deferred: () -> Unit,
        coalescingKey: AndroidPlatformDirectRecoveryWorkManagerDeferralKey?,
        onCapacityOverflow: () -> Unit,
    ): Boolean {
        var preparedForDeferral = false
        while (true) {
            if (acquireWorkManagerOpeningIfDirectInactive()) {
                try {
                    immediate(preparedForDeferral)
                } finally {
                    releaseWorkManagerOpening()
                }
                return false
            }

            if (!preparedForDeferral) {
                prepareForDeferral()
                preparedForDeferral = true
            }
            val deferredAccepted =
                if (coalescingKey == null) {
                    barrier.deferIfActive(deferred)
                } else {
                    barrier.deferCoalescingIfActive(
                        key = coalescingKey,
                        onCapacityOverflow = onCapacityOverflow,
                        callback = deferred,
                    )
                }
            if (deferredAccepted) return true

            // The observed direct generation completed while preparation ran. Claim Opening before
            // immediate WorkManager initialization, unless another direct generation already won.
            if (acquireWorkManagerOpeningAfterFailedDeferral()) {
                try {
                    immediate(preparedForDeferral)
                } finally {
                    releaseWorkManagerOpening()
                }
                return false
            }
        }
    }

    fun resolveTerminalSafely(): Boolean = releaseSafely(
        reason = "terminal",
        mode = ReleaseMode.Terminal,
    ) { lease ->
        barrier.resolveTerminal(lease.session)
    }

    fun resolveFallbackSafely(): Boolean = releaseSafely(
        reason = "fallback",
        mode = ReleaseMode.Fallback,
    ) { lease ->
        barrier.resolveFallback(lease.session)
    }

    fun expireSafely(nowMonotonicMs: Long): Boolean {
        // A soft takeover terminal commonly checks expiry well before the fixed lease boundary.
        // Keep that path read-only so it cannot transiently fence a concurrent Authority terminal.
        if (!barrier.isExpiredAt(nowMonotonicMs)) return false
        return releaseSafely(
            reason = "expiry",
            mode = ReleaseMode.Fallback,
        ) {
            barrier.expire(nowMonotonicMs)
        }
    }

    private fun releaseSafely(
        reason: String,
        mode: ReleaseMode,
        release: (ReleaseLease<ContextT>) -> Boolean,
    ): Boolean {
        val lease = beginRelease() ?: return false
        var released = false
        var releaseFailure: Throwable? = null
        try {
            released = release(lease)
        } catch (failure: Throwable) {
            // The pure barrier throws callback failures only after its complete ordered drain.
            releaseFailure = failure
        }

        if (!released && releaseFailure == null) {
            restoreActive(lease)
            return false
        }

        try {
            releaseFailure?.let { reportSafely(reason, it) }
            if (mode == ReleaseMode.Fallback || releaseFailure != null) {
                rearmWorkManagerSafely(lease, "$reason release")
            }
        } finally {
            finishRelease(lease)
        }
        return released && releaseFailure == null
    }

    private fun beginRelease(): ReleaseLease<ContextT>? = synchronized(lock) {
        if (phase != Phase.Active) return@synchronized null
        phase = Phase.Releasing
        ReleaseLease(
            generation = activeGeneration,
            session = checkNotNull(activeSession),
            context = checkNotNull(activeContext),
        )
    }

    private fun restoreActive(lease: ReleaseLease<ContextT>) = synchronized(lock) {
        check(phase == Phase.Releasing && activeGeneration == lease.generation) {
            "direct recovery release lease lost before restoration"
        }
        check(workManagerOpeningCount == 0) {
            "direct recovery expiry restoration overlapped WorkManager opening"
        }
        phase = Phase.Active
    }

    private fun finishRelease(lease: ReleaseLease<ContextT>) = synchronized(lock) {
        check(phase == Phase.Releasing && activeGeneration == lease.generation) {
            "direct recovery release lease lost before completion"
        }
        phase = if (workManagerOpeningCount == 0) Phase.Idle else Phase.Opening
        activeGeneration = 0L
        activeSession = null
        activeContext = null
    }

    private fun acquireWorkManagerOpeningIfDirectInactive(): Boolean = synchronized(lock) {
        when (phase) {
            Phase.Active,
            Phase.Releasing,
            -> false
            Phase.Idle -> {
                phase = Phase.Opening
                workManagerOpeningCount = 1
                true
            }
            Phase.Opening -> {
                workManagerOpeningCount += 1
                true
            }
        }
    }

    private fun acquireWorkManagerOpeningAfterFailedDeferral(): Boolean = synchronized(lock) {
        when (phase) {
            Phase.Active -> false
            Phase.Idle -> {
                phase = Phase.Opening
                workManagerOpeningCount = 1
                true
            }
            Phase.Opening,
            Phase.Releasing,
            -> {
                workManagerOpeningCount += 1
                true
            }
        }
    }

    private fun releaseWorkManagerOpening() = synchronized(lock) {
        check(workManagerOpeningCount > 0) {
            "direct recovery WorkManager opening lease was not active"
        }
        workManagerOpeningCount -= 1
        if (workManagerOpeningCount == 0 && phase == Phase.Opening) {
            phase = Phase.Idle
        }
    }

    private fun rearmWorkManagerSafely(
        lease: ReleaseLease<ContextT>,
        reason: String,
    ) {
        try {
            initializeWorkManager(lease.context)
        } catch (failure: Throwable) {
            reportSafely("$reason WorkManager initialization", failure)
            return
        }
        val accepted = try {
            requestWorkManagerRearm(lease.generation, lease.context, reason)
        } catch (failure: Throwable) {
            reportSafely("$reason WorkManager rearm", failure)
            false
        }
        if (!accepted) {
            reportSafely(
                "$reason WorkManager rearm",
                IllegalStateException("direct recovery WorkManager rearm was rejected"),
            )
        }
    }

    private fun reportSafely(reason: String, failure: Throwable) {
        runCatching { reportFailure(reason, failure) }
    }
}

/**
 * Coalesces generation-keyed WorkManager fallback arms off the requesting thread.
 *
 * One successful arm permanently satisfies its generation. A failed arm retries once without
 * depending on another caller, while same-generation requests in flight remain no-ops. The
 * dispatcher owns bounded admission and both start/running deadlines. Its exact accepted-failure
 * callback clears the flight and autonomously advances a queued generation, so an executor which
 * accepts but never starts cannot leave [runningGeneration] permanently occupied.
 */
internal class AndroidPlatformDirectRecoveryWorkManagerFallbackSingleFlight(
    private val dispatcher: AndroidPlatformDirectRecoveryReleaseDispatcher,
    private val arm: () -> Unit,
    private val reportFailure: (String, Throwable) -> Unit,
) {
    private data class Request(val generation: Long, val reason: String)

    private enum class RequestAdmission {
        Rejected,
        Coalesced,
        OwnsFlight,
    }

    private val lock = Any()
    private var runningGeneration: Long? = null
    private var submissionPending = false
    private var completedGeneration = 0L
    private var pending: Request? = null

    fun request(generation: Long, reason: String): Boolean {
        require(generation > 0) { "direct recovery fallback generation must be positive" }
        require(reason.isNotBlank()) { "direct recovery fallback reason must not be blank" }
        val request = Request(generation, reason)
        val admission = synchronized(lock) {
            if (generation <= completedGeneration) {
                return@synchronized RequestAdmission.Coalesced
            }
            val running = runningGeneration
            if (running != null) {
                // No request may report acceptance until the first executor submission succeeds.
                if (submissionPending) return@synchronized RequestAdmission.Rejected
                if (generation > running && (pending?.generation ?: 0L) < generation) {
                    pending = request
                }
                return@synchronized RequestAdmission.Coalesced
            }
            runningGeneration = generation
            submissionPending = true
            RequestAdmission.OwnsFlight
        }
        when (admission) {
            RequestAdmission.Rejected -> return false
            RequestAdmission.Coalesced -> return true
            RequestAdmission.OwnsFlight -> Unit
        }
        return submitOwned(request)
    }

    private fun submitOwned(request: Request): Boolean {
        var submissionFailure: Throwable? = null
        val accepted = try {
            dispatcher.dispatch(
                name = "workmanager-fallback-${request.generation}",
                onAcceptedFailure = { terminal ->
                    onAcceptedTerminal(request, terminal)
                },
            ) { runFlight(request) }
        } catch (failure: Throwable) {
            submissionFailure = failure
            reportSafely(request.reason, failure)
            false
        }
        if (accepted) {
            synchronized(lock) {
                if (runningGeneration == request.generation) submissionPending = false
            }
            return true
        }
        synchronized(lock) {
            if (runningGeneration == request.generation) {
                runningGeneration = null
                submissionPending = false
                pending = null
            }
        }
        if (submissionFailure == null) {
            reportSafely(
                request.reason,
                IllegalStateException("direct recovery WorkManager fallback dispatch was rejected"),
            )
        }
        return false
    }

    private fun runFlight(request: Request) {
        var succeeded = false
        repeat(MAX_ATTEMPTS) { attempt ->
            if (succeeded) return@repeat
            val failure = runCatching(arm).exceptionOrNull()
            if (failure == null) {
                succeeded = true
            } else {
                val suffix = if (attempt == 0) "" else " (bounded retry)"
                reportSafely("${request.reason}$suffix", failure)
            }
        }
        finishFlight(request, succeeded)
    }

    private fun onAcceptedTerminal(
        request: Request,
        terminal: AndroidPlatformDirectRecoveryReleaseTerminal,
    ) {
        reportSafely(
            request.reason,
            terminal.cause ?: IllegalStateException(
                "direct recovery WorkManager fallback reached ${terminal.kind.name}",
            ),
        )
        finishFlight(request, succeeded = false)
    }

    private fun finishFlight(request: Request, succeeded: Boolean) {
        val next = synchronized(lock) {
            if (runningGeneration != request.generation) return
            if (succeeded) {
                completedGeneration = maxOf(completedGeneration, request.generation)
            }
            val queued = pending?.takeIf { it.generation > completedGeneration }
            pending = null
            if (queued == null) {
                runningGeneration = null
                submissionPending = false
            } else {
                runningGeneration = queued.generation
                submissionPending = true
            }
            queued
        }
        next?.let(::submitOwned)
    }

    private fun reportSafely(reason: String, failure: Throwable) {
        runCatching { reportFailure(reason, failure) }
    }

    private companion object {
        const val MAX_ATTEMPTS = 2
    }
}

internal data class AndroidPlatformDirectRecoveryReleaseTicket(
    val ownerGeneration: Long,
    val taskID: Long,
) {
    init {
        require(ownerGeneration > 0 && taskID > 0) {
            "direct recovery release ticket is invalid"
        }
    }
}

internal enum class AndroidPlatformDirectRecoveryReleaseOwnerState {
    Open,
    Recovering,
    Poisoned,
    Closed,
}

internal enum class AndroidPlatformDirectRecoveryReleasePhase {
    Pending,
    Running,
}

internal enum class AndroidPlatformDirectRecoveryReleaseTerminalKind {
    Succeeded,
    ActionFailedOutcomeUnknown,
    RejectedCapacity,
    RejectedOwnerRecovering,
    RejectedOwnerPoisoned,
    RejectedOwnerClosed,
    RejectedDeadlineLane,
    RejectedExecutionLane,
    AcceptedWithoutRunningDeadline,
    StartDeadlineExceeded,
    RunningDeadlineExceededOutcomeUnknown,
    OwnerPoisonedBeforeStart,
    ExecutionLaneDroppedBeforeStart,
    ClosedBeforeStart,
    ClosedOutcomeUnknown,
}

internal data class AndroidPlatformDirectRecoveryReleaseTerminal(
    val ticket: AndroidPlatformDirectRecoveryReleaseTicket,
    val name: String,
    val kind: AndroidPlatformDirectRecoveryReleaseTerminalKind,
    val admittedElapsedMs: Long,
    val terminalElapsedMs: Long,
    val detail: String,
    val cause: Throwable? = null,
)

internal data class AndroidPlatformDirectRecoveryReleaseTaskSnapshot(
    val ticket: AndroidPlatformDirectRecoveryReleaseTicket,
    val name: String,
    val phase: AndroidPlatformDirectRecoveryReleasePhase,
    val admittedElapsedMs: Long,
    val startDeadlineElapsedMs: Long,
    val runningDeadlineElapsedMs: Long?,
)

internal data class AndroidPlatformDirectRecoveryReleaseOwnerSnapshot(
    val state: AndroidPlatformDirectRecoveryReleaseOwnerState,
    val ownerGeneration: Long,
    val capacity: Int,
    val running: AndroidPlatformDirectRecoveryReleaseTaskSnapshot?,
    val pending: List<AndroidPlatformDirectRecoveryReleaseTaskSnapshot>,
    val lastTerminal: AndroidPlatformDirectRecoveryReleaseTerminal?,
    val lastLateCompletion: AndroidPlatformDirectRecoveryReleaseTerminal?,
    val acceptedCount: Long,
    val rejectedCount: Long,
    val startTimeoutCount: Long,
    val runningTimeoutCount: Long,
    val lateCompletionCount: Long,
    val laneRotationCount: Long,
    val laneExhaustionCount: Long,
)

internal fun interface AndroidPlatformDirectRecoveryReleaseDispatcher {
    fun dispatch(
        name: String,
        onAcceptedFailure: (AndroidPlatformDirectRecoveryReleaseTerminal) -> Unit,
        action: () -> Unit,
    ): Boolean
}

internal interface AndroidPlatformDirectRecoveryReleaseExecutionPort {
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

internal class AndroidPlatformDirectRecoveryReleaseBoundedExecutionPort(
    capacity: Int,
    private val lane: AndroidBoundedReplaceableExecutionLane =
        AndroidBoundedReplaceableExecutionLane(
            threadName = "netpilot-direct-recovery-release",
            queueCapacity = capacity,
            maxLiveRetiredLanes = 1,
        ),
) : AndroidPlatformDirectRecoveryReleaseExecutionPort {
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

internal interface AndroidPlatformDirectRecoveryReleaseDeadlinePort {
    fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle?

    fun shutdownNow()

    fun awaitTermination(timeoutMs: Long): Boolean
}

internal class AndroidPlatformDirectRecoveryReleaseBoundedDeadlinePort(
    capacity: Int,
    private val lane: AndroidBoundedDeadlineLane = AndroidBoundedDeadlineLane(
        name = "netpilot-direct-recovery-release-deadline",
        capacity = capacity * DEADLINES_PER_TASK,
    ),
) : AndroidPlatformDirectRecoveryReleaseDeadlinePort {
    override fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidBoundedDeadlineHandle? = lane.schedule(delayMs, action)

    override fun shutdownNow() = lane.shutdownNow()

    override fun awaitTermination(timeoutMs: Long): Boolean = lane.awaitTermination(timeoutMs)

    private companion object {
        const val DEADLINES_PER_TASK = 2
    }
}

/**
 * Bounded process owner for release-coordinator and JobService fallback actions.
 *
 * Each accepted action owns an exact ticket, a queue-position-aware start deadline, and a fresh
 * running deadline installed before the action can execute. A task which never starts is
 * terminalized and the execution lane is rotated; only a successful rotation reopens admission
 * under a new generation. A running timeout is outcome-unknown and permanently poisons the owner,
 * because a late release-coordinator mutation cannot safely overlap a newer direct generation.
 * Late returns are retained only as diagnostics and can never reopen the owner or settle another
 * ticket.
 */
internal class AndroidPlatformDirectRecoveryReleaseAsyncOwner(
    private val capacity: Int = DEFAULT_CAPACITY,
    private val startGraceMs: Long = DEFAULT_START_GRACE_MS,
    private val runningTimeoutMs: Long = DEFAULT_RUNNING_TIMEOUT_MS,
    private val elapsedMs: () -> Long = {
        TimeUnit.NANOSECONDS.toMillis(System.nanoTime())
    },
    private val execution: AndroidPlatformDirectRecoveryReleaseExecutionPort =
        AndroidPlatformDirectRecoveryReleaseBoundedExecutionPort(capacity),
    private val deadlines: AndroidPlatformDirectRecoveryReleaseDeadlinePort =
        AndroidPlatformDirectRecoveryReleaseBoundedDeadlinePort(capacity),
    private val reportFailure: (AndroidPlatformDirectRecoveryReleaseTerminal) -> Unit = {},
) : AndroidPlatformDirectRecoveryReleaseDispatcher {
    private val admissionLock = Any()
    private val lock = Any()
    private var state = AndroidPlatformDirectRecoveryReleaseOwnerState.Open
    private var ownerGeneration = 1L
    private var nextTaskID = 0L
    private val tasks = linkedMapOf<AndroidPlatformDirectRecoveryReleaseTicket, Task>()
    private var running: Task? = null
    private var lastTerminal: AndroidPlatformDirectRecoveryReleaseTerminal? = null
    private var lastLateCompletion: AndroidPlatformDirectRecoveryReleaseTerminal? = null
    private var acceptedCount = 0L
    private var rejectedCount = 0L
    private var startTimeoutCount = 0L
    private var runningTimeoutCount = 0L
    private var lateCompletionCount = 0L
    private var laneRotationCount = 0L
    private var laneExhaustionCount = 0L

    init {
        require(capacity in 1..HARD_CAPACITY) {
            "direct recovery release capacity is outside the bounded range"
        }
        require(startGraceMs > 0) {
            "direct recovery release start grace must be positive"
        }
        require(runningTimeoutMs > 0) {
            "direct recovery release running timeout must be positive"
        }
    }

    override fun dispatch(
        name: String,
        onAcceptedFailure: (AndroidPlatformDirectRecoveryReleaseTerminal) -> Unit,
        action: () -> Unit,
    ): Boolean = synchronized(admissionLock) {
        require(name.isNotBlank()) { "direct recovery release action name is required" }
        val admission = synchronized(lock) {
            val rejectionKind = when {
                state == AndroidPlatformDirectRecoveryReleaseOwnerState.Recovering ->
                    AndroidPlatformDirectRecoveryReleaseTerminalKind.RejectedOwnerRecovering
                state == AndroidPlatformDirectRecoveryReleaseOwnerState.Poisoned ->
                    AndroidPlatformDirectRecoveryReleaseTerminalKind.RejectedOwnerPoisoned
                state == AndroidPlatformDirectRecoveryReleaseOwnerState.Closed ->
                    AndroidPlatformDirectRecoveryReleaseTerminalKind.RejectedOwnerClosed
                tasks.size >= capacity ->
                    AndroidPlatformDirectRecoveryReleaseTerminalKind.RejectedCapacity
                else -> null
            }
            if (rejectionKind != null) {
                rejectedCount += 1
                null to rejectedTerminalLocked(name, rejectionKind)
            } else {
                createTaskLocked(name, tasks.size, onAcceptedFailure, action).also { accepted ->
                    tasks[accepted.ticket] = accepted
                } to null
            }
        }
        val task = admission.first
        if (task == null) {
            reportSafely(checkNotNull(admission.second))
            return@synchronized false
        }

        val startDeadline = scheduleDeadline(remainingUntil(task.startDeadlineElapsedMs)) {
            expireBeforeStart(task)
        }
        if (startDeadline == null) {
            rejectDuringBootstrap(
                task,
                AndroidPlatformDirectRecoveryReleaseTerminalKind.RejectedDeadlineLane,
                "direct recovery release start deadline was rejected",
            )
            return@synchronized false
        }
        installStartDeadline(task, startDeadline)

        val submitted = try {
            execution.execute(task)
            true
        } catch (_: RejectedExecutionException) {
            false
        } catch (_: Throwable) {
            false
        }
        if (!submitted) {
            rejectDuringBootstrap(
                task,
                AndroidPlatformDirectRecoveryReleaseTerminalKind.RejectedExecutionLane,
                "direct recovery release execution lane rejected the action",
            )
            return@synchronized false
        }

        val failure = synchronized(lock) {
            task.admissionPublished = true
            acceptedCount += 1
            task.bootstrap.countDown()
            task.terminal?.let { terminal -> acceptedFailureLocked(task, terminal) }
        }
        failure?.let(::deliverAcceptedFailure)
        true
    }

    fun canActivateDirectGeneration(): Boolean = synchronized(lock) {
        state == AndroidPlatformDirectRecoveryReleaseOwnerState.Open
    }

    fun snapshot(): AndroidPlatformDirectRecoveryReleaseOwnerSnapshot = synchronized(lock) {
        AndroidPlatformDirectRecoveryReleaseOwnerSnapshot(
            state = state,
            ownerGeneration = ownerGeneration,
            capacity = capacity,
            running = running?.snapshot(),
            pending = tasks.values
                .filter { it.phase == AndroidPlatformDirectRecoveryReleasePhase.Pending }
                .map(Task::snapshot),
            lastTerminal = lastTerminal,
            lastLateCompletion = lastLateCompletion,
            acceptedCount = acceptedCount,
            rejectedCount = rejectedCount,
            startTimeoutCount = startTimeoutCount,
            runningTimeoutCount = runningTimeoutCount,
            lateCompletionCount = lateCompletionCount,
            laneRotationCount = laneRotationCount,
            laneExhaustionCount = laneExhaustionCount,
        )
    }

    /** Test-only teardown; production owns the singleton until process death. */
    fun closeForTests(timeoutMs: Long = DEFAULT_CLOSE_TIMEOUT_MS): Boolean {
        require(timeoutMs >= 0) { "direct recovery release close timeout must not be negative" }
        val effects = synchronized(lock) {
            if (state == AndroidPlatformDirectRecoveryReleaseOwnerState.Closed) {
                emptyList()
            } else {
                state = AndroidPlatformDirectRecoveryReleaseOwnerState.Closed
                advanceGenerationLocked()
                tasks.values.toList().mapNotNull { task ->
                    terminalizeLocked(
                        task,
                        if (task.phase == AndroidPlatformDirectRecoveryReleasePhase.Running) {
                            AndroidPlatformDirectRecoveryReleaseTerminalKind.ClosedOutcomeUnknown
                        } else {
                            AndroidPlatformDirectRecoveryReleaseTerminalKind.ClosedBeforeStart
                        },
                        "direct recovery release owner closed",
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
        val executionDone = runCatching {
            execution.awaitTermination(timeoutMs)
        }.getOrDefault(false)
        val elapsed = TimeUnit.NANOSECONDS.toMillis(
            (System.nanoTime() - started).coerceAtLeast(0),
        )
        val remaining = (timeoutMs - elapsed).coerceAtLeast(0)
        val deadlineDone = runCatching {
            deadlines.awaitTermination(remaining)
        }.getOrDefault(false)
        return executionDone && deadlineDone
    }

    private fun createTaskLocked(
        name: String,
        predecessorCount: Int,
        onAcceptedFailure: (AndroidPlatformDirectRecoveryReleaseTerminal) -> Unit,
        action: () -> Unit,
    ): Task {
        check(nextTaskID < Long.MAX_VALUE) { "direct recovery release task ID exhausted" }
        val admitted = elapsedMs()
        require(admitted >= 0) { "direct recovery release monotonic clock is invalid" }
        val predecessorBudget = saturatedMultiply(
            predecessorCount.toLong(),
            saturatedAdd(runningTimeoutMs, SERIAL_HANDOFF_GRACE_MS),
        )
        nextTaskID += 1
        return Task(
            owner = this,
            ticket = AndroidPlatformDirectRecoveryReleaseTicket(ownerGeneration, nextTaskID),
            name = name,
            admittedElapsedMs = admitted,
            startDeadlineElapsedMs = saturatedAdd(
                admitted,
                saturatedAdd(startGraceMs, predecessorBudget),
            ),
            onAcceptedFailure = onAcceptedFailure,
            action = action,
        )
    }

    private fun rejectedTerminalLocked(
        name: String,
        kind: AndroidPlatformDirectRecoveryReleaseTerminalKind,
    ): AndroidPlatformDirectRecoveryReleaseTerminal {
        check(nextTaskID < Long.MAX_VALUE) { "direct recovery release task ID exhausted" }
        nextTaskID += 1
        val now = elapsedMs().coerceAtLeast(0)
        return AndroidPlatformDirectRecoveryReleaseTerminal(
            ticket = AndroidPlatformDirectRecoveryReleaseTicket(ownerGeneration, nextTaskID),
            name = name,
            kind = kind,
            admittedElapsedMs = now,
            terminalElapsedMs = now,
            detail = "direct recovery release action was rejected before admission",
        ).also { lastTerminal = it }
    }

    private fun rejectDuringBootstrap(
        task: Task,
        kind: AndroidPlatformDirectRecoveryReleaseTerminalKind,
        detail: String,
    ) {
        val effect = synchronized(lock) {
            rejectedCount += 1
            terminalizeLocked(task, kind, detail)
        }
        task.bootstrap.countDown()
        effect?.let(::applyFailureEffect)
    }

    private fun installStartDeadline(
        task: Task,
        handle: AndroidBoundedDeadlineHandle,
    ) {
        val cancel = synchronized(lock) {
            if (task.terminal != null || tasks[task.ticket] !== task) {
                true
            } else {
                check(task.startDeadline == null) {
                    "direct recovery release start deadline was installed twice"
                }
                task.startDeadline = handle
                false
            }
        }
        if (cancel) cancelDeadline(handle)
    }

    private fun installRunningDeadline(
        task: Task,
        handle: AndroidBoundedDeadlineHandle,
    ) {
        val cancel = synchronized(lock) {
            if (task.terminal != null || tasks[task.ticket] !== task) {
                true
            } else {
                check(task.runningDeadline == null) {
                    "direct recovery release running deadline was installed twice"
                }
                task.runningDeadline = handle
                false
            }
        }
        if (cancel) cancelDeadline(handle)
    }

    private fun start(task: Task): AndroidBoundedDeadlineHandle? = synchronized(lock) {
        if (
            state != AndroidPlatformDirectRecoveryReleaseOwnerState.Open ||
            tasks[task.ticket] !== task ||
            task.terminal != null ||
            task.phase != AndroidPlatformDirectRecoveryReleasePhase.Pending ||
            running != null
        ) {
            null
        } else {
            task.phase = AndroidPlatformDirectRecoveryReleasePhase.Running
            task.runActive = true
            task.runThread = Thread.currentThread()
            task.runningDeadlineElapsedMs = saturatedAdd(
                elapsedMs().coerceAtLeast(0),
                runningTimeoutMs,
            )
            running = task
            task.startDeadline.also { task.startDeadline = null }
        }
    }

    private fun expireBeforeStart(task: Task) {
        val result = synchronized(lock) {
            if (
                task.phase != AndroidPlatformDirectRecoveryReleasePhase.Pending ||
                task.terminal != null ||
                tasks[task.ticket] !== task ||
                state != AndroidPlatformDirectRecoveryReleaseOwnerState.Open
            ) {
                return
            }
            running?.let { predecessor ->
                return@synchronized poisonRunningLocked(
                    predecessor,
                    "direct recovery release predecessor exceeded the bounded handoff",
                )
            }
            startTimeoutCount += 1
            state = AndroidPlatformDirectRecoveryReleaseOwnerState.Recovering
            advanceGenerationLocked()
            val primary = terminalizeLocked(
                task,
                AndroidPlatformDirectRecoveryReleaseTerminalKind.StartDeadlineExceeded,
                "accepted direct recovery release action did not start before its deadline",
            )
            val pending = tasks.values.toList().mapNotNull { queued ->
                terminalizeLocked(
                    queued,
                    AndroidPlatformDirectRecoveryReleaseTerminalKind.OwnerPoisonedBeforeStart,
                    "direct recovery release action was fenced during execution-lane recovery",
                )
            }
            RecoveryEffects(listOfNotNull(primary) + pending, task, runningTask = null)
        }
        recover(result)
    }

    private fun expireRunning(task: Task) {
        val result = synchronized(lock) {
            if (
                task.phase != AndroidPlatformDirectRecoveryReleasePhase.Running ||
                task.terminal != null ||
                tasks[task.ticket] !== task ||
                running !== task
            ) {
                return
            }
            poisonRunningLocked(task, "direct recovery release action exceeded its running deadline")
        }
        recover(result)
    }

    private fun poisonRunningLocked(
        task: Task,
        detail: String,
    ): RecoveryEffects {
        runningTimeoutCount += 1
        state = AndroidPlatformDirectRecoveryReleaseOwnerState.Poisoned
        advanceGenerationLocked()
        val primary = terminalizeLocked(
            task,
            AndroidPlatformDirectRecoveryReleaseTerminalKind
                .RunningDeadlineExceededOutcomeUnknown,
            "$detail; process restart is required",
        )
        val pending = tasks.values.toList().mapNotNull { queued ->
            terminalizeLocked(
                queued,
                AndroidPlatformDirectRecoveryReleaseTerminalKind.OwnerPoisonedBeforeStart,
                "direct recovery release action was fenced by an outcome-unknown predecessor",
            )
        }
        return RecoveryEffects(listOfNotNull(primary) + pending, task, runningTask = task)
    }

    private fun recover(result: RecoveryEffects) {
        result.effects
            .filter { it.phase == AndroidPlatformDirectRecoveryReleasePhase.Pending }
            .forEach { effect -> runCatching { execution.remove(effect.task) } }

        val recovery = if (result.runningTask == null) {
            runCatching {
                execution.recoverAfterNeverStartedTask(result.recoveryTask)
            }.getOrNull()
        } else {
            result.runningTask.interruptIfRunning()
            runCatching {
                execution.recoverAfterUnresponsiveTask(result.runningTask)
            }.getOrNull()
        }
        synchronized(lock) {
            when (recovery) {
                AndroidBoundedAsyncRecoveryResult.Rotated -> laneRotationCount += 1
                AndroidBoundedAsyncRecoveryResult.Exhausted,
                AndroidBoundedAsyncRecoveryResult.NotRunning,
                null,
                -> laneExhaustionCount += 1
            }
            if (state == AndroidPlatformDirectRecoveryReleaseOwnerState.Recovering) {
                state = if (recovery == AndroidBoundedAsyncRecoveryResult.Rotated) {
                    AndroidPlatformDirectRecoveryReleaseOwnerState.Open
                } else {
                    AndroidPlatformDirectRecoveryReleaseOwnerState.Poisoned
                }
            }
        }
        result.effects.forEach(::applyFailureEffect)
    }

    private fun failWithoutRunningDeadline(task: Task) {
        val effects = synchronized(lock) {
            val primary = terminalizeLocked(
                task,
                AndroidPlatformDirectRecoveryReleaseTerminalKind.AcceptedWithoutRunningDeadline,
                "accepted direct recovery release action could not install its running deadline",
            )
            listOfNotNull(primary)
        }
        effects.forEach(::applyFailureEffect)
    }

    private fun completeSuccess(task: Task) {
        val effect = synchronized(lock) {
            if (task.terminal != null || tasks[task.ticket] !== task) {
                recordLateCompletionLocked(task, null)
                null
            } else {
                terminalizeLocked(
                    task,
                    AndroidPlatformDirectRecoveryReleaseTerminalKind.Succeeded,
                    "direct recovery release action completed",
                )
            }
        }
        effect?.let(::applyTerminalEffect)
    }

    private fun completeFailure(task: Task, failure: Throwable) {
        val effects = synchronized(lock) {
            if (task.terminal != null || tasks[task.ticket] !== task) {
                recordLateCompletionLocked(task, failure)
                emptyList()
            } else {
                state = AndroidPlatformDirectRecoveryReleaseOwnerState.Poisoned
                advanceGenerationLocked()
                val primary = terminalizeLocked(
                    task,
                    AndroidPlatformDirectRecoveryReleaseTerminalKind.ActionFailedOutcomeUnknown,
                    "direct recovery release action failed after starting; process restart is required",
                    failure,
                )
                val pending = tasks.values.toList().mapNotNull { queued ->
                    terminalizeLocked(
                        queued,
                        AndroidPlatformDirectRecoveryReleaseTerminalKind.OwnerPoisonedBeforeStart,
                        "direct recovery release action was fenced by an outcome-unknown failure",
                    )
                }
                listOfNotNull(primary) + pending
            }
        }
        effects
            .filter { it.phase == AndroidPlatformDirectRecoveryReleasePhase.Pending }
            .forEach { effect -> runCatching { execution.remove(effect.task) } }
        effects.forEach(::applyFailureEffect)
    }

    private fun terminalizeLocked(
        task: Task,
        kind: AndroidPlatformDirectRecoveryReleaseTerminalKind,
        detail: String,
        cause: Throwable? = null,
    ): TerminalEffect? {
        if (task.terminal != null || tasks.remove(task.ticket) !== task) return null
        if (running === task) running = null
        val terminal = AndroidPlatformDirectRecoveryReleaseTerminal(
            ticket = task.ticket,
            name = task.name,
            kind = kind,
            admittedElapsedMs = task.admittedElapsedMs,
            terminalElapsedMs = elapsedMs().coerceAtLeast(task.admittedElapsedMs),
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
        cancelDeadlines(effect.deadlines)
    }

    private fun applyFailureEffect(effect: TerminalEffect) {
        cancelDeadlines(effect.deadlines)
        reportSafely(effect.terminal)
        val failure = synchronized(lock) {
            acceptedFailureLocked(effect.task, effect.terminal)
        }
        failure?.let(::deliverAcceptedFailure)
    }

    private fun acceptedFailureLocked(
        task: Task,
        terminal: AndroidPlatformDirectRecoveryReleaseTerminal,
    ): AcceptedFailure? {
        if (
            !task.admissionPublished ||
            task.failureDelivered ||
            terminal.kind == AndroidPlatformDirectRecoveryReleaseTerminalKind.Succeeded
        ) {
            return null
        }
        task.failureDelivered = true
        return AcceptedFailure(task, terminal)
    }

    private fun deliverAcceptedFailure(failure: AcceptedFailure) {
        try {
            failure.task.onAcceptedFailure(failure.terminal)
        } catch (callbackFailure: Throwable) {
            reportSafely(
                failure.terminal.copy(
                    detail = failure.terminal.detail + "; accepted-failure callback failed",
                    cause = callbackFailure,
                ),
            )
        }
    }

    private fun recordLateCompletionLocked(task: Task, cause: Throwable?) {
        lateCompletionCount += 1
        lastLateCompletion = AndroidPlatformDirectRecoveryReleaseTerminal(
            ticket = task.ticket,
            name = task.name,
            kind = if (cause == null) {
                AndroidPlatformDirectRecoveryReleaseTerminalKind.Succeeded
            } else {
                AndroidPlatformDirectRecoveryReleaseTerminalKind.ActionFailedOutcomeUnknown
            },
            admittedElapsedMs = task.admittedElapsedMs,
            terminalElapsedMs = elapsedMs().coerceAtLeast(task.admittedElapsedMs),
            detail = "late direct recovery release completion was fenced",
            cause = cause,
        )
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
                    Thread.currentThread().interrupt()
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
        cancelDeadline(startDeadline)
        val runningDeadline = scheduleDeadline(runningTimeoutMs) { expireRunning(task) }
        if (runningDeadline == null) {
            failWithoutRunningDeadline(task)
            synchronized(lock) {
                task.runActive = false
                task.runThread = null
            }
            execution.taskFinished(task)
            return
        }
        installRunningDeadline(task, runningDeadline)
        val mayExecute = synchronized(lock) {
            task.terminal == null &&
                tasks[task.ticket] === task &&
                state == AndroidPlatformDirectRecoveryReleaseOwnerState.Open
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

    private fun taskDroppedBeforeRun(task: Task) {
        val result = synchronized(lock) {
            if (
                task.terminal != null ||
                tasks[task.ticket] !== task ||
                task.phase != AndroidPlatformDirectRecoveryReleasePhase.Pending ||
                state != AndroidPlatformDirectRecoveryReleaseOwnerState.Open
            ) {
                return
            }
            startTimeoutCount += 1
            state = AndroidPlatformDirectRecoveryReleaseOwnerState.Recovering
            advanceGenerationLocked()
            val primary = terminalizeLocked(
                task,
                AndroidPlatformDirectRecoveryReleaseTerminalKind.ExecutionLaneDroppedBeforeStart,
                "execution lane dropped an accepted direct recovery release action",
            )
            val pending = tasks.values.toList().mapNotNull { queued ->
                terminalizeLocked(
                    queued,
                    AndroidPlatformDirectRecoveryReleaseTerminalKind.OwnerPoisonedBeforeStart,
                    "direct recovery release action was fenced during execution-lane recovery",
                )
            }
            RecoveryEffects(listOfNotNull(primary) + pending, task, runningTask = null)
        }
        recover(result)
        task.bootstrap.countDown()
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
        handles.forEach(::cancelDeadline)
    }

    private fun cancelDeadline(handle: AndroidBoundedDeadlineHandle) {
        runCatching { handle.cancelAndAwait(DEADLINE_CANCELLATION_TIMEOUT_MS) }
    }

    private fun reportSafely(terminal: AndroidPlatformDirectRecoveryReleaseTerminal) {
        runCatching { reportFailure(terminal) }
    }

    private fun advanceGenerationLocked() {
        check(ownerGeneration < Long.MAX_VALUE) {
            "direct recovery release owner generation exhausted"
        }
        ownerGeneration += 1
    }

    private fun remainingUntil(deadlineElapsedMs: Long): Long =
        (deadlineElapsedMs - elapsedMs().coerceAtLeast(0)).coerceAtLeast(0)

    private fun saturatedAdd(left: Long, right: Long): Long =
        if (left > Long.MAX_VALUE - right) Long.MAX_VALUE else left + right

    private fun saturatedMultiply(left: Long, right: Long): Long = when {
        left == 0L || right == 0L -> 0L
        left > Long.MAX_VALUE / right -> Long.MAX_VALUE
        else -> left * right
    }

    private class Task(
        private val owner: AndroidPlatformDirectRecoveryReleaseAsyncOwner,
        val ticket: AndroidPlatformDirectRecoveryReleaseTicket,
        val name: String,
        val admittedElapsedMs: Long,
        val startDeadlineElapsedMs: Long,
        val onAcceptedFailure: (AndroidPlatformDirectRecoveryReleaseTerminal) -> Unit,
        val action: () -> Unit,
    ) : AndroidBoundedAsyncTask {
        val bootstrap = CountDownLatch(1)
        var phase = AndroidPlatformDirectRecoveryReleasePhase.Pending
        var runningDeadlineElapsedMs: Long? = null
        var terminal: AndroidPlatformDirectRecoveryReleaseTerminal? = null
        var admissionPublished = false
        var failureDelivered = false
        var startDeadline: AndroidBoundedDeadlineHandle? = null
        var runningDeadline: AndroidBoundedDeadlineHandle? = null
        var executionLane: ThreadPoolExecutor? = null
        var runActive = false
        var runThread: Thread? = null

        override fun bindExecutionLane(lane: ThreadPoolExecutor) {
            executionLane = lane
        }

        override fun executionLane(): ThreadPoolExecutor? = executionLane

        override fun isPendingBeforeRun(): Boolean = synchronized(owner.lock) {
            phase == AndroidPlatformDirectRecoveryReleasePhase.Pending && terminal == null
        }

        override fun isRunning(): Boolean = synchronized(owner.lock) { runActive }

        override fun cancelBeforeRun() = owner.taskDroppedBeforeRun(this)

        override fun interruptIfRunning() {
            synchronized(owner.lock) { runThread }?.interrupt()
        }

        override fun run() = owner.taskRun(this)

        fun snapshot() = AndroidPlatformDirectRecoveryReleaseTaskSnapshot(
            ticket = ticket,
            name = name,
            phase = phase,
            admittedElapsedMs = admittedElapsedMs,
            startDeadlineElapsedMs = startDeadlineElapsedMs,
            runningDeadlineElapsedMs = runningDeadlineElapsedMs,
        )
    }

    private data class TerminalEffect(
        val task: Task,
        val terminal: AndroidPlatformDirectRecoveryReleaseTerminal,
        val phase: AndroidPlatformDirectRecoveryReleasePhase,
        val deadlines: List<AndroidBoundedDeadlineHandle>,
    )

    private data class AcceptedFailure(
        val task: Task,
        val terminal: AndroidPlatformDirectRecoveryReleaseTerminal,
    )

    private data class RecoveryEffects(
        val effects: List<TerminalEffect>,
        val recoveryTask: Task,
        val runningTask: Task?,
    )

    companion object {
        const val DEFAULT_CAPACITY = 4
        const val HARD_CAPACITY = 16
        const val DEFAULT_START_GRACE_MS = 2_000L
        const val DEFAULT_RUNNING_TIMEOUT_MS = 30_000L
        const val DEFAULT_CLOSE_TIMEOUT_MS = 2_000L
        private const val SERIAL_HANDOFF_GRACE_MS = 250L
        private const val DEADLINE_CANCELLATION_TIMEOUT_MS = 100L
    }
}

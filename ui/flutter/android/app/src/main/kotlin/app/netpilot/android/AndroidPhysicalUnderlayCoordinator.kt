package app.netpilot.android

import android.net.ConnectivityManager
import android.net.Network
import android.os.Build
import java.util.concurrent.TimeUnit
import java.util.concurrent.TimeoutException
import java.util.concurrent.locks.ReentrantLock
import kotlin.concurrent.withLock

// The durable apply receipt stores a sanitized string. Keep its existing
// format across upgrades, and recover a reason only from this complete,
// host-owned timeout. Never infer connectivity from arbitrary error text.
internal class AndroidBootstrapNetworkTimeout(
    timeoutMs: Long,
    reason: AndroidPhysicalNetworkInvalidationReason,
) : TimeoutException("$PREFIX$timeoutMs ms (${reason.name})") {
    companion object {
        private const val PREFIX = "no complete physical underlay became ready within "
        private val stored = Regex(
            "native operation failed after dispatch: $PREFIX" + """[0-9]{1,12} ms \(([A-Z_]+)\)""",
        )

        fun storedReason(detail: String): AndroidPhysicalNetworkInvalidationReason? {
            val name = stored.matchEntire(detail)?.groupValues?.get(1) ?: return null
            return AndroidPhysicalNetworkInvalidationReason.entries.firstOrNull { it.name == name }
        }
    }
}

/**
 * Carries the physical VpnService/TUN epoch beside a callback-source update.
 *
 * [AndroidPhysicalNetworkUpdate] intentionally describes one callback registration only. The
 * additional epoch fence prevents a late callback from an older service/TUN owner from entering a
 * replacement coordinator that happens to reuse the same monitor generation or revision.
 */
internal data class AndroidPhysicalUnderlaySourceUpdate<NetworkValue : Any>(
    val physicalEpoch: AndroidVpnPhysicalEpoch,
    val update: AndroidPhysicalNetworkUpdate<NetworkValue>,
)

/**
 * Narrow lifecycle owned by one physical-network registration.
 *
 * Implementations own a fixed, documented number of workers. They must not create a thread per
 * callback or per lifecycle operation.
 */
internal interface AndroidPhysicalNetworkRegistrationPort {
    fun register()

    fun unregister()

    fun reobserveOnWake(admit: () -> Boolean, complete: (Boolean) -> Unit): Boolean = false
}

internal fun interface AndroidPhysicalNetworkRegistrationFactory<NetworkValue : Any> {
    fun create(
        physicalEpoch: AndroidVpnPhysicalEpoch,
        ownerGeneration: Long,
        publish: (AndroidPhysicalUnderlaySourceUpdate<NetworkValue>) -> Unit,
    ): AndroidPhysicalNetworkRegistrationPort
}

/**
 * Production adapter for [AndroidPhysicalNetworkRegistration].
 *
 * The wrapped registration owns exactly one reducer HandlerThread for its lifetime. This adapter
 * creates no additional worker and preserves the coordinator's exact epoch in every publication.
 */
internal class AndroidFrameworkPhysicalNetworkRegistrationFactory(
    private val manager: ConnectivityManager,
    private val sdkInt: Int = Build.VERSION.SDK_INT,
    private val logFailure: (String, Throwable) -> Unit = { _, _ -> },
    private val readBootIdentity: () -> String? = { null },
) : AndroidPhysicalNetworkRegistrationFactory<Network> {
    override fun create(
        physicalEpoch: AndroidVpnPhysicalEpoch,
        ownerGeneration: Long,
        publish: (AndroidPhysicalUnderlaySourceUpdate<Network>) -> Unit,
    ): AndroidPhysicalNetworkRegistrationPort {
        val registration = AndroidPhysicalNetworkRegistration(
            manager = manager,
            ownerGeneration = ownerGeneration,
            listener = AndroidPhysicalNetworkListener { update ->
                publish(
                    AndroidPhysicalUnderlaySourceUpdate(
                        physicalEpoch = physicalEpoch,
                        update = update,
                    ),
                )
            },
            sdkInt = sdkInt,
            logFailure = logFailure,
            readBootIdentity = readBootIdentity,
        )
        return object : AndroidPhysicalNetworkRegistrationPort {
            override fun register() {
                registration.register()
            }

            override fun unregister() {
                registration.unregister()
            }

            override fun reobserveOnWake(admit: () -> Boolean, complete: (Boolean) -> Unit) =
                registration.reobserveOnWake(admit, complete)
        }
    }
}

/**
 * Synchronous, reentrant serialization barrier for coordinator and transaction mutations.
 *
 * `executeAndWait` must return only after [action] finishes. Reentrancy is required because a
 * coordinator callback calls the transaction, whose executor is intentionally mapped back to this
 * same lane. Implementations must use a bounded worker/queue or no worker at all.
 */
internal fun interface AndroidPhysicalUnderlaySerialLane {
    fun executeAndWait(action: () -> Unit)
}

/**
 * Zero-worker production lane.
 *
 * Competing callers wait on one fair, reentrant lock; there is no task queue and no per-event
 * thread. The Android registration remains the only callback worker owned by this slice.
 */
internal class AndroidLockingPhysicalUnderlaySerialLane : AndroidPhysicalUnderlaySerialLane {
    private val lock = ReentrantLock(true)

    override fun executeAndWait(action: () -> Unit) {
        lock.withLock(action)
    }
}

internal enum class AndroidPhysicalUnderlayCoordinatorPhase {
    CREATED,
    BOOTSTRAP,
    ATTACHED,
    CLEANUP_PENDING,
    FAILED,
    STOPPED,
}

internal data class AndroidPhysicalUnderlayCoordinatorFailure(
    val stage: String,
    val type: String,
    val detail: String,
)

internal data class AndroidPhysicalUnderlayCoordinatorEvidence<NetworkValue : Any>(
    val physicalEpoch: AndroidVpnPhysicalEpoch,
    val monitorGeneration: Long,
    val phase: AndroidPhysicalUnderlayCoordinatorPhase,
    val lastSourceRevision: Long,
    val latestCandidateKey: AndroidUnderlayKey?,
    val bootstrapAvailable: Boolean,
    val bootstrapPermanentlyClosed: Boolean,
    val ownerAttached: Boolean,
    val registrationAttempted: Boolean,
    val registrationStartCompleted: Boolean,
    val registrationActive: Boolean,
    /** A one-shot registration teardown was issued; CLEANUP_PENDING records uncertain failure. */
    val registrationClosed: Boolean,
    val acceptedSourceUpdateCount: Long,
    val rejectedSourceUpdateCount: Long,
    val failure: AndroidPhysicalUnderlayCoordinatorFailure?,
    val registrationCleanupFailure: AndroidPhysicalUnderlayCoordinatorFailure?,
    val transaction: AndroidUnderlayEvidence<NetworkValue>?,
)

internal data class AndroidPhysicalUnderlayBootstrapLease<NetworkValue : Any>(
    val candidate: AndroidUnderlayCandidate<NetworkValue>,
    val gateGeneration: Long,
) {
    val key: AndroidUnderlayKey
        get() = candidate.key
}

internal sealed interface AndroidPhysicalUnderlayBootstrapUse<out Value> {
    data object Rejected : AndroidPhysicalUnderlayBootstrapUse<Nothing>

    data class Accepted<Value>(val value: Value) :
        AndroidPhysicalUnderlayBootstrapUse<Value>
}

/**
 * Exact, one-way bootstrap gate.
 *
 * A lease is candidate evidence for pre-TUN setup only; it is never published to the applied-route
 * gate. [use] serializes admitted work with invalidation. [closePermanently] waits for an admitted
 * use to finish and then makes every historical and future bootstrap lease unusable.
 */
private class AndroidPhysicalUnderlayBootstrapGate<NetworkValue : Any> {
    private val lock = Any()
    private var generation = 0L
    private var current: AndroidPhysicalUnderlayBootstrapLease<NetworkValue>? = null
    private var permanentlyClosed = false

    fun publish(
        candidate: AndroidUnderlayCandidate<NetworkValue>,
    ): AndroidPhysicalUnderlayBootstrapLease<NetworkValue>? = synchronized(lock) {
        if (permanentlyClosed) return@synchronized null
        generation = nextGeneration(generation)
        AndroidPhysicalUnderlayBootstrapLease(candidate, generation).also { current = it }
    }

    fun invalidate(
        lease: AndroidPhysicalUnderlayBootstrapLease<NetworkValue>?,
    ): Boolean = synchronized(lock) {
        if (lease == null || !matches(lease)) {
            false
        } else {
            generation = nextGeneration(generation)
            current = null
            true
        }
    }

    fun closePermanently(): Boolean = synchronized(lock) {
        if (permanentlyClosed) {
            false
        } else {
            generation = nextGeneration(generation)
            current = null
            permanentlyClosed = true
            true
        }
    }

    fun candidateIfCurrent(
        lease: AndroidPhysicalUnderlayBootstrapLease<NetworkValue>,
    ): AndroidUnderlayCandidate<NetworkValue>? = synchronized(lock) {
        if (matches(lease)) lease.candidate else null
    }

    fun <Value> use(
        lease: AndroidPhysicalUnderlayBootstrapLease<NetworkValue>,
        action: (AndroidUnderlayCandidate<NetworkValue>) -> Value,
    ): AndroidPhysicalUnderlayBootstrapUse<Value> = synchronized(lock) {
        if (!matches(lease)) {
            AndroidPhysicalUnderlayBootstrapUse.Rejected
        } else {
            AndroidPhysicalUnderlayBootstrapUse.Accepted(action(lease.candidate))
        }
    }

    private fun matches(
        lease: AndroidPhysicalUnderlayBootstrapLease<NetworkValue>,
    ): Boolean {
        val active = current ?: return false
        return !permanentlyClosed &&
            active == lease
    }

    private fun nextGeneration(value: Long): Long {
        check(value != Long.MAX_VALUE) { "physical underlay bootstrap generation exhausted" }
        return value + 1L
    }
}

internal class AndroidPhysicalUnderlayCoordinatorException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

/**
 * Owns one Android physical-network source and its bootstrap-to-established-VPN handoff.
 *
 * Before attach, a complete source update can be consumed only through an exact bootstrap lease.
 * Attaching an established VpnService owner permanently closes that gate, creates one
 * [AndroidUnderlayTransaction], and synchronously commits the latest still-valid candidate.
 * Afterwards sockets may use only exact leases from [currentRouteLease].
 */
internal class AndroidPhysicalUnderlayCoordinator<Owner : Any, NetworkValue : Any>(
    private val physicalEpoch: AndroidVpnPhysicalEpoch,
    private val monitorGeneration: Long,
    private val registrationFactory: AndroidPhysicalNetworkRegistrationFactory<NetworkValue>,
    private val effects: AndroidUnderlayEffects<NetworkValue>,
    private val routeLeaseGate: AndroidAppliedRouteLeaseGate<Owner, NetworkValue>,
    private val retryScheduler: AndroidUnderlayRetryScheduler,
    private val routingContextSink: AndroidRoutingNetworkContextPublisher? = null,
    private val serialLane: AndroidPhysicalUnderlaySerialLane =
        AndroidLockingPhysicalUnderlaySerialLane(),
    private val retryPolicy: AndroidUnderlayRetryPolicy = AndroidUnderlayRetryPolicy(),
    private val nowMs: () -> Long = System::currentTimeMillis,
    private val monotonicNanos: () -> Long = System::nanoTime,
    private val maxBootstrapWaitMs: Long = DEFAULT_MAX_BOOTSTRAP_WAIT_MS,
    private val selfHeal: AndroidUnderlaySelfHealCoordinator? = null,
) {
    init {
        require(monitorGeneration > 0L) { "physical underlay monitor generation must be positive" }
        require(maxBootstrapWaitMs in 1L..MAX_BOOTSTRAP_WAIT_MS) {
            "physical underlay bootstrap wait bound is invalid"
        }
    }

    private val stateLock = ReentrantLock()
    private val stateChanged = stateLock.newCondition()
    private val registrationLifecycleLock = Any()
    private val stopLifecycleLock = Any()
    private val bootstrapGate = AndroidPhysicalUnderlayBootstrapGate<NetworkValue>()

    private var phase = AndroidPhysicalUnderlayCoordinatorPhase.CREATED
    private var lastSourceRevision = -1L
    // Used on the serial lane only. Retries retain the full observed network metadata
    // but publish it to routing only when the matching socket route has committed.
    private var latestRoutingSource: AndroidPhysicalUnderlaySourceUpdate<NetworkValue>? = null
    private var latestCandidate: AndroidUnderlayCandidate<NetworkValue>? = null
    private var bootstrapLease: AndroidPhysicalUnderlayBootstrapLease<NetworkValue>? = null
    private var missingBootstrapReason = AndroidPhysicalNetworkInvalidationReason.AWAITING_NETWORK
    private var bootstrapPermanentlyClosed = false
    private var attachedOwner: Owner? = null
    private var transaction: AndroidUnderlayTransaction<Owner, NetworkValue>? = null
    private var registrationAttempted = false
    private var registrationStartCompleted = false
    private var registrationActive = false
    private var registrationClosed = false
    private var acceptedSourceUpdateCount = 0L
    private var rejectedSourceUpdateCount = 0L
    private var failure: AndroidPhysicalUnderlayCoordinatorFailure? = null
    private var terminalFailureCause: Throwable? = null
    private var registrationCleanupFailure: Throwable? = null

    // Only a settled, unbound transaction may request a new observation. The power
    // receiver never joins the transaction lane or waits for callback teardown.
    // A wake can land between two retries of a revoked binding. Remember one hint
    // only for that exact source, never the candidate or a right to use its route.
    private class WakeRetry(val key: AndroidUnderlayKey, var requested: Boolean = false)
    private var wakeRetry: WakeRetry? = null
    private var wakeRetired = false
    private var unboundRevision: Long? = null
    private var wakeQueued = false
    private var lastReobservationElapsedMs: Long? = null
    private var wakeAwaitingCommit = false

    /** Lifecycle writes use [registrationLifecycleLock]. The wake path only posts a hint. */
    @Volatile private var registration: AndroidPhysicalNetworkRegistrationPort? = null

    /**
     * Starts exactly one registration attempt.
     *
     * The potentially callback-producing framework registration deliberately runs outside
     * [serialLane]. AndroidPhysicalNetworkRegistration synchronously waits for its initial reducer
     * publication, so holding the callback lane here would deadlock that publication.
     */
    fun start(): Boolean = synchronized(registrationLifecycleLock) {
        val shouldStart = serialized {
            stateLock.withLock {
                when (phase) {
                    AndroidPhysicalUnderlayCoordinatorPhase.CREATED -> {
                        phase = AndroidPhysicalUnderlayCoordinatorPhase.BOOTSTRAP
                        registrationAttempted = true
                        stateChanged.signalAll()
                        true
                    }
                    AndroidPhysicalUnderlayCoordinatorPhase.BOOTSTRAP,
                    AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED,
                    AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING,
                    AndroidPhysicalUnderlayCoordinatorPhase.FAILED,
                    AndroidPhysicalUnderlayCoordinatorPhase.STOPPED,
                    -> false
                }
            }
        }
        if (!shouldStart) return@synchronized false

        val created = try {
            registrationFactory.create(
                physicalEpoch = physicalEpoch,
                ownerGeneration = monitorGeneration,
                publish = ::acceptSourceUpdate,
            )
        } catch (createFailure: Throwable) {
            failCoordinator("registration-create", createFailure)
            throw AndroidPhysicalUnderlayCoordinatorException(
                "physical-network registration creation failed",
                createFailure,
            )
        }
        registration = created

        try {
            created.register()
        } catch (registerFailure: Throwable) {
            failCoordinator("registration-start", registerFailure)
            closeRegistrationOnce()?.let(registerFailure::addSuppressed)
            throw AndroidPhysicalUnderlayCoordinatorException(
                "physical-network registration failed",
                registerFailure,
            )
        }

        val completion = serialized {
            stateLock.withLock {
                registrationStartCompleted = true
                registrationActive =
                    phase == AndroidPhysicalUnderlayCoordinatorPhase.BOOTSTRAP ||
                    phase == AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED
                stateChanged.signalAll()
                StartCompletion(
                    phase = phase,
                    active = registrationActive,
                    failure = terminalFailureCause,
                )
            }
        }
        if (completion.active) return@synchronized true

        val closeFailure = closeRegistrationOnce()
        if (
            completion.phase == AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING ||
            completion.phase == AndroidPhysicalUnderlayCoordinatorPhase.STOPPED
        ) {
            closeFailure?.let { failure ->
                stateLock.withLock {
                    this.failure = failure.toEvidence("registration-stop-during-start")
                    terminalFailureCause = failure
                    stateChanged.signalAll()
                }
                throw AndroidPhysicalUnderlayCoordinatorException(
                    "physical-network registration teardown failed while start was stopping",
                    failure,
                )
            }
            return@synchronized false
        }
        val startFailure = completion.failure ?: AndroidPhysicalUnderlayCoordinatorException(
            "physical-network source became terminal during registration",
        )
        closeFailure?.let(startFailure::addSuppressed)
        throw AndroidPhysicalUnderlayCoordinatorException(
            "physical-network registration did not become active",
            startFailure,
        )
    }

    fun bootstrapDeadlineNanos(): Long = monotonicNanos() + TimeUnit.MILLISECONDS.toNanos(maxBootstrapWaitMs)

    fun awaitBootstrapUntil(
        deadlineNanos: Long,
        checkActive: () -> Unit,
    ): AndroidPhysicalUnderlayBootstrapLease<NetworkValue> {
        checkActive()
        val remaining = deadlineNanos - monotonicNanos()
        val detail = "physical underlay bootstrap deadline expired during network handoff"
        if (remaining <= 0) throw TimeoutException(detail)
        val candidate = awaitBootstrapCandidateNanos(remaining, checkActive)
        if (deadlineNanos - monotonicNanos() <= 0) throw TimeoutException(detail)
        return candidate
    }

    /**
     * Waits no longer than [timeoutMs] for a currently valid, complete pre-TUN candidate.
     *
     * A returned lease can still be invalidated before use; [useBootstrapLease] is the admission
     * boundary. No waiter thread, timer thread, or unbounded queue is created.
     */
    @Throws(TimeoutException::class)
    fun awaitBootstrapCandidate(
        timeoutMs: Long = maxBootstrapWaitMs,
    ): AndroidPhysicalUnderlayBootstrapLease<NetworkValue> {
        require(timeoutMs in 0L..maxBootstrapWaitMs) {
            "physical underlay bootstrap timeout exceeds its configured bound"
        }
        return awaitBootstrapCandidateNanos(TimeUnit.MILLISECONDS.toNanos(timeoutMs), null)
    }

    private fun awaitBootstrapCandidateNanos(
        timeoutNanos: Long,
        checkActive: (() -> Unit)?,
    ): AndroidPhysicalUnderlayBootstrapLease<NetworkValue> {
        val startedAt = monotonicNanos()
        var conditionRemainingNanos = timeoutNanos

        return stateLock.withLock {
            while (true) {
                checkActive?.invoke()
                bootstrapLease?.let { return@withLock it }
                when (phase) {
                    AndroidPhysicalUnderlayCoordinatorPhase.CREATED ->
                        throw AndroidPhysicalUnderlayCoordinatorException(
                            "physical underlay coordinator has not started",
                        )
                    AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED ->
                        throw AndroidPhysicalUnderlayCoordinatorException(
                            "physical underlay bootstrap is permanently closed after attach",
                        )
                    AndroidPhysicalUnderlayCoordinatorPhase.FAILED ->
                        throw AndroidPhysicalUnderlayCoordinatorException(
                            "physical underlay bootstrap failed",
                            terminalFailureCause,
                        )
                    AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING ->
                        throw AndroidPhysicalUnderlayCoordinatorException(
                            "physical underlay cleanup is still pending",
                            terminalFailureCause,
                        )
                    AndroidPhysicalUnderlayCoordinatorPhase.STOPPED ->
                        throw AndroidPhysicalUnderlayCoordinatorException(
                            "physical underlay coordinator is stopped",
                        )
                    AndroidPhysicalUnderlayCoordinatorPhase.BOOTSTRAP -> Unit
                }

                // The monotonic clock makes the contract injectable; awaitNanos' returned budget
                // independently guarantees timeout even if a faulty test clock stops advancing.
                val elapsed = (monotonicNanos() - startedAt).coerceAtLeast(0L)
                val clockRemaining = timeoutNanos - elapsed.coerceAtMost(timeoutNanos)
                val remaining = minOf(clockRemaining, conditionRemainingNanos)
                if (remaining <= 0L) {
                    throw AndroidBootstrapNetworkTimeout(
                        TimeUnit.NANOSECONDS.toMillis(timeoutNanos),
                        missingBootstrapReason,
                    )
                }
                try {
                    val slice = if (checkActive == null) remaining else
                        minOf(remaining, TimeUnit.MILLISECONDS.toNanos(ATTACHED_ROUTE_RECHECK_MS))
                    conditionRemainingNanos = remaining - slice + stateChanged.awaitNanos(slice)
                } catch (interrupted: InterruptedException) {
                    Thread.currentThread().interrupt()
                    throw AndroidPhysicalUnderlayCoordinatorException(
                        "interrupted while waiting for a physical underlay",
                        interrupted,
                    )
                }
            }
            error("unreachable")
        }
    }

    /**
     * Waits for an attached VPN owner to regain one exact committed physical route.
     *
     * Android can invalidate the bootstrap network after TUN establishment but before native
     * startup returns. That transient loss must not be confused with a terminal coordinator
     * failure. Both callbacks and retries signal this condition. A bounded recheck covers
     * commits between the snapshot and the start of the wait.
     */
    @Throws(TimeoutException::class)
    fun awaitAttachedRoute(
        owner: Owner,
        timeoutMs: Long = maxBootstrapWaitMs,
    ): AndroidPhysicalUnderlayCoordinatorEvidence<NetworkValue> {
        require(timeoutMs in 0L..maxBootstrapWaitMs) {
            "physical underlay attached-route timeout exceeds its configured bound"
        }
        val timeoutNanos = TimeUnit.MILLISECONDS.toNanos(timeoutMs)
        val startedAt = monotonicNanos()
        val hardDeadlineNanos = System.nanoTime() + timeoutNanos

        while (true) {
            val evidence = snapshot()
            if (attachedRouteIsReady(owner, evidence)) return evidence
            when (evidence.phase) {
                AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED -> Unit
                AndroidPhysicalUnderlayCoordinatorPhase.CREATED,
                AndroidPhysicalUnderlayCoordinatorPhase.BOOTSTRAP,
                -> throw AndroidPhysicalUnderlayCoordinatorException(
                    "physical underlay route wait requires an attached VPN owner",
                )
                AndroidPhysicalUnderlayCoordinatorPhase.FAILED ->
                    throw AndroidPhysicalUnderlayCoordinatorException(
                        "physical underlay route wait observed a failed coordinator",
                        stateLock.withLock { terminalFailureCause },
                    )
                AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING ->
                    throw AndroidPhysicalUnderlayCoordinatorException(
                        "physical underlay route wait observed pending cleanup",
                        stateLock.withLock { terminalFailureCause },
                    )
                AndroidPhysicalUnderlayCoordinatorPhase.STOPPED ->
                    throw AndroidPhysicalUnderlayCoordinatorException(
                        "physical underlay route wait observed a stopped coordinator",
                    )
            }

            val elapsed = (monotonicNanos() - startedAt).coerceAtLeast(0L)
            val clockRemaining = timeoutNanos - elapsed.coerceAtMost(timeoutNanos)
            val hardRemaining = (hardDeadlineNanos - System.nanoTime()).coerceAtLeast(0L)
            val remaining = minOf(clockRemaining, hardRemaining)
            if (remaining <= 0L) {
                throw TimeoutException(
                    "no complete attached physical underlay became ready within $timeoutMs ms; " +
                        "source_revision=${evidence.lastSourceRevision}, " +
                        "transaction_revision=${evidence.transaction?.stateRevision}, " +
                        "failure=${evidence.transaction?.lastFailure?.kind}",
                )
            }
            try {
                stateLock.withLock {
                    stateChanged.awaitNanos(
                        minOf(
                            remaining,
                            TimeUnit.MILLISECONDS.toNanos(ATTACHED_ROUTE_RECHECK_MS),
                        ),
                    )
                }
            } catch (interrupted: InterruptedException) {
                Thread.currentThread().interrupt()
                throw AndroidPhysicalUnderlayCoordinatorException(
                    "interrupted while waiting for an attached physical underlay",
                    interrupted,
                )
            }
        }
    }

    private fun attachedRouteIsReady(
        owner: Owner,
        evidence: AndroidPhysicalUnderlayCoordinatorEvidence<NetworkValue>,
    ): Boolean {
        if (
            evidence.phase != AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED ||
            !evidence.registrationActive ||
            !evidence.ownerAttached
        ) {
            return false
        }
        val transaction = evidence.transaction ?: return false
        @Suppress("UNCHECKED_CAST")
        val ready = transaction.phase as? AndroidUnderlayPhase.Ready<NetworkValue> ?: return false
        val route = routeLeaseGate.currentLease(owner) ?: return false
        return transaction.stable &&
            transaction.ready &&
            route.key == ready.committed.key &&
            route.committed == ready.committed &&
            routeLeaseGate.isCurrent(route)
    }

    fun <Value> useBootstrapLease(
        lease: AndroidPhysicalUnderlayBootstrapLease<NetworkValue>,
        action: (AndroidUnderlayCandidate<NetworkValue>) -> Value,
    ): AndroidPhysicalUnderlayBootstrapUse<Value> = bootstrapGate.use(lease, action)

    /**
     * Permanently transitions from bootstrap candidate evidence to committed transaction mode.
     *
     * This is a synchronous barrier: it waits for admitted bootstrap use, closes bootstrap forever,
     * and waits for the latest candidate's transaction effects before returning.
     */
    fun attachEstablishedVpn(
        owner: Owner,
        expectedBootstrapLease: AndroidPhysicalUnderlayBootstrapLease<NetworkValue>,
    ): Boolean {
        try {
            return serialized {
                attachEstablishedVpnOnLane(owner, expectedBootstrapLease)
            }
        } catch (attachFailure: Throwable) {
            val terminal = stateLock.withLock {
                phase == AndroidPhysicalUnderlayCoordinatorPhase.FAILED ||
                    phase == AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING
            }
            if (terminal) {
                closeRegistrationOnce()?.let(attachFailure::addSuppressed)
            }
            if (attachFailure is AndroidPhysicalUnderlayCoordinatorException) {
                throw attachFailure
            }
            throw AndroidPhysicalUnderlayCoordinatorException(
                "physical underlay attach failed",
                attachFailure,
            )
        }
    }

    /** Returns the exact gate generation, owner identity, revision, handle, and committed tuple. */
    fun currentRouteLease(
        expectedOwner: Owner,
    ): AndroidAppliedRouteLease<Owner, NetworkValue>? =
        routeLeaseGate.currentLease(expectedOwner)?.takeIf { lease ->
            lease.key.physicalEpoch == physicalEpoch &&
                lease.key.monitorGeneration == monitorGeneration
        }

    fun <Value> useRouteLease(
        lease: AndroidAppliedRouteLease<Owner, NetworkValue>,
        action: (AndroidCommittedUnderlay<NetworkValue>) -> Value,
    ): AndroidAppliedRouteLeaseUse<Value> {
        if (
            lease.key.physicalEpoch != physicalEpoch ||
            lease.key.monitorGeneration != monitorGeneration
        ) {
            return AndroidAppliedRouteLeaseUse.Rejected
        }
        return routeLeaseGate.use(lease, action)
    }

    /**
     * Synchronously fences ingress, transaction effects, route use, and registration teardown.
     *
     * Route admission is revoked before cleanup. A route or registration cleanup failure leaves the
     * coordinator in [AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING], retains its owner
     * evidence, and every later call retries the idempotent route clear. Registration teardown is a
     * one-shot port operation, so its outcome-uncertain failure remains sticky instead of treating a
     * later adapter no-op as success. Only proven cleanup enters STOPPED; calls after that are no-ops.
     */
    fun stopAndAwait(): Boolean = synchronized(stopLifecycleLock) {
        retireSelfHeal()
        stopAndAwaitLocked()
    }

    fun requestWakeRecovery() = requestWakeRecovery(null)

    private fun requestWakeRecovery(exhausted: AndroidUnderlayKey?) {
        val source = registration ?: return
        val recovery = selfHeal ?: return
        val revision = stateLock.withLock {
            if (phase != AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED ||
                !registrationActive || registrationClosed || wakeQueued || wakeRetired ||
                lastReobservationElapsedMs?.let { recovery.elapsedRealtimeMs() - it < WAKE_COALESCE_MS } == true
            ) return
            if (exhausted == null) {
                wakeRetry?.let {
                    it.requested = true
                    return
                }
            } else if (latestCandidate?.key != exhausted) return
            val revision = unboundRevision ?: return
            wakeQueued = true
            revision
        }
        fun complete(replaced: Boolean) {
            val active = stateLock.withLock {
                wakeQueued = false
                if (phase != AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED) return@withLock false
                if (replaced) {
                    lastReobservationElapsedMs = recovery.elapsedRealtimeMs()
                    wakeAwaitingCommit = true
                }
                replaced || unboundRevision == revision
            }
            if (active) recovery.reportRouteEvent(
                if (replaced) "underlay_wake_route result=retrying" else "underlay_wake_route result=rejected",
            )
        }
        val posted = runCatching {
            source.reobserveOnWake(
                admit = {
                    stateLock.withLock {
                        phase == AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED &&
                            unboundRevision == revision && registrationActive && !registrationClosed
                    } && recovery.canReobserve()
                },
                complete = ::complete,
            )
        }.getOrDefault(false)
        if (!posted) complete(false)
    }

    fun retireSelfHeal() {
        stateLock.withLock {
            wakeRetired = true
            wakeRetry = null
        }
        selfHeal?.retire()
    }

    private fun stopAndAwaitLocked(): Boolean {
        val preparation = serialized {
            val shouldStop = stateLock.withLock {
                phase != AndroidPhysicalUnderlayCoordinatorPhase.STOPPED
            }
            if (!shouldStop) {
                return@serialized StopPreparation(attempted = false, routeFailure = null)
            }
            bootstrapGate.closePermanently()
            val activeTransaction = stateLock.withLock {
                bootstrapLease = null
                latestCandidate = null
                bootstrapPermanentlyClosed = true
                registrationActive = false
                phase = AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING
                stateChanged.signalAll()
                transaction
            }
            retireRoutingContextOnLane()
            activeTransaction?.stop()
            val routeFailure = activeTransaction
                ?.snapshot()
                ?.lastFailure
                ?.takeIf { it.kind == AndroidUnderlayFailureKind.ROUTE_CLEAR_FAILED }
            StopPreparation(attempted = true, routeFailure = routeFailure)
        }
        if (!preparation.attempted) {
            return false
        }

        val closeAttemptFailure = closeRegistrationOnce()
        val registrationFailure = closeAttemptFailure ?: stateLock.withLock {
            registrationCleanupFailure
        }
        val cleanupFailure = when {
            preparation.routeFailure != null -> {
                AndroidPhysicalUnderlayCoordinatorException(
                    "physical route clear failed during coordinator stop: " +
                        preparation.routeFailure.detail,
                ).also { routeFailure ->
                    registrationFailure?.let(routeFailure::addSuppressed)
                }
            }
            registrationFailure != null ->
                AndroidPhysicalUnderlayCoordinatorException(
                    "physical-network registration teardown failed",
                    registrationFailure,
                )
            else -> null
        }
        serialized {
            stateLock.withLock {
                if (cleanupFailure == null) {
                    attachedOwner = null
                    phase = AndroidPhysicalUnderlayCoordinatorPhase.STOPPED
                    failure = null
                    terminalFailureCause = null
                } else {
                    phase = AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING
                    failure = preparation.routeFailure?.toEvidence("transaction-stop")
                        ?: checkNotNull(registrationFailure).toEvidence("registration-stop")
                    terminalFailureCause = cleanupFailure
                }
                stateChanged.signalAll()
            }
        }
        cleanupFailure?.let { throw it }
        return true
    }

    fun stop(): Boolean = stopAndAwait()

    fun snapshot(): AndroidPhysicalUnderlayCoordinatorEvidence<NetworkValue> {
        val local = stateLock.withLock {
            CoordinatorSnapshot(
                phase = phase,
                lastSourceRevision = lastSourceRevision,
                latestCandidateKey = latestCandidate?.key,
                bootstrapAvailable = bootstrapLease != null,
                bootstrapPermanentlyClosed = bootstrapPermanentlyClosed,
                ownerAttached = attachedOwner != null,
                registrationAttempted = registrationAttempted,
                registrationStartCompleted = registrationStartCompleted,
                registrationActive = registrationActive,
                registrationClosed = registrationClosed,
                acceptedSourceUpdateCount = acceptedSourceUpdateCount,
                rejectedSourceUpdateCount = rejectedSourceUpdateCount,
                failure = failure,
                registrationCleanupFailure = registrationCleanupFailure,
                transaction = transaction,
            )
        }
        return AndroidPhysicalUnderlayCoordinatorEvidence(
            physicalEpoch = physicalEpoch,
            monitorGeneration = monitorGeneration,
            phase = local.phase,
            lastSourceRevision = local.lastSourceRevision,
            latestCandidateKey = local.latestCandidateKey,
            bootstrapAvailable = local.bootstrapAvailable,
            bootstrapPermanentlyClosed = local.bootstrapPermanentlyClosed,
            ownerAttached = local.ownerAttached,
            registrationAttempted = local.registrationAttempted,
            registrationStartCompleted = local.registrationStartCompleted,
            registrationActive = local.registrationActive,
            registrationClosed = local.registrationClosed,
            acceptedSourceUpdateCount = local.acceptedSourceUpdateCount,
            rejectedSourceUpdateCount = local.rejectedSourceUpdateCount,
            failure = local.failure,
            registrationCleanupFailure = local.registrationCleanupFailure?.toEvidence(
                "registration-stop",
            ),
            transaction = local.transaction?.snapshot(),
        )
    }

    private fun attachEstablishedVpnOnLane(
        owner: Owner,
        expectedBootstrapLease: AndroidPhysicalUnderlayBootstrapLease<NetworkValue>,
    ): Boolean {
        stateLock.withLock {
            when (phase) {
                AndroidPhysicalUnderlayCoordinatorPhase.BOOTSTRAP -> Unit
                AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED -> {
                    if (attachedOwner === owner) return false
                    throw AndroidPhysicalUnderlayCoordinatorException(
                        "physical underlay epoch is already attached to another VPN owner",
                    )
                }
                AndroidPhysicalUnderlayCoordinatorPhase.CREATED ->
                    throw AndroidPhysicalUnderlayCoordinatorException(
                        "physical underlay coordinator must start before attach",
                    )
                AndroidPhysicalUnderlayCoordinatorPhase.FAILED ->
                    throw AndroidPhysicalUnderlayCoordinatorException(
                        "failed physical underlay coordinator cannot attach",
                        terminalFailureCause,
                    )
                AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING ->
                    throw AndroidPhysicalUnderlayCoordinatorException(
                        "cleanup-pending physical underlay coordinator cannot attach",
                        terminalFailureCause,
                    )
                AndroidPhysicalUnderlayCoordinatorPhase.STOPPED ->
                    throw AndroidPhysicalUnderlayCoordinatorException(
                        "stopped physical underlay coordinator cannot attach",
                    )
            }
        }

        // Capture the exact admitted tuple, then permanently close bootstrap before comparing it
        // with coordinator state. Callback mutations share this lane, so no A-to-B publication can
        // interleave between capture, close, and validation.
        val gateCandidate = bootstrapGate.candidateIfCurrent(expectedBootstrapLease)
        bootstrapGate.closePermanently()
        val latest = stateLock.withLock {
            bootstrapLease = null
            bootstrapPermanentlyClosed = true
            stateChanged.signalAll()
            latestCandidate
        }
        if (
            gateCandidate == null ||
            latest == null ||
            latest.key != expectedBootstrapLease.key ||
            latest != gateCandidate
        ) {
            failAttachOnLane(
                stage = "attach-bootstrap-mismatch",
                detail =
                    "established TUN bootstrap ${expectedBootstrapLease.key} no longer matches " +
                        "the latest physical candidate ${latest?.key}",
            )
        }
        if (routeLeaseGate.currentLease(owner) != null) {
            failAttachOnLane(
                stage = "attach-preexisting-route",
                detail = "VPN owner already has an applied physical route before attach",
            )
        }

        val createdTransaction = AndroidUnderlayTransaction(
            owner = owner,
            physicalEpoch = physicalEpoch,
            monitorGeneration = monitorGeneration,
            effects = effects,
            leaseGate = routeLeaseGate,
            serialExecutor = AndroidUnderlaySerialExecutor { action ->
                serialLane.executeAndWait(action)
            },
            retryScheduler = AndroidUnderlayRetryScheduler { delayMs, retry ->
                retryScheduler.schedule(delayMs) {
                    // A retry can itself lose both the new route and its rollback. There may
                    // never be a later framework callback to observe that terminal failure.
                    processNetworkEvent("source-retry") {
                        val active = stateLock.withLock {
                            transaction.takeIf { phase == AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED }
                        } ?: return@processNetworkEvent
                        retry()
                        finishTransactionUpdateOnLane(active, "source-retry-cleanup")
                    }
                }
            },
            retryPolicy = retryPolicy,
            nowMs = nowMs,
            selfHeal = selfHeal,
            routeBindingChanged = { key ->
                val source = latestRoutingSource
                if (key != null && source != null && key.networkRevision == source.update.revision) {
                    routingContextSink?.publish(source)
                } else {
                    routingContextSink?.setCommittedRevision(physicalEpoch, monitorGeneration, key?.networkRevision)
                }
            },
        )
        stateLock.withLock {
            attachedOwner = owner
            transaction = createdTransaction
            phase = AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED
            stateChanged.signalAll()
        }

        createdTransaction.observe(gateCandidate)
        val transactionEvidence = createdTransaction.snapshot()
        val ready = transactionEvidence.phase as? AndroidUnderlayPhase.Ready
        val routeLease = routeLeaseGate.currentLease(owner)
        val exactCommit =
            transactionEvidence.stable &&
                transactionEvidence.ready &&
                ready != null &&
                ready.committed.key == expectedBootstrapLease.key &&
                routeLease != null &&
                routeLease.key == expectedBootstrapLease.key &&
                routeLease.committed == ready.committed &&
                routeLeaseGate.isCurrent(routeLease)
        if (!exactCommit) {
            failAttachOnLane(
                stage = "attach-commit",
                detail =
                    "physical underlay transaction did not synchronously commit bootstrap " +
                        "${expectedBootstrapLease.key}; phase=${transactionEvidence.phase}; " +
                        "failure=${transactionEvidence.lastFailure}",
            )
        }
        return true
    }

    private fun failAttachOnLane(
        stage: String,
        detail: String,
    ): Nothing {
        val attachFailure = AndroidPhysicalUnderlayCoordinatorException(detail)
        transitionToFailedOnLane(stage, attachFailure)
        throw attachFailure
    }

    private fun acceptSourceUpdate(
        source: AndroidPhysicalUnderlaySourceUpdate<NetworkValue>,
    ) {
        processNetworkEvent("source-update") { acceptSourceUpdateOnLane(source) }
    }

    // Framework teardown may wait for the callback thread. Always release the lane first.
    private fun processNetworkEvent(stage: String, action: () -> Unit) {
        var callbackFailure: Throwable? = null
        try {
            serialized {
                try {
                    action()
                } catch (failure: Throwable) {
                    transitionToFailedOnLane(stage, failure)
                    throw failure
                }
            }
        } catch (failure: Throwable) {
            callbackFailure = failure
        }

        val terminalRegistration = stateLock.withLock {
            (
                phase == AndroidPhysicalUnderlayCoordinatorPhase.FAILED ||
                    phase == AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING
                ) &&
                registrationStartCompleted &&
                !registrationClosed
        }
        if (terminalRegistration) {
            closeRegistrationOnce()?.let { closeFailure ->
                callbackFailure?.addSuppressed(closeFailure)
                recordTerminalRegistrationCloseFailure(closeFailure)
            }
        }
        callbackFailure?.let { throw it }
    }

    private fun AndroidPhysicalNetworkReady<NetworkValue>.underlayKey() = AndroidUnderlayKey(
        physicalEpoch = physicalEpoch,
        monitorGeneration = ownerGeneration,
        networkRevision = revision,
        networkHandle = networkHandle,
    )

    private fun acceptSourceUpdateOnLane(
        source: AndroidPhysicalUnderlaySourceUpdate<NetworkValue>,
    ) {
        val update = source.update
        val accepted = stateLock.withLock {
            val active =
                phase == AndroidPhysicalUnderlayCoordinatorPhase.BOOTSTRAP ||
                    phase == AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED
            val current =
                source.physicalEpoch == physicalEpoch &&
                    update.ownerGeneration == monitorGeneration &&
                    update.revision > lastSourceRevision
            if (!active || !current) {
                rejectedSourceUpdateCount = nextCounter(
                    rejectedSourceUpdateCount,
                    "rejected physical source update count",
                )
                false
            } else {
                lastSourceRevision = update.revision
                // A wake can arrive inside the very first binding/DNS call,
                // before observe() publishes a retry. Keep one hint for this
                // exact revision. Only an unbound, exhausted result can use it.
                wakeRetry = if (!wakeRetired && phase == AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED &&
                    update is AndroidPhysicalNetworkReady<NetworkValue>
                ) {
                    WakeRetry(update.underlayKey())
                } else null
                unboundRevision = null
                acceptedSourceUpdateCount = nextCounter(
                    acceptedSourceUpdateCount,
                    "accepted physical source update count",
                )
                true
            }
        }
        if (!accepted) return

        when (update) {
            is AndroidPhysicalNetworkReady<NetworkValue> -> {
                latestRoutingSource = source
                val candidate = AndroidUnderlayCandidate(
                    key = update.underlayKey(),
                    network = update.network,
                    dnsServers = update.dnsServers,
                    transport = update.transport,
                    interfaceName = update.interfaceName,
                    routingAddresses = update.routingAddresses,
                )
                acceptReadyOnLane(candidate)
            }
            is AndroidPhysicalNetworkInvalidated -> acceptInvalidatedOnLane(update)
        }
    }

    private fun acceptReadyOnLane(
        candidate: AndroidUnderlayCandidate<NetworkValue>,
    ) {
        when (stateLock.withLock { phase }) {
            AndroidPhysicalUnderlayCoordinatorPhase.BOOTSTRAP -> {
                val lease = bootstrapGate.publish(candidate) ?: return
                stateLock.withLock {
                    latestCandidate = candidate
                    bootstrapLease = lease
                    stateChanged.signalAll()
                }
            }
            AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED -> {
                val activeTransaction = stateLock.withLock {
                    latestCandidate = candidate
                    stateChanged.signalAll()
                    checkNotNull(transaction)
                }
                activeTransaction.observe(candidate)
                finishTransactionUpdateOnLane(activeTransaction, "source-ready-cleanup")
            }
            AndroidPhysicalUnderlayCoordinatorPhase.CREATED,
            AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING,
            AndroidPhysicalUnderlayCoordinatorPhase.FAILED,
            AndroidPhysicalUnderlayCoordinatorPhase.STOPPED,
            -> Unit
        }
    }

    private fun acceptInvalidatedOnLane(update: AndroidPhysicalNetworkInvalidated) {
        val currentPhase = stateLock.withLock { phase }
        val priorBootstrapLease = stateLock.withLock { bootstrapLease }
        bootstrapGate.invalidate(priorBootstrapLease)
        stateLock.withLock {
            latestCandidate = null
            bootstrapLease = null
            missingBootstrapReason = update.reason
            stateChanged.signalAll()
        }

        if (
            update.reason == AndroidPhysicalNetworkInvalidationReason.REGISTRATION_FAILED ||
            update.reason == AndroidPhysicalNetworkInvalidationReason.STOPPED
        ) {
            transitionToFailedOnLane(
                stage = "source-${update.reason.name.lowercase()}",
                cause = AndroidPhysicalUnderlayCoordinatorException(
                    "physical-network source entered ${update.reason}",
                ),
            )
            return
        }
        if (currentPhase != AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED) return

        val activeOwner = stateLock.withLock { attachedOwner } ?: return
        val activeTransaction = stateLock.withLock { transaction } ?: return
        val unavailableHandle =
            update.previousNetworkHandle
                ?: update.candidateNetworkHandle
                ?: routeLeaseGate.currentLease(activeOwner)?.key?.networkHandle
        if (unavailableHandle == null) {
            finishTransactionUpdateOnLane(activeTransaction, "source-empty-cleanup")
            return
        }
        if (routeLeaseGate.currentLease(activeOwner)?.key?.networkHandle == unavailableHandle) {
            selfHeal?.reportRouteEvent("underlay_invalidated reason=${update.reason.name}")
        }
        selfHeal?.onRouteInvalidated(unavailableHandle, update.reason)
        if (update.reason == AndroidPhysicalNetworkInvalidationReason.LOST) {
            activeTransaction.lost(unavailableHandle)
        } else {
            activeTransaction.invalid(unavailableHandle)
        }
        finishTransactionUpdateOnLane(activeTransaction, "source-invalidated-cleanup")
    }

    private fun failCoordinator(
        stage: String,
        cause: Throwable,
    ) {
        serialized {
            transitionToFailedOnLane(stage, cause)
        }
    }

    private fun transitionToFailedOnLane(
        stage: String,
        cause: Throwable,
    ) {
        val alreadyTerminal = stateLock.withLock {
            phase == AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING ||
                phase == AndroidPhysicalUnderlayCoordinatorPhase.FAILED ||
                phase == AndroidPhysicalUnderlayCoordinatorPhase.STOPPED
        }
        if (alreadyTerminal) return

        retireSelfHeal()
        retireRoutingContextOnLane()
        bootstrapGate.closePermanently()
        val activeTransaction = stateLock.withLock { transaction }
        activeTransaction?.stop()
        val clearFailure = activeTransaction?.snapshot()?.let { transactionEvidence ->
            transactionEvidence.lastFailure?.takeIf {
                transactionEvidence.phase is AndroidUnderlayPhase.CleanupPending &&
                    it.kind == AndroidUnderlayFailureKind.ROUTE_CLEAR_FAILED
            }
        }
        if (clearFailure != null) {
            val cleanupFailure = AndroidPhysicalUnderlayCoordinatorException(
                "physical route clear failed while entering terminal state: ${clearFailure.detail}",
            )
            cause.addSuppressed(cleanupFailure)
        }
        stateLock.withLock {
            bootstrapLease = null
            latestCandidate = null
            bootstrapPermanentlyClosed = true
            registrationActive = false
            if (clearFailure == null) {
                attachedOwner = null
                phase = AndroidPhysicalUnderlayCoordinatorPhase.FAILED
                failure = cause.toEvidence(stage)
            } else {
                phase = AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING
                failure = clearFailure.toEvidence("$stage-cleanup")
            }
            terminalFailureCause = cause
            stateChanged.signalAll()
        }
    }

    private fun closeRegistrationOnce(): Throwable? = synchronized(registrationLifecycleLock) {
        val closeTarget = registration
        val shouldClose = serialized {
            stateLock.withLock {
                if (registrationClosed) {
                    false
                } else {
                    registrationClosed = true
                    registrationActive = false
                    stateChanged.signalAll()
                    true
                }
            }
        }
        if (!shouldClose) return@synchronized null
        val closeFailure = closeTarget?.let { runCatching(it::unregister).exceptionOrNull() }
        serialized {
            stateLock.withLock {
                registrationCleanupFailure = closeFailure
                registrationActive = false
                stateChanged.signalAll()
            }
        }
        closeFailure
    }

    private fun retireRoutingContextOnLane() {
        latestRoutingSource = null
        routingContextSink?.retire(physicalEpoch, monitorGeneration)
    }

    private fun finishTransactionUpdateOnLane(
        activeTransaction: AndroidUnderlayTransaction<Owner, NetworkValue>,
        stage: String,
    ) {
        val evidence = activeTransaction.snapshot()
        val cleanup = evidence.phase as? AndroidUnderlayPhase.CleanupPending
        if (cleanup == null) {
            val unbound = evidence.stable && evidence.phase is AndroidUnderlayPhase.Degraded &&
                evidence.committedNetworkRevision == null
            val terminal = unbound && evidence.retry == null &&
                when (evidence.lastFailure?.kind) {
                    AndroidUnderlayFailureKind.NETWORK_LOST,
                    AndroidUnderlayFailureKind.NETWORK_INVALID,
                    AndroidUnderlayFailureKind.RETRY_EXHAUSTED -> true
                    else -> false
                }
            var deferred: AndroidUnderlayKey? = null
            val event = stateLock.withLock {
                stateChanged.signalAll()
                val previous = wakeRetry
                val pending = evidence.retry?.key
                wakeRetry = if (unbound && !wakeRetired && pending != null &&
                    pending == latestCandidate?.key && pending.networkRevision == lastSourceRevision
                ) {
                    previous?.takeIf { it.key == pending } ?: WakeRetry(pending)
                } else null
                if (terminal && previous?.requested == true &&
                    evidence.lastFailure?.kind == AndroidUnderlayFailureKind.RETRY_EXHAUSTED &&
                    previous.key == latestCandidate?.key && previous.key.networkRevision == lastSourceRevision
                ) deferred = previous.key
                val wasUnbound = unboundRevision != null
                unboundRevision = if (terminal) lastSourceRevision else null
                when {
                    evidence.ready && wakeAwaitingCommit -> {
                        wakeAwaitingCommit = false
                        "underlay_wake_route result=restored"
                    }
                    !wasUnbound && terminal && latestCandidate != null &&
                        evidence.lastFailure?.kind == AndroidUnderlayFailureKind.RETRY_EXHAUSTED -> {
                        val failedStage = when (evidence.lastFailure.detail) {
                            AndroidUnderlayFailureKind.DNS_PUBLICATION_FAILED.name -> "DNS_PUBLICATION_FAILED"
                            AndroidUnderlayFailureKind.UNDERLAY_APPLY_FAILED.name -> "UNDERLAY_APPLY_FAILED"
                            else -> "OTHER"
                        }
                        "underlay_unbound reason=RETRY_EXHAUSTED stage=$failedStage"
                    }
                    else -> null
                }
            }
            event?.let { selfHeal?.reportRouteEvent(it) }
            deferred?.let { key ->
                if (runCatching { selfHeal?.canReobserve() }.getOrNull() == true) requestWakeRecovery(key)
            }
            return
        }
        retireSelfHeal()
        retireRoutingContextOnLane()
        val cleanupFailure = AndroidPhysicalUnderlayCoordinatorException(
            "physical route cleanup remains pending: ${cleanup.failure.detail}",
        )
        stateLock.withLock {
            bootstrapLease = null
            latestCandidate = null
            bootstrapPermanentlyClosed = true
            registrationActive = false
            phase = AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING
            failure = cleanup.failure.toEvidence(stage)
            terminalFailureCause = cleanupFailure
            stateChanged.signalAll()
        }
        bootstrapGate.closePermanently()
    }

    private fun Throwable.toEvidence(stage: String) =
        AndroidPhysicalUnderlayCoordinatorFailure(
            stage = stage,
            type = javaClass.name,
            detail = message.orEmpty(),
        )

    private fun AndroidUnderlayFailure.toEvidence(stage: String) =
        AndroidPhysicalUnderlayCoordinatorFailure(
            stage = stage,
            type = "AndroidUnderlayFailureKind.${kind.name}",
            detail = detail,
        )

    private fun recordTerminalRegistrationCloseFailure(closeFailure: Throwable) {
        stateLock.withLock {
            terminalFailureCause?.let { terminal ->
                if (terminal !== closeFailure) terminal.addSuppressed(closeFailure)
            } ?: run {
                terminalFailureCause = closeFailure
            }
            failure = closeFailure.toEvidence("registration-stop-after-source-failure")
            stateChanged.signalAll()
        }
    }

    private fun <Value> serialized(action: () -> Value): Value {
        var completed = false
        var value: Any? = null
        var failure: Throwable? = null
        serialLane.executeAndWait {
            try {
                value = action()
            } catch (caught: Throwable) {
                failure = caught
            } finally {
                completed = true
            }
        }
        check(completed) { "physical underlay serial lane returned before action completion" }
        failure?.let { throw it }
        @Suppress("UNCHECKED_CAST")
        return value as Value
    }

    private fun nextCounter(
        value: Long,
        name: String,
    ): Long {
        check(value != Long.MAX_VALUE) { "$name exhausted" }
        return value + 1L
    }

    private data class StartCompletion(
        val phase: AndroidPhysicalUnderlayCoordinatorPhase,
        val active: Boolean,
        val failure: Throwable?,
    )

    private data class StopPreparation(
        val attempted: Boolean,
        val routeFailure: AndroidUnderlayFailure?,
    )

    private data class CoordinatorSnapshot<Owner : Any, NetworkValue : Any>(
        val phase: AndroidPhysicalUnderlayCoordinatorPhase,
        val lastSourceRevision: Long,
        val latestCandidateKey: AndroidUnderlayKey?,
        val bootstrapAvailable: Boolean,
        val bootstrapPermanentlyClosed: Boolean,
        val ownerAttached: Boolean,
        val registrationAttempted: Boolean,
        val registrationStartCompleted: Boolean,
        val registrationActive: Boolean,
        val registrationClosed: Boolean,
        val acceptedSourceUpdateCount: Long,
        val rejectedSourceUpdateCount: Long,
        val failure: AndroidPhysicalUnderlayCoordinatorFailure?,
        val registrationCleanupFailure: Throwable?,
        val transaction: AndroidUnderlayTransaction<Owner, NetworkValue>?,
    )

    companion object {
        // Android 10 can need more than 25 seconds to republish a complete validated Wi-Fi
        // underlay after a real radio outage. This remains below the 60-second hard admission
        // bound and is composed with the transition owner's separate native-start headroom.
        const val DEFAULT_MAX_BOOTSTRAP_WAIT_MS = 40_000L
        const val MAX_BOOTSTRAP_WAIT_MS = 60_000L
        const val ATTACHED_ROUTE_RECHECK_MS = 100L
        private const val WAKE_COALESCE_MS = 2_000L
    }
}

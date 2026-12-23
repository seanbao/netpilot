package app.netpilot.android

import java.util.concurrent.locks.ReentrantReadWriteLock
import kotlin.concurrent.read
import kotlin.concurrent.write

/**
 * Identifies one physical VpnService/TUN lifetime.
 *
 * Artifact-session generations may change during reload while this epoch remains unchanged.
 */
internal data class AndroidVpnPhysicalEpoch(
    val serviceGeneration: Long,
    val tunGeneration: Long,
) {
    init {
        require(serviceGeneration > 0L) { "service generation must be positive" }
        require(tunGeneration > 0L) { "TUN generation must be positive" }
    }
}

/** Exact identity of one observed Android underlay candidate. */
internal data class AndroidUnderlayKey(
    val physicalEpoch: AndroidVpnPhysicalEpoch,
    val monitorGeneration: Long,
    val networkRevision: Long,
    val networkHandle: Long,
) {
    init {
        require(monitorGeneration > 0L) { "monitor generation must be positive" }
        require(networkRevision > 0L) { "network revision must be positive" }
        require(networkHandle > 0L) { "network handle must be positive" }
    }
}

internal data class AndroidUnderlayCandidate<NetworkValue : Any>(
    val key: AndroidUnderlayKey,
    val network: NetworkValue,
    val dnsServers: List<String>,
    val transport: AndroidRoutingNetworkTransport = AndroidRoutingNetworkTransport.OTHER,
    val interfaceName: String = "",
    val routingAddresses: Set<String> = emptySet(),
)

internal data class AndroidCommittedUnderlay<NetworkValue : Any>(
    val key: AndroidUnderlayKey,
    val network: NetworkValue,
    val dnsServers: List<String>,
    /** Monotonic transaction-local commit, distinct from the observed Android network revision. */
    val commitRevision: Long,
)

internal enum class AndroidUnderlayFailureKind {
    EMPTY_DNS,
    UNDERLAY_APPLY_FAILED,
    DNS_PUBLICATION_FAILED,
    ROLLBACK_FAILED,
    NETWORK_LOST,
    NETWORK_INVALID,
    RETRY_EXHAUSTED,
    STALE_LEASE,
    ROUTE_CLEAR_FAILED,
}

internal data class AndroidUnderlayFailure(
    val kind: AndroidUnderlayFailureKind,
    val detail: String = "",
)

internal data class AndroidUnderlayRetryTicket(
    val key: AndroidUnderlayKey,
    val attempt: Int,
    val firstAttemptAtMs: Long,
    val dueAtMs: Long,
)

internal data class AndroidUnderlayRetryEvidence(
    val key: AndroidUnderlayKey,
    val attempt: Int,
    val dueAtMs: Long,
)

internal sealed interface AndroidUnderlayPhase<out NetworkValue : Any> {
    data object Idle : AndroidUnderlayPhase<Nothing>

    data class Ready<NetworkValue : Any>(
        val committed: AndroidCommittedUnderlay<NetworkValue>,
        val pending: AndroidUnderlayCandidate<NetworkValue>? = null,
    ) : AndroidUnderlayPhase<NetworkValue>

    data class Suspending<NetworkValue : Any>(
        val previous: AndroidCommittedUnderlay<NetworkValue>?,
        val candidate: AndroidUnderlayCandidate<NetworkValue>,
    ) : AndroidUnderlayPhase<NetworkValue>

    data class Applying<NetworkValue : Any>(
        val previous: AndroidCommittedUnderlay<NetworkValue>?,
        val candidate: AndroidUnderlayCandidate<NetworkValue>,
    ) : AndroidUnderlayPhase<NetworkValue>

    data class RollingBack<NetworkValue : Any>(
        val previous: AndroidCommittedUnderlay<NetworkValue>,
        val failedCandidate: AndroidUnderlayCandidate<NetworkValue>,
    ) : AndroidUnderlayPhase<NetworkValue>

    data class Clearing<NetworkValue : Any>(
        val previous: AndroidCommittedUnderlay<NetworkValue>?,
        val reason: AndroidUnderlayClearReason,
    ) : AndroidUnderlayPhase<NetworkValue>

    /**
     * Route admission has already been revoked, but the outcome-uncertain platform route still
     * requires cleanup.
     *
     * This is a stable, non-ready state. [previous] is retained solely as cleanup evidence; it is
     * never republished and must not be interpreted as an admitted route.
     */
    data class CleanupPending<NetworkValue : Any>(
        val previous: AndroidCommittedUnderlay<NetworkValue>?,
        val reason: AndroidUnderlayClearReason,
        val failure: AndroidUnderlayFailure,
    ) : AndroidUnderlayPhase<NetworkValue>

    data class Degraded<NetworkValue : Any>(
        val lastCommitted: AndroidCommittedUnderlay<NetworkValue>?,
        val failure: AndroidUnderlayFailure,
    ) : AndroidUnderlayPhase<NetworkValue>

    data object Stopped : AndroidUnderlayPhase<Nothing>
}

internal enum class AndroidUnderlayClearReason {
    NETWORK_LOST,
    NETWORK_INVALID,
    RECOVERY_FAILED,
    STOP,
}

internal data class AndroidUnderlayEvidence<NetworkValue : Any>(
    /** Even revisions are stable; odd revisions have physical side effects in flight. */
    val stateRevision: Long,
    val phase: AndroidUnderlayPhase<NetworkValue>,
    val lastObservedNetworkRevision: Long,
    val committedNetworkRevision: Long?,
    val retry: AndroidUnderlayRetryEvidence?,
    val lastFailure: AndroidUnderlayFailure?,
) {
    val stable: Boolean
        get() = stateRevision >= 0L && stateRevision % 2L == 0L

    val ready: Boolean
        get() = stable && phase is AndroidUnderlayPhase.Ready<*>

    val cleanupPending: Boolean
        get() = stable && phase is AndroidUnderlayPhase.CleanupPending<*>
}

/**
 * Platform effects for one handoff transaction.
 *
 * Implementations translate a false Android framework result into [Result.failure]. Calls are made
 * in a serialized actor, outside the transaction state lock.
 */
internal interface AndroidUnderlayEffects<NetworkValue : Any> {
    fun setVpnUnderlay(
        key: AndroidUnderlayKey,
        network: NetworkValue,
    ): Result<Unit>

    fun publishMihomoDns(
        key: AndroidUnderlayKey,
        dnsServers: List<String>,
    ): Result<Unit>

    /**
     * Removes every previously published physical-route side effect.
     *
     * Implementations must attempt both VpnService-underlay reset and Mihomo DNS clearing even when
     * the first action fails, then return one failure with the remaining failures suppressed.
     */
    fun clearAppliedRoute(physicalEpoch: AndroidVpnPhysicalEpoch): Result<Unit>
}

internal data class AndroidUnderlayRetryPolicy(
    /** Includes the initial observation. */
    val maxAttempts: Int = 3,
    val initialDelayMs: Long = 100L,
    val maxDelayMs: Long = 1_000L,
    val maxElapsedMs: Long = 3_000L,
) {
    init {
        require(maxAttempts >= 1) { "max attempts must be positive" }
        require(initialDelayMs >= 0L) { "initial retry delay must not be negative" }
        require(maxDelayMs >= initialDelayMs) { "maximum retry delay is too small" }
        require(maxElapsedMs >= 0L) { "maximum retry elapsed time must not be negative" }
    }
}

internal fun interface AndroidUnderlayRetryCancellation {
    fun cancel()
}

internal fun interface AndroidUnderlayRetryScheduler {
    fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidUnderlayRetryCancellation
}

/** The supplied implementation must execute actions serially. */
internal fun interface AndroidUnderlaySerialExecutor {
    fun execute(action: () -> Unit)
}

internal data class AndroidAppliedRouteLease<Owner : Any, NetworkValue : Any>(
    val owner: Owner,
    val committed: AndroidCommittedUnderlay<NetworkValue>,
    val gateGeneration: Long,
) {
    val key: AndroidUnderlayKey
        get() = committed.key
}

internal sealed interface AndroidAppliedRouteLeaseUse<out Value> {
    data object Rejected : AndroidAppliedRouteLeaseUse<Nothing>

    data class Accepted<Value>(val value: Value) : AndroidAppliedRouteLeaseUse<Value>
}

/**
 * Independent file descriptors can use the same published route concurrently.
 * A queued change takes priority over later binds. Invalidation drains every
 * admitted effect before returning. Snapshots alone never authorize a bind.
 */
internal class AndroidAppliedRouteLeaseGate<Owner : Any, NetworkValue : Any> {
    private val lock = ReentrantReadWriteLock(true)
    private var generation = 0L
    @Volatile private var current: AndroidAppliedRouteLease<Owner, NetworkValue>? = null

    /**
     * Publishes a route only after underlay and DNS effects have both committed.
     *
     * A candidate being applied must never call this method.
     */
    fun publishCommitted(
        owner: Owner,
        committed: AndroidCommittedUnderlay<NetworkValue>,
    ): AndroidAppliedRouteLease<Owner, NetworkValue> = lock.write {
        generation = nextGeneration(generation)
        AndroidAppliedRouteLease(owner, committed, generation).also { current = it }
    }

    fun current(expectedOwner: Owner): AndroidCommittedUnderlay<NetworkValue>? =
        currentLease(expectedOwner)?.committed

    fun currentLease(expectedOwner: Owner): AndroidAppliedRouteLease<Owner, NetworkValue>? =
        current?.takeIf { it.owner === expectedOwner }

    fun isCurrent(lease: AndroidAppliedRouteLease<Owner, NetworkValue>): Boolean = current === lease

    fun <Value> use(
        lease: AndroidAppliedRouteLease<Owner, NetworkValue>,
        action: (AndroidCommittedUnderlay<NetworkValue>) -> Value,
    ): AndroidAppliedRouteLeaseUse<Value> = lock.read {
        if (current !== lease) {
            AndroidAppliedRouteLeaseUse.Rejected
        } else {
            AndroidAppliedRouteLeaseUse.Accepted(action(lease.committed))
        }
    }

    fun <Value> useCurrent(
        expectedOwner: Owner,
        expectedKey: AndroidUnderlayKey,
        action: (AndroidCommittedUnderlay<NetworkValue>) -> Value,
    ): AndroidAppliedRouteLeaseUse<Value> = lock.read {
        val active = current
        if (
            active == null ||
            active.owner !== expectedOwner ||
            active.key != expectedKey
        ) {
            AndroidAppliedRouteLeaseUse.Rejected
        } else {
            AndroidAppliedRouteLeaseUse.Accepted(action(active.committed))
        }
    }

    fun invalidate(lease: AndroidAppliedRouteLease<Owner, NetworkValue>): Boolean = lock.write {
        if (current !== lease) {
            false
        } else {
            generation = nextGeneration(generation)
            current = null
            true
        }
    }

    private fun nextGeneration(current: Long): Long {
        check(current != Long.MAX_VALUE) { "applied route lease generation exhausted" }
        return current + 1L
    }
}

/**
 * Pure Kotlin transaction actor for Android underlay and Mihomo DNS publication.
 *
 * A stable Ready state is published only after the exact candidate's VPN underlay and non-empty
 * DNS set both succeed. Failed DNS publication after an A-to-B switch compensates by restoring A's
 * underlay and DNS before A can become Ready again.
 */
internal class AndroidUnderlayTransaction<Owner : Any, NetworkValue : Any>(
    private val owner: Owner,
    private val physicalEpoch: AndroidVpnPhysicalEpoch,
    private val monitorGeneration: Long,
    private val effects: AndroidUnderlayEffects<NetworkValue>,
    private val leaseGate: AndroidAppliedRouteLeaseGate<Owner, NetworkValue>,
    private val serialExecutor: AndroidUnderlaySerialExecutor,
    private val retryScheduler: AndroidUnderlayRetryScheduler,
    private val retryPolicy: AndroidUnderlayRetryPolicy = AndroidUnderlayRetryPolicy(),
    private val nowMs: () -> Long = System::currentTimeMillis,
    private val selfHeal: AndroidUnderlaySelfHealCoordinator? = null,
    private val routeBindingChanged: (AndroidUnderlayKey?) -> Unit = {},
) {
    init {
        require(monitorGeneration > 0L) { "monitor generation must be positive" }
    }

    private sealed interface EffectOutcome {
        data object Applied : EffectOutcome

        data class UnderlayFailedAndRolledBack(val failure: Throwable) : EffectOutcome

        data class UnderlayFailedWithoutPrevious(val failure: Throwable) : EffectOutcome

        data class DnsFailedAndRolledBack(val failure: Throwable) : EffectOutcome

        data class DnsFailedWithoutPrevious(val failure: Throwable) : EffectOutcome

        data class RollbackFailed(
            val primaryFailure: Throwable,
            val rollbackFailure: Throwable,
        ) : EffectOutcome
    }

    private val stateLock = Any()
    private var stateRevision = 0L
    private var phase: AndroidUnderlayPhase<NetworkValue> = AndroidUnderlayPhase.Idle
    private var lastObservedNetworkRevision = 0L
    private var activeCommitted: AndroidCommittedUnderlay<NetworkValue>? = null
    private var commitRevision = 0L
    private var pending: AndroidUnderlayCandidate<NetworkValue>? = null
    private var retryTicket: AndroidUnderlayRetryTicket? = null
    private var retryCancellation: AndroidUnderlayRetryCancellation? = null
    private var currentRouteLease: AndroidAppliedRouteLease<Owner, NetworkValue>? = null
    private var cleanupRequired = false
    private var cleanupPrevious: AndroidCommittedUnderlay<NetworkValue>? = null
    private var lastFailure: AndroidUnderlayFailure? = null
    private var stopped = false

    fun snapshot(): AndroidUnderlayEvidence<NetworkValue> = synchronized(stateLock) {
        AndroidUnderlayEvidence(
            stateRevision = stateRevision,
            phase = phase,
            lastObservedNetworkRevision = lastObservedNetworkRevision,
            committedNetworkRevision = activeCommitted?.key?.networkRevision,
            retry = retryTicket?.let {
                AndroidUnderlayRetryEvidence(it.key, it.attempt, it.dueAtMs)
            },
            lastFailure = lastFailure,
        )
    }

    fun observe(candidate: AndroidUnderlayCandidate<NetworkValue>) {
        serialExecutor.execute {
            acceptObservation(candidate)
        }
    }

    fun lost(networkHandle: Long) {
        serialExecutor.execute {
            markNetworkUnavailable(networkHandle, AndroidUnderlayFailureKind.NETWORK_LOST)
        }
    }

    fun invalid(networkHandle: Long) {
        serialExecutor.execute {
            markNetworkUnavailable(networkHandle, AndroidUnderlayFailureKind.NETWORK_INVALID)
        }
    }

    fun stop() {
        serialExecutor.execute {
            val (cancellation, routeLease, previous) = synchronized(stateLock) {
                if (stopped && !cleanupRequired) return@execute
                stopped = true
                val cancellation = clearRetryLocked()
                val routeLease = currentRouteLease
                currentRouteLease = null
                val previous = cleanupPrevious ?: activeCommitted
                activeCommitted = null
                pending = null
                cleanupRequired = true
                cleanupPrevious = previous
                beginMutationLocked(
                    AndroidUnderlayPhase.Clearing(
                        previous = previous,
                        reason = AndroidUnderlayClearReason.STOP,
                    ),
                )
                Triple(cancellation, routeLease, previous)
            }
            cancellation?.cancel()
            routeLease?.let(leaseGate::invalidate)
            val clearFailure = clearAppliedRoute().exceptionOrNull()
            synchronized(stateLock) {
                if (clearFailure == null) {
                    cleanupRequired = false
                    cleanupPrevious = null
                    lastFailure = null
                    finishMutationLocked(AndroidUnderlayPhase.Stopped)
                } else {
                    val failure = AndroidUnderlayFailure(
                        AndroidUnderlayFailureKind.ROUTE_CLEAR_FAILED,
                        clearFailure.message.orEmpty(),
                    )
                    cleanupRequired = true
                    cleanupPrevious = previous
                    lastFailure = failure
                    finishMutationLocked(
                        AndroidUnderlayPhase.CleanupPending(
                            previous = previous,
                            reason = AndroidUnderlayClearReason.STOP,
                            failure = failure,
                        ),
                    )
                }
            }
        }
    }

    private fun acceptObservation(candidate: AndroidUnderlayCandidate<NetworkValue>) {
        if (
            candidate.key.physicalEpoch != physicalEpoch ||
            candidate.key.monitorGeneration != monitorGeneration
        ) {
            return
        }
        val cancellation = synchronized(stateLock) {
            if (
                stopped ||
                cleanupRequired ||
                candidate.key.networkRevision <= lastObservedNetworkRevision
            ) {
                return
            }
            lastObservedNetworkRevision = candidate.key.networkRevision
            clearRetryLocked().also {
                pending = normalized(candidate)
            }
        }
        cancellation?.cancel()
        attempt(checkNotNull(synchronized(stateLock) { pending }), attempt = 1, firstAttemptAtMs = now())
    }

    private fun attempt(
        candidate: AndroidUnderlayCandidate<NetworkValue>,
        attempt: Int,
        firstAttemptAtMs: Long,
    ) {
        val previous = synchronized(stateLock) {
            if (stopped || cleanupRequired || pending?.key != candidate.key) return
            activeCommitted
        }
        if (candidate.dnsServers.isEmpty()) {
            finishWithRetry(
                candidate = candidate,
                previous = previous,
                attempt = attempt,
                firstAttemptAtMs = firstAttemptAtMs,
                failure = AndroidUnderlayFailure(AndroidUnderlayFailureKind.EMPTY_DNS),
                mutationInFlight = false,
            )
            return
        }

        if (!beginApply(candidate, previous)) return
        val outcome = applyEffects(candidate, previous)

        when (outcome) {
            EffectOutcome.Applied -> {
                val committed = synchronized(stateLock) {
                    commitRevision = nextCounter(commitRevision, "commit revision")
                    AndroidCommittedUnderlay(
                        key = candidate.key,
                        network = candidate.network,
                        dnsServers = candidate.dnsServers,
                        commitRevision = commitRevision,
                    )
                }
                selfHeal?.beforeRouteCommit(
                    candidate.key.networkHandle, candidate.transport, candidate.interfaceName, candidate.routingAddresses,
                )
                val committedLease = leaseGate.publishCommitted(owner, committed)
                synchronized(stateLock) {
                    activeCommitted = committed
                    currentRouteLease = committedLease
                    pending = null
                    retryTicket = null
                    retryCancellation = null
                    lastFailure = null
                    finishMutationLocked(AndroidUnderlayPhase.Ready(committed))
                }
                routeBindingChanged(committed.key)
                selfHeal?.onBindingChanged(true)
                selfHeal?.onRouteCommitted()
            }
            is EffectOutcome.UnderlayFailedAndRolledBack -> {
                restorePreviousCommittedRoute(previous)
                finishWithRetry(
                    candidate,
                    previous,
                    attempt,
                    firstAttemptAtMs,
                    AndroidUnderlayFailure(
                        AndroidUnderlayFailureKind.UNDERLAY_APPLY_FAILED,
                        outcome.failure.message.orEmpty(),
                    ),
                    mutationInFlight = true,
                )
            }
            is EffectOutcome.UnderlayFailedWithoutPrevious -> {
                finishWithRetry(
                    candidate,
                    previous = null,
                    attempt,
                    firstAttemptAtMs,
                    AndroidUnderlayFailure(
                        AndroidUnderlayFailureKind.UNDERLAY_APPLY_FAILED,
                        outcome.failure.message.orEmpty(),
                    ),
                    mutationInFlight = true,
                )
            }
            is EffectOutcome.DnsFailedAndRolledBack -> {
                restorePreviousCommittedRoute(previous)
                finishWithRetry(
                    candidate,
                    previous,
                    attempt,
                    firstAttemptAtMs,
                    AndroidUnderlayFailure(
                        AndroidUnderlayFailureKind.DNS_PUBLICATION_FAILED,
                        outcome.failure.message.orEmpty(),
                    ),
                    mutationInFlight = true,
                )
            }
            is EffectOutcome.DnsFailedWithoutPrevious -> {
                finishWithRetry(
                    candidate,
                    previous = null,
                    attempt,
                    firstAttemptAtMs,
                    AndroidUnderlayFailure(
                        AndroidUnderlayFailureKind.DNS_PUBLICATION_FAILED,
                        outcome.failure.message.orEmpty(),
                    ),
                    mutationInFlight = true,
                )
            }
            is EffectOutcome.RollbackFailed -> {
                synchronized(stateLock) {
                    activeCommitted = null
                    pending = null
                    currentRouteLease = null
                    val failure = AndroidUnderlayFailure(
                        AndroidUnderlayFailureKind.ROLLBACK_FAILED,
                        listOf(
                            outcome.primaryFailure.message.orEmpty(),
                            outcome.rollbackFailure.message.orEmpty(),
                        ).filter(String::isNotBlank).joinToString("; "),
                    )
                    cleanupRequired = true
                    cleanupPrevious = previous
                    lastFailure = failure
                    finishMutationLocked(
                        AndroidUnderlayPhase.CleanupPending(
                            previous = previous,
                            reason = AndroidUnderlayClearReason.RECOVERY_FAILED,
                            failure = failure,
                        ),
                    )
                }
            }
        }
    }

    private fun beginApply(
        candidate: AndroidUnderlayCandidate<NetworkValue>,
        previous: AndroidCommittedUnderlay<NetworkValue>?,
    ): Boolean {
        val applying = AndroidUnderlayPhase.Applying(previous, candidate)
        val suspendedLease = synchronized(stateLock) {
            if (stopped || cleanupRequired || pending?.key != candidate.key) return false
            // Initial binding, or a newer candidate delivered by a revocation listener.
            // There is no second lease to invalidate or context to withdraw.
            if (currentRouteLease == null && (previous == null || phase is AndroidUnderlayPhase.Suspending)) {
                beginMutationLocked(applying)
                return true
            }
            beginMutationLocked(AndroidUnderlayPhase.Suspending(previous, candidate))
            currentRouteLease.also { currentRouteLease = null }
        }
        return revokeBinding(suspendedLease, previous, applying)
    }

    private fun applyEffects(
        candidate: AndroidUnderlayCandidate<NetworkValue>,
        previous: AndroidCommittedUnderlay<NetworkValue>?,
    ): EffectOutcome {
        val underlay = effectResult {
            effects.setVpnUnderlay(candidate.key, candidate.network)
        }
        val underlayFailure = underlay.exceptionOrNull()
        if (underlayFailure != null) {
            if (previous == null) {
                return clearAfterInitialFailure(
                    primaryFailure = underlayFailure,
                    onSuccess = EffectOutcome::UnderlayFailedWithoutPrevious,
                )
            }
            return rollbackPrevious(
                previous = previous,
                failedCandidate = candidate,
                primaryFailure = underlayFailure,
                onSuccess = EffectOutcome::UnderlayFailedAndRolledBack,
            )
        }

        val dns = effectResult {
            effects.publishMihomoDns(candidate.key, candidate.dnsServers)
        }
        val dnsFailure = dns.exceptionOrNull() ?: return EffectOutcome.Applied
        if (previous == null) {
            return clearAfterInitialFailure(
                primaryFailure = dnsFailure,
                onSuccess = EffectOutcome::DnsFailedWithoutPrevious,
            )
        }

        return rollbackPrevious(
            previous = previous,
            failedCandidate = candidate,
            primaryFailure = dnsFailure,
            onSuccess = EffectOutcome::DnsFailedAndRolledBack,
        )
    }

    /**
     * Restores both parts of the previous tuple before its socket route can be published again.
     *
     * A failed framework call is outcome-uncertain: Android may have applied part of the requested
     * underlay before returning false or throwing. Therefore an underlay failure needs the same
     * compensating write as a later DNS failure.
     */
    private fun rollbackPrevious(
        previous: AndroidCommittedUnderlay<NetworkValue>,
        failedCandidate: AndroidUnderlayCandidate<NetworkValue>,
        primaryFailure: Throwable,
        onSuccess: (Throwable) -> EffectOutcome,
    ): EffectOutcome {
        synchronized(stateLock) {
            phase = AndroidUnderlayPhase.RollingBack(previous, failedCandidate)
        }
        val restoreUnderlay = effectResult {
            effects.setVpnUnderlay(previous.key, previous.network)
        }
        val restoreUnderlayFailure = restoreUnderlay.exceptionOrNull()
        if (restoreUnderlayFailure != null) {
            return EffectOutcome.RollbackFailed(primaryFailure, restoreUnderlayFailure)
        }
        val restoreDns = effectResult {
            effects.publishMihomoDns(previous.key, previous.dnsServers)
        }
        return restoreDns.fold(
            onSuccess = { onSuccess(primaryFailure) },
            onFailure = { EffectOutcome.RollbackFailed(primaryFailure, it) },
        )
    }

    private fun clearAfterInitialFailure(
        primaryFailure: Throwable,
        onSuccess: (Throwable) -> EffectOutcome,
    ): EffectOutcome {
        val clearFailure = clearAppliedRoute().exceptionOrNull()
        return if (clearFailure == null) {
            onSuccess(primaryFailure)
        } else {
            EffectOutcome.RollbackFailed(primaryFailure, clearFailure)
        }
    }

    private fun finishWithRetry(
        candidate: AndroidUnderlayCandidate<NetworkValue>,
        previous: AndroidCommittedUnderlay<NetworkValue>?,
        attempt: Int,
        firstAttemptAtMs: Long,
        failure: AndroidUnderlayFailure,
        mutationInFlight: Boolean,
    ) {
        val now = now()
        val next = nextRetryTicket(candidate.key, attempt + 1, firstAttemptAtMs, now)
        if (next == null) {
            synchronized(stateLock) {
                pending = null
                retryTicket = null
                retryCancellation = null
                lastFailure = AndroidUnderlayFailure(
                    AndroidUnderlayFailureKind.RETRY_EXHAUSTED,
                    failure.kind.name,
                )
                val stablePhase = if (previous != null) {
                    activeCommitted = previous
                    AndroidUnderlayPhase.Ready(previous)
                } else {
                    activeCommitted = null
                    AndroidUnderlayPhase.Degraded(null, checkNotNull(lastFailure))
                }
                if (mutationInFlight) {
                    finishMutationLocked(stablePhase)
                } else {
                    publishStableLocked(stablePhase)
                }
            }
            return
        }

        synchronized(stateLock) {
            activeCommitted = previous
            pending = candidate
            retryTicket = next
            lastFailure = failure
            val stablePhase = if (previous != null) {
                AndroidUnderlayPhase.Ready(previous, pending = candidate)
            } else {
                AndroidUnderlayPhase.Degraded(null, failure)
            }
            if (mutationInFlight) {
                finishMutationLocked(stablePhase)
            } else {
                publishStableLocked(stablePhase)
            }
        }
        val cancellation = try {
            retryScheduler.schedule((next.dueAtMs - now).coerceAtLeast(0L)) {
                serialExecutor.execute {
                    executeRetry(next)
                }
            }
        } catch (failureToSchedule: Throwable) {
            synchronized(stateLock) {
                if (retryTicket == next) {
                    retryTicket = null
                    retryCancellation = null
                    pending = null
                    lastFailure = AndroidUnderlayFailure(
                        AndroidUnderlayFailureKind.RETRY_EXHAUSTED,
                        failureToSchedule.message.orEmpty(),
                    )
                    val stablePhase = if (previous != null) {
                        AndroidUnderlayPhase.Ready(previous)
                    } else {
                        AndroidUnderlayPhase.Degraded(null, checkNotNull(lastFailure))
                    }
                    publishStableLocked(stablePhase)
                }
            }
            return
        }
        val cancelImmediately = synchronized(stateLock) {
            if (retryTicket == next && !stopped && !cleanupRequired) {
                retryCancellation = cancellation
                false
            } else {
                true
            }
        }
        if (cancelImmediately) cancellation.cancel()
    }

    private fun executeRetry(ticket: AndroidUnderlayRetryTicket) {
        val candidate = synchronized(stateLock) {
            if (
                stopped ||
                cleanupRequired ||
                retryTicket != ticket ||
                pending?.key != ticket.key
            ) {
                null
            } else {
                retryTicket = null
                retryCancellation = null
                pending
            }
        } ?: return
        attempt(candidate, ticket.attempt, ticket.firstAttemptAtMs)
    }

    private fun markNetworkUnavailable(
        networkHandle: Long,
        kind: AndroidUnderlayFailureKind,
    ) {
        require(networkHandle > 0L) { "network handle must be positive" }
        val plan = synchronized(stateLock) {
            if (stopped || cleanupRequired) return
            val pendingMatched = pending?.key?.networkHandle == networkHandle
            val committed = activeCommitted
            val committedMatched = committed?.key?.networkHandle == networkHandle
            if (!pendingMatched && !committedMatched) return

            val cancellation = if (pendingMatched) clearRetryLocked() else null
            if (pendingMatched) pending = null
            if (!committedMatched) {
                if (committed != null) {
                    publishStableLocked(AndroidUnderlayPhase.Ready(committed))
                } else {
                    val failure = AndroidUnderlayFailure(kind)
                    lastFailure = failure
                    publishStableLocked(AndroidUnderlayPhase.Degraded(null, failure))
                }
                return@synchronized NetworkUnavailablePlan(cancellation, null, null, null)
            }

            activeCommitted = null
            val routeLease = currentRouteLease
            currentRouteLease = null
            val failure = AndroidUnderlayFailure(kind)
            lastFailure = failure
            beginMutationLocked(
                AndroidUnderlayPhase.Clearing(
                    previous = committed,
                    reason = when (kind) {
                        AndroidUnderlayFailureKind.NETWORK_LOST ->
                            AndroidUnderlayClearReason.NETWORK_LOST
                        AndroidUnderlayFailureKind.NETWORK_INVALID ->
                            AndroidUnderlayClearReason.NETWORK_INVALID
                        else -> error("unsupported network invalidation kind: $kind")
                    },
                ),
            )
            NetworkUnavailablePlan(cancellation, routeLease, committed, failure)
        }
        val committed = plan.committed
        // A loss reported during suspension has no lease left to withdraw.
        val clear = committed != null && (plan.routeLease == null || revokeBinding(plan.routeLease, committed))
        plan.cancellation?.cancel()
        if (!clear) return
        val clearFailure = clearAppliedRoute().exceptionOrNull()
        synchronized(stateLock) {
            val failure = if (clearFailure == null) {
                checkNotNull(plan.failure)
            } else {
                AndroidUnderlayFailure(
                    AndroidUnderlayFailureKind.ROUTE_CLEAR_FAILED,
                    listOf(
                        plan.failure?.kind?.name.orEmpty(),
                        clearFailure.message.orEmpty(),
                    ).filter(String::isNotBlank).joinToString("; "),
                )
            }
            lastFailure = failure
            if (clearFailure == null) {
                cleanupRequired = false
                cleanupPrevious = null
                finishMutationLocked(AndroidUnderlayPhase.Degraded(committed, failure))
            } else {
                cleanupRequired = true
                cleanupPrevious = committed
                finishMutationLocked(
                    AndroidUnderlayPhase.CleanupPending(
                        previous = committed,
                        reason = when (kind) {
                            AndroidUnderlayFailureKind.NETWORK_LOST ->
                                AndroidUnderlayClearReason.NETWORK_LOST
                            AndroidUnderlayFailureKind.NETWORK_INVALID ->
                                AndroidUnderlayClearReason.NETWORK_INVALID
                            else -> error("unsupported network invalidation kind: $kind")
                        },
                        failure = failure,
                    ),
                )
            }
        }
    }

    /**
     * Listeners can open sockets and re-enter this serial lane. Drain admitted binds and
     * revoke the exact lease first. Leave a non-ready checkpoint while notifying outside
     * both locks. A reentrant stop or newer transition owns its result.
     */
    private fun revokeBinding(
        lease: AndroidAppliedRouteLease<Owner, NetworkValue>?,
        previous: AndroidCommittedUnderlay<NetworkValue>?,
        next: AndroidUnderlayPhase<NetworkValue>? = null,
    ): Boolean {
        // Capture whether scoped routing was active before revocation listeners
        // clear it. This only delays new work, never opens a socket or binds it.
        selfHeal?.onBindingChanged(false)
        if (lease == null || !leaseGate.invalidate(lease)) {
            val cancellation = synchronized(stateLock) {
                activeCommitted = null
                pending = null
                val failure = AndroidUnderlayFailure(AndroidUnderlayFailureKind.STALE_LEASE)
                lastFailure = failure
                finishMutationLocked(AndroidUnderlayPhase.Degraded(previous, failure))
                clearRetryLocked()
            }
            cancellation?.cancel()
            routeBindingChanged(null)
            return false
        }
        val checkpoint = synchronized(stateLock) {
            finishMutationLocked(phase)
            stateRevision
        }
        routeBindingChanged(null)
        synchronized(stateLock) {
            if (stateRevision == checkpoint) {
                beginMutationLocked(next ?: phase)
                return true
            }
            // A listener may have withdrawn only the pending candidate. Its predecessor
            // never changed on the platform, but the original socket lease stays invalid.
            if (phase !is AndroidUnderlayPhase.Ready || currentRouteLease != null ||
                previous == null || activeCommitted !== previous
            ) return false
        }
        restorePreviousCommittedRoute(previous)
        return false
    }

    private data class NetworkUnavailablePlan<Owner : Any, NetworkValue : Any>(
        val cancellation: AndroidUnderlayRetryCancellation?,
        val routeLease: AndroidAppliedRouteLease<Owner, NetworkValue>?,
        val committed: AndroidCommittedUnderlay<NetworkValue>?,
        val failure: AndroidUnderlayFailure?,
    )

    private fun clearRetryLocked(): AndroidUnderlayRetryCancellation? {
        val cancellation = retryCancellation
        retryTicket = null
        retryCancellation = null
        return cancellation
    }

    private fun restorePreviousCommittedRoute(
        previous: AndroidCommittedUnderlay<NetworkValue>?,
    ) {
        val restored = previous?.let { leaseGate.publishCommitted(owner, it) }
        synchronized(stateLock) {
            currentRouteLease = restored
        }
        routeBindingChanged(restored?.key)
        if (restored != null) selfHeal?.onBindingChanged(true)
    }

    private fun normalized(
        candidate: AndroidUnderlayCandidate<NetworkValue>,
    ): AndroidUnderlayCandidate<NetworkValue> = candidate.copy(
        dnsServers = candidate.dnsServers
            .map(String::trim)
            .filter(String::isNotBlank)
            .distinct(),
    )

    private fun nextRetryTicket(
        key: AndroidUnderlayKey,
        attempt: Int,
        firstAttemptAtMs: Long,
        nowMs: Long,
    ): AndroidUnderlayRetryTicket? {
        if (attempt > retryPolicy.maxAttempts) return null
        val delay = retryDelay(attempt)
        val deadline = saturatedAdd(firstAttemptAtMs, retryPolicy.maxElapsedMs)
        val due = saturatedAdd(nowMs, delay)
        if (due > deadline) return null
        return AndroidUnderlayRetryTicket(key, attempt, firstAttemptAtMs, due)
    }

    private fun retryDelay(attempt: Int): Long {
        var delay = retryPolicy.initialDelayMs
        repeat((attempt - 2).coerceAtLeast(0)) {
            delay = saturatedAdd(delay, delay).coerceAtMost(retryPolicy.maxDelayMs)
        }
        return delay.coerceAtMost(retryPolicy.maxDelayMs)
    }

    private fun beginMutationLocked(newPhase: AndroidUnderlayPhase<NetworkValue>) {
        check(stateRevision % 2L == 0L) { "underlay state mutation is already active" }
        stateRevision = nextCounter(stateRevision, "state revision")
        phase = newPhase
    }

    private fun finishMutationLocked(newPhase: AndroidUnderlayPhase<NetworkValue>) {
        check(stateRevision % 2L != 0L) { "underlay state mutation is not active" }
        stateRevision = nextCounter(stateRevision, "state revision")
        phase = newPhase
    }

    private fun publishStableLocked(newPhase: AndroidUnderlayPhase<NetworkValue>) {
        check(stateRevision % 2L == 0L) { "cannot replace stable state during a mutation" }
        stateRevision = nextCounter(nextCounter(stateRevision, "state revision"), "state revision")
        phase = newPhase
    }

    private fun effectResult(action: () -> Result<Unit>): Result<Unit> =
        try {
            action()
        } catch (failure: Throwable) {
            Result.failure(failure)
        }

    private fun clearAppliedRoute(): Result<Unit> = effectResult { effects.clearAppliedRoute(physicalEpoch) }

    private fun now(): Long = nowMs().coerceAtLeast(0L)

    private fun nextCounter(
        current: Long,
        name: String,
    ): Long {
        check(current != Long.MAX_VALUE) { "underlay $name exhausted" }
        return current + 1L
    }

    private fun saturatedAdd(
        left: Long,
        right: Long,
    ): Long = if (left > Long.MAX_VALUE - right) Long.MAX_VALUE else left + right
}

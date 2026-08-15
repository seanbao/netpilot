package app.netpilot.android

import java.util.concurrent.locks.ReentrantLock
import kotlin.concurrent.withLock

internal data class AndroidVpnServiceDurableLifecycleSnapshot(
    val active: Boolean,
    val retirementReason: String?,
    /** Null until this Service instance crosses its one-way retirement boundary. */
    val physicalAbandonState: AndroidVpnServicePhysicalAbandonState?,
    val retirementPhase: AndroidVpnServiceDurableRetirementPhase? = null,
    val cleanupTicket: AndroidVpnServiceCleanupTaskTicket? = null,
)

/** Observable projection of the process owner's exact durable-retirement task. */
internal enum class AndroidVpnServicePhysicalAbandonState {
    Pending,
    Accepted,
    Running,
    Succeeded,
    Failed,
}

internal enum class AndroidVpnServiceDurableOperationLeaseState {
    Reserved,
    Running,
    Released,
}

/** A transferable, exactly-once permit for work admitted before Service retirement. */
internal class AndroidVpnServiceDurableOperationLease internal constructor(
    private val leaseID: Long,
    private val tryStartOperation: (Long) -> Boolean,
    private val cancelReservedOperation: (Long) -> Boolean,
    private val releaseOperation: (Long) -> Unit,
) : AutoCloseable {
    @Volatile
    var state: AndroidVpnServiceDurableOperationLeaseState =
        AndroidVpnServiceDurableOperationLeaseState.Reserved
        private set

    /** The worker must claim a reserved lease before reading Authority or invoking native code. */
    fun tryStart(): Boolean = tryStartOperation(leaseID)

    /** Releases an executor submission that was rejected or removed before its worker started. */
    fun cancelBeforeStart(): Boolean = cancelReservedOperation(leaseID)

    override fun close() {
        releaseOperation(leaseID)
    }

    internal fun markRunningByOwner(): Boolean =
        transitionByOwner(
            expected = AndroidVpnServiceDurableOperationLeaseState.Reserved,
            next = AndroidVpnServiceDurableOperationLeaseState.Running,
        )

    internal fun markReleasedByOwner(): Boolean {
        if (state == AndroidVpnServiceDurableOperationLeaseState.Released) return false
        state = AndroidVpnServiceDurableOperationLeaseState.Released
        return true
    }

    private fun transitionByOwner(
        expected: AndroidVpnServiceDurableOperationLeaseState,
        next: AndroidVpnServiceDurableOperationLeaseState,
    ): Boolean {
        if (state != expected) return false
        state = next
        return true
    }
}

internal sealed interface AndroidVpnServiceDurableOwnerObservation {
    data class Active(val owner: AndroidTunnelArtifactOwner) :
        AndroidVpnServiceDurableOwnerObservation

    data object Empty : AndroidVpnServiceDurableOwnerObservation

    /** The owner is intentionally unreadable only while one accepted native operation settles. */
    data object OperationInFlight : AndroidVpnServiceDurableOwnerObservation

    data class Unobservable(val failure: Throwable) :
        AndroidVpnServiceDurableOwnerObservation
}

/** Poison/in-flight snapshot failures are never projected as an empty runtime. */
internal fun observeDurableVpnServiceOwner(
    snapshot: () -> AndroidTunnelArtifactOwner?,
): AndroidVpnServiceDurableOwnerObservation = try {
    snapshot()?.let(AndroidVpnServiceDurableOwnerObservation::Active)
        ?: AndroidVpnServiceDurableOwnerObservation.Empty
} catch (_: AndroidPlatformVpnServiceNativeOperationInFlightException) {
    AndroidVpnServiceDurableOwnerObservation.OperationInFlight
} catch (failure: Throwable) {
    AndroidVpnServiceDurableOwnerObservation.Unobservable(failure)
}

internal enum class AndroidVpnServiceDurableRetirementPhase {
    AwaitOperationLeases,
    RevokeLogicalAuthority,
    PoisonRuntime,
    ShutdownCommandExecutor,
    PhysicalAbandon,
    ConfirmOwnerFreeCheckpoint,
    Completed,
}

internal sealed interface AndroidVpnServiceDurableCheckpointAttempt {
    data object Completed : AndroidVpnServiceDurableCheckpointAttempt

    data class RetryableFailure(
        val failure: Throwable,
    ) : AndroidVpnServiceDurableCheckpointAttempt

    data class FailedPermanent(
        val failure: Throwable,
    ) : AndroidVpnServiceDurableCheckpointAttempt
}

internal data class AndroidVpnServiceDurableRetirementPolicy(
    val startTimeoutMs: Long,
    val totalTimeoutMs: Long,
    val retryDelayMs: Long,
    val maxPhaseAttempts: Int,
) {
    init {
        require(startTimeoutMs > 0) { "durable retirement start timeout must be positive" }
        require(totalTimeoutMs >= startTimeoutMs) {
            "durable retirement total timeout is shorter than its start timeout"
        }
        require(retryDelayMs >= 0) { "durable retirement retry delay must not be negative" }
        require(maxPhaseAttempts > 0) {
            "durable retirement phase attempt count must be positive"
        }
    }

    companion object {
        val Production = AndroidVpnServiceDurableRetirementPolicy(
            // One provisional task may already be running. Its 10-second total deadline rotates
            // an unresponsive lane, so the reserved durable slot must outlive that bounded owner.
            startTimeoutMs = 12_000L,
            totalTimeoutMs = 60_000L,
            retryDelayMs = 100L,
            maxPhaseAttempts = 3,
        )
    }
}

/**
 * One-way lifecycle fence for one exact durable VpnService generation.
 *
 * Retirement closes ingress synchronously, then admits one exact process-owned task. Each physical
 * runnable advances at most one durable phase and returns a typed continuation to the process
 * owner. Running operation leases never block an owner thread: the task waits for an exact signal,
 * and the final lease releases that signal outside this coordinator's lock.
 */
internal class AndroidVpnServiceDurableLifecycleCoordinator(
    private val cleanupOwner: AndroidVpnServiceCleanupProcessOwnerPort,
    private val cleanupKey: () -> AndroidVpnServiceCleanupKey.DurableRetirement,
    private val revokeLogicalAuthority: (String) -> Unit,
    private val poisonRuntime: (String) -> Unit,
    private val shutdownCommandExecutor: () -> Unit,
    private val physicalAbandon: () -> Unit,
    private val confirmOwnerFreeCheckpoint: () -> AndroidVpnServiceDurableCheckpointAttempt,
    private val policy: AndroidVpnServiceDurableRetirementPolicy =
        AndroidVpnServiceDurableRetirementPolicy.Production,
    private val phaseFailureRequiresProcessRestart:
        (AndroidVpnServiceDurableRetirementPhase, Throwable) -> Boolean = { _, _ -> false },
    private val reportFailure: (String, Throwable?) -> Unit = { _, _ -> },
    private val terminalObserver: (AndroidVpnServiceCleanupTerminal) -> Unit = {},
) {
    private val lock = ReentrantLock()
    private var retirementReason: String? = null
    private var nextOperationLeaseID = 0L
    private val operationLeases = linkedMapOf<Long, AndroidVpnServiceDurableOperationLease>()
    private var physicalAbandonState: AndroidVpnServicePhysicalAbandonState? = null
    private var retirementPhase: AndroidVpnServiceDurableRetirementPhase? = null
    private var phaseAttemptCount = 0
    private var cleanupAdmissionStarted = false
    private var admittedCleanupKey: AndroidVpnServiceCleanupKey.DurableRetirement? = null
    private var cleanupTicket: AndroidVpnServiceCleanupTaskTicket? = null

    fun canPublishSuccess(): Boolean = lock.withLock { retirementReason == null }

    /**
     * Acquires a permit that may be transferred to accepted asynchronous work. Retirement rejects
     * every later acquisition and cancels every still-reserved lease before task admission.
     */
    fun acquireOperationLease(): AndroidVpnServiceDurableOperationLease? = lock.withLock {
        if (retirementReason != null) {
            null
        } else {
            check(nextOperationLeaseID != Long.MAX_VALUE) {
                "durable operation lease identity is exhausted"
            }
            nextOperationLeaseID += 1
            AndroidVpnServiceDurableOperationLease(
                leaseID = nextOperationLeaseID,
                tryStartOperation = ::tryStartOperationLease,
                cancelReservedOperation = ::cancelReservedOperationLease,
                releaseOperation = ::releaseOperationLease,
            ).also { lease -> operationLeases[nextOperationLeaseID] = lease }
        }
    }

    /** Runs [action] outside the lifecycle lock while cleanup retains an operation lease. */
    fun runIfActive(action: () -> Unit): Boolean {
        val lease = acquireOperationLease() ?: return false
        if (!lease.tryStart()) return false
        return try {
            action()
            true
        } finally {
            lease.close()
        }
    }

    /** Closes ingress before replacement publication without admitting cleanup prematurely. */
    fun fenceIngress(reason: String): Boolean {
        val canonicalReason = canonicalRetirementReason(reason)
        return lock.withLock {
            if (retirementReason != null) {
                false
            } else {
                retirementReason = canonicalReason
                cancelReservedOperationLeasesLocked()
                true
            }
        }
    }

    /**
     * Admits exactly once. Repeated retirement neither changes the reason nor becomes a retry
     * trigger; all safe continuation is owned by RetryAfter/AwaitSignal under the original ticket.
     */
    fun retire(reason: String): Boolean {
        val canonicalReason = canonicalRetirementReason(reason)
        val decision = lock.withLock {
            val firstRetirement = retirementReason == null
            if (firstRetirement) {
                retirementReason = canonicalReason
                cancelReservedOperationLeasesLocked()
            }
            val admit = !cleanupAdmissionStarted
            if (admit) {
                cleanupAdmissionStarted = true
                physicalAbandonState = AndroidVpnServicePhysicalAbandonState.Pending
                retirementPhase = AndroidVpnServiceDurableRetirementPhase.AwaitOperationLeases
            }
            RetirementDecision(firstRetirement = firstRetirement, admit = admit)
        }
        if (decision.admit) admitRetirementCleanup()
        return decision.firstRetirement
    }

    fun snapshot(): AndroidVpnServiceDurableLifecycleSnapshot = lock.withLock {
        AndroidVpnServiceDurableLifecycleSnapshot(
            active = retirementReason == null,
            retirementReason = retirementReason,
            physicalAbandonState = physicalAbandonState,
            retirementPhase = retirementPhase,
            cleanupTicket = cleanupTicket,
        )
    }

    private fun admitRetirementCleanup() {
        val key = cleanupKey().also { exact ->
            require(exact.processEpoch == cleanupOwner.processEpoch) {
                "durable retirement key crossed its cleanup process owner"
            }
        }
        lock.withLock {
            check(admittedCleanupKey == null) { "durable cleanup key was already frozen" }
            admittedCleanupKey = key
        }
        val admission = cleanupOwner.admitDurable(
            key = key,
            startTimeoutMs = policy.startTimeoutMs,
            totalTimeoutMs = policy.totalTimeoutMs,
            executeAttempt = ::executeRetirementAttempt,
            terminalObserver = ::observeCleanupTerminal,
        )
        lock.withLock {
            when (admission) {
                is AndroidVpnServiceCleanupAdmission.Accepted -> {
                    freezeCleanupTicketLocked(admission.ticket)
                    if (physicalAbandonState == AndroidVpnServicePhysicalAbandonState.Pending) {
                        physicalAbandonState = AndroidVpnServicePhysicalAbandonState.Accepted
                    }
                }
                is AndroidVpnServiceCleanupAdmission.Coalesced -> {
                    freezeCleanupTicketLocked(admission.owner)
                    if (physicalAbandonState == AndroidVpnServicePhysicalAbandonState.Pending) {
                        physicalAbandonState = AndroidVpnServicePhysicalAbandonState.Accepted
                    }
                }
                is AndroidVpnServiceCleanupAdmission.Rejected -> {
                    freezeCleanupTicketLocked(admission.terminal.ticket)
                    physicalAbandonState = AndroidVpnServicePhysicalAbandonState.Failed
                }
            }
        }
    }

    private fun executeRetirementAttempt(
        context: AndroidVpnServiceCleanupAttemptContext,
    ): AndroidVpnServiceCleanupAttemptResult {
        val phase = lock.withLock {
            val exactKey = checkNotNull(admittedCleanupKey) {
                "durable cleanup attempt ran before its key was frozen"
            }
            check(context.key == exactKey) { "durable cleanup attempt crossed its exact key" }
            freezeCleanupTicketLocked(context.ticket)
            if (!context.permit.canContinue()) {
                return AndroidVpnServiceCleanupAttemptResult.FailedPermanent(
                    detail = "durable cleanup attempt lost its owner permit",
                    requiresProcessRestart = true,
                )
            }
            physicalAbandonState = AndroidVpnServicePhysicalAbandonState.Running
            val current = checkNotNull(retirementPhase) {
                "durable cleanup attempt lost its retirement phase"
            }
            if (operationLeases.isNotEmpty()) {
                retirementPhase = AndroidVpnServiceDurableRetirementPhase.AwaitOperationLeases
                return AndroidVpnServiceCleanupAttemptResult.AwaitSignal(
                    AndroidVpnServiceCleanupSignal.OperationLeasesQuiescent,
                )
            }
            if (current == AndroidVpnServiceDurableRetirementPhase.AwaitOperationLeases) {
                retirementPhase = AndroidVpnServiceDurableRetirementPhase.RevokeLogicalAuthority
                AndroidVpnServiceDurableRetirementPhase.RevokeLogicalAuthority
            } else {
                current
            }
        }

        return when (phase) {
            AndroidVpnServiceDurableRetirementPhase.AwaitOperationLeases ->
                error("quiescent durable cleanup retained its await phase")
            AndroidVpnServiceDurableRetirementPhase.RevokeLogicalAuthority ->
                executeRequiredPhase(context, phase, "revoke durable Service authority") {
                    revokeLogicalAuthority(requireRetirementReason())
                }
            AndroidVpnServiceDurableRetirementPhase.PoisonRuntime ->
                executeRequiredPhase(context, phase, "poison durable native runtime") {
                    poisonRuntime(requireRetirementReason())
                }
            AndroidVpnServiceDurableRetirementPhase.ShutdownCommandExecutor ->
                executeRequiredPhase(context, phase, "shutdown durable command executor") {
                    shutdownCommandExecutor()
                }
            AndroidVpnServiceDurableRetirementPhase.PhysicalAbandon ->
                executeRequiredPhase(context, phase, "physically abandon durable resources") {
                    physicalAbandon()
                }
            AndroidVpnServiceDurableRetirementPhase.ConfirmOwnerFreeCheckpoint ->
                executeCheckpointPhase(context)
            AndroidVpnServiceDurableRetirementPhase.Completed ->
                AndroidVpnServiceCleanupAttemptResult.Completed
        }
    }

    private fun executeRequiredPhase(
        context: AndroidVpnServiceCleanupAttemptContext,
        phase: AndroidVpnServiceDurableRetirementPhase,
        name: String,
        action: () -> Unit,
    ): AndroidVpnServiceCleanupAttemptResult {
        val failure = try {
            action()
            null
        } catch (caught: Throwable) {
            caught
        }
        if (failure != null) return retryOrFailPhase(context, phase, name, failure)
        if (!context.permit.canContinue()) {
            return AndroidVpnServiceCleanupAttemptResult.FailedPermanent(
                detail = "$name completed after its owner permit expired",
                requiresProcessRestart = true,
            )
        }
        val next = nextPhase(phase)
        val advanced = lock.withLock {
            if (cleanupTicket != context.ticket || retirementPhase != phase) {
                false
            } else {
                retirementPhase = next
                phaseAttemptCount = 0
                true
            }
        }
        if (!advanced) {
            return AndroidVpnServiceCleanupAttemptResult.FailedPermanent(
                detail = "$name lost its exact phase fence",
                requiresProcessRestart = true,
            )
        }
        return if (next == AndroidVpnServiceDurableRetirementPhase.Completed) {
            AndroidVpnServiceCleanupAttemptResult.Completed
        } else {
            AndroidVpnServiceCleanupAttemptResult.RetryAfter(
                delayMs = 0L,
                detail = "$name completed; continue exact durable retirement",
            )
        }
    }

    private fun executeCheckpointPhase(
        context: AndroidVpnServiceCleanupAttemptContext,
    ): AndroidVpnServiceCleanupAttemptResult = when (val attempt = confirmOwnerFreeCheckpoint()) {
        AndroidVpnServiceDurableCheckpointAttempt.Completed ->
            executeRequiredPhase(
                context = context,
                phase = AndroidVpnServiceDurableRetirementPhase.ConfirmOwnerFreeCheckpoint,
                name = "confirm durable owner-free checkpoint",
                action = {},
            )
        is AndroidVpnServiceDurableCheckpointAttempt.RetryableFailure -> {
            reportFailureSafely("durable owner-free checkpoint remains retryable", attempt.failure)
            AndroidVpnServiceCleanupAttemptResult.RetryAfter(
                delayMs = policy.retryDelayMs,
                detail = "durable owner-free checkpoint remains retryable",
            )
        }
        is AndroidVpnServiceDurableCheckpointAttempt.FailedPermanent ->
            AndroidVpnServiceCleanupAttemptResult.FailedPermanent(
                detail = "durable owner-free checkpoint exhausted its bounded attempts",
                failure = attempt.failure,
                requiresProcessRestart = true,
            )
    }

    private fun retryOrFailPhase(
        context: AndroidVpnServiceCleanupAttemptContext,
        phase: AndroidVpnServiceDurableRetirementPhase,
        name: String,
        failure: Throwable,
    ): AndroidVpnServiceCleanupAttemptResult {
        val requiresImmediateRestart = runCatching {
            phaseFailureRequiresProcessRestart(phase, failure)
        }.getOrDefault(true)
        if (requiresImmediateRestart) {
            reportFailureSafely("$name failed with outcome uncertainty", failure)
            return AndroidVpnServiceCleanupAttemptResult.FailedPermanent(
                detail = "$name requires process replacement",
                failure = failure,
                requiresProcessRestart = true,
            )
        }
        val attemptCount = lock.withLock {
            if (cleanupTicket != context.ticket || retirementPhase != phase) {
                return AndroidVpnServiceCleanupAttemptResult.FailedPermanent(
                    detail = "$name failure lost its exact phase fence",
                    failure = failure,
                    requiresProcessRestart = true,
                )
            }
            check(phaseAttemptCount < Int.MAX_VALUE) {
                "durable retirement phase attempt count exhausted"
            }
            phaseAttemptCount += 1
            phaseAttemptCount
        }
        reportFailureSafely("$name attempt $attemptCount failed", failure)
        return if (attemptCount < policy.maxPhaseAttempts) {
            AndroidVpnServiceCleanupAttemptResult.RetryAfter(
                delayMs = policy.retryDelayMs,
                detail = "$name remains retryable",
            )
        } else {
            AndroidVpnServiceCleanupAttemptResult.FailedPermanent(
                detail = "$name exhausted its bounded attempts",
                failure = failure,
                requiresProcessRestart = true,
            )
        }
    }

    private fun observeCleanupTerminal(terminal: AndroidVpnServiceCleanupTerminal) {
        val accepted = lock.withLock {
            val keyMatches = admittedCleanupKey == null || admittedCleanupKey == terminal.key
            val ticketMatches = cleanupTicket == null || cleanupTicket == terminal.ticket
            if (!keyMatches || !ticketMatches) {
                false
            } else {
                freezeCleanupTicketLocked(terminal.ticket)
                if (terminal.kind == AndroidVpnServiceCleanupTerminalKind.Succeeded) {
                    retirementPhase = AndroidVpnServiceDurableRetirementPhase.Completed
                    physicalAbandonState = AndroidVpnServicePhysicalAbandonState.Succeeded
                } else {
                    physicalAbandonState = AndroidVpnServicePhysicalAbandonState.Failed
                }
                true
            }
        }
        if (!accepted) return
        if (terminal.kind != AndroidVpnServiceCleanupTerminalKind.Succeeded) {
            reportFailureSafely(
                "durable retirement cleanup terminated as ${terminal.kind}",
                null,
            )
        }
        try {
            terminalObserver(terminal)
        } catch (_: Throwable) {
            // The process owner and lifecycle snapshot remain authoritative.
        }
    }

    private fun nextPhase(
        phase: AndroidVpnServiceDurableRetirementPhase,
    ): AndroidVpnServiceDurableRetirementPhase = when (phase) {
        AndroidVpnServiceDurableRetirementPhase.AwaitOperationLeases ->
            AndroidVpnServiceDurableRetirementPhase.RevokeLogicalAuthority
        AndroidVpnServiceDurableRetirementPhase.RevokeLogicalAuthority ->
            AndroidVpnServiceDurableRetirementPhase.PoisonRuntime
        AndroidVpnServiceDurableRetirementPhase.PoisonRuntime ->
            AndroidVpnServiceDurableRetirementPhase.ShutdownCommandExecutor
        AndroidVpnServiceDurableRetirementPhase.ShutdownCommandExecutor ->
            AndroidVpnServiceDurableRetirementPhase.PhysicalAbandon
        AndroidVpnServiceDurableRetirementPhase.PhysicalAbandon ->
            AndroidVpnServiceDurableRetirementPhase.ConfirmOwnerFreeCheckpoint
        AndroidVpnServiceDurableRetirementPhase.ConfirmOwnerFreeCheckpoint ->
            AndroidVpnServiceDurableRetirementPhase.Completed
        AndroidVpnServiceDurableRetirementPhase.Completed ->
            AndroidVpnServiceDurableRetirementPhase.Completed
    }

    private fun canonicalRetirementReason(reason: String): String = reason.trim().also {
        require(it.isNotEmpty()) { "durable Service retirement reason is required" }
    }

    private fun requireRetirementReason(): String = lock.withLock {
        checkNotNull(retirementReason) { "retirement cleanup lost its reason" }
    }

    private fun freezeCleanupTicketLocked(ticket: AndroidVpnServiceCleanupTaskTicket) {
        cleanupTicket?.let { existing ->
            check(existing == ticket) { "durable cleanup ticket was replaced" }
        }
        cleanupTicket = ticket
    }

    private fun tryStartOperationLease(leaseID: Long): Boolean {
        var signalTicket: AndroidVpnServiceCleanupTaskTicket? = null
        val started = lock.withLock {
            val lease = operationLeases[leaseID] ?: return@withLock false
            if (retirementReason != null) {
                if (releaseOperationLeaseLocked(leaseID, lease)) {
                    signalTicket = signalTicketIfQuiescentLocked()
                }
                false
            } else {
                lease.markRunningByOwner()
            }
        }
        signalOperationQuiescence(signalTicket)
        return started
    }

    private fun cancelReservedOperationLease(leaseID: Long): Boolean {
        var signalTicket: AndroidVpnServiceCleanupTaskTicket? = null
        val cancelled = lock.withLock {
            val lease = operationLeases[leaseID] ?: return@withLock false
            if (lease.state != AndroidVpnServiceDurableOperationLeaseState.Reserved) {
                false
            } else {
                releaseOperationLeaseLocked(leaseID, lease).also { released ->
                    if (released) signalTicket = signalTicketIfQuiescentLocked()
                }
            }
        }
        signalOperationQuiescence(signalTicket)
        return cancelled
    }

    private fun releaseOperationLease(leaseID: Long) {
        val signalTicket = lock.withLock {
            val lease = operationLeases[leaseID] ?: return@withLock null
            if (releaseOperationLeaseLocked(leaseID, lease)) {
                signalTicketIfQuiescentLocked()
            } else {
                null
            }
        }
        signalOperationQuiescence(signalTicket)
    }

    private fun releaseOperationLeaseLocked(
        leaseID: Long,
        lease: AndroidVpnServiceDurableOperationLease,
    ): Boolean {
        if (!lease.markReleasedByOwner()) return false
        check(operationLeases.remove(leaseID) === lease) {
            "durable operation lease owner changed during release"
        }
        return true
    }

    private fun cancelReservedOperationLeasesLocked() {
        val iterator = operationLeases.iterator()
        while (iterator.hasNext()) {
            val (_, lease) = iterator.next()
            if (lease.state == AndroidVpnServiceDurableOperationLeaseState.Reserved) {
                check(lease.markReleasedByOwner()) {
                    "reserved durable operation lease could not be cancelled"
                }
                iterator.remove()
            }
        }
    }

    /** Caller must signal this ticket only after releasing [lock]. */
    private fun signalTicketIfQuiescentLocked(): AndroidVpnServiceCleanupTaskTicket? =
        if (
            operationLeases.isEmpty() &&
            retirementReason != null &&
            physicalAbandonState !in setOf(
                AndroidVpnServicePhysicalAbandonState.Succeeded,
                AndroidVpnServicePhysicalAbandonState.Failed,
            )
        ) {
            cleanupTicket
        } else {
            null
        }

    private fun signalOperationQuiescence(ticket: AndroidVpnServiceCleanupTaskTicket?) {
        if (ticket == null) return
        cleanupOwner.signal(
            ticket,
            AndroidVpnServiceCleanupSignal.OperationLeasesQuiescent,
        )
    }

    /** Failure observation must never become a second cleanup failure. */
    private fun reportFailureSafely(message: String, failure: Throwable?) {
        try {
            reportFailure(message, failure)
        } catch (_: Throwable) {
            // The lifecycle state is authoritative; reporting is deliberately best effort.
        }
    }

    private data class RetirementDecision(
        val firstRetirement: Boolean,
        val admit: Boolean,
    )
}

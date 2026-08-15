package app.netpilot.android

/** One process-local recovery session admitted by an exact durable Service generation. */
internal data class AndroidVpnServiceDurableRecoveryStartSessionSnapshot(
    val serviceStartGeneration: Long,
    val latestStartId: Int,
)

internal class AndroidVpnServiceDurableRecoveryStartSession internal constructor(
    val serviceStartGeneration: Long,
    val initialStartId: Int,
    private val ownerIdentity: Any,
) {
    init {
        require(serviceStartGeneration > 0) {
            "durable recovery Service generation must be positive"
        }
        require(initialStartId > 0) { "durable recovery start ID must be positive" }
    }

    internal fun belongsTo(identity: Any): Boolean = ownerIdentity === identity
}

/** Result of joining a recovery callback to the current Service-owned recovery session. */
internal sealed interface AndroidVpnServiceDurableRecoveryStartAdmission {
    val session: AndroidVpnServiceDurableRecoveryStartSession

    data class Started(
        override val session: AndroidVpnServiceDurableRecoveryStartSession,
    ) : AndroidVpnServiceDurableRecoveryStartAdmission

    data class Joined(
        override val session: AndroidVpnServiceDurableRecoveryStartSession,
    ) : AndroidVpnServiceDurableRecoveryStartAdmission
}

internal enum class AndroidVpnServiceDurableRecoveryContinuationPhase {
    PreAttach,
    Standby,
}

internal enum class AndroidVpnServiceDurableRecoveryContinuationState {
    Unscheduled,
    ActorPending,
    Running,
    HandlerPending,
}

internal sealed interface AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement {
    data class Covered(val acknowledgedCount: Int) :
        AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement

    data class Pending(
        val acknowledgedCount: Int,
        val pendingCount: Int,
    ) : AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement

    data object AwaitingFirstActorBegin :
        AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement

    data object Stale : AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement
}

/** Unforgeable capability for one actor-queued continuation. */
internal class AndroidVpnServiceDurableRecoveryActorToken internal constructor(
    val serviceStartGeneration: Long,
    val continuationSequence: Long,
    val phase: AndroidVpnServiceDurableRecoveryContinuationPhase,
    private val ownerIdentity: Any,
) {
    internal fun belongsTo(identity: Any): Boolean = ownerIdentity === identity
}

/** Unforgeable capability for one Handler-delayed continuation. */
internal class AndroidVpnServiceDurableRecoveryHandlerToken internal constructor(
    val serviceStartGeneration: Long,
    val continuationSequence: Long,
    val phase: AndroidVpnServiceDurableRecoveryContinuationPhase,
    private val ownerIdentity: Any,
) {
    internal fun belongsTo(identity: Any): Boolean = ownerIdentity === identity
}

/** Exact running lease; only this lease may defer, advance, or settle its continuation. */
internal class AndroidVpnServiceDurableRecoveryRunningLease internal constructor(
    val serviceStartGeneration: Long,
    val continuationSequence: Long,
    val phase: AndroidVpnServiceDurableRecoveryContinuationPhase,
    private val ownerIdentity: Any,
) {
    internal fun belongsTo(identity: Any): Boolean = ownerIdentity === identity
}

internal data class AndroidVpnServiceDurableRecoverySessionSnapshot(
    val serviceStartGeneration: Long?,
    val latestStartId: Int?,
    val continuationSequence: Long,
    val continuationState: AndroidVpnServiceDurableRecoveryContinuationState?,
    val continuationPhase: AndroidVpnServiceDurableRecoveryContinuationPhase?,
    val progressEstablished: Boolean,
    val pendingTakeoverRequestCount: Int,
)

/**
 * Coalesces repeated recovery callbacks and owns their single continuation slot.
 *
 * A real dispatch fences the complete recovery session. A repeated recovery callback advances only
 * the framework start ID and takeover-request set; it cannot enqueue another recovery scan. Every
 * asynchronous Handler/actor hop carries an identity-bound token, which prevents old callbacks
 * from occupying a newer slot or replaying the two-phase recovery.
 */
internal class AndroidVpnServiceDurableRecoveryStartOwner(
    private val generationFence: AndroidVpnServiceDurableStartGenerationFence,
) {
    private sealed interface ContinuationSlot {
        val phase: AndroidVpnServiceDurableRecoveryContinuationPhase
        val sequence: Long

        class ActorPending(
            val token: AndroidVpnServiceDurableRecoveryActorToken,
        ) : ContinuationSlot {
            override val phase = token.phase
            override val sequence = token.continuationSequence
        }

        class Running(
            val lease: AndroidVpnServiceDurableRecoveryRunningLease,
        ) : ContinuationSlot {
            override val phase = lease.phase
            override val sequence = lease.continuationSequence
        }

        class HandlerPending(
            val token: AndroidVpnServiceDurableRecoveryHandlerToken,
        ) : ContinuationSlot {
            override val phase = token.phase
            override val sequence = token.continuationSequence
        }
    }

    private val identity = Any()
    private var current: AndroidVpnServiceDurableRecoveryStartSession? = null
    private var latestStartId: Int? = null
    private var continuation: ContinuationSlot? = null
    private var progressEstablished = false
    private val pendingTakeoverRequests = linkedSetOf<Long>()

    @Synchronized
    fun admitOrJoin(
        startId: Int,
        takeoverRequestGeneration: Long? = null,
    ): AndroidVpnServiceDurableRecoveryStartAdmission {
        require(startId > 0) { "durable recovery start ID must be positive" }
        require(takeoverRequestGeneration == null || takeoverRequestGeneration > 0) {
            "durable recovery takeover request generation must be positive"
        }
        val active = current
        if (active != null && generationFence.isCurrent(active.serviceStartGeneration)) {
            require(startId > checkNotNull(latestStartId)) {
                "joined durable recovery start ID must advance the framework sequence"
            }
            latestStartId = startId
            takeoverRequestGeneration?.let(pendingTakeoverRequests::add)
            return AndroidVpnServiceDurableRecoveryStartAdmission.Joined(active)
        }

        val session = AndroidVpnServiceDurableRecoveryStartSession(
            serviceStartGeneration = generationFence.admit(),
            initialStartId = startId,
            ownerIdentity = identity,
        )
        current = session
        latestStartId = startId
        continuation = null
        progressEstablished = false
        pendingTakeoverRequests.clear()
        takeoverRequestGeneration?.let(pendingTakeoverRequests::add)
        return AndroidVpnServiceDurableRecoveryStartAdmission.Started(session)
    }

    /** Unscheduled -> ActorPending(PreAttach). */
    @Synchronized
    fun reserveInitialActor(
        session: AndroidVpnServiceDurableRecoveryStartSession,
    ): AndroidVpnServiceDurableRecoveryActorToken? {
        if (!ownsCurrent(session) || continuation != null) return null
        return newActorToken(session, 1, AndroidVpnServiceDurableRecoveryContinuationPhase.PreAttach)
            .also { continuation = ContinuationSlot.ActorPending(it) }
    }

    /** Exact ActorPending -> Running. Duplicate or superseded actor tasks are stale. */
    @Synchronized
    fun beginActor(
        token: AndroidVpnServiceDurableRecoveryActorToken,
    ): AndroidVpnServiceDurableRecoveryRunningLease? {
        val session = current ?: return null
        val pending = continuation as? ContinuationSlot.ActorPending ?: return null
        if (
            !ownsCurrent(session) ||
            !token.belongsTo(identity) ||
            pending.token !== token ||
            token.serviceStartGeneration != session.serviceStartGeneration
        ) {
            return null
        }
        val lease = AndroidVpnServiceDurableRecoveryRunningLease(
            serviceStartGeneration = token.serviceStartGeneration,
            continuationSequence = token.continuationSequence,
            phase = token.phase,
            ownerIdentity = identity,
        )
        continuation = ContinuationSlot.Running(lease)
        progressEstablished = true
        return lease
    }

    /**
     * Acknowledges every exact request whose Service callback has reached this session.
     * The callback runs under the owner lock to linearize it against invalidate/supersede.
     */
    @Synchronized
    fun acknowledgeRunning(
        lease: AndroidVpnServiceDurableRecoveryRunningLease,
        acknowledge: (Long) -> AndroidDurableRecoveryForegroundTakeoverAcknowledgement,
    ): AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement {
        if (!ownsRunning(lease)) {
            return AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Stale
        }
        return acknowledgePending(acknowledge)
    }

    /** Joined callbacks never schedule work; they only acknowledge established progress. */
    @Synchronized
    fun acknowledgeJoined(
        session: AndroidVpnServiceDurableRecoveryStartSession,
        acknowledge: (Long) -> AndroidDurableRecoveryForegroundTakeoverAcknowledgement,
    ): AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement {
        if (!ownsCurrent(session) || continuation == null) {
            return AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Stale
        }
        if (!progressEstablished) {
            return AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.AwaitingFirstActorBegin
        }
        return acknowledgePending(acknowledge)
    }

    /** Exact Running -> HandlerPending(next phase). */
    @Synchronized
    fun deferToHandler(
        lease: AndroidVpnServiceDurableRecoveryRunningLease,
        nextPhase: AndroidVpnServiceDurableRecoveryContinuationPhase,
    ): AndroidVpnServiceDurableRecoveryHandlerToken? {
        val session = current ?: return null
        if (!ownsRunning(lease)) return null
        val nextSequence = nextSequence(lease.continuationSequence)
        return AndroidVpnServiceDurableRecoveryHandlerToken(
            serviceStartGeneration = session.serviceStartGeneration,
            continuationSequence = nextSequence,
            phase = nextPhase,
            ownerIdentity = identity,
        ).also { continuation = ContinuationSlot.HandlerPending(it) }
    }

    /** Exact Running -> Running(next phase) for a synchronous actor-only phase transition. */
    @Synchronized
    fun continueRunning(
        lease: AndroidVpnServiceDurableRecoveryRunningLease,
        nextPhase: AndroidVpnServiceDurableRecoveryContinuationPhase,
    ): AndroidVpnServiceDurableRecoveryRunningLease? {
        val session = current ?: return null
        if (!ownsRunning(lease)) return null
        return AndroidVpnServiceDurableRecoveryRunningLease(
            serviceStartGeneration = session.serviceStartGeneration,
            continuationSequence = nextSequence(lease.continuationSequence),
            phase = nextPhase,
            ownerIdentity = identity,
        ).also { continuation = ContinuationSlot.Running(it) }
    }

    /** Exact HandlerPending -> ActorPending. A Handler token promotes at most once. */
    @Synchronized
    fun promoteHandler(
        token: AndroidVpnServiceDurableRecoveryHandlerToken,
    ): AndroidVpnServiceDurableRecoveryActorToken? {
        val session = current ?: return null
        val pending = continuation as? ContinuationSlot.HandlerPending ?: return null
        if (
            !ownsCurrent(session) ||
            !token.belongsTo(identity) ||
            pending.token !== token ||
            token.serviceStartGeneration != session.serviceStartGeneration
        ) {
            return null
        }
        return newActorToken(
            session,
            token.continuationSequence,
            token.phase,
        ).also { continuation = ContinuationSlot.ActorPending(it) }
    }

    /** Scheduling rejection terminalizes only the exact pending continuation. */
    @Synchronized
    fun abortPending(token: AndroidVpnServiceDurableRecoveryActorToken): Int? {
        val pending = continuation as? ContinuationSlot.ActorPending ?: return null
        if (pending.token !== token || !token.belongsTo(identity)) return null
        return settleCurrent()
    }

    /** Scheduling rejection terminalizes only the exact pending continuation. */
    @Synchronized
    fun abortPending(token: AndroidVpnServiceDurableRecoveryHandlerToken): Int? {
        val pending = continuation as? ContinuationSlot.HandlerPending ?: return null
        if (pending.token !== token || !token.belongsTo(identity)) return null
        return settleCurrent()
    }

    /** Success/failure terminalizes only the exact running continuation. */
    @Synchronized
    fun settleRunning(lease: AndroidVpnServiceDurableRecoveryRunningLease): Int? {
        if (!ownsRunning(lease)) return null
        return settleCurrent()
    }

    /** Completes only a current session which has not reserved any continuation. */
    @Synchronized
    fun completeUnscheduled(session: AndroidVpnServiceDurableRecoveryStartSession): Int? {
        if (!ownsCurrent(session) || continuation != null) return null
        return settleCurrent()
    }

    /** Fences any recovery session before a non-recovery durable dispatch is handled. */
    @Synchronized
    fun supersedeForDispatch(): Long {
        val generation = generationFence.admit()
        clearCurrent()
        return generation
    }

    /** Invalidates every callback during Service replacement, destruction, or retirement. */
    @Synchronized
    fun invalidate() {
        generationFence.invalidate()
        clearCurrent()
    }

    @Synchronized
    fun isCurrent(session: AndroidVpnServiceDurableRecoveryStartSession): Boolean =
        ownsCurrent(session)

    @Synchronized
    fun isRunning(lease: AndroidVpnServiceDurableRecoveryRunningLease): Boolean =
        ownsRunning(lease)

    /** Returns one exact immutable view while [session] remains current. */
    @Synchronized
    fun snapshot(
        session: AndroidVpnServiceDurableRecoveryStartSession,
    ): AndroidVpnServiceDurableRecoveryStartSessionSnapshot? {
        if (!ownsCurrent(session)) return null
        return AndroidVpnServiceDurableRecoveryStartSessionSnapshot(
            serviceStartGeneration = session.serviceStartGeneration,
            latestStartId = checkNotNull(latestStartId),
        )
    }

    @Synchronized
    fun snapshot(): AndroidVpnServiceDurableRecoverySessionSnapshot {
        val slot = continuation
        return AndroidVpnServiceDurableRecoverySessionSnapshot(
            serviceStartGeneration = current?.serviceStartGeneration,
            latestStartId = latestStartId,
            continuationSequence = slot?.sequence ?: 0,
            continuationState = when (slot) {
                null -> if (current == null) null else {
                    AndroidVpnServiceDurableRecoveryContinuationState.Unscheduled
                }
                is ContinuationSlot.ActorPending ->
                    AndroidVpnServiceDurableRecoveryContinuationState.ActorPending
                is ContinuationSlot.Running ->
                    AndroidVpnServiceDurableRecoveryContinuationState.Running
                is ContinuationSlot.HandlerPending ->
                    AndroidVpnServiceDurableRecoveryContinuationState.HandlerPending
            },
            continuationPhase = slot?.phase,
            progressEstablished = progressEstablished,
            pendingTakeoverRequestCount = pendingTakeoverRequests.size,
        )
    }

    private fun acknowledgePending(
        acknowledge: (Long) -> AndroidDurableRecoveryForegroundTakeoverAcknowledgement,
    ): AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement {
        val target = pendingTakeoverRequests.maxOrNull()
            ?: return AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Covered(0)
        val pendingBefore = pendingTakeoverRequests.size
        val result = acknowledge(target)
        when (result) {
            is AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Covered -> {
                check(result.acknowledgedThroughGeneration >= target) {
                    "foreground takeover coverage did not reach its requested generation"
                }
                pendingTakeoverRequests.removeAll { requestGeneration ->
                    requestGeneration <= result.acknowledgedThroughGeneration
                }
            }
            is AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Unknown -> Unit
        }
        val acknowledged = pendingBefore - pendingTakeoverRequests.size
        return if (pendingTakeoverRequests.isEmpty()) {
            AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Covered(
                acknowledgedCount = acknowledged,
            )
        } else {
            AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Pending(
                acknowledgedCount = acknowledged,
                pendingCount = pendingTakeoverRequests.size,
            )
        }
    }

    private fun ownsCurrent(session: AndroidVpnServiceDurableRecoveryStartSession): Boolean =
        session.belongsTo(identity) &&
            current === session &&
            generationFence.isCurrent(session.serviceStartGeneration)

    private fun ownsRunning(lease: AndroidVpnServiceDurableRecoveryRunningLease): Boolean {
        val session = current ?: return false
        val running = continuation as? ContinuationSlot.Running ?: return false
        return ownsCurrent(session) &&
            lease.belongsTo(identity) &&
            running.lease === lease &&
            lease.serviceStartGeneration == session.serviceStartGeneration
    }

    private fun settleCurrent(): Int? {
        val session = current ?: return null
        if (!ownsCurrent(session)) return null
        val startId = checkNotNull(latestStartId)
        clearCurrent()
        return startId
    }

    private fun clearCurrent() {
        current = null
        latestStartId = null
        continuation = null
        progressEstablished = false
        pendingTakeoverRequests.clear()
    }

    private fun newActorToken(
        session: AndroidVpnServiceDurableRecoveryStartSession,
        sequence: Long,
        phase: AndroidVpnServiceDurableRecoveryContinuationPhase,
    ) = AndroidVpnServiceDurableRecoveryActorToken(
        serviceStartGeneration = session.serviceStartGeneration,
        continuationSequence = sequence,
        phase = phase,
        ownerIdentity = identity,
    )

    private fun nextSequence(current: Long): Long {
        check(current < Long.MAX_VALUE) { "durable recovery continuation sequence exhausted" }
        return current + 1
    }
}

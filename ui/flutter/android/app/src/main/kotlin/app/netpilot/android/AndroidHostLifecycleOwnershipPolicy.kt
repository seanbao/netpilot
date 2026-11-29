package app.netpilot.android

import kotlin.math.max

/** Incoming lifecycle command before it becomes the sole durable execution owner. */
internal data class AndroidHostLifecycleIntent(
    val commandRef: AndroidHostCommandRef,
    val canonicalPayload: String,
    val expectedTunnel: AndroidTunnelSessionCursor?,
)

/** Exact tunnel/artifact view read in the same transaction as lifecycle ownership. */
internal data class AndroidHostLifecycleNativeOwner(
    val cursor: AndroidTunnelSessionCursor,
    val artifact: AndroidHostCommandEffectArtifact,
)

internal data class AndroidHostLifecycleTunnelSnapshot(
    val cursor: AndroidTunnelSessionCursor?,
    val phase: AndroidTunnelSessionPhase?,
    /** Exact possible owners projected from AndroidTunnelArtifactLifecycle, never inferred by phase. */
    val nativeOwners: Set<AndroidHostLifecycleNativeOwner>,
    /** Desired session is live in Host state, but its exact native request is durably Ready. */
    val nativeDispatchPending: Boolean = false,
)

/** One executing command plus its retained ordinal effect history. */
internal data class AndroidHostLifecycleOwner(
    val command: AndroidHostCommandRecord,
    val effects: List<AndroidHostCommandEffect>,
)

internal enum class AndroidHostLifecycleWaitReason(val wireValue: String) {
    ActiveNativeClaim("active_native_claim"),
    UnknownNativeOutcome("unknown_native_outcome"),
}

/**
 * Durable non-owner Stop reservation. It survives process death while the native owner converges.
 * The command itself remains Reserved and cannot be mistaken for a second execution owner.
 */
internal data class AndroidHostLifecycleReservedStop(
    val command: AndroidHostCommandRecord,
    val blockingOwnerRef: AndroidHostCommandRef,
    val blockingEffectID: String,
    val cleanupTargetAtReservation: AndroidTunnelSessionCursor,
    val reason: AndroidHostLifecycleWaitReason,
)

/** Exactly one execution owner and at most one reserved Stop waiter. */
internal data class AndroidHostLifecycleOwnershipSnapshot(
    val executionOwner: AndroidHostLifecycleOwner?,
    val reservedStop: AndroidHostLifecycleReservedStop?,
) {
    fun blockedNativeStartCursor(): AndroidTunnelSessionCursor? {
        val waiter = reservedStop ?: return null
        val owner = executionOwner ?: return null
        if (owner.command.ref != waiter.blockingOwnerRef ||
            owner.command.ref.operation != AndroidHostCommandOperation.StartTunnel) return null
        return owner.effects.singleOrNull {
            it.effectID == waiter.blockingEffectID &&
                it.kind == AndroidHostCommandEffectKind.StartNativeTunnel && !it.state.terminal
        }?.desiredSession?.takeIf { it == waiter.cleanupTargetAtReservation }
    }
}

internal enum class AndroidHostLifecycleCancellationMode {
    UnclaimedReady,
    FencedPureOrCorrelatedEffect,
}

/** Store instruction for an atomic Cancelled transition; late worker proof must then fail closed. */
internal data class AndroidHostLifecycleEffectCancellation(
    val effect: AndroidHostCommandEffect,
    val mode: AndroidHostLifecycleCancellationMode,
    val rejectLateProof: Boolean = true,
)

/** Session generation written with cancellation of permission/Core/notification work. */
internal data class AndroidHostLifecycleLateResultFence(
    val supersededCursor: AndroidTunnelSessionCursor,
    val stoppedCursor: AndroidTunnelSessionCursor,
)

internal sealed interface AndroidHostLifecycleOwnershipPlan {
    data class Acquire(
        val incoming: AndroidHostLifecycleIntent,
        val firstEffectOrdinal: Long,
    ) : AndroidHostLifecycleOwnershipPlan

    data class ResumeExecution(
        val owner: AndroidHostLifecycleOwner,
    ) : AndroidHostLifecycleOwnershipPlan

    /** Existing owner may only settle/reconcile this blocker; it may not enqueue another effect. */
    data class ResumeForReservedStopConvergence(
        val owner: AndroidHostLifecycleOwner,
        val waiter: AndroidHostLifecycleReservedStop,
        val blockingEffect: AndroidHostCommandEffect,
    ) : AndroidHostLifecycleOwnershipPlan

    /** Atomically insert the Reserved waiter while retaining the sole execution owner. */
    data class ReserveStop(
        val waiter: AndroidHostLifecycleReservedStop,
        val blockingOwner: AndroidHostLifecycleOwner,
        val blockingEffect: AndroidHostCommandEffect,
    ) : AndroidHostLifecycleOwnershipPlan

    data class WaitForNativeConvergence(
        val waiter: AndroidHostLifecycleReservedStop,
        val blockingOwner: AndroidHostLifecycleOwner,
        val blockingEffect: AndroidHostCommandEffect,
    ) : AndroidHostLifecycleOwnershipPlan

    /**
     * One Store transaction terminalizes the old owner, optionally cancels its safe effect,
     * promotes Stop to Running (or directly Committed), and inserts [firstStopEffect].
     */
    data class StopTakeover(
        val stopIntent: AndroidHostLifecycleIntent,
        val displacedOwner: AndroidHostLifecycleOwner,
        val reservedWaiter: AndroidHostLifecycleReservedStop?,
        val effectCancellation: AndroidHostLifecycleEffectCancellation?,
        val lateResultFence: AndroidHostLifecycleLateResultFence?,
        val firstStopEffect: AndroidHostCommandEffect?,
        val remainingCleanupOwners: List<AndroidHostLifecycleNativeOwner>,
        val stopStateAfterCommit: AndroidHostCommandState,
    ) : AndroidHostLifecycleOwnershipPlan

    data class Reject(
        val incoming: AndroidHostLifecycleIntent,
        val blockingOwner: AndroidHostLifecycleOwner,
        val reservedWaiter: AndroidHostLifecycleReservedStop?,
        val reason: String,
    ) : AndroidHostLifecycleOwnershipPlan
}

internal class AndroidHostLifecycleOwnershipException(message: String) : IllegalStateException(message)

/** Pure lifecycle owner/waiter admission and restricted Stop takeover policy. */
internal object AndroidHostLifecycleOwnershipPolicy {
    fun plan(
        incoming: AndroidHostLifecycleIntent,
        tunnel: AndroidHostLifecycleTunnelSnapshot,
        snapshot: AndroidHostLifecycleOwnershipSnapshot,
        nowUnixMs: Long,
    ): AndroidHostLifecycleOwnershipPlan {
        validateNow(nowUnixMs)
        validateIntentShape(incoming)
        validateTunnel(tunnel)
        validateSnapshot(snapshot, tunnel)

        val owner = snapshot.executionOwner
        val waiter = snapshot.reservedStop
        if (waiter != null) {
            if (sameIntent(waiter.command, incoming)) {
                return resumeReservedStop(tunnel, snapshot, nowUnixMs)
            }
            if (owner != null && sameIntent(owner.command, incoming)) {
                val blocker = blockingEffect(owner, waiter)
                if (blocker.state.terminal || blocker.state == AndroidHostCommandEffectState.Ready) {
                    return resumeReservedStop(tunnel, snapshot, nowUnixMs)
                }
                return AndroidHostLifecycleOwnershipPlan.ResumeForReservedStopConvergence(
                    owner,
                    waiter,
                    blocker,
                )
            }
            return AndroidHostLifecycleOwnershipPlan.Reject(
                incoming,
                requireNotNull(owner),
                waiter,
                "a durable Stop waiter blocks every new lifecycle command",
            )
        }

        if (owner == null) {
            requireCurrentBinding(incoming, tunnel)
            return AndroidHostLifecycleOwnershipPlan.Acquire(incoming, firstEffectOrdinal = 1)
        }
        if (sameIntent(owner.command, incoming)) {
            return AndroidHostLifecycleOwnershipPlan.ResumeExecution(owner)
        }
        requireCurrentBinding(incoming, tunnel)
        if (incoming.commandRef.operation != AndroidHostCommandOperation.StopTunnel) {
            return AndroidHostLifecycleOwnershipPlan.Reject(
                incoming,
                owner,
                null,
                "StartTunnel and ApplyTunnelPreferences cannot overtake a lifecycle owner",
            )
        }
        return planNewStop(incoming, tunnel, owner, nowUnixMs)
    }

    /** Called from the same transaction that settles/reconciles the waiter's native blocker. */
    fun resumeReservedStop(
        tunnel: AndroidHostLifecycleTunnelSnapshot,
        snapshot: AndroidHostLifecycleOwnershipSnapshot,
        nowUnixMs: Long,
    ): AndroidHostLifecycleOwnershipPlan {
        validateNow(nowUnixMs)
        validateTunnel(tunnel)
        validateSnapshot(snapshot, tunnel)
        val owner = snapshot.executionOwner
            ?: invariant("reserved Stop lost its execution owner")
        val waiter = snapshot.reservedStop
            ?: invariant("reserved Stop resume has no waiter")
        val blocker = blockingEffect(owner, waiter)
        if (
            blocker.state == AndroidHostCommandEffectState.Claimed ||
            blocker.state == AndroidHostCommandEffectState.Unknown
        ) {
            return AndroidHostLifecycleOwnershipPlan.WaitForNativeConvergence(
                waiter,
                owner,
                blocker,
            )
        }
        if (!blocker.state.terminal && blocker.state != AndroidHostCommandEffectState.Ready) {
            invariant("reserved Stop blocker has an unsupported state")
        }
        val stop = intent(waiter.command)
        val cancellation = if (blocker.state == AndroidHostCommandEffectState.Ready) {
            AndroidHostLifecycleEffectCancellation(
                blocker,
                AndroidHostLifecycleCancellationMode.UnclaimedReady,
            )
        } else {
            null
        }
        return takeover(stop, tunnel, owner, waiter, cancellation, nowUnixMs)
    }

    private fun planNewStop(
        stop: AndroidHostLifecycleIntent,
        tunnel: AndroidHostLifecycleTunnelSnapshot,
        owner: AndroidHostLifecycleOwner,
        nowUnixMs: Long,
    ): AndroidHostLifecycleOwnershipPlan {
        if (owner.command.ref.operation == AndroidHostCommandOperation.StopTunnel) {
            return AndroidHostLifecycleOwnershipPlan.Reject(
                stop,
                owner,
                null,
                "StopTunnel cannot overtake another StopTunnel",
            )
        }
        if (!ownerBindsCursor(owner, tunnel.cursor)) {
            invariant("lifecycle owner does not bind the current tunnel cursor")
        }
        val blocking = owner.effects.singleOrNull { !it.state.terminal }
        if (blocking == null) return takeover(stop, tunnel, owner, null, null, nowUnixMs)

        if (blocking.state == AndroidHostCommandEffectState.Ready) {
            return takeover(
                stop,
                tunnel,
                owner,
                null,
                AndroidHostLifecycleEffectCancellation(
                    blocking,
                    AndroidHostLifecycleCancellationMode.UnclaimedReady,
                ),
                nowUnixMs,
            )
        }
        if (blocking.state !in setOf(
                AndroidHostCommandEffectState.Claimed,
                AndroidHostCommandEffectState.Unknown,
            )
        ) {
            invariant("non-terminal lifecycle effect has an unsupported state")
        }
        if (blocking.kind !in NATIVE_SIDE_EFFECTS) {
            return takeover(
                stop,
                tunnel,
                owner,
                null,
                AndroidHostLifecycleEffectCancellation(
                    blocking,
                    AndroidHostLifecycleCancellationMode.FencedPureOrCorrelatedEffect,
                ),
                nowUnixMs,
            )
        }

        val target = tunnel.cursor ?: invariant("native blocker has no tunnel cursor")
        val reason = if (blocking.state == AndroidHostCommandEffectState.Claimed) {
            AndroidHostLifecycleWaitReason.ActiveNativeClaim
        } else {
            AndroidHostLifecycleWaitReason.UnknownNativeOutcome
        }
        val waiter = AndroidHostLifecycleReservedStop(
            command = reservedStopRecord(stop, target, nowUnixMs),
            blockingOwnerRef = owner.command.ref,
            blockingEffectID = blocking.effectID,
            cleanupTargetAtReservation = target,
            reason = reason,
        )
        return AndroidHostLifecycleOwnershipPlan.ReserveStop(waiter, owner, blocking)
    }

    private fun takeover(
        stop: AndroidHostLifecycleIntent,
        tunnel: AndroidHostLifecycleTunnelSnapshot,
        owner: AndroidHostLifecycleOwner,
        waiter: AndroidHostLifecycleReservedStop?,
        cancellation: AndroidHostLifecycleEffectCancellation?,
        nowUnixMs: Long,
    ): AndroidHostLifecycleOwnershipPlan.StopTakeover {
        val current = tunnel.cursor ?: invariant("Stop takeover has no current tunnel cursor")
        val stopped = try {
            AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
                stop.commandRef,
                current,
                nowUnixMs,
            )
        } catch (failure: IllegalArgumentException) {
            throw AndroidHostLifecycleOwnershipException(
                failure.message ?: "stopped session successor is invalid",
            )
        }
        val cleanupOwners = tunnel.nativeOwners.sortedWith(
            compareBy<AndroidHostLifecycleNativeOwner>(
                { it.cursor.ref.token },
                { it.cursor.ref.generation },
                { it.cursor.revision },
                { it.artifact.configSHA256 },
            ),
        )
        val firstOwner = cleanupOwners.firstOrNull()
        val firstEffect = if (firstOwner == null) {
            null
        } else if (
            cleanupOwners.size == 1 &&
            tunnel.phase == AndroidTunnelSessionPhase.Active &&
            firstOwner.cursor == current
        ) {
            AndroidHostCommandEffectPolicy.ready(
                effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(
                    stop.commandRef,
                    ordinal = 1,
                ),
                commandRef = stop.commandRef,
                kind = AndroidHostCommandEffectKind.StopNativeTunnel,
                targetSession = current,
                desiredSession = stopped,
                appliedArtifact = firstOwner.artifact,
                cleanupTarget = current,
                nowUnixMs = nowUnixMs,
            )
        } else {
            AndroidHostCommandEffectPolicy.ready(
                effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(
                    stop.commandRef,
                    ordinal = 1,
                ),
                commandRef = stop.commandRef,
                kind = AndroidHostCommandEffectKind.CleanupSupersededTunnel,
                targetSession = firstOwner.cursor,
                appliedArtifact = firstOwner.artifact,
                cleanupTarget = firstOwner.cursor,
                nowUnixMs = nowUnixMs,
            )
        }
        val fence = if (cancellation?.mode ==
            AndroidHostLifecycleCancellationMode.FencedPureOrCorrelatedEffect
        ) {
            AndroidHostLifecycleLateResultFence(current, stopped)
        } else {
            null
        }
        return AndroidHostLifecycleOwnershipPlan.StopTakeover(
            stopIntent = stop,
            displacedOwner = owner,
            reservedWaiter = waiter,
            effectCancellation = cancellation,
            lateResultFence = fence,
            firstStopEffect = firstEffect,
            remainingCleanupOwners = cleanupOwners.drop(1),
            stopStateAfterCommit = if (firstEffect == null) {
                AndroidHostCommandState.Committed
            } else {
                AndroidHostCommandState.Running
            },
        )
    }

    private fun validateSnapshot(
        snapshot: AndroidHostLifecycleOwnershipSnapshot,
        tunnel: AndroidHostLifecycleTunnelSnapshot,
    ) {
        snapshot.executionOwner?.let { owner ->
            val command = owner.command
            if (command.ref.operation !in LIFECYCLE_OPERATIONS) {
                invariant("execution owner operation is unsupported")
            }
            if (command.state.terminal || command.state == AndroidHostCommandState.Reserved) {
                invariant("execution owner is not executable")
            }
            if (command.phase == AndroidHostCommandPhase.Settled) {
                invariant("execution owner is already settled")
            }
            val ordered = owner.effects.sortedBy(AndroidHostCommandEffect::ordinal)
            ordered.forEachIndexed { index, effect ->
                AndroidHostCommandEffectPolicy.validateRecord(effect)
                if (effect.commandRef != command.ref) invariant("effect belongs to another owner")
                if (effect.ordinal != index + 1L) invariant("effect history is not contiguous")
            }
            if (owner.effects.count { !it.state.terminal } > 1) {
                invariant("execution owner has multiple non-terminal effects")
            }
        }
        snapshot.reservedStop?.let { waiter ->
            val owner = snapshot.executionOwner
                ?: invariant("reserved Stop exists without an execution owner")
            validateReservedStop(waiter, owner)
            val blocker = blockingEffect(owner, waiter)
            if (blocker.kind !in NATIVE_SIDE_EFFECTS) {
                invariant("reserved Stop waits on a safely cancellable effect")
            }
            val otherNonTerminal = owner.effects.singleOrNull { !it.state.terminal }
            if (otherNonTerminal != null && otherNonTerminal.effectID != blocker.effectID) {
                invariant("execution owner advanced past the reserved Stop blocker")
            }
            if (waiter.cleanupTargetAtReservation != waiter.command.targetSession) {
                invariant("reserved Stop cleanup target disagrees with its command")
            }
        }
        if (snapshot.executionOwner != null && tunnel.cursor == null) {
            invariant("lifecycle execution owner exists without durable tunnel state")
        }
    }

    private fun validateReservedStop(
        waiter: AndroidHostLifecycleReservedStop,
        owner: AndroidHostLifecycleOwner,
    ) {
        val command = waiter.command
        if (
            command.ref.operation != AndroidHostCommandOperation.StopTunnel ||
            command.state != AndroidHostCommandState.Reserved ||
            command.phase != AndroidHostCommandPhase.WaitingExternal ||
            command.terminalUnixMs != null ||
            command.resultJSON != null ||
            command.error != null ||
            command.targetSession == null
        ) {
            invariant("reserved Stop command shape is invalid")
        }
        if (waiter.blockingOwnerRef != owner.command.ref) {
            invariant("reserved Stop names another execution owner")
        }
        if (owner.effects.none { it.effectID == waiter.blockingEffectID }) {
            invariant("reserved Stop blocker is absent from retained history")
        }
    }

    private fun validateIntentShape(intent: AndroidHostLifecycleIntent) {
        if (intent.commandRef.operation !in LIFECYCLE_OPERATIONS) {
            invariant("incoming command is not a lifecycle operation")
        }
        if (intent.canonicalPayload.isBlank()) invariant("incoming lifecycle payload is blank")
    }

    private fun requireCurrentBinding(
        intent: AndroidHostLifecycleIntent,
        tunnel: AndroidHostLifecycleTunnelSnapshot,
    ) {
        when (intent.commandRef.operation) {
            AndroidHostCommandOperation.ApplyTunnelPreferences,
            AndroidHostCommandOperation.ReconcileCoreRuntimeMutation,
            AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot,
            AndroidHostCommandOperation.StopTunnel,
            -> if (intent.expectedTunnel == null || intent.expectedTunnel != tunnel.cursor) {
                invariant("incoming lifecycle command does not bind the exact current tunnel")
            }
            AndroidHostCommandOperation.StartTunnel -> if (
                intent.expectedTunnel != null && intent.expectedTunnel != tunnel.cursor
            ) {
                invariant("StartTunnel expectation does not match the current tunnel")
            }
            AndroidHostCommandOperation.RestoreNativeRuntime -> if (
                intent.expectedTunnel == null ||
                tunnel.nativeOwners.none { owner -> owner.cursor == intent.expectedTunnel }
            ) {
                invariant("RestoreNativeRuntime does not bind its exact historical native owner")
            }
            else -> Unit
        }
    }

    private fun validateTunnel(tunnel: AndroidHostLifecycleTunnelSnapshot) {
        if ((tunnel.cursor == null) != (tunnel.phase == null)) {
            invariant("tunnel cursor and phase presence disagree")
        }
        if (
            tunnel.phase == AndroidTunnelSessionPhase.Active &&
            tunnel.nativeOwners.isEmpty() &&
            !tunnel.nativeDispatchPending
        ) {
            invariant("active tunnel has no proof-bearing native owner")
        }
        if (tunnel.nativeDispatchPending && tunnel.phase != AndroidTunnelSessionPhase.Active) {
            invariant("pending native dispatch is not projected as an active desired session")
        }
        tunnel.nativeOwners.forEach { nativeOwner ->
            if (
                !SHA256_PATTERN.matches(nativeOwner.cursor.ref.token) ||
                nativeOwner.cursor.ref.generation <= 0 ||
                nativeOwner.cursor.revision <= 0 ||
                nativeOwner.cursor.updatedUnixMs <= 0 ||
                !SHA256_PATTERN.matches(nativeOwner.artifact.configSHA256)
            ) {
                invariant("artifact lifecycle supplied an invalid native owner")
            }
        }
    }

    private fun blockingEffect(
        owner: AndroidHostLifecycleOwner,
        waiter: AndroidHostLifecycleReservedStop,
    ): AndroidHostCommandEffect = owner.effects.singleOrNull {
        it.effectID == waiter.blockingEffectID
    } ?: invariant("reserved Stop blocker is missing or duplicated")

    private fun ownerBindsCursor(
        owner: AndroidHostLifecycleOwner,
        cursor: AndroidTunnelSessionCursor?,
    ): Boolean = cursor != null && (
        owner.command.targetSession == cursor || owner.effects.any { effect ->
            effect.targetSession == cursor ||
                effect.desiredSession == cursor ||
                effect.cleanupTarget == cursor
        }
        )

    private fun reservedStopRecord(
        intent: AndroidHostLifecycleIntent,
        target: AndroidTunnelSessionCursor,
        nowUnixMs: Long,
    ): AndroidHostCommandRecord = AndroidHostCommandRecord(
        ref = intent.commandRef,
        canonicalPayload = intent.canonicalPayload,
        phase = AndroidHostCommandPhase.WaitingExternal,
        state = AndroidHostCommandState.Reserved,
        createdUnixMs = intent.commandRef.createdUnixMs,
        updatedUnixMs = max(nowUnixMs, intent.commandRef.createdUnixMs),
        terminalUnixMs = null,
        targetSession = target,
    )

    private fun intent(command: AndroidHostCommandRecord): AndroidHostLifecycleIntent =
        AndroidHostLifecycleIntent(command.ref, command.canonicalPayload, command.targetSession)

    private fun sameIntent(
        command: AndroidHostCommandRecord,
        incoming: AndroidHostLifecycleIntent,
    ): Boolean = command.ref == incoming.commandRef &&
        command.canonicalPayload == incoming.canonicalPayload &&
        command.targetSession == incoming.expectedTunnel

    private fun validateNow(nowUnixMs: Long) {
        if (nowUnixMs <= 0) invariant("lifecycle planning time must be positive")
    }

    private fun invariant(message: String): Nothing =
        throw AndroidHostLifecycleOwnershipException(message)

    private val LIFECYCLE_OPERATIONS = setOf(
        AndroidHostCommandOperation.StartTunnel,
        AndroidHostCommandOperation.ApplyTunnelPreferences,
        AndroidHostCommandOperation.ReconcileCoreRuntimeMutation,
        AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot,
        AndroidHostCommandOperation.RestoreNativeRuntime,
        AndroidHostCommandOperation.StopTunnel,
    )
    private val NATIVE_SIDE_EFFECTS = setOf(
        AndroidHostCommandEffectKind.StartNativeTunnel,
        AndroidHostCommandEffectKind.ReloadNativeTunnel,
        AndroidHostCommandEffectKind.RollbackNativeTunnel,
        AndroidHostCommandEffectKind.StopNativeTunnel,
        AndroidHostCommandEffectKind.CleanupSupersededTunnel,
    )
    private val SHA256_PATTERN = Regex("[0-9a-f]{64}")
}

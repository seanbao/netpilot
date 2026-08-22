package app.netpilot.android

/**
 * A completed Stop can retain its historical apply error, but never a current cleanup obligation.
 * This policy releases only the current recovery/applied projection; errors, target provenance,
 * cursors, commands and proof bytes survive. A stopped historical failure has no applied owner.
 * It never infers completion from process-local Service/VPN absence or issues external work.
 */
internal object AndroidPlatformStoppedRuntimeRecoveryPolicy {
    fun needsReconciliation(current: AndroidPlatformStateAuthority): Boolean =
        current.corruptTunnelSnapshot == null &&
            current.tunnelSession?.let { session ->
                session.phase == AndroidTunnelSessionPhase.Stopped &&
                    session.runtimeApply.state == AndroidRuntimeApplyState.Failed &&
                    session.runtimeApply.recoveryRequired
            } == true

    /** All ownership and pending-work domains must already be terminal in the same Authority. */
    fun ownerFreeStopped(current: AndroidPlatformStateAuthority): Boolean {
        val session = current.tunnelSession ?: return false
        val host = current.host
        val lifecycle = host.artifactLifecycle
        return current.corruptTunnelSnapshot == null &&
            session.phase == AndroidTunnelSessionPhase.Stopped &&
            host.tunnelPhase == AndroidTunnelSessionPhase.Stopped &&
            lifecycle.phase == AndroidTunnelArtifactLifecyclePhase.Stopped &&
            lifecycle.durableCursor == session.cursor() &&
            lifecycle.operation == null && lifecycle.transitionBaseCursor == null &&
            lifecycle.prepared == null && lifecycle.desired == null &&
            lifecycle.applied == null && lifecycle.rollback == null &&
            lifecycle.cleanupOwners.isEmpty() &&
            host.lifecycleOwnership.executionOwner == null &&
            host.lifecycleOwnership.reservedStop == null &&
            current.permissionRequests.isEmpty() &&
            host.commands.values.all { it.state.terminal } &&
            host.effectHistories.values.flatten().all { it.state.terminal }
    }

    /** Called only inside the existing successful native Stop/last-cleanup transaction. */
    fun settleSuccessfulCleanup(
        before: AndroidPlatformStateAuthority,
        after: AndroidPlatformStateAuthority,
        proof: AndroidHostCommandEffectProof,
    ): AndroidPlatformStateAuthority {
        if (!needsReconciliation(after)) return after
        if (!ownerFreeStopped(after)) return after
        val cursor = after.tunnelSession?.cursor() ?: return after
        val owner = before.host.lifecycleOwnership.executionOwner ?: return after
        val previous = before.host.effectHistories[proof.claim.commandRef.logicalID]
            ?.singleOrNull { it.effectID == proof.claim.effectID } ?: return after
        val settled = after.host.effectHistories[proof.claim.commandRef.logicalID]
            ?.singleOrNull { it.effectID == proof.claim.effectID } ?: return after
        val command = after.host.commands[proof.claim.commandRef.logicalID] ?: return after
        if (
            before.tunnelSession?.cursor() != cursor ||
            before.host.artifactLifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Stopping ||
            before.host.artifactLifecycle.operation != AndroidTunnelArtifactLifecycleOperation.Stop ||
            owner.command.ref != proof.claim.commandRef ||
            previous.state !in setOf(AndroidHostCommandEffectState.Claimed, AndroidHostCommandEffectState.Unknown) ||
            proof.outcome != AndroidHostCommandEffectProofOutcome.Succeeded ||
            proof.claim.kind !in CLEANUP_KINDS ||
            proof.claim.cleanupTarget == null || proof.claim.appliedArtifact == null ||
            AndroidTunnelArtifactOwner(proof.claim.cleanupTarget, proof.claim.appliedArtifact) !in
                before.host.artifactLifecycle.cleanupOwners ||
            command.ref != proof.claim.commandRef ||
            command.ref.operation != AndroidHostCommandOperation.StopTunnel ||
            command.state != AndroidHostCommandState.Committed ||
            command.phase != AndroidHostCommandPhase.Settled ||
            settled.state != AndroidHostCommandEffectState.Succeeded ||
            settled.lastProof?.proofID != proof.proofID ||
            settled.lastProof.outcome != AndroidHostCommandEffectProofOutcome.Succeeded ||
            settled.lastProof.cleanupTarget != proof.claim.cleanupTarget
        ) return after
        return settledFailure(after)
    }

    /**
     * Bounded upgrade reconciliation for the old owner-free shape. A retained committed Stop must
     * bind this exact stopped cursor and contain actual successful cleanup proofs. Compacted,
     * unrelated, missing, non-terminal or ambiguous evidence causes an exact no-write replay.
     */
    fun reconcileLegacy(current: AndroidPlatformStateAuthority): AndroidPlatformStateAuthorityTransition {
        if (!needsReconciliation(current) || !ownerFreeStopped(current)) {
            return AndroidPlatformStateAuthorityTransition.Replay(current)
        }
        val session = requireNotNull(current.tunnelSession)
        val cursor = session.cursor()
        val witnesses = current.host.commands.values.filter { command ->
            val history = current.host.effectHistories[command.ref.logicalID].orEmpty()
            val target = command.targetSession
            command.ref.operation == AndroidHostCommandOperation.StopTunnel &&
                command.state == AndroidHostCommandState.Committed &&
                command.phase == AndroidHostCommandPhase.Settled &&
                command.terminalUnixMs != null &&
                target != null && history.isNotEmpty() &&
                history.all(::successfulCleanup) &&
                history.all { requireNotNull(it.lastProof).observedUnixMs >= cursor.updatedUnixMs } &&
                (
                    history.any { effect ->
                        effect.kind == AndroidHostCommandEffectKind.StopNativeTunnel &&
                            effect.desiredSession == cursor
                    } ||
                        runCatching {
                            AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
                                command.ref, target, cursor.updatedUnixMs,
                            ) == cursor
                        }.getOrDefault(false)
                )
        }
        if (witnesses.size != 1 || current.host.version.generation == Long.MAX_VALUE) {
            return AndroidPlatformStateAuthorityTransition.Replay(current)
        }
        val nextVersion = current.host.version.copy(generation = current.host.version.generation + 1)
        val next = settledFailure(current).copy(host = current.host.copy(version = nextVersion))
        return AndroidPlatformStateAuthorityTransition.Commit(
            AndroidPlatformStateAuthorityCommit(
                expectedHostStateVersion = current.host.version,
                expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle),
                authority = next,
            ),
            postCommitWork = null,
        )
    }

    /** Explicit Stop fallback when historical proof was compacted; requires typed native evidence. */
    fun settleExplicitOwnerFreeStop(
        before: AndroidPlatformStateAuthority,
        after: AndroidPlatformStateAuthority,
        observation: AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner,
    ): AndroidPlatformStateAuthority {
        check(needsReconciliation(before) && ownerFreeStopped(before)) {
            "stopped recovery still has pending work or retained ownership"
        }
        check(ownerFreeStopped(after) && before.tunnelSession == after.tunnelSession) {
            "explicit stopped recovery changed its exact session or retained ownership"
        }
        check(observation.fence.observedUnixMs >= requireNotNull(before.tunnelSession).updatedAt) {
            "native owner-absent evidence predates the stopped session"
        }
        return settledFailure(after)
    }

    private fun successfulCleanup(effect: AndroidHostCommandEffect): Boolean {
        val proof = effect.lastProof ?: return false
        return effect.kind in CLEANUP_KINDS &&
            effect.state == AndroidHostCommandEffectState.Succeeded &&
            effect.cleanupTarget != null && effect.appliedArtifact != null &&
            proof.outcome == AndroidHostCommandEffectProofOutcome.Succeeded &&
            proof.cleanupTarget == effect.cleanupTarget
    }

    private fun settledFailure(current: AndroidPlatformStateAuthority): AndroidPlatformStateAuthority {
        val session = requireNotNull(current.tunnelSession)
        return current.copy(tunnelSession = session.copy(runtimeApply = session.runtimeApply.copy(
            appliedCoreStateVersion = null,
            recoveryRequired = false,
        )))
    }

    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(ref, revision, updatedAt)

    private val CLEANUP_KINDS = setOf(
        AndroidHostCommandEffectKind.StopNativeTunnel,
        AndroidHostCommandEffectKind.CleanupSupersededTunnel,
    )
}

package app.netpilot.android

/** Full-Authority transactions for native failures whose owner observation is explicit. */
internal object AndroidPlatformNativeFailureAuthorityTransitionPolicy {
    fun failStartNotApplied(
        current: AndroidPlatformStateAuthority,
        proof: AndroidHostCommandEffectProof,
        desired: AndroidPlatformTunnelSessionMaterialization,
        stoppedCursor: AndroidTunnelSessionCursor,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        requireStartFailureProof(proof, desired)
        val command = current.command(proof.claim.commandRef)
        val effect = current.effect(proof.claim)
        val settlement = if (effect.state == AndroidHostCommandEffectState.Unknown) {
            AndroidHostCommandEffectPolicy.resolveUnknown(effect, proof, nowUnixMs)
        } else {
            AndroidHostCommandEffectPolicy.settle(effect, proof, nowUnixMs)
        }
        if (settlement.effect == effect) {
            requireStartFailureReplay(current, command, proof, desired, stoppedCursor)
            return AndroidPlatformStateAuthorityTransition.Replay(current)
        }
        requireActiveStart(current, command, effect, desired)
        val lifecycle = AndroidTunnelArtifactLifecycle.proveStartNotAppliedAndStop(
            current.host.artifactLifecycle,
            AndroidTunnelArtifactOwner(desired.cursor, desired.descriptor),
            stoppedCursor,
        )
        val terminalAt = maxOf(
            nowUnixMs,
            settlement.effect.updatedUnixMs,
            command.updatedUnixMs,
            current.host.lifecycleOwnership.reservedStop?.command?.updatedUnixMs ?: 0L,
        )
        val error = AndroidHostCommandError(
            AndroidHostCommandErrorCode.Internal,
            requireNotNull(proof.detail),
            retryable = false,
        )
        var commands = current.host.commands + (
            command.ref.logicalID to command.copy(
                phase = AndroidHostCommandPhase.Settled,
                state = AndroidHostCommandState.RejectedTerminal,
                updatedUnixMs = terminalAt,
                terminalUnixMs = terminalAt,
                resultJSON = null,
                error = error,
            )
        )
        val histories = current.host.effectHistories + (
            command.ref.logicalID to current.host.effectHistories.getValue(command.ref.logicalID)
                .map { row -> if (row.effectID == effect.effectID) settlement.effect else row }
        )
        current.host.lifecycleOwnership.reservedStop?.let { waiter ->
            requireReservedStop(waiter, command, effect, desired)
            val stop = waiter.command.copy(
                phase = AndroidHostCommandPhase.Settled,
                state = AndroidHostCommandState.Committed,
                updatedUnixMs = terminalAt,
                terminalUnixMs = terminalAt,
                resultJSON = "{}",
                error = null,
            )
            commands = commands + (stop.ref.logicalID to stop)
        }
        val nextHost = AndroidHostDurableAggregate(
            version = nextVersion(current.host.version),
            commands = commands,
            effectHistories = histories,
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
            artifactLifecycle = lifecycle,
            tunnelPhase = AndroidTunnelSessionPhase.Stopped,
            dedupeFloorUnixMs = current.host.dedupeFloorUnixMs,
            effectHistoryFloorUnixMs = current.host.effectHistoryFloorUnixMs,
        )
        val projection = AndroidPlatformTunnelSessionTransitionPolicy.nativeStartNotAppliedStopped(
            current = current.tunnelProjection(),
            committedHostStateVersion = nextHost.version,
            desired = desired,
            stoppedCursor = stoppedCursor,
            detail = requireNotNull(proof.detail),
        )
        val next = AndroidPlatformStateAuthority(
            host = nextHost,
            tunnelSession = projection.tunnelSession,
            corruptTunnelSnapshot = projection.corruptTunnelSnapshot,
            preferences = current.preferences,
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = nextHost.dedupeFloorUnixMs,
        )
        requireStartFailurePostState(next, command.ref, desired, stoppedCursor, proof)
        return commit(current, next)
    }

    fun failStopOwnerRetained(
        current: AndroidPlatformStateAuthority,
        proof: AndroidHostCommandEffectProof,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        if (
            proof.claim.kind != AndroidHostCommandEffectKind.StopNativeTunnel ||
            proof.outcome != AndroidHostCommandEffectProofOutcome.FailedTerminal ||
            proof.nativeOwnerObservation !=
            AndroidHostCommandNativeOwnerObservation.CleanupOwnerRetained
        ) {
            fail("Stop failure omitted its exact retained-owner observation")
        }
        val command = current.command(proof.claim.commandRef)
        val owner = cleanupOwner(proof.claim)
        val session = current.tunnelSession
            ?: fail("Stop failure lost its stopped session")
        if (
            session.phase != AndroidTunnelSessionPhase.Stopped ||
            proof.claim.desiredSession != session.cursor()
        ) {
            fail("Stop failure does not bind its exact stopped successor fence")
        }
        val effect = current.effect(proof.claim)
        val candidate = if (effect.state == AndroidHostCommandEffectState.Unknown) {
            AndroidHostDurableAggregatePolicy.resolveUnknownEffect(
                aggregate = current.host,
                effectID = proof.claim.effectID,
                proof = proof,
                nowUnixMs = nowUnixMs,
            )
        } else {
            AndroidHostDurableAggregatePolicy.settleEffect(
                aggregate = current.host,
                effectID = proof.claim.effectID,
                proof = proof,
                nowUnixMs = nowUnixMs,
            )
        }
        val projection = AndroidPlatformTunnelSessionTransitionPolicy.nativeCleanupOwnerRetained(
            current = current.tunnelProjection(),
            committedHostStateVersion = candidate.next.version,
            stoppedCursor = session.cursor(),
            ownerSource = owner.artifact.sourceStateVersion,
            detail = requireNotNull(proof.detail),
        )
        val next = AndroidPlatformStateAuthority(
            host = candidate.next,
            tunnelSession = projection.tunnelSession,
            corruptTunnelSnapshot = projection.corruptTunnelSnapshot,
            preferences = current.preferences,
            permissionRequests = current.permissionRequests,
            dedupeFloorUnixMs = candidate.next.dedupeFloorUnixMs,
        )
        if (!candidate.changed) {
            if (next != current) fail("Stop failure replay differs from its durable recovery state")
            return AndroidPlatformStateAuthorityTransition.Replay(current)
        }
        if (
            command.ref.operation != AndroidHostCommandOperation.StopTunnel ||
            command.phase != AndroidHostCommandPhase.Dispatched ||
            command.state != AndroidHostCommandState.Running ||
            current.host.artifactLifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Stopping ||
            owner !in current.host.artifactLifecycle.cleanupOwners ||
            next.host.artifactLifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Failed ||
            next.host.artifactLifecycle.operation != AndroidTunnelArtifactLifecycleOperation.Stop ||
            owner !in next.host.artifactLifecycle.cleanupOwners ||
            next.host.artifactLifecycle.failureReason != proof.detail ||
            next.host.commands.getValue(command.ref.logicalID).state != AndroidHostCommandState.Running ||
            next.host.lifecycleOwnership.executionOwner?.command !=
            next.host.commands.getValue(command.ref.logicalID) ||
            next.tunnelSession?.runtimeApply != AndroidRuntimeApplyOutcome.failed(
                targetCoreStateVersion = owner.artifact.sourceStateVersion,
                appliedCoreStateVersion = owner.artifact.sourceStateVersion,
                error = requireNotNull(proof.detail),
                recoveryRequired = true,
            )
        ) {
            fail("Stop failure weakened its exact recovery owner")
        }
        return commit(current, next)
    }

    private fun requireStartFailureProof(
        proof: AndroidHostCommandEffectProof,
        desired: AndroidPlatformTunnelSessionMaterialization,
    ) {
        if (
            proof.claim.kind != AndroidHostCommandEffectKind.StartNativeTunnel ||
            proof.outcome != AndroidHostCommandEffectProofOutcome.FailedTerminal ||
            proof.nativeOwnerObservation !=
            AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied ||
            proof.claim.desiredSession != desired.cursor ||
            proof.claim.desiredArtifact != desired.descriptor ||
            proof.detail.isNullOrBlank()
        ) {
            fail("Start failure does not prove its exact desired owner was not applied")
        }
    }

    private fun requireActiveStart(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        effect: AndroidHostCommandEffect,
        desired: AndroidPlatformTunnelSessionMaterialization,
    ) {
        val lifecycle = current.host.artifactLifecycle
        val expectedArtifactPhases = when (effect.state) {
            AndroidHostCommandEffectState.Claimed ->
                setOf(AndroidTunnelArtifactLifecyclePhase.Applying)
            AndroidHostCommandEffectState.Unknown ->
                setOf(AndroidTunnelArtifactLifecyclePhase.Unknown)
            else -> emptySet()
        }
        val startOperationMatches = when (command.ref.operation) {
            AndroidHostCommandOperation.StartTunnel -> command.targetSession == desired.cursor
            AndroidHostCommandOperation.RestoreNativeRuntime ->
                command.targetSession == lifecycle.transitionBaseCursor
            AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot ->
                command.targetSession == lifecycle.transitionBaseCursor
            else -> false
        }
        if (
            !startOperationMatches ||
            command.phase != AndroidHostCommandPhase.Dispatched ||
            command.state != AndroidHostCommandState.Running ||
            effect.state !in setOf(
                AndroidHostCommandEffectState.Claimed,
                AndroidHostCommandEffectState.Unknown,
            ) ||
            current.corruptTunnelSnapshot != null ||
            current.permissionRequests.isNotEmpty() ||
            current.tunnelSession?.phase != AndroidTunnelSessionPhase.Active ||
            current.tunnelSession.cursor() != desired.cursor ||
            lifecycle.phase !in expectedArtifactPhases ||
            lifecycle.operation != AndroidTunnelArtifactLifecycleOperation.Start ||
            lifecycle.desired != AndroidTunnelArtifactOwner(desired.cursor, desired.descriptor) ||
            lifecycle.applied != null ||
            lifecycle.rollback != null ||
            lifecycle.cleanupOwners.isNotEmpty() ||
            current.host.lifecycleOwnership.executionOwner?.command != command
        ) {
            fail("Start failure does not bind its exact active Authority")
        }
    }

    private fun requireReservedStop(
        waiter: AndroidHostLifecycleReservedStop,
        start: AndroidHostCommandRecord,
        effect: AndroidHostCommandEffect,
        desired: AndroidPlatformTunnelSessionMaterialization,
    ) {
        if (
            waiter.command.ref.operation != AndroidHostCommandOperation.StopTunnel ||
            waiter.command.state != AndroidHostCommandState.Reserved ||
            waiter.blockingOwnerRef != start.ref ||
            waiter.blockingEffectID != effect.effectID ||
            waiter.cleanupTargetAtReservation != desired.cursor
        ) {
            fail("Start failure Reserved Stop does not bind its exact blocker")
        }
    }

    private fun requireStartFailurePostState(
        next: AndroidPlatformStateAuthority,
        startRef: AndroidHostCommandRef,
        desired: AndroidPlatformTunnelSessionMaterialization,
        stoppedCursor: AndroidTunnelSessionCursor,
        proof: AndroidHostCommandEffectProof,
    ) {
        val command = next.host.commands.getValue(startRef.logicalID)
        val effect = next.host.effectHistories.getValue(startRef.logicalID)
            .single { it.effectID == proof.claim.effectID }
        if (
            command.phase != AndroidHostCommandPhase.Settled ||
            command.state != AndroidHostCommandState.RejectedTerminal ||
            command.error != AndroidHostCommandError(
                AndroidHostCommandErrorCode.Internal,
                requireNotNull(proof.detail),
                retryable = false,
            ) ||
            effect.state != AndroidHostCommandEffectState.FailedTerminal ||
            effect.lastProof?.nativeOwnerObservation !=
            AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied ||
            next.host.artifactLifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Stopped ||
            next.host.artifactLifecycle.durableCursor != stoppedCursor ||
            next.host.artifactLifecycle.cleanupOwners.isNotEmpty() ||
            next.host.lifecycleOwnership.executionOwner != null ||
            next.host.lifecycleOwnership.reservedStop != null ||
            next.tunnelSession?.phase != AndroidTunnelSessionPhase.Stopped ||
            next.tunnelSession.cursor() != stoppedCursor ||
            next.tunnelSession.runtimeApply != AndroidRuntimeApplyOutcome.failed(
                targetCoreStateVersion = desired.descriptor.sourceStateVersion,
                appliedCoreStateVersion = null,
                error = requireNotNull(proof.detail),
                recoveryRequired = false,
            ) ||
            next.permissionRequests.isNotEmpty()
        ) {
            fail("Start not-applied failure did not close its stopped Authority fence")
        }
    }

    private fun requireStartFailureReplay(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        proof: AndroidHostCommandEffectProof,
        desired: AndroidPlatformTunnelSessionMaterialization,
        stoppedCursor: AndroidTunnelSessionCursor,
    ) {
        if (
            command.state != AndroidHostCommandState.RejectedTerminal ||
            command.error?.message != proof.detail ||
            current.host.artifactLifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Stopped ||
            current.host.artifactLifecycle.durableCursor != stoppedCursor ||
            current.tunnelSession?.phase != AndroidTunnelSessionPhase.Stopped ||
            current.tunnelSession.cursor() != stoppedCursor ||
            current.tunnelSession.runtimeApply != AndroidRuntimeApplyOutcome.failed(
                targetCoreStateVersion = desired.descriptor.sourceStateVersion,
                appliedCoreStateVersion = null,
                error = requireNotNull(proof.detail),
                recoveryRequired = false,
            ) ||
            current.host.artifactLifecycle.cleanupOwners.isNotEmpty() ||
            current.host.lifecycleOwnership.executionOwner != null ||
            current.host.lifecycleOwnership.reservedStop != null ||
            current.permissionRequests.isNotEmpty()
        ) {
            fail("Start failure replay differs from its stopped durable outcome")
        }
    }

    private fun commit(
        current: AndroidPlatformStateAuthority,
        next: AndroidPlatformStateAuthority,
    ) = AndroidPlatformStateAuthorityTransition.Commit(
        transaction = AndroidPlatformStateAuthorityCommit(
            expectedHostStateVersion = current.host.version,
            expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                current.host.artifactLifecycle,
            ),
            authority = next,
            artifactWrites = emptyList(),
        ),
        postCommitWork = null,
    )

    private fun AndroidPlatformStateAuthority.command(ref: AndroidHostCommandRef) =
        host.commands[ref.logicalID]?.takeIf { it.ref == ref }
            ?: fail("native failure command is absent or stale")

    private fun AndroidPlatformStateAuthority.effect(
        claim: AndroidHostCommandEffectClaim,
    ) = host.effectHistories[claim.commandRef.logicalID]
        .orEmpty()
        .singleOrNull { it.effectID == claim.effectID }
        ?: fail("native failure effect is absent")

    private fun cleanupOwner(claim: AndroidHostCommandEffectClaim): AndroidTunnelArtifactOwner {
        if (
            claim.targetSession == null ||
            claim.cleanupTarget != claim.targetSession ||
            claim.appliedArtifact == null ||
            claim.desiredSession == null ||
            claim.desiredArtifact != null
        ) {
            fail("Stop failure claim does not bind one cleanup owner")
        }
        return AndroidTunnelArtifactOwner(claim.targetSession, claim.appliedArtifact)
    }

    private fun AndroidPlatformStateAuthority.tunnelProjection() =
        AndroidPlatformTunnelSessionProjection(
            hostStateVersion = host.version,
            tunnelSession = tunnelSession,
            corruptTunnelSnapshot = corruptTunnelSnapshot,
        )

    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(ref, revision, updatedAt)

    private fun nextVersion(current: AndroidHostStateVersion): AndroidHostStateVersion {
        if (current.generation == Long.MAX_VALUE) fail("native failure HostVersion overflows")
        return AndroidHostStateVersion(current.lineage, current.generation + 1)
    }

    private fun fail(message: String): Nothing =
        throw AndroidPlatformStateAuthorityTransitionException(message)
}

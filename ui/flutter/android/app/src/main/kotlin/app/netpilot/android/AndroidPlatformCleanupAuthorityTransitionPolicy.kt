package app.netpilot.android

/** Complete full-Authority settlement for one durable superseded native owner cleanup. */
internal object AndroidPlatformCleanupAuthorityTransitionPolicy {
    /** Pre-native guard: only the stable first exact owner of the active Stop may execute. */
    fun requireExecutableClaim(
        current: AndroidPlatformStateAuthority,
        claim: AndroidHostCommandEffectClaim,
    ) {
        val located = locate(current, claim)
        val owner = cleanupOwner(claim)
        if (located.effect.state != AndroidHostCommandEffectState.Claimed) {
            fail("Cleanup execution requires an actively claimed effect")
        }
        requireActiveContext(current, located, owner)
        if (orderedOwners(current.host.artifactLifecycle.cleanupOwners).firstOrNull() != owner) {
            fail("Cleanup claim is not the next stable owner")
        }
    }

    fun settleCleanup(
        current: AndroidPlatformStateAuthority,
        proof: AndroidHostCommandEffectProof,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        if (
            proof.claim.kind != AndroidHostCommandEffectKind.CleanupSupersededTunnel ||
            proof.outcome !in setOf(
                AndroidHostCommandEffectProofOutcome.Succeeded,
                AndroidHostCommandEffectProofOutcome.FailedTerminal,
            ) ||
            (proof.outcome == AndroidHostCommandEffectProofOutcome.FailedTerminal &&
                proof.nativeOwnerObservation !=
                AndroidHostCommandNativeOwnerObservation.CleanupOwnerRetained)
        ) {
            fail("Cleanup settlement requires an exact success or terminal failure proof")
        }
        val located = locate(current, proof.claim)
        val owner = cleanupOwner(proof.claim)
        val nextSpec = when {
            located.effect.state in setOf(
                AndroidHostCommandEffectState.Claimed,
                AndroidHostCommandEffectState.Unknown,
            ) -> {
                if (located.effect.state == AndroidHostCommandEffectState.Claimed) {
                    requireExecutableClaim(current, proof.claim)
                } else {
                    requireActiveContext(current, located, owner)
                    if (orderedOwners(current.host.artifactLifecycle.cleanupOwners).firstOrNull() != owner) {
                        fail("Unknown Cleanup is not the next stable owner")
                    }
                }
                if (proof.outcome == AndroidHostCommandEffectProofOutcome.Succeeded) {
                    val ordered = orderedOwners(current.host.artifactLifecycle.cleanupOwners)
                    ordered.drop(1).firstOrNull()?.let { nextOwner ->
                        cleanupSpec(proof.claim, nextOwner)
                    }
                } else {
                    null
                }
            }
            located.effect.state in setOf(
                AndroidHostCommandEffectState.Succeeded,
                AndroidHostCommandEffectState.FailedTerminal,
            ) -> located.history.getOrNull(located.index + 1)
                ?.takeIf { proof.outcome == AndroidHostCommandEffectProofOutcome.Succeeded }
                ?.let { successor ->
                AndroidHostDurableEffectSpec(
                    effectID = successor.effectID,
                    kind = successor.kind,
                    targetSession = successor.targetSession,
                    desiredSession = successor.desiredSession,
                    desiredArtifact = successor.desiredArtifact,
                    appliedArtifact = successor.appliedArtifact,
                    cleanupTarget = successor.cleanupTarget,
                )
            }
            else -> fail("Cleanup effect is neither actively claimed nor durably settled")
        }
        val candidate = if (
            proof.outcome == AndroidHostCommandEffectProofOutcome.Succeeded &&
            nextSpec != null
        ) {
            AndroidHostDurableAggregatePolicy.settleAndEnqueue(
                aggregate = current.host,
                effectID = proof.claim.effectID,
                proof = proof,
                nextSpec = nextSpec,
                nowUnixMs = nowUnixMs,
            )
        } else if (located.effect.state == AndroidHostCommandEffectState.Unknown) {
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
        if (!candidate.changed) {
            requireReplay(current, located, owner, proof)
            return AndroidPlatformStateAuthorityTransition.Replay(current)
        }
        if (
            candidate.expectedVersion != current.host.version ||
            candidate.expectedArtifactFence !=
            AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle)
        ) {
            fail("Cleanup candidate lost its complete Authority fence")
        }
        val projection = if (
            proof.outcome == AndroidHostCommandEffectProofOutcome.FailedTerminal
        ) {
            val session = current.tunnelSession
                ?: fail("Cleanup failure lost its stopped session fence")
            AndroidPlatformTunnelSessionTransitionPolicy.nativeCleanupOwnerRetained(
                current = current.tunnelProjection(),
                committedHostStateVersion = candidate.next.version,
                stoppedCursor = session.cursor(),
                ownerSource = owner.artifact.sourceStateVersion,
                detail = requireNotNull(proof.detail),
            )
        } else {
            AndroidPlatformTunnelSessionProjection(
                hostStateVersion = candidate.next.version,
                tunnelSession = current.tunnelSession,
                corruptTunnelSnapshot = current.corruptTunnelSnapshot,
            )
        }
        val retained = AndroidPlatformStateAuthority(
            host = candidate.next,
            tunnelSession = projection.tunnelSession,
            corruptTunnelSnapshot = projection.corruptTunnelSnapshot,
            preferences = current.preferences,
            permissionRequests = current.permissionRequests,
            dedupeFloorUnixMs = candidate.next.dedupeFloorUnixMs,
        )
        val next = if (proof.outcome == AndroidHostCommandEffectProofOutcome.Succeeded) {
            AndroidPlatformStoppedRuntimeRecoveryPolicy.settleSuccessfulCleanup(current, retained, proof)
        } else {
            retained
        }
        requirePostState(current, next, located, owner, proof, nextSpec)
        val transaction = AndroidPlatformStateAuthorityCommit(
            expectedHostStateVersion = candidate.expectedVersion,
            expectedArtifactFence = candidate.expectedArtifactFence,
            authority = next,
            artifactWrites = emptyList(),
        )
        val work = nextSpec?.let { spec ->
            val successor = next.host.effectHistories.getValue(proof.claim.commandRef.logicalID)
                .single { it.effectID == spec.effectID }
            AndroidPlatformStatePostCommitWorkTicket(
                committedHostStateVersion = next.host.version,
                commandRef = successor.commandRef,
                effectID = successor.effectID,
                kind = successor.kind,
            )
        }
        return AndroidPlatformStateAuthorityTransition.Commit(transaction, work)
    }

    private fun requireActiveContext(
        current: AndroidPlatformStateAuthority,
        located: Located,
        owner: AndroidTunnelArtifactOwner,
    ) {
        val command = located.command
        val session = current.tunnelSession
        val lifecycle = current.host.artifactLifecycle
        val executionOwner = current.host.lifecycleOwnership.executionOwner
        if (
            command.ref.operation != AndroidHostCommandOperation.StopTunnel ||
            command.phase != AndroidHostCommandPhase.Dispatched ||
            command.state != AndroidHostCommandState.Running ||
            command.terminalUnixMs != null ||
            command.resultJSON != null ||
            command.error != null ||
            executionOwner == null ||
            executionOwner.command != command ||
            executionOwner.effects != located.history ||
            current.host.lifecycleOwnership.reservedStop != null ||
            current.corruptTunnelSnapshot != null ||
            current.permissionRequests.isNotEmpty() ||
            session?.phase != AndroidTunnelSessionPhase.Stopped ||
            lifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Stopping ||
            lifecycle.operation != AndroidTunnelArtifactLifecycleOperation.Stop ||
            lifecycle.durableCursor != session.cursor() ||
            owner !in lifecycle.cleanupOwners ||
            located.history.count { !it.state.terminal } != 1 ||
            located.history.single { !it.state.terminal } != located.effect
        ) {
            fail("Cleanup does not bind the exact active Stop owner and stopped fence")
        }
    }

    private fun requirePostState(
        before: AndroidPlatformStateAuthority,
        after: AndroidPlatformStateAuthority,
        located: Located,
        owner: AndroidTunnelArtifactOwner,
        proof: AndroidHostCommandEffectProof,
        nextSpec: AndroidHostDurableEffectSpec?,
    ) {
        if (
            after.preferences != before.preferences ||
            after.corruptTunnelSnapshot != before.corruptTunnelSnapshot ||
            after.permissionRequests != before.permissionRequests ||
            after.dedupeFloorUnixMs != before.dedupeFloorUnixMs
        ) {
            fail("Cleanup changed a platform projection outside Host ownership")
        }
        val command = after.host.commands.getValue(located.command.ref.logicalID)
        val effect = after.host.effectHistories.getValue(located.command.ref.logicalID)
            .single { it.effectID == located.effect.effectID }
        if (proof.outcome == AndroidHostCommandEffectProofOutcome.FailedTerminal) {
            if (
                effect.state != AndroidHostCommandEffectState.FailedTerminal ||
                after.host.artifactLifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Failed ||
                after.host.artifactLifecycle.operation != AndroidTunnelArtifactLifecycleOperation.Stop ||
                after.host.artifactLifecycle.failureReason != proof.detail ||
                after.host.artifactLifecycle.cleanupOwners !=
                before.host.artifactLifecycle.cleanupOwners ||
                owner !in after.host.artifactLifecycle.cleanupOwners ||
                command.state != AndroidHostCommandState.Running ||
                after.host.lifecycleOwnership.executionOwner == null ||
                after.tunnelSession?.phase != AndroidTunnelSessionPhase.Stopped ||
                after.tunnelSession.cursor() != before.tunnelSession?.cursor() ||
                after.tunnelSession.runtimeApply != AndroidRuntimeApplyOutcome.failed(
                    targetCoreStateVersion = owner.artifact.sourceStateVersion,
                    appliedCoreStateVersion = owner.artifact.sourceStateVersion,
                    error = requireNotNull(proof.detail),
                    recoveryRequired = true,
                ) ||
                nextSpec != null
            ) {
                fail("Cleanup terminal failure released ownership or recovery evidence")
            }
            return
        }
        val expectedSession = if (
            nextSpec == null &&
            AndroidPlatformStoppedRuntimeRecoveryPolicy.ownerFreeStopped(after) &&
            before.tunnelSession?.runtimeApply?.state == AndroidRuntimeApplyState.Failed &&
            before.tunnelSession.runtimeApply.recoveryRequired
        ) {
            before.tunnelSession.copy(runtimeApply = before.tunnelSession.runtimeApply.copy(
                appliedCoreStateVersion = null,
                recoveryRequired = false,
            ))
        } else {
            before.tunnelSession
        }
        if (after.tunnelSession != expectedSession) {
            fail("successful Cleanup changed its stopped session fence")
        }
        if (effect.state != AndroidHostCommandEffectState.Succeeded) {
            fail("Cleanup success did not terminally settle its exact effect")
        }
        if (nextSpec == null) {
            if (
                after.host.artifactLifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Stopped ||
                after.host.artifactLifecycle.cleanupOwners.isNotEmpty() ||
                command.phase != AndroidHostCommandPhase.Settled ||
                command.state != AndroidHostCommandState.Committed ||
                after.host.lifecycleOwnership.executionOwner != null ||
                owner in after.host.artifactLifecycle.cleanupOwners
            ) {
                fail("final Cleanup did not atomically close Stop ownership")
            }
        } else {
            val successor = after.host.effectHistories.getValue(command.ref.logicalID)
                .single { it.effectID == nextSpec.effectID }
            val expectedOwner = cleanupOwner(successor)
            if (
                after.host.artifactLifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Stopping ||
                owner in after.host.artifactLifecycle.cleanupOwners ||
                expectedOwner !in after.host.artifactLifecycle.cleanupOwners ||
                successor.state != AndroidHostCommandEffectState.Ready ||
                successor.ordinal != located.effect.ordinal + 1 ||
                successor.kind != AndroidHostCommandEffectKind.CleanupSupersededTunnel ||
                command.phase != AndroidHostCommandPhase.Dispatched ||
                command.state != AndroidHostCommandState.Running ||
                after.host.lifecycleOwnership.executionOwner?.command != command
            ) {
                fail("Cleanup successor did not retain the next exact owner")
            }
        }
    }

    private fun requireReplay(
        current: AndroidPlatformStateAuthority,
        located: Located,
        owner: AndroidTunnelArtifactOwner,
        proof: AndroidHostCommandEffectProof,
    ) {
        val effect = located.effect
        val expectedState = if (proof.outcome == AndroidHostCommandEffectProofOutcome.Succeeded) {
            AndroidHostCommandEffectState.Succeeded
        } else {
            AndroidHostCommandEffectState.FailedTerminal
        }
        if (
            effect.state != expectedState ||
            effect.lastProof?.proofID != proof.proofID ||
            effect.lastProof.outcome != proof.outcome
        ) {
            fail("Cleanup replay differs from its exact durable proof")
        }
        val session = current.tunnelSession
        if (
            session?.phase != AndroidTunnelSessionPhase.Stopped ||
            current.host.artifactLifecycle.durableCursor != session.cursor()
        ) {
            fail("Cleanup replay lost its stopped session fence")
        }
        if (proof.outcome == AndroidHostCommandEffectProofOutcome.FailedTerminal) {
            if (
                current.host.artifactLifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Failed ||
                current.host.artifactLifecycle.failureReason != proof.detail ||
                owner !in current.host.artifactLifecycle.cleanupOwners ||
                session.runtimeApply != AndroidRuntimeApplyOutcome.failed(
                    targetCoreStateVersion = owner.artifact.sourceStateVersion,
                    appliedCoreStateVersion = owner.artifact.sourceStateVersion,
                    error = requireNotNull(proof.detail),
                    recoveryRequired = true,
                )
            ) {
                fail("failed Cleanup replay lost its recovery owner")
            }
        } else if (owner in current.host.artifactLifecycle.cleanupOwners) {
            fail("successful Cleanup replay retained its released owner")
        }
    }

    private fun cleanupSpec(
        claim: AndroidHostCommandEffectClaim,
        owner: AndroidTunnelArtifactOwner,
    ) = AndroidHostDurableEffectSpec(
        effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(
            claim.commandRef,
            claim.ordinal + 1,
        ),
        kind = AndroidHostCommandEffectKind.CleanupSupersededTunnel,
        targetSession = owner.sessionCursor,
        appliedArtifact = owner.artifact,
        cleanupTarget = owner.sessionCursor,
    )

    private fun cleanupOwner(claim: AndroidHostCommandEffectClaim): AndroidTunnelArtifactOwner {
        if (
            claim.targetSession == null ||
            claim.cleanupTarget != claim.targetSession ||
            claim.appliedArtifact == null ||
            claim.desiredSession != null ||
            claim.desiredArtifact != null
        ) {
            fail("Cleanup claim does not bind one exact superseded owner")
        }
        return AndroidTunnelArtifactOwner(claim.targetSession, claim.appliedArtifact)
    }

    private fun cleanupOwner(effect: AndroidHostCommandEffect): AndroidTunnelArtifactOwner =
        if (
            effect.kind != AndroidHostCommandEffectKind.CleanupSupersededTunnel ||
            effect.targetSession == null ||
            effect.cleanupTarget != effect.targetSession ||
            effect.appliedArtifact == null ||
            effect.desiredSession != null ||
            effect.desiredArtifact != null
        ) {
            fail("Cleanup successor does not bind one exact superseded owner")
        } else {
            AndroidTunnelArtifactOwner(effect.targetSession, effect.appliedArtifact)
        }

    private fun orderedOwners(owners: Set<AndroidTunnelArtifactOwner>) = owners.sortedWith(
        compareBy<AndroidTunnelArtifactOwner>(
            { it.sessionCursor.ref.token },
            { it.sessionCursor.ref.generation },
            { it.sessionCursor.revision },
            { it.sessionCursor.updatedUnixMs },
            { it.artifact.sha256 },
            { it.artifact.sizeBytes },
            { it.artifact.sourceStateVersion.lineage },
            { it.artifact.sourceStateVersion.generation },
            { it.artifact.smartRouting },
        ),
    )

    private fun locate(
        current: AndroidPlatformStateAuthority,
        claim: AndroidHostCommandEffectClaim,
    ): Located {
        val command = current.host.commands[claim.commandRef.logicalID]
            ?.takeIf { it.ref == claim.commandRef }
            ?: fail("Cleanup Stop command is absent or stale")
        val history = current.host.effectHistories[claim.commandRef.logicalID]
            ?: fail("Cleanup effect history is absent")
        val index = history.indexOfFirst { it.effectID == claim.effectID }
        if (index < 0) fail("Cleanup effect is absent")
        val effect = history[index]
        if (
            effect.commandRef != claim.commandRef ||
            effect.kind != AndroidHostCommandEffectKind.CleanupSupersededTunnel
        ) {
            fail("Cleanup claim is rebound to another durable effect")
        }
        return Located(command, history, index, effect)
    }

    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(ref, revision, updatedAt)

    private fun AndroidPlatformStateAuthority.tunnelProjection() =
        AndroidPlatformTunnelSessionProjection(
            hostStateVersion = host.version,
            tunnelSession = tunnelSession,
            corruptTunnelSnapshot = corruptTunnelSnapshot,
        )

    private data class Located(
        val command: AndroidHostCommandRecord,
        val history: List<AndroidHostCommandEffect>,
        val index: Int,
        val effect: AndroidHostCommandEffect,
    )

    private fun fail(message: String): Nothing =
        throw AndroidPlatformStateAuthorityTransitionException(message)
}

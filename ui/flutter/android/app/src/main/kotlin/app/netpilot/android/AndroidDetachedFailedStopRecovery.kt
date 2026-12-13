package app.netpilot.android

/** Joins a failed durable Stop to a fresh, stable observation of a fully detached runtime. */
internal object AndroidDetachedFailedStopRecovery {
    fun eligible(current: AndroidPlatformStateAuthority): Boolean {
        val session = current.tunnelSession ?: return false
        if (current.corruptTunnelSnapshot != null || current.permissionRequests.isNotEmpty() ||
            session.runtimeApply.state != AndroidRuntimeApplyState.Failed || !session.runtimeApply.recoveryRequired) return false
        val ownership = current.host.lifecycleOwnership
        return ownership.reservedStop != null ||
            ownership.executionOwner?.command?.ref?.operation == AndroidHostCommandOperation.StopTunnel ||
            AndroidPlatformStoppedRuntimeRecoveryPolicy.ownerFreeStopped(current)
    }

    fun runtimeIdle(runtime: AndroidTunnelRuntimeSnapshot): Boolean =
        runtime.transition == AndroidVpnTransitionPhase.Idle && runtime.hostRuntimeActive == false &&
            runtime.ingressActive == false && runtime.controlEndpointActive == false && runtime.nativeOwnerConfirmed != true

    fun reconcile(
        repository: AndroidPlatformStateRepository,
        topology: AndroidPlatformNativeRuntimeTopologyObservationPort?,
        readRuntime: () -> AndroidTunnelRuntimeSnapshot,
        expectedStop: AndroidHostCommandRef? = null,
    ): AndroidPlatformStateAppliedAuthorityTransition? {
        val before = repository.snapshotAuthority()
        if (!eligible(before) || topology == null) return null
        val ownership = before.host.lifecycleOwnership
        val pending = ownership.reservedStop?.command ?: ownership.executionOwner?.command
        if (expectedStop != null && pending?.ref != expectedStop) return null
        if (!runtimeIdle(readRuntime())) return null
        val observed = topology.observe() as? AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner ?: return null
        return repository.applyAuthorityTransition { current ->
            val next = if (current.host.version == before.host.version) settle(current, observed.fence) else null
            if (next == null) AndroidPlatformStateAuthorityTransition.Replay(current)
            else AndroidPlatformStateAuthorityTransition.Commit(AndroidPlatformStateAuthorityCommit(
                current.host.version, AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle),
                next, nativeRuntimeTopologyFence = observed.fence,
            ), postCommitWork = null)
        }
    }

    /** A second user Stop can confirm a failed cleanup while preserving both command receipts. */
    fun admitFailedCleanupStop(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        fence: AndroidPlatformNativeRuntimeStableStateFence,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition.Commit? {
        if (current.host.artifactLifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Failed ||
            current.host.lifecycleOwnership.executionOwner?.command?.ref?.operation != AndroidHostCommandOperation.StopTunnel ||
            current.host.commands.containsKey(command.ref.logicalID) || nowUnixMs < fence.observedUnixMs) return null
        val settled = settle(current, fence) ?: return null
        // Compose the two pure changes under the original generation and artifact CAS.
        val staged = settled.copy(host = settled.host.copy(version = current.host.version))
        val receipt = AndroidPlatformStopAuthorityTransitionPolicy.completeAlreadyStoppedStop(
            staged, command, nowUnixMs = nowUnixMs,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        return receipt.copy(transaction = receipt.transaction.copy(
            expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle),
            nativeRuntimeTopologyFence = fence))
    }

    /** Also rebuilt under the SQLite transaction, which compares this exact native state again. */
    fun settle(current: AndroidPlatformStateAuthority, fence: AndroidPlatformNativeRuntimeStableStateFence): AndroidPlatformStateAuthority? {
        if (!eligible(current) || fence.state.lifecycle != AndroidPlatformNativeRuntimeDurableLifecycle.Detached ||
            fence.state.observedOwner != null || fence.state.detail != null || fence.state.activeReceiptKey != null) return null
        val session = requireNotNull(current.tunnelSession)
        val cursor = AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt)
        val at = fence.observedUnixMs
        val host = current.host
        val lifecycle = host.artifactLifecycle
        if (at < cursor.updatedUnixMs || lifecycle.durableCursor != cursor || host.version.generation == Long.MAX_VALUE) return null
        val version = host.version.copy(generation = host.version.generation + 1)
        val cleared = session.runtimeApply.copy(appliedCoreStateVersion = null, recoveryRequired = false)
        if (AndroidPlatformStoppedRuntimeRecoveryPolicy.ownerFreeStopped(current)) {
            return current.copy(host = host.copy(version = version), tunnelSession = session.copy(runtimeApply = cleared))
        }
        val owner = host.lifecycleOwnership.executionOwner ?: return null
        val waiter = host.lifecycleOwnership.reservedStop
        val stop = waiter?.command ?: owner.command
        if (stop.ref.operation != AndroidHostCommandOperation.StopTunnel ||
            host.commands[stop.ref.logicalID] != stop || stop.state.terminal || stop.updatedUnixMs > at ||
            host.commands[owner.command.ref.logicalID] != owner.command || owner.command.updatedUnixMs > at ||
            host.effectHistories[owner.command.ref.logicalID] != owner.effects ||
            host.commands.values.any { !it.state.terminal && it != stop && it != owner.command } ||
            lifecycle.epoch == Long.MAX_VALUE) return null
        val pending = host.effectHistories.values.flatten().filterNot { it.state.terminal }
        var histories = host.effectHistories
        var commands = host.commands
        val stopped = if (waiter != null) {
            val effect = pending.singleOrNull() ?: return null
            if (session.phase != AndroidTunnelSessionPhase.Active || waiter.blockingOwnerRef != owner.command.ref ||
                waiter.cleanupTargetAtReservation != cursor || stop.targetSession != cursor ||
                effect.effectID != waiter.blockingEffectID || effect.commandRef != owner.command.ref ||
                effect !in owner.effects || effect.updatedUnixMs > at ||
                !AndroidPlatformNativeServiceDispatchTicketPolicy.isNativeKind(effect.kind) ||
                effect.state !in setOf(AndroidHostCommandEffectState.Claimed, AndroidHostCommandEffectState.Unknown)) return null
            val cancelled = AndroidHostCommandEffectPolicy.cancelDetachedStopBlocker(effect, stop.ref, fence)
            histories = histories + (owner.command.ref.logicalID to owner.effects.map { if (it == effect) cancelled else it })
            commands = commands + (owner.command.ref.logicalID to owner.command.copy(
                state = AndroidHostCommandState.RejectedTerminal, phase = AndroidHostCommandPhase.Settled,
                updatedUnixMs = at, terminalUnixMs = at, resultJSON = null,
                error = AndroidHostCommandError(AndroidHostCommandErrorCode.Cancelled, "superseded by durable StopTunnel", false)))
            val successor = AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(stop.ref, cursor, at)
            requireNotNull(AndroidPlatformTunnelSessionTransitionPolicy.stopTombstone(
                AndroidPlatformTunnelSessionProjection(host.version, session, null), version, successor,
            ).tunnelSession)
        } else {
            // A terminal cleanup failure can leave the Stop command owning a historical artifact.
            if (session.phase != AndroidTunnelSessionPhase.Stopped || pending.isNotEmpty() ||
                lifecycle.operation != AndroidTunnelArtifactLifecycleOperation.Stop ||
                lifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Failed ||
                owner.effects.lastOrNull()?.let { it.state == AndroidHostCommandEffectState.FailedTerminal &&
                    it.kind in setOf(AndroidHostCommandEffectKind.StopNativeTunnel, AndroidHostCommandEffectKind.CleanupSupersededTunnel) &&
                    it.updatedUnixMs <= at } != true) return null
            session
        }
        val stoppedCursor = AndroidTunnelSessionCursor(stopped.ref, stopped.revision, stopped.updatedAt)
        val retained = AndroidTunnelArtifactLifecycle.references(lifecycle).descriptors
        return current.copy(tunnelSession = stopped.copy(runtimeApply = cleared), host = host.copy(
            version = version, tunnelPhase = AndroidTunnelSessionPhase.Stopped,
            artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStopped(stoppedCursor, retained, lifecycle.epoch + 1),
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null), effectHistories = histories,
            commands = commands + (stop.ref.logicalID to stop.copy(state = AndroidHostCommandState.Committed,
                phase = AndroidHostCommandPhase.Settled, updatedUnixMs = at, terminalUnixMs = at, resultJSON = "{}", error = null)),
        ))
    }
}

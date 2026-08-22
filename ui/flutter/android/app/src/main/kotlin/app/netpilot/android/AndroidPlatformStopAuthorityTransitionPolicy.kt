package app.netpilot.android

/** Pure full-Authority transactions for uncontended and lifecycle-contended StopTunnel paths. */
internal object AndroidPlatformStopAuthorityTransitionPolicy {
    /**
     * Returns the older notification locators that can still name the current Active cursor.
     *
     * A locator is admitted only when every retained cursor replacement between it and the
     * current session ref is one exact RestoreNativeRuntime Start. Same-ref Reload revisions are
     * deliberately transparent because notification locators name a logical session ref, not a
     * materialization revision. The current edge may still be the sole open lifecycle owner
     * (Ready, Claimed, or Unknown); all older edges must be terminally
     * committed successes. Compaction, a non-Restore producer, ambiguity, a cursor gap, or any
     * lifecycle/artifact mismatch terminates the chain instead of guessing across it.
     */
    fun notificationStopRestoreRebindTargets(
        current: AndroidPlatformStateAuthority,
    ): Set<AndroidVpnNotificationStopTarget> {
        val session = current.tunnelSession
            ?.takeIf { it.phase == AndroidTunnelSessionPhase.Active }
            ?: return emptySet()
        if (current.corruptTunnelSnapshot != null) return emptySet()

        val currentCursor = session.cursor()
        val producersBySuccessor = current.host.commands.values.flatMap { command ->
            current.host.effectHistories[command.ref.logicalID].orEmpty().mapNotNull { effect ->
                effect.desiredSession
                    ?.takeIf { effect.kind == AndroidHostCommandEffectKind.StartNativeTunnel }
                    ?.let { desired -> RestoreProducer(command, effect, desired) }
            }
        }.groupBy { it.desired.ref }
        val accepted = linkedSetOf<AndroidVpnNotificationStopTarget>()
        val visited = mutableSetOf<AndroidTunnelSessionRef>()
        var successorRef = currentCursor.ref
        var currentEdge = true

        while (visited.add(successorRef)) {
            val matching = producersBySuccessor[successorRef].orEmpty()
            if (matching.size != 1) break
            val producer = matching.single()
            if (producer.command.ref.operation != AndroidHostCommandOperation.RestoreNativeRuntime) {
                break
            }
            val history = current.host.effectHistories[producer.command.ref.logicalID].orEmpty()
            val edge = restoreEdge(producer.command, history) ?: break
            if (edge.successor.ref != successorRef) break

            val edgeAccepted = if (edge.open) {
                currentEdge && edge.successor == currentCursor &&
                    openRestoreBindsCurrent(current, edge, history)
            } else {
                true
            }
            if (!edgeAccepted) break

            accepted += AndroidVpnNotificationStopTarget.derive(
                current.host.version.lineage,
                edge.predecessor.ref,
            )
            successorRef = edge.predecessor.ref
            currentEdge = false
        }
        return accepted
    }

    /**
     * Atomically publishes the exact stopped session fence, transfers the applied artifact owner
     * into cleanup, and makes the first StopNativeTunnel effect Ready.
     */
    fun reserveActiveStop(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        stopEffectID: String,
        stoppedCursor: AndroidTunnelSessionCursor,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        val exactInFlightReplay =
            current.tunnelSession?.phase == AndroidTunnelSessionPhase.Stopped &&
                current.host.commands[command.ref.logicalID]?.ref == command.ref
        if (
            current.tunnelSession?.phase != AndroidTunnelSessionPhase.Active &&
            !exactInFlightReplay
        ) {
            fail("active Stop requires an exact active platform session")
        }
        requireNoExternalContinuation(current)
        return reserveStop(
            current,
            command,
            stopEffectID,
            stoppedCursor,
            nowUnixMs,
            clearPermissionRequests = false,
        )
    }

    /** Cancels only the reviewed first pure preparation; native absence shares the final Host CAS. */
    fun cancelPreparingStart(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        stopEffectID: String,
        stoppedCursor: AndroidTunnelSessionCursor,
        reviewed: AndroidPreparingStartCancellationReview,
        ownerFree: AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        AndroidPreparingStartCancellation.requireExact(current, reviewed)
        AndroidPreparingStartCancellation.requireNativeAbsence(ownerFree.fence)
        check(command.targetSession == reviewed.stoppedCursor && ownerFree.fence.observedUnixMs <= nowUnixMs) {
            "preparing Start cancellation lost its original cursor or observation time"
        }
        val transition = reserveStop(current, command, stopEffectID, stoppedCursor, nowUnixMs,
            clearPermissionRequests = false, cancelStoppedPreparation = true) as? AndroidPlatformStateAuthorityTransition.Commit
            ?: fail("preparing Start cancellation must produce one new Stop commit")
        check(transition.postCommitWork == null &&
            transition.transaction.authority.host.commands[command.ref.logicalID]?.state == AndroidHostCommandState.Committed) {
            "pure Start cancellation unexpectedly produced native work"
        }
        return transition.copy(transaction = transition.transaction.copy(nativeRuntimeTopologyFence = ownerFree.fence))
    }

    /**
     * Atomically cancels a Start that is waiting on its exact VPN permission correlation.
     *
     * The non-native permission capability, Start command, callback correlation, stopped successor,
     * and terminal Stop receipt share one Authority CAS. A callback that arrives after this commit
     * therefore has neither a live effect nor a registration it can use to resurrect native work.
     */
    fun cancelPendingPermissionStart(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        stopEffectID: String,
        stoppedCursor: AndroidTunnelSessionCursor,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        if (
            current.corruptTunnelSnapshot != null ||
            current.tunnelSession?.phase != AndroidTunnelSessionPhase.PendingPermission ||
            current.host.tunnelPhase != AndroidTunnelSessionPhase.PendingPermission ||
            current.permissionRequests.size != 1
        ) {
            fail("pending-permission Stop requires one exact durable permission continuation")
        }
        return reserveStop(
            current,
            command,
            stopEffectID,
            stoppedCursor,
            nowUnixMs,
            clearPermissionRequests = true,
        )
    }

    private fun reserveStop(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        stopEffectID: String,
        stoppedCursor: AndroidTunnelSessionCursor,
        nowUnixMs: Long,
        clearPermissionRequests: Boolean,
        cancelStoppedPreparation: Boolean = false,
    ): AndroidPlatformStateAuthorityTransition {
        requireNewStopCommand(command)
        val contended = current.host.lifecycleOwnership.executionOwner != null ||
            current.host.lifecycleOwnership.reservedStop != null
        val transitionNow = if (contended) takeoverTime(current, nowUnixMs) else nowUnixMs
        val exactStoppedCursor = if (transitionNow == nowUnixMs) {
            stoppedCursor
        } else {
            AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
                command.ref,
                requireNotNull(command.targetSession),
                transitionNow,
            )
        }
        val candidate = if (contended) {
            AndroidHostDurableAggregatePolicy.planStop(
                aggregate = current.host,
                stop = AndroidHostLifecycleIntent(
                    commandRef = command.ref,
                    canonicalPayload = command.canonicalPayload,
                    expectedTunnel = command.targetSession,
                ),
                stoppedCursor = exactStoppedCursor,
                cancellationEvidence = AndroidHostDurableStopCancellationEvidence(
                    proofID = AndroidPlatformHostCommandIdentityPolicy
                        .stopTakeoverCancellationProofID(command.ref),
                    externalWitnessID = AndroidPlatformHostCommandIdentityPolicy
                        .stopTakeoverCancellationWitnessID(command.ref),
                    detail = "durable Stop superseded a cancellable lifecycle effect",
                    observedUnixMs = transitionNow,
                ),
                nowUnixMs = transitionNow,
            )
        } else {
            AndroidHostDurableAggregatePolicy.reserveAndBeginStop(
                aggregate = current.host,
                command = command,
                stopEffectID = stopEffectID,
                stoppedCursor = exactStoppedCursor,
                nowUnixMs = nowUnixMs,
            )
        }
        val projection = if (cancelStoppedPreparation) {
            // A cancelled pure prepare still projects its pre-Start Stopped session. Advance only
            // this exact fence; ordinary Stop cannot replace an already-stopped session.
            val previous = current.tunnelSession
                ?.takeIf { it.phase == AndroidTunnelSessionPhase.Stopped &&
                    it.cursor() == command.targetSession && candidate.next.tunnelPhase == AndroidTunnelSessionPhase.Stopped }
                ?: fail("pure preparation cancellation lost its original stopped projection")
            AndroidPlatformTunnelSessionProjection(candidate.next.version,
                previous.copy(ref = exactStoppedCursor.ref, revision = exactStoppedCursor.revision,
                    updatedAt = exactStoppedCursor.updatedUnixMs), null)
        } else if (candidate.next.tunnelPhase == AndroidTunnelSessionPhase.Stopped) {
            AndroidPlatformTunnelSessionTransitionPolicy.stopTombstone(
                current = current.tunnelProjection(),
                committedHostStateVersion = candidate.next.version,
                stoppedCursor = exactStoppedCursor,
            )
        } else {
            AndroidPlatformTunnelSessionProjection(
                hostStateVersion = candidate.next.version,
                tunnelSession = current.tunnelSession,
                corruptTunnelSnapshot = current.corruptTunnelSnapshot,
            )
        }
        val next = joinedAuthority(
            current,
            candidate.next,
            projection,
            permissionRequests = if (clearPermissionRequests) {
                emptyList()
            } else {
                current.permissionRequests
            },
        )
        val wakeEffectID = when (val plan = candidate.lifecyclePlan) {
            is AndroidHostLifecycleOwnershipPlan.StopTakeover -> plan.firstStopEffect?.effectID
            is AndroidHostLifecycleOwnershipPlan.ReserveStop,
            is AndroidHostLifecycleOwnershipPlan.WaitForNativeConvergence,
            is AndroidHostLifecycleOwnershipPlan.ResumeForReservedStopConvergence,
            -> null
            else -> stopEffectID.takeIf { !contended }
        }
        return finish(
            current = current,
            candidate = candidate,
            authority = next,
            wakeEffectID = wakeEffectID,
        )
    }

    /**
     * Promotes one durable Stop waiter after its exact native blocker has converged.
     * Claimed/Unknown native work remains a read-only wait; terminal or unclaimed work is taken
     * over in one Authority CAS and the first Stop cleanup capability is released only afterward.
     */
    fun promoteReservedStop(
        current: AndroidPlatformStateAuthority,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        requireNoExternalContinuation(current)
        val waiter = current.host.lifecycleOwnership.reservedStop
            ?: return AndroidPlatformStateAuthorityTransition.Replay(current)
        val transitionNow = takeoverTime(current, nowUnixMs)
        val plannedStoppedCursor = AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
            waiter.command.ref,
            waiter.cleanupTargetAtReservation,
            transitionNow,
        )
        val candidate = AndroidHostDurableAggregatePolicy.planStop(
            aggregate = current.host,
            stop = AndroidHostLifecycleIntent(
                commandRef = waiter.command.ref,
                canonicalPayload = waiter.command.canonicalPayload,
                expectedTunnel = waiter.command.targetSession,
            ),
            stoppedCursor = plannedStoppedCursor,
            cancellationEvidence = AndroidHostDurableStopCancellationEvidence(
                proofID = AndroidPlatformHostCommandIdentityPolicy
                    .stopTakeoverCancellationProofID(waiter.command.ref),
                externalWitnessID = AndroidPlatformHostCommandIdentityPolicy
                    .stopTakeoverCancellationWitnessID(waiter.command.ref),
                detail = "durable Stop superseded a converged lifecycle effect",
                observedUnixMs = transitionNow,
            ),
            nowUnixMs = transitionNow,
        )
        if (!candidate.changed) return AndroidPlatformStateAuthorityTransition.Replay(current)
        val plan = candidate.lifecyclePlan as? AndroidHostLifecycleOwnershipPlan.StopTakeover
            ?: fail("Reserved Stop promotion did not produce an exact takeover plan")
        val stoppedCursor = candidate.next.artifactLifecycle.durableCursor
            ?.takeIf { candidate.next.tunnelPhase == AndroidTunnelSessionPhase.Stopped }
            ?: fail("Reserved Stop promotion omitted its stopped artifact cursor")
        val projection = AndroidPlatformTunnelSessionTransitionPolicy.stopTombstone(
            current = current.tunnelProjection(),
            committedHostStateVersion = candidate.next.version,
            stoppedCursor = stoppedCursor,
        )
        return finish(
            current = current,
            candidate = candidate,
            authority = joinedAuthority(current, candidate.next, projection),
            wakeEffectID = plan.firstStopEffect?.effectID,
        )
    }

    /** Writes a durable committed receipt when the exact requested tunnel is already stopped. */
    fun completeAlreadyStoppedStop(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        resultJSON: String = "{}",
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition = completeAlreadyStoppedStopWithRecovery(
        current, command, resultJSON, nowUnixMs, ownerFreeRecovery = null,
    )

    /** Separate entry keeps existing connected-test/default-argument bytecode linkable. */
    fun completeAlreadyStoppedStopWithRecovery(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        resultJSON: String = "{}",
        nowUnixMs: Long,
        ownerFreeRecovery: AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner?,
    ): AndroidPlatformStateAuthorityTransition {
        requireNewStopCommand(command)
        requireNoExternalContinuation(current)
        val session = current.tunnelSession
            ?.takeIf { it.phase == AndroidTunnelSessionPhase.Stopped }
            ?: fail("already-stopped Stop requires an exact stopped platform session")
        if (command.targetSession != session.cursor()) {
            fail("already-stopped Stop command does not bind the current stopped cursor")
        }
        val candidate = AndroidHostDurableAggregatePolicy.reserveAndCompleteStoppedStop(
            aggregate = current.host,
            command = command,
            resultJSON = resultJSON,
            nowUnixMs = nowUnixMs,
        )
        val retained = current.copy(
            host = candidate.next,
            dedupeFloorUnixMs = candidate.next.dedupeFloorUnixMs,
        )
        val recoveryRequired = AndroidPlatformStoppedRuntimeRecoveryPolicy.needsReconciliation(current)
        val next = if (recoveryRequired) {
            AndroidPlatformStoppedRuntimeRecoveryPolicy.settleExplicitOwnerFreeStop(
                current,
                retained,
                ownerFreeRecovery ?: fail("stopped recovery requires an explicit disconnect with proven native owner absence"),
            )
        } else {
            retained
        }
        val transition = finish(
            current = current,
            candidate = candidate,
            authority = next,
            wakeEffectID = null,
        )
        return if (recoveryRequired && transition is AndroidPlatformStateAuthorityTransition.Commit) {
            transition.copy(transaction = transition.transaction.copy(nativeRuntimeTopologyFence = ownerFreeRecovery?.fence))
        } else {
            transition
        }
    }

    /**
     * Commits exact native cleanup proof. The Host aggregate removes the sole cleanup owner,
     * transitions Stopping to Stopped, terminally commits the Stop command, and releases lifecycle
     * execution ownership in that same HostVersion CAS.
     */
    fun completeNativeStopSuccess(
        current: AndroidPlatformStateAuthority,
        proof: AndroidHostCommandEffectProof,
        commandFence: AndroidHostCommandRecord,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        requireNoExternalContinuation(current)
        requireNativeStopProof(current, proof, commandFence)
        val candidate = AndroidHostDurableAggregatePolicy.settleAndComplete(
            aggregate = current.host,
            effectID = proof.claim.effectID,
            proof = proof,
            expectedCommand = commandFence,
            resultJSON = "{}",
            nowUnixMs = nowUnixMs,
        )
        val next = AndroidPlatformStoppedRuntimeRecoveryPolicy.settleSuccessfulCleanup(
            current,
            current.copy(
                host = candidate.next,
                dedupeFloorUnixMs = candidate.next.dedupeFloorUnixMs,
            ),
            proof,
        )
        if (candidate.changed) {
            val durable = next.host.commands[commandFence.ref.logicalID]
            if (
                next.host.artifactLifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Stopped ||
                next.host.artifactLifecycle.cleanupOwners.isNotEmpty() ||
                durable?.state != AndroidHostCommandState.Committed ||
                next.host.lifecycleOwnership.executionOwner != null
            ) {
                fail("native Stop success did not close cleanup, command, and ownership atomically")
            }
        }
        return finish(
            current = current,
            candidate = candidate,
            authority = next,
            wakeEffectID = null,
        )
    }

    private fun finish(
        current: AndroidPlatformStateAuthority,
        candidate: AndroidHostDurableCasCandidate,
        authority: AndroidPlatformStateAuthority,
        wakeEffectID: String?,
    ): AndroidPlatformStateAuthorityTransition {
        if (!candidate.changed) {
            if (authority != current) fail("Stop replay differs from the complete durable Authority")
            return AndroidPlatformStateAuthorityTransition.Replay(current)
        }
        if (
            candidate.expectedVersion != current.host.version ||
            candidate.expectedArtifactFence !=
            AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle)
        ) {
            fail("Stop Host candidate does not bind the exact current Authority fence")
        }
        val transaction = AndroidPlatformStateAuthorityCommit(
            expectedHostStateVersion = candidate.expectedVersion,
            expectedArtifactFence = candidate.expectedArtifactFence,
            authority = authority,
            artifactWrites = emptyList(),
        )
        val work = wakeEffectID?.let { effectID ->
            val effect = authority.host.effectHistories.values.flatten()
                .singleOrNull { it.effectID == effectID }
                ?: fail("Stop post-commit effect is absent")
            AndroidPlatformStatePostCommitWorkTicket(
                committedHostStateVersion = authority.host.version,
                commandRef = effect.commandRef,
                effectID = effect.effectID,
                kind = effect.kind,
            )
        }
        return AndroidPlatformStateAuthorityTransition.Commit(transaction, work)
    }

    private fun joinedAuthority(
        current: AndroidPlatformStateAuthority,
        host: AndroidHostDurableAggregate,
        projection: AndroidPlatformTunnelSessionProjection,
        permissionRequests: List<AndroidVpnPermissionRequestRegistration> = current.permissionRequests,
    ): AndroidPlatformStateAuthority {
        if (projection.hostStateVersion != host.version) {
            fail("Stop session projection and Host candidate versions disagree")
        }
        return AndroidPlatformStateAuthority(
            host = host,
            tunnelSession = projection.tunnelSession,
            corruptTunnelSnapshot = projection.corruptTunnelSnapshot,
            preferences = current.preferences,
            permissionRequests = permissionRequests,
            dedupeFloorUnixMs = host.dedupeFloorUnixMs,
        )
    }

    private fun requireNewStopCommand(command: AndroidHostCommandRecord) {
        if (
            command.ref.operation != AndroidHostCommandOperation.StopTunnel ||
            command.phase != AndroidHostCommandPhase.Preparing ||
            command.state != AndroidHostCommandState.Running ||
            command.targetSession == null ||
            command.terminalUnixMs != null ||
            command.resultJSON != null ||
            command.error != null
        ) {
            fail("Stop reservation command shape is invalid")
        }
    }

    private fun requireNoExternalContinuation(current: AndroidPlatformStateAuthority) {
        if (current.corruptTunnelSnapshot != null || current.permissionRequests.isNotEmpty()) {
            fail("Stop transition cannot retain corrupt evidence or a permission continuation")
        }
    }

    private fun requireNativeStopProof(
        current: AndroidPlatformStateAuthority,
        proof: AndroidHostCommandEffectProof,
        commandFence: AndroidHostCommandRecord,
    ) {
        val stopped = current.tunnelSession
            ?.takeIf { it.phase == AndroidTunnelSessionPhase.Stopped }
            ?: fail("native Stop proof has no stopped session fence")
        val claim = proof.claim
        val releasedOwner = claim.appliedArtifact?.let { descriptor ->
            claim.cleanupTarget?.let { cursor -> AndroidTunnelArtifactOwner(cursor, descriptor) }
        }
        val durable = current.host.commands[commandFence.ref.logicalID]
            ?: fail("native Stop proof command is absent")
        val durableEffect = current.host.effectHistories[commandFence.ref.logicalID]
            .orEmpty()
            .singleOrNull { it.effectID == claim.effectID }
            ?: fail("native Stop proof effect is absent")
        val cleanupIsOpen =
            current.host.artifactLifecycle.phase == AndroidTunnelArtifactLifecyclePhase.Stopping &&
                releasedOwner in current.host.artifactLifecycle.cleanupOwners
        val cleanupIsExactReplay =
            current.host.artifactLifecycle.phase == AndroidTunnelArtifactLifecyclePhase.Stopped &&
                current.host.artifactLifecycle.cleanupOwners.isEmpty() &&
                durableEffect.state == AndroidHostCommandEffectState.Succeeded &&
                durable.state == AndroidHostCommandState.Committed
        val cleanupTarget = claim.cleanupTarget
        val commandTarget = commandFence.targetSession
        if (
            claim.kind != AndroidHostCommandEffectKind.StopNativeTunnel ||
            proof.outcome != AndroidHostCommandEffectProofOutcome.Succeeded ||
            cleanupTarget == null ||
            commandTarget == null ||
            proof.cleanupTarget != cleanupTarget ||
            proof.desiredArtifact != null ||
            claim.commandRef != commandFence.ref ||
            claim.targetSession != cleanupTarget ||
            cleanupTarget.ref != commandTarget.ref ||
            claim.desiredSession != stopped.cursor() ||
            releasedOwner == null ||
            (!cleanupIsOpen && !cleanupIsExactReplay) ||
            commandFence.ref.operation != AndroidHostCommandOperation.StopTunnel ||
            commandFence.phase != AndroidHostCommandPhase.Dispatched ||
            commandFence.state != AndroidHostCommandState.Running ||
            durable.ref != commandFence.ref ||
            durable.canonicalPayload != commandFence.canonicalPayload ||
            durable.targetSession != commandFence.targetSession
        ) {
            fail("native Stop success does not bind its exact command, stopped fence, and cleanup owner")
        }
    }

    private fun AndroidPlatformStateAuthority.tunnelProjection() =
        AndroidPlatformTunnelSessionProjection(
            hostStateVersion = host.version,
            tunnelSession = tunnelSession,
            corruptTunnelSnapshot = corruptTunnelSnapshot,
        )

    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(
        ref = ref,
        revision = revision,
        updatedUnixMs = updatedAt,
    )

    private fun restoreEdge(
        command: AndroidHostCommandRecord,
        history: List<AndroidHostCommandEffect>,
    ): RestoreEdge? {
        if (
            command.ref.operation != AndroidHostCommandOperation.RestoreNativeRuntime ||
            command.targetSession == null ||
            history.size != 1
        ) {
            return null
        }
        val effect = history.single()
        val predecessor = command.targetSession
        val successor = effect.desiredSession ?: return null
        val artifact = effect.desiredArtifact ?: return null
        val deterministic = runCatching {
            AndroidPlatformHostCommandIdentityPolicy.runtimeRecoveryDesiredCursor(
                command = command.ref,
                current = predecessor,
                nowUnixMs = successor.updatedUnixMs,
            )
        }.getOrNull()
        if (
            effect.effectID != AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 1) ||
            effect.ordinal != 1L ||
            effect.commandRef != command.ref ||
            effect.kind != AndroidHostCommandEffectKind.StartNativeTunnel ||
            effect.targetSession != predecessor ||
            effect.appliedArtifact != null ||
            effect.cleanupTarget != null ||
            deterministic != successor
        ) {
            return null
        }

        val open = !effect.state.terminal
        val commandShapeMatches = if (open) {
            command.phase == AndroidHostCommandPhase.Dispatched &&
                command.state == AndroidHostCommandState.Running &&
                command.terminalUnixMs == null &&
                command.resultJSON == null &&
                command.error == null &&
                effect.state in OPEN_RESTORE_EFFECT_STATES &&
                effect.terminalUnixMs == null
        } else {
            command.phase == AndroidHostCommandPhase.Settled &&
                command.state == AndroidHostCommandState.Committed &&
                command.terminalUnixMs != null &&
                command.resultJSON != null &&
                command.error == null &&
                effect.state == AndroidHostCommandEffectState.Succeeded &&
                effect.terminalUnixMs != null &&
                effect.lastProof?.outcome == AndroidHostCommandEffectProofOutcome.Succeeded &&
                effect.lastProof.desiredArtifact == artifact &&
                effect.lastProof.nativeRuntimeFenceFingerprint != null
        }
        if (!commandShapeMatches) return null
        return RestoreEdge(predecessor, successor, artifact, effect, open)
    }

    private fun openRestoreBindsCurrent(
        current: AndroidPlatformStateAuthority,
        edge: RestoreEdge,
        history: List<AndroidHostCommandEffect>,
    ): Boolean {
        val owner = current.host.lifecycleOwnership.executionOwner ?: return false
        if (owner.command.ref != edge.effect.commandRef || owner.effects != history) return false
        val lifecycle = current.host.artifactLifecycle
        val desiredOwner = AndroidTunnelArtifactOwner(edge.successor, edge.artifact)
        val predecessorOwner = AndroidTunnelArtifactOwner(edge.predecessor, edge.artifact)
        val expectedPhase = when (edge.effect.state) {
            AndroidHostCommandEffectState.Ready -> AndroidTunnelArtifactLifecyclePhase.Recovering
            AndroidHostCommandEffectState.Claimed -> AndroidTunnelArtifactLifecyclePhase.Applying
            AndroidHostCommandEffectState.Unknown -> AndroidTunnelArtifactLifecyclePhase.Unknown
            else -> return false
        }
        val historicalOwnerMatches = if (edge.effect.state == AndroidHostCommandEffectState.Ready) {
            if (edge.effect.lastProof?.outcome == AndroidHostCommandEffectProofOutcome.RuntimeLost) {
                lifecycle.applied == null && lifecycle.rollback == null
            } else {
                lifecycle.applied == predecessorOwner && lifecycle.rollback == predecessorOwner
            }
        } else {
            lifecycle.applied == null && lifecycle.rollback == null
        }
        return lifecycle.phase == expectedPhase &&
            lifecycle.durableCursor == edge.successor &&
            lifecycle.operation == AndroidTunnelArtifactLifecycleOperation.Start &&
            lifecycle.transitionBaseCursor == edge.predecessor &&
            lifecycle.prepared == null &&
            lifecycle.desired == desiredOwner &&
            lifecycle.cleanupOwners.isEmpty() &&
            historicalOwnerMatches &&
            currentSessionBindsOpenRestore(current, desiredOwner)
    }

    private fun currentSessionBindsOpenRestore(
        current: AndroidPlatformStateAuthority,
        owner: AndroidTunnelArtifactOwner,
    ): Boolean {
        val session = current.tunnelSession ?: return false
        val runtime = session.runtimeApply
        val runtimeMatches = runtime.targetCoreStateVersion == owner.artifact.sourceStateVersion &&
            (
                runtime.state == AndroidRuntimeApplyState.Pending ||
                    (runtime.state == AndroidRuntimeApplyState.Failed && runtime.recoveryRequired)
            )
        return session.phase == AndroidTunnelSessionPhase.Active &&
            session.cursor() == owner.sessionCursor &&
            session.configHash == owner.artifact.sha256 &&
            session.configCoreStateVersion == owner.artifact.sourceStateVersion &&
            session.smartRouting == owner.artifact.smartRouting &&
            !session.profileID.isNullOrBlank() &&
            session.clashPort in 0..65535 &&
            runtimeMatches
    }

    private fun takeoverTime(
        current: AndroidPlatformStateAuthority,
        nowUnixMs: Long,
    ): Long {
        if (nowUnixMs <= 0) fail("Stop transition clock is not positive")
        val blocker = current.host.lifecycleOwnership.executionOwner?.effects
            ?.singleOrNull { !it.state.terminal }
        if (blocker?.state != AndroidHostCommandEffectState.Ready || blocker.updatedUnixMs < nowUnixMs) {
            return nowUnixMs
        }
        if (blocker.updatedUnixMs == Long.MAX_VALUE) fail("Stop takeover clock overflows")
        return blocker.updatedUnixMs + 1
    }

    private fun fail(message: String): Nothing =
        throw AndroidPlatformStateAuthorityTransitionException(message)

    private data class RestoreProducer(
        val command: AndroidHostCommandRecord,
        val effect: AndroidHostCommandEffect,
        val desired: AndroidTunnelSessionCursor,
    )

    private data class RestoreEdge(
        val predecessor: AndroidTunnelSessionCursor,
        val successor: AndroidTunnelSessionCursor,
        val artifact: AndroidTunnelArtifactDescriptor,
        val effect: AndroidHostCommandEffect,
        val open: Boolean,
    )

    private val OPEN_RESTORE_EFFECT_STATES = setOf(
        AndroidHostCommandEffectState.Ready,
        AndroidHostCommandEffectState.Claimed,
        AndroidHostCommandEffectState.Unknown,
    )
}

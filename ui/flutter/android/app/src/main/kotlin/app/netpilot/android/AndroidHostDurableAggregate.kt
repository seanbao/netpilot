package app.netpilot.android

/**
 * Storage-neutral durable Host aggregate.
 *
 * One encoded/CAS unit owns command history, retained multi-effect histories, lifecycle execution
 * ownership, one optional Reserved Stop waiter, and the exact artifact owner fence. No function in
 * this file performs I/O or invokes an external effect.
 */
internal data class AndroidHostDurableAggregate(
    val version: AndroidHostStateVersion,
    val commands: Map<String, AndroidHostCommandRecord>,
    val effectHistories: Map<String, List<AndroidHostCommandEffect>>,
    val lifecycleOwnership: AndroidHostLifecycleOwnershipSnapshot,
    val artifactLifecycle: AndroidTunnelArtifactLifecycleState,
    val tunnelPhase: AndroidTunnelSessionPhase?,
    /** Greatest command creation time that has been irreversibly evicted. */
    val dedupeFloorUnixMs: Long = 0,
    /** Greatest effect creation time that has been irreversibly evicted. */
    val effectHistoryFloorUnixMs: Long = 0,
) {
    init {
        AndroidHostDurableAggregatePolicy.validate(this)
    }
}

internal enum class AndroidHostDurableMutationKind {
    Replay,
    ReserveAndEnqueue,
    EnqueueEffect,
    ClaimEffect,
    ReleaseClaimNotApplied,
    ExpireEffectToUnknown,
    ResolveUnknownEffect,
    ResolveSupersededProcessClaim,
    SettleEffect,
    SettleAndEnqueue,
    SettleAndComplete,
    CompleteCommand,
    ReserveAndComplete,
    ReserveStop,
    PromoteStop,
    ReserveSnapshotPending,
    PromoteSnapshotPending,
}

/** Exact effect inputs passed to the existing outbox sequence policy. */
internal data class AndroidHostDurableEffectSpec(
    val effectID: String,
    val kind: AndroidHostCommandEffectKind,
    val targetSession: AndroidTunnelSessionCursor? = null,
    val desiredSession: AndroidTunnelSessionCursor? = null,
    val desiredArtifact: AndroidTunnelArtifactDescriptor? = null,
    val appliedArtifact: AndroidTunnelArtifactDescriptor? = null,
    val cleanupTarget: AndroidTunnelSessionCursor? = null,
)

internal data class AndroidHostDurableStopCancellationEvidence(
    val proofID: String,
    val externalWitnessID: String,
    val detail: String,
    val observedUnixMs: Long,
)

/**
 * A single compare-and-set candidate. [expectedArtifactFence] is checked with [expectedVersion].
 * [changed] false is a durable replay and must not issue a write or release an external effect.
 */
internal data class AndroidHostDurableCasCandidate(
    val expectedVersion: AndroidHostStateVersion,
    val expectedArtifactFence: AndroidTunnelArtifactOwnerFence,
    val next: AndroidHostDurableAggregate,
    val nextArtifactReferences: AndroidTunnelArtifactReferenceSet,
    val mutation: AndroidHostDurableMutationKind,
    val changed: Boolean,
    val claim: AndroidHostCommandEffectClaim? = null,
    val lifecyclePlan: AndroidHostLifecycleOwnershipPlan? = null,
) {
    init {
        require(next.version.sameLineage(expectedVersion)) { "Host aggregate CAS changes lineage" }
        if (changed) {
            require(expectedVersion.generation < Long.MAX_VALUE) { "Host aggregate CAS version overflows" }
            require(next.version.generation == expectedVersion.generation + 1) {
                "Host aggregate CAS candidate does not advance exactly once"
            }
        } else {
            require(next.version == expectedVersion) { "Host aggregate replay changes version" }
            require(mutation == AndroidHostDurableMutationKind.Replay) {
                "unchanged Host aggregate candidate is not a replay"
            }
            require(claim == null) { "Host aggregate replay releases a claim" }
        }
        require(nextArtifactReferences == AndroidTunnelArtifactLifecycle.references(next.artifactLifecycle)) {
            "Host aggregate candidate artifact references are stale"
        }
    }
}

internal class AndroidHostDurableAggregateException(message: String) : IllegalStateException(message)

internal object AndroidHostDurableAggregatePolicy {
    fun validate(aggregate: AndroidHostDurableAggregate) {
        // AndroidTunnelArtifactLifecycleState validates its complete phase/owner shape at decode.
        validateTunnelProjection(aggregate)
        validateCommandsAndEffects(aggregate)
        validateOwnership(aggregate)
        validateActiveArtifactReferences(aggregate)
    }

    fun reserveAndEnqueue(
        aggregate: AndroidHostDurableAggregate,
        command: AndroidHostCommandRecord,
        firstEffect: AndroidHostDurableEffectSpec?,
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        validate(aggregate)
        validateNow(nowUnixMs)
        aggregate.commands[command.ref.logicalID]?.let { existing ->
            if (sameCommandIdentity(existing, command)) return replay(aggregate)
            fail("Host command logical ID is already bound to different content")
        }
        requireExecutableReservation(command)
        val base = compactForCommandAdmission(
            aggregate = aggregate,
            command = command,
            effectCreatedUnixMs = nowUnixMs.takeIf { firstEffect != null },
        )
        val history = if (firstEffect == null) {
            emptyList()
        } else {
            listOf(planEffect(emptyList(), firstEffect, command.ref, nowUnixMs))
        }
        val stagedCommand = history.singleOrNull()?.let { effect ->
            commandForOpenEffect(command, effect, nowUnixMs)
        } ?: command
        val lifecycleCommand = requiresLifecycleOwnership(stagedCommand, history)
        val ownershipPlan = if (lifecycleCommand) {
            lifecycleAcquirePlan(base, stagedCommand, history, nowUnixMs)
        } else {
            null
        }
        var nextArtifact = base.artifactLifecycle
        if (history.singleOrNull()?.kind in NATIVE_APPLY_EFFECTS) {
            val first = requireNotNull(history.single())
            nextArtifact = if (
                command.ref.operation == AndroidHostCommandOperation.RestoreNativeRuntime &&
                first.kind == AndroidHostCommandEffectKind.StartNativeTunnel
            ) {
                AndroidTunnelArtifactLifecycle.beginStableRuntimeRecovery(
                    state = nextArtifact,
                    desiredOwner = AndroidTunnelArtifactOwner(
                        requireNotNull(first.desiredSession),
                        requireNotNull(first.desiredArtifact),
                    ),
                )
            } else {
                dispatchNativeEffect(nextArtifact, first)
            }
        }
        val nextCommands = base.commands + (command.ref.logicalID to stagedCommand)
        val nextEffects = base.effectHistories + (command.ref.logicalID to history)
        val ownership = if (lifecycleCommand) {
            AndroidHostLifecycleOwnershipSnapshot(AndroidHostLifecycleOwner(stagedCommand, history), null)
        } else {
            base.lifecycleOwnership
        }
        val next = base.next(
            commands = nextCommands,
            effectHistories = nextEffects,
            lifecycleOwnership = ownership,
            artifactLifecycle = nextArtifact,
            tunnelPhase = phaseAfterEffect(
                nextArtifact,
                history.singleOrNull(),
            ),
        )
        return changed(
            base,
            next,
            AndroidHostDurableMutationKind.ReserveAndEnqueue,
            lifecyclePlan = ownershipPlan,
        )
    }

    /**
     * Persists a Core snapshot obligation while another lifecycle command still owns execution.
     *
     * This is the only permitted owner-free, non-terminal lifecycle row. It deliberately has no
     * effect yet: promotion acquires the exact then-current owner and creates ordinal one in the
     * same later CAS. A higher snapshot may supersede the one existing pending watermark.
     */
    fun reserveSnapshotPending(
        aggregate: AndroidHostDurableAggregate,
        command: AndroidHostCommandRecord,
        superseded: AndroidHostCommandRecord? = null,
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        validate(aggregate)
        validateNow(nowUnixMs)
        requireSnapshotPending(command, emptyList())
        aggregate.commands[command.ref.logicalID]?.let { existing ->
            if (sameCommandIdentity(existing, command)) return replay(aggregate)
            fail("snapshot pending logical ID is already bound to different content")
        }
        val retainedPending = aggregate.snapshotPendingCommands()
        if (superseded == null) {
            if (retainedPending.isNotEmpty()) fail("snapshot pending high-watermark already exists")
        } else if (retainedPending.singleOrNull() != superseded) {
            fail("snapshot pending supersession fence is stale")
        }
        if (superseded?.targetSession != null && superseded.targetSession != command.targetSession) {
            fail("snapshot pending supersession crosses tunnel sessions")
        }

        val base = compactForCommandAdmission(aggregate, command, effectCreatedUnixMs = null)
        var commands = base.commands
        superseded?.let { previous ->
            val durable = commands[previous.ref.logicalID]
            if (durable != previous || base.effectHistories[previous.ref.logicalID] != emptyList<AndroidHostCommandEffect>()) {
                fail("snapshot pending supersession target changed during admission")
            }
            commands = commands + (
                previous.ref.logicalID to completedRecord(
                    previous,
                    SNAPSHOT_SUPERSEDED_RESULT,
                    error = null,
                    nowUnixMs = nowUnixMs,
                )
            )
        }
        commands = commands + (command.ref.logicalID to command)
        val effects = base.effectHistories + (command.ref.logicalID to emptyList())
        val next = base.next(
            commands = commands,
            effectHistories = effects,
            lifecycleOwnership = base.lifecycleOwnership.rebind(commands, effects),
        )
        return changed(base, next, AndroidHostDurableMutationKind.ReserveSnapshotPending)
    }

    /** Atomically promotes the one owner-free snapshot obligation into ordinary outbox work. */
    fun promoteSnapshotPending(
        aggregate: AndroidHostDurableAggregate,
        expectedCommand: AndroidHostCommandRecord,
        firstEffect: AndroidHostDurableEffectSpec,
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        validate(aggregate)
        validateNow(nowUnixMs)
        requireSnapshotPending(expectedCommand, emptyList())
        if (aggregate.snapshotPendingCommands().singleOrNull() != expectedCommand) {
            fail("snapshot pending promotion fence is stale")
        }
        val base = compactForRetainedEffectAdmission(aggregate, nowUnixMs)
        val durable = base.commands[expectedCommand.ref.logicalID]
        if (durable != expectedCommand || base.effectHistories[expectedCommand.ref.logicalID] != emptyList<AndroidHostCommandEffect>()) {
            fail("snapshot pending promotion lost its exact durable row")
        }
        val promoted = expectedCommand.copy(
            state = AndroidHostCommandState.Running,
            updatedUnixMs = maxOf(nowUnixMs, expectedCommand.updatedUnixMs),
        )
        val effect = planEffect(emptyList(), firstEffect, promoted.ref, nowUnixMs)
        val history = listOf(effect)
        val staged = commandForOpenEffect(promoted, effect, nowUnixMs)
        val plan = lifecycleAcquirePlan(base, staged, history, nowUnixMs)
        val commands = base.commands + (staged.ref.logicalID to staged)
        val effects = base.effectHistories + (staged.ref.logicalID to history)
        val ownership = AndroidHostLifecycleOwnershipSnapshot(
            AndroidHostLifecycleOwner(staged, history),
            null,
        )
        val next = base.next(
            commands = commands,
            effectHistories = effects,
            lifecycleOwnership = ownership,
        )
        return changed(
            base,
            next,
            AndroidHostDurableMutationKind.PromoteSnapshotPending,
            lifecyclePlan = plan,
        )
    }

    fun enqueueEffect(
        aggregate: AndroidHostDurableAggregate,
        commandRef: AndroidHostCommandRef,
        spec: AndroidHostDurableEffectSpec,
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        validate(aggregate)
        validateNow(nowUnixMs)
        val command = aggregate.commands[commandRef.logicalID]
            ?: fail("effect command is absent from Host history")
        if (command.ref != commandRef || command.state.terminal) {
            fail("effect command is stale or terminal")
        }
        val base = compactForRetainedEffectAdmission(aggregate, nowUnixMs)
        val history = base.effectHistories[commandRef.logicalID].orEmpty()
        val nextEffect = planEffect(history, spec, commandRef, nowUnixMs)
        val nextHistory = history + nextEffect
        val durableCommand = base.commands.getValue(commandRef.logicalID)
        val stagedCommand = commandForOpenEffect(durableCommand, nextEffect, nowUnixMs)
        if (
            requiresLifecycleOwnership(durableCommand, nextHistory) &&
            base.lifecycleOwnership.executionOwner?.command?.ref != commandRef
        ) {
            fail("effect command is not the lifecycle execution owner")
        }
        var nextArtifact = base.artifactLifecycle
        if (nextEffect.kind in NATIVE_APPLY_EFFECTS) {
            nextArtifact = dispatchNativeEffect(nextArtifact, nextEffect)
        }
        val nextCommands = base.commands + (commandRef.logicalID to stagedCommand)
        val nextEffects = base.effectHistories + (commandRef.logicalID to nextHistory)
        val next = base.next(
            commands = nextCommands,
            effectHistories = nextEffects,
            lifecycleOwnership = base.lifecycleOwnership.rebind(nextCommands, nextEffects),
            artifactLifecycle = nextArtifact,
            tunnelPhase = phaseAfterEffect(nextArtifact, nextEffect),
        )
        return changed(base, next, AndroidHostDurableMutationKind.EnqueueEffect)
    }

    fun claimEffect(
        aggregate: AndroidHostDurableAggregate,
        effectID: String,
        leaseOwner: String,
        leaseUntilUnixMs: Long,
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        validate(aggregate)
        val located = aggregate.locate(effectID)
        val effect = located.effect
        if (
            effect.state == AndroidHostCommandEffectState.Claimed &&
            effect.leaseOwner == leaseOwner &&
            effect.leaseUntilUnixMs == leaseUntilUnixMs
        ) {
            return replay(aggregate)
        }
        var artifact = aggregate.artifactLifecycle
        if (effect.state == AndroidHostCommandEffectState.Ready && effect.kind in NATIVE_APPLY_EFFECTS) {
            artifact = dispatchNativeEffectForRetry(artifact, effect)
        }
        val result = AndroidHostCommandEffectPolicy.claim(
            effect,
            leaseOwner,
            leaseUntilUnixMs,
            nowUnixMs,
        )
        val next = aggregate.replaceEffect(
            located,
            result.effect,
            artifactLifecycle = artifact,
            tunnelPhase = phaseAfterEffect(artifact, result.effect),
        )
        return changed(
            aggregate,
            next,
            AndroidHostDurableMutationKind.ClaimEffect,
            claim = result.claim,
        )
    }

    /**
     * Atomically returns an active, externally unaccepted claim to Ready.
     *
     * Start/Reload claim release also reverses Applying to the exact Prepared artifact ledger.
     * Stop/Cleanup/Rollback and non-native effects retain their existing owner fences because the
     * adapter proved only that this invocation was not dispatched, not that any owner disappeared.
     */
    fun releaseClaimNotApplied(
        aggregate: AndroidHostDurableAggregate,
        effectID: String,
        proof: AndroidHostCommandEffectProof,
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        validate(aggregate)
        val located = aggregate.locate(effectID)
        val settlement = AndroidHostCommandEffectPolicy.releaseClaimNotApplied(
            effect = located.effect,
            proof = proof,
            nowUnixMs = nowUnixMs,
        )
        if (settlement.effect == located.effect) return replay(aggregate)
        val artifact = restoreUndispatchedArtifactLifecycle(
            aggregate.artifactLifecycle,
            located.effect,
        )
        val next = aggregate.replaceEffect(
            located = located,
            replacement = settlement.effect,
            artifactLifecycle = artifact,
            tunnelPhase = phaseAfterEffect(artifact, settlement.effect),
        )
        return changed(
            aggregate,
            next,
            AndroidHostDurableMutationKind.ReleaseClaimNotApplied,
        )
    }

    fun expireEffectToUnknown(
        aggregate: AndroidHostDurableAggregate,
        effectID: String,
        proof: AndroidHostCommandEffectProof,
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        validate(aggregate)
        val located = aggregate.locate(effectID)
        val expired = AndroidHostCommandEffectPolicy.expireClaimToUnknown(
            located.effect,
            proof,
            nowUnixMs,
        )
        if (expired == located.effect) return replay(aggregate)
        val artifact = if (
            located.effect.kind in NATIVE_APPLY_EFFECTS &&
            aggregate.artifactLifecycle.phase == AndroidTunnelArtifactLifecyclePhase.Applying
        ) {
            AndroidTunnelArtifactLifecycle.markUnknown(aggregate.artifactLifecycle)
        } else {
            aggregate.artifactLifecycle
        }
        val next = aggregate.replaceEffect(
            located,
            expired,
            artifactLifecycle = artifact,
            tunnelPhase = phaseAfterEffect(artifact, expired),
        )
        return changed(aggregate, next, AndroidHostDurableMutationKind.ExpireEffectToUnknown)
    }

    /** Reconciles one Unknown effect and its exact artifact-owner evidence in the same CAS. */
    fun resolveUnknownEffect(
        aggregate: AndroidHostDurableAggregate,
        effectID: String,
        proof: AndroidHostCommandEffectProof,
        rollbackProof: AndroidTunnelArtifactApplyProof? = null,
        stoppedCursor: AndroidTunnelSessionCursor? = null,
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        validate(aggregate)
        val located = aggregate.locate(effectID)
        val settlement = AndroidHostCommandEffectPolicy.resolveUnknown(
            located.effect,
            proof,
            nowUnixMs,
        )
        if (settlement.effect == located.effect) return replay(aggregate)
        val artifact = resolveUnknownArtifactLifecycle(
            current = aggregate.artifactLifecycle,
            effect = located.effect,
            proof = proof,
            rollbackProof = rollbackProof,
            stoppedCursor = stoppedCursor,
        )
        val next = aggregate.replaceEffect(
            located,
            settlement.effect,
            artifactLifecycle = artifact,
            tunnelPhase = phaseAfterEffect(artifact, settlement.effect),
        )
        return changed(aggregate, next, AndroidHostDurableMutationKind.ResolveUnknownEffect)
    }

    /**
     * Returns an Unknown effect to Ready only after an exact authoritative NotApplied proof.
     *
     * Start/Reload additionally restore the pre-dispatch Prepared owner ledger. This differs from
     * [releaseClaimNotApplied]: the original lease has already expired and the lifecycle may already
     * be Unknown, so only a fresh claim-bound external observation can authorize the retry.
     */
    fun resolveUnknownNotApplied(
        aggregate: AndroidHostDurableAggregate,
        effectID: String,
        proof: AndroidHostCommandEffectProof,
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        validate(aggregate)
        val located = aggregate.locate(effectID)
        val settlement = AndroidHostCommandEffectPolicy.resolveUnknown(
            located.effect,
            proof,
            nowUnixMs,
        )
        if (proof.outcome != AndroidHostCommandEffectProofOutcome.NotApplied) {
            fail("unknown retry release requires an exact NotApplied proof")
        }
        if (settlement.effect == located.effect) return replay(aggregate)
        val artifact = if (located.effect.kind in NATIVE_APPLY_EFFECTS) {
            val desiredCursor = located.effect.desiredSession
                ?: fail("native NotApplied reconciliation omitted its desired cursor")
            val desiredArtifact = located.effect.desiredArtifact
                ?: fail("native NotApplied reconciliation omitted its desired artifact")
            val desired = AndroidTunnelArtifactOwner(desiredCursor, desiredArtifact)
            val applied = located.effect.appliedArtifact?.let { descriptor ->
                val appliedCursor = located.effect.targetSession
                    ?: fail("native NotApplied reconciliation omitted its applied cursor")
                AndroidTunnelArtifactOwner(appliedCursor, descriptor)
            }
            AndroidTunnelArtifactLifecycle.restorePreparedAfterNotDispatched(
                aggregate.artifactLifecycle,
                desired,
                applied,
            )
        } else {
            aggregate.artifactLifecycle
        }
        val next = aggregate.replaceEffect(
            located = located,
            replacement = settlement.effect,
            artifactLifecycle = artifact,
            tunnelPhase = phaseAfterEffect(artifact, settlement.effect),
        )
        return changed(aggregate, next, AndroidHostDurableMutationKind.ResolveUnknownEffect)
    }

    /**
     * Returns an Unknown native apply to Ready after a process-epoch proof shows that every
     * physical owner from the old runtime is gone.
     *
     * Start/Reload enter an explicit Recovering artifact phase rather than pretending the old
     * applied owner is still live. Rollback keeps its existing failed-artifact fence; its native
     * adapter will cold-start the restored owner from an empty runtime.
     */
    fun resolveUnknownRuntimeLost(
        aggregate: AndroidHostDurableAggregate,
        effectID: String,
        proof: AndroidHostCommandEffectProof,
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        validate(aggregate)
        val located = aggregate.locate(effectID)
        if (
            proof.outcome != AndroidHostCommandEffectProofOutcome.RuntimeLost ||
            located.effect.kind !in RUNTIME_LOSS_RETRY_EFFECTS
        ) {
            fail("runtime-loss retry requires an exact native apply effect proof")
        }
        val settlement = AndroidHostCommandEffectPolicy.resolveUnknown(
            located.effect,
            proof,
            nowUnixMs,
        )
        if (settlement.effect == located.effect) return replay(aggregate)
        val artifact = restoreArtifactAfterRuntimeLoss(aggregate, located)
        val next = aggregate.replaceEffect(
            located = located,
            replacement = settlement.effect,
            artifactLifecycle = artifact,
            tunnelPhase = phaseAfterEffect(artifact, settlement.effect),
        )
        return changed(aggregate, next, AndroidHostDurableMutationKind.ResolveUnknownEffect)
    }

    fun resolveSupersededProcessRuntimeLost(
        aggregate: AndroidHostDurableAggregate,
        effectID: String,
        proof: AndroidHostCommandEffectProof,
        currentProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        validate(aggregate)
        val located = aggregate.locate(effectID)
        if (
            proof.outcome != AndroidHostCommandEffectProofOutcome.RuntimeLost ||
            located.effect.kind !in RUNTIME_LOSS_RETRY_EFFECTS
        ) {
            fail("superseded-process retry requires an exact native runtime-loss proof")
        }
        val settlement = AndroidHostCommandEffectPolicy.resolveSupersededProcessClaim(
            effect = located.effect,
            proof = proof,
            currentProcessEpoch = currentProcessEpoch,
            nowUnixMs = nowUnixMs,
        )
        val artifact = restoreArtifactAfterRuntimeLoss(aggregate, located)
        val next = aggregate.replaceEffect(
            located = located,
            replacement = settlement.effect,
            artifactLifecycle = artifact,
            tunnelPhase = phaseAfterEffect(artifact, settlement.effect),
        )
        return changed(
            aggregate,
            next,
            AndroidHostDurableMutationKind.ResolveSupersededProcessClaim,
        )
    }

    private fun restoreArtifactAfterRuntimeLoss(
        aggregate: AndroidHostDurableAggregate,
        located: LocatedEffect,
    ): AndroidTunnelArtifactLifecycleState = if (located.effect.kind in NATIVE_APPLY_EFFECTS) {
        val desired = AndroidTunnelArtifactOwner(
            located.effect.desiredSession
                ?: fail("runtime-loss recovery omitted its desired cursor"),
            located.effect.desiredArtifact
                ?: fail("runtime-loss recovery omitted its desired artifact"),
        )
        val historical = when (located.effect.kind) {
            // Start deliberately has no appliedArtifact field: a replacement Start fences its old
            // owner in the lifecycle ledger until the replacement claim is durably released.
            AndroidHostCommandEffectKind.StartNativeTunnel -> aggregate.artifactLifecycle.applied
            AndroidHostCommandEffectKind.ReloadNativeTunnel ->
                located.effect.appliedArtifact?.let { descriptor ->
                    AndroidTunnelArtifactOwner(
                        located.effect.targetSession
                            ?: fail("runtime-loss recovery omitted its historical cursor"),
                        descriptor,
                    )
                }
            else -> fail("runtime-loss apply recovery has an invalid effect kind")
        }
        when (aggregate.artifactLifecycle.phase) {
            AndroidTunnelArtifactLifecyclePhase.Unknown ->
                AndroidTunnelArtifactLifecycle.restoreForRuntimeLoss(
                    aggregate.artifactLifecycle,
                    desired,
                    historical,
                )
            AndroidTunnelArtifactLifecyclePhase.Applying ->
                AndroidTunnelArtifactLifecycle.restoreActiveClaimForProcessLoss(
                    aggregate.artifactLifecycle,
                    desired,
                    historical,
                )
            else -> fail("runtime-loss apply recovery has an invalid lifecycle phase")
        }
    } else {
        if (aggregate.artifactLifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Failed) {
            fail("runtime-loss Rollback lost its failed artifact fence")
        }
        aggregate.artifactLifecycle
    }

    fun settleEffect(
        aggregate: AndroidHostDurableAggregate,
        effectID: String,
        proof: AndroidHostCommandEffectProof,
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        validate(aggregate)
        val located = aggregate.locate(effectID)
        val settlement = AndroidHostCommandEffectPolicy.settle(located.effect, proof, nowUnixMs)
        if (settlement.effect == located.effect) return replay(aggregate)
        val artifact = settleArtifactLifecycle(
            aggregate.artifactLifecycle,
            located.effect,
            proof,
        )
        var commands = aggregate.commands
        var ownership = aggregate.lifecycleOwnership
        val history = located.history.toMutableList().also { it[located.index] = settlement.effect }.toList()
        var effects = aggregate.effectHistories + (located.logicalID to history)
        val command = requireNotNull(commands[located.logicalID])
        if (
            command.ref.operation == AndroidHostCommandOperation.StopTunnel &&
            settlement.effect.state == AndroidHostCommandEffectState.Succeeded &&
            artifact.phase == AndroidTunnelArtifactLifecyclePhase.Stopped &&
            history.none { !it.state.terminal }
        ) {
            val committed = command.copy(
                phase = AndroidHostCommandPhase.Settled,
                state = AndroidHostCommandState.Committed,
                updatedUnixMs = nowUnixMs,
                terminalUnixMs = nowUnixMs,
                resultJSON = "{}",
                error = null,
            )
            commands = commands + (located.logicalID to committed)
            ownership = AndroidHostLifecycleOwnershipSnapshot(null, null)
        } else {
            ownership = ownership.rebind(commands, effects)
        }
        val next = aggregate.next(
            commands = commands,
            effectHistories = effects,
            lifecycleOwnership = ownership,
            artifactLifecycle = artifact,
            tunnelPhase = phaseAfterArtifactTransition(artifact),
        )
        return changed(aggregate, next, AndroidHostDurableMutationKind.SettleEffect)
    }

    /** Settles one claimed effect and appends its exact successor in one HostVersion CAS. */
    fun settleAndEnqueue(
        aggregate: AndroidHostDurableAggregate,
        effectID: String,
        proof: AndroidHostCommandEffectProof,
        nextSpec: AndroidHostDurableEffectSpec,
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        validate(aggregate)
        val located = aggregate.locate(effectID)
        val resolvingUnknown = located.effect.state == AndroidHostCommandEffectState.Unknown
        val settlement = if (resolvingUnknown) {
            AndroidHostCommandEffectPolicy.resolveUnknown(located.effect, proof, nowUnixMs)
        } else {
            AndroidHostCommandEffectPolicy.settle(located.effect, proof, nowUnixMs)
        }
        if (settlement.effect == located.effect) {
            requireCombinedSuccessorReplay(located, nextSpec)
            return replay(aggregate)
        }
        val reloadRollback =
            located.effect.kind == AndroidHostCommandEffectKind.ReloadNativeTunnel &&
                settlement.effect.state == AndroidHostCommandEffectState.FailedTerminal &&
                nextSpec.kind == AndroidHostCommandEffectKind.RollbackNativeTunnel
        if (
            settlement.effect.state != AndroidHostCommandEffectState.Succeeded &&
            !reloadRollback
        ) {
            fail("settle-and-enqueue requires success or an exact Reload rollback successor")
        }
        val base = compactForRetainedEffectAdmission(aggregate, nowUnixMs)
        val command = base.commands[located.logicalID]
            ?: fail("settled effect command is absent from Host history")
        if (command.state.terminal) fail("terminal command cannot enqueue another effect")
        if (
            base.lifecycleOwnership.reservedStop != null &&
            base.lifecycleOwnership.executionOwner?.command?.ref?.logicalID == located.logicalID
        ) {
            fail("Reserved Stop blocks enqueue after its exact lifecycle blocker settles")
        }

        var artifact = if (resolvingUnknown) {
            resolveUnknownArtifactLifecycle(
                current = base.artifactLifecycle,
                effect = located.effect,
                proof = proof,
                rollbackProof = null,
                stoppedCursor = null,
            )
        } else {
            settleArtifactLifecycle(
                base.artifactLifecycle,
                located.effect,
                proof,
            )
        }
        val settledHistory = located.history.toMutableList().also {
            it[located.index] = settlement.effect
        }.toList()
        val successor = planEffect(settledHistory, nextSpec, command.ref, nowUnixMs)
        if (reloadRollback) {
            requireRollbackSuccessor(artifact, located.effect, successor)
        }
        val nextHistory = settledHistory + successor
        val stagedCommand = commandForOpenEffect(command, successor, nowUnixMs)
        if (
            requiresLifecycleOwnership(command, nextHistory) &&
            base.lifecycleOwnership.executionOwner?.command?.ref != command.ref
        ) {
            fail("successor effect command is not the lifecycle execution owner")
        }
        if (successor.kind in NATIVE_APPLY_EFFECTS) {
            artifact = dispatchNativeEffect(artifact, successor)
        }
        val commands = base.commands + (located.logicalID to stagedCommand)
        val effects = base.effectHistories + (located.logicalID to nextHistory)
        val next = base.next(
            commands = commands,
            effectHistories = effects,
            lifecycleOwnership = base.lifecycleOwnership.rebind(commands, effects),
            artifactLifecycle = artifact,
            tunnelPhase = phaseAfterEffect(artifact, successor),
        )
        return changed(base, next, AndroidHostDurableMutationKind.SettleAndEnqueue)
    }

    /**
     * Settles the first Core snapshot preparation into an owner-absent native Start obligation.
     *
     * Unlike ordinary settle-and-enqueue, this transition must not pass through Prepared/Reload:
     * the topology observation proved that the historical durable owner is not process-live. The
     * Ready successor therefore enters Recovering and its later exact claim performs the existing
     * Recovering -> Applying dispatch boundary.
     */
    fun settleSnapshotPreparationAndEnqueueRecoveryStart(
        aggregate: AndroidHostDurableAggregate,
        effectID: String,
        proof: AndroidHostCommandEffectProof,
        nextSpec: AndroidHostDurableEffectSpec,
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        validate(aggregate)
        validateNow(nowUnixMs)
        val located = aggregate.locate(effectID)
        val command = aggregate.commands[located.logicalID]
            ?: fail("snapshot recovery preparation command is absent")
        if (
            command.ref.operation != AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot ||
            located.effect.commandRef != command.ref ||
            located.effect.ordinal != 1L ||
            located.index != 0 ||
            located.effect.kind !=
            AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact ||
            proof.outcome != AndroidHostCommandEffectProofOutcome.Succeeded ||
            nextSpec.kind != AndroidHostCommandEffectKind.StartNativeTunnel ||
            nextSpec.targetSession != null ||
            nextSpec.desiredSession == null ||
            nextSpec.desiredArtifact == null ||
            nextSpec.appliedArtifact != null ||
            nextSpec.cleanupTarget != null
        ) {
            fail("snapshot recovery Start does not bind its exact preparation and owner-free successor")
        }
        if (located.effect.state == AndroidHostCommandEffectState.Succeeded) {
            val settlement = AndroidHostCommandEffectPolicy.settle(
                located.effect,
                proof,
                nowUnixMs,
            )
            if (settlement.effect != located.effect) {
                fail("snapshot recovery preparation replay changed its terminal proof")
            }
            requireCombinedSuccessorReplay(located, nextSpec)
            return replay(aggregate)
        }
        if (
            located.history.size != 1 ||
            located.effect.state !in setOf(
                AndroidHostCommandEffectState.Claimed,
                AndroidHostCommandEffectState.Unknown,
            )
        ) {
            fail("snapshot recovery preparation is not one claimed or unknown first effect")
        }
        val historical = aggregate.artifactLifecycle.applied
            ?: fail("snapshot recovery Start lacks its historical applied owner")
        if (
            aggregate.artifactLifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Stable ||
            aggregate.artifactLifecycle.durableCursor != historical.sessionCursor ||
            located.effect.targetSession != historical.sessionCursor ||
            located.effect.appliedArtifact != historical.artifact ||
            command.targetSession != historical.sessionCursor
        ) {
            fail("snapshot recovery Start differs from its stable historical baseline")
        }

        val resolvingUnknown = located.effect.state == AndroidHostCommandEffectState.Unknown
        val settlement = if (resolvingUnknown) {
            AndroidHostCommandEffectPolicy.resolveUnknown(located.effect, proof, nowUnixMs)
        } else {
            AndroidHostCommandEffectPolicy.settle(located.effect, proof, nowUnixMs)
        }
        if (settlement.effect == located.effect) {
            requireCombinedSuccessorReplay(located, nextSpec)
            return replay(aggregate)
        }
        if (settlement.effect.state != AndroidHostCommandEffectState.Succeeded) {
            fail("snapshot recovery preparation did not settle successfully")
        }

        val base = compactForRetainedEffectAdmission(aggregate, nowUnixMs)
        val durableCommand = base.commands[located.logicalID]
            ?: fail("settled snapshot recovery command is absent from Host history")
        if (
            durableCommand.state.terminal ||
            base.lifecycleOwnership.reservedStop != null ||
            base.lifecycleOwnership.executionOwner?.command?.ref != durableCommand.ref
        ) {
            fail("snapshot recovery Start lost exclusive lifecycle ownership")
        }
        val settledHistory = located.history.toMutableList().also {
            it[located.index] = settlement.effect
        }.toList()
        val successor = planEffect(settledHistory, nextSpec, durableCommand.ref, nowUnixMs)
        if (
            successor.ordinal != 2L ||
            successor.kind != AndroidHostCommandEffectKind.StartNativeTunnel ||
            successor.state != AndroidHostCommandEffectState.Ready ||
            successor.targetSession != null ||
            successor.desiredSession == null ||
            successor.desiredArtifact == null ||
            successor.appliedArtifact != null ||
            successor.cleanupTarget != null ||
            successor.lastProof != null
        ) {
            fail("snapshot recovery successor is not one exact ordinal-2 Ready Start")
        }
        val nextHistory = settledHistory + successor
        val stagedCommand = commandForOpenEffect(durableCommand, successor, nowUnixMs)
        val desiredOwner = AndroidTunnelArtifactOwner(
            requireNotNull(successor.desiredSession),
            requireNotNull(successor.desiredArtifact),
        )
        val artifact = AndroidTunnelArtifactLifecycle.beginStableSnapshotRecovery(
            base.artifactLifecycle,
            desiredOwner,
        )
        val commands = base.commands + (located.logicalID to stagedCommand)
        val effects = base.effectHistories + (located.logicalID to nextHistory)
        val next = base.next(
            commands = commands,
            effectHistories = effects,
            lifecycleOwnership = base.lifecycleOwnership.rebind(commands, effects),
            artifactLifecycle = artifact,
            tunnelPhase = AndroidTunnelSessionPhase.Active,
        )
        return changed(base, next, AndroidHostDurableMutationKind.SettleAndEnqueue)
    }

    /** Completes an already effect-free or fully settled exact command in one CAS. */
    fun completeCommand(
        aggregate: AndroidHostDurableAggregate,
        expectedCommand: AndroidHostCommandRecord,
        resultJSON: String? = null,
        error: AndroidHostCommandError? = null,
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        validate(aggregate)
        validateNow(nowUnixMs)
        requireNonterminalCompletionSource(expectedCommand)
        validateCompletionOutcome(resultJSON, error)
        val logicalID = expectedCommand.ref.logicalID
        val durable = aggregate.commands[logicalID]
            ?: fail("Host command completion target is absent")
        val history = aggregate.effectHistories[logicalID]
            ?: fail("Host command completion history is absent")
        if (history.any { !it.state.terminal }) {
            fail("Host command completion retains non-terminal effects")
        }
        if (durable.state.terminal) {
            if (isCompletionReplay(durable, expectedCommand, resultJSON, error)) return replay(aggregate)
            fail("terminal Host command cannot be rebound to another completion")
        }
        if (durable != expectedCommand) fail("Host command completion fence is stale")

        val ownership = releaseCompletedLifecycleOwner(
            aggregate,
            logicalID,
            aggregate.artifactLifecycle,
        )
        val completed = completedRecord(expectedCommand, resultJSON, error, nowUnixMs)
        val commands = aggregate.commands + (logicalID to completed)
        val next = aggregate.next(
            commands = commands,
            lifecycleOwnership = ownership.rebind(commands, aggregate.effectHistories),
        )
        return changed(aggregate, next, AndroidHostDurableMutationKind.CompleteCommand)
    }

    /** Reserves and terminally completes a generic no-effect command without a durable midpoint. */
    fun reserveAndComplete(
        aggregate: AndroidHostDurableAggregate,
        command: AndroidHostCommandRecord,
        resultJSON: String? = null,
        error: AndroidHostCommandError? = null,
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        validate(aggregate)
        validateNow(nowUnixMs)
        requireExecutableReservation(command)
        validateCompletionOutcome(resultJSON, error)
        if (command.ref.operation !in ATOMIC_GENERIC_OPERATIONS) {
            fail("reserve-and-complete accepts only generic no-effect Host operations")
        }
        aggregate.commands[command.ref.logicalID]?.let { existing ->
            if (!sameCommandIdentity(existing, command)) {
                fail("Host command logical ID is already bound to different content")
            }
            if (isCompletionReplay(existing, command, resultJSON, error)) return replay(aggregate)
            fail("generic Host command already exists without the exact terminal outcome")
        }

        val base = compactForCommandAdmission(aggregate, command, effectCreatedUnixMs = null)
        val completed = completedRecord(command, resultJSON, error, nowUnixMs)
        val commands = base.commands + (command.ref.logicalID to completed)
        val effects = base.effectHistories + (command.ref.logicalID to emptyList())
        val next = base.next(
            commands = commands,
            effectHistories = effects,
            lifecycleOwnership = base.lifecycleOwnership.rebind(commands, effects),
        )
        return changed(base, next, AndroidHostDurableMutationKind.ReserveAndComplete)
    }

    /** Atomically records corrupt recovery and installs its exact stopped artifact fence. */
    fun reserveRecoverAndComplete(
        aggregate: AndroidHostDurableAggregate,
        command: AndroidHostCommandRecord,
        stoppedCursor: AndroidTunnelSessionCursor,
        resultJSON: String? = null,
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        validate(aggregate)
        validateNow(nowUnixMs)
        requireExecutableReservation(command)
        validateCompletionOutcome(resultJSON, error = null)
        if (command.ref.operation != AndroidHostCommandOperation.RecoverTunnelSession) {
            fail("corrupt recovery requires a RecoverTunnelSession command")
        }
        aggregate.commands[command.ref.logicalID]?.let { existing ->
            if (!sameCommandIdentity(existing, command)) {
                fail("Host command logical ID is already bound to different content")
            }
            if (!isCompletionReplay(existing, command, resultJSON, error = null)) {
                fail("corrupt recovery command already exists without the exact terminal outcome")
            }
            requireRecoveredHostProjection(aggregate, stoppedCursor)
            return replay(aggregate)
        }

        val base = compactForCommandAdmission(aggregate, command, effectCreatedUnixMs = null)
        val artifact = recoverStoppedArtifactLifecycle(base, command, stoppedCursor)
        val completed = completedRecord(
            command,
            resultJSON,
            error = null,
            nowUnixMs = nowUnixMs,
        )
        val commands = base.commands + (command.ref.logicalID to completed)
        val effects = base.effectHistories + (command.ref.logicalID to emptyList())
        val next = base.next(
            commands = commands,
            effectHistories = effects,
            lifecycleOwnership = base.lifecycleOwnership.rebind(commands, effects),
            artifactLifecycle = artifact,
            tunnelPhase = AndroidTunnelSessionPhase.Stopped,
        )
        return changed(base, next, AndroidHostDurableMutationKind.ReserveAndComplete)
    }

    /**
     * Reserves an uncontended active Stop and installs its stopped fence plus first native cleanup
     * effect in one HostVersion CAS. Merely enqueueing StopNativeTunnel is insufficient because the
     * artifact owner must move to Stopping before any worker may observe the Ready effect.
     */
    fun reserveAndBeginStop(
        aggregate: AndroidHostDurableAggregate,
        command: AndroidHostCommandRecord,
        stopEffectID: String,
        stoppedCursor: AndroidTunnelSessionCursor,
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        validate(aggregate)
        validateNow(nowUnixMs)
        requireExecutableReservation(command)
        if (command.ref.operation != AndroidHostCommandOperation.StopTunnel) {
            fail("active Stop reservation requires a StopTunnel command")
        }
        aggregate.commands[command.ref.logicalID]?.let { existing ->
            if (!sameCommandIdentity(existing, command)) {
                fail("Stop command logical ID is already bound to different content")
            }
            requireActiveStopReplay(
                aggregate = aggregate,
                command = command,
                stopEffectID = stopEffectID,
                stoppedCursor = stoppedCursor,
            )
            return replay(aggregate)
        }

        val artifact = aggregate.artifactLifecycle
        val applied = artifact.applied
            ?: fail("active Stop reservation has no exact applied artifact owner")
        val activeCursor = artifact.durableCursor
            ?: fail("active Stop reservation has no durable tunnel cursor")
        if (
            aggregate.tunnelPhase != AndroidTunnelSessionPhase.Active ||
            artifact.phase != AndroidTunnelArtifactLifecyclePhase.Stable ||
            applied.sessionCursor != activeCursor ||
            command.targetSession != activeCursor
        ) {
            fail("active Stop reservation does not bind one stable applied tunnel owner")
        }

        val reserved = reserveAndEnqueue(
            aggregate = aggregate,
            command = command,
            firstEffect = AndroidHostDurableEffectSpec(
                effectID = stopEffectID,
                kind = AndroidHostCommandEffectKind.StopNativeTunnel,
                targetSession = activeCursor,
                desiredSession = stoppedCursor,
                appliedArtifact = applied.artifact,
                cleanupTarget = activeCursor,
            ),
            nowUnixMs = nowUnixMs,
        )
        if (!reserved.changed) fail("new active Stop reservation unexpectedly replayed")
        val stopping = AndroidTunnelArtifactLifecycle.beginStop(artifact, stoppedCursor)
        if (
            stopping.phase != AndroidTunnelArtifactLifecyclePhase.Stopping ||
            stopping.cleanupOwners != setOf(applied)
        ) {
            fail("active Stop reservation did not retain its exact native cleanup owner")
        }
        val next = reserved.next.copy(
            artifactLifecycle = stopping,
            tunnelPhase = AndroidTunnelSessionPhase.Stopped,
        )
        return changed(
            aggregate,
            next,
            AndroidHostDurableMutationKind.ReserveAndEnqueue,
            lifecyclePlan = reserved.lifecyclePlan,
        )
    }

    /** Records an exact already-stopped Stop receipt without inventing native cleanup work. */
    fun reserveAndCompleteStoppedStop(
        aggregate: AndroidHostDurableAggregate,
        command: AndroidHostCommandRecord,
        resultJSON: String = "{}",
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        validate(aggregate)
        validateNow(nowUnixMs)
        requireExecutableReservation(command)
        validateCompletionOutcome(resultJSON, error = null)
        if (command.ref.operation != AndroidHostCommandOperation.StopTunnel) {
            fail("already-stopped completion requires a StopTunnel command")
        }
        requireOwnerFreeStoppedBaseline(aggregate, command.targetSession)
        aggregate.commands[command.ref.logicalID]?.let { existing ->
            if (!sameCommandIdentity(existing, command)) {
                fail("Stop command logical ID is already bound to different content")
            }
            if (
                aggregate.effectHistories[command.ref.logicalID].orEmpty().isNotEmpty() ||
                !isCompletionReplay(existing, command, resultJSON, error = null)
            ) {
                fail("already-stopped Stop differs from its exact terminal outcome")
            }
            return replay(aggregate)
        }

        val base = compactForCommandAdmission(aggregate, command, effectCreatedUnixMs = null)
        val completed = completedRecord(
            command = command,
            resultJSON = resultJSON,
            error = null,
            nowUnixMs = nowUnixMs,
        )
        val commands = base.commands + (command.ref.logicalID to completed)
        val effects = base.effectHistories + (command.ref.logicalID to emptyList())
        val next = base.next(
            commands = commands,
            effectHistories = effects,
            lifecycleOwnership = base.lifecycleOwnership.rebind(commands, effects),
        )
        return changed(base, next, AndroidHostDurableMutationKind.ReserveAndComplete)
    }

    /** Settles the final claim and terminally completes its exact command in the same CAS. */
    fun settleAndComplete(
        aggregate: AndroidHostDurableAggregate,
        effectID: String,
        proof: AndroidHostCommandEffectProof,
        expectedCommand: AndroidHostCommandRecord,
        resultJSON: String? = null,
        error: AndroidHostCommandError? = null,
        rollbackProof: AndroidTunnelArtifactApplyProof? = null,
        stoppedCursor: AndroidTunnelSessionCursor? = null,
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        validate(aggregate)
        requireNonterminalCompletionSource(expectedCommand)
        validateCompletionOutcome(resultJSON, error)
        val located = aggregate.locate(effectID)
        if (located.logicalID != expectedCommand.ref.logicalID) {
            fail("final effect belongs to another Host command")
        }
        val durable = aggregate.commands[located.logicalID]
            ?: fail("final effect command is absent from Host history")
        val resolvingUnknown = located.effect.state == AndroidHostCommandEffectState.Unknown
        val settlement = if (resolvingUnknown) {
            AndroidHostCommandEffectPolicy.resolveUnknown(located.effect, proof, nowUnixMs)
        } else {
            AndroidHostCommandEffectPolicy.settle(located.effect, proof, nowUnixMs)
        }
        if (durable.state.terminal) {
            if (
                settlement.effect == located.effect &&
                isCompletionReplay(durable, expectedCommand, resultJSON, error)
            ) {
                return replay(aggregate)
            }
            fail("terminal Host command cannot be rebound to another effect completion")
        }
        if (durable != expectedCommand) fail("final Host command completion fence is stale")
        if (settlement.effect == located.effect) {
            fail("effect was durably settled without its command completion")
        }
        if (
            settlement.effect.state in setOf(
                AndroidHostCommandEffectState.FailedTerminal,
                AndroidHostCommandEffectState.Cancelled,
            ) &&
            error == null
        ) {
            fail("failed or cancelled effect requires a rejected Host command")
        }

        val artifact = if (resolvingUnknown) {
            resolveUnknownArtifactLifecycle(
                aggregate.artifactLifecycle,
                located.effect,
                proof,
                rollbackProof,
                stoppedCursor,
            )
        } else {
            settleArtifactLifecycle(
                aggregate.artifactLifecycle,
                located.effect,
                proof,
                stoppedCursor,
            )
        }
        val history = located.history.toMutableList().also {
            it[located.index] = settlement.effect
        }.toList()
        if (history.any { !it.state.terminal }) {
            fail("final Host command effect history still contains open work")
        }
        val effects = aggregate.effectHistories + (located.logicalID to history)
        val ownership = releaseCompletedLifecycleOwner(aggregate, located.logicalID, artifact)
        val completed = completedRecord(
            expectedCommand,
            resultJSON,
            error,
            nowUnixMs,
            minimumUpdatedUnixMs = settlement.effect.updatedUnixMs,
        )
        val commands = aggregate.commands + (located.logicalID to completed)
        val next = aggregate.next(
            commands = commands,
            effectHistories = effects,
            lifecycleOwnership = ownership.rebind(commands, effects),
            artifactLifecycle = artifact,
            tunnelPhase = phaseAfterArtifactTransition(artifact),
        )
        return changed(aggregate, next, AndroidHostDurableMutationKind.SettleAndComplete)
    }

    /** Reserves a native-blocked Stop or atomically promotes/takes it over after convergence. */
    fun planStop(
        aggregate: AndroidHostDurableAggregate,
        stop: AndroidHostLifecycleIntent,
        stoppedCursor: AndroidTunnelSessionCursor?,
        cancellationEvidence: AndroidHostDurableStopCancellationEvidence?,
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        validate(aggregate)
        val existing = aggregate.commands[stop.commandRef.logicalID]
        if (existing != null && !sameCommandIdentity(existing, stop)) {
            fail("Stop logical ID is already bound to different content")
        }
        if (existing?.state?.terminal == true) return replay(aggregate)
        val lifecyclePlan = AndroidHostLifecycleOwnershipPolicy.plan(
            incoming = stop,
            tunnel = tunnelProjection(aggregate),
            snapshot = aggregate.lifecycleOwnership,
            nowUnixMs = nowUnixMs,
        )
        return when (lifecyclePlan) {
            is AndroidHostLifecycleOwnershipPlan.ReserveStop -> {
                val base = compactForCommandAdmission(
                    aggregate,
                    lifecyclePlan.waiter.command,
                    effectCreatedUnixMs = null,
                )
                reserveStop(base, lifecyclePlan)
            }
            is AndroidHostLifecycleOwnershipPlan.WaitForNativeConvergence,
            is AndroidHostLifecycleOwnershipPlan.ResumeForReservedStopConvergence,
            is AndroidHostLifecycleOwnershipPlan.ResumeExecution,
            -> replay(aggregate, lifecyclePlan)
            is AndroidHostLifecycleOwnershipPlan.StopTakeover -> {
                val effectTime = lifecyclePlan.firstStopEffect?.createdUnixMs
                val base = when {
                    existing == null -> compactForCommandAdmission(
                        aggregate = aggregate,
                        commandRef = stop.commandRef,
                        effectCreatedUnixMs = effectTime,
                    )
                    effectTime != null -> compactForRetainedEffectAdmission(aggregate, effectTime)
                    else -> aggregate
                }
                promoteStop(
                    base,
                    lifecyclePlan,
                    stoppedCursor,
                    cancellationEvidence,
                    nowUnixMs,
                )
            }
            is AndroidHostLifecycleOwnershipPlan.Acquire ->
                fail("uncontended Stop must enter through the normal reservation path")
            is AndroidHostLifecycleOwnershipPlan.Reject -> fail(lifecyclePlan.reason)
        }
    }

    private fun reserveStop(
        aggregate: AndroidHostDurableAggregate,
        plan: AndroidHostLifecycleOwnershipPlan.ReserveStop,
    ): AndroidHostDurableCasCandidate {
        val waiter = plan.waiter
        val logicalID = waiter.command.ref.logicalID
        val commands = aggregate.commands + (logicalID to waiter.command)
        val effects = aggregate.effectHistories + (logicalID to emptyList())
        val ownership = AndroidHostLifecycleOwnershipSnapshot(plan.blockingOwner, waiter)
        val next = aggregate.next(commands = commands, effectHistories = effects, lifecycleOwnership = ownership)
        return changed(
            aggregate,
            next,
            AndroidHostDurableMutationKind.ReserveStop,
            lifecyclePlan = plan,
        )
    }

    private fun promoteStop(
        aggregate: AndroidHostDurableAggregate,
        plan: AndroidHostLifecycleOwnershipPlan.StopTakeover,
        stoppedCursor: AndroidTunnelSessionCursor?,
        cancellationEvidence: AndroidHostDurableStopCancellationEvidence?,
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        val plannedStopped = plan.firstStopEffect?.desiredSession
            ?: plan.lateResultFence?.stoppedCursor
        if (plannedStopped != null && stoppedCursor != null && plannedStopped != stoppedCursor) {
            fail("Stop lifecycle and artifact stopped cursors disagree")
        }
        val exactStopped = plannedStopped ?: stoppedCursor
            ?: fail("Stop takeover omitted its exact stopped artifact cursor")
        val cancelledPermission = plan.effectCancellation?.effect
            ?.takeIf { it.kind == AndroidHostCommandEffectKind.RequestVpnPermission }
        val cancelledPurePrepare = plan.effectCancellation?.effect?.takeIf { effect ->
            effect.kind == AndroidHostCommandEffectKind.PrepareStartArtifact &&
                plan.displacedOwner.command.ref.operation == AndroidHostCommandOperation.StartTunnel &&
                plan.displacedOwner.command.phase == AndroidHostCommandPhase.Preparing &&
                plan.displacedOwner.effects.singleOrNull() == effect && effect.ordinal == 1L &&
                effect.targetSession == aggregate.artifactLifecycle.durableCursor &&
                effect.desiredSession == null && effect.desiredArtifact == null &&
                effect.appliedArtifact == null && effect.cleanupTarget == null
        }
        val artifact = if (cancelledPurePrepare != null &&
            aggregate.artifactLifecycle.phase == AndroidTunnelArtifactLifecyclePhase.Stopped) {
            AndroidTunnelArtifactLifecycle.cancelStoppedPreparation(aggregate.artifactLifecycle,
                requireNotNull(cancelledPurePrepare.targetSession), exactStopped)
        } else if (cancelledPermission != null) {
            // PendingPermission names the prepared Start's desired cursor, while the artifact
            // ledger still carries its pre-Start durable baseline. Fence the pending generation
            // explicitly instead of asking generic beginStop to infer it from that older baseline.
            abandonPreparedStart(
                current = aggregate.artifactLifecycle,
                effect = cancelledPermission,
                stoppedCursor = exactStopped,
            )
        } else {
            AndroidTunnelArtifactLifecycle.beginStop(
                aggregate.artifactLifecycle,
                exactStopped,
            )
        }
        val plannedCleanup = buildSet {
            plan.firstStopEffect?.let { effect ->
                val cursor = effect.cleanupTarget
                val descriptor = effect.appliedArtifact
                if (cursor != null && descriptor != null) add(AndroidTunnelArtifactOwner(cursor, descriptor))
            }
            plan.remainingCleanupOwners.forEach { add(AndroidTunnelArtifactOwner(it.cursor, it.artifact)) }
        }
        if (plannedCleanup != artifact.cleanupOwners) {
            fail("Stop takeover cleanup plan does not cover the artifact owner fence")
        }

        var effects = aggregate.effectHistories
        plan.effectCancellation?.let { cancellation ->
            val evidence = cancellationEvidence
                ?: fail("Stop takeover effect cancellation omitted durable evidence")
            val located = aggregate.locate(cancellation.effect.effectID)
            val cancelled = AndroidHostCommandEffectPolicy.cancelForStopTakeover(
                located.effect,
                plan.stopIntent.commandRef,
                evidence.proofID,
                evidence.externalWitnessID,
                evidence.detail,
                evidence.observedUnixMs,
                nowUnixMs,
            ).effect
            val history = located.history.toMutableList().also { it[located.index] = cancelled }.toList()
            effects = effects + (located.logicalID to history)
        }

        val displacedID = plan.displacedOwner.command.ref.logicalID
        val displaced = requireNotNull(aggregate.commands[displacedID]).copy(
            phase = AndroidHostCommandPhase.Settled,
            state = AndroidHostCommandState.RejectedTerminal,
            updatedUnixMs = nowUnixMs,
            terminalUnixMs = nowUnixMs,
            resultJSON = null,
            error = AndroidHostCommandError(
                AndroidHostCommandErrorCode.Cancelled,
                "superseded by durable StopTunnel",
                retryable = false,
            ),
        )
        val stopID = plan.stopIntent.commandRef.logicalID
        val stopRecord = AndroidHostCommandRecord(
            ref = plan.stopIntent.commandRef,
            canonicalPayload = plan.stopIntent.canonicalPayload,
            phase = if (plan.stopStateAfterCommit.terminal) {
                AndroidHostCommandPhase.Settled
            } else {
                AndroidHostCommandPhase.Dispatched
            },
            state = plan.stopStateAfterCommit,
            createdUnixMs = plan.stopIntent.commandRef.createdUnixMs,
            updatedUnixMs = nowUnixMs,
            terminalUnixMs = nowUnixMs.takeIf { plan.stopStateAfterCommit.terminal },
            targetSession = plan.stopIntent.expectedTunnel,
            resultJSON = "{}".takeIf { plan.stopStateAfterCommit == AndroidHostCommandState.Committed },
        )
        val stopHistory = plan.firstStopEffect?.let(::listOf).orEmpty()
        effects = effects + (stopID to stopHistory)
        val commands = aggregate.commands +
            (displacedID to displaced) +
            (stopID to stopRecord)
        val ownership = if (stopRecord.state.terminal) {
            AndroidHostLifecycleOwnershipSnapshot(null, null)
        } else {
            AndroidHostLifecycleOwnershipSnapshot(
                AndroidHostLifecycleOwner(stopRecord, stopHistory),
                null,
            )
        }
        val next = aggregate.next(
            commands = commands,
            effectHistories = effects,
            lifecycleOwnership = ownership,
            artifactLifecycle = artifact,
            tunnelPhase = AndroidTunnelSessionPhase.Stopped,
        )
        return changed(
            aggregate,
            next,
            AndroidHostDurableMutationKind.PromoteStop,
            lifecyclePlan = plan,
        )
    }

    private fun resolveUnknownArtifactLifecycle(
        current: AndroidTunnelArtifactLifecycleState,
        effect: AndroidHostCommandEffect,
        proof: AndroidHostCommandEffectProof,
        rollbackProof: AndroidTunnelArtifactApplyProof?,
        stoppedCursor: AndroidTunnelSessionCursor?,
    ): AndroidTunnelArtifactLifecycleState = when (proof.outcome) {
        AndroidHostCommandEffectProofOutcome.Succeeded,
        AndroidHostCommandEffectProofOutcome.FailedTerminal,
        -> settleArtifactLifecycle(current, effect, proof, stoppedCursor)
        AndroidHostCommandEffectProofOutcome.Cancelled -> when (effect.kind) {
            AndroidHostCommandEffectKind.ReloadNativeTunnel -> rollbackReload(
                current,
                requireNotNull(proof.detail),
                rollbackProof,
                "reload cancellation reconciliation",
            )
            AndroidHostCommandEffectKind.RollbackNativeTunnel ->
                AndroidTunnelArtifactLifecycle.recordRollbackFailure(
                    current,
                    requireNotNull(proof.detail),
                )
            AndroidHostCommandEffectKind.StartNativeTunnel ->
                AndroidTunnelArtifactLifecycle.markFailed(current, requireNotNull(proof.detail))
            AndroidHostCommandEffectKind.RequestVpnPermission -> abandonPreparedStart(
                current,
                effect,
                stoppedCursor,
            )
            else -> current
        }
        AndroidHostCommandEffectProofOutcome.NotApplied -> when (effect.kind) {
            AndroidHostCommandEffectKind.ReloadNativeTunnel -> rollbackReload(
                current,
                "desired native owner was proven not applied",
                rollbackProof,
                "reload NotApplied reconciliation",
            )
            AndroidHostCommandEffectKind.RollbackNativeTunnel -> {
                if (current.phase != AndroidTunnelArtifactLifecyclePhase.Failed) {
                    fail("rollback NotApplied reconciliation lost the failed Reload fence")
                }
                current
            }
            AndroidHostCommandEffectKind.StartNativeTunnel ->
                fail("Start NotApplied requires an explicit stopped/cleanup transition")
            else -> current
        }
        AndroidHostCommandEffectProofOutcome.RuntimeLost ->
            fail("runtime-loss reconciliation requires the dedicated recovery transition")
        AndroidHostCommandEffectProofOutcome.Unknown ->
            fail("unknown effect reconciliation cannot remain unknown")
    }

    private fun rollbackReload(
        current: AndroidTunnelArtifactLifecycleState,
        reason: String,
        rollbackProof: AndroidTunnelArtifactApplyProof?,
        operation: String,
    ): AndroidTunnelArtifactLifecycleState {
        val exactRollback = rollbackProof ?: fail("$operation omitted exact rollback-owner proof")
        val failed = when (current.phase) {
            AndroidTunnelArtifactLifecyclePhase.Unknown ->
                AndroidTunnelArtifactLifecycle.markFailed(current, reason)
            AndroidTunnelArtifactLifecyclePhase.Failed -> current
            else -> fail("$operation artifact lifecycle is not uncertain")
        }
        return AndroidTunnelArtifactLifecycle.proveRollback(failed, exactRollback)
    }

    private fun settleArtifactLifecycle(
        current: AndroidTunnelArtifactLifecycleState,
        effect: AndroidHostCommandEffect,
        proof: AndroidHostCommandEffectProof,
        stoppedCursor: AndroidTunnelSessionCursor? = null,
    ): AndroidTunnelArtifactLifecycleState = when (proof.outcome) {
        AndroidHostCommandEffectProofOutcome.Succeeded -> when (effect.kind) {
            AndroidHostCommandEffectKind.PrepareStartArtifact ->
                AndroidTunnelArtifactLifecycle.prepareStart(current, requireNotNull(proof.desiredArtifact))
            AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact -> {
                val desired = requireNotNull(proof.desiredArtifact)
                val applied = current.applied?.artifact
                if (
                    effect.commandRef.operation == AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot &&
                    current.phase == AndroidTunnelArtifactLifecyclePhase.Stable &&
                    applied != null &&
                    desired.content == applied.content &&
                    desired.smartRouting == applied.smartRouting &&
                    desired.sourceStateVersion.sameLineage(applied.sourceStateVersion) &&
                    desired.sourceStateVersion.generation >= applied.sourceStateVersion.generation
                ) {
                    // Snapshot evidence may advance Core provenance while rendering identical
                    // native bytes. Keep the exact applied owner stable so terminal completion
                    // neither invents a native transition nor rewrites its old provenance.
                    current
                } else {
                    AndroidTunnelArtifactLifecycle.prepareReload(current, desired)
                }
            }
            AndroidHostCommandEffectKind.StartNativeTunnel,
            AndroidHostCommandEffectKind.ReloadNativeTunnel,
            -> AndroidTunnelArtifactLifecycle.proveDesired(
                current,
                AndroidTunnelArtifactApplyProof(
                    AndroidTunnelArtifactOwner(
                        requireNotNull(effect.desiredSession),
                        requireNotNull(proof.desiredArtifact),
                    ),
                    proof.observedUnixMs,
                ),
            )
            AndroidHostCommandEffectKind.RollbackNativeTunnel ->
                AndroidTunnelArtifactLifecycle.proveRollback(
                    current,
                    AndroidTunnelArtifactApplyProof(
                        AndroidTunnelArtifactOwner(
                            requireNotNull(effect.desiredSession),
                            requireNotNull(proof.desiredArtifact),
                        ),
                        proof.observedUnixMs,
                    ),
                )
            AndroidHostCommandEffectKind.StopNativeTunnel,
            AndroidHostCommandEffectKind.CleanupSupersededTunnel,
            -> AndroidTunnelArtifactLifecycle.proveCleanup(
                current,
                AndroidTunnelArtifactCleanupProof(
                    AndroidTunnelArtifactOwner(
                        requireNotNull(effect.cleanupTarget),
                        requireNotNull(effect.appliedArtifact),
                    ),
                    proof.observedUnixMs,
                ),
            )
            AndroidHostCommandEffectKind.RequestVpnPermission -> if (proof.permissionGranted == false) {
                abandonPreparedStart(current, effect, stoppedCursor)
            } else {
                current
            }
            AndroidHostCommandEffectKind.PublishNotification -> current
        }
        AndroidHostCommandEffectProofOutcome.FailedTerminal -> when (effect.kind) {
            AndroidHostCommandEffectKind.StartNativeTunnel,
            AndroidHostCommandEffectKind.ReloadNativeTunnel,
            -> AndroidTunnelArtifactLifecycle.markFailed(current, requireNotNull(proof.detail))
            AndroidHostCommandEffectKind.RollbackNativeTunnel ->
                AndroidTunnelArtifactLifecycle.recordRollbackFailure(
                    current,
                    requireNotNull(proof.detail),
                )
            AndroidHostCommandEffectKind.StopNativeTunnel,
            AndroidHostCommandEffectKind.CleanupSupersededTunnel,
            -> AndroidTunnelArtifactLifecycle.recordCleanupFailure(
                current,
                requireNotNull(proof.detail),
            )
            AndroidHostCommandEffectKind.RequestVpnPermission -> abandonPreparedStart(
                current,
                effect,
                stoppedCursor,
            )
            else -> current
        }
        AndroidHostCommandEffectProofOutcome.Unknown,
        AndroidHostCommandEffectProofOutcome.NotApplied,
        AndroidHostCommandEffectProofOutcome.RuntimeLost,
        AndroidHostCommandEffectProofOutcome.Cancelled,
        -> fail("settleEffect received a non-settling proof outcome")
    }

    /** Permission denial/failure occurs before native dispatch, so no desired owner can exist. */
    private fun abandonPreparedStart(
        current: AndroidTunnelArtifactLifecycleState,
        effect: AndroidHostCommandEffect,
        stoppedCursor: AndroidTunnelSessionCursor?,
    ): AndroidTunnelArtifactLifecycleState {
        val prepared = current.prepared
            ?: fail("permission settlement has no prepared Start descriptor")
        if (
            current.phase != AndroidTunnelArtifactLifecyclePhase.Prepared ||
            current.operation != AndroidTunnelArtifactLifecycleOperation.Start ||
            prepared.operation != AndroidTunnelArtifactLifecycleOperation.Start
        ) {
            fail("permission settlement has no exact prepared Start artifact")
        }
        if (
            current.cleanupOwners.isNotEmpty() ||
            current.desired != null ||
            current.rollback != null ||
            current.applied != null
        ) {
            fail("prepared Start already contains native ownership work")
        }
        if (
            effect.kind != AndroidHostCommandEffectKind.RequestVpnPermission ||
            effect.desiredArtifact != prepared.artifact
        ) {
            fail("permission settlement does not bind the prepared Start artifact")
        }
        val pending = effect.desiredSession
            ?: fail("permission settlement omitted its pending tunnel cursor")
        val stopped = stoppedCursor
            ?: fail("permission rejection omitted its exact stopped successor cursor")
        if (
            stopped.ref == pending.ref ||
            stopped.ref.token == pending.ref.token ||
            pending.ref.generation == Long.MAX_VALUE ||
            stopped.ref.generation != pending.ref.generation + 1 ||
            stopped.revision != 1L ||
            stopped.updatedUnixMs <= pending.updatedUnixMs
        ) {
            fail("permission rejection stopped cursor does not fence the pending session")
        }
        val epoch = nextArtifactEpoch(current)
        return AndroidTunnelArtifactLifecycle.restoreStopped(
            cursor = stopped,
            retainedArtifacts = current.retainedArtifacts,
            epoch = epoch,
        )
    }

    private fun requireCombinedSuccessorReplay(
        located: LocatedEffect,
        spec: AndroidHostDurableEffectSpec,
    ) {
        val successor = located.history.getOrNull(located.index + 1)
            ?: fail("settle-and-enqueue replay is missing its durable successor")
        if (!successor.matches(spec, located.effect.commandRef, located.effect.ordinal + 1)) {
            fail("settle-and-enqueue replay successor differs from the requested effect")
        }
    }

    private fun requireRollbackSuccessor(
        lifecycle: AndroidTunnelArtifactLifecycleState,
        failedReload: AndroidHostCommandEffect,
        rollback: AndroidHostCommandEffect,
    ) {
        val failedOwner = lifecycle.desired
            ?: fail("failed Reload lifecycle omitted its desired owner")
        val restoredOwner = lifecycle.rollback
            ?: fail("failed Reload lifecycle omitted its rollback owner")
        if (
            lifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Failed ||
            lifecycle.operation != AndroidTunnelArtifactLifecycleOperation.Reload ||
            failedReload.desiredSession != failedOwner.sessionCursor ||
            failedReload.desiredArtifact != failedOwner.artifact ||
            failedReload.targetSession != restoredOwner.sessionCursor ||
            failedReload.appliedArtifact != restoredOwner.artifact ||
            rollback.kind != AndroidHostCommandEffectKind.RollbackNativeTunnel ||
            rollback.targetSession != failedOwner.sessionCursor ||
            rollback.desiredSession != restoredOwner.sessionCursor ||
            rollback.desiredArtifact != restoredOwner.artifact ||
            rollback.appliedArtifact != restoredOwner.artifact
        ) {
            fail("rollback successor does not bind the exact failed and restored Reload owners")
        }
    }

    private fun AndroidHostCommandEffect.matches(
        spec: AndroidHostDurableEffectSpec,
        expectedCommandRef: AndroidHostCommandRef,
        expectedOrdinal: Long,
    ): Boolean =
        effectID == spec.effectID &&
            ordinal == expectedOrdinal &&
            commandRef == expectedCommandRef &&
            kind == spec.kind &&
            targetSession == spec.targetSession &&
            desiredSession == spec.desiredSession &&
            desiredArtifact == spec.desiredArtifact &&
            appliedArtifact == spec.appliedArtifact &&
            cleanupTarget == spec.cleanupTarget

    private fun requireNonterminalCompletionSource(command: AndroidHostCommandRecord) {
        if (
            command.state.terminal ||
            command.phase == AndroidHostCommandPhase.Settled ||
            command.terminalUnixMs != null ||
            command.resultJSON != null ||
            command.error != null
        ) {
            fail("Host command completion source is not exact non-terminal state")
        }
    }

    private fun validateCompletionOutcome(
        resultJSON: String?,
        error: AndroidHostCommandError?,
    ) {
        if (resultJSON != null && error != null) {
            fail("Host command completion cannot contain both result and error")
        }
        if (error?.retryable == true) {
            fail("terminal Host command rejection cannot be retryable")
        }
    }

    private fun completedRecord(
        command: AndroidHostCommandRecord,
        resultJSON: String?,
        error: AndroidHostCommandError?,
        nowUnixMs: Long,
        minimumUpdatedUnixMs: Long = 0,
    ): AndroidHostCommandRecord {
        validateNow(nowUnixMs)
        validateCompletionOutcome(resultJSON, error)
        if (command.updatedUnixMs == Long.MAX_VALUE) fail("Host command completion time overflows")
        val updatedAt = maxOf(
            nowUnixMs,
            command.createdUnixMs,
            command.updatedUnixMs + 1,
            minimumUpdatedUnixMs,
        )
        return command.copy(
            phase = AndroidHostCommandPhase.Settled,
            state = if (error == null) {
                AndroidHostCommandState.Committed
            } else {
                AndroidHostCommandState.RejectedTerminal
            },
            updatedUnixMs = updatedAt,
            terminalUnixMs = updatedAt,
            resultJSON = resultJSON.takeIf { error == null },
            error = error,
        )
    }

    private fun isCompletionReplay(
        durable: AndroidHostCommandRecord,
        source: AndroidHostCommandRecord,
        resultJSON: String?,
        error: AndroidHostCommandError?,
    ): Boolean {
        val expectedState = if (error == null) {
            AndroidHostCommandState.Committed
        } else {
            AndroidHostCommandState.RejectedTerminal
        }
        return durable.ref == source.ref &&
            durable.canonicalPayload == source.canonicalPayload &&
            durable.createdUnixMs == source.createdUnixMs &&
            durable.targetSession == source.targetSession &&
            durable.phase == AndroidHostCommandPhase.Settled &&
            durable.state == expectedState &&
            durable.updatedUnixMs >= source.updatedUnixMs &&
            durable.terminalUnixMs == durable.updatedUnixMs &&
            durable.resultJSON == resultJSON.takeIf { error == null } &&
            durable.error == error
    }

    private fun releaseCompletedLifecycleOwner(
        aggregate: AndroidHostDurableAggregate,
        logicalID: String,
        artifact: AndroidTunnelArtifactLifecycleState,
    ): AndroidHostLifecycleOwnershipSnapshot {
        val ownership = aggregate.lifecycleOwnership
        if (ownership.reservedStop?.command?.ref?.logicalID == logicalID) {
            fail("Reserved Stop cannot complete before lifecycle takeover")
        }
        val owner = ownership.executionOwner ?: return ownership
        if (owner.command.ref.logicalID != logicalID) return ownership
        if (ownership.reservedStop != null) {
            fail("lifecycle owner cannot complete while a Reserved Stop waiter exists")
        }
        if (
            artifact.phase !in QUIESCENT_ARTIFACT_PHASES ||
            artifact.cleanupOwners.isNotEmpty()
        ) {
            fail("lifecycle owner completion retains unresolved artifact work")
        }
        return AndroidHostLifecycleOwnershipSnapshot(null, null)
    }

    private fun recoverStoppedArtifactLifecycle(
        aggregate: AndroidHostDurableAggregate,
        command: AndroidHostCommandRecord,
        stoppedCursor: AndroidTunnelSessionCursor,
    ): AndroidTunnelArtifactLifecycleState {
        if (
            aggregate.lifecycleOwnership.executionOwner != null ||
            aggregate.lifecycleOwnership.reservedStop != null
        ) {
            fail("corrupt recovery cannot overtake lifecycle ownership")
        }
        val current = aggregate.artifactLifecycle
        if (
            current.phase !in setOf(
                AndroidTunnelArtifactLifecyclePhase.Empty,
                AndroidTunnelArtifactLifecyclePhase.Stopped,
            ) ||
            current.desired != null ||
            current.applied != null ||
            current.rollback != null ||
            current.cleanupOwners.isNotEmpty()
        ) {
            fail("corrupt recovery requires an owner-free empty or stopped artifact baseline")
        }
        val baseline = current.durableCursor
        if (command.targetSession != baseline) {
            fail("corrupt recovery command does not bind its exact stopped baseline")
        }
        if (baseline == null) {
            if (stoppedCursor.ref.generation != 1L || stoppedCursor.revision != 1L) {
                fail("corrupt recovery first stopped cursor is not generation/revision one")
            }
        } else if (
            baseline.ref.generation == Long.MAX_VALUE ||
            stoppedCursor.ref.token == baseline.ref.token ||
            stoppedCursor.ref.generation != baseline.ref.generation + 1 ||
            stoppedCursor.revision != 1L ||
            stoppedCursor.updatedUnixMs <= baseline.updatedUnixMs
        ) {
            fail("corrupt recovery stopped cursor is not the exact replacement successor")
        }
        return AndroidTunnelArtifactLifecycle.restoreStopped(
            cursor = stoppedCursor,
            retainedArtifacts = current.retainedArtifacts,
            epoch = nextArtifactEpoch(current),
        )
    }

    private fun requireRecoveredHostProjection(
        aggregate: AndroidHostDurableAggregate,
        stoppedCursor: AndroidTunnelSessionCursor,
    ) {
        val artifact = aggregate.artifactLifecycle
        if (
            artifact.phase != AndroidTunnelArtifactLifecyclePhase.Stopped ||
            artifact.durableCursor != stoppedCursor ||
            artifact.desired != null ||
            artifact.applied != null ||
            artifact.rollback != null ||
            artifact.cleanupOwners.isNotEmpty() ||
            aggregate.tunnelPhase != AndroidTunnelSessionPhase.Stopped
        ) {
            fail("corrupt recovery replay differs from its exact stopped Host projection")
        }
    }

    private fun requireActiveStopReplay(
        aggregate: AndroidHostDurableAggregate,
        command: AndroidHostCommandRecord,
        stopEffectID: String,
        stoppedCursor: AndroidTunnelSessionCursor,
    ) {
        val effect = aggregate.effectHistories[command.ref.logicalID]
            .orEmpty()
            .singleOrNull()
            ?: fail("active Stop replay has no exact native cleanup effect")
        val artifact = aggregate.artifactLifecycle
        val releasedOwner = effect.appliedArtifact?.let { descriptor ->
            effect.cleanupTarget?.let { cursor -> AndroidTunnelArtifactOwner(cursor, descriptor) }
        }
        if (
            effect.effectID != stopEffectID ||
            effect.kind != AndroidHostCommandEffectKind.StopNativeTunnel ||
            effect.targetSession != command.targetSession ||
            effect.cleanupTarget != command.targetSession ||
            effect.desiredSession != stoppedCursor ||
            releasedOwner == null ||
            artifact.durableCursor != stoppedCursor ||
            artifact.phase !in setOf(
                AndroidTunnelArtifactLifecyclePhase.Stopping,
                AndroidTunnelArtifactLifecyclePhase.Stopped,
            ) ||
            (artifact.phase == AndroidTunnelArtifactLifecyclePhase.Stopping &&
                releasedOwner !in artifact.cleanupOwners) ||
            aggregate.tunnelPhase != AndroidTunnelSessionPhase.Stopped
        ) {
            fail("active Stop replay differs from its exact stopped fence and cleanup effect")
        }
    }

    private fun requireOwnerFreeStoppedBaseline(
        aggregate: AndroidHostDurableAggregate,
        expectedCursor: AndroidTunnelSessionCursor?,
    ) {
        val artifact = aggregate.artifactLifecycle
        if (
            expectedCursor == null ||
            aggregate.tunnelPhase != AndroidTunnelSessionPhase.Stopped ||
            artifact.phase != AndroidTunnelArtifactLifecyclePhase.Stopped ||
            artifact.durableCursor != expectedCursor ||
            artifact.operation != null ||
            artifact.prepared != null ||
            artifact.desired != null ||
            artifact.applied != null ||
            artifact.rollback != null ||
            artifact.cleanupOwners.isNotEmpty() ||
            aggregate.lifecycleOwnership.executionOwner != null ||
            aggregate.lifecycleOwnership.reservedStop != null
        ) {
            fail("already-stopped Stop does not bind an owner-free exact stopped cursor")
        }
    }

    private fun nextArtifactEpoch(current: AndroidTunnelArtifactLifecycleState): Long {
        if (current.epoch == Long.MAX_VALUE) fail("artifact lifecycle epoch overflows")
        return current.epoch + 1
    }

    private fun dispatchNativeEffect(
        artifact: AndroidTunnelArtifactLifecycleState,
        effect: AndroidHostCommandEffect,
    ): AndroidTunnelArtifactLifecycleState {
        if (effect.kind !in NATIVE_APPLY_EFFECTS) return artifact
        return AndroidTunnelArtifactLifecycle.dispatchPrepared(
            artifact,
            requireNotNull(effect.desiredSession),
        )
    }

    private fun dispatchNativeEffectForRetry(
        artifact: AndroidTunnelArtifactLifecycleState,
        effect: AndroidHostCommandEffect,
    ): AndroidTunnelArtifactLifecycleState {
        if (artifact.phase == AndroidTunnelArtifactLifecyclePhase.Applying) return artifact
        val desired = requireNotNull(effect.desiredArtifact)
        if (artifact.phase == AndroidTunnelArtifactLifecyclePhase.Recovering) {
            val desiredOwner = AndroidTunnelArtifactOwner(
                requireNotNull(effect.desiredSession),
                desired,
            )
            return AndroidTunnelArtifactLifecycle.dispatchRuntimeRecovery(
                artifact,
                desiredOwner,
            )
        }
        val expectedOperation = when (effect.kind) {
            AndroidHostCommandEffectKind.StartNativeTunnel ->
                AndroidTunnelArtifactLifecycleOperation.Start
            AndroidHostCommandEffectKind.ReloadNativeTunnel ->
                AndroidTunnelArtifactLifecycleOperation.Reload
            else -> return artifact
        }
        val prepared = if (artifact.phase == AndroidTunnelArtifactLifecyclePhase.Prepared) {
            val restored = artifact.prepared
                ?: fail("native retry restored preparation is absent")
            if (
                artifact.operation != expectedOperation ||
                restored.operation != expectedOperation ||
                restored.artifact != desired
            ) {
                fail("native retry differs from its restored exact preparation")
            }
            artifact
        } else {
            when (effect.kind) {
                AndroidHostCommandEffectKind.StartNativeTunnel ->
                    AndroidTunnelArtifactLifecycle.prepareStart(artifact, desired)
                AndroidHostCommandEffectKind.ReloadNativeTunnel ->
                    AndroidTunnelArtifactLifecycle.prepareReload(artifact, desired)
            }
        }
        return AndroidTunnelArtifactLifecycle.dispatchPrepared(
            prepared,
            requireNotNull(effect.desiredSession),
        )
    }

    private fun restoreUndispatchedArtifactLifecycle(
        artifact: AndroidTunnelArtifactLifecycleState,
        effect: AndroidHostCommandEffect,
    ): AndroidTunnelArtifactLifecycleState = when (effect.kind) {
        AndroidHostCommandEffectKind.StartNativeTunnel ->
            AndroidTunnelArtifactLifecycle.restorePreparedAfterNotDispatched(
                state = artifact,
                desiredOwner = AndroidTunnelArtifactOwner(
                    requireNotNull(effect.desiredSession),
                    requireNotNull(effect.desiredArtifact),
                ),
                appliedOwner = artifact.applied,
            )
        AndroidHostCommandEffectKind.ReloadNativeTunnel ->
            AndroidTunnelArtifactLifecycle.restorePreparedAfterNotDispatched(
                state = artifact,
                desiredOwner = AndroidTunnelArtifactOwner(
                    requireNotNull(effect.desiredSession),
                    requireNotNull(effect.desiredArtifact),
                ),
                appliedOwner = AndroidTunnelArtifactOwner(
                    requireNotNull(effect.targetSession),
                    requireNotNull(effect.appliedArtifact),
                ),
            )
        else -> artifact
    }

    private fun planEffect(
        history: List<AndroidHostCommandEffect>,
        spec: AndroidHostDurableEffectSpec,
        commandRef: AndroidHostCommandRef,
        nowUnixMs: Long,
    ): AndroidHostCommandEffect = AndroidHostCommandEffectPolicy.planNext(
        history = history,
        effectID = spec.effectID,
        commandRef = commandRef,
        kind = spec.kind,
        targetSession = spec.targetSession,
        desiredSession = spec.desiredSession,
        desiredArtifact = spec.desiredArtifact,
        appliedArtifact = spec.appliedArtifact,
        cleanupTarget = spec.cleanupTarget,
        nowUnixMs = nowUnixMs,
    ).nextEffect

    private fun compactForCommandAdmission(
        aggregate: AndroidHostDurableAggregate,
        command: AndroidHostCommandRecord,
        effectCreatedUnixMs: Long?,
    ): AndroidHostDurableAggregate = compactForCommandAdmission(
        aggregate = aggregate,
        commandRef = command.ref,
        effectCreatedUnixMs = effectCreatedUnixMs,
    )

    private fun compactForCommandAdmission(
        aggregate: AndroidHostDurableAggregate,
        commandRef: AndroidHostCommandRef,
        effectCreatedUnixMs: Long?,
    ): AndroidHostDurableAggregate = AndroidHostHistoryCompactionPolicy.plan(
        aggregate = aggregate,
        pins = AndroidHostHistoryPinPolicy.derive(aggregate),
        admission = AndroidHostHistoryAdmission(
            mode = if (
                commandRef.operation == AndroidHostCommandOperation.RestoreNativeRuntime
            ) {
                AndroidHostHistoryAdmissionMode.RestoreNativeRuntimeCritical
            } else {
                AndroidHostHistoryAdmissionMode.OrdinaryPublicCommand
            },
            commandCreatedUnixMs = listOf(commandRef.createdUnixMs),
            effectCreatedUnixMs = effectCreatedUnixMs?.let(::listOf).orEmpty(),
        ),
    ).compactedAggregate

    private fun compactForRetainedEffectAdmission(
        aggregate: AndroidHostDurableAggregate,
        effectCreatedUnixMs: Long,
    ): AndroidHostDurableAggregate = AndroidHostHistoryCompactionPolicy.plan(
        aggregate = aggregate,
        pins = AndroidHostHistoryPinPolicy.derive(aggregate),
        admission = AndroidHostHistoryAdmission.advanceRetainedWork(
            effectCreatedUnixMs = listOf(effectCreatedUnixMs),
        ),
    ).compactedAggregate

    private fun validateCommandsAndEffects(aggregate: AndroidHostDurableAggregate) {
        if (aggregate.dedupeFloorUnixMs < 0) fail("Host command history floor is negative")
        if (aggregate.effectHistoryFloorUnixMs < 0) fail("Host effect history floor is negative")
        if (aggregate.commands.size > AndroidHostHistoryCompactionPolicy.COMMAND_HARD_LIMIT) {
            fail("Host command history exceeds its hard limit")
        }
        aggregate.commands.forEach { (logicalID, command) ->
            if (logicalID != command.ref.logicalID) fail("Host command history key is stale")
            if (command.createdUnixMs <= aggregate.dedupeFloorUnixMs) {
                fail("Host command history is at or below its eviction floor")
            }
            val history = aggregate.effectHistories[logicalID]
                ?: fail("Host command omitted its retained effect history")
            if (command.isSnapshotPending()) requireSnapshotPending(command, history)
            val ordered = history.sortedBy(AndroidHostCommandEffect::ordinal)
            ordered.forEachIndexed { index, effect ->
                AndroidHostCommandEffectPolicy.validateRecord(effect)
                if (effect.commandRef != command.ref) fail("Host effect belongs to another command")
                if (effect.ordinal != index + 1L) fail("Host effect ordinal history is not contiguous")
            }
            if (history.count { !it.state.terminal } > 1) {
                fail("Host command has multiple non-terminal effects")
            }
            if (command.state.terminal && history.any { !it.state.terminal }) {
                fail("terminal Host command retains non-terminal effect")
            }
            history.singleOrNull { !it.state.terminal }?.let { open ->
                if (command.phase != phaseForOpenEffect(open)) {
                    fail("Host command phase does not match its open effect stage")
                }
                if (
                    command.ref.operation == AndroidHostCommandOperation.StartTunnel &&
                    open.kind in setOf(
                        AndroidHostCommandEffectKind.RequestVpnPermission,
                        AndroidHostCommandEffectKind.StartNativeTunnel,
                    ) &&
                    command.targetSession != open.desiredSession
                ) {
                    fail("Start command target does not match its open successor effect")
                }
                if (
                    command.ref.operation == AndroidHostCommandOperation.StartTunnel &&
                    open.kind == AndroidHostCommandEffectKind.PrepareStartArtifact &&
                    command.targetSession != open.targetSession
                ) {
                    fail("Start preparation target does not match its command")
                }
            }
        }
        if (aggregate.effectHistories.keys != aggregate.commands.keys) {
            fail("Host effect histories and command histories disagree")
        }
        if (aggregate.snapshotPendingCommands().size > 1) {
            fail("Host aggregate contains multiple pending Core snapshot watermarks")
        }
        val allEffectIDs = aggregate.effectHistories.values.flatten().map { it.effectID }
        if (allEffectIDs.size > AndroidHostHistoryCompactionPolicy.EFFECT_HARD_LIMIT) {
            fail("Host effect history exceeds its hard limit")
        }
        if (
            aggregate.effectHistories.values
                .asSequence()
                .flatten()
                .any { effect -> effect.createdUnixMs <= aggregate.effectHistoryFloorUnixMs }
        ) {
            fail("Host effect history is at or below its eviction floor")
        }
        if (allEffectIDs.distinct().size != allEffectIDs.size) {
            fail("Host aggregate contains duplicate effect IDs")
        }
    }

    private fun validateOwnership(aggregate: AndroidHostDurableAggregate) {
        val owner = aggregate.lifecycleOwnership.executionOwner
        val waiter = aggregate.lifecycleOwnership.reservedStop
        owner?.let {
            val durableCommand = aggregate.commands[it.command.ref.logicalID]
            if (durableCommand != it.command) fail("lifecycle owner command is not its durable row")
            if (aggregate.effectHistories[it.command.ref.logicalID] != it.effects) {
                fail("lifecycle owner effects are not its durable history")
            }
        }
        waiter?.let {
            if (aggregate.commands[it.command.ref.logicalID] != it.command) {
                fail("Reserved Stop waiter is not its durable command row")
            }
            if (aggregate.effectHistories[it.command.ref.logicalID] != emptyList<AndroidHostCommandEffect>()) {
                fail("Reserved Stop waiter owns effects before promotion")
            }
        }
        val expectedActive = buildSet {
            owner?.command?.ref?.logicalID?.let(::add)
            waiter?.command?.ref?.logicalID?.let(::add)
        }
        val actualActive = aggregate.commands.values
            .filter { command ->
                !command.state.terminal && !command.isSnapshotPending() && requiresLifecycleOwnership(
                    command,
                    aggregate.effectHistories.getValue(command.ref.logicalID),
                )
            }
            .mapTo(mutableSetOf()) { it.ref.logicalID }
        if (actualActive != expectedActive) fail("lifecycle ownership does not cover active commands")

        if (owner != null) {
            if (!allowsPreDispatchStartWithoutDurableCursor(aggregate, owner)) {
                val validationNow = validationTime(aggregate, owner.command.updatedUnixMs)
                AndroidHostLifecycleOwnershipPolicy.plan(
                    incoming = intent(owner.command),
                    tunnel = tunnelProjection(aggregate),
                    snapshot = aggregate.lifecycleOwnership,
                    nowUnixMs = validationNow,
                )
            }
        } else if (waiter != null) {
            fail("Reserved Stop exists without execution owner")
        }
    }

    private fun allowsPreDispatchStartWithoutDurableCursor(
        aggregate: AndroidHostDurableAggregate,
        owner: AndroidHostLifecycleOwner,
    ): Boolean =
        owner.command.ref.operation == AndroidHostCommandOperation.StartTunnel &&
            aggregate.artifactLifecycle.durableCursor == null &&
            aggregate.tunnelPhase == null &&
            aggregate.artifactLifecycle.phase in setOf(
                AndroidTunnelArtifactLifecyclePhase.Empty,
                AndroidTunnelArtifactLifecyclePhase.Prepared,
            )

    private fun validateActiveArtifactReferences(aggregate: AndroidHostDurableAggregate) {
        val referenced = AndroidTunnelArtifactLifecycle.references(aggregate.artifactLifecycle).descriptors
        aggregate.effectHistories.values.flatten()
            .filter { !it.state.terminal }
            .forEach { effect ->
                effect.desiredArtifact?.let { if (it !in referenced) fail("active desired artifact is unfenced") }
                effect.appliedArtifact?.let { if (it !in referenced) fail("active applied artifact is unfenced") }
            }
    }

    private fun validateTunnelProjection(aggregate: AndroidHostDurableAggregate) {
        val artifact = aggregate.artifactLifecycle
        val pending = pendingPermissionEffect(aggregate)
        val preparedNativeRetry = preparedNativeRetryEffect(aggregate)
        runtimeRecoveryRetryEffect(aggregate)
        if (aggregate.tunnelPhase == AndroidTunnelSessionPhase.PendingPermission) {
            if (
                artifact.phase != AndroidTunnelArtifactLifecyclePhase.Prepared ||
                artifact.operation != AndroidTunnelArtifactLifecycleOperation.Start ||
                pending == null ||
                pending.desiredSession == null ||
                pending.desiredArtifact != artifact.prepared?.artifact
            ) {
                fail("PendingPermission does not bind one exact prepared Start effect")
            }
            return
        }
        if (pending != null) {
            fail("non-terminal VPN permission effect is not projected as PendingPermission")
        }
        when (artifact.phase) {
            AndroidTunnelArtifactLifecyclePhase.Empty -> if (aggregate.tunnelPhase != null) {
                fail("empty artifact lifecycle has a tunnel phase")
            }
            AndroidTunnelArtifactLifecyclePhase.Stopped,
            AndroidTunnelArtifactLifecyclePhase.Stopping,
            -> if (aggregate.tunnelPhase != AndroidTunnelSessionPhase.Stopped) {
                fail("stopped artifact lifecycle is not fenced by stopped tunnel phase")
            }
            AndroidTunnelArtifactLifecyclePhase.Stable,
            AndroidTunnelArtifactLifecyclePhase.Recovering,
            AndroidTunnelArtifactLifecyclePhase.Applying,
            AndroidTunnelArtifactLifecyclePhase.Unknown,
            -> if (
                aggregate.tunnelPhase != AndroidTunnelSessionPhase.Active
            ) {
                fail("live artifact lifecycle is not Active")
            }
            AndroidTunnelArtifactLifecyclePhase.Failed -> {
                val expected = if (
                    artifact.operation == AndroidTunnelArtifactLifecycleOperation.Stop
                ) {
                    AndroidTunnelSessionPhase.Stopped
                } else {
                    AndroidTunnelSessionPhase.Active
                }
                if (aggregate.tunnelPhase != expected) {
                    fail("failed artifact lifecycle has the wrong tunnel phase")
                }
            }
            AndroidTunnelArtifactLifecyclePhase.Prepared -> {
                val expected = when {
                    preparedNativeRetry != null -> AndroidTunnelSessionPhase.Active
                    artifact.applied != null -> AndroidTunnelSessionPhase.Active
                    artifact.durableCursor != null -> AndroidTunnelSessionPhase.Stopped
                    else -> null
                }
                if (aggregate.tunnelPhase != expected) {
                    fail("prepared artifact lifecycle has the wrong tunnel phase")
                }
            }
        }
    }

    private fun pendingPermissionEffect(
        aggregate: AndroidHostDurableAggregate,
    ): AndroidHostCommandEffect? {
        val pending = aggregate.effectHistories.values.flatten().filter { effect ->
            !effect.state.terminal &&
                effect.kind == AndroidHostCommandEffectKind.RequestVpnPermission
        }
        if (pending.size > 1) fail("Host aggregate contains multiple pending VPN permission effects")
        return pending.singleOrNull()
    }

    private fun preparedNativeRetryEffect(
        aggregate: AndroidHostDurableAggregate,
    ): AndroidHostCommandEffect? {
        val artifact = aggregate.artifactLifecycle
        if (artifact.phase != AndroidTunnelArtifactLifecyclePhase.Prepared) return null
        val retries = aggregate.effectHistories.values.flatten().filter { effect ->
            effect.state == AndroidHostCommandEffectState.Ready &&
                effect.kind in NATIVE_APPLY_EFFECTS &&
                effect.lastProof?.outcome == AndroidHostCommandEffectProofOutcome.NotApplied
        }
        if (retries.size > 1) fail("prepared artifact lifecycle has multiple native retries")
        val retry = retries.singleOrNull() ?: return null
        val operation = when (retry.kind) {
            AndroidHostCommandEffectKind.StartNativeTunnel ->
                AndroidTunnelArtifactLifecycleOperation.Start
            AndroidHostCommandEffectKind.ReloadNativeTunnel ->
                AndroidTunnelArtifactLifecycleOperation.Reload
            else -> fail("prepared native retry kind is invalid")
        }
        val desiredCursor = retry.desiredSession
            ?: fail("prepared native retry omitted its desired cursor")
        val desiredArtifact = retry.desiredArtifact
            ?: fail("prepared native retry omitted its desired artifact")
        val prepared = artifact.prepared
            ?: fail("prepared native retry omitted its artifact preparation")
        if (
            artifact.operation != operation ||
            prepared.operation != operation ||
            prepared.artifact != desiredArtifact
        ) {
            fail("prepared native retry differs from its exact artifact preparation")
        }
        when (retry.kind) {
            AndroidHostCommandEffectKind.StartNativeTunnel -> {
                if (retry.appliedArtifact != null) {
                    fail("prepared Start retry effect unexpectedly names an applied artifact")
                }
                artifact.applied?.let { applied ->
                    if (
                        prepared.expectedCursor != applied.sessionCursor ||
                        desiredCursor.ref == applied.sessionCursor.ref
                    ) {
                        fail("prepared replacement Start retry differs from its applied baseline")
                    }
                }
            }
            AndroidHostCommandEffectKind.ReloadNativeTunnel -> {
                val applied = AndroidTunnelArtifactOwner(
                    requireNotNull(retry.targetSession),
                    requireNotNull(retry.appliedArtifact),
                )
                if (
                    artifact.applied != applied ||
                    prepared.expectedCursor != applied.sessionCursor ||
                    desiredCursor.ref != applied.sessionCursor.ref
                ) {
                    fail("prepared Reload retry differs from its exact applied owner")
                }
            }
        }
        return retry
    }

    /**
     * Binds the retained RuntimeLost proof to exactly one recoverable lifecycle transition.
     *
     * Ready is the write-before-dispatch recovery fence; Claim atomically advances Start/Reload to
     * Applying. Rollback deliberately stays Failed because its desired owner is the historical
     * rollback target, not a second Reload lifecycle transition.
     */
    private fun runtimeRecoveryRetryEffect(
        aggregate: AndroidHostDurableAggregate,
    ): AndroidHostCommandEffect? {
        val artifact = aggregate.artifactLifecycle
        val retries = aggregate.effectHistories.values.flatten().filter { effect ->
            !effect.state.terminal &&
                (
                    effect.lastProof?.outcome == AndroidHostCommandEffectProofOutcome.RuntimeLost ||
                        (
                            effect.commandRef.operation ==
                                AndroidHostCommandOperation.RestoreNativeRuntime &&
                                effect.kind == AndroidHostCommandEffectKind.StartNativeTunnel &&
                                effect.lastProof == null
                        ) ||
                        (
                            effect.commandRef.operation ==
                                AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot &&
                                effect.ordinal == 2L &&
                                effect.kind == AndroidHostCommandEffectKind.StartNativeTunnel &&
                                effect.lastProof == null
                        )
                    )
        }
        if (retries.size > 1) fail("artifact lifecycle has multiple runtime-loss retries")
        val retry = retries.singleOrNull()
        if (retry == null) {
            if (artifact.phase == AndroidTunnelArtifactLifecyclePhase.Recovering) {
                fail("runtime recovery lifecycle has no exact Ready effect")
            }
            return null
        }
        if (
            retry.state !in setOf(
                AndroidHostCommandEffectState.Ready,
                AndroidHostCommandEffectState.Claimed,
            ) ||
            retry.kind !in RUNTIME_LOSS_RETRY_EFFECTS
        ) {
            fail("runtime-loss proof is retained by an incompatible open effect")
        }
        val desired = AndroidTunnelArtifactOwner(
            retry.desiredSession ?: fail("runtime-loss retry omitted its desired cursor"),
            retry.desiredArtifact ?: fail("runtime-loss retry omitted its desired artifact"),
        )
        when (retry.kind) {
            AndroidHostCommandEffectKind.StartNativeTunnel,
            AndroidHostCommandEffectKind.ReloadNativeTunnel,
            -> {
                val expectedPhase = if (retry.state == AndroidHostCommandEffectState.Ready) {
                    AndroidTunnelArtifactLifecyclePhase.Recovering
                } else {
                    AndroidTunnelArtifactLifecyclePhase.Applying
                }
                val expectedOperation = if (
                    retry.kind == AndroidHostCommandEffectKind.StartNativeTunnel
                ) {
                    AndroidTunnelArtifactLifecycleOperation.Start
                } else {
                    AndroidTunnelArtifactLifecycleOperation.Reload
                }
                if (
                    artifact.phase != expectedPhase ||
                    artifact.operation != expectedOperation ||
                    artifact.desired != desired
                ) {
                    fail("runtime-loss retry differs from its exact apply lifecycle")
                }
                if (retry.kind == AndroidHostCommandEffectKind.StartNativeTunnel) {
                    if (retry.appliedArtifact != null) {
                        fail("runtime-loss Start unexpectedly names an applied artifact")
                    }
                    if (
                        retry.commandRef.operation ==
                        AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot
                    ) {
                        val command = aggregate.commands[retry.commandRef.logicalID]
                            ?: fail("snapshot recovery Start command is absent")
                        if (
                            retry.ordinal != 2L ||
                            retry.targetSession != null ||
                            retry.cleanupTarget != null ||
                            command.targetSession != artifact.transitionBaseCursor ||
                            artifact.cleanupOwners.isNotEmpty()
                        ) {
                            fail("snapshot recovery Start differs from its exact owner-free fence")
                        }
                        if (retry.state == AndroidHostCommandEffectState.Ready) {
                            val historical = artifact.applied
                                ?: fail("Ready snapshot recovery Start lost its historical owner")
                            if (
                                artifact.rollback != historical ||
                                historical.sessionCursor != artifact.transitionBaseCursor
                            ) {
                                fail("Ready snapshot recovery Start changed its historical baseline")
                            }
                        }
                    }
                    if (
                        retry.state == AndroidHostCommandEffectState.Claimed &&
                        (artifact.applied != null || artifact.rollback != null ||
                            artifact.cleanupOwners.isNotEmpty())
                    ) {
                        fail("claimed runtime-loss Start retained a process-owned baseline")
                    }
                } else {
                    val historical = AndroidTunnelArtifactOwner(
                        retry.targetSession
                            ?: fail("runtime-loss Reload omitted its historical cursor"),
                        retry.appliedArtifact
                            ?: fail("runtime-loss Reload omitted its historical artifact"),
                    )
                    if (artifact.applied != historical || artifact.rollback != historical) {
                        fail("runtime-loss Reload changed its historical rollback baseline")
                    }
                }
            }
            AndroidHostCommandEffectKind.RollbackNativeTunnel -> {
                val failed = AndroidTunnelArtifactOwner(
                    retry.targetSession
                        ?: fail("runtime-loss Rollback omitted its failed cursor"),
                    artifact.desired?.artifact
                        ?: fail("runtime-loss Rollback lost its failed desired artifact"),
                )
                if (
                    artifact.phase != AndroidTunnelArtifactLifecyclePhase.Failed ||
                    artifact.operation != AndroidTunnelArtifactLifecycleOperation.Reload ||
                    artifact.desired != failed ||
                    artifact.rollback != desired ||
                    artifact.applied != desired
                ) {
                    fail("runtime-loss Rollback changed its failed Reload owner fence")
                }
            }
            else -> fail("runtime-loss retry kind is invalid")
        }
        return retry
    }

    private fun tunnelProjection(
        aggregate: AndroidHostDurableAggregate,
    ): AndroidHostLifecycleTunnelSnapshot {
        val artifact = aggregate.artifactLifecycle
        val fence = AndroidTunnelArtifactLifecycle.ownerFence(artifact)
        val preparedNativeRetry = preparedNativeRetryEffect(aggregate)
        val runtimeRecoveryRetry = runtimeRecoveryRetryEffect(aggregate)
        val recoveringOwnerFree =
            artifact.phase == AndroidTunnelArtifactLifecyclePhase.Recovering
        val possibleOwners = if (recoveringOwnerFree) {
            emptySet()
        } else {
            buildSet {
                fence.desired?.let(::add)
                fence.applied?.let(::add)
                fence.rollback?.let(::add)
                addAll(fence.cleanupOwners)
            }.mapTo(mutableSetOf()) { owner ->
                AndroidHostLifecycleNativeOwner(owner.sessionCursor, owner.artifact)
            }
        }
        return AndroidHostLifecycleTunnelSnapshot(
            cursor = when {
                aggregate.tunnelPhase == AndroidTunnelSessionPhase.PendingPermission ->
                    pendingPermissionEffect(aggregate)?.desiredSession
                        ?: fail("PendingPermission omitted its desired tunnel cursor")
                preparedNativeRetry != null -> requireNotNull(preparedNativeRetry.desiredSession)
                else -> fence.durableCursor
            },
            phase = aggregate.tunnelPhase,
            nativeOwners = possibleOwners,
            nativeDispatchPending = preparedNativeRetry != null ||
                (
                    recoveringOwnerFree &&
                        runtimeRecoveryRetry?.state == AndroidHostCommandEffectState.Ready
                    ),
        )
    }

    private fun AndroidHostDurableAggregate.replaceEffect(
        located: LocatedEffect,
        replacement: AndroidHostCommandEffect,
        artifactLifecycle: AndroidTunnelArtifactLifecycleState = this.artifactLifecycle,
        tunnelPhase: AndroidTunnelSessionPhase? = this.tunnelPhase,
    ): AndroidHostDurableAggregate {
        val history = located.history.toMutableList().also { it[located.index] = replacement }.toList()
        val effects = effectHistories + (located.logicalID to history)
        return next(
            effectHistories = effects,
            lifecycleOwnership = lifecycleOwnership.rebind(commands, effects),
            artifactLifecycle = artifactLifecycle,
            tunnelPhase = tunnelPhase,
        )
    }

    private fun AndroidHostLifecycleOwnershipSnapshot.rebind(
        nextCommands: Map<String, AndroidHostCommandRecord>,
        nextEffects: Map<String, List<AndroidHostCommandEffect>>,
    ): AndroidHostLifecycleOwnershipSnapshot {
        val owner = executionOwner?.let {
            val logicalID = it.command.ref.logicalID
            AndroidHostLifecycleOwner(
                requireNotNull(nextCommands[logicalID]),
                requireNotNull(nextEffects[logicalID]),
            )
        }
        val waiter = reservedStop?.let {
            it.copy(command = requireNotNull(nextCommands[it.command.ref.logicalID]))
        }
        return AndroidHostLifecycleOwnershipSnapshot(owner, waiter)
    }

    private fun AndroidHostDurableAggregate.next(
        commands: Map<String, AndroidHostCommandRecord> = this.commands,
        effectHistories: Map<String, List<AndroidHostCommandEffect>> = this.effectHistories,
        lifecycleOwnership: AndroidHostLifecycleOwnershipSnapshot = this.lifecycleOwnership,
        artifactLifecycle: AndroidTunnelArtifactLifecycleState = this.artifactLifecycle,
        tunnelPhase: AndroidTunnelSessionPhase? = this.tunnelPhase,
        dedupeFloorUnixMs: Long = this.dedupeFloorUnixMs,
        effectHistoryFloorUnixMs: Long = this.effectHistoryFloorUnixMs,
    ): AndroidHostDurableAggregate {
        if (version.generation == Long.MAX_VALUE) fail("Host aggregate version overflow")
        return AndroidHostDurableAggregate(
            version = AndroidHostStateVersion(version.lineage, version.generation + 1),
            commands = commands,
            effectHistories = effectHistories,
            lifecycleOwnership = lifecycleOwnership,
            artifactLifecycle = artifactLifecycle,
            tunnelPhase = tunnelPhase,
            dedupeFloorUnixMs = dedupeFloorUnixMs,
            effectHistoryFloorUnixMs = effectHistoryFloorUnixMs,
        )
    }

    private fun changed(
        current: AndroidHostDurableAggregate,
        next: AndroidHostDurableAggregate,
        mutation: AndroidHostDurableMutationKind,
        claim: AndroidHostCommandEffectClaim? = null,
        lifecyclePlan: AndroidHostLifecycleOwnershipPlan? = null,
    ) = AndroidHostDurableCasCandidate(
        expectedVersion = current.version,
        expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(current.artifactLifecycle),
        next = next,
        nextArtifactReferences = AndroidTunnelArtifactLifecycle.references(next.artifactLifecycle),
        mutation = mutation,
        changed = true,
        claim = claim,
        lifecyclePlan = lifecyclePlan,
    )

    private fun replay(
        current: AndroidHostDurableAggregate,
        lifecyclePlan: AndroidHostLifecycleOwnershipPlan? = null,
    ) = AndroidHostDurableCasCandidate(
        expectedVersion = current.version,
        expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(current.artifactLifecycle),
        next = current,
        nextArtifactReferences = AndroidTunnelArtifactLifecycle.references(current.artifactLifecycle),
        mutation = AndroidHostDurableMutationKind.Replay,
        changed = false,
        lifecyclePlan = lifecyclePlan,
    )

    private fun AndroidHostDurableAggregate.locate(effectID: String): LocatedEffect {
        val matches = effectHistories.mapNotNull { (logicalID, history) ->
            history.indexOfFirst { it.effectID == effectID }
                .takeIf { it >= 0 }
                ?.let { LocatedEffect(logicalID, history, it, history[it]) }
        }
        return matches.singleOrNull() ?: fail("Host effect ID is absent or duplicated")
    }

    private data class LocatedEffect(
        val logicalID: String,
        val history: List<AndroidHostCommandEffect>,
        val index: Int,
        val effect: AndroidHostCommandEffect,
    )

    private fun intent(command: AndroidHostCommandRecord) = AndroidHostLifecycleIntent(
        command.ref,
        command.canonicalPayload,
        command.targetSession,
    )

    private fun sameCommandIdentity(
        existing: AndroidHostCommandRecord,
        incoming: AndroidHostCommandRecord,
    ): Boolean = existing.ref == incoming.ref && existing.canonicalPayload == incoming.canonicalPayload

    private fun sameCommandIdentity(
        existing: AndroidHostCommandRecord,
        incoming: AndroidHostLifecycleIntent,
    ): Boolean = existing.ref == incoming.commandRef && existing.canonicalPayload == incoming.canonicalPayload

    private fun requireExecutableReservation(command: AndroidHostCommandRecord) {
        if (
            command.state != AndroidHostCommandState.Running ||
            command.state.terminal ||
            command.phase == AndroidHostCommandPhase.Settled ||
            command.terminalUnixMs != null ||
            command.resultJSON != null ||
            command.error != null
        ) {
            fail("new Host lifecycle command is not an executable reservation")
        }
    }

    private fun lifecycleAcquirePlan(
        aggregate: AndroidHostDurableAggregate,
        command: AndroidHostCommandRecord,
        history: List<AndroidHostCommandEffect>,
        nowUnixMs: Long,
    ): AndroidHostLifecycleOwnershipPlan {
        val plan = AndroidHostLifecycleOwnershipPolicy.plan(
            incoming = intent(command),
            tunnel = tunnelProjection(aggregate),
            snapshot = aggregate.lifecycleOwnership,
            nowUnixMs = nowUnixMs,
        )
        if (plan !is AndroidHostLifecycleOwnershipPlan.Acquire) {
            fail("Host command cannot acquire lifecycle execution ownership")
        }
        if (history.isEmpty()) fail("lifecycle acquisition omitted its first durable effect")
        return plan
    }

    private fun commandForOpenEffect(
        command: AndroidHostCommandRecord,
        effect: AndroidHostCommandEffect,
        nowUnixMs: Long,
    ): AndroidHostCommandRecord {
        if (effect.commandRef != command.ref || effect.state.terminal) {
            fail("open effect does not bind its exact Host command")
        }
        val phase = phaseForOpenEffect(effect)
        if (phaseRank(phase) < phaseRank(command.phase)) {
            fail("Host command effect stage regresses its durable phase")
        }
        val target = when {
            command.ref.operation == AndroidHostCommandOperation.StartTunnel &&
                effect.kind in setOf(
                    AndroidHostCommandEffectKind.RequestVpnPermission,
                    AndroidHostCommandEffectKind.StartNativeTunnel,
                ) -> effect.desiredSession
                    ?: fail("Start effect omitted its successor tunnel cursor")
            else -> command.targetSession
        }
        if (
            command.ref.operation == AndroidHostCommandOperation.StartTunnel &&
            effect.kind == AndroidHostCommandEffectKind.PrepareStartArtifact &&
            effect.targetSession != command.targetSession
        ) {
            fail("Start preparation does not bind its command tunnel expectation")
        }
        if (command.phase == phase && command.targetSession == target) return command
        if (command.updatedUnixMs == Long.MAX_VALUE) fail("Host command stage time overflows")
        return command.copy(
            phase = phase,
            updatedUnixMs = maxOf(nowUnixMs, command.updatedUnixMs + 1, command.createdUnixMs),
            targetSession = target,
        )
    }

    private fun phaseForOpenEffect(effect: AndroidHostCommandEffect): AndroidHostCommandPhase =
        when (effect.kind) {
            AndroidHostCommandEffectKind.PrepareStartArtifact,
            AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
            -> AndroidHostCommandPhase.Preparing
            AndroidHostCommandEffectKind.RequestVpnPermission ->
                AndroidHostCommandPhase.WaitingExternal
            AndroidHostCommandEffectKind.StartNativeTunnel,
            AndroidHostCommandEffectKind.ReloadNativeTunnel,
            AndroidHostCommandEffectKind.RollbackNativeTunnel,
            AndroidHostCommandEffectKind.StopNativeTunnel,
            AndroidHostCommandEffectKind.CleanupSupersededTunnel,
            AndroidHostCommandEffectKind.PublishNotification,
            -> AndroidHostCommandPhase.Dispatched
        }

    private fun phaseRank(phase: AndroidHostCommandPhase): Int = when (phase) {
        AndroidHostCommandPhase.Preparing -> 0
        AndroidHostCommandPhase.WaitingExternal -> 1
        AndroidHostCommandPhase.Dispatched -> 2
        AndroidHostCommandPhase.Settled -> 3
    }

    private fun requiresLifecycleOwnership(
        command: AndroidHostCommandRecord,
        history: List<AndroidHostCommandEffect>,
    ): Boolean = when (command.ref.operation) {
        AndroidHostCommandOperation.StartTunnel,
        AndroidHostCommandOperation.StopTunnel,
        -> true
        AndroidHostCommandOperation.ApplyTunnelPreferences ->
            history.any { it.kind != AndroidHostCommandEffectKind.PublishNotification }
        AndroidHostCommandOperation.ReconcileCoreRuntimeMutation -> true
        AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot -> true
        AndroidHostCommandOperation.RestoreNativeRuntime -> true
        AndroidHostCommandOperation.UpdateUiPreferences,
        AndroidHostCommandOperation.RecoverTunnelSession,
        -> false
    }

    private fun AndroidHostCommandRecord.isSnapshotPending(): Boolean =
        ref.operation == AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot &&
            state == AndroidHostCommandState.Reserved

    private fun AndroidHostDurableAggregate.snapshotPendingCommands(): List<AndroidHostCommandRecord> =
        commands.values.filter { command -> command.isSnapshotPending() }

    private fun requireSnapshotPending(
        command: AndroidHostCommandRecord,
        history: List<AndroidHostCommandEffect>,
    ) {
        if (
            command.ref.operation != AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot ||
            command.state != AndroidHostCommandState.Reserved ||
            command.phase != AndroidHostCommandPhase.Preparing ||
            command.targetSession == null ||
            command.terminalUnixMs != null ||
            command.resultJSON != null ||
            command.error != null ||
            history.isNotEmpty()
        ) {
            fail("owner-free Core snapshot obligation has an invalid durable shape")
        }
    }

    private const val SNAPSHOT_SUPERSEDED_RESULT =
        "{\"superseded_by_higher_snapshot\":true}"

    private fun phaseAfterArtifactTransition(
        artifact: AndroidTunnelArtifactLifecycleState,
    ): AndroidTunnelSessionPhase? = when (artifact.phase) {
        AndroidTunnelArtifactLifecyclePhase.Empty -> null
        AndroidTunnelArtifactLifecyclePhase.Stopped,
        AndroidTunnelArtifactLifecyclePhase.Stopping,
        -> AndroidTunnelSessionPhase.Stopped
        AndroidTunnelArtifactLifecyclePhase.Stable,
        AndroidTunnelArtifactLifecyclePhase.Recovering,
        AndroidTunnelArtifactLifecyclePhase.Applying,
        AndroidTunnelArtifactLifecyclePhase.Unknown,
        -> AndroidTunnelSessionPhase.Active
        AndroidTunnelArtifactLifecyclePhase.Failed -> if (
            artifact.operation == AndroidTunnelArtifactLifecycleOperation.Stop
        ) {
            AndroidTunnelSessionPhase.Stopped
        } else {
            AndroidTunnelSessionPhase.Active
        }
        AndroidTunnelArtifactLifecyclePhase.Prepared -> when {
            artifact.applied != null -> AndroidTunnelSessionPhase.Active
            artifact.durableCursor != null -> AndroidTunnelSessionPhase.Stopped
            else -> null
        }
    }

    private fun phaseAfterEffect(
        artifact: AndroidTunnelArtifactLifecycleState,
        effect: AndroidHostCommandEffect?,
    ): AndroidTunnelSessionPhase? = when {
        effect != null &&
            !effect.state.terminal &&
            effect.kind == AndroidHostCommandEffectKind.RequestVpnPermission ->
            AndroidTunnelSessionPhase.PendingPermission
        effect != null &&
            !effect.state.terminal &&
            effect.kind in NATIVE_APPLY_EFFECTS -> AndroidTunnelSessionPhase.Active
        else -> phaseAfterArtifactTransition(artifact)
    }

    private fun validationTime(aggregate: AndroidHostDurableAggregate, commandUpdated: Long): Long {
        val cursorUpdated = if (aggregate.tunnelPhase == AndroidTunnelSessionPhase.PendingPermission) {
            pendingPermissionEffect(aggregate)?.desiredSession?.updatedUnixMs ?: 0
        } else {
            aggregate.artifactLifecycle.durableCursor?.updatedUnixMs ?: 0
        }
        val latest = maxOf(commandUpdated, cursorUpdated, 1)
        if (latest == Long.MAX_VALUE) fail("Host aggregate validation time overflows")
        return latest + 1
    }

    private fun validateNow(nowUnixMs: Long) {
        if (nowUnixMs <= 0) fail("Host aggregate transaction time must be positive")
    }

    private fun fail(message: String): Nothing = throw AndroidHostDurableAggregateException(message)

    private val ATOMIC_GENERIC_OPERATIONS = setOf(
        AndroidHostCommandOperation.UpdateUiPreferences,
        AndroidHostCommandOperation.RecoverTunnelSession,
        AndroidHostCommandOperation.ApplyTunnelPreferences,
    )
    private val QUIESCENT_ARTIFACT_PHASES = setOf(
        AndroidTunnelArtifactLifecyclePhase.Empty,
        AndroidTunnelArtifactLifecyclePhase.Stopped,
        AndroidTunnelArtifactLifecyclePhase.Stable,
    )
    private val NATIVE_APPLY_EFFECTS = setOf(
        AndroidHostCommandEffectKind.StartNativeTunnel,
        AndroidHostCommandEffectKind.ReloadNativeTunnel,
    )
    private val RUNTIME_LOSS_RETRY_EFFECTS = NATIVE_APPLY_EFFECTS +
        AndroidHostCommandEffectKind.RollbackNativeTunnel
}

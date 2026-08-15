package app.netpilot.android

import java.nio.charset.StandardCharsets

/**
 * Complete pure Authority transactions for active ApplyTunnelPreferences reloads.
 *
 * Native failure is deliberately two-stage: one full commit records the exact failed desired owner
 * and creates a durable rollback effect; a later proof-bearing commit restores the old owner and
 * terminally rejects the command. No transition performs native work inside the Store CAS.
 */
internal object AndroidPlatformReloadAuthorityTransitionPolicy {
    /** Reserves the exact active owner and its Core artifact-preparation outbox effect. */
    fun reserveReload(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        expectedHostStateVersion: AndroidHostStateVersion,
        expectedPreferencesGeneration: Long,
        newSmartRouting: Boolean,
        applied: AndroidPlatformTunnelSessionMaterialization,
        prepareEffectID: String,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        if (command.ref.operation != AndroidHostCommandOperation.ApplyTunnelPreferences) {
            fail("preference Reload reservation requires ApplyTunnelPreferences")
        }
        requireReloadCommand(command, applied.cursor, AndroidHostCommandPhase.Preparing)
        val candidate = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            aggregate = current.host,
            command = command,
            firstEffect = AndroidHostDurableEffectSpec(
                effectID = prepareEffectID,
                kind = AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
                targetSession = applied.cursor,
                appliedArtifact = applied.descriptor,
            ),
            nowUnixMs = nowUnixMs,
        )
        if (!candidate.changed) {
            requireExactReservationReplay(
                current = current,
                command = command,
                prepareEffectID = prepareEffectID,
                expectedHostStateVersion = expectedHostStateVersion,
                applied = applied,
            )
            return AndroidPlatformStateAuthorityTransition.Replay(current)
        }
        requireAdmissionFence(
            current,
            candidate,
            expectedHostStateVersion,
            expectedPreferencesGeneration,
            newSmartRouting,
            applied,
        )
        val next = current.withHost(candidate.next)
        return commit(
            current = current,
            candidate = candidate,
            authority = next,
            artifactWrites = emptyList(),
            wakeEffectID = prepareEffectID,
        )
    }

    /**
     * Settles Core preparation, advances preferences and desired session revision, and dispatches
     * native Reload in the same Store CAS.
     */
    fun continuePreparedReload(
        current: AndroidPlatformStateAuthority,
        prepareProof: AndroidHostCommandEffectProof,
        expectedPreferencesGeneration: Long,
        newSmartRouting: Boolean,
        applied: AndroidPlatformTunnelSessionMaterialization,
        desired: AndroidPlatformTunnelSessionMaterialization,
        reloadEffectID: String,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        if (prepareProof.claim.commandRef.operation !=
            AndroidHostCommandOperation.ApplyTunnelPreferences
        ) {
            fail("preference Reload continuation requires ApplyTunnelPreferences")
        }
        requirePreparationProof(prepareProof, applied, desired, newSmartRouting)
        val candidate = AndroidHostDurableAggregatePolicy.settleAndEnqueue(
            aggregate = current.host,
            effectID = prepareProof.claim.effectID,
            proof = prepareProof,
            nextSpec = AndroidHostDurableEffectSpec(
                effectID = reloadEffectID,
                kind = AndroidHostCommandEffectKind.ReloadNativeTunnel,
                targetSession = applied.cursor,
                desiredSession = desired.cursor,
                desiredArtifact = desired.descriptor,
                appliedArtifact = applied.descriptor,
            ),
            nowUnixMs = nowUnixMs,
        )
        if (!candidate.changed) {
            requireContinuationReplay(
                current,
                prepareProof.claim.commandRef,
                expectedPreferencesGeneration,
                newSmartRouting,
            )
            return AndroidPlatformStateAuthorityTransition.Replay(current)
        }
        requireCurrentApplied(current, applied)
        requireContinuationPreferenceIntent(
            current,
            expectedPreferencesGeneration,
            newSmartRouting,
            applied,
        )
        val projection = AndroidPlatformTunnelSessionTransitionPolicy.reloadDesired(
            current = current.tunnelProjection(),
            committedHostStateVersion = candidate.next.version,
            applied = applied,
            desired = desired,
        )
        val currentPreferences = current.preferences
            ?: fail("reload continuation lost its language preference")
        val nextPreferences = AndroidPlatformPreferences(
            languageTag = currentPreferences.languageTag,
            smartRouting = newSmartRouting,
            generation = nextPreferencesGeneration(currentPreferences.generation),
            quickSettingsHintAcknowledged =
                currentPreferences.quickSettingsHintAcknowledged,
        )
        val next = current.join(candidate.next, projection, nextPreferences)
        return commit(
            current = current,
            candidate = candidate,
            authority = next,
            artifactWrites = listOf(
                AndroidPlatformArtifactContentWrite(
                    desired.descriptor.content,
                    desired.config.toByteArray(StandardCharsets.UTF_8),
                ),
            ),
            wakeEffectID = reloadEffectID,
        )
    }

    /**
     * Settles preparation for an already committed Core mutation without manufacturing a
     * preference change. The exact target StateVersion is a lower bound on the prepared artifact;
     * preferences and their generation remain byte-for-byte unchanged in this CAS.
     */
    fun continuePreparedCoreRuntimeReload(
        current: AndroidPlatformStateAuthority,
        prepareProof: AndroidHostCommandEffectProof,
        targetCoreStateVersion: AndroidCoreStateVersion,
        applied: AndroidPlatformTunnelSessionMaterialization,
        desired: AndroidPlatformTunnelSessionMaterialization,
        reloadEffectID: String,
        nativeTopology: AndroidPlatformNativeRuntimeTopologyObservation.ExactOwner,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        if (!prepareProof.claim.commandRef.operation.isCoreRuntimeReconcileOperation()) {
            fail("Core runtime Reload preparation belongs to another command operation")
        }
        requirePreparationProof(
            prepareProof,
            applied,
            desired,
            desired.descriptor.smartRouting,
        )
        if (
            !targetCoreStateVersion.sameLineage(applied.descriptor.sourceStateVersion) ||
            targetCoreStateVersion.generation <= applied.descriptor.sourceStateVersion.generation ||
            !desired.descriptor.sourceStateVersion.covers(targetCoreStateVersion)
        ) {
            fail("Core runtime Reload artifact does not cover its exact committed target")
        }
        requireExactNativeOwner(nativeTopology, applied)
        val candidate = AndroidHostDurableAggregatePolicy.settleAndEnqueue(
            aggregate = current.host,
            effectID = prepareProof.claim.effectID,
            proof = prepareProof,
            nextSpec = AndroidHostDurableEffectSpec(
                effectID = reloadEffectID,
                kind = AndroidHostCommandEffectKind.ReloadNativeTunnel,
                targetSession = applied.cursor,
                desiredSession = desired.cursor,
                desiredArtifact = desired.descriptor,
                appliedArtifact = applied.descriptor,
            ),
            nowUnixMs = nowUnixMs,
        )
        if (!candidate.changed) {
            requireCoreRuntimeContinuationReplay(current, prepareProof.claim.commandRef)
            return AndroidPlatformStateAuthorityTransition.Replay(current)
        }
        requireCurrentApplied(current, applied)
        // Host preferences retain the legacy requested value. Once Core policy authority is
        // adopted, the applied descriptor records the effective dynamic-routing value instead;
        // those two values are intentionally allowed to differ.
        val preferences = current.requirePreferences()
        val projection = AndroidPlatformTunnelSessionTransitionPolicy.reloadDesired(
            current = current.tunnelProjection(),
            committedHostStateVersion = candidate.next.version,
            applied = applied,
            desired = desired,
        )
        val next = current.join(candidate.next, projection, preferences)
        return commit(
            current = current,
            candidate = candidate,
            authority = next,
            artifactWrites = listOf(
                AndroidPlatformArtifactContentWrite(
                    desired.descriptor.content,
                    desired.config.toByteArray(StandardCharsets.UTF_8),
                ),
            ),
            wakeEffectID = reloadEffectID,
            nativeRuntimeTopologyFence = nativeTopology.fence,
        )
    }

    /**
     * Settles a Core snapshot preparation into a cold native Start after exact owner absence.
     *
     * The old applied owner remains only as historical durable evidence until the Start claim is
     * dispatched. The successor itself carries no target/applied owner because the topology fence
     * proves that no process-live native resource can be reloaded.
     */
    fun continuePreparedCoreRuntimeStart(
        current: AndroidPlatformStateAuthority,
        prepareProof: AndroidHostCommandEffectProof,
        targetCoreStateVersion: AndroidCoreStateVersion,
        applied: AndroidPlatformTunnelSessionMaterialization,
        desired: AndroidPlatformTunnelSessionMaterialization,
        startEffectID: String,
        nativeTopology: AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        if (
            prepareProof.claim.commandRef.operation !=
            AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot
        ) {
            fail("Core runtime cold Start requires a snapshot command")
        }
        requirePreparationProof(
            prepareProof,
            applied,
            desired,
            desired.descriptor.smartRouting,
        )
        if (
            !targetCoreStateVersion.sameLineage(applied.descriptor.sourceStateVersion) ||
            targetCoreStateVersion.generation <= applied.descriptor.sourceStateVersion.generation ||
            !desired.descriptor.sourceStateVersion.covers(targetCoreStateVersion)
        ) {
            fail("Core runtime cold Start artifact does not cover its exact committed target")
        }
        requireExactNoNativeOwner(nativeTopology)
        val candidate = AndroidHostDurableAggregatePolicy
            .settleSnapshotPreparationAndEnqueueRecoveryStart(
                aggregate = current.host,
                effectID = prepareProof.claim.effectID,
                proof = prepareProof,
                nextSpec = AndroidHostDurableEffectSpec(
                    effectID = startEffectID,
                    kind = AndroidHostCommandEffectKind.StartNativeTunnel,
                    desiredSession = desired.cursor,
                    desiredArtifact = desired.descriptor,
                ),
                nowUnixMs = nowUnixMs,
        )
        if (!candidate.changed) {
            requireCoreRuntimeContinuationReplay(current, prepareProof.claim.commandRef)
            return AndroidPlatformStateAuthorityTransition.Replay(current)
        }
        requireCurrentApplied(current, applied)
        val preferences = current.requirePreferences()
        val projection = AndroidPlatformTunnelSessionTransitionPolicy.coreSnapshotRecoveryDesired(
            current = current.tunnelProjection(),
            committedHostStateVersion = candidate.next.version,
            applied = applied,
            desired = desired,
        )
        val next = current.join(candidate.next, projection, preferences)
        return commit(
            current = current,
            candidate = candidate,
            authority = next,
            artifactWrites = listOf(
                AndroidPlatformArtifactContentWrite(
                    desired.descriptor.content,
                    desired.config.toByteArray(StandardCharsets.UTF_8),
                ),
            ),
            wakeEffectID = startEffectID,
            nativeRuntimeTopologyFence = nativeTopology.fence,
        )
    }

    /**
     * Advances only the durable snapshot coverage watermark when Core returned identical bytes.
     * The old native owner and its provenance remain byte-for-byte untouched.
     */
    fun completeCoveredCoreRuntimeSnapshot(
        current: AndroidPlatformStateAuthority,
        prepareProof: AndroidHostCommandEffectProof,
        targetCoreStateVersion: AndroidCoreStateVersion,
        applied: AndroidPlatformTunnelSessionMaterialization,
        desired: AndroidPlatformTunnelSessionMaterialization,
        nativeTopology: AndroidPlatformNativeRuntimeTopologyObservation.ExactOwner,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        if (prepareProof.claim.commandRef.operation !=
            AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot
        ) {
            fail("same-content coverage requires a Core runtime snapshot command")
        }
        requirePreparationProof(
            prepareProof,
            applied,
            desired,
            applied.descriptor.smartRouting,
        )
        if (
            desired.config != applied.config ||
            desired.descriptor.content != applied.descriptor.content ||
            !targetCoreStateVersion.sameLineage(applied.descriptor.sourceStateVersion) ||
            targetCoreStateVersion.generation <= applied.descriptor.sourceStateVersion.generation ||
            !desired.descriptor.sourceStateVersion.covers(targetCoreStateVersion) ||
            desired.descriptor.smartRouting != applied.descriptor.smartRouting
        ) {
            fail("same-content Core snapshot proof does not cover its exact target")
        }
        requireExactNativeOwner(nativeTopology, applied)
        requireCurrentApplied(current, applied)
        val command = current.host.commands[prepareProof.claim.commandRef.logicalID]
            ?.takeIf { it.ref == prepareProof.claim.commandRef }
            ?: fail("same-content Core snapshot command is absent")
        val candidate = AndroidHostDurableAggregatePolicy.settleAndComplete(
            aggregate = current.host,
            effectID = prepareProof.claim.effectID,
            proof = prepareProof,
            expectedCommand = command,
            resultJSON = COVERED_WITHOUT_NATIVE_RESULT,
            nowUnixMs = nowUnixMs,
        )
        val next = current.withHost(candidate.next)
        if (!candidate.changed) return exactReplay(current, next)
        return commit(
            current = current,
            candidate = candidate,
            authority = next,
            artifactWrites = emptyList(),
            wakeEffectID = null,
            nativeRuntimeTopologyFence = nativeTopology.fence,
        )
    }

    /**
     * Terminally rejects Core preparation without changing the exact active native owner.
     *
     * Preparation is a pure Core projection, so a negative proof cannot advance preferences,
     * session revision, or artifact ownership. A Reserved Stop is deliberately rejected here:
     * lifecycle takeover owns convergence once such a waiter exists and this command may no longer
     * release itself independently.
     */
    fun rejectPreparation(
        current: AndroidPlatformStateAuthority,
        prepareProof: AndroidHostCommandEffectProof,
        applied: AndroidPlatformTunnelSessionMaterialization,
        commandFence: AndroidHostCommandRecord,
        error: AndroidHostCommandError,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        if (
            prepareProof.claim.kind !=
            AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact ||
            prepareProof.outcome != AndroidHostCommandEffectProofOutcome.FailedTerminal ||
            prepareProof.claim.targetSession != applied.cursor ||
            prepareProof.claim.appliedArtifact != applied.descriptor ||
            prepareProof.desiredArtifact != null ||
            prepareProof.cleanupTarget != null ||
            prepareProof.permissionGranted != null ||
            prepareProof.nativeOwnerObservation != null ||
            error.retryable
        ) {
            fail("Reload preparation rejection does not bind its exact terminal proof")
        }
        requireReloadCommand(commandFence, applied.cursor, AndroidHostCommandPhase.Preparing)
        if (commandFence.ref != prepareProof.claim.commandRef) {
            fail("Reload preparation rejection command fence belongs to another effect")
        }
        if (current.host.lifecycleOwnership.reservedStop != null) {
            fail("Reload preparation cannot complete while a Reserved Stop waiter exists")
        }
        requireCurrentApplied(current, applied)
        val candidate = AndroidHostDurableAggregatePolicy.settleAndComplete(
            aggregate = current.host,
            effectID = prepareProof.claim.effectID,
            proof = prepareProof,
            expectedCommand = commandFence,
            error = error,
            nowUnixMs = nowUnixMs,
        )
        val next = current.withHost(candidate.next)
        if (!candidate.changed) return exactReplay(current, next)
        return commit(
            current = current,
            candidate = candidate,
            authority = next,
            artifactWrites = emptyList(),
            wakeEffectID = null,
        )
    }

    /** Marks an expired native Reload claim and both possible owners Unknown in one CAS. */
    fun expireNativeReloadToUnknown(
        current: AndroidPlatformStateAuthority,
        unknownProof: AndroidHostCommandEffectProof,
        applied: AndroidPlatformTunnelSessionMaterialization,
        desired: AndroidPlatformTunnelSessionMaterialization,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        requireNativeProof(
            unknownProof,
            AndroidHostCommandEffectProofOutcome.Unknown,
            applied,
            desired,
        )
        val detail = unknownProof.detail
            ?.takeIf(String::isNotBlank)
            ?: fail("native Reload Unknown proof omitted its canonical detail")
        val candidate = AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
            aggregate = current.host,
            effectID = unknownProof.claim.effectID,
            proof = unknownProof,
            nowUnixMs = nowUnixMs,
        )
        val projection = AndroidPlatformTunnelSessionTransitionPolicy.nativeReloadUnknown(
            current = current.tunnelProjection(),
            committedHostStateVersion = candidate.next.version,
            applied = applied,
            desired = desired,
            detail = detail,
        )
        val next = current.join(candidate.next, projection, current.requirePreferences())
        if (!candidate.changed) return exactReplay(current, next)
        return commit(
            current = current,
            candidate = candidate,
            authority = next,
            artifactWrites = emptyList(),
            wakeEffectID = null,
        )
    }

    /**
     * Records exact native Reload failure and makes restoration of the old owner durable work.
     * A Reserved Stop already waiting on this exact native effect wins: failure evidence is still
     * committed, but no rollback capability is released for it to race.
     */
    fun failNativeReloadAndEnqueueRollback(
        current: AndroidPlatformStateAuthority,
        nativeProof: AndroidHostCommandEffectProof,
        applied: AndroidPlatformTunnelSessionMaterialization,
        desired: AndroidPlatformTunnelSessionMaterialization,
        commandFence: AndroidHostCommandRecord,
        rollbackEffectID: String,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        requireNativeProof(
            nativeProof,
            AndroidHostCommandEffectProofOutcome.FailedTerminal,
            applied,
            desired,
        )
        val detail = nativeProof.detail
            ?.takeIf(String::isNotBlank)
            ?: fail("native Reload failure omitted its canonical detail")
        requireReloadCommand(commandFence, applied.cursor, AndroidHostCommandPhase.Dispatched)
        if (commandFence.ref != nativeProof.claim.commandRef) {
            fail("native Reload failure command fence belongs to another effect")
        }
        val stopWins = reservedStopBlocks(current, nativeProof.claim)
        val candidate = if (stopWins) {
            settleEvidenceOnly(current.host, nativeProof, nowUnixMs)
        } else {
            AndroidHostDurableAggregatePolicy.settleAndEnqueue(
                aggregate = current.host,
                effectID = nativeProof.claim.effectID,
                proof = nativeProof,
                nextSpec = AndroidHostDurableEffectSpec(
                    effectID = rollbackEffectID,
                    kind = AndroidHostCommandEffectKind.RollbackNativeTunnel,
                    targetSession = desired.cursor,
                    desiredSession = applied.cursor,
                    desiredArtifact = applied.descriptor,
                    appliedArtifact = applied.descriptor,
                ),
                nowUnixMs = nowUnixMs,
            )
        }
        val projection = AndroidPlatformTunnelSessionTransitionPolicy.nativeReloadFailed(
            current = current.tunnelProjection(),
            committedHostStateVersion = candidate.next.version,
            applied = applied,
            desired = desired,
            detail = detail,
            recoveryRequired = true,
            previousRuntimeOwnerPresent = nativeProof.nativeOwnerObservation !=
                AndroidHostCommandNativeOwnerObservation.RuntimeRecoveryOwnerAbsent,
        )
        val next = current.join(candidate.next, projection, current.requirePreferences())
        if (!candidate.changed) return exactReplay(current, next)
        return commit(
            current = current,
            candidate = candidate,
            authority = next,
            artifactWrites = emptyList(),
            wakeEffectID = rollbackEffectID.takeUnless { stopWins },
        )
    }

    /**
     * Restores the exact previous owner, rolls the preference value back at a newer generation, and
     * terminally rejects the original mutation. If Stop is waiting on the rollback claim, the proof
     * is committed without releasing the old command; Stop performs the following takeover CAS.
     */
    fun completeNativeRollbackSuccess(
        current: AndroidPlatformStateAuthority,
        rollbackProof: AndroidHostCommandEffectProof,
        applied: AndroidPlatformTunnelSessionMaterialization,
        desired: AndroidPlatformTunnelSessionMaterialization,
        commandFence: AndroidHostCommandRecord,
        error: AndroidHostCommandError,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        requireRollbackProof(
            current = current,
            proof = rollbackProof,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            applied = applied,
            desired = desired,
        )
        requireRollbackCommand(commandFence, rollbackProof.claim.commandRef, applied.cursor)
        if (error.retryable) fail("completed Reload rollback error cannot be retryable")
        val stopWins = reservedStopBlocks(current, rollbackProof.claim)
        val candidate = if (stopWins) {
            settleEvidenceOnly(current.host, rollbackProof, nowUnixMs)
        } else {
            AndroidHostDurableAggregatePolicy.settleAndComplete(
                aggregate = current.host,
                effectID = rollbackProof.claim.effectID,
                proof = rollbackProof,
                expectedCommand = commandFence,
                error = error,
                nowUnixMs = nowUnixMs,
            )
        }
        val projection = AndroidPlatformTunnelSessionTransitionPolicy.rollbackReload(
            current = current.tunnelProjection(),
            committedHostStateVersion = candidate.next.version,
            desired = desired,
            exactApplied = applied,
            previousRuntimeOwnerPresent = current.tunnelSession?.runtimeApply
                ?.appliedCoreStateVersion != null,
        )
        val preferences = if (
            candidate.changed &&
            commandFence.ref.operation == AndroidHostCommandOperation.ApplyTunnelPreferences
        ) {
            rollbackPreferences(current, applied, desired)
        } else {
            current.requirePreferences()
        }
        val next = current.join(candidate.next, projection, preferences)
        if (!candidate.changed) return exactReplay(current, next)
        return commit(
            current = current,
            candidate = candidate,
            authority = next,
            artifactWrites = emptyList(),
            wakeEffectID = null,
        )
    }

    /** Records a failed restoration attempt while retaining both possible-owner fences. */
    fun completeNativeRollbackFailure(
        current: AndroidPlatformStateAuthority,
        rollbackProof: AndroidHostCommandEffectProof,
        applied: AndroidPlatformTunnelSessionMaterialization,
        desired: AndroidPlatformTunnelSessionMaterialization,
        commandFence: AndroidHostCommandRecord,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        requireRollbackProof(
            current = current,
            proof = rollbackProof,
            outcome = AndroidHostCommandEffectProofOutcome.FailedTerminal,
            applied = applied,
            desired = desired,
        )
        requireRollbackCommand(commandFence, rollbackProof.claim.commandRef, applied.cursor)
        val detail = rollbackProof.detail
            ?.takeIf(String::isNotBlank)
            ?: fail("native Reload rollback failure omitted its canonical detail")
        val candidate = settleEvidenceOnly(current.host, rollbackProof, nowUnixMs)
        val projection = AndroidPlatformTunnelSessionTransitionPolicy.nativeRollbackFailed(
            current = current.tunnelProjection(),
            committedHostStateVersion = candidate.next.version,
            applied = applied,
            desired = desired,
            detail = detail,
            previousRuntimeOwnerPresent = rollbackProof.nativeOwnerObservation !=
                AndroidHostCommandNativeOwnerObservation.RuntimeRecoveryOwnerAbsent,
        )
        val next = current.join(candidate.next, projection, current.requirePreferences())
        if (!candidate.changed) return exactReplay(current, next)
        return commit(
            current = current,
            candidate = candidate,
            authority = next,
            artifactWrites = emptyList(),
            wakeEffectID = null,
        )
    }

    /**
     * Positively reconciles a Claimed or Unknown native Reload and terminally commits the exact
     * ApplyTunnelPreferences command in one CAS.
     */
    fun completeNativeReloadSuccess(
        current: AndroidPlatformStateAuthority,
        nativeProof: AndroidHostCommandEffectProof,
        applied: AndroidPlatformTunnelSessionMaterialization,
        desired: AndroidPlatformTunnelSessionMaterialization,
        commandFence: AndroidHostCommandRecord,
        resultJSON: String,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        requireNativeProof(
            nativeProof,
            AndroidHostCommandEffectProofOutcome.Succeeded,
            applied,
            desired,
        )
        if (nativeProof.desiredArtifact != desired.descriptor) {
            fail("native Reload success omitted its exact desired artifact proof")
        }
        requireReloadCommand(commandFence, applied.cursor, AndroidHostCommandPhase.Dispatched)
        if (commandFence.ref != nativeProof.claim.commandRef) {
            fail("native Reload command fence belongs to another effect")
        }
        val stopWins = reservedStopBlocks(current, nativeProof.claim)
        val candidate = if (stopWins) {
            settleEvidenceOnly(current.host, nativeProof, nowUnixMs)
        } else {
            AndroidHostDurableAggregatePolicy.settleAndComplete(
                aggregate = current.host,
                effectID = nativeProof.claim.effectID,
                proof = nativeProof,
                expectedCommand = commandFence,
                resultJSON = resultJSON,
                nowUnixMs = nowUnixMs,
            )
        }
        val projection = AndroidPlatformTunnelSessionTransitionPolicy.nativeReloadSucceeded(
            current = current.tunnelProjection(),
            committedHostStateVersion = candidate.next.version,
            applied = applied,
            desired = desired,
            // A RuntimeLost retry preserves the historical artifact only as a rollback fence. The
            // complete current Authority has already validated that a null applied provenance is
            // legal only while the open effect retains its exact RuntimeLost recovery proof.
            previousRuntimeOwnerPresent = current.tunnelSession?.runtimeApply
                ?.appliedCoreStateVersion != null,
        )
        val next = current.join(candidate.next, projection, current.requirePreferences())
        if (!candidate.changed) return exactReplay(current, next)
        return commit(
            current = current,
            candidate = candidate,
            authority = next,
            artifactWrites = emptyList(),
            wakeEffectID = null,
        )
    }

    private fun requireAdmissionFence(
        current: AndroidPlatformStateAuthority,
        candidate: AndroidHostDurableCasCandidate,
        expectedHostStateVersion: AndroidHostStateVersion,
        expectedPreferencesGeneration: Long,
        newSmartRouting: Boolean,
        applied: AndroidPlatformTunnelSessionMaterialization,
    ) {
        if (
            current.host.version != expectedHostStateVersion ||
            candidate.expectedVersion != expectedHostStateVersion ||
            candidate.expectedArtifactFence !=
            AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle)
        ) {
            fail("reload admission HostStateVersion or artifact fence is stale")
        }
        requireCurrentApplied(current, applied)
        requireAdmissionPreferenceIntent(
            current,
            expectedPreferencesGeneration,
            newSmartRouting,
            applied,
        )
    }

    private fun requireExactReservationReplay(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        prepareEffectID: String,
        expectedHostStateVersion: AndroidHostStateVersion,
        applied: AndroidPlatformTunnelSessionMaterialization,
    ) {
        val durable = current.host.commands[command.ref.logicalID]
            ?: fail("reload reservation replay has no durable command")
        val prepare = current.host.effectHistories[command.ref.logicalID]
            .orEmpty()
            .firstOrNull()
            ?: fail("reload reservation replay has no preparation effect")
        if (
            !current.host.version.sameLineage(expectedHostStateVersion) ||
            current.host.version.generation < nextHostVersion(expectedHostStateVersion).generation ||
            durable.ref != command.ref ||
            durable.canonicalPayload != command.canonicalPayload ||
            prepare.effectID != prepareEffectID ||
            prepare.kind != AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact ||
            prepare.targetSession != applied.cursor ||
            prepare.appliedArtifact != applied.descriptor
        ) {
            fail("reload reservation replay differs from its durable command and first effect")
        }
    }

    private fun requireAdmissionPreferenceIntent(
        current: AndroidPlatformStateAuthority,
        expectedGeneration: Long,
        newSmartRouting: Boolean,
        applied: AndroidPlatformTunnelSessionMaterialization,
    ) {
        val preferences = current.preferences
            ?: fail("active reload requires initialized preferences")
        if (
            preferences.generation != expectedGeneration ||
            preferences.smartRouting != applied.descriptor.smartRouting ||
            newSmartRouting == preferences.smartRouting
        ) {
            fail("reload preference expectation or smart-routing intent is stale")
        }
    }

    private fun requireContinuationPreferenceIntent(
        current: AndroidPlatformStateAuthority,
        expectedGeneration: Long,
        newSmartRouting: Boolean,
        applied: AndroidPlatformTunnelSessionMaterialization,
    ) {
        val preferences = current.preferences
            ?: fail("active reload requires initialized preferences")
        if (
            preferences.generation < expectedGeneration ||
            preferences.smartRouting != applied.descriptor.smartRouting ||
            newSmartRouting == preferences.smartRouting
        ) {
            fail("reload continuation lost or regressed its admitted smart-routing intent")
        }
    }

    private fun requireContinuationReplay(
        current: AndroidPlatformStateAuthority,
        commandRef: AndroidHostCommandRef,
        expectedGeneration: Long,
        newSmartRouting: Boolean,
    ) {
        val command = current.host.commands[commandRef.logicalID]
            ?.takeIf { it.ref == commandRef }
            ?: fail("reload continuation replay has no exact durable command")
        val preferences = current.preferences
            ?: fail("reload continuation replay lost its preferences")
        when (command.phase) {
            AndroidHostCommandPhase.Dispatched -> if (
                preferences.generation <= expectedGeneration ||
                preferences.smartRouting != newSmartRouting
            ) {
                fail("reload continuation replay differs from its dispatched preference stage")
            }
            AndroidHostCommandPhase.Settled -> Unit
            AndroidHostCommandPhase.Preparing,
            AndroidHostCommandPhase.WaitingExternal,
            -> fail("reload continuation replay did not reach its durable successor stage")
        }
    }

    private fun requireCoreRuntimeContinuationReplay(
        current: AndroidPlatformStateAuthority,
        commandRef: AndroidHostCommandRef,
    ) {
        val command = current.host.commands[commandRef.logicalID]
            ?.takeIf { it.ref == commandRef }
            ?: fail("Core runtime Reload continuation replay has no exact durable command")
        current.requirePreferences()
        if (
            !command.ref.operation.isCoreRuntimeReconcileOperation() ||
            command.phase !in setOf(
                AndroidHostCommandPhase.Dispatched,
                AndroidHostCommandPhase.Settled,
            )
        ) {
            fail("Core runtime Reload continuation replay changed its durable baseline")
        }
    }

    private fun requireCurrentApplied(
        current: AndroidPlatformStateAuthority,
        applied: AndroidPlatformTunnelSessionMaterialization,
    ) {
        val expectedSession = AndroidTunnelSession(
            phase = AndroidTunnelSessionPhase.Active,
            ref = applied.cursor.ref,
            revision = applied.cursor.revision,
            config = applied.config,
            configHash = applied.descriptor.sha256,
            profileID = applied.profileID,
            smartRouting = applied.descriptor.smartRouting,
            clashPort = applied.clashPort,
            updatedAt = applied.cursor.updatedUnixMs,
            runtimeApply = AndroidRuntimeApplyOutcome.applied(applied.descriptor.sourceStateVersion),
            configCoreStateVersion = applied.descriptor.sourceStateVersion,
        )
        val lifecycle = current.host.artifactLifecycle
        if (
            current.corruptTunnelSnapshot != null ||
            current.tunnelSession != expectedSession ||
            current.host.tunnelPhase != AndroidTunnelSessionPhase.Active ||
            lifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Stable ||
            lifecycle.durableCursor != applied.cursor ||
            lifecycle.applied != AndroidTunnelArtifactOwner(applied.cursor, applied.descriptor) ||
            lifecycle.cleanupOwners.isNotEmpty()
        ) {
            fail("reload does not bind the exact current applied owner")
        }
    }

    private fun requireExactNativeOwner(
        topology: AndroidPlatformNativeRuntimeTopologyObservation.ExactOwner,
        applied: AndroidPlatformTunnelSessionMaterialization,
    ) {
        val expected = AndroidTunnelArtifactOwner(applied.cursor, applied.descriptor)
        if (
            topology.owner != expected ||
            topology.fence.state.observedOwner != expected ||
            topology.fence.state.lifecycle !=
            AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady
        ) {
            fail("Core runtime continuation lacks its exact current native owner")
        }
    }

    private fun requireExactNoNativeOwner(
        topology: AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner,
    ) {
        if (
            topology.fence.state.observedOwner != null ||
            topology.fence.state.detail != null ||
            topology.fence.state.lifecycle !in setOf(
                AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
                AndroidPlatformNativeRuntimeDurableLifecycle.Attached,
                AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
            )
        ) {
            fail("Core runtime cold Start lacks exact native owner absence")
        }
    }

    private fun requirePreparationProof(
        proof: AndroidHostCommandEffectProof,
        applied: AndroidPlatformTunnelSessionMaterialization,
        desired: AndroidPlatformTunnelSessionMaterialization,
        newSmartRouting: Boolean,
    ) {
        if (
            proof.claim.kind != AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact ||
            proof.outcome != AndroidHostCommandEffectProofOutcome.Succeeded ||
            proof.claim.targetSession != applied.cursor ||
            proof.claim.appliedArtifact != applied.descriptor ||
            proof.desiredArtifact != desired.descriptor ||
            desired.descriptor.smartRouting != newSmartRouting
        ) {
            fail("reload continuation does not bind its exact preparation proof")
        }
    }

    private fun requireNativeProof(
        proof: AndroidHostCommandEffectProof,
        outcome: AndroidHostCommandEffectProofOutcome,
        applied: AndroidPlatformTunnelSessionMaterialization,
        desired: AndroidPlatformTunnelSessionMaterialization,
    ) {
        if (
            proof.claim.kind != AndroidHostCommandEffectKind.ReloadNativeTunnel ||
            proof.outcome != outcome ||
            proof.claim.targetSession != applied.cursor ||
            proof.claim.desiredSession != desired.cursor ||
            proof.claim.appliedArtifact != applied.descriptor ||
            proof.claim.desiredArtifact != desired.descriptor
        ) {
            fail("native Reload proof does not bind both exact owners")
        }
    }

    private fun requireRollbackProof(
        current: AndroidPlatformStateAuthority,
        proof: AndroidHostCommandEffectProof,
        outcome: AndroidHostCommandEffectProofOutcome,
        applied: AndroidPlatformTunnelSessionMaterialization,
        desired: AndroidPlatformTunnelSessionMaterialization,
    ) {
        val history = current.host.effectHistories[proof.claim.commandRef.logicalID]
            ?: fail("native Reload rollback history is absent")
        val rollbackIndex = history.indexOfFirst { it.effectID == proof.claim.effectID }
        val failedReload = history.getOrNull(rollbackIndex - 1)
            ?: fail("native Reload rollback has no exact failed predecessor")
        if (
            proof.claim.kind != AndroidHostCommandEffectKind.RollbackNativeTunnel ||
            proof.outcome != outcome ||
            proof.claim.targetSession != desired.cursor ||
            proof.claim.desiredSession != applied.cursor ||
            proof.claim.desiredArtifact != applied.descriptor ||
            proof.claim.appliedArtifact != applied.descriptor ||
            proof.claim.cleanupTarget != null ||
            failedReload.kind != AndroidHostCommandEffectKind.ReloadNativeTunnel ||
            failedReload.state != AndroidHostCommandEffectState.FailedTerminal ||
            failedReload.commandRef != proof.claim.commandRef ||
            failedReload.ordinal + 1 != proof.claim.ordinal ||
            failedReload.targetSession != applied.cursor ||
            failedReload.desiredSession != desired.cursor ||
            failedReload.appliedArtifact != applied.descriptor ||
            failedReload.desiredArtifact != desired.descriptor ||
            (outcome == AndroidHostCommandEffectProofOutcome.Succeeded &&
                proof.desiredArtifact != applied.descriptor)
        ) {
            fail("native Reload rollback proof does not bind its exact failed and restored owners")
        }
    }

    private fun requireRollbackCommand(
        command: AndroidHostCommandRecord,
        expectedRef: AndroidHostCommandRef,
        appliedCursor: AndroidTunnelSessionCursor,
    ) {
        requireReloadCommand(command, appliedCursor, AndroidHostCommandPhase.Dispatched)
        if (command.ref != expectedRef) {
            fail("native Reload rollback command fence belongs to another effect")
        }
    }

    private fun settleEvidenceOnly(
        aggregate: AndroidHostDurableAggregate,
        proof: AndroidHostCommandEffectProof,
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        val state = aggregate.effectHistories[proof.claim.commandRef.logicalID]
            .orEmpty()
            .singleOrNull { it.effectID == proof.claim.effectID }
            ?.state
            ?: fail("proof effect is absent from the Reload Authority")
        return if (state == AndroidHostCommandEffectState.Unknown) {
            AndroidHostDurableAggregatePolicy.resolveUnknownEffect(
                aggregate = aggregate,
                effectID = proof.claim.effectID,
                proof = proof,
                nowUnixMs = nowUnixMs,
            )
        } else {
            AndroidHostDurableAggregatePolicy.settleEffect(
                aggregate = aggregate,
                effectID = proof.claim.effectID,
                proof = proof,
                nowUnixMs = nowUnixMs,
            )
        }
    }

    private fun reservedStopBlocks(
        current: AndroidPlatformStateAuthority,
        claim: AndroidHostCommandEffectClaim,
    ): Boolean {
        val waiter = current.host.lifecycleOwnership.reservedStop ?: return false
        val owner = current.host.lifecycleOwnership.executionOwner
            ?: fail("Reserved Stop lost its Reload execution owner")
        if (
            waiter.blockingOwnerRef != claim.commandRef ||
            waiter.blockingEffectID != claim.effectID ||
            owner.command.ref != claim.commandRef
        ) {
            return false
        }
        return true
    }

    private fun rollbackPreferences(
        current: AndroidPlatformStateAuthority,
        applied: AndroidPlatformTunnelSessionMaterialization,
        desired: AndroidPlatformTunnelSessionMaterialization,
    ): AndroidPlatformPreferences {
        val preferences = current.requirePreferences()
        if (
            preferences.smartRouting != desired.descriptor.smartRouting ||
            applied.descriptor.smartRouting == desired.descriptor.smartRouting
        ) {
            fail("Reload rollback preference evidence is stale")
        }
        return AndroidPlatformPreferences(
            languageTag = preferences.languageTag,
            smartRouting = applied.descriptor.smartRouting,
            generation = nextPreferencesGeneration(preferences.generation),
            quickSettingsHintAcknowledged = preferences.quickSettingsHintAcknowledged,
        )
    }

    private fun requireReloadCommand(
        command: AndroidHostCommandRecord,
        appliedCursor: AndroidTunnelSessionCursor,
        phase: AndroidHostCommandPhase,
    ) {
        if (
            !command.ref.operation.isReloadOperation() ||
            command.phase != phase ||
            command.state != AndroidHostCommandState.Running ||
            command.targetSession != appliedCursor ||
            command.terminalUnixMs != null ||
            command.resultJSON != null ||
            command.error != null
        ) {
            fail("reload command is not the exact active tunnel reservation")
        }
    }

    private fun commit(
        current: AndroidPlatformStateAuthority,
        candidate: AndroidHostDurableCasCandidate,
        authority: AndroidPlatformStateAuthority,
        artifactWrites: List<AndroidPlatformArtifactContentWrite>,
        wakeEffectID: String?,
        nativeRuntimeTopologyFence: AndroidPlatformNativeRuntimeStableStateFence? = null,
    ): AndroidPlatformStateAuthorityTransition {
        if (!candidate.changed) fail("unchanged reload candidate cannot create a Store commit")
        if (
            candidate.expectedVersion != current.host.version ||
            candidate.expectedArtifactFence !=
            AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle)
        ) {
            fail("reload candidate does not bind the current Authority fence")
        }
        val transaction = AndroidPlatformStateAuthorityCommit(
            expectedHostStateVersion = candidate.expectedVersion,
            expectedArtifactFence = candidate.expectedArtifactFence,
            authority = authority,
            artifactWrites = artifactWrites,
            nativeRuntimeTopologyFence = nativeRuntimeTopologyFence,
        )
        val work = wakeEffectID?.let { effectID ->
            val effect = authority.host.effectHistories.values.flatten()
                .singleOrNull { it.effectID == effectID }
                ?: fail("reload post-commit effect is absent")
            AndroidPlatformStatePostCommitWorkTicket(
                committedHostStateVersion = authority.host.version,
                commandRef = effect.commandRef,
                effectID = effect.effectID,
                kind = effect.kind,
            )
        }
        return AndroidPlatformStateAuthorityTransition.Commit(transaction, work)
    }

    private fun AndroidPlatformStateAuthority.withHost(
        host: AndroidHostDurableAggregate,
    ) = AndroidPlatformStateAuthority(
        host = host,
        tunnelSession = tunnelSession,
        corruptTunnelSnapshot = corruptTunnelSnapshot,
        preferences = preferences,
        permissionRequests = permissionRequests,
        dedupeFloorUnixMs = host.dedupeFloorUnixMs,
    )

    private fun AndroidPlatformStateAuthority.join(
        host: AndroidHostDurableAggregate,
        projection: AndroidPlatformTunnelSessionProjection,
        preferences: AndroidPlatformPreferences,
    ): AndroidPlatformStateAuthority {
        if (projection.hostStateVersion != host.version) {
            fail("reload Host and session projection versions disagree")
        }
        return AndroidPlatformStateAuthority(
            host = host,
            tunnelSession = projection.tunnelSession,
            corruptTunnelSnapshot = projection.corruptTunnelSnapshot,
            preferences = preferences,
            permissionRequests = permissionRequests,
            dedupeFloorUnixMs = host.dedupeFloorUnixMs,
        )
    }

    private fun AndroidPlatformStateAuthority.tunnelProjection() =
        AndroidPlatformTunnelSessionProjection(
            hostStateVersion = host.version,
            tunnelSession = tunnelSession,
            corruptTunnelSnapshot = corruptTunnelSnapshot,
        )

    private fun AndroidPlatformStateAuthority.requirePreferences() = preferences
        ?: fail("reload Authority lost its preferences")

    private fun exactReplay(
        current: AndroidPlatformStateAuthority,
        expected: AndroidPlatformStateAuthority,
    ): AndroidPlatformStateAuthorityTransition.Replay {
        if (current != expected) fail("reload replay differs from its exact Authority outcome")
        return AndroidPlatformStateAuthorityTransition.Replay(current)
    }

    private fun nextPreferencesGeneration(generation: Long): Long {
        if (generation <= 0 || generation == Long.MAX_VALUE) {
            fail("reload preference generation cannot advance")
        }
        return generation + 1
    }

    private fun nextHostVersion(version: AndroidHostStateVersion): AndroidHostStateVersion {
        if (version.generation == Long.MAX_VALUE) fail("reload HostVersion cannot advance")
        return AndroidHostStateVersion(version.lineage, version.generation + 1)
    }

    private const val COVERED_WITHOUT_NATIVE_RESULT =
        "{\"covered_without_native_reload\":true}"

    private fun fail(message: String): Nothing =
        throw AndroidPlatformReloadAuthorityTransitionException(message)
}

internal class AndroidPlatformReloadAuthorityTransitionException(
    message: String,
) : IllegalStateException(message)

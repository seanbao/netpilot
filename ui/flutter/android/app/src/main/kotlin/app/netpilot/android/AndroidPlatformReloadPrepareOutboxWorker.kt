package app.netpilot.android

import java.nio.CharBuffer
import java.nio.charset.CodingErrorAction
import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.json.JSONObject

/** Platform-neutral Core projection boundary for an active tunnel preferences reload. */
internal fun interface AndroidPlatformReloadCoreArtifactPort {
    fun prepare(request: AndroidTunnelArtifactRequest): AndroidPreparedTunnelArtifact
}

/** Wake-only boundary used strictly after the complete Authority CAS is durable. */
internal fun interface AndroidPlatformReloadPostCommitScheduler {
    fun schedule(ticket: AndroidPlatformStatePostCommitWorkTicket)
}

internal sealed interface AndroidPlatformReloadPrepareWorkerResult {
    data class Committed(
        val authority: AndroidPlatformStateAuthority,
    ) : AndroidPlatformReloadPrepareWorkerResult

    data class TerminalRejected(
        val authority: AndroidPlatformStateAuthority,
    ) : AndroidPlatformReloadPrepareWorkerResult

    data class Replayed(
        val authority: AndroidPlatformStateAuthority,
        val rewokeReadySuccessor: Boolean,
    ) : AndroidPlatformReloadPrepareWorkerResult
}

internal class AndroidPlatformReloadPrepareWorkerException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

internal class AndroidPlatformReloadPrepareWorkerRetryableException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

/**
 * Executes an exact durable Claimed PrepareTunnelPreferencesArtifact capability.
 *
 * Core receives a pure, platform-neutral projection request only after the worker re-reads and
 * proves the complete active Authority owner. The returned bytes and provenance become durable in
 * the same CAS that advances preferences/session state and creates ReloadNativeTunnel. External
 * Core, secret, topology, and expiry-wake results stay outside the Repository writer owner; that
 * owner re-locates the exact claim and chooses the complete Authority transition. A successor wake
 * is never released before that CAS. Late execution of the retained claim re-wakes an exact Ready
 * successor without calling Core again.
 */
internal class AndroidPlatformReloadPrepareOutboxWorker(
    private val repository: AndroidPlatformStateRepository,
    private val coreArtifact: AndroidPlatformReloadCoreArtifactPort,
    private val scheduler: AndroidPlatformReloadPostCommitScheduler,
    private val nativeTopology: AndroidPlatformNativeRuntimeTopologyObservationPort,
    private val controllerSecret: AndroidMihomoControllerSecretPort,
    private val expiryWakeScheduler: AndroidPlatformDurableRecoveryWakeScheduler =
        AndroidPlatformNoOpDurableRecoveryWakeScheduler,
) {
    fun execute(
        claim: AndroidHostCommandEffectClaim,
        nowUnixMs: Long,
    ): AndroidPlatformReloadPrepareWorkerResult {
        if (
            nowUnixMs <= 0 ||
            claim.kind != AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact ||
            claim.ordinal != 1L ||
            !claim.commandRef.operation.isReloadOperation()
        ) {
            fail("Reload preparation worker input is not a first preferences preparation claim")
        }
        val current = repository.snapshotAuthority()
        val located = locate(current, claim)
        if (located.effect.state != AndroidHostCommandEffectState.Claimed) {
            return replayCommittedStage(located, claim)
        }
        requireExactClaimedContext(located, claim, nowUnixMs)

        val payload = try {
            parsePayload(located.command)
        } catch (rejected: AndroidPlatformReloadPayloadException) {
            return rejectTerminal(
                claim = claim,
                rawDetail = rejected.message ?: "Reload payload is invalid",
                code = AndroidHostCommandErrorCode.InvalidArgument,
                witness = PAYLOAD_REJECTION_WITNESS,
                nowUnixMs = nowUnixMs,
            )
        }
        val applied = requireCurrentApplied(located, claim)
        requirePreferenceIntent(located.authority, applied, payload)
        val request = AndroidTunnelArtifactRequest(
            profileID = payload.profileID(applied),
            minimumStateVersion = payload.minimumStateVersion(applied),
            smartRouting = payload.smartRouting(applied),
            clashPort = applied.clashPort,
            controllerSecret = if (applied.clashPort > 0) {
                controllerSecret.secretFor(applied.cursor.ref)
            } else {
                ""
            },
        )
        val prepared = try {
            coreArtifact.prepare(request)
        } catch (rejected: AndroidTunnelArtifactRejectedException) {
            return rejectTerminal(
                claim = claim,
                rawDetail = rejected.message ?: "Core rejected Reload artifact preparation",
                code = AndroidHostCommandErrorCode.FailedPrecondition,
                witness = CORE_REJECTION_WITNESS,
                nowUnixMs = nowUnixMs,
            )
        } catch (retryable: AndroidTunnelArtifactRetryableException) {
            throw retryable
        } catch (failure: Throwable) {
            throw retryable("Core Reload artifact preparation is unavailable", failure)
        }
        val desired = try {
            materialize(
                prepared = prepared,
                request = request,
                command = located.command,
                effect = located.effect,
                applied = applied,
            )
        } catch (terminal: AndroidPlatformReloadTerminalPreparationException) {
            return rejectTerminal(
                claim = claim,
                rawDetail = terminal.message ?: "Core Reload artifact proof is invalid",
                code = AndroidHostCommandErrorCode.FailedPrecondition,
                witness = CORE_REJECTION_WITNESS,
                nowUnixMs = nowUnixMs,
            )
        }

        val nativeObservation = when (payload) {
            is ReloadPayload.CoreRuntime -> observeExactNativeTopology(applied)
            is ReloadPayload.Preferences -> null
        }
        val routedDesired = routeDesired(
            payload = payload,
            desired = desired,
            command = located.command,
            applied = applied,
            nativeObservation = nativeObservation,
            nowUnixMs = nowUnixMs,
        )
        armDecisionCacheExpiry(prepared, routedDesired)
        val appliedTransition = applyPreparedReload(
            claim = claim,
            payload = payload,
            request = request,
            prepared = prepared,
            frozenDesired = desired,
            frozenRoutedDesired = routedDesired,
            nativeObservation = nativeObservation,
            nowUnixMs = nowUnixMs,
        )
        if (!appliedTransition.committed) {
            return replayCommittedStage(locate(appliedTransition.authority, claim), claim)
        }
        val ticket = appliedTransition.postCommitWork
        if (ticket != null) {
            scheduler.schedule(ticket)
        } else {
            requireCoveredWithoutNativeReload(
                locate(appliedTransition.authority, claim),
                claim,
            )
        }
        return AndroidPlatformReloadPrepareWorkerResult.Committed(appliedTransition.authority)
    }

    private fun applyPreparedReload(
        claim: AndroidHostCommandEffectClaim,
        payload: ReloadPayload,
        request: AndroidTunnelArtifactRequest,
        prepared: AndroidPreparedTunnelArtifact,
        frozenDesired: AndroidPlatformTunnelSessionMaterialization,
        frozenRoutedDesired: AndroidPlatformTunnelSessionMaterialization,
        nativeObservation: AndroidPlatformNativeRuntimeTopologyObservation?,
        nowUnixMs: Long,
    ): AndroidPlatformStateAppliedAuthorityTransition {
        return applyClaimTransition(
            claim = claim,
            nowUnixMs = nowUnixMs,
        ) { current, located ->
            val applied = requireCurrentApplied(located, claim)
            requirePreferenceIntent(current, applied, payload)
            val desired = materialize(
                prepared = prepared,
                request = request,
                command = located.command,
                effect = located.effect,
                applied = applied,
            )
            val routedDesired = routeDesired(
                payload = payload,
                desired = desired,
                command = located.command,
                applied = applied,
                nativeObservation = nativeObservation,
                nowUnixMs = nowUnixMs,
            )
            if (desired != frozenDesired || routedDesired != frozenRoutedDesired) {
                fail("Reload preparation frozen artifact no longer binds its exact claim")
            }
            val proof = AndroidHostCommandEffectProof(
                proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                    claim,
                    AndroidHostCommandEffectProofOutcome.Succeeded,
                ),
                claim = claim,
                outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
                observedUnixMs = nowUnixMs,
                desiredArtifact = desired.descriptor,
                externalWitnessID = CORE_SUCCESS_WITNESS,
            )
            val successorEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(
                claim.commandRef,
                claim.ordinal + 1,
            )
            when {
                isCoveredWithoutNativeReload(
                    payload,
                    routedDesired,
                    applied,
                    nativeObservation,
                ) -> AndroidPlatformReloadAuthorityTransitionPolicy
                    .completeCoveredCoreRuntimeSnapshot(
                        current = current,
                        prepareProof = proof,
                        targetCoreStateVersion =
                        (payload as ReloadPayload.CoreRuntime).targetCoreStateVersion,
                        applied = applied,
                        desired = routedDesired,
                        nativeTopology = nativeObservation
                            as AndroidPlatformNativeRuntimeTopologyObservation.ExactOwner,
                        nowUnixMs = nowUnixMs,
                    )
                payload is ReloadPayload.Preferences ->
                    AndroidPlatformReloadAuthorityTransitionPolicy.continuePreparedReload(
                        current = current,
                        prepareProof = proof,
                        expectedPreferencesGeneration = payload.expectedPreferencesGeneration,
                        newSmartRouting = payload.newSmartRouting,
                        applied = applied,
                        desired = routedDesired,
                        reloadEffectID = successorEffectID,
                        nowUnixMs = nowUnixMs,
                    )
                payload is ReloadPayload.CoreRuntime &&
                    payload.snapshot &&
                    nativeObservation is
                    AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner ->
                    AndroidPlatformReloadAuthorityTransitionPolicy
                        .continuePreparedCoreRuntimeStart(
                            current = current,
                            prepareProof = proof,
                            targetCoreStateVersion = payload.targetCoreStateVersion,
                            applied = applied,
                            desired = routedDesired,
                            startEffectID = successorEffectID,
                            nativeTopology = nativeObservation,
                            nowUnixMs = nowUnixMs,
                        )
                payload is ReloadPayload.CoreRuntime &&
                    nativeObservation is
                    AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner ->
                    throw retryable(
                        "native runtime has no current owner; Core mutation cannot cold Start",
                    )
                payload is ReloadPayload.CoreRuntime ->
                    AndroidPlatformReloadAuthorityTransitionPolicy
                        .continuePreparedCoreRuntimeReload(
                            current = current,
                            prepareProof = proof,
                            targetCoreStateVersion = payload.targetCoreStateVersion,
                            applied = applied,
                            desired = routedDesired,
                            reloadEffectID = successorEffectID,
                            nativeTopology = requireNotNull(nativeObservation)
                                as AndroidPlatformNativeRuntimeTopologyObservation.ExactOwner,
                            nowUnixMs = nowUnixMs,
                        )
                else -> fail("Reload payload dispatch is not exhaustive")
            }
        }
    }

    private fun routeDesired(
        payload: ReloadPayload,
        desired: AndroidPlatformTunnelSessionMaterialization,
        command: AndroidHostCommandRecord,
        applied: AndroidPlatformTunnelSessionMaterialization,
        nativeObservation: AndroidPlatformNativeRuntimeTopologyObservation?,
        nowUnixMs: Long,
    ): AndroidPlatformTunnelSessionMaterialization = when {
        payload is ReloadPayload.CoreRuntime &&
            payload.snapshot &&
            nativeObservation is AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner ->
            desired.copy(
                cursor = AndroidPlatformHostCommandIdentityPolicy
                    .coreSnapshotRecoveryDesiredCursor(
                        command.ref,
                        applied.cursor,
                        nowUnixMs,
                    ),
            )
        else -> desired
    }

    private fun isCoveredWithoutNativeReload(
        payload: ReloadPayload,
        desired: AndroidPlatformTunnelSessionMaterialization,
        applied: AndroidPlatformTunnelSessionMaterialization,
        nativeObservation: AndroidPlatformNativeRuntimeTopologyObservation?,
    ): Boolean =
        payload is ReloadPayload.CoreRuntime &&
            payload.snapshot &&
            nativeObservation is AndroidPlatformNativeRuntimeTopologyObservation.ExactOwner &&
            desired.config == applied.config &&
            desired.descriptor.content == applied.descriptor.content

    private fun requireCoveredWithoutNativeReload(
        located: Located,
        claim: AndroidHostCommandEffectClaim,
    ) {
        val proof = located.effect.lastProof
        if (
            located.effect.state != AndroidHostCommandEffectState.Succeeded ||
            !located.effect.matchesClaimBase(claim) ||
            proof?.proofID != AndroidPlatformHostCommandIdentityPolicy.proofID(
                claim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
            ) ||
            proof.outcome != AndroidHostCommandEffectProofOutcome.Succeeded ||
            located.command.ref.operation !=
            AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot ||
            located.command.state != AndroidHostCommandState.Committed ||
            located.command.phase != AndroidHostCommandPhase.Settled ||
            located.command.resultJSON != COVERED_WITHOUT_NATIVE_RESULT ||
            located.history.size != 1
        ) {
            fail("Reload preparation commit omitted its native successor wake")
        }
    }

    /**
     * A durable applied descriptor is historical metadata, not current-process native ownership.
     * Core-runtime continuation may consume only one complete live topology observation that names
     * the exact applied owner. Owner absence is intentionally retryable until the dedicated cold
     * Start continuation is admitted; it must never fall through to Reload or same-byte coverage.
     */
    private fun observeExactNativeTopology(
        applied: AndroidPlatformTunnelSessionMaterialization,
    ): AndroidPlatformNativeRuntimeTopologyObservation {
        val observation = try {
            nativeTopology.observe()
        } catch (failure: Throwable) {
            throw retryable("native topology observation is unavailable", failure)
        }
        val expected = AndroidTunnelArtifactOwner(applied.cursor, applied.descriptor)
        return when (observation) {
            is AndroidPlatformNativeRuntimeTopologyObservation.ExactOwner -> {
                if (observation.owner != expected) {
                    throw retryable("native topology belongs to another exact owner")
                }
                observation
            }
            is AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner -> observation
            is AndroidPlatformNativeRuntimeTopologyObservation.Unknown ->
                throw retryable("native topology remains unknown: ${observation.detail}")
        }
    }

    private fun replayCommittedStage(
        located: Located,
        claim: AndroidHostCommandEffectClaim,
    ): AndroidPlatformReloadPrepareWorkerResult {
        val effect = located.effect
        val outcome = when (effect.state) {
            AndroidHostCommandEffectState.Succeeded ->
                AndroidHostCommandEffectProofOutcome.Succeeded
            AndroidHostCommandEffectState.FailedTerminal ->
                AndroidHostCommandEffectProofOutcome.FailedTerminal
            AndroidHostCommandEffectState.Ready,
            AndroidHostCommandEffectState.Claimed,
            AndroidHostCommandEffectState.Unknown,
            AndroidHostCommandEffectState.Cancelled,
            -> fail("Reload preparation claim is no longer an exact executable or settled stage")
        }
        val proof = effect.lastProof
        if (
            !effect.matchesClaimBase(claim) ||
            proof?.proofID != AndroidPlatformHostCommandIdentityPolicy.proofID(claim, outcome) ||
            proof.outcome != outcome
        ) {
            fail("Reload preparation late replay does not bind its exact durable proof")
        }
        if (outcome == AndroidHostCommandEffectProofOutcome.FailedTerminal) {
            if (
                located.command.state != AndroidHostCommandState.RejectedTerminal ||
                located.command.phase != AndroidHostCommandPhase.Settled ||
                located.history.size != 1
            ) {
                fail("terminal Reload preparation replay did not close its exact command")
            }
            return AndroidPlatformReloadPrepareWorkerResult.TerminalRejected(located.authority)
        }
        if (
            located.command.ref.operation == AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot &&
            located.command.state == AndroidHostCommandState.Committed &&
            located.command.phase == AndroidHostCommandPhase.Settled &&
            located.command.resultJSON == COVERED_WITHOUT_NATIVE_RESULT &&
            located.history.size == 1
        ) {
            return AndroidPlatformReloadPrepareWorkerResult.Replayed(
                authority = located.authority,
                rewokeReadySuccessor = false,
            )
        }
        val successor = located.requireSuccessor(proof.desiredArtifact)
        val ready = successor.state == AndroidHostCommandEffectState.Ready
        if (ready) scheduler.schedule(successor.ticket(located.authority.host.version))
        return AndroidPlatformReloadPrepareWorkerResult.Replayed(
            authority = located.authority,
            rewokeReadySuccessor = ready,
        )
    }

    private fun rejectTerminal(
        claim: AndroidHostCommandEffectClaim,
        rawDetail: String,
        code: AndroidHostCommandErrorCode,
        witness: String,
        nowUnixMs: Long,
    ): AndroidPlatformReloadPrepareWorkerResult {
        val detail = canonicalDetail(rawDetail)
        val proof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                claim,
                AndroidHostCommandEffectProofOutcome.FailedTerminal,
            ),
            claim = claim,
            outcome = AndroidHostCommandEffectProofOutcome.FailedTerminal,
            observedUnixMs = nowUnixMs,
            externalWitnessID = witness,
            detail = detail,
        )
        val applied = applyClaimTransition(
            claim = claim,
            nowUnixMs = nowUnixMs,
        ) { current, located ->
            AndroidPlatformReloadAuthorityTransitionPolicy.rejectPreparation(
                current = current,
                prepareProof = proof,
                applied = requireCurrentApplied(located, claim),
                commandFence = located.command,
                error = AndroidHostCommandError(code, detail, retryable = false),
                nowUnixMs = nowUnixMs,
            )
        }
        if (!applied.committed) {
            return replayCommittedStage(locate(applied.authority, claim), claim)
        }
        return AndroidPlatformReloadPrepareWorkerResult.TerminalRejected(applied.authority)
    }

    /** Re-locates the frozen claim and runs only a storage-neutral policy under the writer owner. */
    private fun applyClaimTransition(
        claim: AndroidHostCommandEffectClaim,
        nowUnixMs: Long,
        planner: (
            AndroidPlatformStateAuthority,
            Located,
        ) -> AndroidPlatformStateAuthorityTransition,
    ): AndroidPlatformStateAppliedAuthorityTransition {
        return repository.applyAuthorityTransition { current ->
            val located = locate(current, claim)
            if (located.effect.state != AndroidHostCommandEffectState.Claimed) {
                AndroidPlatformStateAuthorityTransition.Replay(current)
            } else {
                requireExactClaimedContext(located, claim, nowUnixMs)
                planner(current, located)
            }
        }
    }

    private fun locate(
        authority: AndroidPlatformStateAuthority,
        claim: AndroidHostCommandEffectClaim,
    ): Located {
        val command = authority.host.commands[claim.commandRef.logicalID]
            ?.takeIf { it.ref == claim.commandRef }
            ?: fail("Reload preparation claim command is absent or stale")
        val history = authority.host.effectHistories[claim.commandRef.logicalID]
            ?: fail("Reload preparation claim history is absent")
        val index = history.indexOfFirst { it.effectID == claim.effectID }
        if (index < 0) fail("Reload preparation claimed effect is absent")
        return Located(authority, command, history, index, history[index])
    }

    private fun requireExactClaimedContext(
        located: Located,
        claim: AndroidHostCommandEffectClaim,
        nowUnixMs: Long,
    ) {
        val effect = located.effect
        val command = located.command
        if (
            !effect.matchesClaim(claim) ||
            effect.kind != AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact ||
            effect.ordinal != 1L ||
            effect.desiredSession != null ||
            effect.desiredArtifact != null ||
            effect.cleanupTarget != null ||
            !command.ref.operation.isReloadOperation() ||
            command.phase != AndroidHostCommandPhase.Preparing ||
            command.state != AndroidHostCommandState.Running ||
            command.targetSession != claim.targetSession ||
            located.authority.host.lifecycleOwnership.executionOwner?.command != command ||
            located.authority.host.lifecycleOwnership.reservedStop != null ||
            nowUnixMs < effect.updatedUnixMs ||
            nowUnixMs >= claim.leaseUntilUnixMs
        ) {
            fail("Reload preparation claim is stale, expired, or not the exact durable owner")
        }
    }

    private fun parsePayload(command: AndroidHostCommandRecord): ReloadPayload {
        if (command.ref.operation == AndroidHostCommandOperation.ReconcileCoreRuntimeMutation) {
            return try {
                AndroidCoreRuntimeReloadPayloadCodec.decode(command).let { value ->
                    ReloadPayload.CoreRuntime(
                        profileIDValue = value.profileID,
                        targetCoreStateVersion = value.targetCoreStateVersion,
                        snapshot = false,
                    )
                }
            } catch (failure: AndroidCoreRuntimeReloadPayloadException) {
                throw AndroidPlatformReloadPayloadException(
                    failure.message ?: "Core runtime reload payload is invalid",
                    failure,
                )
            }
        }
        if (command.ref.operation == AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot) {
            return try {
                AndroidCoreRuntimeSnapshotReloadPayloadCodec.decode(command).let { value ->
                    ReloadPayload.CoreRuntime(
                        profileIDValue = value.evidence.profileID,
                        targetCoreStateVersion = value.evidence.targetCoreStateVersion,
                        snapshot = true,
                    )
                }
            } catch (failure: AndroidCoreRuntimeSnapshotPayloadException) {
                throw AndroidPlatformReloadPayloadException(
                    failure.message ?: "Core runtime snapshot reload payload is invalid",
                    failure,
                )
            }
        }
        val bytes = command.canonicalPayload.toByteArray(StandardCharsets.UTF_8)
        if ("sha256:${sha256(bytes)}" != command.ref.payloadFingerprint) {
            throw AndroidPlatformReloadPayloadException("Reload payload fingerprint is stale")
        }
        val source = try {
            JSONObject(command.canonicalPayload)
        } catch (failure: Throwable) {
            throw AndroidPlatformReloadPayloadException(
                "Reload payload is not a JSON object",
                failure,
            )
        }
        val keys = buildSet { source.keys().forEach(::add) }
        if (keys != PAYLOAD_FIELDS) {
            throw AndroidPlatformReloadPayloadException(
                "Reload payload is not the complete canonical preferences request",
            )
        }
        val expected = strictNonNegativeLong(source.opt(EXPECTED_PREFERENCES_GENERATION))
            ?: throw AndroidPlatformReloadPayloadException(
                "Reload expected preferences generation is invalid",
            )
        val smartRouting = source.opt(SMART_ROUTING) as? Boolean
            ?: throw AndroidPlatformReloadPayloadException(
                "Reload smart_routing must be a boolean",
            )
        return ReloadPayload.Preferences(expected, smartRouting)
    }

    private fun requireCurrentApplied(
        located: Located,
        claim: AndroidHostCommandEffectClaim,
    ): AndroidPlatformTunnelSessionMaterialization {
        val authority = located.authority
        val session = authority.tunnelSession
            ?: fail("Reload preparation lost its active tunnel session")
        val lifecycle = authority.host.artifactLifecycle
        val owner = lifecycle.applied
            ?: fail("Reload preparation lost its applied artifact owner")
        val config = session.config ?: fail("Reload preparation active config is absent")
        val profileID = session.profileID ?: fail("Reload preparation active profile is absent")
        val clashPort = session.clashPort ?: fail("Reload preparation active port is absent")
        val claimedApplied = claim.appliedArtifact
            ?: fail("Reload preparation claim omitted its applied artifact")
        val cursor = session.cursor()
        if (
            authority.corruptTunnelSnapshot != null ||
            authority.host.tunnelPhase != AndroidTunnelSessionPhase.Active ||
            session.phase != AndroidTunnelSessionPhase.Active ||
            cursor != claim.targetSession ||
            cursor != located.command.targetSession ||
            owner.sessionCursor != cursor ||
            owner.artifact != claimedApplied ||
            lifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Stable ||
            lifecycle.durableCursor != cursor ||
            lifecycle.desired != null ||
            lifecycle.prepared != null ||
            lifecycle.rollback != null ||
            lifecycle.cleanupOwners.isNotEmpty() ||
            session.configHash != owner.artifact.sha256 ||
            session.smartRouting != owner.artifact.smartRouting ||
            session.configCoreStateVersion != owner.artifact.sourceStateVersion ||
            session.runtimeApply != AndroidRuntimeApplyOutcome.applied(owner.artifact.sourceStateVersion)
        ) {
            fail("Reload preparation does not bind the exact current applied owner")
        }
        return try {
            AndroidPlatformTunnelSessionMaterialization(
                cursor = cursor,
                descriptor = owner.artifact,
                config = config,
                profileID = profileID,
                clashPort = clashPort,
            )
        } catch (failure: IllegalStateException) {
            throw AndroidPlatformReloadPrepareWorkerException(
                "Reload preparation applied materialization is invalid",
                failure,
            )
        }
    }

    private fun requirePreferenceIntent(
        authority: AndroidPlatformStateAuthority,
        applied: AndroidPlatformTunnelSessionMaterialization,
        payload: ReloadPayload,
    ) {
        val preferences = authority.preferences
            ?: fail("Reload preparation lost its durable preferences")
        when (payload) {
            is ReloadPayload.Preferences -> if (
                preferences.generation < payload.expectedPreferencesGeneration ||
                preferences.smartRouting != applied.descriptor.smartRouting ||
                payload.newSmartRouting == preferences.smartRouting
            ) {
                fail("Reload preparation preference intent is stale or already applied")
            }
            is ReloadPayload.CoreRuntime -> if (
                payload.profileIDValue != applied.profileID ||
                payload.targetCoreStateVersion.sameLineage(
                    applied.descriptor.sourceStateVersion,
                ).not() ||
                payload.targetCoreStateVersion.generation <=
                applied.descriptor.sourceStateVersion.generation
            ) {
                fail("Core runtime Reload target is stale or belongs to another active owner")
            }
        }
    }

    private fun materialize(
        prepared: AndroidPreparedTunnelArtifact,
        request: AndroidTunnelArtifactRequest,
        command: AndroidHostCommandRecord,
        effect: AndroidHostCommandEffect,
        applied: AndroidPlatformTunnelSessionMaterialization,
    ): AndroidPlatformTunnelSessionMaterialization {
        if (
            prepared.profileID != request.profileID ||
            !prepared.sourceStateVersion.covers(
                requireNotNull(request.minimumStateVersion),
            )
        ) {
            throw AndroidPlatformReloadTerminalPreparationException(
                "Core Reload artifact does not bind its requested profile and StateVersion",
            )
        }
        val bytes = strictUtf8(prepared.config)
        val hash = sha256(bytes)
        if (
            prepared.config.isBlank() ||
            bytes.isEmpty() ||
            prepared.configHash != hash
        ) {
            throw AndroidPlatformReloadTerminalPreparationException(
                "Core Reload artifact bytes do not match their proof hash",
            )
        }
        val descriptor = try {
            AndroidTunnelArtifactDescriptor(
                AndroidTunnelArtifactContentIdentity(hash, bytes.size.toLong()),
                AndroidTunnelArtifactProvenance(
                    prepared.sourceStateVersion,
					prepared.effectiveSmartRouting ?: request.smartRouting,
                ),
            )
        } catch (failure: IllegalArgumentException) {
            throw AndroidPlatformReloadTerminalPreparationException(
                "Core Reload artifact descriptor is invalid",
                failure,
            )
        }
        val cursor = try {
            AndroidPlatformHostCommandIdentityPolicy.reloadDesiredCursor(
                command.ref,
                applied.cursor,
                effect.updatedUnixMs,
            )
        } catch (failure: IllegalArgumentException) {
            throw AndroidPlatformReloadTerminalPreparationException(
                "Reload successor cursor cannot be derived",
                failure,
            )
        }
        return try {
            AndroidPlatformTunnelSessionMaterialization(
                cursor = cursor,
                descriptor = descriptor,
                config = prepared.config,
                profileID = request.profileID,
                clashPort = request.clashPort,
            )
        } catch (failure: IllegalStateException) {
            throw AndroidPlatformReloadTerminalPreparationException(
                "Core Reload materialization is invalid",
                failure,
            )
        }
    }

    private fun strictUtf8(value: String): ByteArray = try {
        StandardCharsets.UTF_8.newEncoder()
            .onMalformedInput(CodingErrorAction.REPORT)
            .onUnmappableCharacter(CodingErrorAction.REPORT)
            .encode(CharBuffer.wrap(value))
        value.toByteArray(StandardCharsets.UTF_8)
    } catch (failure: Throwable) {
        throw AndroidPlatformReloadTerminalPreparationException(
            "Core Reload artifact is not canonical UTF-8",
            failure,
        )
    }

    private fun strictNonNegativeLong(value: Any?): Long? = when (value) {
        is Byte -> value.toLong()
        is Short -> value.toLong()
        is Int -> value.toLong()
        is Long -> value
        else -> null
    }?.takeIf { it >= 0 }

    private fun AndroidHostCommandEffect.matchesClaim(
        claim: AndroidHostCommandEffectClaim,
    ): Boolean =
        state == AndroidHostCommandEffectState.Claimed &&
            matchesClaimBase(claim) &&
            desiredArtifact == claim.desiredArtifact

    private fun AndroidHostCommandEffect.matchesClaimBase(
        claim: AndroidHostCommandEffectClaim,
    ): Boolean =
        effectID == claim.effectID &&
            ordinal == claim.ordinal &&
            commandRef == claim.commandRef &&
            kind == claim.kind &&
            attempt == claim.attempt &&
            leaseOwner == claim.leaseOwner &&
            leaseUntilUnixMs == claim.leaseUntilUnixMs &&
            targetSession == claim.targetSession &&
            desiredSession == claim.desiredSession &&
            appliedArtifact == claim.appliedArtifact &&
            cleanupTarget == claim.cleanupTarget

    private fun Located.requireSuccessor(
        preparedArtifact: AndroidHostCommandEffectArtifact?,
    ): AndroidHostCommandEffect {
        val successor = history.getOrNull(index + 1)
            ?: fail("successful Reload preparation has no durable native successor")
        val expectedID = AndroidPlatformHostCommandIdentityPolicy.effectID(
            command.ref,
            effect.ordinal + 1,
        )
        val successorShape = when (successor.kind) {
            AndroidHostCommandEffectKind.ReloadNativeTunnel ->
                successor.targetSession == effect.targetSession &&
                    successor.appliedArtifact == effect.appliedArtifact
            AndroidHostCommandEffectKind.StartNativeTunnel ->
                command.ref.operation ==
                    AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot &&
                    successor.targetSession == null &&
                    successor.appliedArtifact == null
            else -> false
        }
        if (
            successor.effectID != expectedID ||
            successor.ordinal != effect.ordinal + 1 ||
            successor.commandRef != command.ref ||
            !successorShape ||
            successor.desiredArtifact != preparedArtifact ||
            successor.desiredSession == null ||
            successor.cleanupTarget != null
        ) {
            fail("Reload preparation durable successor identity is invalid")
        }
        return successor
    }

    private fun AndroidHostCommandEffect.ticket(
        version: AndroidHostStateVersion,
    ) = AndroidPlatformStatePostCommitWorkTicket(
        committedHostStateVersion = version,
        commandRef = commandRef,
        effectID = effectID,
        kind = kind,
    )

    private fun AndroidTunnelSession.cursor() =
        AndroidTunnelSessionCursor(ref, revision, updatedAt)

    private fun canonicalDetail(value: String): String =
        AndroidRuntimeApplyOutcome.sanitizeError(value).ifBlank {
            "Reload artifact preparation failed"
        }

    private fun armDecisionCacheExpiry(
        prepared: AndroidPreparedTunnelArtifact,
        desired: AndroidPlatformTunnelSessionMaterialization,
    ) {
        val validUntil = prepared.validUntilUnixSeconds
        if (validUntil == 0L) return
        if (validUntil < 0 || validUntil > Long.MAX_VALUE / 1_000L) {
            throw retryable("Core Reload artifact expiry deadline is invalid")
        }
        try {
            expiryWakeScheduler.armDecisionCacheExpiry(
                AndroidPlatformDecisionCacheExpiryWakeArmRequest(
                    profileID = desired.profileID,
                    sourceStateVersion = desired.descriptor.sourceStateVersion,
                    provenance = AndroidPlatformDecisionCacheExpiryWakeProvenance.Session(
                        desired.cursor,
                    ),
                    deadlineUnixMs = validUntil * 1_000L,
                ),
            )
        } catch (failure: Throwable) {
            throw retryable("Reload decision-cache expiry wake is unavailable", failure)
        }
    }

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .toLowercaseHex()

    private fun retryable(
        message: String,
        cause: Throwable? = null,
    ) = AndroidPlatformReloadPrepareWorkerRetryableException(message, cause)

    private fun fail(message: String): Nothing =
        throw AndroidPlatformReloadPrepareWorkerException(message)

    private data class Located(
        val authority: AndroidPlatformStateAuthority,
        val command: AndroidHostCommandRecord,
        val history: List<AndroidHostCommandEffect>,
        val index: Int,
        val effect: AndroidHostCommandEffect,
    )

    private sealed interface ReloadPayload {
        fun profileID(applied: AndroidPlatformTunnelSessionMaterialization): String
        fun minimumStateVersion(applied: AndroidPlatformTunnelSessionMaterialization): AndroidCoreStateVersion
        fun smartRouting(applied: AndroidPlatformTunnelSessionMaterialization): Boolean

        data class Preferences(
            val expectedPreferencesGeneration: Long,
            val newSmartRouting: Boolean,
        ) : ReloadPayload {
            override fun profileID(applied: AndroidPlatformTunnelSessionMaterialization) = applied.profileID
            override fun minimumStateVersion(applied: AndroidPlatformTunnelSessionMaterialization) =
                applied.descriptor.sourceStateVersion
            override fun smartRouting(applied: AndroidPlatformTunnelSessionMaterialization) = newSmartRouting
        }

        data class CoreRuntime(
            val profileIDValue: String,
            val targetCoreStateVersion: AndroidCoreStateVersion,
            val snapshot: Boolean,
        ) : ReloadPayload {
            override fun profileID(applied: AndroidPlatformTunnelSessionMaterialization) = profileIDValue
            override fun minimumStateVersion(applied: AndroidPlatformTunnelSessionMaterialization) =
                targetCoreStateVersion
            override fun smartRouting(applied: AndroidPlatformTunnelSessionMaterialization) =
                applied.descriptor.smartRouting
        }
    }

    private class AndroidPlatformReloadPayloadException(
        message: String,
        cause: Throwable? = null,
    ) : IllegalArgumentException(message, cause)

    private class AndroidPlatformReloadTerminalPreparationException(
        message: String,
        cause: Throwable? = null,
    ) : IllegalStateException(message, cause)

    private companion object {
        const val EXPECTED_HOST_STATE_VERSION = "expected_host_state_version"
        const val EXPECTED_PREFERENCES_GENERATION = "expected_preferences_generation"
        const val EXPECTED_TUNNEL = "expected_tunnel"
        const val SMART_ROUTING = "smart_routing"
        const val CORE_SUCCESS_WITNESS = "core:reload-artifact"
        const val CORE_REJECTION_WITNESS = "core:reload-artifact-rejected"
        const val PAYLOAD_REJECTION_WITNESS = "host:reload-payload-rejected"
        const val COVERED_WITHOUT_NATIVE_RESULT =
            "{\"covered_without_native_reload\":true}"
        val PAYLOAD_FIELDS = setOf(
            EXPECTED_HOST_STATE_VERSION,
            EXPECTED_PREFERENCES_GENERATION,
            EXPECTED_TUNNEL,
            SMART_ROUTING,
        )
    }
}

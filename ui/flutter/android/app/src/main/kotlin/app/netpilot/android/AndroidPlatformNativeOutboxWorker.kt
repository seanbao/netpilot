package app.netpilot.android

import java.nio.ByteBuffer
import java.nio.charset.CodingErrorAction
import java.nio.charset.StandardCharsets

/** Immutable, content-addressed bytes released to the native execution boundary. */
internal class AndroidPlatformNativeArtifact(
    val descriptor: AndroidTunnelArtifactDescriptor,
    bytes: ByteArray,
) {
    private val ownedBytes = bytes.copyOf()

    init {
        if (
            ownedBytes.size.toLong() != descriptor.sizeBytes ||
            AndroidPlatformStateAuthorityPolicy.sha256(ownedBytes) != descriptor.sha256
        ) {
            throw AndroidPlatformNativeOutboxException(
                "native artifact bytes do not match their exact content identity",
            )
        }
    }

    fun bytes(): ByteArray = ownedBytes.copyOf()

    override fun equals(other: Any?): Boolean =
        other is AndroidPlatformNativeArtifact &&
            descriptor == other.descriptor &&
            ownedBytes.contentEquals(other.ownedBytes)

    override fun hashCode(): Int = 31 * descriptor.hashCode() + ownedBytes.contentHashCode()
}

/** Immutable work released to a platform-specific native tunnel adapter. */
internal sealed interface AndroidPlatformNativeEffectRequest {
    val claim: AndroidHostCommandEffectClaim

    data class Start(
        override val claim: AndroidHostCommandEffectClaim,
        val desiredSession: AndroidTunnelSessionCursor,
        val desiredArtifact: AndroidPlatformNativeArtifact,
        val profileID: String,
        val clashPort: Int,
        val appliedSourceReceipt: AndroidAppliedArtifactSourceReceipt? = null,
    ) : AndroidPlatformNativeEffectRequest

    data class Reload(
        override val claim: AndroidHostCommandEffectClaim,
        val appliedSession: AndroidTunnelSessionCursor,
        val appliedArtifact: AndroidPlatformNativeArtifact,
        val desiredSession: AndroidTunnelSessionCursor,
        val desiredArtifact: AndroidPlatformNativeArtifact,
        val profileID: String,
        val clashPort: Int,
        val recoveryAuthorization: AndroidPlatformNativeRuntimeRecoveryAuthorization? = null,
        val verifiedRecovery: AndroidPlatformNativeRuntimeVerifiedRecovery? = null,
        val appliedSourceReceipt: AndroidAppliedArtifactSourceReceipt? = null,
    ) : AndroidPlatformNativeEffectRequest

    data class Rollback(
        override val claim: AndroidHostCommandEffectClaim,
        val failedSession: AndroidTunnelSessionCursor,
        val failedArtifact: AndroidPlatformNativeArtifact,
        val restoredSession: AndroidTunnelSessionCursor,
        val restoredArtifact: AndroidPlatformNativeArtifact,
        val profileID: String,
        val clashPort: Int,
        val recoveryAuthorization: AndroidPlatformNativeRuntimeRecoveryAuthorization? = null,
        val verifiedRecovery: AndroidPlatformNativeRuntimeVerifiedRecovery? = null,
        val appliedSourceReceipt: AndroidAppliedArtifactSourceReceipt? = null,
    ) : AndroidPlatformNativeEffectRequest

    data class Stop(
        override val claim: AndroidHostCommandEffectClaim,
        val releasedOwner: AndroidTunnelArtifactOwner,
        val stoppedSession: AndroidTunnelSessionCursor,
    ) : AndroidPlatformNativeEffectRequest

    data class Cleanup(
        override val claim: AndroidHostCommandEffectClaim,
        val releasedOwner: AndroidTunnelArtifactOwner,
        val stoppedSession: AndroidTunnelSessionCursor,
    ) : AndroidPlatformNativeEffectRequest
}

/**
 * Native adapters return observations only. They never receive a Repository and cannot mutate the
 * session projection. A retryable rejection must prove that native work was not accepted. Any
 * terminal result must carry the exact observed native owner. If the adapter cannot prove that
 * fact, it returns [OutcomeUncertain] and the claim remains fenced for reconciliation.
 */
internal sealed interface AndroidPlatformNativeEffectOutcome {
    /**
     * Exact durable fence for receipt-backed Service outcomes.
     *
     * Null is retained only for platform-neutral/test adapters while production composition is
     * being migrated. A receipt-backed terminal outcome always supplies the full fence so the
     * Host transaction can revalidate it without trusting a process-local result object.
     */
    val commitFence: AndroidPlatformNativeRuntimeCommitFence?

    data class Succeeded(
        val externalWitnessID: String,
        override val commitFence: AndroidPlatformNativeRuntimeCommitFence? = null,
    ) : AndroidPlatformNativeEffectOutcome

    data class RetryableRejectedBeforeDispatch(
        val externalWitnessID: String,
        val detail: String,
        override val commitFence: AndroidPlatformNativeRuntimeCommitFence? = null,
    ) : AndroidPlatformNativeEffectOutcome

    data class FailedTerminal(
        val externalWitnessID: String,
        val detail: String,
        val nativeOwnerObservation: AndroidHostCommandNativeOwnerObservation,
        override val commitFence: AndroidPlatformNativeRuntimeCommitFence? = null,
    ) : AndroidPlatformNativeEffectOutcome

    data class OutcomeUncertain(
        val detail: String,
        override val commitFence: AndroidPlatformNativeRuntimeCommitFence? = null,
    ) : AndroidPlatformNativeEffectOutcome
}

internal fun interface AndroidPlatformNativeEffectPort {
    fun execute(request: AndroidPlatformNativeEffectRequest): AndroidPlatformNativeEffectOutcome
}

internal fun interface AndroidPlatformNativePostCommitScheduler {
    fun schedule(ticket: AndroidPlatformStatePostCommitWorkTicket)
}

/**
 * Delayed retry boundary for a proved-not-dispatched native claim.
 *
 * Implementations must not execute the ticket synchronously and must not submit it before
 * [notBeforeUnixMs]. The delay is intentionally process-local: the durable row is already Ready,
 * so the ordinary process-start outbox scan recovers it after a restart.
 */
internal fun interface AndroidPlatformNativeRetryScheduler {
    fun schedule(
        ticket: AndroidPlatformStatePostCommitWorkTicket,
        notBeforeUnixMs: Long,
        rejectedAttempt: Long,
    )
}

internal fun interface AndroidPlatformNativeTimeSource {
    fun nowUnixMs(): Long
}

internal sealed interface AndroidPlatformNativeOutboxWorkerResult {
    data class Committed(
        val authority: AndroidPlatformStateAuthority,
        val kind: AndroidHostCommandEffectKind,
        /** Exact claim-bound terminal row committed by [authority]. */
        val effect: AndroidHostCommandEffect,
    ) : AndroidPlatformNativeOutboxWorkerResult

    data class Replayed(
        val authority: AndroidPlatformStateAuthority,
        val rewokeReadySuccessor: Boolean,
    ) : AndroidPlatformNativeOutboxWorkerResult

    data class RetryableRejected(
        val authority: AndroidPlatformStateAuthority,
        val detail: String,
    ) : AndroidPlatformNativeOutboxWorkerResult
}

internal open class AndroidPlatformNativeOutboxException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

/** Native may have observed the request; callers must not execute the same claim again. */
internal class AndroidPlatformNativeOutcomeUncertainException(
    message: String,
    cause: Throwable? = null,
) : AndroidPlatformNativeOutboxException(message, cause)

/**
 * Executes already-claimed native outbox effects without granting authority to an Intent/service.
 *
 * The supplied claim is only a lookup capability. Before every artifact read and native
 * invocation, this worker re-reads and validates the exact durable Claimed row and active lease.
 * Native completion becomes an immutable claim-bound proof; the Repository owner then relocates
 * the claim, revalidates prepared inputs, and commits the existing full-Authority transition.
 * Successor wakes re-read the committed proof. A crash after commit is recovered as a proof replay
 * and never repeats native work.
 */
internal class AndroidPlatformNativeOutboxWorker(
    private val repository: AndroidPlatformStateRepository,
    private val native: AndroidPlatformNativeEffectPort,
    private val scheduler: AndroidPlatformNativePostCommitScheduler,
    private val retryScheduler: AndroidPlatformNativeRetryScheduler,
    private val timeSource: AndroidPlatformNativeTimeSource,
    private val postCommitLifecycleScan: () -> Unit = {},
    private val artifactReissuer: AndroidPlatformNativeArtifactReissuer? = null,
) {
    @Synchronized
    fun execute(claim: AndroidHostCommandEffectClaim): AndroidPlatformNativeOutboxWorkerResult {
        if (claim.kind !in SUPPORTED_INPUT_KINDS) {
            fail("native outbox input is not a supported native effect claim")
        }
        val clock = InvocationClock(timeSource)

        val initial = locate(repository.snapshotAuthority(), claim)
        if (initial.effect.state != AndroidHostCommandEffectState.Claimed) {
            return finish(replayCommittedStage(initial, claim))
        }
        requireExactClaimedContext(initial, claim, clock.now())
        val prepared = prepareRequest(claim, clock)
        // Prepared/Ready recovery may skip the original Prepare effect in a new Core process.
        // Recompile the exact artifact that will run before releasing any native work. Rollback
        // must reissue the restored artifact, never the failed newer artifact's ticket.
        val executingArtifact = when (prepared.request) {
            is AndroidPlatformNativeEffectRequest.Start,
            is AndroidPlatformNativeEffectRequest.Reload,
            -> prepared.desired
            is AndroidPlatformNativeEffectRequest.Rollback -> prepared.applied
            is AndroidPlatformNativeEffectRequest.Stop,
            is AndroidPlatformNativeEffectRequest.Cleanup,
            -> null
        }
        val expectedStartPolicy = try {
            if (claim.kind == AndroidHostCommandEffectKind.StartNativeTunnel && executingArtifact != null) {
                AndroidStartRoutingPolicyExpectation.fromCommand(initial.command)
            } else null
        } catch (failure: IllegalArgumentException) {
            // The persisted original intent is not replaced by today's policy.
            // Existing receipts/reconciliation, not an invented no-owner fact,
            // must settle any previous native outcome for this claim.
            throw AndroidPlatformNativeOutcomeUncertainException(
                "persisted Start routing-policy expectation needs authoritative reconciliation",
                failure,
            )
        }
        val appliedSourceReceipt = if (executingArtifact != null) {
            try {
                if (expectedStartPolicy != null && artifactReissuer == null) {
                    throw AndroidPlatformNativeArtifactReissueException(
                        "explicit Start routing-policy expectation has no Core proof port",
                    )
                }
                artifactReissuer?.reissueWithSource(executingArtifact, expectedStartPolicy)
            } catch (rejected: AndroidPlatformNativeArtifactReissueException) {
                if (expectedStartPolicy != null) {
                    // No native call is issued here. A previous attempt may
                    // already have applied A: keep its exact claim/receipt
                    // queryable; never declare no-owner or rebase it to B.
                    throw AndroidPlatformNativeOutcomeUncertainException(
                        "original Start routing-policy proof is unavailable; preserve the exact native claim for reconciliation",
                        rejected,
                    )
                }
                // The native adapter was never invoked. Preserve that exact negative fact and
                // release the claim for the existing bounded-backoff recovery/Stop path.
                val proof = AndroidHostCommandEffectProof(
                    proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                        claim,
                        AndroidHostCommandEffectProofOutcome.NotApplied,
                    ),
                    claim = claim,
                    outcome = AndroidHostCommandEffectProofOutcome.NotApplied,
                    observedUnixMs = clock.now(),
                    externalWitnessID = "core-artifact:reissue-not-applied",
                )
                return finish(
                    commitNotAppliedRelease(
                        claim,
                        proof,
                        canonicalDetail(rejected.message.orEmpty(), "Core artifact reissue rejected native dispatch"),
                        clock,
                    ),
                )
            }
        } else null
        val dispatchRequest = when (val request = prepared.request) {
            is AndroidPlatformNativeEffectRequest.Start -> request.copy(appliedSourceReceipt = appliedSourceReceipt)
            is AndroidPlatformNativeEffectRequest.Reload -> request.copy(appliedSourceReceipt = appliedSourceReceipt)
            is AndroidPlatformNativeEffectRequest.Rollback -> request.copy(appliedSourceReceipt = appliedSourceReceipt)
            is AndroidPlatformNativeEffectRequest.Stop,
            is AndroidPlatformNativeEffectRequest.Cleanup -> request
        }
        // The artifact Store may have raced after its read. Re-read the exact claim and lease at
        // the last possible point before releasing work to the native adapter.
        requireExactClaimedContext(
            locate(repository.snapshotAuthority(), claim),
            claim,
            clock.now(),
        )
        val outcome = try {
            native.execute(dispatchRequest)
        } catch (failure: Throwable) {
            throw AndroidPlatformNativeOutcomeUncertainException(
                "native effect outcome is uncertain; the durable claim must be reconciled",
                failure,
            )
        }
        when (outcome) {
            is AndroidPlatformNativeEffectOutcome.RetryableRejectedBeforeDispatch -> {
                val current = locate(repository.snapshotAuthority(), claim)
                val observedUnixMs = clock.now()
                requireExactClaimedContext(current, claim, observedUnixMs)
                val detail = canonicalDetail(
                    outcome.detail,
                    "native effect was not dispatched",
                )
                val witness = requireWitness(outcome.externalWitnessID)
                val proof = AndroidHostCommandEffectProof(
                    proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                        claim,
                        AndroidHostCommandEffectProofOutcome.NotApplied,
                    ),
                    claim = claim,
                    outcome = AndroidHostCommandEffectProofOutcome.NotApplied,
                    observedUnixMs = observedUnixMs,
                    externalWitnessID = witness,
                    nativeRuntimeFence = outcome.commitFence,
                )
                return finish(commitNotAppliedRelease(claim, proof, detail, clock))
            }
            is AndroidPlatformNativeEffectOutcome.OutcomeUncertain -> {
                // Do not invent a partial session/Host mutation. The active lease prevents another
                // durable claim; expiry/reconciliation owns the next transition.
                try {
                    locate(repository.snapshotAuthority(), claim).also {
                        requireExactClaimedContext(it, claim, clock.now())
                    }
                } catch (stale: Throwable) {
                    throw AndroidPlatformNativeOutcomeUncertainException(
                        "native outcome became uncertain after its durable claim changed",
                        stale,
                    )
                }
                throw AndroidPlatformNativeOutcomeUncertainException(
                    canonicalDetail(outcome.detail, "native effect needs reconciliation"),
                )
            }
            is AndroidPlatformNativeEffectOutcome.FailedTerminal,
            is AndroidPlatformNativeEffectOutcome.Succeeded,
            -> Unit
        }

        val witness = try {
            requireWitness(outcome.externalWitnessID())
        } catch (invalidWitness: Throwable) {
            throw AndroidPlatformNativeOutcomeUncertainException(
                "native success returned an invalid durable witness",
                invalidWitness,
            )
        }
        // Native work has happened. The completion time and proof are frozen outside the
        // Repository owner; the owner itself must relocate the exact claim and plan from its
        // latest current. Any other winner is outcome uncertainty, never permission to invoke
        // native again.
        val completedUnixMs = clock.now()
        val proof = try {
            effectProof(claim, prepared.request, outcome, witness, completedUnixMs)
        } catch (projectionFailure: Throwable) {
            throw AndroidPlatformNativeOutcomeUncertainException(
                "native outcome could not produce its exact durable proof",
                projectionFailure,
            )
        }
        return finish(commitTerminalOutcome(claim, prepared, proof, completedUnixMs))
    }

    private fun finish(
        result: AndroidPlatformNativeOutboxWorkerResult,
    ): AndroidPlatformNativeOutboxWorkerResult {
        try {
            postCommitLifecycleScan()
        } catch (failure: Throwable) {
            throw AndroidPlatformNativeOutboxException(
                "native effect committed but its durable lifecycle continuation scan failed",
                failure,
            )
        }
        return result
    }

    private fun prepareRequest(
        claim: AndroidHostCommandEffectClaim,
        clock: InvocationClock,
    ): PreparedRequest = when (claim.kind) {
        AndroidHostCommandEffectKind.StartNativeTunnel -> {
            val desired = readMaterialization(claim, requireNotNull(claim.desiredArtifact), clock)
            val current = locate(repository.snapshotAuthority(), claim)
            requireExactClaimedContext(current, claim, clock.now())
            val materialization = materialization(
                current = current,
                cursor = requireNotNull(claim.desiredSession),
                artifact = desired,
                requireCurrentConfig = true,
            )
            PreparedRequest(
                request = AndroidPlatformNativeEffectRequest.Start(
                    claim,
                    materialization.cursor,
                    desired,
                    materialization.profileID,
                    materialization.clashPort,
                ),
                applied = null,
                desired = materialization,
            )
        }
        AndroidHostCommandEffectKind.ReloadNativeTunnel -> {
            val desired = readMaterialization(claim, requireNotNull(claim.desiredArtifact), clock)
            val applied = readMaterialization(claim, requireNotNull(claim.appliedArtifact), clock)
            val current = locate(repository.snapshotAuthority(), claim)
            requireExactClaimedContext(current, claim, clock.now())
            val desiredMaterialization = materialization(
                current = current,
                cursor = requireNotNull(claim.desiredSession),
                artifact = desired,
                requireCurrentConfig = true,
            )
            val appliedMaterialization = materialization(
                current = current,
                cursor = requireNotNull(claim.targetSession),
                artifact = applied,
                requireCurrentConfig = false,
            )
            PreparedRequest(
                request = AndroidPlatformNativeEffectRequest.Reload(
                    claim,
                    appliedMaterialization.cursor,
                    applied,
                    desiredMaterialization.cursor,
                    desired,
                    desiredMaterialization.profileID,
                    desiredMaterialization.clashPort,
                    recoveryAuthorization(current.effect, claim),
                ),
                applied = appliedMaterialization,
                desired = desiredMaterialization,
            )
        }
        AndroidHostCommandEffectKind.RollbackNativeTunnel -> {
            val restored = readMaterialization(claim, requireNotNull(claim.desiredArtifact), clock)
            val current = locate(repository.snapshotAuthority(), claim)
            requireExactClaimedContext(current, claim, clock.now())
            val failedDescriptor = current.failedReloadPredecessor(claim).desiredArtifact
                ?: fail("native Rollback predecessor omitted its failed desired artifact")
            val failed = readMaterialization(claim, failedDescriptor, clock)
            val rebound = locate(repository.snapshotAuthority(), claim)
            requireExactClaimedContext(rebound, claim, clock.now())
            val failedMaterialization = materialization(
                current = rebound,
                cursor = requireNotNull(claim.targetSession),
                artifact = failed,
                requireCurrentConfig = true,
            )
            val restoredMaterialization = materialization(
                current = rebound,
                cursor = requireNotNull(claim.desiredSession),
                artifact = restored,
                requireCurrentConfig = false,
            )
            PreparedRequest(
                request = AndroidPlatformNativeEffectRequest.Rollback(
                    claim = claim,
                    failedSession = failedMaterialization.cursor,
                    failedArtifact = failed,
                    restoredSession = restoredMaterialization.cursor,
                    restoredArtifact = restored,
                    profileID = restoredMaterialization.profileID,
                    clashPort = restoredMaterialization.clashPort,
                    recoveryAuthorization = recoveryAuthorization(rebound.effect, claim),
                ),
                applied = restoredMaterialization,
                desired = failedMaterialization,
            )
        }
        AndroidHostCommandEffectKind.StopNativeTunnel -> {
            val current = locate(repository.snapshotAuthority(), claim)
            requireExactClaimedContext(current, claim, clock.now())
            PreparedRequest(
                request = AndroidPlatformNativeEffectRequest.Stop(
                    claim = claim,
                    releasedOwner = AndroidTunnelArtifactOwner(
                        requireNotNull(claim.cleanupTarget),
                        requireNotNull(claim.appliedArtifact),
                    ),
                    stoppedSession = requireNotNull(claim.desiredSession),
                ),
                applied = null,
                desired = null,
            )
        }
        AndroidHostCommandEffectKind.CleanupSupersededTunnel -> {
            val current = locate(repository.snapshotAuthority(), claim)
            requireExactClaimedContext(current, claim, clock.now())
            val stopped = current.authority.tunnelSession?.cursor()
                ?: fail("native Cleanup has no stopped session fence")
            PreparedRequest(
                request = AndroidPlatformNativeEffectRequest.Cleanup(
                    claim = claim,
                    releasedOwner = AndroidTunnelArtifactOwner(
                        requireNotNull(claim.cleanupTarget),
                        requireNotNull(claim.appliedArtifact),
                    ),
                    stoppedSession = stopped,
                ),
                applied = null,
                desired = null,
            )
        }
        else -> fail("non-native effect reached the native worker")
    }

    private fun readMaterialization(
        claim: AndroidHostCommandEffectClaim,
        descriptor: AndroidTunnelArtifactDescriptor,
        clock: InvocationClock,
    ): AndroidPlatformNativeArtifact {
        // Exact re-read immediately precedes each Store artifact read.
        requireExactClaimedContext(
            locate(repository.snapshotAuthority(), claim),
            claim,
            clock.now(),
        )
        val bytes = repository.readArtifact(descriptor.content)
            ?: fail("native artifact bytes are absent from the content-addressed Store")
        return AndroidPlatformNativeArtifact(descriptor, bytes)
    }

    private fun materialization(
        current: Located,
        cursor: AndroidTunnelSessionCursor,
        artifact: AndroidPlatformNativeArtifact,
        requireCurrentConfig: Boolean,
    ): AndroidPlatformTunnelSessionMaterialization {
        val session = current.authority.tunnelSession
            ?: fail("native artifact has no durable tunnel session projection")
        val config = strictUtf8(artifact.bytes())
        if (
            session.profileID.isNullOrBlank() ||
            session.clashPort !in 0..65535 ||
            (requireCurrentConfig &&
                (session.cursor() != cursor ||
                    session.config != config ||
                    session.configHash != artifact.descriptor.sha256 ||
                    session.configCoreStateVersion != artifact.descriptor.sourceStateVersion ||
                    session.smartRouting != artifact.descriptor.smartRouting))
        ) {
            fail("native artifact differs from its exact durable session projection")
        }
        return AndroidPlatformTunnelSessionMaterialization(
            cursor = cursor,
            descriptor = artifact.descriptor,
            config = config,
            profileID = requireNotNull(session.profileID),
            clashPort = requireNotNull(session.clashPort),
        )
    }

    private fun completeTransition(
        current: Located,
        prepared: PreparedRequest,
        proof: AndroidHostCommandEffectProof,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition = when (proof.claim.kind) {
        AndroidHostCommandEffectKind.ReloadNativeTunnel ->
            if (proof.outcome == AndroidHostCommandEffectProofOutcome.Succeeded) {
                AndroidPlatformReloadAuthorityTransitionPolicy.completeNativeReloadSuccess(
                    current = current.authority,
                    nativeProof = proof,
                    applied = requireNotNull(prepared.applied),
                    desired = requireNotNull(prepared.desired),
                    commandFence = current.command,
                    resultJSON = RESULT_JSON,
                    nowUnixMs = nowUnixMs,
                )
            } else {
                AndroidPlatformReloadAuthorityTransitionPolicy.failNativeReloadAndEnqueueRollback(
                    current = current.authority,
                    nativeProof = proof,
                    applied = requireNotNull(prepared.applied),
                    desired = requireNotNull(prepared.desired),
                    commandFence = current.command,
                    rollbackEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(
                        proof.claim.commandRef,
                        proof.claim.ordinal + 1,
                    ),
                    nowUnixMs = nowUnixMs,
                )
            }
        AndroidHostCommandEffectKind.RollbackNativeTunnel ->
            if (proof.outcome == AndroidHostCommandEffectProofOutcome.Succeeded) {
                AndroidPlatformReloadAuthorityTransitionPolicy.completeNativeRollbackSuccess(
                    current = current.authority,
                    rollbackProof = proof,
                    applied = requireNotNull(prepared.applied),
                    desired = requireNotNull(prepared.desired),
                    commandFence = current.command,
                    error = AndroidHostCommandError(
                        AndroidHostCommandErrorCode.Internal,
                        ROLLBACK_TERMINAL_DETAIL,
                        retryable = false,
                    ),
                    nowUnixMs = nowUnixMs,
                )
            } else {
                AndroidPlatformReloadAuthorityTransitionPolicy.completeNativeRollbackFailure(
                    current = current.authority,
                    rollbackProof = proof,
                    applied = requireNotNull(prepared.applied),
                    desired = requireNotNull(prepared.desired),
                    commandFence = current.command,
                    nowUnixMs = nowUnixMs,
                )
            }
        AndroidHostCommandEffectKind.StopNativeTunnel ->
            if (proof.outcome == AndroidHostCommandEffectProofOutcome.Succeeded) {
                AndroidPlatformStopAuthorityTransitionPolicy.completeNativeStopSuccess(
                    current = current.authority,
                    proof = proof,
                    commandFence = current.command,
                    nowUnixMs = nowUnixMs,
                )
            } else {
                AndroidPlatformNativeFailureAuthorityTransitionPolicy.failStopOwnerRetained(
                    current = current.authority,
                    proof = proof,
                    nowUnixMs = nowUnixMs,
                )
            }
        AndroidHostCommandEffectKind.StartNativeTunnel ->
            if (proof.outcome == AndroidHostCommandEffectProofOutcome.Succeeded) {
                AndroidPlatformStateAuthorityTransitionPolicy.completeNativeStartSuccess(
                    current = current.authority,
                    nativeProof = proof,
                    desired = requireNotNull(prepared.desired),
                    commandFence = current.command,
                    resultJSON = RESULT_JSON,
                    nowUnixMs = nowUnixMs,
                )
            } else {
                val desired = requireNotNull(prepared.desired)
                AndroidPlatformNativeFailureAuthorityTransitionPolicy.failStartNotApplied(
                    current = current.authority,
                    proof = proof,
                    desired = desired,
                    stoppedCursor = AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
                        proof.claim.commandRef,
                        desired.cursor,
                        nowUnixMs,
                    ),
                    nowUnixMs = nowUnixMs,
                )
            }
        AndroidHostCommandEffectKind.CleanupSupersededTunnel ->
            AndroidPlatformCleanupAuthorityTransitionPolicy.settleCleanup(
                current = current.authority,
                proof = proof,
                nowUnixMs = nowUnixMs,
            )
        else -> fail("non-native effect reached native completion")
    }

    /**
     * Settles an already-observed native result under the Repository transition owner.
     *
     * Native has crossed its external boundary before this method starts, so no failure or replay
     * may authorize another native call. The actor must relocate the exact claim, revalidate every
     * prepared materialization against its latest current, run only pure transition policy, and
     * commit that policy without a split snapshot/commit window.
     */
    private fun commitTerminalOutcome(
        claim: AndroidHostCommandEffectClaim,
        prepared: PreparedRequest,
        proof: AndroidHostCommandEffectProof,
        completedUnixMs: Long,
    ): AndroidPlatformNativeOutboxWorkerResult {
        val applied = try {
            repository.applyAuthorityTransition { current ->
                val located = locate(current, claim)
                if (located.effect.matchesExactProof(claim, proof)) {
                    return@applyAuthorityTransition AndroidPlatformStateAuthorityTransition.Replay(
                        current,
                    )
                }
                try {
                    requireExactClaimedContext(located, claim, completedUnixMs)
                    requirePreparedRequestContext(located, prepared)
                } catch (stale: Throwable) {
                    throw AndroidPlatformNativeOutcomeUncertainException(
                        "native effect completed after its durable claim context changed",
                        stale,
                    )
                }
                val transition = try {
                    completeTransition(located, prepared, proof, completedUnixMs)
                } catch (projectionFailure: Throwable) {
                    throw AndroidPlatformNativeOutcomeUncertainException(
                        "native outcome could not produce its complete Authority transition",
                        projectionFailure,
                    )
                }
                when (transition) {
                    is AndroidPlatformStateAuthorityTransition.Commit -> transition.copy(
                        transaction = bindNativeRuntimeFence(transition.transaction, proof),
                    )
                    is AndroidPlatformStateAuthorityTransition.Replay -> transition
                }
            }
        } catch (failure: Throwable) {
            return reconcileTerminalCommit(claim, proof, failure)
        }

        val settled = try {
            val settled = locate(applied.authority, claim)
            requireExactTerminalSettlement(settled, claim, proof)
            settled
        } catch (failure: Throwable) {
            throw AndroidPlatformNativeOutcomeUncertainException(
                "native transition owner returned an invalid terminal settlement",
                failure,
            )
        }
        if (!applied.committed) {
            return replayTerminalSettlement(settled, claim, proof)
        }
        val expectedWork = settled.readySuccessor()?.ticket(applied.authority.host.version)
        if (applied.postCommitWork != expectedWork) {
            throw AndroidPlatformNativeOutcomeUncertainException(
                "native transition owner returned mismatched post-commit work",
            )
        }
        wakeReadySuccessor(applied.authority, claim)
        return AndroidPlatformNativeOutboxWorkerResult.Committed(
            authority = applied.authority,
            kind = claim.kind,
            effect = settled.effect,
        )
    }

    /** Pure reverse-fence check for every storage input frozen before native execution. */
    private fun requirePreparedRequestContext(
        current: Located,
        prepared: PreparedRequest,
    ) {
        val request = prepared.request
        when (request) {
            is AndroidPlatformNativeEffectRequest.Start -> {
                val desired = requireNotNull(prepared.desired)
                if (
                    prepared.applied != null ||
                    !current.matchesPreparedMaterialization(
                        desired,
                        request.desiredSession,
                        request.desiredArtifact.descriptor,
                        requireCurrentConfig = true,
                    ) ||
                    request.profileID != desired.profileID ||
                    request.clashPort != desired.clashPort
                ) {
                    fail("prepared native Start inputs no longer match owner current")
                }
            }
            is AndroidPlatformNativeEffectRequest.Reload -> {
                val applied = requireNotNull(prepared.applied)
                val desired = requireNotNull(prepared.desired)
                if (
                    !current.matchesPreparedMaterialization(
                        applied,
                        request.appliedSession,
                        request.appliedArtifact.descriptor,
                        requireCurrentConfig = false,
                    ) ||
                    !current.matchesPreparedMaterialization(
                        desired,
                        request.desiredSession,
                        request.desiredArtifact.descriptor,
                        requireCurrentConfig = true,
                    ) ||
                    request.profileID != desired.profileID ||
                    request.clashPort != desired.clashPort ||
                    request.recoveryAuthorization !=
                    recoveryAuthorization(current.effect, request.claim) ||
                    request.verifiedRecovery != null
                ) {
                    fail("prepared native Reload inputs no longer match owner current")
                }
            }
            is AndroidPlatformNativeEffectRequest.Rollback -> {
                val failed = requireNotNull(prepared.desired)
                val restored = requireNotNull(prepared.applied)
                if (
                    !current.matchesPreparedMaterialization(
                        failed,
                        request.failedSession,
                        request.failedArtifact.descriptor,
                        requireCurrentConfig = true,
                    ) ||
                    !current.matchesPreparedMaterialization(
                        restored,
                        request.restoredSession,
                        request.restoredArtifact.descriptor,
                        requireCurrentConfig = false,
                    ) ||
                    request.profileID != restored.profileID ||
                    request.clashPort != restored.clashPort ||
                    request.recoveryAuthorization !=
                    recoveryAuthorization(current.effect, request.claim) ||
                    request.verifiedRecovery != null
                ) {
                    fail("prepared native Rollback inputs no longer match owner current")
                }
            }
            is AndroidPlatformNativeEffectRequest.Stop -> if (
                prepared.applied != null ||
                prepared.desired != null ||
                request.releasedOwner != AndroidTunnelArtifactOwner(
                    requireNotNull(request.claim.cleanupTarget),
                    requireNotNull(request.claim.appliedArtifact),
                ) ||
                request.stoppedSession != request.claim.desiredSession
            ) {
                fail("prepared native Stop inputs no longer match owner current")
            }
            is AndroidPlatformNativeEffectRequest.Cleanup -> if (
                prepared.applied != null ||
                prepared.desired != null ||
                request.releasedOwner != AndroidTunnelArtifactOwner(
                    requireNotNull(request.claim.cleanupTarget),
                    requireNotNull(request.claim.appliedArtifact),
                ) ||
                request.stoppedSession != current.authority.tunnelSession?.cursor()
            ) {
                fail("prepared native Cleanup inputs no longer match owner current")
            }
        }
    }

    private fun Located.matchesPreparedMaterialization(
        prepared: AndroidPlatformTunnelSessionMaterialization,
        requestCursor: AndroidTunnelSessionCursor,
        requestDescriptor: AndroidTunnelArtifactDescriptor,
        requireCurrentConfig: Boolean,
    ): Boolean {
        val session = authority.tunnelSession ?: return false
        if (
            prepared.cursor != requestCursor ||
            prepared.descriptor != requestDescriptor ||
            prepared.profileID != session.profileID ||
            prepared.clashPort != session.clashPort
        ) {
            return false
        }
        return !requireCurrentConfig ||
            (session.cursor() == prepared.cursor &&
                session.configHash == prepared.descriptor.sha256 &&
                session.configCoreStateVersion == prepared.descriptor.sourceStateVersion &&
                session.smartRouting == prepared.descriptor.smartRouting)
    }

    private fun effectProof(
        claim: AndroidHostCommandEffectClaim,
        request: AndroidPlatformNativeEffectRequest,
        outcome: AndroidPlatformNativeEffectOutcome,
        witness: String,
        nowUnixMs: Long,
    ): AndroidHostCommandEffectProof {
        val terminalDetail = (outcome as? AndroidPlatformNativeEffectOutcome.FailedTerminal)
            ?.detail
            ?.let { canonicalDetail(it, "native effect failed") }
        val proofOutcome = if (terminalDetail == null) {
            AndroidHostCommandEffectProofOutcome.Succeeded
        } else {
            AndroidHostCommandEffectProofOutcome.FailedTerminal
        }
        val ownerObservation =
            (outcome as? AndroidPlatformNativeEffectOutcome.FailedTerminal)
                ?.nativeOwnerObservation
        if (proofOutcome == AndroidHostCommandEffectProofOutcome.FailedTerminal) {
            requireTerminalObservation(
                claim.kind,
                requireNotNull(ownerObservation),
                request.runtimeRecoveryAuthorization() != null,
            )
        }
        return AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                claim,
                proofOutcome,
            ),
            claim = claim,
            outcome = proofOutcome,
            observedUnixMs = nowUnixMs,
            nativeOwnerObservation = ownerObservation,
            desiredArtifact = claim.desiredArtifact.takeIf {
                proofOutcome == AndroidHostCommandEffectProofOutcome.Succeeded &&
                    claim.kind in setOf(
                        AndroidHostCommandEffectKind.StartNativeTunnel,
                        AndroidHostCommandEffectKind.ReloadNativeTunnel,
                        AndroidHostCommandEffectKind.RollbackNativeTunnel,
                    )
            },
            cleanupTarget = claim.cleanupTarget.takeIf {
                proofOutcome == AndroidHostCommandEffectProofOutcome.Succeeded &&
                    claim.kind in setOf(
                        AndroidHostCommandEffectKind.StopNativeTunnel,
                        AndroidHostCommandEffectKind.CleanupSupersededTunnel,
                    )
            },
            externalWitnessID = witness,
            detail = terminalDetail,
            nativeRuntimeFence = outcome.commitFence,
        )
    }

    private fun requireTerminalObservation(
        kind: AndroidHostCommandEffectKind,
        observation: AndroidHostCommandNativeOwnerObservation,
        runtimeRecoveryAuthorized: Boolean,
    ) {
        val expected = when (kind) {
            AndroidHostCommandEffectKind.StartNativeTunnel ->
                AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied
            AndroidHostCommandEffectKind.ReloadNativeTunnel ->
                if (runtimeRecoveryAuthorized) {
                    AndroidHostCommandNativeOwnerObservation.RuntimeRecoveryOwnerAbsent
                } else {
                    AndroidHostCommandNativeOwnerObservation.PreviousOwnerRetained
                }
            AndroidHostCommandEffectKind.RollbackNativeTunnel ->
                if (runtimeRecoveryAuthorized) {
                    AndroidHostCommandNativeOwnerObservation.RuntimeRecoveryOwnerAbsent
                } else {
                    AndroidHostCommandNativeOwnerObservation.FailedDesiredOwnerRetained
                }
            AndroidHostCommandEffectKind.StopNativeTunnel,
            AndroidHostCommandEffectKind.CleanupSupersededTunnel,
            -> AndroidHostCommandNativeOwnerObservation.CleanupOwnerRetained
            else -> fail("non-native effect returned native owner evidence")
        }
        if (observation != expected) {
            fail("native terminal owner observation does not match the exact effect kind")
        }
    }

    private fun recoveryAuthorization(
        effect: AndroidHostCommandEffect,
        claim: AndroidHostCommandEffectClaim,
    ): AndroidPlatformNativeRuntimeRecoveryAuthorization? {
        val proof = effect.lastProof ?: return null
        if (proof.outcome != AndroidHostCommandEffectProofOutcome.RuntimeLost) return null
        if (
            claim.kind !in setOf(
                AndroidHostCommandEffectKind.ReloadNativeTunnel,
                AndroidHostCommandEffectKind.RollbackNativeTunnel,
            ) ||
            effect.effectID != claim.effectID ||
            effect.attempt != claim.attempt ||
            claim.attempt <= 1
        ) {
            fail("native runtime recovery proof does not bind the reclaimed effect")
        }
        val fenceFingerprint = proof.nativeRuntimeFenceFingerprint
            ?: fail("native runtime recovery proof omitted its durable fence fingerprint")
        return AndroidPlatformNativeRuntimeRecoveryAuthorization(
            effectID = claim.effectID,
            priorAttempt = claim.attempt - 1,
            priorClaimFingerprint = proof.claimFingerprint,
            priorFenceFingerprint = fenceFingerprint,
            externalWitnessID = proof.externalWitnessID,
        )
    }

    private fun AndroidPlatformNativeEffectRequest.runtimeRecoveryAuthorization():
        AndroidPlatformNativeRuntimeRecoveryAuthorization? = when (this) {
        is AndroidPlatformNativeEffectRequest.Reload -> recoveryAuthorization
        is AndroidPlatformNativeEffectRequest.Rollback -> recoveryAuthorization
        is AndroidPlatformNativeEffectRequest.Start,
        is AndroidPlatformNativeEffectRequest.Stop,
        is AndroidPlatformNativeEffectRequest.Cleanup,
        -> null
    }

    private fun reconcileTerminalCommit(
        claim: AndroidHostCommandEffectClaim,
        proof: AndroidHostCommandEffectProof,
        failure: Throwable,
    ): AndroidPlatformNativeOutboxWorkerResult {
        val durable = try {
            locate(repository.snapshotAuthority(), claim)
        } catch (reloadFailure: Throwable) {
            if (reloadFailure !== failure) failure.addSuppressed(reloadFailure)
            throw AndroidPlatformNativeOutcomeUncertainException(
                "native result could not be reconciled after Authority commit failure",
                failure,
            )
        }
        return try {
            replayTerminalSettlement(durable, claim, proof)
        } catch (notReplay: Throwable) {
            if (notReplay !== failure) failure.addSuppressed(notReplay)
            throw AndroidPlatformNativeOutcomeUncertainException(
                "native result lost its complete Authority CAS",
                failure,
            )
        }
    }

    private fun commitNotAppliedRelease(
        claim: AndroidHostCommandEffectClaim,
        proof: AndroidHostCommandEffectProof,
        detail: String,
        clock: InvocationClock,
    ): AndroidPlatformNativeOutboxWorkerResult.RetryableRejected {
        var conflicts = 0
        while (true) {
            val nowUnixMs = clock.now()
            val applied = try {
                repository.applyAuthorityTransition { current ->
                    val located = locate(current, claim)
                    if (
                        AndroidHostCommandEffectPolicy.isExactNotAppliedRelease(
                            located.effect,
                            claim,
                        )
                    ) {
                        return@applyAuthorityTransition AndroidPlatformStateAuthorityTransition.Replay(
                            current,
                        )
                    }
                    requireExactClaimedContext(located, claim, nowUnixMs)
                    when (
                        val transition =
                            AndroidPlatformNativePreDispatchReleaseAuthorityTransitionPolicy.release(
                                current = current,
                                proof = proof,
                                nowUnixMs = nowUnixMs,
                            )
                    ) {
                        is AndroidPlatformStateAuthorityTransition.Commit -> transition.copy(
                            transaction = bindNativeRuntimeFence(transition.transaction, proof),
                        )
                        is AndroidPlatformStateAuthorityTransition.Replay -> transition
                    }
                }
            } catch (conflict: AndroidPlatformStateConflictException) {
                conflicts += 1
                if (conflicts < MAX_NOT_APPLIED_CAS_ATTEMPTS) continue
                throw AndroidPlatformNativeOutboxException(
                    "native not-applied proof repeatedly lost its Authority CAS",
                    conflict,
                )
            } catch (failure: Throwable) {
                val durable = runCatching { locate(repository.snapshotAuthority(), claim) }
                    .getOrElse { reloadFailure ->
                        if (reloadFailure !== failure) failure.addSuppressed(reloadFailure)
                        throw AndroidPlatformNativeOutboxException(
                            "native claim release could not be reconciled",
                            failure,
                        )
                    }
                if (!AndroidHostCommandEffectPolicy.isExactNotAppliedRelease(durable.effect, claim)) {
                    throw AndroidPlatformNativeOutboxException(
                        "native claim release lost its complete Authority CAS",
                        failure,
                    )
                }
                scheduleReleasedClaim(durable.authority, claim, nowUnixMs)
                return AndroidPlatformNativeOutboxWorkerResult.RetryableRejected(
                    durable.authority,
                    detail,
                )
            }
            val released = locate(applied.authority, claim)
            if (!AndroidHostCommandEffectPolicy.isExactNotAppliedRelease(released.effect, claim)) {
                fail("native claim release owner returned a stale Authority")
            }
            val expectedWork = released.effect.ticket(applied.authority.host.version)
            if (applied.committed && applied.postCommitWork != expectedWork) {
                fail("native claim release owner returned mismatched retry work")
            }
            scheduleReleasedClaim(applied.authority, claim, nowUnixMs)
            return AndroidPlatformNativeOutboxWorkerResult.RetryableRejected(
                applied.authority,
                if (applied.committed) detail else NOT_APPLIED_REPLAY_DETAIL,
            )
        }
    }

    private fun replayTerminalSettlement(
        located: Located,
        claim: AndroidHostCommandEffectClaim,
        proof: AndroidHostCommandEffectProof,
    ): AndroidPlatformNativeOutboxWorkerResult.Replayed {
        requireExactTerminalSettlement(located, claim, proof)
        val rewoke = wakeReadySuccessor(located.authority, claim)
        return AndroidPlatformNativeOutboxWorkerResult.Replayed(located.authority, rewoke)
    }

    private fun requireExactTerminalSettlement(
        located: Located,
        claim: AndroidHostCommandEffectClaim,
        proof: AndroidHostCommandEffectProof,
    ) {
        if (!located.effect.matchesExactProof(claim, proof)) {
            fail("native result is not its exact durable terminal settlement")
        }
    }

    private fun replayCommittedStage(
        located: Located,
        claim: AndroidHostCommandEffectClaim,
    ): AndroidPlatformNativeOutboxWorkerResult {
        val effect = located.effect
        if (AndroidHostCommandEffectPolicy.isExactNotAppliedRelease(effect, claim)) {
            scheduleReleasedClaim(located.authority, claim, InvocationClock(timeSource).now())
            return AndroidPlatformNativeOutboxWorkerResult.RetryableRejected(
                located.authority,
                NOT_APPLIED_REPLAY_DETAIL,
            )
        }
        if (
            effect.state !in setOf(
                AndroidHostCommandEffectState.Succeeded,
                AndroidHostCommandEffectState.FailedTerminal,
            ) ||
            !effect.matchesClaimBase(claim) ||
            effect.lastProof?.outcome != effect.proofOutcome() ||
            effect.lastProof.proofID != AndroidPlatformHostCommandIdentityPolicy.proofID(
                claim,
                effect.proofOutcome(),
            )
        ) {
            fail("native claim is neither executable nor an exact successful durable replay")
        }
        val rewoke = wakeReadySuccessor(located.authority, claim)
        return AndroidPlatformNativeOutboxWorkerResult.Replayed(located.authority, rewoke)
    }

    private fun bindNativeRuntimeFence(
        transaction: AndroidPlatformStateAuthorityCommit,
        proof: AndroidHostCommandEffectProof,
    ): AndroidPlatformStateAuthorityCommit {
        val fence = proof.nativeRuntimeFence ?: return transaction
        if (transaction.nativeRuntimeFence != null && transaction.nativeRuntimeFence != fence) {
            fail("native effect transition rebound a different runtime fence")
        }
        return transaction.copy(nativeRuntimeFence = fence)
    }

    private fun scheduleReleasedClaim(
        authorityHint: AndroidPlatformStateAuthority,
        claim: AndroidHostCommandEffectClaim,
        nowUnixMs: Long,
    ) {
        val hinted = locate(authorityHint, claim)
        if (!AndroidHostCommandEffectPolicy.isExactNotAppliedRelease(hinted.effect, claim)) {
            fail("native retry wake does not bind its committed NotApplied proof")
        }
        val durable = locate(repository.snapshotAuthority(), claim)
        if (!AndroidHostCommandEffectPolicy.isExactNotAppliedRelease(durable.effect, claim)) {
            fail("native retry wake lost its exact NotApplied proof")
        }
        val notBeforeUnixMs = retryNotBefore(nowUnixMs, claim.attempt)
        retryScheduler.schedule(
            durable.effect.ticket(durable.authority.host.version),
            notBeforeUnixMs,
            claim.attempt,
        )
    }

    private fun retryNotBefore(nowUnixMs: Long, attempt: Long): Long {
        if (nowUnixMs <= 0 || attempt <= 0) fail("native retry delay input is invalid")
        val shift = (attempt - 1).coerceAtMost(MAX_RETRY_BACKOFF_SHIFT.toLong()).toInt()
        val delay = (BASE_RETRY_BACKOFF_MS shl shift).coerceAtMost(MAX_RETRY_BACKOFF_MS)
        if (nowUnixMs > Long.MAX_VALUE - delay) fail("native retry delay overflows")
        return nowUnixMs + delay
    }

    private fun wakeReadySuccessor(
        authorityHint: AndroidPlatformStateAuthority,
        claim: AndroidHostCommandEffectClaim,
    ): Boolean {
        val hinted = locate(authorityHint, claim)
        val hintedSuccessor = hinted.readySuccessor() ?: return false
        // The schedule call is another external boundary: bind it to the latest exact proof and
        // exact still-Ready successor rather than trusting the just-committed object.
        val durable = locate(repository.snapshotAuthority(), claim)
        if (!durable.effect.isExactSettlement(claim)) {
            fail("native successor wake lost its exact predecessor proof")
        }
        val successor = durable.readySuccessor()
            ?.takeIf { it.effectID == hintedSuccessor.effectID }
            ?: fail("native successor wake is stale")
        scheduler.schedule(successor.ticket(durable.authority.host.version))
        return true
    }

    private fun requireExactClaimedContext(
        located: Located,
        claim: AndroidHostCommandEffectClaim,
        nowUnixMs: Long,
    ) {
        val effect = located.effect
        if (
            !effect.matchesClaim(claim) ||
            nowUnixMs < effect.updatedUnixMs ||
            nowUnixMs >= claim.leaseUntilUnixMs ||
            located.command.state != AndroidHostCommandState.Running ||
            located.command.phase != AndroidHostCommandPhase.Dispatched ||
            located.authority.corruptTunnelSnapshot != null ||
            located.authority.permissionRequests.isNotEmpty()
        ) {
            fail("native effect claim is stale, expired, or not its exact durable owner")
        }
        when (claim.kind) {
            AndroidHostCommandEffectKind.StartNativeTunnel -> requireStartContext(located, claim)
            AndroidHostCommandEffectKind.ReloadNativeTunnel -> requireReloadContext(located, claim)
            AndroidHostCommandEffectKind.RollbackNativeTunnel -> requireRollbackContext(located, claim)
            AndroidHostCommandEffectKind.StopNativeTunnel -> requireStopContext(located, claim)
            AndroidHostCommandEffectKind.CleanupSupersededTunnel ->
                requireCleanupContext(located, claim)
            else -> fail("non-native effect reached native claim validation")
        }
    }

    private fun requireStartContext(
        located: Located,
        claim: AndroidHostCommandEffectClaim,
    ) {
        val desiredCursor = claim.desiredSession
        val desiredArtifact = claim.desiredArtifact
        val lifecycle = located.authority.host.artifactLifecycle
        val session = located.authority.tunnelSession
        val operation = located.command.ref.operation
        val commandTargetMatches = when (operation) {
            AndroidHostCommandOperation.StartTunnel -> located.command.targetSession == desiredCursor
            AndroidHostCommandOperation.RestoreNativeRuntime ->
                located.command.targetSession == lifecycle.transitionBaseCursor
            AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot ->
                located.command.targetSession == lifecycle.transitionBaseCursor
            else -> false
        }
        if (
            !commandTargetMatches ||
            desiredCursor == null ||
            desiredArtifact == null ||
            claim.appliedArtifact != null ||
            claim.cleanupTarget != null ||
            session?.phase != AndroidTunnelSessionPhase.Active ||
            session.cursor() != desiredCursor ||
            lifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Applying ||
            lifecycle.operation != AndroidTunnelArtifactLifecycleOperation.Start ||
            lifecycle.desired != AndroidTunnelArtifactOwner(desiredCursor, desiredArtifact)
        ) {
            fail("native Start does not bind its exact desired owner")
        }
    }

    private fun requireReloadContext(
        located: Located,
        claim: AndroidHostCommandEffectClaim,
    ) {
        val appliedCursor = claim.targetSession
        val desiredCursor = claim.desiredSession
        val appliedArtifact = claim.appliedArtifact
        val desiredArtifact = claim.desiredArtifact
        val lifecycle = located.authority.host.artifactLifecycle
        val session = located.authority.tunnelSession
        if (
            !located.command.ref.operation.isReloadOperation() ||
            located.command.targetSession != appliedCursor ||
            appliedCursor == null ||
            desiredCursor == null ||
            appliedArtifact == null ||
            desiredArtifact == null ||
            claim.cleanupTarget != null ||
            session?.phase != AndroidTunnelSessionPhase.Active ||
            session.cursor() != desiredCursor ||
            lifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Applying ||
            lifecycle.operation != AndroidTunnelArtifactLifecycleOperation.Reload ||
            lifecycle.applied != AndroidTunnelArtifactOwner(appliedCursor, appliedArtifact) ||
            lifecycle.desired != AndroidTunnelArtifactOwner(desiredCursor, desiredArtifact)
        ) {
            fail("native Reload does not bind both exact artifact owners")
        }
    }

    private fun requireStopContext(
        located: Located,
        claim: AndroidHostCommandEffectClaim,
    ) {
        val cleanupCursor = claim.cleanupTarget
        val stoppedCursor = claim.desiredSession
        val appliedArtifact = claim.appliedArtifact
        val lifecycle = located.authority.host.artifactLifecycle
        val session = located.authority.tunnelSession
        val owner = if (cleanupCursor != null && appliedArtifact != null) {
            AndroidTunnelArtifactOwner(cleanupCursor, appliedArtifact)
        } else {
            null
        }
        if (
            located.command.ref.operation != AndroidHostCommandOperation.StopTunnel ||
            located.command.targetSession != claim.targetSession ||
            claim.targetSession != cleanupCursor ||
            stoppedCursor == null ||
            claim.desiredArtifact != null ||
            owner == null ||
            session?.phase != AndroidTunnelSessionPhase.Stopped ||
            session.cursor() != stoppedCursor ||
            lifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Stopping ||
            lifecycle.durableCursor != stoppedCursor ||
            owner !in lifecycle.cleanupOwners
        ) {
            fail("native Stop does not bind its exact cleanup owner and stopped fence")
        }
    }

    private fun requireRollbackContext(
        located: Located,
        claim: AndroidHostCommandEffectClaim,
    ) {
        val failedCursor = claim.targetSession
        val restoredCursor = claim.desiredSession
        val restoredArtifact = claim.desiredArtifact
        val predecessor = located.failedReloadPredecessor(claim)
        val failedArtifact = predecessor.desiredArtifact
        val lifecycle = located.authority.host.artifactLifecycle
        val session = located.authority.tunnelSession
        if (
            !located.command.ref.operation.isReloadOperation() ||
            located.command.targetSession != restoredCursor ||
            failedCursor == null ||
            restoredCursor == null ||
            restoredArtifact == null ||
            failedArtifact == null ||
            claim.appliedArtifact != restoredArtifact ||
            claim.cleanupTarget != null ||
            predecessor.state != AndroidHostCommandEffectState.FailedTerminal ||
            predecessor.targetSession != restoredCursor ||
            predecessor.desiredSession != failedCursor ||
            predecessor.appliedArtifact != restoredArtifact ||
            session?.phase != AndroidTunnelSessionPhase.Active ||
            session.cursor() != failedCursor ||
            session.runtimeApply.state != AndroidRuntimeApplyState.Failed ||
            lifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Failed ||
            lifecycle.desired != AndroidTunnelArtifactOwner(failedCursor, failedArtifact) ||
            lifecycle.rollback != AndroidTunnelArtifactOwner(restoredCursor, restoredArtifact)
        ) {
            fail("native Rollback does not bind its exact failed and restored owners")
        }
    }

    private fun requireCleanupContext(
        located: Located,
        claim: AndroidHostCommandEffectClaim,
    ) {
        AndroidPlatformCleanupAuthorityTransitionPolicy.requireExecutableClaim(
            located.authority,
            claim,
        )
        val cleanupCursor = claim.cleanupTarget
        val artifact = claim.appliedArtifact
        val session = located.authority.tunnelSession
        val lifecycle = located.authority.host.artifactLifecycle
        val executionOwner = located.authority.host.lifecycleOwnership.executionOwner
        val owner = if (cleanupCursor != null && artifact != null) {
            AndroidTunnelArtifactOwner(cleanupCursor, artifact)
        } else {
            null
        }
        if (
            located.command.ref.operation != AndroidHostCommandOperation.StopTunnel ||
            claim.targetSession != cleanupCursor ||
            claim.desiredSession != null ||
            claim.desiredArtifact != null ||
            owner == null ||
            session?.phase != AndroidTunnelSessionPhase.Stopped ||
            lifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Stopping ||
            lifecycle.operation != AndroidTunnelArtifactLifecycleOperation.Stop ||
            lifecycle.durableCursor != session.cursor() ||
            owner !in lifecycle.cleanupOwners ||
            executionOwner == null ||
            executionOwner.command != located.command ||
            executionOwner.effects != located.history
        ) {
            fail("native Cleanup does not bind its exact Stop owner and stopped fence")
        }
    }

    private fun locate(
        authority: AndroidPlatformStateAuthority,
        claim: AndroidHostCommandEffectClaim,
    ): Located {
        val command = authority.host.commands[claim.commandRef.logicalID]
            ?.takeIf { it.ref == claim.commandRef }
            ?: fail("native claim command is absent or stale")
        val history = authority.host.effectHistories[claim.commandRef.logicalID]
            ?: fail("native claim history is absent")
        val index = history.indexOfFirst { it.effectID == claim.effectID }
        if (index < 0) fail("native claimed effect is absent")
        return Located(authority, command, history, index, history[index])
    }

    private fun AndroidHostCommandEffect.matchesClaim(
        claim: AndroidHostCommandEffectClaim,
    ): Boolean = state == AndroidHostCommandEffectState.Claimed && matchesClaimBase(claim)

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
            desiredArtifact == claim.desiredArtifact &&
            appliedArtifact == claim.appliedArtifact &&
            cleanupTarget == claim.cleanupTarget

    private fun AndroidHostCommandEffect.isExactSettlement(
        claim: AndroidHostCommandEffectClaim,
    ): Boolean =
        state in setOf(
            AndroidHostCommandEffectState.Succeeded,
            AndroidHostCommandEffectState.FailedTerminal,
        ) &&
            matchesClaimBase(claim) &&
            lastProof?.outcome == proofOutcome() &&
            lastProof.proofID == AndroidPlatformHostCommandIdentityPolicy.proofID(
                claim,
                proofOutcome(),
            )

    private fun AndroidHostCommandEffect.matchesExactProof(
        claim: AndroidHostCommandEffectClaim,
        proof: AndroidHostCommandEffectProof,
    ): Boolean {
        val record = lastProof ?: return false
        return proof.claim == claim &&
            isExactSettlement(claim) &&
            record.proofID == proof.proofID &&
            record.outcome == proof.outcome &&
            record.observedUnixMs == proof.observedUnixMs &&
            record.claimFingerprint == AndroidHostCommandEffectPolicy.claimFingerprint(claim) &&
            record.nativeRuntimeFenceFingerprint == proof.nativeRuntimeFence?.fingerprint() &&
            record.externalWitnessID == proof.externalWitnessID &&
            record.nativeOwnerObservation == proof.nativeOwnerObservation &&
            record.permissionGranted == proof.permissionGranted &&
            record.desiredArtifact == proof.desiredArtifact &&
            record.cleanupTarget == proof.cleanupTarget &&
            record.detail == proof.detail
    }

    private fun AndroidHostCommandEffect.proofOutcome() = when (state) {
        AndroidHostCommandEffectState.Succeeded -> AndroidHostCommandEffectProofOutcome.Succeeded
        AndroidHostCommandEffectState.FailedTerminal ->
            AndroidHostCommandEffectProofOutcome.FailedTerminal
        else -> fail("native effect is not durably settled")
    }

    private fun Located.failedReloadPredecessor(
        claim: AndroidHostCommandEffectClaim,
    ): AndroidHostCommandEffect {
        val predecessor = history.getOrNull(index - 1)
            ?: fail("native Rollback has no failed Reload predecessor")
        if (
            claim.kind != AndroidHostCommandEffectKind.RollbackNativeTunnel ||
            predecessor.ordinal + 1 != claim.ordinal ||
            predecessor.commandRef != claim.commandRef ||
            predecessor.kind != AndroidHostCommandEffectKind.ReloadNativeTunnel ||
            predecessor.state != AndroidHostCommandEffectState.FailedTerminal
        ) {
            fail("native Rollback predecessor is not its exact failed Reload")
        }
        return predecessor
    }

    private fun Located.readySuccessor(): AndroidHostCommandEffect? {
        val successor = history.getOrNull(index + 1) ?: return null
        if (
            successor.ordinal != effect.ordinal + 1 ||
            successor.commandRef != command.ref ||
            successor.state != AndroidHostCommandEffectState.Ready
        ) {
            return null
        }
        return successor
    }

    private fun AndroidHostCommandEffect.ticket(version: AndroidHostStateVersion) =
        AndroidPlatformStatePostCommitWorkTicket(
            committedHostStateVersion = version,
            commandRef = commandRef,
            effectID = effectID,
            kind = kind,
        )

    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(ref, revision, updatedAt)

    private fun strictUtf8(bytes: ByteArray): String = try {
        StandardCharsets.UTF_8.newDecoder()
            .onMalformedInput(CodingErrorAction.REPORT)
            .onUnmappableCharacter(CodingErrorAction.REPORT)
            .decode(ByteBuffer.wrap(bytes))
            .toString()
    } catch (failure: Throwable) {
        throw AndroidPlatformNativeOutboxException(
            "native artifact is not canonical UTF-8",
            failure,
        )
    }

    private fun requireWitness(value: String): String = value.takeIf(WITNESS_PATTERN::matches)
        ?: fail("native success witness is invalid")

    private fun AndroidPlatformNativeEffectOutcome.externalWitnessID(): String =
        when (this) {
            is AndroidPlatformNativeEffectOutcome.Succeeded -> externalWitnessID
            is AndroidPlatformNativeEffectOutcome.FailedTerminal -> externalWitnessID
            is AndroidPlatformNativeEffectOutcome.OutcomeUncertain,
            is AndroidPlatformNativeEffectOutcome.RetryableRejectedBeforeDispatch,
            -> fail("non-proof native outcome reached proof construction")
        }

    private fun canonicalDetail(value: String, fallback: String): String =
        AndroidRuntimeApplyOutcome.sanitizeError(value).ifBlank { fallback }

    private fun fail(message: String): Nothing = throw AndroidPlatformNativeOutboxException(message)

    private data class PreparedRequest(
        val request: AndroidPlatformNativeEffectRequest,
        val applied: AndroidPlatformTunnelSessionMaterialization?,
        val desired: AndroidPlatformTunnelSessionMaterialization?,
    )

    private data class Located(
        val authority: AndroidPlatformStateAuthority,
        val command: AndroidHostCommandRecord,
        val history: List<AndroidHostCommandEffect>,
        val index: Int,
        val effect: AndroidHostCommandEffect,
    )

    private class InvocationClock(
        private val source: AndroidPlatformNativeTimeSource,
    ) {
        private var lastUnixMs = 0L

        fun now(): Long {
            val observed = source.nowUnixMs()
            if (observed <= 0 || observed < lastUnixMs) {
                throw AndroidPlatformNativeOutboxException(
                    "native worker time source is non-positive or regressed",
                )
            }
            lastUnixMs = observed
            return observed
        }
    }

    private companion object {
        const val RESULT_JSON = "{}"
        const val ROLLBACK_TERMINAL_DETAIL =
            "native Reload failed; the previous artifact was restored"
        const val MAX_NOT_APPLIED_CAS_ATTEMPTS = 4
        const val BASE_RETRY_BACKOFF_MS = 250L
        const val MAX_RETRY_BACKOFF_MS = 30_000L
        const val MAX_RETRY_BACKOFF_SHIFT = 16
        const val NOT_APPLIED_REPLAY_DETAIL = "native effect was previously not dispatched"
        val WITNESS_PATTERN = Regex("[A-Za-z0-9._:/-]{1,256}")
        val SUPPORTED_INPUT_KINDS = setOf(
            AndroidHostCommandEffectKind.StartNativeTunnel,
            AndroidHostCommandEffectKind.ReloadNativeTunnel,
            AndroidHostCommandEffectKind.RollbackNativeTunnel,
            AndroidHostCommandEffectKind.StopNativeTunnel,
            AndroidHostCommandEffectKind.CleanupSupersededTunnel,
        )
    }
}

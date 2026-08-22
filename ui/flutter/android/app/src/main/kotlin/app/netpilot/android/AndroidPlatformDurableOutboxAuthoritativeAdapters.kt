package app.netpilot.android

import java.nio.ByteBuffer
import java.nio.charset.CodingErrorAction
import java.nio.charset.StandardCharsets

/**
 * One external boundary's authoritative answer for an exact retained outbox claim.
 *
 * These values are observations only. They cannot commit Host state, invent a native owner from
 * process liveness, or weaken the claim capability supplied in the request.
 */
internal sealed interface AndroidPlatformOutboxAuthoritativeObservation {
    val externalWitnessID: String

    data class Applied(
        override val externalWitnessID: String,
        val desiredArtifact: AndroidHostCommandEffectArtifact? = null,
        val cleanupTarget: AndroidTunnelSessionCursor? = null,
        val permissionGranted: Boolean? = null,
        val nativeRuntimeFence: AndroidPlatformNativeRuntimeCommitFence? = null,
    ) : AndroidPlatformOutboxAuthoritativeObservation

    data class NotApplied(
        override val externalWitnessID: String,
        val nativeRuntimeFence: AndroidPlatformNativeRuntimeCommitFence? = null,
    ) : AndroidPlatformOutboxAuthoritativeObservation

    data class FailedTerminal(
        override val externalWitnessID: String,
        val detail: String,
        val nativeOwnerObservation: AndroidHostCommandNativeOwnerObservation? = null,
        val nativeRuntimeFence: AndroidPlatformNativeRuntimeCommitFence? = null,
    ) : AndroidPlatformOutboxAuthoritativeObservation

    data class StillUnknown(
        override val externalWitnessID: String,
        val detail: String,
        val nativeRuntimeFence: AndroidPlatformNativeRuntimeCommitFence? = null,
    ) : AndroidPlatformOutboxAuthoritativeObservation

    /** The dispatch process is gone and no physical native owner from that epoch can survive. */
    data class RuntimeLost(
        override val externalWitnessID: String,
        val detail: String,
        val nativeRuntimeFence: AndroidPlatformNativeRuntimeCommitFence? = null,
    ) : AndroidPlatformOutboxAuthoritativeObservation
}

/** Narrow injectable boundary used by one effect kind. */
internal fun interface AndroidPlatformOutboxKindAuthoritativeObservationPort {
    fun observe(
        request: AndroidPlatformOutboxObservationRequest,
    ): AndroidPlatformOutboxAuthoritativeObservation
}

/**
 * The native Service/runtime currently has no durable API that can prove an exact owner after a
 * process boundary. Production may inject such an API here later; until then the unavailable port
 * below reports only lack of evidence and can never produce Applied/NotApplied.
 */
internal fun interface AndroidPlatformNativeRuntimeAuthoritativeObservationPort {
    fun observe(
        request: AndroidPlatformOutboxObservationRequest,
    ): AndroidPlatformOutboxAuthoritativeObservation
}

internal class AndroidPlatformNativeRuntimeObservationAdapter(
    private val native: AndroidPlatformNativeRuntimeAuthoritativeObservationPort,
) : AndroidPlatformOutboxKindAuthoritativeObservationPort {
    override fun observe(
        request: AndroidPlatformOutboxObservationRequest,
    ): AndroidPlatformOutboxAuthoritativeObservation {
        if (request.effect.kind !in NATIVE_KINDS) {
            throw AndroidPlatformOutboxAuthoritativeAdapterException(
                "native observation adapter received a non-native effect",
            )
        }
        return native.observe(request)
    }

    private companion object {
        val NATIVE_KINDS = setOf(
            AndroidHostCommandEffectKind.StartNativeTunnel,
            AndroidHostCommandEffectKind.ReloadNativeTunnel,
            AndroidHostCommandEffectKind.RollbackNativeTunnel,
            AndroidHostCommandEffectKind.StopNativeTunnel,
            AndroidHostCommandEffectKind.CleanupSupersededTunnel,
        )
    }
}

/** Truthful production fallback: the boundary is unavailable, so the result remains Unknown. */
internal class AndroidPlatformUnavailableOutboxObservationPort(
    private val boundaryID: String,
) : AndroidPlatformOutboxKindAuthoritativeObservationPort {
    init {
        require(BOUNDARY_PATTERN.matches(boundaryID)) {
            "unavailable observation boundary ID is invalid"
        }
    }

    override fun observe(
        request: AndroidPlatformOutboxObservationRequest,
    ): AndroidPlatformOutboxAuthoritativeObservation =
        AndroidPlatformOutboxAuthoritativeObservation.StillUnknown(
            externalWitnessID = "observer-unavailable:$boundaryID",
            detail = "authoritative $boundaryID observation is unavailable",
        )

    private companion object {
        val BOUNDARY_PATTERN = Regex("[a-z0-9._/-]{1,96}")
    }
}

/** Explicit nine-kind observation wiring; adding an enum value becomes a construction failure. */
internal data class AndroidPlatformOutboxAuthoritativeObservationPorts(
    val prepareStartArtifact: AndroidPlatformOutboxKindAuthoritativeObservationPort,
    val prepareTunnelPreferencesArtifact: AndroidPlatformOutboxKindAuthoritativeObservationPort,
    val requestVpnPermission: AndroidPlatformOutboxKindAuthoritativeObservationPort,
    val startNativeTunnel: AndroidPlatformOutboxKindAuthoritativeObservationPort,
    val reloadNativeTunnel: AndroidPlatformOutboxKindAuthoritativeObservationPort,
    val rollbackNativeTunnel: AndroidPlatformOutboxKindAuthoritativeObservationPort,
    val stopNativeTunnel: AndroidPlatformOutboxKindAuthoritativeObservationPort,
    val cleanupSupersededTunnel: AndroidPlatformOutboxKindAuthoritativeObservationPort,
    val publishNotification: AndroidPlatformOutboxKindAuthoritativeObservationPort,
) {
    /** Replaces exactly the five native routes with one real runtime owner-observation boundary. */
    fun withNativeRuntime(
        native: AndroidPlatformNativeRuntimeAuthoritativeObservationPort,
    ): AndroidPlatformOutboxAuthoritativeObservationPorts {
        val adapter = AndroidPlatformNativeRuntimeObservationAdapter(native)
        return copy(
            startNativeTunnel = adapter,
            reloadNativeTunnel = adapter,
            rollbackNativeTunnel = adapter,
            stopNativeTunnel = adapter,
            cleanupSupersededTunnel = adapter,
        )
    }

    internal fun exactMap(): Map<AndroidHostCommandEffectKind, AndroidPlatformOutboxKindAuthoritativeObservationPort> =
        linkedMapOf(
            AndroidHostCommandEffectKind.PrepareStartArtifact to prepareStartArtifact,
            AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact to
                prepareTunnelPreferencesArtifact,
            AndroidHostCommandEffectKind.RequestVpnPermission to requestVpnPermission,
            AndroidHostCommandEffectKind.StartNativeTunnel to startNativeTunnel,
            AndroidHostCommandEffectKind.ReloadNativeTunnel to reloadNativeTunnel,
            AndroidHostCommandEffectKind.RollbackNativeTunnel to rollbackNativeTunnel,
            AndroidHostCommandEffectKind.StopNativeTunnel to stopNativeTunnel,
            AndroidHostCommandEffectKind.CleanupSupersededTunnel to cleanupSupersededTunnel,
            AndroidHostCommandEffectKind.PublishNotification to publishNotification,
        ).also(::requireExactKinds)

    companion object {
        /**
         * Safe production composition until real external ledgers are injected. Every kind remains
         * observable as StillUnknown; none claims that native/framework/Core work did or did not run.
         */
        fun failClosed(): AndroidPlatformOutboxAuthoritativeObservationPorts {
            fun unavailable(kind: AndroidHostCommandEffectKind) =
                AndroidPlatformUnavailableOutboxObservationPort(kind.wireValue)
            return AndroidPlatformOutboxAuthoritativeObservationPorts(
                prepareStartArtifact = unavailable(AndroidHostCommandEffectKind.PrepareStartArtifact),
                prepareTunnelPreferencesArtifact =
                    unavailable(AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact),
                requestVpnPermission = unavailable(AndroidHostCommandEffectKind.RequestVpnPermission),
                startNativeTunnel = unavailable(AndroidHostCommandEffectKind.StartNativeTunnel),
                reloadNativeTunnel = unavailable(AndroidHostCommandEffectKind.ReloadNativeTunnel),
                rollbackNativeTunnel = unavailable(AndroidHostCommandEffectKind.RollbackNativeTunnel),
                stopNativeTunnel = unavailable(AndroidHostCommandEffectKind.StopNativeTunnel),
                cleanupSupersededTunnel =
                    unavailable(AndroidHostCommandEffectKind.CleanupSupersededTunnel),
                publishNotification = unavailable(AndroidHostCommandEffectKind.PublishNotification),
            )
        }
    }
}

/** Converts external observations into exact claim-bound proofs for all nine effect kinds. */
internal class AndroidPlatformNineKindOutboxAuthoritativeObserver(
    ports: AndroidPlatformOutboxAuthoritativeObservationPorts,
) : AndroidPlatformOutboxSideEffectObservationPort {
    private val ports = ports.exactMap()

    override fun observe(
        request: AndroidPlatformOutboxObservationRequest,
    ): AndroidHostCommandEffectProof {
        requireObservationRequest(request)
        val observation = requireNotNull(ports[request.effect.kind]) {
            "authoritative observation kind is not wired"
        }.observe(request)
        val claim = request.effect.retainedClaim()
        val proof = when (request.reason) {
            AndroidPlatformOutboxObservationReason.ExpiredClaim -> {
                // Even an Applied answer must cross the durable Unknown fence before it may settle.
                // The next loop re-observes the boundary against the committed Unknown.
                unknownProof(
                    claim = claim,
                    witness = observation.externalWitnessID,
                    detail = when (observation) {
                        is AndroidPlatformOutboxAuthoritativeObservation.StillUnknown ->
                            observation.detail
                        is AndroidPlatformOutboxAuthoritativeObservation.RuntimeLost ->
                            observation.detail
                        else ->
                            "expired claim outcome requires a separate authoritative resolution pass"
                    },
                    nowUnixMs = request.nowUnixMs,
                )
            }
            AndroidPlatformOutboxObservationReason.ResolveUnknown,
            AndroidPlatformOutboxObservationReason.SupersededProcessClaim,
            -> resolutionProof(claim, observation, request.nowUnixMs)
        }
        validateProofForRequest(request, proof)
        return proof
    }

    private fun requireObservationRequest(request: AndroidPlatformOutboxObservationRequest) {
        if (request.nowUnixMs <= 0) fail("authoritative observation time is not positive")
        when (request.reason) {
            AndroidPlatformOutboxObservationReason.ExpiredClaim -> if (
                request.supersedingProcessEpoch != null ||
                request.effect.state != AndroidHostCommandEffectState.Claimed ||
                request.nowUnixMs < requireNotNull(request.effect.leaseUntilUnixMs)
            ) {
                fail("expired observation does not bind an expired Claimed effect")
            }
            AndroidPlatformOutboxObservationReason.ResolveUnknown -> if (
                request.supersedingProcessEpoch != null ||
                request.effect.state != AndroidHostCommandEffectState.Unknown
            ) {
                fail("resolution observation does not bind an Unknown effect")
            }
            AndroidPlatformOutboxObservationReason.SupersededProcessClaim -> {
                val currentEpoch = request.supersedingProcessEpoch
                    ?: fail("superseded-process observation omitted the current process epoch")
                val claimEpoch = runCatching {
                    AndroidPlatformNativeRuntimeProcessEpoch.fromLeaseOwner(
                        request.effect.leaseOwner
                            ?: fail("superseded-process claim omitted its lease owner"),
                    )
                }.getOrElse {
                    fail("superseded-process claim owner has no process epoch")
                }
                if (
                    request.effect.kind !in NATIVE_EFFECT_KINDS ||
                    request.effect.state != AndroidHostCommandEffectState.Claimed ||
                    request.nowUnixMs >= requireNotNull(request.effect.leaseUntilUnixMs) ||
                    claimEpoch == currentEpoch
                ) {
                    fail("superseded-process observation does not bind an old active native claim")
                }
            }
        }
    }

    private fun resolutionProof(
        claim: AndroidHostCommandEffectClaim,
        observation: AndroidPlatformOutboxAuthoritativeObservation,
        nowUnixMs: Long,
    ): AndroidHostCommandEffectProof = when (observation) {
        is AndroidPlatformOutboxAuthoritativeObservation.Applied -> proof(
            claim = claim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            nowUnixMs = nowUnixMs,
            witness = observation.externalWitnessID,
            desiredArtifact = observation.desiredArtifact,
            cleanupTarget = observation.cleanupTarget,
            permissionGranted = observation.permissionGranted,
            nativeRuntimeFence = observation.nativeRuntimeFence,
        )
        is AndroidPlatformOutboxAuthoritativeObservation.NotApplied -> proof(
            claim = claim,
            outcome = AndroidHostCommandEffectProofOutcome.NotApplied,
            nowUnixMs = nowUnixMs,
            witness = observation.externalWitnessID,
            nativeRuntimeFence = observation.nativeRuntimeFence,
        )
        is AndroidPlatformOutboxAuthoritativeObservation.FailedTerminal -> proof(
            claim = claim,
            outcome = AndroidHostCommandEffectProofOutcome.FailedTerminal,
            nowUnixMs = nowUnixMs,
            witness = observation.externalWitnessID,
            nativeOwnerObservation = observation.nativeOwnerObservation,
            detail = observation.detail,
            nativeRuntimeFence = observation.nativeRuntimeFence,
        )
        is AndroidPlatformOutboxAuthoritativeObservation.StillUnknown -> unknownProof(
            claim = claim,
            witness = observation.externalWitnessID,
            detail = observation.detail,
            nowUnixMs = nowUnixMs,
        )
        is AndroidPlatformOutboxAuthoritativeObservation.RuntimeLost -> proof(
            claim = claim,
            outcome = AndroidHostCommandEffectProofOutcome.RuntimeLost,
            nowUnixMs = nowUnixMs,
            witness = observation.externalWitnessID,
            detail = observation.detail,
            nativeRuntimeFence = observation.nativeRuntimeFence,
        )
    }

    private fun unknownProof(
        claim: AndroidHostCommandEffectClaim,
        witness: String,
        detail: String,
        nowUnixMs: Long,
    ) = proof(
        claim = claim,
        outcome = AndroidHostCommandEffectProofOutcome.Unknown,
        nowUnixMs = nowUnixMs,
        witness = witness,
        detail = detail,
    )

    private fun proof(
        claim: AndroidHostCommandEffectClaim,
        outcome: AndroidHostCommandEffectProofOutcome,
        nowUnixMs: Long,
        witness: String,
        nativeOwnerObservation: AndroidHostCommandNativeOwnerObservation? = null,
        desiredArtifact: AndroidHostCommandEffectArtifact? = null,
        cleanupTarget: AndroidTunnelSessionCursor? = null,
        permissionGranted: Boolean? = null,
        detail: String? = null,
        nativeRuntimeFence: AndroidPlatformNativeRuntimeCommitFence? = null,
    ) = AndroidHostCommandEffectProof(
        proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(claim, outcome),
        claim = claim,
        outcome = outcome,
        observedUnixMs = nowUnixMs,
        nativeOwnerObservation = nativeOwnerObservation,
        desiredArtifact = desiredArtifact,
        cleanupTarget = cleanupTarget,
        permissionGranted = permissionGranted,
        externalWitnessID = witness,
        detail = detail,
        nativeRuntimeFence = nativeRuntimeFence,
    )

    private fun validateProofForRequest(
        request: AndroidPlatformOutboxObservationRequest,
        proof: AndroidHostCommandEffectProof,
    ) {
        when (request.reason) {
            AndroidPlatformOutboxObservationReason.ExpiredClaim ->
                AndroidHostCommandEffectPolicy.expireClaimToUnknown(
                    request.effect,
                    proof,
                    request.nowUnixMs,
                )
            AndroidPlatformOutboxObservationReason.ResolveUnknown -> if (
                proof.outcome == AndroidHostCommandEffectProofOutcome.Unknown
            ) {
                AndroidHostCommandEffectPolicy.validateStillUnknownObservation(
                    request.effect,
                    proof,
                    request.nowUnixMs,
                )
            } else {
                AndroidHostCommandEffectPolicy.resolveUnknown(
                    request.effect,
                    proof,
                    request.nowUnixMs,
                )
            }
            AndroidPlatformOutboxObservationReason.SupersededProcessClaim -> {
                val currentEpoch = requireNotNull(request.supersedingProcessEpoch)
                if (proof.outcome == AndroidHostCommandEffectProofOutcome.Unknown) {
                    AndroidHostCommandEffectPolicy
                        .validateSupersededProcessStillUnknownObservation(
                            effect = request.effect,
                            proof = proof,
                            currentProcessEpoch = currentEpoch,
                            nowUnixMs = request.nowUnixMs,
                        )
                } else {
                    AndroidHostCommandEffectPolicy.resolveSupersededProcessClaim(
                        effect = request.effect,
                        proof = proof,
                        currentProcessEpoch = currentEpoch,
                        nowUnixMs = request.nowUnixMs,
                    )
                }
            }
        }
    }

    private fun fail(message: String): Nothing =
        throw AndroidPlatformOutboxAuthoritativeAdapterException(message)

    private companion object {
        val NATIVE_EFFECT_KINDS = setOf(
            AndroidHostCommandEffectKind.StartNativeTunnel,
            AndroidHostCommandEffectKind.ReloadNativeTunnel,
            AndroidHostCommandEffectKind.RollbackNativeTunnel,
            AndroidHostCommandEffectKind.StopNativeTunnel,
            AndroidHostCommandEffectKind.CleanupSupersededTunnel,
        )
    }
}

/**
 * Full-Authority resolver shared by the nine-kind observation adapter.
 *
 * It never observes external state. Storage-backed artifact bytes are frozen by [prepare] before
 * the Repository actor; projection and resolution consume only that immutable preparation, a
 * policy-validated proof, and the exact command/owner fences in the request.
 */
internal class AndroidPlatformPolicyOutboxAuthoritativeResolver(
    private val repository: AndroidPlatformStateRepository,
) : AndroidPlatformOutboxAuthoritativeResolver {
    override fun prepare(
        request: AndroidPlatformOutboxAuthoritativePreparationRequest,
    ): AndroidPlatformOutboxAuthoritativePreparation {
        val requirements = materializationRequirements(request)
        if (requirements.isEmpty()) {
            return AndroidPlatformOutboxAuthoritativePreparation.None
        }
        val session = request.current.tunnelSession
            ?: fail("authoritative resolution has no tunnel session projection")
        val configByContent = linkedMapOf<AndroidTunnelArtifactContentIdentity, String>()
        requirements.forEach { requirement ->
            val descriptor = requirement.descriptor
            if (descriptor.content in configByContent) {
                return@forEach
            }
            val config = if (
                session.authorityCursor() == requirement.cursor &&
                session.configHash == descriptor.sha256 &&
                session.configCoreStateVersion == descriptor.sourceStateVersion &&
                session.smartRouting == descriptor.smartRouting
            ) {
                session.config ?: fail("authoritative tunnel session omitted its config bytes")
            } else {
                val bytes = repository.readArtifact(descriptor.content)
                    ?: fail("authoritative resolution artifact bytes are absent")
                strictUtf8(bytes)
            }
            configByContent[descriptor.content] = config
        }
        val logicalID = request.effect.commandRef.logicalID
        return AndroidPlatformOutboxAuthoritativePreparation.Prepared(
            logicalID = logicalID,
            command = request.current.host.commands[logicalID],
            effectHistory = request.current.host.effectHistories[logicalID].orEmpty().toList(),
            artifactLifecycle = request.current.host.artifactLifecycle,
            tunnelSession = session,
            configByContent = configByContent.toMap(),
        )
    }

    override fun projectExpiredClaim(
        request: AndroidPlatformOutboxExpiredClaimProjectionRequest,
    ): AndroidPlatformStateAuthority {
        val transition = when (request.proof.claim.kind) {
            AndroidHostCommandEffectKind.StartNativeTunnel ->
                AndroidPlatformStateAuthorityTransitionPolicy.expireNativeStartToUnknown(
                    current = request.current,
                    unknownProof = request.proof,
                    desired = materialization(
                        request,
                        requireNotNull(request.proof.claim.desiredSession),
                        requireNotNull(request.proof.claim.desiredArtifact),
                    ),
                    nowUnixMs = request.nowUnixMs,
                )
            AndroidHostCommandEffectKind.ReloadNativeTunnel ->
                AndroidPlatformReloadAuthorityTransitionPolicy.expireNativeReloadToUnknown(
                    current = request.current,
                    unknownProof = request.proof,
                    applied = materialization(
                        request,
                        requireNotNull(request.proof.claim.targetSession),
                        requireNotNull(request.proof.claim.appliedArtifact),
                    ),
                    desired = materialization(
                        request,
                        requireNotNull(request.proof.claim.desiredSession),
                        requireNotNull(request.proof.claim.desiredArtifact),
                    ),
                    nowUnixMs = request.nowUnixMs,
                )
            else -> return request.current.copy(
                host = request.hostCandidate.next,
                dedupeFloorUnixMs = request.hostCandidate.next.dedupeFloorUnixMs,
            )
        }
        val committed = transition as? AndroidPlatformStateAuthorityTransition.Commit
            ?: fail("expired claim projection unexpectedly replayed")
        if (committed.transaction.authority.host != request.hostCandidate.next) {
            fail("expired claim policy changed the exact aggregate candidate")
        }
        return committed.transaction.authority
    }

    override fun resolveUnknown(
        request: AndroidPlatformOutboxResolutionRequest,
    ): AndroidPlatformStateAuthorityTransition {
        if (request.proof.outcome == AndroidHostCommandEffectProofOutcome.NotApplied) {
            return resolveNotApplied(request)
        }
        if (request.proof.outcome == AndroidHostCommandEffectProofOutcome.RuntimeLost) {
            return resolveRuntimeLost(request)
        }
        return when (request.effect.kind) {
            AndroidHostCommandEffectKind.PrepareStartArtifact -> resolveStartPreparation(request)
            AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact ->
                resolveReloadPreparation(request)
            AndroidHostCommandEffectKind.RequestVpnPermission -> resolvePermission(request)
            AndroidHostCommandEffectKind.StartNativeTunnel -> resolveNativeStart(request)
            AndroidHostCommandEffectKind.ReloadNativeTunnel -> resolveNativeReload(request)
            AndroidHostCommandEffectKind.RollbackNativeTunnel -> resolveNativeRollback(request)
            AndroidHostCommandEffectKind.StopNativeTunnel -> resolveNativeStop(request)
            AndroidHostCommandEffectKind.CleanupSupersededTunnel ->
                AndroidPlatformCleanupAuthorityTransitionPolicy.settleCleanup(
                    request.current,
                    request.proof,
                    request.nowUnixMs,
                )
            AndroidHostCommandEffectKind.PublishNotification -> resolveNotification(request)
        }
    }

    override fun resolveSupersededProcessClaim(
        request: AndroidPlatformOutboxResolutionRequest,
    ): AndroidPlatformStateAuthorityTransition {
        val currentEpoch = request.supersedingProcessEpoch
            ?: fail("superseded-process resolution omitted the current process epoch")
        return when (request.proof.outcome) {
            AndroidHostCommandEffectProofOutcome.RuntimeLost -> {
                val candidate = AndroidHostDurableAggregatePolicy
                    .resolveSupersededProcessRuntimeLost(
                        aggregate = request.current.host,
                        effectID = request.effect.effectID,
                        proof = request.proof,
                        currentProcessEpoch = currentEpoch,
                        nowUnixMs = request.nowUnixMs,
                    )
                projectRuntimeLost(request, candidate)
            }
            AndroidHostCommandEffectProofOutcome.FailedTerminal -> {
                if (
                    request.effect.kind != AndroidHostCommandEffectKind.StartNativeTunnel ||
                    request.effect.commandRef.operation != AndroidHostCommandOperation.StartTunnel
                ) {
                    fail("superseded-process terminal failure belongs to a non-user Start")
                }
                resolveNativeStart(request)
            }
            AndroidHostCommandEffectProofOutcome.Succeeded -> when (request.effect.kind) {
                AndroidHostCommandEffectKind.StopNativeTunnel -> resolveNativeStop(request)
                AndroidHostCommandEffectKind.CleanupSupersededTunnel ->
                    AndroidPlatformCleanupAuthorityTransitionPolicy.settleCleanup(
                        request.current,
                        request.proof,
                        request.nowUnixMs,
                    )
                else -> fail("superseded-process success belongs to a non-cleanup native effect")
            }
            else -> fail("superseded-process resolution returned an unsupported outcome")
        }
    }

    private fun resolveNotApplied(
        request: AndroidPlatformOutboxResolutionRequest,
    ): AndroidPlatformStateAuthorityTransition {
        val candidate = AndroidHostDurableAggregatePolicy.resolveUnknownNotApplied(
            aggregate = request.current.host,
            effectID = request.effect.effectID,
            proof = request.proof,
            nowUnixMs = request.nowUnixMs,
        )
        val next = if (request.effect.kind in NATIVE_APPLY_KINDS) {
            val session = request.current.tunnelSession
                ?: fail("native NotApplied reconciliation lost its desired session")
            val desired = request.effect.desiredArtifact
                ?: fail("native NotApplied reconciliation lost its desired artifact")
            if (session.authorityCursor() != request.effect.desiredSession) {
                fail("native NotApplied reconciliation changed its desired session cursor")
            }
            request.current.copy(
                host = candidate.next,
                dedupeFloorUnixMs = candidate.next.dedupeFloorUnixMs,
                tunnelSession = session.copy(
                    runtimeApply = AndroidRuntimeApplyOutcome.pending(
                        desired.sourceStateVersion,
                        request.effect.appliedArtifact?.sourceStateVersion,
                    ),
                ),
            )
        } else {
            request.current.copy(
                host = candidate.next,
                dedupeFloorUnixMs = candidate.next.dedupeFloorUnixMs,
            )
        }
        return commit(request.current, candidate, next, wake = true, request.effect)
    }

    private fun resolveRuntimeLost(
        request: AndroidPlatformOutboxResolutionRequest,
    ): AndroidPlatformStateAuthorityTransition {
        if (request.effect.kind !in RUNTIME_LOSS_RETRY_KINDS) {
            fail("RuntimeLost proof is not valid for this effect kind")
        }
        val candidate = AndroidHostDurableAggregatePolicy.resolveUnknownRuntimeLost(
            aggregate = request.current.host,
            effectID = request.effect.effectID,
            proof = request.proof,
            nowUnixMs = request.nowUnixMs,
        )
        return projectRuntimeLost(request, candidate)
    }

    private fun projectRuntimeLost(
        request: AndroidPlatformOutboxResolutionRequest,
        candidate: AndroidHostDurableCasCandidate,
    ): AndroidPlatformStateAuthorityTransition {
        val session = request.current.tunnelSession
            ?: fail("runtime-loss reconciliation lost its active tunnel session")
        val desired = request.effect.desiredArtifact
            ?: fail("runtime-loss reconciliation lost its desired artifact")
        val nextSession = if (request.effect.kind in NATIVE_APPLY_KINDS) {
            session.copy(
                runtimeApply = AndroidRuntimeApplyOutcome.pending(
                    targetCoreStateVersion = desired.sourceStateVersion,
                    appliedCoreStateVersion = null,
                ),
            )
        } else {
            session
        }
        val next = request.current.copy(
            host = candidate.next,
            dedupeFloorUnixMs = candidate.next.dedupeFloorUnixMs,
            tunnelSession = nextSession,
        )
        return commit(request.current, candidate, next, wake = true, request.effect)
    }

    private fun resolveStartPreparation(
        request: AndroidPlatformOutboxResolutionRequest,
    ): AndroidPlatformStateAuthorityTransition {
        if (request.proof.outcome != AndroidHostCommandEffectProofOutcome.FailedTerminal) {
            fail("Start preparation success cannot be reconstructed without exact artifact bytes and route")
        }
        return AndroidPlatformStateAuthorityTransitionPolicy.rejectStartPreparation(
            current = request.current,
            prepareProof = request.proof,
            commandFence = command(request),
            error = terminalError(request, AndroidHostCommandErrorCode.FailedPrecondition),
            nowUnixMs = request.nowUnixMs,
        )
    }

    private fun resolveReloadPreparation(
        request: AndroidPlatformOutboxResolutionRequest,
    ): AndroidPlatformStateAuthorityTransition {
        if (request.proof.outcome != AndroidHostCommandEffectProofOutcome.FailedTerminal) {
            fail("Reload preparation success cannot be reconstructed without exact artifact bytes")
        }
        return AndroidPlatformReloadAuthorityTransitionPolicy.rejectPreparation(
            current = request.current,
            prepareProof = request.proof,
            applied = materialization(
                request,
                requireNotNull(request.effect.targetSession),
                requireNotNull(request.effect.appliedArtifact),
            ),
            commandFence = command(request),
            error = terminalError(request, AndroidHostCommandErrorCode.FailedPrecondition),
            nowUnixMs = request.nowUnixMs,
        )
    }

    private fun resolvePermission(
        request: AndroidPlatformOutboxResolutionRequest,
    ): AndroidPlatformStateAuthorityTransition {
        if (request.proof.outcome != AndroidHostCommandEffectProofOutcome.Succeeded) {
            fail("VPN permission reconciliation requires a persisted granted/denied decision")
        }
        val granted = request.proof.permissionGranted
            ?: fail("VPN permission reconciliation omitted its exact framework decision")
        val desired = materialization(
            request,
            requireNotNull(request.effect.desiredSession),
            requireNotNull(request.effect.desiredArtifact),
        )
        return if (granted) {
            AndroidPlatformStateAuthorityTransitionPolicy.grantVpnPermission(
                current = request.current,
                permissionProof = request.proof,
                desired = desired,
                startNativeEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(
                    request.effect.commandRef,
                    request.effect.ordinal + 1,
                ),
                nowUnixMs = request.nowUnixMs,
            )
        } else {
            AndroidPlatformStateAuthorityTransitionPolicy.rejectVpnPermission(
                current = request.current,
                permissionProof = request.proof,
                desired = desired,
                stoppedCursor = AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
                    request.effect.commandRef,
                    desired.cursor,
                    request.nowUnixMs,
                ),
                commandFence = command(request),
                error = AndroidHostCommandError(
                    AndroidHostCommandErrorCode.PermissionDenied,
                    "VPN permission was denied or cancelled",
                    retryable = false,
                ),
                nowUnixMs = request.nowUnixMs,
            )
        }
    }

    private fun resolveNativeStart(
        request: AndroidPlatformOutboxResolutionRequest,
    ): AndroidPlatformStateAuthorityTransition {
        val desired = materialization(
            request,
            requireNotNull(request.effect.desiredSession),
            requireNotNull(request.effect.desiredArtifact),
        )
        return if (request.proof.outcome == AndroidHostCommandEffectProofOutcome.Succeeded) {
            AndroidPlatformStateAuthorityTransitionPolicy.completeNativeStartSuccess(
                request.current,
                request.proof,
                desired,
                command(request),
                RESULT_JSON,
                request.nowUnixMs,
            )
        } else {
            AndroidPlatformNativeFailureAuthorityTransitionPolicy.failStartNotApplied(
                current = request.current,
                proof = request.proof,
                desired = desired,
                stoppedCursor = AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
                    request.effect.commandRef,
                    desired.cursor,
                    request.nowUnixMs,
                ),
                nowUnixMs = request.nowUnixMs,
            )
        }
    }

    private fun resolveNativeReload(
        request: AndroidPlatformOutboxResolutionRequest,
    ): AndroidPlatformStateAuthorityTransition {
        val applied = materialization(
            request,
            requireNotNull(request.effect.targetSession),
            requireNotNull(request.effect.appliedArtifact),
        )
        val desired = materialization(
            request,
            requireNotNull(request.effect.desiredSession),
            requireNotNull(request.effect.desiredArtifact),
        )
        return if (request.proof.outcome == AndroidHostCommandEffectProofOutcome.Succeeded) {
            AndroidPlatformReloadAuthorityTransitionPolicy.completeNativeReloadSuccess(
                request.current,
                request.proof,
                applied,
                desired,
                command(request),
                RESULT_JSON,
                request.nowUnixMs,
            )
        } else {
            AndroidPlatformReloadAuthorityTransitionPolicy.failNativeReloadAndEnqueueRollback(
                current = request.current,
                nativeProof = request.proof,
                applied = applied,
                desired = desired,
                commandFence = command(request),
                rollbackEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(
                    request.effect.commandRef,
                    request.effect.ordinal + 1,
                ),
                nowUnixMs = request.nowUnixMs,
            )
        }
    }

    private fun resolveNativeRollback(
        request: AndroidPlatformOutboxResolutionRequest,
    ): AndroidPlatformStateAuthorityTransition {
        val history = request.current.host.effectHistories[request.effect.commandRef.logicalID]
            ?: fail("native Rollback history is absent")
        val index = history.indexOfFirst { it.effectID == request.effect.effectID }
        val failedReload = history.getOrNull(index - 1)
            ?.takeIf { it.kind == AndroidHostCommandEffectKind.ReloadNativeTunnel }
            ?: fail("native Rollback predecessor is absent")
        val restored = materialization(
            request,
            requireNotNull(request.effect.desiredSession),
            requireNotNull(request.effect.desiredArtifact),
        )
        val failed = materialization(
            request,
            requireNotNull(request.effect.targetSession),
            requireNotNull(failedReload.desiredArtifact),
        )
        return if (request.proof.outcome == AndroidHostCommandEffectProofOutcome.Succeeded) {
            AndroidPlatformReloadAuthorityTransitionPolicy.completeNativeRollbackSuccess(
                current = request.current,
                rollbackProof = request.proof,
                applied = restored,
                desired = failed,
                commandFence = command(request),
                error = AndroidHostCommandError(
                    AndroidHostCommandErrorCode.Internal,
                    failedReload.detail ?: "native Reload failed and was rolled back",
                    retryable = false,
                ),
                nowUnixMs = request.nowUnixMs,
            )
        } else {
            AndroidPlatformReloadAuthorityTransitionPolicy.completeNativeRollbackFailure(
                request.current,
                request.proof,
                restored,
                failed,
                command(request),
                request.nowUnixMs,
            )
        }
    }

    private fun resolveNativeStop(
        request: AndroidPlatformOutboxResolutionRequest,
    ): AndroidPlatformStateAuthorityTransition =
        if (request.proof.outcome == AndroidHostCommandEffectProofOutcome.Succeeded) {
            AndroidPlatformStopAuthorityTransitionPolicy.completeNativeStopSuccess(
                request.current,
                request.proof,
                command(request),
                request.nowUnixMs,
            )
        } else {
            AndroidPlatformNativeFailureAuthorityTransitionPolicy.failStopOwnerRetained(
                request.current,
                request.proof,
                request.nowUnixMs,
            )
        }

    private fun resolveNotification(
        request: AndroidPlatformOutboxResolutionRequest,
    ): AndroidPlatformStateAuthorityTransition {
        val error = if (request.proof.outcome == AndroidHostCommandEffectProofOutcome.FailedTerminal) {
            terminalError(request, AndroidHostCommandErrorCode.Unavailable)
        } else {
            null
        }
        val candidate = AndroidHostDurableAggregatePolicy.settleAndComplete(
            aggregate = request.current.host,
            effectID = request.effect.effectID,
            proof = request.proof,
            expectedCommand = command(request),
            resultJSON = RESULT_JSON.takeIf { error == null },
            error = error,
            nowUnixMs = request.nowUnixMs,
        )
        return commit(
            request.current,
            candidate,
            request.current.copy(
                host = candidate.next,
                dedupeFloorUnixMs = candidate.next.dedupeFloorUnixMs,
            ),
            wake = false,
            request.effect,
        )
    }

    private fun command(
        request: AndroidPlatformOutboxResolutionRequest,
    ): AndroidHostCommandRecord = request.current.host.commands[request.effect.commandRef.logicalID]
        ?.takeIf { it.ref == request.effect.commandRef }
        ?: fail("authoritative resolution command fence is absent")

    private fun terminalError(
        request: AndroidPlatformOutboxResolutionRequest,
        code: AndroidHostCommandErrorCode,
    ) = AndroidHostCommandError(
        code,
        request.proof.detail ?: fail("terminal authoritative proof omitted its detail"),
        retryable = false,
    )

    private fun commit(
        current: AndroidPlatformStateAuthority,
        candidate: AndroidHostDurableCasCandidate,
        authority: AndroidPlatformStateAuthority,
        wake: Boolean,
        effect: AndroidHostCommandEffect,
    ): AndroidPlatformStateAuthorityTransition {
        if (!candidate.changed) fail("authoritative Unknown resolution unexpectedly replayed")
        val transaction = AndroidPlatformStateAuthorityCommit(
            expectedHostStateVersion = candidate.expectedVersion,
            expectedArtifactFence = candidate.expectedArtifactFence,
            authority = authority,
            artifactWrites = emptyList(),
        )
        val ticket = if (wake) {
            AndroidPlatformStatePostCommitWorkTicket(
                committedHostStateVersion = authority.hostStateVersion,
                commandRef = effect.commandRef,
                effectID = effect.effectID,
                kind = effect.kind,
            )
        } else {
            null
        }
        if (
            candidate.expectedVersion != current.hostStateVersion ||
            candidate.expectedArtifactFence !=
            AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle)
        ) {
            fail("authoritative resolution lost its exact Authority fence")
        }
        return AndroidPlatformStateAuthorityTransition.Commit(transaction, ticket)
    }

    private fun materializationRequirements(
        request: AndroidPlatformOutboxAuthoritativePreparationRequest,
    ): List<MaterializationRequirement> {
        val effect = request.effect
        fun desired() = MaterializationRequirement(
            cursor = requireNotNull(effect.desiredSession),
            descriptor = requireNotNull(effect.desiredArtifact),
        )
        fun applied() = MaterializationRequirement(
            cursor = requireNotNull(effect.targetSession),
            descriptor = requireNotNull(effect.appliedArtifact),
        )
        if (request.reason == AndroidPlatformOutboxObservationReason.ExpiredClaim) {
            return when (effect.kind) {
                AndroidHostCommandEffectKind.StartNativeTunnel -> listOf(desired())
                AndroidHostCommandEffectKind.ReloadNativeTunnel -> listOf(applied(), desired())
                else -> emptyList()
            }
        }
        if (request.reason == AndroidPlatformOutboxObservationReason.SupersededProcessClaim) {
            return if (
                request.proof.outcome == AndroidHostCommandEffectProofOutcome.FailedTerminal &&
                effect.kind == AndroidHostCommandEffectKind.StartNativeTunnel &&
                effect.commandRef.operation == AndroidHostCommandOperation.StartTunnel
            ) {
                listOf(desired())
            } else {
                emptyList()
            }
        }
        if (
            request.proof.outcome == AndroidHostCommandEffectProofOutcome.NotApplied ||
            request.proof.outcome == AndroidHostCommandEffectProofOutcome.RuntimeLost
        ) {
            return emptyList()
        }
        return when (effect.kind) {
            AndroidHostCommandEffectKind.PrepareStartArtifact -> emptyList()
            AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact -> listOf(applied())
            AndroidHostCommandEffectKind.RequestVpnPermission,
            AndroidHostCommandEffectKind.StartNativeTunnel,
            -> listOf(desired())
            AndroidHostCommandEffectKind.ReloadNativeTunnel -> listOf(applied(), desired())
            AndroidHostCommandEffectKind.RollbackNativeTunnel -> {
                val history = request.current.host.effectHistories[effect.commandRef.logicalID]
                    ?: fail("native Rollback history is absent")
                val index = history.indexOfFirst { it.effectID == effect.effectID }
                val failedReload = history.getOrNull(index - 1)
                    ?.takeIf { it.kind == AndroidHostCommandEffectKind.ReloadNativeTunnel }
                    ?: fail("native Rollback predecessor is absent")
                listOf(
                    desired(),
                    MaterializationRequirement(
                        cursor = requireNotNull(effect.targetSession),
                        descriptor = requireNotNull(failedReload.desiredArtifact),
                    ),
                )
            }
            AndroidHostCommandEffectKind.StopNativeTunnel,
            AndroidHostCommandEffectKind.CleanupSupersededTunnel,
            AndroidHostCommandEffectKind.PublishNotification,
            -> emptyList()
        }
    }

    private fun materialization(
        request: AndroidPlatformOutboxExpiredClaimProjectionRequest,
        cursor: AndroidTunnelSessionCursor,
        descriptor: AndroidTunnelArtifactDescriptor,
    ): AndroidPlatformTunnelSessionMaterialization = materialization(
        current = request.current,
        logicalID = request.proof.claim.commandRef.logicalID,
        preparation = request.preparation,
        cursor = cursor,
        descriptor = descriptor,
    )

    private fun materialization(
        request: AndroidPlatformOutboxResolutionRequest,
        cursor: AndroidTunnelSessionCursor,
        descriptor: AndroidTunnelArtifactDescriptor,
    ): AndroidPlatformTunnelSessionMaterialization = materialization(
        current = request.current,
        logicalID = request.effect.commandRef.logicalID,
        preparation = request.preparation,
        cursor = cursor,
        descriptor = descriptor,
    )

    private fun materialization(
        current: AndroidPlatformStateAuthority,
        logicalID: String,
        preparation: AndroidPlatformOutboxAuthoritativePreparation,
        cursor: AndroidTunnelSessionCursor,
        descriptor: AndroidTunnelArtifactDescriptor,
    ): AndroidPlatformTunnelSessionMaterialization {
        val prepared = preparation as? AndroidPlatformOutboxAuthoritativePreparation.Prepared
            ?: fail("authoritative resolution artifact inputs were not prepared")
        if (
            prepared.logicalID != logicalID ||
            current.host.commands[logicalID] != prepared.command ||
            current.host.effectHistories[logicalID].orEmpty() != prepared.effectHistory ||
            current.host.artifactLifecycle != prepared.artifactLifecycle ||
            current.tunnelSession != prepared.tunnelSession
        ) {
            fail("authoritative resolution artifact inputs are stale")
        }
        val session = current.tunnelSession
            ?: fail("authoritative native resolution has no tunnel session projection")
        val config = if (
            session.authorityCursor() == cursor &&
            session.configHash == descriptor.sha256 &&
            session.configCoreStateVersion == descriptor.sourceStateVersion &&
            session.smartRouting == descriptor.smartRouting
        ) {
            session.config ?: fail("authoritative tunnel session omitted its config bytes")
        } else {
            prepared.configByContent[descriptor.content]
                ?: fail("authoritative resolution prepared artifact is absent")
        }
        return AndroidPlatformTunnelSessionMaterialization(
            cursor = cursor,
            descriptor = descriptor,
            config = config,
            profileID = session.profileID
                ?: fail("authoritative tunnel session omitted its profile"),
            clashPort = session.clashPort
                ?: fail("authoritative tunnel session omitted its Clash port"),
        )
    }

    private data class MaterializationRequirement(
        val cursor: AndroidTunnelSessionCursor,
        val descriptor: AndroidTunnelArtifactDescriptor,
    )

    private fun strictUtf8(bytes: ByteArray): String = try {
        StandardCharsets.UTF_8.newDecoder()
            .onMalformedInput(CodingErrorAction.REPORT)
            .onUnmappableCharacter(CodingErrorAction.REPORT)
            .decode(ByteBuffer.wrap(bytes))
            .toString()
    } catch (failure: Throwable) {
        throw AndroidPlatformOutboxAuthoritativeAdapterException(
            "authoritative resolution artifact is not strict UTF-8",
            failure,
        )
    }

    private fun fail(message: String): Nothing =
        throw AndroidPlatformOutboxAuthoritativeAdapterException(message)

    private companion object {
        const val RESULT_JSON = "{}"
        val NATIVE_APPLY_KINDS = setOf(
            AndroidHostCommandEffectKind.StartNativeTunnel,
            AndroidHostCommandEffectKind.ReloadNativeTunnel,
        )
        val RUNTIME_LOSS_RETRY_KINDS = NATIVE_APPLY_KINDS +
            AndroidHostCommandEffectKind.RollbackNativeTunnel
    }
}

internal class AndroidPlatformOutboxAuthoritativeAdapterException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

private fun AndroidHostCommandEffect.retainedClaim(): AndroidHostCommandEffectClaim =
    AndroidHostCommandEffectClaim(
        effectID = effectID,
        ordinal = ordinal,
        commandRef = commandRef,
        kind = kind,
        attempt = attempt,
        leaseOwner = requireNotNull(leaseOwner) { "retained effect lease owner is absent" },
        leaseUntilUnixMs = requireNotNull(leaseUntilUnixMs) {
            "retained effect lease deadline is absent"
        },
        targetSession = targetSession,
        desiredSession = desiredSession,
        desiredArtifact = desiredArtifact,
        appliedArtifact = appliedArtifact,
        cleanupTarget = cleanupTarget,
    )

private fun AndroidTunnelSession.authorityCursor(): AndroidTunnelSessionCursor =
    AndroidTunnelSessionCursor(
        ref = ref,
        revision = revision,
        updatedUnixMs = updatedAt,
    )

private fun requireExactKinds(
    ports: Map<AndroidHostCommandEffectKind, AndroidPlatformOutboxKindAuthoritativeObservationPort>,
) {
    if (ports.keys != enumValues<AndroidHostCommandEffectKind>().toSet()) {
        throw AndroidPlatformOutboxAuthoritativeAdapterException(
            "authoritative observation ports do not cover the exact effect-kind inventory",
        )
    }
}

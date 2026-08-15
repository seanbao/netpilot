package app.netpilot.android

import android.os.SystemClock
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.HostStateVersion
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.StartTunnelRequest
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelSessionExpectation
import app.netpilot.contract.v1.TunnelSessionRef
import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import java.security.SecureRandom
import org.json.JSONObject

/**
 * Exact retained proof that the cold arm process started from the canonical Stopped bootstrap,
 * submitted one production StartTunnel, and reached one Stable native owner before publishing
 * the notification Stop action.
 */
internal data class NotificationStopProcessDeathArmStartProvenance(
    val authority: AndroidPlatformStateAuthority,
    val session: AndroidTunnelSession,
    val command: AndroidHostCommandRecord,
    val preparationEffect: AndroidHostCommandEffect,
    val effect: AndroidHostCommandEffect,
    val predecessor: AndroidTunnelSessionCursor,
    val successor: AndroidTunnelSessionCursor,
    val stableOwner: AndroidTunnelArtifactOwner,
) {
    fun json(): JSONObject = JSONObject()
        .put("domain", START_CURSOR_DOMAIN)
        .put("predecessor_cursor", cursorJSON(predecessor))
        .put("successor_cursor", cursorJSON(successor))
        .put("command", commandJSON(command))
        .put("preparation_effect", preparationEffectJSON(preparationEffect))
        .put("effect", effectJSON(effect))
        .put(
            "stable_owner",
            JSONObject()
                .put("phase", authority.host.artifactLifecycle.phase.name)
                .put("epoch", authority.host.artifactLifecycle.epoch)
                .put("tunnel", cursorJSON(stableOwner.sessionCursor))
                .put("artifact", artifactJSON(stableOwner.artifact)),
        )

    private fun commandJSON(value: AndroidHostCommandRecord): JSONObject = JSONObject()
        .put("logical_id", value.ref.logicalID)
        .put("operation", value.ref.operation.name)
        .put("payload_fingerprint", value.ref.payloadFingerprint)
        .put("canonical_payload", value.canonicalPayload)
        .put("created_unix_ms", value.createdUnixMs)
        .put("expires_unix_ms", value.ref.expiresUnixMs)
        .put("updated_unix_ms", value.updatedUnixMs)
        .put("terminal_unix_ms", value.terminalUnixMs)
        .put("phase", value.phase.name)
        .put("state", value.state.name)
        .put("target_tunnel", cursorJSON(requireNotNull(value.targetSession)))

    private fun effectJSON(value: AndroidHostCommandEffect): JSONObject {
        val proof = requireNotNull(value.lastProof)
        return JSONObject()
            .put("effect_id", value.effectID)
            .put("ordinal", value.ordinal)
            .put("command_logical_id", value.commandRef.logicalID)
            .put("kind", value.kind.name)
            .put("state", value.state.name)
            .put("attempt", value.attempt)
            .put("lease_owner", requireNotNull(value.leaseOwner))
            .put("lease_until_unix_ms", requireNotNull(value.leaseUntilUnixMs))
            .put("created_unix_ms", value.createdUnixMs)
            .put("updated_unix_ms", value.updatedUnixMs)
            .put("terminal_unix_ms", value.terminalUnixMs)
            .put("target_tunnel", cursorJSON(requireNotNull(value.targetSession)))
            .put("desired_tunnel", cursorJSON(requireNotNull(value.desiredSession)))
            .put("desired_artifact", artifactJSON(requireNotNull(value.desiredArtifact)))
            .put(
                "last_proof",
                JSONObject()
                    .put("proof_id", proof.proofID)
                    .put("outcome", proof.outcome.name)
                    .put("observed_unix_ms", proof.observedUnixMs)
                    .put("claim_fingerprint", proof.claimFingerprint)
                    .put(
                        "native_runtime_fence_fingerprint",
                        proof.nativeRuntimeFenceFingerprint,
                    )
                    .put("external_witness_id", proof.externalWitnessID)
                    .put(
                        "desired_artifact",
                        artifactJSON(requireNotNull(proof.desiredArtifact)),
                    ),
            )
    }

    private fun preparationEffectJSON(value: AndroidHostCommandEffect): JSONObject {
        val proof = requireNotNull(value.lastProof)
        return JSONObject()
            .put("effect_id", value.effectID)
            .put("ordinal", value.ordinal)
            .put("command_logical_id", value.commandRef.logicalID)
            .put("kind", value.kind.name)
            .put("state", value.state.name)
            .put("attempt", value.attempt)
            .put("lease_owner", requireNotNull(value.leaseOwner))
            .put("lease_until_unix_ms", requireNotNull(value.leaseUntilUnixMs))
            .put("created_unix_ms", value.createdUnixMs)
            .put("updated_unix_ms", value.updatedUnixMs)
            .put("terminal_unix_ms", value.terminalUnixMs)
            .put("target_tunnel", cursorJSON(requireNotNull(value.targetSession)))
            .put(
                "last_proof",
                JSONObject()
                    .put("proof_id", proof.proofID)
                    .put("outcome", proof.outcome.name)
                    .put("observed_unix_ms", proof.observedUnixMs)
                    .put("claim_fingerprint", proof.claimFingerprint)
                    .put("external_witness_id", proof.externalWitnessID)
                    .put(
                        "desired_artifact",
                        artifactJSON(requireNotNull(proof.desiredArtifact)),
                    ),
            )
    }

    private fun cursorJSON(value: AndroidTunnelSessionCursor): JSONObject = JSONObject()
        .put("ref_token", value.ref.token)
        .put("ref_generation", value.ref.generation)
        .put("revision", value.revision)
        .put("updated_unix_ms", value.updatedUnixMs)

    private fun artifactJSON(value: AndroidTunnelArtifactDescriptor): JSONObject = JSONObject()
        .put("sha256", value.sha256)
        .put("size_bytes", value.sizeBytes)
        .put("source_state_lineage", value.sourceStateVersion.lineage)
        .put("source_state_generation", value.sourceStateVersion.generation)
        .put("smart_routing", value.smartRouting)

    private companion object {
        const val START_CURSOR_DOMAIN = "android-host-start-session-v1"
    }
}

/** Debug-only production Start owner and Stable-state barrier for the destructive cold Stop gate. */
internal object NotificationStopProcessDeathArmStartProvenancePolicy {
    fun awaitStable(
        composition: AndroidPlatformStateProcessComposition,
        bootstrap: JSONObject,
        permit: NotificationStopProcessDeathDebugExecutionPermit,
    ): NotificationStopProcessDeathArmStartProvenance {
        val repository = composition.repository
        val predecessor = bootstrap.getJSONObject("tunnel").cursor()
        val initial = repository.snapshotAuthority()
        require(initial.corruptTunnelSnapshot == null) {
            "notification Stop Start bootstrap Authority is corrupt"
        }
        val stopped = requireNotNull(initial.tunnelSession) {
            "notification Stop Start bootstrap Authority has no tunnel"
        }
        require(stopped.phase == AndroidTunnelSessionPhase.Stopped) {
            "notification Stop Start requires canonical Stopped Authority: ${stopped.phase}"
        }
        require(stopped.cursor() == predecessor) {
            "notification Stop Start bootstrap cursor changed before admission"
        }
        require(initial.host.artifactLifecycle.phase == AndroidTunnelArtifactLifecyclePhase.Stopped) {
            "notification Stop Start bootstrap lifecycle is not Stopped"
        }
        check(permit.canContinue()) {
            "notification Stop arm lost execution authority before Start admission"
        }
        val logicalID = submitStart(
            composition = composition,
            authority = initial,
            profileID = bootstrap.getString("profile_id"),
        )
        val started = SystemClock.elapsedRealtime()
        var lastState = "unobserved"
        while (true) {
            check(permit.canContinue()) {
                "notification Stop arm lost execution authority while awaiting Stable Start"
            }
            val authority = repository.snapshotAuthority()
            require(authority.corruptTunnelSnapshot == null) {
                "started notification Stop Authority is corrupt"
            }
            val session = requireNotNull(authority.tunnelSession) {
                "started notification Stop Authority has no tunnel"
            }
            lastState = "lifecycle=${authority.host.artifactLifecycle.phase}," +
                "phase=${session.phase}," +
                "token=${session.ref.token},generation=${session.ref.generation}," +
                "revision=${session.revision}"

            val successor = session.cursor()
            if (successor != predecessor) {
                requireStartSuccessor(predecessor, successor)
            }
            if (
                session.phase == AndroidTunnelSessionPhase.Active &&
                successor != predecessor &&
                authority.host.artifactLifecycle.phase ==
                AndroidTunnelArtifactLifecyclePhase.Stable
            ) {
                require(bootstrap.getString("profile_id") == session.profileID) {
                    "notification Stop Start successor changed the active profile"
                }
                return requireExact(
                    authority = authority,
                    session = session,
                    predecessor = predecessor,
                    successor = successor,
                    logicalID = logicalID,
                )
            }
            check(SystemClock.elapsedRealtime() - started < STABLE_START_TIMEOUT_MS) {
                "notification Stop Start did not reach Stable before debug deadline: $lastState"
            }
            try {
                Thread.sleep(POLL_INTERVAL_MS)
            } catch (interrupted: InterruptedException) {
                Thread.currentThread().interrupt()
                throw IllegalStateException(
                    "notification Stop Stable Start wait was interrupted: $lastState",
                    interrupted,
                )
            }
        }
    }

    internal fun requireExact(
        authority: AndroidPlatformStateAuthority,
        session: AndroidTunnelSession,
        predecessor: AndroidTunnelSessionCursor,
        successor: AndroidTunnelSessionCursor,
        logicalID: String,
    ): NotificationStopProcessDeathArmStartProvenance {
        requireStartSuccessor(predecessor, successor)
        val command = requireNotNull(authority.host.commands[logicalID]) {
            "Stable notification Stop successor lost its exact StartTunnel command"
        }
        require(
            command.ref.operation == AndroidHostCommandOperation.StartTunnel &&
                command.targetSession == successor &&
                AndroidPlatformHostCommandIdentityPolicy.startDesiredCursor(
                    command = command.ref,
                    current = predecessor,
                    nowUnixMs = successor.updatedUnixMs,
                ) == successor,
        ) {
            "Stable notification Stop successor is not derived from its exact StartTunnel command"
        }
        require(command.phase == AndroidHostCommandPhase.Settled) {
            "notification Stop Start command is not Settled: ${command.phase}"
        }
        require(command.state == AndroidHostCommandState.Committed) {
            "notification Stop Start command is not Committed: ${command.state}"
        }
        require(command.terminalUnixMs != null) {
            "notification Stop Start command omitted terminal time"
        }
        val payloadDigest = MessageDigest.getInstance("SHA-256")
            .digest(command.canonicalPayload.toByteArray(StandardCharsets.UTF_8))
            .toLowercaseHex()
        require(command.ref.payloadFingerprint == "sha256:$payloadDigest") {
            "notification Stop Start command payload fingerprint drifted"
        }

        val history = authority.host.effectHistories[command.ref.logicalID].orEmpty()
        require(history.size == 2) {
            "notification Stop Start command does not retain its exact two-effect chain: " +
                "count=${history.size}"
        }
        val preparationEffect = history[0]
        val effect = history[1]
        require(preparationEffect.commandRef == command.ref) {
            "notification Stop Start preparation is detached from its command"
        }
        require(
            preparationEffect.effectID ==
                AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 1),
        ) {
            "notification Stop Start preparation identity is not ordinal one"
        }
        require(preparationEffect.ordinal == 1L) {
            "notification Stop Start preparation ordinal drifted: ${preparationEffect.ordinal}"
        }
        require(preparationEffect.kind == AndroidHostCommandEffectKind.PrepareStartArtifact) {
            "notification Stop Start preparation has the wrong kind: ${preparationEffect.kind}"
        }
        require(preparationEffect.state == AndroidHostCommandEffectState.Succeeded) {
            "notification Stop Start preparation is not Succeeded: ${preparationEffect.state}"
        }
        require(preparationEffect.targetSession == predecessor) {
            "notification Stop Start preparation lost its predecessor cursor"
        }
        require(
            preparationEffect.desiredSession == null &&
                preparationEffect.appliedArtifact == null &&
                preparationEffect.cleanupTarget == null
        ) {
            "notification Stop Start preparation retained impossible pre-materialization owners"
        }
        require(preparationEffect.terminalUnixMs != null) {
            "notification Stop Start preparation omitted terminal time"
        }
        val preparationProof = requireNotNull(preparationEffect.lastProof) {
            "notification Stop Start preparation omitted terminal proof"
        }
        val preparationClaim = preparationEffect.retainedPreparationClaim()
        require(preparationProof.outcome == AndroidHostCommandEffectProofOutcome.Succeeded) {
            "notification Stop Start preparation proof is not Succeeded: " +
                preparationProof.outcome
        }
        require(
            preparationProof.proofID == AndroidPlatformHostCommandIdentityPolicy.proofID(
                preparationClaim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
            ),
        ) {
            "notification Stop Start preparation proof identity drifted from its retained claim"
        }
        require(
            preparationProof.claimFingerprint ==
                AndroidHostCommandEffectPolicy.claimFingerprint(preparationClaim),
        ) {
            "notification Stop Start preparation proof fingerprint drifted from its retained claim"
        }
        require(preparationProof.externalWitnessID.isNotBlank()) {
            "notification Stop Start preparation proof omitted external witness"
        }
        require(preparationEffect.desiredArtifact == preparationProof.desiredArtifact) {
            "notification Stop Start preparation row drifted from its materialization proof"
        }
        require(effect.commandRef == command.ref) {
            "notification Stop Start effect is detached from its command"
        }
        require(effect.effectID == AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 2)) {
            "notification Stop Start native effect identity is not ordinal two"
        }
        require(effect.ordinal == 2L) {
            "notification Stop Start effect ordinal drifted: ${effect.ordinal}"
        }
        require(effect.kind == AndroidHostCommandEffectKind.StartNativeTunnel) {
            "notification Stop Start effect is not StartNativeTunnel: ${effect.kind}"
        }
        require(effect.state == AndroidHostCommandEffectState.Succeeded) {
            "notification Stop Start effect is not Succeeded: ${effect.state}"
        }
        require(effect.targetSession == predecessor) {
            "notification Stop Start effect lost its predecessor cursor"
        }
        require(effect.desiredSession == successor) {
            "notification Stop Start effect lost its successor cursor"
        }
        require(effect.terminalUnixMs != null) {
            "notification Stop Start effect omitted terminal time"
        }
        val desiredArtifact = requireNotNull(effect.desiredArtifact) {
            "notification Stop Start effect omitted desired artifact"
        }
        require(preparationProof.desiredArtifact == desiredArtifact) {
            "notification Stop Start preparation artifact drifted from native Start"
        }
        val proof = requireNotNull(effect.lastProof) {
            "notification Stop Start effect omitted terminal proof"
        }
        val claim = effect.retainedClaim()
        require(proof.outcome == AndroidHostCommandEffectProofOutcome.Succeeded) {
            "notification Stop Start proof is not Succeeded: ${proof.outcome}"
        }
        require(
            proof.proofID == AndroidPlatformHostCommandIdentityPolicy.proofID(
                claim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
            ),
        ) { "notification Stop Start proof identity drifted from its retained claim" }
        require(proof.claimFingerprint == AndroidHostCommandEffectPolicy.claimFingerprint(claim)) {
            "notification Stop Start proof fingerprint drifted from its retained claim"
        }
        require(proof.desiredArtifact == desiredArtifact) {
            "notification Stop Start proof artifact drifted"
        }
        require(!proof.nativeRuntimeFenceFingerprint.isNullOrBlank()) {
            "notification Stop Start proof omitted native runtime fence"
        }
        require(proof.externalWitnessID.isNotBlank()) {
            "notification Stop Start proof omitted external witness"
        }

        val lifecycle = authority.host.artifactLifecycle
        require(lifecycle.phase == AndroidTunnelArtifactLifecyclePhase.Stable) {
            "notification Stop Start lifecycle is not Stable: ${lifecycle.phase}"
        }
        require(lifecycle.durableCursor == successor) {
            "notification Stop Start Stable lifecycle lost its successor cursor"
        }
        val stableOwner = requireNotNull(lifecycle.applied) {
            "notification Stop Start Stable lifecycle omitted applied owner"
        }
        require(stableOwner == AndroidTunnelArtifactOwner(successor, desiredArtifact)) {
            "notification Stop Start Stable owner drifted from the effect proof"
        }
        require(session.cursor() == successor) {
            "notification Stop Start session drifted while provenance was resolved"
        }
        require(session.runtimeApply == AndroidRuntimeApplyOutcome.applied(desiredArtifact.sourceStateVersion)) {
            "notification Stop Start Stable session lacks exact native apply proof"
        }
        require(authority.host.lifecycleOwnership.executionOwner == null) {
            "notification Stop Start retained a lifecycle execution owner after Stable"
        }
        require(authority.host.lifecycleOwnership.reservedStop == null) {
            "notification Stop Start retained a reserved Stop before action publication"
        }
        return NotificationStopProcessDeathArmStartProvenance(
            authority = authority,
            session = session,
            command = command,
            preparationEffect = preparationEffect,
            effect = effect,
            predecessor = predecessor,
            successor = successor,
            stableOwner = stableOwner,
        )
    }

    private fun AndroidHostCommandEffect.retainedClaim() = AndroidHostCommandEffectClaim(
        effectID = effectID,
        ordinal = ordinal,
        commandRef = commandRef,
        kind = kind,
        attempt = attempt,
        leaseOwner = requireNotNull(leaseOwner) {
            "notification Stop Start $kind effect omitted retained claim owner"
        },
        leaseUntilUnixMs = requireNotNull(leaseUntilUnixMs) {
            "notification Stop Start $kind effect omitted retained claim deadline"
        },
        targetSession = targetSession,
        desiredSession = desiredSession,
        desiredArtifact = desiredArtifact,
        appliedArtifact = appliedArtifact,
        cleanupTarget = cleanupTarget,
    )

    private fun AndroidHostCommandEffect.retainedPreparationClaim() = retainedClaim().copy(
        desiredArtifact = null,
    )

    private fun submitStart(
        composition: AndroidPlatformStateProcessComposition,
        authority: AndroidPlatformStateAuthority,
        profileID: String,
    ): String {
        require(profileID.isNotBlank() && profileID.trim() == profileID) {
            "notification Stop Start profile is invalid"
        }
        val predecessor = requireNotNull(authority.tunnelSession) {
            "notification Stop Start admission lost its Stopped cursor"
        }.cursor()
        val execute = ExecuteRequest.newBuilder()
            .setStartTunnel(
                StartTunnelRequest.newBuilder()
                    .setExpectedHostStateVersion(authority.hostStateVersion.protoVersion())
                    .setExpectedTunnel(
                        TunnelSessionExpectation.newBuilder()
                            .setSession(predecessor.protoCursor()),
                    )
                    .setProfileId(profileID)
                    .setSmartRouting(false),
            )
            .build()
        val canonical = AndroidControlV1HostCommandCanonicalizer.canonicalize(execute)
        val now = System.currentTimeMillis()
        val expires = Math.addExact(now, COMMAND_TTL_MS)
        val nonce = ByteArray(16).also(random::nextBytes).joinToString("") { byte ->
            (byte.toInt() and 0xff).toString(16).padStart(2, '0')
        }
        val logicalID = "m1:$now:$expires:$nonce"
        val providers = composition.providerBoundary.controlV1PlatformStateBundle(
            runtimeTunnelStatus = { AndroidVpnProcessController.runtimeSnapshot() },
            nativeRuntimeConfirmed = AndroidVpnProcessController::hasRuntimeSession,
        )
        providers.mutations.execute(
            RequestEnvelope.newBuilder()
                .setRequestId("notification-stop-arm-$nonce")
                .setExecute(execute)
                .setMutationRef(
                    MutationRef.newBuilder()
                        .setLogicalId(logicalID)
                        .setOperation(Operation.OPERATION_START_TUNNEL)
                        .setPayloadFingerprint(canonical.fingerprint)
                        .setCreatedUnixMs(now)
                        .setExpiresUnixMs(expires),
                )
                .build(),
        )
        return logicalID
    }

    private fun requireStartSuccessor(
        predecessor: AndroidTunnelSessionCursor,
        successor: AndroidTunnelSessionCursor,
    ) {
        require(predecessor.ref.generation < Long.MAX_VALUE) {
            "notification Stop bootstrap tunnel generation cannot advance"
        }
        require(successor.ref.token != predecessor.ref.token) {
            "notification Stop Start reused the bootstrap tunnel token"
        }
        require(successor.ref.generation == predecessor.ref.generation + 1) {
            "notification Stop Start did not create the exact generation successor"
        }
        require(successor.revision == 1L) {
            "notification Stop Start successor did not restart at revision 1"
        }
        require(successor.updatedUnixMs > predecessor.updatedUnixMs) {
            "notification Stop Start successor update time did not strictly advance"
        }
    }

    private fun JSONObject.cursor(): AndroidTunnelSessionCursor = AndroidTunnelSessionCursor(
        ref = AndroidTunnelSessionRef(
            token = getString("ref_token"),
            generation = getLong("ref_generation"),
        ),
        revision = getLong("revision"),
        updatedUnixMs = getLong("updated_unix_ms"),
    )

    private fun AndroidTunnelSession.cursor(): AndroidTunnelSessionCursor =
        AndroidTunnelSessionCursor(ref, revision, updatedAt)

    private fun AndroidHostStateVersion.protoVersion(): HostStateVersion =
        HostStateVersion.newBuilder().setLineage(lineage).setGeneration(generation).build()

    private fun AndroidTunnelSessionCursor.protoCursor(): TunnelSessionCursor =
        TunnelSessionCursor.newBuilder()
            .setRef(
                TunnelSessionRef.newBuilder()
                    .setOpaqueId(ref.token)
                    .setGeneration(ref.generation),
            )
            .setRevision(revision)
            .setUpdatedUnixMs(updatedUnixMs)
            .build()

    private val random = SecureRandom()
    private const val COMMAND_TTL_MS = 300_000L
    private const val STABLE_START_TIMEOUT_MS = 90_000L
    private const val POLL_INTERVAL_MS = 100L
}

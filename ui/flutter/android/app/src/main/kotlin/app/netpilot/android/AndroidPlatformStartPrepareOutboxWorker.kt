package app.netpilot.android

import java.nio.CharBuffer
import java.nio.charset.CodingErrorAction
import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.json.JSONObject

internal fun interface AndroidPlatformStartCoreArtifactPort {
    fun prepare(request: AndroidTunnelArtifactRequest): AndroidPreparedTunnelArtifact
}

internal enum class AndroidPlatformStartPermissionDecision {
    Required,
    Granted,
}

internal fun interface AndroidPlatformStartPermissionDecisionPort {
    fun decide(): AndroidPlatformStartPermissionDecision
}

internal fun interface AndroidPlatformStartClashPortPort {
    fun clashPort(): Int
}

internal fun interface AndroidPlatformStartPostCommitScheduler {
    fun schedule(ticket: AndroidPlatformStatePostCommitWorkTicket)
}

internal sealed interface AndroidPlatformStartPrepareWorkerResult {
    data class Committed(
        val authority: AndroidPlatformStateAuthority,
        val permissionRoute: AndroidPlatformStartPermissionRoute,
    ) : AndroidPlatformStartPrepareWorkerResult

    data class TerminalRejected(
        val authority: AndroidPlatformStateAuthority,
    ) : AndroidPlatformStartPrepareWorkerResult

    data class Replayed(
        val authority: AndroidPlatformStateAuthority,
        val rewokeReadySuccessor: Boolean,
    ) : AndroidPlatformStartPrepareWorkerResult
}

internal class AndroidPlatformStartPrepareWorkerException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

internal class AndroidPlatformStartPrepareWorkerRetryableException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

/**
 * Executes only an already durable Claimed PrepareStartArtifact outbox capability.
 *
 * Every invocation re-reads the complete Authority before releasing any external call. A stale,
 * expired, rebound, or uncertain claim fails closed. Frozen external results are revalidated and
 * converted into one complete Start Authority transition under the Repository writer owner; only
 * after its Store CAS succeeds is the deterministic successor wake delivered. A retry after that
 * crash window never re-runs Core and instead scans retained history for the exact Ready successor.
 */
internal class AndroidPlatformStartPrepareOutboxWorker(
    private val repository: AndroidPlatformStateRepository,
    private val coreArtifact: AndroidPlatformStartCoreArtifactPort,
    private val permissionDecision: AndroidPlatformStartPermissionDecisionPort,
    private val clashPort: AndroidPlatformStartClashPortPort,
    private val controllerSecret: AndroidMihomoControllerSecretPort,
    private val scheduler: AndroidPlatformStartPostCommitScheduler,
    private val expiryWakeScheduler: AndroidPlatformDurableRecoveryWakeScheduler =
        AndroidPlatformNoOpDurableRecoveryWakeScheduler,
) {
    fun execute(
        claim: AndroidHostCommandEffectClaim,
        nowUnixMs: Long,
    ): AndroidPlatformStartPrepareWorkerResult {
        if (
            nowUnixMs <= 0 ||
            claim.kind != AndroidHostCommandEffectKind.PrepareStartArtifact ||
            claim.ordinal != 1L ||
            claim.commandRef.operation != AndroidHostCommandOperation.StartTunnel
        ) {
            fail("Start preparation worker input is not a first Start preparation claim")
        }
        val current = repository.snapshotAuthority()
        val located = locate(current, claim)
        if (located.effect.state != AndroidHostCommandEffectState.Claimed) {
            return replayCommittedStage(located, claim)
        }
        requireExactClaimedContext(located, claim, nowUnixMs)

        val payload = try {
            parsePayload(located.command)
        } catch (rejected: AndroidPlatformStartPayloadException) {
            return rejectTerminal(
                claim = claim,
                rawDetail = rejected.message ?: "Start payload is invalid",
                code = AndroidHostCommandErrorCode.InvalidArgument,
                witness = PAYLOAD_REJECTION_WITNESS,
                nowUnixMs = nowUnixMs,
            )
        }

        val port = try {
            clashPort.clashPort().also { value ->
                if (value !in 0..65535) {
                    throw AndroidPlatformStartTerminalPreparationException(
                        "Start Clash API port is invalid",
                    )
                }
            }
        } catch (terminal: AndroidPlatformStartTerminalPreparationException) {
            return rejectTerminal(
                claim = claim,
                rawDetail = terminal.message ?: "Start Clash API port is invalid",
                code = AndroidHostCommandErrorCode.FailedPrecondition,
                witness = HOST_REJECTION_WITNESS,
                nowUnixMs = nowUnixMs,
            )
        } catch (failure: Throwable) {
            throw retryable("Start Clash API port is unavailable", failure)
        }

        val desiredCursor = AndroidPlatformHostCommandIdentityPolicy.startDesiredCursor(
            located.command.ref,
            located.command.targetSession,
            located.effect.updatedUnixMs,
        )
        val prepared = try {
            coreArtifact.prepare(
                AndroidTunnelArtifactRequest(
                    profileID = payload.profileID,
                    minimumStateVersion = null,
                    smartRouting = payload.smartRouting,
                    expectedRoutingPolicySHA256 = payload.expectedRoutingPolicySHA256,
                    clashPort = port,
                    controllerSecret = if (port > 0) {
                        controllerSecret.secretFor(desiredCursor.ref)
                    } else {
                        ""
                    },
                ),
            )
        } catch (rejected: AndroidTunnelArtifactRejectedException) {
            return rejectTerminal(
                claim = claim,
                rawDetail = rejected.message ?: "Core rejected Start artifact preparation",
                code = AndroidHostCommandErrorCode.FailedPrecondition,
                witness = CORE_REJECTION_WITNESS,
                nowUnixMs = nowUnixMs,
            )
        } catch (retryable: AndroidTunnelArtifactRetryableException) {
            throw retryable
        } catch (failure: Throwable) {
            throw retryable("Core Start artifact preparation is unavailable", failure)
        }

        val materialization = try {
            materialize(
                prepared = prepared,
                payload = payload,
                clashPort = port,
                cursor = desiredCursor,
            )
        } catch (terminal: AndroidPlatformStartTerminalPreparationException) {
            return rejectTerminal(
                claim = claim,
                rawDetail = terminal.message ?: "Core Start artifact proof is invalid",
                code = AndroidHostCommandErrorCode.FailedPrecondition,
                witness = CORE_REJECTION_WITNESS,
                nowUnixMs = nowUnixMs,
            )
        }

        val successorEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(
            claim.commandRef,
            claim.ordinal + 1,
        )
        val route = if (payload.establishOnly) {
            // VpnService.prepare may replace another Android VPN owner. For unattended Start,
            // Builder.establish alone checks whether Android still allows this service to connect.
            AndroidPlatformStartPermissionRoute.EstablishOnly(successorEffectID)
        } else {
            decideInteractivePermission(claim, materialization, successorEffectID, nowUnixMs)
        }
        armDecisionCacheExpiry(prepared, materialization)
        val proof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                claim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
            ),
            claim = claim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            observedUnixMs = nowUnixMs,
            desiredArtifact = materialization.descriptor,
            externalWitnessID = CORE_SUCCESS_WITNESS,
        )
        val applied = applyPreparedStart(
            claim = claim,
            prepareProof = proof,
            desired = materialization,
            permissionRoute = route,
            nowUnixMs = nowUnixMs,
        )
        if (!applied.committed) {
            return replayCommittedStage(locate(applied.authority, claim), claim)
        }
        val ticket = applied.postCommitWork
            ?: fail("Start preparation commit omitted its successor wake")
        scheduler.schedule(ticket)
        return AndroidPlatformStartPrepareWorkerResult.Committed(applied.authority, route)
    }

    private fun decideInteractivePermission(
        claim: AndroidHostCommandEffectClaim,
        materialization: AndroidPlatformTunnelSessionMaterialization,
        successorEffectID: String,
        nowUnixMs: Long,
    ): AndroidPlatformStartPermissionRoute {
        val decision = try {
            permissionDecision.decide()
        } catch (failure: Throwable) {
            throw retryable("VPN permission decision is unavailable", failure)
        }
        return when (decision) {
            AndroidPlatformStartPermissionDecision.Required ->
                AndroidPlatformStartPermissionRoute.Request(
                    successorEffectID = successorEffectID,
                    registration = AndroidVpnPermissionRequestRegistration(
                        requestCode = AndroidPlatformHostCommandIdentityPolicy.permissionRequestCode(
                            claim.commandRef,
                        ),
                        ref = materialization.cursor.ref,
                        resultGranted = null,
                        requestedAt = nowUnixMs,
                    ),
                )
            AndroidPlatformStartPermissionDecision.Granted ->
                AndroidPlatformStartPermissionRoute.AlreadyGranted(successorEffectID)
        }
    }

    private fun applyPreparedStart(
        claim: AndroidHostCommandEffectClaim,
        prepareProof: AndroidHostCommandEffectProof,
        desired: AndroidPlatformTunnelSessionMaterialization,
        permissionRoute: AndroidPlatformStartPermissionRoute,
        nowUnixMs: Long,
    ): AndroidPlatformStateAppliedAuthorityTransition {
        return applyClaimTransition(
            claim = claim,
            nowUnixMs = nowUnixMs,
        ) { current, _ ->
            AndroidPlatformStateAuthorityTransitionPolicy.continuePreparedStart(
                current = current,
                prepareProof = prepareProof,
                desired = desired,
                permissionRoute = permissionRoute,
                nowUnixMs = nowUnixMs,
            )
        }
    }

    private fun replayCommittedStage(
        located: Located,
        claim: AndroidHostCommandEffectClaim,
    ): AndroidPlatformStartPrepareWorkerResult {
        val effect = located.effect
        val exactProofID = when (effect.state) {
            AndroidHostCommandEffectState.Succeeded ->
                AndroidPlatformHostCommandIdentityPolicy.proofID(
                    claim,
                    AndroidHostCommandEffectProofOutcome.Succeeded,
                )
            AndroidHostCommandEffectState.FailedTerminal ->
                AndroidPlatformHostCommandIdentityPolicy.proofID(
                    claim,
                    AndroidHostCommandEffectProofOutcome.FailedTerminal,
                )
            AndroidHostCommandEffectState.Ready,
            AndroidHostCommandEffectState.Claimed,
            AndroidHostCommandEffectState.Unknown,
            AndroidHostCommandEffectState.Cancelled,
            -> fail("Start preparation claim is no longer an exact executable or settled stage")
        }
        if (
            !effect.matchesClaimBase(claim) ||
            effect.lastProof?.proofID != exactProofID
        ) {
            fail("Start preparation late replay does not bind its exact durable proof")
        }
        if (effect.state == AndroidHostCommandEffectState.FailedTerminal) {
            if (located.command.state != AndroidHostCommandState.RejectedTerminal) {
                fail("terminal Start preparation replay did not terminalize its command")
            }
            return AndroidPlatformStartPrepareWorkerResult.TerminalRejected(located.authority)
        }
        val successor = located.readySuccessor()
        if (successor != null) {
            scheduler.schedule(successor.ticket(located.authority.host.version))
        }
        return AndroidPlatformStartPrepareWorkerResult.Replayed(
            authority = located.authority,
            rewokeReadySuccessor = successor != null,
        )
    }

    private fun rejectTerminal(
        claim: AndroidHostCommandEffectClaim,
        rawDetail: String,
        code: AndroidHostCommandErrorCode,
        witness: String,
        nowUnixMs: Long,
    ): AndroidPlatformStartPrepareWorkerResult {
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
            AndroidPlatformStateAuthorityTransitionPolicy.rejectStartPreparation(
                current = current,
                prepareProof = proof,
                commandFence = located.command,
                error = AndroidHostCommandError(code, detail, retryable = false),
                nowUnixMs = nowUnixMs,
            )
        }
        if (!applied.committed) {
            return replayCommittedStage(locate(applied.authority, claim), claim)
        }
        return AndroidPlatformStartPrepareWorkerResult.TerminalRejected(applied.authority)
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
            ?: fail("Start preparation claim command is absent or stale")
        val history = authority.host.effectHistories[claim.commandRef.logicalID]
            ?: fail("Start preparation claim history is absent")
        val index = history.indexOfFirst { it.effectID == claim.effectID }
        if (index < 0) fail("Start preparation claimed effect is absent")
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
            effect.kind != AndroidHostCommandEffectKind.PrepareStartArtifact ||
            effect.ordinal != 1L ||
            effect.desiredArtifact != null ||
            effect.appliedArtifact != null ||
            effect.cleanupTarget != null ||
            command.ref.operation != AndroidHostCommandOperation.StartTunnel ||
            command.phase != AndroidHostCommandPhase.Preparing ||
            command.state != AndroidHostCommandState.Running ||
            command.targetSession != claim.targetSession ||
            located.authority.host.lifecycleOwnership.executionOwner?.command != command ||
            located.authority.corruptTunnelSnapshot != null ||
            located.authority.tunnelSession?.phase !in setOf(null, AndroidTunnelSessionPhase.Stopped) ||
            located.authority.tunnelSession?.cursor() != command.targetSession ||
            nowUnixMs < effect.updatedUnixMs ||
            nowUnixMs >= claim.leaseUntilUnixMs
        ) {
            fail("Start preparation claim is stale, expired, or not the exact durable owner")
        }
    }

    private fun parsePayload(command: AndroidHostCommandRecord): StartPayload {
        val fingerprint = "sha256:${sha256(command.canonicalPayload.toByteArray(StandardCharsets.UTF_8))}"
        if (fingerprint != command.ref.payloadFingerprint) {
            throw AndroidPlatformStartPayloadException("Start payload fingerprint is stale")
        }
        val source = try {
            JSONObject(command.canonicalPayload)
        } catch (failure: Throwable) {
            throw AndroidPlatformStartPayloadException("Start payload is not a JSON object", failure)
        }
        val keys = buildSet { source.keys().forEach(::add) }
        if (!ALLOWED_PAYLOAD_FIELDS.containsAll(keys)) {
            throw AndroidPlatformStartPayloadException("Start payload contains unsupported fields")
        }
        val profileID = (source.opt(PROFILE_ID) as? String)
            ?.takeIf { value ->
                value.isNotBlank() &&
                    value == value.trim() &&
                    value.length <= MAX_PROFILE_ID_LENGTH &&
                    value.none(Char::isISOControl)
            }
            ?: throw AndroidPlatformStartPayloadException("Start profile_id is invalid")
        val smartRouting = if (source.has(SMART_ROUTING)) {
            source.opt(SMART_ROUTING) as? Boolean
                ?: throw AndroidPlatformStartPayloadException("Start smart_routing must be a boolean")
        } else {
            true
        }
        val expectedPolicy = try {
            AndroidStartRoutingPolicyExpectation.fromPayload(source)
        } catch (failure: IllegalArgumentException) {
            throw AndroidPlatformStartPayloadException("Start routing-policy expectation is malformed", failure)
        }
        val establishOnly = source.has(ANDROID_START_VPN_PERMISSION_MODE)
        if (establishOnly && source.opt(ANDROID_START_VPN_PERMISSION_MODE) != ANDROID_START_VPN_PERMISSION_ESTABLISH_ONLY) {
            throw AndroidPlatformStartPayloadException("Start VPN permission mode is invalid")
        }
        return StartPayload(profileID, smartRouting, expectedPolicy, establishOnly)
    }

    private fun materialize(
        prepared: AndroidPreparedTunnelArtifact,
        payload: StartPayload,
        clashPort: Int,
        cursor: AndroidTunnelSessionCursor,
    ): AndroidPlatformTunnelSessionMaterialization {
        if (prepared.profileID != payload.profileID) {
            throw AndroidPlatformStartTerminalPreparationException(
                "Core prepared a Start artifact for another profile",
            )
        }
        if (payload.expectedRoutingPolicySHA256 != null &&
            prepared.routingPolicySHA256 != payload.expectedRoutingPolicySHA256
        ) {
            throw AndroidPlatformStartTerminalPreparationException(
                "Core Start artifact did not prove the original routing-policy expectation",
            )
        }
        val bytes = strictUtf8(prepared.config)
        val hash = sha256(bytes)
        if (
            prepared.config.isBlank() ||
            bytes.isEmpty() ||
            prepared.configHash != hash
        ) {
            throw AndroidPlatformStartTerminalPreparationException(
                "Core Start artifact bytes do not match their proof hash",
            )
        }
        val descriptor = try {
            AndroidTunnelArtifactDescriptor(
                AndroidTunnelArtifactContentIdentity(hash, bytes.size.toLong()),
                AndroidTunnelArtifactProvenance(
                    prepared.sourceStateVersion,
					prepared.effectiveSmartRouting ?: payload.smartRouting,
                ),
            )
        } catch (failure: IllegalArgumentException) {
            throw AndroidPlatformStartTerminalPreparationException(
                "Core Start artifact descriptor is invalid",
                failure,
            )
        }
        return AndroidPlatformTunnelSessionMaterialization(
            cursor = cursor,
            descriptor = descriptor,
            config = prepared.config,
            profileID = payload.profileID,
            clashPort = clashPort,
        )
    }

    private fun strictUtf8(value: String): ByteArray = try {
        StandardCharsets.UTF_8.newEncoder()
            .onMalformedInput(CodingErrorAction.REPORT)
            .onUnmappableCharacter(CodingErrorAction.REPORT)
            .encode(CharBuffer.wrap(value))
        value.toByteArray(StandardCharsets.UTF_8)
    } catch (failure: Throwable) {
        throw AndroidPlatformStartTerminalPreparationException(
            "Core Start artifact is not canonical UTF-8",
            failure,
        )
    }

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

    private fun Located.readySuccessor(): AndroidHostCommandEffect? {
        val successor = history.getOrNull(index + 1) ?: return null
        val expectedID = AndroidPlatformHostCommandIdentityPolicy.effectID(
            command.ref,
            effect.ordinal + 1,
        )
        if (
            successor.effectID != expectedID ||
            successor.ordinal != effect.ordinal + 1 ||
            successor.commandRef != command.ref ||
            successor.kind !in SUCCESSOR_KINDS
        ) {
            fail("Start preparation durable successor identity is invalid")
        }
        return successor.takeIf { it.state == AndroidHostCommandEffectState.Ready }
    }

    private fun AndroidHostCommandEffect.ticket(
        version: AndroidHostStateVersion,
    ) = AndroidPlatformStatePostCommitWorkTicket(
        committedHostStateVersion = version,
        commandRef = commandRef,
        effectID = effectID,
        kind = kind,
    )

    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(ref, revision, updatedAt)

    private fun canonicalDetail(value: String): String =
        AndroidRuntimeApplyOutcome.sanitizeError(value).ifBlank { "Start preparation failed" }

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .toLowercaseHex()

    private fun retryable(
        message: String,
        cause: Throwable? = null,
    ) = AndroidPlatformStartPrepareWorkerRetryableException(message, cause)

    private fun fail(message: String): Nothing =
        throw AndroidPlatformStartPrepareWorkerException(message)

    private data class Located(
        val authority: AndroidPlatformStateAuthority,
        val command: AndroidHostCommandRecord,
        val history: List<AndroidHostCommandEffect>,
        val index: Int,
        val effect: AndroidHostCommandEffect,
    )

    private data class StartPayload(
        val profileID: String,
        val smartRouting: Boolean,
        val expectedRoutingPolicySHA256: String?,
        val establishOnly: Boolean,
    )

    private class AndroidPlatformStartPayloadException(
        message: String,
        cause: Throwable? = null,
    ) : IllegalArgumentException(message, cause)

    private class AndroidPlatformStartTerminalPreparationException(
        message: String,
        cause: Throwable? = null,
    ) : IllegalStateException(message, cause)

    private companion object {
        const val PROFILE_ID = "profile_id"
        const val SMART_ROUTING = "smart_routing"
        const val EXPECTED_HOST_STATE_VERSION = "expected_host_state_version"
        const val EXPECTED_TUNNEL = "expected_tunnel"
        const val MAX_PROFILE_ID_LENGTH = 256
        const val CORE_SUCCESS_WITNESS = "core:start-artifact"
        const val CORE_REJECTION_WITNESS = "core:start-artifact-rejected"
        const val HOST_REJECTION_WITNESS = "host:start-preparation-rejected"
        const val PAYLOAD_REJECTION_WITNESS = "host:start-payload-rejected"
        val ALLOWED_PAYLOAD_FIELDS = setOf(
            AndroidStartRoutingPolicyExpectation.FIELD,
            ANDROID_START_VPN_PERMISSION_MODE,
            PROFILE_ID,
            SMART_ROUTING,
            EXPECTED_HOST_STATE_VERSION,
            EXPECTED_TUNNEL,
        )
        val SUCCESSOR_KINDS = setOf(
            AndroidHostCommandEffectKind.RequestVpnPermission,
            AndroidHostCommandEffectKind.StartNativeTunnel,
        )
    }

    private fun armDecisionCacheExpiry(
        prepared: AndroidPreparedTunnelArtifact,
        materialization: AndroidPlatformTunnelSessionMaterialization,
    ) {
        val validUntil = prepared.validUntilUnixSeconds
        if (validUntil == 0L) return
        if (validUntil < 0 || validUntil > Long.MAX_VALUE / 1_000L) {
            throw retryable("Core Start artifact expiry deadline is invalid")
        }
        try {
            expiryWakeScheduler.armDecisionCacheExpiry(
                AndroidPlatformDecisionCacheExpiryWakeArmRequest(
                    profileID = materialization.profileID,
                    sourceStateVersion = materialization.descriptor.sourceStateVersion,
                    provenance = AndroidPlatformDecisionCacheExpiryWakeProvenance.Session(
                        materialization.cursor,
                    ),
                    deadlineUnixMs = validUntil * 1_000L,
                ),
            )
        } catch (failure: Throwable) {
            throw retryable("Start decision-cache expiry wake is unavailable", failure)
        }
    }
}

package app.netpilot.android

import java.nio.charset.StandardCharsets

/** How Start proceeds after Core has durably materialized its artifact. */
internal sealed interface AndroidPlatformStartPermissionRoute {
    val successorEffectID: String

    data class Request(
        override val successorEffectID: String,
        val registration: AndroidVpnPermissionRequestRegistration,
    ) : AndroidPlatformStartPermissionRoute

    data class AlreadyGranted(
        override val successorEffectID: String,
    ) : AndroidPlatformStartPermissionRoute

    /** Let Android establish with its existing permission and owner; no permission request. */
    data class EstablishOnly(
        override val successorEffectID: String,
    ) : AndroidPlatformStartPermissionRoute
}

/**
 * A post-commit wake-up hint, never authority to execute the effect.
 *
 * The worker must re-read and claim the named Ready row. This ticket therefore remains harmless if
 * delivery is duplicated, delayed, or lost after the Store commit.
 */
internal data class AndroidPlatformStatePostCommitWorkTicket(
    val committedHostStateVersion: AndroidHostStateVersion,
    val commandRef: AndroidHostCommandRef,
    val effectID: String,
    val kind: AndroidHostCommandEffectKind,
)

/** A pure transition either emits one complete Store CAS or proves an exact durable replay. */
internal sealed interface AndroidPlatformStateAuthorityTransition {
    data class Commit(
        val transaction: AndroidPlatformStateAuthorityCommit,
        val postCommitWork: AndroidPlatformStatePostCommitWorkTicket?,
    ) : AndroidPlatformStateAuthorityTransition {
        init {
            postCommitWork?.let { work ->
                val host = transaction.authority.host
                val effect = host.effectHistories[work.commandRef.logicalID]
                    .orEmpty()
                    .singleOrNull { it.effectID == work.effectID }
                    ?: throw AndroidPlatformStateAuthorityTransitionException(
                        "post-commit work does not name a retained effect",
                    )
                if (
                    work.committedHostStateVersion != host.version ||
                    effect.commandRef != work.commandRef ||
                    effect.kind != work.kind ||
                    effect.state != AndroidHostCommandEffectState.Ready
                ) {
                    throw AndroidPlatformStateAuthorityTransitionException(
                        "post-commit work does not bind the committed Ready effect",
                    )
                }
            }
        }
    }

    data class Replay(
        val authority: AndroidPlatformStateAuthority,
    ) : AndroidPlatformStateAuthorityTransition
}

internal class AndroidPlatformStateAuthorityTransitionException(
    message: String,
) : IllegalStateException(message)

/**
 * Pure, storage-neutral composition policy for the StartTunnel authority slices.
 *
 * Host command/effect/lifecycle mutations and session projection mutations first produce immutable
 * candidates. Only their joined, fully validated stage Authority is exposed as a Store commit; a
 * half-applied Host/lifecycle/session projection can never escape this policy.
 */
internal object AndroidPlatformStateAuthorityTransitionPolicy {
    /** Reserves Start and its Core preparation effect against the exact current tunnel cursor. */
    fun reserveStart(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        prepareEffectID: String,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        val candidate = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            aggregate = current.host,
            command = command,
            firstEffect = AndroidHostDurableEffectSpec(
                effectID = prepareEffectID,
                kind = AndroidHostCommandEffectKind.PrepareStartArtifact,
                targetSession = command.targetSession,
            ),
            nowUnixMs = nowUnixMs,
        )
        if (!candidate.changed) {
            requireStartReservationReplay(current, command, prepareEffectID)
            return AndroidPlatformStateAuthorityTransition.Replay(current)
        }
        requireStartReservation(current, command)
        return commit(
            current = current,
            hostCandidate = candidate,
            tunnelSession = current.tunnelSession,
            corruptTunnelSnapshot = current.corruptTunnelSnapshot,
            permissionRequests = current.permissionRequests,
            artifactWrites = emptyList(),
            wakeEffectID = prepareEffectID,
        )
    }

    /**
     * Settles Core preparation and atomically enters one of the only legal Start successors:
     * PendingPermission + RequestVpnPermission or Active/Pending + StartNativeTunnel.
     */
    fun continuePreparedStart(
        current: AndroidPlatformStateAuthority,
        prepareProof: AndroidHostCommandEffectProof,
        desired: AndroidPlatformTunnelSessionMaterialization,
        permissionRoute: AndroidPlatformStartPermissionRoute,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        requireSuccessfulPreparation(prepareProof, desired)
        val successorKind = when (permissionRoute) {
            is AndroidPlatformStartPermissionRoute.Request ->
                AndroidHostCommandEffectKind.RequestVpnPermission
            is AndroidPlatformStartPermissionRoute.AlreadyGranted,
            is AndroidPlatformStartPermissionRoute.EstablishOnly ->
                AndroidHostCommandEffectKind.StartNativeTunnel
        }
        val candidate = AndroidHostDurableAggregatePolicy.settleAndEnqueue(
            aggregate = current.host,
            effectID = prepareProof.claim.effectID,
            proof = prepareProof,
            nextSpec = AndroidHostDurableEffectSpec(
                effectID = permissionRoute.successorEffectID,
                kind = successorKind,
                targetSession = prepareProof.claim.targetSession,
                desiredSession = desired.cursor,
                desiredArtifact = desired.descriptor,
            ),
            nowUnixMs = nowUnixMs,
        )
        if (candidate.changed) {
            requireDesiredSuccessor(
                current.command(prepareProof.claim.commandRef),
                desired.cursor,
            )
        }
        val phase = when (permissionRoute) {
            is AndroidPlatformStartPermissionRoute.Request ->
                AndroidTunnelSessionPhase.PendingPermission
            is AndroidPlatformStartPermissionRoute.AlreadyGranted,
            is AndroidPlatformStartPermissionRoute.EstablishOnly ->
                AndroidTunnelSessionPhase.Active
        }
        val projection = AndroidPlatformTunnelSessionTransitionPolicy.startDesired(
            current = current.tunnelProjection(),
            committedHostStateVersion = candidate.next.version,
            desired = desired,
            phase = phase,
        )
        val permissions = when (permissionRoute) {
            is AndroidPlatformStartPermissionRoute.Request -> listOf(
                permissionRoute.registration.also { registration ->
                    requirePermissionRegistration(
                        registration = registration,
                        desired = desired,
                        effectCreatedUnixMs = candidate.next.effect(
                            prepareProof.claim.commandRef,
                            permissionRoute.successorEffectID,
                        ).createdUnixMs,
                        command = candidate.next.command(prepareProof.claim.commandRef),
                    )
                },
            )
            is AndroidPlatformStartPermissionRoute.AlreadyGranted,
            is AndroidPlatformStartPermissionRoute.EstablishOnly -> emptyList()
        }
        val next = joinedAuthority(
            current = current,
            host = candidate.next,
            projection = projection,
            permissionRequests = permissions,
        )
        if (!candidate.changed) return exactReplay(current, next)
        val artifactWrite = AndroidPlatformArtifactContentWrite(
            desired.descriptor.content,
            desired.config.toByteArray(StandardCharsets.UTF_8),
        )
        return commit(
            current = current,
            hostCandidate = candidate,
            authority = next,
            artifactWrites = listOf(artifactWrite),
            wakeEffectID = permissionRoute.successorEffectID,
        )
    }

    /** Clears the exact permission correlation and dispatches native Start in the same CAS. */
    fun grantVpnPermission(
        current: AndroidPlatformStateAuthority,
        permissionProof: AndroidHostCommandEffectProof,
        desired: AndroidPlatformTunnelSessionMaterialization,
        startNativeEffectID: String,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        if (
            permissionProof.outcome != AndroidHostCommandEffectProofOutcome.Succeeded ||
            permissionProof.permissionGranted != true
        ) {
            fail("permission grant requires an exact granted success proof")
        }
        val candidate = AndroidHostDurableAggregatePolicy.settleAndEnqueue(
            aggregate = current.host,
            effectID = permissionProof.claim.effectID,
            proof = permissionProof,
            nextSpec = AndroidHostDurableEffectSpec(
                effectID = startNativeEffectID,
                kind = AndroidHostCommandEffectKind.StartNativeTunnel,
                targetSession = permissionProof.claim.targetSession,
                desiredSession = desired.cursor,
                desiredArtifact = desired.descriptor,
            ),
            nowUnixMs = nowUnixMs,
        )
        if (candidate.changed) {
            requirePendingStartCommand(
                current.command(permissionProof.claim.commandRef),
                desired.cursor,
            )
            requirePermissionResult(current, desired, expectedResult = true)
        }
        val projection = AndroidPlatformTunnelSessionTransitionPolicy.grantPermission(
            current = current.tunnelProjection(),
            committedHostStateVersion = candidate.next.version,
            desired = desired,
        )
        val next = joinedAuthority(
            current = current,
            host = candidate.next,
            projection = projection,
            permissionRequests = emptyList(),
        )
        if (!candidate.changed) return exactReplay(current, next)
        return commit(
            current = current,
            hostCandidate = candidate,
            authority = next,
            artifactWrites = emptyList(),
            wakeEffectID = startNativeEffectID,
        )
    }

    /**
     * Converts an expired native Start claim into exact uncertain evidence in one Authority CAS.
     * The effect is not made Ready and no work is reissued until external reconciliation proves an
     * outcome.
     */
    fun expireNativeStartToUnknown(
        current: AndroidPlatformStateAuthority,
        unknownProof: AndroidHostCommandEffectProof,
        desired: AndroidPlatformTunnelSessionMaterialization,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        if (
            unknownProof.claim.kind != AndroidHostCommandEffectKind.StartNativeTunnel ||
            unknownProof.outcome != AndroidHostCommandEffectProofOutcome.Unknown ||
            unknownProof.detail.isNullOrBlank() ||
            unknownProof.claim.desiredSession != desired.cursor ||
            unknownProof.claim.desiredArtifact != desired.descriptor
        ) {
            fail("native Start expiry does not bind its exact desired session and Unknown proof")
        }
        val candidate = AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
            aggregate = current.host,
            effectID = unknownProof.claim.effectID,
            proof = unknownProof,
            nowUnixMs = nowUnixMs,
        )
        val projection = AndroidPlatformTunnelSessionTransitionPolicy.nativeStartUnknown(
            current = current.tunnelProjection(),
            committedHostStateVersion = candidate.next.version,
            desired = desired,
            detail = requireNotNull(unknownProof.detail),
        )
        val next = joinedAuthority(
            current = current,
            host = candidate.next,
            projection = projection,
            permissionRequests = current.permissionRequests,
        )
        if (!candidate.changed) return exactReplay(current, next)
        return commit(
            current = current,
            hostCandidate = candidate,
            authority = next,
            artifactWrites = emptyList(),
            wakeEffectID = null,
        )
    }

    /**
     * Positively reconciles a Claimed or Unknown native Start and terminally commits its command.
     * Artifact promotion, runtime APPLIED proof, ownership release, and command completion share
     * one Store CAS.
     */
    fun completeNativeStartSuccess(
        current: AndroidPlatformStateAuthority,
        nativeProof: AndroidHostCommandEffectProof,
        desired: AndroidPlatformTunnelSessionMaterialization,
        commandFence: AndroidHostCommandRecord,
        resultJSON: String = "{}",
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        val desiredOwner = AndroidTunnelArtifactOwner(desired.cursor, desired.descriptor)
        val durableCommand = current.host.commands[commandFence.ref.logicalID]
        val terminalReplay = durableCommand?.ref == commandFence.ref &&
            durableCommand.state.terminal &&
            current.host.artifactLifecycle.phase == AndroidTunnelArtifactLifecyclePhase.Stable &&
            current.host.artifactLifecycle.applied == desiredOwner
        val startOperationMatches = when (commandFence.ref.operation) {
            AndroidHostCommandOperation.StartTunnel -> commandFence.targetSession == desired.cursor
            AndroidHostCommandOperation.RestoreNativeRuntime ->
                commandFence.targetSession ==
                    current.host.artifactLifecycle.transitionBaseCursor || terminalReplay
            AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot ->
                commandFence.targetSession ==
                    current.host.artifactLifecycle.transitionBaseCursor
            else -> false
        }
        if (
            nativeProof.claim.kind != AndroidHostCommandEffectKind.StartNativeTunnel ||
            nativeProof.outcome != AndroidHostCommandEffectProofOutcome.Succeeded ||
            nativeProof.desiredArtifact != desired.descriptor ||
            nativeProof.claim.desiredSession != desired.cursor ||
            nativeProof.claim.desiredArtifact != desired.descriptor ||
            commandFence.ref != nativeProof.claim.commandRef ||
            !startOperationMatches ||
            commandFence.phase != AndroidHostCommandPhase.Dispatched ||
            commandFence.state != AndroidHostCommandState.Running ||
            current.host.artifactLifecycle.desired != desiredOwner && !terminalReplay
        ) {
            fail("native Start success does not bind its exact command, session, and artifact")
        }
        // A Stop durably reserved behind this exact native Start wins. Commit the native evidence
        // without releasing the displaced lifecycle owner; the shared post-handler promoter then
        // performs Stop takeover in its own exact Host CAS.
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
        val projection = AndroidPlatformTunnelSessionTransitionPolicy.nativeStartSucceeded(
            current = current.tunnelProjection(),
            committedHostStateVersion = candidate.next.version,
            desired = desired,
        )
        val next = joinedAuthority(
            current = current,
            host = candidate.next,
            projection = projection,
            permissionRequests = current.permissionRequests,
        )
        if (!candidate.changed) return exactReplay(current, next)
        return commit(
            current = current,
            hostCandidate = candidate,
            authority = next,
            artifactWrites = emptyList(),
            wakeEffectID = null,
        )
    }

    /**
     * Terminally rejects permission denial/failure/cancellation and writes its exact stopped
     * successor fence without ever dispatching the prepared artifact to native code.
     */
    fun rejectVpnPermission(
        current: AndroidPlatformStateAuthority,
        permissionProof: AndroidHostCommandEffectProof,
        desired: AndroidPlatformTunnelSessionMaterialization,
        stoppedCursor: AndroidTunnelSessionCursor,
        commandFence: AndroidHostCommandRecord,
        error: AndroidHostCommandError,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        requirePermissionRejection(permissionProof, error)
        requirePendingStartCommand(commandFence, desired.cursor)
        val candidate = AndroidHostDurableAggregatePolicy.settleAndComplete(
            aggregate = current.host,
            effectID = permissionProof.claim.effectID,
            proof = permissionProof,
            expectedCommand = commandFence,
            error = error,
            stoppedCursor = stoppedCursor,
            nowUnixMs = nowUnixMs,
        )
        if (candidate.changed) {
            requirePermissionResult(
                current,
                desired,
                expectedResult = permissionProof.permissionGranted,
            )
        }
        val projection = AndroidPlatformTunnelSessionTransitionPolicy.denyPermission(
            current = current.tunnelProjection(),
            committedHostStateVersion = candidate.next.version,
            desired = desired,
            stoppedCursor = stoppedCursor,
        )
        val next = joinedAuthority(
            current = current,
            host = candidate.next,
            projection = projection,
            permissionRequests = emptyList(),
        )
        if (!candidate.changed) return exactReplay(current, next)
        return commit(
            current = current,
            hostCandidate = candidate,
            authority = next,
            artifactWrites = emptyList(),
            wakeEffectID = null,
        )
    }

    /** Terminal preparation failure leaves the pre-Start session projection unchanged. */
    fun rejectStartPreparation(
        current: AndroidPlatformStateAuthority,
        prepareProof: AndroidHostCommandEffectProof,
        commandFence: AndroidHostCommandRecord,
        error: AndroidHostCommandError,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        if (
            prepareProof.claim.kind != AndroidHostCommandEffectKind.PrepareStartArtifact ||
            prepareProof.outcome != AndroidHostCommandEffectProofOutcome.FailedTerminal ||
            error.retryable
        ) {
            fail("Start preparation rejection requires a terminal preparation proof and error")
        }
        val candidate = AndroidHostDurableAggregatePolicy.settleAndComplete(
            aggregate = current.host,
            effectID = prepareProof.claim.effectID,
            proof = prepareProof,
            expectedCommand = commandFence,
            error = error,
            nowUnixMs = nowUnixMs,
        )
        val projection = carryProjection(current, candidate.next.version)
        val next = joinedAuthority(
            current = current,
            host = candidate.next,
            projection = projection,
            permissionRequests = current.permissionRequests,
        )
        if (!candidate.changed) return exactReplay(current, next)
        return commit(
            current = current,
            hostCandidate = candidate,
            authority = next,
            artifactWrites = emptyList(),
            wakeEffectID = null,
        )
    }

    private fun commit(
        current: AndroidPlatformStateAuthority,
        hostCandidate: AndroidHostDurableCasCandidate,
        tunnelSession: AndroidTunnelSession?,
        corruptTunnelSnapshot: AndroidCorruptTunnelSnapshot?,
        permissionRequests: List<AndroidVpnPermissionRequestRegistration>,
        artifactWrites: List<AndroidPlatformArtifactContentWrite>,
        wakeEffectID: String?,
    ): AndroidPlatformStateAuthorityTransition = commit(
        current = current,
        hostCandidate = hostCandidate,
        authority = AndroidPlatformStateAuthority(
            host = hostCandidate.next,
            tunnelSession = tunnelSession,
            corruptTunnelSnapshot = corruptTunnelSnapshot,
            preferences = current.preferences,
            permissionRequests = permissionRequests,
            dedupeFloorUnixMs = hostCandidate.next.dedupeFloorUnixMs,
        ),
        artifactWrites = artifactWrites,
        wakeEffectID = wakeEffectID,
    )

    private fun settleEvidenceOnly(
        aggregate: AndroidHostDurableAggregate,
        proof: AndroidHostCommandEffectProof,
        nowUnixMs: Long,
    ): AndroidHostDurableCasCandidate {
        val effect = aggregate.effectHistories.values.flatten()
            .singleOrNull { it.effectID == proof.claim.effectID }
            ?: fail("native Start evidence target is absent")
        return if (effect.state == AndroidHostCommandEffectState.Unknown) {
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
            ?: fail("Reserved Stop lost its native Start execution owner")
        return waiter.blockingOwnerRef == claim.commandRef &&
            waiter.blockingEffectID == claim.effectID &&
            owner.command.ref == claim.commandRef
    }

    private fun commit(
        current: AndroidPlatformStateAuthority,
        hostCandidate: AndroidHostDurableCasCandidate,
        authority: AndroidPlatformStateAuthority,
        artifactWrites: List<AndroidPlatformArtifactContentWrite>,
        wakeEffectID: String?,
    ): AndroidPlatformStateAuthorityTransition {
        if (!hostCandidate.changed) fail("unchanged Host candidate cannot create a Store commit")
        if (
            hostCandidate.expectedVersion != current.host.version ||
            hostCandidate.expectedArtifactFence !=
            AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle)
        ) {
            fail("Host candidate does not bind the exact current Authority fence")
        }
        val transaction = AndroidPlatformStateAuthorityCommit(
            expectedHostStateVersion = hostCandidate.expectedVersion,
            expectedArtifactFence = hostCandidate.expectedArtifactFence,
            authority = authority,
            artifactWrites = artifactWrites,
        )
        val work = wakeEffectID?.let { effectID ->
            val effect = authority.host.effectHistories.values.flatten()
                .singleOrNull { it.effectID == effectID }
                ?: fail("post-commit wake-up effect is absent")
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
        permissionRequests: List<AndroidVpnPermissionRequestRegistration>,
    ): AndroidPlatformStateAuthority {
        if (projection.hostStateVersion != host.version) {
            fail("session projection and Host candidate versions disagree")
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

    private fun carryProjection(
        current: AndroidPlatformStateAuthority,
        committedVersion: AndroidHostStateVersion,
    ): AndroidPlatformTunnelSessionProjection {
        if (committedVersion == current.host.version) return current.tunnelProjection()
        if (
            !committedVersion.sameLineage(current.host.version) ||
            committedVersion.generation != current.host.version.generation + 1
        ) {
            fail("unchanged session projection does not advance with its exact Host candidate")
        }
        return AndroidPlatformTunnelSessionProjection(
            hostStateVersion = committedVersion,
            tunnelSession = current.tunnelSession,
            corruptTunnelSnapshot = current.corruptTunnelSnapshot,
        )
    }

    private fun exactReplay(
        current: AndroidPlatformStateAuthority,
        expected: AndroidPlatformStateAuthority,
    ): AndroidPlatformStateAuthorityTransition.Replay {
        if (current != expected) fail("Host replay does not match the complete Authority outcome")
        return AndroidPlatformStateAuthorityTransition.Replay(current)
    }

    private fun requireStartReservation(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
    ) {
        if (
            command.ref.operation != AndroidHostCommandOperation.StartTunnel ||
            command.phase != AndroidHostCommandPhase.Preparing ||
            command.state != AndroidHostCommandState.Running ||
            command.targetSession != current.tunnelSession?.cursor() ||
            current.corruptTunnelSnapshot != null ||
            current.tunnelSession?.phase !in setOf(null, AndroidTunnelSessionPhase.Stopped)
        ) {
            fail("Start reservation does not bind an absent or exact stopped tunnel baseline")
        }
    }

    private fun requireStartReservationReplay(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
        prepareEffectID: String,
    ) {
        val durable = current.host.commands[command.ref.logicalID]
            ?: fail("Start reservation replay has no durable command")
        val prepare = current.host.effectHistories[command.ref.logicalID]
            .orEmpty()
            .firstOrNull()
            ?: fail("Start reservation replay has no preparation effect")
        if (
            durable.ref != command.ref ||
            durable.canonicalPayload != command.canonicalPayload ||
            prepare.effectID != prepareEffectID ||
            prepare.kind != AndroidHostCommandEffectKind.PrepareStartArtifact ||
            prepare.targetSession != command.targetSession
        ) {
            fail("Start reservation replay differs from the durable reservation")
        }
    }

    private fun requireSuccessfulPreparation(
        proof: AndroidHostCommandEffectProof,
        desired: AndroidPlatformTunnelSessionMaterialization,
    ) {
        if (
            proof.claim.kind != AndroidHostCommandEffectKind.PrepareStartArtifact ||
            proof.outcome != AndroidHostCommandEffectProofOutcome.Succeeded ||
            proof.desiredArtifact != desired.descriptor
        ) {
            fail("Start continuation does not bind an exact successful preparation proof")
        }
    }

    private fun requireDesiredSuccessor(
        command: AndroidHostCommandRecord,
        desiredCursor: AndroidTunnelSessionCursor,
    ) {
        if (
            command.ref.operation != AndroidHostCommandOperation.StartTunnel ||
            command.state != AndroidHostCommandState.Running ||
            command.phase != AndroidHostCommandPhase.Preparing ||
            command.targetSession == desiredCursor
        ) {
            fail("prepared Start command does not own a distinct desired successor")
        }
    }

    private fun requirePendingStartCommand(
        command: AndroidHostCommandRecord,
        desiredCursor: AndroidTunnelSessionCursor,
    ) {
        if (
            command.ref.operation != AndroidHostCommandOperation.StartTunnel ||
            command.phase != AndroidHostCommandPhase.WaitingExternal ||
            command.state != AndroidHostCommandState.Running ||
            command.targetSession != desiredCursor
        ) {
            fail("VPN permission proof does not bind the pending Start command")
        }
    }

    private fun requirePermissionRegistration(
        registration: AndroidVpnPermissionRequestRegistration,
        desired: AndroidPlatformTunnelSessionMaterialization,
        effectCreatedUnixMs: Long,
        command: AndroidHostCommandRecord,
    ) {
        if (
            !AndroidHostVpnPermissionPolicy.manages(registration.requestCode) ||
            registration.ref != desired.cursor.ref ||
            registration.resultGranted != null ||
            registration.requestedAt < effectCreatedUnixMs ||
            registration.requestedAt > command.ref.expiresUnixMs
        ) {
            fail("VPN permission registration does not bind the exact successor effect")
        }
    }

    private fun requirePermissionResult(
        current: AndroidPlatformStateAuthority,
        desired: AndroidPlatformTunnelSessionMaterialization,
        expectedResult: Boolean?,
    ) {
        val registration = current.permissionRequests.singleOrNull()
            ?: fail("VPN permission transition omitted its exact correlation")
        if (
            registration.ref != desired.cursor.ref ||
            registration.resultGranted != expectedResult
        ) {
            fail("VPN permission result does not match its durable correlation")
        }
    }

    private fun requirePermissionRejection(
        proof: AndroidHostCommandEffectProof,
        error: AndroidHostCommandError,
    ) {
        if (
            proof.claim.kind != AndroidHostCommandEffectKind.RequestVpnPermission ||
            error.retryable
        ) {
            fail("VPN permission rejection does not bind a terminal permission outcome")
        }
        val valid = when (proof.outcome) {
            AndroidHostCommandEffectProofOutcome.Succeeded -> proof.permissionGranted == false
            AndroidHostCommandEffectProofOutcome.FailedTerminal,
            AndroidHostCommandEffectProofOutcome.Cancelled,
            -> proof.permissionGranted == null
            AndroidHostCommandEffectProofOutcome.Unknown,
            AndroidHostCommandEffectProofOutcome.NotApplied,
            AndroidHostCommandEffectProofOutcome.RuntimeLost,
            -> false
        }
        if (!valid) fail("VPN permission rejection proof is not terminal")
    }

    private fun AndroidPlatformStateAuthority.command(
        ref: AndroidHostCommandRef,
    ): AndroidHostCommandRecord = host.commands[ref.logicalID]
        ?.takeIf { it.ref == ref }
        ?: fail("Host command proof is stale")

    private fun AndroidHostDurableAggregate.command(
        ref: AndroidHostCommandRef,
    ): AndroidHostCommandRecord = commands[ref.logicalID]
        ?.takeIf { it.ref == ref }
        ?: fail("Host candidate command is stale")

    private fun AndroidHostDurableAggregate.effect(
        ref: AndroidHostCommandRef,
        effectID: String,
    ): AndroidHostCommandEffect = effectHistories[ref.logicalID]
        .orEmpty()
        .singleOrNull { it.effectID == effectID }
        ?: fail("Host candidate effect is stale")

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

    private fun fail(message: String): Nothing =
        throw AndroidPlatformStateAuthorityTransitionException(message)
}

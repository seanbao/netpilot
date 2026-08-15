package app.netpilot.android

/** The durable Android framework result after its exact permission effect has been claimed. */
internal enum class AndroidPlatformVpnPermissionSettlementDecision {
    Granted,
    DeniedOrCancelled,
}

/** Wake-only boundary used after the complete Authority transaction has committed. */
internal fun interface AndroidPlatformVpnPermissionPostCommitScheduler {
    fun schedule(ticket: AndroidPlatformStatePostCommitWorkTicket)
}

internal sealed interface AndroidPlatformVpnPermissionSettlementResult {
    data class Committed(
        val authority: AndroidPlatformStateAuthority,
        val decision: AndroidPlatformVpnPermissionSettlementDecision,
    ) : AndroidPlatformVpnPermissionSettlementResult

    data class Replayed(
        val authority: AndroidPlatformStateAuthority,
        val decision: AndroidPlatformVpnPermissionSettlementDecision,
        val rewokeReadySuccessor: Boolean,
    ) : AndroidPlatformVpnPermissionSettlementResult

    /** A durable Stop won the Authority CAS after callback capture; no Start work may be revived. */
    data class SupersededByStop(
        val authority: AndroidPlatformStateAuthority,
    ) : AndroidPlatformVpnPermissionSettlementResult
}

internal class AndroidPlatformVpnPermissionSettlementException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

/**
 * Settles only the exact durable `RequestVpnPermission` claim whose O(1) Activity callback result
 * is already persisted in the complete platform Authority.
 *
 * The claim supplied by a wake is never trusted as current authority. Every bounded attempt enters
 * the Repository transition owner and verifies the complete Start/permission correlation against
 * that exact current Authority. A callback may legitimately outlive the short worker lease: an
 * expired Claimed row first becomes Unknown in its own transition, then only the exact durable
 * callback registration may resolve it. Framework/native work is never released before that
 * resolution CAS. A retry after a committed grant may only re-wake its exact Ready native
 * successor; a denied/cancelled result has no successor or work.
 */
internal class AndroidPlatformVpnPermissionResultSettlementWorker(
    private val repository: AndroidPlatformStateRepository,
    private val scheduler: AndroidPlatformVpnPermissionPostCommitScheduler,
) {
    fun settle(
        claim: AndroidHostCommandEffectClaim,
        nowUnixMs: Long,
    ): AndroidPlatformVpnPermissionSettlementResult {
        requireInput(claim, nowUnixMs)
        var lastConflict: AndroidPlatformStateConflictException? = null
        repeat(MAX_CAS_ATTEMPTS) {
            val applied = try {
                repository.applyAuthorityTransition { current ->
                    val located = locate(current, claim)
                    if (
                        located.effect.state == AndroidHostCommandEffectState.Cancelled ||
                        located.effect.state !in PENDING_SETTLEMENT_STATES
                    ) {
                        return@applyAuthorityTransition AndroidPlatformStateAuthorityTransition.Replay(
                            current,
                        )
                    }

                    // Validate the callback correlation before either the Unknown barrier or final
                    // settlement. A losing Store CAS carries none of these objects forward: the
                    // next bounded attempt reconstructs every proof from its new owner current.
                    val context = requireExactPendingContext(located, claim, nowUnixMs)
                    val granted = context.registration.resultGranted
                        ?: fail("VPN permission callback result is not durable")
                    if (
                        located.effect.state == AndroidHostCommandEffectState.Claimed &&
                        nowUnixMs >= claim.leaseUntilUnixMs
                    ) {
                        return@applyAuthorityTransition expireToUnknown(current, claim, nowUnixMs)
                    }

                    val proof = AndroidHostCommandEffectProof(
                        proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                            claim,
                            AndroidHostCommandEffectProofOutcome.Succeeded,
                        ),
                        claim = claim,
                        outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
                        observedUnixMs = nowUnixMs,
                        permissionGranted = granted,
                        externalWitnessID = PERMISSION_RESULT_WITNESS,
                    )
                    if (granted) {
                        AndroidPlatformStateAuthorityTransitionPolicy.grantVpnPermission(
                            current = current,
                            permissionProof = proof,
                            desired = context.desired,
                            startNativeEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(
                                claim.commandRef,
                                claim.ordinal + 1,
                            ),
                            nowUnixMs = nowUnixMs,
                        )
                    } else {
                        AndroidPlatformStateAuthorityTransitionPolicy.rejectVpnPermission(
                            current = current,
                            permissionProof = proof,
                            desired = context.desired,
                            stoppedCursor =
                                AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
                                    claim.commandRef,
                                    context.desired.cursor,
                                    nowUnixMs,
                                ),
                            commandFence = located.command,
                            error = AndroidHostCommandError(
                                code = AndroidHostCommandErrorCode.PermissionDenied,
                                message = PERMISSION_DENIED_MESSAGE,
                                retryable = false,
                            ),
                            nowUnixMs = nowUnixMs,
                        )
                    }
                }
            } catch (conflict: AndroidPlatformStateConflictException) {
                lastConflict = conflict
                return@repeat
            }
            val located = locate(applied.authority, claim)
            if (!applied.committed) {
                if (located.effect.state == AndroidHostCommandEffectState.Cancelled) {
                    return replayStopCancellation(located, claim)
                }
                if (located.effect.state !in PENDING_SETTLEMENT_STATES) {
                    return replaySettledStage(located, claim)
                }
                fail("pending VPN permission unexpectedly produced an Authority replay")
            }
            if (located.effect.state == AndroidHostCommandEffectState.Unknown) {
                if (applied.postCommitWork != null) {
                    fail("expired VPN permission claim unexpectedly released successor work")
                }
                return@repeat
            }
            val settled = requireSettledStage(located, claim)
            if (settled.granted && settled.readySuccessor == null) {
                fail("committed VPN permission grant omitted its Ready successor")
            }
            val expectedWork = settled.readySuccessor?.ticket(applied.authority.host.version)
            if (applied.postCommitWork != expectedWork) {
                fail("VPN permission settlement lost its exact post-commit successor")
            }
            applied.postCommitWork?.let(scheduler::schedule)
            return AndroidPlatformVpnPermissionSettlementResult.Committed(
                authority = applied.authority,
                decision = settled.granted.decision(),
            )
        }
        throw AndroidPlatformVpnPermissionSettlementException(
            "concurrent platform mutations exhausted bounded VPN permission settlement",
            lastConflict,
        )
    }

    /**
     * Lease expiry revokes the process worker capability, not the framework callback correlation.
     * Preserve the global outbox rule that an expired claim crosses Unknown before any positive
     * evidence can settle it; the following resolution therefore cannot bypass an elapsed lease.
     */
    private fun expireToUnknown(
        current: AndroidPlatformStateAuthority,
        claim: AndroidHostCommandEffectClaim,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition.Commit {
        val proof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                claim,
                AndroidHostCommandEffectProofOutcome.Unknown,
            ),
            claim = claim,
            outcome = AndroidHostCommandEffectProofOutcome.Unknown,
            observedUnixMs = nowUnixMs,
            externalWitnessID = EXPIRED_PERMISSION_CLAIM_WITNESS,
            detail = EXPIRED_PERMISSION_CLAIM_DETAIL,
        )
        val candidate = AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
            aggregate = current.host,
            effectID = claim.effectID,
            proof = proof,
            nowUnixMs = nowUnixMs,
        )
        if (
            !candidate.changed ||
            candidate.expectedVersion != current.host.version ||
            candidate.expectedArtifactFence !=
            AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle)
        ) {
            fail("expired VPN permission claim lost its exact Authority fence")
        }
        return AndroidPlatformStateAuthorityTransition.Commit(
            transaction = AndroidPlatformStateAuthorityCommit(
                expectedHostStateVersion = candidate.expectedVersion,
                expectedArtifactFence = candidate.expectedArtifactFence,
                authority = current.copy(
                    host = candidate.next,
                    dedupeFloorUnixMs = candidate.next.dedupeFloorUnixMs,
                ),
            ),
            postCommitWork = null,
        )
    }

    private fun requireInput(
        claim: AndroidHostCommandEffectClaim,
        nowUnixMs: Long,
    ) {
        if (
            nowUnixMs <= 0 ||
            claim.kind != AndroidHostCommandEffectKind.RequestVpnPermission ||
            claim.ordinal != PERMISSION_EFFECT_ORDINAL ||
            claim.commandRef.operation != AndroidHostCommandOperation.StartTunnel
        ) {
            fail("VPN permission settlement input is not the exact Start permission claim")
        }
    }

    private fun locate(
        authority: AndroidPlatformStateAuthority,
        claim: AndroidHostCommandEffectClaim,
    ): Located {
        val command = authority.host.commands[claim.commandRef.logicalID]
            ?.takeIf { it.ref == claim.commandRef }
            ?: fail("VPN permission claim command is absent or stale")
        val history = authority.host.effectHistories[claim.commandRef.logicalID]
            ?: fail("VPN permission claim history is absent")
        val matches = history.withIndex().filter { (_, effect) -> effect.effectID == claim.effectID }
        if (matches.size != 1) fail("VPN permission claimed effect is absent or duplicated")
        val indexed = matches.single()
        return Located(authority, command, history, indexed.index, indexed.value)
    }

    private fun requireExactPendingContext(
        located: Located,
        claim: AndroidHostCommandEffectClaim,
        nowUnixMs: Long,
    ): ClaimedContext {
        val effect = located.effect
        val command = located.command
        val desiredCursor = claim.desiredSession
            ?: fail("VPN permission claim omitted its desired session")
        val desiredArtifact = claim.desiredArtifact
            ?: fail("VPN permission claim omitted its desired artifact")
        val predecessor = located.history.getOrNull(located.index - 1)
            ?: fail("VPN permission claim omitted its preparation predecessor")
        val session = located.authority.tunnelSession
            ?: fail("VPN permission claim omitted its pending session")
        val registration = located.authority.permissionRequests.singleOrNull()
            ?: fail("VPN permission claim omitted its exact callback correlation")
        if (
            effect.state !in PENDING_SETTLEMENT_STATES ||
            !effect.matchesClaimBase(claim) ||
            effect.effectID != AndroidPlatformHostCommandIdentityPolicy.effectID(
                command.ref,
                PERMISSION_EFFECT_ORDINAL,
            ) ||
            located.index != (PERMISSION_EFFECT_ORDINAL - 1L).toInt() ||
            predecessor.ordinal != PREPARATION_EFFECT_ORDINAL ||
            predecessor.effectID != AndroidPlatformHostCommandIdentityPolicy.effectID(
                command.ref,
                PREPARATION_EFFECT_ORDINAL,
            ) ||
            predecessor.kind != AndroidHostCommandEffectKind.PrepareStartArtifact ||
            predecessor.state != AndroidHostCommandEffectState.Succeeded ||
            predecessor.desiredArtifact != desiredArtifact ||
            command.phase != AndroidHostCommandPhase.WaitingExternal ||
            command.state != AndroidHostCommandState.Running ||
            command.targetSession != desiredCursor ||
            located.authority.host.lifecycleOwnership.executionOwner?.command != command ||
            located.authority.host.tunnelPhase != AndroidTunnelSessionPhase.PendingPermission ||
            located.authority.corruptTunnelSnapshot != null ||
            session.phase != AndroidTunnelSessionPhase.PendingPermission ||
            session.cursor() != desiredCursor ||
            registration.requestCode != AndroidPlatformHostCommandIdentityPolicy.permissionRequestCode(
                command.ref,
            ) ||
            registration.ref != desiredCursor.ref ||
            registration.requestedAt < effect.createdUnixMs ||
            registration.requestedAt > command.ref.expiresUnixMs ||
            nowUnixMs < effect.updatedUnixMs
        ) {
            fail("VPN permission claim is stale or not the exact durable Start owner")
        }
        val desired = try {
            AndroidPlatformTunnelSessionMaterialization(
                cursor = desiredCursor,
                descriptor = desiredArtifact,
                config = session.config
                    ?: fail("VPN permission pending session omitted its desired config"),
                profileID = session.profileID
                    ?: fail("VPN permission pending session omitted its profile"),
                clashPort = session.clashPort
                    ?: fail("VPN permission pending session omitted its Clash port"),
            )
        } catch (failure: AndroidPlatformVpnPermissionSettlementException) {
            throw failure
        } catch (_: Throwable) {
            fail("VPN permission pending session does not match its exact artifact")
        }
        if (
            session.configHash != desiredArtifact.sha256 ||
            session.configCoreStateVersion != desiredArtifact.sourceStateVersion ||
            session.smartRouting != desiredArtifact.smartRouting
        ) {
            fail("VPN permission pending session provenance is stale")
        }
        return ClaimedContext(registration, desired)
    }

    private fun replaySettledStage(
        located: Located,
        claim: AndroidHostCommandEffectClaim,
    ): AndroidPlatformVpnPermissionSettlementResult.Replayed {
        val settled = requireSettledStage(located, claim)
        val ready = settled.readySuccessor
        ready?.let { scheduler.schedule(it.ticket(located.authority.host.version)) }
        return AndroidPlatformVpnPermissionSettlementResult.Replayed(
            authority = located.authority,
            decision = settled.granted.decision(),
            rewokeReadySuccessor = ready != null,
        )
    }

    private fun requireSettledStage(
        located: Located,
        claim: AndroidHostCommandEffectClaim,
    ): SettledStage {
        val effect = located.effect
        val proof = effect.lastProof
        if (
            !effect.matchesClaimBase(claim) ||
            effect.state != AndroidHostCommandEffectState.Succeeded ||
            proof?.proofID != AndroidPlatformHostCommandIdentityPolicy.proofID(
                claim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
            ) ||
            proof.outcome != AndroidHostCommandEffectProofOutcome.Succeeded ||
            proof.externalWitnessID != PERMISSION_RESULT_WITNESS ||
            proof.permissionGranted == null ||
            located.authority.permissionRequests.isNotEmpty()
        ) {
            fail("VPN permission settled stage does not bind its exact durable proof")
        }
        val successor = if (proof.permissionGranted) {
            requireGrantedSuccessor(located)
        } else {
            requireDeniedTerminal(located)
            null
        }
        return SettledStage(
            granted = proof.permissionGranted,
            readySuccessor = successor?.takeIf {
                it.state == AndroidHostCommandEffectState.Ready
            },
        )
    }

    private fun replayStopCancellation(
        located: Located,
        claim: AndroidHostCommandEffectClaim,
    ): AndroidPlatformVpnPermissionSettlementResult.SupersededByStop {
        val effect = located.effect
        val proof = effect.lastProof
        val stopped = located.authority.tunnelSession
        if (
            !effect.matchesClaimBase(claim) ||
            proof?.outcome != AndroidHostCommandEffectProofOutcome.Cancelled ||
            effect.state != AndroidHostCommandEffectState.Cancelled ||
            located.history.getOrNull(located.index + 1) != null ||
            located.command.state != AndroidHostCommandState.RejectedTerminal ||
            located.command.phase != AndroidHostCommandPhase.Settled ||
            located.command.error?.code != AndroidHostCommandErrorCode.Cancelled ||
            located.authority.permissionRequests.isNotEmpty() ||
            located.authority.host.tunnelPhase != AndroidTunnelSessionPhase.Stopped ||
            stopped == null ||
            stopped.phase != AndroidTunnelSessionPhase.Stopped ||
            located.authority.host.artifactLifecycle.durableCursor != stopped.cursor()
        ) {
            fail("VPN permission Stop cancellation replay lost its terminal fence")
        }
        return AndroidPlatformVpnPermissionSettlementResult.SupersededByStop(located.authority)
    }

    private fun requireGrantedSuccessor(located: Located): AndroidHostCommandEffect {
        val successor = located.history.getOrNull(located.index + 1)
            ?: fail("granted VPN permission omitted its native Start successor")
        val desired = located.effect.desiredSession
        if (
            successor.effectID != AndroidPlatformHostCommandIdentityPolicy.effectID(
                located.command.ref,
                located.effect.ordinal + 1,
            ) ||
            successor.ordinal != located.effect.ordinal + 1 ||
            successor.commandRef != located.command.ref ||
            successor.kind != AndroidHostCommandEffectKind.StartNativeTunnel ||
            successor.targetSession != located.effect.targetSession ||
            successor.desiredSession != desired ||
            successor.desiredArtifact != located.effect.desiredArtifact ||
            successor.appliedArtifact != null ||
            successor.cleanupTarget != null
        ) {
            fail("granted VPN permission native Start successor is stale")
        }
        return successor
    }

    private fun requireDeniedTerminal(located: Located) {
        val session = located.authority.tunnelSession
        val stopped = session?.cursor()
        val error = located.command.error
        if (
            located.history.getOrNull(located.index + 1) != null ||
            located.command.state != AndroidHostCommandState.RejectedTerminal ||
            located.command.phase != AndroidHostCommandPhase.Settled ||
            error?.code != AndroidHostCommandErrorCode.PermissionDenied ||
            error.retryable ||
            located.authority.host.lifecycleOwnership.executionOwner != null ||
            located.authority.host.tunnelPhase != AndroidTunnelSessionPhase.Stopped ||
            session?.phase != AndroidTunnelSessionPhase.Stopped ||
            stopped == null ||
            located.authority.host.artifactLifecycle.durableCursor != stopped
        ) {
            fail("denied VPN permission replay omitted its exact stopped terminal fence")
        }
    }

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

    private fun AndroidHostCommandEffect.ticket(
        version: AndroidHostStateVersion,
    ) = AndroidPlatformStatePostCommitWorkTicket(
        committedHostStateVersion = version,
        commandRef = commandRef,
        effectID = effectID,
        kind = kind,
    )

    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(
        ref = ref,
        revision = revision,
        updatedUnixMs = updatedAt,
    )

    private fun Boolean.decision() = if (this) {
        AndroidPlatformVpnPermissionSettlementDecision.Granted
    } else {
        AndroidPlatformVpnPermissionSettlementDecision.DeniedOrCancelled
    }

    private fun fail(message: String): Nothing =
        throw AndroidPlatformVpnPermissionSettlementException(message)

    private data class Located(
        val authority: AndroidPlatformStateAuthority,
        val command: AndroidHostCommandRecord,
        val history: List<AndroidHostCommandEffect>,
        val index: Int,
        val effect: AndroidHostCommandEffect,
    )

    private data class ClaimedContext(
        val registration: AndroidVpnPermissionRequestRegistration,
        val desired: AndroidPlatformTunnelSessionMaterialization,
    )

    private data class SettledStage(
        val granted: Boolean,
        val readySuccessor: AndroidHostCommandEffect?,
    )

    private companion object {
        const val MAX_CAS_ATTEMPTS = 8
        const val PREPARATION_EFFECT_ORDINAL = 1L
        const val PERMISSION_EFFECT_ORDINAL = 2L
        const val PERMISSION_RESULT_WITNESS = "android:vpn-permission-result"
        const val PERMISSION_DENIED_MESSAGE = "VPN permission was denied or cancelled"
        const val EXPIRED_PERMISSION_CLAIM_WITNESS =
            "android:vpn-permission:lease-expired-with-durable-callback"
        const val EXPIRED_PERMISSION_CLAIM_DETAIL =
            "VPN permission callback outlived its process claim lease"
        val PENDING_SETTLEMENT_STATES = setOf(
            AndroidHostCommandEffectState.Claimed,
            AndroidHostCommandEffectState.Unknown,
        )
    }
}

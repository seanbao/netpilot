package app.netpilot.android

/**
 * Terminal result of joining one framework revoke Stop with the exact owner-free Service fence.
 */
internal sealed interface AndroidRevokedVpnPermissionStopConvergenceResult {
    val logicalID: String

    data class Committed(
        override val logicalID: String,
    ) : AndroidRevokedVpnPermissionStopConvergenceResult

    data class AlreadyConverged(
        override val logicalID: String,
    ) : AndroidRevokedVpnPermissionStopConvergenceResult
}

/**
 * Permission fence that converts a lost Android VPN owner into one durable, deferred-wake Stop.
 *
 * This component owns only the Android-owner observation and fail-closed Host admission. The
 * surrounding owner-free recovery barrier joins the staged Stop to the exact Detached checkpoint
 * before Service attach or an ordinary Ready scan may proceed.
 */
internal class AndroidRevokedVpnPermissionIdleRestoreFence(
    private val repository: AndroidPlatformStateRepository,
    private val outboxScheduler: AndroidPlatformOutboxScheduler,
    private val ownsActiveVpn: () -> Boolean,
    private val clock: () -> Long = System::currentTimeMillis,
) : AndroidPlatformIdleNativeRuntimePermissionFence {
    override fun mayRestore(
        detachedFence: AndroidPlatformNativeRuntimeDetachedFence,
    ): Boolean {
        if (ownsActiveVpn()) return true
        return when (
            val result = AndroidRevokedVpnPermissionStopCoordinator(
                repository = repository,
                outboxScheduler = outboxScheduler,
                clock = clock,
                wakeMode =
                    AndroidRevokedVpnPermissionStopCoordinator.WakeMode
                        .DeferUntilOwnerFreeCheckpoint,
            ).stageActiveTunnel()
        ) {
            is AndroidVpnNotificationStopResult.Staged,
            is AndroidVpnNotificationStopResult.DurableWakeDeferred,
            is AndroidVpnNotificationStopResult.Committed,
            AndroidVpnNotificationStopResult.NoActiveTunnel,
            -> false
            AndroidVpnNotificationStopResult.Cancelled,
            AndroidVpnNotificationStopResult.Superseded,
            is AndroidVpnNotificationStopResult.Failed,
            -> error("revoked VPN permission could not stage a durable Stop: $result")
        }
    }
}

internal fun interface AndroidOwnerFreeStopProcessStartConvergencePort {
    fun converge()
}

/**
 * Process-start barrier for a Stop that was staged before the previous process disappeared.
 *
 * Stop admission projects the tunnel to Stopped before native cleanup is terminal. Consequently
 * this barrier must not be hidden behind Active-session Restore eligibility: it independently
 * joins every retained native Stop to the current process's exact Detached checkpoint.
 */
internal class AndroidOwnerFreeStopProcessStartConvergence(
    private val repository: AndroidPlatformStateRepository,
    private val proofStore: AndroidPlatformNativeRuntimeProofStore,
    private val processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
    private val recoveryWakeScheduler: AndroidPlatformDurableRecoveryWakeScheduler,
    private val clock: () -> Long = System::currentTimeMillis,
    private val topology: AndroidPlatformNativeRuntimeTopologyObservationPort? = null,
    private val readRuntime: () -> AndroidTunnelRuntimeSnapshot = { AndroidVpnProcessController.runtimeSnapshot() },
) : AndroidOwnerFreeStopProcessStartConvergencePort {
    override fun converge() {
        val runtime = proofStore.readRuntime() ?: return
        val detachedFence = AndroidPlatformNativeRuntimeDetachedFence.from(
            state = runtime,
            currentProcessEpoch = processEpoch,
        ) ?: return
        if (topology != null) AndroidDetachedFailedStopRecovery.reconcile(repository, topology, readRuntime)
        val logicalID = repository.snapshotAuthority().openNativeStopLogicalID() ?: return
        AndroidRevokedVpnPermissionStopConvergenceCoordinator(
            repository = repository,
            proofStore = proofStore,
            processEpoch = processEpoch,
            recoveryWakeScheduler = recoveryWakeScheduler,
            clock = clock,
        ).converge(logicalID, detachedFence)
    }

    private fun AndroidPlatformStateAuthority.openNativeStopLogicalID(): String? {
        val candidates = host.commands.values.filter { command ->
            command.ref.operation == AndroidHostCommandOperation.StopTunnel &&
                !command.state.terminal &&
                host.effectHistories[command.ref.logicalID]
                    .orEmpty()
                    .any { effect ->
                        effect.kind == AndroidHostCommandEffectKind.StopNativeTunnel &&
                            !effect.state.terminal
                    }
        }
        check(candidates.size <= 1) {
            "owner-free process start found multiple open native Stop commands"
        }
        return candidates.singleOrNull()?.ref?.logicalID
    }
}

/**
 * Completes the Stop created by VpnService.onRevoke without dispatching it back into retirement.
 *
 * The caller supplies the Detached checkpoint returned only after the exact Service generation
 * retired, the native worker crossed its cancellation barrier, and every physical resource was
 * observed empty. A Ready effect is first claimed through the normal persistent-wake protocol.
 * SQLite then seals that claim as not dispatched under the same owner-free fence, and the Host
 * Stop commits with the resulting native-runtime receipt fence in one CAS.
 */
internal class AndroidRevokedVpnPermissionStopConvergenceCoordinator(
    private val repository: AndroidPlatformStateRepository,
    private val proofStore: AndroidPlatformNativeRuntimeProofStore,
    private val processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
    private val recoveryWakeScheduler: AndroidPlatformDurableRecoveryWakeScheduler,
    private val clock: () -> Long = System::currentTimeMillis,
    private val witnessFactory: (AndroidHostCommandEffectClaim) -> String = { claim ->
        "vpn-revoke-owner-free:${claim.effectID}"
    },
) {
    fun converge(
        logicalID: String,
        detachedState: AndroidPlatformNativeRuntimeDurableState,
    ): AndroidRevokedVpnPermissionStopConvergenceResult {
        val ownerFreeFence = AndroidPlatformNativeRuntimeDetachedFence.from(
            state = detachedState,
            currentProcessEpoch = processEpoch,
        ) ?: error("revoked Stop convergence requires the exact owner-free process checkpoint")
        return converge(logicalID, ownerFreeFence)
    }

    fun converge(
        logicalID: String,
        ownerFreeFence: AndroidPlatformNativeRuntimeDetachedFence,
    ): AndroidRevokedVpnPermissionStopConvergenceResult {
        require(logicalID.isNotBlank() && logicalID == logicalID.trim()) {
            "revoked Stop convergence logical ID is invalid"
        }
        require(ownerFreeFence.processEpoch == processEpoch) {
            "revoked Stop convergence fence belongs to another process"
        }

        repeat(MAX_CONVERGENCE_ATTEMPTS) {
            if (isCommitted(logicalID)) {
                return AndroidRevokedVpnPermissionStopConvergenceResult.AlreadyConverged(logicalID)
            }
            val retained = retainClaim(logicalID) ?: return@repeat
            val sealNow = positiveNowAtLeast(
                ownerFreeFence.updatedUnixMs,
                retained.effect.updatedUnixMs,
            )
            if (
                retained.effect.state == AndroidHostCommandEffectState.Claimed &&
                sealNow >= retained.claim.leaseUntilUnixMs
            ) {
                expireRetainedClaimToUnknown(retained, sealNow)
                return@repeat
            }
            val witness = witnessFactory(retained.claim)
            require(witness.isNotBlank() && witness == witness.trim()) {
                "revoked Stop owner-free witness is invalid"
            }
            val sealed = when (
                val result = proofStore.sealOwnerFreeStopNotObserved(
                    claim = retained.claim,
                    ownerFreeFence = ownerFreeFence,
                    nowUnixMs = sealNow,
                    externalWitnessID = witness,
                )
            ) {
                is AndroidPlatformNativeRuntimeStoreWriteResult.Applied -> result.value
                is AndroidPlatformNativeRuntimeStoreWriteResult.Replay -> result.value
                is AndroidPlatformNativeRuntimeStoreWriteResult.Conflict -> return@repeat
            }
            val proofNow = positiveNowAtLeast(
                retained.effect.updatedUnixMs,
                sealed.receipt.recordedUnixMs,
            )
            if (
                retained.effect.state == AndroidHostCommandEffectState.Claimed &&
                proofNow >= retained.claim.leaseUntilUnixMs
            ) {
                expireRetainedClaimToUnknown(retained, proofNow)
                return@repeat
            }
            val proof = AndroidHostCommandEffectProof(
                proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                    retained.claim,
                    AndroidHostCommandEffectProofOutcome.Succeeded,
                ),
                claim = retained.claim,
                outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
                observedUnixMs = proofNow,
                cleanupTarget = requireNotNull(retained.claim.cleanupTarget) {
                    "revoked Stop claim omitted its cleanup target"
                },
                externalWitnessID = sealed.receipt.externalWitnessID,
                nativeRuntimeFence = sealed.commitFence,
            )
            val applied = repository.applyAuthorityTransition { current ->
                settle(current, logicalID, proof)
            }
            val command = applied.authority.host.commands[logicalID]
                ?: error("revoked Stop disappeared after owner-free settlement")
            if (command.state == AndroidHostCommandState.Committed) {
                return if (applied.committed) {
                    AndroidRevokedVpnPermissionStopConvergenceResult.Committed(logicalID)
                } else {
                    AndroidRevokedVpnPermissionStopConvergenceResult.AlreadyConverged(logicalID)
                }
            }
        }
        if (isCommitted(logicalID)) {
            return AndroidRevokedVpnPermissionStopConvergenceResult.AlreadyConverged(logicalID)
        }
        error("revoked Stop did not converge under its bounded owner-free retries")
    }

    private fun isCommitted(logicalID: String): Boolean {
        val command = repository.snapshotAuthority().host.commands[logicalID]
            ?: error("revoked Stop command is absent from durable Authority")
        if (command.state == AndroidHostCommandState.Committed) return true
        if (command.state.terminal) {
            error("revoked Stop command terminated without committing")
        }
        return false
    }

    /** Lease expiry removes worker authority; it does not erase the pending cleanup. */
    private fun expireRetainedClaimToUnknown(retained: RetainedClaim, nowUnixMs: Long) {
        try {
            repository.applyAuthorityTransition { current ->
                val effect = current.host.effectHistories[retained.claim.commandRef.logicalID]
                    .orEmpty().singleOrNull { it.effectID == retained.claim.effectID }
                if (effect != retained.effect) {
                    return@applyAuthorityTransition AndroidPlatformStateAuthorityTransition.Replay(current)
                }
                val proof = AndroidHostCommandEffectProof(
                    proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                        retained.claim, AndroidHostCommandEffectProofOutcome.Unknown,
                    ),
                    claim = retained.claim,
                    outcome = AndroidHostCommandEffectProofOutcome.Unknown,
                    observedUnixMs = nowUnixMs,
                    externalWitnessID = "owner-free-stop:expired-claim",
                    detail = "Stop worker lease elapsed; retained cleanup requires independent owner-free proof",
                )
                val candidate = AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
                    aggregate = current.host, effectID = retained.claim.effectID,
                    proof = proof, nowUnixMs = nowUnixMs,
                )
                check(candidate.changed && candidate.expectedVersion == current.host.version)
                AndroidPlatformStateAuthorityTransition.Commit(
                    transaction = AndroidPlatformStateAuthorityCommit(
                        expectedHostStateVersion = candidate.expectedVersion,
                        expectedArtifactFence = candidate.expectedArtifactFence,
                        authority = current.copy(host = candidate.next,
                            dedupeFloorUnixMs = candidate.next.dedupeFloorUnixMs),
                    ),
                    postCommitWork = null,
                )
            }
        } catch (_: AndroidPlatformStateConflictException) {
            // The bounded convergence loop re-reads the winner before sealing any proof.
        }
    }

    private fun retainClaim(logicalID: String): RetainedClaim? {
        val authority = repository.snapshotAuthority()
        val command = authority.host.commands[logicalID]
            ?: error("revoked Stop command is absent from durable Authority")
        if (command.state.terminal) {
            if (command.state == AndroidHostCommandState.Committed) {
                return null
            }
            error("revoked Stop command terminated without committing")
        }
        if (command.ref.operation != AndroidHostCommandOperation.StopTunnel) {
            error("revoked Stop target names a non-Stop command")
        }
        val effect = authority.host.effectHistories[logicalID]
            .orEmpty()
            .singleOrNull { candidate -> !candidate.state.terminal }
            ?: error("revoked Stop does not retain one open effect")
        if (
            effect.kind != AndroidHostCommandEffectKind.StopNativeTunnel ||
            effect.commandRef != command.ref
        ) {
            error("revoked Stop open effect is not its exact native cleanup")
        }
        return when (effect.state) {
            AndroidHostCommandEffectState.Ready -> claimReady(authority, effect)
            AndroidHostCommandEffectState.Claimed,
            AndroidHostCommandEffectState.Unknown,
            -> RetainedClaim(authority, command, effect, effect.retainedClaim())
            AndroidHostCommandEffectState.Succeeded,
            AndroidHostCommandEffectState.FailedTerminal,
            AndroidHostCommandEffectState.Cancelled,
            -> error("revoked Stop retained a terminal effect behind a nonterminal command")
        }
    }

    private fun claimReady(
        authority: AndroidPlatformStateAuthority,
        effect: AndroidHostCommandEffect,
    ): RetainedClaim? {
        check(effect.attempt < Long.MAX_VALUE) {
            "revoked Stop claim attempt is exhausted"
        }
        val nowUnixMs = positiveNowAtLeast(effect.updatedUnixMs)
        val leaseUntilUnixMs = Math.addExact(
            nowUnixMs,
            AndroidPlatformOutboxClaimLeasePolicy.PRODUCTION_NATIVE_LEASE_DURATION_MS,
        )
        val nextAttempt = effect.attempt + 1L
        recoveryWakeScheduler.arm(
            AndroidPlatformDurableRecoveryWakeArmRequest(
                effectID = effect.effectID,
                kind = effect.kind,
                nextAttempt = nextAttempt,
                leaseUntilUnixMs = leaseUntilUnixMs,
            ),
        )
        val ticket = AndroidPlatformStatePostCommitWorkTicket(
            committedHostStateVersion = authority.host.version,
            commandRef = effect.commandRef,
            effectID = effect.effectID,
            kind = effect.kind,
        )
        return when (
            val result = AndroidPlatformOutboxClaimCoordinator(repository).claimAfterRecoveryWake(
                ticket = ticket,
                leaseOwner = processEpoch.leaseOwner(),
                leaseUntilUnixMs = leaseUntilUnixMs,
                nowUnixMs = nowUnixMs,
                recoveryWakeAttempt = nextAttempt,
            )
        ) {
            is AndroidPlatformOutboxClaimResult.NotClaimable -> null
            is AndroidPlatformOutboxClaimResult.Claimed -> {
                val claimedEffect = result.authority.host.effectHistories[
                    effect.commandRef.logicalID
                ].orEmpty().single { candidate -> candidate.effectID == effect.effectID }
                val command = result.authority.host.commands.getValue(
                    effect.commandRef.logicalID,
                )
                RetainedClaim(
                    authority = result.authority,
                    command = command,
                    effect = claimedEffect,
                    claim = result.claim,
                )
            }
        }
    }

    private fun settle(
        current: AndroidPlatformStateAuthority,
        logicalID: String,
        proof: AndroidHostCommandEffectProof,
    ): AndroidPlatformStateAuthorityTransition {
        val command = current.host.commands[logicalID]
            ?: error("revoked Stop command disappeared before settlement")
        if (command.state.terminal) {
            if (command.state != AndroidHostCommandState.Committed) {
                error("revoked Stop command terminated without committing")
            }
            return AndroidPlatformStateAuthorityTransition.Replay(current)
        }
        val effect = current.host.effectHistories[logicalID]
            .orEmpty()
            .singleOrNull { candidate -> candidate.effectID == proof.claim.effectID }
            ?: return AndroidPlatformStateAuthorityTransition.Replay(current)
        if (!effect.matches(proof.claim)) {
            return AndroidPlatformStateAuthorityTransition.Replay(current)
        }
        val transition = AndroidPlatformStopAuthorityTransitionPolicy.completeNativeStopSuccess(
            current = current,
            proof = proof,
            commandFence = command,
            nowUnixMs = proof.observedUnixMs,
        )
        val commit = transition as? AndroidPlatformStateAuthorityTransition.Commit
            ?: return transition
        return commit.copy(
            transaction = commit.transaction.copy(nativeRuntimeFence = proof.nativeRuntimeFence),
        )
    }

    private fun AndroidHostCommandEffect.retainedClaim() = AndroidHostCommandEffectClaim(
        effectID = effectID,
        ordinal = ordinal,
        commandRef = commandRef,
        kind = kind,
        attempt = attempt,
        leaseOwner = requireNotNull(leaseOwner) {
            "revoked Stop retained claim omitted its lease owner"
        },
        leaseUntilUnixMs = requireNotNull(leaseUntilUnixMs) {
            "revoked Stop retained claim omitted its lease deadline"
        },
        targetSession = targetSession,
        desiredSession = desiredSession,
        desiredArtifact = desiredArtifact,
        appliedArtifact = appliedArtifact,
        cleanupTarget = cleanupTarget,
    )

    private fun AndroidHostCommandEffect.matches(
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
            cleanupTarget == claim.cleanupTarget &&
            state in setOf(
                AndroidHostCommandEffectState.Claimed,
                AndroidHostCommandEffectState.Unknown,
            )

    private fun positiveNowAtLeast(vararg lowerBounds: Long): Long {
        val nowUnixMs = clock()
        check(nowUnixMs > 0) { "revoked Stop convergence clock is invalid" }
        return maxOf(nowUnixMs, *lowerBounds.toTypedArray())
    }

    private data class RetainedClaim(
        val authority: AndroidPlatformStateAuthority,
        val command: AndroidHostCommandRecord,
        val effect: AndroidHostCommandEffect,
        val claim: AndroidHostCommandEffectClaim,
    )

    private companion object {
        const val MAX_CONVERGENCE_ATTEMPTS = 6
    }
}

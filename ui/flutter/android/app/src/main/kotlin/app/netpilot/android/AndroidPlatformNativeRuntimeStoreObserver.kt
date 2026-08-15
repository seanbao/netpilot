package app.netpilot.android

/**
 * Store-backed five-kind observer returning the full commit fence alongside its narrow fact.
 *
 * Missing, racing, malformed, or non-terminal evidence can only remain Unknown. The caller still
 * owns conversion to a Host proof and the same-transaction validation of [commitFence].
 */
internal class AndroidPlatformNativeRuntimeStoreObserver(
    private val store: AndroidPlatformNativeRuntimeProofStore,
    private val liveSnapshot: AndroidPlatformNativeRuntimeLiveSnapshotAdapter,
    private val nativeTopology: AndroidPlatformNativeRuntimeTopologyObservationPort =
        AndroidPlatformNativeRuntimeTopologyObserver(store, liveSnapshot),
) {
    fun observe(
        request: AndroidPlatformOutboxObservationRequest,
    ): AndroidPlatformNativeRuntimeProofObservation {
        val claim = runCatching { request.effect.retainedNativeClaim() }.getOrElse { failure ->
            return unknown(
                "native-proof:claim-invalid",
                "native retained claim is invalid: ${failure.message ?: failure.javaClass.simpleName}",
            )
        }
        val proof = try {
            store.readProof(claim)
        } catch (failure: Throwable) {
            return unknown(
                "native-proof:store-unavailable",
                "native receipt lookup failed: ${failure.message ?: failure.javaClass.simpleName}",
            )
        } ?: when (
            val sealed = try {
                sealAbsentReceipt(request, claim)
            } catch (failure: Throwable) {
                return unknown(
                    "native-proof:seal-unavailable",
                    "native not-observed seal failed: " +
                        (failure.message ?: failure.javaClass.simpleName),
                )
            }
        ) {
            is AndroidPlatformNativeRuntimeStoreWriteResult.Applied -> sealed.value
            is AndroidPlatformNativeRuntimeStoreWriteResult.Replay -> sealed.value
            is AndroidPlatformNativeRuntimeStoreWriteResult.Conflict -> {
                // A Service may terminalize the receipt between the first read and the attempted
                // not-observed seal. Re-read that immutable terminal proof before classifying the
                // conflict. If it is still open, describe the in-flight recovery fence instead of
                // falsely reporting that the receipt is absent.
                val racedProof = try {
                    store.readProof(claim)
                } catch (failure: Throwable) {
                    return unknown(
                        "native-proof:store-unavailable",
                        "native receipt conflict re-read failed: " +
                            (failure.message ?: failure.javaClass.simpleName),
                    )
                }
                racedProof ?: return unknown(
                    "native-proof:receipt-in-flight",
                    sealConflictDetail(claim, sealed.current),
                )
            }
        }
        val live = liveSnapshot.snapshot()
        if (live is AndroidPlatformNativeRuntimeLiveSnapshotResult.Unavailable) {
            return AndroidPlatformNativeRuntimeProofObservation.Unknown(
                externalWitnessID = live.externalWitnessID,
                detail = canonicalDetail(live.detail),
                commitFence = proof.commitFence,
            )
        }
        live as AndroidPlatformNativeRuntimeLiveSnapshotResult.Available
        val observation = AndroidPlatformNativeRuntimeProofPolicy.observe(
            claim = claim,
            rollbackPredecessorArtifact = request.rollbackPredecessorArtifact(),
            receipt = proof.receipt,
            live = live.snapshot,
            commitFence = proof.commitFence,
            // This immutable receipt marker survives the crash window after native terminalization
            // but before the Host CAS. The Host row's prior RuntimeLost proof may already have been
            // replaced by the current attempt's Unknown proof at that point.
            runtimeRecoveryAuthorized =
                proof.receipt.recoveryAuthorizationFingerprint != null,
        )
        if (
            observation !is AndroidPlatformNativeRuntimeProofObservation.Unknown &&
            observation.commitFence == null
        ) {
            return unknown(
                live.externalWitnessID,
                "native resolution observation omitted its durable commit fence",
            )
        }
        return observation
    }

    private fun sealAbsentReceipt(
        request: AndroidPlatformOutboxObservationRequest,
        claim: AndroidHostCommandEffectClaim,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeProofSnapshot> {
        val supersedingEpoch = request.supersedingProcessEpoch
        if (
            request.reason != AndroidPlatformOutboxObservationReason.SupersededProcessClaim ||
            claim.kind != AndroidHostCommandEffectKind.StopNativeTunnel ||
            supersedingEpoch == null
        ) {
            return store.sealNotObserved(
                claim = claim,
                nowUnixMs = request.nowUnixMs,
                externalWitnessID = "native-seal:${claim.effectID}",
            )
        }
        val ownerFree = when (val topology = nativeTopology.observe()) {
            is AndroidPlatformNativeRuntimeTopologyObservation.ExactNoOwner -> topology.fence
            is AndroidPlatformNativeRuntimeTopologyObservation.ExactOwner -> {
                return AndroidPlatformNativeRuntimeStoreWriteResult.Conflict(topology.fence.state)
            }
            is AndroidPlatformNativeRuntimeTopologyObservation.Unknown -> {
                return AndroidPlatformNativeRuntimeStoreWriteResult.Conflict(store.readRuntime())
            }
        }
        if (ownerFree.state.processEpoch != supersedingEpoch) {
            return AndroidPlatformNativeRuntimeStoreWriteResult.Conflict(ownerFree.state)
        }
        return store.sealSupersededProcessStopNotObserved(
            claim = claim,
            supersedingProcessEpoch = supersedingEpoch,
            ownerFreeFence = ownerFree,
            nowUnixMs = request.nowUnixMs,
            externalWitnessID = "native-superseded-stop-seal:${claim.effectID}",
        )
    }

    private fun AndroidHostCommandEffect.retainedNativeClaim(): AndroidHostCommandEffectClaim {
        check(kind in NATIVE_KINDS) { "native observer received a non-native effect" }
        check(state in setOf(AndroidHostCommandEffectState.Claimed, AndroidHostCommandEffectState.Unknown)) {
            "native observer effect has no retained claim"
        }
        return AndroidHostCommandEffectClaim(
            effectID = effectID,
            ordinal = ordinal,
            commandRef = commandRef,
            kind = kind,
            attempt = attempt,
            leaseOwner = checkNotNull(leaseOwner) { "native retained claim omitted its lease owner" },
            leaseUntilUnixMs = checkNotNull(leaseUntilUnixMs) {
                "native retained claim omitted its lease deadline"
            },
            targetSession = targetSession,
            desiredSession = desiredSession,
            desiredArtifact = desiredArtifact,
            appliedArtifact = appliedArtifact,
            cleanupTarget = cleanupTarget,
        )
    }

    private fun AndroidPlatformOutboxObservationRequest.rollbackPredecessorArtifact():
        AndroidTunnelArtifactDescriptor? {
        if (effect.kind != AndroidHostCommandEffectKind.RollbackNativeTunnel) return null
        val history = authority.host.effectHistories[effect.commandRef.logicalID]
            ?: error("native Rollback history is absent")
        val index = history.indexOfFirst { candidate -> candidate.effectID == effect.effectID }
        check(index > 0 && history[index] == effect) {
            "native Rollback does not have one exact predecessor"
        }
        val predecessor = history[index - 1]
        check(
            predecessor.kind == AndroidHostCommandEffectKind.ReloadNativeTunnel &&
                predecessor.ordinal + 1 == effect.ordinal &&
                predecessor.commandRef == effect.commandRef &&
                predecessor.state == AndroidHostCommandEffectState.FailedTerminal,
        ) { "native Rollback predecessor is not its failed Reload" }
        return checkNotNull(predecessor.desiredArtifact) {
            "failed native Reload omitted its desired artifact"
        }
    }

    private fun unknown(
        witness: String,
        detail: String,
    ) = AndroidPlatformNativeRuntimeProofObservation.Unknown(
        externalWitnessID = witness,
        detail = canonicalDetail(detail),
    )

    private fun canonicalDetail(value: String): String =
        AndroidRuntimeApplyOutcome.sanitizeError(value)
            .ifBlank { "native runtime proof is unavailable" }

    private fun sealConflictDetail(
        claim: AndroidHostCommandEffectClaim,
        current: AndroidPlatformNativeRuntimeDurableState?,
    ): String {
        val active = current?.activeReceiptKey
        val exactActive = active != null && runCatching {
            active.effectID == claim.effectID &&
                active.attempt == claim.attempt &&
                active.kind == claim.kind &&
                active.claimFingerprint == AndroidHostCommandEffectPolicy.claimFingerprint(claim)
        }.getOrDefault(false)
        return when {
            exactActive ->
                "native operation is still in flight; awaiting bounded process recovery"
            current != null && !current.stable ->
                "native runtime mutation is still in flight; awaiting bounded process recovery"
            else ->
                "native receipt settlement raced another durable state transition; retrying observation"
        }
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

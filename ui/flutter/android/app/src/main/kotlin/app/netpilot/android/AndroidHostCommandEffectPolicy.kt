package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import kotlin.math.max

/**
 * Memoizes only the pure digest of an exact immutable claim, never its validity or authority.
 * Structural keys include every nested capability field. The bounded process cache also works
 * across independently decoded Store rows; a hash-code collision cannot reuse another claim.
 */
internal class AndroidHostClaimFingerprintMemo(private val capacity: Int) {
    init { require(capacity > 0) }

    private val entries = object : LinkedHashMap<AndroidHostCommandEffectClaim, String>(16, 0.75f, true) {
        override fun removeEldestEntry(
            eldest: MutableMap.MutableEntry<AndroidHostCommandEffectClaim, String>?,
        ): Boolean = size > capacity
    }

    fun getOrCompute(
        claim: AndroidHostCommandEffectClaim,
        compute: (AndroidHostCommandEffectClaim) -> String,
    ): String {
        synchronized(entries) { entries[claim]?.let { return it } }
        // Digest calculation stays outside the short cache monitor. Concurrent misses may
        // calculate twice; both use the same pure function of the complete immutable key.
        val calculated = compute(claim)
        return synchronized(entries) {
            entries[claim] ?: calculated.also { entries[claim] = it }
        }
    }
}

/** Pure CAS policy for the durable host-command effect outbox. */
internal object AndroidHostCommandEffectPolicy {
    const val MAX_LEASE_MS = 5L * 60 * 1_000

    fun validateRecord(effect: AndroidHostCommandEffect) = validate(effect)

    /** True only for the Ready row produced by this exact claim's persisted NotApplied proof. */
    fun isExactNotAppliedRelease(
        effect: AndroidHostCommandEffect,
        claim: AndroidHostCommandEffectClaim,
    ): Boolean {
        validate(effect)
        val proof = effect.lastProof ?: return false
        return effect.state == AndroidHostCommandEffectState.Ready &&
            effect.effectID == claim.effectID &&
            effect.ordinal == claim.ordinal &&
            effect.commandRef == claim.commandRef &&
            effect.kind == claim.kind &&
            effect.attempt == claim.attempt &&
            effect.targetSession == claim.targetSession &&
            effect.desiredSession == claim.desiredSession &&
            effect.desiredArtifact == claim.desiredArtifact &&
            effect.appliedArtifact == claim.appliedArtifact &&
            effect.cleanupTarget == claim.cleanupTarget &&
            proof.outcome == AndroidHostCommandEffectProofOutcome.NotApplied &&
            proof.claimFingerprint == claimFingerprint(claim)
    }

    /**
     * Plans the next retained effect row for a command history.
     *
     * Ordinals are contiguous and never reused. Historical terminal effects remain addressable by
     * effect ID; a command can have at most one non-terminal effect at a time.
     */
    fun planNext(
        history: List<AndroidHostCommandEffect>,
        effectID: String,
        commandRef: AndroidHostCommandRef,
        kind: AndroidHostCommandEffectKind,
        targetSession: AndroidTunnelSessionCursor? = null,
        desiredSession: AndroidTunnelSessionCursor? = null,
        desiredArtifact: AndroidHostCommandEffectArtifact? = null,
        appliedArtifact: AndroidHostCommandEffectArtifact? = null,
        cleanupTarget: AndroidTunnelSessionCursor? = null,
        nowUnixMs: Long,
    ): AndroidHostCommandEffectSequencePlan {
        history.forEach(::validate)
        if (history.any { it.commandRef != commandRef }) {
            fail("effect history contains another command identity")
        }
        if (history.map { it.effectID }.distinct().size != history.size) {
            fail("effect history contains duplicate effect IDs")
        }
        val ordered = history.sortedBy(AndroidHostCommandEffect::ordinal)
        ordered.forEachIndexed { index, effect ->
            if (effect.ordinal != index + 1L) fail("effect history ordinal sequence is not contiguous")
        }
        if (history.count { !it.state.terminal } > 1) {
            fail("command history has multiple non-terminal effects")
        }
        if (history.any { !it.state.terminal }) {
            fail("command already owns a non-terminal effect")
        }
        if (history.any { it.effectID == effectID }) fail("effect ID cannot be reused")
        val ordinal = ordered.lastOrNull()?.ordinal?.let { increment(it, "effect ordinal") } ?: 1L
        return AndroidHostCommandEffectSequencePlan(
            ordinal = ordinal,
            nextEffect = ready(
                effectID = effectID,
                ordinal = ordinal,
                commandRef = commandRef,
                kind = kind,
                targetSession = targetSession,
                desiredSession = desiredSession,
                desiredArtifact = desiredArtifact,
                appliedArtifact = appliedArtifact,
                cleanupTarget = cleanupTarget,
                nowUnixMs = nowUnixMs,
            ),
            artifactReferences = AndroidHostCommandArtifactReferencePlan(
                retainDesired = desiredArtifact,
                retainApplied = appliedArtifact,
            ),
        )
    }

    fun ready(
        effectID: String,
        ordinal: Long = 1,
        commandRef: AndroidHostCommandRef,
        kind: AndroidHostCommandEffectKind,
        targetSession: AndroidTunnelSessionCursor? = null,
        desiredSession: AndroidTunnelSessionCursor? = null,
        desiredArtifact: AndroidHostCommandEffectArtifact? = null,
        appliedArtifact: AndroidHostCommandEffectArtifact? = null,
        cleanupTarget: AndroidTunnelSessionCursor? = null,
        nowUnixMs: Long,
    ): AndroidHostCommandEffect = AndroidHostCommandEffect(
        effectID = effectID,
        ordinal = ordinal,
        commandRef = commandRef,
        kind = kind,
        state = AndroidHostCommandEffectState.Ready,
        attempt = 0,
        leaseOwner = null,
        leaseUntilUnixMs = null,
        targetSession = targetSession,
        desiredSession = desiredSession,
        desiredArtifact = desiredArtifact,
        appliedArtifact = appliedArtifact,
        cleanupTarget = cleanupTarget,
        createdUnixMs = nowUnixMs,
        updatedUnixMs = nowUnixMs,
        terminalUnixMs = null,
        detail = null,
        lastProof = null,
    ).also(::validate)

    /** Claims only Ready. An expired lease is uncertain and must be reconciled before another try. */
    fun claim(
        effect: AndroidHostCommandEffect,
        leaseOwner: String,
        leaseUntilUnixMs: Long,
        nowUnixMs: Long,
    ): AndroidHostCommandEffectClaimResult {
        validate(effect)
        requirePositiveTime(nowUnixMs, "claim time")
        requireLeaseOwner(leaseOwner)
        if (
            leaseUntilUnixMs <= nowUnixMs ||
            leaseUntilUnixMs - nowUnixMs > MAX_LEASE_MS
        ) {
            fail("claim lease horizon is invalid")
        }
        when (effect.state) {
            AndroidHostCommandEffectState.Ready -> Unit
            AndroidHostCommandEffectState.Claimed -> if (
                nowUnixMs < requireNotNull(effect.leaseUntilUnixMs)
            ) {
                fail("effect already has an active claim")
            } else {
                fail("expired effect claim must become unknown and be reconciled")
            }
            AndroidHostCommandEffectState.Unknown -> fail("unknown effect requires proof reconciliation")
            AndroidHostCommandEffectState.Succeeded,
            AndroidHostCommandEffectState.FailedTerminal,
            AndroidHostCommandEffectState.Cancelled,
            -> fail("terminal effect cannot be claimed")
        }
        val updatedAt = nextTime(effect.updatedUnixMs, nowUnixMs)
        if (leaseUntilUnixMs <= updatedAt) fail("claim lease expires before its durable update")
        val attempt = increment(effect.attempt, "effect attempt")
        val claimed = effect.copy(
            state = AndroidHostCommandEffectState.Claimed,
            attempt = attempt,
            leaseOwner = leaseOwner,
            leaseUntilUnixMs = leaseUntilUnixMs,
            updatedUnixMs = updatedAt,
            terminalUnixMs = null,
            detail = null,
        ).also(::validate)
        return AndroidHostCommandEffectClaimResult(claimed, claimed.claim())
    }

    fun settle(
        effect: AndroidHostCommandEffect,
        proof: AndroidHostCommandEffectProof,
        nowUnixMs: Long,
    ): AndroidHostCommandEffectSettlement {
        if (exactProofReplay(effect, proof)) {
            if (
                (effect.state == AndroidHostCommandEffectState.Succeeded &&
                    proof.outcome == AndroidHostCommandEffectProofOutcome.Succeeded) ||
                (effect.state == AndroidHostCommandEffectState.FailedTerminal &&
                    proof.outcome == AndroidHostCommandEffectProofOutcome.FailedTerminal)
            ) {
                return replaySettlement(effect)
            }
            fail("proof replay does not match a settled effect state")
        }
        requireActiveClaim(effect, proof, nowUnixMs)
        return when (proof.outcome) {
            AndroidHostCommandEffectProofOutcome.Succeeded -> settlement(
                before = effect,
                after = terminal(
                    effect = effect,
                    proof = proof,
                    state = AndroidHostCommandEffectState.Succeeded,
                    nowUnixMs = nowUnixMs,
                    desiredArtifact = validateSuccessProof(effect, proof),
                    detail = null,
                ),
                outcome = proof.outcome,
            )
            AndroidHostCommandEffectProofOutcome.FailedTerminal -> settlement(
                before = effect,
                after = terminal(
                    effect = effect,
                    proof = proof,
                    state = AndroidHostCommandEffectState.FailedTerminal,
                    nowUnixMs = nowUnixMs,
                    desiredArtifact = effect.desiredArtifact,
                    detail = requireFailureProof(effect, proof),
                ),
                outcome = proof.outcome,
            )
            AndroidHostCommandEffectProofOutcome.Unknown,
            AndroidHostCommandEffectProofOutcome.NotApplied,
            AndroidHostCommandEffectProofOutcome.RuntimeLost,
            AndroidHostCommandEffectProofOutcome.Cancelled,
            -> fail("settle requires a succeeded or terminal-failure proof")
        }
    }

    fun markUnknown(
        effect: AndroidHostCommandEffect,
        proof: AndroidHostCommandEffectProof,
        nowUnixMs: Long,
    ): AndroidHostCommandEffect {
        if (exactProofReplay(effect, proof)) {
            if (
                effect.state == AndroidHostCommandEffectState.Unknown &&
                proof.outcome == AndroidHostCommandEffectProofOutcome.Unknown
            ) {
                return effect
            }
            fail("proof replay does not match unknown effect state")
        }
        requireActiveClaim(effect, proof, nowUnixMs)
        if (proof.outcome != AndroidHostCommandEffectProofOutcome.Unknown) {
            fail("markUnknown requires an unknown proof")
        }
        val detail = requireDetail(proof.detail, "unknown effect detail")
        requireWitness(proof.externalWitnessID, "unknown effect witness")
        rejectOutcomeFields(proof, allowDetail = true)
        return effect.copy(
            state = AndroidHostCommandEffectState.Unknown,
            updatedUnixMs = nextTime(effect.updatedUnixMs, nowUnixMs),
            terminalUnixMs = null,
            detail = detail,
            lastProof = proof.record(),
        ).also(::validate)
    }

    /**
     * Releases an active claim only when the adapter proves that its external boundary rejected
     * the request before dispatch.
     *
     * This is deliberately distinct from [resolveUnknown]: an active worker still owns the exact
     * claim, so a claim-bound negative proof can return it directly to Ready without waiting for
     * lease expiry. The retained attempt and proof fingerprint make a late callback/replay
     * observational; a later claim receives a new attempt and cannot reuse this evidence.
     */
    fun releaseClaimNotApplied(
        effect: AndroidHostCommandEffect,
        proof: AndroidHostCommandEffectProof,
        nowUnixMs: Long,
    ): AndroidHostCommandEffectSettlement {
        if (exactProofReplay(effect, proof)) {
            if (
                effect.state == AndroidHostCommandEffectState.Ready &&
                proof.outcome == AndroidHostCommandEffectProofOutcome.NotApplied
            ) {
                return replaySettlement(effect)
            }
            fail("proof replay does not match a released Ready effect")
        }
        requireActiveClaim(effect, proof, nowUnixMs)
        requireNotAppliedProof(proof, requireDetail = false)
        val ready = effect.copy(
            state = AndroidHostCommandEffectState.Ready,
            leaseOwner = null,
            leaseUntilUnixMs = null,
            updatedUnixMs = nextTime(effect.updatedUnixMs, nowUnixMs),
            terminalUnixMs = null,
            detail = null,
            lastProof = proof.record(),
        ).also(::validate)
        return settlement(effect, ready, proof.outcome)
    }

    /**
     * Converts an expired claim to Unknown without executing it again.
     *
     * Lease expiry proves only that the worker lost authority, never that its external effect was
     * absent. A fresh negative reconciliation proof is required before this row can become Ready.
     */
    fun expireClaimToUnknown(
        effect: AndroidHostCommandEffect,
        proof: AndroidHostCommandEffectProof,
        nowUnixMs: Long,
    ): AndroidHostCommandEffect {
        if (exactProofReplay(effect, proof)) {
            if (
                effect.state == AndroidHostCommandEffectState.Unknown &&
                proof.outcome == AndroidHostCommandEffectProofOutcome.Unknown
            ) {
                return effect
            }
            fail("proof replay does not match expired unknown effect state")
        }
        validate(effect)
        if (effect.state != AndroidHostCommandEffectState.Claimed) {
            fail("only a claimed effect can expire to unknown")
        }
        val leaseUntil = requireNotNull(effect.leaseUntilUnixMs)
        requirePositiveTime(nowUnixMs, "expiry commit time")
        if (nowUnixMs < leaseUntil) fail("active claim cannot expire to unknown")
        requireProofBinding(effect, proof)
        requirePositiveTime(proof.observedUnixMs, "expiry observation time")
        if (proof.observedUnixMs < leaseUntil || proof.observedUnixMs > nowUnixMs) {
            fail("expiry proof does not observe the elapsed lease")
        }
        if (proof.outcome != AndroidHostCommandEffectProofOutcome.Unknown) {
            fail("expired claim requires an unknown proof")
        }
        val detail = requireDetail(proof.detail, "expired claim detail")
        requireWitness(proof.externalWitnessID, "expired claim witness")
        rejectOutcomeFields(proof, allowDetail = true)
        return effect.copy(
            state = AndroidHostCommandEffectState.Unknown,
            updatedUnixMs = nextTime(effect.updatedUnixMs, nowUnixMs),
            terminalUnixMs = null,
            detail = detail,
            lastProof = proof.record(),
        ).also(::validate)
    }

    /**
     * Cancels only effects whose external result is either pure or independently session-fenced.
     *
     * Ready is atomically claimed by the takeover transaction before cancellation, so even an
     * unstarted native row has no released capability and can be cancelled by the winning Store
     * CAS. Claimed/Unknown native outcomes must converge through native evidence instead.
     */
    fun cancelForStopTakeover(
        effect: AndroidHostCommandEffect,
        stopCommandRef: AndroidHostCommandRef,
        proofID: String,
        externalWitnessID: String,
        detail: String,
        observedUnixMs: Long,
        nowUnixMs: Long,
    ): AndroidHostCommandEffectSettlement {
        validate(effect)
        validateCommandRef(stopCommandRef)
        if (stopCommandRef.operation != AndroidHostCommandOperation.StopTunnel) {
            fail("effect takeover cancellation is not owned by StopTunnel")
        }
        if (
            effect.kind in NATIVE_EFFECTS &&
            effect.state != AndroidHostCommandEffectState.Ready
        ) {
            fail("released native effect cannot be cancelled without convergence proof")
        }
        val cancellable = when (effect.state) {
            AndroidHostCommandEffectState.Ready -> {
                if (nowUnixMs <= effect.updatedUnixMs || nowUnixMs == Long.MAX_VALUE) {
                    fail("ready takeover cancellation time does not advance the effect")
                }
                claim(
                    effect = effect,
                    leaseOwner = "stop-takeover:${stopCommandRef.logicalID.takeLast(32)}",
                    leaseUntilUnixMs = nowUnixMs + 1,
                    nowUnixMs = nowUnixMs,
                ).effect
            }
            AndroidHostCommandEffectState.Claimed,
            AndroidHostCommandEffectState.Unknown,
            AndroidHostCommandEffectState.Cancelled,
            -> effect
            AndroidHostCommandEffectState.Succeeded,
            AndroidHostCommandEffectState.FailedTerminal,
            -> fail("settled effect cannot be cancelled by StopTunnel")
        }
        val proof = AndroidHostCommandEffectProof(
            proofID = proofID,
            claim = cancellable.claim(),
            outcome = AndroidHostCommandEffectProofOutcome.Cancelled,
            observedUnixMs = observedUnixMs,
            externalWitnessID = externalWitnessID,
            detail = detail,
        )
        if (exactProofReplay(cancellable, proof)) {
            if (cancellable.state == AndroidHostCommandEffectState.Cancelled) {
                return replaySettlement(cancellable)
            }
            fail("takeover cancellation proof replay does not match effect state")
        }
        if (cancellable.state !in setOf(
                AndroidHostCommandEffectState.Claimed,
                AndroidHostCommandEffectState.Unknown,
            )
        ) {
            fail("effect is not cancellable by StopTunnel")
        }
        requireProofBinding(cancellable, proof)
        requireProofTime(cancellable, proof, nowUnixMs, requireActiveLease = false)
        return settlement(
            before = cancellable,
            after = terminal(
                effect = cancellable,
                proof = proof,
                state = AndroidHostCommandEffectState.Cancelled,
                nowUnixMs = nowUnixMs,
                desiredArtifact = cancellable.desiredArtifact,
                detail = requireCancellationProof(proof),
            ),
            outcome = proof.outcome,
        )
    }

    /** A detached checkpoint retires this exact blocker before a late Service can register it. */
    fun cancelDetachedStopBlocker(
        effect: AndroidHostCommandEffect,
        stop: AndroidHostCommandRef,
        fence: AndroidPlatformNativeRuntimeStableStateFence,
    ): AndroidHostCommandEffect {
        require(stop.operation == AndroidHostCommandOperation.StopTunnel &&
            fence.state.lifecycle == AndroidPlatformNativeRuntimeDurableLifecycle.Detached &&
            fence.state.activeReceiptKey == null && fence.state.observedOwner == null)
        require(effect.state == AndroidHostCommandEffectState.Claimed || effect.state == AndroidHostCommandEffectState.Unknown)
        val proof = AndroidHostCommandEffectProof(
            AndroidPlatformHostCommandIdentityPolicy.stopTakeoverCancellationProofID(stop), effect.retainedClaim(),
            AndroidHostCommandEffectProofOutcome.Cancelled, fence.observedUnixMs,
            externalWitnessID = fence.externalWitnessID, detail = "Stop confirmed the native runtime detached",
        )
        requireProofBinding(effect, proof)
        requireProofTime(effect, proof, fence.observedUnixMs, requireActiveLease = false)
        return terminal(effect, proof, AndroidHostCommandEffectState.Cancelled, fence.observedUnixMs,
            effect.desiredArtifact, requireCancellationProof(proof))
    }

    /** Resolves Unknown with exact positive, negative, terminal-failure, or cancellation proof. */
    fun resolveUnknown(
        effect: AndroidHostCommandEffect,
        proof: AndroidHostCommandEffectProof,
        nowUnixMs: Long,
    ): AndroidHostCommandEffectSettlement {
        validate(effect)
        if (exactProofReplay(effect, proof)) {
            val matches = when (effect.state) {
                AndroidHostCommandEffectState.Ready ->
                    proof.outcome in RETRYABLE_PROOF_OUTCOMES
                AndroidHostCommandEffectState.Succeeded ->
                    proof.outcome == AndroidHostCommandEffectProofOutcome.Succeeded
                AndroidHostCommandEffectState.FailedTerminal ->
                    proof.outcome == AndroidHostCommandEffectProofOutcome.FailedTerminal
                AndroidHostCommandEffectState.Cancelled ->
                    proof.outcome == AndroidHostCommandEffectProofOutcome.Cancelled
                else -> false
            }
            if (matches) return replaySettlement(effect)
            fail("proof replay cannot change an unknown resolution outcome")
        }
        if (effect.state != AndroidHostCommandEffectState.Unknown) {
            fail("only an unknown effect can be reconciled")
        }
        requireProofBinding(effect, proof)
        requireProofTime(effect, proof, nowUnixMs, requireActiveLease = false)
        return when (proof.outcome) {
            AndroidHostCommandEffectProofOutcome.Succeeded -> settlement(
                before = effect,
                after = terminal(
                    effect,
                    proof,
                    AndroidHostCommandEffectState.Succeeded,
                    nowUnixMs,
                    validateSuccessProof(effect, proof),
                    detail = null,
                ),
                outcome = proof.outcome,
            )
            AndroidHostCommandEffectProofOutcome.FailedTerminal -> settlement(
                before = effect,
                after = terminal(
                    effect,
                    proof,
                    AndroidHostCommandEffectState.FailedTerminal,
                    nowUnixMs,
                    effect.desiredArtifact,
                    requireFailureProof(effect, proof),
                ),
                outcome = proof.outcome,
            )
            AndroidHostCommandEffectProofOutcome.NotApplied -> {
                requireNotAppliedProof(proof, requireDetail = false)
                val ready = effect.copy(
                    state = AndroidHostCommandEffectState.Ready,
                    leaseOwner = null,
                    leaseUntilUnixMs = null,
                    updatedUnixMs = nextTime(effect.updatedUnixMs, nowUnixMs),
                    terminalUnixMs = null,
                    detail = null,
                    lastProof = proof.record(),
                ).also(::validate)
                settlement(effect, ready, proof.outcome)
            }
            AndroidHostCommandEffectProofOutcome.RuntimeLost -> {
                requireRuntimeLostProof(effect, proof)
                val ready = effect.copy(
                    state = AndroidHostCommandEffectState.Ready,
                    leaseOwner = null,
                    leaseUntilUnixMs = null,
                    updatedUnixMs = nextTime(effect.updatedUnixMs, nowUnixMs),
                    terminalUnixMs = null,
                    detail = null,
                    lastProof = proof.record(),
                ).also(::validate)
                settlement(effect, ready, proof.outcome)
            }
            AndroidHostCommandEffectProofOutcome.Cancelled -> settlement(
                before = effect,
                after = terminal(
                    effect,
                    proof,
                    AndroidHostCommandEffectState.Cancelled,
                    nowUnixMs,
                    effect.desiredArtifact,
                    requireCancellationProof(proof),
                ),
                outcome = proof.outcome,
            )
            AndroidHostCommandEffectProofOutcome.Unknown -> fail("unknown resolution cannot remain unknown")
        }
    }

    /**
     * Resolves one still-active native claim whose dispatch process epoch has been replaced.
     *
     * This is not lease expiry: the proof must carry the old claim's exact terminal receipt and a
     * serialization fence for the explicitly supplied current process epoch. Background recovery
     * apply effects become retryable RuntimeLost. A user Start may instead settle as an exact
     * owner-absent terminal failure; Stop/Cleanup settle only as absence-backed success.
     */
    fun resolveSupersededProcessClaim(
        effect: AndroidHostCommandEffect,
        proof: AndroidHostCommandEffectProof,
        currentProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
        nowUnixMs: Long,
    ): AndroidHostCommandEffectSettlement {
        validate(effect)
        requireActiveClaim(effect, proof, nowUnixMs)
        requireSupersededProcessBoundary(effect, proof, currentProcessEpoch)
        if (proof.outcome == AndroidHostCommandEffectProofOutcome.FailedTerminal) {
            if (!proof.confirmsInterruptedStart()) fail("superseded native failure requires an interrupted user Start")
            return settle(effect, proof, nowUnixMs)
        }
        return when (effect.kind) {
            AndroidHostCommandEffectKind.StartNativeTunnel,
            AndroidHostCommandEffectKind.ReloadNativeTunnel,
            AndroidHostCommandEffectKind.RollbackNativeTunnel,
            -> {
                requireRuntimeLostProof(effect, proof)
                val ready = effect.copy(
                    state = AndroidHostCommandEffectState.Ready,
                    leaseOwner = null,
                    leaseUntilUnixMs = null,
                    updatedUnixMs = nextTime(effect.updatedUnixMs, nowUnixMs),
                    terminalUnixMs = null,
                    detail = null,
                    lastProof = proof.record(),
                ).also(::validate)
                settlement(effect, ready, proof.outcome)
            }
            AndroidHostCommandEffectKind.StopNativeTunnel,
            AndroidHostCommandEffectKind.CleanupSupersededTunnel,
            -> {
                if (proof.outcome != AndroidHostCommandEffectProofOutcome.Succeeded) {
                    fail("superseded native cleanup requires exact absence-backed success")
                }
                settle(effect, proof, nowUnixMs)
            }
            else -> fail("only a native effect claim can be superseded by a process epoch")
        }
    }

    /** StillUnknown is report-only and must retain the old active claim unchanged. */
    fun validateSupersededProcessStillUnknownObservation(
        effect: AndroidHostCommandEffect,
        proof: AndroidHostCommandEffectProof,
        currentProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
        nowUnixMs: Long,
    ) {
        validate(effect)
        requireActiveClaim(effect, proof, nowUnixMs)
        requireSupersededProcessEpoch(effect, currentProcessEpoch)
        if (proof.outcome != AndroidHostCommandEffectProofOutcome.Unknown) {
            fail("superseded-process uncertain observation requires an unknown proof")
        }
        requireDetail(proof.detail, "superseded-process uncertain observation detail")
        requireWitness(proof.externalWitnessID, "superseded-process uncertain observation witness")
        rejectOutcomeFields(proof, allowDetail = true)
    }

    /**
     * Validates a fresh authoritative observation that an already Unknown effect is still Unknown.
     *
     * This is intentionally observation-only: it emits no replacement row and therefore cannot
     * refresh [AndroidHostCommandEffect.updatedUnixMs] or turn a process-start scan into a durable
     * hot loop. Reconciliation callers may report the evidence and wait for a later bounded pass.
     */
    fun validateStillUnknownObservation(
        effect: AndroidHostCommandEffect,
        proof: AndroidHostCommandEffectProof,
        nowUnixMs: Long,
    ) {
        validate(effect)
        if (effect.state != AndroidHostCommandEffectState.Unknown) {
            fail("still-unknown observation requires an unknown effect")
        }
        requireProofBinding(effect, proof)
        requireProofTime(effect, proof, nowUnixMs, requireActiveLease = false)
        if (proof.outcome != AndroidHostCommandEffectProofOutcome.Unknown) {
            fail("still-unknown observation requires an unknown proof")
        }
        requireDetail(proof.detail, "still-unknown observation detail")
        requireWitness(proof.externalWitnessID, "still-unknown observation witness")
        rejectOutcomeFields(proof, allowDetail = true)
    }

    private fun replaySettlement(effect: AndroidHostCommandEffect) =
        AndroidHostCommandEffectSettlement(
            effect = effect,
            // Proof replay is observational. Re-emitting ownership deltas could double-release a
            // content hash after process death.
            artifacts = AndroidHostCommandArtifactSettlementPlan(),
        )

    private fun settlement(
        before: AndroidHostCommandEffect,
        after: AndroidHostCommandEffect,
        outcome: AndroidHostCommandEffectProofOutcome,
    ): AndroidHostCommandEffectSettlement {
        val artifacts = when (outcome) {
            AndroidHostCommandEffectProofOutcome.Succeeded -> when (before.kind) {
                AndroidHostCommandEffectKind.PrepareStartArtifact,
                AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
                -> AndroidHostCommandArtifactSettlementPlan(
                    sessionDirective = AndroidHostCommandArtifactSessionDirective.MaterializeDesired,
                    materializedDesired = after.desiredArtifact,
                    finalDesired = after.desiredArtifact,
                    finalApplied = before.appliedArtifact,
                    retainDesired = after.desiredArtifact,
                    retainApplied = before.appliedArtifact,
                )
                AndroidHostCommandEffectKind.RequestVpnPermission ->
                    AndroidHostCommandArtifactSettlementPlan(
                        finalDesired = before.desiredArtifact,
                        finalApplied = before.appliedArtifact,
                        retainDesired = before.desiredArtifact,
                        retainApplied = before.appliedArtifact,
                    )
                AndroidHostCommandEffectKind.StartNativeTunnel,
                AndroidHostCommandEffectKind.ReloadNativeTunnel,
                -> AndroidHostCommandArtifactSettlementPlan(
                    sessionDirective = AndroidHostCommandArtifactSessionDirective.PromoteDesired,
                    promotedApplied = before.desiredArtifact,
                    finalDesired = before.desiredArtifact,
                    finalApplied = before.desiredArtifact,
                    retainDesired = before.desiredArtifact,
                    retainApplied = before.desiredArtifact,
                    releaseAppliedCandidate = before.appliedArtifact,
                )
                AndroidHostCommandEffectKind.RollbackNativeTunnel ->
                    AndroidHostCommandArtifactSettlementPlan(
                        sessionDirective = AndroidHostCommandArtifactSessionDirective.RestoreApplied,
                        finalDesired = before.desiredArtifact,
                        finalApplied = before.desiredArtifact,
                        retainDesired = before.desiredArtifact,
                        retainApplied = before.desiredArtifact,
                    )
                AndroidHostCommandEffectKind.StopNativeTunnel,
                AndroidHostCommandEffectKind.CleanupSupersededTunnel,
                -> AndroidHostCommandArtifactSettlementPlan(
                    sessionDirective = AndroidHostCommandArtifactSessionDirective.ReleaseApplied,
                    releaseAppliedCandidate = before.appliedArtifact,
                )
                AndroidHostCommandEffectKind.PublishNotification ->
                    AndroidHostCommandArtifactSettlementPlan(
                        finalDesired = before.desiredArtifact,
                        finalApplied = before.appliedArtifact,
                        retainDesired = before.desiredArtifact,
                        retainApplied = before.appliedArtifact,
                    )
            }
            AndroidHostCommandEffectProofOutcome.FailedTerminal,
            AndroidHostCommandEffectProofOutcome.Cancelled,
            -> failureArtifactSettlement(before)
            AndroidHostCommandEffectProofOutcome.NotApplied ->
                AndroidHostCommandArtifactSettlementPlan(
                    finalDesired = before.desiredArtifact,
                    finalApplied = before.appliedArtifact,
                    retainDesired = before.desiredArtifact,
                    retainApplied = before.appliedArtifact,
                )
            AndroidHostCommandEffectProofOutcome.RuntimeLost ->
                AndroidHostCommandArtifactSettlementPlan(
                    finalDesired = before.desiredArtifact,
                    finalApplied = before.appliedArtifact,
                    retainDesired = before.desiredArtifact,
                    retainApplied = before.appliedArtifact,
                )
            AndroidHostCommandEffectProofOutcome.Unknown ->
                fail("unknown proof does not settle artifact ownership")
        }
        return AndroidHostCommandEffectSettlement(after, artifacts)
    }

    private fun failureArtifactSettlement(
        effect: AndroidHostCommandEffect,
    ): AndroidHostCommandArtifactSettlementPlan = when (effect.kind) {
        AndroidHostCommandEffectKind.ReloadNativeTunnel ->
            AndroidHostCommandArtifactSettlementPlan(
                finalDesired = effect.desiredArtifact,
                finalApplied = effect.appliedArtifact,
                retainDesired = effect.desiredArtifact,
                retainApplied = effect.appliedArtifact,
            )
        AndroidHostCommandEffectKind.RollbackNativeTunnel ->
            AndroidHostCommandArtifactSettlementPlan(
                finalDesired = effect.desiredArtifact,
                finalApplied = effect.appliedArtifact,
                retainDesired = effect.desiredArtifact,
                retainApplied = effect.appliedArtifact,
            )
        AndroidHostCommandEffectKind.RequestVpnPermission,
        AndroidHostCommandEffectKind.StartNativeTunnel,
        -> AndroidHostCommandArtifactSettlementPlan(
            sessionDirective = AndroidHostCommandArtifactSessionDirective.RequireStoppedCleanup,
            releaseDesiredCandidate = effect.desiredArtifact,
        )
        AndroidHostCommandEffectKind.PrepareStartArtifact,
        AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
        AndroidHostCommandEffectKind.StopNativeTunnel,
        AndroidHostCommandEffectKind.CleanupSupersededTunnel,
        AndroidHostCommandEffectKind.PublishNotification,
        -> AndroidHostCommandArtifactSettlementPlan(
            finalApplied = effect.appliedArtifact,
            retainApplied = effect.appliedArtifact,
            releaseDesiredCandidate = effect.desiredArtifact,
        )
    }

    private fun terminal(
        effect: AndroidHostCommandEffect,
        proof: AndroidHostCommandEffectProof,
        state: AndroidHostCommandEffectState,
        nowUnixMs: Long,
        desiredArtifact: AndroidHostCommandEffectArtifact?,
        detail: String?,
    ): AndroidHostCommandEffect {
        val terminalAt = nextTime(effect.updatedUnixMs, nowUnixMs)
        return effect.copy(
            state = state,
            desiredArtifact = desiredArtifact,
            updatedUnixMs = terminalAt,
            terminalUnixMs = terminalAt,
            detail = detail,
            lastProof = proof.record(),
        ).also(::validate)
    }

    private fun requireActiveClaim(
        effect: AndroidHostCommandEffect,
        proof: AndroidHostCommandEffectProof,
        nowUnixMs: Long,
    ) {
        validate(effect)
        if (effect.state != AndroidHostCommandEffectState.Claimed) {
            fail("effect does not have an active claim")
        }
        requireProofBinding(effect, proof)
        requireProofTime(effect, proof, nowUnixMs, requireActiveLease = true)
    }

    private fun requireProofBinding(
        effect: AndroidHostCommandEffect,
        proof: AndroidHostCommandEffectProof,
    ) {
        requireProofID(proof.proofID)
        if (proof.claim != effect.claim()) {
            fail("effect proof does not bind the exact durable claim")
        }
        validateNativeRuntimeFence(proof)
    }

    /** Same proof ID is an idempotent no-op only when every persisted proof field is identical. */
    private fun exactProofReplay(
        effect: AndroidHostCommandEffect,
        proof: AndroidHostCommandEffectProof,
    ): Boolean {
        validate(effect)
        val previous = effect.lastProof ?: return false
        if (previous.proofID != proof.proofID) return false
        val candidate = proof.record()
        if (candidate != previous) fail("effect proof ID was rebound to different evidence")
        return true
    }

    private fun requireProofTime(
        effect: AndroidHostCommandEffect,
        proof: AndroidHostCommandEffectProof,
        nowUnixMs: Long,
        requireActiveLease: Boolean,
    ) {
        requirePositiveTime(nowUnixMs, "proof commit time")
        requirePositiveTime(proof.observedUnixMs, "proof observation time")
        if (proof.observedUnixMs > nowUnixMs) fail("effect proof is from the future")
        if (proof.observedUnixMs < effect.updatedUnixMs) fail("effect proof predates the durable claim state")
        if (
            requireActiveLease &&
            (nowUnixMs >= requireNotNull(effect.leaseUntilUnixMs) ||
                proof.observedUnixMs >= effect.leaseUntilUnixMs)
        ) {
            fail("effect claim lease has expired")
        }
    }

    /** Returns the durable artifact to retain after success. */
    private fun validateSuccessProof(
        effect: AndroidHostCommandEffect,
        proof: AndroidHostCommandEffectProof,
    ): AndroidHostCommandEffectArtifact? {
        if (proof.detail != null) fail("successful effect proof cannot contain an error detail")
        if (proof.nativeOwnerObservation != null) {
            fail("successful effect proof contains terminal owner evidence")
        }
        return when (effect.kind) {
            AndroidHostCommandEffectKind.PrepareStartArtifact,
            AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
            -> {
                val artifact = proof.desiredArtifact
                    ?: fail("artifact preparation proof omitted the artifact")
                validateArtifact(artifact)
                requireWitness(proof.externalWitnessID, "Core artifact proof witness")
                rejectPermissionAndCleanup(proof)
                artifact
            }
            AndroidHostCommandEffectKind.RequestVpnPermission -> {
                if (proof.permissionGranted == null) fail("permission proof omitted its decision")
                requireWitness(proof.externalWitnessID, "permission result witness")
                if (
                    proof.desiredArtifact != null &&
                    proof.desiredArtifact != effect.desiredArtifact
                ) {
                    fail("permission proof changed the bound artifact")
                }
                if (proof.cleanupTarget != null) fail("permission proof contains cleanup evidence")
                effect.desiredArtifact
            }
            AndroidHostCommandEffectKind.StartNativeTunnel,
            AndroidHostCommandEffectKind.ReloadNativeTunnel,
            AndroidHostCommandEffectKind.RollbackNativeTunnel,
            -> {
                if (
                    proof.desiredArtifact != effect.desiredArtifact ||
                    proof.desiredArtifact == null
                ) {
                    fail("native apply proof does not match the bound artifact")
                }
                requireWitness(proof.externalWitnessID, "native owner proof")
                if (proof.permissionGranted != null || proof.cleanupTarget != null) {
                    fail("native apply proof contains unrelated evidence")
                }
                effect.desiredArtifact
            }
            AndroidHostCommandEffectKind.StopNativeTunnel,
            AndroidHostCommandEffectKind.CleanupSupersededTunnel,
            -> {
                if (proof.cleanupTarget != effect.cleanupTarget || proof.cleanupTarget == null) {
                    fail("cleanup proof does not match the exact cleanup target")
                }
                requireWitness(proof.externalWitnessID, "native cleanup witness")
                if (proof.desiredArtifact != null || proof.permissionGranted != null) {
                    fail("cleanup proof contains unrelated evidence")
                }
                effect.desiredArtifact
            }
            AndroidHostCommandEffectKind.PublishNotification -> {
                requireWitness(proof.externalWitnessID, "notification publication witness")
                if (
                    proof.desiredArtifact != null ||
                    proof.cleanupTarget != null ||
                    proof.permissionGranted != null
                ) {
                    fail("notification proof contains unrelated evidence")
                }
                effect.desiredArtifact
            }
        }
    }

    private fun requireFailureProof(
        effect: AndroidHostCommandEffect,
        proof: AndroidHostCommandEffectProof,
    ): String {
        val detail = requireDetail(proof.detail, "terminal effect failure")
        requireWitness(proof.externalWitnessID, "terminal failure witness")
        if (
            proof.desiredArtifact != null ||
            proof.cleanupTarget != null ||
            proof.permissionGranted != null
        ) {
            fail("terminal failure proof contains success evidence")
        }
        if (proof.nativeOwnerObservation !in expectedFailureOwnerObservations(effect.kind)) {
            fail("terminal native failure proof omitted or changed its exact owner observation")
        }
        return detail
    }

    private fun expectedFailureOwnerObservations(
        kind: AndroidHostCommandEffectKind,
    ): Set<AndroidHostCommandNativeOwnerObservation?> = when (kind) {
        AndroidHostCommandEffectKind.StartNativeTunnel ->
            setOf(AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied)
        AndroidHostCommandEffectKind.ReloadNativeTunnel ->
            setOf(
                AndroidHostCommandNativeOwnerObservation.PreviousOwnerRetained,
                AndroidHostCommandNativeOwnerObservation.RuntimeRecoveryOwnerAbsent,
            )
        AndroidHostCommandEffectKind.RollbackNativeTunnel ->
            setOf(
                AndroidHostCommandNativeOwnerObservation.FailedDesiredOwnerRetained,
                AndroidHostCommandNativeOwnerObservation.RuntimeRecoveryOwnerAbsent,
            )
        AndroidHostCommandEffectKind.StopNativeTunnel,
        AndroidHostCommandEffectKind.CleanupSupersededTunnel,
        -> setOf(AndroidHostCommandNativeOwnerObservation.CleanupOwnerRetained)
        else -> setOf(null)
    }

    private fun requireCancellationProof(proof: AndroidHostCommandEffectProof): String {
        val detail = requireDetail(proof.detail, "effect cancellation detail")
        requireWitness(proof.externalWitnessID, "effect cancellation witness")
        if (
            proof.desiredArtifact != null ||
            proof.cleanupTarget != null ||
            proof.permissionGranted != null ||
            proof.nativeOwnerObservation != null
        ) {
            fail("cancellation proof contains effect success evidence")
        }
        return detail
    }

    private fun requireNotAppliedProof(
        proof: AndroidHostCommandEffectProof,
        requireDetail: Boolean,
    ) {
        if (proof.outcome != AndroidHostCommandEffectProofOutcome.NotApplied) {
            fail("claim release requires a not-applied proof")
        }
        requireWitness(proof.externalWitnessID, "negative dispatch witness")
        if (requireDetail) {
            requireDetail(proof.detail, "negative dispatch detail")
        }
        rejectOutcomeFields(proof, allowDetail = requireDetail)
    }

    private fun requireRuntimeLostProof(
        effect: AndroidHostCommandEffect,
        proof: AndroidHostCommandEffectProof,
    ) {
        if (proof.outcome != AndroidHostCommandEffectProofOutcome.RuntimeLost) {
            fail("runtime-loss reconciliation requires a RuntimeLost proof")
        }
        if (effect.kind !in RUNTIME_LOSS_EFFECTS) {
            fail("runtime-loss reconciliation is not valid for this effect kind")
        }
        requireWitness(proof.externalWitnessID, "runtime-loss witness")
        requireDetail(proof.detail, "runtime-loss detail")
        rejectOutcomeFields(proof, allowDetail = true)
    }

    private fun requireSupersededProcessBoundary(
        effect: AndroidHostCommandEffect,
        proof: AndroidHostCommandEffectProof,
        currentProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
    ) {
        val claimEpoch = requireSupersededProcessEpoch(effect, currentProcessEpoch)
        val fence = proof.nativeRuntimeFence
            ?: fail("superseded native claim proof omitted its runtime commit fence")
        if (
            fence.receiptKey.processEpoch != claimEpoch ||
            fence.processEpoch != currentProcessEpoch ||
            fence.receiptKey.processEpoch == fence.processEpoch
        ) {
            fail("superseded native claim fence does not cross the exact process boundary")
        }
    }

    private fun requireSupersededProcessEpoch(
        effect: AndroidHostCommandEffect,
        currentProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
    ): AndroidPlatformNativeRuntimeProcessEpoch {
        if (effect.kind !in NATIVE_EFFECTS) {
            fail("only a native effect claim can be superseded by a process epoch")
        }
        val claimEpoch = runCatching {
            AndroidPlatformNativeRuntimeProcessEpoch.fromLeaseOwner(
                effect.leaseOwner ?: fail("superseded native claim omitted its lease owner"),
            )
        }.getOrElse {
            fail("superseded native claim lease owner has no process epoch")
        }
        if (claimEpoch == currentProcessEpoch) {
            fail("same-process native claim cannot bypass its active lease")
        }
        return claimEpoch
    }

    private fun rejectOutcomeFields(proof: AndroidHostCommandEffectProof, allowDetail: Boolean) {
        if (
            proof.desiredArtifact != null ||
            proof.cleanupTarget != null ||
            proof.permissionGranted != null ||
            proof.nativeOwnerObservation != null ||
            (!allowDetail && proof.detail != null)
        ) {
            fail("negative reconciliation proof contains outcome evidence")
        }
    }

    private fun rejectPermissionAndCleanup(proof: AndroidHostCommandEffectProof) {
        if (
            proof.permissionGranted != null ||
            proof.cleanupTarget != null ||
            proof.nativeOwnerObservation != null
        ) {
            fail("artifact proof contains unrelated evidence")
        }
    }

    private fun AndroidHostCommandEffect.claim(): AndroidHostCommandEffectClaim {
        val owner = leaseOwner ?: fail("effect claim owner is missing")
        val until = leaseUntilUnixMs ?: fail("effect claim deadline is missing")
        if (attempt <= 0) fail("effect claim attempt is invalid")
        return AndroidHostCommandEffectClaim(
            effectID = effectID,
            ordinal = ordinal,
            commandRef = commandRef,
            kind = kind,
            attempt = attempt,
            leaseOwner = owner,
            leaseUntilUnixMs = until,
            targetSession = targetSession,
            desiredSession = desiredSession,
            desiredArtifact = desiredArtifact,
            appliedArtifact = appliedArtifact,
            cleanupTarget = cleanupTarget,
        )
    }

    private fun AndroidHostCommandEffectProof.record(): AndroidHostCommandEffectProofRecord {
        val witness = externalWitnessID
            ?: fail("effect proof external witness is missing")
        requireWitness(witness, "effect proof external witness")
        validateNativeRuntimeFence(this)
        return AndroidHostCommandEffectProofRecord(
            proofID = proofID,
            outcome = outcome,
            observedUnixMs = observedUnixMs,
            claimFingerprint = claimFingerprint(claim),
            nativeRuntimeFenceFingerprint = nativeRuntimeFence?.fingerprint(),
            externalWitnessID = witness,
            nativeOwnerObservation = nativeOwnerObservation,
            permissionGranted = permissionGranted,
            desiredArtifact = desiredArtifact,
            cleanupTarget = cleanupTarget,
            detail = detail,
        )
    }

    private fun validate(effect: AndroidHostCommandEffect) {
        if (!isPrefixedLowerHex(effect.effectID, "e1:", 32)) {
            fail("effect ID is not canonical")
        }
        if (effect.ordinal <= 0) fail("effect ordinal must be positive")
        validateCommandRef(effect.commandRef)
        validateEffectShape(effect)
        if (effect.attempt < 0) fail("effect attempt is negative")
        requirePositiveTime(effect.createdUnixMs, "effect creation time")
        if (effect.updatedUnixMs < effect.createdUnixMs) fail("effect update time precedes creation")
        val hasLease = effect.leaseOwner != null || effect.leaseUntilUnixMs != null
        if ((effect.leaseOwner == null) != (effect.leaseUntilUnixMs == null)) {
            fail("effect lease owner and deadline disagree")
        }
        if (effect.state == AndroidHostCommandEffectState.Ready) {
            if (hasLease || effect.terminalUnixMs != null || effect.detail != null) {
                fail("ready effect contains claim or terminal metadata")
            }
        } else {
            if (!hasLease || effect.attempt <= 0) fail("claimed effect provenance is missing")
            requireLeaseOwner(requireNotNull(effect.leaseOwner))
            requirePositiveTime(requireNotNull(effect.leaseUntilUnixMs), "effect lease deadline")
        }
        if (effect.state.terminal) {
            if (effect.terminalUnixMs != effect.updatedUnixMs) fail("terminal effect time is invalid")
            when (effect.state) {
                AndroidHostCommandEffectState.Succeeded -> if (effect.detail != null) {
                    fail("succeeded effect contains a failure detail")
                }
                AndroidHostCommandEffectState.FailedTerminal,
                AndroidHostCommandEffectState.Cancelled,
                -> requireDetail(effect.detail, "terminal effect detail")
                else -> Unit
            }
        } else if (effect.terminalUnixMs != null) {
            fail("non-terminal effect contains a terminal time")
        }
        if (effect.state == AndroidHostCommandEffectState.Unknown) {
            requireDetail(effect.detail, "unknown effect detail")
        }
        validateLastProof(effect)
        effect.desiredArtifact?.let(::validateArtifact)
        effect.appliedArtifact?.let(::validateArtifact)
        effect.targetSession?.let(::validateCursor)
        effect.desiredSession?.let(::validateCursor)
        effect.cleanupTarget?.let(::validateCursor)
    }

    private fun validateLastProof(effect: AndroidHostCommandEffect) {
        val proof = effect.lastProof
        if (effect.attempt == 0L) {
            if (proof != null) fail("unclaimed effect contains proof history")
            return
        }
        when (effect.state) {
            AndroidHostCommandEffectState.Ready -> if (
                proof?.outcome !in RETRYABLE_PROOF_OUTCOMES
            ) {
                fail("reconciled ready effect omitted its negative proof")
            }
            AndroidHostCommandEffectState.Claimed -> if (
                proof != null && proof.outcome !in RETRYABLE_PROOF_OUTCOMES
            ) {
                fail("claimed effect contains incompatible prior proof")
            }
            AndroidHostCommandEffectState.Unknown -> if (
                proof?.outcome != AndroidHostCommandEffectProofOutcome.Unknown
            ) {
                fail("unknown effect omitted its unknown proof")
            }
            AndroidHostCommandEffectState.Succeeded -> if (
                proof?.outcome != AndroidHostCommandEffectProofOutcome.Succeeded
            ) {
                fail("succeeded effect omitted its success proof")
            }
            AndroidHostCommandEffectState.FailedTerminal -> if (
                proof?.outcome != AndroidHostCommandEffectProofOutcome.FailedTerminal
            ) {
                fail("failed effect omitted its failure proof")
            }
            AndroidHostCommandEffectState.Cancelled -> if (
                proof?.outcome != AndroidHostCommandEffectProofOutcome.Cancelled
            ) {
                fail("cancelled effect omitted its cancellation proof")
            }
        }
        proof ?: return
        requireProofID(proof.proofID)
        requirePositiveTime(proof.observedUnixMs, "persisted proof observation time")
        if (proof.observedUnixMs > effect.updatedUnixMs) fail("persisted proof is newer than its effect")
        if (!isFingerprint(proof.claimFingerprint)) {
            fail("persisted proof claim fingerprint is invalid")
        }
        proof.nativeRuntimeFenceFingerprint?.let { fingerprint ->
            if (
                !isFingerprint(fingerprint) ||
                effect.kind !in NATIVE_EFFECTS ||
                proof.outcome !in NATIVE_FENCED_PROOF_OUTCOMES
            ) {
                fail("persisted native runtime fence fingerprint is invalid")
            }
        }
        requireWitness(proof.externalWitnessID, "persisted proof witness")
        proof.desiredArtifact?.let(::validateArtifact)
        proof.cleanupTarget?.let(::validateCursor)
        proof.detail?.let { requireDetail(it, "persisted proof detail") }
        val expectedObservations = if (
            proof.outcome == AndroidHostCommandEffectProofOutcome.FailedTerminal
        ) {
            expectedFailureOwnerObservations(effect.kind)
        } else {
            setOf(null)
        }
        if (proof.nativeOwnerObservation !in expectedObservations) {
            fail("persisted native owner observation differs from its effect outcome")
        }
        if (proof.outcome == AndroidHostCommandEffectProofOutcome.RuntimeLost) {
            if (effect.kind !in RUNTIME_LOSS_EFFECTS) {
                fail("persisted RuntimeLost proof belongs to an incompatible effect kind")
            }
            requireDetail(proof.detail, "persisted runtime-loss detail")
            if (
                proof.desiredArtifact != null ||
                proof.cleanupTarget != null ||
                proof.permissionGranted != null
            ) {
                fail("persisted RuntimeLost proof contains outcome evidence")
            }
        }
        // These rows retain every field needed to re-create the settling claim. Preparation success
        // replaces the formerly-null desired artifact, while NotApplied clears its lease, so those
        // two states deliberately rely on the persisted canonical fingerprint instead.
        val reconstructible = when (effect.state) {
            AndroidHostCommandEffectState.Unknown,
            AndroidHostCommandEffectState.FailedTerminal,
            AndroidHostCommandEffectState.Cancelled,
            -> true
            AndroidHostCommandEffectState.Succeeded -> effect.kind !in PREPARATION_EFFECTS
            AndroidHostCommandEffectState.Ready,
            AndroidHostCommandEffectState.Claimed,
            -> false
        }
        if (reconstructible && proof.claimFingerprint != claimFingerprint(effect.claim())) {
            fail("persisted proof fingerprint does not bind its retained claim provenance")
        }
    }

    private fun validateEffectShape(effect: AndroidHostCommandEffect) {
        val operation = effect.commandRef.operation
        when (effect.kind) {
            AndroidHostCommandEffectKind.PrepareStartArtifact -> {
                requireOperation(operation, AndroidHostCommandOperation.StartTunnel)
                requireNull(effect.desiredSession, "start preparation desired cursor")
                requirePreparedArtifactShape(effect, "start preparation artifact")
                requireNull(effect.appliedArtifact, "start preparation applied artifact")
                requireNull(effect.cleanupTarget, "start preparation cleanup target")
            }
            AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact -> {
                requireReloadOperation(operation)
                requireNotNullField(effect.targetSession, "routing preparation target cursor")
                requireNull(effect.desiredSession, "routing preparation desired cursor")
                requirePreparedArtifactShape(effect, "routing preparation artifact")
                requireNotNullField(effect.appliedArtifact, "routing preparation applied artifact")
                requireNull(effect.cleanupTarget, "routing preparation cleanup target")
            }
            AndroidHostCommandEffectKind.RequestVpnPermission -> {
                requireOperation(operation, AndroidHostCommandOperation.StartTunnel)
                requireNotNullField(effect.desiredSession, "permission desired cursor")
                requireNotNullField(effect.desiredArtifact, "permission desired artifact")
                requireNull(effect.appliedArtifact, "permission applied artifact")
                requireNull(effect.cleanupTarget, "permission cleanup target")
            }
            AndroidHostCommandEffectKind.StartNativeTunnel -> {
                requireStartNativeOperation(operation)
                requireNotNullField(effect.desiredSession, "start desired cursor")
                requireNotNullField(effect.desiredArtifact, "start desired artifact")
                requireNull(effect.appliedArtifact, "start applied artifact")
                requireNull(effect.cleanupTarget, "start cleanup target")
            }
            AndroidHostCommandEffectKind.ReloadNativeTunnel -> {
                requireReloadOperation(operation)
                val target = requireNotNullField(effect.targetSession, "reload target cursor")
                val desired = requireNotNullField(effect.desiredSession, "reload desired cursor")
                requireNotNullField(effect.desiredArtifact, "reload desired artifact")
                requireNotNullField(effect.appliedArtifact, "reload applied artifact")
                requireNull(effect.cleanupTarget, "reload cleanup target")
                if (
                    target.ref != desired.ref ||
                    desired.revision <= target.revision ||
                    desired.updatedUnixMs <= target.updatedUnixMs
                ) {
                    fail("reload desired cursor does not advance its exact target")
                }
            }
            AndroidHostCommandEffectKind.RollbackNativeTunnel -> {
                requireReloadOperation(operation)
                val failed = requireNotNullField(effect.targetSession, "rollback failed cursor")
                val restored = requireNotNullField(effect.desiredSession, "rollback restored cursor")
                val restoredArtifact = requireNotNullField(
                    effect.desiredArtifact,
                    "rollback restored artifact",
                )
                if (effect.appliedArtifact != restoredArtifact) {
                    fail("rollback artifact fields do not bind the same restored owner")
                }
                requireNull(effect.cleanupTarget, "rollback cleanup target")
                if (
                    failed.ref != restored.ref ||
                    failed.revision <= restored.revision ||
                    failed.updatedUnixMs <= restored.updatedUnixMs
                ) {
                    fail("rollback restored cursor does not precede its exact failed target")
                }
            }
            AndroidHostCommandEffectKind.StopNativeTunnel -> {
                requireOperation(operation, AndroidHostCommandOperation.StopTunnel)
                val target = requireNotNullField(effect.targetSession, "stop target cursor")
                val desired = requireNotNullField(effect.desiredSession, "stop desired cursor")
                if (effect.cleanupTarget != target) fail("stop cleanup target does not match its input cursor")
                requireNull(effect.desiredArtifact, "stop desired artifact")
                requireNotNullField(effect.appliedArtifact, "stop applied artifact")
                if (
                    desired.ref == target.ref ||
                    desired.ref.generation <= target.ref.generation ||
                    desired.updatedUnixMs <= target.updatedUnixMs
                ) {
                    fail("stop desired cursor does not fence its exact target")
                }
            }
            AndroidHostCommandEffectKind.CleanupSupersededTunnel -> {
                val target = requireNotNullField(effect.targetSession, "cleanup target cursor")
                if (effect.cleanupTarget != target) fail("cleanup target fields disagree")
                requireNull(effect.desiredArtifact, "cleanup desired artifact")
                requireNotNullField(effect.appliedArtifact, "cleanup applied artifact")
            }
            AndroidHostCommandEffectKind.PublishNotification -> {
                requireNull(effect.cleanupTarget, "notification cleanup target")
                requireNull(effect.desiredArtifact, "notification desired artifact")
            }
        }
    }

    private fun validateCommandRef(ref: AndroidHostCommandRef) {
        val logicalID = ref.logicalID
        val createdEnd = logicalID.indexOf(':', startIndex = 3)
        val expiresEnd = if (createdEnd < 0) -1 else {
            logicalID.indexOf(':', startIndex = createdEnd + 1)
        }
        val created = parseCanonicalPositiveLong(logicalID, 3, createdEnd)
        val expires = parseCanonicalPositiveLong(logicalID, createdEnd + 1, expiresEnd)
        val nonceStart = expiresEnd + 1
        if (
            !logicalID.startsWith("m1:") ||
            expiresEnd < 0 ||
            nonceStart + 32 != logicalID.length ||
            !isLowerHex(logicalID, nonceStart, logicalID.length) ||
            created == null ||
            expires == null ||
            created != ref.createdUnixMs ||
            expires != ref.expiresUnixMs ||
            created <= 0 ||
            expires <= created ||
            logicalID.regionMatches(nonceStart, ZERO_NONCE, 0, ZERO_NONCE.length) ||
            !isFingerprint(ref.payloadFingerprint)
        ) {
            fail("effect command reference is not canonical")
        }
    }

    private fun validateCursor(cursor: AndroidTunnelSessionCursor) {
        if (
            !isExactLowerHex(cursor.ref.token, 64) ||
            cursor.ref.generation <= 0 ||
            cursor.revision <= 0 ||
            cursor.updatedUnixMs <= 0
        ) {
            fail("effect tunnel cursor is invalid")
        }
    }

    private fun validateArtifact(artifact: AndroidHostCommandEffectArtifact) {
        if (!isExactLowerHex(artifact.configSHA256, 64)) fail("effect artifact hash is invalid")
        if (artifact.sizeBytes !in 1..MAX_TUNNEL_ARTIFACT_BYTES) {
            fail("effect artifact size is invalid")
        }
    }

    /** Stable, storage-neutral digest of every claim capability dimension. */
    fun claimFingerprint(claim: AndroidHostCommandEffectClaim): String =
        CLAIM_FINGERPRINTS.getOrCompute(claim, ::calculateClaimFingerprint)

    private fun calculateClaimFingerprint(claim: AndroidHostCommandEffectClaim): String {
        val canonical = buildString {
            field("android-host-effect-claim-v2")
            field(claim.effectID)
            field(claim.ordinal.toString())
            field(claim.commandRef.logicalID)
            field(claim.commandRef.operation.protoSymbol)
            field(claim.commandRef.payloadFingerprint)
            field(claim.commandRef.createdUnixMs.toString())
            field(claim.commandRef.expiresUnixMs.toString())
            field(claim.kind.wireValue)
            field(claim.attempt.toString())
            field(claim.leaseOwner)
            field(claim.leaseUntilUnixMs.toString())
            cursor(claim.targetSession)
            cursor(claim.desiredSession)
            artifact(claim.desiredArtifact)
            artifact(claim.appliedArtifact)
            cursor(claim.cleanupTarget)
        }
        val digest = CLAIM_DIGEST.get()!!
            .digest(canonical.toByteArray(StandardCharsets.UTF_8))
            .toLowercaseHex()
        return "sha256:$digest"
    }

    private fun StringBuilder.field(value: String?) {
        if (value == null) {
            append("-1:")
        } else {
            append(value.length).append(':').append(value)
        }
    }

    private fun StringBuilder.cursor(value: AndroidTunnelSessionCursor?) {
        if (value == null) {
            field(null)
            return
        }
        field("cursor")
        field(value.ref.token)
        field(value.ref.generation.toString())
        field(value.revision.toString())
        field(value.updatedUnixMs.toString())
    }

    private fun StringBuilder.artifact(value: AndroidHostCommandEffectArtifact?) {
        if (value == null) {
            field(null)
            return
        }
        field("artifact")
        field(value.configSHA256)
        field(value.sizeBytes.toString())
        field(value.sourceStateVersion.lineage)
        field(value.sourceStateVersion.generation.toString())
        field(if (value.smartRouting) "1" else "0")
    }

    private fun requireOperation(
        actual: AndroidHostCommandOperation,
        expected: AndroidHostCommandOperation,
    ) {
        if (actual != expected) fail("effect kind does not match its command operation")
    }

    private fun requireReloadOperation(actual: AndroidHostCommandOperation) {
        if (!actual.isReloadOperation()) {
            fail("effect kind does not match its Reload command operation")
        }
    }

    private fun requireStartNativeOperation(actual: AndroidHostCommandOperation) {
        if (
            actual != AndroidHostCommandOperation.StartTunnel &&
            actual != AndroidHostCommandOperation.RestoreNativeRuntime &&
            actual != AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot
        ) {
            fail("effect kind does not match its native Start command operation")
        }
    }

    private fun requirePreparedArtifactShape(effect: AndroidHostCommandEffect, field: String) {
        if (effect.state == AndroidHostCommandEffectState.Succeeded) {
            requireNotNullField(effect.desiredArtifact, field)
        } else {
            requireNull(effect.desiredArtifact, field)
        }
    }

    private fun requireLeaseOwner(value: String) {
        if (value.length !in 1..128 || value.any { !it.isOwnerCharacter() }) {
            fail("effect lease owner is invalid")
        }
    }

    private fun requireProofID(value: String) {
        if (!isPrefixedLowerHex(value, "p1:", 32)) fail("effect proof ID is invalid")
    }

    private fun validateNativeRuntimeFence(proof: AndroidHostCommandEffectProof) {
        val fence = proof.nativeRuntimeFence ?: return
        if (
            proof.claim.kind !in NATIVE_EFFECTS ||
            proof.outcome !in NATIVE_FENCED_PROOF_OUTCOMES
        ) {
            fail("native runtime fence belongs to an incompatible effect proof")
        }
        val key = fence.receiptKey
        val claimEpoch = runCatching {
            AndroidPlatformNativeRuntimeProcessEpoch.fromLeaseOwner(proof.claim.leaseOwner)
        }.getOrElse {
            fail("native runtime fence claim owner has no process epoch")
        }
        if (
            key.effectID != proof.claim.effectID ||
            key.attempt != proof.claim.attempt ||
            key.kind != proof.claim.kind ||
            key.processEpoch != claimEpoch ||
            key.claimFingerprint != claimFingerprint(proof.claim)
        ) {
            fail("native runtime fence does not bind the exact effect claim")
        }
        if (
            proof.externalWitnessID != fence.externalWitnessID ||
            fence.receiptRecordedUnixMs > proof.observedUnixMs
        ) {
            fail("native runtime fence witness or time differs from its proof")
        }
        when (proof.outcome) {
            AndroidHostCommandEffectProofOutcome.FailedTerminal -> if (
                fence.receiptPhase != AndroidPlatformNativeRuntimeReceiptPhase.Failed &&
                !proof.confirmsInterruptedStart()
            ) {
                fail("terminal native failure does not carry a failed receipt fence")
            }
            AndroidHostCommandEffectProofOutcome.NotApplied -> if (
                fence.receiptPhase != AndroidPlatformNativeRuntimeReceiptPhase.NotObserved
            ) {
                fail("native NotApplied proof does not carry a not-observed receipt fence")
            }
            AndroidHostCommandEffectProofOutcome.Succeeded -> if (
                proof.claim.kind in NATIVE_APPLY_EFFECTS &&
                fence.receiptPhase != AndroidPlatformNativeRuntimeReceiptPhase.Succeeded
            ) {
                fail("native apply success does not carry a succeeded receipt fence")
            }
            AndroidHostCommandEffectProofOutcome.RuntimeLost -> Unit
            AndroidHostCommandEffectProofOutcome.Unknown,
            AndroidHostCommandEffectProofOutcome.Cancelled,
            -> error("incompatible native fence proof escaped validation")
        }
        if (!isFingerprint(fence.fingerprint())) {
            fail("native runtime fence fingerprint is not canonical")
        }
    }

    private fun requireWitness(value: String?, field: String) {
        if (value == null || value.length !in 1..256 || value.any { !it.isWitnessCharacter() }) {
            fail("$field is invalid")
        }
    }

    private fun isFingerprint(value: String): Boolean =
        isPrefixedLowerHex(value, "sha256:", 64)

    private fun isPrefixedLowerHex(value: String, prefix: String, digits: Int): Boolean =
        value.length == prefix.length + digits &&
            value.startsWith(prefix) &&
            isLowerHex(value, prefix.length, value.length)

    private fun isExactLowerHex(value: String, digits: Int): Boolean =
        value.length == digits && isLowerHex(value, 0, value.length)

    private fun isLowerHex(value: String, start: Int, end: Int): Boolean {
        if (start < 0 || end < start || end > value.length) return false
        for (index in start until end) {
            val character = value[index]
            if (character !in '0'..'9' && character !in 'a'..'f') return false
        }
        return true
    }

    private fun parseCanonicalPositiveLong(value: String, start: Int, end: Int): Long? {
        if (start < 0 || end <= start || end > value.length || value[start] == '0') return null
        var parsed = 0L
        for (index in start until end) {
            val character = value[index]
            if (character !in '0'..'9') return null
            val digit = character - '0'
            if (parsed > (Long.MAX_VALUE - digit) / 10L) return null
            parsed = parsed * 10L + digit
        }
        return parsed
    }

    private fun Char.isOwnerCharacter(): Boolean =
        this in 'A'..'Z' || this in 'a'..'z' || this in '0'..'9' ||
            this == '.' || this == '_' || this == ':' || this == '-'

    private fun Char.isWitnessCharacter(): Boolean =
        isOwnerCharacter() || this == '/'

    private fun requireDetail(value: String?, field: String): String {
        if (
            value == null ||
            value.isBlank() ||
            value != value.trim() ||
            value.length > 512 ||
            value.any(Char::isISOControl)
        ) {
            fail("$field is invalid")
        }
        return value
    }

    private fun requirePositiveTime(value: Long, field: String) {
        if (value <= 0) fail("$field must be positive")
    }

    private fun <Value : Any> requireNotNullField(value: Value?, field: String): Value =
        value ?: fail("$field is required")

    private fun requireNull(value: Any?, field: String) {
        if (value != null) fail("$field must be absent")
    }

    private fun nextTime(previous: Long, now: Long): Long = max(now, increment(previous, "effect time"))

    private fun increment(value: Long, field: String): Long {
        if (value == Long.MAX_VALUE) fail("$field overflow")
        return value + 1
    }

    private fun fail(message: String): Nothing = throw AndroidHostCommandEffectPolicyException(message)

    private const val ZERO_NONCE = "00000000000000000000000000000000"
    private val CLAIM_FINGERPRINTS = AndroidHostClaimFingerprintMemo(capacity = 512)
    private val CLAIM_DIGEST = object : ThreadLocal<MessageDigest>() {
        override fun initialValue(): MessageDigest = MessageDigest.getInstance("SHA-256")
    }
    private val RETRYABLE_PROOF_OUTCOMES = setOf(
        AndroidHostCommandEffectProofOutcome.NotApplied,
        AndroidHostCommandEffectProofOutcome.RuntimeLost,
    )
    private val RUNTIME_LOSS_EFFECTS = setOf(
        AndroidHostCommandEffectKind.StartNativeTunnel,
        AndroidHostCommandEffectKind.ReloadNativeTunnel,
        AndroidHostCommandEffectKind.RollbackNativeTunnel,
    )
    private val PREPARATION_EFFECTS = setOf(
        AndroidHostCommandEffectKind.PrepareStartArtifact,
        AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
    )
    private val NATIVE_EFFECTS = setOf(
        AndroidHostCommandEffectKind.StartNativeTunnel,
        AndroidHostCommandEffectKind.ReloadNativeTunnel,
        AndroidHostCommandEffectKind.RollbackNativeTunnel,
        AndroidHostCommandEffectKind.StopNativeTunnel,
        AndroidHostCommandEffectKind.CleanupSupersededTunnel,
    )
    private val NATIVE_APPLY_EFFECTS = setOf(
        AndroidHostCommandEffectKind.StartNativeTunnel,
        AndroidHostCommandEffectKind.ReloadNativeTunnel,
        AndroidHostCommandEffectKind.RollbackNativeTunnel,
    )
    private val NATIVE_FENCED_PROOF_OUTCOMES = setOf(
        AndroidHostCommandEffectProofOutcome.Succeeded,
        AndroidHostCommandEffectProofOutcome.FailedTerminal,
        AndroidHostCommandEffectProofOutcome.NotApplied,
        AndroidHostCommandEffectProofOutcome.RuntimeLost,
    )
}

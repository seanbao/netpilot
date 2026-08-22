package app.netpilot.android

/** Why the side-effect boundary is being observed during one bounded reconciliation pass. */
internal enum class AndroidPlatformOutboxObservationReason {
    ExpiredClaim,
    ResolveUnknown,
    SupersededProcessClaim,
}

/**
 * Complete, storage-neutral observation request.
 *
 * The observer receives the exact immutable Authority snapshot and retained effect. It must query
 * the effect-kind-specific external boundary and return a claim-bound proof; it must never infer an
 * outcome from lease expiry, process liveness, error text, or the Host projection alone.
 */
internal data class AndroidPlatformOutboxObservationRequest(
    val authority: AndroidPlatformStateAuthority,
    val effect: AndroidHostCommandEffect,
    val reason: AndroidPlatformOutboxObservationReason,
    val nowUnixMs: Long,
    val supersedingProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch? = null,
)

internal fun interface AndroidPlatformOutboxSideEffectObservationPort {
    fun observe(request: AndroidPlatformOutboxObservationRequest): AndroidHostCommandEffectProof
}

/** Projection request after the reconciler has already applied the exact aggregate expiry policy. */
internal data class AndroidPlatformOutboxExpiredClaimProjectionRequest(
    val current: AndroidPlatformStateAuthority,
    val hostCandidate: AndroidHostDurableCasCandidate,
    val proof: AndroidHostCommandEffectProof,
    val nowUnixMs: Long,
    val preparation: AndroidPlatformOutboxAuthoritativePreparation =
        AndroidPlatformOutboxAuthoritativePreparation.None,
)

/** Full-Authority resolution request after the proof has passed the pure effect policy. */
internal data class AndroidPlatformOutboxResolutionRequest(
    val current: AndroidPlatformStateAuthority,
    val effect: AndroidHostCommandEffect,
    val proof: AndroidHostCommandEffectProof,
    val expectedEffect: AndroidHostCommandEffect,
    val nowUnixMs: Long,
    val supersedingProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch? = null,
    val preparation: AndroidPlatformOutboxAuthoritativePreparation =
        AndroidPlatformOutboxAuthoritativePreparation.None,
)

/** Storage-dependent resolver inputs frozen before entering the Repository transition owner. */
internal data class AndroidPlatformOutboxAuthoritativePreparationRequest(
    val current: AndroidPlatformStateAuthority,
    val effect: AndroidHostCommandEffect,
    val proof: AndroidHostCommandEffectProof,
    val reason: AndroidPlatformOutboxObservationReason,
    val nowUnixMs: Long,
    val supersedingProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch? = null,
)

internal sealed interface AndroidPlatformOutboxAuthoritativePreparation {
    data object None : AndroidPlatformOutboxAuthoritativePreparation

    /**
     * Exact Authority dependencies and immutable artifact configs prepared outside the actor.
     * Unrelated Authority domains may advance, but these dependencies must still match before a
     * pure resolver is allowed to consume [configByContent].
     */
    data class Prepared(
        val logicalID: String,
        val command: AndroidHostCommandRecord?,
        val effectHistory: List<AndroidHostCommandEffect>,
        val artifactLifecycle: AndroidTunnelArtifactLifecycleState,
        val tunnelSession: AndroidTunnelSession?,
        val configByContent: Map<AndroidTunnelArtifactContentIdentity, String>,
    ) : AndroidPlatformOutboxAuthoritativePreparation
}

/**
 * Effect-kind-specific Authority policy boundary.
 *
 * Native and permission effects can require coordinated command, lifecycle-owner, session, and
 * artifact transitions that cannot be guessed by a generic scanner. Implementations must compose
 * the existing aggregate and Authority transition policies. [prepare] may freeze immutable
 * storage inputs before the actor; projection and resolution methods perform no I/O and never
 * commit.
 */
internal interface AndroidPlatformOutboxAuthoritativeResolver {
    /** May read immutable artifact bytes; the reconciler always invokes it outside the actor. */
    fun prepare(
        request: AndroidPlatformOutboxAuthoritativePreparationRequest,
    ): AndroidPlatformOutboxAuthoritativePreparation =
        AndroidPlatformOutboxAuthoritativePreparation.None

    fun projectExpiredClaim(
        request: AndroidPlatformOutboxExpiredClaimProjectionRequest,
    ): AndroidPlatformStateAuthority

    fun resolveUnknown(
        request: AndroidPlatformOutboxResolutionRequest,
    ): AndroidPlatformStateAuthorityTransition

    fun resolveSupersededProcessClaim(
        request: AndroidPlatformOutboxResolutionRequest,
    ): AndroidPlatformStateAuthorityTransition = error(
        "superseded-process authoritative resolution is not configured",
    )
}

/**
 * Pure process-boundary policy for an otherwise active Claimed effect.
 *
 * Returning an epoch does not release the claim. It only authorizes an immediate authoritative
 * observation. The eventual Host CAS must still consume an exact native-runtime fence whose
 * current process epoch equals this value and whose receipt key binds the former lease owner.
 */
internal fun interface AndroidPlatformOutboxClaimSupersessionPolicy {
    fun supersedingProcessEpoch(
        effect: AndroidHostCommandEffect,
    ): AndroidPlatformNativeRuntimeProcessEpoch?
}

internal object AndroidPlatformNoOutboxClaimSupersessionPolicy :
    AndroidPlatformOutboxClaimSupersessionPolicy {
    override fun supersedingProcessEpoch(
        effect: AndroidHostCommandEffect,
    ): AndroidPlatformNativeRuntimeProcessEpoch? = null
}

internal class AndroidPlatformNativeRuntimeProcessClaimSupersessionPolicy(
    private val currentProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
) : AndroidPlatformOutboxClaimSupersessionPolicy {
    override fun supersedingProcessEpoch(
        effect: AndroidHostCommandEffect,
    ): AndroidPlatformNativeRuntimeProcessEpoch? {
        if (
            effect.state != AndroidHostCommandEffectState.Claimed ||
            effect.kind !in NATIVE_EFFECT_KINDS
        ) {
            return null
        }
        val claimEpoch = runCatching {
            AndroidPlatformNativeRuntimeProcessEpoch.fromLeaseOwner(
                effect.leaseOwner ?: return null,
            )
        }.getOrNull() ?: return null
        return currentProcessEpoch.takeIf { it != claimEpoch }
    }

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

/** A Ready ticket is published only after its complete Authority transaction is durable. */
internal fun interface AndroidPlatformOutboxReconciliationPostCommitScheduler {
    fun schedule(ticket: AndroidPlatformStatePostCommitWorkTicket)
}

internal enum class AndroidPlatformOutboxReconciliationDisposition {
    ExpiredToUnknown,
    StillUnknown,
    ResolvedReady,
    ResolvedRuntimeLost,
    ResolvedSucceeded,
    ResolvedFailedTerminal,
    ActiveClaimSkipped,
    AlreadyConverged,
    ObservationRejected,
    AuthorityProjectionRejected,
    ResolverRejected,
    CasConflictRebased,
    CasConflictExhausted,
    PersistenceUncertain,
    PostCommitScheduleFailed,
    PostCommitLifecycleFailed,
}

internal data class AndroidPlatformOutboxReconciliationEvent(
    val effectID: String,
    val kind: AndroidHostCommandEffectKind,
    val disposition: AndroidPlatformOutboxReconciliationDisposition,
    val detail: String? = null,
)

internal data class AndroidPlatformOutboxReconciliationReport(
    val initialHostStateVersion: AndroidHostStateVersion,
    val finalHostStateVersion: AndroidHostStateVersion,
    val authoritySnapshotCount: Int,
    val eligibleEffectCount: Int,
    val truncatedEffectCount: Int,
    val activeClaimCount: Int,
    val earliestActiveClaimLeaseUntilUnixMs: Long?,
    val events: List<AndroidPlatformOutboxReconciliationEvent>,
    val aborted: Boolean,
)

internal data class AndroidPlatformOutboxReconcilerLimits(
    val maxEffectsPerPass: Int = 64,
    val maxCasRebasesPerEffect: Int = 2,
) {
    init {
        require(maxEffectsPerPass in 1..1_024) {
            "outbox reconciliation pass bound must be between 1 and 1024"
        }
        require(maxCasRebasesPerEffect in 0..8) {
            "outbox reconciliation CAS rebase bound must be between 0 and 8"
        }
    }
}

/**
 * Bounded reconciler for expired Claimed and retained Unknown durable effects.
 *
 * One pass starts from one complete Repository snapshot, freezes a stable target order, and visits
 * each selected identity at most once. An expired claim is always committed as Unknown before any
 * positive or negative resolution is considered. CAS conflicts may refresh the complete Authority
 * only within the configured per-effect bound. A still-Unknown observation is report-only.
 */
internal class AndroidPlatformDurableOutboxReconciler(
    private val repository: AndroidPlatformStateRepository,
    private val observer: AndroidPlatformOutboxSideEffectObservationPort,
    private val resolver: AndroidPlatformOutboxAuthoritativeResolver,
    private val postCommitScheduler: AndroidPlatformOutboxReconciliationPostCommitScheduler,
    private val postCommitLifecycleScan: () -> Boolean = { false },
    private val claimSupersessionPolicy: AndroidPlatformOutboxClaimSupersessionPolicy =
        AndroidPlatformNoOutboxClaimSupersessionPolicy,
    private val limits: AndroidPlatformOutboxReconcilerLimits =
        AndroidPlatformOutboxReconcilerLimits(),
) {
    fun reconcileOnce(nowUnixMs: Long): AndroidPlatformOutboxReconciliationReport {
        require(nowUnixMs > 0) { "outbox reconciliation time must be positive" }
        var current = repository.snapshotAuthority()
        val initialVersion = current.hostStateVersion
        var snapshotCount = 1
        val initialEffects = stableEffects(current)
        val activeClaimCount = initialEffects.count { effect ->
            effect.state == AndroidHostCommandEffectState.Claimed &&
                nowUnixMs < requireNotNull(effect.leaseUntilUnixMs) &&
                supersedingProcessEpoch(effect, nowUnixMs) == null
        }
        val earliestActiveClaimLeaseUntilUnixMs = initialEffects.asSequence()
            .filter { effect ->
                effect.state == AndroidHostCommandEffectState.Claimed &&
                    nowUnixMs < requireNotNull(effect.leaseUntilUnixMs) &&
                    supersedingProcessEpoch(effect, nowUnixMs) == null
            }
            .map { effect -> requireNotNull(effect.leaseUntilUnixMs) }
            .minOrNull()
        val eligible = initialEffects.filter { effect ->
            effect.state == AndroidHostCommandEffectState.Unknown ||
                (effect.state == AndroidHostCommandEffectState.Claimed &&
                    (nowUnixMs >= requireNotNull(effect.leaseUntilUnixMs) ||
                        supersedingProcessEpoch(effect, nowUnixMs) != null))
        }
        val targets = eligible.take(limits.maxEffectsPerPass).map(::target)
        val events = mutableListOf<AndroidPlatformOutboxReconciliationEvent>()
        var aborted = false

        targetLoop@ for (target in targets) {
            var rebases = 0
            while (true) {
                val effect = locate(current, target)
                if (effect == null) {
                    events += target.event(
                        AndroidPlatformOutboxReconciliationDisposition.AlreadyConverged,
                    )
                    break
                }
                val resolutionRoute: ResolutionRoute = when (effect.state) {
                    AndroidHostCommandEffectState.Claimed -> {
                        val leaseUntil = requireNotNull(effect.leaseUntilUnixMs)
                        if (nowUnixMs < leaseUntil) {
                            val supersedingEpoch = supersedingProcessEpoch(effect, nowUnixMs)
                            if (supersedingEpoch == null) {
                                events += target.event(
                                    AndroidPlatformOutboxReconciliationDisposition.ActiveClaimSkipped,
                                )
                                break
                            }
                            ResolutionRoute.SupersededProcessClaim(supersedingEpoch)
                        } else {
                            val proof = observe(
                                current = current,
                                effect = effect,
                                reason = AndroidPlatformOutboxObservationReason.ExpiredClaim,
                                nowUnixMs = nowUnixMs,
                                target = target,
                                events = events,
                            ) ?: break
                            try {
                                AndroidHostCommandEffectPolicy.expireClaimToUnknown(
                                    effect = effect,
                                    proof = proof,
                                    nowUnixMs = nowUnixMs,
                                )
                            } catch (failure: RuntimeException) {
                                events += target.event(
                                    AndroidPlatformOutboxReconciliationDisposition.ObservationRejected,
                                    failure.message,
                                )
                                break
                            }
                            val preparation = prepareAuthorityInputs(
                                current = current,
                                effect = effect,
                                proof = proof,
                                reason = AndroidPlatformOutboxObservationReason.ExpiredClaim,
                                nowUnixMs = nowUnixMs,
                                target = target,
                                events = events,
                                rejection = AndroidPlatformOutboxReconciliationDisposition
                                    .AuthorityProjectionRejected,
                            ) ?: break
                            when (
                                val applied = applyExpiredClaimTransition(
                                    target = target,
                                    observedEffect = effect,
                                    proof = proof,
                                    preparation = preparation,
                                    nowUnixMs = nowUnixMs,
                                )
                            ) {
                                is TransitionAttempt.Applied -> {
                                    current = applied.result.authority
                                    if (!applied.result.committed) {
                                        events += target.event(
                                            AndroidPlatformOutboxReconciliationDisposition
                                                .CasConflictRebased,
                                            "expired-claim Authority changed after observation",
                                        )
                                        if (rebases >= limits.maxCasRebasesPerEffect) {
                                            events += target.event(
                                                AndroidPlatformOutboxReconciliationDisposition
                                                    .CasConflictExhausted,
                                            )
                                            aborted = true
                                            break@targetLoop
                                        }
                                        rebases += 1
                                        snapshotCount += 1
                                        continue
                                    }
                                    check(applied.result.postCommitWork == null) {
                                        "expired claim transition published unexpected post-commit work"
                                    }
                                    events += target.event(
                                        AndroidPlatformOutboxReconciliationDisposition.ExpiredToUnknown,
                                    )
                                    // The next loop iteration re-reads the durable Unknown row. A
                                    // positive proof can never bypass this separate Store CAS.
                                    continue
                                }
                                is TransitionAttempt.Rejected -> {
                                    events += target.event(applied.disposition, applied.detail)
                                    break
                                }
                                is TransitionAttempt.Conflict -> {
                                    events += target.event(
                                        AndroidPlatformOutboxReconciliationDisposition.CasConflictRebased,
                                        applied.failure.message,
                                    )
                                    if (rebases >= limits.maxCasRebasesPerEffect) {
                                        events += target.event(
                                            AndroidPlatformOutboxReconciliationDisposition.CasConflictExhausted,
                                        )
                                        aborted = true
                                        break@targetLoop
                                    }
                                    rebases += 1
                                    try {
                                        current = repository.snapshotAuthority()
                                        snapshotCount += 1
                                    } catch (failure: RuntimeException) {
                                        events += target.event(
                                            AndroidPlatformOutboxReconciliationDisposition.PersistenceUncertain,
                                            failure.message,
                                        )
                                        aborted = true
                                        break@targetLoop
                                    }
                                    continue
                                }
                                is TransitionAttempt.PersistenceFailure -> {
                                    events += target.event(
                                        AndroidPlatformOutboxReconciliationDisposition.PersistenceUncertain,
                                        applied.failure.message,
                                    )
                                    aborted = true
                                    break@targetLoop
                                }
                            }
                            error("expired claim commit escaped its terminal branch")
                        }
                    }
                    AndroidHostCommandEffectState.Unknown -> ResolutionRoute.Unknown
                    AndroidHostCommandEffectState.Ready,
                    AndroidHostCommandEffectState.Succeeded,
                    AndroidHostCommandEffectState.FailedTerminal,
                    AndroidHostCommandEffectState.Cancelled,
                    -> {
                        events += target.event(
                            AndroidPlatformOutboxReconciliationDisposition.AlreadyConverged,
                        )
                        break
                    }
                }
                val prepared = prepareResolutionObservation(
                    current = current,
                    effect = effect,
                    route = resolutionRoute,
                    nowUnixMs = nowUnixMs,
                    target = target,
                    events = events,
                ) ?: break
                when (
                    val applied = applyResolutionTransition(
                        target = target,
                        observedEffect = effect,
                        route = resolutionRoute,
                        prepared = prepared,
                        nowUnixMs = nowUnixMs,
                    )
                ) {
                    is TransitionAttempt.Applied -> {
                        current = applied.result.authority
                        if (!applied.result.committed) {
                            events += target.event(
                                AndroidPlatformOutboxReconciliationDisposition.CasConflictRebased,
                                "resolution Authority changed after observation",
                            )
                            if (rebases >= limits.maxCasRebasesPerEffect) {
                                events += target.event(
                                    AndroidPlatformOutboxReconciliationDisposition
                                        .CasConflictExhausted,
                                )
                                aborted = true
                                break@targetLoop
                            }
                            rebases += 1
                            snapshotCount += 1
                            continue
                        }
                        events += target.event(disposition(prepared.proof.outcome))
                        var ticket = postCommitTicket(
                            committed = current,
                            target = target,
                            proof = prepared.proof,
                            transitionTicket = applied.result.postCommitWork,
                        )
                        // A Reserved Stop is the durable user winner. Promote
                        // it before releasing a retryable Start/Reload wake;
                        // otherwise the recovered Ready effect can race back
                        // into native dispatch before Stop cancels it.
                        try {
                            if (postCommitLifecycleScan()) {
                                current = repository.snapshotAuthority()
                                snapshotCount += 1
                                ticket = ticket?.let { readyTicketAfterLifecycle(current, it) }
                            }
                        } catch (failure: RuntimeException) {
                            events += target.event(
                                AndroidPlatformOutboxReconciliationDisposition
                                    .PostCommitLifecycleFailed,
                                failure.message,
                            )
                            aborted = true
                            break@targetLoop
                        }
                        if (ticket != null) {
                            try {
                                postCommitScheduler.schedule(ticket)
                            } catch (failure: RuntimeException) {
                                events += target.event(
                                    AndroidPlatformOutboxReconciliationDisposition.PostCommitScheduleFailed,
                                    failure.message,
                                )
                            }
                        }
                        break
                    }
                    is TransitionAttempt.Rejected -> {
                        events += target.event(applied.disposition, applied.detail)
                        break
                    }
                    is TransitionAttempt.Conflict -> {
                        events += target.event(
                            AndroidPlatformOutboxReconciliationDisposition.CasConflictRebased,
                            applied.failure.message,
                        )
                        if (rebases >= limits.maxCasRebasesPerEffect) {
                            events += target.event(
                                AndroidPlatformOutboxReconciliationDisposition.CasConflictExhausted,
                            )
                            aborted = true
                            break@targetLoop
                        }
                        rebases += 1
                        try {
                            current = repository.snapshotAuthority()
                            snapshotCount += 1
                        } catch (failure: RuntimeException) {
                            events += target.event(
                                AndroidPlatformOutboxReconciliationDisposition.PersistenceUncertain,
                                failure.message,
                            )
                            aborted = true
                            break@targetLoop
                        }
                    }
                    is TransitionAttempt.PersistenceFailure -> {
                        events += target.event(
                            AndroidPlatformOutboxReconciliationDisposition.PersistenceUncertain,
                            applied.failure.message,
                        )
                        aborted = true
                        break@targetLoop
                    }
                }
            }
        }

        return AndroidPlatformOutboxReconciliationReport(
            initialHostStateVersion = initialVersion,
            finalHostStateVersion = current.hostStateVersion,
            authoritySnapshotCount = snapshotCount,
            eligibleEffectCount = eligible.size,
            truncatedEffectCount = (eligible.size - targets.size).coerceAtLeast(0),
            activeClaimCount = activeClaimCount,
            earliestActiveClaimLeaseUntilUnixMs = earliestActiveClaimLeaseUntilUnixMs,
            events = events.toList(),
            aborted = aborted,
        )
    }

    private fun prepareResolutionObservation(
        current: AndroidPlatformStateAuthority,
        effect: AndroidHostCommandEffect,
        route: ResolutionRoute,
        nowUnixMs: Long,
        target: Target,
        events: MutableList<AndroidPlatformOutboxReconciliationEvent>,
    ): PreparedResolution? {
        val supersedingEpoch = when (route) {
            ResolutionRoute.Unknown -> null
            is ResolutionRoute.SupersededProcessClaim -> route.currentProcessEpoch
        }
        val reason = when (route) {
            ResolutionRoute.Unknown -> AndroidPlatformOutboxObservationReason.ResolveUnknown
            is ResolutionRoute.SupersededProcessClaim ->
                AndroidPlatformOutboxObservationReason.SupersededProcessClaim
        }
        val proof = observe(
            current = current,
            effect = effect,
            reason = reason,
            nowUnixMs = nowUnixMs,
            target = target,
            events = events,
            supersedingProcessEpoch = supersedingEpoch,
        ) ?: return null
        if (proof.outcome == AndroidHostCommandEffectProofOutcome.Unknown) {
            try {
                when (route) {
                    ResolutionRoute.Unknown ->
                        AndroidHostCommandEffectPolicy.validateStillUnknownObservation(
                            effect = effect,
                            proof = proof,
                            nowUnixMs = nowUnixMs,
                        )
                    is ResolutionRoute.SupersededProcessClaim ->
                        AndroidHostCommandEffectPolicy
                            .validateSupersededProcessStillUnknownObservation(
                                effect = effect,
                                proof = proof,
                                currentProcessEpoch = route.currentProcessEpoch,
                                nowUnixMs = nowUnixMs,
                            )
                }
            } catch (failure: RuntimeException) {
                events += target.event(
                    AndroidPlatformOutboxReconciliationDisposition.ObservationRejected,
                    failure.message,
                )
                return null
            }
            events += target.event(AndroidPlatformOutboxReconciliationDisposition.StillUnknown)
            return null
        }
        val supported = when (route) {
            ResolutionRoute.Unknown -> proof.outcome in RESOLVING_OUTCOMES
            is ResolutionRoute.SupersededProcessClaim ->
                proof.outcome in SUPERSEDED_PROCESS_RESOLVING_OUTCOMES
        }
        if (!supported) {
            events += target.event(
                AndroidPlatformOutboxReconciliationDisposition.ObservationRejected,
                "retained effect observation returned an unsupported outcome",
            )
            return null
        }
        try {
            validateResolutionEffect(effect, route, proof, nowUnixMs)
        } catch (failure: RuntimeException) {
            events += target.event(
                AndroidPlatformOutboxReconciliationDisposition.ObservationRejected,
                failure.message,
            )
            return null
        }
        val preparation = prepareAuthorityInputs(
            current = current,
            effect = effect,
            proof = proof,
            reason = reason,
            nowUnixMs = nowUnixMs,
            supersedingProcessEpoch = supersedingEpoch,
            target = target,
            events = events,
            rejection = AndroidPlatformOutboxReconciliationDisposition.ResolverRejected,
        ) ?: return null
        return PreparedResolution(
            proof = proof,
            preparation = preparation,
        )
    }

    private fun prepareAuthorityInputs(
        current: AndroidPlatformStateAuthority,
        effect: AndroidHostCommandEffect,
        proof: AndroidHostCommandEffectProof,
        reason: AndroidPlatformOutboxObservationReason,
        nowUnixMs: Long,
        target: Target,
        events: MutableList<AndroidPlatformOutboxReconciliationEvent>,
        rejection: AndroidPlatformOutboxReconciliationDisposition,
        supersedingProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch? = null,
    ): AndroidPlatformOutboxAuthoritativePreparation? {
        return try {
            resolver.prepare(
                AndroidPlatformOutboxAuthoritativePreparationRequest(
                    current = current,
                    effect = effect,
                    proof = proof,
                    reason = reason,
                    nowUnixMs = nowUnixMs,
                    supersedingProcessEpoch = supersedingProcessEpoch,
                ),
            )
        } catch (failure: RuntimeException) {
            events += target.event(rejection, failure.message)
            null
        }
    }

    private fun applyExpiredClaimTransition(
        target: Target,
        observedEffect: AndroidHostCommandEffect,
        proof: AndroidHostCommandEffectProof,
        preparation: AndroidPlatformOutboxAuthoritativePreparation,
        nowUnixMs: Long,
    ): TransitionAttempt {
        return applyTransition { current ->
            val ownerEffect = locate(current, target)
            if (
                ownerEffect != observedEffect ||
                !preparationMatches(current, target, preparation)
            ) {
                AndroidPlatformStateAuthorityTransition.Replay(current)
            } else {
                val candidate = try {
                    AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
                        aggregate = current.host,
                        effectID = ownerEffect.effectID,
                        proof = proof,
                        nowUnixMs = nowUnixMs,
                    )
                } catch (failure: RuntimeException) {
                    throw TransitionRejectedException(
                        AndroidPlatformOutboxReconciliationDisposition.ObservationRejected,
                        failure,
                    )
                }
                val transaction = try {
                    expiredClaimTransaction(
                        current = current,
                        candidate = candidate,
                        proof = proof,
                        preparation = preparation,
                        nowUnixMs = nowUnixMs,
                    )
                } catch (failure: RuntimeException) {
                    throw TransitionRejectedException(
                        AndroidPlatformOutboxReconciliationDisposition.AuthorityProjectionRejected,
                        failure,
                    )
                }
                AndroidPlatformStateAuthorityTransition.Commit(
                    transaction = transaction,
                    postCommitWork = null,
                )
            }
        }
    }

    private fun applyResolutionTransition(
        target: Target,
        observedEffect: AndroidHostCommandEffect,
        route: ResolutionRoute,
        prepared: PreparedResolution,
        nowUnixMs: Long,
    ): TransitionAttempt {
        return applyTransition { current ->
            val ownerEffect = locate(current, target)
            if (
                ownerEffect != observedEffect ||
                !preparationMatches(current, target, prepared.preparation)
            ) {
                AndroidPlatformStateAuthorityTransition.Replay(current)
            } else {
                val validated = try {
                    validateResolutionEffect(ownerEffect, route, prepared.proof, nowUnixMs)
                } catch (failure: RuntimeException) {
                    throw TransitionRejectedException(
                        AndroidPlatformOutboxReconciliationDisposition.ObservationRejected,
                        failure,
                    )
                }
                val supersedingEpoch = (route as? ResolutionRoute.SupersededProcessClaim)
                    ?.currentProcessEpoch
                val request = AndroidPlatformOutboxResolutionRequest(
                    current = current,
                    effect = ownerEffect,
                    proof = prepared.proof,
                    expectedEffect = validated,
                    nowUnixMs = nowUnixMs,
                    supersedingProcessEpoch = supersedingEpoch,
                    preparation = prepared.preparation,
                )
                try {
                    val transition = when (route) {
                        ResolutionRoute.Unknown -> resolver.resolveUnknown(request)
                        is ResolutionRoute.SupersededProcessClaim ->
                            resolver.resolveSupersededProcessClaim(request)
                    }
                    requireResolutionTransition(
                        current = current,
                        target = target,
                        expectedEffect = validated,
                        proof = prepared.proof,
                        transition = transition,
                    )
                    bindNativeRuntimeFence(
                        transition as AndroidPlatformStateAuthorityTransition.Commit,
                        prepared.proof,
                    )
                } catch (failure: RuntimeException) {
                    throw TransitionRejectedException(
                        AndroidPlatformOutboxReconciliationDisposition.ResolverRejected,
                        failure,
                    )
                }
            }
        }
    }

    private fun validateResolutionEffect(
        effect: AndroidHostCommandEffect,
        route: ResolutionRoute,
        proof: AndroidHostCommandEffectProof,
        nowUnixMs: Long,
    ): AndroidHostCommandEffect = when (route) {
        ResolutionRoute.Unknown -> AndroidHostCommandEffectPolicy.resolveUnknown(
            effect = effect,
            proof = proof,
            nowUnixMs = nowUnixMs,
        )
        is ResolutionRoute.SupersededProcessClaim ->
            AndroidHostCommandEffectPolicy.resolveSupersededProcessClaim(
                effect = effect,
                proof = proof,
                currentProcessEpoch = route.currentProcessEpoch,
                nowUnixMs = nowUnixMs,
            )
    }.effect

    private fun preparationMatches(
        current: AndroidPlatformStateAuthority,
        target: Target,
        preparation: AndroidPlatformOutboxAuthoritativePreparation,
    ): Boolean = when (preparation) {
        AndroidPlatformOutboxAuthoritativePreparation.None -> true
        is AndroidPlatformOutboxAuthoritativePreparation.Prepared ->
            preparation.logicalID == target.logicalID &&
                current.host.commands[target.logicalID] == preparation.command &&
                current.host.effectHistories[target.logicalID].orEmpty() ==
                preparation.effectHistory &&
                current.host.artifactLifecycle == preparation.artifactLifecycle &&
                current.tunnelSession == preparation.tunnelSession
    }

    private fun applyTransition(
        planner: (AndroidPlatformStateAuthority) -> AndroidPlatformStateAuthorityTransition,
    ): TransitionAttempt {
        return try {
            TransitionAttempt.Applied(repository.applyAuthorityTransition(planner))
        } catch (failure: TransitionRejectedException) {
            TransitionAttempt.Rejected(failure.disposition, failure.cause?.message)
        } catch (failure: AndroidPlatformStateConflictException) {
            TransitionAttempt.Conflict(failure)
        } catch (failure: AndroidPlatformStateStoreWriteUncertainException) {
            TransitionAttempt.PersistenceFailure(failure)
        } catch (failure: AndroidPlatformStateStoreException) {
            TransitionAttempt.PersistenceFailure(failure)
        } catch (failure: RuntimeException) {
            TransitionAttempt.PersistenceFailure(failure)
        }
    }

    private fun observe(
        current: AndroidPlatformStateAuthority,
        effect: AndroidHostCommandEffect,
        reason: AndroidPlatformOutboxObservationReason,
        nowUnixMs: Long,
        target: Target,
        events: MutableList<AndroidPlatformOutboxReconciliationEvent>,
        supersedingProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch? = null,
    ): AndroidHostCommandEffectProof? = try {
        observer.observe(
            AndroidPlatformOutboxObservationRequest(
                authority = current,
                effect = effect,
                reason = reason,
                nowUnixMs = nowUnixMs,
                supersedingProcessEpoch = supersedingProcessEpoch,
            ),
        )
    } catch (failure: RuntimeException) {
        events += target.event(
            AndroidPlatformOutboxReconciliationDisposition.ObservationRejected,
            failure.message,
        )
        null
    }

    private fun supersedingProcessEpoch(
        effect: AndroidHostCommandEffect,
        nowUnixMs: Long,
    ): AndroidPlatformNativeRuntimeProcessEpoch? {
        if (
            effect.state != AndroidHostCommandEffectState.Claimed ||
            nowUnixMs >= requireNotNull(effect.leaseUntilUnixMs)
        ) {
            return null
        }
        return claimSupersessionPolicy.supersedingProcessEpoch(effect)?.also { currentEpoch ->
            check(effect.kind in NATIVE_EFFECT_KINDS) {
                "claim supersession policy selected a non-native effect"
            }
            val claimEpoch = AndroidPlatformNativeRuntimeProcessEpoch.fromLeaseOwner(
                requireNotNull(effect.leaseOwner),
            )
            check(claimEpoch != currentEpoch) {
                "claim supersession policy selected the active claim process epoch"
            }
        }
    }

    private fun expiredClaimTransaction(
        current: AndroidPlatformStateAuthority,
        candidate: AndroidHostDurableCasCandidate,
        proof: AndroidHostCommandEffectProof,
        preparation: AndroidPlatformOutboxAuthoritativePreparation,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityCommit {
        check(candidate.changed) { "expired claim projection unexpectedly replayed" }
        check(candidate.expectedVersion == current.hostStateVersion) {
            "expired claim candidate lost its HostStateVersion fence"
        }
        check(
            candidate.expectedArtifactFence ==
                AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle),
        ) { "expired claim candidate lost its artifact-owner fence" }
        val projected = resolver.projectExpiredClaim(
            AndroidPlatformOutboxExpiredClaimProjectionRequest(
                current = current,
                hostCandidate = candidate,
                proof = proof,
                nowUnixMs = nowUnixMs,
                preparation = preparation,
            ),
        )
        check(projected.host == candidate.next) {
            "expired claim projection does not contain the exact Host aggregate candidate"
        }
        check(
            projected.preferences == current.preferences &&
                projected.permissionRequests == current.permissionRequests &&
                projected.corruptTunnelSnapshot == current.corruptTunnelSnapshot &&
                projected.dedupeFloorUnixMs == current.dedupeFloorUnixMs,
        ) { "expired claim projection mutated an unowned Authority domain" }
        return AndroidPlatformStateAuthorityCommit(
            expectedHostStateVersion = current.hostStateVersion,
            expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                current.host.artifactLifecycle,
            ),
            authority = projected,
            artifactWrites = emptyList(),
        )
    }

    private fun requireResolutionTransition(
        current: AndroidPlatformStateAuthority,
        target: Target,
        expectedEffect: AndroidHostCommandEffect,
        proof: AndroidHostCommandEffectProof,
        transition: AndroidPlatformStateAuthorityTransition,
    ) {
        val committed = transition as? AndroidPlatformStateAuthorityTransition.Commit
            ?: error("authoritative reconciliation must produce a new complete Authority commit")
        val transaction = committed.transaction
        check(transaction.expectedHostStateVersion == current.hostStateVersion) {
            "authoritative resolution lost its HostStateVersion fence"
        }
        check(
            transaction.expectedArtifactFence ==
                AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle),
        ) { "authoritative resolution lost its artifact-owner fence" }
        val resolved = locate(transaction.authority, target)
            ?: error("authoritative resolution removed or rebound the target effect")
        check(resolved == expectedEffect) {
            "authoritative resolution does not contain the exact policy-validated effect"
        }
        if (proof.outcome in READY_RESOLUTION_OUTCOMES) {
            check(resolved.state == AndroidHostCommandEffectState.Ready) {
                "retryable reconciliation did not return the target effect to Ready"
            }
            committed.postCommitWork?.let { ticket ->
                check(
                    ticket.commandRef == resolved.commandRef &&
                        ticket.effectID == resolved.effectID &&
                        ticket.kind == resolved.kind,
                ) { "retryable reconciliation wake does not name the exact Ready effect" }
            }
        }
    }

    private fun postCommitTicket(
        committed: AndroidPlatformStateAuthority,
        target: Target,
        proof: AndroidHostCommandEffectProof,
        transitionTicket: AndroidPlatformStatePostCommitWorkTicket?,
    ): AndroidPlatformStatePostCommitWorkTicket? {
        if (proof.outcome !in READY_RESOLUTION_OUTCOMES) {
            return transitionTicket
        }
        val effect = locate(committed, target)
            ?: error("committed retryable reconciliation lost its Ready effect")
        check(effect.state == AndroidHostCommandEffectState.Ready) {
            "committed retryable reconciliation is not Ready"
        }
        return transitionTicket ?: AndroidPlatformStatePostCommitWorkTicket(
            committedHostStateVersion = committed.hostStateVersion,
            commandRef = effect.commandRef,
            effectID = effect.effectID,
            kind = effect.kind,
        )
    }

    /** Rebinds a wake only while its exact Ready effect survived lifecycle promotion. */
    private fun readyTicketAfterLifecycle(
        authority: AndroidPlatformStateAuthority,
        ticket: AndroidPlatformStatePostCommitWorkTicket,
    ): AndroidPlatformStatePostCommitWorkTicket? {
        val effect = authority.host.effectHistories[ticket.commandRef.logicalID]
            .orEmpty()
            .singleOrNull { row -> row.effectID == ticket.effectID }
            ?: return null
        if (
            effect.commandRef != ticket.commandRef ||
            effect.kind != ticket.kind ||
            effect.state != AndroidHostCommandEffectState.Ready
        ) {
            return null
        }
        return ticket.copy(committedHostStateVersion = authority.hostStateVersion)
    }

    /**
     * Keeps effect-kind policies pure while carrying a native observation fence to the Store.
     * The commit constructor verifies that the retained proof fingerprint names this exact fence;
     * SQLite then compares it with the native ledger in the same transaction as HostVersion CAS.
     */
    private fun bindNativeRuntimeFence(
        transition: AndroidPlatformStateAuthorityTransition.Commit,
        proof: AndroidHostCommandEffectProof,
    ): AndroidPlatformStateAuthorityTransition.Commit {
        val fence = proof.nativeRuntimeFence ?: return transition
        check(
            transition.transaction.nativeRuntimeFence == null ||
                transition.transaction.nativeRuntimeFence == fence,
        ) { "authoritative resolution rebound a different native runtime fence" }
        return transition.copy(
            transaction = transition.transaction.copy(nativeRuntimeFence = fence),
        )
    }

    private fun stableEffects(
        authority: AndroidPlatformStateAuthority,
    ): List<AndroidHostCommandEffect> = authority.host.effectHistories
        .toSortedMap()
        .values
        .flatten()
        .sortedWith(
            compareBy<AndroidHostCommandEffect>(
                AndroidHostCommandEffect::createdUnixMs,
                { it.commandRef.createdUnixMs },
                { it.commandRef.logicalID },
                AndroidHostCommandEffect::ordinal,
                AndroidHostCommandEffect::effectID,
            ),
        )

    private fun locate(
        authority: AndroidPlatformStateAuthority,
        target: Target,
    ): AndroidHostCommandEffect? {
        val exact = authority.host.effectHistories[target.logicalID]
            .orEmpty()
            .singleOrNull { it.effectID == target.effectID }
            ?: return null
        return exact.takeIf { effect ->
            effect.ordinal == target.ordinal &&
                effect.commandRef == target.commandRef &&
                effect.kind == target.kind
        }
    }

    private fun target(effect: AndroidHostCommandEffect) = Target(
        logicalID = effect.commandRef.logicalID,
        effectID = effect.effectID,
        ordinal = effect.ordinal,
        commandRef = effect.commandRef,
        kind = effect.kind,
    )

    private fun disposition(
        outcome: AndroidHostCommandEffectProofOutcome,
    ): AndroidPlatformOutboxReconciliationDisposition = when (outcome) {
        AndroidHostCommandEffectProofOutcome.NotApplied ->
            AndroidPlatformOutboxReconciliationDisposition.ResolvedReady
        AndroidHostCommandEffectProofOutcome.RuntimeLost ->
            AndroidPlatformOutboxReconciliationDisposition.ResolvedRuntimeLost
        AndroidHostCommandEffectProofOutcome.Succeeded ->
            AndroidPlatformOutboxReconciliationDisposition.ResolvedSucceeded
        AndroidHostCommandEffectProofOutcome.FailedTerminal ->
            AndroidPlatformOutboxReconciliationDisposition.ResolvedFailedTerminal
        AndroidHostCommandEffectProofOutcome.Unknown,
        AndroidHostCommandEffectProofOutcome.Cancelled,
        -> error("unsupported Unknown reconciliation outcome")
    }

    private data class Target(
        val logicalID: String,
        val effectID: String,
        val ordinal: Long,
        val commandRef: AndroidHostCommandRef,
        val kind: AndroidHostCommandEffectKind,
    ) {
        fun event(
            disposition: AndroidPlatformOutboxReconciliationDisposition,
            detail: String? = null,
        ) = AndroidPlatformOutboxReconciliationEvent(
            effectID = effectID,
            kind = kind,
            disposition = disposition,
            detail = detail,
        )
    }

    private sealed interface ResolutionRoute {
        data object Unknown : ResolutionRoute

        data class SupersededProcessClaim(
            val currentProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
        ) : ResolutionRoute
    }

    private data class PreparedResolution(
        val proof: AndroidHostCommandEffectProof,
        val preparation: AndroidPlatformOutboxAuthoritativePreparation,
    )

    private sealed interface TransitionAttempt {
        data class Applied(
            val result: AndroidPlatformStateAppliedAuthorityTransition,
        ) : TransitionAttempt

        data class Rejected(
            val disposition: AndroidPlatformOutboxReconciliationDisposition,
            val detail: String?,
        ) : TransitionAttempt

        data class Conflict(
            val failure: AndroidPlatformStateConflictException,
        ) : TransitionAttempt

        data class PersistenceFailure(
            val failure: RuntimeException,
        ) : TransitionAttempt
    }

    private class TransitionRejectedException(
        val disposition: AndroidPlatformOutboxReconciliationDisposition,
        cause: RuntimeException,
    ) : RuntimeException(cause)

    private companion object {
        val RESOLVING_OUTCOMES = setOf(
            AndroidHostCommandEffectProofOutcome.Succeeded,
            AndroidHostCommandEffectProofOutcome.FailedTerminal,
            AndroidHostCommandEffectProofOutcome.NotApplied,
            AndroidHostCommandEffectProofOutcome.RuntimeLost,
        )
        val READY_RESOLUTION_OUTCOMES = setOf(
            AndroidHostCommandEffectProofOutcome.NotApplied,
            AndroidHostCommandEffectProofOutcome.RuntimeLost,
        )
        val SUPERSEDED_PROCESS_RESOLVING_OUTCOMES = setOf(
            AndroidHostCommandEffectProofOutcome.Succeeded,
            AndroidHostCommandEffectProofOutcome.RuntimeLost,
        )
        val NATIVE_EFFECT_KINDS = setOf(
            AndroidHostCommandEffectKind.StartNativeTunnel,
            AndroidHostCommandEffectKind.ReloadNativeTunnel,
            AndroidHostCommandEffectKind.RollbackNativeTunnel,
            AndroidHostCommandEffectKind.StopNativeTunnel,
            AndroidHostCommandEffectKind.CleanupSupersededTunnel,
        )
    }
}

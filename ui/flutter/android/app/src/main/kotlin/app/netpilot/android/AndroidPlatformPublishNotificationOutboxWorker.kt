package app.netpilot.android

/** Immutable durable context released to the platform notification adapter. */
internal data class AndroidPlatformPublishNotificationRequest(
    val operation: AndroidHostCommandOperation,
    val effectID: String,
    val claimFingerprint: String,
    val preferencesGeneration: Long,
    val hostStateVersion: AndroidHostStateVersion,
    val content: AndroidPlatformNotificationContent,
    val contentHash: String,
    val stopTarget: AndroidVpnNotificationStopTarget?,
    val languageTag: String,
    val tunnelPhase: AndroidTunnelSessionPhase?,
    val profileID: String?,
    val recoveryRequired: Boolean,
    val corrupt: Boolean,
) {
    init {
        require((content is AndroidPlatformNotificationContent.Active) == (stopTarget != null)) {
            "active notification content and Stop target must be present together"
        }
    }
}

internal sealed interface AndroidPlatformPublishNotificationOutcome {
    data class Succeeded(
        val externalWitnessID: String,
    ) : AndroidPlatformPublishNotificationOutcome

    /** The adapter proves that this exact invocation never crossed its external boundary. */
    data class RetryableRejectedBeforeDispatch(
        val externalWitnessID: String,
        val detail: String,
    ) : AndroidPlatformPublishNotificationOutcome

    data class FailedTerminal(
        val externalWitnessID: String,
        val detail: String,
    ) : AndroidPlatformPublishNotificationOutcome

    data class OutcomeUncertain(
        val detail: String,
    ) : AndroidPlatformPublishNotificationOutcome
}

internal fun interface AndroidPlatformPublishNotificationPort {
    fun publish(
        request: AndroidPlatformPublishNotificationRequest,
    ): AndroidPlatformPublishNotificationOutcome
}

internal fun interface AndroidPlatformPublishNotificationPostCommitScheduler {
    fun schedule(ticket: AndroidPlatformStatePostCommitWorkTicket)
}

/**
 * Delayed retry boundary for an exact proved-not-dispatched notification attempt.
 * Implementations must not execute synchronously or submit before [notBeforeUnixMs].
 */
internal fun interface AndroidPlatformNotificationRetryScheduler {
    fun schedule(
        ticket: AndroidPlatformStatePostCommitWorkTicket,
        notBeforeUnixMs: Long,
        rejectedAttempt: Long,
    )
}

internal fun interface AndroidPlatformPublishNotificationTimeSource {
    fun nowUnixMs(): Long
}

internal sealed interface AndroidPlatformPublishNotificationWorkerResult {
    data class Committed(
        val authority: AndroidPlatformStateAuthority,
    ) : AndroidPlatformPublishNotificationWorkerResult

    data class TerminalRejected(
        val authority: AndroidPlatformStateAuthority,
    ) : AndroidPlatformPublishNotificationWorkerResult

    data class RetryableRejected(
        val authority: AndroidPlatformStateAuthority,
        val detail: String,
        val replayed: Boolean,
        val scheduledDelayedRetry: Boolean,
    ) : AndroidPlatformPublishNotificationWorkerResult

    data class Replayed(
        val authority: AndroidPlatformStateAuthority,
        val rewokeReadySuccessor: Boolean,
    ) : AndroidPlatformPublishNotificationWorkerResult
}

internal open class AndroidPlatformPublishNotificationOutboxException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

/** Publication may have happened; only durable reconciliation may authorize another invocation. */
internal class AndroidPlatformPublishNotificationOutcomeUncertainException(
    message: String,
    cause: Throwable? = null,
) : AndroidPlatformPublishNotificationOutboxException(message, cause)

/**
 * Executes one exact durable `PublishNotification` claim through a platform-only port.
 *
 * The worker never receives Android framework objects. It re-reads and validates the complete
 * Authority immediately before publication and again before committing a claim-bound proof.
 * Success or terminal rejection settles the effect and command in one full-Authority CAS. A
 * pre-dispatch rejection records a `NotApplied` proof, returns the same effect to Ready, and emits
 * only a bounded delayed retry wake. Exceptions and uncertain outcomes retain the exact active
 * claim for lease expiry/reconciliation; this invocation emits no retry wake or invented result.
 */
internal class AndroidPlatformPublishNotificationOutboxWorker(
    private val repository: AndroidPlatformStateRepository,
    private val notification: AndroidPlatformPublishNotificationPort,
    private val scheduler: AndroidPlatformPublishNotificationPostCommitScheduler,
    private val retryScheduler: AndroidPlatformNotificationRetryScheduler,
    private val timeSource: AndroidPlatformPublishNotificationTimeSource,
) {
    @Synchronized
    fun execute(
        claim: AndroidHostCommandEffectClaim,
    ): AndroidPlatformPublishNotificationWorkerResult {
        if (claim.kind != AndroidHostCommandEffectKind.PublishNotification) {
            fail("notification outbox input is not a PublishNotification claim")
        }
        val clock = InvocationClock(timeSource)
        val initial = locate(repository.snapshotAuthority(), claim)
        if (initial.effect.state != AndroidHostCommandEffectState.Claimed) {
            return replayCommittedStage(initial, claim, clock)
        }
        requireExactClaimedContext(initial, claim, clock.now())

        // Last durable fence before the adapter may publish anything externally.
        val beforePublish = locate(repository.snapshotAuthority(), claim)
        requireExactClaimedContext(beforePublish, claim, clock.now())
        val request = AndroidPlatformNotificationReceiptPolicy.request(
            authority = beforePublish.authority,
            claim = claim,
        )
        val outcome = try {
            notification.publish(request)
        } catch (failure: Throwable) {
            throw retainedUncertain(
                claim = claim,
                clock = clock,
                message = "notification publication outcome is uncertain",
                primary = failure,
            )
        }

        return when (outcome) {
            is AndroidPlatformPublishNotificationOutcome.RetryableRejectedBeforeDispatch ->
                releaseNotApplied(claim, outcome, clock)
            is AndroidPlatformPublishNotificationOutcome.OutcomeUncertain -> throw retainedUncertain(
                claim = claim,
                clock = clock,
                message = canonicalDetail(
                    outcome.detail,
                    "notification publication needs reconciliation",
                ),
            )
            is AndroidPlatformPublishNotificationOutcome.Succeeded,
            is AndroidPlatformPublishNotificationOutcome.FailedTerminal,
            -> settlePublishedOutcome(claim, outcome, clock)
        }
    }

    private fun releaseNotApplied(
        claim: AndroidHostCommandEffectClaim,
        outcome: AndroidPlatformPublishNotificationOutcome.RetryableRejectedBeforeDispatch,
        clock: InvocationClock,
    ): AndroidPlatformPublishNotificationWorkerResult.RetryableRejected {
        val witness = requireWitness(outcome.externalWitnessID)
        val detail = canonicalDetail(outcome.detail, "notification publication was not dispatched")
        val observedUnixMs = clock.now()
        val proof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                claim,
                AndroidHostCommandEffectProofOutcome.NotApplied,
            ),
            claim = claim,
            outcome = AndroidHostCommandEffectProofOutcome.NotApplied,
            observedUnixMs = observedUnixMs,
            externalWitnessID = witness,
        )
        return commitNotAppliedRelease(claim, proof, detail, clock)
    }

    private fun settlePublishedOutcome(
        claim: AndroidHostCommandEffectClaim,
        outcome: AndroidPlatformPublishNotificationOutcome,
        clock: InvocationClock,
    ): AndroidPlatformPublishNotificationWorkerResult {
        val proofOutcome = when (outcome) {
            is AndroidPlatformPublishNotificationOutcome.Succeeded ->
                AndroidHostCommandEffectProofOutcome.Succeeded
            is AndroidPlatformPublishNotificationOutcome.FailedTerminal ->
                AndroidHostCommandEffectProofOutcome.FailedTerminal
            else -> fail("non-terminal notification outcome reached terminal settlement")
        }
        val witness = try {
            requireWitness(
                when (outcome) {
                    is AndroidPlatformPublishNotificationOutcome.Succeeded ->
                        outcome.externalWitnessID
                    is AndroidPlatformPublishNotificationOutcome.FailedTerminal ->
                        outcome.externalWitnessID
                },
            )
        } catch (failure: Throwable) {
            throw AndroidPlatformPublishNotificationOutcomeUncertainException(
                "notification adapter returned an invalid durable witness",
                failure,
            )
        }
        val detail = (outcome as? AndroidPlatformPublishNotificationOutcome.FailedTerminal)
            ?.detail
            ?.let { canonicalDetail(it, "notification publication failed") }
        val completedUnixMs = try {
            clock.now()
        } catch (failure: Throwable) {
            throw AndroidPlatformPublishNotificationOutcomeUncertainException(
                "notification result lost its monotonic completion time",
                failure,
            )
        }
        val proof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(claim, proofOutcome),
            claim = claim,
            outcome = proofOutcome,
            observedUnixMs = completedUnixMs,
            externalWitnessID = witness,
            detail = detail,
        )
        val error = detail?.let {
            AndroidHostCommandError(
                code = AndroidHostCommandErrorCode.Unavailable,
                message = it,
                retryable = false,
            )
        }
        val applied = try {
            repository.applyAuthorityTransition { current ->
                val located = locate(current, claim)
                requireExactClaimedContext(located, claim, completedUnixMs)
                val candidate = try {
                    AndroidHostDurableAggregatePolicy.settleAndComplete(
                        aggregate = current.host,
                        effectID = claim.effectID,
                        proof = proof,
                        expectedCommand = located.command,
                        resultJSON = RESULT_JSON.takeIf { error == null },
                        error = error,
                        nowUnixMs = completedUnixMs,
                    )
                } catch (failure: Throwable) {
                    throw AndroidPlatformPublishNotificationOutcomeUncertainException(
                        "notification result could not produce a complete Authority transition",
                        failure,
                    )
                }
                hostCandidateTransition(current, candidate)
            }
        } catch (failure: Throwable) {
            return reconcilePublishedCommit(claim, failure)
        }
        if (!applied.committed || applied.postCommitWork != null) {
            throw AndroidPlatformPublishNotificationOutcomeUncertainException(
                "notification settlement owner returned an invalid durable result",
            )
        }
        val committed = applied.authority
        val rewoke = wakeReadySuccessor(committed, claim)
        return if (error == null) {
            if (rewoke) {
                AndroidPlatformPublishNotificationWorkerResult.Replayed(committed, true)
            } else {
                AndroidPlatformPublishNotificationWorkerResult.Committed(committed)
            }
        } else {
            AndroidPlatformPublishNotificationWorkerResult.TerminalRejected(committed)
        }
    }

    private fun reconcilePublishedCommit(
        claim: AndroidHostCommandEffectClaim,
        primary: Throwable,
    ): AndroidPlatformPublishNotificationWorkerResult {
        val durable = try {
            locate(repository.snapshotAuthority(), claim)
        } catch (reloadFailure: Throwable) {
            if (reloadFailure !== primary) primary.addSuppressed(reloadFailure)
            throw AndroidPlatformPublishNotificationOutcomeUncertainException(
                "notification result could not reconcile its Authority commit",
                primary,
            )
        }
        try {
            requireSettledReplayShape(durable, claim)
        } catch (notReplay: Throwable) {
            if (notReplay !== primary) primary.addSuppressed(notReplay)
            throw AndroidPlatformPublishNotificationOutcomeUncertainException(
                "notification result lost its complete Authority CAS",
                primary,
            )
        }
        return replaySettledStage(durable, claim)
    }

    private fun commitNotAppliedRelease(
        claim: AndroidHostCommandEffectClaim,
        proof: AndroidHostCommandEffectProof,
        detail: String,
        clock: InvocationClock,
    ): AndroidPlatformPublishNotificationWorkerResult.RetryableRejected {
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
                    val candidate = try {
                        AndroidHostDurableAggregatePolicy.releaseClaimNotApplied(
                            aggregate = current.host,
                            effectID = claim.effectID,
                            proof = proof,
                            nowUnixMs = nowUnixMs,
                        )
                    } catch (failure: Throwable) {
                        throw AndroidPlatformPublishNotificationOutboxException(
                            "notification pre-dispatch rejection could not release its exact claim",
                            failure,
                        )
                    }
                    hostCandidateTransition(current, candidate)
                }
            } catch (conflict: AndroidPlatformStateConflictException) {
                conflicts += 1
                if (conflicts < MAX_NOT_APPLIED_CAS_ATTEMPTS) continue
                throw AndroidPlatformPublishNotificationOutboxException(
                    "notification NotApplied proof repeatedly lost its Authority CAS",
                    conflict,
                )
            } catch (failure: AndroidPlatformPublishNotificationOutboxException) {
                throw failure
            } catch (failure: Throwable) {
                val durable = runCatching { locate(repository.snapshotAuthority(), claim) }
                    .getOrElse { reloadFailure ->
                        if (reloadFailure !== failure) failure.addSuppressed(reloadFailure)
                        throw AndroidPlatformPublishNotificationOutboxException(
                            "notification claim release could not be reconciled",
                            failure,
                        )
                    }
                if (!AndroidHostCommandEffectPolicy.isExactNotAppliedRelease(durable.effect, claim)) {
                    throw AndroidPlatformPublishNotificationOutboxException(
                        "notification claim release lost its complete Authority CAS",
                        failure,
                    )
                }
                val scheduled = scheduleReleasedRetry(durable.authority, claim, nowUnixMs)
                return AndroidPlatformPublishNotificationWorkerResult.RetryableRejected(
                    authority = durable.authority,
                    detail = detail,
                    replayed = false,
                    scheduledDelayedRetry = scheduled,
                )
            }
            val released = locate(applied.authority, claim)
            if (!AndroidHostCommandEffectPolicy.isExactNotAppliedRelease(released.effect, claim)) {
                fail("notification claim release owner returned a stale Authority")
            }
            val scheduled = scheduleReleasedRetry(applied.authority, claim, nowUnixMs)
            return AndroidPlatformPublishNotificationWorkerResult.RetryableRejected(
                authority = applied.authority,
                detail = if (applied.committed) detail else NOT_APPLIED_REPLAY_DETAIL,
                replayed = !applied.committed,
                scheduledDelayedRetry = scheduled,
            )
        }
    }

    private fun hostCandidateTransition(
        current: AndroidPlatformStateAuthority,
        candidate: AndroidHostDurableCasCandidate,
    ): AndroidPlatformStateAuthorityTransition.Commit {
        if (
            !candidate.changed ||
            candidate.expectedVersion != current.host.version ||
            candidate.expectedArtifactFence !=
            AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle)
        ) {
            fail("notification Host candidate lost its exact Authority fence")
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

    private fun replayCommittedStage(
        located: Located,
        claim: AndroidHostCommandEffectClaim,
        clock: InvocationClock,
    ): AndroidPlatformPublishNotificationWorkerResult {
        if (AndroidHostCommandEffectPolicy.isExactNotAppliedRelease(located.effect, claim)) {
            val rewoke = scheduleReleasedRetry(located.authority, claim, clock.now())
            return AndroidPlatformPublishNotificationWorkerResult.RetryableRejected(
                authority = located.authority,
                detail = NOT_APPLIED_REPLAY_DETAIL,
                replayed = true,
                scheduledDelayedRetry = rewoke,
            )
        }
        requireSettledReplayShape(located, claim)
        return replaySettledStage(located, claim)
    }

    private fun replaySettledStage(
        located: Located,
        claim: AndroidHostCommandEffectClaim,
    ): AndroidPlatformPublishNotificationWorkerResult {
        if (located.effect.state == AndroidHostCommandEffectState.FailedTerminal) {
            return AndroidPlatformPublishNotificationWorkerResult.TerminalRejected(
                located.authority,
            )
        }
        val rewoke = wakeReadySuccessor(located.authority, claim)
        return AndroidPlatformPublishNotificationWorkerResult.Replayed(
            authority = located.authority,
            rewokeReadySuccessor = rewoke,
        )
    }

    private fun requireSettledReplayShape(
        located: Located,
        claim: AndroidHostCommandEffectClaim,
    ) {
        val effect = located.effect
        if (!effect.isExactSettlement(claim)) {
            fail("notification claim is neither executable nor an exact durable replay")
        }
        when (effect.state) {
            AndroidHostCommandEffectState.Succeeded -> {
                val successor = located.readySuccessor()
                val terminal = located.command.state == AndroidHostCommandState.Committed &&
                    located.command.phase == AndroidHostCommandPhase.Settled
                if (terminal == (successor != null)) {
                    fail("successful notification replay has neither one terminal command nor one successor")
                }
            }
            AndroidHostCommandEffectState.FailedTerminal -> if (
                located.command.state != AndroidHostCommandState.RejectedTerminal ||
                located.command.phase != AndroidHostCommandPhase.Settled ||
                located.readySuccessor() != null
            ) {
                fail("terminal notification replay did not reject its exact command")
            }
            else -> fail("notification replay effect is not durably settled")
        }
    }

    private fun scheduleReleasedRetry(
        authorityHint: AndroidPlatformStateAuthority,
        claim: AndroidHostCommandEffectClaim,
        nowUnixMs: Long,
    ): Boolean {
        val hinted = locate(authorityHint, claim)
        if (!AndroidHostCommandEffectPolicy.isExactNotAppliedRelease(hinted.effect, claim)) {
            fail("notification retry wake lost its NotApplied proof")
        }
        val durable = locate(repository.snapshotAuthority(), claim)
        if (!AndroidHostCommandEffectPolicy.isExactNotAppliedRelease(durable.effect, claim)) {
            fail("notification retry wake is stale")
        }
        retryScheduler.schedule(
            durable.effect.ticket(durable.authority.host.version),
            retryNotBefore(nowUnixMs, claim.attempt),
            claim.attempt,
        )
        return true
    }

    private fun retryNotBefore(nowUnixMs: Long, attempt: Long): Long {
        if (nowUnixMs <= 0 || attempt <= 0) fail("notification retry delay input is invalid")
        val shift = (attempt - 1).coerceAtMost(MAX_RETRY_BACKOFF_SHIFT.toLong()).toInt()
        val delay = (BASE_RETRY_BACKOFF_MS shl shift).coerceAtMost(MAX_RETRY_BACKOFF_MS)
        if (nowUnixMs > Long.MAX_VALUE - delay) fail("notification retry delay overflows")
        return nowUnixMs + delay
    }

    private fun wakeReadySuccessor(
        authorityHint: AndroidPlatformStateAuthority,
        claim: AndroidHostCommandEffectClaim,
    ): Boolean {
        val hinted = locate(authorityHint, claim)
        val hintedSuccessor = hinted.readySuccessor() ?: return false
        val durable = locate(repository.snapshotAuthority(), claim)
        if (!durable.effect.isExactSettlement(claim)) {
            fail("notification successor wake lost its predecessor proof")
        }
        val successor = durable.readySuccessor()
            ?.takeIf { it.effectID == hintedSuccessor.effectID }
            ?: fail("notification successor wake is stale")
        scheduler.schedule(successor.ticket(durable.authority.host.version))
        return true
    }

    private fun retainedUncertain(
        claim: AndroidHostCommandEffectClaim,
        clock: InvocationClock,
        message: String,
        primary: Throwable? = null,
    ): AndroidPlatformPublishNotificationOutcomeUncertainException {
        val failure = AndroidPlatformPublishNotificationOutcomeUncertainException(message, primary)
        try {
            val durable = locate(repository.snapshotAuthority(), claim)
            requireExactClaimedContext(durable, claim, clock.now())
        } catch (retentionFailure: Throwable) {
            if (retentionFailure !== primary) failure.addSuppressed(retentionFailure)
        }
        return failure
    }

    private fun requireExactClaimedContext(
        located: Located,
        claim: AndroidHostCommandEffectClaim,
        nowUnixMs: Long,
    ) {
        if (
            !located.effect.matchesClaim(claim) ||
            claim.kind != AndroidHostCommandEffectKind.PublishNotification ||
            located.command.ref.operation != AndroidHostCommandOperation.UpdateUiPreferences ||
            located.command.state != AndroidHostCommandState.Running ||
            located.command.phase != AndroidHostCommandPhase.Dispatched ||
            nowUnixMs < located.effect.updatedUnixMs ||
            nowUnixMs >= claim.leaseUntilUnixMs
        ) {
            fail("notification claim is stale, expired, or not its exact durable owner")
        }
    }

    private fun locate(
        authority: AndroidPlatformStateAuthority,
        claim: AndroidHostCommandEffectClaim,
    ): Located {
        val command = authority.host.commands[claim.commandRef.logicalID]
            ?.takeIf { it.ref == claim.commandRef }
            ?: fail("notification claim command is absent or stale")
        if (command.ref.operation != AndroidHostCommandOperation.UpdateUiPreferences) {
            fail("PublishNotification is only defined for UpdateUiPreferences")
        }
        val history = authority.host.effectHistories[claim.commandRef.logicalID]
            ?: fail("notification claim history is absent")
        val index = history.indexOfFirst { it.effectID == claim.effectID }
        if (index < 0) fail("notification claimed effect is absent")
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
    ): Boolean {
        val outcome = when (state) {
            AndroidHostCommandEffectState.Succeeded -> AndroidHostCommandEffectProofOutcome.Succeeded
            AndroidHostCommandEffectState.FailedTerminal ->
                AndroidHostCommandEffectProofOutcome.FailedTerminal
            else -> return false
        }
        return matchesClaimBase(claim) &&
            lastProof?.outcome == outcome &&
            lastProof.proofID == AndroidPlatformHostCommandIdentityPolicy.proofID(claim, outcome)
    }

    private fun Located.readySuccessor(): AndroidHostCommandEffect? {
        val successor = history.getOrNull(index + 1) ?: return null
        if (
            successor.ordinal != effect.ordinal + 1 ||
            successor.commandRef != command.ref ||
            successor.state != AndroidHostCommandEffectState.Ready
        ) {
            fail("notification durable successor identity is invalid")
        }
        return successor
    }

    private fun AndroidHostCommandEffect.ticket(
        version: AndroidHostStateVersion,
    ): AndroidPlatformStatePostCommitWorkTicket = AndroidPlatformStatePostCommitWorkTicket(
        committedHostStateVersion = version,
        commandRef = commandRef,
        effectID = effectID,
        kind = kind,
    )

    private fun requireWitness(value: String): String = value.takeIf(WITNESS_PATTERN::matches)
        ?: fail("notification durable witness is invalid")

    private fun canonicalDetail(value: String, fallback: String): String =
        AndroidRuntimeApplyOutcome.sanitizeError(value).ifBlank { fallback }

    private fun fail(message: String): Nothing =
        throw AndroidPlatformPublishNotificationOutboxException(message)

    private data class Located(
        val authority: AndroidPlatformStateAuthority,
        val command: AndroidHostCommandRecord,
        val history: List<AndroidHostCommandEffect>,
        val index: Int,
        val effect: AndroidHostCommandEffect,
    )

    private class InvocationClock(
        private val source: AndroidPlatformPublishNotificationTimeSource,
    ) {
        private var lastUnixMs = 0L

        fun now(): Long {
            val observed = source.nowUnixMs()
            if (observed <= 0 || observed < lastUnixMs) {
                throw AndroidPlatformPublishNotificationOutboxException(
                    "notification worker time source is non-positive or regressed",
                )
            }
            lastUnixMs = observed
            return observed
        }
    }

    private companion object {
        const val RESULT_JSON = "{}"
        const val NOT_APPLIED_REPLAY_DETAIL =
            "notification publication was previously not dispatched"
        const val MAX_NOT_APPLIED_CAS_ATTEMPTS = 4
        const val BASE_RETRY_BACKOFF_MS = 250L
        const val MAX_RETRY_BACKOFF_MS = 30_000L
        const val MAX_RETRY_BACKOFF_SHIFT = 16
        val WITNESS_PATTERN = Regex("[A-Za-z0-9._:/-]{1,256}")
    }
}

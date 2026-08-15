package app.netpilot.android

internal sealed interface AndroidPlatformOutboxClaimResult {
    data class Claimed(
        val authority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
    ) : AndroidPlatformOutboxClaimResult

    data class NotClaimable(
        val authority: AndroidPlatformStateAuthority,
        val state: AndroidHostCommandEffectState,
    ) : AndroidPlatformOutboxClaimResult
}

internal class AndroidPlatformOutboxClaimException(message: String) : IllegalStateException(message)

/** Re-reads a wake hint and durably claims its exact Ready row before any external work is released. */
internal class AndroidPlatformOutboxClaimCoordinator(
    private val repository: AndroidPlatformStateRepository,
) {
    fun claim(
        ticket: AndroidPlatformStatePostCommitWorkTicket,
        leaseOwner: String,
        leaseUntilUnixMs: Long,
        nowUnixMs: Long,
    ): AndroidPlatformOutboxClaimResult {
        return applyClaim(
            ticket = ticket,
            leaseOwner = leaseOwner,
            leaseUntilUnixMs = leaseUntilUnixMs,
            nowUnixMs = nowUnixMs,
            expectedClaimAttempt = null,
        )
    }

    /** Claims only if the actor produces the exact attempt already bound to native recovery. */
    fun claimAfterRecoveryWake(
        ticket: AndroidPlatformStatePostCommitWorkTicket,
        leaseOwner: String,
        leaseUntilUnixMs: Long,
        nowUnixMs: Long,
        recoveryWakeAttempt: Long,
    ): AndroidPlatformOutboxClaimResult {
        require(recoveryWakeAttempt > 0) { "native recovery wake attempt must be positive" }
        return applyClaim(
            ticket = ticket,
            leaseOwner = leaseOwner,
            leaseUntilUnixMs = leaseUntilUnixMs,
            nowUnixMs = nowUnixMs,
            expectedClaimAttempt = recoveryWakeAttempt,
        )
    }

    private fun applyClaim(
        ticket: AndroidPlatformStatePostCommitWorkTicket,
        leaseOwner: String,
        leaseUntilUnixMs: Long,
        nowUnixMs: Long,
        expectedClaimAttempt: Long?,
    ): AndroidPlatformOutboxClaimResult {
        val applied = repository.applyAuthorityTransition { current ->
            planClaim(
                current = current,
                ticket = ticket,
                leaseOwner = leaseOwner,
                leaseUntilUnixMs = leaseUntilUnixMs,
                nowUnixMs = nowUnixMs,
                expectedClaimAttempt = expectedClaimAttempt,
            )
        }
        val effect = locate(applied.authority, ticket)
        if (!applied.committed) {
            return AndroidPlatformOutboxClaimResult.NotClaimable(applied.authority, effect.state)
        }
        return AndroidPlatformOutboxClaimResult.Claimed(
            authority = applied.authority,
            claim = effect.exactClaim(
                expectedLeaseOwner = leaseOwner,
                expectedLeaseUntilUnixMs = leaseUntilUnixMs,
                expectedAttempt = expectedClaimAttempt,
            ),
        )
    }

    /** Pure claim planning; external work receives a capability only after the returned CAS. */
    private fun planClaim(
        current: AndroidPlatformStateAuthority,
        ticket: AndroidPlatformStatePostCommitWorkTicket,
        leaseOwner: String,
        leaseUntilUnixMs: Long,
        nowUnixMs: Long,
        expectedClaimAttempt: Long?,
    ): AndroidPlatformStateAuthorityTransition {
        val effect = locate(current, ticket)
        if (effect.state != AndroidHostCommandEffectState.Ready) {
            return AndroidPlatformStateAuthorityTransition.Replay(current)
        }

        val candidate = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = current.host,
            effectID = effect.effectID,
            leaseOwner = leaseOwner,
            leaseUntilUnixMs = leaseUntilUnixMs,
            nowUnixMs = nowUnixMs,
        )
        val claim = candidate.claim
        if (!candidate.changed || claim == null) {
            fail("Ready outbox claim did not produce a changed capability")
        }
        if (expectedClaimAttempt != null && claim.attempt != expectedClaimAttempt) {
            throw AndroidPlatformStateConflictException(
                "Ready outbox attempt advanced after its native recovery wake was armed",
                current.host.version,
            )
        }
        val authority = current.copy(
            host = candidate.next,
            dedupeFloorUnixMs = candidate.next.dedupeFloorUnixMs,
        )
        return AndroidPlatformStateAuthorityTransition.Commit(
            transaction = AndroidPlatformStateAuthorityCommit(
                expectedHostStateVersion = candidate.expectedVersion,
                expectedArtifactFence = candidate.expectedArtifactFence,
                authority = authority,
            ),
            postCommitWork = null,
        )
    }

    private fun locate(
        current: AndroidPlatformStateAuthority,
        ticket: AndroidPlatformStatePostCommitWorkTicket,
    ): AndroidHostCommandEffect {
        if (
            current.host.version.lineage != ticket.committedHostStateVersion.lineage ||
            current.host.version.generation < ticket.committedHostStateVersion.generation
        ) {
            fail("outbox wake ticket is from another or future Host authority")
        }
        val effect = current.host.effectHistories[ticket.commandRef.logicalID]
            .orEmpty()
            .singleOrNull { it.effectID == ticket.effectID }
            ?: fail("outbox wake effect is absent from the durable authority")
        if (effect.commandRef != ticket.commandRef || effect.kind != ticket.kind) {
            fail("outbox wake ticket does not bind its durable effect")
        }
        return effect
    }

    private fun AndroidHostCommandEffect.exactClaim(
        expectedLeaseOwner: String,
        expectedLeaseUntilUnixMs: Long,
        expectedAttempt: Long?,
    ): AndroidHostCommandEffectClaim {
        if (
            state != AndroidHostCommandEffectState.Claimed ||
            leaseOwner != expectedLeaseOwner ||
            leaseUntilUnixMs != expectedLeaseUntilUnixMs ||
            attempt <= 0 ||
            (expectedAttempt != null && attempt != expectedAttempt)
        ) {
            fail("committed outbox claim does not retain its exact capability")
        }
        return AndroidHostCommandEffectClaim(
            effectID = effectID,
            ordinal = ordinal,
            commandRef = commandRef,
            kind = kind,
            attempt = attempt,
            leaseOwner = expectedLeaseOwner,
            leaseUntilUnixMs = expectedLeaseUntilUnixMs,
            targetSession = targetSession,
            desiredSession = desiredSession,
            desiredArtifact = desiredArtifact,
            appliedArtifact = appliedArtifact,
            cleanupTarget = cleanupTarget,
        )
    }

    private fun fail(message: String): Nothing = throw AndroidPlatformOutboxClaimException(message)
}

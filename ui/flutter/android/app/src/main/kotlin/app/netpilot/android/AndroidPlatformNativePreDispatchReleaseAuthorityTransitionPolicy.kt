package app.netpilot.android

internal class AndroidPlatformNativePreDispatchReleaseAuthorityTransitionException(
    message: String,
) : IllegalStateException(message)

/**
 * Full-Authority CAS for an adapter's proof that one native request was not dispatched.
 *
 * The negative proof, Ready row, artifact preparation, session projection, and retry wake are one
 * transaction. The wake ticket is only a hint; a consumer must claim the newly committed attempt
 * before invoking the adapter again.
 */
internal object AndroidPlatformNativePreDispatchReleaseAuthorityTransitionPolicy {
    fun release(
        current: AndroidPlatformStateAuthority,
        proof: AndroidHostCommandEffectProof,
        nowUnixMs: Long,
    ): AndroidPlatformStateAuthorityTransition {
        if (proof.claim.kind !in NATIVE_EFFECTS) {
            fail("pre-dispatch native release received a non-native effect")
        }
        val candidate = AndroidHostDurableAggregatePolicy.releaseClaimNotApplied(
            aggregate = current.host,
            effectID = proof.claim.effectID,
            proof = proof,
            nowUnixMs = nowUnixMs,
        )
        if (!candidate.changed) return AndroidPlatformStateAuthorityTransition.Replay(current)

        val authority = current.copy(
            host = candidate.next,
            dedupeFloorUnixMs = candidate.next.dedupeFloorUnixMs,
        )
        val transaction = AndroidPlatformStateAuthorityCommit(
            expectedHostStateVersion = candidate.expectedVersion,
            expectedArtifactFence = candidate.expectedArtifactFence,
            authority = authority,
        )
        val ticket = AndroidPlatformStatePostCommitWorkTicket(
            committedHostStateVersion = authority.host.version,
            commandRef = proof.claim.commandRef,
            effectID = proof.claim.effectID,
            kind = proof.claim.kind,
        )
        return AndroidPlatformStateAuthorityTransition.Commit(transaction, ticket)
    }

    private fun fail(message: String): Nothing =
        throw AndroidPlatformNativePreDispatchReleaseAuthorityTransitionException(message)

    private val NATIVE_EFFECTS = setOf(
        AndroidHostCommandEffectKind.StartNativeTunnel,
        AndroidHostCommandEffectKind.ReloadNativeTunnel,
        AndroidHostCommandEffectKind.RollbackNativeTunnel,
        AndroidHostCommandEffectKind.StopNativeTunnel,
        AndroidHostCommandEffectKind.CleanupSupersededTunnel,
    )
}

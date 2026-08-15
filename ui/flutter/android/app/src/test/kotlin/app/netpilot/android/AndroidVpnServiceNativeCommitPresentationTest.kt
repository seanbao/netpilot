package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Test

class AndroidVpnServiceNativeCommitPresentationTest {
    @Test
    fun `terminal Start failure never publishes a false Running state`() {
        val fixture = settledStartEffect(
            state = AndroidHostCommandEffectState.FailedTerminal,
            proofOutcome = AndroidHostCommandEffectProofOutcome.FailedTerminal,
            detail = "mihomo rejected config",
        )

        assertEquals(
            AndroidVpnServiceCommittedNativePresentation.Failed("mihomo rejected config"),
            durableNativeEffectPresentation(fixture.ticket, fixture.effect),
        )
    }

    private fun settledStartEffect(
        state: AndroidHostCommandEffectState,
        proofOutcome: AndroidHostCommandEffectProofOutcome,
        detail: String?,
    ): Fixture {
        val claim = AndroidHostCommandEffectClaim(
            effectID = EFFECT_ID,
            ordinal = 1,
            commandRef = COMMAND_REF,
            kind = AndroidHostCommandEffectKind.StartNativeTunnel,
            attempt = 1,
            leaseOwner = "service:test",
            leaseUntilUnixMs = NOW + 10_000,
            targetSession = null,
            desiredSession = DESIRED_CURSOR,
            desiredArtifact = DESIRED_ARTIFACT,
            appliedArtifact = null,
            cleanupTarget = null,
        )
        val proof = AndroidHostCommandEffectProofRecord(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(claim, proofOutcome),
            outcome = proofOutcome,
            observedUnixMs = NOW + 1,
            claimFingerprint = AndroidHostCommandEffectPolicy.claimFingerprint(claim),
            nativeRuntimeFenceFingerprint = null,
            externalWitnessID = "native:test",
            nativeOwnerObservation =
                AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied,
            permissionGranted = null,
            desiredArtifact = null,
            cleanupTarget = null,
            detail = detail,
        )
        return Fixture(
            effect = AndroidHostCommandEffect(
                effectID = claim.effectID,
                ordinal = claim.ordinal,
                commandRef = claim.commandRef,
                kind = claim.kind,
                state = state,
                attempt = claim.attempt,
                leaseOwner = claim.leaseOwner,
                leaseUntilUnixMs = claim.leaseUntilUnixMs,
                targetSession = claim.targetSession,
                desiredSession = claim.desiredSession,
                desiredArtifact = claim.desiredArtifact,
                appliedArtifact = claim.appliedArtifact,
                cleanupTarget = claim.cleanupTarget,
                createdUnixMs = NOW,
                updatedUnixMs = NOW + 1,
                terminalUnixMs = NOW + 1,
                detail = detail,
                lastProof = proof,
            ),
            ticket = AndroidPlatformNativeServiceDispatchTicketPolicy.issue(claim),
        )
    }

    private data class Fixture(
        val effect: AndroidHostCommandEffect,
        val ticket: AndroidPlatformNativeServiceDispatchTicket,
    )

    private companion object {
        const val NOW = 10_000L
        const val EFFECT_ID = "e1:44444444444444444444444444444444"
        val COMMAND_REF = AndroidHostCommandRef(
            logicalID = "m1:10000:20000:33333333333333333333333333333333",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = "sha256:${"2".repeat(64)}",
            createdUnixMs = NOW,
            expiresUnixMs = NOW + 10_000,
        )
        val DESIRED_CURSOR = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("1".repeat(64), 1),
            revision = 1,
            updatedUnixMs = NOW,
        )
        val DESIRED_ARTIFACT = AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity("8".repeat(64), 32),
            provenance = AndroidTunnelArtifactProvenance(
                sourceStateVersion = AndroidCoreStateVersion(
                    lineage = "s1:${"9".repeat(32)}",
                    generation = 1,
                ),
                smartRouting = false,
            ),
        )
    }
}

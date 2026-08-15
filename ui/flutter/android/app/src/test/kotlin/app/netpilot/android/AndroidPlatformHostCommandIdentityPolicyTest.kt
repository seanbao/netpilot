package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformHostCommandIdentityPolicyTest {
    @Test
    fun `effect identity and VPN request code are deterministic and domain bounded`() {
        val first = policy.effectID(startRef(), 1)

        assertEquals(first, policy.effectID(startRef().copy(), 1))
        assertNotEquals(first, policy.effectID(startRef(), 2))
        assertTrue(Regex("e1:[0-9a-f]{32}").matches(first))
        assertTrue(AndroidHostVpnPermissionPolicy.manages(policy.permissionRequestCode(startRef())))
        assertEquals(
            policy.permissionRequestCode(startRef()),
            policy.permissionRequestCode(startRef().copy()),
        )
        val claim = claim(first)
        val successProof = policy.proofID(claim, AndroidHostCommandEffectProofOutcome.Succeeded)
        assertTrue(Regex("p1:[0-9a-f]{32}").matches(successProof))
        assertEquals(
            successProof,
            policy.proofID(claim.copy(), AndroidHostCommandEffectProofOutcome.Succeeded),
        )
        assertNotEquals(
            successProof,
            policy.proofID(claim, AndroidHostCommandEffectProofOutcome.Unknown),
        )
    }

    @Test
    fun `first Start and stopped fence preserve exact generation continuity`() {
        val desired = policy.startDesiredCursor(startRef(), current = null, nowUnixMs = NOW)
        val stopped = policy.stoppedSuccessorCursor(startRef(), desired, NOW + 10)

        assertEquals(1L, desired.ref.generation)
        assertEquals(1L, desired.revision)
        assertEquals(NOW, desired.updatedUnixMs)
        assertEquals(2L, stopped.ref.generation)
        assertEquals(1L, stopped.revision)
        assertTrue(stopped.updatedUnixMs > desired.updatedUnixMs)
        assertNotEquals(desired.ref.token, stopped.ref.token)
    }

    @Test
    fun `replacement Start and Reload use different exact successor dimensions`() {
        val current = cursor(generation = 7, revision = 9, updated = NOW)
        val start = policy.startDesiredCursor(startRef(), current, NOW)
        val reload = policy.reloadDesiredCursor(applyRef(), current, NOW)

        assertEquals(8L, start.ref.generation)
        assertEquals(1L, start.revision)
        assertNotEquals(current.ref.token, start.ref.token)
        assertEquals(current.ref, reload.ref)
        assertEquals(10L, reload.revision)
        assertEquals(NOW + 1, reload.updatedUnixMs)
    }

    @Test
    fun `Core snapshot recovery creates a deterministic domain-separated replacement cursor`() {
        val current = cursor(generation = 7, revision = 9, updated = NOW)
        val command = snapshotRef()

        val recovered = policy.coreSnapshotRecoveryDesiredCursor(command, current, NOW)

        assertEquals(recovered, policy.coreSnapshotRecoveryDesiredCursor(command.copy(), current, NOW))
        assertEquals(8L, recovered.ref.generation)
        assertEquals(1L, recovered.revision)
        assertEquals(NOW + 1, recovered.updatedUnixMs)
        assertNotEquals(current.ref.token, recovered.ref.token)
        assertNotEquals(
            policy.stoppedSuccessorCursor(command, current, NOW).ref.token,
            recovered.ref.token,
        )
    }

    @Test
    fun `corrupt Recover creates a deterministic first or exact successor stopped cursor`() {
        val first = policy.recoverStoppedCursor(recoverRef(), null, NOW)
        val successor = policy.recoverStoppedCursor(recoverRef(), cursor(), NOW)

        assertEquals(1L, first.ref.generation)
        assertEquals(1L, first.revision)
        assertEquals(8L, successor.ref.generation)
        assertEquals(1L, successor.revision)
        assertNotEquals(cursor().ref.token, successor.ref.token)
    }

    @Test
    fun `identity policy rejects wrong operation and successor overflow`() {
        assertThrows(IllegalArgumentException::class.java) {
            policy.startDesiredCursor(applyRef(), null, NOW)
        }
        assertThrows(IllegalArgumentException::class.java) {
            policy.reloadDesiredCursor(startRef(), cursor(), NOW)
        }
        assertThrows(IllegalArgumentException::class.java) {
            policy.permissionRequestCode(applyRef())
        }
        assertThrows(IllegalArgumentException::class.java) {
            policy.recoverStoppedCursor(startRef(), null, NOW)
        }
        assertThrows(IllegalArgumentException::class.java) {
            policy.coreSnapshotRecoveryDesiredCursor(applyRef(), cursor(), NOW)
        }
        assertThrows(IllegalArgumentException::class.java) {
            policy.effectID(startRef(), 0)
        }
        assertThrows(IllegalArgumentException::class.java) {
            policy.startDesiredCursor(
                startRef(),
                cursor(generation = Long.MAX_VALUE),
                NOW,
            )
        }
        assertThrows(IllegalArgumentException::class.java) {
            policy.reloadDesiredCursor(
                applyRef(),
                cursor(revision = Long.MAX_VALUE),
                NOW,
            )
        }
    }

    private fun startRef() = ref(AndroidHostCommandOperation.StartTunnel, "1")

    private fun applyRef() = ref(AndroidHostCommandOperation.ApplyTunnelPreferences, "2")

    private fun recoverRef() = ref(AndroidHostCommandOperation.RecoverTunnelSession, "3")

    private fun snapshotRef() = ref(
        AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot,
        "4",
    )

    private fun ref(operation: AndroidHostCommandOperation, nonce: String) = AndroidHostCommandRef(
        logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${nonce.repeat(32)}",
        operation = operation,
        payloadFingerprint = "sha256:${nonce.repeat(64)}",
        createdUnixMs = NOW - 1_000,
        expiresUnixMs = NOW + 60_000,
    )

    private fun claim(effectID: String) = AndroidHostCommandEffectClaim(
        effectID = effectID,
        ordinal = 1,
        commandRef = startRef(),
        kind = AndroidHostCommandEffectKind.PrepareStartArtifact,
        attempt = 1,
        leaseOwner = "identity-test",
        leaseUntilUnixMs = NOW + 1_000,
        targetSession = null,
        desiredSession = null,
        desiredArtifact = null,
        appliedArtifact = null,
        cleanupTarget = null,
    )

    private fun cursor(
        generation: Long = 7,
        revision: Long = 9,
        updated: Long = NOW,
    ) = AndroidTunnelSessionCursor(
        AndroidTunnelSessionRef("a".repeat(64), generation),
        revision,
        updated,
    )

    private companion object {
        val policy = AndroidPlatformHostCommandIdentityPolicy
        const val NOW = 1_735_689_600_000L
    }
}

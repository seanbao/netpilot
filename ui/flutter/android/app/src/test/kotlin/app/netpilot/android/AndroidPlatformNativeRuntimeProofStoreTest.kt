package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformNativeRuntimeProofStoreTest {
    @Test
    fun `SQL row codec round trips stable and mutating runtime states`() {
        val stable = state(
            lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
            revision = 8,
            owner = owner("1"),
        )
        assertEquals(
            stable,
            AndroidPlatformNativeRuntimeSqlRowCodec.decodeState(
                AndroidPlatformNativeRuntimeSqlRowCodec.encodeState(stable),
            ),
        )

        val key = receiptKey()
        val mutating = stable.copy(
            resourceRevision = 9,
            activeReceiptKey = key,
            updatedUnixMs = 1_100,
            externalWitnessID = "runtime:dispatch",
        )
        assertEquals(
            mutating,
            AndroidPlatformNativeRuntimeSqlRowCodec.decodeState(
                AndroidPlatformNativeRuntimeSqlRowCodec.encodeState(mutating),
            ),
        )
    }

    @Test
    fun `receipt row codec preserves registration time and exact owner`() {
        val receipt = AndroidPlatformNativeRuntimeReceipt(
            key = receiptKey(),
            phase = AndroidPlatformNativeRuntimeReceiptPhase.Succeeded,
            resourceRevision = 10,
            recordedUnixMs = 1_200,
            externalWitnessID = "receipt:terminal",
            outcomeOwner = owner("2"),
        )
        val stored = AndroidPlatformNativeRuntimeSqlRowCodec.decodeReceipt(
            AndroidPlatformNativeRuntimeSqlRowCodec.encodeReceipt(
                receipt = receipt,
                registeredUnixMs = 1_050,
            ),
        )
        assertEquals(receipt, stored.receipt)
        assertEquals(1_050, stored.registeredUnixMs)
    }

    @Test
    fun `commit fence fingerprint is deterministic domain separated and witness bound`() {
        val fence = fence()
        assertEquals(fence.fingerprint(), fence.copy().fingerprint())
        assertEquals(71, fence.fingerprint().length)
        assertNotEquals(
            fence.fingerprint(),
            fence.copy(externalWitnessID = "receipt:other").fingerprint(),
        )
        assertNotEquals(
            fence.fingerprint(),
            fence.copy(resourceRevision = 12, runtimeUpdatedUnixMs = 1_300).fingerprint(),
        )
        assertNotEquals(
            fence.fingerprint(),
            fence.copy(receiptRecordedUnixMs = 1_150).fingerprint(),
        )
    }

    @Test
    fun `a superseded Start needs a stable owner-free checkpoint even with the same receipt`() {
        val currentEpoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"b".repeat(64)}")
        val checkpoint = fence().copy(processEpoch = currentEpoch)
        val receipt = AndroidPlatformNativeRuntimeReceipt(
            key = checkpoint.receiptKey,
            phase = checkpoint.receiptPhase,
            resourceRevision = 8,
            recordedUnixMs = checkpoint.receiptRecordedUnixMs,
            externalWitnessID = checkpoint.externalWitnessID,
        )
        val current = state(checkpoint.runtimeLifecycle, checkpoint.resourceRevision, null)
            .copy(processEpoch = currentEpoch, updatedUnixMs = checkpoint.runtimeUpdatedUnixMs)
        val observed = AndroidPlatformNativeRuntimeProofSnapshot(current, receipt, checkpoint)
        assertTrue(observed.matches(checkpoint))
        assertFalse(observed.copy(state = current.copy(observedOwner = owner("2"))).matches(checkpoint))
        assertFalse(observed.matches(checkpoint.copy(resourceRevision = 12)))
    }

    @Test
    fun `runtime state rejects odd revision without an exact active receipt`() {
        assertThrows(IllegalArgumentException::class.java) {
            state(
                lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
                revision = 9,
                owner = owner("1"),
            )
        }
    }

    @Test
    fun `recovery authorization rejects noncanonical historical evidence`() {
        assertThrows(IllegalArgumentException::class.java) {
            AndroidPlatformNativeRuntimeRecoveryAuthorization(
                effectID = "e1:${"1".repeat(32)}",
                priorAttempt = 1,
                priorClaimFingerprint = "sha256:${"2".repeat(64)}",
                priorFenceFingerprint = "not-a-fingerprint",
                externalWitnessID = "receipt:lost",
            )
        }
    }

    @Test
    fun `recovery authorization fingerprint survives receipt SQL round trip`() {
        val authorization = AndroidPlatformNativeRuntimeRecoveryAuthorization(
            effectID = "e1:${"1".repeat(32)}",
            priorAttempt = 1,
            priorClaimFingerprint = "sha256:${"3".repeat(64)}",
            priorFenceFingerprint = "sha256:${"4".repeat(64)}",
            externalWitnessID = "receipt:prior-lost",
        )
        val receipt = AndroidPlatformNativeRuntimeReceipt(
            key = receiptKey(
                kind = AndroidHostCommandEffectKind.ReloadNativeTunnel,
                attempt = 2,
            ),
            phase = AndroidPlatformNativeRuntimeReceiptPhase.Registered,
            resourceRevision = 10,
            recordedUnixMs = 1_200,
            externalWitnessID = "receipt:recovery-registered",
            recoveryAuthorizationFingerprint = authorization.fingerprint(),
        )
        val restored = AndroidPlatformNativeRuntimeSqlRowCodec.decodeReceipt(
            AndroidPlatformNativeRuntimeSqlRowCodec.encodeReceipt(receipt),
        ).receipt
        assertEquals(receipt, restored)
        assertEquals(authorization.fingerprint(), restored.recoveryAuthorizationFingerprint)
    }

    private fun state(
        lifecycle: AndroidPlatformNativeRuntimeDurableLifecycle,
        revision: Long,
        owner: AndroidTunnelArtifactOwner?,
    ) = AndroidPlatformNativeRuntimeDurableState(
        processEpoch = epoch(),
        processStartedUnixMs = 900,
        serviceGeneration = 7,
        lifecycle = lifecycle,
        resourceRevision = revision,
        activeReceiptKey = null,
        observedOwner = owner,
        updatedUnixMs = 1_000,
        externalWitnessID = "runtime:stable",
    )

    private fun fence() = AndroidPlatformNativeRuntimeCommitFence(
        receiptKey = receiptKey(),
        receiptPhase = AndroidPlatformNativeRuntimeReceiptPhase.Succeeded,
        receiptRecordedUnixMs = 1_100,
        processEpoch = epoch(),
        serviceGeneration = 7,
        runtimeLifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
        resourceRevision = 10,
        runtimeUpdatedUnixMs = 1_200,
        externalWitnessID = "receipt:terminal",
    )

    private fun receiptKey(
        kind: AndroidHostCommandEffectKind = AndroidHostCommandEffectKind.StartNativeTunnel,
        attempt: Long = 1,
    ) = AndroidPlatformNativeRuntimeReceiptKey(
        effectID = "e1:${"1".repeat(32)}",
        attempt = attempt,
        claimFingerprint = "sha256:${"2".repeat(64)}",
        kind = kind,
        processEpoch = epoch(),
        serviceGeneration = 7,
    )

    private fun epoch() = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"a".repeat(64)}")

    private fun owner(seed: String) = AndroidTunnelArtifactOwner(
        sessionCursor = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef(seed.repeat(64), 1),
            revision = 1,
            updatedUnixMs = 800,
        ),
        artifact = AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity(seed.repeat(64), 16),
            provenance = AndroidTunnelArtifactProvenance(
                sourceStateVersion = AndroidCoreStateVersion("s1:${seed.repeat(32)}", 1),
                smartRouting = true,
            ),
        ),
    )
}

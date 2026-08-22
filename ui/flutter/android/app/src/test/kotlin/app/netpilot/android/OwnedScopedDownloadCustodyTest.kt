package app.netpilot.android

import app.netpilot.contract.v1.*
import org.junit.Assert.*
import org.junit.Test

/** Source regressions for actual custody primitives; not Android/download evidence. */
class OwnedScopedDownloadCustodyTest {
    @Test fun `lost original Core response cannot be cleared by reading a newer catalogue`() {
        val fence = OwnedScopedDownloadCoreFence(version(1)); val original = ref(Operation.OPERATION_SAVE_PROFILE)
        fence.begin(original)
        assertEquals(original, fence.unresolvedMutation)
        assertThrows(IllegalStateException::class.java) { fence.acceptUnchangedRead(version(5)) }
        assertThrows(IllegalStateException::class.java) { fence.requireExactSnapshot(version(5)) }
        assertThrows(IllegalStateException::class.java) { fence.begin(ref(Operation.OPERATION_DELETE_PROFILE, 2)) }
        assertEquals(original, fence.unresolvedMutation)
    }
    @Test fun `committed original receipt still needs its exact snapshot before another mutation`() {
        val fence = OwnedScopedDownloadCoreFence(version(1)); val original = ref(Operation.OPERATION_SAVE_PROFILE)
        fence.begin(original); fence.committed(receipt(original, 2))
        assertNull(fence.unresolvedMutation); assertTrue(fence.awaitingExactAcknowledgement)
        assertThrows(IllegalStateException::class.java) { fence.requireKnown() }
        assertThrows(IllegalStateException::class.java) { fence.acknowledged(version(3)) }
        assertTrue(fence.awaitingExactAcknowledgement)
        fence.acknowledged(version(2)); fence.requireKnown()
        fence.acceptUnchangedRead(version(4))
        fence.begin(ref(Operation.OPERATION_UPDATE_APP_VPN_SCOPE, 2))
    }
    @Test fun `foreign or rejected receipt preserves the original unknown reference`() {
        val fence = OwnedScopedDownloadCoreFence(version(1)); val original = ref(Operation.OPERATION_SAVE_PROFILE)
        fence.begin(original)
        assertThrows(IllegalStateException::class.java) { fence.committed(receipt(ref(Operation.OPERATION_SAVE_PROFILE, 2), 2)) }
        assertThrows(IllegalStateException::class.java) { fence.committed(receipt(original, 2).toBuilder().setState(MutationState.MUTATION_STATE_REJECTED_TERMINAL).build()) }
        assertEquals(original, fence.unresolvedMutation); assertEquals(version(1), fence.acknowledgedVersion)
    }
    @Test fun `lineage drift and unsigned regression never become acknowledged ownership`() {
        val fence = OwnedScopedDownloadCoreFence(version(5)); val original = ref(Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT)
        fence.begin(original)
        assertThrows(IllegalStateException::class.java) { fence.committed(receipt(original, 4)) }
        assertThrows(IllegalStateException::class.java) { fence.committed(receipt(original, 6).toBuilder().setStateVersion(version(6).toBuilder().setLineage("s1:${"f".repeat(32)}")).build()) }
        assertEquals(original, fence.unresolvedMutation)
    }
    @Test fun `restored acknowledged receipt history stays immutable and cannot create a pending retry`() {
        val original = receipt(ref(Operation.OPERATION_SAVE_PROFILE), 2)
        val fence = OwnedScopedDownloadCoreFence(version(5)); fence.restoreAcknowledgedHistory(listOf(original)); fence.requireKnown()
        assertEquals(listOf(original), fence.terminalReceipts); assertEquals(version(5), fence.acknowledgedVersion)
        assertThrows(IllegalStateException::class.java) { fence.restoreAcknowledgedHistory(listOf(original)) }
        fence.begin(ref(Operation.OPERATION_DELETE_PROFILE, 2)); assertEquals(1, fence.terminalReceipts.size)
    }
    @Test fun `invalid retained history is rejected without partially importing a later owner`() {
        val fence = OwnedScopedDownloadCoreFence(version(5)); val good = receipt(ref(Operation.OPERATION_SAVE_PROFILE), 2)
        val bad = receipt(ref(Operation.OPERATION_DELETE_PROFILE, 2), 6)
        assertThrows(IllegalStateException::class.java) { fence.restoreAcknowledgedHistory(listOf(good, bad)) }
        assertTrue(fence.terminalReceipts.isEmpty()); assertEquals(version(5), fence.acknowledgedVersion)
    }
    @Test fun `same name and content with later full summary does not authorize Delete`() {
        val original = profile("original", 20, true); val created = profile("owned", 30, true)
        val fence = OwnedDailyUseProfiles("original", listOf(original))
        val oldInactive = original.toBuilder().setActive(false).build()
        fence.register("owned", created.contentSha256, "owned", listOf(oldInactive, created))
        assertEquals(created, fence.beforeDelete("owned", "owned", listOf(oldInactive, created)))
        val later = created.toBuilder().setUpdatedUnixSeconds(31).build()
        assertThrows(IllegalStateException::class.java) { fence.beforeDelete("owned", "owned", listOf(oldInactive, later)) }
        assertThrows(IllegalStateException::class.java) { fence.beforeDelete("owned", "owned", listOf(oldInactive.toBuilder().setSourceName("changed").build(), created)) }
    }
    @Test fun `natural Delete fallback preserves every original summary without Activate`() {
        val original = profile("original", 20, true); val created = profile("owned", 30, true)
        val fence = OwnedDailyUseProfiles("original", listOf(original))
        fence.register("owned", created.contentSha256, "owned", listOf(original.toBuilder().setActive(false).build(), created))
        fence.deleted("owned", "original", listOf(original)); fence.complete("original", listOf(original))
        assertThrows(IllegalStateException::class.java) { OwnedDailyUseProfiles("older", listOf(original.toBuilder().setActive(false).build(), profile("older", 10, true))) }
    }
    private fun version(value: Long) = StateVersion.newBuilder().setLineage("s1:${"a".repeat(32)}").setGeneration(value).build()
    private fun ref(operation: Operation, nonce: Int = 1) = MutationRef.newBuilder().setLogicalId("m1:100:200:${nonce.toString().padStart(32, '0')}")
        .setOperation(operation).setPayloadFingerprint("sha256:${"b".repeat(64)}").setCreatedUnixMs(100).setExpiresUnixMs(200).build()
    private fun receipt(ref: MutationRef, generation: Long) = MutationReceipt.newBuilder().setRef(ref).setState(MutationState.MUTATION_STATE_COMMITTED)
        .setTerminalUnixMs(150).setStateVersion(version(generation)).build()
    private fun profile(id: String, updated: Long, active: Boolean) = ProfileSummary.newBuilder().setId(id).setSourceName("$id.yaml")
        .setContentSha256("sha256:${"c".repeat(64)}").setImportedUnixSeconds(1).setUpdatedUnixSeconds(updated).setActive(active).build()
}

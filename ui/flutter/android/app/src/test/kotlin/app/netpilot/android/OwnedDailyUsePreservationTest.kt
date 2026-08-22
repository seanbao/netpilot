package app.netpilot.android

import app.netpilot.contract.v1.*
import com.google.protobuf.ByteString
import java.io.File
import java.nio.file.Files
import org.junit.Assert.*
import org.junit.Test

/** Host-only source tests. Production Store is exercised; none is device acceptance evidence. */
class OwnedDailyUsePreservationTest {
    @Test fun `unknown mutation cannot reach Delete or an initializer`() {
        val fence = OwnedDailyUseCoreFence(version(1))
        fence.beginMutation(ref)
        val actions = mutableListOf<String>()
        assertThrows(IllegalStateException::class.java) { fence.requireOpen(); actions.add("Delete") }
        assertThrows(IllegalStateException::class.java) { fence.beginClose(); actions.add("Close") }
        assertTrue(actions.isEmpty())
    }

    @Test fun `another valid committed receipt cannot resolve the original mutation`() {
        val fence = OwnedDailyUseCoreFence(version(1)); fence.beginMutation(ref)
        assertThrows(IllegalStateException::class.java) {
            fence.committed(receipt().toBuilder().setRef(ref.toBuilder().setLogicalId("m1:1:1000:" + "b".repeat(32))).build())
        }
        assertThrows(IllegalStateException::class.java) { fence.requireOpen() }
        fence.committed(receipt()); fence.requireOpen()
    }

    @Test fun `a later fresh catalogue cannot be adopted as last acknowledged fixture metadata`() {
        val fence = OwnedDailyUseCoreFence(version(1)); fence.beginMutation(ref); fence.committed(receipt())
        val actions = mutableListOf<String>()
        assertThrows(IllegalStateException::class.java) { fence.requireAcknowledgedSnapshot(version(3)); actions.add("Delete") }
        assertTrue(actions.isEmpty())
        fence.requireAcknowledgedSnapshot(version(2))
    }

    @Test fun `Close and Reopen unknown each forbid another initializer or cleanup`() {
        val fence = OwnedDailyUseCoreFence(version(1)); fence.beginClose()
        assertThrows(IllegalStateException::class.java) { fence.requireOpen() }
        assertThrows(IllegalStateException::class.java) { fence.beginReopen() }
        fence.closed(); fence.beginReopen()
        assertThrows(IllegalStateException::class.java) { fence.requireOpen() }
        assertThrows(IllegalStateException::class.java) { fence.beginReopen() }
        fence.reopened(version(2)); fence.requireOpen()
    }

    @Test fun `reopen cannot adopt another Core lineage or an older committed version`() {
        for (observed in listOf(version(0), version(3).toBuilder().setLineage("foreign").build())) {
            val fence = OwnedDailyUseCoreFence(version(1)); fence.beginClose(); fence.closed(); fence.beginReopen()
            assertThrows(IllegalStateException::class.java) { fence.reopened(observed) }
            assertThrows(IllegalStateException::class.java) { fence.requireOpen() }
        }
    }

    @Test fun `an active original that is not natural Delete fallback refuses before Save`() {
        val actions = mutableListOf<String>()
        assertThrows(IllegalStateException::class.java) {
            OwnedDailyUseProfiles("b", selected("b", originalA, originalB)); actions.add("Save")
        }
        assertTrue(actions.isEmpty())
    }

    @Test fun `reverse exact Delete restores full original summaries without Activate`() {
        val baseline = selected("a", originalA, originalB)
        val guard = OwnedDailyUseProfiles("a", baseline)
        val one = profile("own-1", 30); val two = profile("own-2", 40)
        guard.register(one.id, one.contentSha256, one.id, selected(one.id, originalA, originalB, one))
        guard.register(two.id, two.contentSha256, two.id, selected(two.id, originalA, originalB, one, two))
        guard.beforeDelete(two.id, two.id, selected(two.id, originalA, originalB, one, two))
        guard.deleted(two.id, one.id, selected(one.id, originalA, originalB, one))
        guard.beforeDelete(one.id, one.id, selected(one.id, originalA, originalB, one))
        guard.deleted(one.id, "a", baseline); guard.complete("a", baseline)
    }

    @Test fun `same ID content with changed original timestamp cannot authorize any Delete`() {
        val guard = OwnedDailyUseProfiles("a", selected("a", originalA, originalB))
        val own = profile("own", 30)
        guard.register(own.id, own.contentSha256, own.id, selected(own.id, originalA, originalB, own))
        val changed = originalA.toBuilder().setUpdatedUnixSeconds(100).build()
        val actions = mutableListOf<String>()
        assertThrows(IllegalStateException::class.java) {
            guard.beforeDelete(own.id, own.id, selected(own.id, changed, originalB, own)); actions.add("Delete")
        }
        assertTrue(actions.isEmpty())
    }

    @Test fun `later changed fixture full summary is not adopted as a fresh Delete owner`() {
        val guard = OwnedDailyUseProfiles("a", selected("a", originalA, originalB))
        val own = profile("own", 30)
        guard.register(own.id, own.contentSha256, own.id, selected(own.id, originalA, originalB, own))
        val changed = own.toBuilder().setSourceName("foreign.yaml").build()
        assertThrows(IllegalStateException::class.java) {
            guard.beforeDelete(own.id, own.id, selected(own.id, originalA, originalB, changed))
        }
    }

    @Test fun `absent global drafts remain absent and refuse before any fixture mutation`() {
        val file = freshFile(); val actions = mutableListOf<String>()
        assertThrows(IllegalStateException::class.java) { OwnedDailyUseDrafts(file); actions.add("Save") }
        assertFalse(file.exists()); assertTrue(actions.isEmpty())
    }

    @Test fun `real Store CAS cleanup preserves exact original file bytes without restore or unlink`() {
        val file = freshFile(); val store = AndroidRuleDraftStore(file, nowMs = { 1000 })
        store.write(write(document("original", "user-write")))
        val before = file.readBytes(); val guard = OwnedDailyUseDrafts(file)
        val first = document("own", "first"); guard.intend(first); store.write(write(first))
        val reopened = AndroidRuleDraftStore(file, nowMs = { 1000 })
        val second = document("own", "second"); guard.intend(second); reopened.write(write(second, first.writeId))
        assertThrows(IllegalStateException::class.java) { reopened.write(write(document("own", "stale"), first.writeId)) }
        for (owned in guard.owned("own", reopened.read(read("own")).documentsList)) reopened.delete(delete(owned))
        guard.complete(); assertTrue(file.isFile); assertArrayEquals(before, file.readBytes())
    }

    @Test fun `foreign same key write or added rule preserves input and refuses profile deletion`() {
        for (addedRule in listOf(false, true)) {
            val file = freshFile(); val store = AndroidRuleDraftStore(file, nowMs = { 1000 })
            store.write(write(document("original", "user-write")))
            val guard = OwnedDailyUseDrafts(file)
            val own = document("own", "first"); guard.intend(own); store.write(write(own))
            val foreign = document("own", "foreign").toBuilder().setRuleId(if (addedRule) "foreign-rule" else "").build()
            store.write(write(foreign, if (addedRule) "" else own.writeId))
            val before = file.readBytes(); val actions = mutableListOf<String>()
            assertThrows(IllegalStateException::class.java) {
                guard.owned("own", store.read(read("own")).documentsList); actions.add("DeleteProfile")
            }
            assertTrue(actions.isEmpty()); assertArrayEquals(before, file.readBytes())
        }
    }

    @Test fun `unknown or noncanonical existing snapshot is kept and rejected before Save`() {
        val file = freshFile(); file.writeBytes(byteArrayOf(0x18, 0x01)) // Unknown outer field, not a canonical empty store.
        val before = file.readBytes()
        assertThrows(IllegalStateException::class.java) { OwnedDailyUseDrafts(file) }
        assertArrayEquals(before, file.readBytes())
    }

    private fun freshFile() = File(Files.createTempDirectory("daily-owned-test").toFile(), "drafts.pb")
    private fun document(profile: String, id: String) = RuleDraftDocument.newBuilder().setProfileId(profile).setRuleId("")
        .setWriteId(id).setUpdatedUnixMs(1000).setJson(ByteString.copyFromUtf8("{\"value\":\"$id\"}")).build()
    private fun write(document: RuleDraftDocument, expected: String = "") = WriteRuleDraftRequest.newBuilder()
        .setDocument(document).setExpectedWriteId(expected).build()
    private fun read(profile: String) = ReadRuleDraftRequest.newBuilder().setProfileId(profile).build()
    private fun delete(document: RuleDraftDocument) = DeleteRuleDraftRequest.newBuilder().setKey(RuleDraftKey.newBuilder()
        .setProfileId(document.profileId).setRuleId(document.ruleId)).setExpectedWriteId(document.writeId).build()
    private fun profile(id: String, updated: Long) = ProfileSummary.newBuilder().setId(id).setSourceName("$id.yaml")
        .setContentSha256("sha256:" + "a".repeat(64)).setContentSizeBytes(10).setUpdatedUnixSeconds(updated).setImportedUnixSeconds(1).build()
    private fun selected(active: String, vararg rows: ProfileSummary) = rows.map { it.toBuilder().setActive(it.id == active).build() }
    private val originalA = profile("a", 20)
    private val originalB = profile("b", 10)
    private fun version(generation: Long) = StateVersion.newBuilder().setLineage("s1:" + "a".repeat(32)).setGeneration(generation).build()
    private val ref = MutationRef.newBuilder().setLogicalId("m1:1:1000:" + "a".repeat(32)).setOperation(Operation.OPERATION_SAVE_PROFILE)
        .setPayloadFingerprint("sha256:" + "a".repeat(64)).setCreatedUnixMs(1).setExpiresUnixMs(1000).build()
    private fun receipt() = MutationReceipt.newBuilder().setRef(ref).setState(MutationState.MUTATION_STATE_COMMITTED)
        .setStateVersion(version(2)).setTerminalUnixMs(10).build()
}

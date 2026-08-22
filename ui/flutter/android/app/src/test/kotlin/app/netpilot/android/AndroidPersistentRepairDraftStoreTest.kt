package app.netpilot.android

import app.netpilot.contract.v1.*
import com.google.protobuf.ByteString
import java.io.File
import java.nio.file.Files
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

/** Documents produced by the actual Dart repair draft codec, not runtime grants. */
class AndroidPersistentRepairDraftStoreTest {
    private fun document(index: Int): RuleDraftDocument = requireNotNull(javaClass.getResourceAsStream(
        "/repair_scope_draft/${index.toString().padStart(2, '0')}.document.pb")).use { RuleDraftDocument.parseFrom(it) }

    @Test fun `Dart repair scope survives native file reopen replay and conditional deletion beside ordinary drafts`() {
        val first = document(1)
        val second = document(2)
        val directory = Files.createTempDirectory("persistent-repair-drafts").toFile()
        try {
            val file = File(directory, "private/drafts.pb")
            fun store() = AndroidRuleDraftStore(file, nowMs = { second.updatedUnixMs })
            fun write(document: RuleDraftDocument, expected: String) = WriteRuleDraftRequest.newBuilder()
                .setDocument(document).setExpectedWriteId(expected).build()
            fun read() = ReadRuleDraftRequest.newBuilder().setProfileId(first.profileId).build()
            val original = first.toBuilder().setRuleId("ordinary-overlay").setWriteId("ordinary-write")
                .setJson(ByteString.copyFromUtf8("{\"kind\":\"ordinary-editor-fixture\"}")).build()
            store().write(write(original, ""))
            val initial = write(first, "")
            assertEquals(first, store().write(initial).document)
            // The first response may be lost; after reopening, the same write
            // is idempotent even though the expected predecessor was empty.
            assertEquals(first, store().write(initial).document)
            assertEquals(second, store().write(write(second, first.writeId)).document)
            assertThrows(IllegalStateException::class.java) { store().write(initial) }
            val delete = DeleteRuleDraftRequest.newBuilder().setKey(RuleDraftKey.newBuilder()
                .setProfileId(first.profileId).setRuleId(first.ruleId)).setExpectedWriteId(first.writeId).build()
            assertThrows(IllegalStateException::class.java) { store().delete(delete) }
            val restored = store().read(read()).documentsList.single { it.ruleId == first.ruleId }
            assertEquals(second, restored)
            val json = JSONObject(restored.json.toStringUtf8())
            assertEquals("persistent_repair_scope", json.getString("kind"))
            assertEquals("  未完成\nunfinished.  ", json.getJSONArray("fields").getString(0))
            assertEquals("CN addresses", json.getJSONArray("fields").getString(3))
            assertFalse(json.has("preview_id"))
            assertFalse(json.has("comparison_identity"))
            assertFalse(json.has("mutation_ref"))
            store().delete(delete.toBuilder().setExpectedWriteId(second.writeId).build())
            assertEquals(listOf(original), store().read(read()).documentsList)
        } finally {
            directory.deleteRecursively()
        }
    }
}

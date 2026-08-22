package app.netpilot.android

import app.netpilot.contract.v1.DeleteRuleDraftRequest
import app.netpilot.contract.v1.ReadRuleDraftRequest
import app.netpilot.contract.v1.RuleDraftDocument
import app.netpilot.contract.v1.RuleDraftKey
import app.netpilot.contract.v1.WriteRuleDraftRequest
import com.google.protobuf.ByteString
import java.io.File
import java.nio.file.Files
import org.junit.Assert.*
import org.junit.Test

class AndroidRuleDraftStoreTest {
    @Test fun `draft survives reopen and identical write retry is idempotent`() {
        val file = File(Files.createTempDirectory("draft-test").toFile(), "drafts.pb")
        val store = AndroidRuleDraftStore(file, nowMs = { 2000 })
        val request = write("", "write-1", "", "{\"value\":\"unsaved.example\"}")
        val saved = store.write(request).document
        assertEquals(1000, saved.updatedUnixMs)
        assertEquals(saved, store.write(request).document)
        val reopened = AndroidRuleDraftStore(file)
        val all = reopened.read(read())
        assertEquals(listOf(saved), all.documentsList)
        assertEquals(saved, reopened.read(read("")).documentsList.single())
        assertTrue(reopened.read(read("other-rule")).documentsList.isEmpty())
        assertEquals("{\"value\":\"unsaved.example\"}", saved.json.toStringUtf8())
    }

    @Test fun `stale update and stale delete retain newer input`() {
        val store = AndroidRuleDraftStore(File(Files.createTempDirectory("draft-cas").toFile(), "drafts.pb"), nowMs = { 1000 })
        store.write(write("rule-1", "first", "", "{}"))
        store.write(write("rule-1", "second", "first", "{\"new\":true}"))
        assertThrows(IllegalStateException::class.java) { store.write(write("rule-1", "third", "first", "{}")) }
        assertThrows(IllegalStateException::class.java) { store.delete(delete("rule-1", "first")) }
        assertThrows(IllegalStateException::class.java) { store.write(write("rule-1", "second", "first", "{}")) }
        assertEquals("second", store.read(read("rule-1")).documentsList.single().writeId)
        store.delete(delete("rule-1", "second"))
        assertTrue(store.read(read()).documentsList.isEmpty())
        store.delete(delete("rule-1", "second"))
    }

    @Test fun `write failure preserves last durable document and input size is bounded`() {
        val file = File(Files.createTempDirectory("draft-failure").toFile(), "drafts.pb")
        val initial = AndroidRuleDraftStore(file, nowMs = { 1000 })
        initial.write(write("", "first", "", "{}"))
        val failed = AndroidRuleDraftStore(file, nowMs = { 2000 }, replace = { _, _ -> error("injected failure") })
        assertThrows(IllegalStateException::class.java) { failed.write(write("", "second", "first", "{\"v\":2}")) }
        assertEquals("first", initial.read(read()).documentsList.single().writeId)
        assertThrows(IllegalArgumentException::class.java) { initial.write(write("other", "large", "", "{\"v\":\"" + "x".repeat(48 * 1024) + "\"}")) }
        assertThrows(IllegalArgumentException::class.java) { initial.write(write("other", "deep", "", "[".repeat(40) + "0" + "]".repeat(40))) }
    }

    @Test fun `per profile draft count is bounded without deleting existing drafts`() {
        val store = AndroidRuleDraftStore(File(Files.createTempDirectory("draft-capacity").toFile(), "drafts.pb"), nowMs = { 1000 })
        repeat(16) { index -> store.write(write("rule-$index", "write-$index", "", "{}")) }
        assertThrows(IllegalStateException::class.java) { store.write(write("overflow", "write-more", "", "{}")) }
        assertEquals(16, store.read(read()).documentsCount)
    }

    @Test fun `explicit global catalog survives reopen without exporting JSON bodies`() {
        val file = File(Files.createTempDirectory("orphan-catalog").toFile(), "drafts.pb")
        val store = AndroidRuleDraftStore(file, nowMs = { 1000 })
        store.write(write("rule-a", "old-write", "", "{\"value\":\"keep me\"}"))
        val other = write("rule-b", "other-write", "", "{\"other\":true}").toBuilder()
            .setDocument(write("rule-b", "other-write", "", "{\"other\":true}").document.toBuilder()
                .setProfileId("deleted-profile")).build()
        store.write(other)
        val reopened = AndroidRuleDraftStore(file)
        val catalog = reopened.read(ReadRuleDraftRequest.newBuilder().setAllProfilesMetadata(true).build())
        assertEquals(2, catalog.metadataCount)
        assertEquals(0, catalog.documentsCount)
        val metadata = catalog.metadataList.single { it.profileId == "deleted-profile" }
        assertEquals(other.document.writeId, metadata.writeId)
        assertEquals(other.document.json.size(), metadata.contentSizeBytes)
        val expectedHash = "sha256:" + java.security.MessageDigest.getInstance("SHA-256")
            .digest(other.document.json.toByteArray()).joinToString("") { "%02x".format(it) }
        assertEquals(expectedHash, metadata.contentSha256)
        // Existing exact-slot read remains body-bearing and cannot wildcard.
        val exact = reopened.read(ReadRuleDraftRequest.newBuilder().setProfileId(metadata.profileId)
            .setRuleId(metadata.ruleId).build())
        assertEquals(listOf(other.document), exact.documentsList)
        assertEquals(0, exact.metadataCount)
        assertThrows(IllegalArgumentException::class.java) { reopened.read(ReadRuleDraftRequest.getDefaultInstance()) }
        assertThrows(IllegalArgumentException::class.java) {
            reopened.read(ReadRuleDraftRequest.newBuilder().setAllProfilesMetadata(false).build())
        }
        assertThrows(IllegalArgumentException::class.java) {
            reopened.read(ReadRuleDraftRequest.newBuilder().setAllProfilesMetadata(true).setProfileId("profile-a").build())
        }
        assertThrows(IllegalArgumentException::class.java) {
            reopened.read(ReadRuleDraftRequest.newBuilder().setAllProfilesMetadata(true).setRuleId("").build())
        }
    }

    @Test fun `full private capacity has bounded metadata and one precise discard frees capacity`() {
        val file = File(Files.createTempDirectory("orphan-full").toFile(), "drafts.pb")
        // Keep the 256 large bodies AND worst-case UTF-8 identities inside
        // the independent whole-file byte quota; count and byte limits both apply.
        val body = ByteString.copyFromUtf8("{\"v\":\"" + "x".repeat(44 * 1024 - 8) + "\"}")
        val documents = (0 until 256).map { index -> RuleDraftDocument.newBuilder()
            .setProfileId("profile-${index / 16}-" + "界".repeat(240))
            .setRuleId("rule-${index % 16}-" + "文".repeat(240))
            .setWriteId("write-$index-" + "字".repeat(240))
            .setUpdatedUnixMs(1000).setJson(body).build() }
        // Seed a valid disk snapshot directly, avoiding 256 repeated fsyncs.
        val snapshot = app.netpilot.contract.v1.ReadRuleDraftResponse.newBuilder()
            .addAllDocuments(documents).build().toByteArray()
        assertTrue(snapshot.size <= AndroidRuleDraftStore.MAX_SNAPSHOT_BYTES)
        file.writeBytes(snapshot)
        val store = AndroidRuleDraftStore(file, nowMs = { 1000 })
        val query = ReadRuleDraftRequest.newBuilder().setAllProfilesMetadata(true).build()
        val catalog = store.read(query)
        assertEquals(256, catalog.metadataCount)
        assertEquals(0, catalog.documentsCount)
        assertTrue(catalog.serializedSize < 1024 * 1024)
        assertThrows(IllegalStateException::class.java) { store.write(write("new-rule", "new-write", "", "{}")) }
        val victim = documents.first()
        store.delete(DeleteRuleDraftRequest.newBuilder().setKey(RuleDraftKey.newBuilder()
            .setProfileId(victim.profileId).setRuleId(victim.ruleId))
            .setExpectedWriteId(victim.writeId).build())
        store.write(write("new-rule", "new-write", "", "{}"))
        val final = store.read(query)
        assertEquals(256, final.metadataCount)
        assertEquals(documents.drop(1).map { Triple(it.profileId, it.ruleId, it.writeId) }.toSet(),
            final.metadataList.filter { it.profileId != "profile-a" }
                .map { Triple(it.profileId, it.ruleId, it.writeId) }.toSet())
    }

    @Test fun `catalog metadata cannot masquerade as an empty on disk document snapshot`() {
        val file = File(Files.createTempDirectory("orphan-corrupt").toFile(), "drafts.pb")
        file.writeBytes(app.netpilot.contract.v1.ReadRuleDraftResponse.newBuilder().addMetadata(
            app.netpilot.contract.v1.RuleDraftMetadata.newBuilder().setProfileId("profile-a"))
            .build().toByteArray())
        val original = file.readBytes()
        val store = AndroidRuleDraftStore(file)
        assertThrows(IllegalStateException::class.java) {
            store.read(ReadRuleDraftRequest.newBuilder().setAllProfilesMetadata(true).build())
        }
        assertArrayEquals(original, file.readBytes())
    }

    private fun read(ruleId: String? = null): ReadRuleDraftRequest = ReadRuleDraftRequest.newBuilder().setProfileId("profile-a").apply {
        if (ruleId != null) setRuleId(ruleId)
    }.build()
    private fun write(rule: String, id: String, expected: String, json: String): WriteRuleDraftRequest = WriteRuleDraftRequest.newBuilder()
        .setExpectedWriteId(expected).setDocument(RuleDraftDocument.newBuilder().setProfileId("profile-a").setRuleId(rule)
            .setWriteId(id).setUpdatedUnixMs(1000).setJson(ByteString.copyFromUtf8(json))).build()
    private fun delete(rule: String, expected: String): DeleteRuleDraftRequest = DeleteRuleDraftRequest.newBuilder()
        .setKey(RuleDraftKey.newBuilder().setProfileId("profile-a").setRuleId(rule)).setExpectedWriteId(expected).build()
}

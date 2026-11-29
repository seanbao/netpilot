package app.netpilot.android

import java.security.MessageDigest
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class AndroidRuntimeRouteAuthorityCatalogReaderTest {
    @Test
    fun joinsExactOwnerArtifactAndAllPagesAndPreservesNativeFacts() {
        val fixture = Fixture(listOf(listOf(row(0, adapter = "香港节点")), listOf(row(1).put("disabled", true))))
        var inFence = false
        fixture.onCall = { check(inFence) }
        val result = AndroidRuntimeRouteAuthorityCatalogReader(fixture).read(snapshot(), provenance(), { true }) { call ->
            check(!inFence)
            inFence = true
            try { call() } finally { inFence = false }
        }
        assertEquals(listOf("begin", "page:0", "page:1", "validate"), fixture.calls)
        assertEquals(2, result.rows.size)
        assertEquals("香港节点", result.rows.first().originalAdapter)
        assertTrue(result.rows[1].disabled)
        assertEquals(testCoreStateVersion(7), result.sourceStateVersion)
        assertEquals(provenance(), result.provenance)
        assertEquals(2, result.header.ruleObjectCount)
        assertEquals(fixture.header, result.rawHeader)
        assertThrows(UnsupportedOperationException::class.java) {
            @Suppress("UNCHECKED_CAST")
            (result.rows as MutableList<AndroidNativeRouteAuthorityRule>).clear()
        }
        assertThrows(UnsupportedOperationException::class.java) {
            @Suppress("UNCHECKED_CAST")
            (result.header.pages as MutableList<AndroidNativeRouteAuthorityPageDescriptor>).clear()
        }
    }

    @Test
    fun schemaTwoBindsDescriptorsToTheirPageOrdinals() {
        val longValue = "x".repeat(9_000)
        val provider = row(1).put("rule_value", longValue).put("rule_provider_semantic_sha256", SHA_OTHER)
        val rows = read(Fixture(listOf(listOf(row(0)), listOf(provider)))).rows
        assertNull(rows.first().ruleProviderSemanticSHA256)
        assertEquals(1, rows.last().bindingOrdinal)
        assertEquals("Domain", rows.last().ruleKind)
        assertEquals(longValue, rows.last().ruleValue)
        assertTrue(rows.last().ruleDescriptorKnown)
        assertEquals(SHA_OTHER, rows.last().ruleProviderSemanticSHA256)
        for (bad in listOf(provider.put("binding_ordinal", 0), row(1).put("rule_provider_semantic_sha256", "invalid"),
                row(1).also { it.remove("rule_descriptor_known") })) {
            assertThrows(IllegalArgumentException::class.java) { read(Fixture(listOf(listOf(row(0)), listOf(bad)))) }
        }
        assertThrows(IllegalArgumentException::class.java) {
            read(Fixture(listOf(listOf(row(0))), pageSchema = 1))
        }
    }

    @Test
    fun wrongLoadedArtifactIsRejectedBeforeReadingRows() {
        val fixture = Fixture(listOf(listOf(row(0))))
        fixture.header = JSONObject(fixture.header).put("loaded_artifact_sha256", SHA_OTHER).toString()
        assertThrows(IllegalArgumentException::class.java) { read(fixture) }
        assertEquals(listOf("begin"), fixture.calls)
    }

    @Test
    fun currentOwnerMayNotBeRebuiltAfterAReadBegins() {
        val fixture = Fixture(listOf(listOf(row(0))))
        var current = true
        fixture.onCall = { if (it == "page:0") current = false }
        assertThrows(IllegalStateException::class.java) { read(fixture, current = { current }) }
        assertEquals(listOf("begin", "page:0"), fixture.calls)
    }

    @Test
    fun changedFinalHeaderDiscardsAllPreviouslyReadPages() {
        val fixture = Fixture(listOf(listOf(row(0))))
        fixture.finalHeader = JSONObject(fixture.header).put("native_runtime_token", "e".repeat(32)).toString()
        assertThrows(IllegalArgumentException::class.java) { read(fixture) }
        assertEquals(listOf("begin", "page:0", "validate"), fixture.calls)
    }

    @Test
    fun nativeStalenessPropagatesWithoutBeginRetryOrPartialResult() {
        val fixture = Fixture(listOf(listOf(row(0))))
        fixture.onCall = { if (it == "validate") error("source changed") }
        assertThrows(IllegalStateException::class.java) { read(fixture) }
        assertEquals(1, fixture.calls.count { it == "begin" })
    }

    @Test
    fun modifiedPageBytesAreRejectedEvenWhenParsedFactsWouldBeEquivalent() {
        val fixture = Fixture(listOf(listOf(row(0))))
        fixture.pages[0] = fixture.pages.getValue(0) + " "
        assertThrows(IllegalArgumentException::class.java) { read(fixture) }
        assertFalse(fixture.calls.contains("validate"))
    }

    @Test
    fun rejectsOmittedOverlappingOrOversizedPageManifestsAndDuplicateKeys() {
        val valid = Fixture(listOf(listOf(row(0)), listOf(row(1)))).header
        val malformed = listOf(
            JSONObject(valid).put("complete", false).toString(),
            JSONObject(valid).put("omitted_rule_count", 1).toString(),
            JSONObject(valid).also { it.getJSONArray("pages").getJSONObject(1).put("offset", 0) }.toString(),
            JSONObject(valid).put("binding_count", 3).toString(),
            JSONObject(valid).put("total_page_bytes", AndroidNativeRouteAuthorityCodec.MAX_TOTAL_BYTES).toString(),
            JSONObject(valid).put("rule_object_count", 8193).toString(),
            valid.replaceFirst("{", "{\"schema_version\":1,"),
        )
        malformed.forEach { raw ->
            assertThrows(IllegalArgumentException::class.java) { AndroidNativeRouteAuthorityCodec.header(raw) }
        }
    }

    @Test
    fun missingDependenciesAreNotSilentlyConvertedToAnEmptySet() {
        val absent = row(0).also { it.remove("dependencies") }
        val explicitNull = row(0).put("dependencies", JSONObject.NULL)
        assertThrows(IllegalArgumentException::class.java) { read(Fixture(listOf(listOf(absent)))) }
        assertThrows(IllegalStateException::class.java) { read(Fixture(listOf(listOf(explicitNull)))) }
        assertTrue(read(Fixture(listOf(listOf(row(0))))).rows.single().dependencies.isEmpty())
    }

    @Test
    fun retainsOrdinaryGroupIdentityAndUnavailableDependencyWithoutInventingNodeOrAuthority() {
        val dep = JSONObject().put("kind", "proxy_provider").put("name", "provider-1")
            .put("revision", "").put("available", false)
        val group = row(0, "Proxy").put("adapter_kind", "Selector").put("adapter_is_group", true)
            .put("dependencies", JSONArray().put(dep))
        val result = read(Fixture(listOf(listOf(group)))).rows.single()
        assertEquals("Proxy", result.originalAdapter)
        assertEquals("route", result.disposition)
        assertTrue(result.adapterIsGroup)
        assertFalse(result.dependencies.single().available)
        assertEquals("", result.dependencies.single().revision)
        val invalid = JSONObject(group.toString()).put("disposition", "route").put("adapter_kind", "Reject").put("adapter_is_group", false)
        assertThrows(IllegalArgumentException::class.java) { read(Fixture(listOf(listOf(invalid)))) }
    }

    @Test
    fun realObjectCountIncludesEmptySubRuleWithoutInventingOutputBinding() {
        val fixture = Fixture(emptyList(), objects = 1)
        val result = read(fixture)
        assertEquals(1, result.header.ruleObjectCount)
        assertEquals(0, result.header.bindingCount)
        assertTrue(result.rows.isEmpty())
        assertEquals(listOf("begin", "validate"), fixture.calls)
    }

    @Test
    fun repeatedFingerprintsAtDifferentActualIndexesRemainDistinctButExactDuplicateRowsFail() {
        val result = read(Fixture(listOf(listOf(row(0), row(1).put("disabled", true)))))
        assertEquals(result.rows[0].ruleFingerprint, result.rows[1].ruleFingerprint)
        assertFalse(result.rows[0].disabled)
        assertTrue(result.rows[1].disabled)
        assertThrows(IllegalArgumentException::class.java) {
            read(Fixture(listOf(listOf(row(0), row(0).put("binding_ordinal", 1)))))
        }
    }

    @Test
    fun rejectsUnrelatedCoreLineageWrongProfileAndNonMonitorSourceBeforeNativeCall() {
        for (bad in listOf(snapshot().copy(profileID = "another"), snapshot().copy(stateVersion = testCoreStateVersion(7, TEST_OTHER_CORE_LINEAGE)))) {
            val fixture = Fixture(listOf(listOf(row(0))))
            assertThrows(IllegalArgumentException::class.java) { read(fixture, snapshot = bad) }
            assertTrue(fixture.calls.isEmpty())
        }
        val fixture = Fixture(listOf(listOf(row(0))))
        val source = exactRuntimeTestProvenance("profile-1", provenance().owner, AndroidRuntimeEvidenceProducerKind.ManualProbe)
        assertThrows(IllegalArgumentException::class.java) {
            AndroidRuntimeRouteAuthorityCatalogReader(fixture).read(snapshot(), source, { true }) { it() }
        }
        assertTrue(fixture.calls.isEmpty())
    }

    @Test
    fun preservesUnsignedNativeEpochAndRejectsMalformedUnicodeOrUnknownSchema() {
        val fixture = Fixture(listOf(listOf(row(0))))
        val raw = fixture.header.replace("\"native_epoch\":3", "\"native_epoch\":18446744073709551615")
        assertEquals(-1L, AndroidNativeRouteAuthorityCodec.header(raw).source.nativeEpoch)
        assertThrows(Exception::class.java) { AndroidNativeRouteAuthorityCodec.utf8("\uD800") }
        assertThrows(IllegalArgumentException::class.java) {
            AndroidNativeRouteAuthorityCodec.header(JSONObject(raw).put("schema_version", 1).toString())
        }
    }

    private fun read(fixture: Fixture, snapshot: AndroidRuntimeSnapshot = snapshot(), current: () -> Boolean = { true }): AndroidRuntimeRouteAuthorityCatalogRead =
        AndroidRuntimeRouteAuthorityCatalogReader(fixture).read(snapshot, provenance(), current) { it() }

    private fun provenance() = exactRuntimeTestProvenance("profile-1", exactRuntimeTestOwner(sourceStateVersion = testCoreStateVersion(2)))

    private fun snapshot(): AndroidRuntimeSnapshot {
        val direct = AndroidRuntimePath("direct")
        return AndroidRuntimeSnapshot("profile-1", testCoreStateVersion(7),
            AndroidRuntimePolicySnapshot(true, listOf(direct), "balanced", "info", 300, 3, 2000, "204", 1024),
            listOf(direct), emptyList(), emptyList(), SHA_OTHER)
    }

    private class Fixture(rowPages: List<List<JSONObject>>, objects: Int = rowPages.flatten().size, pageSchema: Int = 2) : AndroidNativeRouteAuthorityCatalogPort {
        val calls = mutableListOf<String>()
        val pages = linkedMapOf<Int, String>()
        var onCall: (String) -> Unit = {}
        var finalHeader: String? = null
        var header: String
        init {
            var offset = 0
            val descriptors = JSONArray()
            var totalBytes = 0
            rowPages.forEach { rows ->
                val raw = JSONObject().put("schema_version", pageSchema).put("capture_id", CAPTURE).put("offset", offset)
                    .put("rows", JSONArray(rows)).toString()
                val bytes = raw.toByteArray(Charsets.UTF_8)
                descriptors.put(JSONObject().put("offset", offset).put("count", rows.size).put("size_bytes", bytes.size)
                    .put("sha256", "sha256:" + MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it) }))
                pages[offset] = raw
                offset += rows.size
                totalBytes += bytes.size
            }
            header = JSONObject().put("schema_version", 2).put("capture_id", CAPTURE)
                .put("source", JSONObject().put("native_epoch", 3).put("rule_revision", SHA_OTHER).put("proxy_revision", SHA_OTHER))
                .put("loaded_artifact_sha256", "sha256:" + "2".repeat(64)).put("native_runtime_token", "c".repeat(32))
                .put("mode", "rule").put("rule_object_count", objects).put("binding_count", offset).put("complete", true)
                .put("omitted_rule_count", 0).put("total_page_bytes", totalBytes).put("pages", descriptors).toString()
        }
        private fun record(name: String) { calls += name; onCall(name) }
        override fun begin(): String { record("begin"); return header }
        override fun page(captureID: String, offset: Int): String { assertEquals(CAPTURE, captureID); record("page:$offset"); return pages.getValue(offset) }
        override fun validate(captureID: String): String { assertEquals(CAPTURE, captureID); record("validate"); return finalHeader ?: header }
    }

    companion object {
        private val CAPTURE = "a".repeat(32)
        private val SHA_OTHER = "sha256:" + "7".repeat(64)
        private fun row(index: Int, adapter: String = "DIRECT") = JSONObject().put("binding_ordinal", index).put("rule_kind", "Domain").put("rule_value", "example.com").put("rule_descriptor_known", true)
            .put("rule_space", "main").put("rule_index", index)
            .put("rule_fingerprint", "sha256:" + "8".repeat(64)).put("resolution_kind", "concrete_rule")
            .put("original_adapter", adapter).put("adapter_kind", "Direct").put("adapter_is_group", false)
            .put("disposition", "route").put("disabled", false).put("dependencies", JSONArray())
    }
}

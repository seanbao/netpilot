package app.netpilot.android

import app.netpilot.contract.v1.*
import java.io.File
import java.security.MessageDigest
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

/** Original current SQLite backup/restore bytes; recipes stay inert editing data. */
class AndroidScopedProfileRepairInputCoreFixtureTest {
    private val resourceDirectory="/scoped_profile_repair_inputs_core_current"
    private val provenance by lazy {
        JSONObject(requireNotNull(javaClass.getResourceAsStream("$resourceDirectory/provenance.json")).use {it.readBytes().toString(Charsets.UTF_8)})
    }
    private fun pair(label:String):Pair<RequestEnvelope,ByteArray>{
        val directory=System.getenv("NETPILOT_SCOPED_PORTABLE_PB_DIR")
        fun bytes(suffix:String)=if(!directory.isNullOrBlank())File(directory,"$label.$suffix.pb").readBytes()
            else requireNotNull(javaClass.getResourceAsStream("$resourceDirectory/$label.$suffix.pb")).use{it.readBytes()}.also {raw ->
                val files=provenance.getJSONArray("files")
                val entry=(0 until files.length()).map(files::getJSONObject).single {it.getString("name")=="$label.$suffix.pb"}
                assertEquals(entry.getLong("bytes"),raw.size.toLong())
                assertEquals(entry.getString("sha256"),MessageDigest.getInstance("SHA-256").digest(raw).joinToString("") {"%02x".format(it)})
            }
        val request=RequestEnvelope.parseFrom(bytes("request"))
        if (directory.isNullOrBlank()) {
            val capture = CapturedFixtureReplay.load(javaClass, "scoped_profile_repair_inputs_core_current", label)
            assertEquals(capture.request, request)
            assertArrayEquals(capture.responseBytes, bytes("response"))
            assertEquals(provenance.getString("schema"), request.schemaFingerprint)
        } else assertEquals(SchemaMetadata.SCHEMA_FINGERPRINT, request.schemaFingerprint)
        return request to bytes("response")
    }
    @Test fun `historical portable scoped envelopes remain rejected without header repair`() {
        var invalidRequests = 0
        var incompatibleResponses = 0
        for (label in listOf("initial-lifecycle", "export", "restore-preview", "restore", "restored-lifecycle", "page-first", "page-second",
                "delete", "delete-query-reopened", "delete-replay", "page-after-delete", "after-delete-lifecycle", "stale-delete-query",
                "page-unfenced", "page-stale", "stale-restore", "stale-delete")) {
            val stem = "/scoped_profile_repair_inputs_core/$label"
            val request = requireNotNull(javaClass.getResourceAsStream("$stem.request.pb")).use { RequestEnvelope.parseFrom(it) }
            val bytes = requireNotNull(javaClass.getResourceAsStream("$stem.response.pb")).use { it.readBytes() }
            val response = ResponseEnvelope.parseFrom(bytes)
            assertNotEquals(SchemaMetadata.SCHEMA_FINGERPRINT, request.schemaFingerprint)
            assertNotEquals(SchemaMetadata.SCHEMA_FINGERPRINT, response.schemaFingerprint)
            assertEquals(request.schemaFingerprint, response.schemaFingerprint)
            assertEquals(request.requestId, response.requestId)
            var forwards = 0
            try {
                AndroidCoreControlV1RuntimeOperations({}, { sent ->
                    forwards += 1
                    assertEquals(request, RequestEnvelope.parseFrom(sent))
                    bytes
                }, {}).execute(request)
                fail("$label historical envelope must not be consumed")
            } catch (error: AndroidControlV1OperationException) {
                assertEquals("$label invalid request must not be forwarded", 0, forwards)
                assertEquals(ErrorCode.ERROR_CODE_INVALID_ARGUMENT, error.code)
                assertEquals(ErrorOrigin.ERROR_ORIGIN_TRANSPORT, error.origin)
                assertTrue(error.violations.isNotEmpty())
                invalidRequests += 1
            } catch (error: AndroidControlV1ProviderDataException) {
                assertEquals("$label valid request must be forwarded exactly once", 1, forwards)
                assertEquals("schema_fingerprint", error.field)
                assertEquals("Core response schema fingerprint does not match the host", error.message)
                incompatibleResponses += 1
            }
        }
        assertTrue("old invalid requests are rejected before transport", invalidRequests > 0)
        assertTrue("old response headers are rejected after transport", incompatibleResponses > 0)
    }
    @Test fun `actual tagged backup restore pages and reopened deletion keep scope recipe without consent`() {
        for(label in listOf("initial-lifecycle","export","restore-preview","restore","restored-lifecycle","page-first","page-second","delete","delete-query-reopened","delete-replay","page-after-delete","after-delete-lifecycle","stale-delete-query")) {
            val(request,bytes)=pair(label);val expected=ResponseEnvelope.parseFrom(bytes)
            val external = System.getenv("NETPILOT_SCOPED_PORTABLE_PB_DIR")
            val captured = if (external.isNullOrBlank()) CapturedFixtureReplay.load(javaClass, "scoped_profile_repair_inputs_core_current", label) else null
            if (captured != null && request.execute.hasPreviewProfileUpdate()) {
                // Frozen OP136 is not evidence for R17's new settings preview.
                AndroidDailyCoreValidation.request(request.execute)
                AndroidDailyCoreValidation.result(request.execute, expected.execute)
                assertFalse(expected.execute.previewProfileUpdate.hasCandidateSettings())
                continue
            }
            val transport = captured?.currentTransport()
            val currentRequest = transport?.request ?: request
            val currentResponseBytes = transport?.responseBytes ?: bytes
            val actual=AndroidCoreControlV1RuntimeOperations({}, { sent -> assertEquals(currentRequest,RequestEnvelope.parseFrom(sent));currentResponseBytes },{}).execute(currentRequest)
            assertEquals(expected.execute,actual)
            if(request.hasMutationRef())assertEquals(request.mutationRef.payloadFingerprint,AndroidControlV1MutationCanonicalizer.canonicalize(request.execute).fingerprint)
            if(actual.hasReadProfileRepairInputs())actual.readProfileRepairInputs.inputsList.forEach{assertTrue(it.hasScopedRecipe());assertTrue(it.selectedPath.isEmpty());AndroidProfileRepairInputValidation.input(it)}
        }
    }
    @Test fun `scoped recipe cannot borrow a legacy path or a changed port or provider role`() {
        val input=ResponseEnvelope.parseFrom(pair("page-first").second).execute.readProfileRepairInputs.inputsList.first()
        assertTrue(input.hasScopedRecipe())
        for(bad in listOf(input.toBuilder().setSelectedPath("DIRECT"),input.toBuilder().setTarget(input.target.toBuilder().setProtocol("udp")),
            input.toBuilder().setScopedRecipe(input.scopedRecipe.toBuilder().setNestedBehavior("flattened_leaf")),
            input.toBuilder().setScopedRecipe(input.scopedRecipe.toBuilder().setFirstMember(input.scopedRecipe.firstMember.toBuilder().setSourceKind("provider").clearProviderName())))) {
            assertThrows(AndroidControlV1ProviderDataException::class.java){AndroidProfileRepairInputValidation.input(bad.build())}
        }
    }
}

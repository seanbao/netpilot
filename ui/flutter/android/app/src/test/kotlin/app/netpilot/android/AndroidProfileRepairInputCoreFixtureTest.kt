package app.netpilot.android

import app.netpilot.contract.v1.*
import java.io.File
import java.nio.channels.FileChannel
import java.nio.file.Files
import java.nio.file.StandardOpenOption
import org.junit.Assert.*
import org.junit.Test

/** Actual Core SQLite bytes consumed by Android validation; not a VPN test. */
class AndroidProfileRepairInputCoreFixtureTest {
    private fun captured(label: String) = CapturedFixtureReplay.load(javaClass, "profile_repair_input_core_current", label)
    private fun pair(label: String): Pair<RequestEnvelope, ByteArray> = captured(label).let { it.request to it.responseBytes }

    @Test fun `historical portable legacy envelopes remain rejected without header repair`() {
        var invalidRequests = 0
        var incompatibleResponses = 0
        for (label in listOf("initial-lifecycle", "export", "restore-preview", "restore", "restored-lifecycle", "page-first", "page-second",
                "delete", "delete-query-reopened", "delete-replay", "page-after-delete", "after-delete-lifecycle", "stale-delete-query",
                "page-unfenced", "page-stale", "stale-restore", "stale-delete")) {
            val stem = "/profile_repair_input_core/$label"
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
    @Test fun `actual Core restore read delete and reopened journal cross Android boundary`() {
        for(label in listOf("initial-lifecycle","export","restore-preview","restore","restored-lifecycle","page-first","page-second",
                "delete","delete-query-reopened","delete-replay","page-after-delete","after-delete-lifecycle","stale-delete-query")) {
            val capture = captured(label)
            val request = capture.request
            val response = capture.response
            if (request.execute.hasPreviewProfileUpdate()) {
                // Historical OP136 body only. It lacks R17 settings summary and
                // must not be relabeled as a current preview/UI capture.
                AndroidDailyCoreValidation.request(request.execute)
                AndroidDailyCoreValidation.result(request.execute, response.execute)
                assertFalse(response.execute.previewProfileUpdate.hasCandidateSettings())
                continue
            }
            val transport = capture.currentTransport()
            val actual = AndroidCoreControlV1RuntimeOperations({}, { sent -> assertEquals(transport.request,RequestEnvelope.parseFrom(sent));transport.responseBytes }, {}).execute(transport.request)
            assertEquals(response.execute,actual)
            if(request.hasMutationRef()) assertEquals(request.mutationRef.payloadFingerprint,AndroidControlV1MutationCanonicalizer.canonicalize(request.execute).fingerprint)
        }
        val deleted = pair("delete").first.mutationRef
        assertThrows(IllegalArgumentException::class.java) { deleted.committedCoreMutationRef() }
    }

    @Test fun `malformed pages and old confirmation are rejected before consumption`() {
        val (request,bytes)=pair("page-second")
        val response=ResponseEnvelope.parseFrom(bytes).execute
        for(wrong in listOf(
            response.readProfileRepairInputs.toBuilder().setInputsRevision("sha256:"+"a".repeat(64)).build(),
            response.readProfileRepairInputs.toBuilder().setConfigurationRevision("sha256:"+"a".repeat(64)).build(),
            response.readProfileRepairInputs.toBuilder().setComplete(false).build(),
            response.readProfileRepairInputs.toBuilder().addInputs(response.readProfileRepairInputs.inputsList.first()).build())) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidProfileRepairInputValidation.result(request.execute,response.toBuilder().setReadProfileRepairInputs(wrong).build())
            }
        }
        for(label in listOf("page-unfenced","page-stale","stale-restore","stale-delete")) {
            val (r,b)=pair(label)
            assertThrows(Exception::class.java) { AndroidCoreControlV1RuntimeOperations({}, { b }, {}).execute(r) }
        }
    }

    @Test fun `delete intent survives private file reopen and exact acknowledgement`() {
        val request=pair("delete").first
        val input=ResponseEnvelope.parseFrom(pair("page-first").second).execute.readProfileRepairInputs.inputsList.first()
        val intent=TargetOperationIntent.newBuilder().setIntentId("toi1_"+"b".repeat(32)).setCreatedUnixMs(request.mutationRef.createdUnixMs)
            .setProfileRepairInputDelete(PendingProfileRepairInputDeleteIntent.newBuilder().setCommand(request.execute.deleteProfileRepairInput)
                .setMutationRef(request.mutationRef).setInput(input)).build()
        val dir=Files.createTempDirectory("restored-input-intent").toFile()
        try {
            val file=File(dir,"private/intent.pb")
            fun store()=AndroidTargetOperationIntentStore(file,nowMs={request.mutationRef.createdUnixMs+60_000},
                syncDirectory={f -> FileChannel.open(f.toPath(),StandardOpenOption.READ).use {it.force(true)}})
            val read=TargetOperationIntentRequest.newBuilder().setRead(true).build()
            val before=store().execute(read).snapshot
            val create=TargetOperationIntentRequest.newBuilder().setCreate(CreateTargetOperationIntent.newBuilder().setExpectedRevision(before.revision).setIntent(intent)).build()
            val saved=store().execute(create).snapshot
            assertEquals(intent,store().execute(read).snapshot.intent)
            assertEquals(saved,store().execute(create).snapshot)
            val delete=TargetOperationIntentRequest.newBuilder().setDelete(DeleteTargetOperationIntent.newBuilder().setExpectedRevision(saved.revision)
                .setExpectedIntentId(intent.intentId).setExpectedIntentSha256(AndroidTargetOperationIntentStore.intentSHA256(intent))).build()
            val empty=store().execute(delete).snapshot
            assertFalse(empty.hasIntent());assertEquals(empty,store().execute(read).snapshot)
            assertThrows(IllegalStateException::class.java) {store().execute(create)}
        } finally {dir.deleteRecursively()}
    }
}

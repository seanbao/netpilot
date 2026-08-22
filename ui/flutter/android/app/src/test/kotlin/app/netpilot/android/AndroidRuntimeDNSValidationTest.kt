package app.netpilot.android

import app.netpilot.contract.v1.*
import java.io.File
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import org.junit.Test

class AndroidRuntimeDNSValidationTest {
    @Test fun `historical report revision and original artifact remain distinct from current desired configuration`() {
        val request = request()
        val response = page()
        AndroidRuntimeDNSValidation.request(request)
        AndroidRuntimeDNSValidation.result(request, response)
        val record = response.readRuntimeDnsEvidence.recordsList.single()
        assertNotEquals(record.reportScope.configurationRevision, response.readRuntimeDnsEvidence.configurationRevision)
        assertEquals(AndroidDNSCaptureTest.source().artifactSHA256, record.event.source.artifactSha256)
    }
    @Test fun `raw capture mismatch and executable history labels are rejected`() {
        val original = page().readRuntimeDnsEvidence
        val record = original.recordsList.single()
        for (bad in listOf(
            original.toBuilder().setHistoricalScopeOnly(false),
            original.toBuilder().setRecords(0, record.toBuilder().setEvent(record.event.toBuilder()
                .setSource(record.event.source.toBuilder().setCaptureId("f".repeat(32))))),
            original.toBuilder().setComplete(false),
            original.toBuilder().setTotalRetainedRecords(257),
            original.toBuilder().setRecords(0, record.toBuilder().setContentSha256("a".repeat(64))),
            original.toBuilder().setRecords(0, record.toBuilder().setContentSha256("sha256:" + "a".repeat(63))),
            original.toBuilder().setRecords(0, record.toBuilder().setContentSha256("sha256:" + "A".repeat(64))),
            original.toBuilder().setRecords(0, record.toBuilder().setContentSha256("sha512:" + "a".repeat(64))),
        )) assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidRuntimeDNSValidation.result(request(), ExecuteResponse.newBuilder().setReadRuntimeDnsEvidence(bad).build())
        }
    }
    @Test fun `actual Core DNS mapper packet retains current headers and prefixed content hash`() {
        val directory = System.getenv("NETPILOT_DNS_CORE_FIXTURE_DIR")
        assumeTrue("actual Core DNS mapper packet must be supplied; this is not Native or device proof", directory != null)
        val requestFile = File(directory!!, "read.request.pb")
        val responseFile = File(directory, "read.response.pb")
        val requestBytes = requestFile.readBytes()
        val responseBytes = responseFile.readBytes()
        val request = RequestEnvelope.parseFrom(requestBytes)
        val response = ResponseEnvelope.parseFrom(responseBytes)
        assertEquals(1, request.protocolVersion)
        assertEquals(1, response.protocolVersion)
        assertEquals(SchemaMetadata.SCHEMA_FINGERPRINT, request.schemaFingerprint)
        assertEquals(request.schemaFingerprint, response.schemaFingerprint)
        assertEquals(request.requestId, response.requestId)
        assertFalse(request.hasMutationRef())
        assertFalse(response.hasError())
        assertTrue(request.hasExecute() && response.hasExecute())
        assertEquals(ExecuteRequest.OperationCase.READ_RUNTIME_DNS_EVIDENCE, request.execute.operationCase)
        assertEquals(ExecuteResponse.ResultCase.READ_RUNTIME_DNS_EVIDENCE, response.execute.resultCase)
        AndroidRuntimeDNSValidation.request(request.execute)
        AndroidRuntimeDNSValidation.result(request.execute, response.execute)
        val page = response.execute.readRuntimeDnsEvidence
        val row = page.recordsList.single()
        assertEquals("configured_resolver_result", row.evidenceClass)
        assertTrue(Regex("sha256:[0-9a-f]{64}").matches(row.contentSha256))
        assertEquals(row.reportScope.currentCaptureSource, row.event.source)
        assertTrue(page.historicalScopeOnly)
        assertEquals(4L, page.bufferSnapshotsList.single().snapshot.droppedCapacity)
        val bare = row.contentSha256.removePrefix("sha256:")
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidRuntimeDNSValidation.result(request.execute, response.execute.toBuilder().setReadRuntimeDnsEvidence(
                page.toBuilder().setRecords(0, row.toBuilder().setContentSha256(bare))).build())
        }
        assertArrayEquals(requestBytes, requestFile.readBytes())
        assertArrayEquals(responseBytes, responseFile.readBytes())
    }
    private fun request() = ExecuteRequest.newBuilder().setReadRuntimeDnsEvidence(ReadRuntimeDNSEvidenceRequest.newBuilder()
        .setFirstPage(RuntimeDNSEvidenceFirstPage.newBuilder().setProfileId("profile-dns").setPageSize(8))).build()
    private fun page(): ExecuteResponse {
        val source = AndroidDNSCaptureTest.source().toProto()
        val scope = RuntimeDNSReportScope.newBuilder().setProfileId("profile-dns").setConfigurationRevision("sha256:" + "1".repeat(64)).setCurrentCaptureSource(source)
        val record = RuntimeDNSRetainedRecord.newBuilder().setReportScope(scope)
            .setEvent(RuntimeDNSEvent.newBuilder().setSource(source).setSchemaVersion(1).setOperationId("dns:one")
                .setStage("completed").setPhase("dns_exchange").setStartedUnixNs(1000000).setEndedUnixNs(2000000).setObservedUnixNs(2000000)
                .setOutcome("failed").setResponseCode(-1))
            .setContentSha256("sha256:" + "a".repeat(64)).setEvidenceClass("configured_resolver_result").setRetainedAtUnixMs(2)
            .setBufferEpoch("e".repeat(32)).setBatchToken("${"e".repeat(32)}:1:1").setSequence(1)
        return ExecuteResponse.newBuilder().setReadRuntimeDnsEvidence(ReadRuntimeDNSEvidenceResponse.newBuilder()
            .setProfileId("profile-dns").setSourceStateVersion(testCoreStateVersionProto(9)).setConfigurationRevision("sha256:" + "2".repeat(64))
            .addRecords(record).setSnapshotId("dns1_snapshot").setSnapshotUnixMs(3).setTotalRetainedRecords(1)
            .setComplete(true).setRecordLimit(256).setRetentionMs(300000).setHistoricalScopeOnly(true)).build()
    }
}

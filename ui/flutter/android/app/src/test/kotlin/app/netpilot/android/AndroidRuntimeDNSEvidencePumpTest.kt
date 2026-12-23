package app.netpilot.android

import app.netpilot.contract.v1.*
import java.io.IOException
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class AndroidRuntimeDNSEvidencePumpTest {
    @Test fun `mixed owner and intermediate DNS rows receive explicit receipts before whole ack`() {
        val f = Fixture(listOf(event(1, source = AndroidDNSCaptureTest.source().copy(ownerEpoch = "rm1:" + "b".repeat(32) + ":1")), event(2, "started"), event(3)))
        assertTrue(f.drain())
        assertEquals(1, f.native.acks)
        assertEquals(listOf("rejected", "ignored", "accepted"), f.receipts.single().receiptsList.map { it.disposition })
        assertEquals(1L, f.pump.status().nativeDropped["capacity"])
        assertEquals(3L, f.pump.status().acknowledgedItems)
    }
    @Test fun `uncertain write freezes entire bytes capture scope and native batch while ack retries independently`() {
        val f = Fixture(listOf(event(1)))
        f.failAt = 1
        assertThrows(IOException::class.java) { f.drain() }
        val original = f.scope
        f.scope = f.scope.toBuilder().setConfigurationRevision("sha256:" + "d".repeat(64)).build()
        f.native.failAck = true
        assertThrows(IOException::class.java) { f.drain() }
        assertArrayEquals(f.wires[0], f.wires[1])
        assertEquals(original, f.requests.last().execute.reportRuntimeDnsEvidence.reportScope)
        assertEquals(1, f.scopeReads)
        assertTrue(f.drain())
        assertEquals(2, f.requests.size)
        assertEquals(2, f.native.acks)
    }
    @Test fun `multi envelope batch never acknowledges a committed prefix`() {
        val f = Fixture((1..78).map { event(it) })
        assertFalse(f.drain())
        assertEquals(0, f.native.acks)
        f.failAt = 2
        assertThrows(IOException::class.java) { f.drain() }
        assertEquals(0, f.native.acks)
        assertFalse(f.drain())
        assertTrue(f.drain())
        assertEquals(1, f.native.acks)
        assertEquals(listOf(32, 32, 32, 14), f.requests.map { it.execute.reportRuntimeDnsEvidence.entriesCount })
        assertTrue(f.requests.all { it.serializedSize < AndroidControlV1Dispatcher.MAX_REQUEST_BYTES })
        assertArrayEquals(f.wires[1], f.wires[2])
        assertEquals((1L..78L).toList(), f.requests.filterIndexed { index, _ -> index != 1 }
            .flatMap { it.execute.reportRuntimeDnsEvidence.entriesList }.map { it.sequence })
        assertEquals(78L, f.pump.status().acknowledgedItems)
    }
    @Test fun `packs the maximum schema permitted rows and freezes one buffer identity`() {
        val f = Fixture((1..128).map { event(it) })
        repeat(3) {
            assertFalse(f.drain())
            assertEquals(0, f.native.acks)
        }
        assertTrue(f.drain())
        val chunks = f.requests.map { it.execute.reportRuntimeDnsEvidence }
        assertEquals(List(4) { 32 }, chunks.map { it.entriesCount })
        assertEquals(1, chunks.map { it.bufferSnapshot }.distinct().size)
        assertEquals((1L..128L).toList(), chunks.flatMap { it.entriesList }.map { it.sequence })
        assertTrue(f.requests.all { it.serializedSize < AndroidControlV1Dispatcher.MAX_REQUEST_BYTES })
        assertEquals(1, f.native.acks)
    }
    @Test fun `only an explicit Core deadline permits envelope renewal`() {
        val f = Fixture(listOf(event(1)))
        f.deadline = true
        assertThrows(AndroidControlV1OperationException::class.java) { f.drain() }
        f.now += 10_000
        assertTrue(f.drain())
        assertNotEquals(f.requests[0].requestId, f.requests[1].requestId)
        assertEquals(f.requests[0].execute, f.requests[1].execute)
    }
    @Test fun `stop after commit leaves native queue intact for successor explicit rejections`() {
        val f = Fixture(listOf(event(1)))
        f.afterResponse = { f.current = false }
        assertFalse(f.drain())
        assertEquals(0, f.native.acks)
        f.current = true
        f.afterResponse = {}
        f.provenance = f.provenance.copy(producer = f.provenance.producer.copy(opaqueID = "rm1:" + "b".repeat(32)))
        val source = AndroidDNSCaptureTest.source().copy(ownerEpoch = "rm1:" + "b".repeat(32) + ":1", captureID = "f".repeat(32))
        f.scope = f.scope.toBuilder().setCurrentCaptureSource(source.toProto()).build()
        f.pump = AndroidRuntimeDNSEvidencePump(f.core)
        assertTrue(f.drain())
        assertEquals("source_capture_mismatch", f.receipts.last().receiptsList.single().reasonCode)
        assertEquals(1, f.native.acks)
    }
    @Test fun `malformed per sequence receipt or changed frozen source never consumes telemetry`() {
        for (corrupt in listOf<(ReportRuntimeDNSEvidenceResponse.Builder) -> Unit>(
            { it.setAcceptedCount(99) },
            { it.setReceipts(0, it.getReceipts(0).toBuilder().setSequence(9)) },
            { it.setReportScope(it.reportScope.toBuilder().setConfigurationRevision("sha256:" + "f".repeat(64))) },
            { it.setBufferSnapshot(it.bufferSnapshot.toBuilder().setDroppedCapacity(0)) },
        )) {
            val f = Fixture(listOf(event(1)))
            f.corrupt = corrupt
            assertThrows(IllegalArgumentException::class.java) { f.drain() }
            assertEquals(0, f.native.acks)
        }
    }
    @Test fun `empty queue loss snapshots persist once without native ack or fabricated events`() {
        val f = Fixture(emptyList())
        f.failAt = 1
        assertThrows(IOException::class.java) { f.drain() }
        assertTrue(f.drain())
        assertArrayEquals(f.wires[0], f.wires[1])
        assertEquals(0, f.native.acks)
        assertEquals(0, f.requests.last().execute.reportRuntimeDnsEvidence.entriesCount)
        assertEquals(1L, f.requests.last().execute.reportRuntimeDnsEvidence.bufferSnapshot.droppedCapacity)
        assertTrue(f.drain())
        assertEquals(2, f.requests.size)
        assertEquals(0L, f.pump.status().acceptedItems)
    }
    @Test fun `idle polls maintain capture without reloading Core scope or reporting unchanged losses`() {
        val f = Fixture(emptyList())
        assertTrue(f.drain())
        repeat(40) { assertTrue(f.drain()) }
        assertEquals(41, f.captureReads)
        assertEquals(1, f.scopeReads)
        assertEquals(1, f.requests.size)
        assertEquals(0, f.native.acks)
        assertEquals(listOf("capture", "native", "scope"), f.preparation.take(3))

        f.scope = f.scope.toBuilder().setCurrentCaptureSource(
            f.scope.currentCaptureSource.toBuilder().setCaptureId("f".repeat(32)),
        ).build()
        assertTrue(f.drain())
        assertEquals(42, f.captureReads)
        assertEquals(1, f.scopeReads)
        f.native.events = listOf(event(1))
        assertTrue(f.drain())
        assertEquals(2, f.scopeReads)
        assertEquals(f.scope, f.requests.last().execute.reportRuntimeDnsEvidence.reportScope)
        assertEquals("source_capture_mismatch", f.receipts.last().receiptsList.single().reasonCode)
        assertEquals(1, f.native.acks)
    }
    @Test fun `changed empty loss counters and buffer epoch each retain a fresh durable report`() {
        val f = Fixture(emptyList())
        assertTrue(f.drain())
        f.native.droppedCapacity++
        assertTrue(f.drain())
        assertEquals(2L, f.requests.last().execute.reportRuntimeDnsEvidence.bufferSnapshot.droppedCapacity)
        f.native.epoch = "a".repeat(32)
        assertTrue(f.drain())
        assertEquals(f.native.epoch, f.requests.last().execute.reportRuntimeDnsEvidence.bufferSnapshot.bufferEpoch)
        assertEquals(3, f.scopeReads)
        assertEquals(3, f.requests.size)
        assertEquals(0, f.native.acks)
    }
    @Test fun `idle shortcut cannot bypass revoked capture or a Stop during native read`() {
        val f = Fixture(emptyList())
        assertTrue(f.drain())
        f.captureCurrent = false
        f.preparation.clear()
        assertFalse(f.drain())
        assertEquals(listOf("capture"), f.preparation)
        f.captureCurrent = true
        f.native.afterRead = { f.current = false }
        assertFalse(f.drain())
        assertEquals(1, f.scopeReads)
        assertEquals(1, f.requests.size)
        assertEquals(0, f.native.acks)
    }
    @Test fun `unavailable scope never acknowledges or forgets a newly read batch`() {
        val f = Fixture(listOf(event(1)))
        f.scopeAvailable = false
        assertFalse(f.drain())
        assertEquals(0, f.native.acks)
        assertEquals(0, f.requests.size)
        f.scopeAvailable = true
        assertTrue(f.drain())
        assertEquals(2, f.captureReads)
        assertEquals(1, f.native.acks)
        assertEquals(1L, f.pump.status().acknowledgedItems)
    }
    @Test fun `duplicate keys and malformed source cannot be normalized into another event`() {
        val f = Fixture(listOf(event(1)))
        val raw = f.native.read(128)
        assertThrows(IllegalArgumentException::class.java) { AndroidNativeDNSBatch.decode(raw.replace("\"schema_version\":1", "\"schema_version\":1,\"schema_version\":1")) }
        assertThrows(IllegalArgumentException::class.java) { AndroidNativeDNSBatch.decode(raw.replace("dns-network-v1:1:2:dns:3", "dns-network-v1:1:2:dns:4")) }
    }

    private class Fixture(events: List<JSONObject>) {
        val native = Native(events)
        var provenance = AndroidDNSCaptureTest.provenance()
        var scope = RuntimeDNSReportScope.newBuilder().setProfileId(provenance.profileID)
            .setConfigurationRevision("sha256:" + "c".repeat(64)).setCurrentCaptureSource(AndroidDNSCaptureTest.source().toProto()).build()
        var scopeReads = 0
        var captureReads = 0
        var captureCurrent = true
        var scopeAvailable = true
        val preparation = mutableListOf<String>()
        var current = true
        var now = 1_800_000_000_000L
        var failAt = 0
        var deadline = false
        var afterResponse: () -> Unit = {}
        var corrupt: (ReportRuntimeDNSEvidenceResponse.Builder) -> Unit = {}
        val wires = mutableListOf<ByteArray>()
        val requests = mutableListOf<RequestEnvelope>()
        val receipts = mutableListOf<ReportRuntimeDNSEvidenceResponse>()
        var sequence = 0
        val client = AndroidHostInternalCoreClient({}, { bytes ->
            wires += bytes.copyOf()
            val envelope = RequestEnvelope.parseFrom(bytes)
            requests += envelope
            if (requests.size == failAt) throw IOException("uncertain")
            val response = ResponseEnvelope.newBuilder().setProtocolVersion(envelope.protocolVersion)
                .setSchemaFingerprint(envelope.schemaFingerprint).setRequestId(envelope.requestId).setCompletedUnixMs(now)
            if (deadline) {
                deadline = false
                response.setError(StructuredError.newBuilder().setCode(ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED)
                    .setOrigin(ErrorOrigin.ERROR_ORIGIN_CORE).setMessage("expired"))
            } else {
                val batch = envelope.execute.reportRuntimeDnsEvidence
                val receipt = ReportRuntimeDNSEvidenceResponse.newBuilder().setReportScope(batch.reportScope)
                    .setProvenance(batch.provenance).setEvidenceBatchId(batch.evidenceBatchId).setBufferSnapshot(batch.bufferSnapshot)
                    .setSourceStateVersion(testCoreStateVersionProto(9)).setConfigurationRevision("sha256:" + "c".repeat(64))
                batch.entriesList.forEach { entry ->
                    val (disposition, reason) = when {
                        entry.event.source != batch.reportScope.currentCaptureSource -> "rejected" to "source_capture_mismatch"
                        entry.event.stage == "started" -> "ignored" to "intermediate_stage"
                        else -> "accepted" to "phase_fact_only"
                    }
                    receipt.addReceipts(RuntimeDNSEventReceipt.newBuilder().setSequence(entry.sequence).setOperationId(entry.event.operationId)
                        .setStage(entry.event.stage).setDisposition(disposition).setReasonCode(reason))
                }
                receipt.setAcceptedCount(receipt.receiptsList.count { it.disposition == "accepted" })
                    .setRejectedCount(receipt.receiptsList.count { it.disposition == "rejected" })
                    .setIgnoredCount(receipt.receiptsList.count { it.disposition == "ignored" })
                corrupt(receipt)
                receipts += receipt.build()
                response.setExecute(ExecuteResponse.newBuilder().setReportRuntimeDnsEvidence(receipt))
            }
            afterResponse()
            response.build().toByteArray()
        }, nowMs = { now }, requestID = { "dns-test:${++sequence}" }, maxAttempts = 1)
        val core = object : AndroidRuntimeDNSEvidencePort {
            override fun prepareDNSEvidence(provenance: AndroidRuntimeEvidenceProvenance, scope: RuntimeDNSReportScope,
                buffer: RuntimeDNSBufferSnapshot, entries: List<RuntimeDNSBufferedEvent>, batchID: String) =
                client.prepareRuntimeDNSEvidence(provenance, scope, buffer, entries, batchID)
        }
        var pump = AndroidRuntimeDNSEvidencePump(core)
        init { native.beforeRead = { preparation += "native" } }
        fun drain() = pump.drain(native, provenance,
            prepareScope = { preparation += "scope"; scopeReads++; scope.takeIf { scopeAvailable } },
            isCurrent = { current },
            prepareCapture = { preparation += "capture"; captureReads++; captureCurrent })
    }
    private class Native(var events: List<JSONObject>) : AndroidNativeDNSPort {
        var acks = 0
        var failAck = false
        var epoch = EPOCH
        var droppedCapacity = 1L
        var beforeRead: () -> Unit = {}
        var afterRead: () -> Unit = {}
        override fun read(limit: Int): String {
            beforeRead()
            return encoded().also { afterRead() }
        }
        private fun encoded() = JSONObject().put("buffer_epoch", epoch).put("batch_token", if (events.isEmpty()) "" else "$epoch:1:${events.size}")
            .put("first_sequence", if (events.isEmpty()) 0 else 1).put("last_sequence", events.size)
            .put("entries", JSONArray(events.mapIndexed { index, event -> JSONObject().put("sequence", index + 1).put("observation", event) }))
            .put("status", JSONObject().put("buffer_epoch", epoch).put("capacity", 512).put("max_batch_bytes", 256 * 1024)
                .put("retained", events.size).put("acknowledged_through", 0).put("last_sequence", events.size).put("offered", events.size + 1)
                .put("pending_batch", events.isNotEmpty()).put("evidence_kind", "native_dns_and_pre_match_facts_only")
                .put("dropped", JSONObject().put("capacity", droppedCapacity).put("contended", 0).put("invalid", 0).put("sequence_exhausted", 0))).toString()
        override fun acknowledge(encoded: String): String {
            acks++
            assertEquals("$epoch:1:${events.size}", JSONObject(encoded).getString("batch_token"))
            assertEquals(events.size.toLong(), JSONObject(encoded).getLong("last_sequence"))
            if (failAck) { failAck = false; throw IOException("uncertain ack") }
            return """{"buffer_epoch":"$epoch","acknowledged_through":${events.size},"replayed":${acks > 1}}"""
        }
        override fun status() = JSONObject(encoded()).getJSONObject("status").toString()
    }
    companion object {
        private val EPOCH = "e".repeat(32)
        private fun event(id: Int, stage: String = "completed", source: AndroidDNSCaptureSource = AndroidDNSCaptureTest.source()): JSONObject =
            JSONObject(source.json()).put("schema_version", 1).put("operation_id", "dns:$id").put("stage", stage)
                .put("phase", "dns_exchange").put("host", "target.controlled.test")
                .put("started_unix_ns", 1_800_000_000_000_000_000L).put("observed_unix_ns", 1_800_000_000_001_000_000L)
                .put("ended_unix_ns", if (stage == "completed") 1_800_000_000_001_000_000L else 0)
                .put("outcome", if (stage == "completed") "failed" else "pending").put("response_code", -1).put("answer_count", 0)
                .put("response_ttl_known", false).put("response_min_ttl_seconds", 0)
    }
}

package app.netpilot.android

import app.netpilot.contract.v1.*
import java.io.IOException
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class AndroidRuntimeTargetEvidencePumpTest {
    @Test fun `UDP response preserves transport level and actual peer through native reporting`() {
        val source = event(1).put("transport", "udp")
            .put("disposition", "bidirectional_datagram").put("dial_outcome", "returned_packet_connection")
            .put("destination_ip", "2001:db8::10").put("destination_port", 443)
            .put("actual_adapter", "UDP-LEAF").put("adapter_chain", JSONArray(listOf("UDP-LEAF", "GROUP")))
        val fixture = Fixture(listOf(source))
        fixture.corrupt = { response -> response.setReceipts(0, response.getReceipts(0).toBuilder()
            .setReasonCode("matched_datagram_exchange_only")) }
        assertTrue(fixture.drain())
        val reported = fixture.requests.single().execute.reportRuntimeTargetEvidence.eventsList.single()
        assertEquals("udp", reported.transport)
        assertEquals("2001:db8::10", reported.destinationIp)
        assertEquals(443, reported.destinationPort)
        assertEquals("returned_packet_connection", reported.dialOutcome)
        assertEquals("bidirectional_datagram", reported.disposition)
        assertEquals(listOf("UDP-LEAF", "GROUP"), reported.adapterChainList)
        assertEquals(1, fixture.learned.size)
        assertEquals(1, fixture.native.acks)
    }
    @Test fun `finite trial identity survives the native to Core reporting boundary`() {
        val identity = "sha256:" + "a".repeat(64)
        val fixture = Fixture(listOf(event(1).put("transfer_trial_identity_sha256", identity)))
        assertTrue(fixture.drain())
        assertEquals(identity, fixture.pump.status().recentAdmissions.single().event.transferTrialIdentitySha256)
        assertEquals(identity, fixture.requests.single().execute.reportRuntimeTargetEvidence.eventsList.single().transferTrialIdentitySha256)
    }
    @Test fun `persistent facts preserve unsigned identity and acknowledge without refreshing learning`() {
        val source = persistentEvent(1)
            .put("persistent_record_revision", NativeUnsigned("18446744073709551614"))
            .put("persistent_routes_epoch", NativeUnsigned("18446744073709551615"))
        for (duplicate in listOf(false, true)) {
            val fixture = Fixture(listOf(source))
            if (duplicate) fixture.corrupt = { response ->
                response.setAcceptedCount(0).setDuplicateCount(1).setReceipts(0,
                    response.getReceipts(0).toBuilder().setDisposition("duplicate").setReasonCode("persistent_already_recorded"))
            }
            fixture.native.throwAck = 1
            assertThrows(IOException::class.java) { fixture.drain() }
            assertTrue(fixture.drain())
            assertEquals(1, fixture.requests.size)
            assertTrue(fixture.learned.isEmpty())
            val capture = fixture.pump.status().recentAdmissions.single()
            assertEquals(-2L, capture.event.persistentRecordRevision)
            assertEquals(-1L, capture.event.persistentRoutesEpoch)
            assertEquals("persistent", capture.event.routeSelectionKind)
            assertEquals(source.getString("persistent_record_id"), capture.event.persistentRecordId)
            assertEquals(source.getString("persistent_execution_identity_sha256"), capture.event.persistentExecutionIdentitySha256)
            assertEquals("", capture.scopeIdentity)
            assertEquals(0L, capture.scopeEpoch)
            assertEquals(1L, fixture.pump.status().acknowledgedItems)
        }
    }

    @Test fun `temporary facts preserve unsigned identity and acknowledge without refreshing learning`() {
        val source = temporaryEvent(1)
            .put("temporary_record_revision", NativeUnsigned("18446744073709551614"))
            .put("temporary_routes_epoch", NativeUnsigned("18446744073709551615"))
        for (duplicate in listOf(false, true)) {
            val fixture = Fixture(listOf(source))
            if (duplicate) fixture.corrupt = { response ->
                response.setAcceptedCount(0).setDuplicateCount(1).setReceipts(0,
                    response.getReceipts(0).toBuilder().setDisposition("duplicate").setReasonCode("temporary_already_recorded"))
            }
            fixture.native.throwAck = 1
            assertThrows(IOException::class.java) { fixture.drain() }
            assertTrue(fixture.drain())
            assertEquals(1, fixture.requests.size)
            assertTrue(fixture.learned.isEmpty())
            val capture = fixture.pump.status().recentAdmissions.single()
            assertEquals(-2L, capture.event.temporaryRecordRevision)
            assertEquals(-1L, capture.event.temporaryRoutesEpoch)
            assertEquals("temporary", capture.event.routeSelectionKind)
            assertEquals(source.getString("temporary_record_id"), capture.event.temporaryRecordId)
            assertEquals(source.getString("temporary_execution_identity_sha256"), capture.event.temporaryExecutionIdentitySha256)
            assertEquals("", capture.scopeIdentity)
            assertEquals(0L, capture.scopeEpoch)
            assertEquals(1L, fixture.pump.status().acknowledgedItems)
        }
    }

    @Test fun `all three evidence classes keep order and only automatic facts refresh learning`() {
        for (retired in listOf(false, true)) {
            val fixture = Fixture(listOf(persistentEvent(1), event(2), temporaryEvent(3)))
            fixture.retired = retired
            assertTrue(fixture.drain())
            assertEquals(1, fixture.native.acks)
            assertEquals(if (retired) 0 else 1, fixture.learned.size)
            assertEquals(listOf("persistent_dial_fact_only", if (retired) "stale_learning_scope" else "dial_layer_only", "temporary_dial_fact_only"),
                fixture.pump.status().recentAdmissions.map { it.receipt.reasonCode })
        }
    }

    @Test fun `persistent accepted receipts require unmixed exact identity and no learning claim`() {
        for (source in listOf(
            persistentEvent(1).put("persistent_record_id", "prr1:" + "0".repeat(32)),
            persistentEvent(1).put("persistent_record_revision", 3).put("persistent_routes_epoch", 2),
            persistentEvent(1).put("temporary_record_id", "ttr1:" + "b".repeat(32)),
            persistentEvent(1).put("target_scope_epoch", 1),
            persistentEvent(1).put("route_selection_kind", "temporary"),
        )) {
            val fixture = Fixture(listOf(source))
            assertThrows(IllegalArgumentException::class.java) { fixture.drain() }
            assertEquals(0, fixture.native.acks)
        }
        for (change in listOf<(ReportRuntimeTargetEvidenceResponse.Builder) -> Unit>(
            { it.setReceipts(0, it.getReceipts(0).toBuilder().setAcceptedTargetEpoch(1)) },
            { it.setReceipts(0, it.getReceipts(0).toBuilder().setReasonCode("dial_layer_only")) },
        )) {
            val fixture = Fixture(listOf(persistentEvent(1)))
            fixture.corrupt = change
            assertThrows(IllegalArgumentException::class.java) { fixture.drain() }
            assertEquals(0, fixture.native.acks)
        }
    }

    @Test fun `mixed retired learning and temporary use can release one exact batch`() {
        for (retired in listOf(false, true)) {
            val fixture = Fixture(listOf(event(1), temporaryEvent(2)))
            fixture.retired = retired
            assertTrue(fixture.drain())
            assertEquals(1, fixture.native.acks)
            assertEquals(if (retired) 0 else 1, fixture.learned.size)
            assertEquals(listOf(if (retired) "rejected" else "accepted", "accepted"),
                fixture.pump.status().recentAdmissions.map { it.receipt.disposition })
        }
    }

    @Test fun `temporary receipts cannot acknowledge malformed identity or automatic learning`() {
        val invalid = listOf(
            temporaryEvent(1).put("route_selection_kind", "unknown"),
            temporaryEvent(1).put("temporary_record_id", "ttr1:" + "0".repeat(32)),
            temporaryEvent(1).put("temporary_record_revision", 3).put("temporary_routes_epoch", 2),
            temporaryEvent(1).put("plan_identity", "forged"),
            temporaryEvent(1).put("target_scope_epoch", 1),
        )
        for (source in invalid) {
            val fixture = Fixture(listOf(source))
            assertThrows(IllegalArgumentException::class.java) { fixture.drain() }
            assertEquals(0, fixture.native.acks)
        }
        for (corrupt in listOf<(ReportRuntimeTargetEvidenceResponse.Builder) -> Unit>(
            { it.setReceipts(0, it.getReceipts(0).toBuilder().setAcceptedTargetEpoch(1)) },
            { it.setReceipts(0, it.getReceipts(0).toBuilder().setReasonCode("dial_layer_only")) },
        )) {
            val fixture = Fixture(listOf(temporaryEvent(1)))
            fixture.corrupt = corrupt
            assertThrows(IllegalArgumentException::class.java) { fixture.drain() }
            assertEquals(0, fixture.native.acks)
        }
        val automatic = Fixture(listOf(event(1)))
        automatic.corrupt = { it.clearScopeIdentitySha256().clearScopeEpoch() }
        assertThrows(IllegalArgumentException::class.java) { automatic.drain() }
        assertEquals(0, automatic.native.acks)
    }

    @Test fun `validated rejection retains exact hosts TTL source and response before uncertain ack`() {
        val source = event(1).put("host", "www.baidu.com").put("host_source", "hosts")
            .put("host_confidence", "corroborated").put("dns_valid_until_unix_ms", 1_800_000_010_000L)
            .put("original_ip", "183.2.172.177").put("destination_ip", "183.2.172.177")
            .put("catalog_identity_sha256", "sha256:" + "c".repeat(64))
            .put("template_identity_sha256", "sha256:" + "d".repeat(64)).put("rule_space", "main")
            .put("rule_index", 0).put("rule_index_known", true).put("native_epoch", 9007199254740993L)
        val fixture = Fixture(listOf(source))
        fixture.corrupt = { response -> response.setAcceptedCount(0).setRejectedCount(1)
            .setReceipts(0, response.getReceipts(0).toBuilder().setDisposition("rejected").setReasonCode("unverified_target")) }
        fixture.native.throwAck = 1
        assertThrows(IOException::class.java) { fixture.drain() }
        val status = fixture.pump.status()
        val captured = status.recentAdmissions.single()
        assertEquals(fixture.requests.single().execute.reportRuntimeTargetEvidence.eventsList.single(), captured.event)
        assertEquals("unverified_target", captured.receipt.reasonCode)
        assertEquals("rejected", captured.receipt.disposition)
        assertEquals("hosts", captured.event.hostSource)
        assertEquals(1_800_000_010_000L, captured.event.dnsValidUntilUnixMs)
        assertEquals(9007199254740993L, captured.event.nativeEpoch)
        assertEquals(fixture.receipts.single().configurationRevision, captured.configurationRevision)
        assertEquals(fixture.receipts.single().scopeIdentitySha256, captured.scopeIdentity)
        assertEquals(-1L, captured.scopeEpoch)
        assertEquals(9L, captured.stateVersion.generation)
        assertEquals(0L, status.acknowledgedItems)
        assertEquals(1L, status.rejectedItems)
        assertTrue(fixture.drain())
        assertEquals(1, fixture.requests.size)
        assertEquals(status.recentAdmissions, fixture.pump.status().recentAdmissions)
        assertEquals(0L, fixture.pump.status().admissionDroppedByCapacity)
        assertTrue(fixture.learned.isEmpty())
    }

    @Test fun `admission snapshot is bounded immutable and does not read or acknowledge native`() {
        val fixture = Fixture((1..40).map { event(it) })
        assertTrue(fixture.drain())
        val snapshot = fixture.pump.status()
        assertEquals((25..40).map { "attempt-$it" }, snapshot.recentAdmissions.map { it.event.attemptId })
        assertEquals(24L, snapshot.admissionDroppedByCapacity)
        assertEquals(0L, snapshot.admissionOmittedByError)
        assertThrows(UnsupportedOperationException::class.java) {
            (snapshot.recentAdmissions as MutableList<AndroidRuntimeTargetAdmission>).clear()
        }
        val reads = fixture.native.reads
        repeat(100) { assertSame(snapshot, fixture.pump.status()) }
        assertEquals(reads, fixture.native.reads)
        assertEquals(1, fixture.native.acks)
        assertEquals(40L, snapshot.acknowledgedItems)
    }

    @Test fun `diagnostic capture exceptions and URL identities cannot affect reporting or ack`() {
        val failure = Fixture(listOf(event(1)))
        failure.pump = AndroidRuntimeTargetEvidencePump(failure.core, captureAdmission = { _, _, _ ->
            throw IllegalStateException("optional diagnostic failed")
        })
        assertTrue(failure.drain())
        assertEquals(1, failure.native.acks)
        assertEquals(1L, failure.pump.status().acceptedItems)
        assertEquals(1L, failure.pump.status().admissionOmittedByError)
        assertTrue(failure.pump.status().recentAdmissions.isEmpty())
        assertEquals(1, failure.learned.size)

        val malformed = Fixture(listOf(event(1).put("host", "https://user:private-token@example.test/path")))
        assertTrue(malformed.drain())
        assertEquals(1, malformed.native.acks)
        assertTrue(malformed.pump.status().recentAdmissions.isEmpty())
        assertEquals(1L, malformed.pump.status().admissionOmittedByError)
        assertFalse(malformed.pump.status().toString().contains("private-token"))
    }

    @Test fun `concurrent diagnostic readers see frozen snapshots and new pump starts empty`() {
        val fixture = Fixture((1..20).map { event(it) })
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        fixture.pump = AndroidRuntimeTargetEvidencePump(fixture.core, captureAdmission = { event, receipt, response ->
            if (event.attemptId == "attempt-10") {
                entered.countDown()
                check(release.await(2, TimeUnit.SECONDS))
            }
            AndroidRuntimeTargetAdmission(event, receipt, response.batchID, response.stateVersion,
                response.configurationRevision, response.scopeIdentity, response.scopeEpoch)
        })
        var completed = false
        val thread = Thread { completed = fixture.drain() }
        thread.start()
        assertTrue(entered.await(2, TimeUnit.SECONDS))
        val old = fixture.pump.status()
        repeat(100) { assertTrue(fixture.pump.status().recentAdmissions.isEmpty()) }
        release.countDown()
        thread.join(2_000)
        assertFalse(thread.isAlive)
        assertTrue(completed)
        assertTrue(old.recentAdmissions.isEmpty())
        assertEquals(16, fixture.pump.status().recentAdmissions.size)
        assertEquals(4L, fixture.pump.status().admissionDroppedByCapacity)
        val replacement = AndroidRuntimeTargetEvidencePump(fixture.core)
        assertTrue(replacement.status().recentAdmissions.isEmpty())
        assertEquals(0L, replacement.status().admissionDroppedByCapacity)
    }

    @Test fun `catalog source and known zero rule position survive native JSON and binary replay`() {
        val captured = event(1).put("catalog_identity_sha256", "sha256:" + "c".repeat(64))
            .put("template_identity_sha256", "sha256:" + "d".repeat(64)).put("rule_space", "main")
            .put("rule_index", 0).put("rule_index_known", true).put("native_epoch", 9007199254740993L)
            .put("rule_revision", "sha256:" + "e".repeat(64)).put("proxy_revision", "sha256:" + "f".repeat(64))
        val fixture = Fixture(listOf(captured))
        fixture.throwTransport = 1
        assertThrows(IOException::class.java) { fixture.drain() }
        assertTrue(fixture.drain())
        assertArrayEquals(fixture.wires[0], fixture.wires[1])
        val result = fixture.requests.last().execute.reportRuntimeTargetEvidence.eventsList.single()
        assertEquals(captured.getString("catalog_identity_sha256"), result.catalogIdentitySha256)
        assertEquals(captured.getString("template_identity_sha256"), result.templateIdentitySha256)
        assertEquals("main", result.ruleSpace)
        assertEquals(0, result.ruleIndex)
        assertTrue(result.ruleIndexKnown)
        assertEquals(9007199254740993L, result.nativeEpoch)
        assertEquals(captured.getString("rule_revision"), result.ruleRevision)
        assertEquals(captured.getString("proxy_revision"), result.proxyRevision)
    }
    @Test fun `mixed owners and nonterminal stages retain source and only whole receipt permits ack`() {
        val fixture = Fixture(listOf(event(1, owner = OLD_OWNER), event(2, stage = "started"), event(3)))
        assertTrue(fixture.drain())
        assertEquals(1, fixture.native.acks)
        val request = fixture.requests.single().execute.reportRuntimeTargetEvidence
        assertEquals(listOf(OLD_OWNER, OWNER, OWNER), request.eventsList.map { it.ownerEpoch })
        assertEquals(listOf("rejected", "ignored", "accepted"), fixture.receipts.single().receiptsList.map { it.disposition })
        assertEquals(3L, fixture.pump.status().acknowledgedItems)
        assertEquals(1L, fixture.pump.status().nativeDropped["capacity"])
        assertEquals(1, fixture.learned.size)
    }

    @Test fun `uncertain delivery replays exact envelope and ack timeout retries without reporting twice`() {
        val fixture = Fixture(listOf(event(1)))
        fixture.throwTransport = 1
        assertThrows(IOException::class.java) { fixture.drain() }
        assertEquals(0, fixture.native.acks)
        fixture.native.throwAck = 1
        assertThrows(IOException::class.java) { fixture.drain() }
        assertArrayEquals(fixture.wires[0], fixture.wires[1])
        assertEquals(2, fixture.requests.size)
        assertTrue(fixture.drain())
        assertEquals(2, fixture.requests.size)
        assertEquals(2, fixture.native.acks)
        assertEquals(1L, fixture.pump.status().acknowledgedItems)
    }

    @Test fun `only definitive deadline renews envelope while exact events and evidence batch remain fixed`() {
        val fixture = Fixture(listOf(event(1)))
        fixture.deadlineError = true
        assertThrows(AndroidControlV1OperationException::class.java) { fixture.drain() }
        assertEquals(0, fixture.native.acks)
        fixture.now += 10_000
        assertTrue(fixture.drain())
        assertNotEquals(fixture.requests[0].requestId, fixture.requests[1].requestId)
        assertNotEquals(fixture.requests[0].deadlineUnixMs, fixture.requests[1].deadlineUnixMs)
        assertEquals(fixture.requests[0].execute, fixture.requests[1].execute)
    }

    @Test fun `transport deadline exception is uncertain and cannot renew envelope`() {
        val fixture = Fixture(listOf(event(1)))
        fixture.transportFailure = AndroidControlV1OperationException(ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED,
            ErrorOrigin.ERROR_ORIGIN_TRANSPORT, "transport uncertain")
        assertThrows(AndroidControlV1OperationException::class.java) { fixture.drain() }
        fixture.now += 10_000
        assertTrue(fixture.drain())
        assertArrayEquals(fixture.wires[0], fixture.wires[1])
    }

    @Test fun `stop during report never acks and replacement monitor may explicitly reject old facts`() {
        val fixture = Fixture(listOf(event(1)))
        fixture.afterResponse = { fixture.current = false }
        assertFalse(fixture.drain())
        assertEquals(0, fixture.native.acks)
        assertTrue(fixture.pump.status().recentAdmissions.isEmpty())
        fixture.current = true
        fixture.afterResponse = {}
        fixture.provenance = fixture.provenance.copy(producer = fixture.provenance.producer.copy(opaqueID = "rm1:" + "b".repeat(32)))
        fixture.pump = AndroidRuntimeTargetEvidencePump(fixture.core)
        assertTrue(fixture.drain())
        assertEquals(1, fixture.native.acks)
        assertEquals("source_owner_mismatch", fixture.receipts.last().receiptsList.single().reasonCode)
    }

    @Test fun `large native batch splits below control envelope and no prefix is acknowledged`() {
        val fixture = Fixture((1..90).map { event(it, padding = "a".repeat(500)) })
        fixture.throwOnRequest = 2
        assertThrows(IOException::class.java) { fixture.drain() }
        assertEquals(0, fixture.native.acks)
        assertTrue(fixture.drain())
        assertTrue(fixture.wires.all { it.size < AndroidControlV1Dispatcher.MAX_REQUEST_BYTES })
        assertTrue(fixture.requests.map { it.execute.reportRuntimeTargetEvidence.evidenceBatchId }.toSet().size > 1)
        assertEquals(90L, fixture.pump.status().acknowledgedItems)
        assertEquals(1, fixture.native.acks)
        assertArrayEquals(fixture.wires[1], fixture.wires[2])
    }

    @Test fun `invalid per item or aggregate receipt cannot consume batch`() {
        for (corrupt in listOf<(ReportRuntimeTargetEvidenceResponse.Builder) -> Unit>(
            { it.setAcceptedCount(0) },
            { it.setReceipts(0, it.getReceipts(0).toBuilder().setAttemptId("other")) },
            { it.setReceipts(0, it.getReceipts(0).toBuilder().setProducerTargetEpoch(2)) },
            { it.setReceipts(0, it.getReceipts(0).toBuilder().setDisposition("success")) },
        )) {
            val fixture = Fixture(listOf(event(1)))
            fixture.corrupt = corrupt
            assertThrows(IllegalArgumentException::class.java) { fixture.drain() }
            assertEquals(0, fixture.native.acks)
            assertTrue(fixture.pump.status().recentAdmissions.isEmpty())
        }
    }

    @Test fun `Core cannot acknowledge learning for foreign capture owner or intermediate stage`() {
        for (event in listOf(event(1, owner = OLD_OWNER), event(1, stage = "completed"))) {
            val fixture = Fixture(listOf(event))
            fixture.corrupt = { response ->
                response.setAcceptedCount(1).setRejectedCount(0).setIgnoredCount(0)
                    .setReceipts(0, response.getReceipts(0).toBuilder().setDisposition("accepted").setReasonCode("dial_layer_only"))
            }
            assertThrows(IllegalArgumentException::class.java) { fixture.drain() }
            assertEquals(0, fixture.native.acks)
        }
    }

    @Test fun `retired learning context can explicitly reject and release every old event`() {
        val fixture = Fixture(listOf(event(1), event(2)))
        fixture.retired = true
        assertTrue(fixture.drain())
        assertEquals(2L, fixture.pump.status().rejectedItems)
        assertEquals(0, fixture.learned.size)
        assertEquals(1, fixture.native.acks)
    }

    @Test fun `owner revoked during Core initialization cannot send prepared request`() {
        var current = true
        var sends = 0
        val client = AndroidHostInternalCoreClient(
            ensureCoreInitialized = { current = false },
            executeCoreControlV1 = { sends++; error("stopped owner sent request") },
            nowMs = { 1_800_000_000_000L }, requestID = { "test:fence" }, maxAttempts = 1,
        )
        val call = client.prepare(Operation.OPERATION_REPORT_RUNTIME_TARGET_EVIDENCE,
            ExecuteRequest.newBuilder().setReportRuntimeTargetEvidence(ReportRuntimeTargetEvidenceRequest.getDefaultInstance()).build()) { Unit }
        assertThrows(IllegalStateException::class.java) { call.execute { current } }
        assertEquals(0, sends)
    }

    @Test fun `native integers preserve uint64 high bits and duplicate or fractional JSON is rejected`() {
        val native = Native(listOf(event(1).put("target_scope_epoch", NativeUnsigned("18446744073709551615"))))
        val parsed = AndroidNativeRouteAttemptBatch.decode(native.read(128))
        assertEquals(-1L, parsed.entries.single().event.targetScopeEpoch)
        for (raw in listOf(
            native.read(128).replace("\"target_scope_epoch\":18446744073709551615", "\"target_scope_epoch\":1.5"),
            native.read(128).replace("\"schema_version\":1", "\"schema_version\":1,\"schema_version\":1"),
        )) assertThrows(IllegalArgumentException::class.java) { AndroidNativeRouteAttemptBatch.decode(raw) }
    }

    private class Fixture(events: List<JSONObject>) {
        val native = Native(events)
        var provenance = AndroidRuntimeEvidenceProvenance(
            "profile-target", exactRuntimeTestOwner(AndroidTunnelSessionRef("9".repeat(64), 1)),
            AndroidRuntimeEvidenceProducerRef("rm1:" + "a".repeat(32), 1, AndroidRuntimeEvidenceProducerKind.ConnectionMonitor),
        )
        val network = AndroidRoutingNetworkContext(1, 1, AndroidRoutingNetworkTransport.WIFI, false, true, false, 1, 1)
        var current = true
        var now = 1_800_000_000_000L
        var transportFailure: Exception? = null
        var throwTransport = 0
        var throwOnRequest = 0
        var deadlineError = false
        var retired = false
        var afterResponse: () -> Unit = {}
        var corrupt: (ReportRuntimeTargetEvidenceResponse.Builder) -> Unit = {}
        val wires = mutableListOf<ByteArray>()
        val requests = mutableListOf<RequestEnvelope>()
        val receipts = mutableListOf<ReportRuntimeTargetEvidenceResponse>()
        val learned = mutableListOf<AndroidRuntimeTargetEvidenceReceipt>()
        private var requestNumber = 0
        private val client = AndroidHostInternalCoreClient({}, { wire ->
            wires += wire.copyOf()
            val request = RequestEnvelope.parseFrom(wire)
            requests += request
            transportFailure?.let { failure -> transportFailure = null; throw failure }
            if (throwTransport-- > 0 || requests.size == throwOnRequest) throw IOException("uncertain transport")
            val envelope = ResponseEnvelope.newBuilder().setProtocolVersion(request.protocolVersion)
                .setSchemaFingerprint(request.schemaFingerprint).setRequestId(request.requestId).setCompletedUnixMs(now)
            if (deadlineError) {
                deadlineError = false
                envelope.setError(StructuredError.newBuilder().setCode(ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED)
                    .setOrigin(ErrorOrigin.ERROR_ORIGIN_CORE).setMessage("expired"))
            } else {
                val batch = request.execute.reportRuntimeTargetEvidence
                val expectedOwner = "${batch.provenance.producer.opaqueId}:${batch.provenance.producer.generation}"
                val response = ReportRuntimeTargetEvidenceResponse.newBuilder().setEvidenceBatchId(batch.evidenceBatchId)
                    .setProvenance(batch.provenance).setSourceStateVersion(testCoreStateVersionProto(9))
                    .setConfigurationRevision("sha256:" + "c".repeat(64))
                if (!retired && batch.eventsList.any { !it.hasTemporaryRouteFields() })
                    response.setScopeIdentitySha256("sha256:" + "d".repeat(64)).setScopeEpoch(-1L)
                for (event in batch.eventsList) {
                    val (disposition, reason) = when {
                        event.hasPersistentRouteFields() -> "accepted" to "persistent_dial_fact_only"
                        event.hasTemporaryRouteFields() -> "accepted" to "temporary_dial_fact_only"
                        retired -> "rejected" to "stale_learning_scope"
                        event.ownerEpoch != expectedOwner -> "rejected" to "source_owner_mismatch"
                        event.stage != "settled" -> "ignored" to "not_settled"
                        else -> "accepted" to "dial_layer_only"
                    }
                    response.addReceipts(RuntimeTargetEventReceipt.newBuilder().setAttemptId(event.attemptId)
                        .setStage(event.stage).setProducerTargetEpoch(event.targetEpoch)
                        .setDisposition(disposition).setReasonCode(reason))
                }
                response.setAcceptedCount(response.receiptsList.count { it.disposition == "accepted" })
                    .setRejectedCount(response.receiptsList.count { it.disposition == "rejected" })
                    .setIgnoredCount(response.receiptsList.count { it.disposition == "ignored" })
                corrupt(response)
                receipts += response.build()
                envelope.setExecute(ExecuteResponse.newBuilder().setReportRuntimeTargetEvidence(response))
            }
            afterResponse()
            envelope.build().toByteArray()
        }, nowMs = { now }, requestID = { "test:${++requestNumber}" }, maxAttempts = 1)
        val core = object : AndroidRuntimeTargetEvidencePort {
            override fun prepareTargetEvidence(provenance: AndroidRuntimeEvidenceProvenance, network: AndroidRoutingNetworkContext,
                events: List<RuntimeTargetEvent>, batchID: String) = client.prepareRuntimeTargetEvidence(provenance, network, events, batchID)
        }
        var pump = AndroidRuntimeTargetEvidencePump(core)
        fun drain(): Boolean = pump.drain(native, provenance, network, { current }, learned::add)
    }

    private class Native(private val events: List<JSONObject>) : AndroidNativeRouteAttemptPort {
        var acks = 0
        var throwAck = 0
        var reads = 0
        override fun read(limit: Int): String {
            reads++
            return JSONObject().put("buffer_epoch", EPOCH).put("batch_token", "$EPOCH:1:${events.size}")
            .put("first_sequence", 1).put("last_sequence", events.size)
            .put("entries", JSONArray(events.mapIndexed { index, event -> JSONObject().put("sequence", index + 1).put("observation", event) }))
            .put("status", JSONObject().put("buffer_epoch", EPOCH).put("capacity", 512).put("max_batch_bytes", 256 * 1024)
                .put("retained", events.size).put("acknowledged_through", 0).put("last_sequence", events.size).put("offered", events.size)
                .put("pending_batch", true).put("evidence_kind", "adapter_transport_facts_only")
                .put("dropped", JSONObject().put("capacity", 1).put("contended", 0).put("invalid", 0).put("sequence_exhausted", 0))).toString()
        }
        override fun acknowledge(encoded: String): String {
            acks++
            assertEquals(events.size.toLong(), JSONObject(encoded).getLong("last_sequence"))
            assertEquals("$EPOCH:1:${events.size}", JSONObject(encoded).getString("batch_token"))
            if (throwAck-- > 0) throw IOException("uncertain ack")
            return """{"buffer_epoch":"$EPOCH","acknowledged_through":${events.size},"replayed":${acks > 1}}"""
        }
        override fun status(): String = JSONObject(read(128)).getJSONObject("status").toString()
    }
    private class NativeUnsigned(private val raw: String) : org.json.JSONString { override fun toJSONString() = raw }
    companion object {
        private val OWNER = "rm1:" + "a".repeat(32) + ":1"
        private val OLD_OWNER = "rm1:" + "b".repeat(32) + ":1"
        private val EPOCH = "e".repeat(32)
        private fun persistentEvent(id: Int) = event(id).put("route_selection_kind", "persistent")
            .put("target_scope_epoch", 0).put("persistent_record_id", "prr1:" + "a".repeat(32))
            .put("persistent_record_revision", 1).put("persistent_routes_epoch", 1)
            .put("persistent_execution_identity_sha256", "sha256:" + "e".repeat(64))
            .put("plan_identity", "sha256:" + "e".repeat(64))
        private fun temporaryEvent(id: Int) = event(id).put("route_selection_kind", "temporary")
            .put("target_scope_epoch", 0).put("temporary_record_id", "ttr1:" + "a".repeat(32))
            .put("temporary_record_revision", 1).put("temporary_routes_epoch", 1)
            .put("temporary_execution_identity_sha256", "sha256:" + "e".repeat(64))
            .put("plan_identity", "sha256:" + "e".repeat(64))
        private fun event(id: Int, owner: String = OWNER, stage: String = "settled", padding: String = "") = JSONObject()
            .put("schema_version", 1).put("attempt_id", "attempt-$id").put("stage", stage).put("host", "target.test").put("adapter_chain", JSONArray(if (padding.isEmpty()) emptyList<String>() else List(4) { padding }))
            .put("destination_port", 443).put("transport", "tcp").put("inbound_type", "TUN")
            .put("plan_generation", 1).put("target_scope_epoch", 1).put("target_epoch", 0).put("candidate_adapter", "DIRECT")
            .put("started_unix_ns", 1_800_000_000_000_000_000L).put("observed_unix_ns", 1_800_000_000_001_000_000L)
            .put("dial_outcome", "returned_connection").put("owner_epoch", owner)
    }
}

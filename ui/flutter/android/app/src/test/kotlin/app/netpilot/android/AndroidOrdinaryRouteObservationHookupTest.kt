package app.netpilot.android

import app.netpilot.contract.v1.*
import java.io.IOException
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

/** Controlled Host orchestration only, not Native/pretraffic/device proof. */
class AndroidOrdinaryRouteObservationHookupTest {
    private val hash = "sha256:" + "a".repeat(64)
    private val owner = exactRuntimeTestOwner(AndroidTunnelSessionRef("9".repeat(64), 1))
    private val provenance = AndroidRuntimeEvidenceProvenance("profile", owner,
        AndroidRuntimeEvidenceProducerRef("rm1:" + "a".repeat(32), 1, AndroidRuntimeEvidenceProducerKind.ConnectionMonitor))
    private val network = AndroidRoutingNetworkContext(7, 3, AndroidRoutingNetworkTransport.WIFI, true, true, false, 2, 1,
        stableUnderlaySHA256 = "sha256:" + "b".repeat(64))
    private fun snapshot() = AndroidRuntimeSnapshot("profile", owner.artifact.sourceStateVersion,
        AndroidRuntimePolicySnapshot(false, emptyList(), "balanced", "info", 300, 2, 1000, "auto", 1024),
        emptyList(), emptyList(), emptyList(), hash, hash)

    @Test fun `bind copies complete original source independent of disabled policy`() {
        val inputs = mutableListOf<JSONObject>()
        val cleared = mutableListOf<String>()
        val bridge = AndroidOrdinaryRouteObservationBridge({ encoded ->
            val input = JSONObject(encoded).also(inputs::add)
            JSONObject().put("owner_epoch", input.getString("owner_epoch")).put("artifact_sha256", input.getString("artifact_sha256"))
                .put("configuration_revision", input.getString("configuration_revision")).toString()
        }, cleared::add)
        assertTrue(bridge.bind(provenance, snapshot(), network))
        val input = inputs.single()
        assertEquals(hash, input.getJSONObject("profile").getString("content_sha256"))
        assertEquals("wifi", input.getJSONObject("network").getString("transport"))
        assertTrue(input.getJSONObject("network").getBoolean("metered"))
        assertEquals(1L, input.getJSONObject("network").getLong("route_epoch"))
        assertEquals(network.stableUnderlaySHA256, input.getJSONObject("network").getString("stable_underlay_sha256"))
        assertEquals(setOf("android_network_generation", "revision", "transport", "metered", "ipv4_available",
            "ipv6_available", "dns_epoch", "route_epoch", "stable_underlay_sha256"),
            input.getJSONObject("network").keys().asSequence().toSet())
        assertFalse(input.has("enabled") || input.has("permissions") || input.has("grant"))
        bridge.clear("old-exact-owner")
        assertEquals(listOf("old-exact-owner"), cleared)
    }

    @Test fun `missing underlay proof remains unknown and cannot borrow a later network proof`() {
        val inputs = mutableListOf<JSONObject>()
        val bridge = AndroidOrdinaryRouteObservationBridge({ encoded ->
            val input = JSONObject(encoded).also(inputs::add)
            JSONObject().put("owner_epoch", input.getString("owner_epoch")).put("artifact_sha256", input.getString("artifact_sha256"))
                .put("configuration_revision", input.getString("configuration_revision")).toString()
        }, {})
        assertTrue(bridge.bind(provenance, snapshot(), network.copy(stableUnderlaySHA256 = "")))
        assertTrue(bridge.bind(provenance, snapshot(), network))
        assertEquals("", inputs[0].getJSONObject("network").getString("stable_underlay_sha256"))
        assertEquals(network.stableUnderlaySHA256, inputs[1].getJSONObject("network").getString("stable_underlay_sha256"))
        assertFalse(inputs.any { it.has("grant") || it.has("permissions") || it.has("probe") })
    }

    @Test fun `missing source wrong profile lineage and malformed receipt do not bind`() {
        var calls = 0
        val bridge = AndroidOrdinaryRouteObservationBridge({ calls++; "{}" }, {})
        for (bad in listOf(snapshot().copy(profileContentSHA256 = ""), snapshot().copy(profileID = "foreign"),
            snapshot().copy(stateVersion = AndroidCoreStateVersion("s1:" + "b".repeat(32), 1))))
            assertFalse(bridge.bind(provenance, bad, network))
        assertEquals(0, calls)
        assertThrows(IllegalArgumentException::class.java) { bridge.bind(provenance, snapshot(), network) }
    }

    @Test fun `network replacement uses new complete snapshot and never a grant or timer`() {
        val networks = mutableListOf<JSONObject>()
        val actions = mutableListOf<String>()
        val bridge = AndroidOrdinaryRouteObservationBridge({ encoded ->
            actions += "bind"
            val input = JSONObject(encoded)
            networks += input.getJSONObject("network")
            JSONObject().put("owner_epoch", input.getString("owner_epoch")).put("artifact_sha256", input.getString("artifact_sha256"))
                .put("configuration_revision", input.getString("configuration_revision")).toString()
        }, { actions += "clear" })
        bridge.bind(provenance, snapshot(), network)
        bridge.clear("${provenance.producer.opaqueID}:1")
        bridge.bind(provenance, snapshot(), network.copy(revision = 4, dnsEpoch = 4, routeEpoch = 4,
            transport = AndroidRoutingNetworkTransport.CELLULAR, ipv6Available = true,
            stableUnderlaySHA256 = "sha256:" + "c".repeat(64)))
        assertEquals(listOf("bind", "clear", "bind"), actions)
        assertEquals(3L, networks[0].getLong("revision"))
        assertEquals(4L, networks[1].getLong("revision"))
        assertEquals("cellular", networks[1].getString("transport"))
        assertEquals("wifi", networks[0].getString("transport"))
        assertEquals(network.stableUnderlaySHA256, networks[0].getString("stable_underlay_sha256"))
        assertEquals("sha256:" + "c".repeat(64), networks[1].getString("stable_underlay_sha256"))
    }

    @Test fun `same pending mixed batch persists first only other reaches legacy and ACK is single`() {
        val fixture = PumpFixture()
        assertTrue(fixture.drain())
        assertEquals(listOf("persist", "core", "ack"), fixture.actions)
        assertEquals(listOf("attempt-2"), fixture.reported.single().eventsList.map { it.attemptId })
        assertEquals(1, fixture.learned)
        assertEquals(1L, fixture.pump.status().ordinaryAcceptedItems)
        assertEquals(2L, fixture.pump.status().acknowledgedItems)
    }

    @Test fun `ordinary only batch never calls legacy Core or learning and ACKs once`() {
        val fixture = PumpFixture(ordinaryOnly = true)
        assertTrue(fixture.drain())
        assertEquals(listOf("persist", "ack"), fixture.actions)
        assertTrue(fixture.reported.isEmpty())
        assertEquals(0, fixture.learned)
        assertEquals(2L, fixture.pump.status().ordinaryAcceptedItems)
        assertEquals(2L, fixture.pump.status().acknowledgedItems)
    }

    @Test fun `typed snapshot projects actual profile source SHA and keeps missing source unknown`() {
        for (source in listOf(hash, "", "bad")) {
            val provider = AndroidControlV1RuntimeSnapshotProvider({}, { bytes ->
                val request = RequestEnvelope.parseFrom(bytes)
                val payload = RuntimeConfigResponse.newBuilder().setProfileId("profile").setConfigurationRevision(hash)
                    .setProfileContentSha256(source).setStateVersion(owner.artifact.sourceStateVersion.toProto())
                    .setRuntimePolicy(RuntimePolicy.newBuilder().setProfileId("profile").setEnabled(false)
                        .setStrategy(RuntimeStrategy.RUNTIME_STRATEGY_BALANCED).setLogLevel(RuntimeLogLevel.RUNTIME_LOG_LEVEL_INFO))
                ResponseEnvelope.newBuilder().setProtocolVersion(request.protocolVersion).setSchemaFingerprint(request.schemaFingerprint)
                    .setRequestId(request.requestId).setCompletedUnixMs(1_800_000_000_000L)
                    .setExecute(ExecuteResponse.newBuilder().setGetRuntimeConfig(payload)).build().toByteArray()
            }, nowMs = { 1_800_000_000_000L }, requestID = { "ordinary-source-projection" })
            assertEquals(if (source == hash) hash else "", provider.read("profile").profileContentSHA256)
        }
    }

    @Test fun `busy native source defers the same batch until validated receipts arrive`() {
        val fixture = PumpFixture()
        fixture.corrupt = { it.remove("rows"); it.put("retry", true) }
        assertFalse(fixture.drain())
        assertEquals(listOf("persist"), fixture.actions)
        assertEquals(2, fixture.pump.status().pendingItems)
        assertEquals(0L, fixture.pump.status().ordinaryAcceptedItems)
        fixture.corrupt = {}
        assertTrue(fixture.drain())
        assertEquals(listOf("persist", "persist", "core", "ack"), fixture.actions)
        assertEquals(2L, fixture.pump.status().acknowledgedItems)
    }

    @Test fun `ordinary commit with late acknowledgement only settles duplicates on the next drain`() {
        val fixture = PumpFixture(ordinaryOnly = true)
        fixture.corrupt = { it.remove("rows"); it.put("retry", true) }
        assertFalse(fixture.drain())
        assertEquals(listOf("persist"), fixture.actions)
        assertEquals(2, fixture.pump.status().pendingItems)
        assertEquals(0L, fixture.pump.status().acknowledgedItems)
        fixture.corrupt = { encoded ->
            val rows = encoded.getJSONArray("rows")
            repeat(rows.length()) { i ->
                rows.getJSONObject(i).put("disposition", "duplicate").put("reason_code", "ordinary_already_recorded")
            }
        }
        assertTrue(fixture.drain())
        assertEquals(listOf("persist", "persist", "ack"), fixture.actions)
        assertEquals(0, fixture.learned)
        assertEquals(0, fixture.pump.status().pendingItems)
        assertEquals(0L, fixture.pump.status().ordinaryAcceptedItems)
        assertEquals(2L, fixture.pump.status().ordinaryDuplicateItems)
        assertEquals(2L, fixture.pump.status().acknowledgedItems)
    }

    @Test fun `persist failure retains exact pending and ACK failure never reports twice`() {
        val failed = PumpFixture()
        failed.persistFailure = true
        assertThrows(IOException::class.java) { failed.drain() }
        assertEquals(2, failed.pump.status().pendingItems)
        assertEquals(0, failed.reported.size)
        assertFalse(failed.actions.contains("ack"))
        assertTrue(failed.drain())
        assertEquals(1, failed.reported.size)
        val uncertain = PumpFixture()
        uncertain.ackFailure = true
        assertThrows(IOException::class.java) { uncertain.drain() }
        assertTrue(uncertain.drain())
        assertEquals(1, uncertain.actions.count { it == "persist" })
        assertEquals(1, uncertain.actions.count { it == "core" })
        assertEquals(2, uncertain.actions.count { it == "ack" })
        assertEquals(1L, uncertain.pump.status().ordinaryAcceptedItems)
    }

    @Test fun `wrong batch order row class and reason cannot swallow legacy or ACK`() {
        for (change in listOf<(JSONObject) -> Unit>(
            { it.put("batch_token", "wrong") },
            { it.remove("rows"); it.put("retry", true); it.put("batch_token", "wrong") },
            { it.remove("rows"); it.put("retry", false) },
            { it.put("retry", true) },
            { it.getJSONArray("rows").getJSONObject(0).put("sequence", 2) },
            { it.getJSONArray("rows").getJSONObject(1).put("disposition", "accepted").put("reason_code", "ordinary_native_history_only") },
            { it.getJSONArray("rows").getJSONObject(0).put("reason_code", "tls_success") },
        )) {
            val fixture = PumpFixture()
            fixture.corrupt = change
            assertThrows(IllegalArgumentException::class.java) { fixture.drain() }
            assertTrue(fixture.reported.isEmpty())
            assertFalse(fixture.actions.contains("ack"))
        }
    }

    private inner class PumpFixture(private val ordinaryOnly: Boolean = false) {
        val actions = mutableListOf<String>()
        val reported = mutableListOf<ReportRuntimeTargetEvidenceRequest>()
        var learned = 0
        var persistFailure = false
        var ackFailure = false
        var corrupt: (JSONObject) -> Unit = {}
        private val epoch = "e".repeat(32)
        private val token = "$epoch:1:2"
        private fun event(index: Int) = JSONObject().put("schema_version", 1).put("attempt_id", "attempt-$index").put("stage", "settled")
            .put("host", "ordinary.test").put("adapter_chain", JSONArray()).put("destination_port", 443).put("transport", "tcp")
            .put("inbound_type", "TUN").put("candidate_adapter", "DIRECT").put("owner_epoch", "${provenance.producer.opaqueID}:1")
            .put("started_unix_ns", 1_800_000_000_000_000_000L).put("observed_unix_ns", 1_800_000_000_001_000_000L)
            .put("dial_outcome", "returned_connection").put("plan_generation", if (index == 1 || ordinaryOnly) 0 else 1)
            .put("target_scope_epoch", if (index == 1 || ordinaryOnly) 0 else 1).put("target_epoch", 0)
        private fun statusJSON() = JSONObject().put("buffer_epoch", epoch).put("capacity", 512).put("max_batch_bytes", 256 * 1024)
            .put("retained", 2).put("acknowledged_through", 0).put("last_sequence", 2).put("offered", 2).put("pending_batch", true)
            .put("evidence_kind", "adapter_transport_facts_only").put("dropped", JSONObject().put("capacity", 0).put("contended", 0)
                .put("invalid", 0).put("sequence_exhausted", 0))
        private val native = object : AndroidNativeRouteAttemptPort {
            override fun read(limit: Int) = JSONObject().put("buffer_epoch", epoch).put("batch_token", token).put("first_sequence", 1)
                .put("last_sequence", 2).put("status", statusJSON()).put("entries", JSONArray((1..2).map {
                    JSONObject().put("sequence", it).put("observation", event(it))
                })).toString()
            override fun status() = statusJSON().toString()
            override fun ordinaryPersist(bufferEpoch: String, batchToken: String, lastSequence: Long): String {
                actions += "persist"
                assertEquals(epoch, bufferEpoch); assertEquals(token, batchToken); assertEquals(2L, lastSequence)
                if (persistFailure) { persistFailure = false; throw IOException("persist unavailable") }
                return JSONObject().put("buffer_epoch", epoch).put("batch_token", token).put("last_sequence", 2)
                    .put("rows", JSONArray(listOf(JSONObject().put("sequence", 1).put("disposition", "accepted").put("reason_code", "ordinary_native_history_only"),
                        JSONObject().put("sequence", 2).put("disposition", if (ordinaryOnly) "accepted" else "other")
                            .put("reason_code", if (ordinaryOnly) "ordinary_native_history_only" else "separate_reporter"))))
                    .also(corrupt).toString()
            }
            override fun acknowledge(encoded: String): String {
                actions += "ack"
                if (ackFailure) { ackFailure = false; throw IOException("ACK uncertain") }
                return """{"buffer_epoch":"$epoch","acknowledged_through":2,"replayed":false}"""
            }
        }
        private val client = AndroidHostInternalCoreClient({}, { bytes ->
            actions += "core"
            val request = RequestEnvelope.parseFrom(bytes)
            val report = request.execute.reportRuntimeTargetEvidence.also(reported::add)
            ResponseEnvelope.newBuilder().setProtocolVersion(request.protocolVersion).setSchemaFingerprint(request.schemaFingerprint)
                .setRequestId(request.requestId).setCompletedUnixMs(1_800_000_000_000L).setExecute(ExecuteResponse.newBuilder()
                    .setReportRuntimeTargetEvidence(ReportRuntimeTargetEvidenceResponse.newBuilder().setEvidenceBatchId(report.evidenceBatchId)
                        .setProvenance(report.provenance).setSourceStateVersion(testCoreStateVersionProto(9)).setConfigurationRevision(hash)
                        .setScopeIdentitySha256(hash).setScopeEpoch(1).setAcceptedCount(1).addReceipts(RuntimeTargetEventReceipt.newBuilder()
                            .setAttemptId("attempt-2").setStage("settled").setDisposition("accepted").setReasonCode("dial_layer_only"))))
                .build().toByteArray()
        }, nowMs = { 1_800_000_000_000L }, requestID = { "ordinary-pump-control" }, maxAttempts = 1)
        val pump = AndroidRuntimeTargetEvidencePump(object : AndroidRuntimeTargetEvidencePort {
            override fun prepareTargetEvidence(provenance: AndroidRuntimeEvidenceProvenance, network: AndroidRoutingNetworkContext,
                events: List<RuntimeTargetEvent>, batchID: String) = client.prepareRuntimeTargetEvidence(provenance, network, events, batchID)
        })
        fun drain() = pump.drain(native, provenance, network, { true }, { learned++ })
    }
}

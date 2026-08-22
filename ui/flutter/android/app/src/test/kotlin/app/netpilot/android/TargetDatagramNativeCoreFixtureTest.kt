package app.netpilot.android

import app.netpilot.contract.v1.*
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

/** Real ordinary Native/Core captures; QUIC application proof never becomes passive access success. */
class TargetDatagramNativeCoreFixtureTest {
    private val folder = "/ordinary_datagram_six_current"
    private val scenes = listOf("ipv4-cold", "ipv4-repeat", "ipv6-cold", "ipv6-repeat", "quic", "quic-certificate-mismatch")
    private fun raw(name: String) = requireNotNull(javaClass.getResourceAsStream(folder + "/" + name)).use { it.readBytes() }
    private fun pair(name: String): Pair<RequestEnvelope, ResponseEnvelope> {
        val capture = CapturedFixtureReplay.load(javaClass, "ordinary_datagram_six_current", name)
        val q = capture.request
        val r = capture.response
        assertEquals(q.schemaFingerprint, r.schemaFingerprint)
        assertEquals(q.requestId, r.requestId)
        assertFalse(r.hasError())
        // Derived current transport is a test stub, never a new Core/native capture.
        val transport = capture.currentTransport()
        val actual = AndroidCoreControlV1RuntimeOperations({}, { sent ->
            assertEquals(transport.request, RequestEnvelope.parseFrom(sent)); transport.responseBytes
        }, {}).execute(transport.request)
        assertEquals(r.execute, actual)
        return q to r
    }
    private fun rows(name: String): List<RuntimeTargetEvidenceItem> {
        val (_, first) = pair(name)
        val origin = first.execute.readRuntimeTargetEvidence
        val result = mutableListOf<RuntimeTargetEvidenceItem>()
        var page = origin
        var index = 2
        while (true) {
            assertTrue(page.observationOnly)
            assertFalse(page.hasScope() || page.currentNetworkVerified)
            assertEquals("native_observation", page.scopeStatus)
            assertEquals(origin.snapshotId, page.snapshotId)
            assertEquals(origin.sourceStateVersion, page.sourceStateVersion)
            assertEquals(origin.configurationRevision, page.configurationRevision)
            assertEquals(result.size, page.offset)
            assertTrue(page.itemsCount <= 2)
            result += page.itemsList
            if (page.complete) break
            val (q, r) = pair(name + "-page-" + index++)
            assertEquals(page.nextPageToken, q.execute.readRuntimeTargetEvidence.pageToken)
            page = r.execute.readRuntimeTargetEvidence
        }
        assertEquals(origin.totalRetainedItems, result.size)
        assertTrue(page.nextPageToken.isEmpty())
        return result
    }
    @Test fun `six actual datagram scenes keep original integers peer and private persistence without learning authority`() {
        for (name in scenes) {
            val native = AndroidNativeRouteAttemptBatch.decode(raw(name + ".native.json").toString(Charsets.UTF_8))
            val persisted = JSONObject(raw(name + ".persist.json").toString(Charsets.UTF_8))
            val pending = JSONObject(raw(name + ".pending.json").toString(Charsets.UTF_8))
            assertEquals(pending.getString("buffer_epoch"), persisted.getString("buffer_epoch"))
            assertEquals(pending.getString("batch_token"), persisted.getString("batch_token"))
            assertEquals(native.entries.size, persisted.getJSONArray("rows").length())
            val all = rows(name)
            val matched = all.filter { it.detail.rawEvent.ordinaryObservation.matchedDatagram }
            assertEquals(if (name.endsWith("repeat")) 2 else 1, matched.size)
            for (item in all) {
                assertTrue(item.observationOnly)
                assertFalse(item.hasTransfer() || item.target.hasRecentResult())
                assertEquals(0L, item.target.epoch)
                val event = item.detail.rawEvent
                assertTrue(event.hasOrdinaryObservation())
                assertTrue(event.startedUnixNs > 9_007_199_254_740_992L)
                assertEquals(0L, event.targetEpoch)
                assertTrue(event.planIdentity.isEmpty() && event.routeSelectionKind.isEmpty())
                assertEquals("DIRECT", event.originalAdapter)
                assertTrue(item.detail.level.isEmpty())
                assertFalse(item.detail.hasObservation() || item.detail.hasSummary())
            }
            val settled = native.entries.map { it.event }.single { it.stage == "settled" }
            val same = matched.single { it.detail.rawEvent.attemptId == settled.attemptId }.detail.rawEvent
            assertEquals(settled.startedUnixNs, same.startedUnixNs)
            assertEquals(settled.endedUnixNs, same.endedUnixNs)
            assertEquals(settled.observedUnixNs, same.observedUnixNs)
            assertEquals(settled.destinationIp, same.destinationIp)
            assertEquals(settled.destinationPort, same.destinationPort)
            assertEquals("returned_packet_connection", same.dialOutcome)
            assertEquals("bidirectional_datagram", same.disposition)
            assertEquals(listOf("DIRECT"), same.adapterChainList)
            val meta = same.ordinaryObservation
            assertEquals(if (name.startsWith("ipv6")) "2001:db8::10" else "198.51.100.10", meta.peerIp)
            assertEquals(same.destinationPort, meta.peerPort)
            assertTrue(meta.sentBytes > 0 && meta.receivedBytes > 0)
            assertFalse(meta.hasUid())
            assertEquals(same.observedUnixNs / 1_000_000 + 300_000, meta.diagnosticUntilUnixMs)
        }
    }
    @Test fun `actual HTTP3 body certificate failure and held history clear stay separate from passive access success`() {
        val proof = JSONObject(raw("quic-proof.json").toString(Charsets.UTF_8))
        assertEquals(2, proof.getInt("server_request_count"))
        assertFalse(proof.getBoolean("business_requests_replayed") || proof.getBoolean("core_tls_or_http_success"))
        assertTrue(proof.getBoolean("held_connection_survived_history_clear"))
        assertTrue(proof.getString("negative_tls_error").contains("certificate") && proof.getString("negative_tls_error").contains("quic-invalid.example"))
        val resources = proof.getJSONArray("complete_resources")
        assertEquals(2, resources.length())
        for (index in 0..1) {
            val resource = resources.getJSONObject(index)
            assertEquals(if (index == 0) "quic-cold-complete" else "quic-held-complete", resource.getString("id"))
            assertEquals("HTTP/3.0", resource.getString("protocol"))
            assertEquals(483328, resource.getInt("bytes"))
            assertTrue(resource.getBoolean("verified_tls"))
            assertEquals(resources.getJSONObject(0).getString("sha256"), resource.getString("sha256"))
            assertEquals(resources.getJSONObject(0).getString("certificate_sha256"), resource.getString("certificate_sha256"))
        }
        val (_, cleared) = pair("quic-clear-while-held")
        assertTrue(cleared.execute.clearRuntimeTargetEvidence.result.observationOnly)
        assertFalse(cleared.execute.clearRuntimeTargetEvidence.result.appliesToNewConnections)
        val current = CapturedFixtureReplay.load(javaClass, "ordinary_datagram_six_current", "quic").currentTransport().request
        for (name in listOf("ipv4", "ipv6", "quic", "quic-certificate-mismatch")) {
            val old = requireNotNull(javaClass.getResourceAsStream("/target_datagram_native_core/" + name + ".response.pb")).use { it.readBytes() }
            assertNotEquals(SchemaMetadata.SCHEMA_FINGERPRINT, ResponseEnvelope.parseFrom(old).schemaFingerprint)
            val rejected = assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidCoreControlV1RuntimeOperations({}, { old }, {}).execute(current)
            }
            assertEquals("schema_fingerprint", rejected.field)
        }
    }
}

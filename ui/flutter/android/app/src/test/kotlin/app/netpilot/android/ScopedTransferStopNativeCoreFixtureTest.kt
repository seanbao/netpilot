package app.netpilot.android

import app.netpilot.contract.v1.*
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

/** Actual scoped HTTP/namespace captures; not TLS, Android VPN or 19-resource proof. */
class ScopedTransferStopNativeCoreFixtureTest {
    private fun raw(direction: String, name: String) = requireNotNull(javaClass.getResourceAsStream(
        "/scoped_transfer_direction_stop_current/$direction/$name")).use { it.readBytes() }
    private fun pair(direction: String, label: String): Pair<RequestEnvelope, ResponseEnvelope> {
        val capture = CapturedFixtureReplay.load(javaClass, "scoped_transfer_direction_stop_current", "$direction/$label")
        val q = capture.request
        val r = capture.response
        assertEquals(1, q.protocolVersion)
        assertEquals(q.protocolVersion, r.protocolVersion)
        assertEquals(q.schemaFingerprint, r.schemaFingerprint)
        assertEquals(q.requestId, r.requestId)
        assertFalse(r.hasError())
        // Derived current transport is a test stub, never a new Core/native capture.
        val transport = capture.currentTransport()
        assertEquals(r.execute, AndroidCoreControlV1RuntimeOperations({}, { sent ->
            assertEquals(transport.request, RequestEnvelope.parseFrom(sent)); transport.responseBytes
        }, {}).execute(transport.request))
        return q to r
    }
    fun verifyCurrentStoppedDirections() {
        for (direction in listOf("proxy_to_direct", "direct_to_proxy")) {
            val before = pair(direction, "before").second.execute.readRuntimeEnhancementTargetCache.entriesList.single()
            assertEquals("trial_issued", before.transfer.state)
            val original = before.transfer.trial
            assertEquals(3, original.maxNewConnections)
            assertEquals(1, original.maxConcurrentConnections)
            assertEquals(1000, original.dialTimeoutMs)
            val proof = JSONObject(raw(direction, "source-and-body-proof.json").toString(Charsets.UTF_8))
            assertEquals(original.identitySha256, proof.getJSONObject("original_trial").getString("IdentitySHA256"))
            for (label in listOf("stopped", "held-complete", "repeated-read")) {
                val (q, r) = pair(direction, label)
                val page = r.execute.readRuntimeEnhancementTargetCache
                val row = page.entriesList.single()
                val v = row.transfer
                assertEquals(q.execute.readRuntimeEnhancementTargetCache.first.target, page.selectedTarget)
                assertEquals(before.recordId, row.recordId)
                assertEquals(before.source, row.source)
                assertEquals("trial_stopped", v.state)
                assertTrue(v.historicalOnly)
                assertEquals(original, v.trial)
                assertEquals(3, v.pathsList.single().sampleCount)
                assertEquals(0, v.pathsList.single().trialSampleCount)
                assertTrue(v.pathsList.single().consistentIdentity)
                assertEquals(original.baselineIdentity, v.pathsList.single().candidateIdentity)
                assertEquals("", v.requestedDestinationRelation)
                assertTrue(v.comparisonIdentitySha256.isEmpty())
                assertEquals(0, v.reviewPathsCount)
                assertFalse(v.hasReviewContinuation())
                assertEquals("early_progress_budget", v.withdrawal.reasonCode)
                assertTrue(v.withdrawal.observedAtUnixMs < original.validUntilUnixMs)
                assertFalse(v.current.hasTrial()) // Unknown budget is not zero or fresh credit.
            }
            val receipts = proof.getJSONArray("client_receipts")
            assertEquals(9, receipts.length())
            assertEquals(9, (0 until receipts.length()).map { receipts.getJSONObject(it).getString("ID") }.toSet().size)
        }
    }
    @Test fun `actual two direction stopped windows preserve source original ceiling and completed held flow`() = verifyCurrentStoppedDirections()

    @Test fun `stopped facts reject missing trial insufficient baseline and invented review`() {
        for (direction in listOf("proxy_to_direct", "direct_to_proxy")) {
            val (q, r) = pair(direction, "stopped")
            val page = r.execute.readRuntimeEnhancementTargetCache
            val row = page.entriesList.single()
            val v = row.transfer
            val malformed = listOf(
                v.toBuilder().clearTrial().build(),
                v.toBuilder().setPaths(0, v.getPaths(0).toBuilder().setSampleCount(2)).build(),
                v.toBuilder().addReviewPaths(v.getPaths(0)).build(),
                v.toBuilder().setComparisonIdentitySha256("sha256:" + "a".repeat(64)).build(),
            )
            for (bad in malformed) assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidEnhancementTargetCacheValidation.result(q.execute,
                    r.execute.toBuilder().setReadRuntimeEnhancementTargetCache(page.toBuilder().setEntries(0,
                        row.toBuilder().setTransfer(bad))).build())
            }
        }
    }
    @Test fun `old implicit stopped headers remain rejected unchanged`() {
        for (direction in listOf("proxy_to_direct", "direct_to_proxy")) {
            val path = "/target_transfer_trial_stop_core/${direction}_progress_budget"
            val q = requireNotNull(javaClass.getResourceAsStream("$path.request.pb")).use { RequestEnvelope.parseFrom(it) }
            val bytes = requireNotNull(javaClass.getResourceAsStream("$path.response.pb")).use { it.readBytes() }
            assertNotEquals(SchemaMetadata.SCHEMA_FINGERPRINT, q.schemaFingerprint)
            assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidCoreControlV1RuntimeOperations({}, { bytes }, {}).execute(q)
            }
        }
    }
}

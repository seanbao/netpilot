package app.netpilot.android

import app.netpilot.contract.v1.*
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

/** Pinned historical Native/Core captures with derived Host stubs; not Android VPN or download-gain proof. */
class ScopedTransferPageNativeCoreFixtureTest {
    private val folder = "/scoped_transfer_page_final_current"
    private fun raw(name: String) = requireNotNull(javaClass.getResourceAsStream("$folder/$name")).use { it.readBytes() }
    private fun pair(label: String): Pair<RequestEnvelope, ResponseEnvelope> {
        val capture = CapturedFixtureReplay.load(javaClass, "scoped_transfer_page_final_current", label)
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

    fun verifyFrozenCurrentPage() {
        val (q, r) = pair("page-first")
        val first = r.execute.readRuntimeEnhancementTargetCache
        val (nextQ, nextR) = pair("page-next")
        val next = nextR.execute.readRuntimeEnhancementTargetCache
        assertEquals(q.execute.readRuntimeEnhancementTargetCache.first.target, first.selectedTarget)
        assertEquals(2, first.totalEntries)
        assertEquals(0, first.offset)
        assertEquals(1, first.nextOffset)
        assertFalse(first.complete)
        assertEquals(1, first.entriesCount)
        assertEquals(first.nextPageToken, nextQ.execute.readRuntimeEnhancementTargetCache.pageToken)
        assertEquals(1, next.offset)
        assertEquals(2, next.nextOffset)
        assertTrue(next.complete)
        assertTrue(next.nextPageToken.isEmpty())
        assertEquals(1, next.entriesCount)
        assertEquals(first.snapshotId, next.snapshotId)
        assertEquals(first.snapshotUnixMs, next.snapshotUnixMs)
        assertEquals(first.sourceStateVersion, next.sourceStateVersion)
        assertEquals(first.cacheRevision, next.cacheRevision)
        assertEquals(first.readRevision, next.readRevision)
        assertEquals(first.selectedTarget, next.selectedTarget)
        val rows = first.entriesList + next.entriesList
        assertNotEquals(rows[0].id, rows[1].id)
        assertNotEquals(rows[0].recordId, rows[1].recordId)
        val provenance = JSONObject(raw("original-producer-provenance.json").toString(Charsets.UTF_8))
        val rule = rows.single { it.recordId == provenance.getString("retired_rule_record_id") }
        val group = rows.single { it.recordId == provenance.getString("current_at_page_group_record_id") }
        for (row in rows) {
            assertEquals(first.selectedTarget, row.target)
            assertTrue(row.hasSource() && row.hasTransfer())
            assertEquals("Review", row.source.originalAdapter)
            assertTrue(row.transfer.historicalOnly)
            assertTrue(row.pathsList.all { it.identityKind == "scoped_branch" && it.candidateIdentity.isNotEmpty() })
            assertFalse(row.transfer.current.hasSourceCurrent() || row.transfer.current.hasTrial())
        }
        val original = provenance.getJSONObject("original_trial")
        assertEquals("trial_issued", rule.transfer.state)
        assertEquals(original.getString("IdentitySHA256"), rule.transfer.trial.identitySha256)
        assertEquals(original.getLong("ValidUntilUnixMS"), rule.transfer.trial.validUntilUnixMs)
        assertEquals(3, rule.transfer.trial.maxNewConnections)
        assertEquals(1, rule.transfer.trial.maxConcurrentConnections)
        assertEquals(1000, rule.transfer.trial.dialTimeoutMs)
        assertFalse(rule.transfer.current.permissionCurrent)
        assertEquals(3, rule.transfer.pathsList.single().sampleCount)
        assertEquals(0, rule.transfer.pathsList.single().trialSampleCount)
        assertTrue(rule.transfer.pathsList.single().minSampleDurationMs >= 3000)
        assertTrue(rule.transfer.pathsList.single().consistentIdentity)
        assertEquals(listOf("local-proxy", "Inner", "Review"), rule.transfer.pathsList.single().adapterChainList)
        assertEquals("collecting", group.transfer.state)
        assertEquals(1, group.transfer.pathsList.single().sampleCount)
        assertTrue(group.transfer.current.permissionCurrent)
        assertFalse(group.transfer.hasTrial())
        val clear = pair("clear").second.execute.clearRuntimeEnhancementTargetCache
        assertEquals(MutationState.MUTATION_STATE_COMMITTED, clear.mutation.state)
        assertEquals(1, clear.result.affectedTargets)
        val frozen = pair("page-next-after-clear").second.execute.readRuntimeEnhancementTargetCache
        assertEquals(next, frozen)
        val empty = pair("empty-after-clear").second.execute.readRuntimeEnhancementTargetCache
        assertEquals(0, empty.entriesCount)
        assertEquals(0, empty.totalEntries)
        assertTrue(empty.complete)
        assertNotEquals(first.snapshotId, empty.snapshotId)
        assertNotEquals(first.cacheRevision, empty.cacheRevision)
    }

    @Test fun `actual independent Rule and Group pages keep frozen headers and retired original credit`() = verifyFrozenCurrentPage()

    @Test fun `independent actual DIRECT echo remains ordinary raw history not legacy learning`() {
        val page = pair("ordinary-dial").second.execute.readRuntimeTargetEvidence
        assertTrue(page.observationOnly)
        assertFalse(page.hasScope() || page.currentNetworkVerified)
        assertEquals("native_observation", page.scopeStatus)
        assertTrue(page.complete)
        assertEquals(2, page.itemsCount)
        val provenance = JSONObject(raw("original-producer-provenance.json").toString(Charsets.UTF_8))
        assertEquals(provenance.getString("ordinary_profile_id"), page.profileId)
        assertNotEquals(provenance.getString("scope_profile_id"), page.profileId)
        for (item in page.itemsList) {
            assertTrue(item.observationOnly)
            assertFalse(item.hasTransfer() || item.target.hasRecentResult())
            assertEquals(0L, item.target.epoch)
            assertFalse(item.detail.hasObservation() || item.detail.hasSummary())
            assertTrue(item.detail.level.isEmpty())
            val event = item.detail.rawEvent
            assertTrue(event.hasOrdinaryObservation())
            assertEquals("DIRECT", event.originalAdapter)
            assertEquals(0L, event.targetEpoch)
            assertTrue(event.planIdentity.isEmpty() && event.routeSelectionKind.isEmpty())
            assertEquals("returned_connection", event.dialOutcome)
            // This TCP attempt carrier has no datagram peer/byte counters.
            // The real 44-byte echo is separate producer proof, not invented
            // protocol counters or application success in the observation.
            assertEquals(0L, event.ordinaryObservation.sentBytes)
            assertEquals(0L, event.ordinaryObservation.receivedBytes)
            assertTrue(event.ordinaryObservation.peerIp.isEmpty())
            assertEquals(0, event.ordinaryObservation.peerPort)
        }
        assertEquals(setOf("completed", "settled"), page.itemsList.map { it.detail.rawEvent.stage }.toSet())
    }

    @Test fun `current scope page rejects missing source cross-target and invented current credit`() {
        val (q, r) = pair("page-next")
        val page = r.execute.readRuntimeEnhancementTargetCache
        val row = page.entriesList.single()
        val invalid = listOf(
            row.toBuilder().clearSource().build(),
            row.toBuilder().setTarget(row.target.toBuilder().setValue("other.example")).build(),
            row.toBuilder().setTransfer(row.transfer.toBuilder().setCurrent(row.transfer.current.toBuilder()
                .setTrial(RuntimeEnhancementTrialBudgetObservation.getDefaultInstance()))).build(),
        )
        for (entry in invalid) assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidEnhancementTargetCacheValidation.result(q.execute, r.execute.toBuilder().setReadRuntimeEnhancementTargetCache(
                page.toBuilder().setEntries(0, entry)).build())
        }
    }

    @Test fun `historical transfer pagination headers cannot enter current production transport`() {
        for (label in listOf("first", "continuation")) {
            val q = requireNotNull(javaClass.getResourceAsStream("/target_transfer_core/$label.request.pb")).use { RequestEnvelope.parseFrom(it) }
            val output = requireNotNull(javaClass.getResourceAsStream("/target_transfer_core/$label.response.pb")).use { it.readBytes() }
            assertNotEquals(SchemaMetadata.SCHEMA_FINGERPRINT, q.schemaFingerprint)
            assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidCoreControlV1RuntimeOperations({}, { output }, {}).execute(q)
            }
        }
    }
}

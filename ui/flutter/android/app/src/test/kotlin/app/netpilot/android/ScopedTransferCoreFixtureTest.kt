package app.netpilot.android

import app.netpilot.contract.v1.*
import java.io.File
import org.junit.Assert.*
import org.junit.Test

/** Actual current-scope socket/Core bytes, not Android VPN/download benefit. */
class ScopedTransferCoreFixtureTest {
    private fun bytes(label: String, suffix: String): ByteArray {
        val directory = System.getenv("NETPILOT_SCOPED_TRANSFER_F8_FIXTURE_DIR")
        val relative = if (label.contains('/')) label else "normal/$label"
        return if (!directory.isNullOrEmpty()) File(directory, "$relative.$suffix.pb").readBytes()
        else requireNotNull(javaClass.getResourceAsStream("/scoped_target_transfer_core_current/$relative.$suffix.pb")) {
            "Actual passed scoped F8 fixture is missing: $label.$suffix.pb"
        }.use { it.readBytes() }
    }
    private fun pair(label: String): Pair<RequestEnvelope, ResponseEnvelope> {
        val external = System.getenv("NETPILOT_SCOPED_TRANSFER_F8_FIXTURE_DIR")
        val capture = if (external.isNullOrEmpty()) CapturedFixtureReplay.load(javaClass, "scoped_target_transfer_core_current", if (label.contains('/')) label else "normal/$label") else null
        val q = capture?.request ?: RequestEnvelope.parseFrom(bytes(label, "request"))
        val r = capture?.response ?: ResponseEnvelope.parseFrom(bytes(label, "response"))
        assertEquals(1, q.protocolVersion)
        assertEquals(q.protocolVersion, r.protocolVersion)
        if (capture == null) assertEquals(SchemaMetadata.SCHEMA_FINGERPRINT, q.schemaFingerprint)
        assertEquals(q.schemaFingerprint, r.schemaFingerprint)
        assertEquals(q.requestId, r.requestId)
        assertFalse(r.hasError())
        assertTrue(q.execute.hasReadRuntimeEnhancementTargetCache())
        assertTrue(r.execute.hasReadRuntimeEnhancementTargetCache())
        AndroidEnhancementTargetCacheValidation.request(q.execute)
        AndroidEnhancementTargetCacheValidation.result(q.execute, r.execute)
        return q to r
    }
    private fun row(label: String) = pair(label).second.execute.readRuntimeEnhancementTargetCache.entriesList.single()

    @Test fun `actual original issuance and repeated source reads preserve only the original ceiling`() {
        val first = row("issued-original-trial")
        val repeated = pair("issued-repeated-read").second.execute.readRuntimeEnhancementTargetCache
        val original = pair("issued-original-trial").second.execute.readRuntimeEnhancementTargetCache
        val refreshed = row("same-source-refreshed-original-trial")
        assertTrue(first.hasSource())
        assertTrue(first.transfer.historicalOnly)
        assertEquals("trial_issued", first.transfer.state)
        assertEquals(3, first.transfer.trial.maxNewConnections)
        assertEquals(1, first.transfer.trial.maxConcurrentConnections)
        assertEquals(1000, first.transfer.trial.dialTimeoutMs)
        assertEquals(original.cacheRevision, repeated.cacheRevision)
        assertNotEquals(original.snapshotId, repeated.snapshotId)
        assertNotEquals(original.readRevision, repeated.readRevision)
        assertEquals(0, original.offset)
        assertEquals(0, repeated.offset)
        assertTrue(original.complete && repeated.complete)
        assertEquals(first.transfer.trial, repeated.entriesList.single().transfer.trial)
        assertEquals(first.transfer.trial, refreshed.transfer.trial)
        // No native reserve happened merely because an issuance was read.
        assertFalse(first.transfer.current.hasTrial())
        assertFalse(refreshed.transfer.current.hasTrial())
        first.pathsList.forEach {
            assertEquals("scoped_branch", it.identityKind)
            assertTrue(it.candidateIdentity.isNotBlank())
        }
    }

    @Test fun `actual scoped candidate use and hot comparison actor are separate from download success`() {
        for ((label, used) in listOf("candidate-1" to 1, "candidate-2" to 2, "candidate-3" to 3)) {
            val v = row(label).transfer
            assertTrue(v.current.hasSourceCurrent())
            assertTrue(v.current.sourceCurrent)
            assertTrue(v.current.permissionCurrent)
            assertEquals(used, v.current.trial.usedConnections)
            assertEquals(3 - used, v.current.trial.remainingConnections)
            assertEquals(0, v.current.trial.activeConnections)
            assertEquals(v.trial.identitySha256, v.current.trial.identitySha256)
        }
        val v = row("comparison-actual-hot-actor").transfer
        assertTrue(v.historicalOnly)
        assertEquals("comparison_ready", v.state)
        val adopted = v.adoptionsList.filter { it.selection.comparisonIdentitySha256 == v.comparisonIdentitySha256 }
        assertTrue(adopted.isNotEmpty())
        adopted.forEach { a ->
            assertEquals("target_transfer_preferred", a.selection.rankBasis)
            assertEquals("rank_selected", a.selection.actualAttemptLane)
            assertEquals(a.candidateIdentity, a.selection.selectedCandidateIdentity)
            assertEquals("transport_closed", a.stage)
            assertTrue(a.adapterChainCount > 0)
            assertTrue(a.uploadBytes > 0 && a.downloadBytes > 0)
        }
        assertEquals(3, v.current.trial.usedConnections)
        assertEquals(0, v.current.trial.remainingConnections)
        assertFalse(v.adoptionsList.any { it.stage in setOf("http_completed", "application_completed") })
    }

    @Test fun `actual binary current rows reject missing source unrelated endpoint and false comparison adoption`() {
        val (request, response) = pair("comparison-actual-hot-actor")
        val page = response.execute.readRuntimeEnhancementTargetCache
        val entry = page.entriesList.single()
        val filtered = request.execute.toBuilder().setReadRuntimeEnhancementTargetCache(
            request.execute.readRuntimeEnhancementTargetCache.toBuilder().setFirst(
                request.execute.readRuntimeEnhancementTargetCache.first.toBuilder().setTarget(entry.target))).build()
        val actualIndex = entry.transfer.adoptionsList.indexOfFirst { it.selection.comparisonIdentitySha256.isNotEmpty() }
        assertTrue(actualIndex >= 0)
        val actor = entry.transfer.getAdoptions(actualIndex)
        val invalid = listOf(
            entry.toBuilder().clearSource().build(),
            entry.toBuilder().setTarget(entry.target.toBuilder().setValue("unrelated.example")).build(),
            entry.toBuilder().setTransfer(entry.transfer.toBuilder().setAdoptions(actualIndex,
                actor.toBuilder().setSelection(actor.selection.toBuilder().setActualAttemptLane("ordered_prebusiness_fallback")))).build(),
            entry.toBuilder().setTransfer(entry.transfer.toBuilder().setCurrent(entry.transfer.current.toBuilder()
                .setTrial(entry.transfer.current.trial.toBuilder().setRemainingConnections(3)))).build(),
        )
        invalid.forEach { e -> assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidEnhancementTargetCacheValidation.result(filtered,
                response.execute.toBuilder().setReadRuntimeEnhancementTargetCache(page.toBuilder().setEntries(0, e)).build())
        } }
    }

    @Test fun `actual source contention loss and recovery do not invent current credit`() {
        val before = row("source-busy/before")
        val busy = row("source-busy/source-busy-unknown")
        val recovered = row("source-busy/source-recovered")
        assertFalse(busy.transfer.current.hasSourceCurrent())
        assertFalse(busy.transfer.current.hasTrial())
        assertTrue(recovered.transfer.current.sourceCurrent)
        assertEquals(before.transfer.trial, recovered.transfer.trial)
        val lost = row("source-loss/source-lost-historical")
        assertTrue(lost.transfer.historicalOnly)
        assertTrue(lost.transfer.current.hasSourceCurrent())
        assertFalse(lost.transfer.current.sourceCurrent)
        assertFalse(lost.transfer.current.hasTrial())
    }

    @Test fun `actual own budget and refused candidate retain exact failed actor and original stopped budget`() {
        for ((scenario, reason) in listOf("own-timeout" to "dial_timeout", "trial-refused" to "connection_refused")) {
            val original = row("$scenario/before").transfer.trial
            val v = row("$scenario/actual-stopped-restored-baseline").transfer
            val repeat = row("$scenario/stopped-repeated-read").transfer
            assertEquals(original, v.trial)
            assertEquals(v.trial, repeat.trial)
            assertTrue(v.hasWithdrawal())
            assertEquals(reason, v.withdrawal.reasonCode)
            val failed = v.adoptionsList.single { it.attemptId == v.withdrawal.attemptId }
            assertEquals("adapter_error", failed.stage)
            assertEquals("trial_candidate", failed.selection.actualAttemptLane)
            assertEquals(v.trial.candidateIdentity, failed.candidateIdentity)
            assertEquals(v.trial.baselineIdentity, failed.selection.selectedCandidateIdentity)
            assertEquals(v.trial.identitySha256, failed.selection.trialIdentitySha256)
            assertTrue(v.adoptionsList.any { it.selection.actualAttemptLane == "trial_restore_baseline" &&
                it.candidateIdentity == v.trial.baselineIdentity && it.selection.comparisonIdentitySha256.isEmpty() })
            assertEquals(1, v.current.trial.usedConnections)
            assertEquals(0, v.current.trial.activeConnections)
            assertEquals(0, v.current.trial.remainingConnections)
            assertTrue(v.current.trial.retired)
        }
    }

    @Test fun `actual partial cancellation fallback and inconsistent identity are not completion or new comparison`() {
        val cancelled = row("business-cancel/actual-business-cancel-partial-not-completion").transfer
        assertFalse(cancelled.hasWithdrawal())
        assertEquals(1, cancelled.current.trial.usedConnections)
        assertEquals(2, cancelled.current.trial.remainingConnections)
        assertFalse(cancelled.current.trial.retired)
        assertFalse(cancelled.adoptionsList.any { it.stage == "application_completed" || it.stage == "http_completed" })
        val fallback = row("actual-fallback/actual-original-failed-alternate-returned").transfer.adoptionsList
            .filter { it.selection.actualAttemptLane == "ordered_prebusiness_fallback" }
        assertTrue(fallback.isNotEmpty())
        fallback.forEach { a ->
            assertNotEquals(a.candidateIdentity, a.selection.selectedCandidateIdentity)
            assertTrue(a.selection.comparisonIdentitySha256.isEmpty())
        }
        val inconsistent = row("inconsistent-requested-address/inconsistent-actual-requested-address").transfer
        val paths = (inconsistent.pathsList + inconsistent.reviewPathsList).filter { !it.consistentIdentity }
        assertTrue(paths.isNotEmpty())
        paths.forEach { p ->
            assertTrue(p.sampleCount > 0)
            assertTrue(p.candidateIdentity.isNotEmpty())
            assertEquals(0, p.adapterChainCount)
            assertTrue(p.requestedAddress.isEmpty())
            assertFalse(p.destinationIsFakeIp)
        }
    }
}

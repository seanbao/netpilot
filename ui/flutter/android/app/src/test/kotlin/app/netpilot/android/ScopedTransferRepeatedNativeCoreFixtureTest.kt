package app.netpilot.android

import app.netpilot.contract.v1.*
import org.junit.Assert.*
import org.junit.Test

/** Frozen real nineteen-resource TLS captures; current-source/Android are separate gates. */
class ScopedTransferRepeatedNativeCoreFixtureTest {
    private fun raw(direction: String, label: String, side: String) = requireNotNull(javaClass.getResourceAsStream(
        "/scoped_transfer_repeated_review_current/$direction/$label.$side.pb")).use { it.readBytes() }
    private fun pair(direction: String, label: String): Pair<RequestEnvelope, ResponseEnvelope> {
        val capture = CapturedFixtureReplay.load(javaClass, "scoped_transfer_repeated_review_current", "$direction/$label")
        val q = capture.request
        val r = capture.response
        assertEquals(1, q.protocolVersion)
        assertEquals(q.protocolVersion, r.protocolVersion)
        assertEquals(q.schemaFingerprint, r.schemaFingerprint)
        assertEquals(q.requestId, r.requestId)
        assertFalse(r.hasError())
        // Derived current transport is a test stub, never a new Core/native capture.
        val transport = capture.currentTransport()
        if (q.execute.hasReadRuntimeEnhancementTargetCache()) assertEquals(r.execute,
            AndroidCoreControlV1RuntimeOperations({}, { sent -> assertEquals(transport.request, RequestEnvelope.parseFrom(sent));
                transport.responseBytes }, {}).execute(transport.request))
        return q to r
    }
    private fun row(direction: String, label: String) = pair(direction, label).second.execute.readRuntimeEnhancementTargetCache.entriesList.single()
    fun verifyCurrentRepeatedDirections() {
        for (direction in listOf("proxy_to_direct", "direct_to_proxy")) {
            pair(direction, "public-independent-rule-preview")
            pair(direction, "public-independent-rule-confirm")
            val issued = row(direction, "trial-issued").transfer.trial
            val initial = row(direction, "initial")
            assertEquals("comparison_ready", initial.transfer.state)
            assertEquals(2, initial.transfer.pathsCount)
            assertTrue(initial.transfer.pathsList.all { it.sampleCount == 3 })
            assertEquals(3, issued.maxNewConnections)
            assertEquals(1, issued.maxConcurrentConnections)
            assertEquals(1000, issued.dialTimeoutMs)
            for (n in 0..2) assertEquals(issued, row(direction, "trial-complete-$n").transfer.trial)
            for (n in 1..3) {
                val v = row(direction, "first-review-$n").transfer
                assertEquals(if (n < 3) "comparison_ready" else "preference_retired", v.state)
                assertEquals(n, v.reviewPathsList.single().sampleCount)
                assertEquals(0, v.reviewPathsList.single().trialSampleCount)
                assertEquals(initial.transfer.pathsList, v.pathsList)
                assertEquals(issued, v.trial)
            }
            val seed = row(direction, "seeded").transfer
            assertEquals(1, seed.reviewContinuation.generation)
            assertEquals("comparison_ready", seed.reviewContinuation.phase)
            assertEquals(0, seed.reviewContinuation.latestList.single { it.source == "initial_baseline" }.sealedGeneration)
            for (n in 1..3) {
                val v = row(direction, "second-review-$n").transfer
                assertEquals("preference_retired", v.state)
                assertEquals(issued, v.trial)
                val c = v.reviewContinuation
                assertEquals(if (n < 3) 1 else 2, c.generation)
                assertEquals(2, c.latestCount)
                if (n < 3) assertEquals(seed.reviewContinuation.latestList, c.latestList)
                else {
                    assertEquals(seed.reviewContinuation.currentComparisonIdentitySha256, c.lastWithdrawalIdentitySha256)
                    assertNotEquals(c.currentComparisonIdentitySha256, c.lastWithdrawalIdentitySha256)
                    assertEquals(1, c.lastWithdrawalGeneration)
                }
            }
            val adopted = row(direction, "adopted")
            assertNotEquals(initial.transfer.comparisonIdentitySha256, seed.comparisonIdentitySha256)
            assertNotEquals(seed.comparisonIdentitySha256, adopted.transfer.comparisonIdentitySha256)
            val actor = adopted.transfer.adoptionsList.last()
            assertEquals("rank_selected", actor.selection.actualAttemptLane)
            assertEquals(adopted.transfer.comparisonIdentitySha256, actor.selection.comparisonIdentitySha256)
            assertTrue(adopted.pathsList.all { java.lang.Long.compareUnsigned(it.path.graphGeneration, 9_007_199_254_740_992L) > 0 })
            val held = row(direction, "held-complete")
            assertEquals(adopted.transfer.reviewContinuation, held.transfer.reviewContinuation)
            assertEquals(issued, held.transfer.trial)
            val old = adopted.transfer.adoptionsList.single { it.stage == "adapter_return" }
            val closed = held.transfer.adoptionsList.single { it.attemptId == old.attemptId }
            assertEquals("transport_closed", closed.stage)
            assertEquals(old.candidateIdentity, closed.candidateIdentity)
            assertEquals(old.selection, closed.selection)
            assertEquals(adopted.transfer.adoptionsList.filter { it.attemptId != old.attemptId },
                held.transfer.adoptionsList.filter { it.attemptId != old.attemptId })
        }
    }
    @Test fun `actual nineteen TLS resource reviews retain original trial and supersede latest comparison`() = verifyCurrentRepeatedDirections()

    @Test fun `short closed TCP bulk requires plausible volume and never relaxes UDP`() {
        val base = row("proxy_to_direct", "initial").transfer
        fun sample(ms: Long, rate: Long) = base.toBuilder().setPaths(0,
            base.getPaths(0).toBuilder().setMinSampleDurationMs(ms)
                .setLowerBytesPerSecond(rate).setUpperBytesPerSecond(rate)).build()
        val fast = sample(2000, 4L shl 20)
        AndroidScopedTransferValidation.transfer(fast)
        val udp = fast.toBuilder().clearTrial().clearCurrent().clearAdoptions().clearPaths()
            .setState("collecting").clearComparisonIdentitySha256().clearRequestedDestinationRelation()
            .addPaths(fast.getPaths(0).toBuilder().setTrialSampleCount(0).setMaxSampleDurationMs(3000)).build()
        AndroidScopedTransferValidation.transfer(udp.toBuilder()
            .setPaths(0, udp.getPaths(0).toBuilder().setMinSampleDurationMs(3000)).build(), protocol = "udp")
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidScopedTransferValidation.transfer(udp, protocol = "udp")
        }
        for (v in listOf(sample(1999, 8L shl 20), sample(2400, 100_000))) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) { AndroidScopedTransferValidation.transfer(v) }
        }
    }

    @Test fun `three later samples may reverse the former slower path only against its own pair`() {
        val v = row("proxy_to_direct", "first-review-3").transfer
        val r = v.getReviewPaths(0)
        val i = v.pathsList.indexOfFirst { it.candidateIdentity == r.candidateIdentity }
        val slower = v.getPaths(i).toBuilder().setLowerBytesPerSecond(10_000).setUpperBytesPerSecond(20_000)
        val faster = r.toBuilder().setLowerBytesPerSecond(50_000_000).setUpperBytesPerSecond(60_000_000)
        val recovered = v.toBuilder().setPaths(i, slower).setReviewPaths(0, faster).build()
        AndroidScopedTransferValidation.transfer(recovered)
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidScopedTransferValidation.transfer(recovered.toBuilder()
                .setReviewPaths(0, faster.setLowerBytesPerSecond(1000)).build())
        }
    }

    @Test fun `actual repeated frames reject wrong sealed source renewal stale review and invented pending cohort`() {
        for (direction in listOf("proxy_to_direct", "direct_to_proxy")) {
            val (q, r) = pair(direction, "second-review-3")
            val page = r.execute.readRuntimeEnhancementTargetCache
            val row = page.entriesList.single()
            val v = row.transfer
            val c = v.reviewContinuation
            val index = c.latestList.indexOfFirst { it.source == "ordinary_review" }
            val g = c.getLatest(index)
            val invalid = listOf(
                c.toBuilder().setGeneration(0).build(),
                c.toBuilder().setLatest(index, g.toBuilder().setSource("initial_baseline")).build(),
                c.toBuilder().setLatest(index, g.toBuilder().setPath(g.path.toBuilder().setTrialSampleCount(3))).build(),
                c.toBuilder().setLatest(index, g.toBuilder().setPath(g.path.toBuilder().setAdapterChain(0, "not-observed"))).build(),
                c.toBuilder().setLatest(1, c.getLatest(0)).build(),
                c.toBuilder().setValidUntilUnixMs(c.validUntilUnixMs + 1).build(),
                c.toBuilder().setLatest(index, g.toBuilder().setPath(g.path.toBuilder().setFirstObservedUnixMs(c.firstRetiredAtUnixMs))).build(),
                c.toBuilder().clearCurrentComparisonIdentitySha256().build(),
                c.toBuilder().setRequestedDestinationRelation("changed").build(),
                c.toBuilder().setLastWithdrawalAtUnixMs(v.validUntilUnixMs).build(),
                c.toBuilder().addPending(g.path).build(),
            )
            for (bad in invalid) assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidEnhancementTargetCacheValidation.result(q.execute,
                    r.execute.toBuilder().setReadRuntimeEnhancementTargetCache(page.toBuilder().setEntries(0,
                        row.toBuilder().setTransfer(v.toBuilder().setReviewContinuation(bad)))).build())
            }
        }
    }
}

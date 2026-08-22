package app.netpilot.android

import app.netpilot.contract.v1.*
import org.junit.Assert.*
import org.junit.Test

/** Actual automatic group/socket→Core→binary facts, not Android VPN benefit. */
class ScopedAutomaticCoreFixtureTest {
    private fun pair(label: String): Pair<RequestEnvelope, ResponseEnvelope> {
        val capture = CapturedFixtureReplay.load(javaClass, "scoped_automatic_transfer_core_current", label)
        val q = capture.request
        val r = capture.response
        assertEquals(1, q.protocolVersion)
        assertEquals(q.protocolVersion, r.protocolVersion)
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

    @Test fun `actual automatic comparison keeps original finite quota and nested chain separate from application success`() {
        val entry = row("automatic-qualified-comparison")
        val t = entry.transfer
        assertEquals("comparison_ready", t.state)
        assertTrue(t.historicalOnly)
        assertTrue(t.current.receiptCustodyCurrent)
        assertEquals(3, t.trial.maxNewConnections)
        assertEquals(3, t.current.trial.usedConnections)
        assertEquals(0, t.current.trial.activeConnections)
        assertEquals(0, t.current.trial.remainingConnections)
        assertFalse(t.current.trial.retired)
        assertTrue(t.pathsList.any { it.adapterChainList.contains("Inner") })
        assertTrue(t.adoptionsList.all { it.stage == "transport_closed" })
        assertFalse(t.adoptionsList.any { it.stage in setOf("http_completed", "application_completed") })
    }
    @Test fun `same publication automatic member change and ABA cannot revive original receipt or comparison`() {
        val before = row("automatic-qualified-comparison")
        val retired = row("automatic-retired-settled")
        val returned = row("automatic-returned-original-still-retired")
        assertEquals(before.source, retired.source)
        assertEquals(before.source, returned.source)
        for (entry in listOf(retired, returned)) {
            val t = entry.transfer
            assertEquals("incomparable", t.state)
            assertTrue(t.historicalOnly)
            assertTrue(t.current.sourceCurrent)
            assertTrue(t.current.permissionCurrent)
            assertFalse(t.current.receiptCustodyCurrent)
            assertFalse(t.current.hasTrial()) // Unobserved is not invented zero credit.
            assertTrue(t.comparisonIdentitySha256.isEmpty())
            assertEquals("actual_path_changed", t.withdrawal.reasonCode)
            assertEquals(before.transfer.trial, t.trial)
            assertEquals(before.transfer.pathsList, t.pathsList)
            assertEquals(before.transfer.createdAtUnixMs, t.createdAtUnixMs)
            assertEquals(before.transfer.validUntilUnixMs, t.validUntilUnixMs)
        }
        assertEquals(retired.transfer.withdrawal, returned.transfer.withdrawal)
    }
}

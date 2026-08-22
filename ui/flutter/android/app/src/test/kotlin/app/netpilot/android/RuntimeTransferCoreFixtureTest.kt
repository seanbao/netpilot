package app.netpilot.android

import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.ResponseEnvelope
import app.netpilot.contract.v1.SchemaMetadata
import org.junit.Assert.*
import org.junit.Test

class RuntimeTransferCoreFixtureTest {
    @Test
    fun `real Core binary report preserves exact raw windows and rejects invalid companion`() {
        val capture = CapturedFixtureReplay.load(javaClass, "runtime_transfer_core_current", "report")
        val request = capture.request
        val response = capture.response
        assertEquals(request.schemaFingerprint, response.schemaFingerprint)
        assertEquals(request.requestId, response.requestId)
        assertFalse(response.hasError())
        val sent = request.execute.reportRuntimeObservations
        assertTrue(runtimeTransferObservationIsValid(sent.getObservations(0)))
        assertFalse(runtimeTransferObservationIsValid(sent.getObservations(1)))
        val result = response.execute.reportRuntimeObservations
        assertEquals(1, result.acceptedCount)
        assertEquals(1, result.ignoredCount)
        val stored = result.runtimeConfig.observationsList.single()
        assertTrue(runtimeTransferObservationIsValid(stored))
        assertEquals(sent.getObservations(0).transfer, stored.transfer)
        assertEquals(1_700_000_000_123_456_789L, stored.transfer.windowsList.single().startedUnixNs)
        assertTrue(stored.transfer.attemptId.endsWith(":18446744073709551615"))
        assertTrue(stored.transfer.nativeOwnerEpoch.endsWith(":9007199254740993"))
    }
}

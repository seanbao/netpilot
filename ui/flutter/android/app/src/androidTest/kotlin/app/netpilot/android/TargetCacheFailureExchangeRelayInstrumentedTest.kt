package app.netpilot.android

import app.netpilot.contract.v1.*
import org.junit.Assert.*
import org.junit.Test

/** Pure protobuf relay tests; no dispatcher, Core, VPN, network, file or clock. */
class TargetCacheFailureExchangeRelayInstrumentedTest {
    private fun request() = RequestEnvelope.newBuilder().setExecute(ExecuteRequest.newBuilder()
        .setReadRuntimeEnhancementTargetCache(ReadRuntimeEnhancementTargetCacheRequest.newBuilder()
            .setFirst(RuntimeEnhancementTargetCachePageFirst.newBuilder().setProfileId("test-only-profile").setPageSize(2)))).build()
    private fun response() = ResponseEnvelope.newBuilder().setError(StructuredError.newBuilder()
        .setCode(ErrorCode.ERROR_CODE_INTERNAL).setOrigin(ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST)
        .setMessage("platform provider returned invalid data").addFieldViolations(FieldViolation.newBuilder()
            .setField("enhancement_target_cache.read.source").setDescription("test-only violation"))).build()

    @Test fun exactErrorExchangeRetainedOnceAndOriginalFailureIdentityPreserved() {
        val request = request(); val response = response(); val raw = response.toByteArray()
        val original = AssertionError("original operation failure"); var calls = 0
        var retained: EnhancementGrantLifecycleConnectedTestClient.TargetCacheFailureExchange? = null
        val relayed = preserveOriginalTargetCacheFailure(request, response, raw, original) {
            calls++; retained = it
            assertSame(request, it.request); assertSame(response, it.response)
            assertArrayEquals(raw, it.responseBytes())
        }
        assertSame(original, relayed); assertEquals(1, calls); assertTrue(retained!!.response.hasError())
        raw[0] = (raw[0].toInt() xor 1).toByte()
        assertArrayEquals(response.toByteArray(), retained!!.responseBytes())
        val exposed = retained!!.responseBytes(); exposed[0] = (exposed[0].toInt() xor 1).toByte()
        assertArrayEquals(response.toByteArray(), retained!!.responseBytes())
    }

    @Test fun savingFailureSuppressedWithoutMaskingOriginalError() {
        val original = AssertionError("original operation failure"); val saving = IllegalStateException("test-only save failure")
        val response = response(); var calls = 0
        assertSame(original, preserveOriginalTargetCacheFailure(request(), response, response.toByteArray(), original) {
            calls++; throw saving
        })
        assertEquals(1, calls); assertEquals(1, original.suppressed.size); assertSame(saving, original.suppressed.single())
    }

    @Test fun wrongOperationOrOversizedWireCannotReachReceiptCallback() {
        val response = response(); var calls = 0
        val wrong = RequestEnvelope.newBuilder().setExecute(ExecuteRequest.newBuilder()
            .setReadEnhancementGrants(ReadEnhancementGrantsRequest.newBuilder().setProfileId("test-only-profile"))).build()
        val wrongError = AssertionError("original operation failure")
        assertSame(wrongError, preserveOriginalTargetCacheFailure(wrong, response, response.toByteArray(), wrongError) { calls++ })
        assertEquals(1, wrongError.suppressed.size)
        val largeError = AssertionError("original operation failure")
        assertSame(largeError, preserveOriginalTargetCacheFailure(request(), response,
            ByteArray(AndroidControlV1Dispatcher.MAX_RESPONSE_BYTES + 1), largeError) { calls++ })
        assertEquals(1, largeError.suppressed.size); assertEquals(0, calls)
    }

    @Test fun absentCallbackCannotChangeOriginalFailure() {
        val response = response(); val original = AssertionError("original operation failure")
        assertSame(original, preserveOriginalTargetCacheFailure(request(), response, response.toByteArray(), original, null))
        assertTrue(original.suppressed.isEmpty())
    }
}

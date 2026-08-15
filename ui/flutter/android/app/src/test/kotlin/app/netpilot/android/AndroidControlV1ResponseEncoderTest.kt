package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.NegotiateRequest
import app.netpilot.contract.v1.NegotiateResponse
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.ResponseEnvelope
import app.netpilot.contract.v1.SchemaMetadata
import app.netpilot.contract.v1.TraceContext
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidControlV1ResponseEncoderTest {
    @Test
    fun `oversized traced response preserves strict correlation without serializing the payload`() {
        val trace = TraceContext.newBuilder()
            .setTraceparent("00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
            .setTracestate("a=${"x".repeat(510)}")
            .build()
        val request = request("response-limit-${"r".repeat(49)}", trace)
        val response = oversizedResponse(request, trace)
        val serialized = mutableListOf<ResponseEnvelope>()
        val encoder = AndroidControlV1ResponseEncoder { candidate ->
            serialized += candidate
            candidate.toByteArray()
        }

        assertTrue(response.serializedSize > AndroidControlV1Dispatcher.MAX_RESPONSE_BYTES)
        val bytes = encoder.encode(response, request)
        val fallback = ResponseEnvelope.parseFrom(bytes)

        assertEquals(1, serialized.size)
        assertEquals(ResponseEnvelope.ResponseCase.ERROR, serialized.single().responseCase)
        assertEquals(response.protocolVersion, fallback.protocolVersion)
        assertEquals(response.schemaFingerprint, fallback.schemaFingerprint)
        assertEquals(response.requestId, fallback.requestId)
        assertEquals(response.completedUnixMs, fallback.completedUnixMs)
        assertEquals(response.traceContext, fallback.traceContext)
        assertBoundedOversizeError(fallback, bytes)
    }

    @Test
    fun `oversized response without trace preserves absence and is deterministic`() {
        val request = request("response-limit-no-trace")
        val response = oversizedResponse(request)
        val serialized = mutableListOf<ResponseEnvelope>()
        val encoder = AndroidControlV1ResponseEncoder { candidate ->
            serialized += candidate
            candidate.toByteArray()
        }

        val first = encoder.encode(response, request)
        val second = encoder.encode(response, request)
        val fallback = ResponseEnvelope.parseFrom(first)

        assertArrayEquals(first, second)
        assertEquals(2, serialized.size)
        assertTrue(serialized.all { it.responseCase == ResponseEnvelope.ResponseCase.ERROR })
        assertEquals(request.requestId, fallback.requestId)
        assertFalse(fallback.hasTraceContext())
        assertBoundedOversizeError(fallback, first)
    }

    @Test
    fun `invalid correlation and oversized trace collapse to an uncorrelated bounded sentinel`() {
        val request = request("response-limit-invalid")
        val wrongRequestID = oversizedResponse(request).toBuilder()
            .setRequestId("different-request")
            .build()
        val wrongProtocol = oversizedResponse(request).toBuilder()
            .setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION + 1)
            .build()
        val hugeTrace = TraceContext.newBuilder()
            .setTraceparent("00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
            .setTracestate("x".repeat(AndroidControlV1Dispatcher.MAX_RESPONSE_BYTES))
            .build()
        val oversizedTrace = oversizedResponse(request, hugeTrace)

        listOf(wrongRequestID, wrongProtocol, oversizedTrace).forEach { invalid ->
            val serialized = mutableListOf<ResponseEnvelope>()
            val encoder = AndroidControlV1ResponseEncoder { candidate ->
                serialized += candidate
                candidate.toByteArray()
            }

            val first = encoder.encode(invalid, request)
            val second = encoder.encode(invalid, request)
            val sentinel = ResponseEnvelope.parseFrom(first)

            assertArrayEquals(first, second)
            assertTrue(serialized.all { it.responseCase == ResponseEnvelope.ResponseCase.ERROR })
            assertTrue(serialized.none { it === invalid })
            assertFalse(sentinel.hasRequestId())
            assertFalse(sentinel.hasTraceContext())
            assertEquals(1L, sentinel.completedUnixMs)
            assertBoundedOversizeError(sentinel, first)
        }
    }

    @Test
    fun `wire size mismatch still returns the direct bounded sentinel`() {
        val request = request("response-limit-wire-mismatch")
        val response = ResponseEnvelope.newBuilder()
            .setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId(request.requestId)
            .setCompletedUnixMs(COMPLETED_UNIX_MS)
            .setNegotiate(NegotiateResponse.getDefaultInstance())
            .build()
        var wireCalls = 0
        val encoder = AndroidControlV1ResponseEncoder {
            wireCalls += 1
            ByteArray(AndroidControlV1Dispatcher.MAX_RESPONSE_BYTES + 1)
        }

        val bytes = encoder.encode(response, request)
        val sentinel = ResponseEnvelope.parseFrom(bytes)

        assertEquals(1, wireCalls)
        assertFalse(sentinel.hasRequestId())
        assertFalse(sentinel.hasTraceContext())
        assertBoundedOversizeError(sentinel, bytes)
    }

    private fun request(
        requestID: String,
        trace: TraceContext? = null,
    ): RequestEnvelope =
        RequestEnvelope.newBuilder()
            .setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId(requestID)
            .setNegotiate(NegotiateRequest.getDefaultInstance())
            .apply {
                if (trace != null) {
                    traceContext = trace
                }
            }
            .build()

    private fun oversizedResponse(
        request: RequestEnvelope,
        trace: TraceContext? = null,
    ): ResponseEnvelope =
        ResponseEnvelope.newBuilder()
            .setProtocolVersion(request.protocolVersion)
            .setSchemaFingerprint(request.schemaFingerprint)
            .setRequestId(request.requestId)
            .setCompletedUnixMs(COMPLETED_UNIX_MS)
            .setNegotiate(
                NegotiateResponse.newBuilder()
                    .setPlatformVersion(
                        "x".repeat(AndroidControlV1Dispatcher.MAX_RESPONSE_BYTES),
                    ),
            )
            .apply {
                if (trace != null) {
                    traceContext = trace
                }
            }
            .build()

    private fun assertBoundedOversizeError(
        response: ResponseEnvelope,
        bytes: ByteArray,
    ) {
        assertTrue(bytes.size <= AndroidControlV1Dispatcher.MAX_RESPONSE_BYTES)
        assertEquals(response.serializedSize, bytes.size)
        assertEquals(ResponseEnvelope.ResponseCase.ERROR, response.responseCase)
        assertEquals(ErrorCode.ERROR_CODE_INTERNAL, response.error.code)
        assertEquals(ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST, response.error.origin)
        assertEquals("bridge response exceeds the transport limit", response.error.message)
        assertFalse(response.error.retryable)
        assertTrue(response.error.fieldViolationsList.isEmpty())
        assertEquals(
            mapOf("channel" to AndroidControlV1Registrar.CHANNEL),
            response.error.metadataMap,
        )
    }

    private companion object {
        const val COMPLETED_UNIX_MS = 1_735_689_600_123L
    }
}

package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MihomoConnectProbeClientTest {
    @Test
    fun `maps one bounded native batch without constructing an HTTP request`() {
        var nativeTags = ""
        var nativeHost = ""
        var nativePort = 0
        var nativeTimeout = 0
        val client = MihomoConnectProbeClient { tags, host, port, timeout ->
            nativeTags = tags
            nativeHost = host
            nativePort = port
            nativeTimeout = timeout
            """[
              {"tag":"DIRECT","success":true,"latency_ms":12},
              {"tag":"AUTO","success":false,"latency_ms":34,"failure_code":"timeout"}
            ]"""
        }

        val results = client.probe(
            MihomoConnectProbeRequest(
                tags = listOf("DIRECT", "AUTO"),
                host = "example.com",
                port = 443,
                timeoutMS = 2500,
            ),
        )

        assertEquals("[\"DIRECT\",\"AUTO\"]", nativeTags)
        assertEquals("example.com", nativeHost)
        assertEquals(443, nativePort)
        assertEquals(2500, nativeTimeout)
        assertEquals(2, results.size)
        assertTrue(results[0].success)
        assertEquals(12L, results[0].latencyMS)
        assertFalse(results[1].success)
        assertEquals(MihomoConnectProbeFailure.Timeout, results[1].failure)
    }

    @Test
    fun `malformed or uncorrelated native output fails the complete batch closed`() {
        val outputs = listOf(
            "not-json",
            "[]",
            """[{"tag":"AUTO","success":true,"latency_ms":1}]""",
            """[{"tag":"DIRECT","success":false,"latency_ms":1,"failure_code":"private endpoint detail"}]""",
            """[{"tag":"DIRECT","success":true,"latency_ms":-1}]""",
        )
        outputs.forEach { output ->
            val result = MihomoConnectProbeClient { _, _, _, _ -> output }.probe(
                MihomoConnectProbeRequest(
                    tags = listOf("DIRECT"),
                    host = "example.com",
                    port = 443,
                    timeoutMS = 1000,
                ),
            )
            assertEquals(1, result.size)
            assertEquals("DIRECT", result.single().tag)
            assertFalse(result.single().success)
            assertEquals(MihomoConnectProbeFailure.InvalidNativeResult, result.single().failure)
        }
    }

    @Test
    fun `native exception is sanitized and does not expose its message`() {
        val result = MihomoConnectProbeClient { _, _, _, _ ->
            error("private adapter endpoint and credential")
        }.probe(
            MihomoConnectProbeRequest(
                tags = listOf("DIRECT", "AUTO"),
                host = "example.com",
                port = 443,
                timeoutMS = 1000,
            ),
        )
        assertEquals(2, result.size)
        assertTrue(result.all { it.failure == MihomoConnectProbeFailure.NativeUnavailable })
        assertTrue(result.none { it.failure?.wireValue.orEmpty().contains("private") })
    }
}

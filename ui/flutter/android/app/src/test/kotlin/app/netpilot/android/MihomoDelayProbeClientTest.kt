package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.ByteArrayInputStream
import java.io.IOException
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.URL

class MihomoDelayProbeClientTest {
    @Test
    fun directPathUsesMihomoBuiltinProxyNameWithoutNormalizingOtherNames() {
        val client = MihomoDelayProbeClient()

        val direct = AndroidRuntimePath("direct")
        val named = AndroidRuntimePath("proxy_group", "Proxy Group")

        assertEquals("DIRECT", direct.tag)
        assertEquals("Proxy Group", named.tag)
        assertTrue(
            client.delayEndpoint(request(tag = direct.tag))
                .startsWith("http://127.0.0.1:39100/proxies/DIRECT/delay?"),
        )
    }

    @Test
    fun probeBuildsEncodedEndpointAndParsesSuccessfulDelay() {
        var capturedURL = ""
        var disconnected = false
        var connection: FakeHttpURLConnection? = null
        val client = MihomoDelayProbeClient(
            openConnection = { url ->
                capturedURL = url.toString()
                FakeHttpURLConnection(
                    url = url,
                    responseCode = 200,
                    inputBody = """{"delay":0}""",
                    onDisconnect = { disconnected = true },
                ).also { connection = it }
            },
            nowMs = sequenceClock(100, 145),
        )

        val result = client.probe(
            request(
                tag = "香港 VPS/Any TLS",
                targetURL = "https://www.google.com/search?q=net pilot",
                expected = "200-599",
            ),
        )

        assertTrue(result.success)
        assertEquals(0L, result.latencyMS)
        assertEquals(200, result.statusCode)
        assertEquals(45L, result.elapsedMS)
        assertTrue(disconnected)
        assertTrue(capturedURL.startsWith("http://127.0.0.1:39100/proxies/"))
        assertTrue(capturedURL.contains("%E9%A6%99%E6%B8%AF%20VPS%2FAny%20TLS"))
        assertTrue(capturedURL.contains("url=https%3A%2F%2Fwww.google.com%2Fsearch%3Fq%3Dnet%20pilot"))
        assertTrue(capturedURL.contains("timeout=5000"))
        assertTrue(capturedURL.contains("expected=200-599"))
        assertEquals("Bearer ${"a".repeat(64)}", connection?.getRequestProperty("Authorization"))
        assertFalse(request().toString().contains("a".repeat(64)))
        assertFalse(request(targetURL = "https://example.com/opaque").toString().contains("opaque"))
    }

    @Test
    fun groupDelayUsesTheAuthenticatedSelectorEndpointAndReadsAllMembers() {
        lateinit var connection: FakeHttpURLConnection
        val client = MihomoDelayProbeClient(openConnection = { url ->
            FakeHttpURLConnection(url, 200, """{"Tokyo":46,"US":312,"Unreachable":0}""")
                .also { connection = it }
        })

        assertEquals(mapOf("Tokyo" to 46, "US" to 312), client.probeGroup(request(tag = "Edge / 主")))
        assertTrue(connection.url.toString().startsWith(
            "http://127.0.0.1:39100/group/Edge%20%2F%20%E4%B8%BB/delay?",
        ))
        assertTrue(connection.url.query.endsWith("&selector-only=true"))
        assertTrue(connection.readTimeout > 30_000)
        assertEquals("Bearer ${"a".repeat(64)}", connection.getRequestProperty("Authorization"))
        assertFalse(connection.instanceFollowRedirects)
    }

    @Test
    fun groupDelayDistinguishesFailedMembersFromAnUnavailableBatch() {
        val timeout = MihomoDelayProbeClient(openConnection = { FakeHttpURLConnection(it, 504) })
        val unavailable = MihomoDelayProbeClient(openConnection = { FakeHttpURLConnection(it, 503) })

        assertEquals(emptyMap<String, Int>(), timeout.probeGroup(request()))
        assertNull(unavailable.probeGroup(request()))
    }

    @Test
    fun groupDelayRejectsAnOversizedReplyAndDisconnects() {
        val tooManyMembers = (1..513).joinToString(prefix = "{", postfix = "}") { "\"Member $it\":1" }
        for (body in listOf(tooManyMembers, " ".repeat(1024 * 1024 + 1))) {
            var disconnected = false
            val client = MihomoDelayProbeClient(openConnection = { url ->
                FakeHttpURLConnection(url, 200, body, onDisconnect = { disconnected = true })
            })

            assertNull(client.probeGroup(request()))
            assertTrue(disconnected)
        }
    }

    @Test
    fun probeReturnsMissingDelayForSuccessfulResponseWithoutDelayField() {
        val client = MihomoDelayProbeClient(
            openConnection = { url ->
                FakeHttpURLConnection(url = url, responseCode = 200, inputBody = """{"ok":true}""")
            },
            nowMs = sequenceClock(10, 12),
        )

        val result = client.probe(request())

        assertFalse(result.success)
        assertEquals(-1L, result.latencyMS)
        assertEquals(200, result.statusCode)
        assertEquals("missing delay", result.failureReason)
    }

    @Test
    fun probeNormalizesMihomoDelayTestFailures() {
        val client = MihomoDelayProbeClient(
            openConnection = { url ->
                FakeHttpURLConnection(
                    url = url,
                    responseCode = 503,
                    errorBody = """{"message":"An error occurred in the delay test"}""",
                )
            },
            nowMs = sequenceClock(20, 25),
        )

        val result = client.probe(request())

        assertFalse(result.success)
        assertEquals(503, result.statusCode)
        assertEquals(5L, result.elapsedMS)
        assertEquals("probe URL unreachable through this path", result.failureReason)
    }

    @Test
    fun probeUsesJsonErrorDetailAndFallsBackToHttpStatus() {
        assertEquals("remote refused", delayProbeFailureMessage(500, """{"error":"remote refused"}"""))
        assertEquals("plain failure", delayProbeFailureMessage(502, "plain failure"))
        assertEquals("probe URL unreachable through this path", delayProbeFailureMessage(503, ""))
        assertEquals("http 418", delayProbeFailureMessage(418, ""))
    }

    @Test
    fun probeRejectsBlankTagWithoutOpeningConnection() {
        var opened = false
        val client = MihomoDelayProbeClient(openConnection = {
            opened = true
            FakeHttpURLConnection(it, 200, """{"delay":1}""")
        })

        val result = client.probe(request(tag = "  "))

        assertFalse(opened)
        assertFalse(result.success)
        assertEquals("empty path tag", result.failureReason)
    }

    @Test
    fun probeRejectsMissingOrMalformedControllerAuthorizationWithoutOpeningConnection() {
        var opened = false
        val client = MihomoDelayProbeClient(openConnection = {
            opened = true
            FakeHttpURLConnection(it, 200, """{"delay":1}""")
        })

        listOf("", "a".repeat(63), "G".repeat(64)).forEach { secret ->
            val result = client.probe(request(controllerSecret = secret))

            assertFalse(result.success)
            assertEquals("controller authorization unavailable", result.failureReason)
        }
        assertFalse(opened)
    }

    @Test
    fun probeReturnsConnectionExceptionAsFailureReason() {
        val client = MihomoDelayProbeClient(
            openConnection = { throw IOException("connection refused") },
            nowMs = sequenceClock(30, 70),
        )

        val result = client.probe(request())

        assertFalse(result.success)
        assertEquals(40L, result.elapsedMS)
        assertEquals("connection refused", result.failureReason)
    }

    private fun request(
        tag: String = "Proxy",
        targetURL: String = "https://example.com/",
        expected: String = "200-599",
        controllerSecret: String = "a".repeat(64),
    ) = MihomoDelayProbeRequest(
        clashPort = 39100,
        tag = tag,
        targetURL = targetURL,
        timeoutMS = 5000,
        expected = expected,
        controllerSecret = controllerSecret,
    )

    private fun sequenceClock(vararg values: Long): () -> Long {
        var index = 0
        return {
            val value = values[minOf(index, values.lastIndex)]
            index++
            value
        }
    }
}

private class FakeHttpURLConnection(
    url: URL,
    private val responseCode: Int,
    private val inputBody: String = "",
    private val errorBody: String = "",
    private val onDisconnect: () -> Unit = {},
) : HttpURLConnection(url) {
    override fun disconnect() {
        onDisconnect()
    }

    override fun usingProxy(): Boolean = false

    override fun connect() {}

    override fun getResponseCode(): Int = responseCode

    override fun getInputStream(): InputStream {
        return ByteArrayInputStream(inputBody.toByteArray())
    }

    override fun getErrorStream(): InputStream {
        return ByteArrayInputStream(errorBody.toByteArray())
    }
}

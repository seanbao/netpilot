package app.netpilot.android

import java.io.Closeable
import java.io.IOException
import java.net.InetAddress
import java.net.URI
import java.security.MessageDigest
import java.security.cert.CertificateExpiredException
import java.util.concurrent.TimeUnit
import javax.net.ssl.SSLException
import javax.net.ssl.SSLHandshakeException
import okhttp3.Protocol
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okhttp3.mockwebserver.SocketPolicy
import okhttp3.tls.HandshakeCertificates
import okhttp3.tls.HeldCertificate
import okio.Buffer
import org.junit.Assert.*
import org.junit.Test
import org.json.JSONArray
import org.json.JSONException
import org.json.JSONObject

class CompleteDownloadClientTest {
    private val body = ByteArray(1024 * 1024) { (it % 251).toByte() }

    @Test fun `one full resource requires verified TLS exact body and EOF`() {
        Fixture().use { fixture ->
            fixture.server.enqueue(response(body))
            var callbacks = 0
            val result = fixture.download(body) { evidence ->
                callbacks++
                assertEquals(0, fixture.server.requestCount)
                assertEquals(true, evidence["tls_identity_verified"])
                assertEquals("not_started", evidence["http_request_state"])
                assertTrue((evidence["application_local_port"] as Int) > 0)
            }
            assertEquals(1, callbacks)
            assertEquals(result.toString(), true, result["success"])
            assertEquals(body.size, result["complete_response_bytes"])
            assertEquals(sha(body), result["response_body_sha256"])
            assertEquals(true, result["response_eof"])
            val request = fixture.server.takeRequest(1, TimeUnit.SECONDS)!!
            assertEquals("GET", request.method)
            assertEquals("/v1/download/req-one", request.path)
            assertEquals("identity", request.getHeader("Accept-Encoding"))
            assertNull(request.getHeader("Cookie"))
            assertNull(request.getHeader("Authorization"))
            assertNull(request.getHeader("Range"))
            assertEquals(1, fixture.server.requestCount)
        }
    }

    @Test fun `HTTP 200 and partial bytes retain failure evidence without retry`() {
        Fixture().use { fixture ->
            val partial = body.copyOf(64 * 1024)
            fixture.server.enqueue(response(partial).setHeader("Content-Length", body.size))
            val result = fixture.download(body)
            assertEquals(false, result["success"])
            assertEquals(200, result["observed_http_status"])
            assertEquals(partial.size, result["observed_body_bytes"])
            assertEquals(sha(partial), result["observed_body_sha256"])
            assertEquals("complete_http_body", result["failure_phase"])
            assertFalse(result.containsKey("complete_response_bytes"))
            assertEquals(1, fixture.server.requestCount)
        }
    }

    @Test fun `complete length with incorrect bytes is not a successful download`() {
        Fixture().use { fixture ->
            fixture.server.enqueue(response(body))
            val result = fixture.download(body, expectedSha = "0".repeat(64))
            assertEquals(false, result["success"])
            assertEquals(body.size, result["observed_body_bytes"])
            assertEquals("BodyHashMismatch", result["failure_type"])
            assertFalse(result.containsKey("complete_response_bytes"))
        }
    }

    @Test fun `redirect ambiguous framing and extra bytes never count as complete`() {
        val responses = listOf(
            MockResponse().setResponseCode(302).setHeader("Location", "https://download.test/other"),
            response(body).addHeader("Content-Length", body.size),
            MockResponse().setChunkedBody(Buffer().write(body), 8192),
            response(body + byteArrayOf(1)).setHeader("Content-Length", body.size),
        )
        for (response in responses) Fixture().use { fixture ->
            fixture.server.enqueue(response.setHeader("Connection", "close"))
            val result = fixture.download(body)
            assertEquals(false, result["success"])
            assertFalse(result.containsKey("complete_response_bytes"))
            assertEquals(1, fixture.server.requestCount)
        }
    }

    @Test fun `whole transfer deadline closes a trickling connection`() {
        Fixture().use { fixture ->
            fixture.server.enqueue(response(body).throttleBody(64 * 1024, 5, TimeUnit.SECONDS))
            val result = fixture.download(body, timeoutMs = 1500)
            assertEquals(false, result["success"])
            assertEquals(true, result["deadline_exceeded"])
            assertTrue((result["observed_body_bytes"] as Int) in 1 until body.size)
            assertTrue((result["elapsed_ms"] as Double) < 4000)
            assertEquals(1, fixture.server.requestCount)
        }
    }

    @Test fun `wrong TLS identity and rejected route correlation send no GET`() {
        Fixture(certificateHost = "another.test").use { fixture ->
            val result = fixture.download(body)
            assertEquals(false, result["success"])
            assertEquals("tls_identity", result["failure_phase"])
            assertEquals("not_started", result["http_request_state"])
            assertEquals(0, fixture.server.requestCount)
        }
        Fixture().use { fixture ->
            val result = fixture.download(body) { error("route owner changed") }
            assertEquals(false, result["success"])
            assertEquals("native_flow_correlation", result["failure_phase"])
            assertEquals("not_started", result["http_request_state"])
            assertEquals(0, fixture.server.requestCount)
        }
    }

    @Test fun `short responses cannot be relabeled as complete download fixtures`() {
        Fixture().use { fixture ->
            assertThrows(IllegalArgumentException::class.java) {
                fixture.download(body.copyOf(64 * 1024))
            }
            assertEquals(0, fixture.server.requestCount)
        }
    }

    @Test fun `actual rejected TLS hostname retains safe types before any HTTP request`() {
        Fixture(certificateHost = "another.test").use { fixture ->
            var callbacks = 0
            val result = fixture.download(body) { callbacks++ }
            val types = result["failure_types"] as List<*>
            assertEquals(false, result["success"])
            assertEquals("tls_identity", result["failure_phase"])
            assertEquals("not_started", result["http_request_state"])
            assertEquals("SSLHandshakeException", types.first())
            assertTrue(types.contains("CertificateException"))
            assertTrue(types.size in 1..8)
            assertTrue(types.all { it is String && it.matches(Regex("[A-Za-z][A-Za-z0-9]{0,63}")) })
            assertEquals(types, appendedFailureTypes(result))
            assertThrows(JSONException::class.java) {
                JSONObject().put("failure_types", result["failure_types"]).getJSONArray("failure_types")
            }
            assertEquals(0, callbacks)
            assertEquals(0, fixture.server.requestCount)
        }
    }

    @Test fun `nested failure after real TLS retains only standard type labels and no messages`() {
        Fixture().use { fixture ->
            val failure = SSLHandshakeException("SECRET_HOST_CERT_TOKEN").apply {
                initCause(CertificateExpiredException("SECRET_CERT_CONTENT"))
            }
            val result = fixture.download(body) { throw failure }
            assertEquals(true, result["tls_identity_verified"])
            assertEquals(false, result["success"])
            assertEquals("native_flow_correlation", result["failure_phase"])
            assertEquals(listOf("SSLHandshakeException", "CertificateExpiredException"), result["failure_types"])
            assertEquals(result["failure_types"], appendedFailureTypes(result))
            assertFalse(result.toString().contains("SECRET_"))
            assertEquals("not_started", result["http_request_state"])
            assertEquals(0, fixture.server.requestCount)
        }
    }

    @Test fun `long cyclic and unknown failures stay bounded without a second request`() {
        val cycle = IOException("SECRET_CYCLE").also { first ->
            val second = SSLException("SECRET_CYCLE")
            first.initCause(second)
            second.initCause(first)
        }
        var long: Throwable = CertificateExpiredException("SECRET_DEEP")
        repeat(12) { long = IOException("SECRET_DEEP", long) }
        val unknown = object : RuntimeException("SECRET_UNKNOWN") {}
        for ((failure, expected) in listOf(
            cycle to listOf("IOException", "SSLException"),
            long to List(8) { "IOException" },
            unknown to listOf("UnknownFailure"),
        )) Fixture().use { fixture ->
            val result = fixture.download(body) { throw failure }
            assertEquals(true, result["tls_identity_verified"])
            assertEquals(false, result["success"])
            assertEquals(expected, result["failure_types"])
            assertEquals(expected.first(), result["failure_type"])
            assertEquals(result["failure_types"], appendedFailureTypes(result))
            assertFalse(result.toString().contains("SECRET_"))
            assertEquals("not_started", result["http_request_state"])
            assertEquals(0, fixture.server.requestCount)
        }
    }

    private fun appendedFailureTypes(result: Map<String, Any>): List<String> {
        assertTrue(result["failure_types"] is List<*>)
        val row = JSONObject().put("preserved_context", "own")
        CompleteDownloadClient.appendResult(row, result)
        assertTrue(row.get("failure_types") is JSONArray)
        assertEquals("own", row.getString("preserved_context"))
        val roundTrip = JSONObject(row.toString()).getJSONArray("failure_types")
        assertEquals(row.getJSONArray("failure_types").length(), roundTrip.length())
        return (0 until roundTrip.length()).map(roundTrip::getString)
    }

    private fun response(bytes: ByteArray) = MockResponse()
        .setSocketPolicy(SocketPolicy.DISCONNECT_AT_END)
        .setHeader("Content-Type", "application/octet-stream")
        .setHeader("Connection", "close")
        .setBody(Buffer().write(bytes))

    private inner class Fixture(certificateHost: String = "download.test") : Closeable {
        val certificate = HeldCertificate.Builder().commonName(certificateHost).addSubjectAlternativeName(certificateHost).build()
        val server = MockWebServer().apply {
            protocols = listOf(Protocol.HTTP_1_1)
            useHttps(HandshakeCertificates.Builder().heldCertificate(certificate).build().sslSocketFactory(), false)
            start(InetAddress.getByName("127.0.0.1"), 0)
        }
        val trust = HandshakeCertificates.Builder().addTrustedCertificate(certificate.certificate).build()
        fun download(
            expected: ByteArray, timeoutMs: Int = 10000, expectedSha: String = sha(expected),
            onConnected: (MutableMap<String, Any>) -> Unit = {},
        ): Map<String, Any> = CompleteDownloadClient.download(
            URI("https://download.test:${server.port}/v1/download/req-one"), InetAddress.getByName("127.0.0.1"),
            timeoutMs, expected.size, expectedSha, trust.sslSocketFactory(), onConnected,
        )
        override fun close() { server.shutdown() }
    }

    private fun sha(bytes: ByteArray) = MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it.toInt() and 255) }
}

package app.netpilot.android

import android.os.SystemClock
import java.net.InetSocketAddress
import java.net.Socket
import java.net.URI
import java.security.cert.X509Certificate
import java.util.UUID
import javax.net.ssl.SNIHostName
import javax.net.ssl.SSLContext
import javax.net.ssl.SSLSocket
import org.json.JSONObject

/** One public GET fixture; no server-side receipts or generic Internet success claim. */
internal class AndroidTargetLabPublicProbe(source: JSONObject) {
    val host = source.getString("host").also { check(it == "www.baidu.com") }
    val address = source.getString("address").also {
        val octets = it.split('.').map(String::toInt)
        check(octets.size == 4 && octets.all { n -> n in 0..255 })
        check(octets[0] !in setOf(0, 10, 127, 169, 172, 192, 198) && octets[0] < 224)
    }
    val path = source.getString("path").also { check(it == "/favicon.ico") }
    private val expectedSHA = source.getString("body_sha256").also { check(Regex("[0-9a-f]{64}").matches(it)) }
    private val expectedBytes = source.getInt("body_bytes").also { check(it in 1..64 * 1024) }
    val target = AndroidTargetLabTarget("alpha", URI("https://$host:443$path"), "DIRECT", false)

    fun request(label: String, timeoutMS: Int, onConnected: (JSONObject) -> Unit,
                onTransportConnected: ((JSONObject) -> Unit)? = null): JSONObject {
        val row = JSONObject().put("request_id", "req-${UUID.randomUUID().toString().replace("-", "")}")
            .put("target", "alpha").put("label", label).put("hostname", host).put("port", 443)
            .put("baseline_control", false).put("expected_egress", "DIRECT").put("protocol", "tcp")
            .put("evidence_scope", "public_tls_http_body_and_native_route; no_source_socket_receipt")
            .put("expected_body_sha256", expectedSHA).put("expected_body_bytes", expectedBytes)
            .put("started_unix_ms", System.currentTimeMillis()).put("http_request_state", "not_started")
        val start = SystemClock.elapsedRealtimeNanos()
        var phase = "system_tcp_connect"
        val plain = Socket()
        try {
            plain.soTimeout = timeoutMS
            plain.connect(InetSocketAddress(host, 443), timeoutMS)
            row.put("application_local_port", plain.localPort).put("application_tcp_connected", true)
            if (onTransportConnected != null) {
                // Correlate the real route while it is still alive, including a
                // controlled path whose peer will close the TLS handshake.
                phase = "native_flow_correlation"
                onTransportConnected(row)
            }
            phase = "tls_identity"
            (SSLContext.getDefault().socketFactory.createSocket(plain, host, 443, true) as SSLSocket).use { socket ->
                socket.soTimeout = timeoutMS
                socket.sslParameters = socket.sslParameters.apply {
                    endpointIdentificationAlgorithm = "HTTPS"
                    serverNames = listOf(SNIHostName(host))
                }
                socket.startHandshake()
                row.put("tls_identity_verified", true).put("tls_identity_status", "verified")
                    .put("tls_trust", "platform_default_trust_store_and_https_hostname")
                    .put("tls_leaf_sha256", targetLabSHA256((socket.session.peerCertificates.first() as X509Certificate).encoded))
                phase = "native_flow_correlation"
                onConnected(row)
                phase = "http_response"
                row.put("http_request_state", "write_started")
                socket.outputStream.write("GET $path HTTP/1.1\r\nHost: $host\r\nConnection: close\r\nAccept-Encoding: identity\r\nCache-Control: no-cache\r\n\r\n".toByteArray(Charsets.US_ASCII))
                socket.outputStream.flush()
                row.put("http_request_state", "sent")
                val input = socket.inputStream.buffered()
                var headerBytes = 0
                fun line(): String {
                    val result = StringBuilder()
                    while (true) {
                        val ch = input.read()
                        check(ch >= 0 && ++headerBytes <= 16 * 1024)
                        if (ch == 13) { check(input.read() == 10); headerBytes++; return result.toString() }
                        check(ch in 32..126); result.append(ch.toChar())
                    }
                }
                check(line().matches(Regex("HTTP/1\\.[01] 200(?: .*)?")))
                val headers = linkedMapOf<String, String>()
                while (true) {
                    val text = line(); if (text.isEmpty()) break
                    val colon = text.indexOf(':'); check(colon > 0)
                    val name = text.substring(0, colon).lowercase()
                    if (name in setOf("content-length", "transfer-encoding", "content-encoding")) check(name !in headers)
                    headers[name] = text.substring(colon + 1).trim()
                }
                check(headers["transfer-encoding"] == null && headers["content-encoding"].let { it == null || it == "identity" })
                check(headers["content-length"]?.toIntOrNull() == expectedBytes)
                row.put("observed_http_status", 200).put("observed_content_length", expectedBytes)
                phase = "complete_http_body"
                val body = ByteArray(expectedBytes)
                var offset = 0
                try {
                    while (offset < body.size) {
                        val count = input.read(body, offset, body.size - offset)
                        check(count > 0) { "HTTP body ended before Content-Length" }
                        if (offset == 0) row.put("first_body_byte_elapsed_ms", (SystemClock.elapsedRealtimeNanos() - start) / 1_000_000.0)
                        offset += count
                        row.put("last_body_progress_elapsed_ms", (SystemClock.elapsedRealtimeNanos() - start) / 1_000_000.0)
                    }
                } finally {
                    // Keep actual partial progress even when the socket closes
                    // or times out; it is not a completion or routing signal.
                    row.put("observed_body_bytes", offset).put("observed_body_sha256", targetLabSHA256(body.copyOf(offset)))
                }
                check(input.read() == -1 && targetLabSHA256(body) == expectedSHA)
                row.put("http_status", 200).put("complete_response_bytes", body.size)
                    .put("response_body_sha256", targetLabSHA256(body)).put("success", true)
            }
        } catch (failure: Throwable) {
            row.put("success", false).put("failure_type", failure.javaClass.simpleName).put("failure_phase", phase)
                .put("failure_causes", AndroidTargetFailureEvidence.causes(failure))
        } finally {
            plain.close()
            row.put("ended_unix_ms", System.currentTimeMillis()).put("elapsed_ms", (SystemClock.elapsedRealtimeNanos() - start) / 1_000_000.0)
        }
        return row
    }
}

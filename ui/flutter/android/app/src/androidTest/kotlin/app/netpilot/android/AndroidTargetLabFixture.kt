package app.netpilot.android

import android.os.Bundle
import android.os.SystemClock
import android.content.Context
import java.io.File
import java.net.InetSocketAddress
import java.net.Socket
import java.net.URI
import java.security.KeyStore
import java.security.MessageDigest
import java.security.cert.CertificateFactory
import java.security.cert.X509Certificate
import java.util.UUID
import javax.net.ssl.SNIHostName
import javax.net.ssl.SSLContext
import javax.net.ssl.SSLSocket
import javax.net.ssl.TrustManagerFactory
import org.json.JSONArray
import org.json.JSONObject

internal data class AndroidTargetLabTarget(val name: String, val url: URI, val expectedEgress: String, val baselineControl: Boolean)

internal class AndroidTargetLabFixture private constructor(
    val runID: String,
    val sourceSHA256: String,
    val source: JSONObject,
    val directory: File,
    val proxyName: String,
    val proxyHost: String,
    val proxyPort: Int,
    val dnsAddress: String,
    val timeoutMS: Int,
    val hotRounds: Int,
    val targets: List<AndroidTargetLabTarget>,
    private val tls: SSLContext,
    val trustFacts: JSONObject,
) {
    val publicProbe: AndroidTargetLabPublicProbe? = source.optJSONObject("public_probe")?.let(::AndroidTargetLabPublicProbe)
    val controls: List<AndroidTargetLabTarget> get() = if (publicProbe != null) emptyList() else targets.filter { it.baselineControl }
    val alpha: AndroidTargetLabTarget get() = publicProbe?.target ?: targets.single { it.name == "alpha" }
    val beta: AndroidTargetLabTarget get() = targets.single { it.name == "beta" }

    fun downloadTargets(): List<AndroidTargetLabDownloadTarget> {
        check(publicProbe == null)
        val entries = source.getJSONObject("manifest").getJSONArray("download_targets")
        val business = (0 until entries.length()).map(entries::getJSONObject).filter { it.getString("scope") == "business" }
        check(business.map { it.getString("name") }.toSet() == setOf("download", "download-control") && business.size == 2)
        return business.map { item ->
            val name = item.getString("name")
            val uri = URI(item.getString("url"))
            check(uri.scheme == "https" && uri.host == "$name.business.$runID.targetlab.test" && uri.port in 1..65535)
            check(uri.rawUserInfo == null && uri.rawQuery == null && uri.rawFragment == null && uri.path.isNullOrEmpty())
            val bytes = item.getInt("body_bytes"); check(bytes == 1024 * 1024)
            val hash = item.getString("body_sha256"); check(hash.matches(Regex("[0-9a-f]{64}")))
            val partial = item.getInt("stall_after_bytes")
            check(partial == if (name == "download") 64 * 1024 else 0)
            AndroidTargetLabDownloadTarget(AndroidTargetLabTarget(name, uri, "CONTROLLED_PROXY", true), bytes, hash, partial)
        }.also { check(it[0].target.url.port == it[1].target.url.port) }
    }

    fun download(context: Context, target: AndroidTargetLabDownloadTarget, label: String, onConnected: (JSONObject) -> Unit): JSONObject =
        AndroidTargetLabDownload.request(context, target, label, timeoutMS, tls.socketFactory, trustFacts, onConnected)

    fun yaml(isolatePublicTarget: Boolean = false, downloadControls: Boolean = false): String = buildString {
        check(!isolatePublicTarget || publicProbe != null)
        check(!downloadControls || !isolatePublicTarget && publicProbe == null)
        append("mode: rule\nlog-level: debug\nipv6: false\nallow-lan: false\n")
        publicProbe?.let { append("hosts:\n  ${it.host}: ${it.address}\n") }
        append("dns:\n  enable: true\n  ipv6: false\n  enhanced-mode: fake-ip\n  fake-ip-range: 198.18.0.1/16\n")
        append("  nameserver:\n    - udp://$dnsAddress\n  default-nameserver:\n    - udp://$dnsAddress\n")
        append("proxies:\n  - name: $proxyName\n    type: http\n    server: $proxyHost\n    port: $proxyPort\n")
        append("rules:\n")
        append("  - DOMAIN,${alpha.url.host},$proxyName\n")
        if (source.optBoolean("rule_shadow_check", false)) {
            check(isolatePublicTarget)
            val probe = checkNotNull(publicProbe)
            append("  - AND,((DOMAIN,${probe.host}),(IP-CIDR,${probe.address}/32)),DIRECT\n")
        }
        controls.forEach { target -> append("  - DOMAIN,${target.url.host},${if (target.expectedEgress == "DIRECT") "DIRECT" else proxyName}\n") }
        if (downloadControls) downloadTargets().forEach { append("  - DOMAIN,${it.target.url.host},$proxyName\n") }
        append("  - MATCH,${if (isolatePublicTarget) "REJECT" else proxyName}\n")
    }

    /** Every byte uses the process's default network and therefore its existing system VPN. */
    fun request(target: AndroidTargetLabTarget, label: String, onConnected: (JSONObject) -> Unit): JSONObject {
        publicProbe?.let { return it.request(label, timeoutMS, onConnected) }
        val id = "req-${UUID.randomUUID().toString().replace("-", "") }"
        val row = JSONObject().put("request_id", id).put("target", target.name).put("label", label)
            .put("hostname", target.url.host).put("port", target.url.port).put("protocol", "tcp")
            .put("baseline_control", target.baselineControl).put("expected_egress", target.expectedEgress)
        val started = System.currentTimeMillis()
        val monotonic = SystemClock.elapsedRealtimeNanos()
        row.put("started_unix_ms", started).put("tls_trust", JSONObject(trustFacts.toString()))
            .put("configured_sni", target.url.host).put("endpoint_identification_algorithm", "HTTPS")
            .put("tls_identity_status", "not_started").put("http_request_state", "not_started")
        val phases = JSONObject(); row.put("phase_started_unix_ms", phases)
        fun mark(name: String): String { phases.put(name, System.currentTimeMillis()); return name }
        var phase = mark("system_tcp_connect")
        val plain = Socket()
        try {
            plain.soTimeout = timeoutMS
            plain.tcpNoDelay = true
            plain.connect(InetSocketAddress(target.url.host, target.url.port), timeoutMS)
            row.put("application_local_socket", plain.localSocketAddress.toString()).put("application_local_port", plain.localPort)
            row.put("application_tcp_connected", true) // A system/TUN socket; not proof of upstream access.
            row.put("tls_identity_status", "in_progress")
            phase = mark("tls_identity")
            (tls.socketFactory.createSocket(plain, target.url.host, target.url.port, true) as SSLSocket).use { socket ->
                socket.soTimeout = timeoutMS
                socket.sslParameters = socket.sslParameters.apply {
                    endpointIdentificationAlgorithm = "HTTPS"
                    serverNames = listOf(SNIHostName(target.url.host))
                }
                socket.startHandshake()
                val leaf = socket.session.peerCertificates.first() as X509Certificate
                row.put("tls_leaf_sha256", targetLabSHA256(leaf.encoded)).put("tls_protocol", socket.session.protocol)
                    .put("tls_cipher_suite", socket.session.cipherSuite).put("tls_identity_verified", true)
                    .put("tls_identity_status", "verified")
                phase = mark("native_flow_correlation")
                onConnected(row)
                phase = mark("http_response_headers")
                val request = "GET /v1/receipt/$id HTTP/1.1\r\nHost: ${target.url.rawAuthority}\r\nConnection: close\r\nAccept: application/json\r\nAccept-Encoding: identity\r\nCache-Control: no-cache\r\n\r\n"
                row.put("http_request_state", "write_started")
                socket.outputStream.write(request.toByteArray(Charsets.US_ASCII))
                socket.outputStream.flush()
                row.put("http_request_state", "sent")
                val input = socket.inputStream.buffered()
                var headerBytes = 0
                fun line(): String {
                    val value = StringBuilder()
                    while (true) {
                        val ch = input.read()
                        check(ch >= 0 && ++headerBytes <= 16 * 1024) { "incomplete or oversized HTTP headers" }
                        if (ch == 13) { check(input.read() == 10); headerBytes++; return value.toString() }
                        check(ch in 32..126) { "non-ASCII HTTP header" }
                        value.append(ch.toChar())
                    }
                }
                val statusLine = line()
                Regex("HTTP/1\\.[01] ([0-9]{3})(?: .*)?").matchEntire(statusLine)?.let {
                    row.put("observed_http_status", it.groupValues[1].toInt())
                }
                check(statusLine.matches(Regex("HTTP/1\\.[01] 200(?: .*)?"))) { "controlled source did not return HTTP 200" }
                val headers = linkedMapOf<String, String>()
                while (true) {
                    val line = line()
                    if (line.isEmpty()) break
                    val colon = line.indexOf(':'); check(colon > 0)
                    val name = line.substring(0, colon).lowercase()
                    check(name !in headers) { "duplicate HTTP response header" }
                    headers[name] = line.substring(colon + 1).trim()
                }
                check(headers["transfer-encoding"] == null && headers["content-encoding"].let { it == null || it == "identity" })
                check(headers["content-type"]?.startsWith("application/json") == true)
                val length = headers["content-length"]?.toIntOrNull()
                check(length != null && length in 1..64 * 1024)
                phase = mark("complete_http_body")
                val body = ByteArray(length)
                var received = 0
                while (received < length) {
                    val n = input.read(body, received, length - received)
                    check(n > 0) { "incomplete controlled response" }; received += n
                }
                check(input.read() == -1) { "unexpected bytes after complete controlled response" }
                row.put("complete_body_received", true).put("observed_body_bytes", body.size)
                    .put("observed_body_sha256", targetLabSHA256(body))
                phase = mark("response_identity_and_payload")
                val decoded = body.toString(Charsets.UTF_8)
                check(decoded.toByteArray(Charsets.UTF_8).contentEquals(body)) { "response is not UTF-8" }
                val value = JSONObject(decoded)
                check(value.getString("run_id") == runID && value.getString("request_id") == id)
                check(value.getString("target") == target.name && value.getString("scope") == "business")
                val expectedPayload = ("netpilot-targetlab-v1:$runID:${target.name}:$id\n").repeat(64)
                check(value.getString("payload") == expectedPayload)
                check(value.getString("payload_sha256") == targetLabSHA256(expectedPayload.toByteArray(Charsets.UTF_8)))
                check(value.getString("egress") == target.expectedEgress) { "source socket observed the wrong egress" }
                check(value.getString("observed_peer").isNotEmpty() && value.getString("observed_local").isNotEmpty())
                check((target.expectedEgress == "CONTROLLED_PROXY") == value.optString("connection_id").isNotEmpty())
                row.put("http_status", 200).put("complete_response_bytes", body.size).put("response_body_sha256", targetLabSHA256(body))
                    .put("server_response", value).put("success", true)
            }
        } catch (failure: Throwable) {
            row.put("success", false).put("failure_type", failure.javaClass.simpleName).put("failure_phase", phase)
                .put("failure_causes", AndroidTargetFailureEvidence.causes(failure))
            if (phase == "tls_identity") row.put("tls_identity_status", "not_completed")
        } finally {
            try { plain.close() } catch (close: Exception) { row.put("socket_close_causes", AndroidTargetFailureEvidence.causes(close)) }
            row.put("ended_unix_ms", System.currentTimeMillis())
                .put("elapsed_ms", (SystemClock.elapsedRealtimeNanos() - monotonic) / 1_000_000.0)
        }
        return row
    }

    companion object {
        fun load(context: Context, args: Bundle): AndroidTargetLabFixture {
            val relative = args.getString("netpilotTargetLabFixture").orEmpty()
            check(Regex("targetlab/[0-9a-f]{16}/fixture\\.json").matches(relative))
            val file = File(context.filesDir, relative).canonicalFile
            val directory = checkNotNull(file.parentFile)
            check(directory.parentFile == File(context.filesDir, "targetlab").canonicalFile)
            check(file.isFile && file.length() in 1..256 * 1024)
            val bytes = file.readBytes()
            val hash = targetLabSHA256(bytes)
            check(hash == args.getString("netpilotTargetLabFixtureSha256")) { "fixture bytes differ" }
            val value = JSONObject(bytes.toString(Charsets.UTF_8))
            check(value.getInt("schema_version") == 1)
            val manifest = value.getJSONObject("manifest")
            check(manifest.getInt("schema_version") in 1..2)
            val run = manifest.getString("run_id")
            check(Regex("[0-9a-f]{16}").matches(run) && directory.name == run)
            val proxyName = value.getString("proxy_name")
            check(proxyName == "TargetLabProxy")
            fun endpoint(key: String): Pair<String, Int> {
                val endpoint = manifest.getString(key)
                val parts = endpoint.split(':'); check(parts.size == 2)
                val octets = parts[0].split('.').map(String::toInt)
                check(octets.size == 4 && octets.all { it in 0..255 } && octets[0] !in setOf(0, 127))
                val port = parts[1].toInt(); check(port in 1..65535)
                return parts[0] to port
            }
            val proxy = endpoint("proxy_address")
            endpoint("dns_address")
            val ca = manifest.getString("ca_pem").toByteArray(Charsets.US_ASCII)
            val certificates = CertificateFactory.getInstance("X.509").generateCertificates(ca.inputStream())
            check(certificates.size == 1 && (certificates.single() as X509Certificate).basicConstraints >= 0)
            val caCertificate = certificates.single() as X509Certificate
            val trustFacts = JSONObject().put("trust_scope", "this_fixture_only_not_system_or_mihomo_trust")
                .put("ca_sha256", targetLabSHA256(caCertificate.encoded))
                .put("ca_not_before_unix_ms", caCertificate.notBefore.time).put("ca_not_after_unix_ms", caCertificate.notAfter.time)
                .put("ca_public_key_algorithm", caCertificate.publicKey.algorithm)
                .put("certificate_validation", "default_trust_manager_with_exact_run_ca")
            val store = KeyStore.getInstance(KeyStore.getDefaultType()).apply { load(null); setCertificateEntry("this-targetlab-run", certificates.single()) }
            val trust = TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm()).apply { init(store) }
            val tls = SSLContext.getInstance("TLS").apply { init(null, trust.trustManagers, null) }
            val targets = manifest.getJSONArray("targets")
            val business = (0 until targets.length()).map(targets::getJSONObject).filter { it.getString("scope") == "business" }.associateBy { it.getString("name") }
            val controls = value.optJSONArray("rule_controls") ?: JSONArray().apply {
                if (business.keys.containsAll(listOf("gamma", "delta"))) {
                    put(JSONObject().put("target_name", "gamma").put("expected_egress", "DIRECT"))
                    put(JSONObject().put("target_name", "delta").put("expected_egress", "CONTROLLED_PROXY"))
                }
            }
            check(controls.length() in setOf(0, 2))
            val expected = linkedMapOf("alpha" to "DIRECT", "beta" to "CONTROLLED_PROXY")
            for (i in 0 until controls.length()) {
                val c = controls.getJSONObject(i)
                val name = c.getString("target_name"); check(name in setOf("gamma", "delta"))
                check(c.getString("expected_egress") == if (name == "gamma") "DIRECT" else "CONTROLLED_PROXY")
                check(expected.put(name, c.getString("expected_egress")) == null)
            }
            val typed = expected.map { (name, egress) ->
                val target = checkNotNull(business[name]); val uri = URI(target.getString("url"))
                check(uri.scheme == "https" && uri.host == "$name.business.$run.targetlab.test" && uri.port in 1..65535)
                check(uri.userInfo == null && uri.query == null && uri.fragment == null && uri.path.isNullOrEmpty())
                check(target.getString("condition") == when (name) { "alpha" -> "direct_only"; "beta" -> "proxy_only"; else -> "both" })
                AndroidTargetLabTarget(name, uri, egress, name in setOf("gamma", "delta"))
            }
            val timeout = value.getInt("request_timeout_ms"); check(timeout in 3000..30000)
            val rounds = value.getInt("hot_rounds"); check(rounds in 1..4)
            return AndroidTargetLabFixture(run, hash, value, directory, proxyName, proxy.first, proxy.second,
                manifest.getString("dns_address"), timeout, rounds, typed, tls, trustFacts)
        }
    }
}

internal fun targetLabSHA256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256").digest(bytes)
    .joinToString("") { "%02x".format(it.toInt() and 255) }

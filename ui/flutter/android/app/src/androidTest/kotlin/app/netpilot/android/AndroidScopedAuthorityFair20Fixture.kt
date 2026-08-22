package app.netpilot.android

import android.content.Context
import android.net.ConnectivityManager
import android.net.DnsResolver
import android.net.Network
import android.net.NetworkCapabilities
import android.os.Build
import android.os.Bundle
import android.os.CancellationSignal
import android.os.SystemClock
import android.system.ErrnoException
import android.system.OsConstants
import android.util.Base64
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.InputStream
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.Socket
import java.net.URI
import java.security.KeyStore
import java.security.cert.CertificateFactory
import java.security.cert.X509Certificate
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.FutureTask
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference
import javax.net.ssl.SNIHostName
import javax.net.ssl.SSLContext
import javax.net.ssl.SSLSocket
import javax.net.ssl.TrustManagerFactory
import org.json.JSONArray
import org.json.JSONObject

/** Match the logical target only when Native supplied confirmed TCP SNI evidence. */
internal fun fair20NativeObservedHost(metadata: JSONObject): String {
    if (metadata.optString("network") == "tcp" && metadata.optString("routeTargetHostSource") == "sniffed" &&
        metadata.optString("routeTargetHostConfidence") == "observed") {
        check((metadata.opt("sniffHost") as? String)?.trim()?.isNotEmpty() == true)
    }
    return nativeObservedTargetHost(metadata)
}

/** Only worker-published immutable JSON may be read after an observation timeout. */
internal class Fair20RequestProgress {
    private val raw = AtomicReference<String>()
    fun publish(value: JSONObject) {
        val copy = value.toString()
        check(copy.toByteArray().size <= 256 * 1024)
        raw.set(copy)
    }
    fun snapshot(): JSONObject? = raw.get()?.let(::JSONObject)
}

/** Owned TCP fixtures only. SniffHost/DNSMode can still affect routing with override disabled. */
internal fun fair20TlsIdentitySnifferYaml(targets: List<URI>, enabled: Boolean = false, overrideDestination: Boolean = false): String {
    check(!overrideDestination || enabled)
    if (!enabled) return ""
    check(targets.isNotEmpty() && targets.all { it.scheme == "https" && it.host != null && it.port in 1..65535 })
    val ports = targets.map { it.port }.distinct().sorted().joinToString(", ") { "'$it'" }
    return "sniffer:\n  enable: true\n  force-dns-mapping: true\n  parse-pure-ip: false\n" +
        "  override-destination: $overrideDestination\n  sniff:\n    TLS:\n      ports: [$ports]\n      override-destination: $overrideDestination\n"
}

internal fun fair20PhysicalTlsIdentityEvidence(physical: JSONObject): Boolean {
    check(physical.get("schema_version") is Int)
    return when (physical.getInt("schema_version")) {
        1 -> {
            check(physical.getString("kind") == "android-scoped-fair20-physical-v1" && !physical.has("tls_identity_evidence"))
            false
        }
        2 -> {
            check(physical.getString("kind") == "android-scoped-fair20-physical-v2" && physical.get("tls_identity_evidence") == true)
            true
        }
        else -> error("unknown physical TLS identity contract")
    }
}

internal class AndroidScopedAuthorityFair20Fixture private constructor(
    val global: String, val mode: String, val inputSHA256: String, val extensionSHA256: String,
    val tlsIdentityEvidence: Boolean,
    val expectedAPK: String, val expectedTestAPK: String, val pairs: Map<String, Peer>,
) {
    data class Target(val name: String, val scope: String, val condition: String, val uri: URI)
    class Peer(val pairID: String, val manifest: JSONObject, val manifestSHA256: String,
        val directIPv4: String, val leafSHA256: String, val caSHA256: String, val originIPv4: String) {
        val proxy = endpoint(manifest.getString("proxy_address"))
        val dns = endpoint(manifest.getString("dns_address"))
        val health = URI(manifest.getString("native_health_url"))
        val targets = manifest.getJSONArray("targets").let { array -> (0 until array.length()).map { i ->
            val value = array.getJSONObject(i)
            Target(value.getString("name"), value.getString("scope"), value.getString("condition"), URI(value.getString("url")))
        } }
        val tls: SSLContext
        init {
            check(manifest.getInt("schema_version") in 1..2 && manifest.getString("run_id") == pairID)
            nonlocalIPv4(directIPv4)
            check(!literalIPv4(originIPv4).isAnyLocalAddress && !literalIPv4(originIPv4).isMulticastAddress)
            check(Regex("[0-9a-f]{64}").matches(leafSHA256) && Regex("[0-9a-f]{64}").matches(caSHA256))
            check(targets.size == 10 && targets.map { it.scope to it.name }.toSet().size == 10)
            for (scope in listOf("business", "calibration")) for (name in listOf("alpha", "beta", "gamma", "delta", "health")) {
                val target = targets.single { it.scope == scope && it.name == name }
                check(target.condition == when (name) { "alpha" -> "direct_only"; "beta" -> "proxy_only"; else -> "both" })
                check(target.uri.scheme == "https" && target.uri.host == "$name.$scope.$pairID.targetlab.test" && target.uri.port in 1..65535 &&
                    target.uri.rawUserInfo == null && target.uri.rawQuery == null && target.uri.rawFragment == null && target.uri.path.isNullOrEmpty())
            }
            check(health == URI("${target("business", "health").uri}/v1/health"))
            val certs = CertificateFactory.getInstance("X.509").generateCertificates(ByteArrayInputStream(manifest.getString("ca_pem").toByteArray()))
            check(certs.size == 1)
            val ca = certs.single() as X509Certificate
            check(targetLabSHA256(ca.encoded) == caSHA256 && ca.basicConstraints >= 0)
            ca.checkValidity()
            val store = KeyStore.getInstance(KeyStore.getDefaultType()).apply { load(null); setCertificateEntry("owned-run-ca", ca) }
            val trust = TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm()).apply { init(store) }
            tls = SSLContext.getInstance("TLS").apply { init(null, trust.trustManagers, null) }
        }
        fun target(scope: String, name: String) = targets.single { it.scope == scope && it.name == name }
        fun business(name: String) = target("business", if (name == "A") "alpha" else { check(name == "B"); "beta" })

        /** Generated here: callers cannot supply route exceptions or native objects. */
        fun yaml(fallback: Boolean, tlsIdentityEvidence: Boolean = false, additionalTlsTargets: List<URI> = emptyList(), tlsOverrideDestination: Boolean = false): String = buildString {
            append("mode: rule\nlog-level: info\nipv6: false\nallow-lan: false\nprofile:\n  store-selected: false\n")
            append("mixed-port: 0\nport: 0\nsocks-port: 0\nredir-port: 0\ntproxy-port: 0\ngeo-auto-update: false\n")
            append("ntp:\n  enable: false\niptables:\n  enable: false\ntls:\n  custom-certifactes:\n    - |\n")
            manifest.getString("ca_pem").trimEnd().lines().forEach { append("      $it\n") }
            append("dns:\n  enable: true\n  ipv6: false\n  enhanced-mode: redir-host\n")
            append("  nameserver: [udp://${dns.first}:${dns.second}]\n  default-nameserver: [${dns.first}]\n")
            append(fair20TlsIdentitySnifferYaml(targets.map { it.uri } + additionalTlsTargets, tlsIdentityEvidence, tlsOverrideDestination))
            append("proxies:\n  - {name: controlled-proxy, type: http, server: ${proxy.first}, port: ${proxy.second}}\n")
            append("proxy-groups:\n  - name: Review\n    type: ${if (fallback) "fallback" else "select"}\n    proxies: [controlled-proxy, DIRECT]\n")
            if (fallback) append("    url: '$health'\n    interval: 3600\n    lazy: false\n")
            append("rules:\n  - MATCH,Review\n")
        }
    }

    companion object {
        fun load(context: Context, args: Bundle): AndroidScopedAuthorityFair20Fixture {
            check(Build.VERSION.SDK_INT >= 29) { "physical fair20 requires bounded platform VPN DNS on API29+" }
            val global = requireNotNull(args.getString("netpilotScopedFair20Run"))
            check(Regex("[0-9a-f]{16}").matches(global))
            val mode = requireNotNull(args.getString("netpilotScopedFair20Mode")); check(mode in setOf("smoke", "full"))
            val relative = requireNotNull(args.getString("netpilotScopedFair20Fixture"))
            check(relative == "fair20/$global/batch.json")
            val file = File(context.filesDir, relative)
            check(file.canonicalFile.toPath().startsWith(context.filesDir.canonicalFile.toPath()) &&
                !java.nio.file.Files.isSymbolicLink(file.toPath()) && file.isFile && file.length() in 1..4*1024*1024)
            val bytes = file.readBytes(); val sha = targetLabSHA256(bytes)
            check(sha == args.getString("netpilotScopedFair20FixtureSha256"))
            val value = JSONObject(bytes.toString(Charsets.UTF_8))
            check(value.getInt("schema_version") == 1 && value.getString("global_run_id") == global && value.getString("mode") == mode)
            fun pinned(key: String, expected: String) {
                val raw = Base64.decode(value.getString(key), Base64.NO_WRAP)
                check(raw.size in 1..64*1024 && targetLabSHA256(raw) == expected)
            }
            pinned("contract_v1_base64", AndroidScopedAuthorityFair20Schedule.V1_SHA)
            pinned("contract_v2_base64", AndroidScopedAuthorityFair20Schedule.V2_SHA)
            val extension = Base64.decode(value.getString("physical_extension_base64"), Base64.NO_WRAP)
            val extensionSHA = targetLabSHA256(extension)
            check(extension.size in 1..64*1024 && extensionSHA == value.getString("physical_extension_sha256"))
            val physical = JSONObject(extension.toString(Charsets.UTF_8))
            val tlsIdentityEvidence = fair20PhysicalTlsIdentityEvidence(physical)
            check(physical.length() == (if (tlsIdentityEvidence) 16 else 15) &&
                physical.getString("transport") == "ordinary_unbound_application_system_VPN" &&
                physical.getString("positive_target_scope") == "controlled_nonlocal_IPv4" &&
                physical.getString("arm_isolation") == "fresh_Profile_and_TUN_same_Android_process" &&
                physical.getString("baseline_authority") == "Core_policy_disabled_zero_grants" &&
                physical.getString("selector_persistence") == "disabled_in_owned_yaml" &&
                physical.getString("control_socket_join") == "independent_proxy_connection_ID_and_origin_sockets" &&
                physical.getString("native_fallback_health") == "owned_peer_raw_receipts_before_business" &&
                physical.getString("endpoint_custody") == "public_DNS_target_TLS_leaf_and_frozen_origin_socket" &&
                physical.getString("dns_mode") == "redir_host_actual_nonlocal_A_record" &&
                physical.getLong("request_deadline_ms") == 15_000L && physical.getLong("arm_deadline_ms") == 180_000L &&
                physical.getLong("cleanup_deadline_ms") == 5_000L && physical.getInt("paired_blocks") == 20)
            val schedule = AndroidScopedAuthorityFair20Schedule.schedule(global).filter { mode == "full" || it.block == 1 }
            val expected = schedule.associateBy { it.pairID }
            val rawPeers = value.getJSONArray("pairs"); check(rawPeers.length() == expected.size)
            val peers = linkedMapOf<String, Peer>()
            for (i in 0 until rawPeers.length()) {
                val entry = rawPeers.getJSONObject(i); val id = entry.getString("pair_id")
                check(id in expected && id !in peers && entry.getString("scenario") == expected.getValue(id).scenario && entry.getInt("block") == expected.getValue(id).block)
                val raw = Base64.decode(entry.getString("manifest_base64"), Base64.NO_WRAP)
                check(raw.size in 1..256*1024 && targetLabSHA256(raw) == entry.getString("manifest_sha256"))
                peers[id] = Peer(id, JSONObject(raw.toString(Charsets.UTF_8)), targetLabSHA256(raw), entry.getString("direct_ipv4"),
                    entry.getString("tls_leaf_sha256"), entry.getString("ca_sha256"), entry.getString("origin_ipv4"))
            }
            check(peers.values.map { it.caSHA256 }.toSet().size == peers.size &&
                peers.values.map { it.leafSHA256 }.toSet().size == peers.size) { "each paired block needs its own frozen CA/leaf" }
            return AndroidScopedAuthorityFair20Fixture(global, mode, sha, extensionSHA, tlsIdentityEvidence,
                value.getString("main_apk_sha256"), value.getString("test_apk_sha256"), peers)
        }

        fun endpoint(raw: String): Pair<String, Int> {
            val pieces = raw.split(':'); check(pieces.size == 2)
            val address = literalIPv4(pieces[0]); val port = pieces[1].toInt()
            check(!address.isAnyLocalAddress && !address.isMulticastAddress && !address.isLoopbackAddress && port in 1..65535)
            return pieces[0] to port
        }
        fun literalIPv4(raw: String): InetAddress {
            val pieces = raw.split('.'); check(pieces.size == 4 && pieces.all { Regex("0|[1-9][0-9]{0,2}").matches(it) })
            val values = pieces.map(String::toInt); check(values.all { it in 0..255 })
            return InetAddress.getByAddress(values.map { it.toByte() }.toByteArray())
        }
        fun nonlocalIPv4(raw: String): InetAddress {
            val address = literalIPv4(raw); val n = address.address.map { it.toInt() and 255 }; val (a,b,c) = n
            check(a in 1..223 && a !in setOf(10,127) && !(a == 100 && b in 64..127) && !(a == 169 && b == 254) &&
                !(a == 172 && b in 16..31) && !(a == 192 && (b == 168 || b == 0 && c in setOf(0,2) || b == 88 && c == 99)) &&
                !(a == 198 && (b in 18..19 || b == 51 && c == 100)) && !(a == 203 && b == 0 && c == 113)) {
                "physical positive enhancement endpoint is local/reserved; do not bypass production local protection"
            }
            return address
        }
    }
}

/** One fixed-ID request. Only calibration may bind underlay or choose a proxy. */
internal class AndroidScopedAuthorityFair20Probe(private val context: Context,
    private val peer: AndroidScopedAuthorityFair20Fixture.Peer) {
    private val active = AtomicReference<Thread?>()
    private val plain = AtomicReference<Socket?>()
    private val wrapped = AtomicReference<SSLSocket?>()
    private val cancellation = AtomicReference<AtomicBoolean?>()
    private val activeTask = AtomicReference<FutureTask<JSONObject>?>()

    fun closeAndAwait(deadline: Long): Boolean {
        cancellation.get()?.set(true); activeTask.get()?.cancel(true)
        // Close the transport first; SSLSocket.close may wait for close_notify.
        runCatching { plain.get()?.close() }
        val thread = active.get()
        val left = deadline-SystemClock.elapsedRealtime()
        if (thread?.isAlive == true && left > 0) thread.join(left)
        return thread?.isAlive != true && plain.get()?.isClosed != false
    }

    fun request(target: AndroidScopedAuthorityFair20Fixture.Target, id: String,
        calibrationNetwork: Network? = null, calibrationProxy: Boolean = false,
        armDeadline: Long = Long.MAX_VALUE, onResponse: ((JSONObject, Long) -> Unit)? = null): JSONObject {
        check(active.get()?.isAlive != true) { "previous absolute-budget worker remains alive; no second request" }
        val calibration = target.scope == "calibration"
        check(if (calibration) calibrationNetwork != null && id.startsWith("cal-") else calibrationNetwork == null && !calibrationProxy && id.startsWith("req-"))
        val began = SystemClock.elapsedRealtime(); val startedUnixMS = System.currentTimeMillis()
        val deadline = minOf(armDeadline, began + if (calibration) 5_000L else AndroidScopedAuthorityFair20Schedule.REQUEST_MS)
        val row = JSONObject().put("request_id", id).put("target", target.name).put("scope", target.scope)
            .put("authority", target.uri.rawAuthority).put("started_unix_ms", startedUnixMS).put("started_elapsed_ms", began)
            .put("complete", false).put("business_retries", 0).put("calibration_proxy", calibrationProxy)
        val progress = Fair20RequestProgress()
        fun publish() = progress.publish(row)
        val cancelled = AtomicBoolean(false); cancellation.set(cancelled)
        plain.set(null); wrapped.set(null)
        fun remaining(): Int {
            val left = deadline - SystemClock.elapsedRealtime()
            check(!cancelled.get() && !Thread.currentThread().isInterrupted && left > 0) { "absolute request deadline" }
            return left.toInt()
        }
        val task = FutureTask {
            try {
                row.put("stage", "DNS")
                publish()
                val destination = if (calibration) AndroidScopedAuthorityFair20Fixture.literalIPv4(peer.directIPv4)
                    else vpnDNS(target.uri.host, remaining(), cancelled, row)
                publish()
                remaining()
                val socket = Socket().also { plain.set(it) }
                if (calibration) calibrationNetwork!!.bindSocket(socket)
                socket.bind(InetSocketAddress(0)); socket.soTimeout = remaining()
                row.put("stage", if (calibrationProxy) "CONNECT_PROXY" else "TCP_CONNECT")
                publish()
                val connectHost = if (calibrationProxy) AndroidScopedAuthorityFair20Fixture.literalIPv4(peer.proxy.first) else destination
                socket.connect(InetSocketAddress(connectHost, if (calibrationProxy) peer.proxy.second else target.uri.port), remaining())
                row.put("application_local_port", socket.localPort).put("client_local_socket", "${socket.localAddress.hostAddress}:${socket.localPort}")
                    .put("client_peer", "${socket.inetAddress.hostAddress}:${socket.port}").put("resolved_connect_ip", destination.hostAddress)
                publish()
                if (calibrationProxy) {
                    val request = "CONNECT ${target.uri.rawAuthority} HTTP/1.1\r\nHost: ${target.uri.rawAuthority}\r\n\r\n"
                    socket.getOutputStream().write(request.toByteArray(Charsets.US_ASCII)); socket.getOutputStream().flush()
                    val input = socket.getInputStream(); val status = line(input, socket, ::remaining)
                    val code = Regex("HTTP/1\\.[01] ([0-9]{3})(?: .*)?").matchEntire(status)!!.groupValues[1].toInt()
                    var bytes = status.length
                    val headers = linkedMapOf<String, String>()
                    while (true) {
                        val header = line(input, socket, ::remaining); bytes += header.length+2
                        check(bytes <= 16384 && headers.size < 64); if (header.isEmpty()) break
                        val colon = header.indexOf(':'); check(colon > 0)
                        val key = header.substring(0, colon).lowercase(); check(key !in headers)
                        headers[key] = header.substring(colon+1).trim()
                    }
                    row.put("connect_status", code)
                    val connectionID = checkNotNull(headers["x-targetlab-connection-id"])
                    check(Regex("[0-9a-f]{32}").matches(connectionID)); row.put("proxy_connection_id", connectionID)
                    if (code != 200) { row.put("outcome", if (code == 502) "proxy_denied" else "unexpected_proxy_response"); return@FutureTask row }
                }
                remaining(); row.put("stage", "TLS")
                publish()
                val tls = (peer.tls.socketFactory.createSocket(socket, target.uri.host, target.uri.port, true) as SSLSocket).also { wrapped.set(it) }
                tls.soTimeout = remaining()
                tls.sslParameters = tls.sslParameters.apply { endpointIdentificationAlgorithm = "HTTPS"; serverNames = listOf(SNIHostName(target.uri.host)) }
                tls.startHandshake(); remaining()
                val leaf = tls.session.peerCertificates.first() as X509Certificate
                check(targetLabSHA256(leaf.encoded) == peer.leafSHA256)
                row.put("tls_verified", true).put("tls_leaf_sha256", targetLabSHA256(leaf.encoded))
                publish()
                row.put("stage", "HTTP_WRITE").put("http_request_sent", false)
                publish()
                tls.getOutputStream().write("GET /v1/receipt/$id HTTP/1.1\r\nHost: ${target.uri.rawAuthority}\r\nConnection: close\r\nAccept-Encoding: identity\r\n\r\n".toByteArray(Charsets.US_ASCII))
                tls.getOutputStream().flush(); row.put("http_request_sent", true)
                val input = tls.getInputStream(); row.put("stage", "HTTP_BODY")
                publish()
                check(Regex("HTTP/1\\.[01] 200(?: .*)?").matches(line(input, tls, ::remaining)))
                val headers = linkedMapOf<String,String>()
                var headerBytes = 0
                while (true) {
                    val value = line(input, tls, ::remaining); if (value.isEmpty()) break
                    headerBytes += value.length+2; check(headerBytes <= 16384 && headers.size < 64)
                    val colon = value.indexOf(':'); check(colon > 0)
                    val name = value.substring(0,colon).lowercase(); check(name !in headers)
                    headers[name] = value.substring(colon+1).trim()
                }
                check("transfer-encoding" !in headers && (headers["content-encoding"] ?: "identity") == "identity")
                val length = checkNotNull(headers["content-length"]).toInt(); check(length in 1..65536)
                val body = ByteArrayOutputStream(); val buffer = ByteArray(4096)
                while (body.size() < length) {
                    tls.soTimeout = remaining(); val count = input.read(buffer, 0, minOf(buffer.size, length-body.size())); check(count > 0)
                    body.write(buffer, 0, count)
                }
                tls.soTimeout = remaining(); check(input.read() == -1); remaining()
                val raw = body.toByteArray(); val response = JSONObject(raw.toString(Charsets.UTF_8))
                check(response.getString("run_id") == peer.pairID && response.getString("request_id") == id &&
                    response.getString("target") == target.name && response.getString("scope") == target.scope)
                val payload = ("netpilot-targetlab-v1:${peer.pairID}:${target.name}:$id\n").repeat(64)
                check(response.getString("payload") == payload && response.getString("payload_sha256") == targetLabSHA256(payload.toByteArray()))
                check(response.getString("egress") in setOf("DIRECT", "CONTROLLED_PROXY"))
                row.put("body_base64", Base64.encodeToString(raw, Base64.NO_WRAP)).put("body_bytes", raw.size)
                    .put("body_sha256", targetLabSHA256(raw)).put("http_status", 200).put("content_length", length)
                    .put("response_eof", true).put("server_response", response).put("outcome", "complete").put("complete", true)
                    .put("business_response_complete", true).put("http_completed_unix_ms", System.currentTimeMillis())
                    .put("http_completed_elapsed_ms", SystemClock.elapsedRealtime()-began)
                publish()
                // Read active or recently closed Native evidence only after the real GET/body.
                // The same absolute deadline still bounds this worker; evidence failure remains
                // a failed matrix row, but never claims that the completed HTTP exchange failed.
                if (onResponse != null) {
                    row.put("stage", "NATIVE_EVIDENCE").put("native_evidence_complete", false)
                        .put("native_evidence_started_elapsed_ms", SystemClock.elapsedRealtime()-began)
                    publish()
                    try {
                        remaining(); onResponse(row, deadline); remaining()
                        row.put("native_evidence_complete", true)
                    } catch (error: Throwable) {
                        row.put("complete", false).put("outcome", "native_evidence_failed")
                            .put("native_evidence_failure_type", error.javaClass.simpleName)
                    }
                }
                publish()
            } catch (error: Throwable) {
                var cause: Throwable? = error; var refused = false; val types = mutableListOf<String>()
                repeat(8) { cause?.let { current -> types += current.javaClass.simpleName; if (current is ErrnoException && current.errno == OsConstants.ECONNREFUSED) refused = true; cause = current.cause } }
                row.put("complete", false).put("failure_types", JSONArray(types)).put("outcome", if (refused) "tcp_refused" else "request_failed")
                publish()
            } finally {
                runCatching { wrapped.get()?.close() }; runCatching { plain.get()?.close() }
            }
            row
        }
        activeTask.set(task)
        val thread = Thread(task, "android-fair20-once").apply { isDaemon = true }; active.set(thread); thread.start()
        var workerFailure: Throwable? = null
        val result = try { task.get(remaining().toLong(), TimeUnit.MILLISECONDS) } catch (error: Throwable) {
            workerFailure = error; cancelled.set(true); task.cancel(true); runCatching { plain.get()?.close() }; null
        }
        if (thread.isAlive) {
            val left = deadline-SystemClock.elapsedRealtime()
            if (left > 0) thread.join(left)
        }
        // A running worker owns row; a detached last phase is evidence, never a terminal verdict.
        val settled = result ?: (progress.snapshot() ?: JSONObject().put("request_id", id).put("target", target.name).put("scope", target.scope)
            .put("authority", target.uri.rawAuthority).put("started_unix_ms", startedUnixMS)
            .put("started_elapsed_ms", began).put("business_retries", 0)).apply {
                put("complete", false).put("outcome", if (optBoolean("business_response_complete"))
                    "native_evidence_deadline_or_worker_failure" else "absolute_deadline_or_worker_failure")
                    .put("failure_type", workerFailure?.javaClass?.simpleName)
                    .put("phase_snapshot_is_terminal", false)
            }
        settled.put("worker_terminated", !thread.isAlive).put("plain_socket_closed", plain.get()?.isClosed ?: true)
            .put("ended_unix_ms", System.currentTimeMillis()).put("elapsed_ms", SystemClock.elapsedRealtime()-began)
        if (thread.isAlive || SystemClock.elapsedRealtime() > deadline || plain.get()?.isClosed == false) settled.put("complete", false)
        return settled
    }

    private fun vpnDNS(host: String, timeout: Int, cancelled: AtomicBoolean, row: JSONObject): InetAddress {
        val manager = context.getSystemService(ConnectivityManager::class.java)
        check(manager.boundNetworkForProcess == null)
        val network = checkNotNull(manager.activeNetwork)
        check(manager.getNetworkCapabilities(network)?.hasTransport(NetworkCapabilities.TRANSPORT_VPN) == true)
        val executor = Executors.newSingleThreadExecutor { Thread(it, "android-fair20-dns").apply { isDaemon = true } }
        val cancel = CancellationSignal(); val done = CountDownLatch(1); val result = AtomicReference<List<InetAddress>>()
        val failure = AtomicReference<Throwable>()
        try {
            DnsResolver.getInstance().query(network, host, DnsResolver.TYPE_A, DnsResolver.FLAG_EMPTY, executor, cancel,
                object : DnsResolver.Callback<List<InetAddress>> {
                    override fun onAnswer(answer: List<InetAddress>, rcode: Int) { if (rcode == 0) result.set(answer); done.countDown() }
                    override fun onError(error: DnsResolver.DnsException) { failure.set(error); done.countDown() }
                })
            check(done.await(timeout.toLong(), TimeUnit.MILLISECONDS) && !cancelled.get())
            failure.get()?.let { throw it }
            val values = checkNotNull(result.get()); check(values.size in 1..16 && values.all { it.address.size == 4 && it.hostAddress == peer.directIPv4 }) {
                "actual VPN DNS answers must identify the same frozen nonlocal target"
            }
            check(manager.activeNetwork == network && manager.boundNetworkForProcess == null)
            row.put("vpn_dns_network_handle", network.networkHandle).put("vpn_dns_answers", JSONArray(values.map { it.hostAddress }))
                .put("vpn_dns_process_unbound", true)
            return values.first()
        } finally { cancel.cancel(); executor.shutdownNow() }
    }

    private fun line(input: InputStream, socket: Socket, remaining: () -> Int): String {
        val value = StringBuilder()
        while (true) {
            socket.soTimeout = remaining(); val next = input.read(); check(next >= 0)
            if (next == 13) { check(input.read() == 10); return value.toString() }
            check(next in 32..126 && value.length < 8192); value.append(next.toChar())
        }
    }
}

/** Join independently exported peer files, never the client's own echoed body alone. */
internal object AndroidScopedAuthorityFair20Receipts {
    fun verify(pairID: String, manifestSHA256: String, arms: List<JSONObject>, raw: ByteArray, directIPv4: String, originIPv4: String = directIPv4): JSONObject {
        AndroidScopedAuthorityFair20Fixture.nonlocalIPv4(directIPv4)
        check(Regex("[0-9a-f]{16}").matches(pairID) && Regex("[0-9a-f]{64}").matches(manifestSHA256))
        check(raw.size in 1..4*1024*1024)
        val bundle = JSONObject(raw.toString(Charsets.UTF_8))
        check(bundle.getInt("schema_version") == 1 && bundle.getString("pair_id") == pairID &&
            bundle.getString("manifest_sha256") == manifestSHA256)
        val origins = bundle.getJSONArray("source_receipts").objects()
        val proxies = bundle.getJSONArray("proxy_receipts").objects()
        check(origins.size <= 512 && proxies.size <= 1024)
        val all = arms.flatMap { it.getJSONArray("calibration_rows").objects() + it.getJSONArray("rows").objects().filter { row -> row.optString("outcome") != "not_started" } }
        val ids = all.map { it.getString("request_id") }; check(ids.toSet().size == ids.size)
        val usedOrigins = mutableSetOf<String>()
        for (row in all) {
            val id = row.getString("request_id")
            val matching = origins.filter { it.getJSONObject("response").getString("request_id") == id }
            if (!row.optBoolean("complete")) {
                check(matching.isEmpty()) { "failed/unknown client request reached an origin; retain the failure rather than hiding it" }
                if (row.optString("outcome") == "proxy_denied") {
                    check(row.getInt("connect_status") == 502 && Regex("[0-9a-f]{32}").matches(row.getString("proxy_connection_id")))
                    val denial = proxies.filter { it.getString("connection_id") == row.getString("proxy_connection_id") }
                    check(denial.size == 1 && denial.single().getString("authority") == row.getString("authority") &&
                        denial.single().getString("scope") == "calibration" && denial.single().getString("outcome") == "denied_before_connect" &&
                        denial.single().optString("outbound_local").isEmpty() && denial.single().optString("outbound_remote").isEmpty())
                    socket(denial.single().getString("observed_client"))
                }
                continue
            }
            check(matching.size == 1 && usedOrigins.add(id)) { "origin missing or request replayed" }
            val receipt = matching.single(); val response = row.getJSONObject("server_response"); val independent = receipt.getJSONObject("response")
            val fields = setOf("run_id", "request_id", "target", "scope", "egress", "connection_id", "observed_peer", "observed_local", "payload", "payload_sha256")
            check(independent.keys().asSequence().toSet().all { it in fields } && fields.all { independent.optString(it) == response.optString(it) })
            val body = Base64.decode(row.getString("body_base64"), Base64.NO_WRAP)
            val decoded = JSONObject(body.toString(Charsets.UTF_8))
            check(decoded.keys().asSequence().toSet().all { it in fields } && fields.all { decoded.optString(it) == response.optString(it) } &&
                decoded.getString("run_id") == pairID && decoded.getString("request_id") == id &&
                decoded.getString("target") == row.getString("target") && decoded.getString("scope") == row.getString("scope") &&
                decoded.getString("egress") in setOf("DIRECT", "CONTROLLED_PROXY"))
            val payload = ("netpilot-targetlab-v1:$pairID:${row.getString("target")}:$id\n").repeat(64)
            check(decoded.getString("payload") == payload && decoded.getString("payload_sha256") == targetLabSHA256(payload.toByteArray()))
            for (key in listOf("observed_peer", "observed_local")) {
                val socket = decoded.getString(key).split(':'); check(socket.size == 2 && socket[1].toInt() in 1..65535)
                AndroidScopedAuthorityFair20Fixture.literalIPv4(socket[0])
            }
            check(receipt.getString("method") == "GET" && receipt.getInt("body_bytes") == body.size &&
                receipt.getString("body_sha256") == targetLabSHA256(body) && row.getString("body_sha256") == targetLabSHA256(body) &&
                row.getInt("content_length") == body.size && row.getBoolean("response_eof"))
            if (response.getString("egress") == "CONTROLLED_PROXY") {
                check(Regex("[0-9a-f]{32}").matches(response.getString("connection_id")))
                if (row.getString("scope") == "calibration") check(row.getString("proxy_connection_id") == response.getString("connection_id") && row.getInt("connect_status") == 200)
                val connected = proxies.filter { it.getString("connection_id") == response.getString("connection_id") }
                check(connected.size == 1)
                val proxy = connected.single()
                check(proxy.getString("authority") == row.getString("authority") && proxy.getString("scope") == row.getString("scope") &&
                    proxy.getString("outcome") == "connected" && proxy.getString("outbound_local") == response.getString("observed_peer") &&
                    proxy.getString("outbound_remote") == response.getString("observed_local"))
            } else {
                val port = URI("https://"+row.getString("authority")).port
                check(response.optString("connection_id").isEmpty() && response.getString("observed_local") == "$originIPv4:$port") {
                    "DIRECT source does not match frozen origin socket"
                }
                if (row.getString("scope") == "calibration") check(row.getString("client_peer") == "$directIPv4:$port") {
                    "calibration must actually connect to the same nonlocal target; public NAT may use a private origin socket"
                }
            }
        }
        val ordinary = origins.filter { it.getJSONObject("response").getString("scope") != "health_check" }
        check(ordinary.all { it.getString("method") == "GET" } && ordinary.map { it.getJSONObject("response").getString("request_id") }.toSet() == usedOrigins) { "extra origin business/calibration requests" }
        for (arm in arms) {
            if (arm.getString("arm") == "native_fallback") {
                val verified = arm.getJSONObject("native_health_before_business")
                val first = arm.getJSONArray("rows").objects().minOf { it.getLong("started_elapsed_ms") }
                check(verified.getLong("verified_before_elapsed_ms") in 0..first)
                verifyHealth(pairID, arm.getString("native_health_authority"), directIPv4, origins, proxies, originIPv4,
                    originalPreBusiness = verified.getJSONArray("source_receipts"))
            }
            val cells = arm.getJSONArray("rows").objects()
            for (row in cells) {
                if (arm.getString("arm") != "scoped_netpilot") continue
                val cell = row.getJSONObject("cell")
                check(row.getBoolean("complete"))
                val target = cell.getString("target")
                check(row.getJSONObject("server_response").getString("egress") == if (target == "A") "DIRECT" else "CONTROLLED_PROXY")
                // Exact cold/warm failure counts come from Core's accepted adoption
                // receipts below. Proxy rows have no timestamps/request IDs, so
                // retain their costs at pair level, never invent per-row joins.
                val adoption = row.getJSONObject("scoped_learning")
                if (target == "A") check(adoption.getInt("failed_attempts") == if (cell.getString("phase") == "cold") 1 else 0)
            }
        }
        val denials = JSONObject()
        proxies.filter { it.getString("outcome") == "denied_before_connect" }.groupingBy { it.getString("authority") }.eachCount()
            .forEach { (authority, count) -> denials.put(authority, count) }
        return JSONObject().put("pair_id", pairID).put("raw_receipts_sha256", targetLabSHA256(raw))
            .put("origin_receipts", origins.size).put("proxy_receipts", proxies.size).put("unique_completed_request_joins", usedOrigins.size)
            .put("pair_proxy_denials_by_authority", denials)
            .put("independent_origin_proxy_join_passed", true)
    }

    /** Fresh producer + original blocked checkpoint + snapshot ACK prove causal ordering. */
    fun verifyCausalHealth(envelope: JSONObject, global: String, pairID: String, armRun: String, manifestSHA256: String,
        awaitingCheckpointSHA256: String, current: JSONObject, directIPv4: String, healthAuthority: String, originIPv4: String): JSONObject {
        check(envelope.getInt("schema_version") == 1 && envelope.getString("pair_id") == pairID &&
            envelope.getString("arm_run_id") == armRun && envelope.getString("manifest_sha256") == manifestSHA256 &&
            armRun == targetLabSHA256("$global/$pairID/native_fallback".toByteArray()).take(16))
        val proof = envelope.getJSONObject("causal_health"); check(proof.getInt("schema_version") == 1)
        fun original(name: String): JSONObject {
            val raw = Base64.decode(proof.getString(name+"_base64"), Base64.NO_WRAP)
            check(raw.size in 1..4*1024*1024 && targetLabSHA256(raw) == proof.getString(name+"_sha256"))
            return JSONObject(raw.toString(Charsets.UTF_8))
        }
        val baseline = original("baseline_snapshot"); val after = original("pre_business_snapshot")
        for (snapshot in listOf(baseline, after)) {
            val resources = snapshot.getJSONObject("resources")
            check(snapshot.getInt("schema_version") == 1 && snapshot.getString("pair_id") == pairID &&
                snapshot.getString("manifest_sha256") == manifestSHA256 && !resources.getBoolean("close_requested") &&
                !resources.getBoolean("close_completed"))
        }
        check(baseline.getString("snapshot_name") == "baseline-$pairID" && baseline.getJSONArray("source_receipts").length() == 0 &&
            baseline.getJSONArray("proxy_receipts").length() == 0)
        check(Regex("health-$armRun-[1-9][0-9]*").matches(after.getString("snapshot_name")) &&
            sameJson(after.getJSONArray("source_receipts"), envelope.getJSONArray("source_receipts")) &&
            sameJson(after.getJSONArray("proxy_receipts"), envelope.getJSONArray("proxy_receipts")))
        val awaiting = original("awaiting_checkpoint")
        check(proof.getString("awaiting_checkpoint_sha256") == awaitingCheckpointSHA256 &&
            awaiting.getString("checkpoint") == "awaiting_owned_native_health_receipt_snapshot_before_business" &&
            awaiting.getString("global_run_id") == global && awaiting.getString("pair_id") == pairID &&
            awaiting.getString("run_id") == armRun && awaiting.getString("arm") == "native_fallback" &&
            awaiting.getString("manifest_sha256") == manifestSHA256)
        for (key in listOf("fixture_profile_id", "fixture_content_sha256", "actual_session_base64", "actual_artifact_base64", "actual_source_base64")) {
            check(awaiting.getString(key).isNotEmpty() && awaiting.getString(key) == current.getString(key))
        }
        val rows = awaiting.getJSONArray("rows").objects(); check(rows.isNotEmpty())
        check(rows.all { it.getString("outcome") == "not_started" && !it.getBoolean("complete") })
        val ids = rows.map { it.getString("request_id") }.toSet()
        val origins = after.getJSONArray("source_receipts").objects()
        check(origins.none { it.getJSONObject("response").getString("request_id") in ids })
        val producer = proof.getJSONObject("producer_process")
        check(producer.getLong("pid") > 0 && producer.getLong("start_ticks") > 0 && producer.getString("boot_id").isNotEmpty())
        return verifyHealth(pairID, healthAuthority, directIPv4, origins, after.getJSONArray("proxy_receipts").objects(), originIPv4)
            .put("baseline_snapshot_sha256", proof.getString("baseline_snapshot_sha256"))
            .put("pre_business_snapshot_sha256", proof.getString("pre_business_snapshot_sha256"))
            .put("awaiting_checkpoint_sha256", awaitingCheckpointSHA256)
    }

    /** Original Lab.Receipts fields; cloud wall time is retained, never compared to Android's clock.
     * Pre-business admission still requires exactly two rows. Only the final join
     * supplies that immutable proof; later native HEAD rechecks remain verified
     * in full and retained in the original source/proxy receipts and costs.
     */
    fun verifyHealth(pairID: String, healthAuthority: String, directIPv4: String, origins: List<JSONObject>, proxies: List<JSONObject>,
        originIPv4: String = directIPv4, originalPreBusiness: JSONArray? = null): JSONObject {
        AndroidScopedAuthorityFair20Fixture.nonlocalIPv4(directIPv4)
        val authority = URI("https://$healthAuthority")
        check(authority.host == "health.business.$pairID.targetlab.test" && authority.port in 1..65535)
        val health = origins.filter { it.getJSONObject("response").optString("scope") == "health_check" }
        if (originalPreBusiness == null) check(health.size == 2) else {
            check(originalPreBusiness.length() == 2 && health.size >= 2 &&
                sameJson(JSONArray(health.take(2)), originalPreBusiness)) {
                "final health must preserve the exact original pre-business prefix"
            }
        }
        check(health.map { it.getJSONObject("response").getString("request_id") }.toSet().size == health.size)
        check(health.take(2).map { it.getJSONObject("response").getString("egress") }.toSet() == setOf("DIRECT", "CONTROLLED_PROXY"))
        for ((index, receipt) in health.withIndex()) {
            check(index < 2 || receipt.getString("method") == "HEAD") { "later native health must be an original HEAD recheck" }
            val value = receipt.getJSONObject("response"); val id = value.getString("request_id")
            check(value.getString("run_id") == pairID && value.getString("target") == "health" && Regex("health-[0-9a-f]{32}").matches(id) &&
                receipt.getString("method") in setOf("GET", "HEAD") && value.getString("egress") in setOf("DIRECT", "CONTROLLED_PROXY"))
            val payload = ("netpilot-targetlab-v1:$pairID:health:$id\n").repeat(64)
            check(value.getString("payload") == payload && value.getString("payload_sha256") == targetLabSHA256(payload.toByteArray()))
            // targetlab.Response json.Marshal's fixed field order; all strings are
            // restricted ASCII here, so JSON.quote is the same Go encoding.
            val fields = mutableListOf("run_id", "request_id", "target", "scope", "egress")
            if (value.optString("connection_id").isNotEmpty()) fields += "connection_id"
            fields += listOf("observed_peer", "observed_local", "payload", "payload_sha256")
            check(value.keys().asSequence().toSet() == fields.toSet())
            val body = fields.joinToString(",", "{", "}") { JSONObject.quote(it)+":"+JSONObject.quote(value.getString(it)) }.toByteArray()
            check(receipt.getInt("body_bytes") == body.size && receipt.getString("body_sha256") == targetLabSHA256(body))
            for (key in listOf("observed_peer", "observed_local")) {
                val socket = value.getString(key).split(':'); check(socket.size == 2 && socket[1].toInt() in 1..65535)
                AndroidScopedAuthorityFair20Fixture.literalIPv4(socket[0])
            }
            if (value.getString("egress") == "CONTROLLED_PROXY") {
                check(Regex("[0-9a-f]{32}").matches(value.getString("connection_id")))
                val connected = proxies.filter { it.getString("connection_id") == value.getString("connection_id") }
                check(connected.size == 1 && connected.single().getString("authority") == healthAuthority &&
                    connected.single().getString("scope") == "business" && connected.single().getString("outcome") == "connected" &&
                    connected.single().getString("outbound_local") == value.getString("observed_peer") &&
                    connected.single().getString("outbound_remote") == value.getString("observed_local"))
            } else check(value.optString("connection_id").isEmpty() && value.getString("observed_local") == "$originIPv4:${authority.port}")
        }
        check(health.map { it.getJSONObject("response").getString("egress") }.toSet() == setOf("DIRECT", "CONTROLLED_PROXY"))
        return JSONObject().put("source_receipts", JSONArray(health)).put("verified_before_elapsed_ms", SystemClock.elapsedRealtime())
            .put("native_health_authority", healthAuthority).put("both_native_health_paths_verified", true)
    }

    private fun sameJson(left: Any?, right: Any?): Boolean = when {
        left is JSONObject && right is JSONObject -> {
            val keys = left.keys().asSequence().toSet()
            keys == right.keys().asSequence().toSet() && keys.all { sameJson(left.get(it), right.get(it)) }
        }
        left is JSONArray && right is JSONArray -> left.length() == right.length() && (0 until left.length()).all { sameJson(left.get(it), right.get(it)) }
        else -> left == right
    }

    private fun socket(raw: String) {
        val pieces = raw.split(':'); check(pieces.size == 2 && pieces[1].toInt() in 1..65535)
        AndroidScopedAuthorityFair20Fixture.literalIPv4(pieces[0])
    }

    internal fun JSONArray.objects() = (0 until length()).map(::getJSONObject)
}

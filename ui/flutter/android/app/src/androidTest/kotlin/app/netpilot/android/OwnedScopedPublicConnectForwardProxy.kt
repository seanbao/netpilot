package app.netpilot.android

import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.os.SystemClock
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.ServerSocket
import java.net.Socket
import java.net.SocketTimeoutException
import java.util.Locale
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference
import org.json.JSONArray
import org.json.JSONObject

/** A finite owned CONNECT relay, not a client bypass, TLS peer or evidence producer.
 * Only its upstream socket is bound to the already validated original non-VPN
 * Network. Application probes remain ordinary unbound clients inside the VPN.
 * CONNECT200 follows a genuine fixed public-address connect; all later bytes
 * are unchanged original client/server bytes, never decrypted or synthesized.
 */
internal class OwnedScopedPublicConnectForwardProxy(
    private val run: String,
    private val publicIPv4: String,
    private val network: Network,
    private val manager: ConnectivityManager,
    private val originalSourceCurrent: () -> Boolean,
) : AutoCloseable {
    private val destination = validatedPublicIPv4(publicIPv4)
    private val server = ServerSocket(0, 2, InetAddress.getByAddress(byteArrayOf(127, 0, 0, 1))).apply { soTimeout = 200 }
    val port: Int get() = server.localPort
    private val closed = AtomicBoolean(false)
    private val client = AtomicReference<Socket?>()
    private val upstream = AtomicReference<Socket?>()
    private val workers = AtomicReference<List<Thread>>(emptyList())
    private val socketDeadline = AtomicLong(0)
    private val reservedBytes = AtomicLong(0)
    private val lock = Any()
    private val rows = mutableListOf<String>()
    private var accepted = 0
    private var failure: String? = null
    private val until = SystemClock.elapsedRealtime() + MAXIMUM_LIFETIME_MS
    private val watchdog = Thread({ watch() }, "owned-public-forward-deadline").apply { isDaemon = true }
    private val thread = Thread({ serve() }, "owned-public-forward-connect").apply { isDaemon = true }

    init {
        try {
            require(run.matches(Regex("[0-9a-f]{16}")))
            check(currentNetwork()) { "original validated non-VPN Network required" }
            check(owned.putIfAbsent(run, this) == null) { "this exact run already owns a forward peer" }
            watchdog.start(); thread.start()
        } catch (error: Throwable) {
            closed.set(true); runCatching { server.close() }
            if (watchdog.isAlive) watchdog.join(1_000)
            owned.remove(run, this)
            throw error
        }
    }

    private fun currentNetwork(): Boolean {
        val caps = manager.getNetworkCapabilities(network) ?: return false
        return manager.allNetworks.contains(network) && caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) &&
            caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED) && !caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN) &&
            originalSourceCurrent()
    }

    private fun remaining(): Int {
        val left = minOf(until, socketDeadline.get()) - SystemClock.elapsedRealtime()
        check(!closed.get() && left > 0 && currentNetwork()) { "original network/absolute relay deadline changed" }
        return left.coerceAtMost(Int.MAX_VALUE.toLong()).toInt()
    }

    private fun watch() {
        while (!closed.get()) {
            val now = SystemClock.elapsedRealtime()
            if (now >= until) { closed.set(true); runCatching { server.close() } }
            if (closed.get() || socketDeadline.get().let { it > 0 && now >= it }) {
                runCatching { client.get()?.close() }; runCatching { upstream.get()?.close() }
            }
            if (!closed.get()) SystemClock.sleep(20)
        }
    }

    private fun serve() {
        try {
            while (!closed.get() && SystemClock.elapsedRealtime() < until && synchronized(lock) { accepted < CONNECTION_LIMIT }) {
                val socket = try { server.accept() } catch (_: SocketTimeoutException) { continue }
                val ordinal = synchronized(lock) { ++accepted }
                client.set(socket)
                val startedElapsed = SystemClock.elapsedRealtime()
                socketDeadline.set(minOf(until, startedElapsed + SOCKET_BUDGET_MS))
                val row = JSONObject().put("ordinal", ordinal).put("run_id", run).put("started_unix_ms", System.currentTimeMillis())
                    .put("client_ip", socket.inetAddress.hostAddress).put("client_port", socket.port)
                    .put("server_ip", socket.localAddress.hostAddress).put("server_port", socket.localPort)
                    .put("accepted_elapsed_ms", startedElapsed).put("socket_deadline_elapsed_ms", socketDeadline.get())
                    .put("upstream_connections", 0).put("upstream_network_handle", network.networkHandle)
                    .put("upstream_network_bound_before_connect", false).put("response_written", false)
                    .put("client_to_upstream_bytes", 0).put("upstream_to_client_bytes", 0)
                    .put("client_eof_observed", false).put("upstream_eof_observed", false).put("relay_workers_joined", false)
                var upload: Thread? = null
                var download: Thread? = null
                try {
                    val input = socket.getInputStream()
                    var headerBytes = 0
                    fun byte(): Int {
                        check(++headerBytes <= 16 * 1024)
                        socket.soTimeout = remaining()
                        val value = input.read(); remaining(); check(value >= 0)
                        return value
                    }
                    fun line(): String {
                        val text = StringBuilder()
                        while (true) {
                            val value = byte()
                            if (value == 13) { check(byte() == 10); return text.toString() }
                            check(value in 32..126 && text.length < 2048); text.append(value.toChar())
                        }
                    }
                    val request = line().split(' ')
                    check(request.size == 3 && request[0] == "CONNECT" && request[2] in setOf("HTTP/1.0", "HTTP/1.1"))
                    val headers = linkedMapOf<String, String>()
                    while (true) {
                        val text = line(); if (text.isEmpty()) break
                        val colon = text.indexOf(':'); check(colon > 0)
                        val name = text.substring(0, colon).lowercase(Locale.ROOT)
                        check(!headers.containsKey(name)); headers[name] = text.substring(colon + 1).trim()
                    }
                    val approved = headers["x-netpilot-test-run"] == run && request[1] == "$HOST:443" && headers["host"] == "$HOST:443"
                    row.put("authority", if (request[1] == "$HOST:443") request[1] else "unapproved")
                        .put("approved_run_header", headers["x-netpilot-test-run"] == run).put("approved_authority", approved)
                        .put("connect_header_bytes", headerBytes)
                    if (!approved) {
                        remaining()
                        socket.getOutputStream().write("HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\nConnection: close\r\n\r\n".toByteArray(Charsets.US_ASCII))
                        remaining(); row.put("response_status", 403).put("response_written", true)
                        continue
                    }
                    val target = Socket()
                    upstream.set(target)
                    check(!target.isConnected && currentNetwork())
                    network.bindSocket(target) // Actual original underlay, before any target connect.
                    row.put("upstream_network_bound_before_connect", true)
                    target.connect(InetSocketAddress(destination, 443), minOf(5_000, remaining()))
                    remaining()
                    check(target.isConnected && target.inetAddress == destination && target.port == 443 && currentNetwork())
                    row.put("upstream_connections", 1).put("upstream_local_ip", target.localAddress.hostAddress)
                        .put("upstream_local_port", target.localPort).put("upstream_peer_ip", target.inetAddress.hostAddress)
                        .put("upstream_peer_port", target.port).put("upstream_connected_unix_ms", System.currentTimeMillis())
                        .put("original_network_current_at_connect", true)
                    socket.getOutputStream().write("HTTP/1.1 200 Connection Established\r\n\r\n".toByteArray(Charsets.US_ASCII))
                    remaining(); row.put("response_status", 200).put("response_written", true)
                    val uploadBytes = AtomicLong(0); val downloadBytes = AtomicLong(0)
                    val uploadEOF = AtomicBoolean(false); val downloadEOF = AtomicBoolean(false)
                    val relayFailure = AtomicReference<String?>()
                    fun relay(from: Socket, to: Socket, bytes: AtomicLong, eof: AtomicBoolean, ceiling: Long) {
                        try {
                            val buffer = ByteArray(8 * 1024)
                            while (true) {
                                from.soTimeout = remaining()
                                val count = from.getInputStream().read(buffer)
                                remaining()
                                if (count == -1) { eof.set(true); to.shutdownOutput(); break }
                                check(count > 0 && bytes.get() + count <= ceiling)
                                check(reservedBytes.addAndGet(count.toLong()) <= TOTAL_BYTE_LIMIT)
                                to.getOutputStream().write(buffer, 0, count)
                                bytes.addAndGet(count.toLong())
                                remaining()
                            }
                        } catch (error: Throwable) {
                            relayFailure.compareAndSet(null, error.javaClass.simpleName)
                            runCatching { from.close() }; runCatching { to.close() }
                        }
                    }
                    val uploadWorker = Thread({ relay(socket, target, uploadBytes, uploadEOF, UPLOAD_LIMIT) }, "owned-public-forward-upload").apply { isDaemon = true }
                    val downloadWorker = Thread({ relay(target, socket, downloadBytes, downloadEOF, DOWNLOAD_LIMIT) }, "owned-public-forward-download").apply { isDaemon = true }
                    upload = uploadWorker; download = downloadWorker
                    workers.set(listOf(uploadWorker, downloadWorker)); uploadWorker.start(); downloadWorker.start()
                    try {
                        uploadWorker.join(remaining().toLong()); downloadWorker.join(remaining().toLong())
                    } finally {
                        row.put("client_to_upstream_bytes", uploadBytes.get()).put("upstream_to_client_bytes", downloadBytes.get())
                            .put("client_eof_observed", uploadEOF.get()).put("upstream_eof_observed", downloadEOF.get())
                        relayFailure.get()?.let { row.put("relay_failure_class", it) }
                    }
                    check(!uploadWorker.isAlive && !downloadWorker.isAlive && relayFailure.get() == null && uploadEOF.get() && downloadEOF.get()) {
                        "both original relay directions must observe EOF and join"
                    }
                } catch (error: Throwable) {
                    row.put("failure_class", error.javaClass.simpleName)
                } finally {
                    runCatching { socket.close() }.onFailure { row.put("client_close_failure_class", it.javaClass.simpleName) }
                    runCatching { upstream.get()?.close() }.onFailure { row.put("upstream_close_failure_class", it.javaClass.simpleName) }
                    upload?.let { if (it.isAlive) it.join(1_000) }; download?.let { if (it.isAlive) it.join(1_000) }
                    val joined = listOfNotNull(upload, download).none { it.isAlive }
                    row.put("socket_closed", socket.isClosed).put("upstream_socket_closed", upstream.get()?.isClosed ?: true)
                        .put("relay_workers_joined", joined).put("ended_unix_ms", System.currentTimeMillis())
                    if (joined) { workers.set(emptyList()); client.compareAndSet(socket, null); upstream.set(null); socketDeadline.set(0) }
                    else { closed.set(true); runCatching { server.close() } }
                    synchronized(lock) { rows.add(row.toString()) }
                }
            }
        } catch (error: Throwable) {
            if (!closed.get()) synchronized(lock) { failure = error.javaClass.simpleName }
        } finally {
            closed.set(true); runCatching { server.close() }
            runCatching { client.get()?.close() }; runCatching { upstream.get()?.close() }
        }
    }

    fun snapshot(): JSONObject = synchronized(lock) {
        JSONObject().put("run_id", run).put("listen", "127.0.0.1").put("port", port).put("fixed_hostname", HOST)
            .put("fixed_public_ipv4", publicIPv4).put("original_network_handle", network.networkHandle)
            .put("accepted_connections", accepted).put("completed_connections", rows.size).put("connections", JSONArray(rows.map { JSONObject(it) }))
            .put("socket_active", client.get() != null || upstream.get() != null || workers.get().any { it.isAlive })
            .put("server_closed", server.isClosed).put("worker_terminated", !thread.isAlive && !watchdog.isAlive && workers.get().none { it.isAlive })
            .put("failure_class", failure ?: JSONObject.NULL).put("maximum_lifetime_ms", MAXIMUM_LIFETIME_MS)
            .put("connection_limit", CONNECTION_LIMIT).put("maximum_concurrency", 1).put("socket_budget_ms", SOCKET_BUDGET_MS)
            .put("upload_byte_limit", UPLOAD_LIMIT).put("download_byte_limit", DOWNLOAD_LIMIT).put("total_byte_limit", TOTAL_BYTE_LIMIT)
            .put("reserved_bytes", reservedBytes.get()).put("TLS_intercepted", false).put("HTTP_body_synthesized", false)
    }

    fun settledSnapshot(): JSONObject {
        val deadline = SystemClock.elapsedRealtime() + 2_000
        do {
            val value = snapshot()
            if (!value.getBoolean("socket_active") && value.getInt("accepted_connections") == value.getInt("completed_connections")) return value
            SystemClock.sleep(20)
        } while (SystemClock.elapsedRealtime() < deadline)
        error("owned forward peer actual sockets/directions did not settle")
    }

    override fun close() {
        closed.set(true); runCatching { server.close() }
        runCatching { client.get()?.close() }; runCatching { upstream.get()?.close() }
        if (thread.isAlive) thread.join(3_000)
        if (watchdog.isAlive) watchdog.join(1_000)
        if (!thread.isAlive && !watchdog.isAlive && workers.get().none { it.isAlive } && client.get() == null && upstream.get() == null) owned.remove(run, this)
    }

    companion object {
        const val HOST = "cn.bing.com"
        /** Same literal-only public IPv4 boundary as the private response probe. */
        fun validatedPublicIPv4(value: String): InetAddress {
            val parts = value.split('.')
            require(parts.size == 4 && parts.all { Regex("0|[1-9][0-9]{0,2}").matches(it) })
            val n = parts.map(String::toInt)
            require(n.all { it in 0..255 })
            val (a, b, c) = n
            require(a in 1..223 && a !in setOf(10, 127) &&
                !(a == 100 && b in 64..127) && !(a == 169 && b == 254) && !(a == 172 && b in 16..31) &&
                !(a == 192 && (b == 168 || b == 0 && c in setOf(0, 2) || b == 88 && c == 99)) &&
                !(a == 198 && (b in 18..19 || b == 51 && c == 100)) && !(a == 203 && b == 0 && c == 113))
            return InetAddress.getByAddress(n.map { it.toByte() }.toByteArray())
        }
        private const val MAXIMUM_LIFETIME_MS = 240_000L
        private const val SOCKET_BUDGET_MS = 20_000L
        private const val CONNECTION_LIMIT = 12
        private const val UPLOAD_LIMIT = 64 * 1024L
        private const val DOWNLOAD_LIMIT = 256 * 1024L
        private const val TOTAL_BYTE_LIMIT = 4 * 1024 * 1024L
        private val owned = ConcurrentHashMap<String, OwnedScopedPublicConnectForwardProxy>()
        fun closeExactInterruptedRun(run: String): JSONObject {
            val peer = owned[run] ?: return JSONObject().put("known", false).put("reason", "no_retained_exact_forward_peer_after_possible_process_restart")
            peer.close(); return peer.snapshot().put("known", true)
        }
    }
}

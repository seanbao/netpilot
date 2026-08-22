package app.netpilot.android

import android.os.SystemClock
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.ServerSocket
import java.net.Socket
import java.net.SocketTimeoutException
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.FutureTask
import java.util.concurrent.TimeUnit
import java.security.MessageDigest
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference
import org.json.JSONArray
import org.json.JSONObject

/** Exact-run loopback HEAD204 target for the original Native health check, never a relay. */
internal class OwnedScopedNativeHealthEndpoint(private val run: String, private val absoluteDeadline: Long = Long.MAX_VALUE,
    private val localHostAlias: String? = null) : AutoCloseable {
    private val server = ServerSocket(0, 4, InetAddress.getByAddress(byteArrayOf(127, 0, 0, 1))).apply { soTimeout = 200 }
    val url = "http://127.0.0.1:${server.localPort}/health/$run"
    val port: Int get() = server.localPort
    private val dns = localHostAlias?.let { DatagramSocket(0, InetAddress.getByAddress(byteArrayOf(127, 0, 0, 1))).apply { soTimeout = 200 } }
    val dnsPort: Int get() = checkNotNull(dns).localPort
    private val closed = AtomicBoolean(false)
    private val active = AtomicReference<Socket?>()
    private val rows = mutableListOf<JSONObject>()
    private var accepted = 0
    private var failure: String? = null
    private val until = minOf(absoluteDeadline, SystemClock.elapsedRealtime() + 120_000)
    private val dnsRows = mutableListOf<JSONObject>()
    private var dnsReceived = 0
    private var dnsRejected = 0
    private var dnsFailure: String? = null
    private val localClient = AtomicReference<Socket?>()
    private var localClientThread: Thread? = null
    private val thread = Thread({ serve() }, "owned-native-health").apply { isDaemon = true }
    private val dnsThread = dns?.let { Thread({ serveDNS() }, "owned-local-DNS").apply { isDaemon = true } }
    init {
        try {
            require(run.matches(Regex("[0-9a-f]{16}")))
            require(localHostAlias == null || localHostAlias == "owned-local-$run.invalid")
        } catch (error: Throwable) { dns?.close(); server.close(); throw error }
        if (owned.putIfAbsent(run, this) != null) { dns?.close(); server.close(); error("exact run already owns health endpoint") }
        try { thread.start(); dnsThread?.start() } catch (error: Throwable) { close(); throw error }
    }
    private fun serve() {
        try {
            while (!closed.get() && SystemClock.elapsedRealtime() < until && synchronized(rows) { accepted < 8 }) {
                val socket = try { server.accept() } catch (_: SocketTimeoutException) { continue }
                active.set(socket)
                val deadline = minOf(until, SystemClock.elapsedRealtime() + 3_000)
                val row = JSONObject().put("ordinal", synchronized(rows) { ++accepted }).put("started_unix_ms", System.currentTimeMillis())
                try {
                    val input = socket.getInputStream(); var bytes = 0
                    fun remaining(): Int = (deadline - SystemClock.elapsedRealtime()).toInt().also { check(!closed.get() && it > 0) }
                    fun byte(): Int { check(++bytes <= 8 * 1024); socket.soTimeout = remaining(); return input.read().also { remaining(); check(it >= 0) } }
                    fun line(): String {
                        val value = StringBuilder()
                        while (true) { val ch = byte(); if (ch == 13) { check(byte() == 10); return value.toString() }
                            check(ch in 32..126 && value.length < 2048); value.append(ch.toChar()) }
                    }
                    val request = line().split(' ')
                    check(request.size == 3 && request[0] == "HEAD" && request[1] == "/health/$run" && request[2] in setOf("HTTP/1.0", "HTTP/1.1"))
                    var host = ""
                    while (true) { val h = line(); if (h.isEmpty()) break; val colon = h.indexOf(':'); check(colon > 0)
                        if (h.substring(0, colon).equals("Host", true)) { check(host.isEmpty()); host = h.substring(colon + 1).trim() } }
                    check(host == "127.0.0.1:${server.localPort}" || localHostAlias != null && host == "$localHostAlias:${server.localPort}")
                    remaining(); socket.getOutputStream().write("HTTP/1.1 204 No Content\r\nContent-Length: 0\r\nConnection: close\r\n\r\n".toByteArray(Charsets.US_ASCII))
                    socket.getOutputStream().flush(); remaining()
                    row.put("method", "HEAD").put("exact_run_path", true).put("header_bytes", bytes).put("response_status", 204).put("response_written", true)
                } catch (error: Throwable) { row.put("failure_class", error.javaClass.simpleName); synchronized(rows) { failure = error.javaClass.simpleName } }
                finally { runCatching { socket.close() }; active.compareAndSet(socket, null)
                    row.put("socket_closed", socket.isClosed).put("ended_unix_ms", System.currentTimeMillis()); synchronized(rows) { rows.add(row) } }
            }
        } catch (error: Throwable) { if (!closed.get()) synchronized(rows) { failure = error.javaClass.simpleName } }
        finally { runCatching { server.close() }; closed.set(true) }
    }
    /** Fixed nonce A/IN responder only; unknown questions are refused without retaining names. */
    private fun serveDNS() {
        val socket = checkNotNull(dns)
        val question = checkNotNull(localHostAlias).split('.').flatMap { label ->
            listOf(label.length.toByte()) + label.toByteArray(Charsets.US_ASCII).toList()
        }.toByteArray() + byteArrayOf(0, 0, 1, 0, 1)
        fun digest(raw: ByteArray) = MessageDigest.getInstance("SHA-256").digest(raw).joinToString("") { "%02x".format(it.toInt() and 255) }
        try {
            while (!closed.get() && SystemClock.elapsedRealtime() < until && synchronized(dnsRows) { dnsReceived < 12 }) {
                val packet = DatagramPacket(ByteArray(513), 513)
                try { socket.receive(packet) } catch (_: SocketTimeoutException) { continue }
                synchronized(dnsRows) { dnsReceived++ }
                val raw = packet.data.copyOfRange(packet.offset, packet.offset + packet.length)
                fun u16(offset: Int) = ((raw[offset].toInt() and 255) shl 8) or (raw[offset + 1].toInt() and 255)
                val end = 12 + question.size
                val questionExact = raw.size in 12..512 && raw.size >= end &&
                    (u16(2) and 0xFEFF) == 0 && u16(4) == 1 && u16(6) == 0 && u16(8) == 0 &&
                    raw.copyOfRange(12, end).contentEquals(question)
                // Accept no additional record, or one empty root OPT. Nonempty
                // EDNS options/other formats are explicitly refused, not parsed
                // without a bound or echoed into diagnostics.
                val tailExact = questionExact && (u16(10) == 0 && raw.size == end ||
                    u16(10) == 1 && raw.size == end + 11 && raw[end] == 0.toByte() && u16(end + 1) == 41 &&
                    u16(end + 3) in 512..4096 && raw[end + 5] == 0.toByte() && raw[end + 6] == 0.toByte() &&
                    (u16(end + 7) and 0x7FFF) == 0 && u16(end + 9) == 0)
                val exact = packet.address.isLoopbackAddress && tailExact
                if (!exact) {
                    synchronized(dnsRows) { dnsRejected++ }
                    if (raw.size >= 2 && packet.address.isLoopbackAddress) {
                        val refused = ByteArray(12); refused[0] = raw[0]; refused[1] = raw[1]; refused[2] = 0x81.toByte(); refused[3] = 0x85.toByte()
                        socket.send(DatagramPacket(refused, refused.size, packet.address, packet.port))
                    }
                    continue
                }
                val response = raw.copyOfRange(0, 12 + question.size) +
                    byteArrayOf(0xC0.toByte(), 12, 0, 1, 0, 1, 0, 0, 0, 1, 0, 4, 127, 0, 0, 1)
                response[2] = (0x80 or (raw[2].toInt() and 1)).toByte(); response[3] = 0x80.toByte(); response[6] = 0; response[7] = 1
                response[8] = 0; response[9] = 0; response[10] = 0; response[11] = 0
                check(!closed.get() && SystemClock.elapsedRealtime() < until)
                socket.send(DatagramPacket(response, response.size, packet.address, packet.port))
                synchronized(dnsRows) { dnsRows.add(JSONObject().put("query_id", u16(0)).put("exact_nonce_A_IN", true)
                    .put("query_bytes", raw.size).put("query_sha256", digest(raw)).put("response_bytes", response.size)
                    .put("response_sha256", digest(response)).put("answer_ipv4", "127.0.0.1").put("ttl_seconds", 1)
                    .put("answered_unix_ms", System.currentTimeMillis())) }
            }
        } catch (error: Throwable) { if (!closed.get()) synchronized(dnsRows) { dnsFailure = error.javaClass.simpleName } }
        finally { runCatching { socket.close() } }
    }
    /** One ordinary App HEAD; the callback observes the actual Native connection before sending. */
    fun requestLocalBoundary(onConnected: (Int) -> Unit): JSONObject {
        val hostname = checkNotNull(localHostAlias)
        check(localClientThread == null && !closed.get())
        val deadline = minOf(absoluteDeadline, SystemClock.elapsedRealtime() + 25_000)
        val report = JSONObject().put("started_unix_ms", System.currentTimeMillis()).put("hostname", hostname).put("port", port)
        val task = FutureTask {
            fun remaining(): Int = (deadline - SystemClock.elapsedRealtime()).toInt().also {
                check(!closed.get() && !Thread.currentThread().isInterrupted && it > 0)
            }
            remaining()
            val destination = InetSocketAddress(hostname, port)
            remaining()
            check(destination.address.hostAddress.startsWith("198.18.")) { "local boundary App DNS bypassed the original Fake-IP pool" }
            report.put("app_resolved_fake_ip", destination.address.hostAddress)
            Socket().use { socket ->
                localClient.set(socket)
                try {
                    socket.connect(destination, remaining())
                    report.put("application_local_port", socket.localPort)
                    onConnected(socket.localPort); remaining()
                    socket.getOutputStream().write("HEAD /health/$run HTTP/1.1\r\nHost: $hostname:$port\r\nConnection: close\r\n\r\n".toByteArray(Charsets.US_ASCII))
                    socket.getOutputStream().flush()
                    val response = StringBuilder()
                    while (true) {
                        socket.soTimeout = remaining()
                        val next = socket.getInputStream().read(); remaining()
                        if (next < 0) break
                        check(response.length < 1024 && next in 9..126); response.append(next.toChar())
                    }
                    check(response.toString() == "HTTP/1.1 204 No Content\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
                    report.put("http_status", 204).put("complete_HEAD_and_EOF", true).put("request_count", 1)
                } finally { socket.close(); localClient.compareAndSet(socket, null); report.put("socket_closed", socket.isClosed) }
            }
        }
        val worker = Thread(task, "owned-local-boundary").apply { isDaemon = true }; localClientThread = worker
        try {
            check(deadline > SystemClock.elapsedRealtime()); worker.start()
            val left = deadline - SystemClock.elapsedRealtime(); check(left > 0)
            task.get(left, TimeUnit.MILLISECONDS)
        } finally {
            if (!task.isDone) task.cancel(true)
            runCatching { localClient.get()?.close() }
            val left = (deadline - SystemClock.elapsedRealtime()).coerceAtMost(1_000)
            if (worker.isAlive && left > 0) worker.join(left)
        }
        check(!worker.isAlive && localClient.get() == null) { "local client termination remains unknown" }
        return report.put("worker_terminated", true).put("ended_unix_ms", System.currentTimeMillis())
    }
    fun snapshot(): JSONObject = synchronized(rows) {
        JSONObject().put("run_id", run).put("url", url).put("accepted_connections", accepted).put("completed_connections", rows.size)
            .put("successful_HEAD_204", rows.count { it.optBoolean("response_written") && it.optInt("response_status") == 204 && it.optBoolean("socket_closed") })
            .put("connections", JSONArray(rows.map { JSONObject(it.toString()) })).put("failure_class", failure ?: JSONObject.NULL)
            .put("socket_active", active.get() != null).put("server_closed", server.isClosed).put("worker_terminated", !thread.isAlive)
            .put("maximum_connections", 8).put("maximum_header_bytes", 8 * 1024).put("socket_budget_ms", 3_000).put("maximum_lifetime_ms", 120_000)
            .put("local_client_worker_terminated", localClientThread?.isAlive != true).put("local_client_socket_active", localClient.get() != null)
            .put("dns", synchronized(dnsRows) { JSONObject().put("received_queries", dnsReceived).put("rejected_queries", dnsRejected)
                .put("exact_A_answers", dnsRows.size).put("rows", JSONArray(dnsRows.map { JSONObject(it.toString()) }))
                .put("failure_class", dnsFailure ?: JSONObject.NULL).put("maximum_queries", 12).put("maximum_bytes", 512)
                .put("socket_closed", dns == null || dns.isClosed).put("worker_terminated", dnsThread?.isAlive != true) })
    }
    override fun close() = close(Long.MAX_VALUE)
    fun close(cleanupDeadline: Long) {
        closed.set(true); runCatching { server.close() }; runCatching { active.get()?.close() }
        runCatching { dns?.close() }; runCatching { localClient.get()?.close() }; localClientThread?.interrupt()
        for (worker in listOfNotNull(thread, dnsThread, localClientThread)) {
            val remaining = minOf(1_000L, cleanupDeadline - SystemClock.elapsedRealtime())
            if (worker.isAlive && remaining > 0) worker.join(remaining)
        }
        if (!thread.isAlive && active.get() == null && dnsThread?.isAlive != true && (dns == null || dns.isClosed) &&
            localClientThread?.isAlive != true && localClient.get() == null) owned.remove(run, this)
    }
    companion object {
        private val owned = ConcurrentHashMap<String, OwnedScopedNativeHealthEndpoint>()
        fun closeExactInterruptedRun(run: String, cleanupDeadline: Long = Long.MAX_VALUE): JSONObject {
            val endpoint = owned[run] ?: return JSONObject().put("known", false).put("reason", "no_retained_exact_process_local_health_object")
            endpoint.close(cleanupDeadline); return endpoint.snapshot().put("known", true)
        }
    }
}

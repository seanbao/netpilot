package app.netpilot.android

import android.os.SystemClock
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.net.SocketTimeoutException
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import org.json.JSONArray
import org.json.JSONObject

/** Owned finite loopback fault peer, not a relay, resolver, health producer or egress selector. */
internal class OwnedScopedConnectRejectProxy(private val run: String, private val publicIPv4: String,
    approvedDomains: Set<String> = setOf("www.baidu.com"), private val bindPort: Int = 0,
    private val controlled: AndroidScopedControlledOrigin? = null,
    absoluteBusinessDeadlineElapsedMS: Long? = null) : AutoCloseable {
    private val approvedDomains = approvedDomains.toSet()
    init { require(run.matches(Regex("[0-9a-f]{16}"))); require(publicIPv4.matches(Regex("[0-9.]{7,15}"))) }
    init {
        controlled?.requireCurrent()
        require(approvedDomains.isNotEmpty())
        require(if (controlled == null) approvedDomains.all { it in setOf("www.baidu.com", "www.bing.com", "cn.bing.com") }
            else controlled.run == run && publicIPv4 == controlled.peer.directIPv4 && approvedDomains.all { domain ->
                controlled.peer.targets.any { it.scope == "business" && it.uri.host == domain }
            })
    }
    private val approvedAuthorities = approvedDomains.map { domain ->
        if (controlled == null) "$domain:443" else controlled.peer.targets.single { it.scope == "business" && it.uri.host == domain }.uri.rawAuthority
    }.toSet()
    private val literalAuthority = "$publicIPv4:${controlled?.peer?.target("business", "gamma")?.uri?.port ?: 443}"
    init { require(bindPort in 0..65535) }
    private val startedElapsedMS = SystemClock.elapsedRealtime()
    private val until = absoluteBusinessDeadlineElapsedMS?.also { deadline ->
        require(deadline > startedElapsedMS && deadline - startedElapsedMS <= 360_000L) {
            "owned peer deadline must remain within the original business window"
        }
    } ?: (startedElapsedMS + 240_000L)
    private val server = ServerSocket(bindPort, 4, InetAddress.getByAddress(byteArrayOf(127, 0, 0, 1))).apply { soTimeout = 200 }
    val port: Int get() = server.localPort
    private val closed = AtomicBoolean(false)
    private val ipControl = AtomicBoolean(false)
    private val holdNext = AtomicBoolean(false)
    private val heldConnect = AtomicReference<CountDownLatch?>()
    private val active = AtomicReference<Socket?>()
    private val lock = Any()
    private val rows = mutableListOf<String>()
    private var accepted = 0
    private var failure: String? = null
    private val thread = Thread({ serve() }, "owned-scoped-connect-reject").apply { isDaemon = true; start() }
    init {
        if (owned.putIfAbsent(run, this) != null) {
            close()
            error("this exact run already owns a live peer")
        }
    }

    private fun serve() {
        try {
            while (!closed.get() && SystemClock.elapsedRealtime() < until) {
                if (synchronized(lock) { accepted >= 64 }) break
                val socket = try { server.accept() } catch (_: SocketTimeoutException) { continue }
                val acceptedElapsed = SystemClock.elapsedRealtime()
                val socketDeadline = minOf(until, acceptedElapsed + 3_000)
                val ordinal = synchronized(lock) { ++accepted }
                active.set(socket)
                val row = JSONObject().put("ordinal", ordinal).put("run_id", run)
                    .put("started_unix_ms", System.currentTimeMillis()).put("client_port", socket.port)
                    .put("server_port", port).put("upstream_connections", 0).put("business_forwarded_bytes", 0)
                    .put("accepted_elapsed_ms", acceptedElapsed).put("socket_deadline_elapsed_ms", socketDeadline)
                try {
                    val input = socket.getInputStream()
                    var total = 0
                    fun checkDeadline(): Int {
                        val remaining = socketDeadline - SystemClock.elapsedRealtime()
                        check(!closed.get() && remaining > 0) { "owned socket absolute deadline" }
                        return remaining.toInt()
                    }
                    fun byte(): Int {
                        check(++total <= 16 * 1024)
                        socket.soTimeout = checkDeadline()
                        val value = input.read()
                        checkDeadline() // A late return may not extend parsing or send a response.
                        check(value >= 0)
                        return value
                    }
                    fun line(): String {
                        val value = StringBuilder()
                        while (true) {
                            val ch = byte()
                            if (ch == 13) { check(byte() == 10); return value.toString() }
                            check(ch in 32..126 && value.length < 2048); value.append(ch.toChar())
                        }
                    }
                    val request = line().split(' ')
                    check(request.size == 3 && request[0] == "CONNECT" && request[2] in setOf("HTTP/1.0", "HTTP/1.1"))
                    val headers = linkedMapOf<String, String>()
                    while (true) {
                        val text = line(); if (text.isEmpty()) break
                        val separator = text.indexOf(':'); check(separator > 0)
                        val name = text.substring(0, separator).lowercase(java.util.Locale.ROOT)
                        check(!headers.containsKey(name)); headers[name] = text.substring(separator + 1).trim()
                    }
                    val approved = headers["x-netpilot-test-run"] == run
                    val target = request[1]
                    val isDomain = target in approvedAuthorities
                    val isIP = target == literalAuthority
                    val controlWindow = ipControl.get()
                    val status = if (approved && isDomain && !controlWindow) 502 else 403
                    row.put("authority", if (isDomain || isIP) target else "unapproved")
                        .put("approved_run_header", approved).put("approved_authority", approved && (isDomain || isIP))
                        .put("literal_ip_control_window", controlWindow)
                        .put("connect_header_bytes", total).put("response_status", status)
                    if (approved && isDomain && !controlWindow && holdNext.compareAndSet(true, false)) {
                        row.put("held_response", true).put("response_status", 0).put("response_written", false)
                            .put("held_header_unix_ms", System.currentTimeMillis()).put("peer_eof_observed", false)
                        heldConnect.get()?.countDown()
                        socket.soTimeout = checkDeadline()
                        val next = input.read()
                        checkDeadline()
                        if (next == -1 && !closed.get()) row.put("peer_eof_observed", true)
                            .put("peer_eof_unix_ms", System.currentTimeMillis())
                        check(next == -1 && !closed.get()) { "held CONNECT did not observe peer EOF" }
                        continue // No CONNECT success, target connection, TLS or business forwarding.
                    }
                    val reason = if (status == 502) "Bad Gateway" else "Forbidden"
                    val response = "HTTP/1.1 $status $reason\r\nContent-Length: 0\r\nConnection: close\r\n\r\n".toByteArray(Charsets.US_ASCII)
                    checkDeadline()
                    socket.getOutputStream().write(response); socket.getOutputStream().flush()
                    checkDeadline()
                    row.put("response_written", true).put("response_written_unix_ms", System.currentTimeMillis())
                    // No CONNECT200, target socket, TLS byte read, interception or business replay.
                } catch (error: Throwable) {
                    row.put("failure_class", error.javaClass.simpleName)
                    if (row.optBoolean("held_response")) row.put("held_response_timed_out", error is SocketTimeoutException ||
                        SystemClock.elapsedRealtime() >= socketDeadline)
                } finally {
                    runCatching { socket.close() }.onFailure { row.put("close_failure_class", it.javaClass.simpleName) }
                    active.compareAndSet(socket, null)
                    row.put("socket_closed", socket.isClosed).put("ended_unix_ms", System.currentTimeMillis())
                    synchronized(lock) { rows.add(row.toString()) }
                }
            }
        } catch (error: Throwable) {
            if (!closed.get()) synchronized(lock) { failure = error.javaClass.simpleName }
        } finally {
            runCatching { server.close() }
            closed.set(true)
        }
    }

    fun snapshot(): JSONObject = synchronized(lock) {
        JSONObject().put("run_id", run).put("listen", "127.0.0.1").put("port", port)
            .put("accepted_connections", accepted).put("completed_connections", rows.size)
            .put("connections", JSONArray(rows.map { JSONObject(it) }))
            .put("socket_active", active.get() != null).put("server_closed", server.isClosed)
            .put("worker_terminated", !thread.isAlive).put("failure_class", failure ?: JSONObject.NULL)
            .put("connection_limit", 64).put("maximum_lifetime_ms", until - startedElapsedMS)
            .put("started_elapsed_ms", startedElapsedMS).put("deadline_elapsed_ms", until)
            .put("upstream_connections", 0).put("business_forwarded_bytes", 0)
    }

    fun settledSnapshot(): JSONObject {
        val deadline = SystemClock.elapsedRealtime() + 2_000
        do {
            val value = snapshot()
            if (!value.getBoolean("socket_active") && value.getInt("accepted_connections") == value.getInt("completed_connections")) return value
            SystemClock.sleep(20)
        } while (SystemClock.elapsedRealtime() < deadline)
        error("owned CONNECT peer did not settle its actual receipts")
    }

    /** Changes only this owned peer's fault response, never client routing or native metadata. */
    fun literalControlWindow(enabled: Boolean) {
        val state = settledSnapshot()
        check(!state.getBoolean("server_closed") && !state.getBoolean("worker_terminated"))
        ipControl.set(enabled)
    }

    fun holdNextApprovedConnect() {
        val state = settledSnapshot()
        check(!state.getBoolean("server_closed") && !state.getBoolean("worker_terminated") && !ipControl.get())
        check(heldConnect.compareAndSet(null, CountDownLatch(1)) && holdNext.compareAndSet(false, true))
    }

    fun awaitHeldConnect(timeoutMS: Long): Boolean {
        require(timeoutMS in 1..3_000)
        return checkNotNull(heldConnect.get()).await(timeoutMS, TimeUnit.MILLISECONDS)
    }

    fun resumeImmediateRejections() {
        val state = settledSnapshot()
        check(!state.getBoolean("server_closed") && !state.getBoolean("worker_terminated") && !holdNext.get())
        heldConnect.set(null)
    }

    override fun close() {
        closed.set(true)
        runCatching { server.close() }
        runCatching { active.get()?.close() }
        if (thread.isAlive) thread.join(1_000)
        if (!thread.isAlive && active.get() == null) owned.remove(run, this)
    }

    companion object {
        private val owned = ConcurrentHashMap<String, OwnedScopedConnectRejectProxy>()
        /** New worker after real death; never guess a port or claim the old worker survived. */
        fun resumeExactRun(run: String, publicIPv4: String, port: Int, controlled: AndroidScopedControlledOrigin? = null): OwnedScopedConnectRejectProxy {
            require(port in 1..65535 && owned[run] == null)
            return OwnedScopedConnectRejectProxy(run, publicIPv4, bindPort = port,
                approvedDomains = controlled?.let { setOf(it.endpoint("gamma").host) } ?: setOf("www.baidu.com"), controlled = controlled)
        }
        /** Exact process-local object only; no port guessing or reconstructed socket ownership. */
        fun closeExactInterruptedRun(run: String): JSONObject {
            val peer = owned[run] ?: return JSONObject().put("known", false)
                .put("reason", "no_retained_process_local_peer_object_after_possible_process_restart")
            peer.close()
            return peer.snapshot().put("known", true)
        }
    }
}

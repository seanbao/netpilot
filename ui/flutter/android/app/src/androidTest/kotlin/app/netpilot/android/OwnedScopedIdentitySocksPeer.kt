package app.netpilot.android

import android.os.SystemClock
import app.netpilot.android.AndroidScopedPublicLearningInstrumentedTest.Companion as Shared
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.ServerSocket
import java.net.Socket
import java.net.SocketTimeoutException
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicBoolean
import org.json.JSONArray
import org.json.JSONObject

/** Real, finite SOCKS5 transport peer. CONNECT fails; UDP returns only an owned receipt. */
internal class OwnedScopedIdentitySocksPeer(
    private val run: String,
    approvedTCP: Set<String>,
    approvedUDP: Set<String>,
    private val udpResponseIP: String,
) : AutoCloseable {
    val username = run
    val password = "identity-$run"
    private val tcpAuthorities = approvedTCP.toSet()
    private val udpAuthorities = approvedUDP.toSet()
    private val loopback = InetAddress.getByAddress(byteArrayOf(127, 0, 0, 1))
    private val responseIP = numericIPv4(udpResponseIP)
    private val server: ServerSocket
    val port: Int get() = server.localPort
    private val closed = AtomicBoolean(false)
    private val sockets = ConcurrentHashMap.newKeySet<Socket>()
    private val relays = ConcurrentHashMap.newKeySet<DatagramSocket>()
    private val lock = Any()
    private val controls = mutableListOf<String>()
    private val packets = mutableListOf<String>()
    private val workers = mutableListOf<Thread>()
    private var accepted = 0
    private var receivedDatagrams = 0
    private var failure: String? = null
    private val until = SystemClock.elapsedRealtime() + 120_000
    private val acceptor = Thread({ accept() }, "owned-identity-socks-accept").apply { isDaemon = true }
    private val watchdog = Thread({ watch() }, "owned-identity-socks-deadline").apply { isDaemon = true }

    init {
        require(run.matches(Regex("[0-9a-f]{16}")))
        require(tcpAuthorities.size in 1..8 && udpAuthorities.size in 1..3)
        require((tcpAuthorities + udpAuthorities).all { it.length in 3..253 && it.substringAfterLast(':').toInt() in 1..65535 })
        server = ServerSocket().let { socket ->
            try {
                socket.bind(InetSocketAddress(loopback, 0), 2)
                socket.soTimeout = 200
                socket
            } catch (error: Throwable) {
                runCatching { socket.close() }.exceptionOrNull()?.let(error::addSuppressed)
                throw error
            }
        }
        try {
            check(owned.putIfAbsent(run, this) == null) { "this exact run already owns a SOCKS peer" }
            acceptor.start(); watchdog.start()
        } catch (error: Throwable) {
            runCatching { close() }.exceptionOrNull()?.let(error::addSuppressed)
            throw error
        }
    }

    private fun watch() {
        while (!closed.get() && SystemClock.elapsedRealtime() < until) SystemClock.sleep(20)
        stopSockets()
    }

    private fun stopSockets() {
        closed.set(true)
        runCatching { server.close() }
        sockets.toList().forEach { runCatching { it.close() } }
        relays.toList().forEach { it.close() }
    }

    private fun accept() {
        try {
            while (!closed.get() && SystemClock.elapsedRealtime() < until) {
                val socket = try { server.accept() } catch (_: SocketTimeoutException) { continue }
                try {
                    sockets.add(socket)
                    val ordinal = synchronized(lock) {
                        check(!closed.get() && SystemClock.elapsedRealtime() < until && accepted < 32 && sockets.size <= 2) {
                            "owned SOCKS connection/concurrency bound"
                        }
                        ++accepted
                    }
                    val worker = Thread({ serve(socket, ordinal) }, "owned-identity-socks-$ordinal").apply { isDaemon = true }
                    synchronized(lock) { workers.add(worker) }
                    worker.start()
                } catch (error: Throwable) {
                    runCatching { socket.close() }.exceptionOrNull()?.let(error::addSuppressed)
                    sockets.remove(socket)
                    throw error
                }
            }
        } catch (error: Throwable) {
            if (!closed.get()) synchronized(lock) { failure = error.javaClass.simpleName }
        } finally { stopSockets() }
    }

    private fun serve(socket: Socket, ordinal: Int) {
        val row = JSONObject().put("ordinal", ordinal).put("run_id", run).put("started_unix_ms", System.currentTimeMillis())
            .put("client_port", socket.port).put("server_port", port).put("authentication_accepted", false)
            .put("upstream_connections", 0).put("business_forwarded_bytes", 0)
        var relay: DatagramSocket? = null
        var relayWorker: Thread? = null
        val deadline = minOf(until, SystemClock.elapsedRealtime() + 12_000)
        var readBytes = 0
        try {
            val input = socket.getInputStream()
            fun byte(): Int {
                val left = deadline - SystemClock.elapsedRealtime()
                check(!closed.get() && left > 0 && ++readBytes <= 1024)
                socket.soTimeout = left.coerceAtMost(3_000).toInt()
                val value = input.read(); check(value >= 0 && SystemClock.elapsedRealtime() < deadline)
                return value
            }
            fun bytes(count: Int) = ByteArray(count) { byte().toByte() }
            check(byte() == 5)
            val methods = bytes(byte().also { check(it in 1..16) })
            check(methods.any { it.toInt() == 2 }) { "run-specific username authentication required" }
            socket.getOutputStream().write(byteArrayOf(5, 2)); socket.getOutputStream().flush()
            check(byte() == 1)
            val user = bytes(byte().also { check(it in 1..64) }).toString(Charsets.US_ASCII)
            val pass = bytes(byte().also { check(it in 1..64) }).toString(Charsets.US_ASCII)
            val authenticated = user == username && pass == password
            socket.getOutputStream().write(byteArrayOf(1, if (authenticated) 0.toByte() else 1.toByte())); socket.getOutputStream().flush()
            row.put("authentication_accepted", authenticated)
            check(authenticated)
            check(byte() == 5)
            val command = byte(); check(byte() == 0)
            val address = address(byte(), ::byte)
            row.put("command", command).put("authority", address)
            when (command) {
                1 -> {
                    val approved = address in tcpAuthorities
                    row.put("approved_authority", approved).put("response_status", if (approved) 5 else 2)
                    reply(socket, if (approved) 5 else 2, loopback, 0)
                    row.put("response_written", true).put("response_written_unix_ms", System.currentTimeMillis())
                    check(approved) { "unapproved CONNECT authority" }
                }
                3 -> {
                    check(address == "0.0.0.0:0" || address.substringBeforeLast(':') == "127.0.0.1")
                    val actualRelay = DatagramSocket(null as java.net.SocketAddress?)
                    relay = actualRelay
                    relays.add(actualRelay)
                    actualRelay.bind(InetSocketAddress(loopback, 0))
                    actualRelay.soTimeout = 200
                    row.put("relay_port", actualRelay.localPort).put("response_status", 0)
                    reply(socket, 0, loopback, actualRelay.localPort)
                    row.put("response_written", true).put("response_written_unix_ms", System.currentTimeMillis())
                    val actualWorker = Thread({ receive(actualRelay, ordinal, deadline) }, "owned-identity-udp-$ordinal").apply { isDaemon = true }
                    relayWorker = actualWorker
                    synchronized(lock) { workers.add(actualWorker) }
                    actualWorker.start()
                    while (!closed.get() && SystemClock.elapsedRealtime() < deadline && !actualRelay.isClosed) {
                        socket.soTimeout = 200
                        try { check(input.read() == -1) { "UDP control channel contained unexpected bytes" }; break }
                        catch (_: SocketTimeoutException) { }
                    }
                }
                else -> { reply(socket, 7, loopback, 0); error("unapproved SOCKS command") }
            }
        } catch (error: Throwable) {
            if (closed.get() && error is java.net.SocketException && row.optInt("command") == 3 &&
                row.optBoolean("authentication_accepted") && row.optBoolean("response_written")) {
                row.put("control_closed_by_exact_owner", true)
            } else row.put("failure_class", error.javaClass.simpleName)
        }
        finally {
            relay?.close(); relay?.let(relays::remove)
            relayWorker?.join(1_000)
            runCatching { socket.close() }
            sockets.remove(socket)
            row.put("control_bytes_read", readBytes).put("socket_closed", socket.isClosed)
                .put("relay_closed", relay?.isClosed ?: true).put("relay_worker_terminated", relayWorker?.isAlive != true)
                .put("ended_unix_ms", System.currentTimeMillis())
            synchronized(lock) { controls.add(row.toString()) }
        }
    }

    private fun receive(relay: DatagramSocket, association: Int, deadline: Long) {
        try {
            while (!closed.get() && !relay.isClosed && SystemClock.elapsedRealtime() < deadline) {
                val packet = DatagramPacket(ByteArray(512), 512)
                try { relay.receive(packet) } catch (_: SocketTimeoutException) { continue }
                val receivedOrdinal = synchronized(lock) {
                    if (receivedDatagrams >= 4) {
                        failure = failure ?: "OwnedUDPDatagramLimit"
                        null
                    } else ++receivedDatagrams
                }
                if (receivedOrdinal == null) break
                val row = JSONObject().put("association", association).put("run_id", run)
                    .put("received_ordinal", receivedOrdinal).put("packet_limit_reached", receivedOrdinal == 4)
                    .put("received_unix_ms", System.currentTimeMillis()).put("client_port", packet.port).put("relay_port", relay.localPort)
                    .put("received_packet_bytes", packet.length).put("upstream_connections", 0).put("business_forwarded_bytes", 0)
                try {
                    check(packet.address == loopback && packet.length in 11..256 && SystemClock.elapsedRealtime() < deadline)
                    val input = packet.data.copyOfRange(packet.offset, packet.offset + packet.length).inputStream()
                    fun byte() = input.read().also { check(it >= 0) }
                    check(byte() == 0 && byte() == 0 && byte() == 0) { "fragmented or malformed SOCKS UDP packet" }
                    val authority = address(byte(), ::byte)
                    val payload = input.readBytes(); check(payload.size in 1..96)
                    val text = payload.toString(Charsets.US_ASCII)
                    val approved = authority in udpAuthorities && text.matches(Regex("NP_E9:$run:[0-9a-f]{16}"))
                    row.put("authority", authority).put("approved_authority", approved).put("payload_sha256", Shared.sha256(payload))
                    check(approved)
                    val receipt = receipt(run, payload)
                    val targetPort = authority.substringAfterLast(':').toInt()
                    val response = byteArrayOf(0, 0, 0, 1) + responseIP.address + byteArrayOf((targetPort ushr 8).toByte(), targetPort.toByte()) + receipt
                    check(!closed.get() && SystemClock.elapsedRealtime() < deadline)
                    relay.send(DatagramPacket(response, response.size, packet.socketAddress))
                    row.put("response_written", true).put("response_payload_sha256", Shared.sha256(receipt))
                        .put("response_packet_bytes", response.size).put("response_written_unix_ms", System.currentTimeMillis())
                } catch (error: Throwable) {
                    row.put("failure_class", error.javaClass.simpleName).put("relay_failed_closed", true)
                    synchronized(lock) { failure = failure ?: error.javaClass.simpleName }
                    relay.close()
                }
                synchronized(lock) { check(packets.size < 4); packets.add(row.toString()) }
                if (receivedOrdinal == 4) break
            }
        } catch (error: Throwable) {
            if (!closed.get() && !relay.isClosed) synchronized(lock) { failure = error.javaClass.simpleName }
        } finally { relay.close() }
    }

    private fun reply(socket: Socket, status: Int, address: InetAddress, port: Int) {
        check(!closed.get() && SystemClock.elapsedRealtime() < until)
        socket.getOutputStream().write(byteArrayOf(5, status.toByte(), 0, 1) + address.address + byteArrayOf((port ushr 8).toByte(), port.toByte()))
        socket.getOutputStream().flush()
    }

    fun snapshot(): JSONObject = synchronized(lock) {
        JSONObject().put("run_id", run).put("port", port).put("accepted_connections", accepted)
            .put("completed_connections", controls.size).put("connections", JSONArray(controls.map(::JSONObject)))
            .put("udp_packets", JSONArray(packets.map(::JSONObject))).put("active_control_sockets", sockets.size)
            .put("active_udp_sockets", relays.size).put("server_closed", server.isClosed)
            .put("workers_terminated", !acceptor.isAlive && !watchdog.isAlive && workers.none { it.isAlive })
            .put("failure_class", failure ?: JSONObject.NULL).put("upstream_connections", 0).put("business_forwarded_bytes", 0)
            .put("maximum_lifetime_ms", 120_000).put("connection_limit", 32).put("concurrency_limit", 2)
            .put("udp_packet_limit", 4).put("received_udp_packets", receivedDatagrams)
    }

    fun settledTCP(): JSONObject {
        val deadline = SystemClock.elapsedRealtime() + 2_000
        do {
            val value = snapshot()
            if (value.getInt("active_control_sockets") == 0 && value.getInt("completed_connections") == value.getInt("accepted_connections")) return value
            SystemClock.sleep(20)
        } while (SystemClock.elapsedRealtime() < deadline)
        error("owned SOCKS control receipts did not settle")
    }

    override fun close() {
        stopSockets()
        if (acceptor.isAlive) acceptor.join(1_000)
        synchronized(lock) { workers.toList() }.forEach { if (it.isAlive) it.join(1_000) }
        if (watchdog.isAlive) watchdog.join(1_000)
        val value = snapshot()
        check(value.getBoolean("server_closed") && value.getBoolean("workers_terminated") && sockets.isEmpty() && relays.isEmpty())
        owned.remove(run, this)
    }

    companion object {
        private val owned = ConcurrentHashMap<String, OwnedScopedIdentitySocksPeer>()
        fun closeExactRun(run: String): JSONObject {
            val peer = owned[run] ?: return JSONObject().put("known", false)
            peer.close(); return peer.snapshot().put("known", true)
        }
        fun receipt(run: String, payload: ByteArray) = "OWNED_E9:$run:${Shared.sha256(payload)}".toByteArray(Charsets.US_ASCII)
        fun numericIPv4(value: String): InetAddress {
            val parts = value.split('.'); require(parts.size == 4)
            val bytes = parts.map { part -> part.toInt().also { require(it in 0..255 && it.toString() == part) }.toByte() }.toByteArray()
            return InetAddress.getByAddress(bytes)
        }
        private fun address(type: Int, byte: () -> Int): String {
            val host = when (type) {
                1 -> InetAddress.getByAddress(ByteArray(4) { byte().toByte() }).hostAddress!!
                3 -> ByteArray(byte().also { check(it in 1..253) }) { byte().toByte() }.toString(Charsets.US_ASCII)
                    .lowercase(java.util.Locale.ROOT).trimEnd('.').also { check(it.matches(Regex("[a-z0-9.-]{1,253}"))) }
                else -> error("only actual IPv4 or approved domain SOCKS authorities are supported")
            }
            return "$host:${(byte() shl 8) or byte()}"
        }
    }
}

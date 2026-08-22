package app.netpilot.android

import android.os.SystemClock
import java.io.ByteArrayOutputStream
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.Socket
import org.json.JSONObject

/** Exact owned selector REST action; neither a delay probe nor a business request. */
internal class OwnedManualSelectorControl(
    private val session: AndroidTunnelSession,
    group: String,
    private val checkFence: () -> Unit,
    private val controlled: AndroidScopedControlledOrigin? = null,
    private val readOnly: Boolean = false,
    private val absoluteDeadline: Long = Long.MAX_VALUE,
) {
    private val port = requireNotNull(session.clashPort) { "owned controller port is absent" }
    private val path = if (readOnly) "/proxies/Review" else "/proxies/ImportedManual"
    private val members = if (controlled == null && !readOnly) MEMBERS else setOf("controlled-proxy", "DIRECT")

    init {
        require(group == (if (readOnly) "Review" else "ImportedManual")) { "unexpected owned selector group" }
        require(port in 1..65535 && session.phase == AndroidTunnelSessionPhase.Active) {
            "owned controller session is not active"
        }
    }

    fun read(): JSONObject {
        val response = request("GET", null, 200)
        return try {
            JSONObject(response).also {
                check(it.getString("type") == "Selector") { "owned group is not a selector" }
                check(it.getString("now") in members) { "owned selector returned an unexpected member" }
            }
        } catch (failure: Throwable) {
            // JSON/shape errors can quote response text; keep only the class.
            throw IllegalStateException("owned selector response failed: ${failure.javaClass.simpleName}")
        }
    }

    fun select(member: String) {
        require(!readOnly) { "owned selector read-only view cannot send PUT" }
        controlled?.requireCurrent()
        require(member in members) { "unexpected owned selector member" }
        request("PUT", JSONObject().put("name", member).toString(), 204)
    }

    private fun request(method: String, body: String?, expectedStatus: Int): String {
        checkFence()
        var primary: Throwable? = null
        try {
            return exchange(method, body, expectedStatus)
        } catch (failure: Throwable) {
            // Never propagate response text, request headers, credentials, or socket exception messages.
            val safe = IllegalStateException("owned selector REST failed: ${failure.javaClass.simpleName}")
            primary = safe
            throw safe
        } finally {
            try { checkFence() } catch (fenceFailure: Throwable) {
                if (primary == null) throw fenceFailure
                primary.addSuppressed(fenceFailure)
            }
        }
    }

    private fun exchange(method: String, body: String?, expectedStatus: Int): String {
        val wallStart = System.currentTimeMillis()
        val elapsedStart = SystemClock.elapsedRealtime()
        fun remaining(): Int {
            val wall = System.currentTimeMillis() - wallStart
            val elapsed = SystemClock.elapsedRealtime() - elapsedStart
            check(wall >= 0 && elapsed >= 0 && wall < BUDGET_MS && elapsed < BUDGET_MS) {
                "owned selector request exceeded its original deadline"
            }
            val parent = absoluteDeadline - SystemClock.elapsedRealtime()
            check(parent > 0) { "owned selector original parent deadline exhausted" }
            return minOf(BUDGET_MS - maxOf(wall, elapsed), parent).toInt().coerceAtLeast(1)
        }
        Socket().use { socket ->
            val loopback = InetAddress.getByAddress(byteArrayOf(127, 0, 0, 1))
            socket.connect(InetSocketAddress(loopback, port), remaining())
            val payload = body?.toByteArray(Charsets.UTF_8) ?: byteArrayOf()
            val secret = AndroidMihomoControllerSecrets.secretFor(session.ref)
            val headers = "$method $path HTTP/1.1\r\nHost: 127.0.0.1:$port\r\n" +
                "Authorization: Bearer $secret\r\nConnection: close\r\n" +
                "Content-Type: application/json\r\nContent-Length: ${payload.size}\r\n\r\n"
            remaining()
            socket.getOutputStream().write(headers.toByteArray(Charsets.US_ASCII))
            socket.getOutputStream().write(payload)
            socket.getOutputStream().flush()
            remaining()
            val input = socket.getInputStream()
            fun byte(): Int {
                socket.soTimeout = remaining()
                return input.read().also { remaining() }
            }
            var headerBytes = 0
            fun line(): String {
                val value = StringBuilder()
                while (true) {
                    check(++headerBytes <= HEADER_LIMIT)
                    val next = byte()
                    if (next == 13) {
                        check(++headerBytes <= HEADER_LIMIT && byte() == 10)
                        return value.toString()
                    }
                    check(next in 32..126)
                    value.append(next.toChar())
                }
            }
            val status = line().split(' ', limit = 3)
            check(status.size >= 2 && status[0] == "HTTP/1.1" && status[1] == expectedStatus.toString())
            var length: Int? = null
            while (true) {
                val header = line()
                if (header.isEmpty()) break
                val colon = header.indexOf(':')
                check(colon > 0)
                val name = header.substring(0, colon)
                val value = header.substring(colon + 1).trim()
                check(!name.equals("Transfer-Encoding", true))
                if (name.equals("Content-Length", true)) {
                    check(length == null && value.matches(Regex("[0-9]+")))
                    length = value.toInt().also { check(it in 0..BODY_LIMIT) }
                }
            }
            if (expectedStatus == 204) check(length == null || length == 0)
            val response = ByteArrayOutputStream()
            while (true) {
                val next = byte()
                if (next < 0) break
                check(expectedStatus == 200 && response.size() < BODY_LIMIT)
                if (length != null) check(response.size() < length)
                response.write(next)
            }
            if (length != null) check(response.size() == length)
            remaining()
            return response.toByteArray().toString(Charsets.UTF_8)
        }
    }

    private companion object {
        val MEMBERS = setOf("OwnedPublicRejectProxy", "DIRECT")
        const val BUDGET_MS = 4_000L
        const val HEADER_LIMIT = 16 * 1024
        const val BODY_LIMIT = 32 * 1024
    }
}

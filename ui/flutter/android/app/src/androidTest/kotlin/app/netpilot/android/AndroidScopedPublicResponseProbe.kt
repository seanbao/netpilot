package app.netpilot.android

import android.os.SystemClock
import android.util.Base64
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.io.InputStream
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.Socket
import java.security.MessageDigest
import java.security.cert.X509Certificate
import java.util.Collections
import java.util.IdentityHashMap
import java.util.Locale
import java.util.UUID
import java.util.concurrent.ExecutionException
import java.util.concurrent.FutureTask
import java.util.concurrent.TimeUnit
import java.util.concurrent.TimeoutException
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference
import javax.net.ssl.SNIHostName
import javax.net.ssl.SSLContext
import javax.net.ssl.SSLSocket

/**
 * One ordinary public request, never a route selector, health producer or client retry loop.
 * A literal TCP authority is an IP-CIDR control; HTTPS identity remains the fixed public host.
 * Callbacks may capture read-only native facts only. No socket, executable custody or raw body
 * is exported. This proves client response facts, not server receipts or physical resource release.
 */
internal class AndroidScopedPublicResponseProbe(private val expectedSHA256: String? = null, private val hostname: String = HOST,
    private val controlled: AndroidScopedControlledOrigin.Endpoint? = null) {
    private val requestHost = controlled?.host ?: hostname
    private val requestPort = controlled?.port ?: PORT
    init {
        require(expectedSHA256 == null || Regex("[0-9a-f]{64}").matches(expectedSHA256))
        require(controlled != null || hostname in setOf(HOST, "www.bing.com", "cn.bing.com")) { "only fixed public isolation fixtures are allowed" }
        require(controlled == null || expectedSHA256 == null) { "dynamic controlled receipts never reuse a calibrated body digest" }
    }

    enum class Stage {
        INPUT, SOCKET_BIND, SYSTEM_DNS, TCP_CONNECT, TRANSPORT_CORRELATION, TLS_IDENTITY,
        TLS_CORRELATION, HTTP_REQUEST_WRITE, HTTP_HEADERS, HTTP_BODY, HTTP_EOF, BODY_HASH_COMPARE, COMPLETE,
    }

    data class Report(
        val requestID: String,
        val label: String,
        val connectAuthority: String,
        val literalIPControl: Boolean,
        val startedUnixMS: Long,
        val endedUnixMS: Long? = null,
        val elapsedMS: Double = 0.0,
        val absoluteBudgetMS: Long = ABSOLUTE_BUDGET_MS,
        val hostname: String = HOST,
        val port: Int = PORT,
        val path: String = PATH,
        val protocol: String = "tcp",
        val stage: Stage = Stage.INPUT,
        val applicationLocalPort: Int? = null,
        val applicationLocalIP: String? = null,
        val resolvedConnectIP: String? = null,
        // A TUN-local handshake is not remote TCP completion; this peer may be a VPN fake IP.
        val clientSocketPeerIP: String? = null,
        val socketConnectReturnedUnixMS: Long? = null,
        val socketConnectReturnedElapsedMS: Double? = null,
        val tlsIdentityVerified: Boolean = false,
        val tlsVerifiedUnixMS: Long? = null,
        val tlsLeafSHA256: String? = null,
        val tlsTrust: String = "platform_default_trust_store_and_https_hostname_with_explicit_sni",
        val httpRequestWriteStarted: Boolean = false,
        val httpRequestSent: Boolean = false,
        val httpStatus: Int? = null,
        val headerBytes: Int = 0,
        val contentLength: Int? = null,
        val observedBodyBytes: Int = 0,
        val observedBodySHA256: String? = null,
        val firstBodyByteElapsedMS: Double? = null,
        val lastBodyProgressElapsedMS: Double? = null,
        val extraBodyByteObserved: Boolean = false,
        val responseEOF: Boolean = false,
        val completeResponse: Boolean = false,
        val expectedBodySHA256: String? = null,
        val expectedBodyMatches: Boolean? = null,
        val controlledFixtureSHA256: String? = null,
        val controlledManifestSHA256: String? = null,
        val controlledResponseBodyBase64: String? = null,
        val controlledReceiptVerified: Boolean? = null,
        val controlledExpectedEgress: String? = null,
        val success: Boolean = false,
        val failureStage: Stage? = null,
        val failureCode: String? = null,
        val failureTypes: List<String> = emptyList(),
        // Worker facets refer to workerRequestID, which may be a previous timed-out request.
        val workerRequestID: String? = null,
        val workerStarted: Boolean = false,
        val workerTerminated: Boolean? = null,
        val workerBusy: Boolean = false,
        val plainSocketClosed: Boolean? = null,
        val tlsSocketClosed: Boolean? = null,
        val socketCloseFailureTypes: List<String> = emptyList(),
    )

    data class WorkerStatus(val requestID: String?, val started: Boolean, val terminated: Boolean?, val busy: Boolean)

    /** Read-only actual thread status, including a previous request's uninterruptible DNS/callback. */
    fun workerStatus(): WorkerStatus = status(activeWorker.get())

    fun request(
        label: String,
        literalIPv4: String? = null,
        onSocketConnectReturned: ((Report) -> Unit)? = null,
        onTLSVerified: ((Report) -> Unit)? = null,
    ): Report = request(label, Long.MAX_VALUE, literalIPv4, onSocketConnectReturned, onTLSVerified)

    fun request(
        label: String,
        absoluteDeadline: Long,
        literalIPv4: String? = null,
        onSocketConnectReturned: ((Report) -> Unit)? = null,
        onTLSVerified: ((Report) -> Unit)? = null,
    ): Report {
        val start = SystemClock.elapsedRealtimeNanos()
        val requestID = "${if (controlled == null) "public" else "req"}-${UUID.randomUUID().toString().replace("-", "")}"
        val requestPath = if (controlled == null) PATH else "/v1/receipt/$requestID"
        val attempt = Attempt(Report(
            requestID = requestID,
            label = label.takeIf { Regex("[A-Za-z0-9_-]{1,64}").matches(it) } ?: "invalid_label",
            connectAuthority = if (literalIPv4 == null) requestHost else "ipv4_control_unvalidated", literalIPControl = literalIPv4 != null, hostname = requestHost,
            port = requestPort, path = requestPath, controlledFixtureSHA256 = controlled?.origin?.fixtureSHA256,
            controlledManifestSHA256 = controlled?.origin?.peer?.manifestSHA256, controlledExpectedEgress = controlled?.expectedEgress,
            tlsTrust = if (controlled == null) "platform_default_trust_store_and_https_hostname_with_explicit_sni" else "exact_run_fixture_CA_leaf_pin_and_https_hostname_with_explicit_sni",
            startedUnixMS = System.currentTimeMillis(), expectedBodySHA256 = expectedSHA256,
        ), start, absoluteDeadline)
        val address = try {
            controlled?.origin?.requireCurrent()
            require(SystemClock.elapsedRealtime() < absoluteDeadline) { "parent request deadline exhausted" }
            require(Regex("[A-Za-z0-9_-]{1,64}").matches(label))
            literalIPv4?.let(::publicIPv4).also {
                attempt.update { report -> report.copy(connectAuthority = it?.hostAddress ?: requestHost) }
            }
        } catch (error: Throwable) {
            return attempt.failed(error, "input_rejected").copy(workerTerminated = null)
        }
        val task = FutureTask { execute(attempt, address, onSocketConnectReturned, onTLSVerified) }
        val worker = Worker(attempt.read().requestID, task, Thread(task, "netpilot-public-response").apply { isDaemon = true })
        while (true) {
            val previous = activeWorker.get()
            if (previous != null && status(previous).busy) {
                return withWorker(attempt.failed(Rejected("worker_busy")), status(previous))
            }
            if (activeWorker.compareAndSet(previous, worker)) break
        }
        try {
            worker.thread.start()
            worker.started.set(true)
        } catch (error: Throwable) {
            activeWorker.compareAndSet(worker, null)
            return attempt.failed(error, "worker_start_failed")
        }
        val result = try {
            task.get(attempt.remainingNanos(), TimeUnit.NANOSECONDS)
        } catch (error: Throwable) {
            val cause = if (error is ExecutionException) error.cause ?: error else error
            val deadline = error is TimeoutException || cause is DeadlineExceeded
            attempt.cancelled.set(true)
            task.cancel(true)
            // Do not wait here for a TLS close_notify or a DNS/callback worker to finish.
            // Closing the underlying transport prevents any subsequent handshake/GET.
            attempt.closeTransport()
            if (error is InterruptedException) Thread.currentThread().interrupt()
            attempt.failed(cause, if (deadline) "absolute_deadline" else if (error is InterruptedException) "caller_interrupted" else "worker_failed")
        }
        // A completed Future is not proof that its thread terminated. Wait only inside the
        // original request budget; on timeout retain false/unknown and expose workerStatus().
        if (worker.thread.isAlive && !Thread.currentThread().isInterrupted) {
            val remaining = attempt.deadlineNanos - SystemClock.elapsedRealtimeNanos()
            if (remaining > 0) try {
                worker.thread.join(remaining / 1_000_000, (remaining % 1_000_000).toInt())
            } catch (_: InterruptedException) { Thread.currentThread().interrupt() }
        }
        return withWorker(result.copy(
            plainSocketClosed = attempt.plain.get()?.isClosed,
            tlsSocketClosed = attempt.tls.get()?.isClosed,
            socketCloseFailureTypes = attempt.read().socketCloseFailureTypes,
        ), status(worker))
    }

    private fun execute(attempt: Attempt, literal: InetAddress?, onTransport: ((Report) -> Unit)?, onTLS: ((Report) -> Unit)?): Report {
        var bodyDigest: MessageDigest? = null
        try {
            attempt.stage(Stage.SOCKET_BIND)
            val plain = Socket().also { attempt.plain.set(it) }
            attempt.remainingNanos()
            plain.bind(InetSocketAddress(0))
            attempt.update { it.copy(applicationLocalPort = plain.localPort, applicationLocalIP = plain.localAddress.hostAddress) }
            attempt.stage(Stage.SYSTEM_DNS)
            val destination = literal ?: InetAddress.getByName(requestHost)
            // System DNS may ignore interruption. Its late return MUST NOT start a connection.
            attempt.remainingNanos()
            attempt.update { it.copy(resolvedConnectIP = destination.hostAddress) }
            attempt.stage(Stage.TCP_CONNECT)
            controlled?.origin?.requireCurrent()
            plain.connect(InetSocketAddress(destination, requestPort), attempt.remainingMS())
            attempt.remainingNanos()
            attempt.update { it.copy(applicationLocalIP = plain.localAddress.hostAddress,
                clientSocketPeerIP = plain.inetAddress.hostAddress, socketConnectReturnedUnixMS = System.currentTimeMillis(),
                socketConnectReturnedElapsedMS = attempt.elapsedMS()) }
            if (onTransport != null) {
                attempt.stage(Stage.TRANSPORT_CORRELATION); onTransport(attempt.read()); attempt.remainingNanos()
            }
            attempt.stage(Stage.TLS_IDENTITY)
            val tls = ((controlled?.origin?.peer?.tls ?: SSLContext.getDefault()).socketFactory.createSocket(plain, requestHost, requestPort, true) as SSLSocket)
                .also { attempt.tls.set(it) }
            attempt.remainingNanos()
            tls.soTimeout = attempt.remainingMS()
            tls.sslParameters = tls.sslParameters.apply {
                endpointIdentificationAlgorithm = "HTTPS"
                serverNames = listOf(SNIHostName(requestHost))
            }
            attempt.remainingNanos()
            tls.startHandshake()
            attempt.remainingNanos()
            val leaf = tls.session.peerCertificates.first() as X509Certificate
            controlled?.let { check(sha256(leaf.encoded) == it.origin.peer.leafSHA256) { "controlled TLS leaf differs" } }
            attempt.update { it.copy(tlsIdentityVerified = true, tlsVerifiedUnixMS = System.currentTimeMillis(), tlsLeafSHA256 = sha256(leaf.encoded)) }
            if (onTLS != null) {
                attempt.stage(Stage.TLS_CORRELATION); onTLS(attempt.read()); attempt.remainingNanos()
            }
            attempt.stage(Stage.HTTP_REQUEST_WRITE)
            attempt.update { it.copy(httpRequestWriteStarted = true) }
            attempt.remainingNanos()
            controlled?.origin?.requireCurrent()
            val authority = controlled?.authority ?: requestHost
            tls.outputStream.write("GET ${attempt.read().path} HTTP/1.1\r\nHost: $authority\r\nConnection: close\r\nAccept-Encoding: identity\r\nCache-Control: no-cache\r\n\r\n".toByteArray(Charsets.US_ASCII))
            attempt.remainingNanos()
            tls.outputStream.flush()
            attempt.remainingNanos()
            attempt.update { it.copy(httpRequestSent = true) }
            val input = tls.inputStream.buffered(4096)
            attempt.stage(Stage.HTTP_HEADERS)
            val statusLine = headerLine(input, tls, attempt)
            val statusMatch = Regex("HTTP/1\\.[01] ([0-9]{3})(?: [ -~]*)?").matchEntire(statusLine)
                ?: throw Rejected("http_status_line")
            val statusCode = statusMatch.groupValues[1].toInt()
            attempt.update { it.copy(httpStatus = statusCode) }
            if (statusCode != 200) throw Rejected("http_non_200")
            val headers = linkedMapOf<String, String>()
            while (true) {
                val line = headerLine(input, tls, attempt)
                if (line.isEmpty()) break
                val colon = line.indexOf(':')
                if (colon <= 0) throw Rejected("http_header_syntax")
                val name = line.substring(0, colon).lowercase(Locale.ROOT)
                if (!name.all { it in 'a'..'z' || it in '0'..'9' || it.code in HEADER_TOKEN_PUNCTUATION }) throw Rejected("http_header_name")
                if (headers.containsKey(name)) throw Rejected("http_duplicate_header")
                headers[name] = line.substring(colon + 1).trim(' ')
            }
            if (headers.containsKey("transfer-encoding")) throw Rejected("http_transfer_encoding")
            if (headers["content-encoding"]?.lowercase(Locale.ROOT).let { it != null && it != "identity" }) throw Rejected("http_content_encoding")
            val lengthText = headers["content-length"] ?: throw Rejected("http_missing_content_length")
            if (!Regex("[0-9]{1,6}").matches(lengthText)) throw Rejected("http_content_length_syntax")
            val length = lengthText.toInt()
            if (length !in 1..MAX_BODY_BYTES) throw Rejected("http_body_bound")
            attempt.update { it.copy(contentLength = length) }
            attempt.stage(Stage.HTTP_BODY)
            val digest = MessageDigest.getInstance("SHA-256").also { bodyDigest = it }
            val buffer = ByteArray(4096)
            val controlledBody = if (controlled == null) null else ByteArrayOutputStream(length)
            var count = 0
            while (count < length) {
                tls.soTimeout = attempt.remainingMS()
                val read = input.read(buffer, 0, minOf(buffer.size, length - count))
                if (read < 0) throw Rejected("http_truncated_body")
                if (read == 0) throw Rejected("http_zero_body_progress")
                digest.update(buffer, 0, read)
                controlledBody?.write(buffer, 0, read)
                count += read
                val elapsed = attempt.elapsedMS()
                attempt.update { it.copy(observedBodyBytes = count,
                    firstBodyByteElapsedMS = it.firstBodyByteElapsedMS ?: elapsed, lastBodyProgressElapsedMS = elapsed) }
            }
            val observedSHA = hex(digest.digest())
            bodyDigest = null
            attempt.update { it.copy(observedBodySHA256 = observedSHA) }
            attempt.stage(Stage.HTTP_EOF)
            tls.soTimeout = attempt.remainingMS()
            if (input.read() != -1) {
                attempt.update { it.copy(extraBodyByteObserved = true) }
                throw Rejected("http_extra_body")
            }
            attempt.remainingNanos()
            attempt.update { it.copy(responseEOF = true, completeResponse = true) }
            attempt.stage(Stage.BODY_HASH_COMPARE)
            controlled?.let { endpoint ->
                val raw = checkNotNull(controlledBody).toByteArray()
                // Raw synthetic response is retained even if its identity fails; never compare it to the previous request's digest.
                attempt.update { it.copy(controlledResponseBodyBase64 = Base64.encodeToString(raw, Base64.NO_WRAP), controlledReceiptVerified = false) }
                check(headers["content-type"]?.startsWith("application/json") == true)
                endpoint.verify(raw, attempt.read().requestID)
                attempt.remainingNanos()
                attempt.update { it.copy(controlledReceiptVerified = true) }
            }
            if (expectedSHA256 != null) {
                attempt.update { it.copy(expectedBodyMatches = observedSHA == expectedSHA256) }
                if (observedSHA != expectedSHA256) throw Rejected("calibrated_body_hash_changed")
            }
            attempt.stage(Stage.COMPLETE)
            attempt.update { it.copy(success = true, endedUnixMS = System.currentTimeMillis(), elapsedMS = attempt.elapsedMS()) }
        } catch (error: Throwable) {
            bodyDigest?.let { digest -> attempt.update { it.copy(observedBodySHA256 = hex(digest.digest())) } }
            attempt.failed(error, if (attempt.cancelled.get() || error is DeadlineExceeded) "absolute_deadline" else null)
        } finally {
            attempt.closeSockets()
        }
        return attempt.read()
    }

    private fun headerLine(input: InputStream, tls: SSLSocket, attempt: Attempt): String {
        val line = StringBuilder()
        fun byte(): Int {
            val previousCount = attempt.read().headerBytes
            if (previousCount >= MAX_HEADER_BYTES) throw Rejected("http_header_bound")
            tls.soTimeout = attempt.remainingMS()
            val value = input.read()
            if (value < 0) throw Rejected("http_truncated_headers")
            attempt.update { it.copy(headerBytes = previousCount + 1) }
            return value
        }
        while (true) {
            val value = byte()
            if (value == 13) {
                if (byte() != 10) throw Rejected("http_header_crlf")
                return line.toString()
            }
            if (value !in 32..126) throw Rejected("http_header_character")
            line.append(value.toChar())
        }
    }

    private class Attempt(initial: Report, val startNanos: Long, absoluteDeadline: Long) {
        val deadlineNanos = minOf(startNanos + ABSOLUTE_BUDGET_MS * 1_000_000,
            if (absoluteDeadline == Long.MAX_VALUE) Long.MAX_VALUE else absoluteDeadline.coerceIn(0, Long.MAX_VALUE / 1_000_000) * 1_000_000)
        val cancelled = AtomicBoolean(false)
        val plain = AtomicReference<Socket?>()
        val tls = AtomicReference<SSLSocket?>()
        private val report = AtomicReference(initial)
        fun read(): Report = report.get()
        fun update(change: (Report) -> Report) { report.updateAndGet(change) }
        fun elapsedMS() = (SystemClock.elapsedRealtimeNanos() - startNanos) / 1_000_000.0
        fun remainingNanos(): Long {
            val value = deadlineNanos - SystemClock.elapsedRealtimeNanos()
            if (cancelled.get() || Thread.currentThread().isInterrupted || value <= 0) throw DeadlineExceeded()
            return value
        }
        fun remainingMS(): Int = ((remainingNanos() + 999_999) / 1_000_000).toInt()
        fun stage(value: Stage) { remainingNanos(); update { it.copy(stage = value) } }
        fun failed(error: Throwable, code: String? = null): Report {
            update { it.copy(success = false, failureStage = it.stage,
                failureCode = code ?: (error as? Rejected)?.code ?: "request_failure", failureTypes = types(error),
                endedUnixMS = System.currentTimeMillis(), elapsedMS = elapsedMS()) }
            return read()
        }
        private fun close(socket: Socket?) {
            if (socket == null || socket.isClosed) return
            try { socket.close() } catch (error: Throwable) {
                update { it.copy(socketCloseFailureTypes = (it.socketCloseFailureTypes + types(error)).distinct().take(8)) }
            }
        }
        fun closeTransport() {
            close(plain.get())
            update { it.copy(plainSocketClosed = plain.get()?.isClosed) }
        }
        fun closeSockets() {
            // The potentially blocking TLS wrapper cleanup remains owned by the tracked worker.
            closeTransport()
            close(tls.get())
            update { it.copy(plainSocketClosed = plain.get()?.isClosed, tlsSocketClosed = tls.get()?.isClosed) }
        }
    }

    private class Rejected(val code: String) : IOException(code)
    private class DeadlineExceeded : IOException("absolute request deadline")
    private class Worker(val requestID: String, val task: FutureTask<Report>, val thread: Thread) {
        val started = AtomicBoolean(false)
    }

    private fun withWorker(report: Report, status: WorkerStatus) = report.copy(workerRequestID = status.requestID,
        workerStarted = status.started, workerTerminated = status.terminated, workerBusy = status.busy)

    internal companion object {
        const val HOST = "www.baidu.com"
        const val PORT = 443
        const val PATH = "/favicon.ico"
        const val ABSOLUTE_BUDGET_MS = 25_000L
        const val MAX_HEADER_BYTES = 16 * 1024
        const val MAX_BODY_BYTES = 128 * 1024
        private val activeWorker = AtomicReference<Worker?>()
        val HEADER_TOKEN_PUNCTUATION = setOf(33, 35, 36, 37, 38, 39, 42, 43, 45, 46, 94, 95, 96, 124, 126)
        val REQUEST_BYTES = "GET $PATH HTTP/1.1\r\nHost: $HOST\r\nConnection: close\r\nAccept-Encoding: identity\r\nCache-Control: no-cache\r\n\r\n"
            .toByteArray(Charsets.US_ASCII)

        private fun status(worker: Worker?): WorkerStatus {
            if (worker == null) return WorkerStatus(null, false, null, false)
            val started = worker.started.get()
            val terminated = if (started) worker.task.isDone && !worker.thread.isAlive else null
            return WorkerStatus(worker.requestID, started, terminated, terminated != true)
        }
        fun publicIPv4(value: String): InetAddress {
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
        fun types(error: Throwable): List<String> {
            val seen = Collections.newSetFromMap(IdentityHashMap<Throwable, Boolean>())
            val result = mutableListOf<String>()
            var current: Throwable? = error
            while (current != null && result.size < 8 && seen.add(current)) {
                result.add(current.javaClass.simpleName.take(128))
                current = current.cause
            }
            return Collections.unmodifiableList(result)
        }
        fun hex(bytes: ByteArray): String = bytes.joinToString("") { "%02x".format(it.toInt() and 255) }
        fun sha256(bytes: ByteArray): String = hex(MessageDigest.getInstance("SHA-256").digest(bytes))
    }
}

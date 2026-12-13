package app.netpilot.android

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.RouteInfo
import android.os.Build
import app.netpilot.contract.v1.FetchProfileSubscriptionRequest
import app.netpilot.contract.v1.FetchProfileSubscriptionResponse
import java.io.DataInputStream
import java.io.File
import java.io.FileOutputStream
import java.io.InputStream
import java.io.PushbackInputStream
import java.net.InetAddress
import java.net.Proxy
import java.net.ProtocolException
import java.net.Socket
import java.net.URI
import java.net.UnknownHostException
import java.security.MessageDigest
import java.util.Collections
import java.util.concurrent.ArrayBlockingQueue
import java.util.concurrent.Semaphore
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference
import java.util.zip.CRC32
import java.util.zip.CheckedInputStream
import java.util.zip.Inflater
import java.util.zip.InflaterInputStream
import javax.net.SocketFactory
import javax.net.ssl.SSLSocket
import javax.net.ssl.SSLSocketFactory
import okhttp3.ConnectionPool
import okhttp3.Dns
import okhttp3.OkHttpClient
import okhttp3.Protocol
import okhttp3.Request
import okhttp3.Response

internal interface AndroidSubscriptionNetwork {
    fun resolve(host: String): List<InetAddress>
    fun isOnLink(address: InetAddress): Boolean = false
    fun execute(request: Request, checkedAddresses: List<InetAddress>, timeoutMs: Int): Response
}

/**
 * One bounded manual download. DNS and sockets use one physical Network;
 * the VPN process binding and own-UID TUN capture invariant are unchanged.
 */
internal class AndroidProfileSubscriptionFetcher(
    private val privateDirectory: File,
    private val network: () -> AndroidSubscriptionNetwork,
    private val uploader: AndroidProfileContentUploader,
    private val monotonicMs: () -> Long = { System.nanoTime() / 1_000_000L },
    private val deadlineMs: Long = TOTAL_DEADLINE_MS,
    private val lanNetwork: (() -> AndroidSubscriptionNetwork)? = null,
    private val versionName: String = DEFAULT_VERSION,
) : AutoCloseable {
    private val worker = ThreadPoolExecutor(
        1, 1, 0L, TimeUnit.MILLISECONDS, ArrayBlockingQueue(1),
        { work -> Thread(work, "netpilot-subscription-download").apply { isDaemon = true } },
        ThreadPoolExecutor.AbortPolicy(),
    )
    private val admission = Semaphore(1)

    fun fetch(
        request: FetchProfileSubscriptionRequest,
        quotaSession: AndroidSubscriptionQuotaSession? = null,
    ): FetchProfileSubscriptionResponse {
        val trustedLan = request.trustedLanHttps
        val original = subscriptionUri(request.url, trustedLan)
        require(subscriptionSHA256(request.url.toByteArray(Charsets.UTF_8)) == request.expectedUrlSha256) {
            "subscription URL owner changed"
        }
        check(admission.tryAcquire()) { "a subscription download is already in progress" }
        val cancelled = AtomicBoolean(false)
        val delivery = SubscriptionLeaseDelivery()
        val phase = AtomicReference(AndroidSubscriptionDownloadPhase.PHYSICAL_NETWORK)
        val deadline = monotonicMs() + deadlineMs
        val future = try {
            worker.submit<Pair<FetchProfileSubscriptionResponse, AndroidSubscriptionQuota?>> {
                download(original, request.expectedUrlSha256, trustedLan, deadline, cancelled, delivery, phase, quotaSession != null)
            }
        } catch (_: Exception) {
            admission.release()
            throw IllegalStateException("a subscription download is already in progress")
        }
        try {
            val (response, quota) = future.get(deadlineMs, TimeUnit.MILLISECONDS)
            delivery.claim()
            quotaSession?.stage(response, quota)
            return response
        } catch (failure: Exception) {
            val safeFailure = AndroidSubscriptionDownloadException.from(phase.get(), failure)
            cancelled.set(true)
            future.cancel(true)
            delivery.cancel()?.let { orphan ->
                // Exactly one completed lease can occupy the cleanup slot.
                // A stuck OS/Core call consumes the single worker; additional
                // downloads are rejected once this bounded slot is occupied.
                runCatching { worker.execute { runCatching { uploader.release(orphan) } } }
            }
            // Never attach HTTP, DNS, TLS or parser exceptions: their
            // messages can contain the credentials-bearing request URL.
            throw safeFailure
        } finally { admission.release() }
    }

    private fun download(original: URI, sourceHash: String, trustedLan: Boolean, deadline: Long, cancelled: AtomicBoolean, delivery: SubscriptionLeaseDelivery, phase: AtomicReference<AndroidSubscriptionDownloadPhase>, captureQuota: Boolean): Pair<FetchProfileSubscriptionResponse, AndroidSubscriptionQuota?> {
        fun remaining(): Int {
            val remaining = deadline - monotonicMs()
            check(!cancelled.get() && !Thread.currentThread().isInterrupted && remaining > 0) { "subscription deadline elapsed" }
            return remaining.coerceAtMost(Int.MAX_VALUE.toLong()).toInt()
        }
        remaining()
        val underlay = if (trustedLan) checkNotNull(lanNetwork) { "trusted LAN is unavailable" }.invoke() else network()
        var target = original
        var uploaded: AndroidPickedProfileFileActivityResult? = null
        var published = false
        var staged: AndroidStagedProfileFileActivityResult? = null
        var temporary: File? = null
        try {
            for (redirects in 0..MAX_REDIRECTS) {
                remaining()
                phase.set(AndroidSubscriptionDownloadPhase.URL_POLICY)
                subscriptionUri(target.toString(), trustedLan)
                phase.set(AndroidSubscriptionDownloadPhase.DNS)
                val addresses = underlay.resolve(target.host.removeSurrounding("[", "]"))
                phase.set(AndroidSubscriptionDownloadPhase.ADDRESS_POLICY)
                check(addresses.isNotEmpty() && addresses.all { address ->
                    if (trustedLan) isPrivateSubscriptionAddress(address) && underlay.isOnLink(address)
                    else isPublicSubscriptionAddress(address)
                }) { "subscription destination is outside the approved network" }
                remaining()
                // Keep the URL hostname authoritative for both HTTP and TLS.
                // The transport receives only this hop's checked DNS answers;
                // it cannot resolve the hostname again or follow a redirect.
                val request = Request.Builder().url(target.toURL())
                    .header("Accept", "text/yaml, text/plain, application/octet-stream")
                    .header("User-Agent", "NetPilot/$versionName mihomo")
                    .header("Accept-Encoding", "gzip, identity")
                    .header("Cache-Control", "no-cache")
                    .build()
                phase.set(AndroidSubscriptionDownloadPhase.HTTP_TRANSPORT)
                val response = underlay.execute(request, addresses, remaining())
                try {
                    phase.set(AndroidSubscriptionDownloadPhase.RESPONSE_HEADERS)
                    val status = response.code
                    remaining()
                    if (status in REDIRECT_CODES) {
                        check(!trustedLan) { "LAN subscription servers must return the configuration directly" }
                        check(redirects < MAX_REDIRECTS) { "subscription redirect limit reached" }
                        val location = response.headers.values("Location").singleOrNull()
                        check(!location.isNullOrBlank() && location.length <= MAX_URL_BYTES) { "subscription redirect is invalid" }
                        phase.set(AndroidSubscriptionDownloadPhase.URL_POLICY)
                        // URI.resolve("?token=...") drops the last path component on the JVM.
                        // Preserve the exact escaped path while replacing only the query.
                        val next = if (location.startsWith('?')) target.toString().substringBefore('?') + location
                            else target.resolve(location).toString()
                        target = publicSubscriptionUri(next)
                        continue
                    }
                    AndroidSubscriptionHttpFailure.forStatus(status)?.let { throw it }
                    check(status == 200) { "subscription server did not return a configuration" }
                    val body = checkNotNull(response.body) { "subscription response has no body" }
                    val declared = body.contentLength()
                    val encodings = response.headers.values("Content-Encoding")
                    val gzip = encodings.singleOrNull()?.equals("gzip", ignoreCase = true) == true
                    check(encodings.isEmpty() || gzip || encodings.singleOrNull()?.equals("identity", ignoreCase = true) == true) {
                        "subscription transfer encoding is unsupported"
                    }
                    check(declared != 0L && (gzip || declared <= MAX_CONTENT_BYTES)) { "subscription response exceeds its byte limit" }
                    phase.set(AndroidSubscriptionDownloadPhase.PRIVATE_STORAGE)
                    // Context.filesDir can use Android's /data/user/0 alias. Resolve that
                    // trusted private directory before creating the file, as OP211 does;
                    // the shared staged-file model still requires an exact canonical path.
                    val stagingDirectory = privateDirectory.canonicalFile
                    check(stagingDirectory.isDirectory || stagingDirectory.mkdirs()) { "subscription private directory is unavailable" }
                    temporary = File.createTempFile("subscription-", ".yaml", stagingDirectory)
                    val file = requireNotNull(temporary)
                    check(file.setReadable(false, false) && file.setWritable(false, false))
                    check(file.setReadable(true, true) && file.setWritable(true, true))
                    val digest = MessageDigest.getInstance("SHA-256")
                    var received = 0L
                    val buffer = ByteArray(16 * 1024)
                    try {
                        phase.set(AndroidSubscriptionDownloadPhase.READ_BODY)
                        FileOutputStream(file).use { output ->
                            fun copyBody(input: InputStream) {
                                while (true) {
                                    remaining()
                                    val limit = minOf(buffer.size.toLong(), MAX_CONTENT_BYTES + 1 - received).toInt()
                                    val count = input.read(buffer, 0, limit)
                                    remaining()
                                    if (count < 0) break
                                    if (count == 0) continue
                                    received += count
                                    check(received <= MAX_CONTENT_BYTES) { "subscription body exceeds its byte limit" }
                                    output.write(buffer, 0, count)
                                    digest.update(buffer, 0, count)
                                }
                            }
                            if (gzip) readSubscriptionGzipMembers(body.byteStream(), { remaining() }, ::copyBody)
                            else copyBody(body.byteStream())
                            phase.set(AndroidSubscriptionDownloadPhase.PRIVATE_STORAGE)
                            output.fd.sync()
                        }
                    } finally { buffer.fill(0) }
                    phase.set(AndroidSubscriptionDownloadPhase.BODY_VALIDATION)
                    check(received > 0 && (gzip || declared < 0 || declared == received)) { "subscription response is incomplete" }
                    staged = AndroidStagedProfileFileActivityResult("subscription.yaml", file, received, "sha256:" + digest.digest().joinToString("") { "%02x".format(it) })
                    remaining()
                    phase.set(AndroidSubscriptionDownloadPhase.CORE_UPLOAD)
                    uploaded = uploader.upload(requireNotNull(staged))
                    phase.set(AndroidSubscriptionDownloadPhase.LEASE_DELIVERY)
                    if (!delivery.install(requireNotNull(uploaded))) {
                        uploader.release(requireNotNull(uploaded))
                        uploaded = null
                        error("subscription delivery was cancelled")
                    }
                    remaining()
                    val result = FetchProfileSubscriptionResponse.newBuilder()
                        .setLease(requireNotNull(uploaded).contentLease).setSourceUrlSha256(sourceHash).build()
                    val quota = if (captureQuota) AndroidSubscriptionQuota.parse(
                        response.headers.values("Subscription-Userinfo").singleOrNull(), System.currentTimeMillis(),
                    ) else null
                    published = true
                    return result to quota
                } finally { response.close() }
            }
            error("subscription redirect limit reached")
        } finally {
            staged?.close()
            temporary?.delete()
            if (!published) delivery.cancel()?.let { runCatching { uploader.release(it) } }
        }
    }

    override fun close() { worker.shutdownNow() }

    companion object {
        private const val DEFAULT_VERSION = "0.1.1"
        const val MAX_CONTENT_BYTES = 1L * 1024 * 1024
        const val TOTAL_DEADLINE_MS = 20_000L
        const val MAX_REDIRECTS = 3
        const val MAX_URL_BYTES = 4096
        private val REDIRECT_CODES = setOf(301, 302, 303, 307, 308)

        fun production(context: Context, uploader: AndroidProfileContentUploader): AndroidProfileSubscriptionFetcher {
            val application = context.applicationContext
            val connectivity = application.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
            @Suppress("DEPRECATION")
            val version = runCatching { application.packageManager.getPackageInfo(application.packageName, 0).versionName }
                .getOrNull()?.takeIf { it.isNotBlank() } ?: DEFAULT_VERSION
            return AndroidProfileSubscriptionFetcher(File(application.filesDir, "subscription-staging"),
                { physicalSubscriptionNetwork(connectivity, false) }, uploader,
                lanNetwork = { physicalSubscriptionNetwork(connectivity, true) },
                versionName = version)
        }
    }
}

// Return any inflater read-ahead to the shared body before reading each trailer.
private fun readSubscriptionGzipMembers(
    source: InputStream, checkDeadline: () -> Unit, consume: (InputStream) -> Unit,
) {
    val bufferSize = 8192
    val pushback = PushbackInputStream(source, bufferSize)
    val input = DataInputStream(pushback)
    var first = input.readUnsignedByte()
    do {
        val crc = CRC32()
        crc.update(first)
        var headerBytes = 0
        fun headerByte(): Int {
            if (headerBytes++ % 8192 == 0) checkDeadline()
            return input.readUnsignedByte().also(crc::update)
        }
        check(first == 0x1f && headerByte() == 0x8b && headerByte() == 8) { "invalid gzip member" }
        val flags = headerByte()
        check(flags and 0xe0 == 0) { "reserved gzip flags" }
        repeat(6) { headerByte() } // MTIME, XFL, OS
        if (flags and 4 != 0) { // FEXTRA
            val length = headerByte() or (headerByte() shl 8)
            repeat(length) { headerByte() }
        }
        for (flag in listOf(8, 16)) { // FNAME, FCOMMENT
            if (flags and flag != 0) while (headerByte() != 0) { /* NUL terminator */ }
        }
        if (flags and 2 != 0) check(java.lang.Short.reverseBytes(input.readShort()) == crc.value.toShort()) { "invalid gzip header CRC" }
        crc.reset()
        val inflater = Inflater(true)
        try {
            val payload = object : InflaterInputStream(pushback, inflater, bufferSize) {
                fun returnReadAhead() {
                    val count = inflater.remaining
                    pushback.unread(buf, len - count, count)
                }
            }
            consume(CheckedInputStream(payload, crc))
            payload.returnReadAhead()
            check(inflater.finished() && Integer.reverseBytes(input.readInt()) == crc.value.toInt() &&
                Integer.reverseBytes(input.readInt()) == inflater.bytesWritten.toInt()) { "invalid gzip trailer" }
        } finally { inflater.end() }
        first = input.read()
    } while (first >= 0)
}

private class SubscriptionLeaseDelivery {
    private var cancelled = false
    private var lease: AndroidPickedProfileFileActivityResult? = null
    @Synchronized fun install(value: AndroidPickedProfileFileActivityResult): Boolean {
        if (cancelled) return false
        lease = value
        return true
    }
    @Synchronized fun claim() { check(!cancelled && lease != null); lease = null }
    @Synchronized fun cancel(): AndroidPickedProfileFileActivityResult? {
        cancelled = true
        val orphan = lease
        lease = null
        return orphan
    }
}

internal fun publicSubscriptionUri(raw: String): URI = subscriptionUri(raw, false)

internal fun subscriptionUri(raw: String, trustedLan: Boolean): URI {
    require(raw.isNotEmpty() && raw.toByteArray(Charsets.UTF_8).size <= AndroidProfileSubscriptionFetcher.MAX_URL_BYTES &&
        raw == raw.trim() && raw.none(Char::isISOControl)) { "subscription URL is invalid" }
    val uri = try { URI(raw) } catch (_: Exception) { throw IllegalArgumentException("subscription URL is invalid") }
    val host = uri.host?.lowercase() ?: ""
    require(uri.scheme.equals("https", ignoreCase = true) && host.isNotEmpty() && uri.rawUserInfo == null && uri.rawFragment == null &&
        !uri.isOpaque && !uri.rawAuthority.endsWith(':') && (uri.port == -1 || uri.port == 443)) {
        "subscription requires an HTTPS URL without user info, fragment, or custom port"
    }
    val name = host.removeSuffix(".")
    if (trustedLan) {
        require('%' !in host && name != "localhost" && !name.endsWith(".localhost") && name !in METADATA_HOSTS) {
            "subscription requires a private LAN HTTPS host"
        }
        if (':' in host || host.all { it in '0'..'9' || it == '.' }) {
            val address = if (':' in host || canonicalIPv4.matches(host)) runCatching { InetAddress.getByName(host) }.getOrNull() else null
            require(address != null && (':' !in host || address.address.size == 16) && isPrivateSubscriptionAddress(address)) {
                "subscription requires a private LAN HTTPS host"
            }
        }
    } else {
        require(name.contains('.') && name != "localhost" && !name.endsWith(".localhost") && !name.endsWith(".local")) {
            "subscription requires a public HTTPS host"
        }
    }
    return uri
}

private val canonicalIPv4 = Regex("(?:0|[1-9][0-9]{0,2})(?:\\.(?:0|[1-9][0-9]{0,2})){3}")
private val METADATA_HOSTS = setOf("metadata", "instance-data", "metadata.google.internal", "metadata.azure.internal")
// Reserved AWS and Google Cloud /32 metadata ranges, expressed as IP literals.
private val metadataIPv6Prefixes = listOf("fd00:ec2::", "fd20:ce::")
    .map { InetAddress.getByName(it).address.copyOf(4) }

internal fun isPrivateSubscriptionAddress(address: InetAddress): Boolean {
    val bytes = address.address
    if (bytes.size == 4) return address.isSiteLocalAddress
    if (bytes.size != 16 || (bytes[0].toInt() and 0xfe) != 0xfc) return false
    return metadataIPv6Prefixes.none { prefix -> prefix.indices.all { bytes[it] == prefix[it] } }
}

internal data class AndroidSubscriptionNetworkCandidate(val handle: Long, val validatedInternet: Boolean)

internal fun selectSubscriptionNetwork(
    candidates: List<AndroidSubscriptionNetworkCandidate>, underlay: Long?, active: Long?, trustedLan: Boolean,
): Long? {
    val preferred = if (trustedLan) candidates else candidates.filter { it.validatedInternet }.ifEmpty { candidates }
    return preferred.firstOrNull { it.handle == underlay }?.handle
        ?: preferred.firstOrNull { it.handle == active }?.handle
        ?: (if (trustedLan) preferred.singleOrNull() else preferred.firstOrNull())?.handle
}

private fun physicalSubscriptionNetwork(connectivity: ConnectivityManager, trustedLan: Boolean): AndroidSubscriptionNetwork {
    fun eligible(capabilities: NetworkCapabilities?): Boolean {
        if (capabilities == null || !capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN) ||
            capabilities.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) return false
        if (!trustedLan) return capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
        return capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_TRUSTED) &&
            (capabilities.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) || capabilities.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET))
    }
    val networks = connectivity.allNetworks
    val candidates = networks.mapNotNull { network ->
        val caps = connectivity.getNetworkCapabilities(network) ?: return@mapNotNull null
        if (!eligible(caps)) return@mapNotNull null
        AndroidSubscriptionNetworkCandidate(network.networkHandle, caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) &&
            caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED))
    }
    val underlay = AndroidVpnProcessController.physicalUnderlaySnapshot()?.takeIf { it.running && it.ready && !it.cleanupPending }
    val handle = selectSubscriptionNetwork(candidates, underlay?.networkHandle, connectivity.activeNetwork?.networkHandle, trustedLan)
    val selected = networks.firstOrNull { it.networkHandle == handle }
        ?: error("physical subscription network is unavailable")
    return object : AndroidSubscriptionNetwork {
        override fun resolve(host: String): List<InetAddress> {
            check(!trustedLan || eligible(connectivity.getNetworkCapabilities(selected))) { "trusted LAN changed" }
            return selected.getAllByName(host).toList()
        }

        override fun isOnLink(address: InetAddress): Boolean {
            if (!eligible(connectivity.getNetworkCapabilities(selected))) return false
            val link = connectivity.getLinkProperties(selected) ?: return false
            if (link.linkAddresses.any { it.address == address } ||
                link.linkAddresses.none { isAttachedSubscriptionPeer(address, it.address, it.prefixLength) }) return false
            val matching = link.routes.filter { it.matches(address) }
            val longest = matching.maxOfOrNull { it.destination.prefixLength } ?: return false
            return longest > 0 && matching.filter { it.destination.prefixLength == longest }.all {
                it.gateway?.isAnyLocalAddress != false && it.`interface` == link.interfaceName &&
                    (Build.VERSION.SDK_INT < 33 || it.type == RouteInfo.RTN_UNICAST)
            }
        }

        override fun execute(request: Request, checkedAddresses: List<InetAddress>, timeoutMs: Int): Response {
            check(!trustedLan || checkedAddresses.all(::isOnLink)) { "trusted LAN changed" }
            return subscriptionHttpClient(selected.socketFactory, request.url.host, checkedAddresses, timeoutMs, trustedLan)
                .newCall(request).execute()
        }
    }
}

internal fun isAttachedSubscriptionPeer(address: InetAddress, localAddress: InetAddress, prefixLength: Int): Boolean {
    val peer = address.address
    val local = localAddress.address
    if (peer.size != local.size || prefixLength !in 1..(local.size * 8) || address == localAddress ||
        !isPrivateSubscriptionAddress(address) || !isPrivateSubscriptionAddress(localAddress)) return false
    var hostBitsAllZero = true
    var hostBitsAllOnes = true
    for (index in peer.indices) {
        val prefixBits = (prefixLength - index * 8).coerceIn(0, 8)
        val hostMask = (1 shl (8 - prefixBits)) - 1
        val prefixMask = 0xff xor hostMask
        val octet = peer[index].toInt() and 0xff
        if ((octet and prefixMask) != (local[index].toInt() and prefixMask)) return false
        hostBitsAllZero = hostBitsAllZero && (octet and hostMask) == 0
        hostBitsAllOnes = hostBitsAllOnes && (octet and hostMask) == hostMask
    }
    return peer.size != 4 || prefixLength >= 31 || (!hostBitsAllZero && !hostBitsAllOnes)
}

internal fun isPublicSubscriptionAddress(address: InetAddress): Boolean {
    if (address.isAnyLocalAddress || address.isLoopbackAddress || address.isLinkLocalAddress || address.isSiteLocalAddress || address.isMulticastAddress) return false
    val bytes = address.address.map { it.toInt() and 255 }
    if (bytes.size == 4) {
        val a = bytes[0]; val b = bytes[1]; val c = bytes[2]
        return a != 0 && a != 127 && a < 224 && !(a == 100 && b in 64..127) &&
            !(a == 169 && b == 254) && !(a == 192 && b == 0 && c in setOf(0, 2)) &&
            !(a == 198 && (b in 18..19 || b == 51 && c == 100)) && !(a == 203 && b == 0 && c == 113)
    }
    return bytes.size == 16 && bytes[0] in 0x20..0x3f && !(bytes[0] == 0x20 && bytes[1] == 0x01 && bytes[2] == 0x0d && bytes[3] == 0xb8)
}

internal fun subscriptionSHA256(bytes: ByteArray): String = "sha256:" + MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it) }

/**
 * Android's URLConnection TLS adapter can overwrite a socket's SNI from its URL.
 * Retain the original URL and pin DNS through a public client API instead. A new
 * client owns each hop; no pooled connection can cross a DNS or Network owner.
 */
internal fun subscriptionHttpClient(
    physicalSocketFactory: SocketFactory,
    expectedHostname: String,
    checkedAddresses: List<InetAddress>,
    timeoutMs: Int,
    trustedLan: Boolean = false,
): OkHttpClient {
    require(expectedHostname.isNotBlank() && timeoutMs in 1..AndroidProfileSubscriptionFetcher.TOTAL_DEADLINE_MS.toInt())
    require(checkedAddresses.isNotEmpty() && checkedAddresses.all {
        if (trustedLan) isPrivateSubscriptionAddress(it) else isPublicSubscriptionAddress(it)
    }) {
        "subscription destination is outside the approved network"
    }
    val pinned = Collections.unmodifiableList(checkedAddresses.distinct())
    // One failed route must leave time for other vetted addresses. This is a
    // per-connect slice of the existing call budget, never another call deadline.
    val connectTimeoutMs = if (pinned.size == 1) timeoutMs else
        minOf(timeoutMs / pinned.size, MAX_SUBSCRIPTION_CONNECT_SLICE_MS).coerceAtLeast(1)
    val dns = object : Dns {
        override fun lookup(hostname: String): List<InetAddress> {
            if (!hostname.equals(expectedHostname, ignoreCase = true)) {
                throw UnknownHostException("subscription DNS owner changed")
            }
            return pinned
        }
    }
    val client = OkHttpClient.Builder()
        .socketFactory(physicalSocketFactory)
        .dns(dns)
        .proxy(Proxy.NO_PROXY)
        .followRedirects(false)
        .followSslRedirects(false)
        // OkHttp route recovery is also what advances to a second vetted DNS
        // answer. It may recover connections only before an HTTP send below.
        .retryOnConnectionFailure(true)
        .addInterceptor { chain ->
            // Application interceptors run once per Call, outside OkHttp's
            // recovery/follow-up loop. Redirects are new, explicitly checked hops.
            val ownedRequest = chain.request().newBuilder()
                .tag(SubscriptionHttpSendFence::class.java, SubscriptionHttpSendFence())
                .build()
            chain.proceed(ownedRequest)
        }
        .addNetworkInterceptor { chain ->
            // This runs after TCP/TLS connection and before CallServer writes
            // headers. A second exchange can never resend even an idempotent GET.
            val fence = chain.request().tag(SubscriptionHttpSendFence::class.java)
                ?: throw ProtocolException("subscription HTTP send fence is unavailable")
            if (!fence.started.compareAndSet(false, true)) {
                throw ProtocolException("subscription HTTP request cannot be resent")
            }
            val response = chain.proceed(chain.request())
            // Stop at the first response, including a 503 with Retry-After: 0.
            AndroidSubscriptionHttpFailure.forStatus(response.code)?.let {
                response.close()
                throw it
            }
            response
        }
        .cache(null)
        .connectionPool(ConnectionPool(0, 1, TimeUnit.SECONDS))
        .protocols(listOf(Protocol.HTTP_1_1))
        .callTimeout(timeoutMs.toLong(), TimeUnit.MILLISECONDS)
        .connectTimeout(connectTimeoutMs.toLong(), TimeUnit.MILLISECONDS)
        .readTimeout(timeoutMs.toLong(), TimeUnit.MILLISECONDS)
        .writeTimeout(timeoutMs.toLong(), TimeUnit.MILLISECONDS)
        // Default trust manager and hostname verifier validate the original URL.
        .build()
    // TCP connectTimeout does not bound a silent TLS peer. Preserve the platform
    // SSLSocket and its trust manager, changing only handshake read inactivity.
    // OkHttp restores the full chain readTimeout when creating the HTTP codec.
    return client.newBuilder()
        .sslSocketFactory(
            SubscriptionHandshakeSocketFactory(client.sslSocketFactory, connectTimeoutMs),
            checkNotNull(client.x509TrustManager),
        )
        .build()
}

private class SubscriptionHttpSendFence {
    val started = AtomicBoolean(false)
}

private const val MAX_SUBSCRIPTION_CONNECT_SLICE_MS = 5_000

/** Delegates real TLS sockets unchanged so Host/SNI/ALPN/trust validation stay native. */
internal class SubscriptionHandshakeSocketFactory(
    private val delegate: SSLSocketFactory,
    private val handshakeReadTimeoutMs: Int,
) : SSLSocketFactory() {
    init { require(handshakeReadTimeoutMs > 0) }

    private fun bounded(socket: Socket): Socket = try {
        check(socket is SSLSocket) { "subscription TLS provider returned no TLS socket" }
        socket.soTimeout = handshakeReadTimeoutMs
        socket
    } catch (failure: Exception) {
        runCatching { socket.close() }
        throw failure
    }

    override fun getDefaultCipherSuites(): Array<String> = delegate.defaultCipherSuites
    override fun getSupportedCipherSuites(): Array<String> = delegate.supportedCipherSuites
    override fun createSocket(): Socket = bounded(delegate.createSocket())
    override fun createSocket(socket: Socket, host: String, port: Int, close: Boolean): Socket =
        bounded(delegate.createSocket(socket, host, port, close))
    override fun createSocket(host: String, port: Int): Socket = bounded(delegate.createSocket(host, port))
    override fun createSocket(host: String, port: Int, local: InetAddress, localPort: Int): Socket =
        bounded(delegate.createSocket(host, port, local, localPort))
    override fun createSocket(address: InetAddress, port: Int): Socket = bounded(delegate.createSocket(address, port))
    override fun createSocket(address: InetAddress, port: Int, local: InetAddress, localPort: Int): Socket =
        bounded(delegate.createSocket(address, port, local, localPort))
}

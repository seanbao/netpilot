package app.netpilot.android

import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.FetchProfileSubscriptionRequest
import app.netpilot.contract.v1.FetchProfileSubscriptionResponse
import app.netpilot.contract.v1.PreviewProfileUpdateRequest
import app.netpilot.contract.v1.PreviewProfileUpdateResponse
import app.netpilot.contract.v1.ProfileContentDescriptor
import app.netpilot.contract.v1.ProfileContentLease
import app.netpilot.contract.v1.ProfileUpdateCommand
import app.netpilot.contract.v1.RequestEnvelope
import java.io.File
import java.io.ByteArrayOutputStream
import java.net.ConnectException
import java.net.ProtocolException
import java.io.IOException
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.Socket
import java.net.SocketAddress
import java.net.UnknownHostException
import java.nio.file.Files
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.Executors
import java.util.concurrent.ExecutionException
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference
import java.util.zip.GZIPOutputStream
import javax.net.SocketFactory
import javax.net.ssl.SNIHostName
import javax.net.ssl.SNIMatcher
import javax.net.ssl.SNIServerName
import javax.net.ssl.SSLPeerUnverifiedException
import javax.net.ssl.SSLHandshakeException
import javax.net.ssl.SSLSocket
import javax.net.ssl.SSLSocketFactory
import okhttp3.MediaType
import okhttp3.Protocol
import okhttp3.Request
import okhttp3.Response
import okhttp3.ResponseBody
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okhttp3.mockwebserver.SocketPolicy
import okhttp3.tls.HandshakeCertificates
import okhttp3.tls.HeldCertificate
import okio.Buffer
import okio.BufferedSource
import okio.ForwardingSource
import okio.buffer
import org.junit.Assert.*
import org.junit.Test

class AndroidProfileSubscriptionFetcherTest {
    @Test fun `only a manual delivered final 200 supplies quota for its own reviewed source`() {
        val session = AndroidSubscriptionQuotaSession()
        val url = "https://example.com/feed"
        val request = request(url)
        var sends = 0
        val transport = object : AndroidSubscriptionNetwork {
            override fun resolve(host: String) = listOf(InetAddress.getByName("8.8.8.8"))
            override fun execute(request: Request, checkedAddresses: List<InetAddress>, timeoutMs: Int): Response {
                sends++
                val redirect = request.url.encodedPath == "/feed"
                val response = if (redirect) Connection(302, byteArrayOf(), "/final")
                    else Connection(200, "proxies: []".toByteArray())
                return response.response(request).newBuilder().header("sUbScRiPtIoN-uSeRiNfO",
                    if (redirect) "expire=999" else "expire=12345").build()
            }
        }
        fun review(result: FetchProfileSubscriptionResponse) {
            val command = ProfileUpdateCommand.newBuilder().setProfileId("p")
                .setExpectedSubscriptionSourceId("source").setSubscriptionUrlSha256(result.sourceUrlSha256)
            session.observe(RequestEnvelope.newBuilder().setProfileContentLease(result.lease)
                .setExecute(ExecuteRequest.newBuilder().setPreviewProfileUpdate(
                    PreviewProfileUpdateRequest.newBuilder().setCommand(command))).build(),
                ExecuteResponse.newBuilder().setPreviewProfileUpdate(
                    PreviewProfileUpdateResponse.newBuilder().addWarnings("subscription_content_unchanged")).build())
        }
        AndroidProfileSubscriptionFetcher(Files.createTempDirectory("quota-fetch").toFile(), { transport }, Upload()).use { fetcher ->
            review(fetcher.fetch(request))
            assertNull(session.read("p", "source"))
            review(fetcher.fetch(request, session))
            val checked = requireNotNull(session.read("p", "source"))
            assertEquals(12345L, checked.expire)
            assertTrue(checked.capturedMs > 0)
            assertEquals(4, sends)
        }
    }

    @Test fun `download pins public endpoint preserves TLS host and stages exact bounded bytes`() {
        val body = "proxies: []\n# exact\n".toByteArray()
        val connection = Connection(200, body)
        val opened = mutableListOf<Request>()
        val pinned = mutableListOf<List<InetAddress>>()
        val resolved = mutableListOf<String>()
        val network = object : AndroidSubscriptionNetwork {
            override fun resolve(host: String): List<InetAddress> { resolved += host; return listOf(InetAddress.getByName("8.8.8.8")) }
            override fun execute(request: Request, checkedAddresses: List<InetAddress>, timeoutMs: Int): Response {
                opened += request
                pinned += checkedAddresses
                assertTrue(timeoutMs in 1..20_000)
                return connection.response(request)
            }
        }
        val uploader = Upload()
        val directory = Files.createTempDirectory("subscription-test").toFile()
        AndroidProfileSubscriptionFetcher(directory, { network }, uploader, versionName = "2.4.1").use { fetcher ->
            val request = request("HTTPS://example.com/feed?token=fixture")
            val response = fetcher.fetch(request)
            assertEquals(request.expectedUrlSha256, response.sourceUrlSha256)
            assertEquals(subscriptionSHA256(body), response.lease.descriptor.contentSha256)
        }
        assertArrayEquals(body, uploader.body)
        assertEquals(listOf("example.com"), resolved)
        assertEquals("https", opened.single().url.scheme)
        assertEquals("example.com", opened.single().url.host)
        assertEquals("/feed", opened.single().url.encodedPath)
        assertEquals("token=fixture", opened.single().url.encodedQuery)
        assertEquals("8.8.8.8", pinned.single().single().hostAddress)
        assertEquals("gzip, identity", opened.single().header("Accept-Encoding"))
        assertEquals("NetPilot/2.4.1 mihomo", opened.single().header("User-Agent"))
        assertTrue(connection.closed)
        assertTrue(directory.listFiles().orEmpty().isEmpty())
    }

    @Test fun `query-only redirects keep the escaped resource and ambiguous locations send no second request`() {
        for (location in listOf("?new=abc%2Bxyz", "", "duplicate")) {
            val urls = mutableListOf<String>()
            val transport = object : AndroidSubscriptionNetwork {
                override fun resolve(host: String) = listOf(InetAddress.getByName("8.8.8.8"))
                override fun execute(request: Request, checkedAddresses: List<InetAddress>, timeoutMs: Int): Response {
                    urls += request.url.toString()
                    if (urls.size > 1) return Connection(200, "proxies: []".toByteArray()).response(request)
                    val redirect = Connection(302, byteArrayOf(), location).response(request)
                    return if (location == "duplicate") redirect.newBuilder().addHeader("Location", "/other").build()
                        else redirect
                }
            }
            val endpoint = "https://example.com/sub%2Ftenant/feed"
            val request = request("$endpoint?old=token")
            AndroidProfileSubscriptionFetcher(Files.createTempDirectory("subscription-query").toFile(), { transport }, Upload()).use {
                if (location.startsWith('?')) {
                    it.fetch(request)
                    assertEquals(listOf(request.url, endpoint + location), urls)
                } else {
                    assertThrows(IllegalStateException::class.java) { it.fetch(request) }
                    assertEquals(listOf(request.url), urls)
                }
            }
        }
    }

    @Test fun `redirect is revalidated and private DNS answer never opens a connection`() {
        val first = Connection(302, byteArrayOf(), "https://private.example/next?secret=fixture")
        var opens = 0
        val network = object : AndroidSubscriptionNetwork {
            override fun resolve(host: String) = listOf(InetAddress.getByName(if (host == "example.com") "8.8.8.8" else "10.0.0.1"))
            override fun execute(request: Request, checkedAddresses: List<InetAddress>, timeoutMs: Int): Response {
                opens++
                return first.response(request)
            }
        }
        AndroidProfileSubscriptionFetcher(Files.createTempDirectory("subscription-redirect").toFile(), { network }, Upload()).use { fetcher ->
            val error = assertThrows(IllegalStateException::class.java) { fetcher.fetch(request("https://example.com/feed?token=fixture")) }
            assertFalse(error.message.orEmpty().contains("fixture"))
            assertFalse(error.message.orEmpty().contains("example.com"))
            assertNull(error.cause)
        }
        assertEquals(1, opens)
        assertTrue(first.closed)
    }

    @Test fun `Android private directory alias is canonicalized before staged file validation`() {
        val root = Files.createTempDirectory("subscription-android-private-alias")
        val canonical = Files.createDirectory(root.resolve("canonical-files"))
        val alias = Files.createSymbolicLink(root.resolve("context-files"), canonical)
        val staging = File(alias.toFile(), "subscription-staging")
        val expectedDirectory = File(canonical.toFile(), "subscription-staging").canonicalFile
        val body = "proxies: []\nrules: [MATCH,DIRECT]\n".toByteArray()
        var uploadedPath: File? = null
        val uploader = object : AndroidProfileContentUploader {
            override fun upload(staged: AndroidStagedProfileFileActivityResult): AndroidPickedProfileFileActivityResult {
                assertEquals(staged.stagedFile.canonicalFile, staged.stagedFile.absoluteFile)
                assertEquals(expectedDirectory, staged.stagedFile.parentFile)
                assertArrayEquals(body, staged.stagedFile.readBytes())
                uploadedPath = staged.stagedFile
                return uploaded(staged)
            }
        }
        try {
            assertFalse(staging.absoluteFile == staging.canonicalFile)
            AndroidProfileSubscriptionFetcher(staging, { network(Connection(200, body)) }, uploader).use { fetcher ->
                val result = fetcher.fetch(request("https://example.com/feed"))
                assertEquals(subscriptionSHA256(body), result.lease.descriptor.contentSha256)
            }
            assertTrue(uploadedPath != null)
            assertFalse(requireNotNull(uploadedPath).exists())
            assertTrue(expectedDirectory.listFiles().orEmpty().isEmpty())
        } finally {
            Files.deleteIfExists(alias)
            root.toFile().deleteRecursively()
        }
    }

    @Test fun `failed download preserves only fixed phase and type evidence without sensitive causes`() {
        val sensitive = "https://secret.example/feed?token=do-not-retain"
        val cases = listOf(
            AndroidSubscriptionDownloadPhase.PHYSICAL_NETWORK to AndroidSubscriptionFailureType.SECURITY,
            AndroidSubscriptionDownloadPhase.DNS to AndroidSubscriptionFailureType.DNS,
            AndroidSubscriptionDownloadPhase.HTTP_TRANSPORT to AndroidSubscriptionFailureType.TLS_HANDSHAKE,
            AndroidSubscriptionDownloadPhase.CORE_UPLOAD to AndroidSubscriptionFailureType.STATE,
        )
        cases.forEach { (failedPhase, failedType) ->
            val directory = Files.createTempDirectory("subscription-safe-failure").toFile()
            val network = object : AndroidSubscriptionNetwork {
                override fun resolve(host: String): List<InetAddress> {
                    if (failedPhase == AndroidSubscriptionDownloadPhase.DNS) throw UnknownHostException(sensitive)
                    return listOf(InetAddress.getByName("8.8.8.8"))
                }
                override fun execute(request: Request, checkedAddresses: List<InetAddress>, timeoutMs: Int): Response {
                    if (failedPhase == AndroidSubscriptionDownloadPhase.HTTP_TRANSPORT) {
                        throw SSLHandshakeException(sensitive).apply {
                            initCause(java.security.cert.CertPathValidatorException(sensitive))
                        }
                    }
                    return Connection(200, "proxies: []\n".toByteArray()).response(request)
                }
            }
            val uploader = object : AndroidProfileContentUploader {
                override fun upload(staged: AndroidStagedProfileFileActivityResult): AndroidPickedProfileFileActivityResult =
                    throw IllegalStateException(sensitive)
            }
            AndroidProfileSubscriptionFetcher(directory, {
                if (failedPhase == AndroidSubscriptionDownloadPhase.PHYSICAL_NETWORK) throw SecurityException(sensitive)
                network
            }, uploader).use { fetcher ->
                val error = assertThrows(AndroidSubscriptionDownloadException::class.java) {
                    fetcher.fetch(request(sensitive))
                }
                assertEquals(failedPhase, error.phase)
                assertEquals(failedType, error.failureTypes.first())
                if (failedPhase == AndroidSubscriptionDownloadPhase.HTTP_TRANSPORT) {
                    assertEquals(listOf(failedType, AndroidSubscriptionFailureType.CERTIFICATE_PATH), error.failureTypes)
                }
                assertEquals("subscription could not be downloaded; current configuration was kept", error.message)
                assertNull(error.cause)
                assertTrue(error.suppressed.isEmpty())
                assertNull(error.coreErrorCode)
            }
            assertTrue(directory.listFiles().orEmpty().isEmpty())
        }
    }

    @Test fun `oversized response cleans temporary body and never uploads`() {
        val directory = Files.createTempDirectory("subscription-size").toFile()
        val uploader = Upload()
        val connection = Connection(200, ByteArray(1024 * 1024 + 1) { 97 }, declared = -1)
        AndroidProfileSubscriptionFetcher(directory, { network(connection) }, uploader).use { fetcher ->
            assertThrows(IllegalStateException::class.java) { fetcher.fetch(request("https://example.com/feed")) }
        }
        assertNull(uploader.body)
        assertTrue(directory.listFiles().orEmpty().isEmpty())
        assertTrue(connection.closed)
    }

    @Test(timeout = 35_000)
    fun `deadline releases late completed upload and caller has bounded wait`() {
        // Exercise the unchanged production deadline. The former 150 ms override
        // also timed private-file creation/fd.sync and could expire before upload,
        // which cannot establish anything about a late lease's cancellation.
        val productionDeadlineMs = AndroidProfileSubscriptionFetcher.TOTAL_DEADLINE_MS
        assertEquals(20_000L, productionDeadlineMs)
        val callerStarted = CountDownLatch(1)
        val entered = CountDownLatch(1)
        val finish = CountDownLatch(1)
        val interrupted = CountDownLatch(1)
        val released = CountDownLatch(1)
        val callerStartedAt = AtomicLong()
        val uploadEnteredAt = AtomicLong()
        val callerFinishedAt = AtomicLong()
        val stagedFile = AtomicReference<File>()
        val completedLease = AtomicReference<AndroidPickedProfileFileActivityResult>()
        val releasedLeases = CopyOnWriteArrayList<AndroidPickedProfileFileActivityResult>()
        val body = "proxies: []\n".toByteArray()
        val uploader = object : AndroidProfileContentUploader {
            override fun upload(staged: AndroidStagedProfileFileActivityResult): AndroidPickedProfileFileActivityResult {
                stagedFile.set(staged.stagedFile)
                uploadEnteredAt.set(System.nanoTime())
                entered.countDown()
                // Deliberately model one Core/OS upload that outlives cancellation.
                // Its completion is real at this interface boundary, not a timer
                // that pretends the upload entered or a Core ACK was received.
                while (true) {
                    try {
                        finish.await()
                        break
                    } catch (_: InterruptedException) {
                        interrupted.countDown()
                    }
                }
                return uploaded(staged).also(completedLease::set)
            }
            override fun release(uploaded: AndroidPickedProfileFileActivityResult) {
                releasedLeases += uploaded
                released.countDown()
            }
        }
        val directory = Files.createTempDirectory("subscription-timeout").toFile()
        val caller = Executors.newSingleThreadExecutor { work ->
            Thread(work, "subscription-deadline-test-caller").apply { isDaemon = true }
        }
        // No injected clock, deadline override, caller cancellation or manual
        // expiry participates in the successful timeout assertion below.
        val fetcher = AndroidProfileSubscriptionFetcher(directory, {
            network(Connection(200, body))
        }, uploader)
        val result = caller.submit<AndroidSubscriptionDownloadException> {
            callerStartedAt.set(System.nanoTime())
            callerStarted.countDown()
            try {
                assertThrows(AndroidSubscriptionDownloadException::class.java) {
                    fetcher.fetch(request("https://example.com/feed"))
                }
            } finally {
                callerFinishedAt.set(System.nanoTime())
            }
        }
        fun observation(): String =
            "uploadEntered=${entered.count == 0L}, callerDone=${result.isDone}, " +
                "uploadElapsedMs=" + TimeUnit.NANOSECONDS.toMillis(
                    uploadEnteredAt.get().takeIf { it > 0 }?.minus(callerStartedAt.get()) ?: 0,
                ) + ", completedLease=${completedLease.get() != null}, releases=${releasedLeases.size}"
        try {
            assertTrue("caller did not start: ${observation()}", callerStarted.await(5, TimeUnit.SECONDS))
            val startedAt = callerStartedAt.get()
            val originalDeadline = startedAt + TimeUnit.MILLISECONDS.toNanos(productionDeadlineMs)
            val entryBudget = originalDeadline - System.nanoTime()
            assertTrue("upload never entered within the original deadline: ${observation()}",
                entryBudget > 0 && entered.await(entryBudget, TimeUnit.NANOSECONDS))
            assertTrue("upload entered after the original deadline: ${observation()}", uploadEnteredAt.get() < originalDeadline)
            assertArrayEquals(body, requireNotNull(stagedFile.get()).readBytes())
            assertNull(completedLease.get())
            // Five seconds is only a test-thread scheduling watchdog around
            // the same original 20-second caller deadline; it grants no extra
            // network/upload time and does not restart at upload entry.
            val callerWatchdog = originalDeadline + TimeUnit.SECONDS.toNanos(5)
            val callerBudget = callerWatchdog - System.nanoTime()
            assertTrue("caller exceeded its absolute watchdog: ${observation()}", callerBudget > 0)
            val failure = result.get(callerBudget, TimeUnit.NANOSECONDS)
            val elapsedNanos = callerFinishedAt.get() - startedAt
            assertEquals(AndroidSubscriptionDownloadPhase.CORE_UPLOAD, failure.phase)
            assertEquals(listOf(AndroidSubscriptionFailureType.TIMEOUT), failure.failureTypes)
            assertTrue("caller returned before its real deadline: ${observation()}", elapsedNanos >= TimeUnit.MILLISECONDS.toNanos(productionDeadlineMs))
            assertTrue("caller exceeded its absolute watchdog: ${observation()}", callerFinishedAt.get() <= callerWatchdog)
            assertTrue("timed-out upload was not cancelled: ${observation()}", interrupted.await(5, TimeUnit.SECONDS))
            assertNull("upload completed before this test released it", completedLease.get())
            assertTrue(releasedLeases.isEmpty())
            assertTrue("staged body disappeared before upload returned", requireNotNull(stagedFile.get()).exists())
            finish.countDown()
            assertTrue("late original lease was not released: ${observation()}", released.await(5, TimeUnit.SECONDS))
            assertSame("cleanup released a different lease", requireNotNull(completedLease.get()), releasedLeases.single())
            // Release precedes download's finally/close. Observe file cleanup
            // separately instead of treating a release callback as full cleanup.
            val cleanupDeadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(5)
            while (directory.listFiles().orEmpty().isNotEmpty() && System.nanoTime() < cleanupDeadline) {
                Thread.sleep(5)
            }
            assertTrue("staged file cleanup did not complete: ${observation()}", directory.listFiles().orEmpty().isEmpty())
            assertFalse(requireNotNull(stagedFile.get()).exists())
            assertEquals("late original lease was released more than once", 1, releasedLeases.size)
            println("subscription_timeout_phase=${failure.phase}; types=${failure.failureTypes}; " +
                "deadline_ms=$productionDeadlineMs; caller_elapsed_ms=${TimeUnit.NANOSECONDS.toMillis(elapsedNanos)}; " +
                "upload_entered_ms=${TimeUnit.NANOSECONDS.toMillis(uploadEnteredAt.get() - startedAt)}; " +
                "same_lease_release_count=${releasedLeases.size}; staged_body_removed=true")
        } finally {
            // Every assertion path releases the intentionally blocked uploader.
            // These cancellations are cleanup only, after the proof or failure.
            finish.countDown()
            result.cancel(true)
            fetcher.close()
            caller.shutdownNow()
            caller.awaitTermination(5, TimeUnit.SECONDS)
            directory.deleteRecursively()
        }
    }

    @Test fun `public URL and IP policy rejects unsafe schemes credentials and address ranges`() {
        listOf("http://example.com/a", "https://user:secret@example.com/a", "https://example.com/a#secret", "https://localhost/a",
            "https://example.com:444/a", "https://example.com:/a", "https://router.local./a", "https://localhost./a").forEach { raw ->
            val error = assertThrows(IllegalArgumentException::class.java) { publicSubscriptionUri(raw) }
            assertFalse(error.message.orEmpty().contains(raw))
        }
        listOf("127.0.0.1", "10.0.0.1", "100.64.0.1", "169.254.1.1", "192.0.2.1", "198.18.0.1", "::1", "fc00::1", "2001:db8::1").forEach { address ->
            assertFalse(address, isPublicSubscriptionAddress(InetAddress.getByName(address)))
        }
        assertTrue(isPublicSubscriptionAddress(InetAddress.getByName("8.8.8.8")))
        assertTrue(isPublicSubscriptionAddress(InetAddress.getByName("2606:4700:4700::1111")))
    }

    @Test fun `trusted LAN download pins every answer to the physical link and refuses redirects`() {
        val body = "proxies: []\n".toByteArray()
        val own = InetAddress.getByName("192.168.20.30")
        val peer = InetAddress.getByName("192.168.20.40")
        val url = "https://feed.example.com/config?token=fixture"
        var addresses = listOf(peer)
        var next = Connection(200, body)
        var transportCalls = 0
        var resolves = 0
        val lan = object : AndroidSubscriptionNetwork {
            override fun resolve(host: String): List<InetAddress> {
                assertEquals("feed.example.com", host)
                resolves++
                return addresses
            }
            override fun isOnLink(address: InetAddress) = isAttachedSubscriptionPeer(address, own, 24)
            override fun execute(request: Request, checkedAddresses: List<InetAddress>, timeoutMs: Int): Response {
                assertEquals(url, request.url.toString())
                assertEquals(listOf(peer), checkedAddresses)
                transportCalls++
                return next.response(request)
            }
        }
        val dir = Files.createTempDirectory("subscription-trusted-lan").toFile()
        val uploader = Upload()
        try {
            AndroidProfileSubscriptionFetcher(dir, { network(next) }, uploader, lanNetwork = { lan }).use { fetcher ->
                val approved = request(url).toBuilder().setTrustedLanHttps(true).build()
                assertEquals(subscriptionSHA256(body), fetcher.fetch(approved).lease.descriptor.contentSha256)
                assertTrue(next.closed)
                // Both DNS rebinding and an off-link fallback are rejected before sending.
                listOf("8.8.8.8", "192.168.21.40", "192.168.20.255", "169.254.169.254", "fd00:ec2::254").forEach { rejected ->
                    addresses = listOf(peer, InetAddress.getByName(rejected))
                    assertThrows(IllegalStateException::class.java) { fetcher.fetch(approved) }
                    assertEquals(1, transportCalls)
                }
                addresses = listOf(peer)
                next = Connection(302, byteArrayOf(), "/same-origin")
                val priorResolves = resolves
                assertThrows(IllegalStateException::class.java) { fetcher.fetch(approved) }
                assertEquals(2, transportCalls)
                assertEquals(priorResolves + 1, resolves)
                assertTrue(next.closed)
            }
        } finally {
            dir.deleteRecursively()
        }
    }

    @Test fun `LAN literals exclude metadata scoped aliases and special endpoints`() {
        listOf("nas.local", "192.168.20.40", "[fd00:1234::40]").forEach { host ->
            assertEquals("https", subscriptionUri("https://$host/config", true).scheme)
        }
        listOf("localhost.", "metadata.google.internal", "169.254.169.254", "100.100.100.200", "192.168.020.40",
            "[::ffff:192.168.20.40]", "[fe80::1%25wlan0]", "[fd00:ec2::254]", "[fd20:ce::254]").forEach { host ->
            assertThrows(host, IllegalArgumentException::class.java) { subscriptionUri("https://$host/config", true) }
        }
        val local = InetAddress.getByName("fd00:1234::20")
        val peer = InetAddress.getByName("fd00:1234::40")
        assertTrue(isAttachedSubscriptionPeer(peer, local, 64))
        assertFalse(isAttachedSubscriptionPeer(peer, local, 0))
        assertFalse(isAttachedSubscriptionPeer(local, local, 64))
    }

    @Test fun `transport DNS pins one immutable public answer set and rejects another hostname`() {
        val address = InetAddress.getByName("8.8.8.8")
        val addresses = mutableListOf(address)
        val sockets = SocketFactory.getDefault()
        val client = subscriptionHttpClient(sockets, "example.com", addresses, 1500)
        addresses += InetAddress.getByName("8.8.4.4")
        assertEquals(listOf(address), client.dns.lookup("example.com"))
        assertEquals(listOf(address), client.dns.lookup("EXAMPLE.COM"))
        val error = assertThrows(UnknownHostException::class.java) { client.dns.lookup("different-secret.example") }
        assertFalse(error.message.orEmpty().contains("different-secret"))
        assertThrows(UnsupportedOperationException::class.java) {
            (client.dns.lookup("example.com") as MutableList<InetAddress>).clear()
        }
        assertSame(sockets, client.socketFactory)
        assertEquals(java.net.Proxy.NO_PROXY, client.proxy)
        assertFalse(client.followRedirects)
        assertFalse(client.followSslRedirects)
        assertTrue(client.retryOnConnectionFailure)
        assertNull(client.cache)
        assertEquals(1500, client.callTimeoutMillis)
        assertEquals(listOf(Protocol.HTTP_1_1), client.protocols)
        assertThrows(IllegalArgumentException::class.java) {
            subscriptionHttpClient(sockets, "example.com", listOf(address, InetAddress.getByName("10.0.0.1")), 1500)
        }
    }

    @Test fun `real TLS keeps original HTTP host and SNI while checked IP uses only selected socket factory`() {
        HttpsFixture("subscription.example").use { fixture ->
            val uploader = Upload()
            val directory = Files.createTempDirectory("subscription-real-tls").toFile()
            AndroidProfileSubscriptionFetcher(directory, { fixture.network }, uploader).use { fetcher ->
                fetcher.fetch(request("https://subscription.example/feed?token=fixture"))
            }
            assertArrayEquals("proxies: []\n".toByteArray(), uploader.body)
            assertEquals(listOf("subscription.example"), fixture.resolved)
            assertTrue(fixture.sni.isNotEmpty())
            assertEquals(setOf("subscription.example"), fixture.sni.toSet())
            assertEquals(1, fixture.socketDestinations.size)
            assertEquals("8.8.8.8", fixture.socketDestinations.single().address.hostAddress)
            assertEquals(443, fixture.socketDestinations.single().port)
            val received = requireNotNull(fixture.server.takeRequest(1, TimeUnit.SECONDS))
            assertEquals("subscription.example", received.getHeader("Host"))
            assertEquals("/feed?token=fixture", received.path)
            assertEquals("gzip, identity", received.getHeader("Accept-Encoding"))
            assertEquals("NetPilot/0.1.2 mihomo", received.getHeader("User-Agent"))
            assertTrue(directory.listFiles().orEmpty().isEmpty())
        }
    }

    @Test fun `multiple TCP routes share the unchanged total deadline and single route keeps its budget`() {
        val one = listOf(InetAddress.getByName("8.8.8.8"))
        val two = one + InetAddress.getByName("8.8.4.4")
        val single = subscriptionHttpClient(SocketFactory.getDefault(), "example.com", one, 20_000)
        val multiple = subscriptionHttpClient(SocketFactory.getDefault(), "example.com", two, 20_000)
        val short = subscriptionHttpClient(SocketFactory.getDefault(), "example.com", two, 1_001)
        assertEquals(20_000, single.callTimeoutMillis)
        assertEquals(20_000, single.connectTimeoutMillis)
        assertEquals(20_000, multiple.callTimeoutMillis)
        assertEquals(5_000, multiple.connectTimeoutMillis)
        assertEquals(1_001, short.callTimeoutMillis)
        assertEquals(500, short.connectTimeoutMillis)
        assertEquals(20_000, multiple.readTimeoutMillis)
    }

    @Test fun `first vetted address connect failure advances route before the one HTTP send`() {
        val addresses = listOf(InetAddress.getByName("8.8.8.8"), InetAddress.getByName("8.8.4.4"))
        HttpsFixture("subscription.example", addresses = addresses, failFirstConnect = true).use { fixture ->
            val uploader = Upload()
            val directory = Files.createTempDirectory("subscription-route-recovery").toFile()
            AndroidProfileSubscriptionFetcher(directory, { fixture.network }, uploader).use { fetcher ->
                fetcher.fetch(request("https://subscription.example/feed?token=fixture"))
            }
            assertArrayEquals("proxies: []\n".toByteArray(), uploader.body)
            assertEquals(addresses, fixture.socketDestinations.map { it.address })
            assertEquals(listOf("subscription.example"), fixture.resolved)
            assertEquals(1, fixture.server.requestCount)
            assertEquals(1, fixture.httpSends.get())
            assertTrue(fixture.connectTimeouts.all { it in 1..5_000 })
            assertTrue(fixture.callTimeouts.single() in 1..20_000)
            assertTrue(fixture.connectTimeouts.all { it <= fixture.callTimeouts.single() / addresses.size })
            assertTrue(directory.listFiles().orEmpty().isEmpty())
        }
    }

    @Test fun `silent TLS on first vetted address times out within its slice before alternate success`() {
        val addresses = listOf(InetAddress.getByName("8.8.8.8"), InetAddress.getByName("8.8.4.4"))
        HttpsFixture("subscription.example", addresses = addresses, stallFirstTls = true,
            transportTimeoutMs = 3_000).use { fixture ->
            val uploader = Upload()
            val directory = Files.createTempDirectory("subscription-tls-blackhole").toFile()
            AndroidProfileSubscriptionFetcher(directory, { fixture.network }, uploader).use { fetcher ->
                fetcher.fetch(request("https://subscription.example/feed?token=fixture"))
            }
            assertArrayEquals("proxies: []\n".toByteArray(), uploader.body)
            assertEquals(addresses, fixture.socketDestinations.map { it.address })
            assertTrue(fixture.rawSockets.first().isClosed)
            val blackhole = requireNotNull(fixture.tlsBlackhole)
            // MockWebServer records a synthetic empty bookkeeping request for
            // STALL_SOCKET_AT_START. Its requestCount includes that TCP record;
            // inspect the record and real client send events to prove zero HTTP.
            assertEquals(1, blackhole.requestCount)
            val stalled = requireNotNull(blackhole.takeRequest(1, TimeUnit.SECONDS))
            assertEquals("", stalled.requestLine)
            assertNull(stalled.method)
            assertNull(stalled.path)
            assertEquals(0, stalled.headers.size)
            assertEquals(0L, stalled.bodySize)
            assertEquals(0L, stalled.body.size)
            assertNull(stalled.failure)
            assertNull(blackhole.takeRequest(100, TimeUnit.MILLISECONDS))
            assertEquals(1, fixture.server.requestCount)
            val received = requireNotNull(fixture.server.takeRequest(1, TimeUnit.SECONDS))
            assertEquals("GET /feed?token=fixture HTTP/1.1", received.requestLine)
            assertEquals("subscription.example", received.getHeader("Host"))
            assertEquals(1, fixture.httpSends.get())
            assertEquals(listOf(1_500, 1_500), fixture.connectTimeouts.toList())
            assertTrue(directory.listFiles().orEmpty().isEmpty())
        }
    }

    @Test fun `HTTP body wait uses full call read budget rather than the shorter TLS slice`() {
        val addresses = listOf("8.8.8.8", "8.8.4.4", "1.1.1.1", "1.0.0.1").map { InetAddress.getByName(it) }
        HttpsFixture("subscription.example", addresses = addresses, transportTimeoutMs = 3_000,
            firstResponse = MockResponse().setBodyDelay(1_200, TimeUnit.MILLISECONDS)
                .setBody("proxies: []\n")).use { fixture ->
            val uploader = Upload()
            val directory = Files.createTempDirectory("subscription-slow-body").toFile()
            AndroidProfileSubscriptionFetcher(directory, { fixture.network }, uploader).use { fetcher ->
                fetcher.fetch(request("https://subscription.example/feed?token=fixture"))
            }
            assertArrayEquals("proxies: []\n".toByteArray(), uploader.body)
            assertEquals(listOf(750), fixture.connectTimeouts.toList())
            assertEquals(1, fixture.server.requestCount)
            assertEquals(1, fixture.httpSends.get())
            assertTrue(directory.listFiles().orEmpty().isEmpty())
        }
    }

    @Test fun `mixed public and private answers reject the whole set before any socket`() {
        val addresses = listOf(InetAddress.getByName("8.8.8.8"), InetAddress.getByName("10.0.0.1"))
        HttpsFixture("subscription.example", addresses = addresses).use { fixture ->
            val uploader = Upload()
            val directory = Files.createTempDirectory("subscription-mixed-dns").toFile()
            AndroidProfileSubscriptionFetcher(directory, { fixture.network }, uploader).use { fetcher ->
                val error = assertThrows(AndroidSubscriptionDownloadException::class.java) {
                    fetcher.fetch(request("https://subscription.example/feed?token=fixture"))
                }
                assertEquals(AndroidSubscriptionDownloadPhase.ADDRESS_POLICY, error.phase)
            }
            assertNull(uploader.body)
            assertTrue(fixture.socketDestinations.isEmpty())
            assertTrue(fixture.callTimeouts.isEmpty())
            assertEquals(0, fixture.server.requestCount)
            assertTrue(directory.listFiles().orEmpty().isEmpty())
        }
    }

    @Test fun `retryable HTTP statuses cannot trigger a second HTTP send`() {
        listOf(408, 503).forEach { status ->
            HttpsFixture("subscription.example", firstResponse = MockResponse()
                .setResponseCode(status).setHeader("Retry-After", "0").setBody("retry forbidden")).use { fixture ->
                // A broken resend guard would consume this response and return success.
                fixture.server.enqueue(MockResponse().setBody("proxies: []\n"))
                val uploader = Upload()
                val directory = Files.createTempDirectory("subscription-http-no-replay").toFile()
                AndroidProfileSubscriptionFetcher(directory, { fixture.network }, uploader).use { fetcher ->
                    val error = assertThrows(AndroidSubscriptionDownloadException::class.java) {
                        fetcher.fetch(request("https://subscription.example/feed?token=fixture"))
                    }
                    assertEquals(if (status == 503) AndroidSubscriptionDownloadPhase.RESPONSE_HEADERS else AndroidSubscriptionDownloadPhase.HTTP_TRANSPORT, error.phase)
                    assertEquals(listOf(if (status == 503) AndroidSubscriptionFailureType.HTTP_SERVER_ERROR else AndroidSubscriptionFailureType.PROTOCOL), error.failureTypes)
                }
                assertEquals(1, fixture.server.requestCount)
                assertEquals(1, fixture.httpSends.get())
                assertTrue(fixture.transportFailure is ProtocolException)
                assertNull(uploader.body)
                assertTrue(directory.listFiles().orEmpty().isEmpty())
            }
        }
    }

    @Test fun `I O failure after request headers cannot send GET on an alternate route`() {
        val addresses = listOf(InetAddress.getByName("8.8.8.8"), InetAddress.getByName("8.8.4.4"))
        HttpsFixture("subscription.example", addresses = addresses,
            firstResponse = MockResponse().setSocketPolicy(SocketPolicy.DISCONNECT_AFTER_REQUEST)).use { fixture ->
            fixture.server.enqueue(MockResponse().setBody("proxies: []\n"))
            val uploader = Upload()
            val directory = Files.createTempDirectory("subscription-disconnect-no-replay").toFile()
            AndroidProfileSubscriptionFetcher(directory, { fixture.network }, uploader).use { fetcher ->
                assertThrows(AndroidSubscriptionDownloadException::class.java) {
                    fetcher.fetch(request("https://subscription.example/feed?token=fixture"))
                }
            }
            assertEquals(1, fixture.server.requestCount)
            assertEquals(1, fixture.httpSends.get())
            assertNull(uploader.body)
            assertTrue(directory.listFiles().orEmpty().isEmpty())
        }
    }

    @Test fun `partial response body fails and closes staging without another route or upload`() {
        val addresses = listOf(InetAddress.getByName("8.8.8.8"), InetAddress.getByName("8.8.4.4"))
        HttpsFixture("subscription.example", addresses = addresses,
            firstResponse = MockResponse().setBody("x".repeat(8192))
                .setSocketPolicy(SocketPolicy.DISCONNECT_DURING_RESPONSE_BODY)).use { fixture ->
            fixture.server.enqueue(MockResponse().setBody("proxies: []\n"))
            val uploader = Upload()
            val directory = Files.createTempDirectory("subscription-partial-no-replay").toFile()
            AndroidProfileSubscriptionFetcher(directory, { fixture.network }, uploader).use { fetcher ->
                val error = assertThrows(AndroidSubscriptionDownloadException::class.java) {
                    fetcher.fetch(request("https://subscription.example/feed?token=fixture"))
                }
                assertEquals(AndroidSubscriptionDownloadPhase.READ_BODY, error.phase)
            }
            assertEquals(1, fixture.socketDestinations.size)
            assertEquals(1, fixture.server.requestCount)
            assertEquals(1, fixture.httpSends.get())
            assertNull(uploader.body)
            assertTrue(directory.listFiles().orEmpty().isEmpty())
        }
    }

    @Test fun `independent explicit calls each receive their own one-send fence`() {
        HttpsFixture("subscription.example").use { fixture ->
            fixture.server.enqueue(MockResponse().setBody("second report"))
            val client = fixture.client(2_000)
            repeat(2) {
                client.newCall(Request.Builder().url("https://subscription.example/feed").build())
                    .execute().use { response ->
                        assertEquals(200, response.code)
                        requireNotNull(response.body).bytes()
                    }
            }
            assertEquals(2, fixture.server.requestCount)
            assertEquals(2, fixture.httpSends.get())
        }
    }

    @Test fun `call cancellation during response wait never attempts another HTTP send`() {
        val addresses = listOf(InetAddress.getByName("8.8.8.8"), InetAddress.getByName("8.8.4.4"))
        HttpsFixture("subscription.example", addresses = addresses,
            firstResponse = MockResponse().setHeadersDelay(3, TimeUnit.SECONDS)
                .setBody("proxies: []\n")).use { fixture ->
            val executor = Executors.newSingleThreadExecutor()
            val call = fixture.client(2_000).newCall(Request.Builder()
                .url("https://subscription.example/feed?token=fixture").build())
            try {
                val result = executor.submit<Unit> { call.execute().use { error("cancelled call returned a response") } }
                assertNotNull(fixture.server.takeRequest(2, TimeUnit.SECONDS))
                call.cancel()
                val failure = assertThrows(ExecutionException::class.java) { result.get(2, TimeUnit.SECONDS) }
                assertTrue(failure.cause is IOException)
                assertTrue(call.isCanceled())
                assertEquals(1, fixture.server.requestCount)
                assertEquals(1, fixture.httpSends.get())
            } finally {
                call.cancel()
                executor.shutdownNow()
            }
        }
    }

    @Test fun `trusted TLS certificate for a different hostname is rejected before upload`() {
        HttpsFixture("different.example").use { fixture ->
            val uploader = Upload()
            val directory = Files.createTempDirectory("subscription-wrong-tls-host").toFile()
            AndroidProfileSubscriptionFetcher(directory, { fixture.network }, uploader).use { fetcher ->
                val error = assertThrows(IllegalStateException::class.java) {
                    fetcher.fetch(request("https://subscription.example/feed?token=fixture"))
                }
                assertFalse(error.message.orEmpty().contains("subscription.example"))
                assertFalse(error.message.orEmpty().contains("fixture"))
                assertNull(error.cause)
                assertTrue(error is AndroidSubscriptionDownloadException)
                assertEquals(AndroidSubscriptionDownloadPhase.HTTP_TRANSPORT, (error as AndroidSubscriptionDownloadException).phase)
                assertEquals(listOf(AndroidSubscriptionFailureType.TLS_PEER), error.failureTypes)
            }
            assertNull(uploader.body)
            assertTrue(fixture.transportFailure is SSLPeerUnverifiedException)
            assertEquals(0, fixture.server.requestCount)
            assertTrue(directory.listFiles().orEmpty().isEmpty())
        }
    }

    @Test fun validatedNetworksOutrankUnvalidatedOnesAndPreferTheExactLiveUnderlay() {
        val wifi = AndroidSubscriptionNetworkCandidate(1, false)
        val mobile = AndroidSubscriptionNetworkCandidate(2, true)
        val ethernet = AndroidSubscriptionNetworkCandidate(3, true)
        val candidates = listOf(wifi, mobile, ethernet)
        assertEquals(2L, selectSubscriptionNetwork(candidates, wifi.handle, wifi.handle, false))
        assertEquals(3L, selectSubscriptionNetwork(candidates, ethernet.handle, mobile.handle, false))
        assertEquals(3L, selectSubscriptionNetwork(candidates, 999, ethernet.handle, false))
        assertEquals(1L, selectSubscriptionNetwork(listOf(wifi), null, null, false))
        val unvalidated = listOf(wifi, mobile.copy(validatedInternet = false))
        assertEquals(2L, selectSubscriptionNetwork(unvalidated, 2, 1, false))
        assertNull(selectSubscriptionNetwork(unvalidated, null, null, true))
        assertNull(selectSubscriptionNetwork(emptyList(), 1, 1, false))
    }

    @Test fun isolatedTrustedWifiOwnsLanDownloadsWhileValidatedEthernetOwnsPublicDownloads() {
        val wifi = AndroidSubscriptionNetworkCandidate(1, false)
        val ethernet = AndroidSubscriptionNetworkCandidate(2, true)
        val networks = listOf(ethernet, wifi)
        assertEquals(wifi.handle, selectSubscriptionNetwork(networks, wifi.handle, ethernet.handle, true))
        assertEquals(wifi.handle, selectSubscriptionNetwork(networks, null, wifi.handle, true))
        assertNull(selectSubscriptionNetwork(networks, null, null, true))
        assertEquals(ethernet.handle, selectSubscriptionNetwork(networks, wifi.handle, wifi.handle, false))
    }

    private fun gzip(bytes: ByteArray) = ByteArrayOutputStream().also { buffer ->
        GZIPOutputStream(buffer).use { it.write(bytes) }
    }.toByteArray()

    @Test fun gzipHashesAndUploadsOnlyBoundedDecodedBytes() {
        val max = AndroidProfileSubscriptionFetcher.MAX_CONTENT_BYTES.toInt()
        val exact = ByteArray(max).also { java.util.Random(42).nextBytes(it) }
        val compressed = gzip(exact)
        assertTrue(compressed.size > max) // The bound applies to the decoded content.
        val request = request("https://fixture.test/feed")
        for ((body, encoding, valid) in listOf(
            Triple(compressed, "GZip", true),
            Triple(gzip(ByteArray(max * 8)), "gzip", false),
            Triple(compressed.copyOf(compressed.size - 2), "gzip", false),
            Triple(gzip(byteArrayOf(1)), "br", false),
        )) {
            val connection = Connection(200, body, encoding = encoding)
            val uploader = Upload()
            val directory = Files.createTempDirectory("subscription-gzip").toFile()
            AndroidProfileSubscriptionFetcher(directory, { network(connection) }, uploader).use { fetcher ->
                if (valid) {
                    val response = fetcher.fetch(request)
                    assertArrayEquals(exact, uploader.body)
                    assertEquals(subscriptionSHA256(exact), response.lease.descriptor.contentSha256)
                } else {
                    assertThrows(AndroidSubscriptionDownloadException::class.java) { fetcher.fetch(request) }
                    assertNull(uploader.body)
                }
            }
            assertTrue(connection.closed)
            assertTrue(directory.listFiles().orEmpty().isEmpty())
        }
    }

    @Test fun segmentedGzipMembersMustAllValidateWithinOneDecodedByteLimitBeforeUpload() {
        val first = "proxies: []\n".toByteArray()
        val rules = "rules:\n  - MATCH,DIRECT\n".toByteArray()
        val prefix = gzip(first)
        val last = gzip(rules)
        val header = last.copyOf(10).apply { this[3] = 0x1e } +
            byteArrayOf(2, 0, 11, 12) + "profile\u0000rules\u0000".toByteArray()
        val headerCrc = java.util.zip.CRC32().apply { update(header) }.value
        val extended = header + byteArrayOf(headerCrc.toByte(), (headerCrc shr 8).toByte()) +
            last.copyOfRange(10, last.size)
        val room = AndroidProfileSubscriptionFetcher.MAX_CONTENT_BYTES.toInt() - first.size
        val directory = Files.createTempDirectory("subscription-members").toFile()
        for ((tail, expected) in listOf(
            last to first + rules,
            extended to first + rules,
            extended.clone().apply { this[header.size] = (this[header.size].toInt() xor 1).toByte() } to null,
            gzip(byteArrayOf()) + last to first + rules,
            gzip(ByteArray(room)) to first + ByteArray(room),
            gzip(ByteArray(room + 1)) to null,
            last.copyOf(last.size - 1) to null,
            last.clone().apply { this[size - 8] = (this[size - 8].toInt() xor 1).toByte() } to null,
            last.clone().apply { this[size - 4] = (this[size - 4].toInt() xor 1).toByte() } to null,
            last + byteArrayOf(0) to null,
        )) {
            val connection = Connection(200, prefix + tail, declared = -1, encoding = "gzip", firstChunkBytes = prefix.size)
            val upload = Upload()
            AndroidProfileSubscriptionFetcher(directory, { network(connection) }, upload).use { fetcher ->
                val request = request("https://fixture.test/feed")
                if (expected != null) {
                    val result = fetcher.fetch(request)
                    assertArrayEquals(expected, upload.body)
                    assertEquals(subscriptionSHA256(expected), result.lease.descriptor.contentSha256)
                } else {
                    assertThrows(AndroidSubscriptionDownloadException::class.java) { fetcher.fetch(request) }
                    assertNull(upload.body)
                }
            }
            assertTrue(connection.closed)
            assertTrue(directory.listFiles().orEmpty().isEmpty())
        }
    }

    @Test fun httpStatusMetadataContainsOnlyFixedFailureClasses() {
        val directory = Files.createTempDirectory("subscription-http-classes").toFile()
        for ((status, expected) in mapOf(401 to "HTTP_AUTH", 403 to "HTTP_AUTH", 404 to "HTTP_NOT_FOUND",
            410 to "HTTP_NOT_FOUND", 429 to "HTTP_RATE_LIMITED", 500 to "HTTP_SERVER_ERROR", 599 to "HTTP_SERVER_ERROR")) {
            val connection = Connection(status, "private-body".toByteArray())
            val uploader = Upload()
            AndroidProfileSubscriptionFetcher(directory, { network(connection) }, uploader).use { fetcher ->
                val failure = assertThrows(AndroidSubscriptionDownloadException::class.java) {
                    fetcher.fetch(request("https://fixture.test/feed?token=private-url"))
                }
                assertEquals(mapOf("subscription_failure_phase" to "RESPONSE_HEADERS", "subscription_failure_types" to expected), failure.safeMetadata())
                assertNull(failure.cause)
                assertFalse(failure.message.contains("private"))
            }
            assertTrue(connection.closed)
            assertNull(uploader.body)
        }
    }

    private class Upload : AndroidProfileContentUploader {
        var body: ByteArray? = null
        override fun upload(staged: AndroidStagedProfileFileActivityResult): AndroidPickedProfileFileActivityResult {
            body = staged.stagedFile.readBytes()
            return uploaded(staged)
        }
    }

    private class Connection(private val status: Int, private val body: ByteArray, private val location: String? = null, private val declared: Long = body.size.toLong(), private val encoding: String? = null, private val firstChunkBytes: Int = body.size) {
        var closed = false
        fun response(request: Request): Response {
            val source = object : ForwardingSource(Buffer().write(body)) {
                private var firstRemaining = firstChunkBytes.toLong()
                override fun read(sink: Buffer, byteCount: Long): Long {
                    if (firstRemaining <= 0) return super.read(sink, byteCount)
                    val count = super.read(sink, minOf(byteCount, firstRemaining))
                    firstRemaining -= count
                    return count
                }
                override fun close() { closed = true; super.close() }
            }.buffer()
            return Response.Builder().request(request).protocol(Protocol.HTTP_1_1).code(status).message("fixture")
                .apply { location?.let { header("Location", it) } }
                .apply { encoding?.let { header("Content-Encoding", it) } }
                .body(object : ResponseBody() {
                    override fun contentType(): MediaType? = null
                    override fun contentLength() = declared
                    override fun source(): BufferedSource = source
                }).build()
        }
    }

    private class HttpsFixture(
        certificateHost: String,
        private val addresses: List<InetAddress> = listOf(InetAddress.getByName("8.8.8.8")),
        private val failFirstConnect: Boolean = false,
        private val stallFirstTls: Boolean = false,
        private val transportTimeoutMs: Int? = null,
        firstResponse: MockResponse = MockResponse().setBody("proxies: []\n"),
    ) : AutoCloseable {
        val server = MockWebServer()
        val tlsBlackhole = if (stallFirstTls) MockWebServer() else null
        val rawSockets = CopyOnWriteArrayList<Socket>()
        val sni = CopyOnWriteArrayList<String>()
        val resolved = CopyOnWriteArrayList<String>()
        val socketDestinations = CopyOnWriteArrayList<InetSocketAddress>()
        val connectTimeouts = CopyOnWriteArrayList<Int>()
        val callTimeouts = CopyOnWriteArrayList<Int>()
        val httpSends = java.util.concurrent.atomic.AtomicInteger()
        private lateinit var sockets: SocketFactory
        @Volatile var transportFailure: Exception? = null
        private val certificate = HeldCertificate.Builder().addSubjectAlternativeName(certificateHost).build()
        private val serverTLS = HandshakeCertificates.Builder().heldCertificate(certificate).build()
        private val clientTLS = HandshakeCertificates.Builder().addTrustedCertificate(certificate.certificate).build()
        val network: AndroidSubscriptionNetwork

        init {
            server.protocols = listOf(Protocol.HTTP_1_1)
            server.useHttps(RecordingSniSocketFactory(serverTLS.sslSocketFactory(), sni), false)
            server.enqueue(firstResponse)
            server.start(InetAddress.getByAddress(byteArrayOf(127, 0, 0, 1)), 0)
            tlsBlackhole?.apply {
                enqueue(MockResponse().setSocketPolicy(SocketPolicy.STALL_SOCKET_AT_START))
                start(InetAddress.getByAddress(byteArrayOf(127, 0, 0, 1)), 0)
            }
            sockets = object : SocketFactory() {
                override fun createSocket(): Socket = object : Socket() {
                    override fun connect(endpoint: SocketAddress, timeout: Int) {
                        // Model the chosen physical Network in a loopback-only fixture.
                        // Production still sees and validates a public DNS result.
                        val checked = endpoint as InetSocketAddress
                        check(!checked.isUnresolved)
                        socketDestinations += checked
                        connectTimeouts += timeout
                        if (failFirstConnect && socketDestinations.size == 1) {
                            throw ConnectException("controlled first route unavailable")
                        }
                        val port = if (stallFirstTls && socketDestinations.size == 1) requireNotNull(tlsBlackhole).port else server.port
                        super.connect(InetSocketAddress(InetAddress.getByAddress(byteArrayOf(127, 0, 0, 1)), port), timeout)
                    }
                }.also { rawSockets += it }
                override fun createSocket(host: String, port: Int): Socket = error("expected an unconnected Network socket")
                override fun createSocket(host: String, port: Int, local: InetAddress, localPort: Int): Socket = error("expected an unconnected Network socket")
                override fun createSocket(address: InetAddress, port: Int): Socket = error("expected an unconnected Network socket")
                override fun createSocket(address: InetAddress, port: Int, local: InetAddress, localPort: Int): Socket = error("expected an unconnected Network socket")
            }
            network = object : AndroidSubscriptionNetwork {
                override fun resolve(host: String): List<InetAddress> {
                    resolved += host
                    return addresses
                }
                override fun execute(request: Request, checkedAddresses: List<InetAddress>, timeoutMs: Int): Response = try {
                    val effectiveTimeout = minOf(timeoutMs, transportTimeoutMs ?: timeoutMs)
                    callTimeouts += effectiveTimeout
                    configuredClient(request.url.host, checkedAddresses, effectiveTimeout).newCall(request).execute()
                } catch (failure: Exception) {
                    transportFailure = failure
                    throw failure
                }
            }
        }

        fun client(timeoutMs: Int) = configuredClient("subscription.example", addresses, timeoutMs)

        private fun configuredClient(host: String, checkedAddresses: List<InetAddress>, timeoutMs: Int): okhttp3.OkHttpClient {
            val bounded = subscriptionHttpClient(sockets, host, checkedAddresses, timeoutMs)
            return bounded.newBuilder()
                // Keep the production handshake wrapper around this fixture's test trust.
                .sslSocketFactory(SubscriptionHandshakeSocketFactory(clientTLS.sslSocketFactory(), bounded.connectTimeoutMillis), clientTLS.trustManager)
                .eventListener(object : okhttp3.EventListener() {
                    override fun requestHeadersStart(call: okhttp3.Call) { httpSends.incrementAndGet() }
                })
                .build()
        }

        override fun close() { try { server.close() } finally { tlsBlackhole?.close() } }
    }

    private class RecordingSniSocketFactory(private val delegate: SSLSocketFactory, private val names: MutableList<String>) : SSLSocketFactory() {
        private fun configure(socket: Socket): Socket = socket.also {
            val ssl = it as SSLSocket
            ssl.sslParameters = ssl.sslParameters.apply {
                sniMatchers = listOf(object : SNIMatcher(0) {
                    override fun matches(serverName: SNIServerName): Boolean {
                        names += (serverName as SNIHostName).asciiName
                        return true
                    }
                })
            }
        }
        override fun getDefaultCipherSuites(): Array<String> = delegate.defaultCipherSuites
        override fun getSupportedCipherSuites(): Array<String> = delegate.supportedCipherSuites
        override fun createSocket(): Socket = configure(delegate.createSocket())
        override fun createSocket(socket: Socket, host: String, port: Int, close: Boolean): Socket = configure(delegate.createSocket(socket, host, port, close))
        override fun createSocket(host: String, port: Int): Socket = configure(delegate.createSocket(host, port))
        override fun createSocket(host: String, port: Int, local: InetAddress, localPort: Int): Socket = configure(delegate.createSocket(host, port, local, localPort))
        override fun createSocket(address: InetAddress, port: Int): Socket = configure(delegate.createSocket(address, port))
        override fun createSocket(address: InetAddress, port: Int, local: InetAddress, localPort: Int): Socket = configure(delegate.createSocket(address, port, local, localPort))
    }

    companion object {
        private fun request(url: String) = FetchProfileSubscriptionRequest.newBuilder().setUrl(url).setExpectedUrlSha256(subscriptionSHA256(url.toByteArray())).build()
        private fun network(connection: Connection) = object : AndroidSubscriptionNetwork {
            override fun resolve(host: String) = listOf(InetAddress.getByName("8.8.8.8"))
            override fun execute(request: Request, checkedAddresses: List<InetAddress>, timeoutMs: Int): Response = connection.response(request)
        }
        private fun uploaded(staged: AndroidStagedProfileFileActivityResult): AndroidPickedProfileFileActivityResult = AndroidPickedProfileFileActivityResult("subscription.yaml", ProfileContentLease.newBuilder()
            .setOpaqueToken("fixture-lease").setCreatedUnixMs(1000).setExpiresUnixMs(2000).setDescriptor(ProfileContentDescriptor.newBuilder()
                .setContentSizeBytes(staged.contentSizeBytes).setContentSha256(staged.contentSha256)).build())
    }
}

package app.netpilot.android

import app.netpilot.contract.v1.RuntimeRouteSource
import app.netpilot.contract.v1.RuntimeRouteChangeReason
import app.netpilot.contract.v1.RuntimeTLSRaceSkip
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import java.text.SimpleDateFormat
import java.util.Locale
import java.util.concurrent.CountDownLatch
import java.util.concurrent.FutureTask
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger

class MihomoConnectionsSnapshotClientTest {
    @Test
    fun `closes exactly one connection over authenticated loopback delete`() {
        lateinit var connection: CloseResponse
        val client = MihomoConnectionsSnapshotClient(8765, CLOSE_SECRET) { url ->
            CloseResponse(url, HttpURLConnection.HTTP_NO_CONTENT).also { connection = it }
        }
        assertEquals(AndroidConnectionCloseResult.Closed, client.closeConnection(TRACKER_ID))
        assertEquals("http://127.0.0.1:8765/connections/$TRACKER_ID", connection.url.toExternalForm())
        assertEquals("DELETE", connection.requestMethod)
        assertEquals("Bearer $CLOSE_SECRET", connection.getRequestProperty("Authorization"))
        assertFalse(connection.instanceFollowRedirects)
        assertEquals(1_000, connection.connectTimeout)
        assertEquals(1_000, connection.readTimeout)
        assertTrue(connection.disconnected)
    }

    @Test
    fun `rejects malformed tracker ids and controller credentials before opening a connection`() {
        val untouched: (URL) -> HttpURLConnection = { error("invalid request reached transport") }
        val client = MihomoConnectionsSnapshotClient(8765, CLOSE_SECRET, untouched)
        for (id in listOf("", "$TRACKER_ID/", "..", "%2e%2e", "$TRACKER_ID?extra=true", "$TRACKER_ID\n",
            "connection-" + "a".repeat(64), "a".repeat(1024))) {
            assertEquals(AndroidConnectionCloseResult.Failed, client.closeConnection(id))
        }
        assertEquals(AndroidConnectionCloseResult.Failed,
            MihomoConnectionsSnapshotClient(0, CLOSE_SECRET, untouched).closeConnection(TRACKER_ID))
        assertEquals(AndroidConnectionCloseResult.Failed,
            MihomoConnectionsSnapshotClient(8765, "", untouched).closeConnection(TRACKER_ID))
    }

    @Test
    fun `missing tracker is already closed while server errors redirects and I O failures never confirm closure`() {
        for (status in listOf(200, 302, 401, 404, 500, -1)) {
            lateinit var connection: CloseResponse
            val client = MihomoConnectionsSnapshotClient(8765, CLOSE_SECRET) { url ->
                CloseResponse(url, status).also { connection = it }
            }
            val expected = if (status == 404) AndroidConnectionCloseResult.AlreadyClosed else AndroidConnectionCloseResult.Failed
            assertEquals(expected, client.closeConnection(TRACKER_ID))
            assertTrue(connection.disconnected)
        }
    }

    @Test fun `bulk close preserves native counts and rejects inconsistent results`() {
        fun decode(status: String, closed: Int, failed: Int) = AndroidCloseAllConnectionsResult.decode(
            JSONObject().put("status", status).put("closedCount", closed).put("failedCount", failed).toString(),
        )
        for (result in listOf(AndroidCloseAllConnectionsResult("closed", 0, 0),
            AndroidCloseAllConnectionsResult("partial", 2, 3), AndroidCloseAllConnectionsResult("error", 0, 2))) {
            assertEquals(result, decode(result.status, result.closedCount, result.failedCount))
        }
        assertEquals(AndroidCloseAllConnectionsResult.Error, decode("closed", 2, 1))
        assertEquals(AndroidCloseAllConnectionsResult.Error, decode("partial", 0, 1))
        assertEquals(AndroidCloseAllConnectionsResult("partial", 0, 0, 3), AndroidCloseAllConnectionsResult.decode(
            """{"status":"partial","closedCount":0,"failedCount":0,"pendingCount":3}"""))
        assertEquals(AndroidCloseAllConnectionsResult.Error, AndroidCloseAllConnectionsResult.decode("{}"))
    }

    private class CloseResponse(url: URL, private val status: Int) : HttpURLConnection(url) {
        var disconnected = false
            private set
        override fun connect() = Unit
        override fun usingProxy() = false
        override fun disconnect() { disconnected = true }
        override fun getResponseCode(): Int = if (status < 0) throw IOException("timeout") else status
    }

    @Test
    fun `poll forwards the original presentation even if publication changes while reading native`() {
        val first = RuntimeRoutePresentation(custodyBuilt().expectation, CUSTODY_WIFI, 1L, 10_000L)
        var live = first
        var captured: RuntimeRoutePresentation? = null
        lateinit var client: MihomoRuntimeCommandClientConnection
        client = MihomoRuntimeCommandClientConnection(
            handler = object : RuntimeConnectionSnapshotHandler {
                override fun connected() {}
                override fun disconnected(message: String) = throw AssertionError(message)
                override fun currentPresentation() = live
                override fun writeConnectionSnapshots(
                    snapshots: List<RuntimeConnectionSnapshot>,
                    presentation: RuntimeRoutePresentation?,
                ) {
                    captured = presentation
                    client.disconnect()
                }
            },
            connectionsDeltaJSON = {
                live = RuntimeRoutePresentation(first.expectation, CUSTODY_WIFI, 2L, 10_000L)
                mihomoTestFrame(1)
            },
        )
        client.connect()
        assertTrue(first === captured)
    }

    @Test
    fun `disconnect releases a parked empty poller without an extra read or error`() {
        val waiting = CountDownLatch(1)
        val closed = CountDownLatch(1)
        val secondRead = CountDownLatch(1)
        val reads = AtomicInteger()
        val client = MihomoRuntimeCommandClientConnection(
            handler = object : RuntimeConnectionSnapshotHandler {
                override fun connected() {}
                override fun disconnected(message: String) = throw AssertionError(message)
                override fun writeConnectionSnapshots(snapshots: List<RuntimeConnectionSnapshot>, presentation: RuntimeRoutePresentation?) {}
            },
            connectionsDeltaJSON = {
                if (reads.incrementAndGet() > 1) secondRead.countDown()
                mihomoTestFrame(1)
            },
            pollIntervalMs = 2L,
            idle = object : MihomoConnectionIdleWait {
                override fun arm() = true
                override fun disarm() {}
                override fun close() = closed.countDown()
                override fun awaitActivity() {
                    waiting.countDown()
                    check(closed.await(5, TimeUnit.SECONDS))
                }
            },
        )
        val done = FutureTask { client.connect() }
        Thread(done).start()
        try {
            assertTrue(waiting.await(5, TimeUnit.SECONDS))
            assertFalse(secondRead.await(60, TimeUnit.MILLISECONDS))
        } finally {
            client.disconnect()
        }
        done.get(5, TimeUnit.SECONDS)
        assertEquals(1, reads.get())
    }

    @Test
    fun `empty cursor waits for activity while live rows and retained retries keep polling`() {
        val frames = listOf(mihomoTestFrame(1),
            mihomoTestFrame(2, """{"connections":[{"id":"flow"}]}"""),
            mihomoTestFrame(3, """{"connections":[{"id":"flow","closedAt":"now"}]}"""), "", "")
        val waits = mutableListOf<Int>()
        var reads = 0
        lateinit var client: MihomoRuntimeCommandClientConnection
        client = MihomoRuntimeCommandClientConnection(
            handler = object : RuntimeConnectionSnapshotHandler {
                override fun connected() {}
                override fun disconnected(message: String) = throw AssertionError(message)
                override fun writeConnectionSnapshots(snapshots: List<RuntimeConnectionSnapshot>, presentation: RuntimeRoutePresentation?) {}
                override fun hasPendingConnectionRetry() = reads == 4
            },
            connectionsDeltaJSON = { frames[reads++] },
            pollIntervalMs = 1L,
            idle = object : MihomoConnectionIdleWait {
                override fun arm() = true
                override fun disarm() {}
                override fun close() {}
                override fun awaitActivity() {
                    waits += reads
                    if (reads == frames.size) client.disconnect()
                }
            },
        )
        client.connect()
        assertEquals(listOf(1, 5), waits)
    }

    @Test
    fun `distinct flow timestamps reuse two cursor-local formatters`() {
        var formats = 0
        val parser = MihomoTimestampParser {
            formats++
            SimpleDateFormat(it, Locale.ROOT)
        }
        assertEquals(0, formats)
        repeat(120) { index ->
            val seconds = (index % 60).toString().padStart(2, '0')
            val fraction = if (index < 60) "" else ".123456789"
            val expected = 1_784_192_400_000L + index % 60 * 1000L + if (index < 60) 0L else 123L
            assertEquals(expected, parser.parseWithFallback("2026-07-16T17:00:$seconds${fraction}+08:00", 1L))
            assertEquals(2L, parser.parseWithFallback("invalid", 2L))
        }
        assertEquals(2, formats)
    }

    @Test
    fun `node totals detach a whole validated map including the empty snapshot`() {
        val rows = JSONObject()
        val root = JSONObject().put("nodeTraffic", rows)
        assertEquals(emptyMap<String, AndroidNodeTraffic>(), parseMihomoNodeTraffic(root))
        repeat(128) { rows.put("node-$it", JSONObject().put("upload", it).put("download", it + 1)) }
        val published = checkNotNull(parseMihomoNodeTraffic(root))
        rows.getJSONObject("node-127").put("upload", -1)
        assertEquals(null, parseMihomoNodeTraffic(root))
        assertEquals(128, published.size)
        assertEquals(AndroidNodeTraffic(127, 128), published["node-127"])
    }

    @Test
    fun `session node traffic remains present even without any connections`() {
        val root = JSONObject().put("connections", JSONArray()).put("nodeTraffic", JSONObject().put(
            "Edge", JSONObject().put("upload", 15L).put("download", 90L),
        ))
        assertTrue(parseMihomoConnections(root.toString(), 100L).isEmpty())
        assertEquals(mapOf("Edge" to AndroidNodeTraffic(15L, 90L)), parseMihomoNodeTraffic(root))
        assertEquals(emptyMap<String, AndroidNodeTraffic>(), parseMihomoNodeTraffic(
            JSONObject().put("nodeTraffic", JSONObject()),
        ))
        assertEquals(null, parseMihomoNodeTraffic(JSONObject()))
    }

    @Test
    fun `only verified TUN owners enter connection presentation`() {
        val metadata = JSONObject().put("type", "Tun").put("uid", 10423).put("process", "org.browser.app")
        val row = JSONObject().put("id", "flow-a").put("metadata", metadata)
        val payload = JSONObject().put("connections", JSONArray().put(row))
        fun snapshot() = parseMihomoConnections(payload.toString(), 100L).single()
        assertEquals(null, snapshot().appOwner)
        row.put("androidOwnerVerified", true)
        val verified = snapshot()
        assertEquals(AndroidLiveConnectionOwner(10423, "org.browser.app"), verified.appOwner)
        assertEquals(RuntimeConnectionEventMapper.observationID("profile-a", verified),
            RuntimeConnectionEventMapper.lifecycleObservation("profile-a", verified, false, 100L).id)
        metadata.put("process", "/path/to/executable")
        assertEquals(AndroidLiveConnectionOwner(10423, null), snapshot().appOwner)
        row.put("androidOwnerVerified", "true")
        assertEquals(null, snapshot().appOwner)
        row.put("androidOwnerVerified", true)
        metadata.put("uid", 4_294_977_719L)
        assertEquals(null, snapshot().appOwner)
        metadata.put("uid", 10423)
        metadata.put("type", "Socks5")
        assertEquals(null, snapshot().appOwner)
    }

    private fun ownerRow(id: String, port: Int, network: String = "tcp", type: String = "Tun") =
        JSONObject().put("id", id).put("rule", "DomainSuffix").put("rulePayload", "example.org").put(
            "metadata", JSONObject().put("type", type).put("network", network)
                .put("sourceIP", "10.0.0.2").put("sourcePort", port.toString())
                .put("routeTargetOriginalIP", "198.18.0.1").put("destinationPort", "443")
                .put("host", "www.example.org").put("destinationIP", "203.0.113.7")
                .put("uid", 9999).put("process", "org.unverified.app"),
        )

    private fun ownerSnapshots(rows: List<JSONObject>) = parseMihomoConnections(
        JSONObject().put("connections", JSONArray(rows)).toString(), 100L,
    )

    @Test
    fun `ordinary domain and match rules resolve active TUN owners on inspection using the original tuple`() {
        val rows = ownerSnapshots(listOf(
            ownerRow("browser", 42000),
            ownerRow("shared", 42001, network = "udp").put("rule", "Match"),
            ownerRow("lan", 42002, type = "HTTP"),
            ownerRow("socks", 42003, type = "Socks5"),
            ownerRow("ended", 42004).put("closedAt", "2026-01-01T00:00:01Z"),
            ownerRow("missing-ingress", 42005).also { it.getJSONObject("metadata").remove("routeTargetOriginalIP") },
        ))
        val queries = mutableListOf<AndroidConnectionOwnerQuery>()
        val provider = object : AndroidConnectionOwnerProvider {
            override fun lookupUid(query: AndroidConnectionOwnerQuery): Int {
                queries += query
                return if (query.ipProtocol == 6) 10423 else 10424
            }
            override fun packageNamesForUid(uid: Int) = if (uid == 10423) listOf("org.browser.app")
                else listOf("org.shared.one", "org.shared.two")
        }
        assertTrue(rows.all { it.appOwner == null })
        val owners = MihomoLiveConnectionInspection("ordinary", 512).readOwners(rows) { query ->
            AndroidConnectionOwnerResolver.resolve(query, 35, provider = provider)
        }
        assertEquals(setOf(
            AndroidConnectionOwnerQuery(6, "10.0.0.2", 42000, "198.18.0.1", 443),
            AndroidConnectionOwnerQuery(17, "10.0.0.2", 42001, "198.18.0.1", 443),
        ), queries.toSet())
        assertEquals(2, queries.size)
        assertEquals(mapOf(
            RuntimeConnectionEventMapper.observationID("ordinary", rows[0]) to AndroidLiveConnectionOwner(10423, "org.browser.app"),
            RuntimeConnectionEventMapper.observationID("ordinary", rows[1]) to AndroidLiveConnectionOwner(10424, null),
        ), owners)
    }

    @Test
    fun `inspection caps distinct lookups including misses and reuses both successful and failed tuples`() {
        val rows = ownerSnapshots((1..40).map { ownerRow("flow-$it", 42000 + it) } + listOf(
            ownerRow("duplicate-hit", 42040), ownerRow("duplicate-miss", 42039),
            ownerRow("verified", 42080).put("androidOwnerVerified", true),
        ))
        val lookups = mutableListOf<Int>()
        val owners = MihomoLiveConnectionInspection("ordinary", 512).readOwners(rows) { query ->
            lookups += query.sourcePort
            if (query.sourcePort == 42039) error("owner unavailable")
            AndroidConnectionOwnerResolution(10423, listOf("org.browser.app"))
        }
        assertEquals(32, lookups.size)
        assertEquals((42009..42040).toSet(), lookups.toSet())
        assertEquals(AndroidLiveConnectionOwner(9999, "org.unverified.app"),
            owners[RuntimeConnectionEventMapper.observationID("ordinary", rows.last())])
        assertEquals(33, owners.size) // 31 unique successes, one duplicate, one native owner.
    }

    @Test
    fun `recently displayed tracker still reaches the close endpoint after it leaves the monitor`() {
        val inspection = MihomoLiveConnectionInspection("ordinary", trackerLimit = 1)
        val row = ownerSnapshots(listOf(ownerRow(TRACKER_ID, 42001))).single()
        val observationId = RuntimeConnectionEventMapper.observationID("ordinary", row)
        inspection.readOwners(listOf(row), null)
        inspection.readOwners(emptyList(), null)
        assertEquals(TRACKER_ID, inspection.trackerId(observationId))
        assertEquals(null, inspection.trackerId("unknown"))
        inspection.readOwners(listOf(row.copy(id = "new-tracker")), null)
        assertEquals(null, inspection.trackerId(observationId))
    }

    @Test
    fun `confirmed TCP sniff names the target while native destination and host stay unchanged`() {
        for (destinationIP in listOf("8.8.8.8", "")) {
            val metadata = JSONObject().put("network", "tcp").put("host", "beta.example")
                .put("sniffHost", " alpha.example ").put("routeTargetHostSource", "sniffed")
                .put("routeTargetHostConfidence", "observed").put("destinationIP", destinationIP)
                .put("destinationPort", 34720)
            val raw = JSONObject().put("connections", JSONArray().put(JSONObject().put("id", "sniff-one").put("metadata", metadata)))
            val before = raw.toString()
            val snapshot = parseMihomoConnections(before, 100L).single()
            assertEquals("alpha.example", snapshot.host)
            assertEquals("${destinationIP.ifBlank { "beta.example" }}:34720", snapshot.destination)
            assertEquals("beta.example", metadata.getString("host"))
            assertEquals(" alpha.example ", metadata.getString("sniffHost"))
            assertEquals(before, raw.toString())
        }
    }

    @Test
    fun `confirmed pure IP sniff labels the target without replacing its IP destination`() {
        val metadata = JSONObject().put("network", "tcp").put("host", "")
            .put("sniffHost", "alpha.example").put("routeTargetHostSource", "sniffed")
            .put("routeTargetHostConfidence", "observed").put("destinationIP", "8.8.8.8")
            .put("destinationPort", 34720)
        val raw = JSONObject().put("connections", JSONArray().put(JSONObject().put("id", "pure-ip").put("metadata", metadata)))
        val snapshot = parseMihomoConnections(raw.toString(), 100L).single()
        assertEquals("alpha.example", snapshot.host)
        assertEquals("8.8.8.8:34720", snapshot.destination)
    }

    @Test
    fun `UDP DNS conflicted and unconfirmed raw sniff labels keep the native target`() {
        for ((network, source, confidence) in listOf(
            Triple("udp", "sniffed", "observed"), Triple("tcp", "dns", "observed"),
            Triple("tcp", "sniffed", "conflicted"), Triple("tcp", "", ""),
        )) {
            val metadata = JSONObject().put("network", network).put("host", "beta.example")
                .put("sniffHost", "alpha.example").put("routeTargetHostSource", source)
                .put("routeTargetHostConfidence", confidence)
            val raw = JSONObject().put("connections", JSONArray().put(JSONObject().put("id", "unconfirmed").put("metadata", metadata)))
            assertEquals("beta.example", parseMihomoConnections(raw.toString(), 100L).single().host)
        }
        for (sniffHost in listOf("", "  ", 123, JSONObject(), JSONObject.NULL)) {
            val metadata = JSONObject().put("network", "tcp").put("host", "beta.example")
                .put("sniffHost", sniffHost).put("routeTargetHostSource", "sniffed")
                .put("routeTargetHostConfidence", "observed")
            val raw = JSONObject().put("connections", JSONArray().put(JSONObject().put("id", "invalid-sniff").put("metadata", metadata)))
            assertEquals("beta.example", parseMihomoConnections(raw.toString(), 100L).single().host)
        }
    }

    @Test
    fun `Mihomo chain keeps all hops but attributes traffic to logical outer group`() {
        val snapshot = parseMihomoConnections(
            """
            {
              "connections": [{
                "id": "connection-1",
                "metadata": {
                  "network": "udp",
                  "host": "www.example.com",
                  "destinationIP": "203.0.113.7",
                  "destinationPort": "443",
                  "remoteDestination": "198.51.100.9",
                  "routeResolutionKind": "concrete_rule",
                  "routeResolutionMode": "rule",
                  "routeOriginalAdapter": "AUTO",
                  "routeRuleFingerprint": "sha256:${"a".repeat(64)}",
                  "routePlanRecommendedAdapter": "AUTO",
                  "routePlanSecondaryAdapter": "DIRECT",
                  "routePlanWinnerAdapter": "DIRECT",
                  "routePlanFailedAdapters": ["AUTO"],
                  "routePlanGeneration": 7,
                  "routePlanApplied": true,
                  "routePlanHedged": true
                },
                "upload": 12,
                "download": 34,
                "start": "2026-07-16T09:00:00Z",
                "chains": ["node-hk", "AUTO"],
                "rule": "DOMAIN",
                "rulePayload": "www.example.com"
              }]
            }
            """.trimIndent(),
            nowMs = 99L,
        ).single()

        assertEquals(listOf("node-hk", "AUTO"), snapshot.chain)
        assertEquals("udp", snapshot.network)
        assertEquals("AUTO", snapshot.outbound)
        assertEquals("proxy", snapshot.outboundType)
        assertEquals(12L, snapshot.upload)
        assertEquals(34L, snapshot.download)
        assertEquals("203.0.113.7:443", snapshot.destination)
        assertEquals(443, snapshot.destinationPort)
        assertEquals("concrete_rule", snapshot.routeResolutionKind)
        assertEquals("rule", snapshot.routeResolutionMode)
        assertEquals("AUTO", snapshot.routeOriginalAdapter)
        assertEquals("sha256:${"a".repeat(64)}", snapshot.routeRuleFingerprint)
        assertEquals("AUTO", snapshot.routePlanRecommendedAdapter)
        assertEquals("DIRECT", snapshot.routePlanSecondaryAdapter)
        assertEquals("DIRECT", snapshot.routePlanWinnerAdapter)
        assertEquals(listOf("AUTO"), snapshot.routePlanFailedAdapters)
        assertEquals(7L, snapshot.routePlanGeneration)
        assertTrue(snapshot.routePlanApplied)
        assertTrue(snapshot.routePlanHedged)
    }

    @Test
    fun `DIRECT remains the logical outbound for a single-hop chain`() {
        val snapshot = parseMihomoConnections(
            """{"connections":[{"id":"direct-1","metadata":{"host":"example.com"},"chains":["DIRECT"]}]}""",
            nowMs = 100L,
        ).single()

        assertEquals("DIRECT", snapshot.outbound)
        assertEquals("direct", snapshot.outboundType)
    }

    @Test
    fun `the polling loop forwards deltas and empty retry ticks without resending totals`() {
        val row = """{"connections":[{"id":"live","metadata":{"host":"example.com"},"download":2,"start":"2026-07-16T09:00:00Z"}]}"""
        val changed = row.replace("\"download\":2", "\"download\":9")
        val nodes = JSONObject().put("edge", JSONObject().put("upload", 2).put("download", 9))
        val frames = listOf(
            mihomoTestFrame(1, row),
            "", // idle
            mihomoTestFrame(2, changed, nodes = nodes),
            "", // idle until the native ten-second heartbeat
            mihomoTestFrame(3, changed),
        )
        val tokens = mutableListOf<String>()
        val framesSeen = mutableListOf<List<RuntimeConnectionSnapshot>>()
        val trafficUpdates = mutableListOf<Map<String, AndroidNodeTraffic>?>()
        val errors = mutableListOf<String>()
        var connected = 0
        lateinit var client: MihomoRuntimeCommandClientConnection
        client = MihomoRuntimeCommandClientConnection(
            handler = object : RuntimeConnectionSnapshotHandler {
                override fun connected() { connected++ }
                override fun disconnected(message: String) { errors += message }
                override fun writeSessionNodeTraffic(traffic: Map<String, AndroidNodeTraffic>?) { trafficUpdates += traffic }
                override fun writeConnectionSnapshots(snapshots: List<RuntimeConnectionSnapshot>, presentation: RuntimeRoutePresentation?) {
                    framesSeen += snapshots
                    if (framesSeen.size == frames.size) client.disconnect()
                }
            },
            connectionsDeltaJSON = { token -> frames[tokens.size].also { tokens += token } },
            pollIntervalMs = 1L,
        )
        client.connect()

        assertTrue(errors.toString(), errors.isEmpty())
        assertEquals(1, connected)
        assertEquals(listOf("", "1:1", "1:1", "1:2", "1:2"), tokens)
        assertEquals(listOf("new", null, "active", null, "active"), framesSeen.map { it.singleOrNull()?.state })
        assertEquals(listOf(2L, null, 9L, null, 9L), framesSeen.map { it.singleOrNull()?.download })
        assertEquals(listOf(emptyMap(), mapOf("edge" to AndroidNodeTraffic(2L, 9L))), trafficUpdates)
    }

    @Test
    fun `late delivery of an active poll cannot make the actual close regress`() {
        var now = 2_940L
        val cursor = MihomoConnectionDeltaCursor(nowMs = { now }, parseTimestamp = { value, _ -> value.toLong() })
        fun response(closed: Boolean): String {
            val row = JSONObject().put("id", "fast").put("start", "2860")
                .put("upload", 117).put("download", if (closed) 642 else 0)
                .put("chains", JSONArray().put("DIRECT"))
                .put("metadata", JSONObject().put("network", "tcp").put("host", "site.example"))
            if (closed) row.put("closedAt", "2992")
            return JSONObject().put("connections", JSONArray().put(row)).toString()
        }
        val active = cursor.accept(mihomoTestFrame(1, response(false))).snapshots.single()
        // The monitor queue only drains after this short connection closed.
        now = 3_106L
        val open = RuntimeConnectionEventMapper.lifecycleObservation("p", active, false, now)
        val done = cursor.accept(mihomoTestFrame(2, response(true))).snapshots.single()
        val close = RuntimeConnectionEventMapper.lifecycleObservation("p", done, false, 4_100L)
        assertEquals(open.id, close.id)
        assertEquals(0L, open.downloadBytes)
        assertEquals(642L, close.downloadBytes)
        assertTrue("Core rejects an older terminal receipt", open.observedUnixSeconds <= close.observedUnixSeconds)
        assertEquals(2L, open.observedUnixSeconds)
        assertEquals(2L, close.observedUnixSeconds)
        assertEquals(2L, close.closedUnixSeconds)
    }

    @Test
    fun `poll time precedes decoding but never precedes this socket or a sampled window`() {
        val cursor = MihomoConnectionDeltaCursor(nowMs = { 4_130L }, parseTimestamp = { s, _ -> s.toLong() })
        val sample = """{"connections":[{"id":"one","start":"2731","metadata":{"network":"tcp"},"upload":9}]}"""
        val live = cursor.accept(mihomoTestFrame(1, sample), 2_990L).snapshots.single()
        fun at(value: RuntimeConnectionSnapshot) =
            RuntimeConnectionEventMapper.lifecycleObservation("p", value, false, 5_400L).observedUnixSeconds
        assertEquals(2L, at(live))
        assertEquals(3L, at(live.copy(createdAt = 3_022L)))
        assertEquals(5L, at(live.copy(sampledAt = 9_000L)))
        assertEquals(5L, at(live.copy(sampledAt = 0L)))
        assertEquals(4L, at(live.copy(transferWindows = listOf(
            RuntimeTransferWindow(1, 2_750_000_000L, 4_120_000_000L, 1_370_000_000L, 0, 9, 0, 0, false),
        ))))
    }

    @Test
    fun `full catchup settles missing known connections and publishes new connections`() {
        val cursor = MihomoConnectionDeltaCursor(nowMs = { 2_000L })
        val first = """{"connections":[{"id":"gone","metadata":{"host":"example.com","routeSource":"netpilot"},"upload":7,"download":11,"chains":["node","GROUP"]},{"id":"known"}]}"""
        assertEquals(listOf("new", "new"), cursor.accept(mihomoTestFrame(1, first)).snapshots.map { it.state })

        val caughtUp = cursor.accept(mihomoTestFrame(3, """{"connections":[{"id":"known"},{"id":"fresh"}]}""", full = true))

        assertEquals("1:3", cursor.token)
        assertEquals(listOf("active", "new", "closed"), caughtUp.snapshots.map { it.state })
        val closed = caughtUp.snapshots.last()
        assertEquals("gone", closed.id)
        assertEquals("example.com", closed.host)
        assertEquals("GROUP", closed.outbound)
        assertEquals("netpilot", closed.routeSource)
        assertEquals(7L, closed.upload)
        assertEquals(11L, closed.download)
        assertEquals(2_000L, closed.closedAt)
    }

    @Test
    fun `granted DIRECT fallback survives the native frame and terminal observation`() {
        val grant = "sha256:" + "c".repeat(64)
        val cursor = MihomoConnectionDeltaCursor(nowMs = { 2_000L })
        val snapshot = """{"connections":[{"id":"granted","metadata":{"host":"fallback.example","routeSource":"netpilot",
            "network":"tcp","routeTLSRaceSkip":"non_tls","routeCandidateCount":2,"routeSelectionBasis":"fallback",
            "routeOriginalAdapter":"Gateway","routeMatchedAdapter":"Gateway","routeChangeReason":"fallback",
            "routeGrantSha256":"$grant"},"rule":"Domain","chains":["DIRECT"],"upload":70,"download":150}]}"""
        val first = cursor.accept(mihomoTestFrame(1, snapshot)).snapshots.single()
        val closed = cursor.accept(mihomoTestFrame(2, """{"connections":[]}""", full = true)).snapshots.single()
        assertEquals("closed", closed.state)
        for (row in listOf(first, closed)) {
            val observed = RuntimeConnectionEventMapper.lifecycleObservation("fixture", row, false, 2_000L)
            assertEquals(listOf("DIRECT"), observed.chainList)
            assertEquals(RuntimeRouteSource.RUNTIME_ROUTE_SOURCE_NETPILOT, observed.routeSource)
            assertEquals("Gateway", observed.routeDecision.originalAdapter)
            assertEquals(RuntimeRouteChangeReason.RUNTIME_ROUTE_CHANGE_REASON_FALLBACK, observed.routeDecision.reason)
            assertEquals(RuntimeTLSRaceSkip.RUNTIME_TLS_RACE_SKIP_NON_TLS, observed.routeDecision.tlsRaceSkip)
            assertEquals(grant, observed.routeDecision.grantSha256)
        }
    }

    @Test
    fun `short lived explicit terminals are delivered once even across a cursor reset`() {
        val cursor = MihomoConnectionDeltaCursor(nowMs = { 2_000L })
        cursor.accept(mihomoTestFrame(1))
        val closed = """{"connections":[{"id":"short","metadata":{"host":"example.com"},"upload":7,"start":"2026-07-16T09:00:00Z","closedAt":"2026-07-16T09:00:01.250Z","chains":["DIRECT"]}]}"""
        val terminal = cursor.accept(mihomoTestFrame(2, closed)).snapshots.single()
        assertTrue(terminal.closed)
        assertEquals(7L, terminal.upload)
        assertEquals(1_784_192_401_250L, terminal.closedAt)
        assertTrue(cursor.accept("").snapshots.isEmpty())
        assertTrue(cursor.accept(mihomoTestFrame(3, closed, full = true)).snapshots.isEmpty())
    }

    @Test
    fun `the successor full catchup is accepted only by its own poller`() {
        val retired = MihomoConnectionDeltaCursor()
        retired.accept(mihomoTestFrame(1, """{"connections":[{"id":"old"}]}"""))
        val successor = mihomoTestFrame(2, """{"connections":[{"id":"successor"}]}""", full = true, epoch = "2")
        assertThrows(IllegalStateException::class.java) { retired.accept(successor) }
        assertEquals("1:1", retired.token)
        val fresh = MihomoConnectionDeltaCursor().accept(successor)
        assertEquals("successor", fresh.snapshots.single().id)
        assertEquals(emptyMap<String, AndroidNodeTraffic>(), fresh.nodeTraffic)
    }

    @Test
    fun `timestamp caching is shared between delivered byte heartbeat and terminal deltas`() {
        var now = 1_000L
        var parses = 0
        val cache = MihomoConnectionTimestampCache(parseValidTimestamp = {
            parses++
            standaloneTimestamp(it, 0L).takeIf { value -> value > 0L }
        })
        val cursor = MihomoConnectionDeltaCursor(nowMs = { now }, parseTimestamp = cache::parse)
        fun snapshot(download: Long, closed: Boolean = false): String = JSONObject()
            .put("connections", JSONArray().put(JSONObject().put("id", "cached")
                .put("start", "2026-07-16T09:00:00Z").put("download", download)
                .apply { if (closed) put("closedAt", "2026-07-16T09:00:01Z") }))
            .toString()

        assertEquals("new", cursor.accept(mihomoTestFrame(1, snapshot(1L))).snapshots.single().state)
        repeat(8) { now += 1_000L; assertTrue(cursor.accept("").snapshots.isEmpty()) }
        now += 1_000L
        assertEquals(2L, cursor.accept(mihomoTestFrame(2, snapshot(2L))).snapshots.single().download)
        now += 10_000L
        assertEquals("active", cursor.accept(mihomoTestFrame(3, snapshot(2L))).snapshots.single().state)
        assertEquals(1, parses)
        val terminal = cursor.accept(mihomoTestFrame(4, snapshot(2L, closed = true))).snapshots.single()
        assertTrue(terminal.closed)
        assertEquals(1_784_192_401_000L, terminal.closedAt)
        repeat(4) { now += 1_000L; assertTrue(cursor.accept("").snapshots.isEmpty()) }
        assertEquals(2, parses)
    }

    @Test
    fun `invalid or missing timestamps use this poll's fallback rather than a cached time`() {
        var parses = 0
        val cache = MihomoConnectionTimestampCache(parseValidTimestamp = { parses++; null })
        assertEquals(1L, cache.parse("invalid", 1L))
        assertEquals(2L, cache.parse("invalid", 2L))
        assertEquals(3L, cache.parse("  ", 3L))
        assertEquals(2, parses)
    }

    @Test
    fun `timestamp cache is bounded and keeps recently read entries`() {
        val parsed = mutableListOf<String>()
        val cache = MihomoConnectionTimestampCache(maxEntries = 2, parseValidTimestamp = {
            parsed += it
            123L
        })
        cache.parse("first", 1L)
        cache.parse("second", 1L)
        cache.parse(" first ", 2L)
        cache.parse("third", 3L)
        cache.parse("first", 4L)
        assertEquals(listOf("first", "second", "third"), parsed)
        cache.parse("second", 5L)
        assertEquals(listOf("first", "second", "third", "second"), parsed)
    }

    @Test
    fun `cached native nanosecond and offset timestamps keep existing millisecond meaning`() {
        val cache = MihomoConnectionTimestampCache()
        assertEquals(1_784_192_400_123L, cache.parse("2026-07-16T09:00:00.123456789Z", 1L))
        assertEquals(1_784_192_400_900L, cache.parse("2026-07-16T09:00:00.9Z", 1L))
        assertEquals(1_784_192_400_120L, cache.parse("2026-07-16T17:00:00.12+08:00", 1L))
        assertEquals(1_784_192_400_010L, cache.parse("2026-07-16T09:00:00.01Z", 1L))
        assertEquals(1L, cache.parse("2026-07-16T09:00:00.123Zjunk", 1L))
        assertEquals(1L, cache.parse("2026-07-16T09:00:00.0000000001Z", 1L))
        assertEquals(1_784_192_400_123L, cache.parse("2026-07-16T17:00:00.123456789+08:00", 2L))
        assertEquals(1_784_192_400_123L, cache.parse("2026-07-16T09:00:00.123456789Z", 3L))
        assertEquals(4L, cache.parse("2026-99-16T09:00:00Z", 4L))
        assertEquals(5L, cache.parse("2026-99-16T09:00:00Z", 5L))
        assertEquals(6L, cache.parse("1970-01-01T00:00:00Z", 6L))
        assertEquals(7L, cache.parse("1969-12-31T23:59:59Z", 7L))
    }

    @Test
    fun `cached and uncached cursors emit identical snapshots through eviction and malformed clocks`() {
        var now = 1_000L
        val cache = MihomoConnectionTimestampCache(maxEntries = 2)
        val cached = MihomoConnectionDeltaCursor(nowMs = { now }, parseTimestamp = cache::parse)
        val uncached = MihomoConnectionDeltaCursor(nowMs = { now }, parseTimestamp = ::standaloneTimestamp)
        fun snapshot(start: String, closed: String = ""): String = JSONObject()
            .put("connections", JSONArray().put(JSONObject().put("id", "equivalent")
                .put("start", start).apply { if (closed.isNotEmpty()) put("closedAt", closed) }))
            .toString()
        val inputs = listOf(
            snapshot("2026-07-16T09:00:00Z"),
            snapshot("2026-07-16T09:00:00Z"),
            snapshot("2026-07-16T09:00:01.123456789Z"),
            snapshot("2026-07-16T17:00:02+08:00"),
            snapshot("2026-07-16T09:00:00Z"), // Evicted timestamp must parse identically again.
            snapshot("invalid"),
            snapshot("invalid"),
            snapshot(""),
            snapshot("2026-07-16T09:00:00Z", "2026-07-16T09:00:03Z"),
            snapshot("2026-07-16T09:00:00Z", "2026-07-16T09:00:03Z"),
            """{"connections":[]}""",
        )
        for ((index, input) in inputs.withIndex()) {
            now = if (index == 6) 500L else now + 1_000L
            val frame = mihomoTestFrame(index + 1, input)
            assertEquals("poll $index", uncached.accept(frame), cached.accept(frame))
        }
    }

    /** Existing standalone parsing remains the uncached behavior under test. */
    private fun standaloneTimestamp(value: String, fallbackMs: Long): Long = parseMihomoConnections(
        JSONObject().put("connections", JSONArray().put(JSONObject().put("id", "reference").put("start", value))).toString(),
        fallbackMs,
    ).single().createdAt

}

private val CLOSE_SECRET = "ab".repeat(32)
private const val TRACKER_ID = "817cec2d-6a79-45d3-9f5d-42230bdf4321"

internal fun mihomoTestFrame(
    sequence: Int,
    snapshot: String = "{}",
    full: Boolean = sequence == 1,
    epoch: String = "1",
    nodes: JSONObject? = null,
): String = JSONObject(snapshot).apply {
    put("epoch", epoch)
    put("cursor", "$epoch:$sequence")
    put("full", full)
    if (full || nodes != null) put("nodeTraffic", nodes ?: JSONObject())
    if (full) optJSONArray("connections")?.let { rows ->
        for (index in 0 until rows.length()) {
            val row = rows.getJSONObject(index)
            if (!row.has("closedAt")) row.put("state", "new")
        }
    }
}.toString()

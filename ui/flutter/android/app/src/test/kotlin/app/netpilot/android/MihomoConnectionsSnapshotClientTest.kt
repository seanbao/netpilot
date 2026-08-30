package app.netpilot.android

import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MihomoConnectionsSnapshotClientTest {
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
    fun `disappeared connection closes with previous metadata and byte counters`() {
        val differ = MihomoConnectionSnapshotDiffer(nowMs = { 2_000L })
        val first = differ.accept(
            """{"connections":[{"id":"gone","metadata":{"host":"example.com","routeSource":"netpilot"},"upload":7,"download":11,"chains":["node","GROUP"]}]}""",
        ).single()

        val closed = differ.accept("""{"connections":[]}""").single()

        assertFalse(first.closed)
        assertTrue(closed.closed)
        assertEquals("closed", closed.state)
        assertEquals("example.com", closed.host)
        assertEquals("GROUP", closed.outbound)
        assertEquals("netpilot", closed.routeSource)
        assertEquals(7L, closed.upload)
        assertEquals(11L, closed.download)
        assertEquals(2_000L, closed.closedAt)
    }

    @Test
    fun `explicit recently closed record is terminal immediately and never closes twice`() {
        var now = 2_000L
        val differ = MihomoConnectionSnapshotDiffer(nowMs = { now })
        val active =
            """{"connections":[{"id":"gone","metadata":{"host":"example.com"},"upload":7,"download":0,"start":"2026-07-16T09:00:00Z","chains":["DIRECT"]}]}"""
        val closed =
            """{"connections":[{"id":"gone","metadata":{"host":"example.com"},"upload":7,"download":0,"start":"2026-07-16T09:00:00Z","closedAt":"2026-07-16T09:00:01.250Z","chains":["DIRECT"]}]}"""

        assertFalse(differ.accept(active).single().closed)
        val terminal = differ.accept(closed).single()
        assertTrue(terminal.closed)
        assertEquals("closed", terminal.state)
        assertEquals(1_784_192_401_250L, terminal.closedAt)

        now += 1_000L
        assertTrue(differ.accept(closed).isEmpty())
        now += 6_000L
        assertTrue(differ.accept("""{"connections":[]}""").isEmpty())
    }

    @Test
    fun `unchanged active connection is periodically re-emitted as reconciliation heartbeat`() {
        var now = 1_000L
        val differ = MihomoConnectionSnapshotDiffer(
            nowMs = { now },
            activeHeartbeatIntervalMs = 5_000L,
        )
        val json =
            """{"connections":[{"id":"steady","metadata":{"host":"example.com"},"upload":7,"download":11,"start":"2026-07-16T09:00:00Z","chains":["DIRECT"]}]}"""

        assertEquals("new", differ.accept(json).single().state)
        now = 5_999L
        assertTrue(differ.accept(json).isEmpty())
        now = 6_000L
        val heartbeat = differ.accept(json).single()

        assertEquals("active", heartbeat.state)
        assertFalse(heartbeat.closed)
        assertEquals(7L, heartbeat.upload)
        assertEquals(11L, heartbeat.download)
    }

    @Test
    fun `wall clock rollback does not suppress active reconciliation heartbeat`() {
        var now = 10_000L
        val differ = MihomoConnectionSnapshotDiffer(
            nowMs = { now },
            activeHeartbeatIntervalMs = 5_000L,
        )
        val json =
            """{"connections":[{"id":"rollback","metadata":{"host":"example.com"},"start":"2026-07-16T09:00:00Z"}]}"""
        differ.accept(json)

        now = 9_000L

        assertEquals("active", differ.accept(json).single().state)
    }

    @Test
    fun `repeated polls reuse valid timestamps while bytes heartbeat and closure stay fresh`() {
        var now = 1_000L
        var parses = 0
        val cache = MihomoConnectionTimestampCache(parseValidTimestamp = {
            parses++
            standaloneTimestamp(it, 0L).takeIf { value -> value > 0L }
        })
        val differ = MihomoConnectionSnapshotDiffer(nowMs = { now }, parseTimestamp = cache::parse)
        fun snapshot(download: Long, closed: Boolean = false): String = JSONObject()
            .put("connections", JSONArray().put(JSONObject().put("id", "cached")
                .put("start", "2026-07-16T09:00:00Z").put("download", download)
                .apply { if (closed) put("closedAt", "2026-07-16T09:00:01Z") }))
            .toString()

        assertEquals("new", differ.accept(snapshot(1L)).single().state)
        repeat(8) { now += 1_000L; assertTrue(differ.accept(snapshot(1L)).isEmpty()) }
        now += 1_000L
        assertEquals(2L, differ.accept(snapshot(2L)).single().download)
        now += 10_000L
        assertEquals("active", differ.accept(snapshot(2L)).single().state)
        assertEquals(1, parses)
        val terminal = differ.accept(snapshot(2L, closed = true)).single()
        assertTrue(terminal.closed)
        assertEquals(1_784_192_401_000L, terminal.closedAt)
        repeat(4) { now += 1_000L; assertTrue(differ.accept(snapshot(2L, closed = true)).isEmpty()) }
        assertEquals(2, parses)
        assertTrue(differ.accept("""{"connections":[]}""").isEmpty())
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
        assertEquals(1_784_192_400_123L, cache.parse("2026-07-16T17:00:00.123456789+08:00", 2L))
        assertEquals(1_784_192_400_123L, cache.parse("2026-07-16T09:00:00.123456789Z", 3L))
        assertEquals(4L, cache.parse("2026-99-16T09:00:00Z", 4L))
        assertEquals(5L, cache.parse("2026-99-16T09:00:00Z", 5L))
        assertEquals(6L, cache.parse("1970-01-01T00:00:00Z", 6L))
        assertEquals(7L, cache.parse("1969-12-31T23:59:59Z", 7L))
    }

    @Test
    fun `cached and uncached differ emit identical snapshots through eviction and malformed clocks`() {
        var now = 1_000L
        val cache = MihomoConnectionTimestampCache(maxEntries = 2)
        val cached = MihomoConnectionSnapshotDiffer(nowMs = { now }, parseTimestamp = cache::parse)
        val uncached = MihomoConnectionSnapshotDiffer(nowMs = { now }, parseTimestamp = ::standaloneTimestamp)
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
            assertEquals("poll $index", uncached.accept(input), cached.accept(input))
        }
    }

    /** Existing standalone parsing remains the uncached behavior under test. */
    private fun standaloneTimestamp(value: String, fallbackMs: Long): Long = parseMihomoConnections(
        JSONObject().put("connections", JSONArray().put(JSONObject().put("id", "reference").put("start", value))).toString(),
        fallbackMs,
    ).single().createdAt

}

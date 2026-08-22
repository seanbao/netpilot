package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MihomoConnectionsSnapshotClientTest {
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
            """{"connections":[{"id":"gone","metadata":{"host":"example.com"},"upload":7,"download":11,"chains":["node","GROUP"]}]}""",
        ).single()

        val closed = differ.accept("""{"connections":[]}""").single()

        assertFalse(first.closed)
        assertTrue(closed.closed)
        assertEquals("closed", closed.state)
        assertEquals("example.com", closed.host)
        assertEquals("GROUP", closed.outbound)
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
}

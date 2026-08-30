package app.netpilot.android

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import app.netpilot.contract.v1.TunnelRuntimeSnapshot

/** Codec/read contract only: fake native metadata cannot establish execution authority. */
class AndroidScopedEnhancementExecutionStatusTest {
    @Test
    fun `empty registry metadata is distinct from a legacy ready snapshot`() {
        val status = AndroidScopedEnhancementExecutionStatusReader { empty().toString() }.read()
        assertFalse(status.installed)
        assertFalse(status.current)
        assertEquals(0, status.scopeCount)
        assertTrue(status.tcpOnly)
        assertFalse(status.udpEnabled)
        assertFalse(status.udpSniffBlocked)
    }

    @Test
    fun `retained stale declaration reports installed but not current without renewal`() {
        var reads = 0
        val reader = AndroidScopedEnhancementExecutionStatusReader {
            reads++
            installed().put("current", false).toString()
        }
        val status = reader.read()
        assertTrue(status.installed)
        assertFalse(status.current)
        assertEquals(2, status.scopeCount)
        assertEquals(1, reads)
        assertEquals("7", status.nativeEpoch)
        assertEquals("sha256:" + "d".repeat(64), status.ruleRevision)
    }

    @Test
    fun `current metadata stays detached from per flow support or socket success`() {
        val status = AndroidScopedEnhancementExecutionStatus.decode(installed().toString())
        assertTrue(status.current)
        assertEquals("rm1:" + "a".repeat(32) + ":1", status.ownerEpoch)
        assertEquals(20_000L, status.validUntilUnixMS)
    }

    @Test
    fun `native capability flags round trip through control v1 for TCP and UDP`() {
        for ((udp, sniffBlocked) in listOf(false to false, true to false, false to true, true to true)) {
            val status = AndroidScopedEnhancementExecutionStatus.decode(installed()
                .put("tcp_only", !udp).put("udp_enabled", udp).put("udp_sniff_blocked", sniffBlocked).toString())
            val monitor = AndroidRuntimeMonitorSnapshot(
                connectionState = AndroidRuntimeMonitorConnectionState.Connected,
                eventCount = 0, observationReports = 0, observationsReported = 0, metricReports = 0,
                metricSamplesReported = 0, successfulMetricSamplesSkipped = 0, skippedEventCount = 0,
                probeQueued = 0, probeRun = 0, snapshotStages = 0, reportFailures = 0, lastError = "",
                pendingEventBatches = 0, droppedEventBatches = 0, scopedEnhancement = status,
            )
            val runtime = AndroidTunnelStatusProjector.runtime(tunnelRuntimeFixture(monitor = monitor))
            val wire = TunnelRuntimeSnapshot.parseFrom(runtime.toByteArray()).monitor.scopedEnhancement
            assertTrue(wire.hasTcpOnly() && wire.hasUdpEnabled() && wire.hasUdpSniffBlocked())
            assertEquals(!udp, wire.tcpOnly)
            assertEquals(udp, wire.udpEnabled)
            assertEquals(sniffBlocked, wire.udpSniffBlocked)
        }
    }

    @Test
    fun `actual Android network may narrow native current but cannot renew a stale collection`() {
        val network = AndroidRoutingNetworkContext(1, 2, AndroidRoutingNetworkTransport.WIFI,
            false, true, false, 3, 4)
        val status = AndroidScopedEnhancementExecutionStatus.decode(installed()
            .put("tcp_only", false).put("udp_enabled", true).put("udp_sniff_blocked", true).toString())
        assertTrue(status.fencedToAndroidNetwork(network).current)
        assertTrue(status.fencedToAndroidNetwork(network).udpEnabled)
        for (changed in listOf(network.copy(androidNetworkGeneration = 2), network.copy(revision = 3),
            network.copy(dnsEpoch = 5), network.copy(routeEpoch = 5))) {
            val narrowed = status.fencedToAndroidNetwork(changed)
            assertTrue(narrowed.installed)
            assertFalse(narrowed.current)
            assertFalse(narrowed.udpEnabled)
            assertFalse(narrowed.udpSniffBlocked)
            assertTrue(narrowed.tcpOnly)
            assertEquals(status.validUntilUnixMS, narrowed.validUntilUnixMS)
        }
        assertFalse(status.copy(current = false).fencedToAndroidNetwork(network).current)
    }

    @Test
    fun `unsupported capability coercion overflow and inconsistent shapes are rejected`() {
        val corruptions: List<(JSONObject) -> Unit> = listOf(
            { it.put("schema_version", 2) }, { it.put("tcp_only", false) },
            { it.put("udp_enabled", true) }, { it.put("udp_sniff_blocked", "true") },
            { it.remove("udp_enabled") },
            { it.put("current", "true") }, { it.put("scope_count", 65) },
            { it.put("scope_count", 1.5) }, { it.put("native_epoch", "7") },
            { it.put("native_epoch", -1) }, { it.put("native_epoch", java.math.BigInteger("18446744073709551616")) },
            { it.put("android_network_generation", java.math.BigInteger("9223372036854775808")) },
            { it.put("rule_revision", 1) }, { it.put("network_context_id", "node:guessed") },
            { it.put("network_context_id", "network:" + "c".repeat(64)) },
            { it.put("network_context_id", "network:" + "c".repeat(31)) },
            { it.put("network_context_id", "network:" + "C".repeat(32)) },
            { it.put("installed", false) }, { it.put("unexpected", 1) }, { it.remove("owner_epoch") },
        )
        corruptions.forEachIndexed { index, corrupt ->
            assertThrows("corruption $index", RuntimeException::class.java) {
                AndroidScopedEnhancementExecutionStatus.decode(installed().also(corrupt).toString())
            }
        }
        assertThrows(RuntimeException::class.java) {
            AndroidScopedEnhancementExecutionStatus.decode(empty().put("current", true).toString())
        }
        assertThrows(RuntimeException::class.java) {
            AndroidScopedEnhancementExecutionStatus.decode(installed().toString().dropLast(1) + ",\"current\":false}")
        }
    }

    @Test
    fun `native unsigned epoch is retained exactly and transport failures do not become empty status`() {
        val payload = installed().put("native_epoch", java.math.BigInteger("18446744073709551615")).toString()
        assertEquals("18446744073709551615", AndroidScopedEnhancementExecutionStatus.decode(payload).nativeEpoch)
        for (literal in listOf("1.5", "1e2", "-1", "18446744073709551616")) {
            val invalid = payload.replace("18446744073709551615", literal)
            assertThrows(RuntimeException::class.java) {
                AndroidScopedEnhancementExecutionStatus.decode(invalid)
            }
        }
        assertThrows(IllegalStateException::class.java) {
            AndroidScopedEnhancementExecutionStatusReader { error("getter unavailable") }.read()
        }
    }

    private fun installed(): JSONObject = empty().put("installed", true).put("current", true)
        .put("scope_count", 2).put("owner_epoch", "rm1:" + "a".repeat(32) + ":1")
        .put("loaded_artifact_sha256", "sha256:" + "b".repeat(64)).put("valid_until_unix_ms", 20_000)
        .put("network_context_id", "network:" + "c".repeat(32)).put("android_network_generation", 1)
        .put("network_generation", 2).put("dns_epoch", 3).put("route_epoch", 4).put("native_epoch", 7)
        .put("rule_revision", "sha256:" + "d".repeat(64)).put("proxy_revision", "sha256:" + "e".repeat(64))
    private fun empty(): JSONObject = JSONObject().put("schema_version", 1).put("installed", false)
        .put("current", false).put("scope_count", 0).put("owner_epoch", "").put("loaded_artifact_sha256", "")
        .put("valid_until_unix_ms", 0).put("tcp_only", true).put("network_context_id", "")
        .put("android_network_generation", 0).put("network_generation", 0).put("dns_epoch", 0)
        .put("route_epoch", 0).put("native_epoch", 0).put("rule_revision", "").put("proxy_revision", "")
        .put("udp_enabled", false).put("udp_sniff_blocked", false)
}

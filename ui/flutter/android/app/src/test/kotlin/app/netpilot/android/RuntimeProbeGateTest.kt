package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class RuntimeProbeGateTest {
    @Test
    fun `suspicion is thresholded and isolated by network context`() {
        val gate = RuntimeProbeGate(nowMs = { 13_000L })
        val policy = policy(suspectThreshold = 2)
        val matchKey = RuntimeMatchKey("DOMAIN-SUFFIX", "example.com")

        val target = closed("one.example.com")
        fun observe(snapshot: RuntimeConnectionSnapshot, context: String = "context-a"): Boolean {
            gate.clearSuspect(snapshot, matchKey, context)
            return gate.shouldProbeSuspiciousHost(snapshot, policy, matchKey, context)
        }
        assertFalse(observe(target.copy(host = "")))
        assertFalse(gate.shouldProbeSuspiciousHost(target, policy(enabled = false), matchKey, "context-a"))
        assertFalse(observe(target))
        assertFalse(observe(target, "context-b"))
        val sibling = target.copy(host = "two.example.com")
        assertFalse(observe(sibling))
        assertFalse(observe(sibling.copy(upload = 0)))
        assertFalse(observe(sibling.copy(download = 1)))
        assertFalse(observe(target.copy(upload = 0)))
        assertFalse(observe(target.copy(download = 1, destinationPort = 80)))
        assertFalse(observe(target.copy(download = 1, network = "udp")))
        assertFalse(observe(target))
        val next = target.copy(id = "next", createdAt = 6_002, closedAt = 12_002).withMeasuredWait()
        assertFalse(observe(next.copy(chain = listOf("other"))))
        assertFalse(observe(next.copy(rule = "MATCH")))
        assertTrue(observe(next))
        assertFalse(observe(target.copy(host = "ONE.example.com.", download = 1)))
        assertFalse(observe(target))
        assertTrue(observe(next, "context-b"))
    }

    @Test
    fun `a single attempt cannot trigger a probe even at threshold one`() {
        var now = 7_000L
        val gate = RuntimeProbeGate(nowMs = { now })
        val key = RuntimeMatchKey("MATCH", "")
        val policy = policy(suspectThreshold = 1)
        fun observe(s: RuntimeConnectionSnapshot) = gate.shouldProbeSuspiciousHost(s, policy, key, "context")
        val first = closed("one.test")
        val second = first.copy(id = "next", createdAt = 6_002, closedAt = 12_002).withMeasuredWait()
        assertFalse(observe(first))
        assertFalse(observe(first))
        assertFalse(observe(first.copy(id = "parallel")))
        gate.clearSuspect(first.copy(download = 1, closed = false), key, "context")
        now = 13_000
        assertFalse(observe(second))
        now += 60_000
        assertFalse(observe(second))
        assertEquals(0, gate.trackedSuspectCount())
        val third = first.copy(id = "later", createdAt = 67_000, closedAt = 73_000).withMeasuredWait()
        assertFalse(observe(third))
    }

    @Test
    fun `background and device idle environments reject active probes`() {
        val gate = RuntimeProbeGate()

        assertNull(gate.tryStartProbe("example.com", environment(interactive = false)))
        assertNull(gate.tryStartProbe("example.com", environment(deviceIdle = true)))
        assertEquals(0, gate.pendingCount())
    }

    @Test
    fun `metered or cellular contexts cap pending probes at two and unmetered at four`() {
        val meteredGate = RuntimeProbeGate(maxPendingProbes = 4)
        val metered = environment(
            transport = RuntimeProbeTransport.Cellular,
            metered = true,
        )
        val meteredStarts = (1..2).map { index ->
            meteredGate.tryStartProbe("metered-$index", metered)!!
        }
        assertNull(meteredGate.tryStartProbe("metered-3", metered))
        meteredStarts.forEach { meteredGate.finishProbe(it, success = true) }

        val wifiGate = RuntimeProbeGate(maxPendingProbes = 4)
        val wifi = environment()
        val wifiStarts = (1..4).map { index -> wifiGate.tryStartProbe("wifi-$index", wifi)!! }
        assertNull(wifiGate.tryStartProbe("wifi-5", wifi))
        wifiStarts.forEach { wifiGate.finishProbe(it, success = true) }
    }

    @Test
    fun `failure cooldown backs off exponentially and success resets it`() {
        var now = 1_000L
        val gate = RuntimeProbeGate(nowMs = { now }, cooldownMs = 60_000L)
        val environment = environment()
        val first = gate.tryStartProbe("example.com", environment)!!
        gate.finishProbe(first, success = false)

        now += 60_000L
        assertNull(gate.tryStartProbe("example.com", environment))
        now += 60_000L
        val retry = gate.tryStartProbe("example.com", environment)!!
        gate.finishProbe(retry, success = true)

        now += 59_999L
        assertNull(gate.tryStartProbe("example.com", environment))
        now += 1L
        assertNotNull(gate.tryStartProbe("example.com", environment))
    }

    @Test
    fun `rejected and stale tokens cannot clear a newer pending probe`() {
        var now = 10_000L
        val gate = RuntimeProbeGate(nowMs = { now }, cooldownMs = 60_000L)
        val environment = environment()
        val oldStart = gate.tryStartProbe("example.com", environment)!!
        gate.rejectProbe(oldStart)
        val replacement = gate.tryStartProbe("example.com", environment)!!

        gate.rejectProbe(oldStart)
        assertEquals(1, gate.pendingCount())
        gate.finishProbe(replacement, success = true)
        assertEquals(0, gate.pendingCount())
    }

    @Test
    fun `same match coalesces within one context but not across contexts`() {
        val gate = RuntimeProbeGate(maxPendingProbes = 4)
        val key = RuntimeMatchKey("DOMAIN-SUFFIX", "example.com").cacheKey()
        val first = gate.tryStartProbe(key, environment(contextID = "context-a"))
        assertNotNull(first)
        assertNull(gate.tryStartProbe(key, environment(contextID = "context-a")))
        assertNotNull(gate.tryStartProbe(key, environment(contextID = "context-b")))
    }

    @Test
    fun `context and match churn remain hard bounded`() {
        val gate = RuntimeProbeGate(
            nowMs = { 7_000L },
            cooldownMs = 0L,
            maxPendingProbes = 4,
            maxCooldownEntries = 32,
            maxSuspectEntries = 64,
            suspectRetentionMs = 600_000L,
        )
        val policy = policy(suspectThreshold = 2)
        repeat(10_000) { index ->
            val host = "host-$index.example.com"
            val contextID = "context-${index % 100}"
            val start = gate.tryStartProbe(host, environment(contextID = contextID))!!
            gate.finishProbe(start, success = index % 2 == 0)
            gate.shouldProbeSuspiciousHost(
                closed(host),
                policy,
                RuntimeMatchKey("DOMAIN", host),
                contextID,
            )
        }

        assertTrue(gate.trackedCooldownCount() <= 32)
        assertEquals(64, gate.trackedSuspectCount())
        assertEquals(0, gate.pendingCount())
    }

    private fun closed(host: String) = RuntimeConnectionSnapshot(
        id = "flow", state = "closed", closed = true, host = host, destination = "", rule = "",
        outbound = "", outboundType = "", chain = emptyList(), upload = 1, download = 0,
        createdAt = 1, closedAt = 6_001, destinationPort = 443, network = "tcp",
    ).withMeasuredWait()

    private fun environment(
        contextID: String = "context-a",
        transport: RuntimeProbeTransport = RuntimeProbeTransport.Wifi,
        metered: Boolean = false,
        interactive: Boolean = true,
        deviceIdle: Boolean = false,
    ) = RuntimeProbeEnvironment(
        contextID = contextID,
        transport = transport,
        metered = metered,
        interactive = interactive,
        deviceIdle = deviceIdle,
    )

    private fun policy(
        enabled: Boolean = true,
        suspectThreshold: Int = 2,
    ) = RuntimeProbePolicy(
        enabled = enabled,
        logLevel = "error",
        suspectThreshold = suspectThreshold,
        probeTimeoutMS = 5_000,
        probeExpected = "auto",
    )
}

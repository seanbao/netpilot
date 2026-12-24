package app.netpilot.android

import java.net.InetAddress
import java.security.MessageDigest
import java.util.concurrent.TimeUnit
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidNetworkLearningTest {
    private val wifi = AndroidRoutingNetworkTransport.WIFI
    private val dns = listOf("192.0.2.53", "192.0.2.54")
    private val proof = "sha256:" + "a".repeat(64)
    private val changed = "sha256:" + "b".repeat(64)
    private fun link(
        sdk: Int = 29,
        v4: String = "192.0.2.83",
        v6: String = "2001:db8::1",
        gateway: String = "192.0.2.1",
        resolvers: List<String> = dns,
        privateDNS: String = "inactive",
        key: Int = 7,
    ): AndroidLearningLink = AndroidLearningLink.capture(
        sdk,
        listOf(InetAddress.getByName(v4) to 24, InetAddress.getByName(v6) to 64),
        listOf(InetAddress.getByName(gateway)), resolvers.map { InetAddress.getByName(it) }, privateDNS,
    ) { bytes ->
        val digest = MessageDigest.getInstance("SHA-256")
        digest.update(key.toByte())
        "sha256:" + digest.digest(bytes).joinToString("") { "%02x".format(it.toInt() and 255) }
    }

    private fun ready(
        revision: Long, strict: String = "", metadata: AndroidLearningLink = link(), generation: Long = 3L,
    ) = AndroidPhysicalNetworkReady(
        generation, revision, AndroidPhysicalNetworkEvidence.ACTIVE_REQUEST_CALLBACK, "network", 7,
        "wlan0", -1, expensive = false, constrained = false, dnsServers = dns,
        transport = wifi, stableUnderlaySHA256 = strict, learningLink = metadata,
    )

    @Test
    fun environmentOmitsHostAddressesButSeparatesNetworksResolversAndInstallations() {
        val key = link().environment(wifi)
        assertTrue(key.matches(Regex("sha256:[0-9a-f]{64}")))
        assertEquals(key, link(sdk = 24, v4 = "192.0.2.1", v6 = "2001:db8::dead:beef").environment(wifi))
        assertEquals(key, link(sdk = 35).environment(wifi))
        assertNotEquals(key, link(v4 = "192.0.3.83").environment(wifi))
        assertNotEquals(key, link(v6 = "2001:db8:3::1").environment(wifi))
        assertNotEquals(key, link(gateway = "192.0.2.2").environment(wifi))
        assertNotEquals(key, link(resolvers = dns.reversed()).environment(wifi))
        assertNotEquals(key, link(privateDNS = "active:resolver.example").environment(wifi))
        assertNotEquals(key, link(key = 8).environment(wifi))
        assertNotEquals(key, link().environment(AndroidRoutingNetworkTransport.CELLULAR))
        assertTrue(link().environment(AndroidRoutingNetworkTransport.OTHER).isEmpty())
        assertTrue(link(resolvers = emptyList()).environment(wifi).isEmpty())
    }

    @Test
    fun missingDataAndSignerFailuresNeverCreateACommonKey() {
        for (size in listOf(0, 1, 65)) {
            val metadata = AndroidLearningLink.capture(
                29, List(size) { InetAddress.getByName("192.0.2.3") to 24 }, emptyList(),
                listOf(InetAddress.getByName("192.0.2.53")), "inactive",
            ) { error("private storage unavailable") }
            assertTrue(metadata.environment(wifi).isEmpty())
        }
        val key = AndroidLearningLink.capture(
            29, listOf(InetAddress.getByName("fe80::1") to 64), emptyList(),
            listOf(InetAddress.getByName("192.0.2.53")), "inactive",
        ) { proof }
        assertEquals("", key.environment(wifi))
    }

    @Test
    fun shadowMetadataCannotCauseAnAuthorityPublication() {
        val source = AndroidPhysicalNetworkReducer<String>(3, AndroidPhysicalNetworkEvidence.ACTIVE_REQUEST_CALLBACK)
        val properties = AndroidPhysicalNetworkLinkProperties("wlan0", -1, dns, stableUnderlaySHA256 = proof)
        source.onAvailable("wifi", 7)
        source.onCapabilitiesChanged(7, AndroidPhysicalNetworkCapabilities(true, false, true, true, true, true, wifi))
        val ready = source.onLinkPropertiesChanged(7, properties, link(34)) as AndroidPhysicalNetworkReady<*>
        assertNull(source.onLinkPropertiesChanged(7, properties, link(34, gateway = "192.0.2.77")))
        assertNull(source.onLinkPropertiesChanged(8, properties, link(34, gateway = "192.0.2.77")))
        assertTrue(source.snapshot() === ready)
        assertEquals(
            AndroidStableUnderlayProof.bindCapabilities(proof, wifi.name, false, true, true),
            ready.stableUnderlaySHA256,
        )
    }

    @Test
    fun publishesOnlyAdmittedOpaquePairsAndCountsReasonsWithoutIdentifiers() {
        val forwarded = mutableListOf<List<Any>>()
        val observer = AndroidNetworkLearning { g, r, p, env -> forwarded.add(listOf(g, r, p, env)) }
        val env = link(34)
        val first = ready(1, proof, env)
        observer.observe(first)
        observer.observe(first)
        observer.observe(first.copy(revision = 99, ownerGeneration = 2))
        observer.observe(first.copy(revision = 2))
        observer.observe(first.copy(revision = 3, stableUnderlaySHA256 = changed, networkHandle = 9))
        observer.observe(first.copy(revision = 4, networkHandle = 9, constrained = true))
        observer.observe(first.copy(revision = 5, networkHandle = 9, constrained = true, stableUnderlaySHA256 = changed))
        observer.observe(ready(6))
        observer.observe(ready(7, metadata = AndroidLearningLink.missing(33)))
        assertEquals(7, forwarded.size)
        assertEquals(listOf(3L, 1L, proof, env.environment(wifi)), forwarded.first())
        assertEquals(listOf(3L, 6L, "", env.environment(wifi)), forwarded[5])
        assertEquals(listOf(3L, 7L, "", ""), forwarded.last())
        val counts = observer.snapshot()
        assertEquals(7L, counts["learningHostReady"])
        assertEquals(5L, counts["learningHostProofPresent"])
        assertEquals(1L, counts["learningHostProofUnsupported"])
        assertEquals(1L, counts["learningHostProofUnavailable"])
        assertEquals(1L, counts["learningHostProofStable"])
        assertEquals(3L, counts["learningHostProofChanged"])
        for (key in listOf("HandleChanged", "CapabilitiesChanged", "OtherChanged", "EnvironmentCold",
            "EnvironmentMatch", "EnvironmentUnavailable")) {
            assertEquals(key, 1L, counts["learningHost$key"])
        }
        assertEquals(4L, counts["learningHostEnvironmentWeak"])
        assertEquals(0L, counts["learningHostBridgeFailures"])
        assertTrue(counts.keys.all { Regex("learningHost[A-Za-z]+").matches(it) })
    }

    @Test
    fun transportGroupsPartitionAdmittedPublicationsAndEnvironmentOutcomes() {
        val observer = AndroidNetworkLearning { _, _, _, _ -> }
        val first = ready(1, proof, link(34))
        val mobile = ready(2).copy(transport = AndroidRoutingNetworkTransport.CELLULAR)
        observer.observe(first)
        observer.observe(mobile)
        observer.observe(mobile.copy(transport = wifi)) // conflicting duplicate
        observer.observe(first.copy(revision = 3))
        observer.observe(mobile.copy(revision = 4))
        observer.observe(first.copy(revision = 5, stableUnderlaySHA256 = changed))
        observer.observe(first.copy(revision = 6, transport = AndroidRoutingNetworkTransport.ETHERNET))
        observer.observe(first.copy(revision = 7, transport = AndroidRoutingNetworkTransport.OTHER))
        observer.observe(mobile.copy(ownerGeneration = 4, revision = 1, learningLink = AndroidLearningLink.missing(29)))
        observer.observe(first.copy(revision = 99)) // late previous owner
        val counts = observer.snapshot()
        val outcomes = listOf("Ready", "EnvironmentUnavailable", "EnvironmentCold", "EnvironmentMatch", "EnvironmentWeak")
        val expected = mapOf(
            "Wifi" to listOf(3L, 0L, 1L, 1L, 1L),
            "Cellular" to listOf(3L, 1L, 1L, 0L, 1L),
            "Other" to listOf(2L, 1L, 1L, 0L, 0L),
        )
        for ((group, values) in expected) {
            assertEquals(group, values, outcomes.map { counts.getValue("learningHost$group$it") })
        }
        for ((index, outcome) in outcomes.withIndex()) {
            assertEquals(outcome, expected.values.sumOf { it[index] }, counts.getValue("learningHost$outcome"))
        }
    }

    @Test
    fun historyBoundExpiryAndClockRollbackDoNotRenewHints() {
        var now = 0L
        val observer = AndroidNetworkLearning({ now }) { _, _, _, _ -> error("unavailable observer") }
        for (i in 1..33) observer.observe(ready(i.toLong(), metadata = link(key = i)))
        observer.observe(ready(34, metadata = link(key = 1)))
        observer.observe(ready(35, metadata = link(key = 33)))
        now += TimeUnit.HOURS.toNanos(24)
        observer.observe(ready(36, metadata = link(key = 33)))
        now--
        observer.observe(ready(37, metadata = link(key = 33)))
        val counts = observer.snapshot()
        assertEquals(36L, counts["learningHostEnvironmentCold"])
        assertEquals(1L, counts["learningHostEnvironmentWeak"])
        assertEquals(37L, counts["learningHostBridgeFailures"])
    }
}

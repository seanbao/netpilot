package app.netpilot.android

import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Test

class AndroidStableUnderlayProofTest {
    @Test
    fun `only platforms with the public route type API read a stable link proof`() {
        var reads = 0
        for (api in 24..37) {
            val link = readStableUnderlayLink(api) { reads++; link() }
            assertEquals(api >= 33, link != null)
        }
        assertEquals(5, reads)
    }

    private val boot = "boot-id:aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
    private val digest: (ByteArray) -> String = { bytes ->
        "sha256:" + MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") {
            "%02x".format(it.toInt() and 0xff)
        }
    }

    @Test
    fun `same boot network and callback link remain stable without process counters`() {
        val first = proof()
        assertEquals(71, first.length)
        assertEquals(first, proof())
        assertFalse(first.contains("wlan0"))
        assertFalse(first.contains("192.0.2.53"))
        assertEquals(proof(bootIdentity = "boot-count:17"), proof(bootIdentity = "boot-count:17"))
    }

    @Test
    fun `boot change OS network replacement and private namespace all fence old health`() {
        val first = proof()
        assertNotEquals(first, proof(bootIdentity = boot.replace("eeeeeeeeeeee", "eeeeeeeeeeef")))
        assertNotEquals(first, proof(handle = 18L))
        assertNotEquals(proof(bootIdentity = "boot-count:17"), proof(bootIdentity = "boot-count:18"))
        assertNotEquals(first, AndroidStableUnderlayProof.create(boot, 17L, link()) { "sha256:" + "a".repeat(64) })
    }

    @Test
    fun `missing or malformed authoritative input produces no proof and no digest call`() {
        val incomplete = listOf(
            link(interfaceName = ""), link(mtu = -1), link(addresses = emptyList()),
            link(routes = emptyList()), link(dns = emptyList()), link(privateDns = null),
            link(proxy = null), link(nat64 = null), link(dhcp = null), link(systemSnapshot = ""),
        )
        incomplete.forEach { value ->
            assertEquals("", AndroidStableUnderlayProof.create(boot, 17, value) { error("must stay cold") })
        }
        listOf(null, "", "boot-count:-1", "boot-count:001", "boot-id:unknown").forEach {
            assertEquals("", AndroidStableUnderlayProof.create(it, 17, link()) { error("must stay cold") })
        }
        assertEquals("", AndroidStableUnderlayProof.create(boot, 0, link()) { error("must stay cold") })
        assertEquals("", AndroidStableUnderlayProof.create(boot, 17, null) { error("must stay cold") })
    }

    @Test
    fun `link routing DNS private DNS address and hidden link changes all invalidate reuse`() {
        val changes = listOf(
            link(interfaceName = "rmnet0"), link(mtu = 1_400),
            link(addresses = listOf("c000020b/24;0;0")),
            link(routes = listOf("00000000/0;c0000202;wlan0;1")),
            link(dns = listOf("c0000236", "c0000235")),
            link(privateDns = "active:dns.example"), link(domains = "example.test"),
            link(proxy = "proxy.example;8080;;"), link(nat64 = "0064ff9b/96"),
            link(dhcp = "c0000202"), link(systemSnapshot = "OS snapshot with different CLAT route"),
        )
        changes.forEach { assertNotEquals(proof(), proof(value = it)) }
    }

    @Test
    fun `set ordering is canonical while resolver precedence is preserved`() {
        val addresses = listOf("c000020a/24;0;0", "20010db8000000000000000000000001/64;0;0")
        val routes = listOf("00000000/0;c0000201;wlan0;1", "c0000200/24;;wlan0;1")
        assertEquals(
            proof(value = link(addresses = addresses, routes = routes)),
            proof(value = link(addresses = addresses.reversed(), routes = routes.reversed())),
        )
        assertNotEquals(proof(), proof(value = link(dns = listOf("c0000236", "c0000235"))))
    }

    @Test
    fun `OS default MTU sentinel is known stable and differs from explicit MTU`() {
        val default = proof(value = link(mtu = 0))
        assertEquals(71, default.length)
        assertEquals(default, proof(value = link(mtu = 0)))
        assertNotEquals(default, proof(value = link(mtu = 1_500)))
    }

    @Test
    fun `private key failure and invalid output keep proof cold`() {
        assertEquals("", AndroidStableUnderlayProof.create(boot, 17, link()) { error("key unavailable") })
        assertEquals("", AndroidStableUnderlayProof.create(boot, 17, link()) { "a".repeat(64) })
        assertEquals("", AndroidStableUnderlayProof.create(boot, 17, link()) { "sha256:" + "A".repeat(64) })
    }

    @Test
    fun `capability changes fence continuity but never manufacture missing link proof`() {
        val first = AndroidStableUnderlayProof.bindCapabilities(proof(), "WIFI", false, true, true)
        assertEquals(first, AndroidStableUnderlayProof.bindCapabilities(proof(), "WIFI", false, true, true))
        assertNotEquals(first, AndroidStableUnderlayProof.bindCapabilities(proof(), "CELLULAR", false, true, true))
        assertNotEquals(first, AndroidStableUnderlayProof.bindCapabilities(proof(), "WIFI", true, true, true))
        assertNotEquals(first, AndroidStableUnderlayProof.bindCapabilities(proof(), "WIFI", false, false, true))
        assertNotEquals(first, AndroidStableUnderlayProof.bindCapabilities(proof(), "WIFI", false, true, null))
        assertEquals("", AndroidStableUnderlayProof.bindCapabilities("", "WIFI", false, true, true))
    }

    private fun proof(
        bootIdentity: String? = boot,
        handle: Long = 17,
        value: AndroidStableUnderlayLink = link(),
    ): String = AndroidStableUnderlayProof.create(bootIdentity, handle, value, digest)

    private fun link(
        interfaceName: String = "wlan0",
        mtu: Int = 1_500,
        addresses: List<String> = listOf("c000020a/24;0;0"),
        routes: List<String> = listOf("00000000/0;c0000201;wlan0;1"),
        dns: List<String> = listOf("c0000235", "c0000236"),
        privateDns: String? = "inactive",
        domains: String = "",
        proxy: String? = "none",
        nat64: String? = "none",
        dhcp: String? = "none",
        systemSnapshot: String = "OS callback snapshot",
    ): AndroidStableUnderlayLink = AndroidStableUnderlayLink(
        interfaceName, mtu, addresses, routes, dns, privateDns, domains, proxy,
        nat64, dhcp, systemSnapshot.toByteArray(Charsets.UTF_8),
    )
}

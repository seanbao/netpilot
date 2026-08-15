package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.net.InetAddress

class AndroidLocalDnsResolverTest {
    @Test
    fun ipv4NetworkKeepsOnlyIpv4Addresses() {
        val result = AndroidLocalDnsResolver.lookup(
            network = "tcp4",
            domain = "example.test",
            resolve = resolver(
                "192.0.2.10",
                "2001:db8::10",
            ),
        )

        assertTrue(result.found)
        assertNull(result.errorCode)
        assertEquals("192.0.2.10", result.addresses)
    }

    @Test
    fun ipv6NetworkKeepsOnlyIpv6Addresses() {
        val result = AndroidLocalDnsResolver.lookup(
            network = "udp6",
            domain = "example.test",
            resolve = resolver(
                "192.0.2.10",
                "2001:db8::10",
            ),
        )

        assertTrue(result.found)
        assertNull(result.errorCode)
        assertEquals("2001:db8:0:0:0:0:0:10", result.addresses)
    }

    @Test
    fun unspecifiedNetworkKeepsAllAddressesInOrder() {
        val result = AndroidLocalDnsResolver.lookup(
            network = "ip",
            domain = "example.test",
            resolve = resolver(
                "192.0.2.10",
                "198.51.100.20",
            ),
        )

        assertTrue(result.found)
        assertEquals("192.0.2.10\n198.51.100.20", result.addresses)
    }

    @Test
    fun emptyFilteredResultReturnsNotFoundError() {
        val result = AndroidLocalDnsResolver.lookup(
            network = "ip6",
            domain = "example.test",
            resolve = resolver("192.0.2.10"),
        )

        assertFalse(result.found)
        assertEquals("", result.addresses)
        assertEquals(AndroidLocalDnsResolver.NOT_FOUND_ERROR_CODE, result.errorCode)
    }

    @Test
    fun passesRequestedDomainToResolver() {
        val domains = mutableListOf<String>()

        AndroidLocalDnsResolver.lookup(
            network = "ip4",
            domain = "netpilot.test",
            resolve = { domain ->
                domains += domain
                listOf(InetAddress.getByName("192.0.2.10"))
            },
        )

        assertEquals(listOf("netpilot.test"), domains)
    }

    private fun resolver(vararg addresses: String): (String) -> List<InetAddress> {
        return {
            addresses.map { InetAddress.getByName(it) }
        }
    }
}

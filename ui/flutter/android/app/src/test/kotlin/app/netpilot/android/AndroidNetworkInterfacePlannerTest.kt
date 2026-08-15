package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Test

class AndroidNetworkInterfacePlannerTest {
    @Test
    fun decoratesInterfacesWithUsableAndroidLinkMetadata() {
        val plans = AndroidNetworkInterfacePlanner.plan(
            interfaces = listOf(interfaceSnapshot("wlan0")),
            links = listOf(
                link(
                    interfaceName = "wlan0",
                    transport = AndroidNetworkTransport.WIFI,
                    dnsServers = listOf("1.1.1.1", "8.8.8.8"),
                    metered = false,
                ),
            ),
        )

        assertEquals(1, plans.size)
        assertEquals(AndroidNetworkTransport.WIFI, plans.single().transport)
        assertEquals(listOf("1.1.1.1", "8.8.8.8"), plans.single().dnsServers)
        assertEquals(false, plans.single().metered)
    }

    @Test
    fun skipsInterfacesBackedOnlyByVpnOrNoInternetNetworks() {
        val plans = AndroidNetworkInterfacePlanner.plan(
            interfaces = listOf(
                interfaceSnapshot("tun0"),
                interfaceSnapshot("wlan0"),
                interfaceSnapshot("rmnet_data0"),
            ),
            links = listOf(
                link("tun0", isVpn = true),
                link("wlan0", hasInternet = false),
                link("rmnet_data0", transport = AndroidNetworkTransport.CELLULAR),
            ),
        )

        assertEquals(listOf("rmnet_data0"), plans.map { it.name })
        assertEquals(AndroidNetworkTransport.CELLULAR, plans.single().transport)
    }

    @Test
    fun keepsUnmappedJavaInterfacesAsOtherMeteredInterfaces() {
        val plans = AndroidNetworkInterfacePlanner.plan(
            interfaces = listOf(interfaceSnapshot("dummy0")),
            links = emptyList(),
        )

        assertEquals(1, plans.size)
        assertEquals(AndroidNetworkTransport.OTHER, plans.single().transport)
        assertEquals(emptyList<String>(), plans.single().dnsServers)
        assertEquals(true, plans.single().metered)
    }

    @Test
    fun usesFirstUsableLinkWhenDuplicateLinkSnapshotsExist() {
        val plans = AndroidNetworkInterfacePlanner.plan(
            interfaces = listOf(interfaceSnapshot("wlan0")),
            links = listOf(
                link("wlan0", hasInternet = false),
                link("wlan0", transport = AndroidNetworkTransport.WIFI, dnsServers = listOf("223.5.5.5")),
                link("wlan0", transport = AndroidNetworkTransport.CELLULAR, dnsServers = listOf("119.29.29.29")),
            ),
        )

        assertEquals(AndroidNetworkTransport.WIFI, plans.single().transport)
        assertEquals(listOf("223.5.5.5"), plans.single().dnsServers)
    }

    private fun interfaceSnapshot(name: String) = AndroidNetworkInterfaceSnapshot(
        name = name,
        index = 7,
        mtu = 1500,
        addresses = listOf("192.0.2.10/24"),
        flags = 1,
    )

    private fun link(
        interfaceName: String,
        transport: AndroidNetworkTransport = AndroidNetworkTransport.OTHER,
        dnsServers: List<String> = emptyList(),
        metered: Boolean = true,
        hasInternet: Boolean = true,
        isVpn: Boolean = false,
    ) = AndroidNetworkLinkSnapshot(
        interfaceName = interfaceName,
        transport = transport,
        dnsServers = dnsServers,
        metered = metered,
        hasInternet = hasInternet,
        isVpn = isVpn,
    )
}

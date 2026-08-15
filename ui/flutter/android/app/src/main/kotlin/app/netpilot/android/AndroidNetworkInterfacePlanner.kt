package app.netpilot.android

internal enum class AndroidNetworkTransport {
    WIFI,
    CELLULAR,
    ETHERNET,
    OTHER,
}

internal data class AndroidNetworkInterfaceSnapshot(
    val name: String,
    val index: Int,
    val mtu: Int,
    val addresses: List<String>,
    val flags: Int,
)

internal data class AndroidNetworkLinkSnapshot(
    val interfaceName: String,
    val transport: AndroidNetworkTransport,
    val dnsServers: List<String>,
    val metered: Boolean,
    val hasInternet: Boolean,
    val isVpn: Boolean,
)

internal data class AndroidNetworkInterfacePlan(
    val name: String,
    val index: Int,
    val mtu: Int,
    val addresses: List<String>,
    val flags: Int,
    val transport: AndroidNetworkTransport,
    val dnsServers: List<String>,
    val metered: Boolean,
)

internal object AndroidNetworkInterfacePlanner {
    fun plan(
        interfaces: List<AndroidNetworkInterfaceSnapshot>,
        links: List<AndroidNetworkLinkSnapshot>,
    ): List<AndroidNetworkInterfacePlan> {
        val linksByInterface = links
            .filter { it.interfaceName.isNotBlank() }
            .groupBy { it.interfaceName }
        val usableLinksByInterface = linksByInterface.mapValues { (_, values) ->
            values.firstOrNull { it.hasInternet && !it.isVpn }
        }

        return interfaces.mapNotNull { networkInterface ->
            val matchingLinks = linksByInterface[networkInterface.name].orEmpty()
            val link = usableLinksByInterface[networkInterface.name]
            if (matchingLinks.isNotEmpty() && link == null) {
                return@mapNotNull null
            }
            AndroidNetworkInterfacePlan(
                name = networkInterface.name,
                index = networkInterface.index,
                mtu = networkInterface.mtu,
                addresses = networkInterface.addresses,
                flags = networkInterface.flags,
                transport = link?.transport ?: AndroidNetworkTransport.OTHER,
                dnsServers = link?.dnsServers.orEmpty(),
                metered = link?.metered ?: true,
            )
        }
    }
}

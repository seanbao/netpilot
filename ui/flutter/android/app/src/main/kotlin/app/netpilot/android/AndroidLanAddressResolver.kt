package app.netpilot.android

import java.net.Inet4Address
import java.net.NetworkInterface
import java.util.Collections

internal data class AndroidLanAddress(
    val interfaceName: String,
    val ip: String,
    val prefixLength: Int,
    val interfaceIndex: Int,
    val networkHandle: Long? = null,
    val pointToPoint: Boolean = false,
    val tethered: Boolean = false,
)

internal object AndroidLanAddressResolver {
    // Tethering interfaces are often missing from ConnectivityManager's Network list.
    // Include Android's bridged soft AP and Ethernet, but require an actual UP interface.
    private val wifi = Regex("wlan[0-9]+")
    private val hotspot = Regex("(?:ap|ap_br|swlan|softap)[0-9]+")
    private val ethernet = Regex("eth[0-9]+")

    fun addresses(networks: Map<Long, Set<Triple<String, String, Int>>>, tethered: Set<String>): List<AndroidLanAddress> = runCatching {
        Collections.list(NetworkInterface.getNetworkInterfaces()).flatMap { network ->
            // Include competing IP assignments even when their interface is ineligible for sharing.
            if (!network.isUp || network.isLoopback) {
                emptyList()
            } else {
                network.interfaceAddresses.flatMap address@{ link ->
                    val ip = (link.address as? Inet4Address)?.hostAddress ?: return@address emptyList()
                    val prefix = link.networkPrefixLength.toInt()
                    if (prefix !in 0..32 || !isLanIPv4(ip)) return@address emptyList()
                    val key = Triple(network.name, ip, prefix)
                    val base = AndroidLanAddress(network.name, ip, prefix, network.index,
                        pointToPoint = network.isPointToPoint, tethered = hotspot.matches(network.name) || network.name in tethered)
                    networks.filterValues { key in it }.keys.map { base.copy(networkHandle = it) }.ifEmpty { listOf(base) }
                }
            }
        }
    }.getOrDefault(emptyList())

    fun select(addresses: List<AndroidLanAddress>): AndroidLanAddress? = addresses
        .mapNotNull { address ->
            val rank = if (address.tethered) 0 else priority(address.interfaceName) ?: return@mapNotNull null
            // A generic WLAN address alone cannot distinguish two access points using the same subnet.
            if (address.pointToPoint || (address.networkHandle == null && rank != 0)) {
                return@mapNotNull null
            }
            if (isLanIPv4(address.ip) && uniquelyBound(address, addresses)) rank to address else null
        }
        .minWithOrNull(compareBy({ it.first }, { it.second.interfaceName }, { it.second.ip }))
        ?.second

    fun awaitingIdentity(address: AndroidLanAddress, observesTethering: Boolean): Boolean =
        !address.pointToPoint && address.networkHandle == null && (observesTethering || priority(address.interfaceName) != null)

    // Binding an address shared by two interfaces cannot identify a single link.
    fun uniquelyBound(address: AndroidLanAddress, addresses: List<AndroidLanAddress>): Boolean =
        address in addresses && addresses.none { it.ip == address.ip && it != address }

    private fun priority(name: String): Int? = when {
        hotspot.matches(name) -> 0
        wifi.matches(name) -> 1
        ethernet.matches(name) -> 2
        else -> null
    }

    fun isLanIPv4(ip: String): Boolean {
        val parts = ip.split('.')
        if (parts.size != 4) return false
        val bytes = parts.map { part ->
            val value = part.toIntOrNull() ?: return false
            if (value !in 0..255 || value.toString() != part) return false
            value
        }
        return bytes[0] == 10 ||
            (bytes[0] == 172 && bytes[1] in 16..31) ||
            (bytes[0] == 192 && bytes[1] == 168) ||
            (bytes[0] == 169 && bytes[1] == 254)
    }
}

package app.netpilot.android

import java.net.Inet4Address
import java.net.NetworkInterface
import java.util.Collections

internal data class AndroidLanAddress(val interfaceName: String, val ip: String)

internal object AndroidLanAddressResolver {
    // Tethering interfaces are often missing from ConnectivityManager's Network list.
    // Include Android's bridged soft AP and Ethernet, but require an actual UP interface.
    private val wifi = Regex("wlan[0-9]+")
    private val hotspot = Regex("(?:ap|ap_br|swlan|softap)[0-9]+")
    private val ethernet = Regex("eth[0-9]+")

    fun resolve(): AndroidLanAddress? = runCatching {
        val interfaces = NetworkInterface.getNetworkInterfaces() ?: return null
        select(Collections.list(interfaces).flatMap { network ->
            if (priority(network.name) == null || !network.isUp || network.isLoopback || network.isPointToPoint) {
                emptyList()
            } else {
                Collections.list(network.inetAddresses)
                    .filterIsInstance<Inet4Address>()
                    .mapNotNull { address -> address.hostAddress?.let { AndroidLanAddress(network.name, it) } }
            }
        })
    }.getOrNull()

    fun select(addresses: Iterable<AndroidLanAddress>): AndroidLanAddress? = addresses
        .mapNotNull { address ->
            val rank = priority(address.interfaceName) ?: return@mapNotNull null
            if (isLanIPv4(address.ip)) rank to address else null
        }
        .minWithOrNull(compareBy({ it.first }, { it.second.interfaceName }, { it.second.ip }))
        ?.second

    private fun priority(name: String): Int? = when {
        wifi.matches(name) -> 0
        hotspot.matches(name) -> 1
        ethernet.matches(name) -> 2
        else -> null
    }

    private fun isLanIPv4(ip: String): Boolean {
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

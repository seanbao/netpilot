package app.netpilot.android

import java.net.Inet6Address
import java.net.Inet4Address
import java.net.InetAddress
import org.json.JSONObject

/** Test-only admission. This does not change production local-network or learning policy. */
internal object DatagramAddressScopePolicy {
    const val LAN_ULA = "lan-ula"
    const val CONTROLLED_PUBLIC = "controlled-public"

    fun validate(manifest: JSONObject, family: String, scope: String, approvedIPv6: String?,
        controlFamily: String = family, approvedIPv4: String? = null): Boolean {
        check(family in setOf("ipv4", "ipv6"))
        check(controlFamily in setOf("ipv4", "ipv6"))
        check(scope in setOf(LAN_ULA, CONTROLLED_PUBLIC))
        val mixed = family != controlFamily
        check(!mixed || family == "ipv6" && controlFamily == "ipv4" && scope == CONTROLLED_PUBLIC)
        check(mixed || approvedIPv4 == null)
        if (family == "ipv4") {
            check(scope == LAN_ULA && approvedIPv6 == null)
            return false
        }
        val rows = manifest.getJSONArray("protocol_targets")
        val targets = (0 until rows.length()).map(rows::getJSONObject)
            .filter { it.getString("address_family") == family }
        val business = targets.filter { it.getString("scope") == "business" &&
            it.getString("name") in setOf("alpha", "beta") &&
            it.getString("protocol") in setOf("udp_receipt", "http3_quic") }
        check(business.size == 4 && business.map { it.getString("name") + ":" + it.getString("protocol") }.toSet() ==
            setOf("alpha:udp_receipt", "beta:udp_receipt", "alpha:http3_quic", "beta:http3_quic"))
        if (scope == LAN_ULA) {
            check(approvedIPv6 == null)
            check(business.all { (numericIPv6(it.getString("advertise_ip")).address[0].toInt() and 0xfe) == 0xfc }) {
                "IPv6 LAN fixture must retain ULA local-network protection"
            }
            return false
        }
        val approved = numericIPv6(checkNotNull(approvedIPv6))
        val bytes = approved.address
        check((bytes[0].toInt() and 0xe0) == 0x20 &&
            !(bytes[0] == 0x20.toByte() && bytes[1] == 0x01.toByte() && bytes[2] == 0x0d.toByte() && bytes[3] == 0xb8.toByte())) {
            "Controlled public fixture requires an explicitly approved global IPv6 address"
        }
        check(targets.all { numericIPv6(it.getString("advertise_ip")) == approved })
        val approvedControl = if (mixed) numericIPv4(checkNotNull(approvedIPv4)).also {
            check(!it.isAnyLocalAddress && !it.isLoopbackAddress && !it.isLinkLocalAddress && !it.isSiteLocalAddress &&
                !it.isMulticastAddress && (it.address[0].toInt() and 0xff) in 1..223)
        } else approved
        for (key in listOf("dns_addresses", "socks5_addresses")) {
            val endpoint = manifest.getJSONObject(key).getString(controlFamily)
            val match = checkNotNull(Regex(if (mixed) "([0-9.]+):(\\d{1,5})" else "\\[([0-9a-fA-F:]+)]:(\\d{1,5})").matchEntire(endpoint))
            check(match.groupValues[2].toInt() in 1..65535)
            check((if (mixed) numericIPv4(match.groupValues[1]) else numericIPv6(match.groupValues[1])) == approvedControl)
        }
        return mixed
    }

    private fun numericIPv6(value: String): Inet6Address {
        check(value.length in 2..45 && ':' in value && Regex("[0-9a-fA-F:]+").matches(value))
        return InetAddress.getByName(value).let { check(it is Inet6Address); it }
    }

    private fun numericIPv4(value: String): Inet4Address {
        val parts = value.split('.')
        check(parts.size == 4 && parts.all { Regex("0|[1-9][0-9]{0,2}").matches(it) && it.toInt() in 0..255 })
        return InetAddress.getByAddress(parts.map { it.toInt().toByte() }.toByteArray()) as Inet4Address
    }
}

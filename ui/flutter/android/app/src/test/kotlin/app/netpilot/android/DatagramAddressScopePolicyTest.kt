package app.netpilot.android

import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class DatagramAddressScopePolicyTest {
    private val gua = "2001:4860:4860:0::2"
    private val control = "8.8.8.8"

    private fun manifest(ip: String): JSONObject {
        val targets = JSONArray()
        for (name in listOf("alpha", "beta")) for (protocol in listOf("udp_receipt", "http3_quic")) {
            targets.put(JSONObject().put("name", name).put("protocol", protocol).put("scope", "business")
                .put("address_family", "ipv6").put("advertise_ip", ip))
        }
        targets.put(JSONObject().put("name", "health").put("protocol", "https_tcp").put("scope", "calibration")
            .put("address_family", "ipv6").put("advertise_ip", ip))
        return JSONObject().put("protocol_targets", targets)
            .put("dns_addresses", JSONObject().put("ipv6", "[$ip]:5300"))
            .put("socks5_addresses", JSONObject().put("ipv6", "[$ip]:1080"))
    }

    private fun rejected(action: () -> Unit) {
        assertThrows(Exception::class.java) { action() }
    }

    private fun mixedManifest(): JSONObject = manifest(gua).also {
        it.getJSONObject("dns_addresses").put("ipv4", "$control:5300")
        it.getJSONObject("socks5_addresses").put("ipv4", "$control:1080")
    }

    private fun mixed(manifest: JSONObject = mixedManifest(), approved: String? = control): Boolean =
        DatagramAddressScopePolicy.validate(manifest, "ipv6", DatagramAddressScopePolicy.CONTROLLED_PUBLIC, gua, "ipv4", approved)

    @Test fun `default LAN scope preserves ULA admission and rejects GUA`() {
        DatagramAddressScopePolicy.validate(manifest("fd15::1"), "ipv6", DatagramAddressScopePolicy.LAN_ULA, null)
        rejected { DatagramAddressScopePolicy.validate(manifest(gua), "ipv6", DatagramAddressScopePolicy.LAN_ULA, null) }
        rejected { DatagramAddressScopePolicy.validate(manifest("fd15::1"), "ipv6", DatagramAddressScopePolicy.LAN_ULA, gua) }
    }

    @Test fun `explicit public scope accepts only the approved numeric address across the manifest`() {
        DatagramAddressScopePolicy.validate(manifest(gua), "ipv6", DatagramAddressScopePolicy.CONTROLLED_PUBLIC, gua)
        DatagramAddressScopePolicy.validate(manifest(gua), "ipv6", DatagramAddressScopePolicy.CONTROLLED_PUBLIC,
            "2001:4860:4860:0:0:0:0:2")
    }

    @Test fun `public scope requires an explicit address and does not apply to IPv4`() {
        rejected { DatagramAddressScopePolicy.validate(manifest(gua), "ipv6", DatagramAddressScopePolicy.CONTROLLED_PUBLIC, null) }
        rejected { DatagramAddressScopePolicy.validate(manifest(gua), "ipv4", DatagramAddressScopePolicy.CONTROLLED_PUBLIC, gua) }
        rejected { DatagramAddressScopePolicy.validate(manifest(gua), "ipv6", "public", gua) }
        DatagramAddressScopePolicy.validate(JSONObject(), "ipv4", DatagramAddressScopePolicy.LAN_ULA, null)
    }

    @Test fun `every business and calibration target must match the approved address`() {
        for (index in 0 until manifest(gua).getJSONArray("protocol_targets").length()) {
            val changed = manifest(gua)
            changed.getJSONArray("protocol_targets").getJSONObject(index).put("advertise_ip", "2001:4860:4860:0::3")
            rejected { DatagramAddressScopePolicy.validate(changed, "ipv6", DatagramAddressScopePolicy.CONTROLLED_PUBLIC, gua) }
        }
    }

    @Test fun `both DNS and SOCKS endpoint addresses and ports must be approved`() {
        for (key in listOf("dns_addresses", "socks5_addresses")) {
            for (endpoint in listOf("[2001:4860:4860:0::3]:53", "[$gua]:0", "[$gua]:65536", "$gua:53", "example.test:53")) {
                val changed = manifest(gua)
                changed.getJSONObject(key).put("ipv6", endpoint)
                rejected { DatagramAddressScopePolicy.validate(changed, "ipv6", DatagramAddressScopePolicy.CONTROLLED_PUBLIC, gua) }
            }
        }
    }

    @Test fun `local mapped multicast documentation zoned and named addresses are rejected`() {
        for (ip in listOf("::", "::1", "fd15::1", "fe80::1", "ff02::1", "::ffff:8.8.8.8",
            "2001:db8::1", "2607:::2", "$gua%eth0", "[$gua]", "example.test", " $gua")) {
            rejected { DatagramAddressScopePolicy.validate(manifest(ip), "ipv6", DatagramAddressScopePolicy.CONTROLLED_PUBLIC, ip) }
        }
    }

    @Test fun `missing duplicated or foreign family targets cannot satisfy public admission`() {
        val missing = manifest(gua)
        missing.getJSONArray("protocol_targets").remove(0)
        rejected { DatagramAddressScopePolicy.validate(missing, "ipv6", DatagramAddressScopePolicy.CONTROLLED_PUBLIC, gua) }
        val duplicated = manifest(gua)
        duplicated.getJSONArray("protocol_targets").getJSONObject(0).put("name", "beta")
        rejected { DatagramAddressScopePolicy.validate(duplicated, "ipv6", DatagramAddressScopePolicy.CONTROLLED_PUBLIC, gua) }
        val otherFamily = manifest(gua)
        otherFamily.getJSONArray("protocol_targets").getJSONObject(0).put("address_family", "ipv4")
        rejected { DatagramAddressScopePolicy.validate(otherFamily, "ipv6", DatagramAddressScopePolicy.CONTROLLED_PUBLIC, gua) }
    }

    @Test fun `explicit mixed mode retains IPv6 targets and uses only approved IPv4 controls`() {
        assertTrue(mixed())
        val unused = mixedManifest()
        unused.getJSONObject("dns_addresses").put("ipv6", "[::1]:5300")
        unused.getJSONObject("socks5_addresses").put("ipv6", "[::1]:1080")
        assertTrue(mixed(unused))
        assertFalse(DatagramAddressScopePolicy.validate(manifest(gua), "ipv6", DatagramAddressScopePolicy.CONTROLLED_PUBLIC, gua))
    }

    @Test fun `mixed mode requires both approvals and rejects reversed families or LAN scope`() {
        rejected { mixed(approved = null) }
        rejected { DatagramAddressScopePolicy.validate(mixedManifest(), "ipv6", DatagramAddressScopePolicy.CONTROLLED_PUBLIC, null, "ipv4", control) }
        rejected { DatagramAddressScopePolicy.validate(mixedManifest(), "ipv4", DatagramAddressScopePolicy.CONTROLLED_PUBLIC, gua, "ipv6", control) }
        rejected { DatagramAddressScopePolicy.validate(mixedManifest(), "ipv6", DatagramAddressScopePolicy.LAN_ULA, gua, "ipv4", control) }
        rejected { DatagramAddressScopePolicy.validate(manifest(gua), "ipv6", DatagramAddressScopePolicy.CONTROLLED_PUBLIC, gua, "ipv6", control) }
        rejected { DatagramAddressScopePolicy.validate(mixedManifest(), "ipv6", DatagramAddressScopePolicy.CONTROLLED_PUBLIC, gua, "other", control) }
    }

    @Test fun `mixed DNS and SOCKS each bind exact approved IPv4 address and valid port`() {
        for (key in listOf("dns_addresses", "socks5_addresses")) {
            for (endpoint in listOf("8.8.8.168:53", "[$gua]:53", "$control:0", "$control:65536", "example.test:53")) {
                val changed = mixedManifest()
                changed.getJSONObject(key).put("ipv4", endpoint)
                rejected { mixed(changed) }
            }
            val missing = mixedManifest()
            missing.getJSONObject(key).remove("ipv4")
            rejected { mixed(missing) }
        }
    }

    @Test fun `mixed mode cannot substitute IPv4 or another IPv6 target`() {
        for (ip in listOf(control, "2001:4860:4860:0::3")) {
            val changed = mixedManifest()
            changed.getJSONArray("protocol_targets").getJSONObject(0).put("advertise_ip", ip)
            rejected { mixed(changed) }
        }
    }

    @Test fun `mixed approved control is numeric canonical nonlocal IPv4 only`() {
        for (ip in listOf("example.test", gua, "::ffff:$control", "08.8.8.8", "8.8.8.256", "0.0.0.0",
            "127.0.0.1", "10.0.0.1", "169.254.1.1", "224.0.0.1", "255.255.255.255", "$control%eth0")) {
            rejected { mixed(approved = ip) }
        }
    }
}

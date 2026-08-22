package app.netpilot.android

import java.io.ByteArrayOutputStream
import java.io.DataOutputStream
import java.security.MessageDigest

/** Callback-local link values. Raw addresses are never exported or persisted. */
internal class AndroidStableUnderlayLink(
    val interfaceName: String,
    val mtu: Int,
    val addresses: List<String>,
    val routes: List<String>,
    val dnsServers: List<String>,
    val privateDns: String?,
    val domains: String,
    val proxy: String?,
    val nat64Prefix: String?,
    val dhcpServer: String?,
    // The complete OS Parcelable also fences hidden stacked/CLAT and private-DNS details.
    // It stays only in memory. A serialization-order difference may conservatively cause cold.
    val systemLinkSnapshot: ByteArray,
)

/**
 * A private, same-boot OS-network identity, independent of process-local callback counters.
 * It grants no authority: only a fresh complete Ready callback may publish its opaque digest.
 */
internal object AndroidStableUnderlayProof {
    private val bootId = Regex("boot-id:[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}")
    private val bootCount = Regex("boot-count:(0|[1-9][0-9]{0,9})")
    private val digest = Regex("sha256:[0-9a-f]{64}")

    fun create(
        bootIdentity: String?,
        networkHandle: Long,
        link: AndroidStableUnderlayLink?,
        privateDigest: (ByteArray) -> String,
    ): String {
        if (bootIdentity == null || (!bootId.matches(bootIdentity) && !bootCount.matches(bootIdentity)) ||
            networkHandle == 0L || link == null || !complete(link)) return ""
        return runCatching {
            val bytes = ByteArrayOutputStream()
            DataOutputStream(bytes).use { output ->
                output.writeUTF("netpilot-stable-underlay-v1")
                output.writeUTF(bootIdentity)
                output.writeLong(networkHandle)
                writeLink(output, link)
            }
            privateDigest(bytes.toByteArray()).takeIf(digest::matches).orEmpty()
        }.getOrDefault("")
    }

    fun bindCapabilities(
        linkProof: String,
        transport: String,
        metered: Boolean,
        notCongested: Boolean?,
        notSuspended: Boolean?,
    ): String {
        if (!digest.matches(linkProof)) return ""
        val identity = "netpilot-stable-underlay-capabilities-v1\u0000$linkProof\u0000" +
            "$transport\u0000$metered\u0000$notCongested\u0000$notSuspended"
        return "sha256:" + MessageDigest.getInstance("SHA-256")
            .digest(identity.toByteArray(Charsets.UTF_8)).joinToString("") { byte ->
                "%02x".format(byte.toInt() and 0xff)
            }
    }

    private fun complete(link: AndroidStableUnderlayLink): Boolean =
        link.interfaceName.isNotBlank() && link.interfaceName.length <= 128 &&
            // Android explicitly reports 0 when the OS default MTU is in use. Preserve that
            // exact known semantic value instead of inventing 1500 or treating it as unknown.
            (link.mtu == 0 || link.mtu in 68..65_535) && validValues(link.addresses, required = true) &&
            validValues(link.routes, required = true) && validValues(link.dnsServers, required = true) &&
            listOf(link.privateDns, link.proxy, link.nat64Prefix, link.dhcpServer)
                .all { it != null && it.isNotBlank() && it.length <= 4_096 } &&
            link.domains.length <= 4_096 && link.systemLinkSnapshot.size in 1..32_768

    private fun validValues(values: List<String>, required: Boolean): Boolean =
        (!required || values.isNotEmpty()) && values.size <= 256 &&
            values.all { it.isNotBlank() && it.length <= 4_096 }

    private fun writeLink(output: DataOutputStream, link: AndroidStableUnderlayLink) {
        output.writeUTF(link.interfaceName)
        output.writeInt(link.mtu)
        writeValues(output, link.addresses.sorted())
        writeValues(output, link.routes.sorted())
        // DNS order chooses resolver precedence; changing that order must invalidate reuse.
        writeValues(output, link.dnsServers)
        output.writeUTF(checkNotNull(link.privateDns))
        output.writeUTF(link.domains)
        output.writeUTF(checkNotNull(link.proxy))
        output.writeUTF(checkNotNull(link.nat64Prefix))
        output.writeUTF(checkNotNull(link.dhcpServer))
        output.writeInt(link.systemLinkSnapshot.size)
        output.write(link.systemLinkSnapshot)
    }

    private fun writeValues(output: DataOutputStream, values: List<String>) {
        output.writeInt(values.size)
        values.forEach(output::writeUTF)
    }
}

package app.netpilot.android

import android.content.ContentResolver
import android.net.LinkProperties
import android.net.ProxyInfo
import android.os.Build
import android.os.Parcel
import android.provider.Settings
import java.io.File
import java.net.Inet6Address
import java.net.InetAddress

/** No permission request, network query, or persisted counter is involved in boot identity. */
internal fun readAndroidUnderlayBootIdentity(resolver: ContentResolver): String? {
    val bootId = runCatching {
        File("/proc/sys/kernel/random/boot_id").bufferedReader().use { it.readLine()?.trim() }
    }.getOrNull()
    if (bootId != null && Regex("[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}").matches(bootId)) {
        return "boot-id:$bootId"
    }
    return runCatching {
        // BOOT_COUNT is public from API 24; absence or OEM denial keeps persisted facts cold.
        Settings.Global.getInt(resolver, Settings.Global.BOOT_COUNT, -1)
            .takeIf { it >= 0 }?.let { "boot-count:$it" }
    }.getOrNull()
}

/** Converts only the supplied immutable callback snapshot; never re-queries mutable OS state. */
internal fun LinkProperties.stableUnderlayProof(
    bootIdentity: String?,
    networkHandle: Long,
    sdkInt: Int,
): String = AndroidStableUnderlayProof.create(
    bootIdentity = bootIdentity,
    networkHandle = networkHandle,
    link = readStableUnderlayLink(sdkInt) { stableUnderlayLink(sdkInt) },
    privateDigest = AndroidMihomoControllerSecrets::stableUnderlayProof,
)

// RouteInfo.getType() is public from API 33. Earlier devices cannot prove route equality.
internal fun readStableUnderlayLink(
    sdkInt: Int,
    readLink: () -> AndroidStableUnderlayLink,
): AndroidStableUnderlayLink? =
    if (sdkInt < Build.VERSION_CODES.TIRAMISU) null else runCatching(readLink).getOrNull()

@Suppress("NewApi")
private fun LinkProperties.stableUnderlayLink(sdkInt: Int): AndroidStableUnderlayLink {
    return AndroidStableUnderlayLink(
        interfaceName = interfaceName.orEmpty(),
        mtu = mtu,
        addresses = linkAddresses.map { address ->
            "${address.address.underlayAddress()}/${address.prefixLength};${address.flags};${address.scope}"
        },
        routes = routes.map { route ->
            val destination = route.destination
            "${destination.address.underlayAddress()}/${destination.prefixLength};" +
                "${route.gateway?.underlayAddress().orEmpty()};${route.`interface`.orEmpty()};${route.type}"
        },
        dnsServers = dnsServers.map(InetAddress::underlayAddress),
        privateDns = if (sdkInt >= Build.VERSION_CODES.P) {
            if (isPrivateDnsActive) "active:${privateDnsServerName.orEmpty()}" else "inactive"
        } else "unsupported",
        domains = domains.orEmpty(),
        proxy = httpProxy?.underlayProxy() ?: "none",
        nat64Prefix = if (sdkInt >= Build.VERSION_CODES.R) {
            nat64Prefix?.let { "${it.address.underlayAddress()}/${it.prefixLength}" } ?: "none"
        } else "unsupported",
        dhcpServer = if (sdkInt >= Build.VERSION_CODES.R) {
            dhcpServerAddress?.underlayAddress() ?: "none"
        } else "unsupported",
        systemLinkSnapshot = Parcel.obtain().let { parcel ->
            try {
                writeToParcel(parcel, 0)
                parcel.marshall()
            } finally {
                parcel.recycle()
            }
        },
    )
}

private fun InetAddress.underlayAddress(): String = address.joinToString("") { byte ->
    "%02x".format(byte.toInt() and 0xff)
} + if (this is Inet6Address) ";scope=$scopeId" else ""

private fun ProxyInfo.underlayProxy(): String =
    "${host.orEmpty()};$port;${exclusionList?.joinToString(",").orEmpty()};$pacFileUrl"

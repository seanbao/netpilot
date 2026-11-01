package app.netpilot.android

import android.content.Context
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.os.Build
import android.os.Process

/** Read-only inventory keyed by Android network handle; enumeration order has no meaning. */
@Suppress("DEPRECATION")
internal fun <T : Any> ConnectivityManager.snapshotVisibleNetworks(
    observe: (Network, NetworkCapabilities) -> T?,
): Map<Long, T> = buildMap {
    for (network in allNetworks) {
        val capabilities = getNetworkCapabilities(network) ?: continue
        observe(network, capabilities)?.let { put(network.networkHandle, it) }
    }
}

internal data class AndroidActiveVpnOwnershipObservation(
    val isVpn: Boolean,
    val ownerUid: Int,
)

/** Pure reduction kept separate from Android's visibility and API-level restrictions. */
internal object AndroidActiveVpnOwnershipPolicy {
    fun ownedBy(
        applicationUid: Int,
        observations: Iterable<AndroidActiveVpnOwnershipObservation>,
    ): Boolean {
        require(applicationUid >= 0) { "Android application UID is negative" }
        return observations.any { observation ->
            observation.isVpn && observation.ownerUid == applicationUid
        }
    }
}

/**
 * Read-only proof that the current application still owns an active Android VPN network.
 *
 * `VpnService.prepare` is intentionally forbidden here: on some Android builds it transfers VPN
 * authorization and tears down the current external VPN even when callers only intended to read
 * permission state. API levels below 30 cannot expose `NetworkCapabilities.ownerUid`, so detached
 * auto-restore fails closed there and the ordinary durable Stop path wins.
 */
internal class AndroidFrameworkActiveVpnOwnershipProbe(
    context: Context,
    private val sdkInt: Int = Build.VERSION.SDK_INT,
    private val applicationUid: Int = Process.myUid(),
) {
    private val connectivityManager = checkNotNull(
        context.applicationContext.getSystemService(ConnectivityManager::class.java),
    ) {
        "Android ConnectivityManager is unavailable"
    }

    fun ownsActiveVpn(): Boolean {
        // Keep the real platform guard visible to Android lint. The injectable value is an
        // additional fail-closed test seam; it must never be able to opt an older device into an
        // API that the runtime does not provide.
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.R || sdkInt < Build.VERSION_CODES.R) {
            return false
        }
        val observations = try {
            connectivityManager.snapshotVisibleNetworks { _, capabilities ->
                AndroidActiveVpnOwnershipObservation(
                    isVpn = capabilities.hasTransport(NetworkCapabilities.TRANSPORT_VPN),
                    ownerUid = capabilities.ownerUid,
                )
            }.values
        } catch (_: SecurityException) {
            return false
        }
        return AndroidActiveVpnOwnershipPolicy.ownedBy(applicationUid, observations)
    }
}

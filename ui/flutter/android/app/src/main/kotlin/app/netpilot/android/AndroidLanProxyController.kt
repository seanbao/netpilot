package app.netpilot.android

import android.annotation.TargetApi
import android.content.Context
import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.net.TetheringInterface
import android.net.TetheringManager
import android.os.Build
import io.nekohasekai.mihomo.Mihomo
import java.net.Inet4Address
import java.util.concurrent.ScheduledThreadPoolExecutor
import java.util.concurrent.TimeUnit

internal data class AndroidLanProxyEndpoint(val ip: String, val port: Int)

internal data class AndroidLanAddressLoss(
    val addresses: Set<AndroidLanAddress> = emptySet(),
    val interfaces: Set<String> = emptySet(),
) {
    fun includes(address: AndroidLanAddress): Boolean = address in addresses || address.interfaceName in interfaces
}

internal data class AndroidLanProxyStatus(
    val enabled: Boolean,
    val endpoint: AndroidLanProxyEndpoint? = null,
    val reason: String? = null,
) {
    fun toWire(): Map<String, Any?> = mapOf(
        "enabled" to enabled,
        "active" to (endpoint != null),
        "ip" to endpoint?.ip,
        "port" to endpoint?.port,
        "reason" to reason,
    )
}

/** Process-local opt-in. A retired VPN session clears the previous user's sharing intent. */
internal class AndroidLanProxyController(
    private val resolveAddress: () -> AndroidLanAddress?,
    private val currentNativeSession: () -> Long,
    private val startProxy: (Long, String) -> AndroidLanProxyEndpoint,
    private val stopProxy: (Long) -> Unit,
    private val watchAddresses: ((AndroidLanAddressLoss) -> Unit) -> AutoCloseable,
) {
    private data class Session(val owner: Any, val id: Long)

    private var session: Session? = null
    private var retiredThrough = 0L
    private var status = AndroidLanProxyStatus(enabled = false, reason = "disabled")
    private var boundAddress: AndroidLanAddress? = null
    private var watcher: AutoCloseable? = null
    private var watchToken: Any? = null

    @Synchronized
    fun status(): AndroidLanProxyStatus {
        forgetStoppedNativeSession()
        return status
    }

    @Synchronized
    fun setEnabled(enabled: Boolean): AndroidLanProxyStatus {
        forgetStoppedNativeSession()
        if (!enabled) {
            stopSharing()
        } else {
            status = status.copy(enabled = true)
            refresh()
            if (session != null && watcher == null) {
                val token = Any()
                watchToken = token
                watcher = watchAddresses { loss ->
                    synchronized(this) {
                        if (watchToken === token) refresh(loss)
                    }
                }
            }
        }
        return status
    }

    @Synchronized
    fun onVpnRunning(owner: Any, sessionID: Long) {
        if (sessionID <= retiredThrough || currentNativeSession() != sessionID) return
        val previous = session
        if (previous?.id == sessionID) return
        if (previous != null) retire(previous)
        session = Session(owner, sessionID)
        if (status.enabled) setEnabled(true)
    }

    @Synchronized
    fun onVpnStopped(owner: Any, sessionID: Long? = null) {
        if (sessionID != null) retiredThrough = maxOf(retiredThrough, sessionID)
        val current = session ?: return
        if (current.owner === owner && (sessionID == null || current.id == sessionID)) {
            retire(current)
        }
    }

    @Synchronized
    fun onVpnRevoked() {
        retiredThrough = maxOf(retiredThrough, currentNativeSession())
        stopSharing()
        session = null
    }

    private fun refresh(loss: AndroidLanAddressLoss = AndroidLanAddressLoss()) {
        forgetStoppedNativeSession()
        if (!status.enabled) return
        val current = session
        if (current == null) {
            status = AndroidLanProxyStatus(enabled = true, reason = "vpn_disconnected")
            return
        }
        // A loss callback can arrive after the kernel has already reused the address.
        // Retire sockets from the withdrawn address before admitting it again.
        val address = resolveAddress()?.takeUnless(loss::includes)
        if (address == boundAddress && status.endpoint != null) return
        if (boundAddress != null) stopProxy(current.id)
        boundAddress = null
        if (address == null) {
            status = AndroidLanProxyStatus(enabled = true, reason = "no_lan_ipv4")
            return
        }
        val endpoint = runCatching { startProxy(current.id, address.ip) }.getOrNull()
        if (endpoint != null && endpoint.ip == address.ip && endpoint.port in 1..65535) {
            boundAddress = address
            status = AndroidLanProxyStatus(enabled = true, endpoint = endpoint)
        } else {
            stopProxy(current.id)
            status = AndroidLanProxyStatus(enabled = true, reason = "bind_failed")
        }
    }

    private fun forgetStoppedNativeSession() {
        val current = session ?: return
        if (currentNativeSession() != current.id) retire(current)
    }

    private fun retire(current: Session) {
        retiredThrough = maxOf(retiredThrough, current.id)
        stopSharing()
        session = null
    }

    private fun stopSharing() {
        session?.let { stopProxy(it.id) }
        watchToken = null
        watcher?.close()
        watcher = null
        boundAddress = null
        status = AndroidLanProxyStatus(enabled = false, reason = "disabled")
    }
}

internal object AndroidLanProxySharing {
    private val worker by lazy {
        ScheduledThreadPoolExecutor(1) { task -> Thread(task, "netpilot-lan-address") }
            .apply { removeOnCancelPolicy = true }
    }

    private var instance: AndroidLanProxyController? = null

    @Synchronized
    fun controller(context: Context): AndroidLanProxyController = instance ?: run {
        val application = context.applicationContext
        AndroidLanProxyController(
            resolveAddress = AndroidLanAddressResolver::resolve,
            currentNativeSession = Mihomo::lanProxySessionID,
            startProxy = { session, address ->
                val endpoint = Mihomo.startLanProxy(session, address, 0)
                check(endpoint.active)
                AndroidLanProxyEndpoint(endpoint.bindIP, endpoint.port)
            },
            stopProxy = Mihomo::stopLanProxyForSession,
            watchAddresses = { refresh -> watchAddresses(application, refresh) },
        ).also { instance = it }
    }

    private fun watchAddresses(context: Context, refresh: (AndroidLanAddressLoss) -> Unit): AutoCloseable {
        val linkWatcher = watchLinks(context) { loss -> worker.execute { refresh(loss) } }
        val tetherWatcher = if (Build.VERSION.SDK_INT >= 36) watchTethering(context, refresh) else null
        // Some hotspot interfaces have no public callbacks, especially on older Android versions.
        val poll = worker.scheduleWithFixedDelay({ refresh(AndroidLanAddressLoss()) }, 0, 1, TimeUnit.SECONDS)
        return AutoCloseable {
            poll.cancel(false)
            linkWatcher?.close()
            tetherWatcher?.close()
        }
    }

    private fun watchLinks(context: Context, changed: (AndroidLanAddressLoss) -> Unit): AutoCloseable? = runCatching {
        val manager = context.getSystemService(ConnectivityManager::class.java) ?: return null
        val callback = object : ConnectivityManager.NetworkCallback() {
            private val addresses = mutableMapOf<Network, Set<AndroidLanAddress>>()

            override fun onLost(network: Network) {
                changed(AndroidLanAddressLoss(addresses = addresses.remove(network).orEmpty()))
            }

            override fun onLinkPropertiesChanged(network: Network, properties: LinkProperties) {
                val name = properties.interfaceName
                val fresh = if (name == null) emptySet() else properties.linkAddresses.mapNotNull { link ->
                    (link.address as? Inet4Address)?.hostAddress?.let { AndroidLanAddress(name, it) }
                }.toSet()
                val removed = addresses.put(network, fresh).orEmpty() - fresh
                changed(AndroidLanAddressLoss(addresses = removed))
            }
        }
        val request = NetworkRequest.Builder()
            .addTransportType(NetworkCapabilities.TRANSPORT_WIFI)
            .addTransportType(NetworkCapabilities.TRANSPORT_ETHERNET)
            .addCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
            .build()
        manager.registerNetworkCallback(request, callback)
        AutoCloseable { runCatching { manager.unregisterNetworkCallback(callback) } }
    }.getOrNull()

    @TargetApi(36)
    private fun watchTethering(context: Context, changed: (AndroidLanAddressLoss) -> Unit): AutoCloseable? = runCatching {
        val manager = context.getSystemService(TetheringManager::class.java) ?: return null
        val callback = object : TetheringManager.TetheringEventCallback {
            private var previous: Set<String> = emptySet()

            override fun onTetheredInterfacesChanged(interfaces: Set<TetheringInterface>) {
                val current = interfaces.map { it.`interface` }.toSet()
                val removed = previous - current
                previous = current
                changed(AndroidLanAddressLoss(interfaces = removed))
            }
        }
        manager.registerTetheringEventCallback(worker, callback)
        AutoCloseable { runCatching { manager.unregisterTetheringEventCallback(callback) } }
    }.getOrNull()
}

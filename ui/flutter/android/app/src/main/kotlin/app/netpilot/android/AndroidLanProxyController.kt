package app.netpilot.android

import io.nekohasekai.mihomo.Mihomo
import java.util.concurrent.ScheduledThreadPoolExecutor
import java.util.concurrent.TimeUnit

internal data class AndroidLanProxyEndpoint(val ip: String, val port: Int)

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
    private val watchAddresses: (() -> Unit) -> AutoCloseable,
) {
    private data class Session(val owner: Any, val id: Long)

    private var session: Session? = null
    private var retiredThrough = 0L
    private var status = AndroidLanProxyStatus(enabled = false, reason = "disabled")
    private var boundAddress: AndroidLanAddress? = null
    private var watcher: AutoCloseable? = null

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
                watcher = watchAddresses(::refresh)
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

    @Synchronized
    private fun refresh() {
        forgetStoppedNativeSession()
        if (!status.enabled) return
        val current = session
        if (current == null) {
            status = AndroidLanProxyStatus(enabled = true, reason = "vpn_disconnected")
            return
        }
        val address = resolveAddress()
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

    val controller = AndroidLanProxyController(
        resolveAddress = AndroidLanAddressResolver::resolve,
        currentNativeSession = Mihomo::lanProxySessionID,
        startProxy = { session, address ->
            val endpoint = Mihomo.startLanProxy(session, address, 0)
            check(endpoint.active)
            AndroidLanProxyEndpoint(endpoint.bindIP, endpoint.port)
        },
        stopProxy = Mihomo::stopLanProxyForSession,
        // Hotspot-only addresses have no public LinkProperties callback. Watch
        // address ownership while sharing is requested, even with the UI closed.
        watchAddresses = { refresh ->
            val task = worker.scheduleWithFixedDelay(refresh, 1, 1, TimeUnit.SECONDS)
            AutoCloseable { task.cancel(false) }
        },
    )
}

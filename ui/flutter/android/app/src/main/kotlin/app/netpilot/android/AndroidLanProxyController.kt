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
import java.util.concurrent.CountDownLatch
import java.util.concurrent.ScheduledThreadPoolExecutor
import java.util.concurrent.TimeUnit

internal typealias AndroidLanLinks = Map<Long, Set<Triple<String, String, Int>>>

internal data class AndroidLanProxyEndpoint(val ip: String, val port: Int)

internal interface AndroidLanAddressObservation : AutoCloseable {
    fun addresses(): List<AndroidLanAddress>
    fun selectAddress(): AndroidLanAddress? = AndroidLanAddressResolver.select(addresses())
    fun watchFallback(address: AndroidLanAddress, poll: () -> Unit): AutoCloseable?
}

internal data class AndroidLanAddressLoss(
    val lostNetwork: Long? = null,
    val changedNetwork: Long? = null,
    val currentLinks: Set<Triple<String, String, Int>> = emptySet(),
    val interfaces: Set<String> = emptySet(),
) {
    fun includes(address: AndroidLanAddress): Boolean = address.interfaceName in interfaces ||
        (address.networkHandle != null && (address.networkHandle == lostNetwork ||
            (address.networkHandle == changedNetwork &&
                Triple(address.interfaceName, address.ip, address.prefixLength) !in currentLinks)))
}

internal data class AndroidLanProxyStatus(
    val enabled: Boolean,
    val endpoint: AndroidLanProxyEndpoint? = null,
    val reason: String? = null,
    val interfaceName: String? = null,
) {
    fun toWire(): Map<String, Any?> = mapOf(
        "enabled" to enabled,
        "active" to (endpoint != null),
        "ip" to endpoint?.ip,
        "port" to endpoint?.port,
        "interface" to interfaceName,
        "reason" to reason,
    )
}

/** Process-local opt-in. A retired VPN session clears the previous user's sharing intent. */
internal class AndroidLanProxyController(
    private val currentNativeSession: () -> Long,
    private val nativeEndpoint: () -> AndroidLanProxyEndpoint?,
    private val startProxy: (Long, String) -> AndroidLanProxyEndpoint,
    private val stopProxy: (Long) -> Unit,
    private val observeAddresses: ((AndroidLanAddressLoss) -> Unit) -> AndroidLanAddressObservation,
) {
    private data class Session(val owner: Any, val id: Long)

    private var session: Session? = null
    private var retiredThrough = 0L
    private var status = AndroidLanProxyStatus(enabled = false, reason = "disabled")
    private var boundAddress: AndroidLanAddress? = null
    private var observation: AndroidLanAddressObservation? = null
    private var watcher: AutoCloseable? = null
    @Volatile private var watchToken: Any? = null

    @Synchronized
    fun status(): AndroidLanProxyStatus {
        refresh()
        if (session != null && nativeEndpoint() != status.endpoint) stopSharing("bind_failed")
        return status
    }

    @Synchronized
    fun setEnabled(enabled: Boolean): AndroidLanProxyStatus {
        forgetStoppedNativeSession()
        if (!enabled) {
            stopSharing()
            return status
        }
        if (boundAddress != null) return status()
        val current = session ?: return unavailable("vpn_disconnected")
        val token = Any()
        try {
            val links = observeAddresses { loss ->
                // Let initial callbacks populate the inventory while opt-in holds the controller lock.
                if (watchToken === token) synchronized(this) {
                    if (watchToken === token) refresh(loss)
                }
            }
            observation = links
            val address = links.selectAddress()
            if (address == null) {
                closeObservation()
                return unavailable("no_lan_ipv4")
            }
            watchToken = token
            boundAddress = address
            val registered = links.watchFallback(address) {
                synchronized(this) { if (watchToken === token) refresh() }
            }
            if (watchToken !== token) {
                registered?.close()
                return status
            }
            watcher = registered
            // Recheck after registering callbacks to cover changes during consent.
            refresh()
            if (watchToken !== token) return status
            val endpoint = startProxy(current.id, address.ip)
            check(endpoint.ip == address.ip && endpoint.port in 1..65535)
            status = AndroidLanProxyStatus(true, endpoint, interfaceName = address.interfaceName)
            refresh()
        } catch (_: Exception) {
            stopSharing("bind_failed")
        }
        return status
    }

    private fun unavailable(reason: String): AndroidLanProxyStatus =
        AndroidLanProxyStatus(enabled = false, reason = reason).also { status = it }

    @Synchronized
    fun onVpnRunning(owner: Any, sessionID: Long) {
        if (sessionID <= retiredThrough || currentNativeSession() != sessionID) return
        val previous = session
        if (previous?.id == sessionID) return
        if (previous != null) retire(previous)
        session = Session(owner, sessionID)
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
        val address = boundAddress ?: return
        if (loss.includes(address) || !AndroidLanAddressResolver.uniquelyBound(address, observation?.addresses().orEmpty())) {
            stopSharing("link_changed")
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

    private fun closeObservation() {
        observation?.close()
        observation = null
    }

    private fun stopSharing(reason: String = "disabled") {
        watchToken = null
        try {
            session?.let { stopProxy(it.id) }
        } finally {
            watcher?.close()
            watcher = null
            boundAddress = null
            closeObservation()
            unavailable(reason)
        }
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
            currentNativeSession = Mihomo::lanProxySessionID,
            nativeEndpoint = {
                Mihomo.lanProxyStatus().let { if (it.active) AndroidLanProxyEndpoint(it.bindIP, it.port) else null }
            },
            startProxy = { session, address ->
                val endpoint = Mihomo.startLanProxy(session, address, 0)
                check(endpoint.active)
                AndroidLanProxyEndpoint(endpoint.bindIP, endpoint.port)
            },
            stopProxy = Mihomo::stopLanProxyForSession,
            observeAddresses = { changed ->
                ObservedLinks(changed, { watchLinks(application, it) }, { currentLinks(application) },
                    if (Build.VERSION.SDK_INT >= 36) { callback -> watchTethering(application, callback) } else null)
            },
        ).also { instance = it }
    }

    internal class ObservedLinks(
        changed: (AndroidLanAddressLoss) -> Unit,
        registerLinks: ((AndroidLanAddressLoss) -> Unit) -> AutoCloseable?,
        currentLinks: () -> AndroidLanLinks,
        registerTethering: (((Set<String>) -> Unit) -> AutoCloseable?)?,
        private val resolve: (AndroidLanLinks, Set<String>) -> List<AndroidLanAddress> = AndroidLanAddressResolver::addresses,
    ) : AndroidLanAddressObservation {
        private val networks = mutableMapOf<Long, Set<Triple<String, String, Int>>>()
        private var tethered = emptySet<String>()
        private val initialLink = CountDownLatch(1)
        private val linkWatcher = synchronized(this) {
            val watcher = registerLinks { event ->
                synchronized(this) {
                    event.lostNetwork?.let(networks::remove)
                    event.changedNetwork?.let { networks[it] = event.currentLinks }
                }
                signalInitialLink()
                changed(event)
            }
            // Register first. Queued callbacks apply after the seed, including loss during enumeration.
            if (watcher != null) networks.putAll(currentLinks())
            watcher
        }
        private val tetherWatcher = registerTethering?.invoke { names ->
            val removed = synchronized(this) { (tethered - names).also { tethered = names } }
            signalInitialLink()
            changed(AndroidLanAddressLoss(interfaces = removed))
        }

        private fun signalInitialLink() {
            if (initialLink.count > 0 && AndroidLanAddressResolver.select(addresses()) != null) initialLink.countDown()
        }

        override fun selectAddress(): AndroidLanAddress? {
            val current = addresses()
            AndroidLanAddressResolver.select(current)?.let {
                initialLink.countDown()
                return it
            }
            // Only opt-in waits for the first matching callback. A bare WLAN address
            // cannot identify which network the user would be consenting to share.
            if (linkWatcher == null && tetherWatcher == null) return null
            if (current.none { AndroidLanAddressResolver.awaitingIdentity(it, tetherWatcher != null) }) return null
            return if (initialLink.await(1, TimeUnit.SECONDS)) super.selectAddress() else null
        }

        override fun addresses(): List<AndroidLanAddress> {
            val (links, names) = synchronized(this) { networks.toMap() to tethered }
            return resolve(links, names)
        }

        override fun watchFallback(address: AndroidLanAddress, poll: () -> Unit): AutoCloseable? {
            if (linkWatcher != null && address.networkHandle != null) return null
            // Tethering callbacks report membership, but do not report IP or prefix changes.
            val seconds = if (tetherWatcher != null) 30L else 5L
            val timer = worker.scheduleWithFixedDelay(poll, seconds, seconds, TimeUnit.SECONDS)
            return AutoCloseable { timer.cancel(false) }
        }

        override fun close() {
            linkWatcher?.close()
            tetherWatcher?.close()
        }
    }

    private fun LinkProperties.ipv4Links(): Set<Triple<String, String, Int>> {
        val name = interfaceName ?: return emptySet()
        return linkAddresses.mapNotNull { link ->
            (link.address as? Inet4Address)?.hostAddress?.let { Triple(name, it, link.prefixLength) }
        }.toSet()
    }

    private val linkRequest by lazy {
        NetworkRequest.Builder()
            .addTransportType(NetworkCapabilities.TRANSPORT_WIFI)
            .addTransportType(NetworkCapabilities.TRANSPORT_ETHERNET)
            .addCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
            .build()
    }

    private fun currentLinks(context: Context): AndroidLanLinks = runCatching {
        val connectivity = context.getSystemService(ConnectivityManager::class.java) ?: return emptyMap()
        connectivity.snapshotVisibleNetworks { network, caps ->
            val matches = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) linkRequest.canBeSatisfiedBy(caps)
            else caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN) &&
                caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_TRUSTED) &&
                caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_RESTRICTED) &&
                (caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) || caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET))
            if (matches) connectivity.getLinkProperties(network)?.ipv4Links() else null
        }
    }.getOrDefault(emptyMap())

    private fun watchLinks(context: Context, changed: (AndroidLanAddressLoss) -> Unit): AutoCloseable? = runCatching {
        val manager = context.getSystemService(ConnectivityManager::class.java) ?: return null
        val callback = object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: Network) {
                // API 26+ guarantees an initial onLinkPropertiesChanged after onAvailable.
                if (Build.VERSION.SDK_INT < 26) manager.getLinkProperties(network)?.let { onLinkPropertiesChanged(network, it) }
            }

            override fun onLost(network: Network) {
                changed(AndroidLanAddressLoss(lostNetwork = network.networkHandle))
            }

            override fun onLinkPropertiesChanged(network: Network, properties: LinkProperties) {
                changed(AndroidLanAddressLoss(changedNetwork = network.networkHandle, currentLinks = properties.ipv4Links()))
            }
        }
        manager.registerNetworkCallback(linkRequest, callback)
        AutoCloseable { runCatching { manager.unregisterNetworkCallback(callback) } }
    }.getOrNull()

    @TargetApi(36)
    private fun watchTethering(context: Context, changed: (Set<String>) -> Unit): AutoCloseable? = runCatching {
        val manager = context.getSystemService(TetheringManager::class.java) ?: return null
        val callback = object : TetheringManager.TetheringEventCallback {
            override fun onTetheredInterfacesChanged(interfaces: Set<TetheringInterface>) {
                changed(interfaces.filter { it.type == TetheringManager.TETHERING_WIFI }.map { it.`interface` }.toSet())
            }
        }
        manager.registerTetheringEventCallback(worker, callback)
        AutoCloseable { runCatching { manager.unregisterTetheringEventCallback(callback) } }
    }.getOrNull()
}

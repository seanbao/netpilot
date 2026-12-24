package app.netpilot.android

import app.netpilot.contract.v1.RuntimeNetworkContextSnapshot
import app.netpilot.contract.v1.RuntimeNetworkTransport
import java.util.concurrent.atomic.AtomicBoolean

internal enum class AndroidRoutingNetworkTransport {
    WIFI,
    ETHERNET,
    CELLULAR,
    OTHER,
}

/** Minimal projection; the private digest exposes no framework Network or raw link identity. */
internal data class AndroidRoutingNetworkContext(
    val androidNetworkGeneration: Long,
    val revision: Long,
    val transport: AndroidRoutingNetworkTransport,
    val metered: Boolean,
    val ipv4Available: Boolean,
    val ipv6Available: Boolean,
    val dnsEpoch: Long,
    val routeEpoch: Long,
    val stableUnderlaySHA256: String = "",
) {
    init {
        require(androidNetworkGeneration > 0)
        require(revision > 0)
        require(ipv4Available || ipv6Available)
        require(dnsEpoch > 0 && routeEpoch > 0)
        require(stableUnderlaySHA256.isEmpty() || Regex("sha256:[0-9a-f]{64}").matches(stableUnderlaySHA256))
    }

    fun toProto(): RuntimeNetworkContextSnapshot = RuntimeNetworkContextSnapshot.newBuilder()
        .setAndroidNetworkGeneration(androidNetworkGeneration)
        .setRevision(revision)
        .setTransport(
            when (transport) {
                AndroidRoutingNetworkTransport.WIFI -> RuntimeNetworkTransport.RUNTIME_NETWORK_TRANSPORT_WIFI
                AndroidRoutingNetworkTransport.ETHERNET -> RuntimeNetworkTransport.RUNTIME_NETWORK_TRANSPORT_ETHERNET
                AndroidRoutingNetworkTransport.CELLULAR -> RuntimeNetworkTransport.RUNTIME_NETWORK_TRANSPORT_CELLULAR
                AndroidRoutingNetworkTransport.OTHER -> RuntimeNetworkTransport.RUNTIME_NETWORK_TRANSPORT_OTHER
            },
        )
        .setMetered(metered)
        .setIpv4Available(ipv4Available)
        .setIpv6Available(ipv6Available)
        .setDnsEpoch(dnsEpoch)
        .setRouteEpoch(routeEpoch)
        .setStableUnderlaySha256(stableUnderlaySHA256)
        .build()
}

internal fun interface AndroidRoutingNetworkContextChangePort {
    fun subscribe(onChange: () -> Unit): AutoCloseable
}

internal interface AndroidRoutingNetworkContextPublisher {
    fun publish(source: AndroidPhysicalUnderlaySourceUpdate<*>)
    fun setCommittedRevision(epoch: AndroidVpnPhysicalEpoch, generation: Long, revision: Long?)
    fun retire(epoch: AndroidVpnPhysicalEpoch, generation: Long)
}

/** Process authority fenced by the physical-underlay owner generation and callback revision. */
internal object AndroidRoutingNetworkContextAuthority : AndroidRoutingNetworkContextChangePort,
    AndroidRoutingNetworkContextPublisher {
    private data class Owner(
        val physicalEpoch: AndroidVpnPhysicalEpoch,
        val monitorGeneration: Long,
        val revision: Long,
        val context: AndroidRoutingNetworkContext?,
        val retired: Boolean = false,
        val suspended: Boolean = false,
    )

    private val lock = Any()
    // Publish the committed tuple and suspension flag as one immutable
    // snapshot so frequent native-source checks need no listener lock.
    @Volatile private var owner: Owner? = null
    private class Subscription(val onChange: () -> Unit) {
        val closed = AtomicBoolean(false)
    }
    private val subscriptions = linkedSetOf<Subscription>()

    override fun subscribe(onChange: () -> Unit): AutoCloseable {
        val subscription = Subscription(onChange)
        synchronized(lock) {
            check(subscriptions.size < MAX_SUBSCRIPTIONS) { "routing network listener bound exhausted" }
            subscriptions.add(subscription)
        }
        return AutoCloseable {
            subscription.closed.set(true)
            synchronized(lock) { subscriptions.remove(subscription) }
        }
    }

    // During a route transaction no context may be used for new observations.
    // Compensation can restore only the last publication of this exact owner.
    override fun setCommittedRevision(epoch: AndroidVpnPhysicalEpoch, generation: Long, revision: Long?) {
        val listeners = synchronized(lock) {
            val current = owner ?: return
            if (current.physicalEpoch != epoch || current.monitorGeneration != generation ||
                current.retired || current.context == null || (revision != null && current.revision != revision)) return
            val suspended = revision == null
            if (current.suspended == suspended) return
            owner = current.copy(suspended = suspended)
            subscriptions.toList()
        }
        notifyChanged(listeners)
    }

    override fun retire(epoch: AndroidVpnPhysicalEpoch, generation: Long) {
        val listeners = synchronized(lock) {
            val current = owner ?: return
            if (current.physicalEpoch != epoch || current.monitorGeneration != generation || current.retired) return
            owner = current.copy(retired = true, context = null)
            val wasAvailable = current.context != null && !current.suspended
            if (!wasAvailable) return
            subscriptions.toList()
        }
        notifyChanged(listeners)
    }

    override fun publish(source: AndroidPhysicalUnderlaySourceUpdate<*>) {
        val notify = synchronized(lock) {
            val update = source.update
            val previous = owner
            val newerOwner = previous == null ||
                update.ownerGeneration > previous.monitorGeneration ||
                !previous.retired && update.ownerGeneration == previous.monitorGeneration &&
                source.physicalEpoch == previous.physicalEpoch && update.revision > previous.revision
            if (!newerOwner) return
            val previousContext = previous?.takeUnless { it.suspended }?.context
            val context = when (update) {
                is AndroidPhysicalNetworkReady<*> -> if (update.ipv4Available || update.ipv6Available) {
                    AndroidRoutingNetworkContext(
                        androidNetworkGeneration = update.ownerGeneration,
                        revision = update.revision,
                        transport = update.transport,
                        metered = update.expensive,
                        ipv4Available = update.ipv4Available,
                        ipv6Available = update.ipv6Available,
                        dnsEpoch = update.revision,
                        routeEpoch = update.revision,
                        stableUnderlaySHA256 = update.stableUnderlaySHA256,
                    )
                } else {
                    null
                }
                is AndroidPhysicalNetworkInvalidated -> null
            }
            owner = Owner(source.physicalEpoch, update.ownerGeneration, update.revision, context)
            if (context == previousContext) emptyList() else subscriptions.toList()
        }
        // No authority lock is held across controller or native calls. Callbacks read the
        // latest context again, so delayed delivery can never renew an earlier network.
        val ready = source.update as? AndroidPhysicalNetworkReady<*>
        val current = snapshot()
        if (ready != null && current != null && current.androidNetworkGeneration == ready.ownerGeneration &&
            current.revision == ready.revision
        ) {
            runCatching { AndroidNetworkLearning.process.observe(ready) }
        }
        notifyChanged(notify)
    }

    private fun notifyChanged(listeners: List<Subscription>) {
        listeners.forEach { subscription ->
            if (!subscription.closed.get()) runCatching { subscription.onChange() }
                .onFailure { NetpilotLog.w("NetpilotNetwork", "routing context refresh failed", it) }
        }
    }

    fun snapshot(): AndroidRoutingNetworkContext? = owner?.takeUnless { it.suspended }?.context

    internal fun resetForTest() {
        synchronized(lock) {
            owner = null
            subscriptions.forEach { it.closed.set(true) }
            subscriptions.clear()
        }
    }

    internal const val MAX_SUBSCRIPTIONS = 8
}

package app.netpilot.android

import app.netpilot.contract.v1.RuntimeNetworkContextSnapshot
import app.netpilot.contract.v1.RuntimeNetworkTransport

internal enum class AndroidRoutingNetworkTransport {
    WIFI,
    ETHERNET,
    CELLULAR,
    OTHER,
}

/** Minimal context projection. It intentionally contains no framework Network or link identity. */
internal data class AndroidRoutingNetworkContext(
    val androidNetworkGeneration: Long,
    val revision: Long,
    val transport: AndroidRoutingNetworkTransport,
    val metered: Boolean,
    val ipv4Available: Boolean,
    val ipv6Available: Boolean,
    val dnsEpoch: Long,
    val routeEpoch: Long,
) {
    init {
        require(androidNetworkGeneration > 0)
        require(revision > 0)
        require(ipv4Available || ipv6Available)
        require(dnsEpoch > 0 && routeEpoch > 0)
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
        .build()
}

/** Process authority fenced by the physical-underlay owner generation and callback revision. */
internal object AndroidRoutingNetworkContextAuthority {
    private data class Owner(
        val physicalEpoch: AndroidVpnPhysicalEpoch,
        val monitorGeneration: Long,
        val revision: Long,
    )

    private val lock = Any()
    private var owner: Owner? = null
    private var context: AndroidRoutingNetworkContext? = null

    fun publish(source: AndroidPhysicalUnderlaySourceUpdate<*>) {
        synchronized(lock) {
            val update = source.update
            val previous = owner
            val newerOwner = previous == null ||
                update.ownerGeneration > previous.monitorGeneration ||
                update.ownerGeneration == previous.monitorGeneration &&
                source.physicalEpoch == previous.physicalEpoch && update.revision > previous.revision
            if (!newerOwner) return
            owner = Owner(source.physicalEpoch, update.ownerGeneration, update.revision)
            context = when (update) {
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
                    )
                } else {
                    null
                }
                is AndroidPhysicalNetworkInvalidated -> null
            }
        }
    }

    fun snapshot(): AndroidRoutingNetworkContext? = synchronized(lock) { context }

    internal fun resetForTest() {
        synchronized(lock) {
            owner = null
            context = null
        }
    }
}

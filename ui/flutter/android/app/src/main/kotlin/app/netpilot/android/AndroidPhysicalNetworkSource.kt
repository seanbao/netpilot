package app.netpilot.android

import java.net.Inet4Address
import java.net.InetAddress

internal fun isUsableUnicastLinkAddress(address: InetAddress): Boolean =
    !address.isLinkLocalAddress && !address.isLoopbackAddress &&
        !address.isAnyLocalAddress && !address.isMulticastAddress

internal inline fun <reified T : InetAddress> List<InetAddress>.hasUsableLinkAddress(): Boolean =
    any { it is T && isUsableUnicastLinkAddress(it) }

/** IPv4 sockets bind an individual address. IPv6 temporary addresses share a routed prefix. */
internal fun routingAddressIdentity(address: InetAddress, prefixLength: Int): String? {
    if (!isUsableUnicastLinkAddress(address)) return null
    val bytes = address.address
    require(prefixLength in 0..bytes.size * 8)
    if (address is Inet4Address) return "${address.hostAddress}/$prefixLength"
    for (i in bytes.indices) {
        val prefixBits = (prefixLength - 8 * i).coerceIn(0, 8)
        bytes[i] = (bytes[i].toInt() and (0xff shl (8 - prefixBits))).toByte()
    }
    return "${InetAddress.getByAddress(bytes).hostAddress}/$prefixLength"
}

internal enum class AndroidPhysicalNetworkEvidence {
    LIFECYCLE,
    ACTIVE_REQUEST_CALLBACK,
    BEST_MATCHING_CALLBACK,
    REGISTRATION_FAILURE,
}

internal enum class AndroidPhysicalNetworkInvalidationReason {
    AWAITING_NETWORK,
    AWAITING_CAPABILITIES,
    AWAITING_LINK_PROPERTIES,
    REPLACED_AWAITING_METADATA,
    LOST,
    NO_INTERNET,
    VPN_TRANSPORT,
    UNVALIDATED,
    SUSPENDED,
    BLOCKED,
    DNS_MISSING,
    LINK_ADDRESSES_MISSING,
    CALLBACK_UNAVAILABLE,
    REGISTRATION_FAILED,
    STOPPED,
}

internal data class AndroidPhysicalNetworkCapabilities(
    val hasInternet: Boolean,
    val isVpn: Boolean,
    val validated: Boolean,
    val notSuspended: Boolean?,
    val notMetered: Boolean,
    val notCongested: Boolean?,
    val transport: AndroidRoutingNetworkTransport = AndroidRoutingNetworkTransport.OTHER,
)

internal data class AndroidPhysicalNetworkLinkProperties(
    val interfaceName: String,
    val interfaceIndex: Int,
    val dnsServers: List<String>,
    val ipv4Available: Boolean = true,
    val ipv6Available: Boolean = false,
    val stableUnderlaySHA256: String = "",
    val routingAddresses: Set<String> = emptySet(),
)

internal sealed interface AndroidPhysicalNetworkUpdate<out NetworkValue : Any> {
    val ownerGeneration: Long
    val revision: Long
    val evidence: AndroidPhysicalNetworkEvidence
}

internal data class AndroidPhysicalNetworkReady<NetworkValue : Any>(
    override val ownerGeneration: Long,
    override val revision: Long,
    override val evidence: AndroidPhysicalNetworkEvidence,
    val network: NetworkValue,
    val networkHandle: Long,
    val interfaceName: String,
    val interfaceIndex: Int,
    val expensive: Boolean,
    val constrained: Boolean,
    val dnsServers: List<String>,
    val transport: AndroidRoutingNetworkTransport = AndroidRoutingNetworkTransport.OTHER,
    val ipv4Available: Boolean = true,
    val ipv6Available: Boolean = false,
    val stableUnderlaySHA256: String = "",
    val routingAddresses: Set<String> = emptySet(),
    val learningLink: AndroidLearningLink? = null,
) : AndroidPhysicalNetworkUpdate<NetworkValue> {
    init {
        require(ownerGeneration > 0L) { "physical network owner generation must be positive" }
        require(revision > 0L) { "ready physical network revision must be positive" }
        require(dnsServers.isNotEmpty()) { "ready physical network requires DNS servers" }
        require(
            dnsServers == dnsServers.map(String::trim).filter(String::isNotBlank).distinct(),
        ) {
            "ready physical network DNS servers must be normalized and distinct"
        }
    }
}

internal data class AndroidPhysicalNetworkInvalidated(
    override val ownerGeneration: Long,
    override val revision: Long,
    override val evidence: AndroidPhysicalNetworkEvidence,
    val previousNetworkHandle: Long?,
    val candidateNetworkHandle: Long?,
    val reason: AndroidPhysicalNetworkInvalidationReason,
) : AndroidPhysicalNetworkUpdate<Nothing> {
    init {
        require(ownerGeneration > 0L) { "physical network owner generation must be positive" }
        require(revision >= 0L) { "physical network revision must not be negative" }
    }
}

internal enum class AndroidPhysicalNetworkRegistrationMode(
    val callbackEvidence: AndroidPhysicalNetworkEvidence,
    /** Whether the framework itself can deliver callbacks on the supplied dedicated Handler. */
    val frameworkCallbackUsesDedicatedHandler: Boolean,
) {
    API_24_25_ACTIVE_REQUEST(
        callbackEvidence = AndroidPhysicalNetworkEvidence.ACTIVE_REQUEST_CALLBACK,
        frameworkCallbackUsesDedicatedHandler = false,
    ),
    API_26_30_ACTIVE_REQUEST_WITH_HANDLER(
        callbackEvidence = AndroidPhysicalNetworkEvidence.ACTIVE_REQUEST_CALLBACK,
        frameworkCallbackUsesDedicatedHandler = true,
    ),
    API_31_PLUS_BEST_MATCHING_WITH_HANDLER(
        callbackEvidence = AndroidPhysicalNetworkEvidence.BEST_MATCHING_CALLBACK,
        frameworkCallbackUsesDedicatedHandler = true,
    ),
    ;

    /** Every mode reduces callback events on one dedicated HandlerThread. */
    val reducerUsesDedicatedHandler: Boolean
        get() = true
}

internal object AndroidPhysicalNetworkRegistrationPlanner {
    private const val ANDROID_N = 24
    private const val ANDROID_O = 26
    private const val ANDROID_S = 31

    fun mode(sdkInt: Int): AndroidPhysicalNetworkRegistrationMode {
        require(sdkInt >= ANDROID_N) {
            "authoritative physical network source requires Android API 24+"
        }
        return when {
            sdkInt >= ANDROID_S ->
                AndroidPhysicalNetworkRegistrationMode.API_31_PLUS_BEST_MATCHING_WITH_HANDLER
            sdkInt >= ANDROID_O ->
                AndroidPhysicalNetworkRegistrationMode.API_26_30_ACTIVE_REQUEST_WITH_HANDLER
            else -> AndroidPhysicalNetworkRegistrationMode.API_24_25_ACTIVE_REQUEST
        }
    }
}

/**
 * Reduces callback-local capabilities and link properties into one authoritative physical-network
 * update. It never queries ConnectivityManager and never combines metadata from different handles.
 */
internal class AndroidPhysicalNetworkReducer<NetworkValue : Any>(
    private val ownerGeneration: Long,
    private val callbackEvidence: AndroidPhysicalNetworkEvidence,
) {
    private data class Candidate<NetworkValue : Any>(
        val network: NetworkValue,
        val handle: Long,
        var capabilities: AndroidPhysicalNetworkCapabilities? = null,
        var linkProperties: AndroidPhysicalNetworkLinkProperties? = null,
        var learningLink: AndroidLearningLink? = null,
        var blocked: Boolean? = false,
    )

    private val lock = Any()
    private var revision = 0L
    private var acceptingCallbacks = true
    private var stopped = false
    private var awaitInitialUnblocked = false
    private var candidate: Candidate<NetworkValue>? = null
    private var currentUpdate: AndroidPhysicalNetworkUpdate<NetworkValue>

    init {
        require(ownerGeneration > 0L) { "physical network owner generation must be positive" }
        require(
            callbackEvidence == AndroidPhysicalNetworkEvidence.ACTIVE_REQUEST_CALLBACK ||
                callbackEvidence == AndroidPhysicalNetworkEvidence.BEST_MATCHING_CALLBACK,
        ) {
            "physical network callback evidence must identify a registration strategy"
        }
        currentUpdate = AndroidPhysicalNetworkInvalidated(
            ownerGeneration = ownerGeneration,
            revision = revision,
            evidence = AndroidPhysicalNetworkEvidence.LIFECYCLE,
            previousNetworkHandle = null,
            candidateNetworkHandle = null,
            reason = AndroidPhysicalNetworkInvalidationReason.AWAITING_NETWORK,
        )
    }

    fun snapshot(): AndroidPhysicalNetworkUpdate<NetworkValue> = synchronized(lock) {
        currentUpdate
    }

    // The replacement callback must establish its own complete tuple, even if Android
    // chooses the previous handle. Keep this monitor's revision strictly monotonic.
    fun beginReobservation(requireUnblocked: Boolean): AndroidPhysicalNetworkInvalidated? =
        synchronized(lock) {
            if (!acceptingCallbacks) return@synchronized null
            candidate = null
            awaitInitialUnblocked = requireUnblocked
            invalidateLocked(
                previousNetworkHandle = null,
                candidateNetworkHandle = null,
                reason = AndroidPhysicalNetworkInvalidationReason.AWAITING_NETWORK,
                evidence = AndroidPhysicalNetworkEvidence.LIFECYCLE,
            )
        }

    fun onAvailable(
        network: NetworkValue,
        networkHandle: Long,
    ): AndroidPhysicalNetworkUpdate<NetworkValue>? = synchronized(lock) {
        if (!acceptingCallbacks) return@synchronized null
        val previousHandle = candidate?.handle
        if (previousHandle == networkHandle) {
            // Best-matching callbacks may repeat onAvailable for the same Network. Its existing
            // callback-local metadata and Ready route remain authoritative until an actual change.
            return@synchronized null
        }
        candidate = Candidate(
            network = network,
            handle = networkHandle,
            blocked = if (awaitInitialUnblocked) null else false,
        )
        invalidateLocked(
            previousNetworkHandle = previousHandle,
            candidateNetworkHandle = networkHandle,
            reason = if (previousHandle != null && previousHandle != networkHandle) {
                AndroidPhysicalNetworkInvalidationReason.REPLACED_AWAITING_METADATA
            } else {
                AndroidPhysicalNetworkInvalidationReason.AWAITING_CAPABILITIES
            },
            evidence = callbackEvidence,
        )
    }

    fun onCapabilitiesChanged(
        networkHandle: Long,
        capabilities: AndroidPhysicalNetworkCapabilities,
    ): AndroidPhysicalNetworkUpdate<NetworkValue>? = synchronized(lock) {
        if (!acceptingCallbacks) return@synchronized null
        val current = candidate?.takeIf { it.handle == networkHandle }
            ?: return@synchronized null
        if (current.capabilities == capabilities) return@synchronized null
        current.capabilities = capabilities
        evaluateLocked(current)
    }

    fun onLinkPropertiesChanged(
        networkHandle: Long,
        linkProperties: AndroidPhysicalNetworkLinkProperties,
        learningLink: AndroidLearningLink? = null,
    ): AndroidPhysicalNetworkUpdate<NetworkValue>? = synchronized(lock) {
        if (!acceptingCallbacks) return@synchronized null
        val current = candidate?.takeIf { it.handle == networkHandle }
            ?: return@synchronized null
        // Keep the latest hint for a future publication. A shadow measurement alone
        // cannot cause a revision, notify observers or trigger a route transition.
        current.learningLink = learningLink
        if (current.linkProperties == linkProperties) return@synchronized null
        current.linkProperties = linkProperties
        evaluateLocked(current)
    }

    fun onLost(networkHandle: Long): AndroidPhysicalNetworkUpdate<NetworkValue>? =
        synchronized(lock) {
            if (!acceptingCallbacks) return@synchronized null
            val current = candidate?.takeIf { it.handle == networkHandle }
                ?: return@synchronized null
            candidate = null
            invalidateLocked(
                previousNetworkHandle = current.handle,
                candidateNetworkHandle = null,
                reason = AndroidPhysicalNetworkInvalidationReason.LOST,
                evidence = callbackEvidence,
            )
        }

    fun onBlockedStatusChanged(
        networkHandle: Long,
        blocked: Boolean,
    ): AndroidPhysicalNetworkUpdate<NetworkValue>? = synchronized(lock) {
        if (!acceptingCallbacks) return@synchronized null
        val current = candidate?.takeIf { it.handle == networkHandle }
            ?: return@synchronized null
        if (current.blocked == blocked) return@synchronized null
        current.blocked = blocked
        evaluateLocked(current)
    }

    fun onUnavailable(): AndroidPhysicalNetworkUpdate<NetworkValue>? = synchronized(lock) {
        if (!acceptingCallbacks) return@synchronized null
        val previousHandle = candidate?.handle
        candidate = null
        invalidateLocked(
            previousNetworkHandle = previousHandle,
            candidateNetworkHandle = null,
            reason = AndroidPhysicalNetworkInvalidationReason.CALLBACK_UNAVAILABLE,
            evidence = callbackEvidence,
        )
    }

    fun onRegistrationFailed(): AndroidPhysicalNetworkUpdate<NetworkValue>? =
        synchronized(lock) {
            if (!acceptingCallbacks) return@synchronized null
            val previousHandle = candidate?.handle
            candidate = null
            acceptingCallbacks = false
            invalidateLocked(
                previousNetworkHandle = previousHandle,
                candidateNetworkHandle = null,
                reason = AndroidPhysicalNetworkInvalidationReason.REGISTRATION_FAILED,
                evidence = AndroidPhysicalNetworkEvidence.REGISTRATION_FAILURE,
            )
        }

    fun stop(): AndroidPhysicalNetworkUpdate<NetworkValue>? = synchronized(lock) {
        if (stopped) return@synchronized null
        stopped = true
        acceptingCallbacks = false
        val previousHandle = candidate?.handle
        candidate = null
        invalidateLocked(
            previousNetworkHandle = previousHandle,
            candidateNetworkHandle = null,
            reason = AndroidPhysicalNetworkInvalidationReason.STOPPED,
            evidence = AndroidPhysicalNetworkEvidence.LIFECYCLE,
        )
    }

    private fun evaluateLocked(
        current: Candidate<NetworkValue>,
    ): AndroidPhysicalNetworkUpdate<NetworkValue> {
        val capabilities = current.capabilities
            ?: return invalidateCandidateLocked(
                current,
                AndroidPhysicalNetworkInvalidationReason.AWAITING_CAPABILITIES,
            )
        val linkProperties = current.linkProperties
        if (linkProperties != null && !linkProperties.ipv4Available && !linkProperties.ipv6Available) {
            return invalidateCandidateLocked(
                current,
                AndroidPhysicalNetworkInvalidationReason.LINK_ADDRESSES_MISSING,
            )
        }
        val invalidCapability = when {
            !capabilities.hasInternet -> AndroidPhysicalNetworkInvalidationReason.NO_INTERNET
            capabilities.isVpn -> AndroidPhysicalNetworkInvalidationReason.VPN_TRANSPORT
            current.blocked == true -> AndroidPhysicalNetworkInvalidationReason.BLOCKED
            current.blocked == null -> AndroidPhysicalNetworkInvalidationReason.AWAITING_NETWORK
            capabilities.notSuspended == false -> AndroidPhysicalNetworkInvalidationReason.SUSPENDED
            !capabilities.validated -> AndroidPhysicalNetworkInvalidationReason.UNVALIDATED
            else -> null
        }
        if (invalidCapability != null) {
            return invalidateCandidateLocked(current, invalidCapability)
        }
        if (linkProperties == null) {
            return invalidateCandidateLocked(
                current,
                AndroidPhysicalNetworkInvalidationReason.AWAITING_LINK_PROPERTIES,
            )
        }
        val dnsServers = linkProperties.dnsServers
            .map(String::trim)
            .filter(String::isNotBlank)
            .distinct()
        if (dnsServers.isEmpty()) {
            return invalidateCandidateLocked(
                current,
                AndroidPhysicalNetworkInvalidationReason.DNS_MISSING,
            )
        }
        revision = nextRevision(revision)
        return AndroidPhysicalNetworkReady(
            ownerGeneration = ownerGeneration,
            revision = revision,
            evidence = callbackEvidence,
            network = current.network,
            networkHandle = current.handle,
            interfaceName = linkProperties.interfaceName.trim(),
            interfaceIndex = linkProperties.interfaceIndex,
            expensive = !capabilities.notMetered,
            constrained = capabilities.notCongested == false,
            dnsServers = dnsServers,
            transport = capabilities.transport,
            ipv4Available = linkProperties.ipv4Available,
            ipv6Available = linkProperties.ipv6Available,
            routingAddresses = linkProperties.routingAddresses,
            learningLink = current.learningLink,
            stableUnderlaySHA256 = AndroidStableUnderlayProof.bindCapabilities(
                linkProof = linkProperties.stableUnderlaySHA256,
                transport = capabilities.transport.name,
                metered = !capabilities.notMetered,
                notCongested = capabilities.notCongested,
                notSuspended = capabilities.notSuspended,
            ),
        ).also { currentUpdate = it }
    }

    private fun invalidateCandidateLocked(
        current: Candidate<NetworkValue>,
        reason: AndroidPhysicalNetworkInvalidationReason,
    ): AndroidPhysicalNetworkInvalidated = invalidateLocked(
        previousNetworkHandle = current.handle,
        candidateNetworkHandle = current.handle,
        reason = reason,
        evidence = callbackEvidence,
    )

    private fun invalidateLocked(
        previousNetworkHandle: Long?,
        candidateNetworkHandle: Long?,
        reason: AndroidPhysicalNetworkInvalidationReason,
        evidence: AndroidPhysicalNetworkEvidence,
    ): AndroidPhysicalNetworkInvalidated {
        revision = nextRevision(revision)
        return AndroidPhysicalNetworkInvalidated(
            ownerGeneration = ownerGeneration,
            revision = revision,
            evidence = evidence,
            previousNetworkHandle = previousNetworkHandle,
            candidateNetworkHandle = candidateNetworkHandle,
            reason = reason,
        ).also { currentUpdate = it }
    }

    private fun nextRevision(current: Long): Long {
        check(current != Long.MAX_VALUE) { "physical network revision exhausted" }
        return current + 1L
    }
}

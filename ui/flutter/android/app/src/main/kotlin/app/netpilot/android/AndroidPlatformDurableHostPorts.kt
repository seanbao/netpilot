package app.netpilot.android

import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.ServerSocket

/** One Core artifact implementation shared by Start and active-session Reload preparation. */
internal class AndroidPlatformTunnelArtifactWorkerPort(
    private val prepareArtifact: (AndroidTunnelArtifactRequest) -> AndroidPreparedTunnelArtifact,
) : AndroidPlatformStartCoreArtifactPort, AndroidPlatformReloadCoreArtifactPort {
    constructor(preparer: AndroidTunnelArtifactPreparer) : this(preparer::prepare)

    override fun prepare(request: AndroidTunnelArtifactRequest): AndroidPreparedTunnelArtifact =
        prepareArtifact(request)
}

/** Framework-neutral VPN permission probe used by the Start preparation worker. */
internal class AndroidPlatformStartVpnPermissionDecisionPort(
    private val permissionRequired: () -> Boolean,
) : AndroidPlatformStartPermissionDecisionPort {
    override fun decide(): AndroidPlatformStartPermissionDecision =
        if (permissionRequired()) {
            AndroidPlatformStartPermissionDecision.Required
        } else {
            AndroidPlatformStartPermissionDecision.Granted
        }
}

/** Allocates one local Mihomo Clash API port without coupling the worker graph to native bindings. */
internal class AndroidPlatformStartClashPortAllocator(
    private val allocate: (preferredPort: Int) -> Int,
    private val preferredPort: Int = DEFAULT_PREFERRED_PORT,
) : AndroidPlatformStartClashPortPort {
    init {
        require(preferredPort in 1..65535) { "preferred Clash port is invalid" }
    }

    override fun clashPort(): Int = allocate(preferredPort)

    private companion object {
        const val DEFAULT_PREFERRED_PORT = 39_100
    }
}

/** Best-effort loopback reservation used only to choose the port injected into the next artifact. */
internal fun allocateLoopbackClashPort(preferredPort: Int): Int {
    require(preferredPort in 1..65535) { "preferred Clash port is invalid" }
    val loopback = InetAddress.getByName("127.0.0.1")
    fun bind(port: Int): Int = ServerSocket().use { socket ->
        socket.reuseAddress = false
        socket.bind(InetSocketAddress(loopback, port))
        socket.localPort
    }
    return runCatching { bind(preferredPort) }.getOrElse { bind(0) }
}

/**
 * Narrow notification refresh adapter.
 *
 * The process/Service boundary supplies a receipt-bearing result. Only a proved NoActive request
 * may settle as a no-op; an Active request without its exact Service owner is rejected before
 * dispatch. Exceptions and post-dispatch ambiguity remain outcome-uncertain and are interpreted by
 * the durable notification worker rather than swallowed here.
 */
internal class AndroidPlatformActiveNotificationPublisher(
    private val refreshActiveNotification:
        (AndroidPlatformPublishNotificationRequest) -> AndroidPlatformNotificationPublicationResult,
) : AndroidPlatformPublishNotificationPort {
    override fun publish(
        request: AndroidPlatformPublishNotificationRequest,
    ): AndroidPlatformPublishNotificationOutcome {
        require(request.operation == AndroidHostCommandOperation.UpdateUiPreferences) {
            "notification refresh only supports UI preference commands"
        }
        return when (val result = refreshActiveNotification(request)) {
            is AndroidPlatformNotificationPublicationResult.Refreshed ->
                AndroidPlatformPublishNotificationOutcome.Succeeded(result.externalWitnessID)
            is AndroidPlatformNotificationPublicationResult.NoActive ->
                AndroidPlatformPublishNotificationOutcome.Succeeded(result.externalWitnessID)
            is AndroidPlatformNotificationPublicationResult.RejectedBeforeDispatch ->
                AndroidPlatformPublishNotificationOutcome.RetryableRejectedBeforeDispatch(
                    externalWitnessID = result.externalWitnessID,
                    detail = result.detail,
                )
            is AndroidPlatformNotificationPublicationResult.OutcomeUncertain ->
                AndroidPlatformPublishNotificationOutcome.OutcomeUncertain(result.detail)
        }
    }
}

package app.netpilot.android

import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.net.NetworkCapabilities
import java.net.Inet4Address
import java.net.Inet6Address
import android.net.NetworkRequest
import android.os.Build
import android.os.Handler
import android.os.HandlerThread
import android.os.Looper
import android.system.OsConstants
import java.net.InetAddress
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicReference

internal data class AndroidPhysicalNetworkRequestSpec(
    val requireInternet: Boolean,
    val requireNotVpn: Boolean,
    val requireValidated: Boolean,
)

internal object AndroidPhysicalNetworkRequestContract {
    val AUTHORITATIVE = AndroidPhysicalNetworkRequestSpec(
        requireInternet = true,
        requireNotVpn = true,
        requireValidated = false,
    )
}

internal object AndroidPhysicalNetworkRegistrationFailureCleanup {
    fun rethrow(
        original: Throwable,
        cleanupActions: List<() -> Unit>,
    ): Nothing {
        cleanupActions.forEach { cleanup ->
            try {
                cleanup()
            } catch (failure: Throwable) {
                if (failure !== original) {
                    original.addSuppressed(failure)
                }
            }
        }
        throw original
    }
}

internal sealed interface AndroidPhysicalNetworkCallbackEvent<out NetworkValue : Any>

internal data class AndroidPhysicalNetworkAvailable<NetworkValue : Any>(
    val network: NetworkValue,
    val networkHandle: Long,
) : AndroidPhysicalNetworkCallbackEvent<NetworkValue>

internal data class AndroidPhysicalNetworkCapabilitiesChanged(
    val networkHandle: Long,
    val capabilities: AndroidPhysicalNetworkCapabilities,
) : AndroidPhysicalNetworkCallbackEvent<Nothing>

internal data class AndroidPhysicalNetworkLinkPropertiesChanged(
    val networkHandle: Long,
    val linkProperties: AndroidPhysicalNetworkLinkProperties,
    val learningLink: AndroidLearningLink? = null,
) : AndroidPhysicalNetworkCallbackEvent<Nothing>

internal data class AndroidPhysicalNetworkLost(
    val networkHandle: Long,
) : AndroidPhysicalNetworkCallbackEvent<Nothing>

internal data class AndroidPhysicalNetworkBlockedStatusChanged(
    val networkHandle: Long,
    val blocked: Boolean,
) : AndroidPhysicalNetworkCallbackEvent<Nothing>

internal data object AndroidPhysicalNetworkUnavailable :
    AndroidPhysicalNetworkCallbackEvent<Nothing>

/** Pure callback-event dispatcher; Android threading is supplied by the registration adapter. */
internal class AndroidPhysicalNetworkCallbackDispatcher<NetworkValue : Any>(
    private val reducer: AndroidPhysicalNetworkReducer<NetworkValue>,
    private val publish: (AndroidPhysicalNetworkUpdate<NetworkValue>) -> Unit,
) {
    /*
     * Reduction and publication share this ordering lock, but the reducer's private state lock is
     * released before external code is invoked. This preserves exact callback order without
     * allowing a slow coordinator/effect listener to block snapshot reads or reducer state access.
     */
    private val dispatchLock = Any()

    fun publishInitial(): Boolean = synchronized(dispatchLock) {
        publish(reducer.snapshot())
        true
    }

    fun accept(event: AndroidPhysicalNetworkCallbackEvent<NetworkValue>): Boolean =
        synchronized(dispatchLock) {
        val update = when (event) {
            is AndroidPhysicalNetworkAvailable ->
                reducer.onAvailable(event.network, event.networkHandle)
            is AndroidPhysicalNetworkCapabilitiesChanged ->
                reducer.onCapabilitiesChanged(event.networkHandle, event.capabilities)
            is AndroidPhysicalNetworkLinkPropertiesChanged ->
                reducer.onLinkPropertiesChanged(event.networkHandle, event.linkProperties, event.learningLink)
            is AndroidPhysicalNetworkLost -> reducer.onLost(event.networkHandle)
            is AndroidPhysicalNetworkBlockedStatusChanged ->
                reducer.onBlockedStatusChanged(event.networkHandle, event.blocked)
            AndroidPhysicalNetworkUnavailable -> reducer.onUnavailable()
        } ?: return@synchronized false
        publish(update)
        true
    }

    fun beginReobservation(requireUnblocked: Boolean) = synchronized(dispatchLock) {
        reducer.beginReobservation(requireUnblocked)?.let(publish)
    }

    fun registrationFailed(): Boolean = synchronized(dispatchLock) {
        val update = reducer.onRegistrationFailed() ?: return@synchronized false
        publish(update)
        true
    }

    fun stop(): Boolean = synchronized(dispatchLock) {
        val update = reducer.stop() ?: return@synchronized false
        publish(update)
        true
    }
}

/**
 * Make before break. The callback thread is the only writer during observation.
 * Rejected registrations never invalidate the still-active listener. If framework cleanup
 * fails, retain at most one retired callback for cleanup before another replacement.
 */
internal class AndroidPhysicalCallbackLease<C : Any>(
    initial: C,
    private val unregister: (C) -> Unit,
) {
    @Volatile var current: C = initial
        private set
    private var retired: C? = null

    @Synchronized fun replace(next: C, register: (C) -> Unit): Boolean {
        retired?.let { if (!release(it)) return false }
        try {
            register(next)
        } catch (_: Exception) {
            release(next)
            return false
        }
        val old = current
        current = next
        release(old)
        return true
    }

    private fun release(callback: C): Boolean {
        try {
            unregister(callback)
        } catch (_: IllegalArgumentException) {
            // Framework rejected registration, or already unregistered this callback.
        } catch (_: Exception) {
            retired = callback
            return false
        }
        retired = null
        return true
    }

    @Synchronized fun close() {
        try {
            unregister(current)
        } finally {
            retired?.let(unregister)
        }
    }
}

internal fun interface AndroidPhysicalNetworkListener {
    fun update(update: AndroidPhysicalNetworkUpdate<Network>)
}

/**
 * Owns one exact Android callback registration and one dedicated reducer thread.
 *
 * Android 7 callbacks cannot be registered with a Handler, so their callback arguments are first
 * converted to immutable domain events and then posted to the same dedicated thread used by newer
 * Android versions. No callback synchronously re-queries ConnectivityManager.
 */
internal class AndroidPhysicalNetworkRegistration(
    private val manager: ConnectivityManager,
    ownerGeneration: Long,
    private val listener: AndroidPhysicalNetworkListener,
    private val sdkInt: Int = Build.VERSION.SDK_INT,
    private val logFailure: (String, Throwable) -> Unit = { _, _ -> },
    readBootIdentity: () -> String? = { null },
) : AutoCloseable {
    // Boot cannot change without this process dying; denial remains unknown for this registration.
    private val bootIdentity = runCatching(readBootIdentity).getOrNull()
    private val mode = AndroidPhysicalNetworkRegistrationPlanner.mode(sdkInt)
    private val reducer = AndroidPhysicalNetworkReducer<Network>(
        ownerGeneration = ownerGeneration,
        callbackEvidence = mode.callbackEvidence,
    )
    private val dispatcher = AndroidPhysicalNetworkCallbackDispatcher(
        reducer = reducer,
        publish = { update ->
            runCatching { listener.update(update) }
                .onFailure { failure ->
                    logFailure("physical network listener notification failed", failure)
                }
        },
    )
    private val lifecycleLock = Any()
    private var registrationAttempted = false
    private var frameworkRegistrationMayExist = false
    private var closed = false
    private var callbackThread: HandlerThread? = null
    private var callbackHandler: Handler? = null

    private val callbacks = AndroidPhysicalCallbackLease(newCallback(), manager::unregisterNetworkCallback)

    private fun newCallback(): ConnectivityManager.NetworkCallback = object : ConnectivityManager.NetworkCallback() {
        private fun postEvent(event: AndroidPhysicalNetworkCallbackEvent<Network>) {
            dispatchEvent(this, event)
        }

        override fun onAvailable(network: Network) {
            postEvent(
                AndroidPhysicalNetworkAvailable(
                    network = network,
                    networkHandle = network.networkHandle,
                ),
            )
        }

        override fun onCapabilitiesChanged(
            network: Network,
            networkCapabilities: NetworkCapabilities,
        ) {
            val event = AndroidPhysicalNetworkCapabilitiesChanged(
                networkHandle = network.networkHandle,
                capabilities = networkCapabilities.toPhysicalNetworkCapabilities(sdkInt),
            )
            postEvent(event)
        }

        override fun onLinkPropertiesChanged(
            network: Network,
            linkProperties: LinkProperties,
        ) {
            val event = AndroidPhysicalNetworkLinkPropertiesChanged(
                networkHandle = network.networkHandle,
                linkProperties = linkProperties.toPhysicalNetworkLinkProperties(
                    bootIdentity = bootIdentity,
                    networkHandle = network.networkHandle,
                    sdkInt = sdkInt,
                ),
                learningLink = linkProperties.learningLink(sdkInt),
            )
            postEvent(event)
        }

        override fun onLost(network: Network) {
            postEvent(AndroidPhysicalNetworkLost(network.networkHandle))
        }

        override fun onUnavailable() {
            postEvent(AndroidPhysicalNetworkUnavailable)
        }

        override fun onBlockedStatusChanged(network: Network, blocked: Boolean) {
            postEvent(
                AndroidPhysicalNetworkBlockedStatusChanged(
                    networkHandle = network.networkHandle,
                    blocked = blocked,
                ),
            )
        }
    }

    fun register() {
        var preparedHandler: Handler? = null
        try {
            val handler = synchronized(lifecycleLock) {
                check(!registrationAttempted) {
                    "physical network callback registration was already attempted"
                }
                check(!closed) { "physical network callback registration is already closed" }
                registrationAttempted = true
                val thread = HandlerThread(
                    "NetPilot-PhysicalNetwork-$sdkInt-${System.identityHashCode(this)}",
                )
                // Record the thread before start so a start failure is also self-cleaning.
                callbackThread = thread
                thread.start()
                Handler(thread.looper).also { callbackHandler = it }
            }
            preparedHandler = handler
            runOnHandlerAndWait(handler, dispatcher::publishInitial)
            val request = buildNetworkRequest(AndroidPhysicalNetworkRequestContract.AUTHORITATIVE)
            synchronized(lifecycleLock) {
                frameworkRegistrationMayExist = true
            }
            registerFrameworkCallback(request, handler, callbacks.current)
        } catch (failure: Throwable) {
            cleanupFailedRegistration(failure, preparedHandler)
        }
    }

    // Called from a power broadcast. All binder work and the source change stay on
    // the existing reducer thread, behind any framework updates already in flight.
    fun reobserveOnWake(admit: () -> Boolean, complete: (Boolean) -> Unit): Boolean {
        val handler = synchronized(lifecycleLock) { callbackHandler.takeUnless { closed } } ?: return false
        return handler.post {
            val replaced = runCatching {
                if (!admit()) return@runCatching false
                val request = buildNetworkRequest(AndroidPhysicalNetworkRequestContract.AUTHORITATIVE)
                callbacks.replace(newCallback()) {
                    check(!synchronized(lifecycleLock) { closed })
                    registerFrameworkCallback(request, handler, it)
                }
            }.getOrDefault(false)
            if (replaced) dispatcher.beginReobservation(requireUnblocked = sdkInt >= Build.VERSION_CODES.Q)
            complete(replaced)
        }
    }

    fun unregister() {
        val closePlan = synchronized(lifecycleLock) {
            if (closed) return
            closed = true
            PhysicalNetworkClosePlan(
                handler = callbackHandler,
                thread = callbackThread,
                unregisterFrameworkCallback = frameworkRegistrationMayExist,
            )
        }
        var stopFailure: Throwable? = null
        closePlan.handler?.let { handler ->
            runCatching {
                runOnHandlerAndWait(handler, dispatcher::stop)
            }.onFailure { failure ->
                stopFailure = failure
            }
        } ?: dispatcher.stop()
        try {
            if (closePlan.unregisterFrameworkCallback) {
                callbacks.close()
            }
        } catch (failure: Throwable) {
            stopFailure?.let(failure::addSuppressed)
            throw failure
        } finally {
            closePlan.thread?.quitSafely()
            synchronized(lifecycleLock) {
                callbackHandler = null
                callbackThread = null
                frameworkRegistrationMayExist = false
            }
        }
        stopFailure?.let { throw it }
    }

    override fun close() {
        unregister()
    }

    private fun dispatchEvent(
        source: ConnectivityManager.NetworkCallback,
        event: AndroidPhysicalNetworkCallbackEvent<Network>,
    ) {
        val handler = synchronized(lifecycleLock) {
            callbackHandler
        } ?: return
        val action = Runnable {
            if (source === callbacks.current) dispatcher.accept(event)
        }
        if (Looper.myLooper() === handler.looper) {
            action.run()
        } else if (!handler.post(action)) {
            logFailure(
                "physical network callback dispatch rejected",
                IllegalStateException("physical network callback thread is not accepting work"),
            )
        }
    }

    @Suppress("NewApi")
    private fun registerFrameworkCallback(
        request: NetworkRequest,
        handler: Handler,
        callback: ConnectivityManager.NetworkCallback,
    ) {
        when (mode) {
            AndroidPhysicalNetworkRegistrationMode.API_31_PLUS_BEST_MATCHING_WITH_HANDLER ->
                manager.registerBestMatchingNetworkCallback(request, callback, handler)
            AndroidPhysicalNetworkRegistrationMode.API_26_30_ACTIVE_REQUEST_WITH_HANDLER ->
                manager.requestNetwork(request, callback, handler)
            AndroidPhysicalNetworkRegistrationMode.API_24_25_ACTIVE_REQUEST ->
                manager.requestNetwork(request, callback)
        }
    }

    private fun buildNetworkRequest(spec: AndroidPhysicalNetworkRequestSpec): NetworkRequest {
        check(spec.requireInternet) { "physical network request must require INTERNET" }
        check(spec.requireNotVpn) { "physical network request must require NOT_VPN" }
        check(!spec.requireValidated) {
            "physical network request must observe VALIDATED from callback capabilities"
        }
        return NetworkRequest.Builder()
            .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
            .addCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
            .build()
    }

    private data class PhysicalNetworkClosePlan(
        val handler: Handler?,
        val thread: HandlerThread?,
        val unregisterFrameworkCallback: Boolean,
    )

    private fun cleanupFailedRegistration(
        original: Throwable,
        preparedHandler: Handler?,
    ): Nothing {
        val cleanupPlan = synchronized(lifecycleLock) {
            closed = true
            PhysicalNetworkClosePlan(
                handler = preparedHandler ?: callbackHandler,
                thread = callbackThread,
                unregisterFrameworkCallback = frameworkRegistrationMayExist,
            )
        }
        AndroidPhysicalNetworkRegistrationFailureCleanup.rethrow(
            original = original,
            cleanupActions = listOf(
                {
                    cleanupPlan.handler?.let { handler ->
                        runOnHandlerAndWait(handler, dispatcher::registrationFailed)
                    } ?: dispatcher.registrationFailed()
                },
                {
                    if (cleanupPlan.unregisterFrameworkCallback) {
                        callbacks.close()
                    }
                },
                {
                    cleanupPlan.thread?.let { thread ->
                        thread.quitSafely()
                        if (Thread.currentThread() !== thread) {
                            thread.join(5_000L)
                            check(!thread.isAlive) {
                                "physical network callback thread did not stop after registration failure"
                            }
                        }
                    }
                },
                {
                    synchronized(lifecycleLock) {
                        callbackHandler = null
                        callbackThread = null
                        frameworkRegistrationMayExist = false
                    }
                },
            ),
        )
    }

    private fun runOnHandlerAndWait(
        handler: Handler,
        action: () -> Unit,
    ) {
        if (Looper.myLooper() === handler.looper) {
            action()
            return
        }
        val completed = CountDownLatch(1)
        val failure = AtomicReference<Throwable?>()
        check(
            handler.post {
                runCatching(action)
                    .onFailure(failure::set)
                completed.countDown()
            },
        ) {
            "physical network callback thread rejected a lifecycle barrier"
        }
        try {
            check(completed.await(10, TimeUnit.SECONDS)) {
                "physical network callback lifecycle barrier timed out"
            }
        } catch (interrupted: InterruptedException) {
            Thread.currentThread().interrupt()
            throw IllegalStateException(
                "physical network callback lifecycle barrier was interrupted",
                interrupted,
            )
        }
        failure.get()?.let { throw it }
    }
}

internal fun NetworkCapabilities.toPhysicalNetworkCapabilities(
    sdkInt: Int,
): AndroidPhysicalNetworkCapabilities = AndroidPhysicalNetworkCapabilities(
    hasInternet = hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET),
    isVpn = hasTransport(NetworkCapabilities.TRANSPORT_VPN) ||
        !hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN),
    validated = hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED),
    notSuspended = if (sdkInt >= Build.VERSION_CODES.P) {
        hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_SUSPENDED)
    } else {
        null
    },
    notMetered = hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED),
    notCongested = if (sdkInt >= Build.VERSION_CODES.P) {
        hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_CONGESTED)
    } else {
        null
    },
    transport = when {
        hasTransport(NetworkCapabilities.TRANSPORT_WIFI) -> AndroidRoutingNetworkTransport.WIFI
        hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) -> AndroidRoutingNetworkTransport.ETHERNET
        hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) -> AndroidRoutingNetworkTransport.CELLULAR
        else -> AndroidRoutingNetworkTransport.OTHER
    },
)

internal fun LinkProperties.toPhysicalNetworkLinkProperties(
    bootIdentity: String?,
    networkHandle: Long,
    sdkInt: Int,
): AndroidPhysicalNetworkLinkProperties {
    val usable = usableAddresses()
    val addresses = usable.map { it.address }
    return AndroidPhysicalNetworkLinkProperties(
        interfaceName = interfaceName?.trim().orEmpty(),
        // Interface lookup is deliberately absent here: callback conversion must remain local to
        // the supplied LinkProperties object and must not perform another mutable system query.
        interfaceIndex = -1,
        dnsServers = dnsServers
            .mapNotNull(InetAddress::getHostAddress)
            .filter(String::isNotBlank)
            .distinct(),
        ipv4Available = addresses.hasUsableLinkAddress<Inet4Address>(),
        ipv6Available = addresses.hasUsableLinkAddress<Inet6Address>(),
        routingAddresses = usable.mapNotNull { routingAddressIdentity(it.address, it.prefixLength) }.toSet(),
        stableUnderlaySHA256 = stableUnderlayProof(bootIdentity, networkHandle, sdkInt),
    )
}

private fun LinkProperties.usableAddresses() = linkAddresses.filter {
    it.flags and (OsConstants.IFA_F_DEPRECATED or OsConstants.IFA_F_TENTATIVE or OsConstants.IFA_F_DADFAILED) == 0
}

// Deliberately independent of the API 33 route-type requirement for strict continuity.
// Read only immutable callback arguments, with no device location or Wi-Fi identifiers.
internal fun LinkProperties.learningLink(sdk: Int): AndroidLearningLink = runCatching {
    AndroidLearningLink.capture(
        sdk = sdk,
        addresses = usableAddresses().map { it.address to it.prefixLength },
        gateways = routes.filter { it.isDefaultRoute }.mapNotNull { it.gateway }.filterNot { it.isAnyLocalAddress },
        resolvers = dnsServers,
        privateDNS = if (sdk >= Build.VERSION_CODES.P) {
            if (isPrivateDnsActive) "active:${privateDnsServerName.orEmpty()}" else "inactive"
        } else "unsupported",
        sign = AndroidMihomoControllerSecrets::stableUnderlayProof,
    )
}.getOrElse { AndroidLearningLink.missing(sdk) }

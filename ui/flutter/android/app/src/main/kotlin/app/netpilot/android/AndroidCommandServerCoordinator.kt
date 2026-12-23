package app.netpilot.android

import app.netpilot.android.AndroidDnsHandoffTimings.Stage
import io.nekohasekai.mihomo.Mihomo

/** One exact embedded-engine instance owned by a VpnService generation. */
internal interface AndroidEngineRuntimeHandle {
    val startStage: AndroidMihomoNativeStartStage? get() = null
    val selectorControlState: AndroidSelectorControlState get() = AndroidSelectorControlState()
    val selectorControlRevision: Long get() = selectorControlState.revision
    val lanProxySessionID: Long get() = 0L

    fun start(config: String)
    fun startWithObservation(config: String, context: AndroidPrestackObservationContext?, profileID: String? = null) = start(config)
    fun reload(config: String, profileID: String? = null)
    fun cancelStart() {}
    fun close()
}

/** Last entered cache-safe stage of one embedded Mihomo Start. */
internal enum class AndroidMihomoNativeStartStage(val wireValue: String) {
    WaitingForUnderlay("waiting_for_underlay"),
    ValidatingConfig("validating_config"),
    EstablishingTun("establishing_tun"),
    ApplyingConfig("applying_config"),
    StartingTun("starting_tun"),
    AwaitingMonitor("awaiting_monitor"),
    Completed("completed"),
    Failed("failed"),
}

/** Exact native candidate. Cancellation is registered before the blocking prepare call. */
internal class AndroidMihomoConfigPreparation(
    val prepareCandidateConfig: (String) -> Unit,
    val loadConfig: (String) -> Unit,
    val cancelConfigPreparation: () -> Unit,
) {
    companion object {
        fun begin(): AndroidMihomoConfigPreparation {
            val native = Mihomo.newConfigPreparation()
            return AndroidMihomoConfigPreparation(native::prepareCandidateConfig, native::loadConfig, native::cancelConfigPreparation)
        }
    }
}

/** Prepare over the physical network, then lend the established descriptor to the warmed engine. */
internal class AndroidMihomoEngineRuntimeHandle(
    private val platformOwner: Any,
    private val withBootstrapPlatform: (owner: Any, checkActive: () -> Unit, prepare: () -> Unit) -> Unit,
    private val attachPlatform: (Any) -> Unit,
    private val detachPlatform: (Any) -> Unit,
    private val beginPreparation: () -> AndroidMihomoConfigPreparation = AndroidMihomoConfigPreparation.Companion::begin,
    private val reloadConfig: (String) -> Unit = Mihomo::reloadConfig,
    private val openTun: (checkActive: () -> Unit) -> Int,
    private val startTun: (Int) -> Unit,
    private val releaseTunAfterFailedStart: () -> Unit,
    private val stopTun: () -> Unit = Mihomo::stopTun,
    private val shutdown: () -> Unit = Mihomo::shutdown,
    private val reportStartStage: (AndroidMihomoNativeStartStage) -> Unit = {},
    private val startTunWithObservation: ((Int, AndroidPrestackObservationContext) -> Unit)? = null,
    private val selectorControl: AndroidMihomoSelectorControl = AndroidMihomoSelectorControl(),
    private val readLanProxySessionID: () -> Long = { 0L },
) : AndroidEngineRuntimeHandle {
    private val lock = Any()
    private val preparationLock = Any()
    @Volatile
    private var closeRequested = false
    private var preparation: AndroidMihomoConfigPreparation? = null
    private var started = false
    private var closed = false
    @Volatile
    override var startStage: AndroidMihomoNativeStartStage? = null
        private set
    override var selectorControlState = AndroidSelectorControlState()
        private set
    @Volatile
    override var lanProxySessionID = 0L
        private set

    override fun start(config: String) = startWithObservation(config, null)

    override fun startWithObservation(config: String, context: AndroidPrestackObservationContext?, profileID: String?) {
        synchronized(lock) {
            check(!closed) { "Mihomo runtime handle is closed" }
            check(!started) { "Mihomo runtime handle is already started" }
            var tunOpened = false
            var platformAttachAttempted = false
            var nativeApplyAttempted = false
            try {
                reportStage(AndroidMihomoNativeStartStage.WaitingForUnderlay)
                val timings = AndroidDnsHandoffTimings.process
                timings.measure(Stage.Bootstrap) {
                    withBootstrapPlatform(platformOwner, ::checkStartActive) {
                        reportStage(AndroidMihomoNativeStartStage.ValidatingConfig)
                        val candidate = synchronized(preparationLock) {
                            checkStartActive()
                            // A handoff may retry after DNS cleanup or preparation failed.
                            preparation?.cancelConfigPreparation()
                            beginPreparation().also { preparation = it }
                        }
                        candidate.prepareCandidateConfig(config)
                    }
                }
                checkStartActive()
                val candidate = checkNotNull(preparation)
                reportStage(AndroidMihomoNativeStartStage.EstablishingTun)
                val fd = openTun(::checkStartActive)
                tunOpened = true
                checkStartActive()
                platformAttachAttempted = true
                timings.measure(Stage.Attach) { attachPlatform(platformOwner) }
                checkStartActive()
                nativeApplyAttempted = true
                reportStage(AndroidMihomoNativeStartStage.ApplyingConfig)
                timings.measure(Stage.Load) { candidate.loadConfig(config) }
                checkStartActive()
                if (profileID != null) {
                    selectorControlState = timings.measure(Stage.Select) { selectorControl.replay(profileID) }
                }
                reportStage(AndroidMihomoNativeStartStage.StartingTun)
                checkStartActive()
                timings.measure(Stage.Listen) {
                    if (context == null) startTun(fd) else requireNotNull(startTunWithObservation) {
                        "source-aware TUN start port unavailable"
                    }(fd, context)
                }
                lanProxySessionID = readLanProxySessionID()
                started = true
                reportStage(AndroidMihomoNativeStartStage.Completed)
            } catch (failure: Throwable) {
                reportStage(AndroidMihomoNativeStartStage.Failed)
                // A failed native adoption is terminal for this exact handle. Publishing closed
                // before cleanup makes a concurrent coordinator close a no-op after it acquires
                // this same operation lane, so stop/shutdown/detach can run at most once.
                closed = true
                started = false
                if (nativeApplyAttempted) {
                    runCatching(stopTun).onFailure(failure::addSuppressed)
                    runCatching(shutdown).onFailure(failure::addSuppressed)
                }
                if (tunOpened) {
                    runCatching(releaseTunAfterFailedStart).onFailure(failure::addSuppressed)
                }
                if (platformAttachAttempted) {
                    runCatching { detachPlatform(platformOwner) }
                        .onFailure(failure::addSuppressed)
                }
                throw failure
            } finally {
                releasePreparation()
            }
        }
    }

    private fun checkStartActive() {
        check(!closeRequested) { "Mihomo runtime start was cancelled" }
    }

    private fun releasePreparation() = synchronized(preparationLock) {
        val finished = preparation
        preparation = null
        finished?.cancelConfigPreparation()
    }

    override fun cancelStart() {
        synchronized(preparationLock) {
            closeRequested = true
            preparation?.cancelConfigPreparation()
        }
    }

    private fun reportStage(stage: AndroidMihomoNativeStartStage) {
        startStage = stage
        runCatching { reportStartStage(stage) }
    }

    override fun reload(config: String, profileID: String?) {
        synchronized(lock) {
            check(started && !closed) { "Mihomo runtime is inactive" }
            reloadConfig(config)
            if (profileID != null) selectorControlState = selectorControl.replay(profileID)
        }
    }

    override fun close() {
        cancelStart()
        synchronized(lock) {
            if (closed) return
            closed = true
            val ownedNativeRuntime = started
            started = false
            if (!ownedNativeRuntime) return
            var failure: Throwable? = null
            runCatching(stopTun).onFailure { failure = it }
            runCatching(shutdown).onFailure { error ->
                failure?.addSuppressed(error) ?: run { failure = error }
            }
            runCatching { detachPlatform(platformOwner) }.onFailure { error ->
                failure?.addSuppressed(error) ?: run { failure = error }
            }
            failure?.let { throw it }
        }
    }
}

internal data class AndroidCommandServerStopAction(
    val handle: AndroidEngineRuntimeHandle?,
    val networkMonitorOwner: Long?,
)

/**
 * Exact lease coordinator for the embedded engine, its default-network observer, and replacement.
 *
 * The historical class name remains temporarily to keep the durable resource graph small; no
 * legacy command-server behavior remains behind this boundary.
 */
internal class AndroidCommandServerCoordinator(
    private val setupRuntime: () -> Unit,
    private val startNetworkMonitor: () -> Unit,
    private val stopNetworkMonitor: () -> Unit,
    private val createServer: () -> AndroidEngineRuntimeHandle,
    private val logError: (String, Throwable) -> Unit = { _, _ -> },
    private val stopReservedForStart: (AndroidTunnelSessionCursor) -> Boolean = { false },
) {
    private data class Lease(
        val attempt: Long,
        val handle: AndroidEngineRuntimeHandle,
        val startCursor: AndroidTunnelSessionCursor?,
    )

    private data class PendingStop(
        val action: AndroidCommandServerStopAction,
        var networkStopped: Boolean = action.networkMonitorOwner == null,
        var handleStopped: Boolean = action.handle == null,
        var handleAttempted: Boolean = false,
    ) {
        val complete: Boolean
            get() = networkStopped && handleStopped
    }

    private val stateLock = Any()
    private val reloadLock = Any()
    private val cleanupExecutionLock = Any()
    private var attemptGeneration = 0L
    private var currentAttempt = 0L
    private var currentLease: Lease? = null
    private var networkMonitorOwner: Long? = null
    private var pendingStop: PendingStop? = null

    val active: Boolean
        get() = synchronized(stateLock) { currentLease != null }

    val cleanupPending: Boolean
        get() = synchronized(stateLock) { pendingStop != null }

    fun currentHandle(): AndroidEngineRuntimeHandle? = synchronized(stateLock) {
        currentLease?.handle
    }

    fun cancelStartPreparation(cursor: AndroidTunnelSessionCursor) {
        val handle = synchronized(stateLock) {
            currentLease?.takeIf { it.startCursor == cursor }?.handle
        }
        handle?.cancelStart()
    }

    fun start(
        config: String,
        context: AndroidPrestackObservationContext? = null,
        profileID: String? = null,
        startCursor: AndroidTunnelSessionCursor? = null,
    ): AndroidEngineRuntimeHandle {
        val (attempt, previous) = synchronized(stateLock) {
            attemptGeneration += 1
            currentAttempt = attemptGeneration
            attemptGeneration to detachLocked()
        }
        check(executeStop(previous)) {
            "previous Mihomo physical-resource cleanup remains pending"
        }
        var created: AndroidEngineRuntimeHandle? = null
        var published = false
        try {
            setupRuntime()
            startNetworkMonitor()
            val ownsNetwork = synchronized(stateLock) {
                if (currentAttempt == attempt) {
                    networkMonitorOwner = attempt
                    true
                } else {
                    false
                }
            }
            if (!ownsNetwork) {
                val staleNetwork = synchronized(stateLock) {
                    retainPendingStopLocked(
                        AndroidCommandServerStopAction(
                            handle = null,
                            networkMonitorOwner = attempt,
                        ),
                    )
                }
                check(executeNetworkStop(staleNetwork)) {
                    "stale Mihomo runtime start could not retire its physical network"
                }
                error("stale Mihomo runtime start attempt")
            }

            val handle = createServer()
            created = handle
            published = synchronized(stateLock) {
                if (currentAttempt == attempt) {
                    currentLease = Lease(attempt, handle, startCursor)
                    true
                } else {
                    false
                }
            }
            if (!published) {
                closeHandle(handle)
                error("stale Mihomo runtime start attempt")
            }

            // A Stop may already have committed before the service/handle was published.
            if (startCursor != null && stopReservedForStart(startCursor)) handle.cancelStart()
            handle.startWithObservation(config, context, profileID)
            if (!owns(attempt, handle)) {
                closeHandle(handle)
                created = null
                published = false
                error("stale Mihomo runtime start completed after its lease was invalidated")
            }
            return handle
        } catch (error: Throwable) {
            val ownedPlan = synchronized(stateLock) {
                if (currentAttempt == attempt) detachLocked() else null
            }
            if (ownedPlan != null) {
                if (!executeStop(ownedPlan)) {
                    error.addSuppressed(
                        IllegalStateException(
                            "failed Mihomo runtime start left physical-resource cleanup pending",
                        ),
                    )
                }
            } else if (created != null && published) {
                closeHandle(created)
            }
            logError("Mihomo runtime start failed: ${error.message ?: error.javaClass.simpleName}", error)
            throw error
        }
    }

    fun reload(config: String, profileID: String? = null) {
        synchronized(reloadLock) {
            val lease = synchronized(stateLock) { currentLease } ?: error("inactive service")
            lease.handle.reload(config, profileID)
            if (!owns(lease.attempt, lease.handle)) closeHandle(lease.handle)
        }
    }

    /**
     * Atomically detaches and stops [server] only when it is the current lease.
     *
     * A stale handle is still closed, but it must never invalidate a newer lease which won the
     * state lock before this call.
     */
    fun stopIfCurrent(server: AndroidEngineRuntimeHandle): Boolean {
        val plan = synchronized(stateLock) {
            when {
                currentLease?.handle === server -> detachLocked()
                pendingStop?.action?.handle === server -> checkNotNull(pendingStop).action
                else -> null
            }
        }
        return if (plan != null) {
            executeStop(plan)
        } else {
            closeHandle(server)
            false
        }
    }

    fun invalidate(): AndroidCommandServerStopAction = synchronized(stateLock) {
        attemptGeneration += 1
        currentAttempt = attemptGeneration
        detachLocked()
    }

    fun executeStop(action: AndroidCommandServerStopAction): Boolean {
        val handleStopped = executeHandleStop(action)
        /*
         * Start publishes the physical route before Mihomo can create an outbound socket.
         * A successful retirement runs in the inverse order: stop Mihomo (including its socket
         * producers and process-stable platform callback) before revoking the route. If the
         * one-way handle close fails, route cleanup still runs fail-closed to restore device
         * networking, while the incomplete receipt permanently blocks an in-process successor.
         */
        val networkStopped = executeNetworkStop(action)
        return networkStopped && handleStopped
    }

    private fun executeNetworkStop(action: AndroidCommandServerStopAction): Boolean =
        synchronized(cleanupExecutionLock) {
            val plan = synchronized(stateLock) {
                val pending = pendingStop
                when {
                    pending == null -> NetworkStopPlan.AlreadyComplete
                    pending.action !== action -> NetworkStopPlan.Rejected
                    pending.networkStopped -> NetworkStopPlan.AlreadyComplete
                    action.networkMonitorOwner == null -> NetworkStopPlan.AlreadyComplete
                    networkMonitorOwner != null &&
                        networkMonitorOwner != action.networkMonitorOwner ->
                        NetworkStopPlan.Superseded
                    else -> NetworkStopPlan.Attempt
                }
            }
            when (plan) {
                NetworkStopPlan.AlreadyComplete -> true
                NetworkStopPlan.Rejected -> false
                NetworkStopPlan.Superseded -> {
                    markNetworkStopped(action)
                    true
                }
                NetworkStopPlan.Attempt -> {
                    val stopped = stopNetworkMonitorSafely()
                    var restarted = true
                    val newerOwnerExists = synchronized(stateLock) {
                        networkMonitorOwner != null &&
                            networkMonitorOwner != action.networkMonitorOwner
                    }
                    if (newerOwnerExists) {
                        restarted = runCatching(startNetworkMonitor).onFailure { error ->
                            logError(
                                "network monitor restart failed: " +
                                    (error.message ?: error.javaClass.simpleName),
                                error,
                            )
                        }.isSuccess
                    }
                    val completed = stopped && restarted
                    if (completed) markNetworkStopped(action)
                    completed
                }
            }
        }

    private fun executeHandleStop(action: AndroidCommandServerStopAction): Boolean =
        synchronized(cleanupExecutionLock) {
            val plan = synchronized(stateLock) {
                val pending = pendingStop
                when {
                    pending == null -> HandleStopPlan.AlreadyComplete
                    pending.action !== action -> HandleStopPlan.Rejected
                    pending.handleStopped -> HandleStopPlan.AlreadyComplete
                    // AndroidMihomoEngineRuntimeHandle closes one-way. Once it reports failure,
                    // retrying close could return a false success without re-running native cleanup.
                    pending.handleAttempted -> HandleStopPlan.Rejected
                    else -> {
                        pending.handleAttempted = true
                        HandleStopPlan.Attempt(checkNotNull(action.handle))
                    }
                }
            }
            when (plan) {
                HandleStopPlan.AlreadyComplete -> true
                HandleStopPlan.Rejected -> false
                is HandleStopPlan.Attempt -> closeHandle(plan.handle).also { stopped ->
                    if (stopped) {
                        markHandleStopped(action)
                    }
                }
            }
        }

    fun stop() {
        executeStop(invalidate())
    }

    private fun owns(attempt: Long, handle: AndroidEngineRuntimeHandle): Boolean =
        synchronized(stateLock) {
            currentAttempt == attempt &&
                currentLease?.attempt == attempt &&
                currentLease?.handle === handle
        }

    private fun detachLocked(): AndroidCommandServerStopAction {
        if (currentLease == null && networkMonitorOwner == null) {
            return pendingStop?.action ?: AndroidCommandServerStopAction(null, null)
        }
        check(pendingStop == null) {
            "cannot detach a new Mihomo owner while prior cleanup remains pending"
        }
        val plan = AndroidCommandServerStopAction(
            handle = currentLease?.handle,
            networkMonitorOwner = networkMonitorOwner,
        )
        currentLease = null
        networkMonitorOwner = null
        return retainPendingStopLocked(plan)
    }

    private fun retainPendingStopLocked(
        action: AndroidCommandServerStopAction,
    ): AndroidCommandServerStopAction {
        val existing = pendingStop
        if (existing != null) {
            check(existing.action === action) {
                "another Mihomo physical-resource cleanup already owns the retry slot"
            }
            return existing.action
        }
        pendingStop = PendingStop(action)
        clearCompletedPendingStopLocked()
        return action
    }

    private fun markNetworkStopped(action: AndroidCommandServerStopAction) {
        synchronized(stateLock) {
            pendingStop?.takeIf { it.action === action }?.networkStopped = true
            clearCompletedPendingStopLocked()
        }
    }

    private fun markHandleStopped(action: AndroidCommandServerStopAction) {
        synchronized(stateLock) {
            pendingStop?.takeIf { it.action === action }?.handleStopped = true
            clearCompletedPendingStopLocked()
        }
    }

    private fun clearCompletedPendingStopLocked() {
        if (pendingStop?.complete == true) pendingStop = null
    }

    private fun closeHandle(runtime: AndroidEngineRuntimeHandle): Boolean {
        return runCatching(runtime::close)
            .onFailure { error -> logError("Mihomo runtime shutdown failed", error) }
            .isSuccess
    }

    private fun stopNetworkMonitorSafely(): Boolean =
        runCatching(stopNetworkMonitor).onFailure { error ->
            logError(
                "network monitor stop failed: ${error.message ?: error.javaClass.simpleName}",
                error,
            )
        }.isSuccess

    private enum class NetworkStopPlan {
        AlreadyComplete,
        Rejected,
        Superseded,
        Attempt,
    }

    private sealed interface HandleStopPlan {
        data object AlreadyComplete : HandleStopPlan
        data object Rejected : HandleStopPlan
        data class Attempt(val handle: AndroidEngineRuntimeHandle) : HandleStopPlan
    }
}

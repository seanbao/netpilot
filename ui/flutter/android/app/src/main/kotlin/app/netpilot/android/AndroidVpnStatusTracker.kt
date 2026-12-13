package app.netpilot.android

internal enum class AndroidVpnStartupTimeout {
    StartRequest,
    TunnelStart,
}

internal class AndroidVpnStatusTracker(
    private val clock: () -> Long = { System.currentTimeMillis() },
    private val maxEvents: Int = DEFAULT_MAX_EVENTS,
) {
    private val eventLock = Any()
    private val statusEvents = mutableListOf<AndroidVpnRuntimeEvent>()

    @Volatile
    var currentLifecycle: AndroidVpnLifecycleStatus = AndroidVpnLifecycleStatus.Stopped
        private set

    val currentStatus: String
        get() = currentLifecycle.wireValue

    @Volatile
    private var currentTransition: AndroidVpnTransitionPhase = AndroidVpnTransitionPhase.Idle

    @Volatile
    private var currentTransitionStartedAt: Long = 0

    @Volatile
    var currentMessage: String = "stopped"
        private set

    @Volatile
    private var currentStartedAt: Long = 0

    @Volatile
    private var currentUpdatedAt: Long = clock()

    @Volatile
    private var currentLastError: String = ""

    @Volatile
    var currentProfileID: String = ""
        private set

    @Volatile
    var currentClashPort: Int = 0
        private set

    @Volatile
    private var currentStartRequestAt: Long = 0

    @Volatile
    private var startRequestGeneration: Long = 0

    @Volatile
    private var startRequestSessionRef: AndroidTunnelSessionRef? = null

    @Volatile
    private var tunnelStartGeneration: Long = 0

    @Volatile
    private var tunnelStartSessionRef: AndroidTunnelSessionRef? = null

    @Volatile
    private var mutationRevision: Long = 0

    @Synchronized
    fun beginStartRequest(
        profileID: String,
        clashPort: Int,
        sessionRef: AndroidTunnelSessionRef,
    ): Long {
        val generation = nextStartRequestGeneration()
        startRequestSessionRef = sessionRef
        currentStartRequestAt = clock()
        setStatus(
            AndroidVpnLifecycleStatus.Starting,
            START_REQUEST_MESSAGE,
            AndroidVpnTransitionPhase.RequestingHostRuntime,
        )
        setProfile(profileID, clashPort)
        return generation
    }

    @Synchronized
    fun beginTunnelStart(sessionRef: AndroidTunnelSessionRef): Long {
        val generation = nextTunnelStartGeneration()
        tunnelStartSessionRef = sessionRef
        setStatus(
            AndroidVpnLifecycleStatus.Starting,
            START_TUNNEL_MESSAGE,
            AndroidVpnTransitionPhase.StartingRuntime,
        )
        return generation
    }

    @Synchronized
    fun waitingForPermission(profileID: String, clashPort: Int) {
        setProfile(profileID, clashPort)
        setStatus(
            AndroidVpnLifecycleStatus.AwaitingAuthorization,
            "waiting for VPN permission",
            AndroidVpnTransitionPhase.AwaitingAuthorization,
        )
    }

    @Synchronized
    fun permissionDenied() {
        invalidatePendingStarts()
        setStatus(AndroidVpnLifecycleStatus.Failed, "vpn permission denied")
        recordEvent(AndroidVpnRuntimeEventKind.AuthorizationDenied, "vpn permission denied")
    }

    @Synchronized
    fun permissionRequestFailed(message: String) {
        invalidatePendingStarts()
        setStatus(AndroidVpnLifecycleStatus.Failed, "vpn permission request failed: $message")
    }

    @Synchronized
    fun markStopping() {
        if (currentLifecycle == AndroidVpnLifecycleStatus.Stopping) {
            return
        }
        setStatus(
            AndroidVpnLifecycleStatus.Stopping,
            STOPPING_MESSAGE,
            AndroidVpnTransitionPhase.StoppingRuntime,
        )
        recordEvent(AndroidVpnRuntimeEventKind.StopRequested, STOPPING_MESSAGE)
    }

    @Synchronized
    fun stopWithoutServiceMessage(): String {
        val cancellingPendingStart =
            currentLifecycle == AndroidVpnLifecycleStatus.Starting ||
                currentLifecycle == AndroidVpnLifecycleStatus.AwaitingAuthorization ||
                currentMessage == "start cancelled"
        invalidatePendingStarts()
        return if (cancellingPendingStart) "start cancelled" else "stopped"
    }

    @Synchronized
    fun markStartRequestTimedOut() {
        setStatus(AndroidVpnLifecycleStatus.Failed, startRequestTimeoutMessage())
        recordEvent(AndroidVpnRuntimeEventKind.StartTimedOut, "start request watchdog fired")
    }

    @Synchronized
    fun markTunnelStartTimedOut() {
        setStatus(AndroidVpnLifecycleStatus.Failed, tunnelStartTimeoutMessage())
        recordEvent(AndroidVpnRuntimeEventKind.StartTimedOut, "tunnel startup watchdog fired")
    }

    @Synchronized
    fun nextPendingTimeout(now: Long = clock()): AndroidVpnStartupTimeout? {
        if (
            currentLifecycle == AndroidVpnLifecycleStatus.Starting &&
            currentTransition == AndroidVpnTransitionPhase.RequestingHostRuntime &&
            currentStartRequestAt > 0 &&
            now - currentStartRequestAt >= START_REQUEST_TIMEOUT_MS
        ) {
            return AndroidVpnStartupTimeout.StartRequest
        }
        if (
            currentLifecycle == AndroidVpnLifecycleStatus.Starting &&
            currentTransition == AndroidVpnTransitionPhase.StartingRuntime &&
            currentStartedAt > 0 &&
            now - currentStartedAt >= START_TUNNEL_TIMEOUT_MS
        ) {
            return AndroidVpnStartupTimeout.TunnelStart
        }
        return null
    }

    @Synchronized
    fun isCurrentStartRequest(generation: Long): Boolean {
        return generation > 0 &&
            generation == startRequestGeneration &&
            currentLifecycle == AndroidVpnLifecycleStatus.Starting &&
            currentTransition == AndroidVpnTransitionPhase.RequestingHostRuntime
    }

    @Synchronized
    fun hasPendingStartNewerThan(generation: Long): Boolean =
        startRequestSessionRef != null &&
            startRequestGeneration > generation &&
            currentLifecycle == AndroidVpnLifecycleStatus.Starting &&
            currentTransition == AndroidVpnTransitionPhase.RequestingHostRuntime

    @Synchronized
    fun currentMutationRevision(): Long = mutationRevision

    @Synchronized
    fun consumeStartRequest(generation: Long): Boolean {
        if (!isCurrentStartRequest(generation)) {
            return false
        }
        startRequestGeneration += 1
        currentStartRequestAt = 0
        startRequestSessionRef = null
        recordEvent(AndroidVpnRuntimeEventKind.StartDelivered, "start request delivered")
        return true
    }

    @Synchronized
    fun isCurrentTunnelStart(generation: Long): Boolean {
        return generation == tunnelStartGeneration &&
            currentLifecycle == AndroidVpnLifecycleStatus.Starting &&
            currentTransition == AndroidVpnTransitionPhase.StartingRuntime
    }

    @Synchronized
    fun invalidatePendingStarts() {
        startRequestGeneration += 1
        tunnelStartGeneration += 1
        startRequestSessionRef = null
        tunnelStartSessionRef = null
    }

    /** Invalidates only work owned by the runtime being torn down, preserving a newer request. */
    @Synchronized
    fun invalidatePendingStartsFor(refs: Set<AndroidTunnelSessionRef>) {
        if (startRequestSessionRef in refs) {
            startRequestGeneration += 1
            startRequestSessionRef = null
            currentStartRequestAt = 0
        }
        if (tunnelStartSessionRef in refs) {
            tunnelStartGeneration += 1
            tunnelStartSessionRef = null
        }
    }

    @Synchronized
    fun pendingSessionRef(timeout: AndroidVpnStartupTimeout): AndroidTunnelSessionRef? {
        return when (timeout) {
            AndroidVpnStartupTimeout.StartRequest -> startRequestSessionRef
            AndroidVpnStartupTimeout.TunnelStart -> tunnelStartSessionRef
        }
    }

    @Synchronized
    fun setProfile(profileID: String, clashPort: Int) {
        currentProfileID = profileID
        currentClashPort = clashPort
    }

    @Synchronized
    fun setStatus(
        lifecycle: AndroidVpnLifecycleStatus,
        message: String,
        transition: AndroidVpnTransitionPhase = defaultTransition(lifecycle),
    ) {
        val now = clock()
        mutationRevision += 1
        // The durable service can publish Running directly. Start its clock at the
        // first committed Running, preserving it across live reloads and rollbacks.
        if (
            lifecycle == AndroidVpnLifecycleStatus.Starting ||
            lifecycle == AndroidVpnLifecycleStatus.AwaitingAuthorization ||
            (lifecycle == AndroidVpnLifecycleStatus.Running && currentLifecycle != lifecycle)
        ) {
            currentStartedAt = now
        }
        if (currentTransition != transition) {
            currentTransition = transition
            currentTransitionStartedAt = now
        }
        currentLifecycle = lifecycle
        currentMessage = message
        currentUpdatedAt = now
        recordEvent(
            if (lifecycle == AndroidVpnLifecycleStatus.Failed) {
                AndroidVpnRuntimeEventKind.RuntimeFailed
            } else if (lifecycle == AndroidVpnLifecycleStatus.Stopped) {
                AndroidVpnRuntimeEventKind.Stopped
            } else {
                AndroidVpnRuntimeEventKind.LifecycleChanged
            },
            message,
        )
        if (lifecycle == AndroidVpnLifecycleStatus.Failed) {
            currentLastError = message
        } else if (
            lifecycle == AndroidVpnLifecycleStatus.Starting ||
            lifecycle == AndroidVpnLifecycleStatus.Running ||
            lifecycle == AndroidVpnLifecycleStatus.AwaitingAuthorization
        ) {
            currentLastError = ""
        }
        if (transition != AndroidVpnTransitionPhase.RequestingHostRuntime) {
            currentStartRequestAt = 0
        }
        if (lifecycle == AndroidVpnLifecycleStatus.Stopped) {
            currentClashPort = 0
            currentProfileID = ""
            currentStartedAt = 0
            currentLastError = ""
        }
    }

    @Synchronized
    fun snapshot(now: Long = clock()): AndroidVpnTrackerSnapshot {
        val activeSince = currentStartedAt.takeIf {
            it > 0 && currentLifecycle != AndroidVpnLifecycleStatus.Stopped
        }
        val transitionStarted = currentTransitionStartedAt.takeIf {
            it > 0 && currentTransition != AndroidVpnTransitionPhase.Idle
        }
        val transitionTimeout = when (currentTransition) {
            AndroidVpnTransitionPhase.RequestingHostRuntime -> START_REQUEST_TIMEOUT_MS
            AndroidVpnTransitionPhase.StartingRuntime -> START_TUNNEL_TIMEOUT_MS
            else -> null
        }
        return AndroidVpnTrackerSnapshot(
            lifecycle = currentLifecycle,
            transition = currentTransition,
            transitionStartedUnixMs = transitionStarted,
            transitionElapsedMs = transitionStarted?.let { (now - it).coerceAtLeast(0) },
            transitionTimeoutMs = transitionTimeout,
            activeSinceUnixMs = activeSince,
            activeElapsedMs = activeSince?.let { (now - it).coerceAtLeast(0) },
            controlPort = currentClashPort.takeIf { it in 1..65535 },
            observedUnixMs = now,
            events = eventsSnapshot(),
        )
    }

    fun recordEvent(message: String) {
        recordEvent(AndroidVpnRuntimeEventKind.LifecycleChanged, message)
    }

    fun recordEvent(kind: AndroidVpnRuntimeEventKind, message: String) {
        val event = AndroidVpnRuntimeEvent(
            kind = kind,
            observedUnixMs = clock(),
            lifecycle = currentLifecycle,
            detail = message,
        )
        synchronized(eventLock) {
            statusEvents.add(event)
            while (statusEvents.size > maxEvents) {
                statusEvents.removeAt(0)
            }
        }
    }

    private fun nextStartRequestGeneration(): Long {
        startRequestGeneration += 1
        return startRequestGeneration
    }

    private fun nextTunnelStartGeneration(): Long {
        tunnelStartGeneration += 1
        return tunnelStartGeneration
    }

    private fun startRequestElapsedMS(now: Long): Long {
        if (currentStartRequestAt <= 0) {
            return 0
        }
        if (
            currentLifecycle != AndroidVpnLifecycleStatus.Starting ||
            currentTransition != AndroidVpnTransitionPhase.RequestingHostRuntime
        ) {
            return 0
        }
        return now - currentStartRequestAt
    }

    private fun eventsSnapshot(): List<AndroidVpnRuntimeEvent> {
        return synchronized(eventLock) {
            statusEvents.toList()
        }
    }

    companion object {
        const val START_REQUEST_TIMEOUT_MS = 15_000L
        const val START_TUNNEL_TIMEOUT_MS = 45_000L
        const val START_REQUEST_MESSAGE = "requesting VPN start"
        const val START_TUNNEL_MESSAGE = "starting VPN"
        const val STOPPING_MESSAGE = "stopping VPN"
        const val DEFAULT_MAX_EVENTS = 12

        fun startRequestTimeoutMessage(): String {
            return "Android did not deliver VpnService start within ${START_REQUEST_TIMEOUT_MS / 1000}s"
        }

        fun tunnelStartTimeoutMessage(): String {
            return "VPN startup did not finish within ${START_TUNNEL_TIMEOUT_MS / 1000}s"
        }

        private fun defaultTransition(
            lifecycle: AndroidVpnLifecycleStatus,
        ): AndroidVpnTransitionPhase = when (lifecycle) {
            AndroidVpnLifecycleStatus.AwaitingAuthorization ->
                AndroidVpnTransitionPhase.AwaitingAuthorization
            AndroidVpnLifecycleStatus.Starting -> AndroidVpnTransitionPhase.StartingRuntime
            AndroidVpnLifecycleStatus.Stopping -> AndroidVpnTransitionPhase.StoppingRuntime
            AndroidVpnLifecycleStatus.Stopped,
            AndroidVpnLifecycleStatus.Running,
            AndroidVpnLifecycleStatus.Failed,
            -> AndroidVpnTransitionPhase.Idle
        }
    }
}

package app.netpilot.android

internal data class AndroidVpnServiceRuntimeSnapshot(
    val serviceActive: Boolean,
    val tunActive: Boolean,
    val commandServerActive: Boolean,
    val runtimeMonitorActive: Boolean,
    val selfExcludedFromVpn: Boolean,
    val activeTunnelSnapshotSaved: Boolean,
    val startStage: AndroidMihomoNativeStartStage? = null,
)

/** Converts independently owned runtime observations into one immutable typed snapshot. */
internal object AndroidVpnStatusSnapshotBuilder {
    fun build(
        tracker: AndroidVpnTrackerSnapshot,
        runtime: AndroidVpnServiceRuntimeSnapshot,
        runtimeMonitorStatus: AndroidRuntimeMonitorSnapshot?,
    ): AndroidTunnelRuntimeSnapshot = AndroidTunnelRuntimeSnapshot(
        hostRuntimeActive = runtime.serviceActive,
        ingressActive = runtime.tunActive,
        controlEndpointActive = runtime.commandServerActive,
        nativeOwnerConfirmed = null,
        controlHost = tracker.controlPort?.let { LOOPBACK_HOST },
        controlPort = tracker.controlPort,
        monitor = runtimeMonitorStatus ?: startingMonitorOrNull(runtime.runtimeMonitorActive),
        events = runtime.startStage?.let { stage ->
            // A current-snapshot observation, never retained in the historical event ring.
            tracker.events + AndroidVpnRuntimeEvent(
                AndroidVpnRuntimeEventKind.LifecycleChanged, tracker.observedUnixMs,
                AndroidVpnLifecycleStatus.Starting, "vpn_start_stage=${stage.wireValue}",
            )
        } ?: tracker.events,
        observedUnixMs = tracker.observedUnixMs,
        activeSinceUnixMs = tracker.activeSinceUnixMs,
        activeElapsedMs = tracker.activeElapsedMs,
        transition = tracker.transition,
        transitionStartedUnixMs = tracker.transitionStartedUnixMs,
        transitionElapsedMs = tracker.transitionElapsedMs,
        transitionTimeoutMs = tracker.transitionTimeoutMs,
    )

    private fun startingMonitorOrNull(active: Boolean): AndroidRuntimeMonitorSnapshot? =
        if (active) {
            AndroidRuntimeMonitorSnapshot(
                connectionState = AndroidRuntimeMonitorConnectionState.Starting,
                eventCount = 0,
                observationReports = 0,
                observationsReported = 0,
                metricReports = 0,
                metricSamplesReported = 0,
                successfulMetricSamplesSkipped = 0,
                skippedEventCount = 0,
                probeQueued = 0,
                probeRun = 0,
                snapshotStages = 0,
                reportFailures = 0,
                lastError = "",
                pendingEventBatches = 0,
                droppedEventBatches = 0,
            )
        } else {
            null
        }

    private const val LOOPBACK_HOST = "127.0.0.1"
}

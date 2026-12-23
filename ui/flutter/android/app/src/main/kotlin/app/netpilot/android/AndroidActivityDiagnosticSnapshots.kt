package app.netpilot.android

import app.netpilot.contract.v1.AndroidVpnContinuityDiagnostics
import app.netpilot.contract.v1.TunnelLifecycleState
import app.netpilot.contract.v1.UiLifecycleState
import app.netpilot.contract.v1.UiPointerEventKind

internal data class AndroidPointerInputSnapshot(
    val pointerDownCount: Long,
    val pointerUpCount: Long,
    val pointerCancelCount: Long,
    val lastPointerDownUnixMs: Long?,
    val lastPointerUpUnixMs: Long?,
    val lastPointerCancelUnixMs: Long?,
    val lastPointerUnixMs: Long?,
    val lastPointerKind: UiPointerEventKind?,
    val lastPointerAgeMs: Long?,
)

internal data class AndroidInputDiagnosticsSnapshot(
    val current: AndroidPointerInputSnapshot,
    val previous: AndroidPointerInputSnapshot,
)

internal data class AndroidMainLooperSnapshot(
    val sessionStartedUnixMs: Long?,
    val lastPingUnixMs: Long?,
    val lastAckUnixMs: Long?,
    val pending: Boolean,
    val pendingLagMs: Long,
    val lastLagMs: Long,
    val maxLagMs: Long,
    val stallCount: Long,
    val lastStallUnixMs: Long?,
    val lastStallLagMs: Long,
    val lastStallStack: String?,
)

internal data class AndroidUiSessionSnapshot(
    val sessionId: String,
    val sequence: Long?,
    val startedUnixMs: Long?,
    val lastHeartbeatUnixMs: Long?,
    val lastForegroundUnixMs: Long?,
    val heartbeatCount: Long,
    val lastHeartbeatGapMs: Long?,
    val maxHeartbeatGapMs: Long,
    val lastEventLoopLagMs: Long?,
    val maxEventLoopLagMs: Long,
    val maxForegroundGapMs: Long,
    val tabIndex: Int?,
    val busy: Boolean,
    val busyPhase: String?,
    val runtimeRefreshInProgress: Boolean,
    val startupSelfTestInProgress: Boolean,
    val exportDiagnosticsInProgress: Boolean,
    val lifecycle: UiLifecycleState?,
    val tunnelState: TunnelLifecycleState?,
    val cleanShutdown: Boolean,
    val endedUnixMs: Long?,
    val endReason: String?,
    val restartGapMs: Long?,
    val sinceLastForegroundMs: Long?,
)

internal data class AndroidUiFrameSnapshot(
    val frameCount: Long,
    val slowFrameCount: Long,
    val frozenFrameCount: Long,
    val maxBuildMs: Long,
    val maxRasterMs: Long,
    val maxTotalMs: Long,
    val lastSlowFrameUnixMs: Long?,
)

internal data class AndroidUiWatchdogSnapshot(
    val stallCount: Long,
    val lastStallUnixMs: Long?,
    val lastStallAgeMs: Long?,
    val maxStallAgeMs: Long,
    val lastStallSessionId: String?,
    val lastStallLifecycle: UiLifecycleState?,
    val lastStallTunnelState: TunnelLifecycleState?,
    val lastStallBusyPhase: String?,
)

internal data class AndroidFlutterDiagnosticsSnapshot(
    val currentSession: AndroidUiSessionSnapshot?,
    val currentFrames: AndroidUiFrameSnapshot?,
    val currentInput: AndroidPointerInputSnapshot?,
    val previousSession: AndroidUiSessionSnapshot?,
    val previousFrames: AndroidUiFrameSnapshot?,
    val previousInput: AndroidPointerInputSnapshot?,
    val watchdog: AndroidUiWatchdogSnapshot,
)

internal data class AndroidVpnDataPlaneDiagnosticsSnapshot(
    val serviceBinding: AndroidVpnServiceDiagnosticsBindingSnapshot =
        AndroidVpnServiceDiagnosticsBindingSnapshot(
            servicePresent = false,
            serviceGeneration = null,
            tunnelSession = null,
            resourceRevision = null,
            resourceRouteAtomic = false,
            capturedUnixMs = null,
        ),
    val resourceRevision: Long?,
    val tunOpen: Boolean?,
    val networkMonitorRunning: Boolean,
    val networkReady: Boolean?,
    val establishedVpnUnderlayApplied: Boolean?,
    val systemDnsPublished: Boolean?,
    val lastAcceptedNetworkRevision: Long?,
    val publishedSystemDnsServers: List<String>,
    val owningAppRoutedInsideVpn: Boolean?,
    val socketProtector: AndroidMihomoSocketProtectionSnapshot,
    val exactPhysicalRoute: AndroidVpnExactRouteDiagnosticsSnapshot? = null,
)

/** Exact process-owner and session binding for one composite OP218 data-plane capture. */
internal data class AndroidVpnServiceDiagnosticsBindingSnapshot(
    val servicePresent: Boolean,
    val serviceGeneration: Long?,
    val tunnelSession: AndroidTunnelSessionCursor?,
    val resourceRevision: Long?,
    val resourceRouteAtomic: Boolean,
    val capturedUnixMs: Long?,
)

/**
 * One current Service copied under the process-owner fence.
 *
 * [resources] and [physicalUnderlay] are either both absent or originate from one
 * [AndroidPlatformVpnServiceResourceController.diagnosticSnapshot] call.
 */
internal data class AndroidVpnServiceDataPlaneEvidenceBundle(
    val serviceGeneration: Long,
    val resources: AndroidPlatformVpnServiceResourceEvidence?,
    val physicalUnderlay: AndroidVpnPhysicalUnderlayRuntimeSnapshot?,
    val capturedUnixMs: Long,
) {
    init {
        require(serviceGeneration > 0L) { "diagnostic Service generation is invalid" }
        require((resources == null) == (physicalUnderlay == null)) {
            "diagnostic resource and route evidence must share one capture"
        }
        require(capturedUnixMs > 0L) { "diagnostic capture timestamp is invalid" }
        resources?.let {
            require(it.resourceRevision >= 0L && it.resourceRevision % 2L == 0L) {
                "diagnostic resource revision is not stable"
            }
        }
        if (resources != null && physicalUnderlay != null) {
            require(resources.networkMonitorRunning == physicalUnderlay.running) {
                "diagnostic resource and route monitor states differ"
            }
        }
        physicalUnderlay?.physicalEpoch?.serviceGeneration?.let {
            require(it == serviceGeneration) {
                "diagnostic physical route belongs to another Service generation"
            }
        }
    }
}

/**
 * One redacted exact-route tuple copied from the Service resource vector and physical-route
 * runtime. Session identity deliberately includes generation/revision only, never its token.
 */
internal data class AndroidVpnExactRouteDiagnosticsSnapshot(
    val serviceGeneration: Long?,
    val tunGeneration: Long?,
    val monitorGeneration: Long?,
    val transactionStateRevision: Long?,
    val networkRevision: Long?,
    val commitRevision: Long?,
    val routeGateGeneration: Long?,
    val networkHandle: Long?,
    val dnsServers: List<String>,
    val running: Boolean,
    val ready: Boolean,
    val cleanupPending: Boolean,
    val coordinatorPhase: AndroidPhysicalUnderlayCoordinatorPhase,
    val failureStage: String?,
    val failureKind: String?,
    val failureDetail: String?,
    val sessionGeneration: Long?,
    val sessionRevision: Long?,
    val exactOwnerConsistent: Boolean,
    val exactTunGenerationConsistent: Boolean,
    val readyInvariantsSatisfied: Boolean,
    val routeAttemptCount: Long? = null,
    val routeSuccessCount: Long? = null,
    val protectRejectedCount: Long? = null,
    val bindFailureCount: Long? = null,
    val staleLeaseRejectedCount: Long? = null,
    val invalidFdRejectedCount: Long? = null,
)

internal data class AndroidActivityDiagnosticsObservation(
    val runtime: AndroidRuntimeDiagnosticsSnapshot,
    val flutter: AndroidFlutterDiagnosticsSnapshot?,
    val uiTelemetryOwner: AndroidActivityAsyncOwnerSnapshot?,
    val nativeInput: AndroidInputDiagnosticsSnapshot?,
    val mainLooper: AndroidMainLooperSnapshot?,
    val vpnDataPlane: AndroidVpnDataPlaneDiagnosticsSnapshot?,
    val collectionFailures: List<AndroidDiagnosticsCollectionFailure>,
    val observedUnixMs: Long,
    val vpnContinuity: AndroidVpnContinuityDiagnostics? = null,
)

package app.netpilot.android

import android.content.Context
import app.netpilot.contract.v1.ReadLiveSelectorGroupsResponse

/** Pure process-wide owner and status state; Android scheduling lives in the controller below. */
internal class AndroidVpnProcessState<Owner : Any>(
    val statusTracker: AndroidVpnStatusTracker = AndroidVpnStatusTracker(),
    private val serviceOwners: AndroidVpnServiceOwnerFence<Owner> = AndroidVpnServiceOwnerFence(),
) {
    val activeOwner: Owner?
        get() = serviceOwners.current

    fun replaceOwner(
        owner: Owner,
        revokePrevious: (Owner) -> Unit = {},
        prepareOwner: (Owner, AndroidVpnServiceOwnerLease) -> Unit = { _, _ -> },
        rearmRuntimeProof: () -> Unit = {},
    ): AndroidVpnServiceOwnerReplacement<Owner> {
        val ownerChanged = activeOwner !== owner
        if (ownerChanged) rearmRuntimeProof()
        return serviceOwners.replace(
            owner = owner,
            prepareOwner = prepareOwner,
            revokePrevious = revokePrevious,
        )
    }

    fun releaseOwner(owner: Owner, cleanupReleased: (Owner) -> Unit): Boolean =
        serviceOwners.releaseIfOwner(owner, cleanupReleased)

    fun mayFinalize(owner: Owner, generation: Long): Boolean =
        serviceOwners.mayFinalize(owner, generation)

    fun <Result> captureActiveOwner(
        capture: (Owner, AndroidVpnServiceOwnerLease) -> Result,
    ): Result? = serviceOwners.captureCurrent(capture)
}

internal data class AndroidVpnProcessRuntimeStatus(
    val service: AndroidVpnServiceRuntimeSnapshot,
    val runtimeMonitor: AndroidRuntimeMonitorSnapshot?,
)

/** One atomic cleanup-owner snapshot bound to an exact durable Service generation. */
internal data class AndroidVpnDurableRetirementProcessEvidence(
    val serviceGeneration: Long,
    val cleanupOwnerGeneration: Long,
    val terminal: AndroidVpnServiceCleanupTerminal?,
    val pendingTask: AndroidVpnServiceCleanupTaskSnapshot?,
    val lateCompletionCount: Long,
    val deadlineCancellationFailureCount: Long,
    val totalTimeoutCount: Long,
) {
    init {
        require(serviceGeneration > 0L) {
            "durable retirement evidence Service generation must be positive"
        }
        require(cleanupOwnerGeneration > 0L) {
            "durable retirement evidence cleanup-owner generation must be positive"
        }
    }
}

/**
 * Process-wide VPN control plane.
 *
 * Durable publication and service side effects remain serialized by
 * [AndroidNetpilotTunnelTransitions]. The Android service owns only its current native runtime;
 * this controller owns cross-instance status, exact service leases, app requests, and watchdogs.
 */
internal object AndroidVpnProcessController {
    private val state = AndroidVpnProcessState<NetpilotVpnService>()

    private val statusTracker: AndroidVpnStatusTracker
        get() = state.statusTracker

    val activeService: NetpilotVpnService?
        get() = state.activeOwner

    fun replaceService(
        service: NetpilotVpnService,
        revokePrevious: (NetpilotVpnService) -> Unit,
        prepareOwnerLease: (AndroidVpnServiceOwnerLease) -> Unit,
    ): AndroidVpnServiceOwnerReplacement<NetpilotVpnService> = state.replaceOwner(
        owner = service,
        revokePrevious = revokePrevious,
        prepareOwner = { _, lease -> prepareOwnerLease(lease) },
    )

    fun releaseService(
        service: NetpilotVpnService,
        cleanupReleased: (NetpilotVpnService) -> Unit,
    ): Boolean = state.releaseOwner(service, cleanupReleased)

    fun mayFinalize(service: NetpilotVpnService, generation: Long): Boolean =
        state.mayFinalize(service, generation)

    fun setStatus(status: AndroidVpnLifecycleStatus, message: String) {
        statusTracker.setStatus(status, message)
    }

    fun recordEvent(message: String) {
        statusTracker.recordEvent(message)
    }

    fun hasRuntimeSession(ref: AndroidTunnelSessionRef): Boolean =
        activeService?.confirmsNativeRuntimeOwner(ref) == true

    /** Repository-free native confirmation for the unified Platform Authority provider. */
    fun confirmsNativeRuntimeOwner(ref: AndroidTunnelSessionRef): Boolean =
        activeService?.confirmsNativeRuntimeOwner(ref) == true

    /**
     * Durable-only physical resource evidence for the process reconciliation observer.
     *
     * The active Service decides whether it has crossed the durable attach boundary, so merely
     * owning similar embedded-engine handles can never publish native proof state.
     */
    fun nativeRuntimeResourceEvidence(): AndroidPlatformVpnServiceResourceEvidence? =
        activeService?.durableNativeRuntimeResourceEvidenceOrNull()

    /** Current Service-owned exact physical route proof; never assembled from process globals. */
    fun physicalUnderlaySnapshot(): AndroidVpnPhysicalUnderlayRuntimeSnapshot? =
        activeService?.volatilePhysicalUnderlaySnapshot()

    /** Process-owner-fenced handoff for a lightweight RoutePlanSnapshot update. */
    fun requestRoutePlanSnapshotRefresh(
        profileID: String,
        expectedStateVersion: AndroidCoreStateVersion,
    ): Boolean = state.captureActiveOwner { owner, ownerLease ->
        owner.requestRoutePlanSnapshotRefreshFromProcess(
            expectedLease = ownerLease,
            profileID = profileID,
            expectedStateVersion = expectedStateVersion,
        )
    } ?: false

    fun applySelectorGroupSelection(
        expectedSession: AndroidTunnelSessionRef,
        command: app.netpilot.contract.v1.SetSelectorGroupSelectionRequest,
    ): Boolean {
        val (owner, lease) = state.captureActiveOwner { owner, lease -> owner to lease } ?: return false
        return owner.applySelectorGroupSelectionFromProcess(lease, expectedSession, command)
    }

    fun readLiveSelectorGroups(profileID: String): ReadLiveSelectorGroupsResponse =
        state.captureActiveOwner { owner, lease ->
            owner.readLiveSelectorGroupsFromProcess(lease, profileID)
        } ?: ReadLiveSelectorGroupsResponse.getDefaultInstance()

    fun readLiveConnectionTelemetry(
        request: AndroidLiveConnectionRequest, expectedEpoch: String, present: (AndroidLiveConnectionTelemetry) -> Map<String, Any>,
    ): Map<String, Any>? {
        val (owner, lease) = state.captureActiveOwner { owner, lease -> owner to lease } ?: return null
        return owner.readLiveConnectionTelemetryFromProcess(lease, request, expectedEpoch, present)
    }

    fun resolveLiveConnectionId(
        request: AndroidLiveConnectionRequest,
        producerEpoch: String,
        observationId: String,
    ): String? {
        val (owner, lease) = state.captureActiveOwner { owner, lease -> owner to lease } ?: return null
        return owner.resolveLiveConnectionIdFromProcess(lease, request, producerEpoch, observationId)
    }

    fun closeAllConnections(
        request: AndroidLiveConnectionRequest, ownerEpoch: String,
    ): AndroidCloseAllConnectionsResult {
        val (owner, lease) = state.captureActiveOwner { owner, lease -> owner to lease }
            ?: return AndroidCloseAllConnectionsResult.Error
        return owner.closeAllConnectionsFromProcess(lease, request, ownerEpoch)
    }

    fun clearNotificationLiveSpeed() {
        activeService?.clearNotificationLiveSpeed()
    }

    /**
     * One Service-generation-fenced data-plane bundle for OP218.
     *
     * The owner fence stays held while the Service copies its stable resource vector and the exact
     * physical-route object embedded in that vector. Replacement or release cannot interleave.
     */
    fun dataPlaneEvidenceBundle(): AndroidVpnServiceDataPlaneEvidenceBundle? =
        state.captureActiveOwner { service, lease ->
            service.volatileDataPlaneEvidenceBundle(lease)
        }

    /**
     * Exact process-lifetime retirement terminal for one former Service owner generation.
     *
     * This remains observable after [activeService] is released and cannot be hidden by a later
     * provisional foreground-cleanup terminal.
     */
    fun durableRetirementTerminal(
        serviceGeneration: Long,
    ): AndroidVpnServiceCleanupTerminal? =
        AndroidNetpilotVpnServiceCleanupProcessOwner.snapshot()
            .durableTerminalForServiceGeneration(serviceGeneration)

    fun durableRetirementProcessEvidence(
        serviceGeneration: Long,
    ): AndroidVpnDurableRetirementProcessEvidence {
        require(serviceGeneration > 0L) {
            "durable retirement evidence Service generation must be positive"
        }
        val snapshot = AndroidNetpilotVpnServiceCleanupProcessOwner.snapshot()
        val exactTasks = snapshot.tasks.filter { task ->
            val key = task.key as? AndroidVpnServiceCleanupKey.DurableRetirement
            key != null &&
                key.serviceOwnerGeneration == serviceGeneration &&
                key.nativeServiceIdentity.serviceGeneration == serviceGeneration
        }
        check(exactTasks.size <= 1) {
            "cleanup owner retained duplicate tasks for one Service generation"
        }
        return AndroidVpnDurableRetirementProcessEvidence(
            serviceGeneration = serviceGeneration,
            cleanupOwnerGeneration = snapshot.ownerGeneration,
            terminal = snapshot.durableTerminalForServiceGeneration(serviceGeneration),
            pendingTask = exactTasks.singleOrNull(),
            lateCompletionCount = snapshot.lateCompletionCount,
            deadlineCancellationFailureCount = snapshot.deadlineCancellationFailureCount,
            totalTimeoutCount = snapshot.totalTimeoutCount,
        )
    }

    /**
     * Volatile runtime telemetry for typed Host reads.
     *
     * This path performs no session Store read or durable overlay. The unified SQLite Authority
     * remains the only source for durable session state.
     */
    fun runtimeSnapshot(nowUnixMs: Long = System.currentTimeMillis()): AndroidTunnelRuntimeSnapshot {
        val runtime = activeService?.volatileProcessRuntimeStatus()
        return AndroidVpnStatusSnapshotBuilder.build(
            tracker = statusTracker.snapshot(nowUnixMs),
            runtime = runtime?.service ?: AndroidVpnServiceRuntimeSnapshot(
                serviceActive = false,
                tunActive = false,
                commandServerActive = false,
                runtimeMonitorActive = false,
                selfExcludedFromVpn = false,
                activeTunnelSnapshotSaved = false,
            ),
            runtimeMonitorStatus = runtime?.runtimeMonitor,
        )
    }

    /** Exact durable notification publication fenced by one process Service owner. */
    fun publishActiveNotification(
        context: Context,
        request: AndroidPlatformPublishNotificationRequest,
    ): AndroidPlatformNotificationPublicationResult =
        AndroidPlatformActiveNotificationPublicationCoordinator(
            currentService = { activeService },
            publishByService = { service, exactRequest ->
                service.publishDurableNotificationFromProcess(exactRequest)
            },
            observeWithoutService = { expectedReceiptHash ->
                AndroidVpnNotificationController.observeActiveNotification(
                    context = context.applicationContext,
                    notificationID = NetpilotVpnService.NOTIFICATION_ID,
                    expectedReceiptHash = expectedReceiptHash,
                )
            },
        ).publish(request)

}

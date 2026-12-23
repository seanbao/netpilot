package app.netpilot.android

import android.os.SystemClock
import app.netpilot.contract.v1.MetricSample
import app.netpilot.contract.v1.FlowAttemptSource
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.ReadLiveSelectorGroupsResponse
import app.netpilot.contract.v1.RuntimeObservation
import app.netpilot.contract.v1.SetSelectorGroupSelectionRequest
import io.nekohasekai.mihomo.Mihomo
import org.json.JSONObject
import java.net.URL
import java.util.UUID
import java.util.concurrent.CountDownLatch
import java.util.concurrent.ExecutionException
import java.util.concurrent.FutureTask
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.TimeUnit
import java.util.concurrent.TimeoutException
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference

// One pending deadline each for snapshot expiry, publication retry and the evidence wake.
internal object AndroidRoutePlanDeadlines : AndroidRuntimeMonitorTelemetryDeadlinePort by
    AndroidRuntimeMonitorTelemetryBoundedDeadlinePort("NetpilotRoutePlanExpiry", capacity = 3)

/** One instance per verified install, even if Core reuses the generation on a new network. */
internal class RuntimeRoutePresentation(
    val expectation: AndroidRoutePlanSnapshotExpectation,
    val network: AndroidRoutingNetworkContext?,
    val publishedAt: Long,
    val validUntil: Long,
    val reviewAt: Long = validUntil,
) {
    val outcome = AtomicReference<AndroidRoutePlanOutcomeStatus?>(null)
}

internal class RuntimeConnectionMonitor(
    private val profileID: String,
    private val sessionRef: AndroidTunnelSessionRef? = null,
    private val artifactOwner: AndroidTunnelArtifactOwner? = null,
    private val appliedSourceReceipt: AndroidAppliedArtifactSourceReceipt? = null,
    private val observationOwnerEpoch: String = "",
    private val onConnectionFailed: (String) -> Unit = {},
    private val runtimeEvidencePort: AndroidRuntimeEvidencePort = AndroidProductionRuntimeCorePorts,
    private val snapshotSink: AndroidCoreRuntimeSnapshotSink = AndroidProductionCoreRuntimeSnapshotSink,
    private val expiryWake: AndroidMetricSampleExpiryWakePort =
        AndroidProductionMetricSampleExpiryWakePort,
    private val commandClientFactory: RuntimeCommandClientFactory = MihomoRuntimeCommandClientFactory,
    private val connectionOwner: AndroidRuntimeMonitorConnectionOwnerPort =
        AndroidNetpilotRuntimeMonitorConnectionProcessOwner,
    private val telemetryOwner: AndroidRuntimeMonitorTelemetryOwnerPort =
        AndroidNetpilotRuntimeMonitorTelemetryProcessOwner,
    private val connectionStopTimeoutMs: Long = CONNECTION_STOP_TIMEOUT_MS,
    private val telemetryStopTimeoutMs: Long = TELEMETRY_STOP_TIMEOUT_MS,
    private val runtimeSnapshotProvider: AndroidRuntimeSnapshotProvider = AndroidNetpilotRuntimeSnapshotProvider,
    private val runtimePathPlanner: AndroidRuntimePathPlanningPort = AndroidProductionRuntimeCorePorts,
    private val connectProbe: (MihomoConnectProbeRequest) -> List<MihomoConnectProbeResult> =
        MihomoConnectProbeClient()::probe,
    private val probeEnvironment: (
        String,
        AndroidRoutingNetworkContext?,
    ) -> RuntimeProbeEnvironment? = ::defaultRuntimeProbeEnvironment,
    private val routePlanSnapshotCore: AndroidRuntimeRoutePlanSnapshotPort? = null,
    private val routePlanSnapshotInstaller: AndroidMihomoRoutePlanSnapshotInstaller? = null,
    private val routeCatalogOwner: AndroidRuntimeRouteCatalogOwnerPort? = null,
    private val scopedEnhancementStatus: AndroidScopedEnhancementExecutionStatusReader? =
        if (routeCatalogOwner != null) AndroidScopedEnhancementExecutionStatusReader() else null,
    private val targetEvidenceCore: AndroidRuntimeTargetEvidencePort? =
        routePlanSnapshotCore as? AndroidRuntimeTargetEvidencePort,
    private val dnsEvidenceCore: AndroidRuntimeDNSEvidencePort? = null,
    private val nativeDNSObservations: AndroidNativeDNSPort = AndroidNativeDNSObservations,
    private val dnsCapture: AndroidDNSMonitorCapture? = dnsEvidenceCore?.let {
        AndroidDNSMonitorCapture(AndroidNativeDNSCapture, AndroidDNSAppliedContextAuthority)
    },
    private val nativeRouteAttempts: AndroidNativeRouteAttemptPort = AndroidNativeRouteAttempts,
    private val ordinaryObservations: AndroidOrdinaryRouteObservationPort? = null,
    private val routePlanNetworkContextProvider: () -> AndroidRoutingNetworkContext? =
        AndroidRoutingNetworkContextAuthority::snapshot,
    private val routePlanNetworkChanges: AndroidRoutingNetworkContextChangePort =
        AndroidRoutingNetworkContextAuthority,
    private val nowMs: () -> Long = System::currentTimeMillis,
    private val routePlanDeadlines: AndroidRuntimeMonitorTelemetryDeadlinePort = AndroidRoutePlanDeadlines,
    private val logWarning: (String) -> Unit = { message -> NetpilotLog.w(TAG, message) },
    private val logError: (String, Throwable) -> Unit = { message, error ->
        NetpilotLog.e(TAG, message, error)
    },
    initialSelectorControlRevision: Long = 0L,
    private val selectorControl: AndroidMihomoSelectorControl = AndroidMihomoSelectorControl(),
    initialOverriddenSelectorGroups: Set<String> = emptySet(),
    private val onStallObserved: (RuntimeConnectionSnapshot) -> Unit = {},
    private val liveViewVisible: () -> Boolean = { true },
    private val onNotificationSpeedTick: (Boolean) -> Unit = {},
    private val resolveConnectionOwner: ((AndroidConnectionOwnerQuery) -> AndroidConnectionOwnerResolution)? = null,
) : RuntimeConnectionSnapshotHandler, AndroidRuntimeMonitorHandle {
    init {
        require(observationOwnerEpoch.isEmpty() || appliedSourceReceipt != null && AndroidPrestackObservationContext.validEpoch(observationOwnerEpoch))
        require(connectionStopTimeoutMs > 0) {
            "runtime monitor connection stop timeout must be positive"
        }
        require(telemetryStopTimeoutMs > 0) {
            "runtime monitor telemetry stop timeout must be positive"
        }
        require(artifactOwner == null || artifactOwner.sessionCursor.ref == sessionRef) {
            "runtime monitor owner differs from its session reference"
        }
        require((routePlanSnapshotCore == null) == (routePlanSnapshotInstaller == null)) {
            "RoutePlanSnapshot Core and native ports must be installed together"
        }
        require(routePlanSnapshotCore == null || artifactOwner != null) {
            "RoutePlanSnapshot execution requires an exact tunnel artifact owner"
        }
    }

    private enum class ConnectionState {
        New,
        Starting,
        Connected,
        Failed,
        Stopped,
    }

    private val lifecycleLock = Any()
    private val connectionReady = CountDownLatch(1)
    @Volatile
    private var connectionState = ConnectionState.New
    @Volatile
    private var bindingInitialSources = false
    private var client: RuntimeCommandClientConnection? = null
    private var connectionTicket: AndroidRuntimeMonitorConnectionTicket? = null
    private var telemetryLease: AndroidRuntimeMonitorTelemetryLease? = null
    private val selectorControlLock = Any()
    private var selectorControlRevision = initialSelectorControlRevision
    private var selectorControlMinimumRevision = initialSelectorControlRevision
    private val overriddenSelectorGroups = initialOverriddenSelectorGroups.toMutableSet()

    @Volatile
    private var stopped = false
    private val runtimeConfigCache = RuntimeConfigCache(
        profileID = profileID,
        runtimeSnapshotProvider = runtimeSnapshotProvider,
        resolveLogLevel = { it.policy.logLevel },
    )
    private val probeGate = RuntimeProbeGate(nowMs = nowMs)
    private val flowNetworkCustody = RuntimeFlowNetworkCustodyRegistry()
    private val connectionProducerID =
        observationOwnerEpoch.takeIf { it.isNotEmpty() }?.removeSuffix(":1")
            ?: "rm1:${UUID.randomUUID().toString().replace("-", "").lowercase()}"
    private val eventCount = AtomicLong(0)
    private val observationReportCount = AtomicLong(0)
    private val observationReportedCount = AtomicLong(0)
    private val metricReportCount = AtomicLong(0)
    private val metricReportedCount = AtomicLong(0)
    private val successfulMetricSkippedCount = AtomicLong(0)
    private val skippedEventCount = AtomicLong(0)
    private val probeQueuedCount = AtomicLong(0)
    private val probeRunCount = AtomicLong(0)
    private val snapshotStageCount = AtomicLong(0)
    private val sessionNodeTraffic = AtomicReference<Map<String, AndroidNodeTraffic>?>(null)
    private val routePlanRefreshState = AtomicReference(AndroidRoutePlanRefreshState.Idle)
    // Probe, observation and stop callbacks can finish on different threads.
    // A diagnostic snapshot must pair its count with the same last failure.
    private data class ReportFailures(val count: Long = 0, val detail: String = "")
    private val reportFailures = AtomicReference(ReportFailures())

    private fun recordReportFailure(detail: String) {
        reportFailures.updateAndGet { ReportFailures(it.count + 1, detail) }
    }
    private val connectionSnapshotLock = Any()
    private val liveInspection = MihomoLiveConnectionInspection(profileID, MAX_TRACKED_CONNECTIONS)
    private val unsettledConnectionSnapshots = linkedMapOf<RuntimeConnectionEventKey, RuntimeConnectionSnapshot>()
    private val eventBuffer =
        RuntimeEventCoalescingBuffer<RuntimeConnectionEventKey, RuntimeConnectionSnapshot>(
            maxPendingItems = MAX_PENDING_CONNECTION_EVENTS,
            maxDrainItems = MAX_EVENT_DRAIN_ITEMS,
            keyOf = RuntimeConnectionSnapshot::eventKey,
            isTerminal = RuntimeConnectionSnapshot::closed,
        )
    private val dnsEvidencePump = dnsEvidenceCore?.let(::AndroidRuntimeDNSEvidencePump)
    private val targetEvidencePump = targetEvidenceCore?.let(::AndroidRuntimeTargetEvidencePump)
    private val targetLearningReceipt = AtomicReference<AndroidRuntimeTargetEvidenceReceipt?>(null)
    private val targetWakeLock = Any()
    private var targetWake: AndroidBoundedDeadlineHandle? = null
    private var targetWakeGeneration = 0L
    private var targetWakeTicks = 0
    private val routeSnapshotLock = Any()
    private var pendingRouteSnapshotKey: RoutePlanSnapshotInstallKey? = null
    private var installedRouteSnapshotKey: RoutePlanSnapshotInstallKey? = null
    @Volatile
    private var installedPresentation: RuntimeRoutePresentation? = null
    private var disabledRouteSnapshotCleared = false
    // This is a local publication fence, not a new native owner. A committed
    // configuration change revokes the previous snapshot before any new build.
    // All fields below are guarded by lifecycleLock; native publication uses the
    // same lock, with routeSnapshotLock nested only for bookkeeping.
    private var routeSnapshotAuthorityEpoch = 0L
    private var routeSnapshotConfigurationRevision: String? = null
    private var routeSnapshotPolicyEnabled: Boolean? = null
    private var routeSnapshotLineage: String? = null
    private var routeSnapshotNetworkContext: AndroidRoutingNetworkContext? = null
    private var routeSnapshotNetworkObserved = false
    private var routeNetworkSubscription: AutoCloseable? = null
    private var ordinaryNetworkObserved = false
    private var ordinaryNetworkContext: AndroidRoutingNetworkContext? = null
    private var ordinaryCaptureSource: AndroidDNSCaptureSource? = null
    private var routeSnapshotCommittedMinimum: AndroidCoreStateVersion? = null
    private var routeSnapshotRevocationPending = false
    private var routeSnapshotClearRequired = false
    private data class RoutePlanRetrySource(
        val lease: AndroidRuntimeMonitorTelemetryLease,
        val configurationRevision: String,
        val network: AndroidRoutingNetworkContext,
        val authorityEpoch: Long,
    )
    // Order retry requests and successful cancellation without holding lifecycleLock.
    // The retry owner calls its current fence under its own lock.
    private val routePlanRetryRequestsLock = Any()
    private val routePlanRetry = AndroidRoutePlanSnapshotRetry<RoutePlanRetrySource>(
        deadlines = routePlanDeadlines,
        sameBurst = { left, right -> left.lease == right.lease &&
            left.configurationRevision == right.configurationRevision && left.network == right.network },
        onWake = ::retryRoutePlanSnapshotInstall,
        onExhausted = {
            if (active) {
                routePlanRefreshState.set(AndroidRoutePlanRefreshState.Failed)
                recordTelemetryFailure(AndroidRuntimeMonitorTelemetryKind.Event,
                    "RoutePlanSnapshot retry budget or deadline capacity exhausted")
            }
        },
    )
    private val routePlanExpiry = AndroidRoutePlanSnapshotExpiry(
        deadlines = routePlanDeadlines,
        nowMs = nowMs,
        onWake = ::refreshExpiredRoutePlanSnapshot,
        onUnavailable = {
            routePlanRefreshState.set(AndroidRoutePlanRefreshState.Failed)
            recordTelemetryFailure(AndroidRuntimeMonitorTelemetryKind.Event, "RoutePlanSnapshot expiry deadline unavailable")
        },
    )

    override val active: Boolean
        // Reading the subscription acknowledgement must not wait for optional evidence I/O.
        get() = connectionState == ConnectionState.Connected

    override fun awaitConnected(timeoutMs: Long): Boolean {
        require(timeoutMs > 0L) { "runtime monitor connection start timeout must be positive" }
        val signalled = try {
            connectionReady.await(timeoutMs, TimeUnit.MILLISECONDS)
        } catch (_: InterruptedException) {
            Thread.currentThread().interrupt()
            false
        }
        return signalled && active
    }

    override fun start() {
        synchronized(lifecycleLock) {
            check(connectionState == ConnectionState.New) {
                "runtime connection monitor can only be started once"
            }
            connectionState = ConnectionState.Starting
        }
        val telemetryAttachment = telemetryOwner.attach(
            subject = AndroidRuntimeMonitorTelemetrySubject(profileID, sessionRef),
            acceptLease = { lease ->
                synchronized(lifecycleLock) {
                    if (
                        connectionState != ConnectionState.Starting ||
                        telemetryLease != null
                    ) {
                        false
                    } else {
                        telemetryLease = lease
                        true
                    }
                }
            },
        )
        if (telemetryAttachment is AndroidRuntimeMonitorTelemetryAttachResult.Rejected) {
            synchronized(lifecycleLock) {
                telemetryLease = null
            }
            eventBuffer.stop()
            recordTelemetryFailure(
                kind = AndroidRuntimeMonitorTelemetryKind.Event,
                detail = "telemetry attachment rejected: ${telemetryAttachment.detail}",
            )
        }
        val admission = connectionOwner.launch(
            acceptTicket = { ticket ->
                synchronized(lifecycleLock) {
                    if (
                        connectionState != ConnectionState.Starting ||
                        connectionTicket != null
                    ) {
                        false
                    } else {
                        connectionTicket = ticket
                        true
                    }
                }
            },
            task = ::connectCommandClient,
        )
        if (admission is AndroidRuntimeMonitorConnectionAdmission.Rejected) {
            synchronized(lifecycleLock) {
                if (connectionState == ConnectionState.Starting) {
                    connectionState = ConnectionState.Failed
                }
                stopped = true
                connectionTicket = null
            }
            connectionReady.countDown()
            shutdownWorkers()
            throw IllegalStateException(admission.detail)
        }
    }

    override fun stop() {
        val (connection, ticket) = synchronized(lifecycleLock) {
            stopped = true
            connectionState = ConnectionState.Stopped
            runCatching { ordinaryObservations?.clear("$connectionProducerID:1") }
                .onFailure { logWarning("ordinary observation teardown receipt unavailable") }
            if (artifactOwner != null) runCatching { dnsCapture?.clear("$connectionProducerID:1") }
                .onFailure { logWarning("DNS capture teardown receipt unavailable") }
            runCatching { routeCatalogOwner?.clear("$connectionProducerID:1") }
                .onFailure { logWarning("route catalog owner teardown receipt unavailable") }
            client.also { client = null } to connectionTicket
        }
        connectionReady.countDown()
        closeRouteNetworkSubscription()
        runCatching { connection?.disconnect() }
        val connectionStopResult = ticket?.let {
            connectionOwner.stop(it, connectionStopTimeoutMs)
        }
        val telemetryStopResult = shutdownWorkers()
        flushUnsettledConnectionsOnShutdown()
        when (connectionStopResult?.kind) {
            null,
            AndroidRuntimeMonitorConnectionStopKind.Stopped,
            AndroidRuntimeMonitorConnectionStopKind.AlreadyStopped,
            -> synchronized(lifecycleLock) {
                if (connectionTicket == ticket) {
                    connectionTicket = null
                }
            }
            AndroidRuntimeMonitorConnectionStopKind.Stale,
            AndroidRuntimeMonitorConnectionStopKind.TimedOut,
            -> throw IllegalStateException(connectionStopResult.detail)
        }
        when (telemetryStopResult?.kind) {
            null,
            AndroidRuntimeMonitorTelemetryStopKind.Settled,
            AndroidRuntimeMonitorTelemetryStopKind.SettledAfterLaneRotation,
            AndroidRuntimeMonitorTelemetryStopKind.AlreadySettled,
            -> Unit
            AndroidRuntimeMonitorTelemetryStopKind.Stale,
            AndroidRuntimeMonitorTelemetryStopKind.Poisoned,
            -> recordTelemetryFailure(
                kind = AndroidRuntimeMonitorTelemetryKind.Event,
                detail = "telemetry stop degraded: ${telemetryStopResult.detail}",
            )
        }
    }

    override fun requestRoutePlanSnapshotRefresh(
        expectedStateVersion: AndroidCoreStateVersion,
    ): Boolean {
        if (!active) {
            return false
        }
        if (!routePlanControlEnabled()) {
            if (hasLiveSelectorOwner()) {
                val snapshot = runCatching { runtimeSnapshotProvider.read(profileID) }.getOrNull() ?: return false
                if (!snapshot.stateVersion.covers(expectedStateVersion) || !reconcileSelectorOverrides(snapshot)) return false
            }
            return ensureRoutePlanSnapshotDisabled()
        }
        synchronized(lifecycleLock) {
            val prior = routeSnapshotCommittedMinimum
            if (prior == null || !prior.covers(expectedStateVersion)) {
                routeSnapshotCommittedMinimum = expectedStateVersion
            }
        }
        // The cache deliberately falls back to stale observations on read failure.
        // That behavior is useful for diagnostics, never for committed authority.
        val refreshed = runCatching { runtimeSnapshotProvider.read(profileID) }.getOrNull()
        if (refreshed == null) {
            prepareRouteSnapshotAuthority(null)
            return false
        }
        return scheduleRoutePlanSnapshotInstall(refreshed)
    }

    override fun applySelectorGroupSelection(command: SetSelectorGroupSelectionRequest): Boolean =
        synchronized(selectorControlLock) {
            if (!hasLiveSelectorOwner() || command.profileId != profileID) return@synchronized false

            val committedRevision = command.expectedControlRevision + 1L
            val deferred = selectorControlRevision != selectorControlMinimumRevision
            val newCommand = java.lang.Long.compareUnsigned(committedRevision, selectorControlRevision) > 0
            if (java.lang.Long.compareUnsigned(committedRevision, selectorControlMinimumRevision) > 0) {
                selectorControlMinimumRevision = committedRevision
            }
            try {
                val ownerEpoch = "$connectionProducerID:1"
                if (deferred || command.expectedControlRevision != selectorControlRevision) {
                    val snapshot = runtimeSnapshotProvider.read(profileID)
                    if (!reconcileSelectorOverridesLocked(snapshot)) return@synchronized false
                    // The saved map can recover choices. Only a new command that is
                    // still current can request closure of existing connections.
                    val requiresAction = command.closeExistingConnections || command.actionCase != SetSelectorGroupSelectionRequest.ActionCase.SELECT
                    if (newCommand && committedRevision == selectorControlRevision && requiresAction && hasLiveSelectorOwner()) {
                        selectorControl.apply(ownerEpoch, command)
                    }
                } else {
                    selectorControl.apply(ownerEpoch, command)
                    when (command.actionCase) {
                        SetSelectorGroupSelectionRequest.ActionCase.SELECT -> overriddenSelectorGroups.add(command.select.groupName)
                        SetSelectorGroupSelectionRequest.ActionCase.RESET_GROUP -> overriddenSelectorGroups.remove(command.resetGroup.groupName)
                        SetSelectorGroupSelectionRequest.ActionCase.RESET_ALL -> overriddenSelectorGroups.clear()
                        else -> error("committed selector command omitted its action")
                    }
                    selectorControlRevision = committedRevision
                }
                hasLiveSelectorOwner()
            } catch (_: Exception) {
                logWarning("committed selector selection deferred")
                false
            }
        }

    override fun readLiveSelectorGroups(): ReadLiveSelectorGroupsResponse {
        if (!hasLiveSelectorOwner()) {
            return ReadLiveSelectorGroupsResponse.getDefaultInstance()
        }
        val groups = try {
            selectorControl.readLiveSelectorGroups("$connectionProducerID:1")
        } catch (failure: Exception) {
            if (hasLiveSelectorOwner()) throw failure
            return ReadLiveSelectorGroupsResponse.getDefaultInstance()
        }
        return if (hasLiveSelectorOwner()) groups else ReadLiveSelectorGroupsResponse.getDefaultInstance()
    }

    private fun hasLiveSelectorOwner(): Boolean = synchronized(lifecycleLock) {
        !stopped && connectionState == ConnectionState.Connected && routeCatalogOwner != null && artifactOwner != null
    }

    private fun reconcileSelectorOverrides(snapshot: AndroidRuntimeSnapshot): Boolean = synchronized(selectorControlLock) {
        !hasLiveSelectorOwner() || reconcileSelectorOverridesLocked(snapshot)
    }

    private fun reconcileSelectorOverridesLocked(snapshot: AndroidRuntimeSnapshot): Boolean {
        if (java.lang.Long.compareUnsigned(snapshot.selectorControlRevision, selectorControlMinimumRevision) < 0) {
            return selectorControlRevision == selectorControlMinimumRevision
        }
        if (snapshot.selectorControlRevision == selectorControlRevision) return true
        val artifact = artifactOwner?.artifact ?: return false
        if (snapshot.profileID != profileID || !snapshot.stateVersion.sameLineage(artifact.sourceStateVersion)) return false

        selectorControlMinimumRevision = snapshot.selectorControlRevision
        val ownerEpoch = "$connectionProducerID:1"
        // A failed publication revocation can clear the owner while the monitor
        // remains active. Rebind the exact loaded artifact before reconciling.
        try {
            synchronized(lifecycleLock) {
                if (!hasLiveSelectorOwner()) return false
                routeCatalogOwner?.bind(ownerEpoch, artifact.routeAuthorityHash)
            }
        } catch (_: Exception) {
            logWarning("native selector owner unavailable")
            return false
        }
        var applied = true
        fun applyOverride(group: String, member: String?) {
            if (!hasLiveSelectorOwner()) {
                applied = false
                return
            }
            try {
                selectorControl.applyOverride(ownerEpoch, group, member)
                if (member == null) overriddenSelectorGroups.remove(group) else overriddenSelectorGroups.add(group)
            } catch (_: Exception) {
                applied = false
                logWarning("committed selector selection deferred")
            }
        }
        for (group in (overriddenSelectorGroups - snapshot.selectorOverrides.keys).sorted()) applyOverride(group, null)
        for ((group, member) in snapshot.selectorOverrides.toSortedMap()) applyOverride(group, member)
        if (applied) selectorControlRevision = snapshot.selectorControlRevision
        return applied && hasLiveSelectorOwner()
    }

    /** Revoke before rebuilding; diagnostic cache fallback is never authority. */
    private fun prepareRouteSnapshotAuthority(
        snapshot: AndroidRuntimeSnapshot?,
        expectedEpoch: Long? = null,
        preserveRetryBudget: Boolean = false,
        revocationState: AndroidRoutePlanRefreshState = AndroidRoutePlanRefreshState.Idle,
        allowUnavailableSource: Boolean = false,
        fromObservation: Boolean = false,
    ): Long? {
        val installer = routePlanSnapshotInstaller ?: return null
        var validSource = false
        var cleared = false
        var clearFailure: Throwable? = null
        val epoch = synchronized(lifecycleLock) {
            if (!active || routeSnapshotRevocationPending) return null
            if (expectedEpoch != null && expectedEpoch != routeSnapshotAuthorityEpoch) return null
            val minimum = routeSnapshotCommittedMinimum
            // Planning/metrics may finish after a grant has raised the floor and
            // queued its own publication. Such a candidate cannot describe the
            // current source. Discard it under the same lock as the floor update
            // without cancelling the new work. Authoritative reads still revoke.
            if (fromObservation && snapshot != null && snapshot.profileID == profileID &&
                minimum != null && minimum != snapshot.stateVersion && minimum.covers(snapshot.stateVersion)
            ) return null
            validSource = snapshot != null && snapshot.profileID == profileID &&
                (minimum == null || snapshot.stateVersion.covers(minimum))
            val revisionChanged = validSource && routeSnapshotConfigurationRevision != null &&
                routeSnapshotConfigurationRevision != snapshot!!.configurationRevision
            val policyRequiresRevocation = validSource &&
                (routeSnapshotPolicyEnabled?.let { it != snapshot!!.policy.enabled } ?: !snapshot!!.policy.enabled)
            val lineageChanged = validSource && routeSnapshotLineage != null &&
                routeSnapshotLineage != snapshot!!.stateVersion.lineage
            val network = routePlanNetworkContextProvider()
            val networkChanged = routeSnapshotNetworkObserved && routeSnapshotNetworkContext != network
            if (validSource && !revisionChanged && !policyRequiresRevocation && !lineageChanged && !networkChanged && !routeSnapshotClearRequired) {
                routeSnapshotConfigurationRevision = snapshot!!.configurationRevision
                routeSnapshotPolicyEnabled = snapshot.policy.enabled
                routeSnapshotLineage = snapshot.stateVersion.lineage
                routeSnapshotCommittedMinimum = snapshot.stateVersion
                routeSnapshotNetworkContext = network
                routeSnapshotNetworkObserved = true
                return routeSnapshotAuthorityEpoch
            }
            // Install and clear share lifecycleLock, so an old build cannot publish
            // between the epoch fence and native revocation.
            routeSnapshotAuthorityEpoch = Math.addExact(routeSnapshotAuthorityEpoch, 1L)
            routeSnapshotRevocationPending = true
            routeSnapshotClearRequired = true
            routePlanRefreshState.set(revocationState)
            synchronized(routeSnapshotLock) {
                pendingRouteSnapshotKey = null
                installedRouteSnapshotKey = null
                installedPresentation = null
            }
            try {
                installer.clear()
                check(!installer.status().installed) { "revoked RoutePlanSnapshot remains installed" }
                cleared = true
            } catch (error: Throwable) {
                clearFailure = error
                // A failed clear must not let the old publication retain its owner.
                // This only revokes NetPilot snapshots, not native YAML or streams.
                runCatching { routeCatalogOwner?.clear("$connectionProducerID:1") }
            }
            routeSnapshotAuthorityEpoch
        }
        // Retry callbacks inspect lifecycle state. Never acquire their locks while
        // holding lifecycleLock; revocationPending blocks new work during cancellation.
        routePlanExpiry.cancel()
        if (!preserveRetryBudget) routePlanRetry.cancel()
        synchronized(lifecycleLock) {
            if (routeSnapshotAuthorityEpoch != epoch) return null
            routeSnapshotRevocationPending = false
            routeSnapshotClearRequired = !cleared
            if (cleared && allowUnavailableSource) {
                routeSnapshotNetworkContext = routePlanNetworkContextProvider()
                routeSnapshotNetworkObserved = true
            }
            // A second committed mutation can advance the floor while deadlines
            // are being cancelled. Never lower it with the earlier read.
            validSource = validSource && routeSnapshotCommittedMinimum?.let {
                snapshot!!.stateVersion.covers(it)
            } != false
            if (validSource && cleared) {
                routeSnapshotConfigurationRevision = snapshot!!.configurationRevision
                routeSnapshotPolicyEnabled = snapshot.policy.enabled
                routeSnapshotLineage = snapshot.stateVersion.lineage
                routeSnapshotCommittedMinimum = snapshot.stateVersion
                routeSnapshotNetworkContext = routePlanNetworkContextProvider()
                routeSnapshotNetworkObserved = true
            }
        }
        if (!cleared || !validSource && !allowUnavailableSource) {
            routePlanRefreshState.set(AndroidRoutePlanRefreshState.Failed)
            recordTelemetryFailure(AndroidRuntimeMonitorTelemetryKind.Event,
                clearFailure?.message ?: "committed RoutePlanSnapshot source is unavailable or stale")
            return null
        }
        return epoch
    }

    private fun closeRouteNetworkSubscription() {
        val subscription = synchronized(lifecycleLock) {
            routeNetworkSubscription.also { routeNetworkSubscription = null }
        }
        subscription?.close()
    }

    /** A physical-context change revokes old actors before admitting a fresh control build. */
    private fun refreshRouteSnapshotAfterNetworkChange() {
        val capturedOrdinaryNetwork = routePlanNetworkContextProvider()
        val changed = synchronized(lifecycleLock) {
            if (stopped || connectionState != ConnectionState.Starting && connectionState != ConnectionState.Connected ||
                ordinaryObservations == null || ordinaryNetworkObserved && ordinaryNetworkContext == capturedOrdinaryNetwork) false else {
                // Null is a completed revocation. A usable network is not bound
                // until the actual original-source bind succeeds; a transient
                // failure must not suppress its next same-network callback.
                ordinaryNetworkObserved = capturedOrdinaryNetwork == null
                ordinaryNetworkContext = null
                ordinaryCaptureSource = null
                runCatching { ordinaryObservations?.clear("$connectionProducerID:1") }
                    .onFailure { logWarning("ordinary observation network revocation receipt unavailable") }
                runCatching { dnsCapture?.clear("$connectionProducerID:1") }
                    .onFailure { logWarning("ordinary observation DNS revocation receipt unavailable") }
                true
            }
        }
        val refreshScoped = synchronized(lifecycleLock) {
            if (!active || !routePlanControlEnabled() ||
                routeSnapshotNetworkObserved && routeSnapshotNetworkContext == routePlanNetworkContextProvider() &&
                !routeSnapshotClearRequired) false else {
            // Both calls are exact monitor-owner scoped. No old payload or grant crosses
            // the underlay callback; Core will re-read its private committed collection.
            runCatching { dnsCapture?.clear("$connectionProducerID:1") }
                .onFailure { logWarning("DNS capture network revocation receipt unavailable") }
                true
            }
        }
        if (changed && capturedOrdinaryNetwork != null) prepareOrdinaryObservationSource()
        if (!refreshScoped) return
        val epoch = prepareRouteSnapshotAuthority(null, allowUnavailableSource = true) ?: return
        val network = routePlanNetworkContextProvider() ?: return
        val lease = currentTelemetryLease() ?: return
        val completed = java.util.concurrent.atomic.AtomicBoolean(false)
        val retrySource = RoutePlanRetrySource(lease, "", network, epoch)
        fun retryIfCurrent() {
            requestRoutePlanRetry(retrySource) {
                isRouteSnapshotEpochCurrent(epoch) && currentTelemetryLease() == lease &&
                    routePlanNetworkContextProvider() != null
            }
        }
        val admission = telemetryOwner.admit(
            lease = lease,
            kind = AndroidRuntimeMonitorTelemetryKind.Event,
            coalesceKey = ROUTE_NETWORK_REFRESH_COALESCE_KEY,
            onTerminal = { terminal ->
                handleTelemetryTerminal(terminal)
                if (!completed.get()) retryIfCurrent()
            },
            action = { claim ->
                if (!isTelemetryClaimCurrent(claim) || !isRouteSnapshotEpochCurrent(epoch) ||
                    routePlanNetworkContextProvider() == null) false else {
                    try {
                        val fresh = runtimeSnapshotProvider.read(profileID)
                        scheduleRoutePlanSnapshotInstall(fresh, claim).also(completed::set)
                    } catch (error: Throwable) {
                        if (isRouteSnapshotEpochCurrent(epoch)) routePlanRefreshState.set(error.toRoutePlanRefreshState())
                        throw error
                    }
                }
            },
        )
        if (admission !is AndroidRuntimeMonitorTelemetryAdmission.Accepted) retryIfCurrent()
    }

    private fun isRouteSnapshotAuthorityCurrent(snapshot: AndroidRuntimeSnapshot, epoch: Long): Boolean =
        synchronized(lifecycleLock) {
            active && epoch == routeSnapshotAuthorityEpoch && !routeSnapshotRevocationPending &&
                !routeSnapshotClearRequired && snapshot.profileID == profileID &&
                snapshot.configurationRevision == routeSnapshotConfigurationRevision &&
                snapshot.policy.enabled == routeSnapshotPolicyEnabled &&
                snapshot.stateVersion.lineage == routeSnapshotLineage &&
                routeSnapshotCommittedMinimum?.let(snapshot.stateVersion::covers) != false
        }

    private fun isRouteSnapshotEpochCurrent(epoch: Long): Boolean = synchronized(lifecycleLock) {
        active && epoch == routeSnapshotAuthorityEpoch && !routeSnapshotRevocationPending &&
            !routeSnapshotClearRequired
    }

    private fun connectCommandClient() {
        if (!isConnectionStarting()) {
            return
        }
        var candidate: RuntimeCommandClientConnection? = null
        try {
            candidate = commandClientFactory.create(this)
            val shouldConnect = synchronized(lifecycleLock) {
                if (connectionState != ConnectionState.Starting) {
                    false
                } else {
                    client = candidate
                    true
                }
            }
            if (!shouldConnect) {
                runCatching { candidate.disconnect() }
                return
            }
            candidate.connect()
            val stoppedDuringConnect = synchronized(lifecycleLock) {
                if (
                    connectionState == ConnectionState.Stopped ||
                    connectionState == ConnectionState.Failed
                ) {
                    if (client === candidate) {
                        client = null
                    }
                    true
                } else {
                    false
                }
            }
            if (stoppedDuringConnect) {
                runCatching { candidate.disconnect() }
            }
        } catch (error: Throwable) {
            val shouldReport = synchronized(lifecycleLock) {
                if (client === candidate) {
                    client = null
                }
                if (
                    connectionState == ConnectionState.Stopped ||
                    connectionState == ConnectionState.Failed
                ) {
                    false
                } else {
                    connectionState = ConnectionState.Failed
                    stopped = true
                    true
                }
            }
            connectionReady.countDown()
            runCatching { candidate?.disconnect() }
            if (shouldReport) {
                publishConnectionFailure(
                    detail = error.message ?: error.javaClass.simpleName,
                    error = error,
                )
            }
        }
    }

    private fun isConnectionStarting(): Boolean = synchronized(lifecycleLock) {
        connectionState == ConnectionState.Starting
    }

    private fun shutdownWorkers(): AndroidRuntimeMonitorTelemetryStopResult? {
        closeRouteNetworkSubscription()
        stopTargetEvidenceWake()
        routePlanExpiry.close()
        routePlanRetry.close()
        eventBuffer.stop()
        val lease = synchronized(lifecycleLock) { telemetryLease }
        val result = lease?.let { telemetryOwner.stop(it, telemetryStopTimeoutMs) }
        synchronized(lifecycleLock) {
            if (telemetryLease == lease) telemetryLease = null
        }
        runtimeConfigCache.clear()
        flowNetworkCustody.clear()
        return result
    }

    /** Runs on the command connection worker, after its exact subscription acknowledgement. */
    private fun bindObservationSources() {
        synchronized(lifecycleLock) {
            if (!stopped && routeNetworkSubscription == null && (ordinaryObservations != null || routePlanControlEnabled())) {
                routeNetworkSubscription = routePlanNetworkChanges.subscribe(::refreshRouteSnapshotAfterNetworkChange)
            }
            // Register before reading: a loss between the first bind and subscription would
            // otherwise leave the old network's ordinary capture installed.
            prepareOrdinaryObservationSource()
            // Selector control needs the exact native owner even when ordinary
            // evidence or scoped RoutePlan publication is unavailable.
            val artifactSHA256 = artifactOwner?.artifact?.routeAuthorityHash
            if (!stopped && !ordinaryNetworkObserved && artifactSHA256 != null) {
                runCatching { routeCatalogOwner?.bind("$connectionProducerID:1", artifactSHA256) }
                    .onFailure { logWarning("native selector owner unavailable") }
            }
        }
    }

    override fun connected() {
        val accepted = synchronized(lifecycleLock) {
            if (connectionState != ConnectionState.Starting) {
                false
            } else {
                bindingInitialSources = true
                connectionState = ConnectionState.Connected
                true
            }
        }
        connectionReady.countDown()
        if (accepted) {
            NetpilotLog.d(TAG, "connection monitor connected")
            try {
                runCatching { bindObservationSources() }.onFailure { logWarning("monitor evidence setup unavailable") }
            } finally {
                bindingInitialSources = false
            }
            runCatching {
                if (routePlanControlEnabled()) {
                    synchronized(lifecycleLock) {
                        check(active)
                        if (routeNetworkSubscription == null)
                            routeNetworkSubscription = routePlanNetworkChanges.subscribe(::refreshRouteSnapshotAfterNetworkChange)
                    }
                    val snapshot = runtimeConfigData(force = true)
                    if (snapshot != null) scheduleRoutePlanSnapshotInstall(snapshot)
                    else {
                        prepareRouteSnapshotAuthority(null)
                        error("RoutePlanSnapshot startup source is unavailable")
                    }
                } else {
                    // Keep the existing diagnostic cache priming for monitors without
                    // snapshot ports. It cannot build or grant a scoped execution lane.
                    if (artifactOwner?.artifact?.smartRouting == true) runtimeConfigData(force = true)
                    if (hasLiveSelectorOwner()) reconcileSelectorOverrides(runtimeSnapshotProvider.read(profileID))
                    ensureRoutePlanSnapshotDisabled()
                }
            }.onFailure { failure ->
                recordTelemetryFailure(
                    AndroidRuntimeMonitorTelemetryKind.Event,
                    "RoutePlanSnapshot startup scheduling failed: " +
                        (failure.message ?: failure.javaClass.simpleName),
                )
                if (routePlanSnapshotCore != null) currentTelemetryLease()?.let { lease ->
                    val source = RoutePlanRetrySource(lease, "", routePlanNetworkContextProvider() ?: return@let,
                        synchronized(lifecycleLock) { routeSnapshotAuthorityEpoch })
                    requestRoutePlanRetry(source) {
                        isRouteSnapshotEpochCurrent(source.authorityEpoch) && currentTelemetryLease() == lease
                    }
                }
            }
            armTargetEvidenceWake()
            scheduleDNSEvidenceDrain()
        }
    }

    override fun disconnected(message: String) {
        val (connection, shouldReport) = synchronized(lifecycleLock) {
            if (connectionState == ConnectionState.Stopped || connectionState == ConnectionState.Failed) {
                null to false
            } else {
                val current = client
                client = null
                stopped = true
                connectionState = ConnectionState.Failed
                current to true
            }
        }
        connectionReady.countDown()
        if (!shouldReport) {
            return
        }
        // Detach the exact poller before reporting failure so a later owner stop cannot lose it.
        runCatching { connection?.disconnect() }
        val detail = message.ifBlank { "command client disconnected" }
        publishConnectionFailure(detail)
    }

    private fun publishConnectionFailure(detail: String, error: Throwable? = null) {
        recordReportFailure(detail)
        shutdownWorkers()
        flushUnsettledConnectionsOnShutdown()
        if (error == null) {
            logWarning("connection monitor disconnected: $detail")
        } else {
            logError("connection monitor failed", error)
        }
        onConnectionFailed(detail)
    }

    override fun hasPendingConnectionRetry(): Boolean =
        eventBuffer.pendingItemCount() != 0L || synchronized(connectionSnapshotLock) {
            unsettledConnectionSnapshots.values.any(RuntimeConnectionSnapshot::closed)
        }

    override fun currentPresentation(): RuntimeRoutePresentation? =
        installedPresentation?.takeIf {
            !stopped && it.network == routePlanNetworkContextProvider() &&
                nowMs() in it.publishedAt until it.validUntil && it === installedPresentation
        }

    override fun writeConnectionSnapshots(
        snapshots: List<RuntimeConnectionSnapshot>,
        presentation: RuntimeRoutePresentation?,
    ) {
        if (stopped) {
            return
        }
        if (synchronized(lifecycleLock) { telemetryLease == null }) {
            skippedEventCount.addAndGet(snapshots.size.toLong())
            return
        }
        if (snapshots.isEmpty()) {
            retryPendingConnectionEvents()
            return
        }
        // The independent target-evidence wake covers native target/DNS facts when there are no
        // active Mihomo connections (including failed dials). A real connection event requests
        // an immediate drain so learning is not delayed until the next wake.
        // Pure byte progress does not imply a pending DNS or dial report.
        // Keep the independent loss/capture sweep and every live pending hint.
        scheduleTargetEvidenceDrain(force = snapshots.any { it.closed || it.state == "new" })
        eventCount.addAndGet(snapshots.size.toLong())
        val current = presentation?.takeIf { it === currentPresentation() }
        val captured = snapshots.map {
            val flow = flowNetworkCustody.capture(it, nowMs())
            if (flow.stallFallbackRecorded) flow.copy(stallPresentation = current) else flow
        }
        if (current != null) rememberRoutePlanOutcome(captured, current)
        val deferProgress = rememberConnectionSnapshots(captured, !liveViewVisible())
        // Realtime connection visibility is a runtime invariant, not a logging
        // preference. Core separates this complete lifecycle from policy-gated
        // durable history and learning evidence.
        enqueueConnectionSnapshots(captured, deferProgress)
    }

    override fun writeSessionNodeTraffic(traffic: Map<String, AndroidNodeTraffic>?) {
        if (active && traffic != null) sessionNodeTraffic.set(traffic)
    }

    override fun sampleNotificationSpeed(hasActiveConnections: Boolean) {
        // Optional presentation failures cannot retire the connection monitor.
        if (active) runCatching { onNotificationSpeedTick(hasActiveConnections) }
    }

    override val connectionOwnerEpoch get() = "$connectionProducerID:1"

    override fun readLiveConnectionTelemetry(): AndroidLiveConnectionTelemetry? {
        if (!active) return null
        val traffic = JSONObject(Mihomo.trafficRatesJSON())
        val snapshots = synchronized(connectionSnapshotLock) {
            unsettledConnectionSnapshots.values.toList()
        }
        val owners = liveInspection.readOwners(snapshots, resolveConnectionOwner)
        return AndroidLiveConnectionTelemetry(
            producerEpoch = connectionOwnerEpoch,
            capturedMs = SystemClock.elapsedRealtime(),
            activeCount = traffic.optInt("activeCount", -1).takeIf { it >= 0 },
            upload = traffic.getLong("upload"),
            download = traffic.getLong("download"),
            sessionUpload = traffic.getLong("sessionUpload"),
            sessionDownload = traffic.getLong("sessionDownload"),
            owners = owners,
        ).takeIf { active }
    }

    override fun resolveLiveConnectionId(producerEpoch: String, observationId: String): String? {
        if (!active || producerEpoch != connectionOwnerEpoch) return null
        liveInspection.trackerId(observationId)?.let { return it }
        return synchronized(connectionSnapshotLock) {
            unsettledConnectionSnapshots.values.firstOrNull {
                !it.closed && RuntimeConnectionEventMapper.observationID(profileID, it) == observationId
            }?.id
        }
    }

    private fun enqueueConnectionSnapshots(snapshots: List<RuntimeConnectionSnapshot>, deferProgress: Boolean) {
        when (eventBuffer.offer(snapshots, deferProgress)) {
            RuntimeEventBufferOffer.ScheduleDrain -> scheduleEventDrain()
            RuntimeEventBufferOffer.Coalesced,
            RuntimeEventBufferOffer.CompactedCapacity,
            RuntimeEventBufferOffer.Idle,
            RuntimeEventBufferOffer.Stopped,
            -> Unit
        }
    }

    private fun rememberRoutePlanOutcome(
        snapshots: List<RuntimeConnectionSnapshot>,
        presentation: RuntimeRoutePresentation,
    ) {
        val now = nowMs()
        val newest = snapshots
            .asSequence()
            .filter { it.routePlanApplied && it.routePlanGeneration == presentation.expectation.generation }
            .filter { snapshot ->
                val custody = snapshot.flowNetworkCustody
                when {
                    custody != null -> custody.network == presentation.network &&
                        custody.networkContextID == presentation.expectation.networkContextID &&
                        flowNetworkCustody.live(custody, now)
                    snapshot.nativePlanCustody != null -> false
                    // Fixed and temporary directives do not issue learning custody.
                    // Only present a flow that began under this publication.
                    else -> snapshot.createdAt > presentation.publishedAt && snapshot.createdAt <= now
                }
            }
            .maxWithOrNull(
                compareBy<RuntimeConnectionSnapshot> { maxOf(it.closedAt, it.createdAt) }
                    .thenBy { it.id },
            ) ?: return
        val recommended = newest.routePlanRecommendedAdapter.trim()
        val winner = newest.routePlanWinnerAdapter.trim().ifBlank { newest.outbound.trim() }
        if (recommended.isEmpty() || winner.isEmpty()) return
        val candidate = AndroidRoutePlanOutcomeStatus(
            generation = newest.routePlanGeneration,
            recommendedAdapter = recommended,
            winnerAdapter = winner,
            failedCandidateCount = newest.routePlanFailedAdapters
                .map(String::trim)
                .filter(String::isNotEmpty)
                .distinct()
                .size,
            hedged = newest.routePlanHedged,
            observedUnixMs = maxOf(newest.closedAt, newest.createdAt, now).coerceAtLeast(1L),
        )
        while (true) {
            val current = presentation.outcome.get()
            if (
                current != null &&
                (current.observedUnixMs > candidate.observedUnixMs ||
                    current.observedUnixMs == candidate.observedUnixMs &&
                    current.generation > candidate.generation)
            ) {
                return
            }
            if (presentation.outcome.compareAndSet(current, candidate)) return
        }
    }

    private fun retryPendingConnectionEvents() {
        val pendingClosures = synchronized(connectionSnapshotLock) {
            unsettledConnectionSnapshots.values
                .asSequence()
                .filter(RuntimeConnectionSnapshot::closed)
                .take(MAX_EVIDENCE_BATCH_SIZE)
                .toList()
        }
        val offer = if (pendingClosures.isEmpty()) {
            eventBuffer.requestDrain()
        } else {
            eventBuffer.offer(pendingClosures)
        }
        if (offer == RuntimeEventBufferOffer.ScheduleDrain) {
            scheduleEventDrain()
        }
    }

    private fun scheduleEventDrain() {
        val drainClaim = eventBuffer.currentDrainClaim() ?: return
        val lease = currentTelemetryLease() ?: run {
            eventBuffer.releaseDrain(drainClaim)
            return
        }
        when (
            val admission = telemetryOwner.admit(
                lease = lease,
                kind = AndroidRuntimeMonitorTelemetryKind.Event,
                coalesceKey = EVENT_DRAIN_COALESCE_KEY,
                onTerminal = { terminal ->
                    handleTelemetryTerminal(terminal, drainClaim)
                },
                action = { claim ->
                    eventBuffer.drainWithReceipt(drainClaim) { batch, acknowledge ->
                        processConnectionSnapshots(batch, claim, acknowledge)
                    }
                },
            )
        ) {
            is AndroidRuntimeMonitorTelemetryAdmission.Accepted -> Unit
            is AndroidRuntimeMonitorTelemetryAdmission.Coalesced -> Unit
            is AndroidRuntimeMonitorTelemetryAdmission.Rejected -> {
                eventBuffer.releaseDrain(drainClaim)
                recordTelemetryFailure(
                    kind = AndroidRuntimeMonitorTelemetryKind.Event,
                    detail = "event admission rejected: ${admission.detail}",
                )
            }
        }
    }

    private fun processConnectionSnapshots(
        snapshots: List<RuntimeConnectionSnapshot>,
        claim: AndroidRuntimeMonitorTelemetryClaim,
        acknowledge: () -> Unit,
    ) {
        if (!isTelemetryClaimCurrent(claim)) return
        val observedAtMs = nowMs().coerceAtLeast(1L)
        val observations = snapshots.map { snapshot ->
            RuntimeConnectionEventMapper.lifecycleObservation(
                profileID = profileID,
                snapshot = snapshot,
                suspect = RuntimeConnectionEventMapper.isSuspect(snapshot, observedAtMs),
                nowMs = observedAtMs,
            )
        }
        val reportedCoreStateVersion = reportRuntimeObservations(observations, claim)
            ?: return
        // OP118 is complete. Planning and metric reads must not replay it.
        acknowledge()
        settleReportedConnectionSnapshots(snapshots)
        if (!isTelemetryClaimCurrent(claim)) return

        snapshots.forEachIndexed { i, snapshot ->
            if (observations[i].reason != STALL_FALLBACK_RECORDED) return@forEachIndexed
            if (snapshots.any { it.hasReplyAfter(snapshot) } ||
                synchronized(connectionSnapshotLock) {
                    unsettledConnectionSnapshots.values.any { it.hasReplyAfter(snapshot) }
                }
            ) return@forEachIndexed
            val now = nowMs()
            val custody = snapshot.flowNetworkCustody
            val presentation = snapshot.stallPresentation ?: return@forEachIndexed
            if (presentation.network != null && now - snapshot.closedAt in 0L..4_000L && isTelemetryClaimCurrent(claim)) {
                runCatching {
                    // Scoped native attempts carry no legacy plan custody. Their
                    // recorded fallback must still belong to this exact poll and install.
                    if ((custody == null || flowNetworkCustody.live(custody, now) &&
                            presentation.network == custody.network) && presentation === currentPresentation()
                    ) onStallObserved(snapshot)
                }
            }
        }
        val closedSnapshots = snapshots.filter(RuntimeConnectionSnapshot::closed)
        if (closedSnapshots.isEmpty()) {
            refreshRoutePlanSnapshotAfterActiveObservation(reportedCoreStateVersion, claim)
            return
        }
        if (!isTelemetryClaimCurrent(claim)) return
        val initial = runtimeConfigDataCovering(reportedCoreStateVersion)
        if (initial == null) {
            recordTelemetryFailure(
                AndroidRuntimeMonitorTelemetryKind.Event,
                "runtime planning snapshot did not cover the reported Core state",
            )
            return
        }
        // OP118 above owns every close, including one-way datagrams. There
        // is no host-specific probe, suspect to clear, or metric to compute
        // for a send-only UDP batch without a recorded candidate failure.
        // Still verify the route catalog, authority and renewal deadline.
        if (closedSnapshots.all(RuntimeConnectionSnapshot::isPassiveUdpUpload)) {
            if (isTelemetryClaimCurrent(claim)) {
                scheduleRoutePlanSnapshotInstall(initial, claim, fromObservation = true)
                NetpilotLog.setLevel(initial.policy.logLevel)
            }
            return
        }
        // One OP123 for the policy and all distinct hosts. On conflict, no
        // partial plan, metric, probe, or mixed-generation lookup survives.
        val hosts = closedSnapshots.map(RuntimeConnectionSnapshot::host).filter(String::isNotEmpty).distinct()
        val plans = planRuntimePathRefreshing(initial, hosts, reportedCoreStateVersion, claim) ?: return
        if (!isTelemetryClaimCurrent(claim)) return
        val runtimeData = plans.snapshot
        runCatching { scheduleRoutePlanSnapshotInstall(runtimeData, claim, fromObservation = true) }
            .onFailure { failure ->
                recordTelemetryFailure(
                    AndroidRuntimeMonitorTelemetryKind.Event,
                    "RoutePlanSnapshot scheduling failed: " +
                        (failure.message ?: failure.javaClass.simpleName),
                )
            }
        val pathLookup = runtimeAvailablePathLookup(runtimeData)
        val samples = mutableListOf<MetricSample>()
        NetpilotLog.setLevel(plans.decisions.getValue("").probePolicy.logLevel)
        for (snapshot in closedSnapshots) {
            val suspect = RuntimeConnectionEventMapper.isSuspect(snapshot, observedAtMs)
            val runtimePlan = plans.decisions.getValue(snapshot.host)
            val matchKey = runtimePlan.matchKey
            val contextID = runtimePlan.routePlan?.networkContextID.orEmpty()
            val policy = runtimePlan.probePolicy
            val custody = snapshot.flowNetworkCustody.takeIf { flowNetworkCustody.live(it, nowMs()) }
            val currentCustody = custody != null && routePlanNetworkContextProvider() == custody.network &&
                runtimePlan.networkContext == custody.network && contextID == custody.networkContextID
            val constraintClass = runtimeFlowConstraintClass(snapshot, runtimePlan, nativeCustodyVerified = custody != null)
            val adaptiveEvidence = constraintClass != RuntimeFlowConstraintClass.Fixed
            if (suspect && adaptiveEvidence && currentCustody && contextID.isNotBlank()) {
                if (probeGate.shouldProbeSuspiciousHost(snapshot, policy, matchKey, contextID)) {
                    reactiveProbeTask(snapshot, runtimePlan)?.let(::probeHostSoon)
                }
            } else if (adaptiveEvidence && currentCustody && snapshot.closed) {
                probeGate.clearSuspect(snapshot, matchKey, contextID)
            }
            val sampleMapping = if (adaptiveEvidence) {
                RuntimeConnectionEventMapper.metricSamples(
                    profileID = profileID,
                    snapshot = snapshot,
                    pathLookup = pathLookup,
                    matchKey = matchKey,
                    // The probe threshold admits a diagnostic check, never a failure score.
                    confirmedSuspect = suspect && currentCustody && snapshot.stallFallbackRecorded,
                    logLevel = policy.logLevel,
                )
            } else {
                RuntimeMetricSampleMapping(emptyList(), successfulSamplesSkipped = 0)
            }
            if (sampleMapping.successfulSamplesSkipped > 0) {
                successfulMetricSkippedCount.addAndGet(
                    sampleMapping.successfulSamplesSkipped.toLong(),
                )
            }
            samples += sampleMapping.samples.map { sample ->
                sample.toBuilder().apply {
                    // Close-time OP123 is not establishment custody. Keep the exact original
                    // native scope, or leave this diagnostic unclaimed (blank/zero).
                    custody?.let {
                        setNetworkContextId(it.networkContextID)
                        setRoutePlanGeneration(it.native.planGeneration)
                    }
                    setAttemptSource(FlowAttemptSource.FLOW_ATTEMPT_SOURCE_PASSIVE)
                }.build()
            }
        }
        if (samples.isNotEmpty()) {
            reportMetricSamples(samples, "runtime connection metrics", claim)
        }
    }

    internal fun reportMetricSamples(
        samples: List<MetricSample>,
        @Suppress("UNUSED_PARAMETER") reason: String,
        claim: AndroidRuntimeMonitorTelemetryClaim,
        provenance: AndroidRuntimeEvidenceProvenance = connectionEvidenceProvenance(),
    ) {
        for (batch in samples.chunked(MAX_EVIDENCE_BATCH_SIZE)) {
            if (!isTelemetryClaimCurrent(claim)) return
            val result = runCatching {
                val receipt = runtimeEvidencePort.reportMetricSamples(provenance, batch)
                if (!isTelemetryClaimCurrent(claim)) return
                installMetricSampleCommitConsequences(
                    receipt.commitEvidence,
                    expiryWake,
                    snapshotSink,
                    isCurrent = { isTelemetryClaimCurrent(claim) },
                ).also {
                    if (it is AndroidCoreRuntimeSnapshotStageResult.Durable) {
                        snapshotStageCount.incrementAndGet()
                    }
                }
                refreshRoutePlanSnapshotAfterMetricReport(receipt, claim)
                receipt
            }.getOrElse { error ->
                if (isTelemetryClaimCurrent(claim)) {
                    recordReportFailure("metric_sample_report_failed: ${error.message ?: error.javaClass.simpleName}")
                    logError("metric sample report failed", error)
                }
                return
            }
            if (!isTelemetryClaimCurrent(claim)) return
            metricReportCount.incrementAndGet()
            metricReportedCount.addAndGet(result.counts.total.toLong())
        }
    }

    /**
     * A concurrent Core commit can advance the generation after metrics are accepted. Refresh
     * from a snapshot covering that receipt so new connections see the updated health ranking.
     */
    private fun refreshRoutePlanSnapshotAfterMetricReport(
        receipt: AndroidMetricSampleReportReceipt,
        claim: AndroidRuntimeMonitorTelemetryClaim,
    ) {
        if (
            receipt.counts.accepted == 0 ||
            routePlanSnapshotCore == null ||
            routePlanSnapshotInstaller == null ||
            !isTelemetryClaimCurrent(claim)
        ) {
            return
        }
        val refreshed = runCatching { runtimeConfigData(force = true) }
            .getOrElse { failure ->
                logWarning(
                    "RoutePlanSnapshot metric refresh failed: " +
                        (failure.message ?: failure.javaClass.simpleName),
                )
                return
            }
        if (refreshed == null || !refreshed.stateVersion.covers(receipt.commitEvidence.stateVersion)) {
            logWarning("RoutePlanSnapshot metric refresh returned a stale Core generation")
            return
        }
        if (!isTelemetryClaimCurrent(claim)) return
        runCatching { scheduleRoutePlanSnapshotInstall(refreshed, claim, fromObservation = true) }
            .onFailure { failure ->
                logWarning(
                    "RoutePlanSnapshot metric scheduling failed: " +
                        (failure.message ?: failure.javaClass.simpleName),
                )
            }
    }

    /** Publish material transfer decisions while the original download is still active. */
    private fun refreshRoutePlanSnapshotAfterActiveObservation(
        minimum: AndroidCoreStateVersion,
        claim: AndroidRuntimeMonitorTelemetryClaim,
    ) {
        if (routePlanSnapshotCore == null || routePlanSnapshotInstaller == null ||
            !isTelemetryClaimCurrent(claim) || !routePlanControlEnabled()
        ) return
        val network = routePlanNetworkContextProvider()
        // Raw progress normally returns the same committed Core version. Reuse the
        // publisher's version/network fences instead of reading and building at 1 Hz.
        // Pending installs retain their existing failure retry and expiry handling.
        val covered = synchronized(routeSnapshotLock) {
            installedRouteSnapshotKey?.covers(minimum, network) == true ||
                pendingRouteSnapshotKey?.covers(minimum, network) == true
        }
        if (covered) return
        runCatching {
            val refreshed = runtimeConfigDataCovering(minimum)
            if (refreshed == null) {
                logWarning("RoutePlanSnapshot transfer refresh returned a stale Core generation")
            } else if (isTelemetryClaimCurrent(claim)) {
                scheduleRoutePlanSnapshotInstall(refreshed, claim, fromObservation = true)
            }
        }.onFailure { failure ->
            logWarning(
                "RoutePlanSnapshot transfer refresh failed: " +
                    (failure.message ?: failure.javaClass.simpleName),
            )
        }
    }

    private fun reportRuntimeObservations(
        observations: List<RuntimeObservation>,
        claim: AndroidRuntimeMonitorTelemetryClaim,
    ): AndroidCoreStateVersion? {
        var reportedCoreStateVersion: AndroidCoreStateVersion? = null
        for (batch in observations.chunked(MAX_EVIDENCE_BATCH_SIZE)) {
            if (!isTelemetryClaimCurrent(claim)) return null
            val receipt = runCatching {
                runtimeEvidencePort.reportRuntimeObservations(
                    connectionEvidenceProvenance(),
                    batch,
                )
            }.getOrElse { error ->
                if (isTelemetryClaimCurrent(claim)) {
                    recordReportFailure("connection_observation_report_failed")
                    logError("runtime observation report failed", error)
                }
                return null
            }
            if (!isTelemetryClaimCurrent(claim)) return null
            observationReportCount.incrementAndGet()
            observationReportedCount.addAndGet(receipt.counts.total.toLong())
            reportedCoreStateVersion = receipt.stateVersion
        }
        return reportedCoreStateVersion
    }

    private fun rememberConnectionSnapshots(
        snapshots: List<RuntimeConnectionSnapshot>,
        background: Boolean,
    ): Boolean = synchronized(connectionSnapshotLock) {
        var deferProgress = background
        snapshots.forEach { snapshot ->
            val key = snapshot.eventKey()
            if (deferProgress && !snapshot.canCoalesceProgress(unsettledConnectionSnapshots[key])) {
                deferProgress = false
            }
            // Reinsert so bounded eviction follows the newest connection activity.
            unsettledConnectionSnapshots.remove(key)
            unsettledConnectionSnapshots[key] = snapshot
        }
        while (unsettledConnectionSnapshots.size > MAX_TRACKED_CONNECTIONS) {
            val eldest = unsettledConnectionSnapshots.keys.firstOrNull() ?: break
            unsettledConnectionSnapshots.remove(eldest)
            skippedEventCount.incrementAndGet()
        }
        deferProgress
    }

    private fun settleReportedConnectionSnapshots(snapshots: List<RuntimeConnectionSnapshot>) {
        flowNetworkCustody.settleClosed(snapshots)
        synchronized(connectionSnapshotLock) {
            snapshots.filter(RuntimeConnectionSnapshot::closed).forEach { snapshot ->
                val key = snapshot.eventKey()
                if (unsettledConnectionSnapshots[key]?.closed == true) {
                    unsettledConnectionSnapshots.remove(key)
                }
            }
        }
    }

    /** Give Core a short chance to close visible observations before releasing Mihomo and TUN. */
    private fun flushUnsettledConnectionsOnShutdown() {
        if (synchronized(connectionSnapshotLock) { unsettledConnectionSnapshots.isEmpty() }) return
        val cancelled = AtomicBoolean(false)
        val timeoutNanos = TimeUnit.MILLISECONDS.toNanos(SHUTDOWN_REPORT_TIMEOUT_MS)
        val started = System.nanoTime()
        val task = FutureTask<Unit> {
            reportShutdownClosures { !cancelled.get() && System.nanoTime() - started < timeoutNanos }
        }
        try {
            shutdownReportExecutor.execute(task)
            task.get(timeoutNanos, TimeUnit.NANOSECONDS)
        } catch (_: TimeoutException) {
            recordTelemetryFailure(AndroidRuntimeMonitorTelemetryKind.Event, "shutdown observation report timed out")
        } catch (_: RejectedExecutionException) {
            recordTelemetryFailure(AndroidRuntimeMonitorTelemetryKind.Event, "shutdown observation reporter busy")
        } catch (_: InterruptedException) {
            Thread.currentThread().interrupt()
            recordTelemetryFailure(AndroidRuntimeMonitorTelemetryKind.Event, "shutdown observation wait interrupted")
        } catch (error: ExecutionException) {
            recordTelemetryFailure(AndroidRuntimeMonitorTelemetryKind.Event, "shutdown observation report failed")
            logError("shutdown runtime observation report failed", error.cause ?: error)
        } finally {
            cancelled.set(true)
            task.cancel(true)
            shutdownReportExecutor.remove(task)
        }
    }

    private fun reportShutdownClosures(canReport: () -> Boolean) {
        val closedAtMs = nowMs().coerceAtLeast(1L)
        val closures = synchronized(connectionSnapshotLock) {
            unsettledConnectionSnapshots.values.map { source ->
                source.copy(
                    state = "closed",
                    closed = true,
                    closedAt = maxOf(source.closedAt, closedAtMs),
                ) to (source.closed && RuntimeConnectionEventMapper.isSuspect(source))
            }
        }
        closures.chunked(MAX_EVIDENCE_BATCH_SIZE).forEach { batch ->
            val observations = batch.map { (snapshot, suspect) ->
                RuntimeConnectionEventMapper.lifecycleObservation(
                    profileID = profileID,
                    snapshot = snapshot,
                    suspect = suspect,
                    nowMs = closedAtMs,
                )
            }
            var receipt: AndroidRuntimeObservationReportReceipt? = null
            for (attempt in 1..SHUTDOWN_REPORT_ATTEMPTS) {
                if (!canReport()) return
                receipt = runCatching {
                    runtimeEvidencePort.reportRuntimeObservations(
                        connectionEvidenceProvenance(),
                        observations,
                    )
                }.getOrElse { error ->
                    recordReportFailure("shutdown observation report failed")
                    logError("shutdown runtime observation report failed (attempt $attempt)", error)
                    null
                }
                if (receipt != null) break
            }
            if (receipt != null) {
                observationReportCount.incrementAndGet()
                observationReportedCount.addAndGet(receipt.counts.total.toLong())
                settleReportedConnectionSnapshots(batch.map { it.first })
            }
        }
    }

    /** Also polls when every dial failed and the native connection list is empty. */
    private fun armTargetEvidenceWake() {
        if ((targetEvidencePump == null && dnsEvidencePump == null) || artifactOwner == null || currentTelemetryLease() == null) return
        synchronized(targetWakeLock) {
            if (targetWake != null || !active) return
            val generation = ++targetWakeGeneration
            targetWake = routePlanDeadlines.schedule(TARGET_EVIDENCE_WAKE_INTERVAL_MS) {
                val safetySweep = synchronized(targetWakeLock) {
                    if (generation != targetWakeGeneration) return@schedule
                    targetWake = null
                    (++targetWakeTicks >= TARGET_EVIDENCE_SWEEP_TICKS).also { if (it) targetWakeTicks = 0 }
                }
                scheduleTargetEvidenceDrain(force = safetySweep)
                armTargetEvidenceWake()
            }
            if (targetWake == null) recordTelemetryFailure(AndroidRuntimeMonitorTelemetryKind.Event, "target evidence wake unavailable")
        }
    }

    private fun stopTargetEvidenceWake() {
        val handle = synchronized(targetWakeLock) {
            targetWakeGeneration++
            targetWake.also { targetWake = null }
        }
        handle?.cancelAndAwait(telemetryStopTimeoutMs)
    }

    private fun scheduleTargetEvidenceDrain(force: Boolean) {
        if (artifactOwner == null || currentTelemetryLease() == null) return
        val dnsPump = dnsEvidencePump
        if (dnsPump != null && (force || dnsPump.status().pendingItems > 0 ||
                runCatching(nativeDNSObservations::hasPending).getOrDefault(true))) {
            scheduleDNSEvidenceDrain()
        }
        val pump = targetEvidencePump ?: return
        if (!force && pump.status().pendingItems == 0 && targetLearningReceipt.get() == null &&
            !runCatching(nativeRouteAttempts::hasPending).getOrDefault(true)) return
        val lease = currentTelemetryLease() ?: return
        telemetryOwner.admit(
            lease = lease,
            kind = AndroidRuntimeMonitorTelemetryKind.Event,
            coalesceKey = "native-target-evidence",
            onTerminal = ::handleTelemetryTerminal,
            action = { claim ->
                val network = routePlanNetworkContextProvider()
                if (network == null || !isTelemetryClaimCurrent(claim)) false else {
                    val fencedNative = object : AndroidNativeRouteAttemptPort {
                        override fun read(limit: Int): String = synchronized(lifecycleLock) {
                            check(isTelemetryClaimCurrent(claim)); nativeRouteAttempts.read(limit)
                        }
                        override fun acknowledge(encoded: String): String = synchronized(lifecycleLock) {
                            check(isTelemetryClaimCurrent(claim)); nativeRouteAttempts.acknowledge(encoded)
                        }
                        override fun status(): String = synchronized(lifecycleLock) {
                            check(isTelemetryClaimCurrent(claim)); nativeRouteAttempts.status()
                        }
                        override fun ordinaryPersist(bufferEpoch: String, batchToken: String, lastSequence: Long): String? {
                            check(isTelemetryClaimCurrent(claim))
                            // This Go call can persist to Core. Never hold the
                            // Host lifecycle lock across its storage transaction.
                            val result = nativeRouteAttempts.ordinaryPersist(bufferEpoch, batchToken, lastSequence)
                            check(isTelemetryClaimCurrent(claim))
                            return result
                        }
                    }
                    try {
                        pump.drain(fencedNative, connectionEvidenceProvenance(), network,
                            isCurrent = { isTelemetryClaimCurrent(claim) },
                            onLearningReceipt = targetLearningReceipt::set)
                    } finally {
                        val receipt = targetLearningReceipt.get()
                        if (receipt != null && isTelemetryClaimCurrent(claim)) {
                            val fresh = runtimeSnapshotProvider.read(profileID)
                            if (fresh.stateVersion.covers(receipt.stateVersion) &&
                                fresh.configurationRevision == receipt.configurationRevision &&
                                routePlanNetworkContextProvider() == network &&
                                scheduleRoutePlanSnapshotInstall(fresh, claim, fromObservation = true)
                            ) targetLearningReceipt.compareAndSet(receipt, null)
                        }
                    }
                }
            },
        )
    }

    private fun scheduleDNSEvidenceDrain() {
        val pump = dnsEvidencePump ?: return
        val capture = dnsCapture ?: return
        if (artifactOwner == null) return
        val lease = currentTelemetryLease() ?: return
        telemetryOwner.admit(lease = lease, kind = AndroidRuntimeMonitorTelemetryKind.Event,
            coalesceKey = "native-dns-evidence", onTerminal = ::handleTelemetryTerminal,
            action = { claim ->
                val native = object : AndroidNativeDNSPort {
                    override fun read(limit: Int): String = synchronized(lifecycleLock) {
                        check(isTelemetryClaimCurrent(claim)); nativeDNSObservations.read(limit)
                    }
                    override fun acknowledge(encoded: String): String = synchronized(lifecycleLock) {
                        check(isTelemetryClaimCurrent(claim)); nativeDNSObservations.acknowledge(encoded)
                    }
                    override fun status(): String = synchronized(lifecycleLock) {
                        check(isTelemetryClaimCurrent(claim)); nativeDNSObservations.status()
                    }
                }
                var captureSource: AndroidDNSCaptureSource? = null
                var captureNetwork: AndroidRoutingNetworkContext? = null
                pump.drain(native, connectionEvidenceProvenance(), prepareCapture = {
                    val network = routePlanNetworkContextProvider()
                    if (network == null || !isTelemetryClaimCurrent(claim)) false else {
                        captureSource = synchronized(lifecycleLock) {
                            val captured = capture.ensure(connectionEvidenceProvenance(), network,
                                isCurrent = { isTelemetryClaimCurrent(claim) && routePlanNetworkContextProvider() == network },
                                ownerIsCurrent = {
                                    val current = currentTelemetryLease()
                                    current != null && telemetryOwner.snapshot().currentLease == current
                                })
                            // The DNS lane can restore a capture on an unchanged
                            // underlay without a successful RoutePlan build. Bind
                            // that actual source for future rows only. Reusing an
                            // unchanged successful capture does no extra Core work.
                            if (captured != null && appliedSourceReceipt != null &&
                                (!ordinaryNetworkObserved || ordinaryNetworkContext != network || ordinaryCaptureSource != captured)) {
                                runCatching {
                                    if (ordinaryObservations?.bindAppliedSource(connectionEvidenceProvenance(), appliedSourceReceipt, network) == true &&
                                        isTelemetryClaimCurrent(claim) && routePlanNetworkContextProvider() == network) {
                                        ordinaryNetworkObserved = true
                                        ordinaryNetworkContext = network
                                        ordinaryCaptureSource = captured
                                    }
                                }.onFailure { logWarning("ordinary observation restored capture unavailable") }
                            }
                            captured
                        }
                        captureNetwork = network
                        captureSource != null
                    }
                }, prepareScope = {
                    val source = checkNotNull(captureSource)
                    val snapshot = runtimeSnapshotProvider.read(profileID)
                    if (!isTelemetryClaimCurrent(claim) || routePlanNetworkContextProvider() != captureNetwork) null else {
                        app.netpilot.contract.v1.RuntimeDNSReportScope.newBuilder().setProfileId(profileID)
                            .setConfigurationRevision(snapshot.configurationRevision).setCurrentCaptureSource(source.toProto()).build()
                    }
                }, isCurrent = { isTelemetryClaimCurrent(claim) })
            })
    }

    internal fun dnsEvidenceStatus(): AndroidRuntimeDNSPumpStatus? = dnsEvidencePump?.status()

    internal fun targetEvidenceStatus(): AndroidRuntimeTargetPumpStatus? = targetEvidencePump?.status()

    private fun scheduleRoutePlanSnapshotInstall(
        snapshot: AndroidRuntimeSnapshot,
        currentClaim: AndroidRuntimeMonitorTelemetryClaim? = null,
        fromObservation: Boolean = false,
    ): Boolean {
        if (!routePlanControlEnabled()) {
            if (!active || currentClaim != null && !isTelemetryClaimCurrent(currentClaim)) {
                return false
            }
            return ensureRoutePlanSnapshotDisabled()
        }
        val core = routePlanSnapshotCore ?: return false
        val installer = routePlanSnapshotInstaller ?: return false
        val authorityEpoch = prepareRouteSnapshotAuthority(snapshot, fromObservation = fromObservation) ?: return false
        if (!reconcileSelectorOverrides(snapshot)) {
            requestRoutePlanSnapshotRetry(snapshot, routePlanNetworkContextProvider(), authorityEpoch)
            return false
        }
        // Core's canonical policy gate also controls catalog admission. Its
        // disabled state has already revoked the old publication above; it is
        // a settled state, not a failed build that should consume retry budget.
        // The artifact's global smartRouting flag remains independent: an
        // enabled policy still maintains explicitly authorized scoped control.
        if (!snapshot.policy.enabled) return synchronized(lifecycleLock) {
            if (!isRouteSnapshotAuthorityCurrent(snapshot, authorityEpoch)) false else {
                routePlanRefreshState.set(AndroidRoutePlanRefreshState.Idle)
                true
            }
        }
        // Revocation and the committed version floor above still apply offline.
        // The underlay subscription will build from a fresh read on recovery.
        // Reports during a handoff must never send an incomplete OP133 or
        // consume the retry budget reserved for a usable network.
        val plannedNetwork = routePlanNetworkContextProvider() ?: return false
        val key = RoutePlanSnapshotInstallKey.from(snapshot, plannedNetwork, authorityEpoch)
        val stillInstalled = synchronized(lifecycleLock) {
            if (!isRouteSnapshotAuthorityCurrent(snapshot, authorityEpoch)) return false
            val prior = synchronized(routeSnapshotLock) {
                installedPresentation.takeIf { installedRouteSnapshotKey == key }
            } ?: return@synchronized false
            val status = runCatching { installer.status() }.getOrNull()
            if (!isRouteSnapshotAuthorityCurrent(snapshot, authorityEpoch) ||
                currentClaim != null && !isTelemetryClaimCurrent(currentClaim) ||
                routePlanNetworkContextProvider() != plannedNetwork
            ) return false
            val now = nowMs()
            val deadline = status?.validUntilUnixMS ?: 0L
            val reviewAt = status?.nextReviewAfter(prior.publishedAt) ?: 0L
            val verified = status?.matches(prior.expectation) == true && status.ownerEpoch == "$connectionProducerID:1" &&
                prior.network == plannedNetwork && now >= prior.publishedAt && deadline > now
            synchronized(routeSnapshotLock) {
                if (installedRouteSnapshotKey != key || installedPresentation !== prior) return false
                if (!verified || now >= reviewAt) {
                    // A missed native renewal needs a fresh authenticated build.
                    // Keep presentation and flow custody until their actual expiry.
                    installedRouteSnapshotKey = null
                    if (!verified) installedPresentation = null
                } else if (deadline != prior.validUntil || reviewAt != prior.reviewAt) {
                    // Native can renew a shorter scope without rewriting the plan.
                    // Publish only a fresh presentation, never extend flow custody
                    // or carry an old outcome across the maintenance boundary.
                    installedPresentation = RuntimeRoutePresentation(prior.expectation, plannedNetwork, now, deadline, reviewAt)
                }
            }
            if (verified && now < reviewAt && (deadline != prior.validUntil || reviewAt != prior.reviewAt)) {
                routePlanRefreshState.set(AndroidRoutePlanRefreshState.Ready)
                routePlanExpiry.arm(prior.expectation, reviewAt)
            }
            verified && now < reviewAt
        }
        if (stillInstalled) {
            cancelRoutePlanRetryForCoveredPublication(key)
            return true
        }
        // A busy build already owns a fresh read at its next deadline. High-rate
        // connection reports must still advance the committed minimum above,
        // but must not bypass that backoff with one OP133 per batch. Explicit
        // refreshes, network changes and expiry keep their own admission paths.
        if (fromObservation && currentClaim != null) {
            val source = RoutePlanRetrySource(currentClaim.lease, snapshot.configurationRevision, plannedNetwork, authorityEpoch)
            if (routePlanRetry.hasPending(source)) return false
        }
        val admitted = synchronized(lifecycleLock) {
            if (!isRouteSnapshotAuthorityCurrent(snapshot, authorityEpoch)) return false
            synchronized(routeSnapshotLock) {
                when {
                    installedRouteSnapshotKey == key -> false
                    pendingRouteSnapshotKey != null -> false
                    else -> {
                        pendingRouteSnapshotKey = key
                        true
                    }
                }
            }
        }
        if (!admitted) return false
        if (currentClaim != null) {
            if (!isTelemetryClaimCurrent(currentClaim)) {
                clearPendingRouteSnapshot(key)
                return false
            }
            var installed = false
            try {
                installed = performRoutePlanSnapshotInstall(
                    snapshot = snapshot,
                    plannedNetwork = plannedNetwork,
                    key = key,
                    claim = currentClaim,
                    core = core,
                    installer = installer,
                    authorityEpoch = authorityEpoch,
                )
                return installed
            } finally {
                if (isRouteSnapshotEpochCurrent(authorityEpoch)) {
                    if (!installed || !cancelRoutePlanRetryForCoveredPublication(key)) {
                        requestRoutePlanSnapshotRetry(snapshot, plannedNetwork, authorityEpoch)
                    }
                }
            }
        }
        val lease = currentTelemetryLease() ?: run {
            clearPendingRouteSnapshot(key)
            return false
        }
        val installed = java.util.concurrent.atomic.AtomicBoolean(false)
        val retrySource = AtomicReference<Pair<AndroidRuntimeSnapshot, AndroidRoutingNetworkContext?>>(snapshot to plannedNetwork)
        return when (
            val admission = telemetryOwner.admit(
                lease = lease,
                kind = AndroidRuntimeMonitorTelemetryKind.Event,
                coalesceKey = ROUTE_SNAPSHOT_INSTALL_COALESCE_KEY,
                onTerminal = { terminal ->
                    clearPendingRouteSnapshot(key)
                    handleRoutePlanTerminal(terminal, "install")
                    if (isRouteSnapshotEpochCurrent(authorityEpoch)) {
                        if (!installed.get() || !cancelRoutePlanRetryForCoveredPublication(key)) {
                            retrySource.get().let { (source, network) -> requestRoutePlanSnapshotRetry(source, network, authorityEpoch) }
                        }
                    }
                },
                action = { claim ->
                    if (isTelemetryClaimCurrent(claim) && isRouteSnapshotEpochCurrent(authorityEpoch)) {
                        // Earlier queued DNS/connection work may have committed
                        // a newer state. Build from a fresh source on this lane.
                        val fresh = runtimeSnapshotProvider.read(profileID)
                        val network = routePlanNetworkContextProvider()
                        retrySource.set(fresh to network)
                        // Before any build, a queued task may observe a legitimate
                        // newer configuration. Re-admit on this lane under its own
                        // epoch; an already-revoked queued task never reaches here.
                        clearPendingRouteSnapshot(key)
                        installed.set(scheduleRoutePlanSnapshotInstall(fresh, claim))
                    }
                },
            )
        ) {
            is AndroidRuntimeMonitorTelemetryAdmission.Accepted -> true
            is AndroidRuntimeMonitorTelemetryAdmission.Coalesced -> {
                clearPendingRouteSnapshot(key)
                // The coalesced task may belong to an already-revoked epoch and
                // cannot take responsibility for this configuration's install.
                requestRoutePlanSnapshotRetry(snapshot, plannedNetwork, authorityEpoch)
                false
            }
            is AndroidRuntimeMonitorTelemetryAdmission.Rejected -> {
                clearPendingRouteSnapshot(key)
                recordTelemetryFailure(
                    kind = AndroidRuntimeMonitorTelemetryKind.Event,
                    detail = "RoutePlanSnapshot install admission rejected: ${admission.detail}",
                )
                requestRoutePlanSnapshotRetry(snapshot, plannedNetwork, authorityEpoch)
                false
            }
        }
    }

    private fun requestRoutePlanSnapshotRetry(
        snapshot: AndroidRuntimeSnapshot,
        network: AndroidRoutingNetworkContext?,
        authorityEpoch: Long,
    ) {
        val lease = currentTelemetryLease() ?: return
        if (network == null || !snapshot.policy.enabled || !routePlanControlEnabled() ||
            routePlanSnapshotCore == null || snapshot.profileID != profileID) return
        val lineage = snapshot.stateVersion.lineage
        val configurationRevision = snapshot.configurationRevision
        // The running task can be older than a newly committed minimum. Its
        // identity may still request a fresh read, never reuse its stale payload.
        requestRoutePlanRetry(RoutePlanRetrySource(lease, configurationRevision, network, authorityEpoch)) {
            synchronized(lifecycleLock) {
                isRouteSnapshotEpochCurrent(authorityEpoch) && currentTelemetryLease() == lease &&
                    routeSnapshotConfigurationRevision == configurationRevision &&
                    routeSnapshotLineage == lineage && routePlanNetworkContextProvider() == network
            }
        }
    }

    private fun requestRoutePlanRetry(source: RoutePlanRetrySource, isCurrent: () -> Boolean) =
        synchronized(routePlanRetryRequestsLock) { routePlanRetry.request(source, isCurrent) }

    private fun cancelRoutePlanRetryForCoveredPublication(key: RoutePlanSnapshotInstallKey): Boolean =
        synchronized(routePlanRetryRequestsLock) {
            val covered = synchronized(lifecycleLock) {
                if (!isRouteSnapshotEpochCurrent(key.authorityEpoch) ||
                    routeSnapshotConfigurationRevision != key.configurationRevision) false else {
                    val minimum = routeSnapshotCommittedMinimum
                    val network = routePlanNetworkContextProvider()
                    synchronized(routeSnapshotLock) {
                        minimum != null && installedRouteSnapshotKey?.let {
                            it.authorityEpoch == key.authorityEpoch && it.configurationRevision == key.configurationRevision &&
                                it.covers(minimum, network)
                        } == true
                    }
                }
            }
            if (covered) routePlanRetry.cancel()
            covered
        }

    /** A deadline only admits work. Core/JNI run later with a fresh exact lease. */
    private fun retryRoutePlanSnapshotInstall(source: RoutePlanRetrySource) {
        if (!isRouteSnapshotEpochCurrent(source.authorityEpoch) || !routePlanControlEnabled() ||
            currentTelemetryLease() != source.lease || routePlanNetworkContextProvider() == null) return
        val delegated = java.util.concurrent.atomic.AtomicBoolean(false)
        val admission = telemetryOwner.admit(
            lease = source.lease,
            kind = AndroidRuntimeMonitorTelemetryKind.Event,
            coalesceKey = ROUTE_SNAPSHOT_INSTALL_COALESCE_KEY,
            onTerminal = { terminal ->
                handleRoutePlanTerminal(terminal, "retry")
                if (!delegated.get()) requestRoutePlanRetry(source) {
                    isRouteSnapshotEpochCurrent(source.authorityEpoch) && currentTelemetryLease() == source.lease
                }
            },
            action = { claim ->
                if (isTelemetryClaimCurrent(claim) && isRouteSnapshotEpochCurrent(source.authorityEpoch)) {
                    val fresh = runtimeSnapshotProvider.read(profileID)
                    delegated.set(true)
                    // No payload or old network context survives the deadline.
                    // A changed configuration/network becomes a new request.
                    scheduleRoutePlanSnapshotInstall(fresh, claim)
                }
            },
        )
        // A coalesced task can belong to a revoked epoch. It will never
        // publish this source, and coalescing delivers no terminal callback.
        if (admission !is AndroidRuntimeMonitorTelemetryAdmission.Accepted &&
            isRouteSnapshotEpochCurrent(source.authorityEpoch) && currentTelemetryLease() == source.lease
        ) requestRoutePlanRetry(source) {
            isRouteSnapshotEpochCurrent(source.authorityEpoch) && currentTelemetryLease() == source.lease
        }
    }

    private fun performRoutePlanSnapshotInstall(
        snapshot: AndroidRuntimeSnapshot,
        plannedNetwork: AndroidRoutingNetworkContext,
        key: RoutePlanSnapshotInstallKey,
        claim: AndroidRuntimeMonitorTelemetryClaim,
        core: AndroidRuntimeRoutePlanSnapshotPort,
        installer: AndroidMihomoRoutePlanSnapshotInstaller,
        authorityEpoch: Long,
    ): Boolean {
        var installed = false
        var nativePublicationAttempted = false
        try {
            synchronized(lifecycleLock) {
                if (!isTelemetryClaimCurrent(claim) || !isRouteSnapshotAuthorityCurrent(snapshot, authorityEpoch) ||
                    routePlanNetworkContextProvider() != plannedNetwork) return false
                routeCatalogOwner?.bind("$connectionProducerID:1", requireNotNull(artifactOwner).artifact.routeAuthorityHash)
                val actualDNS = dnsCapture?.ensure(
                    connectionEvidenceProvenance(), plannedNetwork,
                    isCurrent = { isTelemetryClaimCurrent(claim) &&
                        isRouteSnapshotAuthorityCurrent(snapshot, authorityEpoch) &&
                        routePlanNetworkContextProvider() == plannedNetwork },
                    ownerIsCurrent = { currentTelemetryLease()?.let {
                        telemetryOwner.snapshot().currentLease == it
                    } == true },
                )
                // A scoped control refresh can replace the DNS capture even
                // on the same underlay. Bind only this actual newly captured
                // source for future rows; never fix old pending rows in drain.
                if (actualDNS != null && appliedSourceReceipt != null) {
                    // A failed explicit bind may revoke Native's prior binding.
                    // Keep the next DNS wake eligible even for the same capture.
                    ordinaryNetworkObserved = false
                    ordinaryNetworkContext = null
                    ordinaryCaptureSource = null
                    runCatching {
                        if (ordinaryObservations?.bindAppliedSource(connectionEvidenceProvenance(), appliedSourceReceipt, plannedNetwork) == true &&
                            isTelemetryClaimCurrent(claim) && routePlanNetworkContextProvider() == plannedNetwork) {
                            ordinaryNetworkObserved = true
                            ordinaryNetworkContext = plannedNetwork
                            ordinaryCaptureSource = actualDNS
                        }
                    }
                        .onFailure { logWarning("ordinary observation refreshed capture unavailable") }
                }
            }
            val built = try {
                core.build(snapshot, requireNotNull(artifactOwner).artifact.routeAuthorityHash) {
                    isTelemetryClaimCurrent(claim) && isRouteSnapshotAuthorityCurrent(snapshot, authorityEpoch) &&
                        routePlanNetworkContextProvider() == plannedNetwork
                }
            } catch (_: AndroidRoutePlanNetworkUnavailable) {
                // Network disappeared between admission and request preparation.
                return false
            } catch (error: AndroidDefinitiveHostInternalCoreException) {
                // OP133 cannot replace the catalog while an original native receipt awaits ACK
                // or another scoped control operation holds the publication lock.
                // The existing bounded install retry rereads the owner, state and network.
                if (error.origin == ErrorOrigin.ERROR_ORIGIN_CORE) {
                    val field = error.violations.singleOrNull()?.field
                    if (error.needsFreshRoutePlanRead) return false
                    if (error.code == ErrorCode.ERROR_CODE_CONFLICT && field == "build_route_plan_snapshot.context.expected_state_version") {
                        // Persisting the ACK can advance Core within this very build.
                        val current = runtimeSnapshotProvider.read(profileID)
                        if (current.profileID == snapshot.profileID && current.configurationRevision == snapshot.configurationRevision &&
                            current.stateVersion != snapshot.stateVersion && current.stateVersion.covers(snapshot.stateVersion)) return false
                    }
                }
                throw error
            }
            if (!built.sourceStateVersion.covers(snapshot.stateVersion) ||
                built.configurationRevision != snapshot.configurationRevision ||
                built.planningNetworkContext != plannedNetwork || !isTelemetryClaimCurrent(claim)
            ) return false
            // Build can initialize a learning scope and advance StateVersion. Re-read from Core;
            // RuntimeConfigCache intentionally falls back on read failure and cannot fence installs.
            val fresh = runtimeSnapshotProvider.read(profileID)
            if (prepareRouteSnapshotAuthority(fresh) != authorityEpoch) return false
            if (fresh.profileID != profileID || fresh.stateVersion != built.sourceStateVersion ||
                fresh.configurationRevision != built.configurationRevision
            ) return false
            val ownerEpoch = "$connectionProducerID:1"
            synchronized(lifecycleLock) {
                if (!isTelemetryClaimCurrent(claim) || !isRouteSnapshotAuthorityCurrent(fresh, authorityEpoch) ||
                    routePlanNetworkContextProvider() != plannedNetwork) return false
                nativePublicationAttempted = true
                installer.installForOwner(built.canonicalPayload, built.expectation, ownerEpoch)
                val installedStatus = installer.status().also { status ->
                    require(status.matches(built.expectation) && status.ownerEpoch == ownerEpoch && status.validUntilUnixMS > nowMs()) {
                        "RoutePlanSnapshot expired or changed before publication"
                    }
                    // Only this verified installed scope can attest a flow's original network.
                    flowNetworkCustody.registerInstalled(built, ownerEpoch, status.validUntilUnixMS, nowMs())
                }
                val publishedAt = nowMs()
                val reviewAt = installedStatus.nextReviewAfter(publishedAt)
                synchronized(routeSnapshotLock) {
                    if (pendingRouteSnapshotKey == key) {
                        installedRouteSnapshotKey = RoutePlanSnapshotInstallKey.from(fresh, plannedNetwork, authorityEpoch)
                        installedPresentation = RuntimeRoutePresentation(
                            built.expectation, plannedNetwork, publishedAt, installedStatus.validUntilUnixMS, reviewAt,
                        )
                        pendingRouteSnapshotKey = null
                        installed = true
                    }
                }
                // Publish host readiness/deadline under the same fence as native
                // installation. Revocation cannot cancel, then lose to a late arm.
                if (installed) {
                    routePlanRefreshState.set(AndroidRoutePlanRefreshState.Ready)
                    routePlanExpiry.arm(built.expectation, reviewAt)
                }
            }
        } catch (error: Throwable) {
            val ownsFailure = synchronized(lifecycleLock) {
                if (authorityEpoch != routeSnapshotAuthorityEpoch || routeSnapshotRevocationPending) false else {
                    routePlanRefreshState.set(error.toRoutePlanRefreshState())
                    if (nativePublicationAttempted) routeSnapshotClearRequired = true
                    true
                }
            }
            if (ownsFailure && nativePublicationAttempted) {
                prepareRouteSnapshotAuthority(snapshot, authorityEpoch, preserveRetryBudget = true,
                    revocationState = error.toRoutePlanRefreshState())?.let { nextEpoch ->
                    requestRoutePlanSnapshotRetry(snapshot, plannedNetwork, nextEpoch)
                }
            }
            throw error
        } finally {
            clearPendingRouteSnapshot(key)
        }
        return installed
    }

    /** The deadline callback only admits work; Core and JNI run in the telemetry lane. */
    private fun refreshExpiredRoutePlanSnapshot(wake: AndroidRoutePlanSnapshotExpiry.Wake) {
        if (!active || !routePlanExpiry.isCurrent(wake)) return
        val lease = currentTelemetryLease() ?: return
        val admission = telemetryOwner.admit(
            lease = lease,
            kind = AndroidRuntimeMonitorTelemetryKind.Event,
            coalesceKey = ROUTE_SNAPSHOT_INSTALL_COALESCE_KEY,
            onTerminal = { terminal ->
                handleRoutePlanTerminal(terminal, "expiry")
                if (active) routePlanExpiry.retry(wake)
            },
            action = { claim ->
                if (!isTelemetryClaimCurrent(claim) || !routePlanExpiry.isCurrent(wake)) {
                    false
                } else {
                    try {
                        // The diagnostic cache can return an older snapshot on
                        // read failure. An expiry must only use a fresh source.
                        val snapshot = runtimeSnapshotProvider.read(profileID)
                        isTelemetryClaimCurrent(claim) && routePlanExpiry.isCurrent(wake) &&
                            scheduleRoutePlanSnapshotInstall(snapshot, claim)
                    } catch (error: Throwable) {
                        synchronized(lifecycleLock) {
                            if (active && routePlanExpiry.isCurrent(wake)) {
                                routePlanRefreshState.set(error.toRoutePlanRefreshState())
                            }
                        }
                        throw error
                    }
                }
            },
        )
        if (admission !is AndroidRuntimeMonitorTelemetryAdmission.Accepted) {
            routePlanExpiry.retry(wake)
        }
    }

    private fun clearPendingRouteSnapshot(key: RoutePlanSnapshotInstallKey) {
        synchronized(routeSnapshotLock) {
            if (pendingRouteSnapshotKey == key) pendingRouteSnapshotKey = null
        }
    }

    /**
     * An exact artifact owner admits control maintenance even with global smart routing off.
     * Build does not mint consent: shared Go alone owns committed scoped leases, and the
     * legacy payload independently preserves its fixed/temporary/persistent directives.
     */
    private fun routePlanControlEnabled(): Boolean =
        artifactOwner != null && routePlanSnapshotCore != null && routePlanSnapshotInstaller != null

    private fun ensureRoutePlanSnapshotDisabled(): Boolean {
        routePlanExpiry.cancel()
        routePlanRetry.cancel()
        val installer = routePlanSnapshotInstaller ?: return false
        synchronized(routeSnapshotLock) {
            if (disabledRouteSnapshotCleared) return true
            installer.clear()
            check(!installer.status().installed) {
                "disabled smart routing retained an installed RoutePlanSnapshot"
            }
            pendingRouteSnapshotKey = null
            installedRouteSnapshotKey = null
            installedPresentation = null
            disabledRouteSnapshotCleared = true
        }
        routePlanRefreshState.set(AndroidRoutePlanRefreshState.Idle)
        return true
    }

    private fun probeHostSoon(task: ReactiveProbeTask) {
        val probeStart = probeGate.tryStartProbe(task.matchKey.cacheKey(), task.environment) ?: return
        val lease = currentTelemetryLease() ?: run {
            probeGate.rejectProbe(probeStart)
            return
        }
        val completion = AtomicReference(ReactiveProbeCompletion.Pending)
        probeQueuedCount.incrementAndGet()
        when (
            val admission = telemetryOwner.admit(
                lease = lease,
                kind = AndroidRuntimeMonitorTelemetryKind.Probe,
                coalesceKey = probeStart.scopedKey,
                onTerminal = { terminal ->
                    when (completion.get()) {
                        ReactiveProbeCompletion.Succeeded -> probeGate.finishProbe(probeStart, success = true)
                        ReactiveProbeCompletion.Failed -> probeGate.finishProbe(probeStart, success = false)
                        ReactiveProbeCompletion.Pending,
                        ReactiveProbeCompletion.Stale,
                        -> probeGate.rejectProbe(probeStart)
                    }
                    handleTelemetryTerminal(terminal)
                },
                action = { claim ->
                    probeRunCount.incrementAndGet()
                    val runID = UUID.randomUUID().toString().replace("-", "").lowercase()
                    val execution = probeHost(task, claim, runID)
                    if (execution == null) {
                        completion.set(ReactiveProbeCompletion.Stale)
                    } else {
                        completion.set(
                            if (execution.anySuccess) {
                                ReactiveProbeCompletion.Succeeded
                            } else {
                                ReactiveProbeCompletion.Failed
                            },
                        )
                    }
                    if (execution != null && execution.samples.isNotEmpty() && isTelemetryClaimCurrent(claim)) {
                        reportMetricSamples(
                            execution.samples,
                            "reactive connect probe",
                            claim,
                            automaticProbeEvidenceProvenance(runID, claim.claimID),
                        )
                    }
                },
            )
        ) {
            is AndroidRuntimeMonitorTelemetryAdmission.Accepted -> Unit
            is AndroidRuntimeMonitorTelemetryAdmission.Coalesced -> {
                probeGate.rejectProbe(probeStart)
            }
            is AndroidRuntimeMonitorTelemetryAdmission.Rejected -> {
                probeGate.rejectProbe(probeStart)
                recordTelemetryFailure(
                    kind = AndroidRuntimeMonitorTelemetryKind.Probe,
                    detail = "probe admission rejected: ${admission.detail}",
                )
            }
        }
    }

    private fun probeHost(
        task: ReactiveProbeTask,
        claim: AndroidRuntimeMonitorTelemetryClaim,
        runID: String,
    ): ReactiveProbeExecution? {
        if (!isTelemetryClaimCurrent(claim)) return null
        if (probeEnvironment(task.routePlan.networkContextID, task.planningNetworkContext) != task.environment) {
            return null
        }
        val results = connectProbe(
            MihomoConnectProbeRequest(
                tags = task.paths.map(AndroidRuntimePath::tag),
                host = task.host,
                port = task.port,
                timeoutMS = task.timeoutMS,
            ),
        )
        if (
            !isTelemetryClaimCurrent(claim) ||
            probeEnvironment(task.routePlan.networkContextID, task.planningNetworkContext) != task.environment
        ) {
            return null
        }
        val recordedAt = (System.currentTimeMillis() / 1_000L).coerceAtLeast(1L)
        val samples = task.paths.zip(results).map { (path, result) ->
            runtimeReactiveConnectProbeDiagnosticMetric(
                profileID = profileID,
                runID = runID,
                host = task.host,
                port = task.port,
                matchKey = task.matchKey,
                path = path,
                result = result,
                routePlan = task.routePlan,
                recordedAt = recordedAt,
            )
        }
        return ReactiveProbeExecution(
            samples = samples,
            anySuccess = results.any(MihomoConnectProbeResult::success),
        )
    }

    private fun reactiveProbeTask(
        snapshot: RuntimeConnectionSnapshot,
        decision: RuntimePathPlanDecision,
    ): ReactiveProbeTask? {
        val routePlan = decision.routePlan ?: return null
        if (
            snapshot.host.isBlank() ||
            snapshot.destinationPort !in 1..65535 ||
            routePlan.validUntilUnixMS <= nowMs()
        ) {
            return null
        }
        val paths = buildList {
            add(routePlan.primary)
            routePlan.secondary?.takeIf { it != routePlan.primary }?.let(::add)
        }
        if (paths.isEmpty() || paths.size > 2 || paths.any { it.tag.isBlank() }) return null
        val environment = probeEnvironment(
            routePlan.networkContextID,
            decision.networkContext,
        ) ?: return null
        if (environment.contextID != routePlan.networkContextID) return null
        return ReactiveProbeTask(
            host = snapshot.host,
            port = snapshot.destinationPort,
            matchKey = decision.matchKey,
            paths = paths,
            timeoutMS = decision.probePolicy.probeTimeoutMS.coerceIn(100, 30_000),
            routePlan = routePlan,
            environment = environment,
            planningNetworkContext = decision.networkContext,
        )
    }

    private fun currentTelemetryLease(): AndroidRuntimeMonitorTelemetryLease? =
        synchronized(lifecycleLock) {
            telemetryLease.takeIf {
                !stopped && connectionState == ConnectionState.Connected
            }
        }

    private fun isTelemetryClaimCurrent(claim: AndroidRuntimeMonitorTelemetryClaim): Boolean {
        val lifecycleCurrent = synchronized(lifecycleLock) {
            !stopped &&
                connectionState == ConnectionState.Connected &&
                telemetryLease == claim.lease
        }
        return lifecycleCurrent && telemetryOwner.isCurrent(claim)
    }

    private fun connectionEvidenceProvenance(): AndroidRuntimeEvidenceProvenance =
        AndroidRuntimeEvidenceProvenance(
            profileID = profileID,
            owner = requireNotNull(artifactOwner) {
                "runtime monitor omitted its exact tunnel artifact owner"
            },
            producer = AndroidRuntimeEvidenceProducerRef(
                opaqueID = connectionProducerID,
                generation = 1L,
                kind = AndroidRuntimeEvidenceProducerKind.ConnectionMonitor,
            ),
        )

    private fun prepareOrdinaryObservationSource() {
        val port = ordinaryObservations ?: return
        val originalOwner = artifactOwner ?: return
        val originalSource = appliedSourceReceipt ?: return
        if (!originalSource.matches(profileID, originalOwner.artifact)) return
        val catalog = routeCatalogOwner ?: return
        val capture = dnsCapture ?: return
        val network = routePlanNetworkContextProvider() ?: return
        try {
            synchronized(lifecycleLock) {
                val originalLease = telemetryLease ?: return
                fun current(): Boolean = !stopped && artifactOwner === originalOwner &&
                    (connectionState == ConnectionState.Starting || connectionState == ConnectionState.Connected) &&
                    telemetryLease == originalLease && telemetryOwner.snapshot().currentLease == originalLease &&
                    routePlanNetworkContextProvider() == network
                if (!current()) return
                val provenance = connectionEvidenceProvenance()
                catalog.bind("$connectionProducerID:1", originalOwner.artifact.routeAuthorityHash)
                val source = capture.ensure(provenance, network, ::current, ::current) ?: return
                if (!current() || source.ownerEpoch != "$connectionProducerID:1" ||
                    source.artifactSHA256 != originalOwner.artifact.routeAuthorityHash) return
                if (port.bindAppliedSource(provenance, originalSource, network)) {
                    ordinaryNetworkObserved = true
                    ordinaryNetworkContext = network
                    ordinaryCaptureSource = source
                }
            }
        } catch (_: Exception) {
            logWarning("ordinary observation source unavailable; initial or unfenced flows remain unknown")
        }
    }

    private fun automaticProbeEvidenceProvenance(
        runID: String,
        generation: Long,
    ): AndroidRuntimeEvidenceProvenance =
        AndroidRuntimeEvidenceProvenance(
            profileID = profileID,
            owner = requireNotNull(artifactOwner) {
                "automatic probe omitted its exact tunnel artifact owner"
            },
            producer = AndroidRuntimeEvidenceProducerRef(
                opaqueID = "ap1:$runID",
                generation = generation,
                kind = AndroidRuntimeEvidenceProducerKind.AutomaticProbe,
            ),
        )

    // Retry and expiry share the same admission key. Label the failure without
    // logging identities from the snapshot or changing the original exception.
    private fun handleRoutePlanTerminal(terminal: AndroidRuntimeMonitorTelemetryTerminal, stage: String) {
        handleTelemetryTerminal(
            if (terminal.kind == AndroidRuntimeMonitorTelemetryTerminalKind.ActionFailed) {
                terminal.copy(detail = "runtime telemetry action failed route_plan=$stage")
            } else terminal,
        )
    }

    private fun handleTelemetryTerminal(
        terminal: AndroidRuntimeMonitorTelemetryTerminal,
        eventDrainClaim: RuntimeEventDrainClaim? = null,
    ) {
        when (terminal.kind) {
            AndroidRuntimeMonitorTelemetryTerminalKind.Succeeded -> {
                if (
                    terminal.claim.kind == AndroidRuntimeMonitorTelemetryKind.Event &&
                    eventBuffer.needsDrainClaim()
                ) {
                    scheduleEventDrain()
                }
            }
            AndroidRuntimeMonitorTelemetryTerminalKind.ActionFailed -> {
                if (terminal.claim.kind == AndroidRuntimeMonitorTelemetryKind.Event) {
                    eventDrainClaim?.let(eventBuffer::releaseDrain)
                }
                recordTelemetryFailure(
                    terminal.claim.kind,
                    terminal.diagnosticDetail(terminal.cause?.message),
                )
                terminal.cause?.let {
                    val message = if (terminal.claim.coalesceKey == ROUTE_SNAPSHOT_INSTALL_COALESCE_KEY) {
                        terminal.detail
                    } else "runtime telemetry action failed"
                    logError(message, it)
                }
            }
            AndroidRuntimeMonitorTelemetryTerminalKind.StartDeadlineExceeded,
            AndroidRuntimeMonitorTelemetryTerminalKind.RunningDeadlineExceededOutcomeUnknown,
            AndroidRuntimeMonitorTelemetryTerminalKind.RunningDeadlineUnavailableBeforeAction,
            AndroidRuntimeMonitorTelemetryTerminalKind.RejectedSynchronousExecution,
            -> {
                if (terminal.claim.kind == AndroidRuntimeMonitorTelemetryKind.Event) {
                    eventDrainClaim?.let(eventBuffer::releaseDrain)
                }
                recordTelemetryFailure(terminal.claim.kind, terminal.diagnosticDetail())
            }
            AndroidRuntimeMonitorTelemetryTerminalKind.LeaseStoppedBeforeStart,
            AndroidRuntimeMonitorTelemetryTerminalKind.LeaseStoppedOutcomeUnknown,
            AndroidRuntimeMonitorTelemetryTerminalKind.LeaseRevokedBeforeStart,
            AndroidRuntimeMonitorTelemetryTerminalKind.LeaseRevokedOutcomeUnknown,
            AndroidRuntimeMonitorTelemetryTerminalKind.RejectedCapacity,
            AndroidRuntimeMonitorTelemetryTerminalKind.RejectedDeadlineLane,
            AndroidRuntimeMonitorTelemetryTerminalKind.RejectedExecutionLane,
            AndroidRuntimeMonitorTelemetryTerminalKind.RejectedStaleLease,
            AndroidRuntimeMonitorTelemetryTerminalKind.RejectedOwnerPoisoned,
            -> Unit
        }
    }

    private fun recordTelemetryFailure(
        kind: AndroidRuntimeMonitorTelemetryKind,
        detail: String,
    ) {
        val normalized = detail.ifBlank { "runtime telemetry action failed" }
        recordReportFailure("${kind.wireValue}: $normalized")
        logWarning(
            "runtime telemetry ${kind.wireValue} degraded without stopping the VPN data plane: " +
                normalized,
        )
    }

    private fun AndroidRuntimeMonitorTelemetryTerminal.diagnosticDetail(
        causeDetail: String? = null,
    ): String {
        val elapsed = (terminalElapsedMs - admittedElapsedMs).coerceAtLeast(0L)
        val key = claim.coalesceKey.replace('\u0000', ':')
        val reason = causeDetail?.takeIf(String::isNotBlank) ?: detail
        return "terminal=${kind.name} claim=${claim.claimID} key=$key elapsed_ms=$elapsed; $reason"
    }

    override fun statusSnapshot(): AndroidRuntimeMonitorSnapshot {
        val state = connectionState
        // A status poll during initial binding can already report the acknowledged subscription.
        val includeSources = !bindingInitialSources
        val networkBefore = if (includeSources) routePlanNetworkContextProvider() else null
        val sourceBefore = if (state == ConnectionState.Connected && includeSources && artifactOwner != null) {
            runCatching { routeCatalogOwner?.read() }.getOrNull()?.takeIf {
                it.ownerEpoch == "$connectionProducerID:1" && it.artifactSHA256 == artifactOwner.artifact.routeAuthorityHash
            }
        } else null
        val scoped=sourceBefore?.let { runCatching { scopedEnhancementStatus?.read() }.getOrNull() }
        val routePlan = if (includeSources) runCatching { routePlanSnapshotInstaller?.status() }.getOrNull() else null
        val presentation = installedPresentation
        val sourceAfter=sourceBefore?.let { runCatching { routeCatalogOwner?.read() }.getOrNull() }
        val sourceCurrent=sourceBefore!=null && sourceBefore==sourceAfter && active && networkBefore!=null && networkBefore==routePlanNetworkContextProvider()
        val outcome = presentation?.outcome?.get()?.takeIf {
            presentation.network == networkBefore && routePlan?.matches(presentation.expectation) == true &&
                routePlan.ownerEpoch == connectionOwnerEpoch && presentation === currentPresentation()
        }
        val failures = reportFailures.get()
        return AndroidRuntimeMonitorSnapshot(
            connectionState = connectionState.toSnapshotState(),
            eventCount = eventCount.get(),
            observationReports = observationReportCount.get(),
            observationsReported = observationReportedCount.get(),
            metricReports = metricReportCount.get(),
            metricSamplesReported = metricReportedCount.get(),
            successfulMetricSamplesSkipped = successfulMetricSkippedCount.get(),
            skippedEventCount = skippedEventCount.get() + eventBuffer.compactedCount(),
            probeQueued = probeQueuedCount.get(),
            probeRun = probeRunCount.get(),
            snapshotStages = snapshotStageCount.get(),
            reportFailures = failures.count,
            lastError = failures.detail,
            pendingEventBatches = eventBuffer.pendingCount(),
            droppedEventBatches = eventBuffer.droppedCount(),
            adaptiveRoutePlan = routePlan,
            adaptiveRoutePlanOutcome = outcome,
            adaptiveRoutePlanRefreshState = routePlanRefreshState.get(),
            targetEvidence = if (includeSources) targetEvidenceStatus() else null,
            sessionNodeTraffic = sessionNodeTraffic.get().takeIf { active },
            routeAuthoritySource = sourceBefore.takeIf { sourceCurrent }?.copy(profileID=profileID),
            scopedEnhancement = scoped?.takeIf { sourceCurrent && (!it.installed || it.ownerEpoch==sourceBefore!!.ownerEpoch && it.loadedArtifactSHA256==sourceBefore.artifactSHA256) }
                ?.fencedToAndroidNetwork(networkBefore!!),
        )
    }

    private fun Throwable.toRoutePlanRefreshState(): AndroidRoutePlanRefreshState {
        val operation = this as? AndroidControlV1OperationException
        val noEligiblePath = operation?.code == ErrorCode.ERROR_CODE_FAILED_PRECONDITION &&
            operation.violations.any { violation ->
                violation.field == "build_route_plan_snapshot.candidates"
            }
        return if (noEligiblePath) {
            AndroidRoutePlanRefreshState.NoEligiblePath
        } else {
            AndroidRoutePlanRefreshState.Failed
        }
    }

    private fun ConnectionState.toSnapshotState(): AndroidRuntimeMonitorConnectionState =
        when (this) {
            ConnectionState.New -> AndroidRuntimeMonitorConnectionState.New
            ConnectionState.Starting -> AndroidRuntimeMonitorConnectionState.Starting
            ConnectionState.Connected -> AndroidRuntimeMonitorConnectionState.Connected
            ConnectionState.Failed -> AndroidRuntimeMonitorConnectionState.Failed
            ConnectionState.Stopped -> AndroidRuntimeMonitorConnectionState.Stopped
        }

    private fun runtimeConfigData(force: Boolean = false): AndroidRuntimeSnapshot? {
        return runtimeConfigCache.data(force)
    }

    /**
     * OP118 may advance durable Core state when a closed suspect observation is retained. Planning
     * against the pre-report five-second cache can therefore only repeat an already stale OP123
     * request. Treat the observation receipt as a minimum fence and refresh only when needed.
     */
    private fun runtimeConfigDataCovering(
        minimum: AndroidCoreStateVersion,
    ): AndroidRuntimeSnapshot? {
        val cached = runtimeConfigData()
        if (cached?.stateVersion?.covers(minimum) == true) return cached
        return runtimeConfigData(force = true)
            ?.takeIf { it.stateVersion.covers(minimum) }
    }

    private fun planRuntimePathRefreshing(
        initial: AndroidRuntimeSnapshot,
        hosts: List<String>,
        minimum: AndroidCoreStateVersion,
        claim: AndroidRuntimeMonitorTelemetryClaim,
    ): RuntimePathPlanningResult? {
        var snapshot = initial
        repeat(MAX_RUNTIME_PLAN_REFRESH_ATTEMPTS) { attempt ->
            if (!isTelemetryClaimCurrent(claim)) return null
            try {
                return RuntimePathPlanningResult(
                    snapshot = snapshot,
                    decisions = runtimePathPlanner.plan(snapshot, hosts),
                )
            } catch (failure: Throwable) {
                if (
                    !failure.isRuntimePlanningStateConflict() ||
                    attempt + 1 >= MAX_RUNTIME_PLAN_REFRESH_ATTEMPTS
                ) {
                    throw failure
                }
                val refreshed = runtimeConfigData(force = true)
                if (
                    refreshed == null ||
                    !refreshed.stateVersion.covers(minimum) ||
                    refreshed.stateVersion == snapshot.stateVersion
                ) {
                    throw failure
                }
                snapshot = refreshed
            }
        }
        error("runtime planning retry bound was not terminal")
    }

    private fun Throwable.isRuntimePlanningStateConflict(): Boolean {
        val operation = this as? AndroidControlV1OperationException ?: return false
        return operation.code == ErrorCode.ERROR_CODE_CONFLICT &&
            operation.origin == app.netpilot.contract.v1.ErrorOrigin.ERROR_ORIGIN_CORE &&
            operation.retryable &&
            operation.violations.any { violation ->
                violation.field == "plan_runtime_paths.context.expected_state_version"
            }
    }

    private enum class ReactiveProbeCompletion {
        Pending,
        Succeeded,
        Failed,
        Stale,
    }

    private data class ReactiveProbeTask(
        val host: String,
        val port: Int,
        val matchKey: RuntimeMatchKey,
        val paths: List<AndroidRuntimePath>,
        val timeoutMS: Int,
        val routePlan: RuntimeRoutePlanEvidence,
        val environment: RuntimeProbeEnvironment,
        val planningNetworkContext: AndroidRoutingNetworkContext?,
    )

    private data class ReactiveProbeExecution(
        val samples: List<MetricSample>,
        val anySuccess: Boolean,
    )

    private data class RuntimePathPlanningResult(
        val snapshot: AndroidRuntimeSnapshot,
        val decisions: Map<String, RuntimePathPlanDecision>,
    )

    private data class RoutePlanSnapshotInstallKey(
        val profileID: String,
        val configurationRevision: String,
        val authorityEpoch: Long,
        val stateVersion: AndroidCoreStateVersion,
        val androidNetworkGeneration: Long,
        val networkRevision: Long,
        val dnsEpoch: Long,
        val routeEpoch: Long,
    ) {
        fun covers(minimum: AndroidCoreStateVersion, network: AndroidRoutingNetworkContext?) =
            stateVersion.covers(minimum) &&
                androidNetworkGeneration == (network?.androidNetworkGeneration ?: 0L) &&
                networkRevision == (network?.revision ?: 0L) &&
                dnsEpoch == (network?.dnsEpoch ?: 0L) && routeEpoch == (network?.routeEpoch ?: 0L)

        companion object {
            fun from(
                snapshot: AndroidRuntimeSnapshot,
                network: AndroidRoutingNetworkContext?,
                authorityEpoch: Long,
            ) = RoutePlanSnapshotInstallKey(
                profileID = snapshot.profileID,
                configurationRevision = snapshot.configurationRevision,
                authorityEpoch = authorityEpoch,
                stateVersion = snapshot.stateVersion,
                androidNetworkGeneration = network?.androidNetworkGeneration ?: 0L,
                networkRevision = network?.revision ?: 0L,
                dnsEpoch = network?.dnsEpoch ?: 0L,
                routeEpoch = network?.routeEpoch ?: 0L,
            )
        }
    }

    private companion object {
        const val ROUTE_NETWORK_REFRESH_COALESCE_KEY = "route-network-source-refresh"
        const val TAG = "NetpilotRuntime"
        const val CONNECTION_STOP_TIMEOUT_MS = 5_000L
        const val TELEMETRY_STOP_TIMEOUT_MS = 5_000L
        const val MAX_EVIDENCE_BATCH_SIZE = 128
        const val MAX_EVENT_DRAIN_ITEMS = AndroidRuntimePathPlanningPort.MAX_ADDITIONAL_HOSTS
        const val MAX_PENDING_CONNECTION_EVENTS = 256
        const val MAX_TRACKED_CONNECTIONS = 512
        const val SHUTDOWN_REPORT_ATTEMPTS = 2
        const val SHUTDOWN_REPORT_TIMEOUT_MS = 500L
        // A stuck JNI call can outlive interruption. Share one bounded worker across sessions.
        val shutdownReportExecutor = newAndroidBoundedSingleThreadLane("NetpilotShutdownObservations", 1)
        const val EVENT_DRAIN_COALESCE_KEY = "connection-events"
        const val ROUTE_SNAPSHOT_INSTALL_COALESCE_KEY = "route-plan-snapshot-install"
        const val MAX_RUNTIME_PLAN_REFRESH_ATTEMPTS = 3
        // Cheap native hints detect failed dials with no live tracker. The safety sweep also
        // refreshes capture and loss counters when no observation reached either ring.
        const val TARGET_EVIDENCE_WAKE_INTERVAL_MS = 2_000L
        const val TARGET_EVIDENCE_SWEEP_TICKS = 5
    }
}

private data class RuntimeConnectionEventKey(
    val id: String,
    val createdAt: Long,
)

private fun RuntimeConnectionSnapshot.eventKey(): RuntimeConnectionEventKey =
    RuntimeConnectionEventKey(id = id, createdAt = createdAt)

internal enum class RuntimeFlowConstraintClass {
    Fixed,
    Adaptive,
    Fallback,
}

/**
 * Transitional production fence for the legacy DecisionCache writer.
 *
 * The class is derived only from Mihomo's post-match metadata plus the Core-owned OP123 source.
 * Missing, inconsistent, engine-mode or concrete imported evidence is fixed; a hostname alone can
 * never opt traffic into learning.
 */
internal fun runtimeFlowConstraintClass(
    snapshot: RuntimeConnectionSnapshot,
    decision: RuntimePathPlanDecision,
    nativeCustodyVerified: Boolean = false,
): RuntimeFlowConstraintClass {
    if (decision.routePlan == null) return RuntimeFlowConstraintClass.Fixed
    if (!ROUTE_RULE_FINGERPRINT.matches(snapshot.routeRuleFingerprint)) {
        return RuntimeFlowConstraintClass.Fixed
    }
    val routePlan = requireNotNull(decision.routePlan)
    if (nativeCustodyVerified) {
        val native = snapshot.nativePlanCustody ?: return RuntimeFlowConstraintClass.Fixed
        val winner = snapshot.routePlanWinnerAdapter.ifBlank { snapshot.outbound }
        if (snapshot.routePlanGeneration != native.planGeneration || !sameRuntimeAdapter(winner, snapshot.outbound) ||
            !sameRuntimeAdapter(winner, snapshot.routePlanRecommendedAdapter) &&
            !sameRuntimeAdapter(winner, snapshot.routePlanSecondaryAdapter)) {
            return RuntimeFlowConstraintClass.Fixed
        }
    } else if (snapshot.routePlanGeneration > 0L) {
        val primary = runtimePathTag(routePlan.primary)
        val secondary = runtimeRoutePlanSecondaryTag(routePlan)
        val winner = snapshot.routePlanWinnerAdapter.ifBlank { snapshot.outbound }
        if (
            snapshot.routePlanGeneration != routePlan.generation ||
            !sameRuntimeAdapter(snapshot.routePlanRecommendedAdapter, primary) ||
            !sameRuntimeAdapter(winner, snapshot.outbound) ||
            !sameRuntimeAdapter(winner, primary) &&
            (secondary == null || !sameRuntimeAdapter(winner, secondary))
        ) {
            return RuntimeFlowConstraintClass.Fixed
        }
    } else if (!sameRuntimeAdapter(snapshot.routeOriginalAdapter, snapshot.outbound)) {
        return RuntimeFlowConstraintClass.Fixed
    }
    val kind = snapshot.routeResolutionKind
    val ruleMode = snapshot.routeResolutionMode == "rule"
    return when (decision.selection.source) {
        app.netpilot.contract.v1.RuntimePathPlanSource
            .RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY_FIXED -> RuntimeFlowConstraintClass.Fixed
        app.netpilot.contract.v1.RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY -> {
            if (
                ruleMode &&
                (kind == "concrete_rule" || kind == "profile_fallback")
            ) {
                RuntimeFlowConstraintClass.Adaptive
            } else {
                RuntimeFlowConstraintClass.Fixed
            }
        }
        app.netpilot.contract.v1.RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY -> {
            if (ruleMode && (kind == "profile_fallback" || kind == "unmatched")) {
                RuntimeFlowConstraintClass.Fallback
            } else {
                RuntimeFlowConstraintClass.Fixed
            }
        }
        app.netpilot.contract.v1.RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_AVAILABLE_PATHS,
        app.netpilot.contract.v1.RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_UNSPECIFIED,
        app.netpilot.contract.v1.RuntimePathPlanSource.UNRECOGNIZED,
        -> RuntimeFlowConstraintClass.Fixed
    }
}

internal fun sameRuntimeAdapter(resolved: String, observed: String): Boolean {
    if (resolved.isBlank() || observed.isBlank()) return false
    return if (
        resolved.equals("DIRECT", ignoreCase = true) ||
        observed.equals("DIRECT", ignoreCase = true)
    ) {
        resolved.equals(observed, ignoreCase = true)
    } else {
        resolved == observed
    }
}

private val ROUTE_RULE_FINGERPRINT = Regex("sha256:[0-9a-f]{64}")

/**
 * Retains the real connect-only outcome, including local/control failures.
 * OP117 stores it as diagnostics, not all-target node health or legacy cache
 * evidence. Neither a returned connection nor a target refusal proves a node's
 * global availability. The issued native target-learning chain retains its own
 * custody; this Host probe must not manufacture a target admission receipt.
 */
internal fun runtimeReactiveConnectProbeDiagnosticMetric(
    profileID: String,
    runID: String,
    host: String,
    port: Int,
    matchKey: RuntimeMatchKey,
    path: AndroidRuntimePath,
    result: MihomoConnectProbeResult,
    routePlan: RuntimeRoutePlanEvidence,
    recordedAt: Long,
): MetricSample {
    require(result.tag == path.tag)
    return MetricSample.newBuilder()
        .setId(stableEvidenceID("metric-probe", runID, host, port.toString(), "tcp", path.type, path.name))
        .setProfileId(profileID)
        .setMatchKind(matchKey.kind)
        .setMatchValue(matchKey.value)
        .setPath(path.toProto())
        .setSuccess(result.success)
        .setLatencyMs(result.latencyMS.coerceAtLeast(0L))
        .setFailureReason(result.failure?.wireValue.orEmpty())
        .setRecordedUnixSeconds(recordedAt)
        .setNetworkContextId(routePlan.networkContextID)
        .setRoutePlanGeneration(routePlan.generation)
        .setAttemptSource(FlowAttemptSource.FLOW_ATTEMPT_SOURCE_REACTIVE_PROBE)
        .build()
}

internal fun shouldRecordRuntimeMetricSample(
    logLevel: String,
    upload: Long,
    download: Long,
    confirmedSuspect: Boolean,
): Boolean {
    if (upload > 0) {
        if (download <= 0) {
            return confirmedSuspect
        }
    }
    if (download > 0) {
        return isVerboseRuntimeLogLevel(logLevel)
    }
    return false
}

internal fun isVerboseRuntimeLogLevel(logLevel: String): Boolean {
    return when (logLevel.trim().lowercase()) {
        "debug", "info" -> true
        else -> false
    }
}

internal fun shouldRecordRuntimeObservation(logLevel: String, closed: Boolean, suspect: Boolean): Boolean {
    if (suspect) {
        return true
    }
    return when (logLevel.lowercase()) {
        "debug" -> true
        "info" -> closed
        else -> false
    }
}

internal fun expectedStatusForURL(targetURL: String, configured: String): String {
    val expected = configured.trim()
    if (expected.isNotBlank() && expected.lowercase() != "auto") {
        return expected
    }
    val path = runCatching { URL(targetURL).path }.getOrDefault("")
    return if (path.endsWith("/generate_204") || path == "/generate_204") {
        "204"
    } else {
        "200-599"
    }
}

private fun defaultRuntimeProbeEnvironment(
    contextID: String,
    plannedContext: AndroidRoutingNetworkContext?,
): RuntimeProbeEnvironment = RuntimeProbeEnvironment(
    contextID = contextID,
    transport = plannedContext?.transport?.toProbeTransport() ?: RuntimeProbeTransport.Other,
    metered = plannedContext?.metered ?: false,
    interactive = true,
    deviceIdle = false,
)

internal fun runtimePathTag(path: AndroidRuntimePath): String = path.tag

internal fun runtimePathForTag(
    tag: String,
    outboundType: String,
    lookup: Map<String, AndroidRuntimePath>,
): AndroidRuntimePath {
    val normalizedTag = tag.trim()
    val matched = lookup[normalizedTag]
    if (matched != null) return matched
    if (normalizedTag.equals("DIRECT", ignoreCase = true) ||
        outboundType.trim().lowercase() == "direct"
    ) {
        return AndroidRuntimePath("direct")
    }
    return AndroidRuntimePath("proxy_group", normalizedTag)
}

// A hidden UI can combine adjacent progress updates on an already two-way
// flow. Preserve first replies, one-way stall boundaries, terminal events,
// transfer trials and anomalous windows at the original polling cadence.
internal fun RuntimeConnectionSnapshot.canCoalesceProgress(previous: RuntimeConnectionSnapshot?): Boolean =
    state == "active" && !closed && !stallFallbackRecorded && download > 0L && upload > 0L &&
        routeTransferTrialIdentitySHA256.isEmpty() && transferWindowIssue.isEmpty() &&
        previous != null && !previous.closed && previous.download > 0L && previous.upload > 0L &&
        download >= previous.download && upload >= previous.upload &&
        (download > previous.download || upload > previous.upload) &&
        previous.outbound == outbound && previous.routePlanGeneration == routePlanGeneration &&
        previous.routeTransferTrialIdentitySHA256.isEmpty() && previous.transferWindowIssue.isEmpty()

internal fun RuntimeConnectionSnapshot.isPassiveUdpUpload(): Boolean =
    closed && network == "udp" && upload > 0L && download == 0L &&
        !stallFallbackRecorded && routePlanFailedAdapters.isEmpty() &&
        routeTransferTrialIdentitySHA256.isEmpty() && routeChangeReason != "fallback" &&
        routeSelectionBasis != "fallback" && routeSelectionBasis != "exploration" &&
        transferWindowIssue.isEmpty() && routeAttemptBindingIssue.isEmpty()

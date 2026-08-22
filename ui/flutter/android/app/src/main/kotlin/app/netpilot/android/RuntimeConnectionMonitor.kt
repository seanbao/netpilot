package app.netpilot.android

import app.netpilot.contract.v1.MetricSample
import app.netpilot.contract.v1.FlowAttemptSource
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.RuntimeObservation
import java.net.URL
import java.util.UUID
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference

internal class RuntimeConnectionMonitor(
    private val profileID: String,
    private val sessionRef: AndroidTunnelSessionRef? = null,
    private val artifactOwner: AndroidTunnelArtifactOwner? = null,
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
    runtimeSnapshotProvider: AndroidRuntimeSnapshotProvider = AndroidNetpilotRuntimeSnapshotProvider,
    private val runtimePathPlanner: AndroidRuntimePathPlanningPort = AndroidProductionRuntimeCorePorts,
    private val connectProbe: (MihomoConnectProbeRequest) -> List<MihomoConnectProbeResult> =
        MihomoConnectProbeClient()::probe,
    private val probeEnvironment: (
        String,
        AndroidRoutingNetworkContext?,
    ) -> RuntimeProbeEnvironment? = ::defaultRuntimeProbeEnvironment,
    private val routePlanSnapshotCore: AndroidRuntimeRoutePlanSnapshotPort? = null,
    private val routePlanSnapshotInstaller: AndroidMihomoRoutePlanSnapshotInstaller? = null,
    private val routePlanNetworkContextProvider: () -> AndroidRoutingNetworkContext? =
        AndroidRoutingNetworkContextAuthority::snapshot,
    private val nowMs: () -> Long = System::currentTimeMillis,
    private val routePlanDeadlines: AndroidRuntimeMonitorTelemetryDeadlinePort = ROUTE_PLAN_DEADLINES,
    private val logWarning: (String) -> Unit = { message -> NetpilotLog.w(TAG, message) },
    private val logError: (String, Throwable) -> Unit = { message, error ->
        NetpilotLog.e(TAG, message, error)
    },
) : RuntimeConnectionSnapshotHandler, AndroidRuntimeMonitorHandle {
    init {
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
    private var connectionState = ConnectionState.New
    private var client: RuntimeCommandClientConnection? = null
    private var connectionTicket: AndroidRuntimeMonitorConnectionTicket? = null
    private var telemetryLease: AndroidRuntimeMonitorTelemetryLease? = null

    @Volatile
    private var stopped = false
    private val runtimeConfigCache = RuntimeConfigCache(
        profileID = profileID,
        runtimeSnapshotProvider = runtimeSnapshotProvider,
        resolveLogLevel = { it.policy.logLevel },
    )
    private val probeGate = RuntimeProbeGate()
    private val connectionProducerID =
        "rm1:${UUID.randomUUID().toString().replace("-", "").lowercase()}"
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
    private val lastRoutePlanOutcome = AtomicReference<AndroidRoutePlanOutcomeStatus?>(null)
    private val routePlanRefreshState = AtomicReference(AndroidRoutePlanRefreshState.Idle)
    private val reportFailureCount = AtomicLong(0)
    @Volatile
    private var lastReportError = ""
    private val connectionSnapshotLock = Any()
    private val unsettledConnectionSnapshots = linkedMapOf<RuntimeConnectionEventKey, RuntimeConnectionSnapshot>()
    private val eventBuffer =
        RuntimeEventCoalescingBuffer<RuntimeConnectionEventKey, RuntimeConnectionSnapshot>(
            maxPendingItems = MAX_PENDING_CONNECTION_EVENTS,
            maxDrainItems = MAX_EVENT_DRAIN_ITEMS,
            keyOf = RuntimeConnectionSnapshot::eventKey,
            isTerminal = RuntimeConnectionSnapshot::closed,
        )
    private val routeSnapshotLock = Any()
    private var pendingRouteSnapshotKey: RoutePlanSnapshotInstallKey? = null
    private var installedRouteSnapshotKey: RoutePlanSnapshotInstallKey? = null
    private var installedRouteSnapshotExpectation: AndroidRoutePlanSnapshotExpectation? = null
    private var disabledRouteSnapshotCleared = false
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
        get() = synchronized(lifecycleLock) {
            connectionState == ConnectionState.Connected
        }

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
            client.also { client = null } to connectionTicket
        }
        connectionReady.countDown()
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
        if (!active || routePlanSnapshotCore == null || routePlanSnapshotInstaller == null) {
            return false
        }
        if (!routePlanExecutionEnabled()) {
            return ensureRoutePlanSnapshotDisabled()
        }
        val refreshed = runtimeConfigData(force = true) ?: return false
        if (!refreshed.stateVersion.covers(expectedStateVersion)) return false
        return scheduleRoutePlanSnapshotInstall(refreshed)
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
        routePlanExpiry.close()
        eventBuffer.stop()
        val lease = synchronized(lifecycleLock) { telemetryLease }
        val result = lease?.let { telemetryOwner.stop(it, telemetryStopTimeoutMs) }
        synchronized(lifecycleLock) {
            if (telemetryLease == lease) telemetryLease = null
        }
        runtimeConfigCache.clear()
        return result
    }

    override fun connected() {
        val accepted = synchronized(lifecycleLock) {
            if (connectionState != ConnectionState.Starting) {
                false
            } else {
                connectionState = ConnectionState.Connected
                true
            }
        }
        connectionReady.countDown()
        if (accepted) {
            NetpilotLog.d(TAG, "connection monitor connected")
            runCatching {
                if (routePlanExecutionEnabled()) {
                    runtimeConfigData(force = true)?.let(::scheduleRoutePlanSnapshotInstall)
                } else {
                    ensureRoutePlanSnapshotDisabled()
                }
            }.onFailure { failure ->
                recordTelemetryFailure(
                    AndroidRuntimeMonitorTelemetryKind.Event,
                    "RoutePlanSnapshot startup scheduling failed: " +
                        (failure.message ?: failure.javaClass.simpleName),
                )
            }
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
        reportFailureCount.incrementAndGet()
        lastReportError = detail
        shutdownWorkers()
        flushUnsettledConnectionsOnShutdown()
        if (error == null) {
            logWarning("connection monitor disconnected: $detail")
        } else {
            logError("connection monitor failed", error)
        }
        onConnectionFailed(detail)
    }

    override fun writeConnectionSnapshots(snapshots: List<RuntimeConnectionSnapshot>) {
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
        eventCount.addAndGet(snapshots.size.toLong())
        rememberRoutePlanOutcome(snapshots)
        rememberConnectionSnapshots(snapshots)
        // Realtime connection visibility is a runtime invariant, not a logging
        // preference. Core separates this complete lifecycle from policy-gated
        // durable history and learning evidence.
        enqueueConnectionSnapshots(snapshots)
    }

    private fun enqueueConnectionSnapshots(snapshots: List<RuntimeConnectionSnapshot>) {
        when (eventBuffer.offer(snapshots)) {
            RuntimeEventBufferOffer.ScheduleDrain -> scheduleEventDrain()
            RuntimeEventBufferOffer.Coalesced,
            RuntimeEventBufferOffer.CompactedCapacity,
            RuntimeEventBufferOffer.Idle,
            RuntimeEventBufferOffer.Stopped,
            -> Unit
        }
    }

    private fun rememberRoutePlanOutcome(snapshots: List<RuntimeConnectionSnapshot>) {
        val newest = snapshots
            .asSequence()
            .filter { it.routePlanApplied && it.routePlanGeneration > 0L }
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
            observedUnixMs = maxOf(newest.closedAt, newest.createdAt, nowMs()).coerceAtLeast(1L),
        )
        while (true) {
            val current = lastRoutePlanOutcome.get()
            if (
                current != null &&
                (current.observedUnixMs > candidate.observedUnixMs ||
                    current.observedUnixMs == candidate.observedUnixMs &&
                    current.generation > candidate.generation)
            ) {
                return
            }
            if (lastRoutePlanOutcome.compareAndSet(current, candidate)) return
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
                    eventBuffer.drain(drainClaim) { batch ->
                        if (!isTelemetryClaimCurrent(claim)) {
                            false
                        } else {
                            processConnectionSnapshots(batch, claim)
                        }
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
    ): Boolean {
        if (!isTelemetryClaimCurrent(claim)) return false
        val observedAtMs = nowMs().coerceAtLeast(1L)
        val observations = snapshots.map { snapshot ->
            RuntimeConnectionEventMapper.lifecycleObservation(
                profileID = profileID,
                snapshot = snapshot,
                suspect = RuntimeConnectionEventMapper.isSuspect(snapshot),
                nowMs = observedAtMs,
            )
        }
        val reportedCoreStateVersion = reportRuntimeObservations(observations, claim)
            ?: return false
        settleReportedConnectionSnapshots(snapshots)
        if (!isTelemetryClaimCurrent(claim)) return false

        val closedSnapshots = snapshots.filter(RuntimeConnectionSnapshot::closed)
        if (closedSnapshots.isEmpty()) {
            return true
        }
        val initialRuntimeData = runtimeConfigDataCovering(reportedCoreStateVersion)
        if (initialRuntimeData == null) {
            recordTelemetryFailure(
                AndroidRuntimeMonitorTelemetryKind.Event,
                "runtime planning snapshot did not cover the reported Core state",
            )
            return true
        }
        var runtimeData: AndroidRuntimeSnapshot = requireNotNull(initialRuntimeData)
        if (!isTelemetryClaimCurrent(claim)) return false
        val pathPlans = mutableMapOf<String, RuntimePathPlanningResult>()
        val defaultPlan = planRuntimePathRefreshing(
            initial = runtimeData,
            host = "",
            minimum = reportedCoreStateVersion,
            claim = claim,
        ) ?: return false
        pathPlans[""] = defaultPlan
        runtimeData = defaultPlan.snapshot
        for (host in closedSnapshots.map(RuntimeConnectionSnapshot::host).distinct()) {
            if (host in pathPlans) continue
            val planned = planRuntimePathRefreshing(
                initial = runtimeData,
                host = host,
                minimum = reportedCoreStateVersion,
                claim = claim,
            ) ?: return false
            pathPlans[host] = planned
            runtimeData = planned.snapshot
        }
        if (!isTelemetryClaimCurrent(claim)) return false
        runCatching { scheduleRoutePlanSnapshotInstall(runtimeData, claim) }
            .onFailure { failure ->
                recordTelemetryFailure(
                    AndroidRuntimeMonitorTelemetryKind.Event,
                    "RoutePlanSnapshot scheduling failed: " +
                        (failure.message ?: failure.javaClass.simpleName),
                )
            }
        val pathLookups = mutableMapOf<AndroidCoreStateVersion, Map<String, AndroidRuntimePath>>()
        val samples = mutableListOf<MetricSample>()
        NetpilotLog.setLevel(defaultPlan.decision.probePolicy.logLevel)
        for (snapshot in closedSnapshots) {
            val suspect = RuntimeConnectionEventMapper.isSuspect(snapshot)
            val planned = requireNotNull(pathPlans[snapshot.host])
            val runtimePlan = planned.decision
            val pathLookup = pathLookups.getOrPut(planned.snapshot.stateVersion) {
                runtimeAvailablePathLookup(planned.snapshot)
            }
            val matchKey = runtimePlan.matchKey
            val contextID = runtimePlan.routePlan?.networkContextID.orEmpty()
            val policy = runtimePlan.probePolicy
            val constraintClass = runtimeFlowConstraintClass(snapshot, runtimePlan)
            val adaptiveEvidence = constraintClass != RuntimeFlowConstraintClass.Fixed
            var confirmedSuspect = false
            if (suspect && adaptiveEvidence && contextID.isNotBlank()) {
                confirmedSuspect = probeGate.shouldProbeSuspiciousHost(
                    snapshot.host,
                    policy,
                    matchKey,
                    contextID,
                )
                if (confirmedSuspect) {
                    reactiveProbeTask(snapshot, runtimePlan)?.let(::probeHostSoon)
                }
            } else if (
                adaptiveEvidence && snapshot.closed &&
                snapshot.host.isNotBlank() && contextID.isNotBlank()
            ) {
                probeGate.clearSuspect(matchKey, contextID)
            }
            val sampleMapping = if (adaptiveEvidence) {
                RuntimeConnectionEventMapper.metricSamples(
                    profileID = profileID,
                    snapshot = snapshot,
                    pathLookup = pathLookup,
                    matchKey = matchKey,
                    confirmedSuspect = confirmedSuspect,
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
                    runtimePlan.routePlan?.let { routePlan ->
                        setNetworkContextId(routePlan.networkContextID)
                        setRoutePlanGeneration(routePlan.generation)
                        setAttemptSource(FlowAttemptSource.FLOW_ATTEMPT_SOURCE_PASSIVE)
                    }
                }.build()
            }
        }
        if (samples.isNotEmpty()) {
            reportMetricSamples(samples, "runtime connection metrics", claim)
        }
        return isTelemetryClaimCurrent(claim)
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
                    reportFailureCount.incrementAndGet()
                    lastReportError = error.message ?: error.javaClass.simpleName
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
     * Metric evidence no longer rewrites Mihomo YAML. Refresh the canonical snapshot at the
     * exact Core generation returned by OP117 so the next connection can consume the new health
     * ranking without a VPN restart or configuration reload.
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
        if (refreshed == null || refreshed.stateVersion != receipt.commitEvidence.stateVersion) {
            logWarning("RoutePlanSnapshot metric refresh returned a stale Core generation")
            return
        }
        if (!isTelemetryClaimCurrent(claim)) return
        runCatching { scheduleRoutePlanSnapshotInstall(refreshed, claim) }
            .onFailure { failure ->
                logWarning(
                    "RoutePlanSnapshot metric scheduling failed: " +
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
                    reportFailureCount.incrementAndGet()
                    lastReportError = error.message ?: error.javaClass.simpleName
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

    private fun rememberConnectionSnapshots(snapshots: List<RuntimeConnectionSnapshot>) {
        synchronized(connectionSnapshotLock) {
            snapshots.forEach { snapshot ->
                val key = snapshot.eventKey()
                // Reinsert so bounded eviction follows the newest connection activity.
                unsettledConnectionSnapshots.remove(key)
                unsettledConnectionSnapshots[key] = snapshot
            }
            while (unsettledConnectionSnapshots.size > MAX_TRACKED_CONNECTIONS) {
                val eldest = unsettledConnectionSnapshots.keys.firstOrNull() ?: break
                unsettledConnectionSnapshots.remove(eldest)
                skippedEventCount.incrementAndGet()
            }
        }
    }

    private fun settleReportedConnectionSnapshots(snapshots: List<RuntimeConnectionSnapshot>) {
        synchronized(connectionSnapshotLock) {
            snapshots.filter(RuntimeConnectionSnapshot::closed).forEach { snapshot ->
                val key = snapshot.eventKey()
                if (unsettledConnectionSnapshots[key]?.closed == true) {
                    unsettledConnectionSnapshots.remove(key)
                }
            }
        }
    }

    /**
     * Stop/replacement must not leave process-local Core observations active until their 120-second
     * TTL. Once both monitor owners are fenced, synchronously publish terminal states for every
     * lifecycle that might have reached Core. IDs are stable, so bounded retries are idempotent.
     */
    private fun flushUnsettledConnectionsOnShutdown() {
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
                receipt = runCatching {
                    runtimeEvidencePort.reportRuntimeObservations(
                        connectionEvidenceProvenance(),
                        observations,
                    )
                }.getOrElse { error ->
                    reportFailureCount.incrementAndGet()
                    lastReportError = error.message ?: error.javaClass.simpleName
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

    private fun scheduleRoutePlanSnapshotInstall(
        snapshot: AndroidRuntimeSnapshot,
        currentClaim: AndroidRuntimeMonitorTelemetryClaim? = null,
    ): Boolean {
        if (!routePlanExecutionEnabled()) {
            if (!active || currentClaim != null && !isTelemetryClaimCurrent(currentClaim)) {
                return false
            }
            return ensureRoutePlanSnapshotDisabled()
        }
        val core = routePlanSnapshotCore ?: return false
        val installer = routePlanSnapshotInstaller ?: return false
        val plannedNetwork = routePlanNetworkContextProvider()
        val key = RoutePlanSnapshotInstallKey.from(snapshot, plannedNetwork)
        val priorExpectation = synchronized(routeSnapshotLock) {
            installedRouteSnapshotExpectation.takeIf { installedRouteSnapshotKey == key }
        }
        if (priorExpectation != null) {
            val stillInstalled = runCatching {
                val status = installer.status()
                status.matches(priorExpectation) && status.validUntilUnixMS > nowMs()
            }
                .getOrDefault(false)
            if (stillInstalled) return true
            synchronized(routeSnapshotLock) {
                if (installedRouteSnapshotKey == key) {
                    installedRouteSnapshotKey = null
                    installedRouteSnapshotExpectation = null
                }
            }
        }
        val admitted = synchronized(routeSnapshotLock) {
            when {
                installedRouteSnapshotKey == key -> false
                pendingRouteSnapshotKey != null -> false
                else -> {
                    pendingRouteSnapshotKey = key
                    true
                }
            }
        }
        if (!admitted) return false
        if (currentClaim != null) {
            if (!isTelemetryClaimCurrent(currentClaim)) {
                clearPendingRouteSnapshot(key)
                return false
            }
            return performRoutePlanSnapshotInstall(
                snapshot = snapshot,
                plannedNetwork = plannedNetwork,
                key = key,
                claim = currentClaim,
                core = core,
                installer = installer,
            )
        }
        val lease = currentTelemetryLease() ?: run {
            clearPendingRouteSnapshot(key)
            return false
        }
        return when (
            val admission = telemetryOwner.admit(
                lease = lease,
                kind = AndroidRuntimeMonitorTelemetryKind.Event,
                coalesceKey = ROUTE_SNAPSHOT_INSTALL_COALESCE_KEY,
                onTerminal = { terminal ->
                    clearPendingRouteSnapshot(key)
                    handleTelemetryTerminal(terminal)
                },
                action = { claim ->
                    performRoutePlanSnapshotInstall(
                        snapshot = snapshot,
                        plannedNetwork = plannedNetwork,
                        key = key,
                        claim = claim,
                        core = core,
                        installer = installer,
                    )
                },
            )
        ) {
            is AndroidRuntimeMonitorTelemetryAdmission.Accepted -> true
            is AndroidRuntimeMonitorTelemetryAdmission.Coalesced -> {
                clearPendingRouteSnapshot(key)
                false
            }
            is AndroidRuntimeMonitorTelemetryAdmission.Rejected -> {
                clearPendingRouteSnapshot(key)
                recordTelemetryFailure(
                    kind = AndroidRuntimeMonitorTelemetryKind.Event,
                    detail = "RoutePlanSnapshot install admission rejected: ${admission.detail}",
                )
                false
            }
        }
    }

    private fun performRoutePlanSnapshotInstall(
        snapshot: AndroidRuntimeSnapshot,
        plannedNetwork: AndroidRoutingNetworkContext?,
        key: RoutePlanSnapshotInstallKey,
        claim: AndroidRuntimeMonitorTelemetryClaim,
        core: AndroidRuntimeRoutePlanSnapshotPort,
        installer: AndroidMihomoRoutePlanSnapshotInstaller,
    ): Boolean {
        var installed = false
        try {
            if (!isTelemetryClaimCurrent(claim)) return false
            val built = core.build(snapshot)
            if (
                built.sourceStateVersion != snapshot.stateVersion ||
                built.planningNetworkContext != plannedNetwork ||
                !isTelemetryClaimCurrent(claim)
            ) {
                return false
            }
            installer.install(built.canonicalPayload, built.expectation)
            val installedStatus = installer.status()
            require(installedStatus.matches(built.expectation) && installedStatus.validUntilUnixMS > nowMs()) {
                "RoutePlanSnapshot expired or changed before publication"
            }
            if (!isTelemetryClaimCurrent(claim)) return false
            synchronized(routeSnapshotLock) {
                if (pendingRouteSnapshotKey == key) {
                    installedRouteSnapshotKey = key
                    installedRouteSnapshotExpectation = built.expectation
                    pendingRouteSnapshotKey = null
                    installed = true
                }
            }
            if (installed) {
                routePlanRefreshState.set(AndroidRoutePlanRefreshState.Ready)
                routePlanExpiry.arm(built.expectation, installedStatus.validUntilUnixMS)
            }
        } catch (error: Throwable) {
            routePlanRefreshState.set(error.toRoutePlanRefreshState())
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
                handleTelemetryTerminal(terminal)
                if (active) routePlanExpiry.retry(wake)
            },
            action = { claim ->
                if (!isTelemetryClaimCurrent(claim) || !routePlanExpiry.isCurrent(wake)) {
                    false
                } else {
                    try {
                        val snapshot = runtimeConfigData(force = true)
                        snapshot != null && scheduleRoutePlanSnapshotInstall(snapshot, claim)
                    } catch (error: Throwable) {
                        routePlanRefreshState.set(error.toRoutePlanRefreshState())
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
     * The exact artifact owner is the data-plane authority for NetPilot routing. When its
     * smart-routing bit is off, observations may still be retained for diagnostics, but no
     * RoutePlan may replace the outbound selected by the loaded YAML.
     */
    private fun routePlanExecutionEnabled(): Boolean =
        artifactOwner?.artifact?.smartRouting == true

    private fun ensureRoutePlanSnapshotDisabled(): Boolean {
        routePlanExpiry.cancel()
        val installer = routePlanSnapshotInstaller ?: return false
        synchronized(routeSnapshotLock) {
            if (disabledRouteSnapshotCleared) return true
            installer.clear()
            check(!installer.status().installed) {
                "disabled smart routing retained an installed RoutePlanSnapshot"
            }
            pendingRouteSnapshotKey = null
            installedRouteSnapshotKey = null
            installedRouteSnapshotExpectation = null
            disabledRouteSnapshotCleared = true
        }
        lastRoutePlanOutcome.set(null)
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
            MetricSample.newBuilder()
                .setId(stableEvidenceID("metric-probe", runID, task.host, path.type, path.name))
                .setProfileId(profileID)
                .setMatchKind(task.matchKey.kind)
                .setMatchValue(task.matchKey.value)
                .setPath(path.toProto())
                .setSuccess(result.success)
                .setLatencyMs(result.latencyMS.coerceAtLeast(0L))
                .setFailureReason(result.failure?.wireValue.orEmpty())
                .setRecordedUnixSeconds(recordedAt)
                .setNetworkContextId(task.routePlan.networkContextID)
                .setRoutePlanGeneration(task.routePlan.generation)
                .setAttemptSource(FlowAttemptSource.FLOW_ATTEMPT_SOURCE_REACTIVE_PROBE)
                .build()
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
                terminal.cause?.let { logError("runtime telemetry action failed", it) }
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
        reportFailureCount.incrementAndGet()
        lastReportError = "${kind.wireValue}: $normalized"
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
        val routePlan = routePlanSnapshotInstaller?.let { installer ->
            runCatching(installer::status).getOrNull()
        }
        val outcome = lastRoutePlanOutcome.get().takeIf { value ->
            routePlan?.installed == true && value?.generation == routePlan.generation
        }
        return AndroidRuntimeMonitorSnapshot(
            connectionState = synchronized(lifecycleLock) { connectionState.toSnapshotState() },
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
            reportFailures = reportFailureCount.get(),
            lastError = lastReportError,
            pendingEventBatches = eventBuffer.pendingCount(),
            droppedEventBatches = eventBuffer.droppedCount(),
            adaptiveRoutePlan = routePlan,
            adaptiveRoutePlanOutcome = outcome,
            adaptiveRoutePlanRefreshState = routePlanRefreshState.get(),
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
     * OP117 may advance durable Core state when a closed suspect observation is retained. Planning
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
        host: String,
        minimum: AndroidCoreStateVersion,
        claim: AndroidRuntimeMonitorTelemetryClaim,
    ): RuntimePathPlanningResult? {
        var snapshot = initial
        repeat(MAX_RUNTIME_PLAN_REFRESH_ATTEMPTS) { attempt ->
            if (!isTelemetryClaimCurrent(claim)) return null
            try {
                return RuntimePathPlanningResult(
                    snapshot = snapshot,
                    decision = runtimePathPlanner.plan(snapshot, host),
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
        val decision: RuntimePathPlanDecision,
    )

    private data class RoutePlanSnapshotInstallKey(
        val profileID: String,
        val stateVersion: AndroidCoreStateVersion,
        val androidNetworkGeneration: Long,
        val networkRevision: Long,
        val dnsEpoch: Long,
        val routeEpoch: Long,
    ) {
        companion object {
            fun from(
                snapshot: AndroidRuntimeSnapshot,
                network: AndroidRoutingNetworkContext?,
            ) = RoutePlanSnapshotInstallKey(
                profileID = snapshot.profileID,
                stateVersion = snapshot.stateVersion,
                androidNetworkGeneration = network?.androidNetworkGeneration ?: 0L,
                networkRevision = network?.revision ?: 0L,
                dnsEpoch = network?.dnsEpoch ?: 0L,
                routeEpoch = network?.routeEpoch ?: 0L,
            )
        }
    }

    private companion object {
        val ROUTE_PLAN_DEADLINES by lazy {
            AndroidRuntimeMonitorTelemetryBoundedDeadlinePort("NetpilotRoutePlanExpiry", capacity = 2)
        }
        const val TAG = "NetpilotRuntime"
        const val CONNECTION_STOP_TIMEOUT_MS = 5_000L
        const val TELEMETRY_STOP_TIMEOUT_MS = 5_000L
        const val MAX_EVIDENCE_BATCH_SIZE = 128
        const val MAX_EVENT_DRAIN_ITEMS = 16
        const val MAX_PENDING_CONNECTION_EVENTS = 256
        const val MAX_TRACKED_CONNECTIONS = 512
        const val SHUTDOWN_REPORT_ATTEMPTS = 2
        const val EVENT_DRAIN_COALESCE_KEY = "connection-events"
        const val ROUTE_SNAPSHOT_INSTALL_COALESCE_KEY = "route-plan-snapshot-install"
        const val MAX_RUNTIME_PLAN_REFRESH_ATTEMPTS = 3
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
): RuntimeFlowConstraintClass {
    if (decision.routePlan == null) return RuntimeFlowConstraintClass.Fixed
    if (!ROUTE_RULE_FINGERPRINT.matches(snapshot.routeRuleFingerprint)) {
        return RuntimeFlowConstraintClass.Fixed
    }
    val routePlan = requireNotNull(decision.routePlan)
    if (snapshot.routePlanGeneration > 0L) {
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

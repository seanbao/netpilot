package app.netpilot.android

import app.netpilot.contract.v1.MetricSample
import app.netpilot.contract.v1.RuntimeObservation
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong

private const val RELIABILITY_PROFILE = "profile-reliable"

class RuntimeConnectionMonitorReliabilityTest {
    @Test
    fun `a rejected telemetry attachment never arms unusable evidence wakes`() {
        val owner = object : AndroidRuntimeMonitorTelemetryOwnerPort by ImmediateRuntimeMonitorTelemetryOwner(RELIABILITY_PROFILE) {
            override fun attach(subject: AndroidRuntimeMonitorTelemetrySubject,
                acceptLease: (AndroidRuntimeMonitorTelemetryLease) -> Boolean
            ) = AndroidRuntimeMonitorTelemetryAttachResult.Rejected("owner is occupied", false)
        }
        val deadlines = TestRoutePlanSnapshotDeadlines()
        val monitor = monitor(RecordingRuntimeEvidencePort(), owner,
            targetEvidenceCore = AndroidProductionRuntimeCorePorts, routePlanDeadlines = deadlines)
        try {
            monitor.start()
            monitor.connected()
            assertTrue(monitor.active)
            assertEquals(0, deadlines.pendingCount)
        } finally { monitor.stop() }
    }

    @Test
    fun `failed observation report remains pending until an empty poll retry succeeds`() {
        val evidence = RecordingRuntimeEvidencePort(failingCalls = setOf(1))
        val telemetry = ImmediateRuntimeMonitorTelemetryOwner(RELIABILITY_PROFILE)
        val monitor = monitor(evidence, telemetry)
        monitor.start()
        monitor.connected()

        monitor.writeConnectionSnapshots(listOf(snapshot(state = "new", upload = 1L)))

        assertEquals(1L, monitor.statusSnapshot().pendingEventBatches)
        assertTrue(monitor.hasPendingConnectionRetry())
        assertEquals(1L, monitor.statusSnapshot().reportFailures)
        assertEquals("connection_observation_report_failed", monitor.statusSnapshot().lastError)
        assertEquals(0L, monitor.statusSnapshot().observationsReported)

        monitor.writeConnectionSnapshots(emptyList())

        assertEquals(0L, monitor.statusSnapshot().pendingEventBatches)
        assertEquals(false, monitor.hasPendingConnectionRetry())
        assertEquals(1L, monitor.statusSnapshot().observationsReported)
        assertEquals(listOf("new", "new"), evidence.attempts.map { it.single().state })
        monitor.stop()
    }

    @Test
    fun `idle wake skips empty evidence but drains pending facts and sweeps on schedule`() {
        val reads = AtomicInteger(0)
        val pendingNative = AtomicBoolean(false)
        val epoch = "f".repeat(32)
        val native = object : AndroidNativeRouteAttemptPort {
            override fun hasPending(): Boolean = pendingNative.get()
            override fun read(limit: Int): String {
                assertEquals(128, limit)
                reads.incrementAndGet()
                pendingNative.set(false)
                return """{"buffer_epoch":"$epoch","batch_token":"","first_sequence":0,"last_sequence":0,
                  "entries":[],"status":{"buffer_epoch":"$epoch","capacity":512,"max_batch_bytes":262144,
                  "retained":0,"acknowledged_through":0,"last_sequence":0,"offered":0,"pending_batch":false,
                  "evidence_kind":"adapter_transport_facts_only","dropped":{"capacity":0,"contended":0,
                  "invalid":0,"sequence_exhausted":0}}}"""
            }
            override fun acknowledge(encoded: String): String = error("empty batch must not acknowledge")
            override fun status(): String = error("empty batch must not read live status")
        }
        val core = object : AndroidRuntimeTargetEvidencePort {
            override fun prepareTargetEvidence(
                provenance: AndroidRuntimeEvidenceProvenance,
                network: AndroidRoutingNetworkContext,
                events: List<app.netpilot.contract.v1.RuntimeTargetEvent>,
                batchID: String,
            ): AndroidPreparedHostInternalCoreCall<AndroidRuntimeTargetEvidenceReceipt> =
                error("empty native batch must not call Core")
        }
        val deadlines = TestRoutePlanSnapshotDeadlines()
        val monitor = monitor(
            evidence = RecordingRuntimeEvidencePort(),
            telemetry = ImmediateRuntimeMonitorTelemetryOwner(RELIABILITY_PROFILE),
            targetEvidenceCore = core,
            nativeRouteAttempts = native,
            routePlanNetworkContextProvider = {
                AndroidRoutingNetworkContext(
                    androidNetworkGeneration = 1L,
                    revision = 1L,
                    transport = AndroidRoutingNetworkTransport.WIFI,
                    metered = false,
                    ipv4Available = true,
                    ipv6Available = false,
                    dnsEpoch = 1L,
                    routeEpoch = 1L,
                )
            },
            routePlanDeadlines = deadlines,
        )
        monitor.start()
        monitor.connected()

        monitor.writeConnectionSnapshots(emptyList())

        assertEquals(0, reads.get())
        repeat(4) {
            val wake = deadlines.latest
            assertEquals(2_000L, wake.delayMs)
            wake.action()
            assertEquals(0, reads.get())
        }
        deadlines.latest.action()
        assertEquals(1, reads.get())
        deadlines.latest.action()
        assertEquals(1, reads.get())
        // Failed dials can publish native evidence without any connection row.
        pendingNative.set(true)
        deadlines.latest.action()
        assertEquals(2, reads.get())
        deadlines.latest.action()
        assertEquals(2, reads.get())
        monitor.writeConnectionSnapshots(listOf(snapshot(state = "new", upload = 1L)))
        assertEquals(3, reads.get())
        // Each tick still checks the native signal. Unchanged rings need no
        // telemetry task, decoder or capture revalidation for byte progress.
        repeat(60) { tick ->
            monitor.writeConnectionSnapshots(listOf(snapshot("active", 1L, tick + 1L)))
        }
        assertEquals(3, reads.get())
        pendingNative.set(true)
        monitor.writeConnectionSnapshots(listOf(snapshot("active", 1L, 62L)))
        assertEquals(4, reads.get())
        assertEquals(1, deadlines.pendingCount)
        monitor.stop()
        assertEquals(0, deadlines.pendingCount)
    }

    @Test
    fun `stop synchronously publishes a closed lifecycle for every possibly visible active event`() {
        var now = 2_000L
        val evidence = RecordingRuntimeEvidencePort()
        val telemetry = ImmediateRuntimeMonitorTelemetryOwner(RELIABILITY_PROFILE)
        val monitor = monitor(evidence, telemetry, nowMs = { now })
        monitor.start()
        monitor.connected()
        monitor.writeConnectionSnapshots(
            listOf(snapshot(state = "new", upload = 3L, download = 0L)),
        )

        now = 3_000L
        monitor.stop()

        assertEquals(listOf("new", "closed"), evidence.attempts.map { it.single().state })
        val active = evidence.attempts.first().single()
        val closed = evidence.attempts.last().single()
        assertEquals(active.id, closed.id)
        assertEquals(3L, closed.uploadBytes)
        assertEquals(0L, closed.downloadBytes)
        assertEquals(3L, closed.closedUnixSeconds)
        assertEquals(false, closed.suspect)
        assertEquals("", closed.reason)
        assertEquals(0L, monitor.statusSnapshot().pendingEventBatches)
    }

    @Test
    fun `shutdown close has a bounded idempotent retry after transient Core failure`() {
        val evidence = RecordingRuntimeEvidencePort(failingCalls = setOf(2))
        val telemetry = ImmediateRuntimeMonitorTelemetryOwner(RELIABILITY_PROFILE)
        val monitor = monitor(evidence, telemetry, nowMs = { 4_000L })
        monitor.start()
        monitor.connected()
        monitor.writeConnectionSnapshots(listOf(snapshot(state = "new")))

        monitor.stop()

        assertEquals(listOf("new", "closed", "closed"), evidence.attempts.map { it.single().state })
        assertEquals(evidence.attempts[1].single().id, evidence.attempts[2].single().id)
        assertEquals(1L, monitor.statusSnapshot().reportFailures)
        assertEquals("shutdown observation report failed", monitor.statusSnapshot().lastError)
        assertEquals(2L, monitor.statusSnapshot().observationsReported)
    }

    @Test
    fun `a blocked final Core report cannot hold the VPN stop caller`() {
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val stopped = CountDownLatch(1)
        val evidence = RecordingRuntimeEvidencePort(beforeReport = { observations ->
            if (observations.single().state == "closed") {
                entered.countDown()
                // A JNI call can keep running after the Java worker is interrupted.
                while (release.count != 0L) {
                    try { release.await() } catch (_: InterruptedException) { }
                }
            }
        })
        val monitor = monitor(evidence, ImmediateRuntimeMonitorTelemetryOwner(RELIABILITY_PROFILE))
        monitor.start()
        monitor.connected()
        monitor.writeConnectionSnapshots(listOf(snapshot(state = "new")))
        val thread = Thread {
            monitor.stop()
            stopped.countDown()
        }
        try {
            thread.start()
            assertTrue(entered.await(2, TimeUnit.SECONDS))
            assertTrue("VPN stop waited for Core telemetry", stopped.await(2, TimeUnit.SECONDS))
            assertEquals(1L, monitor.statusSnapshot().reportFailures)
        } finally {
            release.countDown()
            thread.join(2_000)
        }
    }

    @Test
    fun `hidden progress combines one tick without delaying first replies trials or final bytes`() {
        var visible = false
        val evidence = RecordingRuntimeEvidencePort()
        val monitor = monitor(evidence, ImmediateRuntimeMonitorTelemetryOwner(RELIABILITY_PROFILE),
            liveViewVisible = { visible })
        monitor.start()
        monitor.connected()
        fun emit(download: Long, trial: Boolean = false) {
            val row = snapshot("active", 1L, download)
            monitor.writeConnectionSnapshots(listOf(if (trial) row.copy(routeTransferTrialIdentitySHA256 = "trial") else row))
        }
        monitor.writeConnectionSnapshots(listOf(snapshot("new", 1L)))
        emit(0L) // single direction and stall checks
        emit(1L) // first reply
        assertEquals(3, evidence.attempts.size)
        for (i in 2L..61L) emit(i)
        assertEquals(33, evidence.attempts.size)
        assertEquals(61L, evidence.attempts.last().single().downloadBytes)
        emit(62L)
        assertTrue(monitor.hasPendingConnectionRetry())
        monitor.writeConnectionSnapshots(emptyList())
        assertEquals(62L, evidence.attempts.last().single().downloadBytes)
        emit(63L, trial = true)
        assertEquals(63L, evidence.attempts.last().single().downloadBytes)
        visible = true
        for (i in 64L..123L) emit(i)
        assertEquals(95, evidence.attempts.size)
        visible = false
        emit(124L)
        monitor.stop()
        assertEquals(96, evidence.attempts.size)
        assertEquals("closed", evidence.attempts.last().single().state)
        assertEquals(124L, evidence.attempts.last().single().downloadBytes)
    }

    @Test
    fun `progress cannot defer a failed receipt or merge a different route`() {
        val evidence = RecordingRuntimeEvidencePort(failingCalls = setOf(1))
        val monitor = monitor(evidence, ImmediateRuntimeMonitorTelemetryOwner(RELIABILITY_PROFILE),
            liveViewVisible = { false })
        monitor.start()
        monitor.connected()
        val first = snapshot("active", 2L, 1L)
        monitor.writeConnectionSnapshots(listOf(first))
        monitor.writeConnectionSnapshots(listOf(first.copy(download = 2)))
        assertEquals(2, evidence.attempts.size)
        assertEquals(1L, monitor.statusSnapshot().observationsReported)
        assertTrue(!monitor.hasPendingConnectionRetry())
        for (unsafe in listOf(
            first.copy(download = 3, outbound = "other"),
            first.copy(download = 3, routePlanGeneration = 2L),
            first.copy(download = 3, transferWindowIssue = "invalid"),
            first.copy(download = 3, closed = true),
            first.copy(download = 3, stallFallbackRecorded = true),
        )) assertTrue(!unsafe.canCoalesceProgress(first))
        monitor.stop()
    }

    @Test
    fun `one-way datagrams require no host measurement but all 128 closures reach Core`() {
        val evidence = RecordingRuntimeEvidencePort()
        val plans = AtomicInteger()
        val monitor = monitor(
            evidence, ImmediateRuntimeMonitorTelemetryOwner(RELIABILITY_PROFILE),
            liveViewVisible = { false },
            snapshotProvider = AndroidRuntimeSnapshotProvider {
                AndroidRuntimeSnapshot(
                    RELIABILITY_PROFILE, testCoreStateVersion(128L),
                    AndroidRuntimePolicySnapshot(true, emptyList(), "balanced", "error", 60L, 2L, 5000L, "auto", 0L),
                    emptyList(), emptyList(), emptyList(),
                )
            },
            planner = AndroidRuntimePathPlanningPort { _, _ ->
                plans.incrementAndGet()
                error("one-way UDP has no host-dependent post-close work")
            },
        )
        monitor.start()
        monitor.connected()
        val closed = snapshot("closed", 164L).copy(network = "udp", closed = true, closedAt = 2_000L)
        assertTrue(closed.isPassiveUdpUpload())
        for (unsafe in listOf(
            closed.copy(network = "tcp"),
            closed.copy(download = 1L),
            closed.copy(routePlanFailedAdapters = listOf("failed")),
            closed.copy(stallFallbackRecorded = true),
            closed.copy(routeSelectionBasis = "exploration"),
            closed.copy(routeChangeReason = "fallback"),
            closed.copy(routeTransferTrialIdentitySHA256 = "active"),
        )) assertTrue(!unsafe.isPassiveUdpUpload())
        monitor.writeConnectionSnapshots((0..127).map { closed.copy(id = "udp-$it") })
        assertEquals(8, evidence.attempts.size)
        assertEquals(0, plans.get())
        assertEquals(0L, monitor.statusSnapshot().reportFailures)
        assertTrue(evidence.attempts.all { it.size == 16 })
        val rows = evidence.attempts.flatten()
        assertEquals(128, rows.map { it.id }.distinct().size)
        assertTrue(rows.all { it.state == "closed" && it.network == "udp" && !it.suspect && it.uploadBytes == 164L })
        monitor.writeConnectionSnapshots(emptyList())
        monitor.stop()
        assertEquals(8, evidence.attempts.size)
    }

    private fun monitor(
        evidence: AndroidRuntimeEvidencePort,
        telemetry: AndroidRuntimeMonitorTelemetryOwnerPort,
        nowMs: () -> Long = { 2_000L },
        targetEvidenceCore: AndroidRuntimeTargetEvidencePort? = null,
        nativeRouteAttempts: AndroidNativeRouteAttemptPort = AndroidNativeRouteAttempts,
        routePlanNetworkContextProvider: () -> AndroidRoutingNetworkContext? = { null },
        routePlanDeadlines: AndroidRuntimeMonitorTelemetryDeadlinePort = TestRoutePlanSnapshotDeadlines(),
        liveViewVisible: () -> Boolean = { true },
        snapshotProvider: AndroidRuntimeSnapshotProvider = AndroidRuntimeSnapshotProvider { error("runtime snapshot is not used") },
        planner: AndroidRuntimePathPlanningPort = AndroidProductionRuntimeCorePorts,
    ): RuntimeConnectionMonitor {
        val owner = exactRuntimeTestOwner()
        return RuntimeConnectionMonitor(
            profileID = RELIABILITY_PROFILE,
            sessionRef = owner.sessionCursor.ref,
            artifactOwner = owner,
            runtimeEvidencePort = evidence,
            commandClientFactory = RuntimeCommandClientFactory { error("connection client is not used") },
            connectionOwner = NoopRuntimeMonitorConnectionOwner,
            telemetryOwner = telemetry,
            runtimeSnapshotProvider = snapshotProvider,
            runtimePathPlanner = planner,
            targetEvidenceCore = targetEvidenceCore,
            nativeRouteAttempts = nativeRouteAttempts,
            routePlanNetworkContextProvider = routePlanNetworkContextProvider,
            routePlanDeadlines = routePlanDeadlines,
            liveViewVisible = liveViewVisible,
            nowMs = nowMs,
            logWarning = {},
            logError = { _, _ -> },
        )
    }

    private fun snapshot(
        state: String,
        upload: Long = 0L,
        download: Long = 0L,
    ) = RuntimeConnectionSnapshot(
        id = "connection-reliable",
        state = state,
        closed = false,
        host = "example.com",
        destination = "203.0.113.8:443",
        rule = "DOMAIN,example.com",
        outbound = "DIRECT",
        outboundType = "direct",
        chain = listOf("DIRECT"),
        upload = upload,
        download = download,
        createdAt = 1_000L,
        closedAt = 0L,
    )

}

private class RecordingRuntimeEvidencePort(
    private val failingCalls: Set<Int> = emptySet(),
    private val beforeReport: (List<RuntimeObservation>) -> Unit = {},
) : AndroidRuntimeEvidencePort {
    private var callCount = 0
    val attempts = mutableListOf<List<RuntimeObservation>>()

    override fun reportMetricSamples(
        profileID: String,
        samples: List<MetricSample>,
    ): AndroidMetricSampleReportReceipt = error("metric samples are not used")

    override fun reportRuntimeObservations(
        profileID: String,
        observations: List<RuntimeObservation>,
    ): AndroidRuntimeObservationReportReceipt {
        assertEquals(RELIABILITY_PROFILE, profileID)
        beforeReport(observations)
        callCount += 1
        attempts += observations
        if (callCount in failingCalls) error("injected Core failure $callCount")
        return AndroidRuntimeObservationReportReceipt(
            batchID = "batch-$callCount",
            counts = AndroidRuntimeEvidenceCounts(
                accepted = observations.size,
                ignored = 0,
                duplicate = 0,
            ),
            stateVersion = testCoreStateVersion(callCount.toLong()),
        )
    }
}

private object NoopRuntimeMonitorConnectionOwner : AndroidRuntimeMonitorConnectionOwnerPort {
    override fun launch(
        acceptTicket: (AndroidRuntimeMonitorConnectionTicket) -> Boolean,
        task: () -> Unit,
    ): AndroidRuntimeMonitorConnectionAdmission {
        val ticket = AndroidRuntimeMonitorConnectionTicket(1L)
        check(acceptTicket(ticket))
        return AndroidRuntimeMonitorConnectionAdmission.Admitted(ticket)
    }

    override fun stop(
        ticket: AndroidRuntimeMonitorConnectionTicket,
        timeoutMs: Long,
    ) = AndroidRuntimeMonitorConnectionStopResult(
        AndroidRuntimeMonitorConnectionStopKind.Stopped,
        "test connection owner stopped",
    )

    override fun snapshot() = AndroidRuntimeMonitorConnectionOwnerSnapshot(
        activeGeneration = null,
        taskCompleted = true,
        processPoisoned = false,
        poisonDetail = null,
    )
}

private class ImmediateRuntimeMonitorTelemetryOwner(profileID: String) :
    AndroidRuntimeMonitorTelemetryOwnerPort {
    private val claimIDs = AtomicLong(0L)
    private var lease: AndroidRuntimeMonitorTelemetryLease? = null
    private val subject = AndroidRuntimeMonitorTelemetrySubject(
        profileID,
        exactRuntimeTestOwner().sessionCursor.ref,
    )

    override fun attach(
        subject: AndroidRuntimeMonitorTelemetrySubject,
        acceptLease: (AndroidRuntimeMonitorTelemetryLease) -> Boolean,
    ): AndroidRuntimeMonitorTelemetryAttachResult {
        assertEquals(this.subject, subject)
        val attached = AndroidRuntimeMonitorTelemetryLease(1L, subject)
        check(acceptLease(attached))
        lease = attached
        return AndroidRuntimeMonitorTelemetryAttachResult.Attached(attached)
    }

    override fun admit(
        lease: AndroidRuntimeMonitorTelemetryLease,
        kind: AndroidRuntimeMonitorTelemetryKind,
        coalesceKey: String,
        onTerminal: (AndroidRuntimeMonitorTelemetryTerminal) -> Unit,
        action: (AndroidRuntimeMonitorTelemetryClaim) -> Unit,
    ): AndroidRuntimeMonitorTelemetryAdmission {
        check(this.lease == lease)
        val claim = AndroidRuntimeMonitorTelemetryClaim(
            lease = lease,
            claimID = claimIDs.incrementAndGet(),
            kind = kind,
            coalesceKey = coalesceKey,
        )
        val failure = runCatching { action(claim) }.exceptionOrNull()
        onTerminal(
            AndroidRuntimeMonitorTelemetryTerminal(
                claim = claim,
                phase = AndroidRuntimeMonitorTelemetryTaskPhase.Running,
                kind = if (failure == null) {
                    AndroidRuntimeMonitorTelemetryTerminalKind.Succeeded
                } else {
                    AndroidRuntimeMonitorTelemetryTerminalKind.ActionFailed
                },
                admittedElapsedMs = 1L,
                terminalElapsedMs = 2L,
                detail = failure?.message ?: "test action succeeded",
                cause = failure,
            ),
        )
        return AndroidRuntimeMonitorTelemetryAdmission.Accepted(claim)
    }

    override fun isCurrent(claim: AndroidRuntimeMonitorTelemetryClaim): Boolean =
        lease == claim.lease

    override fun stop(
        lease: AndroidRuntimeMonitorTelemetryLease,
        timeoutMs: Long,
    ): AndroidRuntimeMonitorTelemetryStopResult {
        check(this.lease == lease)
        this.lease = null
        return AndroidRuntimeMonitorTelemetryStopResult(
            AndroidRuntimeMonitorTelemetryStopKind.Settled,
            "test telemetry owner settled",
        )
    }

    override fun snapshot() = AndroidRuntimeMonitorTelemetryOwnerSnapshot(
        currentLease = lease,
        activeTasks = emptyList(),
        processPoisoned = false,
        poisonDetail = null,
        acceptedCount = claimIDs.get(),
        coalescedCount = 0L,
        rejectedCount = 0L,
        startTimeoutCount = 0L,
        runningTimeoutCount = 0L,
        lateCompletionCount = 0L,
        laneRotationCount = 0L,
        laneExhaustionCount = 0L,
    )
}

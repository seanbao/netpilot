package app.netpilot.android

import app.netpilot.contract.v1.MetricSample
import app.netpilot.contract.v1.RuntimeObservation
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.concurrent.atomic.AtomicLong

private const val RELIABILITY_PROFILE = "profile-reliable"

class RuntimeConnectionMonitorReliabilityTest {
    @Test
    fun `failed observation report remains pending until an empty poll retry succeeds`() {
        val evidence = RecordingRuntimeEvidencePort(failingCalls = setOf(1))
        val telemetry = ImmediateRuntimeMonitorTelemetryOwner(RELIABILITY_PROFILE)
        val monitor = monitor(evidence, telemetry)
        monitor.start()
        monitor.connected()

        monitor.writeConnectionSnapshots(listOf(snapshot(state = "new", upload = 1L)))

        assertEquals(1L, monitor.statusSnapshot().pendingEventBatches)
        assertEquals(1L, monitor.statusSnapshot().reportFailures)
        assertEquals(0L, monitor.statusSnapshot().observationsReported)

        monitor.writeConnectionSnapshots(emptyList())

        assertEquals(0L, monitor.statusSnapshot().pendingEventBatches)
        assertEquals(1L, monitor.statusSnapshot().observationsReported)
        assertEquals(listOf("new", "new"), evidence.attempts.map { it.single().state })
        monitor.stop()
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
        assertEquals(2L, monitor.statusSnapshot().observationsReported)
    }

    private fun monitor(
        evidence: AndroidRuntimeEvidencePort,
        telemetry: AndroidRuntimeMonitorTelemetryOwnerPort,
        nowMs: () -> Long = { 2_000L },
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
            runtimeSnapshotProvider = AndroidRuntimeSnapshotProvider { error("runtime snapshot is not used") },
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

package app.netpilot.android

import app.netpilot.contract.v1.MetricSample
import app.netpilot.contract.v1.PathRef
import app.netpilot.contract.v1.PathType
import app.netpilot.contract.v1.RuntimeObservation
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class RuntimeConnectionMonitorMetricExpiryTest {
    @Test
    fun `monitor installs receipt expiry before lifecycle-busy snapshot staging`() {
        val events = mutableListOf<String>()
        val artifactOwner = exactRuntimeTestOwner()
        val telemetryOwner = AlwaysCurrentRuntimeMonitorTelemetryOwner(
            PROFILE,
            artifactOwner.sessionCursor.ref,
        )
        val monitor = RuntimeConnectionMonitor(
            profileID = PROFILE,
            sessionRef = artifactOwner.sessionCursor.ref,
            artifactOwner = artifactOwner,
            runtimeEvidencePort = evidencePort(receipt(changed = true, committed = 20_000, expiry = 20_060)),
            expiryWake = AndroidMetricSampleExpiryWakePort {
                events += "expiry:${it.nextDecisionExpiryUnixSeconds}"
            },
            snapshotSink = AndroidCoreRuntimeSnapshotSink {
                events += "snapshot"
                AndroidCoreRuntimeSnapshotStageResult.Durable(
                    commandRef = commandRef(),
                    committedHostStateVersion = AndroidHostStateVersion(
                        "h1:${"1".repeat(32)}",
                        2,
                    ),
                    replayed = false,
                    pending = true,
                )
            },
            commandClientFactory = RuntimeCommandClientFactory { error("not used") },
            connectionOwner = ImmediateRuntimeMonitorConnectionOwner,
            runtimeSnapshotProvider = AndroidRuntimeSnapshotProvider { error("not used") },
            telemetryOwner = telemetryOwner,
        )
        monitor.start()
        monitor.connected()

        monitor.reportMetricSamples(listOf(sample()), "test", telemetryOwner.claim)

        assertEquals(listOf("expiry:20060", "snapshot"), events)
        assertEquals(1L, monitor.statusSnapshot().snapshotStages)
        assertEquals(0L, monitor.statusSnapshot().reportFailures)
        monitor.stop()
    }

    @Test
    fun `monitor treats expiry persistence failure as report failure`() {
        var snapshotCalls = 0
        val artifactOwner = exactRuntimeTestOwner()
        val telemetryOwner = AlwaysCurrentRuntimeMonitorTelemetryOwner(
            PROFILE,
            artifactOwner.sessionCursor.ref,
        )
        val monitor = RuntimeConnectionMonitor(
            profileID = PROFILE,
            sessionRef = artifactOwner.sessionCursor.ref,
            artifactOwner = artifactOwner,
            runtimeEvidencePort = evidencePort(receipt(changed = true, committed = 20_000, expiry = 20_060)),
            expiryWake = AndroidMetricSampleExpiryWakePort { error("timer unavailable") },
            snapshotSink = AndroidCoreRuntimeSnapshotSink {
                snapshotCalls += 1
                error("snapshot must not run")
            },
            commandClientFactory = RuntimeCommandClientFactory { error("not used") },
            connectionOwner = ImmediateRuntimeMonitorConnectionOwner,
            runtimeSnapshotProvider = AndroidRuntimeSnapshotProvider { error("not used") },
            telemetryOwner = telemetryOwner,
            logError = { _, _ -> },
        )
        monitor.start()
        monitor.connected()

        monitor.reportMetricSamples(listOf(sample()), "test", telemetryOwner.claim)

        assertEquals(0, snapshotCalls)
        assertEquals(1L, monitor.statusSnapshot().reportFailures)
        assertTrue(
            monitor.statusSnapshot().lastError
                .contains("timer unavailable"),
        )
        monitor.stop()
    }

    @Test
    fun `late claim revocation after expiry persistence fences Host snapshot staging`() {
        var current = true
        var snapshotCalls = 0

        val result = installMetricSampleCommitConsequences(
            evidence = receipt(changed = true, committed = 20_000, expiry = 20_060)
                .commitEvidence,
            expiryWake = AndroidMetricSampleExpiryWakePort {
                current = false
            },
            snapshotSink = AndroidCoreRuntimeSnapshotSink {
                snapshotCalls += 1
                error("retired telemetry claim must not stage a Host snapshot")
            },
            isCurrent = { current },
        )

        assertEquals(null, result)
        assertEquals(0, snapshotCalls)
    }

    private fun evidencePort(receipt: AndroidMetricSampleReportReceipt) =
        object : AndroidRuntimeEvidencePort {
            override fun reportMetricSamples(
                profileID: String,
                samples: List<MetricSample>,
            ): AndroidMetricSampleReportReceipt = receipt

            override fun reportRuntimeObservations(
                profileID: String,
                observations: List<RuntimeObservation>,
            ): AndroidRuntimeObservationReportReceipt = error("not used")
        }

    private fun receipt(
        changed: Boolean,
        committed: Long,
        expiry: Long,
    ) = AndroidMetricSampleReportReceipt(
        batchID = "batch-metric-test",
        counts = AndroidRuntimeEvidenceCounts(accepted = 1, ignored = 0, duplicate = 0),
        commitEvidence = AndroidMetricSampleCommitEvidence(
            profileID = PROFILE,
            stateVersion = CORE_VERSION,
            executableRouteChanged = changed,
            committedUnixSeconds = committed.takeIf { changed },
            nextDecisionExpiryUnixSeconds = expiry,
        ),
    )

    private fun sample() = MetricSample.newBuilder()
        .setId("metric-test")
        .setProfileId(PROFILE)
        .setMatchKind("DOMAIN")
        .setMatchValue("example.com")
        .setPath(PathRef.newBuilder().setType(PathType.PATH_TYPE_DIRECT))
        .setSuccess(true)
        .setRecordedUnixSeconds(20_000)
        .build()

    private fun commandRef() = AndroidHostCommandRef(
        logicalID = "m1:20000000:20060000:${"a".repeat(32)}",
        operation = AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot,
        payloadFingerprint = "sha256:${"b".repeat(64)}",
        createdUnixMs = 20_000_000,
        expiresUnixMs = 20_060_000,
    )

    private companion object {
        const val PROFILE = "profile-runtime"
        val CORE_VERSION = AndroidCoreStateVersion("s1:${"2".repeat(32)}", 9)
    }
}

private class AlwaysCurrentRuntimeMonitorTelemetryOwner(
    profileID: String,
    sessionRef: AndroidTunnelSessionRef,
) :
    AndroidRuntimeMonitorTelemetryOwnerPort {
    private val lease = AndroidRuntimeMonitorTelemetryLease(
        generation = 1L,
        subject = AndroidRuntimeMonitorTelemetrySubject(profileID, sessionRef),
    )
    val claim = AndroidRuntimeMonitorTelemetryClaim(
        lease = lease,
        claimID = 1L,
        kind = AndroidRuntimeMonitorTelemetryKind.Event,
        coalesceKey = "metric-expiry-test",
    )

    override fun attach(
        subject: AndroidRuntimeMonitorTelemetrySubject,
        acceptLease: (AndroidRuntimeMonitorTelemetryLease) -> Boolean,
    ): AndroidRuntimeMonitorTelemetryAttachResult {
        check(subject == lease.subject)
        check(acceptLease(lease))
        return AndroidRuntimeMonitorTelemetryAttachResult.Attached(lease)
    }

    override fun admit(
        lease: AndroidRuntimeMonitorTelemetryLease,
        kind: AndroidRuntimeMonitorTelemetryKind,
        coalesceKey: String,
        onTerminal: (AndroidRuntimeMonitorTelemetryTerminal) -> Unit,
        action: (AndroidRuntimeMonitorTelemetryClaim) -> Unit,
    ): AndroidRuntimeMonitorTelemetryAdmission = error("not used")

    override fun isCurrent(claim: AndroidRuntimeMonitorTelemetryClaim): Boolean = true

    override fun stop(
        lease: AndroidRuntimeMonitorTelemetryLease,
        timeoutMs: Long,
    ): AndroidRuntimeMonitorTelemetryStopResult = AndroidRuntimeMonitorTelemetryStopResult(
        AndroidRuntimeMonitorTelemetryStopKind.Settled,
        "test telemetry settled",
    )

    override fun snapshot(): AndroidRuntimeMonitorTelemetryOwnerSnapshot =
        AndroidRuntimeMonitorTelemetryOwnerSnapshot(
            currentLease = null,
            activeTasks = emptyList(),
            processPoisoned = false,
            poisonDetail = null,
            acceptedCount = 0L,
            coalescedCount = 0L,
            rejectedCount = 0L,
            startTimeoutCount = 0L,
            runningTimeoutCount = 0L,
            lateCompletionCount = 0L,
            laneRotationCount = 0L,
            laneExhaustionCount = 0L,
        )
}

private object ImmediateRuntimeMonitorConnectionOwner : AndroidRuntimeMonitorConnectionOwnerPort {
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
    ): AndroidRuntimeMonitorConnectionStopResult = AndroidRuntimeMonitorConnectionStopResult(
        AndroidRuntimeMonitorConnectionStopKind.Stopped,
        "test connection settled",
    )

    override fun snapshot(): AndroidRuntimeMonitorConnectionOwnerSnapshot =
        AndroidRuntimeMonitorConnectionOwnerSnapshot(
            activeGeneration = null,
            taskCompleted = true,
            processPoisoned = false,
            poisonDetail = null,
        )
}

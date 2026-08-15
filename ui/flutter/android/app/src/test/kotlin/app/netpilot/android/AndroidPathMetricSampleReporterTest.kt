package app.netpilot.android

import app.netpilot.contract.v1.MetricSample
import app.netpilot.contract.v1.RuntimeObservation
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPathMetricSampleReporterTest {
    @Test
    fun `changed binary receipt stages exact Core transition evidence before success`() {
        val staged = mutableListOf<AndroidCoreRuntimeSnapshotEvidence>()
        val events = mutableListOf<String>()
        val reporter = AndroidPathMetricSampleReporter(
            evidencePort = evidencePort(changedReceipt(12_345, 12_405)),
            snapshotSink = AndroidCoreRuntimeSnapshotSink { evidence ->
                events += "snapshot"
                staged += evidence
                AndroidCoreRuntimeSnapshotStageResult.Durable(
                    commandRef = commandRef(),
                    committedHostStateVersion = AndroidHostStateVersion(HOST_LINEAGE, 2),
                    replayed = false,
                    pending = false,
                )
            },
            expiryWake = AndroidMetricSampleExpiryWakePort {
                events += "expiry"
                assertEquals(12_405L, it.nextDecisionExpiryUnixSeconds)
            },
            nowUnixSeconds = { 12_345 },
            evidenceRunID = { "run-a" },
        )

        val report = reporter.report(manualProbeProvenance(), listOf(sample()))

        assertTrue(report.recorded)
        assertTrue(report.executableRouteChanged)
        assertTrue(report.snapshotDurable)
        assertEquals(listOf("expiry", "snapshot"), events)
        assertEquals(
            AndroidCoreRuntimeSnapshotEvidence(
                AndroidCoreRuntimeSnapshotEvidenceOrigin.CoreTransition,
                12_345_000,
                PROFILE,
                CORE_VERSION,
            ),
            staged.single(),
        )
    }

    @Test
    fun `same route binary receipt never invokes snapshot sink`() {
        var sinkCalls = 0
        val expiry = mutableListOf<AndroidMetricSampleCommitEvidence>()
        val reporter = AndroidPathMetricSampleReporter(
            evidencePort = evidencePort(unchangedReceipt(12_500)),
            snapshotSink = AndroidCoreRuntimeSnapshotSink {
                sinkCalls += 1
                error("same route must not stage Host work")
            },
            expiryWake = AndroidMetricSampleExpiryWakePort { expiry += it },
            routePlanRefresh = AndroidRoutePlanSnapshotRefreshPort { profileID, version ->
                assertEquals(PROFILE, profileID)
                assertEquals(CORE_VERSION, version)
                true
            },
        )

        val report = reporter.report(manualProbeProvenance(), listOf(sample()))

        assertTrue(report.recorded)
        assertFalse(report.executableRouteChanged)
        assertFalse(report.snapshotDurable)
        assertEquals(0, sinkCalls)
        assertEquals(12_500L, expiry.single().nextDecisionExpiryUnixSeconds)
    }

    @Test
    fun `unchanged metric receipt retains retry when RoutePlan refresh is unavailable`() {
        val reporter = AndroidPathMetricSampleReporter(
            evidencePort = evidencePort(unchangedReceipt(12_500)),
            snapshotSink = AndroidCoreRuntimeSnapshotSink {
                error("route-only metric must not stage Host Reload")
            },
            expiryWake = AndroidMetricSampleExpiryWakePort {},
            routePlanRefresh = AndroidRoutePlanSnapshotRefreshPort { _, _ -> false },
        )

        val report = reporter.report(manualProbeProvenance(), listOf(sample()))

        assertFalse(report.recorded)
        assertTrue(report.error.contains("RoutePlanSnapshot refresh was not admitted"))
    }

    @Test
    fun `expiry persistence failure fails receipt handling before snapshot staging`() {
        var sinkCalls = 0
        val reporter = AndroidPathMetricSampleReporter(
            evidencePort = evidencePort(changedReceipt(12_345, 12_405)),
            snapshotSink = AndroidCoreRuntimeSnapshotSink {
                sinkCalls += 1
                error("snapshot must not precede durable expiry")
            },
            expiryWake = AndroidMetricSampleExpiryWakePort { error("expiry persistence failed") },
        )

        val report = reporter.report(manualProbeProvenance(), listOf(sample()))

        assertFalse(report.recorded)
        assertTrue(report.error.contains("expiry persistence failed"))
        assertEquals(0, sinkCalls)
    }

    @Test
    fun `binary evidence port failure is returned without staging`() {
        var sinkCalls = 0
        val reporter = AndroidPathMetricSampleReporter(
            evidencePort = object : AndroidRuntimeEvidencePort {
                override fun reportMetricSamples(
                    profileID: String,
                    samples: List<MetricSample>,
                ): AndroidMetricSampleReportReceipt = error("binary Core unavailable")

                override fun reportRuntimeObservations(
                    profileID: String,
                    observations: List<RuntimeObservation>,
                ): AndroidRuntimeObservationReportReceipt = error("not used")
            },
            snapshotSink = AndroidCoreRuntimeSnapshotSink {
                sinkCalls += 1
                error("failed report must not stage")
            },
        )

        val report = reporter.report(manualProbeProvenance(), listOf(sample()))

        assertFalse(report.recorded)
        assertTrue(report.error.contains("binary Core unavailable"))
        assertEquals(0, sinkCalls)
    }

    @Test
    fun `expiry installer binds exact Core version active cursor and seconds`() {
        val armed = mutableListOf<AndroidPlatformDecisionCacheExpiryWakeArmRequest>()
        val installer = AndroidMetricSampleExpiryWakeInstaller(
            activeSessionCursor = { profileID -> CURSOR.takeIf { profileID == PROFILE } },
            wakeScheduler = wakeScheduler(armed),
        )

        installer.arm(unchangedEvidence(12_500))

        assertEquals(
            AndroidPlatformDecisionCacheExpiryWakeArmRequest(
                PROFILE,
                CORE_VERSION,
                AndroidPlatformDecisionCacheExpiryWakeProvenance.Session(CURSOR),
                12_500_000,
            ),
            armed.single(),
        )
    }

    @Test
    fun `expiry installer keeps a Core-only timer when no Active cursor exists`() {
        val armed = mutableListOf<AndroidPlatformDecisionCacheExpiryWakeArmRequest>()
        val installer = AndroidMetricSampleExpiryWakeInstaller(
            activeSessionCursor = { null },
            wakeScheduler = wakeScheduler(armed),
        )

        installer.arm(unchangedEvidence(12_500))

        assertEquals(
            AndroidPlatformDecisionCacheExpiryWakeArmRequest(
                PROFILE,
                CORE_VERSION,
                AndroidPlatformDecisionCacheExpiryWakeProvenance.CoreOnly,
                12_500_000,
            ),
            armed.single(),
        )
    }

    private fun evidencePort(receipt: AndroidMetricSampleReportReceipt) =
        object : AndroidRuntimeEvidencePort {
            override fun reportMetricSamples(
                profileID: String,
                samples: List<MetricSample>,
            ): AndroidMetricSampleReportReceipt {
                assertEquals(PROFILE, profileID)
                assertEquals(1, samples.size)
                assertTrue(samples.single().id.startsWith("metric-probe-"))
                assertEquals("network:manual-probe", samples.single().networkContextId)
                assertEquals(7L, samples.single().routePlanGeneration)
                assertEquals(
                    app.netpilot.contract.v1.FlowAttemptSource.FLOW_ATTEMPT_SOURCE_WARM_PROBE,
                    samples.single().attemptSource,
                )
                return receipt
            }

            override fun reportRuntimeObservations(
                profileID: String,
                observations: List<RuntimeObservation>,
            ): AndroidRuntimeObservationReportReceipt = error("not used")
        }

    private fun changedReceipt(committed: Long, expiry: Long) = AndroidMetricSampleReportReceipt(
        "batch-metric-a",
        AndroidRuntimeEvidenceCounts(1, 0, 0),
        AndroidMetricSampleCommitEvidence(PROFILE, CORE_VERSION, true, committed, expiry),
    )

    private fun unchangedReceipt(expiry: Long) = AndroidMetricSampleReportReceipt(
        "batch-metric-a",
        AndroidRuntimeEvidenceCounts(1, 0, 0),
        unchangedEvidence(expiry),
    )

    private fun unchangedEvidence(expiry: Long) = AndroidMetricSampleCommitEvidence(
        PROFILE,
        CORE_VERSION,
        executableRouteChanged = false,
        committedUnixSeconds = null,
        nextDecisionExpiryUnixSeconds = expiry,
    )

    private fun wakeScheduler(armed: MutableList<AndroidPlatformDecisionCacheExpiryWakeArmRequest>) =
        object : AndroidPlatformDurableRecoveryWakeScheduler {
            override fun arm(request: AndroidPlatformDurableRecoveryWakeArmRequest) = Unit

            override fun armDecisionCacheExpiry(request: AndroidPlatformDecisionCacheExpiryWakeArmRequest) {
                armed += request
            }
        }

    private fun sample() = PathMetricSample(
        profileID = PROFILE,
        matchKey = RuntimeMatchKey("DOMAIN", "example.com"),
        path = AndroidRuntimePath("direct"),
        success = true,
        latencyMS = 10,
        failureReason = "",
        networkContextID = "network:manual-probe",
        routePlanGeneration = 7L,
    )

    private fun manualProbeProvenance() = exactRuntimeTestProvenance(
        profileID = PROFILE,
        kind = AndroidRuntimeEvidenceProducerKind.ManualProbe,
    )

    private fun commandRef() = AndroidHostCommandRef(
        logicalID = "m1:12345000:12405000:${"a".repeat(32)}",
        operation = AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot,
        payloadFingerprint = "sha256:${"b".repeat(64)}",
        createdUnixMs = 12_345_000,
        expiresUnixMs = 12_405_000,
    )

    private companion object {
        const val PROFILE = "profile-runtime"
        const val HOST_LINEAGE = "h1:11111111111111111111111111111111"
        val CORE_VERSION = AndroidCoreStateVersion("s1:${"2".repeat(32)}", 9)
        val CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("c".repeat(64), 7),
            revision = 11,
            updatedUnixMs = 12_340_000,
        )
    }
}

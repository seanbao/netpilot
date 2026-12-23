package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test

class NetpilotPathDiagnosticsRunnerTest {
    @Test
    fun `requires max path budget within one through sixty four`() {
        val paths = (1..70).map { AndroidRuntimePath("proxy_group", "path-$it") }
        val fixture = fixture(plan = plan(paths))

        assertValidation("max_paths") {
            fixture.runner.probePaths(PathProbeRequest(maxPaths = 0))
        }
        assertValidation("max_paths") {
            fixture.runner.probePaths(PathProbeRequest(maxPaths = 65))
        }

        val response = fixture.runner.probePaths(
            PathProbeRequest(recordSamples = false, maxPaths = 64),
        )

        assertEquals(64, response.pathCount)
        assertEquals(70, response.pathCountTotal)
        assertEquals(64, response.maxPaths)
        assertTrue(response.pathsTruncated)
        assertEquals(64, fixture.probe.requests.size)
    }

    @Test
    fun `rejects invalid target URL with typed validation error`() {
        val runner = fixture().runner

        assertValidation("url") {
            runner.probePaths(PathProbeRequest(url = "ftp://example.com/file"))
        }
        assertValidation("url") {
            runner.probePaths(PathProbeRequest(url = "https:///missing-host"))
        }
    }

    @Test
    fun `reports VPN profile and clash preconditions as typed operation errors`() {
        assertOperation(PathProbeOperation.VpnPrecondition, "VPN is not running") {
            fixture(access = access(vpnStatus = "stopped")).runner.probePaths(PathProbeRequest())
        }
        assertOperation(PathProbeOperation.ProfilePrecondition, "profile_id is required") {
            fixture(access = access(defaultProfileID = " ")).runner.probePaths(PathProbeRequest())
        }
        assertOperation(PathProbeOperation.ClashPrecondition, "clash API is unavailable") {
            fixture(access = access(clashPort = 0)).runner.probePaths(
                PathProbeRequest(profileID = "profile-1"),
            )
        }
    }

    @Test
    fun `manual samples require scoped RoutePlan evidence`() {
        val fixture = fixture(plan = plan().copy(routePlan = null))

        assertOperation(PathProbeOperation.RuntimePlan, "omitted scoped RoutePlan") {
            fixture.runner.probePaths(PathProbeRequest(recordSamples = true))
        }
        assertTrue(fixture.probe.requests.isEmpty())

        val startup = fixture.runner.probePaths(PathProbeRequest(recordSamples = false))
        assertFalse(startup.samplesRecorded)
    }

    @Test
    fun `manual and startup probes reject a mismatched running profile before dialing`() {
        val fixture = fixture()
        for (manual in listOf(true, false)) {
            assertOperation(PathProbeOperation.ProfilePrecondition, "does not own") {
                fixture.runner.probePaths(PathProbeRequest(profileID = "other", recordSamples = manual))
            }
        }
        val stale = fixture(authority = FakeRuntimeAuthority(access(),
            listOf(runtimeData().copy(profileID = "other")), plan()))
        assertOperation(PathProbeOperation.RuntimeSnapshot, "profile changed") {
            stale.runner.probePaths(PathProbeRequest())
        }
        assertTrue(fixture.probe.requests.isEmpty())
        assertTrue(stale.probe.requests.isEmpty())
    }

    @Test
    fun `startup opt-out prevents the first and all subsequent automatic dials without blocking manual probes`() {
        val routes = plan(listOf(AndroidRuntimePath("direct"), AndroidRuntimePath("proxy_group", "Proxy")))
        val runtime = FakeRuntimeAuthority(access(), listOf(runtimeData()), routes)
        val reporter = RecordingMetricReporter(PathMetricSampleReport(recorded = true))
        var calls = 0
        val runner = NetpilotPathDiagnosticsRunner(runtime, {
            calls++
            runtime.allowStartup = false
            PathDelayResult(success = true, latencyMS = 12, statusCode = 204)
        }, reporter)
        val automatic = PathProbeRequest(recordSamples = false, maxPaths = 2)
        runtime.allowStartup = false
        assertOperation(PathProbeOperation.VpnPrecondition, "VPN is not running") {
            runner.probePaths(automatic)
        }
        assertEquals(0, calls)
        runtime.allowStartup = true
        assertOperation(PathProbeOperation.RuntimeAccess, "physical network changed") {
            runner.probePaths(automatic)
        }
        assertEquals(1, calls)
        assertTrue(reporter.samples.isEmpty())
        runner.probePaths(PathProbeRequest(recordSamples = true, maxPaths = 1))
        assertEquals(2, calls)
    }

    @Test
    fun `a switched network or stopped owner aborts the batch before the next dial and final report`() {
        for (paths in listOf(1, 2)) {
            for (handover in listOf(true, false)) {
                val runtime = FakeRuntimeAuthority(access(), listOf(runtimeData()),
                    plan(listOf(AndroidRuntimePath("direct"), AndroidRuntimePath("proxy_group", "Proxy"))))
                val reporter = RecordingMetricReporter(PathMetricSampleReport(recorded = true))
                var calls = 0
                val runner = NetpilotPathDiagnosticsRunner(runtime, {
                    calls++
                    if (handover) runtime.network = CUSTODY_CELL else runtime.accessValue = access(vpnStatus = "stopped")
                    PathDelayResult(success = true)
                }, reporter)
                assertOperation(PathProbeOperation.RuntimeAccess, "physical network changed") {
                    runner.probePaths(PathProbeRequest(maxPaths = paths))
                }
                assertEquals(1, calls)
                assertTrue(reporter.samples.isEmpty())
            }
        }
        val missing = fixture(plan = plan().copy(networkContext = null))
        assertOperation(PathProbeOperation.RuntimeAccess, "physical network changed") {
            missing.runner.probePaths(PathProbeRequest())
        }
        assertTrue(missing.probe.requests.isEmpty())
    }

    @Test
    fun `uses authoritative plan and truncates to UI default deterministically`() {
        val paths = (1..20).map { AndroidRuntimePath("proxy_group", "path-$it") }
        val fixture = fixture(plan = plan(paths))
        val request = PathProbeRequest(recordSamples = false)

        val first = fixture.runner.probePaths(request)
        val second = fixture.runner.probePaths(request)

        assertEquals(PathProbeRequest.DEFAULT_UI_MAX_PATHS, first.maxPaths)
        assertEquals(16, first.pathCount)
        assertEquals(20, first.pathCountTotal)
        assertTrue(first.pathsTruncated)
        assertEquals(PathProbeSource.RuntimePolicy, first.pathSource)
        assertEquals((1..16).map { "path-$it" }, first.results.map { it.tag })
        assertEquals(first.copy(provenance = null), second.copy(provenance = null))
        assertEquals(exactRuntimeTestOwner(), first.provenance?.owner)
        assertEquals(
            AndroidRuntimeEvidenceProducerKind.StartupSelfTest,
            first.provenance?.producer?.kind,
        )
        assertTrue(first.provenance?.producer?.opaqueID != second.provenance?.producer?.opaqueID)
    }

    @Test
    fun `preserves partial probe and sample report failures`() {
        val reporter = RecordingMetricReporter(
            report = PathMetricSampleReport(recorded = false, error = "store offline"),
        )
        val fixture = fixture(
            plan = plan(
                listOf(
                    AndroidRuntimePath("direct"),
                    AndroidRuntimePath("proxy_group", "Proxy"),
                ),
            ),
            probeResults = listOf(
                PathDelayResult(
                    success = false,
                    statusCode = 503,
                    elapsedMS = 7,
                    failureReason = "blocked",
                ),
                PathDelayResult(
                    success = true,
                    latencyMS = 123,
                    statusCode = 200,
                    elapsedMS = 9,
                ),
            ),
            reporter = reporter,
        )

        val response = fixture.runner.probePaths(
            PathProbeRequest(
                profileID = "profile-1",
                url = "https://www.google.com/generate_204",
                timeoutMS = 700,
                expected = "auto",
                maxPaths = 16,
            ),
        )

        assertEquals(1_000, response.timeoutMS)
        assertEquals("204", response.expected)
        assertEquals(2, response.results.size)
        assertFalse(response.results[0].ok)
        assertEquals("blocked", response.results[0].error)
        assertEquals(503, response.results[0].statusCode)
        assertTrue(response.results[1].ok)
        assertEquals(123L, response.results[1].delayMS)
        assertFalse(response.samplesRecorded)
        assertEquals(2, response.sampleCount)
        assertEquals("store offline", response.sampleError)
        assertFalse(response.cacheUpdated)
        assertFalse(response.reloadRequested)

        assertEquals(2, reporter.samples.size)
        assertEquals("DOMAIN-SUFFIX", reporter.samples[0].matchKey.kind)
        assertEquals("google.com", reporter.samples[0].matchKey.value)
        assertFalse(reporter.samples[0].success)
        assertEquals("blocked", reporter.samples[0].failureReason)
        assertTrue(reporter.samples[1].success)
        assertEquals(123L, reporter.samples[1].latencyMS)
    }

    @Test
    fun `reports accepted route learning without claiming artifact Reload`() {
        val before = runtimeData(
            paths = listOf(AndroidRuntimePath("proxy_group", "Proxy")),
            decisionCache = listOf(
                AndroidRuntimeDecisionSnapshot(
                    matchKind = "DOMAIN",
                    matchValue = "old.example",
                    selectedPath = AndroidRuntimePath("direct"),
                    strategy = "manual",
                ),
            ),
        )
        val after = runtimeData(
            paths = listOf(AndroidRuntimePath("proxy_group", "Proxy")),
            decisionCache = listOf(
                AndroidRuntimeDecisionSnapshot(
                    matchKind = "DOMAIN",
                    matchValue = "www.google.com",
                    selectedPath = AndroidRuntimePath("proxy_group", "Proxy"),
                    strategy = "balanced",
                ),
            ),
        )
        val authority = FakeRuntimeAuthority(
            accessValue = access(),
            snapshots = listOf(before, after),
            planValue = plan(listOf(AndroidRuntimePath("proxy_group", "Proxy"))),
        )
        val fixture = fixture(
            authority = authority,
            reporter = RecordingMetricReporter(
                PathMetricSampleReport(
                    recorded = true,
                    executableRouteChanged = false,
                    snapshotDurable = false,
                ),
            ),
        )

        val response = fixture.runner.probePaths(
            PathProbeRequest(
                url = "https://www.google.com/generate_204",
                maxPaths = 16,
            ),
        )

        assertTrue(response.samplesRecorded)
        assertTrue(response.cacheUpdated)
        assertFalse(response.reloadRequested)
        assertEquals(1, authority.snapshotReads)
    }

    @Test
    fun `record samples false preserves startup mode and skips report`() {
        val reporter = RecordingMetricReporter(PathMetricSampleReport(recorded = true))
        val fixture = fixture(reporter = reporter)

        val response = fixture.runner.probePaths(
            PathProbeRequest(recordSamples = false, maxPaths = 16),
        )

        assertEquals(PathProbeSampleMode.StartupSelfTest, response.sampleMode)
        assertFalse(response.samplesRecorded)
        assertEquals(0, response.sampleCount)
        assertEquals(emptyList<PathMetricSample>(), reporter.samples)
    }

    @Test
    fun `unavailable runtime snapshot produces an empty authoritative selection`() {
        val authority = FakeRuntimeAuthority(
            accessValue = access(),
            snapshots = listOf(null),
            planValue = plan(listOf(AndroidRuntimePath("proxy_group", "must-not-probe"))),
        )
        val fixture = fixture(authority = authority)

        val response = fixture.runner.probePaths(PathProbeRequest(maxPaths = 16))

        assertEquals(PathProbeSource.Unavailable, response.pathSource)
        assertEquals(0, response.pathCount)
        assertEquals(0, response.pathCountTotal)
        assertEquals(emptyList<PathProbeResult>(), response.results)
        assertFalse(response.samplesRecorded)
    }

    @Test
    fun `wraps runtime snapshot and plan failures as typed operation errors`() {
        assertOperation(PathProbeOperation.RuntimeSnapshot, "snapshot broke") {
            fixture(
                authority = FakeRuntimeAuthority(
                    access(),
                    listOf(runtimeData()),
                    plan(),
                    snapshotFailure = IllegalStateException("snapshot broke"),
                ),
            ).runner.probePaths(PathProbeRequest())
        }
        assertOperation(PathProbeOperation.RuntimePlan, "plan broke") {
            fixture(
                authority = FakeRuntimeAuthority(
                    access(),
                    listOf(runtimeData()),
                    plan(),
                    planFailure = IllegalStateException("plan broke"),
                ),
            ).runner.probePaths(PathProbeRequest())
        }
    }

    private fun fixture(
        access: PathProbeRuntimeAccess = access(),
        plan: PathProbePlan = plan(),
        authority: FakeRuntimeAuthority = FakeRuntimeAuthority(
            accessValue = access,
            snapshots = listOf(runtimeData(paths = plan.paths)),
            planValue = plan,
        ),
        probeResults: List<PathDelayResult> = listOf(
            PathDelayResult(success = true, latencyMS = 88, statusCode = 200),
        ),
        reporter: RecordingMetricReporter = RecordingMetricReporter(
            PathMetricSampleReport(recorded = true),
        ),
    ): Fixture {
        val probe = RecordingDelayProbe(probeResults)
        return Fixture(
            runner = NetpilotPathDiagnosticsRunner(
                runtime = authority,
                delayProbe = probe,
                metricReporter = reporter,
            ),
            probe = probe,
        )
    }

    private fun access(
        vpnStatus: String = "running",
        defaultProfileID: String = "profile-1",
        clashPort: Int = 39_100,
    ): PathProbeRuntimeAccess {
        val owner = exactRuntimeTestOwner()
        return PathProbeRuntimeAccess(
            vpnStatus = vpnStatus,
            defaultProfileID = defaultProfileID,
            clashPort = clashPort,
            sessionRef = owner.sessionCursor.ref,
            artifactOwner = owner,
        )
    }

    private fun plan(
        paths: List<AndroidRuntimePath> = listOf(AndroidRuntimePath("proxy_group", "Proxy")),
        source: PathProbeSource = PathProbeSource.RuntimePolicy,
        expected: String = "auto",
    ) = PathProbePlan(
        paths = paths,
        source = source,
        networkContext = CUSTODY_WIFI,
        matchKey = RuntimeMatchKey("DOMAIN-SUFFIX", "google.com"),
        policy = RuntimeProbePolicy(
            enabled = true,
            logLevel = "error",
            suspectThreshold = 2,
            probeTimeoutMS = 5_000,
            probeExpected = expected,
        ),
        routePlan = RuntimeRoutePlanEvidence(
            primary = paths.first(),
            secondary = paths.getOrNull(1),
            hedgeDelayMS = if (paths.size > 1) 250L else 0L,
            confidenceBPS = 0L,
            reasonCode = app.netpilot.contract.v1.RoutePlanReasonCode
                .ROUTE_PLAN_REASON_CODE_HIGHEST_WEIGHTED_SCORE,
            validUntilUnixMS = Long.MAX_VALUE,
            generation = 7L,
            graphGeneration = 3L,
            graphSHA256 = "sha256:${"a".repeat(64)}",
            policySHA256 = "sha256:${"b".repeat(64)}",
            eligibleCandidateCount = paths.size.toLong(),
            networkContextID = "network:manual-probe",
        ),
    )

    private fun runtimeData(
        paths: List<AndroidRuntimePath> = listOf(AndroidRuntimePath("proxy_group", "Proxy")),
        decisionCache: List<AndroidRuntimeDecisionSnapshot> = emptyList(),
    ): AndroidRuntimeSnapshot = AndroidRuntimeSnapshot(
        profileID = "profile-1",
        stateVersion = testCoreStateVersion(1),
        policy = AndroidRuntimePolicySnapshot(
            enabled = true,
            candidatePaths = paths,
            strategy = "balanced",
            logLevel = "error",
            cacheTTLSeconds = 0,
            suspectThreshold = 2,
            probeTimeoutMS = 5_000,
            probeExpected = "auto",
            bandwidthBytes = 0,
        ),
        availablePaths = paths,
        rules = emptyList(),
        decisionCaches = decisionCache,
    )

    private fun assertValidation(field: String, block: () -> Unit) {
        try {
            block()
            fail("expected PathProbeValidationError")
        } catch (error: PathProbeValidationError) {
            assertEquals(field, error.field)
        }
    }

    private fun assertOperation(
        operation: PathProbeOperation,
        messageFragment: String,
        block: () -> Unit,
    ) {
        try {
            block()
            fail("expected PathProbeOperationError")
        } catch (error: PathProbeOperationError) {
            assertEquals(operation, error.operation)
            assertTrue(error.message.orEmpty(), error.message.orEmpty().contains(messageFragment))
        }
    }

    private data class Fixture(
        val runner: NetpilotPathDiagnosticsRunner,
        val probe: RecordingDelayProbe,
    )
}

private class FakeRuntimeAuthority(
    var accessValue: PathProbeRuntimeAccess,
    private val snapshots: List<AndroidRuntimeSnapshot?>,
    private val planValue: PathProbePlan,
    private val snapshotFailure: Exception? = null,
    private val planFailure: Exception? = null,
) : PathProbeRuntimeAuthority {
    private var snapshotIndex = 0
    val snapshotReads: Int
        get() = snapshotIndex

    var allowStartup = true
    override fun startupAccess(): PathProbeRuntimeAccess =
        if (allowStartup) accessValue else accessValue.copy(vpnStatus = "stopped")
    override fun access(): PathProbeRuntimeAccess = accessValue
    var network = CUSTODY_WIFI
    override fun currentNetwork(): AndroidRoutingNetworkContext = network

    override fun snapshot(profileID: String): AndroidRuntimeSnapshot? {
        snapshotFailure?.let { throw it }
        val result = snapshots[minOf(snapshotIndex, snapshots.lastIndex)]
        snapshotIndex++
        return result
    }

    override fun plan(snapshot: AndroidRuntimeSnapshot?, host: String): PathProbePlan {
        planFailure?.let { throw it }
        return planValue
    }
}

private class RecordingDelayProbe(
    private val results: List<PathDelayResult>,
) : PathDelayProbe {
    val requests = mutableListOf<PathDelayRequest>()

    override fun probe(request: PathDelayRequest): PathDelayResult {
        requests += request
        return results[minOf(requests.lastIndex, results.lastIndex)]
    }
}

private class RecordingMetricReporter(
    private val report: PathMetricSampleReport,
) : PathMetricSampleReporter {
    var samples: List<PathMetricSample> = emptyList()

    override fun report(profileID: String, samples: List<PathMetricSample>): PathMetricSampleReport {
        this.samples = samples
        return report
    }
}

package app.netpilot.android

import app.netpilot.contract.v1.MetricSample
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.FieldViolation
import app.netpilot.contract.v1.RuntimeObservation
import app.netpilot.contract.v1.RuntimePathPlanSource
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.Collections
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicReference

class RuntimeConnectionMonitorTelemetryIsolationTest {
    @Test
    fun `disabled routing artifact clears native snapshot and never builds a replacement`() {
        val clearCalls = AtomicInteger(0)
        val buildCalls = AtomicInteger(0)
        val snapshotReads = AtomicInteger(0)
        val installed = AtomicReference(true)
        val native = object : AndroidMihomoRoutePlanSnapshotNativePort {
            override fun install(payload: String): String = error("disabled routing must not install")

            override fun status(): String = if (installed.get()) {
                error("disabled routing must clear before reading native status")
            } else {
                """{"installed":false}"""
            }

            override fun clear() {
                clearCalls.incrementAndGet()
                installed.set(false)
            }
        }
        val fixture = fixture(
            telemetry = AndroidRuntimeMonitorTelemetryOwner(poisonProcess = {}),
            smartRouting = false,
            connectProbe = { error("probe must not run") },
            runtimeSnapshotProvider = AndroidRuntimeSnapshotProvider {
                snapshotReads.incrementAndGet()
                error("disabled routing must not read planning state")
            },
            routePlanSnapshotCore = AndroidRuntimeRoutePlanSnapshotPort {
                buildCalls.incrementAndGet()
                error("disabled routing must not build")
            },
            routePlanSnapshotInstaller = AndroidMihomoRoutePlanSnapshotInstaller(native),
        )

        fixture.monitor.start()

        awaitCondition { clearCalls.get() == 1 }
        assertEquals(0, buildCalls.get())
        assertEquals(0, snapshotReads.get())
        assertEquals(false, fixture.monitor.statusSnapshot().adaptiveRoutePlan?.installed)
        assertTrue(
            fixture.monitor.requestRoutePlanSnapshotRefresh(
                AndroidCoreStateVersion("s1:${"8".repeat(32)}", 1L),
            ),
        )
        assertEquals(1, clearCalls.get())
        assertEquals(0, buildCalls.get())
        assertEquals(0, snapshotReads.get())
        fixture.monitor.stop()
    }

    @Test
    fun `observe snapshot installs after monitor connection without owning VPN failure`() {
        val installed = CountDownLatch(1)
        val native = object : AndroidMihomoRoutePlanSnapshotNativePort {
            override fun install(payload: String): String {
                installed.countDown()
                return """{"content_sha256":"sha256:${"a".repeat(64)}","disposition":"installed","generation":1,"plan_count":1}"""
            }

            override fun status(): String = """{
              "installed":true,
              "valid_until_unix_ms":4102444800000,
              "android_network_generation":0,
              "network_generation":1,
              "generation":1,
              "content_sha256":"sha256:${"a".repeat(64)}",
              "default_plan":{"confidence_bps":0,"constraint_class":"fallback","constraint_source":"profile_fallback","eligible_candidate_count":1,"enforcement_mode":"enforce","hedge_delay_ms":0,"primary":{"name":"","type":"direct"},"reason_code":"only_eligible_path","valid_until_unix_ms":4102444800000},
              "profile_id":"profile-telemetry-isolation",
              "profile_content_sha256":"sha256:${"d".repeat(64)}",
              "graph_sha256":"sha256:${"b".repeat(64)}",
              "policy_sha256":"sha256:${"c".repeat(64)}",
              "network_context_id":"unobserved:test",
              "plan_count":1,
              "dropped_plan_count":0,
              "source_plan_count":1
            }"""

            override fun clear() = Unit
        }
        val core = AndroidRuntimeRoutePlanSnapshotPort { snapshot ->
            AndroidCoreRoutePlanSnapshot(
                canonicalPayload = "{}",
                expectation = AndroidRoutePlanSnapshotExpectation(
                    androidNetworkGeneration = 0L,
                    networkGeneration = 1L,
                    generation = snapshot.stateVersion.generation,
                    contentSHA256 = "sha256:${"a".repeat(64)}",
                    profileID = snapshot.profileID,
                    graphSHA256 = "sha256:${"b".repeat(64)}",
                    policySHA256 = "sha256:${"c".repeat(64)}",
                    networkContextID = "unobserved:test",
                    planCount = 1,
                    droppedPlanCount = 0,
                ),
                sourceStateVersion = snapshot.stateVersion,
                planningNetworkContext = null,
            )
        }
        val telemetry = AndroidRuntimeMonitorTelemetryOwner(poisonProcess = {})
        val fixture = fixture(
            telemetry = telemetry,
            connectProbe = { error("probe must not run") },
            routePlanSnapshotCore = core,
            routePlanSnapshotInstaller = AndroidMihomoRoutePlanSnapshotInstaller(native),
        )

        fixture.monitor.start()

        assertTrue(installed.await(5, TimeUnit.SECONDS))
        awaitCondition { telemetry.snapshot().activeTasks.isEmpty() }
        fixture.monitor.writeConnectionSnapshots(
            listOf(
                nonSuspectClosure("route.example", "route-outcome", 1_000L).copy(
                    routePlanRecommendedAdapter = "DIRECT",
                    routePlanWinnerAdapter = "DIRECT",
                    routePlanFailedAdapters = listOf("Proxy"),
                    routePlanGeneration = 1L,
                    routePlanApplied = true,
                    routePlanHedged = true,
                ),
            ),
        )
        val status = fixture.monitor.statusSnapshot()
        assertTrue(status.adaptiveRoutePlan?.installed == true)
        assertEquals(AndroidRoutePlanRefreshState.Ready, status.adaptiveRoutePlanRefreshState)
        assertEquals(1L, status.adaptiveRoutePlanOutcome?.generation)
        assertEquals(1, status.adaptiveRoutePlanOutcome?.failedCandidateCount)
        assertTrue(status.adaptiveRoutePlanOutcome?.hedged == true)
        assertTrue(fixture.monitor.active)
        assertEquals(0, fixture.client.disconnectCalls.get())
        assertEquals(0L, fixture.monitor.statusSnapshot().reportFailures)
        fixture.monitor.stop()
    }

    @Test
    fun `typed no eligible path remains a routing conclusion not a VPN failure`() {
        val native = object : AndroidMihomoRoutePlanSnapshotNativePort {
            override fun install(payload: String): String = error("install must not run")
            override fun status(): String = """{"installed":false}"""
            override fun clear() = Unit
        }
        val fixture = fixture(
            telemetry = AndroidRuntimeMonitorTelemetryOwner(poisonProcess = {}),
            connectProbe = { error("probe must not run") },
            routePlanSnapshotCore = AndroidRuntimeRoutePlanSnapshotPort {
                throw AndroidControlV1OperationException(
                    code = ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
                    origin = ErrorOrigin.ERROR_ORIGIN_CORE,
                    message = "no eligible path",
                    violations = listOf(
                        FieldViolation.newBuilder()
                            .setField("build_route_plan_snapshot.candidates")
                            .setDescription("no eligible path")
                            .build(),
                    ),
                )
            },
            routePlanSnapshotInstaller = AndroidMihomoRoutePlanSnapshotInstaller(native),
        )

        fixture.monitor.start()

        awaitCondition {
            fixture.monitor.statusSnapshot().adaptiveRoutePlanRefreshState ==
                AndroidRoutePlanRefreshState.NoEligiblePath
        }
        assertTrue(fixture.monitor.active)
        assertEquals(emptyList<String>(), fixture.connectionFailures)
        fixture.monitor.stop()
    }

    @Test
    fun `accepted metric evidence installs the next route snapshot without YAML reload`() {
        val profileID = "profile-telemetry-isolation"
        val lineage = "s1:${"8".repeat(32)}"
        val path = AndroidRuntimePath("proxy_group", "Proxy")
        val currentGeneration = AtomicInteger(1)
        fun version(generation: Long) = AndroidCoreStateVersion(lineage, generation)
        fun snapshot(generation: Long) = AndroidRuntimeSnapshot(
            profileID = profileID,
            stateVersion = version(generation),
            policy = AndroidRuntimePolicySnapshot(
                enabled = true,
                candidatePaths = listOf(path),
                strategy = "balanced",
                logLevel = "info",
                cacheTTLSeconds = 60L,
                suspectThreshold = 2L,
                probeTimeoutMS = 5_000L,
                probeExpected = "auto",
                bandwidthBytes = 0L,
            ),
            availablePaths = listOf(path),
            rules = emptyList(),
            decisionCaches = emptyList(),
        )
        fun expectation(generation: Long): AndroidRoutePlanSnapshotExpectation {
            val content = if (generation == 1L) "a" else "e"
            return AndroidRoutePlanSnapshotExpectation(
                androidNetworkGeneration = 0L,
                networkGeneration = 1L,
                generation = generation,
                contentSHA256 = "sha256:${content.repeat(64)}",
                profileID = profileID,
                graphSHA256 = "sha256:${"b".repeat(64)}",
                policySHA256 = "sha256:${"c".repeat(64)}",
                networkContextID = "unobserved:test",
                planCount = 1,
                droppedPlanCount = 0,
            )
        }
        val installed = AtomicReference<AndroidRoutePlanSnapshotExpectation?>()
        val native = object : AndroidMihomoRoutePlanSnapshotNativePort {
            override fun install(payload: String): String {
                val next = expectation(payload.toLong())
                installed.set(next)
                return """{"content_sha256":"${next.contentSHA256}","disposition":"installed","generation":${next.generation},"plan_count":1}"""
            }

            override fun status(): String {
                val value = installed.get() ?: return """{"installed":false}"""
                return """{
                  "installed":true,
              "valid_until_unix_ms":4102444800000,
                  "android_network_generation":${value.androidNetworkGeneration},
                  "network_generation":${value.networkGeneration},
                  "generation":${value.generation},
                  "content_sha256":"${value.contentSHA256}",
                  "default_plan":{"confidence_bps":0,"constraint_class":"fallback","constraint_source":"profile_fallback","eligible_candidate_count":1,"enforcement_mode":"enforce","hedge_delay_ms":0,"primary":{"name":"Proxy","type":"proxy_group"},"reason_code":"only_eligible_path","valid_until_unix_ms":4102444800000},
                  "profile_id":"${value.profileID}",
                  "profile_content_sha256":"sha256:${"d".repeat(64)}",
                  "graph_sha256":"${value.graphSHA256}",
                  "policy_sha256":"${value.policySHA256}",
                  "network_context_id":"${value.networkContextID}",
                  "plan_count":${value.planCount},
                  "dropped_plan_count":${value.droppedPlanCount},
                  "source_plan_count":${value.planCount + value.droppedPlanCount}
                }"""
            }

            override fun clear() = Unit
        }
        val builtGenerations = Collections.synchronizedList(mutableListOf<Long>())
        val core = AndroidRuntimeRoutePlanSnapshotPort { runtime ->
            builtGenerations += runtime.stateVersion.generation
            AndroidCoreRoutePlanSnapshot(
                canonicalPayload = runtime.stateVersion.generation.toString(),
                expectation = expectation(runtime.stateVersion.generation),
                sourceStateVersion = runtime.stateVersion,
                planningNetworkContext = null,
            )
        }
        val evidence = object : AndroidRuntimeEvidencePort {
            override fun reportMetricSamples(
                provenance: AndroidRuntimeEvidenceProvenance,
                samples: List<MetricSample>,
            ): AndroidMetricSampleReportReceipt {
                currentGeneration.set(2)
                return AndroidMetricSampleReportReceipt(
                    batchID = "metrics-${samples.size}",
                    counts = AndroidRuntimeEvidenceCounts(samples.size, 0, 0),
                    commitEvidence = AndroidMetricSampleCommitEvidence(
                        profileID = provenance.profileID,
                        stateVersion = version(2L),
                        executableRouteChanged = false,
                        committedUnixSeconds = null,
                        nextDecisionExpiryUnixSeconds = null,
                    ),
                )
            }

            override fun reportRuntimeObservations(
                provenance: AndroidRuntimeEvidenceProvenance,
                observations: List<RuntimeObservation>,
            ) = AndroidRuntimeObservationReportReceipt(
                batchID = "observations-${observations.size}",
                counts = AndroidRuntimeEvidenceCounts(observations.size, 0, 0),
                stateVersion = version(currentGeneration.get().toLong()),
            )
        }
        val telemetry = AndroidRuntimeMonitorTelemetryOwner(poisonProcess = {})
        val fixture = fixture(
            telemetry = telemetry,
            paths = listOf(path),
            runtimeEvidencePort = evidence,
            runtimeSnapshotProvider = AndroidRuntimeSnapshotProvider {
                snapshot(currentGeneration.get().toLong())
            },
            policyLogLevel = "info",
            expiryWake = AndroidMetricSampleExpiryWakePort {},
            connectProbe = { error("probe must not run") },
            routePlanSnapshotCore = core,
            routePlanSnapshotInstaller = AndroidMihomoRoutePlanSnapshotInstaller(native),
        )

        fixture.monitor.start()
        awaitCondition {
            installed.get()?.generation == 1L && telemetry.snapshot().activeTasks.isEmpty()
        }
        fixture.monitor.writeConnectionSnapshots(
            listOf(nonSuspectClosure("cdn.example.com", "connection-success", 1_000L)),
        )
        awaitCondition(
            predicate = {
                installed.get()?.generation == 2L && telemetry.snapshot().activeTasks.isEmpty()
            },
            detail = {
                "installed=${installed.get()} built=$builtGenerations " +
                    "status=${fixture.monitor.statusSnapshot()} generation=${currentGeneration.get()} " +
                    "telemetry=${telemetry.snapshot()}"
            },
        )

        assertEquals(listOf(1L, 2L), builtGenerations)
        assertEquals(1L, fixture.monitor.statusSnapshot().metricReports)
        assertEquals(0L, fixture.monitor.statusSnapshot().snapshotStages)
        assertEquals(0L, fixture.monitor.statusSnapshot().reportFailures)
        assertTrue(fixture.monitor.active)
        fixture.monitor.stop()
    }

    @Test
    fun `observation commit and planning conflict both refresh stale snapshots`() {
        val lineage = "s1:${"8".repeat(32)}"
        val currentGeneration = AtomicInteger(1)
        val snapshotReads = Collections.synchronizedList(mutableListOf<Long>())
        val plannedGenerations = Collections.synchronizedList(mutableListOf<Long>())
        val planningAttempts = AtomicInteger(0)
        val path = AndroidRuntimePath("proxy_group", "Proxy")
        fun version(generation: Long) = AndroidCoreStateVersion(lineage, generation)
        fun snapshot(generation: Long) = AndroidRuntimeSnapshot(
            profileID = "profile-telemetry-isolation",
            stateVersion = version(generation),
            policy = AndroidRuntimePolicySnapshot(
                enabled = true,
                candidatePaths = listOf(path),
                strategy = "balanced",
                logLevel = "error",
                cacheTTLSeconds = 60L,
                suspectThreshold = 2L,
                probeTimeoutMS = 5_000L,
                probeExpected = "auto",
                bandwidthBytes = 0L,
            ),
            availablePaths = listOf(path),
            rules = emptyList(),
            decisionCaches = emptyList(),
        )
        val evidence = object : AndroidRuntimeEvidencePort {
            override fun reportMetricSamples(
                profileID: String,
                samples: List<MetricSample>,
            ) = metricReceipt(profileID, version(currentGeneration.get().toLong()), samples.size)

            override fun reportRuntimeObservations(
                profileID: String,
                observations: List<RuntimeObservation>,
            ): AndroidRuntimeObservationReportReceipt {
                currentGeneration.set(2)
                return observationReceipt(version(2L), observations.size)
            }
        }
        val planner = AndroidRuntimePathPlanningPort { runtime, _ ->
            val generation = checkNotNull(runtime).stateVersion.generation
            plannedGenerations += generation
            if (planningAttempts.getAndIncrement() == 0) {
                check(generation == 2L) { "first planner attempt received generation $generation" }
                currentGeneration.set(3)
                throw AndroidControlV1OperationException(
                    code = ErrorCode.ERROR_CODE_CONFLICT,
                    origin = ErrorOrigin.ERROR_ORIGIN_CORE,
                    message = "runtime planning Core state changed; refresh and retry",
                    retryable = true,
                    violations = listOf(
                        FieldViolation.newBuilder()
                            .setField("plan_runtime_paths.context.expected_state_version")
                            .setDescription("injected concurrent telemetry commit")
                            .build(),
                    ),
                )
            }
            check(generation == 3L) { "retried planner received stale generation $generation" }
            RuntimePathPlanDecision(
                selection = RuntimePathSelection(
                    paths = listOf(path),
                    source = RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY,
                ),
                matchKey = RuntimeMatchKey("DOMAIN-SUFFIX", "example.com"),
                probePolicy = RuntimeProbePolicy(
                    enabled = true,
                    logLevel = "error",
                    suspectThreshold = 2,
                    probeTimeoutMS = 5_000,
                    probeExpected = "auto",
                ),
                routePlan = null,
                networkContext = null,
            )
        }
        val telemetry = AndroidRuntimeMonitorTelemetryOwner(poisonProcess = {})
        val fixture = fixture(
            telemetry = telemetry,
            runtimeEvidencePort = evidence,
            runtimeSnapshotProvider = AndroidRuntimeSnapshotProvider {
                val generation = currentGeneration.get().toLong()
                snapshotReads += generation
                snapshot(generation)
            },
            runtimePathPlanner = planner,
            connectProbe = { error("non-suspect connection must not schedule a probe") },
        )

        fixture.monitor.start()
        fixture.monitor.writeConnectionSnapshots(
            listOf(nonSuspectClosure("fresh.example.com", "fresh-observation", 1_000L)),
        )
        awaitCondition {
            fixture.monitor.statusSnapshot().observationReports == 1L &&
                telemetry.snapshot().activeTasks.isEmpty()
        }

        assertEquals(listOf(1L, 2L, 3L), snapshotReads)
        assertEquals(listOf(2L, 3L, 3L), plannedGenerations)
        assertEquals(0L, fixture.monitor.statusSnapshot().reportFailures)
        fixture.monitor.stop()
    }

    @Test
    fun `snapshot build failure degrades telemetry without disconnecting VPN`() {
        val native = object : AndroidMihomoRoutePlanSnapshotNativePort {
            override fun install(payload: String): String = error("install must not run")
            override fun status(): String = """{"installed":false}"""
            override fun clear() = Unit
        }
        val fixture = fixture(
            telemetry = AndroidRuntimeMonitorTelemetryOwner(poisonProcess = {}),
            connectProbe = { error("probe must not run") },
            routePlanSnapshotCore = AndroidRuntimeRoutePlanSnapshotPort {
                error("injected snapshot build failure")
            },
            routePlanSnapshotInstaller = AndroidMihomoRoutePlanSnapshotInstaller(native),
        )

        fixture.monitor.start()

        awaitCondition {
            fixture.monitor.statusSnapshot().lastError.contains("snapshot build failure")
        }
        assertTrue(fixture.monitor.active)
        assertEquals(
            AndroidRoutePlanRefreshState.Failed,
            fixture.monitor.statusSnapshot().adaptiveRoutePlanRefreshState,
        )
        assertEquals(0, fixture.client.disconnectCalls.get())
        assertEquals(emptyList<String>(), fixture.connectionFailures)
        fixture.monitor.stop()
    }

    @Test
    fun `telemetry attachment rejection does not block the VPN monitor`() {
        val fixture = fixture(
            telemetry = RejectingTelemetryIsolationOwner,
            connectProbe = { error("probe must not run without telemetry") },
        )

        fixture.monitor.start()

        val status = fixture.monitor.statusSnapshot()
        assertTrue(fixture.monitor.active)
        assertEquals(AndroidRuntimeMonitorConnectionState.Connected, status.connectionState)
        assertEquals(1L, status.reportFailures)
        assertTrue(status.lastError.contains("telemetry attachment rejected"))
        assertEquals(emptyList<String>(), fixture.connectionFailures)
        fixture.monitor.stop()
    }

    @Test
    fun `telemetry poison during stop does not block VPN shutdown`() {
        val fixture = fixture(
            telemetry = PoisonedStopTelemetryIsolationOwner(),
            connectProbe = { error("probe must not run without connection snapshots") },
        )

        fixture.monitor.start()
        fixture.monitor.stop()

        val status = fixture.monitor.statusSnapshot()
        assertEquals(AndroidRuntimeMonitorConnectionState.Stopped, status.connectionState)
        assertEquals(1, fixture.client.disconnectCalls.get())
        assertEquals(emptyList<String>(), fixture.connectionFailures)
        assertEquals(1L, status.reportFailures)
        assertTrue(status.lastError.contains("telemetry stop degraded"))
    }

    @Test
    fun `probe deadline degrades telemetry without disconnecting the VPN monitor`() {
        val probeEntered = CountDownLatch(1)
        val releaseProbe = CountDownLatch(1)
        val telemetry = AndroidRuntimeMonitorTelemetryOwner(
            eventRunningTimeoutMs = 2_000L,
            probeRunningTimeoutMs = 100L,
            poisonProcess = {},
        )
        val fixture = fixture(
            telemetry = telemetry,
            connectProbe = { request ->
                probeEntered.countDown()
                awaitIgnoringInterrupt(releaseProbe)
                request.tags.map { tag ->
                    MihomoConnectProbeResult(
                        tag = tag,
                        success = false,
                        latencyMS = 100L,
                        failure = MihomoConnectProbeFailure.Timeout,
                    )
                }
            },
        )

        fixture.monitor.start()
        fixture.monitor.writeConnectionSnapshots(suspectClosures())

        assertTrue(probeEntered.await(5, TimeUnit.SECONDS))
        awaitCondition {
            telemetry.snapshot().runningTimeoutCount == 1L &&
                fixture.monitor.statusSnapshot().lastError.contains("probe:")
        }
        val status = fixture.monitor.statusSnapshot()
        assertTrue(fixture.monitor.active)
        assertEquals(AndroidRuntimeMonitorConnectionState.Connected, status.connectionState)
        assertEquals(0, fixture.client.disconnectCalls.get())
        assertEquals(emptyList<String>(), fixture.connectionFailures)
        assertTrue(status.lastError.contains("probe:"))
        assertEquals(1L, telemetry.snapshot().runningTimeoutCount)
        assertTrue(telemetry.snapshot().currentLease != null)

        releaseProbe.countDown()
        fixture.monitor.stop()
    }

    @Test
    fun `event deadline releases exact drain and successor events continue`() {
        val firstReportEntered = CountDownLatch(1)
        val releaseFirstReport = CountDownLatch(1)
        val reportCalls = AtomicInteger()
        val version = AndroidCoreStateVersion("s1:${"8".repeat(32)}", 1L)
        val evidence = object : AndroidRuntimeEvidencePort {
            override fun reportMetricSamples(
                profileID: String,
                samples: List<MetricSample>,
            ) = metricReceipt(profileID, version, samples.size)

            override fun reportRuntimeObservations(
                profileID: String,
                observations: List<RuntimeObservation>,
            ): AndroidRuntimeObservationReportReceipt {
                if (reportCalls.incrementAndGet() == 1) {
                    firstReportEntered.countDown()
                    awaitIgnoringInterrupt(releaseFirstReport)
                }
                return observationReceipt(version, observations.size)
            }
        }
        val telemetry = AndroidRuntimeMonitorTelemetryOwner(
            eventRunningTimeoutMs = 100L,
            probeRunningTimeoutMs = 2_000L,
            poisonProcess = {},
        )
        val fixture = fixture(
            telemetry = telemetry,
            runtimeEvidencePort = evidence,
            connectProbe = { error("non-suspect events must not schedule a probe") },
        )

        fixture.monitor.start()
        fixture.monitor.writeConnectionSnapshots(
            listOf(nonSuspectClosure("first.example.com", "event-first", 1_000L)),
        )

        assertTrue(firstReportEntered.await(5, TimeUnit.SECONDS))
        awaitCondition {
            telemetry.snapshot().runningTimeoutCount == 1L &&
                fixture.monitor.statusSnapshot().lastError.contains("event:")
        }
        assertTrue(fixture.monitor.active)
        assertEquals(0, fixture.client.disconnectCalls.get())
        assertEquals(emptyList<String>(), fixture.connectionFailures)

        fixture.monitor.writeConnectionSnapshots(
            listOf(nonSuspectClosure("second.example.com", "event-second", 2_000L)),
        )
        awaitCondition {
            reportCalls.get() >= 2 &&
                fixture.monitor.statusSnapshot().observationReports >= 1L
        }
        assertTrue(fixture.monitor.active)

        releaseFirstReport.countDown()
        awaitCondition { telemetry.snapshot().lateCompletionCount >= 1L }
        fixture.monitor.stop()
    }

    @Test
    fun `automatic probe uses only primary and secondary in one connect-only batch`() {
        val requests = Collections.synchronizedList(mutableListOf<MihomoConnectProbeRequest>())
        val telemetry = AndroidRuntimeMonitorTelemetryOwner(
            eventRunningTimeoutMs = 2_000L,
            probeRunningTimeoutMs = 35_000L,
            poisonProcess = {},
        )
        val fixture = fixture(
            telemetry = telemetry,
            paths = (1..12).map { AndroidRuntimePath("proxy_group", "path-$it") },
            connectProbe = { request ->
                requests += request
                request.tags.map { tag ->
                    MihomoConnectProbeResult(
                        tag = tag,
                        success = false,
                        latencyMS = request.timeoutMS.toLong(),
                        failure = MihomoConnectProbeFailure.Timeout,
                    )
                }
            },
        )

        fixture.monitor.start()
        fixture.monitor.writeConnectionSnapshots(suspectClosures())

        awaitCondition {
                fixture.monitor.statusSnapshot().probeRun == 1L &&
                telemetry.snapshot().activeTasks.isEmpty() &&
                requests.isNotEmpty()
        }
        assertEquals(listOf("path-1", "path-2"), requests.single().tags)
        assertEquals(5_000, requests.single().timeoutMS)
        assertEquals("cdn-b.example.com", requests.single().host)
        assertEquals(443, requests.single().port)
        assertEquals(1L, fixture.monitor.statusSnapshot().probeQueued)
        assertTrue(fixture.monitor.active)
        assertEquals(0L, telemetry.snapshot().runningTimeoutCount)

        fixture.monitor.stop()
    }

    @Test
    fun `quiet snapshot expiry retries failed refresh and fences stopped or replaced callbacks`() {
        val now = AtomicLong(1L)
        val deadlines = TestRoutePlanSnapshotDeadlines()
        val builds = AtomicInteger(0)
        val installs = AtomicInteger(0)
        val activeHash = AtomicReference("sha256:${"a".repeat(64)}")
        val validUntil = AtomicLong(100L)
        val native = object : AndroidMihomoRoutePlanSnapshotNativePort {
            override fun install(payload: String): String {
                activeHash.set(payload)
                installs.incrementAndGet()
                return """{"content_sha256":"$payload","disposition":"installed","generation":1,"plan_count":1}"""
            }
            override fun status(): String = """{
                "installed":true,"valid_until_unix_ms":${validUntil.get()},
                "android_network_generation":0,"network_generation":1,"generation":1,
                "content_sha256":"${activeHash.get()}",
                "default_plan":{"confidence_bps":0,"constraint_class":"fallback","constraint_source":"profile_fallback","eligible_candidate_count":1,"enforcement_mode":"enforce","hedge_delay_ms":0,"primary":{"name":"","type":"direct"},"reason_code":"only_eligible_path","valid_until_unix_ms":4102444800000},
                "profile_id":"profile-telemetry-isolation","profile_content_sha256":"sha256:${"d".repeat(64)}",
                "graph_sha256":"sha256:${"b".repeat(64)}","policy_sha256":"sha256:${"c".repeat(64)}",
                "network_context_id":"unobserved:test","plan_count":1,"dropped_plan_count":0,"source_plan_count":1
            }"""
            override fun clear() = Unit
        }
        val core = AndroidRuntimeRoutePlanSnapshotPort { snapshot ->
            val build = builds.incrementAndGet()
            if (build == 2) error("transient expiry refresh failure")
            val hash = "sha256:${if (build == 1) "a".repeat(64) else "e".repeat(64)}"
            validUntil.set(now.get() + 99L)
            AndroidCoreRoutePlanSnapshot(
                canonicalPayload = hash,
                expectation = AndroidRoutePlanSnapshotExpectation(
                    androidNetworkGeneration = 0L, networkGeneration = 1L,
                    generation = snapshot.stateVersion.generation, contentSHA256 = hash,
                    profileID = snapshot.profileID, graphSHA256 = "sha256:${"b".repeat(64)}",
                    policySHA256 = "sha256:${"c".repeat(64)}", networkContextID = "unobserved:test",
                    planCount = 1, droppedPlanCount = 0,
                ),
                sourceStateVersion = snapshot.stateVersion,
                planningNetworkContext = null,
            )
        }
        val telemetry = AndroidRuntimeMonitorTelemetryOwner(poisonProcess = {})
        val fixture = fixture(
            telemetry = telemetry, connectProbe = { error("probe must not run") },
            routePlanSnapshotCore = core,
            routePlanSnapshotInstaller = AndroidMihomoRoutePlanSnapshotInstaller(native),
            routePlanDeadlines = deadlines, nowMs = now::get,
        )
        fixture.monitor.start()
        awaitCondition { builds.get() == 1 && telemetry.snapshot().activeTasks.isEmpty() }
        val oldDeadline = deadlines.latest
        assertEquals(99L, oldDeadline.delayMs)
        val busyStarted = CountDownLatch(1)
        val releaseBusy = CountDownLatch(1)
        telemetry.admit(
            lease = requireNotNull(telemetry.snapshot().currentLease),
            kind = AndroidRuntimeMonitorTelemetryKind.Event,
            coalesceKey = "route-plan-snapshot-install",
            onTerminal = {},
            action = { busyStarted.countDown(); releaseBusy.await(); true },
        )
        assertTrue(busyStarted.await(5L, TimeUnit.SECONDS))
        try {
            now.set(100L)
            oldDeadline.action()
            assertEquals(1, builds.get())
            assertEquals(1_000L, deadlines.latest.delayMs)
            assertEquals(1, deadlines.pendingCount)
        } finally {
            releaseBusy.countDown()
        }
        awaitCondition { telemetry.snapshot().activeTasks.isEmpty() }
        now.set(1_100L)
        deadlines.latest.action()
        awaitCondition { builds.get() == 2 && telemetry.snapshot().activeTasks.isEmpty() }
        assertEquals(AndroidRoutePlanRefreshState.Failed, fixture.monitor.statusSnapshot().adaptiveRoutePlanRefreshState)
        assertEquals(2_000L, deadlines.latest.delayMs)
        now.set(3_100L)
        deadlines.latest.action()
        awaitCondition { builds.get() == 3 && telemetry.snapshot().activeTasks.isEmpty() }
        assertEquals(2, installs.get())
        assertEquals(AndroidRoutePlanRefreshState.Ready, fixture.monitor.statusSnapshot().adaptiveRoutePlanRefreshState)
        oldDeadline.action()
        assertEquals(3, builds.get())
        val stopDeadline = deadlines.latest
        fixture.monitor.stop()
        stopDeadline.action()
        assertEquals(3, builds.get())
        assertEquals(0, deadlines.pendingCount)
    }

    private fun fixture(
        telemetry: AndroidRuntimeMonitorTelemetryOwnerPort,
        smartRouting: Boolean = true,
        paths: List<AndroidRuntimePath> =
            listOf(AndroidRuntimePath("proxy_group", "Proxy")),
        runtimeEvidencePort: AndroidRuntimeEvidencePort? = null,
        runtimeSnapshotProvider: AndroidRuntimeSnapshotProvider? = null,
        policyLogLevel: String = "error",
        expiryWake: AndroidMetricSampleExpiryWakePort = AndroidMetricSampleExpiryWakePort {
            error("unchanged metric evidence must not schedule an expiry wake")
        },
        connectProbe: (MihomoConnectProbeRequest) -> List<MihomoConnectProbeResult>,
        routePlanSnapshotCore: AndroidRuntimeRoutePlanSnapshotPort? = null,
        routePlanSnapshotInstaller: AndroidMihomoRoutePlanSnapshotInstaller? = null,
        runtimePathPlanner: AndroidRuntimePathPlanningPort? = null,
        routePlanDeadlines: AndroidRuntimeMonitorTelemetryDeadlinePort = TestRoutePlanSnapshotDeadlines(),
        nowMs: () -> Long = System::currentTimeMillis,
    ): Fixture {
        val client = TelemetryIsolationCommandClient()
        val connectionFailures = Collections.synchronizedList(mutableListOf<String>())
        val profileID = "profile-telemetry-isolation"
        val version = AndroidCoreStateVersion("s1:${"8".repeat(32)}", 1L)
        val policy = RuntimeProbePolicy(
            enabled = true,
            logLevel = policyLogLevel,
            suspectThreshold = 2,
            probeTimeoutMS = 5_000,
            probeExpected = "auto",
        )
        val networkContext = AndroidRoutingNetworkContext(
            androidNetworkGeneration = 1L,
            revision = 1L,
            transport = AndroidRoutingNetworkTransport.WIFI,
            metered = false,
            ipv4Available = true,
            ipv6Available = false,
            dnsEpoch = 1L,
            routeEpoch = 1L,
        )
        val runtimeSnapshot = AndroidRuntimeSnapshot(
            profileID = profileID,
            stateVersion = version,
            policy = AndroidRuntimePolicySnapshot(
                enabled = true,
                candidatePaths = paths,
                strategy = "balanced",
                logLevel = policyLogLevel,
                cacheTTLSeconds = 60L,
                suspectThreshold = 2L,
                probeTimeoutMS = 5_000L,
                probeExpected = "auto",
                bandwidthBytes = 0L,
            ),
            availablePaths = paths,
            rules = emptyList(),
            decisionCaches = emptyList(),
        )
        val evidence = object : AndroidRuntimeEvidencePort {
            override fun reportMetricSamples(
                profileID: String,
                samples: List<MetricSample>,
            ) = AndroidMetricSampleReportReceipt(
                batchID = "metrics-${samples.size}",
                counts = AndroidRuntimeEvidenceCounts(samples.size, 0, 0),
                commitEvidence = AndroidMetricSampleCommitEvidence(
                    profileID = profileID,
                    stateVersion = version,
                    executableRouteChanged = false,
                    committedUnixSeconds = null,
                    nextDecisionExpiryUnixSeconds = null,
                ),
            )

            override fun reportRuntimeObservations(
                profileID: String,
                observations: List<RuntimeObservation>,
            ) = AndroidRuntimeObservationReportReceipt(
                batchID = "observations-${observations.size}",
                counts = AndroidRuntimeEvidenceCounts(observations.size, 0, 0),
                stateVersion = version,
            )
        }
        lateinit var handler: RuntimeConnectionSnapshotHandler
        val sessionRef = AndroidTunnelSessionRef("9".repeat(64), 1L)
        val artifactOwner = exactRuntimeTestOwner(
            sessionRef = sessionRef,
            smartRouting = smartRouting,
        )
        val monitor = RuntimeConnectionMonitor(
            profileID = profileID,
            sessionRef = sessionRef,
            artifactOwner = artifactOwner,
            onConnectionFailed = connectionFailures::add,
            runtimeEvidencePort = runtimeEvidencePort ?: evidence,
            snapshotSink = AndroidCoreRuntimeSnapshotSink {
                error("unchanged metric evidence must not stage a Host snapshot")
            },
            expiryWake = expiryWake,
            commandClientFactory = RuntimeCommandClientFactory { received ->
                handler = received
                object : RuntimeCommandClientConnection {
                    override fun connect() {
                        client.connectCalls.incrementAndGet()
                        handler.connected()
                    }

                    override fun disconnect() {
                        client.disconnectCalls.incrementAndGet()
                    }
                }
            },
            connectionOwner = TelemetryIsolationConnectionOwner,
            telemetryOwner = telemetry,
            runtimeSnapshotProvider = runtimeSnapshotProvider
                ?: AndroidRuntimeSnapshotProvider { runtimeSnapshot },
            runtimePathPlanner = runtimePathPlanner ?: AndroidRuntimePathPlanningPort { _, _ ->
                val primary = paths.first()
                val secondary = paths.getOrNull(1)
                RuntimePathPlanDecision(
                    selection = RuntimePathSelection(
                        paths = paths,
                        source = RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY,
                    ),
                    matchKey = RuntimeMatchKey("DOMAIN-SUFFIX", "example.com"),
                    probePolicy = policy,
                    routePlan = RuntimeRoutePlanEvidence(
                        primary = primary,
                        secondary = secondary,
                        hedgeDelayMS = if (secondary == null) 0L else 250L,
                        confidenceBPS = 0L,
                        reasonCode = app.netpilot.contract.v1.RoutePlanReasonCode
                            .ROUTE_PLAN_REASON_CODE_HIGHEST_WEIGHTED_SCORE,
                        validUntilUnixMS = Long.MAX_VALUE,
                        generation = 1L,
                        graphGeneration = 1L,
                        graphSHA256 = "sha256:${"a".repeat(64)}",
                        policySHA256 = "sha256:${"b".repeat(64)}",
                        eligibleCandidateCount = paths.size.toLong(),
                        networkContextID = "network:test-context",
                    ),
                    networkContext = networkContext,
                )
            },
            connectProbe = connectProbe,
            routePlanSnapshotCore = routePlanSnapshotCore,
            routePlanSnapshotInstaller = routePlanSnapshotInstaller,
            routePlanNetworkContextProvider = { null },
            routePlanDeadlines = routePlanDeadlines,
            nowMs = nowMs,
            logWarning = {},
            logError = { _, _ -> },
        )
        return Fixture(monitor, client, connectionFailures)
    }

    private fun suspectClosures() = listOf(
        suspectClosure("cdn-a.example.com", "connection-a", 1_000L),
        suspectClosure("cdn-b.example.com", "connection-b", 2_000L),
    )

    private fun nonSuspectClosure(
        host: String,
        id: String,
        createdAt: Long,
    ) = suspectClosure(host, id, createdAt).copy(
        download = 2_048L,
    )

    private fun suspectClosure(
        host: String,
        id: String,
        createdAt: Long,
    ) = RuntimeConnectionSnapshot(
        id = id,
        state = "closed",
        closed = true,
        host = host,
        destination = "$host:443",
        rule = "DOMAIN-SUFFIX,example.com",
        outbound = "Proxy",
        outboundType = "proxy",
        chain = listOf("Proxy"),
        upload = 1_024L,
        download = 0L,
        createdAt = createdAt,
        closedAt = createdAt + 100L,
        destinationPort = 443,
        routeResolutionKind = "profile_fallback",
        routeResolutionMode = "rule",
        routeOriginalAdapter = "Proxy",
        routeRuleFingerprint = "sha256:${"d".repeat(64)}",
        network = "tcp",
    )

    private fun awaitCondition(
        detail: () -> String = { "condition did not settle" },
        predicate: () -> Boolean,
    ) {
        val deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(5)
        while (!predicate() && System.nanoTime() < deadline) {
            Thread.yield()
        }
        assertTrue(detail(), predicate())
    }

    private fun awaitIgnoringInterrupt(latch: CountDownLatch) {
        var interrupted = false
        while (true) {
            try {
                latch.await()
                break
            } catch (_: InterruptedException) {
                interrupted = true
            }
        }
        if (interrupted) Thread.currentThread().interrupt()
    }

    private fun metricReceipt(
        profileID: String,
        version: AndroidCoreStateVersion,
        count: Int,
    ) = AndroidMetricSampleReportReceipt(
        batchID = "metrics-$count",
        counts = AndroidRuntimeEvidenceCounts(count, 0, 0),
        commitEvidence = AndroidMetricSampleCommitEvidence(
            profileID = profileID,
            stateVersion = version,
            executableRouteChanged = false,
            committedUnixSeconds = null,
            nextDecisionExpiryUnixSeconds = null,
        ),
    )

    private fun observationReceipt(
        version: AndroidCoreStateVersion,
        count: Int,
    ) = AndroidRuntimeObservationReportReceipt(
        batchID = "observations-$count",
        counts = AndroidRuntimeEvidenceCounts(count, 0, 0),
        stateVersion = version,
    )

    private data class Fixture(
        val monitor: RuntimeConnectionMonitor,
        val client: TelemetryIsolationCommandClient,
        val connectionFailures: List<String>,
    )
}

private class TelemetryIsolationCommandClient {
    val connectCalls = AtomicInteger()
    val disconnectCalls = AtomicInteger()
}

private object TelemetryIsolationConnectionOwner : AndroidRuntimeMonitorConnectionOwnerPort {
    private val ticket = AndroidRuntimeMonitorConnectionTicket(1L)

    override fun launch(
        acceptTicket: (AndroidRuntimeMonitorConnectionTicket) -> Boolean,
        task: () -> Unit,
    ): AndroidRuntimeMonitorConnectionAdmission {
        check(acceptTicket(ticket))
        task()
        return AndroidRuntimeMonitorConnectionAdmission.Admitted(ticket)
    }

    override fun stop(
        ticket: AndroidRuntimeMonitorConnectionTicket,
        timeoutMs: Long,
    ) = AndroidRuntimeMonitorConnectionStopResult(
        AndroidRuntimeMonitorConnectionStopKind.Stopped,
        "telemetry isolation connection stopped",
    )

    override fun snapshot() = AndroidRuntimeMonitorConnectionOwnerSnapshot(
        activeGeneration = ticket.generation,
        taskCompleted = true,
        processPoisoned = false,
        poisonDetail = null,
    )
}

private object RejectingTelemetryIsolationOwner : AndroidRuntimeMonitorTelemetryOwnerPort {
    override fun attach(
        subject: AndroidRuntimeMonitorTelemetrySubject,
        acceptLease: (AndroidRuntimeMonitorTelemetryLease) -> Boolean,
    ) = AndroidRuntimeMonitorTelemetryAttachResult.Rejected(
        detail = "injected telemetry-only poison",
        processPoisoned = true,
    )

    override fun admit(
        lease: AndroidRuntimeMonitorTelemetryLease,
        kind: AndroidRuntimeMonitorTelemetryKind,
        coalesceKey: String,
        onTerminal: (AndroidRuntimeMonitorTelemetryTerminal) -> Unit,
        action: (AndroidRuntimeMonitorTelemetryClaim) -> Unit,
    ) = error("rejected telemetry owner cannot admit")

    override fun isCurrent(claim: AndroidRuntimeMonitorTelemetryClaim): Boolean = false

    override fun stop(
        lease: AndroidRuntimeMonitorTelemetryLease,
        timeoutMs: Long,
    ) = error("rejected telemetry owner cannot stop")

    override fun snapshot() = AndroidRuntimeMonitorTelemetryOwnerSnapshot(
        currentLease = null,
        activeTasks = emptyList(),
        processPoisoned = true,
        poisonDetail = "injected telemetry-only poison",
        acceptedCount = 0L,
        coalescedCount = 0L,
        rejectedCount = 1L,
        startTimeoutCount = 0L,
        runningTimeoutCount = 0L,
        lateCompletionCount = 0L,
        laneRotationCount = 0L,
        laneExhaustionCount = 1L,
    )
}

private class PoisonedStopTelemetryIsolationOwner : AndroidRuntimeMonitorTelemetryOwnerPort {
    private val lease = AndroidRuntimeMonitorTelemetryLease(
        generation = 1L,
        subject = AndroidRuntimeMonitorTelemetrySubject(
            profileID = "profile-telemetry-isolation",
            sessionRef = AndroidTunnelSessionRef("9".repeat(64), 1L),
        ),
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
    ) = error("poisoned-stop telemetry owner must not admit without connection snapshots")

    override fun isCurrent(claim: AndroidRuntimeMonitorTelemetryClaim): Boolean = false

    override fun stop(
        lease: AndroidRuntimeMonitorTelemetryLease,
        timeoutMs: Long,
    ): AndroidRuntimeMonitorTelemetryStopResult {
        check(lease == this.lease)
        return AndroidRuntimeMonitorTelemetryStopResult(
            kind = AndroidRuntimeMonitorTelemetryStopKind.Poisoned,
            detail = "injected telemetry-only lane exhaustion",
        )
    }

    override fun snapshot() = AndroidRuntimeMonitorTelemetryOwnerSnapshot(
        currentLease = lease,
        activeTasks = emptyList(),
        processPoisoned = true,
        poisonDetail = "injected telemetry-only lane exhaustion",
        acceptedCount = 0L,
        coalescedCount = 0L,
        rejectedCount = 0L,
        startTimeoutCount = 0L,
        runningTimeoutCount = 0L,
        lateCompletionCount = 0L,
        laneRotationCount = 0L,
        laneExhaustionCount = 1L,
    )
}

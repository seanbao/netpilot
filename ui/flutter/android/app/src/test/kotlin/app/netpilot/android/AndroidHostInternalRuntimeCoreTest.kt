package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.BuildRoutePlanSnapshotResponse
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.MetricSample
import app.netpilot.contract.v1.PathRef
import app.netpilot.contract.v1.PathType
import app.netpilot.contract.v1.PlanRuntimePathsResponse
import app.netpilot.contract.v1.ReportMetricSamplesResponse
import app.netpilot.contract.v1.ReportRuntimeObservationsResponse
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.ResponseEnvelope
import app.netpilot.contract.v1.RoutePlanReasonCode
import app.netpilot.contract.v1.RuntimeConfigResponse
import app.netpilot.contract.v1.RuntimeLogLevel
import app.netpilot.contract.v1.RuntimeMatchKind
import app.netpilot.contract.v1.RuntimeNetworkTransport
import app.netpilot.contract.v1.RuntimeObservation
import app.netpilot.contract.v1.RuntimePathMatchKey
import app.netpilot.contract.v1.RuntimePathPlanSource
import app.netpilot.contract.v1.RuntimeProbePolicySnapshot
import app.netpilot.contract.v1.SchemaMetadata
import app.netpilot.contract.v1.StructuredError
import com.google.protobuf.ByteString
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidHostInternalRuntimeCoreTest {
    @Test
    fun `uncertain metric retry reuses the exact envelope batch and evidence identities`() {
        val requests = mutableListOf<ByteArray>()
        var initialized = 0
        val ports = ports(
            exchange = { raw ->
                requests += raw.copyOf()
                if (requests.size == 1) error("transport outcome is unknown")
                val request = RequestEnvelope.parseFrom(raw)
                success(request, metricResponse(request)).toByteArray()
            },
            initialized = { initialized += 1 },
        )

        val receipt = ports.reportMetricSamples(
            exactRuntimeTestProvenance("profile-1"),
            listOf(metric("metric-0001")),
        )

        assertEquals(2, initialized)
        assertEquals(2, requests.size)
        assertArrayEquals(requests[0], requests[1])
        val first = RequestEnvelope.parseFrom(requests[0])
        val second = RequestEnvelope.parseFrom(requests[1])
        assertFalse(first.hasMutationRef())
        assertEquals("host-internal-test", first.requestId)
        assertEquals("batch-metric-test", first.execute.reportMetricSamples.evidenceBatchId)
        assertEquals("metric-0001", first.execute.reportMetricSamples.samplesList.single().id)
        assertEquals(first.execute.reportMetricSamples, second.execute.reportMetricSamples)
        assertEquals("batch-metric-test", receipt.batchID)
        assertEquals(AndroidRuntimeEvidenceCounts(1, 0, 0), receipt.counts)
        assertTrue(receipt.commitEvidence.executableRouteChanged)
        assertEquals(testCoreStateVersion(9), receipt.commitEvidence.stateVersion)
    }

    @Test
    fun `uncertain observation retry is bounded`() {
        var calls = 0
        val ports = ports(
            exchange = {
                calls += 1
                error("Core response was lost")
            },
            maxAttempts = 3,
        )

        assertThrows(IllegalStateException::class.java) {
            ports.reportRuntimeObservations(
                exactRuntimeTestProvenance("profile-1"),
                listOf(observation("observation-0001")),
            )
        }

        assertEquals(3, calls)
    }

    @Test
    fun `definitive typed Core failure is not retried`() {
        var calls = 0
        val ports = ports(
            exchange = { raw ->
                calls += 1
                val request = RequestEnvelope.parseFrom(raw)
                errorResponse(request, retryable = false).toByteArray()
            },
            maxAttempts = 3,
        )

        val failure = assertThrows(AndroidControlV1OperationException::class.java) {
            ports.reportRuntimeObservations(
                exactRuntimeTestProvenance("profile-1"),
                listOf(observation("observation-0001")),
            )
        }

        assertEquals(1, calls)
        assertEquals(ErrorCode.ERROR_CODE_FAILED_PRECONDITION, failure.code)
        assertFalse(failure.retryable)
    }

    @Test
    fun `retryable typed Core failure replays identical bytes`() {
        val requests = mutableListOf<ByteArray>()
        val ports = ports(exchange = { raw ->
            requests += raw.copyOf()
            val request = RequestEnvelope.parseFrom(raw)
            if (requests.size == 1) {
                errorResponse(request, retryable = true).toByteArray()
            } else {
                success(request, observationResponse(request)).toByteArray()
            }
        })

        val receipt = ports.reportRuntimeObservations(
            exactRuntimeTestProvenance("profile-1"),
            listOf(observation("observation-0001")),
        )

        assertEquals(2, requests.size)
        assertArrayEquals(requests[0], requests[1])
        assertEquals("batch-observation-test", receipt.batchID)
    }

    @Test
    fun `received invariant failure is definitive and is not retried`() {
        var calls = 0
        val ports = ports(exchange = { raw ->
            calls += 1
            val request = RequestEnvelope.parseFrom(raw)
            val invalid = metricResponse(request).toBuilder()
                .setEvidenceBatchId("batch-metric-other")
                .build()
            success(request, invalid).toByteArray()
        }, maxAttempts = 3)

        assertThrows(IllegalArgumentException::class.java) {
            ports.reportMetricSamples(
                exactRuntimeTestProvenance("profile-1"),
                listOf(metric("metric-0001")),
            )
        }

        assertEquals(1, calls)
    }

    @Test
    fun `metric response rejects wrong batch counts profile and StateVersion witnesses`() {
        val corruptions = listOf<(ReportMetricSamplesResponse.Builder) -> Unit>(
            { it.evidenceBatchId = "batch-metric-other" },
            { it.acceptedCount = 0 },
            { it.runtimeConfig = it.runtimeConfig.toBuilder().setProfileId("profile-other").build() },
            {
                it.committedStateVersion = testCoreStateVersionProto(
                    generation = 9,
                    lineage = TEST_OTHER_CORE_LINEAGE,
                )
            },
            { it.clearCommittedUnixSeconds() },
            { it.nextDecisionExpiryUnixSeconds = COMMITTED_AT },
        )

        corruptions.forEachIndexed { index, corrupt ->
            val ports = ports(exchange = { raw ->
                val request = RequestEnvelope.parseFrom(raw)
                val response = metricResponse(request).toBuilder().also(corrupt).build()
                success(request, response).toByteArray()
            }, maxAttempts = 1)

            assertThrows("corruption $index must fail closed", RuntimeException::class.java) {
                ports.reportMetricSamples(
                    exactRuntimeTestProvenance("profile-1"),
                    listOf(metric("metric-$index")),
                )
            }
        }
    }

    @Test
    fun `observation response validates batch counts profile and StateVersion`() {
        val ports = ports(exchange = { raw ->
            val request = RequestEnvelope.parseFrom(raw)
            success(request, observationResponse(request)).toByteArray()
        })

        val receipt = ports.reportRuntimeObservations(
            exactRuntimeTestProvenance("profile-1"),
            listOf(observation("observation-0001")),
        )

        assertEquals("batch-observation-test", receipt.batchID)
        assertEquals(AndroidRuntimeEvidenceCounts(0, 0, 1), receipt.counts)
        assertEquals(testCoreStateVersion(9), receipt.stateVersion)
    }

    @Test
    @Suppress("DEPRECATION")
    fun `typed planner validates profile StateVersion source match and probe policy`() {
        lateinit var captured: RequestEnvelope
        val ports = ports(exchange = { raw ->
            captured = RequestEnvelope.parseFrom(raw)
            success(captured, planResponse(captured)).toByteArray()
        })

        val result = ports.plan(snapshot(), "api.example.com")

        val requestContext = captured.execute.planRuntimePaths.context
        assertFalse(captured.execute.planRuntimePaths.hasSnapshot())
        assertEquals("profile-1", requestContext.profileId)
        assertEquals(testCoreStateVersionProto(7), requestContext.expectedStateVersion)
        assertEquals(listOf(AndroidRuntimePath("direct")), result.selection.paths)
        assertEquals(RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY, result.selection.source)
        assertEquals(RuntimeMatchKey("DOMAIN", "api.example.com"), result.matchKey)
        assertEquals(RuntimeProbePolicy(true, "info", 3, 2_000, "204"), result.probePolicy)
        assertNotNull(result.routePlan)
        assertEquals(AndroidRuntimePath("direct"), result.routePlan?.primary)
        assertEquals(7L, result.routePlan?.generation)
        assertEquals(7L, result.routePlan?.graphGeneration)
    }

    @Test
    fun `uint64 graph generation with the high bit set remains valid on the JVM`() {
        val unsignedHighBit = Long.MIN_VALUE
        val planner = ports(exchange = { raw ->
            val request = RequestEnvelope.parseFrom(raw)
            val response = planResponse(request).toBuilder()
                .setGraphGeneration(unsignedHighBit)
                .build()
            success(request, response).toByteArray()
        })

        val planned = planner.plan(snapshot(), "api.example.com")

        assertEquals(unsignedHighBit, planned.routePlan?.graphGeneration)

        val networkContext = AndroidRoutingNetworkContext(
            androidNetworkGeneration = 4L,
            revision = 2L,
            transport = AndroidRoutingNetworkTransport.WIFI,
            metered = false,
            ipv4Available = true,
            ipv6Available = false,
            dnsEpoch = 2L,
            routeEpoch = 2L,
        )
        val snapshotBuilder = ports(
            networkContextProvider = { networkContext },
            exchange = { raw ->
                val request = RequestEnvelope.parseFrom(raw)
                val response = snapshotResponse(request).toBuilder()
                    .setGraphGeneration(unsignedHighBit)
                    .build()
                success(request, response).toByteArray()
            },
        )

        val built = snapshotBuilder.build(snapshot())

        assertEquals("sha256:" + "5".repeat(64), built.expectation.graphSHA256)
    }

    @Test
    fun `zero graph generation remains invalid for plans and snapshots`() {
        val planner = ports(
            exchange = { raw ->
                val request = RequestEnvelope.parseFrom(raw)
                val response = planResponse(request).toBuilder()
                    .setGraphGeneration(0L)
                    .build()
                success(request, response).toByteArray()
            },
            maxAttempts = 1,
        )
        assertThrows(RuntimeException::class.java) {
            planner.plan(snapshot(), "api.example.com")
        }

        val networkContext = AndroidRoutingNetworkContext(
            androidNetworkGeneration = 4L,
            revision = 2L,
            transport = AndroidRoutingNetworkTransport.WIFI,
            metered = false,
            ipv4Available = true,
            ipv6Available = false,
            dnsEpoch = 2L,
            routeEpoch = 2L,
        )
        val snapshotBuilder = ports(
            networkContextProvider = { networkContext },
            exchange = { raw ->
                val request = RequestEnvelope.parseFrom(raw)
                val response = snapshotResponse(request).toBuilder()
                    .setGraphGeneration(0L)
                    .build()
                success(request, response).toByteArray()
            },
            maxAttempts = 1,
        )
        assertThrows(RuntimeException::class.java) {
            snapshotBuilder.build(snapshot())
        }
    }

    @Test
    fun `typed planner publishes minimal network context without framework identity`() {
        lateinit var captured: RequestEnvelope
        val network = AndroidRoutingNetworkContext(
            androidNetworkGeneration = 12,
            revision = 4,
            transport = AndroidRoutingNetworkTransport.CELLULAR,
            metered = true,
            ipv4Available = true,
            ipv6Available = false,
            dnsEpoch = 4,
            routeEpoch = 4,
        )
        val ports = ports(
            exchange = { raw ->
                captured = RequestEnvelope.parseFrom(raw)
                success(captured, planResponse(captured)).toByteArray()
            },
            networkContextProvider = { network },
        )

        ports.plan(snapshot(), "api.example.com")

        val context = captured.execute.planRuntimePaths.context.networkContext
        assertEquals(12, context.androidNetworkGeneration)
        assertEquals(4, context.revision)
        assertTrue(context.metered)
        assertEquals(RuntimeNetworkTransport.RUNTIME_NETWORK_TRANSPORT_CELLULAR, context.transport)
    }

    @Test
    @Suppress("DEPRECATION")
    fun `typed planner sends only identity even when local policy projection is malformed`() {
        var calls = 0
        val ports = ports(exchange = { raw ->
            calls += 1
            val request = RequestEnvelope.parseFrom(raw)
            assertTrue(request.execute.planRuntimePaths.hasContext())
            assertFalse(request.execute.planRuntimePaths.hasSnapshot())
            success(request, planResponse(request)).toByteArray()
        })
        val valid = snapshot()
        val invalidSnapshots = listOf(
            valid.copy(policy = valid.policy.copy(candidatePaths = emptyList())),
            valid.copy(policy = valid.policy.copy(cacheTTLSeconds = 0)),
            valid.copy(policy = valid.policy.copy(suspectThreshold = 0)),
            valid.copy(policy = valid.policy.copy(probeTimeoutMS = 0)),
            valid.copy(policy = valid.policy.copy(bandwidthBytes = 0)),
            valid.copy(
                rules = listOf(
                    AndroidRuntimeRuleSnapshot(
                        id = "rule-invalid-ttl",
                        profileID = valid.profileID,
                        enabled = true,
                        kind = "MATCH",
                        value = "",
                        candidatePaths = listOf(AndroidRuntimePath("direct")),
                        strategy = "balanced",
                        cacheTTLSeconds = 0,
                        fixedPath = null,
                    ),
                ),
            ),
        )

        invalidSnapshots.forEach { invalid ->
            assertEquals(AndroidRuntimePath("direct"), ports.plan(invalid, "api.example.com").routePlan?.primary)
        }
        assertEquals(invalidSnapshots.size, calls)
    }

    @Test
    fun `snapshot free planner accepts an empty available-path result without identity evidence`() {
        val ports = ports(exchange = { raw ->
            val request = RequestEnvelope.parseFrom(raw)
            val response = PlanRuntimePathsResponse.newBuilder()
                .setSource(RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_AVAILABLE_PATHS)
                .setMatchKey(
                    RuntimePathMatchKey.newBuilder()
                        .setKind(RuntimeMatchKind.RUNTIME_MATCH_KIND_MATCH)
                        .setValue("MATCH"),
                )
                .setProbePolicy(
                    RuntimeProbePolicySnapshot.newBuilder()
                        .setLogLevel(RuntimeLogLevel.RUNTIME_LOG_LEVEL_INFO)
                        .setSuspectThreshold(3)
                        .setProbeTimeoutMs(2_000)
                        .setProbeExpected("204"),
                )
                .build()
            success(request, response).toByteArray()
        })

        val result = ports.plan(null, "")

        assertTrue(result.selection.paths.isEmpty())
        assertEquals(RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_AVAILABLE_PATHS, result.selection.source)
        assertEquals(RuntimeMatchKey("MATCH", "MATCH"), result.matchKey)
        assertNull(result.routePlan)
    }

    @Test
    fun `typed planner fails closed on invalid identity source match and probe policy`() {
        val corruptions = listOf<(PlanRuntimePathsResponse.Builder) -> Unit>(
            { it.profileId = "profile-other" },
            { it.sourceStateVersion = testCoreStateVersionProto(8) },
            { it.source = RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_UNSPECIFIED },
            {
                it.clearPaths().addPaths(
                    PathRef.newBuilder()
                        .setType(PathType.PATH_TYPE_NODE)
                        .setName("node-outside-snapshot"),
                )
            },
            { it.matchKey = it.matchKey.toBuilder().setKind(RuntimeMatchKind.RUNTIME_MATCH_KIND_UNSPECIFIED).build() },
            { it.clearMatchKey() },
            { it.probePolicy = it.probePolicy.toBuilder().setLogLevel(RuntimeLogLevel.RUNTIME_LOG_LEVEL_UNSPECIFIED).build() },
            { it.probePolicy = it.probePolicy.toBuilder().setSuspectThreshold(0).build() },
            { it.probePolicy = it.probePolicy.toBuilder().setProbeTimeoutMs(999).build() },
            { it.probePolicy = it.probePolicy.toBuilder().clearProbeExpected().build() },
            { it.clearPrimary() },
            { it.confidenceBps = 10_001 },
            { it.reasonCode = RoutePlanReasonCode.ROUTE_PLAN_REASON_CODE_UNSPECIFIED },
            { it.graphSha256 = "invalid" },
            { it.eligibleCandidateCount = 0 },
            { it.routePlanGeneration = 0 },
            { it.graphGeneration = 0 },
            { it.networkContextId = "" },
        )

        corruptions.forEachIndexed { index, corrupt ->
            val ports = ports(exchange = { raw ->
                val request = RequestEnvelope.parseFrom(raw)
                val response = planResponse(request).toBuilder().also(corrupt).build()
                success(request, response).toByteArray()
            }, maxAttempts = 1)

            assertThrows("corruption $index must fail closed", RuntimeException::class.java) {
                ports.plan(snapshot(), "api.example.com")
            }
        }
    }

    @Test
    fun `snapshot free planner rejects paths and non available-path sources`() {
        val corruptions = listOf<(PlanRuntimePathsResponse.Builder) -> Unit>(
            { it.addPaths(directPath()) },
            { it.source = RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY },
        )
        corruptions.forEachIndexed { index, corrupt ->
            val ports = ports(exchange = { raw ->
                val request = RequestEnvelope.parseFrom(raw)
                val response = PlanRuntimePathsResponse.newBuilder()
                    .setSource(RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_AVAILABLE_PATHS)
                    .setMatchKey(
                        RuntimePathMatchKey.newBuilder()
                            .setKind(RuntimeMatchKind.RUNTIME_MATCH_KIND_MATCH)
                            .setValue("MATCH"),
                    )
                    .setProbePolicy(
                        RuntimeProbePolicySnapshot.newBuilder()
                            .setLogLevel(RuntimeLogLevel.RUNTIME_LOG_LEVEL_INFO)
                            .setSuspectThreshold(3)
                            .setProbeTimeoutMs(2_000)
                            .setProbeExpected("204"),
                    )
                    .also(corrupt)
                    .build()
                success(request, response).toByteArray()
            }, maxAttempts = 1)

            assertThrows("corruption $index must fail closed", RuntimeException::class.java) {
                ports.plan(null, "")
            }
        }
    }

    @Test
    fun `typed snapshot build preserves exact Core and network fences`() {
        val networkContext = AndroidRoutingNetworkContext(
            androidNetworkGeneration = 4L,
            revision = 2L,
            transport = AndroidRoutingNetworkTransport.WIFI,
            metered = false,
            ipv4Available = true,
            ipv6Available = false,
            dnsEpoch = 2L,
            routeEpoch = 2L,
        )
        val ports = ports(
            networkContextProvider = { networkContext },
            exchange = { raw ->
                val request = RequestEnvelope.parseFrom(raw)
                assertTrue(request.execute.buildRoutePlanSnapshot.hasContext())
                assertEquals("profile-1", request.execute.buildRoutePlanSnapshot.context.profileId)
                assertTrue(request.execute.buildRoutePlanSnapshot.context.hasNetworkContext())
                success(request, snapshotResponse(request)).toByteArray()
            },
        )

        val result = ports.build(snapshot())

        assertEquals("{}", result.canonicalPayload)
        assertEquals(testCoreStateVersion(7), result.sourceStateVersion)
        assertEquals(networkContext, result.planningNetworkContext)
        assertEquals(7L, result.expectation.generation)
        assertEquals(4L, result.expectation.androidNetworkGeneration)
        assertEquals(2L, result.expectation.networkGeneration)
        assertEquals("profile-1", result.expectation.profileID)
        assertEquals(1, result.expectation.planCount)
        assertEquals(0, result.expectation.droppedPlanCount)
    }

    private fun ports(
        exchange: (ByteArray) -> ByteArray,
        initialized: () -> Unit = {},
        maxAttempts: Int = 2,
        networkContextProvider: () -> AndroidRoutingNetworkContext? = { null },
    ): AndroidBinaryRuntimeCorePorts = AndroidBinaryRuntimeCorePorts(
        client = AndroidHostInternalCoreClient(
            ensureCoreInitialized = initialized,
            executeCoreControlV1 = exchange,
            nowMs = { NOW_MS },
            requestID = { "host-internal-test" },
            maxAttempts = maxAttempts,
        ),
        evidenceBatchID = { prefix -> "$prefix-test" },
        networkContextProvider = networkContextProvider,
    )

    private fun metric(id: String): MetricSample = MetricSample.newBuilder()
        .setId(id)
        .setProfileId("profile-1")
        .setMatchKind("DOMAIN")
        .setMatchValue("api.example.com")
        .setPath(directPath())
        .setSuccess(true)
        .setLatencyMs(42)
        .setThroughputBps(1_024)
        .setTransferBytes(2_048)
        .setRecordedUnixSeconds(NOW_SECONDS)
        .build()

    private fun observation(id: String): RuntimeObservation = RuntimeObservation.newBuilder()
        .setId(id)
        .setProfileId("profile-1")
        .setState("closed")
        .setHost("api.example.com")
        .setDestination("203.0.113.1:443")
        .setOutbound("direct")
        .setOutboundType("direct")
        .setObservedUnixSeconds(NOW_SECONDS)
        .build()

    private fun metricResponse(request: RequestEnvelope): ReportMetricSamplesResponse {
        val batch = request.execute.reportMetricSamples
        return ReportMetricSamplesResponse.newBuilder()
            .setEvidenceBatchId(batch.evidenceBatchId)
            .setRuntimeConfig(runtimeConfig(batch.profileId))
            .setExecutableRouteChanged(true)
            .setCommittedStateVersion(testCoreStateVersionProto(9))
            .setCommittedUnixSeconds(COMMITTED_AT)
            .setNextDecisionExpiryUnixSeconds(COMMITTED_AT + 60)
            .setAcceptedCount(batch.samplesCount)
            .setProvenance(batch.provenance)
            .build()
    }

    private fun observationResponse(request: RequestEnvelope): ReportRuntimeObservationsResponse {
        val batch = request.execute.reportRuntimeObservations
        return ReportRuntimeObservationsResponse.newBuilder()
            .setEvidenceBatchId(batch.evidenceBatchId)
            .setRuntimeConfig(runtimeConfig(batch.profileId))
            .setDuplicateCount(batch.observationsCount)
            .setProvenance(batch.provenance)
            .build()
    }

    private fun planResponse(request: RequestEnvelope): PlanRuntimePathsResponse {
        val plan = request.execute.planRuntimePaths
        return PlanRuntimePathsResponse.newBuilder()
            .setProfileId(plan.context.profileId)
            .setSourceStateVersion(plan.context.expectedStateVersion)
            .addPaths(directPath())
            .setPrimary(directPath())
            .setSource(RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY)
            .setMatchKey(
                RuntimePathMatchKey.newBuilder()
                    .setKind(RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN)
                    .setValue(plan.host),
            )
            .setProbePolicy(
                RuntimeProbePolicySnapshot.newBuilder()
                    .setEnabled(true)
                    .setLogLevel(RuntimeLogLevel.RUNTIME_LOG_LEVEL_INFO)
                    .setSuspectThreshold(3)
                    .setProbeTimeoutMs(2_000)
                    .setProbeExpected("204"),
            )
            .setReasonCode(RoutePlanReasonCode.ROUTE_PLAN_REASON_CODE_FIXED_PATH)
            .setValidUntilUnixMs(NOW_MS + 60_000)
            .setRoutePlanGeneration(plan.context.expectedStateVersion.generation)
            .setGraphGeneration(plan.context.expectedStateVersion.generation)
            .setGraphSha256("sha256:" + "2".repeat(64))
            .setPolicySha256("sha256:" + "3".repeat(64))
            .setEligibleCandidateCount(1)
            .setNetworkContextId("unobserved:" + "1".repeat(32))
            .build()
    }

    private fun snapshotResponse(request: RequestEnvelope): BuildRoutePlanSnapshotResponse {
        val context = request.execute.buildRoutePlanSnapshot.context
        return BuildRoutePlanSnapshotResponse.newBuilder()
            .setProfileId(context.profileId)
            .setSourceStateVersion(context.expectedStateVersion)
            .setCanonicalSnapshotJson(ByteString.copyFromUtf8("{}"))
            .setGeneration(context.expectedStateVersion.generation)
            .setContentSha256("sha256:" + "4".repeat(64))
            .setGraphSha256("sha256:" + "5".repeat(64))
            .setPolicySha256("sha256:" + "6".repeat(64))
            .setNetworkContextId("network:" + "7".repeat(32))
            .setPlanCount(1)
            .setSourcePlanCount(1)
            .setDroppedPlanCount(0)
            .setSchemaVersion(1)
            .setGraphGeneration(9)
            .setAndroidNetworkGeneration(context.networkContext.androidNetworkGeneration)
            .setNetworkGeneration(context.networkContext.revision)
            .build()
    }

    private fun snapshot(): AndroidRuntimeSnapshot {
        val direct = AndroidRuntimePath("direct")
        return AndroidRuntimeSnapshot(
            profileID = "profile-1",
            stateVersion = testCoreStateVersion(7),
            policy = AndroidRuntimePolicySnapshot(
                enabled = true,
                candidatePaths = listOf(direct),
                strategy = "balanced",
                logLevel = "info",
                cacheTTLSeconds = 300,
                suspectThreshold = 3,
                probeTimeoutMS = 2_000,
                probeExpected = "204",
                bandwidthBytes = 1_024,
            ),
            availablePaths = listOf(direct),
            rules = emptyList(),
            decisionCaches = emptyList(),
        )
    }

    private fun runtimeConfig(profileID: String): RuntimeConfigResponse = RuntimeConfigResponse.newBuilder()
        .setProfileId(profileID)
        .setStateVersion(testCoreStateVersionProto(9))
        .build()

    private fun success(
        request: RequestEnvelope,
        metric: ReportMetricSamplesResponse,
    ): ResponseEnvelope = success(
        request,
        ExecuteResponse.newBuilder().setReportMetricSamples(metric).build(),
    )

    private fun success(
        request: RequestEnvelope,
        observation: ReportRuntimeObservationsResponse,
    ): ResponseEnvelope = success(
        request,
        ExecuteResponse.newBuilder().setReportRuntimeObservations(observation).build(),
    )

    private fun success(
        request: RequestEnvelope,
        plan: PlanRuntimePathsResponse,
    ): ResponseEnvelope = success(
        request,
        ExecuteResponse.newBuilder().setPlanRuntimePaths(plan).build(),
    )

    private fun success(
        request: RequestEnvelope,
        snapshot: BuildRoutePlanSnapshotResponse,
    ): ResponseEnvelope = success(
        request,
        ExecuteResponse.newBuilder().setBuildRoutePlanSnapshot(snapshot).build(),
    )

    private fun success(request: RequestEnvelope, execute: ExecuteResponse): ResponseEnvelope =
        envelope(request).setExecute(execute).build()

    private fun errorResponse(request: RequestEnvelope, retryable: Boolean): ResponseEnvelope =
        envelope(request).setError(
            StructuredError.newBuilder()
                .setCode(ErrorCode.ERROR_CODE_FAILED_PRECONDITION)
                .setOrigin(ErrorOrigin.ERROR_ORIGIN_CORE)
                .setMessage("runtime evidence was rejected")
                .setRetryable(retryable),
        ).build()

    private fun envelope(request: RequestEnvelope): ResponseEnvelope.Builder = ResponseEnvelope.newBuilder()
        .setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
        .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
        .setRequestId(request.requestId)
        .setCompletedUnixMs(NOW_MS + 1)

    private fun directPath(): PathRef = PathRef.newBuilder()
        .setType(PathType.PATH_TYPE_DIRECT)
        .build()

    private companion object {
        const val NOW_MS = 1_735_689_600_000L
        const val NOW_SECONDS = 1_735_689_600L
        const val COMMITTED_AT = NOW_SECONDS + 1
    }
}

package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.BuildRoutePlanSnapshotResponse
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.FieldViolation
import app.netpilot.contract.v1.MetricSample
import app.netpilot.contract.v1.PathRef
import app.netpilot.contract.v1.PathType
import app.netpilot.contract.v1.PlanRuntimePathsResponse
import app.netpilot.contract.v1.RuntimeHostPlan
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
import app.netpilot.contract.v1.RuntimeObservationReportReceipt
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
    fun `route plan without a physical network never sends an incomplete control request`() {
        var requests = 0
        val builder = ports(networkContextProvider = { null }, exchange = {
            requests++
            error("unexpected transport")
        })
        assertThrows(IllegalStateException::class.java) {
            builder.build(snapshot(), "sha256:" + "8".repeat(64))
        }
        assertEquals(0, requests)
    }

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
                observationProvenance(),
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
                observationProvenance(),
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
            observationProvenance(),
            listOf(observation("observation-0001")),
        )

        assertEquals(2, requests.size)
        assertArrayEquals(requests[0], requests[1])
        assertEquals("batch-observation-test", receipt.batchID)
    }

    @Test
    fun `OP133 scoped control busy escapes before retry so the caller can read fresh state`() {
        checkScopedDeferral("build_route_plan_snapshot.scoped_control_busy")
    }

    @Test
    fun `OP133 pending observations escape before retry so the caller can read fresh state`() {
        checkScopedDeferral("build_route_plan_snapshot.scoped_observations")
    }

    @Test
    fun `OP133 withdrawn catalog escapes without resending stale state`() {
        checkScopedDeferral("build_route_plan_snapshot.catalog_reference")
    }

    private fun checkScopedDeferral(field: String) {
        val generations = mutableListOf<Long>()
        val network = AndroidRoutingNetworkContext(1, 1, AndroidRoutingNetworkTransport.WIFI, false, true, false, 1, 1)
        val busy = scopedControlBusyError(field)
        val builder = ports(
            networkContextProvider = { network },
            maxAttempts = 3,
            exchange = { raw ->
                val request = RequestEnvelope.parseFrom(raw)
                val generation = request.execute.buildRoutePlanSnapshot.context.expectedStateVersion.generation
                generations += generation
                if (generation == 7L) {
                    envelope(request).setError(busy).build().toByteArray()
                } else {
                    success(request, snapshotResponse(request)).toByteArray()
                }
            },
        )
        val artifact = "sha256:" + "8".repeat(64)
        val failure = assertThrows(AndroidDefinitiveHostInternalCoreException::class.java) {
            builder.build(snapshot(), artifact)
        }

        assertEquals(listOf(7L), generations)
        assertEquals(ErrorOrigin.ERROR_ORIGIN_CORE, failure.origin)
        assertEquals(ErrorCode.ERROR_CODE_UNAVAILABLE, failure.code)
        assertTrue(failure.retryable)
        assertEquals(field.endsWith("scoped_control_busy"), failure.scopedControlBusy)
        assertEquals(busy.fieldViolationsList, failure.violations)
        val fresh = snapshot().copy(stateVersion = testCoreStateVersion(8))
        assertEquals(fresh.stateVersion, builder.build(fresh, artifact).sourceStateVersion)
        assertEquals(listOf(7L, 8L), generations)
    }

    @Test
    fun `OP133 other retryable errors still replay identical bytes`() {
        val network = AndroidRoutingNetworkContext(1, 1, AndroidRoutingNetworkTransport.WIFI, false, true, false, 1, 1)
        val busy = scopedControlBusyError()
        val pending = scopedControlBusyError("build_route_plan_snapshot.scoped_observations")
        val other = busy.getFieldViolations(0).toBuilder()
            .setField("build_route_plan_snapshot.unrelated").build()
        for (failure in listOf(
            busy.toBuilder().clearOrigin().build(),
            busy.toBuilder().setOrigin(ErrorOrigin.ERROR_ORIGIN_TRANSPORT).build(),
            busy.toBuilder().setCode(ErrorCode.ERROR_CODE_CONFLICT).build(),
            busy.toBuilder().clearFieldViolations().build(),
            busy.toBuilder().setFieldViolations(0, other).build(),
            busy.toBuilder().addFieldViolations(other).build(),
            pending.toBuilder().clearOrigin().build(),
            pending.toBuilder().setOrigin(ErrorOrigin.ERROR_ORIGIN_TRANSPORT).build(),
            pending.toBuilder().setCode(ErrorCode.ERROR_CODE_CONFLICT).build(),
            pending.toBuilder().addFieldViolations(busy.getFieldViolations(0)).build(),
        )) {
            val requests = mutableListOf<ByteArray>()
            val builder = ports(networkContextProvider = { network }, exchange = { raw ->
                requests += raw.copyOf()
                val request = RequestEnvelope.parseFrom(raw)
                if (requests.size == 1) {
                    envelope(request).setError(failure).build().toByteArray()
                } else {
                    success(request, snapshotResponse(request)).toByteArray()
                }
            })
            builder.build(snapshot(), "sha256:" + "8".repeat(64))
            assertEquals(2, requests.size)
            assertArrayEquals(requests[0], requests[1])
        }
    }

    @Test
    fun `OP133 nonretryable error with the busy field cannot request a fresh read`() {
        val network = AndroidRoutingNetworkContext(1, 1, AndroidRoutingNetworkTransport.WIFI, false, true, false, 1, 1)
        val rejected = scopedControlBusyError().toBuilder().setRetryable(false).build()
        var calls = 0
        val builder = ports(networkContextProvider = { network }, exchange = { raw ->
            calls++
            envelope(RequestEnvelope.parseFrom(raw)).setError(rejected).build().toByteArray()
        })
        val failure = assertThrows(AndroidDefinitiveHostInternalCoreException::class.java) {
            builder.build(snapshot(), "sha256:" + "8".repeat(64))
        }
        assertEquals(1, calls)
        assertFalse(failure.retryable)
        assertFalse(failure.scopedControlBusy)
    }

    @Test
    fun `OP118 replays identical observation bytes even with the OP133 busy field`() {
        val requests = mutableListOf<ByteArray>()
        val ports = ports(exchange = { raw ->
            requests += raw.copyOf()
            val request = RequestEnvelope.parseFrom(raw)
            if (requests.size == 1) {
                envelope(request).setError(scopedControlBusyError()).build().toByteArray()
            } else {
                success(request, observationResponse(request)).toByteArray()
            }
        })
        val receipt = ports.reportRuntimeObservations(
            observationProvenance(),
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
            assertTrue(request.execute.reportRuntimeObservations.hasReceiptOnly())
            assertTrue(request.execute.reportRuntimeObservations.receiptOnly)
            success(request, observationResponse(request)).toByteArray()
        })

        val receipt = ports.reportRuntimeObservations(
            observationProvenance(),
            listOf(observation("observation-0001")),
        )

        assertEquals("batch-observation-test", receipt.batchID)
        assertEquals(AndroidRuntimeEvidenceCounts(0, 0, 1), receipt.counts)
        assertEquals(testCoreStateVersion(9), receipt.stateVersion)
    }

    @Test
    fun `observation receipt rejects malformed authority counts version and projection without retry`() {
        val corruptions = listOf<(ReportRuntimeObservationsResponse.Builder) -> Unit>(
            { it.evidenceBatchId = "batch-other" },
            { it.clearProvenance() },
            { it.provenance = it.provenance.toBuilder().setProfileId("profile-other").build() },
            { it.duplicateCount = 0 },
            { it.receipt = it.receipt.toBuilder().setProfileId("profile-other").build() },
            { it.receipt = it.receipt.toBuilder().clearCommittedStateVersion().build() },
            { it.receipt = it.receipt.toBuilder().setCommittedStateVersion(testCoreStateVersionProto(0)).build() },
            { it.receipt = it.receipt.toBuilder().setCommittedStateVersion(testCoreStateVersionProto(9, TEST_OTHER_CORE_LINEAGE)).build() },
            { it.receipt = it.receipt.toBuilder().setCommittedStateVersion(testCoreStateVersionProto(1)).build() },
            { it.clearReceipt() },
            { it.runtimeConfig = runtimeConfig("profile-1") },
            { it.clearReceipt(); it.runtimeConfig = runtimeConfig("profile-1") },
        )
        corruptions.forEachIndexed { index, corrupt ->
            var calls = 0
            val ports = ports(exchange = { raw ->
                calls += 1
                val request = RequestEnvelope.parseFrom(raw)
                val response = observationResponse(request).toBuilder().also(corrupt).build()
                success(request, response).toByteArray()
            }, maxAttempts = 3)
            assertThrows("corruption $index must not produce an acknowledgement", RuntimeException::class.java) {
                ports.reportRuntimeObservations(observationProvenance(), listOf(observation("receipt-$index")))
            }
            assertEquals("corruption $index must be definitive", 1, calls)
        }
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

        val built = snapshotBuilder.build(snapshot(), "sha256:" + "8".repeat(64))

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
            snapshotBuilder.build(snapshot(), "sha256:" + "8".repeat(64))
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
    fun `one OP123 carries every exact host and checks the entire batch before return`() {
        val hosts = List(16) { "batch-$it.example" }
        var calls = 0
        var corrupt: (PlanRuntimePathsResponse.Builder) -> Unit = {}
        val ports = ports(exchange = { raw ->
            calls++
            val request = RequestEnvelope.parseFrom(raw)
            val planning = request.execute.planRuntimePaths
            assertEquals("", planning.host)
            assertEquals(hosts, planning.additionalHostsList)
            val root = planResponse(request)
            val response = root.toBuilder()
            for (host in hosts) {
                val plan = root.toBuilder().setMatchKey(root.matchKey.toBuilder().setValue(host))
                response.addAdditionalPlans(RuntimeHostPlan.newBuilder().setHost(host).setPlan(plan))
            }
            success(request, response.also(corrupt).build()).toByteArray()
        }, maxAttempts = 1)
        val decisions = ports.plan(snapshot(), hosts)
        assertEquals(listOf("") + hosts, decisions.keys.toList())
        assertEquals(hosts, hosts.map { decisions.getValue(it).matchKey.value })
        assertEquals(1, calls)
        for (invalid in listOf(hosts + "extra.test", listOf("a", "a"), listOf(""), listOf("x\n"))) {
            assertThrows(IllegalArgumentException::class.java) { ports.plan(snapshot(), invalid) }
        }
        assertEquals(1, calls)
        val invalidResponses = listOf<(PlanRuntimePathsResponse.Builder) -> Unit>(
            { it.removeAdditionalPlans(15) },
            { it.addAdditionalPlans(it.getAdditionalPlans(0)) },
            { it.setAdditionalPlans(0, it.getAdditionalPlans(1)) },
            { it.setAdditionalPlans(6, it.getAdditionalPlans(6).toBuilder().clearPlan()) },
            { it.profileId = "another-profile" },
        )
        for (bad in invalidResponses) {
            corrupt = bad
            assertThrows(RuntimeException::class.java) { ports.plan(snapshot(), hosts) }
        }
        val badLeaf = listOf<(PlanRuntimePathsResponse.Builder) -> Unit>(
            { it.profileId = "other" },
            { it.sourceStateVersion = testCoreStateVersionProto(2) },
            { it.routePlanGeneration = 8 },
            { it.graphGeneration = 8 },
            { it.graphSha256 = "sha256:" + "9".repeat(64) },
            { it.clearMatchKey() },
            { it.clearPaths() },
            { it.addAdditionalPlans(RuntimeHostPlan.getDefaultInstance()) },
        )
        for (bad in badLeaf) {
            corrupt = {
                val last = it.getAdditionalPlans(15)
                it.setAdditionalPlans(15, last.toBuilder().setPlan(last.plan.toBuilder().also(bad)))
            }
            assertThrows(RuntimeException::class.java) { ports.plan(snapshot(), hosts) }
        }
        assertEquals(1 + invalidResponses.size + badLeaf.size, calls)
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
                assertEquals("sha256:" + "8".repeat(64), request.execute.buildRoutePlanSnapshot.artifactSha256)
                success(request, snapshotResponse(request)).toByteArray()
            },
        )

        val result = ports.build(snapshot(), "sha256:" + "8".repeat(64))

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

    @Test
    fun `snapshot build accepts current Core schema five with exact fences`() {
        val network = AndroidRoutingNetworkContext(1, 1, AndroidRoutingNetworkTransport.WIFI, false, true, false, 1, 1)
        val source = snapshot()
        val builder = ports(networkContextProvider = { network }, exchange = { raw ->
            val request = RequestEnvelope.parseFrom(raw)
            assertEquals(133, request.execute.operationCase.number)
            val response = snapshotResponse(request).toBuilder().setSchemaVersion(5).build()
            success(request, response).toByteArray()
        })

        val result = builder.build(source, "sha256:" + "8".repeat(64))

        assertEquals(source.stateVersion, result.sourceStateVersion)
        assertEquals(source.configurationRevision, result.configurationRevision)
        assertEquals(network, result.planningNetworkContext)
        assertEquals(source.stateVersion.generation, result.expectation.generation)
        assertEquals("sha256:" + "4".repeat(64), result.expectation.contentSHA256)
        assertEquals("sha256:" + "5".repeat(64), result.expectation.graphSHA256)
        assertEquals("sha256:" + "6".repeat(64), result.expectation.policySHA256)
    }

    @Test
    fun `snapshot scope initialization may advance version but configuration must remain exact`() {
        val context = AndroidRoutingNetworkContext(1, 1, AndroidRoutingNetworkTransport.WIFI, false, true, false, 1, 1)
        val advanced = ports(networkContextProvider = { context }, exchange = { raw ->
            val request = RequestEnvelope.parseFrom(raw)
            val response = snapshotResponse(request).toBuilder()
                .setGeneration(8).setSourceStateVersion(testCoreStateVersionProto(8)).build()
            success(request, response).toByteArray()
        }).build(snapshot(), "sha256:" + "8".repeat(64))
        assertEquals(testCoreStateVersion(8), advanced.sourceStateVersion)
        assertEquals(snapshot().configurationRevision, advanced.configurationRevision)
        for (revision in listOf("", "sha256:" + "1".repeat(64))) {
            val changed = ports(networkContextProvider = { context }, exchange = { raw ->
                val request = RequestEnvelope.parseFrom(raw)
                success(request, snapshotResponse(request).toBuilder().setConfigurationRevision(revision).build()).toByteArray()
            })
            assertThrows(IllegalArgumentException::class.java) { changed.build(snapshot(), "sha256:" + "8".repeat(64)) }
        }
        assertThrows(IllegalArgumentException::class.java) { advanced.let { ports(exchange = { error("no transport") }).build(snapshot()) } }
    }

    @Test
    fun `snapshot network change during initialization rejects before binary Core delivery`() {
        val original = AndroidRoutingNetworkContext(1, 1, AndroidRoutingNetworkTransport.WIFI, false, true, false, 1, 1)
        var current: AndroidRoutingNetworkContext? = original
        var deliveries = 0
        val builder = ports(networkContextProvider = { current }, initialized = { current = null },
            exchange = { deliveries++; error("stale network must never reach Core") })
        assertThrows(IllegalStateException::class.java) {
            builder.build(snapshot(), "sha256:" + "8".repeat(64))
        }
        assertEquals(0, deliveries)
    }

    @Test
    fun `snapshot network change during Core exchange rejects even a correlated valid result`() {
        val original = AndroidRoutingNetworkContext(1, 1, AndroidRoutingNetworkTransport.WIFI, false, true, false, 1, 1)
        var current = original
        var deliveries = 0
        val builder = ports(networkContextProvider = { current }, exchange = { raw ->
            deliveries++
            val request = RequestEnvelope.parseFrom(raw)
            current = original.copy(revision = 2, dnsEpoch = 2, routeEpoch = 2)
            success(request, snapshotResponse(request)).toByteArray()
        })
        assertThrows(IllegalStateException::class.java) {
            builder.build(snapshot(), "sha256:" + "8".repeat(64))
        }
        assertEquals(1, deliveries) // A received result is definitive, not a stale retry.
    }

    @Test
    fun `snapshot versions without the bounded trial contract are rejected`() {
        val network = AndroidRoutingNetworkContext(1, 1, AndroidRoutingNetworkTransport.WIFI, false, true, false, 1, 1)
        for (schema in listOf(0, 3, 4, 6)) {
            val builder = ports(networkContextProvider = { network }, exchange = { raw ->
                val request = RequestEnvelope.parseFrom(raw)
                val response = snapshotResponse(request).toBuilder().setSchemaVersion(schema).build()
                success(request, response).toByteArray()
            })
            assertThrows(IllegalArgumentException::class.java) {
                builder.build(snapshot(), "sha256:" + "8".repeat(64))
            }
        }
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

    private fun observationProvenance() = exactRuntimeTestProvenance(
        "profile-1",
        owner = exactRuntimeTestOwner(sourceStateVersion = testCoreStateVersion(7)),
    )

    private fun observationResponse(request: RequestEnvelope): ReportRuntimeObservationsResponse {
        val batch = request.execute.reportRuntimeObservations
        return ReportRuntimeObservationsResponse.newBuilder()
            .setEvidenceBatchId(batch.evidenceBatchId)
            .setReceipt(RuntimeObservationReportReceipt.newBuilder()
                .setProfileId(batch.profileId)
                .setCommittedStateVersion(testCoreStateVersionProto(9)))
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
            .setSchemaVersion(5)
            .setConfigurationRevision("sha256:" + "9".repeat(64))
            .setGraphGeneration(9)
            .setAndroidNetworkGeneration(context.networkContext.androidNetworkGeneration)
            .setNetworkGeneration(context.networkContext.revision)
            .build()
    }

    private fun snapshot(): AndroidRuntimeSnapshot {
        val direct = AndroidRuntimePath("direct")
        return AndroidRuntimeSnapshot(
            profileID = "profile-1",
            configurationRevision = "sha256:" + "9".repeat(64),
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

    private fun scopedControlBusyError(field: String = "build_route_plan_snapshot.scoped_control_busy"): StructuredError {
        val message = "Enhancement control lane is busy; read current state before retrying"
        return StructuredError.newBuilder()
            .setCode(ErrorCode.ERROR_CODE_UNAVAILABLE)
            .setOrigin(ErrorOrigin.ERROR_ORIGIN_CORE)
            .setMessage(message)
            .setRetryable(true)
            .addFieldViolations(FieldViolation.newBuilder()
                .setField(field)
                .setDescription(message))
            .build()
    }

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

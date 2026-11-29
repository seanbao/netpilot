package app.netpilot.android

import app.netpilot.contract.v1.BuiltInPolicyRef
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.FieldViolation
import app.netpilot.contract.v1.PrepareTunnelArtifactResponse
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.RoutingPolicyBundle
import app.netpilot.contract.v1.RoutingPolicyEvidence
import app.netpilot.contract.v1.RoutingPolicyMode
import app.netpilot.contract.v1.RuntimeConfigResponse
import app.netpilot.contract.v1.RuntimePolicy
import app.netpilot.contract.v1.TunnelArtifactTarget
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidTunnelArtifactPreparerTest {
    @Test
    fun `explicit Start policy accepts only the same runtime and OP109 evidence`() {
        val source = testCoreStateVersion(41)
        val other = "sha256:" + "f".repeat(64)
        for ((runtimeHash, evidenceHash) in listOf(POLICY_SHA256 to POLICY_SHA256, other to other, POLICY_SHA256 to other)) {
            val operations = mutableListOf<ExecuteRequest.OperationCase>()
            val core = object : AndroidControlV1CoreRuntimeOperations {
                override fun execute(request: RequestEnvelope): ExecuteResponse {
                    operations += request.execute.operationCase
                    return when (request.execute.operationCase) {
                        ExecuteRequest.OperationCase.GET_RUNTIME_CONFIG -> adoptedRuntime(source, runtimeHash)
                        ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT -> {
                            assertEquals(POLICY_SHA256, request.execute.prepareTunnelArtifact.expectedPolicySha256)
                            ExecuteResponse.newBuilder().setPrepareTunnelArtifact(
                                preparedArtifact(source, "route: {}\n").setRoutingPolicyEvidence(
                                    RoutingPolicyEvidence.newBuilder().setPolicySha256(evidenceHash)
                                        .setDynamicRulesEnabled(true),
                                ),
                            ).build()
                        }
                        else -> error("unexpected ${request.execute.operationCase}")
                    }
                }
            }
            val preparer = AndroidTunnelArtifactPreparer(core, nowMs = { NOW_MS }, routingPolicyAuthorityAdopted = { true })
            val request = AndroidTunnelArtifactRequest(PROFILE_ID, smartRouting = false, clashPort = 0,
                expectedRoutingPolicySHA256 = POLICY_SHA256)
            if (runtimeHash == POLICY_SHA256 && evidenceHash == POLICY_SHA256) {
                assertEquals(POLICY_SHA256, preparer.prepare(request).routingPolicySHA256)
            } else {
                assertThrows(AndroidTunnelArtifactPolicyExpectationException::class.java) { preparer.prepare(request) }
            }
            assertEquals(if (runtimeHash == POLICY_SHA256) 2 else 1, operations.size)
        }
    }

    @Test
    fun `expiry reconciliation never refreshes an original Start policy expectation`() {
        var source = testCoreStateVersion(41)
        var policyHash = POLICY_SHA256
        val operations = mutableListOf<ExecuteRequest.OperationCase>()
        val core = object : AndroidControlV1CoreRuntimeOperations {
            override fun execute(request: RequestEnvelope): ExecuteResponse {
                operations += request.execute.operationCase
                return when (request.execute.operationCase) {
                    ExecuteRequest.OperationCase.GET_RUNTIME_CONFIG -> adoptedRuntime(source, policyHash)
                    ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT -> {
                        assertEquals(POLICY_SHA256, request.execute.prepareTunnelArtifact.expectedPolicySha256)
                        throw expiryRequired()
                    }
                    else -> error("unexpected ${request.execute.operationCase}")
                }
            }
        }
        var reconciliations = 0
        val preparer = AndroidTunnelArtifactPreparer(core,
            expiryCore = AndroidDecisionCacheExpiryCorePort { profileID ->
                reconciliations += 1
                source = testCoreStateVersion(42)
                policyHash = "sha256:" + "f".repeat(64)
                expiryEvidence(profileID, source)
            }, nowMs = { NOW_MS }, routingPolicyAuthorityAdopted = { true })
        assertThrows(AndroidTunnelArtifactPolicyExpectationException::class.java) {
            preparer.prepare(AndroidTunnelArtifactRequest(PROFILE_ID, smartRouting = false, clashPort = 0,
                expectedRoutingPolicySHA256 = POLICY_SHA256))
        }
        assertEquals(1, reconciliations)
        assertEquals(listOf(ExecuteRequest.OperationCase.GET_RUNTIME_CONFIG,
            ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT,
            ExecuteRequest.OperationCase.GET_RUNTIME_CONFIG), operations)
    }

    @Test
    fun `enabled Mihomo controller carries the exact Host session secret`() {
        val source = testCoreStateVersion(41)
        val config = "external-controller: 127.0.0.1:39100\nsecret: $TEST_MIHOMO_CONTROLLER_SECRET\n"
        var observedSecret = ""
        val core = object : AndroidControlV1CoreRuntimeOperations {
            override fun execute(request: RequestEnvelope): ExecuteResponse {
                observedSecret = request.execute.prepareTunnelArtifact.clashApi.secret
                return ExecuteResponse.newBuilder()
                    .setPrepareTunnelArtifact(
                        PrepareTunnelArtifactResponse.newBuilder()
                            .setProfileId(PROFILE_ID)
                            .setProfileContentSha256(PROFILE_CONTENT_SHA256)
                            .setConfigurationRevision(CONFIGURATION_REVISION)
                            .setSourceStateVersion(source.toProto())
                            .setTarget(TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO)
                            .setConfigYaml(config)
                            .setConfigHash(AndroidTunnelSessionCanonicalPolicy.configHash(config))
                            .setHostExecutionCapability(
                                AndroidTunnelArtifactHostExecutionCapabilityProvider.capability,
                            ),
                    )
                    .build()
            }
        }

        AndroidTunnelArtifactPreparer(
            core = core,
            nowMs = { NOW_MS },
            requestID = { "artifact-controller-secret" },
        ).prepare(
            AndroidTunnelArtifactRequest(
                profileID = PROFILE_ID,
                minimumStateVersion = source,
                smartRouting = true,
                clashPort = 39_100,
                controllerSecret = TEST_MIHOMO_CONTROLLER_SECRET,
            ),
        )

        assertEquals(TEST_MIHOMO_CONTROLLER_SECRET, observedSecret)
    }

    @Test
    fun `enabled Mihomo controller rejects a missing Host secret before Core`() {
        var calls = 0
        val core = object : AndroidControlV1CoreRuntimeOperations {
            override fun execute(request: RequestEnvelope): ExecuteResponse {
                calls += 1
                error("invalid secret crossed Host boundary")
            }
        }

        assertThrows(IllegalArgumentException::class.java) {
            AndroidTunnelArtifactPreparer(core).prepare(
                AndroidTunnelArtifactRequest(
                    profileID = PROFILE_ID,
                    minimumStateVersion = testCoreStateVersion(41),
                    smartRouting = true,
                    clashPort = 39_100,
                ),
            )
        }
        assertEquals(0, calls)
    }

    @Test
    fun `adopted start reads OP110 once and reobserves policy for the next start`() {
        var source = testCoreStateVersion(41)
        var policyHash = POLICY_SHA256
        val config = "route:\n  auto_detect_interface: true\n"
        val operations = mutableListOf<ExecuteRequest.OperationCase>()
        val core = object : AndroidControlV1CoreRuntimeOperations {
            override fun execute(request: RequestEnvelope): ExecuteResponse {
                operations += request.execute.operationCase
                return when (request.execute.operationCase) {
                    ExecuteRequest.OperationCase.GET_RUNTIME_CONFIG -> adoptedRuntime(source, policyHash)
                    ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT -> {
                        val prepare = request.execute.prepareTunnelArtifact
                        assertFalse(prepare.hasSmartRouting())
                        assertEquals(source.toProto(), prepare.minimumStateVersion)
                        assertEquals(policyHash, prepare.expectedPolicySha256)
                        ExecuteResponse.newBuilder()
                            .setPrepareTunnelArtifact(
                                preparedArtifact(source, config)
                                    .setAppScope(app.netpilot.contract.v1.AppVpnScope.newBuilder()
                                        .setMode(app.netpilot.contract.v1.AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE)
                                        .addPackageNames("org.example.browser"))
                                    .setRoutingPolicyEvidence(
                                        RoutingPolicyEvidence.newBuilder()
                                            .setPolicySha256(policyHash)
                                            .setMode(RoutingPolicyMode.ROUTING_POLICY_MODE_BUILT_IN)
                                            .setBuiltIn(
                                                BuiltInPolicyRef.newBuilder()
                                                    .setId("smart-balanced-v1")
                                                    .setVersion(1),
                                            )
                                            .setDynamicRulesEnabled(true)
                                            .setProfileContentSha256(PROFILE_CONTENT_SHA256),
                                    ),
                            )
                            .build()
                    }
                    else -> error("unexpected operation ${request.execute.operationCase}")
                }
            }
        }

        val preparer = AndroidTunnelArtifactPreparer(
            core = core,
            nowMs = { NOW_MS },
            requestID = { "artifact-policy-fence" },
            routingPolicyAuthorityAdopted = { true },
        )
        // Match the ordinary Start worker: it has no previously supplied Core minimum.
        val request = AndroidTunnelArtifactRequest(
            profileID = PROFILE_ID,
            smartRouting = false,
            clashPort = 0,
        )
        val prepared = preparer.prepare(request)

        assertEquals(
            listOf(
                ExecuteRequest.OperationCase.GET_RUNTIME_CONFIG,
                ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT,
            ),
            operations,
        )
        assertEquals(AndroidAppVpnScope(includedPackages = listOf("org.example.browser")), prepared.appScope)
        assertEquals(POLICY_SHA256, prepared.routingPolicySHA256)
        assertEquals(true, prepared.effectiveSmartRouting)

        source = testCoreStateVersion(42)
        policyHash = "sha256:${"f".repeat(64)}"
        val next = preparer.prepare(request)
        assertEquals(source, next.sourceStateVersion)
        assertEquals(policyHash, next.routingPolicySHA256)
        assertEquals(
            listOf(
                ExecuteRequest.OperationCase.GET_RUNTIME_CONFIG,
                ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT,
                ExecuteRequest.OperationCase.GET_RUNTIME_CONFIG,
                ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT,
            ),
            operations,
        )
    }

    @Test
    fun `adopted preparation rejects an OP110 snapshot below its supplied minimum`() {
        val minimum = testCoreStateVersion(42)
        val stale = testCoreStateVersion(41)
        val operations = mutableListOf<ExecuteRequest.OperationCase>()
        val core = object : AndroidControlV1CoreRuntimeOperations {
            override fun execute(request: RequestEnvelope): ExecuteResponse {
                operations += request.execute.operationCase
                check(request.execute.operationCase == ExecuteRequest.OperationCase.GET_RUNTIME_CONFIG)
                return adoptedRuntime(stale)
            }
        }

        assertThrows(AndroidTunnelArtifactRetryableException::class.java) {
            AndroidTunnelArtifactPreparer(
                core = core,
                routingPolicyAuthorityAdopted = { true },
            ).prepare(
                AndroidTunnelArtifactRequest(
                    profileID = PROFILE_ID,
                    minimumStateVersion = minimum,
                    smartRouting = true,
                    clashPort = 0,
                ),
            )
        }
        assertEquals(listOf(ExecuteRequest.OperationCase.GET_RUNTIME_CONFIG), operations)
    }

    @Test
    fun `adopted policy rejects OP109 evidence that differs from OP110`() {
        val source = testCoreStateVersion(41)
        val config = "route:\n  auto_detect_interface: true\n"
        val operations = mutableListOf<ExecuteRequest.OperationCase>()
        val core = object : AndroidControlV1CoreRuntimeOperations {
            override fun execute(request: RequestEnvelope): ExecuteResponse {
                operations += request.execute.operationCase
                return when (request.execute.operationCase) {
                    ExecuteRequest.OperationCase.GET_RUNTIME_CONFIG -> adoptedRuntime(source)
                    ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT -> {
                        assertEquals(POLICY_SHA256, request.execute.prepareTunnelArtifact.expectedPolicySha256)
                        ExecuteResponse.newBuilder()
                            .setPrepareTunnelArtifact(
                                preparedArtifact(source, config)
                                    .setRoutingPolicyEvidence(
                                        RoutingPolicyEvidence.newBuilder()
                                            .setPolicySha256("sha256:${"f".repeat(64)}")
                                            .setMode(RoutingPolicyMode.ROUTING_POLICY_MODE_BUILT_IN)
                                            .setBuiltIn(
                                                BuiltInPolicyRef.newBuilder()
                                                    .setId("smart-balanced-v1")
                                                    .setVersion(1),
                                            )
                                            .setDynamicRulesEnabled(true)
                                            .setProfileContentSha256(PROFILE_CONTENT_SHA256),
                                    ),
                            )
                            .build()
                    }
                    else -> error("unexpected operation ${request.execute.operationCase}")
                }
            }
        }

        val error = assertThrows(AndroidTunnelArtifactProofException::class.java) {
            AndroidTunnelArtifactPreparer(
                core = core,
                nowMs = { NOW_MS },
                requestID = { "artifact-policy-evidence-mismatch" },
                routingPolicyAuthorityAdopted = { true },
            ).prepare(
                AndroidTunnelArtifactRequest(
                    profileID = PROFILE_ID,
                    smartRouting = true,
                    clashPort = 0,
                ),
            )
        }

        assertTrue(error.message.orEmpty().contains("differs from OP110"))
        assertEquals(
            listOf(
                ExecuteRequest.OperationCase.GET_RUNTIME_CONFIG,
                ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT,
            ),
            operations,
        )
    }

    @Test
    fun `prepared artifact carries zero and positive decision-cache deadlines exactly`() {
        val source = testCoreStateVersion(41)
        listOf(0L, 1_735_689_600L).forEachIndexed { index, deadline ->
            val config = "route:\n  auto_detect_interface: true\n"
            val core = object : AndroidControlV1CoreRuntimeOperations {
                override fun execute(request: RequestEnvelope): ExecuteResponse {
                    assertEquals(
                        ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT,
                        request.execute.operationCase,
                    )
                    assertEquals(
                        AndroidTunnelArtifactHostExecutionCapabilityProvider.capability,
                        request.execute.prepareTunnelArtifact.hostExecutionCapability,
                    )
                    return ExecuteResponse.newBuilder()
                        .setPrepareTunnelArtifact(
                            PrepareTunnelArtifactResponse.newBuilder()
                                .setProfileId(PROFILE_ID)
                                .setProfileContentSha256(PROFILE_CONTENT_SHA256)
                                .setConfigurationRevision(CONFIGURATION_REVISION)
                                .setSourceStateVersion(source.toProto())
                                .setTarget(TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO)
                                .setConfigYaml(config)
                                .setConfigHash(AndroidTunnelSessionCanonicalPolicy.configHash(config))
                                .setHostExecutionCapability(
                                    AndroidTunnelArtifactHostExecutionCapabilityProvider.capability,
                                )
                                .setValidUntilUnixSeconds(deadline),
                        )
                        .build()
                }
            }
            val prepared = AndroidTunnelArtifactPreparer(
                core = core,
                nowMs = { NOW_MS },
                requestID = { "artifact-deadline-$index" },
            ).prepare(
                AndroidTunnelArtifactRequest(
                    profileID = PROFILE_ID,
                    minimumStateVersion = source,
                    smartRouting = true,
                    clashPort = 0,
                ),
            )

            assertEquals(PROFILE_ID, prepared.profileID)
            assertEquals(source, prepared.sourceStateVersion)
            assertEquals(deadline, prepared.validUntilUnixSeconds)
        }
    }

    @Test
    fun `expired cache is reconciled once before artifact preparation retries at latest state`() {
        for (adopted in listOf(false, true)) {
            val before = testCoreStateVersion(41)
            val after = testCoreStateVersion(42)
            var runtimeVersion = before
            var policyHash = POLICY_SHA256
            val afterPolicyHash = "sha256:${"f".repeat(64)}"
            val requests = mutableListOf<AndroidCoreStateVersion>()
            val operations = mutableListOf<ExecuteRequest.OperationCase>()
            val policyFences = mutableListOf<String>()
            val config = "route:\n  auto_detect_interface: true\n"
            val core = object : AndroidControlV1CoreRuntimeOperations {
                override fun execute(request: RequestEnvelope): ExecuteResponse {
                    operations += request.execute.operationCase
                    if (request.execute.operationCase == ExecuteRequest.OperationCase.GET_RUNTIME_CONFIG) {
                        assertTrue(adopted)
                        return adoptedRuntime(runtimeVersion, policyHash)
                    }
                    assertEquals(
                        ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT,
                        request.execute.operationCase,
                    )
                    val artifact = request.execute.prepareTunnelArtifact
                    assertEquals(
                        AndroidTunnelArtifactHostExecutionCapabilityProvider.capability,
                        artifact.hostExecutionCapability,
                    )
                    requests += AndroidCoreStateVersion.fromProto(
                        artifact.minimumStateVersion,
                        "test.minimum_state_version",
                    )
                    if (adopted) {
                        assertFalse(artifact.hasSmartRouting())
                        policyFences += artifact.expectedPolicySha256
                    }
                    if (requests.size == 1) throw expiryRequired()
                    val response = preparedArtifact(after, config)
                        .setValidUntilUnixSeconds(1_735_689_900L)
                    if (adopted) {
                        response.setRoutingPolicyEvidence(
                            RoutingPolicyEvidence.newBuilder()
                                .setPolicySha256(afterPolicyHash)
                                .setMode(RoutingPolicyMode.ROUTING_POLICY_MODE_BUILT_IN)
                                .setBuiltIn(
                                    BuiltInPolicyRef.newBuilder()
                                        .setId("smart-balanced-v1")
                                        .setVersion(1),
                                )
                                .setDynamicRulesEnabled(true)
                                .setProfileContentSha256(PROFILE_CONTENT_SHA256),
                        )
                    }
                    return ExecuteResponse.newBuilder().setPrepareTunnelArtifact(response).build()
                }
            }
            val reconciledProfiles = mutableListOf<String>()

            val prepared = AndroidTunnelArtifactPreparer(
                core = core,
                expiryCore = AndroidDecisionCacheExpiryCorePort { profileID ->
                    reconciledProfiles += profileID
                    runtimeVersion = after
                    policyHash = afterPolicyHash
                    expiryEvidence(profileID, after)
                },
                nowMs = { NOW_MS },
                requestID = { "artifact-expiry-reconcile" },
                routingPolicyAuthorityAdopted = { adopted },
            ).prepare(
                AndroidTunnelArtifactRequest(
                    profileID = PROFILE_ID,
                    minimumStateVersion = if (adopted) null else before,
                    smartRouting = true,
                    clashPort = 0,
                ),
            )

            assertEquals(listOf(before, after), requests)
            assertEquals(listOf(PROFILE_ID), reconciledProfiles)
            assertEquals(after, prepared.sourceStateVersion)
            assertEquals(1_735_689_900L, prepared.validUntilUnixSeconds)
            assertEquals(
                if (adopted) listOf(
                    ExecuteRequest.OperationCase.GET_RUNTIME_CONFIG,
                    ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT,
                    ExecuteRequest.OperationCase.GET_RUNTIME_CONFIG,
                    ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT,
                ) else listOf(
                    ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT,
                    ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT,
                ),
                operations,
            )
            if (adopted) {
                assertEquals(listOf(POLICY_SHA256, afterPolicyHash), policyFences)
                assertEquals(afterPolicyHash, prepared.routingPolicySHA256)
            }
        }
    }

    @Test
    fun `expiry reconciliation is bounded and remains retryable when Core does not converge`() {
        val source = testCoreStateVersion(41)
        var prepares = 0
        val core = object : AndroidControlV1CoreRuntimeOperations {
            override fun execute(request: RequestEnvelope): ExecuteResponse {
                prepares += 1
                throw expiryRequired()
            }
        }

        assertThrows(AndroidTunnelArtifactRetryableException::class.java) {
            AndroidTunnelArtifactPreparer(
                core = core,
                expiryCore = AndroidDecisionCacheExpiryCorePort { profileID ->
                    expiryEvidence(profileID, source)
                },
                nowMs = { NOW_MS },
                requestID = { "artifact-expiry-bounded" },
            ).prepare(
                AndroidTunnelArtifactRequest(
                    profileID = PROFILE_ID,
                    minimumStateVersion = source,
                    smartRouting = true,
                    clashPort = 0,
                ),
            )
        }
        assertEquals(2, prepares)
    }

    @Test
    fun `owner-rule rejection remains terminal before artifact publication`() {
        val source = testCoreStateVersion(41)
        val core = object : AndroidControlV1CoreRuntimeOperations {
            override fun execute(request: RequestEnvelope): ExecuteResponse {
                throw AndroidControlV1OperationException(
                    code = ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
                    origin = ErrorOrigin.ERROR_ORIGIN_CORE,
                    message = "remove PROCESS/UID rules before starting VPN",
                    retryable = false,
                    violations = listOf(
                        FieldViolation.newBuilder()
                            .setField("prepare_tunnel_artifact.profile_id")
                            .setDescription("Host owner-rule resolution is unavailable")
                            .build(),
                    ),
                )
            }
        }

        val error = assertThrows(AndroidTunnelArtifactRejectedException::class.java) {
            AndroidTunnelArtifactPreparer(
                core = core,
                nowMs = { NOW_MS },
                requestID = { "artifact-owner-rule-rejected" },
            ).prepare(
                AndroidTunnelArtifactRequest(
                    profileID = PROFILE_ID,
                    minimumStateVersion = source,
                    smartRouting = true,
                    clashPort = 0,
                ),
            )
        }

        assertEquals("remove PROCESS/UID rules before starting VPN", error.message)
    }

    @Test
    fun `prepared artifact rejects a non-exact execution capability echo`() {
        val source = testCoreStateVersion(41)
        val config = "{}"
        val core = object : AndroidControlV1CoreRuntimeOperations {
            override fun execute(request: RequestEnvelope): ExecuteResponse =
                ExecuteResponse.newBuilder()
                    .setPrepareTunnelArtifact(
                        PrepareTunnelArtifactResponse.newBuilder()
                            .setProfileId(PROFILE_ID)
                            .setProfileContentSha256(PROFILE_CONTENT_SHA256)
                            .setConfigurationRevision(CONFIGURATION_REVISION)
                            .setSourceStateVersion(source.toProto())
                            .setTarget(TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO)
                            .setConfigYaml(config)
                            .setConfigHash(AndroidTunnelSessionCanonicalPolicy.configHash(config))
                            .setHostExecutionCapability(
                                AndroidTunnelArtifactHostExecutionCapabilityProvider.capability
                                    .toBuilder()
                                    .setRevision(
                                        AndroidTunnelArtifactHostExecutionCapabilityProvider
                                            .capability.revision + 1,
                                    ),
                            ),
                    )
                    .build()
        }

        assertThrows(AndroidTunnelArtifactProofException::class.java) {
            AndroidTunnelArtifactPreparer(
                core = core,
                nowMs = { NOW_MS },
                requestID = { "artifact-capability-mismatch" },
            ).prepare(
                AndroidTunnelArtifactRequest(
                    profileID = PROFILE_ID,
                    minimumStateVersion = source,
                    smartRouting = true,
                    clashPort = 0,
                ),
            )
        }
    }

    private fun expiryRequired() = AndroidControlV1OperationException(
        code = ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        origin = ErrorOrigin.ERROR_ORIGIN_CORE,
        message = "expiry reconciliation required",
        retryable = true,
        violations = listOf(
            FieldViolation.newBuilder()
                .setField("prepare_tunnel_artifact.profile_id")
                .setDescription("expiry reconciliation required")
                .build(),
        ),
    )

    private fun expiryEvidence(
        profileID: String,
        stateVersion: AndroidCoreStateVersion,
    ) = AndroidDecisionCacheExpiryEvidence(
        profileID = profileID,
        changed = true,
        expiredDecisionCount = 1,
        stateVersion = stateVersion,
        committedUnixSeconds = NOW_MS / 1_000L,
        nextDecisionExpiryUnixSeconds = null,
    )

    private fun adoptedRuntime(
        source: AndroidCoreStateVersion,
        policyHash: String = POLICY_SHA256,
    ): ExecuteResponse =
        ExecuteResponse.newBuilder()
            .setGetRuntimeConfig(
                RuntimeConfigResponse.newBuilder()
                    .setProfileId(PROFILE_ID)
                    .setProfileContentSha256(PROFILE_CONTENT_SHA256)
                    .setConfigurationRevision(CONFIGURATION_REVISION)
                    .setStateVersion(source.toProto())
                    .setRoutingPolicy(
                        RoutingPolicyBundle.newBuilder()
                            .setProfileId(PROFILE_ID)
                            .setMode(RoutingPolicyMode.ROUTING_POLICY_MODE_BUILT_IN)
                            .setBuiltIn(
                                BuiltInPolicyRef.newBuilder()
                                    .setId("smart-balanced-v1")
                                    .setVersion(1),
                            )
                            .setRuntimePolicy(
                                RuntimePolicy.newBuilder()
                                    .setProfileId(PROFILE_ID)
                                    .setEnabled(true),
                            )
                            .setDynamicRulesEnabled(true)
                            .setPolicySha256(policyHash)
                            .setResolvedProfileContentSha256(PROFILE_CONTENT_SHA256),
                    ),
            )
            .build()

    private fun preparedArtifact(
        source: AndroidCoreStateVersion,
        config: String,
    ): PrepareTunnelArtifactResponse.Builder = PrepareTunnelArtifactResponse.newBuilder()
        .setProfileId(PROFILE_ID)
        .setProfileContentSha256(PROFILE_CONTENT_SHA256)
        .setConfigurationRevision(CONFIGURATION_REVISION)
        .setSourceStateVersion(source.toProto())
        .setTarget(TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO)
        .setConfigYaml(config)
        .setConfigHash(AndroidTunnelSessionCanonicalPolicy.configHash(config))
        .setHostExecutionCapability(
            AndroidTunnelArtifactHostExecutionCapabilityProvider.capability,
        )

    private companion object {
        const val PROFILE_ID = "profile-home"
        const val NOW_MS = 1_735_689_600_000L
        const val POLICY_SHA256 =
            "sha256:1111111111111111111111111111111111111111111111111111111111111111"
        const val PROFILE_CONTENT_SHA256 =
            "sha256:2222222222222222222222222222222222222222222222222222222222222222"
        const val CONFIGURATION_REVISION =
            "sha256:3333333333333333333333333333333333333333333333333333333333333333"
    }
}

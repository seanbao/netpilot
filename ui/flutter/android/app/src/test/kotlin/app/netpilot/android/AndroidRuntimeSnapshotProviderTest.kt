package app.netpilot.android

import app.netpilot.contract.v1.DecisionCache
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.PathRef
import app.netpilot.contract.v1.PathType
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.ResponseEnvelope
import app.netpilot.contract.v1.RuleOverlay
import app.netpilot.contract.v1.RuntimeConfigResponse
import app.netpilot.contract.v1.RuntimeLogLevel
import app.netpilot.contract.v1.RuntimePolicy
import app.netpilot.contract.v1.RuntimeStrategy
import app.netpilot.contract.v1.SchemaMetadata
import app.netpilot.contract.v1.SelectorGroupOverridesSnapshot
import app.netpilot.contract.v1.SelectorGroupSelection
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidRuntimeSnapshotProviderTest {
    @Test
    fun `binary provider requests bounded runtime data and exposes only native routing fields`() {
        var initialized = 0
        lateinit var captured: RequestEnvelope
        val provider = AndroidControlV1RuntimeSnapshotProvider(
            ensureCoreInitialized = { initialized += 1 },
            executeCoreControlV1 = { raw ->
                captured = RequestEnvelope.parseFrom(raw)
                success(captured, runtimeResponse()).toByteArray()
            },
            nowMs = { NOW },
            requestID = { "native-runtime-snapshot" },
        )

        val snapshot = provider.read("profile-1")

        assertEquals(1, initialized)
        assertEquals("profile-1", captured.execute.getRuntimeConfig.profileId)
        assertEquals(1, captured.execute.getRuntimeConfig.observationLimit)
        assertEquals(1, captured.execute.getRuntimeConfig.metricSampleLimit)
        assertEquals(0, captured.execute.getRuntimeConfig.changeHistoryLimit)
        assertFalse(captured.hasMutationRef())
        assertEquals(NOW + AndroidControlV1Dispatcher.DEFAULT_DEADLINE_MS, captured.deadlineUnixMs)

        assertEquals("profile-1", snapshot.profileID)
        assertEquals(testCoreStateVersion(23), snapshot.stateVersion)
        assertTrue(snapshot.policy.enabled)
        assertEquals("balanced", snapshot.policy.strategy)
        assertEquals("info", snapshot.policy.logLevel)
        assertEquals(3L, snapshot.policy.suspectThreshold)
        assertEquals(4_444L, snapshot.policy.probeTimeoutMS)
        assertEquals("204", snapshot.policy.probeExpected)
        assertEquals(listOf("DIRECT", "Proxy"), snapshot.availablePaths.map { it.tag })
        assertEquals("DOMAIN-SUFFIX", snapshot.rules.single().kind)
        assertEquals("rule-1", snapshot.rules.single().id)
        assertEquals("profile-1", snapshot.rules.single().profileID)
        assertEquals("example.com", snapshot.rules.single().value)
        assertEquals("Proxy", snapshot.rules.single().fixedPath?.tag)
        assertEquals(
            "DOMAIN|example.com|proxy_group|Proxy|balanced",
            snapshot.decisionCacheSignature(),
        )
    }

    @Test
    fun `engine start and reload replay active profile OP110 before starting TUN or returning to monitor`() {
        val events = mutableListOf<String>()
        var controlRevision = 4L
        var member = "東京 \"edge\""
        val provider = AndroidControlV1RuntimeSnapshotProvider(
            ensureCoreInitialized = {},
            executeCoreControlV1 = { raw ->
                val request = RequestEnvelope.parseFrom(raw)
                events += "read:${request.execute.getRuntimeConfig.profileId}"
                success(request, runtimeResponse().toBuilder().setSelectorOverrides(
                    SelectorGroupOverridesSnapshot.newBuilder().setControlRevision(controlRevision).addSelections(
                        SelectorGroupSelection.newBuilder().setGroupName("Gateway").setSelectedMember(member),
                    ),
                )).toByteArray()
            },
            nowMs = { NOW },
            requestID = { "native-selector-overrides" },
        )
        val handle = AndroidMihomoEngineRuntimeHandle(
            platformOwner = Any(), attachPlatform = {}, detachPlatform = {},
            withBootstrapPlatform = { _, _, prepare -> prepare() },
            beginPreparation = { AndroidMihomoConfigPreparation({}, { events += "load" }, {}) },
            reloadConfig = { events += "reload" },
            openTun = { 3 }, startTun = { events += "start-tun" }, releaseTunAfterFailedStart = {},
            stopTun = {}, shutdown = {},
            selectorControl = AndroidMihomoSelectorControl(runtimeSnapshots = provider, applyInitial = { json ->
                val overrides = JSONObject(json)
                assertEquals(1, overrides.length())
                events += "selection:${overrides.getString("Gateway")}"
                "{}"
            }),
        )

        handle.startWithObservation("config", null, "profile-1")
        assertEquals(listOf("load", "read:profile-1", "selection:$member", "start-tun"), events)
        assertEquals(4L, handle.selectorControlRevision)
        assertEquals(setOf("Gateway"), handle.selectorControlState.overriddenGroups)
        events.clear()
        member = "DIRECT"
        controlRevision++
        handle.reload("new config", "profile-1")
        assertEquals(listOf("reload", "read:profile-1", "selection:DIRECT"), events)
        assertEquals(5L, handle.selectorControlRevision)
        handle.close()
    }

    @Test
    fun `empty cold start selector overrides retain revision without invoking JNI`() {
        val provider = AndroidControlV1RuntimeSnapshotProvider(
            ensureCoreInitialized = {},
            executeCoreControlV1 = { raw ->
                success(RequestEnvelope.parseFrom(raw), runtimeResponse().toBuilder().setSelectorOverrides(
                    SelectorGroupOverridesSnapshot.newBuilder().setControlRevision(7),
                )).toByteArray()
            },
            nowMs = { NOW },
        )
        val selector = AndroidMihomoSelectorControl(runtimeSnapshots = provider, applyInitial = { error("empty JNI replay") })
        assertEquals(AndroidSelectorControlState(revision = 7), selector.replay("profile-1"))
    }

    @Test
    fun `binary provider rejects unknown typed path instead of fabricating JSON`() {
        val provider = AndroidControlV1RuntimeSnapshotProvider(
            ensureCoreInitialized = {},
            executeCoreControlV1 = { raw ->
                val request = RequestEnvelope.parseFrom(raw)
                success(
                    request,
                    runtimeResponse().toBuilder()
                        .clearAvailablePaths()
                        .addAvailablePaths(PathRef.newBuilder().setTypeValue(999)),
                ).toByteArray()
            },
            nowMs = { NOW },
            requestID = { "native-runtime-invalid-path" },
        )

        val failure = assertThrows(AndroidControlV1ProviderDataException::class.java) {
            provider.read("profile-1")
        }

        assertEquals("get_runtime_config.available_paths[0].type", failure.field)
    }

    @Test
    fun `binary provider rejects a rule without stable identity`() {
        val provider = AndroidControlV1RuntimeSnapshotProvider(
            ensureCoreInitialized = {},
            executeCoreControlV1 = { raw ->
                val request = RequestEnvelope.parseFrom(raw)
                val original = runtimeResponse()
                val runtime = original.toBuilder()
                    .clearRuleOverlays()
                    .addRuleOverlays(original.ruleOverlaysList.single().toBuilder().clearId())
                success(request, runtime).toByteArray()
            },
            nowMs = { NOW },
            requestID = { "native-runtime-invalid-rule" },
        )

        val failure = assertThrows(AndroidControlV1ProviderDataException::class.java) {
            provider.read("profile-1")
        }

        assertEquals("get_runtime_config.rule_overlays[0].id", failure.field)
    }

    @Test
    fun `binary provider rejects a runtime child owned by another profile`() {
        val provider = AndroidControlV1RuntimeSnapshotProvider(
            ensureCoreInitialized = {},
            executeCoreControlV1 = { raw ->
                val request = RequestEnvelope.parseFrom(raw)
                val original = runtimeResponse()
                val runtime = original.toBuilder()
                    .clearRuleOverlays()
                    .addRuleOverlays(
                        original.ruleOverlaysList.single().toBuilder().setProfileId("profile-2"),
                    )
                success(request, runtime).toByteArray()
            },
            nowMs = { NOW },
            requestID = { "native-runtime-wrong-owner" },
        )

        val failure = assertThrows(AndroidControlV1ProviderDataException::class.java) {
            provider.read("profile-1")
        }

        assertEquals("get_runtime_config.rule_overlays[0].profile_id", failure.field)
    }

    private fun runtimeResponse(): RuntimeConfigResponse {
        val direct = PathRef.newBuilder().setType(PathType.PATH_TYPE_DIRECT).build()
        val proxy = PathRef.newBuilder()
            .setType(PathType.PATH_TYPE_PROXY_GROUP)
            .setName("Proxy")
            .build()
        return RuntimeConfigResponse.newBuilder()
            .setProfileId("profile-1")
            .setStateVersion(testCoreStateVersionProto(23))
            .setRuntimePolicy(
                RuntimePolicy.newBuilder()
                    .setProfileId("profile-1")
                    .setEnabled(true)
                    .addCandidatePaths(direct)
                    .addCandidatePaths(proxy)
                    .setStrategy(RuntimeStrategy.RUNTIME_STRATEGY_BALANCED)
                    .setLogLevel(RuntimeLogLevel.RUNTIME_LOG_LEVEL_INFO)
                    .setSuspectThreshold(3)
                    .setProbeTimeoutMs(4_444)
                    .setProbeExpected("204"),
            )
            .addAvailablePaths(direct)
            .addAvailablePaths(proxy)
            .addRuleOverlays(
                RuleOverlay.newBuilder()
                    .setId("rule-1")
                    .setProfileId("profile-1")
                    .setEnabled(true)
                    .setKind("DOMAIN-SUFFIX")
                    .setValue("example.com")
                    .addCandidatePaths(direct)
                    .setStrategy(RuntimeStrategy.RUNTIME_STRATEGY_BALANCED)
                    .setFixedPath(proxy),
            )
            .addDecisionCache(
                DecisionCache.newBuilder()
                    .setId("cache-1")
                    .setProfileId("profile-1")
                    .setMatchKind("DOMAIN")
                    .setMatchValue("example.com")
                    .setSelectedPath(proxy)
                    .setStrategy(RuntimeStrategy.RUNTIME_STRATEGY_BALANCED),
            )
            .build()
    }

    private fun success(
        request: RequestEnvelope,
        runtime: RuntimeConfigResponse.Builder,
    ): ResponseEnvelope = success(request, runtime.build())

    private fun success(
        request: RequestEnvelope,
        runtime: RuntimeConfigResponse,
    ): ResponseEnvelope = ResponseEnvelope.newBuilder()
        .setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
        .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
        .setRequestId(request.requestId)
        .setCompletedUnixMs(NOW + 1)
        .setExecute(ExecuteResponse.newBuilder().setGetRuntimeConfig(runtime))
        .build()

    private companion object {
        const val NOW = 1_735_689_600_000L
    }
}

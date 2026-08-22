package app.netpilot.android

import androidx.test.ext.junit.runners.AndroidJUnit4
import app.netpilot.contract.v1.RuntimePathPlanSource
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class RuntimeConnectionMonitorInstrumentedTest {
    @Test
    fun decisionCacheSignatureTracksSelectedPathAndIgnoresOrder() {
        val direct = cache("DOMAIN", "example.com", "direct", "", "manual_order")
        val proxy = cache("DOMAIN", "example.com", "proxy_group", "AUTO", "manual_order")
        assertNotEquals(
            runtimeSnapshot(decisionCaches = listOf(direct)).decisionCacheSignature(),
            runtimeSnapshot(decisionCaches = listOf(proxy)).decisionCacheSignature(),
        )

        val suffix = cache("DOMAIN-SUFFIX", "example.org", "direct", "", "latency_first")
        assertEquals(
            runtimeSnapshot(decisionCaches = listOf(direct, suffix)).decisionCacheSignature(),
            runtimeSnapshot(decisionCaches = listOf(suffix, direct)).decisionCacheSignature(),
        )
    }

    @Test
    fun decisionCacheSignatureIsBlankWithoutCaches() {
        assertEquals("", runtimeSnapshot().decisionCacheSignature())
    }

    @Test
    fun runtimeProbePolicyReadsAndBoundsRuntimePolicy() {
        val data = runtimeSnapshot(suspectThreshold = 3, probeTimeoutMS = 10_000)
        val policy = RuntimePathSelector.probePolicy(data)

        assertEquals(true, policy.enabled)
        assertEquals(3, policy.suspectThreshold)
        assertEquals(10000, policy.probeTimeoutMS)
        assertEquals("auto", policy.probeExpected)

        val bounded = RuntimePathSelector.probePolicy(
            runtimeSnapshot(suspectThreshold = 1, probeTimeoutMS = 60_000),
        )
        assertEquals(true, bounded.enabled)
        assertEquals(1, bounded.suspectThreshold)
        assertEquals(30000, bounded.probeTimeoutMS)

        val disabled = RuntimePathSelector.probePolicy(
            runtimeSnapshot(enabled = false),
        )
        assertEquals(false, disabled.enabled)
    }

    @Test
    fun expectedStatusUsesGenerate204OnlyFor204Endpoints() {
        assertEquals("204", expectedStatusForURL("https://cp.cloudflare.com/generate_204", "auto"))
        assertEquals("204", expectedStatusForURL("https://www.gstatic.com/generate_204", "auto"))
        assertEquals("200-599", expectedStatusForURL("https://example.com/", "auto"))
        assertEquals("200-399", expectedStatusForURL("https://example.com/", "200-399"))
    }

    @Test
    fun probeTargetURLRequiresHTTPURLWithHost() {
        assertEquals("example.com", parseProbeTargetURL("https://example.com/generate_204")?.host)
        assertEquals("127.0.0.1", parseProbeTargetURL("http://127.0.0.1:8080/")?.host)
        assertEquals("2001:db8::1", parseProbeTargetURL("https://[2001:db8::1]/")?.host)
        assertEquals(null, parseProbeTargetURL("example.com"))
        assertEquals(null, parseProbeTargetURL("file:///tmp/probe"))
        assertEquals(null, parseProbeTargetURL("https:///missing-host"))
    }

    @Test
    fun delayProbeFailureMessageExplainsGenericDelayFailures() {
        assertEquals(
            "probe URL unreachable through this path",
            delayProbeFailureMessage(503, """{"message":"An error occurred in the delay test"}"""),
        )
        assertEquals(
            "probe URL unreachable through this path",
            delayProbeFailureMessage(503, ""),
        )
        assertEquals(
            "custom upstream error",
            delayProbeFailureMessage(503, """{"message":"custom upstream error"}"""),
        )
        assertEquals("http 500", delayProbeFailureMessage(500, ""))
    }

    @Test
    fun runtimePolicyDisabledUsesAvailablePathsAndAutomaticMatchKey() {
        val data = runtimeSnapshot(
            enabled = false,
            candidatePaths = listOf(AndroidRuntimePath("proxy_group", "Policy")),
            rules = listOf(
                runtimeRule(
                    kind = "DOMAIN",
                    value = "api.example.com",
                    candidatePaths = listOf(AndroidRuntimePath("proxy_group", "Overlay")),
                ),
            ),
            availablePaths = listOf(
                AndroidRuntimePath("direct"),
                AndroidRuntimePath("proxy_group", "AUTO"),
            ),
        )

        val selection = RuntimePathSelector.select(data, "api.example.com")
        assertEquals(
            RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_AVAILABLE_PATHS,
            selection.source,
        )
        assertEquals(2, selection.paths.size)
        assertEquals("direct", selection.paths[0].type)
        assertEquals("AUTO", selection.paths[1].name)

        val key = RuntimePathSelector.matchKey(data, "api.example.com")
        assertEquals("DOMAIN-SUFFIX", key.kind)
        assertEquals("example.com", key.value)
    }

    @Test
    fun runtimeMatchKeyNormalizesDomainsAndAddresses() {
        val data = runtimeSnapshot()
        fun key(host: String) = RuntimePathSelector.matchKey(data, host).cacheKey()

        assertEquals("DOMAIN-SUFFIX\u0000example.com", key("api.example.com"))
        assertEquals("DOMAIN-SUFFIX\u0000example.com.cn", key("www.example.com.cn"))
        assertEquals("DOMAIN\u0000localhost", key("localhost"))
        assertEquals("IP-CIDR\u0000198.18.0.1/32", key("198.18.0.1"))
        assertEquals("IP-CIDR6\u00002001:db8::1/128", key("[2001:db8::1]"))
    }

    @Test
    fun runtimeMatchKeyUsesMatchingRuleOverlayBeforeAutomaticSuffix() {
        val data = runtimeSnapshot(
            rules = listOf(
                runtimeRule(
                    kind = "DOMAIN",
                    value = "api.example.com",
                    candidatePaths = listOf(AndroidRuntimePath("direct")),
                ),
            )
        )

        val exact = RuntimePathSelector.matchKey(data, "api.example.com")
        assertEquals("DOMAIN", exact.kind)
        assertEquals("api.example.com", exact.value)

        val automatic = RuntimePathSelector.matchKey(data, "cdn.example.com")
        assertEquals("DOMAIN-SUFFIX", automatic.kind)
        assertEquals("example.com", automatic.value)
    }

    @Test
    fun runtimePathSelectionUsesFixedOverlayBeforeCandidatePaths() {
        val data = runtimeSnapshot(
            candidatePaths = listOf(AndroidRuntimePath("direct")),
            availablePaths = listOf(
                AndroidRuntimePath("direct"),
                AndroidRuntimePath("proxy_group", "Fixed"),
                AndroidRuntimePath("proxy_group", "Candidate"),
            ),
            rules = listOf(
                runtimeRule(
                    kind = "DOMAIN",
                    value = "api.example.com",
                    fixedPath = AndroidRuntimePath("proxy_group", "Fixed"),
                    candidatePaths = listOf(
                        AndroidRuntimePath("direct"),
                        AndroidRuntimePath("proxy_group", "Candidate"),
                    ),
                ),
            )
        )

        val selection = RuntimePathSelector.select(data, "api.example.com")
        assertEquals(
            RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY_FIXED,
            selection.source,
        )
        assertEquals(1, selection.paths.size)
        assertEquals("proxy_group", selection.paths[0].type)
        assertEquals("Fixed", selection.paths[0].name)

        val key = RuntimePathSelector.matchKey(data, "api.example.com")
        assertEquals("DOMAIN", key.kind)
        assertEquals("api.example.com", key.value)
    }

    @Test
    fun runtimeMatchKeyCanUseGlobalMatchOverlay() {
        val data = runtimeSnapshot(
            rules = listOf(
                runtimeRule(
                    kind = "MATCH",
                    value = "",
                    candidatePaths = listOf(AndroidRuntimePath("direct")),
                ),
            )
        )

        val key = RuntimePathSelector.matchKey(data, "api.example.com")
        assertEquals("MATCH", key.kind)
        assertEquals("", key.value)
    }

    @Test
    fun runtimePathForTagUsesAvailablePathTypes() {
        val lookup = listOf(
            AndroidRuntimePath("direct"),
            AndroidRuntimePath("proxy_group", "AUTO"),
            AndroidRuntimePath("node", "demo-ss-1"),
        ).associateBy(::runtimePathTag)

        val nodePath = runtimePathForTag("demo-ss-1", "shadowsocks", lookup)
        assertEquals("node", nodePath.type)
        assertEquals("demo-ss-1", nodePath.name)

        val groupPath = runtimePathForTag("AUTO", "selector", lookup)
        assertEquals("proxy_group", groupPath.type)
        assertEquals("AUTO", groupPath.name)

        val directPath = runtimePathForTag("direct", "direct", lookup)
        assertEquals("direct", directPath.type)
        assertEquals("", directPath.name)

        val fallbackPath = runtimePathForTag("unknown-tag", "selector", lookup)
        assertEquals("proxy_group", fallbackPath.type)
        assertEquals("unknown-tag", fallbackPath.name)
    }

    @Test
    fun runtimeMetricSamplesIgnoreZeroByteConnectionClosures() {
        assertEquals(
            false,
            shouldRecordRuntimeMetricSample("error", upload = 0, download = 0, confirmedSuspect = false),
        )
        assertEquals(
            false,
            shouldRecordRuntimeMetricSample("error", upload = 1, download = 0, confirmedSuspect = false),
        )
        assertEquals(
            true,
            shouldRecordRuntimeMetricSample("error", upload = 1, download = 0, confirmedSuspect = true),
        )
        assertEquals(
            false,
            shouldRecordRuntimeMetricSample("error", upload = 0, download = 1, confirmedSuspect = false),
        )
        assertEquals(
            true,
            shouldRecordRuntimeMetricSample("info", upload = 0, download = 1, confirmedSuspect = false),
        )
        assertEquals(
            true,
            shouldRecordRuntimeMetricSample("debug", upload = 1, download = 1, confirmedSuspect = false),
        )
    }

    @Test
    fun runtimeMonitorMapsLiveEventsIndependentlyFromHistoryLogLevel() {
        val active = runtimeConnectionSnapshot(closed = false)
        assertEquals(
            "active",
            RuntimeConnectionEventMapper.lifecycleObservation(
                profileID = "profile-1",
                snapshot = active,
                suspect = false,
                nowMs = 2_000,
            ).state,
        )
        assertEquals(
            null,
            RuntimeConnectionEventMapper.observation(
                profileID = "profile-1",
                snapshot = active,
                suspect = false,
                logLevel = "error",
                nowMs = 2_000,
            ),
        )
        assertEquals(
            "closed",
            RuntimeConnectionEventMapper.lifecycleObservation(
                profileID = "profile-1",
                snapshot = runtimeConnectionSnapshot(closed = true),
                suspect = true,
                nowMs = 2_000,
            ).state,
        )
    }

    private fun runtimeConnectionSnapshot(closed: Boolean) = RuntimeConnectionSnapshot(
        id = "connection-1",
        state = if (closed) "closed" else "active",
        closed = closed,
        host = "example.com",
        destination = "203.0.113.1:443",
        rule = "MATCH",
        outbound = "DIRECT",
        outboundType = "direct",
        chain = listOf("DIRECT"),
        upload = 1,
        download = 1,
        createdAt = 1,
        closedAt = if (closed) 2 else 0,
    )

    private fun cache(
        kind: String,
        value: String,
        type: String,
        name: String,
        strategy: String,
    ): AndroidRuntimeDecisionSnapshot = AndroidRuntimeDecisionSnapshot(
        matchKind = kind,
        matchValue = value,
        selectedPath = AndroidRuntimePath(type, name),
        strategy = strategy,
    )

    private fun runtimeRule(
        kind: String,
        value: String,
        candidatePaths: List<AndroidRuntimePath>,
        fixedPath: AndroidRuntimePath? = null,
    ): AndroidRuntimeRuleSnapshot = AndroidRuntimeRuleSnapshot(
        id = "rule-$kind-$value",
        profileID = "profile-1",
        enabled = true,
        kind = kind,
        value = value,
        candidatePaths = candidatePaths,
        strategy = "balanced",
        cacheTTLSeconds = 300,
        fixedPath = fixedPath,
    )

    private fun runtimeSnapshot(
        enabled: Boolean = true,
        candidatePaths: List<AndroidRuntimePath> = listOf(AndroidRuntimePath("direct")),
        availablePaths: List<AndroidRuntimePath> = listOf(AndroidRuntimePath("direct")),
        rules: List<AndroidRuntimeRuleSnapshot> = emptyList(),
        decisionCaches: List<AndroidRuntimeDecisionSnapshot> = emptyList(),
        suspectThreshold: Long = 2,
        probeTimeoutMS: Long = 5_000,
    ): AndroidRuntimeSnapshot = AndroidRuntimeSnapshot(
        profileID = "profile-1",
        stateVersion = instrumentedCoreStateVersion(1),
        policy = AndroidRuntimePolicySnapshot(
            enabled = enabled,
            candidatePaths = candidatePaths,
            strategy = "balanced",
            logLevel = "error",
            cacheTTLSeconds = 300,
            suspectThreshold = suspectThreshold,
            probeTimeoutMS = probeTimeoutMS,
            probeExpected = "auto",
            bandwidthBytes = 1_048_576,
        ),
        availablePaths = availablePaths,
        rules = rules,
        decisionCaches = decisionCaches,
    )
}

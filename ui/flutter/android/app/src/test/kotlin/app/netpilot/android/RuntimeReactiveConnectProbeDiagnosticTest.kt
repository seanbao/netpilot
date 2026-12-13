package app.netpilot.android

import app.netpilot.contract.v1.FlowAttemptSource
import app.netpilot.contract.v1.RoutePlanReasonCode
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class RuntimeReactiveConnectProbeDiagnosticTest {
    @Test
    fun `all connect and control outcomes remain source-labeled diagnostics`() {
        for (failure in MihomoConnectProbeFailure.entries) {
            val sample = diagnostic(
                result = MihomoConnectProbeResult("Proxy", false, 23L, failure),
            )
            assertFalse(sample.success)
            assertEquals(failure.wireValue, sample.failureReason)
            assertEquals(23L, sample.latencyMs)
            assertEquals(0L, sample.transferBytes)
            assertEquals(0L, sample.throughputBps)
            assertEquals(FlowAttemptSource.FLOW_ATTEMPT_SOURCE_REACTIVE_PROBE, sample.attemptSource)
            assertEquals("network:probe-diagnostic", sample.networkContextId)
            assertEquals(7L, sample.routePlanGeneration)
            assertFalse(sample.hasProvenance())
        }
    }

    @Test
    fun `returned connection remains a target probe rather than node or application proof`() {
        val sample = diagnostic(result = MihomoConnectProbeResult("Proxy", true, 11L))
        assertTrue(sample.success)
        assertEquals("", sample.failureReason)
        assertEquals(FlowAttemptSource.FLOW_ATTEMPT_SOURCE_REACTIVE_PROBE, sample.attemptSource)
        assertEquals(0L, sample.transferBytes)
        assertEquals(0L, sample.throughputBps)
        assertFalse(sample.hasProvenance())
    }

    @Test
    fun `diagnostic identity includes the actual TCP destination port`() {
        val result = MihomoConnectProbeResult("Proxy", false, 0L, MihomoConnectProbeFailure.PathUnavailable)
        assertNotEquals(diagnostic(result, 443).id, diagnostic(result, 8443).id)
        assertEquals(diagnostic(result, 443).id, diagnostic(result, 443).id)
    }

    @Test
    fun `actual zero-downstream mapper emits the shape ignored by Core metric admission`() {
        val snapshot = RuntimeConnectionSnapshot(
            id = "conn-mapper-zero-downstream",
            state = "closed",
            closed = true,
            host = "a.example",
            destination = "203.0.113.1:443",
            rule = "DOMAIN,a.example",
            outbound = "Proxy",
            outboundType = "selector",
            chain = emptyList(),
            upload = 517L,
            download = 0L,
            createdAt = 1_000L,
            closedAt = 6_000L,
            network = "tcp",
            stallFallbackRecorded = true,
        )
        assertTrue(RuntimeConnectionEventMapper.isSuspect(snapshot))
        val sample = RuntimeConnectionEventMapper.metricSamples(
            profileID = "profile-probe-diagnostic",
            snapshot = snapshot,
            pathLookup = mapOf("Proxy" to AndroidRuntimePath("proxy_group", "Proxy")),
            matchKey = RuntimeMatchKey("DOMAIN", "a.example"),
            confirmedSuspect = true,
            logLevel = "error",
        ).samples.single()
        // TestRuntimeMapperZeroDownstreamShapeIsIgnoredByMetricReporting asserts
        // this exact non-numeric failure shape at the OP117 service boundary.
        assertFalse(sample.success)
        assertEquals(CLOSED_WITHOUT_DOWNSTREAM_TRAFFIC, sample.failureReason)
        assertEquals(0L, sample.latencyMs)
        assertEquals(0L, sample.transferBytes)
        assertEquals(0L, sample.throughputBps)
    }

    private fun diagnostic(result: MihomoConnectProbeResult, port: Int = 443) =
        runtimeReactiveConnectProbeDiagnosticMetric(
            profileID = "profile-probe-diagnostic",
            runID = "probe-run",
            host = "a.example",
            port = port,
            matchKey = RuntimeMatchKey("DOMAIN", "a.example"),
            path = AndroidRuntimePath("proxy_group", "Proxy"),
            result = result,
            routePlan = RuntimeRoutePlanEvidence(
                primary = AndroidRuntimePath("proxy_group", "Proxy"),
                secondary = null,
                hedgeDelayMS = 0L,
                confidenceBPS = 0L,
                reasonCode = RoutePlanReasonCode.ROUTE_PLAN_REASON_CODE_ONLY_ELIGIBLE_PATH,
                validUntilUnixMS = 100_000L,
                generation = 7L,
                graphGeneration = 1L,
                graphSHA256 = "sha256:${"a".repeat(64)}",
                policySHA256 = "sha256:${"b".repeat(64)}",
                eligibleCandidateCount = 1L,
                networkContextID = "network:probe-diagnostic",
            ),
            recordedAt = 9L,
        )
}

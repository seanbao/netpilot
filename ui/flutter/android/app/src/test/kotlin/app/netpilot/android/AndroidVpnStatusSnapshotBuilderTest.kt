package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnStatusSnapshotBuilderTest {
    @Test
    fun buildCombinesBaseStatusRuntimeFlagsAndSubsystemStatus() {
        val status = AndroidVpnStatusSnapshotBuilder.build(
            tracker = AndroidVpnTrackerSnapshot(
                lifecycle = AndroidVpnLifecycleStatus.Running,
                transition = AndroidVpnTransitionPhase.Idle,
                transitionStartedUnixMs = null,
                transitionElapsedMs = null,
                transitionTimeoutMs = null,
                activeSinceUnixMs = 900L,
                activeElapsedMs = 100L,
                controlPort = 39_100,
                observedUnixMs = 1_000L,
                events = emptyList(),
            ),
            runtime = AndroidVpnServiceRuntimeSnapshot(
                serviceActive = true,
                tunActive = true,
                commandServerActive = true,
                runtimeMonitorActive = false,
                selfExcludedFromVpn = true,
                activeTunnelSnapshotSaved = true,
            ),
            runtimeMonitorStatus = runtimeMonitorSnapshot(
                connectionState = AndroidRuntimeMonitorConnectionState.Connected,
                eventCount = 200L,
            ),
        )

        assertEquals(true, status.hostRuntimeActive)
        assertEquals(true, status.ingressActive)
        assertEquals(true, status.controlEndpointActive)
        assertEquals("127.0.0.1", status.controlHost)
        assertEquals(39_100, status.controlPort)
        assertEquals(900L, status.activeSinceUnixMs)
        assertEquals(100L, status.activeElapsedMs)
        assertEquals(AndroidRuntimeMonitorConnectionState.Connected, status.monitor?.connectionState)
        assertEquals(200L, status.monitor?.eventCount)
    }

    @Test
    fun absentMonitorStaysAbsentAndRuntimeEvidenceRemainsExplicit() {
        val status = AndroidVpnStatusSnapshotBuilder.build(
            tracker = AndroidVpnTrackerSnapshot(
                lifecycle = AndroidVpnLifecycleStatus.Stopped,
                transition = AndroidVpnTransitionPhase.Idle,
                transitionStartedUnixMs = null,
                transitionElapsedMs = null,
                transitionTimeoutMs = null,
                activeSinceUnixMs = null,
                activeElapsedMs = null,
                controlPort = null,
                observedUnixMs = 1_000L,
                events = emptyList(),
            ),
            runtime = AndroidVpnServiceRuntimeSnapshot(
                serviceActive = false,
                tunActive = false,
                commandServerActive = false,
                runtimeMonitorActive = false,
                selfExcludedFromVpn = false,
                activeTunnelSnapshotSaved = false,
            ),
            runtimeMonitorStatus = null,
        )

        assertEquals(false, status.hostRuntimeActive)
        assertEquals(false, status.ingressActive)
        assertEquals(false, status.controlEndpointActive)
        assertEquals(null, status.controlHost)
        assertEquals(null, status.controlPort)
        assertEquals(null, status.monitor)
    }

    @Test
    fun routePlanStatusAndOutcomeRemainTypedInTunnelRuntimeProjection() {
        val monitor = runtimeMonitorSnapshot(
            connectionState = AndroidRuntimeMonitorConnectionState.Connected,
            eventCount = 1L,
        ).copy(
            adaptiveRoutePlanRefreshState = AndroidRoutePlanRefreshState.Ready,
            adaptiveRoutePlan = AndroidRoutePlanSnapshotStatus(
                installed = true,
                androidNetworkGeneration = 7L,
                networkGeneration = 3L,
                generation = 9L,
                contentSHA256 = "sha256:${"a".repeat(64)}",
                defaultPlan = AndroidRoutePlanDefaultStatus(
                    confidenceBPS = 8_000,
                    constraintClass = "fallback",
                    constraintSource = "profile_fallback",
                    eligibleCandidateCount = 2,
                    enforcementMode = "enforce",
                    hedgeDelayMS = 350,
                    primary = AndroidRoutePlanStatusPath("proxy_group", "AUTO"),
                    reasonCode = "highest_weighted_score",
                    secondary = AndroidRoutePlanStatusPath("direct", ""),
                    validUntilUnixMS = 10_000L,
                ),
                profileID = "profile-a",
                profileContentSHA256 = "sha256:${"b".repeat(64)}",
                graphSHA256 = "sha256:${"c".repeat(64)}",
                policySHA256 = "sha256:${"d".repeat(64)}",
                networkContextID = "network:opaque",
                planCount = 1,
                droppedPlanCount = 0,
                sourcePlanCount = 1,
            ),
            adaptiveRoutePlanOutcome = AndroidRoutePlanOutcomeStatus(
                generation = 9L,
                recommendedAdapter = "AUTO",
                winnerAdapter = "DIRECT",
                failedCandidateCount = 1,
                hedged = true,
                observedUnixMs = 1_000L,
            ),
        )
        val runtime = AndroidTunnelStatusProjector.runtime(
            AndroidTunnelRuntimeSnapshot(
                hostRuntimeActive = true,
                ingressActive = true,
                controlEndpointActive = true,
                nativeOwnerConfirmed = true,
                controlHost = "127.0.0.1",
                controlPort = 39_100,
                monitor = monitor,
                events = emptyList(),
                observedUnixMs = 1_000L,
                activeSinceUnixMs = 900L,
                activeElapsedMs = 100L,
                transition = AndroidVpnTransitionPhase.Idle,
                transitionStartedUnixMs = null,
                transitionElapsedMs = null,
                transitionTimeoutMs = null,
            ),
        )

        assertTrue(runtime.monitor.adaptiveRoutePlan.installed)
        assertEquals(9L, runtime.monitor.adaptiveRoutePlan.generation)
        assertEquals("AUTO", runtime.monitor.adaptiveRoutePlan.primary.name)
        assertEquals("DIRECT", runtime.monitor.adaptiveRoutePlanOutcome.winnerAdapter)
        assertTrue(runtime.monitor.adaptiveRoutePlanOutcome.hedged)
    }

    private fun runtimeMonitorSnapshot(
        connectionState: AndroidRuntimeMonitorConnectionState,
        eventCount: Long,
    ) = AndroidRuntimeMonitorSnapshot(
        connectionState = connectionState,
        eventCount = eventCount,
        observationReports = 0,
        observationsReported = 0,
        metricReports = 0,
        metricSamplesReported = 0,
        successfulMetricSamplesSkipped = 0,
        skippedEventCount = 0,
        probeQueued = 0,
        probeRun = 0,
        snapshotStages = 0,
        reportFailures = 0,
        lastError = "",
        pendingEventBatches = 0,
        droppedEventBatches = 0,
    )
}

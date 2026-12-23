package app.netpilot.android

import app.netpilot.contract.v1.AndroidVpnContinuityDiagnostics
import app.netpilot.contract.v1.AndroidVpnContinuitySample
import app.netpilot.contract.v1.UiTelemetryOwnerState
import app.netpilot.contract.v1.UiTelemetryTerminalKind
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidHostDiagnosticsProjectorTest {
    @Test
    fun `previous listener can be exported while disconnected without implying an active VPN`() {
        val sample = AndroidVpnContinuitySample.newBuilder()
            .setAwaitingUnderlay(true)
            .setHandoffExpired(7L)
            .build()
        val observation = AndroidActivityDiagnosticsObservation(
            runtime = AndroidRuntimeDiagnosticsSnapshot(
                app = null,
                device = null,
                batteryOptimizationIgnored = null,
                processExits = null,
                collectionFailures = emptyList(),
            ),
            flutter = null,
            uiTelemetryOwner = null,
            nativeInput = null,
            mainLooper = null,
            vpnDataPlane = null,
            collectionFailures = emptyList(),
            observedUnixMs = 1L,
            vpnContinuity = AndroidVpnContinuityDiagnostics.newBuilder().setPrevious(sample).build(),
        )
        val projected = AndroidHostDiagnosticsProjector.project(observation).android
        assertFalse(projected.hasVpnDataPlane())
        assertFalse(projected.vpnContinuity.hasCurrent())
        assertEquals(sample, projected.vpnContinuity.previous)
        assertFalse(AndroidHostDiagnosticsProjector.project(observation.copy(vpnContinuity = null)).hasAndroid())
    }

    @Test
    fun `telemetry owner remains typed even when Flutter persistence snapshot is unavailable`() {
        val activeTicket = AndroidActivityAsyncTicket(
            ownerGeneration = 7L,
            claimID = 11L,
            subjectGeneration = 3L,
        )
        val terminalTicket = AndroidActivityAsyncTicket(
            ownerGeneration = 7L,
            claimID = 10L,
            subjectGeneration = 3L,
        )
        val projected = AndroidHostDiagnosticsProjector.project(
            AndroidActivityDiagnosticsObservation(
                runtime = AndroidRuntimeDiagnosticsSnapshot(
                    app = null,
                    device = null,
                    batteryOptimizationIgnored = null,
                    processExits = null,
                    collectionFailures = emptyList(),
                ),
                flutter = null,
                uiTelemetryOwner = AndroidActivityAsyncOwnerSnapshot(
                    state = AndroidActivityAsyncOwnerState.Open,
                    ownerGeneration = 7L,
                    active = AndroidActivityAsyncTaskSnapshot(
                        ticket = activeTicket,
                        name = "ui-telemetry-active-delegate",
                        phase = AndroidActivityAsyncTaskPhase.Running,
                        admittedElapsedMs = 20L,
                    ),
                    lastTerminal = AndroidActivityAsyncTerminal(
                        ticket = terminalTicket,
                        name = "ui-telemetry-active-delegate",
                        kind = AndroidActivityAsyncTerminalKind.RunningDeadlineExceededOutcomeUnknown,
                        phase = AndroidActivityAsyncTaskPhase.Running,
                        admittedElapsedMs = 10L,
                        terminalElapsedMs = 40L,
                        detail = "bounded timeout",
                    ),
                    lastLateCompletion = null,
                    acceptedCount = 12L,
                    rejectedCount = 2L,
                    startTimeoutCount = 1L,
                    runningTimeoutCount = 3L,
                    lateCompletionCount = 4L,
                    laneRotationCount = 5L,
                    laneExhaustionCount = 6L,
                    terminalCallbackErrorCount = 7L,
                ),
                nativeInput = null,
                mainLooper = null,
                vpnDataPlane = null,
                collectionFailures = emptyList(),
                observedUnixMs = 1_000L,
            ),
        )

        assertTrue(projected.hasUi())
        assertFalse(projected.ui.hasCurrentSession())
        assertTrue(projected.ui.hasTelemetryOwner())
        with(projected.ui.telemetryOwner) {
            assertEquals(UiTelemetryOwnerState.UI_TELEMETRY_OWNER_STATE_OPEN, state)
            assertEquals(7L, ownerGeneration)
            assertTrue(hasActiveClaimId())
            assertEquals(11L, activeClaimId)
            assertTrue(hasLastTerminal())
            assertEquals(
                UiTelemetryTerminalKind
                    .UI_TELEMETRY_TERMINAL_KIND_RUNNING_DEADLINE_EXCEEDED_OUTCOME_UNKNOWN,
                lastTerminal,
            )
            assertEquals(12L, acceptedCount)
            assertEquals(2L, rejectedCount)
            assertEquals(1L, startTimeoutCount)
            assertEquals(3L, runningTimeoutCount)
            assertEquals(4L, lateCompletionCount)
            assertEquals(5L, laneRotationCount)
            assertEquals(6L, laneExhaustionCount)
            assertEquals(7L, terminalCallbackErrorCount)
        }
    }

    @Test
    fun `vpn data plane remains typed across tun dns underlay and protect boundaries`() {
        val projected = AndroidHostDiagnosticsProjector.project(
            AndroidActivityDiagnosticsObservation(
                runtime = AndroidRuntimeDiagnosticsSnapshot(
                    app = null,
                    device = null,
                    batteryOptimizationIgnored = null,
                    processExits = null,
                    collectionFailures = emptyList(),
                ),
                flutter = null,
                uiTelemetryOwner = null,
                nativeInput = null,
                mainLooper = null,
                vpnDataPlane = AndroidVpnDataPlaneDiagnosticsSnapshot(
                    serviceBinding = AndroidVpnServiceDiagnosticsBindingSnapshot(
                        servicePresent = true,
                        serviceGeneration = 4L,
                        tunnelSession = AndroidTunnelSessionCursor(
                            ref = AndroidTunnelSessionRef("3".repeat(64), 7L),
                            revision = 11L,
                            updatedUnixMs = 1_000L,
                        ),
                        resourceRevision = 8L,
                        resourceRouteAtomic = true,
                        capturedUnixMs = 1_900L,
                    ),
                    resourceRevision = 8L,
                    tunOpen = true,
                    networkMonitorRunning = true,
                    networkReady = true,
                    establishedVpnUnderlayApplied = true,
                    systemDnsPublished = true,
                    lastAcceptedNetworkRevision = 12L,
                    publishedSystemDnsServers = listOf("223.5.5.5", "223.5.5.5", "1.1.1.1"),
                    owningAppRoutedInsideVpn = true,
                    socketProtector = AndroidMihomoSocketProtectionSnapshot(
                        attached = true,
                        generation = 3L,
                        attemptCount = 7L,
                        successCount = 6L,
                        failureCount = 1L,
                        withoutOwnerCount = 2L,
                    ),
                    exactPhysicalRoute = AndroidVpnExactRouteDiagnosticsSnapshot(
                        serviceGeneration = 4L,
                        tunGeneration = 9L,
                        monitorGeneration = 2L,
                        transactionStateRevision = 6L,
                        networkRevision = 12L,
                        commitRevision = 3L,
                        routeGateGeneration = 5L,
                        networkHandle = 101L,
                        dnsServers = listOf("223.5.5.5", "1.1.1.1"),
                        running = true,
                        ready = true,
                        cleanupPending = false,
                        coordinatorPhase = AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED,
                        failureStage = null,
                        failureKind = null,
                        failureDetail = null,
                        sessionGeneration = 7L,
                        sessionRevision = 11L,
                        exactOwnerConsistent = true,
                        exactTunGenerationConsistent = true,
                        readyInvariantsSatisfied = true,
                        routeAttemptCount = 10L,
                        routeSuccessCount = 6L,
                        protectRejectedCount = 1L,
                        bindFailureCount = 1L,
                        staleLeaseRejectedCount = 1L,
                        invalidFdRejectedCount = 1L,
                    ),
                ),
                collectionFailures = emptyList(),
                observedUnixMs = 2_000L,
            ),
        )

        assertTrue(projected.hasAndroid())
        assertTrue(projected.android.hasVpnDataPlane())
        with(projected.android.vpnDataPlane) {
            assertEquals(8L, resourceRevision)
            assertTrue(tunOpen)
            assertTrue(networkMonitorRunning)
            assertTrue(networkReady)
            assertTrue(establishedVpnUnderlayApplied)
            assertTrue(systemDnsPublished)
            assertEquals(12L, lastAcceptedNetworkRevision)
            assertEquals(listOf("223.5.5.5", "1.1.1.1"), publishedSystemDnsServersList)
            assertTrue(socketProtectorAttached)
            assertEquals(3L, socketProtectorGeneration)
            assertEquals(7L, protectAttemptCount)
            assertEquals(6L, protectSuccessCount)
            assertEquals(1L, protectFailureCount)
            assertEquals(2L, protectWithoutOwnerCount)
            assertTrue(owningAppRoutedInsideVpn)
            assertTrue(hasServiceBinding())
            with(serviceBinding) {
                assertTrue(servicePresent)
                assertEquals(4L, serviceGeneration)
                assertEquals("3".repeat(64), tunnelSession.ref.opaqueId)
                assertEquals(7L, tunnelSession.ref.generation)
                assertEquals(11L, tunnelSession.revision)
                assertEquals(1_000L, tunnelSession.updatedUnixMs)
                assertEquals(8L, resourceRevision)
                assertTrue(resourceRouteAtomic)
                assertEquals(1_900L, capturedUnixMs)
            }
            assertTrue(hasExactPhysicalRoute())
            with(exactPhysicalRoute) {
                assertEquals(4L, serviceGeneration)
                assertEquals(9L, tunGeneration)
                assertEquals(2L, monitorGeneration)
                assertEquals(6L, transactionStateRevision)
                assertEquals(12L, networkRevision)
                assertEquals(3L, commitRevision)
                assertEquals(5L, routeGateGeneration)
                assertEquals(101L, networkHandle)
                assertEquals(listOf("223.5.5.5", "1.1.1.1"), dnsServersList)
                assertTrue(running)
                assertTrue(ready)
                assertFalse(cleanupPending)
                assertEquals("ATTACHED", coordinatorPhase)
                assertEquals(7L, sessionGeneration)
                assertEquals(11L, sessionRevision)
                assertTrue(exactOwnerConsistent)
                assertTrue(exactTunGenerationConsistent)
                assertTrue(readyInvariantsSatisfied)
                assertEquals(10L, routeAttemptCount)
                assertEquals(6L, routeSuccessCount)
                assertEquals(1L, protectRejectedCount)
                assertEquals(1L, bindFailureCount)
                assertEquals(1L, staleLeaseRejectedCount)
                assertEquals(1L, invalidFdRejectedCount)
                assertFalse(
                    toString().contains("3".repeat(64)),
                )
            }
        }
    }

    @Test
    fun `invalid exact route revisions and handle are omitted instead of normalized`() {
        val exact = AndroidHostDiagnosticsProjector.project(
            AndroidActivityDiagnosticsObservation(
                runtime = AndroidRuntimeDiagnosticsSnapshot(
                    app = null,
                    device = null,
                    batteryOptimizationIgnored = null,
                    processExits = null,
                    collectionFailures = emptyList(),
                ),
                flutter = null,
                uiTelemetryOwner = null,
                nativeInput = null,
                mainLooper = null,
                vpnDataPlane = AndroidVpnDataPlaneDiagnosticsSnapshot(
                    resourceRevision = null,
                    tunOpen = null,
                    networkMonitorRunning = false,
                    networkReady = null,
                    establishedVpnUnderlayApplied = null,
                    systemDnsPublished = null,
                    lastAcceptedNetworkRevision = null,
                    publishedSystemDnsServers = emptyList(),
                    owningAppRoutedInsideVpn = null,
                    socketProtector = AndroidMihomoSocketProtectionSnapshot(
                        attached = false,
                        generation = 0L,
                        attemptCount = 0L,
                        successCount = 0L,
                        failureCount = 0L,
                        withoutOwnerCount = 0L,
                    ),
                    exactPhysicalRoute = AndroidVpnExactRouteDiagnosticsSnapshot(
                        serviceGeneration = null,
                        tunGeneration = null,
                        monitorGeneration = 1L,
                        transactionStateRevision = 3L,
                        networkRevision = 0L,
                        commitRevision = null,
                        routeGateGeneration = null,
                        networkHandle = 0L,
                        dnsServers = emptyList(),
                        running = false,
                        ready = false,
                        cleanupPending = true,
                        coordinatorPhase =
                            AndroidPhysicalUnderlayCoordinatorPhase.CLEANUP_PENDING,
                        failureStage = "transaction-stop",
                        failureKind = "ROUTE_CLEAR_FAILED",
                        failureDetail = "clear failed",
                        sessionGeneration = null,
                        sessionRevision = null,
                        exactOwnerConsistent = false,
                        exactTunGenerationConsistent = false,
                        readyInvariantsSatisfied = false,
                    ),
                ),
                collectionFailures = emptyList(),
                observedUnixMs = 3_000L,
            ),
        ).android.vpnDataPlane.exactPhysicalRoute

        assertFalse(exact.hasTransactionStateRevision())
        assertFalse(exact.hasNetworkRevision())
        assertFalse(exact.hasNetworkHandle())
        assertTrue(exact.cleanupPending)
        assertEquals("clear failed", exact.failureDetail)
    }
}

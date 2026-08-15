package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnDataPlaneDiagnosticsCollectorTest {
    @Test
    fun `no Service is an atomic owner-fence absence without owner evidence`() {
        val snapshot = AndroidVpnDataPlaneDiagnosticsCollector.fromNoService(
            legacySocketProtector = LEGACY_PROTECTOR,
            capturedUnixMs = 2_000L,
        )

        assertFalse(snapshot.serviceBinding.servicePresent)
        assertTrue(snapshot.serviceBinding.resourceRouteAtomic)
        assertEquals(2_000L, snapshot.serviceBinding.capturedUnixMs)
        assertNull(snapshot.serviceBinding.serviceGeneration)
        assertNull(snapshot.serviceBinding.tunnelSession)
        assertNull(snapshot.serviceBinding.resourceRevision)
        assertNull(snapshot.exactPhysicalRoute)
    }

    @Test
    fun `exact route is assembled from one resource and route pair without bridge counters`() {
        val snapshot = AndroidVpnDataPlaneDiagnosticsCollector.fromBundle(
            bundle = AndroidVpnServiceDataPlaneEvidenceBundle(
                serviceGeneration = 4L,
                resources = completeResources(),
                physicalUnderlay = readyRoute(),
                capturedUnixMs = 2_000L,
            ),
            legacySocketProtector = LEGACY_PROTECTOR,
        )

        val exact = checkNotNull(snapshot.exactPhysicalRoute)
        val binding = snapshot.serviceBinding
        assertTrue(binding.servicePresent)
        assertEquals(4L, binding.serviceGeneration)
        assertEquals(OWNER.sessionCursor, binding.tunnelSession)
        assertEquals(8L, binding.resourceRevision)
        assertTrue(binding.resourceRouteAtomic)
        assertEquals(4L, exact.serviceGeneration)
        assertEquals(9L, exact.tunGeneration)
        assertEquals(2L, exact.monitorGeneration)
        assertEquals(6L, exact.transactionStateRevision)
        assertEquals(12L, exact.networkRevision)
        assertEquals(3L, exact.commitRevision)
        assertEquals(5L, exact.routeGateGeneration)
        assertEquals(101L, exact.networkHandle)
        assertEquals(listOf("223.5.5.5", "1.1.1.1"), exact.dnsServers)
        assertEquals(AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED, exact.coordinatorPhase)
        assertEquals(7L, exact.sessionGeneration)
        assertEquals(11L, exact.sessionRevision)
        assertTrue(exact.exactOwnerConsistent)
        assertTrue(exact.exactTunGenerationConsistent)
        assertTrue(exact.readyInvariantsSatisfied)
        assertEquals(10L, exact.routeAttemptCount)
        assertEquals(6L, exact.routeSuccessCount)
        assertEquals(1L, exact.protectRejectedCount)
        assertEquals(1L, exact.bindFailureCount)
        assertEquals(1L, exact.staleLeaseRejectedCount)
        assertEquals(1L, exact.invalidFdRejectedCount)
        assertEquals(99L, snapshot.socketProtector.attemptCount)
    }

    @Test
    fun `stale inactive owner and mixed tun generations fail exact readiness`() {
        val resources = completeResources().copy(
            commandServerActive = false,
            // A detached component retaining its owner is inconsistent even if other owners match.
            commandOwner = REF,
            tunGeneration = 10L,
            pendingTunGeneration = 9L,
        )
        val route = readyRoute().copy(transactionStateRevision = 5L)

        val exact = checkNotNull(
            AndroidVpnDataPlaneDiagnosticsCollector.fromBundle(
                bundle = AndroidVpnServiceDataPlaneEvidenceBundle(
                    serviceGeneration = 4L,
                    resources = resources,
                    physicalUnderlay = route,
                    capturedUnixMs = 2_000L,
                ),
                legacySocketProtector = LEGACY_PROTECTOR,
            ).exactPhysicalRoute,
        )

        assertFalse(exact.exactOwnerConsistent)
        assertFalse(exact.exactTunGenerationConsistent)
        assertFalse(exact.readyInvariantsSatisfied)
    }

    @Test
    fun `Service without a bound capability never claims an atomic resource capture`() {
        val snapshot = AndroidVpnDataPlaneDiagnosticsCollector.fromBundle(
            bundle = AndroidVpnServiceDataPlaneEvidenceBundle(
                serviceGeneration = 4L,
                resources = null,
                physicalUnderlay = null,
                capturedUnixMs = 2_000L,
            ),
            legacySocketProtector = LEGACY_PROTECTOR,
        )

        assertTrue(snapshot.serviceBinding.servicePresent)
        assertEquals(4L, snapshot.serviceBinding.serviceGeneration)
        assertFalse(snapshot.serviceBinding.resourceRouteAtomic)
        assertNull(snapshot.resourceRevision)
        assertNull(snapshot.exactPhysicalRoute)
    }

    @Test
    fun `bound capability publishes an atomic revision-zero empty vector`() {
        val snapshot = AndroidVpnDataPlaneDiagnosticsCollector.fromBundle(
            bundle = AndroidVpnServiceDataPlaneEvidenceBundle(
                serviceGeneration = 4L,
                resources = completeResources().copy(
                    resourceRevision = 0L,
                    declaredOwner = null,
                    commandOwner = null,
                    monitorOwner = null,
                    tunOwner = null,
                    commandServerActive = false,
                    runtimeMonitorActive = false,
                    tunOpen = false,
                    networkMonitorRunning = false,
                    networkReady = false,
                    tunGeneration = null,
                ),
                physicalUnderlay = AndroidVpnPhysicalUnderlayRuntimeSnapshot.EMPTY,
                capturedUnixMs = 2_000L,
            ),
            legacySocketProtector = LEGACY_PROTECTOR,
        )

        assertTrue(snapshot.serviceBinding.servicePresent)
        assertTrue(snapshot.serviceBinding.resourceRouteAtomic)
        assertEquals(0L, snapshot.serviceBinding.resourceRevision)
        assertNull(snapshot.serviceBinding.tunnelSession)
        assertEquals(4L, snapshot.exactPhysicalRoute?.serviceGeneration)
        assertFalse(checkNotNull(snapshot.exactPhysicalRoute).running)
    }

    @Test
    fun `bundle rejects resource and route snapshots with different monitor states`() {
        assertThrows(IllegalArgumentException::class.java) {
            AndroidVpnServiceDataPlaneEvidenceBundle(
                serviceGeneration = 4L,
                resources = completeResources(),
                physicalUnderlay = readyRoute().copy(running = false),
                capturedUnixMs = 2_000L,
            )
        }
    }

    private fun completeResources() = AndroidPlatformVpnServiceResourceEvidence(
        resourceRevision = 8L,
        declaredOwner = OWNER,
        commandOwner = REF,
        monitorOwner = REF,
        tunOwner = REF,
        commandServerActive = true,
        runtimeMonitorActive = true,
        tunOpen = true,
        networkMonitorRunning = true,
        networkReady = true,
        selfExcludedFromVpn = false,
        tunGeneration = 9L,
        pendingTunGeneration = null,
        closingTunGeneration = null,
    )

    private fun readyRoute() = AndroidVpnPhysicalUnderlayRuntimeSnapshot(
        running = true,
        ready = true,
        cleanupPending = false,
        physicalEpoch = AndroidVpnPhysicalEpoch(
            serviceGeneration = 4L,
            tunGeneration = 9L,
        ),
        monitorGeneration = 2L,
        coordinatorPhase = AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED,
        transactionStateRevision = 6L,
        networkRevision = 12L,
        commitRevision = 3L,
        routeGateGeneration = 5L,
        networkHandle = 101L,
        dnsServers = listOf("223.5.5.5", "1.1.1.1"),
        failureStage = null,
        failureKind = null,
        failureDetail = null,
        socketRouteTelemetry = EXACT_ROUTE_TELEMETRY,
    )

    private companion object {
        val REF = AndroidTunnelSessionRef("3".repeat(64), 7L)
        val OWNER = AndroidTunnelArtifactOwner(
            sessionCursor = AndroidTunnelSessionCursor(
                ref = REF,
                revision = 11L,
                updatedUnixMs = 1_000L,
            ),
            artifact = AndroidTunnelArtifactDescriptor(
                content = AndroidTunnelArtifactContentIdentity(
                    sha256 = "a".repeat(64),
                    sizeBytes = 1L,
                ),
                provenance = AndroidTunnelArtifactProvenance(
                    sourceStateVersion = AndroidCoreStateVersion(
                        lineage = "s1:${"b".repeat(32)}",
                        generation = 1L,
                    ),
                    smartRouting = false,
                ),
            ),
        )
        val LEGACY_PROTECTOR = AndroidMihomoSocketProtectionSnapshot(
            attached = true,
            generation = 3L,
            attemptCount = 99L,
            successCount = 98L,
            failureCount = 1L,
            withoutOwnerCount = 2L,
        )
        val EXACT_ROUTE_TELEMETRY = AndroidExactSocketRouteTelemetrySnapshot(
            totalAttemptCount = 10L,
            successCount = 6L,
            protectRejectedCount = 1L,
            bindOrDuplicateFailureCount = 1L,
            staleLeaseRejectedCount = 1L,
            invalidFdCount = 1L,
            inFlightCount = 0L,
        )
    }
}

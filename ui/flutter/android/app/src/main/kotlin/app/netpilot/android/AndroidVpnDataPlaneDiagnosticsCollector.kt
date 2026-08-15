package app.netpilot.android

/**
 * Captures one process-local view of the Android VPN ingress, default-network handoff and Mihomo
 * socket-protection boundary. It never reads durable state and never mutates VPN resources.
 */
internal object AndroidVpnDataPlaneDiagnosticsCollector {
    fun snapshot(): AndroidVpnDataPlaneDiagnosticsSnapshot {
        val bundle = AndroidVpnProcessController.dataPlaneEvidenceBundle()
        if (bundle == null) {
            return fromNoService(
                legacySocketProtector = AndroidMihomoPlatformBridge.telemetrySnapshot(),
                capturedUnixMs = System.currentTimeMillis(),
            )
        }
        // Legacy bridge counters are process cumulative and are intentionally copied after the
        // exact Service-owner bracket. They are never part of the atomic resource/route claim.
        return fromBundle(
            bundle = bundle,
            legacySocketProtector = AndroidMihomoPlatformBridge.telemetrySnapshot(),
        )
    }

    internal fun fromNoService(
        legacySocketProtector: AndroidMihomoSocketProtectionSnapshot,
        capturedUnixMs: Long,
    ): AndroidVpnDataPlaneDiagnosticsSnapshot = fromEvidence(
        resources = null,
        route = null,
        legacySocketProtector = legacySocketProtector,
        serviceBinding = AndroidVpnServiceDiagnosticsBindingSnapshot(
            servicePresent = false,
            serviceGeneration = null,
            tunnelSession = null,
            resourceRevision = null,
            resourceRouteAtomic = true,
            capturedUnixMs = capturedUnixMs,
        ),
    )

    internal fun fromBundle(
        bundle: AndroidVpnServiceDataPlaneEvidenceBundle,
        legacySocketProtector: AndroidMihomoSocketProtectionSnapshot,
    ): AndroidVpnDataPlaneDiagnosticsSnapshot {
        return fromEvidence(
            resources = bundle.resources,
            route = bundle.physicalUnderlay,
            legacySocketProtector = legacySocketProtector,
            serviceBinding = AndroidVpnServiceDiagnosticsBindingSnapshot(
                servicePresent = true,
                serviceGeneration = bundle.serviceGeneration,
                tunnelSession = bundle.resources?.declaredOwner?.sessionCursor,
                resourceRevision = bundle.resources?.resourceRevision,
                resourceRouteAtomic = bundle.resources != null,
                capturedUnixMs = bundle.capturedUnixMs,
            ),
        )
    }

    private fun fromEvidence(
        resources: AndroidPlatformVpnServiceResourceEvidence?,
        route: AndroidVpnPhysicalUnderlayRuntimeSnapshot?,
        legacySocketProtector: AndroidMihomoSocketProtectionSnapshot,
        serviceBinding: AndroidVpnServiceDiagnosticsBindingSnapshot,
    ): AndroidVpnDataPlaneDiagnosticsSnapshot {
        return AndroidVpnDataPlaneDiagnosticsSnapshot(
            serviceBinding = serviceBinding,
            resourceRevision = resources?.resourceRevision,
            tunOpen = resources?.tunOpen,
            networkMonitorRunning = route?.running ?: false,
            networkReady = resources?.networkReady,
            // Legacy fields are dual-written from the exact committed tuple during migration.
            establishedVpnUnderlayApplied = route?.ready,
            systemDnsPublished = route?.let { it.ready && it.dnsServers.isNotEmpty() },
            lastAcceptedNetworkRevision = route?.networkRevision,
            publishedSystemDnsServers = route?.dnsServers.orEmpty(),
            owningAppRoutedInsideVpn = resources
                ?.takeIf { it.tunOpen }
                ?.let { !it.selfExcludedFromVpn },
            socketProtector = legacySocketProtector,
            exactPhysicalRoute = route?.let {
                exactRoute(
                    resources = resources,
                    route = it,
                    capturedServiceGeneration = serviceBinding.serviceGeneration,
                )
            },
        )
    }

    private fun exactRoute(
        resources: AndroidPlatformVpnServiceResourceEvidence?,
        route: AndroidVpnPhysicalUnderlayRuntimeSnapshot,
        capturedServiceGeneration: Long?,
    ): AndroidVpnExactRouteDiagnosticsSnapshot {
        val expectedSession = resources?.declaredOwner?.sessionCursor
        val sessionToken = expectedSession?.ref?.token
        val exactOwnerConsistent = exactOwnerConsistent(resources)
        val routeTunGeneration = route.physicalEpoch?.tunGeneration
        val exactTunGenerationConsistent =
            exactTunGenerationConsistent(resources, routeTunGeneration)
        val readyInvariantsSatisfied =
            route.running &&
                route.ready &&
                !route.cleanupPending &&
                resources != null &&
                resources.networkMonitorRunning &&
                resources.networkReady &&
                resources.resourceRevision >= 0L &&
                resources.resourceRevision % 2L == 0L &&
                resources.tunOpen &&
                resources.tunGeneration != null &&
                resources.pendingTunGeneration == null &&
                resources.closingTunGeneration == null &&
                route.physicalEpoch?.serviceGeneration?.let { it > 0L } == true &&
                routeTunGeneration?.let { it > 0L } == true &&
                route.monitorGeneration > 0L &&
                route.coordinatorPhase == AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED &&
                route.transactionStateRevision?.let { it >= 0L && it % 2L == 0L } == true &&
                route.networkRevision?.let { it > 0L } == true &&
                route.commitRevision?.let { it > 0L } == true &&
                route.routeGateGeneration?.let { it > 0L } == true &&
                route.networkHandle?.let { it > 0L } == true &&
                route.dnsServers.isNotEmpty() &&
                route.dnsServers.all(String::isNotBlank) &&
                expectedSession?.ref?.generation?.let { it > 0L } == true &&
                expectedSession.revision.let { it > 0L } &&
                exactOwnerConsistent &&
                exactTunGenerationConsistent
        return AndroidVpnExactRouteDiagnosticsSnapshot(
            serviceGeneration = route.physicalEpoch?.serviceGeneration ?: capturedServiceGeneration,
            tunGeneration = routeTunGeneration,
            monitorGeneration = route.monitorGeneration.takeIf { it > 0L },
            transactionStateRevision = route.transactionStateRevision,
            networkRevision = route.networkRevision,
            commitRevision = route.commitRevision,
            routeGateGeneration = route.routeGateGeneration,
            networkHandle = route.networkHandle,
            dnsServers = route.dnsServers.toList(),
            running = route.running,
            ready = route.ready,
            cleanupPending = route.cleanupPending,
            coordinatorPhase = route.coordinatorPhase,
            failureStage = redactSessionToken(route.failureStage, sessionToken),
            failureKind = redactSessionToken(route.failureKind, sessionToken),
            failureDetail = redactSessionToken(route.failureDetail, sessionToken),
            sessionGeneration = expectedSession?.ref?.generation,
            sessionRevision = expectedSession?.revision,
            exactOwnerConsistent = exactOwnerConsistent,
            exactTunGenerationConsistent = exactTunGenerationConsistent,
            readyInvariantsSatisfied = readyInvariantsSatisfied,
            routeAttemptCount = route.socketRouteTelemetry.totalAttemptCount,
            routeSuccessCount = route.socketRouteTelemetry.successCount,
            protectRejectedCount = route.socketRouteTelemetry.protectRejectedCount,
            bindFailureCount = route.socketRouteTelemetry.bindOrDuplicateFailureCount,
            staleLeaseRejectedCount = route.socketRouteTelemetry.staleLeaseRejectedCount,
            invalidFdRejectedCount = route.socketRouteTelemetry.invalidFdCount,
        )
    }

    private fun exactOwnerConsistent(
        resources: AndroidPlatformVpnServiceResourceEvidence?,
    ): Boolean {
        resources ?: return false
        val expected = resources.declaredOwner?.sessionCursor?.ref
        if (expected == null) {
            return !resources.commandServerActive &&
                !resources.runtimeMonitorActive &&
                !resources.tunOpen &&
                resources.commandOwner == null &&
                resources.monitorOwner == null &&
                resources.tunOwner == null
        }
        return (
            if (resources.commandServerActive) {
                resources.commandOwner == expected
            } else {
                resources.commandOwner == null
            }
        ) &&
            (
                if (resources.runtimeMonitorActive) {
                    resources.monitorOwner == expected
                } else {
                    resources.monitorOwner == null
                }
            ) &&
            (
                if (resources.tunOpen) {
                    resources.tunOwner == expected
                } else {
                    resources.tunOwner == null
                }
            )
    }

    private fun exactTunGenerationConsistent(
        resources: AndroidPlatformVpnServiceResourceEvidence?,
        routeTunGeneration: Long?,
    ): Boolean {
        resources ?: return false
        val resourceGenerations = listOfNotNull(
            resources.tunGeneration,
            resources.pendingTunGeneration,
            resources.closingTunGeneration,
        )
        return if (routeTunGeneration == null) {
            resourceGenerations.isEmpty()
        } else {
            resourceGenerations.isNotEmpty() &&
                resourceGenerations.all { it == routeTunGeneration }
        }
    }

    private fun redactSessionToken(
        value: String?,
        sessionToken: String?,
    ): String? = if (value == null || sessionToken.isNullOrEmpty()) {
        value
    } else {
        value.replace(sessionToken, REDACTED_SESSION_TOKEN)
    }

    private const val REDACTED_SESSION_TOKEN = "<redacted-session>"
}

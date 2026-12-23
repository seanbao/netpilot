package app.netpilot.android

import app.netpilot.contract.v1.AndroidApplicationExitInfo
import app.netpilot.contract.v1.AndroidBatteryOptimizationState
import app.netpilot.contract.v1.AndroidDeviceDiagnostics
import app.netpilot.contract.v1.AndroidHostDiagnostics
import app.netpilot.contract.v1.AndroidMainLooperDiagnostics
import app.netpilot.contract.v1.AndroidOsDiagnostics
import app.netpilot.contract.v1.AndroidVpnDataPlaneDiagnostics
import app.netpilot.contract.v1.AndroidVpnExactRouteDiagnostics
import app.netpilot.contract.v1.AndroidVpnServiceDiagnosticsBinding
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.HostApplicationDiagnostics
import app.netpilot.contract.v1.HostDiagnosticCollectionIssue
import app.netpilot.contract.v1.HostDiagnosticSection
import app.netpilot.contract.v1.HostDiagnosticsSnapshot
import app.netpilot.contract.v1.PointerInputDiagnostics
import app.netpilot.contract.v1.UiFrameDiagnostics
import app.netpilot.contract.v1.UiHostDiagnostics
import app.netpilot.contract.v1.UiSessionDiagnostics
import app.netpilot.contract.v1.UiTelemetryOwnerDiagnostics
import app.netpilot.contract.v1.UiTelemetryOwnerState
import app.netpilot.contract.v1.UiTelemetryTerminalKind
import app.netpilot.contract.v1.UiWatchdogDiagnostics
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelSessionRef

/** Presence-aware OP218 projection from one Activity-owned typed observation. */
internal object AndroidHostDiagnosticsProjector {
    fun project(source: AndroidActivityDiagnosticsObservation): HostDiagnosticsSnapshot {
        val builder = HostDiagnosticsSnapshot.newBuilder()
        source.observedUnixMs.takeIf { it > 0 }?.let(builder::setObservedUnixMs)
        source.runtime.app?.let { builder.app = app(it) }
        ui(source.flutter, source.uiTelemetryOwner)?.let { builder.ui = it }
        android(source)?.let { builder.android = it }

        source.runtime.collectionFailures.forEach { failure ->
            builder.addCollectionIssues(issue(section(failure.label), failure))
        }
        source.collectionFailures.forEach { failure ->
            builder.addCollectionIssues(issue(section(failure.label), failure))
        }
        return builder.build()
    }

    private fun app(value: AndroidRuntimeAppInfo): HostApplicationDiagnostics {
        val builder = HostApplicationDiagnostics.newBuilder()
        value.packageName.takeIf(String::isNotBlank)?.let(builder::setApplicationId)
        value.versionName.takeIf(String::isNotBlank)?.let(builder::setVersionName)
        value.versionCode.takeIf { it > 0 }?.let(builder::setVersionCode)
        return builder.build()
    }

    private fun ui(
        value: AndroidFlutterDiagnosticsSnapshot?,
        telemetryOwner: AndroidActivityAsyncOwnerSnapshot?,
    ): UiHostDiagnostics? {
        if (value == null && telemetryOwner == null) return null
        val builder = UiHostDiagnostics.newBuilder()
        value?.currentSession?.let { builder.currentSession = session(it) }
        value?.currentFrames?.let { builder.currentFrames = frames(it) }
        value?.currentInput?.let { builder.currentInput = pointer(it) }
        value?.previousSession?.let { builder.previousSession = session(it) }
        value?.previousFrames?.let { builder.previousFrames = frames(it) }
        value?.previousInput?.let { builder.previousInput = pointer(it) }
        value?.watchdog?.let { builder.watchdog = watchdog(it) }
        telemetryOwner?.let { builder.telemetryOwner = telemetryOwnerDiagnostics(it) }
        return builder.build()
    }

    private fun telemetryOwnerDiagnostics(
        value: AndroidActivityAsyncOwnerSnapshot,
    ): UiTelemetryOwnerDiagnostics {
        val builder = UiTelemetryOwnerDiagnostics.newBuilder()
            .setState(value.state.toProto())
            .setOwnerGeneration(value.ownerGeneration.coerceAtLeast(0))
            .setAcceptedCount(value.acceptedCount.coerceAtLeast(0))
            .setRejectedCount(value.rejectedCount.coerceAtLeast(0))
            .setStartTimeoutCount(value.startTimeoutCount.coerceAtLeast(0))
            .setRunningTimeoutCount(value.runningTimeoutCount.coerceAtLeast(0))
            .setLateCompletionCount(value.lateCompletionCount.coerceAtLeast(0))
            .setLaneRotationCount(value.laneRotationCount.coerceAtLeast(0))
            .setLaneExhaustionCount(value.laneExhaustionCount.coerceAtLeast(0))
            .setTerminalCallbackErrorCount(value.terminalCallbackErrorCount.coerceAtLeast(0))
        value.active?.ticket?.claimID?.takeIf { it > 0 }?.let(builder::setActiveClaimId)
        value.lastTerminal?.kind?.let { builder.lastTerminal = it.toProto() }
        return builder.build()
    }

    private fun AndroidActivityAsyncOwnerState.toProto(): UiTelemetryOwnerState = when (this) {
        AndroidActivityAsyncOwnerState.Open ->
            UiTelemetryOwnerState.UI_TELEMETRY_OWNER_STATE_OPEN
        AndroidActivityAsyncOwnerState.Poisoned ->
            UiTelemetryOwnerState.UI_TELEMETRY_OWNER_STATE_POISONED
        AndroidActivityAsyncOwnerState.Closed ->
            UiTelemetryOwnerState.UI_TELEMETRY_OWNER_STATE_CLOSED
    }

    private fun AndroidActivityAsyncTerminalKind.toProto(): UiTelemetryTerminalKind = when (this) {
        AndroidActivityAsyncTerminalKind.Succeeded ->
            UiTelemetryTerminalKind.UI_TELEMETRY_TERMINAL_KIND_SUCCEEDED
        AndroidActivityAsyncTerminalKind.ActionFailed ->
            UiTelemetryTerminalKind.UI_TELEMETRY_TERMINAL_KIND_ACTION_FAILED
        AndroidActivityAsyncTerminalKind.StartDeadlineExceeded ->
            UiTelemetryTerminalKind.UI_TELEMETRY_TERMINAL_KIND_START_DEADLINE_EXCEEDED
        AndroidActivityAsyncTerminalKind.RunningDeadlineExceededOutcomeUnknown ->
            UiTelemetryTerminalKind
                .UI_TELEMETRY_TERMINAL_KIND_RUNNING_DEADLINE_EXCEEDED_OUTCOME_UNKNOWN
        AndroidActivityAsyncTerminalKind.RunningDeadlineUnavailableBeforeAction ->
            UiTelemetryTerminalKind
                .UI_TELEMETRY_TERMINAL_KIND_RUNNING_DEADLINE_UNAVAILABLE_BEFORE_ACTION
        AndroidActivityAsyncTerminalKind.RejectedCapacity ->
            UiTelemetryTerminalKind.UI_TELEMETRY_TERMINAL_KIND_REJECTED_CAPACITY
        AndroidActivityAsyncTerminalKind.RejectedDeadlineLane ->
            UiTelemetryTerminalKind.UI_TELEMETRY_TERMINAL_KIND_REJECTED_DEADLINE_LANE
        AndroidActivityAsyncTerminalKind.RejectedExecutionLane ->
            UiTelemetryTerminalKind.UI_TELEMETRY_TERMINAL_KIND_REJECTED_EXECUTION_LANE
        AndroidActivityAsyncTerminalKind.RejectedSynchronousExecution ->
            UiTelemetryTerminalKind.UI_TELEMETRY_TERMINAL_KIND_REJECTED_SYNCHRONOUS_EXECUTION
        AndroidActivityAsyncTerminalKind.RejectedOwnerPoisoned ->
            UiTelemetryTerminalKind.UI_TELEMETRY_TERMINAL_KIND_REJECTED_OWNER_POISONED
        AndroidActivityAsyncTerminalKind.RejectedOwnerClosed ->
            UiTelemetryTerminalKind.UI_TELEMETRY_TERMINAL_KIND_REJECTED_OWNER_CLOSED
        AndroidActivityAsyncTerminalKind.ClosedBeforeStart ->
            UiTelemetryTerminalKind.UI_TELEMETRY_TERMINAL_KIND_CLOSED_BEFORE_START
        AndroidActivityAsyncTerminalKind.ClosedOutcomeUnknown ->
            UiTelemetryTerminalKind.UI_TELEMETRY_TERMINAL_KIND_CLOSED_OUTCOME_UNKNOWN
    }

    private fun session(value: AndroidUiSessionSnapshot): UiSessionDiagnostics {
        val builder = UiSessionDiagnostics.newBuilder()
        value.sessionId.takeIf(String::isNotBlank)?.let(builder::setSessionId)
        value.sequence?.takeIf { it >= 0 }?.let(builder::setSequence)
        value.startedUnixMs?.takeIf { it > 0 }?.let(builder::setStartedUnixMs)
        value.lastHeartbeatUnixMs?.takeIf { it > 0 }?.let(builder::setLastHeartbeatUnixMs)
        value.lastForegroundUnixMs?.takeIf { it > 0 }?.let(builder::setLastForegroundUnixMs)
        builder.heartbeatCount = value.heartbeatCount.coerceAtLeast(0)
        value.lastHeartbeatGapMs?.takeIf { it >= 0 }?.let(builder::setLastHeartbeatGapMs)
        builder.maxHeartbeatGapMs = value.maxHeartbeatGapMs.coerceAtLeast(0)
        value.lastEventLoopLagMs?.takeIf { it >= 0 }?.let(builder::setLastEventLoopLagMs)
        builder.maxEventLoopLagMs = value.maxEventLoopLagMs.coerceAtLeast(0)
        builder.maxForegroundGapMs = value.maxForegroundGapMs.coerceAtLeast(0)
        value.tabIndex?.takeIf { it >= 0 }?.let(builder::setTabIndex)
        builder.busy = value.busy
        value.busyPhase?.takeIf(String::isNotBlank)?.let(builder::setBusyPhase)
        builder.runtimeRefreshInProgress = value.runtimeRefreshInProgress
        builder.startupSelfTestInProgress = value.startupSelfTestInProgress
        builder.exportDiagnosticsInProgress = value.exportDiagnosticsInProgress
        value.lifecycle?.let(builder::setLifecycle)
        value.tunnelState?.let(builder::setTunnelState)
        builder.cleanShutdown = value.cleanShutdown
        value.endedUnixMs?.takeIf { it > 0 }?.let(builder::setEndedUnixMs)
        value.endReason?.takeIf(String::isNotBlank)?.let(builder::setEndReason)
        value.restartGapMs?.takeIf { it >= 0 }?.let(builder::setRestartGapMs)
        value.sinceLastForegroundMs?.takeIf { it >= 0 }
            ?.let(builder::setSinceLastForegroundMs)
        return builder.build()
    }

    private fun frames(value: AndroidUiFrameSnapshot): UiFrameDiagnostics {
        val builder = UiFrameDiagnostics.newBuilder()
            .setFrameCount(value.frameCount.coerceAtLeast(0))
            .setSlowFrameCount(value.slowFrameCount.coerceAtLeast(0))
            .setFrozenFrameCount(value.frozenFrameCount.coerceAtLeast(0))
            .setMaxBuildMs(value.maxBuildMs.coerceAtLeast(0))
            .setMaxRasterMs(value.maxRasterMs.coerceAtLeast(0))
            .setMaxTotalMs(value.maxTotalMs.coerceAtLeast(0))
        value.lastSlowFrameUnixMs?.takeIf { it > 0 }?.let(builder::setLastSlowFrameUnixMs)
        return builder.build()
    }

    private fun pointer(value: AndroidPointerInputSnapshot): PointerInputDiagnostics {
        val builder = PointerInputDiagnostics.newBuilder()
            .setPointerDownCount(value.pointerDownCount.coerceAtLeast(0))
            .setPointerUpCount(value.pointerUpCount.coerceAtLeast(0))
            .setPointerCancelCount(value.pointerCancelCount.coerceAtLeast(0))
        value.lastPointerDownUnixMs?.takeIf { it > 0 }?.let(builder::setLastPointerDownUnixMs)
        value.lastPointerUpUnixMs?.takeIf { it > 0 }?.let(builder::setLastPointerUpUnixMs)
        value.lastPointerCancelUnixMs?.takeIf { it > 0 }
            ?.let(builder::setLastPointerCancelUnixMs)
        value.lastPointerUnixMs?.takeIf { it > 0 }?.let(builder::setLastPointerUnixMs)
        value.lastPointerKind?.let(builder::setLastPointerKind)
        value.lastPointerAgeMs?.takeIf { it >= 0 }?.let(builder::setLastPointerAgeMs)
        return builder.build()
    }

    private fun watchdog(value: AndroidUiWatchdogSnapshot): UiWatchdogDiagnostics {
        val builder = UiWatchdogDiagnostics.newBuilder()
            .setStallCount(value.stallCount.coerceAtLeast(0))
            .setMaxStallAgeMs(value.maxStallAgeMs.coerceAtLeast(0))
        value.lastStallUnixMs?.takeIf { it > 0 }?.let(builder::setLastStallUnixMs)
        value.lastStallAgeMs?.takeIf { it >= 0 }?.let(builder::setLastStallAgeMs)
        value.lastStallSessionId?.takeIf(String::isNotBlank)
            ?.let(builder::setLastStallSessionId)
        value.lastStallLifecycle?.let(builder::setLastStallLifecycle)
        value.lastStallTunnelState?.let(builder::setLastStallTunnelState)
        value.lastStallBusyPhase?.takeIf(String::isNotBlank)
            ?.let(builder::setLastStallBusyPhase)
        return builder.build()
    }

    private fun android(source: AndroidActivityDiagnosticsObservation): AndroidHostDiagnostics? {
        val runtime = source.runtime
        if (
            runtime.device == null && runtime.batteryOptimizationIgnored == null &&
            runtime.processExits == null && source.nativeInput == null && source.mainLooper == null &&
            source.vpnDataPlane == null && source.vpnContinuity == null
        ) {
            return null
        }
        val builder = AndroidHostDiagnostics.newBuilder()
        runtime.device?.let { device ->
            val os = AndroidOsDiagnostics.newBuilder()
            device.sdkInt.takeIf { it > 0 }?.let(os::setSdkInt)
            device.release.takeIf(String::isNotBlank)?.let(os::setRelease)
            builder.os = os.build()

            val hardware = AndroidDeviceDiagnostics.newBuilder()
            device.manufacturer.takeIf(String::isNotBlank)?.let(hardware::setManufacturer)
            device.model.takeIf(String::isNotBlank)?.let(hardware::setModel)
            device.brand.takeIf(String::isNotBlank)?.let(hardware::setBrand)
            hardware.addAllSupportedAbis(device.abis.filter(String::isNotBlank))
            builder.device = hardware.build()
        }
        runtime.batteryOptimizationIgnored?.let { ignored ->
            builder.batteryOptimization = if ((runtime.device?.sdkInt ?: 0) in 1..22) {
                AndroidBatteryOptimizationState.ANDROID_BATTERY_OPTIMIZATION_STATE_NOT_APPLICABLE
            } else if (ignored) {
                AndroidBatteryOptimizationState.ANDROID_BATTERY_OPTIMIZATION_STATE_EXEMPT
            } else {
                AndroidBatteryOptimizationState.ANDROID_BATTERY_OPTIMIZATION_STATE_NOT_EXEMPT
            }
        }
        source.mainLooper?.let { builder.mainLooper = mainLooper(it) }
        source.nativeInput?.let { input ->
            builder.nativeInput = pointer(input.current)
            builder.previousNativeInput = pointer(input.previous)
        }
        runtime.processExits?.forEach { builder.addRecentApplicationExits(it.toProto()) }
        source.vpnContinuity?.let { builder.vpnContinuity = it }
        source.vpnDataPlane?.let { builder.vpnDataPlane = vpnDataPlane(it) }
        return builder.build()
    }

    private fun vpnDataPlane(
        value: AndroidVpnDataPlaneDiagnosticsSnapshot,
    ): AndroidVpnDataPlaneDiagnostics {
        val builder = AndroidVpnDataPlaneDiagnostics.newBuilder()
            .setServiceBinding(serviceBinding(value.serviceBinding))
            .setNetworkMonitorRunning(value.networkMonitorRunning)
            .addAllPublishedSystemDnsServers(
                value.publishedSystemDnsServers
                    .map(String::trim)
                    .filter(String::isNotBlank)
                    .distinct(),
            )
            .setSocketProtectorAttached(value.socketProtector.attached)
            .setSocketProtectorGeneration(value.socketProtector.generation.coerceAtLeast(0))
            .setProtectAttemptCount(value.socketProtector.attemptCount.coerceAtLeast(0))
            .setProtectSuccessCount(value.socketProtector.successCount.coerceAtLeast(0))
            .setProtectFailureCount(value.socketProtector.failureCount.coerceAtLeast(0))
            .setProtectWithoutOwnerCount(value.socketProtector.withoutOwnerCount.coerceAtLeast(0))
        value.resourceRevision?.takeIf { it >= 0 }?.let(builder::setResourceRevision)
        value.tunOpen?.let(builder::setTunOpen)
        value.networkReady?.let(builder::setNetworkReady)
        value.establishedVpnUnderlayApplied?.let(builder::setEstablishedVpnUnderlayApplied)
        value.systemDnsPublished?.let(builder::setSystemDnsPublished)
        value.lastAcceptedNetworkRevision
            ?.takeIf { it >= 0 }
            ?.let(builder::setLastAcceptedNetworkRevision)
        value.owningAppRoutedInsideVpn?.let(builder::setOwningAppRoutedInsideVpn)
        value.exactPhysicalRoute?.let {
            builder.exactPhysicalRoute = exactPhysicalRoute(it)
        }
        return builder.build()
    }

    private fun serviceBinding(
        value: AndroidVpnServiceDiagnosticsBindingSnapshot,
    ): AndroidVpnServiceDiagnosticsBinding {
        val builder = AndroidVpnServiceDiagnosticsBinding.newBuilder()
            .setServicePresent(value.servicePresent)
            .setResourceRouteAtomic(value.resourceRouteAtomic)
        value.serviceGeneration?.takeIf { it > 0L }?.let(builder::setServiceGeneration)
        value.resourceRevision
            ?.takeIf { it >= 0L && it % 2L == 0L }
            ?.let(builder::setResourceRevision)
        value.capturedUnixMs?.takeIf { it > 0L }?.let(builder::setCapturedUnixMs)
        value.tunnelSession?.let { builder.tunnelSession = tunnelSession(it) }
        return builder.build()
    }

    private fun tunnelSession(value: AndroidTunnelSessionCursor): TunnelSessionCursor =
        TunnelSessionCursor.newBuilder()
            .setRef(
                TunnelSessionRef.newBuilder()
                    .setOpaqueId(value.ref.token)
                    .setGeneration(value.ref.generation),
            )
            .setRevision(value.revision)
            .setUpdatedUnixMs(value.updatedUnixMs)
            .build()

    private fun exactPhysicalRoute(
        value: AndroidVpnExactRouteDiagnosticsSnapshot,
    ): AndroidVpnExactRouteDiagnostics {
        val builder = AndroidVpnExactRouteDiagnostics.newBuilder()
            .addAllDnsServers(value.dnsServers)
            .setRunning(value.running)
            .setReady(value.ready)
            .setCleanupPending(value.cleanupPending)
            .setCoordinatorPhase(value.coordinatorPhase.name)
            .setExactOwnerConsistent(value.exactOwnerConsistent)
            .setExactTunGenerationConsistent(value.exactTunGenerationConsistent)
            .setReadyInvariantsSatisfied(value.readyInvariantsSatisfied)
        value.serviceGeneration?.takeIf { it > 0L }?.let(builder::setServiceGeneration)
        value.tunGeneration?.takeIf { it > 0L }?.let(builder::setTunGeneration)
        value.monitorGeneration?.takeIf { it > 0L }?.let(builder::setMonitorGeneration)
        value.transactionStateRevision?.takeIf { it >= 0L && it % 2L == 0L }
            ?.let(builder::setTransactionStateRevision)
        value.networkRevision?.takeIf { it > 0L }?.let(builder::setNetworkRevision)
        value.commitRevision?.takeIf { it > 0L }?.let(builder::setCommitRevision)
        value.routeGateGeneration?.takeIf { it > 0L }?.let(builder::setRouteGateGeneration)
        value.networkHandle?.takeIf { it > 0L }?.let(builder::setNetworkHandle)
        value.failureStage?.takeIf(String::isNotBlank)?.let(builder::setFailureStage)
        value.failureKind?.takeIf(String::isNotBlank)?.let(builder::setFailureKind)
        value.failureDetail?.takeIf(String::isNotBlank)?.let(builder::setFailureDetail)
        value.sessionGeneration?.takeIf { it > 0L }?.let(builder::setSessionGeneration)
        value.sessionRevision?.takeIf { it > 0L }?.let(builder::setSessionRevision)
        value.routeAttemptCount?.takeIf { it >= 0L }?.let(builder::setRouteAttemptCount)
        value.routeSuccessCount?.takeIf { it >= 0L }?.let(builder::setRouteSuccessCount)
        value.protectRejectedCount?.takeIf { it >= 0L }?.let(builder::setProtectRejectedCount)
        value.bindFailureCount?.takeIf { it >= 0L }?.let(builder::setBindFailureCount)
        value.staleLeaseRejectedCount?.takeIf { it >= 0L }
            ?.let(builder::setStaleLeaseRejectedCount)
        value.invalidFdRejectedCount?.takeIf { it >= 0L }
            ?.let(builder::setInvalidFdRejectedCount)
        return builder.build()
    }

    private fun mainLooper(value: AndroidMainLooperSnapshot): AndroidMainLooperDiagnostics {
        val builder = AndroidMainLooperDiagnostics.newBuilder()
            .setPending(value.pending)
            .setPendingLagMs(value.pendingLagMs.coerceAtLeast(0))
            .setLastLagMs(value.lastLagMs.coerceAtLeast(0))
            .setMaxLagMs(value.maxLagMs.coerceAtLeast(0))
            .setStallCount(value.stallCount.coerceAtLeast(0))
            .setLastStallLagMs(value.lastStallLagMs.coerceAtLeast(0))
        value.sessionStartedUnixMs?.takeIf { it > 0 }?.let(builder::setSessionStartedUnixMs)
        value.lastPingUnixMs?.takeIf { it > 0 }?.let(builder::setLastPingUnixMs)
        value.lastAckUnixMs?.takeIf { it > 0 }?.let(builder::setLastAckUnixMs)
        value.lastStallUnixMs?.takeIf { it > 0 }?.let(builder::setLastStallUnixMs)
        value.lastStallStack?.takeIf(String::isNotBlank)?.let(builder::setLastStallStack)
        return builder.build()
    }

    private fun AndroidRuntimeProcessExit.toProto(): AndroidApplicationExitInfo =
        AndroidApplicationExitInfo.newBuilder()
            .setReason(reason)
            .setReasonCode(reasonCode)
            .setTimestampUnixMs(timestamp)
            .setImportance(importance)
            .setStatus(status)
            .setPssKb(pssKb.coerceAtLeast(0))
            .setRssKb(rssKb.coerceAtLeast(0))
            .setDescription(description)
            .build()

    private fun issue(
        section: HostDiagnosticSection,
        failure: AndroidDiagnosticsCollectionFailure,
    ): HostDiagnosticCollectionIssue = HostDiagnosticCollectionIssue.newBuilder()
        .setSection(section)
        .setCode(ErrorCode.ERROR_CODE_UNAVAILABLE)
        .setMessage(
            "${failure.label}: ${failure.message}"
                .replace(CONTROL_CHARACTERS, " ")
                .trim()
                .take(MAX_ISSUE_MESSAGE_LENGTH),
        )
        .setRetryable(true)
        .build()

    private fun section(label: String): HostDiagnosticSection = when {
        label.contains("app") -> HostDiagnosticSection.HOST_DIAGNOSTIC_SECTION_APPLICATION
        label.contains("flutter") || label.contains("ui") ->
            HostDiagnosticSection.HOST_DIAGNOSTIC_SECTION_UI
        else -> HostDiagnosticSection.HOST_DIAGNOSTIC_SECTION_PLATFORM
    }

    private val CONTROL_CHARACTERS = Regex("[\\r\\n\\t\\u0000-\\u001f\\u007f]+")
    private const val MAX_ISSUE_MESSAGE_LENGTH = 512
}

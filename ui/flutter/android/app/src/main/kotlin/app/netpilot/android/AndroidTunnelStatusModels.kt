package app.netpilot.android

import app.netpilot.contract.v1.AdaptiveRouteConstraintClass
import app.netpilot.contract.v1.AdaptiveRouteConstraintSource
import app.netpilot.contract.v1.AdaptiveRoutePlanOutcome
import app.netpilot.contract.v1.AdaptiveRoutePlanReason
import app.netpilot.contract.v1.AdaptiveRoutePlanRefreshState
import app.netpilot.contract.v1.AdaptiveRoutePlanStatus
import app.netpilot.contract.v1.AdaptiveRoutingEnforcementMode
import app.netpilot.contract.v1.CorruptTunnelSnapshot
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.HostStateVersion
import app.netpilot.contract.v1.PathRef
import app.netpilot.contract.v1.PathType
import app.netpilot.contract.v1.RuntimeMonitorConnectionState
import app.netpilot.contract.v1.RuntimeMonitorStatus
import app.netpilot.contract.v1.StructuredError
import app.netpilot.contract.v1.TunnelArtifactApplySnapshot
import app.netpilot.contract.v1.TunnelArtifactApplyState
import app.netpilot.contract.v1.TunnelArtifactIdentity
import app.netpilot.contract.v1.TunnelControlEndpoint
import app.netpilot.contract.v1.TunnelLifecycleSnapshot
import app.netpilot.contract.v1.TunnelLifecycleState
import app.netpilot.contract.v1.TunnelRuntimeEvent
import app.netpilot.contract.v1.TunnelRuntimeEventKind
import app.netpilot.contract.v1.TunnelRuntimeSnapshot
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelSessionExpectation
import app.netpilot.contract.v1.TunnelSessionRef
import app.netpilot.contract.v1.TunnelStatusResponse
import app.netpilot.contract.v1.TunnelTransitionPhase
import app.netpilot.contract.v1.TunnelTransitionSnapshot

/** Process-local lifecycle observation. Durable tunnel intent never flows through this enum. */
internal enum class AndroidVpnLifecycleStatus(val wireValue: String) {
    Stopped("stopped"),
    AwaitingAuthorization("waiting_permission"),
    Starting("starting"),
    Running("running"),
    Stopping("stopping"),
    Failed("error"),
}

internal enum class AndroidVpnTransitionPhase {
    Idle,
    RequestingHostRuntime,
    AwaitingAuthorization,
    StartingRuntime,
    StoppingRuntime,
    Recovering,
}

internal enum class AndroidVpnRuntimeEventKind {
    LifecycleChanged,
    StartRequested,
    StartDelivered,
    AuthorizationRequested,
    AuthorizationDenied,
    StartTimedOut,
    StopRequested,
    Stopped,
    RuntimeFailed,
    MonitorFailed,
    RecoveryRequired,
}

internal enum class AndroidRuntimeMonitorConnectionState {
    New,
    Starting,
    Connected,
    Failed,
    Stopped,
}

internal data class AndroidVpnRuntimeEvent(
    val kind: AndroidVpnRuntimeEventKind,
    val observedUnixMs: Long,
    val lifecycle: AndroidVpnLifecycleStatus? = null,
    val detail: String = "",
)

internal data class AndroidVpnTrackerSnapshot(
    val lifecycle: AndroidVpnLifecycleStatus,
    val transition: AndroidVpnTransitionPhase,
    val transitionStartedUnixMs: Long?,
    val transitionElapsedMs: Long?,
    val transitionTimeoutMs: Long?,
    val activeSinceUnixMs: Long?,
    val activeElapsedMs: Long?,
    val controlPort: Int?,
    val observedUnixMs: Long,
    val events: List<AndroidVpnRuntimeEvent>,
)

internal data class AndroidRuntimeMonitorSnapshot(
    val connectionState: AndroidRuntimeMonitorConnectionState,
    val eventCount: Long,
    val observationReports: Long,
    val observationsReported: Long,
    val metricReports: Long,
    val metricSamplesReported: Long,
    val successfulMetricSamplesSkipped: Long,
    val skippedEventCount: Long,
    val probeQueued: Long,
    val probeRun: Long,
    val snapshotStages: Long,
    val reportFailures: Long,
    val lastError: String,
    val pendingEventBatches: Long,
    val droppedEventBatches: Long,
    val adaptiveRoutePlan: AndroidRoutePlanSnapshotStatus? = null,
    val adaptiveRoutePlanOutcome: AndroidRoutePlanOutcomeStatus? = null,
    val adaptiveRoutePlanRefreshState: AndroidRoutePlanRefreshState =
        AndroidRoutePlanRefreshState.Idle,
    /** Process-local admission diagnostics; intentionally absent from Host protobuf/UI. */
    val targetEvidence: AndroidRuntimeTargetPumpStatus? = null,
    val scopedEnhancement: AndroidScopedEnhancementExecutionStatus? = null,
    val routeAuthoritySource: AndroidRouteAuthoritySource? = null,
    val sessionNodeTraffic: Map<String, AndroidNodeTraffic>? = null,
)

internal enum class AndroidRoutePlanRefreshState {
    Idle,
    Ready,
    NoEligiblePath,
    Failed,
}

internal data class AndroidRoutePlanOutcomeStatus(
    val generation: Long,
    val recommendedAdapter: String,
    val winnerAdapter: String,
    val failedCandidateCount: Int,
    val hedged: Boolean,
    val observedUnixMs: Long,
)

/** One atomic, process-local observation. Every field has a single typed owner. */
internal data class AndroidTunnelRuntimeSnapshot(
    val hostRuntimeActive: Boolean?,
    val ingressActive: Boolean?,
    val controlEndpointActive: Boolean?,
    val nativeOwnerConfirmed: Boolean?,
    val controlHost: String?,
    val controlPort: Int?,
    val monitor: AndroidRuntimeMonitorSnapshot?,
    val events: List<AndroidVpnRuntimeEvent>,
    val observedUnixMs: Long?,
    val activeSinceUnixMs: Long?,
    val activeElapsedMs: Long?,
    val transition: AndroidVpnTransitionPhase?,
    val transitionStartedUnixMs: Long?,
    val transitionElapsedMs: Long?,
    val transitionTimeoutMs: Long?,
) {
    companion object {
        fun unobserved(): AndroidTunnelRuntimeSnapshot = AndroidTunnelRuntimeSnapshot(
            hostRuntimeActive = null,
            ingressActive = null,
            controlEndpointActive = null,
            nativeOwnerConfirmed = null,
            controlHost = null,
            controlPort = null,
            monitor = null,
            events = emptyList(),
            observedUnixMs = null,
            activeSinceUnixMs = null,
            activeElapsedMs = null,
            transition = null,
            transitionStartedUnixMs = null,
            transitionElapsedMs = null,
            transitionTimeoutMs = null,
        )
    }
}

/** Complete OP214 input: one durable authority snapshot plus one volatile observation. */
internal data class AndroidTunnelStatusSnapshot(
    val durable: AndroidPlatformControlStateSnapshot,
    val runtime: AndroidTunnelRuntimeSnapshot,
)

/** Durable lifecycle for admission and recovery. Live progress requires the runtime snapshot. */
internal fun AndroidPlatformControlStateSnapshot.tunnelLifecycleState(): TunnelLifecycleState {
    if (corruptTunnelSnapshot != null) {
        return TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_FAILED
    }
    val session = tunnelSession
        ?: return TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED
    if (reservedStopPending) {
        return TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPING
    }
    return when (session.phase) {
        AndroidTunnelSessionPhase.PendingPermission ->
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION
        AndroidTunnelSessionPhase.Stopped -> when {
            session.runtimeApply.state == AndroidRuntimeApplyState.Failed &&
                session.runtimeApply.recoveryRequired ->
                TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_FAILED
            artifactLifecycle.phase == AndroidTunnelArtifactLifecyclePhase.Stopping ->
                TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPING
            else -> TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED
        }
        AndroidTunnelSessionPhase.Active -> when {
            session.runtimeApply.state == AndroidRuntimeApplyState.Failed ->
                TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_FAILED
            session.runtimeApply.state == AndroidRuntimeApplyState.Applied ->
                TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING
            else -> TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STARTING
        }
    }
}

/**
 * The only Android tunnel-status projector. It is pure and is shared by OP214, OP219, and mutation
 * receipts. Durable lifecycle intent and process-local runtime evidence are never overlaid or
 * merged.
 */
internal object AndroidTunnelStatusProjector {
    fun project(source: AndroidTunnelStatusSnapshot): TunnelStatusResponse =
        TunnelStatusResponse.newBuilder()
            .setLifecycle(lifecycle(source.durable))
            .setRuntime(runtime(source.runtime))
            .build()

    fun lifecycle(durable: AndroidPlatformControlStateSnapshot): TunnelLifecycleSnapshot {
        val builder = TunnelLifecycleSnapshot.newBuilder()
            .setHostStateVersion(durable.hostStateVersion.toProto())
        val state = durable.tunnelLifecycleState()

        durable.corruptTunnelSnapshot?.let { corrupt ->
            val failure = structuredFailure(
                "durable tunnel state is corrupt; explicit recovery is required",
                retryable = false,
            )
            return builder
                .setState(state)
                .setSession(
                    TunnelSessionExpectation.newBuilder().setCorrupt(
                        CorruptTunnelSnapshot.newBuilder()
                            .setSha256(corrupt.sha256)
                            .setSizeBytes(corrupt.sizeBytes),
                    ),
                )
                .setArtifactApply(
                    TunnelArtifactApplySnapshot.newBuilder()
                        .setState(TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_NOT_REQUIRED)
                        .setRecoveryRequired(false),
                )
                .setFailure(failure)
                .build()
        }

        val session = durable.tunnelSession
        if (session == null) {
            return builder
                .setState(state)
                .setSession(TunnelSessionExpectation.newBuilder().setAbsent(true))
                .setArtifactApply(
                    TunnelArtifactApplySnapshot.newBuilder()
                        .setState(TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_NOT_REQUIRED)
                        .setRecoveryRequired(false),
                )
                .build()
        }

        builder
            .setState(state)
            .setSession(
                TunnelSessionExpectation.newBuilder().setSession(session.cursor().toProto()),
            )
            .setArtifactApply(artifactApply(durable, session))
        session.profileID?.takeIf(String::isNotBlank)?.let(builder::setProfileId)
        if (session.runtimeApply.state == AndroidRuntimeApplyState.Failed) {
            builder.failure = structuredFailure(session.runtimeApply.error, retryable = false)
        }
        return builder.build()
    }

    private fun artifactApply(
        durable: AndroidPlatformControlStateSnapshot,
        session: AndroidTunnelSession,
    ): TunnelArtifactApplySnapshot {
        val value = session.runtimeApply
        val builder = TunnelArtifactApplySnapshot.newBuilder().setState(
            when (value.state) {
                AndroidRuntimeApplyState.NotRequired ->
                    TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_NOT_REQUIRED
                AndroidRuntimeApplyState.Pending ->
                    TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_PENDING
                AndroidRuntimeApplyState.Applied ->
                    TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED
                AndroidRuntimeApplyState.Failed ->
                    TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_FAILED
            },
        )
        value.targetCoreStateVersion?.let { builder.targetCoreStateVersion = it.toProto() }
        value.appliedCoreStateVersion?.let { builder.appliedCoreStateVersion = it.toProto() }
        if (value.state == AndroidRuntimeApplyState.Applied) {
            val artifact = checkNotNull(durable.artifactLifecycle.applied?.artifact) {
                "applied runtime outcome lacks its exact artifact identity"
            }
            check(
                artifact.sourceStateVersion == value.targetCoreStateVersion &&
                    artifact.sourceStateVersion == value.appliedCoreStateVersion,
            ) {
                "applied runtime artifact does not match its exact state version"
            }
            val identity = artifact.toProto()
            builder.desiredArtifact = identity
            builder.appliedArtifact = identity
        } else if (value.state != AndroidRuntimeApplyState.NotRequired) {
            val desiredArtifact = durable.artifactLifecycle.desired?.artifact
                ?: durable.artifactLifecycle.preparedArtifact
            desiredArtifact
                ?.takeIf { it.sourceStateVersion == value.targetCoreStateVersion }
                ?.let { builder.desiredArtifact = it.toProto() }
            durable.artifactLifecycle.applied?.artifact
                ?.takeIf { it.sourceStateVersion == value.appliedCoreStateVersion }
                ?.let { builder.appliedArtifact = it.toProto() }
        }
        when {
            value.state == AndroidRuntimeApplyState.Failed ->
                builder.failure = structuredFailure(value.error, retryable = false)
            value.state == AndroidRuntimeApplyState.Pending && value.error.isNotBlank() ->
                builder.failure = structuredFailure(value.error, retryable = true)
        }
        builder.recoveryRequired = value.recoveryRequired
        return builder.build()
    }

    fun runtime(value: AndroidTunnelRuntimeSnapshot): TunnelRuntimeSnapshot {
        val builder = TunnelRuntimeSnapshot.newBuilder()
        value.hostRuntimeActive?.let(builder::setHostRuntimeActive)
        value.ingressActive?.let(builder::setIngressActive)
        value.controlEndpointActive?.let(builder::setControlEndpointActive)
        value.nativeOwnerConfirmed?.let(builder::setNativeOwnerConfirmed)
        if (value.controlHost != null || value.controlPort != null) {
            val endpoint = TunnelControlEndpoint.newBuilder()
            value.controlHost?.let(endpoint::setHost)
            value.controlPort?.takeIf { it in 1..65535 }?.let(endpoint::setPort)
            builder.controlEndpoint = endpoint.build()
        }
        value.monitor?.let { builder.monitor = it.toProto() }
        value.events.forEach { builder.addEvents(it.toProto()) }
        value.observedUnixMs?.let(builder::setObservedUnixMs)
        value.activeSinceUnixMs?.let(builder::setActiveSinceUnixMs)
        value.activeElapsedMs?.takeIf { it >= 0 }?.let(builder::setActiveElapsedMs)
        run {
            val phase = value.transition ?: AndroidVpnTransitionPhase.Idle
            val transition = TunnelTransitionSnapshot.newBuilder().setPhase(phase.toProto())
            value.transitionStartedUnixMs?.let(transition::setStartedUnixMs)
            value.transitionElapsedMs?.takeIf { it >= 0 }?.let(transition::setElapsedMs)
            value.transitionTimeoutMs?.takeIf { it >= 0 }?.let(transition::setTimeoutMs)
            builder.transition = transition.build()
        }
        return builder.build()
    }

    private fun AndroidRuntimeMonitorSnapshot.toProto(): RuntimeMonitorStatus {
        val builder = RuntimeMonitorStatus.newBuilder()
            .setConnectionState(connectionState.toProto())
            .setEventCount(eventCount)
            .setObservationReports(observationReports)
            .setObservationsReported(observationsReported)
            .setMetricReports(metricReports)
            .setMetricSamplesReported(metricSamplesReported)
            .setSuccessfulMetricSamplesSkipped(successfulMetricSamplesSkipped)
            .setSkippedEventCount(skippedEventCount)
            .setProbeQueued(probeQueued)
            .setProbeRun(probeRun)
            .setReportFailures(reportFailures)
            .setLastError(lastError)
            .setPendingEventBatches(pendingEventBatches)
            .setDroppedEventBatches(droppedEventBatches)
        adaptiveRoutePlan?.let { builder.adaptiveRoutePlan = it.toProto() }
        adaptiveRoutePlanOutcome?.let { builder.adaptiveRoutePlanOutcome = it.toProto() }
        sessionNodeTraffic?.let { entries ->
            val traffic = app.netpilot.contract.v1.RuntimeSessionNodeTraffic.newBuilder()
            for ((name, bytes) in entries) {
                traffic.putNodes(name, app.netpilot.contract.v1.RuntimeNodeTraffic.newBuilder()
                    .setUploadBytes(bytes.upload).setDownloadBytes(bytes.download).build())
            }
            builder.sessionNodeTraffic = traffic.build()
        }
        routeAuthoritySource?.let { builder.routeAuthoritySource = app.netpilot.contract.v1.RouteAuthoritySource.newBuilder().setOwnerEpoch(it.ownerEpoch).setArtifactSha256(it.artifactSHA256).setProfileId(it.profileID).build() }
        scopedEnhancement?.let { s -> builder.scopedEnhancement = app.netpilot.contract.v1.ScopedEnhancementExecutionStatus.newBuilder()
            .setInstalled(s.installed).setCurrent(s.current).setScopeCount(s.scopeCount).setOwnerEpoch(s.ownerEpoch)
            .setLoadedArtifactSha256(s.loadedArtifactSHA256).setValidUntilUnixMs(s.validUntilUnixMS).setTcpOnly(s.tcpOnly)
            .setUdpEnabled(s.udpEnabled).setUdpSniffBlocked(s.udpSniffBlocked)
            .setNetworkContextId(s.networkContextID).setAndroidNetworkGeneration(s.androidNetworkGeneration).setNetworkGeneration(s.networkGeneration)
            .setDnsEpoch(s.dnsEpoch).setRouteEpoch(s.routeEpoch).setNativeEpoch(java.lang.Long.parseUnsignedLong(s.nativeEpoch))
            .setRuleRevision(s.ruleRevision).setProxyRevision(s.proxyRevision).build() }
        builder.adaptiveRoutePlanRefreshState = adaptiveRoutePlanRefreshState.toProto()
        return builder.build()
    }

    private fun AndroidRoutePlanRefreshState.toProto(): AdaptiveRoutePlanRefreshState = when (this) {
        AndroidRoutePlanRefreshState.Idle ->
            AdaptiveRoutePlanRefreshState.ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_IDLE
        AndroidRoutePlanRefreshState.Ready ->
            AdaptiveRoutePlanRefreshState.ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_READY
        AndroidRoutePlanRefreshState.NoEligiblePath ->
            AdaptiveRoutePlanRefreshState.ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_NO_ELIGIBLE_PATH
        AndroidRoutePlanRefreshState.Failed ->
            AdaptiveRoutePlanRefreshState.ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_FAILED
    }

    private fun AndroidRoutePlanSnapshotStatus.toProto(): AdaptiveRoutePlanStatus {
        val builder = AdaptiveRoutePlanStatus.newBuilder().setInstalled(installed)
        if (!installed) return builder.build()
        builder
            .setProfileId(profileID)
            .setProfileContentSha256(profileContentSHA256)
            .setCanonicalPolicySha256(policySHA256)
            .setNetworkContextId(networkContextID)
            .setGeneration(generation)
            .setPlanCount(planCount)
            .setDroppedPlanCount(droppedPlanCount)
            .setValidUntilUnixMs(validUntilUnixMS)
            .setDefaultEntryAbsent(defaultEntryAbsent)
            .setCatalogIdentitySha256(catalogIdentitySHA256)
            .setTemplateCount(templateCount)
            .setTargetPlanCount(targetPlanCount)
            .setOverlayPlanCount(overlayPlanCount)
            .setTemporaryPlanCount(temporaryPlanCount)
            .setPersistentPlanCount(persistentPlanCount)
            .setFixedOperationCount(fixedOperationCount)
        if (defaultEntryAbsent) builder.enforcementMode = enforcementMode.toEnforcementProto()
        val plan = defaultPlan ?: return builder.build()
        builder
            .setPrimary(plan.primary.toProto())
            .setConfidenceBps(plan.confidenceBPS)
            .setValidUntilUnixMs(plan.validUntilUnixMS)
            .setHedgeDelayMs(plan.hedgeDelayMS)
            .setEligibleCandidateCount(plan.eligibleCandidateCount)
            .setConstraintClass(plan.constraintClass.toConstraintClassProto())
            .setConstraintSource(plan.constraintSource.toConstraintSourceProto())
            .setEnforcementMode(plan.enforcementMode.toEnforcementProto())
            .setReason(plan.reasonCode.toReasonProto())
        plan.secondary?.let { builder.secondary = it.toProto() }
        return builder.build()
    }

    private fun AndroidRoutePlanOutcomeStatus.toProto(): AdaptiveRoutePlanOutcome =
        AdaptiveRoutePlanOutcome.newBuilder()
            .setGeneration(generation)
            .setRecommendedAdapter(recommendedAdapter)
            .setWinnerAdapter(winnerAdapter)
            .setFailedCandidateCount(failedCandidateCount)
            .setHedged(hedged)
            .setObservedUnixMs(observedUnixMs)
            .build()

    private fun AndroidRoutePlanStatusPath.toProto(): PathRef =
        PathRef.newBuilder()
            .setType(
                when (type) {
                    "direct" -> PathType.PATH_TYPE_DIRECT
                    "proxy_group" -> PathType.PATH_TYPE_PROXY_GROUP
                    "node" -> PathType.PATH_TYPE_NODE
                    else -> error("unsupported adaptive route-plan path type")
                },
            )
            .setName(name)
            .build()

    private fun String.toConstraintClassProto(): AdaptiveRouteConstraintClass = when (this) {
        "fixed" -> AdaptiveRouteConstraintClass.ADAPTIVE_ROUTE_CONSTRAINT_CLASS_FIXED
        "adaptive" -> AdaptiveRouteConstraintClass.ADAPTIVE_ROUTE_CONSTRAINT_CLASS_ADAPTIVE
        "fallback" -> AdaptiveRouteConstraintClass.ADAPTIVE_ROUTE_CONSTRAINT_CLASS_FALLBACK
        else -> error("unsupported adaptive route constraint class")
    }

    private fun String.toConstraintSourceProto(): AdaptiveRouteConstraintSource = when (this) {
        "fixed_overlay" -> AdaptiveRouteConstraintSource.ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_FIXED_OVERLAY
        "selected_rule" -> AdaptiveRouteConstraintSource.ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_SELECTED_RULE
        "imported_rule" -> AdaptiveRouteConstraintSource.ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_IMPORTED_RULE
        "profile_fallback" -> AdaptiveRouteConstraintSource.ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_PROFILE_FALLBACK
        "engine_mode" -> AdaptiveRouteConstraintSource.ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_ENGINE_MODE
        "resolution_missing" ->
            AdaptiveRouteConstraintSource.ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_RESOLUTION_MISSING
        else -> error("unsupported adaptive route constraint source")
    }

    private fun String.toEnforcementProto(): AdaptiveRoutingEnforcementMode = when (this) {
        "observe" -> AdaptiveRoutingEnforcementMode.ADAPTIVE_ROUTING_ENFORCEMENT_MODE_OBSERVE
        "enforce" -> AdaptiveRoutingEnforcementMode.ADAPTIVE_ROUTING_ENFORCEMENT_MODE_ENFORCE
        else -> error("unsupported adaptive route enforcement mode")
    }

    private fun String.toReasonProto(): AdaptiveRoutePlanReason = when (this) {
        "fixed_path" -> AdaptiveRoutePlanReason.ADAPTIVE_ROUTE_PLAN_REASON_FIXED_PATH
        "only_eligible_path" -> AdaptiveRoutePlanReason.ADAPTIVE_ROUTE_PLAN_REASON_ONLY_ELIGIBLE_PATH
        "highest_weighted_score" ->
            AdaptiveRoutePlanReason.ADAPTIVE_ROUTE_PLAN_REASON_HIGHEST_WEIGHTED_SCORE
        "preference_tie_break" ->
            AdaptiveRoutePlanReason.ADAPTIVE_ROUTE_PLAN_REASON_PREFERENCE_TIE_BREAK
        "previous_plan_hysteresis" ->
            AdaptiveRoutePlanReason.ADAPTIVE_ROUTE_PLAN_REASON_PREVIOUS_PLAN_HYSTERESIS
        "target_transfer_preferred" ->
            AdaptiveRoutePlanReason.ADAPTIVE_ROUTE_PLAN_REASON_TARGET_TRANSFER_PREFERRED
        else -> error("unsupported adaptive route-plan reason")
    }

    private fun AndroidVpnRuntimeEvent.toProto(): TunnelRuntimeEvent {
        val builder = TunnelRuntimeEvent.newBuilder()
            .setKind(kind.toProto())
            .setObservedUnixMs(observedUnixMs)
            .setDetail(detail)
        lifecycle?.let { builder.lifecycleState = it.toProto() }
        return builder.build()
    }

    private fun AndroidVpnLifecycleStatus.toProto(): TunnelLifecycleState = when (this) {
        AndroidVpnLifecycleStatus.Stopped -> TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED
        AndroidVpnLifecycleStatus.AwaitingAuthorization ->
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION
        AndroidVpnLifecycleStatus.Starting -> TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STARTING
        AndroidVpnLifecycleStatus.Running -> TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING
        AndroidVpnLifecycleStatus.Stopping -> TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPING
        AndroidVpnLifecycleStatus.Failed -> TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_FAILED
    }

    private fun AndroidVpnTransitionPhase.toProto(): TunnelTransitionPhase = when (this) {
        AndroidVpnTransitionPhase.Idle -> TunnelTransitionPhase.TUNNEL_TRANSITION_PHASE_IDLE
        AndroidVpnTransitionPhase.RequestingHostRuntime ->
            TunnelTransitionPhase.TUNNEL_TRANSITION_PHASE_REQUESTING_HOST_RUNTIME
        AndroidVpnTransitionPhase.AwaitingAuthorization ->
            TunnelTransitionPhase.TUNNEL_TRANSITION_PHASE_AWAITING_AUTHORIZATION
        AndroidVpnTransitionPhase.StartingRuntime ->
            TunnelTransitionPhase.TUNNEL_TRANSITION_PHASE_STARTING_RUNTIME
        AndroidVpnTransitionPhase.StoppingRuntime ->
            TunnelTransitionPhase.TUNNEL_TRANSITION_PHASE_STOPPING_RUNTIME
        AndroidVpnTransitionPhase.Recovering ->
            TunnelTransitionPhase.TUNNEL_TRANSITION_PHASE_RECOVERING
    }

    private fun AndroidVpnRuntimeEventKind.toProto(): TunnelRuntimeEventKind = when (this) {
        AndroidVpnRuntimeEventKind.LifecycleChanged ->
            TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_LIFECYCLE_CHANGED
        AndroidVpnRuntimeEventKind.StartRequested ->
            TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_START_REQUESTED
        AndroidVpnRuntimeEventKind.StartDelivered ->
            TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_START_DELIVERED
        AndroidVpnRuntimeEventKind.AuthorizationRequested ->
            TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_AUTHORIZATION_REQUESTED
        AndroidVpnRuntimeEventKind.AuthorizationDenied ->
            TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_AUTHORIZATION_DENIED
        AndroidVpnRuntimeEventKind.StartTimedOut ->
            TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_START_TIMED_OUT
        AndroidVpnRuntimeEventKind.StopRequested ->
            TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_STOP_REQUESTED
        AndroidVpnRuntimeEventKind.Stopped ->
            TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_STOPPED
        AndroidVpnRuntimeEventKind.RuntimeFailed ->
            TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_RUNTIME_FAILED
        AndroidVpnRuntimeEventKind.MonitorFailed ->
            TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_MONITOR_FAILED
        AndroidVpnRuntimeEventKind.RecoveryRequired ->
            TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_RECOVERY_REQUIRED
    }

    private fun AndroidRuntimeMonitorConnectionState.toProto(): RuntimeMonitorConnectionState = when (this) {
        AndroidRuntimeMonitorConnectionState.New ->
            RuntimeMonitorConnectionState.RUNTIME_MONITOR_CONNECTION_STATE_NEW
        AndroidRuntimeMonitorConnectionState.Starting ->
            RuntimeMonitorConnectionState.RUNTIME_MONITOR_CONNECTION_STATE_STARTING
        AndroidRuntimeMonitorConnectionState.Connected ->
            RuntimeMonitorConnectionState.RUNTIME_MONITOR_CONNECTION_STATE_CONNECTED
        AndroidRuntimeMonitorConnectionState.Failed ->
            RuntimeMonitorConnectionState.RUNTIME_MONITOR_CONNECTION_STATE_FAILED
        AndroidRuntimeMonitorConnectionState.Stopped ->
            RuntimeMonitorConnectionState.RUNTIME_MONITOR_CONNECTION_STATE_STOPPED
    }

    private fun AndroidTunnelArtifactDescriptor.toProto(): TunnelArtifactIdentity =
        TunnelArtifactIdentity.newBuilder()
            .setConfigSha256(sha256)
            .setSourceStateVersion(sourceStateVersion.toProto())
            .setSmartRouting(smartRouting)
            .build()

    private fun AndroidHostStateVersion.toProto(): HostStateVersion =
        HostStateVersion.newBuilder().setLineage(lineage).setGeneration(generation).build()

    private fun AndroidTunnelSession.cursor(): AndroidTunnelSessionCursor =
        AndroidTunnelSessionCursor(ref, revision, updatedAt)

    private fun AndroidTunnelSessionCursor.toProto(): TunnelSessionCursor =
        TunnelSessionCursor.newBuilder()
            .setRef(
                TunnelSessionRef.newBuilder()
                    .setOpaqueId(ref.token)
                    .setGeneration(ref.generation),
            )
            .setRevision(revision)
            .setUpdatedUnixMs(updatedUnixMs)
            .build()

    private fun structuredFailure(message: String, retryable: Boolean): StructuredError =
        StructuredError.newBuilder()
            .setCode(ErrorCode.ERROR_CODE_FAILED_PRECONDITION)
            .setOrigin(ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST)
            .setMessage(message)
            .setRetryable(retryable)
            .apply {
                if (!retryable) {
                    AndroidBootstrapNetworkTimeout.storedReason(message)?.let {
                        putMetadata("vpn_start_network", it.name)
                    }
                    // Exact message from the native candidate preparation stage.
                    // Never infer a provider failure from user text or a URL.
                    if (message == "native operation failed after dispatch: configuration provider unavailable") {
                        putMetadata("vpn_start_config", "PROVIDERS_UNAVAILABLE")
                    }
                }
            }
            .build()
}

internal fun AndroidPlatformStateAuthority.controlStateSnapshot(): AndroidPlatformControlStateSnapshot =
    AndroidPlatformControlStateSnapshot(
        hostStateVersion = hostStateVersion,
        preferences = preferences,
        tunnelSession = tunnelSession,
        corruptTunnelSnapshot = corruptTunnelSnapshot,
        artifactLifecycle = host.artifactLifecycle.toControlArtifactLifecycleSnapshot(),
        reservedStopPending = host.lifecycleOwnership.reservedStop != null,
    )

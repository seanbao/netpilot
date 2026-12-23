package app.netpilot.android

import app.netpilot.contract.v1.MetricSample
import app.netpilot.contract.v1.FlowAttemptSource
import app.netpilot.contract.v1.RuntimePathPlanSource
import java.util.UUID

/**
 * Joins the durable Host projection with one complete process-native resource vector.
 *
 * Neither side is sufficient alone: an Active Host row may outlive its process, while a volatile
 * resource vector without the exact durable owner cannot identify the profile or Clash API port.
 * Any disagreement fails closed as an unavailable VPN runtime.
 */
internal fun durablePathProbeRuntimeAccess(
    authority: AndroidPlatformStateAuthority?,
    resources: AndroidPlatformVpnServiceResourceEvidence?,
    startupCheck: Boolean = false,
): PathProbeRuntimeAccess {
    fun unavailable() = PathProbeRuntimeAccess(
        vpnStatus = "stopped",
        defaultProfileID = "",
        clashPort = 0,
        sessionRef = null,
        artifactOwner = null,
    )

    val current = authority ?: return unavailable()
    // Read the switch and VPN owner from one durable snapshot, including
    // between requests if the user turns checks off during a multi-path run.
    if (startupCheck && current.preferences?.startupSelfTestDisabled != false) return unavailable()
    val session = current.tunnelSession ?: return unavailable()
    val profileID = session.profileID?.takeIf { it.isNotBlank() && it == it.trim() }
        ?: return unavailable()
    val clashPort = session.clashPort?.takeIf { it in 1..65535 } ?: return unavailable()
    val cursor = AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt)
    val durableOwner = current.host.artifactLifecycle.applied ?: return unavailable()
    val nativeOwner = try {
        resources?.requireCompleteOwner()
    } catch (_: IllegalStateException) {
        null
    } ?: return unavailable()
    if (
        current.corruptTunnelSnapshot != null ||
        current.host.tunnelPhase != AndroidTunnelSessionPhase.Active ||
        current.host.artifactLifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Stable ||
        session.phase != AndroidTunnelSessionPhase.Active ||
        durableOwner.sessionCursor != cursor ||
        nativeOwner != durableOwner ||
        session.configHash != durableOwner.artifact.sha256 ||
        session.configCoreStateVersion != durableOwner.artifact.sourceStateVersion ||
        session.smartRouting != durableOwner.artifact.smartRouting
    ) {
        return unavailable()
    }
    return PathProbeRuntimeAccess(
        vpnStatus = "running",
        defaultProfileID = profileID,
        clashPort = clashPort,
        sessionRef = session.ref,
        artifactOwner = durableOwner,
    )
}

/** Android/Core adapters for the public OP202 Host operation. */
internal object AndroidPathProbeRuntimeAuthority : PathProbeRuntimeAuthority {
    override fun currentNetwork(): AndroidRoutingNetworkContext? = AndroidRoutingNetworkContextAuthority.snapshot()

    override fun access(): PathProbeRuntimeAccess = currentAccess(startupCheck = false)
    override fun startupAccess(): PathProbeRuntimeAccess = currentAccess(startupCheck = true)

    private fun currentAccess(startupCheck: Boolean): PathProbeRuntimeAccess {
        val authority = AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()
            ?.repository
            ?.snapshotAuthority()
        return durablePathProbeRuntimeAccess(
            authority = authority,
            resources = AndroidVpnProcessController.nativeRuntimeResourceEvidence(),
            startupCheck = startupCheck,
        )
    }

    override fun snapshot(profileID: String): AndroidRuntimeSnapshot =
        AndroidNetpilotRuntimeSnapshotProvider.read(profileID)

    override fun plan(snapshot: AndroidRuntimeSnapshot?, host: String): PathProbePlan {
        val decision = RuntimePathSelector.plan(snapshot, host)
        return PathProbePlan(
            paths = decision.selection.paths,
            source = decision.selection.source.toPathProbeSource(),
            matchKey = decision.matchKey,
            policy = decision.probePolicy,
            networkContext = decision.networkContext,
            routePlan = decision.routePlan,
        )
    }

    private fun RuntimePathPlanSource.toPathProbeSource(): PathProbeSource = when (this) {
        RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_AVAILABLE_PATHS -> PathProbeSource.AvailablePaths
        RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY_FIXED -> PathProbeSource.RuleOverlayFixed
        RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY -> PathProbeSource.RuleOverlay
        RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY -> PathProbeSource.RuntimePolicy
        RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_UNSPECIFIED,
        RuntimePathPlanSource.UNRECOGNIZED,
        -> throw IllegalStateException("runtime plan returned unsupported source: $this")
    }
}

internal class AndroidMihomoPathDelayProbe(
    private val client: MihomoDelayProbeClient = MihomoDelayProbeClient(),
    private val controllerSecret: AndroidMihomoControllerSecretPort =
        AndroidMihomoControllerSecrets,
) : PathDelayProbe {
    override fun probe(request: PathDelayRequest): PathDelayResult {
        val ref = request.sessionRef ?: return PathDelayResult(
            success = false,
            failureReason = "controller authorization unavailable",
        )
        val secret = runCatching { controllerSecret.secretFor(ref) }.getOrElse {
            return PathDelayResult(
                success = false,
                failureReason = "controller authorization unavailable",
            )
        }
        val result = client.probe(
            MihomoDelayProbeRequest(
                clashPort = request.clashPort,
                tag = request.tag,
                targetURL = request.targetURL,
                timeoutMS = request.timeoutMS,
                expected = request.expected,
                controllerSecret = secret,
            ),
        )
        return PathDelayResult(
            success = result.success,
            latencyMS = result.latencyMS,
            statusCode = result.statusCode,
            elapsedMS = result.elapsedMS,
            failureReason = result.failureReason,
        )
    }
}

internal fun interface AndroidCoreRuntimeSnapshotSink {
    fun stage(evidence: AndroidCoreRuntimeSnapshotEvidence): AndroidCoreRuntimeSnapshotStageResult
}

internal object AndroidProductionCoreRuntimeSnapshotSink : AndroidCoreRuntimeSnapshotSink {
    override fun stage(
        evidence: AndroidCoreRuntimeSnapshotEvidence,
    ): AndroidCoreRuntimeSnapshotStageResult {
        val composition = AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()
            ?: throw IllegalStateException("durable Host process authority is not acquired")
        return composition.coreRuntimeSnapshotStager.stage(evidence)
    }
}

internal data class AndroidMetricSampleCommitEvidence(
    val profileID: String,
    val stateVersion: AndroidCoreStateVersion,
    val executableRouteChanged: Boolean,
    val committedUnixSeconds: Long?,
    val nextDecisionExpiryUnixSeconds: Long?,
) {
    init {
        require(
            profileID.isNotBlank() &&
                profileID == profileID.trim() &&
                profileID.length <= 256 &&
                profileID.none(Char::isISOControl),
        ) { "metric report evidence profile ID is invalid" }
        require(executableRouteChanged == (committedUnixSeconds != null)) {
            "metric report evidence commit presence is inconsistent"
        }
        require(committedUnixSeconds == null || committedUnixSeconds > 0) {
            "metric report evidence commit time is invalid"
        }
        require(nextDecisionExpiryUnixSeconds == null || nextDecisionExpiryUnixSeconds > 0) {
            "metric report evidence next expiry is invalid"
        }
        require(
            committedUnixSeconds == null ||
                nextDecisionExpiryUnixSeconds == null ||
                nextDecisionExpiryUnixSeconds > committedUnixSeconds,
        ) { "metric report evidence next expiry does not follow its commit" }
    }
}

/** Installs the Core-owned next-expiry receipt as one exact persistent Host wake. */
internal fun interface AndroidMetricSampleExpiryWakePort {
    fun arm(evidence: AndroidMetricSampleCommitEvidence)
}

internal class AndroidMetricSampleExpiryWakeInstaller(
    private val activeSessionCursor: (String) -> AndroidTunnelSessionCursor?,
    private val wakeScheduler: AndroidPlatformDurableRecoveryWakeScheduler,
) : AndroidMetricSampleExpiryWakePort {
    override fun arm(evidence: AndroidMetricSampleCommitEvidence) {
        val expiry = evidence.nextDecisionExpiryUnixSeconds ?: return
        if (expiry <= 0 || expiry > Long.MAX_VALUE / 1_000L) {
            throw IllegalStateException("metric report decision expiry cannot be represented")
        }
        val provenance = activeSessionCursor(evidence.profileID)?.let { cursor ->
            AndroidPlatformDecisionCacheExpiryWakeProvenance.Session(cursor)
        } ?: AndroidPlatformDecisionCacheExpiryWakeProvenance.CoreOnly
        wakeScheduler.armDecisionCacheExpiry(
            AndroidPlatformDecisionCacheExpiryWakeArmRequest(
                profileID = evidence.profileID,
                sourceStateVersion = evidence.stateVersion,
                provenance = provenance,
                deadlineUnixMs = expiry * 1_000L,
            ),
        )
    }
}

/**
 * A lifecycle owner may be busy applying another transition while the currently active session
 * remains the only exact timer provenance. Do not require Stable or an empty execution owner here:
 * the Work target is only a wake lookup, and its eventual coordinator re-reads full Authority.
 */
internal fun AndroidPlatformStateAuthority.metricSampleExpirySessionCursor(
    profileID: String,
): AndroidTunnelSessionCursor? {
    val session = tunnelSession ?: return null
    if (
        corruptTunnelSnapshot != null ||
        host.tunnelPhase != AndroidTunnelSessionPhase.Active ||
        session.phase != AndroidTunnelSessionPhase.Active ||
        session.profileID != profileID
    ) {
        return null
    }
    return AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt)
}

internal object AndroidProductionMetricSampleExpiryWakePort : AndroidMetricSampleExpiryWakePort {
    override fun arm(evidence: AndroidMetricSampleCommitEvidence) {
        if (evidence.nextDecisionExpiryUnixSeconds == null) return
        val composition = AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()
            ?: throw IllegalStateException("durable Host process authority is not acquired")
        AndroidMetricSampleExpiryWakeInstaller(
            activeSessionCursor = { profileID ->
                composition.repository.snapshotAuthority()
                    .metricSampleExpirySessionCursor(profileID)
            },
            wakeScheduler = composition.durableRecoveryWakeScheduler,
        ).arm(evidence)
    }
}

/** A successful Core receipt publishes its timer obligation before any lifecycle-busy staging. */
internal fun installMetricSampleCommitConsequences(
    evidence: AndroidMetricSampleCommitEvidence,
    expiryWake: AndroidMetricSampleExpiryWakePort,
    snapshotSink: AndroidCoreRuntimeSnapshotSink,
    isCurrent: () -> Boolean = { true },
): AndroidCoreRuntimeSnapshotStageResult? {
    if (!isCurrent()) return null
    expiryWake.arm(evidence)
    // Expiry persistence may cross a blocking framework/provider boundary. Recheck the exact
    // telemetry claim before staging a Host snapshot; a retired monitor may never publish late.
    if (!isCurrent()) return null
    if (!evidence.executableRouteChanged) return null
    return snapshotSink.stage(
        AndroidCoreRuntimeSnapshotEvidence.coreTransition(
            profileID = evidence.profileID,
            targetCoreStateVersion = evidence.stateVersion,
            committedUnixSeconds = requireNotNull(evidence.committedUnixSeconds),
        ),
    )
}

internal class AndroidPathMetricSampleReporter(
    private val evidencePort: AndroidRuntimeEvidencePort = AndroidProductionRuntimeCorePorts,
    private val snapshotSink: AndroidCoreRuntimeSnapshotSink = AndroidProductionCoreRuntimeSnapshotSink,
    private val expiryWake: AndroidMetricSampleExpiryWakePort =
        AndroidProductionMetricSampleExpiryWakePort,
    private val routePlanRefresh: AndroidRoutePlanSnapshotRefreshPort =
        AndroidProductionRoutePlanSnapshotRefreshPort,
    private val nowUnixSeconds: () -> Long = { System.currentTimeMillis() / 1_000L },
    private val evidenceRunID: () -> String = {
        UUID.randomUUID().toString().replace("-", "").lowercase()
    },
) : PathMetricSampleReporter {
    override fun report(
        @Suppress("UNUSED_PARAMETER") profileID: String,
        @Suppress("UNUSED_PARAMETER") samples: List<PathMetricSample>,
    ): PathMetricSampleReport =
        throw IllegalStateException("path metric evidence provenance is required")

    override fun report(
        provenance: AndroidRuntimeEvidenceProvenance,
        samples: List<PathMetricSample>,
    ): PathMetricSampleReport {
        if (samples.isEmpty()) return PathMetricSampleReport(recorded = false)
        return runCatching {
            val runID = evidenceRunID()
            val recordedAt = nowUnixSeconds().coerceAtLeast(1L)
            val receipt = evidencePort.reportMetricSamples(
                provenance,
                samples.mapIndexed { index, sample -> sample.toProto(runID, index, recordedAt) },
            )
            val stage = installMetricSampleCommitConsequences(
                receipt.commitEvidence,
                expiryWake,
                snapshotSink,
            )
            if (
                !receipt.commitEvidence.executableRouteChanged &&
                receipt.counts.accepted + receipt.counts.duplicate > 0 &&
                !routePlanRefresh.request(
                    receipt.commitEvidence.profileID,
                    receipt.commitEvidence.stateVersion,
                )
            ) {
                error("RoutePlanSnapshot refresh was not admitted after metric report")
            }
            PathMetricSampleReport(
                recorded = receipt.counts.accepted + receipt.counts.duplicate > 0,
                executableRouteChanged = receipt.commitEvidence.executableRouteChanged,
                snapshotDurable = stage is AndroidCoreRuntimeSnapshotStageResult.Durable,
            )
        }.getOrElse { error ->
            PathMetricSampleReport(
                recorded = false,
                error = error.message ?: error.javaClass.simpleName,
            )
        }
    }

    private fun PathMetricSample.toProto(runID: String, index: Int, recordedAt: Long): MetricSample =
        MetricSample.newBuilder()
            .setId(stableEvidenceID("metric-probe", runID, index.toString(), path.tag))
            .setProfileId(profileID)
            .setMatchKind(matchKey.kind)
            .setMatchValue(matchKey.value)
            .setPath(path.toProto())
            .setSuccess(success)
            .setLatencyMs(latencyMS.coerceAtLeast(0L))
            .setFailureReason(failureReason)
            .setRecordedUnixSeconds(recordedAt)
            .setNetworkContextId(networkContextID)
            .setRoutePlanGeneration(routePlanGeneration)
            .setAttemptSource(FlowAttemptSource.FLOW_ATTEMPT_SOURCE_WARM_PROBE)
            .build()
}

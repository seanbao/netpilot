package app.netpilot.android

import java.net.URL
import java.util.UUID

internal const val DEFAULT_PATH_PROBE_URL = "https://cp.cloudflare.com/generate_204"

/** Typed OP202 request. Candidate paths always come from the authoritative runtime plan. */
internal data class PathProbeRequest(
    val profileID: String = "",
    val url: String = "",
    val timeoutMS: Int = DEFAULT_TIMEOUT_MS,
    val expected: String = "",
    val recordSamples: Boolean = true,
    val maxPaths: Int = DEFAULT_UI_MAX_PATHS,
) {
    companion object {
        const val DEFAULT_TIMEOUT_MS = 5_000
        const val DEFAULT_UI_MAX_PATHS = 16
        const val MAX_PATHS = 64
    }
}

internal enum class PathProbeSource(val wireValue: String) {
    Request("request"),
    AvailablePaths("available_paths"),
    RuleOverlayFixed("rule_overlay_fixed"),
    RuleOverlay("rule_overlay"),
    RuntimePolicy("runtime_policy"),
    Unavailable("unavailable"),
}

internal enum class PathProbeSampleMode(val wireValue: String) {
    Manual("manual"),
    StartupSelfTest("startup_self_test"),
}

internal data class PathProbeResult(
    val path: AndroidRuntimePath,
    val tag: String,
    val elapsedMS: Long,
    val ok: Boolean,
    val expected: String,
    val statusCode: Int? = null,
    val delayMS: Long? = null,
    val error: String = "",
)

internal data class PathProbeResponse(
    val profileID: String,
    val url: String,
    val timeoutMS: Int,
    val expected: String,
    val pathSource: PathProbeSource,
    val pathCount: Int,
    val pathCountTotal: Int,
    val maxPaths: Int,
    val pathsTruncated: Boolean,
    val recordSamples: Boolean,
    val sampleMode: PathProbeSampleMode,
    val samplesRecorded: Boolean,
    val sampleCount: Int,
    val sampleError: String,
    val cacheUpdated: Boolean,
    val reloadRequested: Boolean,
    val results: List<PathProbeResult>,
    val provenance: AndroidRuntimeEvidenceProvenance? = null,
)

/** Stable typed failures for the future control.v1 provider. */
internal sealed class PathProbeError(
    message: String,
    cause: Throwable? = null,
) : RuntimeException(message, cause)

internal class PathProbeValidationError(
    val field: String,
    description: String,
) : PathProbeError("$field: $description")

internal enum class PathProbeOperation {
    RuntimeAccess,
    VpnPrecondition,
    ProfilePrecondition,
    ClashPrecondition,
    RuntimeSnapshot,
    RuntimePlan,
}

internal class PathProbeOperationError(
    val operation: PathProbeOperation,
    message: String,
    val retryable: Boolean = false,
    cause: Throwable? = null,
) : PathProbeError(message, cause)

internal data class PathProbeRuntimeAccess(
    val vpnStatus: String,
    val defaultProfileID: String,
    val clashPort: Int,
    val sessionRef: AndroidTunnelSessionRef? = null,
    val artifactOwner: AndroidTunnelArtifactOwner? = null,
)

internal data class PathProbePlan(
    val paths: List<AndroidRuntimePath>,
    val source: PathProbeSource,
    val matchKey: RuntimeMatchKey,
    val policy: RuntimeProbePolicy,
    val networkContext: AndroidRoutingNetworkContext?,
    val routePlan: RuntimeRoutePlanEvidence? = null,
)

/** Authoritative platform/Core view used by path probing. */
internal interface PathProbeRuntimeAuthority {
    fun access(): PathProbeRuntimeAccess

    fun startupAccess(): PathProbeRuntimeAccess = access()

    fun currentNetwork(): AndroidRoutingNetworkContext?

    fun snapshot(profileID: String): AndroidRuntimeSnapshot?

    fun plan(snapshot: AndroidRuntimeSnapshot?, host: String): PathProbePlan
}

internal data class PathDelayRequest(
    val clashPort: Int,
    val tag: String,
    val targetURL: String,
    val timeoutMS: Int,
    val expected: String,
    val sessionRef: AndroidTunnelSessionRef? = null,
)

internal data class PathDelayResult(
    val success: Boolean,
    val latencyMS: Long = 0L,
    val statusCode: Int = 0,
    val elapsedMS: Long = 0L,
    val failureReason: String = "",
)

internal fun interface PathDelayProbe {
    fun probe(request: PathDelayRequest): PathDelayResult
}

internal data class PathMetricSample(
    val profileID: String,
    val matchKey: RuntimeMatchKey,
    val path: AndroidRuntimePath,
    val success: Boolean,
    val latencyMS: Long,
    val failureReason: String,
    val networkContextID: String,
    val routePlanGeneration: Long,
)

internal data class PathMetricSampleReport(
    val recorded: Boolean,
    val error: String = "",
    val executableRouteChanged: Boolean = false,
    val snapshotDurable: Boolean = false,
)

internal fun interface PathMetricSampleReporter {
    fun report(profileID: String, samples: List<PathMetricSample>): PathMetricSampleReport

    fun report(
        provenance: AndroidRuntimeEvidenceProvenance,
        samples: List<PathMetricSample>,
    ): PathMetricSampleReport = report(provenance.profileID, samples)
}

/**
 * Pure synchronous OP202 orchestration.
 *
 * Execution isolation belongs to the Dispatcher lane. This core starts no thread and owns no
 * executor; every platform, network, Core, storage and reload effect is behind a narrow port.
 */
internal class NetpilotPathDiagnosticsRunner(
    private val runtime: PathProbeRuntimeAuthority,
    private val delayProbe: PathDelayProbe,
    private val metricReporter: PathMetricSampleReporter,
    private val producerSuffix: () -> String = {
        UUID.randomUUID().toString().replace("-", "").lowercase()
    },
) {
    fun probePaths(request: PathProbeRequest): PathProbeResponse {
        validateBudget(request.maxPaths)
        val target = parseProbeTargetURL(request.url.ifBlank { DEFAULT_PATH_PROBE_URL })
            ?: throw PathProbeValidationError(
                field = "url",
                description = "must be http or https and include a host",
            )
        fun currentAccess() = if (request.recordSamples) runtime.access() else runtime.startupAccess()
        val access = operation(PathProbeOperation.RuntimeAccess, "path probe runtime access failed") {
            currentAccess()
        }
        if (access.vpnStatus != "running") {
            throw PathProbeOperationError(
                operation = PathProbeOperation.VpnPrecondition,
                message = "VPN is not running",
                retryable = true,
            )
        }
        val profileID = access.defaultProfileID
        if (profileID.isBlank()) {
            throw PathProbeOperationError(
                operation = PathProbeOperation.ProfilePrecondition,
                message = "profile_id is required",
            )
        }
        if (request.profileID.isNotBlank() && request.profileID.trim() != profileID) {
            throw PathProbeOperationError(
                operation = PathProbeOperation.ProfilePrecondition,
                message = "requested profile does not own the running VPN",
            )
        }
        if (access.clashPort <= 0) {
            throw PathProbeOperationError(
                operation = PathProbeOperation.ClashPrecondition,
                message = "clash API is unavailable",
                retryable = true,
            )
        }
        val artifactOwner = access.artifactOwner
            ?.takeIf { it.sessionCursor.ref == access.sessionRef }
            ?: throw PathProbeOperationError(
                operation = PathProbeOperation.VpnPrecondition,
                message = "exact VPN artifact owner is unavailable",
                retryable = true,
            )
        val producerKind = if (request.recordSamples) {
            AndroidRuntimeEvidenceProducerKind.ManualProbe
        } else {
            AndroidRuntimeEvidenceProducerKind.StartupSelfTest
        }
        val provenance = AndroidRuntimeEvidenceProvenance(
            profileID = profileID,
            owner = artifactOwner,
            producer = AndroidRuntimeEvidenceProducerRef(
                opaqueID = "${producerKind.opaquePrefix}:${producerSuffix()}",
                generation = 1L,
                kind = producerKind,
            ),
        )

        val previousSnapshot = operation(
            PathProbeOperation.RuntimeSnapshot,
            "authoritative runtime snapshot failed",
        ) {
            runtime.snapshot(profileID)?.also {
                check(it.profileID == profileID) { "path probe snapshot profile changed" }
            }
        }
        val plan = operation(PathProbeOperation.RuntimePlan, "authoritative runtime plan failed") {
            runtime.plan(previousSnapshot, target.host)
        }
        val expected = expectedStatusForURL(
            target.url,
            request.expected.trim().ifBlank { plan.policy.probeExpected },
        )
        val timeoutMS = request.timeoutMS.coerceIn(MIN_TIMEOUT_MS, MAX_TIMEOUT_MS)
        val fullSelection = if (previousSnapshot == null) emptyList() else plan.paths
        val source = if (previousSnapshot == null) PathProbeSource.Unavailable else plan.source
        val selection = fullSelection.take(request.maxPaths)
        if (
            request.recordSamples &&
            (plan.routePlan == null ||
                plan.routePlan.networkContextID.isBlank() ||
                plan.routePlan.generation <= 0L)
        ) {
            throw PathProbeOperationError(
                operation = PathProbeOperation.RuntimePlan,
                message = "manual probe plan omitted scoped RoutePlan evidence",
                retryable = true,
            )
        }
        // A batch can outlive an underlay handover, a VPN stop or a profile reload.
        // Do not send the next request or publish mixed measurements under the first plan.
        fun requireCurrent() = operation(PathProbeOperation.RuntimeAccess, "path probe runtime changed") {
            check(plan.networkContext != null && currentAccess() == access &&
                runtime.currentNetwork() == plan.networkContext) { "VPN owner or physical network changed" }
        }
        val results = selection.map { path ->
            requireCurrent()
            probePath(
                path = path,
                clashPort = access.clashPort,
                targetURL = target.url,
                timeoutMS = timeoutMS,
                expected = expected,
                sessionRef = artifactOwner.sessionCursor.ref,
            )
        }
        if (results.isNotEmpty()) requireCurrent()
        val samples = if (request.recordSamples) {
            metricSamples(profileID, results, plan)
        } else {
            emptyList()
        }
        val sampleReport = when {
            samples.isEmpty() -> PathMetricSampleReport(recorded = false)
            else -> runCatching { metricReporter.report(provenance, samples) }
                .getOrElse { failure ->
                    PathMetricSampleReport(
                        recorded = false,
                        error = failure.message ?: failure.javaClass.simpleName,
                    )
                }
        }
        // Wire names are retained for compatibility. "cache_updated" now means scoped learning
        // evidence was accepted; adaptive routing applies it through RoutePlanSnapshot, never a
        // full artifact Reload.
        val cacheUpdated = sampleReport.recorded
        val reloadRequested = sampleReport.snapshotDurable
        return PathProbeResponse(
            profileID = profileID,
            url = target.url,
            timeoutMS = timeoutMS,
            expected = expected,
            pathSource = source,
            pathCount = selection.size,
            pathCountTotal = fullSelection.size,
            maxPaths = request.maxPaths,
            pathsTruncated = selection.size < fullSelection.size,
            recordSamples = request.recordSamples,
            sampleMode = if (request.recordSamples) {
                PathProbeSampleMode.Manual
            } else {
                PathProbeSampleMode.StartupSelfTest
            },
            samplesRecorded = sampleReport.recorded,
            sampleCount = samples.size,
            sampleError = sampleReport.error,
            cacheUpdated = cacheUpdated,
            reloadRequested = reloadRequested,
            results = results,
            provenance = provenance,
        )
    }

    private fun probePath(
        path: AndroidRuntimePath,
        clashPort: Int,
        targetURL: String,
        timeoutMS: Int,
        expected: String,
        sessionRef: AndroidTunnelSessionRef?,
    ): PathProbeResult {
        val tag = path.tag.trim()
        val outcome = runCatching {
            delayProbe.probe(
                PathDelayRequest(
                    clashPort = clashPort,
                    tag = tag,
                    targetURL = targetURL,
                    timeoutMS = timeoutMS,
                    expected = expected,
                    sessionRef = sessionRef,
                ),
            )
        }.getOrElse { failure ->
            PathDelayResult(
                success = false,
                failureReason = failure.message ?: failure.javaClass.simpleName,
            )
        }
        return PathProbeResult(
            path = path,
            tag = tag,
            elapsedMS = outcome.elapsedMS.coerceAtLeast(0L),
            ok = outcome.success,
            expected = expected,
            statusCode = outcome.statusCode.takeIf { it > 0 },
            delayMS = outcome.latencyMS.takeIf { outcome.success || it > 0L },
            error = if (outcome.success) "" else outcome.failureReason,
        )
    }

    private fun metricSamples(
        profileID: String,
        results: List<PathProbeResult>,
        plan: PathProbePlan,
    ): List<PathMetricSample> = results.mapNotNull { result ->
        result.tag.takeIf(String::isNotBlank)?.let {
            PathMetricSample(
                profileID = profileID,
                matchKey = plan.matchKey,
                path = result.path,
                success = result.ok,
                latencyMS = result.delayMS ?: 0L,
                failureReason = result.error,
                networkContextID = requireNotNull(plan.routePlan).networkContextID,
                routePlanGeneration = plan.routePlan.generation,
            )
        }
    }

    private fun validateBudget(maxPaths: Int) {
        if (maxPaths !in 1..PathProbeRequest.MAX_PATHS) {
            throw PathProbeValidationError(
                field = "max_paths",
                description = "must be within 1..${PathProbeRequest.MAX_PATHS}",
            )
        }
    }

    private inline fun <T> operation(
        operation: PathProbeOperation,
        message: String,
        block: () -> T,
    ): T = try {
        block()
    } catch (error: PathProbeError) {
        throw error
    } catch (error: Exception) {
        throw PathProbeOperationError(
            operation = operation,
            message = error.message?.let { "$message: $it" } ?: message,
            retryable = true,
            cause = error,
        )
    }

    private companion object {
        const val MIN_TIMEOUT_MS = 1_000
        const val MAX_TIMEOUT_MS = 30_000
    }
}

/** Production composition for the typed control.v1 OP202 provider. */
internal object NetpilotPathDiagnostics {
    internal val typedRunner = NetpilotPathDiagnosticsRunner(
        runtime = AndroidPathProbeRuntimeAuthority,
        delayProbe = AndroidMihomoPathDelayProbe(),
        metricReporter = AndroidPathMetricSampleReporter(),
    )
}

internal data class ProbeTarget(
    val url: String,
    val host: String,
)

internal fun parseProbeTargetURL(value: String): ProbeTarget? {
    val trimmed = value.trim()
    if (trimmed.isBlank()) return null
    val parsed = runCatching { URL(trimmed) }.getOrNull() ?: return null
    val protocol = parsed.protocol.trim().lowercase()
    if (protocol != "http" && protocol != "https") return null
    val host = parsed.host.trim().trim('[', ']')
    if (host.isBlank()) return null
    return ProbeTarget(trimmed, host)
}

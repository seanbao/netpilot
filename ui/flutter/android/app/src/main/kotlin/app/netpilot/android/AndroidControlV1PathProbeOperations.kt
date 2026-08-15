package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.FieldViolation
import app.netpilot.contract.v1.PathProbeResult as ContractPathProbeResult
import app.netpilot.contract.v1.PathProbeSampleMode as ContractPathProbeSampleMode
import app.netpilot.contract.v1.PathProbeSource as ContractPathProbeSource
import app.netpilot.contract.v1.PathRef
import app.netpilot.contract.v1.PathType
import app.netpilot.contract.v1.ProbePathsRequest
import app.netpilot.contract.v1.ProbePathsResponse

internal fun interface AndroidControlV1PathProbeOperations {
    fun probePaths(request: ProbePathsRequest): ProbePathsResponse
}

/** Strict generated-proto boundary around the typed OP202 core. */
internal class AndroidTypedControlV1PathProbeOperations(
    private val probe: (PathProbeRequest) -> PathProbeResponse,
) : AndroidControlV1PathProbeOperations {
    constructor(runner: NetpilotPathDiagnosticsRunner) : this(runner::probePaths)

    override fun probePaths(request: ProbePathsRequest): ProbePathsResponse {
        val typedRequest = request.toTypedRequest()
        val response = try {
            probe(typedRequest)
        } catch (error: PathProbeValidationError) {
            invalid(error.field, error.message ?: "invalid path probe request")
        } catch (error: PathProbeOperationError) {
            throw operation(error)
        }
        return response.toContractResponse(typedRequest)
    }

    private fun ProbePathsRequest.toTypedRequest(): PathProbeRequest {
        val profileID = if (hasProfileId()) {
            profileId.trim().also { value ->
                if (value.isBlank()) invalid("profile_id", "must not be blank when present")
            }
        } else {
            ""
        }
        val url = if (hasUrl()) {
            url.trim().also { value ->
                if (parseProbeTargetURL(value) == null) {
                    invalid("url", "must be http or https and include a host")
                }
            }
        } else {
            ""
        }
        val timeoutMS = if (hasTimeoutMs()) {
            unsignedInt(timeoutMs, "timeout_ms").also { value ->
                if (value !in MIN_TIMEOUT_MS..MAX_TIMEOUT_MS) {
                    invalid("timeout_ms", "must be within $MIN_TIMEOUT_MS..$MAX_TIMEOUT_MS")
                }
            }
        } else {
            PathProbeRequest.DEFAULT_TIMEOUT_MS
        }
        val expected = if (hasExpected()) {
            expected.trim().also { value ->
                if (value.isBlank()) invalid("expected", "must not be blank when present")
            }
        } else {
            ""
        }
        if (!hasMaxPaths()) {
            invalid("max_paths", "is required")
        }
        val maxPaths = unsignedInt(maxPaths, "max_paths")
        if (maxPaths !in 1..PathProbeRequest.MAX_PATHS) {
            invalid("max_paths", "must be within 1..${PathProbeRequest.MAX_PATHS}")
        }
        return PathProbeRequest(
            profileID = profileID,
            url = url,
            timeoutMS = timeoutMS,
            expected = expected,
            recordSamples = if (hasRecordSamples()) recordSamples else true,
            maxPaths = maxPaths,
        )
    }

    private fun PathProbeResponse.toContractResponse(request: PathProbeRequest): ProbePathsResponse {
        validateResponse(request)
        return ProbePathsResponse.newBuilder()
            .setProfileId(profileID)
            .setUrl(url)
            .setTimeoutMs(timeoutMS)
            .setExpected(expected)
            .setPathSource(pathSource.toContract())
            .setPathCount(pathCount)
            .setPathCountTotal(pathCountTotal)
            .setMaxPaths(maxPaths)
            .setPathsTruncated(pathsTruncated)
            .setRecordSamples(recordSamples)
            .setSampleMode(sampleMode.toContract())
            .setSamplesRecorded(samplesRecorded)
            .setSampleCount(sampleCount)
            .setSampleError(sampleError)
            .setCacheUpdated(cacheUpdated)
            .setReloadRequested(reloadRequested)
            .addAllResults(results.mapIndexed { index, result -> result.toContract(index, expected) })
            .setProvenance(requireNotNull(provenance).toProto())
            .build()
    }

    private fun PathProbeResponse.validateResponse(request: PathProbeRequest) {
        requireProvider(profileID.isNotBlank(), "probe_paths.profile_id", "profile ID is missing")
        requireProvider(
            parseProbeTargetURL(url) != null,
            "probe_paths.url",
            "probe URL is invalid",
        )
        requireProvider(
            timeoutMS in MIN_TIMEOUT_MS..MAX_TIMEOUT_MS,
            "probe_paths.timeout_ms",
            "timeout is outside the supported range",
        )
        requireProvider(expected.isNotBlank(), "probe_paths.expected", "expected status is missing")
        if (request.profileID.isNotEmpty()) {
            requireProvider(
                profileID == request.profileID,
                "probe_paths.profile_id",
                "profile ID contradicts the request",
            )
        }
        if (request.url.isNotEmpty()) {
            requireProvider(url == request.url, "probe_paths.url", "probe URL contradicts the request")
        }
        if (request.expected.isNotEmpty() && !request.expected.equals("auto", ignoreCase = true)) {
            requireProvider(
                expected == request.expected,
                "probe_paths.expected",
                "expected status contradicts the request",
            )
        }
        requireProvider(
            timeoutMS == request.timeoutMS,
            "probe_paths.timeout_ms",
            "timeout contradicts the request",
        )
        requireProvider(
            maxPaths in 1..PathProbeRequest.MAX_PATHS,
            "probe_paths.max_paths",
            "max path budget is invalid",
        )
        requireProvider(maxPaths == request.maxPaths, "probe_paths.max_paths", "budget contradicts the request")
        requireProvider(
            recordSamples == request.recordSamples,
            "probe_paths.record_samples",
            "sampling mode contradicts the request",
        )
        requireProvider(pathCount == results.size, "probe_paths.path_count", "path count does not match results")
        requireProvider(pathCount <= maxPaths, "probe_paths.path_count", "path count exceeds max_paths")
        requireProvider(
            pathCountTotal >= pathCount,
            "probe_paths.path_count_total",
            "total path count is smaller than selected count",
        )
        requireProvider(
            pathsTruncated == (pathCount < pathCountTotal),
            "probe_paths.paths_truncated",
            "truncation flag contradicts path counts",
        )
        val expectedMode = if (recordSamples) {
            PathProbeSampleMode.Manual
        } else {
            PathProbeSampleMode.StartupSelfTest
        }
        requireProvider(
            sampleMode == expectedMode,
            "probe_paths.sample_mode",
            "sample mode contradicts record_samples",
        )
        val exactProvenance = provenance
        requireProvider(
            exactProvenance != null && exactProvenance.profileID == profileID,
            "probe_paths.provenance",
            "exact runtime evidence provenance is missing",
        )
        val expectedProducerKind = if (recordSamples) {
            AndroidRuntimeEvidenceProducerKind.ManualProbe
        } else {
            AndroidRuntimeEvidenceProducerKind.StartupSelfTest
        }
        requireProvider(
            exactProvenance?.producer?.kind == expectedProducerKind,
            "probe_paths.provenance.producer.kind",
            "producer kind contradicts record_samples",
        )
        requireProvider(
            sampleCount == if (recordSamples) results.size else 0,
            "probe_paths.sample_count",
            "sample count contradicts selected results",
        )
        if (!recordSamples) {
            requireProvider(!samplesRecorded, "probe_paths.samples_recorded", "disabled sampling cannot be recorded")
            requireProvider(sampleError.isEmpty(), "probe_paths.sample_error", "disabled sampling cannot fail")
            requireProvider(!cacheUpdated, "probe_paths.cache_updated", "disabled sampling cannot update cache")
            requireProvider(!reloadRequested, "probe_paths.reload_requested", "disabled sampling cannot reload")
        }
        if (samplesRecorded) {
            requireProvider(sampleCount > 0, "probe_paths.sample_count", "recorded samples are missing")
            requireProvider(sampleError.isEmpty(), "probe_paths.sample_error", "successful sample report has an error")
        }
        requireProvider(
            !cacheUpdated || samplesRecorded,
            "probe_paths.cache_updated",
            "cache update requires recorded samples",
        )
        requireProvider(
            !reloadRequested || cacheUpdated,
            "probe_paths.reload_requested",
            "reload requires a cache update",
        )
    }

    private fun PathProbeResult.toContract(index: Int, responseExpected: String): ContractPathProbeResult {
        val field = "probe_paths.results[$index]"
        requireProvider(tag.isNotBlank(), "$field.tag", "path tag is missing")
        requireProvider(tag == path.tag, "$field.tag", "path tag contradicts path")
        requireProvider(elapsedMS >= 0L, "$field.elapsed_ms", "elapsed time must be non-negative")
        requireProvider(expected == responseExpected, "$field.expected", "expected status contradicts response")
        statusCode?.let { value ->
            requireProvider(value in 100..599, "$field.status_code", "HTTP status code is invalid")
        }
        delayMS?.let { value ->
            requireProvider(value >= 0L, "$field.delay_ms", "delay must be non-negative")
        }
        if (ok) {
            requireProvider(delayMS != null, "$field.delay_ms", "successful probe omitted delay")
            requireProvider(error.isEmpty(), "$field.error", "successful probe carries an error")
        } else {
            requireProvider(error.isNotBlank(), "$field.error", "failed probe omitted its error")
        }
        val responseStatusCode = statusCode
        val responseDelayMS = delayMS
        val responseError = error
        return ContractPathProbeResult.newBuilder()
            .setPath(path.toContract(field))
            .setTag(tag)
            .setElapsedMs(elapsedMS)
            .setOk(ok)
            .setExpected(expected)
            .apply {
                responseStatusCode?.let(::setStatusCode)
                responseDelayMS?.let(::setDelayMs)
                if (responseError.isNotEmpty()) setError(responseError)
            }
            .build()
    }

    private fun AndroidRuntimePath.toContract(field: String): PathRef {
        val builder = PathRef.newBuilder()
        when (type.trim().lowercase()) {
            "direct" -> {
                requireProvider(name.isEmpty(), "$field.path.name", "direct path must not have a name")
                builder.setType(PathType.PATH_TYPE_DIRECT)
            }
            "proxy_group" -> {
                requireProvider(name.isNotBlank(), "$field.path.name", "proxy group name is missing")
                builder.setType(PathType.PATH_TYPE_PROXY_GROUP).setName(name)
            }
            "node" -> {
                requireProvider(name.isNotBlank(), "$field.path.name", "node name is missing")
                builder.setType(PathType.PATH_TYPE_NODE).setName(name)
            }
            else -> throw AndroidControlV1ProviderDataException(
                "$field.path.type",
                "path type is unsupported",
            )
        }
        return builder.build()
    }

    private fun PathProbeSource.toContract(): ContractPathProbeSource = when (this) {
        PathProbeSource.Request -> ContractPathProbeSource.PATH_PROBE_SOURCE_REQUEST
        PathProbeSource.AvailablePaths -> ContractPathProbeSource.PATH_PROBE_SOURCE_AVAILABLE_PATHS
        PathProbeSource.RuleOverlayFixed -> ContractPathProbeSource.PATH_PROBE_SOURCE_RULE_OVERLAY_FIXED
        PathProbeSource.RuleOverlay -> ContractPathProbeSource.PATH_PROBE_SOURCE_RULE_OVERLAY
        PathProbeSource.RuntimePolicy -> ContractPathProbeSource.PATH_PROBE_SOURCE_RUNTIME_POLICY
        PathProbeSource.Unavailable -> ContractPathProbeSource.PATH_PROBE_SOURCE_UNAVAILABLE
    }

    private fun PathProbeSampleMode.toContract(): ContractPathProbeSampleMode = when (this) {
        PathProbeSampleMode.Manual -> ContractPathProbeSampleMode.PATH_PROBE_SAMPLE_MODE_MANUAL
        PathProbeSampleMode.StartupSelfTest ->
            ContractPathProbeSampleMode.PATH_PROBE_SAMPLE_MODE_STARTUP_SELF_TEST
    }

    private fun operation(error: PathProbeOperationError): AndroidControlV1OperationException {
        val code = when (error.operation) {
            PathProbeOperation.VpnPrecondition,
            PathProbeOperation.ProfilePrecondition,
            PathProbeOperation.ClashPrecondition,
            -> ErrorCode.ERROR_CODE_FAILED_PRECONDITION
            PathProbeOperation.RuntimeAccess,
            PathProbeOperation.RuntimeSnapshot,
            PathProbeOperation.RuntimePlan,
            -> ErrorCode.ERROR_CODE_UNAVAILABLE
        }
        val field = when (error.operation) {
            PathProbeOperation.ProfilePrecondition -> "execute.probe_paths.profile_id"
            else -> "execute.probe_paths"
        }
        return AndroidControlV1OperationException(
            code = code,
            origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message = error.message ?: "path probe operation failed",
            retryable = error.retryable,
            violations = listOf(violation(field, error.message ?: "operation failed")),
        )
    }

    private fun invalid(field: String, description: String): Nothing = throw AndroidControlV1OperationException(
        code = ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        message = "path probe request is invalid",
        violations = listOf(violation("execute.probe_paths.$field", description)),
    )

    private fun unsignedInt(value: Int, field: String): Int {
        val unsigned = Integer.toUnsignedLong(value)
        if (unsigned > Int.MAX_VALUE) invalid(field, "exceeds the supported integer range")
        return unsigned.toInt()
    }

    private fun requireProvider(condition: Boolean, field: String, message: String) {
        if (!condition) throw AndroidControlV1ProviderDataException(field, message)
    }

    private fun violation(field: String, description: String): FieldViolation =
        FieldViolation.newBuilder()
            .setField(field)
            .setDescription(description)
            .build()

    private companion object {
        const val MIN_TIMEOUT_MS = 1_000
        const val MAX_TIMEOUT_MS = 30_000
    }
}

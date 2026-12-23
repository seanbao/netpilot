package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.BuildRoutePlanSnapshotRequest
import app.netpilot.contract.v1.BuildRoutePlanSnapshotResponse
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.FlowAttemptSource
import app.netpilot.contract.v1.MetricSample
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.PathRef
import app.netpilot.contract.v1.PathType
import app.netpilot.contract.v1.PlanRuntimePathsRequest
import app.netpilot.contract.v1.PlanRuntimePathsResponse
import app.netpilot.contract.v1.PreviewProfileUpdateRequest
import app.netpilot.contract.v1.PreviewProfileUpdateResponse
import app.netpilot.contract.v1.ProfileContentLease
import app.netpilot.contract.v1.ReportMetricSamplesRequest
import app.netpilot.contract.v1.ReportMetricSamplesResponse
import app.netpilot.contract.v1.ReportRuntimeObservationsRequest
import app.netpilot.contract.v1.ReportRuntimeObservationsResponse
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.ResponseEnvelope
import app.netpilot.contract.v1.RoutePlanReasonCode
import app.netpilot.contract.v1.RuntimeConfigResponse
import app.netpilot.contract.v1.RuntimeLogLevel
import app.netpilot.contract.v1.RuntimeMatchKind
import app.netpilot.contract.v1.RuntimeObservation
import app.netpilot.contract.v1.RuntimePathPlanSource
import app.netpilot.contract.v1.RuntimePathPlanningContext
import app.netpilot.contract.v1.SchemaMetadata
import app.netpilot.contract.v1.StructuredError
import com.google.protobuf.InvalidProtocolBufferException
import io.nekohasekai.netpilot.Netpilot
import java.util.UUID

internal data class AndroidRuntimeEvidenceCounts(
    val accepted: Int,
    val ignored: Int,
    val duplicate: Int,
) {
    init {
        require(accepted >= 0 && ignored >= 0 && duplicate >= 0)
    }

    val total: Int
        get() = Math.addExact(Math.addExact(accepted, ignored), duplicate)
}

internal data class AndroidMetricSampleReportReceipt(
    val batchID: String,
    val counts: AndroidRuntimeEvidenceCounts,
    val commitEvidence: AndroidMetricSampleCommitEvidence,
)

internal data class AndroidRuntimeObservationReportReceipt(
    val batchID: String,
    val counts: AndroidRuntimeEvidenceCounts,
    val stateVersion: AndroidCoreStateVersion,
)

internal interface AndroidRuntimeEvidencePort {
    /**
     * Legacy test seam. Production callers must use the exact-provenance overload below.
     */
    fun reportMetricSamples(
        @Suppress("UNUSED_PARAMETER") profileID: String,
        @Suppress("UNUSED_PARAMETER") samples: List<MetricSample>,
    ): AndroidMetricSampleReportReceipt =
        throw IllegalStateException("runtime evidence provenance is required")

    fun reportRuntimeObservations(
        @Suppress("UNUSED_PARAMETER") profileID: String,
        @Suppress("UNUSED_PARAMETER") observations: List<RuntimeObservation>,
    ): AndroidRuntimeObservationReportReceipt =
        throw IllegalStateException("runtime evidence provenance is required")

    fun reportMetricSamples(
        provenance: AndroidRuntimeEvidenceProvenance,
        samples: List<MetricSample>,
    ): AndroidMetricSampleReportReceipt = reportMetricSamples(provenance.profileID, samples)

    fun reportRuntimeObservations(
        provenance: AndroidRuntimeEvidenceProvenance,
        observations: List<RuntimeObservation>,
    ): AndroidRuntimeObservationReportReceipt =
        reportRuntimeObservations(provenance.profileID, observations)
}

internal fun interface AndroidRuntimePathPlanningPort {
    fun plan(snapshot: AndroidRuntimeSnapshot?, host: String): RuntimePathPlanDecision

    // Single-host implementations can still serve the same exact snapshot.
    // Both production ports override this with one bounded Core exchange.
    fun plan(snapshot: AndroidRuntimeSnapshot, hosts: List<String>): Map<String, RuntimePathPlanDecision> =
        (listOf("") + hosts).associateWith { plan(snapshot, it) }

    companion object {
        const val MAX_ADDITIONAL_HOSTS = 16
    }
}

internal data class AndroidCoreRoutePlanSnapshot(
    val canonicalPayload: String,
    val expectation: AndroidRoutePlanSnapshotExpectation,
    val sourceStateVersion: AndroidCoreStateVersion,
    val planningNetworkContext: AndroidRoutingNetworkContext?,
    val configurationRevision: String = "",
)

internal fun interface AndroidRuntimeRoutePlanSnapshotPort {
    fun build(snapshot: AndroidRuntimeSnapshot): AndroidCoreRoutePlanSnapshot

    fun build(snapshot: AndroidRuntimeSnapshot, artifactSHA256: String): AndroidCoreRoutePlanSnapshot =
        build(snapshot)

    fun build(snapshot: AndroidRuntimeSnapshot, artifactSHA256: String, isCurrent: () -> Boolean): AndroidCoreRoutePlanSnapshot {
        check(isCurrent())
        return build(snapshot, artifactSHA256)
    }
}

/** One immutable wire request, retained across uncertain pump deliveries. */
internal class AndroidPreparedHostInternalCoreCall<T>(
    private val send: (() -> Boolean) -> T,
) {
    fun execute(isCurrent: () -> Boolean = { true }): T = send(isCurrent)
}

/** Created only after a correlated complete Core error envelope was decoded. */
internal class AndroidDefinitiveHostInternalCoreException(
    code: ErrorCode,
    origin: ErrorOrigin,
    message: String,
    retryable: Boolean,
    violations: List<app.netpilot.contract.v1.FieldViolation>,
    reportedOrigin: ErrorOrigin = origin,
) : AndroidControlV1OperationException(code, origin, message, retryable, violations) {
    // Use the actual envelope, never a fallback origin or a localized message.
    private val scopedDeferral = violations.singleOrNull()?.field?.takeIf {
        reportedOrigin == ErrorOrigin.ERROR_ORIGIN_CORE && code == ErrorCode.ERROR_CODE_UNAVAILABLE && retryable
    }
    val scopedControlBusy = scopedDeferral == "build_route_plan_snapshot.scoped_control_busy"
    val needsFreshRoutePlanRead = scopedControlBusy ||
        scopedDeferral == "build_route_plan_snapshot.scoped_observations" ||
        scopedDeferral == "build_route_plan_snapshot.catalog_reference"
}

/**
 * Binary Core lane used only inside the Android Host process.
 *
 * The complete RequestEnvelope is encoded once. Every uncertain retry receives an identical byte
 * sequence, so evidence batch and item identities cannot change between attempts.
 */
internal class AndroidHostInternalCoreClient(
    private val ensureCoreInitialized: () -> Unit,
    private val executeCoreControlV1: (ByteArray) -> ByteArray,
    private val nowMs: () -> Long = System::currentTimeMillis,
    private val requestID: () -> String = {
        "host-internal:${UUID.randomUUID()}".take(MAX_REQUEST_ID_LENGTH)
    },
    private val maxAttempts: Int = DEFAULT_MAX_ATTEMPTS,
) {
    init {
        require(maxAttempts in 1..MAX_ATTEMPTS)
    }

    fun <T> execute(
        operation: Operation,
        request: ExecuteRequest,
        decode: (ExecuteResponse) -> T,
    ): T = prepare(operation, request, decode).execute()

    fun <T> prepare(
        operation: Operation,
        request: ExecuteRequest,
        decode: (ExecuteResponse) -> T,
    ): AndroidPreparedHostInternalCoreCall<T> = prepareCall(operation, request, null, decode)

    fun previewSubscriptionUpdate(
        request: PreviewProfileUpdateRequest,
        lease: ProfileContentLease,
        isCurrent: () -> Boolean,
    ): PreviewProfileUpdateResponse = prepareCall(
        Operation.OPERATION_PREVIEW_PROFILE_UPDATE,
        ExecuteRequest.newBuilder().setPreviewProfileUpdate(request).build(),
        lease,
    ) { it.previewProfileUpdate }.execute(isCurrent)

    private fun <T> prepareCall(
        operation: Operation,
        request: ExecuteRequest,
        profileContentLease: ProfileContentLease?,
        decode: (ExecuteResponse) -> T,
    ): AndroidPreparedHostInternalCoreCall<T> {
        require(operation in HOST_INTERNAL_OPERATIONS) { "$operation is not Host-internal" }
        require(request.operationCase.number == operation.number) {
            "${request.operationCase} does not match $operation"
        }
        require((profileContentLease != null) == (operation == Operation.OPERATION_PREVIEW_PROFILE_UPDATE))
        val now = nowMs()
        require(now > 0)
        val envelope = RequestEnvelope.newBuilder()
            .setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId(requestID())
            .setDeadlineUnixMs(Math.addExact(now, REQUEST_TIMEOUT_MS))
            .setExecute(request)
            .apply { if (profileContentLease != null) setProfileContentLease(profileContentLease) }
            .build()
        validateRequest(envelope)
        val encoded = envelope.toByteArray()
        require(encoded.isNotEmpty() && encoded.size <= AndroidControlV1Dispatcher.MAX_REQUEST_BYTES) {
            "Host-internal Core request exceeds the binary transport bound"
        }

        return AndroidPreparedHostInternalCoreCall { isCurrent ->
            executePrepared(operation, envelope, encoded, decode, isCurrent)
        }
    }

    private fun <T> executePrepared(
        operation: Operation,
        envelope: RequestEnvelope,
        encoded: ByteArray,
        decode: (ExecuteResponse) -> T,
        isCurrent: () -> Boolean,
    ): T {
        var lastFailure: Exception? = null
        repeat(maxAttempts) { attempt ->
            check(isCurrent()) { "Host-internal Core request owner is no longer current" }
            val raw = try {
                ensureCoreInitialized()
                check(isCurrent()) { "Host-internal Core request owner changed during initialization" }
                executeCoreControlV1(encoded.copyOf())
            } catch (failure: Exception) {
                lastFailure = failure
                if (attempt + 1 >= maxAttempts) throw failure
                return@repeat
            }
            // A received envelope is definitive. Correlation, shape and typed result invariants
            // fail closed locally; only transport uncertainty and explicit retryable Core errors
            // may replay the identical request bytes.
            val response = parseResponse(envelope, raw)
            if (response.hasError()) {
                val failure = response.error.toOperationException()
                // Contention, pending evidence and withdrawn catalogs require a fresh read.
                // Let the publication owner apply its bounded backoff with fresh bytes.
                if (operation == Operation.OPERATION_BUILD_ROUTE_PLAN_SNAPSHOT && failure.needsFreshRoutePlanRead) {
                    throw failure
                }
                if (!response.error.retryable || attempt + 1 >= maxAttempts) throw failure
                lastFailure = failure
                return@repeat
            }
            if (!response.hasExecute() || response.execute.resultCase.number != operation.number) {
                throw IllegalStateException("Core returned a different Host-internal operation")
            }
            return decode(response.execute)
        }
        throw requireNotNull(lastFailure)
    }

    private fun validateRequest(request: RequestEnvelope) {
        require(request.hasProtocolVersion() && request.protocolVersion == AndroidControlV1Dispatcher.PROTOCOL_VERSION)
        require(request.hasSchemaFingerprint() && request.schemaFingerprint == SchemaMetadata.SCHEMA_FINGERPRINT)
        require(request.hasRequestId() && REQUEST_ID.matches(request.requestId))
        require(request.hasDeadlineUnixMs() && request.deadlineUnixMs > nowMs())
        require(!request.hasMutationRef())
        require(request.hasExecute())
    }

    private fun parseResponse(request: RequestEnvelope, raw: ByteArray): ResponseEnvelope {
        require(raw.isNotEmpty() && raw.size <= AndroidControlV1Dispatcher.MAX_RESPONSE_BYTES) {
            "Core Host-internal response size is invalid"
        }
        val response = try {
            ResponseEnvelope.parseFrom(raw)
        } catch (failure: InvalidProtocolBufferException) {
            throw IllegalArgumentException("Core Host-internal response is not protobuf", failure)
        }
        require(response.hasProtocolVersion() && response.protocolVersion == request.protocolVersion)
        require(response.hasSchemaFingerprint() && response.schemaFingerprint == request.schemaFingerprint)
        require(response.hasRequestId() && response.requestId == request.requestId)
        require(response.hasCompletedUnixMs() && response.completedUnixMs > 0)
        require(response.hasTraceContext() == request.hasTraceContext())
        return response
    }

    private fun StructuredError.toOperationException(): AndroidDefinitiveHostInternalCoreException {
        val safeCode = code.takeUnless { it == ErrorCode.ERROR_CODE_UNSPECIFIED || it == ErrorCode.UNRECOGNIZED }
            ?: ErrorCode.ERROR_CODE_INTERNAL
        val safeOrigin = origin.takeUnless {
            it == ErrorOrigin.ERROR_ORIGIN_UNSPECIFIED || it == ErrorOrigin.UNRECOGNIZED
        } ?: ErrorOrigin.ERROR_ORIGIN_CORE
        return AndroidDefinitiveHostInternalCoreException(
            code = safeCode,
            origin = safeOrigin,
            reportedOrigin = origin,
            message = message.takeIf(String::isNotBlank) ?: "Host-internal Core operation failed",
            retryable = retryable,
            violations = fieldViolationsList,
        )
    }

    private companion object {
        const val REQUEST_TIMEOUT_MS = 5_000L
        const val DEFAULT_MAX_ATTEMPTS = 2
        const val MAX_ATTEMPTS = 3
        const val MAX_REQUEST_ID_LENGTH = 64
        val REQUEST_ID = Regex("[A-Za-z0-9._:-]{1,64}")
        val HOST_INTERNAL_OPERATIONS = setOf(
            Operation.OPERATION_PUT_PROFILE_CONTENT,
            Operation.OPERATION_GET_PROFILE_LIFECYCLE,
            Operation.OPERATION_PREVIEW_PROFILE_UPDATE,
            Operation.OPERATION_REPORT_METRIC_SAMPLES,
            Operation.OPERATION_REPORT_RUNTIME_OBSERVATIONS,
            Operation.OPERATION_PLAN_RUNTIME_PATHS,
            Operation.OPERATION_BUILD_ROUTE_PLAN_SNAPSHOT,
            Operation.OPERATION_REPORT_RUNTIME_TARGET_EVIDENCE,
            Operation.OPERATION_REPORT_RUNTIME_DNS_EVIDENCE,
        )
    }
}

internal class AndroidRoutePlanNetworkUnavailable :
    IllegalStateException("Route planning requires a current network")

internal class AndroidBinaryRuntimeCorePorts(
    private val client: AndroidHostInternalCoreClient,
    private val evidenceBatchID: (String) -> String = { prefix ->
        "$prefix-${UUID.randomUUID().toString().replace("-", "").lowercase()}"
    },
    private val networkContextProvider: () -> AndroidRoutingNetworkContext? = { null },
) : AndroidRuntimeEvidencePort, AndroidRuntimePathPlanningPort, AndroidRuntimeRoutePlanSnapshotPort,
    AndroidRuntimeTargetEvidencePort, AndroidRuntimeDNSEvidencePort {
    override fun prepareDNSEvidence(
        provenance: AndroidRuntimeEvidenceProvenance,
        scope: app.netpilot.contract.v1.RuntimeDNSReportScope,
        buffer: app.netpilot.contract.v1.RuntimeDNSBufferSnapshot,
        entries: List<app.netpilot.contract.v1.RuntimeDNSBufferedEvent>,
        batchID: String,
    ) = client.prepareRuntimeDNSEvidence(provenance, scope, buffer, entries, batchID)

    override fun prepareTargetEvidence(
        provenance: AndroidRuntimeEvidenceProvenance,
        network: AndroidRoutingNetworkContext,
        events: List<app.netpilot.contract.v1.RuntimeTargetEvent>,
        batchID: String,
    ) = client.prepareRuntimeTargetEvidence(provenance, network, events, batchID)

    override fun reportMetricSamples(
        provenance: AndroidRuntimeEvidenceProvenance,
        samples: List<MetricSample>,
    ): AndroidMetricSampleReportReceipt {
        val profileID = provenance.profileID
        validateProfileID(profileID)
        require(samples.isNotEmpty() && samples.size <= MAX_EVIDENCE_BATCH_SIZE)
        samples.forEachIndexed { index, sample -> validateMetricSample(profileID, index, sample) }
        require(samples.map(MetricSample::getId).toSet().size == samples.size) {
            "metric evidence IDs must be unique within a batch"
        }
        val batchID = evidenceBatchID("batch-metric").also(::validateEvidenceID)
        val request = ReportMetricSamplesRequest.newBuilder()
            .setProfileId(profileID)
            .setEvidenceBatchId(batchID)
            .setProvenance(provenance.toProto())
            .addAllSamples(samples)
            .setObservationLimit(RESPONSE_ITEM_LIMIT)
            .setMetricSampleLimit(RESPONSE_ITEM_LIMIT)
            .build()
        val execute = ExecuteRequest.newBuilder().setReportMetricSamples(request).build()
        return client.execute(Operation.OPERATION_REPORT_METRIC_SAMPLES, execute) { response ->
            validateMetricResponse(request, response.reportMetricSamples)
        }
    }

    override fun reportRuntimeObservations(
        provenance: AndroidRuntimeEvidenceProvenance,
        observations: List<RuntimeObservation>,
    ): AndroidRuntimeObservationReportReceipt {
        val profileID = provenance.profileID
        validateProfileID(profileID)
        require(observations.isNotEmpty() && observations.size <= MAX_EVIDENCE_BATCH_SIZE)
        observations.forEachIndexed { index, observation ->
            validateRuntimeObservation(profileID, index, observation)
        }
        require(observations.map(RuntimeObservation::getId).toSet().size == observations.size) {
            "runtime observation IDs must be unique within a batch"
        }
        val batchID = evidenceBatchID("batch-observation").also(::validateEvidenceID)
        val request = ReportRuntimeObservationsRequest.newBuilder()
            .setProfileId(profileID)
            .setEvidenceBatchId(batchID)
            .setProvenance(provenance.toProto())
            .addAllObservations(observations)
            .setReceiptOnly(true)
            .setObservationLimit(RESPONSE_ITEM_LIMIT)
            .setMetricSampleLimit(RESPONSE_ITEM_LIMIT)
            .build()
        val execute = ExecuteRequest.newBuilder().setReportRuntimeObservations(request).build()
        return client.execute(Operation.OPERATION_REPORT_RUNTIME_OBSERVATIONS, execute) { response ->
            validateObservationResponse(request, response.reportRuntimeObservations)
        }
    }

    override fun plan(snapshot: AndroidRuntimeSnapshot?, host: String): RuntimePathPlanDecision =
        readPlans(snapshot, host, emptyList()).getValue(host)

    override fun plan(snapshot: AndroidRuntimeSnapshot, hosts: List<String>): Map<String, RuntimePathPlanDecision> =
        readPlans(snapshot, "", hosts)

    private fun readPlans(
        snapshot: AndroidRuntimeSnapshot?,
        host: String,
        additional: List<String>,
    ): Map<String, RuntimePathPlanDecision> {
        fun valid(value: String) = value == value.trim() && value.length <= MAX_TEXT_LENGTH &&
            value.none(Char::isISOControl) && value.toByteArray().size <= MAX_TEXT_LENGTH
        require(valid(host))
        require(additional.size <= AndroidRuntimePathPlanningPort.MAX_ADDITIONAL_HOSTS)
        require(additional.all { it.isNotEmpty() && valid(it) } && additional.toSet().size == additional.size)
        val networkContext = snapshot?.let { networkContextProvider() }
        val request = PlanRuntimePathsRequest.newBuilder()
            .setHost(host)
            .addAllAdditionalHosts(additional)
            .apply { snapshot?.let { setContext(it.toPlanningContext(networkContext)) } }
            .build()
        val execute = ExecuteRequest.newBuilder().setPlanRuntimePaths(request).build()
        return client.execute(Operation.OPERATION_PLAN_RUNTIME_PATHS, execute) { response ->
            val root = response.planRuntimePaths
            require(root.additionalPlansCount == request.additionalHostsCount) { "runtime plan batch size differs" }
            val available = snapshot?.availablePaths?.toSet().orEmpty()
            // Publish nothing until every ordered echo, plan and authority
            // has been validated. A nested batch is never a host result.
            buildMap {
                put(host, validatePlanResponse(request, root, snapshot, networkContext, host, available))
                root.additionalPlansList.forEachIndexed { index, item ->
                    val expected = request.getAdditionalHosts(index)
                    require(item.host == expected && item.hasPlan() && item.plan.additionalPlansCount == 0) {
                        "runtime plan batch has an invalid host or nested result"
                    }
                    val decision = validatePlanResponse(request, item.plan, snapshot, networkContext, expected, available)
                    require(item.plan.graphGeneration == root.graphGeneration && item.plan.graphSha256 == root.graphSha256) {
                        "runtime plan batch changed graph"
                    }
                    put(expected, decision)
                }
            }
        }
    }

    override fun build(snapshot: AndroidRuntimeSnapshot): AndroidCoreRoutePlanSnapshot {
        throw IllegalArgumentException("RoutePlanSnapshot requires the applied artifact identity")
    }

    override fun build(snapshot: AndroidRuntimeSnapshot, artifactSHA256: String): AndroidCoreRoutePlanSnapshot =
        build(snapshot, artifactSHA256) { true }

    override fun build(snapshot: AndroidRuntimeSnapshot, artifactSHA256: String, isCurrent: () -> Boolean): AndroidCoreRoutePlanSnapshot {
        require(artifactSHA256.isCanonicalSHA256())
        require(snapshot.configurationRevision.isCanonicalSHA256())
        val networkContext = networkContextProvider() ?: throw AndroidRoutePlanNetworkUnavailable()
        val sourceIsCurrent = { isCurrent() && networkContextProvider() == networkContext }
        val request = app.netpilot.contract.v1.BuildRoutePlanSnapshotRequest.newBuilder()
            .setArtifactSha256(artifactSHA256)
            .setContext(snapshot.toPlanningContext(networkContext))
            .build()
        val execute = ExecuteRequest.newBuilder().setBuildRoutePlanSnapshot(request).build()
        return client.prepare(Operation.OPERATION_BUILD_ROUTE_PLAN_SNAPSHOT, execute) { response ->
            check(sourceIsCurrent()) { "RoutePlanSnapshot network or owner changed during Core build" }
            validateRoutePlanSnapshotResponse(
                request = request,
                response = response.buildRoutePlanSnapshot,
                snapshot = snapshot,
                networkContext = networkContext,
            )
        }.execute(sourceIsCurrent).also {
            check(sourceIsCurrent()) { "RoutePlanSnapshot network or owner changed before delivery" }
        }
    }

    private fun validateMetricResponse(
        request: ReportMetricSamplesRequest,
        response: ReportMetricSamplesResponse,
    ): AndroidMetricSampleReportReceipt {
        require(response.evidenceBatchId == request.evidenceBatchId) { "metric batch echo differs" }
        require(response.hasProvenance() && response.provenance == request.provenance) {
            "metric provenance echo differs"
        }
        val counts = evidenceCounts(
            response.acceptedCount,
            response.ignoredCount,
            response.duplicateCount,
            request.samplesCount,
        )
        val runtimeVersion = response.runtimeConfigVersion(request.profileId, "report_metric_samples")
        require(response.hasCommittedStateVersion()) { "metric response omitted committed StateVersion" }
        val committedVersion = AndroidCoreStateVersion.fromProto(
            response.committedStateVersion,
            "report_metric_samples.committed_state_version",
        )
        require(committedVersion == runtimeVersion) { "metric response StateVersion witnesses disagree" }
        val committedAt = response.committedUnixSeconds.takeIf { response.hasCommittedUnixSeconds() }
        require(response.executableRouteChanged == (committedAt != null)) {
            "metric route-change and commit-time presence disagree"
        }
        require(committedAt == null || committedAt > 0) { "metric commit time is invalid" }
        val nextExpiry = response.nextDecisionExpiryUnixSeconds
            .takeIf { response.hasNextDecisionExpiryUnixSeconds() }
        require(nextExpiry == null || nextExpiry > 0) { "metric next expiry is invalid" }
        require(committedAt == null || nextExpiry == null || nextExpiry > committedAt) {
            "metric next expiry does not follow the commit"
        }
        return AndroidMetricSampleReportReceipt(
            batchID = response.evidenceBatchId,
            counts = counts,
            commitEvidence = AndroidMetricSampleCommitEvidence(
                profileID = request.profileId,
                stateVersion = committedVersion,
                executableRouteChanged = response.executableRouteChanged,
                committedUnixSeconds = committedAt,
                nextDecisionExpiryUnixSeconds = nextExpiry,
            ),
        )
    }

    private fun validateObservationResponse(
        request: ReportRuntimeObservationsRequest,
        response: ReportRuntimeObservationsResponse,
    ): AndroidRuntimeObservationReportReceipt {
        require(response.evidenceBatchId == request.evidenceBatchId) { "observation batch echo differs" }
        require(response.hasProvenance() && response.provenance == request.provenance) {
            "observation provenance echo differs"
        }
        val counts = evidenceCounts(
            response.acceptedCount,
            response.ignoredCount,
            response.duplicateCount,
            request.observationsCount,
        )
        require(request.receiptOnly && response.hasReceipt() && !response.hasRuntimeConfig()) {
            "observation response projection differs from receipt-only request"
        }
        val receipt = response.receipt
        require(receipt.profileId == request.profileId) { "observation receipt profile differs" }
        require(receipt.hasCommittedStateVersion()) { "observation receipt omitted committed StateVersion" }
        val committedVersion = AndroidCoreStateVersion.fromProto(
            receipt.committedStateVersion,
            "report_runtime_observations.receipt.committed_state_version",
        )
        require(committedVersion.covers(AndroidCoreStateVersion.fromProto(
            request.provenance.tunnelArtifact.sourceStateVersion,
            "report_runtime_observations.provenance.tunnel_artifact.source_state_version",
        ))) { "observation receipt is outside the batch Core lineage or version" }
        return AndroidRuntimeObservationReportReceipt(
            batchID = response.evidenceBatchId,
            counts = counts,
            stateVersion = committedVersion,
        )
    }

    @Suppress("DEPRECATION")
    private fun validatePlanResponse(
        request: PlanRuntimePathsRequest,
        response: PlanRuntimePathsResponse,
        snapshot: AndroidRuntimeSnapshot?,
        networkContext: AndroidRoutingNetworkContext?,
        host: String,
        availablePaths: Set<AndroidRuntimePath>,
    ): RuntimePathPlanDecision {
        val context = request.takeIf(PlanRuntimePathsRequest::hasContext)?.context
        require(!request.hasSnapshot()) { "Host must not send retired runtime planning snapshot" }
        if (context == null) {
            require(snapshot == null) { "runtime plan omitted context for an available snapshot" }
            require(!response.hasProfileId() && !response.hasSourceStateVersion()) {
                "context-free plan invented profile StateVersion evidence"
            }
        } else {
            require(snapshot != null && context.profileId == snapshot.profileID) {
                "runtime planning context differs from local snapshot"
            }
            require(response.hasProfileId() && response.profileId == context.profileId) {
                "runtime plan profile echo differs"
            }
            require(response.hasSourceStateVersion()) { "runtime plan omitted source StateVersion" }
            val sourceVersion = AndroidCoreStateVersion.fromProto(
                response.sourceStateVersion,
                "plan_runtime_paths.source_state_version",
            )
            val requestedVersion = AndroidCoreStateVersion.fromProto(
                context.expectedStateVersion,
                "plan_runtime_paths.context.expected_state_version",
            )
            require(sourceVersion == requestedVersion && response.routePlanGeneration == sourceVersion.generation) {
                "runtime plan source StateVersion differs"
            }
        }
        val source = response.source
        require(source != RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_UNSPECIFIED && source != RuntimePathPlanSource.UNRECOGNIZED)
        require(response.pathsCount <= MAX_PLAN_PATHS)
        val paths = response.pathsList.mapIndexed { index, path ->
            path.toAndroidRuntimePath("plan_runtime_paths.paths[$index]")
        }
        require(paths.distinct() == paths) { "runtime plan paths contain duplicates" }
        if (context == null) {
            require(source == RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_AVAILABLE_PATHS && paths.isEmpty()) {
                "context-free plan must be an empty available-path result"
            }
        } else {
            checkNotNull(snapshot)
            require(paths.all(availablePaths::contains)) {
                "runtime plan returned a path outside the local Core snapshot"
            }
        }
        if (source == RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY_FIXED) {
            require(paths.size == 1) { "fixed runtime plan must contain exactly one path" }
        }
        require(response.hasMatchKey()) { "runtime plan omitted match key" }
        val kind = response.matchKey.kind
        require(kind != RuntimeMatchKind.RUNTIME_MATCH_KIND_UNSPECIFIED && kind != RuntimeMatchKind.UNRECOGNIZED)
        if (kind != RuntimeMatchKind.RUNTIME_MATCH_KIND_MATCH && host.isNotEmpty()) {
            require(response.matchKey.value.isNotBlank()) { "runtime plan match value is empty" }
        }
        require(response.hasProbePolicy()) { "runtime plan omitted probe policy" }
        val policy = response.probePolicy
        val logLevel = policy.logLevel.toWireLogLevel()
        require(policy.suspectThreshold in 1..10)
        require(policy.probeTimeoutMs in 1_000..30_000)
        require(policy.probeExpected.isNotBlank() && policy.probeExpected.length <= MAX_TEXT_LENGTH)
        val routePlan = if (context == null) {
            require(
                !response.hasPrimary() && !response.hasSecondary() &&
                    response.hedgeDelayMs == 0 && response.confidenceBps == 0 &&
                    response.reasonCode == RoutePlanReasonCode.ROUTE_PLAN_REASON_CODE_UNSPECIFIED &&
                    response.validUntilUnixMs == 0L && response.routePlanGeneration == 0L &&
                    response.graphGeneration == 0L && response.graphSha256.isEmpty() &&
                    response.policySha256.isEmpty() && response.eligibleCandidateCount == 0 &&
                    response.networkContextId.isEmpty(),
            ) { "context-free plan invented RoutePlan evidence" }
            null
        } else {
            require(response.hasPrimary()) { "runtime plan omitted primary" }
            val primary = response.primary.toAndroidRuntimePath("plan_runtime_paths.primary")
            require(paths.isNotEmpty() && primary == paths[0]) { "runtime plan primary is not paths[0]" }
            val hedgeDelay = Integer.toUnsignedLong(response.hedgeDelayMs)
            val secondary = if (response.hasSecondary()) {
                response.secondary.toAndroidRuntimePath("plan_runtime_paths.secondary").also {
                    require(paths.size >= 2 && it == paths[1] && hedgeDelay in 1..2_000) {
                        "runtime plan secondary/hedge is inconsistent"
                    }
                }
            } else {
                require(hedgeDelay == 0L) { "runtime plan hedge exists without secondary" }
                null
            }
            val confidence = Integer.toUnsignedLong(response.confidenceBps)
            val eligibleCount = Integer.toUnsignedLong(response.eligibleCandidateCount)
            require(confidence <= 10_000 && eligibleCount in paths.size.toLong()..MAX_PLAN_PATHS.toLong()) {
                "runtime plan confidence or eligible count is invalid"
            }
            val reason = response.reasonCode
            require(
                reason != RoutePlanReasonCode.ROUTE_PLAN_REASON_CODE_UNSPECIFIED &&
                    reason != RoutePlanReasonCode.UNRECOGNIZED,
            ) { "runtime plan reason is unsupported" }
            require(
                response.validUntilUnixMs > 0 && response.routePlanGeneration > 0 &&
                    response.graphGeneration != 0L && response.graphSha256.isCanonicalSHA256() &&
                    response.policySha256.isCanonicalSHA256() &&
                    response.networkContextId.isNotBlank() &&
                    response.networkContextId.length <= MAX_TEXT_LENGTH &&
                    response.networkContextId.none(Char::isISOControl),
            ) { "runtime plan identity or validity evidence is invalid" }
            RuntimeRoutePlanEvidence(
                primary = primary,
                secondary = secondary,
                hedgeDelayMS = hedgeDelay,
                confidenceBPS = confidence,
                reasonCode = reason,
                validUntilUnixMS = response.validUntilUnixMs,
                generation = response.routePlanGeneration,
                graphGeneration = response.graphGeneration,
                graphSHA256 = response.graphSha256,
                policySHA256 = response.policySha256,
                eligibleCandidateCount = eligibleCount,
                networkContextID = response.networkContextId,
            )
        }
        return RuntimePathPlanDecision(
            selection = RuntimePathSelection(paths, source),
            matchKey = RuntimeMatchKey(kind.toWireMatchKind(), response.matchKey.value),
            probePolicy = RuntimeProbePolicy(
                enabled = policy.enabled,
                logLevel = logLevel,
                suspectThreshold = policy.suspectThreshold,
                probeTimeoutMS = policy.probeTimeoutMs,
                probeExpected = policy.probeExpected,
            ),
            routePlan = routePlan,
            networkContext = networkContext,
        )
    }

    private fun validateRoutePlanSnapshotResponse(
        request: BuildRoutePlanSnapshotRequest,
        response: BuildRoutePlanSnapshotResponse,
        snapshot: AndroidRuntimeSnapshot,
        networkContext: AndroidRoutingNetworkContext?,
    ): AndroidCoreRoutePlanSnapshot {
        require(request.hasContext() && request.context.profileId == snapshot.profileID)
        require(response.profileId == snapshot.profileID)
        require(response.hasSourceStateVersion())
        val sourceVersion = AndroidCoreStateVersion.fromProto(
            response.sourceStateVersion,
            "build_route_plan_snapshot.source_state_version",
        )
        require(sourceVersion.covers(snapshot.stateVersion)) {
            "RoutePlanSnapshot source does not cover the planning input"
        }
        require(response.configurationRevision.isCanonicalSHA256())
        require(response.configurationRevision == snapshot.configurationRevision) {
            "RoutePlanSnapshot configuration changed during planning"
        }
        require(response.generation == sourceVersion.generation && response.generation > 0L)
        require(response.networkGeneration > 0L)
        require(response.schemaVersion == 5)
        // Protobuf exposes uint64 as the raw bits of a JVM Long. Values with the
        // high bit set are negative as signed Longs but remain valid non-zero
        // graph generations on the wire.
        require(response.graphGeneration != 0L)
        require(response.contentSha256.isCanonicalSHA256())
        require(response.graphSha256.isCanonicalSHA256())
        require(response.policySha256.isCanonicalSHA256())
        require(
            response.networkContextId.isNotBlank() &&
                response.networkContextId.length <= MAX_ROUTE_SNAPSHOT_CONTEXT_LENGTH &&
                response.networkContextId.none(Char::isISOControl),
        )
        require(response.planCount in 0..MAX_ROUTE_SNAPSHOT_PLANS)
        require(response.sourcePlanCount in response.planCount..MAX_ROUTE_SNAPSHOT_SOURCE_PLANS)
        require(response.droppedPlanCount == response.sourcePlanCount - response.planCount)
        val bytes = response.canonicalSnapshotJson.toByteArray()
        require(bytes.isNotEmpty() && bytes.size <= MAX_ROUTE_SNAPSHOT_BYTES)
        val payload = bytes.toString(Charsets.UTF_8)
        require(payload.toByteArray(Charsets.UTF_8).contentEquals(bytes)) {
            "RoutePlanSnapshot payload is not canonical UTF-8"
        }
        return AndroidCoreRoutePlanSnapshot(
            canonicalPayload = payload,
            expectation = AndroidRoutePlanSnapshotExpectation(
                androidNetworkGeneration = response.androidNetworkGeneration,
                networkGeneration = response.networkGeneration,
                generation = response.generation,
                contentSHA256 = response.contentSha256,
                profileID = response.profileId,
                graphSHA256 = response.graphSha256,
                policySHA256 = response.policySha256,
                networkContextID = response.networkContextId,
                planCount = response.planCount,
                droppedPlanCount = response.droppedPlanCount,
            ),
            sourceStateVersion = sourceVersion,
            planningNetworkContext = networkContext,
            configurationRevision = response.configurationRevision,
        )
    }

    private fun ReportMetricSamplesResponse.runtimeConfigVersion(profileID: String, field: String) =
        runtimeConfigVersion(hasRuntimeConfig(), runtimeConfig, profileID, field)

    private fun runtimeConfigVersion(
        present: Boolean,
        runtime: RuntimeConfigResponse,
        profileID: String,
        field: String,
    ): AndroidCoreStateVersion {
        require(present && runtime.profileId == profileID) { "$field runtime profile differs" }
        require(runtime.hasStateVersion()) { "$field runtime config omitted StateVersion" }
        return AndroidCoreStateVersion.fromProto(runtime.stateVersion, "$field.runtime_config.state_version")
    }

    private fun evidenceCounts(
        accepted: Int,
        ignored: Int,
        duplicate: Int,
        submitted: Int,
    ): AndroidRuntimeEvidenceCounts {
        val counts = AndroidRuntimeEvidenceCounts(accepted, ignored, duplicate)
        require(counts.total == submitted) { "runtime evidence counts do not cover the submitted batch" }
        return counts
    }

    private fun validateMetricSample(profileID: String, index: Int, sample: MetricSample) {
        val field = "samples[$index]"
        validateEvidenceID(sample.id)
        require(sample.profileId == profileID) { "$field belongs to another profile" }
        require(!sample.hasProvenance()) { "$field must omit item provenance" }
        require(sample.matchKind.isNotBlank() && sample.matchKind.length <= MAX_TEXT_LENGTH)
        require(sample.matchValue.length <= MAX_TEXT_LENGTH)
        sample.path.toAndroidRuntimePath("$field.path")
        require(sample.latencyMs >= 0 && sample.throughputBps >= 0 && sample.transferBytes >= 0)
        require(sample.recordedUnixSeconds > 0)
        require(sample.failureReason.length <= MAX_TEXT_LENGTH)
        val hasRoutingContext = sample.networkContextId.isNotEmpty() ||
            sample.routePlanGeneration != 0L ||
            sample.attemptSource != FlowAttemptSource.FLOW_ATTEMPT_SOURCE_UNSPECIFIED
        if (hasRoutingContext) {
            require(
                sample.networkContextId.isNotBlank() &&
                    sample.networkContextId == sample.networkContextId.trim() &&
                    sample.networkContextId.length <= 256 &&
                    sample.routePlanGeneration > 0L &&
                    sample.attemptSource != FlowAttemptSource.FLOW_ATTEMPT_SOURCE_UNSPECIFIED &&
                    sample.attemptSource != FlowAttemptSource.UNRECOGNIZED,
            ) { "$field routing context is incomplete" }
        }
    }

    private fun validateRuntimeObservation(
        profileID: String,
        index: Int,
        observation: RuntimeObservation,
    ) {
        val field = "observations[$index]"
        validateEvidenceID(observation.id)
        require(observation.profileId == profileID) { "$field belongs to another profile" }
        require(!observation.hasProvenance()) { "$field must omit item provenance" }
        require(observation.state.isNotBlank() && observation.state.length <= MAX_TEXT_LENGTH)
        require(observation.host.length <= MAX_TEXT_LENGTH)
        require(observation.destination.length <= MAX_TEXT_LENGTH)
        require(observation.rule.length <= MAX_TEXT_LENGTH)
        require(observation.outbound.length <= MAX_TEXT_LENGTH)
        require(observation.outboundType.length <= MAX_TEXT_LENGTH)
        require(observation.chainCount <= MAX_CHAIN_SIZE && observation.chainList.all { it.length <= MAX_TEXT_LENGTH })
        require(observation.uploadBytes >= 0 && observation.downloadBytes >= 0)
        require(observation.createdUnixSeconds >= 0 && observation.observedUnixSeconds > 0)
        require(observation.closedUnixSeconds >= 0)
        require(observation.reason.length <= MAX_TEXT_LENGTH)
        require(runtimeTransferObservationIsValid(observation)) { "$field has invalid transfer observations" }
    }

    private fun validateProfileID(value: String) {
        require(value.isNotBlank() && value == value.trim() && value.length <= MAX_PROFILE_ID_LENGTH)
        require(value.none(Char::isISOControl))
    }

    private fun validateEvidenceID(value: String) {
        require(value.isNotBlank() && value == value.trim() && value.length <= MAX_EVIDENCE_ID_LENGTH)
        require(value.all { it.code in 0x21..0x7e })
    }

    private fun AndroidRuntimeSnapshot.toPlanningContext(
        networkContext: AndroidRoutingNetworkContext?,
    ): RuntimePathPlanningContext {
        validateProfileID(profileID)
        return RuntimePathPlanningContext.newBuilder()
            .setProfileId(profileID)
            .setExpectedStateVersion(stateVersion.toProto())
            .apply { networkContext?.let { setNetworkContext(it.toProto()) } }
            .build()
    }

    private companion object {
        const val RESPONSE_ITEM_LIMIT = 1
        const val MAX_EVIDENCE_BATCH_SIZE = 128
        const val MAX_PLAN_PATHS = 256
        const val MAX_CHAIN_SIZE = 64
        const val MAX_PROFILE_ID_LENGTH = 256
        const val MAX_EVIDENCE_ID_LENGTH = 128
        const val MAX_TEXT_LENGTH = 2_048
        const val MAX_ROUTE_SNAPSHOT_BYTES = 1024 * 1024
        const val MAX_ROUTE_SNAPSHOT_PLANS = 4_096
        const val MAX_ROUTE_SNAPSHOT_SOURCE_PLANS = 8_192
        const val MAX_ROUTE_SNAPSHOT_CONTEXT_LENGTH = 256
    }
}

internal object AndroidProductionRuntimeCorePorts :
    AndroidRuntimeEvidencePort,
    AndroidRuntimePathPlanningPort,
    AndroidRuntimeRoutePlanSnapshotPort,
    AndroidRuntimeTargetEvidencePort, AndroidRuntimeDNSEvidencePort {
    private val delegate = AndroidBinaryRuntimeCorePorts(
        AndroidHostInternalCoreClient(
            ensureCoreInitialized = {},
            executeCoreControlV1 = Netpilot::executeCoreControlV1,
        ),
        networkContextProvider = AndroidRoutingNetworkContextAuthority::snapshot,
    )

    override fun reportMetricSamples(
        provenance: AndroidRuntimeEvidenceProvenance,
        samples: List<MetricSample>,
    ): AndroidMetricSampleReportReceipt = delegate.reportMetricSamples(provenance, samples)

    override fun reportRuntimeObservations(
        provenance: AndroidRuntimeEvidenceProvenance,
        observations: List<RuntimeObservation>,
    ): AndroidRuntimeObservationReportReceipt =
        delegate.reportRuntimeObservations(provenance, observations)

    override fun plan(snapshot: AndroidRuntimeSnapshot?, host: String): RuntimePathPlanDecision =
        delegate.plan(snapshot, host)

    override fun plan(snapshot: AndroidRuntimeSnapshot, hosts: List<String>): Map<String, RuntimePathPlanDecision> =
        delegate.plan(snapshot, hosts)

    override fun build(snapshot: AndroidRuntimeSnapshot): AndroidCoreRoutePlanSnapshot =
        delegate.build(snapshot)

    override fun build(snapshot: AndroidRuntimeSnapshot, artifactSHA256: String): AndroidCoreRoutePlanSnapshot =
        delegate.build(snapshot, artifactSHA256)

    override fun build(snapshot: AndroidRuntimeSnapshot, artifactSHA256: String, isCurrent: () -> Boolean): AndroidCoreRoutePlanSnapshot =
        delegate.build(snapshot, artifactSHA256, isCurrent)

    override fun prepareDNSEvidence(
        provenance: AndroidRuntimeEvidenceProvenance,
        scope: app.netpilot.contract.v1.RuntimeDNSReportScope,
        buffer: app.netpilot.contract.v1.RuntimeDNSBufferSnapshot,
        entries: List<app.netpilot.contract.v1.RuntimeDNSBufferedEvent>,
        batchID: String,
    ) = delegate.prepareDNSEvidence(provenance, scope, buffer, entries, batchID)

    override fun prepareTargetEvidence(
        provenance: AndroidRuntimeEvidenceProvenance,
        network: AndroidRoutingNetworkContext,
        events: List<app.netpilot.contract.v1.RuntimeTargetEvent>,
        batchID: String,
    ) = delegate.prepareTargetEvidence(provenance, network, events, batchID)
}

internal fun AndroidRuntimePath.toProto(): PathRef = PathRef.newBuilder().apply {
    when (this@toProto.type.trim().lowercase()) {
        "direct" -> {
            require(this@toProto.name.isEmpty())
            setType(PathType.PATH_TYPE_DIRECT)
        }
        "proxy_group" -> {
            require(this@toProto.name.isNotBlank() && this@toProto.name == this@toProto.name.trim())
            setType(PathType.PATH_TYPE_PROXY_GROUP).setName(this@toProto.name)
        }
        "node" -> {
            require(this@toProto.name.isNotBlank() && this@toProto.name == this@toProto.name.trim())
            setType(PathType.PATH_TYPE_NODE).setName(this@toProto.name)
        }
        else -> error("unsupported Android runtime path type: ${this@toProto.type}")
    }
}.build()

internal fun PathRef.toAndroidRuntimePath(field: String): AndroidRuntimePath = when (type) {
    PathType.PATH_TYPE_DIRECT -> {
        require(name.isEmpty()) { "$field direct path carries a name" }
        AndroidRuntimePath("direct")
    }
    PathType.PATH_TYPE_PROXY_GROUP -> AndroidRuntimePath(
        "proxy_group",
        name.takeIf { it.isNotBlank() && it == it.trim() }
            ?: throw IllegalArgumentException("$field proxy group omitted its name"),
    )
    PathType.PATH_TYPE_NODE -> AndroidRuntimePath(
        "node",
        name.takeIf { it.isNotBlank() && it == it.trim() }
            ?: throw IllegalArgumentException("$field node omitted its name"),
    )
    PathType.PATH_TYPE_UNSPECIFIED,
    PathType.UNRECOGNIZED,
    null,
    -> throw IllegalArgumentException("$field has an unsupported path type")
}

private fun String.isCanonicalSHA256(): Boolean =
    length == 71 && startsWith("sha256:") && drop(7).all { it in '0'..'9' || it in 'a'..'f' }

private fun RuntimeLogLevel.toWireLogLevel(): String = when (this) {
    RuntimeLogLevel.RUNTIME_LOG_LEVEL_ERROR -> "error"
    RuntimeLogLevel.RUNTIME_LOG_LEVEL_INFO -> "info"
    RuntimeLogLevel.RUNTIME_LOG_LEVEL_DEBUG -> "debug"
    RuntimeLogLevel.RUNTIME_LOG_LEVEL_UNSPECIFIED,
    RuntimeLogLevel.UNRECOGNIZED,
    -> throw IllegalArgumentException("runtime plan returned an unsupported log level")
}

private fun RuntimeMatchKind.toWireMatchKind(): String = when (this) {
    RuntimeMatchKind.RUNTIME_MATCH_KIND_MATCH -> "MATCH"
    RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN -> "DOMAIN"
    RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN_SUFFIX -> "DOMAIN-SUFFIX"
    RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN_KEYWORD -> "DOMAIN-KEYWORD"
    RuntimeMatchKind.RUNTIME_MATCH_KIND_IP_CIDR -> "IP-CIDR"
    RuntimeMatchKind.RUNTIME_MATCH_KIND_IP_CIDR6 -> "IP-CIDR6"
    RuntimeMatchKind.RUNTIME_MATCH_KIND_UNSPECIFIED,
    RuntimeMatchKind.UNRECOGNIZED,
    -> throw IllegalArgumentException("runtime plan returned an unsupported match kind")
}

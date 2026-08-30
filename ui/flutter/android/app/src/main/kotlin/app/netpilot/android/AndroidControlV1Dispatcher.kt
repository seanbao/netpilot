package app.netpilot.android

import app.netpilot.contract.v1.CancelDisposition
import app.netpilot.contract.v1.CancelResponse
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.FieldViolation
import app.netpilot.contract.v1.NegotiateRequest
import app.netpilot.contract.v1.NegotiateResponse
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.OperationCapability
import app.netpilot.contract.v1.OperationOwner
import app.netpilot.contract.v1.Platform
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.ResponseEnvelope
import app.netpilot.contract.v1.SchemaMetadata
import app.netpilot.contract.v1.StructuredError
import app.netpilot.contract.v1.TraceContext
import app.netpilot.contract.v1.TransportLimits
import app.netpilot.contract.v1.TunnelArtifactHostExecutionCapability
import com.google.protobuf.InvalidProtocolBufferException
import java.util.LinkedHashSet
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger

internal data class AndroidControlV1HostInfo(
    val platformVersion: String,
    val coreVersion: String,
    val diagnosticSchemaVersion: Int,
)

internal interface AndroidControlV1Observer {
    fun negotiated(schemaFingerprint: String, clientName: String) = Unit
    fun attempted(operation: Operation) = Unit
    fun observedAction(verificationAction: String?, hasMutationRef: Boolean, operation: Operation?) = Unit
    fun executed(operation: Operation) = Unit
    fun failed(operation: Operation, error: StructuredError) = Unit
}

private object NoOpAndroidControlV1Observer : AndroidControlV1Observer

internal class AndroidControlV1ResponseEncoder(
    private val wireEncoder: (ResponseEnvelope) -> ByteArray = ResponseEnvelope::toByteArray,
) {
    fun encode(
        response: ResponseEnvelope,
        expectedRequest: RequestEnvelope?,
    ): ByteArray {
        if (response.serializedSize <= AndroidControlV1Dispatcher.MAX_RESPONSE_BYTES) {
            return encodePreflighted(response)
        }

        val fallback = if (isStrictlyCorrelated(response, expectedRequest)) {
            correlatedOversizeError(response)
        } else {
            boundedSentinel()
        }
        return if (fallback.serializedSize <= AndroidControlV1Dispatcher.MAX_RESPONSE_BYTES) {
            encodePreflighted(fallback)
        } else {
            encodeSentinelDirectly()
        }
    }

    private fun encodePreflighted(response: ResponseEnvelope): ByteArray {
        val bytes = wireEncoder(response)
        return if (bytes.size <= AndroidControlV1Dispatcher.MAX_RESPONSE_BYTES) {
            bytes
        } else {
            encodeSentinelDirectly()
        }
    }

    private fun encodeSentinelDirectly(): ByteArray =
        boundedSentinel().toByteArray().also { bytes ->
            check(bytes.size <= AndroidControlV1Dispatcher.MAX_RESPONSE_BYTES) {
                "bounded response sentinel exceeds the transport limit"
            }
        }

    private fun isStrictlyCorrelated(
        response: ResponseEnvelope,
        request: RequestEnvelope?,
    ): Boolean {
        if (
            request == null ||
            !request.hasProtocolVersion() ||
            request.protocolVersion != AndroidControlV1Dispatcher.PROTOCOL_VERSION ||
            !request.hasSchemaFingerprint() ||
            request.schemaFingerprint != SchemaMetadata.SCHEMA_FINGERPRINT ||
            !request.hasRequestId() ||
            !RESPONSE_REQUEST_ID_PATTERN.matches(request.requestId) ||
            request.requestCase == RequestEnvelope.RequestCase.REQUEST_NOT_SET ||
            !response.hasProtocolVersion() ||
            response.protocolVersion != request.protocolVersion ||
            !response.hasSchemaFingerprint() ||
            response.schemaFingerprint != request.schemaFingerprint ||
            !response.hasRequestId() ||
            response.requestId != request.requestId ||
            !response.hasCompletedUnixMs() ||
            response.completedUnixMs <= 0 ||
            response.responseCase == ResponseEnvelope.ResponseCase.RESPONSE_NOT_SET ||
            request.hasTraceContext() != response.hasTraceContext()
        ) {
            return false
        }
        if (!request.hasTraceContext()) {
            return true
        }
        val requestTrace = request.traceContext
        val responseTrace = response.traceContext
        return validTraceContext(requestTrace) &&
            validTraceContext(responseTrace) &&
            traceID(requestTrace.traceparent) == traceID(responseTrace.traceparent)
    }

    private fun validTraceContext(trace: TraceContext): Boolean =
        trace.hasTraceparent() &&
            traceID(trace.traceparent) != null &&
            (!trace.hasTracestate() || validTracestate(trace.tracestate))

    private fun traceID(value: String): String? {
        val match = RESPONSE_TRACEPARENT_PATTERN.matchEntire(value) ?: return null
        if (match.groupValues[1] == "0".repeat(32) || match.groupValues[2] == "0".repeat(16)) {
            return null
        }
        return match.groupValues[1]
    }

    private fun validTracestate(value: String): Boolean {
        if (value.isEmpty() || value.length > 512 || value.any { it.code !in 0x20..0x7e }) {
            return false
        }
        val members = value.split(',')
        if (members.size > 32) {
            return false
        }
        val keys = mutableSetOf<String>()
        return members.all { member ->
            if (member.count { it == '=' } != 1) {
                return@all false
            }
            val (key, memberValue) = member.split('=', limit = 2)
            RESPONSE_TRACESTATE_KEY_PATTERN.matches(key) &&
                keys.add(key) &&
                memberValue.isNotEmpty() &&
                memberValue.first() != ' ' &&
                memberValue.last() != ' ' &&
                memberValue.none { it == ',' || it == '=' }
        }
    }

    private fun correlatedOversizeError(response: ResponseEnvelope): ResponseEnvelope =
        ResponseEnvelope.newBuilder()
            .setProtocolVersion(response.protocolVersion)
            .setSchemaFingerprint(response.schemaFingerprint)
            .setRequestId(response.requestId)
            .setCompletedUnixMs(response.completedUnixMs)
            .apply {
                if (response.hasTraceContext()) {
                    traceContext = response.traceContext
                }
            }
            .setError(oversizeError())
            .build()

    private fun boundedSentinel(): ResponseEnvelope =
        ResponseEnvelope.newBuilder()
            .setProtocolVersion(AndroidControlV1Dispatcher.PROTOCOL_VERSION)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setCompletedUnixMs(1)
            .setError(oversizeError())
            .build()

    private fun oversizeError(): StructuredError =
        StructuredError.newBuilder()
            .setCode(ErrorCode.ERROR_CODE_INTERNAL)
            .setOrigin(ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST)
            .setMessage("bridge response exceeds the transport limit")
            .setRetryable(false)
            .putMetadata("channel", AndroidControlV1Registrar.CHANNEL)
            .build()

    private companion object {
        val RESPONSE_REQUEST_ID_PATTERN = Regex("[A-Za-z0-9._:-]{1,64}")
        val RESPONSE_TRACEPARENT_PATTERN =
            Regex("00-([0-9a-f]{32})-([0-9a-f]{16})-([0-9a-f]{2})")
        val RESPONSE_TRACESTATE_KEY_PATTERN = Regex(
            "(?:[a-z][a-z0-9_\\-*/]{0,255}|[a-z0-9][a-z0-9_\\-*/]{0,240}@[a-z][a-z0-9_\\-*/]{0,13})",
        )
    }
}

/** Exact reserved operations shared by transport admission and dispatcher execution budgets. */
internal enum class AndroidControlV1ExecutionClass { Ordinary, Stop, HostRead }

internal fun ExecuteRequest.OperationCase.hostControlExecutionClass(): AndroidControlV1ExecutionClass =
    when (this) {
        ExecuteRequest.OperationCase.STOP_TUNNEL -> AndroidControlV1ExecutionClass.Stop
        ExecuteRequest.OperationCase.GET_HOST_SNAPSHOT,
        ExecuteRequest.OperationCase.QUERY_HOST_COMMAND,
        -> AndroidControlV1ExecutionClass.HostRead
        else -> AndroidControlV1ExecutionClass.Ordinary
    }

internal enum class AndroidControlV1DecodeFailure(val message: String, val violation: String) {
    Empty("bridge request is empty", "a binary RequestEnvelope is required"),
    Oversize("bridge request exceeds the transport limit", "maximum size is ${AndroidControlV1Dispatcher.MAX_REQUEST_BYTES} bytes"),
    Malformed("bridge request is not a valid RequestEnvelope", "protobuf decoding failed"),
}

internal data class AndroidControlV1DecodedRequest(
    val envelope: RequestEnvelope? = null,
    val failure: AndroidControlV1DecodeFailure? = null,
)

internal data class AndroidControlV1RequestCorrelation(val requestID: String, val trace: TraceContext?)

internal class AndroidControlV1Dispatcher(
    private val providers: AndroidControlV1ReadProviders,
    private val hostInfo: AndroidControlV1HostInfo,
    private val nowMs: () -> Long = System::currentTimeMillis,
    private val requestLedger: AndroidControlV1RequestLedger = AndroidControlV1RequestLedger(),
    private val observer: AndroidControlV1Observer = NoOpAndroidControlV1Observer,
    private val unexpectedFailureReporter: (Throwable) -> Unit = {},
    private val responseEncoder: AndroidControlV1ResponseEncoder = AndroidControlV1ResponseEncoder(),
) {
    private val inFlightCount = AtomicInteger(0)
    private val stopInFlightCount = AtomicInteger(0)
    private val hostReadInFlightCount = AtomicInteger(0)
    private val negotiated = AtomicBoolean(false)

    fun exchange(requestBytes: ByteArray?): ByteArray {
        val decoded = try {
            decodeRequest(requestBytes)
        } finally {
            requestBytes?.fill(0)
        }
        return exchangeDecoded(decoded)
    }

    internal fun exchangeDecoded(decoded: AndroidControlV1DecodedRequest): ByteArray {
        val request = decoded.envelope ?: run {
            val failure = requireNotNull(decoded.failure)
            return errorResponse(
                request = null,
                requestID = FALLBACK_REQUEST_ID,
                code = ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
                origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
                message = failure.message,
                violations = listOf(violation("request", failure.violation)),
            ).toBoundedByteArray(expectedRequest = null)
        }
        val requestID = request.requestId.takeIf(REQUEST_ID_PATTERN::matches) ?: FALLBACK_REQUEST_ID
        val observableOperation = request
            .takeIf { it.requestCase == RequestEnvelope.RequestCase.EXECUTE }
            ?.execute
            ?.operationCase
            ?.observableOperation()
        observableOperation?.let(observer::attempted)
        observer.observedAction(
            request.takeIf { it.hasExecute() && it.execute.hasVerifyRuntimeTarget() }
                ?.execute?.verifyRuntimeTarget?.actionCase?.name,
            request.hasMutationRef(), observableOperation,
        )
        validateEnvelope(request)?.let { failure ->
            return observeFailure(
                observableOperation,
                errorResponse(
                    request = request,
                    requestID = requestID,
                    code = failure.code,
                    origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
                    message = failure.message,
                    retryable = failure.retryable,
                    violations = failure.violations,
                ),
            ).toBoundedByteArray(expectedRequest = request)
        }

        if (!requestLedger.begin(requestID)) {
            return observeFailure(
                observableOperation,
                errorResponse(
                    request = request,
                    requestID = requestID,
                    code = ErrorCode.ERROR_CODE_CONFLICT,
                    origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
                    message = "bridge request ID was already used",
                    violations = listOf(violation("request_id", "request IDs must be unique")),
                ),
            ).toBoundedByteArray(expectedRequest = request)
        }

        val consumesExecutionBudget = request.requestCase == RequestEnvelope.RequestCase.EXECUTE
        val executionClass = request.execute.operationCase.hostControlExecutionClass()
        val executionCounter = when (executionClass) {
            AndroidControlV1ExecutionClass.Ordinary -> inFlightCount
            AndroidControlV1ExecutionClass.Stop -> stopInFlightCount
            AndroidControlV1ExecutionClass.HostRead -> hostReadInFlightCount
        }
        val executionLimit = if (executionClass == AndroidControlV1ExecutionClass.Ordinary) {
            MAX_IN_FLIGHT_REQUESTS
        } else {
            1
        }
        if (consumesExecutionBudget) {
            if (executionCounter.incrementAndGet() > executionLimit) {
                executionCounter.decrementAndGet()
                requestLedger.complete(requestID)
                return observeFailure(
                    observableOperation,
                    errorResponse(
                        request = request,
                        requestID = requestID,
                        code = ErrorCode.ERROR_CODE_UNAVAILABLE,
                        origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
                        message = "bridge request capacity is exhausted",
                        retryable = true,
                    ),
                ).toBoundedByteArray(expectedRequest = request)
            }
        }

        return try {
            val response = dispatchSafely(request, requestID)
            val deadline = request.deadlineUnixMs.takeIf { request.hasDeadlineUnixMs() }
            val finalResponse = if (
                deadline != null &&
                nowMs() >= deadline &&
                response.responseCase != ResponseEnvelope.ResponseCase.ERROR
            ) {
                errorResponse(
                    request = request,
                    requestID = requestID,
                    code = ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED,
                    origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
                    message = "bridge request deadline elapsed during execution",
                    retryable = true,
                    violations = listOf(violation("deadline_unix_ms", "deadline must remain in the future")),
                )
            } else {
                response
            }
            observeFailure(observableOperation, finalResponse)
                .toBoundedByteArray(expectedRequest = request)
        } finally {
            requestLedger.complete(requestID)
            if (consumesExecutionBudget) {
                executionCounter.decrementAndGet()
            }
        }
    }

    private fun dispatchSafely(request: RequestEnvelope, requestID: String): ResponseEnvelope {
        return try {
            dispatch(request, requestID)
        } catch (error: AndroidControlV1ProviderDataException) {
            errorResponse(
                request = request,
                requestID = requestID,
                code = ErrorCode.ERROR_CODE_INTERNAL,
                origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                message = "platform provider returned invalid data",
                violations = listOf(violation(error.field, error.message ?: "invalid provider data")),
            )
        } catch (error: AndroidControlV1OperationException) {
            errorResponse(
                request = request,
                requestID = requestID,
                code = error.code,
                origin = error.origin,
                message = error.message,
                retryable = error.retryable,
                violations = error.violations,
                metadata = if (error is AndroidSubscriptionDownloadException) error.safeMetadata() else emptyMap(),
            )
        } catch (error: Exception) {
            try {
                unexpectedFailureReporter(error)
            } catch (reportFailure: Throwable) {
                if (reportFailure !== error) error.addSuppressed(reportFailure)
            }
            errorResponse(
                request = request,
                requestID = requestID,
                code = ErrorCode.ERROR_CODE_INTERNAL,
                origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                message = "platform provider failed",
            )
        }
    }

    private fun observeFailure(
        operation: Operation?,
        response: ResponseEnvelope,
    ): ResponseEnvelope {
        if (operation != null && response.responseCase == ResponseEnvelope.ResponseCase.ERROR) {
            observer.failed(operation, response.error)
        }
        return response
    }

    private fun dispatch(request: RequestEnvelope, requestID: String): ResponseEnvelope =
        when (request.requestCase) {
            RequestEnvelope.RequestCase.NEGOTIATE -> negotiate(request, request.negotiate, requestID)
            RequestEnvelope.RequestCase.EXECUTE -> if (negotiated.get()) {
                execute(request, request.execute, requestID)
            } else {
                negotiationRequired(request, requestID)
            }
            RequestEnvelope.RequestCase.CANCEL -> if (negotiated.get()) {
                cancel(request, requestID)
            } else {
                negotiationRequired(request, requestID)
            }
            RequestEnvelope.RequestCase.REQUEST_NOT_SET,
            null,
            -> errorResponse(
                request = request,
                requestID = requestID,
                code = ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
                origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
                message = "bridge request has no operation",
                violations = listOf(violation("request", "exactly one request member is required")),
            )
        }

    private fun negotiate(
        envelope: RequestEnvelope,
        request: NegotiateRequest,
        requestID: String,
    ): ResponseEnvelope {
        val violations = mutableListOf<FieldViolation>()
        if (PROTOCOL_VERSION !in request.supportedProtocolVersionsList) {
            violations += violation(
                "negotiate.supported_protocol_versions",
                "protocol version $PROTOCOL_VERSION is required",
            )
        }
        if (!request.hasSchemaFingerprint() || request.schemaFingerprint != SchemaMetadata.SCHEMA_FINGERPRINT) {
            violations += violation(
                "negotiate.schema_fingerprint",
                "the compiled schema fingerprint is required",
            )
        }
        if (request.clientName.isBlank() || request.clientName.length > MAX_CLIENT_FIELD_LENGTH) {
            violations += violation("negotiate.client_name", "client name is missing or too long")
        }
        if (request.clientVersion.isBlank() || request.clientVersion.length > MAX_CLIENT_FIELD_LENGTH) {
            violations += violation("negotiate.client_version", "client version is missing or too long")
        }
        if (request.platform != Platform.PLATFORM_ANDROID) {
            violations += violation("negotiate.platform", "Android is the only enabled platform")
        }
        if (request.requestedOperationsList.any { it == Operation.UNRECOGNIZED }) {
            violations += violation("negotiate.requested_operations", "unknown operations are forbidden")
        }
        if (request.requestedOperationsList.any { it == Operation.OPERATION_UNSPECIFIED }) {
            violations += violation("negotiate.requested_operations", "unspecified operations are forbidden")
        }
        if (request.requestedOperationsCount != request.requestedOperationsList.distinct().size) {
            violations += violation("negotiate.requested_operations", "duplicate operations are forbidden")
        }
        if (violations.isNotEmpty()) {
            return errorResponse(
                request = envelope,
                requestID = requestID,
                code = ErrorCode.ERROR_CODE_PROTOCOL_MISMATCH,
                origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
                message = "bridge negotiation failed",
                violations = violations,
            )
        }

        val requested = request.requestedOperationsList
            .filter { it != Operation.OPERATION_UNSPECIFIED }
            .distinct()
        val operations = if (requested.isEmpty()) {
            Operation.values().filter { it != Operation.UNRECOGNIZED && it.number > 0 }
        } else {
            requested
        }
        val response = NegotiateResponse.newBuilder()
            .setSelectedProtocolVersion(PROTOCOL_VERSION)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setPlatform(Platform.PLATFORM_ANDROID)
            .setPlatformVersion(hostInfo.platformVersion)
            .setCoreVersion(hostInfo.coreVersion)
            .setDiagnosticSchemaVersion(hostInfo.diagnosticSchemaVersion)
            .setLimits(transportLimits())
            .addFeatures("binary_exchange")
            .addFeatures("structured_errors")
            .addFeatures("typed_platform_reads")
            .addFeatures("typed_profile_workspace")
            .addFeatures("durable_mutation_recovery")
            .addFeatures("truthful_cancel_disposition")
        if (providers.uiTelemetryEnabled) {
            response.addFeatures("typed_ui_telemetry")
        }
        if (providers.pathProbeEnabled) {
            response.addFeatures("typed_path_probe")
        }
        if (providers.activityRequestsEnabled) {
            response.addFeatures("typed_activity_requests")
        }
        if (providers.hostDiagnosticsEnabled) {
            response.addFeatures("typed_host_diagnostics")
        }
        if (providers.platformStateEnabled) {
            response.addFeatures("durable_platform_state")
            response.addFeatures("reserved_host_control_v1")
        }
        operations.forEach { response.addOperations(capability(it)) }
        negotiated.set(true)
        observer.negotiated(request.schemaFingerprint, request.clientName)
        return responseEnvelope(envelope, requestID).setNegotiate(response).build()
    }

    private fun negotiationRequired(
        request: RequestEnvelope,
        requestID: String,
    ): ResponseEnvelope =
        errorResponse(
            request = request,
            requestID = requestID,
            code = ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
            message = "bridge negotiation is required before execution",
            violations = listOf(violation("request", "negotiate this binary channel first")),
        )

    private fun execute(
        envelope: RequestEnvelope,
        request: ExecuteRequest,
        requestID: String,
    ): ResponseEnvelope {
        request.operationCase.coreRuntimeOperation()?.let { operation ->
            val result = providers.coreRuntimeOperations.execute(envelope)
            observer.executed(operation)
            return responseEnvelope(envelope, requestID).setExecute(result).build()
        }
        request.operationCase.hostMutationOperation()?.let { operation ->
            val result = providers.platformHostMutations.execute(envelope)
            observer.executed(operation)
            return responseEnvelope(envelope, requestID).setExecute(result).build()
        }
        val response = ExecuteResponse.newBuilder()
        request.operationCase.dailyUseOperation()?.let { operation ->
            val provider = providers.dailyUseOperations ?: return unavailableOperation(
                envelope, requestID, operation.name.lowercase(),
            )
            val result = provider.execute(request)
            if (result.resultCase.number != request.operationCase.number) {
                throw AndroidControlV1ProviderDataException(
                    "execute.${request.operationCase.name.lowercase()}",
                    "working-data provider returned a different operation",
                )
            }
            observer.executed(operation)
            return responseEnvelope(envelope, requestID).setExecute(result).build()
        }
        when (request.operationCase) {
            ExecuteRequest.OperationCase.TARGET_OPERATION_INTENT -> {
                val provider = providers.targetOperationIntents ?: return unavailableOperation(envelope, requestID, "target_operation_intent")
                val result = try {
                    AndroidTargetOperationIntentValidation.request(request.targetOperationIntent)
                    provider.execute(request.targetOperationIntent)
                } catch (_: TargetIntentConflict) {
                    throw AndroidControlV1OperationException(ErrorCode.ERROR_CODE_FAILED_PRECONDITION, ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                        "pending target operation changed; reload before continuing")
                } catch (_: IllegalArgumentException) {
                    throw AndroidControlV1OperationException(ErrorCode.ERROR_CODE_INVALID_ARGUMENT, ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                        "pending target operation metadata is invalid")
                } catch (_: Exception) {
                    throw AndroidControlV1OperationException(ErrorCode.ERROR_CODE_UNAVAILABLE, ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                        "pending target operation persistence outcome must be reloaded")
                }
                if (!result.hasSnapshot()) throw AndroidControlV1ProviderDataException("target_operation_intent.snapshot", "pending target operation response is missing")
                AndroidTargetOperationIntentValidation.response(request.targetOperationIntent, result)
                response.targetOperationIntent = result
                observer.executed(Operation.OPERATION_TARGET_OPERATION_INTENT)
            }
            ExecuteRequest.OperationCase.VERIFY_RUNTIME_TARGET -> {
                val provider = providers.targetVerificationOperations ?: return unavailableOperation(envelope, requestID, "verify_runtime_target")
                val result = provider.execute(request.verifyRuntimeTarget)
                AndroidTargetVerificationCodec.validateResponse(request.verifyRuntimeTarget, result)
                response.verifyRuntimeTarget = result
                observer.executed(Operation.OPERATION_VERIFY_RUNTIME_TARGET)
            }
            ExecuteRequest.OperationCase.RECOVER_RUNTIME_DNS -> {
                val provider = providers.dnsRecoveryOperations ?: return unavailableOperation(envelope, requestID, "recover_runtime_dns")
                val result = provider.execute(request.recoverRuntimeDns)
                AndroidRuntimeDNSValidation.recovery(request.recoverRuntimeDns, result)
                response.recoverRuntimeDns = result
                observer.executed(Operation.OPERATION_RECOVER_RUNTIME_DNS)
            }
            ExecuteRequest.OperationCase.QUERY_HOST_COMMAND -> {
                response.queryHostCommand = providers.hostCommandQueries.query(request.queryHostCommand)
                observer.executed(Operation.OPERATION_QUERY_HOST_COMMAND)
            }
            ExecuteRequest.OperationCase.LIST_HOST_COMMANDS -> {
                response.listHostCommands = providers.hostCommandQueries.list(request.listHostCommands)
                observer.executed(Operation.OPERATION_LIST_HOST_COMMANDS)
            }
            ExecuteRequest.OperationCase.GET_HOST_SNAPSHOT -> {
                response.getHostSnapshot = providers.hostSnapshot.hostSnapshot()
                observer.executed(Operation.OPERATION_GET_HOST_SNAPSHOT)
            }
            ExecuteRequest.OperationCase.REPORT_UI_HEARTBEAT -> {
                val operation = providers.uiTelemetryOperations ?: return unavailableOperation(
                    envelope,
                    requestID,
                    "report_ui_heartbeat",
                )
                response.reportUiHeartbeat = operation.reportHeartbeat(
                    request.reportUiHeartbeat,
                )
                observer.executed(Operation.OPERATION_REPORT_UI_HEARTBEAT)
            }
            ExecuteRequest.OperationCase.REPORT_UI_SESSION_END -> {
                val operation = providers.uiTelemetryOperations ?: return unavailableOperation(
                    envelope,
                    requestID,
                    "report_ui_session_end",
                )
                response.reportUiSessionEnd = operation.reportSessionEnd(
                    request.reportUiSessionEnd,
                )
                observer.executed(Operation.OPERATION_REPORT_UI_SESSION_END)
            }
            ExecuteRequest.OperationCase.LOAD_UI_PREFERENCES -> {
                response.loadUiPreferences =
                    AndroidControlV1ReadMapper.uiPreferences(
                        providers.effectiveUiPreferences.loadUiPreferences(),
                    )
                observer.executed(Operation.OPERATION_LOAD_UI_PREFERENCES)
            }
            ExecuteRequest.OperationCase.GET_NOTIFICATION_PERMISSION_STATUS -> {
                response.getNotificationPermissionStatus = AndroidControlV1ReadMapper.notificationPermission(
                    providers.notificationPermission.notificationPermissionStatus(),
                )
                observer.executed(Operation.OPERATION_GET_NOTIFICATION_PERMISSION_STATUS)
            }
            ExecuteRequest.OperationCase.GET_TUNNEL_STATUS -> {
                response.getTunnelStatus = AndroidControlV1ReadMapper.tunnelStatus(
                    providers.effectiveTunnelStatus.tunnelStatus(),
                )
                observer.executed(Operation.OPERATION_GET_TUNNEL_STATUS)
            }
            ExecuteRequest.OperationCase.READ_LIVE_SELECTOR_GROUPS -> {
                val provider = providers.liveSelectorGroups ?: return unavailableOperation(
                    envelope, requestID, "read_live_selector_groups",
                )
                val profileID = request.readLiveSelectorGroups.profileId
                if (profileID.isNotEmpty() && (profileID != profileID.trim() || profileID.length > 256 ||
                    profileID.any { it.code in 0..31 || it.code == 127 })) {
                    throw AndroidControlV1OperationException(
                        ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
                        ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
                        "Live selector profile ID is invalid",
                    )
                }
                response.readLiveSelectorGroups = provider.readLiveSelectorGroups(profileID)
                observer.executed(Operation.OPERATION_READ_LIVE_SELECTOR_GROUPS)
            }
            ExecuteRequest.OperationCase.GET_HOST_DIAGNOSTICS -> {
                val provider = providers.hostDiagnostics ?: return unavailableOperation(
                    envelope,
                    requestID,
                    "get_host_diagnostics",
                )
                response.getHostDiagnostics = AndroidControlV1ReadMapper.hostDiagnostics(
                    provider.hostDiagnostics(),
                )
                observer.executed(Operation.OPERATION_GET_HOST_DIAGNOSTICS)
            }
            ExecuteRequest.OperationCase.ENSURE_NOTIFICATION_PERMISSION -> {
                val operation = providers.activityRequestOperations ?: return unavailableOperation(
                    envelope,
                    requestID,
                    "ensure_notification_permission",
                )
                response.ensureNotificationPermission = operation.ensureNotificationPermission(
                    request.ensureNotificationPermission,
                )
                observer.executed(Operation.OPERATION_ENSURE_NOTIFICATION_PERMISSION)
            }
            ExecuteRequest.OperationCase.OPEN_APP_SETTINGS -> {
                val operation = providers.activityRequestOperations ?: return unavailableOperation(
                    envelope,
                    requestID,
                    "open_app_settings",
                )
                response.openAppSettings = operation.openPlatformSettings(request.openAppSettings)
                observer.executed(Operation.OPERATION_OPEN_APP_SETTINGS)
            }
            ExecuteRequest.OperationCase.EXPORT_DIAGNOSTICS -> {
                val operation = providers.activityRequestOperations ?: return unavailableOperation(
                    envelope,
                    requestID,
                    "export_diagnostics",
                )
                response.exportDiagnostics = operation.exportDiagnostics(request.exportDiagnostics)
                observer.executed(Operation.OPERATION_EXPORT_DIAGNOSTICS)
            }
            ExecuteRequest.OperationCase.PICK_PROFILE_FILE -> {
                val operation = providers.activityRequestOperations ?: return unavailableOperation(
                    envelope,
                    requestID,
                    "pick_profile_file",
                )
                response.pickProfileFile = operation.pickProfileFile(request.pickProfileFile)
                observer.executed(Operation.OPERATION_PICK_PROFILE_FILE)
            }
            ExecuteRequest.OperationCase.PROBE_PATHS -> {
                val operation = providers.pathProbeOperations ?: return errorResponse(
                    request = envelope,
                    requestID = requestID,
                    code = ErrorCode.ERROR_CODE_UNSUPPORTED_OPERATION,
                    origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                    message = "path probe operation is not configured",
                    violations = listOf(
                        violation("execute.probe_paths", "the operation is disabled by this host"),
                    ),
                )
                response.probePaths = operation.probePaths(request.probePaths)
                observer.executed(Operation.OPERATION_PROBE_PATHS)
            }
            ExecuteRequest.OperationCase.OPERATION_NOT_SET,
            null,
            -> return errorResponse(
                request = envelope,
                requestID = requestID,
                code = ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
                origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
                message = "execute request has no operation",
                violations = listOf(violation("execute.operation", "exactly one operation is required")),
            )
            else -> return errorResponse(
                request = envelope,
                requestID = requestID,
                code = ErrorCode.ERROR_CODE_UNSUPPORTED_OPERATION,
                origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                message = "operation is not enabled by the Android host",
                violations = listOf(
                    violation(
                        "execute.${request.operationCase.name.lowercase()}",
                        "the operation is disabled or still deferred",
                    ),
                ),
            )
        }
        return responseEnvelope(envelope, requestID).setExecute(response).build()
    }

    private fun unavailableOperation(
        envelope: RequestEnvelope,
        requestID: String,
        operation: String,
    ): ResponseEnvelope = errorResponse(
        request = envelope,
        requestID = requestID,
        code = ErrorCode.ERROR_CODE_UNSUPPORTED_OPERATION,
        origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        message = "$operation operation is not configured",
        violations = listOf(
            violation("execute.$operation", "the operation is disabled by this host"),
        ),
    )

    private fun cancel(envelope: RequestEnvelope, requestID: String): ResponseEnvelope {
        val target = envelope.cancel.targetRequestId
        if (!REQUEST_ID_PATTERN.matches(target)) {
            return errorResponse(
                request = envelope,
                requestID = requestID,
                code = ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
                origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
                message = "cancel target request ID is invalid",
                violations = listOf(violation("cancel.target_request_id", "a valid request ID is required")),
            )
        }
        val disposition = requestLedger.cancelDisposition(target)
        return responseEnvelope(envelope, requestID)
            .setCancel(
                CancelResponse.newBuilder()
                    .setTargetRequestId(target)
                    .setDisposition(disposition),
            )
            .build()
    }

    private fun validateEnvelope(request: RequestEnvelope): ValidationFailure? {
        val violations = mutableListOf<FieldViolation>()
        var mismatch = false
        if (!request.hasProtocolVersion() || request.protocolVersion != PROTOCOL_VERSION) {
            mismatch = true
            violations += violation("protocol_version", "protocol version $PROTOCOL_VERSION is required")
        }
        if (!request.hasSchemaFingerprint() || request.schemaFingerprint != SchemaMetadata.SCHEMA_FINGERPRINT) {
            mismatch = true
            violations += violation("schema_fingerprint", "the compiled schema fingerprint is required")
        }
        if (!request.hasRequestId() || !REQUEST_ID_PATTERN.matches(request.requestId)) {
            violations += violation("request_id", "use 1-64 ASCII letters, digits, '.', '_', ':', or '-'")
        }
        if (request.requestCase == RequestEnvelope.RequestCase.REQUEST_NOT_SET) {
            violations += violation("request", "exactly one request member is required")
        }
        validateMutationRef(request, violations)
        validateProfileContentLease(request, violations)
        validateTunnelArtifactHostExecutionCapability(request, violations)
        if (request.requestCase != RequestEnvelope.RequestCase.NEGOTIATE) {
            if (!request.hasDeadlineUnixMs()) {
                violations += violation("deadline_unix_ms", "non-negotiation requests require a deadline")
            } else {
                val now = nowMs()
                if (request.deadlineUnixMs <= now) {
                    return ValidationFailure(
                        code = ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED,
                        message = "bridge request deadline has elapsed",
                        retryable = true,
                        violations = listOf(violation("deadline_unix_ms", "deadline must be in the future")),
                    )
                }
                if (request.deadlineUnixMs - now > MAX_DEADLINE_AHEAD_MS) {
                    violations += violation(
                        "deadline_unix_ms",
                        "deadline exceeds the maximum request horizon",
                    )
                }
            }
        } else if (request.hasDeadlineUnixMs()) {
            val now = nowMs()
            if (request.deadlineUnixMs <= now) {
                return ValidationFailure(
                    code = ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED,
                    message = "bridge negotiation deadline has elapsed",
                    retryable = true,
                    violations = listOf(violation("deadline_unix_ms", "deadline must be in the future")),
                )
            }
            if (request.deadlineUnixMs - now > MAX_DEADLINE_AHEAD_MS) {
                violations += violation(
                    "deadline_unix_ms",
                    "deadline exceeds the maximum request horizon",
                )
            }
        }
        validateTraceContext(request, violations)
        if (violations.isEmpty()) {
            return null
        }
        return ValidationFailure(
            code = if (mismatch) ErrorCode.ERROR_CODE_PROTOCOL_MISMATCH else ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            message = if (mismatch) "bridge protocol contract does not match" else "bridge request is invalid",
            violations = violations,
        )
    }

    private fun validateProfileContentLease(
        request: RequestEnvelope,
        violations: MutableList<FieldViolation>,
    ) {
        val operation = request
            .takeIf { it.requestCase == RequestEnvelope.RequestCase.EXECUTE }
            ?.execute
            ?.operationCase
        val profileUpdate = when (operation) {
            ExecuteRequest.OperationCase.PREVIEW_PROFILE_UPDATE -> request.execute.previewProfileUpdate.command
            ExecuteRequest.OperationCase.APPLY_PROFILE_UPDATE -> request.execute.applyProfileUpdate.command
            else -> null
        }
        val updateAcceptsLease = profileUpdate != null &&
            profileUpdate.kind != app.netpilot.contract.v1.ProfileUpdateKind.PROFILE_UPDATE_KIND_REVISION
        val maximumContentBytes = if (profileUpdate?.kind ==
            app.netpilot.contract.v1.ProfileUpdateKind.PROFILE_UPDATE_KIND_BACKUP) {
            AndroidDailyCoreValidation.MAX_BACKUP_BYTES
        } else MAX_PROFILE_CONTENT_BYTES
        val descriptor = when (operation) {
            ExecuteRequest.OperationCase.PREVIEW_PROFILE_UPDATE,
            ExecuteRequest.OperationCase.APPLY_PROFILE_UPDATE ->
                profileUpdate?.takeIf { it.hasContentDescriptor() }?.contentDescriptor
            ExecuteRequest.OperationCase.IMPORT_PROFILE ->
                request.execute.importProfile
                    .takeIf { it.hasContentDescriptor() }
                    ?.contentDescriptor
            ExecuteRequest.OperationCase.SAVE_PROFILE ->
                request.execute.saveProfile
                    .takeIf { it.hasContentDescriptor() }
                    ?.contentDescriptor
            ExecuteRequest.OperationCase.PREVIEW_PROFILE_ARTIFACT ->
                request.execute.previewProfileArtifact
                    .takeIf { it.hasContentDescriptor() }
                    ?.contentDescriptor
            else -> null
        }
        val acceptsLease =
            operation == ExecuteRequest.OperationCase.IMPORT_PROFILE ||
                operation == ExecuteRequest.OperationCase.SAVE_PROFILE ||
                operation == ExecuteRequest.OperationCase.PREVIEW_PROFILE_ARTIFACT || updateAcceptsLease
        if (!acceptsLease) {
            if (request.hasProfileContentLease()) {
                violations += violation(
                    "profile_content_lease",
                    "profile content leases are reserved for staged content operations",
                )
            }
            return
        }
        if (descriptor == null) {
            val operationField = when (operation) {
                ExecuteRequest.OperationCase.IMPORT_PROFILE -> "import_profile"
                ExecuteRequest.OperationCase.SAVE_PROFILE -> "save_profile"
                ExecuteRequest.OperationCase.PREVIEW_PROFILE_ARTIFACT ->
                    "preview_profile_artifact"
                ExecuteRequest.OperationCase.PREVIEW_PROFILE_UPDATE -> "preview_profile_update.command"
                ExecuteRequest.OperationCase.APPLY_PROFILE_UPDATE -> "apply_profile_update.command"
                else -> "profile_content"
            }
            violations += violation(
                "execute.$operationField.content_descriptor",
                "a profile content descriptor is required",
            )
        }
        if (!request.hasProfileContentLease()) {
            // Import is not a durable mutation, so it always needs the exact
            // staged content. Save replay is different: Core may already own a
            // durable journal pin for this MutationRef. Let Core distinguish a
            // recoverable replay from a lease-less new reservation.
            if (
                operation == ExecuteRequest.OperationCase.IMPORT_PROFILE ||
                operation == ExecuteRequest.OperationCase.PREVIEW_PROFILE_ARTIFACT ||
                operation == ExecuteRequest.OperationCase.PREVIEW_PROFILE_UPDATE
            ) {
                violations += violation(
                    "profile_content_lease",
                    "profile import and draft preview require a Core content lease",
                )
            }
            return
        }
        val lease = request.profileContentLease
        val now = nowMs()
        if (
            !lease.hasOpaqueToken() ||
            lease.opaqueToken.isBlank() ||
            lease.opaqueToken != lease.opaqueToken.trim() ||
            lease.opaqueToken.length > MAX_PROFILE_CONTENT_TOKEN_LENGTH ||
            lease.opaqueToken.any(Char::isISOControl) ||
            !lease.hasDescriptor() ||
            !lease.hasCreatedUnixMs() ||
            !lease.hasExpiresUnixMs() ||
            lease.createdUnixMs <= 0 ||
            lease.expiresUnixMs <= now ||
            lease.expiresUnixMs <= lease.createdUnixMs ||
            lease.expiresUnixMs - lease.createdUnixMs > MAX_PROFILE_CONTENT_LEASE_MS
        ) {
            violations += violation(
                "profile_content_lease",
                "lease identity and lifetime must be canonical and unexpired",
            )
            return
        }
        val leaseDescriptor = lease.descriptor
        if (
            !leaseDescriptor.hasContentSizeBytes() ||
            leaseDescriptor.contentSizeBytes == 0L ||
            leaseDescriptor.contentSizeBytes > maximumContentBytes ||
            !leaseDescriptor.hasContentSha256() ||
            !PROFILE_CONTENT_SHA256_PATTERN.matches(leaseDescriptor.contentSha256)
        ) {
            violations += violation(
                "profile_content_lease.descriptor",
                "descriptor must fit the selected content kind and contain canonical SHA-256",
            )
        }
        if (descriptor != null && descriptor != leaseDescriptor) {
            violations += violation(
                "profile_content_lease.descriptor",
                "lease descriptor must exactly match the typed operation",
            )
        }
    }

    private fun validateTunnelArtifactHostExecutionCapability(
        request: RequestEnvelope,
        violations: MutableList<FieldViolation>,
    ) {
        if (request.requestCase != RequestEnvelope.RequestCase.EXECUTE) {
            return
        }
        val execute = request.execute
        val hasCapability: Boolean
        val capability: TunnelArtifactHostExecutionCapability
        val field: String
        when (execute.operationCase) {
            ExecuteRequest.OperationCase.PREPARE_TUNNEL_ARTIFACT -> {
                hasCapability = execute.prepareTunnelArtifact.hasHostExecutionCapability()
                capability = execute.prepareTunnelArtifact.hostExecutionCapability
                field = "execute.prepare_tunnel_artifact.host_execution_capability"
            }
            ExecuteRequest.OperationCase.PREVIEW_PROFILE_ARTIFACT -> {
                val preview = execute.previewProfileArtifact
                val hasLegacyFence = preview.hasSmartRouting()
                val hasAuthoritativeFence = preview.expectedPolicySha256.isNotEmpty()
                if (hasLegacyFence == hasAuthoritativeFence) {
                    violations += violation(
                        "execute.preview_profile_artifact.expected_policy_sha256",
                        "profile artifact preview requires exactly one policy fence",
                    )
                }
                if (
                    hasAuthoritativeFence &&
                    !PAYLOAD_FINGERPRINT_PATTERN.matches(preview.expectedPolicySha256)
                ) {
                    violations += violation(
                        "execute.preview_profile_artifact.expected_policy_sha256",
                        "profile artifact preview policy hash is invalid",
                    )
                }
                hasCapability = preview.hasHostExecutionCapability()
                capability = preview.hostExecutionCapability
                field = "execute.preview_profile_artifact.host_execution_capability"
            }
            else -> return
        }
        when {
            !hasCapability -> violations += violation(
                field,
                "the negotiated Android tunnel artifact execution capability is required",
            )
            !AndroidTunnelArtifactHostExecutionCapabilityProvider.isExact(
                capability,
            ) -> violations += violation(
                field,
                "the request must exactly match the negotiated Android execution capability",
            )
        }
    }

    private fun validateTraceContext(
        request: RequestEnvelope,
        violations: MutableList<FieldViolation>,
    ) {
        if (!request.hasTraceContext()) {
            return
        }
        val trace = request.traceContext
        if (!trace.hasTraceparent() || !validTraceparent(trace.traceparent)) {
            violations += violation("trace_context.traceparent", "canonical W3C version-00 traceparent is required")
        }
        if (trace.hasTracestate() && !validTracestate(trace.tracestate)) {
            violations += violation("trace_context.tracestate", "W3C tracestate syntax or limits are invalid")
        }
    }

    private fun validateMutationRef(
        request: RequestEnvelope,
        violations: MutableList<FieldViolation>,
    ) {
        val execute = request.takeIf { it.requestCase == RequestEnvelope.RequestCase.EXECUTE }?.execute
        val coreOperation = execute?.operationCase?.mutationOperation()
        val hostOperation = execute?.operationCase?.hostMutationOperation()
        if (hostOperation != null) {
            if (!request.hasMutationRef()) {
                violations += violation("mutation_ref", "host commands require a durable mutation reference")
                return
            }
            try {
                AndroidControlV1HostCommandCanonicalizer.validateMutationAdmission(request)
            } catch (error: AndroidHostCommandValidationException) {
                error.violations.forEach { hostViolation ->
                    if (violations.none {
                            it.field == hostViolation.field &&
                                it.description == hostViolation.description
                        }
                    ) {
                        violations += violation(hostViolation.field, hostViolation.description)
                    }
                }
            }
            return
        }
        if (coreOperation == null) {
            if (request.hasMutationRef()) {
                violations += violation("mutation_ref", "mutation references are reserved for durable commands")
            }
            execute?.takeIf { it.operationCase == ExecuteRequest.OperationCase.QUERY_MUTATION }?.let {
                if (!it.queryMutation.hasRef()) {
                    violations += violation("execute.query_mutation.ref", "a durable mutation reference is required")
                } else {
                    validateMutationRefValue(
                        it.queryMutation.ref,
                        "execute.query_mutation.ref",
                        null,
                        MUTATION_OPERATIONS,
                        violations,
                    )
                }
            }
            execute?.takeIf { it.operationCase == ExecuteRequest.OperationCase.QUERY_HOST_COMMAND }?.let {
                if (!it.queryHostCommand.hasRef()) {
                    violations += violation(
                        "execute.query_host_command.ref",
                        "a durable host command reference is required",
                    )
                } else {
                    validateMutationRefValue(
                        it.queryHostCommand.ref,
                        "execute.query_host_command.ref",
                        null,
                        HOST_MUTATION_OPERATIONS,
                        violations,
                    )
                }
            }
            return
        }
        if (!request.hasMutationRef()) {
            violations += violation("mutation_ref", "mutations require a durable mutation reference")
            return
        }
        validateMutationRefValue(
            request.mutationRef,
            "mutation_ref",
            coreOperation,
            MUTATION_OPERATIONS,
            violations,
        )
    }

    private fun validateMutationRefValue(
        ref: MutationRef,
        field: String,
        expectedOperation: Operation?,
        supportedOperations: Set<Operation>,
        violations: MutableList<FieldViolation>,
    ) {
        if (expectedOperation != null && ref.operation != expectedOperation) {
            violations += violation("$field.operation", "operation does not match the typed mutation")
        }
        if (ref.operation !in supportedOperations) {
            violations += violation("$field.operation", "operation is not supported by this durable command family")
        }
        if (!PAYLOAD_FINGERPRINT_PATTERN.matches(ref.payloadFingerprint)) {
            violations += violation("$field.payload_fingerprint", "use sha256 followed by 64 lowercase hex digits")
        }
        val match = MUTATION_LOGICAL_ID_PATTERN.matchEntire(ref.logicalId)
        val created = match?.groupValues?.get(1)?.toLongOrNull()
        val expires = match?.groupValues?.get(2)?.toLongOrNull()
        if (
            match == null ||
            created == null ||
            expires == null ||
            created <= 0 ||
            expires <= created ||
            expires - created > MUTATION_RECOVERY_HORIZON_MS ||
            match.groupValues[3] == "0".repeat(32) ||
            created != ref.createdUnixMs ||
            expires != ref.expiresUnixMs
        ) {
            violations += violation(
                "$field.logical_id",
                "logical ID must canonically bind its timestamps and non-zero random suffix",
            )
        }
        if (
            ref.createdUnixMs <= 0 ||
            ref.expiresUnixMs <= ref.createdUnixMs ||
            ref.expiresUnixMs - ref.createdUnixMs > MUTATION_RECOVERY_HORIZON_MS
        ) {
            violations += violation("$field.expires_unix_ms", "recovery horizon must be within 30 days")
        }
    }

    private fun validTraceparent(value: String): Boolean {
        val match = TRACEPARENT_PATTERN.matchEntire(value) ?: return false
        return match.groupValues[1] != "0".repeat(32) &&
            match.groupValues[2] != "0".repeat(16)
    }

    private fun validTracestate(value: String): Boolean {
        if (value.isEmpty() || value.length > 512 || value.any { it.code !in 0x20..0x7e }) {
            return false
        }
        val members = value.split(',')
        if (members.size > 32) {
            return false
        }
        val keys = mutableSetOf<String>()
        return members.all { member ->
            if (member.count { it == '=' } != 1) {
                return@all false
            }
            val (key, memberValue) = member.split('=', limit = 2)
            if (!TRACESTATE_KEY_PATTERN.matches(key) || !keys.add(key)) {
                return@all false
            }
            memberValue.isNotEmpty() &&
                memberValue.first() != ' ' &&
                memberValue.last() != ' ' &&
                memberValue.none { it == ',' || it == '=' }
        }
    }

    private fun capability(operation: Operation): OperationCapability {
        val enabled = operation in BASE_ENABLED_OPERATIONS ||
            (providers.uiTelemetryEnabled && operation in UI_TELEMETRY_OPERATIONS) ||
            (providers.pathProbeEnabled && operation == Operation.OPERATION_PROBE_PATHS) ||
            (providers.dnsRecoveryOperations != null && operation == Operation.OPERATION_RECOVER_RUNTIME_DNS) ||
            (providers.targetVerificationOperations != null && operation == Operation.OPERATION_VERIFY_RUNTIME_TARGET) ||
            (providers.liveSelectorGroups != null && operation == Operation.OPERATION_READ_LIVE_SELECTOR_GROUPS) ||
            (providers.targetOperationIntents != null && operation == Operation.OPERATION_TARGET_OPERATION_INTENT) ||
            (providers.activityRequestsEnabled && operation in ACTIVITY_REQUEST_OPERATIONS) ||
            (providers.dailyUseOperations != null && operation in DAILY_USE_OPERATIONS) ||
            (providers.hostDiagnosticsEnabled &&
                operation == Operation.OPERATION_GET_HOST_DIAGNOSTICS) ||
            (providers.platformStateEnabled && operation in PLATFORM_STATE_BUNDLE_OPERATIONS)
        return OperationCapability.newBuilder()
            .setOperation(operation)
            .setOwner(
                if (operation.number in 100..199 && operation != Operation.OPERATION_READ_LIVE_SELECTOR_GROUPS) {
                    OperationOwner.OPERATION_OWNER_CORE
                } else {
                    OperationOwner.OPERATION_OWNER_PLATFORM_HOST
                },
            )
            .setEnabled(enabled)
            .setCancellable(false)
            .setMutationRefRequired(operation in DURABLE_REF_OPERATIONS)
            .setMaxRequestBytes(if (enabled) MAX_REQUEST_BYTES else 0)
            .setMaxResponseBytes(if (enabled) MAX_RESPONSE_BYTES else 0)
            .apply {
                if (enabled && operation == Operation.OPERATION_VERIFY_RUNTIME_TARGET) {
                    maxRequestBytes = 16 * 1024
                    maxResponseBytes = 64 * 1024
                }
                if (enabled && operation == Operation.OPERATION_TARGET_OPERATION_INTENT) {
                    maxRequestBytes = 40 * 1024
                    maxResponseBytes = 40 * 1024
                }
                if (
                    enabled &&
                    operation in setOf(
                        Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT,
                        Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT,
                    )
                ) {
                    tunnelArtifactHostExecutionCapability =
                        AndroidTunnelArtifactHostExecutionCapabilityProvider.capability
                }
            }
            .build()
    }

    private fun transportLimits(): TransportLimits =
        TransportLimits.newBuilder()
            .setMaxRequestBytes(MAX_REQUEST_BYTES)
            .setMaxResponseBytes(MAX_RESPONSE_BYTES)
            .setMaxInFlightRequests(ADVERTISED_MAX_IN_FLIGHT_REQUESTS)
            .setDefaultDeadlineMs(DEFAULT_DEADLINE_MS)
            .build()

    private fun responseEnvelope(request: RequestEnvelope?, requestID: String): ResponseEnvelope.Builder {
        val builder = ResponseEnvelope.newBuilder()
            .setProtocolVersion(PROTOCOL_VERSION)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId(requestID)
            .setCompletedUnixMs(nowMs())
        if (request?.hasTraceContext() == true && validTraceparent(request.traceContext.traceparent)) {
            builder.traceContext = request.traceContext
        }
        return builder
    }

    private fun errorResponse(
        request: RequestEnvelope?,
        requestID: String,
        code: ErrorCode,
        origin: ErrorOrigin,
        message: String,
        retryable: Boolean = false,
        violations: List<FieldViolation> = emptyList(),
        metadata: Map<String, String> = emptyMap(),
    ): ResponseEnvelope {
        val error = StructuredError.newBuilder()
            .setCode(code)
            .setOrigin(origin)
            .setMessage(message)
            .setRetryable(retryable)
            .addAllFieldViolations(violations)
            .putAllMetadata(metadata)
            .putMetadata("channel", AndroidControlV1Registrar.CHANNEL)
        return responseEnvelope(request, requestID).setError(error).build()
    }

    private fun ResponseEnvelope.toBoundedByteArray(
        expectedRequest: RequestEnvelope?,
    ): ByteArray = responseEncoder.encode(this, expectedRequest)

    private data class ValidationFailure(
        val code: ErrorCode,
        val message: String,
        val retryable: Boolean = false,
        val violations: List<FieldViolation>,
    )

    companion object {
        const val PROTOCOL_VERSION = 1
        const val MAX_REQUEST_BYTES = 64 * 1024
        const val MAX_RESPONSE_BYTES = 2 * 1024 * 1024
        // Normal provider execution is serial, while path probes own an
        // independent bounded lane. Keep one additional exchange for the
        // supervisor to retire an unresponsive lane without consuming either
        // steady-state permit.
        const val MAX_IN_FLIGHT_REQUESTS = 3
        // Flutter must be able to report UI telemetry while a bounded path
        // probe is running. The Host coordinator still serializes ordinary
        // provider work and isolates probes on their dedicated lane.
        const val ADVERTISED_MAX_IN_FLIGHT_REQUESTS = 2
        const val DEFAULT_DEADLINE_MS = 5_000
        const val MAX_DEADLINE_AHEAD_MS = 120_000L
        private const val MUTATION_RECOVERY_HORIZON_MS = 30L * 24 * 60 * 60 * 1_000
        private const val MAX_CLIENT_FIELD_LENGTH = 128
        private const val FALLBACK_REQUEST_ID = "invalid-request"
        private val REQUEST_ID_PATTERN = Regex("[A-Za-z0-9._:-]{1,64}")
        private val MUTATION_LOGICAL_ID_PATTERN = Regex("m1:([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})")
        private val PAYLOAD_FINGERPRINT_PATTERN = Regex("sha256:[0-9a-f]{64}")
        private val PROFILE_CONTENT_SHA256_PATTERN = Regex("sha256:[0-9a-f]{64}")
        private const val MAX_PROFILE_CONTENT_BYTES = 1024L * 1024L
        private const val MAX_PROFILE_CONTENT_TOKEN_LENGTH = 256
        private const val MAX_PROFILE_CONTENT_LEASE_MS = 30L * 60L * 1_000L
        private val TRACEPARENT_PATTERN = Regex("00-([0-9a-f]{32})-([0-9a-f]{16})-([0-9a-f]{2})")
        private val TRACESTATE_KEY_PATTERN = Regex(
            "(?:[a-z][a-z0-9_\\-*/]{0,255}|[a-z0-9][a-z0-9_\\-*/]{0,240}@[a-z][a-z0-9_\\-*/]{0,13})",
        )
        private val BASE_ENABLED_OPERATIONS = setOf(
            Operation.OPERATION_READ_ENHANCEMENT_GRANT_CHOICES,
            Operation.OPERATION_PREVIEW_ENHANCEMENT_GRANT,
            Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,
            Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT,
            Operation.OPERATION_READ_ENHANCEMENT_GRANTS,
            Operation.OPERATION_READ_RUNTIME_ENHANCEMENT_TARGET_CACHE,
            Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
            Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE,
            Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED,
            Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION,
            Operation.OPERATION_GET_PROFILE_LIFECYCLE,
            Operation.OPERATION_GET_PROFILE_REVISION,
            Operation.OPERATION_PREVIEW_PROFILE_UPDATE,
            Operation.OPERATION_APPLY_PROFILE_UPDATE,
            Operation.OPERATION_UPDATE_PROFILE_SUBSCRIPTION,
            Operation.OPERATION_DELETE_PROFILE_REPAIR_INPUT,
            Operation.OPERATION_GET_APP_VPN_SCOPE,
            Operation.OPERATION_READ_RUNTIME_TARGET_EVIDENCE,
            Operation.OPERATION_READ_RUNTIME_PERSISTENT_REPAIRS,
            Operation.OPERATION_READ_PROFILE_REPAIR_INPUTS,
            Operation.OPERATION_PREVIEW_RUNTIME_PERSISTENT_REPAIR,
            Operation.OPERATION_READ_RUNTIME_TEMPORARY_TARGET_ROUTE,
            Operation.OPERATION_PREVIEW_RUNTIME_TEMPORARY_TARGET_ROUTE,
            Operation.OPERATION_READ_RUNTIME_DNS_EVIDENCE,
            Operation.OPERATION_UPDATE_APP_VPN_SCOPE,
            Operation.OPERATION_IMPORT_PROFILE,
            Operation.OPERATION_SAVE_PROFILE,
            Operation.OPERATION_LIST_PROFILES,
            Operation.OPERATION_GET_PROFILE_CONTENT,
            Operation.OPERATION_GET_PROFILE_DETAIL,
            Operation.OPERATION_LIST_BUILT_IN_POLICIES,
            Operation.OPERATION_PUT_PROFILE_CONTENT,
            Operation.OPERATION_ACTIVATE_PROFILE,
            Operation.OPERATION_RENAME_PROFILE,
            Operation.OPERATION_DELETE_PROFILE,
            Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT,
            Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT,
            Operation.OPERATION_GET_RUNTIME_CONFIG,
            Operation.OPERATION_LIST_RUNTIME_OBSERVATIONS,
            Operation.OPERATION_LIST_RUNTIME_METRIC_SAMPLES,
            Operation.OPERATION_LIST_RUNTIME_CHANGES,
            Operation.OPERATION_UPSERT_RUNTIME_POLICY,
            Operation.OPERATION_UPSERT_RULE_OVERLAY,
            Operation.OPERATION_DELETE_RULE_OVERLAY,
            Operation.OPERATION_CLEAR_DECISION_CACHE,
            Operation.OPERATION_RESTORE_DECISION_CACHE,
            Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
            Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE,
            Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE,
            Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE,
            Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR,
            Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR,
            Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED,
            Operation.OPERATION_QUERY_MUTATION,
            Operation.OPERATION_LIST_MUTATIONS,
            Operation.OPERATION_LOAD_UI_PREFERENCES,
            Operation.OPERATION_GET_NOTIFICATION_PERMISSION_STATUS,
            Operation.OPERATION_GET_TUNNEL_STATUS,
        )
        private val UI_TELEMETRY_OPERATIONS = setOf(
            Operation.OPERATION_REPORT_UI_HEARTBEAT,
            Operation.OPERATION_REPORT_UI_SESSION_END,
        )
        private val ACTIVITY_REQUEST_OPERATIONS = setOf(
            Operation.OPERATION_ENSURE_NOTIFICATION_PERMISSION,
            Operation.OPERATION_OPEN_APP_SETTINGS,
            Operation.OPERATION_EXPORT_DIAGNOSTICS,
            Operation.OPERATION_PICK_PROFILE_FILE,
        )
        private val DAILY_USE_OPERATIONS = setOf(
            Operation.OPERATION_LIST_INSTALLED_APPS,
            Operation.OPERATION_READ_RULE_DRAFT,
            Operation.OPERATION_WRITE_RULE_DRAFT,
            Operation.OPERATION_DELETE_RULE_DRAFT,
            Operation.OPERATION_FETCH_PROFILE_SUBSCRIPTION,
            Operation.OPERATION_PROFILE_SUBSCRIPTION_CHECK_SETTINGS,
        )
        private val MUTATION_OPERATIONS = setOf(
            Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED,
            Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION,
            Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,
            Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT,
            Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
            Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE,
            Operation.OPERATION_APPLY_PROFILE_UPDATE,
            Operation.OPERATION_UPDATE_PROFILE_SUBSCRIPTION,
            Operation.OPERATION_DELETE_PROFILE_REPAIR_INPUT,
            Operation.OPERATION_UPDATE_APP_VPN_SCOPE,
            Operation.OPERATION_SAVE_PROFILE,
            Operation.OPERATION_ACTIVATE_PROFILE,
            Operation.OPERATION_RENAME_PROFILE,
            Operation.OPERATION_DELETE_PROFILE,
            Operation.OPERATION_UPSERT_RUNTIME_POLICY,
            Operation.OPERATION_UPSERT_RULE_OVERLAY,
            Operation.OPERATION_DELETE_RULE_OVERLAY,
            Operation.OPERATION_CLEAR_DECISION_CACHE,
            Operation.OPERATION_RESTORE_DECISION_CACHE,
            Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
            Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE,
            Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE,
            Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE,
            Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR,
            Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR,
            Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED,
        )
        private val HOST_MUTATION_OPERATIONS = setOf(
            Operation.OPERATION_UPDATE_UI_PREFERENCES,
            Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
            Operation.OPERATION_START_TUNNEL,
            Operation.OPERATION_STOP_TUNNEL,
            Operation.OPERATION_RECOVER_TUNNEL_SESSION,
        )
        private val PLATFORM_STATE_BUNDLE_OPERATIONS = HOST_MUTATION_OPERATIONS + setOf(
            Operation.OPERATION_QUERY_HOST_COMMAND,
            Operation.OPERATION_LIST_HOST_COMMANDS,
            Operation.OPERATION_GET_HOST_SNAPSHOT,
        )
        private val DURABLE_REF_OPERATIONS = MUTATION_OPERATIONS + HOST_MUTATION_OPERATIONS
        private fun ExecuteRequest.OperationCase.mutationOperation(): Operation? =
            when (this) {
                ExecuteRequest.OperationCase.SET_SELECTOR_GROUP_SELECTION -> Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION
                ExecuteRequest.OperationCase.SET_RUNTIME_TARGET_TRANSFER_PAUSED -> Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED
                ExecuteRequest.OperationCase.CONFIRM_ENHANCEMENT_GRANT -> Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT
                ExecuteRequest.OperationCase.REVOKE_ENHANCEMENT_GRANT -> Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT
                ExecuteRequest.OperationCase.CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE -> Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE
                ExecuteRequest.OperationCase.RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE -> Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE
                ExecuteRequest.OperationCase.APPLY_PROFILE_UPDATE -> Operation.OPERATION_APPLY_PROFILE_UPDATE
                ExecuteRequest.OperationCase.UPDATE_PROFILE_SUBSCRIPTION -> Operation.OPERATION_UPDATE_PROFILE_SUBSCRIPTION
    ExecuteRequest.OperationCase.DELETE_PROFILE_REPAIR_INPUT -> Operation.OPERATION_DELETE_PROFILE_REPAIR_INPUT
                ExecuteRequest.OperationCase.UPDATE_APP_VPN_SCOPE -> Operation.OPERATION_UPDATE_APP_VPN_SCOPE
                ExecuteRequest.OperationCase.SAVE_PROFILE -> Operation.OPERATION_SAVE_PROFILE
                ExecuteRequest.OperationCase.ACTIVATE_PROFILE -> Operation.OPERATION_ACTIVATE_PROFILE
                ExecuteRequest.OperationCase.RENAME_PROFILE -> Operation.OPERATION_RENAME_PROFILE
                ExecuteRequest.OperationCase.DELETE_PROFILE -> Operation.OPERATION_DELETE_PROFILE
                ExecuteRequest.OperationCase.UPSERT_RUNTIME_POLICY ->
                    Operation.OPERATION_UPSERT_RUNTIME_POLICY
                ExecuteRequest.OperationCase.UPSERT_RULE_OVERLAY ->
                    Operation.OPERATION_UPSERT_RULE_OVERLAY
                ExecuteRequest.OperationCase.DELETE_RULE_OVERLAY ->
                    Operation.OPERATION_DELETE_RULE_OVERLAY
                ExecuteRequest.OperationCase.CLEAR_DECISION_CACHE ->
                    Operation.OPERATION_CLEAR_DECISION_CACHE
                ExecuteRequest.OperationCase.RESTORE_DECISION_CACHE ->
                    Operation.OPERATION_RESTORE_DECISION_CACHE
                ExecuteRequest.OperationCase.APPLY_RUNTIME_PERSISTENT_REPAIR -> Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR
                ExecuteRequest.OperationCase.REVOKE_RUNTIME_PERSISTENT_REPAIR -> Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR
    ExecuteRequest.OperationCase.SET_RUNTIME_PERSISTENT_REPAIR_ENABLED -> Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED
                ExecuteRequest.OperationCase.APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE ->
                    Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE
                ExecuteRequest.OperationCase.REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE ->
                    Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE
                ExecuteRequest.OperationCase.CLEAR_RUNTIME_TARGET_EVIDENCE ->
                    Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE
                ExecuteRequest.OperationCase.CLEAR_RUNTIME_DIAGNOSTICS ->
                    Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS
                else -> null
            }

        private fun ExecuteRequest.OperationCase.hostMutationOperation(): Operation? =
            when (this) {
                ExecuteRequest.OperationCase.UPDATE_UI_PREFERENCES ->
                    Operation.OPERATION_UPDATE_UI_PREFERENCES
                ExecuteRequest.OperationCase.APPLY_TUNNEL_PREFERENCES ->
                    Operation.OPERATION_APPLY_TUNNEL_PREFERENCES
                ExecuteRequest.OperationCase.START_TUNNEL -> Operation.OPERATION_START_TUNNEL
                ExecuteRequest.OperationCase.STOP_TUNNEL -> Operation.OPERATION_STOP_TUNNEL
                ExecuteRequest.OperationCase.RECOVER_TUNNEL_SESSION ->
                    Operation.OPERATION_RECOVER_TUNNEL_SESSION
                else -> null
            }

        private fun ExecuteRequest.OperationCase.observableOperation(): Operation? =
            coreRuntimeOperation() ?: hostMutationOperation() ?: dailyUseOperation() ?: when (this) {
                ExecuteRequest.OperationCase.QUERY_HOST_COMMAND ->
                    Operation.OPERATION_QUERY_HOST_COMMAND
                ExecuteRequest.OperationCase.LIST_HOST_COMMANDS ->
                    Operation.OPERATION_LIST_HOST_COMMANDS
                ExecuteRequest.OperationCase.GET_HOST_SNAPSHOT ->
                    Operation.OPERATION_GET_HOST_SNAPSHOT
                ExecuteRequest.OperationCase.REPORT_UI_HEARTBEAT ->
                    Operation.OPERATION_REPORT_UI_HEARTBEAT
                ExecuteRequest.OperationCase.REPORT_UI_SESSION_END ->
                    Operation.OPERATION_REPORT_UI_SESSION_END
                ExecuteRequest.OperationCase.VERIFY_RUNTIME_TARGET ->
                    Operation.OPERATION_VERIFY_RUNTIME_TARGET
                ExecuteRequest.OperationCase.TARGET_OPERATION_INTENT ->
                    Operation.OPERATION_TARGET_OPERATION_INTENT
                ExecuteRequest.OperationCase.RECOVER_RUNTIME_DNS ->
                    Operation.OPERATION_RECOVER_RUNTIME_DNS
                ExecuteRequest.OperationCase.PROBE_PATHS -> Operation.OPERATION_PROBE_PATHS
                ExecuteRequest.OperationCase.LOAD_UI_PREFERENCES ->
                    Operation.OPERATION_LOAD_UI_PREFERENCES
                ExecuteRequest.OperationCase.UPDATE_UI_PREFERENCES ->
                    Operation.OPERATION_UPDATE_UI_PREFERENCES
                ExecuteRequest.OperationCase.APPLY_TUNNEL_PREFERENCES ->
                    Operation.OPERATION_APPLY_TUNNEL_PREFERENCES
                ExecuteRequest.OperationCase.GET_NOTIFICATION_PERMISSION_STATUS ->
                    Operation.OPERATION_GET_NOTIFICATION_PERMISSION_STATUS
                ExecuteRequest.OperationCase.ENSURE_NOTIFICATION_PERMISSION ->
                    Operation.OPERATION_ENSURE_NOTIFICATION_PERMISSION
                ExecuteRequest.OperationCase.OPEN_APP_SETTINGS ->
                    Operation.OPERATION_OPEN_APP_SETTINGS
                ExecuteRequest.OperationCase.EXPORT_DIAGNOSTICS ->
                    Operation.OPERATION_EXPORT_DIAGNOSTICS
                ExecuteRequest.OperationCase.PICK_PROFILE_FILE ->
                    Operation.OPERATION_PICK_PROFILE_FILE
                ExecuteRequest.OperationCase.GET_TUNNEL_STATUS ->
                    Operation.OPERATION_GET_TUNNEL_STATUS
                ExecuteRequest.OperationCase.READ_LIVE_SELECTOR_GROUPS ->
                    Operation.OPERATION_READ_LIVE_SELECTOR_GROUPS
                ExecuteRequest.OperationCase.GET_HOST_DIAGNOSTICS ->
                    Operation.OPERATION_GET_HOST_DIAGNOSTICS
                else -> null
            }

        private fun violation(field: String, description: String): FieldViolation =
            FieldViolation.newBuilder().setField(field).setDescription(description).build()

        internal fun decodeRequest(bytes: ByteArray?): AndroidControlV1DecodedRequest {
            val failure = when {
                bytes == null || bytes.isEmpty() -> AndroidControlV1DecodeFailure.Empty
                bytes.size > MAX_REQUEST_BYTES -> AndroidControlV1DecodeFailure.Oversize
                else -> try {
                    return AndroidControlV1DecodedRequest(envelope = RequestEnvelope.parseFrom(bytes))
                } catch (_: InvalidProtocolBufferException) {
                    AndroidControlV1DecodeFailure.Malformed
                }
            }
            return AndroidControlV1DecodedRequest(failure = failure)
        }

        internal fun transportCorrelation(request: RequestEnvelope?): AndroidControlV1RequestCorrelation {
            val requestID = request?.requestId?.takeIf(REQUEST_ID_PATTERN::matches) ?: FALLBACK_REQUEST_ID
            val trace = request?.takeIf(RequestEnvelope::hasTraceContext)?.traceContext
            return AndroidControlV1RequestCorrelation(requestID, trace)
        }

        /** Provider-free terminal response used by coordinator close/deadline/capacity paths. */
        internal fun transportUnavailableResponse(
            correlation: AndroidControlV1RequestCorrelation,
            message: String,
            completedUnixMs: Long,
        ): ByteArray = transportBoundaryErrorResponse(
            correlation = correlation,
            code = ErrorCode.ERROR_CODE_UNAVAILABLE,
            message = message,
            completedUnixMs = completedUnixMs,
        )

        internal fun transportDeadlineExceededResponse(
            correlation: AndroidControlV1RequestCorrelation,
            completedUnixMs: Long,
        ): ByteArray = transportBoundaryErrorResponse(
            correlation = correlation,
            code = ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED,
            message = "bridge request deadline elapsed while awaiting the Android host",
            completedUnixMs = completedUnixMs,
            violations = listOf(
                violation("deadline_unix_ms", "deadline must remain in the future"),
            ),
        )

        private fun transportBoundaryErrorResponse(
            correlation: AndroidControlV1RequestCorrelation,
            code: ErrorCode,
            message: String,
            completedUnixMs: Long,
            violations: List<FieldViolation> = emptyList(),
        ): ByteArray {
            val envelope = ResponseEnvelope.newBuilder()
                .setProtocolVersion(PROTOCOL_VERSION)
                .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                .setRequestId(correlation.requestID)
                .setCompletedUnixMs(completedUnixMs)
                .setError(
                    StructuredError.newBuilder()
                        .setCode(code)
                        .setOrigin(ErrorOrigin.ERROR_ORIGIN_TRANSPORT)
                        .setMessage(message)
                        .setRetryable(true)
                        .addAllFieldViolations(violations)
                        .putMetadata("channel", AndroidControlV1Registrar.CHANNEL),
                )
            correlation.trace?.takeIf {
                TRACEPARENT_PATTERN.matches(it.traceparent) &&
                    !it.traceparent.substring(3, 35).all { digit -> digit == '0' } &&
                    !it.traceparent.substring(36, 52).all { digit -> digit == '0' }
            }?.let { envelope.traceContext = it }
            return envelope.build().toByteArray()
        }
    }
}

internal class AndroidControlV1RequestLedger(
    private val completedLimit: Int = 256,
) {
    private val inFlight = mutableSetOf<String>()
    private val completed = LinkedHashSet<String>()

    @Synchronized
    fun begin(requestID: String): Boolean {
        if (requestID in inFlight || requestID in completed) {
            return false
        }
        inFlight += requestID
        return true
    }

    @Synchronized
    fun complete(requestID: String) {
        if (!inFlight.remove(requestID)) {
            return
        }
        completed += requestID
        while (completed.size > completedLimit) {
            completed.remove(completed.first())
        }
    }

    @Synchronized
    fun cancelDisposition(targetRequestID: String): CancelDisposition =
        when {
            targetRequestID in inFlight -> CancelDisposition.CANCEL_DISPOSITION_NOT_CANCELLABLE
            targetRequestID in completed -> CancelDisposition.CANCEL_DISPOSITION_ALREADY_COMPLETED
            else -> CancelDisposition.CANCEL_DISPOSITION_NOT_FOUND
        }
}

package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.FieldViolation
import app.netpilot.contract.v1.ReportUiHeartbeatRequest
import app.netpilot.contract.v1.ReportUiHeartbeatResponse
import app.netpilot.contract.v1.ReportUiSessionEndRequest
import app.netpilot.contract.v1.ReportUiSessionEndResponse
import app.netpilot.contract.v1.TunnelLifecycleState
import app.netpilot.contract.v1.UiLifecycleState
import app.netpilot.contract.v1.UiPointerEventKind
import app.netpilot.contract.v1.UiTelemetryDisposition as UiTelemetryDispositionProto
import app.netpilot.contract.v1.UiTelemetryReceipt as UiTelemetryReceiptProto

/** Typed control.v1 boundary for the existing independent UI telemetry lane. */
internal interface AndroidControlV1UiTelemetryOperations {
    fun reportHeartbeat(request: ReportUiHeartbeatRequest): ReportUiHeartbeatResponse

    fun reportSessionEnd(request: ReportUiSessionEndRequest): ReportUiSessionEndResponse
}

internal class AndroidUiTelemetrySinkControlV1Operations(
    private val sink: UiTelemetrySink,
    private val nowMs: () -> Long = System::currentTimeMillis,
) : AndroidControlV1UiTelemetryOperations {
    override fun reportHeartbeat(request: ReportUiHeartbeatRequest): ReportUiHeartbeatResponse {
        val typed = AndroidControlV1UiTelemetryMapper.heartbeatRequest(request)
        return ReportUiHeartbeatResponse.newBuilder()
            .setReceipt(
                AndroidControlV1UiTelemetryMapper.receipt(
                    sink.submitHeartbeat(typed),
                    operation = "report_ui_heartbeat",
                    acceptedUnixMs = nowMs(),
                ),
            )
            .build()
    }

    override fun reportSessionEnd(request: ReportUiSessionEndRequest): ReportUiSessionEndResponse {
        val typed = AndroidControlV1UiTelemetryMapper.sessionEndRequest(request)
        return ReportUiSessionEndResponse.newBuilder()
            .setReceipt(
                AndroidControlV1UiTelemetryMapper.receipt(
                    sink.submitSessionEnd(typed),
                    operation = "report_ui_session_end",
                    acceptedUnixMs = nowMs(),
                ),
            )
            .build()
    }
}

internal object AndroidControlV1UiTelemetryMapper {
    fun heartbeatRequest(source: ReportUiHeartbeatRequest): UiHeartbeatRequest {
        val violations = mutableListOf<FieldViolation>()
        val prefix = "report_ui_heartbeat"
        requirePresence(source.hasSessionId(), "$prefix.session_id", violations)
        requirePresence(source.hasSequence(), "$prefix.sequence", violations)
        requirePresence(source.hasClientUnixMs(), "$prefix.client_unix_ms", violations)
        requirePresence(source.hasTabIndex(), "$prefix.tab_index", violations)
        requirePresence(source.hasBusy(), "$prefix.busy", violations)
        requirePresence(source.hasBusyPhase(), "$prefix.busy_phase", violations)
        requirePresence(
            source.hasRuntimeRefreshInProgress(),
            "$prefix.runtime_refresh_in_progress",
            violations,
        )
        requirePresence(
            source.hasStartupSelfTestInProgress(),
            "$prefix.startup_self_test_in_progress",
            violations,
        )
        requirePresence(
            source.hasExportDiagnosticsInProgress(),
            "$prefix.export_diagnostics_in_progress",
            violations,
        )
        requirePresence(source.hasLifecycle(), "$prefix.lifecycle", violations)
        requirePresence(source.hasTunnelState(), "$prefix.tunnel_state", violations)
        requirePresence(source.hasEventLoopLagMs(), "$prefix.event_loop_lag_ms", violations)
        requirePresence(source.hasMaxEventLoopLagMs(), "$prefix.max_event_loop_lag_ms", violations)
        requirePresence(source.hasSkippedCount(), "$prefix.skipped_count", violations)
        requirePresence(source.hasFrameCount(), "$prefix.frame_count", violations)
        requirePresence(source.hasFrameSlowCount(), "$prefix.frame_slow_count", violations)
        requirePresence(source.hasFrameFrozenCount(), "$prefix.frame_frozen_count", violations)
        requirePresence(source.hasFrameMaxBuildMs(), "$prefix.frame_max_build_ms", violations)
        requirePresence(source.hasFrameMaxRasterMs(), "$prefix.frame_max_raster_ms", violations)
        requirePresence(source.hasFrameMaxTotalMs(), "$prefix.frame_max_total_ms", violations)
        requirePresence(source.hasFrameLastSlowUnixMs(), "$prefix.frame_last_slow_unix_ms", violations)
        requirePresence(source.hasInputPointerDownCount(), "$prefix.input_pointer_down_count", violations)
        requirePresence(source.hasInputPointerUpCount(), "$prefix.input_pointer_up_count", violations)
        requirePresence(source.hasInputPointerCancelCount(), "$prefix.input_pointer_cancel_count", violations)
        requirePresence(
            source.hasInputLastPointerDownUnixMs(),
            "$prefix.input_last_pointer_down_unix_ms",
            violations,
        )
        requirePresence(
            source.hasInputLastPointerUpUnixMs(),
            "$prefix.input_last_pointer_up_unix_ms",
            violations,
        )
        requirePresence(
            source.hasInputLastPointerCancelUnixMs(),
            "$prefix.input_last_pointer_cancel_unix_ms",
            violations,
        )
        requirePresence(source.hasInputLastPointerUnixMs(), "$prefix.input_last_pointer_unix_ms", violations)
        requirePresence(source.hasInputLastPointerKind(), "$prefix.input_last_pointer_kind", violations)
        requirePresence(source.hasReason(), "$prefix.reason", violations)

        validateText(source.sessionId, "$prefix.session_id", MAX_SESSION_ID_LENGTH, required = true, violations)
        positive(source.sequence, "$prefix.sequence", violations)
        positive(source.clientUnixMs, "$prefix.client_unix_ms", violations)
        bounded(source.tabIndex.toLong(), 0L, MAX_TAB_INDEX.toLong(), "$prefix.tab_index", violations)
        validateText(source.busyPhase, "$prefix.busy_phase", MAX_PHASE_LENGTH, required = source.busy, violations)
        validateText(source.reason, "$prefix.reason", MAX_REASON_LENGTH, required = true, violations)
        validateLifecycle(source.lifecycle, "$prefix.lifecycle", violations)
        validateTunnelState(source.tunnelState, "$prefix.tunnel_state", violations)

        val durations = listOf(
            "$prefix.event_loop_lag_ms" to source.eventLoopLagMs,
            "$prefix.max_event_loop_lag_ms" to source.maxEventLoopLagMs,
            "$prefix.frame_max_build_ms" to source.frameMaxBuildMs,
            "$prefix.frame_max_raster_ms" to source.frameMaxRasterMs,
            "$prefix.frame_max_total_ms" to source.frameMaxTotalMs,
        )
        durations.forEach { (field, value) -> bounded(value, 0L, MAX_DURATION_MS, field, violations) }
        if (source.maxEventLoopLagMs < source.eventLoopLagMs) {
            violations += violation(
                "$prefix.max_event_loop_lag_ms",
                "maximum event-loop lag cannot be below the current lag",
            )
        }
        val counters = listOf(
            "$prefix.skipped_count" to source.skippedCount,
            "$prefix.frame_count" to source.frameCount,
            "$prefix.frame_slow_count" to source.frameSlowCount,
            "$prefix.frame_frozen_count" to source.frameFrozenCount,
            "$prefix.input_pointer_down_count" to source.inputPointerDownCount,
            "$prefix.input_pointer_up_count" to source.inputPointerUpCount,
            "$prefix.input_pointer_cancel_count" to source.inputPointerCancelCount,
        )
        counters.forEach { (field, value) -> nonNegative(value, field, violations) }
        if (source.frameSlowCount > source.frameCount) {
            violations += violation("$prefix.frame_slow_count", "slow frame count cannot exceed total frames")
        }
        if (source.frameFrozenCount > source.frameSlowCount) {
            violations += violation("$prefix.frame_frozen_count", "frozen frame count cannot exceed slow frames")
        }
        val timestamps = listOf(
            "$prefix.frame_last_slow_unix_ms" to source.frameLastSlowUnixMs,
            "$prefix.input_last_pointer_down_unix_ms" to source.inputLastPointerDownUnixMs,
            "$prefix.input_last_pointer_up_unix_ms" to source.inputLastPointerUpUnixMs,
            "$prefix.input_last_pointer_cancel_unix_ms" to source.inputLastPointerCancelUnixMs,
            "$prefix.input_last_pointer_unix_ms" to source.inputLastPointerUnixMs,
        )
        timestamps.forEach { (field, value) ->
            bounded(value, 0L, source.clientUnixMs.coerceAtLeast(0L), field, violations)
        }
        val lastInput = maxOf(
            source.inputLastPointerDownUnixMs,
            source.inputLastPointerUpUnixMs,
            source.inputLastPointerCancelUnixMs,
        )
        if (source.inputLastPointerUnixMs != lastInput) {
            violations += violation(
                "$prefix.input_last_pointer_unix_ms",
                "last pointer timestamp must equal the latest typed pointer timestamp",
            )
        }
        if (
            source.inputLastPointerUnixMs == 0L &&
            source.inputLastPointerKind != UiPointerEventKind.UI_POINTER_EVENT_KIND_UNSPECIFIED
        ) {
            violations += violation(
                "$prefix.input_last_pointer_kind",
                "pointer kind must be unspecified when no pointer was observed",
            )
        } else if (
            source.inputLastPointerUnixMs > 0L &&
            source.inputLastPointerKind !in SUPPORTED_POINTER_KINDS
        ) {
            violations += violation(
                "$prefix.input_last_pointer_kind",
                "a supported pointer kind is required for an observed pointer",
            )
        }
        throwIfInvalid("typed UI heartbeat request is invalid", violations)

        return UiHeartbeatRequest(
            clientTimeMS = source.clientUnixMs,
            sessionID = source.sessionId,
            sequence = source.sequence,
            tabIndex = source.tabIndex,
            busy = source.busy,
            busyPhase = source.busyPhase,
            runtimeRefreshInProgress = source.runtimeRefreshInProgress,
            startupSelfTestInProgress = source.startupSelfTestInProgress,
            exportDiagnosticsInProgress = source.exportDiagnosticsInProgress,
            lifecycle = lifecycle(source.lifecycle),
            tunnelStatus = tunnelState(source.tunnelState),
            eventLoopLagMS = source.eventLoopLagMs,
            maxEventLoopLagMS = source.maxEventLoopLagMs,
            skippedCount = source.skippedCount,
            frameCount = source.frameCount,
            frameSlowCount = source.frameSlowCount,
            frameFrozenCount = source.frameFrozenCount,
            frameMaxBuildMS = source.frameMaxBuildMs,
            frameMaxRasterMS = source.frameMaxRasterMs,
            frameMaxTotalMS = source.frameMaxTotalMs,
            frameLastSlowAt = source.frameLastSlowUnixMs,
            inputPointerDownCount = source.inputPointerDownCount,
            inputPointerUpCount = source.inputPointerUpCount,
            inputPointerCancelCount = source.inputPointerCancelCount,
            inputLastPointerDownAt = source.inputLastPointerDownUnixMs,
            inputLastPointerUpAt = source.inputLastPointerUpUnixMs,
            inputLastPointerCancelAt = source.inputLastPointerCancelUnixMs,
            inputLastPointerAt = source.inputLastPointerUnixMs,
            inputLastPointerKind = pointerKind(source.inputLastPointerKind),
            reason = source.reason,
        )
    }

    fun sessionEndRequest(source: ReportUiSessionEndRequest): UiSessionEndRequest {
        val violations = mutableListOf<FieldViolation>()
        val prefix = "report_ui_session_end"
        requirePresence(source.hasSessionId(), "$prefix.session_id", violations)
        requirePresence(source.hasSequence(), "$prefix.sequence", violations)
        requirePresence(source.hasClientUnixMs(), "$prefix.client_unix_ms", violations)
        requirePresence(source.hasLifecycle(), "$prefix.lifecycle", violations)
        requirePresence(source.hasTunnelState(), "$prefix.tunnel_state", violations)
        requirePresence(source.hasReason(), "$prefix.reason", violations)
        validateText(source.sessionId, "$prefix.session_id", MAX_SESSION_ID_LENGTH, required = true, violations)
        positive(source.sequence, "$prefix.sequence", violations)
        positive(source.clientUnixMs, "$prefix.client_unix_ms", violations)
        validateLifecycle(source.lifecycle, "$prefix.lifecycle", violations)
        validateTunnelState(source.tunnelState, "$prefix.tunnel_state", violations)
        validateText(source.reason, "$prefix.reason", MAX_REASON_LENGTH, required = true, violations)
        throwIfInvalid("typed UI session-end request is invalid", violations)
        return UiSessionEndRequest(
            clientTimeMS = source.clientUnixMs,
            sessionID = source.sessionId,
            lastSequence = source.sequence,
            lifecycle = lifecycle(source.lifecycle),
            tunnelStatus = tunnelState(source.tunnelState),
            reason = source.reason,
        )
    }

    fun receipt(
        source: UiTelemetryReceipt,
        operation: String,
        acceptedUnixMs: Long,
    ): UiTelemetryReceiptProto {
        if (acceptedUnixMs <= 0L) {
            throw AndroidControlV1ProviderDataException(
                "$operation.receipt.accepted_unix_ms",
                "platform telemetry receipt time must be positive",
            )
        }
        if (!validText(source.sessionID, MAX_SESSION_ID_LENGTH, required = true) || source.sequence <= 0L) {
            throw AndroidControlV1ProviderDataException(
                "$operation.receipt",
                "platform telemetry receipt identity is invalid",
            )
        }
        val disposition = when (source.disposition) {
            UiTelemetryDisposition.Accepted -> UiTelemetryDispositionProto.UI_TELEMETRY_DISPOSITION_ACCEPTED
            UiTelemetryDisposition.Coalesced -> UiTelemetryDispositionProto.UI_TELEMETRY_DISPOSITION_COALESCED
            UiTelemetryDisposition.Persisted -> UiTelemetryDispositionProto.UI_TELEMETRY_DISPOSITION_PERSISTED
            UiTelemetryDisposition.Ended -> UiTelemetryDispositionProto.UI_TELEMETRY_DISPOSITION_ENDED
            UiTelemetryDisposition.AlreadyEnded -> UiTelemetryDispositionProto.UI_TELEMETRY_DISPOSITION_ALREADY_ENDED
            else -> throw rejected(source, operation)
        }
        return UiTelemetryReceiptProto.newBuilder()
            .setSessionId(source.sessionID)
            .setAcceptedSequence(source.sequence)
            .setDisposition(disposition)
            .setAcceptedUnixMs(acceptedUnixMs)
            .apply {
                if (source.persisted) setDurableSequence(source.sequence)
                if (
                    source.disposition == UiTelemetryDisposition.Ended ||
                    source.disposition == UiTelemetryDisposition.AlreadyEnded
                ) {
                    setEndedSequence(source.sequence)
                }
            }
            .build()
    }

    private fun rejected(source: UiTelemetryReceipt, operation: String): AndroidControlV1OperationException {
        val message = source.message.sanitized("UI telemetry request was rejected")
        val field = when (source.disposition) {
            UiTelemetryDisposition.RejectedStaleSequence -> "$operation.sequence"
            UiTelemetryDisposition.RejectedEnded,
            UiTelemetryDisposition.RejectedStaleSession,
            -> "$operation.session_id"
            else -> operation
        }
        val (code, retryable) = when (source.disposition) {
            UiTelemetryDisposition.RejectedInvalid -> ErrorCode.ERROR_CODE_INVALID_ARGUMENT to false
            UiTelemetryDisposition.RejectedStaleSequence,
            UiTelemetryDisposition.RejectedStaleSession,
            -> ErrorCode.ERROR_CODE_CONFLICT to false
            UiTelemetryDisposition.RejectedEnded -> ErrorCode.ERROR_CODE_FAILED_PRECONDITION to false
            UiTelemetryDisposition.RejectedCapacity,
            UiTelemetryDisposition.RejectedClosed,
            -> ErrorCode.ERROR_CODE_UNAVAILABLE to true
            UiTelemetryDisposition.Failed -> ErrorCode.ERROR_CODE_PERSISTENCE_FAILED to true
            else -> ErrorCode.ERROR_CODE_INTERNAL to false
        }
        return AndroidControlV1OperationException(
            code = code,
            origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message = message,
            retryable = retryable,
            violations = listOf(violation(field, message)),
        )
    }

    private fun requirePresence(present: Boolean, field: String, violations: MutableList<FieldViolation>) {
        if (!present) violations += violation(field, "field presence is required")
    }

    private fun positive(value: Long, field: String, violations: MutableList<FieldViolation>) {
        if (value <= 0L) violations += violation(field, "a positive signed 64-bit value is required")
    }

    private fun nonNegative(value: Long, field: String, violations: MutableList<FieldViolation>) {
        if (value < 0L) violations += violation(field, "a non-negative signed 64-bit value is required")
    }

    private fun bounded(
        value: Long,
        minimum: Long,
        maximum: Long,
        field: String,
        violations: MutableList<FieldViolation>,
    ) {
        if (value < minimum || value > maximum) {
            violations += violation(field, "value must be within $minimum..$maximum")
        }
    }

    private fun validateText(
        value: String,
        field: String,
        maximum: Int,
        required: Boolean,
        violations: MutableList<FieldViolation>,
    ) {
        if (!validText(value, maximum, required)) {
            violations += violation(
                field,
                "value must be ${if (required) "non-empty, " else ""}trimmed, control-free, and at most $maximum characters",
            )
        }
    }

    private fun validText(value: String, maximum: Int, required: Boolean): Boolean =
        (!required || value.isNotEmpty()) &&
            value == value.trim() &&
            value.length <= maximum &&
            value.none { it.code < 0x20 || it.code == 0x7f }

    private fun validateLifecycle(
        value: UiLifecycleState,
        field: String,
        violations: MutableList<FieldViolation>,
    ) {
        if (value !in SUPPORTED_LIFECYCLES) violations += violation(field, "unsupported lifecycle state")
    }

    private fun validateTunnelState(
        value: TunnelLifecycleState,
        field: String,
        violations: MutableList<FieldViolation>,
    ) {
        if (value !in SUPPORTED_TUNNEL_STATES) violations += violation(field, "unsupported tunnel state")
    }

    private fun throwIfInvalid(message: String, violations: List<FieldViolation>) {
        if (violations.isNotEmpty()) {
            throw AndroidControlV1OperationException(
                code = ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
                origin = ErrorOrigin.ERROR_ORIGIN_TRANSPORT,
                message = message,
                violations = violations,
            )
        }
    }

    private fun lifecycle(value: UiLifecycleState): String = when (value) {
        UiLifecycleState.UI_LIFECYCLE_STATE_RESUMED -> "resumed"
        UiLifecycleState.UI_LIFECYCLE_STATE_INACTIVE -> "inactive"
        UiLifecycleState.UI_LIFECYCLE_STATE_PAUSED -> "paused"
        UiLifecycleState.UI_LIFECYCLE_STATE_DETACHED -> "detached"
        UiLifecycleState.UI_LIFECYCLE_STATE_HIDDEN -> "hidden"
        else -> error("validated lifecycle became unsupported")
    }

    private fun tunnelState(value: TunnelLifecycleState): String = when (value) {
        TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED -> "stopped"
        TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION ->
            "awaiting_authorization"
        TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STARTING -> "starting"
        TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING -> "running"
        TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPING -> "stopping"
        TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_FAILED -> "failed"
        else -> error("validated tunnel state became unsupported")
    }

    private fun pointerKind(value: UiPointerEventKind): String = when (value) {
        UiPointerEventKind.UI_POINTER_EVENT_KIND_DOWN -> "down"
        UiPointerEventKind.UI_POINTER_EVENT_KIND_UP -> "up"
        UiPointerEventKind.UI_POINTER_EVENT_KIND_CANCEL -> "cancel"
        UiPointerEventKind.UI_POINTER_EVENT_KIND_UNSPECIFIED -> ""
        else -> error("validated pointer kind became unsupported")
    }

    private fun violation(field: String, description: String): FieldViolation =
        FieldViolation.newBuilder().setField(field).setDescription(description).build()

    private fun String.sanitized(fallback: String): String =
        replace(Regex("[\\r\\n\\t\\u0000-\\u001f\\u007f]+"), " ")
            .trim()
            .take(MAX_ERROR_LENGTH)
            .ifBlank { fallback }

    private const val MAX_SESSION_ID_LENGTH = 128
    private const val MAX_PHASE_LENGTH = 128
    private const val MAX_REASON_LENGTH = 256
    private const val MAX_ERROR_LENGTH = 512
    private const val MAX_TAB_INDEX = 31
    private const val MAX_DURATION_MS = 24L * 60 * 60 * 1_000
    private val SUPPORTED_LIFECYCLES = setOf(
        UiLifecycleState.UI_LIFECYCLE_STATE_RESUMED,
        UiLifecycleState.UI_LIFECYCLE_STATE_INACTIVE,
        UiLifecycleState.UI_LIFECYCLE_STATE_PAUSED,
        UiLifecycleState.UI_LIFECYCLE_STATE_DETACHED,
        UiLifecycleState.UI_LIFECYCLE_STATE_HIDDEN,
    )
    private val SUPPORTED_TUNNEL_STATES = setOf(
        TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED,
        TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION,
        TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STARTING,
        TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING,
        TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPING,
        TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_FAILED,
    )
    private val SUPPORTED_POINTER_KINDS = setOf(
        UiPointerEventKind.UI_POINTER_EVENT_KIND_DOWN,
        UiPointerEventKind.UI_POINTER_EVENT_KIND_UP,
        UiPointerEventKind.UI_POINTER_EVENT_KIND_CANCEL,
    )
}

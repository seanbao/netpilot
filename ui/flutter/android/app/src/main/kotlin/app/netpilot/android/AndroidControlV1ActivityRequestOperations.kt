package app.netpilot.android

import app.netpilot.contract.v1.ActivityRequestCancelled
import app.netpilot.contract.v1.ActivityRequestExpired
import app.netpilot.contract.v1.ActivityRequestReceipt as ContractActivityRequestReceipt
import app.netpilot.contract.v1.ActivityRequestRef as ContractActivityRequestRef
import app.netpilot.contract.v1.ActivityRequestState as ContractActivityRequestState
import app.netpilot.contract.v1.ActivityResumeFence as ContractActivityResumeFence
import app.netpilot.contract.v1.DiagnosticsExportChunk
import app.netpilot.contract.v1.DiagnosticsExportCompleted
import app.netpilot.contract.v1.DiagnosticsExportManifest
import app.netpilot.contract.v1.DiagnosticsExportProgress
import app.netpilot.contract.v1.EnsureNotificationPermissionRequest
import app.netpilot.contract.v1.EnsureNotificationPermissionResponse
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.FieldViolation
import app.netpilot.contract.v1.ExportDiagnosticsRequest
import app.netpilot.contract.v1.ExportDiagnosticsResponse
import app.netpilot.contract.v1.NotificationPermissionStatusResponse
import app.netpilot.contract.v1.OpenSettingsRequest
import app.netpilot.contract.v1.OpenSettingsResponse
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.PickProfileFileRequest
import app.netpilot.contract.v1.PickProfileFileResponse
import app.netpilot.contract.v1.PickedProfileFile
import app.netpilot.contract.v1.SettingsActivityCompleted
import app.netpilot.contract.v1.SettingsActivityStatus
import app.netpilot.contract.v1.SettingsDestination
import app.netpilot.contract.v1.StructuredError

/** Generated-proto boundary for the four Activity-owned control.v1 operations. */
internal interface AndroidControlV1ActivityRequestOperations {
    fun ensureNotificationPermission(
        request: EnsureNotificationPermissionRequest,
    ): EnsureNotificationPermissionResponse

    fun openPlatformSettings(request: OpenSettingsRequest): OpenSettingsResponse

    fun exportDiagnostics(request: ExportDiagnosticsRequest): ExportDiagnosticsResponse

    fun pickProfileFile(request: PickProfileFileRequest): PickProfileFileResponse
}

/** Narrow broker port keeps generated protobuf outside the process-owned core. */
internal interface AndroidControlV1ActivityRequestBrokerPort {
    fun begin(intent: AndroidActivityRequestIntent): AndroidActivityRequestBeginResult

    fun beginDiagnosticsExport(
        intent: AndroidActivityRequestIntent,
        firstChunk: AndroidActivityDiagnosticsExportChunk,
    ): AndroidActivityRequestBeginResult

    fun appendDiagnosticsExportChunk(
        ref: AndroidActivityRequestRef,
        chunk: AndroidActivityDiagnosticsExportChunk,
    ): AndroidActivityRequestQueryResult

    fun query(ref: AndroidActivityRequestRef): AndroidActivityRequestQueryResult
}

internal class AndroidProcessActivityRequestBrokerPort(
    private val broker: AndroidActivityRequestBroker,
) : AndroidControlV1ActivityRequestBrokerPort {
    override fun begin(intent: AndroidActivityRequestIntent): AndroidActivityRequestBeginResult =
        broker.begin(intent)

    override fun beginDiagnosticsExport(
        intent: AndroidActivityRequestIntent,
        firstChunk: AndroidActivityDiagnosticsExportChunk,
    ): AndroidActivityRequestBeginResult = broker.beginDiagnosticsExport(intent, firstChunk)

    override fun appendDiagnosticsExportChunk(
        ref: AndroidActivityRequestRef,
        chunk: AndroidActivityDiagnosticsExportChunk,
    ): AndroidActivityRequestQueryResult = broker.appendDiagnosticsExportChunk(ref, chunk)

    override fun query(ref: AndroidActivityRequestRef): AndroidActivityRequestQueryResult =
        broker.query(ref)
}

/** Strict generated-proto mapper; framework launch and callbacks remain outside this slice. */
internal class AndroidTypedControlV1ActivityRequestOperations(
    private val broker: AndroidControlV1ActivityRequestBrokerPort,
) : AndroidControlV1ActivityRequestOperations {
    constructor(broker: AndroidActivityRequestBroker) : this(
        AndroidProcessActivityRequestBrokerPort(broker),
    )

    override fun ensureNotificationPermission(
        request: EnsureNotificationPermissionRequest,
    ): EnsureNotificationPermissionResponse = when (request.actionCase) {
        EnsureNotificationPermissionRequest.ActionCase.BEGIN -> {
            val prefix = "ensure_notification_permission.begin"
            val begin = request.begin
            if (!begin.hasRef()) invalid("$prefix.ref", "is required")
            val payload = AndroidActivityRequestPayload.EnsureNotificationPermission
            val intent = begin.ref.toIntent(payload, prefix)
            broker.begin(intent).permissionResponse("ensure_notification_permission", intent.ref)
        }
        EnsureNotificationPermissionRequest.ActionCase.QUERY -> {
            val prefix = "ensure_notification_permission.query"
            val query = request.query
            if (!query.hasRef()) invalid("$prefix.ref", "is required")
            val ref = query.ref.toDomainRef(
                expectedOperation = AndroidActivityRequestOperation.EnsureNotificationPermission,
                prefix = "$prefix.ref",
            )
            broker.query(ref).permissionResponse("ensure_notification_permission", ref)
        }
        EnsureNotificationPermissionRequest.ActionCase.ACTION_NOT_SET,
        null,
        -> invalid("ensure_notification_permission.action", "begin or query is required")
    }

    override fun openPlatformSettings(request: OpenSettingsRequest): OpenSettingsResponse =
        when (request.actionCase) {
            OpenSettingsRequest.ActionCase.BEGIN -> {
                val prefix = "open_app_settings.begin"
                val begin = request.begin
                if (!begin.hasRef()) invalid("$prefix.ref", "is required")
                if (!begin.hasDestination()) invalid("$prefix.destination", "is required")
                val destination = begin.destination.toDomain("$prefix.destination")
                val payload = AndroidActivityRequestPayload.OpenPlatformSettings(destination)
                val intent = begin.ref.toIntent(payload, prefix)
                broker.begin(intent).settingsResponse("open_app_settings", intent.ref)
            }
            OpenSettingsRequest.ActionCase.QUERY -> {
                val prefix = "open_app_settings.query"
                val query = request.query
                if (!query.hasRef()) invalid("$prefix.ref", "is required")
                val ref = query.ref.toDomainRef(
                    expectedOperation = AndroidActivityRequestOperation.OpenPlatformSettings,
                    prefix = "$prefix.ref",
                )
                broker.query(ref).settingsResponse("open_app_settings", ref)
            }
            OpenSettingsRequest.ActionCase.ACTION_NOT_SET,
            null,
            -> invalid("open_app_settings.action", "begin or query is required")
        }

    override fun exportDiagnostics(request: ExportDiagnosticsRequest): ExportDiagnosticsResponse =
        when (request.actionCase) {
            ExportDiagnosticsRequest.ActionCase.BEGIN -> {
                val prefix = "export_diagnostics.begin"
                val begin = request.begin
                if (!begin.hasRef()) invalid("$prefix.ref", "is required")
                if (!begin.hasManifest()) invalid("$prefix.manifest", "is required")
                if (!begin.hasFirstChunk()) invalid("$prefix.first_chunk", "is required")
                val manifest = begin.manifest.toDomain("$prefix.manifest")
                val payload = AndroidActivityRequestPayload.ExportDiagnostics(manifest)
                val intent = begin.ref.toIntent(payload, prefix)
                val firstChunk = begin.firstChunk.toDomain("$prefix.first_chunk")
                if (firstChunk.index != 0) {
                    firstChunk.clearSensitiveBytes()
                    invalid("$prefix.first_chunk.index", "must be zero")
                }
                broker.beginDiagnosticsExport(intent, firstChunk)
                    .diagnosticsExportResponse("export_diagnostics", intent.ref)
            }
            ExportDiagnosticsRequest.ActionCase.APPEND_CHUNK -> {
                val prefix = "export_diagnostics.append_chunk"
                val append = request.appendChunk
                if (!append.hasRef()) invalid("$prefix.ref", "is required")
                if (!append.hasChunk()) invalid("$prefix.chunk", "is required")
                val ref = append.ref.toDomainRef(
                    expectedOperation = AndroidActivityRequestOperation.ExportDiagnostics,
                    prefix = "$prefix.ref",
                )
                val chunk = append.chunk.toDomain("$prefix.chunk")
                broker.appendDiagnosticsExportChunk(ref, chunk)
                    .diagnosticsExportResponse("export_diagnostics", ref)
            }
            ExportDiagnosticsRequest.ActionCase.QUERY -> {
                val prefix = "export_diagnostics.query"
                val query = request.query
                if (!query.hasRef()) invalid("$prefix.ref", "is required")
                val ref = query.ref.toDomainRef(
                    expectedOperation = AndroidActivityRequestOperation.ExportDiagnostics,
                    prefix = "$prefix.ref",
                )
                broker.query(ref).diagnosticsExportResponse("export_diagnostics", ref)
            }
            ExportDiagnosticsRequest.ActionCase.ACTION_NOT_SET,
            null,
            -> invalid(
                "export_diagnostics.action",
                "begin, append_chunk, or query is required",
            )
        }

    override fun pickProfileFile(request: PickProfileFileRequest): PickProfileFileResponse =
        when (request.actionCase) {
            PickProfileFileRequest.ActionCase.BEGIN -> {
                val prefix = "pick_profile_file.begin"
                val begin = request.begin
                if (!begin.hasRef()) invalid("$prefix.ref", "is required")
                val payload = AndroidActivityRequestPayload.PickProfileFile
                val intent = begin.ref.toIntent(payload, prefix)
                broker.begin(intent).profileFileResponse("pick_profile_file", intent.ref)
            }
            PickProfileFileRequest.ActionCase.QUERY -> {
                val prefix = "pick_profile_file.query"
                val query = request.query
                if (!query.hasRef()) invalid("$prefix.ref", "is required")
                val ref = query.ref.toDomainRef(
                    expectedOperation = AndroidActivityRequestOperation.PickProfileFile,
                    prefix = "$prefix.ref",
                )
                broker.query(ref).profileFileResponse("pick_profile_file", ref)
            }
            PickProfileFileRequest.ActionCase.ACTION_NOT_SET,
            null,
            -> invalid("pick_profile_file.action", "begin or query is required")
        }

    private fun DiagnosticsExportManifest.toDomain(
        prefix: String,
    ): AndroidActivityDiagnosticsExportManifest {
        if (!hasFileName()) invalid("$prefix.file_name", "is required")
        if (!hasMediaType()) invalid("$prefix.media_type", "is required")
        if (!hasContentSizeBytes()) invalid("$prefix.content_size_bytes", "is required")
        if (!hasContentSha256()) invalid("$prefix.content_sha256", "is required")
        if (!hasChunkCount()) invalid("$prefix.chunk_count", "is required")
        return try {
            AndroidActivityDiagnosticsExportManifest(
                fileName = fileName,
                mediaType = mediaType,
                contentSizeBytes = contentSizeBytes,
                contentSha256 = contentSha256,
                chunkCount = chunkCount,
            )
        } catch (error: IllegalArgumentException) {
            invalid(prefix, error.message ?: "is invalid")
        }
    }

    private fun DiagnosticsExportChunk.toDomain(
        prefix: String,
    ): AndroidActivityDiagnosticsExportChunk {
        if (!hasIndex()) invalid("$prefix.index", "is required")
        if (!hasData()) invalid("$prefix.data", "is required")
        if (!hasDataSha256()) invalid("$prefix.data_sha256", "is required")
        val bytes = data.toByteArray()
        return try {
            AndroidActivityDiagnosticsExportChunk(
                index = index,
                data = bytes,
                dataSha256 = dataSha256,
            )
        } catch (error: IllegalArgumentException) {
            invalid(prefix, error.message ?: "is invalid")
        } finally {
            bytes.fill(0)
        }
    }

    private fun ContractActivityRequestRef.toIntent(
        payload: AndroidActivityRequestPayload,
        prefix: String,
    ): AndroidActivityRequestIntent {
        val ref = toDomainRef(payload.operation, "$prefix.ref")
        val expectedFingerprint = AndroidActivityRequestPayloadCanonicalizer.fingerprint(payload)
        if (ref.payloadFingerprint != expectedFingerprint) {
            invalid(
                "$prefix.ref.payload_fingerprint",
                "does not match the immutable typed request payload",
            )
        }
        return try {
            AndroidActivityRequestIntent(ref, payload)
        } catch (error: IllegalArgumentException) {
            invalid("$prefix.ref", error.message ?: "is invalid")
        }
    }

    private fun ContractActivityRequestRef.toDomainRef(
        expectedOperation: AndroidActivityRequestOperation,
        prefix: String,
    ): AndroidActivityRequestRef {
        if (!hasLogicalId()) invalid("$prefix.logical_id", "is required")
        if (!hasOperation()) invalid("$prefix.operation", "is required")
        if (!hasPayloadFingerprint()) invalid("$prefix.payload_fingerprint", "is required")
        if (!hasCreatedUnixMs()) invalid("$prefix.created_unix_ms", "is required")
        if (!hasExpiresUnixMs()) invalid("$prefix.expires_unix_ms", "is required")
        val expectedProtoOperation = expectedOperation.toContract()
        if (operationValue != expectedProtoOperation.number) {
            invalid(
                "$prefix.operation",
                "must be ${expectedProtoOperation.name}",
            )
        }
        val ttlMs = expiresUnixMs - createdUnixMs
        val maxTtlMs = when (expectedOperation) {
            AndroidActivityRequestOperation.EnsureNotificationPermission,
            AndroidActivityRequestOperation.OpenPlatformSettings,
            -> MAX_INTERACTIVE_TTL_MS
            AndroidActivityRequestOperation.ExportDiagnostics ->
                AndroidActivityRequestLimits.DIAGNOSTICS_EXPORT_TTL_MS
            AndroidActivityRequestOperation.PickProfileFile ->
                MAX_PROFILE_FILE_TTL_MS
        }
        if (createdUnixMs <= 0) invalid("$prefix.created_unix_ms", "must be positive")
        if (ttlMs <= 0) invalid("$prefix.expires_unix_ms", "must follow created_unix_ms")
        if (ttlMs > maxTtlMs) {
            invalid("$prefix.expires_unix_ms", "request TTL must not exceed $maxTtlMs ms")
        }
        return try {
            AndroidActivityRequestRef(
                logicalID = logicalId,
                operation = expectedOperation,
                payloadFingerprint = payloadFingerprint,
                createdUnixMs = createdUnixMs,
                expiresUnixMs = expiresUnixMs,
            )
        } catch (error: IllegalArgumentException) {
            invalid("$prefix.logical_id", error.message ?: "is invalid")
        }
    }

    private fun AndroidActivityRequestBeginResult.permissionResponse(
        operation: String,
        expectedRef: AndroidActivityRequestRef,
    ): EnsureNotificationPermissionResponse = when (this) {
        is AndroidActivityRequestBeginResult.Accepted ->
            receipt.requireExpectedRef(expectedRef).toPermissionResponse()
        is AndroidActivityRequestBeginResult.Busy -> busy(operation, owner)
        is AndroidActivityRequestBeginResult.Conflict -> conflict(operation, existing)
        is AndroidActivityRequestBeginResult.Rejected -> rejected(operation, failure)
    }

    private fun AndroidActivityRequestQueryResult.permissionResponse(
        operation: String,
        expectedRef: AndroidActivityRequestRef,
    ): EnsureNotificationPermissionResponse = when (this) {
        is AndroidActivityRequestQueryResult.Found ->
            receipt.requireExpectedRef(expectedRef).toPermissionResponse()
        AndroidActivityRequestQueryResult.NotFound -> notFound(operation)
        is AndroidActivityRequestQueryResult.Conflict -> conflict(operation, existing)
    }

    private fun AndroidActivityRequestBeginResult.settingsResponse(
        operation: String,
        expectedRef: AndroidActivityRequestRef,
    ): OpenSettingsResponse = when (this) {
        is AndroidActivityRequestBeginResult.Accepted ->
            receipt.requireExpectedRef(expectedRef).toSettingsResponse()
        is AndroidActivityRequestBeginResult.Busy -> busy(operation, owner)
        is AndroidActivityRequestBeginResult.Conflict -> conflict(operation, existing)
        is AndroidActivityRequestBeginResult.Rejected -> rejected(operation, failure)
    }

    private fun AndroidActivityRequestQueryResult.settingsResponse(
        operation: String,
        expectedRef: AndroidActivityRequestRef,
    ): OpenSettingsResponse = when (this) {
        is AndroidActivityRequestQueryResult.Found ->
            receipt.requireExpectedRef(expectedRef).toSettingsResponse()
        AndroidActivityRequestQueryResult.NotFound -> notFound(operation)
        is AndroidActivityRequestQueryResult.Conflict -> conflict(operation, existing)
    }

    private fun AndroidActivityRequestBeginResult.diagnosticsExportResponse(
        operation: String,
        expectedRef: AndroidActivityRequestRef,
    ): ExportDiagnosticsResponse = when (this) {
        is AndroidActivityRequestBeginResult.Accepted ->
            receipt.requireExpectedRef(expectedRef).toDiagnosticsExportResponse()
        is AndroidActivityRequestBeginResult.Busy -> busy(operation, owner)
        is AndroidActivityRequestBeginResult.Conflict -> conflict(operation, existing)
        is AndroidActivityRequestBeginResult.Rejected -> rejected(operation, failure)
    }

    private fun AndroidActivityRequestQueryResult.diagnosticsExportResponse(
        operation: String,
        expectedRef: AndroidActivityRequestRef,
    ): ExportDiagnosticsResponse = when (this) {
        is AndroidActivityRequestQueryResult.Found ->
            receipt.requireExpectedRef(expectedRef).toDiagnosticsExportResponse()
        AndroidActivityRequestQueryResult.NotFound -> notFound(operation)
        is AndroidActivityRequestQueryResult.Conflict -> conflict(operation, existing)
    }

    private fun AndroidActivityRequestBeginResult.profileFileResponse(
        operation: String,
        expectedRef: AndroidActivityRequestRef,
    ): PickProfileFileResponse = when (this) {
        is AndroidActivityRequestBeginResult.Accepted ->
            receipt.requireExpectedRef(expectedRef).toProfileFileResponse()
        is AndroidActivityRequestBeginResult.Busy -> busy(operation, owner)
        is AndroidActivityRequestBeginResult.Conflict -> conflict(operation, existing)
        is AndroidActivityRequestBeginResult.Rejected -> rejected(operation, failure)
    }

    private fun AndroidActivityRequestQueryResult.profileFileResponse(
        operation: String,
        expectedRef: AndroidActivityRequestRef,
    ): PickProfileFileResponse = when (this) {
        is AndroidActivityRequestQueryResult.Found ->
            receipt.requireExpectedRef(expectedRef).toProfileFileResponse()
        AndroidActivityRequestQueryResult.NotFound -> notFound(operation)
        is AndroidActivityRequestQueryResult.Conflict -> conflict(operation, existing)
    }

    private fun AndroidActivityRequestReceipt.toPermissionResponse(): EnsureNotificationPermissionResponse {
        requireReceiptOperation(AndroidActivityRequestOperation.EnsureNotificationPermission)
        val builder = EnsureNotificationPermissionResponse.newBuilder()
            .setReceipt(toContract())
        when (state) {
            AndroidActivityRequestState.Pending,
            AndroidActivityRequestState.Failed,
            -> requireProvider(
                terminalOutcome == null,
                "ensure_notification_permission.receipt",
                "pending or failed receipt contains an outcome",
            )
            AndroidActivityRequestState.Completed -> {
                val outcome = terminalOutcome as? AndroidActivityRequestTerminalOutcome.NotificationPermission
                    ?: provider("ensure_notification_permission.completed", "completion outcome is invalid")
                builder.completed = NotificationPermissionStatusResponse.newBuilder()
                    .setGranted(outcome.status.granted)
                    .setRequired(outcome.status.required)
                    .setRequested(outcome.status.requested)
                    .setPermanentlyDenied(outcome.status.permanentlyDenied)
                    .build()
            }
            AndroidActivityRequestState.Cancelled -> {
                val outcome = terminalOutcome as? AndroidActivityRequestTerminalOutcome.Cancelled
                    ?: provider("ensure_notification_permission.cancelled", "cancellation outcome is invalid")
                builder.cancelled = ActivityRequestCancelled.newBuilder().setReason(outcome.reason).build()
            }
            AndroidActivityRequestState.Expired -> {
                val outcome = terminalOutcome as? AndroidActivityRequestTerminalOutcome.Expired
                    ?: provider("ensure_notification_permission.expired", "expiration outcome is invalid")
                builder.expired = ActivityRequestExpired.newBuilder()
                    .setExpiredUnixMs(outcome.expiredUnixMs)
                    .build()
            }
        }
        return builder.build()
    }

    private fun AndroidActivityRequestReceipt.toSettingsResponse(): OpenSettingsResponse {
        requireReceiptOperation(AndroidActivityRequestOperation.OpenPlatformSettings)
        val activity = settingsActivity
            ?: provider("open_app_settings.activity", "broker receipt omitted Activity launch status")
        requireProvider(
            activity.requested &&
                activity.launchFence.activityGeneration > 0 &&
                activity.launchFence.resumeSequence > 0,
            "open_app_settings.activity.launch_fence",
            "Activity launch fence must be complete and positive",
        )
        requireProvider(
            activity.launchedDestination == null ||
                allowedSettingsFallback(
                    activity.requestedDestination,
                    activity.launchedDestination,
                ),
            "open_app_settings.activity.launched_destination",
            "launched destination is not a valid fallback",
        )
        val builder = OpenSettingsResponse.newBuilder()
            .setReceipt(toContract())
            .setActivity(activity.toContract())
        when (state) {
            AndroidActivityRequestState.Pending -> requireProvider(
                terminalOutcome == null && activity.launched && activity.resumedFence == null,
                "open_app_settings.activity",
                "pending settings receipt must prove one launched request without a return resume",
            )
            AndroidActivityRequestState.Failed -> requireProvider(
                terminalOutcome == null && activity.resumedFence == null,
                "open_app_settings.receipt",
                "failed settings receipt contains completion evidence",
            )
            AndroidActivityRequestState.Completed -> {
                val outcome = terminalOutcome as? AndroidActivityRequestTerminalOutcome.PlatformSettings
                    ?: provider("open_app_settings.completed", "completion outcome is invalid")
                requireProvider(
                    settingsActivity == outcome.activity && outcome.activity.resumedFence != null,
                    "open_app_settings.activity",
                    "completed settings receipt lacks its exact resume fence",
                )
                builder.completed = SettingsActivityCompleted.getDefaultInstance()
            }
            AndroidActivityRequestState.Cancelled -> {
                val outcome = terminalOutcome as? AndroidActivityRequestTerminalOutcome.Cancelled
                    ?: provider("open_app_settings.cancelled", "cancellation outcome is invalid")
                builder.cancelled = ActivityRequestCancelled.newBuilder().setReason(outcome.reason).build()
            }
            AndroidActivityRequestState.Expired -> {
                val outcome = terminalOutcome as? AndroidActivityRequestTerminalOutcome.Expired
                    ?: provider("open_app_settings.expired", "expiration outcome is invalid")
                builder.expired = ActivityRequestExpired.newBuilder()
                    .setExpiredUnixMs(outcome.expiredUnixMs)
                    .build()
            }
        }
        return builder.build()
    }

    private fun AndroidActivityRequestReceipt.toDiagnosticsExportResponse(): ExportDiagnosticsResponse {
        requireReceiptOperation(AndroidActivityRequestOperation.ExportDiagnostics)
        val progress = diagnosticsExportProgress
            ?: provider("export_diagnostics.progress", "broker receipt omitted upload progress")
        val builder = ExportDiagnosticsResponse.newBuilder()
            .setReceipt(toContract())
            .setProgress(progress.toContract())
        when (state) {
            AndroidActivityRequestState.Pending,
            AndroidActivityRequestState.Failed,
            -> requireProvider(
                terminalOutcome == null,
                "export_diagnostics.receipt",
                "pending or failed export receipt contains an outcome",
            )
            AndroidActivityRequestState.Completed -> {
                val outcome = terminalOutcome as? AndroidActivityRequestTerminalOutcome.DiagnosticsExport
                    ?: provider("export_diagnostics.completed", "completion outcome is invalid")
                val result = outcome.result
                requireProvider(
                    progress.ready &&
                        AndroidDiagnosticsExportDocumentNamePolicy.accepts(
                            result.fileName,
                        ) &&
                        result.bytesWritten == progress.manifest.contentSizeBytes &&
                        result.contentSha256 == progress.manifest.contentSha256,
                    "export_diagnostics.completed",
                    "completion evidence is unsafe or differs from verified content",
                )
                builder.completed = DiagnosticsExportCompleted.newBuilder()
                    .setFileName(result.fileName)
                    .setDestinationUri(result.destinationURI)
                    .setBytesWritten(result.bytesWritten)
                    .setContentSha256(result.contentSha256)
                    .build()
            }
            AndroidActivityRequestState.Cancelled -> {
                val outcome = terminalOutcome as? AndroidActivityRequestTerminalOutcome.Cancelled
                    ?: provider("export_diagnostics.cancelled", "cancellation outcome is invalid")
                builder.cancelled = ActivityRequestCancelled.newBuilder().setReason(outcome.reason).build()
            }
            AndroidActivityRequestState.Expired -> {
                val outcome = terminalOutcome as? AndroidActivityRequestTerminalOutcome.Expired
                    ?: provider("export_diagnostics.expired", "expiration outcome is invalid")
                builder.expired = ActivityRequestExpired.newBuilder()
                    .setExpiredUnixMs(outcome.expiredUnixMs)
                    .build()
            }
        }
        return builder.build()
    }

    private fun AndroidActivityRequestReceipt.toProfileFileResponse(): PickProfileFileResponse {
        requireReceiptOperation(AndroidActivityRequestOperation.PickProfileFile)
        val builder = PickProfileFileResponse.newBuilder().setReceipt(toContract())
        when (state) {
            AndroidActivityRequestState.Pending,
            AndroidActivityRequestState.Failed,
            -> requireProvider(
                terminalOutcome == null,
                "pick_profile_file.receipt",
                "pending or failed profile picker receipt contains an outcome",
            )
            AndroidActivityRequestState.Completed -> {
                val outcome = terminalOutcome as? AndroidActivityRequestTerminalOutcome.ProfileFile
                    ?: provider("pick_profile_file.completed", "completion outcome is invalid")
                val result = outcome.result
                builder.completed = PickedProfileFile.newBuilder()
                    .setSourceName(result.sourceName)
                    .setContentLease(result.contentLease)
                    .build()
            }
            AndroidActivityRequestState.Cancelled -> {
                val outcome = terminalOutcome as? AndroidActivityRequestTerminalOutcome.Cancelled
                    ?: provider("pick_profile_file.cancelled", "cancellation outcome is invalid")
                builder.cancelled = ActivityRequestCancelled.newBuilder().setReason(outcome.reason).build()
            }
            AndroidActivityRequestState.Expired -> {
                val outcome = terminalOutcome as? AndroidActivityRequestTerminalOutcome.Expired
                    ?: provider("pick_profile_file.expired", "expiration outcome is invalid")
                builder.expired = ActivityRequestExpired.newBuilder()
                    .setExpiredUnixMs(outcome.expiredUnixMs)
                    .build()
            }
        }
        return builder.build()
    }

    private fun AndroidDiagnosticsExportProgress.toContract(): DiagnosticsExportProgress =
        DiagnosticsExportProgress.newBuilder()
            .setManifest(manifest.toContract())
            .setChunksReceived(chunksReceived)
            .setBytesReceived(bytesReceived)
            .build()

    private fun AndroidActivityDiagnosticsExportManifest.toContract(): DiagnosticsExportManifest =
        DiagnosticsExportManifest.newBuilder()
            .setFileName(fileName)
            .setMediaType(mediaType)
            .setContentSizeBytes(contentSizeBytes)
            .setContentSha256(contentSha256)
            .setChunkCount(chunkCount)
            .build()

    private fun allowedSettingsFallback(
        requested: AndroidActivityBrokerSettingsDestination,
        launched: AndroidActivityBrokerSettingsDestination,
    ): Boolean = when (requested) {
        AndroidActivityBrokerSettingsDestination.ApplicationDetails -> launched in setOf(
            AndroidActivityBrokerSettingsDestination.ApplicationDetails,
            AndroidActivityBrokerSettingsDestination.General,
        )
        AndroidActivityBrokerSettingsDestination.General ->
            launched == AndroidActivityBrokerSettingsDestination.General
        AndroidActivityBrokerSettingsDestination.BatteryOptimization -> launched in setOf(
            AndroidActivityBrokerSettingsDestination.BatteryOptimization,
            AndroidActivityBrokerSettingsDestination.ApplicationDetails,
            AndroidActivityBrokerSettingsDestination.General,
        )
    }

    private fun AndroidActivityRequestReceipt.toContract(): ContractActivityRequestReceipt {
        val builder = ContractActivityRequestReceipt.newBuilder()
            .setRef(ref.toContract())
            .setState(state.toContract())
            .setReplayed(replayed)
            .setUpdatedUnixMs(updatedUnixMs)
        terminalUnixMs?.let(builder::setTerminalUnixMs)
        terminalFailure?.let { failure -> builder.terminalError = failure.toStructuredError() }
        return builder.build()
    }

    private fun AndroidActivityRequestRef.toContract(): ContractActivityRequestRef =
        ContractActivityRequestRef.newBuilder()
            .setLogicalId(logicalID)
            .setOperation(operation.toContract())
            .setPayloadFingerprint(payloadFingerprint)
            .setCreatedUnixMs(createdUnixMs)
            .setExpiresUnixMs(expiresUnixMs)
            .build()

    private fun AndroidSettingsActivityStatus.toContract(): SettingsActivityStatus {
        val builder = SettingsActivityStatus.newBuilder()
            .setRequestedDestination(requestedDestination.toContract())
            .setRequested(requested)
            .setLaunched(launched)
            .setLaunchFence(launchFence.toContract())
        launchedDestination?.let { destination -> builder.launchedDestination = destination.toContract() }
        resumedFence?.let { fence -> builder.resumedFence = fence.toContract() }
        return builder.build()
    }

    private fun AndroidActivityResumeFence.toContract(): ContractActivityResumeFence =
        ContractActivityResumeFence.newBuilder()
            .setActivityGeneration(activityGeneration)
            .setResumeSequence(resumeSequence)
            .build()

    private fun AndroidActivityRequestFailure.toStructuredError(): StructuredError =
        StructuredError.newBuilder()
            .setCode(terminalErrorCode(code))
            .setOrigin(ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST)
            .setMessage(message)
            .setRetryable(retryable)
            .putMetadata("broker_code", code)
            .build()

    private fun AndroidActivityRequestReceipt.requireReceiptOperation(
        expected: AndroidActivityRequestOperation,
    ) {
        requireProvider(
            ref.operation == expected,
            "activity_request.receipt.ref.operation",
            "broker returned a receipt for the wrong operation",
        )
    }

    private fun AndroidActivityRequestReceipt.requireExpectedRef(
        expected: AndroidActivityRequestRef,
    ): AndroidActivityRequestReceipt = also {
        requireProvider(
            ref == expected,
            "activity_request.receipt.ref",
            "broker returned a receipt for a different request ref",
        )
    }

    private fun AndroidActivityRequestOperation.toContract(): Operation = when (this) {
        AndroidActivityRequestOperation.EnsureNotificationPermission ->
            Operation.OPERATION_ENSURE_NOTIFICATION_PERMISSION
        AndroidActivityRequestOperation.OpenPlatformSettings -> Operation.OPERATION_OPEN_APP_SETTINGS
        AndroidActivityRequestOperation.ExportDiagnostics -> Operation.OPERATION_EXPORT_DIAGNOSTICS
        AndroidActivityRequestOperation.PickProfileFile -> Operation.OPERATION_PICK_PROFILE_FILE
    }

    private fun AndroidActivityRequestState.toContract(): ContractActivityRequestState = when (this) {
        AndroidActivityRequestState.Pending -> ContractActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING
        AndroidActivityRequestState.Completed -> ContractActivityRequestState.ACTIVITY_REQUEST_STATE_COMPLETED
        AndroidActivityRequestState.Cancelled -> ContractActivityRequestState.ACTIVITY_REQUEST_STATE_CANCELLED
        AndroidActivityRequestState.Expired -> ContractActivityRequestState.ACTIVITY_REQUEST_STATE_EXPIRED
        AndroidActivityRequestState.Failed -> ContractActivityRequestState.ACTIVITY_REQUEST_STATE_FAILED
    }

    private fun SettingsDestination.toDomain(field: String): AndroidActivityBrokerSettingsDestination =
        when (this) {
            SettingsDestination.SETTINGS_DESTINATION_APPLICATION_DETAILS ->
                AndroidActivityBrokerSettingsDestination.ApplicationDetails
            SettingsDestination.SETTINGS_DESTINATION_GENERAL ->
                AndroidActivityBrokerSettingsDestination.General
            SettingsDestination.SETTINGS_DESTINATION_BATTERY_OPTIMIZATION ->
                AndroidActivityBrokerSettingsDestination.BatteryOptimization
            SettingsDestination.SETTINGS_DESTINATION_UNSPECIFIED,
            SettingsDestination.UNRECOGNIZED,
            -> invalid(field, "must be a recognized non-unspecified destination")
        }

    private fun AndroidActivityBrokerSettingsDestination.toContract(): SettingsDestination = when (this) {
        AndroidActivityBrokerSettingsDestination.ApplicationDetails ->
            SettingsDestination.SETTINGS_DESTINATION_APPLICATION_DETAILS
        AndroidActivityBrokerSettingsDestination.General -> SettingsDestination.SETTINGS_DESTINATION_GENERAL
        AndroidActivityBrokerSettingsDestination.BatteryOptimization ->
            SettingsDestination.SETTINGS_DESTINATION_BATTERY_OPTIMIZATION
    }

    private fun terminalErrorCode(code: String): ErrorCode = when (code) {
        "ACTIVITY_NOT_RESUMED",
        "ACTIVITY_RESULT_MISMATCH",
        "DIAGNOSTICS_EXPORT_AGGREGATE_MISMATCH",
        "DIAGNOSTICS_EXPORT_CHUNK_CONFLICT",
        "DIAGNOSTICS_EXPORT_CHUNK_INVALID",
        "DIAGNOSTICS_EXPORT_CONTENT_UNAVAILABLE",
        "DIAGNOSTICS_EXPORT_DESTINATION_INVALID",
        "PROFILE_FILE_SOURCE_INVALID",
        "PROFILE_FILE_TOO_LARGE",
        -> ErrorCode.ERROR_CODE_FAILED_PRECONDITION
        "PROFILE_FILE_PERMISSION_DENIED" -> ErrorCode.ERROR_CODE_PERMISSION_DENIED
        "DIAGNOSTICS_EXPORT_IO_OUTCOME_UNKNOWN",
        "DIAGNOSTICS_EXPORT_IO_START_TIMEOUT",
        "DIAGNOSTICS_EXPORT_IO_TIMEOUT",
        "PROFILE_FILE_READ_TIMEOUT",
        -> ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED
        "ACTIVITY_OPERATION_UNSUPPORTED" -> ErrorCode.ERROR_CODE_UNSUPPORTED_OPERATION
        "ACTIVITY_LAUNCH_FAILED",
        "ACTIVITY_LAUNCH_INVALID",
        "ACTIVITY_PERMISSION_UNAVAILABLE",
        "ACTIVITY_SCHEDULER_FAILED",
        "ACTIVITY_SETTINGS_UNAVAILABLE",
        "DIAGNOSTICS_EXPORT_IO_FAILED",
        "DIAGNOSTICS_EXPORT_IO_CAPACITY_EXCEEDED",
        "DIAGNOSTICS_EXPORT_IO_CLOSED_OUTCOME_UNKNOWN",
        "DIAGNOSTICS_EXPORT_IO_DEADLINE_UNAVAILABLE",
        "DIAGNOSTICS_EXPORT_IO_OWNER_CLOSED",
        "DIAGNOSTICS_EXPORT_IO_SUPERVISION_EXHAUSTED",
        "DIAGNOSTICS_EXPORT_IO_UNAVAILABLE",
        "DIAGNOSTICS_EXPORT_UNAVAILABLE",
        "PROFILE_FILE_PICKER_UNAVAILABLE",
        "PROFILE_FILE_READER_UNAVAILABLE",
        "PROFILE_FILE_READ_FAILED",
        -> ErrorCode.ERROR_CODE_UNAVAILABLE
        else -> ErrorCode.ERROR_CODE_INTERNAL
    }

    private fun rejected(operation: String, failure: AndroidActivityRequestFailure): Nothing {
        val code = when (failure.code) {
            "ACTIVITY_REF_IN_FUTURE",
            "ACTIVITY_REF_EXPIRED",
            "ACTIVITY_TTL_EXCEEDED",
            "DIAGNOSTICS_EXPORT_CHUNK_REQUIRED",
            "DIAGNOSTICS_EXPORT_FIRST_CHUNK_INVALID",
            -> ErrorCode.ERROR_CODE_INVALID_ARGUMENT
            "ACTIVITY_CAPACITY_EXCEEDED",
            "ACTIVITY_BROKER_CLOSED",
            "ACTIVITY_SCHEDULER_FAILED",
            -> ErrorCode.ERROR_CODE_UNAVAILABLE
            else -> ErrorCode.ERROR_CODE_FAILED_PRECONDITION
        }
        throw AndroidControlV1OperationException(
            code = code,
            origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message = "$operation rejected by Activity request broker: ${failure.message}",
            retryable = failure.retryable,
        )
    }

    private fun busy(
        operation: String,
        owner: AndroidActivityRequestReceipt,
    ): Nothing = throw AndroidControlV1OperationException(
        code = ErrorCode.ERROR_CODE_CONFLICT,
        origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        message = "$operation already has pending owner ${owner.ref.logicalID}",
        retryable = true,
    )

    private fun conflict(
        operation: String,
        existing: AndroidActivityRequestReceipt,
    ): Nothing = throw AndroidControlV1OperationException(
        code = ErrorCode.ERROR_CODE_CONFLICT,
        origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        message = "$operation logical ID is bound to a different request: ${existing.ref.logicalID}",
        retryable = false,
    )

    private fun notFound(operation: String): Nothing = throw AndroidControlV1OperationException(
        code = ErrorCode.ERROR_CODE_NOT_FOUND,
        origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        message = "$operation Activity request was not found",
        retryable = false,
    )

    private fun invalid(field: String, description: String): Nothing =
        throw AndroidControlV1OperationException(
            code = ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message = "invalid Activity request",
            retryable = false,
            violations = listOf(
                FieldViolation.newBuilder()
                    .setField(field)
                    .setDescription(description)
                    .build(),
            ),
        )

    private fun requireProvider(condition: Boolean, field: String, message: String) {
        if (!condition) provider(field, message)
    }

    private fun provider(field: String, message: String): Nothing =
        throw AndroidControlV1ProviderDataException(field, message)

    private companion object {
        const val MAX_INTERACTIVE_TTL_MS = AndroidActivityRequestLimits.INTERACTIVE_TTL_MS
        const val MAX_PROFILE_FILE_TTL_MS = AndroidActivityRequestLimits.PROFILE_FILE_TTL_MS
    }
}

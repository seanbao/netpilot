package app.netpilot.android

import java.util.EnumMap

/**
 * Process-owned, transport-agnostic broker for Activity-bound requests.
 *
 * The broker never retains an Activity. A generation-scoped launcher is attached through a narrow
 * port, and every framework callback must present the exact ref/generation/launch fence issued to
 * that launcher. Terminal receipts remain queryable until bounded-capacity reclamation is safe.
 */
internal class AndroidActivityRequestBroker(
    private val clock: AndroidActivityRequestClock,
    private val scheduler: AndroidActivityRequestScheduler,
    private val capacity: Int = DEFAULT_CAPACITY,
    private val maxRequestTtlMs: Long = DEFAULT_MAX_REQUEST_TTL_MS,
) : AutoCloseable {
    private val lock = Any()
    private val records = linkedMapOf<String, Record>()
    private val pendingOwners = EnumMap<AndroidActivityRequestKind, String>(
        AndroidActivityRequestKind::class.java,
    )

    private var attachedActivity: AttachedActivity? = null
    private var highestActivityGeneration = 0L
    private var nextLaunchSequence = 0L
    private var nextDiagnosticsWriteClaimToken = 0L
    private var nextProfileFileReadClaimToken = 0L
    private var closed = false

    init {
        require(capacity > 0) { "Activity request broker capacity must be positive" }
        require(maxRequestTtlMs > 0) { "Activity request broker TTL must be positive" }
    }

    fun begin(intent: AndroidActivityRequestIntent): AndroidActivityRequestBeginResult =
        beginInternal(intent, firstDiagnosticsChunk = null)

    fun beginDiagnosticsExport(
        intent: AndroidActivityRequestIntent,
        firstChunk: AndroidActivityDiagnosticsExportChunk,
    ): AndroidActivityRequestBeginResult = try {
        beginInternal(intent, firstDiagnosticsChunk = firstChunk)
    } finally {
        firstChunk.clearSensitiveBytes()
    }

    private fun beginInternal(
        intent: AndroidActivityRequestIntent,
        firstDiagnosticsChunk: AndroidActivityDiagnosticsExportChunk?,
    ): AndroidActivityRequestBeginResult {
        val exportPayload = intent.payload as? AndroidActivityRequestPayload.ExportDiagnostics
        if ((exportPayload == null) != (firstDiagnosticsChunk == null)) {
            return rejected(EXPORT_CHUNK_REQUIRED_FAILURE)
        }
        if (firstDiagnosticsChunk != null && firstDiagnosticsChunk.index != 0) {
            return rejected(EXPORT_FIRST_CHUNK_FAILURE)
        }
        val now = now()
        var installTimeout = false
        var launchReady = false
        synchronized(lock) {
            expireDueLocked(now)
            records[intent.ref.logicalID]?.let { existing ->
                if (existing.intent != intent) {
                    return AndroidActivityRequestBeginResult.Conflict(existing.receipt(replayed = true))
                }
                if (firstDiagnosticsChunk != null) {
                    val upload = existing.diagnosticsExport
                        ?: return AndroidActivityRequestBeginResult.Conflict(
                            existing.receipt(replayed = true),
                        )
                    if (!upload.matchesAcceptedChunk(firstDiagnosticsChunk)) {
                        if (existing.state == AndroidActivityRequestState.Pending) {
                            terminalizeFailureLocked(existing, EXPORT_CHUNK_CONFLICT_FAILURE, now)
                            return AndroidActivityRequestBeginResult.Accepted(
                                existing.receipt(replayed = true),
                            )
                        }
                        return AndroidActivityRequestBeginResult.Conflict(
                            existing.receipt(replayed = true),
                        )
                    }
                }
                return AndroidActivityRequestBeginResult.Accepted(existing.receipt(replayed = true))
            }
            if (closed) return rejected(CLOSED_FAILURE)
            if (intent.ref.createdUnixMs > now) return rejected(FUTURE_REF_FAILURE)
            if (now >= intent.ref.expiresUnixMs) return rejected(EXPIRED_REF_FAILURE)
            val requestTtlMs = intent.ref.expiresUnixMs - intent.ref.createdUnixMs
            if (requestTtlMs > minOf(maxRequestTtlMs, kindTtlLimitMs(intent.kind))) {
                return rejected(TTL_FAILURE)
            }
            pendingOwners[intent.kind]?.let { logicalID ->
                val owner = requireNotNull(records[logicalID]) {
                    "Activity request pending-owner index is corrupt"
                }
                return AndroidActivityRequestBeginResult.Busy(
                    kind = intent.kind,
                    owner = owner.receipt(replayed = false),
                )
            }
            evictReclaimableLocked(now)
            if (records.size >= capacity) return rejected(CAPACITY_FAILURE)

            val record = Record(
                intent = intent,
                state = AndroidActivityRequestState.Pending,
                updatedUnixMs = now,
                diagnosticsExport = exportPayload?.let { payload ->
                    DiagnosticsExportUpload(payload.manifest)
                },
            )
            records[intent.ref.logicalID] = record
            pendingOwners[intent.kind] = intent.ref.logicalID
            if (firstDiagnosticsChunk != null) {
                when (record.diagnosticsExport?.accept(firstDiagnosticsChunk)) {
                    DiagnosticsChunkAcceptance.Accepted,
                    DiagnosticsChunkAcceptance.Replayed,
                    -> Unit
                    DiagnosticsChunkAcceptance.Conflict ->
                        terminalizeFailureLocked(record, EXPORT_CHUNK_CONFLICT_FAILURE, now)
                    DiagnosticsChunkAcceptance.Invalid ->
                        terminalizeFailureLocked(record, EXPORT_CHUNK_INVALID_FAILURE, now)
                    DiagnosticsChunkAcceptance.AggregateMismatch ->
                        terminalizeFailureLocked(record, EXPORT_AGGREGATE_FAILURE, now)
                    null -> error("diagnostics export record omitted its upload accumulator")
                }
            }
            // Every admitted record needs a reclamation deadline, including a request that became
            // terminal while validating its first diagnostics chunk.
            installTimeout = true
            launchReady = record.isLaunchReady()
        }

        if (installTimeout) installTimeout(intent.ref)
        if (launchReady) launchIfAttached(intent.ref.logicalID)
        return synchronized(lock) {
            val current = requireNotNull(records[intent.ref.logicalID]) {
                "accepted Activity request disappeared before its receipt"
            }
            val receipt = current.receipt(replayed = false)
            current.admissionReplyPending = false
            if (
                current.reclaimAfterAdmissionReply ||
                current.reclaimDeferred ||
                current.state != AndroidActivityRequestState.Pending &&
                now() >= requireNotNull(current.reclaimAtUnixMs)
            ) {
                // The admission reply pins the record while an inline/very-early scheduler callback
                // races. Return the exact receipt once, then honor any deferred reclamation.
                removeRecordLocked(current)
            }
            AndroidActivityRequestBeginResult.Accepted(receipt)
        }
    }

    fun query(ref: AndroidActivityRequestRef): AndroidActivityRequestQueryResult {
        val now = now()
        return synchronized(lock) {
            expireDueLocked(now)
            val existing = records[ref.logicalID] ?: return@synchronized AndroidActivityRequestQueryResult.NotFound
            if (existing.intent.ref != ref) {
                AndroidActivityRequestQueryResult.Conflict(existing.receipt(replayed = false))
            } else {
                AndroidActivityRequestQueryResult.Found(existing.receipt(replayed = false))
            }
        }
    }

    fun appendDiagnosticsExportChunk(
        ref: AndroidActivityRequestRef,
        chunk: AndroidActivityDiagnosticsExportChunk,
    ): AndroidActivityRequestQueryResult = try {
        val now = now()
        var launchReady = false
        val result = synchronized(lock) {
            expireDueLocked(now)
            val existing = records[ref.logicalID]
                ?: return@synchronized AndroidActivityRequestQueryResult.NotFound
            if (
                existing.intent.ref != ref ||
                existing.intent.kind != AndroidActivityRequestKind.DiagnosticsExport
            ) {
                return@synchronized AndroidActivityRequestQueryResult.Conflict(
                    existing.receipt(replayed = false),
                )
            }
            val upload = existing.diagnosticsExport
                ?: error("diagnostics export record omitted its upload accumulator")
            if (existing.state != AndroidActivityRequestState.Pending) {
                return@synchronized if (upload.matchesAcceptedChunk(chunk)) {
                    AndroidActivityRequestQueryResult.Found(existing.receipt(replayed = true))
                } else {
                    AndroidActivityRequestQueryResult.Conflict(existing.receipt(replayed = true))
                }
            }
            when (upload.accept(chunk)) {
                DiagnosticsChunkAcceptance.Accepted -> {
                    existing.updatedUnixMs = maxOf(existing.updatedUnixMs, now)
                    launchReady = existing.isLaunchReady()
                }
                DiagnosticsChunkAcceptance.Replayed -> Unit
                DiagnosticsChunkAcceptance.Conflict ->
                    terminalizeFailureLocked(existing, EXPORT_CHUNK_CONFLICT_FAILURE, now)
                DiagnosticsChunkAcceptance.Invalid ->
                    terminalizeFailureLocked(existing, EXPORT_CHUNK_INVALID_FAILURE, now)
                DiagnosticsChunkAcceptance.AggregateMismatch ->
                    terminalizeFailureLocked(existing, EXPORT_AGGREGATE_FAILURE, now)
            }
            AndroidActivityRequestQueryResult.Found(existing.receipt(replayed = false))
        }
        if (launchReady) launchIfAttached(ref.logicalID)
        result
    } finally {
        chunk.clearSensitiveBytes()
    }

    /**
     * Attaches one Activity generation. Confirmed framework launches transfer their callback owner
     * to a recreated Activity without duplicating the system UI; only an unconfirmed launch is
     * retried. An exact repeated attach updates only the launcher port.
     */
    fun attachActivity(
        activityGeneration: Long,
        resumeSequence: Long,
        launcher: AndroidActivityRequestLauncher,
    ): AndroidActivityRequestAttachResult {
        if (activityGeneration <= 0 || resumeSequence < 0) {
            return AndroidActivityRequestAttachResult.Rejected(
                AndroidActivityRequestAttachRejection.InvalidGeneration,
            )
        }
        val now = now()
        val work = synchronized(lock) {
            expireDueLocked(now)
            if (closed) {
                return AndroidActivityRequestAttachResult.Rejected(
                    AndroidActivityRequestAttachRejection.BrokerClosed,
                )
            }
            val isNewGeneration = activityGeneration > highestActivityGeneration
            when {
                activityGeneration < highestActivityGeneration -> return AndroidActivityRequestAttachResult.Rejected(
                    AndroidActivityRequestAttachRejection.StaleGeneration,
                )
                activityGeneration == highestActivityGeneration && attachedActivity == null ->
                    return AndroidActivityRequestAttachResult.Rejected(
                        AndroidActivityRequestAttachRejection.StaleGeneration,
                    )
                activityGeneration == highestActivityGeneration -> {
                    val current = requireNotNull(attachedActivity)
                    if (resumeSequence < current.resumeSequence) {
                        return AndroidActivityRequestAttachResult.Rejected(
                            AndroidActivityRequestAttachRejection.StaleGeneration,
                        )
                    }
                    attachedActivity = current.copy(
                        resumeSequence = resumeSequence,
                        launcher = launcher,
                    )
                }
                else -> {
                    highestActivityGeneration = activityGeneration
                    attachedActivity = AttachedActivity(
                        generation = activityGeneration,
                        resumeSequence = resumeSequence,
                        launcher = launcher,
                    )
                }
            }
            val pending = records.values
                .filter { record -> record.state == AndroidActivityRequestState.Pending }
            val launchIDs = mutableListOf<String>()
            pending.forEach { record ->
                if (!record.isLaunchReady() || record.hasClaimedActivityCallback()) {
                    return@forEach
                }
                if (isNewGeneration && record.launch?.launched == true) {
                    transferConfirmedLaunchLocked(
                        record = record,
                        activity = requireNotNull(attachedActivity),
                        now = now,
                    )
                } else if (record.launch?.callbackFence?.activityGeneration != activityGeneration) {
                    launchIDs += record.intent.ref.logicalID
                }
            }
            AttachWork(
                pendingIDs = pending.map { record -> record.intent.ref.logicalID },
                launchIDs = launchIDs,
            )
        }

        work.launchIDs.forEach(::launchIfAttached)
        return synchronized(lock) {
            AndroidActivityRequestAttachResult.Attached(
                activityGeneration = activityGeneration,
                receipts = work.pendingIDs.mapNotNull { logicalID ->
                    records[logicalID]?.receipt(replayed = false)
                },
                callbackOwners = work.pendingIDs.mapNotNull { logicalID ->
                    records[logicalID]
                        ?.takeIf { record -> !record.hasClaimedActivityCallback() }
                        ?.launch
                        ?.callbackFence
                },
            )
        }
    }

    fun detachActivity(activityGeneration: Long): Boolean = synchronized(lock) {
        val current = attachedActivity ?: return@synchronized false
        if (current.generation != activityGeneration) return@synchronized false
        attachedActivity = null
        true
    }

    /** Completes OP208 only after the current owner presents a lexicographically newer resume fence. */
    fun onResume(
        fence: AndroidActivityResumeFence,
        completeSettingsReturn: Boolean = true,
    ): AndroidActivityRequestCallbackResult {
        val now = now()
        return synchronized(lock) {
            if (closed) return@synchronized callbackRejected(AndroidActivityRequestCallbackRejection.BrokerClosed)
            val activity = attachedActivity
                ?: return@synchronized callbackRejected(
                    AndroidActivityRequestCallbackRejection.NoAttachedActivity,
                )
            if (activity.generation != fence.activityGeneration) {
                return@synchronized callbackRejected(
                    AndroidActivityRequestCallbackRejection.StaleActivityGeneration,
                )
            }
            if (fence.resumeSequence <= activity.resumeSequence) {
                return@synchronized callbackRejected(
                    AndroidActivityRequestCallbackRejection.StaleResumeFence,
                )
            }
            attachedActivity = activity.copy(resumeSequence = fence.resumeSequence)
            expireDueLocked(now)
            if (!completeSettingsReturn) {
                return@synchronized callbackRejected(
                    AndroidActivityRequestCallbackRejection.NoMatchingRequest,
                )
            }
            val logicalID = pendingOwners[AndroidActivityRequestKind.PlatformSettings]
                ?: return@synchronized callbackRejected(
                    AndroidActivityRequestCallbackRejection.NoMatchingRequest,
                )
            val record = requireNotNull(records[logicalID])
            if (record.state != AndroidActivityRequestState.Pending) {
                return@synchronized callbackRejected(
                    terminalRejection(record),
                )
            }
            val launch = record.launch
                ?: return@synchronized callbackRejected(
                    AndroidActivityRequestCallbackRejection.CallbackFenceMismatch,
                )
            if (
                launch.callbackFence.activityGeneration != fence.activityGeneration ||
                !launch.launched ||
                !fence.isStrictlyNewerThan(launch.launchFence)
            ) {
                return@synchronized callbackRejected(
                    AndroidActivityRequestCallbackRejection.StaleResumeFence,
                )
            }
            val requested = (record.intent.payload as AndroidActivityRequestPayload.OpenPlatformSettings)
                .destination
            val status = AndroidSettingsActivityStatus(
                requestedDestination = requested,
                launchedDestination = requireNotNull(launch.launchedSettingsDestination),
                requested = true,
                launched = true,
                launchFence = launch.launchFence,
                resumedFence = fence,
            )
            record.settingsActivity = status
            terminalizeOutcomeLocked(
                record,
                AndroidActivityRequestTerminalOutcome.PlatformSettings(status),
                now,
            )
            AndroidActivityRequestCallbackResult.Applied(record.receipt(replayed = false))
        }
    }

    fun onRequestPermissionsResult(
        callbackFence: AndroidActivityCallbackFence,
        granted: Boolean?,
        permanentlyDenied: Boolean = false,
    ): AndroidActivityRequestCallbackResult {
        val now = now()
        return synchronized(lock) {
            when (
                val matched = matchCallbackLocked(
                    callbackFence,
                    AndroidActivityRequestKind.NotificationPermission,
                    now,
                )
            ) {
                is CallbackMatch.Rejected -> callbackRejected(matched.reason)
                is CallbackMatch.Record -> {
                    val outcome = if (granted == null) {
                        AndroidActivityRequestTerminalOutcome.Cancelled("permission_request_interrupted")
                    } else {
                        AndroidActivityRequestTerminalOutcome.NotificationPermission(
                            AndroidNotificationPermissionActivityResult(
                                granted = granted,
                                required = true,
                                requested = true,
                                permanentlyDenied = permanentlyDenied,
                            ),
                        )
                    }
                    terminalizeOutcomeLocked(matched.record, outcome, now)
                    AndroidActivityRequestCallbackResult.Applied(
                        matched.record.receipt(replayed = false),
                    )
                }
            }
        }
    }

    fun onActivityResult(
        callbackFence: AndroidActivityCallbackFence,
        result: AndroidActivityRequestActivityResult,
    ): AndroidActivityRequestCallbackResult {
        val now = now()
        return synchronized(lock) {
            val matched = matchCallbackLocked(callbackFence, expectedKind = null, now)
            if (matched is CallbackMatch.Rejected) return@synchronized callbackRejected(matched.reason)
            val record = (matched as CallbackMatch.Record).record
            if (record.hasClaimedActivityCallback()) {
                return@synchronized callbackRejected(
                    AndroidActivityRequestCallbackRejection.CallbackAlreadyClaimed,
                )
            }
            when (result) {
                is AndroidActivityRequestActivityResult.Cancelled -> terminalizeOutcomeLocked(
                    record,
                    AndroidActivityRequestTerminalOutcome.Cancelled(result.reason),
                    now,
                )
                is AndroidActivityRequestActivityResult.Failed ->
                    terminalizeFailureLocked(record, result.failure, now)
            }
            AndroidActivityRequestCallbackResult.Applied(record.receipt(replayed = false))
        }
    }

    /**
     * Phase one of OP210 callback handling. The Activity callback is consumed exactly once and the
     * verified bytes move to a process-owned claim before any document I/O starts.
     */
    fun claimDiagnosticsExportWrite(
        callbackFence: AndroidActivityCallbackFence,
        destinationURI: String,
    ): AndroidDiagnosticsExportWriteClaimResult {
        val now = now()
        return synchronized(lock) {
            when (
                val matched = matchCallbackLocked(
                    callbackFence,
                    AndroidActivityRequestKind.DiagnosticsExport,
                    now,
                )
            ) {
                is CallbackMatch.Rejected -> AndroidDiagnosticsExportWriteClaimResult.Rejected(
                    matched.reason,
                )
                is CallbackMatch.Record -> {
                    val record = matched.record
                    if (record.diagnosticsWriteClaim != null) {
                        return@synchronized AndroidDiagnosticsExportWriteClaimResult.Rejected(
                            AndroidActivityRequestCallbackRejection.CallbackAlreadyClaimed,
                        )
                    }
                    val upload = record.diagnosticsExport
                        ?: error("diagnostics export record omitted its upload accumulator")
                    if (!upload.progress().ready) {
                        return@synchronized AndroidDiagnosticsExportWriteClaimResult.Rejected(
                            AndroidActivityRequestCallbackRejection.UploadNotReady,
                        )
                    }
                    if (nextDiagnosticsWriteClaimToken == Long.MAX_VALUE) {
                        terminalizeFailureLocked(record, EXPORT_WRITE_CLAIM_EXHAUSTED_FAILURE, now)
                        return@synchronized AndroidDiagnosticsExportWriteClaimResult.Terminalized(
                            record.receipt(replayed = false),
                        )
                    }
                    nextDiagnosticsWriteClaimToken += 1
                    val content = upload.takeVerifiedContent()
                        ?: error("ready diagnostics export omitted its verified content")
                    val claim = try {
                        AndroidDiagnosticsExportWriteClaim(
                            token = nextDiagnosticsWriteClaimToken,
                            ref = record.intent.ref,
                            manifest = upload.manifest,
                            destinationURI = destinationURI,
                            content = content,
                        )
                    } catch (error: IllegalArgumentException) {
                        content.fill(0)
                        terminalizeFailureLocked(record, EXPORT_DESTINATION_FAILURE, now)
                        return@synchronized AndroidDiagnosticsExportWriteClaimResult.Terminalized(
                            record.receipt(replayed = false),
                        )
                    }
                    record.diagnosticsWriteClaim = claim
                    record.updatedUnixMs = maxOf(record.updatedUnixMs, now)
                    AndroidDiagnosticsExportWriteClaimResult.Claimed(
                        claim = claim,
                        receipt = record.receipt(replayed = false),
                    )
                }
            }
        }
    }

    /** Phase two success. No Activity owner is consulted after the callback was claimed. */
    fun completeDiagnosticsExportWrite(
        claim: AndroidDiagnosticsExportWriteClaim,
        writerReceipt: AndroidDiagnosticsExportDocumentWriteReceipt,
    ): AndroidActivityRequestCallbackResult {
        val now = now()
        return synchronized(lock) {
            val matched = matchDiagnosticsWriteClaimLocked(claim, now)
            if (matched is DiagnosticsWriteClaimMatch.Rejected) {
                return@synchronized callbackRejected(matched.reason)
            }
            val record = (matched as DiagnosticsWriteClaimMatch.Record).record
            val manifest = claim.manifest
            if (
                !AndroidDiagnosticsExportDocumentNamePolicy.accepts(
                    writerReceipt.providerDisplayName,
                )
            ) {
                terminalizeFailureLocked(record, EXPORT_FILE_NAME_UNSAFE_FAILURE, now)
                return@synchronized AndroidActivityRequestCallbackResult.Applied(
                    record.receipt(replayed = false),
                )
            }
            terminalizeOutcomeLocked(
                record,
                AndroidActivityRequestTerminalOutcome.DiagnosticsExport(
                    AndroidDiagnosticsExportActivityResult(
                        fileName = writerReceipt.providerDisplayName,
                        destinationURI = claim.destinationURI,
                        bytesWritten = manifest.contentSizeBytes,
                        contentSha256 = manifest.contentSha256,
                    ),
                ),
                now,
            )
            AndroidActivityRequestCallbackResult.Applied(record.receipt(replayed = false))
        }
    }

    /** Phase two failure, including executor rejection and exact-byte document I/O errors. */
    fun failDiagnosticsExportWrite(
        claim: AndroidDiagnosticsExportWriteClaim,
        failure: AndroidActivityRequestFailure,
    ): AndroidActivityRequestCallbackResult {
        val now = now()
        return synchronized(lock) {
            val matched = matchDiagnosticsWriteClaimLocked(claim, now)
            if (matched is DiagnosticsWriteClaimMatch.Rejected) {
                return@synchronized callbackRejected(matched.reason)
            }
            val record = (matched as DiagnosticsWriteClaimMatch.Record).record
            terminalizeFailureLocked(record, failure, now)
            AndroidActivityRequestCallbackResult.Applied(record.receipt(replayed = false))
        }
    }

    /** OP211 phase one: consume the Activity callback and retain only a process-owned URI claim. */
    fun claimProfileFileRead(
        callbackFence: AndroidActivityCallbackFence,
        sourceURI: String,
    ): AndroidProfileFileReadClaimResult {
        val now = now()
        return synchronized(lock) {
            when (
                val matched = matchCallbackLocked(
                    callbackFence,
                    AndroidActivityRequestKind.ProfileFilePicker,
                    now,
                )
            ) {
                is CallbackMatch.Rejected -> AndroidProfileFileReadClaimResult.Rejected(matched.reason)
                is CallbackMatch.Record -> {
                    val record = matched.record
                    if (record.hasClaimedActivityCallback()) {
                        return@synchronized AndroidProfileFileReadClaimResult.Rejected(
                            AndroidActivityRequestCallbackRejection.CallbackAlreadyClaimed,
                        )
                    }
                    if (nextProfileFileReadClaimToken == Long.MAX_VALUE) {
                        terminalizeFailureLocked(record, PROFILE_READ_CLAIM_EXHAUSTED_FAILURE, now)
                        return@synchronized AndroidProfileFileReadClaimResult.Terminalized(
                            record.receipt(replayed = false),
                        )
                    }
                    nextProfileFileReadClaimToken += 1
                    val claim = try {
                        AndroidProfileFileReadClaim(
                            token = nextProfileFileReadClaimToken,
                            ref = record.intent.ref,
                            sourceURI = sourceURI,
                        )
                    } catch (_: IllegalArgumentException) {
                        terminalizeFailureLocked(record, PROFILE_SOURCE_FAILURE, now)
                        return@synchronized AndroidProfileFileReadClaimResult.Terminalized(
                            record.receipt(replayed = false),
                        )
                    }
                    record.profileFileReadClaim = claim
                    record.updatedUnixMs = maxOf(record.updatedUnixMs, now)
                    AndroidProfileFileReadClaimResult.Claimed(
                        claim = claim,
                        receipt = record.receipt(replayed = false),
                    )
                }
            }
        }
    }

    /** OP211 phase two success; Activity ownership is no longer consulted. */
    fun completeProfileFileRead(
        claim: AndroidProfileFileReadClaim,
        result: AndroidPickedProfileFileActivityResult,
    ): AndroidActivityRequestCallbackResult {
        val now = now()
        return synchronized(lock) {
            val matched = matchProfileFileReadClaimLocked(claim, now)
            if (matched is ProfileFileReadClaimMatch.Rejected) {
                return@synchronized callbackRejected(matched.reason)
            }
            val record = (matched as ProfileFileReadClaimMatch.Record).record
            terminalizeOutcomeLocked(
                record,
                AndroidActivityRequestTerminalOutcome.ProfileFile(result),
                now,
            )
            AndroidActivityRequestCallbackResult.Applied(record.receipt(replayed = false))
        }
    }

    /** OP211 phase two terminal failure, including reader or executor rejection. */
    fun failProfileFileRead(
        claim: AndroidProfileFileReadClaim,
        failure: AndroidActivityRequestFailure,
    ): AndroidActivityRequestCallbackResult {
        val now = now()
        return synchronized(lock) {
            val matched = matchProfileFileReadClaimLocked(claim, now)
            if (matched is ProfileFileReadClaimMatch.Rejected) {
                return@synchronized callbackRejected(matched.reason)
            }
            val record = (matched as ProfileFileReadClaimMatch.Record).record
            terminalizeFailureLocked(record, failure, now)
            AndroidActivityRequestCallbackResult.Applied(record.receipt(replayed = false))
        }
    }

    /** Closes the process broker and releases every retained payload immediately. */
    override fun close() {
        val now = now()
        synchronized(lock) {
            if (closed) return
            expireDueLocked(now)
            closed = true
            attachedActivity = null
            records.values.toList().forEach { record -> removeRecordLocked(record, force = true) }
            pendingOwners.clear()
        }
    }

    internal fun snapshot(): List<AndroidActivityRequestReceipt> {
        val now = now()
        return synchronized(lock) {
            expireDueLocked(now)
            records.values.map { record -> record.receipt(replayed = false) }
        }
    }

    internal fun diagnosticsSensitiveByteCount(): Long = synchronized(lock) {
        records.values.sumOf { record ->
            record.diagnosticsExport?.sensitiveByteCount() ?: 0L
        } + records.values.sumOf { record ->
            record.diagnosticsWriteClaim?.manifest?.contentSizeBytes ?: 0L
        }
    }

    private fun installTimeout(
        ref: AndroidActivityRequestRef,
        admission: Boolean = true,
    ) {
        val targetUnixMs = synchronized(lock) {
            records[ref.logicalID]
                ?.takeIf { record -> record.intent.ref == ref }
                ?.nextRetentionDeadlineUnixMs()
        } ?: return
        val delayMs = (targetUnixMs - now()).coerceAtLeast(1L)
        val task = try {
            scheduler.schedule(delayMs) { expireScheduled(ref) }
        } catch (error: Exception) {
            synchronized(lock) {
                records[ref.logicalID]
                    ?.takeIf { record -> record.intent.ref == ref }
                    ?.let { record ->
                        val failedAt = now()
                        if (admission) {
                            if (record.state == AndroidActivityRequestState.Pending) {
                                if (failedAt >= record.intent.ref.expiresUnixMs) {
                                    terminalizeExpiredLocked(record, failedAt)
                                } else {
                                    terminalizeFailureLocked(record, SCHEDULER_FAILURE, failedAt)
                                }
                            }
                            record.reclaimAfterAdmissionReply = true
                        } else if (record.state != AndroidActivityRequestState.Pending) {
                            // A terminal payload must not become unbounded because the retention
                            // scheduler is unavailable. Drop it fail-closed.
                            removeRecordLocked(record)
                        } else if (failedAt >= record.intent.ref.expiresUnixMs) {
                            terminalizeExpiredLocked(record, failedAt)
                        } else {
                            terminalizeFailureLocked(record, SCHEDULER_FAILURE, failedAt)
                        }
                    }
            }
            return
        }
        val cancel = synchronized(lock) {
            val record = records[ref.logicalID]
            if (record == null || record.intent.ref != ref) {
                true
            } else {
                record.timeoutTask?.cancel()
                record.timeoutTask = task
                false
            }
        }
        if (cancel) task.cancel()
    }

    private fun expireScheduled(ref: AndroidActivityRequestRef) {
        val now = now()
        val reschedule = synchronized(lock) {
            val record = records[ref.logicalID]
                ?: return@synchronized null
            if (record.intent.ref != ref) {
                return@synchronized null
            }
            record.timeoutTask = null
            val deadline = record.nextRetentionDeadlineUnixMs()
            when {
                now < deadline -> deadline - now
                record.state == AndroidActivityRequestState.Pending -> {
                    terminalizeExpiredLocked(record, now)
                    requireNotNull(record.reclaimAtUnixMs) - now
                }
                else -> {
                    removeRecordLocked(record)
                    null
                }
            }
        }
        if (reschedule != null) installTimeout(ref, admission = false)
    }

    private fun transferConfirmedLaunchLocked(
        record: Record,
        activity: AttachedActivity,
        now: Long,
    ) {
        val previous = requireNotNull(record.launch)
        check(previous.launched) { "only a confirmed Activity launch can transfer ownership" }
        if (nextLaunchSequence == Long.MAX_VALUE) {
            terminalizeFailureLocked(record, LAUNCH_SEQUENCE_FAILURE, now)
            return
        }
        nextLaunchSequence += 1
        val callbackFence = AndroidActivityCallbackFence(
            ref = record.intent.ref,
            activityGeneration = activity.generation,
            launchSequence = nextLaunchSequence,
        )
        record.launch = previous.copy(
            callbackFence = callbackFence,
        )
        record.updatedUnixMs = maxOf(record.updatedUnixMs, now)
    }

    private fun launchIfAttached(logicalID: String) {
        val prepared = synchronized(lock) {
            val activity = attachedActivity ?: return@synchronized null
            val record = records[logicalID] ?: return@synchronized null
            if (closed || record.state != AndroidActivityRequestState.Pending) return@synchronized null
            if (!record.isLaunchReady() || record.hasClaimedActivityCallback()) return@synchronized null
            val preparedAt = now()
            if (preparedAt >= record.intent.ref.expiresUnixMs) {
                terminalizeExpiredLocked(record, preparedAt)
                return@synchronized null
            }
            if (record.launch?.callbackFence?.activityGeneration == activity.generation) {
                return@synchronized null
            }
            if (nextLaunchSequence == Long.MAX_VALUE) {
                terminalizeFailureLocked(record, LAUNCH_SEQUENCE_FAILURE, now())
                return@synchronized null
            }
            nextLaunchSequence += 1
            val callbackFence = AndroidActivityCallbackFence(
                ref = record.intent.ref,
                activityGeneration = activity.generation,
                launchSequence = nextLaunchSequence,
            )
            val launchFence = AndroidActivityResumeFence(
                activityGeneration = activity.generation,
                resumeSequence = activity.resumeSequence,
            )
            record.launch = LaunchOwnership(
                callbackFence = callbackFence,
                launchFence = launchFence,
            )
            record.updatedUnixMs = maxOf(record.updatedUnixMs, preparedAt)
            PreparedLaunch(
                launcher = activity.launcher,
                request = AndroidActivityRequestLaunch(
                    intent = record.intent,
                    callbackFence = callbackFence,
                    launchFence = launchFence,
                ),
            )
        } ?: return

        val outcome = try {
            prepared.launcher.launch(prepared.request)
        } catch (error: Exception) {
            AndroidActivityRequestLaunchOutcome.Failed(
                AndroidActivityRequestFailure(
                    code = "ACTIVITY_LAUNCH_FAILED",
                    message = error.message?.trim()?.takeIf(String::isNotEmpty)?.take(512)
                        ?: "Activity request launcher failed",
                    retryable = true,
                ),
            )
        }
        val now = now()
        synchronized(lock) {
            val record = records[prepared.request.intent.ref.logicalID] ?: return@synchronized
            if (
                record.state != AndroidActivityRequestState.Pending ||
                record.launch?.callbackFence != prepared.request.callbackFence
            ) {
                return@synchronized
            }
            if (now >= record.intent.ref.expiresUnixMs) {
                terminalizeExpiredLocked(record, now)
                return@synchronized
            }
            when (outcome) {
                AndroidActivityRequestLaunchOutcome.Launched -> {
                    if (record.intent.kind == AndroidActivityRequestKind.PlatformSettings) {
                        terminalizeLaunchFailureLocked(record, LAUNCH_RESULT_FAILURE, now)
                    } else {
                        record.launch = requireNotNull(record.launch).copy(launched = true)
                        record.updatedUnixMs = maxOf(record.updatedUnixMs, now)
                    }
                }
                is AndroidActivityRequestLaunchOutcome.SettingsLaunched -> {
                    val payload = record.intent.payload as? AndroidActivityRequestPayload.OpenPlatformSettings
                    if (payload == null || !allowedSettingsDestination(payload.destination, outcome.destination)) {
                        terminalizeLaunchFailureLocked(record, LAUNCH_RESULT_FAILURE, now)
                    } else {
                        val status = AndroidSettingsActivityStatus(
                            requestedDestination = payload.destination,
                            launchedDestination = outcome.destination,
                            requested = true,
                            launched = true,
                            launchFence = requireNotNull(record.launch).launchFence,
                        )
                        record.launch = requireNotNull(record.launch).copy(
                            launched = true,
                            launchedSettingsDestination = outcome.destination,
                        )
                        record.settingsActivity = status
                        record.updatedUnixMs = maxOf(record.updatedUnixMs, now)
                    }
                }
                is AndroidActivityRequestLaunchOutcome.Completed -> {
                    if (outcomeMatches(record.intent, outcome.outcome)) {
                        terminalizeOutcomeLocked(record, outcome.outcome, now)
                    } else {
                        terminalizeLaunchFailureLocked(record, LAUNCH_RESULT_FAILURE, now)
                    }
                }
                is AndroidActivityRequestLaunchOutcome.Failed ->
                    terminalizeLaunchFailureLocked(record, outcome.failure, now)
            }
        }
    }

    private fun matchCallbackLocked(
        callbackFence: AndroidActivityCallbackFence,
        expectedKind: AndroidActivityRequestKind?,
        now: Long,
    ): CallbackMatch {
        if (closed) return CallbackMatch.Rejected(AndroidActivityRequestCallbackRejection.BrokerClosed)
        val activity = attachedActivity
            ?: return CallbackMatch.Rejected(AndroidActivityRequestCallbackRejection.NoAttachedActivity)
        if (activity.generation != callbackFence.activityGeneration) {
            return CallbackMatch.Rejected(AndroidActivityRequestCallbackRejection.StaleActivityGeneration)
        }
        val record = records[callbackFence.ref.logicalID]
            ?: return CallbackMatch.Rejected(AndroidActivityRequestCallbackRejection.NoMatchingRequest)
        if (record.intent.ref != callbackFence.ref || record.launch?.callbackFence != callbackFence) {
            return CallbackMatch.Rejected(AndroidActivityRequestCallbackRejection.CallbackFenceMismatch)
        }
        if (record.state != AndroidActivityRequestState.Pending) {
            return CallbackMatch.Rejected(terminalRejection(record))
        }
        if (now >= record.intent.ref.expiresUnixMs) {
            terminalizeExpiredLocked(record, now)
            return CallbackMatch.Rejected(AndroidActivityRequestCallbackRejection.RequestExpired)
        }
        if (!requireNotNull(record.launch).launched) {
            return CallbackMatch.Rejected(AndroidActivityRequestCallbackRejection.CallbackFenceMismatch)
        }
        if (expectedKind != null && record.intent.kind != expectedKind) {
            return CallbackMatch.Rejected(AndroidActivityRequestCallbackRejection.ResultKindMismatch)
        }
        return CallbackMatch.Record(record)
    }

    private fun matchDiagnosticsWriteClaimLocked(
        claim: AndroidDiagnosticsExportWriteClaim,
        now: Long,
    ): DiagnosticsWriteClaimMatch {
        if (closed) {
            return DiagnosticsWriteClaimMatch.Rejected(
                AndroidActivityRequestCallbackRejection.BrokerClosed,
            )
        }
        val record = records[claim.ref.logicalID]
            ?: return DiagnosticsWriteClaimMatch.Rejected(
                AndroidActivityRequestCallbackRejection.NoMatchingRequest,
            )
        if (record.intent.ref != claim.ref) {
            return DiagnosticsWriteClaimMatch.Rejected(
                AndroidActivityRequestCallbackRejection.CallbackFenceMismatch,
            )
        }
        if (record.state != AndroidActivityRequestState.Pending) {
            return DiagnosticsWriteClaimMatch.Rejected(terminalRejection(record))
        }
        if (record.diagnosticsWriteClaim !== claim) {
            return DiagnosticsWriteClaimMatch.Rejected(
                AndroidActivityRequestCallbackRejection.CallbackFenceMismatch,
            )
        }
        if (now >= record.intent.ref.expiresUnixMs) {
            terminalizeExpiredLocked(record, now)
            return DiagnosticsWriteClaimMatch.Rejected(
                AndroidActivityRequestCallbackRejection.RequestExpired,
            )
        }
        return DiagnosticsWriteClaimMatch.Record(record)
    }

    private fun matchProfileFileReadClaimLocked(
        claim: AndroidProfileFileReadClaim,
        now: Long,
    ): ProfileFileReadClaimMatch {
        if (closed) {
            return ProfileFileReadClaimMatch.Rejected(
                AndroidActivityRequestCallbackRejection.BrokerClosed,
            )
        }
        val record = records[claim.ref.logicalID]
            ?: return ProfileFileReadClaimMatch.Rejected(
                AndroidActivityRequestCallbackRejection.NoMatchingRequest,
            )
        if (record.intent.ref != claim.ref) {
            return ProfileFileReadClaimMatch.Rejected(
                AndroidActivityRequestCallbackRejection.CallbackFenceMismatch,
            )
        }
        if (record.state != AndroidActivityRequestState.Pending) {
            return ProfileFileReadClaimMatch.Rejected(terminalRejection(record))
        }
        if (record.profileFileReadClaim !== claim) {
            return ProfileFileReadClaimMatch.Rejected(
                AndroidActivityRequestCallbackRejection.CallbackFenceMismatch,
            )
        }
        if (now >= record.intent.ref.expiresUnixMs) {
            terminalizeExpiredLocked(record, now)
            return ProfileFileReadClaimMatch.Rejected(
                AndroidActivityRequestCallbackRejection.RequestExpired,
            )
        }
        return ProfileFileReadClaimMatch.Record(record)
    }

    private fun expireDueLocked(now: Long) {
        records.values
            .filter { record ->
                record.state == AndroidActivityRequestState.Pending &&
                    now >= record.intent.ref.expiresUnixMs
            }
            .forEach { record -> terminalizeExpiredLocked(record, now) }
        records.values
            .filter { record ->
                record.state != AndroidActivityRequestState.Pending &&
                    now >= requireNotNull(record.reclaimAtUnixMs) {
                        "terminal Activity request omitted its reclamation deadline"
                    }
            }
            .toList()
            .forEach(::removeRecordLocked)
    }

    private fun evictReclaimableLocked(now: Long) {
        if (records.size < capacity) return
        val reclaimable = records.values
            .filter { record ->
                record.state != AndroidActivityRequestState.Pending &&
                    record.intent.ref.expiresUnixMs <= now
            }
            .sortedWith(
                compareBy<Record> { record -> record.terminalUnixMs ?: Long.MAX_VALUE }
                    .thenBy { record -> record.intent.ref.logicalID },
            )
        for (record in reclaimable) {
            if (records.size < capacity) return
            removeRecordLocked(record)
        }
    }

    private fun terminalizeExpiredLocked(record: Record, now: Long) {
        terminalizeOutcomeLocked(
            record,
            AndroidActivityRequestTerminalOutcome.Expired(record.intent.ref.expiresUnixMs),
            now,
        )
    }

    private fun terminalizeOutcomeLocked(
        record: Record,
        outcome: AndroidActivityRequestTerminalOutcome,
        now: Long,
    ) {
        check(record.state == AndroidActivityRequestState.Pending) {
            "Activity request terminal outcome was rebound"
        }
        val effectiveOutcome = if (
            outcome !is AndroidActivityRequestTerminalOutcome.Expired &&
            now >= record.intent.ref.expiresUnixMs
        ) {
            AndroidActivityRequestTerminalOutcome.Expired(record.intent.ref.expiresUnixMs)
        } else {
            outcome
        }
        record.state = when (effectiveOutcome) {
            is AndroidActivityRequestTerminalOutcome.Cancelled -> AndroidActivityRequestState.Cancelled
            is AndroidActivityRequestTerminalOutcome.Expired -> AndroidActivityRequestState.Expired
            else -> AndroidActivityRequestState.Completed
        }
        record.terminalOutcome = effectiveOutcome
        record.terminalFailure = null
        record.updatedUnixMs = maxOf(record.updatedUnixMs, now)
        record.terminalUnixMs = record.updatedUnixMs
        record.reclaimAtUnixMs = if (effectiveOutcome is AndroidActivityRequestTerminalOutcome.Expired) {
            saturatedAdd(
                record.updatedUnixMs,
                AndroidActivityRequestLimits.EXPIRED_RECEIPT_RETENTION_MS,
            )
        } else {
            record.intent.ref.expiresUnixMs
        }
        clearPendingLocked(record)
    }

    private fun terminalizeFailureLocked(
        record: Record,
        failure: AndroidActivityRequestFailure,
        now: Long,
    ) {
        if (record.state != AndroidActivityRequestState.Pending) return
        if (now >= record.intent.ref.expiresUnixMs) {
            terminalizeExpiredLocked(record, now)
            return
        }
        record.state = AndroidActivityRequestState.Failed
        record.terminalOutcome = null
        record.terminalFailure = failure
        record.updatedUnixMs = maxOf(record.updatedUnixMs, now)
        record.terminalUnixMs = record.updatedUnixMs
        record.reclaimAtUnixMs = record.intent.ref.expiresUnixMs
        clearPendingLocked(record)
    }

    private fun terminalizeLaunchFailureLocked(
        record: Record,
        failure: AndroidActivityRequestFailure,
        now: Long,
    ) {
        if (
            record.intent.kind == AndroidActivityRequestKind.PlatformSettings &&
            record.settingsActivity == null
        ) {
            val payload = record.intent.payload as AndroidActivityRequestPayload.OpenPlatformSettings
            val launch = requireNotNull(record.launch) {
                "settings launch failure has no Activity fence"
            }
            record.settingsActivity = AndroidSettingsActivityStatus(
                requestedDestination = payload.destination,
                launchedDestination = null,
                requested = true,
                launched = false,
                launchFence = launch.launchFence,
            )
        }
        terminalizeFailureLocked(record, failure, now)
    }

    private fun clearPendingLocked(record: Record) {
        if (pendingOwners[record.intent.kind] == record.intent.ref.logicalID) {
            pendingOwners.remove(record.intent.kind)
        }
        record.clearSensitiveDiagnosticsBytes()
    }

    private fun removeRecordLocked(
        record: Record,
        force: Boolean = false,
    ) {
        if (records[record.intent.ref.logicalID] !== record) return
        if (record.admissionReplyPending && !force) {
            record.reclaimDeferred = true
            return
        }
        records.remove(record.intent.ref.logicalID)
        if (pendingOwners[record.intent.kind] == record.intent.ref.logicalID) {
            pendingOwners.remove(record.intent.kind)
        }
        record.timeoutTask?.cancel()
        record.timeoutTask = null
        record.clearSensitiveDiagnosticsBytes()
        // Drop immutable OP211 content even if this Record remains on the current stack briefly.
        record.terminalOutcome = null
        record.terminalFailure = null
        record.settingsActivity = null
    }

    private fun outcomeMatches(
        intent: AndroidActivityRequestIntent,
        outcome: AndroidActivityRequestTerminalOutcome,
    ): Boolean = when (outcome) {
        is AndroidActivityRequestTerminalOutcome.NotificationPermission ->
            intent.kind == AndroidActivityRequestKind.NotificationPermission
        is AndroidActivityRequestTerminalOutcome.PlatformSettings -> false
        is AndroidActivityRequestTerminalOutcome.DiagnosticsExport -> false
        is AndroidActivityRequestTerminalOutcome.ProfileFile -> false
        is AndroidActivityRequestTerminalOutcome.Cancelled -> true
        is AndroidActivityRequestTerminalOutcome.Expired -> false
    }

    private fun allowedSettingsDestination(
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

    private fun terminalRejection(record: Record): AndroidActivityRequestCallbackRejection =
        if (record.state == AndroidActivityRequestState.Expired) {
            AndroidActivityRequestCallbackRejection.RequestExpired
        } else {
            AndroidActivityRequestCallbackRejection.RequestAlreadyTerminal
        }

    private fun kindTtlLimitMs(kind: AndroidActivityRequestKind): Long = when (kind) {
        AndroidActivityRequestKind.NotificationPermission,
        AndroidActivityRequestKind.PlatformSettings,
        -> INTERACTIVE_REQUEST_TTL_MS
        AndroidActivityRequestKind.DiagnosticsExport -> AndroidActivityRequestLimits.DIAGNOSTICS_EXPORT_TTL_MS
        AndroidActivityRequestKind.ProfileFilePicker -> FILE_PICKER_REQUEST_TTL_MS
    }

    private fun Record.receipt(replayed: Boolean): AndroidActivityRequestReceipt =
        AndroidActivityRequestReceipt(
            ref = intent.ref,
            state = state,
            replayed = replayed,
            updatedUnixMs = updatedUnixMs,
            terminalUnixMs = terminalUnixMs,
            terminalOutcome = terminalOutcome,
            terminalFailure = terminalFailure,
            settingsActivity = settingsActivity,
            diagnosticsExportProgress = diagnosticsExport?.progress(),
        )

    private fun rejected(
        failure: AndroidActivityRequestFailure,
    ): AndroidActivityRequestBeginResult.Rejected = AndroidActivityRequestBeginResult.Rejected(failure)

    private fun callbackRejected(
        reason: AndroidActivityRequestCallbackRejection,
    ): AndroidActivityRequestCallbackResult.Rejected = AndroidActivityRequestCallbackResult.Rejected(reason)

    private fun now(): Long = clock.nowUnixMs().also { value ->
        check(value > 0) { "Activity request broker clock returned a non-positive time" }
    }

    private data class AttachedActivity(
        val generation: Long,
        val resumeSequence: Long,
        val launcher: AndroidActivityRequestLauncher,
    )

    private data class LaunchOwnership(
        val callbackFence: AndroidActivityCallbackFence,
        val launchFence: AndroidActivityResumeFence,
        val launched: Boolean = false,
        val launchedSettingsDestination: AndroidActivityBrokerSettingsDestination? = null,
    )

    private data class PreparedLaunch(
        val launcher: AndroidActivityRequestLauncher,
        val request: AndroidActivityRequestLaunch,
    )

    private data class AttachWork(
        val pendingIDs: List<String>,
        val launchIDs: List<String>,
    )

    private class Record(
        val intent: AndroidActivityRequestIntent,
        var state: AndroidActivityRequestState,
        var updatedUnixMs: Long,
        var terminalUnixMs: Long? = null,
        var terminalOutcome: AndroidActivityRequestTerminalOutcome? = null,
        var terminalFailure: AndroidActivityRequestFailure? = null,
        var settingsActivity: AndroidSettingsActivityStatus? = null,
        var launch: LaunchOwnership? = null,
        var timeoutTask: AndroidActivityRequestScheduledTask? = null,
        var reclaimAtUnixMs: Long? = null,
        var reclaimAfterAdmissionReply: Boolean = false,
        var admissionReplyPending: Boolean = true,
        var reclaimDeferred: Boolean = false,
        val diagnosticsExport: DiagnosticsExportUpload? = null,
        var diagnosticsWriteClaim: AndroidDiagnosticsExportWriteClaim? = null,
        var profileFileReadClaim: AndroidProfileFileReadClaim? = null,
    ) {
        fun isLaunchReady(): Boolean =
            diagnosticsExport?.progress()?.ready ?: true

        fun hasClaimedActivityCallback(): Boolean =
            diagnosticsWriteClaim != null || profileFileReadClaim != null

        fun nextRetentionDeadlineUnixMs(): Long = when (state) {
            AndroidActivityRequestState.Pending -> intent.ref.expiresUnixMs
            else -> requireNotNull(reclaimAtUnixMs) {
                "terminal Activity request omitted its reclamation deadline"
            }
        }

        fun clearSensitiveDiagnosticsBytes() {
            diagnosticsExport?.clearSensitiveBytes()
            diagnosticsWriteClaim?.clearSensitiveBytes()
            diagnosticsWriteClaim = null
            profileFileReadClaim = null
        }
    }

    private class DiagnosticsExportUpload(
        val manifest: AndroidActivityDiagnosticsExportManifest,
    ) {
        private val accepted = mutableMapOf<Int, AcceptedDiagnosticsChunk>()
        private var bytesReceived = 0L
        private var verifiedContent: ByteArray? = null

        fun accept(chunk: AndroidActivityDiagnosticsExportChunk): DiagnosticsChunkAcceptance {
            if (chunk.index !in 0 until manifest.chunkCount) {
                return DiagnosticsChunkAcceptance.Invalid
            }
            val incoming = chunk.copyBytes()
            val previous = accepted[chunk.index]
            if (previous != null) {
                val replayed = previous.size == incoming.size &&
                    previous.sha256 == chunk.dataSha256 &&
                    (previous.bytes == null || previous.bytes.contentEquals(incoming))
                incoming.fill(0)
                return if (replayed) {
                    DiagnosticsChunkAcceptance.Replayed
                } else {
                    DiagnosticsChunkAcceptance.Conflict
                }
            }
            val nextBytesReceived = bytesReceived + incoming.size
            if (nextBytesReceived > manifest.contentSizeBytes) {
                incoming.fill(0)
                return DiagnosticsChunkAcceptance.Invalid
            }
            accepted[chunk.index] = AcceptedDiagnosticsChunk(
                size = incoming.size,
                sha256 = chunk.dataSha256,
                bytes = incoming,
            )
            bytesReceived = nextBytesReceived
            if (accepted.size != manifest.chunkCount) {
                return DiagnosticsChunkAcceptance.Accepted
            }
            if (bytesReceived != manifest.contentSizeBytes) {
                return DiagnosticsChunkAcceptance.AggregateMismatch
            }
            val aggregate = ByteArray(manifest.contentSizeBytes.toInt())
            var offset = 0
            for (index in 0 until manifest.chunkCount) {
                val acceptedChunk = accepted[index]
                    ?: run {
                        aggregate.fill(0)
                        return DiagnosticsChunkAcceptance.AggregateMismatch
                    }
                val bytes = acceptedChunk.bytes
                    ?: run {
                        aggregate.fill(0)
                        return DiagnosticsChunkAcceptance.AggregateMismatch
                    }
                bytes.copyInto(aggregate, destinationOffset = offset)
                offset += bytes.size
            }
            if (
                offset != aggregate.size ||
                AndroidActivityDiagnosticsExportChunk.sha256Fingerprint(aggregate) != manifest.contentSha256
            ) {
                aggregate.fill(0)
                return DiagnosticsChunkAcceptance.AggregateMismatch
            }
            verifiedContent = aggregate
            accepted.values.forEach { acceptedChunk ->
                acceptedChunk.bytes?.fill(0)
                acceptedChunk.bytes = null
            }
            return DiagnosticsChunkAcceptance.Accepted
        }

        fun matchesAcceptedChunk(chunk: AndroidActivityDiagnosticsExportChunk): Boolean {
            val previous = accepted[chunk.index] ?: return false
            val incoming = chunk.copyBytes()
            return try {
                previous.size == incoming.size &&
                    previous.sha256 == chunk.dataSha256 &&
                    (previous.bytes == null || previous.bytes.contentEquals(incoming))
            } finally {
                incoming.fill(0)
            }
        }

        fun progress(): AndroidDiagnosticsExportProgress = AndroidDiagnosticsExportProgress(
            manifest = manifest,
            chunksReceived = accepted.size,
            bytesReceived = bytesReceived,
        )

        fun takeVerifiedContent(): ByteArray? = verifiedContent.also {
            verifiedContent = null
        }

        fun sensitiveByteCount(): Long =
            (verifiedContent?.size ?: 0).toLong() +
                accepted.values.sumOf { chunk -> chunk.bytes?.size?.toLong() ?: 0L }

        fun clearSensitiveBytes() {
            verifiedContent?.fill(0)
            verifiedContent = null
            accepted.values.forEach { chunk ->
                chunk.bytes?.fill(0)
                chunk.bytes = null
            }
        }
    }

    private data class AcceptedDiagnosticsChunk(
        val size: Int,
        val sha256: String,
        var bytes: ByteArray?,
    )

    private enum class DiagnosticsChunkAcceptance {
        Accepted,
        Replayed,
        Conflict,
        Invalid,
        AggregateMismatch,
    }

    private sealed interface CallbackMatch {
        data class Record(val record: AndroidActivityRequestBroker.Record) : CallbackMatch
        data class Rejected(val reason: AndroidActivityRequestCallbackRejection) : CallbackMatch
    }

    private sealed interface DiagnosticsWriteClaimMatch {
        data class Record(val record: AndroidActivityRequestBroker.Record) : DiagnosticsWriteClaimMatch
        data class Rejected(
            val reason: AndroidActivityRequestCallbackRejection,
        ) : DiagnosticsWriteClaimMatch
    }

    private sealed interface ProfileFileReadClaimMatch {
        data class Record(val record: AndroidActivityRequestBroker.Record) : ProfileFileReadClaimMatch
        data class Rejected(
            val reason: AndroidActivityRequestCallbackRejection,
        ) : ProfileFileReadClaimMatch
    }

    private companion object {
        const val DEFAULT_CAPACITY = 64
        const val INTERACTIVE_REQUEST_TTL_MS = AndroidActivityRequestLimits.INTERACTIVE_TTL_MS
        const val FILE_PICKER_REQUEST_TTL_MS = AndroidActivityRequestLimits.PROFILE_FILE_TTL_MS
        const val DEFAULT_MAX_REQUEST_TTL_MS = FILE_PICKER_REQUEST_TTL_MS

        fun saturatedAdd(value: Long, increment: Long): Long =
            if (increment > 0 && value > Long.MAX_VALUE - increment) Long.MAX_VALUE else value + increment

        val CLOSED_FAILURE = AndroidActivityRequestFailure(
            "ACTIVITY_BROKER_CLOSED",
            "Activity request broker is closed",
            retryable = false,
        )
        val FUTURE_REF_FAILURE = AndroidActivityRequestFailure(
            "ACTIVITY_REF_IN_FUTURE",
            "Activity request creation time is in the future",
            retryable = false,
        )
        val EXPIRED_REF_FAILURE = AndroidActivityRequestFailure(
            "ACTIVITY_REF_EXPIRED",
            "Activity request ref has expired",
            retryable = false,
        )
        val TTL_FAILURE = AndroidActivityRequestFailure(
            "ACTIVITY_TTL_EXCEEDED",
            "Activity request TTL exceeds the broker limit",
            retryable = false,
        )
        val CAPACITY_FAILURE = AndroidActivityRequestFailure(
            "ACTIVITY_CAPACITY_EXCEEDED",
            "Activity request broker capacity is exhausted",
            retryable = true,
        )
        val SCHEDULER_FAILURE = AndroidActivityRequestFailure(
            "ACTIVITY_SCHEDULER_FAILED",
            "Activity request timeout could not be scheduled",
            retryable = true,
        )
        val LAUNCH_SEQUENCE_FAILURE = AndroidActivityRequestFailure(
            "ACTIVITY_LAUNCH_EXHAUSTED",
            "Activity request launch sequence is exhausted",
            retryable = false,
        )
        val LAUNCH_RESULT_FAILURE = AndroidActivityRequestFailure(
            "ACTIVITY_LAUNCH_INVALID",
            "Activity request launcher returned an incompatible result",
            retryable = true,
        )
        val RESULT_PAYLOAD_FAILURE = AndroidActivityRequestFailure(
            "ACTIVITY_RESULT_MISMATCH",
            "Activity result differs from the immutable request payload",
            retryable = false,
        )
        val EXPORT_CHUNK_REQUIRED_FAILURE = AndroidActivityRequestFailure(
            "DIAGNOSTICS_EXPORT_CHUNK_REQUIRED",
            "diagnostics export begin requires its first chunk",
            retryable = false,
        )
        val EXPORT_FIRST_CHUNK_FAILURE = AndroidActivityRequestFailure(
            "DIAGNOSTICS_EXPORT_FIRST_CHUNK_INVALID",
            "diagnostics export first chunk index must be zero",
            retryable = false,
        )
        val EXPORT_CHUNK_INVALID_FAILURE = AndroidActivityRequestFailure(
            "DIAGNOSTICS_EXPORT_CHUNK_INVALID",
            "diagnostics export chunk is outside its immutable manifest",
            retryable = false,
        )
        val EXPORT_CHUNK_CONFLICT_FAILURE = AndroidActivityRequestFailure(
            "DIAGNOSTICS_EXPORT_CHUNK_CONFLICT",
            "diagnostics export chunk index was rebound to different bytes",
            retryable = false,
        )
        val EXPORT_AGGREGATE_FAILURE = AndroidActivityRequestFailure(
            "DIAGNOSTICS_EXPORT_AGGREGATE_MISMATCH",
            "diagnostics export chunks differ from the immutable manifest",
            retryable = false,
        )
        val EXPORT_WRITE_CLAIM_EXHAUSTED_FAILURE = AndroidActivityRequestFailure(
            "DIAGNOSTICS_EXPORT_CLAIM_EXHAUSTED",
            "diagnostics export write claim sequence is exhausted",
            retryable = false,
        )
        val EXPORT_DESTINATION_FAILURE = AndroidActivityRequestFailure(
            "DIAGNOSTICS_EXPORT_DESTINATION_INVALID",
            "diagnostics export destination URI is invalid",
            retryable = false,
        )
        val EXPORT_FILE_NAME_UNSAFE_FAILURE = AndroidActivityRequestFailure(
            "DIAGNOSTICS_EXPORT_FILE_NAME_UNSAFE",
            "diagnostics export provider returned no safe document name",
            retryable = false,
        )
        val PROFILE_READ_CLAIM_EXHAUSTED_FAILURE = AndroidActivityRequestFailure(
            "PROFILE_FILE_CLAIM_EXHAUSTED",
            "profile file read claim sequence is exhausted",
            retryable = false,
        )
        val PROFILE_SOURCE_FAILURE = AndroidActivityRequestFailure(
            "PROFILE_FILE_SOURCE_INVALID",
            "profile file source URI is invalid",
            retryable = false,
        )
    }
}

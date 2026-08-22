package app.netpilot.android

import app.netpilot.contract.v1.ProfileContentLease
import java.io.File
import java.io.FileInputStream
import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import java.util.concurrent.atomic.AtomicBoolean

/** Pure domain operation IDs for Activity-owned control requests. */
internal enum class AndroidActivityRequestOperation(
    val number: Int,
) {
    EnsureNotificationPermission(207),
    OpenPlatformSettings(208),
    ExportDiagnostics(210),
    PickProfileFile(211),
}

/** One typed source of truth for Activity-request lifetime and OP211 read bounds. */
internal object AndroidActivityRequestLimits {
    const val INTERACTIVE_TTL_MS = 120L * 1_000
    // SAF document selection is independent of permission/settings interaction.
    const val DIAGNOSTICS_EXPORT_TTL_MS = 300L * 1_000
    const val PROFILE_FILE_TTL_MS = 300L * 1_000
    const val EXPIRED_RECEIPT_RETENTION_MS = 30L * 1_000
    const val PROFILE_FILE_READ_TIMEOUT_MS = 30L * 1_000
    const val MAX_PROFILE_FILE_READ_TIMEOUT_MS = 60L * 1_000
}

internal enum class AndroidActivityRequestKind {
    NotificationPermission,
    PlatformSettings,
    DiagnosticsExport,
    ProfileFilePicker,
}

/**
 * Stable process-broker identity. The logical ID repeats the immutable operation and time fence so
 * a transport cannot rebind either field while retaining the same idempotency key.
 */
internal data class AndroidActivityRequestRef(
    val logicalID: String,
    val operation: AndroidActivityRequestOperation,
    val payloadFingerprint: String,
    val createdUnixMs: Long,
    val expiresUnixMs: Long,
) {
    init {
        require(createdUnixMs > 0) { "Activity request creation time must be positive" }
        require(expiresUnixMs > createdUnixMs) { "Activity request expiry must follow creation" }
        require(PAYLOAD_FINGERPRINT.matches(payloadFingerprint)) {
            "Activity request payload fingerprint is not canonical SHA-256"
        }
        val match = requireNotNull(LOGICAL_ID.matchEntire(logicalID)) {
            "Activity request logical ID is not canonical"
        }
        require(match.groupValues[1].toInt() == operation.number) {
            "Activity request logical ID operation differs from its typed operation"
        }
        require(match.groupValues[2].toLongOrNull() == createdUnixMs) {
            "Activity request logical ID creation time differs from its ref"
        }
        require(match.groupValues[3].toLongOrNull() == expiresUnixMs) {
            "Activity request logical ID expiry differs from its ref"
        }
        require(match.groupValues[4].any { character -> character != '0' }) {
            "Activity request logical ID nonce is all zero"
        }
    }

    private companion object {
        val LOGICAL_ID =
            Regex("^a1:(207|208|210|211):([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})$")
        val PAYLOAD_FINGERPRINT = Regex("^sha256:[0-9a-f]{64}$")
    }
}

internal enum class AndroidActivityBrokerSettingsDestination(
    val canonicalSymbol: String,
) {
    ApplicationDetails("SETTINGS_DESTINATION_APPLICATION_DETAILS"),
    General("SETTINGS_DESTINATION_GENERAL"),
    BatteryOptimization("SETTINGS_DESTINATION_BATTERY_OPTIMIZATION"),
}

/**
 * The immutable manifest name is only the system picker's suggestion. ACTION_CREATE_DOCUMENT lets
 * the user rename it, so authoritative completion accepts any safe provider basename verbatim.
 */
internal object AndroidDiagnosticsExportDocumentNamePolicy {
    fun accepts(actualFileName: String): Boolean = isSafeDocumentName(actualFileName)

    fun isSafeDocumentName(value: String): Boolean =
        value.isNotBlank() &&
            value == value.trim() &&
            value != "." &&
            value != ".." &&
            value.toByteArray(Charsets.UTF_8).size <= MAX_FILE_NAME_UTF8_BYTES &&
            value.none(Char::isISOControl) &&
            UNSAFE_DOCUMENT_NAME.none { character -> character in value }

    private const val MAX_FILE_NAME_UTF8_BYTES = 255
    private val UNSAFE_DOCUMENT_NAME =
        setOf('\\', '/', ':', '*', '?', '"', '<', '>', '|')
}

/** Only an exact Android content-scheme callback may own an OP210 document write. */
internal object AndroidDiagnosticsExportDestinationUriPolicy {
    fun accepts(value: String): Boolean =
        value.isNotBlank() &&
            value == value.trim() &&
            value.length <= MAX_DESTINATION_URI_LENGTH &&
            value.none(Char::isISOControl) &&
            value.startsWith(CONTENT_URI_SCHEME_PREFIX)

    fun matchesCallback(
        callbackURI: String,
        callbackScheme: String?,
        claimedURI: String,
    ): Boolean =
        callbackScheme == CONTENT_URI_SCHEME &&
            callbackURI == claimedURI &&
            accepts(callbackURI)

    const val CONTENT_URI_SCHEME = "content"
    private const val CONTENT_URI_SCHEME_PREFIX = "$CONTENT_URI_SCHEME:"
    private const val MAX_DESTINATION_URI_LENGTH = 4_096
}

/**
 * Immutable OP210 upload manifest. [fileName] is the requested picker suggestion; authoritative
 * completion uses the provider DISPLAY_NAME carried by AndroidDiagnosticsExportDocumentWriteReceipt.
 */
internal data class AndroidActivityDiagnosticsExportManifest(
    val fileName: String,
    val mediaType: String,
    val contentSizeBytes: Long,
    val contentSha256: String,
    val chunkCount: Int,
) {
    init {
        require(AndroidDiagnosticsExportDocumentNamePolicy.isSafeDocumentName(fileName)) {
            "diagnostics export file name is invalid"
        }
        require(mediaType == MEDIA_TYPE_UTF8_TEXT) {
            "diagnostics export media type is unsupported"
        }
        require(contentSizeBytes in 1..MAX_CONTENT_BYTES) {
            "diagnostics export content size is outside the broker limit"
        }
        require(CONTENT_SHA256.matches(contentSha256)) {
            "diagnostics export content hash is not canonical SHA-256"
        }
        require(chunkCount in 1..MAX_CHUNKS) {
            "diagnostics export chunk count is outside the broker limit"
        }
        require(chunkCount.toLong() <= contentSizeBytes) {
            "diagnostics export chunk count exceeds its non-empty content size"
        }
    }

    companion object {
        const val MAX_CONTENT_BYTES = 4L * 1_024 * 1_024
        const val MAX_CHUNKS = 128
        const val MEDIA_TYPE_UTF8_TEXT = "text/plain; charset=utf-8"
        private val CONTENT_SHA256 = Regex("^sha256:[0-9a-f]{64}$")
    }
}

/** One immutable upload chunk. The broker copies its bytes before accepting ownership. */
internal class AndroidActivityDiagnosticsExportChunk(
    val index: Int,
    data: ByteArray,
    val dataSha256: String,
) {
    private var sensitiveData: ByteArray? = data.copyOf()

    init {
        require(index >= 0) { "diagnostics export chunk index is negative" }
        require(data.isNotEmpty() && data.size <= MAX_CHUNK_BYTES) {
            "diagnostics export chunk is outside the broker limit"
        }
        require(dataSha256 == sha256Fingerprint(data)) {
            "diagnostics export chunk hash differs from its bytes"
        }
    }

    val byteCount: Int
        get() = sensitiveData?.size ?: 0

    internal fun copyBytes(): ByteArray = requireNotNull(sensitiveData) {
        "diagnostics export chunk bytes were already cleared"
    }.copyOf()

    internal fun clearSensitiveBytes() {
        sensitiveData?.fill(0)
        sensitiveData = null
    }

    companion object {
        const val MAX_CHUNK_BYTES = 48 * 1_024

        fun sha256Fingerprint(bytes: ByteArray): String =
            "sha256:" + MessageDigest.getInstance("SHA-256")
                .digest(bytes)
                .toLowercaseHex()
    }
}

internal data class AndroidDiagnosticsExportProgress(
    val manifest: AndroidActivityDiagnosticsExportManifest,
    val chunksReceived: Int,
    val bytesReceived: Long,
) {
    init {
        require(chunksReceived in 0..manifest.chunkCount) {
            "diagnostics export received chunk count is invalid"
        }
        require(bytesReceived in 0..manifest.contentSizeBytes) {
            "diagnostics export received byte count is invalid"
        }
        require((chunksReceived == 0) == (bytesReceived == 0L)) {
            "diagnostics export received chunk and byte progress disagree"
        }
    }

    val ready: Boolean
        get() = chunksReceived == manifest.chunkCount && bytesReceived == manifest.contentSizeBytes
}

/**
 * Process-owned phase-two write claim. Content never enters a Bundle, file, preference, or receipt.
 * The broker retains this object while pending so expiry/close can zero the source and any active
 * worker lease. A worker may acquire the content only once.
 */
internal class AndroidDiagnosticsExportWriteClaim internal constructor(
    val token: Long,
    val ref: AndroidActivityRequestRef,
    val manifest: AndroidActivityDiagnosticsExportManifest,
    val destinationURI: String,
    content: ByteArray,
) {
    private val lock = Any()
    private var sensitiveContent: ByteArray? = content
    private val leaseIssued = AtomicBoolean(false)
    private val activeLeases = mutableSetOf<ByteArray>()

    init {
        require(token > 0) { "diagnostics export write claim token is not positive" }
        require(ref.operation == AndroidActivityRequestOperation.ExportDiagnostics) {
            "diagnostics export write claim has the wrong operation"
        }
        require(AndroidDiagnosticsExportDestinationUriPolicy.accepts(destinationURI)) {
            "diagnostics export destination URI is invalid"
        }
        require(content.size.toLong() == manifest.contentSizeBytes) {
            "diagnostics export write claim size differs from its manifest"
        }
        require(AndroidActivityDiagnosticsExportChunk.sha256Fingerprint(content) == manifest.contentSha256) {
            "diagnostics export write claim hash differs from its manifest"
        }
    }

    internal fun acquireContentLease(): AndroidDiagnosticsExportContentLease? = synchronized(lock) {
        if (!leaseIssued.compareAndSet(false, true)) return@synchronized null
        val copy = sensitiveContent?.copyOf() ?: return@synchronized null
        activeLeases += copy
        AndroidDiagnosticsExportContentLease(copy) { bytes ->
            synchronized(lock) {
                activeLeases.remove(bytes)
                bytes.fill(0)
            }
        }
    }

    internal fun clearSensitiveBytes() {
        synchronized(lock) {
            sensitiveContent?.fill(0)
            sensitiveContent = null
            activeLeases.forEach { bytes -> bytes.fill(0) }
            activeLeases.clear()
        }
    }

}

internal class AndroidDiagnosticsExportContentLease internal constructor(
    val bytes: ByteArray,
    private val release: (ByteArray) -> Unit,
) : AutoCloseable {
    private val closed = AtomicBoolean(false)

    override fun close() {
        if (closed.compareAndSet(false, true)) release(bytes)
    }
}

/** Process-owned OP211 phase-two claim. It contains only URI identity, never file content. */
internal class AndroidProfileFileReadClaim internal constructor(
    val token: Long,
    val ref: AndroidActivityRequestRef,
    val sourceURI: String,
) {
    init {
        require(token > 0) { "profile file read claim token is not positive" }
        require(ref.operation == AndroidActivityRequestOperation.PickProfileFile) {
            "profile file read claim has the wrong operation"
        }
        require(
            sourceURI.isNotBlank() &&
                sourceURI == sourceURI.trim() &&
                sourceURI.length <= MAX_SOURCE_URI_LENGTH &&
                sourceURI.none(Char::isISOControl),
        ) { "profile file source URI is invalid" }
    }

    private companion object {
        const val MAX_SOURCE_URI_LENGTH = 4_096
    }
}

internal sealed interface AndroidActivityRequestPayload {
    val operation: AndroidActivityRequestOperation
    val kind: AndroidActivityRequestKind

    data object EnsureNotificationPermission : AndroidActivityRequestPayload {
        override val operation = AndroidActivityRequestOperation.EnsureNotificationPermission
        override val kind = AndroidActivityRequestKind.NotificationPermission
    }

    data class OpenPlatformSettings(
        val destination: AndroidActivityBrokerSettingsDestination,
    ) : AndroidActivityRequestPayload {
        override val operation = AndroidActivityRequestOperation.OpenPlatformSettings
        override val kind = AndroidActivityRequestKind.PlatformSettings
    }

    data class ExportDiagnostics(
        val manifest: AndroidActivityDiagnosticsExportManifest,
    ) : AndroidActivityRequestPayload {
        override val operation = AndroidActivityRequestOperation.ExportDiagnostics
        override val kind = AndroidActivityRequestKind.DiagnosticsExport
    }

    data object PickProfileFile : AndroidActivityRequestPayload {
        override val operation = AndroidActivityRequestOperation.PickProfileFile
        override val kind = AndroidActivityRequestKind.ProfileFilePicker
    }
}

/** The same canonical payload shape used by the ActivityRequestRef contract fixtures. */
internal object AndroidActivityRequestPayloadCanonicalizer {
    fun canonicalJSON(payload: AndroidActivityRequestPayload): String = when (payload) {
        AndroidActivityRequestPayload.EnsureNotificationPermission,
        AndroidActivityRequestPayload.PickProfileFile,
        -> "{}"

        is AndroidActivityRequestPayload.OpenPlatformSettings ->
            "{\"destination\":${jsonString(payload.destination.canonicalSymbol)}}"

        is AndroidActivityRequestPayload.ExportDiagnostics -> payload.manifest.let { manifest ->
            buildString {
                append("{\"chunk_count\":").append(manifest.chunkCount)
                append(",\"content_sha256\":").append(jsonString(manifest.contentSha256))
                append(",\"content_size_bytes\":").append(manifest.contentSizeBytes)
                append(",\"file_name\":").append(jsonString(manifest.fileName))
                append(",\"media_type\":").append(jsonString(manifest.mediaType))
                append('}')
            }
        }
    }

    fun fingerprint(payload: AndroidActivityRequestPayload): String =
        "sha256:" + MessageDigest.getInstance("SHA-256")
            .digest(canonicalJSON(payload).toByteArray(StandardCharsets.UTF_8))
            .toLowercaseHex()

    private fun jsonString(value: String): String = buildString(value.length + 2) {
        append('"')
        var index = 0
        while (index < value.length) {
            val character = value[index]
            when (character) {
                '"' -> append("\\\"")
                '\\' -> append("\\\\")
                '\b' -> append("\\b")
                '\u000c' -> append("\\f")
                '\n' -> append("\\n")
                '\r' -> append("\\r")
                '\t' -> append("\\t")
                '<' -> append("\\u003c")
                '>' -> append("\\u003e")
                '&' -> append("\\u0026")
                '\u2028' -> append("\\u2028")
                '\u2029' -> append("\\u2029")
                else -> when {
                    character.code < 0x20 ->
                        append("\\u00${character.code.toString(16).padStart(2, '0')}")
                    character.isHighSurrogate() -> {
                        val low = value.getOrNull(index + 1)
                        if (low?.isLowSurrogate() == true) {
                            append(character).append(low)
                            index += 1
                        } else {
                            append('\uFFFD')
                        }
                    }
                    character.isLowSurrogate() -> append('\uFFFD')
                    else -> append(character)
                }
            }
            index += 1
        }
        append('"')
    }
}

internal data class AndroidActivityRequestIntent(
    val ref: AndroidActivityRequestRef,
    val payload: AndroidActivityRequestPayload,
) {
    init {
        require(ref.operation == payload.operation) {
            "Activity request ref operation differs from its typed payload"
        }
        require(ref.payloadFingerprint == AndroidActivityRequestPayloadCanonicalizer.fingerprint(payload)) {
            "Activity request ref fingerprint differs from its immutable payload"
        }
    }

    val kind: AndroidActivityRequestKind
        get() = payload.kind
}

internal enum class AndroidActivityRequestState {
    Pending,
    Completed,
    Cancelled,
    Expired,
    Failed,
}

internal data class AndroidActivityResumeFence(
    val activityGeneration: Long,
    val resumeSequence: Long,
) {
    init {
        require(activityGeneration > 0) { "Activity generation must be positive" }
        require(resumeSequence >= 0) { "Activity resume sequence is negative" }
    }
}

internal fun AndroidActivityResumeFence.isStrictlyNewerThan(
    previous: AndroidActivityResumeFence,
): Boolean =
    activityGeneration > previous.activityGeneration ||
        activityGeneration == previous.activityGeneration && resumeSequence > previous.resumeSequence

internal data class AndroidActivityCallbackFence(
    val ref: AndroidActivityRequestRef,
    val activityGeneration: Long,
    val launchSequence: Long,
) {
    init {
        require(activityGeneration > 0) { "Activity callback generation must be positive" }
        require(launchSequence > 0) { "Activity launch sequence must be positive" }
    }
}

internal data class AndroidSettingsActivityStatus(
    val requestedDestination: AndroidActivityBrokerSettingsDestination,
    val launchedDestination: AndroidActivityBrokerSettingsDestination?,
    val requested: Boolean,
    val launched: Boolean,
    val launchFence: AndroidActivityResumeFence,
    val resumedFence: AndroidActivityResumeFence? = null,
) {
    init {
        require(requested) { "settings activity status was not requested" }
        require(launched == (launchedDestination != null)) {
            "settings activity launch flag differs from its destination"
        }
        resumedFence?.let { resumed ->
            require(launched) { "settings activity resumed without a launch" }
            require(resumed.isStrictlyNewerThan(launchFence)) {
                "settings activity resume fence did not advance"
            }
        }
    }
}

internal data class AndroidNotificationPermissionActivityResult(
    val granted: Boolean,
    val required: Boolean,
    val requested: Boolean,
    val permanentlyDenied: Boolean = false,
) {
    init {
        require(!permanentlyDenied || (!granted && required && requested)) {
            "notification permission permanent denial is inconsistent"
        }
    }
}

internal data class AndroidDiagnosticsExportActivityResult(
    val fileName: String,
    val destinationURI: String,
    val bytesWritten: Long,
    val contentSha256: String,
) {
    init {
        require(fileName.isNotBlank() && destinationURI.isNotBlank()) {
            "diagnostics export result identity is empty"
        }
        require(bytesWritten > 0) { "diagnostics export wrote no bytes" }
        require(Regex("^sha256:[0-9a-f]{64}$").matches(contentSha256)) {
            "diagnostics export result hash is not canonical SHA-256"
        }
    }
}

/**
 * Private Host-side file produced by the system document reader.
 *
 * The body never crosses the Activity broker or Flutter platform channel. The uploader consumes
 * this file through bounded OP125 chunks and closes it on every terminal path.
 */
internal data class AndroidStagedProfileFileActivityResult(
    val sourceName: String,
    val stagedFile: File,
    val contentSizeBytes: Long,
    val contentSha256: String,
) : AutoCloseable {
    init {
        require(isValidProfileSourceName(sourceName)) {
            "picked profile source name is invalid"
        }
        require(
            stagedFile.isAbsolute &&
                stagedFile.isFile &&
                stagedFile.canonicalFile == stagedFile.absoluteFile,
        ) {
            "picked profile staging file is not a private regular file"
        }
        require(contentSizeBytes in 1..MAX_CONTENT_BYTES.toLong()) {
            "picked profile content is outside the broker limit"
        }
        require(stagedFile.length() == contentSizeBytes) {
            "picked profile byte count differs from its staging file"
        }
        require(Regex("^sha256:[0-9a-f]{64}$").matches(contentSha256)) {
            "picked profile hash is not canonical SHA-256"
        }
        require(sha256File(stagedFile) == contentSha256) {
            "picked profile hash differs from its staging file"
        }
    }

    override fun close() {
        runCatching {
            if (stagedFile.exists()) stagedFile.delete()
        }
    }

    companion object {
        // File transport accepts portable configuration backups. YAML import
        // and compilation continue to enforce Core's independent 1 MiB limit.
        const val MAX_CONTENT_BYTES = 4 * 1_024 * 1_024
        const val MAX_SOURCE_NAME_BYTES = 255
    }
}

internal data class AndroidPickedProfileFileActivityResult(
    val sourceName: String,
    val contentLease: ProfileContentLease,
) {
    init {
        val descriptor = contentLease.descriptor
        require(
            isValidProfileSourceName(sourceName),
        ) { "picked profile source name is invalid" }
        require(
            contentLease.hasOpaqueToken() &&
                contentLease.opaqueToken.isNotBlank() &&
                contentLease.opaqueToken == contentLease.opaqueToken.trim() &&
                contentLease.opaqueToken.length <= MAX_PROFILE_CONTENT_TOKEN_LENGTH &&
                contentLease.hasDescriptor() &&
                descriptor.hasContentSizeBytes() &&
                descriptor.contentSizeBytes in
                1..AndroidStagedProfileFileActivityResult.MAX_CONTENT_BYTES.toLong() &&
                descriptor.hasContentSha256() &&
                Regex("^sha256:[0-9a-f]{64}$").matches(descriptor.contentSha256) &&
                contentLease.hasCreatedUnixMs() &&
                contentLease.hasExpiresUnixMs() &&
                contentLease.createdUnixMs > 0 &&
                contentLease.expiresUnixMs > contentLease.createdUnixMs &&
                contentLease.expiresUnixMs - contentLease.createdUnixMs <=
                MAX_PROFILE_CONTENT_LEASE_MS
        ) { "picked profile content lease is invalid" }
    }

    private companion object {
        const val MAX_PROFILE_CONTENT_TOKEN_LENGTH = 256
        const val MAX_PROFILE_CONTENT_LEASE_MS = 30L * 60L * 1_000L
    }
}

private val UNSAFE_PROFILE_SOURCE_NAME_CHARACTERS =
    setOf('/', '\\', ':', '*', '?', '"', '<', '>', '|')

private fun isValidProfileSourceName(sourceName: String): Boolean {
    val encoded = sourceName.toByteArray(StandardCharsets.UTF_8)
    return try {
        sourceName.isNotBlank() &&
            sourceName == sourceName.trim() &&
            encoded.size <= AndroidStagedProfileFileActivityResult.MAX_SOURCE_NAME_BYTES &&
            sourceName.none(Char::isISOControl) &&
            sourceName.none { character -> character in UNSAFE_PROFILE_SOURCE_NAME_CHARACTERS }
    } finally {
        encoded.fill(0)
    }
}

private fun sha256File(file: File): String {
    val digest = MessageDigest.getInstance("SHA-256")
    val buffer = ByteArray(48 * 1_024)
    try {
        FileInputStream(file).use { input ->
            while (true) {
                val read = input.read(buffer)
                if (read < 0) break
                if (read > 0) digest.update(buffer, 0, read)
            }
        }
        val hash = digest.digest()
        return try {
            "sha256:" + hash.toLowercaseHex()
        } finally {
            hash.fill(0)
        }
    } finally {
        buffer.fill(0)
    }
}

internal sealed interface AndroidActivityRequestTerminalOutcome {
    data class NotificationPermission(
        val status: AndroidNotificationPermissionActivityResult,
    ) : AndroidActivityRequestTerminalOutcome

    data class PlatformSettings(
        val activity: AndroidSettingsActivityStatus,
    ) : AndroidActivityRequestTerminalOutcome

    data class DiagnosticsExport(
        val result: AndroidDiagnosticsExportActivityResult,
    ) : AndroidActivityRequestTerminalOutcome

    data class ProfileFile(
        val result: AndroidPickedProfileFileActivityResult,
    ) : AndroidActivityRequestTerminalOutcome

    data class Cancelled(
        val reason: String,
    ) : AndroidActivityRequestTerminalOutcome {
        init {
            require(reason.isNotBlank() && reason == reason.trim() && reason.length <= 256) {
                "Activity request cancellation reason is invalid"
            }
        }
    }

    data class Expired(
        val expiredUnixMs: Long,
    ) : AndroidActivityRequestTerminalOutcome {
        init {
            require(expiredUnixMs > 0) { "Activity request expiration time must be positive" }
        }
    }
}

internal data class AndroidActivityRequestFailure(
    val code: String,
    val message: String,
    val retryable: Boolean,
) {
    init {
        require(Regex("^[A-Z][A-Z0-9_]{2,63}$").matches(code)) {
            "Activity request failure code is not canonical"
        }
        require(message.isNotBlank() && message == message.trim() && message.length <= 512) {
            "Activity request failure message is invalid"
        }
    }
}

internal data class AndroidActivityRequestReceipt(
    val ref: AndroidActivityRequestRef,
    val state: AndroidActivityRequestState,
    val replayed: Boolean,
    val updatedUnixMs: Long,
    val terminalUnixMs: Long? = null,
    val terminalOutcome: AndroidActivityRequestTerminalOutcome? = null,
    val terminalFailure: AndroidActivityRequestFailure? = null,
    val settingsActivity: AndroidSettingsActivityStatus? = null,
    val diagnosticsExportProgress: AndroidDiagnosticsExportProgress? = null,
) {
    init {
        require(updatedUnixMs >= ref.createdUnixMs) { "Activity request receipt predates its ref" }
        when (state) {
            AndroidActivityRequestState.Pending -> require(
                terminalUnixMs == null &&
                    terminalOutcome == null &&
                    terminalFailure == null &&
                    updatedUnixMs < ref.expiresUnixMs,
            ) { "pending Activity request contains terminal or expired evidence" }

            AndroidActivityRequestState.Completed -> require(
                terminalUnixMs != null &&
                    terminalOutcome != null &&
                    terminalOutcome !is AndroidActivityRequestTerminalOutcome.Cancelled &&
                    terminalOutcome !is AndroidActivityRequestTerminalOutcome.Expired &&
                    terminalFailure == null,
            ) { "completed Activity request lacks completion evidence" }

            AndroidActivityRequestState.Cancelled -> require(
                terminalUnixMs != null &&
                    terminalOutcome is AndroidActivityRequestTerminalOutcome.Cancelled &&
                    terminalFailure == null,
            ) { "cancelled Activity request lacks cancellation evidence" }

            AndroidActivityRequestState.Expired -> require(
                terminalUnixMs != null &&
                    terminalOutcome is AndroidActivityRequestTerminalOutcome.Expired &&
                    terminalOutcome.expiredUnixMs == ref.expiresUnixMs &&
                    terminalUnixMs >= ref.expiresUnixMs &&
                    terminalFailure == null,
            ) { "expired Activity request lacks expiration evidence" }

            AndroidActivityRequestState.Failed -> require(
                terminalUnixMs != null && terminalOutcome == null && terminalFailure != null,
            ) { "failed Activity request lacks structured failure evidence" }
        }
        terminalUnixMs?.let { terminal ->
            require(terminal == updatedUnixMs) { "Activity request terminal and update times differ" }
            if (state != AndroidActivityRequestState.Expired) {
                require(terminal < ref.expiresUnixMs) {
                    "non-expired Activity request terminal time reached its expiry"
                }
            }
        }
        if (ref.operation == AndroidActivityRequestOperation.ExportDiagnostics) {
            require(diagnosticsExportProgress != null) {
                "diagnostics export receipt omitted upload progress"
            }
        } else {
            require(diagnosticsExportProgress == null) {
                "non-export Activity request contains diagnostics upload progress"
            }
        }
    }
}

internal sealed interface AndroidActivityRequestBeginResult {
    data class Accepted(val receipt: AndroidActivityRequestReceipt) : AndroidActivityRequestBeginResult
    data class Busy(
        val kind: AndroidActivityRequestKind,
        val owner: AndroidActivityRequestReceipt,
    ) : AndroidActivityRequestBeginResult
    data class Conflict(val existing: AndroidActivityRequestReceipt) : AndroidActivityRequestBeginResult
    data class Rejected(val failure: AndroidActivityRequestFailure) : AndroidActivityRequestBeginResult
}

internal sealed interface AndroidActivityRequestQueryResult {
    data class Found(val receipt: AndroidActivityRequestReceipt) : AndroidActivityRequestQueryResult
    data object NotFound : AndroidActivityRequestQueryResult
    data class Conflict(val existing: AndroidActivityRequestReceipt) : AndroidActivityRequestQueryResult
}

internal sealed interface AndroidActivityRequestCallbackResult {
    data class Applied(val receipt: AndroidActivityRequestReceipt) : AndroidActivityRequestCallbackResult
    data class Rejected(val reason: AndroidActivityRequestCallbackRejection) : AndroidActivityRequestCallbackResult
}

internal enum class AndroidActivityRequestCallbackRejection {
    BrokerClosed,
    NoAttachedActivity,
    StaleActivityGeneration,
    StaleResumeFence,
    NoMatchingRequest,
    CallbackFenceMismatch,
    RequestAlreadyTerminal,
    RequestExpired,
    ResultKindMismatch,
    ResultPayloadMismatch,
    UploadNotReady,
    CallbackAlreadyClaimed,
}

internal sealed interface AndroidActivityRequestActivityResult {
    data class Cancelled(
        val reason: String = "user_cancelled",
    ) : AndroidActivityRequestActivityResult

    data class Failed(
        val failure: AndroidActivityRequestFailure,
    ) : AndroidActivityRequestActivityResult
}

internal sealed interface AndroidDiagnosticsExportWriteClaimResult {
    data class Claimed(
        val claim: AndroidDiagnosticsExportWriteClaim,
        val receipt: AndroidActivityRequestReceipt,
    ) : AndroidDiagnosticsExportWriteClaimResult

    data class Terminalized(
        val receipt: AndroidActivityRequestReceipt,
    ) : AndroidDiagnosticsExportWriteClaimResult

    data class Rejected(
        val reason: AndroidActivityRequestCallbackRejection,
    ) : AndroidDiagnosticsExportWriteClaimResult
}

internal sealed interface AndroidProfileFileReadClaimResult {
    data class Claimed(
        val claim: AndroidProfileFileReadClaim,
        val receipt: AndroidActivityRequestReceipt,
    ) : AndroidProfileFileReadClaimResult

    data class Terminalized(
        val receipt: AndroidActivityRequestReceipt,
    ) : AndroidProfileFileReadClaimResult

    data class Rejected(
        val reason: AndroidActivityRequestCallbackRejection,
    ) : AndroidProfileFileReadClaimResult
}

internal data class AndroidActivityRequestLaunch(
    val intent: AndroidActivityRequestIntent,
    val callbackFence: AndroidActivityCallbackFence,
    val launchFence: AndroidActivityResumeFence,
)

internal sealed interface AndroidActivityRequestLaunchOutcome {
    data object Launched : AndroidActivityRequestLaunchOutcome
    data class SettingsLaunched(
        val destination: AndroidActivityBrokerSettingsDestination,
    ) : AndroidActivityRequestLaunchOutcome
    data class Completed(
        val outcome: AndroidActivityRequestTerminalOutcome,
    ) : AndroidActivityRequestLaunchOutcome
    data class Failed(
        val failure: AndroidActivityRequestFailure,
    ) : AndroidActivityRequestLaunchOutcome
}

internal fun interface AndroidActivityRequestLauncher {
    fun launch(request: AndroidActivityRequestLaunch): AndroidActivityRequestLaunchOutcome
}

internal fun interface AndroidActivityRequestClock {
    fun nowUnixMs(): Long
}

internal fun interface AndroidActivityRequestScheduledTask {
    fun cancel()
}

internal fun interface AndroidActivityRequestScheduler {
    fun schedule(delayMs: Long, action: () -> Unit): AndroidActivityRequestScheduledTask
}

internal sealed interface AndroidActivityRequestAttachResult {
    data class Attached(
        val activityGeneration: Long,
        val receipts: List<AndroidActivityRequestReceipt>,
        val callbackOwners: List<AndroidActivityCallbackFence>,
    ) : AndroidActivityRequestAttachResult
    data class Rejected(val reason: AndroidActivityRequestAttachRejection) : AndroidActivityRequestAttachResult
}

internal enum class AndroidActivityRequestAttachRejection {
    BrokerClosed,
    InvalidGeneration,
    StaleGeneration,
}

package app.netpilot.android

import android.content.ContentUris
import android.content.ContentValues
import android.content.Context
import android.media.MediaScannerConnection
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.os.SystemClock
import android.provider.DocumentsContract
import android.provider.MediaStore
import android.provider.OpenableColumns
import android.system.Os
import java.io.File
import java.io.FileNotFoundException
import java.security.MessageDigest
import java.util.UUID
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicReference

internal data class FullPhysicalUiPublishedDocument(
    val uri: Uri,
    val displayName: String,
)

internal data class FullPhysicalUiExportBaseline(
    val requestedFileName: String,
    val mediaStoreVersion: String,
    val mediaStoreGeneration: Long,
    val mediaStoreCreationFenceKind: String,
)

internal data class FullPhysicalUiVerifiedExportDocument(
    val mediaStoreUri: Uri,
    val cleanupUri: Uri,
    val displayName: String,
    val mediaStoreVolumeName: String,
    val mediaStoreRowID: Long,
    val mediaStoreGenerationAdded: Long,
    val mediaStoreCreationFenceKind: String,
    val exactCallbackRowQueryCount: Int,
)

internal data class FullPhysicalUiExportCleanupResult(
    val obligationCountBefore: Int,
    val attemptStateBefore: String,
    val attemptStateAfter: String,
    val bindingState: String,
    val rawMediaDeltaCount: Int,
    val verifiedMediaDeltaCount: Int,
    val deletedCount: Int,
    val alreadyAbsentCount: Int,
    val callbackToMediaUriBound: Boolean,
    val callbackUriUnavailableAfterDelete: Boolean,
)

/** Owns every public Downloads artifact created solely for the physical UI gate. */
internal object FullPhysicalUiFixtureDocuments {
    const val DISPLAY_NAME_PREFIX = "netpilot-full-ui-"
    private const val EXPORT_DISPLAY_NAME_PREFIX = "netpilot-diagnostics-"
    private const val EXPORT_DISPLAY_NAME_SUFFIX = ".txt"
    private const val EXPORT_PROVIDER_TEXT_PLAIN_SUFFIX = ".plain"
    const val EXPORT_NAME_NORMALIZATION_EXACT = "exact_manifest"
    const val EXPORT_NAME_NORMALIZATION_TEXT_PLAIN_SUBTYPE =
        "text_plain_mime_subtype"
    const val EXPORT_CLEANUP_BINDING_NONE = "none"
    const val EXPORT_CLEANUP_BINDING_BOUND = "bound_callback_media_uri"
    const val EXPORT_CLEANUP_BINDING_BOUND_ALREADY_ABSENT = "bound_already_absent"
    const val EXPORT_ATTEMPT_STATE_NOT_ATTEMPTED = "not_attempted"
    const val EXPORT_ATTEMPT_STATE_ACTIVE = "active"
    const val EXPORT_ATTEMPT_STATE_COMPLETED = "completed"
    private const val EXPORT_CALLBACK_UNAVAILABLE_TIMEOUT_MS = 15_000L
    private const val EXPORT_CALLBACK_UNAVAILABLE_POLL_INTERVAL_MS = 100L
    private const val TRACKING_PREFERENCES = "netpilot_full_physical_ui_documents"
    private const val LEGACY_TRACKED_EXPORT_NAMES = "tracked_export_names"
    private const val TRACKED_EXPORT_URIS = "tracked_export_uris"
    private const val EXPORT_OBLIGATION_REQUESTED_NAME = "export_obligation_requested_name"
    private const val EXPORT_OBLIGATION_MEDIASTORE_VERSION =
        "export_obligation_mediastore_version"
    private const val EXPORT_OBLIGATION_GENERATION = "export_obligation_generation"
    private const val EXPORT_OBLIGATION_CREATION_FENCE_KIND =
        "export_obligation_creation_fence_kind"
    private const val EXPORT_OBLIGATION_EXPECTED_BYTES = "export_obligation_expected_bytes"
    private const val EXPORT_OBLIGATION_EXPECTED_SHA256 = "export_obligation_expected_sha256"
    private const val EXPORT_OBLIGATION_CALLBACK_URI = "export_obligation_callback_uri"
    private const val EXPORT_OBLIGATION_MEDIASTORE_URI = "export_obligation_mediastore_uri"
    private const val EXPORT_OBLIGATION_MEDIASTORE_VOLUME =
        "export_obligation_mediastore_volume"
    private const val EXPORT_OBLIGATION_MEDIASTORE_ROW_ID =
        "export_obligation_mediastore_row_id"
    private const val EXPORT_OBLIGATION_MEDIASTORE_GENERATION_ADDED =
        "export_obligation_mediastore_generation_added"
    private const val EXPORT_OBLIGATION_EXACT_ROW_QUERY_COUNT =
        "export_obligation_exact_row_query_count"
    private const val EXPORT_OBLIGATION_ACTUAL_NAME = "export_obligation_actual_name"
    private const val EXPORT_ATTEMPT_STATE = "export_attempt_state"
    private val relativePath = "${Environment.DIRECTORY_DOWNLOADS}/"
    private val unsafeFileName =
        Regex("[\\\\/:*?\"<>|\\r\\n\\t\\u0000-\\u001f\\u007f-\\u009f]")
    private const val DOWNLOADS_DOCUMENTS_AUTHORITY =
        "com.android.providers.downloads.documents"
    private val DOWNLOADS_CREATED_DOCUMENT_ID = Regex("[1-9][0-9]*")
    const val CREATION_FENCE_GENERATION_ADDED = "generation_added"
    const val CREATION_FENCE_ROW_ID_AFTER_MAX_BASELINE = "row_id_after_max_baseline"

    fun publish(
        context: Context,
        content: CharArray,
    ): FullPhysicalUiPublishedDocument {
        val displayName =
            "$DISPLAY_NAME_PREFIX" +
                "${UUID.randomUUID().toString().replace("-", "").take(20)}.yaml"
        val values = ContentValues().apply {
            put(MediaStore.MediaColumns.DISPLAY_NAME, displayName)
            put(MediaStore.MediaColumns.MIME_TYPE, "application/x-yaml")
            put(MediaStore.MediaColumns.RELATIVE_PATH, relativePath)
            put(MediaStore.MediaColumns.IS_PENDING, 1)
        }
        val uri = context.contentResolver.insert(
            MediaStore.Downloads.EXTERNAL_CONTENT_URI,
            values,
        ) ?: throw AssertionError("MediaStore refused the private YAML test document")
        try {
            context.contentResolver.openOutputStream(uri, "w")?.bufferedWriter(Charsets.UTF_8)
                ?.use { writer ->
                    writer.write(content)
                    writer.flush()
                } ?: throw AssertionError("MediaStore YAML document could not be opened")
            val completed = ContentValues().apply {
                put(MediaStore.MediaColumns.IS_PENDING, 0)
            }
            check(
                context.contentResolver.update(uri, completed, null, null) == 1,
            ) { "MediaStore did not publish the private YAML document" }
            val columns = arrayOf(
                MediaStore.MediaColumns.DISPLAY_NAME, MediaStore.MediaColumns.SIZE,
                MediaStore.MediaColumns.RELATIVE_PATH, MediaStore.MediaColumns.IS_PENDING,
            )
            val actualName = requireNotNull(context.contentResolver.query(uri, columns, null, null, null)).use { row ->
                check(row.count == 1 && row.moveToFirst())
                check(row.getLong(1) > 0 && row.getString(2) == relativePath && row.getInt(3) == 0)
                row.getString(0).also {
                    check(it == displayName) { "published fixture display name differs from its unique YAML filename" }
                }
            }
            return FullPhysicalUiPublishedDocument(uri = uri, displayName = actualName)
        } catch (failure: Throwable) {
            runCatching {
                deleteExactAndConfirm(context, uri)
            }.exceptionOrNull()?.let(failure::addSuppressed)
            throw failure
        }
    }

    fun deleteExactAndConfirm(
        context: Context,
        uri: Uri,
    ) {
        val deleted = context.contentResolver.delete(uri, null, null)
        check(deleted == 1) {
            "private gate document delete count=$deleted uri=$uri"
        }
        check(!documentExists(context, uri)) {
            "private gate document still exists after exact delete: $uri"
        }
    }

    fun deleteIfPresentAndConfirm(
        context: Context,
        uri: Uri,
    ): Boolean {
        val deleted = context.contentResolver.delete(uri, null, null)
        check(deleted == 0 || deleted == 1) {
            "tracked gate document delete count=$deleted uri=$uri"
        }
        check(!documentExists(context, uri)) {
            "tracked gate document still exists after recovery delete: $uri"
        }
        return deleted == 1
    }

    fun registerExportUri(
        context: Context,
        fileName: String,
        uri: Uri,
    ) {
        requireSafeProviderFileName(fileName)
        check(documentDisplayName(context, uri) == fileName) {
            "refusing to track an export URI whose display name differs from its receipt: $uri"
        }
        val uris = trackedValues(context, TRACKED_EXPORT_URIS).apply {
            add(uri.toString())
        }
        check(
            trackingPreferences(context)
                .edit()
                .putStringSet(TRACKED_EXPORT_URIS, uris)
                .commit(),
        ) { "could not persist the physical UI export URI" }
    }

    fun forgetExport(
        context: Context,
        fileName: String,
        uri: Uri,
    ) {
        requireSafeProviderFileName(fileName)
        val uris = trackedValues(context, TRACKED_EXPORT_URIS).apply {
            remove(uri.toString())
        }
        check(
            trackingPreferences(context)
                .edit()
                .putStringSet(TRACKED_EXPORT_URIS, uris)
                .commit(),
        ) { "could not clear the completed physical UI export tracking record" }
    }

    fun cleanupTrackedExportDocuments(context: Context): Int {
        var deleted = 0
        trackedValues(context, TRACKED_EXPORT_URIS).forEach { rawUri ->
            val uri = Uri.parse(rawUri)
            if (
                Build.VERSION.SDK_INT == Build.VERSION_CODES.Q &&
                uri.authority == DOWNLOADS_DOCUMENTS_AUTHORITY
            ) {
                if (trackedDocumentAccessible(context, uri)) {
                    check(DocumentsContract.deleteDocument(context.contentResolver, uri)) {
                        "tracked API 29 callback document rejected exact cleanup"
                    }
                    check(awaitCallbackUriInaccessibleAfterDelete(context, uri)) {
                        "tracked API 29 callback remained accessible after exact cleanup"
                    }
                    deleted += 1
                }
            } else if (deleteIfPresentAndConfirm(context, uri)) {
                deleted += 1
            }
        }
        check(
            trackingPreferences(context)
                .edit()
                // Older gates stored names and could delete unrelated same-name user files.
                // Discard that unsafe metadata without ever resolving or deleting by name.
                .remove(LEGACY_TRACKED_EXPORT_NAMES)
                .remove(TRACKED_EXPORT_URIS)
                .commit(),
        ) { "could not clear physical UI export cleanup tracking" }
        return deleted
    }

    fun remainingTrackedExportDocumentCount(context: Context): Int {
        return trackedValues(context, TRACKED_EXPORT_URIS)
            .map(Uri::parse)
            .filter { uri -> trackedDocumentAccessible(context, uri) }
            .distinctBy(Uri::toString)
            .size
    }

    fun deleteVerifiedExportAndConfirm(
        context: Context,
        verified: FullPhysicalUiVerifiedExportDocument,
    ) {
        if (Build.VERSION.SDK_INT == Build.VERSION_CODES.Q) {
            check(DocumentsContract.deleteDocument(context.contentResolver, verified.cleanupUri)) {
                "reference API 29 verified callback document rejected exact delete"
            }
            check(awaitCallbackUriInaccessibleAfterDelete(context, verified.cleanupUri)) {
                "reference API 29 verified callback remained accessible after exact delete"
            }
        } else {
            deleteExactAndConfirm(context, verified.mediaStoreUri)
        }
    }

    fun cleanupGateDocuments(context: Context): Int {
        val ids = gateDocumentIDs(context)
        ids.forEach { id ->
            deleteExactAndConfirm(
                context,
                ContentUris.withAppendedId(
                    MediaStore.Downloads.EXTERNAL_CONTENT_URI,
                    id,
                ),
            )
        }
        check(remainingGateDocumentCount(context) == 0) {
            "private gate documents remain after cleanup"
        }
        return ids.size
    }

    fun remainingGateDocumentCount(context: Context): Int =
        gateDocumentIDs(context).size

    private fun gateDocumentIDs(context: Context): List<Long> {
        val projection = arrayOf(MediaStore.MediaColumns._ID)
        val selection =
            "${MediaStore.MediaColumns.DISPLAY_NAME} LIKE ? AND " +
                "${MediaStore.MediaColumns.RELATIVE_PATH} LIKE ?"
        val arguments = arrayOf(
            "$DISPLAY_NAME_PREFIX%.yaml",
            "$relativePath%",
        )
        val cursor = requireNotNull(
            context.contentResolver.query(
                MediaStore.Downloads.EXTERNAL_CONTENT_URI,
                projection,
                selection,
                arguments,
                null,
            ),
        ) { "MediaStore returned no cursor while querying private gate documents" }
        return cursor.use {
            val idColumn = it.getColumnIndexOrThrow(MediaStore.MediaColumns._ID)
            buildList {
                while (it.moveToNext()) add(it.getLong(idColumn))
            }
        }
    }

    private fun documentExists(
        context: Context,
        uri: Uri,
    ): Boolean =
        context.contentResolver.query(
            uri,
            arrayOf(OpenableColumns.DISPLAY_NAME),
            null,
            null,
            null,
        )?.use { cursor -> cursor.moveToFirst() } ?: false

    private fun trackedDocumentAccessible(
        context: Context,
        uri: Uri,
    ): Boolean = try {
        documentExists(context, uri)
    } catch (_: FileNotFoundException) {
        false
    } catch (_: SecurityException) {
        false
    }

    fun captureExportBaseline(
        context: Context,
        requestedFileName: String,
    ): FullPhysicalUiExportBaseline {
        requireExportFileName(requestedFileName)
        return FullPhysicalUiExportBaseline(
            requestedFileName = requestedFileName,
            mediaStoreVersion = MediaStore.getVersion(
                context,
                MediaStore.VOLUME_EXTERNAL_PRIMARY,
            ),
            mediaStoreGeneration = currentMediaStoreCreationFence(context),
            mediaStoreCreationFenceKind = mediaStoreCreationFenceKind(),
        )
    }

    private fun mediaStoreCreationFenceKind(): String =
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            CREATION_FENCE_GENERATION_ADDED
        } else {
            CREATION_FENCE_ROW_ID_AFTER_MAX_BASELINE
        }

    private fun mediaStoreCreationSequenceColumn(): String =
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            MediaStore.MediaColumns.GENERATION_ADDED
        } else {
            MediaStore.MediaColumns._ID
        }

    private fun currentMediaStoreCreationFence(context: Context): Long {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            return MediaStore.getGeneration(
                context,
                MediaStore.VOLUME_EXTERNAL_PRIMARY,
            )
        }
        check(Build.VERSION.SDK_INT == Build.VERSION_CODES.Q) {
            "pre-R diagnostics export fencing is only audited for reference API 29"
        }
        val displayName =
            "$DISPLAY_NAME_PREFIX" +
                "fence-${UUID.randomUUID().toString().replace("-", "").take(20)}.yaml"
        val values = ContentValues().apply {
            put(MediaStore.MediaColumns.DISPLAY_NAME, displayName)
            put(MediaStore.MediaColumns.MIME_TYPE, "application/x-yaml")
            put(MediaStore.MediaColumns.RELATIVE_PATH, relativePath)
            put(MediaStore.MediaColumns.IS_PENDING, 1)
        }
        val fenceUri = context.contentResolver.insert(
            MediaStore.Downloads.EXTERNAL_CONTENT_URI,
            values,
        ) ?: throw AssertionError("MediaStore refused the API 29 row-id fence document")
        val fenceID = ContentUris.parseId(fenceUri)
        check(fenceID > 0) { "MediaStore returned an invalid API 29 row-id fence" }
        try {
            return fenceID
        } finally {
            deleteExactAndConfirm(context, fenceUri)
        }
    }

    fun registerExportCleanupObligation(
        context: Context,
        baseline: FullPhysicalUiExportBaseline,
        expectedBytes: Long,
        expectedSha256: String,
    ) {
        require(expectedBytes > 0 && expectedSha256.matches(Regex("^sha256:[0-9a-f]{64}$"))) {
            "invalid immutable OP210 evidence for export cleanup obligation"
        }
        check(remainingExportCleanupObligationCount(context) == 0) {
            "an earlier diagnostics export cleanup obligation is still active"
        }
        check(exportAttemptState(context) == EXPORT_ATTEMPT_STATE_NOT_ATTEMPTED) {
            "the dedicated full UI gate permits exactly one diagnostics export attempt"
        }
        check(
            trackingPreferences(context).edit()
                .putString(EXPORT_ATTEMPT_STATE, EXPORT_ATTEMPT_STATE_ACTIVE)
                .putString(EXPORT_OBLIGATION_REQUESTED_NAME, baseline.requestedFileName)
                .putString(EXPORT_OBLIGATION_MEDIASTORE_VERSION, baseline.mediaStoreVersion)
                .putLong(EXPORT_OBLIGATION_GENERATION, baseline.mediaStoreGeneration)
                .putString(
                    EXPORT_OBLIGATION_CREATION_FENCE_KIND,
                    baseline.mediaStoreCreationFenceKind,
                )
                .putLong(EXPORT_OBLIGATION_EXPECTED_BYTES, expectedBytes)
                .putString(EXPORT_OBLIGATION_EXPECTED_SHA256, expectedSha256)
                .remove(EXPORT_OBLIGATION_CALLBACK_URI)
                .remove(EXPORT_OBLIGATION_MEDIASTORE_URI)
                .remove(EXPORT_OBLIGATION_MEDIASTORE_VOLUME)
                .remove(EXPORT_OBLIGATION_MEDIASTORE_ROW_ID)
                .remove(EXPORT_OBLIGATION_MEDIASTORE_GENERATION_ADDED)
                .remove(EXPORT_OBLIGATION_EXACT_ROW_QUERY_COUNT)
                .remove(EXPORT_OBLIGATION_ACTUAL_NAME)
                .commit(),
        ) { "could not persist the diagnostics export cleanup obligation" }
    }

    fun bindExportCleanupObligation(
        context: Context,
        baseline: FullPhysicalUiExportBaseline,
        callbackUri: Uri,
        verified: FullPhysicalUiVerifiedExportDocument,
        expectedBytes: Long,
        expectedSha256: String,
    ) {
        val obligation = requireExportCleanupObligation(context)
        check(obligation.matches(baseline, expectedBytes, expectedSha256)) {
            "diagnostics export cleanup obligation differs from the exact callback document"
        }
        check(
            obligation.callbackUri == callbackUri &&
                obligation.actualDisplayName == null &&
                obligation.mediaStoreUri != null,
        ) {
            "diagnostics export callback checkpoint differs from the verified MediaStore row"
        }
        requireSafeProviderFileName(verified.displayName)
        val callbackMediaUri = resolveExactCallbackMediaStoreUri(
            context = context,
            baseline = baseline,
            callbackUri = callbackUri,
            expectedBytes = expectedBytes,
            expectedSha256 = expectedSha256,
        )
        if (Build.VERSION.SDK_INT == Build.VERSION_CODES.Q) {
            check(
                callbackMediaUri == verified.mediaStoreUri &&
                    obligation.mediaStoreUri == verified.mediaStoreUri &&
                    verified.cleanupUri == callbackUri,
            ) {
                "reference API 29 callback scanner binding changed before persistence"
            }
        } else {
            check(
                requireMediaStoreRowIdentity(context, callbackMediaUri) ==
                    requireMediaStoreRowIdentity(context, verified.mediaStoreUri),
            ) {
                "refusing to persist a diagnostics export binding that differs from the callback row"
            }
            check(
                requireMediaStoreRowIdentity(context, checkNotNull(obligation.mediaStoreUri)) ==
                    requireMediaStoreRowIdentity(context, verified.mediaStoreUri),
            ) {
                "persisted diagnostics export checkpoint differs from the verified callback row"
            }
        }
        check(
            obligation.mediaStoreVolumeName == verified.mediaStoreVolumeName &&
                obligation.mediaStoreRowID == verified.mediaStoreRowID &&
                obligation.mediaStoreGenerationAdded == verified.mediaStoreGenerationAdded &&
                obligation.mediaStoreCreationFenceKind ==
                verified.mediaStoreCreationFenceKind,
        ) {
            "persisted diagnostics export row identity or generation differs from verification"
        }
        check(documentDisplayName(context, verified.cleanupUri) == verified.displayName) {
            "refusing to persist a diagnostics export binding with a changed display name"
        }
        check(
            if (Build.VERSION.SDK_INT == Build.VERSION_CODES.Q) {
                verified.mediaStoreGenerationAdded > baseline.mediaStoreGeneration
            } else {
                requireDocumentCreationSequence(context, verified.mediaStoreUri) >
                    baseline.mediaStoreGeneration
            },
        ) {
            "refusing to persist a diagnostics export binding outside the generation fence"
        }
        check(
            documentMatches(
                context,
                verified.cleanupUri,
                expectedBytes,
                expectedSha256,
            ),
        ) {
            "refusing to persist a diagnostics export binding with changed OP210 bytes"
        }
        check(
            trackingPreferences(context).edit()
                .putString(EXPORT_OBLIGATION_CALLBACK_URI, callbackUri.toString())
                .putString(EXPORT_OBLIGATION_MEDIASTORE_URI, verified.mediaStoreUri.toString())
                .putString(EXPORT_OBLIGATION_ACTUAL_NAME, verified.displayName)
                .commit(),
        ) { "could not bind the diagnostics export cleanup obligation to MediaStore" }
    }

    fun recordExportCallbackCleanupObligation(
        context: Context,
        baseline: FullPhysicalUiExportBaseline,
        callbackUri: Uri,
        expectedBytes: Long,
        expectedSha256: String,
    ): Int {
        val obligation = requireExportCleanupObligation(context)
        check(obligation.matches(baseline, expectedBytes, expectedSha256)) {
            "diagnostics export cleanup obligation differs from the callback checkpoint"
        }
        check(
            obligation.callbackUri == null &&
                obligation.mediaStoreUri == null &&
                obligation.actualDisplayName == null,
        ) {
            "diagnostics export cleanup obligation already contains a callback checkpoint"
        }
        check(callbackUri.scheme == "content") {
            "refusing to persist a non-content diagnostics export callback URI"
        }
        check(
            MediaStore.getVersion(context, MediaStore.VOLUME_EXTERNAL_PRIMARY) ==
                baseline.mediaStoreVersion,
        ) {
            "MediaStore version changed before the exact diagnostics callback checkpoint"
        }
        check(
            trackingPreferences(context).edit()
                .putString(EXPORT_OBLIGATION_CALLBACK_URI, callbackUri.toString())
                .commit(),
        ) {
            "could not persist the exact diagnostics callback before MediaStore resolution"
        }
        val mediaStoreUri = resolveExactCallbackMediaStoreUri(
            context = context,
            baseline = baseline,
            callbackUri = callbackUri,
            expectedBytes = expectedBytes,
            expectedSha256 = expectedSha256,
        )
        check(mediaStoreUri.scheme == "content") {
            "refusing to persist a non-content diagnostics export MediaStore URI"
        }
        var checkpointPersisted = false
        val persistSnapshot: (ExactCallbackMediaStoreRowSnapshot) -> Unit = { snapshot ->
            check(
                trackingPreferences(context).edit()
                    .putString(EXPORT_OBLIGATION_CALLBACK_URI, callbackUri.toString())
                    .putString(EXPORT_OBLIGATION_MEDIASTORE_URI, mediaStoreUri.toString())
                    .putString(
                        EXPORT_OBLIGATION_MEDIASTORE_VOLUME,
                        snapshot.identity.volumeName,
                    )
                    .putLong(EXPORT_OBLIGATION_MEDIASTORE_ROW_ID, snapshot.identity.id)
                    .putLong(
                        EXPORT_OBLIGATION_MEDIASTORE_GENERATION_ADDED,
                        snapshot.generationAdded,
                    )
                    .remove(EXPORT_OBLIGATION_EXACT_ROW_QUERY_COUNT)
                    .remove(EXPORT_OBLIGATION_ACTUAL_NAME)
                    .commit(),
            ) {
                "could not persist the exact diagnostics callback MediaStore cleanup checkpoint"
            }
            checkpointPersisted = true
        }
        val published = if (Build.VERSION.SDK_INT == Build.VERSION_CODES.Q) {
            val snapshot = api29CallbackMediaStoreSnapshot(
                context = context,
                baseline = baseline,
                callbackUri = callbackUri,
                mediaStoreUri = mediaStoreUri,
            )
            persistSnapshot(snapshot)
            AwaitedExactCallbackMediaStoreRow(snapshot = snapshot, queryCount = 1)
        } else {
            awaitExactCallbackMediaStoreRow(
                context = context,
                baseline = baseline,
                mediaStoreUri = mediaStoreUri,
                onFirstVisibleRow = persistSnapshot,
            )
        }
        check(checkpointPersisted) {
            "exact diagnostics callback row published without a durable cleanup checkpoint"
        }
        check(
            trackingPreferences(context).edit()
                .putInt(EXPORT_OBLIGATION_EXACT_ROW_QUERY_COUNT, published.queryCount)
                .commit(),
        ) { "could not persist the exact diagnostics callback row query count" }
        return published.queryCount
    }

    fun completeExportCleanupObligation(context: Context) {
        val obligation = requireExportCleanupObligation(context)
        val exactMediaUri = requireNotNull(obligation.mediaStoreUri) {
            "cannot complete a diagnostics export cleanup obligation before exact binding"
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            check(exactMediaStoreRowUnavailable(context, exactMediaUri)) {
                "cannot complete a diagnostics export cleanup obligation while its exact row exists"
            }
        }
        obligation.callbackUri?.let { callbackUri ->
            check(awaitCallbackUriInaccessibleAfterDelete(context, callbackUri)) {
                "cannot complete a diagnostics export cleanup obligation while callback exists"
            }
        }
        check(completeAndClearExportCleanupObligation(context)) {
            "could not complete the diagnostics export cleanup obligation"
        }
    }

    fun cleanupExportObligation(context: Context): FullPhysicalUiExportCleanupResult {
        val attemptStateBefore = exportAttemptState(context)
        var obligation = readExportCleanupObligation(context)
            ?: return FullPhysicalUiExportCleanupResult(
                obligationCountBefore = 0,
                attemptStateBefore = attemptStateBefore,
                attemptStateAfter = attemptStateBefore,
                bindingState = EXPORT_CLEANUP_BINDING_NONE,
                rawMediaDeltaCount = 0,
                verifiedMediaDeltaCount = 0,
                deletedCount = 0,
                alreadyAbsentCount = 0,
                callbackToMediaUriBound = false,
                callbackUriUnavailableAfterDelete = false,
            )
        check(
            MediaStore.getVersion(context, MediaStore.VOLUME_EXTERNAL_PRIMARY) ==
                obligation.mediaStoreVersion,
        ) {
            "MediaStore version changed while a diagnostics export cleanup obligation was active"
        }
        if (obligation.mediaStoreUri == null && obligation.callbackUri != null) {
            recoverExportCallbackCheckpoint(
                context = context,
                obligation = obligation,
            )
            obligation = requireExportCleanupObligation(context)
        }
        val exactMediaUri = obligation.mediaStoreUri
        val callbackUri = obligation.callbackUri
        if (
            Build.VERSION.SDK_INT == Build.VERSION_CODES.Q &&
            callbackUri != null &&
            callbackUriInaccessibleAfterDelete(context, callbackUri)
        ) {
            check(completeAndClearExportCleanupObligation(context)) {
                "could not clear an already-completed API 29 callback cleanup obligation"
            }
            return FullPhysicalUiExportCleanupResult(
                obligationCountBefore = 1,
                attemptStateBefore = attemptStateBefore,
                attemptStateAfter = EXPORT_ATTEMPT_STATE_COMPLETED,
                bindingState = EXPORT_CLEANUP_BINDING_BOUND_ALREADY_ABSENT,
                rawMediaDeltaCount = 0,
                verifiedMediaDeltaCount = 0,
                deletedCount = 0,
                alreadyAbsentCount = 1,
                callbackToMediaUriBound = true,
                callbackUriUnavailableAfterDelete = true,
            )
        }
        if (
            Build.VERSION.SDK_INT >= Build.VERSION_CODES.R &&
            exactMediaUri != null &&
            exactMediaStoreRowUnavailable(context, exactMediaUri)
        ) {
            callbackUri?.let { uri ->
                check(awaitCallbackUriInaccessibleAfterDelete(context, uri)) {
                    "callback URI did not converge to unavailable for an already-deleted export"
                }
            }
            check(completeAndClearExportCleanupObligation(context)) {
                "could not clear an already-completed diagnostics export cleanup obligation"
            }
            val callbackWasRecorded = callbackUri != null
            return FullPhysicalUiExportCleanupResult(
                obligationCountBefore = 1,
                attemptStateBefore = attemptStateBefore,
                attemptStateAfter = EXPORT_ATTEMPT_STATE_COMPLETED,
                bindingState = if (callbackWasRecorded) {
                    EXPORT_CLEANUP_BINDING_BOUND_ALREADY_ABSENT
                } else {
                    throw IllegalStateException(
                        "an exact export MediaStore target cannot exist without its callback; " +
                            "cleanup obligation retained",
                    )
                },
                rawMediaDeltaCount = 0,
                verifiedMediaDeltaCount = 0,
                deletedCount = 0,
                alreadyAbsentCount = 1,
                callbackToMediaUriBound = callbackWasRecorded,
                callbackUriUnavailableAfterDelete = callbackWasRecorded,
            )
        }
        val bindingState: String
        val rawCandidates = when {
            exactMediaUri != null && callbackUri != null -> {
                val persistedIdentity = MediaStoreRowIdentity(
                    volumeName = checkNotNull(obligation.mediaStoreVolumeName),
                    id = checkNotNull(obligation.mediaStoreRowID),
                )
                if (Build.VERSION.SDK_INT == Build.VERSION_CODES.Q) {
                    val canonicalMediaUri = ContentUris.withAppendedId(
                        MediaStore.Files.getContentUri(MediaStore.VOLUME_EXTERNAL),
                        persistedIdentity.id,
                    )
                    check(
                        persistedIdentity.volumeName == MediaStore.VOLUME_EXTERNAL_PRIMARY &&
                            exactMediaUri == canonicalMediaUri,
                    ) {
                        "reference API 29 persisted callback scanner identity changed"
                    }
                    obligation.actualDisplayName?.let { actualDisplayName ->
                        check(documentDisplayName(context, callbackUri) == actualDisplayName) {
                            "reference API 29 callback cleanup display name changed"
                        }
                    }
                    check(
                        obligation.mediaStoreGenerationAdded == persistedIdentity.id &&
                            persistedIdentity.id > obligation.mediaStoreGeneration,
                    ) {
                        "reference API 29 callback row escaped its sentinel row-id fence"
                    }
                } else {
                    check(
                        requireMediaStoreRowIdentity(context, exactMediaUri) ==
                            persistedIdentity,
                    ) {
                        "bound diagnostics export row differs from its persisted callback identity"
                    }
                    requireDocumentPublished(context, exactMediaUri)
                    obligation.actualDisplayName?.let { actualDisplayName ->
                        check(documentDisplayName(context, exactMediaUri) == actualDisplayName) {
                            "bound diagnostics export cleanup display name changed"
                        }
                    }
                    check(
                        requireDocumentCreationSequence(context, exactMediaUri) ==
                            obligation.mediaStoreGenerationAdded &&
                        checkNotNull(obligation.mediaStoreGenerationAdded) >
                            obligation.mediaStoreGeneration,
                    ) {
                        "bound diagnostics export cleanup row changed or escaped its generation fence"
                    }
                }
                bindingState = EXPORT_CLEANUP_BINDING_BOUND
                listOf(
                    if (Build.VERSION.SDK_INT == Build.VERSION_CODES.Q) {
                        callbackUri
                    } else {
                        exactMediaUri
                    },
                )
            }
            else -> {
                throw IllegalStateException(
                    "diagnostics export cleanup has no exact ACTION_CREATE_DOCUMENT callback " +
                        "target; refusing name-based discovery or deletion; cleanup obligation " +
                        "retained",
                )
            }
        }
        check(rawCandidates.size == 1) {
            "persisted diagnostics export cleanup requires exactly one new MediaStore row; " +
                "found=${rawCandidates.size}; cleanup obligation retained"
        }
        val verifiedCandidates = rawCandidates.filter { uri ->
            documentMatches(
                context,
                uri,
                obligation.expectedBytes,
                obligation.expectedSha256,
            )
        }
        check(verifiedCandidates.size == rawCandidates.size) {
            "new diagnostics export MediaStore row does not match the immutable OP210 bytes; " +
                "cleanup obligation retained"
        }
        val deletedCount = verifiedCandidates.singleOrNull()?.let { uri ->
            if (Build.VERSION.SDK_INT == Build.VERSION_CODES.Q) {
                check(DocumentsContract.deleteDocument(context.contentResolver, uri)) {
                    "reference API 29 exact callback document delete was rejected; " +
                        "cleanup obligation retained for an idempotent retry"
                }
                check(awaitCallbackUriInaccessibleAfterDelete(context, uri)) {
                    "reference API 29 callback remained accessible after exact delete"
                }
            } else {
                check(deleteIfPresentAndConfirm(context, uri)) {
                    "verified diagnostics export disappeared before its exact delete; " +
                        "cleanup obligation retained for an idempotent retry"
                }
                check(exactMediaStoreRowUnavailable(context, uri)) {
                    "verified diagnostics export exact row remained queryable or readable after " +
                        "delete; cleanup obligation retained"
                }
            }
            1
        } ?: 0
        val boundCallbackUri = checkNotNull(callbackUri)
        val callbackUnavailable =
            awaitCallbackUriInaccessibleAfterDelete(context, boundCallbackUri)
        check(callbackUnavailable) {
            "documents-provider callback URI remained available after persisted export cleanup"
        }
        check(completeAndClearExportCleanupObligation(context)) {
            "could not clear the completed diagnostics export cleanup obligation"
        }
        return FullPhysicalUiExportCleanupResult(
            obligationCountBefore = 1,
            attemptStateBefore = attemptStateBefore,
            attemptStateAfter = EXPORT_ATTEMPT_STATE_COMPLETED,
            bindingState = bindingState,
            rawMediaDeltaCount = rawCandidates.size,
            verifiedMediaDeltaCount = verifiedCandidates.size,
            deletedCount = deletedCount,
            alreadyAbsentCount = 0,
            callbackToMediaUriBound = true,
            callbackUriUnavailableAfterDelete = callbackUnavailable,
        )
    }

    fun remainingExportCleanupObligationCount(context: Context): Int {
        val preferences = trackingPreferences(context)
        return if (preferences.contains(EXPORT_OBLIGATION_REQUESTED_NAME)) 1 else 0
    }

    fun resolveVerifiedCreatedExport(
        context: Context,
        baseline: FullPhysicalUiExportBaseline,
        callbackUri: Uri,
        actualDisplayName: String,
        expectedBytes: Long,
        expectedSha256: String,
    ): FullPhysicalUiVerifiedExportDocument {
        requireSafeProviderFileName(actualDisplayName)
        check(
            MediaStore.getVersion(context, MediaStore.VOLUME_EXTERNAL_PRIMARY) ==
                baseline.mediaStoreVersion,
        ) {
            "MediaStore version changed across the diagnostics export generation fence"
        }
        val mediaStoreUri = resolveExactCallbackMediaStoreUri(
            context = context,
            baseline = baseline,
            callbackUri = callbackUri,
            expectedBytes = expectedBytes,
            expectedSha256 = expectedSha256,
        )
        check(mediaStoreUri.scheme == "content") {
            "system document callback mapped to a non-content MediaStore URI"
        }
        val snapshot = if (Build.VERSION.SDK_INT == Build.VERSION_CODES.Q) {
            api29CallbackMediaStoreSnapshot(
                context = context,
                baseline = baseline,
                callbackUri = callbackUri,
                mediaStoreUri = mediaStoreUri,
            )
        } else {
            requireNotNull(queryExactCallbackMediaStoreRow(context, mediaStoreUri)) {
                "exact diagnostics callback MediaStore row disappeared before final verification"
            }
        }
        check(snapshot.isPending == 0) {
            "exact diagnostics callback MediaStore row returned to pending"
        }
        val obligation = requireExportCleanupObligation(context)
        check(
            obligation.callbackUri == callbackUri &&
                obligation.mediaStoreUri != null &&
                obligation.mediaStoreVolumeName == snapshot.identity.volumeName &&
                obligation.mediaStoreRowID == snapshot.identity.id &&
                obligation.mediaStoreGenerationAdded == snapshot.generationAdded &&
                obligation.mediaStoreCreationFenceKind ==
                baseline.mediaStoreCreationFenceKind,
        ) {
            "exact callback row differs from its persisted cleanup checkpoint"
        }
        check(snapshot.displayName == actualDisplayName) {
            "callback and MediaStore display names differ for the same exported document"
        }
        val generationAdded = snapshot.generationAdded
        check(generationAdded > baseline.mediaStoreGeneration) {
            "diagnostics MediaStore row was not created after the pre-save generation fence: " +
                "before=${baseline.mediaStoreGeneration} added=$generationAdded"
        }
        val verifiedContentUri = if (Build.VERSION.SDK_INT == Build.VERSION_CODES.Q) {
            callbackUri
        } else {
            mediaStoreUri
        }
        check(documentMatches(context, verifiedContentUri, expectedBytes, expectedSha256)) {
            "new diagnostics MediaStore document differs from the immutable OP210 manifest"
        }
        return FullPhysicalUiVerifiedExportDocument(
            mediaStoreUri = mediaStoreUri,
            cleanupUri = verifiedContentUri,
            displayName = actualDisplayName,
            mediaStoreVolumeName = snapshot.identity.volumeName,
            mediaStoreRowID = snapshot.identity.id,
            mediaStoreGenerationAdded = generationAdded,
            mediaStoreCreationFenceKind = baseline.mediaStoreCreationFenceKind,
            exactCallbackRowQueryCount =
                checkNotNull(obligation.exactCallbackRowQueryCount) + 1,
        )
    }

    fun providerNameNormalization(
        requestedFileName: String,
        actualDisplayName: String,
    ): String? {
        requireExportFileName(requestedFileName)
        return when (actualDisplayName) {
            requestedFileName -> EXPORT_NAME_NORMALIZATION_EXACT
            requestedFileName.removeSuffix(EXPORT_DISPLAY_NAME_SUFFIX) +
                EXPORT_PROVIDER_TEXT_PLAIN_SUFFIX ->
                EXPORT_NAME_NORMALIZATION_TEXT_PLAIN_SUBTYPE
            else -> null
        }
    }

    private data class MediaStoreRowIdentity(
        val volumeName: String,
        val id: Long,
    )

    private data class OpenFileIdentity(
        val device: Long,
        val inode: Long,
    )

    private data class ExactCallbackMediaStoreRowSnapshot(
        val identity: MediaStoreRowIdentity,
        val generationAdded: Long,
        val isPending: Int,
        val displayName: String?,
    )

    private data class AwaitedExactCallbackMediaStoreRow(
        val snapshot: ExactCallbackMediaStoreRowSnapshot,
        val queryCount: Int,
    )

    private fun resolveExactCallbackMediaStoreUri(
        context: Context,
        baseline: FullPhysicalUiExportBaseline,
        callbackUri: Uri,
        expectedBytes: Long,
        expectedSha256: String,
    ): Uri {
        check(callbackUri.scheme == "content") {
            "system document callback URI must use the lowercase content scheme"
        }
        check(documentMatches(context, callbackUri, expectedBytes, expectedSha256)) {
            "system document callback differs from the immutable OP210 manifest"
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            return requireNotNull(MediaStore.getMediaUri(context, callbackUri)) {
                "system document callback URI did not map to one exact MediaStore row"
            }
        }
        check(Build.VERSION.SDK_INT == Build.VERSION_CODES.Q) {
            "pre-R diagnostics callback mapping is only audited for reference API 29"
        }
        check(baseline.mediaStoreCreationFenceKind == CREATION_FENCE_ROW_ID_AFTER_MAX_BASELINE) {
            "reference API 29 diagnostics callback omitted its row-id creation fence"
        }
        check(
            callbackUri.authority == DOWNLOADS_DOCUMENTS_AUTHORITY &&
                DocumentsContract.isDocumentUri(context, callbackUri),
        ) {
            "reference API 29 export callback is not one canonical Downloads document URI"
        }
        val callbackDocumentID = DocumentsContract.getDocumentId(callbackUri)
        check(DOWNLOADS_CREATED_DOCUMENT_ID.matches(callbackDocumentID)) {
            "reference API 29 export callback has a non-canonical created-document ID"
        }
        val callbackDisplayName = requireNotNull(documentDisplayName(context, callbackUri)) {
            "reference API 29 export callback omitted its exact display name"
        }
        requireSafeProviderFileName(callbackDisplayName)
        val callbackFileIdentity = requireOpenFileIdentity(context, callbackUri)
        val callbackFile = requireCanonicalApi29DownloadsFile(
            context = context,
            callbackUri = callbackUri,
            expectedDisplayName = callbackDisplayName,
        )
        val scannedMediaStoreUri = scanExactApi29CallbackFile(
            context = context,
            callbackFile = callbackFile,
        )
        val scannedMediaStoreRowID = ContentUris.parseId(scannedMediaStoreUri)
        check(scannedMediaStoreRowID > baseline.mediaStoreGeneration) {
            "reference API 29 scanned MediaStore row did not cross the sentinel row-id fence"
        }
        val mediaStoreUri = ContentUris.withAppendedId(
            MediaStore.Files.getContentUri(MediaStore.VOLUME_EXTERNAL),
            scannedMediaStoreRowID,
        )
        val callbackPathStat = Os.stat(callbackFile.path)
        check(
            OpenFileIdentity(
                device = callbackPathStat.st_dev,
                inode = callbackPathStat.st_ino,
            ) == callbackFileIdentity,
        ) {
            "reference API 29 callback descriptor differs from its canonical scanned path"
        }
        return mediaStoreUri
    }

    private fun recoverExportCallbackCheckpoint(
        context: Context,
        obligation: ExportCleanupObligation,
    ) {
        check(obligation.mediaStoreUri == null && obligation.callbackUri != null) {
            "callback checkpoint recovery requires one callback-only cleanup obligation"
        }
        val baseline = FullPhysicalUiExportBaseline(
            requestedFileName = obligation.requestedFileName,
            mediaStoreVersion = obligation.mediaStoreVersion,
            mediaStoreGeneration = obligation.mediaStoreGeneration,
            mediaStoreCreationFenceKind = obligation.mediaStoreCreationFenceKind,
        )
        val mediaStoreUri = resolveExactCallbackMediaStoreUri(
            context = context,
            baseline = baseline,
            callbackUri = checkNotNull(obligation.callbackUri),
            expectedBytes = obligation.expectedBytes,
            expectedSha256 = obligation.expectedSha256,
        )
        val persistSnapshot: (ExactCallbackMediaStoreRowSnapshot) -> Unit = { snapshot ->
            check(
                trackingPreferences(context).edit()
                    .putString(EXPORT_OBLIGATION_MEDIASTORE_URI, mediaStoreUri.toString())
                    .putString(
                        EXPORT_OBLIGATION_MEDIASTORE_VOLUME,
                        snapshot.identity.volumeName,
                    )
                    .putLong(EXPORT_OBLIGATION_MEDIASTORE_ROW_ID, snapshot.identity.id)
                    .putLong(
                        EXPORT_OBLIGATION_MEDIASTORE_GENERATION_ADDED,
                        snapshot.generationAdded,
                    )
                    .commit(),
            ) { "could not recover the exact callback MediaStore cleanup checkpoint" }
        }
        val published = if (Build.VERSION.SDK_INT == Build.VERSION_CODES.Q) {
            val snapshot = api29CallbackMediaStoreSnapshot(
                context = context,
                baseline = baseline,
                callbackUri = checkNotNull(obligation.callbackUri),
                mediaStoreUri = mediaStoreUri,
            )
            persistSnapshot(snapshot)
            AwaitedExactCallbackMediaStoreRow(snapshot = snapshot, queryCount = 1)
        } else {
            awaitExactCallbackMediaStoreRow(
                context = context,
                baseline = baseline,
                mediaStoreUri = mediaStoreUri,
                onFirstVisibleRow = persistSnapshot,
            )
        }
        check(
            trackingPreferences(context).edit()
                .putInt(EXPORT_OBLIGATION_EXACT_ROW_QUERY_COUNT, published.queryCount)
                .commit(),
        ) { "could not persist the recovered callback row query count" }
    }

    private fun api29CallbackMediaStoreSnapshot(
        context: Context,
        baseline: FullPhysicalUiExportBaseline,
        callbackUri: Uri,
        mediaStoreUri: Uri,
    ): ExactCallbackMediaStoreRowSnapshot {
        check(Build.VERSION.SDK_INT == Build.VERSION_CODES.Q)
        val rowID = ContentUris.parseId(mediaStoreUri)
        check(rowID > baseline.mediaStoreGeneration) {
            "reference API 29 callback row did not cross its sentinel row-id fence"
        }
        return ExactCallbackMediaStoreRowSnapshot(
            identity = MediaStoreRowIdentity(
                volumeName = MediaStore.VOLUME_EXTERNAL_PRIMARY,
                id = rowID,
            ),
            generationAdded = rowID,
            isPending = 0,
            displayName = documentDisplayName(context, callbackUri),
        )
    }

    private fun requireCanonicalApi29DownloadsFile(
        context: Context,
        callbackUri: Uri,
        expectedDisplayName: String,
    ): File {
        val descriptor = requireNotNull(
            context.contentResolver.openFileDescriptor(callbackUri, "r"),
        ) { "reference API 29 callback omitted its readable file descriptor" }
        val rawPath = descriptor.use {
            Os.readlink("/proc/self/fd/${it.fd}")
        }
        val callbackFile = File(rawPath).canonicalFile
        val downloadsDirectory =
            Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS)
                .canonicalFile
        check(callbackFile.parentFile == downloadsDirectory) {
            "reference API 29 callback file escaped the public Downloads directory"
        }
        check(callbackFile.name == expectedDisplayName && callbackFile.isFile) {
            "reference API 29 callback file changed name or ceased to be a regular file"
        }
        return callbackFile
    }

    private fun scanExactApi29CallbackFile(
        context: Context,
        callbackFile: File,
    ): Uri {
        val latch = CountDownLatch(1)
        val scannedPath = AtomicReference<String?>()
        val scannedUri = AtomicReference<Uri?>()
        MediaScannerConnection.scanFile(
            context,
            arrayOf(callbackFile.path),
            arrayOf("text/plain"),
        ) { path, uri ->
            scannedPath.set(path)
            scannedUri.set(uri)
            latch.countDown()
        }
        check(
            latch.await(EXPORT_CALLBACK_UNAVAILABLE_TIMEOUT_MS, TimeUnit.MILLISECONDS),
        ) {
            "reference API 29 exact callback media scan exceeded the bounded timeout; " +
                "cleanup obligation retained"
        }
        check(scannedPath.get() == callbackFile.path) {
            "reference API 29 media scanner acknowledged a different callback path"
        }
        return requireNotNull(scannedUri.get()) {
            "reference API 29 media scanner omitted the exact callback MediaStore URI"
        }.also { uri ->
            check(uri.scheme == "content" && uri.authority == MediaStore.AUTHORITY) {
                "reference API 29 media scanner returned a non-MediaStore URI"
            }
        }
    }

    private fun requireOpenFileIdentity(
        context: Context,
        uri: Uri,
    ): OpenFileIdentity = requireNotNull(openFileIdentityOrNull(context, uri)) {
        "exact diagnostics export URI did not expose a regular readable file descriptor"
    }

    private fun openFileIdentityOrNull(
        context: Context,
        uri: Uri,
    ): OpenFileIdentity? {
        val descriptor = try {
            context.contentResolver.openFileDescriptor(uri, "r")
        } catch (_: FileNotFoundException) {
            null
        } ?: return null
        return descriptor.use {
            val stat = Os.fstat(it.fileDescriptor)
            OpenFileIdentity(device = stat.st_dev, inode = stat.st_ino)
        }
    }

    private fun awaitExactCallbackMediaStoreRow(
        context: Context,
        baseline: FullPhysicalUiExportBaseline,
        mediaStoreUri: Uri,
        onFirstVisibleRow: (ExactCallbackMediaStoreRowSnapshot) -> Unit,
    ): AwaitedExactCallbackMediaStoreRow {
        val deadline =
            SystemClock.elapsedRealtime() + EXPORT_CALLBACK_UNAVAILABLE_TIMEOUT_MS
        var queryCount = 0
        var firstSnapshot: ExactCallbackMediaStoreRowSnapshot? = null
        do {
            check(
                MediaStore.getVersion(context, MediaStore.VOLUME_EXTERNAL_PRIMARY) ==
                    baseline.mediaStoreVersion,
            ) {
                "MediaStore version changed while verifying the exact diagnostics callback row"
            }
            queryCount += 1
            val snapshot = queryExactCallbackMediaStoreRow(context, mediaStoreUri)
            if (snapshot != null) {
                check(snapshot.identity.volumeName == MediaStore.VOLUME_EXTERNAL_PRIMARY) {
                    "exact diagnostics callback row belongs to an unexpected volume"
                }
                check(snapshot.generationAdded > baseline.mediaStoreGeneration) {
                    "diagnostics callback MediaStore row was not created after the generation fence"
                }
                check(snapshot.isPending == 0 || snapshot.isPending == 1) {
                    "exact diagnostics callback row exposed an invalid pending state"
                }
                val first = firstSnapshot
                if (first == null) {
                    onFirstVisibleRow(snapshot)
                    firstSnapshot = snapshot
                } else {
                    check(
                        snapshot.identity == first.identity &&
                            snapshot.generationAdded == first.generationAdded,
                    ) {
                        "exact diagnostics callback row changed identity or generation while " +
                            "waiting for publication"
                    }
                }
                if (snapshot.isPending == 0) {
                    return AwaitedExactCallbackMediaStoreRow(
                        snapshot = snapshot,
                        queryCount = queryCount,
                    )
                }
            }
            SystemClock.sleep(EXPORT_CALLBACK_UNAVAILABLE_POLL_INTERVAL_MS)
        } while (SystemClock.elapsedRealtime() < deadline)
        throw IllegalStateException(
            "exact diagnostics callback MediaStore row did not become published and non-pending " +
                "within ${EXPORT_CALLBACK_UNAVAILABLE_TIMEOUT_MS}ms; " +
                "uri=$mediaStoreUri queries=$queryCount first=$firstSnapshot; " +
                "cleanup obligation retained",
        )
    }

    private fun queryExactCallbackMediaStoreRow(
        context: Context,
        uri: Uri,
    ): ExactCallbackMediaStoreRowSnapshot? {
        val creationSequenceColumn = mediaStoreCreationSequenceColumn()
        val cursor = try {
            context.contentResolver.query(
                uri,
                arrayOf(
                    MediaStore.MediaColumns._ID,
                    MediaStore.MediaColumns.VOLUME_NAME,
                    creationSequenceColumn,
                    MediaStore.MediaColumns.IS_PENDING,
                    MediaStore.MediaColumns.DISPLAY_NAME,
                ),
                null,
                null,
                null,
            )
        } catch (_: FileNotFoundException) {
            null
        } ?: return null
        return cursor.use {
            if (!it.moveToFirst()) return@use null
            val snapshot = ExactCallbackMediaStoreRowSnapshot(
                identity = MediaStoreRowIdentity(
                    volumeName = it.getString(
                        it.getColumnIndexOrThrow(MediaStore.MediaColumns.VOLUME_NAME),
                    ),
                    id = it.getLong(
                        it.getColumnIndexOrThrow(MediaStore.MediaColumns._ID),
                    ),
                ),
                generationAdded = it.getLong(
                    it.getColumnIndexOrThrow(creationSequenceColumn),
                ),
                isPending = it.getInt(
                    it.getColumnIndexOrThrow(MediaStore.MediaColumns.IS_PENDING),
                ),
                displayName = it.getString(
                    it.getColumnIndexOrThrow(MediaStore.MediaColumns.DISPLAY_NAME),
                ),
            )
            check(!it.moveToNext()) {
                "exact diagnostics callback MediaStore URI resolved to multiple rows"
            }
            snapshot
        }
    }

    private fun requireMediaStoreRowIdentity(
        context: Context,
        uri: Uri,
    ): MediaStoreRowIdentity {
        val cursor = requireNotNull(
            context.contentResolver.query(
                uri,
                arrayOf(
                    MediaStore.MediaColumns._ID,
                    MediaStore.MediaColumns.VOLUME_NAME,
                ),
                null,
                null,
                null,
            ),
        ) { "MediaStore returned no cursor for an exact export row identity" }
        return cursor.use {
            check(it.moveToFirst()) { "exact diagnostics export MediaStore row disappeared" }
            val identity = MediaStoreRowIdentity(
                volumeName = it.getString(
                    it.getColumnIndexOrThrow(MediaStore.MediaColumns.VOLUME_NAME),
                ),
                id = it.getLong(it.getColumnIndexOrThrow(MediaStore.MediaColumns._ID)),
            )
            check(!it.moveToNext()) {
                "exact diagnostics export MediaStore URI resolved to multiple rows"
            }
            check(identity.volumeName == MediaStore.VOLUME_EXTERNAL_PRIMARY) {
                "diagnostics export MediaStore row belongs to an unexpected volume: $identity"
            }
            identity
        }
    }

    private fun documentMatches(
        context: Context,
        uri: Uri,
        expectedBytes: Long,
        expectedSha256: String,
    ): Boolean {
        if (expectedBytes <= 0 || !expectedSha256.matches(Regex("^sha256:[0-9a-f]{64}$"))) {
            return false
        }
        val bytes = runCatching {
            context.contentResolver.openInputStream(uri)?.use { input ->
                input.readBytes()
            }
        }.getOrNull() ?: return false
        return try {
            bytes.size.toLong() == expectedBytes &&
                "sha256:${MessageDigest.getInstance("SHA-256").digest(bytes).toHex()}" ==
                expectedSha256
        } finally {
            bytes.fill(0)
        }
    }

    private fun requireDocumentCreationSequence(
        context: Context,
        uri: Uri,
    ): Long {
        val creationSequenceColumn = mediaStoreCreationSequenceColumn()
        val cursor = requireNotNull(
            context.contentResolver.query(
                uri,
                arrayOf(creationSequenceColumn),
                null,
                null,
                null,
            ),
        ) { "MediaStore returned no cursor for the exact diagnostics export row" }
        return cursor.use {
            check(it.moveToFirst()) { "exact diagnostics export MediaStore row disappeared" }
            it.getLong(it.getColumnIndexOrThrow(creationSequenceColumn))
        }
    }

    private fun requireDocumentPublished(
        context: Context,
        uri: Uri,
    ) {
        val snapshot = requireNotNull(queryExactCallbackMediaStoreRow(context, uri)) {
            "exact diagnostics export MediaStore row disappeared before publish-state proof"
        }
        check(snapshot.isPending == 0) {
            "exact diagnostics export MediaStore row is still pending"
        }
    }

    fun exactMediaStoreRowUnavailable(
        context: Context,
        uri: Uri,
    ): Boolean {
        val queryable = try {
            documentExists(context, uri)
        } catch (_: FileNotFoundException) {
            false
        }
        val readable = try {
            context.contentResolver.openInputStream(uri)?.use { true } ?: false
        } catch (_: FileNotFoundException) {
            false
        }
        return !queryable && !readable
    }

    private fun callbackUriInaccessibleAfterDelete(
        context: Context,
        uri: Uri,
    ): Boolean {
        val queryable = try {
            documentExists(context, uri)
        } catch (_: FileNotFoundException) {
            false
        } catch (_: SecurityException) {
            false
        }
        val readable = try {
            context.contentResolver.openInputStream(uri)?.use { true } ?: false
        } catch (_: FileNotFoundException) {
            false
        } catch (_: SecurityException) {
            false
        }
        return !queryable && !readable
    }

    fun awaitCallbackUriInaccessibleAfterDelete(
        context: Context,
        uri: Uri,
    ): Boolean {
        val deadline =
            SystemClock.elapsedRealtime() + EXPORT_CALLBACK_UNAVAILABLE_TIMEOUT_MS
        do {
            if (callbackUriInaccessibleAfterDelete(context, uri)) return true
            SystemClock.sleep(EXPORT_CALLBACK_UNAVAILABLE_POLL_INTERVAL_MS)
        } while (SystemClock.elapsedRealtime() < deadline)
        throw IllegalStateException(
            "diagnostics export callback URI did not converge to inaccessible within " +
                "${EXPORT_CALLBACK_UNAVAILABLE_TIMEOUT_MS}ms: $uri",
        )
    }

    fun documentDisplayName(
        context: Context,
        uri: Uri,
    ): String? =
        context.contentResolver.query(
            uri,
            arrayOf(OpenableColumns.DISPLAY_NAME),
            null,
            null,
            null,
        )?.use { cursor ->
            if (!cursor.moveToFirst()) return@use null
            cursor.getString(cursor.getColumnIndexOrThrow(OpenableColumns.DISPLAY_NAME))
        }

    private fun trackedValues(
        context: Context,
        key: String,
    ): MutableSet<String> =
        trackingPreferences(context).getStringSet(key, emptySet()).orEmpty().toMutableSet()

    private fun trackingPreferences(context: Context) =
        context.getSharedPreferences(TRACKING_PREFERENCES, Context.MODE_PRIVATE)

    private data class ExportCleanupObligation(
        val requestedFileName: String,
        val mediaStoreVersion: String,
        val mediaStoreGeneration: Long,
        val mediaStoreCreationFenceKind: String,
        val expectedBytes: Long,
        val expectedSha256: String,
        val callbackUri: Uri?,
        val mediaStoreUri: Uri?,
        val mediaStoreVolumeName: String?,
        val mediaStoreRowID: Long?,
        val mediaStoreGenerationAdded: Long?,
        val exactCallbackRowQueryCount: Int?,
        val actualDisplayName: String?,
    ) {
        fun matches(
            baseline: FullPhysicalUiExportBaseline,
            bytes: Long,
            sha256: String,
        ): Boolean =
            requestedFileName == baseline.requestedFileName &&
                mediaStoreVersion == baseline.mediaStoreVersion &&
                mediaStoreGeneration == baseline.mediaStoreGeneration &&
                mediaStoreCreationFenceKind == baseline.mediaStoreCreationFenceKind &&
                expectedBytes == bytes &&
                expectedSha256 == sha256
    }

    private fun requireExportCleanupObligation(context: Context): ExportCleanupObligation =
        requireNotNull(readExportCleanupObligation(context)) {
            "diagnostics export cleanup obligation is missing"
        }

    private fun readExportCleanupObligation(context: Context): ExportCleanupObligation? {
        val preferences = trackingPreferences(context)
        val attemptState = exportAttemptState(context)
        if (!preferences.contains(EXPORT_OBLIGATION_REQUESTED_NAME)) {
            check(attemptState != EXPORT_ATTEMPT_STATE_ACTIVE) {
                "active diagnostics export attempt omitted its cleanup obligation"
            }
            return null
        }
        check(attemptState == EXPORT_ATTEMPT_STATE_ACTIVE) {
            "diagnostics export cleanup obligation lacks an active attempt receipt"
        }
        val requestedFileName = preferences.getString(
            EXPORT_OBLIGATION_REQUESTED_NAME,
            null,
        ) ?: throw IllegalStateException("export cleanup obligation omitted requested name")
        requireExportFileName(requestedFileName)
        val mediaStoreVersion = preferences.getString(
            EXPORT_OBLIGATION_MEDIASTORE_VERSION,
            null,
        ).orEmpty()
        val generation = preferences.getLong(EXPORT_OBLIGATION_GENERATION, -1)
        val creationFenceKind = preferences.getString(
            EXPORT_OBLIGATION_CREATION_FENCE_KIND,
            null,
        ).orEmpty()
        val expectedBytes = preferences.getLong(EXPORT_OBLIGATION_EXPECTED_BYTES, -1)
        val expectedSha256 = preferences.getString(
            EXPORT_OBLIGATION_EXPECTED_SHA256,
            null,
        ).orEmpty()
        check(
            mediaStoreVersion.isNotBlank() &&
                generation >= 0 &&
                creationFenceKind in setOf(
                    CREATION_FENCE_GENERATION_ADDED,
                    CREATION_FENCE_ROW_ID_AFTER_MAX_BASELINE,
                ) &&
                creationFenceKind == mediaStoreCreationFenceKind() &&
                expectedBytes > 0 &&
                expectedSha256.matches(Regex("^sha256:[0-9a-f]{64}$")),
        ) { "persisted diagnostics export cleanup obligation is malformed" }
        val callbackUri = preferences.getString(
            EXPORT_OBLIGATION_CALLBACK_URI,
            null,
        )?.let(Uri::parse)
        val mediaStoreUri = preferences.getString(
            EXPORT_OBLIGATION_MEDIASTORE_URI,
            null,
        )?.let(Uri::parse)
        val actualDisplayName = preferences.getString(
            EXPORT_OBLIGATION_ACTUAL_NAME,
            null,
        )
        val mediaStoreVolumeName = preferences.getString(
            EXPORT_OBLIGATION_MEDIASTORE_VOLUME,
            null,
        )
        val mediaStoreRowID = if (preferences.contains(EXPORT_OBLIGATION_MEDIASTORE_ROW_ID)) {
            preferences.getLong(EXPORT_OBLIGATION_MEDIASTORE_ROW_ID, -1)
        } else {
            null
        }
        val mediaStoreGenerationAdded =
            if (preferences.contains(EXPORT_OBLIGATION_MEDIASTORE_GENERATION_ADDED)) {
                preferences.getLong(EXPORT_OBLIGATION_MEDIASTORE_GENERATION_ADDED, -1)
            } else {
                null
            }
        val exactCallbackRowQueryCount =
            if (preferences.contains(EXPORT_OBLIGATION_EXACT_ROW_QUERY_COUNT)) {
                preferences.getInt(EXPORT_OBLIGATION_EXACT_ROW_QUERY_COUNT, -1)
            } else {
                null
            }
        val exactMediaCheckpointParts = listOf(
            mediaStoreUri,
            mediaStoreVolumeName,
            mediaStoreRowID,
            mediaStoreGenerationAdded,
        )
        check(
            exactMediaCheckpointParts.all { it == null } ||
                exactMediaCheckpointParts.all { it != null },
        ) {
            "persisted diagnostics export exact callback checkpoint is partial"
        }
        if (mediaStoreUri != null) {
            check(callbackUri != null) {
                "persisted diagnostics export MediaStore checkpoint lacks its callback URI"
            }
        }
        check(actualDisplayName == null || callbackUri != null) {
            "persisted diagnostics export actual name lacks its exact callback checkpoint"
        }
        check(callbackUri == null || callbackUri.scheme == "content") {
            "persisted diagnostics export callback URI is not lowercase content"
        }
        check(mediaStoreUri == null || mediaStoreUri.scheme == "content") {
            "persisted diagnostics export MediaStore URI is not lowercase content"
        }
        if (mediaStoreUri != null) {
            check(
                mediaStoreVolumeName == MediaStore.VOLUME_EXTERNAL_PRIMARY &&
                    checkNotNull(mediaStoreRowID) >= 0 &&
                    checkNotNull(mediaStoreGenerationAdded) > generation,
            ) {
                "persisted diagnostics export exact callback row identity is malformed"
            }
            check(exactCallbackRowQueryCount == null || exactCallbackRowQueryCount > 0) {
                "persisted diagnostics export exact callback row query count is malformed"
            }
        } else {
            check(exactCallbackRowQueryCount == null) {
                "unbound diagnostics export cleanup obligation retained a row query count"
            }
        }
        actualDisplayName?.let(::requireSafeProviderFileName)
        return ExportCleanupObligation(
            requestedFileName = requestedFileName,
            mediaStoreVersion = mediaStoreVersion,
            mediaStoreGeneration = generation,
            mediaStoreCreationFenceKind = creationFenceKind,
            expectedBytes = expectedBytes,
            expectedSha256 = expectedSha256,
            callbackUri = callbackUri,
            mediaStoreUri = mediaStoreUri,
            mediaStoreVolumeName = mediaStoreVolumeName,
            mediaStoreRowID = mediaStoreRowID,
            mediaStoreGenerationAdded = mediaStoreGenerationAdded,
            exactCallbackRowQueryCount = exactCallbackRowQueryCount,
            actualDisplayName = actualDisplayName,
        )
    }

    private fun completeAndClearExportCleanupObligation(context: Context): Boolean =
        trackingPreferences(context).edit()
            .putString(EXPORT_ATTEMPT_STATE, EXPORT_ATTEMPT_STATE_COMPLETED)
            .remove(EXPORT_OBLIGATION_REQUESTED_NAME)
            .remove(EXPORT_OBLIGATION_MEDIASTORE_VERSION)
            .remove(EXPORT_OBLIGATION_GENERATION)
            .remove(EXPORT_OBLIGATION_EXPECTED_BYTES)
            .remove(EXPORT_OBLIGATION_EXPECTED_SHA256)
            .remove(EXPORT_OBLIGATION_CALLBACK_URI)
            .remove(EXPORT_OBLIGATION_MEDIASTORE_URI)
            .remove(EXPORT_OBLIGATION_MEDIASTORE_VOLUME)
            .remove(EXPORT_OBLIGATION_MEDIASTORE_ROW_ID)
            .remove(EXPORT_OBLIGATION_MEDIASTORE_GENERATION_ADDED)
            .remove(EXPORT_OBLIGATION_EXACT_ROW_QUERY_COUNT)
            .remove(EXPORT_OBLIGATION_ACTUAL_NAME)
            .commit()

    private fun exportAttemptState(context: Context): String {
        val state = trackingPreferences(context).getString(
            EXPORT_ATTEMPT_STATE,
            null,
        ) ?: return EXPORT_ATTEMPT_STATE_NOT_ATTEMPTED
        check(
            state == EXPORT_ATTEMPT_STATE_ACTIVE ||
                state == EXPORT_ATTEMPT_STATE_COMPLETED,
        ) { "persisted diagnostics export attempt receipt is malformed: $state" }
        return state
    }

    private fun requireExportFileName(fileName: String) {
        require(OwnedSafExportNames.accepted(fileName)) {
            "unexpected physical UI export manifest filename: $fileName"
        }
    }

    private fun requireSafeProviderFileName(fileName: String) {
        require(
            fileName.isNotBlank() &&
                fileName == fileName.trim() &&
                fileName != "." &&
                fileName != ".." &&
                fileName.toByteArray(Charsets.UTF_8).size <= 255 &&
                !unsafeFileName.containsMatchIn(fileName),
        ) { "unsafe physical UI provider export filename: $fileName" }
    }

    private fun ByteArray.toHex(): String =
        joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
}

package app.netpilot.android

import android.app.Activity
import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.CancellationSignal
import android.os.Handler
import android.os.Looper
import android.provider.OpenableColumns
import android.provider.Settings
import java.io.File
import java.io.InputStream
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference

/** OP210 create-document contract; the immutable manifest keeps the UTF-8 parameter for hashing. */
internal object AndroidDiagnosticsExportIntentCodec {
    fun create(
        fileName: String,
        manifestMediaType: String,
    ): Intent = Intent(Intent.ACTION_CREATE_DOCUMENT).apply {
        addCategory(Intent.CATEGORY_OPENABLE)
        type = platformMediaType(manifestMediaType, fileName)
        putExtra(Intent.EXTRA_TITLE, fileName)
    }

    fun platformMediaType(
        manifestMediaType: String,
        fileName: String = "",
    ): String {
        require(
            manifestMediaType == AndroidActivityDiagnosticsExportManifest.MEDIA_TYPE_UTF8_TEXT,
        ) {
            "diagnostics export manifest media type is unsupported"
        }
        // The title carries the editable YAML suffix. A wildcard has no preferred
        // extension for DocumentsUI to append when the user saves or renames it.
        return when (fileName.substringAfterLast('.', "").lowercase()) {
            "yaml", "yml" -> "*/*"
            else -> TEXT_PLAIN_MEDIA_TYPE
        }
    }

    private const val TEXT_PLAIN_MEDIA_TYPE = "text/plain"
}

/** Exact OP211 system-picker contract, isolated so a real Android Intent can be tested. */
internal object AndroidProfileFilePickerIntentCodec {
    private val MIME_TYPES = listOf(
        "text/plain",
        "text/yaml",
        "text/x-yaml",
        "text/yml",
        "text/x-yml",
        "application/yaml",
        "application/x-yaml",
        "application/yml",
        "application/x-yml",
        "application/json",
        "application/octet-stream",
    )

    fun mimeTypesForSdk(sdkInt: Int): List<String> {
        require(sdkInt > 0) { "Android SDK must be positive" }
        // Xiaomi's API 29 DocumentsUI treats EXTRA_MIME_TYPES as a deny-all filter for valid
        // YAML/text documents. Keep ACTION_OPEN_DOCUMENT and the wildcard base type, then let the
        // existing bounded reader plus Core parser reject non-config content on that exact API.
        return if (sdkInt == Build.VERSION_CODES.Q) emptyList() else MIME_TYPES.toList()
    }

    fun create(sdkInt: Int = Build.VERSION.SDK_INT): Intent =
        Intent(Intent.ACTION_OPEN_DOCUMENT).apply {
        addCategory(Intent.CATEGORY_OPENABLE)
        addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
        type = "*/*"
        mimeTypesForSdk(sdkInt).takeIf(List<String>::isNotEmpty)?.let { mimeTypes ->
            putExtra(Intent.EXTRA_MIME_TYPES, mimeTypes.toTypedArray())
        }
    }
}

/** The actual Android framework boundary consumed by the pure Activity request launcher. */
internal class AndroidFrameworkActivityRequestPort(
    private val activity: Activity,
    private val mainThread: AndroidActivityRequestMainThreadHandoff =
        AndroidActivityRequestMainThreadHandoff(AndroidHandlerActivityRequestMainThreadPort()),
) : AndroidActivityRequestFrameworkPort {
    override val notificationPermissionRequired: Boolean
        get() = Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU

    // Permission reads are Context operations and are safe off the main looper. Keeping this
    // read synchronous avoids turning a best-effort status query into a UI-queue timeout while
    // Flutter is compiling or rendering its first frame.
    override fun hasNotificationPermission(): Boolean =
        !notificationPermissionRequired ||
            activity.checkSelfPermission(POST_NOTIFICATIONS_PERMISSION) ==
            PackageManager.PERMISSION_GRANTED

    // This install-scoped preference cannot grant permission or affect VPN consent.
    // The app's backup and transfer exclusions keep it local to the installation.
    private fun promptPreferences() =
        activity.applicationContext.getSharedPreferences("netpilot_notification_permission", Context.MODE_PRIVATE)

    override fun notificationPromptAnswered(): Boolean = try {
        promptPreferences().getBoolean(PROMPT_ANSWERED, false)
    } catch (_: RuntimeException) {
        true // An unavailable preference store must not block Connect.
    }

    override fun markNotificationPromptAnswered() {
        try {
            promptPreferences().edit().putBoolean(PROMPT_ANSWERED, true).apply()
        } catch (_: RuntimeException) {
            // The system result remains valid even if local preferences are unavailable.
        }
    }

    override fun requestNotificationPermission(requestCode: Int): Boolean = mainThread.run {
        if (activity.isFinishing || activity.isDestroyed) return@run false
        activity.requestPermissions(
            arrayOf(POST_NOTIFICATIONS_PERMISSION),
            requestCode,
        )
        true
    }

    override fun shouldShowNotificationPermissionRationale(): Boolean = mainThread.run {
        notificationPermissionRequired &&
            activity.shouldShowRequestPermissionRationale(
                POST_NOTIFICATIONS_PERMISSION,
            )
    }

    override fun launchSettings(
        destination: AndroidActivityBrokerSettingsDestination,
    ): Boolean = mainThread.run {
        if (activity.isFinishing || activity.isDestroyed) return@run false
        val intent = when (destination) {
            AndroidActivityBrokerSettingsDestination.ApplicationDetails ->
                Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS).setData(
                    Uri.fromParts("package", activity.packageName, null),
                )
            AndroidActivityBrokerSettingsDestination.General ->
                Intent(Settings.ACTION_SETTINGS)
            AndroidActivityBrokerSettingsDestination.BatteryOptimization ->
                Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS)
        }
        try {
            activity.startActivity(intent)
            true
        } catch (_: ActivityNotFoundException) {
            false
        }
    }

    override fun launchDiagnosticsExport(
        fileName: String,
        mediaType: String,
        requestCode: Int,
    ): Boolean = mainThread.run {
        if (activity.isFinishing || activity.isDestroyed) return@run false
        val intent = AndroidDiagnosticsExportIntentCodec.create(fileName, mediaType)
        try {
            activity.startActivityForResult(intent, requestCode)
            true
        } catch (_: ActivityNotFoundException) {
            false
        }
    }

    override fun launchProfileFilePicker(requestCode: Int): Boolean = mainThread.run {
        if (activity.isFinishing || activity.isDestroyed) return@run false
        val intent = AndroidProfileFilePickerIntentCodec.create()
        try {
            activity.startActivityForResult(intent, requestCode)
            true
        } catch (_: ActivityNotFoundException) {
            false
        }
    }
}

private const val POST_NOTIFICATIONS_PERMISSION = "android.permission.POST_NOTIFICATIONS"
private const val PROMPT_ANSWERED = "prompt_answered"

/** Android can end the prompt with empty arrays when the permission interaction is interrupted. */
internal fun notificationPermissionDecision(
    permissions: Array<out String>,
    grantResults: IntArray,
): Boolean? {
    if (permissions.size != grantResults.size) return null
    val index = permissions.indexOf(POST_NOTIFICATIONS_PERMISSION)
    return when (grantResults.getOrNull(index)) {
        PackageManager.PERMISSION_GRANTED -> true
        PackageManager.PERMISSION_DENIED -> false
        else -> null
    }
}

/** Typed notification-permission read boundary. */
internal class AndroidFrameworkNotificationPermissionStatusSource(
    activity: Activity,
    mainThread: AndroidActivityRequestMainThreadHandoff =
        AndroidActivityRequestMainThreadHandoff(AndroidHandlerActivityRequestMainThreadPort()),
) {
    private val framework = AndroidFrameworkActivityRequestPort(activity, mainThread)

    fun statusMap(): Map<String, Any?> {
        val required = framework.notificationPermissionRequired
        return mapOf(
            "granted" to (!required || framework.hasNotificationPermission()),
            "required" to required,
            "requested" to false,
        )
    }
}

/** Production bridge to the Android main looper. */
internal class AndroidHandlerActivityRequestMainThreadPort(
    private val handler: Handler = Handler(Looper.getMainLooper()),
) : AndroidActivityRequestMainThreadPort {
    override fun isMainThread(): Boolean = Looper.myLooper() == handler.looper

    override fun post(action: Runnable): Boolean = handler.post(action)
}

/** Main-looper delayed-work adapter used by the process-owned broker timeout scheduler. */
internal class AndroidHandlerActivityRequestSchedulePort(
    private val handler: Handler = Handler(Looper.getMainLooper()),
) : AndroidActivityRequestFrameworkSchedulePort<Runnable> {
    override fun postDelayed(
        delayMs: Long,
        action: () -> Unit,
    ): Runnable {
        val task = Runnable(action)
        check(handler.postDelayed(task, delayMs)) {
            "Android main Handler rejected the Activity request timeout"
        }
        return task
    }

    override fun cancel(task: Runnable) {
        handler.removeCallbacks(task)
    }
}

/**
 * Process singleton shared by the Activity callback surface and typed Activity-request bindings.
 * It intentionally owns no Activity directly; only the generation-scoped attached launcher does.
 */
internal object AndroidNetpilotActivityRequestProcessRuntime {
    private val processOwner by lazy(LazyThreadSafetyMode.SYNCHRONIZED) {
        AndroidProcessActivityRequestBrokerOwner(
            clock = AndroidActivityRequestClock { System.currentTimeMillis() },
            schedulePort = AndroidHandlerActivityRequestSchedulePort(),
        )
    }
    private val diagnosticsExportOwner by lazy(LazyThreadSafetyMode.SYNCHRONIZED) {
        AndroidDiagnosticsExportAsyncOwner(
            broker = processOwner.broker,
            clock = AndroidActivityRequestClock { System.currentTimeMillis() },
        )
    }
    private val diagnosticsExportIo by lazy(LazyThreadSafetyMode.SYNCHRONIZED) {
        AndroidDiagnosticsExportIoCoordinator(
            owner = diagnosticsExportOwner,
        )
    }
    private val profileFileReadExecutor by lazy(LazyThreadSafetyMode.SYNCHRONIZED) {
        AndroidBoundedProfileFileReadExecutor()
    }
    private val profileFileReadIo by lazy(LazyThreadSafetyMode.SYNCHRONIZED) {
        AndroidProfileFileReadIoCoordinator(
            broker = processOwner.broker,
            executor = profileFileReadExecutor,
            uploader = AndroidCoreProfileContentUploader(
                AndroidHostInternalCoreClient(
                    ensureCoreInitialized = {},
                    executeCoreControlV1 = io.nekohasekai.netpilot.Netpilot::executeCoreControlV1,
                ),
            ),
        )
    }
    fun acquire(): AndroidProcessActivityRequestBrokerOwner<Runnable> = processOwner

    fun attachActivity(activity: Activity): AndroidActivityRequestLifecycleAdapter =
        acquire().attachActivity(AndroidFrameworkActivityRequestPort(activity))

    fun submitDiagnosticsExportWrite(
        context: Context,
        destination: Uri,
        claim: AndroidDiagnosticsExportWriteClaim,
    ): AndroidDiagnosticsExportAdmission? {
        if (
            !AndroidDiagnosticsExportDestinationUriPolicy.matchesCallback(
                callbackURI = destination.toString(),
                callbackScheme = destination.scheme,
                claimedURI = claim.destinationURI,
            )
        ) {
            acquire().broker.failDiagnosticsExportWrite(
                claim,
                AndroidActivityRequestFailure(
                    code = "DIAGNOSTICS_EXPORT_DESTINATION_INVALID",
                    message = "diagnostics export destination is invalid or changed after callback claim",
                    retryable = false,
                ),
            )
            return null
        }
        val resolver = context.applicationContext.contentResolver
        return diagnosticsExportIo.submit(
            claim,
            AndroidDiagnosticsExportStreamDocumentWriter(
                openDestination = {
                    resolver.openOutputStream(destination, "wt")
                },
                queryDisplayName = {
                    diagnosticsExportDisplayName(resolver, destination)
                },
            ),
        )
    }

    fun submitProfileFileRead(
        context: Context,
        source: Uri,
        claim: AndroidProfileFileReadClaim,
    ): Boolean {
        if (
            source.scheme != android.content.ContentResolver.SCHEME_CONTENT ||
            source.toString() != claim.sourceURI
        ) {
            acquire().broker.failProfileFileRead(
                claim,
                AndroidActivityRequestFailure(
                    code = "PROFILE_FILE_SOURCE_INVALID",
                    message = "profile file source changed after callback claim",
                    retryable = false,
                ),
            )
            return false
        }
        val applicationContext = context.applicationContext
        val resolver = applicationContext.contentResolver
        val cancellationSignal = CancellationSignal()
        val profileFileDecoder = AndroidProfileFileDocumentDecoder(
            stagingDirectory = File(
                applicationContext.cacheDir,
                PROFILE_IMPORT_STAGING_DIRECTORY,
            ).absoluteFile,
        )
        val document = AndroidCancelableProfileFileDocument(
            readDisplayName = { rawDisplayName(resolver, source, cancellationSignal) },
            open = {
                val descriptor = try {
                    resolver.openAssetFileDescriptor(source, "r", cancellationSignal)
                } catch (_: SecurityException) {
                    throw AndroidProfileFilePermissionDeniedException()
                } ?: throw IllegalStateException("failed to open selected profile file")
                try {
                    descriptor.createInputStream()
                } catch (error: Throwable) {
                    runCatching(descriptor::close)
                    throw error
                }
            },
            decode = { sourceName, input ->
                profileFileDecoder.decode(
                    sourceName = sourceName,
                    input = input,
                )
            },
            cancelPlatform = cancellationSignal::cancel,
        )
        return profileFileReadIo.submit(
            claim,
            AndroidProfileFileDocumentReader(document::read),
            AndroidProfileFileReadCancellation(document::cancel),
        )
    }

    private fun rawDisplayName(
        resolver: android.content.ContentResolver,
        source: Uri,
        cancellationSignal: CancellationSignal,
    ): String? = runCatching {
        resolver.query(
            source,
            arrayOf(OpenableColumns.DISPLAY_NAME),
            null,
            null,
            null,
            cancellationSignal,
        )?.use { cursor ->
            if (cursor.moveToFirst() && !cursor.isNull(0)) cursor.getString(0) else null
        }
    }.getOrNull()

    private fun diagnosticsExportDisplayName(
        resolver: android.content.ContentResolver,
        destination: Uri,
    ): String? = resolver.query(
        destination,
        arrayOf(OpenableColumns.DISPLAY_NAME),
        null,
        null,
        null,
    )?.use { cursor ->
        val displayNameIndex = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME)
        if (
            displayNameIndex >= 0 &&
            cursor.moveToFirst() &&
            !cursor.isNull(displayNameIndex)
        ) {
            cursor.getString(displayNameIndex)
        } else {
            null
        }
    }

    private const val PROFILE_IMPORT_STAGING_DIRECTORY = "profile-import-host-staging"
}

/** Reads the selected file and closes the provider stream when the OP211 deadline wins. */
internal class AndroidCancelableProfileFileDocument(
    private val readDisplayName: () -> String?,
    private val open: () -> InputStream,
    private val decode: (String, InputStream) -> AndroidStagedProfileFileActivityResult,
    private val cancelPlatform: () -> Unit,
) {
    private val cancelled = AtomicBoolean(false)
    private val activeInput = AtomicReference<InputStream?>()

    fun read(): AndroidStagedProfileFileActivityResult {
        check(!cancelled.get()) { "profile file read was cancelled before provider access" }
        // Providers may omit the name or label YAML as generic binary data.
        // Use the name for presentation and validate the document from its bytes.
        val sourceName = AndroidProfileFileSourceMetadataPolicy.safeDisplayName(readDisplayName())
        check(!cancelled.get()) { "profile file read was cancelled during provider metadata access" }
        val input = open()
        check(activeInput.compareAndSet(null, input)) { "profile file input was already opened" }
        if (cancelled.get()) {
            activeInput.compareAndSet(input, null)
            runCatching(input::close)
            throw IllegalStateException("profile file read was cancelled during provider open")
        }
        return try {
            decode(sourceName, input)
        } finally {
            activeInput.compareAndSet(input, null)
            runCatching(input::close)
        }
    }

    fun cancel() {
        cancelled.set(true)
        runCatching(cancelPlatform)
        activeInput.getAndSet(null)?.let { input -> runCatching(input::close) }
    }
}

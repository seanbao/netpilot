package app.netpilot.android

import android.content.ContentProvider
import android.content.ContentValues
import android.database.Cursor
import android.net.Uri
import android.os.Process
import android.os.SystemClock
import android.util.AtomicFile
import java.io.File
import java.io.FileOutputStream
import org.json.JSONObject

internal data class NativeRuntimeProcessDeathPersistentRestartSeed(
    val schemaVersion: Int,
    val scenario: String,
    val wakeEvidenceMode: String,
) {
    fun selectsFallbackIsolation(): Boolean =
        schemaVersion == SCHEMA_VERSION &&
            scenario == SCENARIO &&
            isFallbackWakeEvidenceMode(wakeEvidenceMode)

    companion object {
        const val SCHEMA_VERSION = 1
        const val SCENARIO = "native_runtime_process_death"
        const val DIRECT_DEADLINE_WAKE_EVIDENCE_MODE = "direct_deadline_isolated"
        const val WORKMANAGER_WAKE_EVIDENCE_MODE = "workmanager_persistent"

        fun isFallbackWakeEvidenceMode(value: String): Boolean =
            value == DIRECT_DEADLINE_WAKE_EVIDENCE_MODE ||
                value == WORKMANAGER_WAKE_EVIDENCE_MODE
    }
}

internal object NativeRuntimeProcessDeathPersistentRestartSeedCodec {
    fun decodeOrNull(content: String?): NativeRuntimeProcessDeathPersistentRestartSeed? {
        if (content == null || content.length > MAX_SEED_CHARS) return null
        return runCatching {
            val value = JSONObject(content)
            val rawSchemaVersion = value.opt("schema_version") as? Number
                ?: return@runCatching null
            if (
                rawSchemaVersion.toLong() !=
                NativeRuntimeProcessDeathPersistentRestartSeed.SCHEMA_VERSION.toLong() ||
                rawSchemaVersion.toDouble() !=
                NativeRuntimeProcessDeathPersistentRestartSeed.SCHEMA_VERSION.toDouble()
            ) {
                return@runCatching null
            }
            NativeRuntimeProcessDeathPersistentRestartSeed(
                schemaVersion = rawSchemaVersion.toInt(),
                scenario = value.opt("scenario") as? String ?: return@runCatching null,
                wakeEvidenceMode =
                    value.opt("wake_evidence_mode") as? String ?: return@runCatching null,
            )
        }.getOrNull()
    }

    private const val MAX_SEED_CHARS = 64 * 1024
}

internal data class NativeRuntimeProcessDeathPersistentRestartSuppression(
    val seed: NativeRuntimeProcessDeathPersistentRestartSeed,
    val productionMode: AndroidVpnServiceStartReturnMode,
    val selectedMode: AndroidVpnServiceStartReturnMode,
    val processID: Int,
    val recordedUnixMs: Long,
    val recordedElapsedRealtimeMs: Long,
) {
    init {
        require(seed.selectsFallbackIsolation()) {
            "persistent restart suppression seed does not select an isolated fallback wake mode"
        }
        require(
            productionMode == AndroidVpnServiceStartReturnMode.Sticky &&
                selectedMode == AndroidVpnServiceStartReturnMode.NotSticky,
        ) { "persistent restart suppression modes are invalid" }
        require(processID > 0) { "persistent restart suppression PID must be positive" }
        require(recordedUnixMs > 0L) {
            "persistent restart suppression wall clock must be positive"
        }
        require(recordedElapsedRealtimeMs > 0L) {
            "persistent restart suppression monotonic clock must be positive"
        }
    }
}

/**
 * Debug-only interceptor. The seed reader is invoked for every Service return-mode callback so
 * cleanup or a mode change takes effect without restarting this process.
 */
internal class NativeRuntimeProcessDeathPersistentRestartInterceptor(
    private val readSeed: () -> NativeRuntimeProcessDeathPersistentRestartSeed?,
    private val recordSuppression:
        (NativeRuntimeProcessDeathPersistentRestartSuppression) -> Unit,
    private val processID: () -> Int,
    private val wallClock: () -> Long,
    private val elapsedRealtime: () -> Long,
) : AndroidVpnServiceStartReturnModeInterceptor {
    override fun intercept(
        productionMode: AndroidVpnServiceStartReturnMode,
    ): AndroidVpnServiceStartReturnMode {
        val seed = readSeed()
        if (
            productionMode != AndroidVpnServiceStartReturnMode.Sticky ||
            seed?.selectsFallbackIsolation() != true
        ) {
            return productionMode
        }
        val selectedMode = AndroidVpnServiceStartReturnMode.NotSticky
        recordSuppression(
            NativeRuntimeProcessDeathPersistentRestartSuppression(
                seed = seed,
                productionMode = productionMode,
                selectedMode = selectedMode,
                processID = processID(),
                recordedUnixMs = wallClock(),
                recordedElapsedRealtimeMs = elapsedRealtime(),
            ),
        )
        return selectedMode
    }
}

internal object NativeRuntimeProcessDeathPersistentRestartSuppressionEvidencePolicy {
    fun requireOldProcessSuppression(
        evidence: JSONObject?,
        expectedOldPID: Int,
        expectedWakeEvidenceMode: String,
    ): JSONObject {
        require(expectedOldPID > 0) {
            "persistent restart suppression expected PID is invalid"
        }
        require(
            NativeRuntimeProcessDeathPersistentRestartSeed.isFallbackWakeEvidenceMode(
                expectedWakeEvidenceMode,
            ),
        ) {
            "persistent restart suppression expected wake mode is not an isolated fallback"
        }
        val selected = checkNotNull(evidence) {
            "persistent restart suppression evidence is missing for $expectedWakeEvidenceMode"
        }
        check(hasExactSchemaVersion(selected)) {
            "persistent restart suppression evidence schema is invalid"
        }
        check(
            selected.optString("scenario") ==
                NativeRuntimeProcessDeathPersistentRestartSeed.SCENARIO,
        ) { "persistent restart suppression evidence has the wrong scenario" }
        check(selected.optString("wake_evidence_mode") == expectedWakeEvidenceMode) {
            "persistent restart suppression evidence has the wrong fallback wake mode"
        }
        check(selected.optLong("suppressed_callback_count", 0L) > 0L) {
            "persistent restart suppression has no callback"
        }
        check(
            selected.optString("production_mode") ==
                AndroidVpnServiceStartReturnMode.Sticky.wireValue(),
        ) { "persistent restart suppression production mode was not sticky" }
        check(
            selected.optString("selected_mode") ==
                AndroidVpnServiceStartReturnMode.NotSticky.wireValue(),
        ) { "persistent restart suppression selected mode was not non-sticky" }
        check(selected.optInt("pid", -1) == expectedOldPID) {
            "persistent restart was not suppressed in the old PID"
        }
        check(selected.optLong("recorded_unix_ms", 0L) > 0L) {
            "persistent restart suppression wall clock is invalid"
        }
        check(selected.optLong("recorded_elapsed_realtime_ms", 0L) > 0L) {
            "persistent restart suppression monotonic clock is invalid"
        }
        return JSONObject(selected.toString())
    }

    private fun hasExactSchemaVersion(value: JSONObject): Boolean {
        val rawSchemaVersion = value.opt("schema_version") as? Number ?: return false
        return rawSchemaVersion.toLong() ==
            NativeRuntimeProcessDeathPersistentRestartSeed.SCHEMA_VERSION.toLong() &&
            rawSchemaVersion.toDouble() ==
            NativeRuntimeProcessDeathPersistentRestartSeed.SCHEMA_VERSION.toDouble()
    }
}

internal object NativeRuntimeProcessDeathPersistentRestartSuppressionStore {
    private const val EVIDENCE_FILE_NAME =
        "netpilot-native-runtime-persistent-restart-suppression.json"
    private const val MAX_EVIDENCE_BYTES = 64 * 1024

    @Synchronized
    fun record(
        contextFilesDir: File,
        suppression: NativeRuntimeProcessDeathPersistentRestartSuppression,
    ) {
        val file = File(contextFilesDir, EVIDENCE_FILE_NAME)
        val previousCount = readJSONOrNull(file)
            ?.takeIf { evidence ->
                isCompatibleEvidence(evidence, suppression.seed.wakeEvidenceMode)
            }
            ?.optLong("suppressed_callback_count", 0L)
            ?.coerceAtLeast(0L)
            ?: 0L
        check(previousCount < Long.MAX_VALUE) {
            "persistent restart suppression callback count overflowed"
        }
        writeJSON(
            file,
            JSONObject()
                .put("schema_version", suppression.seed.schemaVersion)
                .put("scenario", suppression.seed.scenario)
                .put("wake_evidence_mode", suppression.seed.wakeEvidenceMode)
                .put("suppressed_callback_count", previousCount + 1L)
                .put("production_mode", suppression.productionMode.wireValue())
                .put("selected_mode", suppression.selectedMode.wireValue())
                .put("pid", suppression.processID)
                .put("recorded_unix_ms", suppression.recordedUnixMs)
                .put(
                    "recorded_elapsed_realtime_ms",
                    suppression.recordedElapsedRealtimeMs,
                ),
        )
    }

    @Synchronized
    fun requireOldProcessSuppression(
        contextFilesDir: File,
        expectedOldPID: Int,
        expectedWakeEvidenceMode: String,
    ): JSONObject =
        NativeRuntimeProcessDeathPersistentRestartSuppressionEvidencePolicy
            .requireOldProcessSuppression(
                evidence = readJSONOrNull(File(contextFilesDir, EVIDENCE_FILE_NAME)),
                expectedOldPID = expectedOldPID,
                expectedWakeEvidenceMode = expectedWakeEvidenceMode,
            )

    @Synchronized
    fun clear(contextFilesDir: File) {
        AtomicFile(File(contextFilesDir, EVIDENCE_FILE_NAME)).delete()
    }

    private fun isCompatibleEvidence(
        value: JSONObject,
        expectedWakeEvidenceMode: String,
    ): Boolean {
        val rawSchemaVersion = value.opt("schema_version") as? Number ?: return false
        return rawSchemaVersion.toLong() ==
            NativeRuntimeProcessDeathPersistentRestartSeed.SCHEMA_VERSION.toLong() &&
            rawSchemaVersion.toDouble() ==
            NativeRuntimeProcessDeathPersistentRestartSeed.SCHEMA_VERSION.toDouble() &&
            value.optString("scenario") ==
            NativeRuntimeProcessDeathPersistentRestartSeed.SCENARIO &&
            value.optString("wake_evidence_mode") == expectedWakeEvidenceMode
    }

    private fun readJSONOrNull(file: File): JSONObject? {
        if (!file.isFile || file.length() !in 1..MAX_EVIDENCE_BYTES.toLong()) return null
        return runCatching {
            AtomicFile(file).openRead().bufferedReader(Charsets.UTF_8).use { reader ->
                JSONObject(reader.readText())
            }
        }.getOrNull()
    }

    private fun writeJSON(file: File, value: JSONObject) {
        val bytes = value.toString().toByteArray(Charsets.UTF_8)
        check(bytes.size <= MAX_EVIDENCE_BYTES) {
            "persistent restart suppression evidence exceeds its debug durability limit"
        }
        val atomicFile = AtomicFile(file)
        var output: FileOutputStream? = null
        try {
            output = atomicFile.startWrite()
            output.write(bytes)
            atomicFile.finishWrite(output)
        } catch (failure: Throwable) {
            output?.let(atomicFile::failWrite)
            throw failure
        }
    }
}

private fun AndroidVpnServiceStartReturnMode.wireValue(): String = when (this) {
    AndroidVpnServiceStartReturnMode.NotSticky -> "not_sticky"
    AndroidVpnServiceStartReturnMode.Sticky -> "sticky"
}

/** Installs fallback-only persistent restart suppression from the debug manifest. */
class NativeRuntimeProcessDeathPersistentRestartSuppressionDebugProvider : ContentProvider() {
    override fun onCreate(): Boolean {
        val appContext = checkNotNull(context).applicationContext
        AndroidVpnServiceStartReturnModeInterception.install(
            NativeRuntimeProcessDeathPersistentRestartInterceptor(
                readSeed = {
                    val seedFile = File(
                        appContext.filesDir,
                        NativeRuntimeProcessDeathProbeReceiver.SEED_FILE_NAME,
                    )
                    val content = runCatching {
                        seedFile
                            .takeIf { it.isFile && it.length() in 1..MAX_SEED_BYTES }
                            ?.readText(Charsets.UTF_8)
                    }.getOrNull()
                    NativeRuntimeProcessDeathPersistentRestartSeedCodec.decodeOrNull(content)
                },
                recordSuppression = { suppression ->
                    NativeRuntimeProcessDeathPersistentRestartSuppressionStore.record(
                        appContext.filesDir,
                        suppression,
                    )
                },
                processID = Process::myPid,
                wallClock = System::currentTimeMillis,
                elapsedRealtime = SystemClock::elapsedRealtime,
            ),
        )
        return true
    }

    override fun query(
        uri: Uri,
        projection: Array<out String>?,
        selection: String?,
        selectionArgs: Array<out String>?,
        sortOrder: String?,
    ): Cursor? = null

    override fun getType(uri: Uri): String? = null

    override fun insert(uri: Uri, values: ContentValues?): Uri? = null

    override fun delete(uri: Uri, selection: String?, selectionArgs: Array<out String>?): Int = 0

    override fun update(
        uri: Uri,
        values: ContentValues?,
        selection: String?,
        selectionArgs: Array<out String>?,
    ): Int = 0

    private companion object {
        const val MAX_SEED_BYTES = 64L * 1024L
    }
}

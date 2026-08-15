package app.netpilot.android

import android.content.ContentProvider
import android.content.ContentValues
import android.content.Context
import android.database.Cursor
import android.net.Uri
import android.util.AtomicFile
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.InputStream
import org.json.JSONArray
import org.json.JSONObject

/**
 * Debug-only durable attribution for WorkManager and direct JobScheduler invocations.
 *
 * The record is observer data only. Reporter failures are swallowed by the main Worker diagnostic
 * seam, so this file can neither authorize work nor influence a Worker result or Authority state.
 */
internal object AndroidPlatformDurableRecoveryWakeDebugStore {
    const val FILE_NAME = "netpilot-durable-recovery-worker-invocations.json"

    @Synchronized
    fun record(context: Context, invocation: AndroidPlatformDurableRecoveryWakeInvocation) {
        val file = file(context)
        val document = readDocument(file)
        document.getJSONArray(INVOCATIONS_KEY).put(invocationJSON(invocation))
        writeDocument(file, document)
    }

    @Synchronized
    fun record(
        context: Context,
        invocation: AndroidPlatformDurableRecoveryDeadlineInvocation,
    ) {
        val file = file(context)
        val document = readDocument(file)
        document.getJSONArray(DEADLINE_INVOCATIONS_KEY).put(deadlineInvocationJSON(invocation))
        writeDocument(file, document)
    }

    @Synchronized
    fun snapshot(context: Context): JSONArray = readDocument(file(context)).getJSONArray(
        INVOCATIONS_KEY,
    )

    @Synchronized
    fun deadlineSnapshot(context: Context): JSONArray = readDocument(file(context)).getJSONArray(
        DEADLINE_INVOCATIONS_KEY,
    )

    @Synchronized
    fun clear(context: Context) {
        AtomicFile(file(context)).delete()
    }

    private fun readDocument(file: File): JSONObject {
        val atomicFile = AtomicFile(file)
        val hasState = file.exists() || File("${file.path}.bak").exists() ||
            File("${file.path}.new").exists()
        if (!hasState) return emptyDocument()
        val bytes = atomicFile.openRead().use { input ->
            readBoundedAtomicState(input, "debug durable recovery Worker invocations")
        }
        val document = JSONObject(bytes.toString(Charsets.UTF_8))
        check(document.getInt("schema_version") == SCHEMA_VERSION) {
            "debug durable recovery Worker invocation schema is invalid"
        }
        document.getJSONArray(INVOCATIONS_KEY)
        if (document.optJSONArray(DEADLINE_INVOCATIONS_KEY) == null) {
            document.put(DEADLINE_INVOCATIONS_KEY, JSONArray())
        }
        return document
    }

    private fun writeDocument(file: File, document: JSONObject) {
        val atomicFile = AtomicFile(file)
        val output = atomicFile.startWrite()
        try {
            output.write(document.toString().toByteArray(Charsets.UTF_8))
            atomicFile.finishWrite(output)
        } catch (failure: Throwable) {
            throwAfterAtomicRollback(failure) { atomicFile.failWrite(output) }
        }
    }

    private fun invocationJSON(
        invocation: AndroidPlatformDurableRecoveryWakeInvocation,
    ): JSONObject = JSONObject()
        .put("recorded_unix_ms", invocation.recordedUnixMs)
        .put("pid", invocation.processID)
        .put("work_uuid", invocation.workUUID)
        .put("run_attempt_count", invocation.runAttemptCount)
        .put("tags", JSONArray().also { values ->
            invocation.tags.sorted().forEach(values::put)
        })
        .put("target", targetJSON(invocation.target))

    private fun targetJSON(target: AndroidPlatformDurableRecoveryWakeTarget): JSONObject =
        when (target) {
            AndroidPlatformDurableRecoveryWakeTarget.AllNativeEffects -> JSONObject()
                .put("scope", "all_native_effects")
            is AndroidPlatformDurableRecoveryWakeTarget.ExactEffect -> JSONObject()
                .put("scope", "exact_effect")
                .put("effect_id", target.effectID)
                .put("next_attempt", target.nextAttempt)
                .put("lease_until_unix_ms", target.leaseUntilUnixMs)
        }

    private fun deadlineInvocationJSON(
        invocation: AndroidPlatformDurableRecoveryDeadlineInvocation,
    ): JSONObject = JSONObject()
        .put("recorded_unix_ms", invocation.recordedUnixMs)
        .put("pid", invocation.processID)
        .put("job_id", invocation.slot.jobID)
        .put("slot", invocation.slot.name.lowercase())
        .put("token", invocation.baton.token)
        .put("ordinal", invocation.baton.ordinal)
        .put("rearm_confirmed", invocation.rearmConfirmed)

    private fun emptyDocument(): JSONObject = JSONObject()
        .put("schema_version", SCHEMA_VERSION)
        .put(INVOCATIONS_KEY, JSONArray())
        .put(DEADLINE_INVOCATIONS_KEY, JSONArray())

    private fun file(context: Context): File = File(context.filesDir, FILE_NAME)

    private const val SCHEMA_VERSION = 1
    private const val INVOCATIONS_KEY = "invocations"
    private const val DEADLINE_INVOCATIONS_KEY = "deadline_invocations"
}

private const val DEBUG_ATOMIC_STATE_MAX_BYTES = 4 * 1024 * 1024
private const val DEBUG_ATOMIC_READ_BUFFER_BYTES = 16 * 1024

private fun readBoundedAtomicState(input: InputStream, stateName: String): ByteArray {
    val output = ByteArrayOutputStream()
    val buffer = ByteArray(DEBUG_ATOMIC_READ_BUFFER_BYTES)
    var total = 0
    while (true) {
        val count = input.read(buffer)
        if (count < 0) break
        if (count == 0) {
            val single = input.read()
            if (single < 0) break
            check(total < DEBUG_ATOMIC_STATE_MAX_BYTES) {
                "$stateName exceeds the $DEBUG_ATOMIC_STATE_MAX_BYTES-byte debug durability limit"
            }
            output.write(single)
            total += 1
            continue
        }
        check(count <= DEBUG_ATOMIC_STATE_MAX_BYTES - total) {
            "$stateName exceeds the $DEBUG_ATOMIC_STATE_MAX_BYTES-byte debug durability limit"
        }
        output.write(buffer, 0, count)
        total += count
    }
    return output.toByteArray()
}

private fun throwAfterAtomicRollback(primary: Throwable, rollback: () -> Unit): Nothing {
    try {
        rollback()
    } catch (rollbackFailure: Throwable) {
        primary.addSuppressed(rollbackFailure)
    }
    throw primary
}

/** Installs the debug reporter before a JobService can construct the WorkManager Worker. */
class AndroidPlatformDurableRecoveryWakeDebugProvider : ContentProvider() {
    override fun onCreate(): Boolean {
        val appContext = checkNotNull(context).applicationContext
        AndroidPlatformDurableRecoveryWakeDiagnostics.install(
            AndroidPlatformDurableRecoveryWakeInvocationReporter { invocation ->
                AndroidPlatformDurableRecoveryWakeDebugStore.record(appContext, invocation)
            },
        )
        AndroidPlatformDurableRecoveryDeadlineDiagnostics.install(
            AndroidPlatformDurableRecoveryDeadlineInvocationReporter { invocation ->
                AndroidPlatformDurableRecoveryWakeDebugStore.record(appContext, invocation)
            },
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
}

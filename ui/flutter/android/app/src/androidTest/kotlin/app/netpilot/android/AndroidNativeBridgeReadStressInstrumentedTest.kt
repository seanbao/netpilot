package app.netpilot.android

import android.os.Bundle
import android.os.SystemClock
import android.system.Os
import android.system.OsConstants
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import io.nekohasekai.mihomo.Mihomo
import java.io.File
import java.io.FileOutputStream
import java.security.MessageDigest
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

/**
 * Exercises the actual ARM64 C -> Go -> C pointer-bearing return slots. No Core,
 * runtime acquisition, Init/Shutdown, tunnel/config write or observation ACK.
 * A native abort cannot execute finally, so each batch has a durable checkpoint.
 */
@RunWith(AndroidJUnit4::class)
class AndroidNativeBridgeReadStressInstrumentedTest {
    @Test
    fun nativeReadCallbacksSurviveBoundedPressure() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        val args = InstrumentationRegistry.getArguments()
        val runID = requireNotNull(args.getString("netpilot_jni_stress_run_id"))
        require(Regex("[0-9a-f]{16,32}").matches(runID))
        fun suppliedHash(name: String): String = requireNotNull(args.getString(name)).also {
            require(Regex("[0-9a-f]{64}").matches(it)) { "$name must be a root-verified SHA256" }
        }
        val expectedAPK = suppliedHash("netpilot_jni_stress_apk_sha256")
        val sourceHash = suppliedHash("netpilot_jni_stress_source_sha256")
        val aarHash = suppliedHash("netpilot_jni_stress_aar_sha256")
        val expectedGo = requireNotNull(args.getString("netpilot_jni_stress_go_version"))
        require(Regex("go1\\.[0-9]+\\.[0-9]+").matches(expectedGo))
        // Hash the installed base APK independently; source/AAR/compiler binding
        // remains the external root's artifact proof, not an invented native API.
        val actualAPK = fileSHA256(File(context.applicationInfo.sourceDir))
        assertEquals("installed APK differs from supplied artifact proof", expectedAPK, actualAPK)
        val directory = File(context.noBackupFilesDir, "native-jni-stress/$runID")
        check(!directory.exists()) { "a prior stress report for this run already exists" }
        check(directory.mkdirs())
        val reportFile = File(directory, "report.json")
        val relativePath = "native-jni-stress/$runID/report.json"
        val started = SystemClock.elapsedRealtime()
        val report = JSONObject().put("schema_version", 1).put("run_id", runID)
            .put("status", "started").put("passed", false)
            .put("pid", android.os.Process.myPid())
            .put("started_unix_ms", System.currentTimeMillis())
            .put("installed_apk_sha256", actualAPK)
            .put("external_source_sha256", sourceHash).put("external_aar_sha256", aarHash)
            .put("external_go_version", expectedGo)
            .put("artifact_binding", "installed APK hash checked; source/AAR/Go version supplied by root artifact proof")
            .put("planned_call_count", CALL_COUNT).put("completed_call_count", 0)
            .put("returned_utf8_bytes", 0).put("max_duration_ms", TIME_LIMIT_MS)
            .put("go_gc_count", JSONObject.NULL).put("go_gc_evidence", "not_exposed_by_existing_native_API")
            .put("native_configuration_or_tunnel_writes", false).put("ack_or_drain_called", false)
        fun checkpoint() {
            report.put("elapsed_ms", SystemClock.elapsedRealtime() - started)
            writeReport(reportFile, report)
            instrumentation.sendStatus(0, Bundle().apply {
                putString("netpilot_jni_stress_report_path", relativePath)
                putInt("netpilot_jni_stress_completed", report.getInt("completed_call_count"))
            })
        }
        checkpoint() // Before the first JNI class call.
        var completed = 0
        var returnedBytes = 0L
        try {
            val limits = intArrayOf(1, 16, 128)
            while (completed < CALL_COUNT) {
                check(SystemClock.elapsedRealtime() - started < TIME_LIMIT_MS) {
                    "JNI read stress exceeded its time bound before completing all calls"
                }
                val limit = limits[(completed / 2) % limits.size]
                val encoded = if (completed % 2 == 0) {
                    Mihomo.readDNSObservationsJSON(limit)
                } else {
                    Mihomo.readRouteAttemptObservationsJSON(limit)
                }
                completed++
                returnedBytes += encoded.toByteArray(Charsets.UTF_8).size
                val payload = JSONObject(encoded)
                assertTrue("missing buffer epoch", payload.getString("buffer_epoch").isNotBlank())
                assertTrue("batch exceeds native read capacity", payload.getJSONArray("entries").length() <= 128)
                assertEquals(payload.getString("buffer_epoch"), payload.getJSONObject("status").getString("buffer_epoch"))
                if (completed % CHECKPOINT_CALLS == 0) {
                    report.put("completed_call_count", completed).put("returned_utf8_bytes", returnedBytes)
                    checkpoint()
                }
            }
            report.put("status", "complete").put("passed", true)
        } catch (failure: Throwable) {
            // Keep only the exception class. Native error messages or payloads
            // may contain destination details and do not belong in this report.
            report.put("status", "failed").put("failure_class", failure.javaClass.simpleName)
            throw failure
        } finally {
            report.put("completed_call_count", completed).put("returned_utf8_bytes", returnedBytes)
            checkpoint()
        }
        assertEquals(CALL_COUNT, completed)
    }

    private fun fileSHA256(file: File): String {
        val digest = MessageDigest.getInstance("SHA-256")
        file.inputStream().use { input ->
            val buffer = ByteArray(64 * 1024)
            while (true) {
                val count = input.read(buffer)
                if (count < 0) break
                digest.update(buffer, 0, count)
            }
        }
        return digest.digest().joinToString("") { "%02x".format(it) }
    }

    private fun writeReport(target: File, report: JSONObject) {
        val staged = File(target.parentFile, "report.json.next")
        FileOutputStream(staged).use { output ->
            output.write(report.toString(2).toByteArray(Charsets.UTF_8))
            output.fd.sync()
        }
        Os.rename(staged.absolutePath, target.absolutePath)
        val directoryFD = Os.open(requireNotNull(target.parentFile).absolutePath, OsConstants.O_RDONLY, 0)
        try {
            check(OsConstants.S_ISDIR(Os.fstat(directoryFD).st_mode))
            Os.fsync(directoryFD)
        } finally {
            Os.close(directoryFD)
        }
    }

    private companion object {
        const val CALL_COUNT = 100_000
        const val CHECKPOINT_CALLS = 1_000
        const val TIME_LIMIT_MS = 120_000L
    }
}

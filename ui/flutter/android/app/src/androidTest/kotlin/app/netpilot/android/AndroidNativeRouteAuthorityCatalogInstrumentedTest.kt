package app.netpilot.android

import android.os.Bundle
import android.os.SystemClock
import android.system.Os
import android.system.OsConstants
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import java.io.File
import java.io.FileOutputStream
import java.security.MessageDigest
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith

/**
 * Requires an already active same-process native runtime. It does not initialize,
 * start, stop, apply configuration, mutate profiles, or ACK/drain observations.
 * Begin publishes bounded catalog inspection state, so this is a control-plane
 * capture probe, not a stateless read. Unavailable runtime is a failed probe.
 */
@RunWith(AndroidJUnit4::class)
class AndroidNativeRouteAuthorityCatalogInstrumentedTest {
    @Test
    fun capturesActualNativeCatalogWithStablePagesAndFinalSource() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        val args = InstrumentationRegistry.getArguments()
        val runID = requireNotNull(args.getString("netpilot_catalog_probe_run_id"))
        require(Regex("[0-9a-f]{16,32}").matches(runID))
        fun hashArg(name: String): String = requireNotNull(args.getString(name)).also {
            require(Regex("[0-9a-f]{64}").matches(it))
        }
        val expectedAPK = hashArg("netpilot_catalog_probe_apk_sha256")
        val sourceSHA = hashArg("netpilot_catalog_probe_source_sha256")
        val aarSHA = hashArg("netpilot_catalog_probe_aar_sha256")
        val actualAPK = File(context.applicationInfo.sourceDir).inputStream().use { input ->
            val digest = MessageDigest.getInstance("SHA-256")
            val buffer = ByteArray(65536)
            while (true) {
                val count = input.read(buffer)
                if (count < 0) break
                digest.update(buffer, 0, count)
            }
            digest.digest().joinToString("") { "%02x".format(it) }
        }
        assertEquals("installed APK must match the external build proof", expectedAPK, actualAPK)
        val directory = File(context.noBackupFilesDir, "native-catalog-probe/$runID")
        check(!directory.exists() && directory.mkdirs()) { "probe run must be new" }
        val reportFile = File(directory, "report.json")
        val started = SystemClock.elapsedRealtime()
        val report = JSONObject().put("schema_version", 1).put("run_id", runID).put("status", "started").put("passed", false)
            .put("pid", android.os.Process.myPid()).put("started_unix_ms", System.currentTimeMillis())
            .put("installed_apk_sha256", actualAPK).put("external_source_sha256", sourceSHA).put("external_aar_sha256", aarSHA)
            .put("artifact_binding", "installed APK verified; source/AAR binding supplied by root build proof")
            .put("capture_publishes_inspection_state", true).put("configuration_tunnel_profile_writes", false)
            .put("ack_or_drain_called", false).put("core_admission_or_execution_proven", false)
            .put("completed_pages", 0).put("completed_rows", 0).put("returned_utf8_bytes", 0).put("max_duration_ms", 120000)
        fun checkpoint() {
            report.put("elapsed_ms", SystemClock.elapsedRealtime() - started)
            val staged = File(directory, "report.json.next")
            FileOutputStream(staged).use { out -> out.write(report.toString(2).toByteArray(Charsets.UTF_8)); out.fd.sync() }
            Os.rename(staged.absolutePath, reportFile.absolutePath)
            val dirFD = Os.open(directory.absolutePath, OsConstants.O_RDONLY, 0)
            try { Os.fsync(dirFD) } finally { Os.close(dirFD) }
            instrumentation.sendStatus(0, Bundle().apply {
                putString("netpilot_catalog_probe_report_path", "native-catalog-probe/$runID/report.json")
                putInt("netpilot_catalog_probe_completed_pages", report.getInt("completed_pages"))
            })
        }
        fun checkTime() { check(SystemClock.elapsedRealtime() - started < 120000) { "catalog probe time bound exceeded" } }
        checkpoint()
        try {
            checkTime()
            val native = AndroidMihomoRouteAuthorityCatalogNative
            val rawHeader = native.begin()
            val header = AndroidNativeRouteAuthorityCodec.header(rawHeader)
            report.put("capture_id", header.captureID).put("native_epoch", java.lang.Long.toUnsignedString(header.source.nativeEpoch))
                .put("rule_revision", header.source.ruleRevision).put("proxy_revision", header.source.proxyRevision)
                .put("actual_loaded_artifact_sha256", header.loadedArtifactSHA256)
                .put("native_runtime_token", header.nativeRuntimeToken)
                .put("actual_rule_object_count", header.ruleObjectCount).put("binding_count", header.bindingCount)
                .put("declared_page_count", header.pages.size).put("raw_header_sha256", digest(rawHeader))
            checkpoint()
            var count = 0
            var byteCount = AndroidNativeRouteAuthorityCodec.utf8(rawHeader).size
            val identities = mutableSetOf<List<Any>>()
            val objects = mutableSetOf<Pair<String, Int>>()
            header.pages.forEachIndexed { index, descriptor ->
                checkTime()
                val raw = native.page(header.captureID, descriptor.offset)
                val rows = AndroidNativeRouteAuthorityCodec.page(raw, header, descriptor)
                rows.forEach { row ->
                    check(identities.add(listOf(row.ruleSpace, row.ruleIndex, row.ruleFingerprint, row.originalAdapter)))
                    objects.add(row.ruleSpace to row.ruleIndex)
                }
                count += rows.size
                byteCount += AndroidNativeRouteAuthorityCodec.utf8(raw).size
                report.put("completed_pages", index + 1).put("completed_rows", count).put("returned_utf8_bytes", byteCount)
                checkpoint()
            }
            assertEquals(header.bindingCount, count)
            check(objects.size <= header.ruleObjectCount)
            checkTime()
            assertEquals("native source changed during capture", rawHeader, native.validate(header.captureID))
            report.put("status", "complete").put("passed", true).put("final_source_validation", true)
        } catch (failure: Throwable) {
            // No rule names, provider names, payloads, or native error text in the report.
            report.put("status", "failed_or_unavailable").put("failure_class", failure.javaClass.simpleName)
            throw failure
        } finally { checkpoint() }
    }

    private fun digest(value: String): String = "sha256:" + MessageDigest.getInstance("SHA-256")
        .digest(AndroidNativeRouteAuthorityCodec.utf8(value)).joinToString("") { "%02x".format(it) }
}

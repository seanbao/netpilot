package app.netpilot.android

import android.app.Activity
import android.content.BroadcastReceiver
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Handler
import android.os.Looper
import android.os.Process
import android.os.SystemClock
import java.io.File
import java.io.FileOutputStream
import org.json.JSONObject

internal data class NativeRuntimeProcessIdentity(
    val pid: Int,
    val startTicks: Long,
    val processName: String,
    val state: Char,
    val uid: Int,
)

/** Exact Linux process identity shared by the fenced process and its debug-only killer. */
internal object NativeRuntimeProcessIdentityReader {
    fun read(pid: Int): NativeRuntimeProcessIdentity? = runCatching {
        require(pid > 0) { "native process identity pid must be positive" }
        val firstStartTicks = parseStartTicks(File("/proc/$pid/stat").readText())
        val status = File("/proc/$pid/status").readText()
        val processName = File("/proc/$pid/cmdline")
            .readText(Charsets.UTF_8)
            .trimEnd('\u0000')
        val secondStartTicks = parseStartTicks(File("/proc/$pid/stat").readText())
        require(firstStartTicks == secondStartTicks) {
            "native process identity changed while it was sampled"
        }
        NativeRuntimeProcessIdentity(
            pid = pid,
            startTicks = firstStartTicks,
            processName = processName.also { require(it.isNotBlank()) },
            state = parseState(status),
            uid = parseUID(status),
        )
    }.getOrNull()

    internal fun parseStartTicks(stat: String): Long {
        val close = stat.lastIndexOf(')')
        require(close > 0) { "native process stat comm field is malformed" }
        val tail = stat.substring(close + 1).trim().split(Regex("\\s+"))
        // tail[0] is field 3 (state); Linux field 22 (starttime) is tail[19].
        require(tail.size > 19) { "native process stat omits starttime" }
        return tail[19].toLong().also { require(it > 0) }
    }

    internal fun parseState(status: String): Char {
        val value = status.lineSequence()
            .firstOrNull { it.startsWith("State:") }
            ?.substringAfter("State:")
            ?.trim()
            ?.firstOrNull()
        return requireNotNull(value) { "native process status omits state" }
    }

    internal fun parseUID(status: String): Int {
        val values = status.lineSequence()
            .firstOrNull { it.startsWith("Uid:") }
            ?.substringAfter("Uid:")
            ?.trim()
            ?.split(Regex("\\s+"))
            ?.map(String::toInt)
        require(values?.size == 4 && values.distinct().size == 1) {
            "native process status does not expose one exact four-field uid"
        }
        return values.first()
    }
}

/**
 * Debug-only independent process that delivers exact same-app-UID SIGKILL semantics.
 *
 * Android SELinux intentionally prevents an adb `run-as` domain from signalling the real
 * `untrusted_app` process even when their numeric UIDs match. This receiver runs in a separate
 * process of the same application/domain, verifies the frozen PID plus Linux start time, and uses
 * the stable Android [Process.killProcess] API. It never force-stops the package or touches jobs.
 */
class NativeRuntimeProcessDeathKillReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val terminateKillerAfterReturn = intent.action == ACTION_NATIVE_RUNTIME_KILL
        val outcome = runCatching {
            when (intent.action) {
                ACTION_NATIVE_RUNTIME_KILL -> {
                    killFrozenProcess(context.applicationContext, intent)
                    "native_runtime_process_death_killed"
                }
                ACTION_QUERY_TILE_COMPONENT_STATE -> queryTileComponentState(
                    context.applicationContext,
                )
                ACTION_SET_TILE_COMPONENT_STATE -> setTileComponentState(
                    context.applicationContext,
                    intent,
                )
                else -> error("native process-death killer received an unsupported action")
            }
        }
        resultCode = if (outcome.isSuccess) Activity.RESULT_OK else Activity.RESULT_CANCELED
        resultData = outcome.fold(
            onSuccess = { it },
            onFailure = { error ->
                "native_runtime_process_death_kill_failed:" +
                    AndroidRuntimeApplyOutcome.sanitizeError(
                        error.message ?: error.javaClass.simpleName,
                    )
            },
        )
        if (outcome.isSuccess && terminateKillerAfterReturn) {
            val killerPID = Process.myPid()
            check(Handler(Looper.getMainLooper()).post {
                Process.killProcess(killerPID)
            }) { "native process-death killer main looper rejected self-termination" }
        }
    }

    private fun queryTileComponentState(context: Context): String {
        val state = context.packageManager.getComponentEnabledSetting(
            ComponentName(context, NetpilotQuickSettingsTileService::class.java),
        )
        require(state in 0..4) { "quick-settings tile component state is invalid: $state" }
        return "native_runtime_tile_component_state:$state"
    }

    private fun setTileComponentState(context: Context, intent: Intent): String {
        val requested = intent.getIntExtra(EXTRA_TILE_COMPONENT_STATE, -1)
        require(requested in 0..4) {
            "requested quick-settings tile component state is invalid: $requested"
        }
        val component = ComponentName(context, NetpilotQuickSettingsTileService::class.java)
        context.packageManager.setComponentEnabledSetting(
            component,
            requested,
            PackageManager.DONT_KILL_APP,
        )
        val observed = context.packageManager.getComponentEnabledSetting(component)
        check(observed == requested) {
            "quick-settings tile component state did not converge: $observed != $requested"
        }
        return "native_runtime_tile_component_state_set:$observed"
    }

    private fun killFrozenProcess(context: Context, intent: Intent) {
        val requestedPID = intent.getIntExtra(EXTRA_OLD_PID, -1)
        require(requestedPID > 0) { "native process-death kill pid is invalid" }
        val frozen = JSONObject(
            File(context.filesDir, NativeRuntimeProcessDeathProbe.FREEZE_FILE_NAME)
                .readText(Charsets.UTF_8),
        )
        require(frozen.getBoolean("ok") && frozen.getString("freeze_phase") == "frozen") {
            "native process-death target is not behind the frozen repository fence"
        }
        require(frozen.getInt("old_pid") == requestedPID) {
            "native process-death kill pid differs from frozen evidence"
        }
        val expectedStartTicks = frozen.getLong("old_process_start_ticks")
        require(expectedStartTicks > 0) {
            "native process-death frozen start time is invalid"
        }
        val target = requireNotNull(NativeRuntimeProcessIdentityReader.read(requestedPID)) {
            "native process-death target is no longer live"
        }
        val killer = requireNotNull(NativeRuntimeProcessIdentityReader.read(Process.myPid())) {
            "native process-death killer cannot read its own process identity"
        }
        require(target.startTicks == expectedStartTicks) {
            "native process-death target PID was reused"
        }
        require(target.processName == context.packageName) {
            "native process-death target is not the default application process"
        }
        require(target.uid == Process.myUid() && killer.uid == Process.myUid()) {
            "native process-death target and killer are not one application UID"
        }
        require(
            killer.pid != target.pid &&
                killer.processName == "${context.packageName}:native_runtime_killer",
        ) { "native process-death killer is not the independent debug process" }
        require(target.state !in setOf('T', 't', 'Z', 'X', 'x')) {
            "native process-death target is stopped or dead: ${target.state}"
        }

        val requestedUnixMs = System.currentTimeMillis()
        val requestedElapsedMs = SystemClock.elapsedRealtime()
        Process.killProcess(target.pid)
        val deadline = requestedElapsedMs + PROCESS_EXIT_TIMEOUT_MS
        while (SystemClock.elapsedRealtime() < deadline) {
            val current = NativeRuntimeProcessIdentityReader.read(target.pid)
            if (current == null || current.startTicks != target.startTicks) break
            SystemClock.sleep(PROCESS_EXIT_POLL_MS)
        }
        val remaining = NativeRuntimeProcessIdentityReader.read(target.pid)
        check(remaining == null || remaining.startTicks != target.startTicks) {
            "native process-death target did not exit after exact SIGKILL"
        }
        val observedUnixMs = System.currentTimeMillis()
        val observedElapsedMs = SystemClock.elapsedRealtime()
        val evidence = JSONObject()
            .put("schema_version", 1)
            .put("ok", true)
            .put("scenario", "native_runtime_process_death")
            .put("target_pid", target.pid)
            .put("target_start_ticks", target.startTicks)
            .put("target_process_name", target.processName)
            .put("target_state_before_kill", target.state.toString())
            .put("target_uid", target.uid)
            .put("killer_pid", killer.pid)
            .put("killer_start_ticks", killer.startTicks)
            .put("killer_process_name", killer.processName)
            .put("kill_api", "android.os.Process.killProcess")
            .put("kill_signal", "SIGKILL")
            .put("package_force_stopped", false)
            .put("kill_requested_unix_ms", requestedUnixMs)
            .put("kill_requested_elapsed_ms", requestedElapsedMs)
            .put("kill_observed_unix_ms", observedUnixMs)
            .put("kill_observed_elapsed_ms", observedElapsedMs)
            .put("target_exit_observed", true)
        writeAtomically(File(context.filesDir, EVIDENCE_FILE_NAME), evidence.toString())
    }

    private fun writeAtomically(file: File, content: String) {
        val temporary = File(file.parentFile, ".${file.name}.tmp-${Process.myPid()}")
        FileOutputStream(temporary).use { output ->
            output.write(content.toByteArray(Charsets.UTF_8))
            output.fd.sync()
        }
        check(temporary.renameTo(file)) { "cannot publish ${file.name}" }
    }

    companion object {
        const val ACTION_NATIVE_RUNTIME_KILL =
            "app.netpilot.android.DEBUG_NATIVE_RUNTIME_PROCESS_DEATH_KILL"
        const val ACTION_QUERY_TILE_COMPONENT_STATE =
            "app.netpilot.android.DEBUG_NATIVE_RUNTIME_QUERY_TILE_COMPONENT_STATE"
        const val ACTION_SET_TILE_COMPONENT_STATE =
            "app.netpilot.android.DEBUG_NATIVE_RUNTIME_SET_TILE_COMPONENT_STATE"
        const val EXTRA_OLD_PID = "netpilot_old_pid"
        const val EXTRA_TILE_COMPONENT_STATE = "netpilot_tile_component_state"
        const val EVIDENCE_FILE_NAME = "netpilot-native-runtime-process-kill.json"
        private const val PROCESS_EXIT_TIMEOUT_MS = 5_000L
        private const val PROCESS_EXIT_POLL_MS = 10L
    }
}

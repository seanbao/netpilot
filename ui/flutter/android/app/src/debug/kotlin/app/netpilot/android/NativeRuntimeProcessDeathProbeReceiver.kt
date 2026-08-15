package app.netpilot.android

import android.app.Activity
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.os.Handler
import android.os.Looper
import java.io.File

/**
 * A debug-build-only diagnostics boundary for the native runtime process-death gate.
 *
 * The receiver is intentionally kept out of release builds. It lets adb inspect
 * the recovered service process without creating MainActivity or running
 * a second instrumentation session, either of which would weaken the process
 * restart evidence.
 */
class NativeRuntimeProcessDeathProbeReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        when (intent.action) {
            ACTION_NATIVE_RUNTIME_START -> nativeRuntimeStart(context.applicationContext, intent)
            ACTION_NATIVE_RUNTIME_QUIESCE -> nativeRuntimeQuiesce()
            ACTION_NATIVE_RUNTIME_FREEZE -> nativeRuntimeFreeze()
            ACTION_NATIVE_RUNTIME_PROBE -> nativeRuntimeProbe(context.applicationContext)
            ACTION_CLEANUP -> cleanup(context.applicationContext)
            else -> {
                resultCode = Activity.RESULT_CANCELED
                resultData = "unsupported_action"
            }
        }
    }

    private fun nativeRuntimeFreeze() {
        val outcome = runCatching {
            val releaseAfterReceiverReturn =
                NativeRuntimeProcessDeathProbe.prepareForcedFreezeAfterQuiesce()
            check(Handler(Looper.getMainLooper()).post(releaseAfterReceiverReturn)) {
                "main looper rejected the forced freeze handoff"
            }
            "native_runtime_process_death_freeze_requested"
        }
        resultCode = if (outcome.isSuccess) Activity.RESULT_OK else Activity.RESULT_CANCELED
        resultData = outcome.fold(
            onSuccess = { it },
            onFailure = { error ->
                "native_runtime_freeze_failed:" +
                    (error.message ?: error.javaClass.simpleName)
            },
        )
    }

    private fun nativeRuntimeQuiesce() {
        val outcome = runCatching {
            val releaseAfterReceiverReturn =
                NativeRuntimeProcessDeathProbe.prepareForcedRecoveryQuiesce()
            check(Handler(Looper.getMainLooper()).post(releaseAfterReceiverReturn)) {
                "main looper rejected the forced recovery quiesce handoff"
            }
            "native_runtime_process_death_quiesce_requested"
        }
        resultCode = if (outcome.isSuccess) Activity.RESULT_OK else Activity.RESULT_CANCELED
        resultData = outcome.fold(
            onSuccess = { it },
            onFailure = { error ->
                "native_runtime_quiesce_failed:" +
                    (error.message ?: error.javaClass.simpleName)
            },
        )
    }

    private fun nativeRuntimeStart(context: Context, intent: Intent) {
        val outcome = runCatching {
            val wakeEvidenceMode = NativeRuntimeProcessDeathWakeEvidenceMode.fromWireValue(
                intent.getStringExtra(EXTRA_WAKE_EVIDENCE_MODE)
                    ?: NativeRuntimeProcessDeathWakeEvidenceMode
                        .StickyAuthorityRecovery.wireValue,
            )
            NativeRuntimeProcessDeathProbe.requestScenario(context, wakeEvidenceMode)
            "native_runtime_process_death_requested"
        }
        resultCode = if (outcome.isSuccess) Activity.RESULT_OK else Activity.RESULT_CANCELED
        resultData = outcome.fold(
            onSuccess = { it },
            onFailure = { error ->
                "native_runtime_start_failed:" +
                    (error.message ?: error.javaClass.simpleName)
            },
        )
    }

    private fun nativeRuntimeProbe(context: Context) {
        val evidence = NativeRuntimeProcessDeathProbe.publishRecoveryEvidence(context)
        resultCode = if (evidence.optBoolean("ok")) Activity.RESULT_OK else Activity.RESULT_CANCELED
        resultData = if (evidence.optBoolean("ok")) {
            "native_runtime_recovery_ready"
        } else {
            "native_runtime_recovery_pending"
        }
    }

    private fun cleanup(context: Context) {
        context.stopService(Intent(context, NetpilotVpnService::class.java))
        File(context.filesDir, SEED_FILE_NAME).delete()
        NativeRuntimeProcessDeathProbe.cleanup(context)
        resultCode = Activity.RESULT_OK
        resultData = "cleanup_requested"
    }

    companion object {
        const val ACTION_CLEANUP =
            "app.netpilot.android.DEBUG_NATIVE_RUNTIME_PROCESS_DEATH_CLEANUP"
        const val ACTION_NATIVE_RUNTIME_START =
            "app.netpilot.android.DEBUG_NATIVE_RUNTIME_PROCESS_DEATH_START"
        const val ACTION_NATIVE_RUNTIME_FREEZE =
            "app.netpilot.android.DEBUG_NATIVE_RUNTIME_PROCESS_DEATH_FREEZE"
        const val ACTION_NATIVE_RUNTIME_QUIESCE =
            "app.netpilot.android.DEBUG_NATIVE_RUNTIME_PROCESS_DEATH_QUIESCE"
        const val ACTION_NATIVE_RUNTIME_PROBE =
            "app.netpilot.android.DEBUG_NATIVE_RUNTIME_PROCESS_DEATH_PROBE"
        const val EXTRA_WAKE_EVIDENCE_MODE = "netpilot_wake_evidence_mode"
        const val SEED_FILE_NAME = "netpilot-native-runtime-process-death-seed.json"
    }
}

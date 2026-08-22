package app.netpilot.android

import android.content.Intent
import android.os.ParcelFileDescriptor
import android.os.SystemClock
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.SchemaMetadata
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

/** Proves real Flutter startup traffic crosses BasicMessageChannel into MainActivity. */
@RunWith(AndroidJUnit4::class)
class ControlV1MainActivityInstrumentedTest {
    @Test
    fun flutterStartupUsesAuthoritativeHostSnapshotAndTypedCoreReads() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        val launchIntent = requireNotNull(
            context.packageManager.getLaunchIntentForPackage(context.packageName),
        ) { "target package has no launch activity" }.apply {
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TASK)
        }

        AndroidControlV1UsageTracker.resetForConnectedTest()
        // startActivitySync waits for MessageQueue.IdleHandler. A Flutter surface can keep
        // scheduling frames indefinitely on a software-only emulator even though MainActivity
        // is created and the control.v1 startup exchange is healthy. Observe the concrete
        // Activity creation instead; the typed-operation assertions below remain the readiness
        // contract and do not depend on framework queue idleness.
        val monitor = instrumentation.addMonitor(MainActivity::class.java.name, null, false)
        var observedActivity: android.app.Activity? = null
        try {
            val component = requireNotNull(launchIntent.component) {
                "launch intent has no explicit component"
            }.flattenToShortString()
            val action = requireNotNull(launchIntent.action) {
                "launch intent has no action"
            }
            val command = buildString {
                append("am start -W")
                append(" -a ")
                append(shellSingleQuote(action))
                for (category in launchIntent.categories.orEmpty()) {
                    append(" -c ")
                    append(shellSingleQuote(category))
                }
                append(" -f 0x")
                append(launchIntent.flags.toString(16))
                append(" -n ")
                append(shellSingleQuote(component))
                append("; rc=\$?; echo netpilot_activity_launch_rc=\$rc")
            }
            val output = instrumentation.uiAutomation
                .executeShellCommand(encodedUiAutomationShellCommand(command))
                .let { descriptor ->
                    ParcelFileDescriptor.AutoCloseInputStream(descriptor)
                        .bufferedReader()
                        .use { it.readText() }
                }
            assertTrue(
                "shell launch did not report success: ${output.take(1_000)}",
                Regex("(?m)^Status:\\s*ok\\s*$").containsMatchIn(output) &&
                    Regex("(?m)^netpilot_activity_launch_rc=0\\s*$")
                        .containsMatchIn(output),
            )
            val activity = requireNotNull(
                instrumentation.waitForMonitorWithTimeout(monitor, ACTIVITY_CREATE_TIMEOUT_MS),
            ) { "MainActivity was not created within ${ACTIVITY_CREATE_TIMEOUT_MS}ms" }
            observedActivity = activity
            assertTrue("launch intent did not resolve to MainActivity", activity is MainActivity)
            assertTrue(
                "Flutter did not render its first UI within ${FLUTTER_UI_TIMEOUT_MS}ms",
                (activity as MainActivity).awaitFirstFlutterUi(FLUTTER_UI_TIMEOUT_MS),
            )

            val negotiated = waitForNegotiation()
            assertTrue("Dart client never negotiated control.v1: $negotiated", negotiated.negotiationCount >= 1L)
            assertEquals(SchemaMetadata.SCHEMA_FINGERPRINT, negotiated.schemaFingerprint)
            assertEquals("netpilot-flutter", negotiated.clientName)

            val snapshot = waitForTypedStartupReads()
            assertTrue(
                "Dart startup did not read the authoritative Host snapshot: $snapshot",
                snapshot.count(Operation.OPERATION_GET_HOST_SNAPSHOT) >= 1L,
            )
            assertTrue(
                "Dart startup did not read typed notification permission status: $snapshot",
                snapshot.count(Operation.OPERATION_GET_NOTIFICATION_PERMISSION_STATUS) >= 1L,
            )
            assertEquals(
                "startup restored the retired standalone preferences read: $snapshot",
                0L,
                snapshot.count(Operation.OPERATION_LOAD_UI_PREFERENCES),
            )
            assertEquals(
                "startup restored the retired standalone tunnel read: $snapshot",
                0L,
                snapshot.count(Operation.OPERATION_GET_TUNNEL_STATUS),
            )
            assertEquals(
                "startup restored optional Host command pagination: $snapshot",
                0L,
                snapshot.count(Operation.OPERATION_LIST_HOST_COMMANDS),
            )
            assertTrue(
                "Dart startup did not scan the durable mutation journal: $snapshot",
                snapshot.count(Operation.OPERATION_LIST_MUTATIONS) >= 1L,
            )
            assertTrue(
                "Dart startup did not load the authoritative profile workspace: $snapshot",
                snapshot.count(Operation.OPERATION_LIST_PROFILES) >= 1L,
            )
            assertEquals(
                "startup must not create a replacement profile mutation: $snapshot",
                0L,
                snapshot.count(Operation.OPERATION_SAVE_PROFILE),
            )
            assertEquals(
                "startup must not reactivate a profile through a mutation: $snapshot",
                0L,
                snapshot.count(Operation.OPERATION_ACTIVATE_PROFILE),
            )
        } finally {
            observedActivity?.let { activity ->
                instrumentation.runOnMainSync { activity.finishAndRemoveTask() }
            }
            instrumentation.removeMonitor(monitor)
        }
    }

    private fun waitForNegotiation(): AndroidControlV1UsageSnapshot {
        val deadline = SystemClock.elapsedRealtime() + CONTROL_V1_READY_TIMEOUT_MS
        var snapshot = AndroidControlV1UsageTracker.snapshot()
        while (!snapshot.hasNegotiated() && SystemClock.elapsedRealtime() < deadline) {
            SystemClock.sleep(POLL_INTERVAL_MS)
            snapshot = AndroidControlV1UsageTracker.snapshot()
        }
        return snapshot
    }

    private fun waitForTypedStartupReads(): AndroidControlV1UsageSnapshot {
        val deadline = SystemClock.elapsedRealtime() + STARTUP_TIMEOUT_MS
        var snapshot = AndroidControlV1UsageTracker.snapshot()
        while (!snapshot.hasAllTypedStartupReads() && SystemClock.elapsedRealtime() < deadline) {
            SystemClock.sleep(POLL_INTERVAL_MS)
            snapshot = AndroidControlV1UsageTracker.snapshot()
        }
        return snapshot
    }

    private fun AndroidControlV1UsageSnapshot.hasAllTypedStartupReads(): Boolean =
        hasNegotiated() &&
            count(Operation.OPERATION_GET_HOST_SNAPSHOT) >= 1L &&
            count(Operation.OPERATION_GET_NOTIFICATION_PERMISSION_STATUS) >= 1L &&
            count(Operation.OPERATION_LIST_MUTATIONS) >= 1L &&
            count(Operation.OPERATION_LIST_PROFILES) >= 1L

    private fun AndroidControlV1UsageSnapshot.hasNegotiated(): Boolean =
        negotiationCount >= 1L &&
            schemaFingerprint == SchemaMetadata.SCHEMA_FINGERPRINT &&
            clientName == "netpilot-flutter"

    private fun AndroidControlV1UsageSnapshot.count(operation: Operation): Long =
        operationCounts[operation] ?: 0L

    private fun shellSingleQuote(value: String): String =
        "'${value.replace("'", "'\\''")}'"

    private companion object {
        const val ACTIVITY_CREATE_TIMEOUT_MS = 45_000L
        // Software-only x86 emulation can spend most of a minute extracting and JIT-compiling
        // Flutter before the first frame. Keep that environment readiness budget separate from
        // the control-plane and typed-operation budgets below.
        const val FLUTTER_UI_TIMEOUT_MS = 90_000L
        // Android creates the process authority on the first negotiation. Software-only TCG can
        // make that one-time bootstrap much slower than every subsequent typed business call.
        const val CONTROL_V1_READY_TIMEOUT_MS = 65_000L
        const val STARTUP_TIMEOUT_MS = 30_000L
        const val POLL_INTERVAL_MS = 100L
    }
}

package app.netpilot.android

import android.accessibilityservice.AccessibilityServiceInfo
import android.graphics.Rect
import android.os.ParcelFileDescriptor
import android.os.Bundle
import android.os.SystemClock
import android.view.accessibility.AccessibilityNodeInfo
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import java.io.File
import kotlin.math.roundToInt

/** Reads raw framework bounds: UIAutomator XML may additionally clip to window bounds. */
@RunWith(AndroidJUnit4::class)
class RoutingControlsAccessibilityInstrumentedTest {
    @Test
    fun checkFormRetainsFullAccessibleConnectionControl() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        val automation = instrumentation.uiAutomation
        automation.serviceInfo = automation.serviceInfo.apply {
            flags = flags or AccessibilityServiceInfo.FLAG_REPORT_VIEW_IDS or
                AccessibilityServiceInfo.FLAG_RETRIEVE_INTERACTIVE_WINDOWS
        }
        val pending = File(context.noBackupFilesDir, "netpilot-target-intent/intent.pb")
        val pendingBefore = if (pending.exists()) pending.readBytes() else null

        fun nodes(): List<AccessibilityNodeInfo> {
            val queue = ArrayDeque<AccessibilityNodeInfo>()
            automation.rootInActiveWindow?.let(queue::add)
            val result = mutableListOf<AccessibilityNodeInfo>()
            while (queue.isNotEmpty() && result.size < 1000) {
                val node = queue.removeFirst()
                result.add(node)
                repeat(node.childCount) { node.getChild(it)?.let(queue::add) }
            }
            return result
        }

        fun awaitNode(predicate: (AccessibilityNodeInfo) -> Boolean): AccessibilityNodeInfo {
            val deadline = SystemClock.uptimeMillis() + 20_000
            while (SystemClock.uptimeMillis() < deadline) {
                nodes().firstOrNull(predicate)?.let { return it }
                SystemClock.sleep(100)
            }
            error("Expected NetPilot node did not appear; roots=" + nodes().take(8).map {
                "${it.packageName}/${it.className}/${it.viewIdResourceName}"
            })
        }

        // Use the existing connected-test launch path; Flutter need not leave its
        // message queue idle for startActivitySync to complete.
        val monitor = instrumentation.addMonitor(MainActivity::class.java.name, null, false)
        try {
            automation.executeShellCommand(encodedUiAutomationShellCommand(
                "am start -W -n app.netpilot.android/.MainActivity",
            )).let { descriptor ->
                ParcelFileDescriptor.AutoCloseInputStream(descriptor).use { it.readBytes() }
            }
            val launched = instrumentation.waitForMonitorWithTimeout(monitor, 20_000) as? MainActivity
            assertTrue("MainActivity did not render Flutter", launched?.awaitFirstFlutterUi(20_000) == true)
        } finally {
            instrumentation.removeMonitor(monitor)
        }
        val activity = awaitNode { it.viewIdResourceName == "netpilot.nav.activity" && it.isClickable }
        assertTrue(activity.performAction(AccessibilityNodeInfo.ACTION_CLICK))
        val check = awaitNode { it.isClickable && it.contentDescription?.toString() in setOf("检查", "Check") }
        assertTrue(check.performAction(AccessibilityNodeInfo.ACTION_CLICK))
        awaitNode { it.contentDescription?.toString() in setOf("检查访问", "Check access") }
        val button = awaitNode {
            it.viewIdResourceName in setOf("netpilot.start_tunnel", "netpilot.stop_tunnel") && it.isClickable
        }
        val status = awaitNode { it.viewIdResourceName == "netpilot.connection.status" }
        val root = requireNotNull(automation.rootInActiveWindow)
        fun bounds(node: AccessibilityNodeInfo) = Rect().also(node::getBoundsInScreen)
        val rootBounds = bounds(root)
        val buttonBounds = bounds(button)
        val statusBounds = bounds(status)
        val windowBounds = Rect().also { root.window?.getBoundsInScreen(it) }
        val result = JSONObject()
            .put("source", "UiAutomation raw AccessibilityNodeInfo boundsInScreen")
            .put("root_bounds", rootBounds.toShortString())
            .put("window_bounds", windowBounds.toShortString())
            .put("button_bounds", buttonBounds.toShortString())
            .put("status_bounds", statusBounds.toShortString())
            .put("density", context.resources.displayMetrics.density)
            .put("control_nodes", JSONArray(nodes().filter {
                it.viewIdResourceName?.startsWith("netpilot.connection.") == true
            }.map { JSONObject().put("id", it.viewIdResourceName).put("bounds", bounds(it).toShortString()) }))
        instrumentation.sendStatus(0, Bundle().apply { putString("accessibility_bounds", result.toString()) })
        assertTrue("Raw control must retain a 48dp touch target: $result",
            buttonBounds.height() >= (48 * context.resources.displayMetrics.density).roundToInt())
        assertTrue("Raw control outside rendered root: $result", rootBounds.contains(buttonBounds))
        assertTrue("Status must remain accessible: $result", !statusBounds.isEmpty)
        val pendingAfter = if (pending.exists()) pending.readBytes() else null
        assertTrue("Read-only navigation changed a saved operation",
            if (pendingBefore == null) pendingAfter == null else pendingAfter != null && pendingBefore.contentEquals(pendingAfter))
    }
}

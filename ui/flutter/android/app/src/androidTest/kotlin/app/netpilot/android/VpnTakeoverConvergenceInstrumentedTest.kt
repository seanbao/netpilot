package app.netpilot.android

import android.app.UiAutomation
import android.net.VpnService
import android.os.Bundle
import android.os.ParcelFileDescriptor
import android.os.Process
import android.os.SystemClock
import android.view.accessibility.AccessibilityNodeInfo
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.RuntimeMonitorConnectionState
import app.netpilot.contract.v1.TunnelArtifactApplyState
import app.netpilot.contract.v1.TunnelLifecycleState
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelStatusResponse
import java.security.SecureRandom
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

/** Verifies a real second-package Android VPN takeover converges NetPilot to durable Stopped. */
@RunWith(AndroidJUnit4::class)
class VpnTakeoverConvergenceInstrumentedTest {
    @Test
    fun separatePackageVpnTakeoverConvergesNetpilotToStableStopped() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        requireDedicatedInvocationOrSkipBroadSuite(InstrumentationRegistry.getArguments())
        val context = instrumentation.targetContext
        val client = ProductionControlV1ConnectedTestClient(context)
        var primaryFailure: Throwable? = null

        try {
            assertEquals(
                "dedicated takeover gate requires NetPilot VPN authority",
                null,
                VpnService.prepare(context),
            )
            stopDurableVpnIfNeeded(client)
            AndroidNetpilotCoreRuntime.ensureInitialized(context)
            NetpilotRuntime.setup(context)
            val source = instrumentation.context.assets.open(FIXTURE_ASSET)
                .bufferedReader(Charsets.UTF_8)
                .use { it.readText() }
            val profileID = CoreControlV1ConnectedTestClient(context)
                .saveProfile(SOURCE_NAME, source)
                .profileId
            client.startTunnel(profileID = profileID, smartRouting = false)
            val running = waitForRunning(client, profileID)
            reportStage(instrumentation, STAGE_NETPILOT_RUNNING)

            val appOp = executeShell(
                instrumentation.uiAutomation,
                "appops get $TEST_PACKAGE ACTIVATE_VPN",
            )
            assertTrue(
                "dedicated takeover gate must exercise real competing-package consent: $appOp",
                !Regex("ACTIVATE_VPN:\\s*allow(?:[;\\s]|$)").containsMatchIn(appOp),
            )
            executeShell(instrumentation.uiAutomation, "logcat -c")
            val nonce = takeoverNonce()
            val takeoverStartedElapsedMs = SystemClock.elapsedRealtime()
            val launchOutput = executeShell(
                instrumentation.uiAutomation,
                buildString {
                    append("am start -n ")
                    append(shellSingleQuote(COMPETING_LAUNCHER_COMPONENT))
                    append(" --es ")
                    append(shellSingleQuote(CompetingTestVpnService.EXTRA_TAKEOVER_NONCE))
                    append(' ')
                    append(shellSingleQuote(nonce))
                    append("; rc=\$?; echo netpilot_competing_vpn_start_rc=\$rc")
                },
            )
            assertTrue(
                "could not start the distinct-package competing VPN: $launchOutput",
                Regex("(?m)^netpilot_competing_vpn_start_rc=0\\s*$")
                    .containsMatchIn(launchOutput),
            )
            clickFrameworkVpnConsent(instrumentation.uiAutomation)
            reportStage(instrumentation, STAGE_COMPETING_VPN_CONSENT_CLICKED)

            val competing = waitForCompetingVpnEstablished(
                uiAutomation = instrumentation.uiAutomation,
                nonce = nonce,
            )
            assertNotEquals(
                "competing VPN unexpectedly shares NetPilot's application UID",
                Process.myUid(),
                competing.uid,
            )
            reportStage(instrumentation, STAGE_COMPETING_VPN_ESTABLISHED)

            val stopped = waitForStoppedAfterTakeover(client)
            val convergenceMs = SystemClock.elapsedRealtime() - takeoverStartedElapsedMs
            assertTrue(
                "NetPilot did not promptly converge to Stopped after framework takeover: " +
                    "convergenceMs=$convergenceMs",
                convergenceMs <= MAX_TAKEOVER_CONVERGENCE_MS,
            )
            assertExactSuccessor(
                label = "framework VPN takeover Stop",
                previous = requireSessionCursor(running, "running before takeover"),
                successor = requireSessionCursor(stopped, "stopped after takeover"),
            )
            assertCompetingServiceEvidence(instrumentation.uiAutomation, nonce)
            reportStage(instrumentation, STAGE_NETPILOT_STOPPED)

            assertStableStoppedWhileCompetitorOwnsVpn(
                client = client,
                uiAutomation = instrumentation.uiAutomation,
                nonce = nonce,
            )
            reportStage(instrumentation, STAGE_STABLE_STOPPED)
            println("NETPILOT_VPN_TAKEOVER_CONVERGENCE_MS=$convergenceMs")
            println("NETPILOT_VPN_TAKEOVER_COMPETING_UID=${competing.uid}")
            println("NETPILOT_VPN_TAKEOVER=passed")
        } catch (failure: Throwable) {
            primaryFailure = failure
            throw failure
        } finally {
            val cleanupFailure = runCatching { stopDurableVpnIfNeeded(client) }.exceptionOrNull()
            if (cleanupFailure != null && primaryFailure == null) throw cleanupFailure
            if (cleanupFailure != null) primaryFailure?.addSuppressed(cleanupFailure)
        }
    }

    private fun requireDedicatedInvocationOrSkipBroadSuite(arguments: Bundle) {
        val enabled = arguments.getString(ARG_TAKEOVER_E2E) == "true"
        val explicitlySelected = arguments.getString("class").orEmpty().contains(javaClass.name)
        if (explicitlySelected && !enabled) {
            throw AssertionError(
                "explicit VPN takeover selection requires -e $ARG_TAKEOVER_E2E true",
            )
        }
        assumeTrue(
            "real competing-package VPN takeover runs only through its dedicated physical gate",
            enabled,
        )
    }

    private fun waitForRunning(
        client: ProductionControlV1ConnectedTestClient,
        profileID: String,
    ): TunnelStatusResponse {
        val deadline = SystemClock.elapsedRealtime() + STATE_TIMEOUT_MS
        var last = client.tunnelStatus()
        while (SystemClock.elapsedRealtime() < deadline) {
            if (
                last.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING &&
                last.lifecycle.profileId == profileID &&
                last.lifecycle.artifactApply.state ==
                TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED &&
                last.runtime.hostRuntimeActive &&
                last.runtime.ingressActive &&
                last.runtime.controlEndpointActive &&
                last.runtime.hasMonitor() &&
                last.runtime.monitor.connectionState ==
                RuntimeMonitorConnectionState.RUNTIME_MONITOR_CONNECTION_STATE_CONNECTED
            ) {
                return last
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
            last = client.tunnelStatus()
        }
        throw AssertionError("NetPilot did not reach Running before takeover: $last")
    }

    private fun waitForStoppedAfterTakeover(
        client: ProductionControlV1ConnectedTestClient,
    ): TunnelStatusResponse {
        val deadline = SystemClock.elapsedRealtime() + MAX_TAKEOVER_CONVERGENCE_MS
        var last = client.tunnelStatus()
        while (SystemClock.elapsedRealtime() < deadline) {
            if (isFullyStopped(last) && AndroidVpnProcessController.activeService == null) return last
            SystemClock.sleep(POLL_INTERVAL_MS)
            last = client.tunnelStatus()
        }
        throw AssertionError(
            "NetPilot did not converge to fully Stopped after framework takeover: " +
                "$last runtime=${AndroidVpnProcessController.runtimeSnapshot()}",
        )
    }

    private fun assertStableStoppedWhileCompetitorOwnsVpn(
        client: ProductionControlV1ConnectedTestClient,
        uiAutomation: UiAutomation,
        nonce: String,
    ) {
        val deadline = SystemClock.elapsedRealtime() + STABLE_STOPPED_WINDOW_MS
        var sampleCount = 0
        while (SystemClock.elapsedRealtime() < deadline) {
            val status = client.tunnelStatus()
            assertTrue("NetPilot left Stopped while competitor retained VPN: $status", isFullyStopped(status))
            assertCompetingServiceEvidence(uiAutomation, nonce)
            sampleCount += 1
            SystemClock.sleep(STABLE_STOPPED_SAMPLE_MS)
        }
        assertTrue("stable Stopped window captured too few samples: $sampleCount", sampleCount >= 5)
    }

    private fun waitForCompetingVpnEstablished(
        uiAutomation: UiAutomation,
        nonce: String,
    ): CompetingVpnEvidence {
        val deadline = SystemClock.elapsedRealtime() + COMPETING_VPN_TIMEOUT_MS
        var lastLog = ""
        while (SystemClock.elapsedRealtime() < deadline) {
            lastLog = competingLogcat(uiAutomation)
            val uid = Regex(
                "${Regex.escape(CompetingTestVpnService.ESTABLISHED_MARKER)} " +
                    "nonce=${Regex.escape(nonce)} uid=([0-9]+) fd=([0-9]+)",
            ).find(lastLog)?.groupValues?.get(1)?.toIntOrNull()
            if (uid != null) {
                assertCompetingServiceEvidence(uiAutomation, nonce)
                return CompetingVpnEvidence(uid)
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "competing VPN never established or took Android ownership: ${lastLog.takeLast(2_000)}",
        )
    }

    private fun clickFrameworkVpnConsent(uiAutomation: UiAutomation) {
        val deadline = SystemClock.elapsedRealtime() + COMPETING_VPN_TIMEOUT_MS
        var lastRoot = "none"
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                lastRoot = "package=${root.packageName} class=${root.className}"
                val positive = findClickableNode(root, ANDROID_POSITIVE_BUTTON_ID)
                if (positive != null && positive.performAction(AccessibilityNodeInfo.ACTION_CLICK)) {
                    return
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "competing VPN consent dialog did not expose clickable android:id/button1; " +
                "last root=$lastRoot",
        )
    }

    private fun findClickableNode(
        root: AccessibilityNodeInfo,
        viewID: String,
    ): AccessibilityNodeInfo? = findNodes(root, viewID)
        .firstOrNull { node -> node.isEnabled && node.isClickable }

    private fun findNodes(
        root: AccessibilityNodeInfo,
        viewID: String,
    ): List<AccessibilityNodeInfo> {
        val reported = runCatching {
            root.findAccessibilityNodeInfosByViewId(viewID)
        }.getOrDefault(emptyList())
        if (reported.isNotEmpty()) return reported

        val matches = mutableListOf<AccessibilityNodeInfo>()
        val queue = ArrayDeque<AccessibilityNodeInfo>()
        queue.add(root)
        while (queue.isNotEmpty()) {
            val node = queue.removeFirst()
            if (node.viewIdResourceName == viewID) matches += node
            for (index in 0 until node.childCount) {
                node.getChild(index)?.let(queue::addLast)
            }
        }
        return matches
    }

    private fun assertCompetingServiceEvidence(uiAutomation: UiAutomation, nonce: String) {
        val logcat = competingLogcat(uiAutomation)
        assertTrue(
            "competing VPN establishment marker disappeared: ${logcat.takeLast(2_000)}",
            logcat.contains("${CompetingTestVpnService.ESTABLISHED_MARKER} nonce=$nonce"),
        )
        assertTrue(
            "competing VPN was revoked while NetPilot should remain Stopped: " +
                logcat.takeLast(2_000),
            !logcat.contains("${CompetingTestVpnService.REVOKED_MARKER} nonce=$nonce"),
        )
        val services = executeShell(
            uiAutomation,
            "dumpsys activity services $TEST_PACKAGE",
        )
        assertTrue(
            "competing VPN foreground service is no longer registered: ${services.take(2_000)}",
            services.contains(COMPETING_SERVICE_CLASS),
        )
        val tun = executeShell(uiAutomation, "ip address show dev tun0")
        assertTrue(
            "competing VPN tun0 address is no longer active: ${tun.take(2_000)}",
            tun.contains("198.18.0.1/32"),
        )
    }

    private fun competingLogcat(uiAutomation: UiAutomation): String = executeShell(
        uiAutomation,
        "logcat -d -v brief -s ${CompetingTestVpnService.LOG_TAG}:I '*:S'",
    )

    private fun executeShell(uiAutomation: UiAutomation, command: String): String =
        uiAutomation.executeShellCommand(encodedUiAutomationShellCommand(command))
            .let { descriptor ->
                ParcelFileDescriptor.AutoCloseInputStream(descriptor)
                    .bufferedReader()
                    .use { it.readText() }
            }

    private fun isFullyStopped(status: TunnelStatusResponse): Boolean =
        status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED &&
            !status.runtime.hostRuntimeActive &&
            !status.runtime.ingressActive &&
            !status.runtime.controlEndpointActive &&
            (
                !status.runtime.hasMonitor() ||
                    status.runtime.monitor.connectionState ==
                    RuntimeMonitorConnectionState.RUNTIME_MONITOR_CONNECTION_STATE_STOPPED
                )

    private fun stopDurableVpnIfNeeded(client: ProductionControlV1ConnectedTestClient) {
        var status = client.tunnelStatus()
        if (
            status.lifecycle.session.hasSession() &&
            status.lifecycle.state != TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED
        ) {
            client.stopTunnel()
        }
        val deadline = SystemClock.elapsedRealtime() + STATE_TIMEOUT_MS
        while (SystemClock.elapsedRealtime() < deadline) {
            status = client.tunnelStatus()
            if (isFullyStopped(status)) return
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError("takeover test cleanup did not reach Stopped: $status")
    }

    private fun requireSessionCursor(
        status: TunnelStatusResponse,
        label: String,
    ): TunnelSessionCursor {
        assertTrue("$label omitted its durable session cursor: $status", status.lifecycle.session.hasSession())
        return status.lifecycle.session.session
    }

    private fun assertExactSuccessor(
        label: String,
        previous: TunnelSessionCursor,
        successor: TunnelSessionCursor,
    ) {
        assertEquals(
            "$label did not advance the Host session generation exactly once",
            previous.ref.generation + 1L,
            successor.ref.generation,
        )
        assertEquals("$label successor must begin at revision 1", 1L, successor.revision)
        assertNotEquals(
            "$label reused the previous opaque Host session identity",
            previous.ref.opaqueId,
            successor.ref.opaqueId,
        )
        assertTrue(
            "$label successor timestamp did not advance",
            successor.updatedUnixMs > previous.updatedUnixMs,
        )
    }

    private fun reportStage(
        instrumentation: android.app.Instrumentation,
        stage: String,
    ) {
        instrumentation.sendStatus(
            STAGE_STATUS_CODE,
            Bundle().apply { putString(STAGE_STATUS_KEY, stage) },
        )
    }

    private fun takeoverNonce(): String {
        val bytes = ByteArray(16)
        SecureRandom().nextBytes(bytes)
        return "takeover-" + bytes.joinToString("") { byte ->
            (byte.toInt() and 0xff).toString(16).padStart(2, '0')
        }
    }

    private fun shellSingleQuote(value: String): String =
        "'${value.replace("'", "'\\''")}'"

    private data class CompetingVpnEvidence(val uid: Int)

    private companion object {
        const val ARG_TAKEOVER_E2E = "netpilotVpnTakeoverE2E"
        const val TEST_PACKAGE = "app.netpilot.android.test"
        const val COMPETING_SERVICE_CLASS = "app.netpilot.android.CompetingTestVpnService"
        const val COMPETING_LAUNCHER_CLASS =
            "app.netpilot.android.CompetingTestVpnLauncherActivity"
        const val COMPETING_LAUNCHER_COMPONENT = "$TEST_PACKAGE/$COMPETING_LAUNCHER_CLASS"
        const val FIXTURE_ASSET = "basic.yaml"
        const val SOURCE_NAME = "vpn-takeover-e2e.yaml"
        const val STAGE_STATUS_KEY = "netpilot_vpn_takeover_stage"
        const val STAGE_STATUS_CODE = 2
        const val STAGE_NETPILOT_RUNNING = "netpilot_running_before_takeover"
        const val STAGE_COMPETING_VPN_CONSENT_CLICKED = "competing_vpn_consent_clicked"
        const val STAGE_COMPETING_VPN_ESTABLISHED = "competing_vpn_established_distinct_uid"
        const val STAGE_NETPILOT_STOPPED = "netpilot_stopped_after_takeover"
        const val STAGE_STABLE_STOPPED = "netpilot_stopped_stable_5s"
        const val POLL_INTERVAL_MS = 200L
        const val STABLE_STOPPED_SAMPLE_MS = 400L
        const val STABLE_STOPPED_WINDOW_MS = 5_000L
        const val COMPETING_VPN_TIMEOUT_MS = 30_000L
        const val MAX_TAKEOVER_CONVERGENCE_MS = 30_000L
        const val STATE_TIMEOUT_MS = 120_000L
        const val ANDROID_POSITIVE_BUTTON_ID = "android:id/button1"
    }
}

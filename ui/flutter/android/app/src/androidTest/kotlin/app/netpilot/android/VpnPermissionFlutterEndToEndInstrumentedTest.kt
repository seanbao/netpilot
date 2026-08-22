package app.netpilot.android

import android.Manifest
import android.app.Activity
import android.app.UiAutomation
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.os.ParcelFileDescriptor
import android.os.SystemClock
import android.view.accessibility.AccessibilityNodeInfo
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.RuntimeMonitorConnectionState
import app.netpilot.contract.v1.TunnelArtifactApplyState
import app.netpilot.contract.v1.TunnelLifecycleState
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelStatusResponse
import io.nekohasekai.mihomo.Mihomo
import java.security.MessageDigest
import java.util.ArrayDeque
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

/**
 * Exercises the real Flutter controls and framework VPN consent boundary across a complete
 * Start -> Stop -> Start -> Stop lifecycle. Native reads are witnesses only: every lifecycle
 * mutation in the acceptance path is submitted through the rendered Flutter button and production
 * HomeController -> HostControlCoordinator path.
 *
 * The normal connected suite skips this destructive test. An explicitly selected invocation may
 * not skip: [ARG_VPN_PERMISSION_E2E] is owned by the dedicated gate that first revokes VPN consent.
 */
@RunWith(AndroidJUnit4::class)
class VpnPermissionFlutterEndToEndInstrumentedTest {
    @Test
    fun ungrantedConsentFlutterStartStopRestartAndFinalStopRemainUsable() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        requireDedicatedInvocationOrSkipBroadSuite(InstrumentationRegistry.getArguments())

        val context = instrumentation.targetContext
        assertNotNull(
            "dedicated gate must begin without Android VPN consent",
            VpnService.prepare(context),
        )
        grantNotificationPermission(instrumentation.uiAutomation, context)
        val launchIntent = launchIntent(context)
        val client = ProductionControlV1ConnectedTestClient(context)
        var activity: MainActivity? = null
        var primaryFailure: Throwable? = null

        try {
            assertStopped(client)
            val source = instrumentation.context.assets.open(FIXTURE_ASSET)
                .bufferedReader(Charsets.UTF_8)
                .use { it.readText() }
            AndroidNetpilotCoreRuntime.ensureInitialized(context)
            NetpilotRuntime.setup(context)
            val profileID = CoreControlV1ConnectedTestClient(context)
                .saveProfile(SOURCE_NAME, source)
                .profileId
            val sourceStateVersion = TypedRuntimeTestClient(context).runtimeStateVersion(profileID)
            val preflightClashPort = allocateLoopbackClashPort(PREFLIGHT_CLASH_PORT)
            // This OP109 is only a preflight projection. Production Flutter Start compiles and
            // owns the applied artifact independently; that actual identity is checked below.
            // Embedded Mihomo nevertheless requires every validated projection to carry the
            // Host-owned loopback controller and secret that production injects at Start.
            val prepared = client.prepareTunnelArtifact(
                profileID = profileID,
                minimumStateVersion = sourceStateVersion,
                clashPort = preflightClashPort,
                controllerSecret = TEST_MIHOMO_CONTROLLER_SECRET,
            )
            assertHostOwnedControllerProjection(prepared.configYaml, preflightClashPort)
            Mihomo.validateConfig(prepared.configYaml)

            // Launch only after the profile is durable. Flutter restores that active profile, and
            // the accessibility click below therefore exercises the production HomeController ->
            // NetPilotBridge -> HostControlCoordinator -> Android binary-channel Start path.
            activity = launchMainActivity(instrumentation, launchIntent)
            clickFlutterStart(instrumentation.uiAutomation)
            reportStage(instrumentation, STAGE_FLUTTER_START_CLICKED)
            clickFrameworkVpnConsent(instrumentation.uiAutomation)
            reportStage(instrumentation, STAGE_SYSTEM_DIALOG_CLICKED)
            awaitFrameworkVpnConsentVisible(context)

            val firstRunning = waitForAppliedRunning(client, profileID)
            val firstAppliedBinding = assertRunningAppliedArtifactBound(
                profileID = profileID,
                minimumSourceStateVersion = sourceStateVersion,
                running = firstRunning,
            )
            reportStage(instrumentation, STAGE_APPLIED_ARTIFACTS_IDENTICAL)

            // A fresh Flutter session must decode the same production OP214 payload. Recreating
            // MainActivity after native settlement removes the resume-vs-apply timing race and
            // makes the heartbeat a deterministic Dart adapter/UI-state witness.
            val prefs = context.getSharedPreferences(APP_PREFS, Context.MODE_PRIVATE)
            val previousFlutterSession = prefs.getString(FLUTTER_HEARTBEAT_SESSION_ID, "").orEmpty()
            finishActivity(instrumentation, requireNotNull(activity))
            activity = null
            val relaunched = launchMainActivity(instrumentation, launchIntent)
            activity = relaunched
            val firstRunningHeartbeat = waitForFlutterIdleHeartbeat(
                context = context,
                expectedTunnelStatus = FLUTTER_RUNNING_STATUS,
                excludedSessionID = previousFlutterSession,
            )
            reportStage(instrumentation, STAGE_FLUTTER_RUNNING_IDLE)

            clickFlutterStop(instrumentation.uiAutomation)
            reportStage(instrumentation, STAGE_FLUTTER_STOP_CLICKED)
            val firstStopped = waitForFlutterStopped(client)
            assertExactSuccessor(
                label = "Flutter Stop",
                previous = requireSessionCursor(firstRunning, "first running"),
                successor = requireSessionCursor(firstStopped, "first stopped"),
            )
            val firstStoppedHeartbeat = waitForFlutterIdleHeartbeat(
                context = context,
                expectedTunnelStatus = FLUTTER_STOPPED_STATUS,
                previous = firstRunningHeartbeat,
            )
            reportStage(instrumentation, STAGE_FLUTTER_STOPPED_IDLE)

            val secondStartMinimum =
                TypedRuntimeTestClient(context).runtimeStateVersion(profileID)
            clickFlutterStart(instrumentation.uiAutomation)
            reportStage(instrumentation, STAGE_FLUTTER_RESTART_CLICKED)
            val secondRunning = waitForAppliedRunning(client, profileID)
            val secondAppliedBinding = assertRunningAppliedArtifactBound(
                profileID = profileID,
                minimumSourceStateVersion = secondStartMinimum,
                running = secondRunning,
            )
            assertExactSuccessor(
                label = "Flutter restart",
                previous = requireSessionCursor(firstStopped, "first stopped"),
                successor = requireSessionCursor(secondRunning, "second running"),
            )
            assertNotEquals(
                "Flutter restart retained the first running artifact owner cursor",
                firstAppliedBinding.ownerCursor,
                secondAppliedBinding.ownerCursor,
            )
            assertTrue(
                "Flutter restart source ${secondAppliedBinding.sourceStateVersion} does not " +
                    "cover the first running source ${firstAppliedBinding.sourceStateVersion}",
                secondAppliedBinding.sourceStateVersion.covers(
                    firstAppliedBinding.sourceStateVersion,
                ),
            )
            val secondRunningHeartbeat = waitForFlutterIdleHeartbeat(
                context = context,
                expectedTunnelStatus = FLUTTER_RUNNING_STATUS,
                previous = firstStoppedHeartbeat,
            )
            reportStage(instrumentation, STAGE_FLUTTER_RESTART_RUNNING_IDLE)

            clickFlutterStop(instrumentation.uiAutomation)
            reportStage(instrumentation, STAGE_FLUTTER_FINAL_STOP_CLICKED)
            val finalStopped = waitForFlutterStopped(client)
            assertExactSuccessor(
                label = "final Flutter Stop",
                previous = requireSessionCursor(secondRunning, "second running"),
                successor = requireSessionCursor(finalStopped, "final stopped"),
            )
            waitForFlutterIdleHeartbeat(
                context = context,
                expectedTunnelStatus = FLUTTER_STOPPED_STATUS,
                previous = secondRunningHeartbeat,
            )
            reportStage(instrumentation, STAGE_FLUTTER_FINAL_STOPPED_IDLE)
        } catch (failure: Throwable) {
            primaryFailure = failure
            throw failure
        } finally {
            val cleanupFailure = runCatching { stopDurableVpnIfNeeded(client) }.exceptionOrNull()
            activity?.let { current ->
                runCatching { finishActivity(instrumentation, current) }
                    .exceptionOrNull()
                    ?.let { finishFailure ->
                        if (cleanupFailure == null) {
                            if (primaryFailure == null) {
                                throw finishFailure
                            }
                            primaryFailure.addSuppressed(finishFailure)
                        } else {
                            cleanupFailure.addSuppressed(finishFailure)
                        }
                    }
            }
            if (cleanupFailure != null) {
                if (primaryFailure == null) {
                    throw cleanupFailure
                }
                primaryFailure.addSuppressed(cleanupFailure)
            }
        }
    }

    private fun requireDedicatedInvocationOrSkipBroadSuite(arguments: Bundle) {
        val enabled = arguments.getString(ARG_VPN_PERMISSION_E2E) == "true"
        val selectedTest = arguments.getString("class").orEmpty()
        val explicitlySelected = selectedTest.contains(javaClass.name)
        if (explicitlySelected && !enabled) {
            throw AssertionError(
                "explicit Flutter VPN lifecycle selection requires " +
                    "-e $ARG_VPN_PERMISSION_E2E true; a dedicated invocation must fail " +
                    "instead of being reported as skipped",
            )
        }
        assumeTrue(
            "Flutter VPN lifecycle acceptance is not part of the broad connected-test suite; " +
                "run make android-vpn-permission-e2e-x64 or " +
                "android-vpn-permission-e2e-arm64",
            enabled,
        )
    }

    private fun grantNotificationPermission(
        uiAutomation: UiAutomation,
        context: Context,
    ) {
        if (
            Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) !=
            PackageManager.PERMISSION_GRANTED
        ) {
            uiAutomation.grantRuntimePermission(
                context.packageName,
                Manifest.permission.POST_NOTIFICATIONS,
            )
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            assertEquals(
                "dedicated VPN gate must isolate notification consent from VPN consent",
                PackageManager.PERMISSION_GRANTED,
                context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS),
            )
        }
    }

    private fun launchIntent(context: Context): Intent = requireNotNull(
        context.packageManager.getLaunchIntentForPackage(context.packageName),
    ) { "target package has no launch activity" }.apply {
        addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TASK)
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

    private fun launchMainActivity(
        instrumentation: android.app.Instrumentation,
        launchIntent: Intent,
    ): MainActivity {
        val monitor = instrumentation.addMonitor(MainActivity::class.java.name, null, false)
        return try {
            val component = requireNotNull(launchIntent.component) {
                "launch intent has no explicit component"
            }.flattenToShortString()
            val action = requireNotNull(launchIntent.action) {
                "launch intent has no action"
            }
            val categories = launchIntent.categories.orEmpty()
            val command = buildString {
                append("am start -W")
                append(" -a ")
                append(shellSingleQuote(action))
                for (category in categories) {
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
            assertTrue("launch intent did not resolve to MainActivity", activity is MainActivity)
            activity as MainActivity
            assertTrue(
                "Flutter did not render its first UI within ${FLUTTER_UI_TIMEOUT_MS}ms",
                activity.awaitFirstFlutterUi(FLUTTER_UI_TIMEOUT_MS),
            )
            activity
        } finally {
            instrumentation.removeMonitor(monitor)
        }
    }

    private fun shellSingleQuote(value: String): String =
        "'${value.replace("'", "'\\''")}'"

    private fun finishActivity(
        instrumentation: android.app.Instrumentation,
        activity: Activity,
    ) {
        instrumentation.runOnMainSync { activity.finishAndRemoveTask() }
        val deadline = SystemClock.elapsedRealtime() + ACTIVITY_FINISH_TIMEOUT_MS
        while (!activity.isDestroyed && SystemClock.elapsedRealtime() < deadline) {
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        assertTrue("MainActivity did not finish before relaunch", activity.isDestroyed)
    }

    private fun clickFrameworkVpnConsent(uiAutomation: UiAutomation) {
        val deadline = SystemClock.elapsedRealtime() + VPN_DIALOG_TIMEOUT_MS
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
            "Android VPN consent dialog did not expose clickable android:id/button1; last root=$lastRoot",
        )
    }

    private fun awaitFrameworkVpnConsentVisible(context: Context) {
        val deadline = SystemClock.elapsedRealtime() + VPN_CONSENT_VISIBLE_TIMEOUT_MS
        var lastPrepare: Intent?
        while (true) {
            lastPrepare = VpnService.prepare(context)
            if (lastPrepare == null) return
            val remaining = deadline - SystemClock.elapsedRealtime()
            if (remaining <= 0) break
            SystemClock.sleep(minOf(POLL_INTERVAL_MS, remaining))
        }
        throw AssertionError(
            "framework consent did not become visible after the positive dialog action; " +
                "last prepare Intent=$lastPrepare",
        )
    }

    private fun clickFlutterStart(uiAutomation: UiAutomation) {
        clickFlutterControl(
            uiAutomation = uiAutomation,
            semanticsID = FLUTTER_START_SEMANTICS_ID,
            controlLabel = "Start",
        )
    }

    private fun clickFlutterStop(uiAutomation: UiAutomation) {
        clickFlutterControl(
            uiAutomation = uiAutomation,
            semanticsID = FLUTTER_STOP_SEMANTICS_ID,
            controlLabel = "Stop",
        )
    }

    private fun clickFlutterControl(
        uiAutomation: UiAutomation,
        semanticsID: String,
        controlLabel: String,
    ) {
        val deadline = SystemClock.elapsedRealtime() + FLUTTER_CONTROL_BUTTON_TIMEOUT_MS
        var lastRoot = "none"
        var lastNode = "identifier=missing"
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                lastRoot = "package=${root.packageName} class=${root.className}"
                val identified = findNodes(root, semanticsID)
                if (identified.size > 1) {
                    throw AssertionError(
                        "Flutter $controlLabel semantics identifier is ambiguous: " +
                            "id=$semanticsID matches=${identified.size}",
                    )
                }
                identified.singleOrNull()?.let { identifiedControl ->
                    val actions = clickableDescendants(identifiedControl)
                    lastNode =
                        "identifierEnabled=${identifiedControl.isEnabled} " +
                        "identifierClickable=${identifiedControl.isClickable} " +
                        "clickableDescendants=${actions.size}"
                    if (actions.size > 1) {
                        throw AssertionError(
                            "Flutter $controlLabel semantics node exposed multiple clickable " +
                                "descendants: id=$semanticsID count=${actions.size}",
                        )
                    }
                    val action = actions.singleOrNull()
                    if (
                        action != null &&
                        action.performAction(AccessibilityNodeInfo.ACTION_CLICK)
                    ) {
                        return
                    }
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "Flutter $controlLabel control was not accessibility-clickable; " +
                "id=$semanticsID last root=$lastRoot last node=$lastNode",
        )
    }

    /**
     * Each Flutter identifier is carried by a stable Semantics container. Android's accessibility
     * bridge exposes the real button as a child, so only that identifier's unique enabled
     * ACTION_CLICK descendant is eligible. No text or screen-coordinate fallback is allowed
     * because either could invoke a different action after localization/layout changes.
     */
    private fun clickableDescendants(root: AccessibilityNodeInfo): List<AccessibilityNodeInfo> {
        val matches = mutableListOf<AccessibilityNodeInfo>()
        val queue = ArrayDeque<AccessibilityNodeInfo>()
        for (index in 0 until root.childCount) {
            root.getChild(index)?.let(queue::addLast)
        }
        while (queue.isNotEmpty()) {
            val node = queue.removeFirst()
            if (
                node.isEnabled &&
                node.isClickable &&
                node.actionList.any { action ->
                    action.id == AccessibilityNodeInfo.ACTION_CLICK
                }
            ) {
                matches += node
            }
            for (index in 0 until node.childCount) {
                node.getChild(index)?.let(queue::addLast)
            }
        }
        return matches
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
            if (node.viewIdResourceName == viewID) {
                matches += node
            }
            for (index in 0 until node.childCount) {
                node.getChild(index)?.let(queue::addLast)
            }
        }
        return matches
    }

    private fun waitForAppliedRunning(
        client: ProductionControlV1ConnectedTestClient,
        profileID: String,
    ): TunnelStatusResponse {
        val deadline = SystemClock.elapsedRealtime() + VPN_RUNNING_TIMEOUT_MS
        var status = client.tunnelStatus()
        while (SystemClock.elapsedRealtime() < deadline) {
            val apply = status.lifecycle.artifactApply
            if (
                status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING &&
                status.lifecycle.profileId == profileID &&
                status.runtime.hostRuntimeActive &&
                status.runtime.ingressActive &&
                status.runtime.controlEndpointActive &&
                apply.state == TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED
            ) {
                return status
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
            status = client.tunnelStatus()
        }
        throw AssertionError("durable VPN did not reach applied running state: $status")
    }

    private fun assertRunningAppliedArtifactBound(
        profileID: String,
        minimumSourceStateVersion: AndroidCoreStateVersion,
        running: TunnelStatusResponse,
    ): AppliedArtifactBinding {
        val authority = checkNotNull(
            AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull(),
        ).repository.snapshotAuthority()
        val session = checkNotNull(authority.tunnelSession) {
            "Flutter running Authority omitted its exact Android tunnel session"
        }
        assertEquals(AndroidTunnelSessionPhase.Active, session.phase)
        assertEquals(profileID, session.profileID)
        val appliedSourceStateVersion = checkNotNull(session.configCoreStateVersion) {
            "Flutter running Authority omitted its applied Core source StateVersion"
        }
        assertTrue(
            "Flutter running source $appliedSourceStateVersion does not cover " +
                "the preflight minimum $minimumSourceStateVersion",
            appliedSourceStateVersion.covers(minimumSourceStateVersion),
        )
        val authoritySessionCursor = AndroidTunnelSessionCursor(
            ref = session.ref,
            revision = session.revision,
            updatedUnixMs = session.updatedAt,
        )
        val op214SessionCursor = requireSessionCursor(running, "Flutter running OP214")
        assertAndroidCursorMatchesOp214(
            label = "Flutter running Authority/OP214",
            authority = authoritySessionCursor,
            op214 = op214SessionCursor,
        )

        val actualConfig = checkNotNull(session.config) {
            "Flutter running Authority omitted the exact applied Mihomo config bytes"
        }
        val actualConfigHash = MessageDigest.getInstance("SHA-256")
            .digest(actualConfig.toByteArray(Charsets.UTF_8))
            .joinToString("") { byte ->
                (byte.toInt() and 0xff).toString(16).padStart(2, '0')
            }
        assertEquals(actualConfigHash, session.configHash)
        assertHostOwnedAppliedController(actualConfig)
        Mihomo.validateConfig(actualConfig)

        val artifactLifecycle = authority.host.artifactLifecycle
        assertEquals(
            "Flutter running artifact lifecycle durable cursor diverged from Authority session",
            authoritySessionCursor,
            artifactLifecycle.durableCursor,
        )
        val appliedOwner = checkNotNull(artifactLifecycle.applied) {
            "Flutter running Authority omitted its applied artifact owner"
        }
        assertEquals(
            "Flutter running applied owner cursor diverged from Authority session",
            authoritySessionCursor,
            appliedOwner.sessionCursor,
        )
        assertEquals(actualConfigHash, appliedOwner.artifact.sha256)
        assertEquals(appliedSourceStateVersion, appliedOwner.artifact.sourceStateVersion)
        val apply = running.lifecycle.artifactApply
        assertEquals(
            TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED,
            apply.state,
        )
        assertTrue("Flutter running OP214 omitted desired_artifact", apply.hasDesiredArtifact())
        assertTrue("Flutter running OP214 omitted applied_artifact", apply.hasAppliedArtifact())
        assertEquals(
            "Flutter running OP214 desired/applied artifact snapshots diverged",
            apply.desiredArtifact,
            apply.appliedArtifact,
        )
        assertTrue(
            "Flutter running OP214 omitted target Core StateVersion",
            apply.hasTargetCoreStateVersion(),
        )
        assertTrue(
            "Flutter running OP214 omitted applied Core StateVersion",
            apply.hasAppliedCoreStateVersion(),
        )
        assertEquals(
            appliedSourceStateVersion.toProto(),
            apply.targetCoreStateVersion,
        )
        assertEquals(
            appliedSourceStateVersion.toProto(),
            apply.appliedCoreStateVersion,
        )
        assertEquals(actualConfigHash, apply.appliedArtifact.configSha256)
        assertEquals(
            appliedSourceStateVersion.toProto(),
            apply.appliedArtifact.sourceStateVersion,
        )
        return AppliedArtifactBinding(
            ownerCursor = appliedOwner.sessionCursor,
            sourceStateVersion = appliedSourceStateVersion,
        )
    }

    private fun assertHostOwnedControllerProjection(config: String, clashPort: Int) {
        val binding = bindHostOwnedController(
            label = "permission preflight",
            config = config,
        )
        assertEquals(
            "permission preflight external controller differs from its requested loopback port",
            "127.0.0.1:$clashPort",
            binding.address,
        )
        assertEquals(
            "permission preflight controller secret differs from the requested test secret",
            TEST_MIHOMO_CONTROLLER_SECRET,
            binding.secret,
        )
    }

    private fun assertHostOwnedAppliedController(config: String) {
        bindHostOwnedController(
            label = "production Start applied config",
            config = config,
        )
    }

    private fun bindHostOwnedController(
        label: String,
        config: String,
    ): HostOwnedControllerBinding {
        val controllerMatches = Regex(
            "(?m)^\\s*external-controller:\\s*[\"']?([^\\s\"'#]+)[\"']?\\s*$",
        ).findAll(config).toList()
        assertEquals(
            "$label must contain exactly one Host-owned external controller",
            1,
            controllerMatches.size,
        )
        val address = controllerMatches.single().groupValues[1]
        val port = Regex("^127\\.0\\.0\\.1:([1-9][0-9]{0,4})$")
            .matchEntire(address)
            ?.groupValues
            ?.get(1)
            ?.toIntOrNull()
        assertTrue(
            "$label external controller must be a concrete IPv4 loopback endpoint",
            port in 1..65_535,
        )
        val secretMatches = Regex(
            "(?m)^\\s*secret:\\s*[\"']?([^\\s\"'#]+)[\"']?\\s*$",
        ).findAll(config).toList()
        assertEquals(
            "$label must contain exactly one Host-owned controller secret",
            1,
            secretMatches.size,
        )
        val secret = secretMatches.single().groupValues[1]
        assertTrue(
            "$label controller secret must be 64 lowercase hexadecimal characters",
            Regex("^[0-9a-f]{64}$").matches(secret),
        )
        return HostOwnedControllerBinding(address = address, secret = secret)
    }

    private fun assertAndroidCursorMatchesOp214(
        label: String,
        authority: AndroidTunnelSessionCursor,
        op214: TunnelSessionCursor,
    ) {
        assertEquals("$label opaque identity diverged", authority.ref.token, op214.ref.opaqueId)
        assertEquals("$label generation diverged", authority.ref.generation, op214.ref.generation)
        assertEquals("$label revision diverged", authority.revision, op214.revision)
        assertEquals("$label timestamp diverged", authority.updatedUnixMs, op214.updatedUnixMs)
    }

    private fun waitForFlutterStopped(
        client: ProductionControlV1ConnectedTestClient,
    ): TunnelStatusResponse {
        val deadline = SystemClock.elapsedRealtime() + VPN_RUNNING_TIMEOUT_MS
        var status = client.tunnelStatus()
        while (SystemClock.elapsedRealtime() < deadline) {
            if (
                status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED &&
                !status.runtime.hostRuntimeActive &&
                !status.runtime.ingressActive &&
                !status.runtime.controlEndpointActive &&
                (
                    !status.runtime.hasMonitor() ||
                        status.runtime.monitor.connectionState ==
                        RuntimeMonitorConnectionState.RUNTIME_MONITOR_CONNECTION_STATE_STOPPED
                    )
            ) {
                return status
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
            status = client.tunnelStatus()
        }
        throw AssertionError(
            "Flutter Stop did not settle the durable Host and native runtime: $status",
        )
    }

    private fun waitForFlutterIdleHeartbeat(
        context: Context,
        expectedTunnelStatus: String,
        previous: FlutterHeartbeatSnapshot? = null,
        excludedSessionID: String = "",
    ): FlutterHeartbeatSnapshot {
        val prefs = context.getSharedPreferences(APP_PREFS, Context.MODE_PRIVATE)
        val deadline = SystemClock.elapsedRealtime() + FLUTTER_HEARTBEAT_TIMEOUT_MS
        var heartbeat = readFlutterHeartbeat(prefs)
        while (SystemClock.elapsedRealtime() < deadline) {
            heartbeat = readFlutterHeartbeat(prefs)
            val sessionFenceSatisfied =
                heartbeat.sessionID.isNotBlank() &&
                    heartbeat.sessionID != excludedSessionID &&
                    (
                        previous == null ||
                            (
                                heartbeat.sessionID == previous.sessionID &&
                                    heartbeat.sequence > previous.sequence &&
                                    heartbeat.lastAt >= previous.lastAt
                                )
                        )
            if (
                sessionFenceSatisfied &&
                heartbeat.tunnelStatus == expectedTunnelStatus &&
                !heartbeat.busy &&
                heartbeat.lastAt > 0L
            ) {
                return heartbeat
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "Flutter heartbeat did not settle expected tunnel status=$expectedTunnelStatus " +
                "with busy=false; excludedSession=$excludedSessionID previous=$previous " +
                "last=$heartbeat",
        )
    }

    private fun readFlutterHeartbeat(
        prefs: android.content.SharedPreferences,
    ): FlutterHeartbeatSnapshot = FlutterHeartbeatSnapshot(
        sessionID = prefs.getString(FLUTTER_HEARTBEAT_SESSION_ID, "").orEmpty(),
        sequence = prefs.getLong(FLUTTER_HEARTBEAT_SEQUENCE, 0L),
        tunnelStatus = prefs.getString(FLUTTER_HEARTBEAT_TUNNEL_STATUS, "").orEmpty(),
        busy = prefs.getBoolean(FLUTTER_HEARTBEAT_BUSY, true),
        lastAt = prefs.getLong(FLUTTER_HEARTBEAT_LAST_AT, 0L),
    )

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

    private fun assertStopped(client: ProductionControlV1ConnectedTestClient) {
        val status = client.tunnelStatus()
        assertEquals(
            "dedicated gate requires a clean stopped authority",
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED,
            status.lifecycle.state,
        )
        assertTrue("clean stopped authority still has a runtime: $status", !status.runtime.hostRuntimeActive)
    }

    private fun stopDurableVpnIfNeeded(client: ProductionControlV1ConnectedTestClient) {
        var status = client.tunnelStatus()
        if (
            status.lifecycle.session.hasSession() &&
            status.lifecycle.state != TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED
        ) {
            client.stopTunnel()
        }
        val deadline = SystemClock.elapsedRealtime() + VPN_RUNNING_TIMEOUT_MS
        while (SystemClock.elapsedRealtime() < deadline) {
            status = client.tunnelStatus()
            if (
                status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED &&
                !status.runtime.hostRuntimeActive &&
                !status.runtime.ingressActive &&
                !status.runtime.controlEndpointActive &&
                (
                    !status.runtime.hasMonitor() ||
                        status.runtime.monitor.connectionState ==
                        RuntimeMonitorConnectionState.RUNTIME_MONITOR_CONNECTION_STATE_STOPPED
                    )
            ) {
                return
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError("durable VPN did not stop after consent gate: $status")
    }

    private data class FlutterHeartbeatSnapshot(
        val sessionID: String,
        val sequence: Long,
        val tunnelStatus: String,
        val busy: Boolean,
        val lastAt: Long,
    )

    private data class AppliedArtifactBinding(
        val ownerCursor: AndroidTunnelSessionCursor,
        val sourceStateVersion: AndroidCoreStateVersion,
    )

    private data class HostOwnedControllerBinding(
        val address: String,
        val secret: String,
    )

    private companion object {
        const val ARG_VPN_PERMISSION_E2E = "netpilotVpnPermissionE2e"
        const val FIXTURE_ASSET = "basic.yaml"
        const val SOURCE_NAME = "vpn-permission-e2e.yaml"
        const val PREFLIGHT_CLASH_PORT = 39_100
        const val TEST_MIHOMO_CONTROLLER_SECRET =
            "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
        const val APP_PREFS = "netpilot_app"
        const val FLUTTER_HEARTBEAT_SESSION_ID = "flutter_heartbeat_session_id"
        const val FLUTTER_HEARTBEAT_SEQUENCE = "flutter_heartbeat_sequence"
        const val FLUTTER_HEARTBEAT_LAST_AT = "flutter_heartbeat_last_at"
        const val FLUTTER_HEARTBEAT_TUNNEL_STATUS = "flutter_heartbeat_tunnel_status"
        const val FLUTTER_HEARTBEAT_BUSY = "flutter_heartbeat_busy"
        const val FLUTTER_RUNNING_STATUS = "running"
        const val FLUTTER_STOPPED_STATUS = "stopped"
        const val FLUTTER_START_SEMANTICS_ID = "netpilot.start_tunnel"
        const val FLUTTER_STOP_SEMANTICS_ID = "netpilot.stop_tunnel"
        const val ANDROID_POSITIVE_BUTTON_ID = "android:id/button1"
        const val STAGE_STATUS_KEY = "netpilot_vpn_permission_e2e_stage"
        const val STAGE_FLUTTER_START_CLICKED = "flutter_start_button_clicked"
        const val STAGE_SYSTEM_DIALOG_CLICKED = "system_dialog_positive_button_clicked"
        const val STAGE_APPLIED_ARTIFACTS_IDENTICAL = "op214_applied_artifacts_identical"
        const val STAGE_FLUTTER_RUNNING_IDLE = "flutter_heartbeat_running_busy_false"
        const val STAGE_FLUTTER_STOP_CLICKED = "flutter_stop_button_clicked"
        const val STAGE_FLUTTER_STOPPED_IDLE = "flutter_stopped_successor_busy_false"
        const val STAGE_FLUTTER_RESTART_CLICKED = "flutter_restart_button_clicked"
        const val STAGE_FLUTTER_RESTART_RUNNING_IDLE = "flutter_restart_running_busy_false"
        const val STAGE_FLUTTER_FINAL_STOP_CLICKED = "flutter_final_stop_button_clicked"
        const val STAGE_FLUTTER_FINAL_STOPPED_IDLE =
            "flutter_final_stopped_successor_busy_false"
        const val STAGE_STATUS_CODE = 2
        const val ACTIVITY_CREATE_TIMEOUT_MS = 45_000L
        const val ACTIVITY_FINISH_TIMEOUT_MS = 15_000L
        const val FLUTTER_UI_TIMEOUT_MS = 90_000L
        const val FLUTTER_CONTROL_BUTTON_TIMEOUT_MS = 180_000L
        const val VPN_DIALOG_TIMEOUT_MS = 180_000L
        const val VPN_CONSENT_VISIBLE_TIMEOUT_MS = 60_000L
        const val VPN_RUNNING_TIMEOUT_MS = 180_000L
        const val FLUTTER_HEARTBEAT_TIMEOUT_MS = 60_000L
        const val POLL_INTERVAL_MS = 100L
    }
}

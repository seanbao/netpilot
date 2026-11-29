package app.netpilot.android

import android.Manifest
import android.app.Notification
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.content.pm.ServiceInfo
import android.net.VpnService
import android.os.Build
import android.os.ParcelFileDescriptor
import android.os.SystemClock
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.PathRef
import app.netpilot.contract.v1.PathType
import app.netpilot.contract.v1.RuleOverlayCommand
import app.netpilot.contract.v1.RuntimeMonitorConnectionState
import app.netpilot.contract.v1.RuntimeLogLevel
import app.netpilot.contract.v1.RuntimeMatchKind
import app.netpilot.contract.v1.RuntimePolicyCommand
import app.netpilot.contract.v1.RuntimeStrategy
import app.netpilot.contract.v1.TunnelArtifactApplyState
import app.netpilot.contract.v1.TunnelLifecycleState
import io.nekohasekai.mihomo.Mihomo
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith
import java.net.HttpURLConnection
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.net.URL
import java.util.concurrent.CountDownLatch
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicReference

@RunWith(AndroidJUnit4::class)
class NetpilotVpnInstrumentedTest {
    @Test
    fun uiAutomationShellProbeWaitsForCommandCompletion() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val startedElapsedMs = SystemClock.elapsedRealtime()
        val output = instrumentation.uiAutomation
            .executeShellCommand(
                encodedUiAutomationShellCommand(
                    "echo NETPILOT_SHELL_PROBE_START; " +
                        "sleep 1; echo NETPILOT_SHELL_PROBE_END",
                ),
            ).let { descriptor ->
                ParcelFileDescriptor.AutoCloseInputStream(descriptor)
                    .bufferedReader()
                    .use { it.readText() }
            }
        val durationMs = SystemClock.elapsedRealtime() - startedElapsedMs

        assertTrue("shell probe did not expose its start marker: output=$output", output.contains("NETPILOT_SHELL_PROBE_START"))
        assertTrue("shell probe did not expose its end marker: output=$output", output.contains("NETPILOT_SHELL_PROBE_END"))
        assertTrue("shell probe returned before command completion: durationMs=$durationMs", durationMs >= 900L)
    }

    @Test
    fun uiAutomationConnectOnlyProbeDoesNotWaitForRemoteEof() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val server = ServerSocket(0, 1, InetAddress.getByName("127.0.0.1"))
        val accepted = CountDownLatch(1)
        val acceptedSocket = AtomicReference<Socket?>()
        val serverThread = Thread(
            {
                runCatching {
                    server.accept().also {
                        acceptedSocket.set(it)
                        accepted.countDown()
                    }
                    // Keep the accepted side open beyond the client budget. A connect-only probe
                    // must succeed without assuming that the remote peer will send EOF.
                    Thread.sleep(CONNECT_ONLY_REMOTE_HOLD_MS)
                }
            },
            "netpilot-connect-only-probe",
        ).apply {
            isDaemon = true
            start()
        }
        try {
            val startedElapsedMs = SystemClock.elapsedRealtime()
            val output = instrumentation.uiAutomation
                .executeShellCommand(
                    encodedUiAutomationShellCommand(
                        "toybox nc -w 5 -q 1 127.0.0.1 ${server.localPort} </dev/null; " +
                            "echo NETPILOT_CONNECT_ONLY_RC=${'$'}?",
                    ),
                ).let { descriptor ->
                    ParcelFileDescriptor.AutoCloseInputStream(descriptor)
                        .bufferedReader()
                        .use { it.readText() }
                }
            val durationMs = SystemClock.elapsedRealtime() - startedElapsedMs

            assertTrue(
                "connect-only probe never reached the listening socket",
                accepted.await(1, TimeUnit.SECONDS),
            )
            assertTrue(
                "connect-only probe failed: output=$output",
                output.contains("NETPILOT_CONNECT_ONLY_RC=0"),
            )
            assertTrue(
                "connect-only probe waited for remote EOF: durationMs=$durationMs output=$output",
                durationMs < CONNECT_ONLY_REMOTE_HOLD_MS,
            )
        } finally {
            runCatching { acceptedSocket.get()?.close() }
            runCatching { server.close() }
            runCatching { serverThread.join(1_000) }
        }
    }

    @Test
    fun vpnServiceManifestUsesSpecialUseForegroundType() {
        assumeTrue(
            "foreground service type check requires Android 14+",
            Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE,
        )
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        @Suppress("DEPRECATION")
        val serviceInfo = context.packageManager.getServiceInfo(
            ComponentName(context, NetpilotVpnService::class.java),
            0,
        )
        assertTrue(
            "foregroundServiceType=${serviceInfo.foregroundServiceType}",
            serviceInfo.foregroundServiceType and ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE != 0,
        )
    }

    @Test
    fun compileMihomoConfigStartVpnServiceAndExposeRuntimeStatus() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val client = ProductionControlV1ConnectedTestClient(context)
        stopDurableVpnIfNeeded(client)
        NetpilotRuntime.setup(context)
        initializeCoreForTest()

        val profileID = CoreControlV1ConnectedTestClient(context)
            .saveProfile("instrumented", sampleConfig)
            .profileId
        val clashPort = allocateLoopbackClashPort(39100)
        val sourceStateVersion = TypedRuntimeTestClient(context).runtimeStateVersion(profileID)
        val compileResponse = ProductionControlV1ConnectedTestClient(context).prepareTunnelArtifact(
            profileID = profileID,
            minimumStateVersion = sourceStateVersion,
            clashPort = clashPort,
            controllerSecret = EXECUTABLE_MIHOMO_TEST_CONTROLLER_SECRET,
        )

        val config = compileResponse.configYaml
        assertTrue(config, config.contains("tun:"))
        assertExecutableMihomoControllerContract(
            label = "VPN runtime-status executable artifact",
            configYaml = config,
            expectedPort = clashPort,
            expectedSecret = EXECUTABLE_MIHOMO_TEST_CONTROLLER_SECRET,
        )
        Mihomo.validateConfig(config)

        assumeTrue("VPN permission must be granted before service start", VpnService.prepare(context) == null)
        assertEquals(null, VpnService.prepare(context))
        try {
            client.startTunnel(profileID = profileID, smartRouting = true)
            val running = waitForDurableVpnRunning(client, profileID)
            assertTrue(
                "durable tunnel source does not cover prepared source $sourceStateVersion: $running",
                requireNotNull(optionalAppliedStateVersion(running)).covers(sourceStateVersion),
            )
            waitForRuntimeStatusActive()
            assertRuntimeMonitorDiagnosticsAvailable()
            assertMihomoRuntimeObservable()
            assertPathDiagnosticsAvailable(profileID)
        } finally {
            stopDurableVpnIfNeeded(client)
        }
    }

    @Test
    fun productionControlV1RuntimeMutationAppliesReceiptStateVersionToActiveVpn() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val client = ProductionControlV1ConnectedTestClient(context)
        stopDurableVpnIfNeeded(client)
        NetpilotRuntime.setup(context)
        initializeCoreForTest()

        val runtimeApplyConfig = "$sampleConfig\n# runtime-apply-contract"
        val profileID = CoreControlV1ConnectedTestClient(context)
            .saveProfile("instrumented-runtime-apply", runtimeApplyConfig)
            .profileId
        val runtime = TypedRuntimeTestClient(context)
        val before = runtime.runtimeConfig(profileID)
        val sourceStateVersion = runtime.stateVersion(before)

        assertEquals(
            "VPN permission must be granted before the runtime-apply contract runs",
            null,
            VpnService.prepare(context),
        )
        var primaryFailure: Throwable? = null
        try {
            client.startTunnel(profileID = profileID, smartRouting = true)
            val running = waitForDurableVpnRunning(client, profileID)
            val activeSourceStateVersion = requireNotNull(optionalAppliedStateVersion(running))
            assertTrue(
                "durable tunnel source $activeSourceStateVersion does not cover requested $sourceStateVersion",
                activeSourceStateVersion.covers(sourceStateVersion),
            )

            val nextStrategy = if (before.runtimePolicy.strategy == RuntimeStrategy.RUNTIME_STRATEGY_MANUAL_ORDER) {
                RuntimeStrategy.RUNTIME_STRATEGY_BALANCED
            } else {
                RuntimeStrategy.RUNTIME_STRATEGY_MANUAL_ORDER
            }
            val policy = RuntimePolicyCommand.newBuilder()
                .setEnabled(true)
                .addCandidatePaths(PathRef.newBuilder().setType(PathType.PATH_TYPE_DIRECT))
                .setStrategy(nextStrategy)
                .setLogLevel(RuntimeLogLevel.RUNTIME_LOG_LEVEL_INFO)
                .setCacheTtlSeconds(604_800)
                .setSuspectThreshold(2)
                .setProbeTimeoutMs(5_000)
                .setProbeExpected("auto")
                .setBandwidthBytes(524_288)
                .build()
            fun commitPolicy(dynamicRules: Boolean): AndroidCoreStateVersion {
                val receipt = client.upsertRuntimePolicy(profileID, policy, dynamicRules).mutation
                return canonicalCoreStateVersion(
                    present = receipt.hasStateVersion(),
                    version = receipt.stateVersion,
                    field = "upsert_runtime_policy.mutation.state_version",
                )
            }

            // A ranking-only edit installs a new plan on the same native owner.
            val artifact = running.lifecycle.artifactApply.appliedArtifact
            val planReceipt = commitPolicy(artifact.smartRouting)
            val after = runtime.runtimeConfig(profileID)
            assertTrue(runtime.stateVersion(after).covers(planReceipt))
            val planHash = after.adaptiveRoutingPolicy.canonicalPolicySha256
            assertTrue(planHash.isNotEmpty() && planHash != before.adaptiveRoutingPolicy.canonicalPolicySha256)
            val refreshed = waitForDurableVpnRunning(client, profileID, planHash)
            assertEquals(running.lifecycle.session.session, refreshed.lifecycle.session.session)
            assertEquals(artifact, refreshed.lifecycle.artifactApply.appliedArtifact)

            // A change to the executable routing mode must also advance the artifact receipt.
            val desiredSmartRouting = !artifact.smartRouting
            val applied = waitForRuntimeApply(
                client = client,
                profileID = profileID,
                sourceStateVersion = planReceipt,
                receiptStateVersion = commitPolicy(desiredSmartRouting),
            )
            assertEquals(desiredSmartRouting, applied.lifecycle.artifactApply.appliedArtifact.smartRouting)
        } catch (failure: Throwable) {
            primaryFailure = failure
            throw failure
        } finally {
            val cleanupFailure = runCatching { stopDurableVpnIfNeeded(client) }.exceptionOrNull()
            if (cleanupFailure != null) {
                runCatching { stopDurableVpnThroughFramework(context) }
                    .exceptionOrNull()
                    ?.let(cleanupFailure::addSuppressed)
                if (primaryFailure == null) {
                    throw cleanupFailure
                }
                primaryFailure.addSuppressed(cleanupFailure)
            }
        }
    }

    @Test
    fun vpnCapturesExternalTrafficWhileSystemStackOwnerStaysInVpn() {
        val fixture = captureFixture
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val client = ProductionControlV1ConnectedTestClient(context)
        stopDurableVpnIfNeeded(client)
        NetpilotRuntime.setup(context)
        initializeCoreForTest()

        val profileID = CoreControlV1ConnectedTestClient(context)
            .saveProfile("instrumented-host-traffic", sampleConfig.replace("MATCH,SELECT", "MATCH,DIRECT"))
            .profileId
        TypedRuntimeTestClient(context).createRule(
            profileID,
            RuleOverlayCommand.newBuilder()
                .setName("host fixture direct")
                .setEnabled(true)
                .setKind(fixture.matchKind)
                .setValue(fixture.matchValue)
                .setStrategy(RuntimeStrategy.RUNTIME_STRATEGY_BALANCED)
                .setCacheTtlSeconds(604_800)
                .setFixedPath(PathRef.newBuilder().setType(PathType.PATH_TYPE_DIRECT))
                .build(),
        )
        val clashPort = allocateLoopbackClashPort(39100)
        val compileResponse = ProductionControlV1ConnectedTestClient(context).prepareTunnelArtifact(
            profileID = profileID,
            minimumStateVersion = TypedRuntimeTestClient(context).runtimeStateVersion(profileID),
            clashPort = clashPort,
            controllerSecret = EXECUTABLE_MIHOMO_TEST_CONTROLLER_SECRET,
        )
        val config = compileResponse.configYaml
        assertTrue(config, config.contains("MATCH,DIRECT"))
        val selection = RuntimePathSelector.select(AndroidNetpilotRuntimeSnapshotProvider.read(profileID), fixture.expectedHost)
        assertEquals(app.netpilot.contract.v1.RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY_FIXED, selection.source)
        assertEquals(listOf(AndroidRuntimePath("direct")), selection.paths)
        assertExecutableMihomoControllerContract(
            label = "external traffic executable artifact",
            configYaml = config,
            expectedPort = clashPort,
            expectedSecret = EXECUTABLE_MIHOMO_TEST_CONTROLLER_SECRET,
        )
        Mihomo.validateConfig(config)
        val sourceStateVersion = TypedRuntimeTestClient(context).runtimeStateVersion(profileID)

        assertEquals(
            "VPN permission must be granted before the traffic-capture contract runs",
            null,
            VpnService.prepare(context),
        )
        try {
            client.startTunnel(profileID = profileID, smartRouting = true)
            val running = waitForDurableVpnRunning(client, profileID)
            assertTrue(
                "durable tunnel source does not cover prepared source $sourceStateVersion: $running",
                requireNotNull(optionalAppliedStateVersion(running)).covers(sourceStateVersion),
            )
            waitForRuntimeStatusActive()
            assertRuntimeMonitorDiagnosticsAvailable()
            val service = requireNotNull(AndroidVpnProcessController.activeService)
            val runtime = service.volatileProcessRuntimeStatus().service
            assertEquals("service_runtime=$runtime", false, runtime.selfExcludedFromVpn)
            assertFixtureTrafficObserved(fixture)
        } finally {
            stopDurableVpnIfNeeded(client)
        }
    }

    @Test
    fun staleNotificationStopPreservesActiveVpnOwnerAndPresentation() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        if (
            Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) !=
            PackageManager.PERMISSION_GRANTED
        ) {
            instrumentation.uiAutomation.grantRuntimePermission(
                context.packageName,
                Manifest.permission.POST_NOTIFICATIONS,
            )
        }
        val client = ProductionControlV1ConnectedTestClient(context)
        val notifications =
            context.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        stopDurableVpnIfNeeded(client)
        NetpilotRuntime.setup(context)
        initializeCoreForTest()
        val profileID = CoreControlV1ConnectedTestClient(context)
            .saveProfile("instrumented-stale-notification", sampleConfig)
            .profileId
        val staleTarget = AndroidVpnNotificationStopTarget("nst1:${"f".repeat(64)}")
        val stopEvents = CopyOnWriteArrayList<AndroidVpnNotificationStopDiagnosticEvent>()
        AndroidVpnNotificationStopDiagnostics.install { event -> stopEvents += event }

        assertEquals(
            "VPN permission must be granted before stale notification preservation runs",
            null,
            VpnService.prepare(context),
        )
        try {
            client.startTunnel(profileID = profileID, smartRouting = true)
            waitForDurableVpnRunning(client, profileID)
            val exactService = requireNotNull(AndroidVpnProcessController.activeService)
            val before = waitForActiveVpnNotification(notifications)
            val beforeTitle = before.extras.getCharSequence(Notification.EXTRA_TITLE).toString()
            val beforeText = before.extras.getCharSequence(Notification.EXTRA_TEXT).toString()
            val beforeStopTarget = before.extras.getString(
                AndroidVpnNotificationController.EXTRA_RECEIPT_STOP_TARGET,
            )
            val beforeContentHash = before.extras.getString(
                AndroidVpnNotificationController.EXTRA_RECEIPT_CONTENT_HASH,
            )
            assertTrue(beforeStopTarget == null || beforeStopTarget != staleTarget.value)
            val beforeAction = requireNotNull(before.actions?.single()?.actionIntent)
            assertEquals(context.packageName, beforeAction.creatorPackage)
            val action = PendingIntent.getBroadcast(
                context,
                AndroidVpnNotificationStopIntentContract.PENDING_INTENT_REQUEST_CODE,
                AndroidVpnNotificationStopIntentCodec.create(context, staleTarget),
                PendingIntent.FLAG_ONE_SHOT or PendingIntent.FLAG_IMMUTABLE,
            )

            action.send()
            val outcome = waitForNotificationStopOutcome(stopEvents, staleTarget)
            assertEquals(AndroidVpnNotificationStopResult.Superseded, outcome.result)
            waitForNotificationStopPresentationRestore(client, outcome.serviceStartID)
            assertSame(exactService, AndroidVpnProcessController.activeService)
            val after = waitForActiveVpnNotification(notifications)
            assertEquals(
                beforeTitle,
                after.extras.getCharSequence(Notification.EXTRA_TITLE).toString(),
            )
            assertEquals(
                beforeText,
                after.extras.getCharSequence(Notification.EXTRA_TEXT).toString(),
            )
            assertEquals(
                beforeStopTarget,
                after.extras.getString(
                    AndroidVpnNotificationController.EXTRA_RECEIPT_STOP_TARGET,
                ),
            )
            assertEquals(
                beforeContentHash,
                after.extras.getString(
                    AndroidVpnNotificationController.EXTRA_RECEIPT_CONTENT_HASH,
                ),
            )
            assertEquals(before.actions?.size ?: 0, after.actions?.size ?: 0)
            assertEquals(beforeAction, after.actions?.singleOrNull()?.actionIntent)
            val running = client.tunnelStatus()
            assertEquals(
                TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING,
                running.lifecycle.state,
            )
            assertEquals(profileID, running.lifecycle.profileId)
            assertTrue(running.runtime.hostRuntimeActive)
            assertTrue(running.runtime.ingressActive)
            assertTrue(running.runtime.controlEndpointActive)
        } finally {
            AndroidVpnNotificationStopDiagnostics.install { }
            stopDurableVpnIfNeeded(client)
        }
    }

    private fun waitForRuntimeStatusActive() {
        val deadline = System.currentTimeMillis() + 10_000
        var lastStatus = AndroidVpnProcessController.runtimeSnapshot()
        while (System.currentTimeMillis() < deadline) {
            lastStatus = AndroidVpnProcessController.runtimeSnapshot()
            if (
                lastStatus.hostRuntimeActive == true &&
                lastStatus.ingressActive == true &&
                lastStatus.controlEndpointActive == true &&
                lastStatus.monitor?.connectionState == AndroidRuntimeMonitorConnectionState.Connected
            ) {
                return
            }
            Thread.sleep(250)
        }
        throw AssertionError("VPN runtime flags not active: $lastStatus")
    }

    private fun waitForNotificationStopOutcome(
        events: List<AndroidVpnNotificationStopDiagnosticEvent>,
        target: AndroidVpnNotificationStopTarget,
    ): AndroidVpnNotificationStopDiagnosticEvent.Outcome {
        val deadline = SystemClock.elapsedRealtime() + NOTIFICATION_STOP_TIMEOUT_MS
        while (true) {
            events.filterIsInstance<AndroidVpnNotificationStopDiagnosticEvent.Outcome>()
                .singleOrNull { outcome -> outcome.target == target }
                ?.let { return it }
            if (SystemClock.elapsedRealtime() >= deadline) break
            SystemClock.sleep(RUNTIME_APPLY_POLL_INTERVAL_MS)
        }
        throw AssertionError("notification Stop outcome was not observed for ${target.value}")
    }

    private fun waitForNotificationStopPresentationRestore(
        client: ProductionControlV1ConnectedTestClient,
        startID: Int,
    ) {
        val expected =
            "notification Stop restored existing durable presentation startId=$startID"
        val deadline = SystemClock.elapsedRealtime() + NOTIFICATION_STOP_TIMEOUT_MS
        var lastDetails = emptyList<String>()
        while (SystemClock.elapsedRealtime() < deadline) {
            lastDetails = client.tunnelStatus().runtime.eventsList.map { it.detail }
            if (expected in lastDetails) return
            SystemClock.sleep(RUNTIME_APPLY_POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "notification Stop did not restore the exact durable presentation; " +
                "expected=$expected events=$lastDetails",
        )
    }

    private fun waitForActiveVpnNotification(manager: NotificationManager): Notification {
        val deadline = SystemClock.elapsedRealtime() + NOTIFICATION_STOP_TIMEOUT_MS
        val runningCopies = setOf(
            nativeNotificationCopyForStatus("en", "running"),
            nativeNotificationCopyForStatus("zh", "running"),
        )
        while (SystemClock.elapsedRealtime() < deadline) {
            manager.activeNotifications
                .singleOrNull { it.id == NetpilotVpnService.NOTIFICATION_ID }
                ?.notification
                ?.takeIf { notification ->
                    NativeNotificationCopy(
                        title = notification.extras
                            .getCharSequence(Notification.EXTRA_TITLE).toString(),
                        body = notification.extras
                            .getCharSequence(Notification.EXTRA_TEXT).toString(),
                    ) in runningCopies
                }
                ?.let { return it }
            SystemClock.sleep(RUNTIME_APPLY_POLL_INTERVAL_MS)
        }
        throw AssertionError("exact durable VPN notification was not active")
    }

    private fun waitForDurableVpnRunning(
        client: ProductionControlV1ConnectedTestClient,
        profileID: String,
        expectedPlanHash: String? = null,
    ): app.netpilot.contract.v1.TunnelStatusResponse {
        val deadline = SystemClock.elapsedRealtime() + RUNTIME_APPLY_TIMEOUT_MS
        var lastStatus = client.tunnelStatus()
        while (true) {
            if (
                lastStatus.lifecycle.state ==
                TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING &&
                lastStatus.lifecycle.profileId == profileID &&
                lastStatus.lifecycle.artifactApply.state ==
                TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED &&
                lastStatus.runtime.hostRuntimeActive &&
                lastStatus.runtime.ingressActive &&
                lastStatus.runtime.controlEndpointActive &&
                lastStatus.runtime.hasMonitor() &&
                lastStatus.runtime.monitor.connectionState ==
                RuntimeMonitorConnectionState.RUNTIME_MONITOR_CONNECTION_STATE_CONNECTED &&
                optionalAppliedStateVersion(lastStatus) != null &&
                (expectedPlanHash == null || lastStatus.runtime.monitor.adaptiveRoutePlan.let {
                    it.installed && it.profileId == profileID && it.canonicalPolicySha256 == expectedPlanHash
                })
            ) {
                return lastStatus
            }
            if (SystemClock.elapsedRealtime() >= deadline) break
            SystemClock.sleep(RUNTIME_APPLY_POLL_INTERVAL_MS)
            lastStatus = client.tunnelStatus()
        }
        throw AssertionError("durable VPN did not reach RUNNING for $profileID: $lastStatus")
    }

    private fun stopDurableVpnIfNeeded(client: ProductionControlV1ConnectedTestClient) {
        var status = client.tunnelStatus()
        if (
            status.lifecycle.session.hasSession() &&
            status.lifecycle.state != TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED
        ) {
            client.stopTunnel()
        }
        val deadline = SystemClock.elapsedRealtime() + RUNTIME_APPLY_TIMEOUT_MS
        while (true) {
            status = client.tunnelStatus()
            if (
                status.lifecycle.state ==
                TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED &&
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
            if (SystemClock.elapsedRealtime() >= deadline) break
            SystemClock.sleep(RUNTIME_APPLY_POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "durable VPN did not stop: $status runtime=${AndroidVpnProcessController.runtimeSnapshot()}",
        )
    }

    /** Instrumentation-only fail-safe when corrupt Authority prevents a typed OP213 cleanup. */
    private fun stopDurableVpnThroughFramework(context: Context) {
        AndroidVpnProcessController.activeService?.let { service ->
            service.onRevoke()
            service.stopSelf()
        }
        context.stopService(Intent(context, NetpilotVpnService::class.java))
        val deadline = SystemClock.elapsedRealtime() + FRAMEWORK_SERVICE_STOP_TIMEOUT_MS
        var lastStatus = AndroidVpnProcessController.runtimeSnapshot()
        while (true) {
            lastStatus = AndroidVpnProcessController.runtimeSnapshot()
            if (
                AndroidVpnProcessController.activeService == null &&
                lastStatus.hostRuntimeActive == false &&
                lastStatus.ingressActive == false &&
                lastStatus.controlEndpointActive == false &&
                lastStatus.monitor == null
            ) {
                return
            }
            if (SystemClock.elapsedRealtime() >= deadline) break
            SystemClock.sleep(RUNTIME_APPLY_POLL_INTERVAL_MS)
        }
        throw AssertionError("framework failed to stop durable VPN resources: $lastStatus")
    }

    private fun waitForRuntimeApply(
        client: ProductionControlV1ConnectedTestClient,
        profileID: String,
        sourceStateVersion: AndroidCoreStateVersion,
        receiptStateVersion: AndroidCoreStateVersion,
    ): app.netpilot.contract.v1.TunnelStatusResponse {
        assertTrue(
            "mutation receipt $receiptStateVersion does not cover tunnel source $sourceStateVersion",
            receiptStateVersion.covers(sourceStateVersion),
        )
        val deadline = SystemClock.elapsedRealtime() + RUNTIME_APPLY_TIMEOUT_MS
        var lastStatus = client.tunnelStatus()
        while (true) {
            val apply = lastStatus.lifecycle.artifactApply
            if (apply.state == TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_FAILED) {
                throw AssertionError(
                    "runtime apply failed for receipt $receiptStateVersion: " +
                        "target=${optionalTargetStateVersion(lastStatus)} " +
                        "applied=${optionalAppliedStateVersion(lastStatus)} " +
                        "error=${apply.failure.message} status=$lastStatus",
                )
            }
            val targetStateVersion = optionalTargetStateVersion(lastStatus)
            val appliedStateVersion = optionalAppliedStateVersion(lastStatus)
            if (
                lastStatus.lifecycle.state ==
                TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING &&
                lastStatus.lifecycle.profileId == profileID &&
                apply.state == TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED &&
                targetStateVersion != null &&
                targetStateVersion == appliedStateVersion &&
                appliedStateVersion.covers(receiptStateVersion)
            ) {
                return lastStatus
            }
            if (SystemClock.elapsedRealtime() >= deadline) {
                break
            }
            SystemClock.sleep(RUNTIME_APPLY_POLL_INTERVAL_MS)
            lastStatus = client.tunnelStatus()
        }
        throw AssertionError(
            "runtime apply did not reach APPLIED for receipt $receiptStateVersion: " +
                "target=${optionalTargetStateVersion(lastStatus)} " +
                "applied=${optionalAppliedStateVersion(lastStatus)} status=$lastStatus",
        )
    }

    private fun optionalTargetStateVersion(
        status: app.netpilot.contract.v1.TunnelStatusResponse,
    ): AndroidCoreStateVersion? =
        status.lifecycle.artifactApply
            .takeIf { it.hasTargetCoreStateVersion() }
            ?.let { apply ->
                canonicalCoreStateVersion(
                    present = true,
                    version = apply.targetCoreStateVersion,
                    field = "get_tunnel_status.lifecycle.artifact_apply.target_core_state_version",
                )
            }

    private fun optionalAppliedStateVersion(
        status: app.netpilot.contract.v1.TunnelStatusResponse,
    ): AndroidCoreStateVersion? =
        status.lifecycle.artifactApply
            .takeIf { it.hasAppliedCoreStateVersion() }
            ?.let { apply ->
                canonicalCoreStateVersion(
                    present = true,
                    version = apply.appliedCoreStateVersion,
                    field = "get_tunnel_status.lifecycle.artifact_apply.applied_core_state_version",
                )
            }

    private fun assertRuntimeMonitorDiagnosticsAvailable() {
        val status = AndroidVpnProcessController.runtimeSnapshot()
        val monitor = requireNotNull(status.monitor) { "runtime monitor missing: $status" }
        assertTrue("status=$status", monitor.eventCount >= 0L)
        assertTrue("status=$status", monitor.skippedEventCount >= 0L)
        assertTrue("status=$status", monitor.pendingEventBatches >= 0L)
        assertTrue("status=$status", monitor.droppedEventBatches >= 0L)
    }

    private fun assertMihomoRuntimeObservable() {
        val traffic = JSONObject(Mihomo.trafficJSON())
        listOf("upload", "download", "uploadTotal", "downloadTotal").forEach { field ->
            assertTrue("Mihomo traffic snapshot omitted $field: $traffic", traffic.has(field))
        }
        val connections = JSONObject(Mihomo.connectionsJSON())
        assertTrue(
            "Mihomo connection snapshot omitted connections: $connections",
            connections.has("connections"),
        )
    }

    private fun assertPathDiagnosticsAvailable(profileID: String) {
        LocalHttpEndpoint().use { endpoint ->
            val response = NetpilotPathDiagnostics.typedRunner.probePaths(
                PathProbeRequest(
                    profileID = profileID,
                    url = endpoint.url,
                    maxPaths = 1,
                ),
            )
            val result = response.results.single()
            assertTrue(response.toString(), response.samplesRecorded)
            assertEquals(PathProbeSource.RuntimePolicy, response.pathSource)
            assertEquals(1, response.pathCount)
            assertEquals(1, response.sampleCount)
            assertEquals("DIRECT", result.tag)
            assertTrue(result.toString(), result.elapsedMS >= 0)
            assertTrue(
                "Mihomo did not resolve the built-in DIRECT proxy: $result",
                !result.error.contains("resource not found", ignoreCase = true),
            )
            assertTrue("DIRECT loopback delay probe failed: $result", result.ok)
            assertEquals(200, result.statusCode)
            assertTrue(result.toString(), (result.delayMS ?: -1L) >= 0)
            assertEquals("", result.error)
        }
    }

    private fun assertFixtureTrafficObserved(fixture: TrafficFixture) {
        val observedTargets = linkedSetOf<String>()
        val baselineConnectionIDs = runCatching {
            parseMihomoConnections(Mihomo.connectionsJSON(), System.currentTimeMillis())
                .mapTo(mutableSetOf()) { it.id }
        }.getOrDefault(mutableSetOf())
        val probeStartedMs = System.currentTimeMillis()
        var matchingFreshConnectionID: String? = null
        fun observeConnections() {
            runCatching {
                parseMihomoConnections(Mihomo.connectionsJSON(), System.currentTimeMillis())
            }.getOrDefault(emptyList()).forEach { snapshot ->
                observedTargets += snapshot.host
                observedTargets += snapshot.destination
                if (
                    matchingFreshConnectionID == null &&
                    snapshot.id !in baselineConnectionIDs &&
                    snapshot.createdAt >= probeStartedMs &&
                    snapshot.host.trim().trimEnd('.').equals(
                        fixture.expectedHost.trim().trimEnd('.'),
                        ignoreCase = true,
                    ) &&
                    destinationPort(snapshot.destination) == fixture.expectedPort
                ) {
                    matchingFreshConnectionID = snapshot.id
                }
            }
        }
        val triggerFailure = AtomicReference<Throwable?>()
        val trigger = Thread(
            { runCatching { fixture.trigger() }.onFailure(triggerFailure::set) },
            "mihomo-traffic-fixture",
        ).apply {
            isDaemon = true
            start()
        }
        val probeCompletionBudgetMs =
            (EXTERNAL_PROBE_TIMEOUT_SECONDS + EXTERNAL_PROBE_GRACE_SECONDS) * 1_000L
        val deadline = SystemClock.elapsedRealtime() + probeCompletionBudgetMs
        while (trigger.isAlive && SystemClock.elapsedRealtime() < deadline) {
            observeConnections()
            Thread.sleep(50L)
        }
        // Recently closed Mihomo trackers remain visible for five seconds, so this final poll also
        // catches a short successful connection that settled between the last loop check and join.
        observeConnections()
        val remainingMs = (deadline - SystemClock.elapsedRealtime()).coerceAtLeast(0L)
        if (remainingMs > 0L) {
            trigger.join(remainingMs)
        }
        assertTrue(
            "traffic fixture probe outlived its bounded completion budget: " +
                "budgetMs=$probeCompletionBudgetMs targets=$observedTargets",
            !trigger.isAlive,
        )
        triggerFailure.get()?.let { throw it }
        assertTrue(
            "Mihomo observed no fresh matching successful traffic connection: " +
                "baselineIDs=$baselineConnectionIDs probeStartedMs=$probeStartedMs " +
                "expected=${fixture.expectedHost}:${fixture.expectedPort} " +
                "targets=$observedTargets",
            matchingFreshConnectionID != null,
        )
    }

    private fun destinationPort(destination: String): Int? {
        val normalized = destination.trim()
        if (normalized.startsWith('[')) {
            val bracket = normalized.lastIndexOf("]:")
            if (bracket <= 0) return null
            return normalized.substring(bracket + 2).toIntOrNull()
        }
        val colon = normalized.lastIndexOf(':')
        if (colon <= 0 || colon == normalized.lastIndex) return null
        return normalized.substring(colon + 1).toIntOrNull()
    }

    private fun getHTTPStatus(url: String): Int {
        val endpoint = URL(url)
        val connection = endpoint.openConnection() as HttpURLConnection
        return try {
            connection.connectTimeout = 2_000
            connection.readTimeout = 2_000
            connection.requestMethod = "GET"
            connection.responseCode
        } finally {
            connection.disconnect()
        }
    }

    private fun TrafficFixture.trigger() {
        if (shellCommand.isBlank()) {
            if (expectedStatuses.isEmpty()) {
                runCatching { getHTTPStatus(url) }
            } else {
                assertTrue("unexpected HTTP status for $url", getHTTPStatus(url) in expectedStatuses)
            }
            return
        }
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val startedElapsedMs = SystemClock.elapsedRealtime()
        val body = "echo $EXTERNAL_PROBE_START_MARKER=started; " +
            "echo $EXTERNAL_PROBE_UID_MARKER=${'$'}(id -u); " +
            "toybox timeout -s KILL $EXTERNAL_PROBE_TIMEOUT_SECONDS sh -c " +
            shellSingleQuote(shellCommand) +
            "; rc=${'$'}?; echo $EXTERNAL_PROBE_COMMAND_RC_MARKER=${'$'}rc; " +
            "echo $EXTERNAL_PROBE_END_MARKER=completed"
        val command = encodedUiAutomationShellCommand(body)
        val output = instrumentation.uiAutomation.executeShellCommand(command).let { descriptor ->
            ParcelFileDescriptor.AutoCloseInputStream(descriptor)
                .bufferedReader()
                .use { it.readText() }
        }
        val durationMs = SystemClock.elapsedRealtime() - startedElapsedMs
        fun markerValue(marker: String): String? =
            Regex("(?m)^${Regex.escape(marker)}=([^\\r\\n]+)\\s*$")
                .find(output)
                ?.groupValues
                ?.get(1)
                ?.trim()
        assertEquals("external probe did not start: output=${output.take(300)}", "started", markerValue(EXTERNAL_PROBE_START_MARKER))
        assertEquals("external probe did not run as shell UID: output=${output.take(300)}", SHELL_UID, markerValue(EXTERNAL_PROBE_UID_MARKER)?.toIntOrNull())
        assertEquals("external probe wrapper failed: output=${output.take(300)}", 0, markerValue(EXTERNAL_PROBE_COMMAND_RC_MARKER)?.toIntOrNull())
        assertEquals("external probe did not complete: output=${output.take(300)}", "completed", markerValue(EXTERNAL_PROBE_END_MARKER))
        assertTrue(
            "external probe exceeded its bounded completion contract: durationMs=$durationMs",
            durationMs in 0..(EXTERNAL_PROBE_TIMEOUT_SECONDS + EXTERNAL_PROBE_GRACE_SECONDS) * 1_000L,
        )
        expectedShellExitCode?.let { expected ->
            val marker = requireNotNull(shellExitMarker)
            val actual = Regex("${Regex.escape(marker)}(\\d+)")
                .find(output)
                ?.groupValues
                ?.get(1)
                ?.toIntOrNull()
            assertEquals(
                "external shell probe failed command=$shellCommand output=${output.take(300)}",
                expected,
                actual,
            )
        }
    }

    private fun shellSingleQuote(value: String): String =
        "'" + value.replace("'", "'\\''") + "'"

    private fun initializeCoreForTest() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        AndroidNetpilotCoreRuntime.ensureInitialized(context)
    }

    private class LocalHttpEndpoint : AutoCloseable {
        private val server = ServerSocket(0, 1, InetAddress.getByName("127.0.0.1"))
        private val thread = Thread({ serveOneRequest() }, "netpilot-local-http").apply {
            isDaemon = true
            start()
        }

        val url: String = "http://127.0.0.1:${server.localPort}/generate_204"

        private fun serveOneRequest() {
            runCatching {
                server.accept().use { socket ->
                    drainRequestHeaders(socket)
                    socket.getOutputStream().use { output ->
                        output.write(
                            "HTTP/1.1 204 No Content\r\nConnection: close\r\nContent-Length: 0\r\n\r\n"
                                .toByteArray(Charsets.US_ASCII),
                        )
                        output.flush()
                    }
                }
            }
        }

        private fun drainRequestHeaders(socket: Socket) {
            socket.soTimeout = 5_000
            val input = socket.getInputStream()
            var previous = -1
            var current: Int
            var newlineCount = 0
            while (input.read().also { current = it } != -1) {
                if (previous == '\r'.code && current == '\n'.code) {
                    newlineCount += 1
                    if (newlineCount == 2) {
                        return
                    }
                } else if (current != '\r'.code) {
                    newlineCount = 0
                }
                previous = current
            }
        }

        override fun close() {
            runCatching { server.close() }
            runCatching { thread.join(1_000) }
        }
    }

    private data class TrafficFixture(
        val url: String,
        val expectedHost: String,
        val expectedPort: Int,
        val matchKind: RuntimeMatchKind,
        val matchValue: String,
        val expectedStatuses: Set<Int>,
        val shellCommand: String = "",
        val shellExitMarker: String? = null,
        val expectedShellExitCode: Int? = null,
    )

    private companion object {
        const val RUNTIME_APPLY_TIMEOUT_MS = 120_000L
        const val RUNTIME_APPLY_POLL_INTERVAL_MS = 200L
        const val FRAMEWORK_SERVICE_STOP_TIMEOUT_MS = 20_000L
        const val NOTIFICATION_STOP_TIMEOUT_MS = 30_000L
        const val SHELL_UID = 2_000
        const val EXTERNAL_PROBE_TIMEOUT_SECONDS = 30
        const val EXTERNAL_PROBE_GRACE_SECONDS = 10
        const val EXTERNAL_PROBE_START_MARKER = "NETPILOT_EXTERNAL_PROBE_START"
        const val EXTERNAL_PROBE_UID_MARKER = "NETPILOT_EXTERNAL_PROBE_UID"
        const val EXTERNAL_PROBE_COMMAND_RC_MARKER = "NETPILOT_EXTERNAL_PROBE_COMMAND_RC"
        const val EXTERNAL_PROBE_END_MARKER = "NETPILOT_EXTERNAL_PROBE_END"
        const val CONNECT_ONLY_REMOTE_HOLD_MS = 3_000L

        val captureFixture = TrafficFixture(
            url = "https://www.baidu.com/",
            expectedHost = "www.baidu.com",
            expectedPort = 443,
            matchKind = RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN_SUFFIX,
            matchValue = "baidu.com",
            expectedStatuses = emptySet(),
            // Hold stdin briefly so the active tracker is observable, then force nc to exit one
            // second after stdin EOF instead of waiting for the TLS peer to close its socket.
            shellCommand =
                "sh -c '(sleep 3) | toybox nc -q 1 -w 12 www.baidu.com 443 " +
                    ">/dev/null 2>&1; rc=${'$'}?; echo NETPILOT_EXTERNAL_NC_RC=${'$'}rc'",
            shellExitMarker = "NETPILOT_EXTERNAL_NC_RC=",
            expectedShellExitCode = 0,
        )

        val sampleConfig = """
            mixed-port: 7890
            allow-lan: false
            mode: rule
            log-level: info

            proxies:
              - name: demo-ss-1
                type: ss
                server: example-ss.invalid
                port: 8388
                cipher: aes-128-gcm
                password: fake-password
              - name: demo-vmess-1
                type: vmess
                server: example-vmess.invalid
                port: 443
                uuid: 00000000-0000-4000-8000-000000000000
                alterId: 0
                cipher: auto
                tls: true

            proxy-groups:
              - name: AUTO
                type: url-test
                proxies:
                  - demo-ss-1
                  - demo-vmess-1
                url: https://www.gstatic.com/generate_204
                interval: 300
              - name: SELECT
                type: select
                proxies:
                  - AUTO
                  - DIRECT

            rules:
              - DOMAIN-SUFFIX,example.invalid,SELECT
              - MATCH,SELECT
        """.trimIndent()
    }
}

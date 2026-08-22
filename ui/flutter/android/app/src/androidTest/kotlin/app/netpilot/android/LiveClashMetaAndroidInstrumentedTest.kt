package app.netpilot.android

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.os.ParcelFileDescriptor
import android.os.Process
import android.os.SystemClock
import android.util.Log
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.BuiltInPolicyRef
import app.netpilot.contract.v1.ListProfilesRequest
import app.netpilot.contract.v1.PathRef
import app.netpilot.contract.v1.PathType
import app.netpilot.contract.v1.RoutingPolicyMode
import app.netpilot.contract.v1.RuntimeLogLevel
import app.netpilot.contract.v1.RuntimeEvidenceProducerKind
import app.netpilot.contract.v1.RuntimeMonitorConnectionState
import app.netpilot.contract.v1.RuntimePolicyCommand
import app.netpilot.contract.v1.RuntimeStrategy
import app.netpilot.contract.v1.TunnelArtifactApplyState
import app.netpilot.contract.v1.TunnelLifecycleState
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelStatusResponse
import app.netpilot.contract.v1.UpsertCustomRoutingPolicyCommand
import io.nekohasekai.mihomo.Mihomo
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith
import java.io.EOFException
import java.io.IOException
import java.net.HttpURLConnection
import java.net.Inet4Address
import java.net.InetAddress
import java.net.NetworkInterface
import java.net.URL
import java.security.MessageDigest

/**
 * Physical-device acceptance for the exact private Clash Meta YAML.
 *
 * The broad connected-test suite does not own the private fixture or a physical device, so it
 * reports this testcase as skipped. An explicitly selected invocation is never allowed to skip:
 * the dedicated script supplies an opt-in flag plus the source fixture hash/size, and a missing
 * argument, asset, VPN grant, probe, observation, Stop, or second Start is a hard failure.
 */
@RunWith(AndroidJUnit4::class)
class LiveClashMetaAndroidInstrumentedTest {
    @Test
    fun importedPrivateYamlCompletesTwoDataPlaneCyclesAcrossStopAndRestart() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val arguments = InstrumentationRegistry.getArguments()
        requireDedicatedInvocationOrSkipBroadSuite(arguments)
        val retirementEvidenceRunID = requireRetirementEvidenceRunID(arguments)
        val expectMidStartNetworkRecovery =
            arguments.getString(MID_START_NETWORK_RECOVERY_ARGUMENT) == "true"

        val context = instrumentation.targetContext
        val content = readExactPrivateClashMetaAndroidYaml(instrumentation.context, arguments)
        assertEquals(
            "physical acceptance requires VPN authority before the dedicated test starts",
            null,
            VpnService.prepare(context),
        )

        val client = ProductionControlV1ConnectedTestClient(context)
        stopDurableVpnIfNeeded(client)
        NetpilotRuntime.setup(context)
        initializeCoreForTest(context)

        val core = CoreControlV1ConnectedTestClient(context)
        val imported = core.importProfile(PRIVATE_YAML_ASSET, content).profile
        assertTrue("fresh YAML import did not expose any nodes", imported.nodesCount > 0)
        assertTrue(
            "fresh YAML import did not expose any groups",
            imported.proxyGroupsCount > 0,
        )
        assertTrue("fresh YAML import did not expose any rules", imported.rulesCount > 0)
        val saved = core.saveProfile(PRIVATE_YAML_ASSET, content)
        val profileID = saved.profileId
        assertNotEquals(
            "durable save reused the content-derived preview identity",
            imported.id,
            profileID,
        )
        assertTrue(
            "durable save did not return an opaque stable profile identity",
            profileID.matches(Regex("profile_[0-9a-f]{32}")),
        )
        val savedCatalog = core.listProfiles(
            ListProfilesRequest.newBuilder().setPageSize(32).build(),
        )
        assertEquals("durable save did not activate its new profile", profileID, savedCatalog.activeProfileId)
        assertEquals("durable save did not create exactly one profile", 1, savedCatalog.profilesCount)
        assertTrue("durable save unexpectedly required a second catalogue page", savedCatalog.nextPageToken.isEmpty())
        val savedSummary = savedCatalog.profilesList.single()
        assertEquals(profileID, savedSummary.id)
        assertEquals(PRIVATE_YAML_ASSET, savedSummary.sourceName)
        assertEquals(imported.contentSha256, savedSummary.contentSha256)
        assertEquals(imported.configHash, savedSummary.configHash)
        assertEquals(imported.nodesCount, savedSummary.nodeCount)
        assertEquals(imported.proxyGroupsCount, savedSummary.proxyGroupCount)
        assertEquals(imported.rulesCount, savedSummary.ruleCount)
        val savedContent = core.getProfileContent(
            profileID = profileID,
            expectedContentSHA256 = savedSummary.contentSha256,
        )
        assertEquals(profileID, savedContent.profileId)
        assertEquals(savedSummary.contentSha256, savedContent.contentSha256)
        assertEquals(content.toByteArray(Charsets.UTF_8).size.toLong(), savedContent.contentSizeBytes)
        assertEquals(
            savedSummary.contentSha256,
            "sha256:${savedContent.content.toByteArray(Charsets.UTF_8).sha256Hex()}",
        )

        val clashPort = allocateLoopbackClashPort(39_100)
        val controllerSecret =
            "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
        val sourceStateVersion = TypedRuntimeTestClient(context).runtimeStateVersion(profileID)
        // OP109 is a pure projection. Its immutable business bytes are the acceptance oracle for
        // production Start; only the Host-owned controller address and secret may differ later.
        val shapeProjection = client.prepareTunnelArtifact(
            profileID = profileID,
            minimumStateVersion = sourceStateVersion,
            clashPort = clashPort,
            controllerSecret = controllerSecret,
        )
        val projectedConfig = shapeProjection.configYaml
        assertPureProjectionShape(
            config = projectedConfig,
            clashPort = clashPort,
            controllerSecret = controllerSecret,
        )
        Mihomo.validateConfig(projectedConfig)
        val expectedBusinessConfig = bindBusinessConfig(
            label = "private-YAML OP109 projection",
            config = projectedConfig,
        )
        val rawIPv4ProbeHost = resolveReachableRawIPv4ProbeHost()

        val runtime = TypedRuntimeTestClient(context)
        var primaryFailure: Throwable? = null
        try {
            client.startTunnel(profileID = profileID, smartRouting = true)
            val firstRunning = waitForStaticVpnRunning(client, profileID)
            val firstRunningElapsedMs = SystemClock.elapsedRealtime()
            assertRunningAppliedArtifactBound(
                profileID = profileID,
                sourceStateVersion = sourceStateVersion,
                running = firstRunning,
                expectedBusinessConfig = expectedBusinessConfig,
            )
            runDataPlaneCycle(
                cycle = 1,
                instrumentation = instrumentation,
                profileID = profileID,
                runtime = runtime,
                running = firstRunning,
                rawIPv4ProbeHost = rawIPv4ProbeHost,
            )
            runSmartRoutingDeadlineSoak(
                instrumentation = instrumentation,
                client = client,
                profileID = profileID,
                runningStartedElapsedMs = firstRunningElapsedMs,
            )

            val firstRetirementBaseline = captureMihomoRetirementBaseline(
                context = context,
                label = "first Stop",
            )
            logRetirementEvidenceMarker(
                runID = retirementEvidenceRunID,
                cycle = 1,
                phase = RETIREMENT_PHASE_BEGIN,
                serviceGeneration = firstRetirementBaseline.serviceGeneration,
            )
            val firstStopped = stopDurableVpnIfNeeded(client)
            val firstRetiredProtection = assertCleanMihomoRetirement(
                label = "first Stop",
                cycle = 1,
                runID = retirementEvidenceRunID,
                context = context,
                baseline = firstRetirementBaseline,
            )
            assertExactSuccessor(
                label = "first Stop",
                previous = requireSessionCursor(firstRunning, "first running"),
                successor = requireSessionCursor(firstStopped, "first stopped"),
            )

            // Smart routing legitimately persists learned runtime state during the first cycle.
            // Rebind the second Start to the exact post-soak Core version and OP109 projection;
            // retaining the pre-soak version would turn successful learning into a false failure.
            val secondSourceStateVersion = runtime.runtimeStateVersion(profileID)
            val secondShapeProjection = client.prepareTunnelArtifact(
                profileID = profileID,
                minimumStateVersion = secondSourceStateVersion,
                clashPort = clashPort,
                controllerSecret = controllerSecret,
            )
            val secondExpectedBusinessConfig = bindBusinessConfig(
                label = "post-soak private-YAML OP109 projection",
                config = secondShapeProjection.configYaml,
            )
            client.startTunnel(profileID = profileID, smartRouting = true)
            val secondRunning = waitForStaticVpnRunning(client, profileID)
            val cycle2RouteFailureBaseline = if (expectMidStartNetworkRecovery) {
                assertExpectedMidStartNetworkRecovery(
                    instrumentation = instrumentation,
                    before = firstRetiredProtection,
                )
            } else {
                assertMihomoBridgeFailureCountersUnchanged(
                    label = "first Stop to second Start",
                    before = firstRetiredProtection,
                )
                AndroidExactSocketRouteTelemetrySnapshot.EMPTY
            }
            assertExactSuccessor(
                label = "second Start",
                previous = requireSessionCursor(firstStopped, "first stopped"),
                successor = requireSessionCursor(secondRunning, "second running"),
            )
            assertRunningAppliedArtifactBound(
                profileID = profileID,
                sourceStateVersion = secondSourceStateVersion,
                running = secondRunning,
                expectedBusinessConfig = secondExpectedBusinessConfig,
            )
            runDataPlaneCycle(
                cycle = 2,
                instrumentation = instrumentation,
                profileID = profileID,
                runtime = runtime,
                running = secondRunning,
                rawIPv4ProbeHost = rawIPv4ProbeHost,
                expectedRouteFailureBaseline = cycle2RouteFailureBaseline,
            )

            val secondRetirementBaseline = captureMihomoRetirementBaseline(
                context = context,
                label = "second Stop",
            )
            logRetirementEvidenceMarker(
                runID = retirementEvidenceRunID,
                cycle = 2,
                phase = RETIREMENT_PHASE_BEGIN,
                serviceGeneration = secondRetirementBaseline.serviceGeneration,
            )
            val secondStopped = stopDurableVpnIfNeeded(client)
            assertCleanMihomoRetirement(
                label = "second Stop",
                cycle = 2,
                runID = retirementEvidenceRunID,
                context = context,
                baseline = secondRetirementBaseline,
            )
            assertExactSuccessor(
                label = "second Stop",
                previous = requireSessionCursor(secondRunning, "second running"),
                successor = requireSessionCursor(secondStopped, "second stopped"),
            )
            runRoutingPolicyMatrix(
                instrumentation = instrumentation,
                client = client,
                profileID = profileID,
                profileContentSHA256 = savedSummary.contentSha256,
                runtime = runtime,
                clashPort = clashPort,
                controllerSecret = controllerSecret,
                rawIPv4ProbeHost = rawIPv4ProbeHost,
            )
            println("NETPILOT_LIVE_YAML_TWO_CYCLES=passed")
            println("NETPILOT_LIVE_YAML_STOP_RESTART=passed")
            println("NETPILOT_BROWSER_INTERACTIVE_ACCEPTANCE=not_run_required_separately")
        } catch (failure: Throwable) {
            primaryFailure = failure
            throw failure
        } finally {
            val cleanupFailure = runCatching { stopDurableVpnIfNeeded(client) }.exceptionOrNull()
            if (cleanupFailure != null && primaryFailure == null) {
                throw cleanupFailure
            }
            if (cleanupFailure != null) {
                primaryFailure?.addSuppressed(cleanupFailure)
            }
        }
    }

    private fun runRoutingPolicyMatrix(
        instrumentation: android.app.Instrumentation,
        client: ProductionControlV1ConnectedTestClient,
        profileID: String,
        profileContentSHA256: String,
        runtime: TypedRuntimeTestClient,
        clashPort: Int,
        controllerSecret: String,
        rawIPv4ProbeHost: String,
    ) {
        BUILT_IN_POLICY_CASES.forEach { policyCase ->
            val before = client.routingPolicyBundle(
                profileID = profileID,
                minimumStateVersion = runtime.runtimeStateVersion(profileID),
            )
            client.selectBuiltInRoutingPolicy(
                profileID = profileID,
                ref = BuiltInPolicyRef.newBuilder()
                    .setId(policyCase.id)
                    .setVersion(2)
                    .build(),
                expectedProfileContentSHA256 = profileContentSHA256,
                expectedCurrentPolicySHA256 = before.policySha256,
                selectedProxyPath = policyCase.selectedProxyPath,
            )
            val policy = client.routingPolicyBundle(
                profileID = profileID,
                minimumStateVersion = runtime.runtimeStateVersion(profileID),
            )
            assertEquals(RoutingPolicyMode.ROUTING_POLICY_MODE_BUILT_IN, policy.mode)
            assertTrue("${policyCase.id} did not retain built-in identity", policy.hasBuiltIn())
            assertEquals(policyCase.id, policy.builtIn.id)
            assertEquals(2, policy.builtIn.version)
            runRoutingPolicyDataPlaneCase(
                instrumentation = instrumentation,
                client = client,
                profileID = profileID,
                runtime = runtime,
                clashPort = clashPort,
                controllerSecret = controllerSecret,
                rawIPv4ProbeHost = rawIPv4ProbeHost,
                stage = policyCase.stage,
                expectedMode = RoutingPolicyMode.ROUTING_POLICY_MODE_BUILT_IN,
                expectedBuiltInID = policyCase.id,
                expectedSmartRouting = policy.dynamicRulesEnabled,
            )
        }

        CUSTOM_POLICY_CASES.forEach { policyCase ->
            val before = client.routingPolicyBundle(
                profileID = profileID,
                minimumStateVersion = runtime.runtimeStateVersion(profileID),
            )
            val command = UpsertCustomRoutingPolicyCommand.newBuilder()
                .setRuntimePolicy(policyCase.runtimePolicy)
                .setDynamicRulesEnabled(policyCase.dynamicRulesEnabled)
                .setExpectedProfileContentSha256(profileContentSHA256)
                .setExpectedCurrentPolicySha256(before.policySha256)
                .build()
            client.upsertCustomRoutingPolicy(profileID, command)
            val policy = client.routingPolicyBundle(
                profileID = profileID,
                minimumStateVersion = runtime.runtimeStateVersion(profileID),
            )
            assertEquals(RoutingPolicyMode.ROUTING_POLICY_MODE_CUSTOM, policy.mode)
            assertTrue("${policyCase.stage} retained a built-in identity", !policy.hasBuiltIn())
            assertTrue("${policyCase.stage} omitted custom dynamic-rules presence", policy.hasDynamicRulesEnabled())
            assertEquals(policyCase.dynamicRulesEnabled, policy.dynamicRulesEnabled)
            assertEquals(policyCase.runtimePolicy.strategy, policy.runtimePolicy.strategy)
            assertEquals(policyCase.runtimePolicy.candidatePathsList, policy.runtimePolicy.candidatePathsList)
            runRoutingPolicyDataPlaneCase(
                instrumentation = instrumentation,
                client = client,
                profileID = profileID,
                runtime = runtime,
                clashPort = clashPort,
                controllerSecret = controllerSecret,
                rawIPv4ProbeHost = rawIPv4ProbeHost,
                stage = policyCase.stage,
                expectedMode = RoutingPolicyMode.ROUTING_POLICY_MODE_CUSTOM,
                expectedBuiltInID = null,
                expectedSmartRouting = policy.dynamicRulesEnabled,
            )
        }
    }

    private fun runRoutingPolicyDataPlaneCase(
        instrumentation: android.app.Instrumentation,
        client: ProductionControlV1ConnectedTestClient,
        profileID: String,
        runtime: TypedRuntimeTestClient,
        clashPort: Int,
        controllerSecret: String,
        rawIPv4ProbeHost: String,
        stage: String,
        expectedMode: RoutingPolicyMode,
        expectedBuiltInID: String?,
        expectedSmartRouting: Boolean,
    ) {
        val sourceStateVersion = runtime.runtimeStateVersion(profileID)
        val projection = client.prepareTunnelArtifact(
            profileID = profileID,
            minimumStateVersion = sourceStateVersion,
            clashPort = clashPort,
            controllerSecret = controllerSecret,
        )
        assertEquals(expectedMode, projection.routingPolicyEvidence.mode)
        if (expectedBuiltInID == null) {
            assertTrue("$stage artifact retained built-in evidence", !projection.routingPolicyEvidence.hasBuiltIn())
        } else {
            assertEquals(expectedBuiltInID, projection.routingPolicyEvidence.builtIn.id)
        }
        val expectedBusinessConfig = bindBusinessConfig(
            label = "$stage routing-policy projection",
            config = projection.configYaml,
        )
        client.startTunnel(
            profileID = profileID,
            smartRouting = expectedSmartRouting,
        )
        val running = waitForStaticVpnRunning(client, profileID)
        assertRunningAppliedArtifactBound(
            profileID = profileID,
            sourceStateVersion = sourceStateVersion,
            running = running,
            expectedBusinessConfig = expectedBusinessConfig,
            expectedSmartRouting = expectedSmartRouting,
        )
        requireSuccessfulExternalProbe(
            cycle = 2,
            probe = externalTCPProbe(
                label = "$stage raw IPv4 TCP",
                host = rawIPv4ProbeHost,
                port = 443,
            ),
        )
        requireSuccessfulInProcessHTTPSProbe(
            cycle = 2,
            label = "$stage Google HTTPS response",
        )
        val stopped = stopDurableVpnIfNeeded(client)
        assertExactSuccessor(
            label = "$stage Stop",
            previous = requireSessionCursor(running, "$stage running"),
            successor = requireSessionCursor(stopped, "$stage stopped"),
        )
        reportDataPlaneStage(instrumentation, stage)
    }

    /**
     * Keeps both a hostname-routed browser-like flow and an in-process HTTPS flow alive past the
     * 35-second telemetry deadline and its 70-second successor window. A short start/stop smoke
     * cannot detect an auxiliary telemetry timeout that incorrectly tears down a healthy VPN.
     */
    private fun runSmartRoutingDeadlineSoak(
        instrumentation: android.app.Instrumentation,
        client: ProductionControlV1ConnectedTestClient,
        profileID: String,
        runningStartedElapsedMs: Long,
    ) {
        reportDataPlaneStage(instrumentation, "smart_routing_soak_started")
        var crossed35Seconds = false
        var crossed70Seconds = false

        SMART_ROUTING_SOAK_CHECKPOINTS_MS.forEach { checkpointMs ->
            val checkpointElapsedMs = runningStartedElapsedMs + checkpointMs
            val remainingMs = checkpointElapsedMs - SystemClock.elapsedRealtime()
            if (remainingMs > 0L) {
                SystemClock.sleep(remainingMs)
            }

            assertSmartRoutingRuntimeStillRunning(
                client = client,
                profileID = profileID,
                checkpointMs = checkpointMs,
            )
            requireSuccessfulExternalProbe(
                cycle = 1,
                probe = externalTCPProbe(
                    label = "smart-routing soak ${checkpointMs / 1_000L}s Baidu DNS plus TCP",
                    host = "www.baidu.com",
                    port = 443,
                ),
            )
            requireSuccessfulInProcessHTTPSProbe(
                cycle = 1,
                label = "smart-routing soak ${checkpointMs / 1_000L}s Google HTTPS response",
            )
            assertSmartRoutingRuntimeStillRunning(
                client = client,
                profileID = profileID,
                checkpointMs = checkpointMs,
            )

            val runningDurationMs = SystemClock.elapsedRealtime() - runningStartedElapsedMs
            if (!crossed35Seconds && runningDurationMs >= FIRST_TELEMETRY_DEADLINE_MS) {
                crossed35Seconds = true
                reportDataPlaneStage(instrumentation, "smart_routing_soak_crossed_35s")
            }
            if (!crossed70Seconds && runningDurationMs >= SECOND_TELEMETRY_DEADLINE_MS) {
                crossed70Seconds = true
                reportDataPlaneStage(instrumentation, "smart_routing_soak_crossed_70s")
            }
        }

        val runningDurationMs = SystemClock.elapsedRealtime() - runningStartedElapsedMs
        assertTrue(
            "smart-routing soak completed before its 90-second acceptance window: " +
                "runningDurationMs=$runningDurationMs ${dataPlaneSummary()}",
            runningDurationMs >= SMART_ROUTING_SOAK_MS,
        )
        assertTrue("smart-routing soak never crossed the 35-second telemetry deadline", crossed35Seconds)
        assertTrue("smart-routing soak never crossed the 70-second successor window", crossed70Seconds)
        reportDataPlaneStage(instrumentation, "smart_routing_soak_completed_90s")
        println("NETPILOT_LIVE_YAML_SMART_ROUTING_SOAK=passed")
    }

    private fun assertSmartRoutingRuntimeStillRunning(
        client: ProductionControlV1ConnectedTestClient,
        profileID: String,
        checkpointMs: Long,
    ) {
        val status = client.tunnelStatus()
        val label = "smart-routing soak checkpoint ${checkpointMs / 1_000L}s"
        assertEquals(
            "$label lost its durable running state: $status",
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING,
            status.lifecycle.state,
        )
        assertEquals("$label changed profile: $status", profileID, status.lifecycle.profileId)
        assertTrue("$label lost the Host runtime: $status", status.runtime.hostRuntimeActive)
        assertTrue("$label lost the TUN ingress: $status", status.runtime.ingressActive)
        assertTrue("$label lost the command endpoint: $status", status.runtime.controlEndpointActive)
        assertTrue("$label lost the runtime monitor: $status", status.runtime.hasMonitor())
        assertEquals(
            "$label runtime monitor disconnected: $status",
            RuntimeMonitorConnectionState.RUNTIME_MONITOR_CONNECTION_STATE_CONNECTED,
            status.runtime.monitor.connectionState,
        )
        val resources = checkNotNull(AndroidVpnProcessController.nativeRuntimeResourceEvidence()) {
            "$label has no exact VpnService resource evidence"
        }
        assertTrue("$label closed the Android TUN: ${dataPlaneSummary()}", resources.tunOpen)
        assertTrue(
            "$label stopped the native command server: ${dataPlaneSummary()}",
            resources.commandServerActive,
        )
        assertTrue(
            "$label stopped the native runtime monitor: ${dataPlaneSummary()}",
            resources.runtimeMonitorActive,
        )
        assertAndroidVpnDataPlaneReady(cycle = 1)
    }

    private fun requireDedicatedInvocationOrSkipBroadSuite(arguments: Bundle) {
        val enabled = arguments.getString(LIVE_GATE_ARGUMENT) == "true"
        val selectedTest = arguments.getString("class").orEmpty()
        val explicitlySelected = selectedTest.contains(javaClass.name)
        if (explicitlySelected && !enabled) {
            throw AssertionError(
                "explicit live YAML test selection requires -e $LIVE_GATE_ARGUMENT true; " +
                    "a dedicated acceptance invocation must fail instead of being reported as skipped",
            )
        }
        assumeTrue(
            "physical private-YAML acceptance is not part of the broad connected-test suite; " +
                "run make android-live-yaml-smoke-arm64 " +
                "ANDROID_LIVE_YAML_ARM64_ALLOW_APP_DATA_RESET=1 on a disposable test device",
            enabled,
        )
    }

    private fun requireRetirementEvidenceRunID(arguments: Bundle): String {
        val runID = arguments.getString(RETIREMENT_RUN_ID_ARGUMENT).orEmpty()
        assertTrue(
            "dedicated live YAML invocation omitted a safe retirement evidence run ID",
            RETIREMENT_RUN_ID_PATTERN.matches(runID),
        )
        return runID
    }

    private fun readExactPrivateClashMetaAndroidYaml(
        context: Context,
        arguments: Bundle,
    ): String {
        val expectedSHA256 = arguments.getString(LIVE_YAML_SHA256_ARGUMENT).orEmpty().lowercase()
        assertTrue(
            "dedicated live YAML invocation omitted a valid source SHA-256 argument",
            expectedSHA256.matches(Regex("[0-9a-f]{64}")),
        )
        val expectedBytes = arguments.getString(LIVE_YAML_BYTES_ARGUMENT)?.toLongOrNull()
        assertTrue(
            "dedicated live YAML invocation omitted a positive source byte count",
            expectedBytes != null && expectedBytes > 0L,
        )
        val hasAsset = context.assets.list("").orEmpty().contains(PRIVATE_YAML_ASSET)
        assertTrue(
            "private live profile asset is absent; NETPILOT_PRIVATE_YAML must be staged " +
                "into the androidTest APK by the dedicated gate",
            hasAsset,
        )
        val bytes = context.assets.open(PRIVATE_YAML_ASSET).use { it.readBytes() }
        assertEquals(
            "androidTest APK private YAML byte count differs from the exact host fixture",
            expectedBytes,
            bytes.size.toLong(),
        )
        assertEquals(
            "androidTest APK private YAML SHA-256 differs from the exact host fixture",
            expectedSHA256,
            bytes.sha256Hex(),
        )
        return bytes.toString(Charsets.UTF_8)
    }

    private fun assertPureProjectionShape(
        config: String,
        clashPort: Int,
        controllerSecret: String,
    ) {
        assertTrue("compiled config should preserve imported proxy groups", config.contains("proxy-groups:"))
        listOf("Auto", "Proxy", "Final").forEach { group ->
            assertTrue(
                "compiled config should preserve imported $group group",
                Regex("(?m)^\\s*-?\\s*name:\\s*[\\\"']?${Regex.escape(group)}[\\\"']?\\s*$")
                    .containsMatchIn(config),
            )
        }
        assertTrue("compiled config should preserve static rules", config.contains("rules:"))
        assertTrue("compiled config should preserve final static fallback", config.contains("MATCH,Final"))
        val compiledController = Regex(
            "(?m)^\\s*external-controller:\\s*[\"']?([^\\s\"'#]+)[\"']?\\s*$",
        ).find(config)?.groupValues?.get(1)
        assertEquals(
            "live smoke should compile the requested loopback Clash API controller",
            "127.0.0.1:$clashPort",
            compiledController,
        )
        val compiledSecret = Regex(
            "(?m)^\\s*secret:\\s*[\"']?([0-9a-f]{64})[\"']?\\s*$",
        ).find(config)?.groupValues?.get(1)
        assertEquals(
            "live smoke should compile the requested non-empty Clash API secret",
            controllerSecret,
            compiledSecret,
        )
        // The imported private YAML legitimately owns its proxy/rule-provider URLs. A generic
        // raw.githubusercontent.com ban cannot distinguish imported content from Host injection.
    }

    private fun assertRunningAppliedArtifactBound(
        profileID: String,
        sourceStateVersion: AndroidCoreStateVersion,
        running: TunnelStatusResponse,
        expectedBusinessConfig: BusinessConfigBinding,
        expectedSmartRouting: Boolean = true,
    ) {
        val authority = checkNotNull(
            AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull(),
        ).repository.snapshotAuthority()
        val session = checkNotNull(authority.tunnelSession) {
            "running Authority omitted its exact Android tunnel session"
        }
        assertEquals(AndroidTunnelSessionPhase.Active, session.phase)
        assertEquals(profileID, session.profileID)
        assertEquals(expectedSmartRouting, session.smartRouting)
        assertEquals(sourceStateVersion, session.configCoreStateVersion)

        val runningCursor = requireSessionCursor(running, "running applied artifact")
        assertEquals(runningCursor.ref.opaqueId, session.ref.token)
        assertEquals(runningCursor.ref.generation, session.ref.generation)
        assertEquals(runningCursor.revision, session.revision)

        val actualConfig = checkNotNull(session.config) {
            "running Authority omitted the exact applied Mihomo config bytes"
        }
        val actualConfigHash = actualConfig.toByteArray(Charsets.UTF_8).sha256Hex()
        assertEquals(
            "running Authority config hash does not bind its exact config bytes",
            actualConfigHash,
            session.configHash,
        )
        Mihomo.validateConfig(actualConfig)
        val actualBusinessConfig = bindBusinessConfig(
            label = "production Start applied config",
            config = actualConfig,
        )
        assertEquals(
            "production Start config size changed outside the two Host-owned dynamic fields",
            expectedBusinessConfig.normalizedSizeBytes,
            actualBusinessConfig.normalizedSizeBytes,
        )
        assertEquals(
            "production Start config is not the exact private-YAML OP109 business projection",
            expectedBusinessConfig.normalizedSHA256,
            actualBusinessConfig.normalizedSHA256,
        )

        val appliedOwner = checkNotNull(authority.host.artifactLifecycle.applied) {
            "running Authority omitted its exact applied artifact owner"
        }
        assertEquals(session.ref, appliedOwner.sessionCursor.ref)
        assertEquals(session.revision, appliedOwner.sessionCursor.revision)
        assertEquals(actualConfigHash, appliedOwner.artifact.sha256)
        assertEquals(actualConfig.toByteArray(Charsets.UTF_8).size.toLong(), appliedOwner.artifact.sizeBytes)
        assertEquals(sourceStateVersion, appliedOwner.artifact.sourceStateVersion)
        assertEquals(expectedSmartRouting, appliedOwner.artifact.smartRouting)

        val apply = running.lifecycle.artifactApply
        assertEquals(
            TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED,
            apply.state,
        )
        assertTrue("running OP214 omitted desired artifact: $running", apply.hasDesiredArtifact())
        assertTrue("running OP214 omitted applied artifact: $running", apply.hasAppliedArtifact())
        assertEquals(
            "running OP214 desired/applied artifact identities diverged",
            apply.desiredArtifact,
            apply.appliedArtifact,
        )
        assertTrue(
            "running OP214 omitted applied Core StateVersion",
            apply.hasAppliedCoreStateVersion(),
        )
        assertEquals(sourceStateVersion.toProto(), apply.appliedCoreStateVersion)
        assertEquals(actualConfigHash, apply.appliedArtifact.configSha256)
        assertEquals(sourceStateVersion.toProto(), apply.appliedArtifact.sourceStateVersion)
        assertTrue(
            "running OP214 applied artifact omitted smart_routing provenance",
            apply.appliedArtifact.hasSmartRouting(),
        )
        assertEquals(expectedSmartRouting, apply.appliedArtifact.smartRouting)
    }

    /**
     * Binds production Start to OP109 without pretending the Host-owned controller endpoint and
     * secret are immutable profile content. Exactly one root scalar of each kind is required.
     * Every other byte remains in the normalized digest, so a default, stale, or unrelated config
     * fails closed even when its own config hash and artifact metadata are internally consistent.
     */
    private fun bindBusinessConfig(
        label: String,
        config: String,
    ): BusinessConfigBinding {
        val normalizedNewlines = config.replace("\r\n", "\n")
        val controllerMatches = ROOT_CONTROLLER_LINE.findAll(normalizedNewlines).toList()
        val secretMatches = ROOT_SECRET_LINE.findAll(normalizedNewlines).toList()
        assertEquals("$label must contain exactly one root external-controller", 1, controllerMatches.size)
        assertEquals("$label must contain exactly one root secret", 1, secretMatches.size)

        val controller = unquoteRootScalar(controllerMatches.single().groupValues[1])
        val controllerMatch = LOOPBACK_CONTROLLER.matchEntire(controller)
        assertTrue(
            "$label external-controller must be a concrete IPv4 loopback endpoint",
            controllerMatch != null,
        )
        val controllerPort = controllerMatch?.groupValues?.get(1)?.toIntOrNull()
        assertTrue(
            "$label external-controller port must be usable",
            controllerPort != null && controllerPort in 1..65_535,
        )
        val secret = unquoteRootScalar(secretMatches.single().groupValues[1])
        assertTrue(
            "$label secret must be a non-empty canonical Host secret",
            HOST_SECRET.matches(secret),
        )

        val normalized = ROOT_SECRET_LINE.replace(
            ROOT_CONTROLLER_LINE.replace(
                normalizedNewlines,
                "external-controller: <netpilot-host-dynamic-controller>",
            ),
            "secret: <netpilot-host-dynamic-secret>",
        )
        val bytes = normalized.toByteArray(Charsets.UTF_8)
        return BusinessConfigBinding(
            normalizedSHA256 = bytes.sha256Hex(),
            normalizedSizeBytes = bytes.size,
        )
    }

    private fun unquoteRootScalar(value: String): String {
        val trimmed = value.trim()
        return when {
            trimmed.length >= 2 &&
                trimmed.first() == '"' &&
                trimmed.last() == '"' -> trimmed.substring(1, trimmed.lastIndex)
            trimmed.length >= 2 &&
                trimmed.first() == '\'' &&
                trimmed.last() == '\'' -> trimmed.substring(1, trimmed.lastIndex)
            else -> trimmed
        }
    }

    private fun runDataPlaneCycle(
        instrumentation: android.app.Instrumentation,
        cycle: Int,
        profileID: String,
        runtime: TypedRuntimeTestClient,
        running: TunnelStatusResponse,
        rawIPv4ProbeHost: String,
        expectedRouteFailureBaseline: AndroidExactSocketRouteTelemetrySnapshot =
            AndroidExactSocketRouteTelemetrySnapshot.EMPTY,
    ) {
        val readyBefore = assertAndroidVpnDataPlaneReady(
            cycle = cycle,
            expectedRouteFailureBaseline = expectedRouteFailureBaseline,
        )
        reportDataPlaneStage(instrumentation, "cycle_${cycle}_resources_ready")
        requireObservedProbe(
            cycle = cycle,
            profileID = profileID,
            runtime = runtime,
            running = running,
            probe = externalTCPProbe(
                label = "raw IPv4 TCP",
                host = rawIPv4ProbeHost,
                port = 443,
            ),
        )
        requireObservedProbe(
            cycle = cycle,
            profileID = profileID,
            runtime = runtime,
            running = running,
            probe = externalTCPProbe(
                label = "hostname DNS plus TCP",
                host = "www.baidu.com",
                port = 443,
            ),
        )
        requireObservedProbe(
            cycle = cycle,
            profileID = profileID,
            runtime = runtime,
            running = running,
            probe = externalHTTPProbe(),
        )
        requireObservedInProcessHTTPSProbe(
            cycle = cycle,
            profileID = profileID,
            runtime = runtime,
            running = running,
        )
        val route = checkNotNull(AndroidVpnProcessController.physicalUnderlaySnapshot()) {
            "cycle $cycle lost exact physical underlay evidence after probes"
        }
        assertTrue(
            "cycle $cycle physical underlay stopped during probes: ${dataPlaneSummary()}",
            route.running && route.ready && !route.cleanupPending,
        )
        assertEquals(
            "cycle $cycle changed physical epoch during probes: ${dataPlaneSummary()}",
            readyBefore.route.physicalEpoch,
            route.physicalEpoch,
        )
        assertExactSocketRouteHealthy(
            cycle = cycle,
            stage = "external probes",
            telemetry = route.socketRouteTelemetry,
            expectedFailureBaseline = expectedRouteFailureBaseline,
        )
        assertTrue(
            "cycle $cycle external probes did not complete a new exact-route socket: " +
                dataPlaneSummary(),
            route.socketRouteTelemetry.totalAttemptCount >
                readyBefore.route.socketRouteTelemetry.totalAttemptCount &&
                route.socketRouteTelemetry.successCount >
                readyBefore.route.socketRouteTelemetry.successCount,
        )
        val protection = AndroidMihomoPlatformBridge.telemetrySnapshot()
        assertTrue(
            "cycle $cycle external probes did not exercise a new protected Mihomo socket: " +
                dataPlaneSummary(),
            protection.attemptCount > readyBefore.protection.attemptCount,
        )
        assertEquals(
            "cycle $cycle external probes produced a socket-protection failure: " +
                dataPlaneSummary(),
            readyBefore.protection.failureCount,
            protection.failureCount,
        )
        assertEquals(
            "cycle $cycle external probes attempted Mihomo protection without a VpnService owner: " +
                dataPlaneSummary(),
            readyBefore.protection.withoutOwnerCount,
            protection.withoutOwnerCount,
        )
        reportDataPlaneStage(instrumentation, "cycle_${cycle}_protect_exercised")
        println("NETPILOT_LIVE_YAML_CYCLE_$cycle=passed")
    }

    private fun assertAndroidVpnDataPlaneReady(
        cycle: Int,
        expectedRouteFailureBaseline: AndroidExactSocketRouteTelemetrySnapshot =
            AndroidExactSocketRouteTelemetrySnapshot.EMPTY,
    ): AndroidVpnDataPlaneReadySnapshot {
        val bundle = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle()) {
            "cycle $cycle has no exact VpnService data-plane bundle"
        }
        val resources = checkNotNull(bundle.resources) {
            "cycle $cycle has no exact VpnService resource vector"
        }
        assertTrue("cycle $cycle Android TUN is not open: ${dataPlaneSummary()}", resources.tunOpen)
        assertTrue(
            "cycle $cycle Mihomo system-stack owner UID is excluded from the VPN: " +
                dataPlaneSummary(),
            !resources.selfExcludedFromVpn,
        )
        assertTrue(
            "cycle $cycle default-network monitor is not running: ${dataPlaneSummary()}",
            resources.networkMonitorRunning,
        )
        assertTrue(
            "cycle $cycle Android underlay/DNS handoff is not ready: ${dataPlaneSummary()}",
            resources.networkReady,
        )
        val route = checkNotNull(bundle.physicalUnderlay) {
            "cycle $cycle has no atomically bound physical underlay evidence"
        }
        assertEquals(
            "cycle $cycle route belongs to another VpnService generation",
            bundle.serviceGeneration,
            route.physicalEpoch?.serviceGeneration,
        )
        assertTrue(
            "cycle $cycle established VPN underlay was not applied: ${dataPlaneSummary()}",
            route.ready,
        )
        assertTrue(
            "cycle $cycle system DNS was not published to Mihomo: ${dataPlaneSummary()}",
            route.ready && route.dnsServers.isNotEmpty(),
        )
        assertTrue(
            "cycle $cycle published an empty system DNS set: ${dataPlaneSummary()}",
            route.dnsServers.isNotEmpty(),
        )
        assertExactSocketRouteHealthy(
            cycle = cycle,
            stage = "resources ready",
            telemetry = route.socketRouteTelemetry,
            expectedFailureBaseline = expectedRouteFailureBaseline,
        )
        val protection = AndroidMihomoPlatformBridge.telemetrySnapshot()
        assertTrue(
            "cycle $cycle Mihomo socket protector is detached: ${dataPlaneSummary()}",
            protection.attached,
        )
        return AndroidVpnDataPlaneReadySnapshot(
            serviceGeneration = bundle.serviceGeneration,
            route = route,
            protection = protection,
        )
    }

    private fun assertExactSocketRouteHealthy(
        cycle: Int,
        stage: String,
        telemetry: AndroidExactSocketRouteTelemetrySnapshot,
        expectedFailureBaseline: AndroidExactSocketRouteTelemetrySnapshot =
            AndroidExactSocketRouteTelemetrySnapshot.EMPTY,
    ) {
        assertEquals(
            "cycle $cycle $stage rejected VpnService.protect: ${dataPlaneSummary()}",
            expectedFailureBaseline.protectRejectedCount,
            telemetry.protectRejectedCount,
        )
        assertEquals(
            "cycle $cycle $stage failed socket duplication or underlay binding: " +
                dataPlaneSummary(),
            expectedFailureBaseline.bindOrDuplicateFailureCount,
            telemetry.bindOrDuplicateFailureCount,
        )
        assertEquals(
            "cycle $cycle $stage used a stale physical-route lease: ${dataPlaneSummary()}",
            expectedFailureBaseline.staleLeaseRejectedCount,
            telemetry.staleLeaseRejectedCount,
        )
        assertEquals(
            "cycle $cycle $stage received an invalid Mihomo socket fd: ${dataPlaneSummary()}",
            expectedFailureBaseline.invalidFdCount,
            telemetry.invalidFdCount,
        )
    }

    private fun assertCleanMihomoRetirement(
        label: String,
        cycle: Int,
        runID: String,
        context: Context,
        baseline: AndroidMihomoRetirementBaseline,
    ): AndroidMihomoSocketProtectionSnapshot {
        val settled = waitForExactPhysicalRetirement(
            label = label,
            context = context,
            baseline = baseline,
        )
        assertMihomoBridgeFailureCountersUnchanged(label, baseline.protection)
        assertPhysicalDataPlaneStopped()

        logRetirementEvidenceMarker(
            runID = runID,
            cycle = cycle,
            phase = RETIREMENT_PHASE_QUIET_BEGIN,
            serviceGeneration = baseline.serviceGeneration,
        )
        val quiet = assertPhysicalRetirementRemainsQuiet(
            label = label,
            cycle = cycle,
            runID = runID,
            context = context,
            baseline = baseline,
            settled = settled,
        )
        assertPhysicalDataPlaneStopped()
        logRetirementEvidenceMarker(
            runID = runID,
            cycle = cycle,
            phase = RETIREMENT_PHASE_END,
            serviceGeneration = baseline.serviceGeneration,
        )
        return quiet.protection
    }

    private fun logRetirementEvidenceMarker(
        runID: String,
        cycle: Int,
        phase: String,
        serviceGeneration: Long,
    ) {
        check(RETIREMENT_RUN_ID_PATTERN.matches(runID)) {
            "retirement evidence run ID lost its safe log-token shape"
        }
        check(cycle == 1 || cycle == 2) { "retirement evidence cycle is invalid" }
        check(
            phase == RETIREMENT_PHASE_BEGIN ||
                phase == RETIREMENT_PHASE_QUIET_BEGIN ||
                phase == RETIREMENT_PHASE_END,
        ) {
            "retirement evidence phase is invalid"
        }
        check(serviceGeneration > 0L) {
            "retirement evidence Service generation must be positive"
        }
        val elapsedMs = SystemClock.elapsedRealtime()
        check(elapsedMs > 0L) { "retirement evidence elapsed time must be positive" }
        val processID = Process.myPid()
        Log.i(
            RETIREMENT_LOG_TAG,
            "$RETIREMENT_LOG_MARKER run_id=$runID cycle=$cycle phase=$phase " +
                "service_generation=$serviceGeneration elapsed_ms=$elapsedMs pid=$processID",
        )
    }

    private fun assertPhysicalRetirementRemainsQuiet(
        label: String,
        cycle: Int,
        runID: String,
        context: Context,
        baseline: AndroidMihomoRetirementBaseline,
        settled: AndroidPhysicalRetirementObservation,
    ): AndroidPhysicalRetirementObservation {
        val startedElapsedMs = SystemClock.elapsedRealtime()
        val deadline = startedElapsedMs + PHYSICAL_RETIREMENT_QUIET_WINDOW_MS
        var last = settled
        var sampleCount = 0
        var previousSampleCompletedElapsedMs = startedElapsedMs
        var lastSampleCompletedElapsedMs = startedElapsedMs
        var maximumSampleGapMs = 0L
        while (
            lastSampleCompletedElapsedMs - startedElapsedMs <
            PHYSICAL_RETIREMENT_QUIET_WINDOW_MS
        ) {
            val remainingMs = deadline - SystemClock.elapsedRealtime()
            if (remainingMs > 0L) {
                SystemClock.sleep(minOf(VPN_TRANSITION_POLL_MS, remainingMs))
            }
            val sample = observePhysicalRetirement(
                context = context,
                baseline = baseline,
            )
            val sampleCompletedElapsedMs = SystemClock.elapsedRealtime()
            val sampleElapsedMs = sampleCompletedElapsedMs - startedElapsedMs
            val sampleGapMs =
                sampleCompletedElapsedMs - previousSampleCompletedElapsedMs
            maximumSampleGapMs = maxOf(maximumSampleGapMs, sampleGapMs)
            sampleCount += 1
            val sampleLabel = "$label quiet window sample $sampleCount"
            Log.i(
                RETIREMENT_LOG_TAG,
                "$RETIREMENT_QUIET_SAMPLE_LOG_MARKER run_id=$runID cycle=$cycle " +
                    "service_generation=${baseline.serviceGeneration} sample=$sampleCount " +
                    "elapsed_ms=$sampleElapsedMs sample_gap_ms=$sampleGapMs " +
                    "max_gap_ms=$maximumSampleGapMs pid=${Process.myPid()}",
            )
            assertTrue(
                "$sampleLabel exceeded the maximum sampling gap: " +
                    "sampleGapMs=$sampleGapMs maximumSampleGapMs=$maximumSampleGapMs",
                sampleGapMs <= PHYSICAL_RETIREMENT_MAX_SAMPLE_GAP_MS,
            )
            assertPhysicalRetirementComplete(
                label = sampleLabel,
                baseline = baseline,
                observation = sample,
            )
            assertMihomoBridgeCountersUnchanged(
                label = sampleLabel,
                before = settled.protection,
                after = sample.protection,
            )
            assertCleanupOwnerCountersUnchanged(
                label = sampleLabel,
                before = settled.cleanupOwner,
                after = sample.cleanupOwner,
            )
            last = sample
            previousSampleCompletedElapsedMs = sampleCompletedElapsedMs
            lastSampleCompletedElapsedMs = sampleCompletedElapsedMs
        }
        val actualQuietWindowMs =
            lastSampleCompletedElapsedMs - startedElapsedMs
        assertTrue(
            "$label quiet window ended too early: actualQuietWindowMs=$actualQuietWindowMs",
            actualQuietWindowMs >= PHYSICAL_RETIREMENT_QUIET_WINDOW_MS,
        )
        assertTrue(
            "$label quiet window captured too few samples: " +
                "sampleCount=$sampleCount actualQuietWindowMs=$actualQuietWindowMs",
            sampleCount >= PHYSICAL_RETIREMENT_MINIMUM_QUIET_SAMPLES,
        )
        assertTrue(
            "$label quiet window exceeded its maximum sample gap: " +
                "maximumSampleGapMs=$maximumSampleGapMs",
            maximumSampleGapMs <= PHYSICAL_RETIREMENT_MAX_SAMPLE_GAP_MS,
        )
        return last
    }

    private fun captureMihomoRetirementBaseline(
        context: Context,
        label: String,
    ): AndroidMihomoRetirementBaseline {
        val bundle = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle()) {
            "$label cannot bind the retiring VpnService generation"
        }
        val resources = checkNotNull(bundle.resources) {
            "$label retiring VpnService omitted its resource vector"
        }
        val route = checkNotNull(bundle.physicalUnderlay) {
            "$label retiring VpnService omitted its physical-route vector"
        }
        assertTrue(
            "$label baseline is not a complete active physical data plane: ${dataPlaneSummary()}",
            resources.tunOpen &&
                resources.commandServerActive &&
                resources.runtimeMonitorActive &&
                resources.networkMonitorRunning &&
                resources.networkReady &&
                route.running &&
                route.ready &&
                !route.cleanupPending,
        )
        assertEquals(
            "$label physical route belongs to another Service generation",
            bundle.serviceGeneration,
            route.physicalEpoch?.serviceGeneration,
        )

        val expectedTunAddresses = expectedNetpilotTunAddresses()
        val systemNetworks = observeAndroidVpnNetworks(context)
        assertTrue(
            "$label could not completely inspect Android VPN LinkProperties",
            systemNetworks.vpnLinkPropertiesComplete,
        )
        val matchingVpnNetworks = systemNetworks.vpnNetworks.filter { network ->
            network.linkAddresses.containsAll(expectedTunAddresses)
        }
        assertEquals(
            "$label did not expose exactly one Android VPN Network with NetPilot TUN addresses: " +
                systemNetworks.summary(),
            1,
            matchingVpnNetworks.size,
        )
        val protection = AndroidMihomoPlatformBridge.telemetrySnapshot()
        assertTrue(
            "$label captured a running runtime without an attached Mihomo platform bridge: " +
                dataPlaneSummary(),
            protection.attached,
        )
        val cleanupOwner = AndroidVpnProcessController.durableRetirementProcessEvidence(
            bundle.serviceGeneration,
        )
        assertEquals(
            "$label already had a durable retirement terminal before Stop",
            null,
            cleanupOwner.terminal,
        )
        assertEquals(
            "$label already had a pending durable retirement task before Stop",
            null,
            cleanupOwner.pendingTask,
        )
        return AndroidMihomoRetirementBaseline(
            serviceGeneration = bundle.serviceGeneration,
            vpnNetwork = matchingVpnNetworks.single(),
            protection = protection,
            cleanupOwner = cleanupOwner,
        )
    }

    private fun waitForExactPhysicalRetirement(
        label: String,
        context: Context,
        baseline: AndroidMihomoRetirementBaseline,
    ): AndroidPhysicalRetirementObservation {
        val deadline =
            SystemClock.elapsedRealtime() + PHYSICAL_RETIREMENT_CONDITION_TIMEOUT_MS
        var last = observePhysicalRetirement(context, baseline)
        while (SystemClock.elapsedRealtime() < deadline) {
            val terminal = last.cleanupOwner.terminal
            if (
                terminal != null &&
                terminal.kind != AndroidVpnServiceCleanupTerminalKind.Succeeded
            ) {
                throw AssertionError(
                    "$label durable cleanup failed as ${terminal.kind}: ${last.summary()}",
                )
            }
            if (last.isCompleteFor(baseline)) {
                assertPhysicalRetirementComplete(label, baseline, last)
                return last
            }
            SystemClock.sleep(VPN_TRANSITION_POLL_MS)
            last = observePhysicalRetirement(context, baseline)
        }
        throw AssertionError(
            "$label did not prove exact physical retirement within " +
                "$PHYSICAL_RETIREMENT_CONDITION_TIMEOUT_MS ms: ${last.summary()}",
        )
    }

    private fun observePhysicalRetirement(
        context: Context,
        baseline: AndroidMihomoRetirementBaseline,
    ): AndroidPhysicalRetirementObservation {
        val dataPlane = runCatching {
            AndroidVpnProcessController.dataPlaneEvidenceBundle()
        }
        return AndroidPhysicalRetirementObservation(
            cleanupOwner = AndroidVpnProcessController.durableRetirementProcessEvidence(
                baseline.serviceGeneration,
            ),
            dataPlane = dataPlane.getOrNull(),
            dataPlaneObservationFailure = dataPlane.exceptionOrNull()?.let { failure ->
                failure.javaClass.simpleName + ": " +
                    (failure.message ?: "data-plane observation failed")
            },
            systemNetworks = observeAndroidVpnNetworks(context),
            retiredTunInterface = observeRetiredTunInterface(
                baseline.vpnNetwork.interfaceName,
            ),
            protection = AndroidMihomoPlatformBridge.telemetrySnapshot(),
        )
    }

    private fun assertPhysicalRetirementComplete(
        label: String,
        baseline: AndroidMihomoRetirementBaseline,
        observation: AndroidPhysicalRetirementObservation,
    ) {
        assertTrue(
            "$label exact physical retirement is incomplete: ${observation.summary()}",
            observation.isCompleteFor(baseline),
        )
        val terminal = checkNotNull(observation.cleanupOwner.terminal) {
            "$label omitted the exact durable retirement terminal"
        }
        val key = terminal.key as? AndroidVpnServiceCleanupKey.DurableRetirement
            ?: throw AssertionError("$label terminal is not a durable retirement")
        assertEquals(
            "$label terminal belongs to another Service owner generation",
            baseline.serviceGeneration,
            key.serviceOwnerGeneration,
        )
        assertEquals(
            "$label native terminal identity belongs to another Service generation",
            baseline.serviceGeneration,
            key.nativeServiceIdentity.serviceGeneration,
        )
        assertEquals(
            "$label durable retirement did not succeed",
            AndroidVpnServiceCleanupTerminalKind.Succeeded,
            terminal.kind,
        )
        assertTrue(
            "$label successful retirement unexpectedly requires process replacement",
            !terminal.requiresProcessRestart,
        )
        assertEquals(
            "$label retained the exact durable retirement task after its terminal",
            null,
            observation.cleanupOwner.pendingTask,
        )
        assertCleanupOwnerCountersUnchanged(
            label = label,
            before = baseline.cleanupOwner,
            after = observation.cleanupOwner,
        )
        assertEquals(
            "$label changed bridge generation while retiring",
            baseline.protection.generation,
            observation.protection.generation,
        )
        assertMihomoBridgeFailureCountersUnchanged(label, baseline.protection)
    }

    private fun assertCleanupOwnerCountersUnchanged(
        label: String,
        before: AndroidVpnDurableRetirementProcessEvidence,
        after: AndroidVpnDurableRetirementProcessEvidence,
    ) {
        assertEquals(
            "$label rotated the cleanup process owner",
            before.cleanupOwnerGeneration,
            after.cleanupOwnerGeneration,
        )
        assertEquals(
            "$label produced a late cleanup completion",
            before.lateCompletionCount,
            after.lateCompletionCount,
        )
        assertEquals(
            "$label failed cleanup deadline cancellation",
            before.deadlineCancellationFailureCount,
            after.deadlineCancellationFailureCount,
        )
        assertEquals(
            "$label exceeded a cleanup total deadline",
            before.totalTimeoutCount,
            after.totalTimeoutCount,
        )
    }

    private fun assertMihomoBridgeCountersUnchanged(
        label: String,
        before: AndroidMihomoSocketProtectionSnapshot,
        after: AndroidMihomoSocketProtectionSnapshot,
    ) {
        assertEquals("$label changed bridge generation", before.generation, after.generation)
        assertEquals("$label admitted a late bridge callback", before.attemptCount, after.attemptCount)
        assertEquals("$label completed a late protected socket", before.successCount, after.successCount)
        assertEquals("$label completed a late failed socket", before.failureCount, after.failureCount)
        assertEquals(
            "$label let a late socket reach the detached bridge",
            before.withoutOwnerCount,
            after.withoutOwnerCount,
        )
    }

    private fun observeAndroidVpnNetworks(
        context: Context,
    ): AndroidSystemVpnNetworkObservation {
        check(Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
            "physical VPN retirement proof requires Android API 23 or newer"
        }
        val connectivity = checkNotNull(
            context.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager,
        ) {
            "physical VPN retirement proof cannot access ConnectivityManager"
        }
        val networks = connectivity.allNetworks.toList()
        var complete = true
        val vpnNetworks = buildList {
            networks.forEach { network ->
                val capabilities = connectivity.getNetworkCapabilities(network)
                if (capabilities == null) {
                    complete = false
                    return@forEach
                }
                if (!capabilities.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) {
                    return@forEach
                }
                val linkProperties = connectivity.getLinkProperties(network)
                if (linkProperties == null) {
                    complete = false
                    return@forEach
                }
                val interfaceName = linkProperties.interfaceName
                if (interfaceName.isNullOrBlank()) {
                    complete = false
                    return@forEach
                }
                add(
                    AndroidSystemVpnNetwork(
                        networkHandle = network.networkHandle,
                        interfaceName = interfaceName,
                        linkAddresses = linkProperties.linkAddresses
                            .mapTo(linkedSetOf()) { address -> address.toString() },
                        ipAddresses = linkProperties.linkAddresses
                            .mapTo(linkedSetOf()) { address ->
                                canonicalInterfaceAddress(address.address.hostAddress)
                            },
                    ),
                )
            }
        }
        return AndroidSystemVpnNetworkObservation(
            allNetworkHandles = networks.mapTo(linkedSetOf()) { network ->
                network.networkHandle
            },
            vpnNetworks = vpnNetworks,
            vpnLinkPropertiesComplete = complete,
        )
    }

    private fun observeRetiredTunInterface(
        interfaceName: String,
    ): AndroidRetiredTunInterfaceObservation {
        val networkInterface = try {
            NetworkInterface.getByName(interfaceName)
        } catch (failure: Throwable) {
            return AndroidRetiredTunInterfaceObservation(
                interfacePresent = true,
                ipAddresses = emptySet(),
                queryFailure = failure.javaClass.simpleName + ": " +
                    (failure.message ?: "interface observation failed"),
            )
        }
        return AndroidRetiredTunInterfaceObservation(
            interfacePresent = networkInterface != null,
            ipAddresses = networkInterface?.inetAddresses
                ?.toList()
                ?.mapTo(linkedSetOf()) { address ->
                    canonicalInterfaceAddress(address.hostAddress)
                }
                .orEmpty(),
            queryFailure = null,
        )
    }

    private fun canonicalInterfaceAddress(address: String?): String =
        checkNotNull(address) {
            "physical VPN retirement proof observed an address without a canonical host value"
        }.substringBefore('%').lowercase()

    private fun expectedNetpilotTunAddresses(): Set<String> =
        AndroidTunnelArtifactHostExecutionCapabilityProvider.capability.tun.addressesList
            .mapTo(linkedSetOf()) { address ->
                val parts = address.trim().split('/')
                check(parts.size == 2) { "physical VPN proof requires an address and prefix" }
                val host = InetAddress.getByName(parts[0]).hostAddress
                "${canonicalInterfaceAddress(host)}/${parts[1]}"
            }
            .also { addresses ->
                check(addresses.isNotEmpty() && addresses.none(String::isEmpty)) {
                    "physical VPN retirement proof has no canonical TUN addresses"
                }
            }

    private fun AndroidPhysicalRetirementObservation.isCompleteFor(
        baseline: AndroidMihomoRetirementBaseline,
    ): Boolean {
        val cleanupTerminal = cleanupOwner.terminal
        val durableKey =
            cleanupTerminal?.key as? AndroidVpnServiceCleanupKey.DurableRetirement
        val exactTerminal =
            cleanupTerminal != null &&
                cleanupTerminal.kind == AndroidVpnServiceCleanupTerminalKind.Succeeded &&
                cleanupTerminal.requiresProcessRestart.not() &&
                durableKey != null &&
                durableKey.serviceOwnerGeneration == baseline.serviceGeneration &&
                durableKey.nativeServiceIdentity.serviceGeneration == baseline.serviceGeneration
        val exactDataPlaneReleased = dataPlane == null ||
            (
                dataPlane.serviceGeneration == baseline.serviceGeneration &&
                    dataPlane.resources?.isCompletelyReleased() == true &&
                    dataPlane.physicalUnderlay?.isCompletelyReleased() == true
            )
        val oldTunAddressesGone = systemNetworks.vpnNetworks.none { current ->
            current.linkAddresses.any(baseline.vpnNetwork.linkAddresses::contains)
        }
        val oldTunInterfaceReleased =
            retiredTunInterface.queryFailure == null &&
                (
                    !retiredTunInterface.interfacePresent ||
                        retiredTunInterface.ipAddresses.none(
                            baseline.vpnNetwork.ipAddresses::contains,
                        )
                )
        return exactTerminal &&
            cleanupOwner.pendingTask == null &&
            cleanupOwner.cleanupOwnerGeneration ==
                baseline.cleanupOwner.cleanupOwnerGeneration &&
            cleanupOwner.lateCompletionCount ==
                baseline.cleanupOwner.lateCompletionCount &&
            cleanupOwner.deadlineCancellationFailureCount ==
                baseline.cleanupOwner.deadlineCancellationFailureCount &&
            cleanupOwner.totalTimeoutCount ==
                baseline.cleanupOwner.totalTimeoutCount &&
            dataPlaneObservationFailure == null &&
            exactDataPlaneReleased &&
            systemNetworks.vpnLinkPropertiesComplete &&
            baseline.vpnNetwork.networkHandle !in systemNetworks.allNetworkHandles &&
            oldTunAddressesGone &&
            oldTunInterfaceReleased &&
            !protection.attached &&
            protection.generation == baseline.protection.generation &&
            protection.failureCount == baseline.protection.failureCount &&
            protection.withoutOwnerCount == baseline.protection.withoutOwnerCount
    }

    private fun AndroidPlatformVpnServiceResourceEvidence.isCompletelyReleased(): Boolean =
        !tunOpen &&
            !commandServerActive &&
            !runtimeMonitorActive &&
            !networkMonitorRunning &&
            !networkReady &&
            !selfExcludedFromVpn &&
            declaredOwner == null &&
            commandOwner == null &&
            monitorOwner == null &&
            tunOwner == null &&
            tunGeneration == null &&
            pendingTunGeneration == null &&
            closingTunGeneration == null

    private fun AndroidVpnPhysicalUnderlayRuntimeSnapshot.isCompletelyReleased(): Boolean =
        !running &&
            !ready &&
            !cleanupPending &&
            physicalEpoch == null &&
            networkHandle == null &&
            dnsServers.isEmpty() &&
            socketRouteTelemetry.inFlightCount == 0L

    private fun assertMihomoBridgeFailureCountersUnchanged(
        label: String,
        before: AndroidMihomoSocketProtectionSnapshot,
    ): AndroidMihomoSocketProtectionSnapshot {
        val after = AndroidMihomoPlatformBridge.telemetrySnapshot()
        assertEquals(
            "$label produced or inherited a socket-route rejection: " +
                dataPlaneSummary(),
            before.failureCount,
            after.failureCount,
        )
        assertEquals(
            "$label let a retired Mihomo socket reach a detached platform bridge: " +
                dataPlaneSummary(),
            before.withoutOwnerCount,
            after.withoutOwnerCount,
        )
        return after
    }

    private fun assertExpectedMidStartNetworkRecovery(
        instrumentation: android.app.Instrumentation,
        before: AndroidMihomoSocketProtectionSnapshot,
    ): AndroidExactSocketRouteTelemetrySnapshot {
        val after = AndroidMihomoPlatformBridge.telemetrySnapshot()
        val resources = checkNotNull(AndroidVpnProcessController.nativeRuntimeResourceEvidence()) {
            "mid-Start network recovery omitted exact VpnService resource evidence"
        }
        val route = checkNotNull(AndroidVpnProcessController.physicalUnderlaySnapshot()) {
            "mid-Start network recovery omitted its physical-underlay snapshot"
        }
        val exact = route.socketRouteTelemetry
        val attemptDelta = after.attemptCount - before.attemptCount
        val successDelta = after.successCount - before.successCount
        val failureDelta = after.failureCount - before.failureCount

        assertTrue("mid-Start recovery lost the platform bridge: ${dataPlaneSummary()}", after.attached)
        assertTrue("mid-Start recovery did not restore a complete route: ${dataPlaneSummary()}", route.ready)
        assertTrue("mid-Start recovery did not restore network readiness: ${dataPlaneSummary()}", resources.networkReady)
        assertEquals(
            "mid-Start recovery let a socket reach a detached bridge",
            before.withoutOwnerCount,
            after.withoutOwnerCount,
        )
        assertTrue("mid-Start recovery produced no protected socket after replacement", successDelta > 0L)
        assertTrue(
            "mid-Start recovery did not exercise fail-closed stale-route rejection",
            failureDelta in 1L..MAX_EXPECTED_NETWORK_RECOVERY_REJECTIONS,
        )
        assertEquals(
            "every expected bridge rejection must be attributed to an exact stale route lease",
            failureDelta,
            exact.staleLeaseRejectedCount,
        )
        assertEquals(
            "mid-Start recovery attempt accounting is inconsistent",
            successDelta + failureDelta,
            attemptDelta,
        )
        assertEquals(0L, exact.protectRejectedCount)
        assertEquals(0L, exact.bindOrDuplicateFailureCount)
        assertEquals(0L, exact.invalidFdCount)
        assertEquals(0L, exact.inFlightCount)
        assertTrue(exact.successCount > 0L)

        instrumentation.sendStatus(
            DATA_PLANE_STAGE_STATUS_CODE,
            Bundle().apply {
                putString(
                    DATA_PLANE_STAGE_STATUS_KEY,
                    MID_START_NETWORK_RECOVERY_STAGE,
                )
                putString("netpilot_live_network_recovery_attempt_delta", attemptDelta.toString())
                putString("netpilot_live_network_recovery_success_delta", successDelta.toString())
                putString("netpilot_live_network_recovery_stale_rejections", failureDelta.toString())
                putString(
                    "netpilot_live_network_recovery_route_revision",
                    route.networkRevision.toString(),
                )
            },
        )
        return exact
    }

    private fun reportDataPlaneStage(
        instrumentation: android.app.Instrumentation,
        stage: String,
    ) {
        instrumentation.sendStatus(
            DATA_PLANE_STAGE_STATUS_CODE,
            Bundle().apply { putString(DATA_PLANE_STAGE_STATUS_KEY, stage) },
        )
    }

    private fun dataPlaneSummary(): String {
        val resources = runCatching {
            AndroidVpnProcessController.nativeRuntimeResourceEvidence()
        }.getOrNull()
        val route = AndroidVpnProcessController.physicalUnderlaySnapshot()
        val protection = AndroidMihomoPlatformBridge.telemetrySnapshot()
        return "tunOpen=${resources?.tunOpen} " +
            "owningAppRoutedInsideVpn=${resources?.takeIf { it.tunOpen }?.let { !it.selfExcludedFromVpn }} " +
            "networkMonitorRunning=${route?.running} networkReady=${resources?.networkReady} " +
            "underlayApplied=${route?.ready} " +
            "systemDnsPublished=${route?.let { it.ready && it.dnsServers.isNotEmpty() }} " +
            "systemDnsServers=${route?.dnsServers.orEmpty()} " +
            "protectorAttached=${protection.attached} " +
            "protectAttempts=${protection.attemptCount} " +
            "protectSuccesses=${protection.successCount} " +
            "protectFailures=${protection.failureCount} " +
            "protectWithoutOwner=${protection.withoutOwnerCount} " +
            "exactRouteAttempts=${route?.socketRouteTelemetry?.totalAttemptCount} " +
            "exactRouteSuccesses=${route?.socketRouteTelemetry?.successCount} " +
            "exactProtectRejected=${route?.socketRouteTelemetry?.protectRejectedCount} " +
            "exactBindFailures=${route?.socketRouteTelemetry?.bindOrDuplicateFailureCount} " +
            "exactStaleLease=${route?.socketRouteTelemetry?.staleLeaseRejectedCount} " +
            "exactInvalidFd=${route?.socketRouteTelemetry?.invalidFdCount} " +
            "exactInFlight=${route?.socketRouteTelemetry?.inFlightCount}"
    }

    private fun requireObservedProbe(
        cycle: Int,
        profileID: String,
        runtime: TypedRuntimeTestClient,
        running: TunnelStatusResponse,
        probe: ExternalProbe,
    ) {
        requireObservedTraffic(
            cycle = cycle,
            profileID = profileID,
            runtime = runtime,
            running = running,
            label = probe.label,
            expectedHost = probe.expectedHost,
            expectedPort = probe.expectedPort,
        ) {
            requireSuccessfulExternalProbe(cycle = cycle, probe = probe)
        }
    }

    private fun requireSuccessfulExternalProbe(
        cycle: Int,
        probe: ExternalProbe,
    ) {
        val result = executeExternalProbe(probe)
        assertTrue(
            "cycle $cycle ${probe.label} failed from the external Android shell UID " +
                "while the system-stack request remained VPN-routed: " +
                "${result.summary()} ${dataPlaneSummary()}",
            result.succeeded,
        )
    }

    private fun requireObservedInProcessHTTPSProbe(
        cycle: Int,
        profileID: String,
        runtime: TypedRuntimeTestClient,
        running: TunnelStatusResponse,
    ) {
        val label = "TLS HTTPS response"
        val endpoint = "https://www.google.com/generate_204"
        requireWithBoundedInProcessHTTPSEofRetry(
            cycle = cycle,
            label = label,
        ) { attempt, timeoutBudgetMs ->
            /*
             * Each transport attempt gets a fresh observation baseline. A failed TLS attempt can
             * therefore never supply the exact-session observation accepted for a later success.
             */
            requireObservedTraffic(
                cycle = cycle,
                profileID = profileID,
                runtime = runtime,
                running = running,
                label = "$label attempt $attempt",
                expectedHost = "www.google.com",
                expectedPort = 443,
            ) {
                requireSuccessfulInProcessHTTPSProbeAttempt(
                    cycle = cycle,
                    label = label,
                    endpoint = endpoint,
                    timeoutBudgetMs = timeoutBudgetMs,
                )
            }
        }
    }

    private fun requireSuccessfulInProcessHTTPSProbe(
        cycle: Int,
        label: String,
        endpoint: String = "https://www.google.com/generate_204",
    ) {
        requireWithBoundedInProcessHTTPSEofRetry(
            cycle = cycle,
            label = label,
        ) { _, timeoutBudgetMs ->
            requireSuccessfulInProcessHTTPSProbeAttempt(
                cycle = cycle,
                label = label,
                endpoint = endpoint,
                timeoutBudgetMs = timeoutBudgetMs,
            )
        }
    }

    private fun requireWithBoundedInProcessHTTPSEofRetry(
        cycle: Int,
        label: String,
        runAttempt: (attempt: Int, timeoutBudgetMs: Long) -> Unit,
    ) {
        val deadline = SystemClock.elapsedRealtime() + IN_PROCESS_HTTPS_TIMEOUT_MS
        var attempt = 1
        while (true) {
            val timeoutBudgetMs = deadline - SystemClock.elapsedRealtime()
            if (timeoutBudgetMs < IN_PROCESS_HTTPS_MIN_ATTEMPT_BUDGET_MS) {
                throw AssertionError(
                    "cycle $cycle $label exhausted its bounded HTTPS retry deadline " +
                        "before attempt $attempt",
                )
            }
            try {
                runAttempt(attempt, timeoutBudgetMs)
                println(
                    "NETPILOT_IN_PROCESS_HTTPS_ATTEMPTS " +
                        "cycle=$cycle label=${label.replace(' ', '_')} attempts=$attempt",
                )
                return
            } catch (failure: IOException) {
                val remainingMs = deadline - SystemClock.elapsedRealtime()
                if (
                    !hasEofCause(failure) ||
                    attempt >= IN_PROCESS_HTTPS_MAX_ATTEMPTS ||
                    remainingMs <
                    IN_PROCESS_HTTPS_RETRY_DELAY_MS +
                    IN_PROCESS_HTTPS_MIN_ATTEMPT_BUDGET_MS
                ) {
                    throw failure
                }
                println(
                    "NETPILOT_IN_PROCESS_HTTPS_RETRY " +
                        "cycle=$cycle label=${label.replace(' ', '_')} " +
                        "attempt=$attempt reason=eof_connection_closed",
                )
                SystemClock.sleep(IN_PROCESS_HTTPS_RETRY_DELAY_MS)
                attempt += 1
            }
        }
    }

    private fun requireSuccessfulInProcessHTTPSProbeAttempt(
        cycle: Int,
        label: String,
        endpoint: String,
        timeoutBudgetMs: Long,
    ) {
        val startedElapsedMs = SystemClock.elapsedRealtime()
        val connection = URL(endpoint).openConnection() as HttpURLConnection
        val connectTimeoutMs = minOf(
            IN_PROCESS_HTTPS_CONNECT_TIMEOUT_MS,
            (timeoutBudgetMs / 3L).coerceAtLeast(1L),
        )
        val readTimeoutMs = minOf(
            IN_PROCESS_HTTPS_READ_TIMEOUT_MS,
            (timeoutBudgetMs - connectTimeoutMs).coerceAtLeast(1L),
        )
        val status = try {
            connection.connectTimeout = connectTimeoutMs.toInt()
            connection.readTimeout = readTimeoutMs.toInt()
            connection.instanceFollowRedirects = false
            connection.useCaches = false
            connection.requestMethod = "GET"
            connection.setRequestProperty("Connection", "close")
            connection.responseCode
        } finally {
            connection.disconnect()
        }
        val durationMs = SystemClock.elapsedRealtime() - startedElapsedMs
        assertTrue(
            "cycle $cycle $label failed from NetPilot's VPN-routed system-stack owner UID: " +
                "status=$status durationMs=$durationMs ${dataPlaneSummary()}",
            status in 200..399 && durationMs <= IN_PROCESS_HTTPS_TIMEOUT_MS,
        )
    }

    private fun hasEofCause(failure: Throwable): Boolean {
        var current: Throwable? = failure
        val visited = mutableSetOf<Throwable>()
        while (current != null && visited.add(current)) {
            if (current is EOFException) {
                return true
            }
            current = current.cause
        }
        return false
    }

    private fun requireObservedTraffic(
        cycle: Int,
        profileID: String,
        runtime: TypedRuntimeTestClient,
        running: TunnelStatusResponse,
        label: String,
        expectedHost: String,
        expectedPort: Int,
        runProbe: () -> Unit,
    ) {
        val expectedSession = requireSessionCursor(
            running,
            "cycle $cycle $label exact runtime owner",
        )
        val artifactApply = running.lifecycle.artifactApply
        assertEquals(
            "cycle $cycle $label runtime owner has no applied artifact",
            TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED,
            artifactApply.state,
        )
        assertTrue(
            "cycle $cycle $label runtime owner omitted applied artifact identity",
            artifactApply.hasAppliedArtifact(),
        )
        val expectedArtifact = artifactApply.appliedArtifact
        val monitorBefore = AndroidVpnProcessController.runtimeSnapshot()
            .monitor
            ?.observationsReported
            ?: 0L
        val observationIDsBefore = runtime.runtimeConfig(profileID).observationsList
            .mapTo(mutableSetOf()) { it.id }

        val probeStartedUnixSeconds = (System.currentTimeMillis().coerceAtLeast(1_000L) / 1_000L)
        runProbe()

        val deadline = SystemClock.elapsedRealtime() + RUNTIME_OBSERVATION_TIMEOUT_MS
        var lastReported = monitorBefore
        var visibleObservationCount = observationIDsBefore.size
        var visibleObservations = emptyList<String>()
        while (SystemClock.elapsedRealtime() < deadline) {
            val monitor = AndroidVpnProcessController.runtimeSnapshot().monitor
            val config = runtime.runtimeConfig(profileID)
            lastReported = monitor?.observationsReported ?: 0L
            visibleObservationCount = config.observationsCount
            visibleObservations = config.observationsList.map { observation ->
                "${observation.id}:${observation.host}->${observation.destination}:" +
                    "${observation.createdUnixSeconds}/${observation.observedUnixSeconds}:" +
                    "exactOwner=${observation.hasProvenance() &&
                        observation.provenance.profileId == profileID &&
                        observation.provenance.tunnelSession == expectedSession &&
                        observation.provenance.tunnelArtifact == expectedArtifact}:" +
                    "producer=${observation.takeIf { it.hasProvenance() }
                        ?.provenance?.producer?.kind}"
            }
            val matchingNewObservation = config.observationsList.any { observation ->
                observation.id !in observationIDsBefore &&
                    observation.hasProvenance() &&
                    observation.provenance.profileId == profileID &&
                    observation.provenance.tunnelSession == expectedSession &&
                    observation.provenance.tunnelArtifact == expectedArtifact &&
                    observation.provenance.hasProducer() &&
                    observation.provenance.producer.opaqueId.isNotBlank() &&
                    observation.provenance.producer.generation > 0L &&
                    observation.provenance.producer.kind ==
                    RuntimeEvidenceProducerKind
                        .RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR &&
                    observationMatchesProbe(
                        observationHost = observation.host,
                        observationDestination = observation.destination,
                        observationCreatedUnixSeconds = observation.createdUnixSeconds,
                        observationObservedUnixSeconds = observation.observedUnixSeconds,
                        expectedHost = expectedHost,
                        expectedPort = expectedPort,
                        probeStartedUnixSeconds = probeStartedUnixSeconds,
                    )
            }
            if (lastReported > monitorBefore && matchingNewObservation) {
                return
            }
            SystemClock.sleep(VPN_TRANSITION_POLL_MS)
        }
        throw AssertionError(
            "cycle $cycle $label succeeded but produced no new matching live-connection " +
                "record with this exact session/artifact owner for " +
                "$expectedHost:$expectedPort at or after " +
                "$probeStartedUnixSeconds; observationsReportedBefore=$monitorBefore " +
                "observationsReportedAfter=$lastReported visibleObservationCount=$visibleObservationCount " +
                "visibleObservations=$visibleObservations",
        )
    }

    /**
     * Runs raw-IP, hostname and HTTP probes as Android's external shell UID. NetPilot's own
     * system-stack owner UID remains inside the VPN; only Mihomo's real outbound sockets bypass it
     * through VpnService.protect(). TLS/HTTPS is exercised separately from that owner UID.
     */
    private fun resolveReachableRawIPv4ProbeHost(): String {
        val candidates = runCatching {
            InetAddress.getAllByName(RAW_IPV4_DISCOVERY_HOST)
                .filterIsInstance<Inet4Address>()
                .mapNotNull { it.hostAddress }
                .distinct()
        }.getOrElse { failure ->
            throw AssertionError(
                "could not resolve a raw IPv4 probe candidate from " +
                    "$RAW_IPV4_DISCOVERY_HOST: ${failure.javaClass.simpleName}:" +
                    failure.message.orEmpty(),
            )
        }
        if (candidates.isEmpty()) {
            throw AssertionError(
                "$RAW_IPV4_DISCOVERY_HOST resolved no IPv4 candidate for the raw TCP probe",
            )
        }
        val attempts = candidates.map { candidate ->
            candidate to executeExternalProbe(
                externalTCPProbe(
                    label = "preflight raw IPv4 TCP",
                    host = candidate,
                    port = 443,
                ),
            )
        }
        return attempts.firstOrNull { (_, result) -> result.succeeded }?.first
            ?: throw AssertionError(
                "no $RAW_IPV4_DISCOVERY_HOST IPv4 candidate accepted a direct preflight TCP " +
                    "connection before VPN Start: " +
                    attempts.joinToString(separator = " | ") { (_, result) -> result.summary() },
            )
    }

    private fun executeExternalProbe(probe: ExternalProbe): ExternalProbeResult {
        val startedElapsedMs = SystemClock.elapsedRealtime()
        val output = runCatching {
            val command = externalUidCommand(probe)
            InstrumentationRegistry.getInstrumentation().uiAutomation
                .executeShellCommand(command)
                .let { descriptor ->
                    ParcelFileDescriptor.AutoCloseInputStream(descriptor)
                        .bufferedReader()
                        .use { it.readText() }
                }
        }.getOrElse { failure ->
            return ExternalProbeResult(
                probe = probe,
                output = "",
                failure = "${failure.javaClass.simpleName}:${failure.message.orEmpty()}",
                durationMs = SystemClock.elapsedRealtime() - startedElapsedMs,
                startMarker = null,
                externalUid = null,
                commandExitCode = null,
                endMarker = null,
            )
        }
        return ExternalProbeResult(
            probe = probe,
            output = output,
            failure = null,
            durationMs = SystemClock.elapsedRealtime() - startedElapsedMs,
            startMarker = markerValue(output, EXTERNAL_PROBE_START_MARKER),
            externalUid = markerValue(output, EXTERNAL_PROBE_UID_MARKER)?.toIntOrNull(),
            commandExitCode = markerExitCode(output, EXTERNAL_PROBE_COMMAND_RC_MARKER),
            endMarker = markerValue(output, EXTERNAL_PROBE_END_MARKER),
        )
    }

    private fun externalUidCommand(probe: ExternalProbe): String {
        val body = buildString {
            append("echo ")
            append(EXTERNAL_PROBE_START_MARKER)
            append('=')
            append(probe.id)
            append("; echo ")
            append(EXTERNAL_PROBE_UID_MARKER)
            append("=${'$'}(id -u); toybox timeout -s KILL ")
            append(probe.timeoutSeconds)
            append(" sh -c ")
            append(shellSingleQuote(probe.command))
            append("; rc=${'$'}?; echo ")
            append(EXTERNAL_PROBE_COMMAND_RC_MARKER)
            append("=${'$'}rc; echo ")
            append(EXTERNAL_PROBE_END_MARKER)
            append('=')
            append(probe.id)
        }
        return encodedUiAutomationShellCommand(body)
    }

    private fun shellSingleQuote(value: String): String =
        "'" + value.replace("'", "'\\''") + "'"

    private fun externalTCPProbe(
        label: String,
        host: String,
        port: Int,
    ): ExternalProbe {
        requireSafeHostAndPort(host, port)
        val marker = "NETPILOT_EXTERNAL_TCP_RC"
        val command = buildString {
            // Android 10's Toybox has no OpenBSD-style -z flag. Keep the successful connection
            // open for two seconds after stdin EOF: this strictly exceeds the production
            // one-second snapshot interval, so exact-session observation does not depend on poll
            // phase after a physical-network recovery.
            append("toybox nc -w 15 -q 2 ")
            append(host)
            append(' ')
            append(port)
            append(" </dev/null >/dev/null 2>&1; rc=${'$'}?; echo ")
            append(marker)
            append("=${'$'}rc")
        }
        return ExternalProbe(
            id = label.lowercase().replace(Regex("[^a-z0-9]+"), "_").trim('_'),
            label = label,
            expectedHost = host,
            expectedPort = port,
            command = command,
            timeoutSeconds = 30,
            success = { output -> markerExitCode(output, marker) == 0 },
        )
    }

    private fun externalHTTPProbe(): ExternalProbe {
        val host = "www.baidu.com"
        val marker = "NETPILOT_EXTERNAL_HTTP_RC"
        val command = """
            tmp=/data/local/tmp/netpilot-live-http-${'$'}${'$'};
            printf "GET / HTTP/1.1\r\nHost: www.baidu.com\r\nConnection: close\r\n\r\n" |
            toybox nc -w 20 www.baidu.com 80 >"${'$'}tmp" 2>&1;
            rc=${'$'}?;
            head -c 1024 "${'$'}tmp";
            rm -f "${'$'}tmp";
            echo;
            echo $marker=${'$'}rc
        """.trimIndent().replace('\n', ' ')
        return ExternalProbe(
            id = "http_response",
            label = "HTTP response",
            expectedHost = host,
            expectedPort = 80,
            command = command,
            timeoutSeconds = 40,
            success = { output ->
                markerExitCode(output, marker) == 0 &&
                    Regex("(?m)^HTTP/1\\.[01]\\s+[1-5][0-9]{2}\\b").containsMatchIn(output)
            },
        )
    }

    private fun markerExitCode(
        output: String,
        marker: String,
    ): Int? = markerValue(output, marker)?.toIntOrNull()

    private fun markerValue(
        output: String,
        marker: String,
    ): String? = Regex("(?m)^${Regex.escape(marker)}=([^\\r\\n]+)\\s*$")
        .find(output)
        ?.groupValues
        ?.get(1)
        ?.trim()

    private fun requireSafeHostAndPort(
        host: String,
        port: Int,
    ) {
        require(host.matches(Regex("[A-Za-z0-9.:-]+")) && port in 1..65_535) {
            "live probe host/port is not safe for an external shell command"
        }
    }

    private fun observationMatchesProbe(
        observationHost: String,
        observationDestination: String,
        observationCreatedUnixSeconds: Long,
        observationObservedUnixSeconds: Long,
        expectedHost: String,
        expectedPort: Int,
        probeStartedUnixSeconds: Long,
    ): Boolean {
        val expected = expectedHost.trim().trimEnd('.').lowercase()
        val host = observationHost.trim().trimEnd('.').lowercase()
        val destinationHost = destinationHost(observationDestination)
            ?.trim()
            ?.trimEnd('.')
            ?.lowercase()
        val expectedIsIPAddress = expected.matches(Regex("[0-9.]+")) || ':' in expected
        if (
            expectedIsIPAddress &&
            host != expected &&
            destinationHost != expected
        ) {
            return false
        }
        if (!expectedIsIPAddress && host != expected) return false
        if (destinationPort(observationDestination) != expectedPort) return false
        return observationCreatedUnixSeconds >= probeStartedUnixSeconds &&
            observationObservedUnixSeconds >= probeStartedUnixSeconds
    }

    private fun destinationHost(destination: String): String? {
        val normalized = destination.trim()
        if (normalized.startsWith('[')) {
            val bracket = normalized.lastIndexOf("]:")
            if (bracket <= 0) return null
            return normalized.substring(1, bracket)
        }
        val colon = normalized.lastIndexOf(':')
        if (colon <= 0 || colon == normalized.lastIndex) return null
        return normalized.substring(0, colon)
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

    private fun waitForStaticVpnRunning(
        client: ProductionControlV1ConnectedTestClient,
        profileID: String,
    ): TunnelStatusResponse {
        val deadline = SystemClock.elapsedRealtime() + VPN_TRANSITION_TIMEOUT_MS
        var lastStatus = client.tunnelStatus()
        while (SystemClock.elapsedRealtime() < deadline) {
            if (
                lastStatus.lifecycle.state ==
                TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING &&
                lastStatus.lifecycle.profileId == profileID &&
                lastStatus.runtime.hostRuntimeActive &&
                lastStatus.runtime.ingressActive &&
                lastStatus.runtime.controlEndpointActive
            ) {
                return lastStatus
            }
            SystemClock.sleep(VPN_TRANSITION_POLL_MS)
            lastStatus = client.tunnelStatus()
        }
        throw AssertionError("static VPN runtime not active: $lastStatus")
    }

    private fun stopDurableVpnIfNeeded(
        client: ProductionControlV1ConnectedTestClient,
    ): TunnelStatusResponse {
        var status = client.tunnelStatus()
        if (
            status.lifecycle.session.hasSession() &&
            status.lifecycle.state != TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED
        ) {
            client.stopTunnel()
        }
        val deadline = SystemClock.elapsedRealtime() + VPN_TRANSITION_TIMEOUT_MS
        while (SystemClock.elapsedRealtime() < deadline) {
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
                return status
            }
            SystemClock.sleep(VPN_TRANSITION_POLL_MS)
        }
        throw AssertionError("durable VPN service did not stop: $status")
    }

    private fun assertPhysicalDataPlaneStopped() {
        val resources = AndroidVpnProcessController.nativeRuntimeResourceEvidence()
        resources?.let {
            assertTrue(
                "stopped VPN retained physical resources: ${dataPlaneSummary()}",
                it.isCompletelyReleased(),
            )
        }
        AndroidVpnProcessController.physicalUnderlaySnapshot()?.let { route ->
            assertTrue(
                "stopped VPN retained its exact physical route: ${dataPlaneSummary()}",
                route.isCompletelyReleased(),
            )
        }
        // Null process evidence is not success by itself. Independently prove that Android no
        // longer publishes a VPN Network carrying any of NetPilot's exact TUN addresses.
        val systemNetworks = observeAndroidVpnNetworks(
            InstrumentationRegistry.getInstrumentation().targetContext,
        )
        val expectedTunAddresses = expectedNetpilotTunAddresses()
        assertTrue(
            "stopped VPN could not completely inspect Android VPN LinkProperties: " +
                systemNetworks.summary(),
            systemNetworks.vpnLinkPropertiesComplete,
        )
        assertTrue(
            "stopped VPN retained its TUN address in Android ConnectivityManager: " +
                systemNetworks.summary(),
            systemNetworks.vpnNetworks.none { network ->
                network.linkAddresses.any(expectedTunAddresses::contains)
            },
        )
        assertTrue(
            "stopped VPN retained the Mihomo socket protector: ${dataPlaneSummary()}",
            !AndroidMihomoPlatformBridge.telemetrySnapshot().attached,
        )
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
            "$label did not advance the session generation exactly once",
            previous.ref.generation + 1L,
            successor.ref.generation,
        )
        assertEquals("$label successor must start at revision 1", 1L, successor.revision)
        assertNotEquals("$label reused the previous opaque session identity", previous.ref.opaqueId, successor.ref.opaqueId)
        assertTrue(
            "$label successor timestamp did not advance",
            successor.updatedUnixMs > previous.updatedUnixMs,
        )
    }

    private fun ByteArray.sha256Hex(): String =
        MessageDigest.getInstance("SHA-256")
            .digest(this)
            .joinToString("") { byte ->
                (byte.toInt() and 0xff).toString(16).padStart(2, '0')
            }

    private fun initializeCoreForTest(context: Context) {
        AndroidNetpilotCoreRuntime.ensureInitialized(context)
    }

    private data class AndroidVpnDataPlaneReadySnapshot(
        val serviceGeneration: Long,
        val route: AndroidVpnPhysicalUnderlayRuntimeSnapshot,
        val protection: AndroidMihomoSocketProtectionSnapshot,
    )

    private data class AndroidMihomoRetirementBaseline(
        val serviceGeneration: Long,
        val vpnNetwork: AndroidSystemVpnNetwork,
        val protection: AndroidMihomoSocketProtectionSnapshot,
        val cleanupOwner: AndroidVpnDurableRetirementProcessEvidence,
    )

    private data class AndroidSystemVpnNetwork(
        val networkHandle: Long,
        val interfaceName: String,
        val linkAddresses: Set<String>,
        val ipAddresses: Set<String>,
    )

    private data class AndroidSystemVpnNetworkObservation(
        val allNetworkHandles: Set<Long>,
        val vpnNetworks: List<AndroidSystemVpnNetwork>,
        val vpnLinkPropertiesComplete: Boolean,
    ) {
        fun summary(): String =
            "allNetworkHandles=$allNetworkHandles " +
                "vpnLinkPropertiesComplete=$vpnLinkPropertiesComplete " +
                "vpnNetworks=${vpnNetworks.map { network ->
                    "${network.networkHandle}:${network.interfaceName}:" +
                        "${network.linkAddresses}:${network.ipAddresses}"
                }}"
    }

    private data class AndroidRetiredTunInterfaceObservation(
        val interfacePresent: Boolean,
        val ipAddresses: Set<String>,
        val queryFailure: String?,
    )

    private data class AndroidPhysicalRetirementObservation(
        val cleanupOwner: AndroidVpnDurableRetirementProcessEvidence,
        val dataPlane: AndroidVpnServiceDataPlaneEvidenceBundle?,
        val dataPlaneObservationFailure: String?,
        val systemNetworks: AndroidSystemVpnNetworkObservation,
        val retiredTunInterface: AndroidRetiredTunInterfaceObservation,
        val protection: AndroidMihomoSocketProtectionSnapshot,
    ) {
        fun summary(): String {
            val terminalKey =
                cleanupOwner.terminal?.key as? AndroidVpnServiceCleanupKey.DurableRetirement
            return "terminalKind=${cleanupOwner.terminal?.kind} " +
                "terminalServiceGeneration=${terminalKey?.serviceOwnerGeneration} " +
                "terminalRequiresRestart=${cleanupOwner.terminal?.requiresProcessRestart} " +
                "cleanupPendingTask=${cleanupOwner.pendingTask?.phase} " +
                "cleanupLateCompletions=${cleanupOwner.lateCompletionCount} " +
                "cleanupDeadlineCancellationFailures=" +
                "${cleanupOwner.deadlineCancellationFailureCount} " +
                "cleanupTotalTimeouts=${cleanupOwner.totalTimeoutCount} " +
                "dataPlaneObservationFailure=$dataPlaneObservationFailure " +
                "activeServiceGeneration=${dataPlane?.serviceGeneration} " +
                "resourceRevision=${dataPlane?.resources?.resourceRevision} " +
                "tunOpen=${dataPlane?.resources?.tunOpen} " +
                "routeRunning=${dataPlane?.physicalUnderlay?.running} " +
                "routeCleanupPending=${dataPlane?.physicalUnderlay?.cleanupPending} " +
                "retiredTunInterface=$retiredTunInterface " +
                "bridge=$protection ${systemNetworks.summary()}"
        }
    }

    private data class ExternalProbe(
        val id: String,
        val label: String,
        val expectedHost: String,
        val expectedPort: Int,
        val command: String,
        val timeoutSeconds: Int,
        val success: (String) -> Boolean,
    )

    private data class ExternalProbeResult(
        val probe: ExternalProbe,
        val output: String,
        val failure: String?,
        val durationMs: Long,
        val startMarker: String?,
        val externalUid: Int?,
        val commandExitCode: Int?,
        val endMarker: String?,
    ) {
        val succeeded: Boolean
            get() = failure == null &&
                startMarker == probe.id &&
                externalUid == SHELL_UID &&
                commandExitCode == 0 &&
                endMarker == probe.id &&
                durationMs >= 0 &&
                durationMs <= (probe.timeoutSeconds + EXTERNAL_PROBE_COMPLETION_GRACE_SECONDS) * 1_000L &&
                probe.success(output)

        fun summary(): String {
            val detail = failure ?: output.trim().take(600).ifBlank { "none" }
            return "probe=${probe.label} destination=${probe.expectedHost}:${probe.expectedPort} " +
                "durationMs=$durationMs externalUid=${externalUid ?: "missing"} " +
                "commandRc=${commandExitCode ?: "missing"} start=${startMarker ?: "missing"} " +
                "end=${endMarker ?: "missing"} detail=$detail"
        }
    }

    private data class BusinessConfigBinding(
        val normalizedSHA256: String,
        val normalizedSizeBytes: Int,
    )

    private data class BuiltInPolicyPhysicalCase(
        val id: String,
        val stage: String,
        val selectedProxyPath: PathRef? = null,
    )

    private data class CustomPolicyPhysicalCase(
        val stage: String,
        val runtimePolicy: RuntimePolicyCommand,
        val dynamicRulesEnabled: Boolean,
    )

    private companion object {
        const val PRIVATE_YAML_ASSET = "clash-meta-android.yaml"
        const val LIVE_GATE_ARGUMENT = "netpilotLiveYamlSmoke"
        const val LIVE_YAML_SHA256_ARGUMENT = "netpilotLiveYamlSha256"
        const val LIVE_YAML_BYTES_ARGUMENT = "netpilotLiveYamlBytes"
        const val RETIREMENT_RUN_ID_ARGUMENT = "netpilotRetirementRunId"
        const val MID_START_NETWORK_RECOVERY_ARGUMENT =
            "netpilotExpectedMidStartNetworkRecovery"
        const val RETIREMENT_LOG_TAG = "NetpilotRetirement"
        const val RETIREMENT_LOG_MARKER = "NETPILOT_RETIREMENT_MARKER"
        const val RETIREMENT_QUIET_SAMPLE_LOG_MARKER =
            "NETPILOT_RETIREMENT_QUIET_SAMPLE"
        const val RETIREMENT_PHASE_BEGIN = "retirement_begin"
        const val RETIREMENT_PHASE_QUIET_BEGIN = "quiet_begin"
        const val RETIREMENT_PHASE_END = "retirement_end"
        const val DATA_PLANE_STAGE_STATUS_KEY = "netpilot_live_data_plane_stage"
        const val DATA_PLANE_STAGE_STATUS_CODE = 2
        const val MID_START_NETWORK_RECOVERY_STAGE =
            "mid_start_network_recovery_observed"
        const val MAX_EXPECTED_NETWORK_RECOVERY_REJECTIONS = 4_096L
        const val SHELL_UID = 2_000
        const val EXTERNAL_PROBE_START_MARKER = "NETPILOT_EXTERNAL_PROBE_START"
        const val EXTERNAL_PROBE_UID_MARKER = "NETPILOT_EXTERNAL_PROBE_UID"
        const val EXTERNAL_PROBE_COMMAND_RC_MARKER = "NETPILOT_EXTERNAL_PROBE_COMMAND_RC"
        const val EXTERNAL_PROBE_END_MARKER = "NETPILOT_EXTERNAL_PROBE_END"
        const val EXTERNAL_PROBE_COMPLETION_GRACE_SECONDS = 10
        const val RAW_IPV4_DISCOVERY_HOST = "www.baidu.com"
        const val IN_PROCESS_HTTPS_TIMEOUT_MS = 50_000L
        const val IN_PROCESS_HTTPS_CONNECT_TIMEOUT_MS = 15_000L
        const val IN_PROCESS_HTTPS_READ_TIMEOUT_MS = 35_000L
        const val IN_PROCESS_HTTPS_MAX_ATTEMPTS = 3
        const val IN_PROCESS_HTTPS_RETRY_DELAY_MS = 500L
        const val IN_PROCESS_HTTPS_MIN_ATTEMPT_BUDGET_MS = 2_000L
        const val MIHOMO_RETIREMENT_QUIESCENCE_MS = 1_000L
        const val PHYSICAL_RETIREMENT_CONDITION_TIMEOUT_MS = 15_000L
        const val PHYSICAL_RETIREMENT_QUIET_WINDOW_MS =
            10L * MIHOMO_RETIREMENT_QUIESCENCE_MS
        const val PHYSICAL_RETIREMENT_MINIMUM_QUIET_SAMPLES = 25
        const val PHYSICAL_RETIREMENT_MAX_SAMPLE_GAP_MS = 1_000L
        const val VPN_TRANSITION_TIMEOUT_MS = 120_000L
        const val VPN_TRANSITION_POLL_MS = 200L
        const val RUNTIME_OBSERVATION_TIMEOUT_MS = 30_000L
        const val FIRST_TELEMETRY_DEADLINE_MS = 35_000L
        const val SECOND_TELEMETRY_DEADLINE_MS = 70_000L
        const val SMART_ROUTING_SOAK_MS = 90_000L
        val BUILT_IN_POLICY_CASES = listOf(
            BuiltInPolicyPhysicalCase("smart-balanced-v1", "policy_builtin_smart_balanced_v1"),
            BuiltInPolicyPhysicalCase("low-latency-v1", "policy_builtin_low_latency_v1"),
            BuiltInPolicyPhysicalCase("stable-v1", "policy_builtin_stable_v1"),
            BuiltInPolicyPhysicalCase("large-transfer-v1", "policy_builtin_large_transfer_v1"),
            BuiltInPolicyPhysicalCase(
                "direct-first-v1",
                "policy_builtin_direct_first_v1",
                PathRef.newBuilder()
                    .setType(PathType.PATH_TYPE_PROXY_GROUP)
                    .setName("Proxy")
                    .build(),
            ),
            BuiltInPolicyPhysicalCase(
                "proxy-first-v1",
                "policy_builtin_proxy_first_v1",
                PathRef.newBuilder()
                    .setType(PathType.PATH_TYPE_PROXY_GROUP)
                    .setName("Proxy")
                    .build(),
            ),
        )
        val CUSTOM_POLICY_CASES = listOf(
            CustomPolicyPhysicalCase(
                stage = "policy_custom_direct_manual",
                runtimePolicy = RuntimePolicyCommand.newBuilder()
                    .setEnabled(true)
                    .addCandidatePaths(
                        PathRef.newBuilder().setType(PathType.PATH_TYPE_DIRECT),
                    )
                    .setStrategy(RuntimeStrategy.RUNTIME_STRATEGY_MANUAL_ORDER)
                    .setLogLevel(RuntimeLogLevel.RUNTIME_LOG_LEVEL_INFO)
                    .setCacheTtlSeconds(3_600)
                    .setSuspectThreshold(2)
                    .setProbeTimeoutMs(3_000)
                    .setProbeExpected("204")
                    .setBandwidthBytes(262_144)
                    .build(),
                dynamicRulesEnabled = true,
            ),
            CustomPolicyPhysicalCase(
                stage = "policy_custom_proxy_latency",
                runtimePolicy = RuntimePolicyCommand.newBuilder()
                    .setEnabled(true)
                    .addCandidatePaths(
                        PathRef.newBuilder()
                            .setType(PathType.PATH_TYPE_PROXY_GROUP)
                            .setName("Proxy"),
                    )
                    .addCandidatePaths(
                        PathRef.newBuilder().setType(PathType.PATH_TYPE_DIRECT),
                    )
                    .setStrategy(RuntimeStrategy.RUNTIME_STRATEGY_LATENCY_FIRST)
                    .setLogLevel(RuntimeLogLevel.RUNTIME_LOG_LEVEL_DEBUG)
                    .setCacheTtlSeconds(86_400)
                    .setSuspectThreshold(3)
                    .setProbeTimeoutMs(5_000)
                    .setProbeExpected("204")
                    .setBandwidthBytes(524_288)
                    .build(),
                dynamicRulesEnabled = false,
            ),
        )
        val SMART_ROUTING_SOAK_CHECKPOINTS_MS =
            longArrayOf(0L, 15_000L, 30_000L, 40_000L, 55_000L, 75_000L, SMART_ROUTING_SOAK_MS)
        val ROOT_CONTROLLER_LINE =
            Regex("(?m)^external-controller:\\s*([^\\r\\n#]+?)\\s*$")
        val ROOT_SECRET_LINE = Regex("(?m)^secret:\\s*([^\\r\\n#]+?)\\s*$")
        val LOOPBACK_CONTROLLER = Regex("127\\.0\\.0\\.1:([0-9]{1,5})")
        val HOST_SECRET = Regex("[0-9a-f]{64}")
        val RETIREMENT_RUN_ID_PATTERN =
            Regex("[A-Za-z0-9][A-Za-z0-9._-]{7,95}")
    }
}

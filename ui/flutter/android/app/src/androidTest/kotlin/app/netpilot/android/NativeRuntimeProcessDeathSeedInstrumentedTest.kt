package app.netpilot.android

import android.net.VpnService
import android.os.Process
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.RoutingPolicyMode
import io.nekohasekai.mihomo.Mihomo
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith
import java.io.File

/** Seeds the long-lived Core state consumed by the native runtime process-death gate. */
@RunWith(AndroidJUnit4::class)
class NativeRuntimeProcessDeathSeedInstrumentedTest {
    @Test
    fun seedPersistedRuntimeAndDurableTunnelRequest() {
        val arguments = InstrumentationRegistry.getArguments()
        val nativeRuntimeScenario = arguments.getString(ARG_NATIVE_RUNTIME_PROCESS_DEATH) == "true"
        assumeTrue(
            "Set the destructive native runtime process-death seed argument.",
            nativeRuntimeScenario,
        )

        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        val content = instrumentation.context.assets.open(FIXTURE_ASSET)
            .bufferedReader(Charsets.UTF_8)
            .use { it.readText() }

        File(context.filesDir, NativeRuntimeProcessDeathProbeReceiver.SEED_FILE_NAME).delete()
        File(context.filesDir, NativeRuntimeProcessDeathProbe.FREEZE_FILE_NAME).delete()
        File(context.filesDir, NativeRuntimeProcessDeathProbe.PROBE_FILE_NAME).delete()
        AndroidNetpilotCoreRuntime.ensureInitialized(context)
        NetpilotRuntime.setup(context)
        // Production composition owns the one-way routing-policy Authority handoff. Acquire it
        // before the first Core profile mutation; a fixed delay would only hide cold-start races.
        val production = ProductionControlV1ConnectedTestClient(context)
        val runtime = TypedRuntimeTestClient(context)

        val profileID = CoreControlV1ConnectedTestClient(context)
            .saveProfile(SOURCE_NAME, content)
            .profileId
        val policy = production.routingPolicyBundle(
            profileID = profileID,
            minimumStateVersion = runtime.runtimeStateVersion(profileID),
        )
        assertEquals(RoutingPolicyMode.ROUTING_POLICY_MODE_BUILT_IN, policy.mode)
        assertTrue("seed profile omitted its canonical built-in policy", policy.hasBuiltIn())
        assertEquals(DEFAULT_POLICY_ID, policy.builtIn.id)
        assertEquals(DEFAULT_POLICY_VERSION, policy.builtIn.version)

        val clashPort = allocateLoopbackClashPort(39100)
        val config = production.prepareTunnelArtifact(
            profileID = profileID,
            minimumStateVersion = runtime.runtimeStateVersion(profileID),
            clashPort = clashPort,
            controllerSecret = EXECUTABLE_MIHOMO_TEST_CONTROLLER_SECRET,
        ).configYaml
        assertExecutableMihomoControllerContract(
            label = "native runtime process-death seed artifact",
            configYaml = config,
            expectedPort = clashPort,
            expectedSecret = EXECUTABLE_MIHOMO_TEST_CONTROLLER_SECRET,
        )
        Mihomo.validateConfig(config)

        // Pure SQLite bootstrap intentionally installs no tunnel session. Establish the exact
        // canonical stopped cursor through the production binary Host boundary so the destructive
        // gate starts from a real transition, not a test-fabricated Authority row.
        assertEquals(null, VpnService.prepare(context))
        production.startTunnel(profileID = profileID, smartRouting = true)
        production.stopTunnel()
        val stoppedAuthority = checkNotNull(
            AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull(),
        ).repository.snapshotAuthority()
        val stoppedSession = checkNotNull(stoppedAuthority.tunnelSession)
        val lifecycle = stoppedAuthority.host.artifactLifecycle
        assertEquals(AndroidTunnelSessionPhase.Stopped, stoppedSession.phase)
        assertEquals(null, stoppedSession.config)
        assertEquals(null, stoppedSession.configHash)
        assertEquals(null, stoppedSession.profileID)
        assertEquals(null, stoppedSession.smartRouting)
        assertEquals(null, stoppedSession.clashPort)
        assertEquals(null, stoppedSession.configCoreStateVersion)
        assertEquals(null, stoppedAuthority.corruptTunnelSnapshot)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, lifecycle.phase)
        assertEquals(
            AndroidTunnelSessionCursor(
                stoppedSession.ref,
                stoppedSession.revision,
                stoppedSession.updatedAt,
            ),
            lifecycle.durableCursor,
        )
        assertEquals(null, lifecycle.operation)
        assertEquals(null, lifecycle.prepared)
        assertEquals(null, lifecycle.desired)
        assertEquals(null, lifecycle.applied)
        assertEquals(null, lifecycle.rollback)
        assertTrue(lifecycle.cleanupOwners.isEmpty())
        assertEquals(null, stoppedAuthority.host.lifecycleOwnership.executionOwner)
        assertEquals(null, stoppedAuthority.host.lifecycleOwnership.reservedStop)

        val seed = JSONObject()
            .put("schema_version", 1)
            .put(
                "scenario",
                NATIVE_RUNTIME_PROCESS_DEATH_SCENARIO,
            )
            .put("seed_pid", Process.myPid())
            .put("profile_id", profileID)
            .put("source_name", SOURCE_NAME)
            .put("policy_id", policy.builtIn.id)
            .put("policy_version", policy.builtIn.version)
            .put("clash_port", clashPort)
            .put("seeded_at", System.currentTimeMillis())
        writeAtomically(
            File(context.filesDir, NativeRuntimeProcessDeathProbeReceiver.SEED_FILE_NAME),
            seed.toString(),
        )

        // AndroidJUnitRunner force-stops its target package when instrumentation
        // finishes, so starting a service here cannot be used as START_STICKY
        // evidence. The host starts this persisted request after teardown, then
        // performs the non-force-stop process kill under test.
    }

    private fun writeAtomically(file: File, content: String) {
        val temporary = File(file.parentFile, ".${file.name}.tmp-${Process.myPid()}")
        temporary.writeText(content, Charsets.UTF_8)
        check(temporary.renameTo(file)) { "cannot publish ${file.name}" }
    }

    private companion object {
        const val ARG_NATIVE_RUNTIME_PROCESS_DEATH = "netpilotNativeRuntimeProcessDeathSeed"
        const val FIXTURE_ASSET = "basic.yaml"
        const val SOURCE_NAME = "native-process-death-contract.yaml"
        const val DEFAULT_POLICY_ID = "smart-balanced-v1"
        const val DEFAULT_POLICY_VERSION = 2
        const val NATIVE_RUNTIME_PROCESS_DEATH_SCENARIO = "native_runtime_process_death"
    }
}

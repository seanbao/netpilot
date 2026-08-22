package app.netpilot.android

import android.net.VpnService
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import io.nekohasekai.mihomo.Mihomo
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

/** Seeds Core state plus one canonical Stopped cursor for the notification Stop death gate. */
@RunWith(AndroidJUnit4::class)
class NotificationStopProcessDeathSeedInstrumentedTest {
    @Test
    fun seedStoppedAuthorityForColdNotificationStop() {
        val arguments = InstrumentationRegistry.getArguments()
        assumeTrue(
            "Set the destructive notification Stop process-death seed argument.",
            arguments.getString(ARG_NOTIFICATION_STOP_PROCESS_DEATH) == "true",
        )

        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        NotificationStopProcessDeathDebugStore.cleanup(context)
        AndroidNetpilotCoreRuntime.ensureInitialized(context)
        NetpilotRuntime.setup(context)
        val production = ProductionControlV1ConnectedTestClient(context)
        val source = instrumentation.context.assets.open(FIXTURE_ASSET)
            .bufferedReader(Charsets.UTF_8)
            .use { it.readText() }
        val profileID = CoreControlV1ConnectedTestClient(context)
            .saveProfile(SOURCE_NAME, source)
            .profileId
        val runtime = TypedRuntimeTestClient(context)
        val clashPort = allocateLoopbackClashPort(39_100)
        val artifact = production.prepareTunnelArtifact(
            profileID = profileID,
            minimumStateVersion = runtime.runtimeStateVersion(profileID),
            clashPort = clashPort,
            controllerSecret = EXECUTABLE_MIHOMO_TEST_CONTROLLER_SECRET,
        )
        assertExecutableMihomoControllerContract(
            label = "notification Stop process-death seed artifact",
            configYaml = artifact.configYaml,
            expectedPort = clashPort,
            expectedSecret = EXECUTABLE_MIHOMO_TEST_CONTROLLER_SECRET,
        )
        Mihomo.validateConfig(artifact.configYaml)
        assumeTrue("VPN permission must be pre-granted for the destructive gate", VpnService.prepare(context) == null)
        assertEquals(null, VpnService.prepare(context))

        production.startTunnel(profileID = profileID, smartRouting = false)
        production.stopTunnel()
        val authority = checkNotNull(
            AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull(),
        ).repository.snapshotAuthority()
        val session = checkNotNull(authority.tunnelSession)
        assertEquals(AndroidTunnelSessionPhase.Stopped, session.phase)
        assertEquals(null, session.profileID)
        assertEquals(null, session.config)
        assertEquals(null, session.configHash)
        assertEquals(null, authority.corruptTunnelSnapshot)
        assertTrue(authority.host.lifecycleOwnership.reservedStop == null)
        assertTrue(authority.host.lifecycleOwnership.executionOwner == null)
        assertEquals(
            AndroidTunnelArtifactLifecyclePhase.Stopped,
            authority.host.artifactLifecycle.phase,
        )

        NotificationStopProcessDeathDebugStore.writeBootstrap(
            context = context,
            profileID = profileID,
            authority = authority,
        )
        // AndroidJUnitRunner force-stops the target after this method returns. Because the durable
        // baseline is already canonical Stopped, that teardown cannot impersonate process-death
        // recovery. The cold arm process must submit a fresh production Start before publication;
        // only the subsequent exact SIGKILL transitions are evidence for this gate.
    }

    private companion object {
        const val ARG_NOTIFICATION_STOP_PROCESS_DEATH =
            "netpilotNotificationStopProcessDeathSeed"
        const val FIXTURE_ASSET = "basic.yaml"
        const val SOURCE_NAME = "notification-stop-process-death.yaml"
    }
}

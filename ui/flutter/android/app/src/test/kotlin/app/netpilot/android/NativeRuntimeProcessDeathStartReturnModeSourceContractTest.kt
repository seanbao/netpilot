package app.netpilot.android

import java.io.File
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class NativeRuntimeProcessDeathStartReturnModeSourceContractTest {
    @Test
    fun interceptorInstallerProviderExistsOnlyInTheDebugVariant() {
        val component =
            "NativeRuntimeProcessDeathPersistentRestartSuppressionDebugProvider"
        assertTrue(androidManifest("debug").contains(component))
        assertFalse(androidManifest("main").contains(component))
        assertFalse(androidManifest("profile").contains(component))

        val installCall = "AndroidVpnServiceStartReturnModeInterception.install("
        val debugProvider = kotlinSource(
            "debug",
            "NativeRuntimeProcessDeathPersistentRestartSuppressionDebug.kt",
        )
        assertTrue(debugProvider.contains("class $component : ContentProvider()"))
        assertTrue(debugProvider.contains(installCall))
        assertTrue(debugProvider.contains("AndroidVpnServiceStartReturnMode.Sticky"))
        assertTrue(debugProvider.contains("\"sticky\""))
        assertTrue(debugProvider.contains("\"not_sticky\""))
        assertFalse(debugProvider.contains("service redelivery suppression"))
        assertFalse(debugProvider.contains("service-redelivery-suppression"))
        assertFalse(
            kotlinSources("main").any { source ->
                source.readText().contains(installCall)
            },
        )
    }

    @Test
    fun bothFallbackModesRequireExactOldPidPersistentRestartProof() {
        val source = kotlinSource("debug", "NativeRuntimeProcessDeathProbe.kt")
        assertTrue(
            source.contains(
                "NativeRuntimeProcessDeathWakeEvidenceMode.DirectDeadlineIsolated",
            ),
        )
        assertTrue(
            source.contains(
                "NativeRuntimeProcessDeathWakeEvidenceMode.WorkManagerPersistent",
            ),
        )
        assertTrue(
            source.contains(
                "NativeRuntimeProcessDeathWakeEvidenceMode.StickyAuthorityRecovery",
            ),
        )
        assertTrue(source.contains("\"persistent_restart_suppression\""))
        assertTrue(source.contains(".requireOldProcessSuppression("))
        assertTrue(source.contains("expectedOldPID = Process.myPid()"))
        assertTrue(source.contains("expectedWakeEvidenceMode ="))
        assertFalse(source.contains("\"service_redelivery_suppression\""))
    }

    @Test
    fun primaryWakeAttributionRequiresZeroFlagStickyRecoveryCallback() {
        val source = kotlinSource("debug", "NativeRuntimeProcessDeathProbe.kt")
        assertTrue(
            source.contains(
                "start.kind == AndroidVpnServiceVerifiedFrameworkStart.Kind.StickyRecovery",
            ),
        )
        assertTrue(source.contains("start.frameworkFlags == 0"))
        assertTrue(source.contains("\"sticky_recovery\""))
        assertTrue(source.contains("\"sticky_authority_recovery\""))
        assertTrue(source.contains("\"verified_sticky_recovery_in_new_pid\""))
        assertTrue(source.contains("\"sticky_recovery_preceded_terminal_receipt\""))
        assertTrue(source.contains(".put(\"framework_flags\", value.frameworkFlags)"))
        assertTrue(source.contains(".put(\"redelivered\", value.redelivered)"))
        assertTrue(source.contains(".put(\"retry\", value.retry)"))
        assertTrue(source.contains(".put(\"kind\", value.kind.wireValue)"))
        assertFalse(source.contains("\"service_redelivery\""))
    }

    @Test
    fun everyWakeModeUsesTheForcedTwoStageIsolationHandshake() {
        val source = kotlinSource("debug", "NativeRuntimeProcessDeathProbe.kt")
        assertTrue(
            source.contains(
                "val handshake = NativeRuntimeProcessDeathForcedFreezeHandshake()",
            ),
        )
        assertFalse(source.contains("WorkManagerPersistent -> null"))
        assertTrue(source.contains("forcedHandshake.markReady()"))
        assertTrue(source.contains("forcedHandshake.awaitQuiesceRequest("))
        assertTrue(source.contains("forcedHandshake.markQuiesced()"))
        assertTrue(source.contains("forcedHandshake.awaitFreezeRequest("))
    }

    @Test
    fun isolationPlanKeepsOnlyTheSelectedFallbackArmedAtFreeze() {
        val source = kotlinSource("debug", "NativeRuntimeProcessDeathProbe.kt")
        assertTrue(source.contains("isolationPlan.workManagerIsolation"))
        assertTrue(source.contains("quiesceRecoveryWorkManager("))
        assertTrue(source.contains("quiesceCompetingRecoveryWorkManager("))
        assertTrue(source.contains("revalidateQuiescedRecoveryWorkManager("))
        assertTrue(source.contains("revalidateIsolatedRecoveryWorkManagerPair("))
        assertTrue(source.contains("if (isolationPlan.quiesceDeadlineWatchdog)"))
        assertTrue(source.contains("quiesceDeadlineWatchdog("))
        assertTrue(source.contains("revalidateQuiescedDeadlineWatchdog(context)"))
        assertTrue(source.contains("revalidateArmedDeadlineWatchdog(context)"))
        assertTrue(source.contains("evidence.put(\"workmanager_quiesce\", value)"))
        assertTrue(
            source.contains("evidence.put(\"workmanager_competing_quiesce\", value)"),
        )
        assertTrue(source.contains("evidence.put(\"deadline_watchdog_quiesce\", value)"))
    }

    @Test
    fun debugReceiverManifestExposesForcedHandoffsAndIndependentExactKill() {
        val manifest = androidManifest("debug")
        assertTrue(
            manifest.contains(
                "app.netpilot.android.DEBUG_NATIVE_RUNTIME_PROCESS_DEATH_QUIESCE",
            ),
        )
        assertTrue(
            manifest.contains(
                "app.netpilot.android.DEBUG_NATIVE_RUNTIME_PROCESS_DEATH_FREEZE",
            ),
        )
        assertTrue(
            manifest.contains(
                "app.netpilot.android.DEBUG_NATIVE_RUNTIME_PROCESS_DEATH_KILL",
            ),
        )
        assertTrue(
            manifest.contains(
                "app.netpilot.android.DEBUG_NATIVE_RUNTIME_QUERY_TILE_COMPONENT_STATE",
            ),
        )
        assertTrue(
            manifest.contains(
                "app.netpilot.android.DEBUG_NATIVE_RUNTIME_SET_TILE_COMPONENT_STATE",
            ),
        )
        assertTrue(manifest.contains(".NativeRuntimeProcessDeathKillReceiver"))
        assertTrue(manifest.contains("android:process=\":native_runtime_killer\""))
        val killer = kotlinSource("debug", "NativeRuntimeProcessDeathKillReceiver.kt")
        assertTrue(killer.contains("Process.killProcess(target.pid)"))
        assertTrue(killer.contains("Handler(Looper.getMainLooper()).post"))
        assertTrue(killer.contains("Process.killProcess(killerPID)"))
        assertTrue(killer.contains("getComponentEnabledSetting("))
        assertTrue(killer.contains("setComponentEnabledSetting("))
        assertTrue(killer.contains("PackageManager.DONT_KILL_APP"))
        assertTrue(killer.contains("target.startTicks == expectedStartTicks"))
        assertTrue(killer.contains(".put(\"package_force_stopped\", false)"))
        assertFalse(killer.contains("forceStopPackage"))
        assertFalse(killer.contains("am force-stop"))
    }

    private fun androidManifest(sourceSet: String): String =
        File(androidRoot(), "app/src/$sourceSet/AndroidManifest.xml")
            .takeIf(File::isFile)
            ?.readText()
            .orEmpty()

    private fun kotlinSource(sourceSet: String, fileName: String): String =
        kotlinSources(sourceSet)
            .singleOrNull { source -> source.name == fileName }
            ?.readText()
            ?: error("could not locate $sourceSet Kotlin source $fileName")

    private fun kotlinSources(sourceSet: String): List<File> =
        File(androidRoot(), "app/src/$sourceSet/kotlin")
            .walkTopDown()
            .filter { source -> source.isFile && source.extension == "kt" }
            .toList()

    private fun androidRoot(): File =
        generateSequence(
            File(requireNotNull(System.getProperty("user.dir"))).absoluteFile,
        ) { current -> current.parentFile }
            .take(8)
            .firstOrNull { candidate ->
                File(candidate, "app/src/main/AndroidManifest.xml").isFile
            }
            ?: error("could not locate Android Gradle root from ${System.getProperty("user.dir")}")
}

package app.netpilot.android

import java.io.File
import javax.xml.parsers.DocumentBuilderFactory
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidDurableRecoveryDeadlinePersistenceSourceContractTest {
    @Test
    fun directDeadlineJobInfoPersistsAcrossReboot() {
        val source =
            kotlinSource("AndroidPlatformDurableRecoveryDeadlineWatchdog.kt")
        val builder =
            requireNotNull(
                Regex(
                    """val\s+job\s*=\s*JobInfo\.Builder\(\s*request\.slot\.jobID\s*,\s*component\s*\)([\s\S]*?)\.build\(\)""",
                ).find(source),
            ) {
                "could not locate the direct deadline JobInfo builder"
            }

        assertTrue(
            "direct deadline JobInfo must be persisted across reboot",
            builder.value.contains(".setPersisted(true)"),
        )
    }

    @Test
    fun persistedDirectDeadlineJobsDeclareBootCompletedPermission() {
        val manifest = File(androidRoot(), "app/src/main/AndroidManifest.xml")
        val document =
            DocumentBuilderFactory.newInstance()
                .apply { isNamespaceAware = true }
                .newDocumentBuilder()
                .parse(manifest)
        val permissions = document.getElementsByTagName("uses-permission")
        val bootPermissionDeclared =
            (0 until permissions.length).any { index ->
                permissions.item(index)
                    .attributes
                    ?.getNamedItemNS(ANDROID_NAMESPACE, "name")
                    ?.nodeValue == RECEIVE_BOOT_COMPLETED
            }

        assertTrue(
            "persisted direct deadline jobs require RECEIVE_BOOT_COMPLETED",
            bootPermissionDeclared,
        )
    }

    @Test
    fun processDeathProbeRequiresPersistedPendingDeadlineJobs() {
        val source = kotlinSource("debug", "NativeRuntimeProcessDeathProbe.kt")
        val functionStart =
            source.indexOf("private fun requireArmedDeadlineWatchdog(")
        val functionEnd =
            source.indexOf("\n    private fun ", functionStart + 1)
        val function =
            if (functionStart >= 0 && functionEnd > functionStart) {
                source.substring(functionStart, functionEnd)
            } else {
                ""
            }

        assertTrue(
            "focused process-death proof must verify pending JobInfo persistence",
            function.contains("check(pending.isPersisted)"),
        )
    }

    private fun kotlinSource(fileName: String): String =
        kotlinSource("main", fileName)

    private fun kotlinSource(sourceSet: String, fileName: String): String =
        File(androidRoot(), "app/src/$sourceSet/kotlin/app/netpilot/android/$fileName")
            .takeIf(File::isFile)
            ?.readText()
            ?: error("could not locate $sourceSet Kotlin source $fileName")

    private fun androidRoot(): File =
        generateSequence(
            File(requireNotNull(System.getProperty("user.dir"))).absoluteFile,
        ) { current -> current.parentFile }
            .take(8)
            .firstOrNull { candidate ->
                File(candidate, "app/src/main/AndroidManifest.xml").isFile
            }
            ?: error("could not locate Android Gradle root from ${System.getProperty("user.dir")}")

    private companion object {
        const val ANDROID_NAMESPACE = "http://schemas.android.com/apk/res/android"
        const val RECEIVE_BOOT_COMPLETED = "android.permission.RECEIVE_BOOT_COMPLETED"
    }
}

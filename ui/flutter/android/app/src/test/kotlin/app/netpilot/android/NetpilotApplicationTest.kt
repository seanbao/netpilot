package app.netpilot.android

import java.io.File
import java.util.concurrent.Callable
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import org.junit.Assert.assertFalse
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class NetpilotApplicationTest {
    @Test
    fun nativeBudgetUsesPhysicalMemoryTiers() {
        val gib = 1L shl 30
        assertEquals(48, androidMemoryBudgetMiB(4 * gib))
        assertEquals(64, androidMemoryBudgetMiB(4 * gib + 1))
        assertEquals(64, androidMemoryBudgetMiB(8 * gib))
        assertEquals(96, androidMemoryBudgetMiB(8 * gib + 1))
    }

    @Test
    fun memoryPressureOnlyCallsAnAlreadyLoadedRuntime() {
        var calls = 0
        trimLoadedMihomo(80, false) { calls++ }
        trimLoadedMihomo(5, true) { calls++ }
        assertEquals(0, calls)
        trimLoadedMihomo(10, true) { calls++ }
        trimLoadedMihomo(80, true) {
            calls++
            error("native trim unavailable")
        }
        assertEquals(2, calls)
    }

    @get:Rule
    val temporaryFolder = TemporaryFolder()

    @Test
    fun `WorkManager constants reserve a range disjoint from direct watchdog slots`() {
        assertTrue(WORK_MANAGER_JOB_ID_MAX - WORK_MANAGER_JOB_ID_MIN >= 1_000)
        AndroidPlatformDurableRecoveryDeadlineSlot.entries.forEach { slot ->
            assertFalse(slot.jobID in WORK_MANAGER_JOB_ID_MIN..WORK_MANAGER_JOB_ID_MAX)
        }
    }

    @Test
    fun `runtime identity changes preserve Host authority journals and Core adoption evidence`() {
        val older = AndroidEngineRuntimeMigrationIdentity.markerContent(
            AndroidTunnelArtifactHostExecutionCapabilityProvider.CAPABILITY_ID,
            AndroidTunnelArtifactHostExecutionCapabilityProvider.REVISION - 1,
        )
        for ((index, previous) in listOf(null, "mihomo-v0\n", older).withIndex()) {
            val root = temporaryFolder.newFolder("upgrade-$index")
            previous?.let { File(root, ANDROID_ENGINE_RUNTIME_MARKER).writeText(it) }
            val retained = listOf(
                AndroidSqlitePlatformStateStore.DATABASE_NAME,
                "${AndroidSqlitePlatformStateStore.DATABASE_NAME}-wal",
                "${AndroidSqlitePlatformStateStore.DATABASE_NAME}-shm",
                ANDROID_LEGACY_ENGINE_FAMILY_MARKER,
                "netpilot/netpilot-runtime-history.sqlite3",
                "netpilot-target-intent/intent.pb",
            ).associateWith { name ->
                File(root, name).apply {
                    parentFile!!.mkdirs()
                    writeText("durable bytes: $name")
                }.readBytes()
            }

            assertEquals(
                AndroidEngineFamilyMigrationDecision.UPDATE_RUNTIME_IDENTITY,
                AndroidEngineFamilyMigration.migrate(root),
            )
            retained.forEach { (name, expected) ->
                org.junit.Assert.assertArrayEquals(name, expected, File(root, name).readBytes())
            }
            assertEquals(
                AndroidEngineRuntimeMigrationIdentity.markerContent,
                File(root, ANDROID_ENGINE_RUNTIME_MARKER).readText(),
            )
            assertEquals(
                AndroidEngineFamilyMigrationDecision.KEEP_RUNTIME_IDENTITY,
                AndroidEngineFamilyMigration.migrate(root),
            )
        }
    }

    @Test
    fun `failed marker publication preserves existing Host database and journals`() {
        val root = temporaryFolder.newFolder("failed-publication")
        val marker = File(root, ANDROID_ENGINE_RUNTIME_MARKER).apply { mkdir() }
        File(marker, "blocked").writeText("keep")
        val database = File(root, AndroidSqlitePlatformStateStore.DATABASE_NAME).apply {
            writeText("existing Host authority")
        }
        val wal = File(root, "${database.name}-wal").apply { writeText("committed journal") }

        org.junit.Assert.assertThrows(IllegalStateException::class.java) {
            AndroidEngineFamilyMigration.migrate(root)
        }
        assertEquals("existing Host authority", database.readText())
        assertEquals("committed journal", wal.readText())
        assertEquals("keep", File(marker, "blocked").readText())
    }

    @Test
    fun `runtime identity is derived from exact Host capability ID and revision`() {
        val content = AndroidEngineRuntimeMigrationIdentity.markerContent

        assertTrue(
            content.contains(
                "capability_id=" +
                    AndroidTunnelArtifactHostExecutionCapabilityProvider.capability.capabilityId +
                    "\n",
            ),
        )
        assertTrue(
            content.contains(
                "capability_revision=" +
                    AndroidTunnelArtifactHostExecutionCapabilityProvider.REVISION +
                    "\n",
            ),
        )
        assertEquals(
            AndroidEngineFamilyMigrationDecision.KEEP_RUNTIME_IDENTITY,
            AndroidEngineFamilyMigrationPolicy.decide(content),
        )
        assertEquals(
            AndroidEngineFamilyMigrationDecision.UPDATE_RUNTIME_IDENTITY,
            AndroidEngineFamilyMigrationPolicy.decide("mihomo-v1\n"),
        )
        assertEquals(
            AndroidEngineFamilyMigrationDecision.UPDATE_RUNTIME_IDENTITY,
            AndroidEngineFamilyMigrationPolicy.decide(
                AndroidEngineRuntimeMigrationIdentity.markerContent(
                    capabilityID =
                        AndroidTunnelArtifactHostExecutionCapabilityProvider.CAPABILITY_ID +
                            ".other",
                    capabilityRevision =
                        AndroidTunnelArtifactHostExecutionCapabilityProvider.REVISION,
                ),
            ),
        )
    }

    @Test
    fun `concurrent process starts publish one migration decision`() {
        val root = temporaryFolder.newFolder("concurrent-start")
        File(root, AndroidSqlitePlatformStateStore.DATABASE_NAME).writeText("old host state")
        val gate = CountDownLatch(1)
        val executor = Executors.newFixedThreadPool(4)
        try {
            val futures = (1..8).map {
                executor.submit(Callable {
                    gate.await()
                    AndroidEngineFamilyMigration.migrate(root)
                })
            }
            gate.countDown()
            val decisions = futures.map { it.get() }

            assertEquals(1, decisions.count {
                it == AndroidEngineFamilyMigrationDecision.UPDATE_RUNTIME_IDENTITY
            })
            assertEquals("old host state", File(root, AndroidSqlitePlatformStateStore.DATABASE_NAME).readText())
            assertEquals(7, decisions.count {
                it == AndroidEngineFamilyMigrationDecision.KEEP_RUNTIME_IDENTITY
            })
            assertEquals(
                AndroidEngineRuntimeMigrationIdentity.markerContent,
                File(root, ANDROID_ENGINE_RUNTIME_MARKER).readText(),
            )
        } finally {
            executor.shutdownNow()
        }
    }
}

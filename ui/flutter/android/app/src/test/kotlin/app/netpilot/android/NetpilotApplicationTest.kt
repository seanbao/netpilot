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
    fun `missing runtime identity resets only Android Host database family`() {
        val root = temporaryFolder.newFolder("no-backup")
        val database = File(root, AndroidSqlitePlatformStateStore.DATABASE_NAME).apply {
            writeText("old host state")
        }
        val wal = File(root, "${database.name}-wal").apply { writeText("old wal") }
        val shm = File(root, "${database.name}-shm").apply { writeText("old shm") }
        val unrelatedCoreProfile = File(root.parentFile, "profile.yaml").apply {
            writeText("proxies: []")
        }

        assertEquals(
            AndroidEngineFamilyMigrationDecision.RESET_PLATFORM_STATE,
            AndroidEngineFamilyMigration.migrate(root),
        )

        assertFalse(database.exists())
        assertFalse(wal.exists())
        assertFalse(shm.exists())
        assertTrue(File(root, ANDROID_ENGINE_RUNTIME_MARKER).isFile)
        assertEquals("proxies: []", unrelatedCoreProfile.readText())
    }

    @Test
    fun `exact current capability identity preserves newly created Android Host state`() {
        val root = temporaryFolder.newFolder("already-migrated")
        File(root, ANDROID_ENGINE_RUNTIME_MARKER).writeText(
            AndroidEngineRuntimeMigrationIdentity.markerContent,
        )
        val database = File(root, AndroidSqlitePlatformStateStore.DATABASE_NAME).apply {
            writeText("new host state")
        }

        assertEquals(
            AndroidEngineFamilyMigrationDecision.KEEP_PLATFORM_STATE,
            AndroidEngineFamilyMigration.migrate(root),
        )
        assertEquals("new host state", database.readText())
    }

    @Test
    fun `corrupt runtime marker is not accepted as migration proof`() {
        val root = temporaryFolder.newFolder("corrupt-marker")
        File(root, ANDROID_ENGINE_RUNTIME_MARKER).writeText("mihomo-v0\n")
        val database = File(root, AndroidSqlitePlatformStateStore.DATABASE_NAME).apply {
            writeText("incompatible host state")
        }

        assertEquals(
            AndroidEngineFamilyMigrationDecision.RESET_PLATFORM_STATE,
            AndroidEngineFamilyMigration.migrate(root),
        )
        assertFalse(database.exists())
        assertEquals(
            AndroidEngineRuntimeMigrationIdentity.markerContent,
            File(root, ANDROID_ENGINE_RUNTIME_MARKER).readText(),
        )
    }

    @Test
    fun `overwrite install rejects legacy mihomo marker and old active artifact database`() {
        val root = temporaryFolder.newFolder("legacy-overwrite-install")
        val legacyMarker = File(root, ANDROID_LEGACY_ENGINE_FAMILY_MARKER).apply {
            writeText("mihomo-v1\n")
        }
        val database = File(root, AndroidSqlitePlatformStateStore.DATABASE_NAME).apply {
            writeText("rev2 active artifact snapshot")
        }
        File(root, "${database.name}-wal").writeText("rev2 active artifact wal")
        File(root, "${database.name}-shm").writeText("rev2 active artifact shm")

        assertEquals(
            AndroidEngineFamilyMigrationDecision.RESET_PLATFORM_STATE,
            AndroidEngineFamilyMigration.migrate(root),
        )

        assertFalse(database.exists())
        assertFalse(File(root, "${database.name}-wal").exists())
        assertFalse(File(root, "${database.name}-shm").exists())
        assertFalse(legacyMarker.exists())
        assertEquals(
            AndroidEngineRuntimeMigrationIdentity.markerContent,
            File(root, ANDROID_ENGINE_RUNTIME_MARKER).readText(),
        )
    }

    @Test
    fun `rev2 capability identity cannot recover an active artifact under rev3 Host contract`() {
        val root = temporaryFolder.newFolder("rev2-active-snapshot")
        val currentCapabilityID =
            AndroidTunnelArtifactHostExecutionCapabilityProvider.CAPABILITY_ID
        val currentCapabilityRevision =
            AndroidTunnelArtifactHostExecutionCapabilityProvider.REVISION
        assertTrue(currentCapabilityRevision > 1)
        File(root, ANDROID_ENGINE_RUNTIME_MARKER).writeText(
            AndroidEngineRuntimeMigrationIdentity.markerContent(
                capabilityID = currentCapabilityID,
                capabilityRevision = currentCapabilityRevision - 1,
            ),
        )
        val database = File(root, AndroidSqlitePlatformStateStore.DATABASE_NAME).apply {
            writeText("active artifact compiled for revision ${currentCapabilityRevision - 1}")
        }

        assertEquals(
            AndroidEngineFamilyMigrationDecision.RESET_PLATFORM_STATE,
            AndroidEngineFamilyMigration.migrate(root),
        )

        assertFalse(database.exists())
        assertEquals(
            AndroidEngineRuntimeMigrationIdentity.markerContent,
            File(root, ANDROID_ENGINE_RUNTIME_MARKER).readText(),
        )
    }

    @Test
    fun `runtime identity is derived from exact Host capability ID and revision`() {
        val content = AndroidEngineRuntimeMigrationIdentity.markerContent

        assertTrue(
            content.contains(
                "capability_id=" +
                    AndroidTunnelArtifactHostExecutionCapabilityProvider.CAPABILITY_ID +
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
            AndroidEngineFamilyMigrationDecision.KEEP_PLATFORM_STATE,
            AndroidEngineFamilyMigrationPolicy.decide(content),
        )
        assertEquals(
            AndroidEngineFamilyMigrationDecision.RESET_PLATFORM_STATE,
            AndroidEngineFamilyMigrationPolicy.decide("mihomo-v1\n"),
        )
        assertEquals(
            AndroidEngineFamilyMigrationDecision.RESET_PLATFORM_STATE,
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
                it == AndroidEngineFamilyMigrationDecision.RESET_PLATFORM_STATE
            })
            assertEquals(7, decisions.count {
                it == AndroidEngineFamilyMigrationDecision.KEEP_PLATFORM_STATE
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

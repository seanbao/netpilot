package app.netpilot.android

import java.io.File
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class AndroidProcessCoreRuntimeTest {
    @get:Rule val temporary = TemporaryFolder()

    @Test
    fun storageFailurePreventsInitializerCreationAndSameRootRecoveryInitializesOnce() {
        val root = temporary.newFolder("core-no-backup")
        val marker = File(root, ANDROID_ENGINE_RUNTIME_MARKER).apply { mkdir() }
        val blocked = File(marker, "blocked").apply { writeText("retained marker blocker") }
        val retained = listOf(
            ".netpilot-mihomo-controller-key-v1",
            "netpilot-profile-example.pb",
            "netpilot-runtime-history.sqlite3-wal",
        ).associateWith { name ->
            File(root, name).apply { writeBytes(ByteArray(32) { it.toByte() }) }.readBytes()
        }
        var preparations = 0
        val bootstrap = AndroidApplicationStorageBootstrap {
            preparations++
            AndroidEngineFamilyMigration.migrate(it)
        }
        var factoryCount = 0
        var initializationCount = 0
        val runtime = AndroidProcessCoreRuntime<File>(
            prepareStorage = bootstrap::ensureReady,
        ) { directory ->
            assertEquals(root.canonicalFile, directory.canonicalFile)
            factoryCount++
            AndroidCoreInitialization { initializationCount++ }
        }

        assertFalse(bootstrap.prepareForApplication(root))
        assertThrows(AndroidApplicationStorageUnavailableException::class.java) {
            runtime.ensureInitialized(root)
        }
        assertEquals(0, factoryCount)
        assertEquals(0, initializationCount)
        retained.forEach { (name, bytes) -> assertArrayEquals(bytes, File(root, name).readBytes()) }
        assertEquals("retained marker blocker", blocked.readText())

        assertTrue(blocked.delete())
        assertTrue(marker.delete())
        runtime.ensureInitialized(root)
        runtime.ensureInitialized(root)

        assertEquals(3, preparations)
        assertEquals(1, factoryCount)
        assertEquals(1, initializationCount)
        assertEquals(
            AndroidEngineRuntimeMigrationIdentity.markerContent,
            marker.readText(),
        )
        retained.forEach { (name, bytes) -> assertArrayEquals(bytes, File(root, name).readBytes()) }
    }

    @Test
    fun activityAndServiceCallsShareOneProcessInitialization() {
        val createdFor = mutableListOf<String>()
        var initializationCount = 0
        val runtime = AndroidProcessCoreRuntime<String> { context ->
            createdFor += context
            AndroidCoreInitialization { initializationCount += 1 }
        }

        runtime.ensureInitialized("activity")
        runtime.ensureInitialized("vpn-service")

        assertEquals(listOf("activity"), createdFor)
        assertEquals(1, initializationCount)
    }

    @Test
    fun failedInitializationRetriesSameProcessOwner() {
        var factoryCount = 0
        var initializationCount = 0
        val runtime = AndroidProcessCoreRuntime<String> {
            factoryCount += 1
            AndroidCoreInitialization {
                initializationCount += 1
                if (initializationCount == 1) {
                    throw IllegalStateException("state unavailable")
                }
            }
        }

        val firstError = runCatching { runtime.ensureInitialized("vpn-service") }.exceptionOrNull()
        runtime.ensureInitialized("activity")

        assertEquals("state unavailable", firstError?.message)
        assertEquals(1, factoryCount)
        assertEquals(2, initializationCount)
    }

    @Test
    fun concurrentCallersInitializeExactlyOnce() {
        val callerCount = 16
        val ready = CountDownLatch(callerCount)
        val start = CountDownLatch(1)
        val finished = CountDownLatch(callerCount)
        val factoryCount = AtomicInteger()
        val initializationCount = AtomicInteger()
        val runtime = AndroidProcessCoreRuntime<String> {
            factoryCount.incrementAndGet()
            AndroidCoreInitialization {
                initializationCount.incrementAndGet()
                Thread.sleep(10)
            }
        }
        val executor = Executors.newFixedThreadPool(callerCount)

        repeat(callerCount) { index ->
            executor.execute {
                ready.countDown()
                start.await()
                runtime.ensureInitialized("caller-$index")
                finished.countDown()
            }
        }
        assertTrue("callers did not become ready", ready.await(5, TimeUnit.SECONDS))
        start.countDown()
        assertTrue("callers did not finish", finished.await(5, TimeUnit.SECONDS))
        executor.shutdownNow()

        assertEquals(1, factoryCount.get())
        assertEquals(1, initializationCount.get())
    }
}

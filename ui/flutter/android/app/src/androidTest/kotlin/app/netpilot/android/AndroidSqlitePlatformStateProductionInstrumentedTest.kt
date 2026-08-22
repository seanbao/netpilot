package app.netpilot.android

import android.content.Context
import android.content.ContextWrapper
import android.database.sqlite.SQLiteDatabase
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import java.io.File
import java.util.UUID
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotSame
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class AndroidSqlitePlatformStateProductionInstrumentedTest {
    private val context = InstrumentationRegistry.getInstrumentation().targetContext
    private val databaseName = "platform-state-owner-test-${UUID.randomUUID()}.db"
    private var owner: AndroidSqlitePlatformStateProductionOwner? = null

    @After
    fun closeOwnerAndDeleteDatabase() {
        owner?.close()
        owner = null
        SQLiteDatabase.deleteDatabase(
            AndroidSqlitePlatformStateStore.databaseFile(context, databaseName),
        )
        legacySessionFile().delete()
        context.getSharedPreferences(LEGACY_APP_PREFERENCES, Context.MODE_PRIVATE)
            .edit()
            .clear()
            .commit()
    }

    @Test
    fun activityAndServiceContextsShareOneApplicationOwnedSqliteComposition() {
        val bootstrapCalls = AtomicInteger()
        val candidate = candidate()
        val processOwner = newOwner(
            AndroidPlatformStateBootstrapFactory {
                bootstrapCalls.incrementAndGet()
                candidate
            },
        )

        val activity = processOwner.acquire(ContextWrapper(context))
        val service = processOwner.acquire(ContextWrapper(context))

        assertSame(activity, service)
        assertSame(activity.store, service.store)
        assertSame(context.applicationContext, activity.applicationContext)
        assertEquals(context.noBackupFilesDir.absoluteFile, activity.databaseFile.parentFile)
        assertEquals(databaseName, activity.databaseFile.name)
        assertTrue(activity.databaseFile.isFile)
        assertEquals(candidate.authority, activity.store.load())
        assertEquals(1, bootstrapCalls.get())
        assertEquals(
            AndroidPlatformStateBootstrapOutcome.FreshAuthority(
                candidate.authority,
                AndroidPlatformStateBootstrapProof.InstallCommitted,
            ),
            activity.bootstrapOutcome,
        )
    }

    @Test
    fun concurrentActivityAndServiceAcquisitionPublishesExactlyOneStore() {
        val bootstrapCalls = AtomicInteger()
        val processOwner = newOwner(
            AndroidPlatformStateBootstrapFactory {
                bootstrapCalls.incrementAndGet()
                candidate()
            },
        )
        val callers = 12
        val ready = CountDownLatch(callers)
        val start = CountDownLatch(1)
        val executor = Executors.newFixedThreadPool(callers)
        try {
            val futures = (0 until callers).map {
                executor.submit<AndroidSqlitePlatformStateComposition> {
                    ready.countDown()
                    start.await()
                    processOwner.acquire(ContextWrapper(context))
                }
            }
            assertTrue(ready.await(5, TimeUnit.SECONDS))
            start.countDown()
            val compositions = futures.map { it.get(10, TimeUnit.SECONDS) }

            assertTrue(compositions.all { it === compositions.first() })
            assertTrue(compositions.all { it.store === compositions.first().store })
            assertEquals(1, bootstrapCalls.get())
        } finally {
            executor.shutdownNow()
        }
    }

    @Test
    fun preExistingAuthorityWinsWithoutCreatingFreshIdentity() {
        val durable = candidate().authority
        AndroidSqlitePlatformStateStore.open(context, databaseName).use { store ->
            store.installIfAbsent(AndroidPlatformStateAuthorityInstall(durable))
        }
        val processOwner = newOwner(
            AndroidPlatformStateBootstrapFactory {
                error("existing SQLite authority must win before fresh identity creation")
            },
        )

        val composition = processOwner.acquire(ContextWrapper(context))

        assertEquals(
            AndroidPlatformStateBootstrapOutcome.ExistingAuthority(durable),
            composition.bootstrapOutcome,
        )
        assertEquals(durable, composition.store.load())
    }

    @Test
    fun schemaOnlyCrashWindowInstallsFreshAuthority() {
        AndroidSqlitePlatformStateStore.open(context, databaseName).use { store ->
            assertEquals(null, store.load())
        }
        val bootstrapCalls = AtomicInteger()
        val candidate = candidate()
        val processOwner = newOwner(
            AndroidPlatformStateBootstrapFactory {
                bootstrapCalls.incrementAndGet()
                candidate
            },
        )

        val composition = processOwner.acquire(context)

        assertEquals(1, bootstrapCalls.get())
        assertEquals(candidate.authority, composition.store.load())
        assertTrue(composition.bootstrapOutcome is AndroidPlatformStateBootstrapOutcome.FreshAuthority)
    }

    @Test
    fun obsoleteAtomicAndPreferenceFilesAreNeverReadOrDeleted() {
        val legacyBytes = "not-json-and-not-authority".toByteArray()
        assertTrue(legacySessionFile().writeBytesAndReport(legacyBytes))
        context.getSharedPreferences(LEGACY_APP_PREFERENCES, Context.MODE_PRIVATE)
            .edit()
            .putString("language", "legacy-language")
            .putBoolean("smart_routing", false)
            .putString("vpn_permission_request_journal_v1", "corrupt")
            .commit()
        val processOwner = newOwner(
            AndroidPlatformStateBootstrapFactory {
                AndroidPlatformStateFreshBootstrapFactory(
                    clock = { NOW },
                    lineageFactory = { HOST_LINEAGE },
                ).create()
            },
        )

        val authority = processOwner.acquire(context).store.load()!!

        assertEquals(AndroidPlatformPreferences("zh", true, 1), authority.preferences)
        assertEquals(legacyBytes.toList(), legacySessionFile().readBytes().toList())
        assertEquals(
            "legacy-language",
            context.getSharedPreferences(LEGACY_APP_PREFERENCES, Context.MODE_PRIVATE)
                .getString("language", null),
        )
    }

    @Test
    fun resetReopensTheExistingAuthorityAndCloseIsTerminal() {
        val processOwner = newOwner(AndroidPlatformStateBootstrapFactory { candidate() })
        val first = processOwner.acquire(context)
        val firstStore = first.store
        val durable = firstStore.load()

        processOwner.resetForTests()

        assertThrows(AndroidPlatformStateStoreException::class.java) { firstStore.load() }
        val second = processOwner.acquire(context)
        assertNotSame(first, second)
        assertNotSame(firstStore, second.store)
        assertEquals(AndroidPlatformStateBootstrapOutcome.ExistingAuthority(durable!!), second.bootstrapOutcome)
        assertEquals(durable, second.store.load())

        processOwner.close()

        assertThrows(AndroidPlatformStateStoreException::class.java) { second.store.load() }
        val closed = assertThrows(IllegalStateException::class.java) {
            processOwner.acquire(context)
        }
        assertTrue(closed.message.orEmpty().contains("owner is closed"))
    }

    private fun newOwner(
        bootstrapFactory: AndroidPlatformStateBootstrapFactory,
    ): AndroidSqlitePlatformStateProductionOwner =
        AndroidSqlitePlatformStateProductionOwner(
            databaseName = databaseName,
            bootstrapFactory = bootstrapFactory,
        ).also { owner = it }

    private fun candidate() = AndroidPlatformStateAuthorityInstall(
        AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
            AndroidPlatformStateEnvelope(
                hostStateVersion = AndroidHostStateVersion(HOST_LINEAGE, 1),
                tunnelSession = null,
                preferences = AndroidPlatformPreferences("zh", smartRouting = true, generation = 1),
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = NOW,
            ),
        ),
    )

    private fun legacySessionFile() =
        File(context.noBackupFilesDir, "netpilot-tunnel-session-v1.json")

    private fun File.writeBytesAndReport(bytes: ByteArray): Boolean {
        writeBytes(bytes)
        return isFile
    }

    private companion object {
        const val LEGACY_APP_PREFERENCES = "netpilot_app"
        const val NOW = 1_700_000_000_000L
        const val HOST_LINEAGE = "h1:0123456789abcdef0123456789abcdef"
    }
}

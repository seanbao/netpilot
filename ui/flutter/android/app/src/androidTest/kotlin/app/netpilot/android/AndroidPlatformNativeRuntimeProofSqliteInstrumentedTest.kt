package app.netpilot.android

import android.content.ContentValues
import android.database.sqlite.SQLiteDatabase
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class AndroidPlatformNativeRuntimeProofSqliteInstrumentedTest {
    private val context = InstrumentationRegistry.getInstrumentation().targetContext

    @Test
    fun generatedLegacyV3SchemaMatchesFrozenPreV4CanonicalContract() {
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val legacy = AndroidPlatformStateSqliteSchema.legacyV3CanonicalSQLForTest(canonical)
        val bytes = legacy.toByteArray(Charsets.UTF_8)

        assertEquals(43_024, bytes.size)
        assertEquals(
            "06355016f603af9e245a4122bdebe0fdbadc0a41efd435585f426e7aee330a9b",
            sha256(bytes).joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) },
        )
        assertFalse(legacy.contains("INTERNAL_RESTORE_NATIVE_RUNTIME"))
        assertTrue(
            legacy.contains(
                "OLD.lifecycle IN ('detached', 'retired') AND NEW.lifecycle = 'attached'",
            ),
        )
        assertFalse(legacy.contains("NEW.resource_revision = OLD.resource_revision + 2"))
    }

    @Test
    fun v1MigrationPreservesCompleteHostAuthorityAndInstallsStrictV5Ledger() {
        val fixture = claimedReloadAuthority()
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val legacy = AndroidPlatformStateSqliteSchema.legacyV1CanonicalSQLForTest(canonical)
        val db = SQLiteDatabase.create(null)
        try {
            db.execSQL("PRAGMA foreign_keys = ON")
            AndroidPlatformStateSqliteSchema.create(db, legacy)
            db.version = 1
            transaction(db) {
                insertLegacyAuthority(db, fixture.authority, fixture.artifactWrites)
            }

            transaction(db) {
                AndroidPlatformStateSqliteSchema.migrateV1ToV2(db, canonical)
                assertEquals(2, db.version)
                AndroidPlatformStateSqliteSchema.migrateV2ToV3(db, canonical)
                assertEquals(3, db.version)
                AndroidPlatformStateSqliteSchema.migrateV3ToV4(db, canonical)
                assertEquals(4, db.version)
                AndroidPlatformStateSqliteSchema.migrateV4ToV5(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV5ToV6(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV6ToV7(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV7ToV8(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV8ToV9(db, canonical)
                assertEquals(11, db.version)
                AndroidPlatformStateSqliteSchema.migrateV11ToV12(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV12ToV13(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV13ToV14(db, canonical)
            }
            assertEquals(AndroidPlatformStateSqliteSchema.DATABASE_VERSION, db.version)
            AndroidPlatformStateSqliteSchema.validate(db, canonical)

            val restored = AndroidPlatformStateAuthoritySqlRowCodec.decode(
                requireNotNull(AndroidPlatformStateAuthoritySqliteDataAccess(db).readRows()),
            )
            assertEquals(fixture.authority, restored)
            assertEquals(0L, count(db, "native_runtime_state"))
            assertEquals(0L, count(db, "native_runtime_receipts"))
            assertNull(
                scalarStringOrNull(
                    db,
                    "SELECT last_proof_native_runtime_fence_fingerprint " +
                        "FROM host_command_effects WHERE effect_id = '$RELOAD_EFFECT_ID'",
                ),
            )
        } finally {
            db.close()
        }
    }

    @Test
    fun v2MigrationPreservesCompleteAuthorityThroughV5() {
        val fixture = pendingPermissionAuthority()
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val legacy = AndroidPlatformStateSqliteSchema.legacyV2CanonicalSQLForTest(canonical)
        val db = SQLiteDatabase.create(null)
        try {
            db.execSQL("PRAGMA foreign_keys = ON")
            AndroidPlatformStateSqliteSchema.create(db, legacy)
            db.version = 2
            transaction(db) {
                insertLegacyAuthority(db, fixture.authority, fixture.artifactWrites)
            }

            transaction(db) {
                AndroidPlatformStateSqliteSchema.migrateV2ToV3(db, canonical)
                assertEquals(3, db.version)
                AndroidPlatformStateSqliteSchema.migrateV3ToV4(db, canonical)
                assertEquals(4, db.version)
                AndroidPlatformStateSqliteSchema.migrateV4ToV5(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV5ToV6(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV6ToV7(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV7ToV8(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV8ToV9(db, canonical)
                assertEquals(11, db.version)
                AndroidPlatformStateSqliteSchema.migrateV11ToV12(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV12ToV13(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV13ToV14(db, canonical)
            }
            assertEquals(AndroidPlatformStateSqliteSchema.DATABASE_VERSION, db.version)
            AndroidPlatformStateSqliteSchema.validate(db, canonical)

            val restored = AndroidPlatformStateAuthoritySqlRowCodec.decode(
                requireNotNull(AndroidPlatformStateAuthoritySqliteDataAccess(db).readRows()),
            )
            assertEquals(fixture.authority, restored)
            assertEquals(1L, count(db, "vpn_permission_requests"))
            assertTrue(
                requireNotNull(
                    scalarStringOrNull(
                        db,
                        "SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'tunnel_session'",
                    ),
                ).contains("runtime_applied_generation <= runtime_target_generation"),
            )
        } finally {
            db.close()
        }
    }

    @Test
    fun productionOpenHelperAtomicallyUpgradesAFileBackedV2Authority() {
        val fixture = claimedReloadAuthority()
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val legacy = AndroidPlatformStateSqliteSchema.legacyV2CanonicalSQLForTest(canonical)
        val databaseName = "netpilot-v2-migration-${System.nanoTime()}.db"
        val databaseFile = AndroidSqlitePlatformStateStore.databaseFile(context, databaseName)
        databaseFile.parentFile?.mkdirs()
        try {
            SQLiteDatabase.openOrCreateDatabase(databaseFile, null).use { db ->
                db.execSQL("PRAGMA foreign_keys = ON")
                AndroidPlatformStateSqliteSchema.create(db, legacy)
                db.version = 2
                transaction(db) {
                    insertLegacyAuthority(db, fixture.authority, fixture.artifactWrites)
                }
            }

            val store = AndroidSqlitePlatformStateStore.open(context, databaseName)
            try {
                assertEquals(fixture.authority, store.load())
            } finally {
                store.close()
            }

            SQLiteDatabase.openDatabase(
                databaseFile.absolutePath,
                null,
                SQLiteDatabase.OPEN_READONLY,
            ).use { upgraded ->
                assertEquals(AndroidPlatformStateSqliteSchema.DATABASE_VERSION, upgraded.version)
            }
        } finally {
            listOf("", "-wal", "-shm", "-journal").forEach { suffix ->
                requireNotNull(databaseFile.parentFile).resolve(databaseFile.name + suffix).delete()
            }
        }
    }

    @Test
    fun productionOpenHelperAtomicallyUpgradesAFileBackedV4Authority() {
        val fixture = claimedReloadAuthority()
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val legacy = AndroidPlatformStateSqliteSchema.legacyV4CanonicalSQLForTest(canonical)
        val databaseName = "netpilot-v4-migration-${System.nanoTime()}.db"
        val databaseFile = AndroidSqlitePlatformStateStore.databaseFile(context, databaseName)
        databaseFile.parentFile?.mkdirs()
        try {
            SQLiteDatabase.openOrCreateDatabase(databaseFile, null).use { db ->
                db.execSQL("PRAGMA foreign_keys = ON")
                AndroidPlatformStateSqliteSchema.create(db, legacy)
                db.version = 4
                transaction(db) {
                    insertLegacyAuthority(db, fixture.authority, fixture.artifactWrites)
                }
            }

            AndroidSqlitePlatformStateStore.open(context, databaseName).use { store ->
                assertEquals(fixture.authority, store.load())
            }
            SQLiteDatabase.openDatabase(
                databaseFile.absolutePath,
                null,
                SQLiteDatabase.OPEN_READONLY,
            ).use { upgraded ->
                assertEquals(AndroidPlatformStateSqliteSchema.DATABASE_VERSION, upgraded.version)
                assertEquals(
                    0L,
                    scalarLong(
                        upgraded,
                        "SELECT effect_history_floor_unix_ms FROM platform_meta WHERE singleton = 1",
                    ),
                )
            }
        } finally {
            listOf("", "-wal", "-shm", "-journal").forEach { suffix ->
                requireNotNull(databaseFile.parentFile).resolve(databaseFile.name + suffix).delete()
            }
        }
    }

    @Test
    fun v3MigrationPreservesComplexAuthorityAndOpenNativeReceiptExactly() {
        val fixture = claimedReloadAuthority()
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val legacy = AndroidPlatformStateSqliteSchema.legacyV3CanonicalSQLForTest(canonical)
        val db = SQLiteDatabase.create(null)
        try {
            db.execSQL("PRAGMA foreign_keys = ON")
            AndroidPlatformStateSqliteSchema.create(db, legacy)
            db.version = 3
            transaction(db) {
                insertLegacyAuthority(db, fixture.authority, fixture.artifactWrites)
            }
            val ready = AndroidPlatformNativeRuntimeDurableState(
                processEpoch = EPOCH,
                processStartedUnixMs = NOW + 20,
                serviceGeneration = SERVICE.serviceGeneration,
                lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
                resourceRevision = 6,
                activeReceiptKey = null,
                observedOwner = null,
                updatedUnixMs = NOW + 22,
                externalWitnessID = "migration:foreground",
            )
            val receipt = AndroidPlatformNativeRuntimeReceipt(
                key = AndroidPlatformNativeRuntimeReceiptKey.forClaim(
                    fixture.claim,
                    EPOCH,
                    SERVICE.serviceGeneration,
                ),
                phase = AndroidPlatformNativeRuntimeReceiptPhase.Registered,
                resourceRevision = ready.resourceRevision,
                recordedUnixMs = NOW + 23,
                externalWitnessID = "migration:registered",
            )
            transaction(db) { insertLegacyV3NativeRuntimeProof(db, ready, receipt) }

            assertEquals(3, db.version)
            assertEquals(
                0L,
                scalarLong(
                    db,
                    "SELECT count(*) FROM pragma_table_info('platform_meta') " +
                        "WHERE name = 'effect_history_floor_unix_ms'",
                ),
            )
            assertEquals(fixture.claim.effectID, scalarStringOrNull(db, "SELECT effect_id FROM native_runtime_receipts"))

            val retainedTables = listOf(
                "host_commands",
                "host_command_effects",
                "host_command_effect_manifests",
                "host_lifecycle_ownership",
                "native_runtime_state",
                "native_runtime_receipts",
            )
            val before = rawTableSnapshots(db, retainedTables)
            val checkpoints = mutableListOf<AndroidPlatformStateV4MigrationCheckpoint>()

            transaction(db) {
                AndroidPlatformStateSqliteSchema.migrateV3ToV4(db, canonical, checkpoints::add)
                AndroidPlatformStateSqliteSchema.migrateV4ToV5(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV5ToV6(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV6ToV7(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV7ToV8(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV8ToV9(db, canonical)
                assertEquals(11, db.version)
                AndroidPlatformStateSqliteSchema.migrateV11ToV12(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV12ToV13(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV13ToV14(db, canonical)
            }

            assertEquals(
                AndroidPlatformStateV4MigrationCheckpoint.entries,
                checkpoints,
            )
            assertEquals(AndroidPlatformStateSqliteSchema.DATABASE_VERSION, db.version)
            AndroidPlatformStateSqliteSchema.validate(db, canonical)
            assertEquals(before, rawTableSnapshots(db, retainedTables))
            assertEquals(
                fixture.authority,
                AndroidPlatformStateAuthoritySqlRowCodec.decode(
                    requireNotNull(AndroidPlatformStateAuthoritySqliteDataAccess(db).readRows()),
                ),
            )
            val migratedLedger = AndroidPlatformNativeRuntimeProofSqliteDataAccess(db)
            val retainedReceipt = requireNotNull(migratedLedger.readReceipt(receipt.key))
            assertEquals(receipt, retainedReceipt.receipt)
            assertEquals(receipt.recordedUnixMs, retainedReceipt.registeredUnixMs)
            assertEquals(ready, requireNotNull(migratedLedger.readRuntime()))
        } finally {
            db.close()
        }
    }

    @Test
    fun v3MigrationCheckpointFailuresRollbackSchemaVersionTempRowsAndAuthority() {
        val fixture = claimedReloadAuthority()
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val legacy = AndroidPlatformStateSqliteSchema.legacyV3CanonicalSQLForTest(canonical)

        AndroidPlatformStateV4MigrationCheckpoint.entries.forEach { injectedCheckpoint ->
            val db = SQLiteDatabase.create(null)
            try {
                db.execSQL("PRAGMA foreign_keys = ON")
                AndroidPlatformStateSqliteSchema.create(db, legacy)
                db.version = 3
                transaction(db) {
                    insertLegacyAuthority(db, fixture.authority, fixture.artifactWrites)
                }
                val retainedTables = listOf(
                    "host_commands",
                    "host_command_effects",
                    "host_command_effect_manifests",
                    "host_lifecycle_ownership",
                )
                val before = rawTableSnapshots(db, retainedTables)

                db.beginTransaction()
                val failure = runCatching {
                    AndroidPlatformStateSqliteSchema.migrateV3ToV4(db, canonical) { checkpoint ->
                        if (checkpoint == injectedCheckpoint) {
                            error("injected migration failure at $checkpoint")
                        }
                    }
                }.exceptionOrNull()
                assertTrue(failure is IllegalStateException)
                db.endTransaction()

                assertEquals(3, db.version)
                assertEquals(before, rawTableSnapshots(db, retainedTables))
                assertEquals(
                    0L,
                    scalarLong(
                        db,
                        "SELECT count(*) FROM sqlite_temp_master " +
                            "WHERE name LIKE 'netpilot_v3_%'",
                    ),
                )

                // A rolled-back database remains an exact, migratable v3 source rather than a
                // hybrid that merely happens to decode.
                transaction(db) {
                    AndroidPlatformStateSqliteSchema.migrateV3ToV4(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV4ToV5(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV5ToV6(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV6ToV7(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV7ToV8(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV8ToV9(db, canonical)
                    assertEquals(11, db.version)
                    AndroidPlatformStateSqliteSchema.migrateV11ToV12(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV12ToV13(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV13ToV14(db, canonical)
                }
                AndroidPlatformStateSqliteSchema.validate(db, canonical)
                assertEquals(before, rawTableSnapshots(db, retainedTables))
            } finally {
                db.close()
            }
        }
    }

    @Test
    fun v3MigrationRetainsExactCommandAndEffectCapacityBoundaries() {
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val legacy = AndroidPlatformStateSqliteSchema.legacyV3CanonicalSQLForTest(canonical)
        val db = SQLiteDatabase.create(null)
        try {
            db.execSQL("PRAGMA foreign_keys = ON")
            AndroidPlatformStateSqliteSchema.create(db, legacy)
            db.version = 3
            transaction(db) { insertFullV3HostHistory(db) }

            assertEquals(256L, count(db, "host_commands"))
            assertEquals(256L, count(db, "host_command_effect_manifests"))
            assertEquals(2_048L, count(db, "host_command_effects"))
            transaction(db) {
                AndroidPlatformStateSqliteSchema.migrateV3ToV4(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV4ToV5(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV5ToV6(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV6ToV7(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV7ToV8(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV8ToV9(db, canonical)
                assertEquals(11, db.version)
                AndroidPlatformStateSqliteSchema.migrateV11ToV12(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV12ToV13(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV13ToV14(db, canonical)
            }
            AndroidPlatformStateSqliteSchema.validate(db, canonical)
            assertEquals(256L, count(db, "host_commands"))
            assertEquals(256L, count(db, "host_command_effect_manifests"))
            assertEquals(2_048L, count(db, "host_command_effects"))
            assertEquals(
                "256|2048",
                scalarStringOrNull(
                    db,
                    "SELECT command_count || '|' || effect_count " +
                        "FROM host_history_cardinality WHERE singleton = 1",
                ),
            )

            val commandFailure = runCatching {
                insertCapacityCommand(db, 257)
            }.exceptionOrNull()
            assertTrue(commandFailure is android.database.sqlite.SQLiteException)
            assertTrue(requireNotNull(commandFailure?.message).contains("host command capacity exceeded"))

            val effectFailure = runCatching {
                insertCapacityEffect(db, commandIndex = 1, ordinal = 9, effectIndex = 2_049)
            }.exceptionOrNull()
            assertTrue(effectFailure is android.database.sqlite.SQLiteException)
            assertTrue(
                requireNotNull(effectFailure?.message).contains("host command effect capacity exceeded"),
            )
            assertEquals(256L, count(db, "host_commands"))
            assertEquals(2_048L, count(db, "host_command_effects"))
        } finally {
            db.close()
        }
    }

    @Test
    fun v4MigrationAddsZeroEffectFloorAndRetainsFullCapacityHistoryExactly() {
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val legacy = AndroidPlatformStateSqliteSchema.legacyV4CanonicalSQLForTest(canonical)
        assertFalse(legacy.contains("effect_history_floor_unix_ms"))
        assertFalse(legacy.contains("history_floor_insert_guard"))
        assertTrue(legacy.contains("INTERNAL_RESTORE_NATIVE_RUNTIME"))
        val db = SQLiteDatabase.create(null)
        try {
            db.execSQL("PRAGMA foreign_keys = ON")
            AndroidPlatformStateSqliteSchema.create(db, legacy)
            db.version = 4
            transaction(db) { insertFullV3HostHistory(db) }
            val retainedTables = listOf(
                "host_commands",
                "host_command_effects",
                "host_command_effect_manifests",
                "host_lifecycle_ownership",
            )
            val before = rawTableSnapshots(db, retainedTables)
            val checkpoints = mutableListOf<AndroidPlatformStateV5MigrationCheckpoint>()

            transaction(db) {
                AndroidPlatformStateSqliteSchema.migrateV4ToV5(db, canonical, checkpoints::add)
                AndroidPlatformStateSqliteSchema.migrateV5ToV6(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV6ToV7(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV7ToV8(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV8ToV9(db, canonical)
                assertEquals(11, db.version)
                AndroidPlatformStateSqliteSchema.migrateV11ToV12(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV12ToV13(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV13ToV14(db, canonical)
            }

            assertEquals(AndroidPlatformStateV5MigrationCheckpoint.entries, checkpoints)
            assertEquals(AndroidPlatformStateSqliteSchema.DATABASE_VERSION, db.version)
            AndroidPlatformStateSqliteSchema.validate(db, canonical)
            assertEquals(before, rawTableSnapshots(db, retainedTables))
            assertEquals(256L, count(db, "host_commands"))
            assertEquals(2_048L, count(db, "host_command_effects"))
            assertEquals(
                0L,
                scalarLong(
                    db,
                    "SELECT effect_history_floor_unix_ms FROM platform_meta WHERE singleton = 1",
                ),
            )
            assertEquals(0L, scalarLong(db, "SELECT count(*) FROM pragma_foreign_key_check"))
        } finally {
            db.close()
        }
    }

    @Test
    fun v4MigrationCheckpointFailuresRollbackExactSchemaVersionAndAuthority() {
        val fixture = claimedReloadAuthority()
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val legacy = AndroidPlatformStateSqliteSchema.legacyV4CanonicalSQLForTest(canonical)

        AndroidPlatformStateV5MigrationCheckpoint.entries.forEach { injectedCheckpoint ->
            val db = SQLiteDatabase.create(null)
            try {
                db.execSQL("PRAGMA foreign_keys = ON")
                AndroidPlatformStateSqliteSchema.create(db, legacy)
                db.version = 4
                transaction(db) {
                    insertLegacyAuthority(db, fixture.authority, fixture.artifactWrites)
                }
                val retainedTables = listOf(
                    "platform_meta",
                    "host_commands",
                    "host_command_effects",
                    "host_command_effect_manifests",
                    "host_lifecycle_ownership",
                )
                val before = rawTableSnapshots(db, retainedTables)

                db.beginTransaction()
                val failure = runCatching {
                    AndroidPlatformStateSqliteSchema.migrateV4ToV5(db, canonical) { checkpoint ->
                        if (checkpoint == injectedCheckpoint) {
                            error("injected migration failure at $checkpoint")
                        }
                    }
                }.exceptionOrNull()
                assertTrue(failure is IllegalStateException)
                db.endTransaction()

                assertEquals(4, db.version)
                assertEquals(before, rawTableSnapshots(db, retainedTables))
                assertEquals(
                    0L,
                    scalarLong(
                        db,
                        "SELECT count(*) FROM pragma_table_info('platform_meta') " +
                            "WHERE name = 'effect_history_floor_unix_ms'",
                    ),
                )
                assertEquals(
                    0L,
                    scalarLong(
                        db,
                        "SELECT count(*) FROM sqlite_master WHERE name LIKE '%history_floor%'",
                    ),
                )

                transaction(db) {
                    AndroidPlatformStateSqliteSchema.migrateV4ToV5(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV5ToV6(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV6ToV7(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV7ToV8(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV8ToV9(db, canonical)
                    assertEquals(11, db.version)
                    AndroidPlatformStateSqliteSchema.migrateV11ToV12(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV12ToV13(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV13ToV14(db, canonical)
                }
                AndroidPlatformStateSqliteSchema.validate(db, canonical)
                assertEquals(
                    fixture.authority,
                    AndroidPlatformStateAuthoritySqlRowCodec.decode(
                        requireNotNull(AndroidPlatformStateAuthoritySqliteDataAccess(db).readRows()),
                    ),
                )
            } finally {
                db.close()
            }
        }
    }

    @Test
    fun v5MigrationWidensAllSnapshotOperationChecksAndRetainsMutationCommand() {
        val fixture = claimedReloadAuthority()
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val legacy = AndroidPlatformStateSqliteSchema.legacyV5CanonicalSQLForTest(canonical)
        val db = SQLiteDatabase.create(null)
        try {
            db.execSQL("PRAGMA foreign_keys = ON")
            AndroidPlatformStateSqliteSchema.create(db, legacy)
            db.version = 5
            transaction(db) {
                AndroidPlatformStateAuthoritySqliteDataAccess(db).insertInitial(
                    AndroidPlatformStateAuthoritySqlRowCodec.encode(fixture.authority),
                    fixture.artifactWrites,
                )
                insertTerminalMutationCommand(db)
            }
            val retained = rawTableSnapshots(
                db,
                listOf(
                    "host_commands",
                    "host_command_effects",
                    "host_command_effect_manifests",
                    "host_lifecycle_ownership",
                ),
            )
            val checkpoints = mutableListOf<AndroidPlatformStateV6MigrationCheckpoint>()

            transaction(db) {
                AndroidPlatformStateSqliteSchema.migrateV5ToV6(db, canonical, checkpoints::add)
                assertEquals(6, db.version)
                AndroidPlatformStateSqliteSchema.migrateV6ToV7(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV7ToV8(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV8ToV9(db, canonical)
                assertEquals(11, db.version)
                AndroidPlatformStateSqliteSchema.migrateV11ToV12(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV12ToV13(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV13ToV14(db, canonical)
            }

            assertEquals(AndroidPlatformStateV6MigrationCheckpoint.entries, checkpoints)
            assertEquals(AndroidPlatformStateSqliteSchema.DATABASE_VERSION, db.version)
            AndroidPlatformStateSqliteSchema.validate(db, canonical)
            assertEquals(
                retained,
                rawTableSnapshots(
                    db,
                    listOf(
                        "host_commands",
                        "host_command_effects",
                        "host_command_effect_manifests",
                        "host_lifecycle_ownership",
                    ),
                ),
            )
            assertEquals(
                AndroidHostCommandOperation.ReconcileCoreRuntimeMutation.protoSymbol,
                scalarStringOrNull(
                    db,
                    "SELECT operation FROM host_commands WHERE logical_id = '$V5_MUTATION_ID'",
                ),
            )
            listOf("host_commands", "host_command_effects", "host_command_effect_manifests")
                .forEach { table ->
                    assertTrue(
                        requireNotNull(
                            scalarStringOrNull(
                                db,
                                "SELECT sql FROM sqlite_master WHERE type = 'table' AND name = '$table'",
                            ),
                        ).contains("INTERNAL_RECONCILE_CORE_RUNTIME_SNAPSHOT"),
                    )
                }
        } finally {
            db.close()
        }
    }

    @Test
    fun v5MigrationCheckpointFailuresRollbackExactV5SchemaAndRows() {
        val fixture = claimedReloadAuthority()
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val legacy = AndroidPlatformStateSqliteSchema.legacyV5CanonicalSQLForTest(canonical)
        AndroidPlatformStateV6MigrationCheckpoint.entries.forEach { injected ->
            val db = SQLiteDatabase.create(null)
            try {
                db.execSQL("PRAGMA foreign_keys = ON")
                AndroidPlatformStateSqliteSchema.create(db, legacy)
                db.version = 5
                transaction(db) {
                    AndroidPlatformStateAuthoritySqliteDataAccess(db).insertInitial(
                        AndroidPlatformStateAuthoritySqlRowCodec.encode(fixture.authority),
                        fixture.artifactWrites,
                    )
                    insertTerminalMutationCommand(db)
                }
                val tables = listOf(
                    "host_commands",
                    "host_command_effects",
                    "host_command_effect_manifests",
                    "host_lifecycle_ownership",
                )
                val before = rawTableSnapshots(db, tables)

                db.beginTransaction()
                val failure = runCatching {
                    AndroidPlatformStateSqliteSchema.migrateV5ToV6(db, canonical) { checkpoint ->
                        if (checkpoint == injected) error("injected v6 migration failure at $checkpoint")
                    }
                }.exceptionOrNull()
                assertTrue(failure is IllegalStateException)
                db.endTransaction()

                assertEquals(5, db.version)
                assertEquals(before, rawTableSnapshots(db, tables))
                assertEquals(
                    0L,
                    scalarLong(
                        db,
                        "SELECT count(*) FROM sqlite_temp_master WHERE name LIKE 'netpilot_v5_%'",
                    ),
                )
                assertFalse(
                    requireNotNull(
                        scalarStringOrNull(
                            db,
                            "SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'host_commands'",
                        ),
                    ).contains("INTERNAL_RECONCILE_CORE_RUNTIME_SNAPSHOT"),
                )
            } finally {
                db.close()
            }
        }
    }

    @Test
    fun v6MigrationSeedsExactCardinalityAndReplacesOnlyCapacityGuards() {
        val fixture = claimedReloadAuthority()
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val legacy = AndroidPlatformStateSqliteSchema.legacyV6CanonicalSQLForTest(canonical)
        assertFalse(legacy.contains("host_history_cardinality"))
        assertTrue(
            legacy.contains(
                "CREATE TRIGGER host_commands_capacity BEFORE INSERT ON host_commands " +
                    "WHEN (SELECT count(*) FROM host_commands) >= 256",
            ),
        )
        assertTrue(
            legacy.contains(
                "CREATE TRIGGER host_command_effects_capacity BEFORE INSERT ON " +
                    "host_command_effects WHEN (SELECT count(*) FROM host_command_effects) >= 2048",
            ),
        )
        val db = SQLiteDatabase.create(null)
        try {
            db.execSQL("PRAGMA foreign_keys = ON")
            AndroidPlatformStateSqliteSchema.create(db, legacy)
            db.version = 6
            transaction(db) {
                AndroidPlatformStateAuthoritySqliteDataAccess(db).insertInitial(
                    AndroidPlatformStateAuthoritySqlRowCodec.encode(fixture.authority),
                    fixture.artifactWrites,
                )
                insertTerminalMutationCommand(db)
            }
            val retainedTables = listOf(
                "platform_meta",
                "host_commands",
                "host_command_effects",
                "host_command_effect_manifests",
                "host_lifecycle_ownership",
            )
            val before = rawTableSnapshots(db, retainedTables)
            val checkpoints = mutableListOf<AndroidPlatformStateV7MigrationCheckpoint>()

            transaction(db) {
                AndroidPlatformStateSqliteSchema.migrateV6ToV7(db, canonical, checkpoints::add)
                assertEquals(7, db.version)
                AndroidPlatformStateSqliteSchema.migrateV7ToV8(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV8ToV9(db, canonical)
                assertEquals(11, db.version)
                AndroidPlatformStateSqliteSchema.migrateV11ToV12(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV12ToV13(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV13ToV14(db, canonical)
            }

            assertEquals(AndroidPlatformStateV7MigrationCheckpoint.entries, checkpoints)
            assertEquals(AndroidPlatformStateSqliteSchema.DATABASE_VERSION, db.version)
            AndroidPlatformStateSqliteSchema.validate(db, canonical)
            assertEquals(before, rawTableSnapshots(db, retainedTables))
            assertEquals(
                "${count(db, "host_commands")}|${count(db, "host_command_effects")}",
                scalarStringOrNull(
                    db,
                    "SELECT command_count || '|' || effect_count " +
                        "FROM host_history_cardinality WHERE singleton = 1",
                ),
            )
            listOf("host_commands_capacity", "host_command_effects_capacity").forEach { name ->
                val sql = requireNotNull(
                    scalarStringOrNull(
                        db,
                        "SELECT lower(sql) FROM sqlite_master " +
                            "WHERE type = 'trigger' AND name = '$name'",
                    ),
                )
                assertFalse(sql.contains("count(*)"))
                assertTrue(sql.contains("host_history_cardinality"))
            }
        } finally {
            db.close()
        }
    }

    @Test
    fun v6MigrationCheckpointFailuresRollbackExactV6SchemaAndRows() {
        val fixture = claimedReloadAuthority()
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val legacy = AndroidPlatformStateSqliteSchema.legacyV6CanonicalSQLForTest(canonical)
        AndroidPlatformStateV7MigrationCheckpoint.entries.forEach { injected ->
            val db = SQLiteDatabase.create(null)
            try {
                db.execSQL("PRAGMA foreign_keys = ON")
                AndroidPlatformStateSqliteSchema.create(db, legacy)
                db.version = 6
                transaction(db) {
                    AndroidPlatformStateAuthoritySqliteDataAccess(db).insertInitial(
                        AndroidPlatformStateAuthoritySqlRowCodec.encode(fixture.authority),
                        fixture.artifactWrites,
                    )
                }
                val retainedTables = listOf(
                    "platform_meta",
                    "host_commands",
                    "host_command_effects",
                    "host_command_effect_manifests",
                    "host_lifecycle_ownership",
                )
                val before = rawTableSnapshots(db, retainedTables)

                db.beginTransaction()
                val failure = runCatching {
                    AndroidPlatformStateSqliteSchema.migrateV6ToV7(db, canonical) { checkpoint ->
                        if (checkpoint == injected) error("injected v7 migration failure at $checkpoint")
                    }
                }.exceptionOrNull()
                assertTrue(failure is IllegalStateException)
                db.endTransaction()

                assertEquals(6, db.version)
                assertEquals(before, rawTableSnapshots(db, retainedTables))
                assertEquals(
                    0L,
                    scalarLong(
                        db,
                        "SELECT count(*) FROM sqlite_master " +
                            "WHERE type = 'table' AND name = 'host_history_cardinality'",
                    ),
                )
                listOf("host_commands_capacity", "host_command_effects_capacity").forEach { name ->
                    assertTrue(
                        requireNotNull(
                            scalarStringOrNull(
                                db,
                                "SELECT lower(sql) FROM sqlite_master " +
                                    "WHERE type = 'trigger' AND name = '$name'",
                            ),
                        ).contains("count(*)"),
                    )
                }

                transaction(db) {
                    AndroidPlatformStateSqliteSchema.migrateV6ToV7(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV7ToV8(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV8ToV9(db, canonical)
                    assertEquals(11, db.version)
                    AndroidPlatformStateSqliteSchema.migrateV11ToV12(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV12ToV13(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV13ToV14(db, canonical)
                }
                AndroidPlatformStateSqliteSchema.validate(db, canonical)
                assertEquals(before, rawTableSnapshots(db, retainedTables))
            } finally {
                db.close()
            }
        }
    }

    @Test
    fun v7MigrationWidensOnlyOwnerFreeStopReceiptClaimGuard() {
        val fixture = claimedStopAuthority()
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val legacy = AndroidPlatformStateSqliteSchema.legacyV7CanonicalSQLForTest(canonical)
        assertFalse(legacy.contains("runtime.resource_revision + 2 = NEW.resource_revision"))
        val db = SQLiteDatabase.create(null)
        try {
            db.execSQL("PRAGMA foreign_keys = ON")
            AndroidPlatformStateSqliteSchema.create(db, legacy)
            db.version = 7
            transaction(db) {
                AndroidPlatformStateAuthoritySqliteDataAccess(db).insertInitial(
                    AndroidPlatformStateAuthoritySqlRowCodec.encode(fixture.authority),
                    fixture.artifactWrites,
                )
                sealLegacyHostMutationWitness(db)
            }
            val retainedTables = listOf(
                "platform_meta",
                "host_commands",
                "host_command_effects",
                "host_command_effect_manifests",
                "host_lifecycle_ownership",
            )
            val before = rawTableSnapshots(db, retainedTables)
            val checkpoints = mutableListOf<AndroidPlatformStateV8MigrationCheckpoint>()

            transaction(db) {
                AndroidPlatformStateSqliteSchema.migrateV7ToV8(
                    db,
                    canonical,
                    checkpoints::add,
                )
            }

            assertEquals(AndroidPlatformStateV8MigrationCheckpoint.entries, checkpoints)
            assertEquals(8, db.version)
            assertEquals(before, rawTableSnapshots(db, retainedTables))
            val v8Guard = requireNotNull(
                scalarStringOrNull(
                    db,
                    "SELECT sql FROM sqlite_master WHERE type = 'trigger' " +
                        "AND name = 'native_runtime_receipts_claim_guard'",
                ),
            )
            assertTrue(v8Guard.contains("runtime.resource_revision + 2 = NEW.resource_revision"))
            assertTrue(v8Guard.contains("runtime.process_epoch = NEW.process_epoch"))

            transaction(db) {
                AndroidPlatformStateSqliteSchema.migrateV8ToV9(db, canonical)
                assertEquals(11, db.version)
                AndroidPlatformStateSqliteSchema.migrateV11ToV12(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV12ToV13(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV13ToV14(db, canonical)
            }
            assertEquals(AndroidPlatformStateSqliteSchema.DATABASE_VERSION, db.version)
            AndroidPlatformStateSqliteSchema.validate(db, canonical)
            assertEquals(before, rawTableSnapshots(db, retainedTables))
        } finally {
            db.close()
        }
    }

    @Test
    fun v7MigrationCheckpointFailuresRollbackExactV7GuardAndRows() {
        val fixture = claimedStopAuthority()
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val legacy = AndroidPlatformStateSqliteSchema.legacyV7CanonicalSQLForTest(canonical)
        AndroidPlatformStateV8MigrationCheckpoint.entries.forEach { injected ->
            val db = SQLiteDatabase.create(null)
            try {
                db.execSQL("PRAGMA foreign_keys = ON")
                AndroidPlatformStateSqliteSchema.create(db, legacy)
                db.version = 7
                transaction(db) {
                    AndroidPlatformStateAuthoritySqliteDataAccess(db).insertInitial(
                        AndroidPlatformStateAuthoritySqlRowCodec.encode(fixture.authority),
                        fixture.artifactWrites,
                    )
                    sealLegacyHostMutationWitness(db)
                }
                val retainedTables = listOf(
                    "platform_meta",
                    "host_commands",
                    "host_command_effects",
                    "host_command_effect_manifests",
                    "host_lifecycle_ownership",
                )
                val before = rawTableSnapshots(db, retainedTables)
                val legacyGuard = scalarStringOrNull(
                    db,
                    "SELECT sql FROM sqlite_master WHERE type = 'trigger' " +
                        "AND name = 'native_runtime_receipts_claim_guard'",
                )

                db.beginTransaction()
                val failure = runCatching {
                    AndroidPlatformStateSqliteSchema.migrateV7ToV8(db, canonical) { checkpoint ->
                        if (checkpoint == injected) {
                            error("injected v8 migration failure at $checkpoint")
                        }
                    }
                }.exceptionOrNull()
                assertTrue(failure is IllegalStateException)
                db.endTransaction()

                assertEquals(7, db.version)
                assertEquals(before, rawTableSnapshots(db, retainedTables))
                assertEquals(
                    legacyGuard,
                    scalarStringOrNull(
                        db,
                        "SELECT sql FROM sqlite_master WHERE type = 'trigger' " +
                            "AND name = 'native_runtime_receipts_claim_guard'",
                    ),
                )

                transaction(db) {
                    AndroidPlatformStateSqliteSchema.migrateV7ToV8(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV8ToV9(db, canonical)
                    assertEquals(11, db.version)
                    AndroidPlatformStateSqliteSchema.migrateV11ToV12(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV12ToV13(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV13ToV14(db, canonical)
                }
                AndroidPlatformStateSqliteSchema.validate(db, canonical)
                assertEquals(before, rawTableSnapshots(db, retainedTables))
            } finally {
                db.close()
            }
        }
    }

    @Test
    fun v8MigrationWidensOnlyOwnerFreeStopReceiptClaimGuardAcrossProcessEpochs() {
        val fixture = claimedStopAuthority()
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val legacy = AndroidPlatformStateSqliteSchema.legacyV8CanonicalSQLForTest(canonical)
        assertTrue(legacy.contains("runtime.process_epoch = NEW.process_epoch"))
        val db = SQLiteDatabase.create(null)
        try {
            db.execSQL("PRAGMA foreign_keys = ON")
            AndroidPlatformStateSqliteSchema.create(db, legacy)
            db.version = 8
            transaction(db) {
                AndroidPlatformStateAuthoritySqliteDataAccess(db).insertInitial(
                    AndroidPlatformStateAuthoritySqlRowCodec.encode(fixture.authority),
                    fixture.artifactWrites,
                )
                sealLegacyHostMutationWitness(db)
            }
            val retainedTables = listOf(
                "platform_meta",
                "host_commands",
                "host_command_effects",
                "host_command_effect_manifests",
                "host_lifecycle_ownership",
            )
            val before = rawTableSnapshots(db, retainedTables)
            val checkpoints = mutableListOf<AndroidPlatformStateV9MigrationCheckpoint>()

            transaction(db) {
                AndroidPlatformStateSqliteSchema.migrateV8ToV9(
                    db,
                    canonical,
                    checkpoints::add,
                )
            }

            assertEquals(AndroidPlatformStateV9MigrationCheckpoint.entries, checkpoints)
			transaction(db) {
				AndroidPlatformStateSqliteSchema.migrateV9ToV10(db, canonical)
			}
            assertEquals(10, db.version)
            val v11Checkpoints = mutableListOf<AndroidPlatformStateV11MigrationCheckpoint>()
            transaction(db) {
                AndroidPlatformStateSqliteSchema.migrateV10ToV11(
                    db,
                    canonical,
                    v11Checkpoints::add,
                )
            }
            assertEquals(AndroidPlatformStateV11MigrationCheckpoint.entries, v11Checkpoints)
            assertEquals(11, db.version)
            transaction(db) {
                AndroidPlatformStateSqliteSchema.migrateV11ToV12(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV12ToV13(db, canonical)
                AndroidPlatformStateSqliteSchema.migrateV13ToV14(db, canonical)
            }
            assertEquals(AndroidPlatformStateSqliteSchema.DATABASE_VERSION, db.version)
            AndroidPlatformStateSqliteSchema.validate(db, canonical)
            assertEquals(
                0L,
                scalarLong(
                    db,
                    "SELECT quick_settings_hint_acknowledged " +
                        "FROM platform_preferences WHERE singleton = 1",
                ),
            )
            assertEquals(before, rawTableSnapshots(db, retainedTables))
            val guard = requireNotNull(
                scalarStringOrNull(
                    db,
                    "SELECT sql FROM sqlite_master WHERE type = 'trigger' " +
                        "AND name = 'native_runtime_receipts_claim_guard'",
                ),
            )
            assertTrue(guard.contains("runtime.resource_revision + 2 = NEW.resource_revision"))
            assertFalse(guard.contains("runtime.process_epoch = NEW.process_epoch"))
        } finally {
            db.close()
        }
    }

    @Test
    fun v8MigrationCheckpointFailuresRollbackExactV8GuardAndRows() {
        val fixture = claimedStopAuthority()
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val legacy = AndroidPlatformStateSqliteSchema.legacyV8CanonicalSQLForTest(canonical)
        AndroidPlatformStateV9MigrationCheckpoint.entries.forEach { injected ->
            val db = SQLiteDatabase.create(null)
            try {
                db.execSQL("PRAGMA foreign_keys = ON")
                AndroidPlatformStateSqliteSchema.create(db, legacy)
                db.version = 8
                transaction(db) {
                    AndroidPlatformStateAuthoritySqliteDataAccess(db).insertInitial(
                        AndroidPlatformStateAuthoritySqlRowCodec.encode(fixture.authority),
                        fixture.artifactWrites,
                    )
                    sealLegacyHostMutationWitness(db)
                }
                val retainedTables = listOf(
                    "platform_meta",
                    "host_commands",
                    "host_command_effects",
                    "host_command_effect_manifests",
                    "host_lifecycle_ownership",
                )
                val before = rawTableSnapshots(db, retainedTables)
                val legacyGuard = scalarStringOrNull(
                    db,
                    "SELECT sql FROM sqlite_master WHERE type = 'trigger' " +
                        "AND name = 'native_runtime_receipts_claim_guard'",
                )

                db.beginTransaction()
                val failure = runCatching {
                    AndroidPlatformStateSqliteSchema.migrateV8ToV9(db, canonical) { checkpoint ->
                        if (checkpoint == injected) {
                            error("injected v9 migration failure at $checkpoint")
                        }
                    }
                }.exceptionOrNull()
                assertTrue(failure is IllegalStateException)
                db.endTransaction()

                assertEquals(8, db.version)
                assertEquals(before, rawTableSnapshots(db, retainedTables))
                assertEquals(
                    legacyGuard,
                    scalarStringOrNull(
                        db,
                        "SELECT sql FROM sqlite_master WHERE type = 'trigger' " +
                            "AND name = 'native_runtime_receipts_claim_guard'",
                    ),
                )

                transaction(db) {
                    AndroidPlatformStateSqliteSchema.migrateV8ToV9(db, canonical)
                    assertEquals(11, db.version)
                    AndroidPlatformStateSqliteSchema.migrateV11ToV12(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV12ToV13(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV13ToV14(db, canonical)
                }
                AndroidPlatformStateSqliteSchema.validate(db, canonical)
                assertEquals(before, rawTableSnapshots(db, retainedTables))
            } finally {
                db.close()
            }
        }
    }

    @Test
    fun productionOpenHelperAtomicallyUpgradesAFileBackedV6Authority() {
        val fixture = claimedReloadAuthority()
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val legacy = AndroidPlatformStateSqliteSchema.legacyV6CanonicalSQLForTest(canonical)
        val databaseName = "netpilot-v6-migration-${System.nanoTime()}.db"
        val databaseFile = AndroidSqlitePlatformStateStore.databaseFile(context, databaseName)
        databaseFile.parentFile?.mkdirs()
        try {
            SQLiteDatabase.openOrCreateDatabase(databaseFile, null).use { db ->
                db.execSQL("PRAGMA foreign_keys = ON")
                AndroidPlatformStateSqliteSchema.create(db, legacy)
                db.version = 6
                transaction(db) {
                    AndroidPlatformStateAuthoritySqliteDataAccess(db).insertInitial(
                        AndroidPlatformStateAuthoritySqlRowCodec.encode(fixture.authority),
                        fixture.artifactWrites,
                    )
                }
            }

            AndroidSqlitePlatformStateStore.open(context, databaseName).use { store ->
                assertEquals(fixture.authority, store.load())
            }
            SQLiteDatabase.openDatabase(
                databaseFile.absolutePath,
                null,
                SQLiteDatabase.OPEN_READONLY,
            ).use { upgraded ->
                assertEquals(AndroidPlatformStateSqliteSchema.DATABASE_VERSION, upgraded.version)
                assertEquals(
                    "${count(upgraded, "host_commands")}|${count(upgraded, "host_command_effects")}",
                    scalarStringOrNull(
                        upgraded,
                        "SELECT command_count || '|' || effect_count " +
                            "FROM host_history_cardinality WHERE singleton = 1",
                    ),
                )
            }
        } finally {
            listOf("", "-wal", "-shm", "-journal").forEach { suffix ->
                requireNotNull(databaseFile.parentFile).resolve(databaseFile.name + suffix).delete()
            }
        }
    }

    @Test
    fun productionOpenHelperAtomicallyUpgradesAFileBackedV10Authority() {
        val fixture = claimedReloadAuthority()
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val legacyV9 = AndroidPlatformStateSqliteSchema.legacyV9CanonicalSQLForTest(canonical)
        val databaseName = "netpilot-v10-migration-${System.nanoTime()}.db"
        val databaseFile = AndroidSqlitePlatformStateStore.databaseFile(context, databaseName)
        databaseFile.parentFile?.mkdirs()
        try {
            SQLiteDatabase.openOrCreateDatabase(databaseFile, null).use { db ->
                db.execSQL("PRAGMA foreign_keys = ON")
                AndroidPlatformStateSqliteSchema.create(db, legacyV9)
                db.version = 9
                transaction(db) {
                    AndroidPlatformStateAuthoritySqliteDataAccess(db).insertInitial(
                        AndroidPlatformStateAuthoritySqlRowCodec.encode(fixture.authority),
                        fixture.artifactWrites,
                    )
                    sealLegacyHostMutationWitness(db)
                    AndroidPlatformStateSqliteSchema.migrateV9ToV10(db, canonical)
                }
                assertEquals(10, db.version)
            }

            AndroidSqlitePlatformStateStore.open(context, databaseName).use { store ->
                val restored = requireNotNull(store.load())
                assertEquals(fixture.authority, restored)
                assertFalse(
                    requireNotNull(restored.preferences).quickSettingsHintAcknowledged,
                )
            }
            SQLiteDatabase.openDatabase(
                databaseFile.absolutePath,
                null,
                SQLiteDatabase.OPEN_READONLY,
            ).use { upgraded ->
                assertEquals(AndroidPlatformStateSqliteSchema.DATABASE_VERSION, upgraded.version)
                assertEquals(
                    0L,
                    scalarLong(
                        upgraded,
                        "SELECT quick_settings_hint_acknowledged " +
                            "FROM platform_preferences WHERE singleton = 1",
                    ),
                )
            }
        } finally {
            listOf("", "-wal", "-shm", "-journal").forEach { suffix ->
                requireNotNull(databaseFile.parentFile).resolve(databaseFile.name + suffix).delete()
            }
        }
    }

    @Test
    fun v10MigrationCheckpointFailuresRollbackTheAcknowledgementColumnAndRows() {
        val fixture = claimedReloadAuthority()
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val legacyV9 = AndroidPlatformStateSqliteSchema.legacyV9CanonicalSQLForTest(canonical)
        AndroidPlatformStateV11MigrationCheckpoint.entries.forEach { injected ->
            val db = SQLiteDatabase.create(null)
            try {
                db.execSQL("PRAGMA foreign_keys = ON")
                AndroidPlatformStateSqliteSchema.create(db, legacyV9)
                db.version = 9
                transaction(db) {
                    AndroidPlatformStateAuthoritySqliteDataAccess(db).insertInitial(
                        AndroidPlatformStateAuthoritySqlRowCodec.encode(fixture.authority),
                        fixture.artifactWrites,
                    )
                    sealLegacyHostMutationWitness(db)
                    AndroidPlatformStateSqliteSchema.migrateV9ToV10(db, canonical)
                }
                val retained = rawTableSnapshots(
                    db,
                    listOf("platform_meta", "platform_preferences", "routing_policy_handoff"),
                )

                db.beginTransaction()
                val failure = runCatching {
                    AndroidPlatformStateSqliteSchema.migrateV10ToV11(
                        db,
                        canonical,
                    ) { checkpoint ->
                        if (checkpoint == injected) {
                            error("injected v11 migration failure at $checkpoint")
                        }
                    }
                }.exceptionOrNull()
                assertTrue(failure is IllegalStateException)
                db.endTransaction()

                assertEquals(10, db.version)
                assertEquals(retained, rawTableSnapshots(db, retained.keys.toList()))
                assertEquals(
                    0L,
                    scalarLong(
                        db,
                        "SELECT count(*) FROM pragma_table_info('platform_preferences') " +
                            "WHERE name = 'quick_settings_hint_acknowledged'",
                    ),
                )

                transaction(db) {
                    AndroidPlatformStateSqliteSchema.migrateV10ToV11(db, canonical)
                }
                assertEquals(11, db.version)
                transaction(db) {
                    AndroidPlatformStateSqliteSchema.migrateV11ToV12(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV12ToV13(db, canonical)
                    AndroidPlatformStateSqliteSchema.migrateV13ToV14(db, canonical)
                }
                AndroidPlatformStateSqliteSchema.validate(db, canonical)
                assertEquals(
                    "zh-CN|1|1|0",
                    scalarStringOrNull(
                        db,
                        "SELECT language_tag || '|' || smart_routing || '|' || " +
                            "generation || '|' || quick_settings_hint_acknowledged " +
                            "FROM platform_preferences WHERE singleton = 1",
                    ),
                )
            } finally {
                db.close()
            }
        }
    }

    @Test
    fun productionOpenHelperAtomicallyUpgradesAndReopensFileBackedV3RetiredRuntime() {
        val fixture = claimedReloadAuthority()
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val legacy = AndroidPlatformStateSqliteSchema.legacyV3CanonicalSQLForTest(canonical)
        val databaseName = "netpilot-v3-migration-${System.nanoTime()}.db"
        val databaseFile = AndroidSqlitePlatformStateStore.databaseFile(context, databaseName)
        databaseFile.parentFile?.mkdirs()
        try {
            SQLiteDatabase.openOrCreateDatabase(databaseFile, null).use { db ->
                db.execSQL("PRAGMA foreign_keys = ON")
                AndroidPlatformStateSqliteSchema.create(db, legacy)
                db.version = 3
                transaction(db) {
                    insertLegacyAuthority(db, fixture.authority, fixture.artifactWrites)
                }
                val ledger = AndroidPlatformNativeRuntimeProofSqliteDataAccess(db)
                val activated = transaction(db) {
                    ledger.activateProcess(EPOCH, NOW + 20, "file-migration:process")
                }.state
                val attached = applied(
                    transaction(db) {
                        ledger.attachService(
                            SERVICE,
                            activated.resourceRevision,
                            NOW + 21,
                            "file-migration:attached",
                        )
                    },
                )
                applied(
                    transaction(db) {
                        ledger.retireService(
                            SERVICE,
                            attached.resourceRevision,
                            NOW + 22,
                            "file-migration:retired",
                            "physical cleanup pending",
                        )
                    },
                )
            }

            val store = AndroidSqlitePlatformStateStore.open(context, databaseName)
            val detached = try {
                assertEquals(fixture.authority, store.load())
                val retired = requireNotNull(store.readRuntime())
                assertEquals(AndroidPlatformNativeRuntimeDurableLifecycle.Retired, retired.lifecycle)
                applied(
                    store.confirmRetiredResourcesAbandoned(
                        SERVICE,
                        retired.resourceRevision,
                        NOW + 23,
                        "file-migration:resources-abandoned",
                    ),
                )
            } finally {
                store.close()
            }

            AndroidSqlitePlatformStateStore.open(context, databaseName).use { reopened ->
                assertEquals(fixture.authority, reopened.load())
                assertEquals(detached, reopened.readRuntime())
            }
            SQLiteDatabase.openDatabase(
                databaseFile.absolutePath,
                null,
                SQLiteDatabase.OPEN_READONLY,
            ).use { upgraded ->
                assertEquals(AndroidPlatformStateSqliteSchema.DATABASE_VERSION, upgraded.version)
            }
        } finally {
            listOf("", "-wal", "-shm", "-journal").forEach { suffix ->
                requireNotNull(databaseFile.parentFile).resolve(databaseFile.name + suffix).delete()
            }
        }
    }

    @Test
    fun currentSchemaRoundTripsDistinctArtifactsAtTheSameCoreVersion() {
        val fixture = claimedReloadAuthority(sameCoreVersion = true)
        withCurrentAuthority(fixture) { db, _ ->
            AndroidPlatformStateSqliteSchema.validate(
                db,
                AndroidPlatformStateSqliteSchema.readCanonicalSQL(context),
            )
            assertEquals(
                fixture.authority,
                AndroidPlatformStateAuthoritySqlRowCodec.decode(
                    requireNotNull(AndroidPlatformStateAuthoritySqliteDataAccess(db).readRows()),
                ),
            )
        }
    }

    @Test
    fun currentSchemaValidationRejectsMissingOrDivergentHostCardinalityWitness() {
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        withCurrentAuthority { db, _ ->
            db.execSQL(
                "UPDATE host_history_cardinality SET command_count = " +
                    "command_count + CASE WHEN command_count < 256 THEN 1 ELSE -1 END " +
                    "WHERE singleton = 1",
            )
            val failure = runCatching {
                AndroidPlatformStateSqliteSchema.validate(db, canonical)
            }.exceptionOrNull()
            assertTrue(failure is AndroidPlatformStateStoreCorruptException)
            assertTrue(requireNotNull(failure?.message).contains("witness differs from durable rows"))
        }
        withCurrentAuthority { db, _ ->
            db.execSQL("DELETE FROM host_history_cardinality WHERE singleton = 1")
            val failure = runCatching {
                AndroidPlatformStateSqliteSchema.validate(db, canonical)
            }.exceptionOrNull()
            assertTrue(failure is AndroidPlatformStateStoreCorruptException)
            assertTrue(requireNotNull(failure?.message).contains("cardinality witness is missing"))
        }
    }

    @Test
    fun currentSchemaRejectsReplaceConflictsWithoutDriftingHostCardinality() {
        val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val db = SQLiteDatabase.create(null)
        val now = 1_700_000_000_000L
        val expires = now + 60_000
        val operation = "OPERATION_UPDATE_UI_PREFERENCES"
        val commandA = "replace-command-a"
        val commandB = "replace-command-b"
        val fingerprintA = "sha256:" + "a".repeat(64)
        val fingerprintB = "sha256:" + "b".repeat(64)
        val effectA = "e1:" + "a".repeat(32)
        val effectB = "e1:" + "b".repeat(32)
        fun command(logicalID: String, fingerprint: String): String =
            "INSERT INTO host_commands(" +
                "logical_id,operation,payload_fingerprint,canonical_payload,phase,state," +
                "created_unix_ms,updated_unix_ms,expires_unix_ms) VALUES(" +
                "'$logicalID','$operation','$fingerprint','{}','dispatched','running'," +
                "$now,$now,$expires)"
        fun effect(
            effectID: String,
            logicalID: String,
            ordinal: Int,
            fingerprint: String,
        ): String =
            "INSERT INTO host_command_effects(" +
                "effect_id,command_logical_id,command_ordinal,command_operation," +
                "command_payload_fingerprint,command_created_unix_ms,command_expires_unix_ms," +
                "kind,state,attempt,created_unix_ms,updated_unix_ms) VALUES(" +
                "'$effectID','$logicalID',$ordinal,'$operation','$fingerprint',$now,$expires," +
                "'publish_notification','ready',0,$now,$now)"
        try {
            db.execSQL("PRAGMA foreign_keys = ON")
            AndroidPlatformStateSqliteSchema.create(db, canonical)
            db.version = AndroidPlatformStateSqliteSchema.DATABASE_VERSION
            transaction(db) {
                db.execSQL(command(commandA, fingerprintA))
                db.execSQL(command(commandB, fingerprintB))
                db.execSQL(effect(effectA, commandA, 1, fingerprintA))
                db.execSQL(effect(effectB, commandB, 1, fingerprintB))
            }
            val tables = listOf(
                "host_history_cardinality",
                "host_commands",
                "host_command_effects",
            )
            val before = rawTableSnapshots(db, tables)
            val conflicts = listOf(
                command(commandA, fingerprintA).replaceFirst(
                    "INSERT INTO",
                    "INSERT OR REPLACE INTO",
                ) to "host command identity already exists",
                effect(effectA, commandB, 1, fingerprintB).replaceFirst(
                    "INSERT INTO",
                    "INSERT OR REPLACE INTO",
                ) to "host command effect identity or open slot already exists",
                effect("e1:" + "c".repeat(32), commandA, 2, fingerprintA).replaceFirst(
                    "INSERT INTO",
                    "INSERT OR REPLACE INTO",
                ) to "host command effect identity or open slot already exists",
                "UPDATE OR REPLACE host_commands SET logical_id='$commandB' " +
                    "WHERE logical_id='$commandA'" to "host command identity is immutable",
                "UPDATE OR REPLACE host_command_effects SET command_logical_id='$commandB' " +
                    "WHERE effect_id='$effectA'" to
                    "host command effect identity is immutable or open slot is occupied",
            )
            conflicts.forEach { (sql, expected) ->
                val failure = runCatching { db.execSQL(sql) }.exceptionOrNull()
                assertNotNull(failure)
                assertTrue(requireNotNull(failure?.message).contains(expected))
                assertEquals(before, rawTableSnapshots(db, tables))
            }

            db.execSQL("DELETE FROM host_commands WHERE logical_id='$commandA'")
            assertEquals(
                "1|1",
                scalarStringOrNull(
                    db,
                    "SELECT command_count || '|' || effect_count " +
                        "FROM host_history_cardinality WHERE singleton = 1",
                ),
            )
            db.execSQL("DELETE FROM host_commands WHERE logical_id='$commandB'")
            assertEquals(
                "0|0",
                scalarStringOrNull(
                    db,
                    "SELECT command_count || '|' || effect_count " +
                        "FROM host_history_cardinality WHERE singleton = 1",
                ),
            )
        } finally {
            db.close()
        }
    }

    @Test
    fun stableTopologyFenceMatchesOnlyTheExactNativeRuntimeSingleton() =
        withCurrentAuthority { db, _ ->
            val ledger = AndroidPlatformNativeRuntimeProofSqliteDataAccess(db)
            val activation = transaction(db) {
                ledger.activateProcess(EPOCH, NOW + 20, "process:topology")
            }
            val fence = AndroidPlatformNativeRuntimeStableStateFence(
                state = activation.state,
                observedUnixMs = NOW + 21,
                externalWitnessID = "live:topology",
            )

            assertTrue(ledger.matchesStableStateFence(fence))

            applied(
                transaction(db) {
                    ledger.attachService(
                        SERVICE,
                        activation.state.resourceRevision,
                        NOW + 22,
                        "service:attached",
                    )
                },
            )

            assertFalse(ledger.matchesStableStateFence(fence))
        }

    @Test
    fun processActivationReturnsExactTransactionPredecessorAndReplayIsNotFresh() =
        withCurrentAuthority { db, _ ->
            val ledger = AndroidPlatformNativeRuntimeProofSqliteDataAccess(db)
            assertNull(ledger.readRuntime())
            val first = transaction(db) {
                ledger.activateProcess(EPOCH, NOW + 20, "process:first-provenance")
            }
            assertTrue(first.changed)
            assertNull(first.previousState)
            assertEquals(0, first.runtimeLostReceipts)
            val originalRows = rawTableSnapshots(
                db,
                listOf("native_runtime_state", "native_runtime_receipts"),
            )
            val replay = transaction(db) {
                ledger.activateProcess(EPOCH, NOW + 200, "process:not-a-fresh-epoch")
            }
            assertFalse(replay.changed)
            assertEquals(first.state, replay.state)
            assertEquals(first.state, replay.previousState)
            assertEquals(
                originalRows,
                rawTableSnapshots(db, listOf("native_runtime_state", "native_runtime_receipts")),
            )

            val replacement = transaction(db) {
                ledger.activateProcess(OTHER_EPOCH, NOW + 21, "process:replacement-provenance")
            }
            assertTrue(replacement.changed)
            assertEquals(first.state, replacement.previousState)
            assertEquals(OTHER_EPOCH, replacement.state.processEpoch)
            assertEquals(
                AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
                replacement.state.lifecycle,
            )
            assertTrue(replacement.state.stable)
            assertNull(replacement.state.activeReceiptKey)
            assertNull(replacement.state.observedOwner)
            assertEquals(0, replacement.runtimeLostReceipts)
            val attached = applied(
                transaction(db) {
                    ledger.attachService(
                        AndroidPlatformNativeRuntimeServiceIdentity(OTHER_EPOCH, 1),
                        replacement.state.resourceRevision,
                        NOW + 22,
                        "process:later-service-attach",
                    )
                },
            )
            assertEquals(attached, ledger.readRuntime())
            // A later read now sees an attached row. The returned predecessor remains the exact
            // row from the activation transaction, including its original epoch/time/witness.
            assertEquals(first.state, replacement.previousState)
            assertFalse(attached == replacement.previousState)
        }

    @Test
    fun processActivationRetainsOpenClaimPredecessorAndRuntimeLostCount() =
        withCurrentAuthority { db, fixture ->
            val ledger = AndroidPlatformNativeRuntimeProofSqliteDataAccess(db)
            val first = transaction(db) {
                ledger.activateProcess(EPOCH, NOW + 20, "process:claim-provenance")
            }
            val attached = applied(
                transaction(db) {
                    ledger.attachService(SERVICE, first.state.resourceRevision, NOW + 21, "service:attached")
                },
            )
            val ready = applied(
                transaction(db) {
                    ledger.publishForeground(
                        SERVICE,
                        true,
                        attached.resourceRevision,
                        NOW + 22,
                        "service:ready",
                    )
                },
            )
            val key = AndroidPlatformNativeRuntimeReceiptKey.forClaim(fixture.claim, EPOCH, 1)
            val registered = AndroidPlatformNativeRuntimeReceipt(
                key = key,
                phase = AndroidPlatformNativeRuntimeReceiptPhase.Registered,
                resourceRevision = ready.resourceRevision,
                recordedUnixMs = NOW + 23,
                externalWitnessID = "receipt:original-claim",
            )
            applied(transaction(db) { ledger.register(fixture.claim, registered, ready.resourceRevision) })
            val dispatching = applied(
                transaction(db) {
                    ledger.beginDispatch(key, ready.resourceRevision, NOW + 24, "receipt:dispatching")
                },
            )
            val replacement = transaction(db) {
                ledger.activateProcess(OTHER_EPOCH, NOW + 25, "process:after-open-claim")
            }

            assertTrue(replacement.changed)
            assertEquals(dispatching.state, replacement.previousState)
            assertEquals(key, requireNotNull(replacement.previousState).activeReceiptKey)
            assertFalse(requireNotNull(replacement.previousState).stable)
            assertEquals(1, replacement.runtimeLostReceipts)
            assertEquals(
                AndroidPlatformNativeRuntimeReceiptPhase.RuntimeLost,
                requireNotNull(ledger.readReceipt(key)).receipt.phase,
            )
            assertTrue(replacement.state.stable)
            assertNull(replacement.state.activeReceiptKey)
            assertNull(replacement.state.observedOwner)
            // An empty new row is not proof that the previous row was owner/claim-free.
            assertFalse(replacement.previousState == replacement.state)
        }

    @Test
    fun rolledBackActivationDoesNotReplaceTheDurablePredecessor() =
        withCurrentAuthority { db, _ ->
            val ledger = AndroidPlatformNativeRuntimeProofSqliteDataAccess(db)
            val first = transaction(db) {
                ledger.activateProcess(EPOCH, NOW + 20, "process:before-rollback")
            }
            val before = rawTableSnapshots(db, listOf("native_runtime_state", "native_runtime_receipts"))
            db.beginTransaction()
            val uncommitted = try {
                ledger.activateProcess(OTHER_EPOCH, NOW + 21, "process:uncommitted-replacement")
            } finally {
                // The DataAccess result is not a substitute for its caller's successful commit.
                db.endTransaction()
            }
            assertEquals(first.state, uncommitted.previousState)
            assertTrue(uncommitted.changed)
            assertEquals(first.state, ledger.readRuntime())
            assertEquals(
                before,
                rawTableSnapshots(db, listOf("native_runtime_state", "native_runtime_receipts")),
            )
        }

    @Test
    fun terminalFenceBecomesStaleAndRetryGcPreservesPriorRuntimeLostReceipt() =
        withCurrentAuthority { db, fixture ->
            val ledger = AndroidPlatformNativeRuntimeProofSqliteDataAccess(db)
            val firstActivation = transaction(db) {
                ledger.activateProcess(EPOCH, NOW + 20, "process:first")
            }
            assertEquals(2L, firstActivation.state.resourceRevision)
            val replay = transaction(db) {
                ledger.activateProcess(EPOCH, NOW + 200, "process:composition-reset")
            }
            assertFalse(replay.changed)
            assertEquals(firstActivation.state, replay.state)

            val attached = applied(
                transaction(db) {
                    ledger.attachService(
                        SERVICE,
                        firstActivation.state.resourceRevision,
                        NOW + 21,
                        "service:attached",
                    )
                },
            )
            val ready = applied(
                transaction(db) {
                    ledger.publishForeground(
                        SERVICE,
                        ready = true,
                        expectedRevision = attached.resourceRevision,
                        nowUnixMs = NOW + 22,
                        externalWitnessID = "service:foreground",
                    )
                },
            )
            val key = AndroidPlatformNativeRuntimeReceiptKey.forClaim(
                fixture.claim,
                EPOCH,
                SERVICE.serviceGeneration,
            )
            val registered = AndroidPlatformNativeRuntimeReceipt(
                key = key,
                phase = AndroidPlatformNativeRuntimeReceiptPhase.Registered,
                resourceRevision = ready.resourceRevision,
                recordedUnixMs = NOW + 23,
                externalWitnessID = "receipt:registered",
            )
            applied(
                transaction(db) {
                    ledger.register(fixture.claim, registered, ready.resourceRevision)
                },
            )
            val dispatching = applied(
                transaction(db) {
                    ledger.beginDispatch(
                        key,
                        ready.resourceRevision,
                        NOW + 24,
                        "receipt:dispatching",
                    )
                },
            )
            val terminal = AndroidPlatformNativeRuntimeReceipt(
                key = key,
                phase = AndroidPlatformNativeRuntimeReceiptPhase.RuntimeLost,
                resourceRevision = dispatching.state.resourceRevision + 1,
                recordedUnixMs = NOW + 25,
                externalWitnessID = "receipt:lost",
                detail = "native process vanished after dispatch",
            )
            val completed = applied(
                transaction(db) {
                    ledger.completeDispatch(
                        key,
                        dispatching.state.resourceRevision,
                        terminal,
                    )
                },
            )
            val fence = requireNotNull(completed.commitFence)
            assertTrue(ledger.matchesFence(fence))

            transaction(db) {
                ledger.activateProcess(OTHER_EPOCH, NOW + 26, "process:replacement")
            }
            assertFalse(ledger.matchesFence(fence))

            val staleCandidate = fixture.authority.copy(
                host = fixture.authority.host.copy(
                    version = AndroidHostStateVersion(
                        fixture.authority.hostStateVersion.lineage,
                        fixture.authority.hostStateVersion.generation + 1,
                    ),
                ),
            )
            val committed = transaction(db) {
                AndroidPlatformStateAuthoritySqliteDataAccess(db).updateExpected(
                    expectedVersion = fixture.authority.hostStateVersion,
                    expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                        fixture.authority.host.artifactLifecycle,
                    ),
                    expectedNativeRuntimeFence = fence,
                    rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(staleCandidate),
                    artifactWrites = emptyList(),
                )
            }
            assertFalse(committed)
            assertEquals(
                fixture.authority.hostStateVersion,
                AndroidPlatformStateAuthoritySqliteDataAccess(db).readHostStateVersion(),
            )

            transaction(db) {
                val values = ContentValues().apply {
                    put("attempt", fixture.claim.attempt + 1)
                    put("lease_owner", OTHER_EPOCH.leaseOwner())
                    put("lease_until_unix_ms", NOW + 10_000)
                    put("updated_unix_ms", NOW + 100)
                    put("last_proof_id", "p1:${"f".repeat(32)}")
                    put("last_proof_outcome", "runtime_lost")
                    put("last_proof_observed_unix_ms", terminal.recordedUnixMs)
                    put(
                        "last_proof_claim_fingerprint",
                        AndroidHostCommandEffectPolicy.claimFingerprint(fixture.claim),
                    )
                    put("last_proof_external_witness", terminal.externalWitnessID)
                    put("last_proof_detail", terminal.detail)
                    put("last_proof_native_runtime_fence_fingerprint", fence.fingerprint())
                }
                assertEquals(
                    1,
                    db.update(
                        "host_command_effects",
                        values,
                        "effect_id = ?",
                        arrayOf(RELOAD_EFFECT_ID),
                    ),
                )
            }
            val deleted = transaction(db) {
                ledger.pruneTerminalReceipts(Long.MAX_VALUE)
            }
            assertEquals(0, deleted)
            assertNotNull(ledger.readReceipt(key))
        }

    @Test
    fun sealedAbsenceSurvivesRaceAndPreventsLateServiceRegistration() =
        withCurrentAuthority { db, fixture ->
            val ledger = AndroidPlatformNativeRuntimeProofSqliteDataAccess(db)
            val state = transaction(db) {
                ledger.activateProcess(EPOCH, fixture.claim.leaseUntilUnixMs + 1, "process:seal")
            }.state
            val sealed = applied(
                transaction(db) {
                    ledger.sealNotObserved(
                        fixture.claim,
                        fixture.claim.leaseUntilUnixMs + 2,
                        "observer:sealed",
                    )
                },
            )
            assertEquals(
                AndroidPlatformNativeRuntimeReceiptOrigin.SealedBeforeDispatch,
                sealed.receipt.origin,
            )
            assertEquals(0L, sealed.receipt.key.serviceGeneration)
            assertEquals(state.resourceRevision + 2, sealed.commitFence.resourceRevision)

            val attached = applied(
                transaction(db) {
                    ledger.attachService(
                        AndroidPlatformNativeRuntimeServiceIdentity(EPOCH, 1),
                        sealed.state.resourceRevision,
                        fixture.claim.leaseUntilUnixMs + 3,
                        "service:late-attach",
                    )
                },
            )
            val ready = applied(
                transaction(db) {
                    ledger.publishForeground(
                        AndroidPlatformNativeRuntimeServiceIdentity(EPOCH, 1),
                        true,
                        attached.resourceRevision,
                        fixture.claim.leaseUntilUnixMs + 4,
                        "service:late-ready",
                    )
                },
            )
            val lateKey = AndroidPlatformNativeRuntimeReceiptKey(
                effectID = fixture.claim.effectID,
                attempt = fixture.claim.attempt,
                claimFingerprint = AndroidHostCommandEffectPolicy.claimFingerprint(fixture.claim),
                kind = fixture.claim.kind,
                processEpoch = EPOCH,
                serviceGeneration = 1,
            )
            val lateReceipt = AndroidPlatformNativeRuntimeReceipt(
                key = lateKey,
                phase = AndroidPlatformNativeRuntimeReceiptPhase.Registered,
                resourceRevision = ready.resourceRevision,
                recordedUnixMs = fixture.claim.leaseUntilUnixMs - 1,
                externalWitnessID = "service:late-register",
            )
            val result = transaction(db) {
                ledger.register(fixture.claim, lateReceipt, ready.resourceRevision)
            }
            assertTrue(result is AndroidPlatformNativeRuntimeStoreWriteResult.Conflict)
            assertEquals(1L, count(db, "native_runtime_receipts"))
        }

    @Test
    fun ownerFreeStopSealPreemptsActiveLeaseOnlyWithExactDetachedFence() =
        withCurrentAuthority(claimedStopAuthority()) { db, fixture ->
            val ledger = AndroidPlatformNativeRuntimeProofSqliteDataAccess(db)
            val activated = transaction(db) {
                ledger.activateProcess(EPOCH, NOW + 10, "process:owner-free-stop")
            }.state
            val ownerFreeFence = requireNotNull(
                AndroidPlatformNativeRuntimeDetachedFence.from(activated, EPOCH),
            )
            assertTrue(fixture.claim.leaseUntilUnixMs > NOW + 12)
            assertTrue(
                runCatching {
                    transaction(db) {
                        ledger.sealNotObserved(
                            fixture.claim,
                            NOW + 11,
                            "observer:active-stop-rejected",
                        )
                    }
                }.isFailure,
            )

            val sealed = applied(
                transaction(db) {
                    ledger.sealOwnerFreeStopNotObserved(
                        claim = fixture.claim,
                        ownerFreeFence = ownerFreeFence,
                        nowUnixMs = NOW + 12,
                        externalWitnessID = "observer:owner-free-stop",
                    )
                },
            )

            assertEquals(
                AndroidPlatformNativeRuntimeReceiptOrigin.SealedBeforeDispatch,
                sealed.receipt.origin,
            )
            assertEquals(AndroidPlatformNativeRuntimeReceiptPhase.NotObserved, sealed.receipt.phase)
            assertEquals(AndroidPlatformNativeRuntimeDurableLifecycle.Detached, sealed.state.lifecycle)
            assertEquals(0L, sealed.receipt.key.serviceGeneration)
            assertEquals(activated.resourceRevision + 2L, sealed.state.resourceRevision)
            assertTrue(ledger.matchesFence(sealed.commitFence))
        }

    @Test
    fun supersededProcessStopSealCrossesEpochWithExactCurrentOwnerFreeFence() =
        withCurrentAuthority(claimedStopAuthority()) { db, fixture ->
            val ledger = AndroidPlatformNativeRuntimeProofSqliteDataAccess(db)
            val activated = transaction(db) {
                ledger.activateProcess(OTHER_EPOCH, NOW + 10, "process:superseding-stop")
            }.state
            val ownerFreeFence = AndroidPlatformNativeRuntimeStableStateFence(
                state = activated,
                observedUnixMs = NOW + 11,
                externalWitnessID = "topology:superseding-stop",
            )
            assertEquals(EPOCH, AndroidPlatformNativeRuntimeProcessEpoch.fromLeaseOwner(
                fixture.claim.leaseOwner,
            ))
            assertTrue(fixture.claim.leaseUntilUnixMs > NOW + 12)

            val sealed = applied(
                transaction(db) {
                    ledger.sealSupersededProcessStopNotObserved(
                        claim = fixture.claim,
                        supersedingProcessEpoch = OTHER_EPOCH,
                        ownerFreeFence = ownerFreeFence,
                        nowUnixMs = NOW + 12,
                        externalWitnessID = "observer:superseded-stop",
                    )
                },
            )

            assertEquals(
                AndroidPlatformNativeRuntimeReceiptOrigin.SealedBeforeDispatch,
                sealed.receipt.origin,
            )
            assertEquals(AndroidPlatformNativeRuntimeReceiptPhase.NotObserved, sealed.receipt.phase)
            assertEquals(EPOCH, sealed.receipt.key.processEpoch)
            assertEquals(OTHER_EPOCH, sealed.commitFence.processEpoch)
            assertEquals(0L, sealed.receipt.key.serviceGeneration)
            assertEquals(activated.resourceRevision + 2L, sealed.state.resourceRevision)
            assertTrue(ledger.matchesFence(sealed.commitFence))
        }

    @Test
    fun ownerFreeStopSealAcceptsExpiredUnknownAcrossProcessEpoch() {
        val claimed = claimedStopAuthority()
        val now = claimed.claim.leaseUntilUnixMs + 1
        val unknown = AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
            claimed.authority.host, claimed.claim.effectID,
            AndroidHostCommandEffectProof(
                proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                    claimed.claim, AndroidHostCommandEffectProofOutcome.Unknown),
                claim = claimed.claim, outcome = AndroidHostCommandEffectProofOutcome.Unknown,
                observedUnixMs = now, externalWitnessID = "test:expired-stop",
                detail = "test Stop claim expired before process replacement",
            ), now,
        )
        val fixture = claimed.copy(authority = claimed.authority.copy(host = unknown.next))
        withCurrentAuthority(fixture) { db, retained ->
            val ledger = AndroidPlatformNativeRuntimeProofSqliteDataAccess(db)
            val activated = transaction(db) {
                ledger.activateProcess(OTHER_EPOCH, now + 1, "process:expired-stop")
            }.state
            val fence = requireNotNull(AndroidPlatformNativeRuntimeDetachedFence.from(activated, OTHER_EPOCH))
            assertTrue(transaction(db) {
                ledger.sealOwnerFreeStopNotObserved(retained.claim,
                    fence.copy(resourceRevision = fence.resourceRevision + 2), now + 2, "test:stale-fence")
            } is AndroidPlatformNativeRuntimeStoreWriteResult.Conflict)
            val sealed = applied(transaction(db) {
                ledger.sealOwnerFreeStopNotObserved(retained.claim, fence, now + 2, "test:expired-stop-sealed")
            })
            assertEquals(EPOCH, sealed.receipt.key.processEpoch)
            assertEquals(OTHER_EPOCH, sealed.commitFence.processEpoch)
            assertEquals(AndroidPlatformNativeRuntimeReceiptPhase.NotObserved, sealed.receipt.phase)
            assertEquals(AndroidPlatformNativeRuntimeDurableLifecycle.Detached, sealed.state.lifecycle)
            assertTrue(ledger.matchesFence(sealed.commitFence))
        }
    }

    @Test
    fun ownerFreeStopConvergenceSealCrossesSupersededClaimEpoch() =
        withCurrentAuthority(claimedStopAuthority()) { db, fixture ->
            val ledger = AndroidPlatformNativeRuntimeProofSqliteDataAccess(db)
            val activated = transaction(db) {
                ledger.activateProcess(
                    OTHER_EPOCH,
                    NOW + 10,
                    "process:owner-free-superseding-stop",
                )
            }.state
            val detachedFence = requireNotNull(
                AndroidPlatformNativeRuntimeDetachedFence.from(activated, OTHER_EPOCH),
            )

            val sealed = applied(
                transaction(db) {
                    ledger.sealOwnerFreeStopNotObserved(
                        claim = fixture.claim,
                        ownerFreeFence = detachedFence,
                        nowUnixMs = NOW + 12,
                        externalWitnessID = "observer:owner-free-superseded-stop",
                    )
                },
            )

            assertEquals(EPOCH, sealed.receipt.key.processEpoch)
            assertEquals(OTHER_EPOCH, sealed.commitFence.processEpoch)
            assertEquals(
                AndroidPlatformNativeRuntimeReceiptPhase.NotObserved,
                sealed.receipt.phase,
            )
            assertEquals(
                AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
                sealed.state.lifecycle,
            )
            assertTrue(ledger.matchesFence(sealed.commitFence))
        }

    @Test
    fun ownerFreeStopConvergenceReusesReceiptTerminalizedByProcessActivation() =
        withCurrentAuthority(claimedStopAuthority()) { db, fixture ->
            val ledger = AndroidPlatformNativeRuntimeProofSqliteDataAccess(db)
            val activated = transaction(db) {
                ledger.activateProcess(EPOCH, NOW + 10, "process:old-stop")
            }.state
            val attached = applied(
                transaction(db) {
                    ledger.attachService(
                        SERVICE,
                        activated.resourceRevision,
                        NOW + 11,
                        "service:old-stop",
                    )
                },
            )
            val ready = applied(
                transaction(db) {
                    ledger.publishForeground(
                        SERVICE,
                        ready = true,
                        expectedRevision = attached.resourceRevision,
                        nowUnixMs = NOW + 12,
                        externalWitnessID = "service:old-stop-ready",
                    )
                },
            )
            val key = AndroidPlatformNativeRuntimeReceiptKey.forClaim(
                fixture.claim,
                EPOCH,
                SERVICE.serviceGeneration,
            )
            transaction(db) {
                ledger.register(
                    fixture.claim,
                    AndroidPlatformNativeRuntimeReceipt(
                        key = key,
                        phase = AndroidPlatformNativeRuntimeReceiptPhase.Registered,
                        resourceRevision = ready.resourceRevision,
                        recordedUnixMs = NOW + 13,
                        externalWitnessID = "receipt:old-stop-registered",
                    ),
                    ready.resourceRevision,
                )
            }
            val replacement = transaction(db) {
                ledger.activateProcess(
                    OTHER_EPOCH,
                    NOW + 14,
                    "process:replacement-stop",
                )
            }.state
            val detachedFence = requireNotNull(
                AndroidPlatformNativeRuntimeDetachedFence.from(replacement, OTHER_EPOCH),
            )

            val replayed = replay(
                transaction(db) {
                    ledger.sealOwnerFreeStopNotObserved(
                        claim = fixture.claim,
                        ownerFreeFence = detachedFence,
                        nowUnixMs = NOW + 15,
                        externalWitnessID = "observer:replacement-stop",
                    )
                },
            )

            assertEquals(AndroidPlatformNativeRuntimeReceiptPhase.RuntimeLost, replayed.receipt.phase)
            assertEquals(EPOCH, replayed.receipt.key.processEpoch)
            assertEquals(OTHER_EPOCH, replayed.commitFence.processEpoch)
            assertEquals(replacement, replayed.state)
            assertTrue(ledger.matchesFence(replayed.commitFence))
        }

    @Test
    fun supersededProcessStopSealRejectsSameEpochAndStaleOwnerFreeFence() =
        withCurrentAuthority(claimedStopAuthority()) { db, fixture ->
            val ledger = AndroidPlatformNativeRuntimeProofSqliteDataAccess(db)
            val oldState = transaction(db) {
                ledger.activateProcess(EPOCH, NOW + 10, "process:same-epoch-stop")
            }.state
            val sameEpochFence = AndroidPlatformNativeRuntimeStableStateFence(
                state = oldState,
                observedUnixMs = NOW + 11,
                externalWitnessID = "topology:same-epoch-stop",
            )
            assertTrue(
                runCatching {
                    transaction(db) {
                        ledger.sealSupersededProcessStopNotObserved(
                            claim = fixture.claim,
                            supersedingProcessEpoch = EPOCH,
                            ownerFreeFence = sameEpochFence,
                            nowUnixMs = NOW + 12,
                            externalWitnessID = "observer:same-epoch-stop",
                        )
                    }
                }.isFailure,
            )

            val supersedingState = transaction(db) {
                ledger.activateProcess(OTHER_EPOCH, NOW + 13, "process:new-epoch-stop")
            }.state
            val staleFence = AndroidPlatformNativeRuntimeStableStateFence(
                state = supersedingState,
                observedUnixMs = NOW + 14,
                externalWitnessID = "topology:new-epoch-stop",
            )
            applied(
                transaction(db) {
                    ledger.attachService(
                        AndroidPlatformNativeRuntimeServiceIdentity(
                            OTHER_EPOCH,
                            SERVICE.serviceGeneration,
                        ),
                        supersedingState.resourceRevision,
                        NOW + 15,
                        "service:invalidates-owner-free-stop",
                    )
                },
            )
            val stale = transaction(db) {
                ledger.sealSupersededProcessStopNotObserved(
                    claim = fixture.claim,
                    supersedingProcessEpoch = OTHER_EPOCH,
                    ownerFreeFence = staleFence,
                    nowUnixMs = NOW + 16,
                    externalWitnessID = "observer:stale-stop",
                )
            }
            assertTrue(stale is AndroidPlatformNativeRuntimeStoreWriteResult.Conflict)
            assertEquals(0L, count(db, "native_runtime_receipts"))
        }

    @Test
    fun nativeTerminalHostCasRejectsOmittedFenceAndAcceptsExactFence() =
        withCurrentAuthority { db, fixture ->
            val ledger = AndroidPlatformNativeRuntimeProofSqliteDataAccess(db)
            val activated = transaction(db) {
                ledger.activateProcess(EPOCH, NOW + 20, "process:terminal-cas")
            }.state
            val attached = applied(
                transaction(db) {
                    ledger.attachService(SERVICE, activated.resourceRevision, NOW + 21, "service:cas")
                },
            )
            val ready = applied(
                transaction(db) {
                    ledger.publishForeground(
                        SERVICE,
                        true,
                        attached.resourceRevision,
                        NOW + 22,
                        "service:cas-ready",
                    )
                },
            )
            val key = AndroidPlatformNativeRuntimeReceiptKey.forClaim(
                fixture.claim,
                EPOCH,
                SERVICE.serviceGeneration,
            )
            transaction(db) {
                ledger.register(
                    fixture.claim,
                    AndroidPlatformNativeRuntimeReceipt(
                        key = key,
                        phase = AndroidPlatformNativeRuntimeReceiptPhase.Registered,
                        resourceRevision = ready.resourceRevision,
                        recordedUnixMs = NOW + 23,
                        externalWitnessID = "receipt:cas-registered",
                    ),
                    ready.resourceRevision,
                )
            }
            val dispatching = applied(
                transaction(db) {
                    ledger.beginDispatch(key, ready.resourceRevision, NOW + 24, "receipt:cas-dispatch")
                },
            )
            val witness = "receipt:cas-success"
            val terminal = AndroidPlatformNativeRuntimeReceipt(
                key = key,
                phase = AndroidPlatformNativeRuntimeReceiptPhase.Succeeded,
                resourceRevision = dispatching.state.resourceRevision + 1,
                recordedUnixMs = NOW + 25,
                externalWitnessID = witness,
                outcomeOwner = AndroidTunnelArtifactOwner(DESIRED_CURSOR, fixture.desiredArtifact),
            )
            val fence = requireNotNull(
                applied(
                    transaction(db) {
                        ledger.completeDispatch(key, dispatching.state.resourceRevision, terminal)
                    },
                ).commitFence,
            )
            val settled = AndroidHostDurableAggregatePolicy.settleEffect(
                fixture.authority.host,
                RELOAD_EFFECT_ID,
                AndroidHostCommandEffectProof(
                    proofID = "p1:${"9".repeat(32)}",
                    claim = fixture.claim,
                    outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
                    observedUnixMs = terminal.recordedUnixMs,
                    desiredArtifact = fixture.desiredArtifact,
                    externalWitnessID = witness,
                    nativeRuntimeFence = fence,
                ),
                NOW + 26,
            )
            val candidate = fixture.authority.copy(
                host = settled.next,
                tunnelSession = requireNotNull(fixture.authority.tunnelSession).copy(
                    runtimeApply = AndroidRuntimeApplyOutcome.applied(
                        fixture.desiredArtifact.sourceStateVersion,
                    ),
                ),
            )
            val access = AndroidPlatformStateAuthoritySqliteDataAccess(db)
            val withoutFence = transaction(db) {
                access.updateExpected(
                    expectedVersion = fixture.authority.hostStateVersion,
                    expectedArtifactFence = settled.expectedArtifactFence,
                    expectedNativeRuntimeFence = null,
                    rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(candidate),
                    artifactWrites = emptyList(),
                )
            }
            assertFalse(withoutFence)
            assertEquals(fixture.authority.hostStateVersion, access.readHostStateVersion())

            val exact = transaction(db) {
                access.updateExpected(
                    expectedVersion = fixture.authority.hostStateVersion,
                    expectedArtifactFence = settled.expectedArtifactFence,
                    expectedNativeRuntimeFence = fence,
                    rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(candidate),
                    artifactWrites = emptyList(),
                )
            }
            assertTrue(exact)
            assertEquals(candidate.hostStateVersion, access.readHostStateVersion())
            assertNotNull(ledger.readReceipt(key))
        }

    @Test
    fun supersededClaimRuntimeLostRequiresCurrentCrossEpochFenceAndCommitsDirectlyToReady() =
        withCurrentAuthority { db, fixture ->
            val ledger = AndroidPlatformNativeRuntimeProofSqliteDataAccess(db)
            val activated = transaction(db) {
                ledger.activateProcess(EPOCH, NOW + 20, "process:old-claim")
            }.state
            val attached = applied(
                transaction(db) {
                    ledger.attachService(
                        SERVICE,
                        activated.resourceRevision,
                        NOW + 21,
                        "service:old-claim",
                    )
                },
            )
            val ready = applied(
                transaction(db) {
                    ledger.publishForeground(
                        SERVICE,
                        ready = true,
                        expectedRevision = attached.resourceRevision,
                        nowUnixMs = NOW + 22,
                        externalWitnessID = "service:old-claim-ready",
                    )
                },
            )
            val key = AndroidPlatformNativeRuntimeReceiptKey.forClaim(
                fixture.claim,
                EPOCH,
                SERVICE.serviceGeneration,
            )
            transaction(db) {
                ledger.register(
                    fixture.claim,
                    AndroidPlatformNativeRuntimeReceipt(
                        key = key,
                        phase = AndroidPlatformNativeRuntimeReceiptPhase.Registered,
                        resourceRevision = ready.resourceRevision,
                        recordedUnixMs = NOW + 23,
                        externalWitnessID = "receipt:old-claim-registered",
                    ),
                    ready.resourceRevision,
                )
            }
            val dispatching = applied(
                transaction(db) {
                    ledger.beginDispatch(
                        key,
                        ready.resourceRevision,
                        NOW + 24,
                        "receipt:old-claim-dispatching",
                    )
                },
            )
            val terminal = AndroidPlatformNativeRuntimeReceipt(
                key = key,
                phase = AndroidPlatformNativeRuntimeReceiptPhase.RuntimeLost,
                resourceRevision = dispatching.state.resourceRevision + 1,
                recordedUnixMs = NOW + 25,
                externalWitnessID = "receipt:old-claim-lost",
                detail = "old native process ended after accepting the Reload claim",
            )
            val oldWrite = applied(
                transaction(db) {
                    ledger.completeDispatch(
                        key,
                        dispatching.state.resourceRevision,
                        terminal,
                    )
                },
            )
            val oldFence = requireNotNull(oldWrite.commitFence)
            val immutableOldReceipt = requireNotNull(ledger.readReceipt(key))
            assertEquals(AndroidHostCommandEffectState.Claimed, storedEffect(db).state)
            assertTrue(ledger.matchesFence(oldFence))

            transaction(db) {
                ledger.activateProcess(OTHER_EPOCH, NOW + 26, "process:current")
            }
            assertFalse(ledger.matchesFence(oldFence))
            val currentProof = requireNotNull(ledger.readProof(fixture.claim))
            val currentFence = currentProof.commitFence
            assertEquals(terminal, currentProof.receipt)
            assertEquals(EPOCH, currentFence.receiptKey.processEpoch)
            assertEquals(OTHER_EPOCH, currentFence.processEpoch)
            assertTrue(ledger.matchesFence(currentFence))

            val runtimeLostProof = AndroidHostCommandEffectProof(
                proofID = "p1:${"8".repeat(32)}",
                claim = fixture.claim,
                outcome = AndroidHostCommandEffectProofOutcome.RuntimeLost,
                observedUnixMs = NOW + 27,
                externalWitnessID = terminal.externalWitnessID,
                detail = "old Reload owner is absent after the exact process rollover",
                nativeRuntimeFence = currentFence,
            )
            val hostCandidate = AndroidHostDurableAggregatePolicy
                .resolveSupersededProcessRuntimeLost(
                    aggregate = fixture.authority.host,
                    effectID = RELOAD_EFFECT_ID,
                    proof = runtimeLostProof,
                    currentProcessEpoch = OTHER_EPOCH,
                    nowUnixMs = NOW + 28,
                )
            val candidate = fixture.authority.copy(
                host = hostCandidate.next,
                tunnelSession = requireNotNull(fixture.authority.tunnelSession).copy(
                    runtimeApply = AndroidRuntimeApplyOutcome.pending(
                        targetCoreStateVersion = fixture.desiredArtifact.sourceStateVersion,
                        appliedCoreStateVersion = null,
                    ),
                ),
            )
            assertEquals(
                fixture.authority.hostStateVersion.generation + 1,
                candidate.hostStateVersion.generation,
            )
            assertEquals(AndroidHostCommandEffectState.Ready, candidate.effect(RELOAD_EFFECT_ID).state)
            assertEquals(
                AndroidHostCommandEffectProofOutcome.RuntimeLost,
                candidate.effect(RELOAD_EFFECT_ID).lastProof?.outcome,
            )
            assertEquals(
                currentFence.fingerprint(),
                candidate.effect(RELOAD_EFFECT_ID).lastProof?.nativeRuntimeFenceFingerprint,
            )

            val access = AndroidPlatformStateAuthoritySqliteDataAccess(db)
            val encoded = AndroidPlatformStateAuthoritySqlRowCodec.encode(candidate)
            val observedStates = mutableListOf(storedEffect(db).state)
            val withoutFence = transaction(db) {
                access.updateExpected(
                    expectedVersion = fixture.authority.hostStateVersion,
                    expectedArtifactFence = hostCandidate.expectedArtifactFence,
                    expectedNativeRuntimeFence = null,
                    rows = encoded,
                    artifactWrites = emptyList(),
                )
            }
            assertFalse(withoutFence)
            observedStates += storedEffect(db).state

            val staleFence = transaction(db) {
                access.updateExpected(
                    expectedVersion = fixture.authority.hostStateVersion,
                    expectedArtifactFence = hostCandidate.expectedArtifactFence,
                    expectedNativeRuntimeFence = oldFence,
                    rows = encoded,
                    artifactWrites = emptyList(),
                )
            }
            assertFalse(staleFence)
            observedStates += storedEffect(db).state

            val exactFence = transaction(db) {
                access.updateExpected(
                    expectedVersion = fixture.authority.hostStateVersion,
                    expectedArtifactFence = hostCandidate.expectedArtifactFence,
                    expectedNativeRuntimeFence = currentFence,
                    rows = encoded,
                    artifactWrites = emptyList(),
                )
            }
            assertTrue(exactFence)
            observedStates += storedEffect(db).state

            assertEquals(
                listOf(
                    AndroidHostCommandEffectState.Claimed,
                    AndroidHostCommandEffectState.Claimed,
                    AndroidHostCommandEffectState.Claimed,
                    AndroidHostCommandEffectState.Ready,
                ),
                observedStates,
            )
            assertFalse(observedStates.contains(AndroidHostCommandEffectState.Unknown))
            assertEquals(candidate.hostStateVersion, access.readHostStateVersion())
            assertEquals(
                fixture.authority.hostStateVersion.generation + 1,
                requireNotNull(access.readHostStateVersion()).generation,
            )
            assertEquals(immutableOldReceipt, ledger.readReceipt(key))
            assertEquals(1L, count(db, "native_runtime_receipts"))
        }

    @Test
    fun claimedNotAppliedReleaseStillCommitsReadyWithoutNativeRuntimeFence() =
        withCurrentAuthority { db, fixture ->
            val proof = AndroidHostCommandEffectProof(
                proofID = "p1:${"7".repeat(32)}",
                claim = fixture.claim,
                outcome = AndroidHostCommandEffectProofOutcome.NotApplied,
                observedUnixMs = NOW + 6,
                externalWitnessID = "receipt:not-applied-before-dispatch",
            )
            val transition = AndroidPlatformNativePreDispatchReleaseAuthorityTransitionPolicy
                .release(
                    current = fixture.authority,
                    proof = proof,
                    nowUnixMs = NOW + 7,
                ) as AndroidPlatformStateAuthorityTransition.Commit
            assertNull(transition.transaction.nativeRuntimeFence)

            val committed = transaction(db) {
                AndroidPlatformStateAuthoritySqliteDataAccess(db).updateExpected(
                    expectedVersion = transition.transaction.expectedHostStateVersion,
                    expectedArtifactFence = transition.transaction.expectedArtifactFence,
                    expectedNativeRuntimeFence = null,
                    rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(
                        transition.transaction.authority,
                    ),
                    artifactWrites = emptyList(),
                )
            }

            assertTrue(committed)
            val stored = storedEffect(db)
            assertEquals(AndroidHostCommandEffectState.Ready, stored.state)
            assertEquals(AndroidHostCommandEffectProofOutcome.NotApplied, stored.lastProof?.outcome)
            assertEquals(
                fixture.authority.hostStateVersion.generation + 1,
                requireNotNull(
                    AndroidPlatformStateAuthoritySqliteDataAccess(db).readHostStateVersion(),
                ).generation,
            )
        }

    private fun claimedReloadAuthority(sameCoreVersion: Boolean = false): AuthorityFixture {
        val old = artifact(
            "old-runtime",
            generation = if (sameCoreVersion) 2 else 1,
            smartRouting = false,
        )
        val desired = artifact("desired-runtime", generation = 2, smartRouting = true)
        val initial = AndroidHostDurableAggregate(
            version = AndroidHostStateVersion(HOST_LINEAGE, 1),
            commands = emptyMap(),
            effectHistories = emptyMap(),
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
            artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(
                AndroidTunnelArtifactOwner(TARGET_CURSOR, old.descriptor),
            ),
            tunnelPhase = AndroidTunnelSessionPhase.Active,
            dedupeFloorUnixMs = 1,
        )
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"1".repeat(32)}",
            operation = AndroidHostCommandOperation.ApplyTunnelPreferences,
            payloadFingerprint = sha256Fingerprint("{}".toByteArray()),
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )
        val command = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = NOW,
            terminalUnixMs = null,
            targetSession = TARGET_CURSOR,
        )
        val reserved = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            initial,
            command,
            AndroidHostDurableEffectSpec(
                effectID = PREPARE_EFFECT_ID,
                kind = AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
                targetSession = TARGET_CURSOR,
                appliedArtifact = old.descriptor,
            ),
            NOW,
        ).next
        val preparation = AndroidHostDurableAggregatePolicy.claimEffect(
            reserved,
            PREPARE_EFFECT_ID,
            "prepare:worker",
            NOW + 100,
            NOW + 1,
        )
        val prepared = AndroidHostDurableAggregatePolicy.settleEffect(
            preparation.next,
            PREPARE_EFFECT_ID,
            AndroidHostCommandEffectProof(
                proofID = "p1:${"1".repeat(32)}",
                claim = requireNotNull(preparation.claim),
                outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
                observedUnixMs = NOW + 2,
                desiredArtifact = desired.descriptor,
                externalWitnessID = "core:compiled",
            ),
            NOW + 3,
        ).next
        val enqueued = AndroidHostDurableAggregatePolicy.enqueueEffect(
            prepared,
            ref,
            AndroidHostDurableEffectSpec(
                effectID = RELOAD_EFFECT_ID,
                kind = AndroidHostCommandEffectKind.ReloadNativeTunnel,
                targetSession = TARGET_CURSOR,
                desiredSession = DESIRED_CURSOR,
                desiredArtifact = desired.descriptor,
                appliedArtifact = old.descriptor,
            ),
            NOW + 4,
        ).next
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            enqueued,
            RELOAD_EFFECT_ID,
            EPOCH.leaseOwner(),
            NOW + 1_000,
            NOW + 5,
        )
        val session = AndroidTunnelSession(
            phase = AndroidTunnelSessionPhase.Active,
            ref = DESIRED_CURSOR.ref,
            revision = DESIRED_CURSOR.revision,
            config = String(desired.write.bytes()),
            configHash = desired.descriptor.sha256,
            configCoreStateVersion = desired.descriptor.sourceStateVersion,
            profileID = "sqlite-proof",
            smartRouting = desired.descriptor.smartRouting,
            clashPort = 39_100,
            updatedAt = DESIRED_CURSOR.updatedUnixMs,
            runtimeApply = AndroidRuntimeApplyOutcome.pending(
                desired.descriptor.sourceStateVersion,
                old.descriptor.sourceStateVersion,
            ),
        )
        val authority = AndroidPlatformStateAuthority(
            host = claimed.next,
            tunnelSession = session,
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", true, 1),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 1,
        )
        return AuthorityFixture(
            authority = authority,
            claim = requireNotNull(claimed.claim),
            artifactWrites = listOf(old.write, desired.write),
            desiredArtifact = desired.descriptor,
        )
    }

    private fun claimedStopAuthority(): AuthorityFixture {
        val applied = artifact("stop-runtime", generation = 1, smartRouting = false)
        val initial = AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = AndroidHostStateVersion(HOST_LINEAGE, 1),
                commands = emptyMap(),
                effectHistories = emptyMap(),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(
                    AndroidTunnelArtifactOwner(TARGET_CURSOR, applied.descriptor),
                ),
                tunnelPhase = AndroidTunnelSessionPhase.Active,
                dedupeFloorUnixMs = 1,
            ),
            tunnelSession = AndroidTunnelSession(
                phase = AndroidTunnelSessionPhase.Active,
                ref = TARGET_CURSOR.ref,
                revision = TARGET_CURSOR.revision,
                config = String(applied.write.bytes()),
                configHash = applied.descriptor.sha256,
                configCoreStateVersion = applied.descriptor.sourceStateVersion,
                profileID = "sqlite-stop-proof",
                smartRouting = applied.descriptor.smartRouting,
                clashPort = 39_100,
                updatedAt = TARGET_CURSOR.updatedUnixMs,
                runtimeApply = AndroidRuntimeApplyOutcome.applied(
                    applied.descriptor.sourceStateVersion,
                ),
            ),
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", true, 1),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 1,
        )
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"9".repeat(32)}",
            operation = AndroidHostCommandOperation.StopTunnel,
            payloadFingerprint = sha256Fingerprint("{}".toByteArray()),
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )
        val command = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = NOW,
            terminalUnixMs = null,
            targetSession = TARGET_CURSOR,
        )
        val stopped = AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
            command = ref,
            current = TARGET_CURSOR,
            nowUnixMs = NOW + 1,
        )
        val reserved = AndroidPlatformStopAuthorityTransitionPolicy.reserveActiveStop(
            current = initial,
            command = command,
            stopEffectID = STOP_EFFECT_ID,
            stoppedCursor = stopped,
            nowUnixMs = NOW + 1,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        val ready = reserved.transaction.authority
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = ready.host,
            effectID = STOP_EFFECT_ID,
            leaseOwner = EPOCH.leaseOwner(),
            leaseUntilUnixMs = NOW + 1_000,
            nowUnixMs = NOW + 2,
        )
        return AuthorityFixture(
            authority = ready.copy(host = claimed.next),
            claim = requireNotNull(claimed.claim),
            artifactWrites = listOf(applied.write),
            desiredArtifact = applied.descriptor,
        )
    }

    private fun pendingPermissionAuthority(): MigrationFixture {
        val desired = artifact("pending-permission", generation = 2, smartRouting = true)
        val lifecycle = AndroidTunnelArtifactLifecycle.prepareStart(
            AndroidTunnelArtifactLifecycle.restoreStopped(TARGET_CURSOR),
            desired.descriptor,
        )
        val commandRef = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"6".repeat(32)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = sha256Fingerprint("{}".toByteArray()),
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )
        val command = AndroidHostCommandRecord(
            ref = commandRef,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.WaitingExternal,
            state = AndroidHostCommandState.Running,
            createdUnixMs = commandRef.createdUnixMs,
            updatedUnixMs = NOW,
            terminalUnixMs = null,
            targetSession = PENDING_CURSOR,
        )
        val permissionEffect = AndroidHostCommandEffectPolicy.ready(
            effectID = "e1:${"7".repeat(32)}",
            commandRef = commandRef,
            kind = AndroidHostCommandEffectKind.RequestVpnPermission,
            desiredSession = PENDING_CURSOR,
            desiredArtifact = desired.descriptor,
            nowUnixMs = NOW,
        )
        val authority = AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = AndroidHostStateVersion(HOST_LINEAGE, 1),
                commands = mapOf(commandRef.logicalID to command),
                effectHistories = mapOf(commandRef.logicalID to listOf(permissionEffect)),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(
                    AndroidHostLifecycleOwner(command, listOf(permissionEffect)),
                    null,
                ),
                artifactLifecycle = lifecycle,
                tunnelPhase = AndroidTunnelSessionPhase.PendingPermission,
                dedupeFloorUnixMs = 1,
            ),
            tunnelSession = AndroidTunnelSession(
                phase = AndroidTunnelSessionPhase.PendingPermission,
                ref = PENDING_CURSOR.ref,
                revision = PENDING_CURSOR.revision,
                config = String(desired.write.bytes()),
                configHash = desired.descriptor.sha256,
                configCoreStateVersion = desired.descriptor.sourceStateVersion,
                profileID = "sqlite-migration",
                smartRouting = desired.descriptor.smartRouting,
                clashPort = 39_100,
                updatedAt = PENDING_CURSOR.updatedUnixMs,
                runtimeApply = AndroidRuntimeApplyOutcome.pending(
                    desired.descriptor.sourceStateVersion,
                ),
            ),
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", true, 1),
            permissionRequests = listOf(
                AndroidVpnPermissionRequestRegistration(
                    requestCode = AndroidHostVpnPermissionPolicy.FIRST_REQUEST_CODE,
                    ref = PENDING_CURSOR.ref,
                    resultGranted = null,
                    requestedAt = NOW,
                ),
            ),
            dedupeFloorUnixMs = 1,
        )
        return MigrationFixture(authority, listOf(desired.write))
    }

    /** Seeds a frozen pre-v5 schema without relying on post-API-29 DROP COLUMN support. */
    private fun insertLegacyAuthority(
        db: SQLiteDatabase,
        authority: AndroidPlatformStateAuthority,
        artifactWrites: List<AndroidPlatformArtifactContentWrite>,
    ) {
        check(authority.host.effectHistoryFloorUnixMs == 0L) {
            "pre-v5 authority cannot represent a non-zero effect history floor"
        }
        AndroidPlatformStateAuthoritySqliteDataAccess(db).insertInitialPreV5ForTest(
            AndroidPlatformStateAuthoritySqlRowCodec.encode(authority),
            artifactWrites,
        )
    }

    /** Inserts the exact open-runtime fixture using only columns present in the frozen v3 DDL. */
    private fun insertLegacyV3NativeRuntimeProof(
        db: SQLiteDatabase,
        state: AndroidPlatformNativeRuntimeDurableState,
        receipt: AndroidPlatformNativeRuntimeReceipt,
    ) {
        check(db.version == 3) { "legacy native-runtime fixture requires schema v3" }
        check(
            state.lifecycle == AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady &&
                state.stable && state.activeReceiptKey == null && state.observedOwner == null,
        ) { "legacy native-runtime fixture requires a stable foreground checkpoint" }
        check(
            receipt.phase == AndroidPlatformNativeRuntimeReceiptPhase.Registered &&
                receipt.resourceRevision == state.resourceRevision &&
                receipt.key.processEpoch == state.processEpoch &&
                receipt.key.serviceGeneration == state.serviceGeneration,
        ) { "legacy native-runtime receipt differs from its stable checkpoint" }

        db.insertOrThrow(
            "native_runtime_state",
            null,
            ContentValues().apply {
                put("singleton", 1)
                put("process_epoch", state.processEpoch.value)
                put("process_started_unix_ms", state.processStartedUnixMs)
                put("service_generation", requireNotNull(state.serviceGeneration))
                put("lifecycle", state.lifecycle.wireValue)
                put("resource_revision", state.resourceRevision)
                put("updated_unix_ms", state.updatedUnixMs)
                put("external_witness_id", state.externalWitnessID)
            },
        )
        db.insertOrThrow(
            "native_runtime_receipts",
            null,
            ContentValues().apply {
                put("authority_singleton", 1)
                put("effect_id", receipt.key.effectID)
                put("attempt", receipt.key.attempt)
                put("claim_fingerprint", receipt.key.claimFingerprint)
                put("kind", receipt.key.kind.wireValue)
                put("process_epoch", receipt.key.processEpoch.value)
                put("service_generation", receipt.key.serviceGeneration)
                put("origin", receipt.origin.wireValue)
                put("phase", receipt.phase.wireValue)
                put("resource_revision", receipt.resourceRevision)
                put("registered_unix_ms", receipt.recordedUnixMs)
                put("recorded_unix_ms", receipt.recordedUnixMs)
                put("external_witness_id", receipt.externalWitnessID)
            },
        )
    }

    private inline fun withCurrentAuthority(
        fixture: AuthorityFixture = claimedReloadAuthority(),
        block: (SQLiteDatabase, AuthorityFixture) -> Unit,
    ) {
        val db = SQLiteDatabase.create(null)
        try {
            db.execSQL("PRAGMA foreign_keys = ON")
            val canonical = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
            AndroidPlatformStateSqliteSchema.create(db, canonical)
            db.version = AndroidPlatformStateSqliteSchema.DATABASE_VERSION
            transaction(db) {
                AndroidPlatformStateAuthoritySqliteDataAccess(db).insertInitial(
                    AndroidPlatformStateAuthoritySqlRowCodec.encode(fixture.authority),
                    fixture.artifactWrites,
                )
            }
            block(db, fixture)
        } finally {
            db.close()
        }
    }

    private fun artifact(
        text: String,
        generation: Long,
        smartRouting: Boolean,
    ): ArtifactFixture {
        val bytes = text.toByteArray()
        val identity = AndroidTunnelArtifactContentIdentity(
            sha256(bytes).joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) },
            bytes.size.toLong(),
        )
        return ArtifactFixture(
            write = AndroidPlatformArtifactContentWrite(identity, bytes),
            descriptor = AndroidTunnelArtifactDescriptor(
                identity,
                AndroidTunnelArtifactProvenance(
                    AndroidCoreStateVersion(CORE_LINEAGE, generation),
                    smartRouting,
                ),
            ),
        )
    }

    private fun <Value> applied(
        result: AndroidPlatformNativeRuntimeStoreWriteResult<Value>,
    ): Value = (result as AndroidPlatformNativeRuntimeStoreWriteResult.Applied).value

    private fun <Value> replay(
        result: AndroidPlatformNativeRuntimeStoreWriteResult<Value>,
    ): Value = (result as AndroidPlatformNativeRuntimeStoreWriteResult.Replay).value

    private inline fun <Value> transaction(db: SQLiteDatabase, block: () -> Value): Value {
        db.beginTransaction()
        return try {
            block().also { db.setTransactionSuccessful() }
        } finally {
            db.endTransaction()
        }
    }

    private fun sealLegacyHostMutationWitness(db: SQLiteDatabase) {
        val changed = db.compileStatement(
            "UPDATE host_history_cardinality SET sealed_revision = mutation_revision " +
                "WHERE singleton = 1",
        ).use { statement -> statement.executeUpdateDelete() }
        check(changed == 1) { "legacy v7 Host mutation witness is missing" }
    }

    private fun count(db: SQLiteDatabase, table: String): Long =
        db.rawQuery("SELECT count(*) FROM $table", null).use { cursor ->
            check(cursor.moveToFirst())
            cursor.getLong(0)
        }

    private fun scalarLong(db: SQLiteDatabase, sql: String): Long =
        db.rawQuery(sql, null).use { cursor ->
            check(cursor.moveToFirst() && cursor.columnCount == 1)
            cursor.getLong(0)
        }

    private fun insertFullV3HostHistory(db: SQLiteDatabase) {
        db.execSQL(
            "INSERT INTO platform_meta(" +
                "singleton,schema_version,host_lineage,host_generation,dedupe_floor_unix_ms" +
                ") VALUES(1,1,'h1:${"c".repeat(32)}',1,1)",
        )
        db.execSQL(
            "INSERT INTO artifact_lifecycle_state(singleton,snapshot,epoch) VALUES(1,X'01',1)",
        )
        db.execSQL("INSERT INTO host_lifecycle_ownership(singleton) VALUES(1)")
        var effectIndex = 1
        for (commandIndex in 1..256) {
            insertCapacityCommand(db, commandIndex)
            for (ordinal in 1..8) {
                insertCapacityEffect(db, commandIndex, ordinal, effectIndex++)
            }
            val created = capacityCommandCreated(commandIndex)
            val expires = created + 60_000
            db.execSQL(
                "INSERT INTO host_command_effect_manifests(" +
                    "command_logical_id,command_operation,command_payload_fingerprint," +
                    "command_created_unix_ms,command_expires_unix_ms,effect_count,last_ordinal" +
                    ") VALUES(?,?,?,?,?,?,?)",
                arrayOf<Any?>(
                    capacityCommandID(commandIndex),
                    "OPERATION_UPDATE_UI_PREFERENCES",
                    capacityCommandFingerprint(commandIndex),
                    created,
                    expires,
                    8,
                    8,
                ),
            )
        }
        check(effectIndex == 2_049)
    }

    private fun insertCapacityCommand(db: SQLiteDatabase, commandIndex: Int) {
        val created = capacityCommandCreated(commandIndex)
        val updated = created + 1
        val expires = created + 60_000
        db.execSQL(
            "INSERT INTO host_commands(" +
                "logical_id,operation,payload_fingerprint,canonical_payload,phase,state," +
                "created_unix_ms,updated_unix_ms,expires_unix_ms,terminal_unix_ms" +
                ") VALUES(?,?,?,?,?,?,?,?,?,?)",
            arrayOf<Any?>(
                capacityCommandID(commandIndex),
                "OPERATION_UPDATE_UI_PREFERENCES",
                capacityCommandFingerprint(commandIndex),
                "{}",
                "settled",
                "committed",
                created,
                updated,
                expires,
                updated,
            ),
        )
    }

    private fun insertTerminalMutationCommand(db: SQLiteDatabase) {
        val created = NOW + 10_000
        val updated = created + 1
        val expires = created + 60_000
        val fingerprint = sha256Fingerprint("{}".toByteArray())
        db.execSQL(
            "INSERT INTO host_commands(" +
                "logical_id,operation,payload_fingerprint,canonical_payload,phase,state," +
                "created_unix_ms,updated_unix_ms,expires_unix_ms,terminal_unix_ms,result_json" +
                ") VALUES(?,?,?,?,?,?,?,?,?,?,?)",
            arrayOf<Any?>(
                V5_MUTATION_ID,
                AndroidHostCommandOperation.ReconcileCoreRuntimeMutation.protoSymbol,
                fingerprint,
                "{}",
                "settled",
                "committed",
                created,
                updated,
                expires,
                updated,
                "{}",
            ),
        )
        db.execSQL(
            "INSERT INTO host_command_effect_manifests(" +
                "command_logical_id,command_operation,command_payload_fingerprint," +
                "command_created_unix_ms,command_expires_unix_ms,effect_count,last_ordinal" +
                ") VALUES(?,?,?,?,?,?,?)",
            arrayOf<Any?>(
                V5_MUTATION_ID,
                AndroidHostCommandOperation.ReconcileCoreRuntimeMutation.protoSymbol,
                fingerprint,
                created,
                expires,
                0,
                0,
            ),
        )
    }

    private fun insertCapacityEffect(
        db: SQLiteDatabase,
        commandIndex: Int,
        ordinal: Int,
        effectIndex: Int,
    ) {
        val created = capacityCommandCreated(commandIndex)
        val updated = created + ordinal + 1L
        val effectHex = effectIndex.toString(16).padStart(32, '0')
        db.execSQL(
            "INSERT INTO host_command_effects(" +
                "effect_id,command_logical_id,command_ordinal,command_operation," +
                "command_payload_fingerprint,command_created_unix_ms,command_expires_unix_ms," +
                "kind,state,attempt,lease_owner,lease_until_unix_ms,created_unix_ms," +
                "updated_unix_ms,terminal_unix_ms,last_proof_id,last_proof_outcome," +
                "last_proof_observed_unix_ms,last_proof_claim_fingerprint," +
                "last_proof_external_witness" +
                ") VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
            arrayOf<Any?>(
                "e1:$effectHex",
                capacityCommandID(commandIndex),
                ordinal,
                "OPERATION_UPDATE_UI_PREFERENCES",
                capacityCommandFingerprint(commandIndex),
                created,
                created + 60_000,
                "publish_notification",
                "succeeded",
                1,
                "capacity-worker",
                updated + 1_000,
                created,
                updated,
                updated,
                "p1:$effectHex",
                "succeeded",
                updated,
                "sha256:${effectHex.repeat(2)}",
                "capacity:$effectIndex",
            ),
        )
    }

    private fun capacityCommandCreated(commandIndex: Int): Long = NOW + 100_000 + commandIndex

    private fun capacityCommandID(commandIndex: Int): String {
        val created = capacityCommandCreated(commandIndex)
        return "m1:$created:${created + 60_000}:${commandIndex.toString(16).padStart(32, '0')}"
    }

    private fun capacityCommandFingerprint(commandIndex: Int): String =
        "sha256:" + commandIndex.toString(16).padStart(32, '0').repeat(2)

    private fun rawTableSnapshots(
        db: SQLiteDatabase,
        tables: List<String>,
    ): Map<String, List<String>> = tables.associateWith { table ->
        db.rawQuery("SELECT * FROM $table", null).use { cursor ->
            buildList {
                while (cursor.moveToNext()) {
                    add(
                        (0 until cursor.columnCount).joinToString("|") { column ->
                            when (cursor.getType(column)) {
                                android.database.Cursor.FIELD_TYPE_NULL -> "null"
                                android.database.Cursor.FIELD_TYPE_INTEGER -> "integer:${cursor.getLong(column)}"
                                android.database.Cursor.FIELD_TYPE_FLOAT ->
                                    "float:${java.lang.Double.toHexString(cursor.getDouble(column))}"
                                android.database.Cursor.FIELD_TYPE_STRING -> cursor.getString(column).let { value ->
                                    "string:${value.toByteArray(Charsets.UTF_8).size}:$value"
                                }
                                android.database.Cursor.FIELD_TYPE_BLOB -> cursor.getBlob(column).let { value ->
                                    "blob:${value.size}:" + value.joinToString("") { byte ->
                                        "%02x".format(byte.toInt() and 0xff)
                                    }
                                }
                                else -> error("unsupported SQLite field type")
                            }
                        },
                    )
                }
            }.sorted()
        }
    }

    private fun scalarStringOrNull(db: SQLiteDatabase, sql: String): String? =
        db.rawQuery(sql, null).use { cursor ->
            check(cursor.moveToFirst())
            if (cursor.isNull(0)) null else cursor.getString(0)
        }

    private fun storedEffect(db: SQLiteDatabase): AndroidHostCommandEffect =
        AndroidPlatformStateAuthoritySqlRowCodec.decode(
            requireNotNull(AndroidPlatformStateAuthoritySqliteDataAccess(db).readRows()),
        ).effect(RELOAD_EFFECT_ID)

    private fun AndroidPlatformStateAuthority.effect(
        effectID: String,
    ): AndroidHostCommandEffect = host.effectHistories.values
        .flatten()
        .single { effect -> effect.effectID == effectID }

    private fun sha256(bytes: ByteArray): ByteArray = MessageDigest.getInstance("SHA-256").digest(bytes)

    private fun sha256Fingerprint(bytes: ByteArray): String =
        "sha256:" + sha256(bytes).joinToString("") { byte ->
            "%02x".format(byte.toInt() and 0xff)
        }

    private data class ArtifactFixture(
        val write: AndroidPlatformArtifactContentWrite,
        val descriptor: AndroidTunnelArtifactDescriptor,
    )

    private data class AuthorityFixture(
        val authority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
        val artifactWrites: List<AndroidPlatformArtifactContentWrite>,
        val desiredArtifact: AndroidTunnelArtifactDescriptor,
    )

    private data class MigrationFixture(
        val authority: AndroidPlatformStateAuthority,
        val artifactWrites: List<AndroidPlatformArtifactContentWrite>,
    )

    private companion object {
        const val NOW = 2_000_000L
        const val HOST_LINEAGE = "h1:11111111111111111111111111111111"
        const val CORE_LINEAGE = "s1:22222222222222222222222222222222"
        const val PREPARE_EFFECT_ID = "e1:33333333333333333333333333333333"
        const val RELOAD_EFFECT_ID = "e1:44444444444444444444444444444444"
        const val STOP_EFFECT_ID = "e1:99999999999999999999999999999999"
        const val V5_MUTATION_ID =
            "m1:2010000:2070000:77777777777777777777777777777777"
        val EPOCH = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"a".repeat(64)}")
        val OTHER_EPOCH = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"b".repeat(64)}")
        val SERVICE = AndroidPlatformNativeRuntimeServiceIdentity(EPOCH, 1)
        val TARGET_CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("5".repeat(64), 1),
            revision = 1,
            updatedUnixMs = NOW - 200,
        )
        val DESIRED_CURSOR = AndroidTunnelSessionCursor(
            TARGET_CURSOR.ref,
            revision = 2,
            updatedUnixMs = NOW - 100,
        )
        val PENDING_CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("6".repeat(64), 2),
            revision = 1,
            updatedUnixMs = NOW - 100,
        )
    }
}

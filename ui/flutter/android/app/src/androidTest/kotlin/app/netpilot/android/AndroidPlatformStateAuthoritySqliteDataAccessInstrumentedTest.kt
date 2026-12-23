package app.netpilot.android

import android.content.ContentValues
import android.database.sqlite.SQLiteDatabase
import android.database.MatrixCursor
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import java.io.File
import java.io.FileInputStream
import java.io.FileOutputStream
import java.security.MessageDigest
import org.json.JSONObject
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.Assume.assumeTrue
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class AndroidPlatformStateAuthoritySqliteDataAccessInstrumentedTest {
    private val context = InstrumentationRegistry.getInstrumentation().targetContext

    /** Explicit regression export only: never opens the application's real Host or Core store. */
    @Test
    fun hostGcWitnessOptInExportsActualClosedSqliteThresholdPair() {
        val arguments = InstrumentationRegistry.getArguments()
        assumeTrue("explicit Host GC SQLite export opt-in required",
            arguments.getString("hostGcWitnessExport") == "true")
        val runID = requireNotNull(arguments.getString("hostGcWitnessExportRunId"))
        require(Regex("[0-9a-f]{16}").matches(runID)) { "Host GC export run ID must be 16 lowercase hex characters" }
        val noBackup = context.noBackupFilesDir.canonicalFile
        val root = File(noBackup, "host-gc-witness-export")
        check(root.canonicalFile == root.absoluteFile) { "Host GC export root must not be a symlink" }
        check((root.exists() && root.isDirectory) || root.mkdir()) { "Host GC export root unavailable" }
        val directory = File(root, runID)
        check(directory.mkdir()) { "Host GC export refuses an existing run directory" }
        val live = File(directory, "test-source.db")
        val beforeFile = File(directory, "before.db")
        val afterFile = File(directory, "after.db")
        val manifestFile = File(directory, "manifest.json")
        check(!live.exists())
        val schema = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val now = System.currentTimeMillis()
        val commands = (1..223).map { historyCommand(it, now - 10_000 + it) }
        val effects = commands.mapIndexed { index, command ->
            terminalHistoryEffect(command.ref, 1, command.createdUnixMs + 1, index + 1)
        }
        val current = historyAuthority(1, commands.associateBy { it.ref.logicalID },
            effects.associate { it.commandRef.logicalID to listOf(it) }, 1, 0)
        SQLiteDatabase.openOrCreateDatabase(live, null).use { db ->
            db.execSQL("PRAGMA foreign_keys = ON")
            db.rawQuery("PRAGMA journal_mode = DELETE", null).use {
                assertTrue(it.moveToFirst()); assertEquals("delete", it.getString(0))
            }
            db.execSQL("PRAGMA synchronous = FULL")
            AndroidPlatformStateSqliteSchema.create(db, schema)
            db.version = AndroidPlatformStateSqliteSchema.DATABASE_VERSION
            val access = AndroidPlatformStateAuthoritySqliteDataAccess(db)
            transaction(db) {
                access.insertInitial(AndroidPlatformStateAuthoritySqlRowCodec.encode(current), emptyList())
            }
            assertEquals(current, access.readAuthority())
            AndroidPlatformStateSqliteSchema.validate(db, schema)
            assertEquals(223L, tableCount(db, "host_commands"))
            assertEquals(0L, tableCount(db, "host_history_gc_witnesses"))
        }
        // Exact closed-file copies only. Neither capture consults another application's store.
        copyNewClosedDatabase(live, beforeFile)
        val beforeCaptureMs = System.currentTimeMillis()
        val incoming = historyCommand(10_000, System.currentTimeMillis() + 1_000)
        val plan = AndroidHostHistoryCompactionPolicy.plan(
            aggregate = current.host,
            pins = AndroidHostHistoryPinPolicy.derive(current.host),
            admission = AndroidHostHistoryAdmission(AndroidHostHistoryAdmissionMode.OrdinaryPublicCommand,
                commandCreatedUnixMs = listOf(incoming.createdUnixMs)),
        )
        assertTrue(plan.changed)
        val candidate = current.copy(host = plan.compactedAggregate.copy(
            version = AndroidHostStateVersion(HOST_LINEAGE, 2),
            commands = plan.compactedAggregate.commands + (incoming.ref.logicalID to incoming),
            effectHistories = plan.compactedAggregate.effectHistories + (incoming.ref.logicalID to emptyList()),
        ), dedupeFloorUnixMs = plan.compactedAggregate.dedupeFloorUnixMs)
        SQLiteDatabase.openDatabase(live.absolutePath, null, SQLiteDatabase.OPEN_READWRITE).use { db ->
            db.execSQL("PRAGMA foreign_keys = ON")
            db.rawQuery("PRAGMA journal_mode = DELETE", null).use {
                assertTrue(it.moveToFirst()); assertEquals("delete", it.getString(0))
            }
            db.execSQL("PRAGMA synchronous = FULL")
            AndroidPlatformStateSqliteSchema.validate(db, schema)
            val access = AndroidPlatformStateAuthoritySqliteDataAccess(db)
            assertEquals(current, access.readAuthority())
            assertTrue(transaction(db) { updateAuthority(access, current, candidate) })
            assertEquals(candidate, access.readAuthority())
            assertEquals(1L, tableCount(db, "host_history_gc_witnesses"))
            AndroidHostHistoryGcWitnessSqliteDataAccess(db).readWindow().single()
            AndroidPlatformStateSqliteSchema.validate(db, schema)
        }
        copyNewClosedDatabase(live, afterFile)
        val afterCaptureMs = System.currentTimeMillis()
        fun captured(file: File, time: Long, authority: AndroidPlatformStateAuthority): JSONObject =
            JSONObject().apply {
                put("file", file.name); put("file_sha256", sha256(file.readBytes()))
                put("file_bytes", file.length()); put("capture_ms", time)
                put("host_lineage", authority.hostStateVersion.lineage)
                put("host_generation", authority.hostStateVersion.generation)
            }
        val manifest = JSONObject().apply {
            put("format_version", 1); put("run_id", runID); put("sqlite_schema_version", 12)
            put("evidence_kind", "android-sqlite-authority-threshold-regression-not-real-business-retention")
            put("before", captured(beforeFile, beforeCaptureMs, current))
            put("after", captured(afterFile, afterCaptureMs, candidate))
            put("removed_command_count", plan.removedCommandLogicalIDs.size)
            put("removed_effect_count", plan.removedEffectIDs.size)
        }.toString(2).toByteArray(Charsets.UTF_8)
        check(manifestFile.createNewFile())
        FileOutputStream(manifestFile).use { it.write(manifest); it.fd.sync() }
        // No cleanup: the unique test directory is an immutable evidence artifact for Root export.
        InstrumentationRegistry.getInstrumentation().sendStatus(0, android.os.Bundle().apply {
            putString("host_gc_witness_export_directory", directory.absolutePath)
            putString("host_gc_witness_export_manifest_sha256", sha256(manifest))
        })
    }

    private fun copyNewClosedDatabase(source: File, target: File) {
        check(source.isFile && target.createNewFile()) { "Host GC export refuses missing or existing file" }
        check(listOf("-wal", "-shm", "-journal").none { File(source.path + it).exists() }) {
            "Host GC export requires a closed standalone SQLite file"
        }
        FileInputStream(source).use { input ->
            FileOutputStream(target).use { output -> input.copyTo(output); output.fd.sync() }
        }
        assertEquals(source.length(), target.length())
        assertEquals(sha256(source.readBytes()), sha256(target.readBytes()))
    }

    @Test
    fun hostGcTypedRowDigestGoldenVectorIncludesNullIntegerAndText() {
        MatrixCursor(arrayOf("c", "a", "b")).use { cursor ->
            cursor.addRow(arrayOf<Any?>("7", null, 7L))
            assertTrue(cursor.moveToFirst())
            assertEquals("745ab224369f8d8f107db8999234cf6807fa15be8c76e26661ededd0755cc126",
                AndroidHostHistoryGcWitnessSqliteDataAccess.rowDigest(cursor, "test_rows"))
        }
        MatrixCursor(arrayOf("c", "a", "b")).use { cursor ->
            cursor.addRow(arrayOf<Any?>("7", "", 7L))
            assertTrue(cursor.moveToFirst())
            assertFalse("745ab224369f8d8f107db8999234cf6807fa15be8c76e26661ededd0755cc126" ==
                AndroidHostHistoryGcWitnessSqliteDataAccess.rowDigest(cursor, "test_rows"))
        }
    }

    @Test
    fun hostGcWitnessBindsActualThresholdUnexpiredRowsAndExactBundleClosure() =
        withDatabase { db, access ->
            val now = System.currentTimeMillis()
            val commands = (1..223).map { historyCommand(it, now - 10_000 + it) }
            val effects = commands.mapIndexed { index, command ->
                terminalHistoryEffect(command.ref, 1, command.createdUnixMs + 1, index + 1)
            }
            val current = historyAuthority(1, commands.associateBy { it.ref.logicalID },
                effects.associate { it.commandRef.logicalID to listOf(it) }, 1, 0)
            transaction(db) { access.insertInitial(AndroidPlatformStateAuthoritySqlRowCodec.encode(current), emptyList()) }
            val incoming = historyCommand(10_000, now + 1_000)
            val plan = AndroidHostHistoryCompactionPolicy.plan(
                aggregate = current.host,
                pins = AndroidHostHistoryPinPolicy.derive(current.host),
                admission = AndroidHostHistoryAdmission(
                    AndroidHostHistoryAdmissionMode.OrdinaryPublicCommand,
                    commandCreatedUnixMs = listOf(incoming.createdUnixMs),
                ),
            )
            assertTrue(plan.changed)
            val candidate = current.copy(host = plan.compactedAggregate.copy(
                version = AndroidHostStateVersion(HOST_LINEAGE, 2),
                commands = plan.compactedAggregate.commands + (incoming.ref.logicalID to incoming),
                effectHistories = plan.compactedAggregate.effectHistories + (incoming.ref.logicalID to emptyList()),
            ), dedupeFloorUnixMs = plan.compactedAggregate.dedupeFloorUnixMs)
            val originalDigests = plan.removedCommandLogicalIDs.associateWith { id ->
                listOf(rowDigest(db, "host_commands", "logical_id", id),
                    rowDigest(db, "host_command_effect_manifests", "command_logical_id", id),
                    rowDigest(db, "host_command_effects", "command_logical_id", id))
            }
            assertTrue(transaction(db) { updateAuthority(access, current, candidate) })
            val witness = JSONObject(String(AndroidHostHistoryGcWitnessSqliteDataAccess(db).readWindow().single()))
            assertEquals(1L, witness.getLong("predecessor_generation"))
            assertEquals(2L, witness.getLong("candidate_generation"))
            assertEquals(plan.removedCommandLogicalIDs.size, witness.getInt("removed_command_count"))
            assertEquals(plan.removedEffectIDs.size, witness.getInt("removed_effect_count"))
            assertEquals(0, witness.getInt("transaction_pin_count"))
            assertEquals(candidate.host.dedupeFloorUnixMs, witness.getLong("after_command_floor"))
            assertEquals(candidate.host.effectHistoryFloorUnixMs, witness.getLong("after_effect_floor"))
            val bundles = witness.getJSONArray("bundles")
            for (index in 0 until bundles.length()) {
                val bundle = bundles.getJSONObject(index)
                val id = plan.removedCommandLogicalIDs.single {
                    AndroidHostHistoryGcWitnessSqliteDataAccess.identityDigest(it) == bundle.getString("identity_sha256")
                }
                assertTrue(current.host.commands.getValue(id).ref.expiresUnixMs > now)
                val hashes = originalDigests.getValue(id)
                assertEquals(hashes[0], bundle.getString("row_sha256"))
                assertEquals(hashes[1], bundle.getString("manifest_row_sha256"))
                assertEquals(hashes[2], bundle.getJSONArray("effects").getJSONObject(0).getString("row_sha256"))
                assertEquals(current.host.commands.getValue(id).terminalUnixMs, bundle.getLong("terminal_unix_ms"))
                assertEquals(0, bundle.getInt("pin_matches"))
            }
            assertEquals(candidate, access.readAuthority())
        }

    @Test
    fun hostGcWitnessInsertAndActualCommandDeleteFailuresRollbackTogether() {
        for (failureTable in listOf("host_history_gc_witnesses", "host_commands")) {
            withDatabase { db, access ->
                val (current, candidate) = witnessDeletionFixture()
                transaction(db) { access.insertInitial(AndroidPlatformStateAuthoritySqlRowCodec.encode(current), emptyList()) }
                val action = if (failureTable == "host_commands") "DELETE" else "INSERT"
                db.execSQL("CREATE TRIGGER test_witness_failure BEFORE $action ON $failureTable " +
                    "BEGIN SELECT RAISE(ABORT, 'test witness transaction failure'); END")
                assertThrows(RuntimeException::class.java) {
                    transaction(db) { updateAuthority(access, current, candidate) }
                }
                assertEquals(current, access.readAuthority())
                assertEquals(0L, tableCount(db, "host_history_gc_witnesses"))
                assertEquals(scalarLong(db, "SELECT mutation_revision FROM host_history_cardinality"),
                    scalarLong(db, "SELECT sealed_revision FROM host_history_cardinality"))
            }
        }
    }

    @Test
    fun hostGcWitnessProtectedWindowReserveAndClockRollbackAreFailClosed() =
        withDatabase { db, access ->
            val (current, candidate) = witnessDeletionFixture()
            transaction(db) { access.insertInitial(AndroidPlatformStateAuthoritySqlRowCodec.encode(current), emptyList()) }
            val now = System.currentTimeMillis()
            val protectedPayload = "{}".toByteArray()
            val statement = db.compileStatement("INSERT INTO host_history_gc_witnesses(" +
                "format_version, recorded_unix_ms, retain_until_unix_ms, host_lineage_sha256, " +
                "predecessor_generation, candidate_generation, payload_bytes, payload_sha256, payload) " +
                "VALUES(1, ?, ?, ?, ?, ?, 2, ?, ?)")
            transaction(db) {
                statement.use {
                    repeat((AndroidHostHistoryGcWitnessSqliteDataAccess.MAX_EVENTS -
                        AndroidHostHistoryGcWitnessSqliteDataAccess.RESERVE_EVENTS).toInt()) { index ->
                        it.bindLong(1, now); it.bindLong(2, now + AndroidHostHistoryGcWitnessSqliteDataAccess.WINDOW_MS)
                        it.bindString(3, "a".repeat(64)); it.bindLong(4, index.toLong() + 1)
                        it.bindLong(5, index.toLong() + 2); it.bindString(6, sha256(protectedPayload))
                        it.bindBlob(7, protectedPayload); it.executeInsert()
                    }
                }
            }
            val incoming = historyCommand(20_000, System.currentTimeMillis() + 10_000)
            val ordinary = candidate.copy(host = candidate.host.copy(
                commands = candidate.host.commands + (incoming.ref.logicalID to incoming),
                effectHistories = candidate.host.effectHistories + (incoming.ref.logicalID to emptyList()),
            ))
            assertThrows(AndroidHostHistoryGcWitnessCapacityException::class.java) {
                transaction(db) { updateAuthority(access, current, ordinary) }
            }
            assertEquals(current, access.readAuthority())
            val count = tableCount(db, "host_history_gc_witnesses")
            // Critical retained-work progression can still consume the explicit reserve.
            assertTrue(transaction(db) { updateAuthority(access, current, candidate) })
            assertEquals(count + 1, tableCount(db, "host_history_gc_witnesses"))
            // A clock rolled behind the recorded time cannot erase protected events.
            val (nextCurrent, nextCandidate) = witnessDeletionFixture()
            assertThrows(IllegalStateException::class.java) {
                transaction(db) {
                    AndroidHostHistoryGcWitnessSqliteDataAccess(db) { 0L }
                        .recordLogicalDeletion(nextCurrent.host, nextCandidate.host)
                }
            }
            assertEquals(count + 1, tableCount(db, "host_history_gc_witnesses"))
        }

    @Test
    fun hostGcWitnessV11AdditiveMigrationPreservesActualAuthorityRows() =
        SQLiteDatabase.create(null).use { db ->
            db.execSQL("PRAGMA foreign_keys = ON")
            val schema = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
            AndroidPlatformStateSqliteSchema.create(db,
                AndroidPlatformStateSqliteSchema.legacyV11CanonicalSQLForTest(schema))
            db.version = 11
            val access = AndroidPlatformStateAuthoritySqliteDataAccess(db)
            val current = witnessDeletionFixture().first
            transaction(db) { access.insertInitial(AndroidPlatformStateAuthoritySqlRowCodec.encode(current), emptyList()) }
            val command = current.host.commands.values.single()
            val before = rowDigest(db, "host_commands", "logical_id", command.ref.logicalID)
            transaction(db) { AndroidPlatformStateSqliteSchema.migrateV11ToV12(db, schema) }
            assertEquals(12, db.version)
            assertEquals(current, access.readAuthority())
            assertEquals(before, rowDigest(db, "host_commands", "logical_id", command.ref.logicalID))
            assertEquals(0L, tableCount(db, "host_history_gc_witnesses"))
            transaction(db) {
                AndroidPlatformStateSqliteSchema.migrateV12ToV13(db, schema)
                AndroidPlatformStateSqliteSchema.migrateV13ToV14(db, schema)
            }
            AndroidPlatformStateSqliteSchema.validate(db, schema)
        }

    @Test
    fun v13UpgradeKeepsGrantIndependentUiPreferencesAndRoundTripsStartupOptOut() =
        SQLiteDatabase.create(null).use { db ->
            db.execSQL("PRAGMA foreign_keys = ON")
            val schema = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
            AndroidPlatformStateSqliteSchema.create(
                db, AndroidPlatformStateSqliteSchema.legacyV13CanonicalSQLForTest(schema),
            )
            db.version = 13
            val access = AndroidPlatformStateAuthoritySqliteDataAccess(db)
            val original = witnessDeletionFixture().first.copy(
                preferences = AndroidPlatformPreferences("zh-CN", true, 7, true, "ab".repeat(32)),
            )
            transaction(db) {
                access.insertInitial(AndroidPlatformStateAuthoritySqlRowCodec.encode(original), emptyList())
            }
            transaction(db) { AndroidPlatformStateSqliteSchema.migrateV13ToV14(db, schema) }
            assertEquals(original, access.readAuthority())
            val disabled = original.copy(
                host = original.host.copy(version = AndroidHostStateVersion(HOST_LINEAGE, 2)),
                preferences = original.preferences!!.copy(generation = 8, startupSelfTestDisabled = true),
            )
            assertTrue(transaction(db) { updateAuthority(access, original, disabled) })
            assertEquals(disabled, AndroidPlatformStateAuthoritySqliteDataAccess(db).readAuthority())
            assertTrue(runCatching {
                db.execSQL("UPDATE platform_preferences SET startup_self_test_disabled=2")
            }.isFailure)
            assertEquals(disabled, access.readAuthority())
        }

    @Test
    fun v12MigrationPreservesPreferencesAndRoundTripsAnExactIntroductionCheckpoint() =
        SQLiteDatabase.create(null).use { db ->
            db.execSQL("PRAGMA foreign_keys = ON")
            val schema = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
            AndroidPlatformStateSqliteSchema.create(
                db,
                AndroidPlatformStateSqliteSchema.legacyV12CanonicalSQLForTest(schema),
            )
            db.version = 12
            val access = AndroidPlatformStateAuthoritySqliteDataAccess(db)
            val current = witnessDeletionFixture().first.copy(
                preferences = AndroidPlatformPreferences("en-US", true, 3, true),
            )
            transaction(db) {
                access.insertInitial(AndroidPlatformStateAuthoritySqlRowCodec.encode(current), emptyList())
            }

            transaction(db) {
                AndroidPlatformStateSqliteSchema.migrateV12ToV13(db, schema)
                AndroidPlatformStateSqliteSchema.migrateV13ToV14(db, schema)
            }
            assertEquals(AndroidPlatformStateSqliteSchema.DATABASE_VERSION, db.version)
            assertEquals(current, access.readAuthority())

            val checkpoint = "abcdef01".repeat(8)
            val marked = current.copy(
                host = current.host.copy(version = AndroidHostStateVersion(HOST_LINEAGE, 2)),
                preferences = AndroidPlatformPreferences("en-US", true, 4, true, checkpoint),
            )
            assertTrue(transaction(db) { updateAuthority(access, current, marked) })
            assertEquals(marked, AndroidPlatformStateAuthoritySqliteDataAccess(db).readAuthority())

            val cleared = marked.copy(
                host = marked.host.copy(version = AndroidHostStateVersion(HOST_LINEAGE, 3)),
                preferences = AndroidPlatformPreferences("en-US", true, 5, true),
            )
            assertTrue(transaction(db) { updateAuthority(access, marked, cleared) })
            assertEquals(cleared, AndroidPlatformStateAuthoritySqliteDataAccess(db).readAuthority())
        }

    @Test
    fun hostGcWitnessByteBoundAndExpiredWitnessDeleteFailureAreAtomic() {
        for (byteCapacity in listOf(true, false)) {
            withDatabase { db, access ->
                val (current, candidate) = witnessDeletionFixture()
                transaction(db) { access.insertInitial(AndroidPlatformStateAuthoritySqlRowCodec.encode(current), emptyList()) }
                val now = System.currentTimeMillis()
                val bytes = if (byteCapacity) ByteArray(1024 * 1024) else "{}".toByteArray()
                val recorded = if (byteCapacity) now else now - AndroidHostHistoryGcWitnessSqliteDataAccess.WINDOW_MS - 1_000
                transaction(db) {
                    repeat(if (byteCapacity) 8 else 1) { index ->
                        db.insertOrThrow("host_history_gc_witnesses", null, ContentValues().apply {
                            put("format_version", 1); put("recorded_unix_ms", recorded)
                            put("retain_until_unix_ms", recorded + AndroidHostHistoryGcWitnessSqliteDataAccess.WINDOW_MS)
                            put("host_lineage_sha256", "a".repeat(64))
                            put("predecessor_generation", index + 1); put("candidate_generation", index + 2)
                            put("payload_bytes", bytes.size); put("payload_sha256", sha256(bytes)); put("payload", bytes)
                        })
                    }
                }
                if (!byteCapacity) db.execSQL("CREATE TRIGGER test_witness_delete_failure " +
                    "BEFORE DELETE ON host_history_gc_witnesses BEGIN SELECT RAISE(ABORT, 'delete failure'); END")
                assertThrows(RuntimeException::class.java) {
                    transaction(db) { updateAuthority(access, current, candidate) }
                }
                assertEquals(current, access.readAuthority())
                assertEquals(if (byteCapacity) 8L else 1L, tableCount(db, "host_history_gc_witnesses"))
            }
        }
    }

    @Test
    fun hostGcWitnessPositiveClockRollbackDoesNotExpireProtectedEvidence() =
        withDatabase { db, access ->
            val (current, candidate) = witnessDeletionFixture()
            transaction(db) { access.insertInitial(AndroidPlatformStateAuthoritySqlRowCodec.encode(current), emptyList()) }
            val now = System.currentTimeMillis()
            val bytes = "{}".toByteArray()
            db.insertOrThrow("host_history_gc_witnesses", null, ContentValues().apply {
                put("format_version", 1); put("recorded_unix_ms", now)
                put("retain_until_unix_ms", now + AndroidHostHistoryGcWitnessSqliteDataAccess.WINDOW_MS)
                put("host_lineage_sha256", "a".repeat(64)); put("predecessor_generation", 1)
                put("candidate_generation", 2); put("payload_bytes", bytes.size)
                put("payload_sha256", sha256(bytes)); put("payload", bytes)
            })
            assertThrows(IllegalStateException::class.java) {
                transaction(db) {
                    updateAuthority(AndroidPlatformStateAuthoritySqliteDataAccess(db) { now - 60_000 },
                        current, candidate)
                }
            }
            assertEquals(1L, tableCount(db, "host_history_gc_witnesses"))
            assertEquals(current, access.readAuthority())
        }

    private fun witnessDeletionFixture(): Pair<AndroidPlatformStateAuthority, AndroidPlatformStateAuthority> {
        val command = historyCommand(55, System.currentTimeMillis() - 10_000)
        val effect = terminalHistoryEffect(command.ref, 1, command.createdUnixMs + 1, 55)
        val current = historyAuthority(1, mapOf(command.ref.logicalID to command),
            mapOf(command.ref.logicalID to listOf(effect)), 1, 0)
        val candidate = current.copy(host = current.host.copy(
            version = AndroidHostStateVersion(HOST_LINEAGE, 2), commands = emptyMap(),
            effectHistories = emptyMap(), dedupeFloorUnixMs = command.createdUnixMs,
            effectHistoryFloorUnixMs = effect.createdUnixMs,
        ), dedupeFloorUnixMs = command.createdUnixMs)
        return current to candidate
    }

    private fun updateAuthority(access: AndroidPlatformStateAuthoritySqliteDataAccess,
        current: AndroidPlatformStateAuthority, candidate: AndroidPlatformStateAuthority): Boolean =
        access.updateExpected(current.hostStateVersion,
            AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle),
            rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(candidate), artifactWrites = emptyList())

    private fun rowDigest(db: SQLiteDatabase, table: String, column: String, id: String): String =
        db.rawQuery("SELECT * FROM $table WHERE $column = ?", arrayOf(id)).use {
            assertTrue(it.moveToFirst())
            val digest = AndroidHostHistoryGcWitnessSqliteDataAccess.rowDigest(it, table)
            assertFalse(it.moveToNext())
            digest
        }

    @Test
    fun authorityVersionCommitDoesNotRewriteUnchangedHostHistory() =
        withDatabase { db, access ->
            val artifacts = (0 until ARTIFACT_CAPACITY).map(::artifact)
            val current = pendingPermissionAuthority(artifacts)
            val candidate = current.copy(
                host = current.host.copy(
                    version = AndroidHostStateVersion(HOST_LINEAGE, current.hostStateVersion.generation + 1),
                ),
            )
            transaction(db) {
                access.insertInitial(
                    AndroidPlatformStateAuthoritySqlRowCodec.encode(current),
                    artifacts.map(ArtifactFixture::write),
                )
            }
            val retainedTables = listOf(
                "host_commands", "host_command_effects", "host_command_effect_manifests",
            )
            for (table in retainedTables) {
                for (operation in listOf("DELETE", "UPDATE", "INSERT")) {
                    db.execSQL(
                        "CREATE TRIGGER test_preserve_${table}_$operation BEFORE $operation ON $table " +
                            "BEGIN SELECT RAISE(ABORT, 'unchanged history rewritten'); END",
                    )
                }
            }

            assertTrue(transaction(db) {
                access.updateExpected(
                    expectedVersion = current.hostStateVersion,
                    expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle),
                    rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(candidate),
                    artifactWrites = emptyList(),
                )
            })
            assertEquals(candidate, access.readAuthority())
        }

    @Test
    fun authorityCommitRejectsCommandTamperingAfterItsPredecessorRead() =
        withDatabase { db, access ->
            val command = historyCommand(index = 1, createdUnixMs = HISTORY_OLD_COMMAND_CREATED)
            val current = historyAuthority(
                generation = 1,
                commands = mapOf(command.ref.logicalID to command),
                effects = mapOf(command.ref.logicalID to emptyList()),
                commandFloorUnixMs = 1,
                effectFloorUnixMs = 0,
            )
            val candidate = current.copy(
                host = current.host.copy(version = AndroidHostStateVersion(HOST_LINEAGE, 2)),
            )
            transaction(db) {
                access.insertInitial(AndroidPlatformStateAuthoritySqlRowCodec.encode(current), emptyList())
            }
            // Mutation after the cached predecessor is used must still fail the final physical
            // equality check, rolling back both HostVersion and the unexpected command write.
            db.execSQL(
                "CREATE TRIGGER tamper_command_after_version AFTER UPDATE ON platform_meta " +
                    "BEGIN UPDATE host_commands SET result_json = '{\"unexpected\":true}'; END",
            )

            val error = assertThrows(AndroidPlatformStateStoreCorruptException::class.java) {
                transaction(db) {
                    access.updateExpected(
                        expectedVersion = current.hostStateVersion,
                        expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle),
                        rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(candidate),
                        artifactWrites = emptyList(),
                    )
                }
            }

            assertEquals("platform authority rows changed during their transaction", error.message)
            assertEquals(current, access.readAuthority())
            assertEquals(
                scalarLong(db, "SELECT mutation_revision FROM host_history_cardinality"),
                scalarLong(db, "SELECT sealed_revision FROM host_history_cardinality"),
            )
        }

    @Test
    fun fullArtifactTableAtomicallyReplacesReleasedContentBeforeWritingItsSuccessor() =
        withDatabase { db, access ->
            val initialArtifacts = (0 until ARTIFACT_CAPACITY).map(::artifact)
            val replacement = artifact(ARTIFACT_CAPACITY)
            val retainedCommand = historyCommand(22, HISTORY_RETAINED_COMMAND_CREATED)
            val retainedEffect = terminalHistoryEffect(retainedCommand.ref, 1,
                HISTORY_RETAINED_EFFECT_CREATED, 22)
            val currentBase = authority(
                generation = 1,
                epoch = 1,
                artifacts = initialArtifacts,
            )
            val current = currentBase.copy(host = currentBase.host.copy(
                commands = mapOf(retainedCommand.ref.logicalID to retainedCommand),
                effectHistories = mapOf(retainedCommand.ref.logicalID to listOf(retainedEffect)),
            ))
            val candidateBase = authority(
                generation = 2,
                epoch = 2,
                artifacts = initialArtifacts.drop(1) + replacement,
            )
            val candidate = candidateBase.copy(host = candidateBase.host.copy(
                commands = current.host.commands, effectHistories = current.host.effectHistories,
            ))
            val install = AndroidPlatformStateAuthorityInstall(
                authority = current,
                artifactWrites = initialArtifacts.map(ArtifactFixture::write),
            )
            val commit = AndroidPlatformStateAuthorityCommit(
                expectedHostStateVersion = current.hostStateVersion,
                expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                    current.host.artifactLifecycle,
                ),
                authority = candidate,
                artifactWrites = listOf(replacement.write),
            )

            transaction(db) {
                access.insertInitial(
                    AndroidPlatformStateAuthoritySqlRowCodec.encode(install.authority),
                    install.artifactWrites,
                )
            }
            assertEquals(ARTIFACT_CAPACITY.toLong(), artifactCount(db))

            val committed = transaction(db) {
                access.updateExpected(
                    expectedVersion = commit.expectedHostStateVersion,
                    expectedArtifactFence = commit.expectedArtifactFence,
                    rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(commit.authority),
                    artifactWrites = commit.artifactWrites,
                )
            }

            assertTrue(committed)
            assertEquals(ARTIFACT_CAPACITY.toLong(), artifactCount(db))
            assertNull(access.readArtifact(initialArtifacts.first().write.identity))
            assertArrayEquals(
                replacement.write.bytes(),
                access.readArtifact(replacement.write.identity),
            )
            assertEquals(
                candidate,
                AndroidPlatformStateAuthoritySqlRowCodec.decode(requireNotNull(access.readRows())),
            )
            assertEquals(0L, tableCount(db, "host_history_gc_witnesses"))
        }

    @Test
    fun impossibleFinalCapacityRollsBackEveryReleasedPinAndCandidateWrite() =
        withDatabase { db, access ->
            val initialArtifacts = (0 until ARTIFACT_CAPACITY).map(::artifact)
            val extra = artifact(ARTIFACT_CAPACITY)
            val current = authority(
                generation = 1,
                epoch = 1,
                artifacts = initialArtifacts,
            )
            val impossible = authority(
                generation = 2,
                epoch = 2,
                artifacts = initialArtifacts + extra,
            )
            val install = AndroidPlatformStateAuthorityInstall(
                authority = current,
                artifactWrites = initialArtifacts.map(ArtifactFixture::write),
            )
            val commit = AndroidPlatformStateAuthorityCommit(
                expectedHostStateVersion = current.hostStateVersion,
                expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                    current.host.artifactLifecycle,
                ),
                authority = impossible,
                artifactWrites = listOf(extra.write),
            )
            val impossibleRows = AndroidPlatformStateAuthoritySqlRowCodec.encode(commit.authority)
            assertEquals(
                ARTIFACT_CAPACITY + 1,
                impossibleRows.artifactLifecycle.descriptorPins.size,
            )
            transaction(db) {
                access.insertInitial(
                    AndroidPlatformStateAuthoritySqlRowCodec.encode(install.authority),
                    install.artifactWrites,
                )
            }

            assertThrows(AndroidPlatformStateStoreValidationException::class.java) {
                transaction(db) {
                    access.updateExpected(
                        expectedVersion = commit.expectedHostStateVersion,
                        expectedArtifactFence = commit.expectedArtifactFence,
                        rows = impossibleRows,
                        artifactWrites = commit.artifactWrites,
                    )
                }
            }

            assertFalse(db.inTransaction())
            assertEquals(ARTIFACT_CAPACITY.toLong(), artifactCount(db))
            assertNull(access.readArtifact(extra.write.identity))
            initialArtifacts.forEach { fixture ->
                assertArrayEquals(fixture.write.bytes(), access.readArtifact(fixture.write.identity))
            }
            assertEquals(
                current,
                AndroidPlatformStateAuthoritySqlRowCodec.decode(requireNotNull(access.readRows())),
            )
        }

    @Test
    fun reclaimFailureRollsBackPendingPermissionCascadeAndExactStartOwnership() =
        withDatabase { db, access ->
            val initialArtifacts = (0 until ARTIFACT_CAPACITY).map(::artifact)
            val extra = artifact(ARTIFACT_CAPACITY)
            val current = pendingPermissionAuthority(initialArtifacts)
            val impossible = current.copy(
                host = current.host.copy(
                    version = AndroidHostStateVersion(HOST_LINEAGE, 2),
                    artifactLifecycle = current.host.artifactLifecycle.copy(
                        epoch = current.host.artifactLifecycle.epoch + 1,
                        retainedArtifacts = current.host.artifactLifecycle.retainedArtifacts +
                            extra.descriptor,
                    ),
                ),
            )
            val install = AndroidPlatformStateAuthorityInstall(
                authority = current,
                artifactWrites = initialArtifacts.map(ArtifactFixture::write),
            )
            val commit = AndroidPlatformStateAuthorityCommit(
                expectedHostStateVersion = current.hostStateVersion,
                expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                    current.host.artifactLifecycle,
                ),
                authority = impossible,
                artifactWrites = listOf(extra.write),
            )
            val impossibleRows = AndroidPlatformStateAuthoritySqlRowCodec.encode(commit.authority)
            assertEquals(
                ARTIFACT_CAPACITY + 1,
                impossibleRows.artifactLifecycle.descriptorPins.size,
            )
            transaction(db) {
                access.insertInitial(
                    AndroidPlatformStateAuthoritySqlRowCodec.encode(install.authority),
                    install.artifactWrites,
                )
            }

            assertThrows(AndroidPlatformStateStoreValidationException::class.java) {
                transaction(db) {
                    access.updateExpected(
                        expectedVersion = commit.expectedHostStateVersion,
                        expectedArtifactFence = commit.expectedArtifactFence,
                        rows = impossibleRows,
                        artifactWrites = commit.artifactWrites,
                    )
                }
            }

            assertEquals(1L, tableCount(db, "tunnel_session"))
            assertEquals(1L, tableCount(db, "vpn_permission_requests"))
            assertEquals(1L, tableCount(db, "host_command_effects"))
            assertEquals(1L, tableCount(db, "host_command_effect_manifests"))
            assertEquals(1L, tableCount(db, "host_lifecycle_ownership"))
            assertEquals(ARTIFACT_CAPACITY.toLong(), artifactCount(db))
            assertEquals(
                current,
                AndroidPlatformStateAuthoritySqlRowCodec.decode(requireNotNull(access.readRows())),
            )
        }

    @Test
    fun dualHistoryFloorCasSurvivesReopenAndRejectsCommandOrEffectRevival() {
        val oldCommand = historyCommand(index = 1, createdUnixMs = HISTORY_OLD_COMMAND_CREATED)
        val oldEffect = terminalHistoryEffect(
            commandRef = oldCommand.ref,
            ordinal = 1,
            createdUnixMs = HISTORY_OLD_EFFECT_CREATED,
            index = 1,
        )
        val retainedCommand = historyCommand(
            index = 2,
            createdUnixMs = HISTORY_RETAINED_COMMAND_CREATED,
        )
        val retainedEffect = terminalHistoryEffect(
            commandRef = retainedCommand.ref,
            ordinal = 1,
            createdUnixMs = HISTORY_RETAINED_EFFECT_CREATED,
            index = 2,
        )
        val current = historyAuthority(
            generation = 1,
            commands = linkedMapOf(
                oldCommand.ref.logicalID to oldCommand,
                retainedCommand.ref.logicalID to retainedCommand,
            ),
            effects = linkedMapOf(
                oldCommand.ref.logicalID to listOf(oldEffect),
                retainedCommand.ref.logicalID to listOf(retainedEffect),
            ),
            commandFloorUnixMs = 1,
            effectFloorUnixMs = 0,
        )
        val candidate = historyAuthority(
            generation = 2,
            commands = mapOf(retainedCommand.ref.logicalID to retainedCommand),
            effects = mapOf(retainedCommand.ref.logicalID to listOf(retainedEffect)),
            commandFloorUnixMs = oldCommand.createdUnixMs,
            effectFloorUnixMs = oldEffect.createdUnixMs,
        )
        val schema = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val databaseFile = context.cacheDir.resolve(
            "authority-history-floor-${System.nanoTime()}.db",
        )
        var gcWitnessBeforeClose: ByteArray? = null

        try {
            SQLiteDatabase.openOrCreateDatabase(databaseFile, null).use { db ->
                db.execSQL("PRAGMA foreign_keys = ON")
                AndroidPlatformStateSqliteSchema.create(db, schema)
                db.version = AndroidPlatformStateSqliteSchema.DATABASE_VERSION
                val access = AndroidPlatformStateAuthoritySqliteDataAccess(db)
                transaction(db) {
                    access.insertInitial(
                        AndroidPlatformStateAuthoritySqlRowCodec.encode(current),
                        emptyList(),
                    )
                }

                // A self-consistent candidate cannot silently delete terminal identities while
                // keeping their replay floors unchanged. Reject before any durable row changes.
                val unfencedDeletion = candidate.copy(
                    host = candidate.host.copy(
                        dedupeFloorUnixMs = current.host.dedupeFloorUnixMs,
                        effectHistoryFloorUnixMs = current.host.effectHistoryFloorUnixMs,
                    ),
                    dedupeFloorUnixMs = current.dedupeFloorUnixMs,
                )
                assertThrows(AndroidPlatformStateStoreValidationException::class.java) {
                    transaction(db) {
                        access.updateExpected(
                            expectedVersion = current.hostStateVersion,
                            expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                                current.host.artifactLifecycle,
                            ),
                            rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(unfencedDeletion),
                            artifactWrites = emptyList(),
                        )
                    }
                }
                assertEquals(current, decodeAuthority(access))
                assertEquals(2L, tableCount(db, "host_commands"))
                assertEquals(2L, tableCount(db, "host_command_effect_manifests"))
                assertEquals(2L, tableCount(db, "host_command_effects"))

                val committed = transaction(db) {
                    access.updateExpected(
                        expectedVersion = current.hostStateVersion,
                        expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                            current.host.artifactLifecycle,
                        ),
                        rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(candidate),
                        artifactWrites = emptyList(),
                    )
                }

                assertTrue(committed)
                assertEquals(candidate, decodeAuthority(access))
                assertEquals(1L, tableCount(db, "host_commands"))
                assertEquals(1L, tableCount(db, "host_command_effects"))
                gcWitnessBeforeClose = AndroidHostHistoryGcWitnessSqliteDataAccess(db).readWindow().single()
            }

            SQLiteDatabase.openDatabase(
                databaseFile.absolutePath,
                null,
                SQLiteDatabase.OPEN_READWRITE,
            ).use { db ->
                db.execSQL("PRAGMA foreign_keys = ON")
                AndroidPlatformStateSqliteSchema.validate(db, schema)
                val access = AndroidPlatformStateAuthoritySqliteDataAccess(db)
                val reopened = decodeAuthority(access)
                assertEquals(candidate, reopened)
                assertArrayEquals(requireNotNull(gcWitnessBeforeClose),
                    AndroidHostHistoryGcWitnessSqliteDataAccess(db).readWindow().single())
                assertEquals(oldCommand.createdUnixMs, reopened.host.dedupeFloorUnixMs)
                assertEquals(oldEffect.createdUnixMs, reopened.host.effectHistoryFloorUnixMs)
                assertEquals(1L, tableCount(db, "host_commands"))
                assertEquals(1L, tableCount(db, "host_command_effect_manifests"))
                assertEquals(1L, tableCount(db, "host_command_effects"))
                assertFalse(db.rawQuery("PRAGMA foreign_key_check", null).use { it.moveToFirst() })

                val currentRows = AndroidPlatformStateAuthoritySqlRowCodec.encode(current)
                val retainedRows = AndroidPlatformStateAuthoritySqlRowCodec.encode(candidate)
                val commandRevivalRows = currentRows.copy(
                    base = currentRows.base.copy(
                        meta = retainedRows.base.meta.copy(hostGeneration = 3),
                    ),
                    artifactLifecycle = retainedRows.artifactLifecycle,
                )
                val commandRevival = assertThrows(
                    AndroidPlatformStateAuthoritySqlRowsException::class.java,
                ) {
                    transaction(db) {
                        access.updateExpected(
                            expectedVersion = candidate.hostStateVersion,
                            expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                                candidate.host.artifactLifecycle,
                            ),
                            rows = commandRevivalRows,
                            artifactWrites = emptyList(),
                        )
                    }
                }
                val commandRevivalMessages = failureMessages(commandRevival)
                assertTrue(
                    commandRevivalMessages,
                    commandRevivalMessages.contains(
                        "host command is older than the dedupe floor",
                    ),
                )

                val revivedOldEffect = terminalHistoryEffect(
                    commandRef = retainedCommand.ref,
                    ordinal = 2,
                    createdUnixMs = oldEffect.createdUnixMs,
                    index = 1,
                )
                val effectRevivalHostRows = AndroidHostDurableSqlRowsCodec.encode(
                    AndroidHostDurableSqlProjection(
                        commands = mapOf(retainedCommand.ref.logicalID to retainedCommand),
                        effectHistories = mapOf(
                            retainedCommand.ref.logicalID to listOf(
                                retainedEffect,
                                revivedOldEffect,
                            ),
                        ),
                        lifecycleOwnership = candidate.host.lifecycleOwnership,
                    ),
                )
                val effectRevivalRows = retainedRows.copy(
                    base = retainedRows.base.copy(
                        meta = retainedRows.base.meta.copy(hostGeneration = 3),
                    ),
                    host = effectRevivalHostRows,
                )
                val effectRevival = assertThrows(
                    AndroidPlatformStateAuthoritySqlRowsException::class.java,
                ) {
                    transaction(db) {
                        access.updateExpected(
                            expectedVersion = candidate.hostStateVersion,
                            expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                                candidate.host.artifactLifecycle,
                            ),
                            rows = effectRevivalRows,
                            artifactWrites = emptyList(),
                        )
                    }
                }
                val effectRevivalMessages = failureMessages(effectRevival)
                assertTrue(
                    effectRevivalMessages,
                    effectRevivalMessages.contains(
                        "effect history is at or below its eviction floor",
                    ),
                )

                assertEquals(candidate, decodeAuthority(access))
                assertEquals(2L, scalarLong(db, "SELECT host_generation FROM platform_meta"))
                assertEquals(
                    oldCommand.createdUnixMs,
                    scalarLong(db, "SELECT dedupe_floor_unix_ms FROM platform_meta"),
                )
                assertEquals(
                    oldEffect.createdUnixMs,
                    scalarLong(db, "SELECT effect_history_floor_unix_ms FROM platform_meta"),
                )
                assertEquals(1L, tableCount(db, "host_commands"))
                assertEquals(1L, tableCount(db, "host_command_effects"))
                assertFalse(db.rawQuery("PRAGMA foreign_key_check", null).use { it.moveToFirst() })
            }
        } finally {
            listOf("", "-journal", "-wal", "-shm").forEach { suffix ->
                databaseFile.parentFile?.resolve(databaseFile.name + suffix)?.delete()
            }
        }
    }

    @Test
    fun authoritativeHostEffectReaderRejectsWrongStorageTypesAndNonCanonicalBoolean() {
        val corruptions = listOf(
            Triple(
                "kind",
                ContentValues().apply { put("kind", byteArrayOf(1)) },
                "kind is not stored as SQLite TEXT",
            ),
            Triple(
                "attempt",
                ContentValues().apply { put("attempt", byteArrayOf(1)) },
                "attempt is not stored as SQLite INTEGER",
            ),
            Triple(
                "last_proof_permission_result",
                ContentValues().apply { put("last_proof_permission_result", byteArrayOf(1)) },
                "last_proof_permission_result is not stored as SQLite INTEGER",
            ),
            Triple(
                "last_proof_permission_result",
                ContentValues().apply { put("last_proof_permission_result", 4_294_967_297L) },
                "last_proof_permission_result is not a SQLite boolean: 4294967297",
            ),
        )
        corruptions.forEachIndexed { index, (column, values, expectedMessage) ->
            withDatabase { db, access ->
                val command = historyCommand(
                    index = 100 + index,
                    createdUnixMs = HISTORY_RETAINED_COMMAND_CREATED + index,
                )
                val effect = terminalHistoryEffect(
                    commandRef = command.ref,
                    ordinal = 1,
                    createdUnixMs = HISTORY_RETAINED_EFFECT_CREATED + index,
                    index = 100 + index,
                )
                val authority = historyAuthority(
                    generation = 1,
                    commands = mapOf(command.ref.logicalID to command),
                    effects = mapOf(command.ref.logicalID to listOf(effect)),
                    commandFloorUnixMs = 1,
                    effectFloorUnixMs = 1,
                )
                transaction(db) {
                    access.insertInitial(
                        AndroidPlatformStateAuthoritySqlRowCodec.encode(authority),
                        emptyList(),
                    )
                }
                val validRows = requireNotNull(access.readRows())
                assertEquals(effect.effectID, validRows.host.effects.single().effectID)
                assertEquals(authority, AndroidPlatformStateAuthoritySqlRowCodec.decode(validRows))

                db.execSQL("PRAGMA ignore_check_constraints = ON")
                try {
                    val changed = db.update(
                        "host_command_effects",
                        values,
                        "effect_id = ?",
                        arrayOf(effect.effectID),
                    )
                    assertEquals(1, changed)
                } finally {
                    db.execSQL("PRAGMA ignore_check_constraints = OFF")
                }

                val failure = assertThrows(AndroidHostDurableSqliteDataAccessException::class.java) {
                    access.readRows()
                }
                val messages = failureMessages(failure)
                assertTrue(messages, messages.contains(expectedMessage))
            }
        }
    }

    @Test
    fun differentialAdmissionRejectsForgedManifestCardinalityWithoutPublishingAnyProjection() =
        withDatabase { db, access ->
            val current = authority(generation = 1, epoch = 1, artifacts = emptyList())
            val createdUnixMs = COMMAND_CREATED + 2_000_000L
            val expiresUnixMs = createdUnixMs + 60_000L
            val ref = AndroidHostCommandRef(
                logicalID = "m1:$createdUnixMs:$expiresUnixMs:${"f".repeat(32)}",
                operation = AndroidHostCommandOperation.StartTunnel,
                payloadFingerprint = EMPTY_OBJECT_FINGERPRINT,
                createdUnixMs = createdUnixMs,
                expiresUnixMs = expiresUnixMs,
            )
            val command = AndroidHostCommandRecord(
                ref = ref,
                canonicalPayload = "{}",
                phase = AndroidHostCommandPhase.Preparing,
                state = AndroidHostCommandState.Running,
                createdUnixMs = createdUnixMs,
                updatedUnixMs = createdUnixMs,
                terminalUnixMs = null,
                targetSession = SESSION_CURSOR,
            )
            val transition = AndroidPlatformStateAuthorityTransitionPolicy.reserveStart(
                current = current,
                command = command,
                prepareEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1),
                nowUnixMs = createdUnixMs + 1,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            val admission = requireNotNull(
                AndroidPlatformStateAppendAdmissionPolicy.classify(
                    current,
                    transition.transaction,
                ),
            )
            val expectedRows = AndroidPlatformStateAuthoritySqlRowCodec.encode(current)
            val candidateRows = AndroidPlatformStateAuthoritySqlRowCodec.encode(
                transition.transaction.authority,
            )
            val forgedRows = candidateRows.copy(
                host = candidateRows.host.copy(
                    effectManifests = candidateRows.host.effectManifests.map { manifest ->
                        if (manifest.command.logicalID == ref.logicalID) {
                            manifest.copy(effectCount = 2, lastOrdinal = 2)
                        } else {
                            manifest
                        }
                    },
                ),
            )
            assertEquals(1, candidateRows.host.effects.count { it.command.logicalID == ref.logicalID })
            assertEquals(
                2L,
                forgedRows.host.effectManifests.single {
                    it.command.logicalID == ref.logicalID
                }.effectCount,
            )
            transaction(db) { access.insertInitial(expectedRows, emptyList()) }

            val failure = assertThrows(AndroidHostDurableSqlRowsException::class.java) {
                transaction(db) {
                    access.appendAdmissionExpected(
                        expectedVersion = current.hostStateVersion,
                        expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                            current.host.artifactLifecycle,
                        ),
                        expectedRows = expectedRows,
                        rows = forgedRows,
                        admission = admission,
                    )
                }
            }

            assertTrue(
                failureMessages(failure),
                failureMessages(failure).contains(
                    "append admission effect history does not match its manifest",
                ),
            )
            assertEquals(current, decodeAuthority(access))
            assertEquals(
                current.hostStateVersion.generation,
                scalarLong(db, "SELECT host_generation FROM platform_meta WHERE singleton = 1"),
            )
            assertEquals(0L, scalarLong(
                db,
                "SELECT count(*) FROM host_commands WHERE logical_id = '${ref.logicalID}'",
            ))
            assertEquals(0L, scalarLong(
                db,
                "SELECT count(*) FROM host_command_effect_manifests " +
                    "WHERE command_logical_id = '${ref.logicalID}'",
            ))
            assertEquals(0L, scalarLong(
                db,
                "SELECT count(*) FROM host_command_effects " +
                    "WHERE command_logical_id = '${ref.logicalID}'",
            ))
            assertEquals(1L, tableCount(db, "host_lifecycle_ownership"))
            assertEquals(1L, tableCount(db, "artifact_lifecycle_state"))
        }

    @Test
    fun differentialAdmissionRejectsUnsealedRetainedManifestTamperInConstantTime() =
        withDatabase { db, access ->
            val retained = historyCommand(
                index = 7,
                createdUnixMs = HISTORY_RETAINED_COMMAND_CREATED,
            )
            val current = historyAuthority(
                generation = 1,
                commands = mapOf(retained.ref.logicalID to retained),
                effects = mapOf(retained.ref.logicalID to emptyList()),
                commandFloorUnixMs = 1,
                effectFloorUnixMs = 1,
            )
            val fixture = startAdmissionFixture(current, index = 7)
            transaction(db) { access.insertInitial(fixture.expectedRows, emptyList()) }

            db.execSQL(
                "UPDATE host_command_effect_manifests SET effect_count = 1, last_ordinal = 1 " +
                    "WHERE command_logical_id = '${retained.ref.logicalID}'",
            )
            assertTrue(
                scalarLong(db, "SELECT mutation_revision FROM host_history_cardinality") !=
                    scalarLong(db, "SELECT sealed_revision FROM host_history_cardinality"),
            )

            val failure = assertThrows(AndroidHostDurableSqliteDataAccessException::class.java) {
                transaction(db) {
                    access.appendAdmissionExpected(
                        current.hostStateVersion,
                        AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle),
                        fixture.expectedRows,
                        fixture.candidateRows,
                        fixture.admission,
                    )
                }
            }
            assertTrue(
                failureMessages(failure),
                failureMessages(failure).contains("changed outside their sealed Authority transaction"),
            )
            assertEquals(1L, scalarLong(db, "SELECT host_generation FROM platform_meta"))
            assertEquals(
                0L,
                scalarLong(
                    db,
                    "SELECT count(*) FROM host_commands " +
                        "WHERE logical_id = '${fixture.commandLogicalID}'",
                ),
            )
        }

    @Test
    fun differentialAdmissionRejectsFloorChangesWithoutEviction() =
        withDatabase { db, access ->
            val current = authority(generation = 1, epoch = 1, artifacts = emptyList())
            val fixture = startAdmissionFixture(current, index = 9)
            transaction(db) { access.insertInitial(fixture.expectedRows, emptyList()) }
            val oldMeta = fixture.expectedRows.base.meta
            val metas = listOf(
                fixture.candidateRows.base.meta.copy(dedupeFloorUnixMs = 0),
                fixture.candidateRows.base.meta.copy(
                    dedupeFloorUnixMs = oldMeta.dedupeFloorUnixMs + 1,
                ),
                fixture.candidateRows.base.meta.copy(
                    effectHistoryFloorUnixMs = oldMeta.effectHistoryFloorUnixMs + 1,
                ),
            )
            for (meta in metas) {
                val unsafe = fixture.candidateRows.copy(
                    base = fixture.candidateRows.base.copy(meta = meta),
                )
                assertThrows(AndroidPlatformStateStoreValidationException::class.java) {
                    transaction(db) {
                        access.appendAdmissionExpected(
                            current.hostStateVersion,
                            AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle),
                            fixture.expectedRows,
                            unsafe,
                            fixture.admission,
                        )
                    }
                }
                assertEquals(current, decodeAuthority(access))
                assertEquals(0L, tableCount(db, "host_commands"))
                assertEquals(0L, tableCount(db, "host_command_effects"))
                assertEquals(
                    scalarLong(db, "SELECT mutation_revision FROM host_history_cardinality"),
                    scalarLong(db, "SELECT sealed_revision FROM host_history_cardinality"),
                )
            }
        }

    @Test
    fun differentialAdmissionRejectsAfterInsertEffectTamperAndRollsBackSeal() =
        withDatabase { db, access ->
            val current = authority(generation = 1, epoch = 1, artifacts = emptyList())
            val fixture = startAdmissionFixture(current, index = 8)
            transaction(db) { access.insertInitial(fixture.expectedRows, emptyList()) }
            db.execSQL(
                "CREATE TRIGGER tamper_appended_effect AFTER INSERT ON host_command_effects " +
                    "WHEN NEW.command_logical_id = '${fixture.commandLogicalID}' " +
                    "BEGIN UPDATE host_command_effects " +
                    "SET updated_unix_ms = updated_unix_ms + 1 " +
                    "WHERE effect_id = NEW.effect_id; END",
            )

            assertThrows(AndroidHostDurableSqliteDataAccessException::class.java) {
                transaction(db) {
                    access.appendAdmissionExpected(
                        current.hostStateVersion,
                        AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle),
                        fixture.expectedRows,
                        fixture.candidateRows,
                        fixture.admission,
                    )
                }
            }

            assertEquals(current, decodeAuthority(access))
            assertEquals(
                scalarLong(db, "SELECT mutation_revision FROM host_history_cardinality"),
                scalarLong(db, "SELECT sealed_revision FROM host_history_cardinality"),
            )
            assertEquals(
                0L,
                scalarLong(
                    db,
                    "SELECT count(*) FROM host_command_effects " +
                        "WHERE command_logical_id = '${fixture.commandLogicalID}'",
                ),
            )
        }

    private fun authority(
        generation: Long,
        epoch: Long,
        artifacts: List<ArtifactFixture>,
    ): AndroidPlatformStateAuthority {
        val lifecycle = AndroidTunnelArtifactLifecycle.restoreStopped(
            cursor = SESSION_CURSOR,
            retainedArtifacts = artifacts.mapTo(linkedSetOf(), ArtifactFixture::descriptor),
            epoch = epoch,
        )
        return AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = AndroidHostStateVersion(HOST_LINEAGE, generation),
                commands = emptyMap(),
                effectHistories = emptyMap(),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                artifactLifecycle = lifecycle,
                tunnelPhase = AndroidTunnelSessionPhase.Stopped,
                dedupeFloorUnixMs = 1,
            ),
            tunnelSession = AndroidTunnelSession(
                phase = AndroidTunnelSessionPhase.Stopped,
                ref = SESSION_CURSOR.ref,
                revision = SESSION_CURSOR.revision,
                config = null,
                configHash = null,
                profileID = null,
                smartRouting = null,
                clashPort = null,
                updatedAt = SESSION_CURSOR.updatedUnixMs,
            ),
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", true, 1),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 1,
        )
    }

    private fun startAdmissionFixture(
        current: AndroidPlatformStateAuthority,
        index: Int,
    ): StartAdmissionFixture {
        val createdUnixMs = COMMAND_CREATED + 2_000_000L + index * 100_000L
        val expiresUnixMs = createdUnixMs + 60_000L
        val ref = AndroidHostCommandRef(
            logicalID = "m1:$createdUnixMs:$expiresUnixMs:${hex(index + 32, 32)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = EMPTY_OBJECT_FINGERPRINT,
            createdUnixMs = createdUnixMs,
            expiresUnixMs = expiresUnixMs,
        )
        val command = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = createdUnixMs,
            updatedUnixMs = createdUnixMs,
            terminalUnixMs = null,
            targetSession = SESSION_CURSOR,
        )
        val transition = AndroidPlatformStateAuthorityTransitionPolicy.reserveStart(
            current = current,
            command = command,
            prepareEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1),
            nowUnixMs = createdUnixMs + 1,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        return StartAdmissionFixture(
            commandLogicalID = ref.logicalID,
            expectedRows = AndroidPlatformStateAuthoritySqlRowCodec.encode(current),
            candidateRows = AndroidPlatformStateAuthoritySqlRowCodec.encode(
                transition.transaction.authority,
            ),
            admission = requireNotNull(
                AndroidPlatformStateAppendAdmissionPolicy.classify(
                    current,
                    transition.transaction,
                ),
            ),
        )
    }

    private fun historyAuthority(
        generation: Long,
        commands: Map<String, AndroidHostCommandRecord>,
        effects: Map<String, List<AndroidHostCommandEffect>>,
        commandFloorUnixMs: Long,
        effectFloorUnixMs: Long,
    ): AndroidPlatformStateAuthority {
        val base = authority(generation = generation, epoch = generation, artifacts = emptyList())
        return base.copy(
            host = base.host.copy(
                commands = commands,
                effectHistories = effects,
                dedupeFloorUnixMs = commandFloorUnixMs,
                effectHistoryFloorUnixMs = effectFloorUnixMs,
            ),
            dedupeFloorUnixMs = commandFloorUnixMs,
        )
    }

    private fun historyCommand(
        index: Int,
        createdUnixMs: Long,
    ): AndroidHostCommandRecord {
        val ref = AndroidHostCommandRef(
            logicalID = "m1:$createdUnixMs:${createdUnixMs + 1_000_000}:${hex(index, 32)}",
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            payloadFingerprint = EMPTY_OBJECT_FINGERPRINT,
            createdUnixMs = createdUnixMs,
            expiresUnixMs = createdUnixMs + 1_000_000,
        )
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.Settled,
            state = AndroidHostCommandState.Committed,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = createdUnixMs + 100,
            terminalUnixMs = createdUnixMs + 100,
            resultJSON = "{}",
        )
    }

    private fun terminalHistoryEffect(
        commandRef: AndroidHostCommandRef,
        ordinal: Long,
        createdUnixMs: Long,
        index: Int,
    ): AndroidHostCommandEffect {
        val ready = AndroidHostCommandEffectPolicy.ready(
            effectID = "e1:${hex(index, 32)}",
            ordinal = ordinal,
            commandRef = commandRef,
            kind = AndroidHostCommandEffectKind.PublishNotification,
            nowUnixMs = createdUnixMs,
        )
        val claim = AndroidHostCommandEffectPolicy.claim(
            effect = ready,
            leaseOwner = "history-worker-$index",
            leaseUntilUnixMs = createdUnixMs + 10_000,
            nowUnixMs = createdUnixMs + 1,
        )
        return AndroidHostCommandEffectPolicy.settle(
            effect = claim.effect,
            proof = AndroidHostCommandEffectProof(
                proofID = "p1:${hex(index, 32)}",
                claim = claim.claim,
                outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
                observedUnixMs = createdUnixMs + 2,
                externalWitnessID = "notification:history:$index",
            ),
            nowUnixMs = createdUnixMs + 2,
        ).effect
    }

    private fun pendingPermissionAuthority(
        artifacts: List<ArtifactFixture>,
    ): AndroidPlatformStateAuthority {
        require(artifacts.size == ARTIFACT_CAPACITY)
        val desired = artifacts.last()
        val lifecycle = AndroidTunnelArtifactLifecycle.prepareStart(
            AndroidTunnelArtifactLifecycle.restoreStopped(
                cursor = SESSION_CURSOR,
                retainedArtifacts = artifacts.dropLast(1)
                    .mapTo(linkedSetOf(), ArtifactFixture::descriptor),
            ),
            desired.descriptor,
        )
        val commandRef = AndroidHostCommandRef(
            logicalID = "m1:$COMMAND_CREATED:$COMMAND_EXPIRES:${"d".repeat(32)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = EMPTY_OBJECT_FINGERPRINT,
            createdUnixMs = COMMAND_CREATED,
            expiresUnixMs = COMMAND_EXPIRES,
        )
        val command = AndroidHostCommandRecord(
            ref = commandRef,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.WaitingExternal,
            state = AndroidHostCommandState.Running,
            createdUnixMs = COMMAND_CREATED,
            updatedUnixMs = COMMAND_CREATED,
            terminalUnixMs = null,
            targetSession = PENDING_CURSOR,
        )
        val permissionEffect = AndroidHostCommandEffectPolicy.ready(
            effectID = "e1:${"e".repeat(32)}",
            commandRef = commandRef,
            kind = AndroidHostCommandEffectKind.RequestVpnPermission,
            desiredSession = PENDING_CURSOR,
            desiredArtifact = desired.descriptor,
            nowUnixMs = COMMAND_CREATED,
        )
        return AndroidPlatformStateAuthority(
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
                configHash = desired.write.identity.sha256,
                profileID = "pending-profile",
                smartRouting = desired.descriptor.smartRouting,
                clashPort = 39_100,
                updatedAt = PENDING_CURSOR.updatedUnixMs,
                runtimeApply = AndroidRuntimeApplyOutcome.pending(
                    desired.descriptor.sourceStateVersion,
                ),
                configCoreStateVersion = desired.descriptor.sourceStateVersion,
            ),
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", true, 1),
            permissionRequests = listOf(
                AndroidVpnPermissionRequestRegistration(
                    requestCode = AndroidHostVpnPermissionPolicy.FIRST_REQUEST_CODE,
                    ref = PENDING_CURSOR.ref,
                    resultGranted = null,
                    requestedAt = COMMAND_CREATED,
                ),
            ),
            dedupeFloorUnixMs = 1,
        )
    }

    private fun artifact(index: Int): ArtifactFixture {
        val bytes = "artifact-capacity-$index".toByteArray()
        val identity = AndroidTunnelArtifactContentIdentity(
            sha256 = sha256(bytes),
            sizeBytes = bytes.size.toLong(),
        )
        return ArtifactFixture(
            write = AndroidPlatformArtifactContentWrite(identity, bytes),
            descriptor = AndroidTunnelArtifactDescriptor(
                content = identity,
                provenance = AndroidTunnelArtifactProvenance(
                    sourceStateVersion = AndroidCoreStateVersion(
                        CORE_LINEAGE,
                        index.toLong() + 1,
                    ),
                    smartRouting = index % 2 == 0,
                ),
            ),
        )
    }

    private fun artifactCount(db: SQLiteDatabase): Long = db.rawQuery(
        "SELECT count(*) FROM tunnel_artifacts",
        null,
    ).use { cursor ->
        check(cursor.moveToFirst())
        cursor.getLong(0)
    }

    private fun tableCount(db: SQLiteDatabase, table: String): Long {
        require(Regex("[a-z_]+").matches(table))
        return db.rawQuery("SELECT count(*) FROM $table", null).use { cursor ->
            check(cursor.moveToFirst())
            cursor.getLong(0)
        }
    }

    private fun scalarLong(db: SQLiteDatabase, sql: String): Long = db.rawQuery(sql, null).use { cursor ->
        check(cursor.moveToFirst() && cursor.columnCount == 1)
        cursor.getLong(0)
    }

    private fun decodeAuthority(
        access: AndroidPlatformStateAuthoritySqliteDataAccess,
    ): AndroidPlatformStateAuthority = AndroidPlatformStateAuthoritySqlRowCodec.decode(
        requireNotNull(access.readRows()),
    )

    private fun failureMessages(error: Throwable): String = generateSequence(error) { it.cause }
        .mapNotNull(Throwable::message)
        .joinToString(" | ")

    private fun hex(value: Int, width: Int): String = value.toString(16).padStart(width, '0')

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private inline fun <Result> transaction(
        db: SQLiteDatabase,
        block: () -> Result,
    ): Result {
        db.beginTransaction()
        return try {
            block().also { db.setTransactionSuccessful() }
        } finally {
            db.endTransaction()
        }
    }

    private inline fun withDatabase(
        block: (SQLiteDatabase, AndroidPlatformStateAuthoritySqliteDataAccess) -> Unit,
    ) {
        val db = SQLiteDatabase.create(null)
        try {
            db.execSQL("PRAGMA foreign_keys = ON")
            val schema = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
            AndroidPlatformStateSqliteSchema.create(db, schema)
            db.version = AndroidPlatformStateSqliteSchema.DATABASE_VERSION
            block(db, AndroidPlatformStateAuthoritySqliteDataAccess(db))
        } finally {
            db.close()
        }
    }

    private data class ArtifactFixture(
        val write: AndroidPlatformArtifactContentWrite,
        val descriptor: AndroidTunnelArtifactDescriptor,
    )

    private data class StartAdmissionFixture(
        val commandLogicalID: String,
        val expectedRows: AndroidPlatformStateAuthoritySqlRows,
        val candidateRows: AndroidPlatformStateAuthoritySqlRows,
        val admission: AndroidPlatformStateAppendAdmission,
    )

    private companion object {
        const val ARTIFACT_CAPACITY = 16
        const val HOST_LINEAGE = "h1:0123456789abcdef0123456789abcdef"
        const val CORE_LINEAGE = "s1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
        const val COMMAND_CREATED = 1_735_689_600_100L
        const val COMMAND_EXPIRES = COMMAND_CREATED + 60_000L
        const val HISTORY_OLD_COMMAND_CREATED = COMMAND_CREATED + 100_000L
        const val HISTORY_OLD_EFFECT_CREATED = HISTORY_OLD_COMMAND_CREATED + 10L
        const val HISTORY_RETAINED_COMMAND_CREATED = HISTORY_OLD_COMMAND_CREATED + 1_000L
        const val HISTORY_RETAINED_EFFECT_CREATED = HISTORY_RETAINED_COMMAND_CREATED + 10L
        const val EMPTY_OBJECT_FINGERPRINT =
            "sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a"
        val SESSION_CURSOR = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("b".repeat(64), 1),
            revision = 1,
            updatedUnixMs = 1_735_689_600_000L,
        )
        val PENDING_CURSOR = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("c".repeat(64), 2),
            revision = 1,
            updatedUnixMs = 1_735_689_600_001L,
        )
    }
}

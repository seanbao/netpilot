package app.netpilot.android

import android.content.ContentValues
import android.database.sqlite.SQLiteDatabase
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import java.security.MessageDigest
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class AndroidTunnelArtifactLifecycleSqliteDataAccessInstrumentedTest {
    private val context = InstrumentationRegistry.getInstrumentation().targetContext

    @Test
    fun realDdlRoundTripRetainsBothPreparedPinsAndDeletesOnlyTheOrphan() = withDatabase { db, dao ->
        val oldWrite = artifactWrite("old-native-config")
        val desiredWrite = artifactWrite("desired-native-config")
        val orphanWrite = artifactWrite("unreferenced-native-config")
        val prepared = preparedReloadState(oldWrite, desiredWrite)
        val expectedRows = AndroidTunnelArtifactLifecycleSqlRowCodec.encode(prepared)

        inTransaction(db) {
            dao.ensureArtifactWrites(listOf(oldWrite, desiredWrite, orphanWrite))
            dao.insert(expectedRows)
        }

        val persisted = requireNotNull(dao.read())
        assertEquals(expectedRows, persisted)
        assertEquals(prepared, AndroidTunnelArtifactLifecycleSqlRowCodec.decode(persisted))
        assertEquals(
            setOf(oldWrite.identity.sha256, desiredWrite.identity.sha256),
            persisted.descriptorPins.mapTo(mutableSetOf()) { it.contentSha256 },
        )

        val deleted = inTransaction(db) { dao.deleteUnreferencedArtifacts() }
        assertEquals(1, deleted)
        assertEquals(
            setOf(oldWrite.identity.sha256, desiredWrite.identity.sha256),
            artifactHashes(db),
        )
    }

    @Test
    fun sameHashReuseIsExactAndWorkerReadOwnsItsReturnedBytes() = withDatabase { db, dao ->
        val write = artifactWrite("same-content")
        inTransaction(db) {
            dao.ensureArtifactWrites(listOf(write))
            dao.ensureArtifactWrites(listOf(write))
        }

        assertEquals(1L, scalarLong(db, "SELECT count(*) FROM tunnel_artifacts"))
        val firstRead = requireNotNull(dao.readArtifact(write.identity))
        assertArrayEquals(write.bytes(), firstRead)
        firstRead[0] = (firstRead[0].toInt() xor 0xff).toByte()
        assertArrayEquals(write.bytes(), dao.readArtifact(write.identity))
        assertThrows(AndroidPlatformStateStoreCorruptException::class.java) {
            dao.readArtifact(write.identity.copy(sizeBytes = write.identity.sizeBytes + 1))
        }
    }

    @Test
    fun sameHashWithConflictingStoredBytesOrSizeFailsClosed() {
        withDatabase { db, dao ->
            val expected = artifactWrite("abcd")
            inTransaction(db) {
                insertRawArtifact(db, expected.identity.sha256, "wxyz".toByteArray())
            }

            inTransaction(db) {
                assertThrows(AndroidPlatformStateStoreCorruptException::class.java) {
                    dao.ensureArtifactWrites(listOf(expected))
                }
            }
            assertEquals(1L, scalarLong(db, "SELECT count(*) FROM tunnel_artifacts"))
        }

        withDatabase { db, dao ->
            val expected = artifactWrite("exact-size")
            inTransaction(db) {
                insertRawArtifact(
                    db,
                    expected.identity.sha256,
                    ByteArray(expected.identity.sizeBytes.toInt() + 1) { 7 },
                )
            }

            inTransaction(db) {
                assertThrows(AndroidPlatformStateStoreCorruptException::class.java) {
                    dao.ensureArtifactWrites(listOf(expected))
                }
            }
            assertEquals(1L, scalarLong(db, "SELECT count(*) FROM tunnel_artifacts"))
        }
    }

    @Test
    fun artifactBatchCapacityIsRejectedBeforeAnyMemberIsInserted() = withDatabase { db, dao ->
        val initial = (0 until 15).map { artifactWrite("capacity-existing-$it") }
        val excessive = listOf(
            artifactWrite("capacity-new-a"),
            artifactWrite("capacity-new-b"),
        )
        inTransaction(db) { dao.ensureArtifactWrites(initial) }

        inTransaction(db) {
            assertThrows(AndroidPlatformStateStoreValidationException::class.java) {
                dao.ensureArtifactWrites(excessive)
            }
        }

        assertEquals(15L, scalarLong(db, "SELECT count(*) FROM tunnel_artifacts"))
        assertTrue(artifactHashes(db).none { it in excessive.map { write -> write.identity.sha256 } })
    }

    @Test
    fun gcHonorsSessionEffectAndLifecyclePinsUntilEachOwnerReleasesThem() = withDatabase { db, dao ->
        val sessionWrite = artifactWrite("session-pin")
        val effectWrite = artifactWrite("effect-pin")
        val lifecycleWrite = artifactWrite("lifecycle-pin")
        val orphanWrite = artifactWrite("orphan-pin")
        val lifecycle = AndroidTunnelArtifactLifecycle.restoreStable(
            owner(
                cursor(TOKEN_C, 3, 1, 300),
                descriptor(lifecycleWrite, sourceGeneration = 3, smartRouting = false),
            ),
        )

        inTransaction(db) {
            dao.ensureArtifactWrites(
                listOf(sessionWrite, effectWrite, lifecycleWrite, orphanWrite),
            )
            dao.insert(AndroidTunnelArtifactLifecycleSqlRowCodec.encode(lifecycle))
            insertActiveSession(db, sessionWrite)
            insertReadyEffect(db, effectWrite)
        }

        assertEquals(1, inTransaction(db) { dao.deleteUnreferencedArtifacts() })
        assertEquals(
            setOf(
                sessionWrite.identity.sha256,
                effectWrite.identity.sha256,
                lifecycleWrite.identity.sha256,
            ),
            artifactHashes(db),
        )

        inTransaction(db) {
            db.delete("tunnel_session", "singleton = 1", null)
            db.delete("host_commands", "logical_id = ?", arrayOf(COMMAND_ID))
            dao.clear()
            dao.insert(
                AndroidTunnelArtifactLifecycleSqlRowCodec.encode(
                    AndroidTunnelArtifactLifecycle.empty(),
                ),
            )
        }
        assertEquals(3, inTransaction(db) { dao.deleteUnreferencedArtifacts() })
        assertTrue(artifactHashes(db).isEmpty())
    }

    @Test
    fun missingLifecycleStateOrRequiredReferencesBlocksGcWithoutDeletingContent() {
        withDatabase { db, dao ->
            val write = artifactWrite("missing-lifecycle-state")
            inTransaction(db) { dao.ensureArtifactWrites(listOf(write)) }

            assertNull(dao.read())
            inTransaction(db) {
                assertThrows(AndroidPlatformStateStoreCorruptException::class.java) {
                    dao.deleteUnreferencedArtifacts()
                }
            }
            assertEquals(setOf(write.identity.sha256), artifactHashes(db))
        }

        withDatabase { db, dao ->
            val write = artifactWrite("missing-lifecycle-reference")
            val state = AndroidTunnelArtifactLifecycle.restoreStable(
                owner(
                    cursor(TOKEN_A, 1, 1, 100),
                    descriptor(write, sourceGeneration = 1, smartRouting = false),
                ),
            )
            val rows = AndroidTunnelArtifactLifecycleSqlRowCodec.encode(state)
            inTransaction(db) {
                dao.ensureArtifactWrites(listOf(write))
                insertLifecycleStateOnly(db, rows.state)
            }

            assertThrows(AndroidPlatformStateStoreCorruptException::class.java) { dao.read() }
            inTransaction(db) {
                assertThrows(AndroidPlatformStateStoreCorruptException::class.java) {
                    dao.deleteUnreferencedArtifacts()
                }
            }
            assertEquals(setOf(write.identity.sha256), artifactHashes(db))
        }

        withDatabase { db, dao ->
            val write = artifactWrite("reference-without-state")
            val pin = AndroidTunnelArtifactLifecycleDescriptorPinSqlRow(
                contentSha256 = write.identity.sha256,
                contentSizeBytes = write.identity.sizeBytes,
                sourceLineage = SOURCE_LINEAGE,
                sourceGeneration = 1,
                smartRouting = false,
            )
            inTransaction(db) { dao.ensureArtifactWrites(listOf(write)) }
            db.execSQL("PRAGMA foreign_keys = OFF")
            inTransaction(db) { insertLifecycleReference(db, epoch = 1, pin = pin) }
            db.execSQL("PRAGMA foreign_keys = ON")

            assertThrows(AndroidPlatformStateStoreCorruptException::class.java) { dao.read() }
            inTransaction(db) {
                assertThrows(AndroidPlatformStateStoreCorruptException::class.java) {
                    dao.deleteUnreferencedArtifacts()
                }
            }
            assertEquals(setOf(write.identity.sha256), artifactHashes(db))
        }
    }

    @Test
    fun everyMutationRequiresTheCallerOwnedTransaction() = withDatabase { _, dao ->
        val write = artifactWrite("transaction-required")
        val rows = AndroidTunnelArtifactLifecycleSqlRowCodec.encode(
            AndroidTunnelArtifactLifecycle.empty(),
        )

        assertThrows(AndroidPlatformStateStoreValidationException::class.java) {
            dao.ensureArtifactWrites(listOf(write))
        }
        assertThrows(AndroidPlatformStateStoreValidationException::class.java) { dao.insert(rows) }
        assertThrows(AndroidPlatformStateStoreValidationException::class.java) { dao.clear() }
        assertThrows(AndroidPlatformStateStoreValidationException::class.java) {
            dao.deleteUnreferencedArtifacts()
        }
    }

    private fun preparedReloadState(
        oldWrite: AndroidPlatformArtifactContentWrite,
        desiredWrite: AndroidPlatformArtifactContentWrite,
    ): AndroidTunnelArtifactLifecycleState {
        val oldOwner = owner(
            cursor(TOKEN_A, 1, 1, 100),
            descriptor(oldWrite, sourceGeneration = 1, smartRouting = false),
        )
        return AndroidTunnelArtifactLifecycle.prepareReload(
            AndroidTunnelArtifactLifecycle.restoreStable(oldOwner),
            descriptor(desiredWrite, sourceGeneration = 2, smartRouting = true),
        )
    }

    private fun descriptor(
        write: AndroidPlatformArtifactContentWrite,
        sourceGeneration: Long,
        smartRouting: Boolean,
    ): AndroidTunnelArtifactDescriptor = AndroidTunnelArtifactDescriptor(
        content = write.identity,
        provenance = AndroidTunnelArtifactProvenance(
            AndroidCoreStateVersion(SOURCE_LINEAGE, sourceGeneration),
            smartRouting,
        ),
    )

    private fun owner(
        cursor: AndroidTunnelSessionCursor,
        descriptor: AndroidTunnelArtifactDescriptor,
    ): AndroidTunnelArtifactOwner = AndroidTunnelArtifactOwner(cursor, descriptor)

    private fun cursor(
        token: String,
        generation: Long,
        revision: Long,
        updatedUnixMs: Long,
    ): AndroidTunnelSessionCursor = AndroidTunnelSessionCursor(
        ref = AndroidTunnelSessionRef(token, generation),
        revision = revision,
        updatedUnixMs = updatedUnixMs,
    )

    private fun artifactWrite(value: String): AndroidPlatformArtifactContentWrite {
        val bytes = value.toByteArray()
        return AndroidPlatformArtifactContentWrite(
            AndroidTunnelArtifactContentIdentity(sha256(bytes), bytes.size.toLong()),
            bytes,
        )
    }

    private fun insertMeta(db: SQLiteDatabase) {
        db.insertOrThrow(
            "platform_meta",
            null,
            ContentValues().apply {
                put("singleton", 1)
                put("schema_version", 1)
                put("host_lineage", HOST_LINEAGE)
                put("host_generation", 1)
                put("dedupe_floor_unix_ms", 0)
            },
        )
    }

    private fun insertRawArtifact(db: SQLiteDatabase, hash: String, bytes: ByteArray) {
        db.insertOrThrow(
            "tunnel_artifacts",
            null,
            ContentValues().apply {
                put("sha256", hash)
                put("size_bytes", bytes.size.toLong())
                put("config", bytes)
            },
        )
    }

    private fun insertLifecycleStateOnly(
        db: SQLiteDatabase,
        state: AndroidTunnelArtifactLifecycleStateSqlRow,
    ) {
        db.insertOrThrow(
            "artifact_lifecycle_state",
            null,
            ContentValues().apply {
                put("singleton", 1)
                put("snapshot", state.canonicalSnapshotBytes())
                put("epoch", state.epoch)
            },
        )
    }

    private fun insertLifecycleReference(
        db: SQLiteDatabase,
        epoch: Long,
        pin: AndroidTunnelArtifactLifecycleDescriptorPinSqlRow,
    ) {
        db.insertOrThrow(
            "artifact_lifecycle_references",
            null,
            ContentValues().apply {
                put("lifecycle_singleton", 1)
                put("lifecycle_epoch", epoch)
                put("content_sha256", pin.contentSha256)
                put("content_size_bytes", pin.contentSizeBytes)
                put("source_lineage", pin.sourceLineage)
                put("source_generation", pin.sourceGeneration)
                put("smart_routing", if (pin.smartRouting) 1 else 0)
            },
        )
    }

    private fun insertActiveSession(
        db: SQLiteDatabase,
        write: AndroidPlatformArtifactContentWrite,
    ) {
        db.insertOrThrow(
            "tunnel_session",
            null,
            ContentValues().apply {
                put("singleton", 1)
                put("phase", "active")
                put("token", TOKEN_A)
                put("generation", 1)
                put("revision", 1)
                put("desired_artifact_sha256", write.identity.sha256)
                put("applied_artifact_sha256", write.identity.sha256)
                put("config_core_lineage", SOURCE_LINEAGE)
                put("config_core_generation", 1)
                put("profile_id", "profile-session-pin")
                put("smart_routing", 0)
                put("clash_port", 39100)
                put("updated_unix_ms", 100)
                put("runtime_apply_state", "applied")
                put("runtime_target_lineage", SOURCE_LINEAGE)
                put("runtime_target_generation", 1)
                put("runtime_applied_lineage", SOURCE_LINEAGE)
                put("runtime_applied_generation", 1)
                put("runtime_error", "")
                put("runtime_recovery_required", 0)
            },
        )
    }

    private fun insertReadyEffect(
        db: SQLiteDatabase,
        write: AndroidPlatformArtifactContentWrite,
    ) {
        val operation = "OPERATION_START_TUNNEL"
        val fingerprint = "sha256:${"0".repeat(64)}"
        db.insertOrThrow(
            "host_commands",
            null,
            ContentValues().apply {
                put("logical_id", COMMAND_ID)
                put("operation", operation)
                put("payload_fingerprint", fingerprint)
                put("canonical_payload", "{}")
                put("phase", "preparing")
                put("state", "reserved")
                put("created_unix_ms", 1_000)
                put("updated_unix_ms", 1_000)
                put("expires_unix_ms", 2_000)
            },
        )
        db.insertOrThrow(
            "host_command_effects",
            null,
            ContentValues().apply {
                put("effect_id", EFFECT_ID)
                put("command_logical_id", COMMAND_ID)
                put("command_ordinal", 1)
                put("command_operation", operation)
                put("command_payload_fingerprint", fingerprint)
                put("command_created_unix_ms", 1_000)
                put("command_expires_unix_ms", 2_000)
                put("kind", "prepare_start_artifact")
                put("state", "ready")
                put("attempt", 0)
                put("desired_artifact_sha256", write.identity.sha256)
                put("desired_artifact_size_bytes", write.identity.sizeBytes)
                put("desired_artifact_source_lineage", SOURCE_LINEAGE)
                put("desired_artifact_source_generation", 2)
                put("desired_artifact_smart_routing", 1)
                put("desired_artifact_content_sha256", write.identity.sha256)
                put("created_unix_ms", 1_000)
                put("updated_unix_ms", 1_000)
            },
        )
    }

    private fun artifactHashes(db: SQLiteDatabase): Set<String> = db.rawQuery(
        "SELECT sha256 FROM tunnel_artifacts ORDER BY sha256 ASC",
        null,
    ).use { cursor ->
        buildSet {
            while (cursor.moveToNext()) add(cursor.getString(0))
        }
    }

    private fun scalarLong(db: SQLiteDatabase, sql: String): Long =
        db.rawQuery(sql, null).use { cursor ->
            check(cursor.moveToFirst())
            cursor.getLong(0)
        }

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private inline fun <Result> inTransaction(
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
        block: (SQLiteDatabase, AndroidTunnelArtifactLifecycleSqliteDataAccess) -> Unit,
    ) {
        val db = SQLiteDatabase.create(null)
        try {
            db.execSQL("PRAGMA foreign_keys = ON")
            val schema = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
            AndroidPlatformStateSqliteSchema.create(db, schema)
            db.version = AndroidPlatformStateSqliteSchema.DATABASE_VERSION
            inTransaction(db) { insertMeta(db) }
            block(db, AndroidTunnelArtifactLifecycleSqliteDataAccess(db))
        } finally {
            db.close()
        }
    }

    private companion object {
        const val HOST_LINEAGE = "h1:0123456789abcdef0123456789abcdef"
        const val SOURCE_LINEAGE = "s1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
        const val TOKEN_A = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
        const val TOKEN_C = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
        const val COMMAND_ID = "command-artifact-effect-pin"
        const val EFFECT_ID = "e1:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
    }
}

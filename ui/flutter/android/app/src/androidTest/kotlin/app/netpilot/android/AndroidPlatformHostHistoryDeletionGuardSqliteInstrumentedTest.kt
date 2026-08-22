package app.netpilot.android

import android.database.sqlite.SQLiteDatabase
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class AndroidPlatformHostHistoryDeletionGuardSqliteInstrumentedTest {
    private val context = InstrumentationRegistry.getInstrumentation().targetContext

    @Test
    fun handBuiltCommitCannotDeleteClaimedEffect() =
        assertInFlightDeletionRejected(AndroidHostCommandEffectState.Claimed)

    @Test
    fun handBuiltCommitCannotDeleteUnknownEffect() =
        assertInFlightDeletionRejected(AndroidHostCommandEffectState.Unknown)

    private fun assertInFlightDeletionRejected(state: AndroidHostCommandEffectState) {
        val current = authorityWithInFlightEffect(state)
        val effect = current.host.effectHistories.values.single().single()
        val command = current.host.commands.values.single()
        val candidate = current.copy(
            host = current.host.copy(
                version = AndroidHostStateVersion(HOST_LINEAGE, 2),
                commands = emptyMap(),
                effectHistories = emptyMap(),
                dedupeFloorUnixMs = command.createdUnixMs,
                effectHistoryFloorUnixMs = effect.createdUnixMs,
            ),
            dedupeFloorUnixMs = command.createdUnixMs,
        )
        val commit = AndroidPlatformStateAuthorityCommit(
            expectedHostStateVersion = current.hostStateVersion,
            expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                current.host.artifactLifecycle,
            ),
            authority = candidate,
        )
        val databaseName = "history-deletion-${state.wireValue}-${System.nanoTime()}.db"
        val databaseFile = AndroidSqlitePlatformStateStore.databaseFile(context, databaseName)

        try {
            AndroidSqlitePlatformStateStore.open(context, databaseName).use { store ->
                val installed = store.installIfAbsent(AndroidPlatformStateAuthorityInstall(current))
                assertTrue(installed is AndroidPlatformStateInstallResult.Installed)

                val rejected = assertThrows(AndroidPlatformStateStoreValidationException::class.java) {
                    store.commit(commit)
                }
                assertEquals(
                    // The earlier transaction-local reverse gate now rejects
                    // this transition before the lower-level deletion guard.
                    "platform authority candidate has an unsafe Host history eviction",
                    rejected.message,
                )
                assertEquals(current, store.load())
            }

            AndroidSqlitePlatformStateStore.open(context, databaseName).use { reopened ->
                assertEquals(current, reopened.load())
            }
            SQLiteDatabase.openDatabase(
                databaseFile.absolutePath,
                null,
                SQLiteDatabase.OPEN_READWRITE,
            ).use { db ->
                db.execSQL("PRAGMA foreign_keys = ON")
                val schema = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
                AndroidPlatformStateSqliteSchema.validate(db, schema)
                assertEquals(1L, scalarLong(db, "SELECT host_generation FROM platform_meta"))
                assertEquals(1L, scalarLong(db, "SELECT dedupe_floor_unix_ms FROM platform_meta"))
                assertEquals(0L, scalarLong(db, "SELECT effect_history_floor_unix_ms FROM platform_meta"))
                assertEquals(1L, scalarLong(db, "SELECT count(*) FROM host_commands"))
                assertEquals(1L, scalarLong(db, "SELECT count(*) FROM host_command_effect_manifests"))
                assertEquals(1L, scalarLong(db, "SELECT count(*) FROM host_command_effects"))
                assertEquals(0L, scalarLong(db, "SELECT count(*) FROM host_history_gc_witnesses"))
                assertEquals(
                    state.wireValue,
                    scalarString(db, "SELECT state FROM host_command_effects"),
                )
                assertFalse(db.rawQuery("PRAGMA foreign_key_check", null).use { it.moveToFirst() })
            }
        } finally {
            listOf("", "-journal", "-wal", "-shm").forEach { suffix ->
                databaseFile.parentFile?.resolve(databaseFile.name + suffix)?.delete()
            }
        }
    }

    private fun authorityWithInFlightEffect(
        state: AndroidHostCommandEffectState,
    ): AndroidPlatformStateAuthority {
        val ref = AndroidHostCommandRef(
            logicalID = "m1:$COMMAND_CREATED:$COMMAND_EXPIRES:${"1".repeat(32)}",
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            payloadFingerprint = EMPTY_OBJECT_FINGERPRINT,
            createdUnixMs = COMMAND_CREATED,
            expiresUnixMs = COMMAND_EXPIRES,
        )
        val ready = AndroidHostCommandEffectPolicy.ready(
            effectID = EFFECT_ID,
            commandRef = ref,
            kind = AndroidHostCommandEffectKind.PublishNotification,
            nowUnixMs = EFFECT_CREATED,
        )
        val claim = AndroidHostCommandEffectPolicy.claim(
            effect = ready,
            leaseOwner = "history-deletion-worker",
            leaseUntilUnixMs = EFFECT_CREATED + 10_000,
            nowUnixMs = EFFECT_CREATED + 1,
        )
        val effect = when (state) {
            AndroidHostCommandEffectState.Claimed -> claim.effect
            AndroidHostCommandEffectState.Unknown -> AndroidHostCommandEffectPolicy.markUnknown(
                effect = claim.effect,
                proof = AndroidHostCommandEffectProof(
                    proofID = PROOF_ID,
                    claim = claim.claim,
                    outcome = AndroidHostCommandEffectProofOutcome.Unknown,
                    observedUnixMs = EFFECT_CREATED + 2,
                    externalWitnessID = "notification:outcome-uncertain",
                    detail = "notification publication outcome is uncertain",
                ),
                nowUnixMs = EFFECT_CREATED + 2,
            )
            else -> error("test requires a Claimed or Unknown effect")
        }
        val command = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.Dispatched,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = effect.updatedUnixMs,
            terminalUnixMs = null,
        )
        val lifecycle = AndroidTunnelArtifactLifecycle.restoreStopped(SESSION_CURSOR)
        return AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = AndroidHostStateVersion(HOST_LINEAGE, 1),
                commands = mapOf(ref.logicalID to command),
                effectHistories = mapOf(ref.logicalID to listOf(effect)),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                artifactLifecycle = lifecycle,
                tunnelPhase = AndroidTunnelSessionPhase.Stopped,
                dedupeFloorUnixMs = 1,
                effectHistoryFloorUnixMs = 0,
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
            preferences = null,
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 1,
        )
    }

    private fun scalarLong(db: SQLiteDatabase, sql: String): Long = db.rawQuery(sql, null).use { cursor ->
        check(cursor.moveToFirst() && cursor.columnCount == 1)
        cursor.getLong(0)
    }

    private fun scalarString(db: SQLiteDatabase, sql: String): String = db.rawQuery(sql, null).use { cursor ->
        check(cursor.moveToFirst() && cursor.columnCount == 1)
        cursor.getString(0)
    }

    private companion object {
        const val HOST_LINEAGE = "h1:0123456789abcdef0123456789abcdef"
        const val COMMAND_CREATED = 1_735_689_700_000L
        const val COMMAND_EXPIRES = COMMAND_CREATED + 60_000L
        const val EFFECT_CREATED = COMMAND_CREATED + 10L
        const val EFFECT_ID = "e1:22222222222222222222222222222222"
        const val PROOF_ID = "p1:33333333333333333333333333333333"
        const val EMPTY_OBJECT_FINGERPRINT =
            "sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a"
        val SESSION_CURSOR = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("b".repeat(64), 1),
            revision = 1,
            updatedUnixMs = COMMAND_CREATED - 100,
        )
    }
}

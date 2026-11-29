package app.netpilot.android

import android.database.sqlite.SQLiteDatabase
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import java.lang.reflect.InvocationTargetException
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class AndroidPlatformOrphanRoutingHandoffInstrumentedTest {
    @Test
    fun publicValidationRejectsOrphanRoutingHandoffAtForeignKeyGuard() {
        requireAuditOptIn()
        withOrphanRoutingHandoff { db, canonicalSQL ->
            val refusal = assertThrows(AndroidPlatformStateStoreCorruptException::class.java) {
                AndroidPlatformStateSqliteSchema.validate(db, canonicalSQL)
            }
            assertEquals("platform-state foreign key check failed", refusal.message)
        }
    }

    @Test
    fun independentCardinalityGuardCountsOrphanRoutingHandoff() {
        requireAuditOptIn()
        withOrphanRoutingHandoff { db, _ ->
            // Public validation already rejects this corruption at its earlier foreign-key guard.
            // Exercise the actual production cardinality method separately to audit its own count.
            val refusal = assertThrows(AndroidPlatformStateStoreCorruptException::class.java) {
                validateProductionCardinality(db)
            }
            assertEquals(
                "uninstalled platform-state database contains dependent rows",
                refusal.message,
            )
        }
    }

    private fun requireAuditOptIn() {
        assumeTrue(
            "explicit isolated schema orphan audit opt-in required",
            InstrumentationRegistry.getArguments().getString("netpilotSchemaOrphanAudit") == "true",
        )
    }

    private fun withOrphanRoutingHandoff(assertions: (SQLiteDatabase, String) -> Unit) {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val canonicalSQL = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        SQLiteDatabase.create(null).use { db ->
            db.setForeignKeyConstraintsEnabled(true)
            AndroidPlatformStateSqliteSchema.create(db, canonicalSQL)
            db.version = AndroidPlatformStateSqliteSchema.DATABASE_VERSION
            assertEquals(AndroidPlatformStateSqliteSchema.DATABASE_VERSION, db.version)
            assertEquals(0L, scalarLong(db, "SELECT count(*) FROM platform_meta"))
            assertEquals(0L, scalarLong(db, "SELECT count(*) FROM routing_policy_handoff"))
            AndroidPlatformStateSqliteSchema.validate(db, canonicalSQL)

            // Deliberately corrupt only this isolated connection. Canonical DDL remains intact,
            // including its foreign key; every non-reference field satisfies its SQL CHECKs.
            db.setForeignKeyConstraintsEnabled(false)
            db.execSQL(
                """
                INSERT INTO routing_policy_handoff (
                    singleton, state, legacy_smart_routing, legacy_preferences_generation,
                    legacy_host_lineage, legacy_host_generation, core_mutation_logical_id,
                    core_state_lineage, core_state_generation, adoption_witness_sha256
                ) VALUES (1, 'legacy', 1, 1, ?, 1, NULL, NULL, NULL, NULL)
                """.trimIndent(),
                arrayOf("h1:0123456789abcdef0123456789abcdef"),
            )
            assertOrphanRowsRemain(db)
            db.rawQuery("PRAGMA foreign_key_check", null).use { cursor ->
                assertTrue(
                    "the deliberate handoff orphan must violate its canonical foreign key",
                    cursor.moveToFirst(),
                )
                assertEquals("routing_policy_handoff", cursor.getString(0))
                assertEquals("platform_meta", cursor.getString(2))
                assertFalse(
                    "only the single deliberate orphan may violate a foreign key",
                    cursor.moveToNext(),
                )
            }

            try {
                assertions(db, canonicalSQL)
            } finally {
                // Both guards are read-only, including when a baseline regression fails to refuse.
                assertOrphanRowsRemain(db)
            }
        }
    }

    private fun validateProductionCardinality(db: SQLiteDatabase) {
        val method = AndroidPlatformStateSqliteSchema::class.java.getDeclaredMethod(
            "validateCardinality",
            SQLiteDatabase::class.java,
            java.lang.Boolean.TYPE,
            java.lang.Boolean.TYPE,
            java.lang.Boolean.TYPE,
        )
        method.isAccessible = true
        try {
            method.invoke(AndroidPlatformStateSqliteSchema, db, true, true, true)
        } catch (failure: InvocationTargetException) {
            throw failure.targetException
        }
    }

    private fun assertOrphanRowsRemain(db: SQLiteDatabase) {
        assertEquals(0L, scalarLong(db, "SELECT count(*) FROM platform_meta"))
        assertEquals(1L, scalarLong(db, "SELECT count(*) FROM routing_policy_handoff"))
    }

    private fun scalarLong(db: SQLiteDatabase, sql: String): Long =
        db.rawQuery(sql, null).use { cursor ->
            check(cursor.moveToFirst() && cursor.columnCount == 1)
            cursor.getLong(0)
        }
}

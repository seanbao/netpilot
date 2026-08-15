package app.netpilot.android

import android.content.ContentValues
import android.database.Cursor
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteException
import java.security.MessageDigest

/**
 * SQLite boundary for the complete tunnel-artifact lifecycle authority.
 *
 * Callers own transaction begin/commit/rollback. In particular, artifact writes, lifecycle rows,
 * the remaining Host aggregate, and artifact GC must be committed by the same Store transaction.
 */
internal class AndroidTunnelArtifactLifecycleSqliteDataAccess(
    private val db: SQLiteDatabase,
) {
    /** Reads exact worker bytes only after validating their complete content identity. */
    fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? {
        val stored = readStoredArtifact(identity.sha256) ?: return null
        if (stored.sizeBytes != identity.sizeBytes) {
            corrupt("immutable tunnel artifact size differs from its requested identity")
        }
        return stored.bytes.copyOf()
    }

    /** Returns null only when neither lifecycle state nor lifecycle references exist. */
    fun read(): AndroidTunnelArtifactLifecycleSqlRows? {
        val state = readState()
        val descriptorPins = readDescriptorPins(state?.epoch)
        if (state == null) {
            if (descriptorPins.isNotEmpty()) {
                corrupt("artifact lifecycle references exist without lifecycle state")
            }
            return null
        }

        val rows = AndroidTunnelArtifactLifecycleSqlRows(state, descriptorPins)
        validatePersistedRows(rows)
        return rows
    }

    /** Clears references before their owning state so no explicit reference can outlive its epoch. */
    fun clear() {
        requireWriteTransaction()
        val current = read() ?: return
        val deletedPins = db.delete(
            LIFECYCLE_REFERENCES_TABLE,
            "lifecycle_singleton = ? AND lifecycle_epoch = ?",
            arrayOf(SINGLETON.toString(), current.state.epoch.toString()),
        )
        if (deletedPins != current.descriptorPins.size) {
            corrupt("artifact lifecycle reference count changed while clearing")
        }
        val deletedState = db.delete(
            LIFECYCLE_STATE_TABLE,
            "singleton = ? AND epoch = ?",
            arrayOf(SINGLETON.toString(), current.state.epoch.toString()),
        )
        if (deletedState != 1) corrupt("artifact lifecycle state changed while clearing")
    }

    /** Inserts one already-normalized complete lifecycle snapshot, state first and references next. */
    fun insert(rows: AndroidTunnelArtifactLifecycleSqlRows) {
        requireWriteTransaction()
        validateCandidateRows(rows)
        if (read() != null) invalid("artifact lifecycle state is already installed")
        requireInstalledPlatformMeta()
        requirePinnedArtifacts(rows.descriptorPins)

        insertForWrite(
            LIFECYCLE_STATE_TABLE,
            ContentValues().apply {
                put("singleton", SINGLETON)
                put("snapshot", rows.state.canonicalSnapshotBytes())
                put("epoch", rows.state.epoch)
            },
        )
        rows.descriptorPins.forEach { pin ->
            insertForWrite(
                LIFECYCLE_REFERENCES_TABLE,
                ContentValues().apply {
                    put("lifecycle_singleton", SINGLETON)
                    put("lifecycle_epoch", rows.state.epoch)
                    put("content_sha256", pin.contentSha256)
                    put("content_size_bytes", pin.contentSizeBytes)
                    put("source_lineage", pin.sourceLineage)
                    put("source_generation", pin.sourceGeneration)
                    put("smart_routing", pin.smartRouting.sqlite())
                },
            )
        }

        if (read() != rows) corrupt("artifact lifecycle rows changed while inserting")
    }

    /**
     * Ensures immutable content for a future lifecycle pin.
     *
     * Reusing a hash is legal only when both stored metadata and stored bytes match exactly. The
     * whole batch is capacity-checked before its first insert.
     */
    fun ensureArtifactWrites(writes: List<AndroidPlatformArtifactContentWrite>) {
        requireWriteTransaction()
        if (writes.isEmpty()) return
        val plan = planArtifactWrites(writes)
        if (plan.exceedsCapacity) {
            invalid("tunnel artifact batch exceeds durable capacity")
        }

        plan.missing.forEach { write ->
            insertForWrite(
                ARTIFACTS_TABLE,
                ContentValues().apply {
                    put("sha256", write.identity.sha256)
                    put("size_bytes", write.identity.sizeBytes)
                    put("config", write.bytes)
                },
            )
        }
    }

    /** True when exact writes need old authority pins released before they can fit. */
    fun requiresArtifactReclaimBeforeWrites(
        writes: List<AndroidPlatformArtifactContentWrite>,
    ): Boolean {
        requireWriteTransaction()
        if (writes.isEmpty()) return false
        return planArtifactWrites(writes).exceedsCapacity
    }

    /**
     * Deletes only content unreferenced by session, effect history, and the validated lifecycle.
     * A missing or incomplete lifecycle authority fails closed before the DELETE is executed.
     */
    fun deleteUnreferencedArtifacts(): Int {
        requireWriteTransaction()
        val lifecycle = read()
            ?: corrupt("artifact GC requires an installed lifecycle state")
        AndroidTunnelArtifactLifecycleSqlRowCodec.gcPins(lifecycle)
        return deleteUnreferencedArtifactsPreserving(emptySet())
    }

    /**
     * Transitional GC used only after the old lifecycle has been cleared in the same transaction.
     * Complete replacement rows protect reused candidate content before their new FK pins exist.
     */
    fun deleteUnreferencedArtifactsPreserving(
        replacement: AndroidTunnelArtifactLifecycleSqlRows,
    ): Int {
        requireWriteTransaction()
        if (read() != null) {
            invalid("replacement artifact GC requires the old lifecycle to be cleared first")
        }
        validateCandidateRows(replacement)
        val preserved = AndroidTunnelArtifactLifecycleSqlRowCodec.gcPins(replacement).contentHashes
        return deleteUnreferencedArtifactsPreserving(preserved)
    }

    private fun readState(): AndroidTunnelArtifactLifecycleStateSqlRow? = db.query(
        LIFECYCLE_STATE_TABLE,
        arrayOf("singleton", "snapshot", "epoch"),
        null,
        null,
        null,
        null,
        null,
    ).use { cursor ->
        if (!cursor.moveToFirst()) return@use null
        if (cursor.requiredLong("singleton") != SINGLETON.toLong()) {
            corrupt("artifact lifecycle singleton is invalid")
        }
        val row = try {
            AndroidTunnelArtifactLifecycleStateSqlRow(
                epoch = cursor.requiredLong("epoch"),
                canonicalSnapshotBytes = cursor.requiredBlob("snapshot"),
            )
        } catch (error: IllegalArgumentException) {
            throw AndroidPlatformStateStoreCorruptException(
                "artifact lifecycle state row is invalid",
                error,
            )
        }
        if (cursor.moveToNext()) corrupt("duplicate artifact lifecycle singleton")
        row
    }

    private fun readDescriptorPins(
        expectedEpoch: Long?,
    ): List<AndroidTunnelArtifactLifecycleDescriptorPinSqlRow> =
        db.query(
            LIFECYCLE_REFERENCES_TABLE,
            REFERENCE_COLUMNS,
            null,
            null,
            null,
            null,
            REFERENCE_ORDER,
        ).use { cursor ->
            val rows = ArrayList<AndroidTunnelArtifactLifecycleDescriptorPinSqlRow>()
            while (cursor.moveToNext()) {
                if (rows.size >= MAX_PERSISTED_REFERENCE_ROWS) {
                    corrupt("artifact lifecycle reference table exceeds durable capacity")
                }
                val singleton = cursor.requiredLong("lifecycle_singleton")
                val epoch = cursor.requiredLong("lifecycle_epoch")
                if (singleton != SINGLETON.toLong() || epoch <= 0) {
                    corrupt("artifact lifecycle reference owner is invalid")
                }
                if (expectedEpoch == null || epoch != expectedEpoch) {
                    corrupt("artifact lifecycle reference does not belong to the persisted epoch")
                }
                rows += try {
                    AndroidTunnelArtifactLifecycleDescriptorPinSqlRow(
                        contentSha256 = cursor.requiredString("content_sha256"),
                        contentSizeBytes = cursor.requiredLong("content_size_bytes"),
                        sourceLineage = cursor.requiredString("source_lineage"),
                        sourceGeneration = cursor.requiredLong("source_generation"),
                        smartRouting = cursor.requiredBoolean("smart_routing"),
                    )
                } catch (error: IllegalArgumentException) {
                    throw AndroidPlatformStateStoreCorruptException(
                        "artifact lifecycle reference row is invalid",
                        error,
                    )
                }
            }
            rows
        }

    private fun validatePersistedRows(rows: AndroidTunnelArtifactLifecycleSqlRows) {
        try {
            AndroidTunnelArtifactLifecycleSqlRowCodec.decode(rows)
        } catch (error: AndroidTunnelArtifactLifecycleSqlRowsCorruptException) {
            throw AndroidPlatformStateStoreCorruptException(
                "persisted artifact lifecycle rows are incomplete or corrupt",
                error,
            )
        }
    }

    private fun validateCandidateRows(rows: AndroidTunnelArtifactLifecycleSqlRows) {
        try {
            AndroidTunnelArtifactLifecycleSqlRowCodec.decode(rows)
        } catch (error: Exception) {
            throw AndroidPlatformStateStoreValidationException(
                "candidate artifact lifecycle rows are invalid",
                error,
            )
        }
    }

    private fun validateArtifactWriteBatch(writes: List<AndroidPlatformArtifactContentWrite>) {
        if (writes.size > MAX_ARTIFACT_ROWS) invalid("tunnel artifact write batch exceeds row capacity")
        val hashes = HashSet<String>(writes.size)
        var totalBytes = 0L
        writes.forEach { write ->
            if (!hashes.add(write.identity.sha256)) {
                invalid("tunnel artifact write batch contains a duplicate hash")
            }
            val bytes = write.bytes()
            if (
                bytes.size.toLong() != write.identity.sizeBytes ||
                sha256(bytes) != write.identity.sha256
            ) {
                invalid("tunnel artifact write bytes do not match their content identity")
            }
            totalBytes += write.identity.sizeBytes
            if (totalBytes > MAX_ARTIFACT_TOTAL_BYTES) {
                invalid("tunnel artifact write batch exceeds byte capacity")
            }
        }
    }

    private fun planArtifactWrites(
        writes: List<AndroidPlatformArtifactContentWrite>,
    ): ArtifactWritePlan {
        validateArtifactWriteBatch(writes)
        val missing = ArrayList<ArtifactWrite>(writes.size)
        writes.forEach { write ->
            val bytes = write.bytes()
            val existing = readStoredArtifact(write.identity.sha256)
            if (existing == null) {
                missing += ArtifactWrite(write.identity, bytes)
            } else if (
                existing.sizeBytes != write.identity.sizeBytes ||
                !MessageDigest.isEqual(existing.bytes, bytes)
            ) {
                corrupt("immutable tunnel artifact content changed for ${write.identity.sha256}")
            }
        }
        val capacity = readArtifactCapacity()
        val nextCount = capacity.count + missing.size
        val nextBytes = capacity.totalBytes + missing.sumOf { it.identity.sizeBytes }
        return ArtifactWritePlan(
            missing = missing,
            exceedsCapacity = nextCount > MAX_ARTIFACT_ROWS ||
                nextBytes > MAX_ARTIFACT_TOTAL_BYTES,
        )
    }

    private fun deleteUnreferencedArtifactsPreserving(
        contentHashes: Set<String>,
    ): Int {
        val canonicalHashes = contentHashes.toSortedSet()
        val preserveClause = if (canonicalHashes.isEmpty()) {
            ""
        } else {
            "AND tunnel_artifacts.sha256 NOT IN (${List(canonicalHashes.size) { "?" }.joinToString()})"
        }
        return db.delete(
            ARTIFACTS_TABLE,
            """
            NOT EXISTS (
                SELECT 1 FROM tunnel_session
                WHERE tunnel_session.desired_artifact_sha256 = tunnel_artifacts.sha256
                   OR tunnel_session.applied_artifact_sha256 = tunnel_artifacts.sha256
            ) AND NOT EXISTS (
                SELECT 1 FROM host_command_effects
                WHERE host_command_effects.desired_artifact_content_sha256 = tunnel_artifacts.sha256
                   OR host_command_effects.applied_artifact_content_sha256 = tunnel_artifacts.sha256
            ) AND NOT EXISTS (
                SELECT 1 FROM artifact_lifecycle_references
                WHERE artifact_lifecycle_references.content_sha256 = tunnel_artifacts.sha256
            ) $preserveClause
            """.trimIndent(),
            canonicalHashes.toTypedArray().takeIf { it.isNotEmpty() },
        )
    }

    private fun requireInstalledPlatformMeta() {
        val count = scalarLong("SELECT count(*) FROM platform_meta")
        if (count != 1L) invalid("artifact lifecycle requires exactly one installed platform meta row")
    }

    private fun requirePinnedArtifacts(
        pins: List<AndroidTunnelArtifactLifecycleDescriptorPinSqlRow>,
    ) {
        pins.groupBy(AndroidTunnelArtifactLifecycleDescriptorPinSqlRow::contentSha256)
            .forEach { (hash, sameContentPins) ->
                val expectedSize = sameContentPins.first().contentSizeBytes
                val artifact = readStoredArtifact(hash)
                    ?: invalid("artifact lifecycle references missing content $hash")
                if (artifact.sizeBytes != expectedSize) {
                    corrupt("artifact lifecycle content size differs from immutable artifact $hash")
                }
            }
    }

    private fun readStoredArtifact(contentSha256: String): StoredArtifact? = db.rawQuery(
        """
        SELECT size_bytes, config, length(config) AS config_length, typeof(config) AS config_type
        FROM tunnel_artifacts
        WHERE sha256 = ?
        """.trimIndent(),
        arrayOf(contentSha256),
    ).use { cursor ->
        if (!cursor.moveToFirst()) return@use null
        val size = cursor.requiredLong("size_bytes")
        val bytes = cursor.requiredBlob("config")
        val storedLength = cursor.requiredLong("config_length")
        val storedType = cursor.requiredString("config_type")
        if (
            size !in 1L..AndroidPlatformStateStoreRowCodec.MAX_ARTIFACT_BYTES.toLong() ||
            storedLength != size ||
            bytes.size.toLong() != size ||
            storedType != "blob" ||
            sha256(bytes) != contentSha256
        ) {
            corrupt("immutable tunnel artifact metadata is invalid for $contentSha256")
        }
        if (cursor.moveToNext()) corrupt("duplicate immutable tunnel artifact hash")
        StoredArtifact(size, bytes)
    }

    private fun readArtifactCapacity(): ArtifactCapacity {
        val count = scalarLong("SELECT count(*) FROM tunnel_artifacts")
        val totalBytes = scalarLong("SELECT COALESCE(sum(size_bytes), 0) FROM tunnel_artifacts")
        if (count !in 0L..MAX_ARTIFACT_ROWS.toLong() || totalBytes !in 0L..MAX_ARTIFACT_TOTAL_BYTES) {
            corrupt("immutable tunnel artifact capacity is invalid")
        }
        return ArtifactCapacity(count.toInt(), totalBytes)
    }

    private fun scalarLong(sql: String): Long = db.rawQuery(sql, null).use { cursor ->
        if (!cursor.moveToFirst() || cursor.columnCount != 1) {
            corrupt("artifact lifecycle scalar query returned an invalid shape")
        }
        val value = cursor.requiredLong(0)
        if (cursor.moveToNext()) corrupt("artifact lifecycle scalar query returned duplicate rows")
        value
    }

    private fun insertForWrite(table: String, values: ContentValues) {
        try {
            db.insertOrThrow(table, null, values)
        } catch (error: SQLiteException) {
            throw AndroidPlatformStateStoreValidationException(
                "failed to insert $table",
                error,
            )
        }
    }

    private fun requireWriteTransaction() {
        if (!db.inTransaction()) {
            invalid("artifact lifecycle mutation requires a caller-owned SQLite transaction")
        }
    }

    private fun Cursor.requiredString(column: String): String {
        val index = requiredColumn(column)
        if (isNull(index) || getType(index) != Cursor.FIELD_TYPE_STRING) {
            corrupt("$column is not a required SQLite text value")
        }
        return getString(index)
    }

    private fun Cursor.requiredBlob(column: String): ByteArray {
        val index = requiredColumn(column)
        if (isNull(index) || getType(index) != Cursor.FIELD_TYPE_BLOB) {
            corrupt("$column is not a required SQLite blob value")
        }
        return getBlob(index).copyOf()
    }

    private fun Cursor.requiredLong(column: String): Long = requiredLong(requiredColumn(column))

    private fun Cursor.requiredLong(index: Int): Long {
        if (isNull(index) || getType(index) != Cursor.FIELD_TYPE_INTEGER) {
            corrupt("SQLite column $index is not a required integer value")
        }
        return getLong(index)
    }

    private fun Cursor.requiredBoolean(column: String): Boolean = when (val value = requiredLong(column)) {
        0L -> false
        1L -> true
        else -> corrupt("$column is not a canonical SQLite boolean")
    }

    private fun Cursor.requiredColumn(column: String): Int = getColumnIndex(column).also { index ->
        if (index < 0) corrupt("SQLite result is missing $column")
    }

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .toLowercaseHex()

    private fun Boolean.sqlite(): Int = if (this) 1 else 0

    private fun corrupt(message: String): Nothing =
        throw AndroidPlatformStateStoreCorruptException(message)

    private fun invalid(message: String): Nothing =
        throw AndroidPlatformStateStoreValidationException(message)

    private data class ArtifactWrite(
        val identity: AndroidTunnelArtifactContentIdentity,
        val bytes: ByteArray,
    )

    private data class StoredArtifact(
        val sizeBytes: Long,
        val bytes: ByteArray,
    )

    private data class ArtifactCapacity(
        val count: Int,
        val totalBytes: Long,
    )

    private data class ArtifactWritePlan(
        val missing: List<ArtifactWrite>,
        val exceedsCapacity: Boolean,
    )

    private companion object {
        const val SINGLETON = 1
        const val ARTIFACTS_TABLE = "tunnel_artifacts"
        const val LIFECYCLE_STATE_TABLE = "artifact_lifecycle_state"
        const val LIFECYCLE_REFERENCES_TABLE = "artifact_lifecycle_references"
        const val MAX_ARTIFACT_ROWS = 16
        const val MAX_ARTIFACT_TOTAL_BYTES = 64L * 1024 * 1024
        const val MAX_PERSISTED_REFERENCE_ROWS = 512

        val REFERENCE_COLUMNS = arrayOf(
            "lifecycle_singleton",
            "lifecycle_epoch",
            "content_sha256",
            "content_size_bytes",
            "source_lineage",
            "source_generation",
            "smart_routing",
        )
        const val REFERENCE_ORDER =
            "content_sha256 ASC, content_size_bytes ASC, source_lineage ASC, " +
                "source_generation ASC, smart_routing ASC"
    }
}

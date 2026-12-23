package app.netpilot.android

import android.content.ContentValues
import android.database.Cursor
import android.database.sqlite.SQLiteDatabase

/** Typed SQL boundary. Callers own transaction begin/commit/rollback. */
internal class AndroidPlatformStateSqliteDataAccess(
    private val db: SQLiteDatabase,
) {
    fun readHostStateVersion(): AndroidHostStateVersion? = readMeta()?.let { meta ->
        AndroidHostStateVersion(meta.hostLineage, meta.hostGeneration)
    }

    fun readRoutingPolicyHandoff(): AndroidRoutingPolicyAuthorityHandoff? = single(
        table = "routing_policy_handoff",
        columns = arrayOf(
            "state",
            "legacy_smart_routing",
            "legacy_preferences_generation",
            "legacy_host_lineage",
            "legacy_host_generation",
            "core_mutation_logical_id",
            "core_state_lineage",
            "core_state_generation",
            "adoption_witness_sha256",
        ),
    ) { cursor ->
        val coreLineage = cursor.nullableString("core_state_lineage")
        val coreGeneration = cursor.nullableLong("core_state_generation")
        if ((coreLineage == null) != (coreGeneration == null)) {
            corrupt("routing-policy handoff Core StateVersion is partial")
        }
        AndroidRoutingPolicyAuthorityHandoff(
            state = when (cursor.requiredString("state")) {
                "legacy" -> AndroidRoutingPolicyHandoffState.Legacy
                "core_committed_host_pending" ->
                    AndroidRoutingPolicyHandoffState.CoreCommittedHostPending
                "complete" -> AndroidRoutingPolicyHandoffState.Complete
                else -> corrupt("routing-policy handoff state is invalid")
            },
            legacySmartRouting = cursor.requiredBoolean("legacy_smart_routing"),
            legacyPreferencesGeneration = cursor.requiredLong(
                "legacy_preferences_generation",
            ),
            legacyHostStateVersion = AndroidHostStateVersion(
                cursor.requiredString("legacy_host_lineage"),
                cursor.requiredLong("legacy_host_generation"),
            ),
            coreMutationLogicalID = cursor.nullableString("core_mutation_logical_id"),
            coreStateVersion = coreLineage?.let {
                AndroidCoreStateVersion(it, requireNotNull(coreGeneration))
            },
            adoptionWitnessSHA256 = cursor.nullableString("adoption_witness_sha256"),
        )
    }

    fun reserveRoutingPolicyAdoption(
        expected: AndroidRoutingPolicyAuthorityHandoff,
        logicalID: String,
        expectedCoreStateVersion: AndroidCoreStateVersion,
    ): Boolean = db.update(
        "routing_policy_handoff",
        ContentValues().apply {
            put("core_mutation_logical_id", logicalID)
            put("core_state_lineage", expectedCoreStateVersion.lineage)
            put("core_state_generation", expectedCoreStateVersion.generation)
        },
        routingPolicyHandoffWhere(expected) + " AND core_mutation_logical_id IS NULL",
        routingPolicyHandoffArgs(expected),
    ) == 1

    fun recordRoutingPolicyCoreCommit(
        expected: AndroidRoutingPolicyAuthorityHandoff,
        committedCoreStateVersion: AndroidCoreStateVersion,
        adoptionWitnessSHA256: String,
    ): Boolean = db.update(
        "routing_policy_handoff",
        ContentValues().apply {
            put("state", "core_committed_host_pending")
            put("core_state_lineage", committedCoreStateVersion.lineage)
            put("core_state_generation", committedCoreStateVersion.generation)
            put("adoption_witness_sha256", adoptionWitnessSHA256)
        },
        routingPolicyHandoffWhere(expected),
        routingPolicyHandoffArgs(expected),
    ) == 1

    fun completeRoutingPolicyHandoff(
        expected: AndroidRoutingPolicyAuthorityHandoff,
    ): Boolean = db.update(
        "routing_policy_handoff",
        ContentValues().apply { put("state", "complete") },
        routingPolicyHandoffWhere(expected),
        routingPolicyHandoffArgs(expected),
    ) == 1

    /** Reads only the immutable artifact identity; config BLOB is not selected. */
    fun readSessionArtifactSha256(): String? = db.query(
        "tunnel_session",
        arrayOf("desired_artifact_sha256"),
        "singleton = 1",
        null,
        null,
        null,
        null,
    ).use { cursor ->
        if (!cursor.moveToFirst()) return@use null
        val value = cursor.nullableString("desired_artifact_sha256")
        if (cursor.moveToNext()) corrupt("duplicate tunnel session singleton")
        value
    }

    fun readRows(): AndroidPlatformStateRows? = readRows(readMeta())

    internal fun readRowsPreV5ForTest(): AndroidPlatformStateRows? {
        check(db.version in 1..4) { "pre-v5 read requires database version 1 through 4" }
        return readRows(readMeta(includeEffectHistoryFloor = false))
    }

    private fun readRows(meta: AndroidPlatformMetaRow?): AndroidPlatformStateRows? {
        meta ?: return null
        val session = readSession()
        val artifact = session?.desiredArtifactSha256?.let(::readArtifact)
        return AndroidPlatformStateRows(
            meta = meta,
            preferences = readPreferences(),
            session = session,
            artifact = artifact,
            permissions = readPermissions(),
            hostCommands = readCommands(),
            corruptSnapshot = readCorruptSnapshot(),
        )
    }

    fun insertInitial(rows: AndroidPlatformStateRows) = insertInitialRows(
        rows = rows,
        includeEffectHistoryFloor = true,
    )

    /** Portable fixture insertion for canonical pre-v5 schemas that lack the effect floor. */
    internal fun insertInitialPreV5ForTest(rows: AndroidPlatformStateRows) {
        check(db.version in 1..4) { "pre-v5 insertion requires database version 1 through 4" }
        insertInitialRows(rows, includeEffectHistoryFloor = false)
    }

    private fun insertInitialRows(
        rows: AndroidPlatformStateRows,
        includeEffectHistoryFloor: Boolean,
    ) {
        val existing = readMeta(includeEffectHistoryFloor)
        check(existing == null) { "platform state is already installed" }
        insertOrThrow(
            "platform_meta",
            rows.meta.values(includeEffectHistoryFloor = includeEffectHistoryFloor),
        )
        rows.preferences?.let { insertOrThrow("platform_preferences", it.values()) }
        rows.preferences?.takeIf {
            db.version >= AndroidPlatformStateSqliteSchema.QUICK_SETTINGS_DATABASE_VERSION
        }?.let { preferences ->
            insertOrThrow(
                "routing_policy_handoff",
                ContentValues().apply {
                    put("singleton", 1)
                    put("state", "legacy")
                    put("legacy_smart_routing", if (preferences.smartRouting) 1 else 0)
                    put("legacy_preferences_generation", preferences.generation)
                    put("legacy_host_lineage", rows.meta.hostLineage)
                    put("legacy_host_generation", rows.meta.hostGeneration)
                },
            )
        }
        rows.artifact?.let(::ensureArtifact)
        rows.session?.let { insertOrThrow("tunnel_session", it.values()) }
        rows.permissions.forEach { insertOrThrow("vpn_permission_requests", it.values()) }
        rows.hostCommands.forEach { insertOrThrow("host_commands", it.values()) }
        rows.corruptSnapshot?.let { insertOrThrow("corrupt_tunnel_snapshot", it.values()) }
    }

    /**
     * Applies only changed normalized rows. The final meta UPDATE repeats the exact CAS in SQL; a
     * false result must cause the surrounding transaction to roll back.
     */
    fun updateExpected(
        expected: AndroidHostStateVersion,
        rows: AndroidPlatformStateRows,
        garbageCollectArtifacts: Boolean = true,
    ): Boolean = updateExpectedRows(
        expected, rows, garbageCollectArtifacts, currentHostCommands = null,
    )

    /**
     * The Authority DAO has read and validated [currentRows] in this same transaction. Its
     * intervening dependent/artifact cleanup cannot change host_commands, so reuse that projection
     * while retaining both the live HostVersion check and final SQL CAS. This is not a cache for
     * another transaction; ordinary base callers still use [updateExpected] and read their rows.
     */
    fun updateExpectedFromAggregateRead(
        expected: AndroidHostStateVersion,
        currentRows: AndroidPlatformStateRows,
        rows: AndroidPlatformStateRows,
        garbageCollectArtifacts: Boolean = true,
    ): Boolean {
        check(db.inTransaction()) { "aggregate predecessor reuse requires a caller transaction" }
        check(
            currentRows.meta.hostLineage == expected.lineage &&
                currentRows.meta.hostGeneration == expected.generation,
        ) { "aggregate predecessor must bind the expected HostVersion" }
        return updateExpectedRows(
            expected, rows, garbageCollectArtifacts, currentRows.hostCommands,
        )
    }

    private fun updateExpectedRows(
        expected: AndroidHostStateVersion,
        rows: AndroidPlatformStateRows,
        garbageCollectArtifacts: Boolean,
        currentHostCommands: List<AndroidPlatformHostCommandRow>?,
    ): Boolean {
        val current = readHostStateVersion() ?: return false
        if (current != expected) return false

        syncPreferences(rows.preferences)
        rows.artifact?.let(::ensureArtifact)

        // Remove old permission FKs before replacing their owning session capability.
        syncPermissions(rows.permissions, deleteOnly = true)
        syncSession(rows.session)
        syncCorruptSnapshot(rows.corruptSnapshot)
        syncPermissions(rows.permissions, deleteOnly = false)
        syncCommands(rows.hostCommands, currentHostCommands ?: readCommands())

        val changed = db.update(
            "platform_meta",
            rows.meta.values(includeSingleton = false),
            "singleton = 1 AND host_lineage = ? AND host_generation = ?",
            arrayOf(expected.lineage, expected.generation.toString()),
        )
        if (changed != 1) return false

        if (garbageCollectArtifacts) deleteUnreferencedArtifacts()
        return true
    }

    /** Deletes content only after every normalized authority pin has been written in this transaction. */
    fun deleteUnreferencedArtifacts() {
        db.execSQL(
            """
            DELETE FROM tunnel_artifacts
            WHERE NOT EXISTS (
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
            )
            """.trimIndent(),
        )
    }

    /** O(1) permission callback transaction body; neither artifact nor command rows are selected. */
    fun updatePermissionResultExpected(
        expected: AndroidHostStateVersion,
        requestCode: Int,
        expectedSessionRef: AndroidTunnelSessionRef,
        expectedRequestedUnixMs: Long,
        granted: Boolean,
    ): AndroidPlatformPermissionResultCommitResult {
        val current = readHostStateVersion()
            ?: return AndroidPlatformPermissionResultCommitResult.Conflict(expected)
        val registration = db.query(
            "vpn_permission_requests",
            PERMISSION_COLUMNS,
            "request_code = ?",
            arrayOf(requestCode.toString()),
            null,
            null,
            null,
        ).use { cursor ->
            if (!cursor.moveToFirst()) return@use null
            val row = cursor.permissionRow()
            if (cursor.moveToNext()) corrupt("duplicate VPN permission request code")
            row
        } ?: return AndroidPlatformPermissionResultCommitResult.Conflict(current)
        if (
            registration.sessionToken != expectedSessionRef.token ||
            registration.sessionGeneration != expectedSessionRef.generation ||
            registration.requestedUnixMs != expectedRequestedUnixMs
        ) {
            return AndroidPlatformPermissionResultCommitResult.Conflict(current)
        }
        if (!hasExactWaitingStartOwner(registration)) {
            return AndroidPlatformPermissionResultCommitResult.Conflict(current)
        }
        registration.resultGranted?.let { durable ->
            return if (
                durable == granted &&
                expected.lineage == current.lineage &&
                expected.generation <= current.generation
            ) {
                AndroidPlatformPermissionResultCommitResult.Replay(current)
            } else {
                AndroidPlatformPermissionResultCommitResult.Conflict(current)
            }
        }
        if (current != expected) {
            return AndroidPlatformPermissionResultCommitResult.Conflict(current)
        }
        if (current.generation == Long.MAX_VALUE) {
            throw AndroidPlatformStateStoreValidationException("host state generation is exhausted")
        }
        val nextVersion = AndroidHostStateVersion(current.lineage, current.generation + 1)
        val permissionValues = ContentValues().apply {
            put("result_granted", granted.sqlite())
        }
        val permissionChanged = db.update(
            "vpn_permission_requests",
            permissionValues,
            "request_code = ? AND session_token = ? AND session_generation = ? AND " +
                "requested_unix_ms = ? AND result_granted IS NULL",
            arrayOf(
                requestCode.toString(),
                expectedSessionRef.token,
                expectedSessionRef.generation.toString(),
                expectedRequestedUnixMs.toString(),
            ),
        )
        if (permissionChanged != 1) {
            return AndroidPlatformPermissionResultCommitResult.Conflict(current)
        }
        val metaValues = ContentValues().apply { put("host_generation", nextVersion.generation) }
        val metaChanged = db.update(
            "platform_meta",
            metaValues,
            "singleton = 1 AND host_lineage = ? AND host_generation = ?",
            arrayOf(current.lineage, current.generation.toString()),
        )
        if (metaChanged != 1) {
            return AndroidPlatformPermissionResultCommitResult.Conflict(current)
        }
        return AndroidPlatformPermissionResultCommitResult.Committed(nextVersion)
    }

    private fun hasExactWaitingStartOwner(
        registration: AndroidPlatformPermissionRow,
    ): Boolean {
        if (scalarLong("SELECT count(*) FROM vpn_permission_requests") != 1L) return false
        val sessionCursor = db.query(
            "tunnel_session",
            arrayOf("phase", "token", "generation", "revision", "updated_unix_ms"),
            "singleton = 1",
            null,
            null,
            null,
            null,
        ).use { cursor ->
            if (!cursor.moveToFirst()) return@use null
            if (cursor.requiredString("phase") != AndroidTunnelSessionPhase.PendingPermission.wireValue) {
                return@use null
            }
            val token = cursor.requiredString("token")
            val generation = cursor.requiredLong("generation")
            val revision = cursor.requiredLong("revision")
            val updatedAt = cursor.requiredLong("updated_unix_ms")
            if (cursor.moveToNext()) corrupt("duplicate tunnel session singleton")
            AndroidTunnelSessionCursor(
                AndroidTunnelSessionRef(token, generation),
                revision,
                updatedAt,
            )
        } ?: return false
        if (
            sessionCursor.ref.token != registration.sessionToken ||
            sessionCursor.ref.generation != registration.sessionGeneration
        ) {
            return false
        }
        val ownerCount = db.rawQuery(
            """
            SELECT count(*) FROM host_commands
            WHERE operation = ? AND phase = ? AND state = ?
              AND target_token = ? AND target_generation = ?
              AND target_revision = ? AND target_updated_unix_ms = ?
            """.trimIndent(),
            arrayOf(
                AndroidHostCommandOperation.StartTunnel.protoSymbol,
                AndroidHostCommandPhase.WaitingExternal.wireValue,
                AndroidHostCommandState.Running.wireValue,
                sessionCursor.ref.token,
                sessionCursor.ref.generation.toString(),
                sessionCursor.revision.toString(),
                sessionCursor.updatedUnixMs.toString(),
            ),
        ).use { cursor ->
            if (!cursor.moveToFirst()) return@use 0L
            cursor.requiredLong(0)
        }
        return ownerCount == 1L
    }

    fun artifactStats(): AndroidPlatformStateArtifactStats = AndroidPlatformStateArtifactStats(
        count = scalarLong("SELECT count(*) FROM tunnel_artifacts"),
        totalBytes = scalarLong("SELECT COALESCE(sum(size_bytes), 0) FROM tunnel_artifacts"),
    )

    private fun readMeta(
        includeEffectHistoryFloor: Boolean = true,
    ): AndroidPlatformMetaRow? {
        val columns = mutableListOf(
            "schema_version",
            "host_lineage",
            "host_generation",
            "dedupe_floor_unix_ms",
        ).apply {
            if (includeEffectHistoryFloor) add("effect_history_floor_unix_ms")
        }.toTypedArray()
        return single(
            table = "platform_meta",
            columns = columns,
        ) { cursor ->
            AndroidPlatformMetaRow(
                schemaVersion = cursor.requiredInt("schema_version"),
                hostLineage = cursor.requiredString("host_lineage"),
                hostGeneration = cursor.requiredLong("host_generation"),
                dedupeFloorUnixMs = cursor.requiredLong("dedupe_floor_unix_ms"),
                effectHistoryFloorUnixMs = if (includeEffectHistoryFloor) {
                    cursor.requiredLong("effect_history_floor_unix_ms")
                } else {
                    0L
                },
            )
        }
    }

    private fun readPreferences(): AndroidPlatformPreferencesRow? {
        val hasQuickSettingsAcknowledgement =
            db.version >= AndroidPlatformStateSqliteSchema.QUICK_SETTINGS_DATABASE_VERSION
        val hasStartupCheckPreference =
            db.version >= AndroidPlatformStateSqliteSchema.STARTUP_SELF_TEST_DATABASE_VERSION
        val hasProfileIntroduction =
            db.version >= AndroidPlatformStateSqliteSchema.PROFILE_INTRODUCTION_DATABASE_VERSION
        val columns = mutableListOf(
            "language_tag",
            "smart_routing",
            "generation",
        ).apply {
            if (hasQuickSettingsAcknowledgement) {
                add("quick_settings_hint_acknowledged")
            }
            if (hasStartupCheckPreference) add("startup_self_test_disabled")
            if (hasProfileIntroduction) add("profile_introduction_sha256")
        }.toTypedArray()
        return single(
            table = "platform_preferences",
            columns = columns,
        ) { cursor ->
            AndroidPlatformPreferencesRow(
                languageTag = cursor.requiredString("language_tag"),
                smartRouting = cursor.requiredBoolean("smart_routing"),
                generation = cursor.requiredLong("generation"),
                quickSettingsHintAcknowledged = if (hasQuickSettingsAcknowledgement) {
                    cursor.requiredBoolean("quick_settings_hint_acknowledged")
                } else {
                    false
                },
                startupSelfTestDisabled = hasStartupCheckPreference &&
                    cursor.requiredBoolean("startup_self_test_disabled"),
                profileIntroductionSha256 = if (hasProfileIntroduction) {
                    cursor.requiredString("profile_introduction_sha256")
                } else {
                    ""
                },
            )
        }
    }

    private fun readSession(): AndroidPlatformSessionRow? = single(
        table = "tunnel_session",
        columns = SESSION_COLUMNS,
    ) { cursor -> cursor.sessionRow() }

    private fun readArtifact(sha256: String): AndroidPlatformArtifactRow {
        val metadata = db.rawQuery(
            "SELECT sha256, size_bytes, length(config) AS config_length, " +
                "typeof(config) AS config_type FROM tunnel_artifacts WHERE sha256 = ?",
            arrayOf(sha256),
        ).use { cursor ->
            if (!cursor.moveToFirst()) throw AndroidPlatformStateSqliteSnapshotChangedException()
            val identity = cursor.requiredString("sha256")
            val size = cursor.requiredLong("size_bytes")
            val length = cursor.requiredLong("config_length")
            val type = cursor.requiredString("config_type")
            if (cursor.moveToNext()) corrupt("duplicate tunnel artifact identity")
            if (
                identity != sha256 ||
                size !in 1L..AndroidPlatformStateStoreRowCodec.MAX_ARTIFACT_BYTES.toLong() ||
                length != size ||
                type != "blob"
            ) {
                corrupt("tunnel artifact metadata is invalid")
            }
            identity to size
        }
        return single(
            table = "tunnel_artifacts",
            columns = arrayOf("config"),
            selection = "sha256 = ?",
            selectionArgs = arrayOf(sha256),
        ) { cursor ->
            AndroidPlatformArtifactRow(
                sha256 = metadata.first,
                sizeBytes = metadata.second,
                config = cursor.requiredBlob("config"),
            )
        } ?: throw AndroidPlatformStateSqliteSnapshotChangedException()
    }

    private fun readPermissions(): List<AndroidPlatformPermissionRow> = many(
        table = "vpn_permission_requests",
        columns = PERMISSION_COLUMNS,
        orderBy = "request_code ASC",
    ) { cursor -> cursor.permissionRow() }

    private fun readCommands(): List<AndroidPlatformHostCommandRow> = many(
        table = "host_commands",
        columns = COMMAND_COLUMNS,
        orderBy = "created_unix_ms ASC, logical_id ASC",
    ) { cursor -> cursor.commandRow() }

    private fun readCorruptSnapshot(): AndroidPlatformCorruptSnapshotRow? = single(
        table = "corrupt_tunnel_snapshot",
        columns = arrayOf("sha256", "size_bytes"),
    ) { cursor ->
        AndroidPlatformCorruptSnapshotRow(
            sha256 = cursor.requiredString("sha256"),
            sizeBytes = cursor.requiredLong("size_bytes"),
        )
    }

    private fun ensureArtifact(row: AndroidPlatformArtifactRow) {
        val existingSize = db.query(
            "tunnel_artifacts",
            arrayOf("size_bytes"),
            "sha256 = ?",
            arrayOf(row.sha256),
            null,
            null,
            null,
        ).use { cursor ->
            if (!cursor.moveToFirst()) null else cursor.requiredLong("size_bytes").also {
                if (cursor.moveToNext()) corrupt("duplicate tunnel artifact identity")
            }
        }
        if (existingSize != null) {
            if (existingSize != row.sizeBytes) corrupt("immutable tunnel artifact size changed")
            return
        }
        insertOrThrow("tunnel_artifacts", row.values())
    }

    private fun syncPreferences(next: AndroidPlatformPreferencesRow?) {
        val current = readPreferences()
        when {
            next == null && current != null -> db.delete("platform_preferences", "singleton = 1", null)
            next != null && current == null -> insertOrThrow("platform_preferences", next.values())
            next != null && next != current -> requireUpdated(
                "platform_preferences",
                next.values(includeSingleton = false),
                "singleton = 1",
                null,
            )
        }
    }

    private fun syncSession(next: AndroidPlatformSessionRow?) {
        val current = readSession()
        when {
            next == null && current != null -> db.delete("tunnel_session", "singleton = 1", null)
            next != null && current == null -> insertOrThrow("tunnel_session", next.values())
            next != null && next != current -> requireUpdated(
                "tunnel_session",
                next.values(includeSingleton = false),
                "singleton = 1",
                null,
            )
        }
    }

    private fun syncCorruptSnapshot(next: AndroidPlatformCorruptSnapshotRow?) {
        val current = readCorruptSnapshot()
        when {
            next == null && current != null -> db.delete("corrupt_tunnel_snapshot", "singleton = 1", null)
            next != null && current == null -> insertOrThrow("corrupt_tunnel_snapshot", next.values())
            next != null && next != current -> requireUpdated(
                "corrupt_tunnel_snapshot",
                next.values(includeSingleton = false),
                "singleton = 1",
                null,
            )
        }
    }

    private fun syncPermissions(next: List<AndroidPlatformPermissionRow>, deleteOnly: Boolean) {
        val desired = next.associateBy(AndroidPlatformPermissionRow::requestCode)
        val current = readPermissions().associateBy(AndroidPlatformPermissionRow::requestCode)
        current.forEach { (requestCode, row) ->
            val replacement = desired[requestCode]
            if (replacement == null || replacement != row) {
                db.delete(
                    "vpn_permission_requests",
                    "request_code = ?",
                    arrayOf(requestCode.toString()),
                )
            }
        }
        if (deleteOnly) return
        desired.forEach { (requestCode, row) ->
            if (current[requestCode] != row) insertOrThrow("vpn_permission_requests", row.values())
        }
    }

    private fun syncCommands(
        next: List<AndroidPlatformHostCommandRow>,
        currentRows: List<AndroidPlatformHostCommandRow>,
    ) {
        val desired = next.associateBy(AndroidPlatformHostCommandRow::logicalID)
        val current = currentRows.associateBy(AndroidPlatformHostCommandRow::logicalID)
        (current.keys - desired.keys).forEach { logicalID ->
            db.delete("host_commands", "logical_id = ?", arrayOf(logicalID))
        }
        desired.forEach { (logicalID, row) ->
            when (current[logicalID]) {
                null -> insertOrThrow("host_commands", row.values())
                row -> Unit
                else -> requireUpdated(
                    "host_commands",
                    row.values(includeLogicalID = false),
                    "logical_id = ?",
                    arrayOf(logicalID),
                )
            }
        }
    }

    private fun <Value> single(
        table: String,
        columns: Array<String>,
        selection: String? = null,
        selectionArgs: Array<String>? = null,
        mapper: (Cursor) -> Value,
    ): Value? = db.query(table, columns, selection, selectionArgs, null, null, null).use { cursor ->
        if (!cursor.moveToFirst()) return@use null
        val value = mapper(cursor)
        if (cursor.moveToNext()) corrupt("$table contains more than one singleton row")
        value
    }

    private fun <Value> many(
        table: String,
        columns: Array<String>,
        orderBy: String,
        mapper: (Cursor) -> Value,
    ): List<Value> = db.query(table, columns, null, null, null, null, orderBy).use { cursor ->
        buildList {
            while (cursor.moveToNext()) add(mapper(cursor))
        }
    }

    private fun insertOrThrow(table: String, values: ContentValues) {
        if (db.insertOrThrow(table, null, values) == -1L) corrupt("insert into $table returned no row")
    }

    private fun requireUpdated(
        table: String,
        values: ContentValues,
        selection: String,
        selectionArgs: Array<String>?,
    ) {
        if (db.update(table, values, selection, selectionArgs) != 1) {
            corrupt("update of $table did not affect one exact row")
        }
    }

    private fun scalarLong(sql: String): Long = db.rawQuery(sql, null).use { cursor ->
        if (!cursor.moveToFirst() || cursor.columnCount != 1) corrupt("scalar query failed")
        cursor.requiredLong(0)
    }

    private fun Cursor.sessionRow(): AndroidPlatformSessionRow = AndroidPlatformSessionRow(
        phase = requiredString("phase"),
        token = requiredString("token"),
        generation = requiredLong("generation"),
        revision = requiredLong("revision"),
        desiredArtifactSha256 = nullableString("desired_artifact_sha256"),
        appliedArtifactSha256 = nullableString("applied_artifact_sha256"),
        configCoreLineage = nullableString("config_core_lineage"),
        configCoreGeneration = nullableLong("config_core_generation"),
        profileID = nullableString("profile_id"),
        smartRouting = nullableBoolean("smart_routing"),
        clashPort = nullableInt("clash_port"),
        updatedUnixMs = requiredLong("updated_unix_ms"),
        runtimeApplyState = requiredString("runtime_apply_state"),
        runtimeTargetLineage = nullableString("runtime_target_lineage"),
        runtimeTargetGeneration = nullableLong("runtime_target_generation"),
        runtimeAppliedLineage = nullableString("runtime_applied_lineage"),
        runtimeAppliedGeneration = nullableLong("runtime_applied_generation"),
        runtimeError = requiredString("runtime_error"),
        runtimeRecoveryRequired = requiredBoolean("runtime_recovery_required"),
    )

    private fun routingPolicyHandoffWhere(
        expected: AndroidRoutingPolicyAuthorityHandoff,
    ): String = buildString {
        append(
            "singleton = 1 AND state = ? AND legacy_smart_routing = ? AND " +
                "legacy_preferences_generation = ? AND legacy_host_lineage = ? AND " +
                "legacy_host_generation = ?",
        )
        append(if (expected.coreMutationLogicalID == null) {
            " AND core_mutation_logical_id IS NULL"
        } else {
            " AND core_mutation_logical_id = ?"
        })
        append(if (expected.coreStateVersion == null) {
            " AND core_state_lineage IS NULL AND core_state_generation IS NULL"
        } else {
            " AND core_state_lineage = ? AND core_state_generation = ?"
        })
        append(if (expected.adoptionWitnessSHA256 == null) {
            " AND adoption_witness_sha256 IS NULL"
        } else {
            " AND adoption_witness_sha256 = ?"
        })
    }

    private fun routingPolicyHandoffArgs(
        expected: AndroidRoutingPolicyAuthorityHandoff,
    ): Array<String> = buildList {
        add(
            when (expected.state) {
                AndroidRoutingPolicyHandoffState.Legacy -> "legacy"
                AndroidRoutingPolicyHandoffState.CoreCommittedHostPending ->
                    "core_committed_host_pending"
                AndroidRoutingPolicyHandoffState.Complete -> "complete"
            },
        )
        add(if (expected.legacySmartRouting) "1" else "0")
        add(expected.legacyPreferencesGeneration.toString())
        add(expected.legacyHostStateVersion.lineage)
        add(expected.legacyHostStateVersion.generation.toString())
        expected.coreMutationLogicalID?.let(::add)
        expected.coreStateVersion?.let { version ->
            add(version.lineage)
            add(version.generation.toString())
        }
        expected.adoptionWitnessSHA256?.let(::add)
    }.toTypedArray()

    private fun Cursor.permissionRow(): AndroidPlatformPermissionRow = AndroidPlatformPermissionRow(
        requestCode = requiredInt("request_code"),
        sessionToken = requiredString("session_token"),
        sessionGeneration = requiredLong("session_generation"),
        resultGranted = nullableBoolean("result_granted"),
        requestedUnixMs = requiredLong("requested_unix_ms"),
    )

    private fun Cursor.commandRow(): AndroidPlatformHostCommandRow = AndroidPlatformHostCommandRow(
        logicalID = requiredString("logical_id"),
        operation = requiredString("operation"),
        payloadFingerprint = requiredString("payload_fingerprint"),
        canonicalPayload = requiredString("canonical_payload"),
        phase = requiredString("phase"),
        state = requiredString("state"),
        createdUnixMs = requiredLong("created_unix_ms"),
        updatedUnixMs = requiredLong("updated_unix_ms"),
        expiresUnixMs = requiredLong("expires_unix_ms"),
        terminalUnixMs = nullableLong("terminal_unix_ms"),
        targetToken = nullableString("target_token"),
        targetGeneration = nullableLong("target_generation"),
        targetRevision = nullableLong("target_revision"),
        targetUpdatedUnixMs = nullableLong("target_updated_unix_ms"),
        resultJSON = nullableString("result_json"),
        errorCode = nullableString("error_code"),
        errorMessage = nullableString("error_message"),
        errorRetryable = nullableBoolean("error_retryable"),
    )

    private fun Cursor.requiredString(name: String): String = requiredString(getColumnIndexOrThrow(name))

    private fun Cursor.requiredString(index: Int): String {
        requireType(index, Cursor.FIELD_TYPE_STRING)
        return getString(index)
    }

    private fun Cursor.nullableString(name: String): String? {
        val index = getColumnIndexOrThrow(name)
        if (isNull(index)) return null
        return requiredString(index)
    }

    private fun Cursor.requiredLong(name: String): Long = requiredLong(getColumnIndexOrThrow(name))

    private fun Cursor.requiredLong(index: Int): Long {
        requireType(index, Cursor.FIELD_TYPE_INTEGER)
        return getLong(index)
    }

    private fun Cursor.nullableLong(name: String): Long? {
        val index = getColumnIndexOrThrow(name)
        if (isNull(index)) return null
        return requiredLong(index)
    }

    private fun Cursor.requiredInt(name: String): Int = requiredLong(name).exactInt(name)

    private fun Cursor.nullableInt(name: String): Int? = nullableLong(name)?.exactInt(name)

    private fun Cursor.requiredBoolean(name: String): Boolean = requiredLong(name).exactBoolean(name)

    private fun Cursor.nullableBoolean(name: String): Boolean? = nullableLong(name)?.exactBoolean(name)

    private fun Cursor.requiredBlob(name: String): ByteArray {
        val index = getColumnIndexOrThrow(name)
        requireType(index, Cursor.FIELD_TYPE_BLOB)
        return getBlob(index).copyOf()
    }

    private fun Cursor.requireType(index: Int, expected: Int) {
        if (getType(index) != expected) corrupt("column ${getColumnName(index)} has an invalid SQLite type")
    }

    private fun Long.exactInt(field: String): Int {
        if (this !in Int.MIN_VALUE.toLong()..Int.MAX_VALUE.toLong()) corrupt("$field is outside Int range")
        return toInt()
    }

    private fun Long.exactBoolean(field: String): Boolean = when (this) {
        0L -> false
        1L -> true
        else -> corrupt("$field is not a canonical SQLite boolean")
    }

    private fun AndroidPlatformMetaRow.values(
        includeSingleton: Boolean = true,
        includeEffectHistoryFloor: Boolean = true,
    ): ContentValues =
        ContentValues().apply {
            if (includeSingleton) put("singleton", 1)
            put("schema_version", schemaVersion)
            put("host_lineage", hostLineage)
            put("host_generation", hostGeneration)
            put("dedupe_floor_unix_ms", dedupeFloorUnixMs)
            if (includeEffectHistoryFloor) {
                put("effect_history_floor_unix_ms", effectHistoryFloorUnixMs)
            }
        }

    private fun AndroidPlatformPreferencesRow.values(includeSingleton: Boolean = true): ContentValues =
        ContentValues().apply {
            if (includeSingleton) put("singleton", 1)
            put("language_tag", languageTag)
            put("smart_routing", smartRouting.sqlite())
            put("generation", generation)
            if (db.version >= AndroidPlatformStateSqliteSchema.QUICK_SETTINGS_DATABASE_VERSION) {
                put(
                    "quick_settings_hint_acknowledged",
                    quickSettingsHintAcknowledged.sqlite(),
                )
            }
            if (db.version >= AndroidPlatformStateSqliteSchema.STARTUP_SELF_TEST_DATABASE_VERSION) {
                put("startup_self_test_disabled", startupSelfTestDisabled.sqlite())
            }
            if (db.version >= AndroidPlatformStateSqliteSchema.PROFILE_INTRODUCTION_DATABASE_VERSION) {
                put("profile_introduction_sha256", profileIntroductionSha256)
            }
        }

    private fun AndroidPlatformArtifactRow.values(): ContentValues = ContentValues().apply {
        put("sha256", sha256)
        put("size_bytes", sizeBytes)
        put("config", configBytes())
    }

    private fun AndroidPlatformSessionRow.values(includeSingleton: Boolean = true): ContentValues =
        ContentValues().apply {
            if (includeSingleton) put("singleton", 1)
            put("phase", phase)
            put("token", token)
            put("generation", generation)
            put("revision", revision)
            putNullable("desired_artifact_sha256", desiredArtifactSha256)
            putNullable("applied_artifact_sha256", appliedArtifactSha256)
            putNullable("config_core_lineage", configCoreLineage)
            putNullable("config_core_generation", configCoreGeneration)
            putNullable("profile_id", profileID)
            putNullable("smart_routing", smartRouting?.sqlite())
            putNullable("clash_port", clashPort)
            put("updated_unix_ms", updatedUnixMs)
            put("runtime_apply_state", runtimeApplyState)
            putNullable("runtime_target_lineage", runtimeTargetLineage)
            putNullable("runtime_target_generation", runtimeTargetGeneration)
            putNullable("runtime_applied_lineage", runtimeAppliedLineage)
            putNullable("runtime_applied_generation", runtimeAppliedGeneration)
            put("runtime_error", runtimeError)
            put("runtime_recovery_required", runtimeRecoveryRequired.sqlite())
        }

    private fun AndroidPlatformPermissionRow.values(): ContentValues = ContentValues().apply {
        put("request_code", requestCode)
        put("session_token", sessionToken)
        put("session_generation", sessionGeneration)
        putNullable("result_granted", resultGranted?.sqlite())
        put("requested_unix_ms", requestedUnixMs)
    }

    private fun AndroidPlatformHostCommandRow.values(
        includeLogicalID: Boolean = true,
    ): ContentValues = ContentValues().apply {
        if (includeLogicalID) put("logical_id", logicalID)
        put("operation", operation)
        put("payload_fingerprint", payloadFingerprint)
        put("canonical_payload", canonicalPayload)
        put("phase", phase)
        put("state", state)
        put("created_unix_ms", createdUnixMs)
        put("updated_unix_ms", updatedUnixMs)
        put("expires_unix_ms", expiresUnixMs)
        putNullable("terminal_unix_ms", terminalUnixMs)
        putNullable("target_token", targetToken)
        putNullable("target_generation", targetGeneration)
        putNullable("target_revision", targetRevision)
        putNullable("target_updated_unix_ms", targetUpdatedUnixMs)
        putNullable("result_json", resultJSON)
        putNullable("error_code", errorCode)
        putNullable("error_message", errorMessage)
        putNullable("error_retryable", errorRetryable?.sqlite())
    }

    private fun AndroidPlatformCorruptSnapshotRow.values(
        includeSingleton: Boolean = true,
    ): ContentValues = ContentValues().apply {
        if (includeSingleton) put("singleton", 1)
        put("sha256", sha256)
        put("size_bytes", sizeBytes)
    }

    private fun ContentValues.putNullable(key: String, value: String?) {
        if (value == null) putNull(key) else put(key, value)
    }

    private fun ContentValues.putNullable(key: String, value: Long?) {
        if (value == null) putNull(key) else put(key, value)
    }

    private fun ContentValues.putNullable(key: String, value: Int?) {
        if (value == null) putNull(key) else put(key, value)
    }

    private fun Boolean.sqlite(): Int = if (this) 1 else 0

    private fun corrupt(message: String): Nothing =
        throw AndroidPlatformStateStoreCorruptException(message)

    private companion object {
        val SESSION_COLUMNS = arrayOf(
            "phase",
            "token",
            "generation",
            "revision",
            "desired_artifact_sha256",
            "applied_artifact_sha256",
            "config_core_lineage",
            "config_core_generation",
            "profile_id",
            "smart_routing",
            "clash_port",
            "updated_unix_ms",
            "runtime_apply_state",
            "runtime_target_lineage",
            "runtime_target_generation",
            "runtime_applied_lineage",
            "runtime_applied_generation",
            "runtime_error",
            "runtime_recovery_required",
        )
        val PERMISSION_COLUMNS = arrayOf(
            "request_code",
            "session_token",
            "session_generation",
            "result_granted",
            "requested_unix_ms",
        )
        val COMMAND_COLUMNS = arrayOf(
            "logical_id",
            "operation",
            "payload_fingerprint",
            "canonical_payload",
            "phase",
            "state",
            "created_unix_ms",
            "updated_unix_ms",
            "expires_unix_ms",
            "terminal_unix_ms",
            "target_token",
            "target_generation",
            "target_revision",
            "target_updated_unix_ms",
            "result_json",
            "error_code",
            "error_message",
            "error_retryable",
        )
    }
}

internal data class AndroidPlatformStateArtifactStats(
    val count: Long,
    val totalBytes: Long,
)

/** A writer committed between the lock-free snapshot collector's individual SELECTs. */
internal class AndroidPlatformStateSqliteSnapshotChangedException : RuntimeException()

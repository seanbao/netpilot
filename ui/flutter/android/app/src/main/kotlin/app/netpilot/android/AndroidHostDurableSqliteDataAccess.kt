package app.netpilot.android

import android.database.Cursor
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteStatement

/**
 * Narrow SQLite adapter for [AndroidHostDurableNormalizedSqlRows].
 *
 * The caller owns the transaction. Commands and artifact bytes must already exist; this adapter
 * mutates only ownership, effect, and manifest dependents and never performs an external effect.
 */
internal class AndroidHostDurableSqliteDataAccess(
    private val database: SQLiteDatabase,
) {
    fun read(
        commands: Map<String, AndroidHostCommandRecord>,
    ): AndroidHostDurableNormalizedSqlRows = readRows(commands, validateAggregate = true)

    /** The owning Authority DAO validates the composed aggregate exactly once after this read. */
    fun readForAggregateValidation(
        commands: Map<String, AndroidHostCommandRecord>,
    ): AndroidHostDurableNormalizedSqlRows = readRows(commands, validateAggregate = false)

    /** O(1) physical predecessor fence for every retained Host row. */
    fun requireSealedMutationWitness() = guarded("verify mutation witness") {
        requireTransaction()
        if (database.version in 1 until AndroidPlatformStateSqliteSchema.QUICK_SETTINGS_DATABASE_VERSION) {
            return@guarded
        }
        database.rawQuery(
            "SELECT mutation_revision, sealed_revision FROM host_history_cardinality " +
                "WHERE singleton = 1",
            null,
        ).use { cursor ->
            if (!cursor.moveToFirst() || cursor.columnCount != 2) {
                fail("Host durable mutation witness is missing")
            }
            val mutationRevision = cursor.requiredLong("mutation_revision")
            val sealedRevision = cursor.requiredLong("sealed_revision")
            if (cursor.moveToNext()) fail("Host durable mutation witness is duplicated")
            if (mutationRevision != sealedRevision) {
                fail("Host durable rows changed outside their sealed Authority transaction")
            }
        }
    }

    /** Publishes the exact physical Host row set only after all write-side checks have passed. */
    fun sealMutationWitness() = guarded("seal mutation witness") {
        requireTransaction()
        if (database.version in 1 until AndroidPlatformStateSqliteSchema.QUICK_SETTINGS_DATABASE_VERSION) {
            return@guarded
        }
        val changed = database.compileStatement(
            "UPDATE host_history_cardinality SET sealed_revision = mutation_revision " +
                "WHERE singleton = 1",
        ).use { statement -> statement.executeUpdateDelete() }
        if (changed != 1) fail("Host durable mutation witness seal failed")
        requireSealedMutationWitness()
    }

    private fun readRows(
        commands: Map<String, AndroidHostCommandRecord>,
        validateAggregate: Boolean,
    ): AndroidHostDurableNormalizedSqlRows = guarded("read") {
        val manifests = database.rawQuery(
            """
            SELECT command_logical_id, command_operation, command_payload_fingerprint,
                   command_created_unix_ms, command_expires_unix_ms, effect_count, last_ordinal
              FROM host_command_effect_manifests
             ORDER BY command_logical_id ASC
            """.trimIndent(),
            null,
        ).use { cursor ->
            buildList {
                while (cursor.moveToNext()) {
                    val logicalID = cursor.requiredString("command_logical_id")
                    val canonicalPayload = commands[logicalID]?.canonicalPayload
                        ?: fail("manifest references a command absent from the supplied authority")
                    add(
                        AndroidHostDurableSqlEffectManifestRow(
                            command = cursor.commandIdentity(canonicalPayload),
                            effectCount = cursor.requiredLong("effect_count"),
                            lastOrdinal = cursor.requiredLong("last_ordinal"),
                        ),
                    )
                }
            }
        }
        val effects = database.rawQuery(
            """
            SELECT *
              FROM host_command_effects
             ORDER BY command_logical_id ASC, command_ordinal ASC, effect_id ASC
            """.trimIndent(),
            null,
        ).use { cursor ->
            buildList {
                while (cursor.moveToNext()) {
                    val logicalID = cursor.requiredString("command_logical_id")
                    val canonicalPayload = commands[logicalID]?.canonicalPayload
                        ?: fail("effect references a command absent from the supplied authority")
                    add(cursor.effectRow(canonicalPayload))
                }
            }
        }
        val ownership = database.rawQuery(
            """
            SELECT singleton, execution_owner_logical_id, reserved_stop_logical_id,
                   blocking_owner_logical_id, blocking_effect_id, cleanup_token,
                   cleanup_generation, cleanup_revision, cleanup_updated_unix_ms, wait_reason
              FROM host_lifecycle_ownership
             ORDER BY singleton ASC
            """.trimIndent(),
            null,
        ).use { cursor ->
            buildList {
                while (cursor.moveToNext()) add(cursor.ownershipRow())
            }
        }
        AndroidHostDurableNormalizedSqlRows(manifests, effects, ownership).also { rows ->
            if (validateAggregate) AndroidHostDurableSqlRowsCodec.decode(commands, rows)
        }
    }

    /** Deletes FK dependents in the only safe order. */
    fun clearDependents() = guarded("clear dependents") {
        requireTransaction()
        database.delete(OWNERSHIP_TABLE, null, null)
        database.delete(EFFECT_TABLE, null, null)
        database.delete(MANIFEST_TABLE, null, null)
    }

    /**
     * The Authority DAO has read and validated this exact predecessor in the same transaction.
     * Replace only changed command bundles; retained history stays physically untouched. Ownership
     * is cleared first because its blocking-effect FK may point into a changed bundle.
     */
    fun clearChangedDependents(
        expected: AndroidHostDurableNormalizedSqlRows,
        next: AndroidHostDurableNormalizedSqlRows,
    ): Set<String> = guarded("clear changed dependents") {
        requireTransaction()
        val oldManifests = expected.effectManifests.associateBy { it.command.logicalID }
        val newManifests = next.effectManifests.associateBy { it.command.logicalID }
        val oldEffects = expected.effects.groupBy { it.command.logicalID }
        val newEffects = next.effects.groupBy { it.command.logicalID }
        val changed = (oldManifests.keys + newManifests.keys).filterTo(linkedSetOf()) {
            oldManifests[it] != newManifests[it] || oldEffects[it] != newEffects[it]
        }
        if (database.delete(OWNERSHIP_TABLE, null, null) != expected.lifecycleOwnership.size) {
            fail("changed dependents ownership predecessor differs from its Authority")
        }
        for (logicalID in changed) {
            val args = arrayOf(logicalID)
            if (database.delete(EFFECT_TABLE, "command_logical_id = ?", args) !=
                oldEffects[logicalID].orEmpty().size
            ) {
                fail("changed effect bundle differs from its Authority")
            }
            if (database.delete(MANIFEST_TABLE, "command_logical_id = ?", args) !=
                if (logicalID in oldManifests) 1 else 0
            ) {
                fail("changed manifest differs from its Authority")
            }
        }
        changed
    }

    /** Completes clearChangedDependents after the owning transaction updates base command rows. */
    fun insertChangedDependents(
        next: AndroidHostDurableNormalizedSqlRows,
        changedCommandIDs: Set<String>,
    ) = guarded("insert changed dependents") {
        requireTransaction()
        insertManifests(next.effectManifests.filter { it.command.logicalID in changedCommandIDs })
        insertEffects(next.effects.filter { it.command.logicalID in changedCommandIDs })
        insertOwnership(next.lifecycleOwnership)
    }

    /** Inserts one complete normalized projection. The caller must clear old dependents first. */
    fun insert(rows: AndroidHostDurableNormalizedSqlRows) = guarded("insert") {
        requireTransaction()
        val commands = loadReferencedCommands(rows)
        AndroidHostDurableSqlRowsCodec.decode(commands, rows)
        insertValidatedRows(rows)
    }

    /** The owning Authority DAO has already decoded and validated the complete aggregate. */
    fun insertValidatedByAggregate(rows: AndroidHostDurableNormalizedSqlRows) =
        guarded("insert aggregate-validated rows") {
            requireTransaction()
            insertValidatedRows(rows)
        }

    private fun insertValidatedRows(rows: AndroidHostDurableNormalizedSqlRows) {
        insertManifests(rows.effectManifests)
        insertEffects(rows.effects)
        insertOwnership(rows.lifecycleOwnership)
    }

    /**
     * Appends one already-validated command projection and replaces only the ownership singleton.
     *
     * The complete predecessor/candidate models were classified before the transaction. Exact
     * HostVersion CAS remains owned by the Authority DAO; these targeted counts and FK inserts make
     * a same-version row mismatch fail closed without scanning or rewriting retained histories.
     */
    fun appendAdmission(
        expected: AndroidHostDurableNormalizedSqlRows,
        next: AndroidHostDurableNormalizedSqlRows,
        commandLogicalID: String,
    ) = guarded("append admission") {
        requireTransaction()
        val manifest = next.effectManifests.singleOrNull {
            it.command.logicalID == commandLogicalID
        } ?: fail("append admission omitted its exact effect manifest")
        val effects = next.effects.filter { it.command.logicalID == commandLogicalID }
        if (
            expected.effectManifests.any { it.command.logicalID == commandLogicalID } ||
            expected.effects.any { it.command.logicalID == commandLogicalID } ||
            next.effectManifests.size != expected.effectManifests.size + 1 ||
            next.effects.size != expected.effects.size + effects.size ||
            next.lifecycleOwnership.size != 1 ||
            expected.lifecycleOwnership.size != 1
        ) {
            fail("append admission is not one normalized Host command delta")
        }
        if (
            rowCount(MANIFEST_TABLE) != expected.effectManifests.size.toLong() ||
            rowCount(EFFECT_TABLE) != expected.effects.size.toLong() ||
            readLifecycleOwnership() != expected.lifecycleOwnership ||
            rowCount(MANIFEST_TABLE, "command_logical_id = ?", arrayOf(commandLogicalID)) != 0L ||
            rowCount(EFFECT_TABLE, "command_logical_id = ?", arrayOf(commandLogicalID)) != 0L ||
            rowCount("host_commands", "logical_id = ?", arrayOf(commandLogicalID)) != 1L
        ) {
            fail("append admission predecessor rows differ from the published Authority")
        }

        insertManifests(listOf(manifest))
        insertEffects(effects)
        if (database.delete(OWNERSHIP_TABLE, "singleton = 1", null) != 1) {
            fail("append admission ownership singleton changed during replacement")
        }
        insertOwnership(next.lifecycleOwnership)

        if (
            rowCount(MANIFEST_TABLE) != next.effectManifests.size.toLong() ||
            rowCount(EFFECT_TABLE) != next.effects.size.toLong() ||
            readLifecycleOwnership() != next.lifecycleOwnership ||
            readManifest(manifest.command) != listOf(manifest) ||
            readEffects(manifest.command) != effects
        ) {
            fail("append admission rows differ from the normalized candidate")
        }
    }

    private fun readManifest(
        command: AndroidHostDurableSqlCommandIdentity,
    ): List<AndroidHostDurableSqlEffectManifestRow> = database.rawQuery(
        "SELECT command_logical_id, command_operation, command_payload_fingerprint, " +
            "command_created_unix_ms, command_expires_unix_ms, effect_count, last_ordinal " +
            "FROM host_command_effect_manifests WHERE command_logical_id = ? " +
            "ORDER BY command_logical_id ASC",
        arrayOf(command.logicalID),
    ).use { cursor ->
        buildList {
            while (cursor.moveToNext()) {
                add(
                    AndroidHostDurableSqlEffectManifestRow(
                        command = cursor.commandIdentity(command.canonicalPayload),
                        effectCount = cursor.requiredLong("effect_count"),
                        lastOrdinal = cursor.requiredLong("last_ordinal"),
                    ),
                )
            }
        }
    }

    private fun readEffects(
        command: AndroidHostDurableSqlCommandIdentity,
    ): List<AndroidHostDurableSqlEffectRow> = database.rawQuery(
        "SELECT * FROM host_command_effects WHERE command_logical_id = ? " +
            "ORDER BY command_ordinal ASC, effect_id ASC",
        arrayOf(command.logicalID),
    ).use { cursor ->
        buildList {
            while (cursor.moveToNext()) add(cursor.effectRow(command.canonicalPayload))
        }
    }

    private fun readLifecycleOwnership(): List<AndroidHostDurableSqlLifecycleOwnershipRow> =
        database.rawQuery(
            """
            SELECT singleton, execution_owner_logical_id, reserved_stop_logical_id,
                   blocking_owner_logical_id, blocking_effect_id, cleanup_token,
                   cleanup_generation, cleanup_revision, cleanup_updated_unix_ms, wait_reason
              FROM host_lifecycle_ownership
             ORDER BY singleton ASC
            """.trimIndent(),
            null,
        ).use { cursor ->
            buildList {
                while (cursor.moveToNext()) add(cursor.ownershipRow())
            }
        }

    private fun rowCount(
        table: String,
        selection: String? = null,
        selectionArgs: Array<String>? = null,
    ): Long {
        if (!SQL_IDENTIFIER.matches(table)) fail("Host durable SQLite count table is invalid")
        return database.query(
            table,
            arrayOf("count(*)"),
            selection,
            selectionArgs,
            null,
            null,
            null,
        ).use { cursor ->
            if (!cursor.moveToFirst()) fail("Host durable SQLite count returned no row")
            val value = cursor.getLong(0)
            if (cursor.moveToNext()) fail("Host durable SQLite count returned duplicate rows")
            value
        }
    }

    private fun loadReferencedCommands(
        rows: AndroidHostDurableNormalizedSqlRows,
    ): Map<String, AndroidHostCommandRecord> {
        val referenced = rows.effectManifests
            .mapTo(linkedSetOf()) { it.command.logicalID }
        val commands = database.rawQuery(
            "SELECT * FROM host_commands ORDER BY logical_id ASC",
            null,
        ).use { cursor ->
            buildMap<String, AndroidHostCommandRecord> {
                while (cursor.moveToNext()) {
                    val command = cursor.commandRecord()
                    if (put(command.ref.logicalID, command) != null) {
                        fail("command logical ID is not unique")
                    }
                }
            }
        }
        if (commands.keys != referenced) {
            fail("normalized Host rows and stored commands disagree")
        }
        return commands
    }

    /**
     * Inserts capacity-bounded Host rows with fixed prepared statements and direct bindings.
     *
     * ContentValues uses a string-keyed ArrayMap. Building that map for every wide effect row made
     * maximum-history recovery spend minutes outside SQLite. These binders keep the same single
     * FULL transaction and every schema constraint while removing per-row maps and column sorting.
     */
    private fun insertManifests(rows: List<AndroidHostDurableSqlEffectManifestRow>) =
        insertAllOrThrow(MANIFEST_TABLE, MANIFEST_INSERT_COLUMNS, rows) { row ->
            var index = 1
            bindValue(index++, row.command.logicalID)
            bindValue(index++, row.command.operation)
            bindValue(index++, row.command.payloadFingerprint)
            bindValue(index++, row.command.createdUnixMs)
            bindValue(index++, row.command.expiresUnixMs)
            bindValue(index++, row.effectCount)
            bindValue(index++, row.lastOrdinal)
            requireCompleteBinding(MANIFEST_TABLE, index, MANIFEST_INSERT_COLUMNS.size)
        }

    private fun insertEffects(rows: List<AndroidHostDurableSqlEffectRow>) {
        val includeNativeFence = hasNativeRuntimeFenceFingerprintColumn
        val columns = if (includeNativeFence) {
            EFFECT_INSERT_COLUMNS_WITH_NATIVE_FENCE
        } else {
            EFFECT_INSERT_COLUMNS
        }
        insertAllOrThrow(EFFECT_TABLE, columns, rows) { row ->
            var index = 1
            bindValue(index++, row.effectID)
            bindValue(index++, row.command.logicalID)
            bindValue(index++, row.ordinal)
            bindValue(index++, row.command.operation)
            bindValue(index++, row.command.payloadFingerprint)
            bindValue(index++, row.command.createdUnixMs)
            bindValue(index++, row.command.expiresUnixMs)
            bindValue(index++, row.kind)
            bindValue(index++, row.state)
            bindValue(index++, row.attempt)
            bindValue(index++, row.leaseOwner)
            bindValue(index++, row.leaseUntilUnixMs)
            index = bindCursor(index, row.targetCursor)
            index = bindCursor(index, row.desiredCursor)
            index = bindCursor(index, row.cleanupCursor)
            index = bindDescriptor(index, row.desiredDescriptor)
            index = bindDescriptor(index, row.appliedDescriptor)
            val terminal = row.state in TERMINAL_EFFECT_STATES
            bindValue(
                index++,
                row.desiredDescriptor.contentSHA256.takeIf {
                    row.desiredDescriptor.present && !terminal
                },
            )
            bindValue(
                index++,
                row.appliedDescriptor.contentSHA256.takeIf {
                    row.appliedDescriptor.present && !terminal
                },
            )
            bindValue(index++, row.createdUnixMs)
            bindValue(index++, row.updatedUnixMs)
            bindValue(index++, row.terminalUnixMs)
            bindValue(index++, row.detail.takeIf { row.detailPresent })
            index = bindProof(index, row.lastProof, includeNativeFence)
            requireCompleteBinding(EFFECT_TABLE, index, columns.size)
        }
    }

    private fun insertOwnership(rows: List<AndroidHostDurableSqlLifecycleOwnershipRow>) =
        insertAllOrThrow(OWNERSHIP_TABLE, OWNERSHIP_INSERT_COLUMNS, rows) { row ->
            var index = 1
            bindValue(index++, row.singletonID)
            bindValue(index++, row.executionOwnerLogicalID)
            bindValue(index++, row.reservedStopLogicalID)
            bindValue(index++, row.blockingOwnerLogicalID)
            bindValue(index++, row.blockingEffectID)
            index = bindCursor(index, row.cleanupCursor)
            bindValue(index++, row.waitReason)
            requireCompleteBinding(OWNERSHIP_TABLE, index, OWNERSHIP_INSERT_COLUMNS.size)
        }

    private inline fun <Row> insertAllOrThrow(
        table: String,
        columns: List<String>,
        rows: List<Row>,
        crossinline bind: SQLiteStatement.(Row) -> Unit,
    ) {
        if (rows.isEmpty()) return
        if (
            !SQL_IDENTIFIER.matches(table) ||
            columns.isEmpty() ||
            columns.distinct().size != columns.size ||
            columns.any { !SQL_IDENTIFIER.matches(it) }
        ) {
            fail("Host durable SQLite insert shape is invalid")
        }
        val placeholders = List(columns.size) { "?" }.joinToString(", ")
        val sql = "INSERT INTO $table (${columns.joinToString(", ")}) VALUES ($placeholders)"
        database.compileStatement(sql).use { statement ->
            rows.forEach { row ->
                statement.clearBindings()
                statement.bind(row)
                if (statement.executeInsert() == -1L) {
                    fail("insert into $table returned no row")
                }
            }
        }
    }

    private fun SQLiteStatement.bindCursor(
        firstIndex: Int,
        cursor: AndroidHostDurableSqlCursorColumns,
    ): Int {
        var index = firstIndex
        bindValue(index++, cursor.token.takeIf { cursor.present })
        bindValue(index++, cursor.generation.takeIf { cursor.present })
        bindValue(index++, cursor.revision.takeIf { cursor.present })
        bindValue(index++, cursor.updatedUnixMs.takeIf { cursor.present })
        return index
    }

    private fun SQLiteStatement.bindDescriptor(
        firstIndex: Int,
        descriptor: AndroidHostDurableSqlDescriptorColumns,
    ): Int {
        var index = firstIndex
        bindValue(index++, descriptor.contentSHA256.takeIf { descriptor.present })
        bindValue(index++, descriptor.contentSizeBytes.takeIf { descriptor.present })
        bindValue(index++, descriptor.sourceStateLineage.takeIf { descriptor.present })
        bindValue(index++, descriptor.sourceStateGeneration.takeIf { descriptor.present })
        bindValue(index++, descriptor.smartRouting?.takeIf { descriptor.present })
        return index
    }

    private fun SQLiteStatement.bindProof(
        firstIndex: Int,
        proof: AndroidHostDurableSqlProofColumns,
        includeNativeFence: Boolean,
    ): Int {
        var index = firstIndex
        bindValue(index++, proof.proofID.takeIf { proof.present })
        bindValue(index++, proof.outcome.takeIf { proof.present })
        bindValue(index++, proof.observedUnixMs.takeIf { proof.present })
        bindValue(index++, proof.claimFingerprint.takeIf { proof.present })
        bindValue(index++, proof.externalWitnessID.takeIf { proof.present })
        if (includeNativeFence) {
            bindValue(index++, proof.nativeRuntimeFenceFingerprint.takeIf { proof.present })
        }
        bindValue(index++, proof.nativeOwnerObservation.takeIf { proof.present })
        bindValue(
            index++,
            proof.permissionGranted?.takeIf { proof.present && proof.permissionResultPresent },
        )
        index = bindDescriptor(index, proof.desiredDescriptor)
        index = bindCursor(index, proof.cleanupCursor)
        bindValue(index++, proof.detail.takeIf { proof.present && proof.detailPresent })
        return index
    }

    private fun requireCompleteBinding(table: String, nextIndex: Int, columnCount: Int) {
        if (nextIndex != columnCount + 1) {
            fail("Host durable SQLite $table binder does not match its insert columns")
        }
    }

    private fun SQLiteStatement.bindValue(index: Int, value: Any?) {
        when (value) {
            null -> bindNull(index)
            is ByteArray -> bindBlob(index, value)
            is Float -> bindDouble(index, value.toDouble())
            is Double -> bindDouble(index, value)
            is Number -> bindLong(index, value.toLong())
            is Boolean -> bindLong(index, if (value) 1L else 0L)
            is String -> bindString(index, value)
            else -> fail("Host durable SQLite binding type is unsupported")
        }
    }

    private fun Cursor.effectRow(canonicalPayload: String): AndroidHostDurableSqlEffectRow {
        val state = requiredString("state")
        val desiredDescriptor = descriptor("desired_artifact")
        val appliedDescriptor = descriptor("applied_artifact")
        requireContentPin("desired_artifact", desiredDescriptor, state)
        requireContentPin("applied_artifact", appliedDescriptor, state)
        return AndroidHostDurableSqlEffectRow(
            command = commandIdentity(canonicalPayload),
            ordinal = requiredLong("command_ordinal"),
            effectID = requiredString("effect_id"),
            kind = requiredString("kind"),
            state = state,
            attempt = requiredLong("attempt"),
            leaseOwner = nullableString("lease_owner"),
            leaseUntilUnixMs = nullableLong("lease_until_unix_ms"),
            targetCursor = cursorColumns("target"),
            desiredCursor = cursorColumns("desired"),
            desiredDescriptor = desiredDescriptor,
            appliedDescriptor = appliedDescriptor,
            cleanupCursor = cursorColumns("cleanup"),
            createdUnixMs = requiredLong("created_unix_ms"),
            updatedUnixMs = requiredLong("updated_unix_ms"),
            terminalUnixMs = nullableLong("terminal_unix_ms"),
            detailPresent = !isNull(column("detail")),
            detail = nullableString("detail"),
            lastProof = proofColumns(),
        )
    }

    private fun Cursor.proofColumns(): AndroidHostDurableSqlProofColumns =
        AndroidHostDurableSqlProofColumns(
            present = !isNull(column("last_proof_id")),
            proofID = nullableString("last_proof_id"),
            outcome = nullableString("last_proof_outcome"),
            observedUnixMs = nullableLong("last_proof_observed_unix_ms"),
            claimFingerprint = nullableString("last_proof_claim_fingerprint"),
            externalWitnessID = nullableString("last_proof_external_witness"),
            nativeRuntimeFenceFingerprint = if (hasNativeRuntimeFenceFingerprintColumn) {
                nullableString("last_proof_native_runtime_fence_fingerprint")
            } else {
                null
            },
            nativeOwnerObservation = nullableString("last_proof_native_owner_observation"),
            permissionResultPresent = !isNull(column("last_proof_permission_result")),
            permissionGranted = nullableBoolean("last_proof_permission_result"),
            desiredDescriptor = descriptor("last_proof_desired_artifact"),
            cleanupCursor = cursorColumns("last_proof_cleanup"),
            detailPresent = !isNull(column("last_proof_detail")),
            detail = nullableString("last_proof_detail"),
        )

    private fun Cursor.ownershipRow() = AndroidHostDurableSqlLifecycleOwnershipRow(
        singletonID = requiredLong("singleton").toInt(),
        executionOwnerLogicalID = nullableString("execution_owner_logical_id"),
        reservedStopLogicalID = nullableString("reserved_stop_logical_id"),
        blockingOwnerLogicalID = nullableString("blocking_owner_logical_id"),
        blockingEffectID = nullableString("blocking_effect_id"),
        cleanupCursor = cursorColumns("cleanup"),
        waitReason = nullableString("wait_reason"),
    )

    private fun Cursor.commandIdentity(canonicalPayload: String) =
        AndroidHostDurableSqlCommandIdentity(
            logicalID = requiredString("command_logical_id"),
            operation = requiredString("command_operation"),
            payloadFingerprint = requiredString("command_payload_fingerprint"),
            canonicalPayload = canonicalPayload,
            createdUnixMs = requiredLong("command_created_unix_ms"),
            expiresUnixMs = requiredLong("command_expires_unix_ms"),
        )

    private fun Cursor.commandRecord(): AndroidHostCommandRecord {
        val operation = AndroidHostCommandOperation.parse(requiredString("operation"))
        val ref = AndroidHostCommandRef(
            logicalID = requiredString("logical_id"),
            operation = operation,
            payloadFingerprint = requiredString("payload_fingerprint"),
            createdUnixMs = requiredLong("created_unix_ms"),
            expiresUnixMs = requiredLong("expires_unix_ms"),
        )
        val errorCode = nullableString("error_code")
        val error = if (errorCode == null) {
            if (
                nullableString("error_message") != null ||
                nullableBoolean("error_retryable") != null
            ) {
                fail("command error columns are partial")
            }
            null
        } else {
            AndroidHostCommandError(
                code = AndroidHostCommandErrorCode.parse(errorCode),
                message = nullableString("error_message")
                    ?: fail("command error message is missing"),
                retryable = nullableBoolean("error_retryable")
                    ?: fail("command error retryable flag is missing"),
            )
        }
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = requiredString("canonical_payload"),
            phase = AndroidHostCommandPhase.parse(requiredString("phase")),
            state = AndroidHostCommandState.parse(requiredString("state")),
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = requiredLong("updated_unix_ms"),
            terminalUnixMs = nullableLong("terminal_unix_ms"),
            targetSession = cursorColumns("target").toCursor("command target"),
            resultJSON = nullableString("result_json"),
            error = error,
        )
    }

    private fun Cursor.descriptor(prefix: String) = AndroidHostDurableSqlDescriptorColumns(
        present = !isNull(column("${prefix}_sha256")),
        contentSHA256 = nullableString("${prefix}_sha256"),
        contentSizeBytes = nullableLong("${prefix}_size_bytes"),
        sourceStateLineage = nullableString("${prefix}_source_lineage"),
        sourceStateGeneration = nullableLong("${prefix}_source_generation"),
        smartRouting = nullableBoolean("${prefix}_smart_routing"),
    )

    private fun Cursor.cursorColumns(prefix: String) = AndroidHostDurableSqlCursorColumns(
        present = !isNull(column("${prefix}_token")),
        token = nullableString("${prefix}_token"),
        generation = nullableLong("${prefix}_generation"),
        revision = nullableLong("${prefix}_revision"),
        updatedUnixMs = nullableLong("${prefix}_updated_unix_ms"),
    )

    private fun Cursor.requireContentPin(
        prefix: String,
        descriptor: AndroidHostDurableSqlDescriptorColumns,
        state: String,
    ) {
        val actual = nullableString("${prefix}_content_sha256")
        val expected = descriptor.contentSHA256.takeIf {
            state !in TERMINAL_EFFECT_STATES && descriptor.present
        }
        if (actual != expected) fail("$prefix content FK pin does not match effect liveness")
    }

    private fun AndroidHostDurableSqlCursorColumns.toCursor(field: String): AndroidTunnelSessionCursor? {
        if (!present) {
            if (token != null || generation != null || revision != null || updatedUnixMs != null) {
                fail("absent $field contains columns")
            }
            return null
        }
        return AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef(
                token ?: fail("$field token is missing"),
                generation ?: fail("$field generation is missing"),
            ),
            revision ?: fail("$field revision is missing"),
            updatedUnixMs ?: fail("$field update time is missing"),
        )
    }

    private fun Cursor.requiredString(name: String): String =
        nullableString(name) ?: fail("$name is NULL")

    private fun Cursor.requiredLong(name: String): Long =
        nullableLong(name) ?: fail("$name is NULL")

    private fun Cursor.nullableString(name: String): String? = column(name).let { index ->
        if (isNull(index)) {
            null
        } else {
            requireType(name, index, Cursor.FIELD_TYPE_STRING, "TEXT")
            getString(index)
        }
    }

    private fun Cursor.nullableLong(name: String): Long? = column(name).let { index ->
        if (isNull(index)) {
            null
        } else {
            requireType(name, index, Cursor.FIELD_TYPE_INTEGER, "INTEGER")
            getLong(index)
        }
    }

    private fun Cursor.nullableBoolean(name: String): Boolean? = nullableLong(name)?.let { value ->
        when (value) {
            0L -> false
            1L -> true
            else -> fail("$name is not a SQLite boolean: $value")
        }
    }

    private fun Cursor.requireType(
        name: String,
        index: Int,
        expected: Int,
        expectedName: String,
    ) {
        if (getType(index) != expected) {
            fail("$name is not stored as SQLite $expectedName")
        }
    }

    private fun Cursor.column(name: String): Int = getColumnIndexOrThrow(name)

    private fun requireTransaction() {
        if (!database.inTransaction()) fail("Host durable SQL mutation requires caller transaction")
    }

    /** Used only by the exact v1 migration fixture before SQLiteOpenHelper upgrades the file. */
    private val hasNativeRuntimeFenceFingerprintColumn: Boolean by lazy {
        database.rawQuery("PRAGMA table_info(host_command_effects)", null).use { cursor ->
            val name = cursor.getColumnIndexOrThrow("name")
            var found = false
            while (cursor.moveToNext()) {
                if (cursor.getString(name) == "last_proof_native_runtime_fence_fingerprint") {
                    found = true
                }
            }
            found
        }
    }

    private inline fun <Value> guarded(operation: String, block: () -> Value): Value = try {
        block()
    } catch (error: AndroidHostDurableSqliteDataAccessException) {
        throw error
    } catch (error: RuntimeException) {
        throw AndroidHostDurableSqliteDataAccessException(
            "Host durable SQLite $operation failed closed",
            error,
        )
    }

    private fun fail(message: String): Nothing =
        throw AndroidHostDurableSqliteDataAccessException(message)

    private companion object {
        const val MANIFEST_TABLE = "host_command_effect_manifests"
        const val EFFECT_TABLE = "host_command_effects"
        const val OWNERSHIP_TABLE = "host_lifecycle_ownership"
        val SQL_IDENTIFIER = Regex("[a-z][a-z0-9_]*")
        val TERMINAL_EFFECT_STATES = setOf("succeeded", "failed_terminal", "cancelled")
        val MANIFEST_INSERT_COLUMNS = listOf(
            "command_logical_id",
            "command_operation",
            "command_payload_fingerprint",
            "command_created_unix_ms",
            "command_expires_unix_ms",
            "effect_count",
            "last_ordinal",
        )
        val EFFECT_INSERT_COLUMNS = listOf(
            "effect_id",
            "command_logical_id",
            "command_ordinal",
            "command_operation",
            "command_payload_fingerprint",
            "command_created_unix_ms",
            "command_expires_unix_ms",
            "kind",
            "state",
            "attempt",
            "lease_owner",
            "lease_until_unix_ms",
            "target_token",
            "target_generation",
            "target_revision",
            "target_updated_unix_ms",
            "desired_token",
            "desired_generation",
            "desired_revision",
            "desired_updated_unix_ms",
            "cleanup_token",
            "cleanup_generation",
            "cleanup_revision",
            "cleanup_updated_unix_ms",
            "desired_artifact_sha256",
            "desired_artifact_size_bytes",
            "desired_artifact_source_lineage",
            "desired_artifact_source_generation",
            "desired_artifact_smart_routing",
            "applied_artifact_sha256",
            "applied_artifact_size_bytes",
            "applied_artifact_source_lineage",
            "applied_artifact_source_generation",
            "applied_artifact_smart_routing",
            "desired_artifact_content_sha256",
            "applied_artifact_content_sha256",
            "created_unix_ms",
            "updated_unix_ms",
            "terminal_unix_ms",
            "detail",
            "last_proof_id",
            "last_proof_outcome",
            "last_proof_observed_unix_ms",
            "last_proof_claim_fingerprint",
            "last_proof_external_witness",
            "last_proof_native_owner_observation",
            "last_proof_permission_result",
            "last_proof_desired_artifact_sha256",
            "last_proof_desired_artifact_size_bytes",
            "last_proof_desired_artifact_source_lineage",
            "last_proof_desired_artifact_source_generation",
            "last_proof_desired_artifact_smart_routing",
            "last_proof_cleanup_token",
            "last_proof_cleanup_generation",
            "last_proof_cleanup_revision",
            "last_proof_cleanup_updated_unix_ms",
            "last_proof_detail",
        )
        val EFFECT_INSERT_COLUMNS_WITH_NATIVE_FENCE = EFFECT_INSERT_COLUMNS.toMutableList().apply {
            add(
                indexOf("last_proof_external_witness") + 1,
                "last_proof_native_runtime_fence_fingerprint",
            )
        }.toList()
        val OWNERSHIP_INSERT_COLUMNS = listOf(
            "singleton",
            "execution_owner_logical_id",
            "reserved_stop_logical_id",
            "blocking_owner_logical_id",
            "blocking_effect_id",
            "cleanup_token",
            "cleanup_generation",
            "cleanup_revision",
            "cleanup_updated_unix_ms",
            "wait_reason",
        )
    }
}

internal class AndroidHostDurableSqliteDataAccessException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

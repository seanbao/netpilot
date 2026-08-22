package app.netpilot.android

import android.content.ContentValues
import android.database.sqlite.SQLiteConstraintException
import android.database.sqlite.SQLiteDatabase
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class AndroidHostDurableSqliteDataAccessTest {
    private lateinit var database: SQLiteDatabase
    private lateinit var access: AndroidHostDurableSqliteDataAccess

    @Before
    fun createRealSchema() {
        database = SQLiteDatabase.create(null)
        database.execSQL("PRAGMA foreign_keys = ON")
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val schema = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        AndroidPlatformStateSqliteSchema.create(database, schema)
        database.insertOrThrow("platform_meta", null, ContentValues().apply {
            put("singleton", 1)
            put("schema_version", 1)
            put("host_lineage", "h1:${"1".repeat(32)}")
            put("host_generation", 1)
            put("dedupe_floor_unix_ms", 0)
        })
        access = AndroidHostDurableSqliteDataAccess(database)
        assertEquals(1L, scalarLong("PRAGMA foreign_keys"))
    }

    @After
    fun closeDatabase() {
        database.close()
    }

    @Test
    fun changedBundleReplacementKeepsUnrelatedHistoryPhysicallyUntouched() {
        val projection = projection()
        seedCommandsAndArtifacts(projection)
        val before = AndroidHostDurableSqlRowsCodec.encode(projection)
        val next = before.copy(effects = before.effects.map {
            if (it.effectID == EFFECT_RELOAD) it.copy(updatedUnixMs = it.updatedUnixMs + 1) else it
        })
        AndroidHostDurableSqlRowsCodec.decode(projection.commands, next)
        transaction {
            access.insert(before)
            access.sealMutationWitness()
        }
        for (table in listOf("host_command_effects", "host_command_effect_manifests")) {
            for (operation in listOf("DELETE", "UPDATE", "INSERT")) {
                val row = if (operation == "INSERT") "NEW" else "OLD"
                database.execSQL(
                    "CREATE TRIGGER test_keep_${table}_$operation BEFORE $operation ON $table " +
                        "WHEN $row.command_logical_id <> '$APPLY_ID' " +
                        "BEGIN SELECT RAISE(ABORT, 'unrelated history rewritten'); END",
                )
            }
        }

        transaction {
            access.requireSealedMutationWitness()
            val changed = access.clearChangedDependents(before, next)
            assertEquals(setOf(APPLY_ID), changed)
            access.insertChangedDependents(next, changed)
            access.sealMutationWitness()
        }

        assertEquals(next, access.read(projection.commands))
        assertEquals(0L, scalarLong("SELECT count(*) FROM pragma_foreign_key_check"))
    }

    @Test
    fun failedChangedBundleInsertRollsBackHistoryOwnershipAndMutationWitness() {
        val projection = projection()
        seedCommandsAndArtifacts(projection)
        val before = AndroidHostDurableSqlRowsCodec.encode(projection)
        val next = before.copy(effects = before.effects.map {
            if (it.effectID == EFFECT_RELOAD) it.copy(updatedUnixMs = it.updatedUnixMs + 1) else it
        })
        transaction {
            access.insert(before)
            access.sealMutationWitness()
        }
        val revision = scalarLong("SELECT mutation_revision FROM host_history_cardinality")
        database.execSQL(
            "CREATE TRIGGER test_fail_changed_insert BEFORE INSERT ON host_command_effects " +
                "BEGIN SELECT RAISE(ABORT, 'injected changed bundle failure'); END",
        )

        assertThrows(AndroidHostDurableSqliteDataAccessException::class.java) {
            transaction {
                val changed = access.clearChangedDependents(before, next)
                access.insertChangedDependents(next, changed)
                access.sealMutationWitness()
            }
        }

        assertEquals(before, access.read(projection.commands))
        assertEquals(revision, scalarLong("SELECT mutation_revision FROM host_history_cardinality"))
        transaction { access.requireSealedMutationWitness() }
        assertEquals(0L, scalarLong("SELECT count(*) FROM pragma_foreign_key_check"))
    }

    @Test
    fun realDdlRoundTripPreservesEmptyHistoryProofPresenceAndCompleteDescriptors() {
        val projection = projection()
        seedCommandsAndArtifacts(projection)
        val rows = AndroidHostDurableSqlRowsCodec.encode(projection)

        transaction { access.insert(rows) }

        assertEquals(rows, access.read(projection.commands))
        assertEquals(
            projection,
            AndroidHostDurableSqlRowsCodec.decode(projection.commands, access.read(projection.commands)),
        )
        assertEquals(0L, queryLong(
            "SELECT effect_count FROM host_command_effect_manifests WHERE command_logical_id = ?",
            arrayOf(UPDATE_ID),
        ))

        database.rawQuery(
            """
            SELECT desired_artifact_sha256, desired_artifact_size_bytes,
                   desired_artifact_smart_routing, desired_artifact_content_sha256,
                   applied_artifact_sha256, applied_artifact_size_bytes,
                   applied_artifact_smart_routing, applied_artifact_content_sha256,
                   last_proof_detail
              FROM host_command_effects WHERE effect_id = ?
            """.trimIndent(),
            arrayOf(EFFECT_RELOAD),
        ).use { cursor ->
            assertTrue(cursor.moveToFirst())
            assertEquals(ARTIFACT_B.sha256, cursor.getString(0))
            assertEquals(ARTIFACT_B.sizeBytes, cursor.getLong(1))
            assertEquals(1, cursor.getInt(2))
            assertEquals(ARTIFACT_B.sha256, cursor.getString(3))
            assertEquals(ARTIFACT_A.sha256, cursor.getString(4))
            assertEquals(ARTIFACT_A.sizeBytes, cursor.getLong(5))
            assertEquals(0, cursor.getInt(6))
            assertEquals(ARTIFACT_A.sha256, cursor.getString(7))
            assertEquals("native owner inspection remained uncertain", cursor.getString(8))
        }

        database.rawQuery(
            """
            SELECT desired_artifact_size_bytes, desired_artifact_content_sha256,
                   applied_artifact_size_bytes, applied_artifact_content_sha256,
                   last_proof_desired_artifact_size_bytes,
                   last_proof_desired_artifact_smart_routing
              FROM host_command_effects WHERE effect_id = ?
            """.trimIndent(),
            arrayOf(EFFECT_PREPARE),
        ).use { cursor ->
            assertTrue(cursor.moveToFirst())
            assertEquals(ARTIFACT_B.sizeBytes, cursor.getLong(0))
            assertTrue(cursor.isNull(1))
            assertEquals(ARTIFACT_A.sizeBytes, cursor.getLong(2))
            assertTrue(cursor.isNull(3))
            assertEquals(ARTIFACT_B.sizeBytes, cursor.getLong(4))
            assertEquals(1, cursor.getInt(5))
        }

        database.rawQuery(
            """
            SELECT last_proof_permission_result, desired_artifact_content_sha256
              FROM host_command_effects WHERE effect_id = ?
            """.trimIndent(),
            arrayOf(EFFECT_PERMISSION),
        ).use { cursor ->
            assertTrue(cursor.moveToFirst())
            assertFalse(cursor.isNull(0))
            assertEquals(0, cursor.getInt(0))
            assertTrue(cursor.isNull(1))
        }

        database.rawQuery(
            """
            SELECT execution_owner_logical_id, reserved_stop_logical_id,
                   blocking_owner_logical_id, blocking_effect_id, cleanup_token, wait_reason
              FROM host_lifecycle_ownership WHERE singleton = 1
            """.trimIndent(),
            null,
        ).use { cursor ->
            assertTrue(cursor.moveToFirst())
            assertEquals(APPLY_ID, cursor.getString(0))
            assertEquals(STOP_WAITER_ID, cursor.getString(1))
            assertEquals(APPLY_ID, cursor.getString(2))
            assertEquals(EFFECT_RELOAD, cursor.getString(3))
            assertEquals(DESIRED.ref.token, cursor.getString(4))
            assertEquals("unknown_native_outcome", cursor.getString(5))
        }
    }

    @Test
    fun preparedBatchStillRunsEveryTriggerAndRollsBackTheWholeProjection() {
        val projection = projection()
        seedCommandsAndArtifacts(projection)
        val rows = AndroidHostDurableSqlRowsCodec.encode(projection)
        database.execSQL(
            "CREATE TRIGGER reject_second_prepared_effect " +
                "BEFORE INSERT ON host_command_effects " +
                "WHEN NEW.effect_id = '$EFFECT_RELOAD' " +
                "BEGIN SELECT RAISE(ABORT, 'prepared effect rejected'); END",
        )

        assertThrows(AndroidHostDurableSqliteDataAccessException::class.java) {
            transaction { access.insert(rows) }
        }

        assertEquals(0L, scalarLong("SELECT count(*) FROM host_command_effect_manifests"))
        assertEquals(0L, scalarLong("SELECT count(*) FROM host_command_effects"))
        assertEquals(0L, scalarLong("SELECT count(*) FROM host_lifecycle_ownership"))
        assertEquals(projection.commands.size.toLong(), scalarLong("SELECT count(*) FROM host_commands"))
    }

    @Test
    fun realDdlAcceptsAndRoundTripsInternalCoreRuntimeReloadOperation() {
        val command = runningCommand(
            AndroidHostCommandOperation.ReconcileCoreRuntimeMutation,
            TARGET,
            "7",
        )
        val effect = AndroidHostCommandEffectPolicy.ready(
            effectID = "e1:${"7".repeat(32)}",
            commandRef = command.ref,
            kind = AndroidHostCommandEffectKind.ReloadNativeTunnel,
            targetSession = TARGET,
            desiredSession = DESIRED,
            desiredArtifact = ARTIFACT_B,
            appliedArtifact = ARTIFACT_A,
            nowUnixMs = NOW,
        )
        val projection = AndroidHostDurableSqlProjection(
            commands = mapOf(command.ref.logicalID to command),
            effectHistories = mapOf(command.ref.logicalID to listOf(effect)),
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(
                executionOwner = AndroidHostLifecycleOwner(command, listOf(effect)),
                reservedStop = null,
            ),
        )
        seedCommandsAndArtifacts(projection)
        val rows = AndroidHostDurableSqlRowsCodec.encode(projection)

        transaction { access.insert(rows) }

        assertEquals(
            AndroidHostCommandOperation.ReconcileCoreRuntimeMutation.protoSymbol,
            database.rawQuery(
                "SELECT operation FROM host_commands WHERE logical_id = ?",
                arrayOf(command.ref.logicalID),
            ).use { cursor ->
                assertTrue(cursor.moveToFirst())
                cursor.getString(0)
            },
        )
        assertEquals(
            projection,
            AndroidHostDurableSqlRowsCodec.decode(
                projection.commands,
                access.read(projection.commands),
            ),
        )
    }

    @Test
    fun clearDependentsUsesOwnershipEffectsManifestOrderAndSatisfiesRestrictFks() {
        val projection = projection()
        seedCommandsAndArtifacts(projection)
        transaction { access.insert(AndroidHostDurableSqlRowsCodec.encode(projection)) }

        database.execSQL("CREATE TABLE delete_log(sequence INTEGER PRIMARY KEY AUTOINCREMENT, kind TEXT)")
        database.execSQL(
            "CREATE TRIGGER log_ownership_delete AFTER DELETE ON host_lifecycle_ownership " +
                "BEGIN INSERT INTO delete_log(kind) VALUES ('ownership'); END",
        )
        database.execSQL(
            "CREATE TRIGGER log_effect_delete AFTER DELETE ON host_command_effects " +
                "BEGIN INSERT INTO delete_log(kind) VALUES ('effect'); END",
        )
        database.execSQL(
            "CREATE TRIGGER log_manifest_delete AFTER DELETE ON host_command_effect_manifests " +
                "BEGIN INSERT INTO delete_log(kind) VALUES ('manifest'); END",
        )

        database.beginTransaction()
        try {
            assertThrows(SQLiteConstraintException::class.java) {
                database.delete("host_command_effects", null, null)
            }
        } finally {
            database.endTransaction()
        }

        transaction { access.clearDependents() }
        assertEquals(0L, scalarLong("SELECT count(*) FROM host_lifecycle_ownership"))
        assertEquals(0L, scalarLong("SELECT count(*) FROM host_command_effects"))
        assertEquals(0L, scalarLong("SELECT count(*) FROM host_command_effect_manifests"))
        assertEquals(projection.commands.size.toLong(), scalarLong("SELECT count(*) FROM host_commands"))
        assertEquals(2L, scalarLong("SELECT count(*) FROM tunnel_artifacts"))

        val deletionOrder = database.rawQuery(
            "SELECT kind FROM delete_log ORDER BY sequence ASC",
            null,
        ).use { cursor ->
            buildList {
                while (cursor.moveToNext()) add(cursor.getString(0))
            }.distinct()
        }
        assertEquals(listOf("ownership", "effect", "manifest"), deletionOrder)
    }

    @Test
    fun mutationsRequireCallerTransactionAndReadFailsWhenOwnershipSingletonIsMissing() {
        val projection = projection()
        seedCommandsAndArtifacts(projection)
        val rows = AndroidHostDurableSqlRowsCodec.encode(projection)

        assertThrows(AndroidHostDurableSqliteDataAccessException::class.java) {
            access.insert(rows)
        }
        transaction { access.insert(rows) }
        transaction { database.delete("host_lifecycle_ownership", null, null) }
        assertThrows(AndroidHostDurableSqliteDataAccessException::class.java) {
            access.read(projection.commands)
        }
        assertThrows(AndroidHostDurableSqliteDataAccessException::class.java) {
            access.clearDependents()
        }
    }

    @Test
    fun realDdlPersistsExactTerminalOwnerObservationAndRejectsDifferentKnownOwner() {
        val projection = terminalStartFailureProjection()
        seedCommandsAndArtifacts(projection)
        val rows = AndroidHostDurableSqlRowsCodec.encode(projection)

        transaction { access.insert(rows) }

        assertEquals(
            AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied.wireValue,
            database.rawQuery(
                "SELECT last_proof_native_owner_observation FROM host_command_effects " +
                    "WHERE effect_id = ?",
                arrayOf(EFFECT_START_FAILED),
            ).use { cursor ->
                assertTrue(cursor.moveToFirst())
                cursor.getString(0)
            },
        )
        assertEquals(
            projection,
            AndroidHostDurableSqlRowsCodec.decode(projection.commands, access.read(projection.commands)),
        )

        assertThrows(SQLiteConstraintException::class.java) {
            database.execSQL(
                "UPDATE host_command_effects " +
                    "SET last_proof_native_owner_observation = 'cleanup_owner_retained' " +
                    "WHERE effect_id = ?",
                arrayOf(EFFECT_START_FAILED),
            )
        }
        assertThrows(SQLiteConstraintException::class.java) {
            database.execSQL(
                "UPDATE host_command_effects " +
                    "SET last_proof_native_owner_observation = NULL WHERE effect_id = ?",
                arrayOf(EFFECT_START_FAILED),
            )
        }
    }

    @Test
    fun realDdlRoundTripPreservesReleasedReadyNotAppliedProofWithoutTransientDetail() {
        val command = runningCommand(AndroidHostCommandOperation.StartTunnel, PENDING, "6")
        val ready = AndroidHostCommandEffectPolicy.ready(
            effectID = EFFECT_START_RELEASED,
            commandRef = command.ref,
            kind = AndroidHostCommandEffectKind.StartNativeTunnel,
            desiredSession = PENDING,
            desiredArtifact = ARTIFACT_B,
            nowUnixMs = NOW,
        )
        val claimed = AndroidHostCommandEffectPolicy.claim(
            ready,
            "worker-start-rejected",
            NOW + 100,
            NOW + 1,
        )
        val released = AndroidHostCommandEffectPolicy.releaseClaimNotApplied(
            claimed.effect,
            proof(
                claim = claimed.claim,
                outcome = AndroidHostCommandEffectProofOutcome.NotApplied,
                witness = "native:start-not-accepted",
                observedAt = NOW + 2,
            ),
            NOW + 3,
        ).effect
        val history = listOf(released)
        val projection = AndroidHostDurableSqlProjection(
            commands = mapOf(command.ref.logicalID to command),
            effectHistories = mapOf(command.ref.logicalID to history),
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(
                AndroidHostLifecycleOwner(command, history),
                null,
            ),
        )
        seedCommandsAndArtifacts(projection)

        transaction { access.insert(AndroidHostDurableSqlRowsCodec.encode(projection)) }

        database.rawQuery(
            """
            SELECT state, attempt, lease_owner, lease_until_unix_ms,
                   last_proof_outcome, last_proof_external_witness, last_proof_detail
              FROM host_command_effects WHERE effect_id = ?
            """.trimIndent(),
            arrayOf(EFFECT_START_RELEASED),
        ).use { cursor ->
            assertTrue(cursor.moveToFirst())
            assertEquals(AndroidHostCommandEffectState.Ready.wireValue, cursor.getString(0))
            assertEquals(1L, cursor.getLong(1))
            assertTrue(cursor.isNull(2))
            assertTrue(cursor.isNull(3))
            assertEquals(AndroidHostCommandEffectProofOutcome.NotApplied.wireValue, cursor.getString(4))
            assertEquals("native:start-not-accepted", cursor.getString(5))
            assertTrue(cursor.isNull(6))
        }
        assertEquals(
            projection,
            AndroidHostDurableSqlRowsCodec.decode(
                projection.commands,
                access.read(projection.commands),
            ),
        )
    }

    private fun projection(): AndroidHostDurableSqlProjection {
        val apply = runningCommand(AndroidHostCommandOperation.ApplyTunnelPreferences, TARGET, "1")
        val prepared = prepareEffect(apply.ref)
        val reload = unknownReloadEffect(apply.ref, listOf(prepared))
        val stopWaiter = reservedStopCommand(DESIRED, "2")
        val update = terminalCommand(
            AndroidHostCommandOperation.UpdateUiPreferences,
            target = null,
            nonce = "3",
            state = AndroidHostCommandState.Committed,
        )
        val deniedStart = terminalCommand(
            AndroidHostCommandOperation.StartTunnel,
            target = PENDING,
            nonce = "4",
            state = AndroidHostCommandState.RejectedTerminal,
            error = AndroidHostCommandError(
                AndroidHostCommandErrorCode.PermissionDenied,
                "VPN permission denied",
                retryable = false,
            ),
        )
        val permission = permissionEffect(deniedStart.ref)
        val commands = linkedMapOf(
            update.ref.logicalID to update,
            deniedStart.ref.logicalID to deniedStart,
            stopWaiter.ref.logicalID to stopWaiter,
            apply.ref.logicalID to apply,
        )
        val histories = linkedMapOf(
            update.ref.logicalID to emptyList(),
            deniedStart.ref.logicalID to listOf(permission),
            stopWaiter.ref.logicalID to emptyList(),
            apply.ref.logicalID to listOf(prepared, reload),
        )
        val owner = AndroidHostLifecycleOwner(apply, histories.getValue(apply.ref.logicalID))
        val waiter = AndroidHostLifecycleReservedStop(
            command = stopWaiter,
            blockingOwnerRef = apply.ref,
            blockingEffectID = reload.effectID,
            cleanupTargetAtReservation = DESIRED,
            reason = AndroidHostLifecycleWaitReason.UnknownNativeOutcome,
        )
        return AndroidHostDurableSqlProjection(
            commands,
            histories,
            AndroidHostLifecycleOwnershipSnapshot(owner, waiter),
        )
    }

    private fun terminalStartFailureProjection(): AndroidHostDurableSqlProjection {
        val command = terminalCommand(
            operation = AndroidHostCommandOperation.StartTunnel,
            target = PENDING,
            nonce = "5",
            state = AndroidHostCommandState.RejectedTerminal,
            error = AndroidHostCommandError(
                AndroidHostCommandErrorCode.Internal,
                "native start was not applied",
                retryable = false,
            ),
        )
        val ready = AndroidHostCommandEffectPolicy.ready(
            effectID = EFFECT_START_FAILED,
            commandRef = command.ref,
            kind = AndroidHostCommandEffectKind.StartNativeTunnel,
            desiredSession = PENDING,
            desiredArtifact = ARTIFACT_B,
            nowUnixMs = NOW,
        )
        val claimed = AndroidHostCommandEffectPolicy.claim(
            ready,
            "worker-start-failure",
            NOW + 100,
            NOW + 1,
        )
        val failed = AndroidHostCommandEffectPolicy.settle(
            claimed.effect,
            proof(
                claim = claimed.claim,
                outcome = AndroidHostCommandEffectProofOutcome.FailedTerminal,
                nativeOwnerObservation =
                AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied,
                witness = "native:start-not-applied",
                detail = "native start was not applied",
                observedAt = NOW + 2,
            ),
            NOW + 3,
        ).effect
        return AndroidHostDurableSqlProjection(
            commands = mapOf(command.ref.logicalID to command),
            effectHistories = mapOf(command.ref.logicalID to listOf(failed)),
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
        )
    }

    private fun seedCommandsAndArtifacts(projection: AndroidHostDurableSqlProjection) {
        listOf(ARTIFACT_A, ARTIFACT_B).forEach { artifact ->
            database.insertOrThrow("tunnel_artifacts", null, ContentValues().apply {
                put("sha256", artifact.sha256)
                put("size_bytes", artifact.sizeBytes)
                put("config", ByteArray(artifact.sizeBytes.toInt()) { artifact.sha256[0].code.toByte() })
            })
        }
        projection.commands.values.forEach { command ->
            database.insertOrThrow("host_commands", null, command.values())
        }
    }

    private fun AndroidHostCommandRecord.values() = ContentValues().apply {
        put("logical_id", ref.logicalID)
        put("operation", ref.operation.protoSymbol)
        put("payload_fingerprint", ref.payloadFingerprint)
        put("canonical_payload", canonicalPayload)
        put("phase", phase.wireValue)
        put("state", state.wireValue)
        put("created_unix_ms", createdUnixMs)
        put("updated_unix_ms", updatedUnixMs)
        put("expires_unix_ms", ref.expiresUnixMs)
        putNullable("terminal_unix_ms", terminalUnixMs)
        putCursor("target", targetSession)
        putNullable("result_json", resultJSON)
        putNullable("error_code", error?.code?.wireValue)
        putNullable("error_message", error?.message)
        putNullable("error_retryable", error?.retryable?.let { if (it) 1 else 0 })
    }

    private fun ContentValues.putCursor(prefix: String, cursor: AndroidTunnelSessionCursor?) {
        putNullable("${prefix}_token", cursor?.ref?.token)
        putNullable("${prefix}_generation", cursor?.ref?.generation)
        putNullable("${prefix}_revision", cursor?.revision)
        putNullable("${prefix}_updated_unix_ms", cursor?.updatedUnixMs)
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

    private fun prepareEffect(ref: AndroidHostCommandRef): AndroidHostCommandEffect {
        val ready = AndroidHostCommandEffectPolicy.ready(
            EFFECT_PREPARE,
            commandRef = ref,
            kind = AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
            targetSession = TARGET,
            appliedArtifact = ARTIFACT_A,
            nowUnixMs = NOW,
        )
        val claim = AndroidHostCommandEffectPolicy.claim(ready, "worker-core", NOW + 100, NOW + 1)
        return AndroidHostCommandEffectPolicy.settle(
            claim.effect,
            proof(
                claim.claim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
                desiredArtifact = ARTIFACT_B,
                witness = "core:artifact:b",
                observedAt = NOW + 2,
            ),
            NOW + 3,
        ).effect
    }

    private fun unknownReloadEffect(
        ref: AndroidHostCommandRef,
        history: List<AndroidHostCommandEffect>,
    ): AndroidHostCommandEffect {
        val ready = AndroidHostCommandEffectPolicy.planNext(
            history,
            EFFECT_RELOAD,
            ref,
            AndroidHostCommandEffectKind.ReloadNativeTunnel,
            targetSession = TARGET,
            desiredSession = DESIRED,
            desiredArtifact = ARTIFACT_B,
            appliedArtifact = ARTIFACT_A,
            nowUnixMs = NOW + 4,
        ).nextEffect
        val claim = AndroidHostCommandEffectPolicy.claim(ready, "worker-native", NOW + 200, NOW + 5)
        return AndroidHostCommandEffectPolicy.markUnknown(
            claim.effect,
            proof(
                claim.claim,
                AndroidHostCommandEffectProofOutcome.Unknown,
                witness = "native:inspection:uncertain",
                detail = "native owner inspection remained uncertain",
                observedAt = NOW + 6,
            ),
            NOW + 7,
        )
    }

    private fun permissionEffect(ref: AndroidHostCommandRef): AndroidHostCommandEffect {
        val ready = AndroidHostCommandEffectPolicy.ready(
            EFFECT_PERMISSION,
            commandRef = ref,
            kind = AndroidHostCommandEffectKind.RequestVpnPermission,
            desiredSession = PENDING,
            desiredArtifact = ARTIFACT_B,
            nowUnixMs = NOW,
        )
        val claim = AndroidHostCommandEffectPolicy.claim(ready, "android-permission", NOW + 100, NOW + 1)
        return AndroidHostCommandEffectPolicy.settle(
            claim.effect,
            proof(
                claim.claim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
                permissionGranted = false,
                witness = "android:permission:callback",
                observedAt = NOW + 2,
            ),
            NOW + 3,
        ).effect
    }

    private fun proof(
        claim: AndroidHostCommandEffectClaim,
        outcome: AndroidHostCommandEffectProofOutcome,
        desiredArtifact: AndroidTunnelArtifactDescriptor? = null,
        permissionGranted: Boolean? = null,
        nativeOwnerObservation: AndroidHostCommandNativeOwnerObservation? = null,
        witness: String,
        detail: String? = null,
        observedAt: Long,
    ) = AndroidHostCommandEffectProof(
        proofID = "p1:${claim.effectID.removePrefix("e1:")}",
        claim = claim,
        outcome = outcome,
        observedUnixMs = observedAt,
        nativeOwnerObservation = nativeOwnerObservation,
        desiredArtifact = desiredArtifact,
        permissionGranted = permissionGranted,
        externalWitnessID = witness,
        detail = detail,
    )

    private fun runningCommand(
        operation: AndroidHostCommandOperation,
        target: AndroidTunnelSessionCursor?,
        nonce: String,
    ): AndroidHostCommandRecord {
        val ref = ref(operation, nonce)
        return AndroidHostCommandRecord(
            ref,
            "{\"operation\":\"${operation.protoSymbol}\"}",
            AndroidHostCommandPhase.Dispatched,
            AndroidHostCommandState.Running,
            ref.createdUnixMs,
            NOW,
            null,
            target,
        )
    }

    private fun reservedStopCommand(target: AndroidTunnelSessionCursor, nonce: String): AndroidHostCommandRecord {
        val ref = ref(AndroidHostCommandOperation.StopTunnel, nonce)
        return AndroidHostCommandRecord(
            ref,
            "{\"operation\":\"OPERATION_STOP_TUNNEL\"}",
            AndroidHostCommandPhase.WaitingExternal,
            AndroidHostCommandState.Reserved,
            ref.createdUnixMs,
            NOW,
            null,
            target,
        )
    }

    private fun terminalCommand(
        operation: AndroidHostCommandOperation,
        target: AndroidTunnelSessionCursor?,
        nonce: String,
        state: AndroidHostCommandState,
        error: AndroidHostCommandError? = null,
    ): AndroidHostCommandRecord {
        val ref = ref(operation, nonce)
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = "{\"operation\":\"${operation.protoSymbol}\"}",
            phase = AndroidHostCommandPhase.Settled,
            state = state,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = NOW + 10,
            terminalUnixMs = NOW + 10,
            targetSession = target,
            resultJSON = "{}".takeIf { state == AndroidHostCommandState.Committed },
            error = error,
        )
    }

    private fun ref(operation: AndroidHostCommandOperation, nonce: String) = AndroidHostCommandRef(
        "m1:${NOW - 1_000}:${NOW + 60_000}:${nonce.repeat(32)}",
        operation,
        "sha256:${nonce.repeat(64)}",
        NOW - 1_000,
        NOW + 60_000,
    )

    private inline fun transaction(block: () -> Unit) {
        database.beginTransaction()
        try {
            block()
            database.setTransactionSuccessful()
        } finally {
            database.endTransaction()
        }
    }

    private fun scalarLong(sql: String): Long = database.rawQuery(sql, null).use { cursor ->
        assertTrue(cursor.moveToFirst())
        cursor.getLong(0)
    }

    private fun queryLong(sql: String, args: Array<String>): Long = database.rawQuery(sql, args).use { cursor ->
        assertTrue(cursor.moveToFirst())
        cursor.getLong(0)
    }

    private companion object {
        const val NOW = 1_735_689_600_000L
        const val EFFECT_PREPARE = "e1:11111111111111111111111111111111"
        const val EFFECT_RELOAD = "e1:22222222222222222222222222222222"
        const val EFFECT_PERMISSION = "e1:33333333333333333333333333333333"
        const val EFFECT_START_FAILED = "e1:44444444444444444444444444444444"
        const val EFFECT_START_RELEASED = "e1:55555555555555555555555555555555"
        val APPLY_ID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"1".repeat(32)}"
        val STOP_WAITER_ID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"2".repeat(32)}"
        val UPDATE_ID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"3".repeat(32)}"
        val TARGET = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("a".repeat(64), 4),
            9,
            NOW - 100,
        )
        val DESIRED = AndroidTunnelSessionCursor(TARGET.ref, 10, NOW - 50)
        val PENDING = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("b".repeat(64), 5),
            1,
            NOW - 25,
        )
        val ARTIFACT_A = AndroidTunnelArtifactDescriptor(
            AndroidTunnelArtifactContentIdentity("c".repeat(64), 1_024),
            AndroidTunnelArtifactProvenance(
                AndroidCoreStateVersion("s1:${"d".repeat(32)}", 7),
                smartRouting = false,
            ),
        )
        val ARTIFACT_B = AndroidTunnelArtifactDescriptor(
            AndroidTunnelArtifactContentIdentity("e".repeat(64), 2_048),
            AndroidTunnelArtifactProvenance(
                AndroidCoreStateVersion("s1:${"d".repeat(32)}", 8),
                smartRouting = true,
            ),
        )
    }
}

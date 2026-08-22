package app.netpilot.android

import android.database.Cursor
import android.database.sqlite.SQLiteDatabase

/**
 * Transactional composition of base rows, Host outbox/ownership, and artifact lifecycle rows.
 *
 * This is the only DAO allowed to assemble a complete [AndroidPlatformStateAuthority]. Sub-DAOs
 * remain independently testable. A capacity-bound replacement may reclaim only content excluded
 * by the complete candidate lifecycle before writing; every path updates all projections and runs
 * validated final GC before commit.
 */
internal class AndroidPlatformStateAuthoritySqliteDataAccess(
    private val database: SQLiteDatabase,
) {
    private val base = AndroidPlatformStateSqliteDataAccess(database)
    private val host = AndroidHostDurableSqliteDataAccess(database)
    private val lifecycle = AndroidTunnelArtifactLifecycleSqliteDataAccess(database)

    fun readHostStateVersion(): AndroidHostStateVersion? = base.readHostStateVersion()

	fun readRoutingPolicyHandoff(): AndroidRoutingPolicyAuthorityHandoff? =
		base.readRoutingPolicyHandoff()

	fun reserveRoutingPolicyAdoption(
		expected: AndroidRoutingPolicyAuthorityHandoff,
		logicalID: String,
		expectedCoreStateVersion: AndroidCoreStateVersion,
	): Boolean = base.reserveRoutingPolicyAdoption(
		expected,
		logicalID,
		expectedCoreStateVersion,
	)

	fun recordRoutingPolicyCoreCommit(
		expected: AndroidRoutingPolicyAuthorityHandoff,
		committedCoreStateVersion: AndroidCoreStateVersion,
		adoptionWitnessSHA256: String,
	): Boolean = base.recordRoutingPolicyCoreCommit(
		expected,
		committedCoreStateVersion,
		adoptionWitnessSHA256,
	)

	fun completeRoutingPolicyHandoff(
		expected: AndroidRoutingPolicyAuthorityHandoff,
	): Boolean = base.completeRoutingPolicyHandoff(expected)

    fun readRows(): AndroidPlatformStateAuthoritySqlRows? = readRows(validateAggregate = true)

    private fun readRows(
        validateAggregate: Boolean,
        preV5Fixture: Boolean = false,
    ): AndroidPlatformStateAuthoritySqlRows? {
        val authorityBase = if (preV5Fixture) {
            base.readRowsPreV5ForTest()
        } else {
            base.readRows()
        }
        if (authorityBase == null) {
            requireNoAggregateDependents()
            return null
        }
        val envelope = AndroidPlatformStateStoreRowCodec.decode(authorityBase)
        val lifecycleRows = lifecycle.read()
            ?: corrupt("installed platform authority has no artifact lifecycle state")
        val hostRows = host.readForAggregateValidation(envelope.hostCommands)
        return AndroidPlatformStateAuthoritySqlRows(
            base = authorityBase,
            host = hostRows,
            artifactLifecycle = lifecycleRows,
        ).also { rows ->
            if (validateAggregate) AndroidPlatformStateAuthoritySqlRowCodec.decode(rows)
        }
    }

    fun insertInitial(
        rows: AndroidPlatformStateAuthoritySqlRows,
        artifactWrites: List<AndroidPlatformArtifactContentWrite>,
    ) = insertInitialRows(
        rows = rows,
        artifactWrites = artifactWrites,
        preV5Fixture = false,
    )

    /** Inserts one complete canonical pre-v5 migration fixture without unsupported ALTER DROP. */
    internal fun insertInitialPreV5ForTest(
        rows: AndroidPlatformStateAuthoritySqlRows,
        artifactWrites: List<AndroidPlatformArtifactContentWrite>,
    ) {
        if (database.version !in 1..4) {
            invalid("pre-v5 authority insertion requires database version 1 through 4")
        }
        insertInitialRows(rows, artifactWrites, preV5Fixture = true)
    }

    private fun insertInitialRows(
        rows: AndroidPlatformStateAuthoritySqlRows,
        artifactWrites: List<AndroidPlatformArtifactContentWrite>,
        preV5Fixture: Boolean,
    ) {
        requireTransaction()
        val alreadyInstalled = if (preV5Fixture) {
            base.readRowsPreV5ForTest() != null
        } else {
            readHostStateVersion() != null
        }
        if (alreadyInstalled) invalid("platform authority is already installed")
        requireNoAggregateDependents()
        host.requireSealedMutationWitness()
        AndroidPlatformStateAuthoritySqlRowCodec.decode(rows)
        val completeArtifactWrites = completeArtifactWrites(rows, artifactWrites)

        // An Applying/Failed authority may pin both desired and applied content in its session row.
        // Materialize the complete immutable set before inserting that FK-bearing projection.
        lifecycle.ensureArtifactWrites(completeArtifactWrites)
        if (preV5Fixture) {
            base.insertInitialPreV5ForTest(rows.base)
        } else {
            base.insertInitial(rows.base)
        }
        lifecycle.insert(rows.artifactLifecycle)
        host.insertValidatedByAggregate(rows.host)
        lifecycle.deleteUnreferencedArtifacts()
        if (preV5Fixture) {
            requireExactRowsPreV5(rows)
        } else {
            requireExactRows(rows)
        }
        host.sealMutationWitness()
    }

    /**
     * Applies one complete authority CAS. A false result requires transaction rollback by the Store.
     */
    fun updateExpected(
        expectedVersion: AndroidHostStateVersion,
        expectedArtifactFence: AndroidTunnelArtifactOwnerFence,
        expectedNativeRuntimeFence: AndroidPlatformNativeRuntimeCommitFence? = null,
        expectedNativeRuntimeDetachedFence: AndroidPlatformNativeRuntimeDetachedFence? = null,
        expectedNativeRuntimeTopologyFence: AndroidPlatformNativeRuntimeStableStateFence? = null,
        rows: AndroidPlatformStateAuthoritySqlRows,
        artifactWrites: List<AndroidPlatformArtifactContentWrite>,
    ): Boolean {
        requireTransaction()
        val currentVersion = readHostStateVersion() ?: return false
        if (currentVersion != expectedVersion) return false
        host.requireSealedMutationWitness()
        val currentLifecycleRows = lifecycle.read()
            ?: corrupt("installed platform authority has no artifact lifecycle state")
        val currentLifecycle = AndroidTunnelArtifactLifecycleSqlRowCodec.decode(currentLifecycleRows)
        if (AndroidTunnelArtifactLifecycle.ownerFence(currentLifecycle) != expectedArtifactFence) {
            return false
        }
        if (!candidateHasRequiredNativeRuntimeFence(rows, expectedNativeRuntimeFence)) {
            return false
        }
        if (expectedNativeRuntimeFence != null &&
            !AndroidPlatformNativeRuntimeProofSqliteDataAccess(database)
                .matchesFence(expectedNativeRuntimeFence)
        ) {
            return false
        }
        if (!candidateHasRequiredDetachedRuntimeFence(rows, expectedNativeRuntimeDetachedFence)) {
            return false
        }
        if (
            expectedNativeRuntimeDetachedFence != null &&
            !AndroidPlatformNativeRuntimeProofSqliteDataAccess(database)
                .matchesDetachedFence(expectedNativeRuntimeDetachedFence)
        ) {
            return false
        }
        if (!candidateHasRequiredNativeRuntimeTopologyFence(rows, expectedNativeRuntimeTopologyFence)) {
            return false
        }
        if (
            expectedNativeRuntimeTopologyFence != null &&
            !AndroidPlatformNativeRuntimeProofSqliteDataAccess(database)
                .matchesStableStateFence(expectedNativeRuntimeTopologyFence)
        ) {
            return false
        }
        AndroidPlatformStateAuthoritySqlRowCodec.decode(rows)
        requireCandidateRetainsInFlightEffects(rows)
        val completeArtifactWrites = completeArtifactWrites(rows, artifactWrites)

        if (lifecycle.requiresArtifactReclaimBeforeWrites(completeArtifactWrites)) {
            // The replacement is one SQLite transaction: no cleared pin or transient absence can
            // commit unless the complete candidate below also commits.
            host.clearDependents()
            lifecycle.clear()
            clearSessionArtifactPinsForReplacement()
            lifecycle.deleteUnreferencedArtifactsPreserving(rows.artifactLifecycle)
            lifecycle.ensureArtifactWrites(completeArtifactWrites)
        } else {
            lifecycle.ensureArtifactWrites(completeArtifactWrites)
            host.clearDependents()
            lifecycle.clear()
        }
        if (
            !base.updateExpected(
                expected = expectedVersion,
                rows = rows.base,
                garbageCollectArtifacts = false,
            )
        ) {
            return false
        }
        lifecycle.insert(rows.artifactLifecycle)
        host.insertValidatedByAggregate(rows.host)
        lifecycle.deleteUnreferencedArtifacts()
        requireExactRows(rows)
        host.sealMutationWitness()
        return true
    }

    /**
     * Applies one proven single-command admission without rewriting retained Host history.
     *
     * The Store supplies complete encoded predecessor/candidate rows, while this transaction still
     * owns the exact HostVersion and artifact-owner CAS. Only the new command projection, changed
     * base/session rows, lifecycle snapshot, ownership singleton, and final generation are touched.
     */
    fun appendAdmissionExpected(
        expectedVersion: AndroidHostStateVersion,
        expectedArtifactFence: AndroidTunnelArtifactOwnerFence,
        expectedRows: AndroidPlatformStateAuthoritySqlRows,
        rows: AndroidPlatformStateAuthoritySqlRows,
        admission: AndroidPlatformStateAppendAdmission,
    ): Boolean {
        requireTransaction()
        val currentVersion = readHostStateVersion() ?: return false
        if (currentVersion != expectedVersion) return false
        host.requireSealedMutationWitness()
        val currentLifecycleRows = lifecycle.read()
            ?: corrupt("installed platform authority has no artifact lifecycle state")
        if (currentLifecycleRows != expectedRows.artifactLifecycle) {
            corrupt("append admission lifecycle predecessor differs from its HostVersion")
        }
        val currentLifecycle = AndroidTunnelArtifactLifecycleSqlRowCodec.decode(currentLifecycleRows)
        if (AndroidTunnelArtifactLifecycle.ownerFence(currentLifecycle) != expectedArtifactFence) {
            return false
        }
        if (
            expectedRows.base.meta.hostLineage != expectedVersion.lineage ||
            expectedRows.base.meta.hostGeneration != expectedVersion.generation ||
            rows.base.meta.hostLineage != expectedVersion.lineage ||
            rows.base.meta.hostGeneration != expectedVersion.generation + 1 ||
            expectedRows.base.hostCommands.any {
                it.logicalID == admission.commandLogicalID
            } ||
            rows.base.hostCommands.count {
                it.logicalID == admission.commandLogicalID
            } != 1
        ) {
            invalid("append admission row models do not bind the exact HostVersion delta")
        }
        val expectedEnvelope = AndroidPlatformStateStoreRowCodec.decode(expectedRows.base)
        val candidateEnvelope = AndroidPlatformStateStoreRowCodec.decode(rows.base)
        val admittedCommand = candidateEnvelope.hostCommands[admission.commandLogicalID]
            ?: invalid("append admission command is absent from its decoded base projection")
        AndroidHostDurableSqlRowsCodec.validateAppendAdmissionDelta(
            command = admittedCommand,
            expectedCommands = expectedEnvelope.hostCommands,
            candidateCommands = candidateEnvelope.hostCommands,
            expected = expectedRows.host,
            candidate = rows.host,
        )

        if (
            !base.updateExpected(
                expected = expectedVersion,
                rows = rows.base,
                garbageCollectArtifacts = false,
            )
        ) {
            return false
        }
        if (currentLifecycleRows != rows.artifactLifecycle) {
            lifecycle.clear()
            lifecycle.insert(rows.artifactLifecycle)
        }
        host.appendAdmission(
            expected = expectedRows.host,
            next = rows.host,
            commandLogicalID = admission.commandLogicalID,
        )
        lifecycle.deleteUnreferencedArtifacts()
        host.sealMutationWitness()
        if (readHostStateVersion() != AndroidHostStateVersion(
                expectedVersion.lineage,
                expectedVersion.generation + 1,
            )
        ) {
            corrupt("append admission did not publish its exact next HostVersion")
        }
        return true
    }

    fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? =
        lifecycle.readArtifact(identity)

    fun artifactStats(): AndroidPlatformStateArtifactStats = base.artifactStats()

    /**
     * Defense in depth for callers that hand-construct an otherwise self-consistent Authority.
     * Claimed and Unknown effects own unresolved external outcomes; compaction may remove them only
     * after a proof transition first makes the same durable effect terminal or safely Ready.
     */
    private fun requireCandidateRetainsInFlightEffects(
        rows: AndroidPlatformStateAuthoritySqlRows,
    ) {
        val candidateEffects = rows.host.effects.associateBy(
            AndroidHostDurableSqlEffectRow::effectID,
            { effect -> effect.inFlightIdentity() },
        )
        val removed = database.rawQuery(
            "SELECT effect_id, command_logical_id, command_ordinal, command_operation, " +
                "command_payload_fingerprint, command_created_unix_ms, " +
                "command_expires_unix_ms, kind FROM host_command_effects " +
                "WHERE state IN ('claimed', 'unknown') ORDER BY effect_id ASC",
            null,
        ).use { cursor ->
            buildList {
                while (cursor.moveToNext()) {
                    val effectID = cursor.getString(0)
                    val identity = InFlightEffectIdentity(
                        commandLogicalID = cursor.getString(1),
                        ordinal = cursor.getLong(2),
                        commandOperation = cursor.getString(3),
                        commandPayloadFingerprint = cursor.getString(4),
                        commandCreatedUnixMs = cursor.getLong(5),
                        commandExpiresUnixMs = cursor.getLong(6),
                        kind = cursor.getString(7),
                    )
                    if (candidateEffects[effectID] != identity) add(effectID)
                }
            }
        }
        if (removed.isNotEmpty()) {
            invalid("platform authority candidate deletes an in-flight Host effect")
        }
    }

    private fun AndroidHostDurableSqlEffectRow.inFlightIdentity() = InFlightEffectIdentity(
        commandLogicalID = command.logicalID,
        ordinal = ordinal,
        commandOperation = command.operation,
        commandPayloadFingerprint = command.payloadFingerprint,
        commandCreatedUnixMs = command.createdUnixMs,
        commandExpiresUnixMs = command.expiresUnixMs,
        kind = kind,
    )

    private data class InFlightEffectIdentity(
        val commandLogicalID: String,
        val ordinal: Long,
        val commandOperation: String,
        val commandPayloadFingerprint: String,
        val commandCreatedUnixMs: Long,
        val commandExpiresUnixMs: Long,
        val kind: String,
    )

    /**
     * Reverse gate: a caller cannot omit the native fence merely because the model field is
     * optional. Only transitions that consume a physical observation require it; claim expiry and
     * pre-dispatch NotApplied release retain their separate proof contracts.
     */
    private fun candidateHasRequiredNativeRuntimeFence(
        rows: AndroidPlatformStateAuthoritySqlRows,
        fence: AndroidPlatformNativeRuntimeCommitFence?,
    ): Boolean {
        val current = database.rawQuery(
            """
            SELECT effect_id, kind, state, attempt
              FROM host_command_effects
             WHERE kind IN (
                'start_native_tunnel', 'reload_native_tunnel', 'rollback_native_tunnel',
                'stop_native_tunnel', 'cleanup_superseded_tunnel'
             )
            """.trimIndent(),
            null,
        ).use { cursor ->
            buildMap {
                while (cursor.moveToNext()) {
                    put(
                        cursor.getString(0),
                        CurrentNativeEffect(
                            kind = cursor.getString(1),
                            state = cursor.getString(2),
                            attempt = cursor.getLong(3),
                        ),
                    )
                }
            }
        }
        val next = rows.host.effects.associateBy(AndroidHostDurableSqlEffectRow::effectID)
        val consuming = current.mapNotNull { (effectID, before) ->
            val after = next[effectID] ?: return@mapNotNull null
            val requiresFence = when (before.state) {
                "unknown" -> after.state in setOf("ready", "succeeded", "failed_terminal")
                "claimed" ->
                    after.state in setOf("succeeded", "failed_terminal") ||
                        (
                            after.state == "ready" &&
                                after.lastProof.outcome == "runtime_lost"
                        )
                else -> false
            }
            if (!requiresFence) return@mapNotNull null
            if (
                after.kind != before.kind ||
                after.attempt != before.attempt ||
                after.lastProof.nativeRuntimeFenceFingerprint == null
            ) {
                return false
            }
            after
        }
        if (consuming.isEmpty()) return true
        if (consuming.size != 1 || fence == null) return false
        val effect = consuming.single()
        return effect.effectID == fence.receiptKey.effectID &&
            effect.kind == fence.receiptKey.kind.wireValue &&
            effect.attempt == fence.receiptKey.attempt &&
            effect.lastProof.claimFingerprint == fence.receiptKey.claimFingerprint &&
            effect.lastProof.externalWitnessID == fence.externalWitnessID &&
            effect.lastProof.nativeRuntimeFenceFingerprint == fence.fingerprint()
    }

    private data class CurrentNativeEffect(
        val kind: String,
        val state: String,
        val attempt: Long,
    )

    /** Reverse gate: inserting an internal restore command always consumes an exact detached row. */
    private fun candidateHasRequiredDetachedRuntimeFence(
        rows: AndroidPlatformStateAuthoritySqlRows,
        fence: AndroidPlatformNativeRuntimeDetachedFence?,
    ): Boolean {
        val currentRestoreIDs = database.rawQuery(
            "SELECT logical_id FROM host_commands WHERE operation = ?",
            arrayOf(AndroidHostCommandOperation.RestoreNativeRuntime.protoSymbol),
        ).use { cursor ->
            buildSet { while (cursor.moveToNext()) add(cursor.getString(0)) }
        }
        val nextRestore = rows.base.hostCommands.filter { record ->
            record.operation == AndroidHostCommandOperation.RestoreNativeRuntime.protoSymbol
        }
        val inserted = nextRestore.filter { it.logicalID !in currentRestoreIDs }
        if (inserted.isEmpty()) return fence == null
        if (inserted.size != 1 || fence == null) return false
        val record = inserted.single()
        val currentRows = readRows() ?: return false
        val current = AndroidPlatformStateAuthoritySqlRowCodec.decode(currentRows)
        val stableOwner = current.host.artifactLifecycle.applied ?: return false
        if (
            current.host.artifactLifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Stable ||
            current.host.lifecycleOwnership.executionOwner != null ||
            current.host.lifecycleOwnership.reservedStop != null ||
            current.tunnelSession?.phase != AndroidTunnelSessionPhase.Active
        ) {
            return false
        }
        val identity = AndroidPlatformIdleNativeRuntimeRecoveryIdentityPolicy.create(
            fence,
            stableOwner.sessionCursor,
            current.dedupeFloorUnixMs,
        )
        if (
            record.logicalID != identity.ref.logicalID ||
            record.operation != identity.ref.operation.protoSymbol ||
            record.payloadFingerprint != identity.ref.payloadFingerprint ||
            record.canonicalPayload != identity.canonicalPayload ||
            record.createdUnixMs != identity.ref.createdUnixMs ||
            record.updatedUnixMs != identity.ref.createdUnixMs ||
            record.expiresUnixMs != identity.ref.expiresUnixMs ||
            record.phase != AndroidHostCommandPhase.Dispatched.wireValue ||
            record.state != AndroidHostCommandState.Running.wireValue ||
            record.terminalUnixMs != null ||
            record.resultJSON != null ||
            record.errorCode != null ||
            record.errorMessage != null ||
            record.errorRetryable != null ||
            record.targetToken != stableOwner.sessionCursor.ref.token ||
            record.targetGeneration != stableOwner.sessionCursor.ref.generation ||
            record.targetRevision != stableOwner.sessionCursor.revision ||
            record.targetUpdatedUnixMs != stableOwner.sessionCursor.updatedUnixMs
        ) {
            return false
        }
        val effects = rows.host.effects.filter { effect ->
            effect.command.logicalID == record.logicalID
        }
        return effects.size == 1 &&
            effects.single().effectID ==
                AndroidPlatformHostCommandIdentityPolicy.effectID(identity.ref, 1) &&
            effects.single().kind == AndroidHostCommandEffectKind.StartNativeTunnel.wireValue &&
            effects.single().state == AndroidHostCommandEffectState.Ready.wireValue
    }

    /**
     * Reverse gate for the process-local topology observation consumed after Core-runtime
     * preparation.
     * The fence is transient, so the current and candidate Authorities must prove in this same
     * transaction that exactly one claimed/unknown preparation crossed to one legal successor.
     */
    private fun candidateHasRequiredNativeRuntimeTopologyFence(
        rows: AndroidPlatformStateAuthoritySqlRows,
        fence: AndroidPlatformNativeRuntimeStableStateFence?,
    ): Boolean {
        val currentRows = readRows() ?: return false
        val current = AndroidPlatformStateAuthoritySqlRowCodec.decode(currentRows)
        val candidate = AndroidPlatformStateAuthoritySqlRowCodec.decode(rows)
        return AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(
            current = current,
            candidate = candidate,
            fence = fence,
        )
    }

    fun updatePermissionResultExpected(
        expected: AndroidHostStateVersion,
        requestCode: Int,
        expectedSessionRef: AndroidTunnelSessionRef,
        expectedRequestedUnixMs: Long,
        granted: Boolean,
    ): AndroidPlatformPermissionResultCommitResult = base.updatePermissionResultExpected(
        expected = expected,
        requestCode = requestCode,
        expectedSessionRef = expectedSessionRef,
        expectedRequestedUnixMs = expectedRequestedUnixMs,
        granted = granted,
    )

    private fun requireExactRows(expected: AndroidPlatformStateAuthoritySqlRows) {
        // [expected] was decoded before mutation. Every cursor reader below enforces exact SQLite
        // types and presence groups, so raw row equality proves that the validated candidate was
        // stored without paying for a second full semantic hydration inside the same transaction.
        val actual = readRows(validateAggregate = false)
            ?: corrupt("platform authority disappeared during its transaction")
        if (actual != expected) corrupt("platform authority rows changed during their transaction")
    }

    private fun requireExactRowsPreV5(expected: AndroidPlatformStateAuthoritySqlRows) {
        val actual = readRows(validateAggregate = false, preV5Fixture = true)
            ?: corrupt("pre-v5 platform authority disappeared during its transaction")
        if (actual != expected) {
            corrupt("pre-v5 platform authority rows changed during their transaction")
        }
    }

    private fun completeArtifactWrites(
        rows: AndroidPlatformStateAuthoritySqlRows,
        supplied: List<AndroidPlatformArtifactContentWrite>,
    ): List<AndroidPlatformArtifactContentWrite> {
        val suppliedHashes = HashSet<String>(supplied.size)
        supplied.forEach { write ->
            if (!suppliedHashes.add(write.identity.sha256)) {
                invalid("platform authority contains duplicate supplied artifact writes")
            }
        }
        val complete = supplied.associateByTo(sortedMapOf()) { it.identity.sha256 }
        rows.base.artifact?.let { artifact ->
            val baseWrite = try {
                AndroidPlatformArtifactContentWrite(
                    identity = AndroidTunnelArtifactContentIdentity(
                        artifact.sha256,
                        artifact.sizeBytes,
                    ),
                    bytes = artifact.configBytes(),
                )
            } catch (error: Exception) {
                throw AndroidPlatformStateStoreValidationException(
                    "platform authority base artifact is invalid",
                    error,
                )
            }
            val existing = complete[baseWrite.identity.sha256]
            if (existing != null && existing != baseWrite) {
                invalid("platform authority base and supplied artifact writes conflict")
            }
            complete[baseWrite.identity.sha256] = baseWrite
        }
        return complete.values.toList()
    }

    private fun clearSessionArtifactPinsForReplacement() {
        val deleted = database.delete("tunnel_session", "singleton = 1", null)
        if (deleted !in 0..1) corrupt("duplicate tunnel session rows while releasing artifact pins")
    }

    private fun requireNoAggregateDependents() {
        val dependentCount = scalarLong(
            """
            SELECT
                (SELECT count(*) FROM host_command_effect_manifests) +
                (SELECT count(*) FROM host_command_effects) +
                (SELECT count(*) FROM host_lifecycle_ownership) +
                (SELECT count(*) FROM artifact_lifecycle_state) +
                (SELECT count(*) FROM artifact_lifecycle_references)
            """.trimIndent(),
        )
        if (dependentCount != 0L) {
            corrupt("uninstalled platform authority contains aggregate-dependent rows")
        }
    }

    private fun scalarLong(sql: String): Long = database.rawQuery(sql, null).use { cursor ->
        if (!cursor.moveToFirst() || cursor.columnCount != 1) {
            corrupt("platform authority scalar query returned an invalid shape")
        }
        val value = cursor.requiredLong(0)
        if (cursor.moveToNext()) corrupt("platform authority scalar query returned duplicate rows")
        value
    }

    private fun Cursor.requiredLong(index: Int): Long {
        if (isNull(index) || getType(index) != Cursor.FIELD_TYPE_INTEGER) {
            corrupt("platform authority scalar is not an integer")
        }
        return getLong(index)
    }

    private fun requireTransaction() {
        if (!database.inTransaction()) invalid("platform authority mutation requires a caller transaction")
    }

    private fun corrupt(message: String): Nothing =
        throw AndroidPlatformStateStoreCorruptException(message)

    private fun invalid(message: String): Nothing =
        throw AndroidPlatformStateStoreValidationException(message)
}

/** Pure before/after shape check used by the SQLite reverse gate and JVM tests. */
internal object AndroidPlatformStateAuthorityTopologyFenceReverseGate {
    fun accepts(
        current: AndroidPlatformStateAuthority,
        candidate: AndroidPlatformStateAuthority,
        fence: AndroidPlatformNativeRuntimeStableStateFence?,
    ): Boolean {
        val currentPreparations = current.host.effectHistories.values.asSequence()
            .flatten()
            .filter { effect ->
                effect.commandRef.operation.isCoreRuntimeReconcileOperation() &&
                    effect.ordinal == PREPARE_ORDINAL &&
                    effect.kind ==
                    AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact &&
                    effect.state in setOf(
                        AndroidHostCommandEffectState.Claimed,
                        AndroidHostCommandEffectState.Unknown,
                    )
            }
            .toList()

        var invalid = false
        val consumptions = currentPreparations.mapNotNull { before ->
            val after = candidate.host.effectHistories[before.commandRef.logicalID]
                ?.singleOrNull { effect -> effect.effectID == before.effectID }
                ?: return@mapNotNull null
            if (after.state != AndroidHostCommandEffectState.Succeeded) {
                return@mapNotNull null
            }
            classifyConsumption(current, candidate, before, after) ?: run {
                invalid = true
                null
            }
        }
        if (invalid || consumptions.size > 1) return false
        val consumption = consumptions.singleOrNull() ?: return fence == null
        val exactFence = fence ?: return false
        return when (consumption.route) {
            TopologyRoute.Start ->
                exactFence.state.observedOwner == null &&
                    exactFence.state.detail == null &&
                    exactFence.state.lifecycle in setOf(
                        AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
                        AndroidPlatformNativeRuntimeDurableLifecycle.Attached,
                        AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
                    )
            TopologyRoute.Reload,
            TopologyRoute.Covered,
            -> exactFence.state.lifecycle ==
                AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady &&
                exactFence.state.observedOwner == consumption.appliedOwner &&
                exactFence.state.detail == null
        }
    }

    private fun classifyConsumption(
        current: AndroidPlatformStateAuthority,
        candidate: AndroidPlatformStateAuthority,
        before: AndroidHostCommandEffect,
        after: AndroidHostCommandEffect,
    ): TopologyConsumption? {
        val beforeCommand = current.host.commands[before.commandRef.logicalID]
            ?: return null
        val afterCommand = candidate.host.commands[before.commandRef.logicalID]
            ?: return null
        val beforeOwner = current.host.lifecycleOwnership.executionOwner
        val appliedOwner = current.host.artifactLifecycle.applied ?: return null
        val currentSession = current.tunnelSession ?: return null
        val proof = after.lastProof ?: return null
        val claim = before.claimForTopologyFence() ?: return null
        val history = candidate.host.effectHistories[before.commandRef.logicalID]
            ?.sortedBy(AndroidHostCommandEffect::ordinal)
            ?: return null
        if (
            current.host.artifactLifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Stable ||
            current.host.artifactLifecycle.durableCursor != appliedOwner.sessionCursor ||
            current.host.artifactLifecycle.desired != null ||
            current.host.artifactLifecycle.prepared != null ||
            current.host.artifactLifecycle.rollback != null ||
            current.host.artifactLifecycle.cleanupOwners.isNotEmpty() ||
            currentSession.phase != AndroidTunnelSessionPhase.Active ||
            AndroidTunnelSessionCursor(
                currentSession.ref,
                currentSession.revision,
                currentSession.updatedAt,
            ) != appliedOwner.sessionCursor ||
            beforeOwner?.command != beforeCommand ||
            beforeOwner.effects != current.host.effectHistories[before.commandRef.logicalID] ||
            current.host.lifecycleOwnership.reservedStop != null ||
            !beforeCommand.ref.operation.isCoreRuntimeReconcileOperation() ||
            beforeCommand.phase != AndroidHostCommandPhase.Preparing ||
            beforeCommand.state != AndroidHostCommandState.Running ||
            beforeCommand.targetSession != before.targetSession ||
            beforeCommand.terminalUnixMs != null ||
            beforeCommand.resultJSON != null ||
            beforeCommand.error != null ||
            before.appliedArtifact != appliedOwner.artifact ||
            before.desiredSession != null ||
            before.desiredArtifact != null ||
            before.cleanupTarget != null ||
            after.effectID != before.effectID ||
            after.ordinal != before.ordinal ||
            after.commandRef != before.commandRef ||
            after.kind != before.kind ||
            after.attempt != before.attempt ||
            after.leaseOwner != before.leaseOwner ||
            after.leaseUntilUnixMs != before.leaseUntilUnixMs ||
            after.targetSession != before.targetSession ||
            after.desiredSession != null ||
            after.appliedArtifact != before.appliedArtifact ||
            after.cleanupTarget != null ||
            after.createdUnixMs != before.createdUnixMs ||
            after.updatedUnixMs < before.updatedUnixMs ||
            after.terminalUnixMs != after.updatedUnixMs ||
            after.detail != null ||
            after.desiredArtifact == null ||
            proof.outcome != AndroidHostCommandEffectProofOutcome.Succeeded ||
            proof.proofID != AndroidPlatformHostCommandIdentityPolicy.proofID(
                claim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
            ) ||
            proof.claimFingerprint != AndroidHostCommandEffectPolicy.claimFingerprint(claim) ||
            proof.desiredArtifact != after.desiredArtifact ||
            proof.nativeRuntimeFenceFingerprint != null ||
            proof.nativeOwnerObservation != null ||
            proof.permissionGranted != null ||
            proof.cleanupTarget != null ||
            proof.detail != null ||
            afterCommand.ref != beforeCommand.ref ||
            afterCommand.canonicalPayload != beforeCommand.canonicalPayload ||
            afterCommand.createdUnixMs != beforeCommand.createdUnixMs ||
            afterCommand.targetSession != beforeCommand.targetSession
        ) {
            return null
        }

        val successor = history.singleOrNull { it.ordinal == SUCCESSOR_ORDINAL }
        if (successor == null) {
            return if (
                beforeCommand.ref.operation ==
                    AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot &&
                history == listOf(after) &&
                afterCommand.phase == AndroidHostCommandPhase.Settled &&
                afterCommand.state == AndroidHostCommandState.Committed &&
                afterCommand.terminalUnixMs == afterCommand.updatedUnixMs &&
                afterCommand.resultJSON == COVERED_WITHOUT_NATIVE_RESULT &&
                afterCommand.error == null &&
                candidate.host.lifecycleOwnership.executionOwner == null &&
                candidate.host.lifecycleOwnership.reservedStop == null &&
                candidate.host.artifactLifecycle == current.host.artifactLifecycle &&
                candidate.tunnelSession == current.tunnelSession &&
                candidate.corruptTunnelSnapshot == current.corruptTunnelSnapshot &&
                candidate.preferences == current.preferences &&
                candidate.permissionRequests == current.permissionRequests &&
                after.desiredArtifact.content == appliedOwner.artifact.content &&
                after.desiredArtifact.smartRouting == appliedOwner.artifact.smartRouting &&
                after.desiredArtifact.sourceStateVersion.sameLineage(
                    appliedOwner.artifact.sourceStateVersion,
                ) &&
                after.desiredArtifact.sourceStateVersion.generation >=
                appliedOwner.artifact.sourceStateVersion.generation
            ) {
                TopologyConsumption(TopologyRoute.Covered, appliedOwner)
            } else {
                null
            }
        }

        val candidateOwner = candidate.host.lifecycleOwnership.executionOwner
        val desiredArtifact = after.desiredArtifact
        val desiredSession = successor.desiredSession ?: return null
        if (
            history.size != SUCCESSOR_ORDINAL.toInt() ||
            history.first() != after ||
            successor.commandRef != before.commandRef ||
            successor.effectID != AndroidPlatformHostCommandIdentityPolicy.effectID(
                before.commandRef,
                SUCCESSOR_ORDINAL,
            ) ||
            successor.state != AndroidHostCommandEffectState.Ready ||
            successor.attempt != 0L ||
            successor.leaseOwner != null ||
            successor.leaseUntilUnixMs != null ||
            successor.desiredArtifact != desiredArtifact ||
            successor.cleanupTarget != null ||
            successor.terminalUnixMs != null ||
            successor.detail != null ||
            successor.lastProof != null ||
            afterCommand.phase != AndroidHostCommandPhase.Dispatched ||
            afterCommand.state != AndroidHostCommandState.Running ||
            afterCommand.terminalUnixMs != null ||
            afterCommand.resultJSON != null ||
            afterCommand.error != null ||
            candidateOwner?.command != afterCommand ||
            candidateOwner.effects != history ||
            candidate.host.lifecycleOwnership.reservedStop != null ||
            candidate.host.artifactLifecycle.desired !=
            AndroidTunnelArtifactOwner(desiredSession, desiredArtifact)
        ) {
            return null
        }
        return when (successor.kind) {
            AndroidHostCommandEffectKind.StartNativeTunnel -> if (
                beforeCommand.ref.operation ==
                    AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot &&
                successor.targetSession == null &&
                successor.appliedArtifact == null &&
                candidate.host.artifactLifecycle.phase ==
                AndroidTunnelArtifactLifecyclePhase.Recovering &&
                candidate.host.artifactLifecycle.operation ==
                AndroidTunnelArtifactLifecycleOperation.Start &&
                candidate.host.artifactLifecycle.transitionBaseCursor ==
                appliedOwner.sessionCursor &&
                candidate.host.artifactLifecycle.applied == appliedOwner &&
                candidate.host.artifactLifecycle.rollback == appliedOwner &&
                candidate.host.artifactLifecycle.cleanupOwners.isEmpty()
            ) {
                TopologyConsumption(TopologyRoute.Start, appliedOwner)
            } else {
                null
            }
            AndroidHostCommandEffectKind.ReloadNativeTunnel -> if (
                successor.targetSession == appliedOwner.sessionCursor &&
                successor.appliedArtifact == appliedOwner.artifact &&
                candidate.host.artifactLifecycle.phase ==
                AndroidTunnelArtifactLifecyclePhase.Applying &&
                candidate.host.artifactLifecycle.operation ==
                AndroidTunnelArtifactLifecycleOperation.Reload &&
                candidate.host.artifactLifecycle.applied == appliedOwner &&
                candidate.host.artifactLifecycle.rollback == appliedOwner
            ) {
                TopologyConsumption(TopologyRoute.Reload, appliedOwner)
            } else {
                null
            }
            else -> null
        }
    }

    private fun AndroidHostCommandEffect.claimForTopologyFence(): AndroidHostCommandEffectClaim? {
        val owner = leaseOwner ?: return null
        val leaseUntil = leaseUntilUnixMs ?: return null
        return AndroidHostCommandEffectClaim(
            effectID = effectID,
            ordinal = ordinal,
            commandRef = commandRef,
            kind = kind,
            attempt = attempt,
            leaseOwner = owner,
            leaseUntilUnixMs = leaseUntil,
            targetSession = targetSession,
            desiredSession = desiredSession,
            desiredArtifact = desiredArtifact,
            appliedArtifact = appliedArtifact,
            cleanupTarget = cleanupTarget,
        )
    }

    private data class TopologyConsumption(
        val route: TopologyRoute,
        val appliedOwner: AndroidTunnelArtifactOwner,
    )

    private enum class TopologyRoute {
        Start,
        Reload,
        Covered,
    }

    private const val PREPARE_ORDINAL = 1L
    private const val SUCCESSOR_ORDINAL = 2L
    private const val COVERED_WITHOUT_NATIVE_RESULT =
        "{\"covered_without_native_reload\":true}"
}

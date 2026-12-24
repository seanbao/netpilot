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
    private val hostGcWitnessClock: () -> Long = System::currentTimeMillis,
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

    /** Read and validate one aggregate once when the caller needs the hydrated authority. */
    fun readAuthority(): AndroidPlatformStateAuthority? =
        readRows(validateAggregate = false)?.let(AndroidPlatformStateAuthoritySqlRowCodec::decode)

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
        // Both reverse gates consume the same transaction-local predecessor and candidate.
        // Do not decode the complete retained history again for each gate.
        val currentRows = readRows(validateAggregate = false) ?: return false
        val currentAuthority = AndroidPlatformStateAuthoritySqlRowCodec.decode(currentRows)
        val candidateAuthority = AndroidPlatformStateAuthoritySqlRowCodec.decode(rows)
        // A valid isolated candidate is not proof of a valid history transition. Consume the
        // already-read predecessor before deleting rows; no extra read, maintenance CAS or I/O.
        if (!AndroidHostHistoryCompactionReverseGate.accepts(
                current = currentAuthority.host,
                candidate = candidateAuthority.host,
            )
        ) {
            invalid("platform authority candidate has an unsafe Host history eviction")
        }
        if (!candidateHasRequiredDetachedRuntimeFence(
                rows, expectedNativeRuntimeDetachedFence, currentAuthority,
            )
        ) {
            return false
        }
        if (
            expectedNativeRuntimeDetachedFence != null &&
            !AndroidPlatformNativeRuntimeProofSqliteDataAccess(database)
                .matchesDetachedFence(expectedNativeRuntimeDetachedFence)
        ) {
            return false
        }
        if (!AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(
                current = currentAuthority,
                candidate = candidateAuthority,
                fence = expectedNativeRuntimeTopologyFence,
            )
        ) {
            return false
        }
        if (
            expectedNativeRuntimeTopologyFence != null &&
            !AndroidPlatformNativeRuntimeProofSqliteDataAccess(database)
                .matchesStableStateFence(expectedNativeRuntimeTopologyFence)
        ) {
            return false
        }
        if (!candidateRetainsInFlightEffects(currentRows.host.effects, rows)) return false
        val completeArtifactWrites = completeArtifactWrites(rows, artifactWrites)

        val reclaimArtifacts = lifecycle.requiresArtifactReclaimBeforeWrites(completeArtifactWrites)
        AndroidHostHistoryGcWitnessSqliteDataAccess(database, hostGcWitnessClock).recordLogicalDeletion(
            currentAuthority.host, candidateAuthority.host,
        )
        val replaceLifecycle = reclaimArtifacts || currentRows.artifactLifecycle != rows.artifactLifecycle
        val changedHostCommands: Set<String>?
        if (reclaimArtifacts) {
            // The replacement is one SQLite transaction: no cleared pin or transient absence can
            // commit unless the complete candidate below also commits.
            host.clearDependents()
            lifecycle.clear()
            clearSessionArtifactPinsForReplacement()
            lifecycle.deleteUnreferencedArtifactsPreserving(rows.artifactLifecycle)
            lifecycle.ensureArtifactWrites(completeArtifactWrites)
            changedHostCommands = null
        } else {
            lifecycle.ensureArtifactWrites(completeArtifactWrites)
            changedHostCommands = host.clearChangedDependents(currentRows.host, rows.host)
            if (replaceLifecycle) lifecycle.clear()
        }
        if (
            !base.updateExpectedFromAggregateRead(
                expected = expectedVersion,
                currentRows = currentRows.base,
                rows = rows.base,
                garbageCollectArtifacts = false,
            )
        ) {
            return false
        }
        if (replaceLifecycle) lifecycle.insert(rows.artifactLifecycle)
        if (changedHostCommands == null) {
            host.insertValidatedByAggregate(rows.host)
        } else {
            host.insertChangedDependents(rows.host, changedHostCommands)
        }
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
            rows.base.meta.dedupeFloorUnixMs != expectedRows.base.meta.dedupeFloorUnixMs ||
            rows.base.meta.effectHistoryFloorUnixMs != expectedRows.base.meta.effectHistoryFloorUnixMs ||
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
    private fun candidateRetainsInFlightEffects(
        currentEffects: List<AndroidHostDurableSqlEffectRow>,
        rows: AndroidPlatformStateAuthoritySqlRows,
    ): Boolean {
        val candidateEffects = rows.host.effects.associateBy(AndroidHostDurableSqlEffectRow::effectID)
        for (effect in currentEffects) {
            val claimed = effect.state == AndroidHostCommandEffectState.Claimed.wireValue
            if (!claimed && effect.state != AndroidHostCommandEffectState.Unknown.wireValue) continue
            val next = candidateEffects[effect.effectID]
            if (next?.inFlightIdentity() != effect.inFlightIdentity()) {
                invalid("platform authority candidate deletes an in-flight Host effect")
            }
            // Expiry alone cannot close a native operation. Registration and dispatch can
            // advance independently of HostStateVersion. Keep the exact claim intact until
            // completion, Service retirement or process activation seals the receipt.
            if (claimed && next != effect && database.rawQuery(
                    "SELECT 1 FROM native_runtime_receipts WHERE effect_id = ? " +
                        "AND phase IN ('registered', 'dispatching') LIMIT 1",
                    arrayOf(effect.effectID),
                ).use { it.moveToFirst() }
            ) {
                return false
            }
        }
        return true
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
        current: AndroidPlatformStateAuthority,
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
        val ownership = current.host.lifecycleOwnership
        val waiter = ownership.reservedStop
        val blockerCancelled = waiter != null && candidate.host.effectHistories[waiter.blockingOwnerRef.logicalID]
            .orEmpty().any { it.effectID == waiter.blockingEffectID && it.state == AndroidHostCommandEffectState.Cancelled } &&
            ownership.executionOwner?.effects.orEmpty().any { it.effectID == waiter.blockingEffectID &&
                it.state in setOf(AndroidHostCommandEffectState.Claimed, AndroidHostCommandEffectState.Unknown) }
        val failedCleanupReleased = current.host.artifactLifecycle.phase == AndroidTunnelArtifactLifecyclePhase.Failed &&
            ownership.executionOwner?.command?.ref?.operation == AndroidHostCommandOperation.StopTunnel &&
            candidate.host.lifecycleOwnership.executionOwner == null
        if (failedCleanupReleased && candidate.host.commands.keys != current.host.commands.keys) {
            val added = (candidate.host.commands.keys - current.host.commands.keys).singleOrNull() ?: return false
            val receipt = candidate.host.commands.getValue(added)
            val request = receipt.copy(phase = AndroidHostCommandPhase.Preparing, state = AndroidHostCommandState.Running,
                updatedUnixMs = receipt.createdUnixMs, terminalUnixMs = null, resultJSON = null, error = null)
            return fence != null && runCatching {
                AndroidDetachedFailedStopRecovery.admitFailedCleanupStop(current, request, fence, receipt.updatedUnixMs)
                    ?.transaction?.authority == candidate
            }.getOrDefault(false)
        }
        val orphanReconciled = AndroidPlatformStoppedRuntimeRecoveryPolicy.needsReconciliation(current) &&
            candidate.tunnelSession?.runtimeApply?.recoveryRequired == false && current.host == candidate.host.copy(version = current.host.version)
        if (blockerCancelled || failedCleanupReleased || orphanReconciled) {
            if (fence != null) return AndroidDetachedFailedStopRecovery.settle(current, fence) == candidate
            if (!orphanReconciled) return false
            val historical = AndroidPlatformStoppedRuntimeRecoveryPolicy.reconcileLegacy(current)
                as? AndroidPlatformStateAuthorityTransition.Commit
            return historical?.transaction?.authority == candidate
        }
        // A pure preparing Start cancellation MUST carry native absence into this same SQL CAS.
        // The original claim and full original payload are reverse-proved, never adopted by phase.
        if (AndroidPreparingStartCancellation.capture(current) != null &&
            (candidate.host.commands.keys - current.host.commands.keys).any { id ->
                candidate.host.commands[id]?.ref?.operation == AndroidHostCommandOperation.StopTunnel
            }) return AndroidExactHostAdmissionReverseGate.accepts(current, candidate, fence)
        // A newly committed explicit Stop may consume stable owner-absence evidence to release
        // an old stopped recovery projection. It is a separate exact route, not a blanket reason
        // to admit a non-null topology fence on arbitrary Authority updates.
        val oldSession = current.tunnelSession
        val addedCommands = candidate.host.commands.keys - current.host.commands.keys
        val stoppedRecoveryAttempt = oldSession?.phase == AndroidTunnelSessionPhase.Stopped &&
            oldSession.runtimeApply.state == AndroidRuntimeApplyState.Failed &&
            oldSession.runtimeApply.recoveryRequired &&
            addedCommands.any { id ->
                candidate.host.commands[id]?.ref?.operation == AndroidHostCommandOperation.StopTunnel
            }
        if (stoppedRecoveryAttempt) {
            return acceptsStoppedRecovery(current, candidate, fence)
        }
        // A guarded new Start/active Stop has no consumed preparation effect yet.
        // Prove precisely that ordinary single admission by rebuilding its pure
        // production transition, not by admitting arbitrary non-null fences.
        if (fence != null && addedCommands.isNotEmpty()) {
            return AndroidExactHostAdmissionReverseGate.accepts(current, candidate, fence)
        }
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

    /** Transaction-local reverse proof for precisely one explicit owner-free Stop consumption. */
    private fun acceptsStoppedRecovery(
        current: AndroidPlatformStateAuthority,
        candidate: AndroidPlatformStateAuthority,
        fence: AndroidPlatformNativeRuntimeStableStateFence?,
    ): Boolean {
        val exactFence = fence ?: return false
        val session = current.tunnelSession ?: return false
        val lifecycle = current.host.artifactLifecycle
        val cursor = AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt)
        val additions = candidate.host.commands.keys - current.host.commands.keys
        val commandID = additions.singleOrNull() ?: return false
        val command = candidate.host.commands[commandID] ?: return false
        val beforeRuntime = session.runtimeApply
        if (
            current.host.version.generation == Long.MAX_VALUE ||
            candidate.host.version.lineage != current.host.version.lineage ||
            candidate.host.version.generation != current.host.version.generation + 1 ||
            current.corruptTunnelSnapshot != null || candidate.corruptTunnelSnapshot != null ||
            session.phase != AndroidTunnelSessionPhase.Stopped ||
            beforeRuntime.state != AndroidRuntimeApplyState.Failed ||
            !beforeRuntime.recoveryRequired || beforeRuntime.targetCoreStateVersion == null ||
            current.host.tunnelPhase != AndroidTunnelSessionPhase.Stopped ||
            lifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Stopped ||
            lifecycle.durableCursor != cursor ||
            lifecycle.operation != null || lifecycle.transitionBaseCursor != null ||
            lifecycle.prepared != null || lifecycle.desired != null || lifecycle.applied != null ||
            lifecycle.rollback != null || lifecycle.cleanupOwners.isNotEmpty() ||
            current.host.lifecycleOwnership.executionOwner != null ||
            current.host.lifecycleOwnership.reservedStop != null ||
            current.permissionRequests.isNotEmpty() || candidate.permissionRequests.isNotEmpty() ||
            current.host.commands.values.any { !it.state.terminal } ||
            current.host.effectHistories.values.flatten().any { !it.state.terminal } ||
            candidate.preferences != current.preferences ||
            candidate.dedupeFloorUnixMs != current.dedupeFloorUnixMs ||
            command.ref.logicalID != commandID ||
            command.ref.operation != AndroidHostCommandOperation.StopTunnel ||
            command.targetSession != cursor ||
            command.state != AndroidHostCommandState.Committed ||
            command.phase != AndroidHostCommandPhase.Settled ||
            command.terminalUnixMs != command.updatedUnixMs ||
            command.resultJSON != "{}" || command.error != null ||
            exactFence.observedUnixMs < cursor.updatedUnixMs ||
            exactFence.observedUnixMs > command.updatedUnixMs ||
            exactFence.state.observedOwner != null || exactFence.state.detail != null ||
            exactFence.state.lifecycle !in setOf(
                AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
                AndroidPlatformNativeRuntimeDurableLifecycle.Attached,
                AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
            )
        ) return false
        val expectedSession = session.copy(runtimeApply = beforeRuntime.copy(
            appliedCoreStateVersion = null,
            recoveryRequired = false,
        ))
        if (candidate.tunnelSession != expectedSession) return false
        // This equality also protects every old command/effect, lifecycle owner, retained artifact,
        // floor and other Host field. No history eviction, effect dispatch or extra write can hide
        // behind the native fence. The only appended history is the new terminal Stop's empty list.
        val expectedHost = current.host.copy(
            version = candidate.host.version,
            commands = current.host.commands + (commandID to command),
            effectHistories = current.host.effectHistories + (commandID to emptyList()),
        )
        return candidate.host == expectedHost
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

package app.netpilot.android

import android.content.ContentValues
import android.database.Cursor
import android.database.sqlite.SQLiteDatabase

/** SQLite implementation of the native proof ledger. The caller owns every write transaction. */
internal class AndroidPlatformNativeRuntimeProofSqliteDataAccess(
    private val database: SQLiteDatabase,
) {
    fun readRuntime(): AndroidPlatformNativeRuntimeDurableState? = guarded("runtime read") {
        database.rawQuery("SELECT * FROM native_runtime_state WHERE singleton = 1", null).use { cursor ->
            if (!cursor.moveToFirst()) return@guarded null
            val state = AndroidPlatformNativeRuntimeSqlRowCodec.decodeState(cursor.stateRow())
            if (cursor.moveToNext()) corrupt("native runtime singleton is duplicated")
            state
        }
    }

    fun readReceipt(
        key: AndroidPlatformNativeRuntimeReceiptKey,
    ): AndroidPlatformNativeRuntimeStoredReceipt? = guarded("receipt read") {
        database.rawQuery(
            """
            SELECT * FROM native_runtime_receipts
            WHERE effect_id = ? AND attempt = ? AND claim_fingerprint = ? AND kind = ?
              AND process_epoch = ? AND service_generation = ?
            """.trimIndent(),
            key.selectionArgs(),
        ).use { cursor ->
            if (!cursor.moveToFirst()) return@guarded null
            val receipt = AndroidPlatformNativeRuntimeSqlRowCodec.decodeReceipt(cursor.receiptRow())
            if (cursor.moveToNext()) corrupt("native runtime receipt key is duplicated")
            if (receipt.receipt.key != key) corrupt("native runtime receipt row differs from its key")
            receipt
        }
    }

    fun readProof(
        key: AndroidPlatformNativeRuntimeReceiptKey,
    ): AndroidPlatformNativeRuntimeProofSnapshot? = guarded("proof read") {
        val stored = readReceipt(key) ?: return@guarded null
        proofSnapshot(stored.receipt)
    }

    fun readProof(
        claim: AndroidHostCommandEffectClaim,
    ): AndroidPlatformNativeRuntimeProofSnapshot? = guarded("claim proof read") {
        val epoch = runCatching {
            AndroidPlatformNativeRuntimeProcessEpoch.fromLeaseOwner(claim.leaseOwner)
        }.getOrElse { return@guarded null }
        val fingerprint = AndroidHostCommandEffectPolicy.claimFingerprint(claim)
        database.rawQuery(
            """
            SELECT * FROM native_runtime_receipts
            WHERE effect_id = ? AND attempt = ? AND claim_fingerprint = ? AND kind = ?
              AND process_epoch = ?
            ORDER BY service_generation ASC
            """.trimIndent(),
            arrayOf(
                claim.effectID,
                claim.attempt.toString(),
                fingerprint,
                claim.kind.wireValue,
                epoch.value,
            ),
        ).use { cursor ->
            if (!cursor.moveToFirst()) return@guarded null
            val stored = AndroidPlatformNativeRuntimeSqlRowCodec.decodeReceipt(cursor.receiptRow())
            if (cursor.moveToNext()) corrupt("native runtime claim has multiple service receipts")
            proofSnapshot(stored.receipt)
        }
    }

    fun readRecoveryProof(
        authorization: AndroidPlatformNativeRuntimeRecoveryAuthorization,
        currentProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
    ): AndroidPlatformNativeRuntimeProofSnapshot? = guarded("recovery proof read") {
        val state = readRuntime() ?: return@guarded null
        if (
            state.processEpoch != currentProcessEpoch ||
            !state.stable ||
            state.observedOwner != null
        ) {
            return@guarded null
        }
        val hostAuthorizationCount = database.rawQuery(
            """
            SELECT count(*) FROM host_command_effects
            WHERE effect_id = ? AND state = 'claimed' AND attempt = ?
              AND last_proof_outcome = 'runtime_lost'
              AND last_proof_claim_fingerprint = ?
              AND last_proof_native_runtime_fence_fingerprint = ?
              AND last_proof_external_witness = ?
            """.trimIndent(),
            arrayOf(
                authorization.effectID,
                (authorization.priorAttempt + 1L).toString(),
                authorization.priorClaimFingerprint,
                authorization.priorFenceFingerprint,
                authorization.externalWitnessID,
            ),
        ).use { cursor ->
            if (!cursor.moveToFirst() || cursor.columnCount != 1) {
                corrupt("native recovery authorization query is not scalar")
            }
            cursor.getLong(0)
        }
        if (hostAuthorizationCount != 1L) return@guarded null
        database.rawQuery(
            """
            SELECT * FROM native_runtime_receipts
            WHERE effect_id = ? AND attempt = ? AND claim_fingerprint = ?
            ORDER BY kind ASC, process_epoch ASC, service_generation ASC
            """.trimIndent(),
            arrayOf(
                authorization.effectID,
                authorization.priorAttempt.toString(),
                authorization.priorClaimFingerprint,
            ),
        ).use { cursor ->
            if (!cursor.moveToFirst()) return@guarded null
            val stored = AndroidPlatformNativeRuntimeSqlRowCodec.decodeReceipt(cursor.receiptRow())
            if (cursor.moveToNext()) corrupt("native recovery authorization has multiple receipts")
            val receipt = stored.receipt
            if (
                receipt.key.processEpoch == currentProcessEpoch ||
                receipt.externalWitnessID != authorization.externalWitnessID ||
                !receipt.phase.terminal
            ) {
                return@guarded null
            }
            proofSnapshot(receipt)
        }
    }

    fun activateProcess(
        processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeActivation = guarded("process activation") {
        requireTransaction()
        require(nowUnixMs > 0) { "native process activation time must be positive" }
        val current = readRuntime()
        if (current?.processEpoch == processEpoch) {
            // ProcessRuntime composition may be rebuilt repeatedly inside one Linux process. The
            // process-scoped epoch owns its original start time; a later caller clock is not a new
            // epoch and must not rewrite or rotate this serialization fence.
            current.copy(externalWitnessID = externalWitnessID)
            return@guarded AndroidPlatformNativeRuntimeActivation(
                current,
                0,
                changed = false,
                previousState = current,
            )
        }
        current?.let { state ->
            requireMonotonicTime(state.updatedUnixMs, nowUnixMs, "native process activation")
        }
        requireAuthorityInstalled()
        val maxReceiptRevision = scalarLong(
            "SELECT COALESCE(max(resource_revision), 0) FROM native_runtime_receipts " +
                "WHERE phase IN ('registered', 'dispatching')",
        )
        val maxOpenReceiptTime = scalarLong(
            "SELECT COALESCE(max(recorded_unix_ms), 0) FROM native_runtime_receipts " +
                "WHERE phase IN ('registered', 'dispatching')",
        )
        if (nowUnixMs < maxOpenReceiptTime) {
            invalid("native process activation predates an open receipt")
        }
        val nextRevision = nextStableRevision(
            maxOf(current?.resourceRevision ?: 0L, maxReceiptRevision),
        )
        val tombstoned = terminalizeOpenReceipts(
            processEpoch = null,
            serviceGeneration = null,
            resourceRevision = nextRevision,
            nowUnixMs = nowUnixMs,
            externalWitnessID = externalWitnessID,
            detail = PROCESS_LOST_DETAIL,
        )
        val next = AndroidPlatformNativeRuntimeDurableState(
            processEpoch = processEpoch,
            processStartedUnixMs = nowUnixMs,
            serviceGeneration = null,
            lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
            resourceRevision = nextRevision,
            activeReceiptKey = null,
            observedOwner = null,
            updatedUnixMs = nowUnixMs,
            externalWitnessID = externalWitnessID,
        )
        if (current == null) {
            database.insertOrThrow(STATE_TABLE, null, next.stateValues())
        } else {
            updateExactState(current, next)
        }
        AndroidPlatformNativeRuntimeActivation(
            next,
            tombstoned,
            changed = true,
            previousState = current,
        )
    }

    fun attachService(
        identity: AndroidPlatformNativeRuntimeServiceIdentity,
        expectedRevision: Long,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeDurableState> =
        guarded("service attach") {
            requireTransaction()
            val current = readRuntime() ?: return@guarded conflict(null)
            if (
                current.processEpoch != identity.processEpoch ||
                current.resourceRevision != expectedRevision ||
                !current.stable ||
                current.lifecycle !in setOf(
                    AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
                ) ||
                identity.serviceGeneration <= (current.serviceGeneration ?: 0L)
            ) {
                return@guarded conflict(current)
            }
            requireMonotonicTime(current.updatedUnixMs, nowUnixMs, "native service attach")
            requireNoOpenReceipt()
            val next = current.copy(
                serviceGeneration = identity.serviceGeneration,
                lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Attached,
                resourceRevision = nextStableRevision(current.resourceRevision),
                activeReceiptKey = null,
                observedOwner = null,
                updatedUnixMs = nowUnixMs,
                externalWitnessID = externalWitnessID,
                detail = null,
            )
            updateExactState(current, next)
            applied(next)
        }

    fun publishForeground(
        identity: AndroidPlatformNativeRuntimeServiceIdentity,
        ready: Boolean,
        expectedRevision: Long,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeDurableState> =
        guarded("foreground publication") {
            requireTransaction()
            val current = readRuntime() ?: return@guarded conflict(null)
            if (
                current.serviceIdentity != identity ||
                current.resourceRevision != expectedRevision ||
                !current.stable ||
                current.lifecycle !in setOf(
                    AndroidPlatformNativeRuntimeDurableLifecycle.Attached,
                    AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
                )
            ) {
                return@guarded conflict(current)
            }
            val desired = if (ready) {
                AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady
            } else {
                AndroidPlatformNativeRuntimeDurableLifecycle.Attached
            }
            if (current.lifecycle == desired) return@guarded replay(current)
            requireMonotonicTime(current.updatedUnixMs, nowUnixMs, "native foreground publication")
            requireNoOpenReceipt()
            val next = current.copy(
                lifecycle = desired,
                resourceRevision = nextStableRevision(current.resourceRevision),
                observedOwner = null,
                updatedUnixMs = nowUnixMs,
                externalWitnessID = externalWitnessID,
            )
            updateExactState(current, next)
            applied(next)
        }

    fun register(
        claim: AndroidHostCommandEffectClaim,
        receipt: AndroidPlatformNativeRuntimeReceipt,
        expectedStableRevision: Long,
        recoveryAuthorization: AndroidPlatformNativeRuntimeRecoveryAuthorization? = null,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeReceiptWrite> =
        guarded("receipt registration") {
            requireTransaction()
            if (
                receipt.phase != AndroidPlatformNativeRuntimeReceiptPhase.Registered ||
                receipt.key != AndroidPlatformNativeRuntimeReceiptKey.forClaim(
                    claim,
                    receipt.key.processEpoch,
                    receipt.key.serviceGeneration,
                ) ||
                receipt.resourceRevision != expectedStableRevision ||
                expectedStableRevision % 2L != 0L ||
                receipt.origin != AndroidPlatformNativeRuntimeReceiptOrigin.ServiceDispatch ||
                receipt.recoveryAuthorizationFingerprint != recoveryAuthorization?.fingerprint() ||
                receipt.recordedUnixMs >= claim.leaseUntilUnixMs
            ) {
                invalid("native runtime registration does not bind its exact claim and stable revision")
            }
            val current = readRuntime() ?: return@guarded conflict(null)
            if (
                current.serviceIdentity != AndroidPlatformNativeRuntimeServiceIdentity(
                    receipt.key.processEpoch,
                    receipt.key.serviceGeneration,
                ) ||
                current.lifecycle != AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady ||
                current.resourceRevision != expectedStableRevision ||
                !current.stable
            ) {
                return@guarded conflict(current)
            }
            if (recoveryAuthorization != null) {
                if (
                    receipt.key.kind !in setOf(
                        AndroidHostCommandEffectKind.ReloadNativeTunnel,
                        AndroidHostCommandEffectKind.RollbackNativeTunnel,
                    ) ||
                    recoveryAuthorization.effectID != claim.effectID ||
                    claim.attempt != recoveryAuthorization.priorAttempt + 1L ||
                    readRecoveryProof(recoveryAuthorization, current.processEpoch) == null
                ) {
                    invalid("native recovery receipt is not authorized by the prior RuntimeLost proof")
                }
            }
            val existing = readStoredReceiptForClaim(
                effectID = claim.effectID,
                attempt = claim.attempt,
                claimFingerprint = receipt.key.claimFingerprint,
                kind = claim.kind,
                processEpoch = receipt.key.processEpoch,
            )
            if (existing != null) {
                val write = receiptWrite(current, existing.receipt, changed = false)
                return@guarded if (existing.receipt.key == receipt.key && existing.receipt == receipt) {
                    replay(write)
                } else {
                    conflict(current)
                }
            }
            requireExactClaim(claim)
            requireNoOpenReceipt()
            reclaimSafeTerminalReceiptsIfNeeded()
            database.insertOrThrow(
                RECEIPT_TABLE,
                null,
                AndroidPlatformNativeRuntimeSqlRowCodec.encodeReceipt(receipt).receiptValues(),
            )
            applied(receiptWrite(current, receipt, changed = true))
        }

    fun beginDispatch(
        key: AndroidPlatformNativeRuntimeReceiptKey,
        expectedEvenRevision: Long,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeReceiptWrite> =
        guarded("dispatch begin") {
            requireTransaction()
            val current = readRuntime() ?: return@guarded conflict(null)
            val stored = readReceipt(key) ?: return@guarded conflict(current)
            if (
                current.serviceIdentity != AndroidPlatformNativeRuntimeServiceIdentity(
                    key.processEpoch,
                    key.serviceGeneration,
                ) ||
                current.lifecycle != AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady ||
                current.resourceRevision != expectedEvenRevision ||
                !current.stable ||
                stored.receipt.phase != AndroidPlatformNativeRuntimeReceiptPhase.Registered ||
                stored.receipt.resourceRevision != expectedEvenRevision
            ) {
                return@guarded conflict(current)
            }
            if (!dispatchClaimStillActive(key, nowUnixMs)) {
                return@guarded conflict(current)
            }
            requireMonotonicTime(current.updatedUnixMs, nowUnixMs, "native dispatch begin")
            requireMonotonicTime(stored.receipt.recordedUnixMs, nowUnixMs, "native dispatch begin")
            val nextRevision = nextMutationRevision(expectedEvenRevision)
            val dispatching = stored.receipt.copy(
                phase = AndroidPlatformNativeRuntimeReceiptPhase.Dispatching,
                resourceRevision = nextRevision,
                recordedUnixMs = nowUnixMs,
                externalWitnessID = externalWitnessID,
                outcomeOwner = null,
                detail = null,
            )
            updateReceipt(stored, dispatching)
            val nextState = current.copy(
                resourceRevision = nextRevision,
                activeReceiptKey = key,
                updatedUnixMs = nowUnixMs,
                externalWitnessID = externalWitnessID,
            )
            updateExactState(current, nextState)
            applied(receiptWrite(nextState, dispatching, changed = true))
        }

    fun sealNotObserved(
        claim: AndroidHostCommandEffectClaim,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeProofSnapshot> =
        guarded("not-observed seal") {
            requireTransaction()
            val current = readRuntime() ?: return@guarded conflict(null)
            if (!current.stable || current.resourceRevision <= 0L) {
                return@guarded conflict(current)
            }
            requireMonotonicTime(current.updatedUnixMs, nowUnixMs, "native not-observed seal")
            val epoch = runCatching {
                AndroidPlatformNativeRuntimeProcessEpoch.fromLeaseOwner(claim.leaseOwner)
            }.getOrElse {
                invalid("native not-observed seal claim has no process-scoped lease owner")
            }
            val claimFingerprint = AndroidHostCommandEffectPolicy.claimFingerprint(claim)
            val existing = readStoredReceiptForClaim(
                effectID = claim.effectID,
                attempt = claim.attempt,
                claimFingerprint = claimFingerprint,
                kind = claim.kind,
                processEpoch = epoch,
            )
            if (existing != null) {
                val snapshot = proofSnapshot(existing.receipt)
                return@guarded if (
                    existing.receipt.origin ==
                    AndroidPlatformNativeRuntimeReceiptOrigin.SealedBeforeDispatch &&
                    snapshot != null
                ) {
                    replay(snapshot)
                } else {
                    conflict(current)
                }
            }
            requireExactRetainedClaim(claim, nowUnixMs)
            val sealedState = current.copy(
                resourceRevision = nextStableRevision(current.resourceRevision),
                updatedUnixMs = nowUnixMs,
                externalWitnessID = externalWitnessID,
            )
            val receipt = AndroidPlatformNativeRuntimeReceipt(
                key = AndroidPlatformNativeRuntimeReceiptKey(
                    effectID = claim.effectID,
                    attempt = claim.attempt,
                    claimFingerprint = claimFingerprint,
                    kind = claim.kind,
                    processEpoch = epoch,
                    serviceGeneration = 0,
                ),
                phase = AndroidPlatformNativeRuntimeReceiptPhase.NotObserved,
                origin = AndroidPlatformNativeRuntimeReceiptOrigin.SealedBeforeDispatch,
                resourceRevision = sealedState.resourceRevision,
                recordedUnixMs = nowUnixMs,
                externalWitnessID = externalWitnessID,
            )
            reclaimSafeTerminalReceiptsIfNeeded()
            database.insertOrThrow(
                RECEIPT_TABLE,
                null,
                AndroidPlatformNativeRuntimeSqlRowCodec.encodeReceipt(receipt).receiptValues(),
            )
            updateExactState(current, sealedState)
            applied(
                proofSnapshot(receipt)
                    ?: corrupt("sealed native receipt did not produce a stable commit fence"),
            )
        }

    fun sealOwnerFreeStopNotObserved(
        claim: AndroidHostCommandEffectClaim,
        ownerFreeFence: AndroidPlatformNativeRuntimeDetachedFence,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeProofSnapshot> =
        guarded("owner-free Stop not-observed seal") {
            requireTransaction()
            if (claim.kind != AndroidHostCommandEffectKind.StopNativeTunnel) {
                invalid("owner-free seal accepts only a native Stop claim")
            }
            val epoch = runCatching {
                AndroidPlatformNativeRuntimeProcessEpoch.fromLeaseOwner(claim.leaseOwner)
            }.getOrElse {
                invalid("owner-free Stop claim has no process-scoped lease owner")
            }
            val claimFingerprint = AndroidHostCommandEffectPolicy.claimFingerprint(claim)
            val existing = readStoredReceiptForClaim(
                effectID = claim.effectID,
                attempt = claim.attempt,
                claimFingerprint = claimFingerprint,
                kind = claim.kind,
                processEpoch = epoch,
            )
            if (existing != null) {
                val snapshot = proofSnapshot(existing.receipt)
                return@guarded if (
                    snapshot != null &&
                    (
                        existing.receipt.origin ==
                            AndroidPlatformNativeRuntimeReceiptOrigin.SealedBeforeDispatch ||
                            (
                                epoch != ownerFreeFence.processEpoch &&
                                    ownerFreeFence.matches(snapshot.state)
                                )
                        )
                ) {
                    replay(snapshot)
                } else {
                    conflict(readRuntime())
                }
            }
            val current = readRuntime() ?: return@guarded conflict(null)
            if (!ownerFreeFence.matches(current)) {
                return@guarded conflict(current)
            }
            requireMonotonicTime(
                current.updatedUnixMs,
                nowUnixMs,
                "owner-free Stop not-observed seal",
            )
            if (ownerFreeFence.processEpoch == epoch) {
                requireExactRetainedClaim(
                    claim = claim,
                    nowUnixMs = nowUnixMs,
                    allowActiveOwnerFreeStop = true,
                )
            } else {
                requireExactSupersededStopClaim(
                    claim = claim,
                    supersedingProcessEpoch = ownerFreeFence.processEpoch,
                    nowUnixMs = nowUnixMs,
                    allowUnknown = true,
                )
            }
            val sealedState = current.copy(
                resourceRevision = nextStableRevision(current.resourceRevision),
                updatedUnixMs = nowUnixMs,
                externalWitnessID = externalWitnessID,
            )
            val receipt = AndroidPlatformNativeRuntimeReceipt(
                key = AndroidPlatformNativeRuntimeReceiptKey(
                    effectID = claim.effectID,
                    attempt = claim.attempt,
                    claimFingerprint = claimFingerprint,
                    kind = claim.kind,
                    processEpoch = epoch,
                    serviceGeneration = 0,
                ),
                phase = AndroidPlatformNativeRuntimeReceiptPhase.NotObserved,
                origin = AndroidPlatformNativeRuntimeReceiptOrigin.SealedBeforeDispatch,
                resourceRevision = sealedState.resourceRevision,
                recordedUnixMs = nowUnixMs,
                externalWitnessID = externalWitnessID,
            )
            reclaimSafeTerminalReceiptsIfNeeded()
            database.insertOrThrow(
                RECEIPT_TABLE,
                null,
                AndroidPlatformNativeRuntimeSqlRowCodec.encodeReceipt(receipt).receiptValues(),
            )
            updateExactState(current, sealedState)
            applied(
                proofSnapshot(receipt)
                    ?: corrupt("owner-free Stop seal did not produce a stable commit fence"),
            )
        }

    fun sealSupersededProcessStopNotObserved(
        claim: AndroidHostCommandEffectClaim,
        supersedingProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
        ownerFreeFence: AndroidPlatformNativeRuntimeStableStateFence,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeProofSnapshot> =
        guarded("superseded-process Stop not-observed seal") {
            requireTransaction()
            if (claim.kind != AndroidHostCommandEffectKind.StopNativeTunnel) {
                invalid("superseded-process seal accepts only a native Stop claim")
            }
            val claimEpoch = runCatching {
                AndroidPlatformNativeRuntimeProcessEpoch.fromLeaseOwner(claim.leaseOwner)
            }.getOrElse {
                invalid("superseded-process Stop claim has no process-scoped lease owner")
            }
            if (
                claimEpoch == supersedingProcessEpoch ||
                ownerFreeFence.state.processEpoch != supersedingProcessEpoch
            ) {
                invalid("superseded-process Stop fence does not cross the exact process epoch")
            }
            if (
                ownerFreeFence.state.observedOwner != null ||
                ownerFreeFence.state.lifecycle !in setOf(
                    AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
                    AndroidPlatformNativeRuntimeDurableLifecycle.Attached,
                    AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
                )
            ) {
                invalid("superseded-process Stop fence is not owner-free")
            }
            val claimFingerprint = AndroidHostCommandEffectPolicy.claimFingerprint(claim)
            val existing = readStoredReceiptForClaim(
                effectID = claim.effectID,
                attempt = claim.attempt,
                claimFingerprint = claimFingerprint,
                kind = claim.kind,
                processEpoch = claimEpoch,
            )
            if (existing != null) {
                val snapshot = proofSnapshot(existing.receipt)
                return@guarded if (
                    existing.receipt.origin ==
                    AndroidPlatformNativeRuntimeReceiptOrigin.SealedBeforeDispatch &&
                    snapshot != null
                ) {
                    replay(snapshot)
                } else {
                    conflict(readRuntime())
                }
            }
            val current = readRuntime() ?: return@guarded conflict(null)
            if (!ownerFreeFence.matches(current)) {
                return@guarded conflict(current)
            }
            requireMonotonicTime(
                current.updatedUnixMs,
                nowUnixMs,
                "superseded-process Stop not-observed seal",
            )
            requireExactSupersededStopClaim(claim, supersedingProcessEpoch, nowUnixMs)
            val sealedState = current.copy(
                resourceRevision = nextStableRevision(current.resourceRevision),
                updatedUnixMs = nowUnixMs,
                externalWitnessID = externalWitnessID,
            )
            val receipt = AndroidPlatformNativeRuntimeReceipt(
                key = AndroidPlatformNativeRuntimeReceiptKey(
                    effectID = claim.effectID,
                    attempt = claim.attempt,
                    claimFingerprint = claimFingerprint,
                    kind = claim.kind,
                    processEpoch = claimEpoch,
                    serviceGeneration = 0,
                ),
                phase = AndroidPlatformNativeRuntimeReceiptPhase.NotObserved,
                origin = AndroidPlatformNativeRuntimeReceiptOrigin.SealedBeforeDispatch,
                resourceRevision = sealedState.resourceRevision,
                recordedUnixMs = nowUnixMs,
                externalWitnessID = externalWitnessID,
            )
            reclaimSafeTerminalReceiptsIfNeeded()
            database.insertOrThrow(
                RECEIPT_TABLE,
                null,
                AndroidPlatformNativeRuntimeSqlRowCodec.encodeReceipt(receipt).receiptValues(),
            )
            updateExactState(current, sealedState)
            applied(
                proofSnapshot(receipt)
                    ?: corrupt(
                        "superseded-process sealed receipt did not produce a stable commit fence",
                    ),
            )
        }

    fun completeDispatch(
        key: AndroidPlatformNativeRuntimeReceiptKey,
        expectedOddRevision: Long,
        terminalReceipt: AndroidPlatformNativeRuntimeReceipt,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeReceiptWrite> =
        guarded("dispatch completion") {
            requireTransaction()
            if (
                terminalReceipt.key != key || !terminalReceipt.phase.terminal ||
                terminalReceipt.resourceRevision != nextStableAfterMutation(expectedOddRevision)
            ) {
                invalid("native dispatch completion does not contain the next stable terminal receipt")
            }
            val current = readRuntime() ?: return@guarded conflict(null)
            val stored = readReceipt(key) ?: return@guarded conflict(current)
            if (stored.receipt.phase.terminal) {
                val proof = runCatching { proofSnapshot(stored.receipt) }.getOrNull()
                val write = AndroidPlatformNativeRuntimeReceiptWrite(
                    state = current,
                    receipt = stored.receipt,
                    commitFence = proof?.commitFence,
                    changed = false,
                )
                return@guarded if (stored.receipt == terminalReceipt && proof != null) {
                    replay(write)
                } else {
                    conflict(current)
                }
            }
            if (
                current.serviceIdentity != AndroidPlatformNativeRuntimeServiceIdentity(
                    key.processEpoch,
                    key.serviceGeneration,
                ) ||
                current.lifecycle != AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady ||
                current.resourceRevision != expectedOddRevision ||
                current.activeReceiptKey != key ||
                stored.receipt.phase != AndroidPlatformNativeRuntimeReceiptPhase.Dispatching ||
                stored.receipt.resourceRevision != expectedOddRevision
            ) {
                return@guarded conflict(current)
            }
            requireMonotonicTime(
                current.updatedUnixMs,
                terminalReceipt.recordedUnixMs,
                "native dispatch completion",
            )
            requireMonotonicTime(
                stored.receipt.recordedUnixMs,
                terminalReceipt.recordedUnixMs,
                "native dispatch completion",
            )
            updateReceipt(stored, terminalReceipt)
            val retired = terminalReceipt.phase in setOf(
                AndroidPlatformNativeRuntimeReceiptPhase.Unknown,
                AndroidPlatformNativeRuntimeReceiptPhase.RuntimeLost,
            )
            val nextState = current.copy(
                lifecycle = if (retired) {
                    AndroidPlatformNativeRuntimeDurableLifecycle.Retired
                } else {
                    AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady
                },
                resourceRevision = terminalReceipt.resourceRevision,
                activeReceiptKey = null,
                observedOwner = terminalReceipt.outcomeOwner.takeUnless { retired },
                updatedUnixMs = terminalReceipt.recordedUnixMs,
                externalWitnessID = terminalReceipt.externalWitnessID,
                detail = terminalReceipt.detail.takeIf { retired },
            )
            updateExactState(current, nextState)
            applied(receiptWrite(nextState, terminalReceipt, changed = true))
        }

    fun retireService(
        identity: AndroidPlatformNativeRuntimeServiceIdentity,
        expectedRevision: Long,
        nowUnixMs: Long,
        externalWitnessID: String,
        detail: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeDurableState> =
        guarded("service retirement") {
            requireTransaction()
            val current = readRuntime() ?: return@guarded conflict(null)
            if (
                current.serviceIdentity != identity ||
                current.resourceRevision != expectedRevision ||
                current.lifecycle !in setOf(
                    AndroidPlatformNativeRuntimeDurableLifecycle.Attached,
                    AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
                )
            ) {
                return@guarded conflict(current)
            }
            requireMonotonicTime(current.updatedUnixMs, nowUnixMs, "native service retirement")
            val nextRevision = nextStableRevision(current.resourceRevision)
            terminalizeOpenReceipts(
                processEpoch = identity.processEpoch,
                serviceGeneration = identity.serviceGeneration,
                resourceRevision = nextRevision,
                nowUnixMs = nowUnixMs,
                externalWitnessID = externalWitnessID,
                detail = detail,
            )
            val next = current.copy(
                lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Retired,
                resourceRevision = nextRevision,
                activeReceiptKey = null,
                observedOwner = null,
                updatedUnixMs = nowUnixMs,
                externalWitnessID = externalWitnessID,
                detail = detail,
            )
            updateExactState(current, next)
            applied(next)
        }

    fun confirmRetiredResourcesAbandoned(
        identity: AndroidPlatformNativeRuntimeServiceIdentity,
        expectedRevision: Long,
        nowUnixMs: Long,
        externalWitnessID: String,
    ): AndroidPlatformNativeRuntimeStoreWriteResult<AndroidPlatformNativeRuntimeDurableState> =
        guarded("retired resource abandonment confirmation") {
            requireTransaction()
            val current = readRuntime() ?: return@guarded conflict(null)
            if (
                current.serviceIdentity != identity ||
                current.resourceRevision != expectedRevision ||
                !current.stable ||
                current.lifecycle != AndroidPlatformNativeRuntimeDurableLifecycle.Retired ||
                current.activeReceiptKey != null ||
                current.observedOwner != null
            ) {
                return@guarded conflict(current)
            }
            requireMonotonicTime(
                current.updatedUnixMs,
                nowUnixMs,
                "retired resource abandonment confirmation",
            )
            requireNoOpenReceipt()
            val next = current.copy(
                serviceGeneration = null,
                lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
                resourceRevision = nextStableRevision(current.resourceRevision),
                activeReceiptKey = null,
                observedOwner = null,
                updatedUnixMs = nowUnixMs,
                externalWitnessID = externalWitnessID,
                detail = null,
            )
            updateExactState(current, next)
            applied(next)
        }

    fun matchesFence(fence: AndroidPlatformNativeRuntimeCommitFence): Boolean =
        guarded("commit fence validation") {
            readProof(fence.receiptKey)?.matches(fence) == true
        }

    fun matchesDetachedFence(fence: AndroidPlatformNativeRuntimeDetachedFence): Boolean =
        guarded("detached runtime fence validation") {
            readRuntime()?.let(fence::matches) == true
        }

    fun matchesStableStateFence(
        fence: AndroidPlatformNativeRuntimeStableStateFence,
    ): Boolean = guarded("stable runtime topology fence validation") {
        readRuntime()?.let(fence::matches) == true
    }

    fun pruneTerminalReceipts(updatedBeforeUnixMs: Long): Int = guarded("receipt GC") {
        requireTransaction()
        require(updatedBeforeUnixMs > 0) { "native receipt GC cutoff must be positive" }
        pruneTerminalReceiptsInternal(updatedBeforeUnixMs)
    }

    private fun proofSnapshot(
        receipt: AndroidPlatformNativeRuntimeReceipt,
    ): AndroidPlatformNativeRuntimeProofSnapshot? {
        if (!receipt.phase.terminal) return null
        val state = readRuntime()
            ?: corrupt("terminal native receipt exists without a runtime serialization fence")
        if (!state.stable || state.updatedUnixMs < receipt.recordedUnixMs) {
            return null
        }
        val fence = AndroidPlatformNativeRuntimeCommitFence(
            receiptKey = receipt.key,
            receiptPhase = receipt.phase,
            receiptRecordedUnixMs = receipt.recordedUnixMs,
            processEpoch = state.processEpoch,
            serviceGeneration = state.serviceGeneration,
            runtimeLifecycle = state.lifecycle,
            resourceRevision = state.resourceRevision,
            runtimeUpdatedUnixMs = state.updatedUnixMs,
            externalWitnessID = receipt.externalWitnessID,
        )
        return AndroidPlatformNativeRuntimeProofSnapshot(state, receipt, fence)
    }

    private fun requireExactClaim(claim: AndroidHostCommandEffectClaim) {
        val authority = AndroidPlatformStateAuthoritySqliteDataAccess(database).readAuthority()
            ?: invalid("native runtime receipt cannot bind an uninstalled Host authority")
        val matches = authority.host.effectHistories.values.flatten().filter { effect ->
            effect.effectID == claim.effectID
        }
        if (matches.size != 1 || !matches.single().matchesClaim(claim)) {
            invalid("native runtime receipt claim differs from durable Host authority")
        }
    }

    private fun requireExactRetainedClaim(
        claim: AndroidHostCommandEffectClaim,
        nowUnixMs: Long,
        allowActiveOwnerFreeStop: Boolean = false,
    ) {
        val authority = AndroidPlatformStateAuthoritySqliteDataAccess(database).readAuthority()
            ?: invalid("native not-observed seal cannot bind an uninstalled Host authority")
        val matches = authority.host.effectHistories.values.flatten().filter { effect ->
            effect.effectID == claim.effectID
        }
        val effect = matches.singleOrNull()
            ?: invalid("native not-observed seal does not name one retained Host effect")
        if (
            !effect.matchesClaimShape(claim) ||
            effect.state !in setOf(
                AndroidHostCommandEffectState.Claimed,
                AndroidHostCommandEffectState.Unknown,
            ) ||
            (effect.state == AndroidHostCommandEffectState.Claimed &&
                requireNotNull(effect.leaseUntilUnixMs) > nowUnixMs &&
                !allowActiveOwnerFreeStop)
        ) {
            invalid("native not-observed seal claim is active, stale, or structurally different")
        }
        if (
            allowActiveOwnerFreeStop &&
            effect.kind != AndroidHostCommandEffectKind.StopNativeTunnel
        ) {
            invalid("owner-free active-claim seal is not a native Stop")
        }
    }

    private fun requireExactSupersededStopClaim(
        claim: AndroidHostCommandEffectClaim,
        supersedingProcessEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
        nowUnixMs: Long,
        allowUnknown: Boolean = false,
    ) {
        val authority = AndroidPlatformStateAuthoritySqliteDataAccess(database).readAuthority()
            ?: invalid("superseded-process seal cannot bind an uninstalled Host authority")
        val effect = authority.host.effectHistories.values
            .flatten()
            .singleOrNull { candidate -> candidate.effectID == claim.effectID }
            ?: invalid("superseded-process Stop does not name one retained Host effect")
        val claimEpoch = runCatching {
            AndroidPlatformNativeRuntimeProcessEpoch.fromLeaseOwner(claim.leaseOwner)
        }.getOrElse {
            invalid("superseded-process Stop claim has no process-scoped lease owner")
        }
        if (
            !effect.matchesClaimShape(claim) ||
            effect.kind != AndroidHostCommandEffectKind.StopNativeTunnel ||
            !(effect.state == AndroidHostCommandEffectState.Claimed &&
                nowUnixMs < requireNotNull(effect.leaseUntilUnixMs) ||
                allowUnknown && effect.state == AndroidHostCommandEffectState.Unknown) ||
            claimEpoch == supersedingProcessEpoch
        ) {
            invalid("superseded-process Stop claim is expired, stale, or structurally different")
        }
    }

    private fun AndroidHostCommandEffect.matchesClaim(claim: AndroidHostCommandEffectClaim): Boolean =
        state == AndroidHostCommandEffectState.Claimed && matchesClaimShape(claim)

    private fun AndroidHostCommandEffect.matchesClaimShape(
        claim: AndroidHostCommandEffectClaim,
    ): Boolean =
        effectID == claim.effectID && ordinal == claim.ordinal && commandRef == claim.commandRef &&
            kind == claim.kind && attempt == claim.attempt && leaseOwner == claim.leaseOwner &&
            leaseUntilUnixMs == claim.leaseUntilUnixMs && targetSession == claim.targetSession &&
            desiredSession == claim.desiredSession && desiredArtifact == claim.desiredArtifact &&
            appliedArtifact == claim.appliedArtifact && cleanupTarget == claim.cleanupTarget

    private fun readStoredReceiptForClaim(
        effectID: String,
        attempt: Long,
        claimFingerprint: String,
        kind: AndroidHostCommandEffectKind,
        processEpoch: AndroidPlatformNativeRuntimeProcessEpoch,
    ): AndroidPlatformNativeRuntimeStoredReceipt? = database.rawQuery(
        """
        SELECT * FROM native_runtime_receipts
        WHERE effect_id = ? AND attempt = ? AND claim_fingerprint = ? AND kind = ?
          AND process_epoch = ?
        ORDER BY service_generation ASC
        """.trimIndent(),
        arrayOf(
            effectID,
            attempt.toString(),
            claimFingerprint,
            kind.wireValue,
            processEpoch.value,
        ),
    ).use { cursor ->
        if (!cursor.moveToFirst()) return@use null
        val stored = AndroidPlatformNativeRuntimeSqlRowCodec.decodeReceipt(cursor.receiptRow())
        if (cursor.moveToNext()) corrupt("native runtime claim has duplicate receipts")
        stored
    }

    private fun terminalizeOpenReceipts(
        processEpoch: AndroidPlatformNativeRuntimeProcessEpoch?,
        serviceGeneration: Long?,
        resourceRevision: Long,
        nowUnixMs: Long,
        externalWitnessID: String,
        detail: String,
    ): Int {
        val where = buildString {
            append("phase IN ('registered', 'dispatching')")
            if (processEpoch != null) append(" AND process_epoch = ?")
            if (serviceGeneration != null) append(" AND service_generation = ?")
        }
        val args = buildList {
            processEpoch?.let { add(it.value) }
            serviceGeneration?.let { add(it.toString()) }
        }.toTypedArray()
        val values = ContentValues().apply {
            put("phase", AndroidPlatformNativeRuntimeReceiptPhase.RuntimeLost.wireValue)
            put("resource_revision", resourceRevision)
            put("recorded_unix_ms", nowUnixMs)
            put("external_witness_id", externalWitnessID)
            clearOwner("outcome")
            put("detail", detail)
        }
        return database.update(RECEIPT_TABLE, values, where, args)
    }

    private fun updateReceipt(
        stored: AndroidPlatformNativeRuntimeStoredReceipt,
        next: AndroidPlatformNativeRuntimeReceipt,
    ) {
        val changed = database.update(
            RECEIPT_TABLE,
            AndroidPlatformNativeRuntimeSqlRowCodec
                .encodeReceipt(next, stored.registeredUnixMs)
                .receiptValues(),
            RECEIPT_KEY_WHERE,
            stored.receipt.key.selectionArgs(),
        )
        if (changed != 1) corrupt("native runtime receipt CAS did not update one exact row")
    }

    private fun updateExactState(
        expected: AndroidPlatformNativeRuntimeDurableState,
        next: AndroidPlatformNativeRuntimeDurableState,
    ) {
        val changed = database.update(
            STATE_TABLE,
            next.stateValues(),
            "singleton = 1 AND process_epoch = ? AND resource_revision = ? AND updated_unix_ms = ?",
            arrayOf(
                expected.processEpoch.value,
                expected.resourceRevision.toString(),
                expected.updatedUnixMs.toString(),
            ),
        )
        if (changed != 1) corrupt("native runtime state CAS did not update one exact row")
    }

    private fun requireNoOpenReceipt() {
        if (
            scalarLong(
                "SELECT count(*) FROM native_runtime_receipts " +
                    "WHERE phase IN ('registered', 'dispatching')",
            ) != 0L
        ) {
            invalid("native runtime already owns an open receipt")
        }
    }

    private fun reclaimSafeTerminalReceiptsIfNeeded() {
        if (scalarLong("SELECT count(*) FROM native_runtime_receipts") >= RECEIPT_CAPACITY) {
            pruneTerminalReceiptsInternal(Long.MAX_VALUE)
            if (scalarLong("SELECT count(*) FROM native_runtime_receipts") >= RECEIPT_CAPACITY) {
                invalid("native runtime receipt capacity is exhausted by retained evidence")
            }
        }
    }

    private fun dispatchClaimStillActive(
        key: AndroidPlatformNativeRuntimeReceiptKey,
        nowUnixMs: Long,
    ): Boolean = database.rawQuery(
        """
        SELECT count(*) FROM host_command_effects
        WHERE effect_id = ? AND kind = ? AND attempt = ? AND state = 'claimed'
          AND lease_owner = ? AND lease_until_unix_ms > ?
        """.trimIndent(),
        arrayOf(
            key.effectID,
            key.kind.wireValue,
            key.attempt.toString(),
            key.processEpoch.leaseOwner(),
            nowUnixMs.toString(),
        ),
    ).use { cursor ->
        if (!cursor.moveToFirst() || cursor.columnCount != 1) {
            corrupt("native dispatch claim query is not scalar")
        }
        val count = cursor.getLong(0)
        if (cursor.moveToNext()) corrupt("native dispatch claim query returned duplicate rows")
        count == 1L
    }

    private fun pruneTerminalReceiptsInternal(updatedBeforeUnixMs: Long): Int = database.delete(
        RECEIPT_TABLE,
        """
        phase NOT IN ('registered', 'dispatching') AND recorded_unix_ms < ? AND NOT EXISTS (
            SELECT 1 FROM host_command_effects AS effect
            WHERE effect.effect_id = native_runtime_receipts.effect_id
              AND effect.state IN ('ready', 'claimed', 'unknown')
              AND (
                  effect.attempt = native_runtime_receipts.attempt OR
                  effect.last_proof_claim_fingerprint =
                      native_runtime_receipts.claim_fingerprint
              )
        )
        """.trimIndent(),
        arrayOf(updatedBeforeUnixMs.toString()),
    )

    private fun requireAuthorityInstalled() {
        if (scalarLong("SELECT count(*) FROM platform_meta WHERE singleton = 1") != 1L) {
            invalid("native runtime process cannot activate before Host authority installation")
        }
    }

    private fun Cursor.stateRow() = AndroidPlatformNativeRuntimeSqlStateRow(
        processEpoch = requiredString("process_epoch"),
        processStartedUnixMs = requiredLong("process_started_unix_ms"),
        serviceGeneration = nullableLong("service_generation"),
        lifecycle = requiredString("lifecycle"),
        resourceRevision = requiredLong("resource_revision"),
        activeEffectID = nullableString("active_effect_id"),
        activeAttempt = nullableLong("active_attempt"),
        activeClaimFingerprint = nullableString("active_claim_fingerprint"),
        activeKind = nullableString("active_kind"),
        activeProcessEpoch = nullableString("active_process_epoch"),
        activeServiceGeneration = nullableLong("active_service_generation"),
        observedOwner = ownerColumns("observed"),
        updatedUnixMs = requiredLong("updated_unix_ms"),
        externalWitnessID = requiredString("external_witness_id"),
        detail = nullableString("detail"),
    )

    private fun Cursor.receiptRow() = AndroidPlatformNativeRuntimeSqlReceiptRow(
        effectID = requiredString("effect_id"),
        attempt = requiredLong("attempt"),
        claimFingerprint = requiredString("claim_fingerprint"),
        kind = requiredString("kind"),
        processEpoch = requiredString("process_epoch"),
        serviceGeneration = requiredLong("service_generation"),
        origin = requiredString("origin"),
        phase = requiredString("phase"),
        resourceRevision = requiredLong("resource_revision"),
        registeredUnixMs = requiredLong("registered_unix_ms"),
        recordedUnixMs = requiredLong("recorded_unix_ms"),
        externalWitnessID = requiredString("external_witness_id"),
        recoveryAuthorizationFingerprint = nullableString("recovery_authorization_fingerprint"),
        outcomeOwner = ownerColumns("outcome"),
        detail = nullableString("detail"),
    )

    private fun Cursor.ownerColumns(prefix: String) = AndroidPlatformNativeRuntimeSqlOwnerColumns(
        token = nullableString("${prefix}_token"),
        generation = nullableLong("${prefix}_generation"),
        revision = nullableLong("${prefix}_revision"),
        updatedUnixMs = nullableLong("${prefix}_updated_unix_ms"),
        artifactSHA256 = nullableString("${prefix}_artifact_sha256"),
        artifactSizeBytes = nullableLong("${prefix}_artifact_size_bytes"),
        sourceLineage = nullableString("${prefix}_source_lineage"),
        sourceGeneration = nullableLong("${prefix}_source_generation"),
        smartRouting = nullableBoolean("${prefix}_smart_routing"),
    )

    private fun AndroidPlatformNativeRuntimeDurableState.stateValues() =
        AndroidPlatformNativeRuntimeSqlRowCodec.encodeState(this).let { row ->
            ContentValues().apply {
                put("singleton", 1)
                put("process_epoch", row.processEpoch)
                put("process_started_unix_ms", row.processStartedUnixMs)
                putNullable("service_generation", row.serviceGeneration)
                put("lifecycle", row.lifecycle)
                put("resource_revision", row.resourceRevision)
                putNullable("active_effect_id", row.activeEffectID)
                putNullable("active_attempt", row.activeAttempt)
                putNullable("active_claim_fingerprint", row.activeClaimFingerprint)
                putNullable("active_kind", row.activeKind)
                putNullable("active_process_epoch", row.activeProcessEpoch)
                putNullable("active_service_generation", row.activeServiceGeneration)
                putOwner("observed", row.observedOwner)
                put("updated_unix_ms", row.updatedUnixMs)
                put("external_witness_id", row.externalWitnessID)
                putNullable("detail", row.detail)
            }
        }

    private fun AndroidPlatformNativeRuntimeSqlReceiptRow.receiptValues() = ContentValues().apply {
        put("authority_singleton", 1)
        put("effect_id", effectID)
        put("attempt", attempt)
        put("claim_fingerprint", claimFingerprint)
        put("kind", kind)
        put("process_epoch", processEpoch)
        put("service_generation", serviceGeneration)
        put("origin", origin)
        put("phase", phase)
        put("resource_revision", resourceRevision)
        put("registered_unix_ms", registeredUnixMs)
        put("recorded_unix_ms", recordedUnixMs)
        put("external_witness_id", externalWitnessID)
        putNullable("recovery_authorization_fingerprint", recoveryAuthorizationFingerprint)
        putOwner("outcome", outcomeOwner)
        putNullable("detail", detail)
    }

    private fun ContentValues.putOwner(
        prefix: String,
        owner: AndroidPlatformNativeRuntimeSqlOwnerColumns,
    ) {
        putNullable("${prefix}_token", owner.token)
        putNullable("${prefix}_generation", owner.generation)
        putNullable("${prefix}_revision", owner.revision)
        putNullable("${prefix}_updated_unix_ms", owner.updatedUnixMs)
        putNullable("${prefix}_artifact_sha256", owner.artifactSHA256)
        putNullable("${prefix}_artifact_size_bytes", owner.artifactSizeBytes)
        putNullable("${prefix}_source_lineage", owner.sourceLineage)
        putNullable("${prefix}_source_generation", owner.sourceGeneration)
        putNullable("${prefix}_smart_routing", owner.smartRouting?.sqlite())
    }

    private fun ContentValues.clearOwner(prefix: String) {
        listOf(
            "token",
            "generation",
            "revision",
            "updated_unix_ms",
            "artifact_sha256",
            "artifact_size_bytes",
            "source_lineage",
            "source_generation",
            "smart_routing",
        ).forEach { suffix -> putNull("${prefix}_$suffix") }
    }

    private fun receiptWrite(
        state: AndroidPlatformNativeRuntimeDurableState,
        receipt: AndroidPlatformNativeRuntimeReceipt,
        changed: Boolean,
    ): AndroidPlatformNativeRuntimeReceiptWrite {
        val fence = if (receipt.phase.terminal) {
            proofSnapshot(receipt)?.commitFence
                ?: corrupt("terminal native receipt has no stable commit fence")
        } else {
            null
        }
        return AndroidPlatformNativeRuntimeReceiptWrite(state, receipt, fence, changed)
    }

    private fun nextStableRevision(current: Long): Long {
        val delta = if (current % 2L == 0L) 2L else 1L
        if (current < 0 || current > Long.MAX_VALUE - delta) {
            invalid("native runtime stable revision is exhausted")
        }
        return current + delta
    }

    private fun nextMutationRevision(current: Long): Long {
        if (current < 0 || current % 2L != 0L || current == Long.MAX_VALUE) {
            invalid("native runtime mutation revision is invalid or exhausted")
        }
        return current + 1L
    }

    private fun nextStableAfterMutation(current: Long): Long {
        if (current <= 0 || current % 2L != 1L || current == Long.MAX_VALUE) {
            invalid("native runtime dispatch revision is invalid or exhausted")
        }
        return current + 1L
    }

    private fun requireMonotonicTime(previous: Long, next: Long, operation: String) {
        if (next < previous || next <= 0) invalid("$operation time moved backwards")
    }

    private fun AndroidPlatformNativeRuntimeReceiptKey.selectionArgs(): Array<String> = arrayOf(
        effectID,
        attempt.toString(),
        claimFingerprint,
        kind.wireValue,
        processEpoch.value,
        serviceGeneration.toString(),
    )

    private fun Cursor.requiredString(name: String): String =
        nullableString(name) ?: corrupt("native runtime SQL $name is NULL")

    private fun Cursor.requiredLong(name: String): Long =
        nullableLong(name) ?: corrupt("native runtime SQL $name is NULL")

    private fun Cursor.nullableString(name: String): String? =
        getColumnIndexOrThrow(name).let { index -> if (isNull(index)) null else getString(index) }

    private fun Cursor.nullableLong(name: String): Long? =
        getColumnIndexOrThrow(name).let { index -> if (isNull(index)) null else getLong(index) }

    private fun Cursor.nullableBoolean(name: String): Boolean? =
        getColumnIndexOrThrow(name).let { index ->
            if (isNull(index)) null else when (val value = getInt(index)) {
                0 -> false
                1 -> true
                else -> corrupt("native runtime SQL $name is not boolean: $value")
            }
        }

    private fun ContentValues.putNullable(name: String, value: String?) {
        if (value == null) putNull(name) else put(name, value)
    }

    private fun ContentValues.putNullable(name: String, value: Long?) {
        if (value == null) putNull(name) else put(name, value)
    }

    private fun ContentValues.putNullable(name: String, value: Int?) {
        if (value == null) putNull(name) else put(name, value)
    }

    private fun Boolean.sqlite(): Int = if (this) 1 else 0

    private fun scalarLong(sql: String): Long = database.rawQuery(sql, null).use { cursor ->
        if (!cursor.moveToFirst() || cursor.columnCount != 1) corrupt("native runtime scalar query failed")
        cursor.getLong(0)
    }

    private fun requireTransaction() {
        if (!database.inTransaction()) invalid("native runtime SQL mutation requires a transaction")
    }

    private inline fun <Value> guarded(operation: String, block: () -> Value): Value = try {
        block()
    } catch (error: AndroidPlatformStateStoreException) {
        throw error
    } catch (error: AndroidPlatformNativeRuntimeSqliteDataAccessException) {
        throw error
    } catch (error: AndroidPlatformNativeRuntimeSqlRowsException) {
        throw AndroidPlatformStateStoreCorruptException(
            "native runtime SQLite $operation decoded invalid rows",
            error,
        )
    } catch (error: IllegalArgumentException) {
        throw AndroidPlatformNativeRuntimeSqliteDataAccessException(
            "native runtime SQLite $operation rejected invalid input",
            error,
        )
    }

    private fun invalid(message: String): Nothing =
        throw AndroidPlatformNativeRuntimeSqliteDataAccessException(message)

    private fun corrupt(message: String): Nothing =
        throw AndroidPlatformStateStoreCorruptException(message)

    private fun <Value> applied(value: Value) =
        AndroidPlatformNativeRuntimeStoreWriteResult.Applied(value)

    private fun <Value> replay(value: Value) =
        AndroidPlatformNativeRuntimeStoreWriteResult.Replay(value)

    private fun conflict(current: AndroidPlatformNativeRuntimeDurableState?) =
        AndroidPlatformNativeRuntimeStoreWriteResult.Conflict(current)

    private companion object {
        const val STATE_TABLE = "native_runtime_state"
        const val RECEIPT_TABLE = "native_runtime_receipts"
        const val RECEIPT_CAPACITY = 4096L
        const val PROCESS_LOST_DETAIL = "native runtime process epoch was replaced before settlement"
        const val RECEIPT_KEY_WHERE =
            "effect_id = ? AND attempt = ? AND claim_fingerprint = ? AND kind = ? AND " +
                "process_epoch = ? AND service_generation = ?"
    }
}

internal class AndroidPlatformNativeRuntimeSqliteDataAccessException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

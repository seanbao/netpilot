package app.netpilot.android

/** Flat SQL projection kept separate from Android Cursor/ContentValues APIs for direct JVM tests. */
internal data class AndroidPlatformNativeRuntimeSqlOwnerColumns(
    val token: String?,
    val generation: Long?,
    val revision: Long?,
    val updatedUnixMs: Long?,
    val artifactSHA256: String?,
    val artifactSizeBytes: Long?,
    val sourceLineage: String?,
    val sourceGeneration: Long?,
    val smartRouting: Boolean?,
)

internal data class AndroidPlatformNativeRuntimeSqlStateRow(
    val processEpoch: String,
    val processStartedUnixMs: Long,
    val serviceGeneration: Long?,
    val lifecycle: String,
    val resourceRevision: Long,
    val activeEffectID: String?,
    val activeAttempt: Long?,
    val activeClaimFingerprint: String?,
    val activeKind: String?,
    val activeProcessEpoch: String?,
    val activeServiceGeneration: Long?,
    val observedOwner: AndroidPlatformNativeRuntimeSqlOwnerColumns,
    val updatedUnixMs: Long,
    val externalWitnessID: String,
    val detail: String?,
)

internal data class AndroidPlatformNativeRuntimeSqlReceiptRow(
    val effectID: String,
    val attempt: Long,
    val claimFingerprint: String,
    val kind: String,
    val processEpoch: String,
    val serviceGeneration: Long,
    val origin: String,
    val phase: String,
    val resourceRevision: Long,
    val registeredUnixMs: Long,
    val recordedUnixMs: Long,
    val externalWitnessID: String,
    val recoveryAuthorizationFingerprint: String?,
    val outcomeOwner: AndroidPlatformNativeRuntimeSqlOwnerColumns,
    val detail: String?,
)

internal data class AndroidPlatformNativeRuntimeStoredReceipt(
    val receipt: AndroidPlatformNativeRuntimeReceipt,
    val registeredUnixMs: Long,
) {
    init {
        require(registeredUnixMs > 0 && registeredUnixMs <= receipt.recordedUnixMs) {
            "native runtime receipt registration time is invalid"
        }
    }
}

internal object AndroidPlatformNativeRuntimeSqlRowCodec {
    fun encodeState(
        state: AndroidPlatformNativeRuntimeDurableState,
    ): AndroidPlatformNativeRuntimeSqlStateRow = AndroidPlatformNativeRuntimeSqlStateRow(
        processEpoch = state.processEpoch.value,
        processStartedUnixMs = state.processStartedUnixMs,
        serviceGeneration = state.serviceGeneration,
        lifecycle = state.lifecycle.wireValue,
        resourceRevision = state.resourceRevision,
        activeEffectID = state.activeReceiptKey?.effectID,
        activeAttempt = state.activeReceiptKey?.attempt,
        activeClaimFingerprint = state.activeReceiptKey?.claimFingerprint,
        activeKind = state.activeReceiptKey?.kind?.wireValue,
        activeProcessEpoch = state.activeReceiptKey?.processEpoch?.value,
        activeServiceGeneration = state.activeReceiptKey?.serviceGeneration,
        observedOwner = encodeOwner(state.observedOwner),
        updatedUnixMs = state.updatedUnixMs,
        externalWitnessID = state.externalWitnessID,
        detail = state.detail,
    )

    fun decodeState(
        row: AndroidPlatformNativeRuntimeSqlStateRow,
    ): AndroidPlatformNativeRuntimeDurableState {
        val processEpoch = AndroidPlatformNativeRuntimeProcessEpoch(row.processEpoch)
        val activeValues = listOf(
            row.activeEffectID,
            row.activeAttempt,
            row.activeClaimFingerprint,
            row.activeKind,
            row.activeProcessEpoch,
            row.activeServiceGeneration,
        )
        val active = when (activeValues.count { it != null }) {
            0 -> null
            activeValues.size -> AndroidPlatformNativeRuntimeReceiptKey(
                effectID = requireNotNull(row.activeEffectID),
                attempt = requireNotNull(row.activeAttempt),
                claimFingerprint = requireNotNull(row.activeClaimFingerprint),
                kind = nativeKind(requireNotNull(row.activeKind)),
                processEpoch = AndroidPlatformNativeRuntimeProcessEpoch(
                    requireNotNull(row.activeProcessEpoch),
                ),
                serviceGeneration = requireNotNull(row.activeServiceGeneration),
            )
            else -> throw AndroidPlatformNativeRuntimeSqlRowsException(
                "native runtime SQL state contains a partial active receipt key",
            )
        }
        return decodeProtect("state") {
            AndroidPlatformNativeRuntimeDurableState(
                processEpoch = processEpoch,
                processStartedUnixMs = row.processStartedUnixMs,
                serviceGeneration = row.serviceGeneration,
                lifecycle = durableLifecycle(row.lifecycle),
                resourceRevision = row.resourceRevision,
                activeReceiptKey = active,
                observedOwner = decodeOwner(row.observedOwner),
                updatedUnixMs = row.updatedUnixMs,
                externalWitnessID = row.externalWitnessID,
                detail = row.detail,
            )
        }
    }

    fun encodeReceipt(
        receipt: AndroidPlatformNativeRuntimeReceipt,
        registeredUnixMs: Long = receipt.recordedUnixMs,
    ): AndroidPlatformNativeRuntimeSqlReceiptRow {
        AndroidPlatformNativeRuntimeStoredReceipt(receipt, registeredUnixMs)
        return AndroidPlatformNativeRuntimeSqlReceiptRow(
            effectID = receipt.key.effectID,
            attempt = receipt.key.attempt,
            claimFingerprint = receipt.key.claimFingerprint,
            kind = receipt.key.kind.wireValue,
            processEpoch = receipt.key.processEpoch.value,
            serviceGeneration = receipt.key.serviceGeneration,
            origin = receipt.origin.wireValue,
            phase = receipt.phase.wireValue,
            resourceRevision = receipt.resourceRevision,
            registeredUnixMs = registeredUnixMs,
            recordedUnixMs = receipt.recordedUnixMs,
            externalWitnessID = receipt.externalWitnessID,
            recoveryAuthorizationFingerprint = receipt.recoveryAuthorizationFingerprint,
            outcomeOwner = encodeOwner(receipt.outcomeOwner),
            detail = receipt.detail,
        )
    }

    fun decodeReceipt(
        row: AndroidPlatformNativeRuntimeSqlReceiptRow,
    ): AndroidPlatformNativeRuntimeStoredReceipt = decodeProtect("receipt") {
        AndroidPlatformNativeRuntimeStoredReceipt(
            receipt = AndroidPlatformNativeRuntimeReceipt(
                key = AndroidPlatformNativeRuntimeReceiptKey(
                    effectID = row.effectID,
                    attempt = row.attempt,
                    claimFingerprint = row.claimFingerprint,
                    kind = nativeKind(row.kind),
                    processEpoch = AndroidPlatformNativeRuntimeProcessEpoch(row.processEpoch),
                    serviceGeneration = row.serviceGeneration,
                ),
                phase = receiptPhase(row.phase),
                origin = receiptOrigin(row.origin),
                resourceRevision = row.resourceRevision,
                recordedUnixMs = row.recordedUnixMs,
                externalWitnessID = row.externalWitnessID,
                outcomeOwner = decodeOwner(row.outcomeOwner),
                detail = row.detail,
                recoveryAuthorizationFingerprint = row.recoveryAuthorizationFingerprint,
            ),
            registeredUnixMs = row.registeredUnixMs,
        )
    }

    private fun encodeOwner(owner: AndroidTunnelArtifactOwner?) =
        AndroidPlatformNativeRuntimeSqlOwnerColumns(
            token = owner?.sessionCursor?.ref?.token,
            generation = owner?.sessionCursor?.ref?.generation,
            revision = owner?.sessionCursor?.revision,
            updatedUnixMs = owner?.sessionCursor?.updatedUnixMs,
            artifactSHA256 = owner?.artifact?.sha256,
            artifactSizeBytes = owner?.artifact?.sizeBytes,
            sourceLineage = owner?.artifact?.sourceStateVersion?.lineage,
            sourceGeneration = owner?.artifact?.sourceStateVersion?.generation,
            smartRouting = owner?.artifact?.smartRouting,
        )

    private fun decodeOwner(
        columns: AndroidPlatformNativeRuntimeSqlOwnerColumns,
    ): AndroidTunnelArtifactOwner? {
        val values = listOf(
            columns.token,
            columns.generation,
            columns.revision,
            columns.updatedUnixMs,
            columns.artifactSHA256,
            columns.artifactSizeBytes,
            columns.sourceLineage,
            columns.sourceGeneration,
            columns.smartRouting,
        )
        if (values.all { it == null }) return null
        if (values.any { it == null }) {
            throw AndroidPlatformNativeRuntimeSqlRowsException(
                "native runtime SQL owner columns are partial",
            )
        }
        return decodeProtect("owner") {
            AndroidTunnelArtifactOwner(
                sessionCursor = AndroidTunnelSessionCursor(
                    ref = AndroidTunnelSessionRef(
                        requireNotNull(columns.token),
                        requireNotNull(columns.generation),
                    ),
                    revision = requireNotNull(columns.revision),
                    updatedUnixMs = requireNotNull(columns.updatedUnixMs),
                ),
                artifact = AndroidTunnelArtifactDescriptor(
                    content = AndroidTunnelArtifactContentIdentity(
                        requireNotNull(columns.artifactSHA256),
                        requireNotNull(columns.artifactSizeBytes),
                    ),
                    provenance = AndroidTunnelArtifactProvenance(
                        sourceStateVersion = AndroidCoreStateVersion(
                            requireNotNull(columns.sourceLineage),
                            requireNotNull(columns.sourceGeneration),
                        ),
                        smartRouting = requireNotNull(columns.smartRouting),
                    ),
                ),
            )
        }
    }

    private fun nativeKind(value: String): AndroidHostCommandEffectKind =
        AndroidHostCommandEffectKind.entries.singleOrNull { it.wireValue == value }
            ?.takeIf { kind -> kind in NATIVE_KINDS }
            ?: throw AndroidPlatformNativeRuntimeSqlRowsException(
                "native runtime SQL kind is invalid",
            )

    private fun receiptPhase(value: String): AndroidPlatformNativeRuntimeReceiptPhase =
        AndroidPlatformNativeRuntimeReceiptPhase.entries.singleOrNull { it.wireValue == value }
            ?: throw AndroidPlatformNativeRuntimeSqlRowsException(
                "native runtime SQL receipt phase is invalid",
            )

    private fun receiptOrigin(value: String): AndroidPlatformNativeRuntimeReceiptOrigin =
        AndroidPlatformNativeRuntimeReceiptOrigin.entries.singleOrNull { it.wireValue == value }
            ?: throw AndroidPlatformNativeRuntimeSqlRowsException(
                "native runtime SQL receipt origin is invalid",
            )

    private fun durableLifecycle(value: String): AndroidPlatformNativeRuntimeDurableLifecycle =
        AndroidPlatformNativeRuntimeDurableLifecycle.entries.singleOrNull { it.wireValue == value }
            ?: throw AndroidPlatformNativeRuntimeSqlRowsException(
                "native runtime SQL lifecycle is invalid",
            )

    private inline fun <Value> decodeProtect(field: String, block: () -> Value): Value = try {
        block()
    } catch (error: AndroidPlatformNativeRuntimeSqlRowsException) {
        throw error
    } catch (error: RuntimeException) {
        throw AndroidPlatformNativeRuntimeSqlRowsException(
            "native runtime SQL $field is invalid",
            error,
        )
    }

    private val NATIVE_KINDS = setOf(
        AndroidHostCommandEffectKind.StartNativeTunnel,
        AndroidHostCommandEffectKind.ReloadNativeTunnel,
        AndroidHostCommandEffectKind.RollbackNativeTunnel,
        AndroidHostCommandEffectKind.StopNativeTunnel,
        AndroidHostCommandEffectKind.CleanupSupersededTunnel,
    )
}

internal class AndroidPlatformNativeRuntimeSqlRowsException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

package app.netpilot.android

/** Full command FK identity duplicated into manifests/effects to detect stale or forged joins. */
internal data class AndroidHostDurableSqlCommandIdentity(
    val logicalID: String,
    val operation: String,
    val payloadFingerprint: String,
    val canonicalPayload: String,
    val createdUnixMs: Long,
    val expiresUnixMs: Long,
)

/** Presence-bearing cursor columns. Partial NULL groups are always corrupt. */
internal data class AndroidHostDurableSqlCursorColumns(
    val present: Boolean,
    val token: String?,
    val generation: Long?,
    val revision: Long?,
    val updatedUnixMs: Long?,
)

/** Complete immutable descriptor columns, including content size and routing provenance. */
internal data class AndroidHostDurableSqlDescriptorColumns(
    val present: Boolean,
    val contentSHA256: String?,
    val contentSizeBytes: Long?,
    val sourceStateLineage: String?,
    val sourceStateGeneration: Long?,
    val smartRouting: Boolean?,
)

/** Presence-bearing proof columns sufficient for exact replay after process/database reload. */
internal data class AndroidHostDurableSqlProofColumns(
    val present: Boolean,
    val proofID: String?,
    val outcome: String?,
    val observedUnixMs: Long?,
    val claimFingerprint: String?,
    val externalWitnessID: String?,
    val nativeRuntimeFenceFingerprint: String? = null,
    val nativeOwnerObservation: String? = null,
    val permissionResultPresent: Boolean,
    val permissionGranted: Boolean?,
    val desiredDescriptor: AndroidHostDurableSqlDescriptorColumns,
    val cleanupCursor: AndroidHostDurableSqlCursorColumns,
    val detailPresent: Boolean,
    val detail: String?,
)

/** One row per command makes an entirely missing effect history distinguishable from empty. */
internal data class AndroidHostDurableSqlEffectManifestRow(
    val command: AndroidHostDurableSqlCommandIdentity,
    val effectCount: Long,
    val lastOrdinal: Long,
)

/** Complete normalized outbox row. */
internal data class AndroidHostDurableSqlEffectRow(
    val command: AndroidHostDurableSqlCommandIdentity,
    val ordinal: Long,
    val effectID: String,
    val kind: String,
    val state: String,
    val attempt: Long,
    val leaseOwner: String?,
    val leaseUntilUnixMs: Long?,
    val targetCursor: AndroidHostDurableSqlCursorColumns,
    val desiredCursor: AndroidHostDurableSqlCursorColumns,
    val desiredDescriptor: AndroidHostDurableSqlDescriptorColumns,
    val appliedDescriptor: AndroidHostDurableSqlDescriptorColumns,
    val cleanupCursor: AndroidHostDurableSqlCursorColumns,
    val createdUnixMs: Long,
    val updatedUnixMs: Long,
    val terminalUnixMs: Long?,
    val detailPresent: Boolean,
    val detail: String?,
    val lastProof: AndroidHostDurableSqlProofColumns,
)

/** Singleton compact lifecycle row. Exactly one row must exist, even when ownership is empty. */
internal data class AndroidHostDurableSqlLifecycleOwnershipRow(
    val singletonID: Int,
    val executionOwnerLogicalID: String?,
    val reservedStopLogicalID: String?,
    val blockingOwnerLogicalID: String?,
    val blockingEffectID: String?,
    val cleanupCursor: AndroidHostDurableSqlCursorColumns,
    val waitReason: String?,
)

internal data class AndroidHostDurableNormalizedSqlRows(
    val effectManifests: List<AndroidHostDurableSqlEffectManifestRow>,
    val effects: List<AndroidHostDurableSqlEffectRow>,
    /** List shape deliberately detects a missing or duplicated singleton row. */
    val lifecycleOwnership: List<AndroidHostDurableSqlLifecycleOwnershipRow>,
)

internal data class AndroidHostDurableSqlProjection(
    val commands: Map<String, AndroidHostCommandRecord>,
    val effectHistories: Map<String, List<AndroidHostCommandEffect>>,
    val lifecycleOwnership: AndroidHostLifecycleOwnershipSnapshot,
)

internal class AndroidHostDurableSqlRowsException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

/** Pure normalized-row codec. It performs no SQL or filesystem work. */
internal object AndroidHostDurableSqlRowsCodec {
    fun encode(projection: AndroidHostDurableSqlProjection): AndroidHostDurableNormalizedSqlRows =
        guarded("encode") {
            validateProjection(projection)
            val orderedCommands = projection.commands.values.sortedBy { it.ref.logicalID }
            val manifests = orderedCommands.map { command ->
                val history = projection.effectHistories.getValue(command.ref.logicalID)
                AndroidHostDurableSqlEffectManifestRow(
                    command = command.identity(),
                    effectCount = history.size.toLong(),
                    lastOrdinal = history.lastOrNull()?.ordinal ?: 0,
                )
            }
            val effects = orderedCommands.flatMap { command ->
                projection.effectHistories.getValue(command.ref.logicalID)
                    .sortedBy(AndroidHostCommandEffect::ordinal)
                    .map { it.row(command) }
            }
            val rows = AndroidHostDurableNormalizedSqlRows(
                effectManifests = manifests,
                effects = effects,
                lifecycleOwnership = listOf(projection.lifecycleOwnership.row()),
            )
            rows
        }

    fun decode(
        commands: Map<String, AndroidHostCommandRecord>,
        rows: AndroidHostDurableNormalizedSqlRows,
    ): AndroidHostDurableSqlProjection = guarded("decode") {
        decodeStrict(commands, rows)
    }

    /**
     * Validates the only row delta accepted by the differential admission writer.
     *
     * Retained histories are not decoded again. Only the newly admitted command history is hydrated
     * and semantically validated; lifecycle ownership is checked from command/effect identities
     * without rebuilding retained histories.
     */
    fun validateAppendAdmissionDelta(
        command: AndroidHostCommandRecord,
        expectedCommands: Map<String, AndroidHostCommandRecord>,
        candidateCommands: Map<String, AndroidHostCommandRecord>,
        expected: AndroidHostDurableNormalizedSqlRows,
        candidate: AndroidHostDurableNormalizedSqlRows,
    ) = guarded("append admission delta") {
        val logicalID = command.ref.logicalID
        if (candidateCommands[logicalID] != command) {
            fail("append admission command is absent from its candidate command projection")
        }
        if (
            logicalID in expectedCommands ||
            candidateCommands.filterKeys { it != logicalID } != expectedCommands
        ) {
            fail("append admission replaced a retained command row")
        }
        validateCommandRef(command.ref)
        if (command.ref.operation !in APPEND_ADMISSION_OPERATIONS) {
            fail("append admission command operation is not differential")
        }

        val manifest = candidate.effectManifests.singleOrNull {
            it.command.logicalID == logicalID
        } ?: fail("append admission omitted its exact effect manifest")
        val rows = candidate.effects.filter { it.command.logicalID == logicalID }
        if (
            expected.effectManifests.any { it.command.logicalID == logicalID } ||
            expected.effects.any { it.command.logicalID == logicalID } ||
            candidate.effectManifests.size != expected.effectManifests.size + 1 ||
            candidate.effects.size != expected.effects.size + rows.size
        ) {
            fail("append admission is not one immutable normalized Host command delta")
        }
        if (
            candidate.effectManifests.filterNot { it.command.logicalID == logicalID } !=
            expected.effectManifests ||
            candidate.effects.filterNot { it.command.logicalID == logicalID } != expected.effects
        ) {
            fail("append admission replaced retained normalized Host history")
        }
        validateManifests(mapOf(logicalID to command), listOf(manifest))

        val appendedEffectIDs = hashSetOf<String>()
        val history = rows.mapIndexed { index, row ->
            requireCommandIdentity(command, row.command)
            if (
                !appendedEffectIDs.add(row.effectID) ||
                expected.effects.any { retained -> retained.effectID == row.effectID }
            ) {
                fail("append admission effect ID is duplicated")
            }
            val effect = row.effect(command.ref)
            AndroidHostCommandEffectPolicy.validateRecord(effect)
            if (
                effect.state != AndroidHostCommandEffectState.Ready ||
                effect.attempt != 0L ||
                effect.leaseOwner != null ||
                effect.leaseUntilUnixMs != null ||
                effect.lastProof != null
            ) {
                fail("append admission effect is not a fresh Ready obligation")
            }
            if (effect.ordinal != index + 1L) {
                fail("append admission effect ordinal history is not contiguous")
            }
            effect
        }
        if (
            history.size.toLong() != manifest.effectCount ||
            (history.lastOrNull()?.ordinal ?: 0L) != manifest.lastOrdinal
        ) {
            fail("append admission effect history does not match its manifest")
        }
        if (history.count { !it.state.terminal } > 1) {
            fail("append admission command has multiple non-terminal effects")
        }
        if (command.state.terminal && history.any { !it.state.terminal }) {
            fail("terminal append admission command retains a non-terminal effect")
        }
        validateAppendAdmissionOwnership(
            command = command,
            history = history,
            commands = candidateCommands,
            expected = expected.lifecycleOwnership,
            candidate = candidate.lifecycleOwnership,
            effects = candidate.effects,
        )
    }

    private fun decodeStrict(
        commands: Map<String, AndroidHostCommandRecord>,
        rows: AndroidHostDurableNormalizedSqlRows,
    ): AndroidHostDurableSqlProjection {
        val orderedCommands = validateAndSortCommands(commands)
        requireDeterministicRows(rows)
        val manifests = validateManifests(orderedCommands, rows.effectManifests)

        val decodedEffects = linkedMapOf<String, MutableList<AndroidHostCommandEffect>>()
        orderedCommands.keys.forEach { decodedEffects[it] = mutableListOf() }
        val effectIDs = mutableSetOf<String>()
        rows.effects.forEach { row ->
            val command = orderedCommands[row.command.logicalID]
                ?: fail("effect row references a missing command")
            requireCommandIdentity(command, row.command)
            if (!effectIDs.add(row.effectID)) fail("effect row ID is duplicated")
            val effect = row.effect(command.ref)
            AndroidHostCommandEffectPolicy.validateRecord(effect)
            decodedEffects.getValue(command.ref.logicalID) += effect
        }
        val immutableEffects = decodedEffects.mapValuesTo(
            linkedMapOf<String, List<AndroidHostCommandEffect>>(),
        ) { (logicalID, history) ->
            // Manifest validation already proved one exact row per command. Reuse its index:
            // scanning the retained list for every history makes each lifecycle commit quadratic.
            val manifest = manifests.getValue(logicalID)
            if (
                history.size.toLong() != manifest.effectCount ||
                (history.lastOrNull()?.ordinal ?: 0L) != manifest.lastOrdinal
            ) {
                fail("effect history does not match its manifest")
            }
            history.forEachIndexed { index, effect ->
                if (effect.ordinal != index + 1L) fail("effect ordinal history is not contiguous")
            }
            if (history.count { !it.state.terminal } > 1) {
                fail("command has multiple non-terminal effects")
            }
            val command = orderedCommands.getValue(logicalID)
            if (command.state.terminal && history.any { !it.state.terminal }) {
                fail("terminal command retains a non-terminal effect")
            }
            history.toList()
        }
        val lifecycleRow = rows.lifecycleOwnership.singleOrNull()
            ?: fail("lifecycle ownership singleton row is missing or duplicated")
        val ownership = lifecycleRow.ownership(orderedCommands, immutableEffects)
        val projection = AndroidHostDurableSqlProjection(
            commands = orderedCommands,
            effectHistories = immutableEffects,
            lifecycleOwnership = ownership,
        )
        validateProjection(projection)
        return projection
    }

    private fun validateProjection(projection: AndroidHostDurableSqlProjection) {
        val commands = validateAndSortCommands(projection.commands)
        if (projection.effectHistories.keys != commands.keys) {
            fail("command and effect-history key sets disagree")
        }
        val allEffectIDs = mutableSetOf<String>()
        projection.effectHistories.forEach { (logicalID, history) ->
            val command = commands[logicalID] ?: fail("effect history references a missing command")
            history.forEachIndexed { index, effect ->
                AndroidHostCommandEffectPolicy.validateRecord(effect)
                if (effect.commandRef != command.ref) fail("effect does not bind full command identity")
                if (effect.ordinal != index + 1L) fail("effect ordinal history is not contiguous")
                if (!allEffectIDs.add(effect.effectID)) fail("effect ID is duplicated across commands")
            }
            if (history.count { !it.state.terminal } > 1) {
                fail("command has multiple non-terminal effects")
            }
            if (command.state.terminal && history.any { !it.state.terminal }) {
                fail("terminal command retains a non-terminal effect")
            }
        }
        validateOwnership(projection.lifecycleOwnership, commands, projection.effectHistories)
    }

    private fun validateOwnership(
        ownership: AndroidHostLifecycleOwnershipSnapshot,
        commands: Map<String, AndroidHostCommandRecord>,
        effects: Map<String, List<AndroidHostCommandEffect>>,
    ) {
        val owner = ownership.executionOwner
        val waiter = ownership.reservedStop
        owner?.let {
            val logicalID = it.command.ref.logicalID
            if (commands[logicalID] != it.command) fail("execution owner is not its command row")
            if (effects[logicalID] != it.effects) fail("execution owner is not its effect history")
            if (it.command.state.terminal || it.command.state == AndroidHostCommandState.Reserved) {
                fail("execution owner is not executable")
            }
        }
        waiter?.let {
            val logicalID = it.command.ref.logicalID
            if (owner == null) fail("Reserved Stop exists without execution owner")
            if (commands[logicalID] != it.command) fail("Reserved Stop is not its command row")
            if (effects[logicalID] != emptyList<AndroidHostCommandEffect>()) {
                fail("Reserved Stop owns effects before promotion")
            }
            if (it.blockingOwnerRef != owner.command.ref) {
                fail("Reserved Stop references another blocking command identity")
            }
            val blocker = owner.effects.singleOrNull { effect -> effect.effectID == it.blockingEffectID }
                ?: fail("Reserved Stop blocker is missing or duplicated")
            if (blocker.kind !in NATIVE_EFFECTS) {
                fail("Reserved Stop waits on a safely cancellable effect")
            }
            if (it.command.ref.operation != AndroidHostCommandOperation.StopTunnel ||
                it.command.state != AndroidHostCommandState.Reserved
            ) {
                fail("Reserved Stop command shape is invalid")
            }
        }
        val expectedActive = buildSet {
            owner?.command?.ref?.logicalID?.let(::add)
            waiter?.command?.ref?.logicalID?.let(::add)
        }
        val active = commands.values
            .filter {
                !it.state.terminal &&
                    it.ref.operation in LIFECYCLE_OPERATIONS &&
                    !(
                        it.ref.operation == AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot &&
                            it.state == AndroidHostCommandState.Reserved
                    )
            }
            .mapTo(mutableSetOf()) { it.ref.logicalID }
        if (active != expectedActive) fail("lifecycle ownership does not cover active commands")
    }

    private fun validateAppendAdmissionOwnership(
        command: AndroidHostCommandRecord,
        history: List<AndroidHostCommandEffect>,
        commands: Map<String, AndroidHostCommandRecord>,
        expected: List<AndroidHostDurableSqlLifecycleOwnershipRow>,
        candidate: List<AndroidHostDurableSqlLifecycleOwnershipRow>,
        effects: List<AndroidHostDurableSqlEffectRow>,
    ) {
        val before = expected.singleOrNull()
            ?: fail("append admission predecessor ownership singleton is missing or duplicated")
        val after = candidate.singleOrNull()
            ?: fail("append admission candidate ownership singleton is missing or duplicated")
        val logicalID = command.ref.logicalID
        validateAppendOwnershipRow(
            before,
            commands,
            effects,
            excludedCommandLogicalID = logicalID,
        )
        validateAppendOwnershipRow(after, commands, effects)

        val isExecutionOwner = after.executionOwnerLogicalID == logicalID
        val isReservedStop = after.reservedStopLogicalID == logicalID
        if (isExecutionOwner && isReservedStop) {
            fail("append admission command occupies both lifecycle ownership roles")
        }
        when {
            command.state.terminal -> {
                if (isExecutionOwner || isReservedStop || after != before) {
                    fail("terminal append admission changes lifecycle ownership")
                }
            }
            isExecutionOwner -> {
                if (
                    command.state == AndroidHostCommandState.Reserved ||
                    before.executionOwnerLogicalID != null ||
                    before.reservedStopLogicalID != null ||
                    after.reservedStopLogicalID != null
                ) {
                    fail("append admission execution ownership does not acquire an empty slot")
                }
            }
            isReservedStop -> {
                if (
                    command.ref.operation != AndroidHostCommandOperation.StopTunnel ||
                    command.state != AndroidHostCommandState.Reserved ||
                    history.isNotEmpty() ||
                    before.executionOwnerLogicalID == null ||
                    before.reservedStopLogicalID != null ||
                    after.executionOwnerLogicalID != before.executionOwnerLogicalID
                ) {
                    fail("append admission Reserved Stop ownership is invalid")
                }
            }
            else -> fail("non-terminal append admission owns no lifecycle slot")
        }
    }

    private fun validateAppendOwnershipRow(
        row: AndroidHostDurableSqlLifecycleOwnershipRow,
        commands: Map<String, AndroidHostCommandRecord>,
        effects: List<AndroidHostDurableSqlEffectRow>,
        excludedCommandLogicalID: String? = null,
    ) {
        if (row.singletonID != OWNERSHIP_SINGLETON_ID) {
            fail("append admission lifecycle ownership singleton key is invalid")
        }
        row.executionOwnerLogicalID?.let { logicalID ->
            val owner = commands[logicalID].takeIf { logicalID != excludedCommandLogicalID }
                ?: fail("append admission execution owner command FK is missing")
            if (
                owner.ref.operation !in LIFECYCLE_OPERATIONS ||
                owner.state.terminal ||
                owner.state == AndroidHostCommandState.Reserved
            ) {
                fail("append admission execution owner command is not executable")
            }
        }
        val reservedID = row.reservedStopLogicalID
        if (reservedID == null) {
            if (
                row.blockingOwnerLogicalID != null || row.blockingEffectID != null ||
                row.cleanupCursor != ABSENT_CURSOR || row.waitReason != null
            ) {
                fail("append admission empty Reserved Stop columns are not NULL")
            }
        } else {
            val reserved = commands[reservedID].takeIf { reservedID != excludedCommandLogicalID }
                ?: fail("append admission Reserved Stop command FK is missing")
            val ownerID = row.executionOwnerLogicalID
                ?: fail("append admission Reserved Stop exists without execution owner")
            if (
                reserved.ref.operation != AndroidHostCommandOperation.StopTunnel ||
                reserved.state != AndroidHostCommandState.Reserved ||
                row.blockingOwnerLogicalID != ownerID
            ) {
                fail("append admission Reserved Stop command or blocker is invalid")
            }
            val blockingEffectID = row.blockingEffectID
                ?: fail("append admission Reserved Stop blocking effect FK is missing")
            val blocker = effects.singleOrNull { it.effectID == blockingEffectID }
                ?: fail("append admission Reserved Stop blocker is missing or duplicated")
            if (
                blocker.command.logicalID != ownerID ||
                AndroidHostCommandEffectKind.entries.none {
                    it.wireValue == blocker.kind && it in NATIVE_EFFECTS
                }
            ) {
                fail("append admission Reserved Stop blocker is not a native owner effect")
            }
            row.cleanupCursor.cursor("append admission Reserved Stop cleanup cursor")
                ?: fail("append admission Reserved Stop cleanup cursor is absent")
            if (AndroidHostLifecycleWaitReason.entries.none { it.wireValue == row.waitReason }) {
                fail("append admission Reserved Stop wait reason is invalid")
            }
        }

        val expectedActive = buildSet {
            row.executionOwnerLogicalID?.let(::add)
            row.reservedStopLogicalID?.let(::add)
        }
        val active = commands.values.asSequence()
            .filter { candidate ->
                candidate.ref.logicalID != excludedCommandLogicalID &&
                    !candidate.state.terminal &&
                    candidate.ref.operation in LIFECYCLE_OPERATIONS &&
                    !(
                        candidate.ref.operation ==
                            AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot &&
                            candidate.state == AndroidHostCommandState.Reserved
                        )
            }
            .mapTo(mutableSetOf()) { it.ref.logicalID }
        if (active != expectedActive) {
            fail("append admission lifecycle ownership does not cover active commands")
        }
    }

    private fun validateAndSortCommands(
        commands: Map<String, AndroidHostCommandRecord>,
    ): Map<String, AndroidHostCommandRecord> {
        commands.forEach { (logicalID, command) ->
            if (logicalID != command.ref.logicalID) fail("command Map key does not match logical ID")
            validateCommandRef(command.ref)
        }
        return commands.toSortedMap().toMap(linkedMapOf())
    }

    private fun validateManifests(
        commands: Map<String, AndroidHostCommandRecord>,
        manifests: List<AndroidHostDurableSqlEffectManifestRow>,
    ): Map<String, AndroidHostDurableSqlEffectManifestRow> {
        if (manifests.size != commands.size) fail("effect manifest is missing or duplicated")
        val indexed = hashMapOf<String, AndroidHostDurableSqlEffectManifestRow>()
        manifests.forEach { manifest ->
            val command = commands[manifest.command.logicalID]
                ?: fail("effect manifest references a missing command")
            if (indexed.put(manifest.command.logicalID, manifest) != null) {
                fail("effect manifest command is duplicated")
            }
            requireCommandIdentity(command, manifest.command)
            if (manifest.effectCount < 0 || manifest.lastOrdinal < 0) {
                fail("effect manifest count or ordinal is negative")
            }
            if ((manifest.effectCount == 0L) != (manifest.lastOrdinal == 0L)) {
                fail("empty effect manifest ordinal is inconsistent")
            }
            if (manifest.effectCount > 0 && manifest.lastOrdinal != manifest.effectCount) {
                fail("effect manifest ordinal is not contiguous")
            }
        }
        if (indexed.keys != commands.keys) fail("effect manifest command set is incomplete")
        return indexed
    }

    private fun requireDeterministicRows(rows: AndroidHostDurableNormalizedSqlRows) {
        if (rows.effectManifests != rows.effectManifests.sortedBy { it.command.logicalID }) {
            fail("effect manifests are not deterministically ordered")
        }
        if (rows.effects != rows.effects.sortedWith(
                compareBy<AndroidHostDurableSqlEffectRow>(
                    { it.command.logicalID },
                    { it.ordinal },
                    { it.effectID },
                ),
            )
        ) {
            fail("effect rows are not deterministically ordered")
        }
    }

    private fun AndroidHostDurableSqlEffectRow.effect(
        commandRef: AndroidHostCommandRef,
    ): AndroidHostCommandEffect {
        val parsedKind = AndroidHostCommandEffectKind.entries.singleOrNull { it.wireValue == kind }
            ?: fail("effect kind wire value is invalid")
        val parsedState = AndroidHostCommandEffectState.entries.singleOrNull { it.wireValue == state }
            ?: fail("effect state wire value is invalid")
        val decodedDetail = nullableString(detailPresent, detail, "effect detail")
        return AndroidHostCommandEffect(
            effectID = effectID,
            ordinal = ordinal,
            commandRef = commandRef,
            kind = parsedKind,
            state = parsedState,
            attempt = attempt,
            leaseOwner = leaseOwner,
            leaseUntilUnixMs = leaseUntilUnixMs,
            targetSession = targetCursor.cursor("target cursor"),
            desiredSession = desiredCursor.cursor("desired cursor"),
            desiredArtifact = desiredDescriptor.descriptor("desired descriptor"),
            appliedArtifact = appliedDescriptor.descriptor("applied descriptor"),
            cleanupTarget = cleanupCursor.cursor("cleanup cursor"),
            createdUnixMs = createdUnixMs,
            updatedUnixMs = updatedUnixMs,
            terminalUnixMs = terminalUnixMs,
            detail = decodedDetail,
            lastProof = lastProof.proof(),
        )
    }

    private fun AndroidHostDurableSqlProofColumns.proof(): AndroidHostCommandEffectProofRecord? {
        if (!present) {
            if (
                proofID != null || outcome != null || observedUnixMs != null ||
                claimFingerprint != null || externalWitnessID != null ||
                nativeRuntimeFenceFingerprint != null ||
                nativeOwnerObservation != null ||
                permissionResultPresent || permissionGranted != null ||
                desiredDescriptor != ABSENT_DESCRIPTOR || cleanupCursor != ABSENT_CURSOR ||
                detailPresent || detail != null
            ) {
                fail("absent proof contains columns")
            }
            return null
        }
        val parsedOutcome = AndroidHostCommandEffectProofOutcome.entries
            .singleOrNull { it.wireValue == outcome }
            ?: fail("proof outcome wire value is invalid")
        if (permissionResultPresent != (permissionGranted != null)) {
            fail("proof permission presence is inconsistent")
        }
        return AndroidHostCommandEffectProofRecord(
            proofID = proofID ?: fail("proof ID is missing"),
            outcome = parsedOutcome,
            observedUnixMs = observedUnixMs ?: fail("proof observation time is missing"),
            claimFingerprint = claimFingerprint ?: fail("proof claim fingerprint is missing"),
            nativeRuntimeFenceFingerprint = nativeRuntimeFenceFingerprint,
            externalWitnessID = externalWitnessID ?: fail("proof witness is missing"),
            nativeOwnerObservation = nativeOwnerObservation?.let { wire ->
                AndroidHostCommandNativeOwnerObservation.entries.singleOrNull {
                    it.wireValue == wire
                } ?: fail("proof native owner observation is invalid")
            },
            permissionGranted = permissionGranted,
            desiredArtifact = desiredDescriptor.descriptor("proof desired descriptor"),
            cleanupTarget = cleanupCursor.cursor("proof cleanup cursor"),
            detail = nullableString(detailPresent, detail, "proof detail"),
        )
    }

    private fun AndroidHostDurableSqlCursorColumns.cursor(
        field: String,
    ): AndroidTunnelSessionCursor? {
        if (!present) {
            if (token != null || generation != null || revision != null || updatedUnixMs != null) {
                fail("absent $field contains columns")
            }
            return null
        }
        val decoded = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef(
                token ?: fail("$field token is missing"),
                generation ?: fail("$field generation is missing"),
            ),
            revision ?: fail("$field revision is missing"),
            updatedUnixMs ?: fail("$field update time is missing"),
        )
        if (
            !SHA256_PATTERN.matches(decoded.ref.token) || decoded.ref.generation <= 0 ||
            decoded.revision <= 0 || decoded.updatedUnixMs <= 0
        ) {
            fail("$field is invalid")
        }
        return decoded
    }

    private fun AndroidHostDurableSqlDescriptorColumns.descriptor(
        field: String,
    ): AndroidTunnelArtifactDescriptor? {
        if (!present) {
            if (
                contentSHA256 != null || contentSizeBytes != null || sourceStateLineage != null ||
                sourceStateGeneration != null || smartRouting != null
            ) {
                fail("absent $field contains columns")
            }
            return null
        }
        return AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity(
                contentSHA256 ?: fail("$field content hash is missing"),
                contentSizeBytes ?: fail("$field content size is missing"),
            ),
            provenance = AndroidTunnelArtifactProvenance(
                sourceStateVersion = AndroidCoreStateVersion(
                    sourceStateLineage ?: fail("$field StateVersion lineage is missing"),
                    sourceStateGeneration ?: fail("$field StateVersion generation is missing"),
                ),
                smartRouting = smartRouting ?: fail("$field smart-routing provenance is missing"),
            ),
        )
    }

    private fun AndroidHostDurableSqlLifecycleOwnershipRow.ownership(
        commands: Map<String, AndroidHostCommandRecord>,
        effects: Map<String, List<AndroidHostCommandEffect>>,
    ): AndroidHostLifecycleOwnershipSnapshot {
        if (singletonID != OWNERSHIP_SINGLETON_ID) fail("lifecycle ownership singleton key is invalid")
        val owner = executionOwnerLogicalID?.let { logicalID ->
            AndroidHostLifecycleOwner(
                commands[logicalID] ?: fail("execution owner command FK is missing"),
                effects[logicalID] ?: fail("execution owner effect-history FK is missing"),
            )
        }
        val waiter = reservedStopLogicalID?.let { stopID ->
            val stop = commands[stopID] ?: fail("Reserved Stop command FK is missing")
            val blockingID = blockingOwnerLogicalID
                ?: fail("Reserved Stop blocking owner FK is missing")
            val blockingOwner = commands[blockingID]
                ?: fail("Reserved Stop blocking owner command is missing")
            AndroidHostLifecycleReservedStop(
                command = stop,
                blockingOwnerRef = blockingOwner.ref,
                blockingEffectID = blockingEffectID
                    ?: fail("Reserved Stop blocking effect FK is missing"),
                cleanupTargetAtReservation = cleanupCursor.cursor("Reserved Stop cleanup cursor")
                    ?: fail("Reserved Stop cleanup cursor is absent"),
                reason = AndroidHostLifecycleWaitReason.entries.singleOrNull {
                    it.wireValue == waitReason
                } ?: fail("Reserved Stop wait reason is invalid"),
            )
        }
        if (reservedStopLogicalID == null) {
            if (
                blockingOwnerLogicalID != null || blockingEffectID != null ||
                cleanupCursor != ABSENT_CURSOR || waitReason != null
            ) {
                fail("empty Reserved Stop columns are not NULL")
            }
        }
        if (owner == null && waiter != null) fail("Reserved Stop exists without execution owner")
        return AndroidHostLifecycleOwnershipSnapshot(owner, waiter)
    }

    private fun AndroidHostLifecycleOwnershipSnapshot.row(): AndroidHostDurableSqlLifecycleOwnershipRow {
        val waiter = reservedStop
        return AndroidHostDurableSqlLifecycleOwnershipRow(
            singletonID = OWNERSHIP_SINGLETON_ID,
            executionOwnerLogicalID = executionOwner?.command?.ref?.logicalID,
            reservedStopLogicalID = waiter?.command?.ref?.logicalID,
            blockingOwnerLogicalID = waiter?.blockingOwnerRef?.logicalID,
            blockingEffectID = waiter?.blockingEffectID,
            cleanupCursor = waiter?.cleanupTargetAtReservation.columns(),
            waitReason = waiter?.reason?.wireValue,
        )
    }

    private fun AndroidHostCommandEffect.row(
        command: AndroidHostCommandRecord,
    ) = AndroidHostDurableSqlEffectRow(
        command = command.identity(),
        ordinal = ordinal,
        effectID = effectID,
        kind = kind.wireValue,
        state = state.wireValue,
        attempt = attempt,
        leaseOwner = leaseOwner,
        leaseUntilUnixMs = leaseUntilUnixMs,
        targetCursor = targetSession.columns(),
        desiredCursor = desiredSession.columns(),
        desiredDescriptor = desiredArtifact.columns(),
        appliedDescriptor = appliedArtifact.columns(),
        cleanupCursor = cleanupTarget.columns(),
        createdUnixMs = createdUnixMs,
        updatedUnixMs = updatedUnixMs,
        terminalUnixMs = terminalUnixMs,
        detailPresent = detail != null,
        detail = detail,
        lastProof = lastProof.columns(),
    )

    private fun AndroidHostCommandEffectProofRecord?.columns(): AndroidHostDurableSqlProofColumns =
        if (this == null) {
            ABSENT_PROOF
        } else {
            AndroidHostDurableSqlProofColumns(
                present = true,
                proofID = proofID,
                outcome = outcome.wireValue,
                observedUnixMs = observedUnixMs,
                claimFingerprint = claimFingerprint,
                externalWitnessID = externalWitnessID,
                nativeRuntimeFenceFingerprint = nativeRuntimeFenceFingerprint,
                nativeOwnerObservation = nativeOwnerObservation?.wireValue,
                permissionResultPresent = permissionGranted != null,
                permissionGranted = permissionGranted,
                desiredDescriptor = desiredArtifact.columns(),
                cleanupCursor = cleanupTarget.columns(),
                detailPresent = detail != null,
                detail = detail,
            )
        }

    private fun AndroidTunnelSessionCursor?.columns(): AndroidHostDurableSqlCursorColumns =
        if (this == null) ABSENT_CURSOR else AndroidHostDurableSqlCursorColumns(
            present = true,
            token = ref.token,
            generation = ref.generation,
            revision = revision,
            updatedUnixMs = updatedUnixMs,
        )

    private fun AndroidTunnelArtifactDescriptor?.columns(): AndroidHostDurableSqlDescriptorColumns =
        if (this == null) ABSENT_DESCRIPTOR else AndroidHostDurableSqlDescriptorColumns(
            present = true,
            contentSHA256 = content.sha256,
            contentSizeBytes = content.sizeBytes,
            sourceStateLineage = provenance.sourceStateVersion.lineage,
            sourceStateGeneration = provenance.sourceStateVersion.generation,
            smartRouting = provenance.smartRouting,
        )

    private fun AndroidHostCommandRecord.identity() = AndroidHostDurableSqlCommandIdentity(
        logicalID = ref.logicalID,
        operation = ref.operation.protoSymbol,
        payloadFingerprint = ref.payloadFingerprint,
        canonicalPayload = canonicalPayload,
        createdUnixMs = ref.createdUnixMs,
        expiresUnixMs = ref.expiresUnixMs,
    )

    private fun requireCommandIdentity(
        command: AndroidHostCommandRecord,
        row: AndroidHostDurableSqlCommandIdentity,
    ) {
        if (row != command.identity()) fail("row does not bind full command identity")
    }

    private fun validateCommandRef(ref: AndroidHostCommandRef) {
        val match = COMMAND_ID_PATTERN.matchEntire(ref.logicalID)
            ?: fail("command logical ID is invalid")
        if (
            match.groupValues[1].toLongOrNull() != ref.createdUnixMs ||
            match.groupValues[2].toLongOrNull() != ref.expiresUnixMs ||
            ref.createdUnixMs <= 0 || ref.expiresUnixMs <= ref.createdUnixMs ||
            match.groupValues[3] == ZERO_NONCE ||
            !FINGERPRINT_PATTERN.matches(ref.payloadFingerprint)
        ) {
            fail("command reference identity is invalid")
        }
    }

    private fun nullableString(present: Boolean, value: String?, field: String): String? {
        if (present != (value != null)) fail("$field presence is inconsistent")
        return value
    }

    private fun AndroidHostDurableSqlProjection.sorted() = copy(
        commands = commands.toSortedMap().toMap(linkedMapOf()),
        effectHistories = effectHistories.toSortedMap().mapValuesTo(linkedMapOf()) { (_, value) ->
            value.sortedBy(AndroidHostCommandEffect::ordinal)
        },
    )

    private inline fun <Value> guarded(operation: String, block: () -> Value): Value = try {
        block()
    } catch (error: AndroidHostDurableSqlRowsException) {
        throw error
    } catch (error: RuntimeException) {
        throw AndroidHostDurableSqlRowsException("Host SQL row $operation failed closed", error)
    }

    private fun fail(message: String): Nothing = throw AndroidHostDurableSqlRowsException(message)

    private const val OWNERSHIP_SINGLETON_ID = 1
    private const val ZERO_NONCE = "00000000000000000000000000000000"
    private val COMMAND_ID_PATTERN = Regex("m1:([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})")
    private val FINGERPRINT_PATTERN = Regex("sha256:[0-9a-f]{64}")
    private val SHA256_PATTERN = Regex("[0-9a-f]{64}")
    private val LIFECYCLE_OPERATIONS = setOf(
        AndroidHostCommandOperation.StartTunnel,
        AndroidHostCommandOperation.ApplyTunnelPreferences,
        AndroidHostCommandOperation.ReconcileCoreRuntimeMutation,
        AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot,
        AndroidHostCommandOperation.RestoreNativeRuntime,
        AndroidHostCommandOperation.StopTunnel,
    )
    private val APPEND_ADMISSION_OPERATIONS = setOf(
        AndroidHostCommandOperation.StartTunnel,
        AndroidHostCommandOperation.StopTunnel,
    )
    private val NATIVE_EFFECTS = setOf(
        AndroidHostCommandEffectKind.StartNativeTunnel,
        AndroidHostCommandEffectKind.ReloadNativeTunnel,
        AndroidHostCommandEffectKind.RollbackNativeTunnel,
        AndroidHostCommandEffectKind.StopNativeTunnel,
        AndroidHostCommandEffectKind.CleanupSupersededTunnel,
    )
    private val ABSENT_CURSOR = AndroidHostDurableSqlCursorColumns(false, null, null, null, null)
    private val ABSENT_DESCRIPTOR = AndroidHostDurableSqlDescriptorColumns(
        false,
        null,
        null,
        null,
        null,
        null,
    )
    private val ABSENT_PROOF = AndroidHostDurableSqlProofColumns(
        present = false,
        proofID = null,
        outcome = null,
        observedUnixMs = null,
        claimFingerprint = null,
        externalWitnessID = null,
        nativeRuntimeFenceFingerprint = null,
        nativeOwnerObservation = null,
        permissionResultPresent = false,
        permissionGranted = null,
        desiredDescriptor = ABSENT_DESCRIPTOR,
        cleanupCursor = ABSENT_CURSOR,
        detailPresent = false,
        detail = null,
    )
}

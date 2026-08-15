package app.netpilot.android

/** Why a retained Host history row cannot be evicted by the current business mutation. */
internal enum class AndroidHostHistoryPinReason {
    Lifecycle,
    Permission,
    Artifact,
    NativeReceipt,
    PostCommit,
}

/** A pin always names one exact retained command or effect row. */
internal sealed interface AndroidHostHistoryPinTarget {
    data class Command(val logicalID: String) : AndroidHostHistoryPinTarget {
        init {
            require(logicalID.isNotBlank()) { "Host history command pin is blank" }
        }
    }

    data class Effect(val effectID: String) : AndroidHostHistoryPinTarget {
        init {
            require(effectID.isNotBlank()) { "Host history effect pin is blank" }
        }
    }
}

internal data class AndroidHostHistoryPin(
    val reason: AndroidHostHistoryPinReason,
    val target: AndroidHostHistoryPinTarget,
)

internal data class AndroidHostHistoryPins(
    val values: Set<AndroidHostHistoryPin> = emptySet(),
)

/**
 * Capacity class for rows created by the business mutation that will own this compaction plan.
 *
 * Advancing an already durable command may consume the reserve because rejecting its successor
 * effect would strand admitted work. It may not admit another command.
 */
internal enum class AndroidHostHistoryAdmissionMode {
    OrdinaryPublicCommand,
    RestoreNativeRuntimeCritical,
    AdvanceRetainedWork,
}

/** Exact creation times of rows that the same business CAS will add after compaction. */
internal data class AndroidHostHistoryAdmission(
    val mode: AndroidHostHistoryAdmissionMode,
    val commandCreatedUnixMs: List<Long> = emptyList(),
    val effectCreatedUnixMs: List<Long> = emptyList(),
) {
    init {
        require(commandCreatedUnixMs.all { it > 0 }) {
            "Host history admission contains a non-positive command time"
        }
        require(effectCreatedUnixMs.all { it > 0 }) {
            "Host history admission contains a non-positive effect time"
        }
        require(commandCreatedUnixMs.size <= 1) {
            "one Host history mutation cannot admit multiple commands"
        }
        when (mode) {
            AndroidHostHistoryAdmissionMode.OrdinaryPublicCommand,
            AndroidHostHistoryAdmissionMode.RestoreNativeRuntimeCritical,
            -> require(commandCreatedUnixMs.size == 1) {
                "new Host command admission omitted its command time"
            }

            AndroidHostHistoryAdmissionMode.AdvanceRetainedWork ->
                require(commandCreatedUnixMs.isEmpty()) {
                    "advancing retained Host work cannot admit another command"
                }
        }
    }

    internal val mayUseReserve: Boolean
        get() = mode != AndroidHostHistoryAdmissionMode.OrdinaryPublicCommand

    companion object {
        fun advanceRetainedWork(
            effectCreatedUnixMs: List<Long> = emptyList(),
        ) = AndroidHostHistoryAdmission(
            mode = AndroidHostHistoryAdmissionMode.AdvanceRetainedWork,
            effectCreatedUnixMs = effectCreatedUnixMs,
        )
    }
}

/**
 * A storage-neutral safe prefix to fold into one already-required Host business CAS.
 *
 * [compactedAggregate] deliberately retains the current Host version. Persisting it by itself is a
 * maintenance-only write and is forbidden; the caller must apply its business mutation and advance
 * HostStateVersion exactly once.
 */
internal data class AndroidHostHistoryCompactionPlan(
    val compactedAggregate: AndroidHostDurableAggregate,
    val removedCommandLogicalIDs: List<String>,
    val removedEffectIDs: List<String>,
    val commandSoftTargetReached: Boolean,
    val effectSoftTargetReached: Boolean,
) {
    val changed: Boolean
        get() = removedCommandLogicalIDs.isNotEmpty()
}

internal class AndroidHostHistoryCompactionException(message: String) :
    IllegalStateException(message)

/** Derives every pin already represented by the storage-neutral Host aggregate. */
internal object AndroidHostHistoryPinPolicy {
    fun derive(aggregate: AndroidHostDurableAggregate): AndroidHostHistoryPins {
        AndroidHostDurableAggregatePolicy.validate(aggregate)
        val pins = linkedSetOf<AndroidHostHistoryPin>()

        aggregate.lifecycleOwnership.executionOwner?.let { owner ->
            pins += commandPin(AndroidHostHistoryPinReason.Lifecycle, owner.command.ref.logicalID)
            owner.effects.forEach { effect ->
                pins += effectPin(AndroidHostHistoryPinReason.Lifecycle, effect.effectID)
            }
        }
        aggregate.lifecycleOwnership.reservedStop?.let { waiter ->
            pins += commandPin(AndroidHostHistoryPinReason.Lifecycle, waiter.command.ref.logicalID)
        }
        aggregate.commands.values
            .filter { command ->
                command.ref.operation == AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot &&
                    command.state == AndroidHostCommandState.Reserved
            }
            .forEach { command ->
                pins += commandPin(AndroidHostHistoryPinReason.Lifecycle, command.ref.logicalID)
            }

        val artifactReferences = AndroidTunnelArtifactLifecycle
            .references(aggregate.artifactLifecycle)
            .descriptors
        aggregate.effectHistories.values.asSequence().flatten()
            .filterNot { effect -> effect.state.terminal }
            .forEach { effect ->
                if (effect.kind == AndroidHostCommandEffectKind.RequestVpnPermission) {
                    pins += effectPin(AndroidHostHistoryPinReason.Permission, effect.effectID)
                }
                if (effect.state == AndroidHostCommandEffectState.Ready) {
                    pins += effectPin(AndroidHostHistoryPinReason.PostCommit, effect.effectID)
                }
                if (
                    effect.kind in NATIVE_RECEIPT_KINDS &&
                    effect.state in setOf(
                        AndroidHostCommandEffectState.Claimed,
                        AndroidHostCommandEffectState.Unknown,
                    )
                ) {
                    pins += effectPin(AndroidHostHistoryPinReason.NativeReceipt, effect.effectID)
                }
                if (
                    effect.desiredArtifact in artifactReferences ||
                    effect.appliedArtifact in artifactReferences ||
                    effect.lastProof?.desiredArtifact in artifactReferences
                ) {
                    pins += effectPin(AndroidHostHistoryPinReason.Artifact, effect.effectID)
                }
            }
        return AndroidHostHistoryPins(pins)
    }

    private fun commandPin(reason: AndroidHostHistoryPinReason, logicalID: String) =
        AndroidHostHistoryPin(reason, AndroidHostHistoryPinTarget.Command(logicalID))

    private fun effectPin(reason: AndroidHostHistoryPinReason, effectID: String) =
        AndroidHostHistoryPin(reason, AndroidHostHistoryPinTarget.Effect(effectID))

    private val NATIVE_RECEIPT_KINDS = setOf(
        AndroidHostCommandEffectKind.StartNativeTunnel,
        AndroidHostCommandEffectKind.ReloadNativeTunnel,
        AndroidHostCommandEffectKind.RollbackNativeTunnel,
        AndroidHostCommandEffectKind.StopNativeTunnel,
        AndroidHostCommandEffectKind.CleanupSupersededTunnel,
    )
}

/** Deterministic, fail-closed Host command/effect history capacity policy. */
internal object AndroidHostHistoryCompactionPolicy {
    const val COMMAND_HARD_LIMIT = 256
    const val EFFECT_HARD_LIMIT = 2_048

    const val COMMAND_SOFT_HIGH = 224
    const val COMMAND_SOFT_TARGET = 192
    const val EFFECT_SOFT_HIGH = 1_792
    const val EFFECT_SOFT_TARGET = 1_536

    const val COMMAND_RECOVERY_RESERVE = 8
    const val EFFECT_RECOVERY_RESERVE = 64

    private const val ORDINARY_COMMAND_LIMIT = COMMAND_HARD_LIMIT - COMMAND_RECOVERY_RESERVE
    private const val ORDINARY_EFFECT_LIMIT = EFFECT_HARD_LIMIT - EFFECT_RECOVERY_RESERVE

    fun plan(
        aggregate: AndroidHostDurableAggregate,
        pins: AndroidHostHistoryPins,
        admission: AndroidHostHistoryAdmission,
    ): AndroidHostHistoryCompactionPlan {
        AndroidHostDurableAggregatePolicy.validate(aggregate)
        val pinIndex = validatePins(aggregate, pins)
        validateAdmissionTimes(aggregate, admission)

        val incomingCommands = admission.commandCreatedUnixMs.size
        val incomingEffects = admission.effectCreatedUnixMs.size
        val commandCeiling = if (admission.mayUseReserve) {
            COMMAND_HARD_LIMIT
        } else {
            ORDINARY_COMMAND_LIMIT
        }
        val effectCeiling = if (admission.mayUseReserve) {
            EFFECT_HARD_LIMIT
        } else {
            ORDINARY_EFFECT_LIMIT
        }

        if (incomingCommands > commandCeiling || incomingEffects > effectCeiling) {
            fail("Host history admission is larger than its capacity class")
        }

        val initialEffectCount = aggregate.effectHistories.values.sumOf(List<*>::size)
        val commandSoftTriggered = aggregate.commands.size + incomingCommands >= COMMAND_SOFT_HIGH
        val effectSoftTriggered = initialEffectCount + incomingEffects >= EFFECT_SOFT_HIGH
        val desiredCommands = desiredRetainedCount(
            current = aggregate.commands.size,
            incoming = incomingCommands,
            softTriggered = commandSoftTriggered,
            softTarget = COMMAND_SOFT_TARGET,
            ceiling = commandCeiling,
        )
        val desiredEffects = desiredRetainedCount(
            current = initialEffectCount,
            incoming = incomingEffects,
            softTriggered = effectSoftTriggered,
            softTarget = EFFECT_SOFT_TARGET,
            ceiling = effectCeiling,
        )

        var working = WorkingHistory.from(aggregate)
        while (
            working.commands.size > desiredCommands ||
            working.effectCount > desiredEffects
        ) {
            val candidate = nextSafePrefix(working, pinIndex, admission) ?: break
            working = candidate
        }

        val finalCommandCount = working.commands.size + incomingCommands
        val finalEffectCount = working.effectCount + incomingEffects
        if (finalCommandCount > COMMAND_HARD_LIMIT || finalEffectCount > EFFECT_HARD_LIMIT) {
            fail("Host history admission exceeds a hard limit after safe compaction")
        }
        if (finalCommandCount > commandCeiling || finalEffectCount > effectCeiling) {
            fail("Host history reserve cannot be preserved by a safe command prefix")
        }

        val originalEffectsByID = aggregate.effectHistories.values
            .asSequence()
            .flatten()
            .associateBy(AndroidHostCommandEffect::effectID)
        val compacted = AndroidHostDurableAggregate(
            version = aggregate.version,
            commands = working.commands.toMap(),
            effectHistories = working.effectHistories.toMap(),
            lifecycleOwnership = aggregate.lifecycleOwnership,
            artifactLifecycle = aggregate.artifactLifecycle,
            tunnelPhase = aggregate.tunnelPhase,
            dedupeFloorUnixMs = working.commandFloorUnixMs,
            effectHistoryFloorUnixMs = working.effectFloorUnixMs,
        )
        return AndroidHostHistoryCompactionPlan(
            compactedAggregate = compacted,
            removedCommandLogicalIDs = working.removedCommands
                .sortedWith(compareBy({ aggregate.commands.getValue(it).createdUnixMs }, { it })),
            removedEffectIDs = working.removedEffects
                .sortedWith(compareBy({ originalEffectsByID.getValue(it).createdUnixMs }, { it })),
            commandSoftTargetReached =
                !commandSoftTriggered || finalCommandCount <= COMMAND_SOFT_TARGET,
            effectSoftTargetReached =
                !effectSoftTriggered || finalEffectCount <= EFFECT_SOFT_TARGET,
        )
    }

    private fun desiredRetainedCount(
        current: Int,
        incoming: Int,
        softTriggered: Boolean,
        softTarget: Int,
        ceiling: Int,
    ): Int = when {
        softTriggered -> (softTarget - incoming).coerceAtLeast(0)
        incoming > 0 && current + incoming > ceiling -> (ceiling - incoming).coerceAtLeast(0)
        else -> current
    }

    /**
     * Adds the next oldest command bucket and expands it until its effect floor is closed.
     * Returning null means every larger prefix is also unsafe.
     */
    private fun nextSafePrefix(
        current: WorkingHistory,
        pins: PinIndex,
        admission: AndroidHostHistoryAdmission,
    ): WorkingHistory? {
        val oldest = current.commands.values.minOfOrNull(AndroidHostCommandRecord::createdUnixMs)
            ?: return null
        var cutoff = oldest
        while (true) {
            val selected = current.commands.values
                .filter { command -> command.createdUnixMs <= cutoff }
            if (selected.isEmpty()) return null
            if (selected.any { command -> !isEvictable(current, command, pins) }) return null

            val selectedIDs = selected.mapTo(mutableSetOf()) { it.ref.logicalID }
            val selectedEffects = selectedIDs.asSequence()
                .flatMap { logicalID -> current.effectHistories.getValue(logicalID).asSequence() }
                .toList()
            val proposedEffectFloor = maxOf(
                current.effectFloorUnixMs,
                selectedEffects.maxOfOrNull(AndroidHostCommandEffect::createdUnixMs) ?: 0,
            )
            val effectFloorClosure = current.effectHistories.asSequence()
                .filter { (logicalID, history) ->
                    logicalID !in selectedIDs &&
                        history.any { effect -> effect.createdUnixMs <= proposedEffectFloor }
                }
                .map { (logicalID, _) -> current.commands.getValue(logicalID).createdUnixMs }
                .maxOrNull()
            if (effectFloorClosure != null && effectFloorClosure > cutoff) {
                cutoff = effectFloorClosure
                continue
            }

            if (admission.commandCreatedUnixMs.any { it <= cutoff }) return null
            if (admission.effectCreatedUnixMs.any { it <= proposedEffectFloor }) return null

            val nextCommands = LinkedHashMap(current.commands)
            val nextHistories = LinkedHashMap(current.effectHistories)
            val removedCommands = LinkedHashSet(current.removedCommands)
            val removedEffects = LinkedHashSet(current.removedEffects)
            selected.sortedWith(compareBy({ it.createdUnixMs }, { it.ref.logicalID })).forEach { command ->
                val logicalID = command.ref.logicalID
                nextCommands.remove(logicalID)
                nextHistories.remove(logicalID).orEmpty().forEach { effect ->
                    removedEffects += effect.effectID
                }
                removedCommands += logicalID
            }
            return WorkingHistory(
                commands = nextCommands,
                effectHistories = nextHistories,
                commandFloorUnixMs = cutoff,
                effectFloorUnixMs = proposedEffectFloor,
                removedCommands = removedCommands,
                removedEffects = removedEffects,
            )
        }
    }

    private fun isEvictable(
        history: WorkingHistory,
        command: AndroidHostCommandRecord,
        pins: PinIndex,
    ): Boolean {
        val logicalID = command.ref.logicalID
        val effects = history.effectHistories.getValue(logicalID)
        return command.state.terminal &&
            effects.all { it.state.terminal } &&
            logicalID !in pins.commandLogicalIDs &&
            effects.none { it.effectID in pins.effectIDs }
    }

    private fun validatePins(
        aggregate: AndroidHostDurableAggregate,
        pins: AndroidHostHistoryPins,
    ): PinIndex {
        val retainedEffects = aggregate.effectHistories.values
            .asSequence()
            .flatten()
            .associateBy(AndroidHostCommandEffect::effectID)
        val commands = buildSet {
            aggregate.lifecycleOwnership.executionOwner?.command?.ref?.logicalID?.let(::add)
            aggregate.lifecycleOwnership.reservedStop?.command?.ref?.logicalID?.let(::add)
        }.toMutableSet()
        val effects = mutableSetOf<String>()
        pins.values.forEach { pin ->
            when (val target = pin.target) {
                is AndroidHostHistoryPinTarget.Command -> {
                    if (target.logicalID !in aggregate.commands) {
                        fail("Host history pin names an absent command")
                    }
                    commands += target.logicalID
                }

                is AndroidHostHistoryPinTarget.Effect -> {
                    if (target.effectID !in retainedEffects) {
                        fail("Host history pin names an absent effect")
                    }
                    effects += target.effectID
                }
            }
        }
        return PinIndex(commands, effects)
    }

    private fun validateAdmissionTimes(
        aggregate: AndroidHostDurableAggregate,
        admission: AndroidHostHistoryAdmission,
    ) {
        if (admission.commandCreatedUnixMs.any { it <= aggregate.dedupeFloorUnixMs }) {
            fail("new Host command is at or below the eviction floor")
        }
        if (admission.effectCreatedUnixMs.any { it <= aggregate.effectHistoryFloorUnixMs }) {
            fail("new Host effect is at or below the eviction floor")
        }
    }

    private fun fail(message: String): Nothing = throw AndroidHostHistoryCompactionException(message)

    private data class PinIndex(
        val commandLogicalIDs: Set<String>,
        val effectIDs: Set<String>,
    )

    private data class WorkingHistory(
        val commands: LinkedHashMap<String, AndroidHostCommandRecord>,
        val effectHistories: LinkedHashMap<String, List<AndroidHostCommandEffect>>,
        val commandFloorUnixMs: Long,
        val effectFloorUnixMs: Long,
        val removedCommands: LinkedHashSet<String>,
        val removedEffects: LinkedHashSet<String>,
    ) {
        val effectCount: Int
            get() = effectHistories.values.sumOf(List<*>::size)

        companion object {
            fun from(aggregate: AndroidHostDurableAggregate) = WorkingHistory(
                commands = LinkedHashMap(aggregate.commands),
                effectHistories = LinkedHashMap(aggregate.effectHistories),
                commandFloorUnixMs = aggregate.dedupeFloorUnixMs,
                effectFloorUnixMs = aggregate.effectHistoryFloorUnixMs,
                removedCommands = linkedSetOf(),
                removedEffects = linkedSetOf(),
            )
        }
    }
}

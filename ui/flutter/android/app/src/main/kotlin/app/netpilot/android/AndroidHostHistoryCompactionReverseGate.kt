package app.netpilot.android

/**
 * Reverse-checks the logical history delta of two already-validated complete Host aggregates.
 *
 * The complete SQLite writer supplies its existing transaction-local predecessor/candidate.
 * This pure guard neither plans a business mutation nor grants execution authority: version,
 * artifact/native fences, effect transitions, final row equality and transaction commit remain
 * their original gates. A logical deletion must be the exact terminal, unpinned oldest command
 * prefix and carry both exact eviction floors; an arbitrary self-consistent snapshot is not proof
 * that its missing predecessor rows were safely compacted.
 */
internal object AndroidHostHistoryCompactionReverseGate {
    fun accepts(
        current: AndroidHostDurableAggregate,
        candidate: AndroidHostDurableAggregate,
        explicitPins: AndroidHostHistoryPins = AndroidHostHistoryPins(),
    ): Boolean {
        val currentEffects = current.effectHistories.values.asSequence().flatten()
            .associateBy(AndroidHostCommandEffect::effectID)
        val candidateEffects = candidate.effectHistories.values.asSequence().flatten()
            .associateBy(AndroidHostCommandEffect::effectID)
        val pins = AndroidHostHistoryPinPolicy.derive(current).values + explicitPins.values
        val pinnedCommands = mutableSetOf<String>()
        val pinnedEffects = mutableSetOf<String>()
        for (pin in pins) {
            when (val target = pin.target) {
                is AndroidHostHistoryPinTarget.Command -> {
                    if (target.logicalID !in current.commands) return false
                    pinnedCommands += target.logicalID
                }
                is AndroidHostHistoryPinTarget.Effect -> {
                    if (target.effectID !in currentEffects) return false
                    pinnedEffects += target.effectID
                }
            }
        }

        val removed = current.commands.keys - candidate.commands.keys
        for ((logicalID, command) in current.commands) {
            val history = current.effectHistories.getValue(logicalID)
            if (logicalID in removed) {
                if (!command.state.terminal || logicalID in pinnedCommands) return false
                if (history.any { !it.state.terminal || it.effectID in pinnedEffects }) return false
                // A removed effect identity may not be rebound as a supposedly new effect.
                if (history.any { it.effectID in candidateEffects }) return false
            } else {
                val retained = candidate.commands.getValue(logicalID)
                if (
                    retained.ref != command.ref ||
                    retained.canonicalPayload != command.canonicalPayload ||
                    retained.createdUnixMs != command.createdUnixMs
                ) return false
                val retainedHistory = candidate.effectHistories.getValue(logicalID)
                    .associateBy(AndroidHostCommandEffect::effectID)
                for (effect in history) {
                    val retainedEffect = retainedHistory[effect.effectID] ?: return false
                    if (
                        retainedEffect.ordinal != effect.ordinal ||
                        retainedEffect.commandRef != effect.commandRef ||
                        retainedEffect.kind != effect.kind ||
                        retainedEffect.createdUnixMs != effect.createdUnixMs
                    ) return false
                }
            }
        }

        val removedCommandMaximum = removed.maxOfOrNull {
            current.commands.getValue(it).createdUnixMs
        }
        if (removedCommandMaximum != null &&
            current.commands.any { (logicalID, command) ->
                (command.createdUnixMs <= removedCommandMaximum) != (logicalID in removed)
            }
        ) return false

        val removedEffectMaximum = removed.asSequence()
            .flatMap { current.effectHistories.getValue(it).asSequence() }
            .maxOfOrNull(AndroidHostCommandEffect::createdUnixMs)
        val commandFloor = maxOf(current.dedupeFloorUnixMs, removedCommandMaximum ?: 0)
        val effectFloor = maxOf(current.effectHistoryFloorUnixMs, removedEffectMaximum ?: 0)
        if (candidate.dedupeFloorUnixMs != commandFloor ||
            candidate.effectHistoryFloorUnixMs != effectFloor
        ) return false

        // Closure is proved against original creation times, not rewritten candidate timestamps.
        if (current.effectHistories.any { (logicalID, history) ->
                logicalID !in removed && history.any { it.createdUnixMs <= effectFloor }
            }
        ) return false
        if (candidate.commands.values.any { it.createdUnixMs <= commandFloor } ||
            candidateEffects.values.any { it.createdUnixMs <= effectFloor }
        ) return false
        return true
    }
}

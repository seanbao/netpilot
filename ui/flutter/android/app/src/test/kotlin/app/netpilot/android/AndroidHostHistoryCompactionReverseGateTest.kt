package app.netpilot.android

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidHostHistoryCompactionReverseGateTest {
    @Test
    fun productionAdmissionCompaction224To192IsAccepted() {
        val current = terminalAggregate(223)
        val incoming = command(10_000, FUTURE, terminal = false)
        val candidate = AndroidHostDurableAggregatePolicy.reserveAndComplete(
            aggregate = current, command = incoming, resultJSON = "{}", nowUnixMs = FUTURE,
        ).next
        assertTrue(candidate.commands.size == 192)
        assertTrue(gate(current, candidate))
    }

    @Test
    fun productionEffectFloorClosureCompactionIsAccepted() {
        val current = terminalAggregate(223, effectTime = { index ->
            when (index) {
                0 -> BASE + 10_000
                180 -> BASE + 1_000
                else -> BASE + 20_000 + index
            }
        })
        val plan = AndroidHostHistoryCompactionPolicy.plan(
            current, AndroidHostHistoryPinPolicy.derive(current), ordinaryAdmission(),
        )
        assertTrue(plan.removedCommandLogicalIDs.size >= 181)
        assertTrue(gate(current, plan.compactedAggregate))
    }

    @Test
    fun productionWholeTimestampBucketCompactionIsAccepted() {
        val current = terminalAggregate(223, commandTime = { if (it < 40) BASE else BASE + it })
        val plan = AndroidHostHistoryCompactionPolicy.plan(
            current, AndroidHostHistoryPinPolicy.derive(current), ordinaryAdmission(),
        )
        assertTrue(plan.removedCommandLogicalIDs.size >= 40)
        assertTrue(gate(current, plan.compactedAggregate))
    }

    @Test
    fun legalTwoCommandPrefixNeedNotTriggerSoftLimit() {
        val current = terminalAggregate(2)
        assertTrue(gate(current, remove(current, setOf(firstID(current)))))
    }

    @Test
    fun completeTerminalHistoryMayBeEvictedWithExactFloors() {
        val current = terminalAggregate(2)
        assertTrue(gate(current, remove(current, current.commands.keys)))
    }

    @Test
    fun omittedCommandFloorIsRejected() {
        val current = terminalAggregate(2)
        val candidate = remove(current, setOf(firstID(current))).copy(dedupeFloorUnixMs = 0)
        assertFalse(gate(current, candidate))
    }

    @Test
    fun omittedEffectFloorIsRejected() {
        val current = terminalAggregate(2)
        val candidate = remove(current, setOf(firstID(current))).copy(effectHistoryFloorUnixMs = 0)
        assertFalse(gate(current, candidate))
    }

    @Test
    fun interiorTerminalBucketDeletionIsRejected() {
        val current = terminalAggregate(3)
        val interior = current.commands.values.sortedBy { it.createdUnixMs }[1].ref.logicalID
        // Keeping old floors yields a valid aggregate, but does not prove a safe prefix.
        val candidate = current.copy(
            commands = current.commands - interior,
            effectHistories = current.effectHistories - interior,
        )
        assertFalse(gate(current, candidate))
    }

    @Test
    fun splitSameTimestampBucketIsRejected() {
        val current = terminalAggregate(3, commandTime = { BASE })
        val id = firstID(current)
        val candidate = current.copy(commands = current.commands - id, effectHistories = current.effectHistories - id)
        assertFalse(gate(current, candidate))
    }

    @Test
    fun noDeletionCannotRaiseCommandFloor() {
        val current = terminalAggregate(2)
        assertFalse(gate(current, current.copy(dedupeFloorUnixMs = BASE - 1)))
    }

    @Test
    fun noDeletionCannotRaiseEffectFloor() {
        val current = terminalAggregate(2)
        assertFalse(gate(current, current.copy(effectHistoryFloorUnixMs = BASE + 999)))
    }

    @Test
    fun noDeletionCannotRegressEitherFloor() {
        val current = terminalAggregate(2).copy(dedupeFloorUnixMs = BASE - 10, effectHistoryFloorUnixMs = BASE + 990)
        assertFalse(gate(current, current.copy(dedupeFloorUnixMs = BASE - 11)))
        assertFalse(gate(current, current.copy(effectHistoryFloorUnixMs = BASE + 989)))
    }

    @Test
    fun compactionCannotRaiseFloorsBeyondRemovedMaxima() {
        val current = terminalAggregate(3, commandTime = { BASE + it * 10 })
        val exact = remove(current, setOf(firstID(current)))
        assertFalse(gate(current, exact.copy(dedupeFloorUnixMs = exact.dedupeFloorUnixMs + 1)))
        // Remaining effects are separated in time, leaving room for a structurally valid overraise.
        val spread = terminalAggregate(3, effectTime = { BASE + 1_000 + it * 10 })
        val exactSpread = remove(spread, setOf(firstID(spread)))
        assertFalse(gate(spread, exactSpread.copy(effectHistoryFloorUnixMs = exactSpread.effectHistoryFloorUnixMs + 1)))
    }

    @Test
    fun survivingCommandCannotLoseAnyOldEffect() {
        val current = terminalAggregate(2)
        val id = firstID(current)
        val candidate = current.copy(effectHistories = current.effectHistories + (id to emptyList()))
        assertFalse(gate(current, candidate))
    }

    @Test
    fun survivingEffectCreationTimeRewriteCannotHideClosureViolation() {
        val current = terminalAggregate(2, effectTime = { if (it == 0) BASE + 2_000 else BASE + 1_000 })
        val id = firstID(current)
        val survivorID = (current.commands.keys - id).single()
        val survivor = current.effectHistories.getValue(survivorID).single()
        val rewritten = survivor.copy(
            createdUnixMs = BASE + 3_000,
            updatedUnixMs = BASE + 3_002,
            terminalUnixMs = BASE + 3_002,
        )
        val candidate = current.copy(
            commands = current.commands - id,
            effectHistories = mapOf(survivorID to listOf(rewritten)),
            dedupeFloorUnixMs = current.commands.getValue(id).createdUnixMs,
            effectHistoryFloorUnixMs = BASE + 2_000,
        )
        assertFalse(gate(current, candidate))
    }

    @Test
    fun survivingEffectIDRewriteIsRejected() {
        val command = command(1, BASE, terminal = false)
        val original = ready(command.ref, 1, BASE + 1_000)
        val id = command.ref.logicalID
        val current = aggregate(mapOf(id to command), mapOf(id to listOf(original)))
        val rewritten = original.copy(effectID = effectID(99))
        assertFalse(gate(current, current.copy(effectHistories = mapOf(id to listOf(rewritten)))))
    }

    @Test
    fun survivingCommandCanonicalIdentityRewriteIsRejected() {
        val current = terminalAggregate(1)
        val id = firstID(current)
        val rewritten = current.commands.getValue(id).copy(canonicalPayload = "{\"changed\":true}")
        assertFalse(gate(current, current.copy(commands = mapOf(id to rewritten))))
    }

    @Test
    fun eachExplicitPinReasonRejectsItsTerminalPrefix() {
        val current = terminalAggregate(2)
        val id = firstID(current)
        val effect = current.effectHistories.getValue(id).single()
        val candidate = remove(current, setOf(id))
        AndroidHostHistoryPinReason.entries.forEach { reason ->
            assertFalse(AndroidHostHistoryCompactionReverseGate.accepts(
                current, candidate, AndroidHostHistoryPins(setOf(AndroidHostHistoryPin(
                    reason, AndroidHostHistoryPinTarget.Command(id),
                ))),
            ))
            assertFalse(AndroidHostHistoryCompactionReverseGate.accepts(
                current, candidate, AndroidHostHistoryPins(setOf(AndroidHostHistoryPin(
                    reason, AndroidHostHistoryPinTarget.Effect(effect.effectID),
                ))),
            ))
        }
    }

    @Test
    fun absentExplicitPinFailsClosed() {
        val current = terminalAggregate(1)
        assertFalse(AndroidHostHistoryCompactionReverseGate.accepts(
            current, current, AndroidHostHistoryPins(setOf(AndroidHostHistoryPin(
                AndroidHostHistoryPinReason.NativeReceipt,
                AndroidHostHistoryPinTarget.Effect(effectID(99)),
            ))),
        ))
    }

    @Test
    fun nonterminalEffectFreeCommandCannotBeDiscarded() {
        val open = command(1, BASE, terminal = false)
        val current = aggregate(mapOf(open.ref.logicalID to open), mapOf(open.ref.logicalID to emptyList()))
        assertFalse(gate(current, aggregate(emptyMap(), emptyMap())))
    }

    @Test
    fun readyAndClaimedWorkCannotBeDiscardedOrPartiallyRemoved() {
        val command = command(1, BASE, terminal = false)
        val ready = ready(command.ref, index = 1, created = BASE + 1_000)
        val claim = claim(ready)
        listOf(ready, claim.effect).forEach { effect ->
            val current = aggregate(mapOf(command.ref.logicalID to command), mapOf(command.ref.logicalID to listOf(effect)))
            assertFalse(gate(current, aggregate(emptyMap(), emptyMap())))
            assertFalse(gate(current, current.copy(effectHistories = mapOf(command.ref.logicalID to emptyList()))))
        }
    }

    @Test
    fun noCompactionClaimAndSettlementKeepOriginalIdentityAndAreAccepted() {
        val command = command(1, BASE, terminal = false)
        val ready = ready(command.ref, index = 1, created = BASE + 1_000)
        val claim = claim(ready)
        val initial = aggregate(mapOf(command.ref.logicalID to command), mapOf(command.ref.logicalID to listOf(ready)))
        val claimed = initial.copy(effectHistories = mapOf(command.ref.logicalID to listOf(claim.effect)))
        val settled = claimed.copy(effectHistories = mapOf(command.ref.logicalID to listOf(settle(claim, 1))))
        assertTrue(gate(initial, claimed))
        assertTrue(gate(claimed, settled))
    }

    @Test
    fun originalSettleAndEnqueueBusinessMutationWithCompactionIsAccepted() {
        val terminal = terminalAggregate(223)
        val open = command(10_000, BASE + 100_000, terminal = false)
        val claim = claim(ready(open.ref, 10_000, FUTURE - 3))
        val current = terminal.copy(
            commands = terminal.commands + (open.ref.logicalID to open),
            effectHistories = terminal.effectHistories + (open.ref.logicalID to listOf(claim.effect)),
        )
        val candidate = AndroidHostDurableAggregatePolicy.settleAndEnqueue(
            aggregate = current,
            effectID = claim.effect.effectID,
            proof = proof(claim, 10_000),
            nextSpec = AndroidHostDurableEffectSpec(effectID(10_001), AndroidHostCommandEffectKind.PublishNotification),
            nowUnixMs = FUTURE,
        ).next
        assertTrue(gate(current, candidate))
    }

    @Test
    fun appendEffectToExistingCommandWithoutDeletingHistoryIsAccepted() {
        val command = command(1, BASE, terminal = false)
        val first = settle(claim(ready(command.ref, 1, BASE + 1_000)), 1)
        val current = aggregate(mapOf(command.ref.logicalID to command), mapOf(command.ref.logicalID to listOf(first)))
        val candidate = AndroidHostDurableAggregatePolicy.enqueueEffect(
            aggregate = current, commandRef = command.ref,
            spec = AndroidHostDurableEffectSpec(effectID(2), AndroidHostCommandEffectKind.PublishNotification),
            nowUnixMs = FUTURE,
        ).next
        assertTrue(gate(current, candidate))
    }

    @Test
    fun newEffectCannotReuseAnIdentityOfAnotherCompactedCommand() {
        val current = terminalAggregate(2)
        val removed = firstID(current)
        val retained = (current.commands.keys - removed).single()
        val oldRemovedEffect = current.effectHistories.getValue(removed).single()
        val retainedEffect = current.effectHistories.getValue(retained).single()
        val rebound = ready(current.commands.getValue(retained).ref, 99, FUTURE).copy(
            effectID = oldRemovedEffect.effectID, ordinal = 2,
        )
        val openRetained = current.commands.getValue(retained).copy(
            state = AndroidHostCommandState.Running, phase = AndroidHostCommandPhase.Dispatched,
            terminalUnixMs = null, resultJSON = null,
        )
        val candidate = remove(current, setOf(removed)).copy(
            commands = mapOf(retained to openRetained),
            effectHistories = mapOf(retained to listOf(retainedEffect, rebound)),
        )
        assertFalse(gate(current, candidate))
    }

    private fun gate(current: AndroidHostDurableAggregate, candidate: AndroidHostDurableAggregate) =
        AndroidHostHistoryCompactionReverseGate.accepts(current, candidate)

    private fun ordinaryAdmission() = AndroidHostHistoryAdmission(
        AndroidHostHistoryAdmissionMode.OrdinaryPublicCommand,
        commandCreatedUnixMs = listOf(FUTURE),
    )

    private fun firstID(value: AndroidHostDurableAggregate) =
        value.commands.values.minBy { it.createdUnixMs }.ref.logicalID

    private fun remove(value: AndroidHostDurableAggregate, ids: Set<String>): AndroidHostDurableAggregate {
        val removedEffects = ids.flatMap { value.effectHistories.getValue(it) }
        return value.copy(
            commands = value.commands - ids,
            effectHistories = value.effectHistories - ids,
            dedupeFloorUnixMs = maxOf(value.dedupeFloorUnixMs, ids.maxOf { value.commands.getValue(it).createdUnixMs }),
            effectHistoryFloorUnixMs = maxOf(value.effectHistoryFloorUnixMs, removedEffects.maxOfOrNull { it.createdUnixMs } ?: 0),
        )
    }

    private fun terminalAggregate(
        count: Int,
        commandTime: (Int) -> Long = { BASE + it },
        effectTime: (Int) -> Long = { BASE + 1_000 + it },
    ): AndroidHostDurableAggregate {
        val commands = linkedMapOf<String, AndroidHostCommandRecord>()
        val histories = linkedMapOf<String, List<AndroidHostCommandEffect>>()
        repeat(count) { index ->
            val command = command(index + 1, commandTime(index), terminal = true)
            commands[command.ref.logicalID] = command
            histories[command.ref.logicalID] = listOf(settle(claim(ready(command.ref, index + 1, effectTime(index))), index + 1))
        }
        return aggregate(commands, histories)
    }

    private fun aggregate(
        commands: Map<String, AndroidHostCommandRecord>,
        histories: Map<String, List<AndroidHostCommandEffect>>,
    ) = AndroidHostDurableAggregate(
        version = AndroidHostStateVersion("h1:${"1".repeat(32)}", 7),
        commands = commands, effectHistories = histories,
        lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
        artifactLifecycle = AndroidTunnelArtifactLifecycle.empty(), tunnelPhase = null,
    )

    private fun command(index: Int, created: Long, terminal: Boolean): AndroidHostCommandRecord {
        val ref = AndroidHostCommandRef(
            logicalID = "m1:$created:${created + 1_000_000}:${hex(index)}",
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            payloadFingerprint = "sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a",
            createdUnixMs = created, expiresUnixMs = created + 1_000_000,
        )
        return AndroidHostCommandRecord(
            ref = ref, canonicalPayload = "{}",
            phase = if (terminal) AndroidHostCommandPhase.Settled else AndroidHostCommandPhase.Dispatched,
            state = if (terminal) AndroidHostCommandState.Committed else AndroidHostCommandState.Running,
            createdUnixMs = created, updatedUnixMs = created + 100,
            terminalUnixMs = (created + 100).takeIf { terminal },
            resultJSON = "{}".takeIf { terminal },
        )
    }

    private fun ready(ref: AndroidHostCommandRef, index: Int, created: Long) =
        AndroidHostCommandEffectPolicy.ready(
            effectID = effectID(index), commandRef = ref,
            kind = AndroidHostCommandEffectKind.PublishNotification, nowUnixMs = created,
        )

    private fun claim(ready: AndroidHostCommandEffect) = AndroidHostCommandEffectPolicy.claim(
        effect = ready, leaseOwner = "reverse-gate-worker",
        leaseUntilUnixMs = ready.createdUnixMs + 10_000, nowUnixMs = ready.createdUnixMs + 1,
    )

    private fun proof(claim: AndroidHostCommandEffectClaimResult, index: Int) = AndroidHostCommandEffectProof(
        proofID = "p1:${hex(index)}", claim = claim.claim,
        outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
        observedUnixMs = claim.effect.createdUnixMs + 2,
        externalWitnessID = "notification:reverse-gate:$index",
    )

    private fun settle(claim: AndroidHostCommandEffectClaimResult, index: Int) =
        AndroidHostCommandEffectPolicy.settle(
            claim.effect, proof(claim, index), nowUnixMs = claim.effect.createdUnixMs + 2,
        ).effect

    private fun effectID(index: Int) = "e1:${hex(index)}"
    private fun hex(index: Int) = index.toString(16).padStart(32, '0')

    private companion object {
        const val BASE = 1_735_689_600_000L
        const val FUTURE = BASE + 900_000
    }
}

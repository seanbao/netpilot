package app.netpilot.android

import kotlin.random.Random
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidHostHistoryCompactionPolicyTest {
    @Test
    fun commandHardLimitAccepts255And256AndRejects257() {
        assertEquals(255, aggregate(commandCount = 255).commands.size)
        assertEquals(256, aggregate(commandCount = 256).commands.size)
        assertThrows(AndroidHostDurableAggregateException::class.java) {
            aggregate(commandCount = 257)
        }
    }

    @Test
    fun effectHardLimitAccepts2047And2048AndRejects2049() {
        assertEquals(2_047, aggregate(commandCount = 223, effectCount = 2_047).effectCount())
        assertEquals(2_048, aggregate(commandCount = 223, effectCount = 2_048).effectCount())
        assertThrows(AndroidHostDurableAggregateException::class.java) {
            aggregate(commandCount = 223, effectCount = 2_049)
        }
    }

    @Test
    fun projectedCommandHighWaterCompacts223PlusOneTo192() {
        val current = aggregate(commandCount = 223)
        val plan = planOrdinary(current, commandTime = FUTURE)

        assertTrue(plan.changed)
        assertTrue(plan.commandSoftTargetReached)
        assertEquals(191, plan.compactedAggregate.commands.size)
        assertEquals(192, plan.compactedAggregate.commands.size + 1)
        assertEquals(32, plan.removedCommandLogicalIDs.size)
        assertEquals(current.version, plan.compactedAggregate.version)
        assertEquals(
            current.commands.getValue(plan.removedCommandLogicalIDs.last()).createdUnixMs,
            plan.compactedAggregate.dedupeFloorUnixMs,
        )
    }

    @Test
    fun projectedEffectHighWaterCompacts1791PlusOneToAtMost1536ByWholeCommands() {
        val current = aggregate(commandCount = 200, effectCount = 1_791)
        val plan = AndroidHostHistoryCompactionPolicy.plan(
            aggregate = current,
            pins = AndroidHostHistoryPins(),
            admission = AndroidHostHistoryAdmission.advanceRetainedWork(
                effectCreatedUnixMs = listOf(FUTURE),
            ),
        )

        assertTrue(plan.changed)
        assertTrue(plan.effectSoftTargetReached)
        assertTrue(plan.compactedAggregate.effectCount() + 1 <= 1_536)
        assertEquals(
            plan.removedCommandLogicalIDs.toSet(),
            current.commands.keys - plan.compactedAggregate.commands.keys,
        )
        plan.removedCommandLogicalIDs.forEach { logicalID ->
            assertTrue(logicalID !in plan.compactedAggregate.effectHistories)
        }
        assertEquals(
            plan.removedEffectIDs.maxOf { current.effect(it).createdUnixMs },
            plan.compactedAggregate.effectHistoryFloorUnixMs,
        )
        assertTrue(
            plan.compactedAggregate.effectHistories.values
                .flatten()
                .all { it.createdUnixMs > plan.compactedAggregate.effectHistoryFloorUnixMs },
        )
    }

    @Test
    fun sameTimestampCommandBucketIsNeverSplit() {
        val current = aggregate(
            commandCount = 223,
            commandTime = { index -> if (index < 40) BASE else BASE + index },
        )
        val oldestBucket = current.commands.values
            .filter { it.createdUnixMs == BASE }
            .mapTo(mutableSetOf()) { it.ref.logicalID }

        val plan = planOrdinary(current, commandTime = FUTURE)

        assertTrue(oldestBucket.all { it in plan.removedCommandLogicalIDs })
        assertTrue(plan.removedCommandLogicalIDs.size >= oldestBucket.size)
        assertEquals(183, plan.compactedAggregate.commands.size)
        assertEquals(BASE, plan.compactedAggregate.dedupeFloorUnixMs)
    }

    @Test
    fun everyPinReasonBlocksItsExactOldestCommandOrEffect() {
        val current = aggregate(commandCount = 223, effectCount = 223)
        val oldest = current.commands.values.minBy(AndroidHostCommandRecord::createdUnixMs)
        val oldestEffect = current.effectHistories.getValue(oldest.ref.logicalID).single()

        AndroidHostHistoryPinReason.entries.forEachIndexed { index, reason ->
            val target = if (index % 2 == 0) {
                AndroidHostHistoryPinTarget.Command(oldest.ref.logicalID)
            } else {
                AndroidHostHistoryPinTarget.Effect(oldestEffect.effectID)
            }
            val plan = AndroidHostHistoryCompactionPolicy.plan(
                aggregate = current,
                pins = AndroidHostHistoryPins(setOf(AndroidHostHistoryPin(reason, target))),
                admission = ordinaryAdmission(FUTURE),
            )

            assertFalse(plan.changed)
            assertFalse(plan.commandSoftTargetReached)
            assertEquals(current.dedupeFloorUnixMs, plan.compactedAggregate.dedupeFloorUnixMs)
            assertEquals(current.effectHistoryFloorUnixMs, plan.compactedAggregate.effectHistoryFloorUnixMs)
        }
    }

    @Test
    fun nonTerminalOldestCommandBlocksEveryLargerPrefix() {
        val terminal = aggregate(commandCount = 222)
        val open = runningCommand(commandRef(index = 10_000, createdUnixMs = BASE - 1))
        val current = aggregateFrom(
            commands = terminal.commands + (open.ref.logicalID to open),
            histories = terminal.effectHistories + (open.ref.logicalID to emptyList()),
        )

        val plan = planOrdinary(current, commandTime = FUTURE)

        assertFalse(plan.changed)
        assertFalse(plan.commandSoftTargetReached)
        assertTrue(open.ref.logicalID in plan.compactedAggregate.commands)
    }

    @Test
    fun noSafePrefixRejectsOrdinaryAdmissionWhenReserveWouldBeConsumed() {
        val current = aggregate(commandCount = 248)
        val oldest = current.commands.values.minBy(AndroidHostCommandRecord::createdUnixMs)
        val pin = AndroidHostHistoryPin(
            AndroidHostHistoryPinReason.Lifecycle,
            AndroidHostHistoryPinTarget.Command(oldest.ref.logicalID),
        )

        assertThrows(AndroidHostHistoryCompactionException::class.java) {
            AndroidHostHistoryCompactionPolicy.plan(
                current,
                AndroidHostHistoryPins(setOf(pin)),
                ordinaryAdmission(FUTURE),
            )
        }
    }

    @Test
    fun ordinaryAdmissionCannotContinueWhenEffectReserveIsAlreadyConsumed() {
        val current = aggregate(commandCount = 223, effectCount = 1_985)
        val oldestEffect = current.effectHistories.values.first().first()
        val pin = AndroidHostHistoryPin(
            AndroidHostHistoryPinReason.NativeReceipt,
            AndroidHostHistoryPinTarget.Effect(oldestEffect.effectID),
        )

        assertThrows(AndroidHostHistoryCompactionException::class.java) {
            AndroidHostHistoryCompactionPolicy.plan(
                current,
                AndroidHostHistoryPins(setOf(pin)),
                ordinaryAdmission(FUTURE),
            )
        }
    }

    @Test
    fun restoreCanUseFinalCommandSlotButCannotExceedHardLimit() {
        val at255 = aggregate(commandCount = 255)
        val oldest = at255.commands.values.minBy(AndroidHostCommandRecord::createdUnixMs)
        val blockingPins = AndroidHostHistoryPins(
            setOf(
                AndroidHostHistoryPin(
                    AndroidHostHistoryPinReason.Artifact,
                    AndroidHostHistoryPinTarget.Command(oldest.ref.logicalID),
                ),
            ),
        )
        val restore = AndroidHostHistoryAdmission(
            mode = AndroidHostHistoryAdmissionMode.RestoreNativeRuntimeCritical,
            commandCreatedUnixMs = listOf(FUTURE),
        )

        val accepted = AndroidHostHistoryCompactionPolicy.plan(at255, blockingPins, restore)
        assertFalse(accepted.changed)
        assertEquals(256, accepted.compactedAggregate.commands.size + 1)

        val at256 = aggregate(commandCount = 256)
        val at256Oldest = at256.commands.values.minBy(AndroidHostCommandRecord::createdUnixMs)
        assertThrows(AndroidHostHistoryCompactionException::class.java) {
            AndroidHostHistoryCompactionPolicy.plan(
                at256,
                AndroidHostHistoryPins(
                    setOf(
                        AndroidHostHistoryPin(
                            AndroidHostHistoryPinReason.Artifact,
                            AndroidHostHistoryPinTarget.Command(at256Oldest.ref.logicalID),
                        ),
                    ),
                ),
                restore,
            )
        }
    }

    @Test
    fun restoreCanUseReservedEffectCapacityForItsFirstEffect() {
        val current = aggregate(commandCount = 223, effectCount = 2_047)
        val oldestEffect = current.effectHistories.values.first().first()
        val pins = AndroidHostHistoryPins(
            setOf(
                AndroidHostHistoryPin(
                    AndroidHostHistoryPinReason.NativeReceipt,
                    AndroidHostHistoryPinTarget.Effect(oldestEffect.effectID),
                ),
            ),
        )
        val admission = AndroidHostHistoryAdmission(
            mode = AndroidHostHistoryAdmissionMode.RestoreNativeRuntimeCritical,
            commandCreatedUnixMs = listOf(FUTURE),
            effectCreatedUnixMs = listOf(FUTURE),
        )

        val accepted = AndroidHostHistoryCompactionPolicy.plan(current, pins, admission)

        assertFalse(accepted.changed)
        assertEquals(224, accepted.compactedAggregate.commands.size + 1)
        assertEquals(2_048, accepted.compactedAggregate.effectCount() + 1)
    }

    @Test
    fun retainedWorkCanUseFinalEffectSlotButCannotExceedHardLimit() {
        val at2047 = aggregate(commandCount = 223, effectCount = 2_047)
        val oldestEffect = at2047.effectHistories.values.first().first()
        val pins = AndroidHostHistoryPins(
            setOf(
                AndroidHostHistoryPin(
                    AndroidHostHistoryPinReason.NativeReceipt,
                    AndroidHostHistoryPinTarget.Effect(oldestEffect.effectID),
                ),
            ),
        )
        val admission = AndroidHostHistoryAdmission.advanceRetainedWork(listOf(FUTURE))

        val accepted = AndroidHostHistoryCompactionPolicy.plan(at2047, pins, admission)
        assertFalse(accepted.changed)
        assertEquals(2_048, accepted.compactedAggregate.effectCount() + 1)

        val at2048 = aggregate(commandCount = 223, effectCount = 2_048)
        val at2048Oldest = at2048.effectHistories.values.first().first()
        assertThrows(AndroidHostHistoryCompactionException::class.java) {
            AndroidHostHistoryCompactionPolicy.plan(
                at2048,
                AndroidHostHistoryPins(
                    setOf(
                        AndroidHostHistoryPin(
                            AndroidHostHistoryPinReason.NativeReceipt,
                            AndroidHostHistoryPinTarget.Effect(at2048Oldest.effectID),
                        ),
                    ),
                ),
                admission,
            )
        }
    }

    @Test
    fun floorsAdvanceMonotonicallyAndRejectRowsAtTheFloor() {
        val current = aggregate(
            commandCount = 223,
            effectCount = 223,
            commandFloorUnixMs = BASE - 2,
            effectFloorUnixMs = EFFECT_BASE - 2,
        )
        val first = planOrdinary(current, commandTime = FUTURE, effectTime = FUTURE)
        val compacted = first.compactedAggregate

        assertTrue(compacted.dedupeFloorUnixMs > current.dedupeFloorUnixMs)
        assertTrue(compacted.effectHistoryFloorUnixMs > current.effectHistoryFloorUnixMs)
        assertTrue(compacted.commands.values.all { it.createdUnixMs > compacted.dedupeFloorUnixMs })
        assertTrue(
            compacted.effectHistories.values.flatten()
                .all { it.createdUnixMs > compacted.effectHistoryFloorUnixMs },
        )

        val replay = AndroidHostHistoryCompactionPolicy.plan(
            compacted,
            AndroidHostHistoryPins(),
            AndroidHostHistoryAdmission.advanceRetainedWork(),
        )
        assertFalse(replay.changed)
        assertEquals(compacted.dedupeFloorUnixMs, replay.compactedAggregate.dedupeFloorUnixMs)
        assertEquals(compacted.effectHistoryFloorUnixMs, replay.compactedAggregate.effectHistoryFloorUnixMs)

        assertThrows(AndroidHostHistoryCompactionException::class.java) {
            AndroidHostHistoryCompactionPolicy.plan(
                compacted,
                AndroidHostHistoryPins(),
                ordinaryAdmission(compacted.dedupeFloorUnixMs),
            )
        }
        assertThrows(AndroidHostHistoryCompactionException::class.java) {
            AndroidHostHistoryCompactionPolicy.plan(
                compacted,
                AndroidHostHistoryPins(),
                AndroidHostHistoryAdmission.advanceRetainedWork(
                    listOf(compacted.effectHistoryFloorUnixMs),
                ),
            )
        }
    }

    @Test
    fun effectFloorClosureExpandsTheCommandPrefixWithoutLeavingAnOlderEffect() {
        val current = aggregate(
            commandCount = 223,
            effectCount = 223,
            effectTime = { _, commandIndex ->
                when (commandIndex) {
                    0 -> EFFECT_BASE + 10_000
                    180 -> EFFECT_BASE
                    else -> EFFECT_BASE + 20_000 + commandIndex
                }
            },
        )
        val closureCommand = current.commands.values.sortedBy { it.createdUnixMs }[180]

        val plan = planOrdinary(current, commandTime = FUTURE)

        assertTrue(closureCommand.ref.logicalID in plan.removedCommandLogicalIDs)
        assertTrue(plan.removedCommandLogicalIDs.size >= 181)
        assertTrue(
            plan.compactedAggregate.effectHistories.values.flatten()
                .all { it.createdUnixMs > plan.compactedAggregate.effectHistoryFloorUnixMs },
        )
    }

    @Test
    fun pinInsideEffectFloorClosureRejectsARequiredPrefix() {
        val current = aggregate(
            commandCount = 248,
            effectCount = 248,
            effectTime = { _, commandIndex ->
                when (commandIndex) {
                    0 -> EFFECT_BASE + 10_000
                    220 -> EFFECT_BASE
                    else -> EFFECT_BASE + 20_000 + commandIndex
                }
            },
        )
        val closureCommand = current.commands.values.sortedBy { it.createdUnixMs }[220]

        assertThrows(AndroidHostHistoryCompactionException::class.java) {
            AndroidHostHistoryCompactionPolicy.plan(
                current,
                AndroidHostHistoryPins(
                    setOf(
                        AndroidHostHistoryPin(
                            AndroidHostHistoryPinReason.PostCommit,
                            AndroidHostHistoryPinTarget.Command(closureCommand.ref.logicalID),
                        ),
                    ),
                ),
                ordinaryAdmission(FUTURE),
            )
        }
    }

    @Test
    fun projectedRowAtOldestBucketTimeCannotBeSplitFromThatBucket() {
        val current = aggregate(commandCount = 248)

        assertThrows(AndroidHostHistoryCompactionException::class.java) {
            AndroidHostHistoryCompactionPolicy.plan(
                current,
                AndroidHostHistoryPins(),
                ordinaryAdmission(BASE),
            )
        }
    }

    @Test
    fun unknownPinFailsClosed() {
        val current = aggregate(commandCount = 1)
        assertThrows(AndroidHostHistoryCompactionException::class.java) {
            AndroidHostHistoryCompactionPolicy.plan(
                current,
                AndroidHostHistoryPins(
                    setOf(
                        AndroidHostHistoryPin(
                            AndroidHostHistoryPinReason.Permission,
                            AndroidHostHistoryPinTarget.Effect("e1:${"f".repeat(32)}"),
                        ),
                    ),
                ),
                ordinaryAdmission(FUTURE),
            )
        }
    }

    @Test
    fun randomizedModelDeletesOnlyACompleteUnblockedOldestPrefixDeterministically() {
        val random = Random(0x4e657450)
        repeat(100) { iteration ->
            val count = random.nextInt(223, 248)
            val bucketWidths = mutableListOf<Int>()
            var remaining = count
            while (remaining > 0) {
                val width = random.nextInt(1, minOf(8, remaining) + 1)
                bucketWidths += width
                remaining -= width
            }
            val times = buildList {
                bucketWidths.forEachIndexed { bucket, width -> repeat(width) { add(BASE + bucket) } }
            }
            val current = aggregate(commandCount = count, commandTime = times::get)
            val commandsByTime = current.commands.values.groupBy { it.createdUnixMs }.toSortedMap()
            val blockedBucket = random.nextInt(commandsByTime.size + 1)
            val blocked = commandsByTime.values.elementAtOrNull(blockedBucket)?.first()
            val pins = blocked?.let { command ->
                AndroidHostHistoryPins(
                    setOf(
                        AndroidHostHistoryPin(
                            AndroidHostHistoryPinReason.Lifecycle,
                            AndroidHostHistoryPinTarget.Command(command.ref.logicalID),
                        ),
                    ),
                )
            } ?: AndroidHostHistoryPins()

            val first = AndroidHostHistoryCompactionPolicy.plan(
                current,
                pins,
                ordinaryAdmission(FUTURE + iteration),
            )
            val second = AndroidHostHistoryCompactionPolicy.plan(
                current,
                pins,
                ordinaryAdmission(FUTURE + iteration),
            )

            assertEquals(first, second)
            val removed = first.removedCommandLogicalIDs.toSet()
            var encounteredRetainedBucket = false
            commandsByTime.values.forEach { bucket ->
                val removedInBucket = bucket.count { it.ref.logicalID in removed }
                assertTrue(removedInBucket == 0 || removedInBucket == bucket.size)
                if (removedInBucket == 0) encounteredRetainedBucket = true
                if (encounteredRetainedBucket) assertEquals(0, removedInBucket)
            }
            blocked?.let { assertTrue(it.ref.logicalID in first.compactedAggregate.commands) }
            assertEquals(current.version, first.compactedAggregate.version)
        }
    }

    private fun planOrdinary(
        aggregate: AndroidHostDurableAggregate,
        commandTime: Long,
        effectTime: Long? = null,
    ): AndroidHostHistoryCompactionPlan = AndroidHostHistoryCompactionPolicy.plan(
        aggregate = aggregate,
        pins = AndroidHostHistoryPins(),
        admission = ordinaryAdmission(commandTime, effectTime),
    )

    private fun ordinaryAdmission(
        commandTime: Long,
        effectTime: Long? = null,
    ) = AndroidHostHistoryAdmission(
        mode = AndroidHostHistoryAdmissionMode.OrdinaryPublicCommand,
        commandCreatedUnixMs = listOf(commandTime),
        effectCreatedUnixMs = effectTime?.let(::listOf).orEmpty(),
    )

    private fun aggregate(
        commandCount: Int,
        effectCount: Int = 0,
        commandTime: (Int) -> Long = { BASE + it },
        effectTime: (Int, Int) -> Long = { effectIndex, _ -> EFFECT_BASE + effectIndex },
        commandFloorUnixMs: Long = 0,
        effectFloorUnixMs: Long = 0,
    ): AndroidHostDurableAggregate {
        require(commandCount > 0 || effectCount == 0)
        val commands = linkedMapOf<String, AndroidHostCommandRecord>()
        val histories = linkedMapOf<String, List<AndroidHostCommandEffect>>()
        var nextEffect = 0
        repeat(commandCount) { commandIndex ->
            val ref = commandRef(commandIndex, commandTime(commandIndex))
            val count = effectCount / commandCount + if (commandIndex < effectCount % commandCount) 1 else 0
            val effects = buildList {
                repeat(count) { ordinalIndex ->
                    val effectIndex = nextEffect++
                    add(
                        terminalEffect(
                            commandRef = ref,
                            ordinal = ordinalIndex + 1L,
                            createdUnixMs = effectTime(effectIndex, commandIndex),
                            index = effectIndex,
                        ),
                    )
                }
            }
            val command = terminalCommand(ref)
            commands[ref.logicalID] = command
            histories[ref.logicalID] = effects
        }
        return aggregateFrom(
            commands,
            histories,
            commandFloorUnixMs,
            effectFloorUnixMs,
        )
    }

    private fun aggregateFrom(
        commands: Map<String, AndroidHostCommandRecord>,
        histories: Map<String, List<AndroidHostCommandEffect>>,
        commandFloorUnixMs: Long = 0,
        effectFloorUnixMs: Long = 0,
    ) = AndroidHostDurableAggregate(
        version = AndroidHostStateVersion(HOST_LINEAGE, 7),
        commands = commands,
        effectHistories = histories,
        lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
        artifactLifecycle = AndroidTunnelArtifactLifecycle.empty(),
        tunnelPhase = null,
        dedupeFloorUnixMs = commandFloorUnixMs,
        effectHistoryFloorUnixMs = effectFloorUnixMs,
    )

    private fun commandRef(index: Int, createdUnixMs: Long): AndroidHostCommandRef {
        val nonce = hex(index + 1, 32)
        return AndroidHostCommandRef(
            logicalID = "m1:$createdUnixMs:${createdUnixMs + 1_000_000}:$nonce",
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            payloadFingerprint = "sha256:${hex(index + 1, 64)}",
            createdUnixMs = createdUnixMs,
            expiresUnixMs = createdUnixMs + 1_000_000,
        )
    }

    private fun terminalCommand(ref: AndroidHostCommandRef) = AndroidHostCommandRecord(
        ref = ref,
        canonicalPayload = "{}",
        phase = AndroidHostCommandPhase.Settled,
        state = AndroidHostCommandState.Committed,
        createdUnixMs = ref.createdUnixMs,
        updatedUnixMs = FUTURE,
        terminalUnixMs = FUTURE,
        resultJSON = "{}",
    )

    private fun runningCommand(ref: AndroidHostCommandRef) = AndroidHostCommandRecord(
        ref = ref,
        canonicalPayload = "{}",
        phase = AndroidHostCommandPhase.Preparing,
        state = AndroidHostCommandState.Running,
        createdUnixMs = ref.createdUnixMs,
        updatedUnixMs = ref.createdUnixMs,
        terminalUnixMs = null,
    )

    private fun terminalEffect(
        commandRef: AndroidHostCommandRef,
        ordinal: Long,
        createdUnixMs: Long,
        index: Int,
    ): AndroidHostCommandEffect {
        val ready = AndroidHostCommandEffectPolicy.ready(
            effectID = "e1:${hex(index + 1, 32)}",
            ordinal = ordinal,
            commandRef = commandRef,
            kind = AndroidHostCommandEffectKind.PublishNotification,
            nowUnixMs = createdUnixMs,
        )
        val claim = AndroidHostCommandEffectPolicy.claim(
            effect = ready,
            leaseOwner = "history-worker-$index",
            leaseUntilUnixMs = createdUnixMs + 10_000,
            nowUnixMs = createdUnixMs + 1,
        )
        return AndroidHostCommandEffectPolicy.settle(
            effect = claim.effect,
            proof = AndroidHostCommandEffectProof(
                proofID = "p1:${hex(index + 1, 32)}",
                claim = claim.claim,
                outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
                observedUnixMs = createdUnixMs + 2,
                externalWitnessID = "notification:history:$index",
            ),
            nowUnixMs = createdUnixMs + 2,
        ).effect
    }

    private fun AndroidHostDurableAggregate.effectCount(): Int =
        effectHistories.values.sumOf(List<*>::size)

    private fun AndroidHostDurableAggregate.effect(effectID: String): AndroidHostCommandEffect =
        effectHistories.values.flatten().single { it.effectID == effectID }

    private fun hex(value: Int, width: Int): String = value.toString(16).padStart(width, '0')

    private companion object {
        const val BASE = 1_735_689_600_000L
        const val EFFECT_BASE = BASE + 100_000
        const val FUTURE = BASE + 900_000
        const val HOST_LINEAGE = "h1:11111111111111111111111111111111"
    }
}

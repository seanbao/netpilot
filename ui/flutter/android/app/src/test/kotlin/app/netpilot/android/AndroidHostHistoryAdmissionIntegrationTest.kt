package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidHostHistoryAdmissionIntegrationTest {
    @Test
    fun `ordinary reservation compacts history and advances Host version exactly once`() {
        val current = terminalAggregate(commandCount = 223)
        val incoming = runningCommand(index = 10_000, createdUnixMs = FUTURE)

        val candidate = AndroidHostDurableAggregatePolicy.reserveAndComplete(
            aggregate = current,
            command = incoming,
            resultJSON = "{}",
            nowUnixMs = FUTURE,
        )

        assertTrue(candidate.changed)
        assertEquals(VERSION, candidate.expectedVersion)
        assertEquals(VERSION.generation + 1, candidate.next.version.generation)
        assertEquals(192, candidate.next.commands.size)
        assertTrue(incoming.ref.logicalID in candidate.next.commands)
        assertEquals(AndroidHostCommandState.Committed, candidate.next.commands.getValue(incoming.ref.logicalID).state)
        assertEquals(BASE + 31, candidate.next.dedupeFloorUnixMs)
        assertEquals(0, candidate.next.effectHistoryFloorUnixMs)
        assertTrue(candidate.next.commands.values.all { it.createdUnixMs > candidate.next.dedupeFloorUnixMs })

        val replay = AndroidHostDurableAggregatePolicy.reserveAndComplete(
            aggregate = candidate.next,
            command = incoming,
            resultJSON = "{}",
            nowUnixMs = FUTURE + 1,
        )
        assertFalse(replay.changed)
        assertEquals(candidate.next, replay.next)
    }

    @Test
    fun `blocked oldest prefix rejects ordinary admission without a maintenance mutation`() {
        val terminal = terminalAggregate(commandCount = 247, firstCreatedUnixMs = BASE)
        val blocker = runningCommand(index = 20_000, createdUnixMs = BASE - 1)
        val current = terminal.copy(
            commands = linkedMapOf(blocker.ref.logicalID to blocker) + terminal.commands,
            effectHistories = linkedMapOf(
                blocker.ref.logicalID to emptyList<AndroidHostCommandEffect>(),
            ) + terminal.effectHistories,
        )
        val incoming = runningCommand(index = 20_001, createdUnixMs = FUTURE)

        assertThrows(AndroidHostHistoryCompactionException::class.java) {
            AndroidHostDurableAggregatePolicy.reserveAndComplete(
                aggregate = current,
                command = incoming,
                resultJSON = "{}",
                nowUnixMs = FUTURE,
            )
        }

        assertEquals(VERSION, current.version)
        assertEquals(248, current.commands.size)
        assertEquals(0, current.dedupeFloorUnixMs)
        assertFalse(incoming.ref.logicalID in current.commands)
    }

    @Test
    fun `settle and enqueue compacts from the retained base without changing its CAS fence`() {
        val terminal = terminalAggregate(commandCount = 223)
        val command = runningCommand(
            index = 30_000,
            createdUnixMs = BASE + 10_000,
            phase = AndroidHostCommandPhase.Dispatched,
        )
        val ready = AndroidHostCommandEffectPolicy.ready(
            effectID = FIRST_EFFECT_ID,
            commandRef = command.ref,
            kind = AndroidHostCommandEffectKind.PublishNotification,
            nowUnixMs = FUTURE - 3,
        )
        val claimed = AndroidHostCommandEffectPolicy.claim(
            effect = ready,
            leaseOwner = "history-settle-worker",
            leaseUntilUnixMs = FUTURE + 1_000,
            nowUnixMs = FUTURE - 2,
        )
        val current = terminal.copy(
            commands = terminal.commands + (command.ref.logicalID to command.copy(
                updatedUnixMs = claimed.effect.updatedUnixMs,
            )),
            effectHistories = terminal.effectHistories +
                (command.ref.logicalID to listOf(claimed.effect)),
        )
        val proof = AndroidHostCommandEffectProof(
            proofID = FIRST_PROOF_ID,
            claim = claimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            observedUnixMs = FUTURE,
            externalWitnessID = "notification:history:settled",
        )
        val expectedFence = AndroidTunnelArtifactLifecycle.ownerFence(current.artifactLifecycle)

        val candidate = AndroidHostDurableAggregatePolicy.settleAndEnqueue(
            aggregate = current,
            effectID = FIRST_EFFECT_ID,
            proof = proof,
            nextSpec = AndroidHostDurableEffectSpec(
                effectID = SECOND_EFFECT_ID,
                kind = AndroidHostCommandEffectKind.PublishNotification,
            ),
            nowUnixMs = FUTURE,
        )

        assertEquals(current.version, candidate.expectedVersion)
        assertEquals(expectedFence, candidate.expectedArtifactFence)
        assertEquals(current.version.generation + 1, candidate.next.version.generation)
        assertEquals(192, candidate.next.commands.size)
        assertTrue(command.ref.logicalID in candidate.next.commands)
        assertEquals(BASE + 31, candidate.next.dedupeFloorUnixMs)
        assertEquals(
            listOf(
                AndroidHostCommandEffectState.Succeeded,
                AndroidHostCommandEffectState.Ready,
            ),
            candidate.next.effectHistories.getValue(command.ref.logicalID).map { it.state },
        )

        val replay = AndroidHostDurableAggregatePolicy.settleAndEnqueue(
            aggregate = candidate.next,
            effectID = FIRST_EFFECT_ID,
            proof = proof,
            nextSpec = AndroidHostDurableEffectSpec(
                effectID = SECOND_EFFECT_ID,
                kind = AndroidHostCommandEffectKind.PublishNotification,
            ),
            nowUnixMs = FUTURE + 1,
        )
        assertFalse(replay.changed)
        assertEquals(candidate.next, replay.next)
    }

    @Test
    fun `reserve and begin Stop retains compaction and the original stable artifact fence`() {
        val lifecycle = AndroidTunnelArtifactLifecycle.restoreStable(ACTIVE_OWNER)
        val current = terminalAggregate(
            commandCount = 223,
            artifactLifecycle = lifecycle,
            tunnelPhase = AndroidTunnelSessionPhase.Active,
        )
        val stopRef = commandRef(
            index = 31_000,
            createdUnixMs = FUTURE,
            operation = AndroidHostCommandOperation.StopTunnel,
        )
        val stop = AndroidHostCommandRecord(
            ref = stopRef,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = stopRef.createdUnixMs,
            updatedUnixMs = stopRef.createdUnixMs,
            terminalUnixMs = null,
            targetSession = ACTIVE_CURSOR,
        )
        val expectedFence = AndroidTunnelArtifactLifecycle.ownerFence(lifecycle)

        val candidate = AndroidHostDurableAggregatePolicy.reserveAndBeginStop(
            aggregate = current,
            command = stop,
            stopEffectID = STOP_EFFECT_ID,
            stoppedCursor = STOPPED_CURSOR,
            nowUnixMs = FUTURE,
        )

        assertEquals(current.version, candidate.expectedVersion)
        assertEquals(expectedFence, candidate.expectedArtifactFence)
        assertEquals(current.version.generation + 1, candidate.next.version.generation)
        assertEquals(192, candidate.next.commands.size)
        assertEquals(BASE + 31, candidate.next.dedupeFloorUnixMs)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopping, candidate.next.artifactLifecycle.phase)
        assertEquals(AndroidTunnelSessionPhase.Stopped, candidate.next.tunnelPhase)
        assertEquals(
            AndroidHostCommandEffectKind.StopNativeTunnel,
            candidate.next.effectHistories.getValue(stopRef.logicalID).single().kind,
        )

        val replay = AndroidHostDurableAggregatePolicy.reserveAndBeginStop(
            aggregate = candidate.next,
            command = stop,
            stopEffectID = STOP_EFFECT_ID,
            stoppedCursor = STOPPED_CURSOR,
            nowUnixMs = FUTURE + 1,
        )
        assertFalse(replay.changed)
        assertEquals(candidate.next, replay.next)
    }

    @Test
    fun `plan Stop takeover compacts its base while retaining displaced-owner and artifact fences`() {
        val stable = terminalAggregate(
            commandCount = 222,
            artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(ACTIVE_OWNER),
            tunnelPhase = AndroidTunnelSessionPhase.Active,
        )
        val reload = runningCommand(
            index = 32_000,
            createdUnixMs = BASE + 10_000,
            operation = AndroidHostCommandOperation.ApplyTunnelPreferences,
            targetSession = ACTIVE_CURSOR,
        )
        val owned = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            aggregate = stable,
            command = reload,
            firstEffect = AndroidHostDurableEffectSpec(
                effectID = RELOAD_PREPARE_EFFECT_ID,
                kind = AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
                targetSession = ACTIVE_CURSOR,
                appliedArtifact = ACTIVE_ARTIFACT,
            ),
            nowUnixMs = BASE + 20_000,
        ).next
        val stopRef = commandRef(
            index = 32_001,
            createdUnixMs = FUTURE,
            operation = AndroidHostCommandOperation.StopTunnel,
        )
        val stop = AndroidHostLifecycleIntent(
            commandRef = stopRef,
            canonicalPayload = "{}",
            expectedTunnel = ACTIVE_CURSOR,
        )
        val expectedFence = AndroidTunnelArtifactLifecycle.ownerFence(owned.artifactLifecycle)

        val candidate = AndroidHostDurableAggregatePolicy.planStop(
            aggregate = owned,
            stop = stop,
            stoppedCursor = null,
            cancellationEvidence = AndroidHostDurableStopCancellationEvidence(
                proofID = STOP_CANCELLATION_PROOF_ID,
                externalWitnessID = "host:history:stop-takeover",
                detail = "Stop superseded an unclaimed preparation effect",
                observedUnixMs = FUTURE,
            ),
            nowUnixMs = FUTURE,
        )

        assertEquals(AndroidHostDurableMutationKind.PromoteStop, candidate.mutation)
        assertEquals(owned.version, candidate.expectedVersion)
        assertEquals(expectedFence, candidate.expectedArtifactFence)
        assertEquals(owned.version.generation + 1, candidate.next.version.generation)
        assertEquals(192, candidate.next.commands.size)
        assertEquals(BASE + 31, candidate.next.dedupeFloorUnixMs)
        assertEquals(
            AndroidHostCommandState.RejectedTerminal,
            candidate.next.commands.getValue(reload.ref.logicalID).state,
        )
        assertEquals(
            stopRef,
            candidate.next.lifecycleOwnership.executionOwner?.command?.ref,
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopping, candidate.next.artifactLifecycle.phase)
        assertTrue(ACTIVE_OWNER in candidate.next.artifactLifecycle.cleanupOwners)
    }

    private fun terminalAggregate(
        commandCount: Int,
        firstCreatedUnixMs: Long = BASE,
        artifactLifecycle: AndroidTunnelArtifactLifecycleState = AndroidTunnelArtifactLifecycle.empty(),
        tunnelPhase: AndroidTunnelSessionPhase? = null,
    ): AndroidHostDurableAggregate {
        val commands = linkedMapOf<String, AndroidHostCommandRecord>()
        val histories = linkedMapOf<String, List<AndroidHostCommandEffect>>()
        repeat(commandCount) { index ->
            val ref = commandRef(index, firstCreatedUnixMs + index)
            commands[ref.logicalID] = terminalCommand(ref)
            histories[ref.logicalID] = emptyList()
        }
        return AndroidHostDurableAggregate(
            version = VERSION,
            commands = commands,
            effectHistories = histories,
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
            artifactLifecycle = artifactLifecycle,
            tunnelPhase = tunnelPhase,
        )
    }

    private fun runningCommand(
        index: Int,
        createdUnixMs: Long,
        phase: AndroidHostCommandPhase = AndroidHostCommandPhase.Preparing,
        operation: AndroidHostCommandOperation = AndroidHostCommandOperation.UpdateUiPreferences,
        targetSession: AndroidTunnelSessionCursor? = null,
    ): AndroidHostCommandRecord {
        val ref = commandRef(index, createdUnixMs, operation)
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = "{}",
            phase = phase,
            state = AndroidHostCommandState.Running,
            createdUnixMs = createdUnixMs,
            updatedUnixMs = createdUnixMs,
            terminalUnixMs = null,
            targetSession = targetSession,
        )
    }

    private fun terminalCommand(ref: AndroidHostCommandRef) = AndroidHostCommandRecord(
        ref = ref,
        canonicalPayload = "{}",
        phase = AndroidHostCommandPhase.Settled,
        state = AndroidHostCommandState.Committed,
        createdUnixMs = ref.createdUnixMs,
        updatedUnixMs = ref.createdUnixMs + 1,
        terminalUnixMs = ref.createdUnixMs + 1,
        resultJSON = "{}",
    )

    private fun commandRef(
        index: Int,
        createdUnixMs: Long,
        operation: AndroidHostCommandOperation = AndroidHostCommandOperation.UpdateUiPreferences,
    ) = AndroidHostCommandRef(
        logicalID = "m1:$createdUnixMs:${createdUnixMs + WINDOW}:${index.toString(16).padStart(32, '0')}",
        operation = operation,
        payloadFingerprint = EMPTY_OBJECT_FINGERPRINT,
        createdUnixMs = createdUnixMs,
        expiresUnixMs = createdUnixMs + WINDOW,
    )

    private companion object {
        const val BASE = 1_700_000_000_000L
        const val FUTURE = BASE + 1_000_000L
        const val WINDOW = 60_000_000L
        const val EMPTY_OBJECT_FINGERPRINT =
            "sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a"
        const val FIRST_EFFECT_ID = "e1:11111111111111111111111111111111"
        const val SECOND_EFFECT_ID = "e1:22222222222222222222222222222222"
        const val STOP_EFFECT_ID = "e1:33333333333333333333333333333333"
        const val RELOAD_PREPARE_EFFECT_ID = "e1:44444444444444444444444444444444"
        const val FIRST_PROOF_ID = "p1:11111111111111111111111111111111"
        const val STOP_CANCELLATION_PROOF_ID = "p1:22222222222222222222222222222222"
        val VERSION = AndroidHostStateVersion("h1:${"1".repeat(32)}", 7)
        val ACTIVE_CURSOR = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("a".repeat(64), 1),
            revision = 1,
            updatedUnixMs = BASE + 500_000,
        )
        val STOPPED_CURSOR = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("b".repeat(64), 2),
            revision = 1,
            updatedUnixMs = FUTURE,
        )
        val ACTIVE_ARTIFACT = AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity("c".repeat(64), 1_024),
            provenance = AndroidTunnelArtifactProvenance(
                sourceStateVersion = AndroidCoreStateVersion("s1:${"d".repeat(32)}", 1),
                smartRouting = true,
            ),
        )
        val ACTIVE_OWNER = AndroidTunnelArtifactOwner(ACTIVE_CURSOR, ACTIVE_ARTIFACT)
    }
}

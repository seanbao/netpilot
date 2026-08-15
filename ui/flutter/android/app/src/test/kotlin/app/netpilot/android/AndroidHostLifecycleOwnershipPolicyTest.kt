package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidHostLifecycleOwnershipPolicyTest {
    @Test
    fun noOwnerAcquiresAndExistingExactOwnerResumes() {
        val start = intent(AndroidHostCommandOperation.StartTunnel, expected = TARGET)
        val acquired = plan(start, activeTunnel(), snapshot())
        assertTrue(acquired is AndroidHostLifecycleOwnershipPlan.Acquire)

        val owner = owner(start, effects = emptyList())
        val resumed = plan(start, activeTunnel(), snapshot(owner))
        assertEquals(AndroidHostLifecycleOwnershipPlan.ResumeExecution(owner), resumed)
    }

    @Test
    fun startAndApplyCannotOvertakeAnyExecutionOwner() {
        val owner = owner(
            intent(AndroidHostCommandOperation.StartTunnel, expected = TARGET),
            effects = listOf(readyPrepareStart()),
        )
        listOf(
            intent(AndroidHostCommandOperation.StartTunnel, expected = TARGET, nonce = "2"),
            intent(AndroidHostCommandOperation.ApplyTunnelPreferences, TARGET, nonce = "3"),
        ).forEach { incoming ->
            val result = plan(incoming, activeTunnel(), snapshot(owner))
            assertTrue(result is AndroidHostLifecycleOwnershipPlan.Reject)
        }
    }

    @Test
    fun pendingPermissionStopCancelsCorrelatedClaimAndCommitsWithoutNativeEffect() {
        val start = intent(AndroidHostCommandOperation.StartTunnel, expected = PENDING)
        val permission = claim(permissionEffect(start.commandRef)).effect
        val owner = owner(start, listOf(permission), phase = AndroidHostCommandPhase.WaitingExternal)
        val stop = intent(AndroidHostCommandOperation.StopTunnel, expected = PENDING, nonce = "2")

        val result = plan(stop, pendingTunnel(), snapshot(owner))
            as AndroidHostLifecycleOwnershipPlan.StopTakeover

        assertEquals(AndroidHostCommandState.Committed, result.stopStateAfterCommit)
        assertNull(result.firstStopEffect)
        assertEquals(
            AndroidHostLifecycleCancellationMode.FencedPureOrCorrelatedEffect,
            result.effectCancellation?.mode,
        )
        assertTrue(result.effectCancellation?.rejectLateProof == true)
        assertEquals(PENDING, result.lateResultFence?.supersededCursor)
        assertTrue(requireNotNull(result.lateResultFence).stoppedCursor.ref.generation > PENDING.ref.generation)
    }

    @Test
    fun claimedCorePreparationAndUnknownNotificationAreSafelyFencedNotQueued() {
        val apply = intent(AndroidHostCommandOperation.ApplyTunnelPreferences, TARGET)
        val claimedPrepare = claim(preparePreferencesEffect(apply.commandRef)).effect
        val owner = owner(apply, listOf(claimedPrepare))
        val stop = intent(AndroidHostCommandOperation.StopTunnel, TARGET, nonce = "2")

        val preparationTakeover = plan(stop, activeTunnel(), snapshot(owner))
            as AndroidHostLifecycleOwnershipPlan.StopTakeover
        assertEquals(
            AndroidHostLifecycleCancellationMode.FencedPureOrCorrelatedEffect,
            preparationTakeover.effectCancellation?.mode,
        )
        assertEquals(AndroidHostCommandEffectKind.StopNativeTunnel, preparationTakeover.firstStopEffect?.kind)

        val notificationClaim = claim(notificationEffect(apply.commandRef)).let { claimed ->
            AndroidHostCommandEffectPolicy.markUnknown(
                claimed.effect,
                proof(
                    claimed.claim,
                    AndroidHostCommandEffectProofOutcome.Unknown,
                    witness = "notification:uncertain",
                    detail = "publication callback was lost",
                ),
                NOW + 3,
            )
        }
        val notificationTakeover = plan(
            stop,
            activeTunnel(),
            snapshot(owner(apply, listOf(notificationClaim))),
        ) as AndroidHostLifecycleOwnershipPlan.StopTakeover
        assertEquals(
            AndroidHostLifecycleCancellationMode.FencedPureOrCorrelatedEffect,
            notificationTakeover.effectCancellation?.mode,
        )
    }

    @Test
    fun nativeClaimReservesExactlyOneDurableStopAndExactReplaySurvivesReload() {
        val apply = intent(AndroidHostCommandOperation.ApplyTunnelPreferences, TARGET)
        val claimed = claim(reloadEffect(apply.commandRef))
        val owner = owner(apply, listOf(claimed.effect))
        val stop = intent(AndroidHostCommandOperation.StopTunnel, TARGET, nonce = "2")

        val reservation = plan(stop, activeTunnel(), snapshot(owner))
            as AndroidHostLifecycleOwnershipPlan.ReserveStop
        assertEquals(AndroidHostCommandState.Reserved, reservation.waiter.command.state)
        assertEquals(AndroidHostCommandPhase.WaitingExternal, reservation.waiter.command.phase)
        assertEquals(claimed.effect.effectID, reservation.waiter.blockingEffectID)
        assertEquals(AndroidHostLifecycleWaitReason.ActiveNativeClaim, reservation.waiter.reason)

        val reloaded = reconstructed(snapshot(owner, reservation.waiter))
        val replay = plan(stop, activeTunnel(), reloaded)
            as AndroidHostLifecycleOwnershipPlan.WaitForNativeConvergence
        assertEquals(reservation.waiter, replay.waiter)
        assertEquals(claimed.effect.effectID, replay.blockingEffect.effectID)
        assertFalse(replay.blockingEffect.state.terminal)
    }

    @Test
    fun reservedNativeStopBlocksSecondStopAndNewStartButAllowsOnlyOwnerConvergence() {
        val apply = intent(AndroidHostCommandOperation.ApplyTunnelPreferences, TARGET)
        val claimed = claim(reloadEffect(apply.commandRef))
        val owner = owner(apply, listOf(claimed.effect))
        val stop = intent(AndroidHostCommandOperation.StopTunnel, TARGET, nonce = "2")
        val waiter = (plan(stop, activeTunnel(), snapshot(owner))
            as AndroidHostLifecycleOwnershipPlan.ReserveStop).waiter
        val waiting = snapshot(owner, waiter)

        assertTrue(
            plan(
                intent(AndroidHostCommandOperation.StopTunnel, TARGET, nonce = "3"),
                activeTunnel(),
                waiting,
            ) is AndroidHostLifecycleOwnershipPlan.Reject,
        )
        assertTrue(
            plan(
                intent(AndroidHostCommandOperation.StartTunnel, TARGET, nonce = "4"),
                activeTunnel(),
                waiting,
            ) is AndroidHostLifecycleOwnershipPlan.Reject,
        )
        val convergence = plan(apply, activeTunnel(), waiting)
            as AndroidHostLifecycleOwnershipPlan.ResumeForReservedStopConvergence
        assertEquals(claimed.effect.effectID, convergence.blockingEffect.effectID)
    }

    @Test
    fun positiveNativeProofAtomicallyPromotesReservedStopAgainstNewAppliedOwner() {
        val apply = intent(AndroidHostCommandOperation.ApplyTunnelPreferences, TARGET)
        val claimed = claim(reloadEffect(apply.commandRef))
        val owner = owner(apply, listOf(claimed.effect))
        val stop = intent(AndroidHostCommandOperation.StopTunnel, TARGET, nonce = "2")
        val waiter = (plan(stop, activeTunnel(), snapshot(owner))
            as AndroidHostLifecycleOwnershipPlan.ReserveStop).waiter
        val succeeded = AndroidHostCommandEffectPolicy.settle(
            claimed.effect,
            proof(
                claimed.claim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
                desiredArtifact = DESIRED_ARTIFACT,
                witness = "native-owner:reload-1",
            ),
            NOW + 3,
        ).effect
        val convergedOwner = owner.copy(effects = listOf(succeeded))
        val newTunnel = AndroidHostLifecycleTunnelSnapshot(
            cursor = DESIRED,
            phase = AndroidTunnelSessionPhase.Active,
            nativeOwners = setOf(AndroidHostLifecycleNativeOwner(DESIRED, DESIRED_ARTIFACT)),
        )

        val takeover = AndroidHostLifecycleOwnershipPolicy.resumeReservedStop(
            newTunnel,
            snapshot(convergedOwner, waiter),
            NOW + 4,
        ) as AndroidHostLifecycleOwnershipPlan.StopTakeover

        assertSame(waiter, takeover.reservedWaiter)
        assertEquals(AndroidHostCommandState.Running, takeover.stopStateAfterCommit)
        assertEquals(DESIRED, takeover.firstStopEffect?.targetSession)
        assertEquals(DESIRED, takeover.firstStopEffect?.cleanupTarget)
        assertEquals(DESIRED_ARTIFACT, takeover.firstStopEffect?.appliedArtifact)
        assertNull(takeover.effectCancellation)
    }

    @Test
    fun negativeNativeProofPromotesReservedStopAndCancelsOnlyTheReadyRetry() {
        val apply = intent(AndroidHostCommandOperation.ApplyTunnelPreferences, TARGET)
        val claimed = claim(reloadEffect(apply.commandRef))
        val owner = owner(apply, listOf(claimed.effect))
        val stop = intent(AndroidHostCommandOperation.StopTunnel, TARGET, nonce = "2")
        val waiter = (plan(stop, activeTunnel(), snapshot(owner))
            as AndroidHostLifecycleOwnershipPlan.ReserveStop).waiter
        val unknown = AndroidHostCommandEffectPolicy.markUnknown(
            claimed.effect,
            proof(
                claimed.claim,
                AndroidHostCommandEffectProofOutcome.Unknown,
                witness = "native:inspection:uncertain",
                detail = "native reload outcome is uncertain",
            ),
            NOW + 3,
        )
        val ready = AndroidHostCommandEffectPolicy.resolveUnknown(
            unknown,
            proof(
                claimed.claim,
                AndroidHostCommandEffectProofOutcome.NotApplied,
                witness = "native:inspection:not-applied",
                proofID = RESOLUTION_PROOF_ID,
                observedAt = NOW + 4,
            ),
            NOW + 5,
        ).effect

        val takeover = AndroidHostLifecycleOwnershipPolicy.resumeReservedStop(
            activeTunnel(),
            snapshot(owner.copy(effects = listOf(ready)), waiter),
            NOW + 6,
        ) as AndroidHostLifecycleOwnershipPlan.StopTakeover
        assertEquals(
            AndroidHostLifecycleCancellationMode.UnclaimedReady,
            takeover.effectCancellation?.mode,
        )
        assertEquals(TARGET, takeover.firstStopEffect?.targetSession)
        assertEquals(APPLIED_ARTIFACT, takeover.firstStopEffect?.appliedArtifact)
    }

    @Test
    fun nativeUnknownRemainsDurablyQueuedUntilAResolutionProofArrives() {
        val apply = intent(AndroidHostCommandOperation.ApplyTunnelPreferences, TARGET)
        val claimed = claim(reloadEffect(apply.commandRef))
        val unknown = AndroidHostCommandEffectPolicy.markUnknown(
            claimed.effect,
            proof(
                claimed.claim,
                AndroidHostCommandEffectProofOutcome.Unknown,
                witness = "native:inspection:uncertain",
                detail = "native owner cannot yet be determined",
            ),
            NOW + 3,
        )
        val owner = owner(apply, listOf(unknown))
        val stop = intent(AndroidHostCommandOperation.StopTunnel, TARGET, nonce = "2")
        val reservation = plan(stop, activeTunnel(), snapshot(owner))
            as AndroidHostLifecycleOwnershipPlan.ReserveStop
        assertEquals(AndroidHostLifecycleWaitReason.UnknownNativeOutcome, reservation.waiter.reason)

        val wait = AndroidHostLifecycleOwnershipPolicy.resumeReservedStop(
            activeTunnel(),
            snapshot(owner, reservation.waiter),
            NOW + 4,
        )
        assertTrue(wait is AndroidHostLifecycleOwnershipPlan.WaitForNativeConvergence)
    }

    @Test
    fun replacementStartPendingPermissionStillCleansTheOldArtifactOwnerBeforeCommit() {
        val start = intent(AndroidHostCommandOperation.StartTunnel, expected = PENDING)
        val permission = claim(permissionEffect(start.commandRef)).effect
        val owner = owner(start, listOf(permission), phase = AndroidHostCommandPhase.WaitingExternal)
        val stop = intent(AndroidHostCommandOperation.StopTunnel, PENDING, nonce = "2")
        val replacementPending = AndroidHostLifecycleTunnelSnapshot(
            cursor = PENDING,
            phase = AndroidTunnelSessionPhase.PendingPermission,
            nativeOwners = setOf(AndroidHostLifecycleNativeOwner(TARGET, APPLIED_ARTIFACT)),
        )

        val takeover = plan(stop, replacementPending, snapshot(owner))
            as AndroidHostLifecycleOwnershipPlan.StopTakeover
        assertEquals(AndroidHostCommandState.Running, takeover.stopStateAfterCommit)
        assertEquals(AndroidHostCommandEffectKind.CleanupSupersededTunnel, takeover.firstStopEffect?.kind)
        assertEquals(TARGET, takeover.firstStopEffect?.cleanupTarget)
        assertEquals(APPLIED_ARTIFACT, takeover.firstStopEffect?.appliedArtifact)
        assertTrue(takeover.remainingCleanupOwners.isEmpty())
        assertEquals(
            AndroidHostLifecycleCancellationMode.FencedPureOrCorrelatedEffect,
            takeover.effectCancellation?.mode,
        )
    }

    @Test
    fun everyArtifactLifecycleNativeOwnerRemainsInTheSequentialCleanupPlan() {
        val start = intent(AndroidHostCommandOperation.StartTunnel, expected = PENDING)
        val owner = owner(start, listOf(claim(permissionEffect(start.commandRef)).effect))
        val stop = intent(AndroidHostCommandOperation.StopTunnel, PENDING, nonce = "2")
        val otherOwner = AndroidHostLifecycleNativeOwner(DESIRED, DESIRED_ARTIFACT)
        val oldOwner = AndroidHostLifecycleNativeOwner(TARGET, APPLIED_ARTIFACT)
        val tunnel = AndroidHostLifecycleTunnelSnapshot(
            PENDING,
            AndroidTunnelSessionPhase.PendingPermission,
            setOf(otherOwner, oldOwner),
        )

        val takeover = plan(stop, tunnel, snapshot(owner))
            as AndroidHostLifecycleOwnershipPlan.StopTakeover
        val planned = buildList {
            add(
                AndroidHostLifecycleNativeOwner(
                    requireNotNull(takeover.firstStopEffect).cleanupTarget!!,
                    takeover.firstStopEffect.appliedArtifact!!,
                ),
            )
            addAll(takeover.remainingCleanupOwners)
        }
        assertEquals(setOf(oldOwner, otherOwner), planned.toSet())
        assertEquals(AndroidHostCommandState.Running, takeover.stopStateAfterCommit)
    }

    @Test
    fun stoppedFenceTimestampOverflowFailsClosed() {
        val edge = TARGET.copy(updatedUnixMs = Long.MAX_VALUE)
        val start = intent(AndroidHostCommandOperation.StartTunnel, expected = edge)
        val owner = owner(start, emptyList())
        val stop = intent(AndroidHostCommandOperation.StopTunnel, edge, nonce = "2")
        val tunnel = AndroidHostLifecycleTunnelSnapshot(
            edge,
            AndroidTunnelSessionPhase.Active,
            setOf(AndroidHostLifecycleNativeOwner(edge, APPLIED_ARTIFACT)),
        )

        assertThrows(AndroidHostLifecycleOwnershipException::class.java) {
            plan(stop, tunnel, snapshot(owner))
        }
    }

    @Test
    fun stopCannotOvertakeStopAndCorruptOwnerOrWaiterShapesFailClosed() {
        val existingStop = intent(AndroidHostCommandOperation.StopTunnel, TARGET)
        val stopOwner = owner(existingStop, listOf(readyStopEffect(existingStop.commandRef)))
        val second = intent(AndroidHostCommandOperation.StopTunnel, TARGET, nonce = "2")
        assertTrue(plan(second, activeTunnel(), snapshot(stopOwner)) is AndroidHostLifecycleOwnershipPlan.Reject)

        val apply = intent(AndroidHostCommandOperation.ApplyTunnelPreferences, TARGET, nonce = "3")
        val first = readyPreparePreferences(apply.commandRef, EFFECT_ID)
        val secondEffect = readyPreparePreferences(apply.commandRef, "e1:${"9".repeat(32)}", ordinal = 2)
        assertThrows(AndroidHostLifecycleOwnershipException::class.java) {
            plan(second, activeTunnel(), snapshot(owner(apply, listOf(first, secondEffect))))
        }

        val safeClaim = claim(preparePreferencesEffect(apply.commandRef)).effect
        val safeOwner = owner(apply, listOf(safeClaim))
        val forgedWaiter = AndroidHostLifecycleReservedStop(
            command = reservedRecord(second),
            blockingOwnerRef = safeOwner.command.ref,
            blockingEffectID = safeClaim.effectID,
            cleanupTargetAtReservation = TARGET,
            reason = AndroidHostLifecycleWaitReason.ActiveNativeClaim,
        )
        assertThrows(AndroidHostLifecycleOwnershipException::class.java) {
            plan(second, activeTunnel(), snapshot(safeOwner, forgedWaiter))
        }
    }

    private fun plan(
        incoming: AndroidHostLifecycleIntent,
        tunnel: AndroidHostLifecycleTunnelSnapshot,
        snapshot: AndroidHostLifecycleOwnershipSnapshot,
    ): AndroidHostLifecycleOwnershipPlan = AndroidHostLifecycleOwnershipPolicy.plan(
        incoming,
        tunnel,
        snapshot,
        NOW + 10,
    )

    private fun snapshot(
        owner: AndroidHostLifecycleOwner? = null,
        waiter: AndroidHostLifecycleReservedStop? = null,
    ) = AndroidHostLifecycleOwnershipSnapshot(owner, waiter)

    private fun activeTunnel() = AndroidHostLifecycleTunnelSnapshot(
        TARGET,
        AndroidTunnelSessionPhase.Active,
        setOf(AndroidHostLifecycleNativeOwner(TARGET, APPLIED_ARTIFACT)),
    )

    private fun pendingTunnel() = AndroidHostLifecycleTunnelSnapshot(
        PENDING,
        AndroidTunnelSessionPhase.PendingPermission,
        emptySet(),
    )

    private fun owner(
        intent: AndroidHostLifecycleIntent,
        effects: List<AndroidHostCommandEffect>,
        phase: AndroidHostCommandPhase = AndroidHostCommandPhase.Dispatched,
    ) = AndroidHostLifecycleOwner(
        command = AndroidHostCommandRecord(
            ref = intent.commandRef,
            canonicalPayload = intent.canonicalPayload,
            phase = phase,
            state = AndroidHostCommandState.Running,
            createdUnixMs = intent.commandRef.createdUnixMs,
            updatedUnixMs = NOW,
            terminalUnixMs = null,
            targetSession = intent.expectedTunnel,
        ),
        effects = effects,
    )

    private fun reservedRecord(intent: AndroidHostLifecycleIntent) = AndroidHostCommandRecord(
        ref = intent.commandRef,
        canonicalPayload = intent.canonicalPayload,
        phase = AndroidHostCommandPhase.WaitingExternal,
        state = AndroidHostCommandState.Reserved,
        createdUnixMs = intent.commandRef.createdUnixMs,
        updatedUnixMs = NOW,
        terminalUnixMs = null,
        targetSession = intent.expectedTunnel,
    )

    private fun intent(
        operation: AndroidHostCommandOperation,
        expected: AndroidTunnelSessionCursor?,
        nonce: String = "1",
    ): AndroidHostLifecycleIntent {
        val ref = ref(operation, nonce)
        return AndroidHostLifecycleIntent(ref, "{\"operation\":\"${operation.protoSymbol}\"}", expected)
    }

    private fun ref(operation: AndroidHostCommandOperation, nonce: String = "1") =
        AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${nonce.repeat(32)}",
            operation = operation,
            payloadFingerprint = "sha256:${nonce.repeat(64)}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )

    private fun readyPrepareStart() = AndroidHostCommandEffectPolicy.ready(
        EFFECT_ID,
        commandRef = ref(AndroidHostCommandOperation.StartTunnel),
        kind = AndroidHostCommandEffectKind.PrepareStartArtifact,
        nowUnixMs = NOW,
    )

    private fun preparePreferencesEffect(ref: AndroidHostCommandRef) =
        readyPreparePreferences(ref, EFFECT_ID)

    private fun readyPreparePreferences(
        ref: AndroidHostCommandRef,
        effectID: String,
        ordinal: Long = 1,
    ) = AndroidHostCommandEffectPolicy.ready(
        effectID = effectID,
        ordinal = ordinal,
        commandRef = ref,
        kind = AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
        targetSession = TARGET,
        appliedArtifact = APPLIED_ARTIFACT,
        nowUnixMs = NOW,
    )

    private fun permissionEffect(ref: AndroidHostCommandRef) = AndroidHostCommandEffectPolicy.ready(
        effectID = EFFECT_ID,
        commandRef = ref,
        kind = AndroidHostCommandEffectKind.RequestVpnPermission,
        desiredSession = PENDING,
        desiredArtifact = DESIRED_ARTIFACT,
        nowUnixMs = NOW,
    )

    private fun notificationEffect(ref: AndroidHostCommandRef) = AndroidHostCommandEffectPolicy.ready(
        effectID = EFFECT_ID,
        commandRef = ref,
        kind = AndroidHostCommandEffectKind.PublishNotification,
        targetSession = TARGET,
        appliedArtifact = APPLIED_ARTIFACT,
        nowUnixMs = NOW,
    )

    private fun reloadEffect(ref: AndroidHostCommandRef) = AndroidHostCommandEffectPolicy.ready(
        effectID = EFFECT_ID,
        commandRef = ref,
        kind = AndroidHostCommandEffectKind.ReloadNativeTunnel,
        targetSession = TARGET,
        desiredSession = DESIRED,
        desiredArtifact = DESIRED_ARTIFACT,
        appliedArtifact = APPLIED_ARTIFACT,
        nowUnixMs = NOW,
    )

    private fun readyStopEffect(ref: AndroidHostCommandRef) = AndroidHostCommandEffectPolicy.ready(
        effectID = EFFECT_ID,
        commandRef = ref,
        kind = AndroidHostCommandEffectKind.StopNativeTunnel,
        targetSession = TARGET,
        desiredSession = STOPPED,
        appliedArtifact = APPLIED_ARTIFACT,
        cleanupTarget = TARGET,
        nowUnixMs = NOW,
    )

    private fun claim(effect: AndroidHostCommandEffect) = AndroidHostCommandEffectPolicy.claim(
        effect,
        "worker-a",
        NOW + 1_000,
        NOW + 1,
    )

    private fun proof(
        claim: AndroidHostCommandEffectClaim,
        outcome: AndroidHostCommandEffectProofOutcome,
        desiredArtifact: AndroidHostCommandEffectArtifact? = null,
        witness: String,
        detail: String? = null,
        proofID: String = PROOF_ID,
        observedAt: Long = NOW + 2,
    ) = AndroidHostCommandEffectProof(
        proofID = proofID,
        claim = claim,
        outcome = outcome,
        observedUnixMs = observedAt,
        desiredArtifact = desiredArtifact,
        externalWitnessID = witness,
        detail = detail,
    )

    /** Simulates Store decode after process death rather than sharing the planner's instances. */
    private fun reconstructed(
        value: AndroidHostLifecycleOwnershipSnapshot,
    ): AndroidHostLifecycleOwnershipSnapshot = AndroidHostLifecycleOwnershipSnapshot(
        executionOwner = value.executionOwner?.let { owner ->
            AndroidHostLifecycleOwner(
                command = owner.command.copy(ref = owner.command.ref.copy()),
                effects = owner.effects.map { effect ->
                    effect.copy(
                        commandRef = effect.commandRef.copy(),
                        targetSession = effect.targetSession?.copy(),
                        desiredSession = effect.desiredSession?.copy(),
                        desiredArtifact = effect.desiredArtifact?.copy(),
                        appliedArtifact = effect.appliedArtifact?.copy(),
                        cleanupTarget = effect.cleanupTarget?.copy(),
                        lastProof = effect.lastProof?.copy(
                            desiredArtifact = effect.lastProof.desiredArtifact?.copy(),
                            cleanupTarget = effect.lastProof.cleanupTarget?.copy(),
                        ),
                    )
                },
            )
        },
        reservedStop = value.reservedStop?.let { waiter ->
            AndroidHostLifecycleReservedStop(
                command = waiter.command.copy(ref = waiter.command.ref.copy()),
                blockingOwnerRef = waiter.blockingOwnerRef.copy(),
                blockingEffectID = waiter.blockingEffectID,
                cleanupTargetAtReservation = waiter.cleanupTargetAtReservation.copy(),
                reason = waiter.reason,
            )
        },
    )

    private companion object {
        const val NOW = 1_735_689_600_000L
        const val EFFECT_ID = "e1:11111111111111111111111111111111"
        const val PROOF_ID = "p1:22222222222222222222222222222222"
        const val RESOLUTION_PROOF_ID = "p1:33333333333333333333333333333333"
        val TARGET = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("a".repeat(64), 4),
            revision = 9,
            updatedUnixMs = NOW - 100,
        )
        val DESIRED = AndroidTunnelSessionCursor(
            TARGET.ref,
            revision = 10,
            updatedUnixMs = NOW - 50,
        )
        val PENDING = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("b".repeat(64), 5),
            revision = 1,
            updatedUnixMs = NOW - 20,
        )
        val STOPPED = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("c".repeat(64), 6),
            revision = 1,
            updatedUnixMs = NOW,
        )
        val APPLIED_ARTIFACT = AndroidHostCommandEffectArtifact(
            content = AndroidTunnelArtifactContentIdentity("d".repeat(64), 1_024),
            provenance = AndroidTunnelArtifactProvenance(
                AndroidCoreStateVersion("s1:${"e".repeat(32)}", 7),
                smartRouting = false,
            ),
        )
        val DESIRED_ARTIFACT = AndroidHostCommandEffectArtifact(
            content = AndroidTunnelArtifactContentIdentity("f".repeat(64), 2_048),
            provenance = AndroidTunnelArtifactProvenance(
                AndroidCoreStateVersion("s1:${"e".repeat(32)}", 8),
                smartRouting = true,
            ),
        )
    }
}

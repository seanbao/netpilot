package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidHostDurableAggregateTest {
    @Test
    fun reserveAndEnqueueCommitsOneCasAndExactReloadReplayWritesNothing() {
        val initial = initialAggregate()
        val command = command(AndroidHostCommandOperation.ApplyTunnelPreferences, TARGET)
        val reservation = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            initial,
            command,
            prepareReloadSpec(EFFECT_1),
            NOW,
        )

        assertTrue(reservation.changed)
        assertEquals(1L, reservation.expectedVersion.generation)
        assertEquals(2L, reservation.next.version.generation)
        assertEquals(1L, reservation.next.effectHistories.getValue(command.ref.logicalID).single().ordinal)
        assertEquals(command, reservation.next.lifecycleOwnership.executionOwner?.command)
        assertEquals(
            AndroidTunnelArtifactLifecycle.ownerFence(initial.artifactLifecycle),
            reservation.expectedArtifactFence,
        )

        val reloaded = reconstructed(reservation.next)
        val replay = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            reloaded,
            command.copy(ref = command.ref.copy()),
            prepareReloadSpec(EFFECT_1),
            NOW + 1,
        )
        assertFalse(replay.changed)
        assertEquals(AndroidHostDurableMutationKind.Replay, replay.mutation)
        assertEquals(reloaded, replay.next)
        assertNull(replay.claim)
    }

    @Test
    fun updateUiPreferencesUsesHostHistoryWithoutBecomingLifecycleOwner() {
        val initial = initialAggregate()
        val update = command(
            AndroidHostCommandOperation.UpdateUiPreferences,
            target = null,
            nonce = "5",
        )

        val reserved = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            initial,
            update,
            firstEffect = null,
            nowUnixMs = NOW,
        )
        assertTrue(reserved.changed)
        assertEquals(update, reserved.next.commands.getValue(update.ref.logicalID))
        assertTrue(reserved.next.effectHistories.getValue(update.ref.logicalID).isEmpty())
        assertNull(reserved.next.lifecycleOwnership.executionOwner)
        assertNull(reserved.lifecyclePlan)
    }

    @Test
    fun recoverCommandCanReserveAlongsideExistingLifecycleOwnerWithoutOvertakingIt() {
        val lifecycle = reserveReload()
        val ownerBefore = requireNotNull(lifecycle.lifecycleOwnership.executionOwner)
        val recover = command(
            AndroidHostCommandOperation.RecoverTunnelSession,
            target = TARGET,
            nonce = "6",
        )

        val reserved = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            lifecycle,
            recover,
            firstEffect = null,
            nowUnixMs = NOW + 10,
        )
        assertEquals(ownerBefore, reserved.next.lifecycleOwnership.executionOwner)
        assertEquals(recover, reserved.next.commands.getValue(recover.ref.logicalID))
        assertTrue(reserved.next.effectHistories.getValue(recover.ref.logicalID).isEmpty())
        assertNull(reserved.lifecyclePlan)
    }

    @Test
    fun applyWithoutLifecycleEffectDoesNotLeakOwnerAndGenericReserveCompletesInOneCas() {
        val genericOperations = listOf(
            AndroidHostCommandOperation.UpdateUiPreferences,
            AndroidHostCommandOperation.RecoverTunnelSession,
            AndroidHostCommandOperation.ApplyTunnelPreferences,
        )
        genericOperations.forEachIndexed { index, operation ->
            val initial = initialAggregate()
            val command = command(
                operation,
                target = TARGET.takeIf { operation != AndroidHostCommandOperation.UpdateUiPreferences },
                nonce = (index + 5).toString(),
            )
            val completed = AndroidHostDurableAggregatePolicy.reserveAndComplete(
                initial,
                command,
                resultJSON = "{}",
                nowUnixMs = NOW + index,
            )

            assertEquals(initial.version.generation + 1, completed.next.version.generation)
            assertEquals(AndroidHostDurableMutationKind.ReserveAndComplete, completed.mutation)
            assertEquals(
                AndroidHostCommandState.Committed,
                completed.next.commands.getValue(command.ref.logicalID).state,
            )
            assertTrue(completed.next.effectHistories.getValue(command.ref.logicalID).isEmpty())
            assertNull(completed.next.lifecycleOwnership.executionOwner)

            val replay = AndroidHostDurableAggregatePolicy.reserveAndComplete(
                reconstructed(completed.next),
                command.copy(ref = command.ref.copy()),
                resultJSON = "{}",
                nowUnixMs = NOW + 100,
            )
            assertFalse(replay.changed)
            assertEquals(completed.next.version, replay.next.version)
        }

        val apply = command(
            AndroidHostCommandOperation.ApplyTunnelPreferences,
            TARGET,
            nonce = "8",
        )
        val reserved = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            initialAggregate(),
            apply,
            firstEffect = null,
            nowUnixMs = NOW,
        )
        assertNull(reserved.next.lifecycleOwnership.executionOwner)

        assertThrows(AndroidHostDurableAggregateException::class.java) {
            AndroidHostDurableAggregatePolicy.reserveAndComplete(
                initialAggregate(),
                command(AndroidHostCommandOperation.StartTunnel, TARGET, nonce = "9"),
                resultJSON = "{}",
                nowUnixMs = NOW,
            )
        }

        val first = AndroidHostDurableAggregatePolicy.reserveAndComplete(
            initialAggregate(),
            apply,
            resultJSON = "{}",
            nowUnixMs = NOW,
        ).next
        assertThrows(AndroidHostDurableAggregateException::class.java) {
            AndroidHostDurableAggregatePolicy.reserveAndComplete(
                first,
                apply.copy(canonicalPayload = "{\"changed\":true}"),
                resultJSON = "{}",
                nowUnixMs = NOW + 1,
            )
        }
    }

    @Test
    fun corruptRecoverCompletesAndInstallsExactStoppedHostFenceInOneCas() {
        val initial = emptyAggregate()
        val command = command(
            AndroidHostCommandOperation.RecoverTunnelSession,
            target = null,
            nonce = "c",
        )
        val stopped = AndroidPlatformHostCommandIdentityPolicy.recoverStoppedCursor(
            command.ref,
            current = null,
            nowUnixMs = NOW,
        )

        val recovered = AndroidHostDurableAggregatePolicy.reserveRecoverAndComplete(
            initial,
            command,
            stoppedCursor = stopped,
            resultJSON = "{}",
            nowUnixMs = NOW,
        )

        assertEquals(initial.version.generation + 1, recovered.next.version.generation)
        assertEquals(AndroidHostCommandState.Committed, recovered.next.commands.getValue(command.ref.logicalID).state)
        assertTrue(recovered.next.effectHistories.getValue(command.ref.logicalID).isEmpty())
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, recovered.next.artifactLifecycle.phase)
        assertEquals(stopped, recovered.next.artifactLifecycle.durableCursor)
        assertEquals(AndroidTunnelSessionPhase.Stopped, recovered.next.tunnelPhase)
        assertNull(recovered.next.lifecycleOwnership.executionOwner)

        val replay = AndroidHostDurableAggregatePolicy.reserveRecoverAndComplete(
            reconstructed(recovered.next),
            command.copy(ref = command.ref.copy()),
            stoppedCursor = stopped.copy(),
            resultJSON = "{}",
            nowUnixMs = NOW + 100,
        )
        assertFalse(replay.changed)
        assertEquals(recovered.next.version, replay.next.version)

        assertThrows(AndroidHostDurableAggregateException::class.java) {
            AndroidHostDurableAggregatePolicy.reserveRecoverAndComplete(
                initial,
                command.copy(ref = command.ref.copy(logicalID = command.ref.logicalID.replace('c', 'd'))),
                stoppedCursor = stopped.copy(ref = stopped.ref.copy(generation = 2)),
                resultJSON = "{}",
                nowUnixMs = NOW,
            )
        }
    }

    @Test
    fun settleAndEnqueueSkipsPreparedCommitAndReplaysWithoutAnotherVersion() {
        val reserved = reserveReload()
        val claim = AndroidHostDurableAggregatePolicy.claimEffect(
            reserved,
            EFFECT_1,
            "worker-combined",
            NOW + 100,
            NOW + 1,
        )
        val proof = proof(
            requireNotNull(claim.claim),
            AndroidHostCommandEffectProofOutcome.Succeeded,
            desiredArtifact = ARTIFACT_B,
            witness = "core:artifact:combined",
            observedAt = NOW + 2,
        )

        val combined = AndroidHostDurableAggregatePolicy.settleAndEnqueue(
            claim.next,
            EFFECT_1,
            proof,
            reloadSpec(EFFECT_2),
            NOW + 3,
        )

        assertEquals(claim.next.version.generation + 1, combined.next.version.generation)
        assertEquals(AndroidHostDurableMutationKind.SettleAndEnqueue, combined.mutation)
        assertEquals(
            listOf(AndroidHostCommandEffectState.Succeeded, AndroidHostCommandEffectState.Ready),
            history(combined.next).map { it.state },
        )
        assertEquals(listOf(1L, 2L), history(combined.next).map { it.ordinal })
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Applying, combined.next.artifactLifecycle.phase)
        assertNotEquals(AndroidTunnelArtifactLifecyclePhase.Prepared, combined.next.artifactLifecycle.phase)

        val replay = AndroidHostDurableAggregatePolicy.settleAndEnqueue(
            reconstructed(combined.next),
            EFFECT_1,
            proof,
            reloadSpec(EFFECT_2),
            NOW + 50,
        )
        assertFalse(replay.changed)
        assertEquals(combined.next.version, replay.next.version)
        assertEquals(2, history(replay.next).size)
    }

    @Test
    fun snapshotPreparationCreatesOneRecoveringStartAndClaimClearsHistoricalNativeOwner() {
        val snapshot = command(
            AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot,
            target = TARGET,
            nonce = "9",
        )
        val reserved = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            initialAggregate(),
            snapshot,
            prepareReloadSpec(EFFECT_1),
            NOW,
        ).next
        val prepareClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            reserved,
            EFFECT_1,
            "snapshot-recovery-prepare",
            NOW + 100,
            NOW + 1,
        )
        val desiredArtifact = ARTIFACT_B.copy(
            provenance = ARTIFACT_B.provenance.copy(smartRouting = ARTIFACT_A.smartRouting),
        )
        val success = proof(
            requireNotNull(prepareClaim.claim),
            AndroidHostCommandEffectProofOutcome.Succeeded,
            desiredArtifact = desiredArtifact,
            witness = "core:snapshot-recovery-artifact",
            observedAt = NOW + 2,
        )
        val startSpec = AndroidHostDurableEffectSpec(
            effectID = EFFECT_2,
            kind = AndroidHostCommandEffectKind.StartNativeTunnel,
            desiredSession = NEW_SESSION,
            desiredArtifact = desiredArtifact,
        )

        val ready = AndroidHostDurableAggregatePolicy
            .settleSnapshotPreparationAndEnqueueRecoveryStart(
                aggregate = prepareClaim.next,
                effectID = EFFECT_1,
                proof = success,
                nextSpec = startSpec,
                nowUnixMs = NOW + 3,
            )

        assertEquals(AndroidHostDurableMutationKind.SettleAndEnqueue, ready.mutation)
        assertEquals(
            listOf(AndroidHostCommandEffectState.Succeeded, AndroidHostCommandEffectState.Ready),
            history(ready.next).map { it.state },
        )
        val start = effect(ready.next, EFFECT_2)
        assertEquals(2L, start.ordinal)
        assertEquals(AndroidHostCommandEffectKind.StartNativeTunnel, start.kind)
        assertNull(start.targetSession)
        assertNull(start.appliedArtifact)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Recovering, ready.next.artifactLifecycle.phase)
        assertEquals(AndroidTunnelArtifactLifecycleOperation.Start, ready.next.artifactLifecycle.operation)
        assertEquals(TARGET, ready.next.artifactLifecycle.transitionBaseCursor)
        assertEquals(AndroidTunnelArtifactOwner(TARGET, ARTIFACT_A), ready.next.artifactLifecycle.applied)
        assertEquals(ready.next.artifactLifecycle.applied, ready.next.artifactLifecycle.rollback)
        assertTrue(ready.next.artifactLifecycle.cleanupOwners.isEmpty())

        val replay = AndroidHostDurableAggregatePolicy
            .settleSnapshotPreparationAndEnqueueRecoveryStart(
                aggregate = reconstructed(ready.next),
                effectID = EFFECT_1,
                proof = success,
                nextSpec = startSpec,
                nowUnixMs = NOW + 4,
            )
        assertFalse(replay.changed)

        val claimedStart = AndroidHostDurableAggregatePolicy.claimEffect(
            ready.next,
            EFFECT_2,
            "snapshot-recovery-native-start",
            NOW + 200,
            NOW + 4,
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Applying, claimedStart.next.artifactLifecycle.phase)
        assertNull(claimedStart.next.artifactLifecycle.applied)
        assertNull(claimedStart.next.artifactLifecycle.rollback)
        assertTrue(claimedStart.next.artifactLifecycle.cleanupOwners.isEmpty())

        assertThrows(AndroidHostDurableAggregateException::class.java) {
            AndroidHostDurableAggregatePolicy.settleSnapshotPreparationAndEnqueueRecoveryStart(
                aggregate = prepareClaim.next,
                effectID = EFFECT_1,
                proof = success,
                nextSpec = startSpec.copy(
                    targetSession = TARGET,
                    appliedArtifact = ARTIFACT_A,
                ),
                nowUnixMs = NOW + 3,
            )
        }
    }

    @Test
    fun emptyStartPersistsPreparedPendingThenGrantDispatchesAndDenialOrCancelCompletesAtomically() {
        val start = command(AndroidHostCommandOperation.StartTunnel, target = null, nonce = "4")
        val reserved = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            emptyAggregate(),
            start,
            prepareStartSpec(EFFECT_1),
            NOW,
        ).next
        val prepareClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            reserved,
            EFFECT_1,
            "worker-start-prepare",
            NOW + 50,
            NOW + 1,
        )
        val preparedPending = AndroidHostDurableAggregatePolicy.settleAndEnqueue(
            prepareClaim.next,
            EFFECT_1,
            proof(
                requireNotNull(prepareClaim.claim),
                AndroidHostCommandEffectProofOutcome.Succeeded,
                desiredArtifact = ARTIFACT_B,
                witness = "core:start-artifact",
                observedAt = NOW + 2,
            ),
            permissionSpec(EFFECT_2, FIRST_SESSION),
            NOW + 3,
        ).next

        assertEquals(AndroidTunnelArtifactLifecyclePhase.Prepared, preparedPending.artifactLifecycle.phase)
        assertEquals(AndroidTunnelSessionPhase.PendingPermission, preparedPending.tunnelPhase)
        assertNull(preparedPending.artifactLifecycle.durableCursor)
        assertEquals(FIRST_SESSION, effect(preparedPending, EFFECT_2).desiredSession)
        val pendingCommand = preparedPending.commands.getValue(start.ref.logicalID)
        assertEquals(AndroidHostCommandPhase.WaitingExternal, pendingCommand.phase)
        assertEquals(FIRST_SESSION, pendingCommand.targetSession)

        val permissionClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            preparedPending,
            EFFECT_2,
            "android-permission",
            NOW + 50,
            NOW + 4,
        )
        assertEquals(AndroidTunnelSessionPhase.PendingPermission, permissionClaim.next.tunnelPhase)

        val granted = AndroidHostDurableAggregatePolicy.settleAndEnqueue(
            permissionClaim.next,
            EFFECT_2,
            proof(
                requireNotNull(permissionClaim.claim),
                AndroidHostCommandEffectProofOutcome.Succeeded,
                permissionGranted = true,
                witness = "android:permission:granted",
                observedAt = NOW + 5,
                proofID = PROOF_2,
            ),
            startSpec(EFFECT_3, FIRST_SESSION),
            NOW + 6,
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Applying, granted.next.artifactLifecycle.phase)
        assertEquals(AndroidTunnelSessionPhase.Active, granted.next.tunnelPhase)
        assertEquals(FIRST_SESSION, granted.next.artifactLifecycle.desired?.sessionCursor)
        assertEquals(listOf(1L, 2L, 3L), history(granted.next).map { it.ordinal })
        assertEquals(
            AndroidHostCommandPhase.Dispatched,
            granted.next.commands.getValue(start.ref.logicalID).phase,
        )
        val startClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            granted.next,
            EFFECT_3,
            "worker-native-start",
            NOW + 100,
            NOW + 7,
        )
        val unknownStart = AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
            startClaim.next,
            EFFECT_3,
            proof(
                requireNotNull(startClaim.claim),
                AndroidHostCommandEffectProofOutcome.Unknown,
                witness = "native:start:uncertain",
                detail = "native Start outcome is uncertain",
                observedAt = NOW + 100,
                proofID = PROOF_3,
            ),
            NOW + 100,
        ).next
        assertThrows(AndroidHostDurableAggregateException::class.java) {
            AndroidHostDurableAggregatePolicy.resolveUnknownEffect(
                unknownStart,
                EFFECT_3,
                proof(
                    requireNotNull(startClaim.claim),
                    AndroidHostCommandEffectProofOutcome.NotApplied,
                    witness = "native:start:not-applied",
                    observedAt = NOW + 101,
                    proofID = PROOF_4,
                ),
                nowUnixMs = NOW + 102,
            )
        }

        val deniedError = AndroidHostCommandError(
            AndroidHostCommandErrorCode.PermissionDenied,
            "VPN permission denied",
            retryable = false,
        )
        val denied = AndroidHostDurableAggregatePolicy.settleAndComplete(
            permissionClaim.next,
            EFFECT_2,
            proof(
                requireNotNull(permissionClaim.claim),
                AndroidHostCommandEffectProofOutcome.Succeeded,
                permissionGranted = false,
                witness = "android:permission:denied",
                observedAt = NOW + 5,
                proofID = PROOF_2,
            ),
            expectedCommand = pendingCommand,
            error = deniedError,
            stoppedCursor = FIRST_STOPPED,
            nowUnixMs = NOW + 6,
        )
        assertEquals(permissionClaim.next.version.generation + 1, denied.next.version.generation)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, denied.next.artifactLifecycle.phase)
        assertEquals(FIRST_STOPPED, denied.next.artifactLifecycle.durableCursor)
        assertEquals(AndroidTunnelSessionPhase.Stopped, denied.next.tunnelPhase)
        assertNull(denied.next.lifecycleOwnership.executionOwner)
        assertEquals(
            AndroidHostCommandState.RejectedTerminal,
            denied.next.commands.getValue(start.ref.logicalID).state,
        )

        val unknown = AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
            permissionClaim.next,
            EFFECT_2,
            proof(
                requireNotNull(permissionClaim.claim),
                AndroidHostCommandEffectProofOutcome.Unknown,
                witness = "android:permission:callback-lost",
                detail = "permission callback outcome is uncertain",
                observedAt = NOW + 50,
                proofID = PROOF_2,
            ),
            NOW + 50,
        ).next
        val cancelled = AndroidHostDurableAggregatePolicy.settleAndComplete(
            unknown,
            EFFECT_2,
            proof(
                requireNotNull(permissionClaim.claim),
                AndroidHostCommandEffectProofOutcome.Cancelled,
                witness = "android:permission:cancelled",
                detail = "permission request was cancelled",
                observedAt = NOW + 51,
                proofID = PROOF_3,
            ),
            expectedCommand = pendingCommand,
            error = AndroidHostCommandError(
                AndroidHostCommandErrorCode.Cancelled,
                "permission request cancelled",
                retryable = false,
            ),
            stoppedCursor = FIRST_STOPPED,
            nowUnixMs = NOW + 52,
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, cancelled.next.artifactLifecycle.phase)
        assertEquals(FIRST_STOPPED, cancelled.next.artifactLifecycle.durableCursor)
        assertNull(cancelled.next.lifecycleOwnership.executionOwner)
        assertEquals(AndroidHostCommandEffectState.Cancelled, effect(cancelled.next, EFFECT_2).state)

        assertThrows(AndroidHostDurableAggregateException::class.java) {
            AndroidHostDurableAggregatePolicy.settleAndComplete(
                permissionClaim.next,
                EFFECT_2,
                proof(
                    requireNotNull(permissionClaim.claim),
                    AndroidHostCommandEffectProofOutcome.Succeeded,
                    permissionGranted = false,
                    witness = "android:permission:denied",
                    observedAt = NOW + 5,
                    proofID = PROOF_2,
                ),
                expectedCommand = pendingCommand,
                error = deniedError,
                nowUnixMs = NOW + 6,
            )
        }
        assertThrows(AndroidHostDurableAggregateException::class.java) {
            AndroidHostDurableAggregatePolicy.settleAndComplete(
                permissionClaim.next,
                EFFECT_2,
                proof(
                    requireNotNull(permissionClaim.claim),
                    AndroidHostCommandEffectProofOutcome.Succeeded,
                    permissionGranted = false,
                    witness = "android:permission:denied",
                    observedAt = NOW + 5,
                    proofID = PROOF_2,
                ),
                expectedCommand = pendingCommand,
                error = deniedError,
                stoppedCursor = FIRST_SESSION,
                nowUnixMs = NOW + 6,
            )
        }
    }

    @Test
    fun completeCommandReleasesSettledLifecycleOwnerAndExactReplayWritesNothing() {
        val enqueued = reloadEnqueued()
        val expected = reloadCommand(enqueued)
        val claim = AndroidHostDurableAggregatePolicy.claimEffect(
            enqueued,
            EFFECT_2,
            "worker-final-reload",
            NOW + 100,
            NOW + 5,
        )
        val settled = AndroidHostDurableAggregatePolicy.settleEffect(
            claim.next,
            EFFECT_2,
            nativeSuccess(requireNotNull(claim.claim), NOW + 6),
            NOW + 7,
        ).next
        assertEquals(expected, reloadCommand(settled))
        assertTrue(history(settled).all { it.state.terminal })
        assertTrue(settled.lifecycleOwnership.executionOwner != null)

        val completed = AndroidHostDurableAggregatePolicy.completeCommand(
            settled,
            expected,
            resultJSON = "{}",
            nowUnixMs = NOW + 8,
        )
        assertEquals(settled.version.generation + 1, completed.next.version.generation)
        assertEquals(AndroidHostDurableMutationKind.CompleteCommand, completed.mutation)
        assertEquals(
            AndroidHostCommandState.Committed,
            completed.next.commands.getValue(expected.ref.logicalID).state,
        )
        assertNull(completed.next.lifecycleOwnership.executionOwner)

        val replay = AndroidHostDurableAggregatePolicy.completeCommand(
            reconstructed(completed.next),
            expected.copy(ref = expected.ref.copy()),
            resultJSON = "{}",
            nowUnixMs = NOW + 100,
        )
        assertFalse(replay.changed)
        assertEquals(completed.next.version, replay.next.version)

        assertThrows(AndroidHostDurableAggregateException::class.java) {
            AndroidHostDurableAggregatePolicy.completeCommand(
                reserveReload(),
                reloadCommand(reserveReload()),
                resultJSON = "{}",
                nowUnixMs = NOW + 1,
            )
        }
    }

    @Test
    fun settleAndCompleteRejectsPrepareFailureWithoutDurableRunningMidpoint() {
        val reserved = reserveReload()
        val expected = reloadCommand(reserved)
        val claim = AndroidHostDurableAggregatePolicy.claimEffect(
            reserved,
            EFFECT_1,
            "worker-prepare-failure",
            NOW + 100,
            NOW + 1,
        )
        val failureProof = proof(
            requireNotNull(claim.claim),
            AndroidHostCommandEffectProofOutcome.FailedTerminal,
            witness = "core:prepare:failure",
            detail = "Core artifact preparation failed",
            observedAt = NOW + 2,
        )
        val error = AndroidHostCommandError(
            AndroidHostCommandErrorCode.Unavailable,
            "Core artifact preparation failed",
            retryable = false,
        )

        val completed = AndroidHostDurableAggregatePolicy.settleAndComplete(
            claim.next,
            EFFECT_1,
            failureProof,
            expectedCommand = expected,
            error = error,
            nowUnixMs = NOW + 3,
        )
        assertEquals(claim.next.version.generation + 1, completed.next.version.generation)
        assertEquals(AndroidHostDurableMutationKind.SettleAndComplete, completed.mutation)
        assertEquals(AndroidHostCommandEffectState.FailedTerminal, effect(completed.next, EFFECT_1).state)
        assertEquals(
            AndroidHostCommandState.RejectedTerminal,
            completed.next.commands.getValue(expected.ref.logicalID).state,
        )
        assertNull(completed.next.lifecycleOwnership.executionOwner)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, completed.next.artifactLifecycle.phase)

        val replay = AndroidHostDurableAggregatePolicy.settleAndComplete(
            reconstructed(completed.next),
            EFFECT_1,
            failureProof,
            expectedCommand = expected,
            error = error,
            nowUnixMs = NOW + 100,
        )
        assertFalse(replay.changed)
        assertEquals(completed.next.version, replay.next.version)
    }

    @Test
    fun prepareAndReloadRetainContiguousHistoryAndPromoteExactDescriptor() {
        val reserved = reserveReload()
        val prepareID = history(reserved).single().effectID
        val prepareClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            reserved,
            prepareID,
            "worker-prepare",
            NOW + 100,
            NOW + 1,
        )
        val prepared = AndroidHostDurableAggregatePolicy.settleEffect(
            prepareClaim.next,
            prepareID,
            proof(
                requireNotNull(prepareClaim.claim),
                AndroidHostCommandEffectProofOutcome.Succeeded,
                desiredArtifact = ARTIFACT_B,
                witness = "core:artifact:reload-b",
                observedAt = NOW + 2,
            ),
            NOW + 3,
        ).next
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Prepared, prepared.artifactLifecycle.phase)

        val enqueued = AndroidHostDurableAggregatePolicy.enqueueEffect(
            prepared,
            commandRef = reloadCommand(prepared).ref,
            spec = reloadSpec(EFFECT_2),
            nowUnixMs = NOW + 4,
        ).next
        val effects = history(enqueued)
        assertEquals(listOf(1L, 2L), effects.map { it.ordinal })
        assertEquals(1, effects.count { !it.state.terminal })
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Applying, enqueued.artifactLifecycle.phase)
        assertEquals(ARTIFACT_A, enqueued.artifactLifecycle.applied?.artifact)
        assertEquals(ARTIFACT_B, enqueued.artifactLifecycle.desired?.artifact)

        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostDurableAggregatePolicy.enqueueEffect(
                enqueued,
                reloadCommand(enqueued).ref,
                reloadSpec(EFFECT_3),
                NOW + 5,
            )
        }

        val reloadClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            enqueued,
            EFFECT_2,
            "worker-native",
            NOW + 200,
            NOW + 5,
        )
        val settled = AndroidHostDurableAggregatePolicy.settleEffect(
            reloadClaim.next,
            EFFECT_2,
            nativeSuccess(requireNotNull(reloadClaim.claim), NOW + 6),
            NOW + 7,
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, settled.next.artifactLifecycle.phase)
        assertEquals(ARTIFACT_B, settled.next.artifactLifecycle.applied?.artifact)
        assertEquals(setOf(HASH_B), settled.nextArtifactReferences.hashes)

        val replay = AndroidHostDurableAggregatePolicy.settleEffect(
            reconstructed(settled.next),
            EFFECT_2,
            nativeSuccess(requireNotNull(reloadClaim.claim), NOW + 6),
            NOW + 8,
        )
        assertFalse(replay.changed)
        assertEquals(settled.next, replay.next)
    }

    @Test
    fun expiredNativeClaimRequiresUnknownThenRollbackProofBeforeReadyRetry() {
        val enqueued = reloadEnqueued()
        val firstClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            enqueued,
            EFFECT_2,
            "worker-a",
            NOW + 20,
            NOW + 5,
        )
        val claim = requireNotNull(firstClaim.claim)

        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostDurableAggregatePolicy.claimEffect(
                firstClaim.next,
                EFFECT_2,
                "worker-b",
                NOW + 40,
                NOW + 20,
            )
        }
        val unknown = AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
            firstClaim.next,
            EFFECT_2,
            proof(
                claim,
                AndroidHostCommandEffectProofOutcome.Unknown,
                witness = "scheduler:lease-expired",
                detail = "native worker lease elapsed",
                observedAt = NOW + 20,
            ),
            NOW + 20,
        )
        assertEquals(AndroidHostCommandEffectState.Unknown, effect(unknown.next, EFFECT_2).state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Unknown, unknown.next.artifactLifecycle.phase)

        val ready = AndroidHostDurableAggregatePolicy.resolveUnknownEffect(
            unknown.next,
            EFFECT_2,
            proof(
                claim,
                AndroidHostCommandEffectProofOutcome.NotApplied,
                witness = "native:inspection:not-applied",
                observedAt = NOW + 21,
                proofID = PROOF_2,
            ),
            rollbackProof = AndroidTunnelArtifactApplyProof(
                AndroidTunnelArtifactOwner(TARGET, ARTIFACT_A),
                NOW + 21,
            ),
            nowUnixMs = NOW + 22,
        )
        assertEquals(AndroidHostCommandEffectState.Ready, effect(ready.next, EFFECT_2).state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, ready.next.artifactLifecycle.phase)
        assertEquals(ARTIFACT_A, ready.next.artifactLifecycle.applied?.artifact)
        assertTrue(ARTIFACT_B in ready.nextArtifactReferences.descriptors)

        val retry = AndroidHostDurableAggregatePolicy.claimEffect(
            ready.next,
            EFFECT_2,
            "worker-b",
            NOW + 100,
            NOW + 23,
        )
        assertEquals(2L, retry.claim?.attempt)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Applying, retry.next.artifactLifecycle.phase)
    }

    @Test
    fun runtimeLostReplacementStartRetainsHistoricalBaselineUntilTheColdClaim() {
        val start = command(AndroidHostCommandOperation.StartTunnel, TARGET, nonce = "7")
        val reserved = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            initialAggregate(),
            start,
            AndroidHostDurableEffectSpec(
                effectID = EFFECT_1,
                kind = AndroidHostCommandEffectKind.PrepareStartArtifact,
                targetSession = TARGET,
            ),
            NOW,
        ).next
        val prepareClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            reserved,
            EFFECT_1,
            "prepare-replacement",
            NOW + 100,
            NOW + 1,
        )
        val prepared = AndroidHostDurableAggregatePolicy.settleEffect(
            prepareClaim.next,
            EFFECT_1,
            proof(
                requireNotNull(prepareClaim.claim),
                AndroidHostCommandEffectProofOutcome.Succeeded,
                desiredArtifact = ARTIFACT_B,
                witness = "core:replacement-artifact",
                observedAt = NOW + 2,
            ),
            NOW + 3,
        ).next
        val dispatched = AndroidHostDurableAggregatePolicy.enqueueEffect(
            prepared,
            start.ref,
            startSpec(EFFECT_2),
            NOW + 4,
        ).next
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            dispatched,
            EFFECT_2,
            "native-replacement",
            NOW + 20,
            NOW + 5,
        )
        val unknown = AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
            claimed.next,
            EFFECT_2,
            proof(
                requireNotNull(claimed.claim),
                AndroidHostCommandEffectProofOutcome.Unknown,
                witness = "native:replacement-expired",
                detail = "replacement Start outcome is uncertain",
                observedAt = NOW + 20,
                proofID = PROOF_2,
            ),
            NOW + 20,
        ).next
        val runtimeLostProof = proof(
            requireNotNull(claimed.claim),
            AndroidHostCommandEffectProofOutcome.RuntimeLost,
            witness = "native:replacement-process-lost",
            detail = "replacement native resources ended with the process",
            observedAt = NOW + 21,
            proofID = PROOF_3,
        )

        val ready = AndroidHostDurableAggregatePolicy.resolveUnknownRuntimeLost(
            unknown,
            EFFECT_2,
            runtimeLostProof,
            NOW + 22,
        )
        val oldOwner = AndroidTunnelArtifactOwner(TARGET, ARTIFACT_A)
        assertEquals(AndroidHostCommandEffectState.Ready, effect(ready.next, EFFECT_2).state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Recovering, ready.next.artifactLifecycle.phase)
        assertEquals(oldOwner, ready.next.artifactLifecycle.applied)
        assertEquals(oldOwner, ready.next.artifactLifecycle.rollback)
        assertEquals(TARGET, ready.next.artifactLifecycle.transitionBaseCursor)
        assertTrue(ready.next.artifactLifecycle.cleanupOwners.isEmpty())

        val replay = AndroidHostDurableAggregatePolicy.resolveUnknownRuntimeLost(
            reconstructed(ready.next),
            EFFECT_2,
            runtimeLostProof,
            NOW + 23,
        )
        assertFalse(replay.changed)

        val coldClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            ready.next,
            EFFECT_2,
            "native-replacement-cold",
            NOW + 100,
            NOW + 23,
        )
        assertEquals(2L, coldClaim.claim?.attempt)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Applying, coldClaim.next.artifactLifecycle.phase)
        assertNull(coldClaim.next.artifactLifecycle.applied)
        assertNull(coldClaim.next.artifactLifecycle.rollback)
        assertTrue(coldClaim.next.artifactLifecycle.cleanupOwners.isEmpty())
    }

    @Test
    fun runtimeLostReloadAndRollbackKeepOnlyHistoricalRecoveryFences() {
        val enqueued = reloadEnqueued()
        val reloadClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            enqueued,
            EFFECT_2,
            "native-reload-loss",
            NOW + 20,
            NOW + 5,
        )
        val reloadUnknown = AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
            reloadClaim.next,
            EFFECT_2,
            proof(
                requireNotNull(reloadClaim.claim),
                AndroidHostCommandEffectProofOutcome.Unknown,
                witness = "native:reload-expired",
                detail = "Reload outcome is uncertain",
                observedAt = NOW + 20,
            ),
            NOW + 20,
        ).next
        val reloadReady = AndroidHostDurableAggregatePolicy.resolveUnknownRuntimeLost(
            reloadUnknown,
            EFFECT_2,
            proof(
                requireNotNull(reloadClaim.claim),
                AndroidHostCommandEffectProofOutcome.RuntimeLost,
                witness = "native:reload-process-lost",
                detail = "Reload owner resources are absent",
                observedAt = NOW + 21,
                proofID = PROOF_2,
            ),
            NOW + 22,
        ).next
        val oldOwner = AndroidTunnelArtifactOwner(TARGET, ARTIFACT_A)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Recovering, reloadReady.artifactLifecycle.phase)
        assertEquals(oldOwner, reloadReady.artifactLifecycle.applied)
        assertEquals(oldOwner, reloadReady.artifactLifecycle.rollback)
        assertTrue(reloadReady.artifactLifecycle.cleanupOwners.isEmpty())

        val reloadRecoveryClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            reloadReady,
            EFFECT_2,
            "native-reload-cold",
            NOW + 100,
            NOW + 23,
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Applying, reloadRecoveryClaim.next.artifactLifecycle.phase)
        assertEquals(oldOwner, reloadRecoveryClaim.next.artifactLifecycle.applied)
        assertTrue(reloadRecoveryClaim.next.artifactLifecycle.cleanupOwners.isEmpty())

        val rollbackSource = reloadEnqueued()
        val initialReloadClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            rollbackSource,
            EFFECT_2,
            "native-reload-failure",
            NOW + 100,
            NOW + 5,
        )
        val rollbackReady = AndroidHostDurableAggregatePolicy.settleAndEnqueue(
            initialReloadClaim.next,
            EFFECT_2,
            proof(
                requireNotNull(initialReloadClaim.claim),
                AndroidHostCommandEffectProofOutcome.FailedTerminal,
                witness = "native:reload-failed",
                detail = "native Reload failed",
                observedAt = NOW + 6,
            ),
            AndroidHostDurableEffectSpec(
                effectID = EFFECT_3,
                kind = AndroidHostCommandEffectKind.RollbackNativeTunnel,
                targetSession = DESIRED,
                desiredSession = TARGET,
                desiredArtifact = ARTIFACT_A,
                appliedArtifact = ARTIFACT_A,
            ),
            NOW + 7,
        ).next
        val rollbackClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            rollbackReady,
            EFFECT_3,
            "native-rollback-loss",
            NOW + 20,
            NOW + 8,
        )
        val rollbackUnknown = AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
            rollbackClaim.next,
            EFFECT_3,
            proof(
                requireNotNull(rollbackClaim.claim),
                AndroidHostCommandEffectProofOutcome.Unknown,
                witness = "native:rollback-expired",
                detail = "Rollback outcome is uncertain",
                observedAt = NOW + 20,
                proofID = PROOF_3,
            ),
            NOW + 20,
        ).next
        val rollbackRecovered = AndroidHostDurableAggregatePolicy.resolveUnknownRuntimeLost(
            rollbackUnknown,
            EFFECT_3,
            proof(
                requireNotNull(rollbackClaim.claim),
                AndroidHostCommandEffectProofOutcome.RuntimeLost,
                witness = "native:rollback-process-lost",
                detail = "Rollback owner resources are absent",
                observedAt = NOW + 21,
                proofID = PROOF_4,
            ),
            NOW + 22,
        ).next
        assertEquals(AndroidHostCommandEffectState.Ready, effect(rollbackRecovered, EFFECT_3).state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Failed, rollbackRecovered.artifactLifecycle.phase)
        assertEquals(oldOwner, rollbackRecovered.artifactLifecycle.rollback)

        val rollbackRecoveryClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            rollbackRecovered,
            EFFECT_3,
            "native-rollback-cold",
            NOW + 100,
            NOW + 23,
        )
        assertEquals(2L, rollbackRecoveryClaim.claim?.attempt)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Failed, rollbackRecoveryClaim.next.artifactLifecycle.phase)
    }

    @Test
    fun supersededProcessReloadGoesDirectlyFromActiveClaimToRecoveringReadyInOneCas() {
        val enqueued = reloadEnqueued()
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = enqueued,
            effectID = EFFECT_2,
            leaseOwner = OLD_PROCESS_EPOCH.leaseOwner(),
            leaseUntilUnixMs = NOW + 100,
            nowUnixMs = NOW + 5,
        )
        val claim = requireNotNull(claimed.claim)
        val fence = crossProcessFence(claim, "native-rollover:reload")
        val runtimeLost = proof(
            claim = claim,
            outcome = AndroidHostCommandEffectProofOutcome.RuntimeLost,
            witness = fence.externalWitnessID,
            detail = "old Reload runtime resources ended with their process",
            observedAt = NOW + 7,
            proofID = PROOF_2,
        ).copy(nativeRuntimeFence = fence)

        val ready = AndroidHostDurableAggregatePolicy.resolveSupersededProcessRuntimeLost(
            aggregate = claimed.next,
            effectID = EFFECT_2,
            proof = runtimeLost,
            currentProcessEpoch = CURRENT_PROCESS_EPOCH,
            nowUnixMs = NOW + 8,
        )

        assertEquals(
            AndroidHostDurableMutationKind.ResolveSupersededProcessClaim,
            ready.mutation,
        )
        assertEquals(claimed.next.version.generation + 1, ready.next.version.generation)
        assertEquals(AndroidHostCommandEffectState.Ready, effect(ready.next, EFFECT_2).state)
        assertEquals(
            AndroidHostCommandEffectProofOutcome.RuntimeLost,
            effect(ready.next, EFFECT_2).lastProof?.outcome,
        )
        val oldOwner = AndroidTunnelArtifactOwner(TARGET, ARTIFACT_A)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Recovering, ready.next.artifactLifecycle.phase)
        assertEquals(oldOwner, ready.next.artifactLifecycle.applied)
        assertEquals(oldOwner, ready.next.artifactLifecycle.rollback)
        assertTrue(ready.next.artifactLifecycle.cleanupOwners.isEmpty())

        val recoveryClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = ready.next,
            effectID = EFFECT_2,
            leaseOwner = CURRENT_PROCESS_EPOCH.leaseOwner(),
            leaseUntilUnixMs = NOW + 200,
            nowUnixMs = NOW + 9,
        )
        assertEquals(2L, recoveryClaim.claim?.attempt)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Applying, recoveryClaim.next.artifactLifecycle.phase)
        assertEquals(oldOwner, recoveryClaim.next.artifactLifecycle.applied)
    }

    @Test
    fun unknownReloadResolvesSuccessFailureAndCancellationWithExactLifecycleProofs() {
        val enqueued = reloadEnqueued()
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            enqueued,
            EFFECT_2,
            "worker-unknown-outcomes",
            NOW + 20,
            NOW + 5,
        )
        val claim = requireNotNull(claimed.claim)
        val unknown = AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
            claimed.next,
            EFFECT_2,
            proof(
                claim,
                AndroidHostCommandEffectProofOutcome.Unknown,
                witness = "scheduler:lease-expired",
                detail = "native worker outcome is uncertain",
                observedAt = NOW + 20,
            ),
            NOW + 20,
        ).next
        val rollback = AndroidTunnelArtifactApplyProof(
            AndroidTunnelArtifactOwner(TARGET, ARTIFACT_A),
            NOW + 21,
        )

        val successProof = proof(
            claim,
            AndroidHostCommandEffectProofOutcome.Succeeded,
            desiredArtifact = ARTIFACT_B,
            witness = "native:desired-owner",
            observedAt = NOW + 21,
            proofID = PROOF_2,
        )
        val succeeded = AndroidHostDurableAggregatePolicy.resolveUnknownEffect(
            unknown,
            EFFECT_2,
            successProof,
            nowUnixMs = NOW + 22,
        )
        assertEquals(AndroidHostCommandEffectState.Succeeded, effect(succeeded.next, EFFECT_2).state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, succeeded.next.artifactLifecycle.phase)
        assertEquals(ARTIFACT_B, succeeded.next.artifactLifecycle.applied?.artifact)
        assertEquals(AndroidTunnelSessionPhase.Active, succeeded.next.tunnelPhase)
        val successReplay = AndroidHostDurableAggregatePolicy.resolveUnknownEffect(
            reconstructed(succeeded.next),
            EFFECT_2,
            successProof,
            nowUnixMs = NOW + 50,
        )
        assertFalse(successReplay.changed)

        val failed = AndroidHostDurableAggregatePolicy.resolveUnknownEffect(
            unknown,
            EFFECT_2,
            proof(
                claim,
                AndroidHostCommandEffectProofOutcome.FailedTerminal,
                witness = "native:terminal-failure",
                detail = "native reload failed",
                observedAt = NOW + 21,
                proofID = PROOF_2,
            ),
            nowUnixMs = NOW + 22,
        )
        assertEquals(AndroidHostCommandEffectState.FailedTerminal, effect(failed.next, EFFECT_2).state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Failed, failed.next.artifactLifecycle.phase)
        assertEquals(ARTIFACT_A, failed.next.artifactLifecycle.applied?.artifact)
        assertEquals(ARTIFACT_B, failed.next.artifactLifecycle.desired?.artifact)

        val cancelled = AndroidHostDurableAggregatePolicy.resolveUnknownEffect(
            unknown,
            EFFECT_2,
            proof(
                claim,
                AndroidHostCommandEffectProofOutcome.Cancelled,
                witness = "native:cancelled",
                detail = "native reload was cancelled",
                observedAt = NOW + 21,
                proofID = PROOF_2,
            ),
            rollbackProof = rollback,
            nowUnixMs = NOW + 22,
        )
        assertEquals(AndroidHostCommandEffectState.Cancelled, effect(cancelled.next, EFFECT_2).state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, cancelled.next.artifactLifecycle.phase)
        assertEquals(ARTIFACT_A, cancelled.next.artifactLifecycle.applied?.artifact)

    }

    @Test
    fun exactClaimReplayAfterProcessReloadDoesNotAdvanceCasOrReleaseAnotherClaim() {
        val reserved = reserveReload()
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            reserved,
            EFFECT_1,
            "worker-stable",
            NOW + 100,
            NOW + 1,
        )
        assertTrue(claimed.changed)
        assertEquals(1L, claimed.claim?.attempt)

        val replay = AndroidHostDurableAggregatePolicy.claimEffect(
            reconstructed(claimed.next),
            EFFECT_1,
            "worker-stable",
            NOW + 100,
            NOW + 2,
        )
        assertFalse(replay.changed)
        assertEquals(claimed.next.version, replay.next.version)
        assertNull(replay.claim)
        assertEquals(AndroidHostDurableMutationKind.Replay, replay.mutation)
    }

    @Test
    fun nativeBlockedStopIsDurablyReservedReloadedAndPromotedAfterProof() {
        val enqueued = reloadEnqueued()
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            enqueued,
            EFFECT_2,
            "worker-native",
            NOW + 100,
            NOW + 5,
        )
        val stop = stopIntent(DESIRED)
        val reserved = AndroidHostDurableAggregatePolicy.planStop(
            claimed.next,
            stop,
            stoppedCursor = null,
            cancellationEvidence = null,
            nowUnixMs = NOW + 6,
        )
        assertEquals(AndroidHostDurableMutationKind.ReserveStop, reserved.mutation)
        assertEquals(AndroidHostCommandState.Reserved, reserved.next.lifecycleOwnership.reservedStop?.command?.state)
        assertEquals(2, reserved.next.commands.size)

        val reloadReplay = AndroidHostDurableAggregatePolicy.planStop(
            reconstructed(reserved.next),
            stop,
            stoppedCursor = null,
            cancellationEvidence = null,
            nowUnixMs = NOW + 7,
        )
        assertFalse(reloadReplay.changed)
        assertTrue(reloadReplay.lifecyclePlan is AndroidHostLifecycleOwnershipPlan.WaitForNativeConvergence)

        val nativeSettled = AndroidHostDurableAggregatePolicy.settleEffect(
            reserved.next,
            EFFECT_2,
            nativeSuccess(requireNotNull(claimed.claim), NOW + 8),
            NOW + 9,
        ).next
        assertThrows(AndroidHostDurableAggregateException::class.java) {
            AndroidHostDurableAggregatePolicy.completeCommand(
                nativeSettled,
                reloadCommand(nativeSettled),
                resultJSON = "{}",
                nowUnixMs = NOW + 10,
            )
        }
        val promoted = AndroidHostDurableAggregatePolicy.planStop(
            nativeSettled,
            stop,
            stoppedCursor = null,
            cancellationEvidence = null,
            nowUnixMs = NOW + 10,
        )
        assertEquals(AndroidHostDurableMutationKind.PromoteStop, promoted.mutation)
        assertNull(promoted.next.lifecycleOwnership.reservedStop)
        assertEquals(AndroidHostCommandOperation.StopTunnel, promoted.next.lifecycleOwnership.executionOwner?.command?.ref?.operation)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopping, promoted.next.artifactLifecycle.phase)
        val stopEffect = promoted.next.lifecycleOwnership.executionOwner!!.effects.single()
        assertEquals(AndroidHostCommandEffectKind.StopNativeTunnel, stopEffect.kind)
        assertEquals(ARTIFACT_B, stopEffect.appliedArtifact)

        val stopClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            promoted.next,
            stopEffect.effectID,
            "worker-stop",
            NOW + 100,
            NOW + 11,
        )
        val stopped = AndroidHostDurableAggregatePolicy.settleEffect(
            stopClaim.next,
            stopEffect.effectID,
            cleanupSuccess(requireNotNull(stopClaim.claim), requireNotNull(stopEffect.cleanupTarget), NOW + 12),
            NOW + 13,
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, stopped.next.artifactLifecycle.phase)
        assertNull(stopped.next.lifecycleOwnership.executionOwner)
        assertEquals(AndroidHostCommandState.Committed, stopped.next.commands.getValue(stop.commandRef.logicalID).state)
    }

    @Test
    fun stopPromotionPreservesEveryCleanupOwnerAcrossOrdinalEffects() {
        val aggregate = replacementStartAggregate()
        val stop = stopIntent(NEW_SESSION)
        val promoted = AndroidHostDurableAggregatePolicy.planStop(
            aggregate,
            stop,
            stoppedCursor = STOPPED,
            cancellationEvidence = null,
            nowUnixMs = NOW + 1,
        )
        val takeover = promoted.lifecyclePlan as AndroidHostLifecycleOwnershipPlan.StopTakeover
        assertEquals(1, takeover.remainingCleanupOwners.size)
        assertEquals(2, promoted.next.artifactLifecycle.cleanupOwners.size)
        assertEquals(AndroidHostCommandState.Running, promoted.next.commands.getValue(stop.commandRef.logicalID).state)

        val first = promoted.next.lifecycleOwnership.executionOwner!!.effects.single()
        val firstClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            promoted.next,
            first.effectID,
            "cleanup-1",
            NOW + 100,
            NOW + 2,
        )
        val once = AndroidHostDurableAggregatePolicy.settleEffect(
            firstClaim.next,
            first.effectID,
            cleanupSuccess(requireNotNull(firstClaim.claim), requireNotNull(first.cleanupTarget), NOW + 3),
            NOW + 4,
        ).next
        assertEquals(1, once.artifactLifecycle.cleanupOwners.size)
        assertEquals(AndroidHostCommandState.Running, once.commands.getValue(stop.commandRef.logicalID).state)

        val remaining = once.artifactLifecycle.cleanupOwners.single()
        val secondReady = AndroidHostDurableAggregatePolicy.enqueueEffect(
            once,
            stop.commandRef,
            AndroidHostDurableEffectSpec(
                effectID = EFFECT_3,
                kind = AndroidHostCommandEffectKind.CleanupSupersededTunnel,
                targetSession = remaining.sessionCursor,
                appliedArtifact = remaining.artifact,
                cleanupTarget = remaining.sessionCursor,
            ),
            NOW + 5,
        ).next
        assertEquals(listOf(1L, 2L), history(secondReady, stop.commandRef.logicalID).map { it.ordinal })
        val secondClaim = AndroidHostDurableAggregatePolicy.claimEffect(
            secondReady,
            EFFECT_3,
            "cleanup-2",
            NOW + 100,
            NOW + 6,
        )
        val complete = AndroidHostDurableAggregatePolicy.settleEffect(
            secondClaim.next,
            EFFECT_3,
            cleanupSuccess(requireNotNull(secondClaim.claim), remaining.sessionCursor, NOW + 7),
            NOW + 8,
        ).next
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, complete.artifactLifecycle.phase)
        assertEquals(AndroidHostCommandState.Committed, complete.commands.getValue(stop.commandRef.logicalID).state)
        assertNull(complete.lifecycleOwnership.executionOwner)
    }

    @Test
    fun aggregateRejectsOrdinalGapsMultipleNonterminalEffectsAndVersionOverflow() {
        val command = command(AndroidHostCommandOperation.ApplyTunnelPreferences, TARGET)
        val first = AndroidHostCommandEffectPolicy.ready(
            EFFECT_1,
            ordinal = 1,
            commandRef = command.ref,
            kind = AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
            targetSession = TARGET,
            appliedArtifact = ARTIFACT_A,
            nowUnixMs = NOW,
        )
        val gap = AndroidHostCommandEffectPolicy.ready(
            EFFECT_2,
            ordinal = 3,
            commandRef = command.ref,
            kind = AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
            targetSession = TARGET,
            appliedArtifact = ARTIFACT_A,
            nowUnixMs = NOW,
        )
        assertThrows(AndroidHostDurableAggregateException::class.java) {
            aggregateWith(command, listOf(first, gap))
        }
        val second = gap.copy(ordinal = 2)
        assertThrows(AndroidHostDurableAggregateException::class.java) {
            aggregateWith(command, listOf(first, second))
        }

        val overflow = initialAggregate().copy(
            version = AndroidHostStateVersion(HOST_LINEAGE, Long.MAX_VALUE),
        )
        assertThrows(AndroidHostDurableAggregateException::class.java) {
            AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
                overflow,
                command,
                prepareReloadSpec(EFFECT_1),
                NOW,
            )
        }
    }

    @Test
    fun artifactOwnerFenceIsPartOfEveryCasAndCannotBeReusedAfterTransition() {
        val reserved = reserveReload()
        val claim = AndroidHostDurableAggregatePolicy.claimEffect(
            reserved,
            EFFECT_1,
            "worker-prepare",
            NOW + 100,
            NOW + 1,
        )
        val settled = AndroidHostDurableAggregatePolicy.settleEffect(
            claim.next,
            EFFECT_1,
            proof(
                requireNotNull(claim.claim),
                AndroidHostCommandEffectProofOutcome.Succeeded,
                desiredArtifact = ARTIFACT_B,
                witness = "core:artifact:fence",
                observedAt = NOW + 2,
            ),
            NOW + 3,
        )
        assertNotEquals(settled.expectedArtifactFence, AndroidTunnelArtifactLifecycle.ownerFence(settled.next.artifactLifecycle))
        assertThrows(IllegalStateException::class.java) {
            AndroidTunnelArtifactLifecycle.requireOwnerFence(
                settled.next.artifactLifecycle,
                settled.expectedArtifactFence,
            )
        }
        assertEquals(
            AndroidTunnelArtifactLifecycle.references(settled.next.artifactLifecycle),
            settled.nextArtifactReferences,
        )
    }

    private fun reserveReload(): AndroidHostDurableAggregate {
        val command = command(AndroidHostCommandOperation.ApplyTunnelPreferences, TARGET)
        return AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            initialAggregate(),
            command,
            prepareReloadSpec(EFFECT_1),
            NOW,
        ).next
    }

    private fun reloadEnqueued(): AndroidHostDurableAggregate {
        val reserved = reserveReload()
        val claim = AndroidHostDurableAggregatePolicy.claimEffect(
            reserved,
            EFFECT_1,
            "worker-prepare",
            NOW + 100,
            NOW + 1,
        )
        val prepared = AndroidHostDurableAggregatePolicy.settleEffect(
            claim.next,
            EFFECT_1,
            proof(
                requireNotNull(claim.claim),
                AndroidHostCommandEffectProofOutcome.Succeeded,
                desiredArtifact = ARTIFACT_B,
                witness = "core:artifact:reload-b",
                observedAt = NOW + 2,
            ),
            NOW + 3,
        ).next
        return AndroidHostDurableAggregatePolicy.enqueueEffect(
            prepared,
            reloadCommand(prepared).ref,
            reloadSpec(EFFECT_2),
            NOW + 4,
        ).next
    }

    private fun initialAggregate(): AndroidHostDurableAggregate {
        val artifact = AndroidTunnelArtifactLifecycle.restoreStable(
            AndroidTunnelArtifactOwner(TARGET, ARTIFACT_A),
        )
        return AndroidHostDurableAggregate(
            version = AndroidHostStateVersion(HOST_LINEAGE, 1),
            commands = emptyMap(),
            effectHistories = emptyMap(),
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
            artifactLifecycle = artifact,
            tunnelPhase = AndroidTunnelSessionPhase.Active,
        )
    }

    private fun emptyAggregate() = AndroidHostDurableAggregate(
        version = AndroidHostStateVersion(HOST_LINEAGE, 1),
        commands = emptyMap(),
        effectHistories = emptyMap(),
        lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
        artifactLifecycle = AndroidTunnelArtifactLifecycle.empty(),
        tunnelPhase = null,
    )

    private fun replacementStartAggregate(): AndroidHostDurableAggregate {
        val old = AndroidTunnelArtifactOwner(TARGET, ARTIFACT_A)
        val desired = AndroidTunnelArtifactOwner(NEW_SESSION, ARTIFACT_B)
        val stable = AndroidTunnelArtifactLifecycle.proveDesired(
            AndroidTunnelArtifactLifecycle.dispatchPrepared(
                AndroidTunnelArtifactLifecycle.prepareStart(
                    AndroidTunnelArtifactLifecycle.restoreStable(old),
                    ARTIFACT_B,
                ),
                NEW_SESSION,
            ),
            AndroidTunnelArtifactApplyProof(desired, NOW),
        )
        val command = command(AndroidHostCommandOperation.StartTunnel, NEW_SESSION)
        return AndroidHostDurableAggregate(
            version = AndroidHostStateVersion(HOST_LINEAGE, 1),
            commands = mapOf(command.ref.logicalID to command),
            effectHistories = mapOf(command.ref.logicalID to emptyList()),
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(
                AndroidHostLifecycleOwner(command, emptyList()),
                null,
            ),
            artifactLifecycle = stable,
            tunnelPhase = AndroidTunnelSessionPhase.Active,
        )
    }

    private fun aggregateWith(
        command: AndroidHostCommandRecord,
        effects: List<AndroidHostCommandEffect>,
    ) = AndroidHostDurableAggregate(
        version = AndroidHostStateVersion(HOST_LINEAGE, 1),
        commands = mapOf(command.ref.logicalID to command),
        effectHistories = mapOf(command.ref.logicalID to effects),
        lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(
            AndroidHostLifecycleOwner(command, effects),
            null,
        ),
        artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(
            AndroidTunnelArtifactOwner(TARGET, ARTIFACT_A),
        ),
        tunnelPhase = AndroidTunnelSessionPhase.Active,
    )

    private fun command(
        operation: AndroidHostCommandOperation,
        target: AndroidTunnelSessionCursor?,
        nonce: String = "1",
    ): AndroidHostCommandRecord {
        val ref = ref(operation, nonce)
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = "{\"operation\":\"${operation.protoSymbol}\"}",
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = NOW,
            terminalUnixMs = null,
            targetSession = target,
        )
    }

    private fun stopIntent(target: AndroidTunnelSessionCursor) = AndroidHostLifecycleIntent(
        commandRef = ref(AndroidHostCommandOperation.StopTunnel, "2"),
        canonicalPayload = "{\"operation\":\"OPERATION_STOP_TUNNEL\"}",
        expectedTunnel = target,
    )

    private fun ref(operation: AndroidHostCommandOperation, nonce: String = "1") =
        AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${nonce.repeat(32)}",
            operation = operation,
            payloadFingerprint = "sha256:${nonce.repeat(64)}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )

    private fun prepareReloadSpec(effectID: String) = AndroidHostDurableEffectSpec(
        effectID = effectID,
        kind = AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
        targetSession = TARGET,
        appliedArtifact = ARTIFACT_A,
    )

    private fun prepareStartSpec(effectID: String) = AndroidHostDurableEffectSpec(
        effectID = effectID,
        kind = AndroidHostCommandEffectKind.PrepareStartArtifact,
    )

    private fun permissionSpec(
        effectID: String,
        desiredSession: AndroidTunnelSessionCursor = NEW_SESSION,
    ) = AndroidHostDurableEffectSpec(
        effectID = effectID,
        kind = AndroidHostCommandEffectKind.RequestVpnPermission,
        desiredSession = desiredSession,
        desiredArtifact = ARTIFACT_B,
    )

    private fun startSpec(
        effectID: String,
        desiredSession: AndroidTunnelSessionCursor = NEW_SESSION,
    ) = AndroidHostDurableEffectSpec(
        effectID = effectID,
        kind = AndroidHostCommandEffectKind.StartNativeTunnel,
        desiredSession = desiredSession,
        desiredArtifact = ARTIFACT_B,
    )

    private fun reloadSpec(effectID: String) = AndroidHostDurableEffectSpec(
        effectID = effectID,
        kind = AndroidHostCommandEffectKind.ReloadNativeTunnel,
        targetSession = TARGET,
        desiredSession = DESIRED,
        desiredArtifact = ARTIFACT_B,
        appliedArtifact = ARTIFACT_A,
    )

    private fun proof(
        claim: AndroidHostCommandEffectClaim,
        outcome: AndroidHostCommandEffectProofOutcome,
        desiredArtifact: AndroidTunnelArtifactDescriptor? = null,
        cleanupTarget: AndroidTunnelSessionCursor? = null,
        permissionGranted: Boolean? = null,
        witness: String,
        detail: String? = null,
        observedAt: Long,
        proofID: String = PROOF_1,
    ) = AndroidHostCommandEffectProof(
        proofID = proofID,
        claim = claim,
        outcome = outcome,
        observedUnixMs = observedAt,
        nativeOwnerObservation = if (
            outcome == AndroidHostCommandEffectProofOutcome.FailedTerminal
        ) {
            when (claim.kind) {
                AndroidHostCommandEffectKind.StartNativeTunnel ->
                    AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied
                AndroidHostCommandEffectKind.ReloadNativeTunnel ->
                    AndroidHostCommandNativeOwnerObservation.PreviousOwnerRetained
                AndroidHostCommandEffectKind.RollbackNativeTunnel ->
                    AndroidHostCommandNativeOwnerObservation.FailedDesiredOwnerRetained
                AndroidHostCommandEffectKind.StopNativeTunnel,
                AndroidHostCommandEffectKind.CleanupSupersededTunnel,
                -> AndroidHostCommandNativeOwnerObservation.CleanupOwnerRetained
                else -> null
            }
        } else {
            null
        },
        desiredArtifact = desiredArtifact,
        cleanupTarget = cleanupTarget,
        permissionGranted = permissionGranted,
        externalWitnessID = witness,
        detail = detail,
    )

    private fun crossProcessFence(
        claim: AndroidHostCommandEffectClaim,
        witness: String,
    ): AndroidPlatformNativeRuntimeCommitFence = AndroidPlatformNativeRuntimeCommitFence(
        receiptKey = AndroidPlatformNativeRuntimeReceiptKey.forClaim(
            claim,
            OLD_PROCESS_EPOCH,
            serviceGeneration = 7,
        ),
        receiptPhase = AndroidPlatformNativeRuntimeReceiptPhase.Succeeded,
        receiptRecordedUnixMs = NOW + 6,
        processEpoch = CURRENT_PROCESS_EPOCH,
        serviceGeneration = null,
        runtimeLifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
        resourceRevision = 4,
        runtimeUpdatedUnixMs = NOW + 6,
        externalWitnessID = witness,
    )

    private fun nativeSuccess(
        claim: AndroidHostCommandEffectClaim,
        observedAt: Long,
    ) = proof(
        claim,
        AndroidHostCommandEffectProofOutcome.Succeeded,
        desiredArtifact = ARTIFACT_B,
        witness = "native-owner:reload-b",
        observedAt = observedAt,
    )

    private fun cleanupSuccess(
        claim: AndroidHostCommandEffectClaim,
        target: AndroidTunnelSessionCursor,
        observedAt: Long,
    ) = proof(
        claim,
        AndroidHostCommandEffectProofOutcome.Succeeded,
        cleanupTarget = target,
        witness = "native-cleanup:${target.ref.token.take(8)}",
        observedAt = observedAt,
    )

    private fun history(
        aggregate: AndroidHostDurableAggregate,
        logicalID: String = aggregate.lifecycleOwnership.executionOwner!!.command.ref.logicalID,
    ) = aggregate.effectHistories.getValue(logicalID)

    private fun effect(aggregate: AndroidHostDurableAggregate, effectID: String) =
        aggregate.effectHistories.values.flatten().single { it.effectID == effectID }

    private fun reloadCommand(aggregate: AndroidHostDurableAggregate) =
        aggregate.commands.values.single { it.ref.operation == AndroidHostCommandOperation.ApplyTunnelPreferences }

    /** Rebuilds every aggregate collection/row boundary to simulate a Store decode after death. */
    private fun reconstructed(value: AndroidHostDurableAggregate): AndroidHostDurableAggregate {
        val commands = value.commands.mapValues { (_, command) ->
            command.copy(
                ref = command.ref.copy(),
                targetSession = command.targetSession?.copy(),
                error = command.error?.copy(),
            )
        }
        val effects = value.effectHistories.mapValues { (_, history) ->
            history.map { effect ->
                effect.copy(
                    commandRef = effect.commandRef.copy(),
                    targetSession = effect.targetSession?.copy(),
                    desiredSession = effect.desiredSession?.copy(),
                    desiredArtifact = effect.desiredArtifact?.deepCopy(),
                    appliedArtifact = effect.appliedArtifact?.deepCopy(),
                    cleanupTarget = effect.cleanupTarget?.copy(),
                    lastProof = effect.lastProof?.copy(
                        desiredArtifact = effect.lastProof.desiredArtifact?.deepCopy(),
                        cleanupTarget = effect.lastProof.cleanupTarget?.copy(),
                    ),
                )
            }
        }
        val owner = value.lifecycleOwnership.executionOwner?.let {
            val id = it.command.ref.logicalID
            AndroidHostLifecycleOwner(commands.getValue(id), effects.getValue(id))
        }
        val waiter = value.lifecycleOwnership.reservedStop?.let {
            it.copy(
                command = commands.getValue(it.command.ref.logicalID),
                blockingOwnerRef = it.blockingOwnerRef.copy(),
                cleanupTargetAtReservation = it.cleanupTargetAtReservation.copy(),
            )
        }
        return AndroidHostDurableAggregate(
            version = value.version.copy(),
            commands = commands,
            effectHistories = effects,
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(owner, waiter),
            artifactLifecycle = value.artifactLifecycle.deepCopy(),
            tunnelPhase = value.tunnelPhase,
        )
    }

    private fun AndroidTunnelArtifactLifecycleState.deepCopy() = copy(
        durableCursor = durableCursor?.copy(),
        transitionBaseCursor = transitionBaseCursor?.copy(),
        prepared = prepared?.copy(
            expectedCursor = prepared.expectedCursor?.copy(),
            artifact = prepared.artifact.deepCopy(),
        ),
        desired = desired?.deepCopy(),
        applied = applied?.deepCopy(),
        rollback = rollback?.deepCopy(),
        cleanupOwners = cleanupOwners.mapTo(mutableSetOf()) { it.deepCopy() },
        retainedArtifacts = retainedArtifacts.mapTo(mutableSetOf()) { it.deepCopy() },
    )

    private fun AndroidTunnelArtifactOwner.deepCopy() = copy(
        sessionCursor = sessionCursor.copy(),
        artifact = artifact.deepCopy(),
    )

    private fun AndroidTunnelArtifactDescriptor.deepCopy() = copy(
        content = content.copy(),
        provenance = provenance.copy(sourceStateVersion = provenance.sourceStateVersion.copy()),
    )

    private companion object {
        const val NOW = 1_735_689_600_000L
        const val HOST_LINEAGE = "h1:11111111111111111111111111111111"
        const val EFFECT_1 = "e1:11111111111111111111111111111111"
        const val EFFECT_2 = "e1:22222222222222222222222222222222"
        const val EFFECT_3 = "e1:33333333333333333333333333333333"
        const val PROOF_1 = "p1:11111111111111111111111111111111"
        const val PROOF_2 = "p1:22222222222222222222222222222222"
        const val PROOF_3 = "p1:33333333333333333333333333333333"
        const val PROOF_4 = "p1:44444444444444444444444444444444"
        val OLD_PROCESS_EPOCH =
            AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"6".repeat(64)}")
        val CURRENT_PROCESS_EPOCH =
            AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"7".repeat(64)}")
        val HASH_A = "a".repeat(64)
        val HASH_B = "b".repeat(64)
        val TARGET = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("1".repeat(64), 4),
            revision = 9,
            updatedUnixMs = NOW - 100,
        )
        val DESIRED = AndroidTunnelSessionCursor(
            TARGET.ref,
            revision = 10,
            updatedUnixMs = NOW - 50,
        )
        val NEW_SESSION = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("2".repeat(64), 5),
            revision = 1,
            updatedUnixMs = NOW - 25,
        )
        val FIRST_SESSION = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("4".repeat(64), 1),
            revision = 1,
            updatedUnixMs = NOW - 25,
        )
        val FIRST_STOPPED = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("5".repeat(64), 2),
            revision = 1,
            updatedUnixMs = NOW + 100,
        )
        val STOPPED = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("3".repeat(64), 6),
            revision = 1,
            updatedUnixMs = NOW + 100,
        )
        val ARTIFACT_A = AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity(HASH_A, 1_024),
            provenance = AndroidTunnelArtifactProvenance(
                sourceStateVersion = AndroidCoreStateVersion("s1:${"a".repeat(32)}", 7),
                smartRouting = false,
            ),
        )
        val ARTIFACT_B = AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity(HASH_B, 2_048),
            provenance = AndroidTunnelArtifactProvenance(
                sourceStateVersion = AndroidCoreStateVersion("s1:${"a".repeat(32)}", 8),
                smartRouting = true,
            ),
        )
    }
}

package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformReloadAuthorityTransitionPolicyTest {
    @Test
    fun `active reload reservation is one Authority CAS with late durable replay`() {
        val current = activeAuthority()
        val command = reloadCommand()

        val transition = policy.reserveReload(
            current,
            command,
            expectedHostStateVersion = version(1),
            expectedPreferencesGeneration = 3,
            newSmartRouting = true,
            applied = applied(),
            prepareEffectID = PREPARE_ID,
            nowUnixMs = NOW,
        )
        val commit = transition.commit()
        val reserved = commit.transaction.authority

        assertEquals(version(1), commit.transaction.expectedHostStateVersion)
        assertEquals(version(2), reserved.host.version)
        assertEquals(current.tunnelSession, reserved.tunnelSession)
        assertEquals(current.preferences, reserved.preferences)
        assertEquals(current.host.artifactLifecycle, reserved.host.artifactLifecycle)
        assertEquals(AndroidHostCommandPhase.Preparing, reserved.command().phase)
        assertEquals(AndroidHostCommandEffectState.Ready, reserved.effect(PREPARE_ID).state)
        assertEquals(AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact, commit.postCommitWork?.kind)
        assertTrue(commit.transaction.artifactWrites.isEmpty())

        val immediateReplay = reserveReplay(reserved, command)
        assertSame(
            reserved,
            (immediateReplay as AndroidPlatformStateAuthorityTransition.Replay).authority,
        )

        val claimed = claim(reserved, PREPARE_ID, NOW + 1)
        val claimedReplay = reserveReplay(claimed.authority, command)
        assertSame(
            claimed.authority,
            (claimedReplay as AndroidPlatformStateAuthorityTransition.Replay).authority,
        )
    }

    @Test
    fun `prepare success atomically advances preferences session lifecycle and artifact bytes`() {
        val scenario = claimedPreparation()

        val transition = policy.continuePreparedReload(
            current = scenario.authority,
            prepareProof = scenario.proof,
            expectedPreferencesGeneration = 3,
            newSmartRouting = true,
            applied = applied(),
            desired = desired(),
            reloadEffectID = RELOAD_ID,
            nowUnixMs = NOW + 3,
        )
        val commit = transition.commit()
        val dispatched = commit.transaction.authority

        assertEquals(version(3), commit.transaction.expectedHostStateVersion)
        assertEquals(version(4), dispatched.host.version)
        assertEquals(AndroidPlatformPreferences("zh-CN", true, 4), dispatched.preferences)
        assertEquals(DESIRED_CURSOR, dispatched.tunnelSession?.cursor())
        assertEquals(AndroidRuntimeApplyState.Pending, dispatched.tunnelSession?.runtimeApply?.state)
        assertEquals(CORE_APPLIED, dispatched.tunnelSession?.runtimeApply?.appliedCoreStateVersion)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Applying, dispatched.host.artifactLifecycle.phase)
        assertEquals(desired().descriptor, dispatched.host.artifactLifecycle.desired?.artifact)
        assertEquals(applied().descriptor, dispatched.host.artifactLifecycle.applied?.artifact)
        assertEquals(AndroidHostCommandPhase.Dispatched, dispatched.command().phase)
        assertEquals(APPLIED_CURSOR, dispatched.command().targetSession)
        assertEquals(AndroidHostCommandEffectState.Ready, dispatched.effect(RELOAD_ID).state)
        assertEquals(RELOAD_ID, commit.postCommitWork?.effectID)
        assertEquals(1, commit.transaction.artifactWrites.size)
        assertArrayEquals(
            desired().config.toByteArray(StandardCharsets.UTF_8),
            commit.transaction.artifactWrites.single().bytes(),
        )

        val replay = policy.continuePreparedReload(
            current = dispatched,
            prepareProof = scenario.proof,
            expectedPreferencesGeneration = 3,
            newSmartRouting = true,
            applied = applied(),
            desired = desired(),
            reloadEffectID = RELOAD_ID,
            nowUnixMs = NOW + 20,
        )
        assertSame(
            dispatched,
            (replay as AndroidPlatformStateAuthorityTransition.Replay).authority,
        )
    }

    @Test
    fun `claimed native Reload success closes stable applied command and supports late reserve replay`() {
        val preparation = claimedPreparation()
        val dispatched = policy.continuePreparedReload(
            preparation.authority,
            preparation.proof,
            3,
            true,
            applied(),
            desired(),
            RELOAD_ID,
            NOW + 3,
        ).commit().transaction.authority
        val claimed = claim(dispatched, RELOAD_ID, NOW + 4)
        val proof = nativeSuccess(claimed.claim, NOW + 5)
        val commandFence = claimed.authority.command()

        val transition = policy.completeNativeReloadSuccess(
            current = claimed.authority,
            nativeProof = proof,
            applied = applied(),
            desired = desired(),
            commandFence = commandFence,
            resultJSON = RESULT,
            nowUnixMs = NOW + 6,
        )
        val commit = transition.commit()
        val stable = commit.transaction.authority

        assertEquals(version(5), commit.transaction.expectedHostStateVersion)
        assertEquals(version(6), stable.host.version)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, stable.host.artifactLifecycle.phase)
        assertEquals(desired().descriptor, stable.host.artifactLifecycle.applied?.artifact)
        assertEquals(AndroidRuntimeApplyState.Applied, stable.tunnelSession?.runtimeApply?.state)
        assertEquals(CORE_DESIRED, stable.tunnelSession?.runtimeApply?.appliedCoreStateVersion)
        assertEquals(AndroidHostCommandState.Committed, stable.command().state)
        assertEquals(RESULT, stable.command().resultJSON)
        assertNull(stable.host.lifecycleOwnership.executionOwner)
        assertNull(commit.postCommitWork)
        assertEquals(AndroidPlatformPreferences("zh-CN", true, 4), stable.preferences)

        val replay = policy.completeNativeReloadSuccess(
            current = stable,
            nativeProof = proof,
            applied = applied(),
            desired = desired(),
            commandFence = commandFence,
            resultJSON = RESULT,
            nowUnixMs = NOW + 30,
        )
        assertSame(stable, (replay as AndroidPlatformStateAuthorityTransition.Replay).authority)

        val lateReserveReplay = reserveReplay(stable, reloadCommand())
        assertSame(
            stable,
            (lateReserveReplay as AndroidPlatformStateAuthorityTransition.Replay).authority,
        )

        val latePrepareReplay = policy.continuePreparedReload(
            stable,
            preparation.proof,
            expectedPreferencesGeneration = 3,
            newSmartRouting = true,
            applied = applied(),
            desired = desired(),
            reloadEffectID = RELOAD_ID,
            nowUnixMs = NOW + 41,
        )
        assertSame(
            stable,
            (latePrepareReplay as AndroidPlatformStateAuthorityTransition.Replay).authority,
        )

        val laterLanguageCommand = updateCommand("d")
        val laterLanguage = AndroidPlatformPreferencesAuthorityTransitionPolicy.updateUiPreferences(
            current = stable,
            command = laterLanguageCommand,
            expectedHostStateVersion = version(6),
            expectedPreferencesGeneration = 4,
            newLanguageTag = "fr-FR",
            smartRouting = true,
            publishEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(
                laterLanguageCommand.ref,
                1,
            ),
            nowUnixMs = NOW + 42,
        ).commit().transaction.authority
        val afterLaterCommandReplay = policy.continuePreparedReload(
            laterLanguage,
            preparation.proof,
            expectedPreferencesGeneration = 3,
            newSmartRouting = true,
            applied = applied(),
            desired = desired(),
            reloadEffectID = RELOAD_ID,
            nowUnixMs = NOW + 43,
        )
        assertSame(
            laterLanguage,
            (afterLaterCommandReplay as AndroidPlatformStateAuthorityTransition.Replay).authority,
        )
    }

    @Test
    fun `native failure commits Failed evidence then restart-safe rollback restores old owner`() {
        val dispatched = dispatchedReload()
        val nativeClaimed = claim(dispatched, RELOAD_ID, NOW + 4)
        val commandFence = nativeClaimed.authority.command()
        val failureProof = nativeFailure(nativeClaimed.claim, NOW + 5)

        val failedCommit = policy.failNativeReloadAndEnqueueRollback(
            current = nativeClaimed.authority,
            nativeProof = failureProof,
            applied = applied(),
            desired = desired(),
            commandFence = commandFence,
            rollbackEffectID = ROLLBACK_ID,
            nowUnixMs = NOW + 6,
        ).commit()
        val failed = failedCommit.transaction.authority

        assertEquals(version(5), failedCommit.transaction.expectedHostStateVersion)
        assertEquals(version(6), failed.host.version)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Failed, failed.host.artifactLifecycle.phase)
        assertEquals(desired().descriptor, failed.host.artifactLifecycle.desired?.artifact)
        assertEquals(applied().descriptor, failed.host.artifactLifecycle.rollback?.artifact)
        assertEquals(AndroidRuntimeApplyState.Failed, failed.tunnelSession?.runtimeApply?.state)
        assertTrue(requireNotNull(failed.tunnelSession).runtimeApply.recoveryRequired)
        assertEquals(AndroidHostCommandEffectState.FailedTerminal, failed.effect(RELOAD_ID).state)
        assertEquals(AndroidHostCommandEffectKind.RollbackNativeTunnel, failed.effect(ROLLBACK_ID).kind)
        assertEquals(AndroidHostCommandEffectState.Ready, failed.effect(ROLLBACK_ID).state)
        assertEquals(ROLLBACK_ID, failedCommit.postCommitWork?.effectID)
        assertEquals(AndroidHostCommandState.Running, failed.command().state)
        assertEquals(AndroidPlatformPreferences("zh-CN", true, 4), failed.preferences)

        val failureReplay = policy.failNativeReloadAndEnqueueRollback(
            current = failed,
            nativeProof = failureProof,
            applied = applied(),
            desired = desired(),
            commandFence = commandFence,
            rollbackEffectID = ROLLBACK_ID,
            nowUnixMs = NOW + 20,
        )
        assertSame(failed, (failureReplay as AndroidPlatformStateAuthorityTransition.Replay).authority)

        assertThrows(IllegalStateException::class.java) {
            policy.completeNativeReloadSuccess(
                current = failed,
                nativeProof = nativeSuccess(nativeClaimed.claim, NOW + 7, proofID(8)),
                applied = applied(),
                desired = desired(),
                commandFence = commandFence,
                resultJSON = RESULT,
                nowUnixMs = NOW + 8,
            )
        }

        val restarted = AndroidPlatformStateAuthoritySqlRowCodec.decode(
            AndroidPlatformStateAuthoritySqlRowCodec.encode(failed),
        )
        assertEquals(failed, restarted)
        val rollbackClaimed = claim(restarted, ROLLBACK_ID, NOW + 21)
        val rollbackFence = restarted.command()
        val rollbackProof = rollbackSuccess(rollbackClaimed.claim, NOW + 22)
        val terminalError = rollbackTerminalError()
        val restoredCommit = policy.completeNativeRollbackSuccess(
            current = rollbackClaimed.authority,
            rollbackProof = rollbackProof,
            applied = applied(),
            desired = desired(),
            commandFence = rollbackFence,
            error = terminalError,
            nowUnixMs = NOW + 23,
        ).commit()
        val restored = restoredCommit.transaction.authority

        assertEquals(version(7), restoredCommit.transaction.expectedHostStateVersion)
        assertEquals(version(8), restored.host.version)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, restored.host.artifactLifecycle.phase)
        assertEquals(APPLIED_CURSOR, restored.host.artifactLifecycle.applied?.sessionCursor)
        assertEquals(applied().descriptor, restored.host.artifactLifecycle.applied?.artifact)
        assertTrue(desired().descriptor in restored.host.artifactLifecycle.retainedArtifacts)
        assertEquals(APPLIED_CURSOR, restored.tunnelSession?.cursor())
        assertEquals(AndroidRuntimeApplyState.Applied, restored.tunnelSession?.runtimeApply?.state)
        assertEquals(AndroidPlatformPreferences("zh-CN", false, 5), restored.preferences)
        assertEquals(AndroidHostCommandState.RejectedTerminal, restored.command().state)
        assertEquals(terminalError, restored.command().error)
        assertNull(restored.host.lifecycleOwnership.executionOwner)
        assertNull(restoredCommit.postCommitWork)

        val rollbackReplay = policy.completeNativeRollbackSuccess(
            current = restored,
            rollbackProof = rollbackProof,
            applied = applied(),
            desired = desired(),
            commandFence = rollbackFence,
            error = terminalError,
            nowUnixMs = NOW + 30,
        )
        assertSame(restored, (rollbackReplay as AndroidPlatformStateAuthorityTransition.Replay).authority)
    }

    @Test
    fun `RuntimeLost Reload failure records empty runtime and rollback cold-starts the old owner`() {
        val dispatched = dispatchedReload()
        val originalClaim = claim(
            dispatched,
            RELOAD_ID,
            now = NOW + 4,
            leaseUntil = NOW + 10,
        )
        val unknownProof = AndroidHostCommandEffectProof(
            proofID = proofID(12),
            claim = originalClaim.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Unknown,
            observedUnixMs = NOW + 10,
            externalWitnessID = "native:reload-lease-expired",
            detail = "native Reload completion is uncertain",
        )
        val unknown = policy.expireNativeReloadToUnknown(
            current = originalClaim.authority,
            unknownProof = unknownProof,
            applied = applied(),
            desired = desired(),
            nowUnixMs = NOW + 10,
        ).commit().transaction.authority
        val runtimeLostProof = AndroidHostCommandEffectProof(
            proofID = proofID(13),
            claim = originalClaim.claim,
            outcome = AndroidHostCommandEffectProofOutcome.RuntimeLost,
            observedUnixMs = NOW + 11,
            externalWitnessID = "native:reload-process-lost",
            detail = "native Reload resources ended with the previous process",
        )
        val recoveryCandidate = AndroidHostDurableAggregatePolicy.resolveUnknownRuntimeLost(
            aggregate = unknown.host,
            effectID = RELOAD_ID,
            proof = runtimeLostProof,
            nowUnixMs = NOW + 12,
        )
        val recovering = AndroidPlatformStateAuthority(
            host = recoveryCandidate.next,
            tunnelSession = requireNotNull(unknown.tunnelSession).copy(
                runtimeApply = AndroidRuntimeApplyOutcome.pending(CORE_DESIRED),
            ),
            corruptTunnelSnapshot = unknown.corruptTunnelSnapshot,
            preferences = unknown.preferences,
            permissionRequests = unknown.permissionRequests,
            dedupeFloorUnixMs = unknown.dedupeFloorUnixMs,
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Recovering, recovering.host.artifactLifecycle.phase)
        assertNull(recovering.tunnelSession?.runtimeApply?.appliedCoreStateVersion)

        val coldReload = claim(recovering, RELOAD_ID, NOW + 13)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Applying, coldReload.authority.host.artifactLifecycle.phase)
        assertNull(coldReload.authority.tunnelSession?.runtimeApply?.appliedCoreStateVersion)
        val coldSucceeded = policy.completeNativeReloadSuccess(
            current = coldReload.authority,
            nativeProof = nativeSuccess(coldReload.claim, NOW + 14, proofID(14)),
            applied = applied(),
            desired = desired(),
            commandFence = coldReload.authority.command(),
            resultJSON = RESULT,
            nowUnixMs = NOW + 15,
        ).commit().transaction.authority
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, coldSucceeded.host.artifactLifecycle.phase)
        assertEquals(AndroidRuntimeApplyState.Applied, coldSucceeded.tunnelSession?.runtimeApply?.state)
        assertEquals(CORE_DESIRED, coldSucceeded.tunnelSession?.runtimeApply?.appliedCoreStateVersion)

        val coldFailure = AndroidHostCommandEffectProof(
            proofID = proofID(15),
            claim = coldReload.claim,
            outcome = AndroidHostCommandEffectProofOutcome.FailedTerminal,
            observedUnixMs = NOW + 14,
            nativeOwnerObservation =
                AndroidHostCommandNativeOwnerObservation.RuntimeRecoveryOwnerAbsent,
            externalWitnessID = "native:cold-reload-failed-empty",
            detail = "cold Reload failed before installing an owner",
        )
        val failed = policy.failNativeReloadAndEnqueueRollback(
            current = coldReload.authority,
            nativeProof = coldFailure,
            applied = applied(),
            desired = desired(),
            commandFence = coldReload.authority.command(),
            rollbackEffectID = ROLLBACK_ID,
            nowUnixMs = NOW + 15,
        ).commit().transaction.authority

        assertEquals(AndroidTunnelArtifactLifecyclePhase.Failed, failed.host.artifactLifecycle.phase)
        assertEquals(AndroidHostCommandEffectState.Ready, failed.effect(ROLLBACK_ID).state)
        assertNull(failed.tunnelSession?.runtimeApply?.appliedCoreStateVersion)
        assertTrue(requireNotNull(failed.tunnelSession).runtimeApply.recoveryRequired)

        val rollbackForSuccess = claim(failed, ROLLBACK_ID, NOW + 16)
        val restored = policy.completeNativeRollbackSuccess(
            current = rollbackForSuccess.authority,
            rollbackProof = rollbackSuccess(rollbackForSuccess.claim, NOW + 17, proofID(15)),
            applied = applied(),
            desired = desired(),
            commandFence = failed.command(),
            error = rollbackTerminalError(),
            nowUnixMs = NOW + 18,
        ).commit().transaction.authority
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, restored.host.artifactLifecycle.phase)
        assertEquals(CORE_APPLIED, restored.tunnelSession?.runtimeApply?.appliedCoreStateVersion)

        val rollbackForFailure = claim(failed, ROLLBACK_ID, NOW + 16)
        val rollbackFailureProof = AndroidHostCommandEffectProof(
            proofID = proofID(6),
            claim = rollbackForFailure.claim,
            outcome = AndroidHostCommandEffectProofOutcome.FailedTerminal,
            observedUnixMs = NOW + 17,
            nativeOwnerObservation =
                AndroidHostCommandNativeOwnerObservation.RuntimeRecoveryOwnerAbsent,
            externalWitnessID = "native:cold-rollback-failed-empty",
            detail = "cold Rollback failed before restoring an owner",
        )
        val rollbackFailed = policy.completeNativeRollbackFailure(
            current = rollbackForFailure.authority,
            rollbackProof = rollbackFailureProof,
            applied = applied(),
            desired = desired(),
            commandFence = failed.command(),
            nowUnixMs = NOW + 18,
        ).commit().transaction.authority
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Failed, rollbackFailed.host.artifactLifecycle.phase)
        assertNull(rollbackFailed.tunnelSession?.runtimeApply?.appliedCoreStateVersion)
        assertEquals(
            AndroidHostCommandNativeOwnerObservation.RuntimeRecoveryOwnerAbsent,
            rollbackFailed.effect(ROLLBACK_ID).lastProof?.nativeOwnerObservation,
        )
    }

    @Test
    fun `rollback failure remains fenced Failed and rejects a contradictory late success`() {
        val failed = failedReloadWithRollback()
        val rollbackClaimed = claim(failed, ROLLBACK_ID, NOW + 21)
        val commandFence = failed.command()
        val failureProof = AndroidHostCommandEffectProof(
            proofID = proofID(10),
            claim = rollbackClaimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.FailedTerminal,
            observedUnixMs = NOW + 22,
            nativeOwnerObservation =
            AndroidHostCommandNativeOwnerObservation.FailedDesiredOwnerRetained,
            externalWitnessID = "native:rollback-failure",
            detail = "restoring the previous native artifact failed",
        )

        val failureCommit = policy.completeNativeRollbackFailure(
            current = rollbackClaimed.authority,
            rollbackProof = failureProof,
            applied = applied(),
            desired = desired(),
            commandFence = commandFence,
            nowUnixMs = NOW + 23,
        ).commit()
        val fenced = failureCommit.transaction.authority

        assertEquals(version(8), fenced.host.version)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Failed, fenced.host.artifactLifecycle.phase)
        assertEquals("restoring the previous native artifact failed", fenced.host.artifactLifecycle.failureReason)
        assertEquals(AndroidHostCommandEffectState.FailedTerminal, fenced.effect(ROLLBACK_ID).state)
        assertEquals(AndroidHostCommandState.Running, fenced.command().state)
        assertEquals(AndroidHostCommandPhase.Dispatched, fenced.command().phase)
        assertEquals(AndroidRuntimeApplyState.Failed, fenced.tunnelSession?.runtimeApply?.state)
        assertTrue(requireNotNull(fenced.tunnelSession).runtimeApply.recoveryRequired)
        assertEquals(AndroidPlatformPreferences("zh-CN", true, 4), fenced.preferences)
        assertEquals(
            fenced.command().ref,
            fenced.host.lifecycleOwnership.executionOwner?.command?.ref,
        )

        val replay = policy.completeNativeRollbackFailure(
            current = fenced,
            rollbackProof = failureProof,
            applied = applied(),
            desired = desired(),
            commandFence = commandFence,
            nowUnixMs = NOW + 30,
        )
        assertSame(fenced, (replay as AndroidPlatformStateAuthorityTransition.Replay).authority)

        assertThrows(IllegalStateException::class.java) {
            policy.completeNativeRollbackSuccess(
                current = fenced,
                rollbackProof = rollbackSuccess(rollbackClaimed.claim, NOW + 24, proofID(11)),
                applied = applied(),
                desired = desired(),
                commandFence = commandFence,
                error = rollbackTerminalError(),
                nowUnixMs = NOW + 25,
            )
        }
    }

    @Test
    fun `Reserved Stop wins over failed Reload and no rollback capability can race it`() {
        val dispatched = dispatchedReload()
        val nativeClaimed = claim(dispatched, RELOAD_ID, NOW + 4)
        val stopIntent = stopIntent(DESIRED_CURSOR)
        val reservedStop = AndroidHostDurableAggregatePolicy.planStop(
            aggregate = nativeClaimed.authority.host,
            stop = stopIntent,
            stoppedCursor = null,
            cancellationEvidence = null,
            nowUnixMs = NOW + 5,
        )
        val withStopWaiter = nativeClaimed.authority.withHost(reservedStop.next)
        assertEquals(AndroidHostDurableMutationKind.ReserveStop, reservedStop.mutation)

        val failureCommit = policy.failNativeReloadAndEnqueueRollback(
            current = withStopWaiter,
            nativeProof = nativeFailure(nativeClaimed.claim, NOW + 6, proofID(12)),
            applied = applied(),
            desired = desired(),
            commandFence = withStopWaiter.reloadCommandRecord(),
            rollbackEffectID = ROLLBACK_ID,
            nowUnixMs = NOW + 7,
        ).commit()
        val failed = failureCommit.transaction.authority

        assertNull(failureCommit.postCommitWork)
        assertTrue(
            failed.host.effectHistories.values.flatten().none {
                it.kind == AndroidHostCommandEffectKind.RollbackNativeTunnel
            },
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Failed, failed.host.artifactLifecycle.phase)
        assertEquals(stopIntent.commandRef, failed.host.lifecycleOwnership.reservedStop?.command?.ref)

        val takeover = AndroidHostDurableAggregatePolicy.planStop(
            aggregate = failed.host,
            stop = stopIntent,
            stoppedCursor = AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
                stopIntent.commandRef,
                DESIRED_CURSOR,
                NOW + 8,
            ),
            cancellationEvidence = null,
            nowUnixMs = NOW + 8,
        )
        assertEquals(AndroidHostDurableMutationKind.PromoteStop, takeover.mutation)
        assertEquals(stopIntent.commandRef, takeover.next.lifecycleOwnership.executionOwner?.command?.ref)
        assertEquals(
            AndroidHostCommandState.RejectedTerminal,
            takeover.next.commands.getValue(failed.reloadCommandRecord().ref.logicalID).state,
        )

        val rollbackReady = failedReloadWithRollback()
        val directStop = stopIntent(DESIRED_CURSOR)
        val cancelReadyRollback = AndroidHostDurableAggregatePolicy.planStop(
            aggregate = rollbackReady.host,
            stop = directStop,
            stoppedCursor = AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
                directStop.commandRef,
                DESIRED_CURSOR,
                NOW + 30,
            ),
            cancellationEvidence = AndroidHostDurableStopCancellationEvidence(
                proofID = proofID(13),
                externalWitnessID = "stop:rollback-ready-cas",
                detail = "durable Stop cancelled unclaimed rollback",
                observedUnixMs = NOW + 30,
            ),
            nowUnixMs = NOW + 30,
        )
        assertEquals(AndroidHostDurableMutationKind.PromoteStop, cancelReadyRollback.mutation)
        assertEquals(
            AndroidHostCommandEffectState.Cancelled,
            cancelReadyRollback.next.effectHistories
                .getValue(rollbackReady.command().ref.logicalID)
                .single { it.effectID == ROLLBACK_ID }
                .state,
        )
    }

    @Test
    fun `platform Stop admission durably reserves behind a claimed native Reload`() {
        val dispatched = dispatchedReload()
        val nativeClaimed = claim(dispatched, RELOAD_ID, NOW + 4)
        val stopIntent = stopIntent(DESIRED_CURSOR)
        val stopCommand = AndroidHostCommandRecord(
            ref = stopIntent.commandRef,
            canonicalPayload = stopIntent.canonicalPayload,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = stopIntent.commandRef.createdUnixMs,
            updatedUnixMs = stopIntent.commandRef.createdUnixMs,
            terminalUnixMs = null,
            targetSession = DESIRED_CURSOR,
        )

        val commit = AndroidPlatformStopAuthorityTransitionPolicy.reserveActiveStop(
            current = nativeClaimed.authority,
            command = stopCommand,
            stopEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(stopCommand.ref, 1),
            stoppedCursor = AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
                stopCommand.ref,
                DESIRED_CURSOR,
                NOW + 5,
            ),
            nowUnixMs = NOW + 5,
        ).commit()
        val waiting = commit.transaction.authority

        assertNull(commit.postCommitWork)
        assertEquals(AndroidTunnelSessionPhase.Active, waiting.tunnelSession?.phase)
        assertEquals(stopCommand.ref, waiting.host.lifecycleOwnership.reservedStop?.command?.ref)
        assertEquals(nativeClaimed.claim.effectID, waiting.host.lifecycleOwnership.reservedStop?.blockingEffectID)
        assertEquals(AndroidHostCommandState.Reserved, waiting.host.commands.getValue(stopCommand.ref.logicalID).state)
    }

    @Test
    fun `Reserved Stop observes claimed Reload success then promotes the proven desired owner`() {
        val dispatched = dispatchedReload()
        val nativeClaimed = claim(dispatched, RELOAD_ID, NOW + 4)
        val stopIntent = stopIntent(DESIRED_CURSOR)
        val reserved = AndroidHostDurableAggregatePolicy.planStop(
            aggregate = nativeClaimed.authority.host,
            stop = stopIntent,
            stoppedCursor = null,
            cancellationEvidence = null,
            nowUnixMs = NOW + 5,
        )
        val waiting = nativeClaimed.authority.withHost(reserved.next)

        val successCommit = policy.completeNativeReloadSuccess(
            current = waiting,
            nativeProof = nativeSuccess(nativeClaimed.claim, NOW + 6),
            applied = applied(),
            desired = desired(),
            commandFence = waiting.reloadCommandRecord(),
            resultJSON = RESULT,
            nowUnixMs = NOW + 7,
        ).commit()
        val converged = successCommit.transaction.authority

        assertNull(successCommit.postCommitWork)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, converged.host.artifactLifecycle.phase)
        assertEquals(DESIRED_CURSOR, converged.tunnelSession?.cursor())
        assertEquals(AndroidHostCommandState.Running, converged.reloadCommandRecord().state)
        assertEquals(stopIntent.commandRef, converged.host.lifecycleOwnership.reservedStop?.command?.ref)

        val takeoverCommit = AndroidPlatformStopAuthorityTransitionPolicy.promoteReservedStop(
            current = converged,
            nowUnixMs = NOW + 8,
        ).commit()
        val stopping = takeoverCommit.transaction.authority
        val stopEffect = stopping.host.effectHistories.getValue(stopIntent.commandRef.logicalID).single()
        assertEquals(AndroidHostCommandState.RejectedTerminal, stopping.reloadCommandRecord().state)
        assertEquals(stopIntent.commandRef, stopping.host.lifecycleOwnership.executionOwner?.command?.ref)
        assertEquals(AndroidHostCommandEffectKind.StopNativeTunnel, stopEffect.kind)
        assertEquals(DESIRED_CURSOR, stopEffect.cleanupTarget)
        assertEquals(stopEffect.effectID, takeoverCommit.postCommitWork?.effectID)
    }

    @Test
    fun `process recovery promoter closes crash after Reload proof commit and releases one Stop wake`() {
        val dispatched = dispatchedReload()
        val nativeClaimed = claim(dispatched, RELOAD_ID, NOW + 4)
        val stopIntent = stopIntent(DESIRED_CURSOR)
        val reserved = AndroidHostDurableAggregatePolicy.planStop(
            aggregate = nativeClaimed.authority.host,
            stop = stopIntent,
            stoppedCursor = null,
            cancellationEvidence = null,
            nowUnixMs = NOW + 5,
        )
        val waiting = nativeClaimed.authority.withHost(reserved.next)
        val converged = policy.completeNativeReloadSuccess(
            current = waiting,
            nativeProof = nativeSuccess(nativeClaimed.claim, NOW + 6),
            applied = applied(),
            desired = desired(),
            commandFence = waiting.reloadCommandRecord(),
            resultJSON = RESULT,
            nowUnixMs = NOW + 7,
        ).commit().transaction.authority
        val store = MutableStore(converged).apply {
            conflictsRemaining = 1
        }
        val wakes = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val promoter = AndroidReservedStopPromoter(
            repository = AndroidPlatformStateRepository(store),
            outboxScheduler = AndroidPlatformOutboxScheduler { ticket, drained ->
                wakes += ticket
                drained()
            },
            clock = { NOW + 8 },
        )

        val promoted = promoter.promote() as AndroidReservedStopPromotionResult.Promoted

        val stopEffect = store.authority.host.effectHistories
            .getValue(stopIntent.commandRef.logicalID).single()
        assertEquals(stopIntent.commandRef, promoted.commandRef)
        assertEquals(stopEffect.effectID, promoted.readyEffectID)
        assertEquals(listOf(stopEffect.effectID), wakes.map { it.effectID })
        assertEquals(AndroidHostCommandState.RejectedTerminal, store.authority.reloadCommandRecord().state)
        assertEquals(stopIntent.commandRef, store.authority.host.lifecycleOwnership.executionOwner?.command?.ref)
        assertNull(store.authority.host.lifecycleOwnership.reservedStop)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopping, store.authority.host.artifactLifecycle.phase)
        assertEquals(2, store.commitCount)

        assertEquals(AndroidReservedStopPromotionResult.NoWaiter, promoter.promote())
        assertEquals(1, wakes.size)
    }

    @Test
    fun `Reserved Stop waits for claimed rollback proof then takes over the restored owner`() {
        val failed = failedReloadWithRollback()
        val rollbackClaimed = claim(failed, ROLLBACK_ID, NOW + 21)
        val stopIntent = stopIntent(DESIRED_CURSOR)
        val reserved = AndroidHostDurableAggregatePolicy.planStop(
            aggregate = rollbackClaimed.authority.host,
            stop = stopIntent,
            stoppedCursor = null,
            cancellationEvidence = null,
            nowUnixMs = NOW + 22,
        )
        val waiting = rollbackClaimed.authority.withHost(reserved.next)
        assertEquals(AndroidHostDurableMutationKind.ReserveStop, reserved.mutation)

        val convergedCommit = policy.completeNativeRollbackSuccess(
            current = waiting,
            rollbackProof = rollbackSuccess(rollbackClaimed.claim, NOW + 23, proofID(14)),
            applied = applied(),
            desired = desired(),
            commandFence = waiting.reloadCommandRecord(),
            error = rollbackTerminalError(),
            nowUnixMs = NOW + 24,
        ).commit()
        val converged = convergedCommit.transaction.authority

        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, converged.host.artifactLifecycle.phase)
        assertEquals(APPLIED_CURSOR, converged.tunnelSession?.cursor())
        assertEquals(AndroidPlatformPreferences("zh-CN", false, 5), converged.preferences)
        assertEquals(AndroidHostCommandState.Running, converged.reloadCommandRecord().state)
        assertEquals(stopIntent.commandRef, converged.host.lifecycleOwnership.reservedStop?.command?.ref)
        assertNull(convergedCommit.postCommitWork)

        val takeoverCommit = AndroidPlatformStopAuthorityTransitionPolicy.promoteReservedStop(
            current = converged,
            nowUnixMs = NOW + 25,
        ).commit()
        val stopping = takeoverCommit.transaction.authority
        assertEquals(stopIntent.commandRef, stopping.host.lifecycleOwnership.executionOwner?.command?.ref)
        assertEquals(
            AndroidHostCommandState.RejectedTerminal,
            stopping.host.commands.getValue(converged.reloadCommandRecord().ref.logicalID).state,
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopping, stopping.host.artifactLifecycle.phase)
        assertEquals(AndroidTunnelSessionPhase.Stopped, stopping.tunnelSession?.phase)
        val stopEffect = stopping.host.effectHistories.getValue(stopIntent.commandRef.logicalID).single()
        assertEquals(AndroidHostCommandEffectKind.StopNativeTunnel, stopEffect.kind)
        assertEquals(APPLIED_CURSOR, stopEffect.cleanupTarget)
        assertEquals(stopEffect.effectID, takeoverCommit.postCommitWork?.effectID)

        val stopClaimed = claim(stopping, stopEffect.effectID, NOW + 26)
        val stopCommand = stopClaimed.authority.host.commands.getValue(stopIntent.commandRef.logicalID)
        val stopped = AndroidPlatformStopAuthorityTransitionPolicy.completeNativeStopSuccess(
            current = stopClaimed.authority,
            proof = AndroidHostCommandEffectProof(
                proofID = proofID(15),
                claim = stopClaimed.claim,
                outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
                observedUnixMs = NOW + 27,
                cleanupTarget = APPLIED_CURSOR,
                externalWitnessID = "native:reserved-stop-cleanup",
            ),
            commandFence = stopCommand,
            nowUnixMs = NOW + 28,
        ).commit().transaction.authority
        assertEquals(AndroidHostCommandState.Committed, stopped.host.commands.getValue(stopIntent.commandRef.logicalID).state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, stopped.host.artifactLifecycle.phase)
        assertNull(stopped.host.lifecycleOwnership.executionOwner)
    }

    @Test
    fun `concurrent language revision is merged before reload dispatch without losing either field`() {
        val preparation = claimedPreparation()
        val languageCommand = updateCommand("c")
        val languageUpdated = AndroidPlatformPreferencesAuthorityTransitionPolicy.updateUiPreferences(
            current = preparation.authority,
            command = languageCommand,
            expectedHostStateVersion = version(3),
            expectedPreferencesGeneration = 3,
            newLanguageTag = "en-US",
            smartRouting = false,
            publishEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(
                languageCommand.ref,
                1,
            ),
            nowUnixMs = NOW + 2,
        ).commit().transaction.authority

        assertEquals(version(4), languageUpdated.host.version)
        assertEquals(AndroidPlatformPreferences("en-US", false, 4), languageUpdated.preferences)
        assertEquals(
            AndroidHostCommandOperation.ApplyTunnelPreferences,
            languageUpdated.host.lifecycleOwnership.executionOwner?.command?.ref?.operation,
        )

        val dispatched = policy.continuePreparedReload(
            current = languageUpdated,
            prepareProof = preparation.proof,
            expectedPreferencesGeneration = 3,
            newSmartRouting = true,
            applied = applied(),
            desired = desired(),
            reloadEffectID = RELOAD_ID,
            nowUnixMs = NOW + 3,
        ).commit().transaction.authority

        assertEquals(version(5), dispatched.host.version)
        assertEquals(AndroidPlatformPreferences("en-US", true, 5), dispatched.preferences)
        assertEquals(AndroidRuntimeApplyState.Pending, dispatched.tunnelSession?.runtimeApply?.state)
        assertEquals(AndroidHostCommandPhase.Dispatched, dispatched.reloadCommandRecord().phase)
    }

    @Test
    fun `expired native Reload becomes Unknown then exact success converges both owners`() {
        val dispatched = dispatchedReload()
        val claimed = claim(dispatched, RELOAD_ID, NOW + 4, leaseUntil = NOW + 10)
        val unknownProof = AndroidHostCommandEffectProof(
            proofID = proofID(4),
            claim = claimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Unknown,
            observedUnixMs = NOW + 10,
            externalWitnessID = "native:reload-timeout",
            detail = "native Reload outcome is uncertain",
        )

        val unknownTransition = policy.expireNativeReloadToUnknown(
            claimed.authority,
            unknownProof,
            applied(),
            desired(),
            NOW + 10,
        )
        val unknownCommit = unknownTransition.commit()
        val unknown = unknownCommit.transaction.authority

        assertEquals(version(6), unknown.host.version)
        assertEquals(AndroidHostCommandEffectState.Unknown, unknown.effect(RELOAD_ID).state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Unknown, unknown.host.artifactLifecycle.phase)
        assertEquals(AndroidRuntimeApplyState.Failed, unknown.tunnelSession?.runtimeApply?.state)
        assertTrue(unknown.tunnelSession?.runtimeApply?.recoveryRequired == true)
        assertEquals(CORE_APPLIED, unknown.tunnelSession?.runtimeApply?.appliedCoreStateVersion)
        assertEquals(AndroidHostCommandState.Running, unknown.command().state)
        assertNull(unknownCommit.postCommitWork)

        val unknownReplay = policy.expireNativeReloadToUnknown(
            unknown,
            unknownProof,
            applied(),
            desired(),
            NOW + 20,
        )
        assertSame(unknown, (unknownReplay as AndroidPlatformStateAuthorityTransition.Replay).authority)

        val successProof = nativeSuccess(claimed.claim, NOW + 11, proofID = proofID(5))
        val commandFence = unknown.command()
        val stable = policy.completeNativeReloadSuccess(
            unknown,
            successProof,
            applied(),
            desired(),
            commandFence,
            RESULT,
            NOW + 12,
        ).commit().transaction.authority

        assertEquals(version(7), stable.host.version)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, stable.host.artifactLifecycle.phase)
        assertEquals(desired().descriptor, stable.host.artifactLifecycle.applied?.artifact)
        assertEquals(AndroidRuntimeApplyState.Applied, stable.tunnelSession?.runtimeApply?.state)
        assertEquals(AndroidHostCommandState.Committed, stable.command().state)
    }

    @Test
    fun `reload fences reject stale Host preferences and tunnel identities`() {
        val current = activeAuthority()
        val command = reloadCommand()

        assertThrows(AndroidPlatformReloadAuthorityTransitionException::class.java) {
            policy.reserveReload(
                current,
                command.copy(ref = ref("2")),
                expectedHostStateVersion = version(9),
                expectedPreferencesGeneration = 3,
                newSmartRouting = true,
                applied = applied(),
                prepareEffectID = differentEffectID(6),
                nowUnixMs = NOW,
            )
        }
        assertThrows(AndroidPlatformReloadAuthorityTransitionException::class.java) {
            policy.reserveReload(
                current,
                command.copy(ref = ref("3")),
                expectedHostStateVersion = version(1),
                expectedPreferencesGeneration = 4,
                newSmartRouting = true,
                applied = applied(),
                prepareEffectID = differentEffectID(7),
                nowUnixMs = NOW,
            )
        }
        val wrongApplied = applied().copy(
            cursor = applied().cursor.copy(updatedUnixMs = applied().cursor.updatedUnixMs + 1),
        )
        assertThrows(IllegalStateException::class.java) {
            policy.reserveReload(
                current,
                command.copy(ref = ref("4")),
                expectedHostStateVersion = version(1),
                expectedPreferencesGeneration = 3,
                newSmartRouting = true,
                applied = wrongApplied,
                prepareEffectID = differentEffectID(8),
                nowUnixMs = NOW,
            )
        }

        val preparation = claimedPreparation(nonce = "5", prepareEffectID = differentEffectID(9))
        assertThrows(AndroidPlatformReloadAuthorityTransitionException::class.java) {
            policy.continuePreparedReload(
                preparation.authority,
                preparation.proof,
                expectedPreferencesGeneration = 4,
                newSmartRouting = true,
                applied = applied(),
                desired = desired(),
                reloadEffectID = differentEffectID(10),
                nowUnixMs = NOW + 3,
            )
        }
        val staleDesired = desired().copy(
            cursor = desired().cursor.copy(revision = desired().cursor.revision + 1),
        )
        assertThrows(IllegalStateException::class.java) {
            policy.continuePreparedReload(
                preparation.authority,
                preparation.proof,
                expectedPreferencesGeneration = 3,
                newSmartRouting = true,
                applied = applied(),
                desired = staleDesired,
                reloadEffectID = differentEffectID(11),
                nowUnixMs = NOW + 3,
            )
        }
    }

    private fun reserveReplay(
        current: AndroidPlatformStateAuthority,
        command: AndroidHostCommandRecord,
    ) = policy.reserveReload(
        current,
        command,
        expectedHostStateVersion = version(1),
        expectedPreferencesGeneration = 3,
        newSmartRouting = true,
        applied = applied(),
        prepareEffectID = PREPARE_ID,
        nowUnixMs = NOW + 40,
    )

    private fun claimedPreparation(
        nonce: String = "1",
        prepareEffectID: String = PREPARE_ID,
    ): PreparationScenario {
        val command = reloadCommand(nonce)
        val reserved = policy.reserveReload(
            activeAuthority(),
            command,
            version(1),
            3,
            true,
            applied(),
            prepareEffectID,
            NOW,
        ).commit().transaction.authority
        val claimed = claim(reserved, prepareEffectID, NOW + 1)
        val proof = AndroidHostCommandEffectProof(
            proofID = proofID(1),
            claim = claimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            observedUnixMs = NOW + 2,
            desiredArtifact = desired().descriptor,
            externalWitnessID = "core:reload-artifact",
        )
        return PreparationScenario(claimed.authority, proof)
    }

    private fun dispatchedReload(): AndroidPlatformStateAuthority {
        val scenario = claimedPreparation()
        return policy.continuePreparedReload(
            scenario.authority,
            scenario.proof,
            3,
            true,
            applied(),
            desired(),
            RELOAD_ID,
            NOW + 3,
        ).commit().transaction.authority
    }

    private fun failedReloadWithRollback(): AndroidPlatformStateAuthority {
        val dispatched = dispatchedReload()
        val claimed = claim(dispatched, RELOAD_ID, NOW + 4)
        return policy.failNativeReloadAndEnqueueRollback(
            current = claimed.authority,
            nativeProof = nativeFailure(claimed.claim, NOW + 5),
            applied = applied(),
            desired = desired(),
            commandFence = claimed.authority.command(),
            rollbackEffectID = ROLLBACK_ID,
            nowUnixMs = NOW + 6,
        ).commit().transaction.authority
    }

    private fun claim(
        authority: AndroidPlatformStateAuthority,
        effectID: String,
        now: Long,
        leaseUntil: Long = now + 1_000,
    ): ClaimedScenario {
        val candidate = AndroidHostDurableAggregatePolicy.claimEffect(
            authority.host,
            effectID,
            "reload-test-worker",
            leaseUntil,
            now,
        )
        return ClaimedScenario(
            authority.withHost(candidate.next),
            requireNotNull(candidate.claim),
        )
    }

    private fun nativeSuccess(
        claim: AndroidHostCommandEffectClaim,
        observedAt: Long,
        proofID: String = proofID(2),
    ) = AndroidHostCommandEffectProof(
        proofID = proofID,
        claim = claim,
        outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
        observedUnixMs = observedAt,
        desiredArtifact = desired().descriptor,
        externalWitnessID = "native:reload-owner",
    )

    private fun nativeFailure(
        claim: AndroidHostCommandEffectClaim,
        observedAt: Long,
        proofID: String = proofID(7),
    ) = AndroidHostCommandEffectProof(
        proofID = proofID,
        claim = claim,
        outcome = AndroidHostCommandEffectProofOutcome.FailedTerminal,
        observedUnixMs = observedAt,
        nativeOwnerObservation =
        AndroidHostCommandNativeOwnerObservation.PreviousOwnerRetained,
        externalWitnessID = "native:reload-failure",
        detail = "native Reload rejected the desired artifact",
    )

    private fun rollbackSuccess(
        claim: AndroidHostCommandEffectClaim,
        observedAt: Long,
        proofID: String = proofID(9),
    ) = AndroidHostCommandEffectProof(
        proofID = proofID,
        claim = claim,
        outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
        observedUnixMs = observedAt,
        desiredArtifact = applied().descriptor,
        externalWitnessID = "native:rollback-owner",
    )

    private fun rollbackTerminalError() = AndroidHostCommandError(
        code = AndroidHostCommandErrorCode.Internal,
        message = "native Reload failed; the previous artifact was restored",
        retryable = false,
    )

    private fun stopIntent(target: AndroidTunnelSessionCursor): AndroidHostLifecycleIntent {
        val payload = "{\"reason\":\"user\"}"
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"f".repeat(32)}",
            operation = AndroidHostCommandOperation.StopTunnel,
            payloadFingerprint = "sha256:${sha256(payload.toByteArray())}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )
        return AndroidHostLifecycleIntent(ref, payload, target)
    }

    private fun activeAuthority(): AndroidPlatformStateAuthority {
        val applied = applied()
        val session = AndroidTunnelSession(
            phase = AndroidTunnelSessionPhase.Active,
            ref = applied.cursor.ref,
            revision = applied.cursor.revision,
            config = applied.config,
            configHash = applied.descriptor.sha256,
            profileID = applied.profileID,
            smartRouting = applied.descriptor.smartRouting,
            clashPort = applied.clashPort,
            updatedAt = applied.cursor.updatedUnixMs,
            runtimeApply = AndroidRuntimeApplyOutcome.applied(CORE_APPLIED),
            configCoreStateVersion = CORE_APPLIED,
        )
        val host = AndroidHostDurableAggregate(
            version = version(1),
            commands = emptyMap(),
            effectHistories = emptyMap(),
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
            artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(
                AndroidTunnelArtifactOwner(applied.cursor, applied.descriptor),
            ),
            tunnelPhase = AndroidTunnelSessionPhase.Active,
        )
        return AndroidPlatformStateAuthority(
            host = host,
            tunnelSession = session,
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", false, 3),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 0,
        )
    }

    private fun applied(): AndroidPlatformTunnelSessionMaterialization = materialization(
        cursor = APPLIED_CURSOR,
        config = "{\"mode\":\"rule\",\"smart\":false}",
        source = CORE_APPLIED,
        smartRouting = false,
    )

    private fun desired(): AndroidPlatformTunnelSessionMaterialization = materialization(
        cursor = DESIRED_CURSOR,
        config = "{\"mode\":\"rule\",\"smart\":true}",
        source = CORE_DESIRED,
        smartRouting = true,
    )

    private fun materialization(
        cursor: AndroidTunnelSessionCursor,
        config: String,
        source: AndroidCoreStateVersion,
        smartRouting: Boolean,
    ): AndroidPlatformTunnelSessionMaterialization {
        val bytes = config.toByteArray(StandardCharsets.UTF_8)
        return AndroidPlatformTunnelSessionMaterialization(
            cursor = cursor,
            descriptor = AndroidTunnelArtifactDescriptor(
                AndroidTunnelArtifactContentIdentity(sha256(bytes), bytes.size.toLong()),
                AndroidTunnelArtifactProvenance(source, smartRouting),
            ),
            config = config,
            profileID = "profile-reload",
            clashPort = 7890,
        )
    }

    private fun reloadCommand(nonce: String = "1") = AndroidHostCommandRecord(
        ref = ref(nonce),
        canonicalPayload = PAYLOAD,
        phase = AndroidHostCommandPhase.Preparing,
        state = AndroidHostCommandState.Running,
        createdUnixMs = NOW - 1_000,
        updatedUnixMs = NOW - 1_000,
        terminalUnixMs = null,
        targetSession = APPLIED_CURSOR,
    )

    private fun updateCommand(nonce: String) = AndroidHostCommandRecord(
        ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${nonce.repeat(32)}",
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            payloadFingerprint = "sha256:${sha256(PAYLOAD.toByteArray())}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        ),
        canonicalPayload = PAYLOAD,
        phase = AndroidHostCommandPhase.Preparing,
        state = AndroidHostCommandState.Running,
        createdUnixMs = NOW - 1_000,
        updatedUnixMs = NOW - 1_000,
        terminalUnixMs = null,
        targetSession = null,
    )

    private fun ref(nonce: String) = AndroidHostCommandRef(
        logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${nonce.repeat(32)}",
        operation = AndroidHostCommandOperation.ApplyTunnelPreferences,
        payloadFingerprint = "sha256:${sha256(PAYLOAD.toByteArray())}",
        createdUnixMs = NOW - 1_000,
        expiresUnixMs = NOW + 60_000,
    )

    private fun AndroidPlatformStateAuthority.withHost(host: AndroidHostDurableAggregate) =
        AndroidPlatformStateAuthority(
            host = host,
            tunnelSession = tunnelSession,
            corruptTunnelSnapshot = corruptTunnelSnapshot,
            preferences = preferences,
            permissionRequests = permissionRequests,
            dedupeFloorUnixMs = dedupeFloorUnixMs,
        )

    private fun AndroidPlatformStateAuthorityTransition.commit() =
        this as AndroidPlatformStateAuthorityTransition.Commit

    private fun AndroidPlatformStateAuthority.command() = host.commands.values.single()

    private fun AndroidPlatformStateAuthority.reloadCommandRecord() = host.commands.values.single {
        it.ref.operation == AndroidHostCommandOperation.ApplyTunnelPreferences
    }

    private fun AndroidPlatformStateAuthority.effect(effectID: String) =
        host.effectHistories.values.flatten().single { it.effectID == effectID }

    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(ref, revision, updatedAt)

    private fun version(generation: Long) = AndroidHostStateVersion(HOST_LINEAGE, generation)

    private fun differentEffectID(value: Int) = "e1:${value.toString(16).repeat(32)}"

    private fun proofID(value: Int) = "p1:${value.toString(16).repeat(32)}"

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private data class PreparationScenario(
        val authority: AndroidPlatformStateAuthority,
        val proof: AndroidHostCommandEffectProof,
    )

    private data class ClaimedScenario(
        val authority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
    )

    private class MutableStore(initial: AndroidPlatformStateAuthority) : AndroidPlatformStateStore {
        var authority = initial
            private set
        var commitCount = 0
            private set
        var conflictsRemaining = 0

        override fun load(): AndroidPlatformStateAuthority = authority

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult = AndroidPlatformStateInstallResult.AlreadyInstalled(authority)

        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult {
            commitCount += 1
            if (conflictsRemaining > 0) {
                conflictsRemaining -= 1
                return AndroidPlatformStateCommitResult.Conflict(authority.host.version)
            }
            if (
                candidate.expectedHostStateVersion != authority.host.version ||
                candidate.expectedArtifactFence !=
                AndroidTunnelArtifactLifecycle.ownerFence(authority.host.artifactLifecycle)
            ) {
                return AndroidPlatformStateCommitResult.Conflict(authority.host.version)
            }
            authority = candidate.authority
            return AndroidPlatformStateCommitResult.Committed(authority.host.version)
        }

        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? = null

        override fun commitPermissionResult(
            expectedHostStateVersion: AndroidHostStateVersion,
            requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef,
            expectedRequestedUnixMs: Long,
            granted: Boolean,
        ): AndroidPlatformPermissionResultCommitResult =
            AndroidPlatformPermissionResultCommitResult.Conflict(authority.host.version)

        override fun close() = Unit
    }

    private companion object {
        val policy = AndroidPlatformReloadAuthorityTransitionPolicy
        const val NOW = 4_000_000L
        const val RESULT = "{\"ok\":true}"
        const val PAYLOAD = "{}"
        const val HOST_LINEAGE = "h1:88888888888888888888888888888888"
        val CORE_APPLIED = AndroidCoreStateVersion("s1:99999999999999999999999999999999", 8)
        val CORE_DESIRED = AndroidCoreStateVersion("s1:99999999999999999999999999999999", 9)
        val APPLIED_CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("a".repeat(64), 1),
            revision = 1,
            updatedUnixMs = NOW - 100,
        )
        val DESIRED_CURSOR = AndroidTunnelSessionCursor(
            APPLIED_CURSOR.ref,
            revision = 2,
            updatedUnixMs = NOW + 1,
        )
        const val PREPARE_ID = "e1:11111111111111111111111111111111"
        const val RELOAD_ID = "e1:22222222222222222222222222222222"
        const val ROLLBACK_ID = "e1:33333333333333333333333333333333"
    }
}

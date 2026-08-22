package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidHostCommandEffectPolicyTest {
    @Test
    fun fingerprintRetainsThePersistedV2DigestForAnIndependentlyReconstructedClaim() {
        val original = claim(reloadEffect()).claim
        val expected = "sha256:e2fe74324911b2a8118acb6543d8f865db696db7b9b47987cc4ed8155f76fcf4"
        repeat(3) {
            assertEquals(expected, AndroidHostCommandEffectPolicy.claimFingerprint(original.copy(
                commandRef = original.commandRef.copy(),
                targetSession = original.targetSession?.copy(),
                desiredSession = original.desiredSession?.copy(),
                desiredArtifact = original.desiredArtifact?.copy(),
                appliedArtifact = original.appliedArtifact?.copy(),
            )))
        }
    }

    @Test
    fun fingerprintMemoSeparatesCollidingKeysAndEvictsOnlyTheLeastRecentlyUsedClaim() {
        val memo = AndroidHostClaimFingerprintMemo(2)
        val a = claim(reloadEffect()).claim.copy(leaseOwner = "worker-Aa")
        val b = a.copy(leaseOwner = "worker-BB")
        val c = a.copy(attempt = 2)
        assertEquals(a.hashCode(), b.hashCode())
        var calculations = 0
        fun fingerprint(value: AndroidHostCommandEffectClaim) = memo.getOrCompute(value) {
            calculations++
            AndroidHostCommandEffectPolicy.claimFingerprint(it)
        }
        val first = fingerprint(a)
        val second = fingerprint(b)
        assertTrue(first != second)
        assertEquals(first, fingerprint(a.copy()))
        assertEquals(2, calculations)
        fingerprint(c)
        assertEquals(first, fingerprint(a))
        assertEquals(3, calculations)
        assertEquals(second, fingerprint(b))
        assertEquals(4, calculations)
    }

    @Test
    fun fingerprintMemoCannotKeepAClaimAfterAnyCapabilityDimensionChanges() {
        val original = claim(reloadEffect()).claim.copy(cleanupTarget = TARGET)
        val changes = listOf(
            original.copy(effectID = "e1:${"9".repeat(32)}"),
            original.copy(ordinal = original.ordinal + 1),
            original.copy(commandRef = original.commandRef.copy(logicalID = "other")),
            original.copy(commandRef = original.commandRef.copy(operation = AndroidHostCommandOperation.StopTunnel)),
            original.copy(commandRef = original.commandRef.copy(payloadFingerprint = "sha256:${"b".repeat(64)}")),
            original.copy(commandRef = original.commandRef.copy(createdUnixMs = NOW)),
            original.copy(commandRef = original.commandRef.copy(expiresUnixMs = NOW + 61_000)),
            original.copy(kind = AndroidHostCommandEffectKind.StopNativeTunnel),
            original.copy(attempt = original.attempt + 1),
            original.copy(leaseOwner = "worker-b"),
            original.copy(leaseUntilUnixMs = original.leaseUntilUnixMs + 1),
            original.copy(targetSession = TARGET.copy(revision = TARGET.revision + 1)),
            original.copy(desiredSession = DESIRED.copy(updatedUnixMs = NOW)),
            original.copy(desiredArtifact = ARTIFACT.copy(content = ARTIFACT.content.copy(sizeBytes = 1025))),
            original.copy(desiredArtifact = ARTIFACT.copy(provenance = ARTIFACT.provenance.copy(smartRouting = false))),
            original.copy(appliedArtifact = APPLIED_ARTIFACT.copy(provenance = APPLIED_ARTIFACT.provenance.copy(
                sourceStateVersion = APPLIED_ARTIFACT.sourceStateVersion.copy(generation = 8),
            ))),
            original.copy(cleanupTarget = STOPPED),
            original.copy(cleanupTarget = null),
        )
        val memo = AndroidHostClaimFingerprintMemo(32)
        var calculations = 0
        fun fingerprint(value: AndroidHostCommandEffectClaim) = memo.getOrCompute(value) {
            calculations++
            AndroidHostCommandEffectPolicy.claimFingerprint(it)
        }
        val expected = fingerprint(original)
        changes.forEach { changed ->
            assertTrue(fingerprint(changed) != expected)
            assertEquals(expected, fingerprint(original.copy()))
        }
        assertEquals(changes.size + 1, calculations)
    }

    @Test
    fun failedFingerprintCalculationIsNotRemembered() {
        val memo = AndroidHostClaimFingerprintMemo(2)
        val original = claim(reloadEffect()).claim
        assertThrows(IllegalStateException::class.java) {
            memo.getOrCompute(original) { error("calculation failed") }
        }
        assertEquals(AndroidHostCommandEffectPolicy.claimFingerprint(original), memo.getOrCompute(original) {
            AndroidHostCommandEffectPolicy.claimFingerprint(it)
        })
    }

    @Test
    fun concurrentMissesDoNotHoldTheMemoMonitorAndReturnTheSameExactDigest() {
        val memo = AndroidHostClaimFingerprintMemo(2)
        val original = claim(reloadEffect()).claim
        val entered = java.util.concurrent.CountDownLatch(2)
        val release = java.util.concurrent.CountDownLatch(1)
        val pool = java.util.concurrent.Executors.newFixedThreadPool(2)
        try {
            val tasks = (1..2).map {
                pool.submit<String> {
                    memo.getOrCompute(original.copy()) { value ->
                        entered.countDown()
                        check(release.await(5, java.util.concurrent.TimeUnit.SECONDS))
                        AndroidHostCommandEffectPolicy.claimFingerprint(value)
                    }
                }
            }
            assertTrue(entered.await(5, java.util.concurrent.TimeUnit.SECONDS))
            release.countDown()
            val expected = AndroidHostCommandEffectPolicy.claimFingerprint(original)
            tasks.forEach { assertEquals(expected, it.get(5, java.util.concurrent.TimeUnit.SECONDS)) }
            assertEquals(expected, memo.getOrCompute(original) { error("equal claim must remain cached") })
        } finally {
            release.countDown()
            pool.shutdownNow()
            assertTrue(pool.awaitTermination(5, java.util.concurrent.TimeUnit.SECONDS))
        }
    }

    @Test
    fun commandRetainsMultiStageHistoryWithStableOrdinalAndOneNonTerminalEffect() {
        val command = ref(AndroidHostCommandOperation.StartTunnel)
        val cleanupPlan = AndroidHostCommandEffectPolicy.planNext(
            history = emptyList(),
            effectID = "e1:${"4".repeat(32)}",
            commandRef = command,
            kind = AndroidHostCommandEffectKind.CleanupSupersededTunnel,
            targetSession = TARGET,
            appliedArtifact = APPLIED_ARTIFACT,
            cleanupTarget = TARGET,
            nowUnixMs = NOW,
        )
        assertEquals(1L, cleanupPlan.ordinal)
        val cleanupClaim = claim(cleanupPlan.nextEffect)
        val cleaned = AndroidHostCommandEffectPolicy.settle(
            cleanupClaim.effect,
            proof(
                cleanupClaim.claim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
                cleanup = TARGET,
                witness = "native-cleanup:old-owner",
            ),
            NOW + 3,
        ).effect

        val preparePlan = AndroidHostCommandEffectPolicy.planNext(
            history = listOf(cleaned),
            effectID = "e1:${"5".repeat(32)}",
            commandRef = command,
            kind = AndroidHostCommandEffectKind.PrepareStartArtifact,
            nowUnixMs = NOW + 4,
        )
        assertEquals(2L, preparePlan.ordinal)
        assertEquals(2L, preparePlan.nextEffect.ordinal)
        assertEquals(AndroidHostCommandEffectState.Ready, preparePlan.nextEffect.state)

        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.planNext(
                history = listOf(cleaned, preparePlan.nextEffect),
                effectID = "e1:${"6".repeat(32)}",
                commandRef = command,
                kind = AndroidHostCommandEffectKind.RequestVpnPermission,
                desiredSession = DESIRED,
                desiredArtifact = ARTIFACT,
                nowUnixMs = NOW + 5,
            )
        }
    }

    @Test
    fun expiredClaimMustBecomeUnknownAndReceiveNegativeProofBeforeANewAttempt() {
        val initiallyReady = startEffect()
        val first = claim(initiallyReady, "worker-a", NOW + 100)

        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.claim(first.effect, "worker-b", NOW + 200, NOW + 50)
        }
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.settle(
                first.effect,
                nativeSuccess(first.claim),
                NOW + 100,
            )
        }

        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.claim(
                first.effect,
                leaseOwner = "worker-b",
                leaseUntilUnixMs = NOW + 300,
                nowUnixMs = NOW + 100,
            )
        }

        val unknown = AndroidHostCommandEffectPolicy.expireClaimToUnknown(
            first.effect,
            proof(
                first.claim,
                AndroidHostCommandEffectProofOutcome.Unknown,
                witness = "scheduler:lease-expired",
                detail = "worker lease elapsed before durable settlement",
                observedAt = NOW + 100,
            ),
            NOW + 100,
        )
        val ready = AndroidHostCommandEffectPolicy.resolveUnknown(
            reconstructed(unknown),
            proof(
                first.claim,
                AndroidHostCommandEffectProofOutcome.NotApplied,
                witness = "native:inspection:not-applied",
                observedAt = NOW + 101,
                proofID = RESOLUTION_PROOF_ID,
            ),
            NOW + 102,
        ).effect
        val reclaimed = AndroidHostCommandEffectPolicy.claim(
            ready,
            leaseOwner = "worker-b",
            leaseUntilUnixMs = NOW + 300,
            nowUnixMs = NOW + 103,
        )
        assertEquals(2L, reclaimed.effect.attempt)
        assertEquals("worker-b", reclaimed.effect.leaseOwner)
    }

    @Test
    fun activeClaimNotAppliedProofReturnsReadyWithoutWaitingForLeaseExpiry() {
        val claimed = claim(startEffect(), "native-worker", NOW + 1_000)
        val notApplied = proof(
            claim = claimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.NotApplied,
            witness = "native:dispatch:not-accepted",
            observedAt = NOW + 2,
        )

        val released = AndroidHostCommandEffectPolicy.releaseClaimNotApplied(
            claimed.effect,
            notApplied,
            NOW + 3,
        )

        assertEquals(AndroidHostCommandEffectState.Ready, released.effect.state)
        assertEquals(1L, released.effect.attempt)
        assertNull(released.effect.leaseOwner)
        assertNull(released.effect.leaseUntilUnixMs)
        assertNull(released.effect.detail)
        assertNull(released.effect.lastProof?.detail)
        assertEquals(AndroidHostCommandEffectProofOutcome.NotApplied, released.effect.lastProof?.outcome)
        assertTrue(AndroidHostCommandEffectPolicy.isExactNotAppliedRelease(released.effect, claimed.claim))
        assertEquals(
            released.effect,
            AndroidHostCommandEffectPolicy.releaseClaimNotApplied(
                reconstructed(released.effect),
                notApplied,
                NOW + 4,
            ).effect,
        )

        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.releaseClaimNotApplied(
                claimed.effect,
                notApplied.copy(detail = "transient adapter detail must not be durable"),
                NOW + 3,
            )
        }
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.releaseClaimNotApplied(
                claimed.effect,
                notApplied.copy(claim = claimed.claim.copy(leaseOwner = "another-worker")),
                NOW + 3,
            )
        }
    }

    @Test
    fun preparedArtifactIsAcceptedOnlyFromExactClaimBoundCoreProof() {
        val ready = AndroidHostCommandEffectPolicy.ready(
            effectID = EFFECT_ID,
            commandRef = ref(AndroidHostCommandOperation.StartTunnel),
            kind = AndroidHostCommandEffectKind.PrepareStartArtifact,
            nowUnixMs = NOW,
        )
        val claimed = claim(ready)
        val proof = proof(
            claim = claimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            desiredArtifact = ARTIFACT,
            witness = "core:artifact:7",
        )

        val settlement = AndroidHostCommandEffectPolicy.settle(claimed.effect, proof, NOW + 3)
        val succeeded = settlement.effect

        assertEquals(AndroidHostCommandEffectState.Succeeded, succeeded.state)
        assertEquals(ARTIFACT, succeeded.desiredArtifact)
        assertEquals(ARTIFACT, settlement.artifacts.materializedDesired)
        assertEquals(ARTIFACT, settlement.artifacts.retainDesired)
        assertEquals(PROOF_ID, succeeded.lastProof?.proofID)
        assertEquals(AndroidHostCommandEffectProofOutcome.Succeeded, succeeded.lastProof?.outcome)
        assertEquals("core:artifact:7", succeeded.lastProof?.externalWitnessID)
        val replay = AndroidHostCommandEffectPolicy.settle(reconstructed(succeeded), proof, NOW + 4)
        assertEquals(succeeded, replay.effect)
        assertEquals(AndroidHostCommandArtifactSettlementPlan(), replay.artifacts)

        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.settle(
                succeeded,
                proof.copy(externalWitnessID = "core:artifact:forged"),
                NOW + 4,
            )
        }

        val forged = proof.copy(
            claim = proof.claim.copy(effectID = "e1:${"f".repeat(32)}"),
        )
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.settle(claimed.effect, forged, NOW + 3)
        }
    }

    @Test
    fun unknownNegativeResolutionReturnsReadyWithoutReexecutingOldClaim() {
        val claimed = claim(reloadEffect())
        val unknown = AndroidHostCommandEffectPolicy.markUnknown(
            claimed.effect,
            proof(
                claim = claimed.claim,
                outcome = AndroidHostCommandEffectProofOutcome.Unknown,
                witness = "native:inspection:uncertain",
                detail = "native apply result is uncertain",
            ),
            NOW + 3,
        )

        assertEquals(AndroidHostCommandEffectState.Unknown, unknown.state)
        assertEquals(claimed.claim.leaseOwner, unknown.leaseOwner)
        assertEquals(claimed.claim.leaseUntilUnixMs, unknown.leaseUntilUnixMs)
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.claim(unknown, "worker-b", NOW + 500, NOW + 4)
        }

        val reloadedUnknown = reconstructed(unknown)
        val ready = AndroidHostCommandEffectPolicy.resolveUnknown(
            reloadedUnknown,
            proof(
                claim = claimed.claim,
                outcome = AndroidHostCommandEffectProofOutcome.NotApplied,
                witness = "native:inspection:not-applied",
                observedAt = NOW + 4,
                proofID = RESOLUTION_PROOF_ID,
            ),
            NOW + 5,
        ).effect
        assertEquals(AndroidHostCommandEffectState.Ready, ready.state)
        assertEquals(1L, ready.attempt)
        assertNull(ready.leaseOwner)
        assertNull(ready.leaseUntilUnixMs)
        assertEquals(AndroidHostCommandEffectProofOutcome.NotApplied, ready.lastProof?.outcome)
        assertEquals("native:inspection:not-applied", ready.lastProof?.externalWitnessID)

        val second = AndroidHostCommandEffectPolicy.claim(ready, "worker-b", NOW + 500, NOW + 6)
        assertEquals(2L, second.effect.attempt)
    }

    @Test
    fun runtimeLostResolutionIsNativeOnlyReplaySafeAndCannotUseOrdinarySettle() {
        val first = claim(startEffect())
        val unknown = AndroidHostCommandEffectPolicy.markUnknown(
            first.effect,
            proof(
                first.claim,
                AndroidHostCommandEffectProofOutcome.Unknown,
                witness = "native-runtime:uncertain",
                detail = "native Start completion is uncertain",
                observedAt = NOW + 2,
            ),
            NOW + 3,
        )
        val runtimeLost = proof(
            first.claim,
            AndroidHostCommandEffectProofOutcome.RuntimeLost,
            witness = "native-runtime:process-epoch-lost",
            detail = "native runtime resources ended with the old process",
            observedAt = NOW + 4,
            proofID = RESOLUTION_PROOF_ID,
        )

        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.settle(unknown, runtimeLost, NOW + 5)
        }

        val ready = AndroidHostCommandEffectPolicy.resolveUnknown(
            reconstructed(unknown),
            runtimeLost,
            NOW + 5,
        ).effect
        assertEquals(AndroidHostCommandEffectState.Ready, ready.state)
        assertEquals(AndroidHostCommandEffectProofOutcome.RuntimeLost, ready.lastProof?.outcome)
        assertEquals(runtimeLost.detail, ready.lastProof?.detail)
        assertEquals(
            ready,
            AndroidHostCommandEffectPolicy.resolveUnknown(
                reconstructed(ready),
                runtimeLost,
                NOW + 6,
            ).effect,
        )

        val reclaimed = AndroidHostCommandEffectPolicy.claim(
            ready,
            "worker-after-process-loss",
            NOW + 1_000,
            NOW + 7,
        )
        assertEquals(2L, reclaimed.effect.attempt)
        assertEquals(AndroidHostCommandEffectProofOutcome.RuntimeLost, reclaimed.effect.lastProof?.outcome)
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.resolveUnknown(
                reclaimed.effect,
                runtimeLost,
                NOW + 8,
            )
        }

        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.validateRecord(
                ready.copy(lastProof = requireNotNull(ready.lastProof).copy(detail = null)),
            )
        }

        val notificationClaim = claim(
            AndroidHostCommandEffectPolicy.ready(
                effectID = "e1:${"9".repeat(32)}",
                commandRef = ref(AndroidHostCommandOperation.UpdateUiPreferences),
                kind = AndroidHostCommandEffectKind.PublishNotification,
                nowUnixMs = NOW,
            ),
        )
        val notificationUnknown = AndroidHostCommandEffectPolicy.markUnknown(
            notificationClaim.effect,
            proof(
                notificationClaim.claim,
                AndroidHostCommandEffectProofOutcome.Unknown,
                witness = "notification:uncertain",
                detail = "notification publication is uncertain",
            ),
            NOW + 3,
        )
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.resolveUnknown(
                notificationUnknown,
                proof(
                    notificationClaim.claim,
                    AndroidHostCommandEffectProofOutcome.RuntimeLost,
                    witness = "notification:process-ended",
                    detail = "notification process ended",
                    observedAt = NOW + 4,
                    proofID = RESOLUTION_PROOF_ID,
                ),
                NOW + 5,
            )
        }
    }

    @Test
    fun coldReloadFailureUsesOwnerAbsentEvidenceInsteadOfPreviousOwnerRetained() {
        val first = claim(reloadEffect())
        val unknown = AndroidHostCommandEffectPolicy.markUnknown(
            first.effect,
            proof(
                first.claim,
                AndroidHostCommandEffectProofOutcome.Unknown,
                witness = "native-runtime:uncertain-reload",
                detail = "native Reload completion is uncertain",
            ),
            NOW + 3,
        )
        val ready = AndroidHostCommandEffectPolicy.resolveUnknown(
            unknown,
            proof(
                first.claim,
                AndroidHostCommandEffectProofOutcome.RuntimeLost,
                witness = "native-runtime:reload-process-lost",
                detail = "Reload runtime resources are absent",
                observedAt = NOW + 4,
                proofID = RESOLUTION_PROOF_ID,
            ),
            NOW + 5,
        ).effect
        val recovery = AndroidHostCommandEffectPolicy.claim(
            ready,
            "cold-reload",
            NOW + 1_000,
            NOW + 6,
        )
        val failure = proof(
            recovery.claim,
            AndroidHostCommandEffectProofOutcome.FailedTerminal,
            witness = "native-runtime:cold-reload-failed",
            detail = "cold Reload failed before installing an owner",
            observedAt = NOW + 7,
            proofID = "p1:${"4".repeat(32)}",
        ).copy(
            nativeOwnerObservation =
                AndroidHostCommandNativeOwnerObservation.RuntimeRecoveryOwnerAbsent,
        )

        val settled = AndroidHostCommandEffectPolicy.settle(
            recovery.effect,
            failure,
            NOW + 8,
        ).effect
        assertEquals(AndroidHostCommandEffectState.FailedTerminal, settled.state)
        assertEquals(
            AndroidHostCommandNativeOwnerObservation.RuntimeRecoveryOwnerAbsent,
            settled.lastProof?.nativeOwnerObservation,
        )
        AndroidHostCommandEffectPolicy.validateRecord(reconstructed(settled))

        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.settle(
                recovery.effect,
                failure.copy(
                    nativeOwnerObservation =
                        AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied,
                ),
                NOW + 8,
            )
        }
    }

    @Test
    fun nativeRuntimeFencePersistsOnlyItsFingerprintAndRejectsRebinding() {
        val epoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"a".repeat(64)}")
        val claimed = claim(
            startEffect(),
            owner = epoch.leaseOwner(),
            leaseUntil = NOW + 1_000,
        )
        val key = AndroidPlatformNativeRuntimeReceiptKey.forClaim(
            claimed.claim,
            epoch,
            serviceGeneration = 3,
        )
        val fence = AndroidPlatformNativeRuntimeCommitFence(
            receiptKey = key,
            receiptPhase = AndroidPlatformNativeRuntimeReceiptPhase.Succeeded,
            receiptRecordedUnixMs = NOW + 2,
            processEpoch = epoch,
            serviceGeneration = 3,
            runtimeLifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
            resourceRevision = 2,
            runtimeUpdatedUnixMs = NOW + 2,
            externalWitnessID = "native-owner:43",
        )
        val fencedProof = nativeSuccess(
            claimed.claim,
            observedAt = NOW + 3,
        ).copy(nativeRuntimeFence = fence)

        val settled = AndroidHostCommandEffectPolicy.settle(
            claimed.effect,
            fencedProof,
            NOW + 4,
        ).effect
        assertEquals(fence.fingerprint(), settled.lastProof?.nativeRuntimeFenceFingerprint)

        val mismatches = listOf(
            fence.copy(externalWitnessID = "native-owner:rebound"),
            fence.copy(receiptKey = key.copy(attempt = key.attempt + 1)),
            fence.copy(receiptPhase = AndroidPlatformNativeRuntimeReceiptPhase.Failed),
        )
        mismatches.forEach { mismatch ->
            assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
                AndroidHostCommandEffectPolicy.settle(
                    claimed.effect,
                    fencedProof.copy(nativeRuntimeFence = mismatch),
                    NOW + 4,
                )
            }
        }
    }

    @Test
    fun supersededOldProcessApplyClaimRequiresExactCurrentEpochFenceBeforeLeaseExpiry() {
        val claimed = claim(
            reloadEffect(),
            owner = OLD_PROCESS_EPOCH.leaseOwner(),
            leaseUntil = NOW + 1_000,
        )
        val fence = crossProcessFence(claimed.claim, "native-rollover:reload")
        val runtimeLost = proof(
            claim = claimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.RuntimeLost,
            witness = fence.externalWitnessID,
            detail = "old native Reload resources ended with their process",
            observedAt = NOW + 4,
        ).copy(nativeRuntimeFence = fence)

        val settlement = AndroidHostCommandEffectPolicy.resolveSupersededProcessClaim(
            effect = claimed.effect,
            proof = runtimeLost,
            currentProcessEpoch = CURRENT_PROCESS_EPOCH,
            nowUnixMs = NOW + 5,
        )

        assertEquals(AndroidHostCommandEffectState.Ready, settlement.effect.state)
        assertEquals(1L, settlement.effect.attempt)
        assertNull(settlement.effect.leaseOwner)
        assertNull(settlement.effect.leaseUntilUnixMs)
        assertEquals(
            AndroidHostCommandEffectProofOutcome.RuntimeLost,
            settlement.effect.lastProof?.outcome,
        )
        assertEquals(fence.fingerprint(), settlement.effect.lastProof?.nativeRuntimeFenceFingerprint)
        assertEquals(ARTIFACT, settlement.artifacts.finalDesired)
        assertEquals(APPLIED_ARTIFACT, settlement.artifacts.finalApplied)
        assertEquals(ARTIFACT, settlement.artifacts.retainDesired)
        assertEquals(APPLIED_ARTIFACT, settlement.artifacts.retainApplied)
        assertNull(settlement.artifacts.releaseDesiredCandidate)
        assertNull(settlement.artifacts.releaseAppliedCandidate)

        listOf(
            runtimeLost.copy(nativeRuntimeFence = null),
            runtimeLost.copy(nativeRuntimeFence = fence.copy(processEpoch = OLD_PROCESS_EPOCH)),
            runtimeLost.copy(
                nativeRuntimeFence = fence.copy(
                    receiptKey = fence.receiptKey.copy(attempt = fence.receiptKey.attempt + 1),
                ),
            ),
        ).forEach { invalidProof ->
            assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
                AndroidHostCommandEffectPolicy.resolveSupersededProcessClaim(
                    claimed.effect,
                    invalidProof,
                    CURRENT_PROCESS_EPOCH,
                    NOW + 5,
                )
            }
        }
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.resolveSupersededProcessClaim(
                claimed.effect,
                runtimeLost,
                OLD_PROCESS_EPOCH,
                NOW + 5,
            )
        }
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.resolveSupersededProcessClaim(
                claimed.effect,
                runtimeLost,
                CURRENT_PROCESS_EPOCH,
                NOW + 1_000,
            )
        }
    }

    @Test
    fun supersededOldProcessCleanupClaimAcceptsOnlyExactAbsenceBackedSuccess() {
        val claimed = claim(
            stopEffect(),
            owner = OLD_PROCESS_EPOCH.leaseOwner(),
            leaseUntil = NOW + 1_000,
        )
        val fence = crossProcessFence(claimed.claim, "native-rollover:stop")
        val succeeded = proof(
            claim = claimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            cleanup = TARGET,
            witness = fence.externalWitnessID,
            observedAt = NOW + 4,
        ).copy(nativeRuntimeFence = fence)

        val settled = AndroidHostCommandEffectPolicy.resolveSupersededProcessClaim(
            claimed.effect,
            succeeded,
            CURRENT_PROCESS_EPOCH,
            NOW + 5,
        )
        assertEquals(AndroidHostCommandEffectState.Succeeded, settled.effect.state)
        assertEquals(fence.fingerprint(), settled.effect.lastProof?.nativeRuntimeFenceFingerprint)

        val runtimeLost = proof(
            claim = claimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.RuntimeLost,
            witness = fence.externalWitnessID,
            detail = "old Stop process ended",
            observedAt = NOW + 4,
        ).copy(nativeRuntimeFence = fence)
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.resolveSupersededProcessClaim(
                claimed.effect,
                runtimeLost,
                CURRENT_PROCESS_EPOCH,
                NOW + 5,
            )
        }
    }

    @Test
    fun supersededProcessStillUnknownObservationRetainsOnlyAnOldActiveNativeClaim() {
        val claimed = claim(
            startEffect(),
            owner = OLD_PROCESS_EPOCH.leaseOwner(),
            leaseUntil = NOW + 1_000,
        )
        val unknown = proof(
            claim = claimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Unknown,
            witness = "native-rollover:still-uncertain",
            detail = "native receipt is not terminal",
            observedAt = NOW + 4,
        )

        AndroidHostCommandEffectPolicy.validateSupersededProcessStillUnknownObservation(
            claimed.effect,
            unknown,
            CURRENT_PROCESS_EPOCH,
            NOW + 5,
        )
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.validateSupersededProcessStillUnknownObservation(
                claimed.effect,
                unknown,
                OLD_PROCESS_EPOCH,
                NOW + 5,
            )
        }

        val permission = claim(
            permissionEffect(),
            owner = OLD_PROCESS_EPOCH.leaseOwner(),
            leaseUntil = NOW + 1_000,
        )
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.validateSupersededProcessStillUnknownObservation(
                permission.effect,
                unknown.copy(claim = permission.claim),
                CURRENT_PROCESS_EPOCH,
                NOW + 5,
            )
        }
    }

    @Test
    fun unknownPositiveResolutionRequiresExactArtifactAndNativeOwnerProof() {
        val claimed = claim(reloadEffect())
        val unknown = AndroidHostCommandEffectPolicy.markUnknown(
            claimed.effect,
            proof(
                claim = claimed.claim,
                outcome = AndroidHostCommandEffectProofOutcome.Unknown,
                witness = "native:inspection:uncertain",
                detail = "reload callback was lost",
            ),
            NOW + 3,
        )
        val mismatched = proof(
            claim = claimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
            desiredArtifact = ARTIFACT.copy(
                content = ARTIFACT.content.copy(sha256 = "d".repeat(64)),
            ),
            witness = "native-owner:44",
            observedAt = NOW + 4,
            proofID = RESOLUTION_PROOF_ID,
        )
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.resolveUnknown(unknown, mismatched, NOW + 5)
        }

        val succeeded = AndroidHostCommandEffectPolicy.resolveUnknown(
            unknown,
            nativeSuccess(
                claimed.claim,
                observedAt = NOW + 4,
                proofID = RESOLUTION_PROOF_ID,
            ),
            NOW + 5,
        ).effect
        assertEquals(AndroidHostCommandEffectState.Succeeded, succeeded.state)
        assertEquals(NOW + 5, succeeded.terminalUnixMs)
    }

    @Test
    fun terminalFailureAndCancellationRequireWitnessedNonSuccessProofs() {
        val permission = claim(permissionEffect())
        val failure = proof(
            claim = permission.claim,
            outcome = AndroidHostCommandEffectProofOutcome.FailedTerminal,
            witness = "android:permission:callback",
            detail = "VPN permission was denied",
        )
        val failed = AndroidHostCommandEffectPolicy.settle(permission.effect, failure, NOW + 3).effect
        assertEquals(AndroidHostCommandEffectState.FailedTerminal, failed.state)
        assertEquals("VPN permission was denied", failed.detail)
        assertNull(failed.lastProof?.permissionGranted)

        val unknownClaim = claim(reloadEffect(effectID = "e1:${"2".repeat(32)}"))
        val unknown = AndroidHostCommandEffectPolicy.markUnknown(
            unknownClaim.effect,
            proof(
                unknownClaim.claim,
                AndroidHostCommandEffectProofOutcome.Unknown,
                witness = "native:inspection:uncertain",
                detail = "owner disappeared",
            ),
            NOW + 3,
        )
        val cancelled = AndroidHostCommandEffectPolicy.resolveUnknown(
            unknown,
            proof(
                unknownClaim.claim,
                AndroidHostCommandEffectProofOutcome.Cancelled,
                witness = "lifecycle:takeover:stop",
                detail = "superseded by StopTunnel",
                observedAt = NOW + 4,
                proofID = RESOLUTION_PROOF_ID,
            ),
            NOW + 5,
        ).effect
        assertEquals(AndroidHostCommandEffectState.Cancelled, cancelled.state)
        assertTrue(cancelled.state.terminal)
        assertEquals("lifecycle:takeover:stop", cancelled.lastProof?.externalWitnessID)
    }

    @Test
    fun permissionAndCleanupSuccessProofsHaveKindSpecificMandatoryEvidence() {
        val permission = claim(permissionEffect())
        val missingDecision = proof(
            permission.claim,
            AndroidHostCommandEffectProofOutcome.Succeeded,
            witness = "android:permission:callback",
        )
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.settle(permission.effect, missingDecision, NOW + 3)
        }
        val granted = AndroidHostCommandEffectPolicy.settle(
            permission.effect,
            missingDecision.copy(permissionGranted = true),
            NOW + 3,
        ).effect
        assertEquals(AndroidHostCommandEffectState.Succeeded, granted.state)
        assertEquals(true, granted.lastProof?.permissionGranted)

        val stop = claim(stopEffect())
        val wrongCleanup = proof(
            stop.claim,
            AndroidHostCommandEffectProofOutcome.Succeeded,
            cleanup = DESIRED,
            witness = "native-cleanup:ticket-1",
        )
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.settle(stop.effect, wrongCleanup, NOW + 3)
        }
        val stopped = AndroidHostCommandEffectPolicy.settle(
            stop.effect,
            wrongCleanup.copy(cleanupTarget = TARGET),
            NOW + 3,
        ).effect
        assertEquals(AndroidHostCommandEffectState.Succeeded, stopped.state)
    }

    @Test
    fun forgedClaimDimensionsAllFailClosed() {
        val claimed = claim(reloadEffect())
        val valid = nativeSuccess(claimed.claim)
        val forged = listOf(
            valid.copy(claim = valid.claim.copy(attempt = 2)),
            valid.copy(claim = valid.claim.copy(leaseOwner = "worker-forged")),
            valid.copy(claim = valid.claim.copy(targetSession = DESIRED)),
            valid.copy(claim = valid.claim.copy(desiredSession = TARGET)),
            valid.copy(claim = valid.claim.copy(commandRef = ref(AndroidHostCommandOperation.StartTunnel))),
            valid.copy(claim = valid.claim.copy(kind = AndroidHostCommandEffectKind.StartNativeTunnel)),
            valid.copy(proofID = "bad-proof"),
        )

        forged.forEach { proof ->
            assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
                AndroidHostCommandEffectPolicy.settle(claimed.effect, proof, NOW + 3)
            }
        }
    }

    @Test
    fun canonicalClaimFingerprintIsLockedToStableWireValues() {
        val claimed = claim(startEffect())
        val settlement = AndroidHostCommandEffectPolicy.settle(
            claimed.effect,
            nativeSuccess(claimed.claim),
            NOW + 3,
        )

        assertEquals(
            "sha256:e86591803897d45c7c229da472d31f54da9c3eaec16d7bb06679037e53f8a237",
            settlement.effect.lastProof?.claimFingerprint,
        )
        assertEquals(
            AndroidHostCommandArtifactSessionDirective.PromoteDesired,
            settlement.artifacts.sessionDirective,
        )
        assertEquals(ARTIFACT, settlement.artifacts.finalDesired)
        assertEquals(ARTIFACT, settlement.artifacts.finalApplied)
        assertEquals(ARTIFACT, settlement.artifacts.retainDesired)
    }

    @Test
    fun stopTakeoverCancelsOnlyFencedEffectsAndRejectsEveryLateWorkerProof() {
        val permission = permissionEffect()
        val cancelled = AndroidHostCommandEffectPolicy.cancelForStopTakeover(
            effect = permission,
            stopCommandRef = ref(AndroidHostCommandOperation.StopTunnel),
            proofID = PROOF_ID,
            externalWitnessID = "lifecycle:stop:fence-1",
            detail = "permission result fenced by stopped session generation",
            observedUnixMs = NOW + 10,
            nowUnixMs = NOW + 10,
        ).effect
        assertEquals(AndroidHostCommandEffectState.Cancelled, cancelled.state)
        assertEquals(1L, cancelled.attempt)
        assertEquals(AndroidHostCommandEffectProofOutcome.Cancelled, cancelled.lastProof?.outcome)
        val cancellationReplay = AndroidHostCommandEffectPolicy.cancelForStopTakeover(
            effect = reconstructed(cancelled),
            stopCommandRef = ref(AndroidHostCommandOperation.StopTunnel),
            proofID = PROOF_ID,
            externalWitnessID = "lifecycle:stop:fence-1",
            detail = "permission result fenced by stopped session generation",
            observedUnixMs = NOW + 10,
            nowUnixMs = NOW + 20,
        )
        assertEquals(cancelled, cancellationReplay.effect)
        assertEquals(AndroidHostCommandArtifactSettlementPlan(), cancellationReplay.artifacts)

        val lateClaim = AndroidHostCommandEffectClaim(
            effectID = cancelled.effectID,
            ordinal = cancelled.ordinal,
            commandRef = cancelled.commandRef,
            kind = cancelled.kind,
            attempt = cancelled.attempt,
            leaseOwner = requireNotNull(cancelled.leaseOwner),
            leaseUntilUnixMs = requireNotNull(cancelled.leaseUntilUnixMs),
            targetSession = cancelled.targetSession,
            desiredSession = cancelled.desiredSession,
            desiredArtifact = cancelled.desiredArtifact,
            appliedArtifact = cancelled.appliedArtifact,
            cleanupTarget = cancelled.cleanupTarget,
        )
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.settle(
                cancelled,
                proof(
                    lateClaim,
                    AndroidHostCommandEffectProofOutcome.Succeeded,
                    witness = "android:permission:late-callback",
                ).copy(permissionGranted = true),
                NOW + 11,
            )
        }
        val nativeReadyCancelled = AndroidHostCommandEffectPolicy.cancelForStopTakeover(
            effect = reloadEffect(),
            stopCommandRef = ref(AndroidHostCommandOperation.StopTunnel),
            proofID = PROOF_ID,
            externalWitnessID = "lifecycle:stop:fence-2",
            detail = "unclaimed native capability lost the Stop CAS",
            observedUnixMs = NOW + 10,
            nowUnixMs = NOW + 10,
        ).effect
        assertEquals(AndroidHostCommandEffectState.Cancelled, nativeReadyCancelled.state)

        val releasedNative = claim(reloadEffect())
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.cancelForStopTakeover(
                effect = releasedNative.effect,
                stopCommandRef = ref(AndroidHostCommandOperation.StopTunnel),
                proofID = PROOF_ID,
                externalWitnessID = "lifecycle:stop:fence-3",
                detail = "released native capability requires convergence",
                observedUnixMs = NOW + 10,
                nowUnixMs = NOW + 10,
            )
        }
    }

    @Test
    fun expiredLeaseCannotSettleOrBecomeUnknownThroughItsOldClaim() {
        val claimed = claim(startEffect(), leaseUntil = NOW + 10)
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.settle(
                claimed.effect,
                nativeSuccess(claimed.claim, observedAt = NOW + 9),
                NOW + 10,
            )
        }
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.markUnknown(
                claimed.effect,
                proof(
                    claimed.claim,
                    AndroidHostCommandEffectProofOutcome.Unknown,
                    witness = "worker:late-timeout",
                    detail = "late callback",
                    observedAt = NOW + 9,
                ),
                NOW + 10,
            )
        }
    }

    @Test
    fun invalidKindOperationAndCursorShapesAreRejectedAtCreation() {
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.ready(
                effectID = EFFECT_ID,
                commandRef = ref(AndroidHostCommandOperation.StopTunnel),
                kind = AndroidHostCommandEffectKind.ReloadNativeTunnel,
                targetSession = TARGET,
                desiredSession = DESIRED,
                desiredArtifact = ARTIFACT,
                nowUnixMs = NOW,
            )
        }
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.ready(
                effectID = "effect-not-canonical",
                commandRef = ref(AndroidHostCommandOperation.StartTunnel),
                kind = AndroidHostCommandEffectKind.StartNativeTunnel,
                desiredSession = DESIRED,
                desiredArtifact = ARTIFACT,
                nowUnixMs = NOW,
            )
        }
    }

    @Test
    fun snapshotMayOwnOnlyTheNewOwnerAbsentNativeStartOperation() {
        val snapshotStart = AndroidHostCommandEffectPolicy.ready(
            effectID = EFFECT_ID,
            commandRef = ref(AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot),
            kind = AndroidHostCommandEffectKind.StartNativeTunnel,
            targetSession = null,
            desiredSession = DESIRED,
            desiredArtifact = ARTIFACT,
            nowUnixMs = NOW,
        )

        assertEquals(AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot, snapshotStart.commandRef.operation)
        assertEquals(AndroidHostCommandEffectKind.StartNativeTunnel, snapshotStart.kind)
        assertNull(snapshotStart.targetSession)
        assertNull(snapshotStart.appliedArtifact)
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.ready(
                effectID = "e1:${"9".repeat(32)}",
                commandRef = ref(AndroidHostCommandOperation.ReconcileCoreRuntimeMutation),
                kind = AndroidHostCommandEffectKind.StartNativeTunnel,
                desiredSession = DESIRED,
                desiredArtifact = ARTIFACT,
                nowUnixMs = NOW,
            )
        }
        assertThrows(AndroidHostCommandEffectPolicyException::class.java) {
            AndroidHostCommandEffectPolicy.ready(
                effectID = "e1:${"8".repeat(32)}",
                commandRef = ref(AndroidHostCommandOperation.ApplyTunnelPreferences),
                kind = AndroidHostCommandEffectKind.StartNativeTunnel,
                desiredSession = DESIRED,
                desiredArtifact = ARTIFACT,
                nowUnixMs = NOW,
            )
        }
    }

    private fun claim(
        effect: AndroidHostCommandEffect,
        owner: String = "worker-a",
        leaseUntil: Long = NOW + 1_000,
    ): AndroidHostCommandEffectClaimResult = AndroidHostCommandEffectPolicy.claim(
        effect,
        owner,
        leaseUntil,
        NOW + 1,
    )

    private fun nativeSuccess(
        claim: AndroidHostCommandEffectClaim,
        observedAt: Long = NOW + 2,
        proofID: String = PROOF_ID,
    ): AndroidHostCommandEffectProof = proof(
        claim,
        AndroidHostCommandEffectProofOutcome.Succeeded,
        desiredArtifact = ARTIFACT,
        witness = "native-owner:43",
        observedAt = observedAt,
        proofID = proofID,
    )

    private fun crossProcessFence(
        claim: AndroidHostCommandEffectClaim,
        witness: String,
    ): AndroidPlatformNativeRuntimeCommitFence = AndroidPlatformNativeRuntimeCommitFence(
        receiptKey = AndroidPlatformNativeRuntimeReceiptKey.forClaim(
            claim,
            OLD_PROCESS_EPOCH,
            serviceGeneration = 3,
        ),
        receiptPhase = AndroidPlatformNativeRuntimeReceiptPhase.Succeeded,
        receiptRecordedUnixMs = NOW + 2,
        processEpoch = CURRENT_PROCESS_EPOCH,
        serviceGeneration = null,
        runtimeLifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
        resourceRevision = 4,
        runtimeUpdatedUnixMs = NOW + 3,
        externalWitnessID = witness,
    )

    private fun proof(
        claim: AndroidHostCommandEffectClaim,
        outcome: AndroidHostCommandEffectProofOutcome,
        desiredArtifact: AndroidHostCommandEffectArtifact? = null,
        cleanup: AndroidTunnelSessionCursor? = null,
        witness: String? = null,
        detail: String? = null,
        observedAt: Long = NOW + 2,
        proofID: String = PROOF_ID,
    ): AndroidHostCommandEffectProof = AndroidHostCommandEffectProof(
        proofID = proofID,
        claim = claim,
        outcome = outcome,
        observedUnixMs = observedAt,
        desiredArtifact = desiredArtifact,
        cleanupTarget = cleanup,
        externalWitnessID = witness,
        detail = detail,
    )

    private fun startEffect(effectID: String = EFFECT_ID): AndroidHostCommandEffect =
        AndroidHostCommandEffectPolicy.ready(
            effectID = effectID,
            commandRef = ref(AndroidHostCommandOperation.StartTunnel),
            kind = AndroidHostCommandEffectKind.StartNativeTunnel,
            targetSession = null,
            desiredSession = DESIRED,
            desiredArtifact = ARTIFACT,
            nowUnixMs = NOW,
        )

    private fun reloadEffect(effectID: String = EFFECT_ID): AndroidHostCommandEffect =
        AndroidHostCommandEffectPolicy.ready(
            effectID = effectID,
            commandRef = ref(AndroidHostCommandOperation.ApplyTunnelPreferences),
            kind = AndroidHostCommandEffectKind.ReloadNativeTunnel,
            targetSession = TARGET,
            desiredSession = DESIRED,
            desiredArtifact = ARTIFACT,
            appliedArtifact = APPLIED_ARTIFACT,
            nowUnixMs = NOW,
        )

    private fun permissionEffect(): AndroidHostCommandEffect = AndroidHostCommandEffectPolicy.ready(
        effectID = EFFECT_ID,
        commandRef = ref(AndroidHostCommandOperation.StartTunnel),
        kind = AndroidHostCommandEffectKind.RequestVpnPermission,
        desiredSession = DESIRED,
        desiredArtifact = ARTIFACT,
        nowUnixMs = NOW,
    )

    private fun stopEffect(): AndroidHostCommandEffect = AndroidHostCommandEffectPolicy.ready(
        effectID = EFFECT_ID,
        commandRef = ref(AndroidHostCommandOperation.StopTunnel),
        kind = AndroidHostCommandEffectKind.StopNativeTunnel,
        targetSession = TARGET,
        desiredSession = STOPPED,
        appliedArtifact = APPLIED_ARTIFACT,
        cleanupTarget = TARGET,
        nowUnixMs = NOW,
    )

    /** Simulates a Store row decode without sharing object identity. */
    private fun reconstructed(value: AndroidHostCommandEffect): AndroidHostCommandEffect =
        AndroidHostCommandEffect(
            effectID = value.effectID,
            ordinal = value.ordinal,
            commandRef = value.commandRef.copy(),
            kind = value.kind,
            state = value.state,
            attempt = value.attempt,
            leaseOwner = value.leaseOwner,
            leaseUntilUnixMs = value.leaseUntilUnixMs,
            targetSession = value.targetSession?.copy(),
            desiredSession = value.desiredSession?.copy(),
            desiredArtifact = value.desiredArtifact?.copy(),
            appliedArtifact = value.appliedArtifact?.copy(),
            cleanupTarget = value.cleanupTarget?.copy(),
            createdUnixMs = value.createdUnixMs,
            updatedUnixMs = value.updatedUnixMs,
            terminalUnixMs = value.terminalUnixMs,
            detail = value.detail,
            lastProof = value.lastProof?.copy(
                desiredArtifact = value.lastProof.desiredArtifact?.copy(),
                cleanupTarget = value.lastProof.cleanupTarget?.copy(),
            ),
        )

    private fun ref(operation: AndroidHostCommandOperation): AndroidHostCommandRef =
        AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"1".repeat(32)}",
            operation = operation,
            payloadFingerprint = "sha256:${"a".repeat(64)}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )

    private companion object {
        const val NOW = 1_735_689_600_000L
        const val EFFECT_ID = "e1:11111111111111111111111111111111"
        const val PROOF_ID = "p1:22222222222222222222222222222222"
        const val RESOLUTION_PROOF_ID = "p1:33333333333333333333333333333333"
        val OLD_PROCESS_EPOCH =
            AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"1".repeat(64)}")
        val CURRENT_PROCESS_EPOCH =
            AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"2".repeat(64)}")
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
        val STOPPED = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("b".repeat(64), 5),
            revision = 1,
            updatedUnixMs = NOW,
        )
        val ARTIFACT = AndroidHostCommandEffectArtifact(
            content = AndroidTunnelArtifactContentIdentity("c".repeat(64), 1_024),
            provenance = AndroidTunnelArtifactProvenance(
                AndroidCoreStateVersion("s1:${"d".repeat(32)}", 7),
                smartRouting = true,
            ),
        )
        val APPLIED_ARTIFACT = AndroidHostCommandEffectArtifact(
            content = AndroidTunnelArtifactContentIdentity("e".repeat(64), 2_048),
            provenance = AndroidTunnelArtifactProvenance(
                AndroidCoreStateVersion("s1:${"f".repeat(32)}", 6),
                smartRouting = false,
            ),
        )
    }
}
